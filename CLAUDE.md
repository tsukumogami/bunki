# bunki

bunki is a desktop app for starting agent tasks and following each one through. It
builds on koto (workflow engine), shirabe (workflow skills) and niwa (workspace
manager), all in the tsukumogami org.

## Repo Visibility: Public

## Default Scope: Tactical

## State

bunki has two parts. `core/` is bunki-core, a Go program (standard library only,
module at the repository root) that serves a page on 127.0.0.1: it lists
tasks by running `niwa sessions --json`, starts a task with `niwa dispatch --detach
--json --interactive --keep-alive=false --permission-mode default --environment -
[--name n] [--skill s] -- <prompt>` from the chosen workspace folder, its
environment document on stdin naming the search path and, in `plugin_dirs`,
`<data dir>/plugin` (the workspaces come from `niwa workspace
list --json`, the run-as list from the harness's installed-plugins record, read in
`core/internal/skills`; each workspace row says, as `skills`, whether its
sessions load shirabe, read by `skills.Enabled` from `enabledPlugins` in the
harness's `settings.json` and the workspace root's `.claude/settings.json` and
`.claude/settings.local.json`, where niwa writes a workspace config's `[claude]
plugins`, and from that `plugins` line itself in the root's
`.niwa/workspace.toml` (an array on one line or several under `[claude]`, read
in `core/internal/skills/config.go`), since niwa writes the root's settings only
when it makes or applies the workspace; a workspace made from the page names
shirabe only when the make form's skills box asked for it, and where none is
named the form offers only a plain request and a skill start is refused as
`skill-unavailable` before niwa is asked; each `GET /api/run-as` option says,
as `opensPullRequest`, whether a session of that kind ends by opening a pull
request, from bunki's own list, `pullRequestKinds` in
`core/internal/skills/skills.go`, which is raised by hand together with the
shirabe tag CI's `core` job checks it against), sends a message to a task with
`niwa retask --json [--interrupt] -- <target> <text>`, holds a message for a
task's turn end in `core/internal/held` (one owner-only file per task under
`<data dir>/held/`, written through `appdata`, delivered by a loop that ticks
every second and computes the task's mark through the same `marks.Marker` the
task list uses; an attempt bunki can't read the answer to, or one a crash cut
short, hands the text back rather than retrying; so does a message niwa has
refused as `busy` for a minute (`held.BusyTurnEnded`) while every attempt
was made with the mark reading `your_turn` or `not_running`, returned with
bunki's reason `busy-at-turn-end` and niwa's detail, since niwa can read a
session busy from a stale harness record after its turn ends, and a `busy`
while the mark reads anything else starts that minute again), makes a workspace when the
person asks, with `niwa workspace make --json --repo <line> [--repo <line> ...]
<name> <folder>` run from the folder's parent (a repository typed as
`host/owner/repo`, the host a dotted one, goes to niwa with `https://` ahead of
it, unless the parent holds something named like the host), and retries a repository a make
didn't clone with `niwa workspace retry --json <name> <repo>` run from the
workspace's folder (`core/internal/makes`: one make or retry at a time, niwa's
progress lines read as they arrive into the state `GET /api/makes` serves, and
an owner-only record under `<data dir>/makes/`, read back at start, kept until
every repository is cloned or the person dismisses it, and removed at once when
niwa refuses the make; a make is ended after 60 minutes and a retry after 30,
and reads as unreadable; a record found still running at start, or a run bunki
ends because it is quitting, reads as cut off; either way niwa's process group
gets SIGTERM, then SIGKILL 2 seconds later or once niwa's output ends, both
sent before bunki-core reaps niwa, so the group's number can't be another's yet
(`endGroup` in `core/internal/niwarun/make.go`); at most 100 records are read, any that
doesn't parse shown by its file name with dismiss only), and shows a task's conversation from the
agent's own record: every prompt (a slash command a person ran, a skill start
among them, as `/<name> <args>` rather than the harness's command tags, and a
message sent with `niwa retask` without what niwa puts ahead of it, but for one
from a niwa older than v0.67.0 with nothing declined and no worktree note, which
still shows niwa's notice that the session's authority changed (v0.58.0 and
later) and its authority block (v0.58.3 and later)), one line
per burst of tool calls (two or more where a permission request's line
stands beside its call), every text
the agent writes (item kind `message` for text something else in the same turn
follows, `closing` for the turn's last text), and the harness's "Unknown command: /<command>" line (item kind
`unknown_command`, which the page shows as a notice that nothing ran: a session
started with a command its workspace doesn't have records nothing else). It
sends a window of that conversation, not the whole record: the latest 40 items
(`pagedata.DefaultWindow`, `limit` up to 500), found by reading the record
backward from its end (`fsread.LinesBack`) to a line a window can start at
(offset 0, a prompt, an unknown command line, or an assistant line whose first
block that makes an item is text), plus a forward read from the start only to
the first prompt, for the session check and the request flag. The answer's
`start`, `end` and `earlier` name the window; the page polls with
`?from=<start>`, which answers from there to the end so new items append
(bunki-core keeps the reader where the last poll of that window stopped, at
most 32 windows, and reads on from there; a record that was replaced or got
shorter is read again from the window's start), and
its "Earlier messages" control, at the old end of the items, under them,
asks `?before=<earliest start>` for the window before; a cursor that isn't a
window start of the record gets the latest window, which the page takes in
place of what it holds. Permission lines go into the window whose time range
holds them. At start it runs `niwa sessions --json bunki-version-probe`
from `/`: a `usage` refusal means niwa is older than v0.49.0, and the page then
offers no start, as it does when niwa isn't on the search path or gives no
answer in 10 seconds. `niwarun.Versions` keeps that reading and takes it
again, with no restart, when the page asks for the workspaces, the makes, a
start, a make or a retry and the reading isn't ready, the niwa found on the search path is
another file (what a link leads to, its size and its time, an older time
counting too), or the workspace listing the page or a start asks for couldn't be read or a
start was refused as `usage` since (a make or a retry refused so, or the listing
read for a make's default folder, doesn't count: the page's next listing or
start shows the same fault). While niwa is ready, its file stays and those calls succeed,
it runs no probe, and none runs on a timer. A niwa gone from the search path
reads missing at once, with no run. One probe runs at a time, and whoever asks
meanwhile waits for it; within 2 seconds of its end (`ProbeGap`), or three
times as long as it took while the file is the same, an ask gets the last
answer at once. A new reading never repeats a start, a make or a retry. The
page asks when it loads, after a setup check, a finished make or a start refused
over the setup, and, while its last answer was `missing`, `too-old`,
`unreadable` or a failed read, once each time the new-session form is opened
(`ui/src/NewTask.tsx`, never on a timer), keeping the old answer drawn until a
good one replaces it, with "Checking again..." under it while that read runs;
`ui/test/reopen.test.tsx` covers it. With a niwa that has no session listing, it reads niwa's
session record files under each `--workspace-root` instead; that fallback lives in
`core/internal/tasks/records` so it can be deleted on its own. The record reader in
`core/internal/transcript` opens only that one file, and only when it's a regular
file, not a symlink, under the harness's `projects/` directory. A task is
named by the `current_name` niwa v0.57.0 and later report for a session a
person renamed after dispatch, when it passes niwa's display-text checks again
and holds at most 128 characters, and by its `session_name` otherwise
(`tasks.Shape`); the entry carries that `current_name` too, and a message
still goes to the session id, never to a name. Each listed
task carries a mark (`working`, `waiting`, `your_turn`, `not_running`,
`gone` or `unknown`) from `core/internal/marks`, which reads the harness's
per-process status records, `<harness home>/sessions/<pid>.json`, keeping only
`sessionId`, `status`, `waitingFor` and `statusUpdatedAt`, together with
niwa's `exists` answer and the kind of the transcript's last turn-bearing line
(read backward from the record's end, with the session check reading forward
only to its first user or assistant line); any read it can't trust gives
`unknown`, never `working`. An `idle` record reads `your_turn` once the
transcript's last turn-bearing line ends the turn or the process has been idle
3 seconds, counted from the record's `statusUpdatedAt` (or from when
bunki-core first saw it idle, when that time is missing or later than now), so
the first list read after a cold start marks it as later reads do. An `idle`
record reads `working` instead while the session's job state,
`<harness home>/jobs/<short id>/state.json` (the record niwa reads to decide
whether a session is busy, at most 256 KiB, its `sessionId` matching), reads
`tempo` `active` or lists work in flight other than an armed self-wake
(`session_cron`), counted as niwa's `jobActivityFromState` counts it, and
nothing in it waits on a person (`state` or `tempo` `blocked`, a `block` or `needs`): Your
turn means the session finished what it was doing. This follows niwa's busy
rule, and is a guard: Claude Code's process record already reads `busy` while a
background subagent runs and `shell` while a background shell or Monitor runs.
The job state's `state:
working` alone never counts, since it sticks after the turn ends (niwa#1136);
once `niwa sessions --json` reports niwa's own activity reading
(tsukumogami/niwa#1528), the mark should follow that instead. A session
with no process record
reads `gone` when niwa's `exists` is `no` and `not_running` when it's `yes`;
a live record wins over `exists`, and a reading with a stray record gives
`unknown`. The rail draws `gone` as Session gone, sorted after its live
siblings, and keeps it out of the band and the home view. A gone session
can't be messaged: the messages route answers `refused` with bunki's own
reason `session-gone` in every mode, hold included, without running niwa;
the held loop hands a waiting message for it back as `returned` with that
reason, also without niwa; its held message is listed under
`held_elsewhere`, not on its entry; and its conversation shows the
`cannot-message` paragraph where the message box would be, or, when the box
holds typed words, that sentence with the words still there to copy. A record whose `status` is `waiting`
gives `waiting`, and the entry's `wait` names its kind from `waitingFor`:
`permission prompt` is `permission`, `input needed` is `question`, and any
other string, an object or none is `dialog` (a number or a list is
`unknown`); `waitingFor` beside any other status is ignored. A task marked
`waiting` with kind `question`, and no other, carries `dialog_needs`
(left out when empty): the koto need identities tagged `[need <identity>]`
in its question dialog, which `transcript.DialogTags` reads from the
session's record, backward to its last assistant line that isn't a
sidechain's, from an `AskUserQuestion` call whose input is at most 64 KiB,
keeping the first 16 distinct ones that match koto's identity grammar
(`pagedata.NeedIdentityPattern`: the raiser's session id, a slash and a
12-digit decision id). Only the task list reads them
(`marks.Marker.ReadWithTags`); the held loop, a send's mark and the
conversation's notice use `Read`, which reads no record for them. A task whose
permission request bunki holds is `waiting` with kind `permission` and
`card: true` whatever its record says. A Waiting task with no card has a
hand-off notice in its conversation (`notice`: the kind, for a permission
request `not_held` when bunki doesn't hold it, `stood_too_long` when bunki
held it until the standing time ran out or `not_delivered` when the page's
answer didn't reach the hook, and `claude attach <id>`, the
niwa listing's `short_id` or else the session id, only when that id is 1 to
64 letters, digits and dashes starting with a letter or digit). The page
shows Waiting on you as the gold diamond with an exclamation mark knocked
out, a row of the mark table in `ui/src/Mark.tsx` that only that mark
draws, puts the session in the rail's band, whose count is the one count of
what waits on the person, shows the notice with a Copy control for the
command, and warns in the message box that sending now declines the wait,
offering "Send when the turn ends" (held, the default) or "Decline and
send" (the send mode `decline`), card or notice. "Decline and send" runs
`niwa retask --json -- <target> <text>` without `--interrupt`, which ends
the prompt the session is stopped on; so does an `interrupt` send to a task
bunki-core itself marks Waiting, and only "Interrupt and send" for a
Working task adds `--interrupt`. A choice not sent goes back to "Send when the
turn ends" when the task's mark changes, a lost connection's unknown
included, and the text stays. When a send
answers delivered and bunki
held a request for the task as it began, `permreq.Table.Decline` ends that
request as declined: its hook's connection is closed unanswered (the hook
exits 0 with no output), the card goes, its line reads `declined` (or, when
the harness ended the hook first, its `ended_in_session` line becomes
`declined`), and the answer carries `request_declined`, which the message
box's notice says. A refused (`busy` included, which still holds the
message) or unreadable send leaves the request and its card. The held loop
never delivers to a Waiting task, and a held request marks its task
Waiting, so a message held behind a card waits until the card is answered
and the mark leaves Waiting, then goes under the usual rules. Exactly one
signal leaves the window: the desktop app's notification that a need became
stopped-on, raised by the main process (see the desktop paragraph below).
The page never shows one: `ui/scripts/lint.mjs` fails on a desktop
notification, a sound or a badge in `ui/src` (`Notification`, `new Audio`,
`setBadgeCount`, `setAppBadge`, `dock.setBadge`, `dock.bounce`,
`flashFrame`, `setOverlayIcon`, `beep`), and
`desktop/test/notifications.test.mjs` holds `desktop/src` to an exact
allow-list: `Notification` only in `desktop/src/main/notifier.ts`, as one
import from electron, one `new Notification` of only title and body and one
`Notification.isSupported()`, and no sound, badge, flash or bounce; each
check has planted cases. A task niwa refused a message to with `unknown-target`,
`job-entry-gone`, `instance-gone` or `transcript-gone` (a send or a held
delivery) is listed with `can_message: false` and the reason's sentence; that
is kept in memory only, so the data directory still holds just `lock`,
`held/`, `makes/`, `plugin/` and `hook-path`, and `hook.sock` while
bunki-core runs (and `copy-id` and `sessions/` once bunki-core opens the
session manager, below). The page then shows that reason in place of the task's
mark (Instance gone, say), in the list and the conversation header, since
the harness process may still read idle and the mark alone would say Your
turn. `POST /api/tasks/{id}/remove` (`core/internal/api/remove.go`) removes a
listed session: its body is empty or `{}`, at most 64 bytes (anything else is
400), an unlisted id is 404, and the session id and workspace root come from
the listed task only, as a `niwarun.SessionID` and `Folder` (one that doesn't
validate answers `unreadable` without running niwa). It runs `niwa cleanup
--json -- <session-id>` from the workspace root through `Remover`, counted in
the same runs as a send, so shutdown cuts it off inside `ShutdownLimit`, and
niwarun stops it after `RemoveTimeout` (five minutes); both answer
`unreadable`. It answers `removed`, `refused` with niwa's reason, the
sentence from `refusal.RemoveSentence` and niwa's detail, or `unreadable`.
One removal per session runs at a time: a second answers `refused` with
bunki's own `removal-running`. When niwa answers, the task-list read in
flight is detached so the next list request reads niwa afresh, and on
`removed` the in-memory `can_message: false` entry for the task is dropped; a
held message for it is left alone and shows under `held_elsewhere` once the
session isn't listed. The page asks for it from the conversation header,
whose "Remove session" button every listed session has, gone ones included,
and none while the connection is lost (`ui/src/Conversation.tsx`). It opens
an in-page confirm (a `role="alertdialog"` naming the session as the rail
does, drawn over the conversation so that opening it moves nothing, but for a
scroll to its buttons when they're out of view; Cancel and Esc close it, send
nothing and give the focus back to the button), and confirming posts `{}`
once through `removeSession` in `ui/src/api.ts`, the dialog reading
"Removing the session…" and the button disabled until the answer. `removed`
goes home and reads the list at once; `refused` shows bunki-core's sentence
and niwa's detail under the header and leaves the session as it was;
`unreadable`, a request that doesn't reach bunki-core or an answer the page
can't read says bunki can't tell whether the session was removed and reads
the list; 401 and 403 take the credential path. `ui/test/remove.test.tsx`
covers each. For each workspace root the page asks about, `GET /api/lineage?root=`
runs `niwa lineage list --json` from that root and answers which listed task
dispatched which (`core/internal/lineage` joins niwa's entries to the listed
tasks: the latest entry per session, no link to or from a task that isn't
listed under the root, none for a session on a loop). Only a root some listed
task has is read, compared as the exact string; any other root gets 404. A
read niwa fails, a niwa without the command or no answer in 10 seconds
(`LineageTimeout`) gives `status: unreadable` with no links, never an error.
So does any absolute root while the session list itself can't be read
(`Unread` on `tasks.SourceResult`), without running niwa's lineage: a 404
there would say the root is gone when the read only failed. Requests for one root
share one niwa run, and at most 8 run at once (`LineageSlots` in
`core/internal/api/lineage.go`). The page (`ui/src/lineage.ts`) asks on its
5-second timer, once for each listed task's workspace root, and once as soon
as the list names a root it has no answer for, and draws a
task under the task that dispatched it, to any depth; with no ok answer every
task is a top-level row. Each workspace's top level is grouped by the role
niwa reports as `dispatch_role` (niwa#1173; the task entry carries it, a value
bunki doesn't know reading `none`): running directors with their trees, then
managers, then workers and sessions with role `none`, then every session that
is Not running in the same role order, then gone ones, newest first within
each (`byRole` in `ui/src/lineage.ts`). The role is read from nothing else.
Siblings, the flat run and the band aren't grouped, and with a niwa that
leaves the field out the tree is newest first as before. The band and the
home view hold, saying "Reading needs..." with no count and no entry,
until every listed root's lineage has answered once (`settled` in
`arrange`) and every top session has had a needs answer, so the first
count drawn is the one those reads leave. `GET /api/tasks/{id}/steps` answers the
`bunki.steps/v1` document of a listed task: the running root workflows koto
lists for its instance folder, each with its id, state and last activity,
latest first (`core/internal/steps`), `none` when there's nothing to show and
`unreadable` when the read fails, which the page's step line
(`ui/src/StepLine.tsx`, under the conversation header) shows as "The workflow
step can't be read." Each run may also carry `history`, every state koto
recorded it entering with koto's `entered_at`, oldest first and repeats
kept, as koto's `steps.entries` give them; it's written only when the row's
`steps` has `complete: true` and 1 to 1,000 entries, each state passing the
name check ids and states pass, each `entered_at` at most 40 bytes and an
RFC 3339 time, and the last entry's state the row's state. Otherwise it's
left out, which means the run's history can't be read; that costs only that
run's history, never the read. Under each run's line the step line shows an
open "Step history" fold listing every entry oldest first as "<state> entered
<time>", in a scrolling list of capped height, or, when the run has no
`history`, "The step history can't be read." and no list; a failed read, a
switch and a lost connection leave no list, and `ui/test/steps.test.tsx`
covers each. bunki-core reads it by running `koto session
list --steps --execution-dir <folder>` from that folder, through
`core/internal/kotorun`, and, only when that run exits 2 (koto 0.51.0 and
older refuse `--steps` so) or prints more than 1 MiB
(`kotorun.ErrAnswerTooLarge`), `koto session list --execution-dir <folder>`
under the same deadline and slot, whose runs then carry no history; any
other failure of either run is `unreadable`, koto's stderr is never read,
and nothing is remembered between reads. `kotorun` bounds each run by
`kotorun.Timeout` (3 seconds), within the one 3-second deadline of the
read, and kills koto's process group when it's cut short. koto runs on its local session backend
(`KOTO_SESSION_BACKEND=local`, and no other `KOTO_SESSION_` variable reaches it):
under `--execution-dir` koto leaves out every row only the cloud bucket holds,
so a folder's rows come from this host's session store whichever backend the
person uses, and the cloud backend's listing of the whole bucket, which koto
0.51.0 makes before a listing it hasn't made lately, takes far longer than
3 seconds. koto 0.51.0's answer also carries `excluded_remote_only`, which
the read ignores. A folder has at most one koto read at a
time: a request made while one runs waits for its answer. At most two reads
start koto at once (`StepSlots` in `core/internal/api/steps.go`); a read that
finds both taken answers 503 at once, while one that runs no koto (no folder,
or one that's missing) takes no slot. `GET /api/tasks/{id}/needs` answers the
`bunki.needs/v1` document of a listed task: the open needs waiting on the
person in the session tree under the task's koto anchor, `anchor-<harness
session id>`, built from the listed task's own session id, never from the
request (`core/internal/needs`). bunki-core reads it by running `koto
decisions open --person owner --at <anchor> --format v1` from `/`
(`kotorun.RootDir`), through `kotorun`'s `Needs`, under the same environment
rule, 3-second `Timeout` and process-group kill as the listings, with an
answer cap of 4 MiB (`kotorun.NeedsMaxAnswer`). An answer in shape is
`ok`, with the items whose `waiting_on` is `person:owner` and whose kind is
`open` or `carried`, in koto's order; `unread` is true when koto's unread
list isn't empty. One in shape with no `covered`, or a null one, comes from
a koto released before it read an anchor's whole family: it answers for the
anchor's own tree but leaves out the needs raised under the family's later
anchors (`anchor-<id>-s2` and on), so it's `ok` with its items checked as
any answer's are and `family_unread: true` (left out when false). A
`covered` that's there must be a list of strings. Exit 2 is `update_koto`:
the koto there refuses the read's flags and can't read the tree at all. Exit 1 refusing with `unknown_session` or `no_anchor` is `ok` with no
needs, as is a task with no harness session id, which runs no koto; a
listed task whose session id fails niwarun's check (`NewSessionID`) answers
`unreadable` without running koto. Exit 3, any other exit or refusal, the 3-second cut, an answer past the cap and an
answer out of shape are `unreadable`. Each need carries its identity, its
`need_kind` (a missing or unknown one reads `ask`), the question and each
choice's label and meaning passed through `shown.Show` as a permission
request's text is, its age in seconds, and `raised_by`: koto's name for the
raiser and, read back by `kotorun.AnchorSessions` beside `AnchorFor`, when that name is `anchor-<id>` or a later anchor of the same
family, `anchor-<id>-s<n>` with n of 2 or more and no leading zero, and just
one listed task has harness session id `<id>`, that task's id. A raiser is
never matched by a display name. An identity off koto's identity grammar
(`pagedata.NeedIdentityPattern`, which the schema's `identity` carries as
its pattern), or a raiser name holding any character `shown.Show` would
escape, or a newline or tab (`shown.Plain`, the same check the steps read
holds ids and states to), makes the answer `unreadable`. An anchor has at most one koto read at a
time, shared by every request made while it runs, and nothing is kept once
it's answered. At most two needs reads start koto at once (`NeedsSlots` in
`core/internal/api/needs.go`), counted apart from `StepSlots`, the two
routes each one `sharedReads` (`core/internal/api/shared.go`); a read that
finds both taken answers 503 at once. `GET /api/tasks/{id}/wait` answers
the `bunki.wait/v1` document of a listed task, what koto says a stopped
session waits for (`core/internal/waits`). Only a session bunki-core marks
Your turn or Waiting is read; any other answers `{"status":"not_stopped"}`
without koto. bunki-core runs `koto wait show --harness-session <id>
--format v1` from `/`, through `kotorun`'s `WaitByHarness`, with the
listing's environment rule, 3-second `Timeout`, kill and 1 MiB cap
(`kotorun.MaxAnswer`). `<id>` is a `kotorun.HarnessID`, made only by
`HarnessIDFor`, which keeps a session id only when it also passes koto's
token rule and starts with a letter or digit, so a niwa id holding a '.'
answers `unreadable` without koto. Exit 2 is `update_koto`; any other
non-zero exit, a run error and an answer out of shape (not an object, an
`error` member, `v` not 1, a reason koto doesn't write, `armed` not a
boolean, a wait or need out of shape) are `unreadable`; a wait in effect
whose `activity_hook` is `unseen` is `unconfirmed` (`seen` and `host`, which
koto v0.56.1 writes for a wait the host ends, are trusted alike); anything
else is `ok`,
with `armed`, `reason`, the wait (its `recorded_at`, `activity_hook`, items
and `ended_at`), the needs and koto's session name. Only `ok` carries more
than `status`. Every string from koto passes through `shown.Show`, and a
`session` item's names are matched to listed tasks as a need's raiser is.
A harness session has at most one koto read at a time, shared as the needs
route's are, and at most four wait reads start koto at once (`WaitSlots` in
`core/internal/api/waits.go`), counted apart from the steps and needs
slots. `GET /api/tasks/{top}/raisers/{name}/wait` (the pattern's variable is
still `{id}`, so an unlisted top is 404 as on every task route) answers the
same `bunki.wait/v1` document for a need's raiser, which may be a session no
task lists, read by its koto name: `koto wait show <name> --format v1` from
`/`, through `kotorun`'s `WaitByName`, with the same environment rule,
timeout, kill and cap, mapped by the same rules (`waits.RunByName` and
`waits.Run` share one mapping). `<name>` is a `kotorun.SessionName`, made
only by `NewSessionName`, which takes koto's session-name form
`^[a-zA-Z][a-zA-Z0-9._~-]*$` up to 256 bytes (`MaxSessionName`), so it
starts with a letter and can't read as a flag, and which only the needs
parse calls, on the `raised_by` koto wrote for a need it keeps; a raiser
off that form gets no name, so its needs get no stop mark rather than a
wrong one. The needs answer carries them as `needs.Answer.Raisers`, each
once in koto's order, never in the document. The raiser-name map
(`core/internal/api/raisers.go`) records, under the top's task id, each
raiser name an `ok` needs read of that top returned, with the time, before
the document is written; a needs read that isn't `ok` records nothing and
renews nothing. The route looks `{name}` up by equality under that top and
hands koto the stored `SessionName`, never the request's string; a name
not recorded for that top, named under another top only, or last named 20
seconds ago or more (`RaiserTTL`, over twice the page's longest needs cycle)
is 404 without koto, and the map drops
expired names on each record. There's no stopped check: a Working raiser
is read too. The read shares `waitReads`, its four slots and the 503 at
once, with the harness reads, single-flight keyed by top and name
(`raiserKey`, which can't collide with a harness id), so two tops' reads of
one name are two reads. `TestRaiser...` in `core/cmd/bunki-core` checks the
route against the fake koto, and `core/internal/api/raisers_test.go` the
map's expiry on an injected clock. `GET /api/tasks/{id}/mode` answers the `bunki.mode/v1` document,
whether koto counts a stopped session as interactive, which decides a stop
with nothing armed. Only a session bunki-core marks Your turn (stopped, no
harness hold) is read; any other answers `{"status":"not_asked"}` without
koto. bunki-core runs `koto session mode get <id>` from `/`, through
`kotorun`'s `Mode`, with the same `HarnessID`, environment rule, timeout,
kill and cap. `core/internal/waits.ReadMode` maps exit 0 with `v` 1 and
`interactive` true to `interactive` and with `interactive` false to
`not_interactive`; anything else, exit 2 from a koto without the command
included, is `unreadable`. One answer follows niwa instead: when `because`
is `no-record`, a session whose row in niwa's listing has the mode `auto`
reads `not_interactive` when niwa can tell that no person was active in it
in the last 900 seconds (`waits.PersonWindow`, koto's default window): its
activity is `none`, `beyond-read`, or a time outside the window (up to 60
seconds ahead is inside it). Any other activity, or none given, leaves it
`interactive`. A harness session has
at most one mode read at a time, shared the same way, and at most two start
koto at once (`ModeSlots` in `core/internal/api/mode.go`), counted apart
from every other route's slots. The page asks for it only for a session
whose wait answer is `ok` with nothing armed (`armed` false, or a wait
that's null or ended): interactive reads Your turn, "Turn ended"; not
interactive is the Unarmed fault, the danger triangle, with its reason's
line; unreadable or a failed read is can't tell. The task list,
conversation, lineage, steps, needs, wait and mode documents' schemas, `schema/bunki.task-list.v1.json`,
`schema/bunki.conversation.v1.json`, `schema/bunki.lineage.v1.json`,
`schema/bunki.steps.v1.json`, `schema/bunki.needs.v1.json`,
`schema/bunki.wait.v1.json` and `schema/bunki.mode.v1.json`, are
generated from the Go types by
`core/tools/schemagen`; rerun it after changing them.

A task's permission requests come to the page. At start bunki-core writes,
through `appdata`, the plugin every task it starts carries
(`<data dir>/plugin`: `.claude-plugin/plugin.json` and `hooks/hooks.json`, a
PermissionRequest hook for every tool with a 2,760-second timeout) and
`hook-path`, the path of the running executable, and listens on the unix
socket `<data dir>/hook.sock`. The hook's command reads `hook-path`, changes
to the data directory and runs `bunki-core hook`, always exiting 0.
`bunki-core hook` (`core/internal/hookclient`) dials `hook.sock`, sends the
session, tool and input, and prints the harness's allow or deny line once the
person answers; anything else, SIGTERM included, ends it with no output, so
the request stands in the task's own terminal. A toolkit question
(`AskUserQuestion`, `hookclient.QuestionTool`) raises the same hook but is
never a permission request, and never shows as a `card`. `permreq.Table`
(`core/internal/permreq/asked.go`) holds one per session, only while a page
that draws questions has the session's conversation open: a `GET
/api/tasks/{id}/conversation` with `?from=` and `questions=1`
(`drawsQuestions` in `core/internal/api/api.go`) in the last 15 seconds
(`ViewedFor`; the page adds `questions=1` to every read with `from`, and the
home view reads without `from` and draws no question, so it holds none). It
shows as the conversation document's `question`, beside the hand-off notice,
which the page leaves out while it can answer the question itself, and a newer
question of the session takes an older one's place. The page draws it as
`ui/src/QuestionCard.tsx`, in the conversation only, with the session's words
in one shaded block per question and bunki's outside them; words typed for a
question that goes away before they're sent, and the sentence that says a reply
failed, stay there until the person closes
them or leaves the conversation, what came of an answer or a Dismiss stays
until the next question, and while a question the page can answer
shows, the message box says to answer it in the card below, as it does for a
permission card, and that "Decline and send" turns it down. The question card
stands in the same guard as a permission card (`CardPlace`, below), so one that
comes or moves under the pointer doesn't take a click meant for what was there.
`POST /api/tasks/{id}/requests/{request}` with
`{"answer":"choose","picks":[{"question":0,"options":[1],"text":""}]}` answers it
(409 `not_chosen` when the picks aren't an answer, 400 for a typed text past
2,000 characters or a pick that names no `question`), and the hook then prints an allow whose `updatedInput` is
the question's own input with `answers` added. `{"answer":"deny"}` closes it.
Closing it, leaving the conversation and every other end send the hook
nothing: it exits 0 with no output, never a deny, and the question stands in
the session. A question no page has open, or one the page couldn't show, goes
back at once with no `question`, and the page shows only the hand-off notice.
Two show with `answer_in_session` set, which the page can't answer:
`for_record`, one meant for a koto decision record (`forRecord`: a
header of `#` and eleven hex digits or a `[need ` tag), whose hook is let go
at once, and `stood_too_long`, one held 2 minutes (`QuestionTime`, short until
it's measured that the session shows its own dialog while the hook waits). That
Claude Code takes the hook's answer comes from its documentation and isn't
measured, and whether it runs the hook when permission prompts are skipped is
neither documented nor measured;
`docs/designs/current/DESIGN-bunki-terminal-questions.md` says why each of
these is so. `core/internal/permreq` holds
one request per session, matched to a listed task by session id, and shows
it as the conversation document's `card`. The match (`Server.TaskForSession`
in `core/internal/api/changes.go`) looks in the last task-list read that gave
a list while it's at most `RecentList` old, and only when the session isn't
there, one started since, in one fresh read, so a request is held without
waiting for a whole niwa listing. The table counts every change to the set
it holds (`Table.Changes`: a request or a question held, and one ended however
it ends, answered, declined, replaced, dropped or closed by readings), and `GET
/api/changes` answers that count as `{"schema":"bunki.changes/v1","seq":N}`,
0 without a hook socket, reading nothing else. The page reads it every second
(`CHANGE_CHECK_MS` in `ui/src/App.tsx`, one read at a time, a short read
rather than one held open, since Chromium's six connections per host are
shared by every window) and, when it
moved, reads `GET /api/tasks?recent=1` once, after any refresh in flight:
that answers from the same recent read as the needs route, running no niwa
while it's that recent, with every mark read afresh, so a session the window
doesn't have open is marked Waiting on you about a second after it asks
rather than at the next 5-second refresh (bunki#121). Without `recent=1` the
task list always reads niwa, and a count that doesn't move reads no list.
`ui/test/changes.test.tsx` and `core/internal/api/changes_test.go` cover it.
The page's refresh sets how often niwa lists sessions (bunki#215): a request
that only looks a session up (its conversation, steps, wait, raiser's wait and
mode, the lineage, a presence word) and bunki-core's own loops take the read
in flight, else the last list while it's at most `RecentList` (10 s, twice the
refresh) old, else a new one (`lookupRead` in `core/internal/api/api.go`). A
message, a removal and a permission answer look their session up in the read
in flight or a new one. Once niwa answers a removal, `dropReads`
forgets the last list and detaches the read in flight, so the next list is
read after the change. Once niwa answers a start, or takes a message or gives
it an answer that can't be read, sent from the page or held and delivered later,
`markStale` detaches the read
in flight and has the next lookup start a new one, but keeps the last list for
the permission hook's match, `recent=1` and the needs reads, which only need
the session to be listed: a permission request raised just after either is
held and marked without waiting for a listing. Marks, waits and permission
requests are read afresh on every request, not taken from the list, but for
two things only niwa reports: a session with no process record reads `gone` or
`not_running` from the list's `exists`, and the mode route takes niwa's mode
and person activity from it. The
page's timer also waits, after a list read slower than about 3.3 seconds
ends, half as long as it took (`listRest` in `ui/src/App.tsx`), so slow
listings don't run back to back; the Refresh control, a start and a moved
change count don't wait, and a read that timed out sets no wait. `core/internal/api/pace_test.go` counts the fake niwa's listings
over the page's requests, and `ui/test/listrest.test.tsx` covers the timer.
The card's text is a Bash call's
command, after a "Runs outside the sandbox." line when the call sets
`dangerouslyDisableSandbox`; a `Write` call's file path, then its content; an
`Edit` call's file, a line saying so when it replaces every match, then the
replaced text and the new text (or the deleted text alone), and a
`NotebookEdit` call's notebook, cell, what happens to the cell and the new
source, each part under a label of bunki's; and any other call's input as
indented JSON. Every line of an edit's own text starts with `- ` or `+ `, and a
path, cell or cell type shows its line breaks as `\n`, so no line of the call's
starts as a label does; the page wraps a long line, though, and the piece that
goes on below has no marker (`core/internal/permreq/text.go`).
`core/internal/shown` owns the escaping and the cut, for the card and for a
need's question and choices alike: control, bidirectional, zero-width and
other invisible format characters show as escapes (`\u202e`), newlines and tabs excepted, and so do every
space separator but U+0020 (the no-break, fixed-width and ideographic
spaces, which look like a space but aren't one to a shell) and every
private-use character; a text past 2,000
characters is cut there, never inside an escape, with `shortened` set and
the whole escaped text in `full_text`; `touches_bunki` is set when the text
names the data directory as given, symlinks resolved, or under `~/`,
`$HOME/` or `${HOME}/`, matched against the text as it is and as a shell or
JSON reader would read it (JSON escapes decoded, quotes and backslash
escapes removed, doubled slashes collapsed, `.` and `..` segments
resolved, and a glob segment counting when it matches the directory's).
It's a hint: a path relative to a directory under the data directory,
another variable or a command substitution isn't followed. The page's
`PermissionCard` renders the text as text, says
"(shortened)" with "Show all", keeps Allow once off until the whole text
has been shown (Deny never waits), warns when the request touches bunki's
own files, and posts to `POST /api/tasks/{id}/requests/{request}`,
which answers 200 `{"applied":true}` or 409 `{"applied":false,"reason":...}`
with reason `ended`, `not_delivered` or `not_shown`: `ended` when the request isn't the
task's current one or a reading has marked it ended in the session,
`not_delivered` when the write to the hook failed, `not_shown` when an
allow for a shortened request doesn't carry `shown_sha256`, the SHA-256 in
lowercase hex of the text the card showed, equal to the whole text's
(`permreq.ShownDigest` of `full_text`). bunki-core holds that rule, not
only the page: a refused allow writes nothing to the hook, records no line
and leaves the request waiting, and the page then says the whole text has
to be shown first and shortens the card again. A deny needs no digest. The
digest shows the client held the whole text, which the conversation
document carries, not that a person read it: it stops a page bug or a
client that sends the shortened text, not a client written to get past it. The
`allowed` or `denied` line is recorded only once that write succeeds, so a
failed one records nothing and leaves the request standing in the session.
The harness doesn't end a hook whose request was answered in the session,
so the session's status record ends it: `marks.Marker` hands each reading,
per session, to `permreq.Table.Observe` through a function (the record's
own state, before a held request marks the task Waiting, so a held session
reading `busy` counts as out of `waiting`). Only readings started at
least a second (`ReadingGap` in `core/internal/permreq`) after `Card`
first handed the request out, and after the last reading that counted,
count; one inside that gap changes nothing, but a permission wait still
starts the count again whenever it comes. One reading out of `waiting`
marks the request ended in the session, and an answer to it is then
refused as ended, with nothing written to the hook and no line; two in a row with no permission
wait, an unreadable reading counting, close the card and the hook's
connection unanswered. A second connection for a held session is closed
unanswered unless the held request is marked ended; then it replaces it,
closing the old connection unanswered. A request that ends leaves one line
in its task's conversation (item kind `permission`: tool, shortened text,
`outcome` `allowed`, `denied`, `declined`, `ended_in_session` or, for a question,
`answered`, and time; three more outcomes, `refused` with a `reason`, `withdrawn`
and `dismissed`, are for the sessions bunki runs itself, below), placed
right after the call it was for, which splits the call's burst in two there
when more calls follow
(`placeLines` in `core/internal/api/requests.go`). The harness gives the hook no
call id, so the call is the one of the request's tool and whole input
(`transcript.InputDigest`) that was made and had no result yet when the request
was raised. When none or several fit, when an open call can't be compared (a
relative `file_path` or `notebook_path`, say), or when two requests fit one
call, the line goes after the item it follows. A request that isn't the main
conversation's own, a subagent's, or whose call isn't in the record yet or
comes before the window, could still be put beside an equal call that is
running at that moment. The lines are
kept per task in memory only and go when bunki-core stops. A request bunki holds 45 minutes is dropped
unanswered with no line, and so is every one when bunki-core stops; one
whose hook goes away is dropped with its line. In each of those
cases, and with no bunki-core running or another holding the data
directory's lock, the hook exits 0 with no output, so the request stands
in the session and the page shows the hand-off notice. `permreq.Table`
remembers, in memory only, the sessions whose request it dropped at the
standing time, until a reading sees the session's record out of `waiting`
or a new request for it is held; `marks.NoticeFor` asks it through a function,
so `marks` doesn't import `permreq`, and gives `stood_too_long` for those.
When `WritePlugin` or `ListenHook` fails, bunki-core says so once and runs
on, starting tasks without `plugin_dirs`; the task list's
`requests_in_terminal` is then true and the page says each task's
permission requests stay in its own terminal. A test build of bunki-core
(`go test -c`, run with `BUNKI_CORE_AS_CORE=1` or `BUNKI_CORE_AS_WRITER=1`)
reads `BUNKI_TEST_STANDING_SECONDS` to shorten the standing time;
`readonlycheck` fails any non-test file of the binary that names a
`BUNKI_TEST_` variable, so the release binary ignores it.
`TestEndToEndHandOff` runs that test build through a request standing too
long, a hook killed mid-hold, a quit mid-hold and no bunki-core running.
The hook's three times are ordered: bunki-core
holds a request 45 minutes (`StandingTime` in `core/internal/permreq`), the
hook waits 45 minutes 30 seconds (`StandingTime` in
`core/internal/hookclient`) and the harness gives it 2,760 seconds
(`HookTimeout` in `core/internal/appdata`, which `core/tools/fixture`
checks); change them together. A question's are shorter: bunki-core holds it 2
minutes and the hook waits 2 minutes 30 seconds (`QuestionTime` in the same two
packages); `core/cmd/bunki-core/timeouts_test.go` checks both orders. `ui/` is that page, written in TypeScript and React and
bundled with esbuild; bunki-core embeds the built page when built with the
`embedui` tag. `desktop/` is the Electron app that packages both. Before anything else, its
main process finds the toolkit (niwa, koto, shirabe and Claude Code) with
`desktop/src/main/toolkit.ts`: it reads the login shell's environment (bash,
zsh or sh only, killed after 5 seconds), builds PATH from it plus a fixed list
of install folders, and checks each tool's version against bunki's minimum.
It also checks for the shirabe plugin for Claude Code (`checkPlugin`), which
the shirabe program doesn't install: it reads the installed-plugins record
under the built environment's `CLAUDE_CONFIG_DIR`, or `~/.claude`, as
bunki-core does, and the plugin is there when some `shirabe@<marketplace>`
key has an entry with an absolute `installPath`, the entries
`core/internal/skills` chooses from; no record or none such is missing, and
a record it can't read or parse, or past 4 MiB, is unreadable.
That module doesn't import `electron`, so its tests run under plain Node. With
every tool and the plugin in order the app starts bunki-core from its resources with that
environment, `--data-dir` set to the `core` folder inside the app's own
folder (`app.getPath('userData')`), `--exit-with-stdin` and `--setup-on-stdin`,
holding the other end of that pipe so bunki-core never outlives the app (on Linux, Node's spawn
also hands bunki-core every descriptor Electron opened without close-on-exec,
so bunki-core's first act is to mark each descriptor above 2 close-on-exec,
`niwarun.KeepInheritedFromChildren`, and no niwa or koto it starts, the
observer niwa leaves running among them, holds the window's files or its
DevTools socket), and shows the page in
sandboxed windows, one per workspace, all on that one bunki-core. The first
window loads the exact link bunki-core prints, so the start code in its
fragment reaches the page; each window's workspace is the page's
`?workspace=<root>` query (`desktop/src/shared/windows.ts`, `ui/src/windowWorkspace.ts`).
On that same pipe the app writes the setup lines: one JSON document per line
(`bunki-setup/1`, built by `toSetupLine` in `desktop/src/shared/toolcheck.ts`)
saying what the app's setup check (`desktop/src/main/setup.ts`) found failing.
That check is the toolkit check and, when Claude Code passed, `claude auth
status` run with a session's environment and read by its exit status alone (0
signed in, 1 not, anything else or no answer in five seconds unknown). That
environment is `sessionEnv` in `setup.ts`, the names `niwarun.Env` keeps for
every niwa run (`PATH`, `HOME`, `USER`, `LOGNAME`, `TMPDIR`, `LANG`, the `LC_`
and `XDG_` variables, `CLAUDE_CONFIG_DIR`): change the two together. A line
names each failing item by one of six ids, `niwa`, `koto`, `shirabe`, `claude`,
`plugin` and `claude-sign-in`, in constant words only. bunki-core starts only
once the tools and the plugin pass, so the first line can hold only the
sign-in; a later check, which never stops a running bunki-core, can send any.
bunki-core reads the lines in `core/cmd/bunki-core/main.go`, drops any outside
the limits in `core/internal/api/setup.go`, waits up to five seconds for the
first before printing its link, carries the items as `setup` on `GET
/api/workspaces` and refuses `POST /api/tasks` with `setup-incomplete` while
one is `failing`; the page draws them in a band (`ui/src/SetupBand.tsx`) and
withholds the new-session control and form while one is failing. The sign-in
is never sent as failing: a signed-in person was once reported as signed out,
the cause hasn't been measured (a sign-in the command couldn't read is the
likely one), so a signed-out answer and one that couldn't be told are both
`unknown`, a notice worded as doubt that leaves New session and Make a
workspace in place and refuses no start. In the app
the band has a "Check again" button (none in a page without the bridge),
which reads "Checking..." until the page has the new answer and then says
beside it when the check was over and whether the answer is the same:
`recheck` has main run the check and write the new line, and the page then
reads `GET /api/workspaces` again, whose `setup` bunki-core reads last, after
niwa answers. The form stays mounted, so what was typed is there when the
last failing item clears. A window opened later than the first asks for one
check as its page opens (`checkOnOpen` in `ui/src/Start.tsx`). A bunki-core
keeps the search path it started with, so a tool that moved to a folder that
didn't exist then needs the app restarted.
Beside that check is the GitHub one, which isn't part of the setup and which
bunki-core knows nothing of. When a person picks a kind with
`opensPullRequest`, and again when they press Start on one, the form
(`ui/src/NewTask.tsx`) asks the app through `githubSignIn`, and main runs
`checkGithub` (`desktop/src/main/setup.ts`): `gh auth status --hostname
github.com --no-refresh`, without a shell, `gh` looked for on the PATH of the
latest setup check, and once more without `--no-refresh` when gh refuses that
flag. The answer is one word, by exit status alone: `gh-missing`, `signed-in`
(0), `not-signed-in` (1) or `unknown` (anything else, or no answer in five
seconds over both runs, when gh's process group is killed). gh gets PATH,
HOME, USER, LOGNAME, TMPDIR, LANG and the `LC_` and `XDG_` variables only
(`sessionEnv`'s names without `CLAUDE_CONFIG_DIR`), so a token in the app's
environment never makes it pass; its output is discarded, its error text read
up to 4 KiB for the refused flag and dropped. A `Rechecker` of its own shares
one run as the setup check's does. The notice (`ui/src/GithubNotice.tsx`)
gives the command to copy and only advises: with the notice for the same case
already showing, Start posts; a case that wasn't showing shows first, and the
next press starts. An unlisted kind, or a page without the bridge, asks
nothing. `ui/test/github.test.tsx` covers the form.
A window with no workspace, or one niwa's ready or empty answer no longer
lists, shows the chooser (`ui/src/Chooser.tsx`), saying so in the second case;
a failed read leaves the window on its workspace. A window lists only its
workspace's sessions, names it in the top bar, and presets the new-session
form to it; a session started in another workspace opens or brings forward
that workspace's window, and the start goes with it: the starting window goes
home, unless the person has left the form meanwhile, and leaves the start
under `bunki.started` in `localStorage` (the
workspace's root, the session and the time), and the window on that workspace
takes it when its page loads or on the storage event, removes it, and opens
the session with the Started notice, as a start from its own form does. A
stored start older than a minute (`STARTED_FOR_MS`), for another workspace or
malformed opens nothing. A window opened without the start code waits for
another window's credential in `localStorage`, which the windows share, checking every
500 milliseconds (`CREDENTIAL_WAIT_MS` in `ui/src/Start.tsx`), and a refused
credential is cleared only while it is still the stored one. Main keeps
`windows.json` in the app's own folder, owner-only and written through a
temporary file: `{version: 1, default, open}`, the workspace the person last
picked and the windows open (at most 20). Only a pick in a chooser sets
`default`; a window counts as open for 1.5 seconds after it closes
(`CLOSE_GRACE_MS`), so closing the last window and quitting keeps it, and a
quit keeps every window. The next start reopens each open window, or one on
`default`, or one chooser. The windows have no system title bar
(`titleBarStyle: 'hidden'` with the window controls overlay, 44 pixels in the
top bar's colours, `desktop/src/shared/titlebar.ts`; macOS keeps its traffic
lights, inset): the top bar is `-webkit-app-region: drag`, its buttons
`no-drag`, and its padding keeps clear of the controls through the
`titlebar-area-*` environment values. The controls follow the desktop's
button layout. One known gap: on GNOME on X11 a drag on the window's left
edge doesn't resize it, wherever the window sits, while the other edges and
the bottom-right corner do. Electron 45 does this with the window controls overlay: the
same window made with `frame: false` and no overlay resizes from its left
edge there, and with the overlay it resizes from every edge on GNOME on
Wayland and under openbox. Closing it means dropping the overlay and drawing
the window controls in the page, which bunki#102 tracks; the first version's walk weighs the gap, since Ubuntu's default session is Wayland. Otherwise it shows its bundled tool-check page,
`desktop/src/pages/tool-check`, naming the failing tools, and starts nothing;
a missing or unreadable plugin there gets a note with the install guides'
two user-scope `claude plugin` commands and "Then press Check again." Under
the table each failing tool has its fix as text to copy: niwa's, koto's and
shirabe's own install command (`INSTALL_COMMANDS` in
`desktop/src/shared/toolcheck.ts`, the text `docs/install/` gives, which
`npm test` compares) or Claude Code's install page, and a signed-out or
undetermined sign-in shows too, though it never opens the page by itself
(`needsToolCheck`). The page's "Check again" runs the check anew through a
preload of its own (`desktop/src/preload/setup.ts`, built to
`dist/setup-preload.js`, whose `window.bunki` is `recheck` alone): while
something still fails the page is redrawn from the new report, and once
nothing does the app starts bunki-core, opens its windows and closes this one.
Every check goes through one `Rechecker` (`desktop/src/main/setup.ts`), the
one at launch included: calls made while a check runs share it, and one within
2 seconds of its finish (`RECHECK_REUSE_MS`) gets its result and starts
nothing. Both "Check again" handlers in `main.ts` answer only the window's
top frame at the page main loaded (`asksFromPage`) and take no argument.
`desktop/src/main/core.ts` watches bunki-core: when it can't start, prints
nothing within 25 seconds (longer than its niwa version probe and its
`niwa workspace list`, 10 seconds each, which can run back to back before it
prints), finds port 7471 taken, or exits while its page
shows, the window shows the other bundled page, `desktop/src/pages/core-stopped`,
with its exit status and last error line, and nothing else starts. Only one
copy of the app runs: the single-instance lock is taken before the toolkit
check, and a second launch brings the focused window, else the first,
forward and exits. Each
page's words come from a pure function in `desktop/src/shared/` that `npm test`
covers. Each window stays on bunki-core's origin (`desktop/src/main/navigation.ts`,
also tested under plain Node): page content can't navigate it anywhere else,
an outside `http:` or `https:` link goes to the default browser, and a
`window.open` is always refused. Only a refused `window.open` of bunki-core's
exact origin, path `/`, no fragment and at most a `workspace` query
(`ownWindowAddress`) makes main open a window itself, with the same locks, or
bring forward the one already on that workspace; nothing at bunki-core's
origin goes to the browser. Every permission request and check is denied but one:
bunki-core's own page may write text to the clipboard
(`clipboard-sanitized-write`, `permissionGranted` in navigation.ts), which
the hand-off notice's Copy needs. A window showing bunki-core's page has a
sandboxed preload (`desktop/src/preload/`, built to `dist/preload.js`) that,
only on an `http:` page, exposes `window.bunki`: seven functions (`observe`,
`listed`, `onSelect`, `notificationsOff`, `onNotificationsOff`, `recheck`,
`githubSignIn`) and never the IPC, which `desktop/test/bridge.test.mjs` checks; that holds only while
every window is sandboxed, isolated and without Node, which
`desktop/test/webprefs.test.mjs` holds each `new BrowserWindow` in `src` to,
with planted cases. At the end of each
5-second wait cycle the page sends a snapshot of the needs its band drew
with a stop mark that can tell (`notifyBatch` in `ui/src/notify.ts`, each
with its read's time, raiser, title, body and the task a click selects), and
after each task list whose ids changed, those ids. Main takes a message only
from the main frame of a tracked window at bunki-core's origin, at most one
batch a second per window, and checks each field (a closed set, koto's
grammars, at most 200 needs, finite numbers), dropping a failing message
whole. Its rule, `NotifyState` in `desktop/src/shared/notify.ts` (pure,
tested under plain Node in `desktop/test/notify.test.mjs`, sharing
`testdata/notify/batches.json` with `ui/test/notifybatch.test.ts`), applies
observations in read order, ignores one older than 10 seconds, takes a
raiser's first observation as a baseline when bunki found it already there,
and otherwise notifies when a need becomes stopped-on: transitions within a
second make one notification naming the oldest (" and N more"), nothing
shows while a bunki window has the focus, at most one shows every 30
seconds, and title and body are stripped of control, invisible and markup
characters and cut at 100. A click brings forward the window that sent it
(else the one on that workspace, else a new one) and selects the session.
The first refusal turns notifications off until the app restarts, and the
band's last line then says "Notifications are off". On Linux the app
points its own XDG_DATA_HOME and XDG_CACHE_HOME inside its config folder, so
it starts `xdg-open` itself, detached, with the launcher's values put back
(`browserEnv` in navigation.ts); macOS uses `shell.openExternal`. Electron's
default menu, with Reload and Toggle Developer Tools, is replaced: Linux has
none, macOS only the app, Edit and Window menus. SIGTERM to the main process
(a logout, a shutdown, `kill`) quits the app as closing its last window
does: Electron's own handler for SIGTERM, SIGINT and SIGHUP calls the app's
quit, so `before-quit` and `will-quit` run, and the app adds no signal
handler of its own (Chromium's replaces Node's, so a `process.on` one never
runs); a second signal ends the app at once, and bunki-core then stops on
its closed standard input. When the app quits it closes
bunki-core's standard input and kills it only after 3.5 seconds
(`STOP_TIMEOUT_MS` in `desktop/src/main/core.ts`), longer than bunki-core's
own shutdown of at most 3 seconds (`ShutdownLimit` in
`core/internal/api/runs.go`). In that shutdown a task start or a send still
waiting on niwa (a send from the page, or a held message's delivery, whose
loop counts each retask in through `BeginRun`) gets 2 seconds (`RunGrace`,
beside it), whether the window closed or the app sent SIGTERM,
before bunki-core kills that niwa run's process group and waits up to half a
second for it (`KillWait` in `core/internal/niwarun/niwarun.go`), so no niwa
run outlives it; a send cut off that way is kept as a returned held message,
shown after the next start. The steps and needs reads in flight are cancelled and
waited for in the same shutdown: the cancel kills each koto's process group
and `kotorun` stops waiting for it soon after, well inside `ShutdownLimit`,
so no koto run outlives bunki-core either. The server's drain closes at
once every connection that hasn't sent a request yet, such as a spare one
Go's HTTP client dialed or a browser's preconnect (`unusedConns` in
`core/internal/api/conns.go`): net/http's Shutdown counts one as busy until
it's 5 seconds old, past `ShutdownLimit`, so a stop with one open used to
exit 1 (bunki#182). `TestStopUnusedConn` and `TestStopWhilePolling` in
`core/cmd/bunki-core/shutdown_test.go` cover it. The task-list and lineage reads,
which run niwa apart from the request that asked, end with the server's
context, and the shutdown waits for them too (`Server.WaitReads` in
`core/internal/api/niwareads.go`), beside the drain and under the same
`ShutdownLimit`: each ends within `KillWait` once its niwa's process group
is killed, so bunki-core never exits before that kill is sent, even with no
page request open (bunki#59; `TestEndToEndExitWithStdinEndsTheListingNiwa`
stops the built binary 40 times on one scheduler thread to check it). A bunki-core the app has to kill
runs none of that, so the kill (`killCore` in `desktop/src/main/core.ts`, used
at the stop, the start limit and a first line that isn't the address) first
stops bunki-core with SIGSTOP, lists with `ps` its children that lead their
own process group, each niwa and koto run, sends each group SIGKILL and
only then kills bunki-core; the list read is limited to 250 milliseconds
(`GROUP_READ_TIMEOUT_MS`), and one that fails kills bunki-core alone. The
four numbers and that read fit inside the 5 seconds the PRD gives a
quit to end every bunki process, with 1.25 seconds left for the app's own
exit, which `npm test` checks. Change the four numbers together, and
`stopTimeout` in `core/cmd/bunki-core/e2e_test.go` with them. The packaged
runtime's fuses (`electronFuses` in `electron-builder.yml`) turn off
`ELECTRON_RUN_AS_NODE`, `NODE_OPTIONS` and the `--inspect` arguments and load
the app only from its checked `app.asar`; `scripts/check-fuses.mjs` reads them
back for both package checks.

`docs/install/` holds one procedure per install route, each linked from the
README: `tsuku.md`, `deb.md`, `apt.md`, `homebrew.md`, `dmg.md` and
`install-script.md`. Each starts from the release, states the supported
systems and the toolkit minimums, lists every prompt in order and ends with
the upgrade, the removal and the folders the app keeps its files in. They
name the release file names, the toolkit minimums in `toolkit.ts`, the
messages `install.sh` prints, the apt commands in `packaging/apt/README.md`
and the folders the app keeps its files in, so change them when any of those
change. `tsuku.md`'s heading "The sandbox exception on Ubuntu" is linked from
the tsuku recipe's notice, so keep its wording. `docs/release/owner-setup.md`
is the owner's checklist for the apt repository, the Homebrew tap and the
first tag; it names every secret and variable the release workflow's `apt`
and `homebrew` jobs read, so add a name there when a job reads a new one.
`install.sh` repeats some things from elsewhere: the folders it searches for
the tools (in `read_search_dirs`) must stay the ones `buildPath` in
`toolkit.ts` searches, in its order, and the folders `--purge` removes must
stay the ones the app keeps its files in, which the Homebrew cask's `zap` also
lists. Change all of them together. Its `plugin_listed` judges the
installed-plugins record as `checkPlugin` does, and `tool_command` and
`plugin_command` print `INSTALL_COMMANDS` and `PLUGIN_COMMANDS`; `npm test`
holds those three and the search folders to the app's. The minimums aren't repeated: `install.sh`
reads them from the package's `toolkit-minimums`, which `npm run build` writes
from `toolkit.ts`. The table under "What the script changes" in
`install-script.md` names every file and folder the tools' installers and
Claude Code may change, and the CI jobs `install-route` and `install-route-macos`
fail on a changed one it doesn't name.

The README is the newcomer's path: the release it describes, what to have
first, one install command per system, what that changes, and a first task.
`docs/bunki-core.md` holds the longer account of bunki-core and the run from
a clone. Four checks read the README. `scripts/check-readme-version.sh
<version>` holds the version against the first link ending
`/releases/tag/v<version>` under its "Status" heading (the rule is under
Releases).
`packaging/test-install.sh`, before its cases, takes the first bash block
under "### Ubuntu" and "### macOS", which must be the command the cases stand
for, and the table under "### What the install changes", which must hold the
paths of `install-script.md`'s table plus `/opt/bunki` and
`~/Applications/bunki.app`; with `--real-installers` a changed file must be in
both tables. `ui/test/readme.test.ts` hands the workspace name and repository
address printed under "Start your first task" to the make form's
`checkFields`, and holds the controls named there to the page's own words.
`ui/test/readmesteps.test.ts` follows the numbered steps after "Then, on both:"
in the page, from the chooser with no workspace to the started session, and
fails with any acting step left out but the one choosing Plain request, which
the form starts on. It reads a step as "In **field**, type `text`", "In
**field**, choose **option**" or "press **button**", so keep to those forms.
`ui/test/installguides.test.ts` holds the quoted texts and bold buttons in each
guide's "Open bunki" part, and the question `desktop/test/app-walks.md` expects
at J1a, to the app's constants; `install-script.md` has no such part, and the
test says so by name.
Each fails when it finds nothing to read, so change a heading and its check
together. The install script is the recommended route; the other guides say
so, and that their route leaves the tools and the plugin to the reader.

`core/internal/sessions` is the session manager: it starts, stops, resumes and
ends sessions whose process bunki holds itself, and reads them back after a
restart. bunki-core doesn't open it yet, so nothing on the page comes from it.
It starts no program: niwa's side is `hostlib.Library`
(`core/internal/hostlib`), an interface with only a fake so far
(`core/internal/hostlib/hostlibtest`), and a session's process is the
`Processes` interface in `sessions.go`. A session is named by its session id,
which bunki picks new for each start, in the manager's methods and its log's
file name (`SessionID.Valid` first). A start checks the tools and niwa's
admission, then calls Prepare, logs `prepared`, calls Register and
ComposeLaunch (`manager.register`, the one place that knows that order), and
logs `registered`. The `prepared` line holds the folder and the first message:
it comes before Register so that a crash can't leave a session niwa holds and
bunki doesn't know, and niwa keeps the first message nowhere. Every start, a
resume's too, then goes through `manager.run`: log `starting`, start the
process, log `started` (or `resumed`) with its process id and start time, wait
for the library's `ConfirmHooks` (up to 30 seconds), and only then send the
first message between a `sending` and a `sent` line. A failure there ends the
process and leaves the session stopped and resumable. Until that message has
gone, any other or an interrupt is refused as `still-starting`, and a stop, a
quit or the process's exit ends the wait, or the send, at once. The log alone
says whether the first message went: with neither line a resume sends it,
whether or not niwa refuses `NotStarted` as `session-started`; with `sent` it
never goes again; with `sending` alone nobody can tell, so it isn't sent and
the session says so (`FirstMessageUnsure`) until the person's next message.
Before Prepare and before ComposeResume the manager refuses, rather than
strips, an environment that holds a `BUNKI_` variable, which it names, or the
API's credential, and never prints a value; `hostlib.Hidden` keeps an
environment and a program's arguments out of anything printed. Stop, resume and
end take the library's lock on the instance and refuse when it's held, but for
a stop during a resume's wait or first send, since that resume holds it. The
manager's records are two, both through `appdata`: `<data dir>/copy-id`, 32 hex
digits written once and never replaced (`Dir.CopyID`), which niwa's holds name,
and `<data dir>/sessions/<session id>.jsonl`, one append-only log per session
(`Dir.AppendLine`), whose lines are those above and `stopped` with a reason,
`ended`, `acted` with the act's name, `removed`, and `request` for each
permission request or question that has ended (its id, tool, outcome, reason and time). A log
holds no later message, environment, argument, error text or anything a request
asked for. The requests are held by `permreq.Hosted` (`Config.Requests`), under
the session's dispatch id: the manager gives each process its `Answerer`, hands
the `request` lines back with `Restore` at open, and calls `Forget` at a dismiss.
An interrupt, a stop, an end and a quit call `Refuse` before they touch the
process, since one that has gone can't be told why; a stop and an end share one
reason. A quit waits at most 100 milliseconds (`quitRefuses`) for that before it
ends the process, and for the lines before it returns. `Refuse` waits for the
lines, which take the session's lock, so it's never called with that lock held.
At open the manager joins the
logs with niwa's holds and ends every process an earlier bunki left (both, when
niwa and the log name different ones), which nothing can talk to any more: a
session the log has as started or starting reads stopped, `app ended`, unless a
process of its may be alive that the manager couldn't confirm and so didn't
end, which is then the reason, since a resume and an end are refused while it
may live, each trying once more to end it; one with no hold has the process its
log names ended, then reads removed until it's dismissed, which deletes the log
(a log that stops at `starting` or can't be read names no process, so one may
still live), but for one whose log stops at `prepared`, which niwa never held
and which is dropped; a hold with no log reads stopped, and says bunki has no
log for it; a log that can't be read, or is past 8 MiB, reads stopped and says
so, and can't be ended; an ended one reads finished. A library that can't list
holds refuses `OwnHolds` as `holds-not-listed`: the logs alone then say what
there is, nothing new is taken for removed, so only a session whose log already
says `removed` can be dismissed, and the process a log names is ended before a
resume, which is refused when that can't be confirmed or when the log stops at
`starting` with no process id. niwa composes a resume while a process lives, so
this check is all that keeps two off one conversation. Every 4 seconds the
manager reads the holds again, and a session whose hold is gone has its process
ended before it reads removed, within ten seconds. Its tests start no process
(`TestKilledAfterEachStep` ends a manager after each step of a start and opens
another, with holds listed and not).

`permreq.Hosted` (`core/internal/permreq/hosted.go`) holds the permission requests
and the questions of the sessions bunki runs itself, as `permreq.Table` holds the
permission requests of the sessions niwa runs. Only the session manager uses it,
so nothing on the page comes from it yet. `Answerer` gives the function a process's
requests go to. Refused at once, each in words of its own, are a call a card
couldn't show (no tool name, an input that isn't an object, two keys that differ
only in case), a question the page couldn't (`readQuestions` in `question.go`) and
one past 50 held requests. A question is held under the limits below as a
permission request is, but shows as the conversation document's `question`
(`Hosted.Question`), never as a `card`. `Hosted.AnswerQuestion` takes the places
of the options picked, or a typed text, and turns them into the agent's own
words; a question the person skipped is left out of the answers. A deny through
`ApplyAnswer` closes a question (`dismissed`), and an allow gives `not_chosen`,
since it holds no answer. `docs/designs/current/DESIGN-bunki-held-questions.md`
says why. A
request whose conversation isn't open has no card, and is refused after 3 seconds
unless it opens. One that has been open stays answerable for 60 seconds after the
person leaves the conversation, and for 10 minutes in all. `Viewed` keeps the one
conversation each workspace has open. The limits go by the time of day, which each
held request reads again every second, and whatever shows, answers or refuses one
reads first, so one that passed while the machine slept can't be answered. Whatever ends a request first claims it under the
holder's lock; its line is written, and the click answered, only once `child`
says whether the reply was still wanted. `Refuse` refuses every open request and
returns when each reply is queued and each line written; the caller then ends or
interrupts the process. A line (`Line`) holds none of the call's text, and no
answer. Both holders build a card's text with `cardFor`. Only
`Hosted.ApplyAnswer` and `Hosted.AnswerQuestion` may set `ByPerson` (rule
`by-person`).

bunki-core writes files only under its `--data-dir`, with one exception:
`core/internal/wstrust` appends one `[claude]` block to the
`.niwa/workspace.toml` of a workspace a make just made, when the make form
asked for it and the file has no claude setting yet, through an `os.Root` at
that folder; it refuses a symlinked or missing config and never creates one.
The block holds `trust_instances = true` when the trust box (ticked by
default, `trust` in `POST /api/makes`) asked, and `plugins = ["<key>"]` when
the skills box (ticked by default and shown only while shirabe is installed,
`skills` in the request) asked, `<key>` being the record key of the shirabe
install the Run as list reads (`skills.Key`, normally `shirabe@shirabe`),
held by `wstrust.NewPlugin` to `shirabe@` and a marketplace name of letters,
digits, `.`, `_` and `-`. No `marketplaces` line is written, so niwa
installs the plugin from the marketplace Claude Code already has, at the
version registered there. A make's `last` then carries `trust` and `plugin`
(`added`, `present` or `failed`, each only when asked; `plugin` is `failed`
too when no shirabe is installed) and their sentences, which the page shows
and a kept record keeps across retries. Without `trust_instances` niwa's
dispatch is refused by Claude Code with "Workspace not trusted"; niwa
removes the instance it made, and bunki answers only once niwa has exited.
Without the plugin a session started as a skill there records only
"Unknown command". bunki-core opens no outbound
connection but the hook's dial of `hook.sock`, and runs no program but niwa
and koto, both found on the absolute entries of its PATH that exist as
directories (niwa refuses a search path holding any other). koto runs in nine
shapes only, `koto session list --steps --execution-dir <folder>` and `koto
session list --execution-dir <folder>`, each run from that folder, and `koto
decisions open --person owner --at <anchor> --format v1`, `koto wait show
--harness-session <id> --format v1`, `koto wait show <name> --format v1`,
`koto session mode get <id>`, the presence lease's take and release, `koto
session mode lease <session-id> --holder <holder> --for 120` and the same
with `--release` in place of `--for 120`, and the auto launch, `koto session
mode launch <session-id> --mode auto --by person --at <time> --label
dispatch`, which nothing calls yet, each run from `/`, with
niwa's environment plus `KOTO_SESSION_BACKEND=local` and no other
`KOTO_SESSION_` variable. One more package may start a program:
`core/internal/child`, which starts, feeds, interrupts and ends one Claude
Code process for a session. Nothing calls it yet, so bunki-core runs no
claude. It runs the `claude` its launch names (`child.Program`), never one
from bunki-core's own PATH, in one shape, `claude -p --input-format
stream-json --output-format stream-json --verbose --permission-prompt-tool
stdio` and then the launch's own arguments (`child.Args`), which must name the
session id once and carry no flag the package sets itself. `Start` refuses a
launch holding this start's API credential or naming a plugin folder that is,
or is inside, bunki's own, and it sends no message: the caller checks the
session and then calls `Send`. An exit's reason is a failed turn's error only
when the process exits by itself within 2 seconds of it (`failureLasts`) with
nothing said in between. Everything that decides which program runs, and with
which arguments, is in `core/internal/child/command.go`, whose exact source
`readonlycheck` holds. Every message of the stream protocol is in
`core/internal/child/protocol.go`, whose header lists the flags and messages not
yet confirmed against a real Claude Code. `End` closes the input, waits 2 seconds
(`Grace`), sends the process group SIGTERM, waits 2 more and sends SIGKILL;
`EndNow`, and `EndAll` for a quit, start from SIGTERM so they fit
`ShutdownLimit`, which `core/internal/child/limits_test.go` checks. The input
closes behind the replies already queued, and the ladder never waits for them: its
next step closes it at once. A request still open then is over. An `Answer` allows
a call only when it says a person gave it (`ByPerson`) and leaves the input as it
was; any other allow goes out as a deny. A question's allow needs `Answers` too,
each to a question it asks, which `child` puts in the call's own input in place
of any `answers`, `annotations` or `response` the agent wrote there; an allow of
anything else with `Answers` goes out as a deny. Every reply carries a label,
`user_temporary` for a person's allow, `user_reject` for a person's deny and
`config` for bunki's own refusal, `child.Deny`'s included, set in `answerLine`
alone. `Answer.Handed` is called once and says whether the request was still open
when its reply was queued; the request's context ends with `ErrWithdrawn` or
`ErrExited` as its cause. A line that can't be read is dropped, but one with
`control_request` anywhere in it, cut across writes or past the length limit
included, ends the session, as a request with no id does: nobody could answer it.
The exit's reason is then `ReasonUnreadable`. `EndOrphan`
ends a process left by a bunki-core that was killed, and rechecks its user,
program, session id and start time before each signal; another start time means
the process is gone, and a missing one leaves it alone, unconfirmed. `Process`
gives the id and start time to keep for it. Its tests run
`core/tools/fakeclaude`, never a real Claude Code; only a test file may
replace the program. That's enforced, not just stated.
`.golangci.yml` bans write calls, network clients and process starts (only
`core/internal/fsread` may open files to read, only `core/internal/appdata` may
write, and only under the data directory, `core/internal/wstrust` aside, only `core/internal/hookclient` may
dial, only `core/internal/niwarun` may
run niwa, only `core/internal/kotorun` may run koto and only
`core/internal/child` may run claude), `core/tools/readonlycheck` checks the whole dependency graph of the
binary the same way and holds niwa's arguments to constants and validated
values and koto's to nine exact shapes, the lease's take and release and
the auto launch among them, each built from a `niwarun.SessionID` and a
`kotorun.Holder` or `kotorun.LaunchTime` with `dir:` `RootDir`: the two listings, each ending in
one unchanged `Dir` parameter's `Arg()` with `dir:` that same parameter's
`Arg()` (a planted `--steps` after the folder, `--steps=` value, added flag,
`Anchor`'s `Arg()` as the folder or other run folder fails it), and the
needs read, `decisions open --person owner --at`, one unchanged `Anchor`
parameter's `Arg()` and `--format v1`, with `dir:` the constant `RootDir`,
`/` (a planted added flag, changed word, unvalidated `--at` value, other run
folder or added `KOTO_SESSION_` variable fails it), and the wait read,
`wait show --harness-session`, one unchanged `HarnessID` parameter's `Arg()`
and `--format v1`, with `dir:` `RootDir` (a planted `--dialog-text`, changed
word, plain string, `Dir` or `Anchor` value, other run folder or added
`KOTO_SESSION_` variable fails it), the by-name wait read, `wait show`, one
unchanged `SessionName` parameter's `Arg()` and `--format v1`, with `dir:`
`RootDir` (a planted `--dialog-text` after the name or before `--format`,
changed word, plain string, `Anchor`, `HarnessID` or `Dir` value, a
`SessionName` given to the harness form, other run folder or added
`KOTO_SESSION_` variable fails it), and the mode read, `session mode get`
and one unchanged `HarnessID` parameter's `Arg()`, with `dir:` `RootDir` (a
planted `--caller-mode` or `--window` after the id, `session mode set`,
plain string, `Dir` or `Anchor` value, other run folder or added
`KOTO_SESSION_` variable fails it). A call matches the longest shape that
leads it, so the by-name `wait show` shape, a prefix of the harness form's
words, can't capture a harness call; the self-test reverses kotorun's
shapes, so the by-name one is listed first, and checks a harness call with
an added flag still fails and the real reads still pass. A literal of a
runner's validated type holding a value, `kotorun.Anchor`, `kotorun.Dir`,
`kotorun.HarnessID`, `kotorun.SessionName`, `kotorun.Holder` and
`kotorun.LaunchTime`, `niwarun.SessionID` and `niwarun.Folder`,
`child.Args` and `child.Program`, may appear
only in that type's constructor, `AnchorFor`, `NewDir`, `HarnessIDFor`,
`NewSessionName`, `HolderFor`, `LaunchTimeOf`, `NewSessionID`, `NewFolder`,
`NewArgs` or `NewProgram`
(rule `validated-literal`; the empty literal, the zero value, is allowed),
so no value reaches a shape unchecked. `NewSessionName` checks a name's
form, not whose it is, so any reference to it, a call or a function value,
outside `core/internal/needs`, kotorun's own besides its declaration
included, fails rule `ctor-caller`; the self-test plants calls from
another package, from `core/internal/api` with the request's name, a
function value and a call inside kotorun, and a call from the needs parse
as a control. It also holds the hook to one
`net.DialTimeout("unix", "hook.sock", ...)`, a unix listen to `appdata`, and
`ApplyAnswer` and `AnswerQuestion`, which answer a permission request or a question,
to the answer endpoint's handler in `core/internal/api`, and koto's session
settings to `kotorun`'s one `KOTO_SESSION_BACKEND=local`, and `wstrust`'s
write to one `WriteString` of its `block` function, which makes no call,
with the plugin key a validated value's `Arg()` and no writer from `io` or
`fmt` (rule `trust-write`). It holds child's one command to
`append([]string{<the shape's words>}, x.Args()...)`, `x` the function's
unchanged `Args` parameter, and `testProgram`, the option that replaces the
program, to test files (rule `test-program`), and `ByPerson`, which says a person
gave an answer to a permission request or a question, to permreq's
`Hosted.ApplyAnswer` and `Hosted.AnswerQuestion`, set by
name or in a literal without field names, and refuses a named list or map of
answers, whose literals it couldn't tell (rule `by-person`). Since it reads syntax only,
`core/tools/readonlycheck/indirect.go` refuses the ways to write those things
that the rules can't read: in a runner, an exec function kept as a value or in
parentheses, an `exec.Cmd` made any other way, an `*exec.Cmd` in a result, a
field, a parameter or a package variable, where another package could change it
(rule `runner-cmd`), a pointer to `Path` or a folder, an args list read outside the exec call or held by a type that isn't
`invocation`, a type made from `invocation` or a validated type, a validated
type's field set outside its constructor's literal, and a name that hides a
shape's constant, `append` or `find`; and in any package a dot import (rule
`dot-import`) or `reflect` (rule `reflect-import`). child is held one way more
(`core/tools/readonlycheck/pinned.go`): `command.go` alone may import `os/exec`
there or name `runCommand`, which doesn't check its arguments (rules
`exec-import` and `unchecked-start`), it hands the rest of the package
functions and never the `exec.Cmd`, no file of the package may give a
predeclared name a meaning of its own, and `command.go` and `proc_darwin.go`
must match the SHA-256 kept in `pinned.go` (rule `pinned-file`). Review with
care what a change to either file can start, then set the digest the violation
prints; macOS alone checks `proc_darwin.go`'s. The guard's job ends there: it
stops a change that starts a program in any ordinary way, and in the indirect
ways listed here. It can't stop code written to hide what it does; code review
covers that. A new way past it that ordinary code could plausibly contain is a
fault in the guard, and gets a rule and a plant. It reads only the files built
for the system it runs on, so none built for Linux arm64 or macOS amd64 alone.
The binary may hold no standard package but
`os/exec` that imports `os/exec`, as `net/http/cgi` and `go/build` do.
`unsafe` has one exception,
`core/internal/child/proc_darwin.go`, for one `syscall.Syscall6` of
`SYS___SYSCTL` that sets nothing: macOS gives a process's arguments no other
way, and a second call, another call or `unsafe` outside that call's arguments
fails. Only `core/internal/hostlib`, which doesn't exist yet, may import
niwa's Go module, and no package may import another (rule `module-import`);
the modules the binary may hold are listed in
`core/tools/readonlycheck/modules.txt`, so an import that brings more modules
adds them there. Every package under `core/internal` is checked, whether or
not the binary holds it yet, but `core/internal/lintfixture`. The sentinel runs the built binary and fails if any file under its
home, harness home or workspace changes. Each guard has a self-test with planted
violations, so a guard that stops catching things fails CI too.

Every word a person reads on the page or hears from a screen reader, and every
sentence bunki-core sends for the page, says "session". The names nobody reads
keep "task": file, package and component names, the `/api/tasks` routes, the
`bunki.task-list/v1` schema, the `tasks` and `task` fields, and the class names
the tests select by. Two tests hold that, each with planted violations:
`core/tools/wordcheck` (run by `go test ./...`) reads every string in
bunki-core's source and allows only the wire names it lists, and
`ui/test/words.test.tsx` renders every view from fixtures and reads every string
in `ui/src`. A new wire name that holds "task" goes on `wordcheck`'s list.

Every `/api/` request but the start-code exchange needs the per-start credential
in `X-Bunki-Credential`, and requests that change something need the page's
exact Origin; `core/internal/guard` holds those rules.

The CI job `skeleton` lists the required files; add a file to its list when it
becomes required too.

### Build and test

The page, from `ui/` (Node 22):

```bash
npm ci --ignore-scripts
npm run typecheck
npm run lint
npm run contrast
node scripts/contrast.mjs --self-test
npm test
npm run build
```

The page's colours, typefaces, spacing and radii are the tokens in
`ui/src/tokens.css`, light in `:root` and dark under
`prefers-color-scheme: dark`; a page test holds them to the token blocks of
`docs/wireframes/visual-design/index.html`. `ui/scripts/css.mjs` reads the
stylesheets with a strict reader of its own (a construct outside its subset
is an error naming the line), and two checks use it. `npm run lint` also runs
`scripts/lint-css.mjs` over `styles.css` and `fonts.css`: no colour value and
no spacing or radius length that isn't a token, zero or listed in
`ui/css-exceptions.json`, the gold tokens only on the Your turn and
Waiting marks, the band and the permission request, and the danger tokens only on error and
refusal selectors and the button that removes a session (the class lists are
`GOLD_CLASSES` and `DANGER_CLASSES` in `css.mjs`; add a class there when a new selector needs one of those colours).
`npm run contrast` checks every pair in `ui/contrast.json`
in both modes (4.5:1 for text, 3:1 for a mark or the focus outline) and fails
on a colour token that is in no pair and not listed as decorative, so a new
colour token needs a pair, and the design page has to hold it too. The band's
items, its wait entries and need items (not its tree headings or Turn
ended), take the design's gold left edge over `--rail-waiting-tint` (the
design's 8% gold over the rail, as a hex per mode), its count the design's
gold pill, and the permission card the design's surface, border, buttons and
gold top edge, the card's only gold; `ui/test/cardband.test.ts` compares
those rules with the design's. The seven `.woff2` files under `ui/src/fonts/` are
committed subsets; `ui/src/fonts/README.md` records each one's source,
command, SHA-256 and characters, and a page test fails when the page's words
or bunki-core's sentences use a character a file lacks, so rebuild the
subsets as the README says when that happens. The build copies them to
`dist/assets` under hashed names and fetches nothing. Zen Kaku Gothic New
draws the backtick, U+00A8, U+00B4 and U+00B8 as marks with no width, so
`ui/src/fonts.css` gives the family a second face per weight, limited by
`unicode-range` to those four characters and loaded from an M PLUS 1 Code
file. The agent's text in the conversation goes through `AgentText` in
`ui/src/markdown.tsx`, a hand-written reader of the Markdown agents write
that builds React elements only: a tag in the text stays text, a link is
an anchor (opening a new window, which the app hands to the browser) only
for an http: or https: address, and a person's prompt stays plain.

A session's state is drawn by `ui/src/Mark.tsx`, on the rail and in the
conversation's header alike: a 14 pixel inline SVG, hidden from assistive
technology, then the state's word. One table there maps each mark value to
its shape, word and class, so a new mark value is one row and one colour rule
in the mark block at the end of `styles.css`; a session that can't take
messages is drawn as refused whatever its mark, but for a `gone` one, which
reads Session gone whatever niwa refused it with. Gold is on the Your turn
diamond and the Waiting one (`mark-your-turn` and `mark-asks`, the classes
`ui/scripts/css.mjs` lets take a gold token beside the band's and the
permission card's); Waiting's knocked-out parts (`mark-knock`) take the
surface the mark sits on. On a rail row and a band entry the mark is
`compact`: the shape alone is seen and its word is kept only for screen
readers, so the row reads shape, name, workspace and age on one line, and a
band entry, whose second line says the state, draws it `wordless`.
`ui/test/mark.test.tsx` fails when two of the seven drawings (the six marks and refused) are equal
once class and colour are taken away, but for gone and refused, which both
draw the design's `m-gone`, or differ from the design page's symbols.

The rail's list opens with a band, "Waiting on you" (`ui/src/Band.tsx`), then
shows every listed session once: grouped by workspace, each under the session
that dispatched it, or in one flat run (`ui/src/SessionTree.tsx`). `arrange`
in `ui/src/lineage.ts` works out all of it from the list, the lineage answers
and the workspace names, which come from the workspaces document the
new-session form already reads. `needsBand` there is the one rule for what
waits on the person, so a new way of waiting is added there. It takes the
arranged rail and each top session's needs, which `useNeeds` in
`ui/src/needsPoll.ts` reads from `GET /api/tasks/{id}/needs` once the rail
has settled, with two reads in flight, from one queue in turn: each
cycle adds every top session not already queued or in flight to
its end, so one a cycle didn't reach goes first in the next, and it's never
marked failed for that. A cycle lasts four times as long as its reads took,
at least 5 seconds (`NEEDS_CYCLE_MS`) and at most 7 (`NEEDS_CYCLE_MAX_MS`),
since each read runs koto over the whole session store: few trees are read
every 5 seconds, many less often (bunki#215). A busy answer changes nothing; a failed or
`update_koto` read keeps the last good answer, marked `held`, and a partial
one the last whole read's needs, so a read's trouble never moves a row
(bunki#178). bunki-core answers a needs request from the last task-list
read that gave a list while it's at most `RecentList` (10 s) old and no list
read failed and niwa answered no removal since, rather than
waiting for niwa each time;
while the connection is lost or a root's lineage hasn't answered, App keeps
the poller on the last settled rail's top sessions, so a tree keeps its last
answer. App works out `arrange` (in the rail's order, `railOrder`) and
`needsBand` once per draw and hands both, as a `Rail`, to the rail and the
home view; the band's `counted` and `empty` say whether the count shows and
whether nothing waits. A
tree is a top session and everything drawn under it. Its items are its
harness waits (a Waiting session, never one niwa refused a message to),
then its needs, oldest first; a question wait whose `dialog_needs` names an
open need its own session raised in the same tree is merged into that need
and counts once. A koto identity in two trees' answers is drawn once, under
the tree that holds its listed raiser, else the first newest first. The
band draws each tree that has an item, and only those: a read that failed or
left needs unread never draws a tree or takes one out. Each is drawn as a
heading button (the top session's mark,
name, workspace and its number of items), then the tree's lines, "This
session's needs can't be read." (followed by "Update koto to read them."
for `update_koto`) or "Some of this session's needs can't be read.", and,
for an answer with `family_unread`, the plain note "Needs raised after this
session was continued can't be read. Update koto to read them.", then its
items. That note never draws a tree by itself, ends the count or marks the
tree failed: a tree with nothing open is left out or under Turn ended as
any read tree is. A wait item is an entry whose second line, `BandLine` in
`Band.tsx`, says what it waits on ("Permission prompt", "Question",
"Dialog"), who started it ("started by you" or "started by" the session
that dispatched it, left out until the root's lineage has answered) and its
age. A need is drawn by `NeedItem` (`ui/src/NeedItem.tsx`): its kind (Ask,
Action, Check or Review), its text as text, cut at 2,000 characters with
"(shortened)" and a "Show all" outside the choices, its choices as a list
of label and meaning word (confirms, declines, overturns, marks done), and
one button naming the raiser, its mark word when it's listed, and its age.
Selecting a heading selects the top session, a wait its session, and a
need its listed raiser, or the top session when the raiser isn't listed.
Under "Turn ended" the band lists the top sessions at their turn whose tree
isn't drawn, uncounted and with no gold beyond their Your turn mark, each
with the mark its row has, there and in the home view, so a stop with nothing
declared reads Unarmed; a
session at its turn under a listed session is in neither. The count is the
number of items, with " · some can't be read" after it while any tree
failed or left needs unread; until every top session's needs have answered
once the band says "Reading needs..." and shows no count, and with every
tree read and nothing to count it says "Nothing is waiting on you." and
shows none. The rail's band reads no conversations: the permission card
and the hand-off notice show in the home view and the conversation.
`ui/test/band.test.tsx` covers the drawing. Every tree node with children has
a toggle that collapses and expands its whole subtree; a collapsed row shows
"+N" for the sessions hidden below it, a collapsed row that hides the
selected session is marked (`holds-selected`, a dashed edge, and its count's
title says so), and the collapsed set is kept while
the page runs, not stored. Siblings come newest first, the order `arrange`
takes as its `order` argument (`newestFirst`), so a sort key can replace it
without touching the tree; the band stays newest first whatever the order. A
link counts only between two listed sessions of one workspace root, lists
nest at most 100 deep (`MAX_NESTING`), and deeper rows stay in the hundredth
list with their true `aria-level`. A generation steps in by the design's two
lengths, 15px on `.task-children` and 14px on its items, both in
`ui/css-exceptions.json`; the test fails if another rule adds to them. The
Tree or Flat choice is kept in the
window's `localStorage` under `bunki.rail.view` (`ui/src/railView.ts`); only
the exact value `flat` reads as Flat. `ui/test/rail.test.tsx` covers these.

The window is a top bar over two regions, the rail and the main area, which
takes all the width the rail leaves (`ui/src/App.tsx`); the empty third
column is still in the markup, with `display: none`. The window itself never
scrolls: each region scrolls on its own and is positioned (`.column` in
`ui/src/styles.css`), so a box drawn out of the flow in it, such as the
rail's hidden mark words, stays inside it. A box laid out against the window
instead makes the window as tall as the region's content, and a scroll that
reaches the region's end runs on until the window is empty.
`ui/test/scrollend.test.tsx` checks every region holds what it draws: the
rail with its band in both views, the home view, and a conversation in both
orders with its tool calls hidden and shown. The top bar also names
the window's workspace and, in the app, has "New window", which opens a
window on the chooser. While the window chooses its workspace the main area
shows the chooser instead of the home view or a conversation. The main area
otherwise shows
one of three views: the home view (`ui/src/Home.tsx`) when no session is
selected and the new-session form is closed, a session's conversation, or the
form (`ui/src/NewTask.tsx`), opened by the rail's "New session" button or the
home view's. A start niwa answers hides the form at once, as it always has,
and shows the new session (or the home view, when the answer names none)
with the form's "Started. The session shows in the list in a moment." over
it (`startedNotice` in `App.tsx`), until a read of that session holds more
items than the first read after the start, or the person goes elsewhere;
with no session named it stays until the person moves, and a start in
another workspace shows in that workspace's window only, with the same notice.
When the person has left the form for a session or the home view before the
answer comes (`movedOn` in `App.tsx`), the page keeps that view and the new
session is only listed; a start that names no session still shows its notice
there. A start handed over from another window always opens its session.
What niwa warned of on standard error as it started the session shows there
too, above the conversation, until the person presses Dismiss
(`StartWarningsView` in `ui/src/NewTask.tsx`). The start's answer carries it as
`warnings` and `warnings_left_out`, each left out when empty. The filter in
`core/internal/niwarun/dispatch.go` (`warningLines`) reads every line as it
comes, so niwa never waits on a full pipe, and keeps the first 20 that start
with `niwa dispatch: warning:` or `niwa: warning:`, each cut at 1,000 bytes;
`shown.Show` then escapes them. That's a match on the prefix with two
exclusions, a line holding `://` and one about an on-reap command, not a list
of known warnings, so a line shown can carry another program's error text. The
two exclusions and any other line with `warning:` at its start or after one
`name: ` are only counted, since an address, that command's output and git's
messages can hold a credential. So is a warning with a terminal escape, such as
a colour code, in it, and, once, a shown warning that goes on past its first
line. The line after a shown warning is taken for the rest of it unless it's
blank or starts with `niwa`, so an ordinary line there is counted too. What's
counted is kept nowhere, and the notice says how many were left out. Any other
line is dropped, a warning niwa words without `warning:` included, and so are
the warnings of a start that was refused or whose answer can't be read, which
has no session to show them by.
The browser keeps the warnings of the last 20 starts under
`bunki.start.warnings` in `localStorage` (`keepWarnings` in `ui/src/api.ts`),
by session, so they survive a reload; a start that names no session shows its
warnings over the home view, in that load only, until the next such start. The home view takes its count of working sessions and
its trees, items, lines and Turn ended from the `Rail` the band draws, so
it draws exactly what the band does; its counts line reads "N working · M waiting on
you", with the band's ending while some needs can't be read, and only "N
working" until the needs have answered. It reads the conversation of each
waiting session and each Turn ended session on the page's 5-second timer,
once the band has settled, one read at a time and those with no answer yet
first, since bunki-core answers 503 to a conversation read past its two
slots (`useConversations` in `Home.tsx`): a session with a permission request bunki holds
shows its `PermissionCard` in place under its item, answerable there, any
other wait shows its hand-off notice, and a session under Turn ended shows
the last line with words of its last closing
message (`closingLine` in `Home.tsx`), as plain text: `lastLineText` in
`ui/src/markdown.tsx` reads the message with the conversation's own Markdown
reader and takes the text of its last block with words, so no Markdown mark
shows (a table row's cells are joined with a middle dot, a code block gives
its last line of code). A conversation opens with its tool
calls hidden: one control above the items, and Ctrl+O on Linux and macOS
alike (`TOOLS_SHORTCUT` in `ui/src/Conversation.tsx`), shows and hides the
lines of tool calls, never the permission card, the question card or the
hand-off notice, and a
conversation opened again starts hidden; `ui/test/tools.test.tsx` covers it.
A conversation reads newest first, with no setting and no other order: the
message box, then the permission card, question card or hand-off notice, then the tool-call
control under the header, with the items latest first below them and
Earlier messages under the items. The page keeps the reading position itself
(`useScrollAnchor` in `ui/src/conversationOrder.ts`, with `overflow-anchor:
none` on the conversation): at the top of the main region new items show
under the controls and the view stays at the top, and scrolled down into
older items, the first item reaching below the region's top stays where it
was as items arrive above it. When a card or a notice arrives, changes or
leaves while the message box is in view, the box stays where it was instead,
since only one of the two can; at the very top nothing can make up for the
line the header gains when a session stops, so the box moves by it. An Earlier messages load
puts the older window under the items, below that item, so it moves nothing.
A newly shown view starts from the top, and a move the page didn't make on a
refresh (the window resized, or the page's own reset to the top) is taken as
it is, never undone by the next refresh. `ui/test/order.test.tsx`,
`ui/test/refresh.test.tsx` and the reading-position cases in
`ui/test/earlier.test.tsx` cover it.
A permission card or a question never takes a click or a key press meant for
what was there before (`CardPlace` in `ui/src/cardPlace.tsx`, around a
permission card in the conversation and the home view alike, and around each
question card, whose choices, answer field and buttons it's told to protect).
When the card appears, or a change to
the page moves it, so that Allow once or Deny, or one of a question's controls,
would sit under the resting
pointer, it leaves room above the card before the page is drawn, which stays,
but for a question's, which goes once it's answered and gone.
For 700 milliseconds (`SETTLE_MS`) after that, and after a scroll that isn't
the wheel's moves the card, it drops every click on the card, one a key makes
included, judged by the time the press was made. A mouse press or a tap it
drops doesn't move the focus either, or the next space typed would press the
button. No scroll changes the room, or the card would stick at the pointer as
the person scrolls past it. The conversation then notes its reading position again, so a refresh doesn't undo
the move or scroll back past text Show all opened. `ui/test/misclick.test.tsx`
covers it with a small layout of its own, since the tests' DOM has none.
A refused send says its refusal sentence once, in the message box's notice
or as the session's blocked reason, never both. The wordmark in the top bar (a
button named "bunki, home"), Esc pressed outside a field, and a second click
on the selected session each go home, and leaving a session drops what was
typed and not sent in its message box. The form stays mounted while another
view shows, under a `hidden` attribute, so its fields, a make's progress and
the workspace names the rail reads from it are kept. The wordmark's two
characters are written once, in `App.tsx`, and are the only characters the
display face is subset for beyond its Latin; the fonts test sets them aside
by name. `ui/test/home.test.tsx` covers these.

The core, from the repository root (Go version from `go.mod`). The `embedui`
build and `readonlycheck` need `ui/dist`, so build the page first:

```bash
test -z "$(gofmt -l .)" || { gofmt -l .; exit 1; }
go vet ./...
go install "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.12.2"
golangci-lint run ./...
go run ./core/tools/lintfixture golangci-lint
go run ./core/tools/readonlycheck
go run ./core/tools/readonlycheck -self-test
go run ./core/tools/readonlycheck -self-test-deps
go run "golang.org/x/vuln/cmd/govulncheck@v1.1.4" ./...
go test -race ./...
go run ./core/tools/schemagen -check
go test -run 'TestTaskListFixtures|TestTaskListRejectsInvalidSessions|TestTaskListSpeed' -v ./core/cmd/bunki-core
go test -run 'TestConversationFixtures|TestConversationSpeed' -v ./core/cmd/bunki-core
go test -run TestPromptness -v ./core/cmd/bunki-core
go test -run TestLoadWaits -v ./core/cmd/bunki-core
go test -run TestStraceAllowList -v ./core/cmd/bunki-core
go test -run 'TestStepsFixtures|TestStepsRoute' -v ./core/cmd/bunki-core
go test -run 'TestNeedsFixtures|TestNeedsRoute' -v ./core/cmd/bunki-core
CGO_ENABLED=0 go build -tags embedui -o "$RUNNER_TEMP/bunki-core" ./core/cmd/bunki-core
BUNKI_CORE_BIN="$RUNNER_TEMP/bunki-core" go test -run TestEndToEnd -v ./core/cmd/bunki-core
go run ./core/tools/sentinel -bin "$RUNNER_TEMP/bunki-core"
go test -c -o "$RUNNER_TEMP/bunki-core-writer" ./core/cmd/bunki-core
go run ./core/tools/sentinel -bin "$RUNNER_TEMP/bunki-core-writer" -expect-change -env BUNKI_CORE_AS_WRITER=1
BUNKI_TEST_SHIRABE="$GITHUB_WORKSPACE/_shirabe" go test -count=1 -run '^TestPullRequestKindsAreSkills$' -v ./core/internal/skills | tee "$RUNNER_TEMP/kinds.txt"
grep -q -e '^--- PASS: TestPullRequestKindsAreSkills' "$RUNNER_TEMP/kinds.txt" || { echo "the list wasn't checked against shirabe"; exit 1; }
```

The last two need `BUNKI_TEST_SHIRABE` to name a checkout of
`tsukumogami/shirabe` at v0.75.0, which CI fetches into `_shirabe`; nothing
from it is run. Without the variable the test says it's skipped, and the
`grep` then fails.

Set `RUNNER_TEMP` to any scratch directory when running these locally. The
sentinel and the end-to-end test run the same scripted session
(`core/tools/fixture/script.go`): a lineage read, a read of the fixture
task's workflow step (answered by the fake niwa built as `koto` in a folder
of its own, which refuses `--steps` so the read runs both koto listing
shapes), five reads of the task's needs as the fake koto's answer
changes (the one open need its `needs.stdout.txt` holds, raised by the
task's own anchor, read as `ok` with that need; the same tree with the need
answered, `ok` with none; the first answer with no `covered`, `ok` with the
need and `family_unread`; koto's `store_unreadable` refusal with exit 3,
`unreadable`; and exit 2, `update_koto`), a start, a message sent now, a held message
withdrawn before delivery and another delivered once the fixture's turn ends,
the stopped session's wait, a need's raiser's wait and its mode as the fake
koto's answers change (`ScriptWaits`: a harness wait set, a need the session
raised and holds up on, the wait cleared, the reads failing with exit 3 and
then overrunning the 3-second cut, each `unreadable`, and answering again;
`TestScriptWaits` runs this part alone against the core in process),
two Bash permission requests, raised by running the exact command from
`hooks.json` through `sh -c` from the test process, one denied (after an
answer under another listed task's id and two the guard refuses apply
nothing) and one allowed, one answered in the session whose card two
task-list readings close, a second request refused while one is held and a
third replacing it after one reading out of `waiting`, one declined by a
message sent with "Decline and send" (a plain retask, the hook exiting 0 with
no output) and one allowed while a message held behind its card waits past
the held loop's 10-second fallback, delivered once the card is answered and
the turn has ended, each ending in its line in the conversation, then a make that fails one repository (niwa v0.49.0's recorded stream) and a
retry that clones it. The sentinel then interrupts the core and fails unless it
exits within `ShutdownLimit`; the end-to-end test also replays the recorded
make in both orders niwa may report the repositories in.
The fake niwa logs each run to `calls.log` beside it, and as `koto` to
`koto-calls.log`, one JSON line per run with its arguments and `at`, the
time it started; the steps route tests read `at` to check that no two koto
runs for one folder overlap. A koto run that answers then appends a second
line, its `pid` and `end`, which `fixture.ReadCalls` folds into the run's
`End`; a run killed at the 3-second cut logs no end. As `koto`, a run with `--steps` answers from
the `steps.`-prefixed files beside it (`steps.stdout.txt`, `steps.exit.txt`,
`steps.stderr.txt`, `steps.sleep.txt`, `steps.ignore-term.txt`) when
`steps.stdout.txt` is there, and otherwise refuses it as koto 0.51.0 does:
exit 2, a usage text on stderr and nothing on stdout, at once, after logging
the call. The fixture writes no `steps.` files, so the end-to-end test and
the sentinel see every steps read run both shapes, and both they and the
scripted session require each plain listing to come right after a steps
listing from the same folder. As `koto`, a `decisions open` run answers
from the `needs.`-prefixed files only (`needs.stdout.txt`, `needs.exit.txt`,
`needs.stderr.txt`, `needs.sleep.txt`, `needs.ignore-term.txt`), printing
nothing when `needs.stdout.txt` is missing, or, when a folder
`needs-at/<anchor>` is beside it, from the unprefixed files in that folder;
a `sleep.txt` may hold a fraction of a second. A `wait show` run answers
the same way from the `wait.`-prefixed files, or from `wait-at/<value>/`,
`<value>` the value after `--harness-session` for the harness form and the
koto name itself for the by-name form, `wait show <name> --format v1`, so
both forms read the same files; `fixture.SetWaitAt` writes a harness
session's folder, `fixture.SetRaiserWaitAt` a raiser's, `RaiserWaitArgs`
is the by-name read's arguments, and `NeedsRaisedBy` is an `ok` needs answer
naming the raisers given. A `session mode get <id>` run
answers from the `mode.`-prefixed files, or from `mode-at/<id>/`; the
fixture's `SetModeInteractive`, `SetModeNotInteractive`, `SetModeFailing`
and `SetModeAt` write them. The scripted session requires
its five needs reads and its wait, raiser and mode reads, from `/`, and the needs route tests read `at` to check
that an anchor's requests share one koto run.
On Linux, CI also sets `BUNKI_E2E_STRACE=1` for the end-to-end test, which then
runs the binary under `strace` and fails if it starts any program but niwa
and koto, if its own process makes any connect, or a bind or listen on anything but
`hook.sock` and its own 127.0.0.1 port (Go's loopback IPv6 probes aside),
or if it
runs niwa with a shape other than the nine on its allow-list
(`sessions --json [target]`, `workspace list --json`, the `dispatch` shape
and the same without `--interactive`,
`retask --json [--interrupt] -- <target> <prompt>`,
`workspace make --json --repo <line> [--repo <line> ...] <name> <folder>`,
`workspace retry --json <name> <repo>`, `lineage list --json` and
`cleanup --json -- <session-id>`, whose one value mustn't start with `-`), or koto
with any shape but the nine, `session list --steps --execution-dir <folder>`,
`session list --execution-dir <folder>`, `decisions open --person owner
--at <anchor> --format v1`, whose anchor must be `anchor-` and a session id (`^anchor-[A-Za-z0-9][A-Za-z0-9._-]*$`),
`wait show --harness-session <id> --format v1` and `session mode get <id>`,
whose id must pass koto's token rule (`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`),
`wait show <name> --format v1`, whose name must be in koto's
session-name form (`^[a-zA-Z][a-zA-Z0-9._~-]{0,255}$`), the lease's
`session mode lease <session-id> --holder <holder> --for 120` and the same
with `--release`, whose holder must be `bunki:` and 16 lower-case hex
digits, and `session mode launch <session-id> --mode auto --by person --at
<time> --label dispatch`, whose time must be UTC to the millisecond,
and fails unless the run uses every shape on both lists but the two
nothing calls yet (`notYetCalled`: the dispatch without `--interactive`
and the auto launch), which it fails on if the run uses them, the scripted
session's wait, raiser and mode reads among them (`TestEndToEndWait` and
`TestEndToEndMode` also run them under the same check);
`readonlycheck` holds the source to the same words, so a planted
`workspace destroy`, `lineage show` or `lineage list` without `--json` fails
it. It holds `cleanup` tighter, as an exact shape: niwarun's `Remove` is the
one place it's built, as a keyed `args:` literal of exactly those words and
one `SessionID` parameter's `Arg()`, with `dir:` the `Folder` parameter's
`Arg()`, the session's workspace root, and a planted `--discard-unpushed`,
`--force`, `--keep-session`, second value, appended word, unkeyed literal or
other `dir` fails it. The scripted session removes two sessions, one
removed and one refused, so the end-to-end run sees `cleanup` under strace
twice, from the workspace's folder. `TestStraceAllowList`
is that check's self-test, planting among its cases a connect, a bind and
a listen the core's own process mustn't make. `TestPromptness` lists 26
tasks in four workspaces, reads each one's 200-entry lineage every second,
reads 20 trees' needs two at a time, each tree every 5 seconds (the page's
shortest cycle, a heavier load than its own 7 seconds for so many trees), through a fake koto that answers each anchor from its own
`needs-at` folder after half a second, and measures how soon a started
task, a new conversation item, a mark change, a task turning Waiting, its
leaving Waiting, a permission request's card, that card's going once its
request is answered in the session (two readings), a card's going once a
"Decline and send" on it answers delivered, a held message's delivery, a
new lineage link, a need koto starts listing and its going once koto stops
show, against limits of 5, 10, 10, 5, 10, 5, 10, 5, 15, 10, 10 and 10
seconds, each measured by asking the route every 100 milliseconds until its
answer changes (a 503 from the needs route counting as not shown). It also
fails when any task-list or conversation request in the run takes longer
than 4 seconds, or when `koto-calls.log` shows more than two needs reads
started within one read's half second. Its last two subtests end one
session's turn and read its wait as the page does, every 5 seconds: a wait
koto records, and its going once koto ends it, must each show within 10
seconds. `TestLoadWaits` is the load run, filtered by its name: 20 trees of
40 stopped sessions, 10 of them unarmed so their mode is read, and 4 working
ones, every fake koto read taking half a second, read for at least three
wait cycles as the page reads them (needs 2 at a time, waits and the raisers
of shown needs 4 at a time, modes 2 at a time, all every 5 seconds, the shortest needs cycle, and the
task list and a conversation each cycle). From each read's start and end in
`koto-calls.log` it fails when wait reads (harness and raiser together) run
more than 4 at once, mode reads more than 2 or needs reads more than 2, when
any read runs past 3 seconds or logs no end, when koto reads anything but a
listed stopped session's wait, a shown need's raiser, an unarmed session's
mode or a top's needs, or when the need listed in two trees' answers costs
more than one read of its raiser in a wait cycle. A change to one session's
wait must show within 10 seconds, and every task-list and conversation
request must answer within 4 seconds. It takes about 40 seconds.

`TestEndToEndTerminalSession` (`core/cmd/bunki-core/terminal_test.go`, run
by CI's end-to-end step) keeps bunki from splitting sessions into its own and
the terminal's. With no bunki-core running, it runs `niwa dispatch --detach
--json` from the workspace folder as a terminal would, without bunki's
`--environment`. It then stands in for what niwa and the harness leave for
the session that answer names: a live process in its own session with its
status record, the instance folder, the conversation record and the listing
row. Next it starts the built bunki-core with `--exit-with-stdin`. It checks
that the session is listed at its turn, that its conversation and step are
served, and that a send answers delivered through `niwa retask` for that
session, and that bunki-core ran no dispatch. Last, it closes bunki-core's
standard input. bunki-core must exit 0 within `ShutdownLimit`, the stand-in
process must still run (bunki-core didn't kill it; a real `niwa retask`
resumes a session under a new pid), its record, conversation and instance
must be unchanged, and a `niwa retask` from the terminal must answer. A real dispatch, the
session's reply and its answer after bunki-core stops need a real harness.
They're the hand walk in `docs/walks/WALK-terminal-sessions.md`, which also
writes down the two known limits: the permission card covers only sessions
bunki started, and a Claude Code session started without niwa isn't listed.
Add a record there when you run it.

The desktop app's Ubuntu package, from `desktop/` (Node 22.18 or later, whose
type stripping `npm test` relies on, and Go as above, Linux, after the page's
build). `npm ci --ignore-scripts` leaves out the Electron runtime, so the next
line fetches it; it checks the download against the SHA-256 list the electron
package ships. The installed-app test then runs `/opt/bunki/bunki` (or the app
`BUNKI_APP` names) as a launcher would, with `PATH=/usr/bin:/bin` and the
tools in `~/.tsuku/tools/current` (a stand-in koto answering the needs read
with nothing open) and the fixture's installed-plugins record
in `~/.claude`: with a fake niwa, where the window shows
the task list; with niwa missing and koto too old, where it shows the
tool-check page and no bunki-core runs; with that record removed, where the
tool-check page names the shirabe plugin and its commands and no bunki-core
runs; with niwa missing until it's put in `~/.niwa/bin`, where "Check again"
opens the session list with one bunki-core; with Claude Code signed out, where
the band shows and a start still goes through, until "Check again" on the band
clears it; with a stand-in `gh` first on the launch
PATH that exits 1, where picking a kind that opens a pull request shows the
GitHub notice and Start still starts it, and then exits 0, where the next
start shows none; and through the failure cases (the
main process killed, SIGTERM while a send's niwa hangs, which must quit as a
window close does, giving niwa bunki-core's grace and ending it, a
bunki-core that ignores the stop, killed with its hanging niwa's process
group, a second launch, port 7471 taken, bunki-core exiting,
silent or killed, and an empty task list), then the window itself (the exact
link bunki-core prints, its start code and an added query included; outside links reaching a
stand-in `xdg-open`, which must see the launcher's XDG data and cache
folders, not bunki's, while refused navigations leave the window put; every
permission denied but the clipboard write; `ELECTRON_RUN_AS_NODE=1` not
running Node; a 500-item conversation, from `go run ./core/tools/fixturedir
-items 500`, scrolled item by item to its last; the Working mark, whose arc
turns and, under reduced motion, stops but stays drawn; the rail opening as a
tree, keeping Flat across a reload and reading any other stored value as Tree;
gold drawn only on Your turn marks, the permission request's Waiting mark, a
populated band's heading, count and entries and the permission card's edge, checked
with a session at its turn (under Turn ended, uncounted, the band saying
nothing waits) and again with a permission request open, on the
home view, where the card shows in place, and in the conversation; rail
rows drawn mark first with their first line one line tall at 1440 pixels,
light and dark, a stopped session's wait line wholly under it; the home
view on opening, with the main
area's right edge at the window's, Tab reaching the wordmark, the rail's
controls and rows and the home view's with a 2 pixel outline of `--rail-ink`
on the rail and `--accent` in the main area, the wordmark, Esc and a second
click going home, and the form in the main area; the type scale's sizes and
the wordmark drawn in Shippori Mincho B1 alone), then the windows (the
first start on the chooser and the next on the picked workspace, two windows
on two workspaces each listing their own sessions and both reopened after a
quit, a second window opened only for bunki-core's exact origin and with the
same locks while every other `window.open` opens nothing, a workspace niwa no
longer lists opening on the chooser with its sentence and the record kept
until a pick, and, driven through the X server, no decorations and no frame,
a top-bar control taking its click without moving the window, a drag moving
it, a double-click maximizing and restoring it, the window controls
maximizing, restoring, minimizing and closing it, with GTK's button layout
pinned to minimize, maximize and close, and every edge and a corner resizing
it, under openbox, so CI can't see the GNOME on X11 left-edge gap), then a task's permission
requests, raised by running the exact command from the data folder's
`plugin/hooks/hooks.json` through `sh -c`: the task marked Waiting on you
in its row and in the band (the band's count being the only count), its card
naming the tool and command, Allow once and Deny printing the
allow and deny lines from the hook and leaving `allowed` and `denied`
lines, Decline and send running a `retask` without `--interrupt`, closing
the card within 5 seconds and leaving the hook exiting 0 with no output,
and a hook still held when the window closes ending the same way; and a
hand-off notice for an `input needed` record, whose Copy puts exactly
`claude attach <id>` on the clipboard, read back by pasting into the
message box. Every process check leaves out `bunki-core hook` processes,
which belong to a task's session, and a case of its own checks that a
leftover `bunki-core` is still caught. The fuses turn off Node's inspector, so the test starts the
app with `--remote-debugging-port=0` and drives the window over the DevTools
protocol; it can't reach the main process. The cases that need a failing or
altered bunki-core swap a stand-in into the app's resources and put the real
one back, using `sudo -n` when the file isn't writable, as under `/opt/bunki`.
It needs a display with a window manager (`xvfb-run` with openbox in CI),
`xdotool`, `xwininfo` and `xprop`, through which the second-launch case
minimizes the window and reads it back and the title-bar case drives the
window as a mouse would, and port 7471 free. Without a display,
`BUNKI_APP_ARGS="--ozone-platform=headless --ozone-override-screen-size=1600,1000"`
runs every case but those two, with the windows at their real size.

Every package but the deb is named by `BUNKI_VERSION`: the short commit on a
pull request or a push to `main`, the tag without its `v` in a release (which
also passes `-c.extraMetadata.version="$BUNKI_VERSION"` so the app carries it;
elsewhere it says 0.0.0). The deb is named by `DEB_VERSION`, which is also its
control `Version`: `packaging/deb-version.sh` replaces the first `-` with `~`,
so dpkg sorts `0.1.0~rc.1` below `0.1.0`. A release maps the tag's version, CI
maps `0.0.0-ci.<commit>`, and `check-deb.sh` reads `DEB_VERSION` from the
environment. `npm run build` writes the icons and `toolkit-minimums`, the
`toolkit.ts` minimums one tool per line, which every package carries in its
resources for `install.sh`. The icon is two committed drawings,
`icon/bunki.svg` (a dispatch tree on the indigo tile) for 64 pixels and up
and `icon/bunki-small.svg` (the tree cut to one generation) below that.
`scripts/make-icon.mjs` draws them with a reader of its own, which refuses
any element, attribute, colour form or path command outside the small subset
the drawings use, so it fetches and installs nothing and writes the same
bytes every run: `dist/icons/<n>x<n>.png` at 16, 24, 32, 48, 64, 128, 256 and
512 pixels (linux.icon in `electron-builder.yml`; the deb installs each under
`/usr/share/icons/hicolor`, the tarball carries the 512-pixel one as
`bunki.png`), and `dist/bunki.icns` (mac.icon), whose images keep Apple's
margin of 100 pixels in 1024. `test/icon.test.mjs` covers the reader, the
sizes and the .icns; `check-deb.sh`, `check-tar.sh` and `check-zip.sh`
compare the packages' icons with the files the build drew. To change the
icon, edit the drawings. `package:linux` makes both the deb and
`bunki-<version>-linux-x64.tar.gz`, the app folder with `bunki.png` and the
launcher entry template `bunki.desktop.in` (from `linux/`) at its top.
`scripts/add-launcher.sh` then repacks the tarball, owned by root, with
`bunki-launcher` (from `linux/`) beside `bunki`: a `sh` script that starts
`bunki` with `--no-sandbox` only while
`/proc/sys/kernel/apparmor_restrict_unprivileged_userns` reads `1`, as on
Ubuntu 24.04, where a per-user copy has no AppArmor profile. It's added after
the build so the deb, made from the same app folder, never holds it.
`scripts/check-launcher.sh` runs it against a stub `bunki` and a stand-in
sysctl file. `scripts/check-tar.sh` checks the tarball as `check-deb.sh`
checks the deb, fuses included, and also `bunki-launcher`, root ownership and
every entry's mode and symlink target; CI checks that both fail a package
whose bunki can run as Node, and that `check-tar.sh` fails a tarball without
`bunki-launcher` or with it not executable. The packaging scripts at the
repository root then run against these packages (`apt-ftparchive` from
apt-utils, `gpg`, `python3`, `curl`, `shellcheck` and `strace` needed):

```bash
npm run check-versions
npm ci --ignore-scripts
node node_modules/electron/install.js
npm run typecheck
npm test
npm run build
(cd .. && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags embedui -o desktop/build/core/linux-x64/bunki-core ./core/cmd/bunki-core)
export BUNKI_VERSION="$(git rev-parse --short=7 HEAD)"
export DEB_VERSION="$(../packaging/deb-version.sh "0.0.0-ci.$BUNKI_VERSION")"
npm run package:linux
scripts/add-launcher.sh "release/bunki-$(git rev-parse --short=7 HEAD)-linux-x64.tar.gz"
scripts/check-launcher.sh
scripts/check-deb.sh "release/bunki_${DEB_VERSION}_amd64.deb" "$(git rev-parse HEAD)"
listing=$(dpkg-deb -c "release/bunki_${DEB_VERSION}_amd64.deb")
if grep -q 'bunki-launcher' <<<"$listing"; then echo "the deb holds bunki-launcher, which only the tarball may carry"; exit 1; fi
scripts/check-tar.sh "release/bunki-$(git rev-parse --short=7 HEAD)-linux-x64.tar.gz" "$(git rev-parse HEAD)"
(cd .. && shellcheck install.sh packaging/*.sh packaging/homebrew/*.sh packaging/apt/*.sh packaging/tsuku/*.sh desktop/scripts/*.sh desktop/linux/bunki-launcher)
(cd .. && packaging/test-deb-version.sh)
(cd .. && BUNKI_TEST_APT=real packaging/apt/test-repo.sh "desktop/release/bunki_${DEB_VERSION}_amd64.deb")
(cd .. && packaging/homebrew/test-update-cask.sh)
(cd .. && packaging/homebrew/test-publish-cask.sh)
(cd .. && packaging/test-install.sh desktop/release "$(git rev-parse --short=7 HEAD)")
(cd .. && packaging/tsuku/check-recipe.sh)
(cd .. && packaging/tsuku/check-recipe.sh --self-test)
(cd .. && packaging/tsuku/macos-path_test.sh)
(cd .. && packaging/tsuku/test-recipe.sh desktop/release "$(git rev-parse --short=7 HEAD)")
sudo apt install "./release/bunki_${DEB_VERSION}_amd64.deb"
xvfb-run -a -s "-screen 0 1600x1000x24" sh -c 'openbox & npm run test:installed'
```

The macOS zips and disk images, from `desktop/` on a Mac (Node and Go as
above), a zip and a .dmg for Apple Silicon and the same for Intel: each zip
holds `bunki.app` alone, and each image, mounted, shows `bunki.app` beside an
`Applications` link. The electron
package's script fetches only one architecture into
`node_modules/electron/dist`, so it runs once per architecture and each
runtime moves to `build/electron/darwin-<arch>`, which the `package:mac:*`
scripts name. The apps are ad-hoc signed; electron-builder skips signing on a
pull request unless `CSC_FOR_PULL_REQUEST` is `true`, which CI sets.
`scripts/check-zip.sh` unpacks a zip with `ditto` and checks the signature,
each binary's architecture, bunki-core's build settings and commit, the
minimum macOS version, the bundled pages, `toolkit-minimums`, the fuses and
that no file but a Mach-O binary holds `no-sandbox` or
`ELECTRON_DISABLE_SANDBOX`; with `--app <bunki.app>` it checks an app folder
in place. `scripts/check-dmg.sh` attaches an image read-only at a private
mount point, checks for `bunki.app` and the `Applications` link, runs
`check-zip.sh --app` on the mounted app and detaches the image however it
ends. Its attach and detach, and every hdiutil call in CI's image self-test,
go through `scripts/hdiutil-retry.sh`, which tries a busy image (exit 16)
again up to five times three seconds apart and names any hdiutil command
that fails for good with its exit code; `scripts/check-dmg_test.sh` checks
both against a stand-in hdiutil in the Linux job. CI also checks that `check-zip.sh` fails an Apple Silicon zip holding
the Intel bunki-core, a bunki that can run as Node and a script setting
`ELECTRON_DISABLE_SANDBOX`, and that
`check-dmg.sh` fails an Apple Silicon image with no `Applications` link, the
Intel bunki-core and a script passing `--no-sandbox`, then installs the
runner's zip with `install.sh` as on Linux, checking the installed app's
signature:

```bash
npm run check-versions
npm ci --ignore-scripts
mkdir -p build/electron
for arch in arm64 x64; do
  rm -rf node_modules/electron/dist node_modules/electron/path.txt
  npm_config_arch="$arch" node node_modules/electron/install.js
  mv node_modules/electron/dist "build/electron/darwin-$arch"
done
npm run typecheck
npm test
npm run build
(cd .. && CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -tags embedui -o desktop/build/core/darwin-arm64/bunki-core ./core/cmd/bunki-core)
(cd .. && CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -tags embedui -o desktop/build/core/darwin-x64/bunki-core ./core/cmd/bunki-core)
BUNKI_VERSION="$(git rev-parse --short=7 HEAD)" CSC_FOR_PULL_REQUEST=true npm run package:mac:arm64
BUNKI_VERSION="$(git rev-parse --short=7 HEAD)" CSC_FOR_PULL_REQUEST=true npm run package:mac:x64
scripts/check-zip.sh "release/bunki-$(git rev-parse --short=7 HEAD)-macos-arm64.zip" arm64 "$(git rev-parse HEAD)"
scripts/check-zip.sh "release/bunki-$(git rev-parse --short=7 HEAD)-macos-x64.zip" x64 "$(git rev-parse HEAD)"
scripts/check-dmg.sh "release/bunki-$(git rev-parse --short=7 HEAD)-macos-arm64.dmg" arm64 "$(git rev-parse HEAD)"
scripts/check-dmg.sh "release/bunki-$(git rev-parse --short=7 HEAD)-macos-x64.dmg" x64 "$(git rev-parse HEAD)"
(cd .. && packaging/test-install.sh desktop/release "$(git rev-parse --short=7 HEAD)")
(cd .. && packaging/tsuku/test-recipe.sh desktop/release "$(git rev-parse --short=7 HEAD)")
(cd .. && packaging/homebrew/test-cask-install.sh desktop/release "$(git rev-parse --short=7 HEAD)")
```

The `install-route` job builds the deb, and `install-route-macos` the Apple
Silicon zip, with the commands above, and each then runs the whole install route
with the tools' real installers. Don't run this one on your own machine: the script refuses
outside GitHub Actions, since it runs whatever the tools' main branches hold.

```bash
(cd .. && BUNKI_TEST_APT=real packaging/test-install.sh desktop/release "$(git rev-parse --short=7 HEAD)" --real-installers)
```

`test-cask-install.sh` needs Homebrew: it fills the cask from a
`checksums.txt` over those four files, runs `brew style` and `brew audit
--cask` on it in a local tap, installs it from the local zips into a
scratch Applications folder, uninstalls it, and checks a wrong SHA-256
fails the install.

Afterwards `node_modules/electron/dist` is gone; `node node_modules/electron/install.js`
puts the host's runtime back.

The release configuration, from the repository root with goreleaser v2 (Node 22
and Go as above). The snapshot build runs the page's install and build itself,
then builds the four embedded binaries into `dist/`. goreleaser writes no
checksums file: `packaging/checksums.sh` writes one `checksums.txt` over a
folder of assets, as the release does over all of them. The checks after it
use `sha256sum`, as on Linux, and need `RUNNER_TEMP` set as for the core:

```bash
goreleaser check
goreleaser release --snapshot --clean
test "$(find dist -maxdepth 1 -name 'bunki-core_*.tar.gz' | wc -l)" -eq 4 || { echo "expected 4 archives in dist"; exit 1; }
test ! -e dist/checksums.txt || { echo "goreleaser wrote dist/checksums.txt; its checksum should be disabled"; exit 1; }
mkdir "$RUNNER_TEMP/assets"
cp dist/bunki-core_*.tar.gz install.sh "$RUNNER_TEMP/assets/"
packaging/checksums.sh "$RUNNER_TEMP/assets"
test "$(wc -l < "$RUNNER_TEMP/assets/checksums.txt")" -eq 5 || { echo "expected 5 lines in checksums.txt"; exit 1; }
(cd "$RUNNER_TEMP/assets" && sha256sum --check --strict checksums.txt)
test "$(find dist -mindepth 2 -type f -name bunki-core -exec go version -m {} \; | grep -c -e '-tags=embedui$')" -eq 4 || { echo "expected 4 binaries built with -tags=embedui"; exit 1; }
test "$(find dist -mindepth 2 -type f -name bunki-core -exec go version -m {} \; | grep -c -e 'CGO_ENABLED=0$')" -eq 4 || { echo "expected 4 binaries built with CGO_ENABLED=0"; exit 1; }
```

### Releases

A release is cut with `/shirabe:release`, never by pushing a tag by hand. The
skill reads `.claude/shirabe-extensions/release.md` (its release check,
`scripts/release-preflight.sh`, and the tsuku update and checks it runs on
the releaser's machine afterwards), creates a draft release with the notes,
and dispatches `.github/workflows/prepare-release.yml`. That calls shirabe's
reusable release workflow, which refuses unless every job of `ci.yml` is
green on the release commit (the `required-checks` list), then tags the
commit `v<version>` with the notes as the tag's message and pushes the tag
with the secret `RELEASE_PAT` (a tag pushed with github.token starts no
workflow). bunki has no `.release/set-version.sh`: the version lives only in
the tag, so the push carries no commit, which main's branch protection would
refuse. Before that call, the job `readme-version` runs
`scripts/check-readme-version.sh` on the commit being released with a
read-only token, and the `release` job needs it, so a README that
doesn't cover the version pushes no tag. A minor or major release and a
prerelease need the link under the README's Status heading to name exactly
that version, and the pull request that brings a minor or major release's
feature changes it. A patch release (patch above 0, no suffix) also passes
when the README names the same major and minor version with a lower patch
number and no suffix, so it needs no README change; a README naming a newer
version never passes. `release-required-checks.yml` runs
`scripts/check-release-required-checks.sh` on any pull request that changes
a workflow, `scripts/`, the README or the release extension, so a renamed
`ci.yml` job can't silently refuse every release, and tests it, the preflight
and the README's version check. The dispatch takes `dry-run: true` to check everything, the README's
version included, and tag nothing.

Pushing a version tag (`v<major>.<minor>.<patch>`, optionally `-suffix`) runs
`.github/workflows/release.yml`; a prerelease tag, which the skill doesn't
cut, is still pushed by hand, and needs the README to name that prerelease.
Its `version` job, which every build job waits on, checks the tag's form and
runs `scripts/check-readme-version.sh` on the tagged commit, so a README
that doesn't cover the version builds nothing. Its `linux` and `macos` jobs build, check and
install-test the deb, the Linux tarball and the two macOS zips, and build
and check the two macOS disk images, from the tagged commit, as above, with
a read-only token. So does the `core` job,
where goreleaser builds bunki-core with `.goreleaser.yaml` (Linux and macOS,
amd64 and arm64, always with `-tags embedui`) without publishing, skipping
its own page build (`--skip=publish,before`) so the archives embed the same
`ui-dist` as the packages. The read-only `assets` job puts those four
archives, the packages and `install.sh` in one folder and writes one
`checksums.txt` over them with `packaging/checksums.sh`. Only the `release`
job can write, and it checks out and builds nothing: it checks the assets
against `checksums.txt`, attests every file's build provenance, puts the
files on the tag's draft (the skill's, or one it creates from the tag's
message when there is none, failing on two drafts or leftover files), and
publishes it. Nothing is code-signed beyond the macOS
apps' ad-hoc signature.

The release feeds six install routes, one procedure each under
`docs/install/`: the .deb and the .dmg, downloaded from the release and
opened by hand; `install.sh`; the Homebrew cask; the apt repository; and
tsuku's recipe. `install.sh`, fetched from
`releases/latest/download/install.sh`, installs the release's .deb with
`sudo apt-get install` on Ubuntu x86-64 (the one `_amd64.deb` line in
`checksums.txt`, downloaded into an owner-only `mktemp -d` folder), saying
first that it's about to ask for an administrator password; sudo runs only
`apt-get install` and `apt-get remove`, after a `sudo -v` check. Once the deb
is in, it removes the per-user copy earlier versions of the script unpacked
under `${XDG_DATA_HOME:-~/.local/share}` (version folders, `current` link,
launcher entry, icon), printing each path. On macOS 15 or later it stays per
user without sudo: `~/Applications/bunki.app` (copied with `ditto`,
signature kept). Another architecture, Linux without `apt-get`, a failing
sudo and macOS before 15 are refused before anything is downloaded. It
checks the download against `checksums.txt` and fails when neither
`sha256sum` nor `shasum` is there. Once the app is in, and on Ubuntu after
`sudo -k`, it brings niwa, koto and shirabe: `find_tool` looks for each where
the app does (the login shell's PATH and the folders `toolkit.ts` searches)
and compares its version with the package's `toolkit-minimums`; one the app
would accept is left alone, and for any other `ensure_tool` downloads that
tool's own `install.sh` from its main branch, whole, over HTTPS, and runs it
from stdin with no options, `sh` for niwa and `bash` for the others. Those
scripts aren't pinned or checked against a checksum, and they add a line to
the shell startup files. `ensure_plugin` then adds the shirabe plugin with the
`claude` the same search finds, unless the installed-plugins record lists it.
No `BUNKI_` variable reaches an installer or `claude` (`plain_environment`).
What a second search or the record says decides each result, a failed item
never stops the next, and the closing lines give the app, niwa, koto, shirabe
and the plugin in that order as `installed`, `updated`, `skipped` or `failed`,
a failed one with the command to run; the exit status is 1 when any failed.
`--app-only` leaves the tools and the plugin out, and then no startup file
changes. `--uninstall` removes bunki alone (on Ubuntu with `sudo apt-get
remove -y bunki`) and `--purge` the app's data too; `BUNKI_VERSION`,
`BUNKI_DOWNLOAD_BASE` and `BUNKI_TOOL_INSTALLER_BASE` (the last two `https://`
or `file://`, printed when set) override the version, the package's download
place and the tools' installers' (`<base>/<tool>/main/install.sh`), which
`packaging/test-install.sh` uses. That test's tool installers, `claude` and
`gh` are stand-ins that record what they receive, and so are sudo, apt-get and
dpkg-query on Linux unless `BUNKI_TEST_APT=real`, which the `desktop` and
`install-route` jobs and the release's `linux` job set so the deb is really
installed and removed on the runner. With `--real-installers`, which runs on
GitHub Actions only and which only the `install-route` and `install-route-macos`
jobs pass, it runs the route once with the tools' real installers instead. The Homebrew cask
`packaging/homebrew/bunki.rb` is a template `update-cask.sh` fills from a
release's `checksums.txt`. The `homebrew` job fills it from the published
`checksums.txt` and pushes it to `tsukumogami/homebrew-tap` as
`Casks/bunki.rb` with `packaging/homebrew/publish-cask.sh`, whose tap
address is a constant and whose token (`HOMEBREW_TAP_TOKEN`) reaches git
only as a `-c http.extraheader`; it stays off until the owner sets
`HOMEBREW_PUBLISH` to `true`, skips prerelease tags, and warns and does
nothing when the token is missing. The cask keeps quarantine. The `apt` job builds an apt
repository new from the release's deb, checked against the published
`checksums.txt`, signs it with `packaging/apt/build-repo.sh` and uploads it
to an S3-compatible bucket, never reading the bucket back; it stays off until the owner sets it up as
`packaging/apt/README.md` says. `packaging/apt/test-repo.sh` serves a
repository it builds over HTTP on 127.0.0.1, fetches the keyring from there
and reads it with apt through the README's source line; with
`BUNKI_TEST_APT=real`, which the `desktop` job sets, it also installs and
upgrades bunki through the system's apt, checks another key is refused, and
removes bunki, the source and the keyring on exit.

The tsuku recipe, `.tsuku-recipes/bunki.toml`, is read from main by
`tsuku install tsukumogami/bunki` (tsuku v0.16.0 or later), which takes the
version and the files from the latest release, so it works only once a
release exists. On Linux it installs the tarball under `~/.tsuku/tools/`
with a launcher entry running `bunki-launcher`, and prints a notice that
bunki runs without Chromium's sandbox on Ubuntu 24.04 and later; on macOS it
installs the zip for the Mac's architecture under `~/.tsuku/apps/`, linked into
`~/Applications`, and prints nothing. Both check the download against the
release's `checksums.txt`; the recipe pins no checksum. The notice's lines
are the ones `docs/install/tsuku.md` shows, its first a whole line under
that doc's heading "The sandbox exception on Ubuntu";
`packaging/tsuku/check-recipe.sh` checks that, that every address in the
recipe is under the release's download folder or the docs, that the recipe
never turns the sandbox off, and that its one app_bundle step, filled in as
tsuku fills it, names `bunki-<version>-macos-arm64.zip` on arm64 and
`bunki-<version>-macos-x64.zip` on amd64 under the release's download folder,
with `checksums.txt` and `bunki.app`, with a planted-violation `--self-test`.
That last check is static because tsuku v0.16.0 can't show the address
without a download: `tsuku eval --os darwin` fetches `checksums.txt` while it
builds the plan. `packaging/tsuku/test-recipe.sh` uses tsuku v0.16.0, built
from the commit that tag names (the commit is a constant in the script). On
Linux it installs the recipe against a package built on the machine. tsuku
can't be pointed at local files, so the test runs `core/tools/fakegithub`, an
HTTPS proxy with a certificate authority made for the run, which answers for
github.com, api.github.com and raw.githubusercontent.com with the recipe and
a release `v<version>` holding the package, and refuses every other host;
tsuku trusts it through `SSL_CERT_FILE` and runs under strace, and the test
fails on any write outside its scratch folder or any sudo. On macOS it
installs nothing: Go there trusts only the system's trust settings, and a
hosted runner refuses to let a job change them (`security authorizationdb
write` answers `NO (-60005)`), so the install from a real release is checked
by hand on a Mac. It runs `tsuku validate --json` on the recipe with both
proxies at a closed port, unpacks the zip with `ditto` to `bunki.app` alone
and runs `codesign --verify --deep --strict` on it, needing neither root nor
the network. `packaging/tsuku/macos-path_test.sh` runs that path on any
system with stand-ins for `uname`, tsuku, `ditto`, `codesign`, and `sudo`
and `security` answering as the runner did, and fails if it runs either.

## Conventions

- Commit messages and pull request titles follow Conventional Commits
  (`feat:`, `fix:`, `chore:`, `docs:`, `ci:`).
- Pull requests are squash-merged; the commit takes the pull request's title and body.
- No emojis in code or committed documentation.
- No AI attribution or co-author lines in commits or pull requests.

## CI

`.github/workflows/ci.yml` runs the jobs below on pull requests and on pushes to
`main`. A draft pull request runs the Linux ones only: the three macOS jobs,
`core-macos`, `desktop-macos` and `install-route-macos`, are skipped until it's
marked ready, which starts a new run of every job at the same head and cancels
one still going. Re-running all of a draft's run includes them too; re-running
only its failed jobs can leave them skipped. A run on `main` is always complete
and never cancelled. Branch protection requires none of these jobs today, so a
skipped or unfinished macOS job doesn't stop a merge: before merging, check that
all three ran and passed at the final head.

- `skeleton` checks that the required files exist and aren't empty, that
  `LICENSE` is the unmodified Apache-2.0 text, that every YAML file parses, and
  runs actionlint on the workflows. Keep its name, since branch protection may
  require it by name.
- `ui` runs the page's commands above and uploads `ui/dist` as the `ui-dist`
  artifact.
- `core` downloads `ui-dist` and runs the core's commands above on Linux, and
  `core-macos` runs the same steps on macOS through a YAML alias, so a step is
  written once. The two checks are named `core (ubuntu-latest)` and
  `core (macos-latest)`, the names `prepare-release.yml` lists. gofmt,
  golangci-lint, the lint-guard fixture and govulncheck run on Linux
  only, since what they check doesn't differ by OS; strace runs on Linux only,
  since macOS runners have no equivalent. On Linux it also checks out shirabe
  at v0.75.0 and checks bunki's list of the kinds that open a pull request
  against it, failing if that test was skipped. The workflow says why at each
  step.
- `desktop` downloads `ui-dist` and runs the desktop app's commands above on
  `ubuntu-24.04` (adding `bunki-launcher` to the tarball, running
  `check-launcher.sh` and checking the deb holds no `bunki-launcher`),
  checks that `check-deb.sh` and `check-tar.sh` fail a package
  whose bunki can run as Node and `check-tar.sh` a tarball whose
  `bunki-launcher` is missing or not executable, checks the tsuku recipe
  and installs it from the tarball, then uploads the deb and
  the tarball as their own downloads kept 14 days, with their SHA-256 in
  the job summary. A pull request from a fork runs the checks and the tests but uploads nothing.
- `desktop-macos` downloads `ui-dist` and runs the macOS zips' and images'
  commands above on `macos-latest`, then checks that `check-zip.sh` fails a
  zip holding the other architecture's bunki-core, a bunki that can run
  as Node and a file that turns the sandbox off, and that `check-dmg.sh`
  fails an image with no `Applications` link, the other architecture's
  bunki-core and a file that turns the sandbox off, leaving it detached,
  validates the tsuku recipe and checks the runner's zip unpacks to a signed
  `bunki.app`, runs the Homebrew cask
  checks, and uploads each zip and image as its
  own download kept 14 days, with their SHA-256 in the job summary. A pull
  request from a fork runs the checks but uploads nothing.
- `install-route` and `install-route-macos`, which share their steps the same
  way and are named `install-route (ubuntu-24.04)` and
  `install-route (macos-latest)`, download `ui-dist`, build the deb on
  `ubuntu-24.04` and the Apple Silicon zip on `macos-latest`, and run
  `packaging/test-install.sh`
  with `--real-installers`: `install.sh` with the real install scripts of
  niwa, koto and shirabe and a stand-in `claude`, in a fresh home. They fail on
  a changed file the guide or the README doesn't name, on a tool or plugin the app's own
  check refuses, and on a second run that doesn't skip them all. They have the
  read-only token and upload nothing, and no other job runs those
  installers. `prepare-release.yml`'s `required-checks` names both runs.
- `snapshot` runs the release configuration's commands above on Linux, with the
  workflow's read-only token, so a broken `.goreleaser.yaml` fails before a tag
  is pushed.

Keep the commands above and the CI steps the same; change both together.
