# Session marks and waiting

Read this before changing a session's mark, the hand-off notice, how a message reaches a waiting session, or what may leave the window as a signal. The desktop paragraph it mentions is in [desktop-windows.md](desktop-windows.md), and the session manager is in [core-own-sessions.md](core-own-sessions.md).

Each listed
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
the first list read after a cold start marks it as later reads do. A later time in
the record starts the 3 seconds again, since the session wasn't idle in between
though no look saw it, and an earlier one never moves them back (`idleEntry`). So
after the clock is set back, a turn no look saw doesn't start them again until the
records' times are past the latest one seen, or a look finds the session not idle.
How soon the harness writes the turn-end line after the idle record, and how many
turns get one, isn't established. When a
line too long to read (over 16 MiB) comes after that last turn-bearing line,
`transcript.LastTurnLine` gives an error, not the earlier line, so the mark
waits for the 3 seconds. An `idle`
record reads `working` instead while the session's job state,
`<harness home>/jobs/<short id>/state.json` (the record niwa reads to decide
whether a session is busy, at most 256 KiB, its `sessionId` matching), reads
`tempo` `active` or lists work in flight other than an armed self-wake
(`session_cron`), counted as niwa's `jobActivityFromState` counts it, and
nothing in it waits on a person (`state` or `tempo` `blocked`, a `block` or `needs`):
Replied means the session finished what it was doing. This follows niwa's busy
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
siblings, and keeps it out of the count and the Waiting screen; Overview has it under Can't
tell or gone. A gone session
can't be messaged: the messages route answers `refused` with bunki's own
reason `session-gone` in every mode, hold included, without running niwa;
the held loop hands a waiting message for it back as `returned` with that
reason, also without niwa; its held message is listed under
`held_elsewhere`, not on its entry (with two, one is under `held_beside`); and its conversation shows the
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
12-digit decision id). A line too long to read after that assistant line may be
the question itself, and nothing says whether it was, so the read gives an
error whatever the line held and the entry carries no `dialog_needs`: the wait
keeps its own row and notice. Only the task list (`marks.Marker.ReadWithTags`)
and the watch loop read them; the held loop, a send's mark and the
conversation's notice use `Read`, which reads no record for them. A task whose
permission request bunki holds is `waiting` with kind `permission` and
`card: true` whatever its record says, and `tool` is the name of the tool the
request is for. Nothing else of the request goes into the mark: its command, paths and
arguments are in the card alone. When the next request is held between the marks and the
cards of one look, the marks are worked out again (`Changed` in `Server.own`, at most
`maxGathers` times a look), so the feed doesn't name one request's tool beside another's
card.

## Two ways in, and looks that overlap

`Read`, `ReadWithTags` and `Marks` read the harness's files themselves.
`MarkRecords` takes records its caller has read, which must be the whole
sessions folder, opens nothing, and also says what an idle session's mark rests
on. Both share the table of when each process went idle. `IsWaiting`, the held
loop's last check before a send, gives no mark and leaves that table alone. The
marker's lock guards that table alone and is never held during a read, so looks
overlap, and one that started earlier can finish later.

A look that reads the files itself brings the table up to date and hands each
reading to `permreq.Table.Observe` before it reads any job state or transcript.
Keep that order: a reading held back by a slow transcript can lose the
permission wait that keeps a card open. `MarkRecords` can't keep it for its
caller, so the caller does: it calls once with the status records alone, reads
the idle sessions' job states and transcripts, and calls again with those in and
the same `At`.

