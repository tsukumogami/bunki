#!/usr/bin/env bash
# bunki installer. Installs bunki Desktop from a GitHub release of
# tsukumogami/bunki, then the tools it works with: niwa, koto, shirabe and
# the shirabe plugin for Claude Code.
#
#   curl -fsSL https://github.com/tsukumogami/bunki/releases/latest/download/install.sh | bash
#
# The app. On Ubuntu (x86-64) it installs the release's .deb through apt, with
# `sudo apt-get install`, after saying it's about to ask for an administrator
# password. The one program sudo runs is apt-get: to install the .deb, and
# with --uninstall to remove it. Once the .deb is in, it drops the cached
# administrator password (sudo -k), then removes the per-user copy an earlier
# version of this script unpacked under $XDG_DATA_HOME (~/.local/share),
# printing each path it removes. On macOS 15 or
# later it installs per user, with no sudo: bunki.app goes in ~/Applications.
#
# The tools. It looks for each one where the app looks. One the app would
# accept is left as it is; for one that's missing or too old, it downloads the
# tool's own install script over HTTPS from the tool's main branch and runs
# it. Those scripts are neither pinned to a commit nor checked against a
# checksum, and each adds a line to a shell startup file. The shirabe plugin
# is added last, with the claude it finds. A tool or plugin that fails doesn't
# stop the rest: the closing lines say what happened to each, with the command
# to run by hand, and the exit status is then 1. --app-only leaves all of this
# out, and then no startup file changes.
#
# It refuses a system it can't install on (another architecture, Linux
# without apt-get, a sudo that fails, macOS older than 15) before it
# downloads anything. bunki's own package is checked against the release's
# checksums.txt before anything is installed.
#
# Usage: install.sh [--app-only]
#        install.sh --uninstall [--purge]
#   --app-only   install bunki alone, without its tools and the plugin
#   --uninstall  remove bunki; the tools and the plugin stay
#   --purge      with --uninstall, also remove bunki's own data folders
#
# Pass options through the pipe with: curl ... | bash -s -- --app-only
#
# Environment:
#   BUNKI_VERSION        the version to install, e.g. 0.3.0; the latest
#                        release when unset
#   BUNKI_DOWNLOAD_BASE  where to fetch the package and checksums.txt from,
#                        instead of the release's download folder; an
#                        https:// or file:// address, for tests
#   BUNKI_TOOL_INSTALLER_BASE
#                        where to fetch the tools' install scripts from, as
#                        <base>/<tool>/main/install.sh; an https:// or
#                        file:// address, for tests
set -euo pipefail

REPO="tsukumogami/bunki"
# bunki's own package and its checksums.txt are under this address, unless
# BUNKI_DOWNLOAD_BASE replaces it.
RELEASES="https://github.com/$REPO/releases"
# The tools' install scripts are under this address, as
# <tool>/main/install.sh, unless BUNKI_TOOL_INSTALLER_BASE replaces it.
TOOL_INSTALLERS="https://raw.githubusercontent.com/tsukumogami"

say() {
  printf 'bunki: %s\n' "$*"
}

die() {
  printf 'bunki: %s\n' "$*" >&2
  exit 1
}

