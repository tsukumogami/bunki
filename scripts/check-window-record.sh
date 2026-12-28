#!/usr/bin/env bash
# check-window-record.sh - refuse a release whose hand part is missing or old
#
# Some of what docs/window-list.md promises can't be shown by a hosted test:
# those entries have a "hand:" line, and scripts/hand-run.sh tries them against
# the real tools and writes what came of it to docs/window-hand-run.md. This
# holds that record to the release being cut. prepare-release.yml runs it on
# the commit being released before it pushes a tag, and release.yml runs it on
# the tagged commit, which covers a tag pushed by hand.
#
# A release is refused when the record is more than 7 days old, or was made for
# an older minor version of bunki than this release or on an older one of
# Claude Code than its latest. A newer minor version of niwa, koto or shirabe
# than the record names is a warning: each ships one every few days, so
# stopping on them would ask for a new run before most releases, and a run at
# most a week ago, on tools up to date then, has met a recent one. The table
# below holds that rule.
#
# Versions are compared as numbers, by major and minor alone, so a patch never
# counts and a newer version than the one needed passes. Every hand step needs a
# result, and a failed one needs the owner's waiver for exactly this version.
#
# A pass prints the commit the record was made on beside the one being
# released, for a person to compare. A difference stops nothing: the record's
# own pull request moves main past the commit it names.
#
# The record says whether the run removed its own session. One that stayed stops
# nothing: the run removes it with niwa directly, so that says nothing about
# bunki. A pass prints what the line says when it's more than "removed". The
# line itself has to be there, in its form, with no session's full id in it as
# niwa writes one.
#
# The record also lists the niwa commands the run gave, for a person to read.
# The record is public, and the run writes a placeholder for each folder and
# session. This refuses a command with a path or a session's id in it. It can't
# tell a session's name, or a folder written without a slash, from other words.
#
# Nothing in the record is run or used as a pattern: each value has to match a
# strict form, and one that doesn't is printed with %q.
#
# Usage: scripts/check-window-record.sh <version> [<commit>]
#   (from the repository root)
#   <version> has no leading v: 0.12.0, or 0.12.0-rc.1
#   <commit>  read the list and the record at that commit, not in the work tree
# Needs: gh, signed in; git, in a clone with a commit; awk; date.
# Exit: 0 the release may go on; 1 it's refused, with every reason printed; 2
# usage, or a missing program.
set -euo pipefail
export LC_ALL=C

# What stops a release, in one place. Each line: the tool as the record names
# it | where its releases are | stop or warn when the record is behind, or when
# the tool's latest version can't be read.
policy='
niwa|tsukumogami/niwa|warn
koto|tsukumogami/koto|warn
shirabe|tsukumogami/shirabe|warn
claude code|anthropics/claude-code|stop
bunki||stop
'
# Days after which a record is too old. 0 turns the limit off. The pages, the
# workflow, this script and its test state the limit too. When it changes,
# search the repository for "7 days", "days old", "a week" and "max_age_days":
# each finds places the others miss, such as a number that ends its line.
max_age_days=7

list=docs/window-list.md
record=docs/window-hand-run.md
# How far ahead of this machine's clock a record's time may be, for two clocks
# that don't agree.
max_ahead_seconds=300

version_form='^([0-9]+)\.([0-9]+)\.([0-9]+)(-[0-9A-Za-z.]+)?$'
plain_form='^([0-9]+)\.([0-9]+)\.([0-9]+)$'
date_form='^[0-9]{4}-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])$'
time_form="${date_form%\$}T([01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9]Z\$"
id_form='^[a-z0-9]+(-[a-z0-9]+)*$'
# A niwa command between backquotes, with no slash, and so no folder, in it.
# shellcheck disable=SC2016 # the backquotes are the record's own
command_form='^`niwa( [A-Za-z0-9<>=_.-]+)+`$'
session_form='[0-9A-Fa-f]{8}-[0-9A-Fa-f]{4}-'
# What became of the run's own session: niwa's reason words or a sentence of the
# run's stand in the brackets, with no slash, and so no folder, in them. Where
# it's read, session_form keeps a session's full id, as niwa writes it, out of
# them too.
# The name is the hand run's (namePrefix in core/tools/handrun) or the one it had
# before that, each with its words joined by hyphens or by underscores, as niwa
# lists them, and never by both. The name from before can go once every record
# that could hold it is too old to pass.
# removeRecorded in core/tools/handrun reads this line.
removal_form="^(removed( \([A-Za-z0-9][A-Za-z0-9', -]*\))?|not removed, session (throwaway_dont_approve_handrun_|throwaway-dont-approve-handrun-|bunki-release-check-|bunki_release_check_)[0-9a-f]{8} \([A-Za-z0-9][A-Za-z0-9', -]*\))\$"

