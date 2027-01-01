---
schema: design/v1
status: Planned
problem: |
  The band and its count are worked out on the page from session marks alone.
  To list the needs open in each session tree, bunki-core has to run a third
  koto command per top session, map koto's answer to the page, tell a store it
  can't read from a session with no records, cover a top session's later koto
  records, merge a question dialog with the need it asks, and keep 20 trees
  inside the page's read cycle without crowding the reads the page already makes.
decision: |
  koto's `decisions open --format v1` read gains three changes. It covers a
  top session's whole anchor family. It refuses in the shared read-error
  shape: exit 1 for unknown_session or no_anchor, exit 3 for
  store_unreadable. It lists the anchors it covered. bunki-core runs that
  read once per tree through a new pinned kotorun shape, behind `GET
  /api/tasks/{id}/needs`, with two shared slots and single-flight per anchor.
  It maps koto's answer to ok, unreadable or update_koto and escapes the text
  as the permission card does. A bounded read of a question wait's last tool
  call finds koto's need tags. A pure `needsBand` on the page works out
  trees, items, the merge of tagged dialogs, "Turn ended", the count and the
  read state, which the band and the home view both draw.
rationale: |
  Fixing the read in koto keeps anchor layout and store access out of bunki.
  It also gives every reader one error shape, which bunki needs to tell a
  store it can't read from a session with no records. A route per top
  session mirrors the steps read, whose guard work is known, and keeps every
  koto argument a validated value. Working out items in one pure function on
  the page keeps the tree rule in one place. Batched koto reads, caching every
  answer, a server-side tree rule and matching dialog text against need
  text were rejected: each either adds a second source of truth, lets a
  stale read stand in for a failed one, or infers needs from prose.
upstream: docs/prds/PRD-window-needs.md
decision_provenance: inline-resolved
---

# DESIGN: the window shows every open need per session tree

## Status

