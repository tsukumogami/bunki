#!/usr/bin/env bash
# Packages one architecture's macOS zip and disk image with npm run
# package:mac:<arch>, and runs that command once more when the tool that makes
# the image failed.
#
# electron-builder makes the image with dmgbuild, which calls hdiutil itself.
# hdiutil now and then says an image is busy on a hosted runner, and dmgbuild
# gives up at once on everything but a detach. It also loses hdiutil's exit
# code, so a busy image can't be told from any other dmgbuild failure: each of
# them gets the second run, and one that lasts ends one run later. A failure of
# anything else ends at once.
#
# A dmgbuild failure is known by the line electron-builder prints for it,
# "<path>/dmgbuild process failed <code>". package-mac_test.sh gets that line
# from the installed builder-util, so an upgrade that words it another way
# fails there.
#
# The second run starts clean: this build's image is detached if it's still
# attached, and its app folder, zip and images are removed. The other
# architecture's stay. If that fails there's no second run. The repeat is
# a warning on the run's page with dmgbuild's last lines. The exit code is
# always that of the last npm run.
#
# Run from any folder, with BUNKI_VERSION set. Further arguments go to
# electron-builder.
#
# Usage: package-mac.sh <arm64|x64> [electron-builder argument...]
set -euo pipefail

usage() {
  echo "usage: package-mac.sh <arm64|x64> [electron-builder argument...]" >&2
  exit 2
}
[ "$#" -gt 0 ] || usage
arch=$1
shift
# The folder electron-builder keeps the app in, without a suffix for x64.
case "$arch" in
  arm64) app_folder=mac-arm64 ;;
  x64) app_folder=mac ;;
  *) usage ;;
esac
if [ -z "${BUNKI_VERSION:-}" ]; then
  echo "package-mac: BUNKI_VERSION must be set; it names the packages" >&2
  exit 2
fi

scripts=$(cd "$(dirname "$0")" && pwd)
cd "$scripts/.."
name="bunki-${BUNKI_VERSION}-macos-${arch}"
output=$(mktemp "${TMPDIR:-/tmp}/package-mac.XXXXXX")
trap 'rm -f "$output"' EXIT

# One run of the package script, its output shown and kept in $output. What it
# writes to stderr comes out on stdout, so the two stay in order.
package() {
  local code
  set +e
  npm run "package:mac:$arch" -- "$@" 2>&1 | tee "$output"
  code=${PIPESTATUS[0]}
  set -e
  return "$code"
}

# dmgbuild's last lines on one line, written as an annotation needs them:
# what follows electron-builder's line about the failure, up to its stack
# trace, which says it all again. The indented lines of dmgbuild's own Python
# traceback are left out, or they would push out what hdiutil said, and so is
# a line's second copy: builder-util puts stderr into its error twice.
last_lines() {
  sed $'s/\x1b\\[[0-9;]*m//g' "$output" |
    awk '/\/dmgbuild process failed / { on = 1 } on && /failedTask=/ { exit } on && /^[^ \t]/ && !seen[$0]++ { print }' |
    tail -n 4 |
    sed 's/%/%25/g' |
    awk '{ printf "%s%s", (NR > 1 ? "%0A" : ""), $0 }'
}

# The path of each attached image of this build: the finished one, or the
# temporary release/.temp<random><name>.dmg that dmgbuild fills first. Nothing
# else in release/ is, whatever its name ends in.
attached() {
  local folder images
  folder=$(cd release && pwd -P) || return 1
  images=$("$scripts/hdiutil-retry.sh" list-images) || return 1
  FOLDER="$folder/" IMAGE="$name.dmg" awk '
    function ends_with(text, end) { return substr(text, length(text) - length(end) + 1) == end }
    index($0, ENVIRON["FOLDER"]) == 1 {
      file = substr($0, length(ENVIRON["FOLDER"]) + 1)
      if (file == ENVIRON["IMAGE"] || (file ~ /^\.temp[^\/]*$/ && ends_with(file, ENVIRON["IMAGE"]))) print
    }
  ' <<< "$images"
}

# Called under `if !`, where set -e is off, so here and in attached() each
# step that may fail says so itself. Each image is detached by its path, since
# its disk's number can go to another image between two tries.
clean() {
  local images image
  images=$(attached) || return 1
  while IFS= read -r image; do
    [ -n "$image" ] || continue
    # Not to read the rest of the list as its own input.
    "$scripts/hdiutil-retry.sh" detach-image "$image" < /dev/null || return 1
  done <<< "$images"
  rm -rf "release/$app_folder" "release/$name".* release/.temp*"$name.dmg"
}

code=0
package "$@" || code=$?
if [ "$code" -eq 0 ] || ! grep -q '/dmgbuild process failed ' "$output"; then
  exit "$code"
fi
if ! clean; then
  echo "::error title=dmgbuild failed::What it left couldn't be removed, so the $arch packages aren't built again.%0A$(last_lines)"
  exit "$code"
fi
echo "::warning title=dmgbuild failed::Building the $arch packages once more. Its last lines:%0A$(last_lines)"
package "$@"