usage() {
  cat <<'EOF'
Usage: install.sh [--app-only]
       install.sh --uninstall [--purge]

Installs bunki Desktop from the latest GitHub release. On Ubuntu (x86-64) it
installs the release's .deb with sudo apt-get and asks for an administrator
password; on macOS 15 or later it installs bunki.app in ~/Applications for
the current user, without sudo.

It then installs or updates the tools bunki needs, niwa, koto and shirabe,
each with that tool's own install script, and adds the shirabe plugin to
Claude Code. A tool that's already new enough is left as it is. The tools'
installers add a line to your shell startup files.

  --app-only   install bunki alone: no tool, no plugin, and no change to any
               shell startup file
  --uninstall  remove bunki (on Ubuntu, with sudo apt-get remove); the tools
               and the plugin stay
  --purge      with --uninstall, also remove bunki's own data folders
  --help       show this help

Environment: BUNKI_VERSION picks a version; BUNKI_DOWNLOAD_BASE fetches the
package and checksums.txt from another https:// or file:// address;
BUNKI_TOOL_INSTALLER_BASE does the same for the tools' install scripts.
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

# Runs a command with stdin from /dev/null, its output in a file and its
# errors in that file's name with .err added, in its own session where the
# system allows, and kills it (with its process group) after a number of
# seconds. Returns the command's exit status, or 124 when it was killed.
run_limited() {
  local limit=$1 out=$2 pid ticks=0 status=0
  shift 2
  if command -v setsid >/dev/null 2>&1; then
    setsid "$@" </dev/null >"$out" 2>"$out.err" &
  elif command -v perl >/dev/null 2>&1; then
    perl -MPOSIX -e 'POSIX::setsid(); exec @ARGV or exit 127' -- "$@" </dev/null >"$out" 2>"$out.err" &
  else
    "$@" </dev/null >"$out" 2>"$out.err" &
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

# Writes the folders the app searches, in its order (buildPath in
# desktop/src/main/toolkit.ts), to $tmp/search-dirs and joins them in
# search_path: the PATH of the person's login shell, read with a 5-second
# limit, then the folders the toolkit installs into, then the system's.
#
# The login shell starts with the PATH a launcher gives the app, not this
# terminal's: a folder only this terminal knows is one the app won't search.
# It's read again after each tool's installer, which may have edited a
# startup file. The first call also exports SHELL when it isn't set, for those
# installers.
read_search_dirs() {
  local user marker launcher_path dir shell_path=""
  if [ -z "$login_shell" ]; then
    user=$(id -un)
    if [ "$platform" = macos ]; then
      login_shell=$(dscl . -read "/Users/$user" UserShell 2>/dev/null | awk '{ print $2 }' || true)
    elif command -v getent >/dev/null 2>&1; then
      login_shell=$(getent passwd "$user" 2>/dev/null | cut -d: -f7 || true)
    fi
    login_shell=${login_shell:-${SHELL:-/bin/sh}}
    # The tools' installers read SHELL to pick the startup file they edit,
    # and two of them stop when it isn't set.
    export SHELL="${SHELL:-$login_shell}"
  fi
  if [ "$platform" = macos ]; then
    launcher_path=/usr/bin:/bin:/usr/sbin:/sbin
  else
    launcher_path=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
  fi

  case "${login_shell##*/}" in
    bash | zsh | sh)
      marker="login-path-$$-${RANDOM}:"
      # shellcheck disable=SC2016 # the login shell expands $1 and $PATH
      if run_limited 5 "$tmp/login-path" /usr/bin/env PATH="$launcher_path" "$login_shell" -l -i -c 'printf "\n%s%s\n" "$1" "$PATH"' sh "$marker"; then
        shell_path=$(sed -n "s/^${marker}//p" "$tmp/login-path" | tail -n 1)
      fi
      ;;
  esac

  {
    (
      set -f
      IFS=:
      for dir in $shell_path; do
        printf '%s\n' "$dir"
      done
    )
    printf '%s\n' "$HOME/.tsuku/bin" "$HOME/.tsuku/tools/current" "$HOME/.local/bin" "$HOME/.claude/local" \
      "$HOME/.niwa/bin" "$HOME/.koto/bin" "$HOME/.shirabe/bin"
    if [ "$platform" = macos ]; then
      printf '%s\n' /opt/homebrew/bin /usr/local/bin /usr/bin /bin /usr/sbin /sbin
    else
      printf '%s\n' /usr/local/bin /home/linuxbrew/.linuxbrew/bin /usr/local/sbin /usr/sbin /usr/bin /sbin /bin
    fi
  } | awk '/^\// && !seen[$0]++' >"$tmp/search-dirs"
  search_path=$(paste -s -d : "$tmp/search-dirs")
}

# find_tool <name>: finds a tool the way the app does, as the first
# executable file of that name in the search folders, and reads its version
# with the command the app uses. Sets tool_path, empty when there's none, and
# tool_version, empty when the version can't be read.
find_tool() {
  local name=$1 dir
  tool_path=""
  tool_version=""
  while IFS= read -r dir; do
    if [ -f "$dir/$name" ] && [ -x "$dir/$name" ]; then
      tool_path="$dir/$name"
      break
    fi
  done <"$tmp/search-dirs"
  [ -n "$tool_path" ] || return 0

  if [ "$name" = koto ]; then
    run_limited 5 "$tmp/tool-version" /usr/bin/env PATH="$search_path" "$tool_path" version --json || return 0
    grep -Eo '"version"[[:space:]]*:[[:space:]]*"[^"]*"' "$tmp/tool-version" | head -n 1 >"$tmp/tool-version.line" || true
  else
    run_limited 5 "$tmp/tool-version" /usr/bin/env PATH="$search_path" "$tool_path" --version || return 0
    cat "$tmp/tool-version" "$tmp/tool-version.err" >"$tmp/tool-version.line"
  fi
  tool_version=$(grep -Eo '[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?' "$tmp/tool-version.line" | head -n 1 || true)
}

# 0 when the last find_tool found a version at or above a minimum.
tool_is_current() {
  [ -n "$tool_version" ] && ! version_older "$tool_version" "$1"
}

# tool_command <name>: the command a person can run to install or update a
# tool, the one the app's own pages give (INSTALL_COMMANDS in
# desktop/src/shared/toolcheck.ts).
tool_command() {
  printf 'curl -fsSL %s/%s/main/install.sh | %s\n' "$TOOL_INSTALLERS" "$1" "$(tool_shell "$1")"
}

# The shell each tool's README pipes its install script to.
tool_shell() {
  case "$1" in
    niwa) echo sh ;;
    *) echo bash ;;
  esac
}

