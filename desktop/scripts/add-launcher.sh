#!/usr/bin/env bash
# Adds bunki-launcher to the Linux tarball electron-builder wrote, after the
# build: it unpacks bunki-<version>-linux-x64.tar.gz into a scratch folder,
# copies desktop/linux/bunki-launcher to bunki-<version>-linux-x64/bunki-launcher
# with mode 0755, and repacks it to the same path with every entry owned by
# uid 0 and gid 0. Only the tarball gets the launcher: electron-builder makes
# the deb and the tarball from one app folder, so adding it there would put
# it in the deb too, which installs an AppArmor profile and must keep the
# sandbox on. scripts/check-tar.sh then checks the repacked tarball.
#
# Refuses a file not named bunki-*-linux-x64.tar.gz and one that already
# holds bunki-launcher. Needs GNU tar. Runs from any directory.
#
# Usage: add-launcher.sh <tar.gz>
set -euo pipefail

if [ "$#" -ne 1 ]; then
  echo "usage: add-launcher.sh <tar.gz>" >&2
  exit 2
fi
tarball=$1
desktop=$(cd "$(dirname "$0")/.." && pwd)
launcher="$desktop/linux/bunki-launcher"

name=$(basename "$tarball" .tar.gz)
case "$(basename "$tarball")" in
  bunki-*-linux-x64.tar.gz) ;;
  *)
    echo "add-launcher: $tarball isn't named bunki-<version>-linux-x64.tar.gz" >&2
    exit 1
    ;;
esac
if [ ! -s "$tarball" ]; then
  echo "add-launcher: $tarball is missing or empty" >&2
  exit 1
fi
# The listing is read whole first: grep -q stopping early would fail tar
# with a broken pipe and, under pipefail, hide the match.
listing=$(tar -tzf "$tarball")
if grep -qx "$name/bunki-launcher" <<<"$listing"; then
  echo "add-launcher: $tarball already holds $name/bunki-launcher" >&2
  exit 1
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
tar -xzpf "$tarball" -C "$work"
if [ ! -d "$work/$name" ]; then
  echo "add-launcher: $tarball has no top folder $name/" >&2
  exit 1
fi
cp "$launcher" "$work/$name/bunki-launcher"
chmod 0755 "$work/$name/bunki-launcher"
tar -czf "$work/repacked.tar.gz" --numeric-owner --owner=0 --group=0 -C "$work" "$name"
mv "$work/repacked.tar.gz" "$tarball"
echo "add-launcher: added $name/bunki-launcher to $tarball"
