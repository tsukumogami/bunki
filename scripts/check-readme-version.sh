#!/usr/bin/env bash
# check-readme-version.sh - hold the README's named release to the one being cut
#
# The README's Status section names the release it describes as a link ending
# /releases/tag/v<version>. prepare-release.yml runs this on the commit being
# released before it pushes a tag, and release.yml runs it on the tagged
# commit before it builds anything.
#
# A minor or major release (patch 0) and a prerelease need the README to name
# that exact version: the pull request that brings the feature changes it. A
# patch release (patch above 0, no suffix) also passes when the README names an
# earlier release of the same minor version, so a fix can go out without a
# README change. A README that names a newer version never passes, and one that
# names a prerelease covers that prerelease alone.
#
# Only the first such link between the Status heading and the next heading of
# any level counts. The version given has to have the form release.yml accepts,
# and neither it nor the README's is ever run or used as a pattern. Numbers are
# compared only once both versions are plain ones, <major>.<minor>.<patch>.
#
# Usage: scripts/check-readme-version.sh <version> (from the repository root)
#   <version> has no leading v: 0.10.0, or 0.10.0-rc.1
# Exit: 0 the README covers that version; 1 it names one that doesn't, or none;
# 2 usage, a version that isn't one, or no README.md.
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
if [ "$named" = "$version" ]; then
  echo "check-readme-version: the README names $version"
  exit 0
fi

# number <digits>: the same number without leading zeros. Versions are compared
# as digits, never with shell arithmetic, which would read 010 as octal and
# overflow on a long one.
number() {
  local digits=${1#"${1%%[!0]*}"}
  printf '%s\n' "${digits:-0}"
}

# lower <a> <b>: a is the lower of two numbers with no leading zeros.
lower() {
  if [ "${#1}" -ne "${#2}" ]; then
    [ "${#1}" -lt "${#2}" ]
  else
    [[ "$1" < "$2" ]]
  fi
}

plain='^([0-9]+)\.([0-9]+)\.([0-9]+)$'

# covers <named> <series> <patch>: the README's version is a plain one, in the
# same <major>.<minor> series as the patch release and with a lower patch.
covers() {
  [[ "$1" =~ $plain ]] || return 1
  [ "$(number "${BASH_REMATCH[1]}").$(number "${BASH_REMATCH[2]}")" = "$2" ] &&
    lower "$(number "${BASH_REMATCH[3]}")" "$3"
}

needed=$version
if [[ "$version" =~ $plain ]]; then
  series="$(number "${BASH_REMATCH[1]}").$(number "${BASH_REMATCH[2]}")"
  patch=$(number "${BASH_REMATCH[3]}")
  if [ "$patch" != 0 ]; then
    if covers "$named" "$series" "$patch"; then
      echo "check-readme-version: the README names $named, which covers the patch release $version"
      exit 0
    fi
    needed="$version or an earlier $series release with no suffix"
  fi
fi
# %q because nothing has checked the form of the README's version here.
printf 'check-readme-version: the README names %q, which does not cover %s; the link under Status has to name %s, so change it in a pull request before the release\n' "$named" "$version" "$needed" >&2
exit 1
