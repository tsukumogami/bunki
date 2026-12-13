#!/usr/bin/env bash
# Checks desktop/linux/bunki-launcher's launch contract without touching the
# host's sysctl. It copies the launcher into a scratch folder, rewrites only
# its sysctl path to a test file (and fails unless exactly one code line
# changed, so a moved or repeated path is caught), puts a stub bunki beside it that
# records its arguments one per line, and runs it:
#
#   - test file holds 1: the stub gets --no-sandbox, then the arguments;
#   - test file holds 0, is empty, or is missing: exactly the arguments;
#   - arguments with a space, a $ and an empty string arrive unchanged;
#   - the launcher exits with the stub's status (7);
#   - run through a symlink in another folder, it still starts the stub
#     beside the real script.
#
# Every failure is reported, not only the first. Runs from any directory.
#
# Usage: check-launcher.sh
set -euo pipefail

if [ "$#" -ne 0 ]; then
  echo "usage: check-launcher.sh" >&2
  exit 2
fi
desktop=$(cd "$(dirname "$0")/.." && pwd)
launcher="$desktop/linux/bunki-launcher"
sysctl=/proc/sys/kernel/apparmor_restrict_unprivileged_userns
status=0

fail() {
  echo "check-launcher: $*" >&2
  status=1
}

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
app="$work/app"
mkdir "$app"
testfile="$work/restrict"

# Comment lines are left alone: the header names the path too.
sed "/^#/!s|$sysctl|$testfile|" "$launcher" > "$app/bunki-launcher"
chmod 0755 "$app/bunki-launcher"
changed=$(diff "$launcher" "$app/bunki-launcher" | grep -c '^>' || true)
if [ "$changed" -ne 1 ]; then
  echo "check-launcher: rewriting $sysctl changed $changed lines of bunki-launcher, not 1" >&2
  exit 1
fi

# The stub writes each argument on its own line and exits with STUB_EXIT.
cat > "$app/bunki" <<STUB
#!/bin/sh
: > "$work/args"
for arg in "\$@"; do printf '%s\n' "\$arg" >> "$work/args"; done
exit "\${STUB_EXIT:-0}"
STUB
chmod 0755 "$app/bunki"

# shellcheck disable=SC2016 # the $ must reach the launcher unexpanded
args=(--flag 'two words' 'a $HOME b' '' last)

# run <label> <launcher path> <expected exit> <expected arg...>
run() {
  local label=$1 path=$2 want_exit=$3
  shift 3
  rm -f "$work/args"
  local got_exit=0
  "$path" "${args[@]}" || got_exit=$?
  if [ "$got_exit" -ne "$want_exit" ]; then
    fail "$label: the launcher exited $got_exit, not $want_exit"
  fi
  if [ ! -f "$work/args" ]; then
    fail "$label: the stub bunki didn't run"
    return
  fi
  if ! diff <(printf '%s\n' "$@") "$work/args" > "$work/diff"; then
    fail "$label: the stub got other arguments than expected:"
    cat "$work/diff" >&2
  fi
}

printf '1\n' > "$testfile"
run "sysctl reads 1" "$app/bunki-launcher" 0 --no-sandbox "${args[@]}"

printf '0\n' > "$testfile"
run "sysctl reads 0" "$app/bunki-launcher" 0 "${args[@]}"

: > "$testfile"
run "sysctl file empty" "$app/bunki-launcher" 0 "${args[@]}"

rm -f "$testfile"
STUB_EXIT=3 run "sysctl file missing" "$app/bunki-launcher" 3 "${args[@]}"

STUB_EXIT=7 run "stub exits 7" "$app/bunki-launcher" 7 "${args[@]}"

mkdir "$work/elsewhere"
ln -s "$app/bunki-launcher" "$work/elsewhere/bunki-launcher"
printf '1\n' > "$testfile"
run "through a symlink" "$work/elsewhere/bunki-launcher" 0 --no-sandbox "${args[@]}"

if [ "$status" -eq 0 ]; then
  echo "check-launcher: bunki-launcher adds --no-sandbox only when $sysctl reads 1, passes every argument through unchanged, exits with bunki's status and finds bunki through a symlink"
fi
exit "$status"
