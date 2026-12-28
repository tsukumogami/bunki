#!/usr/bin/env bash
# Tests hdiutil-retry.sh, and check-dmg.sh's attach and detach through it,
# against a stand-in hdiutil and a stand-in df put first on PATH, so it runs
# on Linux with no disk image. Each stand-in logs its call and exits with the
# next code queued for it (one code per line in <state>/<subcommand>.codes,
# or df.codes), or 0 once the queue is empty. Exit 16 is what hdiutil returns
# for a busy image. A failing stand-in says why on stderr.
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
if [ "$code" -ne 0 ]; then
  echo "hdiutil: $sub failed - stand-in reason" >&2
elif [ "$sub" = info ]; then
  echo "stand-in hdiutil info"
elif [ "$sub" = detach ]; then
  echo '"disk4" ejected.'
fi
exit "$code"
EOF
cat > "$work/bin/df" << 'EOF'
#!/usr/bin/env bash
set -euo pipefail
echo "df $*" >> "$FAKE_HDIUTIL_STATE/calls"
queue="$FAKE_HDIUTIL_STATE/df.codes"
code=0
if [ -s "$queue" ]; then
  code=$(head -n 1 "$queue")
  tail -n +2 "$queue" > "$queue.next"
  mv "$queue.next" "$queue"
fi
if [ "$code" -ne 0 ]; then
  echo "df: stand-in reason" >&2
else
  echo "stand-in df"
