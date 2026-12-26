#!/usr/bin/env bash
# Checks what a person gets today: runs the README's install command, as
# printed, against the latest published release, in a fresh home, and asks the
# installed app whether it accepts the result.
#
# The command comes from the README at that release's tag, not from this
# checkout: main's README names the next release from its version bump until
# that release is out. read-published-release.sh reads both from GitHub first,
# in a step of its own, so this never fails because those reads did. When
# GitHub answered that there's no release, or no README at its tag, the folder
# lacks that file and this fails naming it. The README's command makes downloads
# of its own, and one that fails is a failed install. It runs in an empty
# environment, so none of install.sh's BUNKI_ overrides can be set. The tools
# come through their own real installers.
#
# It passes when the command exits 0, reports the app at that release and
# niwa, koto, shirabe and the plugin as installed, and the installed app opens
# its page rather than its tool-check page (ask-installed-app.mjs).
#
# It starts the app on both systems. test-install.sh runs the app's check from
# source, which opens nothing but says nothing about the app that was
# installed: one that's damaged or won't start would pass. A hosted macOS
# runner has a desktop, so the app opens there as it is; Ubuntu's needs
# xvfb-run.
#
# Claude Code is a stand-in: it answers the version and the sign-in check, and
# writes the plugin's record as `claude plugin install` would. So this shows
# nothing about a real Claude Code.
#
# How long the command took goes to the job summary. It's there to watch, and
# no duration fails the check.
#
# It installs bunki on the machine, so it runs on GitHub Actions only. It
# needs node 22 or later and GH_TOKEN, a read-only token, which the command
# gets as GITHUB_TOKEN: a runner's shared address runs into GitHub's limit for
# release lookups made without one.
#
# Usage: test-published-install.sh <the folder read-published-release.sh filled>
set -euo pipefail

if [ "${GITHUB_ACTIONS:-}" != true ]; then
  echo "test-published-install: this runs on GitHub Actions only" >&2
  exit 2
fi
: "${1:?usage: test-published-install.sh <folder>}" "${GH_TOKEN:?}" "${GITHUB_STEP_SUMMARY:?}" "${RUNNER_TEMP:?}"

published=$1
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d "$RUNNER_TEMP/published.XXXXXX")
system_path=/usr/bin:/bin:/usr/sbin:/sbin

case "$(uname -s)" in
  Linux)
    system="Ubuntu $(awk -F'"' '$1 == "VERSION_ID=" { print $2 }' /etc/os-release)"
    heading="### Ubuntu"
    shell=/bin/bash
    ;;
  Darwin)
    system="macOS $(sw_vers -productVersion)"
    heading="### macOS"
    shell=/bin/zsh
    ;;
  *)
    echo "test-published-install: no install command for $(uname -s)" >&2
    exit 2
    ;;
esac

release="not found"
command="not read"
took="not run"
verdict="not asked"
failures=0
failed=""

pass() { echo "ok: $*"; }
fail() {
  echo "::error::$system: $*"
  failures=$((failures + 1))
  failed+="- $*"$'\n'
}

# Written however the script ends, so a failed run says how far it got.
summary() {
  local code=$? result=passed
  [ "$code" -eq 0 ] || result=failed
  {
    echo "### The README's install command on $system: $result"
    echo
    echo "| | |"
    echo "|---|---|"
    echo "| Release | $release |"
    echo "| Time the command took (to watch, not a limit) | $took |"
    echo "| The installed app's own check | $verdict |"
    echo
    echo "The command, from the README at that tag:"
    echo
    awk '{ print "    " $0 }' <<< "$command"
    echo
    [ -z "$failed" ] || printf 'What failed:\n\n%s\n' "$failed"
    [ "$took" = "not run" ] || echo "Claude Code was a stand-in that answers its version and its sign-in check and records the plugin. The tools' installers were the real ones, and had the workflow's token for their release lookups, which a person's run doesn't."
  } >> "$GITHUB_STEP_SUMMARY"
}
trap summary EXIT

if [ ! -s "$published/tag" ]; then
  fail "GitHub has no published release, so nothing was installed"
  exit 1
