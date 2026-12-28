#!/usr/bin/env bash
# Temporary (#506). plain-window.sh <display> <count>: no bunki. Each round
# starts an X server, openbox and an xev window, and presses Alt+F4 once: as
# the server's first key press in odd rounds, after a tap on Shift in even
# ones. A window that stays open gets a second press.
set -uo pipefail
base=$1 count=$2
dir=$(mktemp -d)
export DISPLAY=":$base"
declare -A n=([first]=0 [later]=0) open=([first]=0 [later]=0) heard=([first]=0 [later]=0) second=([first]=0 [later]=0)
for i in $(seq 1 "$count"); do
  kind=first
  if [ $((i % 2)) = 0 ]; then kind=later; fi
  Xvfb "$DISPLAY" -screen 0 1600x1000x24 > /dev/null 2>&1 &
  server=$!
  for _ in $(seq 1 100); do xprop -root > /dev/null 2>&1 && break; sleep 0.05; done
  openbox > /dev/null 2>&1 &
  wm=$!
  for _ in $(seq 1 100); do xprop -root _NET_SUPPORTING_WM_CHECK 2> /dev/null | grep -q 'window id' && break; sleep 0.05; done
  sleep 0.5
  xev > "$dir/xev.log" 2>&1 &
  app=$!
  win=$(timeout 10 xdotool search --sync --onlyvisible --name 'Event Tester' | head -n 1)
  if [ -n "$win" ] && timeout 10 xdotool windowactivate --sync "$win"; then
    if [ "$kind" = later ]; then xdotool key shift; sleep 0.5; fi
    n[$kind]=$((n[$kind] + 1))
    xdotool key alt+F4
    for _ in $(seq 1 40); do kill -0 "$app" 2> /dev/null || break; sleep 0.05; done
    if kill -0 "$app" 2> /dev/null; then
      open[$kind]=$((open[$kind] + 1))
      if grep -q 'F4)' "$dir/xev.log"; then heard[$kind]=$((heard[$kind] + 1)); fi
      xdotool key alt+F4
      sleep 1
      kill -0 "$app" 2> /dev/null || second[$kind]=$((second[$kind] + 1))
    fi
  fi
  kill "$app" "$wm" "$server" 2> /dev/null
  wait "$app" "$wm" "$server" 2> /dev/null
done
for kind in first later; do
  echo "TOTAL display $base, $kind key press: rounds=${n[$kind]} stayed_open=${open[$kind]} window_heard_F4=${heard[$kind]} closed_by_second=${second[$kind]}"
done
