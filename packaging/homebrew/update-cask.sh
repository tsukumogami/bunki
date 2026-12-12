#!/usr/bin/env bash
# Fills packaging/homebrew/bunki.rb for one release: the version and the
# SHA-256 of the two macOS zips, read from that release's checksums.txt.
#
#   update-cask.sh <version> <checksums.txt> [<output>]
#
# <version> is the release's, without the v. The filled cask goes to <output>,
# or to standard output when there's none; the template itself isn't changed.
# Nothing here publishes the cask.
set -euo pipefail

usage() {
  echo "usage: update-cask.sh <version> <checksums.txt> [<output>]" >&2
  exit 2
}

fail() {
  echo "update-cask: $*" >&2
  exit 1
}

if [ "$#" -lt 2 ] || [ "$#" -gt 3 ]; then
  usage
fi
version=$1
checksums=$2
output=${3:-}

[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]] || fail "'$version' isn't <major>.<minor>.<patch>, with an optional -suffix"
[ -f "$checksums" ] || fail "no checksums file at $checksums"

template="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/bunki.rb"
[ -f "$template" ] || fail "no cask template at $template"

# The SHA-256 on the line naming exactly this file; exactly one such line.
sha_of() {
  local name=$1 found
  found=$(awk -v name="$name" '$2 == name || $2 == "*" name { print $1 }' "$checksums")
  [ -n "$found" ] || fail "$checksums has no line for $name"
  [ "$(printf '%s\n' "$found" | wc -l)" -eq 1 ] || fail "$checksums has more than one line for $name"
  [[ "$found" =~ ^[0-9a-f]{64}$ ]] || fail "the SHA-256 given for $name isn't 64 hex digits"
  printf '%s' "$found"
}

arm64=$(sha_of "bunki-${version}-macos-arm64.zip")
x64=$(sha_of "bunki-${version}-macos-x64.zip")

cask=$(<"$template")
cask=${cask//@VERSION@/"$version"}
cask=${cask//@SHA256_ARM64@/"$arm64"}
cask=${cask//@SHA256_X64@/"$x64"}
case $cask in
  *@VERSION@* | *@SHA256_ARM64@* | *@SHA256_X64@*) fail "a placeholder is left in the cask" ;;
esac

if [ -n "$output" ]; then
  printf '%s\n' "$cask" > "$output"
  echo "update-cask: wrote $output for $version" >&2
else
  printf '%s\n' "$cask"
fi
