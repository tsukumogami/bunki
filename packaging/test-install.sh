#!/usr/bin/env bash
# pass and fail below always return 0, so `test && pass || fail` is safe.
# shellcheck disable=SC2015
#
# Runs install.sh against packages built on this machine, through
# BUNKI_DOWNLOAD_BASE, with a checksums.txt made here, in a scratch HOME. It
# never launches the app.
#
# Every run gets an environment built from nothing, so what an installer or
# claude receives is what install.sh gave it and what a login shell adds. The
# tools' installers and claude are stand-ins that record what they receive;
# no case fetches a tool's real installer, but for --real-installers (below).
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
#   which dpkg reports bunki installed; sudo runs nothing else but its own
#   -v and -k; the download address is printed; a second install over the
#   first works;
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
# On both: an unsupported system and an unsupported processor are refused
# before any download; no sha256sum or shasum, a version that is neither a
# release's nor a commit's, a plain-HTTP address for the package or for the
# tools' installers, --purge without --uninstall, --app-only with --uninstall
# and an unknown option are all refused; --app-only fetches no installer,
# never runs claude and writes no shell startup file. For the tools and the
# plugin, each named by its own heading below: a home with nothing, a second
# run, one installer failing, an installer cut short, tools below, at and
# above their minimums, an older copy found first, a tool the search doesn't
# cover, the plugin command failing, no claude, and nothing an installer or
# claude receives holding "bunki". --uninstall after the whole route leaves
# the tools, the plugin and the startup files as they were. Last comes the
# check --real-installers makes, on stand-ins: a sound route, a failed
# download, a download that hangs, a fault, and a failed download beside one.
# It runs the app's own check, so it needs Node 22.18 or later.
#
# Before any case, on both, it reads README.md: the command under each
# system's heading must be the one the cases stand for (install.sh from the
# latest release, piped to bash with no option), and the table under "What the
# install changes" must hold the paths of the guide's table and the app's own
# places, no more and no fewer. A read that finds nothing fails.
#
# With --real-installers it runs one case only: the whole route with the
# tools' real installers from GitHub, and claude still a stand-in. It then
# checks that the only files added, changed or removed in the home are ones
# both the table under "What the script changes" in
# docs/install/install-script.md and the README's table name, that the app's
# own check passes every tool and the plugin, and that a second run skips them
# all. It runs on GitHub Actions only, since it runs whatever the
# tools' main branches hold; GITHUB_TOKEN, when set, is passed on for the
# installers' release lookups. When nothing is wrong but that a tool's
# installer couldn't be downloaded, its server being out of reach, it exits 75
# after a "test-install: failed download: " line for each, and
# packaging/repeat-on-outage.sh runs it again. Each run has a home of its own,
# and with BUNKI_TEST_APT=real the .deb is off the machine when it ends.
#
# Exit status: 0 when every check passed, 1 when one failed, 2 when the test
# can't run here, and 75 as above.
#
# Usage: test-install.sh <folder holding the package for this system> <version> [--real-installers]
set -euo pipefail

real_installers=false
if [ "$#" -eq 3 ] && [ "$3" = --real-installers ]; then
  real_installers=true
  if [ "${GITHUB_ACTIONS:-}" != true ]; then
    echo "test-install: --real-installers runs on GitHub Actions only" >&2
    exit 2
  fi
elif [ "$#" -ne 2 ]; then
  echo "usage: test-install.sh <package folder> <version> [--real-installers]" >&2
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

# The name doesn't say bunki: the scratch homes are in here, and a case checks
# that nothing an installer receives does.
work=$(mktemp -d "${TMPDIR:-/tmp}/install-test.XXXXXX")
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

# Stand-ins. $work/log holds a gh that records each call, and a curl that
# records each call in $STUB_LOG and runs the real one, unless STUB_OFFLINE=1
# and the address is https://, or STUB_CUT names the tool whose installer it's
# fetching: that one arrives cut short, with curl's status for it. STUB_DOWN
# holds <tool>:<status> pairs: that tool's installer fails with that HTTP
# error, in curl's words. STUB_HANG names the tool whose installer the real
# curl asks for at STUB_HANG_URL instead.
# $work/fake-apt holds sudo, apt-get and dpkg-query: sudo records each call,
# fails when STUB_SUDO_FAIL=1, and otherwise runs the command as the current
# user; apt-get records each call with the mode of the folder it runs in,
# fails an install when STUB_APT_FAIL=1, and keeps the package's state in
# $STUB_STATE; dpkg-query reads that state.
real_curl=$(command -v curl)
mkdir "$work/log" "$work/fake-apt" "$work/arm" "$work/bsd" "$work/sw14" "$work/sw15"
cat > "$work/log/curl" << EOF
#!/bin/sh
echo "curl \$*" >> "\$STUB_LOG"
out="" previous="" url=""
for arg in "\$@"; do
  [ "\$previous" = -o ] && out=\$arg
  previous=\$arg url=\$arg
done
case "\$url" in
  https://*) [ "\${STUB_OFFLINE:-}" = 1 ] && exit 6 ;;
  file://*/"\${STUB_CUT:-none}"/main/install.sh)
    head -n 8 "\${url#file://}" > "\$out"
    exit 18
    ;;
  file://*/"\${STUB_HANG:-none}"/main/install.sh)
    for arg in "\$@"; do
      shift
      [ "\$arg" = "\$url" ] && arg=\$STUB_HANG_URL
      set -- "\$@" "\$arg"
    done
    exec "$real_curl" "\$@" --proto =http
    ;;
esac
for down in \${STUB_DOWN:-}; do
  case "\$url" in
    file://*/"\${down%%:*}"/main/install.sh)
      echo "curl: (22) The requested URL returned error: \${down#*:}" >&2
      exit 22
      ;;
  esac
done
exec "$real_curl" "\$@"
EOF
cat > "$work/log/gh" << 'EOF'
#!/bin/sh
echo "gh $*" >> "$STUB_LOG"
exit 1
EOF
cat > "$work/fake-apt/sudo" << 'EOF'
#!/bin/sh
echo "sudo $*" >> "$STUB_LOG"
[ "${STUB_SUDO_FAIL:-}" = 1 ] && exit 1
case "$1" in -v | -k) exit 0 ;; esac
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
cat > "$work/bsd/uname" << 'EOF'
#!/bin/sh
case "$1" in
  -m) echo x86_64 ;;
  *) echo FreeBSD ;;