# plugin_command: the two commands that add the shirabe plugin, as one line
# (PLUGIN_COMMANDS in desktop/src/shared/toolcheck.ts).
plugin_command() {
  printf '%s\n' 'claude plugin marketplace add "tsukumogami/shirabe" --scope user && claude plugin install shirabe@shirabe --scope user'
}

# Makes everything the script starts from here on, the tools' installers and
# claude among them, run as if the person had typed it. No BUNKI_ variable
# reaches a child process, though the script still reads its own. It works from
# the home folder rather than wherever it was run from, so claude reads no
# project's settings. An install-folder override would put a tool where bunki
# doesn't look, so it's dropped.
plain_environment() {
  local name
  for name in ${!BUNKI_@}; do
    export -n "${name?}"
  done
  unset INSTALL_DIR KOTO_INSTALL_DIR
  cd "$HOME" || die "can't open the home folder, $HOME."
  unset OLDPWD
}

# result <item> <what happened> [detail]: one closing line.
result() {
  printf '%-9s %-10s %s\n' "$1" "$2" "${3:-}" | sed 's/ *$//' >>"$tmp/results"
  if [ "$2" = failed ]; then
    failed=true
  fi
}

# note <text>: says something now and again above the closing lines, for what
# would otherwise scroll away behind the installers' own output.
note() {
  say "$*"
  printf '%s\n' "$*" >>"$tmp/notes"
}

# ensure_tool <name>: leaves a tool the app would accept as it is, and
# otherwise runs that tool's own installer. What the search finds afterwards
# decides the result, not the installer's exit status. It never stops the
# script.
ensure_tool() {
  local name=$1 minimum change status=0 script="$tmp/tool-install.sh"
  minimum=$(awk -v n="$name" '$1 == n { print $2; exit }' "$minimums" 2>/dev/null || true)
  if [ -z "$minimum" ]; then
    # An older release, picked with BUNKI_VERSION, carries no
    # toolkit-minimums.
    say "this bunki lists no minimum for $name, so any version counts."
    minimum=0.0.0
  fi

  find_tool "$name"
  if tool_is_current "$minimum"; then
    say "found $name $tool_version at $tool_path; bunki needs $minimum or later."
    result "$name" skipped "$tool_version at $tool_path"
    return 0
  fi
  if [ -n "$tool_path" ]; then
    change=updated
    say "$tool_path is ${tool_version:-an unreadable version}, and bunki needs $name $minimum or later; updating it with $name's own installer."
  else
    change=installed
    say "installing $name with its own installer."
  fi

  # The whole script arrives before any of it runs, so a cut connection
  # can't run half of one.
  rm -f "$script"
  if ! curl -fsSL --proto "$tools_proto" --proto-redir '=https' --retry 3 -o "$script" "$tools_base/$name/main/install.sh" || [ ! -s "$script" ]; then
    note "couldn't download $tools_base/$name/main/install.sh, so none of it was run."
    result "$name" failed "run: $(tool_command "$name")"
    return 0
  fi
  "$(tool_shell "$name")" <"$script" || status=$?
  if [ "$status" -ne 0 ]; then
    note "$name's installer ended with status $status."
  fi

  read_search_dirs
  find_tool "$name"
  if tool_is_current "$minimum"; then
    result "$name" "$change" "$tool_version"
    return 0
  fi
  if [ -z "$tool_path" ]; then
    note "$name still isn't in any folder bunki searches."
  else
    note "bunki still finds $tool_path first, which is ${tool_version:-an unreadable version}; it needs $name $minimum or later. Update or remove that copy."
  fi
  result "$name" failed "run: $(tool_command "$name")"
}

