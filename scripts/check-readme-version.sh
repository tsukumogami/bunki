#!/usr/bin/env bash
# check-readme-version.sh - hold the README's named release to the one being cut
#
# The README's Status section names the release it describes as a link ending
# /releases/tag/v<version>. prepare-release.yml runs this on the commit being
# released before it pushes a tag, and release.yml runs it on the tagged
# commit before it builds anything, so no release goes out with a README that
# names another one.
#
# Only the first such link between the Status heading and the next heading of
# any level counts. The version given has to have the form release.yml accepts,
# and it's only ever compared as text: never run, and never used as a pattern.
#
# Usage: scripts/check-readme-version.sh <version> (from the repository root)
#   <version> has no leading v: 0.10.0, or 0.10.0-rc.1
# Exit: 0 the README names that version; 1 it names another, or none; 2 usage,
# a version that isn't one, or no README.md.
set -euo pipefail
export LC_ALL=C

readme=README.md

if [ "$#" -ne 1 ]; then
  echo "usage: check-readme-version.sh <version>" >&2
  exit 2
fi
version=$1
# The same form release.yml's version job accepts.
if ! [[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]]; then
  printf "check-readme-version: %q isn't <major>.<minor>.<patch>, with an optional -suffix\n" "$version" >&2
  exit 2
fi
if [ ! -f "$readme" ]; then
  echo "check-readme-version: no $readme in $PWD" >&2
  exit 2
fi

if ! grep -Eq '^## Status[[:space:]]*$' "$readme"; then
  echo "check-readme-version: $readme has no \"## Status\" heading, so it names no release" >&2
  exit 1
fi

# The address of each markdown link in the section, one per line, then the
# first that names a release. awk reads its whole input, so nothing upstream
# of it is cut short under pipefail.
named=$(awk '
  /^#+[[:space:]]/ { on = ($0 ~ /^## Status[[:space:]]*$/); next }
  on {
    while (match($0, /\]\([^)[:space:]]*\)/)) {
      print substr($0, RSTART + 2, RLENGTH - 3)
      $0 = substr($0, RSTART + RLENGTH)
    }
  }' "$readme" | awk '
  !found && /\/releases\/tag\/v[^\/]*$/ { sub(/^.*\/releases\/tag\/v/, ""); print; found = 1 }')

if [ -z "$named" ]; then
  echo "check-readme-version: $readme has no link ending /releases/tag/v<version> under its Status heading" >&2
  exit 1
fi
if [ "$named" != "$version" ]; then
  printf 'check-readme-version: the README names %s, and this release is %s; change the link under Status in a pull request before the release\n' "$named" "$version" >&2
  exit 1
fi
echo "check-readme-version: the README names $version"
