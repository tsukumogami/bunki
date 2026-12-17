---
schema: plan/v1
status: Active
execution_mode: coordinated
split_mode_source: intent
split_rationale: |
  Hard Constraint. The work spans two repositories with a landing order:
  koto's scoped read has to tell a store it can't read from a session with no
  records, cover a top session's anchor family and report what it covered
  before bunki's window can show needs on a real store. bunki builds and
  tests against a fake koto speaking the new answer, so its pull request
  doesn't wait on a koto release to merge, but koto's lands first. Each
  repository lands as one pull request, the coarsest legal grouping.
tracking_level: none
upstream: docs/designs/DESIGN-wo8-window-needs.md
milestone: "The window shows every open need per session tree"
issue_count: 8
---

# PLAN: the window shows every open need per session tree

## Status

Active

## Scope Summary

koto's scoped needs read gains a distinct refusal for each failure, in the
shared read-error shape, covers a top session's whole anchor family, and
lists the anchors it covered. bunki-core runs that read once per tree behind
a new route, finds koto's need tags in question dialogs, and the page groups
needs and harness waits under each tree with one count, in the band and the
home view.

## Decomposition Strategy

**Horizontal, along the design's interfaces.** The design fixes every
boundary before any code: koto's answer and refusal shape (Decision 1), the
`bunki.needs/v1` document and its mapping (Decision 2), the `dialog_needs`
field (Decision 3) and the `needsBand` function's inputs and outputs
(Decision 5). The fake koto stands in for the koto change, so each bunki
layer can be built and tested against a fixed interface. A walking skeleton
would add little: the integration risk sits in koto's answer shape, which
the fake pins and the end-to-end issue checks.

koto's work is two issues: the refusal shape, which the declared-waits read
shares and so lands first, then the family coverage and `covered`. bunki's
work moves the escaper out first, since both the needs read and the
permission card use it. The needs read and the dialog tags follow, then the
page's model and its views, and finally the end-to-end checks across all of
it.

The work lands coordinated, on the Hard Constraint branch: koto's pull
request merges before bunki's. Each repository lands as one pull request.
The demo against a released koto is reported with the work, not planned as
an issue.

## Issue Outlines

### Issue 1: feat(decisions): refuse the scoped read by what went wrong

**Repo**: tsukumogami/koto

**Group**: default

**Goal**: `koto decisions open --format v1` refuses an unknown session, a missing anchor and an unreadable store with distinct codes in the shared read-error shape, so a reader can tell "nothing recorded" from "can't read".

**Acceptance Criteria**:
- [ ] A shared type in `src/cli/read_error.rs`, `ReadRefusal { UnknownSession, NoAnchor, StoreUnreadable }`, prints `{"v":1,"error":{"code":"<code>","message":"<text>"}}` on stdout and exits 1 for `unknown_session` and `no_anchor` and 3 for `store_unreadable`; a unit test pins each code, exit and the JSON keys.
- [ ] `chain::session_present` returns `Present`, `Absent` or `Unreadable` instead of a bool; an I/O error other than not-found is `Unreadable`, and every existing caller that treated `false` as absent still does so for `Absent`.
- [ ] `koto decisions open --person owner --at <name> --format v1` on a name the store doesn't hold exits 1 with code `unknown_session` (or `no_anchor` for an `anchor-` name with no anchor record).
- [ ] The same read with the store's sessions directory at mode 000 exits 3 with code `store_unreadable`, never 1 or 2.
- [ ] Without `--format v1`, `decisions open`'s output and exit codes are unchanged; an existing test of the old refusal still passes.
- [ ] `git grep -i bunki` over the change finds nothing.

**Dependencies**: None

**Files**: `src/cli/read_error.rs`, `src/decisions/chain.rs`

### Issue 2: feat(decisions): read a top session's whole anchor family

**Repo**: tsukumogami/koto

**Group**: default