# plugin_listed <record>: 0 when Claude Code's installed-plugins record lists
# a shirabe plugin the app accepts: a "shirabe@<marketplace>" key with an
# entry whose installPath is absolute, in a record of at most 4 MiB
# (checkPlugin in desktop/src/main/toolkit.ts, which a test there holds this
# to). perl's JSON::PP reads it. Where perl or that module is missing, which
# a stock macOS or Ubuntu never is, the record's text is matched instead, and
# one that doesn't end as an object does is refused.
plugin_listed() {
  local record=$1
  [ -f "$record" ] && [ -r "$record" ] || return 1
  [ "$(wc -c <"$record")" -le 4194304 ] || return 1
  if command -v perl >/dev/null 2>&1 && perl -MJSON::PP -e 1 2>/dev/null; then
    # shellcheck disable=SC2016 # the variables are perl's
    perl -MJSON::PP -e '
      local $/;
      open(my $in, "<", $ARGV[0]) or exit 1;
      my $doc = eval { decode_json(<$in>) };
      exit 1 unless ref $doc eq "HASH" && ref $doc->{plugins} eq "HASH";
      my $plugins = $doc->{plugins};
      for my $key (grep { /^shirabe@/ } keys %$plugins) {
        next unless ref $plugins->{$key} eq "ARRAY";
        for my $entry (@{ $plugins->{$key} }) {
          next unless ref $entry eq "HASH";
          my $path = $entry->{installPath};
          exit 0 if defined $path && !ref $path && $path =~ m{^/};
        }
      }
      exit 1;
    ' "$record" 2>/dev/null
    return
  fi
  tr -d '[:space:]' <"$record" | grep -Eq '"shirabe@[^"]*":\[[^]]*"installPath":"/[^]]*\].*\}$'
}

# Adds the shirabe plugin through the claude the app would find, unless
# Claude Code's record already lists it. What the record says afterwards
# decides the result. It never stops the script.
ensure_plugin() {
  local record="${CLAUDE_CONFIG_DIR:-$HOME/.claude}/plugins/installed_plugins.json" url
  if plugin_listed "$record"; then
    say "Claude Code already has the shirabe plugin."
    result plugin skipped
    return 0
  fi
  find_tool claude
  if [ -z "$tool_path" ]; then
    url=$(awk '$1 == "claude" { print $3; exit }' "$minimums" 2>/dev/null || true)
    note "the shirabe plugin needs Claude Code, and no claude was found. Install it from ${url:-https://docs.anthropic.com/en/docs/claude-code/setup} first."
  else
    say "adding the shirabe plugin with $tool_path."
    # The same two commands plugin_command prints. claude gets the PATH the
    # app would give it: an npm-installed one needs node from there.
    if /usr/bin/env PATH="$search_path" "$tool_path" plugin marketplace add "tsukumogami/shirabe" --scope user </dev/null &&
      /usr/bin/env PATH="$search_path" "$tool_path" plugin install shirabe@shirabe --scope user </dev/null; then
      if plugin_listed "$record"; then
        result plugin installed
        return 0
      fi
      note "claude finished, but $record doesn't list the shirabe plugin."
    else
      note "claude couldn't add the shirabe plugin."
    fi
  fi
  result plugin failed "run: $(plugin_command)"
}

