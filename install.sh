#!/usr/bin/env bash
# bunki installer. Installs bunki Desktop from a GitHub release of
# tsukumogami/bunki, with no change to any shell startup file:
#
#   curl -fsSL https://github.com/tsukumogami/bunki/releases/latest/download/install.sh | bash
#
# On Ubuntu (x86-64) it installs the release's .deb through apt, with
# `sudo apt-get install`, after saying it's about to ask for an administrator
# password. sudo runs apt-get alone: to install the .deb, and with
# --uninstall to remove it. Once the .deb is in, it removes the per-user copy
# an earlier version of this script unpacked under $XDG_DATA_HOME
# (~/.local/share), printing each path it removes.
#
# On macOS 15 or later it installs per user, with no sudo: bunki.app goes in
# ~/Applications.
#
# It refuses a system it can't install on (another architecture, Linux
# without apt-get, a sudo that fails, macOS older than 15) before it
# downloads anything. Every download is checked against the release's
# checksums.txt before anything is installed.
#
# Usage: install.sh [--uninstall [--purge]]
#   --uninstall  remove what this script installed
#   --purge      with --uninstall, also remove bunki's own data folders
#
# Pass options through the pipe with: curl ... | bash -s -- --uninstall
#
# Environment:
#   BUNKI_VERSION        the version to install, e.g. 0.3.0; the latest
#                        release when unset
#   BUNKI_DOWNLOAD_BASE  where to fetch the package and checksums.txt from,
#                        instead of the release's download folder; an
#                        https:// or file:// address, for tests
set -euo pipefail

REPO="tsukumogami/bunki"
# Every download the script makes is under this address, unless
# BUNKI_DOWNLOAD_BASE replaces it.
RELEASES="https://github.com/$REPO/releases"

say() {
  printf 'bunki: %s\n' "$*"
}

die() {
  printf 'bunki: %s\n' "$*" >&2
  exit 1
}

usage() {
  cat <<'EOF'
Usage: install.sh [--uninstall [--purge]]

Installs bunki Desktop from the latest GitHub release. On Ubuntu (x86-64) it
installs the release's .deb with sudo apt-get and asks for an administrator
password; on macOS 15 or later it installs bunki.app in ~/Applications for
the current user, without sudo.

  --uninstall  remove what this script installed (on Ubuntu, with
               sudo apt-get remove)
  --purge      with --uninstall, also remove bunki's own data folders
  --help       show this help

Environment: BUNKI_VERSION picks a version; BUNKI_DOWNLOAD_BASE fetches the
package and checksums.txt from another https:// or file:// address.
EOF
}

# Sets platform (macos or linux) and arch (arm64 or x64), or stops with an
# error naming what bunki runs on.
detect_platform() {
  local os machine
  os=$(uname -s)
  machine=$(uname -m)
  case "$os/$machine" in
    Darwin/arm64)
      platform=macos arch=arm64
      ;;
    Darwin/x86_64)
      platform=macos arch=x64
      # A shell running under Rosetta reports x86_64 on Apple Silicon.
      if [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || true)" = "1" ]; then
        arch=arm64
      fi
      ;;
    Linux/x86_64)
      platform=linux arch=x64
      ;;
    *)
      die "there's no bunki build for $os on $machine. bunki runs on macOS 15 or later (Apple Silicon or Intel) and on Ubuntu x86-64. Nothing was downloaded."
      ;;
  esac
}

