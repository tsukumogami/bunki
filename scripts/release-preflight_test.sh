#!/usr/bin/env bash
# release-preflight_test.sh - tests for release-preflight.sh
# Runs the check in scratch repositories with a stand-in gh on PATH that
# prints a given secret list, or fails as it does for a releaser who can't
# read the secrets.
#
# Usage: bash scripts/release-preflight_test.sh (from anywhere)
set -u

here=$(cd "$(dirname "$0")" && pwd)
check="$here/release-preflight.sh"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
failures=0
pass() { echo "PASS: $1"; }
fail() { echo "FAIL: $1"; failures=$((failures + 1)); }

# fake_gh <dir> <secret names, \n-separated, or "error">: a gh that answers
# `gh secret list` with those names, one per line, or exits 1.
fake_gh() {
  mkdir -p "$1/bin"
  if [ "$2" = error ]; then
    printf '%s\n' '#!/bin/sh' 'echo "HTTP 403: Resource not accessible by integration" >&2' 'exit 1' >"$1/bin/gh"
  else
    printf '%s\n' '#!/bin/sh' "printf '%b\\n' '$2'" >"$1/bin/gh"
  fi
  chmod +x "$1/bin/gh"
}

# expect <label> <want exit> <want output pattern> <dir>
expect() {
  local label=$1 want=$2 pattern=$3 d=$4 got out
  out=$(cd "$d" && PATH="$d/bin:$PATH" bash "$check" 2>&1)
  got=$?
  if [ "$got" -ne "$want" ]; then
    fail "$label: exit $got, want $want; output: $out"
  elif ! printf '%s\n' "$out" | grep -qE -- "$pattern"; then
    fail "$label: output does not match /$pattern/: $out"
  else
    pass "$label"
  fi
}

d="$work/ready"; mkdir -p "$d"; fake_gh "$d" 'OTHER\nRELEASE_PAT'
expect "RELEASE_PAT set and no set-version.sh is ready" 0 "ready$" "$d"

d="$work/nopat"; mkdir -p "$d"; fake_gh "$d" 'OTHER'
expect "a missing RELEASE_PAT fails" 1 "no secret RELEASE_PAT" "$d"

d="$work/nonames"; mkdir -p "$d"; fake_gh "$d" ''
expect "an empty secret list fails" 1 "no secret RELEASE_PAT" "$d"

d="$work/prefix"; mkdir -p "$d"; fake_gh "$d" 'RELEASE_PAT_OLD'
expect "a secret whose name only starts with RELEASE_PAT doesn't count" 1 "no secret RELEASE_PAT" "$d"

d="$work/unreadable"; mkdir -p "$d"; fake_gh "$d" error
expect "an unreadable secret list is a note, not a failure" 0 "wasn't checked" "$d"

d="$work/setversion"; mkdir -p "$d/.release"; fake_gh "$d" 'RELEASE_PAT'
printf '#!/bin/sh\n' >"$d/.release/set-version.sh"
expect "a .release/set-version.sh fails" 1 "would push a version commit" "$d"

if [ "$failures" -eq 0 ]; then
  echo "release-preflight_test: all cases passed"
else
  echo "release-preflight_test: $failures case(s) failed"
  exit 1
fi