# The closing lines: anything worth repeating, then one line per item in a
# fixed order, then the README's next step.
print_results() {
  local line
  printf '\n'
  if [ -f "$tmp/notes" ]; then
    while IFS= read -r line; do
      say "$line"
    done <"$tmp/notes"
  fi
  if [ "$app_only" = false ] && [ -n "${BUNKI_TOOL_INSTALLER_BASE:-}" ]; then
    say "the tools' installers came from BUNKI_TOOL_INSTALLER_BASE: $tools_base"
  fi
  while IFS= read -r line; do
    say "$line"
  done <"$tmp/results"
  say 'next: open bunki from your applications (README, "Start your first task")'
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
  # The minimums file inside the checked .deb, for ensure_tool. A .deb that
  # doesn't hold one leaves the file absent, and ensure_tool says so.
  if ! dpkg-deb --fsys-tarfile "$tmp/$artifact" 2>/dev/null | tar -xOf - ./opt/bunki/resources/toolkit-minimums >"$tmp/toolkit-minimums" 2>/dev/null; then
    rm -f "$tmp/toolkit-minimums"
  fi
  say "installing $artifact with sudo apt-get"
  # apt-get runs with stdin from /dev/null so neither it nor a package
  # script reads the rest of this script from the pipe.
  if ! (cd "$tmp" && sudo apt-get install -y "./$artifact" </dev/null); then
    die "apt-get couldn't install $artifact. Any per-user copy from an earlier install was left in place."
  fi
  # That was the last use of sudo. What's fetched after this must not find an
  # administrator password still cached.
  sudo -k </dev/null || true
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

  # Every download goes over HTTPS only, redirects included: bunki's package
  # from the release's download folder, and each tool's installer from that
  # tool's main branch, below. The exception is for tests: a
  # BUNKI_DOWNLOAD_BASE or BUNKI_TOOL_INSTALLER_BASE that is itself a file://
  # address is read as files.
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

  tools_base=${BUNKI_TOOL_INSTALLER_BASE:-$TOOL_INSTALLERS}
  tools_base=${tools_base%/}
  case "$tools_base" in
    https://*) tools_proto='=https' ;;
    file://*) tools_proto='=file' ;;
    *) die "BUNKI_TOOL_INSTALLER_BASE must be an https:// or file:// address, and '$tools_base' isn't. Nothing was downloaded." ;;
  esac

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
  # The version in the package's name; a .deb writes a release's first '-'
  # as '~'.
  version=${artifact#bunki[-_]}
  version=${version%"$suffix"}
  result app installed "${version/\~/-}"

  if [ "$app_only" = false ]; then
    if [ -n "${BUNKI_TOOL_INSTALLER_BASE:-}" ]; then
      say "downloading the tools' installers from BUNKI_TOOL_INSTALLER_BASE: $tools_base"
    fi
    read_search_dirs
    ensure_tool niwa
    ensure_tool koto
    ensure_tool shirabe
    ensure_plugin
  fi
  print_results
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

  say "niwa, koto, shirabe and the shirabe plugin stay as they are; this script doesn't remove them."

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
  app_only=false
  failed=false
  login_shell=""
  for arg in "$@"; do
    case "$arg" in
      --app-only) app_only=true ;;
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
  if [ "$app_only" = true ] && [ "$uninstall" = true ]; then
    die "--app-only goes with an install, not with --uninstall, which removes bunki alone anyway."
  fi
  [ -n "${HOME:-}" ] || die "HOME isn't set."

  detect_platform
  set_paths
  if [ "$uninstall" = true ]; then
    do_uninstall
    return 0
  fi

  plain_environment

  # Owner-only, so nothing else on the machine can swap the checked .deb
  # before apt-get reads it. mktemp -d makes it 0700; chmod says so.
  # The name doesn't say bunki, since a tool's installer could see it.
  tmp=$(mktemp -d "${TMPDIR:-/tmp}/app-install.XXXXXX")
  trap 'rm -rf "$tmp"' EXIT
  chmod 700 "$tmp"
  do_install
  if [ "$failed" = true ]; then
    exit 1
  fi
}

main "$@"