esac
EOF
printf '#!/bin/sh\necho 14.6.1\n' > "$work/sw14/sw_vers"
printf '#!/bin/sh\necho 15.1\n' > "$work/sw15/sw_vers"
chmod +x "$work/log"/* "$work/fake-apt"/* "$work/arm/uname" "$work/bsd/uname" "$work/sw14/sw_vers" "$work/sw15/sw_vers"

# The tools' installers, served as $tools/<name>/main/install.sh. Each records
# the shell that runs it and everything it receives, then does what the real
# one does in outline: puts the tool at version 99.0.0 in ~/.<name>/bin and
# adds a line to the shell startup files, once. STUB_FAIL names tools whose
# installer stops before it installs anything, and STUB_NO_RC=1 leaves the
# startup files alone.
tools="$work/tools"
for name in niwa koto shirabe; do
  mkdir -p "$tools/$name/main"
  {
    printf '#!/bin/sh\nname=%s\n' "$name"
    cat << 'EOF'
echo "installer $name shell=$(ps -o comm= -p $$ | sed 's|.*/||; s/^-//') args=$#" >> "$STUB_LOG"
{
  env
  pwd
  echo "$0 $*"
} > "$STUB_STATE/received.$name"
case " ${STUB_FAIL:-} " in *" $name "*)
  echo "$name: no release found" >&2
  exit 1
  ;;
esac
mkdir -p "$HOME/.$name/bin"
{
  echo '#!/bin/sh'
  if [ "$name" = koto ]; then
    # koto's version comes from its JSON alone, as the app reads it.
    echo '[ "$*" = "version --json" ] || exit 2'
    echo 'echo "{\"commit\":\"0000000\",\"version\":\"99.0.0\"}"'
  else
    echo '[ "$*" = --version ] || exit 2'
    echo "echo '$name 99.0.0'"
  fi
} > "$HOME/.$name/bin/$name"
chmod +x "$HOME/.$name/bin/$name"
echo "export PATH=\"$HOME/.$name/bin:\$PATH\"" > "$HOME/.$name/env"
[ "${STUB_NO_RC:-}" = 1 ] && exit 0
for rc in .zshenv .bashrc .bash_profile; do
  grep -qsF ".$name/env" "$HOME/$rc" || printf '\n# %s\n. "%s"\n' "$name" "$HOME/.$name/env" >> "$HOME/$rc"
done
EOF
  } > "$tools/$name/main/install.sh"
done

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
# stand-ins.
new_case() {
  h=$(mktemp -d "$work/home.XXXXXX")
  export STUB_LOG="$h.log" STUB_STATE="$h.state"
  mkdir "$STUB_STATE"
  : > "$STUB_LOG"
}

# run_installer <home> <base> <output file> [args...]: runs install.sh as
# `curl ... | bash` would, in an environment holding HOME, PATH, SHELL,
# TMPDIR, the stand-ins' STUB_ variables, the BUNKI_ variables set by the test
# and extra VAR=value pairs from EXTRA_ENV, and nothing of the caller's. PATH
# is TEST_PATH, the system's with the stand-ins in front by default. The tools'
# installers come from TOOLS_BASE, the stand-ins by default; "real" leaves
# install.sh its own address.
run_installer() {
  local h=$1 base=$2 out=$3 name
  local vars=()
  shift 3
  for name in $(compgen -v STUB_); do
    vars+=("$name=${!name}")
  done
  if [ "${TOOLS_BASE:-}" != real ]; then
    vars+=("BUNKI_TOOL_INSTALLER_BASE=${TOOLS_BASE:-file://$tools}")
  fi
  # shellcheck disable=SC2086 # EXTRA_ENV is a list of VAR=value words
  env -i HOME="$h" PATH="${TEST_PATH:-$fake_path}" SHELL="${SHELL:-/bin/bash}" TMPDIR="${TMPDIR:-/tmp}" "${vars[@]}" \
    BUNKI_VERSION="${BUNKI_VERSION_OVERRIDE:-$version}" BUNKI_DOWNLOAD_BASE="$base" ${EXTRA_ENV:-} \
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
  local h=$1 mode=${2:-fake} leftover
  if [ "$platform" = macos ]; then
    local app="$h/Applications/bunki.app"
    if [ -d "$app" ] && [ ! -L "$app" ]; then pass "bunki.app is a real folder in ~/Applications"; else fail "$app isn't a real folder"; fi
    if codesign --verify --deep --strict "$app"; then pass "the installed bunki.app's signature verifies"; else fail "the installed bunki.app's signature doesn't verify"; fi
    # grep reads all of codesign's output: with -q it could stop early, and
    # pipefail would then report codesign's SIGPIPE.
    if codesign -dv "$app" 2>&1 | grep -x 'Signature=adhoc' > /dev/null; then pass "the installed bunki.app is ad-hoc signed"; else fail "the installed bunki.app isn't ad-hoc signed"; fi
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
  return 0
}

# expect_app_only <home> <output file>: the run installed the app and nothing
# else: no installer fetched, no claude, no startup file, one closing line.
expect_app_only() {
  local h=$1 out=$2 rc
  for rc in .bashrc .bash_profile .profile .zshrc .zshenv .zprofile .config/fish/config.fish; do
    [ -e "$h/$rc" ] && fail "--app-only wrote $h/$rc"
  done
  grep -Eq '^(installer|claude|gh) |/main/install\.sh' "$STUB_LOG" && fail "--app-only fetched or ran more than the app" || pass "--app-only fetches no installer and never runs claude"
  expect_closing "$out" "app       installed  $app_version"
}

# expect_closing <output file> <line>...: the output's closing lines are
# exactly these, in this order, and the last line of all names the README's
# next step.
expect_closing() {
  local out=$1
  shift
  sed -n 's/^bunki: //p' "$out" | grep -E '^(app|niwa|koto|shirabe|plugin) +(installed|updated|skipped|failed)( |$)' > "$work/closing" || true
  printf '%s\n' "$@" > "$work/expected"
  if diff "$work/expected" "$work/closing" > "$work/closing.diff"; then
    pass "the closing lines are right"
  else
    fail "the closing lines are wrong (< expected, > printed):"
    cat "$work/closing.diff" >&2
  fi
  tail -n 1 "$out" | grep -qxF 'bunki: next: open bunki from your applications (README, "Start your first task")' && pass "the last line names the next step" || fail "the last line doesn't name the next step"
}

# snapshot <home>: every file and link in a home, with each file's checksum.
snapshot() {
  (
    cd "$1"
    find . -type f -exec cksum {} +
    find . -type l -exec sh -c 'for link; do echo "$link -> $(readlink "$link")"; done' sh {} +
  ) | LC_ALL=C sort
}

# make_tool <folder> <name> <version>: a tool that prints that version.
make_tool() {
  mkdir -p "$1"
  if [ "$2" = koto ]; then
    printf '#!/bin/sh\n[ "$*" = "version --json" ] || exit 2\necho "{\\"version\\":\\"%s\\"}"\n' "$3" > "$1/koto"
  else
    printf '#!/bin/sh\n[ "$*" = --version ] || exit 2\necho "%s %s"\n' "$2" "$3" > "$1/$2"
  fi
  chmod +x "$1/$2"
}

