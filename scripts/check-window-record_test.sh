#!/usr/bin/env bash
# check-window-record_test.sh - tests for check-window-record.sh
# Runs the check in scratch folders, each with a list and a record of its own,
# with a stand-in gh that reads releases from files and a stand-in date that
# gives a fixed time. Nothing here reaches the network or starts a session.
#
# Usage: bash scripts/check-window-record_test.sh (from anywhere)
# Needs: jq, which the stand-in gh runs the check's own filter with; git.
set -u

here=$(cd "$(dirname "$0")" && pwd)
script="$here/check-window-record.sh"
check=$script
bash=$(command -v bash)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
failures=0
pass() { echo "PASS: $1"; }
fail() { echo "FAIL: $1"; failures=$((failures + 1)); }

for program in jq git; do
  if ! command -v "$program" >/dev/null; then
    echo "check-window-record_test: $program is required" >&2
    exit 2
  fi
done

# The stand-in gh answers one read, a repository's releases, from
# <data>/<owner>_<name>.json, through the filter the check passes. With no such
# file it fails as gh does.
mkdir "$work/bin" "$work/data"
cat >"$work/bin/gh" <<'EOF'
#!/usr/bin/env bash
if [ "$#" -ne 4 ] || [ "$1" != api ] || [ "$3" != --jq ]; then
  echo "the stand-in gh was run another way: $*" >&2
  exit 64
