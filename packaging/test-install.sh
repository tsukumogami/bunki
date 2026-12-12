#!/usr/bin/env bash
# pass and fail below always return 0, so `test && pass || fail` is safe.
# shellcheck disable=SC2015
#
# Runs install.sh against packages built on this machine, through
# BUNKI_DOWNLOAD_BASE, with a checksums.txt made here, in a scratch HOME. It
# never launches the app. It checks:
#
# - an install puts the files where install.sh says (on Linux the version
#   folder, the current link, the launcher entry and the icon, also under
#   XDG_DATA_HOME when that's set; on macOS ~/Applications/bunki.app as a
#   real copy whose signature verifies), and writes no shell startup file;
# - a second install over the first works;
# - a niwa older than the minimum is reported, a new enough one found, and
#   neither stops the install;
# - --uninstall removes what was installed and keeps the app's data folder,
#   and --uninstall --purge removes that too;
# - a tampered package, a checksums.txt without the package's line and a
#   system with neither sha256sum nor shasum all fail with nothing installed;
# - a version that is neither a release's nor a commit's, and a plain-HTTP
#   download address, are refused;
# - --purge without --uninstall and an unknown option are refused.
#
# Usage: test-install.sh <folder holding the package for this system> <version>
set -euo pipefail

if [ "$#" -ne 2 ]; then
  echo "usage: test-install.sh <package folder> <version>" >&2
  exit 2
fi
packages=$(cd "$1" && pwd)
version=$2
repo=$(cd "$(dirname "$0")/.." && pwd)
installer="$repo/install.sh"

case "$(uname -s)" in
  Darwin)
    platform=macos
    case "$(uname -m)" in
      arm64) arch=arm64 ;;
      *) arch=x64 ;;
    esac
    if [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || true)" = "1" ]; then
      arch=arm64
    fi
    artifact="bunki-$version-macos-$arch.zip"
    ;;
  Linux)
    platform=linux
    artifact="bunki-$version-linux-x64.tar.gz"
    ;;
  *)
    echo "test-install: no test for $(uname -s)" >&2
    exit 2
    ;;
esac
[ -s "$packages/$artifact" ] || {
  echo "test-install: $packages/$artifact is missing" >&2
  exit 2
}

work=$(mktemp -d "${TMPDIR:-/tmp}/bunki-install-test.XXXXXX")
trap 'rm -rf "$work"' EXIT
failures=0

pass() {
  echo "ok: $*"
}

fail() {
  echo "FAIL: $*" >&2
  failures=$((failures + 1))
}

# The served folder: the package and a checksums.txt made here.
serve="$work/serve"
mkdir "$serve"
cp "$packages/$artifact" "$serve/"
"$repo/packaging/checksums.sh" "$serve" > /dev/null

# A scratch HOME per case. XDG variables from the caller would point outside
# it, so they're unset for every run.
new_home() {
  local h
  h=$(mktemp -d "$work/home.XXXXXX")
  printf '%s\n' "$h"
}

# run_installer <home> <base> <output file> [args...]: runs install.sh as
# `curl ... | bash` would, with HOME, PATH and the BUNKI_ variables set by
# the test, and extra VAR=value pairs from EXTRA_ENV. PATH is the system's
# alone, so a niwa the caller has installed isn't found through it.
run_installer() {
  local h=$1 base=$2 out=$3
  shift 3
  # shellcheck disable=SC2086 # EXTRA_ENV is a list of VAR=value words
  env -u XDG_DATA_HOME -u XDG_CONFIG_HOME -u BUNKI_VERSION -u BUNKI_DOWNLOAD_BASE \
    HOME="$h" PATH="${TEST_PATH:-/usr/bin:/bin:/usr/sbin:/sbin}" BUNKI_VERSION="${BUNKI_VERSION_OVERRIDE:-$version}" BUNKI_DOWNLOAD_BASE="$base" ${EXTRA_ENV:-} \
    bash -s -- "$@" < "$installer" > "$out" 2>&1
}

