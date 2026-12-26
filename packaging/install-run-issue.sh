#!/usr/bin/env bash
# Tells maintainers what the daily published-install run found, in an issue:
#
#   the run failed, no issue open    opens one
#   the run failed, one is open      adds a comment to it
#   the run passed, one is open      says so on it, unless the last thing a run
#                                    said there was that it passed
#   the run passed, none is open     writes nothing
#
# It never closes the issue: a green day doesn't say the cause is known. A
# failure after a person closed it opens a new one.
#
# It runs in published-install.yml after the install jobs, on the schedule
# only, and refuses any other event.
#
# The install jobs run other projects' installers unpinned, so nothing they
# wrote is used here. What happened comes from GitHub's own record of the run:
# how each job and step ended, for the jobs and steps named below. Every word
# written is this script's. The checks that failed inside the install step are
# named only by the install job's own summary, which the issue links to.
#
# The open issue is the one github-actions[bot] opened that holds the marker
# or has the title. Anyone can copy both, but nobody else can be its author,
# and a label, which anyone with triage rights can take off, plays no part.
# Open issues are listed rather than searched, since the search index lags.
#
# Reads are tried a few times (read-github.sh). A read that still fails turns
# the job red with nothing written, so it can't lead to a second issue. A write
# is tried once, and turns the job red when it fails.
#
# It needs gh and GH_TOKEN, a token that can read the repository's workflow
# runs and write its issues.
#
# Usage: install-run-issue.sh
set -euo pipefail

if [ "${GITHUB_EVENT_NAME:-}" != schedule ]; then
  echo "install-run-issue: only the scheduled run writes to the issue" >&2
  exit 2
fi
: "${GH_TOKEN:?}" "${GITHUB_REPOSITORY:?}" "${GITHUB_RUN_ID:?}" "${GITHUB_RUN_ATTEMPT:?}" "${GITHUB_SERVER_URL:?}"

# These are published-install.yml's names. install-run-issue_test.sh fails
# when the two differ.
systems="ubuntu-24.04 macos-latest"
read_step="Read the release and its README from GitHub"
install_step="The README's command installs the published release"

title="The daily published-install run failed"
label=nightly-failure
failed_marker="<!-- bunki:daily-install-run failed -->"
passed_marker="<!-- bunki:daily-install-run passed -->"

here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=packaging/read-github.sh
. "$here/read-github.sh"
work=$(mktemp -d "${TMPDIR:-/tmp}/install-run-issue.XXXXXX")
trap 'rm -rf "$work"' EXIT

# The empty line matters: gh prints GitHub's answer to a refused write with no
# line end, and Actions reads ::error:: only at the start of a line.
fail() {
  printf '\n::error::%s\n' "$*"
  exit 1
}

repo="repos/$GITHUB_REPOSITORY"
run="$GITHUB_SERVER_URL/$GITHUB_REPOSITORY/actions/runs/$GITHUB_RUN_ID"
attempt="$run/attempts/$GITHUB_RUN_ATTEMPT"