fi
repo=${2#repos/}
repo=${repo%"/releases?per_page=100"}
file=$GH_DATA/${repo/\//_}.json
if [ ! -f "$file" ]; then
  echo "gh: Not Found (HTTP 404)" >&2
  exit 1
fi
exec jq -r "$4" "$file"
EOF
# The stand-in date answers one call, the time now, from <data>/now, so a record
# can be a minute past the limit whatever the time is.
cat >"$work/bin/date" <<'EOF'
#!/usr/bin/env bash
if [ "$*" != "-u +%Y-%m-%dT%H:%M:%SZ" ]; then
  echo "the stand-in date was run another way: $*" >&2
  exit 64
fi
printf '%s\n' "$(<"$GH_DATA/now")"
EOF
chmod +x "$work/bin/gh" "$work/bin/date"
path="$work/bin:$PATH"

# now <time>: what the check takes the time to be.
now() {
  echo "$1" >"$work/data/now"
}
now 2026-12-22T09:30:00Z

# commit <dir> <message>: commit what's in its docs folder; prints the commit.
commit() {
  git -C "$1" add -A docs
  git -C "$1" -c user.name=test -c user.email=test@example.com \
    -c commit.gpgsign=false -c core.hooksPath=/dev/null commit -q -m "$2"
  git -C "$1" rev-parse HEAD
}
# The folder the cases are made in is a clone with one commit, the one released
# when a case names none.
git init -q "$work"
mkdir "$work/docs"
echo "Nothing to see." >"$work/docs/README.md"
head=$(commit "$work" first)

# releases <owner/repo> <tag>[=draft|=prerelease]...: what gh lists for it, in
# the order given.
releases() {
  local file="$work/data/${1/\//_}.json" entry
  shift
  for entry in "$@"; do
    jq -n --arg tag "${entry%%=*}" --arg kind "${entry#*=}" \
      '{tag_name: $tag, draft: ($kind == "draft"), prerelease: ($kind == "prerelease")}'
  done | jq -s . >"$file"
}
# current: every tool's newest release is the one the good record names.
current() {
  releases tsukumogami/niwa v0.72.3 v0.72.2
  releases tsukumogami/koto v0.57.0
  releases tsukumogami/shirabe v0.78.0
  releases anthropics/claude-code v2.1.300
}
current

# fresh: a new folder with a list of four entries, two of them with a hand
# step, and a record that covers it; prints the folder.
fresh() {
  local d
  d=$(mktemp -d "$work/case.XXXXXX")
  mkdir "$d/docs"
  cat >"$d/docs/window-list.md" <<'EOF'
# The list

## Acting on a session

### send-a-message

Send it.

- test: `a_test.go` "TestSend" 0123456789ab
- hand: Send one. Passes when it's answered.

### read-a-reason

Read it.

- test: `a_test.go` "TestReason" 0123456789ab

### remove-a-session

Remove it.

- hand: Remove one. Passes when it's gone,
  and stays gone.

### looks-right

It looks right.

- eye: Only a person can tell.
EOF
  cat >"$d/docs/window-hand-run.md" <<'EOF'
# The window's hand run

Written by scripts/hand-run.sh.

- date: 2026-12-20T09:30:00Z
- bunki commit: 0123456789abcdef0123456789abcdef01234567
- niwa: 0.72.3
- koto: 0.57.0
- shirabe: 0.78.0
- claude code: 2.1.300
- bunki: 0.12.0
- removal: removed

## Commands

Every niwa command of the run, with a placeholder for each folder and session.

- `niwa --version`
- `niwa authority check --json --session <session id> -C <folder>`
- `niwa dispatch --detach --keep-alive=false --environment - --name <session name> -- <first prompt>`
- `niwa retask --json -- <session id> RUN 1`

## Results

- send-a-message: pass
- remove-a-session: pass
EOF
  echo "$d"
}

# edit <dir> <sed expression>: change the record.
edit() {
  sed "$2" "$1/docs/window-hand-run.md" >"$1/edited" &&
    mv "$1/edited" "$1/docs/window-hand-run.md"
}
# add <dir> <line>...: put lines at the end of the record.
add() {
  local d=$1
  shift
  printf '%s\n' "$@" >>"$d/docs/window-hand-run.md"
}

# expect <label> <want exit> <want output pattern> <dir> [args...]: the output
# is left in $out.
out=""
expect() {
  local label=$1 want=$2 pattern=$3 d=$4 got
  shift 4
  out=$(cd "$d" && PATH="$path" GH_DATA="$work/data" "$bash" "$check" "$@" 2>&1)
  got=$?
  if [ "$got" -ne "$want" ]; then
    fail "$label: exit $got, want $want; output: $out"
  elif ! PATH="$PATH" grep -qE -- "$pattern" <<<"$out"; then
    fail "$label: output does not match /$pattern/: $out"
  else
    pass "$label"
  fi
}
# lacks <label> <pattern>: the last output has no such line.
lacks() {
  if grep -qE -- "$2" <<<"$out"; then
    fail "$1: output matches /$2/: $out"
  else
    pass "$1"
  fi
}

covers='^check-window-record: the hand part covers '

# What stops a release today. A change to the table is a change of rule, and
# this makes it one on purpose.
rows=$(sed -n "/^policy='/,/^'/p" "$script" | sed -n 's/^\([^|]*\)|.*|/\1: /p')
if [ "$rows" = "niwa: warn
koto: warn
shirabe: warn
claude code: stop
bunki: stop" ]; then
  pass "claude code and bunki stop a release, and the other three warn"
else
  fail "the table's rows are $rows"
fi
if grep -qx 'max_age_days=7' "$script"; then
  pass "the age limit is 7 days"
else
  fail "the age limit isn't 7"
fi

# The version of bunki.
d=$(fresh)
expect "a whole record of this version" 0 "${covers}0\.12\.0$" "$d" 0.12.0
lacks "an entry with only an eye line or a test is asked for nothing" 'looks-right|read-a-reason'
lacks "nothing is behind, and nothing warns" 'warning'
made=0123456789abcdef0123456789abcdef01234567
expect "the record's commit beside the one released" 0 "it was done on commit $made, and the commit being released is $head$" "$d" 0.12.0
expect "a patch release" 0 "${covers}0\.12\.1$" "$d" 0.12.1
expect "the next minor release" 1 "bunki: the hand part was done on 0\.12\.0 and this release is 0\.13\.0\. .*scripts/hand-run\.sh 0\.13\.0" "$d" 0.13.0
expect "a prerelease of the next minor" 1 "bunki: .* 0\.12\.0 and this release is 0\.13\.0-rc\.1\." "$d" 0.13.0-rc.1
expect "the next major release" 1 "bunki: .* this release is 1\.0\.0\." "$d" 1.0.0
expect "a release older than the record" 0 "$covers" "$d" 0.11.4
edit "$d" 's/^- bunki: .*/- bunki: 0.13.0-rc.1/'
expect "a prerelease's record covers its release" 0 "$covers" "$d" 0.13.0

# The record and the list.
d=$(fresh)
rm "$d/docs/window-hand-run.md"
expect "no record" 1 "no docs/window-hand-run\.md: .*scripts/hand-run\.sh 0\.12\.0" "$d" 0.12.0
d=$(fresh)
rm "$d/docs/window-list.md"
expect "no list" 1 "no docs/window-list\.md, .*\. Bring the file back, or release a commit that has it\.$" "$d" 0.12.0
d=$(fresh)
grep -v '^- hand:' "$d/docs/window-list.md" >"$d/edited"
mv "$d/edited" "$d/docs/window-list.md"
expect "a list with no hand step" 1 'gives no entry a "hand:" line, .*\. Put back the "- hand:" lines it had\.$' "$d" 0.12.0

# The keys.
for key in "date" "bunki commit" niwa koto shirabe "claude code" bunki removal; do
  d=$(fresh)
  edit "$d" "/^- $key: /d"
  expect "no \"$key\" line" 1 "has no \"$key\" line\. Run scripts/hand-run\.sh" "$d" 0.12.0
  d=$(fresh)
  edit "$d" "s/^- $key: .*/&%&/"
  tr '%' '\n' <"$d/docs/window-hand-run.md" >"$d/edited"
  mv "$d/edited" "$d/docs/window-hand-run.md"
  expect "\"$key\" twice" 1 ":[0-9]+: \"$key\" is there twice" "$d" 0.12.0
  d=$(fresh)
  edit "$d" "s/^- $key: .*/- $key: soon/"
  expect "\"$key\" in another form" 1 ":[0-9]+: \"$key\" isn't in its form: soon\." "$d" 0.12.0
done
d=$(fresh)
edit "$d" 's/^- niwa: .*/- niwa: 0.72.3-rc.1/'
expect "a tool's prerelease" 1 "\"niwa\" isn't in its form" "$d" 0.12.0
for bad in 2026-12-20 2026-13-20T09:30:00Z 2026-12-20T24:00:00Z 2026-12-20T09:30Z 2026-12-20T09:30:00 2026-12-20T09:30:00+00:00; do
  d=$(fresh)
  edit "$d" "s/^- date: .*/- date: $bad/"
  expect "the date $bad" 1 "\"date\" isn't in its form" "$d" 0.12.0
done
d=$(fresh)
edit "$d" 's/^- koto: .*/&%- niwo: 1.2.3/'
tr '%' '\n' <"$d/docs/window-hand-run.md" >"$d/edited"
mv "$d/edited" "$d/docs/window-hand-run.md"
expect "a key the record doesn't have" 1 "niwo is no key of the record\. Take the line out, or run scripts/hand-run\.sh" "$d" 0.12.0

# The removal of the run's own session. Anything but a plain "removed" is
# printed, and stops nothing.
# removal <text>: a fresh folder whose record says that of it; prints the folder.
removal() {
  local d
  d=$(fresh)
  edit "$d" "s|^- removal: .*|- removal: $1|"
  echo "$d"
}
left='not removed, session throwaway_dont_approve_handrun_0123abcd'
d=$(removal removed)
expect "a session that was removed" 0 "$covers" "$d" 0.12.0
lacks "nothing is said of its removal" 'the removal of its own session'
for said in \
  "removed (bunki's list still holds the session niwa removed)" \
  "$left (removal-gate, instance-in-use)" \
  "$left (cleanup-incomplete)" \
  "$left (the removal didn't finish in the time kept for it)" \
  "not removed, session throwaway-dont-approve-handrun-0123abcd (instance-in-use)" \
  "not removed, session bunki-release-check-0123abcd (instance-in-use)" \
  "not removed, session bunki_release_check_0123abcd (instance-in-use)"; do
  d=$(removal "$said")
  form=${said//(/\\(}
  expect "a pass prints $said" 0 "the removal of its own session, which stops nothing: ${form//)/\\)}$" "$d" 0.12.0
  if grep -qE "$covers" <<<"$out"; then
    pass "the record still covers the release"
  else
    fail "the record doesn't cover the release: $out"
  fi
done
for bad in \
  "not removed" \
  "$left" \
  "$left ()" \
  "$left (instance-in-use) and more" \
  "$left (the folder /home/someone/work)" \
  "$left (removal-gate: a question is open)" \
  "not removed (instance-in-use)" \
  "not removed, session my-work (instance-in-use)" \
  "$left-9f (instance-in-use)" \
  "$left-4e870084 (instance-in-use)" \
  "${left}_more (instance-in-use)" \
  "${left}e (instance-in-use)" \
  "${left%d} (instance-in-use)" \
  "not removed, session throwaway_dont_approve_0123abcd (instance-in-use)" \
  "not removed, session throwaway_dont_approve_held_0123abcd (instance-in-use)" \
  "not removed, session throwaway_dont-approve_handrun_0123abcd (instance-in-use)" \
  "not removed, session throwaway_dont_approve_handrun-0123abcd (instance-in-use)" \
  "not removed, session my_throwaway_dont_approve_handrun_0123abcd (instance-in-use)" \
  "not removed, session bunki-release-check-0123abcd-9f (instance-in-use)" \
  "not removed, session bunki-release_check-0123abcd (instance-in-use)" \
  "removed ()" \
  "removed (from /home/someone/work)" \
  "removed, session throwaway_dont_approve_handrun_0123abcd" \
  "removed (session 01234567-89ab-cdef-0123-456789abcdef)" \
  "$left (session 01234567-89AB-CDEF-0123-456789ABCDEF)" \
  "Removed"; do
  d=$(removal "$bad")
  expect "the removal $bad" 1 "\"removal\" isn't in its form: .*Run scripts/hand-run\.sh 0\.12\.0 again" "$d" 0.12.0
done

# Text a shell would run is refused, printed quoted, and never run: each of
# these would leave a file named ran.
# shellcheck disable=SC2016 # nothing here may expand, now or in the check
for bad in '$(touch ran)' '`touch ran`' '0.72.3; touch ran' 'a[$(touch ran)]' '%s%n' $'0.72.3\033[2K'; do
  for key in "date" "bunki commit" niwa bunki removal; do
    d=$(fresh)
    edit "$d" "/^- $key: /d"
    { printf -- '- %s: %s\n' "$key" "$bad"; cat "$d/docs/window-hand-run.md"; } >"$d/edited"
    mv "$d/edited" "$d/docs/window-hand-run.md"
    expect "\"$key\" holding $(printf %q "$bad")" 1 "\"$key\" isn't in its form: " "$d" 0.12.0
    [[ "$out" == *"isn't in its form: $(printf %q "$bad"). Run"* ]] || fail "\"$key\" holding $(printf %q "$bad") isn't printed quoted: $out"
    [ ! -e "$d/ran" ] || fail "\"$key\" holding $(printf %q "$bad") was run"
  done
  d=$(fresh)
  add "$d" "- $bad: pass"
  expect "a result named $(printf %q "$bad")" 1 "this isn't a result, " "$d" 0.12.0
  [ ! -e "$d/ran" ] || fail "a result named $(printf %q "$bad") was run"
done

# Claude Code a minor version behind is refused, and the reason names it, both
# versions and the command to run.
claude=anthropics/claude-code
d=$(fresh)
releases $claude v2.2.0
expect "claude code a minor version behind" 1 "claude code: the hand part was done on 2\.1\.300 and 2\.2\.0 is out\. .*scripts/hand-run\.sh 0\.12\.0 with claude code 2\.2\.0 installed" "$d" 0.12.0
if [ "$(wc -l <<<"$out")" -eq 1 ]; then
  pass "claude code is the one reason given"
else
  fail "claude code behind gives other reasons too: $out"
fi
releases $claude v2.1.309
expect "claude code a patch behind" 0 "$covers" "$d" 0.12.0
lacks "a patch isn't worth a warning" 'warning'
current

# Each of the other three behind, or unread, is a warning that names it and both
# versions, asks for no new run and holds nothing up.
warns() {
  local tool=$1 repo=$2 had=$3 newer=$4
  releases "$repo" "v$newer"
  d=$(fresh)
  expect "$tool a minor version behind" 0 "warning: $tool: the hand part was done on ${had//./\\.} and ${newer//./\\.} is out$" "$d" 0.12.0
  if [ "$(grep -c 'warning: ' <<<"$out")" -eq 1 ] && grep -qE "$covers" <<<"$out"; then
    pass "$tool is the one warning, and the record covers the release"
  else
    fail "$tool behind gives something else: $out"
  fi
  lacks "$tool behind asks for no new run" 'hand-run\.sh'
  rm "$work/data/${repo/\//_}.json"
  expect "$tool's releases unread" 0 "warning: $tool: its newest version can't be read from $repo's releases, so nothing says whether .* an old one$" "$d" 0.12.0
  releases "$repo" "v${had%.*}.$((${had##*.} + 1))"
  expect "$tool a patch behind" 0 "$covers" "$d" 0.12.0
  lacks "a patch of $tool isn't worth a warning" 'warning'
  current
}
warns niwa tsukumogami/niwa 0.72.3 0.73.0
warns koto tsukumogami/koto 0.57.0 0.58.1
warns shirabe tsukumogami/shirabe 0.78.0 1.0.0

# How versions compare.
d=$(fresh)
releases $claude v2.0.0
expect "a tool newer than its newest release" 0 "$covers" "$d" 0.12.0
releases $claude v2.10.0
edit "$d" 's/^- claude code: .*/- claude code: 2.9.0/'
expect "2.9 is behind 2.10" 1 "claude code: the hand part was done on 2\.9\.0 and 2\.10\.0 is out" "$d" 0.12.0
releases $claude v2.9.0
edit "$d" 's/^- claude code: .*/- claude code: 2.10.0/'
expect "2.10 isn't behind 2.9" 0 "$covers" "$d" 0.12.0
releases $claude v2.18446744073709551617.0
edit "$d" 's/^- claude code: .*/- claude code: 2.18446744073709551616.0/'
expect "numbers past 64 bits" 1 "claude code: the hand part was done on" "$d" 0.12.0
current

# Which release is the newest.
d=$(fresh)
releases $claude v2.3.0=draft v2.2.0=prerelease v2.2.0-rc.1 2.2.0 nightly v2.1.300
expect "drafts, prereleases and other tags are passed over" 0 "$covers" "$d" 0.12.0
releases $claude v2.1.304 v2.2.0 v2.0.9
expect "the highest version counts, not the latest published" 1 "claude code: .* and 2\.2\.0 is out" "$d" 0.12.0
releases $claude v2.3.0=draft nightly
expect "no plain release" 1 "claude code: its newest version can't be read from $claude's releases" "$d" 0.12.0
rm "$work/data/anthropics_claude-code.json"
expect "gh fails" 1 "claude code: its newest version can't be read from $claude's releases, .*\. Try again once gh can list them\.$" "$d" 0.12.0
current

# The record's age, to the second. The two times lie across the end of a year,
# and of a February without and with a 29th.
while read -r week late ran; do
  d=$(fresh)
  edit "$d" "s/^- date: .*/- date: $ran/"
  now "$week"
  expect "7 days old, from $ran" 0 "$covers" "$d" 0.12.0
  now "$late"
  expect "7 days and a minute old, from $ran" 1 "the hand part was done at $ran, more than 7 days ago, .*scripts/hand-run\.sh 0\.12\.0" "$d" 0.12.0
done <<'EOF'
2027-01-02T09:30:00Z 2027-01-02T09:31:00Z 2026-12-26T09:30:00Z
2027-03-04T23:59:30Z 2027-03-05T00:00:30Z 2027-02-25T23:59:30Z
2028-03-04T23:59:30Z 2028-03-05T00:00:30Z 2028-02-26T23:59:30Z
EOF
# A record that names its session as runs did before the name changed is good for
# as long as any other.
for name in bunki-release-check-0123abcd bunki_release_check_0123abcd; do
  d=$(removal "not removed, session $name (instance-in-use)")
  edit "$d" 's/^- date: .*/- date: 2026-12-26T09:30:00Z/'
  now 2027-01-02T09:30:00Z
  expect "7 days old, with $name" 0 "$covers" "$d" 0.12.0
  now 2027-01-02T09:31:00Z
  expect "7 days and a minute old, with $name" 1 "more than 7 days ago" "$d" 0.12.0
done
d=$(fresh)
now 2026-12-20T09:25:00Z
expect "a record 5 minutes ahead of the clock" 0 "$covers" "$d" 0.12.0
now 2026-12-20T09:24:59Z
expect "a record further ahead" 1 "done at 2026-12-20T09:30:00Z, and it's 2026-12-20T09:24:59Z now: a record dated ahead would pass for longer than 7 days\. .*scripts/hand-run\.sh" "$d" 0.12.0
now 2026-12-22T09:30:00Z

# Every reason is printed, not only the first.
d=$(fresh)
releases $claude v2.2.0
edit "$d" '/^- remove-a-session: /d'
expect "several reasons: the tool" 1 "claude code: .* 2\.2\.0 is out" "$d" 0.13.0
if [[ "$out" == *"bunki: the hand part"* && "$out" == *"remove-a-session has a hand step"* ]]; then
  pass "several reasons: the version and the missing result"
else
  fail "several reasons: one is missing: $out"
fi
current

# The results.
d=$(fresh)
edit "$d" '/^- remove-a-session: /d'
expect "a hand step with no result" 1 "remove-a-session has a hand step in docs/window-list\.md and no result .*scripts/hand-run\.sh 0\.12\.0" "$d" 0.12.0
d=$(fresh)
add "$d" "- read-a-reason: pass"
expect "a result for an entry with no hand step" 1 "read-a-reason has a result, and docs/window-list\.md gives it no hand step" "$d" 0.12.0
d=$(fresh)
add "$d" "- send-a-message: pass"
expect "two results for one entry" 1 "send-a-message has two results" "$d" 0.12.0
d=$(fresh)
edit "$d" 's/^- remove-a-session: pass/- remove-a-session: skipped/'
expect "an outcome that's neither" 1 "this isn't a result, " "$d" 0.12.0
d=$(fresh)
edit "$d" 's/^- remove-a-session: pass/- remove-a-session: fail/'
expect "a failure that doesn't say what was missing" 1 "this isn't a result, " "$d" 0.12.0
d=$(fresh)
add "$d" "All of it went well."
expect "other text among the results" 1 "only results and waivers stand under" "$d" 0.12.0

# failing: a fresh folder whose second result failed; prints the folder.
failing() {
  local d
  d=$(fresh)
  edit "$d" 's/^- remove-a-session: pass/- remove-a-session: fail (it was still listed)/'
  echo "$d"
}
waiver=(
  "  - waived for bunki: 0.12.0"
  "  - fails: the session is still listed after it's removed"
  "  - means: a person sees a session that's gone until the next read"
  "  - waived by: the owner"
  "  - waived on: 2026-12-21"
)
d=$(failing)
expect "a failed step" 1 "remove-a-session failed and isn't waived" "$d" 0.12.0
add "$d" "${waiver[@]}"
expect "a failed step with a whole waiver" 0 "${covers}0\.12\.0$" "$d" 0.12.0
expect "a waiver for another version" 1 "the waiver of remove-a-session is for bunki 0\.12\.0, not 0\.12\.1" "$d" 0.12.1
for i in "${!waiver[@]}"; do
  name=${waiver[$i]#  - }
  name=${name%%:*}
  d=$(failing)
  for j in "${!waiver[@]}"; do
    [ "$i" -eq "$j" ] || add "$d" "${waiver[$j]}"
  done
  expect "a waiver with no \"$name\" line" 1 "remove-a-session failed and its waiver isn't whole: it lacks $name\. Add each as a line" "$d" 0.12.0
  d=$(failing)
  add "$d" "${waiver[@]}" "${waiver[$i]}"
  expect "a waiver with \"$name\" twice" 1 "\"$name\" is there twice under remove-a-session\. Keep one of the two\.$" "$d" 0.12.0
  d=$(failing)
  for j in "${!waiver[@]}"; do
    if [ "$i" -eq "$j" ]; then add "$d" "  - $name:  "; else add "$d" "${waiver[$j]}"; fi
  done
  expect "a waiver whose \"$name\" says nothing" 1 "\"$name\" (says nothing|isn't a .*)\. Write (it|the) " "$d" 0.12.0
done
d=$(fresh)
add "$d" "${waiver[@]}"
expect "a waiver under a step that passed" 1 "a waiver stands under a failed result, .*\. Move it there, or take it out\.$" "$d" 0.12.0
d=$(failing)
add "$d" "${waiver[@]}" "  - because: it's small"
expect "a line that's no part of a waiver" 1 "this isn't a line of a waiver: .*\. Take it out, or start it with one of these and a colon: waived for bunki, fails, means, waived by, waived on\.$" "$d" 0.12.0

# The commands the run gave niwa: every one is there, and none names a folder
# or a session, since the record is public.
d=$(fresh)
edit "$d" '/^- `niwa/d'
expect "a record with no command" 1 "lists no niwa command under \"## Commands\"\. Run scripts/hand-run\.sh 0\.12\.0 again" "$d" 0.12.0
d=$(fresh)
edit "$d" '/^## Commands$/,/^- `niwa retask/d'
expect "a record with no such section" 1 "lists no niwa command under \"## Commands\"" "$d" 0.12.0
d=$(fresh)
add "$d" "" "## Commands" "" "- \`niwa --version\`"
expect "a second section of commands" 1 ":[0-9]+: a second \"## Commands\"\. Run scripts/hand-run\.sh" "$d" 0.12.0
# shellcheck disable=SC2016 # nothing here may expand, now or in the check
for bad in \
  '`niwa authority check -C /home/someone/work`' \
  '`niwa authority check -C ~/work`' \
  '`niwa stop --json -- 01234567-89ab-cdef-0123-456789abcdef`' \
  '`niwa stop --json -- 01234567-89AB-CDEF-0123-456789ABCDEF`' \
  '`niwa`' \
  'niwa --version' \
  '`koto version`' \
  '`niwa --version; touch ran`' \
  '`niwa $(touch ran)`' \
  'all of them'; do
  d=$(fresh)
  { sed -n '1,/^- `niwa --version/p' "$d/docs/window-hand-run.md"; printf -- '- %s\n' "$bad"; sed '1,/^- `niwa --version/d' "$d/docs/window-hand-run.md"; } >"$d/edited"
  mv "$d/edited" "$d/docs/window-hand-run.md"
  expect "the command $bad" 1 ":[0-9]+: this isn't a niwa command with a placeholder .*Run scripts/hand-run\.sh 0\.12\.0 again" "$d" 0.12.0
  if [ "$(wc -l <<<"$out")" -ne 1 ]; then
    fail "the command $bad is refused for other reasons too: $out"
  fi
  [ ! -e "$d/ran" ] || fail "the command $bad was run"
done

# Copies of the script with the table changed as somebody would change it.
# copy <name> <sed expression>: the changed copy is the one checked from here.
copy() {
  check="$work/$1.sh"
  sed "$2" "$script" >"$check"
  if cmp -s "$script" "$check"; then
    fail "the copy $1 is the same as the script"
  fi
}
releases tsukumogami/niwa v0.73.0
releases tsukumogami/koto v0.58.0
copy stop 's/^\(niwa|.*|\)warn$/\1stop/'
d=$(fresh)
expect "a row changed to stop" 1 "record: niwa: .* 0\.73\.0 is out\. Have an agent session run" "$d" 0.12.0
if [[ "$out" == *"warning: koto: "* ]]; then
  pass "the row beside it still warns"
else
  fail "the row beside it doesn't warn: $out"
fi
current
releases $claude v2.2.0
copy warn 's/^\(claude code|.*|\)stop$/\1warn/'
expect "a row changed to warn" 0 "warning: claude code: the hand part was done on 2\.1\.300 and 2\.2\.0 is out$" "$d" 0.12.0
current

copy slip 's/^\(niwa|.*|\)warn$/\1halt/'
expect "a row with another rule" 2 "the policy line for niwa has to end" "$d" 0.12.0
copy norepo 's/^koto|[^|]*|/koto||/'
expect "a row with no repository" 2 "the policy line for koto names no repository" "$d" 0.12.0
copy badage 's/^max_age_days=7$/max_age_days=month/'
expect "an age limit that isn't a number" 2 "max_age_days has to be a whole number" "$d" 0.12.0
copy ageless 's/^max_age_days=7$/max_age_days=0/'
now 2027-12-20T09:30:00Z
expect "a record a year old, with the limit off" 0 "$covers" "$d" 0.12.0
check=$script
expect "the same record with the limit on" 1 "more than 7 days ago" "$d" 0.12.0
now 2026-12-22T09:30:00Z

# At a commit, the list and the record are read there, whatever the work tree
# holds.
d=$(fresh)
git init -q "$d"
good=$(commit "$d" good)
rm "$d/docs/window-hand-run.md"
none=$(commit "$d" none)
expect "a commit with a record the work tree lacks" 0 "$covers" "$d" 0.12.0 "$good"
expect "the same, by a short name" 0 "it was done on commit $made, and the commit being released is $good$" "$d" 0.12.0 "${good:0:10}"
expect "the work tree without it" 1 "no docs/window-hand-run\.md: " "$d" 0.12.0
git -C "$d" checkout -q "$good" -- docs
expect "a commit without the record the work tree has" 1 "no docs/window-hand-run\.md at $none: " "$d" 0.12.0 "$none"
printf '\n### new-entry\n\nNew.\n\n- hand: Try it.\n' >>"$d/docs/window-list.md"
expect "a list changed only in the work tree" 0 "$covers" "$d" 0.12.0 "$good"
expect "the same list in the work tree" 1 "new-entry has a hand step" "$d" 0.12.0
expect "a commit this clone doesn't have" 1 "doesn't have the commit 0123456789abcdef0123456789abcdef01234567: run git fetch" "$d" 0.12.0 0123456789abcdef0123456789abcdef01234567

# Usage and missing programs.
d=$(fresh)
expect "no version" 2 "^usage:" "$d"
expect "too many arguments" 2 "^usage:" "$d" 0.12.0 "$good" more
# shellcheck disable=SC2016 # nothing here may expand, now or in the check
for bad in v0.12.0 0.12 0.12.0- '' '0.12.0; touch ran' '$(touch ran)' $'0.12.0\n0.12.0'; do
  expect "the version $(printf %q "$bad")" 2 "isn't <major>" "$d" "$bad"
done
# shellcheck disable=SC2016 # nothing here may expand, now or in the check
for bad in '' main HEAD 012345 --help '$(touch ran)' 0123456789ABCDEF0123456789ABCDEF01234567; do
  expect "the commit $(printf %q "$bad")" 2 "isn't a commit" "$d" 0.12.0 "$bad"
done
[ ! -e "$d/ran" ] || fail "an argument was run"

# only <program>...: a search path holding these and nothing else.
only() {
  local dir program
  dir=$(mktemp -d "$work/path.XXXXXX")
  for program in "$@"; do
    ln -s "$(PATH="$work/bin:$PATH" command -v "$program")" "$dir/$program"
  done
  echo "$dir"
}
path=$(only awk date git)
expect "no gh" 2 "gh isn't on the search path" "$d" 0.12.0
path=$(only date gh git)
expect "no awk" 2 "awk isn't on the search path" "$d" 0.12.0
path=$(only awk date gh)
expect "no git" 2 "git isn't on the search path" "$d" 0.12.0
path=$(only awk gh git)
expect "no date" 2 "date isn't on the search path" "$d" 0.12.0
path="$work/bin:$PATH"
export GIT_DIR="$work/none"
expect "a folder that's no clone" 1 "git can't tell which commit this is" "$d" 0.12.0
unset GIT_DIR

# The key lines of this repository's own record, whichever run wrote it, are in
# the form the check reads, the removal's among them. Read long after it was
# written, the record is refused for its age, which shows that the check got
# through its lines.
d=$(fresh)
cp "$here/../docs/window-list.md" "$here/../docs/window-hand-run.md" "$d/docs/"
now 2999-01-01T00:00:00Z
expect "this repository's record is read" 1 "more than 7 days ago" "$d" 0.12.0
now 2026-12-22T09:30:00Z
lacks "this repository's record has its key lines in their form" "isn't in its form|has no \"removal\" line"

# This repository's own list: with a record that has no results, every hand
# line it holds is asked for, and nothing else.
d=$(fresh)
cp "$here/../docs/window-list.md" "$d/docs/window-list.md"
edit "$d" '/: pass$/d'
expect "this repository's list" 1 "send-a-message has a hand step" "$d" 0.12.0
asked=$(grep -c 'has a hand step' <<<"$out")
if [ "$asked" -eq "$(grep -c '^- hand:' "$d/docs/window-list.md")" ] && [ "$asked" -eq "$(wc -l <<<"$out")" ]; then
  pass "this repository's list: every hand line is asked for"
else
  fail "this repository's list: $asked hand steps asked for: $out"
fi

# The check refuses a release only while the job that makes one waits for it.
prepare="$here/../.github/workflows/prepare-release.yml"
needs=$(awk '/^  [^ #]/ { job = $1 } job == "release:" && /^    needs:/' "$prepare")
if [[ "$needs" =~ [\ \[]window-record[],] ]]; then
  pass "prepare-release.yml: the release waits for window-record"
else
  fail "prepare-release.yml: the release job doesn't need window-record: $needs"
fi

if [ "$failures" -eq 0 ]; then
  echo "check-window-record_test: all cases passed"
else
  echo "check-window-record_test: $failures case(s) failed"
  exit 1
fi
