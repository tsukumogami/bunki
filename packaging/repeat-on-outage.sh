#!/usr/bin/env bash
#
# Runs a command, and runs it again after a pause when all that went wrong is
# a download whose server was out of reach. The command says so with exit
# status 75 and a line holding "failed download: <message>" for each such
# download, as packaging/test-install.sh --real-installers does. Any other
# status is passed on at once, and 75 with no such line is an error with exit
# status 1, at once too.
#
# The command runs three times at most, with a pause of 30 seconds after the
# first try and 60 after the second, so it gets past an outage of about a
# minute and waits 90 seconds in total. The command has to start clean by
# itself. Each repeat is a warning on the run's page with the download's
# message, and a third try that ends the same way is an error there, with
# exit status 1.
#
# Usage: repeat-on-outage.sh <command> [argument...]
set -euo pipefail

if [ "$#" -eq 0 ]; then
  echo "usage: repeat-on-outage.sh <command> [argument...]" >&2
  exit 2
fi

pauses=(30 60)
tries=$((${#pauses[@]} + 1))
output=$(mktemp "${TMPDIR:-/tmp}/repeat-on-outage.XXXXXX")
trap 'rm -f "$output"' EXIT

try=1
while :; do
  set +e
  "$@" 2>&1 | tee "$output"
  status=${PIPESTATUS[0]}
  set -e
  [ "$status" -eq 75 ] || exit "$status"
  # On one line, with % written as an annotation needs it.
  message=$(sed -n 's/^.*failed download: //p' "$output" | awk '{ printf "%s%s", (NR > 1 ? " " : ""), $0 }' | sed 's/%/%25/g')
  if [ -z "$message" ]; then
    echo "::error::the command ended with status 75 and named no failed download, so it isn't run again"
    exit 1
  fi
  if [ "$try" -eq "$tries" ]; then
    echo "::error title=A download failed in all $tries tries::$message"
    exit 1
  fi
  pause=${pauses[$((try - 1))]}
  echo "::warning title=A download failed in try $try of $tries::$message Running it all again in $pause seconds."
  sleep "$pause"
  try=$((try + 1))
done
