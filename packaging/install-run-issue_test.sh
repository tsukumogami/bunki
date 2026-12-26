#!/usr/bin/env bash
# Checks install-run-issue.sh against a stand-in for gh that keeps the issues
# and comments in a folder, so nothing here reaches GitHub:
#
# - a first failed run opens one issue, and a second adds to it;
# - a green run after a failure says so on it, once;
# - a green run with no issue open writes nothing;
# - a write that fails turns the job red;
# - no event but the schedule writes anything;
# - only an issue and comments this workflow wrote count as its own;
# - a closed issue is left alone, and of two open ones the older is used;
# - an issue or a comment past the first page is still found;
# - GitHub being unreadable, a failed step before or after the install and a job
#   that never finished each read differently from a failed install;
# - a job GitHub hasn't recorded as ended is asked about again, then refused;
# - a run started again is reported with the attempt it speaks of;
# - a label that's gone or refused doesn't stop the issue;
# - text a job could have made up is never written;
# - the names the script looks for are the workflow's;
# - in the workflow, only the scheduled job may write anything, and it waits for
#   the install jobs, may read how they ended and runs the script.
#
# Needs jq.
#
# Usage: install-run-issue_test.sh
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
script="$here/install-run-issue.sh"
workflow="$here/../.github/workflows/published-install.yml"
work=$(mktemp -d "${TMPDIR:-/tmp}/install-run-issue.XXXXXX")
trap 'rm -rf "$work"' EXIT
status=0

fail() {
  echo "install-run-issue_test: $case_name: $*" >&2
  status=1
}

read_step="Read the release and its README from GitHub"
install_step="The README's command installs the published release"

# The stand-in. $GH_STORE holds jobs.json, and issues.json and comments.json as
# GitHub would list them; every write is a line of writes. It lists as GitHub
# does: open issues unless asked for others, the newest first, comments the
# oldest first, and one page unless told --paginate, with the filter run on each
# page by itself. The jobs always come whole.
mkdir "$work/bin"
cat > "$work/bin/gh" << 'EOF'
#!/usr/bin/env bash
set -euo pipefail
[ "$1" = api ] || { echo "the stand-in gh doesn't answer: $*" >&2; exit 64; }
shift
path="" filter="." title="" body="" label="" paginate=false
while [ $# -gt 0 ]; do
  case $1 in
    --paginate) paginate=true ;;
    --silent) ;;
    --jq) filter=$2; shift ;;
    -f | -F)
      case $2 in
        title=*) title=${2#title=} ;;
        body=*) body=${2#body=} ;;
        "labels[]="*) label=${2#"labels[]="} ;;
        *) echo "the stand-in gh doesn't know the field $2" >&2; exit 64 ;;
      esac
      shift ;;
    -*) echo "the stand-in gh doesn't know $1" >&2; exit 64 ;;
    *) path=$1 ;;
  esac
  shift
done
echo "$path" >> "$GH_STORE/calls"
now=$(($(wc -l < "$GH_STORE/writes") + 100))
if [ -n "$label" ]; then
  [ ! -e "$GH_STORE/refuse-label" ] || { echo "gh: Resource not accessible by integration (HTTP 403)" >&2; exit 1; }
  number=${path#*/issues/}
  jq --arg l "$label" --argjson n "${number%/labels}" 'map(if .number == $n then .labels += [{name: $l}] else . end)' \
    "$GH_STORE/issues.json" > "$GH_STORE/new"
  mv "$GH_STORE/new" "$GH_STORE/issues.json"
  exit 0
fi
if [ -n "$body" ]; then
  [ ! -e "$GH_STORE/refuse-writes" ] || { printf '{"status":"403"}'; echo "gh: Resource not accessible by integration (HTTP 403)" >&2; exit 1; }
  if [ -n "$title" ]; then
    echo "issue" >> "$GH_STORE/writes"
    jq --arg t "$title" --arg b "$body" --argjson n "$now" \
      '. + [{number: $n, title: $t, body: $b, user: {login: "github-actions[bot]"}, labels: []}]' \
      "$GH_STORE/issues.json" > "$GH_STORE/new"
    mv "$GH_STORE/new" "$GH_STORE/issues.json"
  else
    number=${path#*/issues/}
    echo "comment ${number%/comments}" >> "$GH_STORE/writes"
    jq --arg b "$body" '. + [{body: $b, user: {login: "github-actions[bot]"}}]' "$GH_STORE/comments.json" > "$GH_STORE/new"
    mv "$GH_STORE/new" "$GH_STORE/comments.json"
  fi
  printf '%s' "$body" > "$GH_STORE/last"
  jq -rn --argjson n "$now" "{number: \$n, html_url: \"https://github.example/written/\(\$n)\"} | $filter"
  exit 0
fi
case $path in
  */actions/runs/*/jobs\?*) list=jobs.json ;;
  */issues\?*) list=issues.json ;;
  */issues/*/comments\?*) list=comments.json ;;
  */labels/nightly-failure)
    [ ! -e "$GH_STORE/no-label" ] || { echo "gh: Not Found (HTTP 404)" >&2; exit 1; }
    exit 0 ;;
  *) echo "gh: Not Found (HTTP 404)" >&2; exit 1 ;;
