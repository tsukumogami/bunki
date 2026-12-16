#!/usr/bin/env bash
# pass and fail below always return 0, so `test && pass || fail` is safe.
# shellcheck disable=SC2015
#
# Runs install.sh against packages built on this machine, through
# BUNKI_DOWNLOAD_BASE, with a checksums.txt made here, in a scratch HOME. It
# never launches the app.
#
# On Linux the package is the .deb, found in the folder by its _amd64.deb
# suffix: it's named by DEB_VERSION, not by the version given here. sudo,
# apt-get and dpkg-query are stand-ins that record each call and keep the
# package's state in a file, so the test runs anywhere and nothing is
# installed on the machine. With BUNKI_TEST_APT=real, as CI sets it, the
# install, the second install and the uninstall use the real sudo, apt-get
# and dpkg-query instead: the .deb is installed on the machine and removed
# again. A stand-in curl in front records every download.
#
# It checks, on Linux:
#
# - a clean install runs `sudo apt-get install -y ./<deb>` from an
#   owner-only folder, after the line about the password prompt, after
#   which dpkg reports bunki installed; sudo runs nothing else; the download
#   address is printed; a second install over the first works;
# - --uninstall runs `sudo apt-get remove -y bunki` and keeps ~/.config/bunki,
#   and --uninstall --purge removes that too; with the real apt, the remove
#   prints no update-alternatives warning and leaves neither /usr/bin/bunki
#   nor /etc/alternatives/bunki;
# - an old per-user copy (version folder, current link, launcher entry,
#   icon) is removed after the install, each path printed, also under
#   XDG_DATA_HOME, with ~/.config/bunki kept; a failing apt-get leaves it;
# - a tampered .deb, a checksums.txt with no _amd64.deb line or with two
#   all fail without calling apt-get;
# - a failing sudo, an aarch64 uname and a PATH without apt-get are refused
#   before any download;
#
# and on macOS:
#
# - an install puts ~/Applications/bunki.app as a real copy whose signature
#   verifies, with no sudo, and a second install works;
# - sw_vers reporting 14.x is refused before any download, 15.x accepted;
# - --uninstall removes the app and keeps its data folder, and
#   --uninstall --purge removes that too;
# - a tampered zip and a checksums.txt without it fail with nothing
#   installed.
#
# On both: a niwa older than the minimum is reported, a new enough one
# found, and neither stops the install; no shell startup file is written;
# no sha256sum or shasum, a version that is neither a release's nor a
# commit's, a plain-HTTP download address, --purge without --uninstall and
# an unknown option are all refused.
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
    debs=()
    for deb in "$packages"/*_amd64.deb; do
      [ -f "$deb" ] && debs+=("${deb##*/}")
    done
    if [ "${#debs[@]}" -ne 1 ]; then
      echo "test-install: $packages should hold exactly one *_amd64.deb, and holds ${#debs[@]}" >&2
      exit 2
    fi
    artifact=${debs[0]}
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
real_apt=false
if [ "$platform" = linux ] && [ "${BUNKI_TEST_APT:-}" = real ]; then
  real_apt=true
  # shellcheck disable=SC2016 # ${Status} is dpkg-query's field
  if [ "$(dpkg-query -W -f='${Status}' bunki 2>/dev/null || true)" = "install ok installed" ]; then
    echo "test-install: the bunki package is already installed here; remove it before a BUNKI_TEST_APT=real run" >&2
    exit 2
  fi
fi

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

