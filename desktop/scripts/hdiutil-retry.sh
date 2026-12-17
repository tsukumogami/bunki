#!/usr/bin/env bash
# Runs hdiutil with the arguments given, trying again while it says the image
# is busy. hdiutil exits 16 (EBUSY) when an image is still in use, which on a
# hosted macOS runner happens for a few seconds after a copy out of a mounted
# image or right after a detach. A busy try waits HDIUTIL_RETRY_WAIT seconds
# (3 unless set) and runs the same command again, up to HDIUTIL_RETRY_ATTEMPTS
# tries in all (5 unless set). Any other failure isn't retried.
#
# hdiutil's output passes through unchanged, so `info=$(hdiutil-retry.sh info)`
# reads what hdiutil printed. When the command fails for good, this prints
# which hdiutil command failed and its exit code to stderr, then exits with
# that code, so a step running under bash -e never ends without saying what
# failed.
#
# Usage: hdiutil-retry.sh <hdiutil arguments>
set -euo pipefail

if [ "$#" -eq 0 ]; then
  echo "usage: hdiutil-retry.sh <hdiutil arguments>" >&2
  exit 2
fi
attempts=${HDIUTIL_RETRY_ATTEMPTS:-5}
wait=${HDIUTIL_RETRY_WAIT:-3}
case "$attempts" in
  '' | *[!0-9]* | 0)
    echo "hdiutil-retry: HDIUTIL_RETRY_ATTEMPTS must be a whole number above 0, not '$attempts'" >&2
    exit 2
    ;;
esac
case "$wait" in
  '' | *[!0-9]*)
    echo "hdiutil-retry: HDIUTIL_RETRY_WAIT must be a whole number of seconds, not '$wait'" >&2
    exit 2
    ;;
esac

try=1
while :; do
  code=0
  hdiutil "$@" || code=$?
  if [ "$code" -eq 0 ]; then
    exit 0
  fi
  if [ "$code" -ne 16 ]; then
    echo "hdiutil-retry: hdiutil $* failed with exit $code" >&2
    exit "$code"
  fi
  if [ "$try" -ge "$attempts" ]; then
    echo "hdiutil-retry: hdiutil $* failed with exit 16 after $try tries, the image still busy" >&2
    exit 16
  fi
  try=$((try + 1))
  sleep "$wait"
done
