---
schema: plan/v2
status: Active
execution_mode: single-pr
split_mode_source: none
tracking_level: none
upstream: docs/designs/DESIGN-bunki-walk-fv11.md
milestone: "bunki FV11 walk on v0.7.0"
step_count: 1
---

# PLAN: bunki FV11 walk on v0.7.0

## Status

Active

## Scope Summary

Walk FV11's eleven Evidence clauses on Ubuntu 24.04 against the released
bunki v0.7.0 and niwa v0.60.0, in the existing walk VM and a niwa workspace
built for the walk, and record the results in `desktop/test/walks-v0.7.0.md`
with a release-free J7 procedure in `desktop/test/app-walks.md`, in one docs
pull request. macOS is cut by the owner (2026-12-16); fixing defects,
releasing, merging, tagging and closing issues are out.

## Decomposition Strategy

One step, which is its own walking skeleton: it crosses the whole path the
design opens, from the VM and the workspace through the packaged app to the
written record and the pull request. The walk, the results file, the J7
section and the pull request don't come apart usefully: the results can't be
written before the walk, and nothing short of the full record lets the owner
call FV11. The step follows the design's four implementation phases in
order.

## Steps

### Step 1: the FV11 walk on v0.7.0 is recorded clause by clause in one docs pull request

**Goal**: Walk FV11's eleven Evidence clauses in the Ubuntu 24.04 walk VM
against bunki v0.7.0 and niwa v0.60.0, in the fifteen-session workspace the
design lays out, then write `desktop/test/walks-v0.7.0.md` and the J7 section
of `desktop/test/app-walks.md` from the notes and open one docs pull request
carrying them with this chain's documents.

**Type**: docs

**Complexity**: simple

**Files**: `desktop/test/walks-v0.7.0.md`, `desktop/test/app-walks.md`

**Acceptance Criteria**:

- [ ] Every acceptance criterion in `docs/prds/PRD-bunki-walk-fv11.md`
  holds for the pull request, each checked as that criterion states.
- [ ] `desktop/test/walks-v0.7.0.md` has `## Release`, `## Ubuntu 24.04`,
  `## FV11's Evidence, clause by clause` and `## Defects` in that order, one
  `J7a` to `J7k` Ubuntu result line each reading held, not held or not
  walked, and eleven quoted clauses each followed by an Ubuntu line with its
  sub-clause's verdict word and `macOS: cut by the owner (2026-12-16).`
- [ ] Each digest in `## Release` equals the one `gh release view v0.7.0
  --repo tsukumogami/bunki --json assets` gives for that asset.
- [ ] `desktop/test/app-walks.md` has a `## J7` section with a J7 setup,
  J7a to J7k and a clause-to-sub-clause table, and the added lines name no
  version number.
- [ ] Every not-held line links a `github.com/tsukumogami/bunki/issues/`
  issue filed by the walk; every line blaming niwa reads not walked and
  links a `github.com/tsukumogami/niwa/issues/` issue.
- [ ] `git diff --name-only origin/main...HEAD` lists only `.md` files under
  `docs/` and `desktop/test/`, no image among them.
- [ ] The privacy greps the design's Phase 4 lists print nothing over the
  diff, the commit messages and the pull request body, and `git grep -n
  'wip/'` finds nothing outside rule text.
- [ ] The VM is left as found: no firewall table, no stand-in `niwa`, the
  colour scheme at its starting value, and every walk session stopped.

**Check**: On the pull request's branch, run `grep -cE '^- J7[a-k], Ubuntu:
(held|not held|not walked)\.' desktop/test/walks-v0.7.0.md` and see `11`;
run `grep -c 'macOS: cut by the owner (2026-12-16)\.' desktop/test/walks-v0.7.0.md`
and see `11`; run `git diff --name-only origin/main...HEAD | grep -vE
'^(docs|desktop/test)/.*\.md$'` and see no output.

**Dependencies**: None
