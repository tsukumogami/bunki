#!/usr/bin/env bash
# Checks the deb's version scheme: deb-version.sh maps a release version to
# the deb's as release.yml's version job does, and dpkg sorts the mapped
# versions in release order, a prerelease below the release it leads to.
#
# Runs from any directory, with dpkg installed.
#
# Usage: test-deb-version.sh
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
status=0

fail() {
  echo "test-deb-version: $*" >&2
  status=1
}

maps() {
  local got
  got=$("$here/deb-version.sh" "$1")
  [ "$got" = "$2" ] || fail "deb-version.sh $1 printed $got, not $2"
}

sorts_below() {
  dpkg --compare-versions "$1" lt "$2" || fail "dpkg doesn't sort $1 below $2"
}

maps 0.1.0 0.1.0
maps 0.1.0-rc.1 0.1.0~rc.1
maps 0.1.0-rc.2 0.1.0~rc.2

sorts_below 0.1.0~rc.1 0.1.0~rc.2
sorts_below 0.1.0~rc.2 0.1.0
sorts_below "$("$here/deb-version.sh" 0.1.0-rc.1)" "$("$here/deb-version.sh" 0.1.0)"

if "$here/deb-version.sh" > /dev/null 2>&1; then
  fail "deb-version.sh ran without a version"
fi

if [ "$status" -eq 0 ]; then
  echo "test-deb-version: 0.1.0-rc.1 maps to 0.1.0~rc.1, 0.1.0 stays 0.1.0, and dpkg sorts 0.1.0~rc.1 < 0.1.0~rc.2 < 0.1.0"
fi
exit "$status"
