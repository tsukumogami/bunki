#!/usr/bin/env bash
# pass and fail below always return 0, so `test && pass || fail` is safe.
# shellcheck disable=SC2015
#
# Installs bunki's tsuku recipe, .tsuku-recipes/bunki.toml, with tsuku
# v0.16.0 against a package built on this machine, as
# `tsuku install tsukumogami/bunki` would once a release carries it, in a
# scratch HOME and TSUKU_HOME. It never launches the app.
#
# tsuku v0.16.0 can't be pointed at local files: github_archive and
# app_bundle download from https://github.com/<repo>/releases/download/...,
# and the version comes from api.github.com. It does honour HTTPS_PROXY, so
# the test runs core/tools/fakegithub, a proxy that answers for github.com,
# api.github.com and raw.githubusercontent.com with this repository's recipe
# and a release v<version> holding the package and a checksums.txt written
# by packaging/checksums.sh, and refuses every other host. tsuku trusts the
# proxy's certificate authority, made for the run, through SSL_CERT_FILE on
# Linux. On macOS Go reads only the system's trust settings, so the test adds
# it to the System keychain with sudo, and allows changing admin trust
# settings for the run, putting both back on exit. A run killed before its
# exit trap leaves them, so it does this only on a CI runner, which is thrown
# away after the job: it needs BUNKI_TEST_TRUST_CA=1 and CI=true, as GitHub
# Actions sets them. The authority is good for a day.
#
# Requests the proxy refuses are printed, not failed: tsuku may reach for
# other hosts (telemetry is off, but its registry isn't GitHub), and the
# checks below already say whether the install worked without them.
#
# The strace system call list is x86-64's; the Linux package is x86-64 only.
#
# tsuku is built from its source at the commit v0.16.0 tags, fetched by that
# commit, unless TSUKU_BIN names a tsuku v0.16.0 already built.
#
# It checks, on Linux (the package is bunki-<version>-linux-x64.tar.gz):
#
# - an install without -y and one with -y both work, and both end their
#   output with the notice block the recipe holds;
# - bunki-launcher is executable beside bunki, with chrome-sandbox and
#   resources/app.asar, in $TSUKU_HOME/tools/bunki-<version>, and
#   $TSUKU_HOME/tools/current/bunki-launcher leads to it;
# - the launcher entry runs that bunki-launcher, with no --no-sandbox, and
#   its icon is the package's bunki.png;
# - the files came from releases/download/v<version>/ on github.com;
# - with a stand-in bunki, the installed bunki-launcher, run through
#   tools/current, passes --no-sandbox exactly when this machine's
#   /proc/sys/kernel/apparmor_restrict_unprivileged_userns reads 1, and a
#   copy reading a test file instead passes it for 1 only, not for 0, 2, an
#   empty or a missing file;
# - a tampered checksums.txt fails the install with no tool folder and no
#   launcher entry left;
# - tsuku remove takes away the tool folder, the launcher entry and the
#   icon;
# - under strace, no tsuku run writes, creates, renames or removes anything
#   outside the scratch folder, and none runs sudo (or su, doas, pkexec).
#   Relative paths are taken as inside it: tsuku runs from there.
#
# and on macOS (the package is bunki-<version>-macos-<arm64|x64>.zip, for
# this Mac):
#
# - installs without -y and with -y work and print no notice;
# - ~/Applications/bunki.app leads to $TSUKU_HOME/apps/bunki-<version>.app,
#   whose signature verifies and which carries no quarantine attribute;
# - a tampered checksums.txt fails with nothing under $TSUKU_HOME/apps or
#   ~/Applications;
# - tsuku remove takes the app away from both.
#
# Usage: test-recipe.sh <folder holding the package for this system> <version>
set -Eeuo pipefail
# Any command that stops the script names itself, so a failure never ends
# the run silently, as it once did on a macOS runner. -E carries the trap
# into functions and subshells, so a failure inside one is named there and
# again where the call stopped the script.
trap 'echo "test-recipe: line $LINENO: \"$BASH_COMMAND\" failed with exit status $?" >&2' ERR

# tsuku v0.16.0, the first release whose recipes can carry a notice, a
# launcher entry, an app bundle and a checksum from a release asset.
TSUKU_COMMIT=bcbdc4ac8ac5f993144878700b69c1e7784f4868
TSUKU_VERSION=v0.16.0