fi
release=$(cat "$published/tag")
echo "The latest published release is $release"
if [ ! -e "$published/README.md" ]; then
  fail "there's no README at $release on GitHub, so nothing was installed"
  exit 1
fi
if ! command=$("$here/readme-command.sh" "$published/README.md" "$heading"); then
  command=none
  fail "the README at $release has no install command under \"$heading\""
  exit 1
fi
echo "Its README's command under \"$heading\" is: $command"

# A copy that's already there would be found first, and the check would then
# say nothing about the command.
for name in bunki niwa koto shirabe claude; do
  for dir in /usr/bin /bin /usr/sbin /sbin /usr/local/bin /opt/homebrew/bin /home/linuxbrew/.linuxbrew/bin; do
    [ ! -e "$dir/$name" ] || fail "this machine isn't clean: $dir/$name is there already"
  done
done
[ "$failures" -eq 0 ] || exit 1

h="$work/home"
mkdir -p "$h/.local/bin"
cat > "$h/.local/bin/claude" << 'EOF'
#!/bin/sh
case "$*" in
  --version) echo "99.0.0 (Claude Code)" ;;
  "auth status" | "plugin marketplace add "*) ;;
  "plugin install "*)
    dir="$HOME/.claude/plugins"
    mkdir -p "$dir"
    printf '{"version":2,"plugins":{"%s":[{"scope":"user","installPath":"%s/cache/shirabe"}]}}\n' "$3" "$dir" > "$dir/installed_plugins.json"
    ;;
  *)
    echo "the stand-in claude doesn't answer: $*" >&2
    exit 64
    ;;
esac
EOF
chmod +x "$h/.local/bin/claude"

echo "::group::The command's output"
code=0
start=$(date +%s)
(cd "$h" && env -i HOME="$h" USER="$(id -un)" SHELL="$shell" PATH="$system_path" GITHUB_TOKEN="$GH_TOKEN" "$shell" -c "$command" < /dev/null 2>&1) | tee "$work/output" || code=$?
seconds=$(($(date +%s) - start))
echo "::endgroup::"
took="$((seconds / 60)) min $((seconds % 60)) s"
echo "The command took $took"

if [ "$code" -eq 0 ]; then pass "the command exits 0"; else fail "the command exited $code"; fi
# Looked for whatever the exit status: when curl fails, the bash after it
# reads nothing and exits 0.
if grep -Fxq "bunki: app       installed  ${release#v}" "$work/output"; then
  pass "the app is reported installed at ${release#v}"
else
  fail "the app isn't reported installed at ${release#v}"
fi
for name in niwa koto shirabe plugin; do
  if grep -Eq "^bunki: $name +installed( |\$)" "$work/output"; then
    pass "$name is reported installed"
  else
    fail "$name isn't reported installed"
  fi
done

# The runner's image has xvfb-run, which stands in for the display it lacks.
if [ "$(uname -s)" = Darwin ]; then
  app="$h/Applications/bunki.app/Contents/MacOS/bunki"
  display=()
else
  app=/opt/bunki/bunki
  display=(xvfb-run -a -s "-screen 0 1600x1000x24")
fi
if [ ! -x "$app" ]; then
  verdict="not asked: the app isn't there"
  fail "$app isn't there"
# The environment a launcher gives: the system's folders alone on the PATH.
elif env -i HOME="$h" USER="$(id -un)" PATH=/usr/bin:/bin ${display[@]+"${display[@]}"} "$(command -v node)" "$here/ask-installed-app.mjs" "$app"; then
  verdict="accepted niwa, koto, shirabe and the plugin"
  pass "the installed app accepts every tool and the plugin"
else
  verdict="bunki-core's page didn't open: see the job's log"
  fail "the installed app didn't open bunki-core's page, which it does only when it accepts every tool and the plugin"
fi

if [ "$failures" -ne 0 ]; then
  echo "test-published-install: $failures check(s) failed for $release" >&2
  exit 1
fi
echo "test-published-install: the README's command installs $release on $system"