Planned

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
every tree each cycle of 5 to 7 seconds. With 20 trees, the requirements ask that a
change still shows within 10 seconds while koto answers within 3, at most 2
koto needs reads run at once, each cut at 30 seconds (bunki#358), and the task
list and conversation reads keep answering within the page's 4-second timeout.
The step line already holds 2 koto slots of its own.

**Holding and failing per tree.** Until every tree has answered, failed or
turned out slow once, the band shows "Reading needs..." and no count. A tree
whose read fails keeps its harness waits and the needs of its last good read,
with the can't-be-read line under its heading; one with nothing to show isn't
drawn. Any failed read makes the heading end "· incomplete".

The page's text rules stay: koto's text and choice labels are plain text,
with control, bidirectional and invisible format characters escaped and a cut
at 2,000 characters, as the permission card does. Choices are list text, not
controls; nothing settles a need. Every word says "session", and the page
itself notifies nothing outside the window: the one notification, raised by
the desktop app's main process when a need becomes stopped-on, came later
with DESIGN-window-waits.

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
  out-of-shape read is reported as such; the last good needs that stay on the
  page are marked as not up to date.
- **Fit the page's existing pieces.** The band, the home view, the
  permission card, the hand-off notice, the mark table and the text escaping
  exist; reuse them, and keep the rail's tree and role grouping as they are.
- **Room for later work.** Settling a need in the window and showing what a
  session waits for come next. Items keyed by koto's identity and choices
  drawn where controls would go keep that room without building it.

## Considered Options

### Decision 1: what koto's scoped read changes

Resolved inline. The read has to tell a store it can't read from a session
with no records, reach a top session's later anchors, and let a reader know
it's talking to a koto that does both.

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

Resolved inline.

**Chosen: `GET /api/tasks/{id}/needs`, one listed task at a time, answering
`bunki.needs/v1`.** The route mirrors the steps route. The id has to name a
listed task, and bunki-core builds the anchor `anchor-<SessionID>` from that
task's validated harness session id, never from the request. It runs `koto
decisions open --person owner --at <anchor> --format v1` from the root folder through
`kotorun`, with `KOTO_SESSION_BACKEND=local` and no other `KOTO_SESSION_`
variable. The answer's `status` is `ok`, `unreadable` or `update_koto`:

| koto's answer | `status` | needs |
|---|---|---|
| exit 0, JSON in shape, with `covered` | `ok` | the entries waiting on `person:owner` with kind `open` or `carried` |
| exit 0 without `covered`, or exit 2 | `update_koto` | none |
| exit 1 with code `unknown_session` or `no_anchor` | `ok` | none |
| exit 3, any other exit or code, the 30-second cut, past the answer cap, out of shape | `unreadable` | none |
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

Resolved inline.

**Chosen: a bounded tag read for question waits in bunki-core, merged on the
page.** The mark reader stops at the harness's status record for a waiting
session and never reads its conversation, so the tags need a read of their
own. When `marks` marks a session Waiting on you with kind `question`, it
calls `transcript.DialogTags`. That call reads the record backward from its
end with `fsread.LinesBack` to the last assistant line that isn't a
sidechain's, and it decodes the line only when it holds an `AskUserQuestion`
tool call whose input is at most 64 KiB. From the questions' text it collects
every `[need <identity>]` and keeps at most 16 that pass koto's identity
grammar. The task entry carries them as `dialog_needs`. No other mark reads
the record for this.

On the page, a question wait is merged into a need only when its
`dialog_needs` names an open need of the same tree whose raiser is that same
session. The need is then drawn with the wait's hand-off notice and counts
once. Any other tag leaves the dialog its own item, so a session can't make
its dialog read as another session's need. The dialog's words are never read
as a question, only searched for koto's tag.

*Alternative: read the tags in the needs route.* The route serves a top
session, while the dialog belongs to whichever session in the tree is
waiting. It would need every member's record for each tree on each cycle.
Rejected.

*Alternative: match the dialog's text against the need's text.* That's fuzzy,
and it's the prose inference the requirements forbid. Rejected.

### Decision 4: scheduling the reads

Resolved inline.

**Chosen: the page paces, and bunki-core bounds the way it does for steps.**
The page asks for each tree's needs once a cycle, 5 seconds long or up to 7
when its reads take long (bunki#215), at most 2 requests in flight per window. bunki-core keeps its own `NeedsSlots` (2),
apart from `StepSlots`, shared by every window. A request that finds both
slots taken answers 503 at once, as the steps route does. Requests for one
anchor share a single koto run and its answer, so windows on one workspace
cost no more than one. The answer of a read that took under 3 seconds isn't
kept once it's answered, unless the read waited in line (below).

koto's read slows down as its store grows, so a read may take up to 30 seconds
(bunki#358). After 3 its requests get 202, still reading, and the read goes on.
Its answer is kept for the next request: every one gets it for 8 seconds after
the read ended, in which koto isn't run for that tree, and the first one gets
it up to 2 minutes later. A tree that found both slots taken also waits in line,
and bunki-core starts its read itself when a slot frees and keeps its answer the
same way, so slow or failing reads don't keep another tree from being read.

The PRD's target for one read is 0.5 seconds at 1,000 sessions, which the
demo measures. At that rate 20 trees fit one cycle over two slots. On a 503
the page tries that tree again after 1 second, within the same cycle. A tree
keeps its last answer while its next read is in flight, slow or waiting for a
slot, and once that answer came over 20 seconds ago the heading says it may be
old. A tree whose read failed or came back `unreadable` keeps its last good
needs with the can't-be-read line. Two windows on different workspaces with 20
trees each can overrun the slots; their trees are then read less often, which
Consequences records.

*Alternative: a koto change that reads several anchors in one run.* It's a
second koto change, and one failure would fail every tree at once. Rejected.

*Alternative: bunki-core caches every answer across cycles.* A cached answer
would stand in for a failed read. Rejected. The kept answer of a slow read is
that read's own, a failure included, and isn't given again once its rest is
over.

**Amended 2026-12-24 by DESIGN-bunki-window-store.** Until that design's steps
land, the page works as described here. Once they land, the cycle, its length and
the two slots belong to bunki-core, which reads the trees of the workspaces
windows say they show, once for all windows, and first the tree a session just
stopped in. It keeps the last answer. The rule behind the second alternative
stands: a failed read marks the answer it leaves standing as not read, so an
earlier answer never passes for a new one. The sentence above that a failed read
never shows earlier needs no longer holds: they stay, marked. Decision 5
stands too. bunki-core works out which sessions are at the top of a tree, to know what to ask, and the
page still works out the items.

### Decision 5: working out trees and items on the page

Resolved inline.

**Chosen: a pure `needsBand` beside `arrange` in `ui/src/lineage.ts`.** It
takes the arranged rail (trees as the rail draws them), each task's mark and
`dialog_needs`, and each top session's needs answer. It returns the trees
with items, the "Turn ended" list, the count and the read state (reading,
some can't be read, some still being read, some maybe out of date, all
read). The state stays reading until each
workspace root's lineage has answered once (as the band's `settled` hold
does today) and every top session then named has had a needs answer or turned
out slow, so reads don't fan out per task before lineage places them. `waitsOnPerson` is removed. `Band.tsx` draws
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
each one the page asks `GET /api/tasks/{id}/needs` each cycle, two at a time.
A cycle lasts four times as long as its reads took, at least 5 seconds and at
most 7, so many trees don't keep koto running all the time and a change still
shows within about 10 seconds. bunki-core resolves the task from its list, builds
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
answered, failed or turned out slow once. A failed tree that has items keeps them with
"This session's needs can't be read.", or with "Update koto to read them."
after it when the status is `update_koto`. The count and the home view's
line end with "· incomplete" while any tree has failed or reports `unread`,
and otherwise with "· reading" or "· may be old" while koto is slow to answer
for one (R13 of the PRD).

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
  --format v1` from `kotorun.RootDir` (the constant `/`, since `NewDir`
  refuses `/` for the steps shapes), with the same environment rule and
  process-group kill, a 30-second limit of its own (`NeedsTimeout`) and a 4 MiB
  cap (`NeedsMaxAnswer`). `Anchor`
  is a validated value type: `anchor-` followed by a harness session id that
  passes `niwarun.SessionID`'s check, built only by `kotorun.AnchorFor(id
  niwarun.SessionID)`.
- `core/internal/needs` (new): `Read(ctx, task, listed) Answer` maps koto's
  exit, code and JSON to `bunki.needs/v1` as the table in Decision 2 says. It
  keeps entries with `waiting_on == "person:owner"` and kind `open|carried`.
  It owns the mapping of `raised_by` to a listed task: an anchor name
  `anchor-<ID>` or `anchor-<ID>-sN` matches the listed task whose harness
  session id is `<ID>`, and it never matches by a display name. A raiser
  matching no listed task shows koto's name with no mark. Text goes through
  `core/internal/shown`.
- `core/internal/shown` (new): only the escaping helpers and the
  2,000-character cut move out of `permreq/text.go`. `cardText` and
  `touchesBunki` stay in `permreq`, which calls `shown`.
- `core/internal/api/needs.go`: the route, `NeedsSlots = 2` with 503 at once
  when both are taken, single-flight per anchor, and cancellation in the
  shutdown like the steps reads. A slow read's 202, kept answer and line are
  Decision 4's, in `shared.go`; both the 202 and the 503 renew the names of the
  tree's last raisers.
- `core/internal/transcript/dialogtags.go` (new): `DialogTags(task)` reads
  backward to the last non-sidechain assistant line, decodes only an
  `AskUserQuestion` input of at most 64 KiB, and returns at most 16 tags that
  pass koto's identity grammar. `core/internal/marks` calls it only for a
  Waiting on you mark of kind `question` and puts the result on the entry as
  `dialog_needs`.
- `schema/bunki.needs.v1.json` (new) and `schema/bunki.task-list.v1.json`
  (adds `dialog_needs`), generated by `schemagen`.
- Guards: `readonlycheck` adds `koto decisions open --person owner --at
  <Anchor.Arg()> --format v1` as an exact shape, with `RootDir` pinned as its
  run folder, with self-test plants for
  an added flag, a changed word, an unvalidated value and an added
  `KOTO_SESSION_` variable. The strace allow-list adds the shape, and the run
  must use it. The fake koto answers `decisions open` from `needs.`-prefixed
  files (stdout, exit, sleep), logged to `koto-calls.log`. `wordcheck` gets
  the new wire names.

### Page

- `ui/src/api.ts`: `readNeeds(taskId)`, with the needs document's types.
- `ui/src/needsPoll.ts` (new): once a cycle of 5 to 7 seconds, asks each top
  session's needs, at most 2 in flight, and keeps the latest answer per top
  session along with whether it's the first.
- `ui/src/lineage.ts`: `needsBand(arranged, tasks, answers, settled)` returns
  `{trees: [{top, items, failed, unread, updateKoto}], turnEnded, count,
  state}`. Items are `{kind: 'wait', task}` or `{kind: 'need', need,
  wait?}`. It merges tagged dialogs, deduplicates identities across trees,
  and orders as the requirements say. `waitsOnPerson` goes; the `settled`
  hold feeds `state: 'reading'`.
- `ui/src/Band.tsx`: tree headings (mark, name, figure), the per-tree lines
  ("This session's needs can't be read.", with " Update koto to read them."
  after it for `update_koto`, and "Some of this session's needs can't be
  read." when `unread` is set), items
  (`PermissionCard` where bunki holds the request; `NeedItem`; a wait line
  with the hand-off notice), the per-tree lines, "Turn ended", "Reading
  needs...", "Nothing in this workspace is waiting on you on this computer."
  (or "Nothing on this computer is waiting on you." on a page with no window
  workspace, and "Choose a workspace to see what's waiting on you." in a window
  that has yet to choose one) and the count with its ending.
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
   `covered`, with tests. A test runs the read against a store and checks that
   no file under it changes. It's its own pull request in koto. The measurement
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
4. **bunki-core: dialog tags.** `transcript.DialogTags` reads the tags, `marks` sets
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

**Text other sessions wrote.** A need's text, choices and raiser name come
from koto, and any session on the machine can write a need, so all of it is
untrusted. bunki-core never interprets it. It escapes control,
bidirectional and invisible format characters, cuts text at 2,000
characters, and the page renders it as text with no Markdown or HTML. Need
items are styled apart from the permission card and carry no button. Each
item names the session that raised it, matched to a listed task by harness
session id and never by a name the session chose, so a session can't borrow
another's mark. Escaping can't stop text that imitates a request or uses
look-alike letters. That residual risk is accepted: the band shows what
sessions asked, and choices aren't controls.

**Dialog tags.** Tags are taken from the session's own record, only for a
question wait. bunki-core decodes one tool call of at most 64 KiB and keeps
at most 16 tags that pass koto's identity grammar. A tag merges a dialog with
a need only when that same session raised the need in the same tree. So a
forged tag can't add a need, move one between trees, or make one session's
dialog read as another's need.

**What it runs.** The one new process shape is pinned by the read-only check
and the strace sentinel, and it runs from a constant folder. Its single
variable value is an anchor built from a harness session id that bunki-core
already validates for niwa. The run gets niwa's environment, plus
`KOTO_SESSION_BACKEND=local`, minus every other `KOTO_SESSION_` variable, so
the store is this user's local one, as for the steps read. No page value
reaches koto's arguments. An answer past 4 MiB, a slow run and malformed
JSON all end as `unreadable`. A koto test shows the read changes no file in
the store. The sentinel's run of bunki-core, which now includes needs reads,
fails on any change under the home folder.

**The family walk.** koto works out an anchor's family from records it
writes itself when it closes or moves an anchor. The read gives a session no
way to name another tree's anchor as its successor. A hostile session that
corrupts records in a tree can make that tree read as can't-be-read. That's
accepted, since the window says so and never shows the tree as empty.

**What it writes and sends.** Nothing new is written, and nothing new leaves
the machine. Choices aren't controls, so the window settles nothing. The
route needs the per-start credential, as every `/api/` read does.

**Load.** Two shared slots, single-flight per anchor, a 503 at once and the
30-second cut bound what busy pages can make koto do, and the 8-second rest
after a slow read keeps koto from running all the time for one tree. Past
that, trees read as still being read or maybe out of date, never as empty.

## Consequences

**Positive.** The count means what is asked of the person. Needs from
sessions that kept working show while they still matter. A failure is said,
per tree. The koto read becomes reliable for any reader, and shares one
error shape with the declared-waits read.

**Negative.** It costs one more koto process per tree per cycle, and each
read scans the whole store. Until the koto change is released, every tree
shows the update line, so the feature does nothing visible on a released
koto. Top sessions at their turn move into an uncounted part, which some
people may miss at first. Several windows on different workspaces with many
trees can overrun the two shared slots, and their trees are then read less
often, with the heading saying they may be old, until the load falls.

**Mitigations.** Separate slots and the 30-second cut keep the cost off other
reads, and the demo records the real read time. The koto change lands first
and is released before the window's change is marked ready. "Turn ended"
stays in view until declared waits replace it.
