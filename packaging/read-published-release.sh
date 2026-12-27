#!/usr/bin/env bash
# Reads what test-published-install.sh checks: the latest published release's
# tag and the README at that tag, into <folder>/tag and <folder>/README.md.
#
# It is a script and a workflow step of its own so that a run which couldn't
# read GitHub can be told from one whose install failed: this step fails for
# nothing but that. When GitHub answers that there is no release, or no README
# at its tag, that's a fault in what a person gets, not in the reading. The
# file is then left out, this passes, and test-published-install.sh fails
# naming what's missing.
#
# It installs nothing. It needs gh, and GH_TOKEN, a token that can read the
# repository. packaging/read-github.sh says how often it tries.
#
# Usage: read-published-release.sh <folder>
set -euo pipefail

: "${1:?usage: read-published-release.sh <folder>}" "${GITHUB_REPOSITORY:?}"
folder=$1
here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=packaging/read-github.sh
. "$here/read-github.sh"

mkdir -p "$folder"
rm -f "$folder/tag" "$folder/README.md"
work=$(mktemp -d "${TMPDIR:-/tmp}/published-release.XXXXXX")
trap 'rm -rf "$work"' EXIT

unreadable() {
  echo "::error::GitHub couldn't be read: $1 didn't come back after several tries, so nothing was installed. This says nothing about the install."
  if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
    {
      echo "### GitHub couldn't be read"
      echo
      echo "$1 didn't come back after several tries, so nothing was installed. This says nothing about the install."
    } >> "$GITHUB_STEP_SUMMARY"
  fi
  exit 1
}

code=0
read_github "$work/tag" "repos/$GITHUB_REPOSITORY/releases/latest" --jq .tag_name || code=$?
case $code in
  0) ;;
  3)
    echo "GitHub answers that there is no published release"
    exit 0
    ;;
  *) unreadable "The latest published release" ;;
esac
tag=$(cat "$work/tag")
echo "The latest published release is $tag"

code=0
read_github "$work/README.md" -H "Accept: application/vnd.github.raw+json" "repos/$GITHUB_REPOSITORY/contents/README.md?ref=refs/tags/$tag" || code=$?
case $code in
  0) mv "$work/README.md" "$folder/README.md" ;;
  3) echo "GitHub answers that there is no README at $tag" ;;
  *) unreadable "The README at $tag" ;;
esac
mv "$work/tag" "$folder/tag"