**Goal**: `koto decisions open --person owner --at anchor-<ID> --format v1` lists the owner needs open in `anchor-<ID>`, every `anchor-<ID>-sN` koto continued it as, and everything below each, once each, and the answer names the anchors it covered.

**Acceptance Criteria**:
- [ ] With an owner need raised under `anchor-<ID>-s2`, made by closing `anchor-<ID>` and resuming, the read at `anchor-<ID>` lists it; the same holds for a successor made by a migrate.
- [ ] A need raised in a child anchor dispatched from `anchor-<ID>-s2` (its `KOTO_DISPATCHER_ANCHOR`) is listed by the read at `anchor-<ID>`.
- [ ] A need reachable from two family members appears once in `items`.
- [ ] The v1 answer carries `covered`, the list of anchor names read, holding `anchor-<ID>` and each successor; the read at a non-anchor session name carries `covered` with that name alone.
- [ ] An anchor whose name merely starts with `anchor-<ID>` but isn't in its family (`anchor-<ID>x`) is not read.
- [ ] Running the read leaves every file under the store byte-identical (a test hashes the store before and after).
- [ ] The read at a store of 1,000 sessions holding 200 open needs finishes within 0.5 seconds on the demo machine.
- [ ] `git grep -i bunki` over the change finds nothing.

**Dependencies**: Blocked by <<ISSUE:1>>

### Issue 3: refactor(core): move text escaping into core/internal/shown

**Repo**: tsukumogami/bunki

**Group**: default

**Goal**: The escaping helpers and the 2,000-character cut move from `core/internal/permreq/text.go` to a new `core/internal/shown` package that `permreq` calls, with the permission card's behaviour unchanged.

**Acceptance Criteria**:
- [ ] `core/internal/shown` exports the escape-and-cut function and its result (text, shortened, full text); `cardText` and `touchesBunki` stay in `permreq`.
- [ ] Every existing `permreq` text test passes unchanged, and the escaping tests move to `shown` with the same cases.
- [ ] `go vet`, `golangci-lint`, `readonlycheck` and `wordcheck` pass.

**Dependencies**: None

**Type**: code

**Files**: `core/internal/permreq/text.go`, `core/internal/shown/shown.go`

### Issue 4: feat(core): read each tree's needs from koto

**Repo**: tsukumogami/bunki

**Group**: default

**Goal**: `GET /api/tasks/{id}/needs` answers `bunki.needs/v1` for a listed task by running `koto decisions open --person owner --at anchor-<SessionID> --format v1` through a new pinned kotorun shape, mapping koto's answer to `ok`, `unreadable` or `update_koto` as the design's table says.

