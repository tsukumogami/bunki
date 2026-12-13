---
schema: plan/v2
status: Active
execution_mode: single-pr
split_mode_source: none
tracking_level: none
upstream: docs/designs/DESIGN-bunki-workflow-step-line.md
milestone: "bunki workflow step line"
step_count: 5
---

# PLAN: bunki workflow step line

## Status

Active

## Scope Summary

bunki-core starts koto as a second program, in one shape only:
`koto session list --execution-dir <folder>`, run through a new runner
package that every read-only guard holds to that shape. It serves the selected
task's running root workflows on `GET /api/tasks/{id}/steps` as a
`bunki.steps/v1` document, and the page shows each one's id, state and last
activity directly under the conversation header. Passed steps wait for a koto
release that answers `--steps`, and get their own plan.

## Decomposition Strategy

Walking skeleton. Step 1 crosses the whole path on one fixture task: the page's
step line, the new route, the step read, the koto runner and a fake koto
answering one running root workflow, with every read-only guard taught koto's
one shape in the same step, since CI fails as soon as bunki-core starts a
program the guards don't know. Step 2 adds the cases where nothing is shown or
the fixed sentence is shown. Later steps keep the line true to the selected
task, bound the koto reads under load, and update the docs that say bunki-core
runs only niwa. Everything lands in one pull request, so no merged commit says
"only niwa" while koto runs.

## Steps






## Implementation Sequence

The steps run in order. Steps 3, 4 and 5 each need only what step 1 built, but
each is detailed after the step before it reaches its terminal, so they run one
after another in this pull request.