usage() {
  printf 'check-window-record: %s\n' "$1" >&2
  echo "usage: check-window-record.sh <version> [<commit>]" >&2
  exit 2
}

refused=0
# refuse <format> [args...]: print one reason; the release is refused at the end.
refuse() {
  local format=$1
  shift
  # shellcheck disable=SC2059 # every format is a constant of this script
  printf "check-window-record: $format\n" "$@" >&2
  refused=1
}

if [ "$#" -lt 1 ] || [ "$#" -gt 2 ]; then
  usage "give the version being released, and a commit if it isn't the work tree"
fi
version=$1
commit=${2-}
if ! [[ "$version" =~ $version_form ]]; then
  usage "$(printf "%q isn't <major>.<minor>.<patch>, with an optional -suffix" "$version")"
fi
if [ "$#" -eq 2 ] && ! [[ "$commit" =~ ^[0-9a-f]{7,40}$ ]]; then
  usage "$(printf "%q isn't a commit: 7 to 40 lower-case hexadecimal digits" "$commit")"
fi
for program in awk date gh git; do
  if ! command -v "$program" >/dev/null 2>&1; then
    echo "check-window-record: $program isn't on the search path" >&2
    exit 2
  fi
done

# The table is edited by hand, so a slip in it stops here rather than letting
# a release through.
tools=()
repos=()
rules=()
while IFS='|' read -r tool repo rule rest; do
  if [ -z "$tool" ]; then
    continue
  fi
  if { [ "$rule" != stop ] && [ "$rule" != warn ]; } || [ -n "$rest" ]; then
    echo "check-window-record: the policy line for $tool has to end |stop or |warn" >&2
    exit 2
  fi
  if [ -z "$repo" ] && [ "$tool" != bunki ]; then
    echo "check-window-record: the policy line for $tool names no repository" >&2
    exit 2
  fi
  tools+=("$tool")
  repos+=("$repo")
  rules+=("$rule")
done <<<"$policy"
if ! [[ "$max_age_days" =~ ^(0|[1-9][0-9]{0,5})$ ]]; then
  echo "check-window-record: max_age_days has to be a whole number of days" >&2
  exit 2
fi

# number <digits>: the same number without leading zeros. Versions are compared
# as digits, never with shell arithmetic, which would read 010 as octal and
# overflow on a long one.
number() {
  local digits=${1#"${1%%[!0]*}"}
  printf '%s\n' "${digits:-0}"
}

# lower <a> <b>: a is the lower of two numbers with no leading zeros.
lower() {
  if [ "${#1}" -ne "${#2}" ]; then
    [ "${#1}" -lt "${#2}" ]
  else
    [[ "$1" < "$2" ]]
  fi
}

# behind <a> <b> [patch]: version a's major and minor are lower than b's; with
# "patch", its patch counts too.
behind() {
  local a b i
  [[ "$1" =~ $version_form ]] || return 1
  a=("$(number "${BASH_REMATCH[1]}")" "$(number "${BASH_REMATCH[2]}")" "$(number "${BASH_REMATCH[3]}")")
  [[ "$2" =~ $version_form ]] || return 1
  b=("$(number "${BASH_REMATCH[1]}")" "$(number "${BASH_REMATCH[2]}")" "$(number "${BASH_REMATCH[3]}")")
  for i in 0 1 ${3:+2}; do
    if [ "${a[$i]}" != "${b[$i]}" ]; then
      lower "${a[$i]}" "${b[$i]}"
      return
    fi
  done
  return 1
}

# seconds <yyyy-mm-ddThh:mm:ssZ>: seconds since a fixed time, for the age
# limit. date's own parsing differs between Linux and macOS.
seconds() {
  awk -v t="$1" 'BEGIN {
    split(t, p, /[-T:Z]/); y = p[1] + 0; m = p[2] + 0
    if (m <= 2) { y--; m += 12 }
    days = 365 * y + int(y / 4) - int(y / 100) + int(y / 400) + int((153 * (m - 3) + 2) / 5) + p[3]
    printf "%.0f\n", ((days * 24 + p[4]) * 60 + p[5]) * 60 + p[6]
  }'
}