esac
[ ! -e "$GH_STORE/unread-$list" ] || { echo "gh: Server Error (HTTP 502)" >&2; exit 1; }
if [ "$list" = jobs.json ]; then
  jq -r "$filter" "$GH_STORE/$list"
  exit 0
fi
# asked <name> <default>: a value in the path's query.
asked() {
  local value
  value=$(tr '?&' '\n\n' <<< "$path" | sed -n "s/^$1=//p")
  echo "${value:-$2}"
}
jq -c --arg list "$list" --arg state "$(asked state open)" --argjson size "$(asked per_page 30)" --argjson paginate "$paginate" '
  (if $list == "issues.json" then map(select($state == "all" or (.state // "open") == $state)) | sort_by(-.number) else . end) as $all
  | ([$size, 100] | min) as $size
  | range(0; if $paginate then [($all | length), 1] | max else 1 end; $size) as $at
  | $all[$at:$at + $size]' "$GH_STORE/$list" | jq -r "$filter"
EOF
chmod +x "$work/bin/gh"

# fresh <what>: a repository with no issue.
fresh() {
  case_name=$1
  export GH_STORE="$work/store"
  rm -rf "$GH_STORE"
  mkdir "$GH_STORE"
  echo '[]' > "$GH_STORE/issues.json"
  echo '[]' > "$GH_STORE/comments.json"
  : > "$GH_STORE/writes"
  : > "$GH_STORE/calls"
}

# job <system> <conclusion> <read step's conclusion> <install step's, or "" for
# none>
job() {
  jq -n --arg n "published-install ($1)" --arg c "$2" --arg r "$3" --arg i "$4" \
    --arg read "$read_step" --arg install "$install_step" --argjson id "$((${#1} + 7000))" \
    '{id: $id, name: $n, status: "completed", conclusion: $c, steps: [
      {name: "Set up job", conclusion: "success"},
      {name: $read, conclusion: $r},
      {name: $install, conclusion: (if $i == "" then null else $i end)}]}'
}

# jobs <ubuntu's> <macos's>: what the run's jobs did. The issue job itself is
# listed too, still going.
jobs() {
  local each=()
  local name=ubuntu-24.04 did
  for did in "$1" "$2"; do
    case $did in
      passed) each+=("$(job "$name" success success success)") ;;
      install) each+=("$(job "$name" failure success failure)") ;;
      unread) each+=("$(job "$name" failure failure skipped)") ;;
      setup) each+=("$(job "$name" failure skipped skipped)") ;;
      later) each+=("$(job "$name" failure success success)") ;;
      lost) each+=("$(job "$name" failure success "")") ;;
      cancelled) each+=("$(job "$name" cancelled success cancelled)") ;;
    esac
    name=macos-latest
  done
  printf '%s\n' "${each[@]}" '{"id": 1, "name": "tell-maintainers", "status": "in_progress", "conclusion": null, "steps": []}' |
    jq -s '{jobs: .}' > "$GH_STORE/jobs.json"
}