fi
exit "$code"
EOF
chmod +x "$work/bin/hdiutil" "$work/bin/df"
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
# How often the stand-ins were called: for one subcommand (or df), or in all.
calls() {
  grep -c "^${1:-}" "$FAKE_HDIUTIL_STATE/calls" || true
}
# What a failure for good must leave in $work/err: hdiutil's own words for the
# subcommand, then what hdiutil info and df said, each of them once.
expect_reason() {
  local sub=$1 what=$2 line
  if ! grep -qx "hdiutil: $sub failed - stand-in reason" "$work/err"; then
    fail "$what: hdiutil's own message isn't in the log"
    cat "$work/err" >&2
  fi
  for line in "stand-in hdiutil info" "stand-in df"; do
    if [ "$(grep -cx "$line" "$work/err" || true)" -ne 1 ]; then
      fail "$what: the log doesn't hold '$line' once"
      cat "$work/err" >&2
    fi
  done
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
if [ "$(calls attach)" -ne 1 ]; then
  fail "a failed attach (exit 1) was tried $(calls attach) times, not once"
fi
expect_reason attach "check-dmg.sh on a failed attach"

# check-dmg.sh when the detach fails for good and the forced one after it
# works: the log says why the first one failed.
reset detach-fails
queue detach 1
out=$("$scripts/check-dmg.sh" "$work/fake.dmg" arm64 0000000 2> "$work/err") || true
expect_reason detach "check-dmg.sh on a failed detach"
if grep -q 'still attached' "$work/err" || [ "$(calls detach)" -ne 2 ]; then
  fail "check-dmg.sh after one failed detach didn't force the image off with a second one"
  cat "$work/err" >&2
fi
if [ -n "$out" ]; then
  fail "check-dmg.sh let hdiutil's output through to its own stdout: $out"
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
if ! "$scripts/hdiutil-retry.sh" detach /some/mount > /dev/null 2> "$work/err"; then
  fail "hdiutil-retry.sh failed a detach that was busy twice, then succeeded"
  cat "$work/err" >&2
fi
if [ "$(calls)" -ne 3 ]; then
  fail "a detach busy twice was tried $(calls) times, not 3"
fi

# A caller reading hdiutil's output gets that alone, also after a busy try.
reset busy-info
queue info 16
out=$("$scripts/hdiutil-retry.sh" info 2> "$work/err") || fail "hdiutil-retry.sh info failed after one busy try"
if [ "$out" != "stand-in hdiutil info" ]; then
  fail "hdiutil-retry.sh info after a busy try printed '$out', not hdiutil's output alone"
fi

# Busy on every try: the tries stop at the bound and the failure names the
# command, the exit code and the tries.
reset busy-always
queue create 16 16 16 16 16 16
code=0
HDIUTIL_RETRY_ATTEMPTS=3 "$scripts/hdiutil-retry.sh" create /some/broken.dmg 2> "$work/err" || code=$?
if [ "$code" -ne 16 ]; then
  fail "hdiutil-retry.sh exited $code, not 16, on an image busy on every try"
fi
if [ "$(calls create)" -ne 3 ]; then
  fail "HDIUTIL_RETRY_ATTEMPTS=3 tried a busy create $(calls create) times, not 3"
fi
expect_reason create "a create busy on every try"
if ! grep -q 'hdiutil create /some/broken.dmg failed with exit 16 after 3 tries' "$work/err"; then
  fail "a create busy on every try didn't name the command, exit 16 and the 3 tries"
  cat "$work/err" >&2
fi

# Any other failure isn't retried.
reset other-failure
queue attach 1 0
code=0
"$scripts/hdiutil-retry.sh" attach /some/image.dmg 2> "$work/err" || code=$?
if [ "$code" -ne 1 ] || [ "$(calls attach)" -ne 1 ]; then
  fail "an attach failing with exit 1 exited $code after $(calls attach) tries, not 1 after 1"
fi
if ! grep -q 'hdiutil attach /some/image.dmg failed with exit 1$' "$work/err"; then
  fail "an attach failing with exit 1 didn't name the command and its exit code"
  cat "$work/err" >&2
fi

# A failure for good says why on stderr, and stdout stays hdiutil's alone.
reset says-why
queue convert 1
code=0
out=$("$scripts/hdiutil-retry.sh" convert /some/image.dmg 2> "$work/err") || code=$?
expect_reason convert "a convert failing with exit 1"
if [ "$code" -ne 1 ] || [ "$(calls convert)" -ne 1 ]; then
  fail "a convert failing with exit 1 exited $code after $(calls convert) tries, not 1 after 1"
fi
if [ -n "$out" ]; then
  fail "a convert failing with exit 1 printed '$out' to stdout, where a caller reads hdiutil's output"
fi

# hdiutil info and df failing as well don't change the exit code, and each
# says so.
reset all-fail
queue convert 3
queue info 5
queue df 6
code=0
"$scripts/hdiutil-retry.sh" convert /some/image.dmg 2> "$work/err" || code=$?
if [ "$code" -ne 3 ]; then
  fail "a convert failing with exit 3 exited $code when hdiutil info and df failed too"
fi
for line in 'hdiutil: convert failed - stand-in reason' 'hdiutil: info failed - stand-in reason' 'df: stand-in reason' \
  'hdiutil-retry: hdiutil info failed with exit 5' 'hdiutil-retry: df -h failed with exit 6'; do
  if ! grep -qxF "$line" "$work/err"; then
    fail "with hdiutil info and df failing too, the log doesn't hold '$line'"
    cat "$work/err" >&2
  fi
done

# -quiet closes hdiutil's stderr, so it's refused before hdiutil runs.
reset quiet
queue create 1
code=0
"$scripts/hdiutil-retry.sh" create -quiet /some/broken.dmg 2> "$work/err" || code=$?
if [ "$code" -ne 2 ] || [ "$(calls)" -ne 0 ]; then
  fail "a create with -quiet exited $code after $(calls) calls, not 2 after none, so a failure would leave hdiutil's own message out of the log"
  cat "$work/err" >&2
fi

# A caller that passes -quiet would only fail in the macOS job, so this looks
# for one here, line by line, in check-dmg.sh and the workflows, the only
# places that call hdiutil-retry.sh.
if grep -nE 'hdiutil(-retry\.sh"?)? [a-z]+ .*-quiet' "$scripts"/check-dmg.sh "$scripts"/../../.github/workflows/*.yml >&2; then
  fail "a command above passes hdiutil -quiet, which leaves hdiutil's own message out of the log"
fi

# With no bound set, a busy image gets five tries.
reset default-bound
queue detach 16 16 16 16 16 16
code=0
"$scripts/hdiutil-retry.sh" detach /some/mount 2> "$work/err" || code=$?
if [ "$code" -ne 16 ] || [ "$(calls detach)" -ne 5 ]; then
  fail "a detach that stayed busy exited $code after $(calls detach) tries, not 16 after 5"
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