if [ "$#" -ne 2 ]; then
  echo "usage: test-recipe.sh <package folder> <version>" >&2
  exit 2
fi
packages=$(cd "$1" && pwd)
version=$2
case "$version" in
  *[!A-Za-z0-9._+-]* | "" | [!A-Za-z0-9]*)
    echo "test-recipe: $version isn't a version" >&2
    exit 2
    ;;
esac
repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)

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
    if [ "${BUNKI_TEST_TRUST_CA:-}" != 1 ] || [ "${CI:-}" != true ]; then
      echo "test-recipe: on macOS this test adds a certificate authority to the System keychain for its run, so it runs only on a CI runner, with BUNKI_TEST_TRUST_CA=1 and CI=true" >&2
      exit 2
    fi
    ;;
  Linux)
    platform=linux
    artifact="bunki-$version-linux-x64.tar.gz"
    command -v strace > /dev/null 2>&1 || { echo "test-recipe: strace isn't installed" >&2; exit 2; }
    ;;
  *)
    echo "test-recipe: runs on Linux and macOS only" >&2
    exit 2
    ;;
esac
[ -f "$packages/$artifact" ] || { echo "test-recipe: $packages/$artifact isn't there" >&2; exit 2; }

failures=0
pass() { echo "ok: $*"; }
fail() { echo "FAIL: $*"; failures=$((failures + 1)); }

# One scratch folder holds everything a tsuku run may write. Its physical
# path, since macOS's temporary folder is reached through a link.
work=$(mktemp -d)
work=$(cd "$work" && pwd -P)
fakepid=
ca_trusted=
authdb_saved=

# keychain_step_failed <what> <exit status>: says which macOS keychain step
# failed and prints what the command said, which it wrote to $work/step.err.
keychain_step_failed() {
  echo "test-recipe: $1 failed with exit status $2" >&2
  if [ -s "$work/step.err" ]; then
    sed 's/^/test-recipe:   /' "$work/step.err" >&2
  fi
}

# as_root <command>: runs <command> with sudo, never waiting for a password.
# Redirects around a call stay this user's, so the files they read and write
# are this user's files under $work.
as_root() {
  sudo -n "$@"
}

# shellcheck disable=SC2317,SC2329 # called only by the trap
cleanup() {
  if [ -n "$fakepid" ]; then
    kill "$fakepid" 2>/dev/null || true
    wait "$fakepid" 2>/dev/null || true
  fi
  # Each undo is tried even when one before it fails, and each failure is
  # printed, since a runner left trusting the test authority or allowing
  # admin trust changes should show in the log.
  if [ -n "$ca_trusted" ]; then
    as_root security remove-trusted-cert -d "$work/ca.pem" > "$work/step.err" 2>&1 ||
      keychain_step_failed "removing the test authority's trust settings (sudo security remove-trusted-cert)" "$?"
    as_root security delete-certificate -Z "$ca_trusted" /Library/Keychains/System.keychain > "$work/step.err" 2>&1 ||
      keychain_step_failed "deleting the test authority from the System keychain (sudo security delete-certificate)" "$?"
  fi
  if [ -n "$authdb_saved" ]; then
    as_root security authorizationdb write com.apple.trust-settings.admin < "$work/authdb.plist" > "$work/step.err" 2>&1 ||
      keychain_step_failed "putting back the com.apple.trust-settings.admin rule (sudo security authorizationdb write)" "$?"
  fi
  rm -rf "$work"
}
trap cleanup EXIT

mkdir -p "$work/bin" "$work/release" "$work/recipes"

# tsuku v0.16.0.
if [ -n "${TSUKU_BIN:-}" ]; then
  cp "$TSUKU_BIN" "$work/bin/tsuku"
else
  git init -q "$work/tsuku-src"
  git -C "$work/tsuku-src" fetch -q --depth 1 https://github.com/tsukumogami/tsuku.git "$TSUKU_COMMIT"
  git -C "$work/tsuku-src" checkout -q FETCH_HEAD
  head=$(git -C "$work/tsuku-src" rev-parse HEAD)
  [ "$head" = "$TSUKU_COMMIT" ] || { echo "test-recipe: fetched $head, not $TSUKU_COMMIT" >&2; exit 1; }
  (cd "$work/tsuku-src" && CGO_ENABLED=0 go build -trimpath \
    -ldflags "-X github.com/tsukumogami/tsuku/internal/buildinfo.version=$TSUKU_VERSION" \
    -o "$work/bin/tsuku" ./cmd/tsuku)
  rm -rf "$work/tsuku-src"
