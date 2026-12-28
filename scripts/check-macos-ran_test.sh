#!/usr/bin/env bash
# check-macos-ran_test.sh - tests for check-macos-ran.sh and the job that runs it
# First it reads the repository's own ci.yml: the job macos-ran has to be there,
# run on pull requests, wait for every other job, go on when one of them failed,
# stop when the run is cancelled, and hand their results to the script. Then it
# takes each of those out of a copy, in turn, and expects the copy to be refused.
# Last it runs the job's own command, as ci.yml has it, on made-up results with
# a stand-in gh.
#
# Usage: bash scripts/check-macos-ran_test.sh (from anywhere)
# Needs yq (mikefarah v4) and jq.
# The expressions of a workflow are literal ${{ }} on purpose.
# shellcheck disable=SC2016
set -u

root=$(cd "$(dirname "$0")/.." && pwd)
ci="$root/.github/workflows/ci.yml"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
failures=0
pass() { echo "PASS: $1"; }
fail() { echo "FAIL: $1"; failures=$((failures + 1)); }

# faults <ci.yml>: one line for each way its macos-ran doesn't protect a pull
# request, and nothing when it does.
faults() {
  yq -o=json '.' "$1" | jq -r '
    .jobs as $jobs | $jobs["macos-ran"] as $job
    | if $job == null then "there is no job macos-ran" else
        (($jobs | keys) - ["macos-ran"] - ([$job.needs] | flatten) | .[] | "it doesn'"'"'t wait for \(.)"),
        (if ($job.if // "null" | sub("^\\$\\{\\{\\s*"; "") | sub("\\s*\\}\\}$"; "")) != "github.event_name == '"'"'pull_request'"'"' && !cancelled()"
          then "its condition is \($job.if)" else empty end),
        (if [$job, $job.steps[]] | any(.["continue-on-error"] // false | . != false) then "a failure of it can be let off" else empty end),
        ([$job.steps[] | select((.run // "" | sub("\\s+$"; "")) == "bash scripts/check-macos-ran.sh")] as $runs
          | if ($runs | length) != 1 then "no step of it runs the script alone"
            elif $runs[0] | has("if") then "the step that runs the script has a condition"
            else $runs[0].env as $env
              | {NEEDS: "${{ toJSON(needs) }}", PR: "${{ github.event.pull_request.number }}", GH_TOKEN: "${{ github.token }}"}
              | to_entries[] | select($env[.key] != .value) | "the script isn'"'"'t given \(.key)" end),
        (if $job.permissions["pull-requests"] != "read" then "it can'"'"'t read the pull request" else empty end)
      end'
}

# Without the protection, everything below has nothing to test.
found=$(faults "$ci")
if [ -n "$found" ]; then
  while IFS= read -r line; do
    fail "a ready pull request can show green although its macOS jobs never ran: in ci.yml's macos-ran, $line"
  done <<<"$found"
  echo "check-macos-ran_test: $failures case(s) failed"
  exit 1
fi
pass "ci.yml's macos-ran waits for every other job and hands their results to the script"

# refused <label> <what faults has to say> <yq edit of ci.yml>
refused() {
  local found
  yq "$3" "$ci" >"$work/ci.yml"
  found=$(faults "$work/ci.yml")
  if [ "$found" = "$2" ]; then pass "$1 is refused"; else fail "$1: want '$2', got '$found'"; fi
}
refused "ci.yml without the job" "there is no job macos-ran" 'del(.jobs.macos-ran)'
refused "a new job it doesn't wait for" "it doesn't wait for planted" '.jobs.planted = {"runs-on": "ubuntu-latest"}'
for job in core-macos desktop-macos install-route-macos; do
  refused "the job without $job in its needs" "it doesn't wait for $job" "del(.jobs.macos-ran.needs[] | select(. == \"$job\"))"
done
refused "the job without a condition, skipped as soon as one job fails" "its condition is null" 'del(.jobs.macos-ran.if)'
refused "always(), which goes on in a cancelled run" "its condition is github.event_name == 'pull_request' && always()" \
  '.jobs.macos-ran.if = "github.event_name == '"'pull_request'"' && always()"'
refused "a job let off by continue-on-error" "a failure of it can be let off" '.jobs.macos-ran.continue-on-error = true'
refused "a step let off by continue-on-error" "a failure of it can be let off" '(.jobs.macos-ran.steps[] | select(.run // "" | contains("check-macos-ran.sh"))).continue-on-error = true'
refused "a command that swallows the script's failure" "no step of it runs the script alone" \
  '(.jobs.macos-ran.steps[] | select(.run // "" | contains("check-macos-ran.sh"))).run = "bash scripts/check-macos-ran.sh || true"'
refused "a condition on the step" "the step that runs the script has a condition" '(.jobs.macos-ran.steps[] | select(.run // "" | contains("check-macos-ran.sh"))).if = "false"'
refused "a job that doesn't pass the results on" "the script isn't given NEEDS" 'del((.jobs.macos-ran.steps[] | select(.run // "" | contains("check-macos-ran.sh"))).env.NEEDS)'
refused "a token that can't read the pull request" "it can't read the pull request" 'del(.jobs.macos-ran.permissions.pull-requests)'

# --- what the job does with the results ---------------------------------------
# The stand-in gh answers the pull request's draft state with what $ANSWERS
# holds, one line a call: true, false, or anything else for an error. It answers
# nothing but that read.
mkdir "$work/bin"
cat >"$work/bin/gh" <<'EOF'
#!/usr/bin/env bash
if [ "$*" != "api repos/tsukumogami/bunki/pulls/520 --jq .draft" ]; then
  echo "unexpected: gh $*" >&2
  exit 1
fi
echo asked >>"$ASKED"
answer=$(sed -n "$(grep -c . "$ASKED")p" "$ANSWERS")
case "$answer" in
  true | false) echo "$answer" ;;
  empty) ;;
  *) echo "gh: $answer" >&2; exit 1 ;;
esac
EOF
chmod +x "$work/bin/gh"
command=$(yq '.jobs.macos-ran.steps[] | select(.run // "" | contains("check-macos-ran.sh")) | .run' "$ci")

# results <skipped jobs> [<failed jobs>]: the needs of the real job as GitHub
# hands them over, every other job passed.
results() {
  yq -o=json '.jobs.macos-ran.needs' "$ci" | jq --arg skipped "$1" --arg failed "${2:-}" '
    map({key: ., value: {outputs: {}, result: (
      if IN($skipped | split(" ")[]) then "skipped" elif IN($failed | split(" ")[]) then "failure" else "success" end)}})
    | from_entries'
}

# runs <label> <want exit> <reads of the state> <pattern of the output> <needs> [<gh's answers>...]
runs() {
  local label=$1 want=$2 reads=$3 pattern=$4 needs=$5 out got asked
  shift 5
  : >"$work/asked"
  printf '%s\n' "$@" >"$work/answers"
  out=$(cd "$root" && PATH="$work/bin:$PATH" ASKED="$work/asked" ANSWERS="$work/answers" NEEDS="$needs" PR=520 \
    GH_TOKEN=none GITHUB_REPOSITORY=tsukumogami/bunki GITHUB_RUN_ID=77 CHECK_MACOS_RAN_PAUSE=0 bash -e -c "$command" 2>&1)
  got=$?
  asked=$(grep -c . "$work/asked")
  if [ "$got" -ne "$want" ] || [ "$asked" -ne "$reads" ]; then
    fail "$label: exit $got after $asked reads, want $want after $reads; output: $out"
  elif ! grep -qE -- "$pattern" <<<"$out"; then
    fail "$label: the output doesn't match /$pattern/: $out"
  else
    pass "$label"
  fi
}
macos="core-macos desktop-macos install-route-macos"
rerun='^::error.*gh run rerun 77 --repo tsukumogami/bunki'
runs "a run with every job passed is green and asks nothing" 0 0 "No job was skipped" "$(results "")"
runs "a draft's skipped macOS jobs are green" 0 1 "is a draft" "$(results "$macos")" true
runs "a pull request that's ready by now is red and says to re-run the whole run" 1 1 "$rerun.*whole run" "$(results "$macos")" false
for job in $macos; do
  runs "the message names $job among the skipped jobs" 1 1 "^::error.*this run skipped [^.]*$job" "$(results "$macos")" false
  runs "$job skipped alone is red" 1 1 "^::error.*$job" "$(results "$job")" false
done
runs "a skipped job that isn't a macOS one counts too" 1 1 "^::error.*this run skipped desktop\\." "$(results desktop)" false
runs "a failed job is named, since a skipped one may only have waited for it" 1 1 "^::error.*page didn't.*its own run is enough" "$(results "$macos" page)" false
runs "a cancelled job is named too, as one that ran out of time" 1 1 "^::error.*page didn't" \
  "$(results "$macos" page | jq '.page.result = "cancelled"')" false
runs "a failed job alone isn't this job's to report" 0 0 "No job was skipped" "$(results "" ui)"
runs "one failed read is tried again" 0 2 "is a draft" "$(results "$macos")" "HTTP 502" true
runs "a state that can't be read is red and says why" 1 3 "^::error.*couldn't read.*HTTP 503" "$(results "$macos")" "HTTP 502" "HTTP 502" "HTTP 503"
runs "an answer that's no draft state is red" 1 3 "^::error.*couldn't read" "$(results "$macos")" empty empty empty
runs "no results at all is red" 1 0 "^::error.*NEEDS" ""
runs "empty results are red" 1 0 "^::error.*NEEDS" "{}"
runs "results of another shape are red" 1 0 "^::error.*NEEDS" '{"core-macos": "skipped"}'

if [ "$failures" -ne 0 ]; then
  echo "check-macos-ran_test: $failures case(s) failed"
  exit 1
fi
echo "check-macos-ran_test: all cases passed"