# run [event] [attempt]: runs the script as the workflow does. Its exit goes to
# $code. Its two outputs are kept apart, as Actions reads them, so a line one
# leaves unended isn't ended by the other.
run() {
  code=0
  if [ ! -x "$script" ]; then
    code=127
    return
  fi
  env PATH="$work/bin:$PATH" GH_TOKEN=not-real GITHUB_EVENT_NAME="${1:-schedule}" \
    GITHUB_REPOSITORY=example/repo GITHUB_RUN_ID=4242 GITHUB_RUN_ATTEMPT="${2:-1}" GITHUB_SERVER_URL=https://github.example \
    READ_GITHUB_WAITS="0 0" "$script" > "$work/stdout" 2> "$work/stderr" || code=$?
  cat "$work/stdout" "$work/stderr" > "$work/out"
}

writes() { cat "$GH_STORE/writes"; }
wrote() {
  [ "$(writes)" = "$1" ] || fail "it wrote '$(writes | tr '\n' ',')', not '$(tr '\n' ',' <<< "$1")'"
}
ends() { [ "$code" -eq "$1" ] || fail "it exited $code, not $1: $(cat "$work/out" 2> /dev/null)"; }
says() { grep -Fq -- "$1" "$GH_STORE/last" 2> /dev/null || fail "what it wrote doesn't say '$1'"; }
omits() { ! grep -Fq -- "$1" "$GH_STORE/last" 2> /dev/null || fail "what it wrote says '$1'"; }

fresh "a failed run opens an issue"
jobs install passed
run
if [ "$(writes)" != issue ]; then
  fail "nothing in the repository tells anyone when that run fails: no issue was opened"
fi
ends 0
says "**The install failed.**"
says "https://github.example/example/repo/actions/runs/4242/attempts/1"
says "/job/7012): the install failed"
says "published-install (macos-latest)"
says ": passed"
omits "couldn't be read"
[ "$(jq -r '.[0].title' "$GH_STORE/issues.json")" = "The daily published-install run failed" ] || fail "the title is another"
[ "$(jq -r '.[0].labels[0].name' "$GH_STORE/issues.json")" = nightly-failure ] || fail "the label is another"

case_name="a second failed run adds to the open issue"
jobs install install
run
ends 0
wrote $'issue\ncomment 100'
says "**The install failed.**"

case_name="a green run after a failure says so"
jobs passed passed
run
ends 0
wrote $'issue\ncomment 100\ncomment 100'
says "passes again"
says "https://github.example/example/repo/actions/runs/4242/attempts/1"

case_name="a second green run says nothing more"
run
ends 0
wrote $'issue\ncomment 100\ncomment 100'

case_name="a failure after a green run is added"
jobs passed install
run
ends 0
wrote $'issue\ncomment 100\ncomment 100\ncomment 100'

fresh "a green run right after the issue opened says so"
jobs install install
run
jobs passed passed
run
ends 0
wrote $'issue\ncomment 100'

fresh "a green run with no issue open writes nothing"
jobs passed passed
run
ends 0
wrote ""

# A run started again by hand keeps its number and the schedule event.
fresh "a second attempt that passes says so, with its own link"
jobs install passed
run schedule 1
says "/runs/4242/attempts/1)"
jobs passed passed
run schedule 2
ends 0
wrote $'issue\ncomment 100'
says "passes again"
says "/runs/4242/attempts/2)"
omits "/attempts/1"

for lost in no-label refuse-label; do
  fresh "the issue is opened with the label lost: $lost"
  touch "$GH_STORE/$lost"
  jobs install passed
  run
  ends 0
  wrote issue
  [ "$(jq '.[0].labels | length' "$GH_STORE/issues.json")" -eq 0 ] || fail "it has a label"
  run
  ends 0
  wrote $'issue\ncomment 100'
done

fresh "GitHub couldn't be read"
jobs unread unread
run
ends 0
wrote issue
says "**GitHub couldn't be read.**"
says "says nothing about the install"
omits "install failed"

fresh "one system failed to install and the other couldn't read GitHub"
jobs unread install
run
ends 0
says "**The install failed.**"
says "GitHub couldn't be read after several tries"

fresh "a step before the install failed"
jobs setup passed
run
ends 0
says "**The run didn't pass, but no install was seen to fail.**"
says "a step before the install failed, so nothing was installed"
omits "the install failed;"

fresh "a step after the install failed"
jobs later passed
run
ends 0
says "**The run didn't pass, but no install was seen to fail.**"
says "the install passed, but a later step of the job failed"
omits "nothing was installed"

