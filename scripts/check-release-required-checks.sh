#!/usr/bin/env bash
# check-release-required-checks.sh - hold the release gate's list to real jobs
#
# prepare-release.yml passes a required-checks list to shirabe's reusable
# release workflow, which refuses a release unless the newest result of each
# named check on the release commit is a success. A name that no job produces
# would refuse every release; a name two jobs share collapses to whichever
# finished last. This check fails on either before the list reaches a release.
#
# A list line is either a bare check name or "<workflow file>: <check name>".
#
# A bare name must be the check-run name of exactly one job in a workflow that
# runs on every push to main: a push trigger that covers main, with no paths or
# paths-ignore filter. A pull request's own checks never run on the merge
# commit, and a path-filtered workflow skips some commits, so neither counts.
#
# A "<file>: <name>" line lets the release dispatch <file> on the release
# commit when the check is missing there, so the workflow may be
# path-filtered. <file> must exist in the workflows directory and have a
# workflow_dispatch trigger, <name> must be the check-run name of exactly one
# of its jobs, and that job's `if:`, when it has one, must hold
# `github.event_name == 'workflow_dispatch'`, so the dispatched run can't
# skip it on some other condition (a paths filter that finds no change).
#
# Check-run names are worked out as GitHub does: the job's name (its id when it
# has none), and for a matrix job one name per combination, either with the
# matrix values substituted into the name or appended in parentheses. A name
# that still holds an expression after that (a matrix built from another job's
# output, say) can't be known here and matches nothing.
#
# The list must not be empty: an empty list turns the gate off.
#
# The other way round, every job of ci.yml must be in the list, a matrix job
# with each of its names, or a release could go out although that job failed.
# A job whose names can't be known, and one that calls a reusable workflow
# (its checks are named after that workflow's jobs), can't be held to the list,
# so either fails here until its names can be known or it's left out on purpose.
# A ci.yml that isn't there fails too, since nothing would be left to compare.
#
# A job is left out on purpose by a line "<job id>: <reason>" in
# release-unlisted-jobs.txt in the workflows directory. The job's id is its key
# under jobs: in ci.yml, and the line covers all its names. A line with no
# reason fails, one with no word in it or only a # comment included (an issue
# number, #456, is no comment), and so does one for a job that ci.yml doesn't
# have. One for a job the list holds fails too: it would say that a release
# doesn't wait for a job it waits for. Empty lines and lines that start with #
# are skipped, and no file means no job is left out.
#
# Each name on the list also has to stand for one check only. The release reads
# the newest result of a name on the commit, whichever workflow it came from, so
# a job of another workflow with that name could hide the one the list means, or
# stop a release that one would let through. Any other workflow counts, whatever
# starts it: a tag, a push with a path filter, a schedule, a dispatch. One that
# only pull requests start counts too, though its checks don't reach a merge
# commit: a rule with no triggers in it is simpler, and still holds when that
# workflow gets another one. Compared are the names above and a matrix job's name
# without its values, which GitHub reports when it skips the job. Two kinds of job
# have checks whose names can't all be known here:
#   - a job whose name or matrix can't be worked out (an expression, an include
#     or exclude beside other keys, a value such as 1.10, null or a map) fails
#     when the parts that can be known fit a name on the list;
#   - a job that calls a reusable workflow reports "<its name> / <inner job>", or
#     its name alone when it's skipped, and fails when a name on the list is one
#     of those.
# When neither fits, a run that passes prints a note about the job, so that the
# log says which names nobody could compare. The other jobs of the workflow that
# holds the listed job are compared in the same way, the ones left out in
# release-unlisted-jobs.txt among them; those get no note, since that file says why
# they're there.
#
# Usage: scripts/check-release-required-checks.sh [caller] [workflows-dir]
#   caller defaults to .github/workflows/prepare-release.yml,
#   workflows-dir to the caller's directory.
# Exit: 0 every line matches exactly one job, no other job has its name and no
# job of ci.yml is missing; 1 a line or a job fails (each printed); 2 usage,
# or a file that can't be read. Needs yq (mikefarah v4) and jq.
# The jq program and the workflow text hold literal ${{ }} on purpose.
# shellcheck disable=SC2016
set -euo pipefail

caller=${1:-.github/workflows/prepare-release.yml}
dir=${2:-$(dirname "$caller")}

