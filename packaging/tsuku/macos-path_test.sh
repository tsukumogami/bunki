#!/usr/bin/env bash
# The stand-ins are written as literal shell text, expanded when they run.
# shellcheck disable=SC2016
#
# Checks test-recipe.sh's macOS path without a Mac: it runs the script on
# Linux (or macOS) with stand-ins for uname, sysctl, tsuku, ditto, codesign,
# sudo and security first on PATH, each logging how it was called.
#
# A hosted macOS runner refuses to let a job trust a certificate authority
# system-wide (`security authorizationdb write` answers "NO (-60005)"), so
# the macOS path can't install from a fake GitHub. It must check what it can
# without the network or root: tsuku validates the recipe, and the zip
# unpacks to bunki.app alone, whose signature verifies.
#
# The cases:
# - pass: the run passes, runs no sudo and no security (whose stand-ins
#   refuse changes as the runner did), runs tsuku only for its version and
#   `validate --json` on the recipe, with HTTPS_PROXY and HTTP_PROXY set,
#   unpacks the zip with ditto and verifies bunki.app with codesign.
# - invalid: tsuku validate refuses the recipe. The run fails and says so.
# - other-app: the zip holds another app. The run fails naming bunki.app.
# - unsigned: codesign refuses bunki.app. The run fails naming the signature.
#
# Usage: macos-path_test.sh
set -euo pipefail

repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

version=0.0.1
mkdir -p "$work/stubs" "$work/packages"
printf 'not a real zip\n' > "$work/packages/bunki-$version-macos-arm64.zip"

# The stand-ins. Each logs its name and arguments to $STUB_LOG; CASE picks
# the one that misbehaves.
printf '%s\n' '#!/bin/sh' \
  'case "$1" in -s) echo Darwin ;; -m) echo arm64 ;; *) echo Darwin ;; esac' > "$work/stubs/uname"
printf '%s\n' '#!/bin/sh' 'echo 0' > "$work/stubs/sysctl"
# tsuku_stub <case>: writes the tsuku stand-in for case <case>. test-recipe.sh
# runs tsuku with a cleared environment, so the log and the case are written
# into it rather than read from the environment.
tsuku_stub() {
  printf '%s\n' '#!/bin/sh' \
    "STUB_LOG='$work/$1.log'" \
    "CASE='$1'" \
    'echo "tsuku $* https=${HTTPS_PROXY:-} http=${HTTP_PROXY:-}" >> "$STUB_LOG"' \
    'case "$1" in' \
    '  --version) echo "tsuku version v0.16.0" ;;' \
    '  validate)' \
    '    if [ "$CASE" = invalid ]; then echo "{\"valid\": false}"; exit 1; fi' \
    '    echo "{"; echo "  \"valid\": true,"; echo "  \"warnings\": []"; echo "}" ;;' \
    '  *) exit 1 ;;' \
    'esac' > "$work/stubs/tsuku"
  chmod +x "$work/stubs/tsuku"
}
# ditto -x -k <zip> <folder>: makes the app the zip would hold.
printf '%s\n' '#!/bin/sh' \
  'echo "ditto $*" >> "$STUB_LOG"' \
  'name=bunki.app' \
  '[ "$CASE" = other-app ] && name=other.app' \
  'mkdir -p "$4/$name/Contents/MacOS"' \
  'printf "#!/bin/sh\n" > "$4/$name/Contents/MacOS/bunki"' \
  'chmod 755 "$4/$name/Contents/MacOS/bunki"' > "$work/stubs/ditto"
printf '%s\n' '#!/bin/sh' \
  'echo "codesign $*" >> "$STUB_LOG"' \
  'if [ "$CASE" = unsigned ]; then echo "code object is not signed at all" >&2; exit 1; fi' > "$work/stubs/codesign"
