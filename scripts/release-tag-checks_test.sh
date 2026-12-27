#!/usr/bin/env bash
# release-tag-checks_test.sh - a pushed tag that fails a check publishes nothing
# A tag pushed by hand starts release.yml with nothing checked before it. This
# reads that workflow and shows, with no tag and no release, that its version
# job makes the checks prepare-release.yml makes, and that no other job runs
# when one of them refuses:
# - the version job's own steps are run in order, as the runner runs them, with
#   a stand-in for each check that passes or refuses;
# - every other job waits for the version job, through the jobs it needs, and
#   has no condition that would run it after a failure.
# The same reading is then tried on copies of the workflow with a fault planted
# in each, so a rule that stopped working fails here.
#
# Usage: bash scripts/release-tag-checks_test.sh (from anywhere)
# Needs: yq (mikefarah v4) and jq.
set -u

root=$(cd "$(dirname "$0")/.." && pwd)
workflow="$root/.github/workflows/release.yml"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
failures=0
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
# and arguments, and refuses when it's the one named in $REFUSE.
checks='check-readme-version check-ci-green check-window-record'
mkdir -p "$work/repo/scripts" "$work/repo/packaging"
for check in $checks; do
  cat >"$work/repo/scripts/$check.sh" <<'EOF'
#!/usr/bin/env bash
name=$(basename "$0" .sh)
echo "$name $*" >>"$CALLED"
[ "$name" != "$REFUSE" ]
EOF
done
printf '#!/usr/bin/env bash\necho 1.2.3\n' >"$work/repo/packaging/deb-version.sh"
chmod +x "$work/repo/packaging/deb-version.sh"

# version_job <tag> <check that refuses, or "">: run the job's steps one after
# another, as the runner does, up to the first that fails.
version_job() {
  local count i
  : >"$work/called"
  : >"$work/output"
  count=$(yq '.jobs.version.steps | length' "$workflow")
  for ((i = 0; i < count; i++)); do
    i=$i yq '.jobs.version.steps[env(i)].run // ""' "$workflow" >"$work/step.sh"
    (cd "$work/repo" && TAG=$1 VERSION=${1#v} REFUSE=$2 CALLED="$work/called" \
      GITHUB_OUTPUT="$work/output" bash -e "$work/step.sh") >"$work/log" 2>&1 || return 1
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

for tag in v1.2.3 v1.2.3-rc.1; do
  if ! version_job "$tag" ""; then
    fail "$tag: the version job fails with every check passing: $(cat "$work/log")"
  fi
  cp "$work/called" "$work/passing"
  for check in $checks; do
    if ! grep -q "^$check " "$work/passing"; then
      fail "$tag: release.yml doesn't check $(unchecked "$check")"
    elif version_job "$tag" "$check"; then
      fail "$tag: the version job passes when $check refuses"
    else
      pass "$tag: the version job fails when $check refuses"
    fi
  done
done
if grep -qx 'check-readme-version 1.2.3-rc.1' "$work/passing" &&
  grep -qx 'check-window-record 1.2.3-rc.1' "$work/passing"; then
  pass "the README and the record are checked for the tag's own version"
else
  fail "the README or the record isn't checked for the tag's own version: $(cat "$work/passing")"
fi

# A refusal ends with what to do about the tag, which stays where it is.
version_job v1.2.3 check-ci-green
if grep -q '^::error::nothing was built or published.*re-run' "$work/log"; then
  pass "a refusal over ci.yml says to re-run"
else
  fail "a refusal over ci.yml doesn't say what to do next: $(cat "$work/log")"
fi
version_job v1.2.3 check-window-record
if grep -q '^::error::nothing was built or published.*delete this tag' "$work/log"; then
  pass "a refusal over the record says to delete the tag"
else
  fail "a refusal over the record doesn't say what to do next: $(cat "$work/log")"
fi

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
         (select(.permissions | type != "object" or any(.[]; . != "read")) | "the version job can write")),
      (select(.permissions != {}) | "a job with no permissions of its own gets some"),
      ($jobs | keys[] | select(. != "version")
       | (select(reaches(.) | not) | "\(.) doesn'"'"'t wait for the version job"),
         (select($jobs[.].if // "" | tostring | test("always|failure|cancelled")) | "\(.) can run after a failure"))'
}

if found=$(faults "$workflow") && [ -z "$found" ]; then
  pass "no other job of release.yml runs when the version job fails"
else
  fail "release.yml: $found"
fi

# planted <label> <yq edit> <the fault expected>
planted() {
  local found
  yq "$2" "$workflow" >"$work/planted.yml"
  found=$(faults "$work/planted.yml")
  if [ "$found" = "$3" ]; then pass "planted: $1"
  else fail "planted: $1: found '$found', want '$3'"; fi
}
planted "a job that waits for nothing" 'del(.jobs.ui.needs) | .jobs.linux.needs = "version"' \
  "ui doesn't wait for the version job"
planted "a release job that always runs" '.jobs.release.if = "always()"' "release can run after a failure"
planted "a version job that may fail" '.jobs.version."continue-on-error" = true' \
  "the version job can be skipped, or its failure ignored"
planted "a check that may be skipped" '.jobs.version.steps[-1].if = "false"' \
  "a step of the version job can be skipped, or its failure ignored"
planted "a version job that can write" '.jobs.version.permissions.contents = "write"' "the version job can write"
planted "permissions for every job" 'del(.permissions)' "a job with no permissions of its own gets some"

if [ "$failures" -eq 0 ]; then
  echo "release-tag-checks_test: all cases passed"
else
  echo "release-tag-checks_test: $failures case(s) failed"
  exit 1
fi
