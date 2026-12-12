#!/usr/bin/env bash
# Writes <dir>/checksums.txt: one "<sha256>  <name>" line for every other
# regular file in <dir>, sorted by name, in the format sha256sum --check
# reads. A release publishes one such file covering every asset; install.sh
# checks its download against it.
#
# Usage: checksums.sh <dir>
set -euo pipefail

if [ "$#" -ne 1 ] || [ ! -d "$1" ]; then
  echo "usage: checksums.sh <dir>" >&2
  exit 2
fi
dir=$1

if command -v sha256sum > /dev/null 2>&1; then
  sum() { sha256sum "$1" | awk '{ print $1 }'; }
elif command -v shasum > /dev/null 2>&1; then
  sum() { shasum -a 256 "$1" | awk '{ print $1 }'; }
else
  echo "checksums: neither sha256sum nor shasum is installed" >&2
  exit 1
fi

export LC_ALL=C
out="$dir/checksums.txt"
tmp="$out.new"
: > "$tmp"
count=0
for path in "$dir"/*; do
  name=${path##*/}
  [ -f "$path" ] || continue
  [ "$name" = checksums.txt ] && continue
  [ "$name" = checksums.txt.new ] && continue
  case "$name" in
    *[[:space:]]*)
      echo "checksums: $name has white space in its name" >&2
      rm -f "$tmp"
      exit 1
      ;;
  esac
  printf '%s  %s\n' "$(sum "$path")" "$name" >> "$tmp"
  count=$((count + 1))
done
if [ "$count" -eq 0 ]; then
  echo "checksums: $dir holds no files" >&2
  rm -f "$tmp"
  exit 1
fi
mv "$tmp" "$out"
echo "checksums: wrote $out with $count lines"
