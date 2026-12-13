---
schema: prd/v1
status: Draft
problem: |
  A developer following a task in bunki's page can read what the task said and
  did, but when the task runs a koto workflow they can't see which step it's on.
  Finding out means leaving the page, finding the task's workspace folder, and
  asking koto from a terminal opened there, once per task, every time they want
  to know where a long-running task stands.
goals: |
  Beside the task a developer is reading, bunki shows the step each of its
  running koto workflows is on, with the time koto last recorded activity, read
  from koto in the task's own folder. A task with no running workflow shows no
  step line, and a step bunki can't read is reported as unreadable rather than
  shown stale. Once koto reports step history, the same line shows the steps
  already passed, each with the time it was entered.
upstream: docs/briefs/BRIEF-bunki-workflow-step-line.md
---

# PRD: bunki workflow step line

## Status

Draft

## Problem Statement

bunki's page lists a developer's niwa-dispatched tasks and shows each task's
conversation: its prompts, one line per burst of tool calls, each turn's
closing message, and a mark saying whether the task is working or waiting on
them. That's enough for a task that is only a conversation. A task started as
a shirabe skill, such as one that scopes a feature or works an issue, also
runs a koto workflow, and the workflow is where its progress lives. koto
knows the task is in its `hop_prd` step and when it last did something there.
The conversation doesn't say that in a form a person can pick out; the step
changes are buried among tool calls.

So a developer who wants to know how far along a task is leaves the page.
They find which workspace folder the task runs in, open a terminal there and
ask koto, because koto answers from the folder it's run in, and under its
cloud backend it only sees everything a task did when it's run from that
task's own folder. With several skill-driven tasks running, that check
repeats for each one.

