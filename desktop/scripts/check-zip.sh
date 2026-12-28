#!/usr/bin/env bash
# Checks a built bunki macOS zip before anyone downloads it. It unpacks the
# zip with ditto, as install.sh does, and checks the bunki.app inside: the
# zip holds bunki.app and nothing else, the signature verifies and is ad-hoc,
# the app, its Electron framework, the bundled bunki-core and mac-notify.node
# are all built for the given architecture, bunki-core has the page embedded and was built
# from the given commit, Info.plist names the bundle id and macOS 15.0 as the
# minimum, the app archive holds the tool-check and stopped-core pages, the
# toolkit-minimums file is there, the icon Info.plist names is byte for
# byte the dist/bunki.icns `npm run build` drew, the runtime's fuses are set as
# electron-builder.yml sets them (scripts/check-fuses.mjs), and no file in
# the app turns Chromium's sandbox off. The fuses are written before
# signing, so the signature check covers them. Every failure is reported,
# not only the first.
#
# With --app it checks a bunki.app folder in place instead, with every check
# above but the zip's own: scripts/check-dmg.sh runs it on the app inside a
# mounted disk image.
#
# Runs on macOS (ditto, codesign, lipo, PlistBuddy), from any directory, with
# Go and the desktop app's node_modules installed.
#
# Usage: check-zip.sh <zip> <arm64|x64> <commit>
#        check-zip.sh --app <bunki.app> <arm64|x64> <commit>
set -euo pipefail

usage() {
  echo "usage: check-zip.sh <zip> <arm64|x64> <commit>" >&2
  echo "       check-zip.sh --app <bunki.app> <arm64|x64> <commit>" >&2
  exit 2
}

mode=zip
if [ "$#" -gt 0 ] && [ "$1" = "--app" ]; then
  mode=app
  shift
fi
[ "$#" -eq 3 ] || usage
# What the messages name: the zip, or the app folder.
target=$1
arch=$2
commit=$3
case "$arch" in
  arm64) mach=arm64 goarch=arm64 ;;
  x64) mach=x86_64 goarch=amd64 ;;
  *)
    echo "check-zip: architecture must be arm64 or x64, not $arch" >&2
    exit 2
    ;;
esac
desktop=$(cd "$(dirname "$0")/.." && pwd)
status=0

fail() {
  echo "check-zip: $*" >&2
  status=1
}

if [ "$mode" = zip ]; then
  zip=$target
  if [ ! -s "$zip" ]; then
    echo "check-zip: $zip is missing or empty" >&2
    exit 1
  fi

  work=$(mktemp -d)
  trap 'rm -rf "$work"' EXIT
  if ! ditto -x -k "$zip" "$work"; then
    echo "check-zip: $zip doesn't unpack with ditto" >&2
    exit 1
  fi

  app="$work/bunki.app"
  if [ ! -d "$app" ]; then
    echo "check-zip: $zip doesn't hold bunki.app" >&2
    exit 1
  fi
  for entry in "$work"/* "$work"/.[!.]*; do
    [ -e "$entry" ] || continue
    [ "$entry" = "$app" ] || fail "$zip holds ${entry#"$work"/} beside bunki.app"
  done
else
  app=$target
  if [ -L "$app" ] || [ ! -d "$app" ]; then
    echo "check-zip: $app isn't an app folder" >&2
    exit 1
  fi
fi

exe="$app/Contents/MacOS/bunki"
framework="$app/Contents/Frameworks/Electron Framework.framework/Electron Framework"
core="$app/Contents/Resources/bunki-core"
native="$app/Contents/Resources/mac-notify.node"
plist="$app/Contents/Info.plist"
for path in "$exe" "$framework" "$core" "$native" "$plist" "$app/Contents/Resources/app.asar" "$app/Contents/Resources/toolkit-minimums"; do
  [ -e "$path" ] || fail "bunki.app doesn't hold ${path#"$app"/}"
done

# The signature: the whole bundle, nested code included, and bunki-core and
# mac-notify.node on their own, each verified strictly and each ad-hoc. A zip that lost the
# framework's symbolic links fails here.
codesign --verify --deep --strict "$app" || fail "the signature of bunki.app doesn't verify"
details=$(codesign -dv "$app" 2>&1 || true)
grep -qx 'Signature=adhoc' <<<"$details" || fail "bunki.app isn't ad-hoc signed"
for path in "$core" "$native"; do
  [ -f "$path" ] || continue
  codesign --verify --strict "$path" || fail "the signature of ${path##*/} doesn't verify"
  details=$(codesign -dv "$path" 2>&1 || true)
  grep -qx 'Signature=adhoc' <<<"$details" || fail "${path##*/} isn't ad-hoc signed"
