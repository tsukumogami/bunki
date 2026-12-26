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
# comparison) beside a gated job that lets a dispatch through. Last it runs the
# step of prepare-release.yml that settles the commit to release, and holds the
# later jobs to that commit.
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
expect() {
  local label=$1 want=$2 pattern=$3 d=$4 got out
  out=$(bash "$check" "$d/prepare-release.yml" "$d" 2>&1)
  got=$?
  if [ "$got" -ne "$want" ]; then
    fail "$label: exit $got, want $want; output: $out"
  elif [ "$pattern" != "-" ] && ! printf '%s\n' "$out" | grep -qE -- "$pattern"; then
    fail "$label: output does not match /$pattern/: $out"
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

d=$(fixture renamed 'Tests\nUnit Tests')
printf '%s\n' "$always_push" >"$d/ci.yml"
expect "a renamed job is unknown" 1 "^unknown: 'Unit Tests'" "$d"

d=$(fixture filtered 'Tests\nDocs')
printf '%s\n' "$always_push" >"$d/ci.yml"
printf '%s\n' 'on: {push: {branches: [main], paths: ["docs/**"]}}' 'jobs: {docs: {name: Docs, runs-on: ubuntu-latest, steps: [{run: "true"}]}}' >"$d/docs.yml"
expect "a path-filtered push workflow does not count" 1 "^unknown: 'Docs'" "$d"

d=$(fixture ignored 'Tests\nDocs')
printf '%s\n' "$always_push" >"$d/ci.yml"
printf '%s\n' 'on: {push: {branches: [main], paths-ignore: ["src/**"]}}' 'jobs: {docs: {name: Docs, runs-on: ubuntu-latest, steps: [{run: "true"}]}}' >"$d/docs.yml"
expect "a paths-ignore push workflow does not count" 1 "^unknown: 'Docs'" "$d"

d=$(fixture pronly 'Tests\nPR Body')
printf '%s\n' "$always_push" >"$d/ci.yml"
printf '%s\n' 'on: pull_request' 'jobs: {body: {name: PR Body, runs-on: ubuntu-latest, steps: [{run: "true"}]}}' >"$d/pr.yml"
expect "a pull-request-only workflow does not count" 1 "^unknown: 'PR Body'" "$d"

d=$(fixture tags 'Tests\nBuild')
printf '%s\n' "$always_push" >"$d/ci.yml"
printf '%s\n' 'on: {push: {tags: ["v*"]}}' 'jobs: {build: {name: Build, runs-on: ubuntu-latest, steps: [{run: "true"}]}}' >"$d/release.yml"
expect "a tag-only push workflow does not count" 1 "^unknown: 'Build'" "$d"

d=$(fixture otherbranch 'Tests\nNightly')
printf '%s\n' "$always_push" >"$d/ci.yml"
printf '%s\n' 'on: {push: {branches: [develop]}}' 'jobs: {n: {name: Nightly, runs-on: ubuntu-latest, steps: [{run: "true"}]}}' >"$d/dev.yml"
expect "a push workflow on another branch does not count" 1 "^unknown: 'Nightly'" "$d"

d=$(fixture bare 'Tests\nAny')
printf '%s\n' "$always_push" >"$d/ci.yml"
printf '%s\n' 'on: [push, pull_request]' 'jobs: {any: {name: Any, runs-on: ubuntu-latest, steps: [{run: "true"}]}}' >"$d/any.yml"
expect "an unfiltered push (on: [push]) counts" 0 - "$d"

d=$(fixture shared 'Tests')
printf '%s\n' "$always_push" >"$d/ci.yml"
printf '%s\n' 'on: {push: {branches: [main]}}' 'jobs: {other: {name: Tests, runs-on: ubuntu-latest, steps: [{run: "true"}]}}' >"$d/other.yml"
expect "a name two always-run jobs share is ambiguous" 1 "^ambiguous: 'Tests' is the name of 2" "$d"

d=$(fixture empty '')
printf '%s\n' "$always_push" >"$d/ci.yml"
expect "an empty list fails" 1 "^empty: " "$d"

d=$(fixture appended 'Test (ubuntu-latest)\nTest (macos-latest)')
printf '%s\n' 'on: {push: {branches: [main]}}' 'jobs: {test: {name: Test, strategy: {matrix: {os: [ubuntu-latest, macos-latest]}}, runs-on: x, steps: [{run: "true"}]}}' >"$d/ci.yml"
expect "matrix values are appended to a name with no expression" 0 - "$d"

d=$(fixture appendedbare 'Test')
printf '%s\n' 'on: {push: {branches: [main]}}' 'jobs: {test: {name: Test, strategy: {matrix: {os: [ubuntu-latest]}}, runs-on: x, steps: [{run: "true"}]}}' >"$d/ci.yml"
expect "a matrix job's bare name is not a check name" 1 "^unknown: 'Test'" "$d"

d=$(fixture substituted 'Shard 1 of 2\nShard 2 of 2\nPart a\nPart b')
printf '%s\n' 'on: {push: {branches: [main]}}' 'jobs:' \
  '  s: {name: "Shard ${{ matrix.shard }} of 2", strategy: {matrix: {shard: [1, 2]}}, runs-on: x, steps: [{run: "true"}]}' \
  '  p: {name: "Part ${{matrix.part}}", strategy: {matrix: {include: [{part: a, idx: "0"}, {part: b, idx: "1"}]}}, runs-on: x, steps: [{run: "true"}]}' >"$d/ci.yml"
expect "matrix values are substituted into a name with an expression" 0 - "$d"

d=$(fixture dynamic 'Build (amd64)')
printf '%s\n' 'on: {push: {branches: [main]}}' 'jobs: {b: {name: "Build (${{ matrix.arch }})", strategy: {matrix: "${{ fromJSON(needs.p.outputs.m) }}"}, runs-on: x, steps: [{run: "true"}]}}' >"$d/ci.yml"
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

d=$(fixture dispatch 'test.yml: Test (ubuntu-latest)\ntest.yml: Mac 1\ntest.yml: Mac 2')
printf '%s\n' "$filtered_dispatch" >"$d/test.yml"
expect "a path-filtered workflow with workflow_dispatch counts on a test.yml: line" 0 - "$d"

d=$(fixture dispatchbare 'Test (ubuntu-latest)')
printf '%s\n' "$filtered_dispatch" >"$d/test.yml"
expect "the same job as a bare name is still held to always-run push" 1 "^unknown: 'Test \\(ubuntu-latest\\)'" "$d"

d=$(fixture nodispatch 'ci.yml: Tests')
printf '%s\n' "$always_push" >"$d/ci.yml"
expect "a workflow with no workflow_dispatch can't be dispatched" 1 "^undispatchable: 'ci.yml: Tests'" "$d"

d=$(fixture nofile 'gone.yml: Test')
printf '%s\n' "$filtered_dispatch" >"$d/test.yml"
expect "a line naming a workflow file that doesn't exist is unknown" 1 "^unknown: 'gone.yml: Test' names gone.yml" "$d"

d=$(fixture wrongfile 'test.yml: Tests')
printf '%s\n' "$filtered_dispatch" >"$d/test.yml"
printf '%s\n' "$always_push" >"$d/ci.yml"
expect "a job of another workflow is unknown on a test.yml: line" 1 "^unknown: 'test.yml: Tests' is not a job of test.yml" "$d"

d=$(fixture skipdispatch 'test.yml: PR Only')
printf '%s\n' "$filtered_dispatch" >"$d/test.yml"
expect "a job whose if: tests the event without workflow_dispatch is skipped on a dispatch" 1 "^skipped-on-dispatch: 'test.yml: PR Only'" "$d"

d=$(fixture skipgated 'test.yml: Gated')
printf '%s\n' "$filtered_dispatch" >"$d/test.yml"
expect "a job gated only on another job's output can be skipped on a dispatch" 1 "^skipped-on-dispatch: 'test.yml: Gated'" "$d"

d=$(fixture gateddispatch 'test.yml: Gated Dispatch')
printf '%s\n' "$filtered_dispatch" >"$d/test.yml"
expect "a gated job whose if: lets a dispatch through counts" 0 - "$d"

d=$(fixture skipnegated 'test.yml: Negated')
printf '%s\n' "$filtered_dispatch" >"$d/test.yml"
expect "a job whose if: excludes workflow_dispatch is skipped on a dispatch" 1 "^skipped-on-dispatch: 'test.yml: Negated'" "$d"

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