for t in yq jq; do
  if ! command -v "$t" >/dev/null; then
    echo "check-release-required-checks: $t is required" >&2
    exit 2
  fi
done
if [ ! -f "$caller" ] || [ ! -d "$dir" ]; then
  echo "check-release-required-checks: no caller at $caller or no directory $dir" >&2
  exit 2
fi

# The list from the job that calls shirabe's release.yml.
if ! list=$(yq -o=json '.' "$caller" | jq -r '
    [.jobs[] | select((.uses // "") | test("/\\.github/workflows/release\\.yml@"))]
    | if length == 1 then .[0].with["required-checks"] // "" else error("expected one job calling release.yml, found \(length)") end'); then
  echo "check-release-required-checks: cannot read the required-checks list from $caller" >&2
  exit 2
fi

lines=()
while IFS= read -r line; do
  line=$(printf '%s' "$line" | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//')
  [ -n "$line" ] && lines+=("$line")
done <<<"$list"

if [ "${#lines[@]}" -eq 0 ]; then
  echo "empty: $caller passes no required-checks, so the release gate is off"
  exit 1
fi

# What both programs below share: how a trigger reads, and names, which gives
# out a job entry's check-run names, one per matrix combination. A name that
# can't be known still holds its expression, and a matrix that can't be worked
# out gives none.
JQ_DEFS='
def on_obj:
  if type == "string" then {(.): null}
  elif type == "array" then (map({(.): null}) | add)
  else . end;
def covers_main:
  if . == null then true
  else ((.branches // null) as $b | (."branches-ignore" // null) as $i
        | (($b == null) or ($b | index("main") != null))
          and (($i == null) or ($i | index("main") == null))
          and (has("paths") | not) and (has("paths-ignore") | not)
          and (((has("tags") or has("tags-ignore")) and (has("branches") | not)) | not))
  end;
def combos($m):
  if $m == null then [null]
  elif ($m | type) != "object" then []
  else
    ($m | del(.include, .exclude)) as $axes
    | if ($axes | length) == 0 then
        (($m.include // []) | if type == "array" and all(type == "object") then . else [] end)
      elif (($m.include // []) | length) > 0 or (($m.exclude // []) | length) > 0 then []
      elif ([$axes[] | type] | all(. == "array")) | not then []
      else reduce ($axes | to_entries[]) as $e ([{}];
             [.[] as $c | $e.value[] | $c + {($e.key): .}])
      end
  end;
def subst($c):
  reduce ($c | to_entries[]) as $e (.;
    gsub("\\$\\{\\{\\s*matrix\\." + $e.key + "\\s*\\}\\}"; ($e.value | tostring)));
def names:
  (.value.name // .key) as $n
  | combos(.value.strategy.matrix) as $cs
  | $cs[] as $c
  | (if $c == null then $n
     elif ($n | test("\\$\\{\\{")) then ($n | subst($c))
     else "\($n) (\([$c[] | tostring] | join(", ")))"
     end);
def knowable: test("\\$\\{\\{") | not;
'

# One line per job of a workflow: "<always-run push 0|1>\t<dispatchable 0|1>\t<if>\t<check-run name>".
# Unknowable names (still holding an expression) are dropped.
JQ_JOBS=$JQ_DEFS'
(.on | on_obj) as $on
| (if ($on | has("push")) and ($on.push | covers_main) then 1 else 0 end) as $always
| (if ($on | has("workflow_dispatch")) then 1 else 0 end) as $disp
| .jobs | to_entries[] | select(.value.uses == null)
| ((.value.if // "") | tostring | gsub("[\t\n]"; " ")) as $if
| names as $name
| select($name | knowable)
| "\($always)\t\($disp)\t\($if)\t\($name)"'

# Every job of a workflow, none dropped: "<job id>\tname\t<check-run name>" for
# each name that can be known, "<job id>\tunknown" when one or all can't, and
# "<job id>\tcalls" for a job that calls a reusable workflow.
JQ_COVER=$JQ_DEFS'
.jobs | to_entries[] | .key as $id
| if .value.uses != null then "\($id)\tcalls"
  else [names] as $all
    | (if ($all | length) == 0 or ($all | all(knowable) | not) then "\($id)\tunknown" else empty end),
      ($all[] | select(knowable) | "\($id)\tname\t\(.)")
  end'

# Each job of a workflow against $entries, the lines of the list that mean a job:
# "shared\t<job id>\t<line>" when the job has that check name, and for a job whose
# names can't all be known "may-<why>\t<job id>\t<line>" when it could have it, or
# "note-<why>\t<job id>" when it can't have any. <why> is name or calls. In the
# workflow that holds the job a line means, a job whose name matches as it's
# written is that job, or a second one the checks above have refused.
JQ_SHARED=$JQ_DEFS'
def literal: gsub("(?<c>[\\[\\](){}.*+?^$|\\\\])"; "\\\(.c)");
# The text around the expressions, each of which can stand for anything. A }}
# inside a quoted string ends no expression, and one that never ends takes the rest.
def pattern:
  [splits("\\$\\{\\{([^\u0027]|\u0027[^\u0027]*\u0027)*?\\}\\}")]
  | map(if test("\\$\\{\\{") then (split("${{")[0] | literal) + ".*" else literal end) | join(".*");
# A matrix value GitHub surely writes as it stands here: 1.10, null, a list and a
# map can come out another way.
def plain:
  type == "string" or type == "boolean"
  or (type == "number" and (tostring | test("^-?(0|[1-9][0-9]{0,14})$")));
.jobs | to_entries[] | .key as $id
| (if .value.uses != null then [] else [names] end) as $written
# An empty name is no name: GitHub then shows the id.
| .value.name |= (if . == null then null else tostring | sub("^\\s+"; "") | sub("\\s+$"; "") end)
| .value.name |= (if . == "" then null else . end)
| (.value.name // .key) as $n
| .value.strategy.matrix as $m
| ($n | pattern) as $known
| (if $m != null and ($n | knowable) then "( \\(.*\\))?" else "" end) as $values
| (if .value.uses != null then
     {full: [], bare: [], why: "calls", re: "^\($known)\($values)( / .*)?$"}
   else
     [names] as $all
     | ([combos($m)[] | objects | .[] | select(plain | not)] | length == 0) as $plain
     | {full: [$all[] | select(knowable)],
        bare: (if $m != null then [$n | select(knowable)] else [] end),
        why: "name",
        re: (if ($all | length) > 0 and ($all | all(knowable)) and $plain then null else "^\($known)\($values)$" end)}
   end) as $job
| [$entries[] | .name as $name | .line as $line | (.home | index($file) != null) as $home
   | if $home and ($written | index($name) != null) then empty
     elif ($job.full + $job.bare) | index($name) != null then "shared\t\($id)\t\($line)"
     elif $job.re != null and ($name | test($job.re)) then "may-\($job.why)\t\($id)\t\($line)"
     else empty end] as $found
| if ($found | length) > 0 then $found[]
  elif $job.re != null then "note-\($job.why)\t\($id)"
  else empty end'

# jobs_of <file>: the job lines of one workflow file.
jobs_of() {
  yq -o=json '.' "$1" | jq -r "$JQ_JOBS"
}

always=""
always_in="" # the same names, each after its workflow's file and a tab
for wf in "$dir"/*.yml "$dir"/*.yaml; do
  [ -f "$wf" ] || continue
  if ! out=$(jobs_of "$wf"); then
    echo "check-release-required-checks: cannot read $wf" >&2
    exit 2
  fi
  [ -n "$out" ] || continue
  always+=$(printf '%s\n' "$out" | awk -F '\t' '$1 == 1 { print $4 }')$'\n'
  always_in+=$(printf '%s\n' "$out" | awk -F '\t' -v f="$(basename "$wf")" '$1 == 1 { print f "\t" $4 }')$'\n'
done

# The lines that mean a real job, one JSON object each: the line, the check name
# in it, and the files that hold the job it means.
entries=""
# means <line> <check name> <files, one per line>
means() {
  entries+=$(jq -nc --arg line "$1" --arg name "$2" --arg home "$3" \
    '{line: $line, name: $name, home: ($home | split("\n"))}')$'\n'
}

fail=0
for l in "${lines[@]}"; do
  # The same split the release's runner makes: a workflow file, a colon,
  # at least one space, then the check name.
  wf=$(printf '%s\n' "$l" | sed -n 's/^\([A-Za-z0-9._-]*\.ya*ml\):[[:space:]][[:space:]]*.*$/\1/p')
  if [ -z "$wf" ]; then
    count=$(printf '%s' "$always" | grep -cxF -- "$l" || true)
    homes=$(printf '%s' "$always_in" | awk -F '\t' -v n="$l" '$2 == n { print $1 }' | sort -u)
    if [ "$count" -eq 0 ]; then
      echo "unknown: '$l' is not a job of any workflow that runs on every push to main"
      fail=1
    elif [ "$count" -gt 1 ]; then
      echo "ambiguous: '$l' is the name of $count always-run push jobs, in ${homes//$'\n'/ and }; the gate would read only the newest"
      fail=1
    fi
    if [ "$count" -gt 0 ]; then
      means "$l" "$l" "$homes"
    fi
    continue
  fi
  name=$(printf '%s\n' "$l" | sed 's/^[A-Za-z0-9._-]*\.ya*ml:[[:space:]]*//')
  if [ ! -f "$dir/$wf" ]; then
    echo "unknown: '$l' names $wf, which is not a workflow in $dir"
    fail=1
    continue
  fi
  if ! out=$(jobs_of "$dir/$wf"); then
    echo "check-release-required-checks: cannot read $dir/$wf" >&2
    exit 2
  fi
  if [ "$(printf '%s\n' "$out" | awk -F '\t' 'NR == 1 { print $2 }')" != 1 ]; then
    echo "undispatchable: '$l' names $wf, which has no workflow_dispatch trigger, so the release can't run it"
    fail=1
    continue
  fi
  matches=$(printf '%s\n' "$out" | awk -F '\t' -v n="$name" '$4 == n')
  count=$(printf '%s' "$matches" | grep -c . || true)
  if [ "$count" -eq 0 ]; then
    echo "unknown: '$l' is not a job of $wf"
    fail=1
  elif [ "$count" -gt 1 ]; then
    echo "ambiguous: '$l' is the name of $count jobs of $wf; the gate would read only the newest"
    fail=1
  else
    means "$l" "$name" "$wf"
    # A job with an if: must let a dispatch through on its own, with an
    # == comparison of github.event_name to workflow_dispatch. A condition on
    # anything else, another job's paths-filter output say, can be false on
    # the dispatched run, and a != comparison reads the other way. This reads
    # the text and doesn't evaluate it: `... == 'workflow_dispatch' && false`
    # would pass.
    cond=$(printf '%s\n' "$matches" | awk -F '\t' '{ print $3 }')
    if [ -n "$cond" ] && ! grep -qE "github\.event_name[[:space:]]*==[[:space:]]*['\"]workflow_dispatch['\"]" <<<"$cond"; then
      echo "skipped-on-dispatch: '$l' is a job whose if: doesn't compare github.event_name == 'workflow_dispatch', so a dispatched $wf could skip it"
      fail=1
    fi
  fi
done

# The other direction: every job of ci.yml is in the list or left out on purpose.
ci="$dir/ci.yml"
unlisted="$dir/release-unlisted-jobs.txt"
if [ ! -f "$ci" ]; then
  echo "no-ci: there's no $ci, so nothing shows that the list holds every job"
  exit 1
fi
if ! cover=$(yq -o=json '.' "$ci" | jq -r "$JQ_COVER") || ! ci_jobs=$(jobs_of "$ci"); then
  echo "check-release-required-checks: cannot read $ci" >&2
  exit 2
fi
if [ -e "$unlisted" ] && { [ ! -f "$unlisted" ] || [ ! -r "$unlisted" ]; }; then
  echo "check-release-required-checks: cannot read $unlisted" >&2
  exit 2
fi
# A bare line is a job of ci.yml only while ci.yml runs on every push to main.
ci_always=$(printf '%s\n' "$ci_jobs" | awk -F '\t' 'NR == 1 { print $1 }')

# in_list <check name>: whether a line of the list names that check of ci.yml.
in_list() {
  local l
  for l in "${lines[@]}"; do
    if [ "$ci_always" = 1 ] && [ "$l" = "$1" ]; then return 0; fi
    if [[ "$l" =~ ^ci\.yml:[[:space:]]+(.*)$ ]] && [ "${BASH_REMATCH[1]}" = "$1" ]; then return 0; fi
  done
  return 1
}

ids=$(printf '%s\n' "$cover" | cut -f 1)

# The jobs left out on purpose, one id per line.
left_out=""
if [ -e "$unlisted" ]; then
  while IFS= read -r line || [ -n "$line" ]; do
    line=$(printf '%s' "$line" | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//')
    case $line in '' | '#'*) continue ;; esac
    if ! [[ "$line" =~ ^([A-Za-z0-9_-]+):[[:space:]]+([^#]|#[0-9])*[[:alpha:]] ]]; then
      echo "no-reason: '$line' in $unlisted isn't '<job id>: <reason>'; a job is left out only with its reason"
      fail=1
      continue
    fi
    id=${BASH_REMATCH[1]}
    if ! grep -qxF -- "$id" <<<"$ids"; then
      echo "stale: $unlisted leaves out '$id', which is not a job of ci.yml"
      fail=1
      continue
    fi
    left_out+="$id"$'\n'
  done <"$unlisted"
fi

filtered="" # the jobs of ci.yml refused below for its path filter, one id per line
while IFS=$'\t' read -r id kind name; do
  [ -n "$id" ] || continue
  if grep -qxF -- "$id" <<<"$left_out"; then
    if [ "$kind" = name ] && in_list "$name"; then
      echo "contradiction: '$name' is in the list, and $unlisted leaves out its job '$id'"
      fail=1
    fi
    continue
  fi
  case $kind in
    name)
      in_list "$name" && continue
      if [ "$ci_always" != 1 ] && printf '%s\n' "${lines[@]}" | grep -xF -- "$name" >/dev/null; then
        echo "not-every-push: '$name' (job '$id' of ci.yml) is in the list, but ci.yml doesn't run on every push to main, so a release commit can lack it; let ci.yml run on every push to main again"
        filtered+="$id"$'\n'
        fail=1
        continue
      fi
      echo "missing: '$name' (job '$id' of ci.yml) is not in the list, so a release could go out although it failed; add the name to required-checks in $caller, or, when the job can't be green on a release commit (one that runs only on pull requests, say), leave it out with a line '$id: <reason>' in $unlisted"
      ;;
    calls)
      echo "unknowable: job '$id' of ci.yml calls a reusable workflow, whose jobs name its checks, so it can't be held to the list; leave it out with a line '$id: <reason>' in $unlisted"
      ;;
    *)
      echo "unknowable: job '$id' of ci.yml has a check name that can't be worked out, so it can't be held to the list; give it names that can be known, or leave it out with a line '$id: <reason>' in $unlisted"
      ;;
  esac
  fail=1
done <<<"$cover"

# One check per name: no other job has, or could have, a name on the list.
entries=$(printf '%s' "$entries" | jq -sc .)
notes=""
for path in "$dir"/*.yml "$dir"/*.yaml; do
  [ -f "$path" ] || continue
  wf=$(basename "$path")
  if ! out=$(yq -o=json '.' "$path" | jq -r --arg file "$wf" --argjson entries "$entries" "$JQ_SHARED"); then
    echo "check-release-required-checks: cannot read $path" >&2
    exit 2
  fi
  while IFS=$'\t' read -r kind id l; do
    if [ "$wf" = ci.yml ]; then
      # No note on a job of ci.yml: it's in the list, or left out with a reason.
      # A job refused for ci.yml's path filter keeps its name, so it isn't told to
      # change it. One refused as unknowable is, since leaving it out isn't enough.
      case $kind in note-*) continue ;; esac
      if grep -qxF -- "$id" <<<"$filtered"; then continue; fi
    fi
    case $kind in
      '') continue ;;
      note-name)
        notes+="note: job '$id' of $wf has a check name that can't be worked out, but the part that's known fits no name on the list"$'\n'
        continue
        ;;
      note-calls)
        notes+="note: job '$id' of $wf calls a reusable workflow; its checks are named '<job>' or '<job> / <inner job>', and none of those is on the list"$'\n'
        continue
        ;;
      shared)
        echo "shared: '$l' is also the check name of job '$id' of $wf, so a release could read that job's result instead of the one the list means; give job '$id' of $wf a name of its own with name:"
        ;;
      may-calls)
        echo "may-share: '$l' could be a check name of job '$id' of $wf, which calls a reusable workflow: its checks are its own name, alone or before ' / <inner job>'; give the job a name: that no name on the list is or starts with"
        ;;
      *)
        echo "may-share: '$l' could be a check name of job '$id' of $wf, whose name or matrix can't be worked out (an expression, an include or exclude, or a value such as 1.10, null or a map); give the job a fixed name: that no name on the list is or starts with"
        ;;
    esac
    fail=1
  done <<<"$out"
done
[ "$fail" -ne 0 ] || printf '%s' "$notes"
exit "$fail"