# One line for each system: its name, its job's number and one word for how it
# ended. A runner lost midway leaves the install step with no ending, so
# "nothing was installed" is said only when GitHub says that step was skipped.
# A job GitHub hasn't recorded as finished yet is an error to jq, so the read is
# tried again.
# shellcheck disable=SC2016 # jq's variables, not the shell's
filter='.jobs as $jobs | "'"$systems"'" | split(" ")[] | . as $system
  | [$jobs[] | select(.name == "published-install (\($system))")]
  | if length != 1 then error("the run has no single job for \($system)") else .[0] end
  | if .status != "completed" then error("the job for \($system) has not ended yet") else . end
  | (.id | tonumber) as $id
  | (.steps // []) as $steps
  | def ended($name; $as): any($steps[]; .name == $name and .conclusion == $as);
    (if .conclusion == "success" then "passed"
     elif .conclusion != "failure" then "unfinished"
     elif ended("'"$read_step"'"; "failure") then "unread"
     elif ended("'"$install_step"'"; "failure") then "failed"
     elif ended("'"$install_step"'"; "skipped") then "unready"
     elif ended("'"$install_step"'"; "success") then "later"
     else "unfinished" end) as $how
  | "\($system) \($id) \($how)"'
read_github "$work/jobs" "$repo/actions/runs/$GITHUB_RUN_ID/jobs?filter=latest&per_page=100" --jq "$filter" ||
  fail "how the install jobs ended couldn't be read from GitHub, so nothing was written"

green=true
any_failed=false
all_unread=true
lines=""
while read -r system id how; do
  case $how in
    passed) words="passed" ;;
    failed)
      words="the install failed; the run's summary names the checks"
      any_failed=true
      ;;
    unread) words="GitHub couldn't be read after several tries, so nothing was installed; this says nothing about the install" ;;
    unready) words="a step before the install failed, so nothing was installed" ;;
    later) words="the install passed, but a later step of the job failed" ;;
    unfinished) words="the job didn't finish" ;;
    *) fail "install-run-issue doesn't know the result '$how'" ;;
  esac
  if [ "$how" != passed ]; then
    green=false
    [ "$how" = unread ] || all_unread=false
  fi
  lines+="- [\`published-install ($system)\`]($run/job/$id): $words"$'\n'
done < "$work/jobs"
[ -n "$lines" ] || fail "GitHub listed no install job for the run, so nothing was written"

read_github "$work/issues" --paginate "$repo/issues?state=open&creator=github-actions%5Bbot%5D&per_page=100" \
  --jq '.[] | select(.user.login == "github-actions[bot]" and .pull_request == null)
    | select(.title == "'"$title"'" or ((.body // "") | contains("'"$failed_marker"'"))) | .number' ||
  fail "the open issues couldn't be read from GitHub, so nothing was written"
issue=$(sort -n "$work/issues" | head -n 1)

if [ "$green" = true ]; then
  if [ -z "$issue" ]; then
    echo "The run passed and no issue is open for it: nothing to write"
    exit 0
  fi
  read_github "$work/comments" --paginate "$repo/issues/$issue/comments?per_page=100" \
    --jq '.[] | select(.user.login == "github-actions[bot]") | (.body // "")
      | if contains("'"$passed_marker"'") then "passed" elif contains("'"$failed_marker"'") then "failed" else empty end' ||
    fail "the comments on issue $issue couldn't be read from GitHub, so nothing was written"
  if [ "$(tail -n 1 "$work/comments")" = passed ]; then
    echo "The run passed and issue $issue says so already: nothing to write"
    exit 0
  fi
  body="$passed_marker
**The scheduled run passes again.** [This run]($attempt) passed on every system. If the cause of the failure is known, this issue can be closed."
else
  if [ "$any_failed" = true ]; then
    verdict="The install failed."
  elif [ "$all_unread" = true ]; then
    verdict="GitHub couldn't be read."
  else
    verdict="The run didn't pass, but no install was seen to fail."
  fi
  body="$failed_marker
**$verdict**

The [scheduled run]($attempt) of the \`Published install\` workflow, which runs the README's install command against the latest release, didn't pass:

$lines"
fi

if [ -n "$issue" ]; then
  gh api "$repo/issues/$issue/comments" -f body="$body" --jq .html_url ||
    fail "the comment on issue $issue couldn't be written"
  exit 0
fi

body+="
While this issue is open, each later scheduled run that fails adds a comment, and the first one that passes after a failure says so here. No run closes it: close it once the cause is known. A failure after that opens a new issue."
issue=$(gh api "$repo/issues" -f title="$title" -f body="$body" --jq .number) ||
  fail "the issue couldn't be opened"
echo "Opened $GITHUB_SERVER_URL/$GITHUB_REPOSITORY/issues/$issue"
# The repository keeps this label for nightly runs that failed. The issue
# matters and its label doesn't, so it's put on afterwards, and only when the
# repository still has it, since GitHub would make one it lacks.
if ! gh api "$repo/labels/$label" --silent || ! gh api "$repo/issues/$issue/labels" -f "labels[]=$label" --silent; then
  echo "::warning::the label $label couldn't be put on issue $issue"
fi