# make_claude <home>: a claude in ~/.local/bin that records each call and what
# it receives, and writes the installed-plugins record on a plugin install.
# STUB_CLAUDE=fail makes every plugin command fail, and STUB_CLAUDE=silent
# makes the install succeed without a record.
make_claude() {
  mkdir -p "$1/.local/bin"
  cat > "$1/.local/bin/claude" << 'EOF'
#!/bin/sh
{
  env
  pwd
  echo "$0 $*"
} >> "$STUB_STATE/received.claude"
[ "$*" = --version ] && echo "99.0.0 (Claude Code)" && exit 0
echo "claude $*" >> "$STUB_LOG"
[ "${STUB_CLAUDE:-}" = fail ] && exit 1
[ "$1 $2" = "plugin install" ] && [ "${STUB_CLAUDE:-}" != silent ] || exit 0
dir="${CLAUDE_CONFIG_DIR:-$HOME/.claude}/plugins"
mkdir -p "$dir"
printf '{"version":2,"plugins":{"%s":[{"scope":"user","installPath":"%s/cache/shirabe"}]}}\n' "$3" "$dir" > "$dir/installed_plugins.json"
EOF
  chmod +x "$1/.local/bin/claude"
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

# table_paths <file> <heading>: the path in the first column of each row of
# the table under that heading, sorted.
table_paths() {
  awk -v heading="$2" '/^#+ / { on = ($0 == heading) } on && /^\| `/ { print $2 }' "$1" | LC_ALL=C sort
}

echo "== the README's command and list of changed files"
# run_installer runs install.sh as this command would once curl has fetched
# it, so the cases below say nothing about any other command.
route_command='curl -fsSL https://github.com/tsukumogami/bunki/releases/latest/download/install.sh | bash'
for heading in "### Ubuntu" "### macOS"; do
  command=$("$repo/packaging/readme-command.sh" "$repo/README.md" "$heading") || command=
  if [ -z "$command" ]; then
    fail "the README has no command under \"$heading\""
  elif [ "$command" = "$route_command" ]; then
    pass "the README's command under \"$heading\" is the one the cases stand for"
  else
    fail "the README's command under \"$heading\" isn't the one the cases stand for: $command"
  fi
done
table_paths "$repo/docs/install/install-script.md" "## What the script changes" > "$work/guide-table"
table_paths "$repo/README.md" "### What the install changes" > "$work/readme-table"
[ -s "$work/guide-table" ] && pass "the guide's table names files" || fail "no table under \"What the script changes\" in docs/install/install-script.md"
[ -s "$work/readme-table" ] && pass "the README's table names files" || fail "no table under \"What the install changes\" in README.md"
# The guide's table leaves out the app itself, which the README's has.
# shellcheck disable=SC2016 # the backquotes are the tables' own
{ cat "$work/guide-table"; printf '%s\n' '`/opt/bunki`' '`~/Applications/bunki.app`'; } | LC_ALL=C sort > "$work/route-table"
if diff "$work/route-table" "$work/readme-table" > "$work/table.diff"; then
  pass "the README's table names the guide's paths and the app's"
else
  fail "the README's table differs from the guide's paths and the app's (< missing from the README, > only in the README):"
  cat "$work/table.diff" >&2
fi

# The version the closing line gives: the one in the package's name, where a
# .deb writes a release's first '-' as '~'.
if [ "$platform" = macos ]; then
  app_version=$version
  minimums=$(unzip -p "$serve/$artifact" bunki.app/Contents/Resources/toolkit-minimums)
else
  app_version=${artifact#bunki_}
  app_version=${app_version%_amd64.deb}
  app_version=${app_version/\~/-}
  minimums=$(dpkg-deb --fsys-tarfile "$serve/$artifact" | tar -xOf - ./opt/bunki/resources/toolkit-minimums)
fi

# minimum_of <name>: a tool's minimum in the package's toolkit-minimums.
minimum_of() {
  printf '%s\n' "$minimums" | awk -v n="$1" '$1 == n { print $2; exit }'
}

# below <version>: a version one step below it.
below() {
  local major minor patch
  IFS=. read -r major minor patch << EOF
$1
EOF
  if [ "$patch" -gt 0 ]; then
    echo "$major.$minor.$((patch - 1))"
  elif [ "$minor" -gt 0 ]; then
    echo "$major.$((minor - 1)).999"
  else
    echo "$((major - 1)).999.999"
  fi
}
niwa_min=$(minimum_of niwa) koto_min=$(minimum_of koto) shirabe_min=$(minimum_of shirabe)
if [ -z "$niwa_min" ] || [ -z "$koto_min" ] || [ -z "$shirabe_min" ]; then
  echo "test-install: the package's toolkit-minimums lacks a tool:" >&2
  printf '%s\n' "$minimums" >&2
  exit 2
fi

# The closing lines' commands, as the app's pages give them
# (desktop/test/toolcheck.test.mjs holds install.sh to those).
run_niwa='run: curl -fsSL https://raw.githubusercontent.com/tsukumogami/niwa/main/install.sh | sh'
run_koto='run: curl -fsSL https://raw.githubusercontent.com/tsukumogami/koto/main/install.sh | bash'
run_shirabe='run: curl -fsSL https://raw.githubusercontent.com/tsukumogami/shirabe/main/install.sh | bash'
run_plugin='run: claude plugin marketplace add "tsukumogami/shirabe" --scope user && claude plugin install shirabe@shirabe --scope user'

# install.sh searches the folders the login shell adds and the system's, which
# a scratch HOME doesn't replace. A tool there would change what the cases
# find, and a claude there would be a real one.
login=$(if [ "$platform" = macos ]; then dscl . -read "/Users/$(id -un)" UserShell | awk '{ print $2 }'; else getent passwd "$(id -un)" | cut -d: -f7; fi)
mkdir "$work/empty-home"
# shellcheck disable=SC2016 # the login shell expands $PATH
login_path=$(env -i HOME="$work/empty-home" PATH="$system_path" "${login:-/bin/sh}" -l -i -c 'printf "\n%s\n" "$PATH"' < /dev/null 2> /dev/null | tail -n 1 || true)
while IFS= read -r dir; do
  for name in niwa koto shirabe claude; do
    if [ -x "$dir/$name" ]; then
      echo "test-install: $dir/$name is installed for the whole system, so the cases can't be run here" >&2
      exit 2
    fi
  done
done << EOF
$(printf '%s\n' "$login_path:$system_path:/usr/local/bin:/opt/homebrew/bin:/home/linuxbrew/.linuxbrew/bin:/usr/local/sbin" | tr ':' '\n' | grep '^/')
EOF

# The time one try at a tool's installer may take, and the time after which
# curl starts no further try at it, in seconds. The scripts are a few KB.
fetch_limit=30
retry_limit=60

# limit_curl <folder> <curl> <seconds> <seconds>: a curl in that folder that
# gives those two limits to the fetches of the three tools' install scripts,
# which install.sh makes with none, so one that hangs ends as a failed
# download. Every other call, the installers' own included, goes to the given
# curl as it came.
limit_curl() {
  mkdir -p "$1"
  cat > "$1/curl" << EOF
#!/bin/sh
for url in "\$@"; do :; done
case "\$url" in
  */niwa/main/install.sh | */koto/main/install.sh | */shirabe/main/install.sh)
    exec "$2" --max-time $3 --retry-max-time $4 "\$@"
    ;;
esac
exec "$2" "\$@"
EOF
  chmod +x "$1/curl"
}

# failed_downloads <install.sh's output>: one line for each tool whose
# installer couldn't be downloaded because its server was out of reach: the
# tool, install.sh's message, and curl's error, with tabs between. curl's
# error has to stand on the line right before install.sh's message (which
# install.sh repeats at the end without it) and be one of these:
#
#   5, 6, 7      the server's name wasn't found, or it took no connection
#   16, 18, 92   the transfer broke off
#   28           a time limit passed
#   35           the TLS connection wasn't made
#   52, 55, 56   the connection was dropped
#   22           an HTTP error, and that 408, 429 or 5xx
#
# Any other HTTP error, 404 and 403 among them, any other curl error, and one
# that's missing or worded differently is left out, so it counts as a fault
# like any other.
failed_downloads() {
  awk '
    /^bunki: couldn.t download .*\/(niwa|koto|shirabe)\/main\/install\.sh, so none of it was run\.$/ &&
    (previous ~ /^curl: \((5|6|7|16|18|28|35|52|55|56|92)\) / ||
      previous ~ /^curl: \(22\) .* error: (408|429|5[0-9][0-9])$/) {
      name = $0
      sub(/\/main\/install\.sh, so none of it was run\.$/, "", name)
      sub(/.*\//, "", name)
      print name "\t" substr($0, 8) "\t" previous
    }
    { previous = $0 }
  ' "$1"
}

# check_route <PATH>: the whole route in a new home, with the installers at
# TOOLS_BASE, and what it left. Sets route_status: 0 when every check passed, 1
# when one failed, and 75 when nothing is wrong but the downloads
# failed_downloads names, each of which it prints. A tool in LEFT_BEHIND is in
# the home before the route starts, for the case that plants one.
check_route() {
  local route_path=$1 failed_before=$failures ended=0 missing name message reason
  new_case
  make_claude "$h"
  [ -z "${LEFT_BEHIND:-}" ] || make_tool "$h/.$LEFT_BEHIND/bin" "$LEFT_BEHIND" 99.0.0
  snapshot "$h" > "$work/before"
  TEST_PATH=$route_path EXTRA_ENV="${GITHUB_TOKEN:+GITHUB_TOKEN=$GITHUB_TOKEN}" run_installer "$h" "$base" "$work/real1" || ended=$?
  cat "$work/real1"
  failed_downloads "$work/real1" > "$work/missing"
  missing=" $(cut -f 1 "$work/missing" | tr '\n' ' ')"
  # A failed download explains a route that ran to its end and exited 1. The
  # closing lines are checked for each tool and the plugin below, so another
  # one that failed still counts.
  if [ -s "$work/missing" ]; then
    if [ "$ended" -eq 1 ] && tail -n 1 "$work/real1" | grep '^bunki: next: ' > /dev/null; then
      echo "the route exited 1 after a failed download"
    else
      fail "the route had a failed download and didn't end as it should then (status $ended)"
    fi
  elif [ "$ended" -eq 0 ]; then
    pass "the route exits 0"
  else
    fail "the route failed"
  fi
  snapshot "$h" > "$work/after"
  # A changed file is reported as the tables name it, by its first folder, or
  # as the app's own path, which the guide's table leaves out.
  LC_ALL=C comm -3 "$work/before" "$work/after" | tr -d '\t' | sed 's|^[^.]*\./||' | awk -F/ '$1 == "Applications" { print $1 "/" $2; next } { print $1 }' | sort -u > "$work/changed"
  [ -s "$work/changed" ] && pass "the route changed files in the home" || fail "the route changed no file in the home"
  while IFS= read -r path; do
    grep -qxF "\`~/$path\`" "$work/route-table" && pass "the guide's table names ~/$path, or it's the app itself" || fail "the route changed ~/$path, which isn't the app and which the table in docs/install/install-script.md doesn't name"
    grep -qxF "\`~/$path\`" "$work/readme-table" && pass "the README's table names ~/$path" || fail "the route changed ~/$path, which the table in README.md doesn't name"
  done < "$work/changed"
  for name in niwa koto shirabe plugin; do
    case "$missing" in
      *" $name "*)
        grep -Eq "^bunki: $name +failed" "$work/real1" && echo "$name's installer wasn't downloaded, and $name is reported failed" || fail "$name's installer wasn't downloaded, and $name isn't reported failed"
        ;;
      *) grep -Eq "^bunki: $name +installed" "$work/real1" && pass "$name is reported installed" || fail "$name isn't reported installed" ;;
    esac
  done
  # The app's own check, started as a launcher would start it. It may refuse
  # the tools whose installer wasn't downloaded, and nothing else.
  # shellcheck disable=SC2086 # $missing is a list of names
  if env -i HOME="$h" PATH=/usr/bin:/bin "$(command -v node)" --input-type=module -e '
    const { findToolkit } = await import(process.argv[1]);
    const missing = process.argv.slice(2);
    const kit = await findToolkit({ ...process.env });
    let bad = 0;
    for (const t of [...kit.tools, { name: "plugin", ...kit.plugin }]) {
      console.log(t.name, t.problem, t.version ?? "", t.path ?? t.record ?? "");
      if (t.problem !== "ok" && !missing.includes(t.name)) bad++;
    }
    process.exit(bad === 0 ? 0 : 1);
  ' "file://$repo/desktop/src/main/toolkit.ts" $missing; then pass "the app's own check accepts every tool that was downloaded, and the plugin"; else fail "the app's own check refuses what the route installed"; fi
  if [ -s "$work/missing" ]; then
    # It would fetch the missing tool, and so say nothing about skipping.
    echo "no second run, since a tool is missing"
  else
    if TEST_PATH=$route_path EXTRA_ENV="${GITHUB_TOKEN:+GITHUB_TOKEN=$GITHUB_TOKEN}" run_installer "$h" "$base" "$work/real2"; then pass "a second run exits 0"; else fail "the second run failed"; fi
    cat "$work/real2"
    for name in niwa koto shirabe plugin; do
      grep -Eq "^bunki: $name +skipped" "$work/real2" && pass "$name is skipped the second time" || fail "$name isn't skipped the second time"
    done
    snapshot "$h" > "$work/again"
    diff "$work/after" "$work/again" && pass "the second run leaves every file as it was" || fail "the second run changed files"
  fi
  if [ "$real_installers" = true ] && [ "$real_apt" = true ]; then
    TEST_PATH=$route_path run_installer "$h" "$base" "$work/real3" --uninstall || fail "--uninstall failed"
    deb_installed real && fail "the bunki package is still installed after --uninstall" || pass "the bunki package is off the machine again"
  fi
  while IFS=$'\t' read -r name message reason; do
    echo "test-install: failed download: $message ($reason)"
  done < "$work/missing"
  if [ "$failures" -ne "$failed_before" ]; then
    route_status=1
  elif [ -s "$work/missing" ]; then
    route_status=75
  else
    route_status=0
  fi
}

