#!/usr/bin/env bash
# release-tag-checks_test.sh - a pushed tag that fails a check publishes nothing,
# and one that passes publishes its own commit's files
#
# A tag pushed by hand starts release.yml with nothing checked before it. This
# reads that workflow and shows, with no tag and no release, that its version
# job makes the checks prepare-release.yml makes, and that no other job runs
# when one of them refuses:
# - the version job's own steps are run in order, as the runner runs them, with
#   a stand-in for each check that passes or refuses, and with only the
#   variables the step itself names. A check's step may name the version and the
#   token alone, and the job and the workflow none, since a variable set there
#   could change what a check reads;
# - every other job waits for the version job, through the jobs it needs, and
#   its condition, if it has one, calls no status function (always() and the
#   like), without which a job never runs after a failure;
# - prepare-release.yml is read too: a job or step it adds before its release
#   job that isn't one of the checks shown here fails this test, and so does a
#   new input to that job. Not read: the script that settles which commit to
#   release, and what shirabe's release workflow checks by itself;
# - the release job is run too, with a stand-in for gh: it publishes only when
#   the tag names the commit the run built, however the tag changed since, and
#   says what to do when it doesn't. That job can publish, so it's also held to
#   the permissions it has and to running no code from the repository;
# - no check of release.yml has the name of one of ci.yml's.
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
    '${{ runner.temp }}'*) echo "$work/temp${2#'${{ runner.temp }}'}" ;;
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

