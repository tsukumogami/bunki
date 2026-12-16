#!/usr/bin/env bash
# release-preflight.sh - the release check /shirabe:release runs for bunki
#
# Declared under "## Release checks" in .claude/shirabe-extensions/release.md,
# so it runs before the skill creates the draft or dispatches anything. It
# stops a release that would fail later, after the draft exists:
#
# - .release/set-version.sh must not exist. With it, shirabe's release
#   workflow commits a version bump and pushes it to main, and main's branch
#   protection (changes land through a pull request with the PR-body check
#   green, no bypass) refuses that push, so nothing is tagged. bunki's version
#   lives only in the tag; release.yml stamps it into each build.
# - The secret RELEASE_PAT must be set on the repository.
#   prepare-release.yml pushes the tag with it, because a tag pushed with
#   github.token starts no workflow. When the secret list can't be read (the
#   releaser isn't an admin), this prints a note and doesn't fail: the
#   release workflow then refuses before tagging anything if the token is
#   missing.
#
# It writes nothing, so it runs the same under RELEASE_DRY_RUN=1.
#
# Usage: scripts/release-preflight.sh (from the repository root)
# Exit: 0 ready; 1 a check failed (each printed). Needs gh.
set -euo pipefail

fail=0

if [ -e .release/set-version.sh ]; then
  echo "release-preflight: .release/set-version.sh exists, so the release would push a version commit to main, which main's branch protection refuses; bunki's version lives only in the tag"
  fail=1
fi

if secrets=$(gh secret list --json name --jq '.[].name' 2>/dev/null); then
  if ! grep -qx RELEASE_PAT <<<"$secrets"; then
    echo "release-preflight: the repository has no secret RELEASE_PAT, which prepare-release.yml pushes the tag with; add a token that can push to this repository"
    fail=1
  fi
else
  echo "release-preflight: note: can't list the repository's secrets, so RELEASE_PAT wasn't checked; the release workflow refuses before tagging if it's missing"
fi

if [ "$fail" -eq 0 ]; then
  echo "release-preflight: ready"
fi
exit "$fail"