if [ "$real_installers" = true ]; then
  echo "== the whole route with the tools' real installers"
  route_path=$system_path
  [ "$platform" = linux ] && [ "$real_apt" = false ] && route_path=$fake_path
  next_curl=$(PATH=$route_path && command -v curl)
  # PLANTED, to be taken out: in the first try, koto's installer answers 503
  # and shirabe's comes from a server that never answers.
  if [ ! -e "$RUNNER_TEMP/planted" ]; then
    touch "$RUNNER_TEMP/planted"
    perl -MIO::Socket::INET -e '
      my $server = IO::Socket::INET->new(Listen => 20, LocalAddr => "127.0.0.1", LocalPort => 0) or die "no server: $!";
      open(my $out, ">", $ARGV[0]) or die; print $out $server->sockport; close $out;
      sleep 300;
    ' "$work/planted-port" > /dev/null 2>&1 &
    sleep 2
    mkdir "$work/plant"
    cat > "$work/plant/curl" << EOF
#!/bin/sh
for url in "\$@"; do :; done
case "\$url" in
  */koto/main/install.sh)
    echo "curl: (22) The requested URL returned error: 503" >&2
    exit 22
    ;;
  */shirabe/main/install.sh)
    for arg in "\$@"; do
      shift
      [ "\$arg" = "\$url" ] && arg="https://127.0.0.1:$(cat "$work/planted-port")/"
      set -- "\$@" "\$arg"
    done
    ;;
