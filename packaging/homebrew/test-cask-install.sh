#!/usr/bin/env bash
# Checks the Homebrew cask with Homebrew itself, against the zips and images
# a build just made, on a Mac:
#
#   test-cask-install.sh <release-folder> <build-version>
#
# <release-folder> holds bunki-<build-version>-macos-{arm64,x64}.{zip,dmg},
# as desktop/release does after both package:mac scripts. The four files are
# copied under the version 0.0.0 (a CI build's own version, and one
# update-cask.sh accepts, which a commit hash isn't), checksums.txt is
# written over them with packaging/checksums.sh, and update-cask.sh fills the
# cask from it. Then, in a local tap made for the run:
#
# - `brew style` and `brew audit --cask` pass on the filled cask. audit runs
#   without --online, so the checks that need the network are skipped: the
#   url and homepage being reachable, livecheck, the GitHub repository checks
#   and the download's signature (--signing). The release's own urls don't
#   exist for 0.0.0, so they can't run here.
# - With its urls pointed at the copied zips (file://), `brew install --cask`
#   puts bunki.app in a scratch Applications folder (--appdir) and `brew
#   uninstall --cask` removes it again.
# - With the SHA-256 of this Mac's architecture changed to a wrong value,
#   `brew install --cask` fails on the mismatch and leaves no bunki.app.
#
# The cask installs the zip; the images are only in checksums.txt, as in a
# release. The tap is removed on exit.
set -euo pipefail

usage() {
  echo "usage: test-cask-install.sh <release-folder> <build-version>" >&2
  exit 2
}

fail() {
  echo "test-cask-install: $*" >&2
  exit 1
}

[ "$#" -eq 2 ] || usage
release=$1
build=$2
version=0.0.0
readonly tap=bunki-ci/local
readonly cask_name="$tap/bunki"
readonly release_base='https://github.com/tsukumogami/bunki/releases/download/v#{version}/'

[ "$(uname -s)" = Darwin ] || fail "this runs on macOS only"
command -v brew > /dev/null || fail "brew isn't installed"
case "$(uname -m)" in
  arm64) block=on_arm ;;
  x86_64) block=on_intel ;;
  *) fail "unknown architecture $(uname -m)" ;;
esac

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
release="$(cd "$release" && pwd)"

# bash 5.2 reads & in a ${var//x/y} replacement as the match; the cask rewrites
# below rely on it being literal. Older bash has no such option.
shopt -u patsub_replacement 2> /dev/null || true

export HOMEBREW_NO_AUTO_UPDATE=1
export HOMEBREW_NO_ANALYTICS=1
export HOMEBREW_NO_ENV_HINTS=1
export HOMEBREW_NO_INSTALL_CLEANUP=1

work=$(mktemp -d)
tapped=0
# shellcheck disable=SC2317,SC2329 # the EXIT trap below runs it (older shellcheck says SC2317, newer SC2329)
cleanup() {
  if [ "$tapped" -eq 1 ]; then
    brew uninstall --cask --force "$cask_name" > /dev/null 2>&1 || true
    brew untap --force "$tap" > /dev/null 2>&1 || true
  fi
  rm -rf "$work"
}
trap 'cleanup' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

assets="$work/assets"
mkdir "$assets"
for arch in arm64 x64; do
  for ext in zip dmg; do
    src="$release/bunki-$build-macos-$arch.$ext"
    [ -s "$src" ] || fail "$src is missing or empty"
    cp "$src" "$assets/bunki-$version-macos-$arch.$ext"
  done
done
"$here/../checksums.sh" "$assets"
"$here/update-cask.sh" "$version" "$assets/checksums.txt" "$work/bunki.rb"

# Read whole first: grep -q stopping early would kill brew with a broken
# pipe and, under pipefail, read a match as no match.
taps=$(brew tap)
if grep -qx "$tap" <<< "$taps"; then
  fail "$tap is already tapped; untap it first"
fi
brew tap-new --no-git "$tap" > /dev/null
tapped=1
# Newer Homebrew refuses to load a cask from a tap nobody trusted ("Refusing
# to load cask ... from untrusted tap"); older Homebrew has no trust command.
if brew trust --help > /dev/null 2>&1; then
  brew trust "$tap"
fi
tap_dir=$(brew --repository "$tap")
mkdir -p "$tap_dir/Casks"
cask_file="$tap_dir/Casks/bunki.rb"

# The cask as a release fills it.
cp "$work/bunki.rb" "$cask_file"
brew style "$cask_file"
brew audit --cask "$cask_name"
echo "test-cask-install: brew style and brew audit --cask pass"

# The same cask downloading the zips copied above.
cask=$(<"$work/bunki.rb")
case $cask in
  *"$release_base"*) ;;
  *) fail "the filled cask has no url under $release_base" ;;
esac
# The replacement is an unquoted variable: macOS's bash 3.2 keeps quotes
# written around it as literal text, and patsub_replacement is off (above),
# so bash 5.2 doesn't read an & in it as the matched text.
local_base="file://$assets/"
local_cask=${cask//"$release_base"/$local_base}
case $local_cask in
  *github.com*/download/*) fail "a url still points at the release" ;;
esac
printf '%s\n' "$local_cask" > "$cask_file"

appdir="$work/Applications"
mkdir "$appdir"
brew install --cask --appdir="$appdir" "$cask_name"
[ -d "$appdir/bunki.app" ] || fail "brew install --cask didn't put bunki.app in $appdir"
echo "test-cask-install: brew install --cask put bunki.app in $appdir"
brew uninstall --cask "$cask_name"
[ ! -e "$appdir/bunki.app" ] || fail "brew uninstall --cask left bunki.app in $appdir"
echo "test-cask-install: brew uninstall --cask removed it"

# One SHA-256, the one this Mac downloads, changed to a wrong value.
right=$(awk -v block="$block" '$1 == block { inside = 1 } inside && $1 == "sha256" { gsub(/"/, "", $2); print $2; exit }' "$cask_file")
[[ "$right" =~ ^[0-9a-f]{64}$ ]] || fail "no SHA-256 under $block in the cask"
wrong=0000000000000000000000000000000000000000000000000000000000000000
[ "$right" != "$wrong" ] || fail "the zip's SHA-256 is the wrong value used here"
printf '%s\n' "${local_cask//"$right"/$wrong}" > "$cask_file"
grep -q "sha256 \"$wrong\"" "$cask_file" || fail "the wrong SHA-256 didn't go in"
if brew install --cask --appdir="$appdir" "$cask_name" > "$work/wrong.log" 2>&1; then
  cat "$work/wrong.log"
  fail "brew install --cask accepted a cask with a wrong SHA-256"
fi
cat "$work/wrong.log"
# Older Homebrew says "SHA256 mismatch", newer "reports different checksum".
grep -qiE 'sha256 mismatch|reports different checksum' "$work/wrong.log" || fail "brew install --cask failed, but not on the SHA-256"
[ ! -e "$appdir/bunki.app" ] || fail "a failed install left bunki.app in $appdir"
if brew list --cask "$cask_name" > /dev/null 2>&1; then
  fail "a failed install left the cask installed"
fi
echo "test-cask-install: a wrong SHA-256 fails the install and leaves nothing behind"
echo "test-cask-install: every check passed"