koto 0.48 can list the workflows in a folder with their current state and the
time of each one's last event, but not the steps a workflow has already
passed. The steps-passed half of the brief's outcome therefore arrives in two
parts: the current step now, and the passed steps once koto's listing reports
them (requested from koto as tsukumogami/koto#943).

## Goals

- A developer reading a task sees, without leaving the page, the step each of
  that task's running koto workflows is on, with the time koto last recorded
  activity in it, and the label says it's last activity, not when the step
  began.
- The times and step names are koto's own, so they agree with what koto
  prints for the same folder from a terminal.
- A task that runs no workflow looks as it does today.
- When the step can't be read, the page says so; a step on the page is never
  one an earlier read left behind.
- Once koto reports step history, the developer also sees the steps a
  workflow has passed, in order, each with the time it was entered, still
  with no count of steps.

## User Stories

- As a developer who started a task as a shirabe skill an hour ago, I want to
  select it and read which step its workflow is on and when it last did
  something, so that I can tell whether it's moving without opening a
  terminal in its folder.
- As a developer reading a task I started as a plain request, I want the page
  to show its conversation exactly as before, with no empty step box or "no
  workflow" placeholder, so that nothing suggests something is missing.
- As a developer selecting a skill-driven task while bunki can't read koto
  (koto isn't installed, fails, or is too slow), I want a short note that the
  step can't be read where the step would be, and no step from an earlier
  read, so that I can trust any step I do see is current. When the read works
  again, the step comes back.
- As a developer whose task runs more than one top-level workflow at once
  (for example a delivery run driving a scoping run), I want each workflow's
  step on its own line, so that I see both rather than whichever bunki
  happened to pick.
- As a developer with a koto that reports step history, I want to see the
  steps a workflow already passed, oldest first, each with the time it was
  entered, so that I can tell how far into its chain it is without any count
  of steps.

## Requirements

### Functional

- **R1. Where the step is read.** bunki-core reads a task's workflows by
  running `koto session list --execution-dir <folder>`, where `<folder>` is
  the task's instance folder as niwa's session listing reports it
  (`instance_path`), with that same folder as the working folder of the koto
  run. bunki-core uses no other koto command for this feature; in particular
  it doesn't use `koto session workflows`.
- **R2. Which workflows show.** From koto's answer bunki keeps each row that
  is running (`status: running`), has no parent workflow (`parent_workflow`
  null), isn't an anchor (`kind` not `anchor`), and isn't a shirabe
  skill-session store (state `open`). Every other row is ignored. A task
  whose answer keeps no row has no running workflow.
- **R3. What a shown workflow says.** For each kept row the page shows the
  workflow's name, its current state name exactly as koto gives it (for
  example `hop_prd`), and the row's `finished_at` time, labelled as last
  activity. The page doesn't call that time the start of the step.
- **R4. Several workflows.** When more than one row is kept, each gets its own
  line, the most recent last activity first.
- **R5. Where it's shown.** The step line belongs to the task the developer
  has selected and sits with that task's conversation. It doesn't displace
  the task's mark, the conversation, or the message box, and the task list's
  rows don't change. The design names the exact place.
- **R6. No workflow, no line.** A task with no kept row shows no step line:
  no element, no placeholder text, nothing taking space. So does a task whose
  instance folder niwa doesn't report or that no longer exists as a folder;
  bunki doesn't run koto for it.
- **R7. Can't be read.** When bunki can't read the step, the page shows the
  sentence "The workflow step can't be read." where the step line would be,
  and no step name or time. This covers: koto not found on bunki's search
  path; koto exiting with any status but 0 (apart from the one case in R12);
  koto not answering within its time limit; an answer that isn't the listing
  document koto 0.48 prints; an instance folder that isn't a clean absolute
  path; and a row that would be kept by R2 apart from its status, whose
  status is `unreadable`.
- **R8. Never stale.** A step is shown only from the most recent read for the
  selected task. A failed read replaces any step on screen with R7's
  sentence; it never keeps the previous step. Selecting another task clears
  the previous task's step line at once. When the page loses its connection
  to bunki-core, the step line shows R7's sentence until a read succeeds.
- **R9. No counts.** Nothing on the page shows a count, fraction, percentage
  or progress bar of steps.
- **R10. The rest of the page carries on.** A failed or slow koto read never
  delays or empties the task list, the conversation, or the marks, and never
  makes the page say it lost its connection to bunki.

### Later part: passed steps, once koto reports them

These apply once a koto whose `session list --execution-dir <DIR> --steps`
answers is installed. The listing with `--steps` adds a `steps` object to each
non-anchor row: `complete` (false when part of the run's log couldn't be read,
with a short `reason`), and `entries`, every state the run entered, oldest
first, the last being the current state, each with `entered_at`, the time of
the event that moved the run into it. koto 0.48 refuses `--steps` with exit
status 2.

- **R11. Passed steps.** For each kept row whose answer carries `steps`, the
  page shows the current step with its `entered_at`, labelled as when the step
  began, and each earlier entry as a passed step with its own `entered_at`,
  oldest first. A state entered twice appears twice. When `complete` is false
  the page shows what was read and says earlier steps couldn't be read.
- **R12. Falling back.** When koto refuses `--steps` as a usage error (exit
  status 2), the page shows R3's current step with last activity and no passed
  steps, and doesn't treat it as R7's unreadable case. The design decides
  whether this release already asks with `--steps` and falls back, or adds the
  flag later.

### Non-functional

- **R13. Read-only.** bunki-core still writes files only under its data
  directory, and the only new program it runs is koto, only with the argument
  shape the design names (R1's, plus `--steps` if the design adopts R12 now),
  and only with a working folder that is the instance folder named in the
  same run's arguments, taken from niwa's current listing. Every guard that
  holds niwa's commands today (lint rules, the dependency-graph check, the
  sentinel, the end-to-end check under strace) holds koto's the same way,
  each with a planted violation that fails it.
- **R14. The person's koto.** The koto read answers as koto does for the
  developer in that folder, whichever session backend their koto uses: koto
  gets the environment niwa gets plus the variables whose names start with
  `KOTO_SESSION_`, which configure koto's session backend. Those variables
  never reach niwa.
- **R15. Finding koto.** bunki-core finds koto as it finds niwa: the first
  regular executable file named `koto` in the absolute, existing directories
  of its search path, never in the working folder.
- **R16. Freshness.** A step change in koto shows on the page within 10
  seconds while the task is selected, the bound the page already meets for
  marks.
- **R17. Cost.** The koto read runs at most once per poll for the selected
  task only, never for unselected tasks, and has its own time limit of 3
  seconds, under the page's 4-second read limit.
- **R18. What this changes in earlier requirements.** The programs bunki-core
  may run, as listed in the start-and-talk PRD's R29, the read-only page
  PRD's R27 and the unsigned desktop package PRD's R18, grow by koto with the
  argument shape of R13, and by nothing else. Looking at tasks still changes
  no file outside bunki's data directory.

## Acceptance Criteria

- [ ] With a fake koto in the fixture whose listing for a task's instance
      folder holds one running root row in state `hop_prd` with `finished_at`
      `2026-12-13T14:27:37.960Z`, selecting that task shows the workflow's
      name, `hop_prd` and that time, labelled as last activity. (R1, R3)
- [ ] The fake koto's call log shows it was run as exactly `koto session list
      --execution-dir <instance folder>` (plus `--steps` only if the design
      adopts it now), with the working folder equal to that instance folder.
      (R1, R13)
- [ ] With a listing holding, besides the row above, an anchor row, a row
      with a parent workflow, a terminal row, a cancelled row and a running
      root row in state `open`, only the first row is shown. (R2)
- [ ] With two running root rows, both show, each on its own line, the one
      with the later `finished_at` first. (R4)
- [ ] The step line appears with the selected task's conversation; the task's
      mark and message box are still shown, and the task list's rows render
      exactly as without this feature. (R5)
- [ ] For a task whose listing keeps no row, and for a task whose instance
      folder has been removed, the page holds no step-line element and no
      text about a workflow, and for the removed folder the fake koto's call
      log holds no call. (R6)
- [ ] With koto missing from the search path, with a fake koto that exits 3,
      with one that doesn't answer within 3 seconds, with one that prints
      text that isn't the listing document, with a task whose instance path
      is `inst/../x`, and with a fake koto whose only root non-anchor row has
      status `unreadable`, the page shows "The workflow step can't be read."
      and no step name or time. (R7)
- [ ] After a successful read shows a step, making the next read fail
      replaces the step with the sentence on the following poll, and a later
      successful read brings the step back. (R7, R8)
- [ ] Selecting a second task never shows the first task's step, even when
      the first task's read answers after the switch. (R8)
- [ ] With the core stopped while a step is shown, the step line shows the
      sentence instead of the step. (R8)
- [ ] No rendered text on the page matches a step count or fraction (such as
      `3/5`, `3 of 5`, a percentage) and no progress element is rendered. (R9)
- [ ] With a fake koto that sleeps 10 seconds, the task list and
      conversation answers still arrive within their existing bounds, the
      marks still show, and the page never shows "Lost connection to
      bunki." (R10)
- [ ] (Later part, or now if the design adopts it.) With a fake koto that
      accepts `--steps` and answers entries `brief_run` then `hop_prd`, the
      page shows `brief_run` as a passed step with its `entered_at` and
      `hop_prd` as the current step with its `entered_at`, labelled as when it
      began. With `complete: false` it also says earlier steps couldn't be
      read. (R11)
- [ ] With a fake koto that refuses `--steps` with exit 2 and answers the
      listing without it, the page shows the current step with last activity
      and no passed steps, not the unreadable sentence. (R12)
- [ ] The dependency-graph check, the lint fixture, the sentinel and the
      strace allow-list each fail on a planted koto run with another argument
      shape or another working folder, and pass on the real code; the sentinel
      run with koto in the fixture finds no file changed outside the data
      directory. (R13)
- [ ] With a `KOTO_SESSION_` canary variable and a variable outside both
      allow-lists in bunki-core's environment, the fake koto's call log shows
      the canary and not the other variable, and the fake niwa's call log
      shows neither. (R14)
- [ ] With koto in a search-path directory that also holds niwa, and in a
      different search-path directory, the read finds it; with a `koto` only
      in the task's instance folder or in a relative PATH entry, it never runs
      and the page reads as R7. (R15)
- [ ] A state change written to the fake koto's answer shows on the page
      within 10 seconds while the task is selected. (R16)
- [ ] Over one minute with 20 listed tasks and one selected, the fake koto's
      call log holds only calls for the selected task's folder, at most one
      per poll. (R17)
- [ ] The strace allow-list accepts exactly niwa's six shapes and koto's
      shape (or shapes) from R13, and its self-test fails on a planted
      `koto next`. (R18)

## Out of Scope

- Any count or fraction of steps ("3/5"), progress bar or percentage.
- Step lines in the task list's rows, or for tasks that aren't selected.
- Grouping or banding the task list by state, and a separate work panel.
- Readable names for koto states; the page shows the raw state name.
- Starting tasks, replying to them, messaging them, or answering their
  permission requests (start and talk shipped separately).
- Any change to koto, niwa or shirabe, or depending on an unreleased version
  of them. The passed-steps part waits for a released koto that reports
  them; this feature doesn't require it.
- `koto session workflows`, the per-agent-session view, which doesn't answer
  for real dispatched tasks.

## Decisions and Trade-offs

### Decision: Deliver the step line in two parts

The brief asked for the current step and the passed steps, each with its
time. koto 0.48's folder listing gives the current state and the time of the
workflow's last event, nothing about earlier steps, and its per-agent-session
view didn't answer for any real dispatched task when tried. The project owner
chose to ship the current step with its last-activity time now and add passed
steps when koto's listing reports them, rather than drop the feature or wait
for koto. The cost: until then the time shown is last activity, which moves
on any event in the step, not when the step began, so the label has to say
so.

### Decision: Which rows count as a running workflow

A task's folder holds every koto session run there: anchors that tie an
agent session to its workflows, child workflows a parent spawned, finished
runs, and the stores shirabe skills keep their working state in, which sit in
state `open` for their whole life. Showing all of them would bury the step.
Keeping running, root, non-anchor rows that aren't in state `open` leaves the
skill's own chain (a `deliver` run, a `scope` run). The last test leans on a
shirabe convention, not on anything koto marks, so a workflow whose real
state is named `open` would be hidden, and a shirabe store renamed away from
`open` would show. That's accepted for now and recorded as a known
limitation.

### Decision: The selected task only

The brief puts the step "beside the task". Reading koto for every listed task
on every poll would run one koto process per task every 5 seconds; reading
for the selected one runs one. The developer reads a step while reading the
task, so the step sits with the selected task's conversation, and the list
rows stay as they are.

### Decision: Unreadable is shown, never hidden

A failed read could show nothing, which looks the same as a task with no
workflow. The brief rules that out: a step on the page must be current, and
an unreadable one must say so. So every failure in R7 shows the sentence,
and the no-line case is kept for a successful read that finds no running
workflow.

## Known Limitations

- Until koto reports step history, the time shown is the workflow's last
  activity, which context writes and evidence move as well as step changes.
- The filter in R2 depends on shirabe naming its skill-session stores' state
  `open`.
- State names are koto's raw names (`hop_prd`), not words written for a
  reader.
- koto's listing reads every listed session's log, so a folder with very
  many sessions makes the read slower; measured at 0.3 to 0.5 seconds per
  instance under the cloud backend.
- bunki's guards prove bunki-core writes nothing outside its data directory,
  but they run a fake koto, so they can't prove the real koto's listing
  writes nothing. koto documents the listing as a read, and a run of it added
  nothing to koto's run journal; if a later koto writes on a listing, that's
  reported to koto rather than worked around.
- Run from outside the task's folder under the cloud backend, the listing
  left out a session it could see only remotely (`excluded_remote_only` 1);
  run from the folder it left none out. The read depends on R1's working
  folder for that reason.
