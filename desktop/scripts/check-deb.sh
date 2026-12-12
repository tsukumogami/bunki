#!/usr/bin/env bash
# Checks a built bunki deb before anyone downloads it: it must hold the
# AppArmor profile for /opt/bunki/bunki and the chrome-sandbox helper, and the
# bunki-core inside it must be an amd64 build with the page embedded, made
# from the given commit.
#
# Usage: check-deb.sh <deb> <commit>
set -euo pipefail

if [ "$#" -ne 2 ]; then
  echo "usage: check-deb.sh <deb> <commit>" >&2
  exit 2
fi
deb=$1
commit=$2
status=0

fail() {
  echo "check-deb: $*" >&2
  status=1
}

if [ ! -s "$deb" ]; then
  echo "check-deb: $deb is missing or empty" >&2
  exit 1
fi

contents=$(dpkg-deb -c "$deb")
for path in ./opt/bunki/bunki ./opt/bunki/chrome-sandbox ./opt/bunki/resources/apparmor-profile ./opt/bunki/resources/bunki-core; do
  if ! grep -q " ${path}\$" <<<"$contents"; then
    fail "$deb doesn't hold $path"
  fi
done

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
dpkg-deb -x "$deb" "$work"

profile="$work/opt/bunki/resources/apparmor-profile"
if [ -f "$profile" ]; then
  if ! grep -q '"/opt/bunki/bunki"' "$profile" || ! grep -q 'userns,' "$profile"; then
    fail "the AppArmor profile doesn't give /opt/bunki/bunki user namespaces"
  fi
fi

core="$work/opt/bunki/resources/bunki-core"
if [ -f "$core" ]; then
  info=$(go version -m "$core")
  grep -qx $'\tbuild\tGOARCH=amd64' <<<"$info" || fail "bunki-core isn't an amd64 build"
  grep -qx $'\tbuild\tGOOS=linux' <<<"$info" || fail "bunki-core isn't a Linux build"
  grep -qx $'\tbuild\t-tags=embedui' <<<"$info" || fail "bunki-core wasn't built with -tags=embedui"
  grep -qx $'\tbuild\tvcs.revision='"$commit" <<<"$info" || fail "bunki-core wasn't built from commit $commit"
fi

if [ "$status" -eq 0 ]; then
  echo "check-deb: $deb holds the AppArmor profile, chrome-sandbox and an amd64 embedded bunki-core from $commit"
fi
exit "$status"
