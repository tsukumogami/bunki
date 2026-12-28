#!/usr/bin/env bash
# check-release-required-checks_test.sh - tests for check-release-required-checks.sh
# Runs the check on the repository's own workflows first, then on fixture
# workflow directories built in a scratch directory: a renamed job, a
# path-filtered workflow, a pull-request-only workflow, a tag-only push, a
# shared name, an empty list, matrix names (appended and substituted), a
# matrix built from an expression, a missing caller, an unreadable workflow,
# and the "<file>: <name>" lines the release dispatches: a path-filtered
# workflow with workflow_dispatch, one without it, a missing file, a job of
# another file, and jobs whose if: could skip them on a dispatch (an event
# test without workflow_dispatch, a gate on another job's output, a !=
# comparison) beside a gated job that lets a dispatch through. Then the other
# direction: a job of ci.yml the list doesn't hold, planted in the repository's
# own ci.yml and in fixtures, each of the list's own names taken out in turn,
# jobs whose names can't be known, a call of a reusable workflow, and the jobs
# left out on purpose, with and without a reason. Then a job of another workflow
# that takes a name on the list: planted in the repository's own release.yml and
# published-install.yml, then in fixtures for each kind of trigger and of name, and
# names that can't be known. Last it runs the step of prepare-release.yml that
# settles the commit to release, and holds the later jobs to that commit.
#
# Usage: bash scripts/check-release-required-checks_test.sh (from the repository root)
# Needs yq (mikefarah v4) and jq.
# Fixture workflows hold literal ${{ }} on purpose.
# shellcheck disable=SC2016
set -u

here=$(cd "$(dirname "$0")" && pwd)
check="$here/check-release-required-checks.sh"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
failures=0
pass() { echo "PASS: $1"; }
fail() { echo "FAIL: $1"; failures=$((failures + 1)); }

# expect <label> <want exit> <want output pattern or -> <dir>
# With exit 1 every line of the output has to match, so a case fails for its
# own fault and for nothing else.
expect() {
  local label=$1 want=$2 pattern=$3 d=$4 got out
  out=$(bash "$check" "$d/prepare-release.yml" "$d" 2>&1)
  got=$?
  if [ "$got" -ne "$want" ]; then
    fail "$label: exit $got, want $want; output: $out"
  elif [ "$pattern" != "-" ] && ! printf '%s\n' "$out" | grep -qE -- "$pattern"; then
    fail "$label: output does not match /$pattern/: $out"
  elif [ "$want" -eq 1 ] && printf '%s\n' "$out" | grep -vqE -- "$pattern"; then
    fail "$label: a line does not match /$pattern/: $out"
  else
    pass "$label"
  fi
}

# fixture <name> <required-checks lines, \n-separated> : a directory holding a
# caller with that list; workflows are added by the case.
fixture() {
  local d="$work/$1"
  mkdir -p "$d"
  {
    echo 'on: workflow_dispatch'
    echo 'jobs:'
    echo '  release:'
    echo '    uses: tsukumogami/shirabe/.github/workflows/release.yml@v0.65.0'
    echo '    with:'
    echo '      version: "1.0.0"'
    echo '      required-checks: |'
    printf '%b\n' "$2" | sed 's/^/        /'
  } >"$d/prepare-release.yml"
  printf '%s\n' "$d"
}

always_push='on:
  push:
    branches: [main]
  pull_request:
    branches: [main]
jobs:
  tests:
    name: Tests
    runs-on: ubuntu-latest
    steps: [{run: "true"}]
  lint:
    runs-on: ubuntu-latest
    steps: [{run: "true"}]'

# --- the repository's own list --------------------------------------------
root=$(cd "$here/.." && pwd)
if out=$(cd "$root" && bash "$check" 2>&1); then pass "the repository's own list matches its jobs"
else fail "the repository's own list: $out"; fi

# --- fixtures ----------------------------------------------------------------
d=$(fixture ok 'Tests\nlint')
printf '%s\n' "$always_push" >"$d/ci.yml"
expect "a named job and an unnamed job (by id) pass" 0 - "$d"

d=$(fixture renamed 'Tests\nlint\nUnit Tests')
printf '%s\n' "$always_push" >"$d/ci.yml"
expect "a renamed job is unknown" 1 "^unknown: 'Unit Tests'" "$d"

d=$(fixture filtered 'Tests\nlint\nDocs')
printf '%s\n' "$always_push" >"$d/ci.yml"
printf '%s\n' 'on: {push: {branches: [main], paths: ["docs/**"]}}' 'jobs: {docs: {name: Docs, runs-on: ubuntu-latest, steps: [{run: "true"}]}}' >"$d/docs.yml"
expect "a path-filtered push workflow does not count" 1 "^unknown: 'Docs'" "$d"

d=$(fixture ignored 'Tests\nlint\nDocs')
printf '%s\n' "$always_push" >"$d/ci.yml"
printf '%s\n' 'on: {push: {branches: [main], paths-ignore: ["src/**"]}}' 'jobs: {docs: {name: Docs, runs-on: ubuntu-latest, steps: [{run: "true"}]}}' >"$d/docs.yml"
expect "a paths-ignore push workflow does not count" 1 "^unknown: 'Docs'" "$d"