# --- nothing else runs when it fails, and the release job is as it's tested ----
# faults <workflow>: one line for each way a job could run, or write, although
# the version job refused, and for each way the release job could get round its
# looks at the tag, which are run further down.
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
         (select(has("env")) | "the version job sets a variable for all its steps"),
         (select(has("container")) | "the version job runs in a container, which can set variables of its own"),
         (.steps[] | select(.run // "" | test("scripts/check-"))
          | select((.env // {} | to_entries)
                   - ({VERSION: "${{ steps.version.outputs.version }}", GH_TOKEN: "${{ github.token }}"} | to_entries) != [])
          | "a check has a variable other than the version and the token: \(.name)"),
         (.steps[] | select(.run // "" | test("scripts/check-"))
          | select(.run | test("^bash scripts/[a-z-]+\\.sh( \"\\$VERSION\")? \\|\\| \\{\n  echo \"::error::[^\n]*\"\n  exit 1\n\\}\n?$") | not)
          | "a check does more than run its script and refuse: \(.name)")),
      ($jobs.release
       | (select(has("continue-on-error") or any(.steps[]; has("if") or has("continue-on-error")))
          | "a step of the release job can be skipped, or its failure ignored"),
         (select(has("defaults") or any(.steps[]; has("shell"))) | "a step of the release job has a shell or defaults of its own"),
         (select([.steps[].name][-2:] != ["The tag still names this commit, right before publishing", "Publish the release"])
          | "the release job doesn'"'"'t look at the tag right before it publishes, as its last step"),
         (select(.concurrency != {group: "release-${{ github.ref_name }}", "cancel-in-progress": false})
          | "two runs of one tag can change its draft at the same time"),
         (select(any(.steps[]; .uses // "" | startswith("actions/checkout@"))) | "the release job checks out the repository"),
         (select(.permissions != {contents: "write", "id-token": "write", attestations: "write"})
          | "the release job may do more or less than publish and attest")),
      (select(has("defaults")) | "every step has a shell or defaults of its own"),
      (select(has("env")) | "a variable is set for every job"),
      (select(.permissions != {}) | "a job with no permissions of its own gets some"),
      ($jobs | keys[] | select(. != "version")
       | (select(reaches(.) | not) | "\(.) doesn'"'"'t wait for the version job"),
         (select($jobs[.].if // "" | tostring | test("(always|failure|cancelled|success)\\s*\\("; "i")) | "\(.) can run after a failure"))'
}

if found=$(faults "$workflow") && [ -z "$found" ]; then
  pass "no other job of release.yml runs when the version job fails, and the release job can't skip its looks at the tag"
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
planted "a job that waits for nothing" 'del(.jobs.release-page.needs) | .jobs.linux.needs = "version"' \
  "release-page doesn't wait for the version job"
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
planted "a variable on the hand-run record's step" \
  '(.jobs.version.steps[] | select(.name == "The window*")).env.max_age_days = "90"' \
  "a check has a variable other than the version and the token: The window's hand part is current"
planted "a variable on another check's step" \
  '(.jobs.version.steps[] | select(.name == "CI is green*")).env.GH_REPO = "o/r"' \
  "a check has a variable other than the version and the token: CI is green on this commit"
planted "a token that isn't the job's own" \
  '(.jobs.version.steps[] | select(.name == "The window*")).env.GH_TOKEN = "other"' \
  "a check has a variable other than the version and the token: The window's hand part is current"
planted "a variable on the version job" '.jobs.version.env.BASH_ENV = "scripts/env.sh"' \
  "the version job sets a variable for all its steps"
planted "a container for the version job" '.jobs.version.container = {"image": "ubuntu:24.04", "env": {"GH_HOST": "example.com"}}' \
  "the version job runs in a container, which can set variables of its own"
planted "a variable for every job" '.env.GH_HOST = "example.com"' "a variable is set for every job"
planted "a look at the tag that's only parsed" \
  '(.jobs.release.steps[] | select(.name == "The tag still names*")).shell = "bash -n {0}"' \
  "a step of the release job has a shell or defaults of its own"
planted "a release job with a shell of its own" '.jobs.release.defaults.run.shell = "bash -n {0}"' \
  "a step of the release job has a shell or defaults of its own"
planted "a step between the last look and publishing" \
  '.jobs.release.steps = .jobs.release.steps[0:-1] + [{"name": "Wait", "run": "sleep 60"}] + .jobs.release.steps[-1:]' \
  "the release job doesn't look at the tag right before it publishes, as its last step"
planted "release jobs side by side" 'del(.jobs.release.concurrency)' \
  "two runs of one tag can change its draft at the same time"
planted "a release job that checks out" '.jobs.release.steps = [.jobs.version.steps[0]] + .jobs.release.steps' \
  "the release job checks out the repository"
planted "a release job that may do more" '.jobs.release.permissions.actions = "write"' \
  "the release job may do more or less than publish and attest"
planted "a look at the tag that may be skipped" \
  '(.jobs.release.steps[] | select(.name == "The tag still names*"))."continue-on-error" = true' \
  "a step of the release job can be skipped, or its failure ignored"
planted "permissions for every job" 'del(.permissions)' "a job with no permissions of its own gets some"

# --- the release job publishes only what its tag names -------------------------
# The whole release job is run, step by step, with a stand-in for gh that keeps
# what GitHub would hold: which commit the tag names, and the files on its draft.
# Each file says which commit it was built from. sha256sum and find are stand-ins
# too, since macOS lacks what the steps ask of them. An action isn't run, only
# noted; the attestation is the moment a tag can move while the job runs.
older=1111111111111111111111111111111111111111
newer=2222222222222222222222222222222222222222
github="$work/github"
mkdir -p "$work/bin"
cat >"$work/bin/gh" <<'EOF_GH'
#!/usr/bin/env bash
# $GITHUB_STATE/tag is "commit <sha>" for a lightweight tag, "tag <sha>" for an
# annotated one, "lost <sha>" for one whose annotation can't be read, "gone",
# "down" when GitHub doesn't answer, "odd" when the answer names nothing, or
# "page" when it isn't JSON.
state=$GITHUB_STATE
[ -n "${GH_TOKEN:-}" ] || exit 4
read -r kind sha <"$state/tag"
object="0000000000000000000000000000000000000000"
answer() {
  if [ "$filter" = "" ]; then printf '%s\n' "$1"; else jq -r "$filter" <<<"$1"; fi
}
filter=""
args=("$@")
for ((i = 0; i < $#; i++)); do
  [ "${args[i]}" != --jq ] || filter=${args[i + 1]}
done
upload() { # as gh does, it replaces a file only when told to
  mkdir -p "$state/draft"
  for file in "${args[@]}"; do
    case $file in */assets/*) ;; *) continue ;; esac
    if [ -e "$state/draft/${file##*/}" ] && [[ " ${args[*]} " != *" --clobber "* ]]; then
      echo "asset under the same name already exists: ${file##*/}" >&2
      exit 1
    fi
    cp "$file" "$state/draft/"
  done
}
case "$1 $2" in
  "api --paginate")
    if [ -d "$state/draft" ]; then answer '[{"id": 7, "draft": true, "tag_name": "v1.2.3"}]'; else answer '[]'; fi ;;
  "api repos/o/r/git/ref/tags/v1.2.3")
    case $kind in
      gone) echo '{"message": "Not Found", "status": "404"}'; echo "gh: Not Found (HTTP 404)" >&2; exit 1 ;;
      down) echo "error connecting to api.github.com" >&2; exit 1 ;;
      odd) answer '{}' ;;
      page) echo '<html>' ;;
      commit) answer "{\"object\": {\"type\": \"commit\", \"sha\": \"$sha\"}}" ;;
      *) answer "{\"object\": {\"type\": \"tag\", \"sha\": \"$object\"}}" ;;
    esac ;;
  "api repos/o/r/git/tags/$object")
    [ "$kind" = tag ] || { echo '{"message": "Server Error", "status": "500"}'; exit 1; }
    answer "{\"message\": \"bunki 1.2.3\", \"object\": {\"type\": \"commit\", \"sha\": \"$sha\"}}" ;;
  "release upload" | "release create") echo "write" >>"$CALLED"; upload ;;
  "release view") ls "$state/draft" ;;
  "release edit") echo "publish" >>"$CALLED"; touch "$state/published" ;;
  *) echo "the stand-in for gh doesn't know: $*" >&2; exit 97 ;;
