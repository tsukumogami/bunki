---
schema: design/v1
status: Current
problem: |
  bunki-core reads niwa's `exists` answer for each session but uses it only
  to tell that niwa answered, so a session whose Claude Code job is gone
  gets the same mark, the same message box and the same held-message
  retries as one that's only stopped. And bunki-core can't remove a session
  at all: its fixed list of niwa command shapes has no removal, and the
  guards that hold that list (readonlycheck, the strace allow-list, the
  scripted session's call check) have no way to admit one exactly.
decision: |
  A sixth mark value, `gone`, decided in `marks` from niwa's listing (exists
  `no`, no live process record), drawn with the design page's Session gone
  symbol in the Not running colours, sorted last in the rail, kept out of the
  band and home view, refused server-side with `session-gone`, and with its
  held message handed back without running niwa. Removal is one new acting
  route, `POST /api/tasks/{id}/remove`, that runs `niwa cleanup --json --
  <session-id>` from the session's workspace root, one per session, within
  five minutes and inside the existing shutdown accounting, after an in-page
  confirmation. readonlycheck, the strace allow-list and the scripted call
  check each admit exactly that shape, with its value and folder pinned to
  validated types and planted violations in every self-test.
rationale: |
  `cleanup` is the only removal command in niwa 0.49.0 with JSON output and
  typed refusals, and it names the session by the id retask already sends;
  `destroy --json` is in no release. Deciding gone in `marks` lets every
  existing reader (page, permission table, held loop, messages route) get it
  from the mark it already reads, with nothing remembered across restarts.
  Reusing `ActResult`, `runs` and the in-page confirm pattern keeps the
  route and page close to what bunki already does, and the guards widen by
  one shape held more tightly than any existing one, leaving the seven
  shapes and the lint rules unchanged.
upstream: docs/prds/PRD-bunki-gone-and-destroy.md
decision_provenance: inline-resolved
---

# DESIGN: bunki gone and removed sessions

## Status

Current

## Context and Problem Statement

This design covers two pieces of work that share one list: telling a gone
session apart from a stopped one, and removing a session from bunki. The
requirements are in the PRD this document is written from; what each one
asks for is restated here where a decision answers it.

**What a gone session is today.** niwa's session listing gives each row an
`exists` field: `yes` when Claude Code still holds the session's job entry,
`no` only when niwa positively finds that entry gone (after `claude rm` or a
reap), and `unknown` when it can't tell. bunki-core copies the field into
`tasks.Session.Exists` (`core/internal/tasks/listing/listing.go`) and reads
it only through `Session.Answered()`, so in `core/internal/marks` a session
with no live process record reads `not_running` whether `exists` is `yes` or
`no`; `marks_test.go` pins that today with its `gone-no` case. A process
record, when there is one, wins over `exists` entirely.

Four places downstream of the mark treat that gone session as a stopped one.
The page draws Not running and offers a message box. The messages route,
`POST /api/tasks/{id}/messages`, runs `niwa retask` for it and only learns
from niwa's refusal (`job-entry-gone`) that the session is gone; even then it
records that in a memory-only map (`api.gone`) that sets `can_message:
false` until restart, and the route itself never refuses a send to a
`can_message: false` session. The held-message loop (`core/internal/held`)
treats `not_running` as due at once and retries a mark it doesn't know every
10 seconds. And `marks.Read` tells the permission-request table which
readings mean the session is out of a wait, by listing the marks.

The PRD (R1 to R7) asks for a `gone` mark of its own for a session with
`exists` `no` and no live process record, drawn as Session gone, kept out of
the band and the home view, sorted last in the rail, shown with no message
box, refused server-side with `session-gone`, and with any held message
handed back without niwa being run.

**What removing a session takes.** bunki-core runs niwa only through typed
functions in `core/internal/niwarun`, each building one of seven fixed
argument shapes from constants and validated values. Three guards hold that
list. readonlycheck, the dependency-graph check in `core/tools/readonlycheck`,
reads every call into a runner and checks its words against the runner's
shape list; for niwa the shapes are prefixes only, and the rule that a shape
be followed by exactly one validated value, and that the working folder be
a validated value too, exists only for koto's runner, as a per-runner flag.
The strace allow-list in `core/cmd/bunki-core/e2e_test.go` matches every
niwa start the end-to-end run makes against `niwaShapes`, where a `<...>`
placeholder matches any one argument, a flag included. The scripted
session's call check (`checkScriptCalls` in `core/tools/fixture/script.go`)
holds each call in the fake niwa's call log to exact arguments and folder.

niwa offers two ways to remove one session's leftovers, and only one of
them ships in a release bunki can rely on. `niwa destroy <instance>` with
`--json` is in niwa's source but in no release up to 0.56.0; every niwa
0.49.0 through 0.56.0 prints help without `--json`. It also takes an
instance name rather than a session, must run from the workspace root, and
reports almost every refusal under one reason word, `failed`. `niwa cleanup
<target>` ships, with `--json`, in niwa 0.48.2 and 0.49.0, bunki's current
minimum. It names one session exactly (by session id, among others), removes
its Claude Code entry, its instance folder and niwa's session record under
niwa's own checks, keeps the launch record, lineage entry and transcript,
and refuses with typed reason words (`session-running`, `unpushed-work`,
`instance-shared`, `concurrency` and others), printing `niwa.cleanup/v1` on
success and `niwa.refusal/v1` on a refusal.

The PRD's removal requirements (R8 to R19) ask for an in-page confirmation,
an under-way state, a move home with a fresh list read on success, a
sentence per refusal reason with niwa's detail, a can't-tell answer, one
removal per session at a time (`removal-running`), no force or discard
option, a request body of empty or `{}` only, and the session named from
bunki-core's own listing.

