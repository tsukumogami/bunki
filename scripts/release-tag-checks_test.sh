#!/usr/bin/env bash
# release-tag-checks_test.sh - a pushed tag that fails a check publishes nothing
# A tag pushed by hand starts release.yml with nothing checked before it. This
# reads that workflow and shows, with no tag and no release, that its version
# job makes the checks prepare-release.yml makes, and that no other job runs
# when one of them refuses:
# - the version job's own steps are run in order, as the runner runs them, with
#   a stand-in for each check that passes or refuses, and with only the
#   variables the step itself names;
# - every other job waits for the version job, through the jobs it needs, and
#   its condition, if it has one, calls no status function (always() and the
#   like), without which a job never runs after a failure;
# - prepare-release.yml is read too: a job or step it adds before its release
#   job that isn't one of the checks shown here fails this test, and so does a
#   new input to that job. Not read: the script that settles which commit to
#   release, and what shirabe's release workflow checks by itself.
# The same reading is then tried on copies of the workflows with a fault planted
# in each, so a rule that stopped working fails here.
#
# Usage: bash scripts/release-tag-checks_test.sh (from anywhere)
# Needs: yq (mikefarah v4) and jq.
set -u

root=$(cd "$(dirname "$0")/.." && pwd)
workflow="$root/.github/workflows/release.yml"
prepare="$root/.github/workflows/prepare-release.yml"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
failures=0
# real is how many cases had failed when a workflow was last read as it is. A
# fault there would show in every planted copy too, so those are left out then.
real=0
pass() { echo "PASS: $1"; }
fail() { echo "FAIL: $1"; failures=$((failures + 1)); }

for program in yq jq; do
  if ! command -v "$program" >/dev/null; then
    echo "release-tag-checks_test: $program is required" >&2
    exit 2
  fi
done

# --- the version job's steps, run --------------------------------------------
# A folder with a stand-in for every script the steps call. Each notes its name
# and arguments, and refuses when it's the one named in $REFUSE. The two that
# read GitHub refuse without a token, as they'd fail to there.
checks='check-readme-version check-ci-green check-window-record'
mkdir -p "$work/repo/scripts" "$work/repo/packaging"
for check in $checks; do
  cat >"$work/repo/scripts/$check.sh" <<'EOF'
#!/usr/bin/env bash
name=$(basename "$0" .sh)
echo "$name $*" >>"$CALLED"
[ "$name" = check-readme-version ] || [ -n "${GH_TOKEN:-}" ] || exit 1
[ "$name" != "$REFUSE" ]
EOF
done
printf '#!/usr/bin/env bash\necho 1.2.3\n' >"$work/repo/packaging/deb-version.sh"
chmod +x "$work/repo/packaging/deb-version.sh"

# value <tag> <a step's env value>: what the runner puts there. An expression
# this doesn't know fails the step that has it.
# shellcheck disable=SC2016 # the patterns are the workflow's own text
value() {
  case $2 in
    '${{ github.ref_name }}') echo "$1" ;;
    '${{ github.token }}') echo token ;;
    '${{ steps.version.outputs.version }}') sed -n 's/^version=//p' "$work/output" ;;
    *'${{'*) echo "no value known for $2" >&2; return 1 ;;
    *) echo "$2" ;;
  esac
}

# version_job <workflow> <tag> <check that refuses, or "">: run the job's steps
# one after another, as the runner does, up to the first that fails. A step has
# the runner's own variables and those its env names, and nothing else.
version_job() {
  local count i name raw got vars
  : >"$work/called"
  : >"$work/output"
  : >"$work/log"
  count=$(yq '.jobs.version.steps | length' "$1")
  for ((i = 0; i < count; i++)); do
    i=$i yq '.jobs.version.steps[env(i)].run // ""' "$1" >"$work/step.sh"
    vars=("PATH=$PATH" "HOME=$work" "GITHUB_REF_NAME=$2" "GITHUB_REF=refs/tags/$2"
      "GITHUB_OUTPUT=$work/output" "CALLED=$work/called" "REFUSE=$3")
    while IFS=$'\t' read -r name raw; do
      [ -n "$name" ] || continue
      got=$(value "$2" "$raw" 2>"$work/log") || return 1
      vars+=("$name=$got")
    done < <(i=$i yq -o=json '.jobs.version.steps[env(i)].env // {}' "$1" |
      jq -r 'to_entries[] | "\(.key)\t\(.value)"')
    (cd "$work/repo" && env -i "${vars[@]}" bash -e "$work/step.sh") >"$work/log" 2>&1 || return 1
  done
}

