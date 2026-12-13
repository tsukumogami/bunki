#!/usr/bin/env bash
# Prints the version the deb carries for a bunki version: the version with its
# first - replaced by ~, so dpkg sorts a prerelease below its final release
# (0.1.0~rc.1 < 0.1.0~rc.2 < 0.1.0, where 0.1.0-rc.1 would sort above 0.1.0).
# A version without a - comes back unchanged. release.yml's version job and
# ci.yml's desktop job both name the deb with it.
#
# Usage: deb-version.sh <version>
set -euo pipefail

if [ "$#" -ne 1 ] || [ -z "$1" ]; then
  echo "usage: deb-version.sh <version>" >&2
  exit 2
fi
version=$1
# The ~ is quoted: bash tilde-expands an unquoted ~ in the replacement.
printf '%s\n' "${version/-/"~"}"
