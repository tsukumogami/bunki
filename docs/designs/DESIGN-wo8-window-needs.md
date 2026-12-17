---
schema: design/v1
status: Draft
problem: |
  The band and its count are worked out on the page from session marks alone.
  To list the needs open in each session tree, bunki-core has to run a third
  koto command per top session, map koto's answer to the page, tell a store it
  can't read from a session with no records, cover a top session's later koto
  records, merge a question dialog with the need it asks, and keep 20 trees
  inside the 5-second cycle without crowding the reads the page already makes.
upstream: docs/prds/PRD-wo8-window-needs.md
---

# DESIGN: the window shows every open need per session tree

## Status

Draft

## Context and Problem Statement

The rail's band and the home view are built in the page by `arrange` in
`ui/src/lineage.ts`. `waitsOnPerson` picks sessions from the task list: every
Waiting on you session, and a session at its turn with no listed session above
it. The band is flat and newest first, its count is the number of entries
(`Band.tsx`), and the home view's line "N working · M waiting on you" counts
the same list. Nothing in bunki-core reads what a session asked of the person;
the only koto command it runs is `koto session list [--steps] --execution-dir
<folder>` for the step line, through `core/internal/kotorun`.

The requirements change the band's unit from a session to an item. An item is
either a need, which is an entry of koto's scoped read whose `waiting_on` is
`person:owner` and whose `kind` is `open` or `carried`, of any `need_kind`, or
a harness wait, which is a session showing the Waiting on you mark. Items
group under the tree they belong to. A tree is a listed session with no listed
session above it in the rail, plus everything below it (gone sessions are
never trees). The band's one count is the number of items, and the home view
mirrors the band. A session at its turn adds no item. A top session at its
turn with no item shows, uncounted, in a "Turn ended" part below the trees.

Six technical problems follow.

**A new koto read.** For each tree, bunki-core runs `koto decisions open
--person owner --at <top session's anchor> --format v1` and only that, never
a listing across the workspace or the machine. A harness session id `ID` is
the anchor `anchor-<ID>` in koto. The page doesn't know a session's harness
id (a task's `id` is niwa's dispatch id), so bunki-core builds the anchor.
That read has to pass the read-only check, the strace sentinel and the fake
koto, like the two shapes kotorun runs now. It runs on the local backend
only, so a need from another machine is never shown, as the requirements ask.

**Telling failure from nothing.** On koto 0.54.2 an unreadable store and a
session koto has never heard of give the same exit-2 refusal, `invalid_decision`
on field `at`. The requirements say a top session that never wrote to koto
shows no needs and no error, a store that can't be read shows "This session's
needs can't be read.", and a koto that can't tell the two apart shows the
same line plus "Update koto to read them." koto's read has to give a distinct
answer for each, from koto's answer alone; bunki-core mustn't look at koto's
files.

**A top session's later records.** When koto closes or moves an anchor it
continues the family as `anchor-<ID>-s2`, `-s3` and so on. The scoped read at
`anchor-<ID>` doesn't reach those, and no read-only command names the live
member. The requirements ask that needs raised there show under the tree,
each once.

**A question dialog that asks a need.** A koto change being built alongside
this one gives every open need a tag, `[need <identity>]`, which a session
puts into the text of a question dialog that asks that need. The requirements
ask that such a dialog show once, as the need, and count once. bunki knows a
session is held on a question dialog from the harness's status record, which
carries no text; the dialog's text is in the session's own record, as the
input of its last `AskUserQuestion` tool call.

**Cost.** Each scoped read scans koto's whole local store: about 40 ms at 100
sessions, under 5 seconds at 1,000 in koto's own tests. The window reads
every tree each 5-second cycle. With 20 trees, the requirements ask that a
change still shows within 10 seconds, at most 2 koto needs reads run at once,
each cut at 3 seconds, and the task list and conversation reads keep
answering within the page's 4-second timeout. The step line already holds 2
koto slots of its own.

**Holding and failing per tree.** Until every tree has answered or failed
once, the band shows "Reading needs..." and no count. A tree whose read fails
keeps its heading and harness waits, shows the can't-be-read line, stays in
the band even with nothing else, and makes the count end "· some can't be
read". A read from an earlier cycle never stands in for a failed one.

The page's text rules stay: koto's text and choice labels are plain text,
with control, bidirectional and invisible format characters escaped and a cut
at 2,000 characters, as the permission card does. Choices are list text, not
controls; nothing settles a need. Every word says "session", and nothing
notifies outside the window.

## Decision Drivers

- **Records only.** No item comes from conversation prose, a closing line, a
  name or a mark other than Waiting on you. The dialog's text is read only for
  koto's tag, never as a question.
