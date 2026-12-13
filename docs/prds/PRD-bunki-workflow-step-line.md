---
schema: prd/v1
status: In Progress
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

In Progress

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

### Terms

- **Kept row**: a row of koto's listing that R2 keeps.
- **Step line**: the part of the page that shows the selected task's kept
  rows, or R7's sentence.
- **koto's time string**: a time exactly as koto's listing writes it (RFC 3339
  in UTC with milliseconds, such as `2026-12-13T14:27:37.960Z`), shown as text
  without conversion, as the conversation already shows its times.
- **Clean absolute path**: starts with `/`, isn't `/` itself, and has no empty,
  `.` or `..` element, no trailing `/` and no control character.
- **niwa's environment**: what bunki-core passes niwa today: `PATH` set to its
  search path, plus `HOME`, `LANG`, `CLAUDE_CONFIG_DIR`, and every `LC_*` and
  `XDG_*` variable.

### Functional

- **R1. Where the step is read.** bunki-core reads a task's workflows by
  running `koto session list --execution-dir <folder>`, where `<folder>` is
  the task's instance folder as niwa's session listing reports it
  (`instance_path`), with that same folder as the working folder of the koto
  run. bunki-core uses no other koto command for this feature; in particular
  it doesn't use `koto session workflows`.
- **R2. Which rows are kept.** From koto's answer bunki keeps each row that is
  running (`status: running`), has no parent workflow (`parent_workflow`
  null), isn't an anchor (`kind` not `anchor`), and isn't a shirabe
  skill-session store (`state` not `open`). Every other row is ignored, apart
  from R7's unreadable rows. A task whose answer keeps no row has no running
  workflow.
- **R3. What a kept row shows.** For each kept row the step line shows the
  row's `id`, its `state` exactly as koto gives it (for example `hop_prd`),
  and the words `last activity` followed by the row's `finished_at` as koto's
  time string. Nothing on the page calls that time the start of the step.
- **R4. Several rows.** Each kept row has its own line, the latest
  `finished_at` first (also when R11 shows `began` instead); rows with equal times are ordered by `id`.
- **R5. Where it's shown.** The step line sits in the middle column, directly
  under the selected task's conversation header (its name and mark) and above
  the conversation's items. The task's mark and the message box keep their
  places, and the task list's rows are unchanged.
- **R6. No workflow, no line.** When a read succeeds and keeps no row, the
  page shows no step line: no element, no placeholder text, nothing taking
  space. The same holds, without running koto, for a task whose instance
  folder niwa doesn't report or that isn't an existing folder when the read is
  due; R7's clean-path test comes first, so a path that isn't clean shows R7's
  sentence whether or not it exists. A kept row that stops being kept (its workflow finished) disappears at
  the next read. Until the first read for a newly selected task answers, the
  page shows no step line.
- **R7. Can't be read.** When bunki can't read the step, the step line is the
  sentence "The workflow step can't be read." and holds no `id`, state or
  time. That happens when:
  - koto isn't found on bunki's search path (R15);
  - koto exits with any status but 0, apart from R12's case;
  - koto doesn't answer within 3 seconds (R17);
  - koto's output is larger than 1 MiB, isn't a JSON object holding a
    `sessions` array, or holds a row R2 would keep that lacks `id`, `state`
    or `finished_at`;
  - the task's instance folder isn't a clean absolute path; or
  - the answer holds a row with `status: unreadable`, no parent workflow and
    a `kind` other than `anchor`, whatever other rows it holds, since such a
    row may be a running workflow.
- **R8. Never stale.** A step is shown only from the latest read for the
  selected task. A failed read replaces whatever the step line showed with
  R7's sentence as soon as that read answers. Selecting another task removes
  the previous task's step line at once, and an answer for a task that is no
  longer selected is dropped. When the page shows that it lost its connection
  to bunki-core, a step line that showed rows or the sentence shows the
  sentence; a task that showed no step line keeps showing none. When a read
  succeeds again, the step line follows that read.
- **R9. No counts.** The step line's text is made only of row `id`s, state
  names, koto's time strings and the fixed words `last activity`, `began`,
  "The workflow step can't be read." and "Earlier steps couldn't be read." No element
  on the page shows a count, fraction, percentage or progress bar of steps.
- **R10. The rest of the page carries on.** A failed or slow koto read never
  delays, fails or empties the task list, the conversation or the marks, and
  never makes the page show that it lost its connection to bunki.

### Later part: passed steps, once koto reports them

These apply once a koto whose `session list --execution-dir <DIR> --steps`
answers is installed. The listing with `--steps` adds a `steps` object to each
non-anchor row: `complete` (false when part of the run's log couldn't be read,
with a short `reason`), and `entries`, every state the run entered, oldest
first, the last being the current state, each with `entered_at`, the time of
the event that moved the run into it. koto 0.48 refuses `--steps` with exit
status 2.