esac
exec "$next_curl" "\$@"
EOF
    chmod +x "$work/plant/curl"
    next_curl="$work/plant/curl"
  fi
  limit_curl "$work/limit" "$next_curl" "$fetch_limit" "$retry_limit"
  export TOOLS_BASE=real
  check_route "$work/limit:$route_path"
  case "$route_status" in
    0) echo "test-install: the real installers' route passed for $artifact" ;;
    75) echo "test-install: only downloads failed" >&2 ;;
    *) echo "test-install: $failures check(s) failed" >&2 ;;
  esac
  exit "$route_status"
fi

if [ "$real_apt" = true ]; then main_mode=real; else main_mode=fake; fi

echo "== install, reinstall, uninstall ($main_mode apt)"
new_case
if TEST_PATH=$main_path run_installer "$h" "$base" "$work/out1" --app-only; then pass "install exits 0"; else fail "install failed:"; cat "$work/out1" >&2; fi
cat "$work/out1"
expect_installed "$h" "$main_mode"
expect_app_only "$h" "$work/out1"
grep -qF "downloading from BUNKI_DOWNLOAD_BASE: $base" "$work/out1" && pass "the download address is printed" || fail "the download address isn't printed"
if [ "$platform" = linux ]; then
  grep -q 'about to ask for an administrator password' "$work/out1" && pass "the password prompt is announced" || fail "the password prompt isn't announced"
  if [ "$real_apt" = false ]; then
    grep -qxF "apt-get install -y ./$artifact mode=700" "$STUB_LOG" && pass "apt-get installs ./$artifact from an owner-only folder" || { fail "apt-get wasn't run as install -y ./$artifact from a 0700 folder:"; cat "$STUB_LOG" >&2; }
    others=$(grep '^sudo ' "$STUB_LOG" | grep -vxF -e "sudo -v" -e "sudo -k" | grep -vxF "sudo apt-get install -y ./$artifact" || true)
    [ -z "$others" ] && pass "sudo runs only its own -v and -k and apt-get install" || fail "sudo ran something else: $others"
  fi
  [ ! -e "$h/.local/share/bunki" ] && pass "nothing is unpacked under ~/.local/share" || fail "the install wrote ~/.local/share/bunki"
fi
if [ "$platform" = macos ]; then
  grep -q '^sudo' "$STUB_LOG" && fail "the macOS install ran sudo" || pass "the macOS install runs no sudo"
fi
if TEST_PATH=$main_path run_installer "$h" "$base" "$work/out2" --app-only; then pass "a second install over the first exits 0"; else fail "the second install failed:"; cat "$work/out2" >&2; fi
expect_installed "$h" "$main_mode"
mkdir -p "$(app_data "$h")"
touch "$(app_data "$h")/kept"
if TEST_PATH=$main_path run_installer "$h" "$base" "$work/out3" --uninstall; then pass "--uninstall exits 0"; else fail "--uninstall failed:"; cat "$work/out3" >&2; fi
cat "$work/out3"
expect_not_installed "$h" "$main_mode"
grep -q 'niwa, koto, shirabe and the shirabe plugin stay' "$work/out3" && pass "--uninstall says the tools and the plugin stay" || fail "--uninstall doesn't say the tools and the plugin stay"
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

if [ "$platform" = linux ]; then
  echo "== an old per-user copy"
  new_case
  old_copy "$h/.local/share" > "$work/old-paths"
  mkdir -p "$h/.config/bunki"
  touch "$h/.config/bunki/kept"
  if run_installer "$h" "$base" "$work/out8" --app-only; then pass "install over an old per-user copy exits 0"; else fail "install over an old per-user copy failed:"; cat "$work/out8" >&2; fi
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
  if EXTRA_ENV="XDG_DATA_HOME=$h/xdg-data" run_installer "$h" "$base" "$work/out9" --app-only; then pass "install with XDG_DATA_HOME exits 0"; else fail "install with XDG_DATA_HOME failed:"; cat "$work/out9" >&2; fi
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
  path_without "$work/noapt-bin" apt-get sudo dpkg-query curl
  if TEST_PATH="$work/log:$work/noapt-bin" run_installer "$h" "$base" "$work/out13"; then fail "install.sh went on without apt-get"; else pass "a PATH without apt-get is refused"; fi
  cat "$work/out13"
  grep -q "installs bunki through apt" "$work/out13" && grep -q 'tsuku' "$work/out13" && pass "the refusal says it installs through apt and names the other routes" || fail "the refusal doesn't explain the apt route"
  expect_no_download "a PATH without apt-get"