- **koto stays apart.** Any koto change is a general read any program can
  use, and nothing in koto names bunki.
- **One error shape for koto reads.** The koto change under way for declared
  waits refuses with `{"v":1,"error":{"code":...}}`, exit 1 for
  `unknown_session` or `no_anchor` and exit 3 for `store_unreadable`. The
  needs read should refuse the same way, so a reader handles both reads one
  way.
- **The read-only guard holds.** bunki-core runs no program but niwa and
  koto, each in exact shapes the read-only check, the strace sentinel and
  their self-tests pin. A new shape has one validated variable value.
- **No crowding.** Needs reads mustn't take the step line's slots or push the
  task list and conversation reads past the page's 4-second timeout.
- **A failure is never empty.** A failed, timed-out, refused or
  out-of-shape read is reported as such for its tree; nothing cached stands
  in for it.
- **Fit the page's existing pieces.** The band, the home view, the
  permission card, the hand-off notice, the mark table and the text escaping
  exist; reuse them, and keep the rail's tree and role grouping as they are.
- **Room for later work.** Settling a need in the window and showing what a
  session waits for come next. Items keyed by koto's identity and choices
  drawn where controls would go keep that room without building it.

## Considered Options

### Decision 1: what koto's scoped read changes

The read has to tell a store it can't read from a session with no records,
reach a top session's later anchors, and let a reader know it's talking to a
koto that does both. This choice was made inline from the evidence.