# unchecked <check>: what nobody asked when that check isn't run.
unchecked() {
  case $1 in
    check-readme-version) echo "that the README covers the version" ;;
    check-ci-green) echo "that \`ci.yml\` was green on the commit" ;;
    check-window-record) echo "that the hand part was done" ;;
  esac
}

# unheld <workflow> <tag>: one line for each check the version job doesn't hold
# the tag to.
unheld() {
  local check want
  if ! version_job "$1" "$2" ""; then
    echo "$2: the version job fails with every check passing: $(cat "$work/log")"
  fi
  cp "$work/called" "$work/passing"
  for check in $checks; do
    want="$check ${2#v}"
    [ "$check" != check-ci-green ] || want="$check "
    if ! grep -q "^$check " "$work/passing"; then
      echo "$2: release.yml doesn't check $(unchecked "$check")"
    elif ! grep -qxF "$want" "$work/passing"; then
      echo "$2: $check isn't asked about the tag's own version"
    elif version_job "$1" "$2" "$check"; then
      echo "$2: the version job passes when $check refuses"
    fi
  done
}

for tag in v1.2.3 v1.2.3-rc.1 v0.4.0-alpha.2; do
  found=$(unheld "$workflow" "$tag")
  if [ -z "$found" ]; then
    pass "$tag: the version job makes every check, for that version, and fails when one refuses"
  else
    while read -r line; do fail "$line"; done <<<"$found"
  fi
done

# A refusal ends with what to do about the tag, which stays where it is.
# says <label> <tag> <check that refuses, or ""> <what the message has to say>
says() {
  if version_job "$workflow" "$2" "$3"; then
    fail "$1: the version job passes"
  elif grep -qi "^::error::.*this run built and published nothing.*$4" "$work/log"; then
    pass "$1: the message says what to do next"
  else
    fail "$1: the message doesn't say what to do next: $(cat "$work/log")"
  fi
}
says "a tag that names no version" v1.2 "" 'delete this tag'
says "a README that doesn't cover the version" v1.2.3 check-readme-version 'merge a README.*delete this tag'
says "a commit ci.yml isn't green on" v1.2.3 check-ci-green 're-run this job'
says "a record that isn't current" v1.2.3 check-window-record "new hand run's record.*delete this tag"

real=$failures
# skipping <label> <yq edit of the hand-run record's step> <tag> <what unheld has to say>
skipping() {
  local found
  [ "$real" -eq 0 ] || return 0
  yq "(.jobs.version.steps[] | select(.run // \"\" | test(\"check-window-record\"))) |= ($2)" \
    "$workflow" >"$work/planted.yml"
  found=$(unheld "$work/planted.yml" "$3")
  if grep -qF -- "$4" <<<"$found"; then pass "planted: $1"
  else fail "planted: $1: found '$found', want '$4'"; fi
}
skipping "a check that's gone" '.run = "true"' v1.2.3 "doesn't check that the hand part was done"
skipping "a check whose failure is ignored" '.run = "(" + .run + ") || true"' v1.2.3 "passes when check-window-record refuses"
skipping "a check with no version" 'del(.env.VERSION)' v1.2.3 "check-window-record isn't asked about"
skipping "a check of a fixed version" '.env.VERSION = "0.1.0"' v1.2.3 "check-window-record isn't asked about"
skipping "a check with no token" 'del(.env.GH_TOKEN)' v1.2.3 "fails with every check passing"
# shellcheck disable=SC2016 # the step expands it, not this script
skipping "a check that lets prereleases by" '.run = "[[ $GITHUB_REF_NAME != *-* ]] || exit 0\n" + .run' \
  v1.2.3-rc.1 "doesn't check that the hand part was done"

