#!/usr/bin/env bash
# Prints the command a README gives under a heading: the lines of the first
# bash block between that heading and the next one of any level. Fails when
# the README has no such command, so a check that runs it can't pass by
# running nothing.
#
# test-install.sh reads this repository's README with it, and
# test-published-install.sh the README of the latest published release.
#
# Usage: readme-command.sh <README> <heading, such as "### Ubuntu">
# Exit: 0 printed; 1 no command there; 2 usage.
set -euo pipefail

if [ "$#" -ne 2 ] || [ ! -f "$1" ]; then
  echo 'usage: readme-command.sh <README> <heading>' >&2
  exit 2
fi

if ! command=$(awk -v heading="$2" '
  !block && /^#+ / { on = ($0 == heading); next }
  on && !done && $0 == "```bash" { block = 1; next }
  block && $0 == "```" { block = 0; done = 1; next }
  block { print }
  END { exit !done }' "$1") || [ -z "${command//[[:space:]]/}" ]; then
  echo "readme-command: the README has no command under \"$2\"" >&2
  exit 1
fi
printf '%s\n' "$command"
