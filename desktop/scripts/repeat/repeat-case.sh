#!/usr/bin/env bash
# Temporary (#506). repeat-case.sh <test file> <count> [openbox config]: runs
# the one case count times, each on an X server and an openbox of its own, and
# prints a line for each run that failed and the totals. With WHOLE_FILE=1 a
# run is the whole file, on one X server, and only the case is counted.
set -uo pipefail
file=$1 count=$2
export OPENBOX_ARGS=${3:+--config-file $3}
export CASE_FILE=$file
name="a quit during niwa's clean-up says what bunki waits for, and closing that window doesn't cut it short"
export CASE_NAME="^${name}\$"
if [ "${WHOLE_FILE:-}" = 1 ]; then CASE_NAME=.; fi
log=$(mktemp)
passed=0 stayed_open=0 other=0 pressed_again=0
for i in $(seq 1 "$count"); do
  # shellcheck disable=SC2016 # expanded by the inner shell
  xvfb-run -a -s "-screen 0 1600x1000x24" sh -c \
    'openbox $OPENBOX_ARGS & sleep 1; node --disable-warning=MODULE_TYPELESS_PACKAGE_JSON --test --test-reporter=tap --test-name-pattern="$CASE_NAME" "$CASE_FILE"' \
    > "$log" 2>&1
  if grep -E '^ *ok [0-9]+ - ' "$log" | grep -vF '# SKIP' | grep -qF " - $name"; then
    passed=$((passed + 1))
    if grep -qE 'closed after [2-9] Alt\+F4' "$log"; then
      pressed_again=$((pressed_again + 1))
      echo "run $i passed after pressing again"
    fi
  elif grep -qF "Alt+F4 didn't close the window" "$log"; then
    stayed_open=$((stayed_open + 1))
    echo "run $i failed: the window stayed open"
    grep -E 'PROBE|error:|pressed' "$log"
  else
    other=$((other + 1))
    echo "run $i failed otherwise"
    tail -n 60 "$log"
  fi
  grep -oE 'PROBE in time: true, [0-9]+' "$log" | grep -oE '[0-9]+$' >> "$log.times"
  if [ $((i % 10)) = 0 ]; then
    echo "so far: runs=$i passed=$passed stayed_open=$stayed_open other=$other pressed_again=$pressed_again"
  fi
  # What a failed run leaves would fail the next one's start.
  for _ in $(seq 1 40); do
    pgrep -x 'bunki|bunki-core' > /dev/null || break
    sleep 0.25
  done
  pkill -9 -x 'bunki|bunki-core'
done
echo "TOTAL runs=$count passed=$passed stayed_open=$stayed_open other=$other pressed_again=$pressed_again"
if [ -s "$log.times" ]; then
  sort -n "$log.times" | awk '{a[NR]=$1} END {print "TOTAL ms from the key to the close: median " a[int((NR+1)/2)] ", longest " a[NR]}'
fi
echo "stayed_open=$stayed_open passed=$passed other=$other" > "${RESULT_FILE:-/dev/null}"
exit 0