# Sets the paths the install and uninstall use.
set_paths() {
  if [ "$platform" = macos ]; then
    app_dir="$HOME/Applications"
    app="$app_dir/bunki.app"
    # Where the app keeps its own files (desktop/src/main/main.ts), and the
    # two files macOS keeps for it.
    data_paths=(
      "$HOME/Library/Application Support/bunki"
      "$HOME/Library/Logs/bunki"
      "$HOME/Library/Preferences/dev.tsukumogami.bunki.plist"
      "$HOME/Library/Saved Application State/dev.tsukumogami.bunki.savedState"
    )
  else
    # XDG says to ignore a relative XDG_DATA_HOME or XDG_CONFIG_HOME.
    data_home=${XDG_DATA_HOME:-}
    case "$data_home" in
      /*) ;;
      *) data_home="$HOME/.local/share" ;;
    esac
    config_home=${XDG_CONFIG_HOME:-}
    case "$config_home" in
      /*) ;;
      *) config_home="$HOME/.config" ;;
    esac
    install_root="$data_home/bunki"
    applications_dir="$data_home/applications"
    desktop_file="$applications_dir/bunki.desktop"
    icon_dir="$data_home/icons/hicolor/512x512/apps"
    icon_file="$icon_dir/bunki.png"
    data_paths=("$config_home/bunki")
  fi
}

# Prints the SHA-256 of a file with sha256sum or shasum. The caller has
# already checked that one of them exists.
sha256_of() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{ print $1 }'
  else
    shasum -a 256 "$1" | awk '{ print $1 }'
  fi
}

# Runs a command with stdin from /dev/null and its output in a file, in its
# own session where the system allows, and kills it (with its process group)
# after a number of seconds. Returns the command's exit status, or 124 when
# it was killed.
run_limited() {
  local limit=$1 out=$2 pid ticks=0 status=0
  shift 2
  if command -v setsid >/dev/null 2>&1; then
    setsid "$@" </dev/null >"$out" 2>/dev/null &
  elif command -v perl >/dev/null 2>&1; then
    perl -MPOSIX -e 'POSIX::setsid(); exec @ARGV or exit 127' -- "$@" </dev/null >"$out" 2>/dev/null &
  else
    "$@" </dev/null >"$out" 2>/dev/null &
  fi
  pid=$!
  while kill -0 "$pid" 2>/dev/null; do
    if [ "$ticks" -ge $((limit * 10)) ]; then
      kill -KILL -- "-$pid" 2>/dev/null || kill -KILL "$pid" 2>/dev/null || true
      wait "$pid" 2>/dev/null || true
      return 124
    fi
    sleep 0.1
    ticks=$((ticks + 1))
  done
  wait "$pid" 2>/dev/null || status=$?
  return "$status"
}

# 0 when version a is older than version b, comparing major, minor and patch
# as numbers and ignoring anything after a '-', as toolkit.ts does.
version_older() {
  local a=${1%%-*} b=${2%%-*} i x y
  local IFS=.
  # shellcheck disable=SC2206 # splitting on dots is the point
  local pa=($a) pb=($b)
  for i in 0 1 2; do
    x=${pa[i]:-0}
    y=${pb[i]:-0}
    x=${x//[!0-9]/}
    y=${y//[!0-9]/}
    x=$((10#${x:-0}))
    y=$((10#${y:-0}))
    if [ "$x" -lt "$y" ]; then
      return 0
    fi
    if [ "$x" -gt "$y" ]; then
      return 1
    fi
  done
  return 1
}

# Finds niwa the way the app does (desktop/src/main/toolkit.ts): the PATH of
# the person's login shell, read with a 5-second limit, then the folders the
# toolkit installs into, then the system's. It reports what it found against
# the minimum the installed app carries in its toolkit-minimums file. It only
# reports: the install stands either way.
check_niwa() {
  local minimums=$1 line minimum url user shell shell_path marker dir niwa="" found status
  if [ ! -f "$minimums" ]; then
    say "this bunki doesn't list its toolkit minimums, so niwa wasn't checked."
    return 0
  fi
  line=$(awk '$1 == "niwa" { print; exit }' "$minimums")
  minimum=$(printf '%s\n' "$line" | awk '{ print $2 }')
  url=$(printf '%s\n' "$line" | awk '{ print $3 }')
  if [ -z "$minimum" ]; then
    say "this bunki lists no niwa minimum, so niwa wasn't checked."
    return 0
  fi

  user=$(id -un)
  shell=""
  if [ "$platform" = macos ]; then
    shell=$(dscl . -read "/Users/$user" UserShell 2>/dev/null | awk '{ print $2 }' || true)
  elif command -v getent >/dev/null 2>&1; then
    shell=$(getent passwd "$user" 2>/dev/null | cut -d: -f7 || true)
  fi
  shell=${shell:-${SHELL:-/bin/sh}}

  shell_path=""
  case "${shell##*/}" in
    bash | zsh | sh)
      marker="bunki-path-$$-${RANDOM}:"
      # shellcheck disable=SC2016 # the login shell expands $1 and $PATH
      if run_limited 5 "$tmp/login-path" "$shell" -l -i -c 'printf "\n%s%s\n" "$1" "$PATH"' sh "$marker"; then
        shell_path=$(sed -n "s/^${marker}//p" "$tmp/login-path" | tail -n 1)
      fi
      ;;
  esac

  (
    set -f
    IFS=:
    for dir in $shell_path; do
      printf '%s\n' "$dir"
    done
  ) >"$tmp/search-dirs"
  printf '%s\n' "$HOME/.tsuku/bin" "$HOME/.tsuku/tools/current" "$HOME/.local/bin" "$HOME/.claude/local" \
    "$HOME/.niwa/bin" "$HOME/.koto/bin" "$HOME/.shirabe/bin" >>"$tmp/search-dirs"
  if [ "$platform" = macos ]; then
    printf '%s\n' /opt/homebrew/bin /usr/local/bin /usr/bin /bin /usr/sbin /sbin >>"$tmp/search-dirs"
  else
    printf '%s\n' /usr/local/bin /home/linuxbrew/.linuxbrew/bin /usr/local/sbin /usr/sbin /usr/bin /sbin /bin >>"$tmp/search-dirs"
  fi
  while IFS= read -r dir; do
    case "$dir" in
      /*) ;;
      *) continue ;;
    esac
    if [ -f "$dir/niwa" ] && [ -x "$dir/niwa" ]; then
      niwa="$dir/niwa"
      break
    fi
  done <"$tmp/search-dirs"

  if [ -z "$niwa" ]; then
    say "bunki needs niwa $minimum or later, and none was found on your login shell's PATH or in the folders bunki searches."
    say "Install niwa from $url (with tsuku: tsuku install niwa). bunki starts once it finds it."
    return 0
  fi

  status=0
  run_limited 5 "$tmp/niwa-version" "$niwa" --version || status=$?
  found=$(grep -Eo '[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?' "$tmp/niwa-version" | head -n 1 || true)
  if [ "$status" -ne 0 ] || [ -z "$found" ]; then
    say "couldn't read the version of $niwa (niwa --version). bunki needs niwa $minimum or later: $url"
    return 0
  fi
  if version_older "$found" "$minimum"; then
    say "bunki needs niwa $minimum or later; $niwa is $found."
    say "Update niwa from $url (with tsuku: tsuku install niwa). bunki starts once it finds a new enough one."
    return 0
  fi
  say "found niwa $found at $niwa; bunki needs $minimum or later."
}

install_macos() {
  local unpacked="$tmp/unpacked" staging
  mkdir "$unpacked"
  ditto -x -k "$tmp/$artifact" "$unpacked" || die "$artifact doesn't unpack."
  [ -d "$unpacked/bunki.app" ] || die "$artifact doesn't hold bunki.app."
  mkdir -p "$app_dir"
  # The copy is staged as bunki.app inside a folder of its own beside the
  # installed app, so it keeps its bundle name and the final move stays on
  # one file system.
  staging="$app_dir/.bunki.installing.$$"
  rm -rf "$staging"
  mkdir "$staging"
  # ditto copies the bundle as it is, extended attributes and signature
  # included: a real copy, not a link.
  ditto "$unpacked/bunki.app" "$staging/bunki.app"
  # The copy is checked before the installed app is touched, so a bad
  # signature leaves whatever was installed in place.
  if command -v codesign >/dev/null 2>&1; then
    if ! codesign --verify --deep --strict "$staging/bunki.app" 2>/dev/null; then
      rm -rf "$staging"
      die "the signature of bunki.app in $artifact doesn't verify; nothing was installed."
    fi
  fi
  if [ -e "$app" ] || [ -L "$app" ]; then
    rm -rf "$app"
  fi
  mv "$staging/bunki.app" "$app"
  rmdir "$staging"
  minimums="$app/Contents/Resources/toolkit-minimums"
  say "installed bunki from $artifact in $app. Open it from Apps (Launchpad before macOS 26) or from Applications in your home folder."
}

# Stops unless this Mac runs macOS 15 or later. Runs before any download.
check_macos_version() {
  local found major
  command -v sw_vers >/dev/null 2>&1 || die "sw_vers isn't on PATH, so the macOS version can't be checked. bunki needs macOS 15 or later. Nothing was downloaded."
  found=$(sw_vers -productVersion 2>/dev/null || true)
  major=${found%%.*}
  [[ "$major" =~ ^[0-9]+$ ]] || die "couldn't read the macOS version (sw_vers -productVersion said '$found'). bunki needs macOS 15 or later. Nothing was downloaded."
  if [ "$((10#$major))" -lt 15 ]; then
    die "bunki needs macOS 15 or later; this Mac runs macOS $found. Nothing was downloaded."
  fi
}

# Stops unless the .deb can be installed here: apt-get and dpkg present, and
# sudo working. It says it's about to ask for a password before sudo can
# ask. Runs before any download.
check_apt() {
  command -v apt-get >/dev/null 2>&1 || die "this script installs bunki through apt, and apt-get isn't on PATH. Without apt, install the release's .deb with your own package tools, or install bunki with tsuku. Nothing was downloaded."
  command -v dpkg-deb >/dev/null 2>&1 || die "dpkg-deb is needed to read the .deb, and it isn't on PATH. Nothing was downloaded."
  command -v dpkg-query >/dev/null 2>&1 || die "dpkg-query is needed to check the install, and it isn't on PATH. Nothing was downloaded."
  command -v sudo >/dev/null 2>&1 || die "this script needs sudo to install the .deb with apt-get, and sudo isn't on PATH. Nothing was downloaded."
  say "about to ask for an administrator password (sudo) to install the .deb with apt-get."
  # A credential check only: it runs nothing as root. sudo asks on the
  # terminal, never on stdin, which holds the rest of this script.
  if ! sudo -v </dev/null; then
    die "this script needs sudo to install the .deb with apt-get, and sudo -v failed. Nothing was downloaded."
  fi
}

# Prints "installed" when dpkg reports the bunki package installed.
deb_state() {
  local status
  command -v dpkg-query >/dev/null 2>&1 || return 0
  # shellcheck disable=SC2016 # ${Status} is dpkg-query's field, not a variable
  status=$(dpkg-query -W -f='${Status}' bunki 2>/dev/null || true)
  if [ "$status" = "install ok installed" ]; then
    printf 'installed\n'
  fi
}

# Removes the per-user copy an earlier version of this script unpacked: the
# version folders and current link under $XDG_DATA_HOME/bunki, the launcher
# entry and the icon. Prints each path it removes and sets user_copy_removed
# to 1 when it removed anything. The app's data under ~/.config stays.
remove_user_copy() {
  local path
  user_copy_removed=0
  if [ -L "$install_root/current" ]; then
    rm -f "$install_root/current"
    say "removed $install_root/current"
    user_copy_removed=1
  fi
  for path in "$install_root"/* "$install_root"/.installing.*; do
    if [ -d "$path" ] && [ ! -L "$path" ]; then
      rm -rf "$path"
      say "removed $path"
      user_copy_removed=1
    fi
  done
  for path in "$desktop_file" "$icon_file"; do
    if [ -e "$path" ] || [ -L "$path" ]; then
      rm -f "$path"
      say "removed $path"
      user_copy_removed=1
    fi
  done
  if [ -d "$install_root" ] && [ ! -L "$install_root" ] && rmdir "$install_root" 2>/dev/null; then
    say "removed $install_root"
    user_copy_removed=1
  fi
  if [ "$user_copy_removed" -eq 1 ] && command -v update-desktop-database >/dev/null 2>&1 && [ -d "$applications_dir" ]; then
    update-desktop-database "$applications_dir" >/dev/null 2>&1 || true
  fi
}

install_linux() {
  local state
  # The minimums file inside the checked .deb, for check_niwa. A .deb that
  # doesn't hold one leaves the file absent, and check_niwa says so.
  if ! dpkg-deb --fsys-tarfile "$tmp/$artifact" 2>/dev/null | tar -xOf - ./opt/bunki/resources/toolkit-minimums >"$tmp/toolkit-minimums" 2>/dev/null; then
    rm -f "$tmp/toolkit-minimums"
  fi
  say "installing $artifact with sudo apt-get"
  # apt-get runs with stdin from /dev/null so neither it nor a package
  # script reads the rest of this script from the pipe.
  if ! (cd "$tmp" && sudo apt-get install -y "./$artifact" </dev/null); then
    die "apt-get couldn't install $artifact. Any per-user copy from an earlier install was left in place."
  fi
  state=$(deb_state)
  [ "$state" = installed ] || die "apt-get finished, but dpkg doesn't report bunki as installed."
  remove_user_copy
  minimums="$tmp/toolkit-minimums"
  say "installed bunki from $artifact. Open it from your app launcher."
}

do_install() {
  local base expected actual proto suffix name_re count
  command -v curl >/dev/null 2>&1 || die "curl is needed to download bunki."
  if ! command -v sha256sum >/dev/null 2>&1 && ! command -v shasum >/dev/null 2>&1; then
    die "neither sha256sum nor shasum is installed, so the download can't be checked. Install one and run this again."
  fi
  if [ "$platform" = macos ]; then
    command -v ditto >/dev/null 2>&1 || die "ditto is needed to unpack bunki."
  else
    command -v tar >/dev/null 2>&1 || die "tar is needed to read the .deb."
  fi

  version=${BUNKI_VERSION:-}
  version=${version#v}
  if [ -n "$version" ]; then
    # A release version, as release.yml accepts from a tag, or the short
    # commit CI names its packages by, which is the one difference from
    # release.yml. Anything else is refused.
    local release_re='^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$' commit_re='^[0-9a-f]{7,40}$'
    if ! [[ "$version" =~ $release_re ]] && ! [[ "$version" =~ $commit_re ]]; then
      die "'$version' isn't a bunki version: give a release's version, like 1.2.3, or a CI build's commit."
    fi
  fi

  # Downloads go over HTTPS only, redirects included, and only from the
  # release's download folder. The one exception is for tests: a
  # BUNKI_DOWNLOAD_BASE that is itself a file:// address may be read as
  # files.
  if [ -n "${BUNKI_DOWNLOAD_BASE:-}" ]; then
    base=${BUNKI_DOWNLOAD_BASE%/}
    case "$base" in
      https://*) proto='=https' ;;
      file://*) proto='=file' ;;
      *) die "BUNKI_DOWNLOAD_BASE must be an https:// or file:// address, and '$base' isn't. Nothing was downloaded." ;;
    esac
    say "downloading from BUNKI_DOWNLOAD_BASE: $base"
  elif [ -n "$version" ]; then
    base="$RELEASES/download/v$version"
    proto='=https'
  else
    base="$RELEASES/latest/download"
    proto='=https'
  fi

  # Both refusals come before the first download.
  if [ "$platform" = macos ]; then
    check_macos_version
  else
    check_apt
  fi

  # The package is the one checksums.txt lists for this system, picked by
  # the end of its name: the release's .deb carries the deb version, not
  # the release's.
  curl -fsSL --proto "$proto" --proto-redir '=https' --retry 3 -o "$tmp/checksums.txt" "$base/checksums.txt" || die "couldn't download $base/checksums.txt."
  if [ "$platform" = macos ]; then
    suffix="-macos-$arch.zip"
    name_re="^bunki-[0-9A-Za-z.+-]+-macos-$arch\\.zip\$"
  else
    suffix="_amd64.deb"
    name_re='^bunki_[0-9A-Za-z.+~-]+_amd64\.deb$'
  fi
  awk '{ n = $2; sub(/^\*/, "", n); print n }' "$tmp/checksums.txt" >"$tmp/names"
  count=$(awk -v s="$suffix" 'length($0) >= length(s) && substr($0, length($0) - length(s) + 1) == s' "$tmp/names" | wc -l | tr -d ' ')
  if [ "$count" -ne 1 ]; then
    die "checksums.txt should list exactly one file ending in $suffix, and it lists $count; nothing was installed."
  fi
  artifact=$(awk -v s="$suffix" 'length($0) >= length(s) && substr($0, length($0) - length(s) + 1) == s' "$tmp/names")
  [[ "$artifact" =~ $name_re ]] || die "checksums.txt names the package '$artifact', which isn't a bunki package name; nothing was installed."

  say "downloading $artifact"
  curl -fsSL --proto "$proto" --proto-redir '=https' --retry 3 -o "$tmp/$artifact" "$base/$artifact" || die "couldn't download $base/$artifact."

  expected=$(awk -v f="$artifact" '$2 == f || $2 == "*" f { print $1; exit }' "$tmp/checksums.txt")
  [ -n "$expected" ] || die "checksums.txt has no line for $artifact; nothing was installed."
  actual=$(sha256_of "$tmp/$artifact")
  if [ "$(printf '%s' "$expected" | tr 'A-F' 'a-f')" != "$actual" ]; then
    die "the SHA-256 of $artifact is $actual, but checksums.txt says $expected. The download is damaged or isn't the released file; nothing was installed."
  fi
  say "checked $artifact against checksums.txt"

  minimums=""
  if [ "$platform" = macos ]; then
    install_macos
  else
    install_linux
  fi
  check_niwa "$minimums"
  say "bunki also needs koto, shirabe and Claude Code, and lists any that are missing or too old when it opens."
}

