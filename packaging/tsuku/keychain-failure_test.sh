#!/usr/bin/env bash
# The stand-ins are written as literal shell text, expanded when they run.
# shellcheck disable=SC2016
#
# Checks that test-recipe.sh says what failed when a macOS keychain step is
# refused, and that it undoes what it did, without a Mac: it runs the
# script's macOS path on Linux (or macOS) with stand-ins for uname, sysctl,
# sudo, security and tsuku first on PATH. Nothing touches a real keychain.
#
# The cases:
# - write: `security authorizationdb write ... allow` is refused with exit
#   255 and prints nothing, as on a macos-26 runner. The output must name
#   the rule step and its exit status, and the saved rule must be put back.
# - trust: `security add-trusted-cert` is refused with exit 1 and a message.
#   The output must name the trust step and carry the message, and the
#   authority must be removed and the rule put back.
# - readuser: `security authorizationdb read` is refused without sudo only.
#   The read with sudo must save the rule, the run must get past the
#   keychain, and the rule must be put back.
# - read: the read is refused with and without sudo. The run must stop
#   naming the read and change nothing, since the rule couldn't be put back.
#
# Usage: keychain-failure_test.sh
set -euo pipefail

repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

version=0.0.1
mkdir -p "$work/stubs" "$work/packages"
printf 'not a real zip\n' > "$work/packages/bunki-$version-macos-arm64.zip"

# The stand-ins. Each security call is logged to $STUB_LOG, and FAIL_STEP
# picks the one refused. sudo marks what it runs with STUB_ROOT=1.
printf '%s\n' '#!/bin/sh' \
  'case "$1" in -s) echo Darwin ;; -m) echo arm64 ;; *) echo Darwin ;; esac' > "$work/stubs/uname"
printf '%s\n' '#!/bin/sh' 'echo 0' > "$work/stubs/sysctl"
printf '%s\n' '#!/bin/sh' \
  'case "$1" in --version) echo "tsuku version v0.16.0" ;; *) exit 1 ;; esac' > "$work/stubs/tsuku"
printf '%s\n' '#!/bin/sh' '[ "$1" = -n ] && shift' 'STUB_ROOT=1 exec "$@"' > "$work/stubs/sudo"
printf '%s\n' '#!/bin/sh' \
  'echo "$*" >> "$STUB_LOG"' \
  'case "$FAIL_STEP:${STUB_ROOT:-0}:$1 $2 ${4:-}" in' \
  '  "read:"*":authorizationdb read "* | "readuser:0:authorizationdb read "*) echo "NO (-60005)" >&2; exit 255 ;;' \
  '  "write:"*":authorizationdb write allow") exit 255 ;;' \
  '  "trust:"*":add-trusted-cert -d "*) echo "SecTrustSettingsSetTrustSettings: The authorization was denied since no user interaction was possible." >&2; exit 1 ;;' \
  'esac' \
  'case "$1 $2" in' \
  '  "authorizationdb read") echo "<plist>saved rule</plist>"; echo "YES (0)" >&2 ;;' \
  'esac' \
  'exit 0' > "$work/stubs/security"
chmod +x "$work/stubs/"*

failures=0
# run_case <step>: runs test-recipe.sh with <step> refused; its exit status
# goes to $status, its output to $work/<step>.out and its calls to security
# to $work/<step>.log.
run_case() {
  status=0
  env CI=true BUNKI_TEST_TRUST_CA=1 TSUKU_BIN="$work/stubs/tsuku" \
    FAIL_STEP="$1" STUB_LOG="$work/$1.log" PATH="$work/stubs:$PATH" \
    bash "$repo/packaging/tsuku/test-recipe.sh" "$work/packages" "$version" \
    > "$work/$1.out" 2>&1 || status=$?
  touch "$work/$1.log"
}
# says <step> <text>: the output of case <step> holds <text>.
says() {
  grep -Fq -- "$2" "$work/$1.out"
}
# called <step> <text>: case <step> called security with arguments holding <text>.
called() {
  grep -Fq -- "$2" "$work/$1.log"
}
fail() {
  echo "FAIL: $*"
  failures=$((failures + 1))
}
# silent <step>: the run stopped without a line after the version line.
silent() {
  if [ "$(grep -cv -e '^test-recipe: tsuku version' -e '^go: ' "$work/$1.out")" = 0 ]; then
    fail "test-recipe.sh exited $status with no message after the tsuku version line (case $1)"
    return 0
  fi
  return 1
}

run_case write
if [ "$status" = 0 ]; then
  fail "a refused rule write didn't stop test-recipe.sh (case write)"
elif ! silent write; then
  says write "authorizationdb write" || fail "the output doesn't name the refused rule write (case write)"
  says write "exit status 255" || fail "the output doesn't give the rule write's exit status (case write)"
fi
called write "authorizationdb write com.apple.trust-settings.admin" || fail "the rule write wasn't tried (case write)"
[ "$(grep -c '^authorizationdb write com.apple.trust-settings.admin$' "$work/write.log")" = 1 ] ||
  fail "the saved rule wasn't put back (case write)"
called write "add-trusted-cert" && fail "the authority was trusted after the rule write failed (case write)"

run_case trust
if [ "$status" = 0 ]; then
  fail "a refused trust step didn't stop test-recipe.sh (case trust)"
elif ! silent trust; then
  says trust "add-trusted-cert" || fail "the output doesn't name the refused trust step (case trust)"
  says trust "no user interaction was possible" || fail "the output doesn't carry what security said (case trust)"
fi
called trust "remove-trusted-cert" || fail "the authority's trust wasn't removed (case trust)"
called trust "delete-certificate" || fail "the authority wasn't deleted (case trust)"
[ "$(grep -c '^authorizationdb write com.apple.trust-settings.admin$' "$work/trust.log")" = 1 ] ||
  fail "the saved rule wasn't put back (case trust)"

# With only the unprivileged read refused, the run gets past the keychain
# and stops later, at the stand-in tsuku.
run_case readuser
[ "$(grep -c '^authorizationdb read com.apple.trust-settings.admin$' "$work/readuser.log")" = 2 ] ||
  fail "the refused read wasn't tried again with sudo (case readuser)"
says readuser "trusted in the System keychain" || fail "the run didn't get past the keychain (case readuser)"
[ "$(grep -c '^authorizationdb write com.apple.trust-settings.admin$' "$work/readuser.log")" = 1 ] ||
  fail "the saved rule wasn't put back (case readuser)"

run_case read
if [ "$status" = 0 ]; then
  fail "a refused rule read didn't stop test-recipe.sh (case read)"
elif ! silent read; then
  says read "authorizationdb read" || fail "the output doesn't name the refused rule read (case read)"
fi
called read "authorizationdb write" && fail "the rule was changed after it couldn't be saved (case read)"
called read "add-trusted-cert" && fail "the authority was trusted after the rule couldn't be saved (case read)"

if [ "$failures" -ne 0 ]; then
  for c in write trust readuser read; do
    echo "--- case $c, test-recipe.sh's output:"
    cat "$work/$c.out"
    echo "--- case $c, its calls to security:"
    cat "$work/$c.log"
  done
  echo "keychain-failure_test: $failures check(s) failed"
  exit 1
fi
echo "keychain-failure_test: every check passed"
