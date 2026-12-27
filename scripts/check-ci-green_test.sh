#!/usr/bin/env bash
# check-ci-green_test.sh - tests for check-ci-green.sh
# Runs the check in a scratch repository with a list of its own, then with the
# list prepare-release.yml really has, against a stand-in gh that answers from
# files. Last it holds that list to ci.yml's jobs, with
# check-release-required-checks.sh. Nothing here reaches the network.
#
# Usage: bash scripts/check-ci-green_test.sh (from anywhere)
# Needs: yq (mikefarah v4); jq, which the stand-in gh runs the check's own
# filters with; git.
set -u

root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
failures=0
pass() { echo "PASS: $1"; }
fail() { echo "FAIL: $1"; failures=$((failures + 1)); }

for program in yq jq git; do
  if ! command -v "$program" >/dev/null; then
    echo "check-ci-green_test: $program is required" >&2
    exit 2
  fi
done

git init -q "$work/repo"
git -C "$work/repo" -c user.name=test -c user.email=test@example.com -c commit.gpgsign=false \
  -c core.hooksPath=/dev/null commit -q --allow-empty -m first
head=$(git -C "$work/repo" rev-parse HEAD)
mkdir -p "$work/repo/.github/workflows" "$work/bin" "$work/data"
list="$work/repo/.github/workflows/prepare-release.yml"

# The stand-in gh answers two reads: ci.yml's push runs on this commit, from
# <data>/runs.json, and one run's jobs, from <data>/<run>.json. With no such
# file it fails as gh does.
cat >"$work/bin/gh" <<'EOF'
#!/usr/bin/env bash
if [ "$#" -ne 4 ] || [ "$1" != api ] || [ "$3" != --jq ]; then
  echo "the stand-in gh was run another way: $*" >&2
  exit 64
