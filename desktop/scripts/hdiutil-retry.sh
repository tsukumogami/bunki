#!/usr/bin/env bash
# Runs hdiutil with the arguments given, trying again while it says the image
# is busy. hdiutil exits 16 (EBUSY) when an image is still in use, which on a
# hosted macOS runner happens for a few seconds after a copy out of a mounted
# image or right after a detach. A busy try waits HDIUTIL_RETRY_WAIT seconds
# (3 unless set) and runs the same command again, up to HDIUTIL_RETRY_ATTEMPTS
# tries in all (5 unless set). Any other failure isn't retried.
#
# hdiutil's output passes through unchanged, so `info=$(hdiutil-retry.sh info)`
# reads what hdiutil printed. When the command fails for good, this adds to
# stderr, after hdiutil's own message, which hdiutil command failed and its
# exit code, then what `hdiutil info` and `df -h` say at that moment, and
# exits with that code, so a step running under bash -e never ends without
# saying what failed and why.
#
# -quiet is refused: it closes hdiutil's stderr, and with it the only place
# hdiutil says why it failed. To drop its normal output, send stdout to
# /dev/null. That refusal, a missing argument and a malformed bound exit 2
# before hdiutil runs.
#
# Usage: hdiutil-retry.sh <hdiutil arguments>
set -euo pipefail

if [ "$#" -eq 0 ]; then
  echo "usage: hdiutil-retry.sh <hdiutil arguments>" >&2
  exit 2
fi
for arg in "$@"; do
  if [ "$arg" = -quiet ]; then
    echo "hdiutil-retry: -quiet hides why hdiutil failed; send stdout to /dev/null instead" >&2
    exit 2
  fi
done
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

# What the machine looks like at a failure for good, all of it on stderr.
# Neither command may change the exit code, so each only says that it failed.
show_state() {
  local info_code=0 df_code=0
  echo "hdiutil-retry: hdiutil info says:" >&2
  hdiutil info >&2 || info_code=$?
  if [ "$info_code" -ne 0 ]; then
    echo "hdiutil-retry: hdiutil info failed with exit $info_code" >&2
  fi
  echo "hdiutil-retry: df -h says:" >&2
  df -h >&2 || df_code=$?
  if [ "$df_code" -ne 0 ]; then
    echo "hdiutil-retry: df -h failed with exit $df_code" >&2
  fi
}

try=1
while :; do
  code=0
  hdiutil "$@" || code=$?
  if [ "$code" -eq 0 ]; then
    exit 0
  fi
  if [ "$code" -ne 16 ]; then
    echo "hdiutil-retry: hdiutil $* failed with exit $code" >&2
    show_state
    exit "$code"
  fi
  if [ "$try" -ge "$attempts" ]; then
    echo "hdiutil-retry: hdiutil $* failed with exit 16 after $try tries, the image still busy" >&2
    show_state
    exit 16
  fi
  try=$((try + 1))
  sleep "$wait"
done
