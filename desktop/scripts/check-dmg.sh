#!/usr/bin/env bash
# Checks a built bunki disk image before anyone downloads it. It attaches the
# image read-only and checks the bunki.app inside: the signature verifies and
# is ad-hoc, the app, its Electron framework and the bundled bunki-core are
# all built for the given architecture, bunki-core has the page embedded and
# was built from the given commit, Info.plist names the bundle id and macOS
# 15.0 as the minimum, the app archive holds the tool-check and stopped-core
# pages, and the runtime's fuses are set as electron-builder.yml sets them
# (scripts/check-fuses.mjs). The fuses are written before signing, so the
# signature check covers them. Every failure is reported, not only the first.
#
# Runs on macOS (hdiutil, codesign, lipo, PlistBuddy), from any directory,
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
  arm64) mach=arm64 goarch=arm64 ;;
  x64) mach=x86_64 goarch=amd64 ;;
  *)
    echo "check-dmg: architecture must be arm64 or x64, not $arch" >&2
    exit 2
    ;;
esac
desktop=$(cd "$(dirname "$0")/.." && pwd)
status=0

fail() {
  echo "check-dmg: $*" >&2
  status=1
}

if [ ! -s "$dmg" ]; then
  echo "check-dmg: $dmg is missing or empty" >&2
  exit 1
fi

if ! hdiutil verify -quiet "$dmg"; then
  echo "check-dmg: $dmg doesn't pass hdiutil verify" >&2
  exit 1
fi

mnt=$(mktemp -d)
attached=0
cleanup() {
  if [ "$attached" -eq 1 ]; then
    hdiutil detach -quiet "$mnt" || hdiutil detach -quiet -force "$mnt" || true
  fi
  rmdir "$mnt" 2>/dev/null || true
}
trap cleanup EXIT
hdiutil attach -readonly -nobrowse -noautoopen -quiet -mountpoint "$mnt" "$dmg"
attached=1

app="$mnt/bunki.app"
if [ ! -d "$app" ]; then
  echo "check-dmg: $dmg doesn't hold bunki.app" >&2
  exit 1
fi
exe="$app/Contents/MacOS/bunki"
framework="$app/Contents/Frameworks/Electron Framework.framework/Electron Framework"
core="$app/Contents/Resources/bunki-core"
plist="$app/Contents/Info.plist"
for path in "$exe" "$framework" "$core" "$plist" "$app/Contents/Resources/app.asar"; do
  [ -e "$path" ] || fail "bunki.app doesn't hold ${path#"$app"/}"
done

# The signature: the whole bundle, nested code included, and bunki-core on
# its own, each verified strictly and each ad-hoc.
codesign --verify --deep --strict "$app" || fail "the signature of bunki.app doesn't verify"
details=$(codesign -dv "$app" 2>&1 || true)
grep -qx 'Signature=adhoc' <<<"$details" || fail "bunki.app isn't ad-hoc signed"
if [ -f "$core" ]; then
  codesign --verify --strict "$core" || fail "the signature of bunki-core doesn't verify"
  details=$(codesign -dv "$core" 2>&1 || true)
  grep -qx 'Signature=adhoc' <<<"$details" || fail "bunki-core isn't ad-hoc signed"
fi

# Each binary holds exactly the image's architecture.
for path in "$exe" "$framework" "$core"; do
  [ -f "$path" ] || continue
  got=$(lipo -archs "$path" 2>/dev/null || echo unreadable)
  [ "$got" = "$mach" ] || fail "${path#"$app"/} is $got, not $mach"
done

if [ -f "$core" ]; then
  info=$(go version -m "$core" 2>&1) || fail "go version -m can't read bunki-core"
  grep -qx $'\tbuild\tGOOS=darwin' <<<"$info" || fail "bunki-core isn't a macOS build"
  grep -qx $'\tbuild\tGOARCH='"$goarch" <<<"$info" || fail "bunki-core isn't built for GOARCH=$goarch"
  grep -qx $'\tbuild\t-tags=embedui' <<<"$info" || fail "bunki-core wasn't built with -tags=embedui"
  grep -qx $'\tbuild\tvcs.revision='"$commit" <<<"$info" || fail "bunki-core wasn't built from commit $commit"
fi

if [ -f "$plist" ]; then
  minimum=$(/usr/libexec/PlistBuddy -c 'Print :LSMinimumSystemVersion' "$plist" 2>/dev/null || true)
  [ "$minimum" = "15.0" ] || fail "Info.plist's LSMinimumSystemVersion is '$minimum', not 15.0"
  bundle=$(/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' "$plist" 2>/dev/null || true)
  [ "$bundle" = "dev.tsukumogami.bunki" ] || fail "Info.plist's CFBundleIdentifier is '$bundle', not dev.tsukumogami.bunki"
fi

if [ -f "$framework" ]; then
  if ! (cd "$desktop" && node scripts/check-fuses.mjs "$app") >&2; then
    fail "the fuses of bunki.app aren't set as electron-builder.yml sets them"
  fi
fi

asar="$app/Contents/Resources/app.asar"
if [ -f "$asar" ]; then
  listing=
  if ! listing=$(cd "$desktop" && node -e 'console.log(require("@electron/asar").listPackage(process.argv[1]).join("\n"))' "$asar"); then
    fail "app.asar can't be read"
  fi
  for page in /dist/pages/tool-check.html /dist/pages/core-stopped.html; do
    grep -qx "$page" <<<"$listing" || fail "app.asar doesn't hold ${page#/}"
  done
fi

if [ "$status" -eq 0 ]; then
  echo "check-dmg: $dmg holds an ad-hoc signed $mach bunki.app for macOS 15.0 with its fuses set, the pages and an embedded bunki-core from $commit"
fi
exit "$status"