fi
tsuku_says=$("$work/bin/tsuku" --version)
echo "test-recipe: $tsuku_says"
case "$tsuku_says" in
  *" $TSUKU_VERSION") ;;
  *) echo "test-recipe: this isn't tsuku $TSUKU_VERSION" >&2; exit 2 ;;
esac

(cd "$repo" && go build -o "$work/bin/fakegithub" ./core/tools/fakegithub)

# The release: the package and its checksums.txt. The recipe is served from
# a copy, so the test reads the one it started with.
cp "$packages/$artifact" "$work/release/"
"$repo/packaging/checksums.sh" "$work/release" > /dev/null
cp "$work/release/checksums.txt" "$work/checksums.good"
cp "$repo/.tsuku-recipes/bunki.toml" "$work/recipes/"

"$work/bin/fakegithub" -repo tsukumogami/bunki -tag "v$version" \
  -release "$work/release" -recipes "$work/recipes" \
  -ca "$work/ca.pem" -log "$work/requests.log" > "$work/proxy" 2> "$work/fakegithub.err" &
fakepid=$!
for _ in $(seq 1 100); do
  [ -s "$work/proxy" ] && break
  sleep 0.1
done
proxy=$(head -n 1 "$work/proxy" 2>/dev/null || true)
if [ -z "$proxy" ]; then
  cat "$work/fakegithub.err" >&2
  echo "test-recipe: fakegithub didn't start" >&2
  exit 1
fi