fresh "a runner lost during the install"
jobs lost passed
run
ends 0
says "**The run didn't pass, but no install was seen to fail.**"
says "the job didn't finish"
omits "nothing was installed"
omits "install failed"

fresh "a job that was stopped"
jobs cancelled passed
run
ends 0
says "the job didn't finish"
omits "install failed"

for refused in issue comment; do
  fresh "a failed write of the $refused"
  jobs install passed
  [ "$refused" = issue ] || run
  before=$(writes)
  touch "$GH_STORE/refuse-writes"
  run
  ends 1
  wrote "$before"
  grep -q '^::error::' "$work/out" || fail "it doesn't say the write failed"
done

for list in jobs issues comments; do
  fresh "the $list can't be read"
  jobs install passed
  if [ "$list" = comments ]; then
    run
    jobs passed passed
  fi
  before=$(writes)
  touch "$GH_STORE/unread-$list.json"
  : > "$GH_STORE/calls"
  run
  ends 1
  wrote "$before"
  [ "$(grep -c "/$list?" "$GH_STORE/calls")" -eq 3 ] || fail "it didn't try three times"
done

for event in pull_request pull_request_target workflow_dispatch workflow_run release push ""; do
  fresh "the event '$event'"
  jobs install install
  if [ -n "$event" ]; then
    run "$event"
  else
    run " "
  fi
  [ "$code" -ne 0 ] || fail "it wasn't refused"
  wrote ""
  [ ! -s "$GH_STORE/calls" ] || fail "it called gh"
done

# Anyone can open an issue with the same title and marker, or comment that the
# run is green.
fresh "someone else's look-alike isn't the issue"
jobs install passed
run
jq '[.[0] | .number = 7 | .user.login = "someone"]' "$GH_STORE/issues.json" > "$GH_STORE/new"
mv "$GH_STORE/new" "$GH_STORE/issues.json"
run
ends 0
wrote $'issue\nissue'

fresh "a pull request isn't the issue"
jobs install passed
run
jq '[.[0] | .pull_request = {url: "x"}]' "$GH_STORE/issues.json" > "$GH_STORE/new"
mv "$GH_STORE/new" "$GH_STORE/issues.json"
run
ends 0
wrote $'issue\nissue'

fresh "someone else's green comment doesn't count"
jobs install passed
run
jobs passed passed
run
jq '[.[0] | .user.login = "someone"]' "$GH_STORE/comments.json" > "$GH_STORE/new"
mv "$GH_STORE/new" "$GH_STORE/comments.json"
run
ends 0
wrote $'issue\ncomment 100\ncomment 100'

fresh "a failure after a person closed the issue opens another"
jobs install passed
run
jq '.[0] |= (.number = 7 | .state = "closed")' "$GH_STORE/issues.json" > "$GH_STORE/new"
mv "$GH_STORE/new" "$GH_STORE/issues.json"
run
ends 0
wrote $'issue\nissue'

fresh "of two open issues the older one is used"
jobs install passed
run
jq '. + [.[0] | .number = 7]' "$GH_STORE/issues.json" > "$GH_STORE/new"
mv "$GH_STORE/new" "$GH_STORE/issues.json"
run
ends 0
wrote $'issue\ncomment 7'

# The bot opens other issues too. A hundred newer ones fill the first page.
fresh "an issue on the second page is found"
jobs install passed
run
jq '. + [range(200; 300) as $n | .[0] | .number = $n | .title = "Another" | .body = "another"]' "$GH_STORE/issues.json" > "$GH_STORE/new"
mv "$GH_STORE/new" "$GH_STORE/issues.json"
run
ends 0
wrote $'issue\ncomment 100'

# A hundred failed runs fill the first page of comments, and the green run said
# so on the second.
fresh "a green comment on the second page counts"
jobs install passed
run
run
jobs passed passed
run
jq '[range(100) as $n | .[0]] + .[1:]' "$GH_STORE/comments.json" > "$GH_STORE/new"
mv "$GH_STORE/new" "$GH_STORE/comments.json"
run
ends 0
wrote $'issue\ncomment 100\ncomment 100'

