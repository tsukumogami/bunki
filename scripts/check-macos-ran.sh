#!/usr/bin/env bash
# check-macos-ran.sh - red when a ready pull request had a job of ci.yml skipped
# ci.yml's job macos-ran runs this last, when every other job has ended. A draft
# skips the macOS jobs, and marking it ready normally starts a new run with them.
# When it's marked ready seconds after a push, GitHub may start no second run, and
# the only run skipped them as for a draft. So this doesn't go by the event that
# started the run: it asks GitHub whether the pull request is a draft now.
#
#   no job was skipped              green, and GitHub isn't asked
#   skipped, and still a draft      green
#   skipped, and ready by now       red, with the command that runs them
#   the draft state can't be read   red, with GitHub's answer
#
# Any skipped job counts, whatever its name. So whoever adds a job that a ready
# pull request skips on purpose has to name it here and leave it out.
#
# It can't see a pull request that's marked ready after it has looked, when GitHub
# starts no new run: docs/notes/ci.md says what covers that.
#
# Environment: NEEDS, the workflow's toJSON(needs); PR, the pull request's number;
# GH_TOKEN; GITHUB_REPOSITORY and GITHUB_RUN_ID, which GitHub sets; and
# CHECK_MACOS_RAN_PAUSE, the seconds before another read (10, 0 in the test).
# Needs gh and jq.
set -euo pipefail

if ! jq -e 'type == "object" and length > 0 and all(.[]; type == "object" and (.result | type) == "string")' \
  >/dev/null 2>&1 <<<"${NEEDS:-}"; then
  echo "::error::NEEDS doesn't hold the results of the other jobs, so nothing shows whether the macOS jobs ran."
  exit 1
fi

# ended <result>...: the jobs that ended with one of them, as "a, b".
ended() { jq -r '[to_entries[] | select(.value.result | IN($ARGS.positional[])) | .key] | join(", ")' --args "$@" <<<"$NEEDS"; }
skipped=$(ended skipped)
stopped=$(ended failure cancelled)

if [ -z "$skipped" ]; then
  echo "No job was skipped."
  exit 0
fi

errors=$(mktemp)
trap 'rm -f "$errors"' EXIT
draft=
for try in 1 2 3; do
  answer=$(gh api "repos/$GITHUB_REPOSITORY/pulls/$PR" --jq .draft 2>"$errors") || answer=
  if [[ "$answer" =~ ^(true|false)$ ]]; then
    draft=$answer
    break
  fi
  [ "$try" -eq 3 ] || sleep "${CHECK_MACOS_RAN_PAUSE:-10}"
done

rerun="gh run rerun $GITHUB_RUN_ID --repo $GITHUB_REPOSITORY"
case "$draft" in
  true)
    echo "Skipped: $skipped. Pull request #$PR is a draft, which skips the macOS jobs until it's ready."
    ;;
  false)
    also=
    [ -z "$stopped" ] || also=" A job is skipped too when one it waits for doesn't pass, and $stopped didn't: fix that first. If the fix is a push, its own run is enough. Otherwise:"
    echo "::error::Pull request #$PR is ready, and this run skipped $skipped.$also Run '$rerun', which starts the whole run again with every job. Re-running this job alone, or only the failed ones, can leave them skipped."
    exit 1
    ;;
  *)
    # An error message is one line.
    said=$(tr '\n' ' ' <"$errors" | sed 's, *$,,')
    echo "::error::This run skipped $skipped, and this job couldn't read whether pull request #$PR is a draft: ${said:-GitHub gave no draft state}. If it's ready, run '$rerun', which starts the whole run again. If it's a draft, re-run this job once GitHub answers."
    exit 1
    ;;
esac