**Acceptance Criteria**:
- [ ] `kotorun.Anchor`, built only by `kotorun.AnchorFor(niwarun.SessionID)`, and `kotorun.Needs` run the shape from `kotorun.RootDir` (`/`) with `KOTO_SESSION_BACKEND=local` and no other `KOTO_SESSION_` variable, a 3-second cut, process-group kill and a 4 MiB cap.
- [ ] `core/internal/needs` maps each row of the design's table, one fixture test each: exit 0 with `covered` gives `ok` with the needs; exit 0 without `covered` and exit 2 give `update_koto`; exit 1 with `unknown_session` or `no_anchor` gives `ok` with none; exit 3, another exit or code, the cut, the cap and malformed JSON give `unreadable`; a task with no harness session id gives `ok` with none.
- [ ] Only entries with `waiting_on` `person:owner` and kind `open` or `carried` are kept; a settled entry, a `settled-on-intent` entry and one waiting on a session are dropped; a missing `need_kind` reads `ask`; `unread` is true when koto's list isn't empty.
- [ ] Text and choice labels pass through `shown`; `raised_by` maps `anchor-<ID>` and `anchor-<ID>-sN` to the listed task whose harness session id is `<ID>`, and to no task otherwise.
- [ ] The route answers 404 for an unlisted id, uses `NeedsSlots` (2) apart from `StepSlots` with 503 at once when both are taken, shares one koto run per anchor among concurrent requests (checked from the fake koto's `at` times), and its reads are cancelled in the shutdown within `ShutdownLimit`.
- [ ] `readonlycheck` admits the exact shape with `RootDir` pinned and fails in its self-test on an added flag, a changed word, an unvalidated `--at` value and an added `KOTO_SESSION_` variable; the strace allow-list holds the shape and the end-to-end run uses it.
- [ ] The fake koto answers `decisions open` from `needs.`-prefixed files (stdout, exit, sleep) and logs each run to `koto-calls.log`.
- [ ] `schema/bunki.needs.v1.json` is generated by `schemagen`, and `wordcheck` lists the new wire names.

**Dependencies**: Blocked by <<ISSUE:3>>

**Type**: code

### Issue 5: feat(core): carry a question dialog's need tags on its task

**Repo**: tsukumogami/bunki

**Group**: default

**Goal**: A task marked Waiting on you with kind `question` carries `dialog_needs`, the koto need identities tagged `[need <identity>]` in its last `AskUserQuestion` call's text.

**Acceptance Criteria**:
- [ ] `transcript.DialogTags` reads backward to the last non-sidechain assistant line and returns the tags of an `AskUserQuestion` input of at most 64 KiB, at most 16, each passing koto's identity grammar; tests cover a tagged call, an untagged one, a malformed tag, more than 16 tags, an input over 64 KiB and a last line that isn't such a call.
- [ ] `marks` calls it only for a Waiting on you mark of kind `question`; a task with any other mark or wait kind has no `dialog_needs`, checked by a test that counts record reads.
- [ ] `schema/bunki.task-list.v1.json` is regenerated with `dialog_needs`, and the task-list fixtures and speed test pass.

**Dependencies**: None

**Type**: code

### Issue 6: feat(ui): work out each tree's items and the one count

**Repo**: tsukumogami/bunki

**Group**: default

**Goal**: A pure `needsBand` in `ui/src/lineage.ts` and a poller in `ui/src/needsPoll.ts` turn the arranged rail, marks, `dialog_needs` and each top session's needs answer into trees with items, the "Turn ended" list, the count and the read state, replacing `waitsOnPerson`.

**Acceptance Criteria**:
- [ ] Unit tests for `needsBand`: a Waiting on you session is one item under its tree; a need is one item; harness waits come first, then needs oldest first; trees with items come newest first; a tree with no item and a read that answered is absent.
- [ ] A question wait whose `dialog_needs` names an open need of the same tree raised by that same session merges into the need and counts once; a tag naming another session's need, another tree's need or no open need leaves the wait its own item.
- [ ] One koto identity in two trees' answers counts once, under the tree that comes first.
- [ ] A top session at its turn with no item is in "Turn ended"; one with an item or a failed read is a tree, never both; a session at its turn below a listed session is in neither.
- [ ] The state is reading until each workspace root's lineage has answered once and every top session it names has had a needs answer; a failed, `unreadable`, `update_koto` or unanswered-this-cycle tree is failed and keeps its harness waits; `unread` marks the tree; any failed or unread tree makes the count's ending show.
- [ ] `needsPoll` asks each top session's needs every 5 seconds with at most 2 in flight, retries a 503 once after 1 second within the cycle, and drops a tree's old answer once its cycle ends unanswered.
- [ ] `npm run typecheck`, `npm run lint` and `npm test` pass.

**Dependencies**: Blocked by <<ISSUE:4>>, <<ISSUE:5>>

**Type**: code

### Issue 7: feat(ui): draw needs under each tree in the band and the home view

**Repo**: tsukumogami/bunki

**Group**: default

**Goal**: The band and the home view draw `needsBand`'s trees, items, per-tree lines, "Turn ended", the reading line, the empty line and the count, with a new `NeedItem` for needs.

**Acceptance Criteria**:
- [ ] A rendered test with the three trees of the requirements' first criterion shows three headings each with 1 and the count 3; the need items show the kind word, the text, each choice's label and meaning word in a `ul` of `li`, and the raiser with its mark word and age; the permission request shows as the `PermissionCard` and Allow once posts as today.
- [ ] Text over 2,000 characters shows "(shortened)" and "Show all" reveals the rest; escaped characters show as their escapes; Markdown and HTML show as text; no button or link sits inside the choices.
- [ ] A failed tree shows "This session's needs can't be read.", with "Update koto to read them." after it for `update_koto`; an unread tree shows "Some of this session's needs can't be read."; the count and the home view's line end with "· some can't be read" while any tree is failed or unread.
- [ ] Before the first answers the band shows "Reading needs..." with no count and the home view's line shows only "N working"; with every tree read and no item the band shows "Nothing is waiting on you." and no count, and the home view reads "N working · 0 waiting on you".
- [ ] "Turn ended" lists top sessions at their turn with no item, uncounted and selectable; selecting a heading selects the top session and selecting an item selects its listed raiser, or the top session when the raiser isn't listed.
- [ ] Tab reaches every heading, item and "Turn ended" entry in order and Enter selects each; `words.test.tsx`, the notification lint, the gold lint, the contrast check and the scroll-end test pass, with new gold selectors added to `GOLD_CLASSES`.

**Dependencies**: Blocked by <<ISSUE:6>>

**Type**: code

### Issue 8: test(core): check needs end to end and within their time

**Repo**: tsukumogami/bunki

**Group**: default

**Goal**: The scripted session, the end-to-end test, the sentinel and `TestPromptness` exercise the needs read, so the shape, the timing and the read-only property are checked on the built binary.

**Acceptance Criteria**:
- [ ] The scripted session reads needs for a fixture tree through the fake koto: a need answered `ok`, the same tree after the need is removed, a refusal with `store_unreadable` and one with exit 2, each checked against the route's answer.
- [ ] The strace end-to-end run sees `koto decisions open --person owner --at anchor-<id> --format v1` from `/` and fails without it; the sentinel's run, which includes the needs reads, changes no file under its homes.
- [ ] `TestPromptness` adds a need appearing and a need leaving, each shown within 10 seconds, with 20 trees answering through a fake koto that takes 0.5 seconds per read, and no more than 2 needs reads overlapping in `koto-calls.log`.
- [ ] With those 20 trees, every task-list and conversation request in the run answers within 4 seconds.

**Dependencies**: Blocked by <<ISSUE:4>>, <<ISSUE:7>>

**Type**: code

## Dependency Graph

```mermaid
graph TD
    I1["#1: refuse the scoped read by what went wrong"]
    I2["#2: read a top session's whole anchor family"]
    I3["#3: move text escaping into shown"]
    I4["#4: read each tree's needs from koto"]
    I5["#5: carry a dialog's need tags"]
    I6["#6: work out items and the count"]
    I7["#7: draw needs in the band and home view"]
    I8["#8: check needs end to end"]
    I1 --> I2
    I3 --> I4
    I4 --> I6
    I5 --> I6
    I6 --> I7
    I4 --> I8
    I7 --> I8
```

## Implementation Sequence

**Critical path:** Issue 3, Issue 4, Issue 6, Issue 7, Issue 8 in bunki.
koto's Issues 1 and 2 run beside it, and koto's pull request merges first.

**Parallel work:** Issues 1 and 2 (koto) proceed independently of bunki's.
Issue 5 can run beside Issues 3 and 4. Issue 6 waits on both 4 and 5.

**Before bunki's code:** rebase bunki's branch onto main once the pending
v0.7.0 pull requests that touch the rail, the marks and the polling have
merged, so Issues 5 to 7 build on them.