if [ "$platform" = macos ]; then
  # The fingerprint the certificate is deleted by on exit; without one the
  # exit trap couldn't delete it, so the run stops before adding it.
  fingerprint=$(openssl x509 -noout -fingerprint -sha1 -in "$work/ca.pem")
  fingerprint=${fingerprint#*=}
  fingerprint=${fingerprint//:/}
  case "$fingerprint" in
    *[!0-9A-Fa-f]* | "")
      echo "test-recipe: openssl gave no SHA-1 fingerprint for the test certificate authority" >&2
      exit 1
      ;;
  esac
  # Changing admin trust settings asks for a password in a dialog even under
  # sudo unless this rule allows it; the rule is saved first and put back on
  # exit. The read is tried again with sudo if it's refused; without a saved
  # copy the rule couldn't be put back, so the run stops before changing it.
  if ! security authorizationdb read com.apple.trust-settings.admin > "$work/authdb.plist" 2> "$work/step.err"; then
    as_root security authorizationdb read com.apple.trust-settings.admin > "$work/authdb.plist" 2> "$work/step.err" || {
      keychain_step_failed "reading the com.apple.trust-settings.admin rule (security authorizationdb read, also with sudo)" "$?"
      exit 1
    }
  fi
  authdb_saved=1
  as_root security authorizationdb write com.apple.trust-settings.admin allow > "$work/step.err" 2>&1 || {
    keychain_step_failed "allowing admin trust changes (sudo security authorizationdb write)" "$?"
    exit 1
  }
  # Set before the trust step, since a refused add-trusted-cert may still
  # have added the certificate; the undos for one never added fail and say so.
  ca_trusted=$fingerprint
  as_root security add-trusted-cert -d -r trustRoot -k /Library/Keychains/System.keychain "$work/ca.pem" > "$work/step.err" 2>&1 || {
    keychain_step_failed "trusting the test certificate authority in the System keychain (sudo security add-trusted-cert)" "$?"
    exit 1
  }
  echo "test-recipe: the test certificate authority is trusted in the System keychain until the test ends"
fi

# The system calls strace records: every one that writes, creates, renames
# or removes a path, and every program start.
traced=open,openat,openat2,creat,mkdir,mkdirat,rename,renameat,renameat2,unlink,unlinkat,rmdir,symlink,symlinkat,link,linkat,chmod,fchmodat,chown,fchownat,lchown,truncate,mknod,mknodat,execve,execveat

# tsk <home> <label> <tsuku arguments>: runs tsuku as a person would, in the
# scratch home <home>, from the scratch folder, with no terminal; its output
# goes to $work/<home>/<label>.out and its exit status to $status. On Linux
# it runs under strace, whose record goes to $work/<home>/<label>.strace.
tsk() {
  local home=$1 label=$2
  shift 2
  mkdir -p "$work/$home/home" "$work/$home/tmp"
  local run=(env -i
    HOME="$work/$home/home"
    TSUKU_HOME="$work/$home/tsuku"
    TMPDIR="$work/$home/tmp"
    PATH=/usr/bin:/bin:/usr/sbin:/sbin
    LANG=C
    HTTPS_PROXY="http://$proxy"
    TSUKU_NO_TELEMETRY=1
    TSUKU_NO_UPDATE_CHECK=1
    TSUKU_NO_SELF_UPDATE=1)
  if [ "$platform" = linux ]; then
    run+=(SSL_CERT_FILE="$work/ca.pem")
    run=(strace -f -qq -s 4096 -o "$work/$home/$label.strace"
      -e "trace=$traced" "${run[@]}")
  fi
  status=0
  (cd "$work" && "${run[@]}" "$work/bin/tsuku" "$@" < /dev/null > "$work/$home/$label.out" 2>&1) || status=$?
}

# show <home> <label>: prints a run's output, for a failure.
show() {
  sed 's/^/    | /' "$work/$1/$2.out"
}

# The notice the recipe holds, as tsuku prints it.
expected_notice=$(
  echo "Notice from bunki:"
  awk '
    /^\[/ { section = $0 }
    section == "[metadata.notice]" && /^text = """$/ { inside = 1; next }
    inside && /^"""$/ { exit }
    inside { print }
  ' "$work/recipes/bunki.toml"
)
notice_lines=$(printf '%s\n' "$expected_notice" | wc -l | tr -d ' ')

# notice_is_last <home> <label>: the run's output ends with a blank line and
# the notice block, and holds it once.
notice_is_last() {
  local out="$work/$1/$2.out" trimmed tail_block before count
  trimmed=$(awk '{ l[NR] = $0 } END { n = NR; while (n > 0 && l[n] == "") n--; for (i = 1; i <= n; i++) print l[i] }' "$out")
  tail_block=$(printf '%s\n' "$trimmed" | tail -n "$notice_lines")
  before=$(printf '%s\n' "$trimmed" | tail -n "$((notice_lines + 1))" | head -n 1)
  count=$(grep -c '^Notice from bunki:$' "$out" || true)
  if [ "$tail_block" = "$expected_notice" ] && [ -z "$before" ] && [ "$count" = 1 ]; then
    pass "$2: the notice is the last block of the output, once"
  else
    fail "$2: the notice isn't the last block of the output, once"
    show "$1" "$2"
  fi
}

# downloaded <file>: the proxy served <file> from the release's folder.
downloaded() {
  local log
  log=$(cat "$work/requests.log")
  if grep -Fxq "github.com GET /tsukumogami/bunki/releases/download/v$version/$1 200" <<< "$log"; then
    pass "$1 was downloaded from releases/download/v$version/"
  else
    fail "$1 wasn't downloaded from releases/download/v$version/"
  fi
}

# tamper_failed: the tampered run in home c failed, and for a checksum
# mismatch, not some other error.
tamper_failed() {
  if [ "$status" = 0 ]; then
    fail "a tampered checksums.txt didn't fail the install"
    show c tampered
  elif grep -iq 'checksum mismatch' "$work/c/tampered.out"; then
    pass "a tampered checksums.txt fails the install on a checksum mismatch"
  else
    fail "the tampered install failed, but not on a checksum mismatch"
    show c tampered
  fi
}

# tamper: the release's checksums.txt with the first digit of every
# checksum changed, so no download matches.
tamper() {
  awk '{ c = substr($0, 1, 1); print (c == "0" ? "1" : "0") substr($0, 2) }' "$work/checksums.good" > "$work/release/checksums.txt"
  if cmp -s "$work/checksums.good" "$work/release/checksums.txt"; then
    fail "the tampered checksums.txt is the same"
  fi
}

# writes_outside <strace record>: prints each recorded call that writes a
# path outside $work, then "inside <n>", the number of paths written inside
# it.
writes_outside() {
  local line path paths inside=0
  while IFS= read -r line; do
    case "$line" in
      *execve\(* | *execveat\(*) continue ;;
      *'open('* | *'openat('* | *'openat2('*)
        case "$line" in
          *O_WRONLY* | *O_RDWR* | *O_CREAT* | *O_TRUNC*) ;;
          *) continue ;;
        esac
        ;;
      *'resumed>'*) continue ;;
    esac
    case "$line" in
      *'symlink('* | *'symlinkat('*)
        # The first string is the link's target, not a place written to.
        paths=$(grep -Eo '"[^"]*"' <<< "$line" | tail -n 1 || true)
        ;;
      *) paths=$(grep -Eo '"[^"]*"' <<< "$line" || true) ;;
    esac
    while IFS= read -r path; do
      path=${path#\"}
      path=${path%\"}
      case "$path" in
        "" | /dev/null) ;;
        "$work" | "$work"/*) inside=$((inside + 1)) ;;
        /* | ../* | */../* | ..) echo "$line" ;;
        *) inside=$((inside + 1)) ;;
      esac
    done <<< "$paths"
  done < "$1"
  echo "inside $inside"
}

# privileged <strace record>: prints each program started, or tried, that
# raises privileges.
privileged() {
  grep -Eo 'execve(at)?\([^"]*"[^"]*"' "$1" | sed -E 's/.*"([^"]*)"$/\1/' | grep -E '(^|/)(sudo|su|doas|pkexec)$' || true
}

# check_strace <home> <label>: the run wrote inside $work, nothing outside
# it, and started no program that raises privileges.
check_strace() {
  local trace="$work/$1/$2.strace" report outside inside raised
  report=$(writes_outside "$trace")
  inside=$(sed -n 's/^inside //p' <<< "$report")
  outside=$(grep -v '^inside ' <<< "$report" || true)
  if [ -n "$outside" ]; then
    fail "$2: tsuku wrote outside the scratch folder"
    printf '    %s\n' "$outside"
  elif [ "$inside" -eq 0 ]; then
    fail "$2: strace recorded no writes at all, so it watched nothing"
  else
    pass "$2: tsuku wrote nothing outside the scratch folder ($inside paths inside it)"
  fi
  raised=$(privileged "$trace")
  if [ -n "$raised" ]; then
    fail "$2: tsuku ran a program that raises privileges"
    printf '    %s\n' "$raised"
  else
    pass "$2: tsuku ran no sudo, su, doas or pkexec"
  fi
}

# The two strace checks, on a record with planted calls, so a check that
# stops catching things fails the test.
if [ "$platform" = linux ]; then
  {
    echo "101 openat(AT_FDCWD, \"$work/kept\", O_WRONLY|O_CREAT|O_CLOEXEC, 0644) = 3"
    echo '101 openat(AT_FDCWD, "/etc/passwd", O_RDONLY|O_CLOEXEC) = 4'
    echo '102 mkdirat(AT_FDCWD, "/home/planted", 0755 <unfinished ...>'
    echo '101 renameat2(AT_FDCWD, "relative/../../planted", AT_FDCWD, "kept", 0) = 0'
    echo "103 symlinkat(\"/opt/target\", AT_FDCWD, \"$work/link\") = 0"
    echo '104 execve("/usr/bin/sudo", ["sudo", "true"], 0x7ffd /* 3 vars */) = -1 ENOENT (No such file or directory)'
  } > "$work/planted.strace"
  planted=$(writes_outside "$work/planted.strace")
  want=$(printf '%s\n' \
    '102 mkdirat(AT_FDCWD, "/home/planted", 0755 <unfinished ...>' \
    '101 renameat2(AT_FDCWD, "relative/../../planted", AT_FDCWD, "kept", 0) = 0' \
    'inside 3')
  [ "$planted" = "$want" ] && pass "the write check catches planted writes outside the folder" || { fail "the write check misses planted writes"; printf '    %s\n' "$planted"; }
  [ "$(privileged "$work/planted.strace")" = /usr/bin/sudo ] && pass "the privilege check catches a planted sudo" || fail "the privilege check misses a planted sudo"
