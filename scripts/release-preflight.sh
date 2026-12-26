#!/usr/bin/env bash
# release-preflight.sh - the release check /shirabe:release runs for bunki
#
# Declared under "## Release checks" in .claude/shirabe-extensions/release.md,
# so it runs before the skill creates the draft or dispatches anything. It
# stops a release that would fail later, after the draft exists:
#
# - The hand part of docs/window-list.md has to be done and recent, which
#   check-window-record.sh says of RELEASE_VERSION; prepare-release.yml asks it
#   again before it tags. It's always asked about a commit, RELEASE_COMMIT or
#   else HEAD, since a record that's only in the work tree isn't in the release.
#   With RELEASE_VERSION unset this prints a note and doesn't fail. Set to
#   nothing, it's a version the check refuses, since a release was meant.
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
# Usage: RELEASE_VERSION=<version> [RELEASE_COMMIT=<commit>]
#   scripts/release-preflight.sh (from the repository root)
#   <version> has no leading v
# Exit: 0 ready; 1 a check failed (each printed). Needs gh, git, awk and date.
set -euo pipefail

fail=0

if [ -z "${RELEASE_VERSION+set}" ]; then
  echo "release-preflight: note: RELEASE_VERSION isn't set, so the hand part of docs/window-list.md wasn't checked; the release workflow refuses before tagging if it's missing or too old"
else
  commit=${RELEASE_COMMIT:-$(git rev-parse --verify HEAD 2>/dev/null || true)}
  # The check says why it refuses; its warnings fail nothing.
  if ! bash "$(dirname "$0")/check-window-record.sh" "$RELEASE_VERSION" "$commit" 2>&1; then
    fail=1
  fi
fi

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
