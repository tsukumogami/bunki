#!/usr/bin/env bash
# Checks packaging/homebrew/publish-cask.sh against a local bare repository
# standing in for the tap, through the script's PUBLISH_CASK_TEST_ROOT seam:
#
# - the first run pushes exactly one commit, naming the version, whose
#   Casks/bunki.rb equals the filled cask;
# - the clone's .git holds no token and its fetch and push URLs no
#   credentials;
# - a second run with the same cask pushes nothing and says so;
# - a new version is one more commit;
# - no token, a bad version, a cask filled for another version and the seam
#   in a tag-triggered run are each refused before anything is pushed.
#
# Needs git and nothing else; the cask is filled with update-cask.sh from a
# made-up checksums.txt.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

fail() {
  echo "test-publish-cask: $*" >&2
  exit 1
}

# Every git call here, the script's included, sees no user or system
# configuration, so nothing on the machine changes what is pushed.
export GIT_CONFIG_NOSYSTEM=1
export GIT_CONFIG_GLOBAL=/dev/null
unset GITHUB_REF_TYPE

token="test-token-$RANDOM$RANDOM-not-real"
export HOMEBREW_TAP_TOKEN=$token

fill() {
  local version=$1 out=$2
  {
    printf '%s  %s\n' 1111111111111111111111111111111111111111111111111111111111111111 "bunki-$version-macos-arm64.zip"
    printf '%s  %s\n' 2222222222222222222222222222222222222222222222222222222222222222 "bunki-$version-macos-x64.zip"
  } > "$work/checksums-$version.txt"
  "$here/update-cask.sh" "$version" "$work/checksums-$version.txt" "$out" 2> /dev/null
}
fill 1.2.3 "$work/bunki-1.2.3.rb"
fill 1.2.4 "$work/bunki-1.2.4.rb"

# The stand-in tap, with one commit as a tap made on GitHub with a README has.
root="$work/root"
mkdir "$root"
git init --quiet --bare --initial-branch=main "$root/tap.git"
git init --quiet --initial-branch=main "$work/seed"
echo "# homebrew-tap" > "$work/seed/README.md"
git -C "$work/seed" add README.md
git -C "$work/seed" -c user.name=seed -c user.email=seed@example.invalid commit --quiet -m seed
git -C "$work/seed" push --quiet "$root/tap.git" main

tap_commits() {
  git -C "$root/tap.git" rev-list --count main
}

publish() {
  PUBLISH_CASK_TEST_ROOT=$root "$here/publish-cask.sh" "$@"
}

# The first run.
publish "$work/bunki-1.2.3.rb" 1.2.3 > "$work/out"
cat "$work/out"
[ "$(tap_commits)" -eq 2 ] || fail "the first run didn't push exactly one commit"
[ "$(git -C "$root/tap.git" log -1 --format=%s main)" = "bunki 1.2.3" ] || fail "the commit's message doesn't name the version"
[ "$(git -C "$root/tap.git" diff-tree --no-commit-id --name-only -r main)" = "Casks/bunki.rb" ] || fail "the commit changes more than Casks/bunki.rb"
git -C "$root/tap.git" show main:Casks/bunki.rb > "$work/pushed.rb"
cmp -s "$work/pushed.rb" "$work/bunki-1.2.3.rb" || fail "the pushed Casks/bunki.rb differs from the filled cask"

# The token appears nowhere in the clone's .git, its configuration
# included, and neither URL carries credentials.
[ -f "$root/clone/.git/config" ] || fail "the clone wasn't kept at $root/clone"
basic=$(printf 'x-access-token:%s' "$token" | base64 | tr -d '\n')
if grep -rqF -e "$token" -e "$basic" "$root/clone/.git"; then
  fail "the clone's .git holds the token"
fi
for url in "$(git -C "$root/clone" remote get-url origin)" "$(git -C "$root/clone" remote get-url --push origin)"; do
  case $url in
    *"$token"* | *@*) fail "the clone's remote URL '$url' carries credentials" ;;
  esac
done
if grep -q 'extraheader' "$root/clone/.git/config"; then
  fail "the clone's .git/config keeps an http.extraheader"
fi
rm -rf "$root/clone"

# The same cask again: nothing pushed.
publish "$work/bunki-1.2.3.rb" 1.2.3 > "$work/out"
cat "$work/out"
grep -q 'nothing changed' "$work/out" || fail "a second identical run didn't say nothing changed"
[ "$(tap_commits)" -eq 2 ] || fail "a second identical run pushed a commit"
rm -rf "$root/clone"

# A new release: one more commit.
publish "$work/bunki-1.2.4.rb" 1.2.4 > /dev/null
[ "$(tap_commits)" -eq 3 ] || fail "a new version didn't push exactly one commit"
[ "$(git -C "$root/tap.git" log -1 --format=%s main)" = "bunki 1.2.4" ] || fail "the second commit's message doesn't name 1.2.4"
rm -rf "$root/clone"

# Refusals, none of which may push.
refused() {
  local why=$1 expect=$2
  shift 2
  if "$@" > /dev/null 2> "$work/err"; then
    fail "$why was accepted"
  fi
  grep -q -- "$expect" "$work/err" || fail "$why: unexpected error: $(cat "$work/err")"
  [ "$(tap_commits)" -eq 3 ] || fail "$why pushed a commit"
  rm -rf "$root/clone"
}
refused "a run with no token" "HOMEBREW_TAP_TOKEN isn't set" \
  env HOMEBREW_TAP_TOKEN= PUBLISH_CASK_TEST_ROOT="$root" "$here/publish-cask.sh" "$work/bunki-1.2.4.rb" 1.2.4
refused "a version with a v" "isn't <major>.<minor>.<patch>" \
  publish "$work/bunki-1.2.4.rb" v1.2.4
refused "a cask filled for another version" "isn't filled for 1.2.5" \
  publish "$work/bunki-1.2.4.rb" 1.2.5
refused "the test seam in a tag-triggered run" "refused in a tag-triggered run" \
  env GITHUB_REF_TYPE=tag PUBLISH_CASK_TEST_ROOT="$root" "$here/publish-cask.sh" "$work/bunki-1.2.4.rb" 1.2.4
refused "a relative test root" "absolute local path" \
  env PUBLISH_CASK_TEST_ROOT=root "$here/publish-cask.sh" "$work/bunki-1.2.4.rb" 1.2.4

echo "test-publish-cask: every check passed"