esac
EOF_GH
printf '#!/usr/bin/env bash\ntrue\n' >"$work/bin/sha256sum"
cat >"$work/bin/find" <<'EOF_FIND'
#!/usr/bin/env bash
cd "$1" || exit 1
case "$*" in *'! -name checksums.txt'*) ls | grep -vx checksums.txt ;; *) ls ;; esac
EOF_FIND
chmod +x "$work/bin/gh" "$work/bin/sha256sum" "$work/bin/find"

# release_job <workflow> <commit the run built> <the tag> [<the tag from the
# attestation on>]: run the job's steps in order, up to the first that fails.
# The draft is left as the run before it left it.
release_job() {
  local count i uses name raw got vars dir
  : >"$work/called"
  : >"$work/log"
  echo "$3" >"$github/tag"
  rm -rf "$work/temp"
  mkdir -p "$work/temp/assets"
  echo "bunki.deb built from $2" >"$work/temp/assets/bunki.deb"
  echo "bunki.deb's sum, built from $2" >"$work/temp/assets/checksums.txt"
  yq -o=json '.jobs.release.steps' "$1" >"$work/steps.json"
  count=$(jq 'length' "$work/steps.json")
  for ((i = 0; i < count; i++)); do
    uses=$(jq -r ".[$i].uses // \"\"" "$work/steps.json")
    if [ -n "$uses" ]; then
      case $uses in
        actions/attest-build-provenance@*)
          echo attest >>"$work/called"
          [ -z "${4:-}" ] || echo "$4" >"$github/tag" ;;
      esac
      continue
    fi
    jq -r ".[$i].run" "$work/steps.json" >"$work/step.sh"
    vars=("PATH=$work/bin:$PATH" "HOME=$work" "RUNNER_TEMP=$work/temp" "GITHUB_REPOSITORY=o/r"
      "GITHUB_SHA=$2" "GITHUB_REF_NAME=v1.2.3" "GITHUB_REF=refs/tags/v1.2.3"
      "CALLED=$work/called" "GITHUB_STATE=$github")
    while IFS=$'\t' read -r name raw; do
      [ -n "$name" ] || continue
      got=$(value v1.2.3 "$raw" 2>"$work/log") || return 1
      vars+=("$name=$got")
    done < <(jq -r ".[$i].env // {} | to_entries[] | \"\(.key)\t\(.value)\"" "$work/steps.json")
    dir=$(value v1.2.3 "$(jq -r ".[$i].\"working-directory\" // \"$work/temp\"" "$work/steps.json")" 2>"$work/log") || return 1
    (cd "$dir" && env -i "${vars[@]}" bash -e "$work/step.sh") >"$work/log" 2>&1 || return 1
  done
}

# fresh [<file>]: no release for the tag but the draft with the notes, with that
# file on it when one is named.
fresh() {
  rm -rf "$github"
  mkdir -p "$github/draft"
  [ -z "${1:-}" ] || echo "$1 left over" >"$github/draft/$1"
}

# asked <case>: whether that case runs. All do, unless $only names one, as each
# planted fault does.
only=""
asked() { [ -z "$only" ] || [ "$only" = "$1" ]; }