do_uninstall() {
  local path removed=0
  if [ "$platform" = macos ]; then
    if [ -e "$app" ] || [ -L "$app" ]; then
      rm -rf "$app"
      say "removed $app"
      removed=1
    fi
  else
    remove_user_copy
    removed=$user_copy_removed
    if [ "$(deb_state)" = installed ]; then
      command -v apt-get >/dev/null 2>&1 || die "the bunki package is installed, but apt-get isn't on PATH to remove it."
      command -v sudo >/dev/null 2>&1 || die "the bunki package is installed, but sudo isn't on PATH to remove it with apt-get."
      say "about to ask for an administrator password (sudo) to remove bunki with apt-get."
      sudo apt-get remove -y bunki </dev/null || die "apt-get couldn't remove the bunki package."
      say "removed the bunki package with apt-get"
      removed=1
    fi
  fi
  if [ "$removed" -eq 0 ]; then
    if [ "$purge" = true ]; then
      say "bunki isn't installed here; removing any of its data that's left."
    else
      say "bunki isn't installed here; nothing to remove."
    fi
  fi

  if [ "$purge" = true ]; then
    for path in "${data_paths[@]}"; do
      if [ -e "$path" ] || [ -L "$path" ]; then
        rm -rf "$path"
        say "removed $path"
      fi
    done
  else
    for path in "${data_paths[@]}"; do
      if [ -e "$path" ]; then
        say "kept bunki's data in $path; run with --uninstall --purge to remove it too."
      fi
    done
  fi
}

main() {
  local arg uninstall=false
  purge=false
  for arg in "$@"; do
    case "$arg" in
      --uninstall) uninstall=true ;;
      --purge) purge=true ;;
      -h | --help)
        usage
        return 0
        ;;
      *) die "unknown option '$arg'; see --help." ;;
    esac
  done
  if [ "$purge" = true ] && [ "$uninstall" = false ]; then
    die "--purge goes with --uninstall."
  fi
  [ -n "${HOME:-}" ] || die "HOME isn't set."

  detect_platform
  set_paths
  if [ "$uninstall" = true ]; then
    do_uninstall
    return 0
  fi

  # Owner-only, so nothing else on the machine can swap the checked .deb
  # before apt-get reads it. mktemp -d makes it 0700; chmod says so.
  tmp=$(mktemp -d "${TMPDIR:-/tmp}/bunki-install.XXXXXX")
  trap 'rm -rf "$tmp"' EXIT
  chmod 700 "$tmp"
  do_install
}

main "$@"
