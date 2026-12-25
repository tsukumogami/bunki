#!/usr/bin/env bash
# Checks read-published-release.sh against a stand-in for gh:
#
# - each of the two reads is tried again, and a later try that's answered
#   counts;
# - a read no try gets answered, or that hangs, fails saying GitHub couldn't
#   be read, after a set number of tries;
# - a release or a README GitHub answers is missing is not that: one try, no
#   failure, and the file left out for test-published-install.sh to name.
#
# The check itself refuses to run outside GitHub Actions. What it does with a
# folder that lacks a file is tried here with a PATH that has no gh, before
# anything it would install.
#
# Usage: read-published-release_test.sh
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/read-published-release.XXXXXX")
trap 'rm -rf "$work"' EXIT
status=0

fail() {
  echo "read-published-release_test: $case_name: $*" >&2
  status=1
}

# The stand-in answers each read from a list of outcomes, one per try: ok,
# error, hang or missing. The last one stands for every try after it.
mkdir "$work/bin"
cat > "$work/bin/gh" << 'EOF'
#!/usr/bin/env bash
set -euo pipefail
case "$*" in
  *releases/latest*) what=release answer=v1.2.3 ;;
  *"contents/README.md?ref=refs/tags/v1.2.3"*) what=readme answer="the README" ;;
  *) echo "the stand-in gh doesn't answer: $*" >&2; exit 64 ;;
esac
echo "$what" >> "$STORE/calls"
read -r -a outcomes < "$STORE/$what"
try=$(grep -c "^$what\$" "$STORE/calls")
[ "$try" -le "${#outcomes[@]}" ] || try=${#outcomes[@]}
case ${outcomes[$((try - 1))]} in
  ok) echo "$answer" ;;
  error) echo "partial"; echo "gh: Server Error (HTTP 502)" >&2; exit 1 ;;
  missing) echo '{"message":"Not Found"}'; echo "gh: Not Found (HTTP 404)" >&2; exit 1 ;;
  hang) exec sleep 60 ;;
esac
EOF
chmod +x "$work/bin/gh"

# reads <what> <release's outcomes> <README's outcomes>
reads() {
  case_name=$1
  export STORE="$work/store"
  rm -rf "$STORE" "$work/folder"
  mkdir "$STORE"
  echo "$2" > "$STORE/release"
  echo "$3" > "$STORE/readme"
  : > "$STORE/calls"
  : > "$STORE/summary"
  code=0
  env PATH="$work/bin:$PATH" GH_TOKEN=not-real GITHUB_REPOSITORY=example/repo GITHUB_STEP_SUMMARY="$STORE/summary" \
    READ_GITHUB_WAITS="0 0 0" READ_GITHUB_LIMIT=1 "$here/read-published-release.sh" "$work/folder" > "$work/out" 2>&1 || code=$?
}
ends() { [ "$code" -eq "$1" ] || fail "it exited $code, not $1: $(cat "$work/out")"; }
tried() {
  local got
  got="$(grep -c '^release$' "$STORE/calls" || true) $(grep -c '^readme$' "$STORE/calls" || true)"
  [ "$got" = "$1" ] || fail "it tried the two reads $got times, not $1"
}
holds() { [ "$(cat "$work/folder/$1" 2> /dev/null)" = "$2" ] || fail "$1 isn't '$2'"; }
lacks() { [ ! -e "$work/folder/$1" ] || fail "$1 is there"; }
unreadable() {
  ends 1
  grep -q "^::error::GitHub couldn't be read: " "$work/out" || fail "it doesn't say GitHub couldn't be read"
  grep -q "GitHub couldn't be read" "$STORE/summary" || fail "the summary doesn't say it"
  lacks tag
}
readable() {
  ends 0
  ! grep -q '^::error::' "$work/out" || fail "it reports an error"
  [ ! -s "$STORE/summary" ] || fail "it writes a summary"
}

reads "both answered" ok ok
readable
tried "1 1"
holds tag v1.2.3
holds README.md "the README"

reads "both answered on a later try" "error error ok" "error error error ok"
readable
tried "3 4"
holds tag v1.2.3
holds README.md "the README"

reads "the release never read" error ok
unreadable
tried "4 0"

reads "the README never read" ok error
unreadable
tried "1 4"

reads "a read that hangs once" "hang ok" ok
readable
tried "2 1"
holds tag v1.2.3

reads "a release that isn't there" missing ok
readable
tried "1 0"
lacks tag

reads "a README that isn't there" ok missing
readable
tried "1 1"
holds tag v1.2.3
lacks README.md

# checks <what it must say> <folder>: the install check stops before it
# installs, naming what's missing.
checks() {
  mkdir -p "$work/temp"
  : > "$work/summary"
  code=0
  env GITHUB_ACTIONS=true GH_TOKEN=not-real GITHUB_REPOSITORY=example/repo GITHUB_STEP_SUMMARY="$work/summary" \
    RUNNER_TEMP="$work/temp" "$here/test-published-install.sh" "$2" > "$work/out" 2>&1 || code=$?
  ends 1
  grep -Fq "$1" "$work/out" || fail "it doesn't say '$1': $(cat "$work/out")"
  ! grep -q "couldn't be read" "$work/out" "$work/summary" || fail "it says GitHub couldn't be read"
}
mkdir "$work/none" "$work/no-readme"
echo v1.2.3 > "$work/no-readme/tag"
case_name="the check with no release"
checks "GitHub has no published release" "$work/none"
case_name="the check with no README"
checks "there's no README at v1.2.3" "$work/no-readme"

[ "$status" -ne 0 ] || echo "read-published-release_test: every check passed"
exit "$status"