# refuses <workflow> <label> <when: before or after> <the tag at that time> <what
# the message says>: one line for each thing wrong with how the job of the older
# commit's run ends when its tag is like that before, or only after, it attests.
refuses() {
  local message ended
  asked "$2, $3 the attestation" || return 0
  fresh
  if [ "$3" = before ]; then release_job "$1" "$older" "$4"; ended=$?
  else release_job "$1" "$older" "tag $older" "$4"; ended=$?; fi
  if [ -e "$github/published" ]; then
    echo "$2, $3 the attestation: the release job publishes the older commit's files under it"
  elif [ "$ended" -eq 0 ]; then
    echo "$2, $3 the attestation: the release job passes"
  elif [ "$3" = before ] && [ -s "$work/called" ]; then
    echo "$2, before the attestation: the release job went on to: $(tr '\n' ' ' <"$work/called")"
  else
    message=$(grep '^::error::' "$work/log")
    if ! grep -qi "$5" <<<"$message" || ! grep -q "This run published nothing" <<<"$message"; then
      echo "$2, $3 the attestation: the message doesn't say what happened and what to do: $(cat "$work/log")"
    elif ! grep -q "Keep the draft release" <<<"$message" || grep -qiE "(delet|remov)[a-z]* (the|this|that|any|its) draft" <<<"$message"; then
      echo "$2, $3 the attestation: the message doesn't keep the draft: $message"
    fi
  fi
}

