#!/usr/bin/env bash
# check-ci-green.sh - refuse a release of a commit CI hasn't passed
#
# release.yml runs this on the tagged commit before it builds anything.
# prepare-release.yml asks the same before it pushes a tag, but a tag pushed by
# hand never went through it.
#
# The jobs asked for are the required-checks prepare-release.yml names, read
# from that file, so there's one list. Each has to have succeeded in ci.yml's
# newest run for a push of the commit to main or to a maintenance branch, named
# release/<major>.<minor>. A run for any other branch doesn't count: the name is
# checked here, whatever ci.yml's trigger lets by. Nor does a pull request's run,
# which tests a merge with its base, not the commit. A job that failed, was cancelled or skipped, or hasn't finished refuses the release, and
# so does a commit with no such run.
#
# The jobs are read from ci.yml's own run and never looked up by name among all
# of the commit's checks, where the newest of a name counts whichever workflow
# made it. release.yml had a job named ui too until after v0.14.0;
# check-release-required-checks.sh now refuses such a name in a pull request, and
# this doesn't depend on it.
#
# It only reads. It doesn't wait for a job, and it starts none again.
#
# Usage: scripts/check-ci-green.sh (from the repository root)
#   GITHUB_REPOSITORY is <owner>/<name>, as GitHub Actions sets it.
# Needs: gh, signed in, with actions: read; git; yq (mikefarah v4).
# Exit: 0 every job is green; 1 the release is refused, with every reason
# printed; 2 usage, or no list to read.
set -euo pipefail
export LC_ALL=C

caller=.github/workflows/prepare-release.yml

if [ "$#" -ne 0 ] || [ -z "${GITHUB_REPOSITORY:-}" ]; then
  echo "usage: GITHUB_REPOSITORY=<owner>/<name> check-ci-green.sh" >&2
  exit 2
fi
if ! names=$(yq '.jobs.release.with."required-checks" // ""' "$caller") || [ -z "$names" ]; then
  echo "check-ci-green: $caller names no required-checks" >&2
  exit 2
fi
commit=$(git rev-parse --verify HEAD)

unread() {
  echo "check-ci-green: couldn't read ci.yml's $1 on $commit from GitHub, so nothing says it's green; re-run this job" >&2
  exit 1
}

run=$(gh api "repos/$GITHUB_REPOSITORY/actions/workflows/ci.yml/runs?head_sha=$commit&event=push&per_page=100" \
  --jq '[.workflow_runs[]
    | select(.head_branch // "" | test("^(main|release/(0|[1-9][0-9]*)[.](0|[1-9][0-9]*))$"))
    | .id] | max // empty') || unread runs
if [ -z "$run" ]; then
  echo "check-ci-green: ci.yml never ran on $commit for a push to main or to a maintenance branch, release/<major>.<minor>, and no other run counts, so a commit of any other branch is always refused; tag a commit of one of those" >&2
  exit 1
fi
# One line per job of the run's latest attempt: how it ended, or its state
# while it hasn't, a tab, and its name.
jobs=$(gh api "repos/$GITHUB_REPOSITORY/actions/runs/$run/jobs?filter=latest&per_page=100" \
  --jq '.jobs[] | "\(.conclusion // .status)\t\(.name)"') || unread jobs

refused=0
while read -r name; do
  [ -n "$name" ] || continue
  result=$(name=$name awk -F '\t' '$2 == ENVIRON["name"] { print $1 }' <<<"$jobs")
  if [ "$result" != success ]; then
    echo "check-ci-green: $name isn't green on $commit: ${result:-no result}" >&2
    refused=1
  fi
done <<<"$names"

if [ "$refused" -ne 0 ]; then
  echo "check-ci-green: see https://github.com/$GITHUB_REPOSITORY/actions/runs/$run; once every listed job there is green, re-run this one" >&2
  exit 1
fi
echo "check-ci-green: every required job of ci.yml is green on $commit"
