#!/usr/bin/env bash
# hand-run.sh - try the hand steps of docs/window-list.md with one real session
#
# Builds core/tools/handrun from this checkout into a new private folder and
# becomes it, so that a signal and the exit status are the command's own. The
# command starts one real session through niwa, takes it through every "hand:"
# line, removes it and writes docs/window-hand-run.md, which a release reads.
# It takes from a few minutes to 30 and needs nobody. Run it from an agent session niwa
# dispatched, in the background: a tool's own time limit would end it before
# it had removed its session. It prints each niwa command before it first runs.
#
# Usage: scripts/hand-run.sh <version> [--instance <folder>]
#   <version>  the bunki version being prepared, with no leading v
#   --instance a folder in the calling session's own niwa instance, when this
#              checkout is in another one
# Needs: go, git, niwa and koto; Claude Code signed in, with shirabe installed.
# Exit: 0 every step passed; 1 a step failed, and the record says which; 2 no
# record was written, and the earlier one is left as it was: the steps couldn't
# be run, a signal ended them, the command can't tell which Claude Code ran the
# session, or the record couldn't be written. A session that couldn't be removed
# changes none of these: the record and the output name it.
#
# The command limits its own time. Building it, which comes first, has no limit.
set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)

work=""
build=""
give_up() {
  trap '' INT TERM HUP
  if [ -n "$build" ]; then
    kill "$build" 2>/dev/null || true
    wait "$build" 2>/dev/null || true
  fi
  if [ -n "$work" ]; then
    rm -rf "$work"
  fi
  echo "hand-run: $1, so nothing was started" >&2
  exit 2
}
trap 'give_up "stopped by a signal"' INT TERM HUP

command -v go >/dev/null || give_up "go isn't on the search path"

# Under /tmp whatever TMPDIR says: bunki-core keeps a socket in this folder,
# and a socket's path has to be short. mktemp makes it for this user alone.
work=$(mktemp -d /tmp/bunki-hand-run.XXXXXX) || give_up "a folder in /tmp couldn't be made"
work=$(cd "$work" && pwd -P)

# In the background, so that a signal is acted on at once and not when the
# build is over.
(cd "$root" && exec go build -buildvcs=false -o "$work/handrun" ./core/tools/handrun) &
build=$!
wait "$build" || give_up "the command didn't build"
build=""

# The command removes the folder when it ends. --instance is read against the
# caller's own folder, so this doesn't change to another.
exec "$work/handrun" --checkout "$root" --work "$work" "$@"
