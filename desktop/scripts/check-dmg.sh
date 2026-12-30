#!/usr/bin/env bash
# Checks a built bunki macOS disk image before anyone downloads it. It
# attaches the image read-only at a mount point of its own, kept out of
# Finder, and checks what a person sees when they open it: bunki.app beside
# an Applications link to /Applications, to drag the app onto. Then it runs
# every check scripts/check-zip.sh makes of an app (signature, architecture,
# bunki-core's build and commit, Info.plist, pages, toolkit minimums, fuses,
# nothing turning the sandbox off) on the mounted bunki.app, through its
# --app mode. The image is detached however the script ends, so a failed
# check leaves nothing attached. Every failure is reported, not only the
# first. The attach and detach go through hdiutil-retry.sh, which tries again
# while hdiutil says the image is busy and says which hdiutil command failed
# for good and why. An image that is only unmounted by then is detached by its
# path.
#
# Runs on macOS (hdiutil, and what check-zip.sh needs), from any directory,
# with Go and the desktop app's node_modules installed.
#
# Usage: check-dmg.sh <dmg> <arm64|x64> <commit>
set -euo pipefail

if [ "$#" -ne 3 ]; then
  echo "usage: check-dmg.sh <dmg> <arm64|x64> <commit>" >&2
  exit 2
fi
dmg=$1
arch=$2
commit=$3
case "$arch" in
  arm64 | x64) ;;
  *)
    echo "check-dmg: architecture must be arm64 or x64, not $arch" >&2
    exit 2
    ;;
esac
scripts=$(cd "$(dirname "$0")" && pwd)
status=0

fail() {
  echo "check-dmg: $*" >&2
  status=1
}

if [ ! -f "$dmg" ] || [ ! -s "$dmg" ]; then
  echo "check-dmg: $dmg is missing or empty" >&2
  exit 1
fi

# The path hdiutil info should list, with no link in it.
if ! image=$(realpath "$dmg"); then
  echo "check-dmg: the full path of $dmg can't be read" >&2
  exit 1
fi

# mktemp -d makes the folder readable by its owner alone, so nothing else
# reaches the image through it.
mount=$(mktemp -d)
attached=0
listed=0
# shellcheck disable=SC2317,SC2329 # the EXIT trap below runs it (older shellcheck says SC2317, newer SC2329)
detach() {
  if [ "$attached" -eq 1 ]; then
    # The last one is for an image that isn't mounted there any more though its
    # disk is still attached. It needs the path hdiutil info lists: by another
    # one the image would count as gone.
    if ! "$scripts/hdiutil-retry.sh" detach "$mount" > /dev/null &&
      ! "$scripts/hdiutil-retry.sh" detach -force "$mount" > /dev/null &&
      { [ "$listed" -eq 0 ] || ! "$scripts/hdiutil-retry.sh" detach-image "$image" > /dev/null; }; then
      echo "check-dmg: $dmg is still attached, at $mount or only unmounted" >&2
      exit 1
    fi
  fi
  rmdir "$mount" 2> /dev/null || true
}
trap 'detach' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

if ! "$scripts/hdiutil-retry.sh" attach -readonly -nobrowse -noautoopen -mountpoint "$mount" "$dmg" > /dev/null; then
  echo "check-dmg: $dmg doesn't attach with hdiutil" >&2
  exit 1
fi
attached=1
if ! images=$("$scripts/hdiutil-retry.sh" list-images 2> /dev/null); then
  echo "check-dmg: hdiutil info can't be read after the attach, so $image can't be detached by its path" >&2
elif grep -qxF -e "$image" <<< "$images"; then
  listed=1
else
  echo "check-dmg: hdiutil info doesn't list $image after the attach, so it can't be detached by its path" >&2
fi

app="$mount/bunki.app"
if [ -L "$app" ] || [ ! -d "$app" ]; then
  fail "$dmg doesn't hold bunki.app"
fi
link="$mount/Applications"
if [ ! -L "$link" ]; then
  fail "$dmg doesn't hold an Applications link"
elif [ "$(readlink "$link")" != /Applications ]; then
  fail "$dmg's Applications link points to $(readlink "$link"), not /Applications"
fi

if [ -d "$app" ] && [ ! -L "$app" ]; then
  "$scripts/check-zip.sh" --app "$app" "$arch" "$commit" || status=1
fi

if [ "$status" -eq 0 ]; then
  echo "check-dmg: $dmg holds bunki.app beside an Applications link, and the app passes check-zip.sh"
fi
exit "$status"
