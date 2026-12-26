#!/usr/bin/env bash
# release-preflight_test.sh - tests for release-preflight.sh
# Runs the check in scratch repositories with a stand-in gh on PATH that
# prints a given secret list, or fails as it does for a releaser who can't
# read the secrets, and names the newest release of each tool the hand-run
# record names. What the record's own check refuses is
# check-window-record_test.sh's to say; here it's when that check is run, on
# which commit, and what its answer does.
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
# A case that wants one of these sets it for its own run.
unset RELEASE_VERSION RELEASE_COMMIT

# fake_gh <dir> <secret names, \n-separated, or "error"> [<niwa's newest>]: a
# gh that answers `gh secret list` with those names, one per line, or exits 1,
# and `gh api` with one release tag for each tool.
fake_gh() {
  mkdir -p "$1/bin"
  cat >"$1/bin/gh" <<EOF
#!/bin/sh
case "\$1 \$2" in
  "secret list")
    if [ '$2' = error ]; then
      echo "HTTP 403: Resource not accessible by integration" >&2
      exit 1
    fi
    printf '%b\\n' '$2' ;;
  "api repos/tsukumogami/niwa/"*) echo v${3:-0.72.3} ;;
  "api repos/tsukumogami/koto/"*) echo v0.57.0 ;;
  "api repos/tsukumogami/shirabe/"*) echo v0.78.0 ;;
  "api repos/anthropics/claude-code/"*) echo v2.1.300 ;;
  *) echo "the stand-in gh was run another way: \$*" >&2; exit 64 ;;
esac
EOF
  chmod +x "$1/bin/gh"
}

# expect <label> <want exit> <want output pattern> <dir> [<name>=<value>...]:
# the pairs are set in the check's environment. The output is left in $out.
out=""
expect() {
  local label=$1 want=$2 pattern=$3 d=$4 got
  shift 4
  out=$(cd "$d" && env "PATH=$d/bin:$PATH" "$@" bash "$check" 2>&1)
  got=$?
  if [ "$got" -ne "$want" ]; then
    fail "$label: exit $got, want $want; output: $out"
  elif ! printf '%s\n' "$out" | grep -qE -- "$pattern"; then
    fail "$label: output does not match /$pattern/: $out"
  else
    pass "$label"
  fi
}
# also <label> <pattern>: the last output has such a line too.
also() {
  if printf '%s\n' "$out" | grep -qE -- "$2"; then
    pass "$1"
  else
    fail "$1: output does not match /$2/: $out"
  fi
}

d="$work/ready"; mkdir -p "$d"; fake_gh "$d" 'OTHER\nRELEASE_PAT'
expect "RELEASE_PAT set and no set-version.sh is ready" 0 "ready$" "$d"
also "with no version, a note says the hand part wasn't checked" "note: RELEASE_VERSION isn't set, so the hand part .* wasn't checked"

d="$work/nopat"; mkdir -p "$d"; fake_gh "$d" 'OTHER'
expect "a missing RELEASE_PAT fails" 1 "no secret RELEASE_PAT" "$d"

d="$work/nonames"; mkdir -p "$d"; fake_gh "$d" ''
expect "an empty secret list fails" 1 "no secret RELEASE_PAT" "$d"

d="$work/prefix"; mkdir -p "$d"; fake_gh "$d" 'RELEASE_PAT_OLD'
expect "a secret whose name only starts with RELEASE_PAT doesn't count" 1 "no secret RELEASE_PAT" "$d"

d="$work/unreadable"; mkdir -p "$d"; fake_gh "$d" error
expect "an unreadable secret list is a note, not a failure" 0 "RELEASE_PAT wasn't checked" "$d"

d="$work/setversion"; mkdir -p "$d/.release"; fake_gh "$d" 'RELEASE_PAT'
printf '#!/bin/sh\n' >"$d/.release/set-version.sh"
expect "a .release/set-version.sh fails" 1 "would push a version commit" "$d"