**Chosen: change `koto decisions open` under `--format v1`.** With `--at
anchor-<ID>`, the read covers the whole anchor family: `anchor-<ID>` and every
`anchor-<ID>-sN` koto continued it as, and everything below each. Its
refusals take the shape koto's declared-waits read uses, `{"v":1,"error":
{"code":...}}`. Exit 1 means `unknown_session` or `no_anchor`, and exit 3
means `store_unreadable`. The check that today reads an I/O error as "no such
session" (`chain::session_present`, a bare `is_file()`) keeps the two apart.
The answer gains `covered`, the list of anchors the read covered, so a reader
can tell from the answer that it's talking to a koto with both changes.
Nothing in the change names bunki. Readers of both koto reads handle one
error shape, and anchor layout stays koto's business.

*Alternative: a new command, `koto needs tree`.* It would answer the same
question as `decisions open` with a second set of words and tests to keep in
step. Rejected.

*Alternative: bunki works out the family from koto's files.* It would tie bunki
to koto's store layout, and opening koto's files breaks the rule that
bunki-core reads only through `fsread` and the files it owns. Rejected.

*Alternative: bunki reads `anchor-<ID>-s2` through `-s9` blind.* That costs
ten runs per tree, most of them refusals, and it misses the family past nine.
Rejected.

### Decision 2: the route and how koto's answer maps

This choice was made inline.

**Chosen: `GET /api/tasks/{id}/needs`, one listed task at a time, answering
`bunki.needs/v1`.** The route mirrors the steps route. The id has to name a
listed task, and bunki-core builds the anchor `anchor-<SessionID>` from that
task's validated harness session id, never from the request. It runs `koto
decisions open --person owner --at <anchor> --format v1` from `/` through
`kotorun`, with `KOTO_SESSION_BACKEND=local` and no other `KOTO_SESSION_`
variable. The answer's `status` is `ok`, `unreadable` or `update_koto`:

| koto's answer | `status` | needs |
|---|---|---|
| exit 0, JSON in shape, with `covered` | `ok` | the entries waiting on `person:owner` with kind `open` or `carried` |
| exit 0 without `covered`, or exit 2 | `update_koto` | none |
| exit 1 with code `unknown_session` or `no_anchor` | `ok` | none |
| exit 3, any other exit or code, the 3-second cut, past the answer cap, out of shape | `unreadable` | none |
| a task with no harness session id | `ok` | none |

`unread` is true when koto's `unread` list isn't empty. Each need carries
koto's `identity`, `need_kind` (`ask` when koto leaves it out), the question
text and each choice's label and meaning, escaped and cut as the permission
card's text is (the escaper moves out of `permreq` into a package both use),
`raised_by` (koto's name and, when it maps to a listed task, that task's id),
and `age_seconds`. The answer cap is 4 MiB, since koto bounds a question at
16 KiB.

*Alternative: one request per workspace root, with bunki-core working out the
trees.* The tree rule would then live in Go and TypeScript both, and the two
could disagree about which session tops a tree. Rejected.

*Alternative: the page passes the anchor.* A value from the page would reach
koto's arguments, which the read-only check forbids. Rejected.

### Decision 3: where the need tags come from and where they merge

This choice was made inline.

**Chosen: bunki-core collects tags in the record read the mark already makes,
and the page merges.** To mark a task, `transcript.LastTurnLine` already reads
each listed session's record back to its last turn-bearing line. When that
line is an assistant line holding an `AskUserQuestion` tool call, the same
pass collects every `[need <identity>]` in its questions' text, keeping at
most 16 that pass koto's identity grammar. The task entry carries them as
`dialog_needs` only while its mark is Waiting on you with kind `question`. On
the page, a question wait whose `dialog_needs` names an open need of the same
tree is drawn as that need, carrying the wait's hand-off notice, and counts
once. A tag naming no open need of that tree leaves the dialog its own item.
The dialog's words are never read as a question, only searched for koto's
tag.

*Alternative: a second read of the record for each needs request.* That's a
second read of a file already read each cycle, and it could see a different
line than the mark did. Rejected.

*Alternative: match the dialog's text against the need's text.* That's
fuzzy, and it is the prose inference the requirements forbid. Rejected.

### Decision 4: scheduling the reads

This choice was made inline.

**Chosen: the page paces and bunki-core bounds.** The page asks for each
tree's needs on its 5-second timer, with at most 2 requests in flight per
window. bunki-core keeps its own `NeedsSlots` (2), apart from `StepSlots`. A
request waits up to 1 second for a slot and then answers 503. Requests for
one anchor share a single koto run and its answer, and nothing is kept once
it's answered. At about 0.2 to 0.5 seconds per whole-store scan at 1,000
sessions, 20 trees take 2 to 5 seconds over two slots, inside one cycle, so a
change shows within the next cycle. The page keeps a tree's last answer until
the next one arrives. A 503, a failed request or `unreadable` makes the tree
read as can't-be-read at once. A failed read never shows the tree's earlier
needs as current.

*Alternative: a koto change that reads several anchors in one run.* It's a
second koto change, and one failure would fail every tree at once. Rejected.

*Alternative: bunki-core caches answers across cycles.* A cached answer would
stand in for a failed read, which the requirements forbid. Rejected.

### Decision 5: working out trees and items on the page

This choice was made inline.

**Chosen: a pure `needsBand` beside `arrange` in `ui/src/lineage.ts`.** It
takes the arranged rail (trees as the rail draws them), each task's mark and
`dialog_needs`, and each top session's needs answer. It returns the trees
with items, the "Turn ended" list, the count and the read state (reading,
some can't be read, all read). `waitsOnPerson` is removed. `Band.tsx` draws
the trees, the items and "Turn ended". `Home.tsx` draws the same object, so
the two can't disagree.

*Alternative: bunki-core works out the items.* It would need lineage, marks
and needs joined in Go, a second copy of the rail's tree rule. Rejected.

## Decision Outcome

bunki-core gains one koto read and one route. koto gains a read that covers
a top session's whole anchor family and refuses in the shared shape. The page
works out trees, items and the count in one pure function the band and the
home view both draw.

When the page has arranged the rail, `needsBand` names the top sessions. For
each one the page asks `GET /api/tasks/{id}/needs` each 5-second cycle, two
at a time. bunki-core resolves the task from its list, builds
`anchor-<SessionID>`, and runs koto's scoped read once for that anchor,
sharing the run among concurrent askers within two slots. koto reads every
anchor of the family and what sits below each, then answers with the needs,
`unread` and `covered`. bunki-core keeps only the needs waiting on the
person that are open or carried, escapes their text and choices as the
permission card does, and answers `ok`. An `unknown_session` or `no_anchor`
refusal is `ok` with no needs, `store_unreadable` and every other failure
are `unreadable`, and an answer without `covered` or an exit 2 is
`update_koto`.

The task list's entries gain `dialog_needs`, the koto identities tagged in a
question dialog's text, found in the read that already works out each mark.
`needsBand` puts harness waits and needs under their tree, merging a tagged
question dialog into its need. It counts each koto identity once across
trees, under the first tree that holds it, orders harness waits first and
then needs oldest first, and lists top sessions at their turn with no item
under "Turn ended". The band shows "Reading needs..." until every tree has
answered or failed once. A failed tree keeps its heading and waits with
"This session's needs can't be read.", or with "Update koto to read them."
after it when the status is `update_koto`. The count and the home view's
line end with "· some can't be read" while any tree has failed or reports
`unread`.

The requirements are met as follows. Reads are scoped per tree and never
workspace-wide. Needs from working sessions show beside needs from stopped
ones. The window's one count is the sum over the trees it shows, and
permission requests sit under the same tree in that count, with the
permission card unchanged. Nothing comes from prose, a tree the window
doesn't show changes nothing, and an unreadable store is said, never shown
empty.

## Solution Architecture

### koto (public repository, its own pull request)

- `src/decisions/chain.rs`: `session_present` returns
  `Present | Absent | Unreadable(io::Error)` instead of a bool. Every caller
  that took `false` as absent keeps doing so for `Absent` and refuses for
  `Unreadable`.
- `src/session/origin.rs`: under `--at anchor-<ID>`, the scope set is the
  family, meaning the base anchor plus each `anchor-<ID>-sN` the family
  record lists, and the walk below runs from each. Identities are
  deduplicated.
- `src/cli/decisions.rs` (`decisions open`): under `--format v1` the answer
  adds `covered: [<anchor>...]`, and refusals go through the shared read
  error, `{"v":1,"error":{"code":"unknown_session"|"no_anchor"|"store_unreadable",
  "message":...}}`, with exits 1, 1 and 3. Without `--format v1` the output
  stays as it is today.
- Tests: family coverage through a close and a migrate, an unreadable store
  (directory mode 000) giving exit 3, an unknown session giving exit 1, and
  `covered` listing each anchor read.

The error type is shared with the declared-waits read: whichever change lands
first adds it, and the other adopts it.

### bunki-core

- `core/internal/kotorun`: a third shape, `Needs(ctx, anchor Anchor)
  (Result, error)`, runs `koto decisions open --person owner --at <anchor>
  --format v1` from `/`, with the same environment rule, the same 3-second
  `Timeout`, process-group kill and a 4 MiB cap (`NeedsMaxAnswer`). `Anchor`
  is a validated value type: `anchor-` followed by a harness session id that
  passes `niwarun.SessionID`'s check, built only by `kotorun.AnchorFor(id
  niwarun.SessionID)`.
- `core/internal/needs` (new): `Read(ctx, task) Answer` maps koto's exit,
  code and JSON to `bunki.needs/v1` as the table in Decision 2 says. It filters
  entries to `waiting_on == "person:owner"` and kind `open|carried`, maps
  `raised_by` to a listed task id when one matches, and escapes text through
  `core/internal/shown`.
- `core/internal/shown` (new, moved from `permreq/text.go`): escaping and
  the 2,000-character cut, used by `permreq` and `needs`.
- `core/internal/api/needs.go`: the route, `NeedsSlots = 2`, a 1-second wait
  for a slot then 503, single-flight per anchor, and cancellation in the
  shutdown like the steps reads.
- `core/internal/transcript/lastline.go`: `LastTurnLine` also returns the
  tags of an `AskUserQuestion` call on the last assistant line (at most 16,
  each checked against koto's identity grammar).
  `core/internal/marks` puts them on the entry as `dialog_needs` only for a
  Waiting on you mark of kind `question`.
- `schema/bunki.needs.v1.json` (new) and `schema/bunki.task-list.v1.json`
  (adds `dialog_needs`), generated by `schemagen`.
- Guards: `readonlycheck` adds `koto decisions open --person owner --at
  <Anchor.Arg()> --format v1` as an exact shape, with self-test plants for
  an added flag, a changed word, an unvalidated value and an added
  `KOTO_SESSION_` variable. The strace allow-list adds the shape, and the run
  must use it. The fake koto answers `decisions open` from `needs.`-prefixed
  files (stdout, exit, sleep), logged to `koto-calls.log`. `wordcheck` gets
  the new wire names.

### Page

- `ui/src/api.ts`: `readNeeds(taskId)`, with the needs document's types.
- `ui/src/needsPoll.ts` (new): on the 5-second timer, asks each top
  session's needs, at most 2 in flight, and keeps the latest answer per top
  session along with whether it's the first.
- `ui/src/lineage.ts`: `needsBand(arranged, tasks, answers)` returns
  `{trees: [{top, items, failed, unread, updateKoto}], turnEnded, count,
  state}`. Items are `{kind: 'wait', task}` or `{kind: 'need', need,
  wait?}`. It merges tagged dialogs, deduplicates identities across trees,
  and orders as the requirements say. `waitsOnPerson` and the band's old
  `settled` hold go, because `state: 'reading'` replaces them.
- `ui/src/Band.tsx`: tree headings (mark, name, figure), items
  (`PermissionCard` where bunki holds the request; `NeedItem`; a wait line
  with the hand-off notice), the per-tree lines, "Turn ended", "Reading
  needs...", "Nothing is waiting on you." and the count with its ending.
- `ui/src/NeedItem.tsx` (new): kind word, text with "(shortened)" and "Show
  all", choices as a `ul` of `li` with label and meaning word, and the
  raiser line with mark word and age. No button or link inside the choices.
- `ui/src/Home.tsx`: draws `needsBand`'s trees and "Turn ended", with the
  line "N working · M waiting on you" taking M from `count`.
- Styles: gold only on the band while it has an item and on items, both
  through `GOLD_CLASSES`; tokens only.

### Data flow

```
page timer (5 s) -> arrange -> top sessions
  -> GET /api/tasks/{id}/needs (2 in flight)
     -> core: listed task -> AnchorFor(SessionID) -> NeedsSlots, single-flight
        -> koto decisions open --person owner --at anchor-<ID> --format v1
     <- bunki.needs/v1 {status, needs[], unread}
  + GET /api/tasks (marks, wait kind, dialog_needs, card)
  -> needsBand -> Band.tsx, Home.tsx