Both tables go by when each look started. A look older than the newest one that
reached the table of idle processes changes nothing there, so it can't put an old
idle time back (bunki#329); the marks it gives are still its own. The two calls
for one look pass the same `At`, so the second is no newer than the first.

## Marks in the watch loop

`core/internal/watch` marks the listed sessions once a second, with a page open
or not, and more often while a stop waits to be settled (see below). It puts the
marks in the store (`status.go`). It reads the status records itself, each only when it changed, and marks from those with
`MarkRecords`. The page still reads the routes, which read the files at each
request, so the list's marks are no older than before.

- **Whose marks they are.** Marks, and what bunki itself knows of a session (its
  request, question, notice, held messages, and niwa's word that it can't be
  messaged), are kept in the loop, and each entry is written from them. A session
  niwa listed after the look began, or with another harness session, reads
  `unknown` until the next look.
- **A record that can't be read** stands as it was for one look, since the
  harness may be writing it, and is `unknown` from the second. The same goes for a
  job state file.
- **The harness's folder.** While it can't be read, or a look at it hasn't come
  back for 10 seconds, every workspace is marked out of date and the entries stay.
  A home folder that can't be worked out counts as that, and never as a folder with
  no records, which would turn every session Not running.
- **A slow record** holds up no lookup, message or commit: files are read and
  sessions marked with the loop's lock released. While a look is out, what bunki
  itself knows still changes, beside the marks of the last look that came back.
- **An older mark** can stand in the store for up to a second when a route's read
  is newer than the look the loop marks from. A turn's end can stand back longer
  there, while its stop is held.

Which of its readings reach the request table is under
[How a request ends](core-permission-requests.md#how-a-request-ends).

## A stop is shown whole

When a session's turn ends, the loop holds the stop (`hold` in
`core/internal/watch/stops.go`). The session's entry goes on saying Working, or what
the session waited on when no look saw it work since (its hand-off notice and koto's
last answer too, but no card or question to answer), until the marker says it's the
person's turn, koto has answered or failed, and the closing message is read. Then
the mark, the wait, the mode and the closing message go into one commit.

- **A limit.** 1.5 seconds (`answerWait`) after a look found the stop, the mark
  no longer waits for the answers: it's committed as soon as the marker has settled
  the stop, and the answers follow in one commit once they're all back.
- **What isn't held.** A permission request, a question and a dialog are committed
  at the look that finds them, and koto is asked afterwards. So is the mark of a
  session that was already stopped at bunki-core's first look.
- **What ends a hold.** A session that works again first never shows the stop. One
  that goes idle at a later time starts another. A stop no window shows asks koto
  nothing and waits only to be settled.
- **After a held request.** Its card goes at once, but the entry's wait stands until
  the stop shows, with `card` true and the tool's name. Whatever draws a card goes by
  the entry's `card`, never by `wait.card`.
- **A session that raised a need.** Whether its wait is read by koto's name for it goes
  by the mark the entry still has (`byName` in `raisers.go`), so its answer doesn't go
  before the stop shows. While the stop's own wait may turn out to be the same one,
  that answer stands and isn't read again.
- **Late lines.** A turn-end line that comes after 1.5 seconds shows the stop at the
  look that sees it, and with none the 3 seconds do. A reply written later still
  changes the closing message alone, in a commit of its own.
- **Noticing it.** Between the slow looks, each tick stats the status records of the
  shown sessions that work, and the job states of those idle with work running
  (`lookStops`). While a shown stop waits to be settled, each tick takes a whole look.
- **Who doesn't wait.** The routes, a send and the held-message loop work the mark
  out afresh and never see a hold.

This makes no claim on how soon an ordinary turn's end shows with a real harness,
since that rests on the turn-end line's timing.

## The hand-off notice, and sending to a waiting session

A `waiting` task with no card has a
hand-off notice in its conversation (`notice`: the kind, for a permission
request `not_held` when bunki doesn't hold it, `stood_too_long` when bunki
held it until the standing time ran out or `not_delivered` when the page's
answer didn't reach the hook, and `claude attach <id>`, the
niwa listing's `short_id` or else the session id, only when that id is 1 to
64 letters, digits and dashes starting with a letter or digit). The page
shows Waiting on you as the gold diamond with an exclamation mark
on it, a row of the mark table in `ui/src/Mark.tsx` that only that mark
draws, counts the session in the one count of what waits on the person,
over the list, shows the notice with a Copy control for the
command, and says on the message box's arrow that a message waits for the turn's end
(the arrow holds it). The page declines nothing at such a notice: a message that waits
goes at the turn's end. While a request's card or a question with an id is open,
"Decline and send" stands under it
(`POST /api/tasks/{id}/held/{message}/send` with the mode `decline` and that id), which runs
`niwa retask --json -- <target> <text>` without `--interrupt` and so ends
the prompt the session is stopped on. "Interrupt and send now" (`interrupt`), which
stands there for a Working task, adds `--interrupt`, as Command or Control with Enter or a click does
for a text in the box. Neither that nor a
plain send (`now`) declines a wait bunki-core knows of, nor does the mode `decline` of
`POST /api/tasks/{id}/messages`, which names no request and is handled as `now`: when bunki-core itself
marks the task `waiting`, or holds a request for it, by the time the message
comes, niwa isn't run. The message is held, and the answer carries the reason `waiting`, which the box says; with
nowhere to hold it, it's refused with that reason. A session that stops on a
person after that look and before niwa acts still has its call cancelled. When a send
answers delivered and bunki held a request for the task as it began,
`permreq.Table.Decline` ends that request as declined: its hook's connection is closed unanswered (the hook
exits 0 with no output), the card goes, its line reads `declined` (or, when
the harness ended the hook first, its `ended_in_session` line becomes
`declined`), and the answer carries `request_declined`, which the message
box's notice says. A refused (`busy` included, which still holds the
message) or unreadable send leaves the request and its card. The held loop
never delivers to a `waiting` task, and a held request marks its task
`waiting`, so a message held behind a card waits until the card is answered
and the mark leaves `waiting`, then goes under the usual rules.