# sudo and security answer as the hosted runner did: the rule can be read,
# but changing it, or the System keychain's trust, is refused.
printf '%s\n' '#!/bin/sh' 'echo "sudo $*" >> "$STUB_LOG"' '[ "$1" = -n ] && shift' 'exec "$@"' > "$work/stubs/sudo"
printf '%s\n' '#!/bin/sh' \
  'echo "security $*" >> "$STUB_LOG"' \
  'case "$1 $2" in' \
  '  "authorizationdb read") echo "<plist>saved rule</plist>"; echo "YES (0)" >&2 ;;' \
  '  "authorizationdb write") echo "NO (-60005)" >&2; exit 255 ;;' \
  '  *) echo "The authorization was denied since no user interaction was possible." >&2; exit 1 ;;' \
  'esac' > "$work/stubs/security"
chmod +x "$work/stubs/"*

failures=0
fail() {
  echo "FAIL: $*"
  failures=$((failures + 1))
}
# run_case <case>: runs test-recipe.sh as case <case>; its exit status goes
# to $status, its output to $work/<case>.out and the stand-ins' calls to
# $work/<case>.log. CI and BUNKI_TEST_TRUST_CA are set as they were when the
# runner refused the keychain route, so a path that still reaches for the
# keychain meets that refusal here.
run_case() {
  status=0
  tsuku_stub "$1"
  env CI=true BUNKI_TEST_TRUST_CA=1 TSUKU_BIN="$work/stubs/tsuku" \
    CASE="$1" STUB_LOG="$work/$1.log" PATH="$work/stubs:$PATH" \
    bash "$repo/packaging/tsuku/test-recipe.sh" "$work/packages" "$version" \
    > "$work/$1.out" 2>&1 || status=$?
  touch "$work/$1.log"
}
# says <case> <text>: the output of case <case> holds <text>.
says() {
  grep -Fq -- "$2" "$work/$1.out"
}
# called <case> <pattern>: case <case> made a call matching the extended
# regular expression <pattern>.
called() {
  grep -Eq -- "$2" "$work/$1.log"
}

run_case pass
[ "$status" = 0 ] || fail "the macOS path didn't pass with every stand-in behaving (exit $status)"
says pass "every check passed" || fail "the macOS path didn't say every check passed"
called pass '^(sudo|security) ' && fail "the macOS path ran sudo or security"
called pass '^tsuku validate --json [^ ]*/\.tsuku-recipes/bunki\.toml https=[^ ]+ http=[^ ]+$' ||
  fail "the macOS path didn't run tsuku validate --json on the recipe with both proxies set"
called pass '^tsuku (install|eval|plan|update|remove)( |$)' && fail "the macOS path ran a tsuku command that downloads or installs"
called pass "^ditto -x -k [^ ]*/bunki-$version-macos-arm64\.zip " || fail "the macOS path didn't unpack the zip with ditto"
called pass '^codesign --verify --deep --strict [^ ]*/bunki\.app$' || fail "the macOS path didn't verify bunki.app with codesign"

run_case invalid
[ "$status" != 0 ] || fail "a recipe tsuku refuses didn't fail the run (case invalid)"
says invalid "tsuku validate" || fail "the output doesn't name tsuku validate (case invalid)"

run_case other-app
[ "$status" != 0 ] || fail "a zip holding another app didn't fail the run (case other-app)"
says other-app "bunki.app" || fail "the output doesn't name bunki.app (case other-app)"

run_case unsigned
[ "$status" != 0 ] || fail "an unsigned bunki.app didn't fail the run (case unsigned)"
says unsigned "signature" || fail "the output doesn't name the signature (case unsigned)"

if [ "$failures" -ne 0 ]; then
  for c in pass invalid other-app unsigned; do
    echo "--- case $c, test-recipe.sh's output:"
    cat "$work/$c.out"
    echo "--- case $c, the stand-ins' calls:"
    cat "$work/$c.log"
  done
  echo "macos-path_test: $failures check(s) failed"
  exit 1
fi
echo "macos-path_test: every check passed"