fi

# refuse_platform <what> <stand-in uname's folder> <what it prints>
refuse_platform() {
  new_case
  if TEST_PATH="$2:$fake_path" run_installer "$h" "$base" "$work/out12"; then fail "install.sh went on on $1"; else pass "$1 is refused"; fi
  cat "$work/out12"
  grep -qF "$3" "$work/out12" && pass "the refusal names what was found" || fail "the refusal doesn't name $3"
  grep -q 'macOS 15 or later (Apple Silicon or Intel) and on Ubuntu x86-64' "$work/out12" && pass "the refusal names the supported systems" || fail "the refusal doesn't name the supported systems"
  expect_no_download "$1"
  expect_no_apt "$1"
  [ -z "$(ls -A "$h")" ] && pass "$1 changes nothing" || fail "$1 changed the home"
}
echo "== an unsupported processor"
refuse_platform "an aarch64 Linux" "$work/arm" "Linux on aarch64"
echo "== an unsupported system"
refuse_platform "FreeBSD" "$work/bsd" "FreeBSD on x86_64"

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
grep -q '/main/install\.sh' "$STUB_LOG" && fail "a tampered package went on to the tools" || pass "a tampered package stops before any tool"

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
  if TEST_PATH="$work/sw15:$fake_path" run_installer "$h" "$base" "$work/out18" --app-only; then pass "macOS 15 is accepted"; else fail "install on macOS 15 failed:"; cat "$work/out18" >&2; fi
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
new_case
if TOOLS_BASE=http://127.0.0.1:9 run_installer "$h" "$base" "$work/out-http"; then
  fail "a plain-HTTP address for the tools' installers was accepted"
else
  grep -q 'BUNKI_TOOL_INSTALLER_BASE must be an https:// or file://' "$work/out-http" && pass "a plain-HTTP address for the tools' installers is refused" || { fail "the tools' plain-HTTP address failed for another reason:"; cat "$work/out-http" >&2; }
fi
expect_no_download "a plain-HTTP address for the tools' installers"
expect_not_installed "$h"

echo "== refused options, and --help"
# refuse_options <what it says> <option>...
refuse_options() {
  local said=$1
  shift
  if run_installer "$h" "$base" "$work/out20" "$@"; then
    fail "$* was accepted"
  else
    grep -qF -e "$said" "$work/out20" && pass "$* is refused" || { fail "$* failed for another reason:"; cat "$work/out20" >&2; }
  fi
}
new_case
refuse_options "--purge goes with --uninstall" --purge
refuse_options "--app-only goes with an install" --app-only --uninstall
refuse_options "unknown option '--bogus'" --bogus
run_installer "$h" "$base" "$work/help" --help && pass "--help exits 0" || fail "--help failed"
grep -q -e '--app-only  *install bunki alone' "$work/help" && pass "--help describes --app-only" || fail "--help doesn't describe --app-only"
grep -q 'add a line to your shell startup files' "$work/help" && pass "--help says the tools' installers edit startup files" || fail "--help doesn't say the tools' installers edit startup files"
expect_no_download "a refused option or --help"
expect_not_installed "$h"

# route <exit status> <output file> [args...]: runs the whole route in $h and
# checks its exit status.
route() {
  local want=$1 out=$2 status=0
  shift 2
  run_installer "$h" "$base" "$out" "$@" || status=$?
  cat "$out"
  [ "$status" -eq "$want" ] && pass "exits $want" || fail "exited $status, not $want"
}

# expect_calls <line>...: the installers and claude ran exactly so, in order.
expect_calls() {
  printf '%s\n' "$@" > "$work/expected"
  grep -E '^(installer|claude|gh) ' "$STUB_LOG" > "$work/calls" || true
  if diff "$work/expected" "$work/calls" > "$work/calls.diff"; then
    pass "the installers and claude ran as expected"
  else
    fail "the installers and claude didn't run as expected (< expected, > ran):"
    cat "$work/calls.diff" >&2
  fi
}
ran_niwa='installer niwa shell=sh args=0'
ran_koto='installer koto shell=bash args=0'
ran_shirabe='installer shirabe shell=bash args=0'
ran_marketplace='claude plugin marketplace add tsukumogami/shirabe --scope user'
ran_plugin='claude plugin install shirabe@shirabe --scope user'

