#!/usr/bin/env bash
# Checks packaging/homebrew/update-cask.sh against a made-up checksums.txt:
# a filled cask carries the version and both SHA-256 and no placeholder, and
# a missing line, a bad version or a malformed SHA-256 is refused. The filled
# cask has no preflight, postflight or xattr call and nothing that turns the
# sandbox off, and every url is under this repository's releases. Runs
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

# The zips the cask downloads are the ones electron-builder names: the mac
# section's artifactName, filled in for each architecture, under the tag's
# release. Renaming either side fails here.
builder="$here/../../desktop/electron-builder.yml"
pattern=$(awk '/^[a-z]/ { section = $1 } section == "mac:" && $1 == "artifactName:" { print $2; exit }' "$builder")
[ -n "$pattern" ] || fail "no mac artifactName in $builder"
cask_url() {
  # The url line under on_arm or on_intel, with #{version} filled in.
  awk -v block="$1" '$1 == block { inside = 1 } inside && $1 == "url" { gsub(/"/, "", $2); print $2; exit }' "$work/bunki.rb" | sed 's/#{version}/1.2.3/g'
}
for pair in on_arm:arm64 on_intel:x64; do
  block=${pair%%:*}
  arch=${pair#*:}
  # The single quotes hold electron-builder's ${...} macros, matched as text.
  # shellcheck disable=SC2016
  { name=${pattern//'${env.BUNKI_VERSION}'/1.2.3}; name=${name//'${arch}'/$arch}; name=${name//'${ext}'/zip}; }
  want="https://github.com/tsukumogami/bunki/releases/download/v1.2.3/$name"
  got=$(cask_url "$block")
  [ "$got" = "$want" ] || fail "the $block url is '$got', but electron-builder makes $want"
done

# The cask keeps quarantine and the sandbox: nothing runs around the install
# and nothing turns the sandbox off.
for word in postflight preflight xattr no-sandbox ELECTRON_DISABLE_SANDBOX; do
  if grep -q -- "$word" "$work/bunki.rb"; then
    fail "the filled cask contains $word"
  fi
done

# Every download comes from this repository's releases. livecheck's
# `url :url` names the cask's own url and is the one url line skipped.
urls=$(awk '$1 == "url" && $2 != ":url" { gsub(/"/, "", $2); print $2 }' "$work/bunki.rb")
[ -n "$urls" ] || fail "the filled cask has no url"
while IFS= read -r url; do
  case $url in
    https://github.com/tsukumogami/bunki/releases/*) ;;
    *) fail "the url '$url' isn't under https://github.com/tsukumogami/bunki/releases/" ;;
  esac
done <<< "$urls"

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
