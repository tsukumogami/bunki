#!/usr/bin/env bash
# hand-run_test.sh - tests for hand-run.sh
# Runs the wrapper with a stand-in go, which "builds" a stand-in command. The
# command under core/tools/handrun is never built or run here, so nothing can
# start a session.
#
# Usage: bash scripts/hand-run_test.sh (from anywhere)
set -u

here=$(cd "$(dirname "$0")" && pwd -P)
script="$here/hand-run.sh"
root=$(cd "$here/.." && pwd -P)
bash=$(command -v bash)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
failures=0
pass() { echo "PASS: $1"; }
fail() { echo "FAIL: $1"; failures=$((failures + 1)); }

# The stand-in go notes the folder it builds into, then does what GO_DOES says:
# fail, wait to be ended, or put the stand-in command where the wrapper asked.
mkdir "$work/bin" "$work/caller" "$work/none"
cat >"$work/bin/go" <<'EOF'
#!/usr/bin/env bash
if [ "$#" -ne 5 ] || [ "$1 $2 $3 $5" != "build -buildvcs=false -o ./core/tools/handrun" ]; then
  echo "the stand-in go was run another way: $*" >&2
  exit 64
fi
dirname "$4" >"$NOTES/folder"
case ${GO_DOES:-build} in
  fail) exit 1 ;;
  wait) : >"$NOTES/ready"; exec sleep 60 ;;
esac
cp "$NOTES/command" "$4" && chmod +x "$4"
EOF
# The stand-in command notes how it was started. Told to wait, it does until a
# signal comes, and ends with 2 as the real one does. It sleeps in the
# background, since on a Mac an INT was sometimes lost while it slept in the
# foreground. When no signal comes it says so after about 10 seconds and ends
# with 0, which fails the test.
cat >"$work/command" <<'EOF'
#!/usr/bin/env bash
echo "$$" >"$NOTES/pid"
pwd -P >"$NOTES/cwd"
printf '%s\n' "$@" >"$NOTES/args"
folder=$(dirname "$0")
end() { rm -rf "$folder"; exit "$1"; }
for name in INT TERM HUP; do
  trap "echo $name >\"\$NOTES/signal\"; end 2" "$name"
done
if [ "${COMMAND_WAITS:-}" = yes ]; then
  : >"$NOTES/ready"
  for _ in $(seq 100); do
    sleep 0.1 &
    wait "$!"
  done
  echo "the stand-in command waited about 10 seconds and no signal ever arrived" >&2
fi
end "${COMMAND_EXIT:-0}"
EOF
chmod +x "$work/bin/go"
export NOTES="$work"

# fresh forgets the last run.
fresh() { rm -f "$work/folder" "$work/pid" "$work/cwd" "$work/args" "$work/signal" "$work/ready" "$work/out"; }

# gone: the folder the wrapper made isn't there any more.
gone() { [ -s "$work/folder" ] && [ ! -e "$(cat "$work/folder")" ]; }

# ready: waits up to 20 seconds for the stand-in to say it's waiting.
ready() {
  local i
  for ((i = 0; i < 200; i++)); do
    [ -e "$work/ready" ] && return 0
    sleep 0.1
  done
  return 1
}

for want in 0 1 2; do
  fresh
  (cd "$work/caller" && COMMAND_EXIT=$want PATH="$work/bin:$PATH" "$bash" "$script" 0.12.0 --instance "a folder") >"$work/out" 2>&1
  got=$?
  if [ "$got" -eq "$want" ] && gone; then
    pass "exit $want reaches the caller"
  else
    fail "exit $want reaches the caller: got $got; $(cat "$work/out")"
  fi
done

folder=$(cat "$work/folder")
expected=$(printf '%s\n' --checkout "$root" --work "$folder" 0.12.0 --instance "a folder")
if [ "$(cat "$work/args")" = "$expected" ]; then
  pass "the command gets the checkout, its folder and the caller's own words"
else
  fail "the command gets the checkout, its folder and the caller's own words: got $(cat "$work/args")"
fi
if [ "$(cat "$work/cwd")" = "$(cd "$work/caller" && pwd -P)" ]; then
  pass "the command runs from the caller's folder"
else
  fail "the command runs from the caller's folder: got $(cat "$work/cwd")"
fi
case $folder in
  /tmp/bunki-hand-run.?????? | /private/tmp/bunki-hand-run.??????) pass "its folder is a short one of its own" ;;
  *) fail "its folder is a short one of its own: got $folder" ;;
esac

fresh
GO_DOES=fail PATH="$work/bin:$PATH" "$bash" "$script" 0.12.0 >"$work/out" 2>&1
got=$?
if [ "$got" -eq 2 ] && gone && [ ! -e "$work/pid" ] && grep -q "didn't build, so nothing was started" "$work/out"; then
  pass "a build that fails is exit 2"
else
  fail "a build that fails is exit 2: got $got; $(cat "$work/out")"
fi

fresh
ln -s "$(command -v dirname)" "$work/none/dirname"
PATH="$work/none" "$bash" "$script" 0.12.0 >"$work/out" 2>&1
got=$?
if [ "$got" -eq 2 ] && [ ! -e "$work/pid" ] && grep -q "go isn't on the search path" "$work/out"; then
  pass "no go is exit 2"
else
  fail "no go is exit 2: got $got; $(cat "$work/out")"
fi

# With job control on, a background job doesn't ignore INT.
set -m
for name in INT TERM HUP; do
  fresh
  COMMAND_WAITS=yes PATH="$work/bin:$PATH" "$bash" "$script" 0.12.0 >"$work/out" 2>&1 &
  pid=$!
  ready || fail "the command didn't start: $(cat "$work/out")"
  kill -s "$name" "$pid"
  wait "$pid"
  got=$?
  if [ "$got" -eq 2 ] && [ "$(cat "$work/pid")" = "$pid" ] && [ "$(cat "$work/signal" 2>/dev/null)" = "$name" ] && gone; then
    pass "SIG$name reaches the command, and its exit the caller"
  else
    fail "SIG$name reaches the command, and its exit the caller: got $got; $(cat "$work/out")"
  fi

  fresh
  GO_DOES=wait PATH="$work/bin:$PATH" "$bash" "$script" 0.12.0 >"$work/out" 2>&1 &
  pid=$!
  ready || fail "the build didn't start: $(cat "$work/out")"
  before=$SECONDS
  kill -s "$name" "$pid"
  wait "$pid"
  got=$?
  if [ "$got" -eq 2 ] && [ $((SECONDS - before)) -lt 20 ] && gone && [ ! -e "$work/pid" ]; then
    pass "SIG$name during the build is exit 2 at once"
  else
    fail "SIG$name during the build is exit 2 at once: got $got; $(cat "$work/out")"
  fi
done
set +m

if [ "$failures" -gt 0 ]; then
  echo "$failures failed"
  exit 1
fi
echo "all passed"