Its non-functional requirements set the guard work: one new shape and no
change to the seven (R20); each guard admitting exactly that shape, with
planted violations (R21); no new writes outside the data directory, proved
by the sentinel (R22); niwa 0.49.0 (R23); the acting-route checks (R24); an
end within `ShutdownLimit` at shutdown (R25); "session" in new page words
(R26); and the schema, CLAUDE.md and pull-request checks (R27).

## Decision Drivers

- **One authority for removal.** niwa decides whether a session can go and
  does the removing; bunki asks once and shows the answer. Nothing in bunki
  guesses at niwa's checks or deletes anything itself (R18, R22).
- **Released niwa only.** The command and every option it uses must be in
  niwa 0.49.0's help (R23).
- **Enforced, not stated.** The one new shape is admitted by every guard
  exactly, with planted violations proving each guard still tells it from
  anything wider; the seven existing shapes are checked exactly as before
  (R20, R21). This is the same rule the make-workspace design followed when
  it widened the list.
- **Typed answers over free text.** bunki maps niwa's reason words to its
  own sentences and treats `detail` as text to show, not to parse (R12). One
  thing has no reason word: that the workspace's check before a removal ran out
  of time. bunki reads that from niwa's text, and where it doesn't know the
  text, the sentence goes by the reason words alone.
- **Gone is derived, not remembered.** The gone mark comes from the listing
  on every read, so it survives a restart and needs no store (R1).
- **Reuse the existing plumbing.** Marks already reach the task list
  document, the band rules, the held loop and the permission table; acting
  routes already go through the guard, `findTask`, `runs.begin` and
  `ActResult`; the page already has an in-page confirmation
  (`MakeView.tsx`). New mechanisms only where the old ones can't express
  the rule.
- **Bounded shutdown.** Every niwa run in flight ends within bunki-core's
  3-second shutdown limit, and the page reads a cut-off run as unknown
  (R13, R25).
- **No change outside bunki.** No change to niwa, Claude Code or koto.

## Considered Options

### Decision 1: Which niwa command removes a session, and how the guards hold it

Delegated to /decision.

bunki-core needs exactly one new niwa command to remove one listed session
(R20), with no force, discard or keep-session option (R18), the session named
from the listing (R19), and the command and every option it uses in niwa
0.49.0's help (R23). Three guards must admit that shape and nothing wider.
readonlycheck is static and reads only the syntax tree; for niwa it holds the
seven shapes as constant-word prefixes, and only koto's runner has the rule
that one validated value follows and the working folder is validated. The
strace allow-list sees only argv, and its `<...>` placeholder matches any one
argument. The call check compares each logged call's arguments and folder.

`niwa cleanup [--workspace <root-or-name>] [--discard-unpushed] [--json]
<target>` has the same usage in 0.48.2, 0.49.0 and 0.56.0; the 0.49.0 help
was checked by hand. It takes one target matched exactly (a session id among
other forms), refuses an ambiguous one, finds the workspace from its working
folder or from `--workspace` through niwa's workspace registry, and refuses
an empty or dash-led target as `usage`. niwa's session ids are lowercase
UUIDs. Today's retask already sends the listing's session id after `--`, from
the listing's workspace root.

Key assumptions:

- Released `cleanup` binaries take `--` as the end of options, as niwa's
  source and its own cleanup tests do. If not, niwa answers with a `usage`
  refusal and removes nothing, and the shape drops `--`.
- `--` is a terminator, not an option, so R23's hand check covers `cleanup`
  and `--json`; retask's 0.49.0 help already documents `--`.
- The listing's `workspace_root` is the root niwa finds from that folder. If
  not, niwa refuses with `not-in-workspace` or `unknown-target` and removes
  nothing.
- `cleanup` removes a gone session too. niwa's source plans the Claude Code
  entry of such a session as `already-gone` in its success document's
  per-record outcomes and removes the instance folder and session record as
  usual, so R8's offer for a gone session leads somewhere. bunki reads only
  the schema of the success document, not those per-record outcomes.

#### Chosen: `niwa cleanup --json -- <session-id>`, run from the workspace root

niwarun gains `subCleanup = "cleanup"`, a validated `SessionID` type and
`Remove(ctx, root Folder, id SessionID) Answer`. `NewSessionID` accepts
`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$` with no `..`, so a value never starts
with `-` and never holds `+`; every id niwa issues passes. The workspace root
reuses `Folder`, the make design's type (absolute, cleaned, not `/`, no
control characters). `Remove` builds one keyed literal,
`invocation{args: []string{subCleanup, flagJSON, endOfOptions, id.Arg()},
dir: root.Arg(), ...}`, answers `Unreadable` without running niwa for a zero
`Folder` or `SessionID`, and reads the answer by schema: `niwa.cleanup/v1`
on exit 0 is removed, `niwa.refusal/v1` with a reason word is refused,
anything else is unreadable. `Target` and retask don't change.

readonlycheck keeps the seven prefix shapes and koto's rule as they are, and
its runner gains a list of exact shapes, checked first. niwarun's one entry
is the words `cleanup --json --`, then one value from a parameter declared
`SessionID`, with `dir` from a parameter declared `Folder`. For a list led by
those words: exactly one element follows the words, `p.Arg()` with `p` that
parameter; the args value is that literal itself, not an `append`; the same
invocation literal sets `dir: q.Arg()` with `q` the `Folder` parameter;
neither parameter is redeclared or assigned in the function, closures
included; and the literal is a keyed `args:` value, so an unkeyed
`invocation{...}` can't skip the checks. niwarun also takes koto's rules that
`dir` is set only in its literal and `cmd.Dir` only from `inv.dir`, which
today's niwarun code already meets. The self-test plants about two dozen
violations, each of which must fail: `--discard-unpushed` before `--` or
after the value, `--force`, `--keep-session`, a flag literal as the value, no
value, two values, no `--json`, a plain-string, literal or `Target`-typed
value, an appended flag, an appended value, no `dir`, a string, literal,
`id`- or `Parent()`-derived `dir`, `inv.dir` reassigned, `cmd.Dir` set from
elsewhere, a shadowed `id`, an unkeyed literal, and a literal
`exec.CommandContext(ctx, "niwa", "cleanup", ...)`. The real `Remove` is the
control, and the planted `workspace destroy` still fails.