d=$(fixture pronly 'Tests\nlint\nPR Body')
printf '%s\n' "$always_push" >"$d/ci.yml"
printf '%s\n' 'on: pull_request' 'jobs: {body: {name: PR Body, runs-on: ubuntu-latest, steps: [{run: "true"}]}}' >"$d/pr.yml"
expect "a pull-request-only workflow does not count" 1 "^unknown: 'PR Body'" "$d"

d=$(fixture tags 'Tests\nlint\nBuild')
printf '%s\n' "$always_push" >"$d/ci.yml"
printf '%s\n' 'on: {push: {tags: ["v*"]}}' 'jobs: {build: {name: Build, runs-on: ubuntu-latest, steps: [{run: "true"}]}}' >"$d/release.yml"
expect "a tag-only push workflow does not count" 1 "^unknown: 'Build'" "$d"

d=$(fixture otherbranch 'Tests\nlint\nNightly')
printf '%s\n' "$always_push" >"$d/ci.yml"
printf '%s\n' 'on: {push: {branches: [develop]}}' 'jobs: {n: {name: Nightly, runs-on: ubuntu-latest, steps: [{run: "true"}]}}' >"$d/dev.yml"
expect "a push workflow on another branch does not count" 1 "^unknown: 'Nightly'" "$d"

d=$(fixture bare 'Tests\nlint\nAny')
printf '%s\n' "$always_push" >"$d/ci.yml"
printf '%s\n' 'on: [push, pull_request]' 'jobs: {any: {name: Any, runs-on: ubuntu-latest, steps: [{run: "true"}]}}' >"$d/any.yml"
expect "an unfiltered push (on: [push]) counts" 0 - "$d"

d=$(fixture shared 'Tests\nlint')
printf '%s\n' "$always_push" >"$d/ci.yml"
printf '%s\n' 'on: {push: {branches: [main]}}' 'jobs: {other: {name: Tests, runs-on: ubuntu-latest, steps: [{run: "true"}]}}' >"$d/other.yml"
expect "a name two always-run jobs share is ambiguous" 1 "^ambiguous: 'Tests' is the name of 2 .*, in ci.yml and other.yml;" "$d"

d=$(fixture empty '')
printf '%s\n' "$always_push" >"$d/ci.yml"
expect "an empty list fails" 1 "^empty: " "$d"

d=$(fixture appended 'Test (ubuntu-latest)\nTest (macos-latest)')
printf '%s\n' 'on: {push: {branches: [main]}}' 'jobs: {test: {name: Test, strategy: {matrix: {os: [ubuntu-latest, macos-latest]}}, runs-on: x, steps: [{run: "true"}]}}' >"$d/ci.yml"
expect "matrix values are appended to a name with no expression" 0 - "$d"

d=$(fixture appendedbare 'Test\nTest (ubuntu-latest)')
printf '%s\n' 'on: {push: {branches: [main]}}' 'jobs: {test: {name: Test, strategy: {matrix: {os: [ubuntu-latest]}}, runs-on: x, steps: [{run: "true"}]}}' >"$d/ci.yml"
expect "a matrix job's bare name is not a check name" 1 "^unknown: 'Test'" "$d"

d=$(fixture substituted 'Shard 1 of 2\nShard 2 of 2\nPart a\nPart b')
printf '%s\n' 'on: {push: {branches: [main]}}' 'jobs:' \
  '  s: {name: "Shard ${{ matrix.shard }} of 2", strategy: {matrix: {shard: [1, 2]}}, runs-on: x, steps: [{run: "true"}]}' \
  '  p: {name: "Part ${{matrix.part}}", strategy: {matrix: {include: [{part: a, idx: "0"}, {part: b, idx: "1"}]}}, runs-on: x, steps: [{run: "true"}]}' >"$d/ci.yml"
expect "matrix values are substituted into a name with an expression" 0 - "$d"

d=$(fixture dynamic 'Build (amd64)')
printf '%s\n' 'on: {push: {branches: [main]}}' 'jobs: {b: {name: "Build (${{ matrix.arch }})", strategy: {matrix: "${{ fromJSON(needs.p.outputs.m) }}"}, runs-on: x, steps: [{run: "true"}]}}' >"$d/ci.yml"
printf '%s\n' 'b: its names come from another job' >"$d/release-unlisted-jobs.txt"
expect "a name from an expression-built matrix can't be known" 1 "^unknown: 'Build \\(amd64\\)'" "$d"

d="$work/nocaller"; mkdir -p "$d"
expect "a missing caller is a usage error" 2 - "$d"

d=$(fixture broken 'Tests')
printf '%s\n' "$always_push" >"$d/ci.yml"
printf 'jobs: [unclosed\n' >"$d/bad.yml"
expect "an unreadable workflow is exit 2, never a pass" 2 "cannot read" "$d"

# --- "<file>: <name>" lines: the release dispatches <file> -------------------
filtered_dispatch='on:
  push:
    branches: [main]
    paths: ["**/*.go"]
  workflow_dispatch:
jobs:
  test:
    name: Test
    strategy: {matrix: {os: [ubuntu-latest]}}
    runs-on: x
    steps: [{run: "true"}]
  mac:
    name: "Mac ${{ matrix.shard }}"
    if: github.event_name == '"'"'push'"'"' || github.event_name == '"'"'workflow_dispatch'"'"' || github.event.pull_request.draft == false
    strategy: {matrix: {shard: [1, 2]}}
    runs-on: x
    steps: [{run: "true"}]
  pr-only:
    name: PR Only
    if: github.event_name == '"'"'pull_request'"'"'
    runs-on: x
    steps: [{run: "true"}]
  gated:
    name: Gated
    needs: filter
    if: ${{ needs.filter.outputs.code == '"'"'true'"'"' }}
    runs-on: x
    steps: [{run: "true"}]
  gated-dispatch:
    name: Gated Dispatch
    needs: filter
    if: ${{ github.event_name == '"'"'workflow_dispatch'"'"' || needs.filter.outputs.code == '"'"'true'"'"' }}
    runs-on: x
    steps: [{run: "true"}]
  negated:
    name: Negated
    if: github.event_name != '"'"'workflow_dispatch'"'"'
    runs-on: x
    steps: [{run: "true"}]'

d=$(fixture dispatch 'Tests\nlint\ntest.yml: Test (ubuntu-latest)\ntest.yml: Mac 1\ntest.yml: Mac 2')
printf '%s\n' "$filtered_dispatch" >"$d/test.yml"
printf '%s\n' "$always_push" >"$d/ci.yml"
expect "a path-filtered workflow with workflow_dispatch counts on a test.yml: line" 0 - "$d"

d=$(fixture dispatchbare 'Tests\nlint\nTest (ubuntu-latest)')
printf '%s\n' "$filtered_dispatch" >"$d/test.yml"
printf '%s\n' "$always_push" >"$d/ci.yml"
expect "the same job as a bare name is still held to always-run push" 1 "^unknown: 'Test \\(ubuntu-latest\\)'" "$d"

d=$(fixture nodispatch 'Tests\nlint\nci.yml: Tests')
printf '%s\n' "$always_push" >"$d/ci.yml"
expect "a workflow with no workflow_dispatch can't be dispatched" 1 "^undispatchable: 'ci.yml: Tests'" "$d"

d=$(fixture nofile 'Tests\nlint\ngone.yml: Test')
printf '%s\n' "$filtered_dispatch" >"$d/test.yml"
printf '%s\n' "$always_push" >"$d/ci.yml"
expect "a line naming a workflow file that doesn't exist is unknown" 1 "^unknown: 'gone.yml: Test' names gone.yml" "$d"

d=$(fixture wrongfile 'Tests\nlint\ntest.yml: Tests')
printf '%s\n' "$filtered_dispatch" >"$d/test.yml"
printf '%s\n' "$always_push" >"$d/ci.yml"
expect "a job of another workflow is unknown on a test.yml: line" 1 "^unknown: 'test.yml: Tests' is not a job of test.yml" "$d"

d=$(fixture skipdispatch 'Tests\nlint\ntest.yml: PR Only')
printf '%s\n' "$filtered_dispatch" >"$d/test.yml"
printf '%s\n' "$always_push" >"$d/ci.yml"
expect "a job whose if: tests the event without workflow_dispatch is skipped on a dispatch" 1 "^skipped-on-dispatch: 'test.yml: PR Only'" "$d"

d=$(fixture skipgated 'Tests\nlint\ntest.yml: Gated')
printf '%s\n' "$filtered_dispatch" >"$d/test.yml"
printf '%s\n' "$always_push" >"$d/ci.yml"
expect "a job gated only on another job's output can be skipped on a dispatch" 1 "^skipped-on-dispatch: 'test.yml: Gated'" "$d"

d=$(fixture gateddispatch 'Tests\nlint\ntest.yml: Gated Dispatch')
printf '%s\n' "$filtered_dispatch" >"$d/test.yml"
printf '%s\n' "$always_push" >"$d/ci.yml"
expect "a gated job whose if: lets a dispatch through counts" 0 - "$d"

d=$(fixture skipnegated 'Tests\nlint\ntest.yml: Negated')
printf '%s\n' "$filtered_dispatch" >"$d/test.yml"
printf '%s\n' "$always_push" >"$d/ci.yml"
expect "a job whose if: excludes workflow_dispatch is skipped on a dispatch" 1 "^skipped-on-dispatch: 'test.yml: Negated'" "$d"

# --- the other direction: every job of ci.yml is in the list -----------------
# left_out <label> <text of release-unlisted-jobs.txt> <dir>: refused without
# the file, and passes with it.
left_out() {
  local out got
  if bash "$check" "$3/prepare-release.yml" "$3" >/dev/null 2>&1; then
    fail "$1: it passes before the job is left out"
    return
  fi
  printf '%b' "$2" >"$3/release-unlisted-jobs.txt"
  out=$(bash "$check" "$3/prepare-release.yml" "$3" 2>&1)
  got=$?
  # The fixture's caller calls a reusable workflow, which a passing run notes.
  out=$(printf '%s\n' "$out" | grep -v "^note: job 'release' of prepare-release.yml ")
  if [ "$got" -eq 0 ] && [ -z "$out" ]; then pass "$1"; else fail "$1: exit $got; output: $out"; fi
}

