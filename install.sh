#!/usr/bin/env bash
# bunki installer. Installs bunki Desktop for the current user from a GitHub
# release of tsukumogami/bunki, with no sudo and no change to any shell
# startup file:
#
#   curl -fsSL https://github.com/tsukumogami/bunki/releases/latest/download/install.sh | bash
#
# On macOS it puts bunki.app in ~/Applications. On Linux it unpacks the app
# into $XDG_DATA_HOME/bunki/<version> (~/.local/share/bunki/<version>),
# points $XDG_DATA_HOME/bunki/current at it, and adds a launcher entry and an
# icon under $XDG_DATA_HOME. Every download is checked against the release's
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
#                        instead of the release's download folder; for tests
set -euo pipefail

REPO="tsukumogami/bunki"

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

Installs bunki Desktop for the current user from the latest GitHub release.

  --uninstall  remove what this script installed
  --purge      with --uninstall, also remove bunki's own data folders
  --help       show this help

Environment: BUNKI_VERSION picks a version; BUNKI_DOWNLOAD_BASE fetches the
package and checksums.txt from another place.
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
      die "there's no bunki build for $os on $machine. bunki runs on macOS (Apple Silicon or Intel) and on Linux x86_64."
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
  printf '%s\n' "$HOME/.tsuku/bin" "$HOME/.tsuku/tools/current" "$HOME/.local/bin" "$HOME/.claude/local" >>"$tmp/search-dirs"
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

# Prints the latest release's version, without its leading v.
latest_version() {
  local answer tag
  if ! answer=$(curl -fsSL --proto '=https' --proto-redir '=https' -H "Accept: application/vnd.github+json" "https://api.github.com/repos/$REPO/releases/latest"); then
    die "couldn't ask GitHub for the latest bunki release. Set BUNKI_VERSION to pick a version."
  fi
  tag=$(printf '%s\n' "$answer" | sed -n 's/^[[:space:]]*"tag_name":[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)
  [ -n "$tag" ] || die "GitHub's answer for the latest bunki release names no tag."
  printf '%s\n' "${tag#v}"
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
  say "installed bunki $version in $app. Open it from Launchpad or from Applications in your home folder."
}

install_linux() {
  local staging top dest exec_path entry old name
  mkdir -p "$install_root"
  staging="$install_root/.installing.$$"
  rm -rf "$staging"
  mkdir "$staging"
  tar -xzf "$tmp/$artifact" -C "$staging" || die "$artifact doesn't unpack."
  top="$staging/bunki-$version-linux-x64"
  [ -x "$top/bunki" ] || die "$artifact doesn't hold bunki-$version-linux-x64/bunki."
  dest="$install_root/$version"
  rm -rf "$dest"
  mv "$top" "$dest"
  rm -rf "$staging"
  ln -sfn "$version" "$install_root/current"

  # Older versions this script unpacked go; the one just installed stays.
  for old in "$install_root"/*; do
    name=${old##*/}
    if [ -d "$old" ] && [ ! -L "$old" ] && [ "$name" != "$version" ]; then
      rm -rf "$old"
    fi
  done

  exec_path="$install_root/current/bunki"
  case "$exec_path" in
    *'"'* | *'`'* | *'$'* | *\\* | *'
'*)
      die "can't write a launcher entry for $exec_path: the path holds a quote, backquote, dollar sign, backslash or newline."
      ;;
  esac
  [ -f "$dest/bunki.desktop.in" ] || die "$artifact doesn't hold the launcher entry template."
  [ -f "$dest/bunki.png" ] || die "$artifact doesn't hold the icon."
  entry=$(cat "$dest/bunki.desktop.in")
  mkdir -p "$applications_dir" "$icon_dir"
  printf '%s\n' "${entry//@EXEC@/"$exec_path"}" >"$desktop_file.new"
  mv "$desktop_file.new" "$desktop_file"
  cp "$dest/bunki.png" "$icon_file.new"
  mv "$icon_file.new" "$icon_file"
  if command -v update-desktop-database >/dev/null 2>&1; then
    update-desktop-database "$applications_dir" >/dev/null 2>&1 || true
  fi
  minimums="$dest/resources/toolkit-minimums"
  say "installed bunki $version in $dest. Open it from your app launcher, or run $exec_path."
}

do_install() {
  local base expected actual proto
  command -v curl >/dev/null 2>&1 || die "curl is needed to download bunki."
  if ! command -v sha256sum >/dev/null 2>&1 && ! command -v shasum >/dev/null 2>&1; then
    die "neither sha256sum nor shasum is installed, so the download can't be checked. Install one and run this again."
  fi
  if [ "$platform" = macos ]; then
    command -v ditto >/dev/null 2>&1 || die "ditto is needed to unpack bunki."
  else
    command -v tar >/dev/null 2>&1 || die "tar is needed to unpack bunki."
  fi

  version=${BUNKI_VERSION:-}
  if [ -z "$version" ]; then
    say "asking GitHub for the latest release"
    version=$(latest_version)
  fi
  version=${version#v}
  # A release version, as release.yml accepts from a tag, or the short commit
  # CI names its packages by, which is the one difference from release.yml.
  # Anything else, `current` included, is refused: the version also names a
  # folder next to the `current` link.
  local release_re='^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$' commit_re='^[0-9a-f]{7,40}$'
  if ! [[ "$version" =~ $release_re ]] && ! [[ "$version" =~ $commit_re ]]; then
    die "'$version' isn't a bunki version: give a release's version, like 1.2.3, or a CI build's commit."
  fi

  if [ "$platform" = macos ]; then
    artifact="bunki-$version-macos-$arch.zip"
  else
    artifact="bunki-$version-linux-x64.tar.gz"
  fi
  base=${BUNKI_DOWNLOAD_BASE:-https://github.com/$REPO/releases/download/v$version}
  base=${base%/}
  # Downloads go over HTTPS only, redirects included. The one exception is
  # for tests: a BUNKI_DOWNLOAD_BASE that is itself a file:// address may be
  # read as files.
  proto='=https'
  case "$base" in
    file://*) proto='=file' ;;
  esac

  say "downloading $artifact"
  curl -fsSL --proto "$proto" --proto-redir '=https' --retry 3 -o "$tmp/$artifact" "$base/$artifact" || die "couldn't download $base/$artifact."
  curl -fsSL --proto "$proto" --proto-redir '=https' --retry 3 -o "$tmp/checksums.txt" "$base/checksums.txt" || die "couldn't download $base/checksums.txt."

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
    for path in "$desktop_file" "$icon_file"; do
      if [ -e "$path" ] || [ -L "$path" ]; then
        rm -f "$path"
        say "removed $path"
        removed=1
      fi
    done
    if [ -e "$install_root" ] || [ -L "$install_root" ]; then
      rm -rf "$install_root"
      say "removed $install_root"
      removed=1
    fi
    if [ "$removed" -eq 1 ] && command -v update-desktop-database >/dev/null 2>&1 && [ -d "$applications_dir" ]; then
      update-desktop-database "$applications_dir" >/dev/null 2>&1 || true
    fi
  fi
  if [ "$removed" -eq 0 ]; then
    say "bunki isn't installed here; nothing to remove."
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

  tmp=$(mktemp -d "${TMPDIR:-/tmp}/bunki-install.XXXXXX")
  trap 'rm -rf "$tmp"' EXIT
  do_install
}

main "$@"