# newest <owner/repo>: the highest plain v<major>.<minor>.<patch> among its
# releases, drafts, prereleases and other tags passed over; fails when there's
# none or gh does.
newest() {
  local tags tag best=""
  tags=$(gh api "repos/$1/releases?per_page=100" \
    --jq '.[] | select((.draft or .prerelease) | not) | .tag_name') || return 1
  while IFS= read -r tag; do
    [[ "$tag" == v* ]] || continue
    tag=${tag#v}
    if [[ "$tag" =~ $plain_form ]] && { [ -z "$best" ] || behind "$best" "$tag" patch; }; then
      best=$tag
    fi
  done <<<"$tags"
  [ -n "$best" ] && printf '%s\n' "$best"
}

if ! releasing=$(git rev-parse --verify --quiet "${commit:-HEAD}^{commit}" 2>/dev/null); then
  if [ -n "$commit" ]; then
    echo "check-window-record: this clone doesn't have the commit $commit: run git fetch, then try again" >&2
  else
    echo "check-window-record: git can't tell which commit this is: run it in a clone of the repository" >&2
  fi
  exit 1
fi
where=${commit:+" at $commit"}
# has <file>, show <file>: in the work tree, or at the commit when one's given.
has() {
  if [ -n "$commit" ]; then
    git cat-file -e "$commit:$1" 2>/dev/null
  else
    [ -f "$1" ]
  fi
}
show() {
  if [ -n "$commit" ]; then
    git show "$commit:$1"
  else
    cat "$1"
  fi
}

run="scripts/hand-run.sh $version"
if ! has "$list"; then
  refuse "there's no %s%s, so nothing says which steps are done by hand. Bring the file back, or release a commit that has it." "$list" "$where"
  exit 1
fi
if ! has "$record"; then
  refuse "there's no %s%s: the hand part hasn't been done. Have an agent session run %s, and merge the record." "$record" "$where" "$run"
  exit 1
fi

# The ids of the entries with a hand step, one per line.
hands=$(show "$list" | awk '
  /^#/ { id = ($0 ~ /^### /) ? substr($0, 5) : "" }
  /^- hand:/ && id != "" { print id }')
if [ -z "$hands" ]; then
  refuse "%s gives no entry a \"hand:\" line, so the record can't be held to it. Put back the \"- hand:\" lines it had." "$list"
fi

# among <word> <list>: word is one of the list's lines.
among() {
  local line
  while IFS= read -r line; do
    if [ "$line" = "$1" ]; then
      return 0
    fi
  done <<<"$2"
  return 1
}

# The record's keys and their values, side by side; an empty value is one
# that's missing or already refused. The first three stay first: they're read
# from there.
keys=("date" "bunki commit" "removal" "${tools[@]}")
values=()
seen=()
for _ in "${keys[@]}"; do
  values+=("")
  seen+=("")
done

# set_key <line number> <key> <value>
set_key() {
  local i form
  for i in "${!keys[@]}"; do
    if [ "${keys[$i]}" != "$2" ]; then
      continue
    fi
    if [ -n "${seen[$i]}" ]; then
      refuse "%s:%s: \"%s\" is there twice. Run %s again, or keep the line it wrote." "$record" "$1" "$2" "$run"
      return
    fi
    seen[i]=1
    case $2 in
      date) form=$time_form ;;
      "bunki commit") form='^[0-9a-f]{40}$' ;;
      removal) form=$removal_form ;;
      bunki) form=$version_form ;;
      *) form=$plain_form ;;
    esac
    if [[ "$3" =~ $form ]] && ! { [ "$2" = removal ] && [[ "$3" =~ $session_form ]]; }; then
      values[i]=$3
    else
      refuse "%s:%s: \"%s\" isn't in its form: %q. Run %s again rather than writing it by hand." "$record" "$1" "$2" "$3" "$run"
    fi
    return
  done
  refuse "%s:%s: %q is no key of the record. Take the line out, or run %s again." "$record" "$1" "$2" "$run"
}

waiver_lines="waived for bunki
fails
means
waived by
waived on"
result=""       # the id whose result is being read
result_line=0
failed=0        # it failed
waived=""       # the waiver lines it has had
results=""      # every id with a result