# Stand-ins. $work/log holds a curl that records each call in $STUB_LOG and
# runs the real one. $work/fake-apt holds sudo, apt-get and dpkg-query: sudo
# records each call, fails when STUB_SUDO_FAIL=1, and otherwise runs the
# command as the current user; apt-get records each call with the mode of
# the folder it runs in, fails an install when STUB_APT_FAIL=1, and keeps
# the package's state in $STUB_STATE; dpkg-query reads that state.
real_curl=$(command -v curl)
mkdir "$work/log" "$work/fake-apt" "$work/arm" "$work/sw14" "$work/sw15"
cat > "$work/log/curl" << EOF
#!/bin/sh
echo "curl \$*" >> "\$STUB_LOG"
exec "$real_curl" "\$@"
EOF
cat > "$work/fake-apt/sudo" << 'EOF'
#!/bin/sh
echo "sudo $*" >> "$STUB_LOG"
[ "${STUB_SUDO_FAIL:-}" = 1 ] && exit 1
[ "$1" = -v ] && exit 0
exec "$@"
EOF
cat > "$work/fake-apt/apt-get" << 'EOF'
#!/bin/sh
if [ "$(uname -s)" = Darwin ]; then mode=$(stat -f %Lp .); else mode=$(stat -c %a .); fi
echo "apt-get $* mode=$mode" >> "$STUB_LOG"
case "$1" in
  install)
    [ "${STUB_APT_FAIL:-}" = 1 ] && exit 100
    [ "$2" = -y ] && [ -f "$3" ] || exit 100
    touch "$STUB_STATE/installed"
    ;;
  remove)
    rm -f "$STUB_STATE/installed"
    ;;
esac
EOF
cat > "$work/fake-apt/dpkg-query" << 'EOF'
#!/bin/sh
[ -f "$STUB_STATE/installed" ] || exit 1
printf 'install ok installed'
EOF
cat > "$work/arm/uname" << 'EOF'
#!/bin/sh
case "$1" in
  -m) echo aarch64 ;;
  *) echo Linux ;;
esac
EOF
printf '#!/bin/sh\necho 14.6.1\n' > "$work/sw14/sw_vers"
printf '#!/bin/sh\necho 15.1\n' > "$work/sw15/sw_vers"
chmod +x "$work/log/curl" "$work/fake-apt"/* "$work/arm/uname" "$work/sw14/sw_vers" "$work/sw15/sw_vers"

system_path=/usr/bin:/bin:/usr/sbin:/sbin
fake_path="$work/log:$work/fake-apt:$system_path"
# The install, second install and uninstall use the real apt under
# BUNKI_TEST_APT=real.
if [ "$real_apt" = true ]; then
  main_path="$work/log:$system_path"
else
  main_path=$fake_path
fi

# A folder of links to every program on the system's PATH but the ones
# named, for a PATH without them.
path_without() {
  local dir=$1 tool name skip
  shift
  mkdir "$dir"
  for sys in /usr/bin /bin /usr/sbin /sbin; do
    [ -d "$sys" ] || continue
    for tool in "$sys"/*; do
      name=${tool##*/}
      for skip in "$@"; do
        # shellcheck disable=SC2254 # the names are patterns on purpose
        case "$name" in $skip) continue 2 ;; esac
      done
      [ -e "$dir/$name" ] || ln -s "$tool" "$dir/$name"
    done
  done
}

# A scratch HOME, call log and package state per case, exported for the
# stand-ins. XDG variables from the caller would point outside the HOME, so
# they're unset for every run.
new_case() {
  h=$(mktemp -d "$work/home.XXXXXX")
  export STUB_LOG="$h.log" STUB_STATE="$h.state"
  mkdir "$STUB_STATE"
  : > "$STUB_LOG"
}

# run_installer <home> <base> <output file> [args...]: runs install.sh as
# `curl ... | bash` would, with HOME, PATH and the BUNKI_ variables set by
# the test, and extra VAR=value pairs from EXTRA_ENV. PATH is TEST_PATH, the
# system's with the stand-ins in front by default, so a niwa the caller has
# installed isn't found through it.
run_installer() {
  local h=$1 base=$2 out=$3
  shift 3
  # shellcheck disable=SC2086 # EXTRA_ENV is a list of VAR=value words
  env -u XDG_DATA_HOME -u XDG_CONFIG_HOME -u BUNKI_VERSION -u BUNKI_DOWNLOAD_BASE \
    HOME="$h" PATH="${TEST_PATH:-$fake_path}" BUNKI_VERSION="${BUNKI_VERSION_OVERRIDE:-$version}" BUNKI_DOWNLOAD_BASE="$base" ${EXTRA_ENV:-} \
    bash -s -- "$@" < "$installer" > "$out" 2>&1
}