# Each of the two ways to find it works without the other, and neither needs
# the label.
for lost in 'title = "Install is broken"' 'body = "rewritten"'; do
  fresh "the issue is found with its $lost"
  jobs install passed
  run
  jq "[.[0] | .labels = [] | .$lost]" "$GH_STORE/issues.json" > "$GH_STORE/new"
  mv "$GH_STORE/new" "$GH_STORE/issues.json"
  run
  ends 0
  wrote $'issue\ncomment 100'
done

# shellcheck disable=SC2016 # the planted text is meant to stay unexpanded
planted='$(touch planted) `touch planted` ${{ github.token }} @someone ::error::planted'
fresh "text a job could have made up"
jobs install passed
jq --arg p "$planted" '.jobs[0].steps += [{name: $p, conclusion: "failure"}] | .jobs += [.jobs[0] | .name = $p | .id = 9 | .conclusion = "failure"]' \
  "$GH_STORE/jobs.json" > "$GH_STORE/new"
mv "$GH_STORE/new" "$GH_STORE/jobs.json"
(cd "$work" && run)
wrote issue
omits planted
omits @someone
! grep -q planted "$work/out" || fail "its output repeats the text"
[ ! -e "$work/planted" ] || fail "it ran the text"

fresh "a run without one of the two jobs"
jobs install passed
jq '.jobs |= map(select(.name != "published-install (macos-latest)"))' "$GH_STORE/jobs.json" > "$GH_STORE/new"
mv "$GH_STORE/new" "$GH_STORE/jobs.json"
run
ends 1
wrote ""

for going in queued in_progress; do
  fresh "a job that hasn't ended: $going"
  jobs install passed
  jq --arg s "$going" '.jobs[0] |= (.status = $s | .conclusion = null)' "$GH_STORE/jobs.json" > "$GH_STORE/new"
  mv "$GH_STORE/new" "$GH_STORE/jobs.json"
  run
  ends 1
  wrote ""
  [ "$(grep -c '/jobs?' "$GH_STORE/calls")" -eq 3 ] || fail "it didn't try three times"
done

case_name="the workflow's names"
# part <job>: the job's lines in the workflow.
part() { awk -v job="  $1:" '/^  [a-z-]+:$/ { on = ($0 == job) } on' "$workflow"; }
for step in "$read_step" "$install_step"; do
  grep -Fxq "      - name: $step" "$workflow" || fail "the workflow has no step '$step'"
  grep -Fq "\"$step\"" "$script" 2> /dev/null || fail "the script doesn't look for '$step'"
done
# shellcheck disable=SC2016 # the workflow's own expression, unexpanded
grep -Fxq '    name: published-install (${{ matrix.os }})' "$workflow" || fail "the jobs have another name"
part published-install | grep -Fxq '        os: [ubuntu-24.04, macos-latest]' || fail "the systems are others"
grep -Fxq 'systems="ubuntu-24.04 macos-latest"' "$script" 2> /dev/null || fail "the script looks for other systems"

case_name="who may write"
[ "$(sed -n '/^permissions:$/,/^$/p' "$workflow")" = $'permissions:\n  contents: read' ] || fail "the workflow's own permissions are more than contents: read"
[ -n "$(part published-install)" ] || fail "the workflow has no job published-install"
! part published-install | grep -q 'permissions:' || fail "the install jobs set permissions of their own"
[ "$(grep -c ': write' "$workflow")" -eq 1 ] || fail "more than one write permission is given"
part tell-maintainers | grep -Fxq '      issues: write' || fail "tell-maintainers can't write issues"
part tell-maintainers | grep -Fxq '      actions: read' || fail "tell-maintainers can't read how the install jobs ended"
part tell-maintainers | grep -Fxq '    needs: published-install' || fail "tell-maintainers doesn't wait for the install jobs"
part tell-maintainers | grep -Fxq '        run: packaging/install-run-issue.sh' || fail "tell-maintainers doesn't run the script"
# The workflow's own and tell-maintainers', however another job's are written.
[ "$(grep -v '^ *#' "$workflow" | grep -c permissions)" -eq 2 ] || fail "a job other than tell-maintainers sets permissions"
# shellcheck disable=SC2016 # the workflow's own expression, unexpanded
part tell-maintainers | grep -Fxq '    if: ${{ always() && github.event_name == '"'schedule'"' }}' || fail "tell-maintainers isn't held to the schedule"

[ "$status" -ne 0 ] || echo "install-run-issue_test: every check passed"
exit "$status"