# end_result: the result being read is over; a failed one needs its waiver.
end_result() {
  local line lacks=""
  if [ -z "$result" ] || [ "$failed" -eq 0 ]; then
    return 0
  fi
  while IFS= read -r line; do
    if ! among "$line" "$waived"; then
      lacks="$lacks${lacks:+, }$line"
    fi
  done <<<"$waiver_lines"
  if [ -z "$waived" ]; then
    refuse "%s:%s: %s failed and isn't waived. Fix what it found and run %s again, or have the owner waive it under its line." "$record" "$result_line" "$result" "$run"
  elif [ -n "$lacks" ]; then
    refuse "%s:%s: %s failed and its waiver isn't whole: it lacks %s. Add each as a line, \"  - <name>: <text>\", under the result." "$record" "$result_line" "$result" "$lacks"
  fi
}

# waiver <line number> <text>
waiver() {
  local name value
  name=${2%%:*}
  value=${2#*: }
  if [ "$name" = "$2" ] || [ "$value" = "$2" ] || ! among "$name" "$waiver_lines"; then
    refuse "%s:%s: this isn't a line of a waiver: %q. Take it out, or start it with one of these and a colon: %s." "$record" "$1" "$2" "${waiver_lines//$'\n'/, }"
    return
  fi
  if [ -z "$result" ] || [ "$failed" -eq 0 ]; then
    refuse "%s:%s: a waiver stands under a failed result, and this one doesn't. Move it there, or take it out." "$record" "$1"
    return
  fi
  if among "$name" "$waived"; then
    refuse "%s:%s: \"%s\" is there twice under %s. Keep one of the two." "$record" "$1" "$name" "$result"
    return
  fi
  waived="$waived$name
"
  case $name in
    "waived for bunki")
      if ! [[ "$value" =~ $version_form ]]; then
        refuse "%s:%s: \"%s\" isn't a version: %q. Write the version the owner waived it for." "$record" "$1" "$name" "$value"
      elif [ "$value" != "$version" ]; then
        refuse "%s:%s: the waiver of %s is for bunki %s, not %s. The owner waives a failed step for one version at a time." "$record" "$1" "$result" "$value" "$version"
      fi
      ;;
    "waived on")
      if ! [[ "$value" =~ $date_form ]]; then
        refuse "%s:%s: \"%s\" isn't a date, <year>-<month>-<day>: %q. Write the day the owner waived it." "$record" "$1" "$name" "$value"
      fi
      ;;
    *)
      if ! [[ "$value" =~ [^[:space:]] ]]; then
        refuse "%s:%s: \"%s\" says nothing. Write it out, from what the owner said." "$record" "$1" "$name"
      fi
      ;;
  esac
}

# read_result <line number> <text>
read_result() {
  local id outcome
  end_result
  result=""
  failed=0
  waived=""
  id=${2%%:*}
  outcome=${2#*: }
  if [ "$id" = "$2" ] || ! [[ "$id" =~ $id_form ]] ||
    ! { [ "$outcome" = pass ] || [[ "$outcome" =~ ^fail\ \(.+\)$ ]]; }; then
    refuse "%s:%s: this isn't a result, <id>: pass or <id>: fail (<what was missing>): %q. Run %s again rather than writing it by hand." "$record" "$1" "$2" "$run"
    return
  fi
  result=$id
  result_line=$1
  if [ "$outcome" != pass ]; then
    failed=1
  fi
  if among "$id" "$results"; then
    refuse "%s:%s: %s has two results. Run %s again." "$record" "$1" "$id" "$run"
  fi
  results="$results$id
"
  if ! among "$id" "$hands"; then
    refuse "%s:%s: %s has a result, and %s gives it no hand step. Run %s again." "$record" "$1" "$id" "$list" "$run"
  fi
}

commands=0
# read_command <line number> <text>
read_command() {
  commands=$((commands + 1))
  if ! [[ "$2" =~ $command_form ]] || [[ "$2" =~ $session_form ]]; then
    refuse "%s:%s: this isn't a niwa command with a placeholder for each folder and session: %q. Run %s again rather than writing it by hand." "$record" "$1" "$2" "$run"
  fi
}

section=""  # the "## " heading being read: "", Commands or Results
sections="" # those met so far
n=0
text=$(show "$record")
while IFS= read -r line; do
  n=$((n + 1))
  case $line in
    "## Commands" | "## Results")
      section=${line#"## "}
      if among "$section" "$sections"; then
        refuse "%s:%s: a second \"%s\". Run %s again, or take out the one it didn't write." "$record" "$n" "$line" "$run"
      fi
      sections="$sections$section
"
      ;;
    "- "*)
      line=${line#- }
      if [ "$section" = Results ]; then
        read_result "$n" "$line"
      elif [ "$section" = Commands ]; then
        read_command "$n" "$line"
      elif [ "${line#*: }" = "$line" ]; then
        refuse "%s:%s: this isn't a key and its value: %q. Take the line out, or run %s again." "$record" "$n" "$line" "$run"
      else
        set_key "$n" "${line%%: *}" "${line#*: }"
      fi
      ;;
    "  - "*) waiver "$n" "${line#  - }" ;;
    *[![:space:]]*)
      # The title and the sentences under it and under "## Commands" stand
      # ahead of the results.
      if [ "$section" = Results ]; then
        refuse "%s:%s: only results and waivers stand under \"## Results\": %q. Take the line out." "$record" "$n" "$line"
      fi
      ;;
  esac