fi

if [ "$platform" = linux ]; then
  home="$work/a/home"
  th="$work/a/tsuku"
  dir="$th/tools/bunki-$version"
  current="$th/tools/current/bunki-launcher"
  entry="$home/.local/share/applications/tsuku-bunki.desktop"
  icon="$home/.local/share/icons/hicolor/512x512/apps/tsuku-bunki.png"

  tsk a install install tsukumogami/bunki
  if [ "$status" = 0 ]; then pass "install without -y"; else fail "install without -y exited $status"; show a install; fi
  notice_is_last a install
  check_strace a install
  downloaded "$artifact"
  downloaded checksums.txt

  [ -x "$dir/bunki-launcher" ] && pass "bunki-launcher is executable" || fail "$dir/bunki-launcher isn't executable"
  [ -f "$dir/bunki" ] && [ -x "$dir/bunki" ] && pass "bunki is beside it" || fail "$dir/bunki isn't there"
  [ -f "$dir/chrome-sandbox" ] && pass "chrome-sandbox is there" || fail "$dir/chrome-sandbox isn't there"
  [ -f "$dir/resources/app.asar" ] && pass "resources/app.asar is there" || fail "$dir/resources/app.asar isn't there"
  [ "$(readlink -f "$current")" = "$dir/bunki-launcher" ] && pass "tools/current/bunki-launcher leads to it" || fail "$current doesn't lead to $dir/bunki-launcher"

  if [ -f "$entry" ]; then
    exec_lines=$(grep '^Exec=' "$entry" || true)
    [ "$exec_lines" = "Exec=\"$current\"" ] && pass "the launcher entry runs tools/current/bunki-launcher" || fail "the launcher entry's Exec is $exec_lines"
    grep -Eiq 'no-sandbox|ELECTRON_DISABLE_SANDBOX' "$entry" && fail "the launcher entry turns the sandbox off" || pass "the launcher entry doesn't turn the sandbox off"
    # tsuku writes the icon as a theme name and copies the file into the
    # hicolor theme, so "points at bunki.png" means that copy is the
    # package's bunki.png, byte for byte.
    icon_lines=$(grep '^Icon=' "$entry" || true)
    [ "$icon_lines" = "Icon=tsuku-bunki" ] && cmp -s "$icon" "$dir/bunki.png" && pass "the launcher entry's icon is the package's bunki.png" || fail "the launcher entry's icon ($icon_lines) isn't the package's bunki.png"
    grep -Fxq 'StartupWMClass=bunki' "$entry" && pass "the launcher entry matches bunki's windows" || fail "the launcher entry has no StartupWMClass=bunki"
  else
    fail "no launcher entry at $entry"
  fi

  tsk b install-y install -y tsukumogami/bunki
  if [ "$status" = 0 ]; then pass "install with -y"; else fail "install with -y exited $status"; show b install-y; fi
  notice_is_last b install-y
  check_strace b install-y

  # The launcher, through tools/current, with a stand-in bunki that records
  # its arguments. The installed bunki is a scratch copy, so it's replaced.
  # shellcheck disable=SC2016 # the stand-in expands these, not this script
  printf '#!/bin/sh\nprintf "%%s\\n" "$@" > "$BUNKI_ARGS"\n' > "$dir/bunki"
  chmod 755 "$dir/bunki"
  # launch <launcher>: runs it with two arguments; prints what bunki got.
  launch() {
    rm -f "$work/args"
    env -i PATH=/usr/bin:/bin BUNKI_ARGS="$work/args" "$1" --flag "a b"
    cat "$work/args"
  }
  plain=$(printf '%s\n' --flag "a b")
  unsandboxed=$(printf '%s\n' --no-sandbox --flag "a b")
  restrict=
  { IFS= read -r restrict < /proc/sys/kernel/apparmor_restrict_unprivileged_userns; } 2>/dev/null || :
  if [ "$restrict" = 1 ]; then want=$unsandboxed; else want=$plain; fi
  [ "$(launch "$current")" = "$want" ] && pass "the installed launcher follows this machine's setting (${restrict:-none})" || fail "the installed launcher didn't follow this machine's setting (${restrict:-none})"
  sed "s|/proc/sys/kernel/apparmor_restrict_unprivileged_userns|$work/restrict|" "$dir/bunki-launcher" > "$dir/bunki-launcher-test"
  chmod 755 "$dir/bunki-launcher-test"
  ln -s "$dir/bunki-launcher-test" "$th/tools/current/bunki-launcher-test"
  if grep -Fq "$work/restrict" "$dir/bunki-launcher-test"; then
    for value in 1 0 2 "" missing; do
      rm -f "$work/restrict"
      [ "$value" = missing ] || printf '%s\n' "$value" > "$work/restrict"
      if [ "$value" = 1 ]; then want=$unsandboxed; else want=$plain; fi
      [ "$(launch "$th/tools/current/bunki-launcher-test")" = "$want" ] && pass "the launcher copy reading '${value}' starts bunki as it should" || fail "the launcher copy reading '${value}' doesn't"
    done
  else
    fail "the installed launcher doesn't read /proc/sys/kernel/apparmor_restrict_unprivileged_userns"
  fi
  rm -f "$th/tools/current/bunki-launcher-test" "$dir/bunki-launcher-test" "$work/restrict"

  # A tampered checksums.txt.
  tamper
  tsk c tampered install tsukumogami/bunki
  tamper_failed
  left=$(find "$work/c/tsuku/tools" -mindepth 1 -maxdepth 1 -name 'bunki*' 2>/dev/null || true)
  [ -z "$left" ] && pass "no tool folder is left" || fail "left behind: $left"
  [ ! -e "$work/c/home/.local/share/applications/tsuku-bunki.desktop" ] && pass "no launcher entry is left" || fail "a launcher entry is left"
  check_strace c tampered
  cp "$work/checksums.good" "$work/release/checksums.txt"

  tsk a remove remove bunki
  if [ "$status" = 0 ]; then pass "tsuku remove"; else fail "tsuku remove exited $status"; show a remove; fi
  [ ! -e "$dir" ] && pass "the tool folder is gone" || fail "$dir is still there"
  [ ! -e "$current" ] && [ ! -L "$current" ] && pass "tools/current/bunki-launcher is gone" || fail "$current is still there"
  [ ! -e "$entry" ] && pass "the launcher entry is gone" || fail "$entry is still there"
  [ ! -e "$icon" ] && pass "the icon is gone" || fail "$icon is still there"
  check_strace a remove
