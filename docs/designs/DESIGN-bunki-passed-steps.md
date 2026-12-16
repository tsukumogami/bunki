---
schema: design/v1
status: Draft
problem: |
  The step line shows each running koto workflow's current state with its
  last-activity time, but not the steps the workflow already passed or when
  it entered each one, so a person who wants a task's history still opens a
  terminal and asks koto. koto 0.53.0 now prints that history with `koto
  session list --execution-dir <dir> --steps`; bunki-core admits only the
  listing without `--steps`, its steps document has nowhere to carry the
  history, and the page has nowhere to show it.
---

# DESIGN: bunki passed steps

## Status

Draft

## Context and Problem Statement

The step line (`docs/designs/current/DESIGN-bunki-workflow-step-line.md`)
answers one question about a selected task: which step each of its running
koto workflows is on. bunki-core runs `koto session list --execution-dir
<folder>` from the task's instance folder through `core/internal/kotorun`,
keeps the running root workflows (`core/internal/steps`), and serves them as
`bunki.steps/v1` on `GET /api/tasks/{id}/steps`. The page draws one line per
run under the conversation header (`ui/src/StepLine.tsx`): the run's id, its
state and `last activity` with the time of its last event of any kind. A read
that fails in any way shows "The workflow step can't be read."

That design left the steps a run has passed for later, because koto had no
released read for them. koto 0.53.0 ships one (tsukumogami/koto#943, built in
tsukumogami/koto#969). `--steps` adds a `steps` object to every non-anchor row
of the same listing:

```json
"steps": {
  "complete": true,
  "reason": null,
  "entries": [
    {"state": "entry",             "entered_at": "2026-12-16T22:46:48.956Z"},
    {"state": "context_injection", "entered_at": "2026-12-16T22:46:58.968Z"},
    {"state": "analysis",          "entered_at": "2026-12-16T22:51:18.253Z"}
  ]
}
```

Measured on koto 0.53.0 (2026-12-16), from a niwa instance folder holding one
running work-on session, with `KOTO_SESSION_BACKEND=local`:

- The listing with `--steps` answered in 33 ms, exit 0, and carried seven
  entries for that session, oldest first, the last one equal to the row's
  `state`. `reason` is present as `null` when `complete` is true.
- `--steps` without `--execution-dir` exits 2 and prints
  `{"command":"session list","error":"--steps is valid only with
  --execution-dir"}` on stderr.
- A folder with no sessions answers `{"excluded_remote_only": 0, "sessions":
  []}`, exit 0, as the plain listing does.

koto's own contract for the field, from tsukumogami/koto#969: `entries` holds
one `{state, entered_at}` per `transitioned`, `directed_transition` or
`rewound` event, oldest first, the initial state included and every loop or
rewind repeated. `entered_at` is the event's timestamp as the log records it,
the same form `finished_at` uses. A log cut short at its last line gives
`complete: false` with reason `truncated_tail`, and the row is still read. A
malformed line or a sequence gap gives the entries before it, `complete:
false` with `malformed_event` or `sequence_gap`, and the row reads
`unreadable`. A session whose log has no readable header gives `unreadable`
and no entries. Anchor rows carry no `steps`. A koto older than 0.53.0 refuses
`--steps` with exit 2 and a usage message.

Three parts of bunki stand in the way. `kotorun` builds one argument list,
and every guard that holds the core read-only (`core/tools/readonlycheck`, the
lint rules in `.golangci.yml`, the strace allow-list test, the sentinel)
admits that one shape exactly. `bunki.steps/v1` carries `{id, state,
last_activity}` per run, with `additionalProperties: false`. The page has one
line per run and nothing to put a history in.

The cloud backend matters because koto can keep its sessions in a bucket. The
step line already runs koto with `KOTO_SESSION_BACKEND=local`: under
`--execution-dir` koto leaves out every row only the bucket holds, so a
folder's rows come from this host's store whichever backend the person uses,
and the cloud listing of the whole bucket takes far longer than the 3-second
limit. The steps read has to say what it shows for a session whose state is
in the bucket.

## Decision Drivers

- **koto's record, unchanged.** Each step shown is a state koto recorded
  entering, with the `entered_at` koto printed for it, so the page agrees with
  `koto session list --steps` run from the same folder. bunki doesn't
  reformat, merge or drop entries.
- **Never stale.** The step line's rule carries over: a passed step is shown
  only from the latest read for the selected task, and a read that fails shows
  a sentence, never an earlier list.
- **The current-step line keeps working.** The line for each run stays as it
  is on main, including with a koto older than 0.53.0, which many people will
  still run when this ships.
- **The guards widen by one named shape.** bunki-core still starts koto only
  through `kotorun`, and the read-only guards admit exactly the shapes this
  design names, each with planted violations.
- **Same cost bound.** The read still runs only for the selected task, at
  most once per poll, inside the 3-second limit and the two read slots.
- **No counts.** The step line's no-count rule holds: no number of steps,
  fraction, percentage, `progress` or `meter`.
- **The word rules.** Core strings never say "task"; page text says
  "session" (`core/tools/wordcheck`, `ui/test/words.test.tsx`).

## Considered Options

Not written yet: a later /design phase replaces this line.

## Decision Outcome

Not written yet: a later /design phase replaces this line.

## Solution Architecture

Not written yet: a later /design phase replaces this line.

## Implementation Approach

Not written yet: a later /design phase replaces this line.

## Security Considerations

Not written yet: a later /design phase replaces this line.

## Consequences

Not written yet: a later /design phase replaces this line.