```

## Implementation Approach

1. **koto: the read change.** Covers the anchor family, adds the shared
   refusal shape and codes, separates "unreadable" from "absent", and adds
   `covered`, with tests. It's its own pull request in koto. The measurement
   read runs before its first commit. It needs a koto release before the
   window's demo can show needs on a real store; until then bunki shows the
   update line.
2. **bunki-core: the shared escaper.** Move `permreq/text.go` to
   `core/internal/shown`. Behaviour is unchanged and the tests move with it.
3. **bunki-core: the needs read.** Adds `kotorun.Needs` and `Anchor`,
   `core/internal/needs`, the route, slots, single-flight and shutdown, the
   schema, the guards (readonlycheck shape and plants, strace allow-list,
   fake koto `needs.` files) and the fixture tests for each row of the
   mapping table.
4. **bunki-core: dialog tags.** `LastTurnLine` collects tags, `marks` sets
   `dialog_needs`, the task-list schema changes, and tests cover tagged,
   untagged, malformed and over-16 tags.
5. **Page: the model.** `needsPoll.ts` and `needsBand`, with unit tests for
   every ordering, merging, deduplication, turn-ended and read-state rule.
6. **Page: the views.** `NeedItem`, the band, the home view, styles, words,
   accessibility and the scroll-end test, with rendered tests for each
   acceptance criterion the page owns.
7. **End to end.** The scripted session raises needs through the fake koto,
   settles one, makes the store read fail and comes back. `TestPromptness`
   adds a need's appearance and departure within 10 seconds. The demo against
   a released koto records the real read's time at 1,000 sessions.

Steps 2 to 6 need only the koto change's answer shape, which the fake koto
stands in for. Step 1 can land in parallel.

## Security Considerations

**What it reads.** koto's answer is text other sessions wrote, so it's
untrusted. bunki-core never interprets it. It escapes control,
bidirectional and invisible format characters, cuts the text at 2,000
characters, and the page renders it as text with no Markdown or HTML. The
need's identity and `raised_by` are compared as strings, never used as paths
or arguments. Dialog tags are taken from a session's record only when they
pass koto's identity grammar, at most 16 of them, and they only select a
need that koto already returned for the same tree. A forged tag can't add a
need or move one between trees.

**What it runs.** The one new process shape is pinned by the read-only check
and the strace sentinel. Its single variable value is an anchor built from a
harness session id that bunki-core already validates for niwa, and it runs
under the existing environment rule (local backend only). No page value
reaches koto's arguments. Answers past 4 MiB, slow runs and malformed JSON
end as `unreadable`.

**What it writes and sends.** Nothing new is written, and nothing new leaves
the machine. Choices aren't controls, so the window settles nothing. The
route needs the per-start credential like every `/api/` read.

**Denial of service.** Two slots, single-flight per anchor, a 1-second wait
then 503, and the 3-second cut bound what a busy page or several windows can
make koto do. A huge store slows only the needs reads, which then read as
can't-be-read, never as empty.

## Consequences

**Positive.** The count means what is asked of the person. Needs from
sessions that kept working show while they still matter. A failure is said,
per tree. The koto read becomes reliable for any reader, and shares one
error shape with the declared-waits read.

**Negative.** It costs one more koto process per tree per cycle, and each
read scans the whole store. Until the koto change is released, every tree
shows the update line, so the feature does nothing visible on a released
koto. Top sessions at their turn move into an uncounted part, which some
people may miss at first.

**Mitigations.** Separate slots and the 3-second cut keep the cost off other
reads, and the demo records the real read time. The koto change lands first
and is released before the window's change is marked ready. "Turn ended"
stays in view until declared waits replace it.
