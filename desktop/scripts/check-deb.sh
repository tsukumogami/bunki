#!/usr/bin/env bash
# Checks a built bunki deb before anyone downloads it: its control Version
# must be DEB_VERSION, it must hold the AppArmor profile for /opt/bunki/bunki,
# the chrome-sandbox helper and the toolkit-minimums file, its prerm, not its
# postrm, must drop the bunki alternative, the bunki binary's
# fuses must be set as electron-builder.yml sets them
# (scripts/check-fuses.mjs), the bunki-core inside it must be an amd64 build
# with the page embedded, made from the given commit, the launcher icons
# under /usr/share/icons/hicolor must be the ones `npm run build` drew into
# dist/icons, every size, and no file under /opt/bunki may turn Chromium's
# sandbox off (no-sandbox or ELECTRON_DISABLE_SANDBOX).
#
# Runs from any directory, with Go and the desktop app's node_modules
# installed.
#
# Usage: DEB_VERSION=<deb-version> check-deb.sh <deb> <commit>
#
# DEB_VERSION is read from the environment: the version the deb must carry,
# as packaging/deb-version.sh prints it (release.yml and ci.yml set it).
set -euo pipefail

if [ "$#" -ne 2 ] || [ -z "${DEB_VERSION:-}" ]; then
  echo "usage: DEB_VERSION=<deb-version> check-deb.sh <deb> <commit>" >&2
  exit 2
fi
deb=$1
commit=$2
desktop=$(cd "$(dirname "$0")/.." && pwd)
status=0

fail() {
  echo "check-deb: $*" >&2
  status=1
}

if [ ! -s "$deb" ]; then
  echo "check-deb: $deb is missing or empty" >&2
  exit 1
fi

version=$(dpkg-deb -f "$deb" Version)
if [ "$version" != "$DEB_VERSION" ]; then
  fail "$deb carries Version $version, not $DEB_VERSION"
fi

contents=$(dpkg-deb -c "$deb")
for path in ./opt/bunki/bunki ./opt/bunki/chrome-sandbox ./opt/bunki/resources/apparmor-profile ./opt/bunki/resources/bunki-core ./opt/bunki/resources/toolkit-minimums; do
  if ! grep -q " ${path}\$" <<<"$contents"; then
    fail "$deb doesn't hold $path"
  fi
done

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
dpkg-deb -x "$deb" "$work"

# The bunki alternative is dropped in prerm, while /opt/bunki/bunki exists;
# dropping it in postrm, after the files are gone, makes update-alternatives
# warn on every remove.
dpkg-deb -e "$deb" "$work/DEBIAN"
if ! grep -q '^ *update-alternatives --remove bunki /opt/bunki/bunki$' "$work/DEBIAN/prerm" 2> /dev/null; then
  fail "the deb's prerm doesn't drop the bunki alternative"
fi
if grep -q '^[^#]*update-alternatives --remove' "$work/DEBIAN/postrm" 2> /dev/null; then
  fail "the deb's postrm drops the bunki alternative after its files are gone"
fi

profile="$work/opt/bunki/resources/apparmor-profile"
if [ -f "$profile" ]; then
  if ! grep -q '"/opt/bunki/bunki"' "$profile" || ! grep -q 'userns,' "$profile"; then
    fail "the AppArmor profile doesn't give /opt/bunki/bunki user namespaces"
  fi
fi

app="$work/opt/bunki/bunki"
if [ -f "$app" ]; then
  if ! (cd "$desktop" && node scripts/check-fuses.mjs "$app") >&2; then
    fail "the fuses of /opt/bunki/bunki aren't set as electron-builder.yml sets them"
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

# The launcher icons: each size scripts/make-icon.mjs drew, byte for byte.
drawn=0
for icon in "$desktop"/dist/icons/*x*.png; do
  [ -f "$icon" ] || continue
  drawn=$((drawn + 1))
  size=$(basename "$icon" .png)
  installed="$work/usr/share/icons/hicolor/$size/apps/bunki.png"
  if [ ! -f "$installed" ]; then
    fail "$deb doesn't hold /usr/share/icons/hicolor/$size/apps/bunki.png"
  elif ! cmp -s "$icon" "$installed"; then
    fail "/usr/share/icons/hicolor/$size/apps/bunki.png isn't the icon the build drew ($icon)"
  fi
done
[ "$drawn" -gt 0 ] || fail "there are no icons in $desktop/dist/icons to compare; run npm run build"

# Nothing installed may start bunki without Chromium's sandbox. Compiled
# files are skipped: Chromium's own code names the no-sandbox switch and
# ELECTRON_DISABLE_SANDBOX, so the bunki binary always holds both strings,
# and what turns the sandbox off is a script, a launcher entry or app code
# passing them, which are scanned here, app.asar and the deb's own launcher
# entry included.
while IFS= read -r -d '' file; do
  [ "$(head -c 4 "$file" | od -An -c | tr -d ' ')" = '177ELF' ] && continue
  if grep -q -a -e 'no-sandbox' -e 'ELECTRON_DISABLE_SANDBOX' "$file"; then
    fail "${file#"$work"} turns the sandbox off (it holds no-sandbox or ELECTRON_DISABLE_SANDBOX)"
  fi
done < <(find "$work/opt/bunki" "$work/usr/share/applications" -type f -print0 2> /dev/null)

if [ "$status" -eq 0 ]; then
  echo "check-deb: $deb carries Version $DEB_VERSION and holds the AppArmor profile, chrome-sandbox, a prerm that drops the bunki alternative, a bunki with its fuses set, an amd64 embedded bunki-core from $commit and the launcher icons the build drew, and nothing under /opt/bunki or in its launcher entry turns the sandbox off"
fi
exit "$status"