echo "== a home with nothing"
new_case
make_claude "$h"
route 0 "$work/t1"
expect_installed "$h"
expect_calls "$ran_niwa" "$ran_koto" "$ran_shirabe" "$ran_marketplace" "$ran_plugin"
expect_closing "$work/t1" "app       installed  $app_version" "niwa      installed  99.0.0" "koto      installed  99.0.0" "shirabe   installed  99.0.0" "plugin    installed"
[ "$(grep -cF "BUNKI_TOOL_INSTALLER_BASE: file://$tools" "$work/t1")" -eq 2 ] && pass "the installers' address is printed before the first fetch and at the end" || fail "the installers' address isn't printed twice"
if [ "$platform" = linux ]; then
  dropped=$(grep -n '^sudo -k$' "$STUB_LOG" | head -n 1 | cut -d: -f1 || true)
  fetched=$(grep -n '/main/install\.sh' "$STUB_LOG" | head -n 1 | cut -d: -f1 || true)
  last=$(grep -n '^sudo ' "$STUB_LOG" | tail -n 1 | cut -d: -f1 || true)
  [ -n "$dropped" ] && [ "$dropped" -lt "$fetched" ] && [ "$dropped" -eq "$last" ] && pass "sudo -k is sudo's last call, before anything is fetched for a tool" || { fail "sudo -k isn't sudo's last call before the tools:"; cat "$STUB_LOG" >&2; }
else
  grep -q '^sudo' "$STUB_LOG" && fail "the macOS route ran sudo" || pass "the macOS route runs no sudo"
fi

echo "== a second run"
snapshot "$h" > "$work/before"
: > "$STUB_LOG"
route 0 "$work/t2"
grep -Eq '^(installer|claude) |/main/install\.sh' "$STUB_LOG" && fail "the second run fetched or ran an installer or claude" || pass "the second run fetches no installer and never runs claude"
expect_closing "$work/t2" "app       installed  $app_version" "niwa      skipped    99.0.0 at $h/.niwa/bin/niwa" "koto      skipped    99.0.0 at $h/.koto/bin/koto" "shirabe   skipped    99.0.0 at $h/.shirabe/bin/shirabe" "plugin    skipped"
snapshot "$h" > "$work/after"
diff "$work/before" "$work/after" && pass "the second run leaves every file as it was" || fail "the second run changed files"

echo "== --uninstall after the whole route"
: > "$STUB_LOG"
route_uninstall=0
run_installer "$h" "$base" "$work/t2u" --uninstall || route_uninstall=$?
cat "$work/t2u"
[ "$route_uninstall" -eq 0 ] && pass "--uninstall exits 0" || fail "--uninstall exited $route_uninstall"
expect_not_installed "$h"
grep -Eq '^(curl|installer|claude|gh) ' "$STUB_LOG" && fail "--uninstall fetched or ran something" || pass "--uninstall fetches nothing and never runs claude"
snapshot "$h" > "$work/after"
grep -v ' \./Applications/bunki\.app/\|^\./Applications/bunki\.app/' "$work/before" > "$work/before-tools" || true
diff "$work/before-tools" "$work/after" && pass "--uninstall leaves the tools, the plugin and the startup files as they were" || fail "--uninstall changed more than bunki"

echo "== nothing an installer or claude receives holds bunki"
new_case
make_claude "$h"
EXTRA_ENV="BUNKI_ANYTHING=1 INSTALL_DIR=$h/other KOTO_INSTALL_DIR=$h/other" route 0 "$work/t3"
for name in niwa koto shirabe claude; do
  received="$STUB_STATE/received.$name"
  [ -s "$received" ] || fail "$name received nothing, so the check means nothing"
  grep -i bunki "$received" && fail "$name was told about bunki" || pass "nothing $name received holds bunki"
  grep -E '^(KOTO_)?INSTALL_DIR=' "$received" && fail "$name got an install-folder override" || pass "$name got no install-folder override"
done

echo "== one installer failing"
new_case
make_claude "$h"
STUB_FAIL=koto route 1 "$work/t4"
expect_installed "$h"
expect_calls "$ran_niwa" "$ran_koto" "$ran_shirabe" "$ran_marketplace" "$ran_plugin"
expect_closing "$work/t4" "app       installed  $app_version" "niwa      installed  99.0.0" "koto      failed     $run_koto" "shirabe   installed  99.0.0" "plugin    installed"

echo "== an installer download cut short"
new_case
make_claude "$h"
STUB_CUT=niwa route 1 "$work/t5"
expect_calls "$ran_koto" "$ran_shirabe" "$ran_marketplace" "$ran_plugin"
expect_closing "$work/t5" "app       installed  $app_version" "niwa      failed     $run_niwa" "koto      installed  99.0.0" "shirabe   installed  99.0.0" "plugin    installed"

echo "== the installers' own addresses, with no network"
new_case
TOOLS_BASE=real STUB_OFFLINE=1 route 1 "$work/t6"
for name in niwa koto shirabe; do
  grep -E "^curl -fsSL --proto =https --proto-redir =https .* https://raw\.githubusercontent\.com/tsukumogami/$name/main/install\.sh\$" "$STUB_LOG" > /dev/null && pass "$name's installer is fetched over HTTPS alone" || fail "$name's installer isn't fetched as expected"
done
expect_closing "$work/t6" "app       installed  $app_version" "niwa      failed     $run_niwa" "koto      failed     $run_koto" "shirabe   failed     $run_shirabe" "plugin    failed     $run_plugin"

echo "== a tool one version below its minimum, and tools at theirs"
new_case
make_claude "$h"
make_tool "$h/.niwa/bin" niwa "$(below "$niwa_min")"
make_tool "$h/.koto/bin" koto "$koto_min"
make_tool "$h/.tsuku/bin" shirabe "$shirabe_min"
route 0 "$work/t7"
expect_calls "$ran_niwa" "$ran_marketplace" "$ran_plugin"
expect_closing "$work/t7" "app       installed  $app_version" "niwa      updated    99.0.0" "koto      skipped    $koto_min at $h/.koto/bin/koto" "shirabe   skipped    $shirabe_min at $h/.tsuku/bin/shirabe" "plugin    installed"

echo "== an older copy still found first"
new_case
make_claude "$h"
make_tool "$h/.tsuku/bin" niwa "$(below "$niwa_min")"
STUB_NO_RC=1 route 1 "$work/t8"
grep -qF "bunki still finds $h/.tsuku/bin/niwa first, which is $(below "$niwa_min")" "$work/t8" && pass "the older copy is named" || fail "the older copy isn't named"
expect_closing "$work/t8" "app       installed  $app_version" "niwa      failed     $run_niwa" "koto      installed  99.0.0" "shirabe   installed  99.0.0" "plugin    installed"

echo "== a tool only in a folder the search doesn't cover"
new_case
make_claude "$h"
make_tool "$h/elsewhere" niwa 99.1.0
TEST_PATH="$h/elsewhere:$fake_path" route 0 "$work/t9"
expect_calls "$ran_niwa" "$ran_koto" "$ran_shirabe" "$ran_marketplace" "$ran_plugin"
expect_closing "$work/t9" "app       installed  $app_version" "niwa      installed  99.0.0" "koto      installed  99.0.0" "shirabe   installed  99.0.0" "plugin    installed"

# with_tools: a home whose three tools are at their minimums.
with_tools() {
  new_case
  make_tool "$h/.niwa/bin" niwa "$niwa_min"
  make_tool "$h/.koto/bin" koto "$koto_min"
  make_tool "$h/.shirabe/bin" shirabe "$shirabe_min"
  kept=("app       installed  $app_version" "niwa      skipped    $niwa_min at $h/.niwa/bin/niwa" "koto      skipped    $koto_min at $h/.koto/bin/koto" "shirabe   skipped    $shirabe_min at $h/.shirabe/bin/shirabe")
}

echo "== the plugin command failing"
with_tools
make_claude "$h"
STUB_CLAUDE=fail route 1 "$work/t10"
expect_calls "$ran_marketplace"
expect_closing "$work/t10" "${kept[@]}" "plugin    failed     $run_plugin"

echo "== the plugin commands succeeding with no record"
with_tools
make_claude "$h"
STUB_CLAUDE=silent route 1 "$work/t11"
expect_closing "$work/t11" "${kept[@]}" "plugin    failed     $run_plugin"

echo "== no claude"
with_tools
route 1 "$work/t12"
grep -q 'needs Claude Code, and no claude was found' "$work/t12" && pass "the missing claude is named" || fail "the missing claude isn't named"
expect_closing "$work/t12" "${kept[@]}" "plugin    failed     $run_plugin"

echo "== the plugin recorded under CLAUDE_CONFIG_DIR"
with_tools
mkdir -p "$h/config/plugins"
printf '{"plugins":{"shirabe@shirabe":[{"installPath":"/anywhere"}]}}' > "$h/config/plugins/installed_plugins.json"
EXTRA_ENV="CLAUDE_CONFIG_DIR=$h/config" route 0 "$work/t13"
expect_closing "$work/t13" "${kept[@]}" "plugin    skipped"

echo "== --app-only with every tool missing"
new_case
make_claude "$h"
route 0 "$work/t14" --app-only
expect_installed "$h"
expect_app_only "$h" "$work/t14"

# The check --real-installers makes, with stand-ins.
limit_curl "$work/limit" "$work/log/curl" "$fetch_limit" "$retry_limit"

# planted <status> <what>: check_route ends with that status. Its own FAIL
# lines are what's looked for, so they're printed only when it doesn't.
planted() {
  local want=$1 got
  shift
  set +e
  (
    set -e
    unset GITHUB_TOKEN
    check_route "${LIMITED:-$work/limit}:$fake_path"
    cp "$STUB_LOG" "$work/planted.calls"
    exit "$route_status"
  ) > "$work/planted" 2>&1
  got=$?
  set -e
  if [ "$got" -eq "$want" ]; then
    pass "$* ends with status $want"
  else
    fail "$* ends with status $got, not $want:"
    cat "$work/planted" >&2
  fi
}

# says and says_not <text>: whether the last planted route printed it.
says() {
  grep -F -- "$1" "$work/planted" > /dev/null && pass "it says: $1" || fail "it doesn't say: $1"
}
says_not() {
  grep -F -- "$1" "$work/planted" > /dev/null && fail "it says: $1" || pass "it doesn't say: $1"
}
address() {
  echo "file://$tools/$1/main/install.sh"
}

echo "== the route's check: a sound route"
planted 0 "a sound route"
says_not "failed download"
for name in niwa koto shirabe; do
  grep -E "^curl --max-time 30 --retry-max-time 60 -fsSL .* $(address "$name")\$" "$work/planted.calls" > /dev/null && pass "$name's installer is fetched with the time limits" || fail "$name's installer isn't fetched with the time limits"
done
# Any other call, with its address last or not, as the installers make them.
: > "$work/other-calls"
STUB_LOG="$work/other-calls" "$work/limit/curl" -o "$work/other" -fsSL "file://$installer"
STUB_LOG="$work/other-calls" "$work/limit/curl" -fsSL "file://$serve/checksums.txt" -o "$work/other"
printf '%s\n' "curl -o $work/other -fsSL file://$installer" "curl -fsSL file://$serve/checksums.txt -o $work/other" > "$work/expected"
diff "$work/expected" "$work/other-calls" && pass "every other download goes to curl as it came, with no limit" || fail "another download was changed"

echo "== the route's check: a failed download, and nothing else"
STUB_DOWN="koto:503" planted 75 "a route whose koto installer answers 503"
says "failed download: couldn't download $(address koto), so none of it was run. (curl: (22) The requested URL returned error: 503)"
says_not "FAIL"

echo "== the route's check: a download that hangs"
# A server that takes the connection and never answers. The limits are short
# here; the sound route above shows the ones given otherwise.
perl -MIO::Socket::INET -e '
  my $server = IO::Socket::INET->new(Listen => 20, LocalAddr => "127.0.0.1", LocalPort => 0) or die "no server: $!";
  open(my $out, ">", "$ARGV[0].new") or die; print $out $server->sockport; close $out;
  rename("$ARGV[0].new", $ARGV[0]) or die;
  sleep 120;
' "$work/port" &
server=$!
for _ in 1 2 3 4 5 6 7 8 9 10; do
  [ -s "$work/port" ] && break
  sleep 0.5
done
if [ -s "$work/port" ]; then
  limit_curl "$work/short" "$work/log/curl" 1 2
  LIMITED="$work/short" STUB_HANG=shirabe STUB_HANG_URL="http://127.0.0.1:$(cat "$work/port")/" planted 75 "a route whose shirabe installer never arrives"
  says "failed download: couldn't download $(address shirabe), so none of it was run. (curl: (28) "
  says_not "FAIL"
else
  fail "the server that never answers didn't start"
fi
kill "$server" 2> /dev/null || true
wait "$server" 2> /dev/null || true

echo "== the route's check: faults"
STUB_FAIL=koto planted 1 "a route whose koto installer stops"
says "FAIL: koto isn't reported installed"
says_not "failed download"
STUB_DOWN="koto:404" planted 1 "a route whose koto installer isn't there"
says "FAIL: koto isn't reported installed"
says_not "failed download"
LEFT_BEHIND=koto planted 1 "a route in a home that holds koto already"
says "FAIL: koto isn't reported installed"

echo "== the route's check: a failed download beside a fault"
STUB_DOWN="koto:503" STUB_FAIL=shirabe planted 1 "a route with both"
says "FAIL: shirabe isn't reported installed"
says "failed download: couldn't download $(address koto)"
STUB_DOWN="koto:503" STUB_CLAUDE=fail planted 1 "a route with a failed download and a plugin that fails"
says "FAIL: plugin isn't reported installed"

echo "== which errors count as a failed download"
# counts <yes|no> <curl's line>: whether that line before install.sh's message
# makes it a failed download. An empty line stands for none.
counts() {
  local got=no
  printf '%s\n' "bunki: installing koto with its own installer." ${2:+"$2"} \
    "bunki: couldn't download $(address koto), so none of it was run." > "$work/lines"
  [ -z "$(failed_downloads "$work/lines")" ] || got=yes
  [ "$got" = "$1" ] && pass "$got: ${2:-no error from curl}" || fail "$got, not $1: ${2:-no error from curl}"
}
for code in 408 429 500 502 503 504; do
  counts yes "curl: (22) The requested URL returned error: $code"
done
for code in 400 401 403 404 410 451; do
  counts no "curl: (22) The requested URL returned error: $code"
done
counts yes "curl: (6) Could not resolve host: raw.githubusercontent.com"
counts yes "curl: (7) Failed to connect to raw.githubusercontent.com port 443 after 3 ms: Couldn't connect to server"
counts yes "curl: (18) transfer closed with 100 bytes remaining to read"
counts yes "curl: (28) Operation timed out after 30001 milliseconds with 0 bytes received"
counts yes "curl: (35) Recv failure: Connection reset by peer"
counts yes "curl: (56) Recv failure: Connection reset by peer"
counts no "curl: (1) Protocol \"http\" not supported or disabled in libcurl"
counts no "curl: (23) Failure writing output to destination"
counts no "curl: (60) SSL certificate problem: certificate has expired"
counts no "curl: (22) The requested URL returned error"
counts no "curl: (22) HTTP 503"
counts no "curl error 22: The requested URL returned error: 503"
counts no ""

if [ "$failures" -ne 0 ]; then
  echo "test-install: $failures check(s) failed" >&2
  exit 1
fi
echo "test-install: every check passed for $artifact"
