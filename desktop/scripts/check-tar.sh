#!/usr/bin/env bash
# Checks a built bunki Linux tarball before anyone downloads it. Everything
# sits under one folder named after the file, bunki-<version>-linux-x64: the
# bunki binary with its fuses set as electron-builder.yml sets them
# (scripts/check-fuses.mjs), the app archive holding the tool-check and
# stopped-core pages, the toolkit-minimums file, an amd64 Linux bunki-core
# with the page embedded built from the given commit, bunki.png as a
# 512x512 PNG, byte for byte the dist/icons/512x512.png `npm run build`
# drew, and bunki.desktop.in, the launcher entry install.sh fills in,
# with its @EXEC@ placeholder, and bunki-launcher, which
# scripts/add-launcher.sh adds after the build: mode 0755 and byte for byte
# desktop/linux/bunki-launcher. Every failure is reported, not only the first.
#
# The repack must leave what electron-builder wrote as it was, so the check
# also pins the layout: every entry is owned by uid 0 and gid 0 (as
# electron-builder writes them and add-launcher.sh repacks them); every
# entry is a file, a folder or a symlink, with no setuid, setgid or sticky
# bit; bunki, chrome-sandbox and resources/bunki-core are mode 0755, since
# a lost execute bit stops the app and an added setuid bit on chrome-sandbox
# would change how it sandboxes; any other file is 0644 or 0755 and every
# folder 0755; and every symlink resolves inside the top folder.
#
# Runs from any directory, with Go and the desktop app's node_modules
# installed.
#
# Usage: check-tar.sh <tar.gz> <commit>
set -euo pipefail

if [ "$#" -ne 2 ]; then
  echo "usage: check-tar.sh <tar.gz> <commit>" >&2
  exit 2
fi
tarball=$1
commit=$2
desktop=$(cd "$(dirname "$0")/.." && pwd)
status=0

fail() {
  echo "check-tar: $*" >&2
  status=1
}

if [ ! -s "$tarball" ]; then
  echo "check-tar: $tarball is missing or empty" >&2
  exit 1
fi

name=$(basename "$tarball" .tar.gz)
case "$name" in
  bunki-*-linux-x64) ;;
  *)
    echo "check-tar: $tarball isn't named bunki-<version>-linux-x64.tar.gz" >&2
    exit 1
    ;;
esac

listing=$(tar -tzf "$tarball")
# One top folder, and nothing outside it.
if grep -qv "^$name/" <<<"$listing"; then
  fail "$tarball holds entries outside $name/"
fi

# Owner, type and mode of every entry, from the archive itself rather than
# from an extracted copy, which would carry this user's ownership and umask.
# electron-builder's tar.gz target already writes every entry as 0/0 with
# the modes pinned in the header (seen in its output when this check was
# written); a failure here after an electron-builder upgrade may be that
# upgrade, not add-launcher.sh.
if ! entries=$(tar -tvzf "$tarball" --numeric-owner); then
  echo "check-tar: $tarball can't be listed" >&2
  exit 1