done <<<"$text"
end_result
if [ "$commands" -eq 0 ]; then
  refuse "%s lists no niwa command under \"## Commands\". Run %s again." "$record" "$run"
fi

for i in "${!keys[@]}"; do
  if [ -z "${seen[$i]}" ]; then
    refuse "%s has no \"%s\" line. Run %s again." "$record" "${keys[$i]}" "$run"
  fi
done
while IFS= read -r id; do
  if [ -n "$id" ] && ! among "$id" "$results"; then
    refuse "%s has a hand step in %s and no result in %s. Have an agent session run %s, and merge the record." "$id" "$list" "$record" "$run"
  fi
done <<<"$hands"

# say <rule> <what to do> <format> [args...]: a refusal that ends with what to
# do about it, or, where the row says warn, a warning, which asks for nothing.
say() {
  local rule=$1 todo=$2 format=$3
  shift 3
  if [ "$rule" = stop ]; then
    refuse "$format. %s" "$@" "$todo"
  else
    # shellcheck disable=SC2059 # every format is a constant of this script
    printf "check-window-record: warning: $format\n" "$@" >&2
  fi
}

offset=$((${#keys[@]} - ${#tools[@]}))
for i in "${!tools[@]}"; do
  tool=${tools[$i]}
  had=${values[$((i + offset))]}
  if [ "$tool" = bunki ]; then
    if [ -n "$had" ] && behind "$had" "$version"; then
      say "${rules[$i]}" "Have an agent session run $run, and merge the record." \
        "bunki: the hand part was done on %s and this release is %s" "$had" "$version"
    fi
  elif ! needed=$(newest "${repos[$i]}"); then
    say "${rules[$i]}" "Try again once gh can list them." \
      "%s: its newest version can't be read from %s's releases, so nothing says whether the hand part was done on an old one" "$tool" "${repos[$i]}"
  elif [ -n "$had" ] && behind "$had" "$needed"; then
    say "${rules[$i]}" "Have an agent session run $run with $tool $needed installed, and merge the record." \
      "%s: the hand part was done on %s and %s is out" "$tool" "$had" "$needed"
  fi
done

if [ "$max_age_days" -gt 0 ] && [ -n "${values[0]}" ]; then
  now=$(date -u +%Y-%m-%dT%H:%M:%SZ)
  age=$(($(seconds "$now") - $(seconds "${values[0]}")))
  if [ "$age" -gt $((max_age_days * 86400)) ]; then
    refuse "the hand part was done at %s, more than %s days ago, and that's the limit. Have an agent session run %s, and merge the record." "${values[0]}" "$max_age_days" "$run"
  elif [ "$age" -lt "-$max_ahead_seconds" ]; then
    refuse "the record says the hand part was done at %s, and it's %s now: a record dated ahead would pass for longer than %s days. Check this machine's clock, or have an agent session run %s, and merge the record." "${values[0]}" "$now" "$max_age_days" "$run"
  fi
fi

if [ "$refused" -ne 0 ]; then
  exit 1
fi
echo "check-window-record: the hand part covers $version"
echo "check-window-record: it was done on commit ${values[1]}, and the commit being released is $releasing"
if [ "${values[2]}" != removed ]; then
  echo "check-window-record: the removal of its own session, which stops nothing: ${values[2]}"
fi