The strace matcher gains a placeholder, a word in parentheses, matching one
argument that doesn't start with `-`; none of the seven niwa entries uses
one, so their matching doesn't change. The new entry is `{"cleanup",
"--json", "--", "(session)"}`. TestStraceAllowList accepts a UUID and a value
holding `+`, refuses `--discard-unpushed`, `--force` or `--keep-session`
anywhere, a dash-led value, no value, two values, no `--json`, no `--` and
`-w /w`, still refuses `workspace destroy --json`, and its clean-trace counts
go from eight to nine. The fake niwa needs no code change: it already picks
`cleanup.<id>.stdout.txt` and its siblings. The fixture writes those answer
files, and `checkScriptCalls` and the end-to-end "niwa calls" subtest each
hold any `cleanup` call to exactly `cleanup --json -- <expected id>` in the
workspace folder, with a count.

#### Alternatives Considered

- **`niwa destroy --json <instance>`.** It's the command niwa names for
  removing an instance. Rejected: `--json` is in no release up to 0.56.0,
  which fails R23, and plain `destroy` prints no JSON, which fails R20; its
  refusals also come back almost all as `failed`.
- **`niwa cleanup --json --workspace <root> -- <session-id>`.** Equally
  safe, in 0.49.0's help, and independent of the working folder. Rejected: it
  adds a lookup in niwa's workspace registry, which refuses a root niwa never
  registered as `workspace-unknown`; the shape always carries two values, so
  R21's "two values" plant can't fail as written; and the allow-list test
  refuses `--workspace` elsewhere.
- **`niwa cleanup --json -- <instance-name>`.** Names what goes on disk.
  Rejected: instance names are optional in the listing, a new type would have
  to admit `+`, and when another session's record shares the instance niwa
  refuses the name as `ambiguous-target` where the session id succeeds.
- **`niwa cleanup --json <session-id>`, without `--`.** One word shorter and
  as safe, since a dash-led value in cleanup's one slot leaves no target.
  Rejected: values like `--json=false` or `-h` would then come back as an
  error on stderr or as help text, which bunki can only read as unreadable,
  where with `--` niwa answers each with a `usage` refusal document; it also
  departs from retask's form.

### Decision 2: How the gone state is carried through bunki-core

Resolved inline.

The gone state has four readers in the core: the task list document, the
permission-request table (which `marks.Read` tells when a session is out of
a wait), the held-message loop (which reads a session's mark to decide when
to deliver), and the message routes. Today a gone session reaches all four
as `not_running`. The PRD asks for gone on every read from the listing, a
live process record winning, a server-side refusal with reason
`session-gone`, and a waiting held message handed back on the loop's next
pass without niwa being asked.

Key assumptions:

- niwa says `exists` `no` only when the job entry is positively gone, so a
  `gone` mark is never a guess.
- A reading that has stray records stays `unknown` for a gone session, as it
  does today for a stopped one.

#### Chosen: a sixth mark value, decided in `marks`

`pagedata.MarkGone` (`"gone"`) joins the five mark constants and
`pagedata.Marks`, so schemagen's enum for the task list document gains it.
`marks.Marker.mark` decides it in the branch with no process record: after
the `stray` and `Answered()` check that gives `unknown`, a session whose
`exists` is `no` reads `gone` and any other answered session reads
`not_running`. A session with a process record never reaches that branch, so
the record's mark wins. `marks.Read` lists `gone` among the readings that
are out of a wait, so the permission table ends a held request and forgets
the hand-off for a gone session as it does for a stopped one.

The held loop never delivers to a gone session. On each pass, a waiting
message whose session reads `gone` is handed back through the store's
existing return path (state `returned`, as after a refusal) with reason
`session-gone` and its sentence, and no niwa run. `addHeld` attaches a gone
session's held message to `held_elsewhere` rather than to the session's own
entry, so the session's page shows none, and the person still finds the
returned text, with its withdraw, where the page lists held messages it
can't send.

The messages route checks the one task's mark (`s.marker.Read`, as its
`waiting` check already does) right after `findTask`. A `gone` session gets
an `ActResult` with result `refused`, reason `session-gone` and the sentence,
for every send mode, hold included, and niwa isn't run. The `refusal`
package's message table gains `session-gone`: "This session was removed from
Claude Code, so it can't be resumed or messaged."

#### Alternatives Considered

- **Carry gone as `can_message: false`, set by `api.addGone`.** It would
  reuse the refused drawing and keep the session out of the band with no new
  value. Rejected: `addGone` reads a memory-only map filled by refusals, so
  gone would be lost at restart and appear only after a send fails, and the
  held loop reads marks, not `can_message`, so it would keep retrying.
- **Decide gone in `tasks.Shape` or the listing reader.** Rejected: it
  splits the rule for which of a process record and the listing wins across
  two packages, and `marks` would still give the session `not_running`.
- **Leave `held.due` alone and let niwa refuse the delivery.** It needs no
  held-loop change. Rejected: it runs `niwa retask` for a session bunki-core
  already reads as gone, which R7 rules out.
- **Keep a gone session's held message on its entry and hide it on the
  page.** Rejected: the returned text would then be shown nowhere the person
  could take it back.

### Decision 3: How the page draws and orders a gone session

Resolved inline.

The page draws each mark from one table in `ui/src/Mark.tsx`, and
`ui/test/mark.test.tsx` requires every drawing to be the design page's
symbol for its state (`docs/wireframes/visual-design/index.html`). The design
page already has `m-gone`, a dashed circle with a slash, which bunki draws
today for a session niwa refused because it can't take messages, with the
word "Session gone" when the reason is `job-entry-gone`. The rail is laid
out by `arrange` in `ui/src/lineage.ts`, which takes the sibling order as an
argument.

Key assumptions:

- The PRD's rule that the gone drawing differ from every other mark's
  compares mark values. The refused drawing isn't one.

#### Chosen: the design's `m-gone` drawing, no box, and a gone-last order

`Mark.tsx` gains a `gone` row: word "Session gone", class `mark-gone`, the
`m-gone` shape, coloured by a rule in the mark block of `styles.css` with
`--off` (and `--rail-off` in the rail), the tokens Not running uses. No new
token, contrast pair or design-page change. `rowFor` reads, in order: a lost
connection draws Unknown; a `gone` mark draws Session gone; a refusal draws
the refused row; otherwise the mark's row. `types.ts`' `Mark` union gains
`"gone"`. `mark.test.tsx` adds `gone` as a seventh drawn state with symbol
`m-gone`; its "shapes differ" test allows exactly one matching pair, gone and
refused, and still requires every other pair to differ.

When the selected session reads `gone`, the conversation page renders, where
`MessageBox` would be, one paragraph with the class `cannot-message` and the
R5 sentence, and no textarea, send controls or `HeldView`. The paragraph has
no `role="alert"`: it's a standing state, not news. (Since bunki#234, when the
person had typed words for the session, the box stays with them, read-only, and
the sentence stands under them in Send's place, as an alert.)

`lineage.ts` gains `goneLast(order)`, which puts every `gone` session after
every other and falls back to `order` within each group. `arrange` is called
with `goneLast(newestFirst)` for the tree and the flat run; the band keeps
`newestFirst` and never sees a gone session, because `waitsOnPerson` admits
only `waiting` and `your_turn`. Only sibling order changes, so a gone parent
keeps its place with its children under it.

#### Alternatives Considered

- **A new symbol on the design page.** Rejected: a design-page change, and
  two drawings for one fact (the Claude Code job is gone), however bunki
  learnt it.
- **Fold gone sessions behind a "Gone · N / Show" row, as the design page
  sketches.** Rejected for this release by the PRD: it needs a remembered
  toggle and a rule for a gone parent of live children.
- **Keep the read-only box with the sentence, as a refused session has.**
  Rejected: the PRD asks for no box and no held message.
- **Sort gone sessions to the end of the flat run only.** Rejected: R4 asks
  for the same rule at every tree level.

### Decision 4: How the removal route runs in bunki-core

Resolved inline.

Acting routes share a pattern: the guard admits any non-GET `/api/` request
as an Act (credential, exact Origin, same-origin fetch metadata), `findTask`
resolves `{id}` against the current listing, `s.runs.begin()` counts the run
so shutdown can wait for it and then cancel it, and `ActResult` carries the
answer with bunki's sentence and niwa's detail. The task list read is shared:
`sharedRead` lets a request join a read already in flight, which could hand a
window a listing read before a removal finished.

Key assumptions:

- niwa's removal, killed partway, leaves state its next run or a reap can
  settle; the page says it can't tell and shows what niwa lists next.
- Five minutes covers niwa's slowest normal removal; a slower one reads as
  can't-tell, never as removed.

#### Chosen: `POST /api/tasks/{id}/remove`, one per session, five minutes

The route reads its body through `http.MaxBytesReader` with a 64-byte limit
and accepts an empty body or a JSON object with no fields and nothing after
it; anything else is 400 `bad-request` before the task is looked up.
`findTask` answers 404 for an id that isn't listed. The session id and
workspace root come from that listed task only, as validated values
(decision 1); one that doesn't validate gets result `unreadable` with no
niwa run, as the messages route does today.

A `removing` set on the server, keyed by task id under `s.mu`, holds one
removal per session: a second request for the same id gets result `refused`,
reason `removal-running`, bunki's sentence and no niwa run. Removals of
different sessions may run side by side; niwa's own locks settle any
overlap.

The run goes through `s.runs.begin()`: refused as `unreadable` when
bunki-core is stopping, and otherwise counted, so shutdown gives it
`RunGrace` (2 seconds) and then cancels it, which kills niwa's process group
within `KillWait`, inside `ShutdownLimit` (3 seconds). niwarun's limit for
the command is a new constant, `RemoveTimeout`, five minutes.

The answer is an `ActResult` with a new result word, `removed`, on niwa's
success document; `refused` with niwa's reason word, the sentence
`refusal.RemoveBlockedSentence` gives and niwa's `detail`; and `unreadable` with
the existing sentence otherwise. The removal gets its own sentence table
because several of its reason words (`unknown-target`, `concurrency`,
`state-unknown`) already carry message sentences in the shared one.

When niwa answers, and before the route writes its answer, the handler
detaches the shared task-list read in flight, so a list request arriving
after the answer starts a new `niwa sessions --json` read. `sharedRead`'s
deferred clear becomes conditional (`if s.reading == read`), so the old read
finishing later can't clear the new one. On `removed`, the memory-only
`gone` map entry for the id is dropped. A held message for the id is left
alone: once the session isn't listed, `addHeld` already shows it in
`held_elsewhere` (R16).

#### Alternatives Considered

- **`DELETE /api/tasks/{id}`.** The resource reading is natural, and
  `DELETE /api/makes/{id}` is a precedent. Rejected: that route means bunki
  forgetting its own record, and here niwa does the removing; a POST named
  for the action matches `.../messages` and `.../retry`.
- **One removal at a time across every session.** Simpler bookkeeping.
  Rejected: it serialises unrelated sessions behind a run that can take
  minutes, and niwa already locks per instance.
- **A streaming run with a record, as make and retry have.** Rejected: the
  removal prints one document at the end, so a record and a fast poll buy
  nothing.
- **No limit beyond the HTTP write limit (`DispatchTimeout` plus 30
  seconds).** Rejected: a hung niwa would hold the session's removal for
  over ten minutes.
- **Leaving removals out of `runs`.** Rejected: shutdown wouldn't wait for
  or cancel them, against R25.

### Decision 5: How the page asks for and reports a removal

Resolved inline.

The page has one confirmation pattern: forgetting a make in `MakeView.tsx`,
an in-page `role="alertdialog"` with the sentence and two buttons, driven by
a `confirming` state in `NewTask.tsx`. It has no native `window.confirm`
anywhere, and the content policy and the page's look both argue against one.

Key assumptions:

- The header can reach the session's rail name, the `name` the rail shows.

#### Chosen: an in-page confirmation under the header, then home

A "Remove session" button sits in the conversation header of every listed
session and is hidden while the connection is lost. It opens an
`alertdialog` under the header: "Remove <rail name>? niwa removes this
session's instance folder and its Claude Code entry. Sessions it started
stay. If the instance holds work that isn't pushed, niwa refuses and nothing
is removed." with "Remove session" and "Cancel"; Cancel and Escape close it
with no request. After confirming, the dialog becomes "Removing the
session…" and the header's button is disabled until the answer.

On `removed` the window calls `goHome()` and starts a list read at once. On
`refused` a notice under the header shows the core's sentence and, under it
in mono, niwa's detail verbatim; the session's row, mark and box are
unchanged and the button is offered again. On `unreadable`, or a request
that doesn't reach the core or answers something the page can't read, the
notice says "bunki can't tell whether the session was removed. Check the
session list." and the page starts a list read: if the session is still
listed the button is offered again, and if not the conversation shows
today's "This session is no longer listed." A refused credential takes the
existing `onRefused` path.

#### Alternatives Considered

- **The browser's own `window.confirm`.** Rejected: outside the page's look
  and its content policy, and untestable in the page's render tests.
- **Typing the session's name to confirm.** Rejected: niwa already refuses to
  lose unpushed work, so a second barrier slows every removal to guard a case
  niwa covers.
- **Staying on the removed session's page after success.** Rejected: R11
  sends the window home, and the page would otherwise show "no longer
  listed" for a removal the person just asked for.

## Decision Outcome

Gone becomes a sixth mark value, decided in one place in bunki-core
(`marks`) from what niwa's listing already says, so every reader downstream
gets it from the mark it already reads: the page draws it with the design
page's existing Session gone symbol in the Not running colours and sorts it
last, the band never sees it, the permission table treats it as out of a
wait, the held loop hands its message back without asking niwa, and the
messages route refuses it with `session-gone` before niwa runs. Nothing about
gone is remembered by bunki: it's read fresh from niwa on every listing.

Removal is one new niwa command, `niwa cleanup --json -- <session-id>`, run
from the session's workspace root. It's the only removal command with JSON
output and typed refusals in niwa 0.49.0, and it names the session by the id
retask already sends. It reaches niwa through one new route, `POST
/api/tasks/{id}/remove`, which takes the session id and root from the listed
task, runs one removal per session through the same run accounting that
messages use (so shutdown waits for it, then kills it, inside
`ShutdownLimit`), stops niwa after five minutes, and answers with the
existing `ActResult` shape plus a `removed` result. The page asks first in an
in-page dialog, shows the run, and on success goes home with a fresh list
read, which the route makes possible by detaching any listing read that
started before niwa answered.

The guards widen by exactly the one shape, and more tightly than for any
existing niwa shape: readonlycheck pins the value and the working folder to
their validated types, the strace list gains a placeholder that refuses a
dash-led value, and the call check holds the exact arguments and folder.
Each guard's self-test plants the violations the PRD lists. The two halves
meet at the gone mark: a session whose Claude Code entry is already gone can
still be removed, since niwa skips the missing entry and removes the
instance folder and session record.

## Solution Architecture

### Overview

Two changes share the session's page. The first adds a value to the mark
bunki-core already computes for every listed session; nothing new is stored
and no new niwa call is made. The second adds one acting route that runs one
new niwa command, and widens the three guards that hold bunki-core's niwa
command list by that one shape.

### Components

**Gone, in bunki-core.**

- `core/internal/pagedata`: `MarkGone = "gone"`, appended to `Marks`.
  `schema/bunki.task-list.v1.json` is regenerated by schemagen, so the mark
  enum gains `gone`.
- `core/internal/marks`: in `mark()`'s branch with no process record, after
  the `stray || !Answered()` check that gives `unknown`, `Session.Exists ==
  "no"` gives `gone` and anything else `not_running`. `Read` counts `gone`
  as out of a wait. `marks_test.go`'s `gone-no` case changes from
  `not_running` to `gone`, and new cases pin that a live record wins and
  that a stray reading stays `unknown`.
- `core/internal/held`: `due` never returns true for `gone`. The loop's pass
  hands a waiting message for a `gone` session back through the store's
  return path, state `returned`, reason `session-gone`, without running niwa.
- `core/internal/api/held.go`: `addHeld` attaches a `gone` session's held
  message to `held_elsewhere`.
- `core/internal/api/api.go`, messages route: after `findTask`, a task whose
  mark reads `gone` gets `ActResult{Result: "refused", Reason:
  "session-gone", Sentence: ...}` for every mode, hold included, and niwa
  isn't run.
- `core/internal/refusal`: the message table gains `session-gone`: "This
  session was removed from Claude Code, so it can't be resumed or
  messaged."

**Gone, on the page.**

- `ui/src/types.ts`: the `Mark` union gains `"gone"`.
- `ui/src/Mark.tsx`: a `gone` row (word "Session gone", class `mark-gone`,
  the `m-gone` shape); `rowFor` checks lost, then gone, then refused, then
  the mark. `ui/src/styles.css` colours `.mark-gone` with `--off`, and
  `--rail-off` in the rail.
- `ui/src/lineage.ts`: `goneLast(order)`. `ui/src/TaskList.tsx`, which
  calls `arrange` for the rail, passes `goneLast(newestFirst)`; the band it
  also gets never holds a gone session, so its order doesn't change.
  `ui/src/Home.tsx` keeps the default order. Home lists only the band and
  counts only working sessions and the band, so a gone session is neither
  listed nor counted there; a Home test pins that.
- `ui/src/App.tsx`: for a selected `gone` session, a `<p
  className="cannot-message">` with the R5 sentence where `MessageBox` would
  be. (Since bunki#234, `MessageBox` with that sentence when it holds typed
  words.)
- Tests: `ui/test/mark.test.tsx` (seventh state, the one allowed matching
  pair), a lineage ordering test, an App test that a gone session renders no
  textarea or held message.

**Removal, in bunki-core.**

- `core/internal/niwarun/remove.go` (new): `subCleanup`, `SessionID` and
  `NewSessionID`, `RemoveTimeout = 5 * time.Minute`, `cleanupSchema =
  "niwa.cleanup/v1"`, a `Removed Outcome = "removed"`, and `Remove(ctx, root
  Folder, id SessionID) Answer`. It reads a `niwa.refusal/v1` document with
  the same reader and limits retask uses (`reasonRe`, `maxDetail`), and from
  its `blockers` the reasons listed and, by niwa's text, whether a
  `removal-gate` check ran out of time.
- `core/internal/api/remove.go` (new): the route handler, the `removing` set,
  and `reasonRemovalRunning = "removal-running"`. `api.go` registers `POST
  /api/tasks/{id}/remove`, adds `resultRemoved = "removed"`, gains a
  `Remover` interface (`Remove(ctx, root niwarun.Folder, id
  niwarun.SessionID) niwarun.Answer`, met by `niwarun.Runner`), and makes
  `sharedRead`'s clear conditional.
- `core/internal/refusal`: `RemoveSentence(reason string) string` over its
  own table (below) with a general sentence for any other word, and
  `RemoveBlockedSentence(reason string, blockers []string, gateTimedOut bool) string`, which
  the route uses for niwa's refusals.

**Removal, on the page.**

- `ui/src/api.ts`: `removeSession(fetchFn, id): Promise<RemoveResult>`,
  posting `{}` and reading `removed`, `refused` (sentence, detail) and
  `unreadable`; a network failure or an unreadable body reads as
  `unreadable`, and a 403 with the reason `credential-refused` as the
  credential refusal.
- `ui/src/Conversation.tsx`: the "Remove session" button in the header and
  the `alertdialog`, following `MakeView.tsx`'s confirm, with the state
  `idle | confirming | removing | refused | unknown`.
- `ui/src/App.tsx`: passes the rail name, `goHome`, a "read the list now"
  callback and `onRefused`; hides the button while the connection is lost.

**Guards.**

- `core/tools/readonlycheck/check.go`: `runner.exactShapes`, niwarun's one
  entry `{words: {"cleanup","--json","--"}, value: "SessionID", dir:
  "Folder"}`, the five rules of decision 1, and niwarun's dir-assignment
  rules. `selftest.go`: the planted violations and the `Remove` control.
- `core/cmd/bunki-core/e2e_test.go`: the `(...)` branch in `matchShape`, the
  `cleanup --json -- (session)` entry in `niwaShapes`, the cleanup branch and
  count in the "niwa calls" subtest. `send_test.go`'s TestStraceAllowList:
  the accept and refuse cases and the count of nine.
- `core/tools/fixture`: cleanup answer files in the fixture; a removal (one
  removed, one refused) at the end of `RunScript`; the cleanup case and count
  in `checkScriptCalls`, with planted call logs for an extra flag and another
  folder.
- `core/tools/sentinel`: runs the longer script unchanged and still checks
  that the data directory holds exactly `held`, `hook-path`, `lock`,
  `makes` and `plugin`.
- `CLAUDE.md`: the niwa shapes list gains `cleanup --json -- <session-id>`
  (phase 3), and the marks list gains `gone` (phase 1).

### Key Interfaces

**Route.** `POST /api/tasks/{id}/remove`. Body empty or `{}`, at most 64
bytes. Answers:

| Status | Body |
|--------|------|
| 400 | `bad-request`, for any other body |
| 404 | the id isn't listed |
| 200 | `{"result":"removed","declined":[]}` |
| 200 | `{"result":"refused","reason":"<word>","sentence":"...","detail":"...","declined":[]}` |
| 200 | `{"result":"unreadable","sentence":"<UnreadableSentence>","declined":[]}` |

Guard refusals (credential, Origin, fetch metadata) answer as they do for
every acting route.

**niwa.** `niwa cleanup --json -- <session-id>`, working folder the session's
`workspace_root`. Exit 0 with `niwa.cleanup/v1` is removed; a
`niwa.refusal/v1` with a reason word matching `reasonRe` is refused, with
`detail` cut at `maxDetail`; any other output, a time-out, or a run cut by
shutdown is unreadable.

**Refusal sentences.** `RemoveSentence` returns, per reason word:

| Reason | Sentence |
|--------|----------|
| `removal-running` | This session is already being removed. |
| `session-running` | This session is still running, so niwa won't remove it. Stop it first. |
| `unpushed-work` | This session's instance holds work that isn't pushed, so niwa didn't remove the session. |
| `instance-shared` | Another session shares this session's instance, so niwa won't remove it. |
| `instance-in-use` | Something still uses this session's folder, so niwa didn't remove the session. You can try again in a few minutes. |
| `removal-gate` | A check stopped the removal, so niwa didn't remove the session. |
| `cleanup-incomplete` | niwa removed only part of this session. Try removing the session again. |
| `removal-record-unwritten` | niwa couldn't record this session's removal, so nothing was removed. |
| `short-id-shared` | niwa can't tell this session from another, so it didn't remove the session. |
| `ambiguous-target` | niwa can't tell this session from another, so it didn't remove the session. |
| `unknown-target` | niwa doesn't know this session any more. Check the session list. |
| `state-unknown` | niwa can't read this session's state, so it didn't remove the session. |
| `invalid-record` | niwa found this session's record damaged, so it didn't remove the session. |
| `concurrency` | niwa was busy with this session. Try removing the session again. |
| `agent-unsupported` | niwa can't remove a session of this kind. |
| `workspace-unknown` | niwa doesn't know this session's workspace. |
| `not-in-workspace` | niwa didn't find this session's workspace in its folder. |
| `usage` | bunki asked niwa to remove the session in a way niwa didn't accept. |
| `failed` | niwa couldn't remove the session. |
| any other | niwa refused to remove the session. |

A program in the folder and a check that ran out of time can pass by
themselves, so for a refusal whose first reason is `instance-in-use` or
`removal-gate`, `RemoveBlockedSentence` goes by everything niwa lists as
blocking. Besides the two sentences above, it has these:

| What blocks | Sentence |
|-------------|----------|
| the check, out of time | A check before the removal ran out of time, so niwa didn't remove the session. You can try again in a few minutes. |
| a program, and the check out of time | Something still uses this session's folder and a check before the removal ran out of time, so niwa didn't remove the session. You can try again in a few minutes. |
| a program, and the check for another reason | Something still uses this session's folder and a check stopped the removal, so niwa didn't remove the session. Trying again in a few minutes helps only once the check allows it. |
| a program and any third reason, with or without the check | Something still uses this session's folder, so niwa didn't remove the session. Trying again in a few minutes helps only once the rest of what niwa names is settled. |
| the check and any third reason, no program | the `removal-gate` sentence above |

The last two rows leave out whether the check ran out of time: trying again
wouldn't be enough, and niwa's detail names everything there is to settle.

niwa's `detail` follows each sentence on the page, verbatim and as text.

**Page.** The confirmation's text, button labels and under-way line are the
ones decision 5 gives. The unreadable notice is "bunki can't tell whether the
session was removed. Check the session list."

### Data Flow

A gone session: niwa's listing says `exists: no` → `marks.mark` gives `gone`
(no process record) → the task list document carries `mark: "gone"` → the
page draws Session gone, sorts it last and shows the sentence instead of a
box; in parallel the held loop reads `gone` and hands the waiting message
back, and `addHeld` moves it to `held_elsewhere`.

A removal: the page posts `{}` → the guard admits the Act → the handler
checks the body, finds the task in the current listing, builds `Folder` and
`SessionID` from it, and claims the id in `removing` → `runs.begin()` →
`Remover.Remove` runs niwa with a five-minute limit → niwa answers → the
handler detaches the shared listing read, releases the id, drops the `gone`
map entry on `removed`, and writes the `ActResult` → the page goes home and
asks for the list, which starts a new `niwa sessions --json` read. No state
outlives the request: `removing` holds an id only while its run lasts.

## Implementation Approach

### Phase 1: Gone in bunki-core

The mark value, its readers and the server-side refusal. It needs nothing
from the removal and lands first, so the page work has a value to draw.

Deliverables:
- `pagedata` constant and regenerated task-list schema
- `marks` rule and tests
- `held` due rule and hand-back, `addHeld` change
- messages route refusal, `refusal` sentence, tests
- CLAUDE.md's list of marks

### Phase 2: Gone on the page

Depends on phase 1's mark value.

Deliverables:
- `Mark.tsx` row, `styles.css` rule, `types.ts`
- `goneLast` in `lineage.ts` and its use for the rail
- the cannot-message paragraph in `App.tsx`
- `mark.test.tsx` and the ordering and no-box tests

### Phase 3: The removal command and its guards

niwarun's `Remove` and every guard change for it land together, as the make
design did, so no commit has a shape the guards don't hold.

Deliverables:
- `niwarun/remove.go` and its tests
- readonlycheck exact shapes, dir rules, planted violations
- the strace placeholder and entry, TestStraceAllowList cases and count
- `checkScriptCalls` cleanup case and planted call logs
- CLAUDE.md's niwa shapes list

### Phase 4: The removal route

Depends on phase 3's `Remove`. Adds the end-to-end proof.

Deliverables:
- `api/remove.go`, the route, `resultRemoved`, the `Remover` interface,
  conditional `sharedRead` clear
- `refusal.RemoveSentence` and `refusal.RemoveBlockedSentence`
- the fixture's cleanup answers, the removal in `RunScript`, the e2e "niwa
  calls" cleanup branch, the sentinel run
- route tests: body limits, 404, `removal-running`, shutdown inside
  `ShutdownLimit`, time-out as unreadable, fresh list read after the answer

### Phase 5: The removal on the page

Depends on phase 4's route.

Deliverables:
- `removeSession` in `api.ts`
- the header button, dialog, under-way, refused and unknown states in
  `Conversation.tsx`, and the wiring in `App.tsx`
- page tests for each answer, Escape and Cancel, and the hidden button while
  the connection is lost

## Security Considerations

**Who can remove a session.** Removal deletes an instance folder and a
Claude Code entry, so it's the most destructive thing the page can ask for.
The route is an Act under `/api/`: it needs the start-and-talk credential,
the exact Origin and same-origin fetch metadata, the checks that already keep
another page in the browser, a DNS-rebinding page and another local user from
sending a message or starting a task. The in-page confirmation guards against
a slip, not an attacker: anyone holding the credential can remove any listed
session niwa agrees to remove.

**What reaches niwa.** The request carries nothing bunki uses: the body must
be empty or `{}`, at most 64 bytes, and `{id}` only picks a task from
bunki-core's current listing. The session id and working folder come from
that listing row, as a `SessionID` that never starts with `-` and a `Folder`
that is absolute, cleaned and not `/`. The id follows `--`, so even a value
that got past validation reaches niwa as a target, which niwa refuses as
`usage`. A stale listing can't aim the removal at another session: niwa
resolves the id itself, ids are unique, and an id niwa no longer knows gets
`unknown-target`. niwa's own checks refuse a running session, a shared
instance and an instance with unpushed work; bunki never asks it to skip
them. A message sent to the session while its removal runs isn't blocked by
bunki: niwa answers whichever command comes second with its own refusal
(`concurrency`, `session-running` or, once the session is gone,
`job-entry-gone`). The confirmation names the session by its rail name, which
another session can share; it's shown on the session's own page and the
request carries that page's id, so a shared name can't redirect it.

The strace placeholder accepts any one argument that doesn't start with
`-`, `+` included, because it guards the shape rather than the type; the
`SessionID` type is narrower and is what the static check pins.

**What bunki runs.** One more niwa command shape, fixed, with the value and
folder pinned to their validated types by readonlycheck, the value refused
when it starts with `-` by the strace allow-list, and the exact arguments and
folder held by the call check, each with planted violations. bunki-core
itself writes nothing new; the sentinel still fails on any write outside the
data directory and checks that directory's contents after the scripted
removal. A run is limited to five minutes, one per session, and shutdown
cancels it and kills niwa's process group within `ShutdownLimit`, with
`SIGKILL` as every niwa run is ended today. A kill can come after niwa's
checks passed and while it is deleting. niwa runs every check (the running
session, the process listings, the unpushed-work scan) before it removes
anything, so what a killed run leaves half-deleted is an instance niwa had
already found free of unpushed work. Running the removal again either
finishes it or gets niwa's refusal saying what stops it, which the page
shows. A graceful stop first would
add a step niwa doesn't document handling, inside a 3-second limit. On Linux
the parent-death signal also ends niwa if the core dies; on macOS a
hard-killed core can leave niwa finishing a removal, whose result the next
listing shows.

**What bunki reads and shows.** niwa's answer is capped in size, read by
schema name, and its reason word must match the reason pattern; `detail` is
cut at 4 KiB and shown as text, never as HTML, under the page's existing
content policy. The detail may name a folder or branch; it goes only to the
credentialed page, as retask's detail does. The gone mark comes from a field the
listing already carries, so it exposes nothing new.

### Residual risks

- A credential holder can remove any session niwa's checks allow, from one
  confirmed click.
- bunki trusts the installed niwa's `cleanup` to keep its refusals. A niwa
  that dropped its unpushed-work check would remove such a session. The
  minimum stays 0.49.0, whose behaviour this design records; bunki accepts
  newer releases without checking their `cleanup` again.
- A removal cut off by the five-minute limit or by shutdown may have
  partly run, deleting part of an instance niwa had already cleared. bunki
  says it can't tell; running the removal again, from bunki or niwa,
  finishes it or says what stops it.

## Consequences

### Positive

- A gone session reads as gone from the first listing after Claude Code
  drops it, across restarts, with no remembered state.
- No niwa run is spent on a session bunki already knows can't take a
  message, and its held message comes back on the held loop's next pass
  instead of retrying.
- A person can clear a finished session from bunki without a terminal, and
  niwa's own checks still stand between the click and lost work.
- The new shape is held more tightly than any existing niwa shape: its value
  and working folder are pinned to validated types.

### Negative

- Two drawings share the `m-gone` symbol: a gone mark and a refused session
  look alike, and the mark test has to allow that one pair.
- A removal can take minutes with only "Removing the session…" to show, and
  one niwa doesn't finish in five minutes reads as can't-tell.
- readonlycheck now has two rule sets for niwa, the old prefixes and the new
  exact shapes, and the seven old shapes keep the looser one. An unkeyed
  invocation literal still skips the prefix shapes' checks.
- The removal depends on the listing's `workspace_root` being the root niwa
  finds from that folder; if the two disagree, niwa refuses and the person
  can't remove the session from bunki.

### Mitigations

- The refused drawing and the gone mark mean the same fact, so sharing a
  symbol is deliberate; the test allows that pair only.
- The unreadable answer starts a list read and offers the removal again
  while the session is listed, and niwa's own state settles a cut-off run.
- Bringing the seven old shapes under exact rules, and closing the unkeyed
  literal gap, is a separate change to readonlycheck; this design doesn't
  depend on it.
- niwa's refusal sentence and detail say which check failed, so a person can
  remove the session with niwa directly.