- **R11. Passed steps.** For each kept row whose answer carries `steps`, the
  row's line shows its `state` and the word `began` followed by the last
  entry's `entered_at`, in place of R3's last activity. Under it, each earlier
  entry is a passed step, oldest first, showing its `state` and its
  `entered_at`. A state entered twice appears twice. When `complete` is false
  the row also shows the sentence "Earlier steps couldn't be read." When
  `entries` is empty or its last entry's state isn't the row's `state`, the
  row shows as R3 says, with no passed steps.
- **R12. Falling back.** The design decides whether this release already asks
  with `--steps`. If bunki asks with `--steps` and koto exits with status 2,
  bunki reads again without `--steps` within the same read and shows R3's
  lines; that isn't R7's case unless the second read fails. If bunki doesn't
  send `--steps`, an exit status of 2 is R7's case like any other.

### Non-functional

- **R13. Read-only.** bunki-core still writes files only under its data
  directory. The only program it runs besides niwa is koto, only as `koto
  session list --execution-dir <folder>` (and, if the design adopts R12 now,
  the same with `--steps`), with the working folder equal to `<folder>`, a
  clean absolute instance path from niwa's current listing. Each guard that
  holds niwa's commands today (the lint rules, the dependency-graph check,
  the sentinel, and the end-to-end check under strace) holds koto's the same
  way and has a planted violation that fails it.
- **R14. The person's koto.** The koto read answers as koto does for the
  developer in that folder, whichever session backend their koto uses: koto
  gets niwa's environment plus every variable whose name starts with
  `KOTO_SESSION_`, which configure koto's session backend, and nothing else.
  niwa never gets a `KOTO_SESSION_` variable.
- **R15. Finding koto.** bunki-core finds koto as it finds niwa: the first
  regular executable file named `koto` in the absolute, existing directories
  of its search path, never in the working folder or a relative entry.
- **R16. Freshness.** While a task is selected, a change in koto's listing for
  its folder shows on the page within 10 seconds, the bound the page already
  meets for marks.
- **R17. Cost.** bunki runs the koto read only for the selected task, at most
  once per poll of the page (every 5 seconds) plus once when a task is
  selected, with at most one koto run in flight per instance folder however
  many pages are open. R12's second run belongs to the same read and starts
  only after the first has ended. A run that hasn't finished within 3 seconds, under the
  page's 4-second read limit, is ended with its whole process group.
- **R18. The page's documents.** Whatever document carries the step line is
  generated from Go types by the schema generator, committed under `schema/`
  and checked in CI like the task list and conversation documents, with
  fixture tests that validate answers against it.
- **R19. What this changes in earlier requirements.** The programs bunki-core
  may run, as listed in the start-and-talk PRD's R29, the read-only page PRD's
  R27 and the unsigned desktop package PRD's R18, grow by koto with R13's
  argument shape, and by nothing else. Looking at tasks still changes no file
  outside bunki's data directory. The desktop app's koto minimum, 0.48.0,
  doesn't change.

## Acceptance Criteria

Each criterion runs against bunki-core with the fixture's fake niwa and a fake
koto on its search path, unless it says otherwise.

- [ ] With a fake koto whose listing for a task's instance folder holds one
      running root row, `id` `scope-x`, `state` `hop_prd`, `finished_at`
      `2026-12-13T14:27:37.960Z`, selecting that task shows `scope-x`,
      `hop_prd` and `last activity 2026-12-13T14:27:37.960Z`. (R1, R3)
