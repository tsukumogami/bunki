#!/usr/bin/env bash
# Checks packaging/homebrew/update-cask.sh against a made-up checksums.txt:
# a filled cask carries the version and both SHA-256 and no placeholder, and
# a missing line, a bad version or a malformed SHA-256 is refused. Runs
# `ruby -c` on the result when ruby is there.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

fail() {
  echo "test-update-cask: $*" >&2
  exit 1
}

arm=1111111111111111111111111111111111111111111111111111111111111111
x64=2222222222222222222222222222222222222222222222222222222222222222
{
  printf '%s  %s\n' "$arm" bunki-1.2.3-macos-arm64.zip
  printf '%s  %s\n' "$x64" bunki-1.2.3-macos-x64.zip
  printf '%s  %s\n' 3333333333333333333333333333333333333333333333333333333333333333 bunki_1.2.3_amd64.deb
} > "$work/checksums.txt"

"$here/update-cask.sh" 1.2.3 "$work/checksums.txt" "$work/bunki.rb"
grep -q '^  version "1.2.3"$' "$work/bunki.rb" || fail "the version isn't filled"
grep -q "sha256 \"$arm\"" "$work/bunki.rb" || fail "the arm64 SHA-256 isn't filled"
grep -q "sha256 \"$x64\"" "$work/bunki.rb" || fail "the x64 SHA-256 isn't filled"
! grep -q '@[A-Z0-9_]*@' "$work/bunki.rb" || fail "a placeholder is left"
[ "$(awk '/on_arm do/,/end/' "$work/bunki.rb" | grep -c "$arm")" -eq 1 ] || fail "the arm64 SHA-256 isn't under on_arm"
[ "$(awk '/on_intel do/,/end/' "$work/bunki.rb" | grep -c "$x64")" -eq 1 ] || fail "the x64 SHA-256 isn't under on_intel"

"$here/update-cask.sh" 1.2.3 "$work/checksums.txt" > "$work/stdout.rb"
cmp -s "$work/bunki.rb" "$work/stdout.rb" || fail "standard output differs from the written file"

if "$here/update-cask.sh" 1.2.4 "$work/checksums.txt" > /dev/null 2> "$work/err"; then
  fail "a version with no lines was accepted"
fi
grep -q 'has no line for bunki-1.2.4-macos-arm64.zip' "$work/err" || fail "unexpected error: $(cat "$work/err")"

if "$here/update-cask.sh" v1.2.3 "$work/checksums.txt" > /dev/null 2> "$work/err"; then
  fail "a version with a v was accepted"
fi

printf '%s  %s\n' nothex bunki-9.9.9-macos-arm64.zip "$x64" bunki-9.9.9-macos-x64.zip > "$work/bad.txt"
if "$here/update-cask.sh" 9.9.9 "$work/bad.txt" > /dev/null 2> "$work/err"; then
  fail "a malformed SHA-256 was accepted"
fi
grep -q "isn't 64 hex digits" "$work/err" || fail "unexpected error: $(cat "$work/err")"

if command -v ruby > /dev/null; then
  ruby -c "$work/bunki.rb" > /dev/null || fail "ruby -c rejects the filled cask"
  echo "test-update-cask: ruby -c accepts the filled cask"
else
  echo "test-update-cask: ruby isn't here, so the cask's syntax wasn't checked"
fi
echo "test-update-cask: every check passed"