# 0 when the bunki package is installed: by the real dpkg-query, or by the
# stand-in's state.
deb_installed() {
  if [ "$1" = real ]; then
    [ "$(dpkg-query -W -f='${Status}' bunki 2>/dev/null || true)" = "install ok installed" ]
  else
    [ -f "$STUB_STATE/installed" ]
  fi
}

# expect_installed <home> [fake|real]
expect_installed() {
  local h=$1 mode=${2:-fake} rc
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
    deb_installed "$mode" && pass "dpkg reports bunki installed ($mode apt)" || fail "dpkg doesn't report bunki installed ($mode apt)"
    if [ "$mode" = real ]; then
      [ -x /opt/bunki/bunki ] && pass "/opt/bunki/bunki is there" || fail "/opt/bunki/bunki is missing"
    fi
  fi
  for rc in .bashrc .bash_profile .profile .zshrc .zshenv .zprofile .config/fish/config.fish; do
    [ -e "$h/$rc" ] && fail "install.sh wrote $h/$rc"
  done
  return 0
}

# expect_not_installed <home> [fake|real]
expect_not_installed() {
  local h=$1 mode=${2:-fake} path data="$1/.local/share"
  if [ "$platform" = macos ]; then
    path="$h/Applications/bunki.app"
    [ -e "$path" ] && fail "$path is still there" || pass "no bunki.app in ~/Applications"
  else
    deb_installed "$mode" && fail "dpkg reports bunki installed ($mode apt)" || pass "bunki isn't installed ($mode apt)"
    for path in "$data/bunki" "$data/applications/bunki.desktop" "$data/icons/hicolor/512x512/apps/bunki.png"; do
      if [ -e "$path" ] || [ -L "$path" ]; then fail "$path is still there"; else pass "no $path"; fi
    done
  fi
}

# expect_no_download <what>: the case made no download.
expect_no_download() {
  grep -q '^curl ' "$STUB_LOG" && fail "$1 downloaded something" || pass "$1 downloads nothing"
}