- [ ] The fake koto's call log shows each call was exactly `session list
      --execution-dir <instance folder>` (or, if the design adopts R12 now,
      that with `--steps`), with the working folder equal to that instance
      folder. (R1, R13)
- [ ] With a listing holding, besides that row, an anchor row, a row with a
      parent workflow, a terminal row, a cancelled row and a running root row
      in state `open`, only `scope-x` is shown. (R2)
- [ ] With two kept rows, both show on their own lines, the later
      `finished_at` first; with equal times, `a-run` shows before `b-run`.
      (R4)
- [ ] The step line's element comes after the conversation header and before
      the first conversation item, the mark and the message box still render,
      and the task list's markup is identical to the markup rendered with the
      step line removed. (R5)
- [ ] A listing that keeps no row shows no step-line element and no text
      about a workflow. For a task niwa lists without an instance path and
      for one whose instance folder was removed, the same holds and the fake
      koto's call log holds no call for it. (R6)
- [ ] A shown row whose next answer lists it as terminal disappears on that
      read, leaving no step line. (R6)
- [ ] With the fake koto's answer delayed 2 seconds, a newly selected task
      shows no step-line element during the delay. (R6)
- [ ] A listing holding `scope-x` beside an `unreadable` row that has a
      parent workflow, and beside an `unreadable` anchor row, shows `scope-x`
      and not the sentence. (R2, R7)
- [ ] Each of these shows exactly "The workflow step can't be read." and no
      `id`, state or time: koto missing from the search path; a fake koto
      exiting 3; one sleeping 10 seconds; one printing 2 MiB; one printing
      `not json`; one printing a kept row without `finished_at`; a task whose
      instance path is `/a/../b`; and a listing holding `scope-x` beside a
      root, non-anchor row with `status: unreadable`. (R7)
- [ ] After a read shows `scope-x`, making the fake koto exit 3 replaces it
      with the sentence on the next read, and restoring the answer brings
      `scope-x` back on the read after. (R7, R8)
- [ ] With the first task's answer delayed 2 seconds, selecting a second task
      during the delay never shows the first task's rows under it. (R8)
- [ ] With the core stopped while `scope-x` shows, the step line shows the
      sentence once the page shows "Lost connection to bunki."; for a
      selected task with no step line, no step line appears. (R8)
- [ ] The step line's text, with the fixed words removed, matches only the
      `id`s, states and time strings of the answer, and the page holds no
      `progress` or `meter` element. (R9)
- [ ] With a fake koto that sleeps 10 seconds, `GET /api/tasks` and the
      conversation answer within 4 seconds on every poll, marks still show,
      and the page never shows "Lost connection to bunki." (R10)
- [ ] (When `--steps` is in use.) Entries `brief_run`, `hop_prd`, `brief_run`,
      `hop_prd` with distinct `entered_at` times show `hop_prd` with `began`
      and the last time, and three passed steps `brief_run`, `hop_prd`,
      `brief_run` in that order with their times. With `complete: false` and
      one entry, the row also shows "Earlier steps couldn't be read." With
      empty `entries`, the row shows `last activity` and no passed steps.
      (R11)
- [ ] (When `--steps` is in use.) A fake koto that exits 2 when given
      `--steps` and answers the listing without it shows `scope-x` with `last
      activity`, and its call log shows the two calls in one read. A fake
      koto that exits 2 on both calls shows the sentence. (R12)
- [ ] (When `--steps` isn't in use.) A fake koto that exits 2 shows the
      sentence. (R12)
- [ ] The dependency-graph check fails on a planted koto run with another
      argument list, with a working folder other than its `--execution-dir`
      value, and with a koto run from niwa's runner, and passes on the real
      code. (R13)
- [ ] The lint fixture reports a planted process start outside the two
      runners. (R13)
- [ ] The sentinel, with a kept row in the fake koto's answer, finds no file
      changed outside the data directory. (R13)
- [ ] The strace allow-list accepts niwa's six shapes and koto's shape (or
      shapes) from R13, and its self-test fails on a planted `koto next` and
      on a koto shape run under niwa's name. (R13, R19)
- [ ] With `KOTO_SESSION_E2E_CANARY` and `BUNKI_E2E_CANARY` in bunki-core's
      environment, the fake koto's call log shows the first and not the
      second, and the fake niwa's call log shows neither. (R14)
- [ ] With koto in the search-path directory that holds niwa, and in a
      different search-path directory, the read finds it. With a `koto` only
      in the task's instance folder, it never runs and the sentence shows.
      (R15)
- [ ] A state change in the fake koto's answer shows on the page within 10
      seconds while the task is selected. (R16)
- [ ] Over one minute with 20 listed tasks, one selected, and two pages open,
      the fake koto's call log holds calls only for the selected task's
      folder, never two overlapping, and at most one per 5-second poll per
      page plus one per selection. (R17)
- [ ] A fake koto that ignores SIGTERM and sleeps leaves no process behind 4
      seconds after the read started. (R17)
- [ ] The schema check fails when the step document's Go type changes without
      regenerating its schema, and the fixture test refuses an answer missing
      a required field. (R18)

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
rows stay as they are. Under the conversation header it sits next to the
task's name and mark, which is where the start-and-talk work already put the
things a person reads about the selected task; the empty right-hand column
was the other candidate, and the design records why it wasn't chosen.

### Decision: An unreadable root row makes the whole line unreadable

A root row whose log koto can't read has no trustworthy status: it may be a
running workflow. Showing the other rows beside it would present a list that
may be missing the step that matters, so any such row turns the step line
into R7's sentence. The cost is that an old, finished workflow with a broken
log in the same folder keeps the line unreadable until koto can read it or
the session is removed.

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
- The read is per instance folder, not per agent session. niwa gives each
  dispatched task its own instance, so this matches today; two tasks that
  shared one folder would show the same workflows.
- An unreadable root row in the folder hides every step (see the decision
  above).