A mark can be out of date by the time a message goes out: a session may stop
on a person while its transcript is read. So once a message is due, by the mark
or by the 10-second retry, the held loop asks `marks.Marker.IsWaiting` last,
right before the send. It reads the status records, then asks for a held
request, and opens nothing after that. When either shows a wait the message
stays held and no try is counted, so once the wait ends it goes under the usual
rules, with no delay added. A record bunki can't read or trust doesn't show a wait: the message goes
by its mark, as it would without the check, since holding it could hold it for
as long as such a record stays. The check asks `permreq.Table.Pending`, never
`Card`, and hands nothing to `Observe`: the table counts looks from when a card
is first handed out and closes it after two that show no wait, and this isn't
one of them. A short gap stays between this check and niwa's own read.

## The one signal that leaves the window

Exactly one
signal leaves the window: the desktop app's notification that a need became
stopped-on, raised by the main process (see the desktop paragraph [below](desktop-windows.md#the-bridge-and-notifications)).
The page never shows one: `ui/scripts/lint.mjs` fails on a desktop
notification, a sound or a badge in `ui/src` (`Notification`, `new Audio`,
`setBadgeCount`, `setAppBadge`, `dock.setBadge`, `dock.bounce`,
`flashFrame`, `setOverlayIcon`, `beep`), and
`desktop/test/notifications.test.mjs` holds `desktop/src` to an exact
allow-list: `Notification` only in `desktop/src/main/notifier.ts`, as one
import from electron, one `new Notification` of only title and body and one
`Notification.isSupported()`, and no sound, badge, flash or bounce; each
check has planted cases.

## Sessions that can't take a message

A task niwa refused a message to with `unknown-target`,
`job-entry-gone`, `instance-gone` or `transcript-gone` (a send or a held
delivery) is listed with `can_message: false` and the reason's sentence until
niwa lists it with another session id; that is kept in memory only, so the data directory still holds just `lock`,
`held/`, `makes/`, `plugin/` and `hook-path`, and `hook.sock` while
bunki-core runs (and `copy-id` and `sessions/` once bunki-core opens the
session manager, [below](core-own-sessions.md#the-session-manager)). The page then shows Session gone or
Can't tell in place of the task's mark, in the list and the conversation header, since
the harness process may still read idle and the mark alone would say Replied.

## Sessions bunki runs itself

`Marker.SetHeld` is given `Server.WaitsOnPerson`, which goes by whose the session is.
For one of niwa's it's the permission request bunki holds. For one of bunki's own it's
an open question too, since nothing else says that such a session waits: it has no
terminal, and its hand-off notice is never shown. Both read as `waiting` with kind
`permission` and `card` set.