# expect_no_apt <what>: the case never ran apt-get.
expect_no_apt() {
  grep -Eq '^(sudo )?apt-get' "$STUB_LOG" && fail "$1 ran apt-get" || pass "$1 never runs apt-get"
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

# old_copy <data home>: lays out the per-user copy an earlier install.sh
# unpacked, and prints its paths.
old_copy() {
  local data=$1
  mkdir -p "$data/bunki/abc1234" "$data/bunki/0.1.0" "$data/applications" "$data/icons/hicolor/512x512/apps"
  touch "$data/bunki/abc1234/bunki" "$data/bunki/0.1.0/bunki" "$data/applications/bunki.desktop" "$data/icons/hicolor/512x512/apps/bunki.png"
  ln -s abc1234 "$data/bunki/current"
  printf '%s\n' "$data/bunki/abc1234" "$data/bunki/0.1.0" "$data/bunki/current" "$data/applications/bunki.desktop" "$data/icons/hicolor/512x512/apps/bunki.png"
}

base="file://$serve"

# The niwa minimum, read from the package's toolkit-minimums as install.sh
# reads it, and a version one step below it.
if [ "$platform" = macos ]; then
  minimums=$(unzip -p "$serve/$artifact" bunki.app/Contents/Resources/toolkit-minimums)
else
  minimums=$(dpkg-deb --fsys-tarfile "$serve/$artifact" | tar -xOf - ./opt/bunki/resources/toolkit-minimums)
fi
minimum=$(printf '%s\n' "$minimums" | awk '$1 == "niwa" { print $2; exit }')
[ -n "$minimum" ] || fail "the package's toolkit-minimums has no niwa line"
IFS=. read -r major minor patch << EOF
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

if [ "$real_apt" = true ]; then main_mode=real; else main_mode=fake; fi

echo "== install, reinstall, uninstall ($main_mode apt)"
new_case
if TEST_PATH=$main_path run_installer "$h" "$base" "$work/out1"; then pass "install exits 0"; else fail "install failed:"; cat "$work/out1" >&2; fi
cat "$work/out1"
expect_installed "$h" "$main_mode"
grep -qF "downloading from BUNKI_DOWNLOAD_BASE: $base" "$work/out1" && pass "the download address is printed" || fail "the download address isn't printed"
if [ "$platform" = linux ]; then
  grep -q 'about to ask for an administrator password' "$work/out1" && pass "the password prompt is announced" || fail "the password prompt isn't announced"
  if [ "$real_apt" = false ]; then
    grep -qxF "apt-get install -y ./$artifact mode=700" "$STUB_LOG" && pass "apt-get installs ./$artifact from an owner-only folder" || { fail "apt-get wasn't run as install -y ./$artifact from a 0700 folder:"; cat "$STUB_LOG" >&2; }
    others=$(grep '^sudo ' "$STUB_LOG" | grep -vxF "sudo -v" | grep -vxF "sudo apt-get install -y ./$artifact" || true)
    [ -z "$others" ] && pass "sudo runs only the credential check and apt-get install" || fail "sudo ran something else: $others"
  fi
  [ ! -e "$h/.local/share/bunki" ] && pass "nothing is unpacked under ~/.local/share" || fail "the install wrote ~/.local/share/bunki"
fi
if [ "$platform" = macos ]; then
  grep -q '^sudo' "$STUB_LOG" && fail "the macOS install ran sudo" || pass "the macOS install runs no sudo"
fi
if TEST_PATH=$main_path run_installer "$h" "$base" "$work/out2"; then pass "a second install over the first exits 0"; else fail "the second install failed:"; cat "$work/out2" >&2; fi
expect_installed "$h" "$main_mode"
mkdir -p "$(app_data "$h")"
touch "$(app_data "$h")/kept"
if TEST_PATH=$main_path run_installer "$h" "$base" "$work/out3" --uninstall; then pass "--uninstall exits 0"; else fail "--uninstall failed:"; cat "$work/out3" >&2; fi
cat "$work/out3"
expect_not_installed "$h" "$main_mode"
if [ "$platform" = linux ] && [ "$real_apt" = false ]; then
  grep -qx "sudo apt-get remove -y bunki" "$STUB_LOG" && pass "--uninstall runs sudo apt-get remove -y bunki" || fail "--uninstall didn't run sudo apt-get remove -y bunki"
fi
if [ "$real_apt" = true ]; then
  # The package's own scripts ran in that remove; update-alternatives warns
  # when the alternative is dropped after its files are gone.
  grep -q 'update-alternatives: warning' "$work/out3" && fail "the remove printed an update-alternatives warning" || pass "the remove prints no update-alternatives warning"
  [ ! -e /usr/bin/bunki ] && [ ! -L /usr/bin/bunki ] && pass "the remove leaves no /usr/bin/bunki" || fail "the remove left /usr/bin/bunki"
  [ ! -e /etc/alternatives/bunki ] && [ ! -L /etc/alternatives/bunki ] && pass "the remove leaves no /etc/alternatives/bunki" || fail "the remove left /etc/alternatives/bunki"
fi
[ -f "$(app_data "$h")/kept" ] && pass "--uninstall keeps the app's data" || fail "--uninstall removed the app's data"
if TEST_PATH=$main_path run_installer "$h" "$base" "$work/out4" --uninstall --purge; then pass "--uninstall --purge exits 0"; else fail "--uninstall --purge failed:"; cat "$work/out4" >&2; fi
[ -e "$(app_data "$h")" ] && fail "--purge left $(app_data "$h")" || pass "--purge removes the app's data"
grep -qF "bunki isn't installed here; removing any of its data that's left." "$work/out4" && pass "--purge after --uninstall says it's removing the data that's left" || fail "--purge after --uninstall doesn't say it's removing the data that's left"

echo "== niwa too old, then new enough"
new_case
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
  echo "== an old per-user copy"
  new_case
  old_copy "$h/.local/share" > "$work/old-paths"
  mkdir -p "$h/.config/bunki"
  touch "$h/.config/bunki/kept"
  if run_installer "$h" "$base" "$work/out8"; then pass "install over an old per-user copy exits 0"; else fail "install over an old per-user copy failed:"; cat "$work/out8" >&2; fi
  cat "$work/out8"
  while IFS= read -r path; do
    grep -qxF "bunki: removed $path" "$work/out8" && pass "the install says it removed $path" || fail "the install doesn't say it removed $path"
    if [ -e "$path" ] || [ -L "$path" ]; then fail "$path is still there"; fi
  done < "$work/old-paths"
  [ ! -e "$h/.local/share/bunki" ] && pass "the old install folder is gone" || fail "$h/.local/share/bunki is still there"
  [ -f "$h/.config/bunki/kept" ] && pass "the install keeps ~/.config/bunki" || fail "the install removed ~/.config/bunki"

  echo "== an old per-user copy under XDG_DATA_HOME"
  new_case
  old_copy "$h/xdg-data" > "$work/old-paths"
  if EXTRA_ENV="XDG_DATA_HOME=$h/xdg-data" run_installer "$h" "$base" "$work/out9"; then pass "install with XDG_DATA_HOME exits 0"; else fail "install with XDG_DATA_HOME failed:"; cat "$work/out9" >&2; fi
  while IFS= read -r path; do
    grep -qxF "bunki: removed $path" "$work/out9" && pass "the install says it removed $path" || fail "the install doesn't say it removed $path"
    if [ -e "$path" ] || [ -L "$path" ]; then fail "$path is still there"; fi
  done < "$work/old-paths"

  echo "== apt-get failing leaves the old per-user copy"
  new_case
  old_copy "$h/.local/share" > "$work/old-paths"
  if STUB_APT_FAIL=1 run_installer "$h" "$base" "$work/out10"; then fail "install.sh succeeded with apt-get failing"; else pass "a failing apt-get fails the install"; fi
  cat "$work/out10"
  while IFS= read -r path; do
    if [ -e "$path" ] || [ -L "$path" ]; then pass "$path is left"; else fail "$path was removed though apt-get failed"; fi
  done < "$work/old-paths"
  deb_installed fake && fail "the package is installed though apt-get failed" || pass "nothing was installed"

  echo "== refused before any download"
  new_case
  if STUB_SUDO_FAIL=1 run_installer "$h" "$base" "$work/out11"; then fail "install.sh went on with sudo failing"; else pass "a failing sudo is refused"; fi
  cat "$work/out11"
  grep -q 'needs sudo' "$work/out11" && pass "the refusal says sudo is needed" || fail "the refusal doesn't say sudo is needed"
  expect_no_download "a failing sudo"
  expect_not_installed "$h"
  new_case
  if TEST_PATH="$work/arm:$fake_path" run_installer "$h" "$base" "$work/out12"; then fail "install.sh went on with an aarch64 uname"; else pass "an aarch64 Linux is refused"; fi
  cat "$work/out12"
  grep -q 'Ubuntu x86-64' "$work/out12" && pass "the refusal names the supported systems" || fail "the refusal doesn't name the supported systems"
  expect_no_download "an aarch64 Linux"
  expect_no_apt "an aarch64 Linux"
  new_case
  path_without "$work/noapt-bin" apt-get sudo dpkg-query curl
  if TEST_PATH="$work/log:$work/noapt-bin" run_installer "$h" "$base" "$work/out13"; then fail "install.sh went on without apt-get"; else pass "a PATH without apt-get is refused"; fi
  cat "$work/out13"
  grep -q "installs bunki through apt" "$work/out13" && grep -q 'tsuku' "$work/out13" && pass "the refusal says it installs through apt and names the other routes" || fail "the refusal doesn't explain the apt route"
  expect_no_download "a PATH without apt-get"
fi

echo "== a tampered package"
tampered="$work/tampered"
mkdir "$tampered"
cp "$serve/$artifact" "$serve/checksums.txt" "$tampered/"
printf 'x' >> "$tampered/$artifact"
new_case
if run_installer "$h" "file://$tampered" "$work/out14"; then fail "install.sh installed a tampered package"; else pass "a tampered package fails"; fi
cat "$work/out14"
grep -q "SHA-256 of $artifact" "$work/out14" && pass "the failure names the checksum" || fail "the failure doesn't name the checksum"
expect_not_installed "$h"
expect_no_apt "a tampered package"

echo "== a checksums.txt without the package"
nosum="$work/nosum"
mkdir "$nosum"
cp "$serve/$artifact" "$nosum/"
printf '%s  %s\n' 0000000000000000000000000000000000000000000000000000000000000000 other-file > "$nosum/checksums.txt"
new_case
if run_installer "$h" "file://$nosum" "$work/out15"; then fail "install.sh installed a package checksums.txt doesn't list"; else pass "a package checksums.txt doesn't list fails"; fi
grep -q 'exactly one' "$work/out15" && pass "the failure says one package line is needed" || { fail "the failure doesn't say one package line is needed:"; cat "$work/out15" >&2; }
expect_not_installed "$h"
expect_no_apt "a checksums.txt without the package"

if [ "$platform" = linux ]; then
  echo "== a checksums.txt with two .deb lines"
  twosum="$work/twosum"
  mkdir "$twosum"
  cp "$serve/$artifact" "$serve/checksums.txt" "$twosum/"
  printf '%s  %s\n' 0000000000000000000000000000000000000000000000000000000000000000 bunki_9.9.9_amd64.deb >> "$twosum/checksums.txt"
  new_case
  if run_installer "$h" "file://$twosum" "$work/out16"; then fail "install.sh went on with two .deb lines"; else pass "two .deb lines fail"; fi
  grep -q 'lists 2' "$work/out16" && pass "the failure counts the .deb lines" || { fail "the failure doesn't count the .deb lines:"; cat "$work/out16" >&2; }
  expect_no_apt "two .deb lines"
fi

if [ "$platform" = macos ]; then
  echo "== macOS 14 refused, macOS 15 accepted"
  new_case
  if TEST_PATH="$work/sw14:$fake_path" run_installer "$h" "$base" "$work/out17"; then fail "install.sh installed on macOS 14"; else pass "macOS 14 is refused"; fi
  cat "$work/out17"
  grep -q 'macOS 15 or later' "$work/out17" && pass "the refusal names macOS 15" || fail "the refusal doesn't name macOS 15"
  expect_no_download "macOS 14"
  expect_not_installed "$h"
  new_case
  if TEST_PATH="$work/sw15:$fake_path" run_installer "$h" "$base" "$work/out18"; then pass "macOS 15 is accepted"; else fail "install on macOS 15 failed:"; cat "$work/out18" >&2; fi
  expect_installed "$h"
  grep -q '^sudo' "$STUB_LOG" && fail "the macOS 15 install ran sudo" || pass "the macOS 15 install runs no sudo"
fi

echo "== neither sha256sum nor shasum"
path_without "$work/nosha-bin" 'sha*sum' shasum
new_case
if TEST_PATH="$work/nosha-bin" run_installer "$h" "$base" "$work/out19"; then fail "install.sh installed with no checksum tool"; else pass "no checksum tool fails"; fi
cat "$work/out19"
grep -q "neither sha256sum nor shasum" "$work/out19" && pass "the failure names the missing tools" || fail "the failure doesn't name the missing tools"
expect_not_installed "$h"

echo "== refused versions and a plain-HTTP address"
for bad in current ../x 1.2 latest; do
  new_case
  if BUNKI_VERSION_OVERRIDE="$bad" run_installer "$h" "$base" "$work/out-version"; then
    fail "the version '$bad' was accepted"
  else
    grep -q "isn't a bunki version" "$work/out-version" && pass "the version '$bad' is refused" || { fail "the version '$bad' failed for another reason:"; cat "$work/out-version" >&2; }
  fi
  expect_not_installed "$h"
done
new_case
if run_installer "$h" "http://127.0.0.1:9" "$work/out-http"; then
  fail "a plain-HTTP download address was accepted"
else
  grep -q 'https:// or file://' "$work/out-http" && pass "a plain-HTTP download address is refused" || { fail "the plain-HTTP address failed for another reason:"; cat "$work/out-http" >&2; }
fi
expect_no_download "a plain-HTTP address"
expect_not_installed "$h"

echo "== refused options"
new_case
run_installer "$h" "$base" "$work/out20" --purge && fail "--purge alone was accepted" || pass "--purge alone is refused"
run_installer "$h" "$base" "$work/out21" --bogus && fail "an unknown option was accepted" || pass "an unknown option is refused"
expect_not_installed "$h"

if [ "$failures" -ne 0 ]; then
  echo "test-install: $failures check(s) failed" >&2
  exit 1
fi
echo "test-install: every check passed for $artifact"