else
  home="$work/a/home"
  th="$work/a/tsuku"
  app="$th/apps/bunki-$version.app"
  linked="$home/Applications/bunki.app"

  tsk a install install tsukumogami/bunki
  if [ "$status" = 0 ]; then pass "install without -y"; else fail "install without -y exited $status"; show a install; fi
  grep -q 'Notice from' "$work/a/install.out" && fail "a notice was printed on macOS" || pass "no notice on macOS"
  downloaded "$artifact"
  downloaded checksums.txt

  [ -d "$app" ] && pass "$app is there" || fail "$app isn't there"
  if [ -d "$linked" ] && [ "$(cd "$linked" && pwd -P)" = "$app" ]; then
    pass "\$HOME/Applications/bunki.app leads to it"
  else
    fail "\$HOME/Applications/bunki.app doesn't lead to $app"
  fi
  codesign --verify --deep --strict "$app" && pass "its signature verifies" || fail "its signature doesn't verify"
  quarantined=$(xattr -r -l "$app" 2>/dev/null || true)
  grep -q 'com.apple.quarantine' <<< "$quarantined" && fail "it carries a quarantine attribute" || pass "it carries no quarantine attribute"

  tsk b install-y install -y tsukumogami/bunki
  if [ "$status" = 0 ]; then pass "install with -y"; else fail "install with -y exited $status"; show b install-y; fi
  grep -q 'Notice from' "$work/b/install-y.out" && fail "a notice was printed on macOS with -y" || pass "no notice on macOS with -y"

  tamper
  tsk c tampered install tsukumogami/bunki
  tamper_failed
  left=$(find "$work/c/tsuku/apps" "$work/c/home/Applications" -mindepth 1 2>/dev/null || true)
  [ -z "$left" ] && pass "nothing is left under \$TSUKU_HOME/apps or ~/Applications" || fail "left behind: $left"
  cp "$work/checksums.good" "$work/release/checksums.txt"

  tsk a remove remove bunki
  if [ "$status" = 0 ]; then pass "tsuku remove"; else fail "tsuku remove exited $status"; show a remove; fi
  [ ! -e "$app" ] && pass "the app is gone from \$TSUKU_HOME/apps" || fail "$app is still there"
  [ ! -e "$linked" ] && [ ! -L "$linked" ] && pass "the app is gone from ~/Applications" || fail "$linked is still there"
fi

blocked=$(grep ' 403$' "$work/requests.log" || true)
if [ -n "$blocked" ]; then
  echo "test-recipe: requests the proxy refused (tsuku went on without them):"
  printf '    %s\n' "$blocked"
fi

if [ "$failures" -ne 0 ]; then
  echo "test-recipe: $failures check(s) failed"
  exit 1
fi
echo "test-recipe: every check passed"