# The hand-run record. One clone: its first commit has no record, its second has
# one for 0.12.0, and its third, the tip, one for 0.13.0.
# record <version>: write a record made a moment ago for that version.
record() {
  cat >"$d/docs/window-hand-run.md" <<EOF
- date: $(date -u +%Y-%m-%dT%H:%M:%SZ)
- bunki commit: 0123456789abcdef0123456789abcdef01234567
- niwa: 0.72.3
- koto: 0.57.0
- shirabe: 0.78.0
- claude code: 2.1.300
- bunki: $1
- removal: removed

## Commands

- \`niwa --version\`

## Results

- send-a-message: pass
EOF
}
# commit <message>: commit the docs folder; prints the commit.
commit() {
  git -C "$d" add -A docs
  git -C "$d" -c user.name=test -c user.email=test@example.com \
    -c commit.gpgsign=false -c core.hooksPath=/dev/null commit -q -m "$1"
  git -C "$d" rev-parse HEAD
}
d="$work/record"; mkdir -p "$d/docs"; fake_gh "$d" 'RELEASE_PAT'
git init -q "$d"
printf '### send-a-message\n\nSend it.\n\n- hand: Send one.\n' >"$d/docs/window-list.md"
none=$(commit none)
record 0.12.0
old=$(commit old)
record 0.13.0
tip=$(commit tip)

expect "a record that covers the version" 0 "ready$" "$d" RELEASE_VERSION=0.13.0 "RELEASE_COMMIT=$tip"
also "the record's check was run" "the hand part covers 0\.13\.0$"
expect "no RELEASE_COMMIT means HEAD" 0 "the commit being released is $tip$" "$d" RELEASE_VERSION=0.13.0
expect "an empty RELEASE_COMMIT means HEAD" 0 "the commit being released is $tip$" "$d" RELEASE_VERSION=0.13.0 RELEASE_COMMIT=
expect "a record behind the version" 1 "bunki: the hand part was done on 0\.13\.0 and this release is 0\.14\.0\. " "$d" RELEASE_VERSION=0.14.0 "RELEASE_COMMIT=$tip"
expect "a commit whose record is older than the tip's" 1 "bunki: the hand part was done on 0\.12\.0 and this release is 0\.13\.0\. " "$d" RELEASE_VERSION=0.13.0 "RELEASE_COMMIT=$old"
expect "a commit with no record" 1 "no docs/window-hand-run\.md at $none: " "$d" RELEASE_VERSION=0.13.0 "RELEASE_COMMIT=$none"
expect "a commit the clone doesn't have" 1 "doesn't have the commit 0123456789abcdef0123456789abcdef01234567: run git fetch" "$d" RELEASE_VERSION=0.13.0 RELEASE_COMMIT=0123456789abcdef0123456789abcdef01234567
expect "an empty version, which the record's check won't take" 1 "^usage: " "$d" RELEASE_VERSION=

fake_gh "$d" 'RELEASE_PAT' 0.73.0
expect "a record whose check only warns" 0 "ready$" "$d" RELEASE_VERSION=0.13.0
also "the warning is printed" "warning: niwa: the hand part was done on 0\.72\.3 and 0\.73\.0 is out$"

fake_gh "$d" 'OTHER'
expect "a refused record doesn't keep the other checks from running" 1 "this release is 0\.14\.0\. " "$d" RELEASE_VERSION=0.14.0
also "the missing secret is named too" "no secret RELEASE_PAT"

d="$work/worktree"; mkdir -p "$d/docs"; fake_gh "$d" 'RELEASE_PAT'
git init -q "$d"
cp "$work/record/docs/window-list.md" "$d/docs/"
commit none >/dev/null
record 0.13.0
expect "a record that's only in the work tree" 1 "no docs/window-hand-run\.md at [0-9a-f]{40}: " "$d" RELEASE_VERSION=0.13.0

if [ "$failures" -eq 0 ]; then
  echo "release-preflight_test: all cases passed"
else
  echo "release-preflight_test: $failures case(s) failed"
  exit 1
fi
