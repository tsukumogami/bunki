#!/usr/bin/env bash
# Publishes a filled cask to the tap tsukumogami/homebrew-tap as
# Casks/bunki.rb, in one commit whose message names the version.
#
#   publish-cask.sh <filled-cask> <version>
#
# <filled-cask> is update-cask.sh's output for the release <version> (without
# the v). The token comes from HOMEBREW_TAP_TOKEN, a fine-grained token with
# contents read and write on tsukumogami/homebrew-tap alone. It reaches git
# only as an http.extraheader given with -c on the clone and the push, scoped
# to https://github.com/ so no other host is ever sent it, so it
# is never written to the clone's .git/config or put in a URL; the script
# checks both before it pushes. When the tap's Casks/bunki.rb already equals
# the filled cask, it says nothing changed and pushes nothing.
#
# The tap's address is the constant below. The one way around it is
# PUBLISH_CASK_TEST_ROOT, for packaging/homebrew/test-publish-cask.sh: a local
# folder holding tap.git, a bare repository standing in for the tap, where the
# clone is kept for the test to read. It must be an existing local folder,
# never a URL, and it is refused in a tag-triggered run, which is what every
# release run is.
set -euo pipefail

readonly TAP_URL="https://github.com/tsukumogami/homebrew-tap.git"
readonly CASK_PATH="Casks/bunki.rb"

usage() {
  echo "usage: publish-cask.sh <filled-cask> <version>" >&2
  exit 2
}

fail() {
  echo "publish-cask: $*" >&2
  exit 1
}

[ "$#" -eq 2 ] || usage
cask=$1
version=$2

[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]] || fail "'$version' isn't <major>.<minor>.<patch>, with an optional -suffix"
[ -s "$cask" ] || fail "no filled cask at $cask"
grep -q "^  version \"${version//./\\.}\"\$" "$cask" || fail "$cask isn't filled for $version"

token=${HOMEBREW_TAP_TOKEN:-}
[ -n "$token" ] || fail "HOMEBREW_TAP_TOKEN isn't set"

remote=$TAP_URL
test_root=${PUBLISH_CASK_TEST_ROOT:-}
if [ -n "$test_root" ]; then
  if [ "${GITHUB_REF_TYPE:-}" = tag ]; then
    fail "PUBLISH_CASK_TEST_ROOT is for tests and is refused in a tag-triggered run"
  fi
  case $test_root in
    /*) ;;
    *) fail "PUBLISH_CASK_TEST_ROOT must be an absolute local path" ;;
  esac
  [ -d "$test_root/tap.git" ] || fail "PUBLISH_CASK_TEST_ROOT has no tap.git folder"
  remote="$test_root/tap.git"
fi

# The header GitHub reads for a token over HTTPS. The test's local remote
# ignores it.
basic=$(printf 'x-access-token:%s' "$token" | base64 | tr -d '\n')
# Actions masks the raw secret but not this base64 form, which is as good as
# the token. Registering it as a mask before git ever sees it keeps it out of
# the log, git's own trace output included. The runner consumes the
# ::add-mask:: line itself and doesn't print it; nothing here runs under
# set -x.
if [ "${GITHUB_ACTIONS:-}" = true ]; then
  echo "::add-mask::$basic"
fi
header="AUTHORIZATION: basic $basic"

if [ -n "$test_root" ]; then
  # Kept, with no cleanup trap, for the test to read.
  clone="$test_root/clone"
  [ ! -e "$clone" ] || fail "$clone is already there"
else
  work=$(mktemp -d)
  # shellcheck disable=SC2317,SC2329 # the EXIT trap below runs it (older shellcheck says SC2317, newer SC2329)
  cleanup() {
    rm -rf "$work"
  }
  trap 'cleanup' EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
  clone="$work/tap"
fi

git -c "http.https://github.com/.extraheader=$header" clone --quiet "$remote" "$clone"

# An empty tap has no branch yet; its first commit goes to main.
if ! git -C "$clone" rev-parse --verify --quiet HEAD > /dev/null; then
  git -C "$clone" symbolic-ref HEAD refs/heads/main
fi

target="$clone/$CASK_PATH"
if [ -f "$target" ] && cmp -s "$cask" "$target"; then
  echo "publish-cask: $CASK_PATH already holds the cask for $version; nothing changed, nothing pushed"
  exit 0
fi

mkdir -p "$(dirname "$target")"
cp "$cask" "$target"
git -C "$clone" add "$CASK_PATH"
git -C "$clone" \
  -c user.name="github-actions[bot]" \
  -c user.email="41898282+github-actions[bot]@users.noreply.github.com" \
  -c commit.gpgsign=false \
  commit --quiet -m "bunki $version"

# The token must be nowhere in the clone's configuration, and neither URL
# may carry credentials.
# Builtins only: an argument to grep would put the token where any process on
# the runner can read it.
config=$(<"$clone/.git/config")
if [[ $config == *"$token"* || $config == *"$basic"* ]]; then
  fail "the clone's .git/config holds the token"
fi
for url in "$(git -C "$clone" remote get-url origin)" "$(git -C "$clone" remote get-url --push origin)"; do
  case $url in
    *"$token"* | *://*@*) fail "a remote URL of the clone carries credentials" ;;
  esac
done

branch=$(git -C "$clone" symbolic-ref --short HEAD)
git -C "$clone" -c "http.https://github.com/.extraheader=$header" push --quiet origin "HEAD:refs/heads/$branch"
echo "publish-cask: pushed $CASK_PATH for $version to $branch"