fi
case "$2" in
  "repos/o/r/actions/workflows/ci.yml/runs?head_sha=$HEAD_SHA&branch=main&event=push&per_page=100") file=runs ;;
  "repos/o/r/actions/runs/"*"/jobs?filter=latest&per_page=100")
    file=${2#repos/o/r/actions/runs/}
    file=${file%%/*} ;;
  *) echo "the stand-in gh was asked for $2" >&2; exit 64 ;;
esac
if [ ! -f "$GH_DATA/$file.json" ]; then
  echo "gh: Bad Gateway (HTTP 502)" >&2
  exit 1
fi
exec jq -r "$4" "$GH_DATA/$file.json"
EOF
chmod +x "$work/bin/gh"

# runs <id>...: the runs of ci.yml on the commit, in the order given.
runs() {
  rm -f "$work/data"/*.json
  printf '%s\n' "$@" | jq -s '{workflow_runs: map({id: .})}' >"$work/data/runs.json"
}
# jobs <run> <name>=<conclusion, or a state with no conclusion yet>...
jobs() {
  local run=$1 entry
  shift
  for entry in "$@"; do
    jq -n --arg name "${entry%=*}" --arg is "${entry##*=}" \
      'if $is | IN("queued", "in_progress") then {name: $name, status: $is, conclusion: null}
       else {name: $name, status: "completed", conclusion: $is} end'
  done | jq -s '{jobs: .}' >"$work/data/$run.json"
}
# names <line>...: the list in prepare-release.yml.
names() {
  printf '%s\n' "$@" | jq -Rs '{jobs: {release: {with: {"required-checks": .}}}}' >"$list"
}

# expect <label> <exit> <a line the output has to match>
expect() {
  local out got
  out=$(cd "$work/repo" && PATH="$work/bin:$PATH" GH_DATA="$work/data" HEAD_SHA=$head \
    GITHUB_REPOSITORY=o/r bash "$root/scripts/check-ci-green.sh" 2>&1)
  got=$?
  if [ "$got" -eq "$2" ] && grep -qE -- "$3" <<<"$out"; then pass "$1"
  else fail "$1: exit $got, want $2 and /$3/; output: $out"; fi
}

names ui 'core (ubuntu-latest)'
runs 10
jobs 10 ui=success 'core (ubuntu-latest)=success'
expect "every job green" 0 "is green on $head$"
jobs 10 ui=success 'core (ubuntu-latest)=success' other=failure
expect "a job the list doesn't name stops nothing" 0 "is green on $head$"

for result in failure cancelled skipped timed_out neutral action_required startup_failure stale \
  queued in_progress; do
  jobs 10 ui=success "core (ubuntu-latest)=$result"
  expect "a job that's $result" 1 "core \(ubuntu-latest\) isn't green on $head: $result$"
done
jobs 10 ui=success
expect "a job that isn't there yet" 1 "core \(ubuntu-latest\) isn't green on $head: no result$"
jobs 10 ui=success 'core (ubuntu-latest) =success' 'core=success'
expect "a job with nearly the name" 1 "core \(ubuntu-latest\) isn't green on $head: no result$"
jobs 10 ui=failure 'core (ubuntu-latest)=failure'
expect "the first of two red jobs is named" 1 "ui isn't green"
expect "the second of two red jobs is named" 1 "core \(ubuntu-latest\) isn't green"
expect "a refusal links the run" 1 "see https://github\.com/o/r/actions/runs/10;"

runs 9 11 10
jobs 9 ui=success 'core (ubuntu-latest)=success'
jobs 10 ui=success 'core (ubuntu-latest)=success'
jobs 11 ui=success 'core (ubuntu-latest)=failure'
expect "the newest run counts, red after green" 1 "isn't green on $head: failure$"
jobs 9 ui=failure 'core (ubuntu-latest)=failure'
jobs 11 ui=success 'core (ubuntu-latest)=success'
expect "the newest run counts, green after red" 0 "is green on $head$"

echo '{"workflow_runs": []}' >"$work/data/runs.json"
expect "a commit ci.yml never ran on for main" 1 "ci\.yml never ran on $head for a push to main.*another branch is always refused"
rm "$work/data/runs.json"
expect "runs that can't be read" 1 "couldn't read ci\.yml's runs"
runs 12
expect "jobs that can't be read" 1 "couldn't read ci\.yml's jobs"

echo '{"jobs": {"release": {}}}' >"$list"
expect "no list" 2 "names no required-checks"
rm "$list"
expect "no prepare-release.yml" 2 "names no required-checks"

# The list as it really is: it's found where the check looks for it, every name
# on it is asked for, and all of them green is a pass.
cp "$root/.github/workflows/prepare-release.yml" "$list"
real=()
while read -r name; do
  [ -n "$name" ] && real+=("$name")
done < <(yq '.jobs.release.with."required-checks"' "$list")
runs 13
jobs 13 "${real[@]/%/=success}"
expect "prepare-release.yml's own list, all green" 0 "is green on $head$"
for name in "${real[@]}"; do
  others=()
  for other in "${real[@]}"; do
    [ "$other" = "$name" ] || others+=("$other=success")
  done
  jobs 13 "${others[@]}" "$name=failure"
  expect "prepare-release.yml's own list, $name red" 1 "check-ci-green: .* isn't green on $head: failure$"
done

# listed <ci.yml> <list> [<jobs left out>]: what's wrong between the workflow's
# jobs and the list. A job that's neither listed nor left out with a reason would
# be green or red with nobody asking, and a line that's no job of ci.yml would
# refuse every release. check-release-required-checks.sh knows the rule. It's
# given a folder with ci.yml as the only workflow, since the check here reads no
# other one's jobs.
unlisted="$work/unlisted-now.txt"
: >"$unlisted"
if [ -e "$root/.github/workflows/release-unlisted-jobs.txt" ]; then
  cat "$root/.github/workflows/release-unlisted-jobs.txt" >"$unlisted"
fi
listed() {
  local only
  only=$(mktemp -d "$work/only.XXXXXX")
  cp "$1" "$only/ci.yml"
  cp "${3:-$unlisted}" "$only/release-unlisted-jobs.txt"
  bash "$root/scripts/check-release-required-checks.sh" "$2" "$only" 2>&1
}
if found=$(listed "$root/.github/workflows/ci.yml" "$list"); then
  pass "prepare-release.yml's own list is every job of ci.yml that isn't left out"
else
  fail "prepare-release.yml's list isn't ci.yml's jobs: $found"
fi
yq '.jobs.added = {"runs-on": "ubuntu-latest"}' "$root/.github/workflows/ci.yml" >"$work/ci.yml"
if listed "$work/ci.yml" "$list" >/dev/null; then fail "planted: a job of ci.yml that isn't listed"
else pass "planted: a job of ci.yml that isn't listed"; fi
# Added to the jobs left out today, which the copy of ci.yml still has.
{ cat "$unlisted"; printf '\nadded: runs only on pull requests\n'; } >"$work/unlisted.txt"
if found=$(listed "$work/ci.yml" "$list" "$work/unlisted.txt"); then pass "a job of ci.yml left out with a reason"
else fail "a job of ci.yml left out with a reason: $found"; fi
yq '.jobs.added.strategy.matrix.os = ["a", "b"]' "$work/ci.yml" >"$work/matrix.yml"
yq '.jobs.release.with."required-checks" += "added (a)\nadded (b)\n"' "$list" >"$work/list.yml"
if found=$(listed "$work/matrix.yml" "$work/list.yml"); then pass "a matrix job listed by the names GitHub shows"
else fail "a matrix job listed by the names GitHub shows: $found"; fi
yq '.jobs.release.with."required-checks" += "ci.yml: ui\n"' "$list" >"$work/list.yml"
if listed "$root/.github/workflows/ci.yml" "$work/list.yml" >/dev/null; then fail "planted: a line that's no job of ci.yml"
else pass "planted: a line that's no job of ci.yml"; fi
yq '.jobs.release.with."required-checks" += "Release required checks\n"' "$list" >"$work/list.yml"
if listed "$root/.github/workflows/ci.yml" "$work/list.yml" >/dev/null; then fail "planted: a job of another workflow"
else pass "planted: a job of another workflow"; fi

(cd "$work/repo" && env -u GITHUB_REPOSITORY bash "$root/scripts/check-ci-green.sh") >/dev/null 2>&1
got=$?
if [ "$got" -eq 2 ]; then pass "no repository named"; else fail "no repository named: exit $got, want 2"; fi
(cd "$work/repo" && GITHUB_REPOSITORY=o/r bash "$root/scripts/check-ci-green.sh" 1.2.3) >/dev/null 2>&1
got=$?
if [ "$got" -eq 2 ]; then pass "an argument it doesn't take"; else fail "an argument it doesn't take: exit $got, want 2"; fi

if [ "$failures" -eq 0 ]; then
  echo "check-ci-green_test: all cases passed"
else
  echo "check-ci-green_test: $failures case(s) failed"
  exit 1
fi
