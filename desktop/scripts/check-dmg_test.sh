#!/usr/bin/env bash
# Tests hdiutil-retry.sh, and check-dmg.sh's attach and detach through it,
# against a stand-in hdiutil put first on PATH, so it runs on Linux with no
# disk image. The stand-in logs each call and exits with the next code queued
# for its subcommand (one code per line in <state>/<subcommand>.codes), or 0
# once the queue is empty. Exit 16 is what hdiutil returns for a busy image.
#
# Usage: check-dmg_test.sh
set -euo pipefail

scripts=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/bin"
cat > "$work/bin/hdiutil" << 'EOF'
#!/usr/bin/env bash
set -euo pipefail
sub=$1
echo "$*" >> "$FAKE_HDIUTIL_STATE/calls"
queue="$FAKE_HDIUTIL_STATE/$sub.codes"
code=0
if [ -s "$queue" ]; then
  code=$(head -n 1 "$queue")
  tail -n +2 "$queue" > "$queue.next"
  mv "$queue.next" "$queue"
fi
if [ "$sub" = info ] && [ "$code" -eq 0 ]; then
  echo "stand-in hdiutil info"
fi
exit "$code"
EOF
chmod +x "$work/bin/hdiutil"
export PATH="$work/bin:$PATH"
# No waiting between tries here; the bound on tries is what's tested.
export HDIUTIL_RETRY_WAIT=0
printf 'not an image\n' > "$work/fake.dmg"

failures=0
fail() {
  echo "FAIL: $*" >&2
  failures=$((failures + 1))
}

# A fresh state folder for each case; queue gives the codes for one
# subcommand.
reset() {
  export FAKE_HDIUTIL_STATE="$work/state.$1"
  mkdir "$FAKE_HDIUTIL_STATE"
  : > "$FAKE_HDIUTIL_STATE/calls"
}
queue() {
  local sub=$1
  shift
  printf '%s\n' "$@" > "$FAKE_HDIUTIL_STATE/$sub.codes"
}
calls() {
  wc -l < "$FAKE_HDIUTIL_STATE/calls" | tr -d ' '
}

# check-dmg.sh on an image whose first attach finds it busy. The stand-in
# image holds nothing, so the script still fails, but on the missing
# bunki.app, not on the attach.
reset busy-attach
queue attach 16
code=0
"$scripts/check-dmg.sh" "$work/fake.dmg" arm64 0000000 2> "$work/err" || code=$?
if grep -q "doesn't attach" "$work/err"; then
  fail "check-dmg.sh gave up on an attach that returned exit code 16 (busy) instead of trying again"
  cat "$work/err" >&2
elif [ "$code" -ne 1 ] || ! grep -q "doesn't hold bunki.app" "$work/err"; then
  fail "check-dmg.sh after a busy attach exited $code without reporting the missing bunki.app"
  cat "$work/err" >&2
fi

# check-dmg.sh on an image that is busy for its first two detaches.
reset busy-detach
queue detach 16 16
code=0
"$scripts/check-dmg.sh" "$work/fake.dmg" arm64 0000000 2> "$work/err" || code=$?
if grep -q 'still attached' "$work/err"; then
  fail "check-dmg.sh gave up on a detach that returned exit code 16 (busy) instead of trying again"
  cat "$work/err" >&2
elif [ "$code" -ne 1 ] || ! grep -q "doesn't hold bunki.app" "$work/err"; then
  fail "check-dmg.sh after a busy detach exited $code without reporting the missing bunki.app"
  cat "$work/err" >&2
fi

# check-dmg.sh when hdiutil attach fails for another reason: the script
# says which hdiutil command failed and with what code, and doesn't retry.
reset attach-fails
queue attach 1
code=0
"$scripts/check-dmg.sh" "$work/fake.dmg" arm64 0000000 2> "$work/err" || code=$?
if [ "$code" -ne 1 ] || ! grep -q 'hdiutil attach .* failed with exit 1$' "$work/err"; then
  fail "check-dmg.sh exited $code on a failed attach without naming hdiutil attach and its exit 1"
  cat "$work/err" >&2
fi
if [ "$(calls)" -ne 1 ]; then
  fail "a failed attach (exit 1) was tried $(calls) times, not once"
fi

# hdiutil-retry.sh passes hdiutil's output through on a first-try success.
reset first-try
out=$("$scripts/hdiutil-retry.sh" info 2> "$work/err") || fail "hdiutil-retry.sh info failed where hdiutil passed"
if [ "$out" != "stand-in hdiutil info" ]; then
  fail "hdiutil-retry.sh info printed '$out', not hdiutil's output"
fi
if [ -s "$work/err" ]; then
  fail "hdiutil-retry.sh printed to stderr on a first-try success"
fi

# Busy twice, then free: three tries and a success.
reset busy-twice
queue detach 16 16
if ! "$scripts/hdiutil-retry.sh" detach -quiet /some/mount 2> "$work/err"; then
  fail "hdiutil-retry.sh failed a detach that was busy twice, then succeeded"
  cat "$work/err" >&2
fi
if [ "$(calls)" -ne 3 ]; then
  fail "a detach busy twice was tried $(calls) times, not 3"
fi

# Busy on every try: the tries stop at the bound and the failure names the
# command, the exit code and the tries.
reset busy-always
queue create 16 16 16 16 16 16
code=0
HDIUTIL_RETRY_ATTEMPTS=3 "$scripts/hdiutil-retry.sh" create -quiet /some/broken.dmg 2> "$work/err" || code=$?
if [ "$code" -ne 16 ]; then
  fail "hdiutil-retry.sh exited $code, not 16, on an image busy on every try"
fi
if [ "$(calls)" -ne 3 ]; then
  fail "HDIUTIL_RETRY_ATTEMPTS=3 tried a busy create $(calls) times, not 3"
fi
if ! grep -q 'hdiutil create -quiet /some/broken.dmg failed with exit 16 after 3 tries' "$work/err"; then
  fail "a create busy on every try didn't name the command, exit 16 and the 3 tries"
  cat "$work/err" >&2
fi

# Any other failure isn't retried.
reset other-failure
queue attach 1 0
code=0
"$scripts/hdiutil-retry.sh" attach /some/image.dmg 2> "$work/err" || code=$?
if [ "$code" -ne 1 ] || [ "$(calls)" -ne 1 ]; then
  fail "an attach failing with exit 1 exited $code after $(calls) tries, not 1 after 1"
fi
if ! grep -q 'hdiutil attach /some/image.dmg failed with exit 1$' "$work/err"; then
  fail "an attach failing with exit 1 didn't name the command and its exit code"
  cat "$work/err" >&2
fi

# A malformed bound is refused rather than read as no tries.
reset bad-bound
code=0
HDIUTIL_RETRY_ATTEMPTS=none "$scripts/hdiutil-retry.sh" info > /dev/null 2> "$work/err" || code=$?
if [ "$code" -ne 2 ] || [ "$(calls)" -ne 0 ]; then
  fail "HDIUTIL_RETRY_ATTEMPTS=none exited $code after $(calls) calls, not 2 after none"
fi

if [ "$failures" -ne 0 ]; then
  echo "check-dmg_test: $failures failures" >&2
  exit 1
fi
echo "check-dmg_test: all cases pass"