# --- prepare-release.yml makes no other check ---------------------------------
# unshared <prepare-release.yml>: one line for each thing it does before a
# release that isn't settling the commit, checking it out, or running one of
# $checks for the version, and for each input of the release job this doesn't
# know. Of those, required-checks is what check-ci-green.sh reads; the others
# say what to release.
unshared() {
  yq -o=json '.' "$1" | checks=$checks jq -r '
    (env.checks | split(" ")) as $checks
    | (select(.env or any(.jobs[]; .env)) | "a variable is set for more than one step"),
      (.jobs.release.with // {"none, since no job is named release": ""} | keys - ["version", "tag", "ref", "commit", "dry-run", "required-checks"] | .[]
       | "the release job has an input this doesn'"'"'t know: \(.)"),
      (.jobs | to_entries[] | select(.key != "release") | .key as $job
    | (select(.value | has("steps") | not) | "\($job) runs a workflow of its own"),
      (.value.steps // [] | to_entries[]
       | select(($job == "commit" and .key == 0 and .value.id == "settle") | not) | .value
       | select(.uses // "" | startswith("actions/checkout@") | not)
       | select((.run // "" | rtrimstr("\n")) as $run
                | any($checks[]; "bash scripts/\(.).sh \"$VERSION\"" == $run)
                  and (.env // {} | del(.GH_TOKEN) == {VERSION: "${{ inputs.version }}"}) | not)
       | "\($job) makes a check release.yml isn'"'"'t shown to make: \(.name // .uses // .run)"))'
}

if found=$(unshared "$prepare") && [ -z "$found" ]; then
  pass "every job and step prepare-release.yml runs before a release is a check shown here"
else
  fail "prepare-release.yml: $found"
fi
real=$failures

# drifted <label> <yq edit of prepare-release.yml> <what unshared has to say>
drifted() {
  local found
  [ "$real" -eq 0 ] || return 0
  yq "$2" "$prepare" >"$work/planted.yml"
  found=$(unshared "$work/planted.yml")
  if [ "$found" = "$3" ]; then pass "planted: $1"
  else fail "planted: $1: found '$found', want '$3'"; fi
}
# shellcheck disable=SC2016 # the workflow expands it, not this script
{
  drifted "a check only prepare-release.yml makes" \
    '.jobs.licences = {"steps": [{"name": "Licences", "run": "bash scripts/check-licences.sh \"$VERSION\""}]}' \
    "licences makes a check release.yml isn't shown to make: Licences"
  drifted "a check added to a job that's there" \
    '.jobs."window-record".steps += [{"name": "More", "run": "test -s NOTICE"}]' \
    "window-record makes a check release.yml isn't shown to make: More"
}
drifted "a check made stricter there alone" '.jobs."window-record".steps[1].env.MAX_DAYS = "3"' \
  "window-record makes a check release.yml isn't shown to make: The window's hand part is current"
drifted "a check made stricter for its whole job" '.jobs."window-record".env.MAX_DAYS = "3"' \
  "a variable is set for more than one step"
drifted "a check asked of the release job" '.jobs.release.with.preflight = "scripts/release-preflight.sh"' \
  "the release job has an input this doesn't know: preflight"
drifted "a check beside the commit's" '.jobs.commit.steps += [{"name": "More", "run": "test -s NOTICE"}]' \
  "commit makes a check release.yml isn't shown to make: More"
drifted "a check in a workflow of its own" '.jobs.audit = {"uses": "./.github/workflows/audit.yml"}' \
  "audit runs a workflow of its own"

# --- nothing else runs when it fails ------------------------------------------
# faults <workflow>: one line for each way a job could run, or write, although
# the version job refused.
faults() {
  yq -o=json '.' "$1" | jq -r '
    .jobs as $jobs
    | def needs($j): [$jobs[$j].needs // []] | flatten;
      def reaches($j): needs($j) | any(. == "version" or reaches(.));
      ($jobs.version
       | (select(has("if") or has("continue-on-error")) | "the version job can be skipped, or its failure ignored"),
         (.steps[] | select(has("if") or has("continue-on-error")) | "a step of the version job can be skipped, or its failure ignored"),
         (select(.permissions != {actions: "read", contents: "read"})
          | "the version job may do more or less than read runs and code"),
         (.steps[0] | select((.uses // "" | startswith("actions/checkout@") | not) or (.with // {} | has("ref") or has("repository")))
          | "the version job doesn'"'"'t start from the tagged commit"),
         (.steps[1:][] | select(has("uses")) | "a later step of the version job runs an action, which this can'"'"'t follow"),
         (select((.outputs != {version: "${{ steps.version.outputs.version }}", deb_version: "${{ steps.version.outputs.deb_version }}"})
                 or ([.steps[] | select(.id == "version" and (.run // "" | [scan("(?m)^ *version=.*$")] == ["version=${TAG#v}"]))] | length != 1))
          | "the step with the id version doesn'"'"'t just set version=${TAG#v}, or the job gives out something else"),
         (select(has("defaults") or any(.steps[]; has("shell"))) | "a step of the version job has a shell or defaults of its own"),
         (.steps[] | select(.run // "" | test("scripts/check-"))
          | select(.run | test("^bash scripts/[a-z-]+\\.sh( \"\\$VERSION\")? \\|\\| \\{\n  echo \"::error::[^\n]*\"\n  exit 1\n\\}\n?$") | not)
          | "a check does more than run its script and refuse: \(.name)")),
      (select(has("defaults")) | "every step has a shell or defaults of its own"),
      (select(.permissions != {}) | "a job with no permissions of its own gets some"),
      ($jobs | keys[] | select(. != "version")
       | (select(reaches(.) | not) | "\(.) doesn'"'"'t wait for the version job"),
         (select($jobs[.].if // "" | tostring | test("(always|failure|cancelled|success)\\s*\\("; "i")) | "\(.) can run after a failure"))'
}

if found=$(faults "$workflow") && [ -z "$found" ]; then
  pass "no other job of release.yml runs when the version job fails"
else
  fail "release.yml: $found"
fi
real=$failures

# planted <label> <yq edit> <the fault expected>
planted() {
  local found
  [ "$real" -eq 0 ] || return 0
  yq "$2" "$workflow" >"$work/planted.yml"
  found=$(faults "$work/planted.yml")
  if [ "$found" = "$3" ]; then pass "planted: $1"
  else fail "planted: $1: found '$found', want '$3'"; fi
}
planted "a job that waits for nothing" 'del(.jobs.ui.needs) | .jobs.linux.needs = "version"' \
  "ui doesn't wait for the version job"
planted "a release job that always runs" '.jobs.release.if = "always()"' "release can run after a failure"
planted "a release job that runs unless all passed" '.jobs.release.if = "!success()"' "release can run after a failure"
planted "a release job that runs either way" '.jobs.release.if = "success() || true"' "release can run after a failure"
planted "always, spelt otherwise" '.jobs.release.if = "Always ()"' "release can run after a failure"
planted "a version job that may fail" '.jobs.version."continue-on-error" = true' \
  "the version job can be skipped, or its failure ignored"
planted "a check that may be skipped" '.jobs.version.steps[-1].if = "false"' \
  "a step of the version job can be skipped, or its failure ignored"
planted "a version job that can write" '.jobs.version.permissions.contents = "write"' \
  "the version job may do more or less than read runs and code"
planted "a version job that can't read runs" 'del(.jobs.version.permissions.actions)' \
  "the version job may do more or less than read runs and code"
planted "a version job on main" '.jobs.version.steps[0].with.ref = "main"' \
  "the version job doesn't start from the tagged commit"
planted "a second checkout" '.jobs.version.steps |= [.[0], .[0] * {"with": {"ref": "main"}}] + .[1:]' \
  "a later step of the version job runs an action, which this can't follow"
planted "a version job with no checkout" 'del(.jobs.version.steps[0])' \
  "the version job doesn't start from the tagged commit"
# shellcheck disable=SC2016 # the step expands it, not this script
planted "a check left out for one person" \
  '(.jobs.version.steps[] | select(.name == "CI is green*")).run |= "[ \"$GITHUB_ACTOR\" != me ] || exit 0\n" + .' \
  "a check does more than run its script and refuse: CI is green on this commit"
gives="the step with the id version doesn't just set version=\${TAG#v}, or the job gives out something else"
planted "a version read from a step that isn't there" '.jobs.version.steps[1].id = "tag"' "$gives"
# shellcheck disable=SC2016 # the step expands it, not this script
planted "a version changed for one kind of tag" \
  '.jobs.version.steps[1].run |= sub("deb_version=", "version=${version%-beta*}\ndeb_version=")' "$gives"
planted "a version given out from somewhere else" '.jobs.version.outputs.version = "1.2.3"' "$gives"
planted "a check that's only parsed" '.jobs.version.steps[-1].shell = "bash -n {0}"' \
  "a step of the version job has a shell or defaults of its own"
planted "a shell for every step" '.defaults.run.shell = "bash -n {0}"' "every step has a shell or defaults of its own"
planted "permissions for every job" 'del(.permissions)' "a job with no permissions of its own gets some"

[ "$real" -eq 0 ] || echo "release-tag-checks_test: planted cases left out until the workflows themselves pass"
if [ "$failures" -eq 0 ]; then
  echo "release-tag-checks_test: all cases passed"
else
  echo "release-tag-checks_test: $failures case(s) failed"
  exit 1
fi
