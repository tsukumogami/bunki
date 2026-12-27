#!/usr/bin/env bash
# pass and fail below always return 0, so `test && pass || fail` is safe.
# shellcheck disable=SC2015
#
# Tests packaging/repeat-on-outage.sh with a stand-in command that ends as the
# case says, try by try, and a stand-in sleep that records each pause instead
# of waiting. It needs no network.
#
# Usage: repeat-on-outage_test.sh
set -euo pipefail

repo=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/repeat-test.XXXXXX")
trap 'rm -rf "$work"' EXIT
failures=0

pass() {
  echo "ok: $*"
}

fail() {
  echo "FAIL: $*" >&2
  failures=$((failures + 1))
}

mkdir "$work/bin"
cat > "$work/bin/sleep" << 'EOF'
#!/bin/sh
echo "$*" >> "$CASE/pauses"
EOF
# Takes the next line of $CASE/endings: a status, and the message of a failed
# download when there is one.
cat > "$work/bin/command" << 'EOF'
#!/bin/sh
echo "$*" >> "$CASE/calls"
try=$(($(wc -l < "$CASE/calls")))
read -r status message << END
$(sed -n "${try}p" "$CASE/endings")
END
echo "output of try $try"
echo "FAIL: errors of try $try" >&2
[ -z "$message" ] || echo "test: failed download: $message"
exit "$status"
EOF
chmod +x "$work/bin/sleep" "$work/bin/command"

# check <what> <status> <tries> <pauses> <ending>...: with those endings, one
# for each try, the script ends with that status after that many tries and
# those pauses.
check() {
  local what=$1 want=$2 tries=$3 pauses=$4 got=0
  shift 4
  echo "== $what"
  export CASE="$work/case"
  rm -rf "$work/case"
  mkdir "$work/case"
  : > "$CASE/calls"
  : > "$CASE/pauses"
  printf '%s\n' "$@" > "$CASE/endings"
  PATH="$work/bin:$PATH" "$repo/packaging/repeat-on-outage.sh" "$work/bin/command" one "two three" > "$CASE/output" 2>&1 || got=$?
  [ "$got" -eq "$want" ] && pass "it ends with status $want" || fail "it ends with status $got, not $want"
  [ "$(grep -cx 'one two three' "$CASE/calls")" -eq "$tries" ] && [ "$(wc -l < "$CASE/calls")" -eq "$tries" ] && pass "the command ran $tries time(s)" || { fail "the command didn't run $tries time(s):"; cat "$CASE/calls" >&2; }
  [ "$(tr '\n' ' ' < "$CASE/pauses")" = "$pauses" ] && pass "the pauses are right: ${pauses:-none}" || fail "the pauses are '$(tr '\n' ' ' < "$CASE/pauses")', not '$pauses'"
}

# shows <line>: the output holds that line, whole.
shows() {
  grep -xF -- "$1" "$work/case/output" > /dev/null && pass "it prints: $1" || { fail "it doesn't print: $1"; cat "$work/case/output" >&2; }
}

# annotations <count>
annotations() {
  [ "$(grep -c '^::' "$work/case/output" || true)" -eq "$1" ] && pass "$1 annotation(s)" || { fail "not $1 annotation(s)"; cat "$work/case/output" >&2; }
}

check "a command that passes" 0 1 "" "0"
annotations 0
shows "output of try 1"

check "a command that fails" 1 1 "" "1"
annotations 0
shows "FAIL: errors of try 1"

check "a failure beside a failed download" 1 1 "" "1 couldn't download koto."
annotations 0

check "a status the command keeps for itself" 2 1 "" "2"

check "an outage that ends during the first pause" 0 2 "30 " "75 couldn't download koto (curl: (22) 503)" "0"
annotations 1
shows "::warning title=A download failed in try 1 of 3::couldn't download koto (curl: (22) 503) Running it all again in 30 seconds."
shows "output of try 1"
shows "output of try 2"

check "an outage that ends during the second pause" 0 3 "30 60 " "75 couldn't download koto." "75 couldn't download 100% of niwa." "0"
annotations 2
shows "::warning title=A download failed in try 2 of 3::couldn't download 100%25 of niwa. Running it all again in 60 seconds."

check "an outage that never ends" 1 3 "30 60 " "75 couldn't download koto." "75 couldn't download koto." "75 couldn't download niwa."
annotations 3
shows "::error title=A download failed in all 3 tries::couldn't download niwa."

check "a fault that shows once the download works" 1 2 "30 " "75 couldn't download koto." "1"
annotations 1
shows "FAIL: errors of try 2"

check "status 75 with no download named" 1 1 "" "75"
annotations 1

echo "== no command"
status=0
"$repo/packaging/repeat-on-outage.sh" > "$work/usage" 2>&1 || status=$?
[ "$status" -eq 2 ] && pass "it's refused" || fail "it ends with status $status, not 2"

if [ "$failures" -ne 0 ]; then
  echo "repeat-on-outage_test: $failures check(s) failed" >&2
  exit 1
fi
echo "repeat-on-outage_test: every check passed"