# expect_installed <home> [data home]
expect_installed() {
  local h=$1 data=${2:-$1/.local/share} rc
  if [ "$platform" = macos ]; then
    local app="$h/Applications/bunki.app"
    if [ -d "$app" ] && [ ! -L "$app" ]; then pass "bunki.app is a real folder in ~/Applications"; else fail "$app isn't a real folder"; fi
    if codesign --verify --deep --strict "$app"; then pass "the installed bunki.app's signature verifies"; else fail "the installed bunki.app's signature doesn't verify"; fi
    if codesign -dv "$app" 2>&1 | grep -qx 'Signature=adhoc'; then pass "the installed bunki.app is ad-hoc signed"; else fail "the installed bunki.app isn't ad-hoc signed"; fi
    [ -x "$app/Contents/Resources/bunki-core" ] && pass "bunki-core is in the installed app" || fail "bunki-core is missing from the installed app"
    for leftover in "$h/Applications"/.bunki.installing.*; do
      [ -e "$leftover" ] && fail "a staging folder was left: $leftover"
    done
  else
    local root="$data/bunki" desktop="$data/applications/bunki.desktop" icon="$data/icons/hicolor/512x512/apps/bunki.png"
    [ -x "$root/$version/bunki" ] && pass "$root/$version/bunki is there" || fail "$root/$version/bunki is missing"
    [ -x "$root/$version/resources/bunki-core" ] && pass "bunki-core is in the version folder" || fail "bunki-core is missing from the version folder"
    if [ -L "$root/current" ] && [ "$(readlink "$root/current")" = "$version" ]; then pass "current points at $version"; else fail "$root/current doesn't point at $version"; fi
    if grep -qx "Exec=\"$root/current/bunki\"" "$desktop" 2>/dev/null; then pass "the launcher entry runs the current link"; else fail "$desktop has no Exec line for $root/current/bunki"; fi
    grep -qx 'Icon=bunki' "$desktop" 2>/dev/null && pass "the launcher entry names the bunki icon" || fail "$desktop doesn't name the bunki icon"
    if command -v desktop-file-validate > /dev/null && [ -f "$desktop" ]; then
      desktop-file-validate "$desktop" && pass "the launcher entry validates" || fail "$desktop doesn't validate"
    fi
    cmp -s "$icon" "$root/$version/bunki.png" && pass "the icon is in the hicolor 512x512 folder" || fail "$icon isn't the package's icon"
    for leftover in "$root"/.installing.*; do
      [ -e "$leftover" ] && fail "a staging folder was left: $leftover"
    done
  fi
  for rc in .bashrc .bash_profile .profile .zshrc .zshenv .zprofile .config/fish/config.fish; do
    [ -e "$h/$rc" ] && fail "install.sh wrote $h/$rc"
  done
  return 0
}

# expect_not_installed <home> [data home]
expect_not_installed() {
  local h=$1 data=${2:-$1/.local/share} path
  if [ "$platform" = macos ]; then
    path="$h/Applications/bunki.app"
    [ -e "$path" ] && fail "$path is still there" || pass "no bunki.app in ~/Applications"
  else
    for path in "$data/bunki" "$data/applications/bunki.desktop" "$data/icons/hicolor/512x512/apps/bunki.png"; do
      if [ -e "$path" ] || [ -L "$path" ]; then fail "$path is still there"; else pass "no $path"; fi
    done
  fi
}

app_data() {
  if [ "$platform" = macos ]; then
    printf '%s\n' "$1/Library/Application Support/bunki"
  else
    printf '%s\n' "$1/.config/bunki"
  fi
}

fake_niwa() {
  mkdir -p "$1/.tsuku/bin"
  printf '#!/bin/sh\necho "niwa %s"\n' "$2" > "$1/.tsuku/bin/niwa"
  chmod +x "$1/.tsuku/bin/niwa"
}

base="file://$serve"

# The niwa minimum, read from the package's toolkit-minimums as install.sh
# reads it, and a version one step below it.
if [ "$platform" = macos ]; then
  minimums=$(unzip -p "$serve/$artifact" bunki.app/Contents/Resources/toolkit-minimums)
else
  minimums=$(tar -xzOf "$serve/$artifact" "bunki-$version-linux-x64/resources/toolkit-minimums")
fi
minimum=$(printf '%s\n' "$minimums" | awk '$1 == "niwa" { print $2; exit }')
[ -n "$minimum" ] || fail "the package's toolkit-minimums has no niwa line"
IFS=. read -r major minor patch <<EOF
$minimum
EOF
if [ "$patch" -gt 0 ]; then
  too_old="$major.$minor.$((patch - 1))"
elif [ "$minor" -gt 0 ]; then
  too_old="$major.$((minor - 1)).999"
else
  too_old="$((major - 1)).999.999"
fi
echo "niwa minimum $minimum from the package; $too_old is too old"

echo "== install, reinstall, uninstall"
h=$(new_home)
if run_installer "$h" "$base" "$work/out1"; then pass "install exits 0"; else fail "install failed:"; cat "$work/out1" >&2; fi
cat "$work/out1"
expect_installed "$h"
if run_installer "$h" "$base" "$work/out2"; then pass "a second install over the first exits 0"; else fail "the second install failed:"; cat "$work/out2" >&2; fi
expect_installed "$h"
mkdir -p "$(app_data "$h")"
touch "$(app_data "$h")/kept"
if run_installer "$h" "$base" "$work/out3" --uninstall; then pass "--uninstall exits 0"; else fail "--uninstall failed:"; cat "$work/out3" >&2; fi
cat "$work/out3"
expect_not_installed "$h"
[ -f "$(app_data "$h")/kept" ] && pass "--uninstall keeps the app's data" || fail "--uninstall removed the app's data"
if run_installer "$h" "$base" "$work/out4" --uninstall --purge; then pass "--uninstall --purge exits 0"; else fail "--uninstall --purge failed:"; cat "$work/out4" >&2; fi
[ -e "$(app_data "$h")" ] && fail "--purge left $(app_data "$h")" || pass "--purge removes the app's data"