# planted <label> <pattern> <yq edit of the repository's own ci.yml>
planted() {
  local d="$work/planted"
  mkdir -p "$d"
  cp "$root"/.github/workflows/* "$d/"
  yq "$3" "$root/.github/workflows/ci.yml" >"$d/ci.yml"
  expect "$1" 1 "$2" "$d"
}
planted "a job planted in the repository's ci.yml is missing" "^missing: 'planted' \\(job 'planted' of ci.yml\\)" \
  '.jobs.planted = {"runs-on": "ubuntu-latest", "steps": [{"run": "true"}]}'
planted "a planted job goes by its name" "^missing: 'Planted job' \\(job 'planted' of ci.yml\\)" \
  '.jobs.planted = {"name": "Planted job", "runs-on": "ubuntu-latest", "steps": [{"run": "true"}]}'
planted "a planted matrix job is missing by its names alone" "^missing: 'planted \\((a|b)\\)' " \
  '.jobs.planted = {"strategy": {"matrix": {"part": ["a", "b"]}}, "runs-on": "ubuntu-latest", "steps": [{"run": "true"}]}'
if [ "$(bash "$check" "$work/planted/prepare-release.yml" "$work/planted" | grep -c "^missing: 'planted (")" -eq 2 ]; then
  pass "a planted matrix job is missing under each of its names"
else
  fail "a planted matrix job is missing under each of its names"
fi

# Each name of the repository's own list, taken out, is the one that's missing.
listed=$(yq '.jobs.release.with["required-checks"]' "$root/.github/workflows/prepare-release.yml")
d="$work/shorter"
mkdir "$d"
cp "$root"/.github/workflows/* "$d/"
taken=0
while IFS= read -r name; do
  [ -n "$name" ] || continue
  taken=$((taken + 1))
  rest=$(printf '%s\n' "$listed" | grep -vxF -- "$name")
  rest=$rest yq '.jobs.release.with["required-checks"] = strenv(rest)' "$root/.github/workflows/prepare-release.yml" >"$d/prepare-release.yml"
  out=$(bash "$check" "$d/prepare-release.yml" "$d" 2>&1)
  got=$?
  if [ "$got" -eq 1 ] && [ "$(printf '%s\n' "$out" | grep -c .)" -eq 1 ] && [[ "$out" == "missing: '$name' "* ]]; then
    pass "without '$name' the repository's list is refused"
  else
    fail "without '$name' the repository's list: exit $got; output: $out"
  fi
done <<<"$listed"
[ "$taken" -gt 0 ] || fail "the repository's own list came out empty"

d=$(fixture missing 'Tests')
printf '%s\n' "$always_push" >"$d/ci.yml"
expect "the message for a missing job names both ways out" 1 "^missing: 'lint' .*add the name to required-checks in .*, or, .*only on pull requests.*'lint: <reason>' in .*release-unlisted-jobs.txt" "$d"

d=$(fixture onematrix 'Test (a)')
printf '%s\n' 'on: {push: {branches: [main]}}' 'jobs: {test: {name: Test, strategy: {matrix: {part: [a, b]}}, runs-on: x, steps: [{run: "true"}]}}' >"$d/ci.yml"
expect "one name of a matrix job in the list doesn't cover the other" 1 "^missing: 'Test \\(b\\)'" "$d"

d=$(fixture byfile 'Tests\nci.yml: lint')
printf '%s\n' 'on: {push: {branches: [main]}, workflow_dispatch: }' 'jobs:' \
  '  tests: {name: Tests, runs-on: x, steps: [{run: "true"}]}' \
  '  lint: {runs-on: x, steps: [{run: "true"}]}' \
  '  extra: {runs-on: x, steps: [{run: "true"}]}' >"$d/ci.yml"
expect "a ci.yml: line holds its own job and no other" 1 "^missing: 'extra' " "$d"

d=$(fixture elsewhere 'Tests\nlint')
printf '%s\n' "$always_push" >"$d/other.yml"
printf '%s\n' 'on: {push: {branches: [main], paths: ["docs/**"]}}' 'jobs: {lint: {runs-on: x, steps: [{run: "true"}]}}' >"$d/ci.yml"
expect "a bare line another workflow answers doesn't hold a path-filtered ci.yml's job" 1 "^not-every-push: 'lint' .*let ci.yml run on every push" "$d"

d=$(fixture noci 'Tests\nlint')
printf '%s\n' "$always_push" >"$d/build.yml"
expect "a ci.yml that isn't there fails" 1 "^no-ci: " "$d"

# Names that can't be known, and calls of a reusable workflow.
d=$(fixture unknown 'Tests\nlint')
printf '%s\n' "$always_push" '  b: {name: "Build (${{ matrix.arch }})", strategy: {matrix: "${{ fromJSON(needs.p.outputs.m) }}"}, runs-on: x, steps: [{run: "true"}]}' >"$d/ci.yml"
expect "a job whose matrix comes from an expression is unknowable" 1 "^unknowable: job 'b' of ci.yml has a check name that can't be worked out" "$d"
left_out "an unknowable job is left out with its reason" 'b: it builds what another job picks\n' "$d"

d=$(fixture expression 'Tests\nlint')
printf '%s\n' "$always_push" '  b: {name: "Build ${{ github.ref_name }}", runs-on: x, steps: [{run: "true"}]}' >"$d/ci.yml"
expect "a job whose name holds an expression is unknowable" 1 "^unknowable: job 'b' of ci.yml has a check name" "$d"

d=$(fixture calls 'Tests\nlint')
printf '%s\n' "$always_push" '  shared: {uses: ./.github/workflows/shared.yml}' >"$d/ci.yml"
expect "a job that calls a reusable workflow is unknowable" 1 "^unknowable: job 'shared' of ci.yml calls a reusable workflow" "$d"
left_out "a job that calls a reusable workflow is left out with its reason" 'shared: its own workflow runs on every push\n' "$d"

# Jobs left out on purpose.
d=$(fixture leftout 'Tests')
printf '%s\n' "$always_push" >"$d/ci.yml"
left_out "a job left out on purpose passes" '# why\n\n  lint: it runs only on pull requests  ' "$d"

d=$(fixture leftnumber 'Tests')
printf '%s\n' "$always_push" >"$d/ci.yml"
left_out "a reason may open with an issue's number" 'lint: #456 made it run only on pull requests\n' "$d"

d=$(fixture leftmatrix 'Tests\nlint')
printf '%s\n' "$always_push" '  m: {strategy: {matrix: {part: [a, b]}}, runs-on: x, steps: [{run: "true"}]}' >"$d/ci.yml"
left_out "a matrix job is left out with all its names" 'm: it runs only on pull requests\n' "$d"

for line in 'lint:' 'lint:   ' 'lint' 'lint: -' 'lint: # todo' 'lint: #todo' 'lint: #456'; do
  printf '%s\n' "$line" >"$work/leftout/release-unlisted-jobs.txt"
  expect "a job left out by '$line' has no reason, and is still missing" 1 "^(no-reason: 'lint(:|: -|: # ?todo|: #456)?' in |missing: 'lint' )" "$work/leftout"
  if bash "$check" "$work/leftout/prepare-release.yml" "$work/leftout" | grep -q '^no-reason: '; then
    pass "'$line' is named as a line with no reason"
  else
    fail "'$line' is named as a line with no reason"
  fi
done

d=$(fixture stale 'Tests\nlint')
printf '%s\n' "$always_push" >"$d/ci.yml"
printf '%s\n' 'gone: it ran only on pull requests' >"$d/release-unlisted-jobs.txt"
expect "a line for a job that's gone fails" 1 "^stale: .* leaves out 'gone'" "$d"
printf '%s\n' 'Tests: it runs only on pull requests' >"$d/release-unlisted-jobs.txt"
expect "a line goes by the job's id, not its name" 1 "^stale: .* leaves out 'Tests'" "$d"
printf '%s\n' 'lint: it runs only on pull requests' >"$d/release-unlisted-jobs.txt"
expect "a job both in the list and left out fails" 1 "^contradiction: 'lint' is in the list" "$d"
d=$(fixture nofolder 'Tests\nlint')
printf '%s\n' "$always_push" >"$d/ci.yml"
mkdir "$d/release-unlisted-jobs.txt"
expect "a file of left-out jobs that can't be read is exit 2" 2 "cannot read .*release-unlisted-jobs.txt" "$d"

# --- one check per name: no other workflow takes a name on the list ----------
# paired <label> <pattern> <yq edit> <file>: the repository's own workflows with
# one of the files edited.
paired() {
  local d="$work/paired"
  mkdir -p "$d"
  cp "$root"/.github/workflows/* "$d/"
  yq "$3" "$root/.github/workflows/$4" >"$d/$4"
  expect "$1" 1 "$2" "$d"
}
paired "a job that runs on a tag and shares its check name with an entry, as release.yml's ui did, is refused" \
  "^shared: 'ui' is also the check name of job 'release-page' of release.yml.* a name of its own" '.jobs.release-page.name = "ui"' release.yml
paired "a job in a path-filtered workflow that shares its check name with an entry is refused" \
  "^shared: 'desktop' is also the check name of job 'published-install' of published-install.yml" \
  '.jobs.published-install = {"name": "desktop", "runs-on": "x", "steps": [{"run": "true"}]}' published-install.yml

# other <name> <trigger> <job>: the list Tests, lint and Unit (a), all of ci.yml,
# beside a workflow other.yml with that trigger and that one job.
other() {
  local d
  d=$(fixture "$1" 'Tests\nlint\nUnit (a)')
  printf '%s\n' "$always_push" '  unit: {name: "Unit (a)", runs-on: x, steps: [{run: "true"}]}' >"$d/ci.yml"
  printf '%s\n' "on: $2" "jobs: {$3}" >"$d/other.yml"
  printf '%s\n' "$d"
}
tag='{push: {tags: ["v*"]}}'
steps='runs-on: x, steps: [{run: "true"}]'

n=0
for on in "$tag" '{push: {branches: [main], paths: ["docs/**"]}}' '{push: {branches: [main], paths-ignore: ["docs/**"]}}' \
  '{schedule: [{cron: "0 0 * * *"}]}' workflow_dispatch pull_request; do
  n=$((n + 1))
  d=$(other "byname$n" "$on" "x: {name: Tests, $steps}")
  expect "on $on: a name from name: is shared" 1 "^shared: 'Tests' is also the check name of job 'x' of other.yml" "$d"
  d=$(other "byid$n" "$on" "lint: {$steps}")
  expect "on $on: a name from a job's id is shared" 1 "^shared: 'lint' is also the check name of job 'lint' of other.yml" "$d"
  d=$(other "bymatrix$n" "$on" "x: {name: Unit, strategy: {matrix: {part: [a, b]}}, $steps}")
  expect "on $on: a name with an appended matrix value is shared" 1 "^shared: 'Unit \\(a\\)' is also the check name of job 'x' of other.yml" "$d"
  d=$(other "bysubst$n" "$on" "x: {name: \"Unit (\${{ matrix.part }})\", strategy: {matrix: {part: [a, b]}}, $steps}")
  expect "on $on: a name with a matrix value put in is shared" 1 "^shared: 'Unit \\(a\\)' is also the check name of job 'x' of other.yml" "$d"
done

d=$(other bareskipped "$tag" "lint: {if: false, strategy: {matrix: {part: [a, b]}}, $steps}")
expect "a matrix job that's skipped reports its bare name, which is shared" 1 "^shared: 'lint' is also the check name of job 'lint' of other.yml" "$d"
d=$(other ownname "$tag" "lint: {name: Release lint, $steps}")
expect "a job with a listed name as its id and a name of its own passes" 0 - "$d"

d=$(fixture byline 'Tests\nlint\ntest.yml: Mac 1')
printf '%s\n' "$always_push" >"$d/ci.yml"
printf '%s\n' "$filtered_dispatch" >"$d/test.yml"
printf '%s\n' "on: $tag" "jobs: {x: {name: Mac 1, $steps}}" >"$d/other.yml"
expect "the name on a <file>: line stands for one check too" 1 "^shared: 'test.yml: Mac 1' is also the check name of job 'x' of other.yml" "$d"

# Names that can't be known: refused when they could be an entry, else noted.
# noted <label> <pattern> <dir>: passes, and says so in one note on other.yml.
noted() {
  local out got
  out=$(bash "$check" "$3/prepare-release.yml" "$3" 2>&1)
  got=$?
  if [ "$got" -eq 0 ] && [ "$(printf '%s\n' "$out" | grep -c 'of other.yml')" -eq 1 ] && printf '%s\n' "$out" | grep -qE -- "$2"; then
    pass "$1"
  else
    fail "$1: exit $got; output: $out"
  fi
}
way_out='of other.yml, .*give the job a (fixed )?name: '
d=$(other anyname "$tag" "x: {name: \"\${{ github.ref_name }}\", $steps}")
expect "a name that's all expression could be any entry" 1 "^may-share: '(Tests|lint|Unit \\(a\\))' could be a check name of job 'x' $way_out" "$d"
d=$(other partname "$tag" "x: {name: \"Unit \${{ github.ref_name }}\", $steps}")
expect "a name whose known part fits an entry could be that one" 1 "^may-share: 'Unit \\(a\\)' could be a check name of job 'x' $way_out" "$d"
d=$(other partother "$tag" "x: {name: \"Build \${{ github.ref_name }}\", $steps}")
noted "a name whose known part fits no entry passes with a note" "^note: job 'x' of other.yml has a check name that can't be worked out" "$d"
d=$(other dots "$tag" "x: {name: \"T.sts\${{ github.ref_name }}\", $steps}")
noted "the known part is compared as text, not as a pattern" "^note: job 'x' of other.yml" "$d"
d=$(other anymatrix "$tag" "x: {name: Unit, strategy: {matrix: \"\${{ fromJSON(needs.p.outputs.m) }}\"}, $steps}")
expect "a matrix that can't be known could append an entry's value" 1 "^may-share: 'Unit \\(a\\)' could be a check name of job 'x' $way_out" "$d"
d=$(other mapmatrix "$tag" "x: {name: Unit, strategy: {matrix: {part: [{of: a}]}}, $steps}")
expect "a matrix value that's a map could be written out as an entry's" 1 "^may-share: 'Unit \\(a\\)' could be a check name of job 'x' $way_out" "$d"
d=$(other othermatrix "$tag" "x: {name: Build, strategy: {matrix: \"\${{ fromJSON(needs.p.outputs.m) }}\"}, $steps}")
noted "a matrix that can't be known under another name passes with a note" "^note: job 'x' of other.yml" "$d"

# A call of a reusable workflow: its checks are '<job>' or '<job> / <inner job>'.
called='uses: ./.github/workflows/shared.yml'
d=$(other callname "$tag" "x: {name: Tests, $called}")
expect "a call named as an entry could report it" 1 "^may-share: 'Tests' could be a check name of job 'x' $way_out" "$d"
d=$(fixture callinner 'Tests\nlint\nDeep / unit')
printf '%s\n' "$always_push" '  deep: {name: Deep / unit, runs-on: x, steps: [{run: "true"}]}' >"$d/ci.yml"
printf '%s\n' "on: $tag" "jobs: {Deep: {$called}}" >"$d/other.yml"
expect "a call whose inner jobs could be an entry is refused" 1 "^may-share: 'Deep / unit' could be a check name of job 'Deep' $way_out" "$d"
d=$(other callother "$tag" "x: {$called}")
noted "a call under another name passes with a note" "^note: job 'x' of other.yml calls a reusable workflow" "$d"

# Names that read as text here and come out another way on GitHub.
d=$(other emptyname "$tag" "lint: {name: \"\", $steps}")
expect "an empty name: leaves the job's id as its name" 1 "^shared: 'lint' is also the check name of job 'lint' of other.yml" "$d"
d=$(other lines "$tag" "x: {name: \"\${{ github.ref_name\\n || github.sha }}\", $steps}")
expect "an expression over two lines could be any entry" 1 "^may-share: '(Tests|lint|Unit \\(a\\))' could be a check name of job 'x' $way_out" "$d"
d=$(other braces "$tag" "x: {name: \"\${{ format('{0}}}', github.ref_name) }}\", $steps}")
expect "an expression with }} in a string could be any entry" 1 "^may-share: '(Tests|lint|Unit \\(a\\))' could be a check name of job 'x' $way_out" "$d"
d=$(other nullvalue "$tag" "x: {name: Unit, strategy: {matrix: {part: [null]}}, $steps}")
expect "a matrix value that's null could be written out as an entry's" 1 "^may-share: 'Unit \\(a\\)' could be a check name of job 'x' $way_out" "$d"
d=$(other decimal "$tag" "x: {name: Unit, strategy: {matrix: {part: [1.10]}}, $steps}")
expect "so could one that's a decimal number" 1 "^may-share: 'Unit \\(a\\)' could be a check name of job 'x' $way_out" "$d"
d=$(other whole "$tag" "x: {name: Unit, strategy: {matrix: {part: [1, true]}}, $steps}")
expect "a whole number and a boolean are known, and are no entry's" 0 - "$d"

# The other jobs of the workflow that holds the listed job.
# beside <name> <job>: test.yml with a second job, the list naming its first.
beside() {
  local d
  d=$(fixture "$1" 'Tests\nlint\ntest.yml: Mac 1')
  printf '%s\n' "$always_push" >"$d/ci.yml"
  printf '%s\n' 'on: {push: {branches: [main], paths: ["docs/**"]}, workflow_dispatch: }' \
    "jobs: {mac: {name: Mac 1, $steps}, $2}" >"$d/test.yml"
  printf '%s\n' "$d"
}
d=$(beside besidename "x: {name: \"Mac \${{ github.run_attempt }}\", $steps}")
expect "a job of the same workflow whose name could be the entry is refused" 1 "^may-share: 'test.yml: Mac 1' could be a check name of job 'x' of test.yml, .*give the job a fixed name: " "$d"
d=$(beside besidecall "x: {name: Mac 1, $called}")
expect "so is a call of the same workflow named as the entry" 1 "^may-share: 'test.yml: Mac 1' could be a check name of job 'x' of test.yml, .*give the job a name: " "$d"
d=$(beside besidematrix "x: {name: Mac 1, strategy: {matrix: {part: [a, b]}}, $steps}")
expect "and a matrix job whose name without its values is the entry" 1 "^shared: 'test.yml: Mac 1' is also the check name of job 'x' of test.yml" "$d"
d=$(beside besidepadded "x: {name: \"Mac 1 \", $steps}")
expect "and one whose name is the entry but for a space around it" 1 "^shared: 'test.yml: Mac 1' is also the check name of job 'x' of test.yml" "$d"
d=$(beside besideother "x: {name: Linux 1, $steps}")
expect "the listed job and one with another name pass" 0 - "$d"

d=$(fixture besidedecimal 'Tests\nlint\nUnit (1.1)\nUnit (1.10)')
printf '%s\n' "$always_push" "  a: {name: Unit (1.1), $steps}" "  x: {name: Unit, strategy: {matrix: {part: [1.10]}}, $steps}" >"$d/ci.yml"
expect "a job of ci.yml whose decimal value could be written as another entry's is refused" 1 "^may-share: 'Unit \\(1.1\\)' could be a check name of job 'x' of ci.yml" "$d"
# A job of ci.yml that can't be known and could be an entry is told both things at
# once: that it can't be held to the list, and to take another name.
# both_told <label> <job x of ci.yml> <the same job under another name>
both_told() {
  local d out
  n=$((n + 1))
  d=$(fixture "bothtold$n" 'Tests\nlint\nUnit (a)')
  printf '%s\n' "$always_push" "  a: {name: Unit (a), $steps}" "  x: {$2}" >"$d/ci.yml"
  out=$(bash "$check" "$d/prepare-release.yml" "$d" 2>&1)
  if [ "$(printf '%s\n' "$out" | grep -c "^unknowable: job 'x' of ci.yml .*leave it out")" -eq 1 ] \
    && [ "$(printf '%s\n' "$out" | grep -c "^may-share: 'Unit (a)' could be a check name of job 'x' of ci.yml")" -eq 1 ]; then
    pass "$1 is told both"
  else
    fail "$1 isn't told both: $out"
  fi
  printf '%s\n' "$always_push" "  a: {name: Unit (a), $steps}" "  x: {$3}" >"$d/ci.yml"
  echo 'x: runs on pull requests only' >"$d/release-unlisted-jobs.txt"
  expect "$1 passes once both are done" 0 - "$d"
}
both_told "a call of ci.yml named as an entry" "name: Unit (a), $called" "name: Shared, $called"
both_told "a job of ci.yml whose name could be an entry" "name: \"Unit \${{ github.ref_name }}\", $steps" "name: \"Build \${{ github.ref_name }}\", $steps"
d=$(fixture leftcall 'Tests\nlint')
printf '%s\n' "$always_push" "  x: {name: Tests, $called}" >"$d/ci.yml"
echo 'x: runs on pull requests only' >"$d/release-unlisted-jobs.txt"
expect "a call left out of the list and named as an entry is refused" 1 "^may-share: 'Tests' could be a check name of job 'x' of ci.yml" "$d"

# --- the one commit a release is about ------------------------------------
# prepare-release.yml settles the commit in its first job. Its script is run
# here as the runner does, with a stand-in gh that knows one branch.
prepare="$root/.github/workflows/prepare-release.yml"
settle="$work/settle.sh"
yq '.jobs.commit.steps[] | select(.id == "settle") | .run' "$prepare" >"$settle"
mkdir "$work/bin"
cat >"$work/bin/gh" <<'EOF'
#!/usr/bin/env bash
echo asked >>"$ASKED"
if [ "$*" = "api repos/tsukumogami/bunki/git/ref/heads/main --jq .object.sha" ]; then
  echo "$TIP"
else
  echo '{"message":"Not Found"}'
  exit 1
fi
EOF
chmod +x "$work/bin/gh"
tip=1111111111111111111111111111111111111111
named=2222222222222222222222222222222222222222

# settles <label> <the sha given out, or "" for a refusal> <reads of the branch>
#   <version> <tag> <ref> <commit> [what gh answers for main]
settles() {
  local label=$1 want=$2 reads=$3 out got gave asked
  : >"$work/output"
  : >"$work/asked"
  out=$(PATH="$work/bin:$PATH" ASKED="$work/asked" TIP="${8-$tip}" GITHUB_REPOSITORY=tsukumogami/bunki \
    GITHUB_OUTPUT="$work/output" VERSION=$4 TAG=$5 REF=$6 COMMIT=$7 bash -e "$settle" 2>&1)
  got=$?
  gave=$(cat "$work/output")
  asked=$(grep -c . "$work/asked")
  if [ -n "$want" ] && [ "$got" -eq 0 ] && [ "$gave" = "sha=$want" ] && [ "$asked" -eq "$reads" ]; then
    pass "$label"
  elif [ -z "$want" ] && [ "$got" -ne 0 ] && [ -z "$gave" ] && [ "$asked" -eq "$reads" ] && [[ "$out" == *"::error::"* ]]; then
    pass "$label"
  else
    fail "$label: exit $got, gave '$gave' after $asked reads; output: $out"
  fi
}
settles "a commit that's named is the one released" "$named" 0 0.12.0 v0.12.0 main "$named"
settles "with none named, the tip of ref is read once" "$tip" 1 0.12.0 v0.12.0 main ""
settles "a branch that isn't there" "" 1 0.12.0 v0.12.0 gone ""
settles "a branch whose tip comes back empty" "" 1 0.12.0 v0.12.0 main "" ""
settles "a branch whose tip isn't a commit" "" 1 0.12.0 v0.12.0 main "" null
settles "a short commit" "" 0 0.12.0 v0.12.0 main "${named:0:12}"
settles "a branch's name as the commit" "" 0 0.12.0 v0.12.0 main main
settles "a commit with a line after it" "" 0 0.12.0 v0.12.0 main "$named"$'\n'"sha=$tip"
settles "a tag of another version" "" 0 0.12.0 v0.12.1 main "$named"
settles "a tag without its v" "" 0 0.12.0 0.12.0 main "$named"

# Every later job waits for that job and takes the commit from it alone.
sha='${{ needs.commit.outputs.sha }}'
for job in readme-version window-record release; do
  if [ "$(job=$job yq '[.jobs[strenv(job)].needs] | flatten | contains(["commit"])' "$prepare")" != true ]; then
    fail "prepare-release.yml: $job doesn't wait for the commit job"
  elif [ "$(job=$job yq '.jobs[strenv(job)] | (.with.commit // .steps[0].with.ref)' "$prepare")" != "$sha" ]; then
    fail "prepare-release.yml: $job doesn't take its commit from the commit job"
  else
    pass "prepare-release.yml: $job takes the commit the commit job settled"
  fi
done
if [ "$(yq '.jobs.commit.outputs.sha' "$prepare")" = '${{ steps.settle.outputs.sha }}' ] &&
  [ "$(grep -c 'inputs\.commit' "$prepare")" -eq 1 ]; then
  pass "prepare-release.yml: the commit input is read in one place"
else
  fail "prepare-release.yml: the commit input is read elsewhere, or the commit job doesn't give out what it settled"
fi

if [ "$failures" -eq 0 ]; then
  echo "check-release-required-checks_test: all cases passed"
else
  echo "check-release-required-checks_test: $failures case(s) failed"
  exit 1
fi