# publishes <workflow> <label> <the tag>: one line when the run of the commit the
# tag names doesn't publish that commit's files, whatever was on the draft.
publishes() {
  asked "$2" || return 0
  if ! release_job "$1" "$newer" "$3"; then
    echo "$2: the release job fails: $(cat "$work/log")"
  elif [ ! -e "$github/published" ]; then
    echo "$2: the release job publishes nothing"
  elif grep -qv "built from $newer" "$github/draft"/*; then
    echo "$2: a published file wasn't built from the commit the tag names"
  fi
}

# moved_tags <workflow>: one line for each way the release job lets a tag that
# doesn't name its commit by, or stops one that does.
moved_tags() {
  local when
  fresh; publishes "$1" "a lightweight tag that didn't move" "commit $newer"
  fresh; publishes "$1" "an annotated tag that didn't move" "tag $newer"
  rm -rf "$github/draft" "$github/published"; publishes "$1" "a tag with no draft" "tag $newer"
  for when in before after; do
    refuses "$1" "a lightweight tag that moved" "$when" "commit $newer" "names $newer now.*built $older.*don't re-run"
    refuses "$1" "an annotated tag that moved" "$when" "tag $newer" "names $newer now.*built $older.*don't re-run"
    refuses "$1" "a deleted tag" "$when" gone "v1.2.3 is gone.*push the tag"
    refuses "$1" "a tag GitHub gives no answer about" "$when" down "couldn't read.*re-run this job"
    refuses "$1" "a tag whose annotation can't be read" "$when" "lost $older" "couldn't read.*re-run this job"
    refuses "$1" "a tag with an answer that names no commit" "$when" odd "couldn't read.*re-run this job"
    refuses "$1" "a tag with an answer that isn't JSON" "$when" page "couldn't read.*re-run this job"
  done
  # With no draft to upload to, the tag is read for its message too: first the
  # tag, then its annotation.
  if asked "a tag that can't be read for its message"; then
    for when in gone "lost $older"; do
      rm -rf "$github/draft" "$github/published"
      if release_job "$1" "$older" "tag $older" "$when" || [ -e "$github/draft" ]; then
        echo "a tag that can't be read for its message ($when): the release job goes on"
      elif ! grep -q "^::error::couldn't read the tag v1.2.3.*published nothing.*Re-run this job" "$work/log"; then
        echo "a tag that can't be read for its message ($when): the message doesn't say what to do: $(cat "$work/log")"
      fi
    done
  fi
  # The older run (always the real workflow, not a planted copy) stopped with its
  # files on the draft. The run of the commit the tag names now puts its own in
  # their place, and it can't publish beside a file it didn't build.
  if asked "a draft with the older commit's files"; then
    fresh
    if release_job "$workflow" "$older" "tag $older" "tag $newer"; then
      echo "a tag that moved while the job ran: the release job publishes the older commit's files under it"
    elif ! grep -qs "built from $older" "$github/draft/bunki.deb"; then
      echo "a tag that moved while the job ran: nothing was on the draft, so this shows nothing"
    else
      publishes "$1" "a draft with the older commit's files" "tag $newer"
    fi
  fi
  if asked "a draft with a file the run didn't build"; then
    fresh old-name.deb
    if release_job "$1" "$newer" "tag $newer" || [ -e "$github/published" ]; then
      echo "a draft with a file the run didn't build: the release job publishes it"
    elif ! grep -q "^::error::.*delete-asset v1.2.3.*re-run this job" "$work/log" || ! grep -q '^> old-name.deb$' "$work/log"; then
      echo "a draft with a file the run didn't build: the message doesn't say what to do: $(cat "$work/log")"
    fi
  fi
}

if found=$(moved_tags "$workflow") && [ -z "$found" ]; then
  pass "the release job publishes the files of the commit its tag names, and stops when the tag moved, is gone or can't be read"
else
  while read -r line; do fail "$line"; done <<<"$found"
fi
real=$failures

# unmoved <label> <yq edit> <what moved_tags has to say of the case it names>
unmoved() {
  local found
  [ "$real" -eq 0 ] || return 0
  yq "$2" "$workflow" >"$work/planted.yml"
  found=$(only=${3%%: *}; moved_tags "$work/planted.yml")
  if [ "${found:0:${#3}}" = "$3" ]; then pass "planted: $1"
  else fail "planted: $1: found '$found', want '$3'"; fi
}
unmoved "no look before the attestation" \
  'del(.jobs.release.steps[] | select(.name == "The tag still names this commit"))' \
  "a lightweight tag that moved, before the attestation: the release job went on to: attest"
unmoved "no look before publishing" \
  'del(.jobs.release.steps[] | select(.name == "The tag still names this commit, right before publishing"))' \
  "a deleted tag, after the attestation: the release job publishes the older commit's files under it"
# shellcheck disable=SC2016 # the step expands it, not this script
{
  unmoved "an annotated tag taken for its commit" \
    '(.jobs.release.steps[] | select(.name == "The tag still names*")).run |= sub("= tag \]", "= never ]")' \
    "an annotated tag that didn't move: the release job fails"
  unmoved "an upload that replaces nothing" \
    '(.jobs.release.steps[] | select(.name == "Upload the assets*")).run |= sub(" --clobber", "")' \
    "a draft with the older commit's files: the release job fails"
  unmoved "older files left in place" \
    '(.jobs.release.steps[] | select(.name == "Upload the assets*")).run |= sub("--clobber \"\$ASSETS\"/\*", "--clobber \"$ASSETS\"/checksums.txt")' \
    "a draft with the older commit's files: a published file wasn't built from the commit the tag names"
  unmoved "files left beside the older ones" \
    '(.jobs.release.steps[] | select(.name == "The draft holds*")).run = "true"' \
    "a draft with a file the run didn't build: the release job publishes it"
}

# --- no check of release.yml is named like one of ci.yml's ----------------------
# A release asks for ci.yml's jobs by name and takes the newest check of that name
# on the commit, whichever workflow made it. A job here with the same name, skipped
# when a tag is refused, would then stop the next release of that commit.
# same_names <release.yml> <ci.yml> <jobs left out>: one line for each check name
# both have, as GitHub shows it, a matrix job once for each combination ("core
# (ubuntu-latest)"). A job whose names can't be known from the file is named too.
# The jobs of ci.yml that release-unlisted-jobs.txt leaves out aren't compared: no
# release asks for them, so a skipped check of the same name stops none.
same_names() {
  jq -rn --rawfile left_out "$3" --slurpfile release <(yq -o=json '.' "$1") --slurpfile ci <(yq -o=json '.' "$2") '
    def combinations_of($matrix):
      if $matrix == null then [null]
      elif ($matrix | type) != "object" or ($matrix | has("include") or has("exclude"))
        or ([$matrix[] | type] | all(. == "array") | not) then []
      else reduce ($matrix | to_entries[]) as $axis ([{}]; [.[] as $so_far | $axis.value[] | $so_far + {($axis.key): .}])
      end;
    def names:
      (.value.name // .key) as $name
      | if .value.uses then []
        else [combinations_of(.value.strategy.matrix)[] as $values
          | if $values == null then $name
            elif $name | contains("${{") then
              reduce ($values | to_entries[]) as $axis ($name;
                gsub("\\$\\{\\{\\s*matrix\\.\($axis.key)\\s*\\}\\}"; $axis.value | tostring))
            else "\($name) (\([$values[] | tostring] | join(", ")))" end]
        end;
    def jobs: [.jobs | to_entries[] | {id: .key, names: names}];
    [$left_out | split("\n")[] | capture("^\\s*(?<id>[A-Za-z0-9_-]+):\\s") | .id] as $unasked
    | ($release[0] | jobs) as $ours | ($ci[0] | jobs | map(select(.id | IN($unasked[]) | not))) as $theirs
    | ({"release.yml": $ours, "ci.yml": $theirs} | to_entries[] | .key as $file | .value[]
       | select(.names == [] or any(.names[]; contains("${{")))
       | "the check names of the job \(.id) of \($file) can'"'"'t be known, so nothing shows the two files share none"),
      ([$theirs[].names[]] as $taken | $ours[] | .id as $id | .names[] | select(IN($taken[]))
       | "the job \($id) of release.yml makes a check named \(.), as ci.yml does")'
}

ci="$root/.github/workflows/ci.yml"
unlisted="$work/unlisted-now.txt"
: >"$unlisted"
if [ -e "$root/.github/workflows/release-unlisted-jobs.txt" ]; then
  cat "$root/.github/workflows/release-unlisted-jobs.txt" >"$unlisted"
fi
if found=$(same_names "$workflow" "$ci" "$unlisted") && [ -z "$found" ]; then
  pass "no check of release.yml has the name of one of ci.yml's"
else
  while read -r line; do fail "$line"; done <<<"$found"
fi
real=$failures

# same <label> <yq edit of release.yml> <yq edit of ci.yml> <what same_names has to say> [<line leaving one more job out>]
same() {
  local found
  [ "$real" -eq 0 ] || return 0
  yq "$2" "$workflow" >"$work/planted.yml"
  yq "$3" "$ci" >"$work/planted-ci.yml"
  { cat "$unlisted"; printf '\n%s\n' "${5:-}"; } >"$work/planted-unlisted.txt"
  found=$(same_names "$work/planted.yml" "$work/planted-ci.yml" "$work/planted-unlisted.txt")
  if [ "$found" = "$4" ]; then pass "planted: $1"
  else fail "planted: $1: found '$found', want '$4'"; fi
}
# The job of ci.yml in each case is planted too. A real one could be left out by
# release-unlisted-jobs.txt, and the case would then fail with nothing wrong.
same "a job named by its id like one of ci.yml's" '.jobs.planted = .jobs.release-page' '.jobs.planted = {}' \
  "the job planted of release.yml makes a check named planted, as ci.yml does"
same "a job of ci.yml named like one here" . '.jobs.planted.name = "release-page"' \
  "the job release-page of release.yml makes a check named release-page, as ci.yml does"
same "a job given a name with a runner" '.jobs.core.name = "planted (ubuntu-latest)"' \
  '.jobs.planted.name = "planted (ubuntu-latest)"' \
  "the job core of release.yml makes a check named planted (ubuntu-latest), as ci.yml does"
same "a matrix job here" '.jobs.planted.strategy.matrix.os = ["windows-latest", "macos-latest"]' \
  '.jobs.planted-macos.name = "planted (macos-latest)"' \
  "the job planted of release.yml makes a check named planted (macos-latest), as ci.yml does"
# shellcheck disable=SC2016 # the workflow expands it, not this script
{
  same "a matrix job in ci.yml" '.jobs.linux.name = "try 2 on x64"' \
    '.jobs.try = {"name": "try ${{ matrix.n }} on ${{ matrix.arch }}", "strategy": {"matrix": {"n": [1, 2], "arch": ["x64"]}}}' \
    "the job linux of release.yml makes a check named try 2 on x64, as ci.yml does"
  same "a matrix made while it runs" '.jobs.core.strategy.matrix = "${{ fromJSON(needs.version.outputs.m) }}"' . \
    "the check names of the job core of release.yml can't be known, so nothing shows the two files share none"
}
same "a job that calls a workflow" . '.jobs.audit = {"uses": "./.github/workflows/audit.yml"}' \
  "the check names of the job audit of ci.yml can't be known, so nothing shows the two files share none"
same "a job that calls a workflow, left out" . '.jobs.audit = {"uses": "./.github/workflows/audit.yml"}' \
  "" "audit: its own workflow runs on every push"
same "another job left out hides nothing" . '.jobs.planted.name = "release-page" | .jobs.other = {}' \
  "the job release-page of release.yml makes a check named release-page, as ci.yml does" "other: only on pull requests"

[ "$real" -eq 0 ] || echo "release-tag-checks_test: planted cases left out until the workflows themselves pass"
if [ "$failures" -eq 0 ]; then
  echo "release-tag-checks_test: all cases passed"
else
  echo "release-tag-checks_test: $failures case(s) failed"
  exit 1
fi