done

# Each binary holds exactly the zip's architecture.
for path in "$exe" "$framework" "$core" "$native"; do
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
  icon=$(/usr/libexec/PlistBuddy -c 'Print :CFBundleIconFile' "$plist" 2>/dev/null || true)
  case "$icon" in
    "") ;;
    *.icns) ;;
    *) icon="$icon.icns" ;;
  esac
  drawn="$desktop/dist/bunki.icns"
  if [ -z "$icon" ]; then
    fail "Info.plist names no CFBundleIconFile"
  elif [ ! -f "$app/Contents/Resources/$icon" ]; then
    fail "bunki.app doesn't hold Contents/Resources/$icon, the icon Info.plist names"
  elif [ ! -f "$drawn" ]; then
    fail "there's no $drawn to compare the app's icon with; run npm run build"
  elif ! cmp -s "$drawn" "$app/Contents/Resources/$icon"; then
    fail "Contents/Resources/$icon isn't the icon the build drew ($drawn)"
  fi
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

minimums="$app/Contents/Resources/toolkit-minimums"
if [ -f "$minimums" ]; then
  grep -Eq '^niwa [0-9]+\.[0-9]+\.[0-9]+ https://' "$minimums" || fail "toolkit-minimums has no niwa line"
fi

# Nothing in the app may start bunki without Chromium's sandbox. Mach-O
# files are skipped: Chromium's own code names the no-sandbox switch and
# ELECTRON_DISABLE_SANDBOX, so Electron's binaries always hold both strings
# and scanning them would fail every app. That leaves a string compiled into
# a binary unseen, the same trade-off scripts/check-deb.sh makes by skipping
# ELF files. What turns the sandbox off in practice is a script, a property
# list or app code passing them, which are scanned here, app.asar included.
# The scan fails closed: the file list is written first and find's own
# failure stops the check, and a scan that reached no file fails too.
files=$(mktemp)
trap 'rm -rf "${work:-}" "$files"' EXIT
if ! find "$app" -type f -print0 > "$files"; then
  echo "check-zip: can't list the files of bunki.app to scan for the sandbox switches" >&2
  exit 1
fi
scanned=0
while IFS= read -r -d '' file; do
  case "$(head -c 4 "$file" | od -An -tx1 | tr -d ' \n')" in
    feedface | feedfacf | cefaedfe | cffaedfe | cafebabe | bebafeca) continue ;;
  esac
  scanned=$((scanned + 1))
  if grep -q -a -e 'no-sandbox' -e 'ELECTRON_DISABLE_SANDBOX' "$file"; then
    fail "${file#"$app"/} turns the sandbox off (it holds no-sandbox or ELECTRON_DISABLE_SANDBOX)"
  fi
done < "$files"
[ "$scanned" -gt 0 ] || fail "no file in bunki.app but Mach-O binaries was scanned for the sandbox switches"

if [ "$status" -eq 0 ]; then
  echo "check-zip: $target holds an ad-hoc signed $mach bunki.app for macOS 15.0 with its fuses set, bunki's icon, the pages, the toolkit minimums and an embedded bunki-core from $commit, and nothing in it turns the sandbox off"
fi
exit "$status"