fi
while read -r perms owner _ _ _ path; do
  link=
  case "$path" in
    *" -> "*)
      link=${path#* -> }
      path=${path%% -> *}
      ;;
  esac
  path=${path%/}
  [ "$owner" = 0/0 ] || fail "$path is owned by $owner, not 0/0"
  case "$perms" in
    -*) kind='file' ;;
    d*) kind='folder' ;;
    l*) kind='symlink' ;;
    *)
      fail "$path is neither a file, a folder nor a symlink ($perms)"
      continue
      ;;
  esac
  case "$perms" in
    *[sStT]*) fail "$path has a setuid, setgid or sticky bit ($perms)" ;;
  esac
  case "$kind:$path" in
    "file:$name/bunki" | "file:$name/chrome-sandbox" | "file:$name/resources/bunki-core" | "file:$name/bunki-launcher")
      [ "$perms" = -rwxr-xr-x ] || fail "$path is $perms, not mode 0755"
      ;;
    file:*)
      case "$perms" in
        -rw-r--r-- | -rwxr-xr-x) ;;
        *) fail "$path is $perms, not mode 0644 or 0755" ;;
      esac
      ;;
    folder:*)
      [ "$perms" = drwxr-xr-x ] || fail "$path is $perms, not mode 0755"
      ;;
    symlink:*)
      # Resolved lexically against the link's folder; it must stay under
      # the top folder.
      case "$link" in
        /*) fail "$path points at the absolute path $link" ;;
        *)
          resolved=$(realpath -m --relative-to=/ "/$(dirname "$path")/$link")
          case "$resolved" in
            "$name"/*) ;;
            *) fail "$path points at $link, outside $name/" ;;
          esac
          ;;
      esac
      ;;
  esac
done <<<"$entries"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
tar -xzf "$tarball" -C "$work"
top="$work/$name"

for path in bunki chrome-sandbox resources/app.asar resources/bunki-core resources/toolkit-minimums bunki.png bunki.desktop.in; do
  [ -f "$top/$path" ] || fail "$tarball doesn't hold $name/$path"
done
[ -x "$top/bunki" ] || fail "$name/bunki isn't executable"

launcher="$top/bunki-launcher"
if [ ! -f "$launcher" ]; then
  fail "$tarball doesn't hold $name/bunki-launcher (scripts/add-launcher.sh adds it)"
elif ! cmp -s "$launcher" "$desktop/linux/bunki-launcher"; then
  fail "$name/bunki-launcher differs from desktop/linux/bunki-launcher"
fi

if [ -f "$top/bunki" ]; then
  if ! (cd "$desktop" && node scripts/check-fuses.mjs "$top/bunki") >&2; then
    fail "the fuses of $name/bunki aren't set as electron-builder.yml sets them"
  fi
fi

asar="$top/resources/app.asar"
if [ -f "$asar" ]; then
  pages=
  if ! pages=$(cd "$desktop" && node -e 'console.log(require("@electron/asar").listPackage(process.argv[1]).join("\n"))' "$asar"); then
    fail "app.asar can't be read"
  fi
  for page in /dist/pages/tool-check.html /dist/pages/core-stopped.html; do
    grep -qx "$page" <<<"$pages" || fail "app.asar doesn't hold ${page#/}"
  done
fi

minimums="$top/resources/toolkit-minimums"
if [ -f "$minimums" ]; then
  grep -Eq '^niwa [0-9]+\.[0-9]+\.[0-9]+ https://' "$minimums" || fail "toolkit-minimums has no niwa line"
fi

core="$top/resources/bunki-core"
if [ -f "$core" ]; then
  info=$(go version -m "$core" 2>&1) || fail "go version -m can't read bunki-core"
  grep -qx $'\tbuild\tGOARCH=amd64' <<<"$info" || fail "bunki-core isn't an amd64 build"
  grep -qx $'\tbuild\tGOOS=linux' <<<"$info" || fail "bunki-core isn't a Linux build"
  grep -qx $'\tbuild\t-tags=embedui' <<<"$info" || fail "bunki-core wasn't built with -tags=embedui"
  grep -qx $'\tbuild\tvcs.revision='"$commit" <<<"$info" || fail "bunki-core wasn't built from commit $commit"
fi

icon="$top/bunki.png"
if [ -f "$icon" ]; then
  # The PNG signature, then the IHDR chunk: width and height, 4 bytes each.
  signature=$(od -An -tx1 -N8 "$icon" | tr -d ' \n')
  [ "$signature" = "89504e470d0a1a0a" ] || fail "bunki.png isn't a PNG"
  size=$(od -An -tu1 -j16 -N8 "$icon" | tr -s ' \n' ' ')
  [ "$size" = " 0 0 2 0 0 0 2 0 " ] || fail "bunki.png isn't 512x512 (IHDR size bytes:$size)"
  drawn="$desktop/dist/icons/512x512.png"
  if [ ! -f "$drawn" ]; then
    fail "there's no $drawn to compare bunki.png with; run npm run build"
  elif ! cmp -s "$drawn" "$icon"; then
    fail "bunki.png isn't the icon the build drew ($drawn)"
  fi
fi

entry="$top/bunki.desktop.in"
if [ -f "$entry" ]; then
  grep -qx 'Exec="@EXEC@"' "$entry" || fail 'bunki.desktop.in has no Exec="@EXEC@" line'
  grep -qx 'Icon=bunki' "$entry" || fail "bunki.desktop.in has no Icon=bunki line"
  if command -v desktop-file-validate > /dev/null; then
    sed 's|@EXEC@|/opt/example/bunki|' "$entry" > "$work/bunki.desktop"
    desktop-file-validate "$work/bunki.desktop" >&2 || fail "bunki.desktop.in, filled in, doesn't pass desktop-file-validate"
  fi
fi

if [ "$status" -eq 0 ]; then
  echo "check-tar: $tarball holds $name/, owned by root with its modes and links as electron-builder wrote them, with a bunki with its fuses set, bunki-launcher at mode 0755, the pages, the toolkit minimums, a 512x512 icon, the launcher entry and an amd64 embedded bunki-core from $commit"
fi
exit "$status"