echo "== niwa too old, then new enough"
h=$(new_home)
fake_niwa "$h" "$too_old"
if run_installer "$h" "$base" "$work/out5"; then pass "install with an old niwa exits 0"; else fail "install with an old niwa failed:"; cat "$work/out5" >&2; fi
cat "$work/out5"
grep -q "$h/.tsuku/bin/niwa is $too_old" "$work/out5" && pass "the old niwa is reported" || fail "the old niwa isn't reported"
grep -q "$minimum" "$work/out5" && pass "the report names the minimum $minimum" || fail "the report doesn't name the minimum $minimum"
expect_installed "$h"
fake_niwa "$h" 99.0.0
if run_installer "$h" "$base" "$work/out6"; then pass "install with a new niwa exits 0"; else fail "install with a new niwa failed:"; cat "$work/out6" >&2; fi
grep -q "found niwa 99.0.0 at $h/.tsuku/bin/niwa" "$work/out6" && pass "a new enough niwa is found" || fail "the new niwa isn't reported as found"
run_installer "$h" "$base" "$work/out7" --uninstall || fail "--uninstall failed"
expect_not_installed "$h"

if [ "$platform" = linux ]; then
  echo "== XDG_DATA_HOME"
  h=$(new_home)
  EXTRA_ENV="XDG_DATA_HOME=$h/xdg-data" run_installer "$h" "$base" "$work/out8" || { fail "install with XDG_DATA_HOME failed:"; cat "$work/out8" >&2; }
  expect_installed "$h" "$h/xdg-data"
  [ -e "$h/.local/share/bunki" ] && fail "install with XDG_DATA_HOME wrote to ~/.local/share/bunki"
  EXTRA_ENV="XDG_DATA_HOME=$h/xdg-data" run_installer "$h" "$base" "$work/out9" --uninstall || fail "--uninstall with XDG_DATA_HOME failed"
  expect_not_installed "$h" "$h/xdg-data"
fi

echo "== a tampered package"
tampered="$work/tampered"
mkdir "$tampered"
cp "$serve/$artifact" "$serve/checksums.txt" "$tampered/"
printf 'x' >> "$tampered/$artifact"
h=$(new_home)
if run_installer "$h" "file://$tampered" "$work/out10"; then fail "install.sh installed a tampered package"; else pass "a tampered package fails"; fi
cat "$work/out10"
grep -q "SHA-256 of $artifact" "$work/out10" && pass "the failure names the checksum" || fail "the failure doesn't name the checksum"
expect_not_installed "$h"

echo "== a checksums.txt without the package"
nosum="$work/nosum"
mkdir "$nosum"
cp "$serve/$artifact" "$nosum/"
printf '%s  %s\n' 0000000000000000000000000000000000000000000000000000000000000000 other-file > "$nosum/checksums.txt"
h=$(new_home)
if run_installer "$h" "file://$nosum" "$work/out11"; then fail "install.sh installed a package checksums.txt doesn't list"; else pass "a package checksums.txt doesn't list fails"; fi
expect_not_installed "$h"

echo "== neither sha256sum nor shasum"
nosha="$work/nosha-bin"
mkdir "$nosha"
for dir in /usr/bin /bin /usr/sbin /sbin; do
  [ -d "$dir" ] || continue
  for tool in "$dir"/*; do
    name=${tool##*/}
    case "$name" in
      sha256sum | shasum | sha*sum) continue ;;
    esac
    [ -e "$nosha/$name" ] || ln -s "$tool" "$nosha/$name"
  done
done
h=$(new_home)
if TEST_PATH="$nosha" run_installer "$h" "$base" "$work/out12"; then fail "install.sh installed with no checksum tool"; else pass "no checksum tool fails"; fi
cat "$work/out12"
grep -q "neither sha256sum nor shasum" "$work/out12" && pass "the failure names the missing tools" || fail "the failure doesn't name the missing tools"
expect_not_installed "$h"

echo "== refused versions and a plain-HTTP address"
for bad in current ../x 1.2 latest; do
  h=$(new_home)
  if BUNKI_VERSION_OVERRIDE="$bad" run_installer "$h" "$base" "$work/out-version"; then
    fail "the version '$bad' was accepted"
  else
    grep -q "isn't a bunki version" "$work/out-version" && pass "the version '$bad' is refused" || { fail "the version '$bad' failed for another reason:"; cat "$work/out-version" >&2; }
  fi
  expect_not_installed "$h"
done
h=$(new_home)
if run_installer "$h" "http://127.0.0.1:9" "$work/out-http"; then
  fail "a plain-HTTP download address was accepted"
else
  grep -qi 'protocol' "$work/out-http" && pass "a plain-HTTP download address is refused by protocol" || { fail "the plain-HTTP address failed for another reason:"; cat "$work/out-http" >&2; }
fi
expect_not_installed "$h"

echo "== refused options"
h=$(new_home)
run_installer "$h" "$base" "$work/out13" --purge && fail "--purge alone was accepted" || pass "--purge alone is refused"
run_installer "$h" "$base" "$work/out14" --bogus && fail "an unknown option was accepted" || pass "an unknown option is refused"
expect_not_installed "$h"

if [ "$failures" -ne 0 ]; then
  echo "test-install: $failures check(s) failed" >&2
  exit 1
fi
echo "test-install: every check passed for $artifact"
