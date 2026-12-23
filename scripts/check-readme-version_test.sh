#!/usr/bin/env bash
# check-readme-version_test.sh - tests for check-readme-version.sh
# Runs the check in scratch folders, each with a README.md of its own, and
# once on this repository's README with the version it names.
#
# Usage: bash scripts/check-readme-version_test.sh (from anywhere)
set -u

here=$(cd "$(dirname "$0")" && pwd)
check="$here/check-readme-version.sh"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
failures=0
pass() { echo "PASS: $1"; }
fail() { echo "FAIL: $1"; failures=$((failures + 1)); }

# readme <name>: a scratch folder whose README.md is standard input; prints
# the folder.
readme() {
  mkdir -p "$work/$1"
  cat >"$work/$1/README.md"
  echo "$work/$1"
}

# expect <label> <want exit> <want output pattern> <dir> [args...]
expect() {
  local label=$1 want=$2 pattern=$3 d=$4 got out
  shift 4
  out=$(cd "$d" && bash "$check" "$@" 2>&1)
  got=$?
  if [ "$got" -ne "$want" ]; then
    fail "$label: exit $got, want $want; output: $out"
  elif ! printf '%s\n' "$out" | grep -qE -- "$pattern"; then
    fail "$label: output does not match /$pattern/: $out"
  else
    pass "$label"
  fi
}

releases=https://github.com/tsukumogami/bunki/releases

d=$(readme plain <<EOF
# bunki

[an old one]($releases/tag/v0.1.0)

## Status

The current release is [bunki 1.2.3]($releases/tag/v1.2.3), and
[the releases page]($releases/) lists them all, [1.2.2]($releases/tag/v1.2.2)
among them.

## Install

[another]($releases/tag/v9.9.9)
EOF
)
expect "the matching version" 0 "the README names 1\.2\.3$" "$d" 1.2.3
expect "a different version" 1 "names 1\.2\.3, and this release is 1\.2\.4" "$d" 1.2.4
expect "a version whose dots would match as a pattern" 1 "names 1\.2\.3, and this release is 1\.2\.30" "$d" 1.2.30
expect "the second link under Status" 1 "names 1\.2\.3" "$d" 1.2.2
expect "a prerelease of the named version" 1 "names 1\.2\.3, and this release is 1\.2\.3-rc\.1" "$d" 1.2.3-rc.1
expect "a link ahead of Status" 1 "names 1\.2\.3" "$d" 0.1.0

d=$(readme prerelease <<EOF
## Status

The current release is [bunki 1.2.3-rc.1]($releases/tag/v1.2.3-rc.1).
EOF
)
expect "a prerelease suffix" 0 "the README names 1\.2\.3-rc\.1$" "$d" 1.2.3-rc.1
expect "the release of a named prerelease" 1 "names 1\.2\.3-rc\.1, and this release is 1\.2\.3;" "$d" 1.2.3

d=$(readme nolink <<EOF
## Status

There's no link here, only $releases/tag/v1.2.3 as text.
[The releases page]($releases/) isn't one either.
EOF
)
expect "no link" 1 "no link ending" "$d" 1.2.3

d=$(readme later <<EOF
## Status

Nothing named.

## Install

[bunki 1.2.3]($releases/tag/v1.2.3)
EOF
)
expect "a link only under a later heading" 1 "no link ending" "$d" 1.2.3

d=$(readme deeper <<EOF
## Status

Nothing named.

### History

[bunki 1.2.3]($releases/tag/v1.2.3)
EOF
)
expect "a link only under a later, deeper heading" 1 "no link ending" "$d" 1.2.3

d=$(readme nostatus <<EOF
# bunki

## Install

[bunki 1.2.3]($releases/tag/v1.2.3)
EOF
)
expect "no Status heading" 1 'no "## Status" heading' "$d" 1.2.3

# Each of these would leave a file named ran if any part of it were run. The
# README names the same text, so nothing but the form check can refuse it.
# shellcheck disable=SC2016 # nothing here may expand, now or in the check
for bad in '1.2.3; touch ran' '1.2.3$(touch ran)' '1.2.3`touch ran`' '$(touch ran)' '1.2.3-$(touch${IFS}ran)' $'1.2.3\ntouch ran' '1.2.3-a|touch ran' 'v1.2.3' '1.2' '1.2.3-' '-n' ''; do
  d="$work/shell"
  rm -rf "$d"
  mkdir "$d"
  printf '## Status\n\n[x](%s/tag/v%s)\n' "$releases" "$bad" >"$d/README.md"
  expect "a version holding shell characters or of another form: $(printf %q "$bad")" 2 "isn't <major>" "$d" "$bad"
  [ ! -e "$d/ran" ] || fail "the version $(printf %q "$bad") was run"
done

expect "no version" 2 "^usage:" "$d"
expect "two versions" 2 "^usage:" "$d" 1.2.3 1.2.4

mkdir "$work/empty"
expect "no README" 2 "no README\.md" "$work/empty" 1.2.3

# This repository's own README names one release, whichever it is.
own=$(grep -oE '/releases/tag/v[^)]*' "$here/../README.md" | head -n 1 | sed 's|.*/v||')
expect "this repository's README names a release" 0 "the README names" "$here/.." "$own"

if [ "$failures" -eq 0 ]; then
  echo "check-readme-version_test: all cases passed"
else
  echo "check-readme-version_test: $failures case(s) failed"
  exit 1
fi
