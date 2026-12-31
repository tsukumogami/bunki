# Listing, starting, reading and removing sessions

Read this before changing how bunki-core runs niwa: the task list, starts, sends, held messages, makes, the conversation reader, removal or lineage. How bunki-core finishes its work when it stops is under [Quitting](desktop-windows.md#quitting), and which of niwa's start warnings the page shows is in [ui-views.md](ui-views.md#warnings-shown-over-a-new-session).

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
in `core/internal/skills/config.go`, which skips table headers and keys inside
multi-line strings), since niwa writes the root's settings only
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
while the mark reads anything else starts that minute again, as does a spell
without attempts; one niwa has
refused as `concurrency` for `held.LockedLimit` is handed back too; what that
file can hold and how that limit is set are under
[Held messages](#held-messages)), makes a workspace when the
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
gets SIGTERM, then SIGKILL 11 seconds later (`api.MakeGrace`; niwa cleans up on
SIGTERM and ends by itself after 10) or once niwa's output ends; until niwa has
ended the run stays current, with `cleaning` set, so the page says niwa is
cleaning up and offers no retry; both signals are sent before bunki-core reaps niwa, so the group's number can't be another's yet
(`endGroup` in `core/internal/niwarun/make.go`); at most 100 records are read, any that
doesn't parse shown by its file name with dismiss only), and shows a task's conversation from the
agent's own record: every prompt (a slash command a person ran, a skill start
among them, as `/<name> <args>` rather than the harness's command tags, and a
message sent with `niwa retask` without what niwa puts ahead of it, but for one
from a niwa older than v0.67.0 with nothing declined and no worktree note, which
still shows niwa's notice that the session's authority changed (v0.58.0 and
later) and its authority block (v0.58.3 and later)), one line
per burst of tool calls (two or more where a permission request's line
stands beside its call), with what each call did and how it ended ("What each
call is told as"), every text
the agent writes (item kind `message` for text something else in the same turn
follows, `closing` for the turn's last text), and the harness's "Unknown command: /<command>" line (item kind
`unknown_command`, which the page shows as a notice that nothing ran: a session
started with a command its workspace doesn't have records nothing else). A line
longer than 16 MiB (`fsread.RecordCaps`) is passed over without being held, and
an item of kind `omitted`, with only an id made from the line's offset, says so
at its place, one item for each such line. What the line was isn't known, so
nothing is said that it could make wrong: text before it is a `message`, not the
`closing` one, a turn that ends with it gets no `no_closing` item, a prompt after
it isn't the request, and no window starts at it. A line with no newline yet is
still being written and shows nothing. A read that starts before a line that
doesn't end within the 256 MiB one read may take shows neither that line nor
anything after it. It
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
its "Earlier messages" control, at the old end of the items, over them,
asks `?before=<earliest start>` for the window before; a cursor that isn't a
window start of the record gets the latest window, which the page takes in
place of what it holds. Permission lines go into the window whose time range
holds them. At start it runs `niwa --version`
from `/` and compares the answer with `niwarun.MinimumVersion`: below it, the page
offers no start, as it does when niwa isn't on the search path or gives no
answer in 10 seconds. `niwarun.Versions` keeps that reading and takes it
again, with no restart, when the page asks for the workspaces, the makes, a
start, a make or a retry and the reading isn't ready, the niwa found on the search path is
another file (what a link leads to, its size and its time, an older time
counting too), or the workspace listing the page or a start asks for couldn't be read or a
start was refused as `usage` since (a make or a retry refused so doesn't count:
the page's next listing or start shows the same fault). While niwa is ready, its file stays and those calls succeed,
it runs no probe but the one before each removal, and none runs on a timer. A niwa gone from the search path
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
file, not a symlink, under the harness's `projects/` directory.

## A run whose output is cut short

Once a niwa started by `Runner.run` has ended, bunki reads what it printed for
at most `KillWait` (500 ms, `core/internal/niwarun/niwarun.go`), because
anything niwa left running can hold an output open. That limit strikes then,
and also when bunki doesn't get to the end of a long output in time. After a
niwa that exited 0 by itself, the run is cut short.

Of the commands that go through `Runner.run`, only a dispatch reads niwa's error
output. The others get the null device for it, so only their standard output
can be cut short. The koto runs in `core/internal/kotorun` do the same. Don't
set `cmd.Stderr` to `io.Discard` instead: exec then makes a pipe, and waits for
its end as for any other.

A dispatch, a send, a held message's delivery and a removal ask for what a
cut-short run printed (`keepCutShort`), and a whole answer that says the thing
was done counts as started, delivered or removed (`Result.ifWhole`): called
unreadable, it would hide that the thing was done, and invite the person to
start the same session or send the same message twice. A dispatch's answer
counts also when it names no session, as it does when it's read to its end. It
says that warnings may be missing (`Warnings.CutShort`), and a last warning line
with no newline is dropped, since it may be half read. A send or a removal says
nothing more than usual: bunki never shows what niwa prints on standard error
for those. Any other answer from a cut-short run is unreadable, a broken one and
one with text after it included. So is an answer that says the thing was done
from a niwa that exited with another code or was stopped from outside, that
bunki stopped at its time limit or as it shut down, or that printed more than
bunki reads. The listings and the version probe don't ask for a cut-short run,
so they get an error and none of the output: a listing fails, and the probe
reads the version as unknown, which holds back a removal and nothing else. A koto that exited 0 with its standard output still held
open is an error too, even when its whole answer arrived.

`workspace make` and `workspace retry` go through `Runner.stream`
(`core/internal/niwarun/make.go`) instead: it passes their lines on as they
arrive, and once niwa has ended by itself it waits for the end of the output
for up to 2.5 seconds, `KillWait` plus `leftoverWait`, not 500 ms.

## Held messages

A session's file under `held/` keeps up to two messages, each with an `id`
(`held.Kept`): one held for the turn's end, waiting, being sent or delivered,
and one bunki handed back. Only the first is ever sent. The file's own fields
are the held one's, with the other in `returned`, and it says `v` 2; with one
message it says `v` 1 and reads as it did before there were ids. An earlier
bunki reads that one too, up to the 192 KiB it reads, and leaves a longer file
or one with two messages alone, saying it can't read it. A message without an
id gets one when bunki-core starts.

Text held while a message waits is appended to it under the id it has. Text
held while one is being sent goes in its `pending`, and is a message with a new
id once that one is delivered. Text handed back while an earlier one is still
there joins it under a new id, so taking the first out by its id finds nothing
instead of taking text its reader never saw. A send cut off as bunki-core stops
is handed back whatever its length, after what's handed back already and after
a waiting message or text added to a delivery in flight, which it takes with
it. That delivery's own text comes after both if it's returned as well: kept
with the delivery, the send's text would go out a second time once the delivery
succeeded. A message held as bunki-core stops joins the one handed back too,
unless one is waiting or being sent, which it then joins, or the two would pass
128 KiB, when it's refused.

After six of niwa's refusals bunki can't tell whether the message arrived
(`refusal.Unsure`): `copy-left`, `copy-started`, `copy-kept`,
`wake-unconfirmed`, `woke-with-drift` and `session-unplaced`. niwa gives them
once it has tried to wake the session with the message. The answer to a send, and
a held message in the list, then carry `may_have_arrived`, and the sessions are
listed again as after a delivery, since the session may be running
(`watch.Loop.Sent`). That doesn't wait for the page to ask. A held message handed
back as `unreadable` carries it too. A text handed back with one of these
reasons, or with `unreadable`, keeps that reason when a later refusal's text
joins it.
niwa gives `stop-failed`, `settle-timeout` and `stray-session` before it hands
the message over, so their sentences say it wasn't sent.

`wake-unconfirmed` has a second case: Claude Code didn't start the session
because it doesn't trust the folder, but saved the message for the session's
next start. The conversation shows nothing then, so the sentence says that the
message may still arrive.

With `session-unplaced` (tsukumogami/niwa#2253) niwa says that it found another
session beside the one it tried to wake, and couldn't confirm that the message
arrived. The word counts as uncertain when Claude Code refused to start the
session too: the message is then saved, and sending it again could deliver it
twice.
The new listing shows the other session only if niwa has a session record of it,
and a session that started beside the woken one may have none. niwa's detail,
shown under the sentence, is then where a person finds it named. niwa's advice to
stop a session is a member of its own, `advice`, which bunki doesn't show. bunki
goes by the reason word, never by the detail's text, which niwa plans to word
differently from case to case. niwa printed the word in no release yet when
bunki learned it.

niwa's detail for the three copy words tells a person to remove, stop or wake a
session, which can be the one the message went to (tsukumogami/niwa#1929), so
`refusal.Detail` leaves it out wherever a retask refusal is shown: `actResult`
for a message sent now, `heldEntry` for a held one. The file under `held/`
still holds it. The other three words keep niwa's detail.

What bounds the file is `held.Reserve`, which counts a direct send in before
niwa is asked: at most 1 MiB (`MaxOnTheWay`) per session, and none while more
than 128 KiB (`maxReturned`) is handed back, when nothing more is held either.
`maxFile` allows for all of it at the six bytes JSON takes for a `<`; raise
it when either limit goes up.

The page reads one message per session, `held` on its entry or in
`held_elsewhere`. With two, that's the one handed back, and the other is in
the list's `held_beside`. In the store both are on the session's own entry, or
together in the list's `held_elsewhere` when niwa doesn't list the session or
it's marked gone, and never in both places. `DELETE /api/tasks/{id}/held?message=<id>` takes
out the one named, and the page always names the one it shows (`ui-views.md`);
an id that's neither's is 404 and changes nothing. Without a query, as a page
from before messages had ids asks, it takes the one handed back, else the held
one, and any other query is 400 rather than a guess.

`POST /api/tasks/{id}/held/{message}/send` sends the waiting message with that id
before its turn's end (`sendheld.go`). Its `mode` is `interrupt` or `decline`, and
`request` names the request or question a decline was offered for. A decline that
names none is held while the session waits, as one that names another is. `Store.BeginMessage` marks the message `sending` in its
file before niwa has it, so of any number of presses one sends:

| The message | The answer |
|-------------|------------|
| isn't this session's, or was delivered, handed back or taken back | 404 |
| is being sent | 409, `sending` |
| meets a request, a question or a wait in the terminal that its press wasn't for; an interrupt is for none | `held`, with the reason `waiting`: it waits on, and nothing is declined |
| meets a `busy` or a `concurrency`, or a bunki-core that's stopping | `held`: it waits on, under the loop's rules |
| gets any other refusal, or an answer that can't be read | as for a message sent at once, and the message is handed back with the reason |

What's open is read once, after the session's mark, which takes longer to read, and
only that request is ended as declined. A request that opens after it, while niwa
starts, can't be told from here.

Text held during that send is kept as during one of the loop's. `Store.end` closes
only the attempt it's given the id of: an own session's process that ends can have
the message handed back meanwhile (`HandBackNotGot`), with another one on its way by
then. No answer and no log line has the text.

The loop first sorts out a message for a session bunki runs itself
(`Deliverer.RunsItself`): niwa must never get one. It goes by rules of its own, in
[core-own-sessions.md](core-own-sessions.md#messages-from-the-window).

niwa answers `concurrency` when another niwa command has the session's lock,
such as bunki's own retask for a message sent with an interrupt, and it
answers so before it sends anything. The loop keeps such a message waiting,
whether the turn reads as ended or not, and tries it again under the usual
delays. After `held.LockedLimit` it's handed back with niwa's reason and detail.
That limit is `niwarun.RetaskTimeout`, when bunki ends its own retask, plus
`held.Retry`, so it moves with them; a retask run in a terminal has no such end
and can outlast it. The time (`locked_since` in the file) is counted apart from
a `busy`'s (`busy_since`): each answer clears the other's, and any third answer
clears both.

Both times, the `busy` minute and this one, count only while niwa goes on
refusing. When more than `held.RefusalGap` passes between such a refusal
(`refused_last`) and the start of the next attempt, as when the session waits on
a person, the next refusal starts its time again (`refusedSince` in `held.go`).
The time niwa takes to answer isn't part of that gap. These times are in the file,
so a restart of bunki-core starts one again only when it makes that gap longer
than `held.RefusalGap`, or, for the `busy` minute, when the mark doesn't read as
ended at the first attempt after it. A message sent at once shows the refusal at once, as before.

A pass of the delivery loop acts on the message it read: `beginAsRead` lets it
send that one or hand it back only while it still waits and hasn't been tried
since. Text added to it meanwhile goes along.
`core/internal/held/overlap_test.go` and `core/internal/api/heldoverlap_test.go`
hold an older pass or request up while messages change under it.

## Session names

A task is
named by the `current_name` niwa v0.57.0 and later report for a session a
person renamed after dispatch, when it passes niwa's display-text checks again
and holds at most 128 characters, and by its `session_name` otherwise
(`tasks.Shape`); the entry carries that `current_name` too, and a message
still goes to the session id, never to a name.

## Removing a session

`POST /api/tasks/{id}/remove` (`core/internal/api/remove.go`) removes a
listed session: its body is empty or `{}`, at most 64 bytes (anything else is
400), an unlisted id is 404 and one bunki couldn't look up 503 (see [How often
niwa lists sessions](#how-often-niwa-lists-sessions)), and the session id and
workspace root come from
the listed task only, as a `niwarun.SessionID` and `Folder` (one that doesn't
validate answers `unreadable` without running niwa). It runs `niwa cleanup
--json -- <session-id>` from the workspace root through `Remover`, counted in
the same runs as a send, so shutdown cuts it off inside `ShutdownLimit`, and
niwarun stops it after `RemoveTimeout` (five minutes); both answer
`unreadable`. It answers `removed`, `refused` with niwa's reason, the
sentence from `refusal.RemoveBlockedSentence` and niwa's detail, or `unreadable`.
The window says to try again in a few minutes only for `instance-in-use` and for a
`removal-gate` whose check ran out of time, which can pass by themselves in that time.
When the refusal's own reason is one of those two words, the sentence goes by
everything niwa lists in `blockers`. With a program in the folder and something else to
settle, it says that trying again helps only once that is settled; with a check and
something else but no program, it says only that a check stopped the removal. Any other
reason has its own sentence, whatever else niwa lists.
niwa has no word for a check that ran out of time, so `gateTimedOutRe` in
`core/internal/niwarun/remove.go` knows it by niwa's text; when niwa words it
another way, the window only says that a check stopped the removal. It says the same
when niwa writes that the check "was not started" for lack of a setting or secret, even
if the lookup was cut short. niwa's detail is where ending a program is spoken of, never bunki's sentence.
A session bunki runs itself is refused before any of this
([core-own-sessions.md](core-own-sessions.md#whose-a-session-is)).
Before each removal `cannotRemove` takes a version probe that began after the
request (`Versions.ReadFresh`, which no rest between probes holds back), and only
`ready` goes on. A `ready` about a niwa whose file changed while that probe ran is probed again.
Any other reading answers `refused`
without running `niwa cleanup`: `too-old`, `missing`, `unreadable` when niwa gave
no answer, and `version-unknown` when it answered with no version bunki can read
or its answer was cut short.
That last one still lets a start, a make or a send go on. The lowest version is
`niwarun.MinimumVersion`; `TestRequiredNiwaVersionAgrees` holds the app's
`MINIMUMS.niwa`, the install guides, `docs/bunki-core.md` and the release walk
guide `desktop/test/app-walks.md` to it.
One removal per session runs at a time: a second answers `refused` with
bunki's own `removal-running`. When niwa answers, the listing under way is
cancelled, unless two in a row were, and whoever asks from then on gets a newer
one. On `removed` the in-memory `can_message: false` entry for the task is dropped; a
held message for it is left alone and shows under `held_elsewhere` once the
session isn't listed (with two, one is under `held_beside`). The page asks for it from the menu in the conversation's header,
whose "Remove session..." every listed session has, gone ones included,
and none while the connection is lost (`ui/src/MoreMenu.tsx`). It opens
a question in the page (`ui/src/RemoveQuestion.tsx`, a `role="alertdialog"` naming the
session as the rail does, drawn over the whole conversation so that opening it moves
nothing; Keep it and Esc close it, send
nothing and give the focus back to the menu's button), and confirming posts `{}`
once through `removeSession` in `ui/src/api.ts`, the question reading
"Removing the session…" and the menu's item disabled until the answer. `removed`
goes home and reads the list at once; `refused` shows bunki-core's sentence
and niwa's detail under the header and leaves the session as it was;
`unreadable`, a request that doesn't reach bunki-core or an answer the page
can't read says bunki can't tell whether the session was removed and reads
the list; a refused credential takes the credential path. `ui/test/remove.test.tsx`
covers each.

## Lineage and roles

For each workspace root the page asks about, `GET /api/lineage?root=`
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
`core/internal/watch/lineage.go`). The page (`ui/src/lineage.ts`) asks on its
5-second timer, once for each listed task's workspace root, and once as soon
as the list names a root it has no answer for, and draws a
task under the task that dispatched it, to any depth; with no ok answer every
task is a top-level row. Each workspace's top level is grouped by the role
niwa reports as `dispatch_role` (niwa#1173; the task entry carries it, a value
bunki doesn't know reading `none`): running directors with their trees, then
managers, then workers and sessions with role `none`, then every session that
is Not running in the same role order, then gone ones, newest first within
each (`byRole` in `ui/src/lineage.ts`). The role is read from nothing else.
Siblings, the flat run and what waits aren't grouped, and with a niwa that
leaves the field out the tree is newest first as before. The Waiting
screen and Overview show what has been read so far, and the count has a plus
([ui-views.md](ui-views.md), "The rail and what waits"), until every listed
root's lineage has answered once (`settled` in `arrange`) and every top session
has had a needs answer.

## What each call is told as

A burst's item has a `list` of its calls (`pagedata.CallFact`), the latest 200 in
order, and `more`, how many came before those. The page draws them as
rows ([ui-views.md](ui-views.md), "What a session ran"). A burst split by a permission request gives each part its own calls. All of it is in
`core/internal/transcript/callfacts.go`.

- A call's id is a hash of the harness's own, so it stays the same wherever a read
  starts. A call with none goes by its line's id.
- `about` and `files` are all that's told of what a call was given. A command or an
  agent is named by its own `description`, exactly as written; a command without one
  by its program's name, and as "a command" when its first word isn't a plain name,
  since `TOKEN=... npm test` would show the token. No other tool's `description` is
  read: it can be what the tool sends. A file is named by its path in the session's
  folder and, anywhere else, by its name alone. The paths are compared as text; no file is looked at.
  When it isn't clear where a path leads, it counts as outside. An absolute one is
  clear. Any other is taken from where the session was only when it starts with a
  letter, a digit, `.`, `_` or `-` and has no colon, so `~/a`, `~name/a`, `$HOME/a`
  and `C:/a` give the last part alone, and so does every path with a backslash.
  The cost is that a relative `(group)/a`, `@scope/a` or `[id]/a` in the folder
  shows only `a`. When the path of the folder the session was in takes more than
  4,096 bytes in the record, it isn't used, since reading it costs its length for
  every call, and the file shows its name alone. Space around a path is dropped
  first. The words are cut at 200 characters and a file's name at 1,024. A command
  has no files at all, not a count of zero, because nobody knows.
- Nothing is taken from what a result says but its size. How the call ended comes
  from the marks beside it.
- None of it changes with time alone: no age and no growing size, since the store
  would then send the entry again each second. A late result or notice does change
  a burst many turns back, though, and the store then sends every item from that
  one on (`entry.tail`).

| State | What the record says |
|-------|----------------------|
| `running` | no result, and no later turn |
| `background` | the result says it was sent there, and no notice of its end was read |
| `done`, `failed` | a result without or with `is_error`, or a notice that says `completed` or `failed` |
| `denied` | an error with a `toolDenialKind` other than `interrupted` and `cancelled`, and none of the marks of `stopped` |
| `stopped` | an error that says it was interrupted or cancelled, or a notice that says `stopped` or `killed` |
| `unknown` | a later turn began, or a part of the record that could hold the result couldn't be read; or the harness says it doesn't know |

A result or a notice wins over `unknown` whenever it comes. `Call.Done`, which
places a permission line, is also set when a turn ends with no result, so the state
doesn't come from it. A window that ends before another reads up to 4 MiB on
(`laterCaps`) for the results of its calls. A call with none by then is `unknown`,
never `running`. It's `running` only when the record itself ends within those 4 MiB
and no later turn began, as in the latest window. No notice is looked for there, so a
call in the background stays `background`.

The names come from records written by many versions of the harness, from 2.1.263 to
2.1.358, some of them hosted by another program. They were looked at by field name
and fixed mark only.

- Each call has an `id` and each result names it in `tool_use_id`. Every line with a
  result holds one, and the marks stand beside the message, so they're read only on
  such a line. `is_error` is often left out for a call that went well.
- `toolDenialKind` stands on a refused call from 2.1.277 on. It's `user-rejected`,
  `permission-rule` (a hook's refusal too), `automode-unavailable`,
  `automode-blocked`, `automode-parsing-error`, `interrupted` or `cancelled`. The
  last two read `stopped` and the others `denied`. `cancelled` means that Claude Code
  itself called the call off, before it ran or while it did, and that nobody refused it
  ([claude-code#86650](https://github.com/anthropics/claude-code/issues/86650) and
  [#86001](https://github.com/anthropics/claude-code/issues/86001), which also names
  `automode-parsing-error`, seen in no record yet); a new message or a notice from the
  background can bring that about. The result's own text then says
  that the user refused, and bunki doesn't read it.
  `permissionDecision` stands beside it on some lines, and its `source`
  tells more: `user_reject` for a person in the terminal, `config` when nobody was
  there to ask, `hook` for a hook. `config` was seen with every kind but `cancelled`,
  so it doesn't say which one it was. A hosted session's line can also have
  `toolDenialUnanswered: "stream-closed"`; what that means isn't known, and it reads
  `denied` by its `toolDenialKind`.
- A call that was cut off says so in `toolCallEnded: "stopped_during_run"`,
  `interruptedBySendNow` or `interruptedByShutdown`, beside `user-rejected` too, so
  those are read first. `toolCallEnded: "end_unknown"` is the harness not knowing.
- `toolUseResult` has a `backgroundTaskId` for a command in the background, `isAsync`
  for an agent and `taskId` for Monitor and Workflow. The tools that keep a list of
  tasks have a `taskId` too, which says nothing about the background.
  `persistedOutputSize` is the size of an output the harness kept in a file.
- A notice is a user line whose `origin.kind` is `task-notification`, or that has no
  `origin`, as in older records, and starts with `<task-notification`; or it's an
  `attachment` with that `commandMode`. The call's id and the status come before its
  `<summary>`, which can be the agent's text and isn't read.

Not known: how a refusal is marked in a session bunki itself runs, whether a person
refused it on the card or the request's time ran out. No record of one was at hand.
If the harness leaves no mark, the row reads `failed` beside bunki's own line, which
says how the request ended. `resultBlock.ending` is the one place to change, and
never by the words of the result: those can say anything. An older harness, which
marks no refusal, has the same `failed`.

That has to be settled with a record of such a session before bunki offers sessions it
runs itself. The sessions niwa runs aren't affected.

`toolCallEnded: "stopped_before_run"` is rare, and was seen beside `cancelled`. It
isn't read: with no `cancelled` beside it, the call reads by its other marks.

## One spelling for a workspace's folder

niwa names a workspace's folder in two ways: `workspace list` gives it as it was
registered, with any symbolic link in it, and `sessions` gives it with links
resolved. The page compares folders as plain text, so bunki-core names every
workspace by its resolved folder before it reaches the page. The problem of a
`--workspace-root` bunki can't use names it as it was given, and a path bunki has never
been able to resolve goes on as it is. The page has no rule for this and shouldn't get
one. A make's record is the exception: it keeps the folder as the person typed it, so
where no workspace has that folder, `markNotFinished` in `api/start.go` and the page's
`madeWorkspace` and `recordWorkspace` go by the workspace's name. `recordWorkspace` looks
for the record's id before either.

`core/internal/spelling` does it. One `Settler` is made in `main.go` and shared by
everything that reads a folder from niwa or the command line:
`niwarun.Workspaces`, which also gives two spellings of one folder as one
workspace, the session list (`tasks/listing`), and `--workspace-root`
(`tasks.ResolveRoots`). A new place that reads a workspace's folder settles it
too.

- A look at the disk can hang, as when macOS asks about a removable volume. A
  caller waits 2 seconds at most (`spelling.Wait`) for all its paths together, then gets
  the folder remembered. A path has one look at a time, so a hung disk holds one
  goroutine and an older answer can't replace a newer one. The readings of niwa's
  workspace list are numbered for the same reason: the one at the start can end after
  a later one.
- `Settler` remembers where each spelling led. When a link can't be followed for a
  while, the workspace keeps its folder: a `--workspace-root` like that is
  still named, its sessions stay in the store, and it's in the store's out-of-date
  ones, as a workspace niwa can't read is. When niwa read the workspace all the same, its
  list says which sessions are there. `GET /api/tasks` doesn't read the store: it gives
  niwa's own list and a problem naming the folder. So when niwa can't follow the link
  either, the page has the reason and no sessions until the link works again, as with any
  workspace niwa can't read. A root that's gone, rather than out of reach, is
  a problem and its sessions go, as before. A link whose target isn't there, as on a
  volume that was ejected, counts as gone.
- While a link can't be followed, niwa names the workspace by the path as far as it
  could resolve it, which may be a spelling bunki was never given. `Settler` resolves each
  remembered link just as far and goes by the folder of the one that matches.
- A workspace registered both as its folder and through a link is one workspace. When
  niwa read it under one of the two and bunki knows where the link led, the session list
  drops the row niwa couldn't read.
- One folder isn't settled: a workspace whose make didn't finish is on the page under the
  folder the person typed until niwa lists it (`markNotFinished` in `api/start.go`).
- Nothing is remembered over a restart. When bunki-core starts while the link can't
  be followed, it doesn't know the folder, so it lists no session under that
  `--workspace-root` and reports the root, as it was given, as a problem. A window saved
  under the link says that the workspace can't be read. One saved under the folder says
  that niwa no longer lists its workspace, until the link can be followed again, and so
  does one saved under a link that has another link above it.
- A window saved under another spelling is sent on: `GET /` with such a `workspace`
  answers 307 to the same address with the folder in its place
  (`core-guards.md`). bunki-core reads niwa's workspace list once at its start for
  this, since a window's address is loaded before anything asks for that list. The
  page waits 5 seconds at most for it (`firstListWait` in `api.go`), in every window with a
  `workspace`, since only that list says whether it's another spelling. When niwa is slower, or
  that first read fails, the window stays on its old spelling. Once niwa does give a list,
  the window says that niwa doesn't list its workspace, until it's loaded again or the
  workspace is picked again. A window isn't sent on to a folder bunki has never
  been able to resolve.
- What a window tells its feed it shows, and `POST /api/refresh`, go by the same list
  without waiting for it (`Settler.WorkspaceNow`), so an old spelling gets the
  workspace's sessions over the feed too. The feed keeps what the page said and settles
  it again after each beat: a workspace niwa lists only later is right within 5
  seconds. The store and the watch loop compare plain text and are given the folder. The
  sessions name the folder, which the page may never have seen, so the feed also says
  which folder it settled each window's workspace to (`folders`, `core-guards.md`).
- A start goes by niwa's list in the same way (`start` in `api/start.go`). When the disk
  is slow at bunki's first look at a link, the page is given the workspace by the link, and
  a form opened then still names it so once the folder is known.
- Somebody who had saved a window under each spelling gets two windows on the one
  workspace.
- The app's record keeps the last pick (`default`) under the old spelling until the
  next pick, and is sent on each time.
- niwa runs in the resolved folder for a start, as soon as bunki knows it, and in
  it for `lineage`. It finds the workspace from its working directory, so either
  spelling works there.

Letter case isn't covered. On a Mac's disk, which ignores case, a workspace
registered as `/Users/me/Work` in a folder stored as `work` has the same fault:
niwa's session list gives the case the disk stores, and its workspace list the
case it was registered with. The system call niwa asks for the stored case needs
`unsafe`, which `.golangci.yml` keeps out of here. Reading the parent folder's
entries and comparing each with `os.SameFile` would give it without that.
Until then, registering the workspace again under the stored case is the way out.

## Conversations in the store

The watch loop keeps each open conversation in the store under `talk/<id>`, and
a stopped session's closing message in its session's entry
(`core/internal/watch/talk.go`). What's open comes from the feeds, for the koto
reads too (`core/internal/watch/open.go`); with none no record is looked at.

- A window counts until 30 seconds after its last answer (`silentFor`). The page
  says how long one has been silent, and the loop counts on from there.
- What an ended feed's windows had open counts for 15 seconds more (`endedFor`), so
  a broken connection isn't taken for a person leaving. The workspaces they showed
  stop counting at once.
- What was read for a window is kept 30 seconds after it went (`lingers`), and a
  conversation is read on meanwhile. A feed that comes inside them gets it in its
  first commit, and nothing is run or read for that. A person who opens a closed
  conversation again in the same page gets it read anew instead: what's kept can be
  older than the record by a look and a read.
- At most 32 conversations are open (`maxOpen`), first come first served. One
  beyond them has an entry that says it's read when another is closed, and gets the
  first place that's free. One that's only kept takes no place, and is kept only
  while there's one left beside those that are open: with all 32 taken it goes at
  once.
- A closing message is read while a window shows the session's workspace or has the
  session open, since a window may name an open session with another workspace, or
  with none.

`core/internal/conversation` puts a window's items and its permission lines
together, for the route and the loop alike, so the two can't differ. The route
keeps what only it does: saying that a conversation is on screen (`Viewed`), the
card, the question and the notice. The loop must never call `Viewed`: no window
has asked it for the card. `sameInStore` in `core/cmd/bunki-core` compares the
two in every case the tests of the route's items and permission lines read.

- An open conversation's record is looked at each tick. It's read when the look
  differs from the one before the last read, in size, time or file, when the
  session's permission lines did, when it's opened, or when a window asks for an
  earlier start. One that's missing, can't be read or was given up on is also read
  once a minute, and a start that's asked for doesn't hurry that. Don't compare the
  record's time with when a read began: a line written just after can carry a time
  from just before.
- One goroutine takes a tick's looks at records in turn (`takeRound`). With one for
  each, waking threads for 32 of them cost a third of what an idle bunki-core
  takes. A round that isn't done by the next tick has a look that hangs or is slow.
  That tick then gives each of its looks a goroutine of its own, those the round
  didn't get to included, so looks that hang, however many, hold the others up for
  a tick (250 milliseconds) at most. While a look is out, no other is sent to that
  record, and from the tick after that one goroutine takes the rest again.
- The loop and the route share two places for reads (`ConversationSlots`), which the
  route gives back before it writes its answer. The
  route answers 503 when both are taken. The loop waits, closing messages behind
  open conversations, and one closing message at a time. A route's read has no
  time limit, so two that hang keep both places and the loop reads nothing.
- A read that takes 10 seconds loses its place and counts for nothing once a
  newer one has stood. Four can be out for one session, and then no more start.
  Shutdown doesn't wait for them, since they run no program.
- A conversation that has been open for 10 seconds with nothing read of it gets
  an entry that says so, whatever it waits for: a look, a read, a place, or one
  of its four reads to end.
- `Talk.record` is another name when the file is another one, got shorter, or
  nothing starts where the entry did. Starts in the old one then count for
  nothing. A file written over in place that's no shorter and has a line at the
  same place isn't noticed, nor is it by the polls (`pollCache`).
- `TalkItem.at` is `pagedata.Item.Offset`, where the item's line starts, which the
  page isn't sent. A `no_closing` item has the place of its turn's last line that
  made anything, so a window that starts in that turn keeps it.
- A closing message is read once per stop: while the mark is `your_turn` and the
  record's `statusUpdatedAt` is the same, since a whole turn can pass between two
  looks. While the stop is held ([core-marks.md](core-marks.md#a-stop-is-shown-whole))
  its record is looked at each tick, and read once more when the turn-end line is seen.
  When the record had no turn-end line, it's looked at once a second and
  read again when it moved. The message is the last turn's own; a turn that ended
  without one has none.

- An open conversation whose record goes or can't be read keeps the items it had,
  with what went wrong in `status` and `error` beside them, until there's a record to
  read again. They go when the conversation is let go: 30 seconds after its last window
  closed, or at once when one opens it again in those 30 seconds. A session with another harness session's id starts anew: those items
  were never its own.

## What one call was given and answered

`GET /api/tasks/{id}/calls/{call}` (`bunki.call/v1`, `core/internal/api/calls.go` and
`core/internal/transcript/calltext.go`) gives the whole of one call's input and
result, read from the record at that moment. With `?agent=<id>` the call is that
agent's. `{call}` is the id the conversation has for it.

- No request can say what to read. The open conversation has a table of where the
  record has each call (`watch.talk.calls`, one for the session and one for each of
  its agents a page read), and an id that isn't in it, or in the next one, reads no record. The loop fills
  it for what it reads, and the two conversation routes for the parts and agents they
  answered with. It goes when no window has the conversation open any more, 30 seconds
  after the last, or at once when a window opens the conversation again in those 30
  seconds. The loop reads at most 32 open conversations and has no table for the others.
- A page that reads without the feed has a second table (`watch.placed`), of what the
  two conversation routes found. A conversation is in it for 30 seconds after a route's
  last read of it or of one of its agents, open on the feed or not, and for no longer
  than niwa lists it. It has the loop read nothing. It holds at most 32 conversations
  and 50,000 calls in all, and the conversation read longest ago goes first. One with
  more calls than that alone keeps the newest of its last read. A read that found no
  call takes no place, and neither does a late answer of a session niwa doesn't list, or
  of another harness session than the one it lists. With ids as long as the harness's a
  call takes about 190 bytes, so the table at most about 9 MiB (`TestWhatPlacesCost`).
  The bounds count calls and not bytes: longer ids, or many agents with a call or two
  each, take more.
- The page reads the conversation it shows every 5 seconds, in a window behind another
  too, but it waits for the session list's read to end first, and a computer sleeps. So
  30 seconds can pass between two reads, and an earlier part or an agent is read once. A
  call asked for later than that is `not_in_record`, or for an agent that's gone a 404.
  The page then reads the part the call is in again and asks once more
  (`OutputTab`'s `refresh`).
- Both tables have the harness's id for the call and two places, never any text.
- A place can hold something else by the time it's read. The line there has to have
  the harness's id, and a result has to name it. If it doesn't, the record is searched
  once from its start, or for a result from its call's line on. So a call is never
  answered with another one's words. One the harness gave no id goes by its line's
  `uuid`, and with neither it's `not_in_record`. No result can name a call without an
  id, so its status stays `no_result`.
- The harness's home can be a link, and so can `projects/` in it: where they are is the
  user's own choice. Below `projects/` no link is followed on the way to the record: the
  answer is `unreadable`, though the conversation route reads a record when a project
  folder is a link to another folder under it. A link at `tool-results/` in the
  session's own folder or at a kept file leaves the result with `rest_gone`. So does one
  at the session's own folder for a call of the session's own. With that folder, the
  agents' folder or the agent's record a link, an agent's call is `record_gone`, or a 404, as if the agent
  weren't there.
- `status` is `ok`, or `no_result` for a call that has none yet, `record_gone`,
  `not_in_record`, or `unreadable`. The last is also a search that stopped at the
  limit of one read (256 MiB), a result that could be in a line too long to read, and
  a read that took 10 seconds. A line before the call that couldn't be read isn't
  counted: when the call isn't found either, it's `not_in_record`. Such a line can't be
  the call's own, since a conversation's read has the same limit for a line and gives
  no call from one it couldn't read.
- An agent the session hasn't got is a 404, and the answer doesn't repeat its id. When a
  page had read the call its record was there, so then it's `record_gone`.
- A result longer than the record takes is in `<session>/tool-results/`, named by
  `persistedOutputPath` in the line's `toolUseResult`, with its size. Agents' are in
  the same folder, the session's. Only the last part of that path is used, in the
  session's own folder, and the file has to be a plain one of that size. If not, the
  answer has what the record holds and `rest_gone`. What the result's text says of a
  file is never used: a command can print any path.
- Beside some results, those of WebFetch and Grep among them, the harness sets no such
  fields. What the record has then starts with `<persisted-output>`, and the file is
  named after the call: its harness id and `.txt`. Only that name is looked for, in the
  same folder, whatever the text says, and no size is compared. If it isn't there, the
  answer has `rest_gone`, also for a command that only printed that mark. A line with
  several results goes the same way: its fields don't say whose they are, so they
  aren't used.
- The harness's records have `api-request-blob` lines too, which repeat results without
  the fields. They aren't lines of the conversation, so don't count them.
- An input is given in parts, `removed` and `added` for each edit in turn, in this order
  also when the call has them the other way round. In one over
  256 KiB a part in the middle can be missing, counted in `left_out` of the part
  before, so a page pairs two neighbours only when that's 0. Two neighbours can also be
  of two edits, when a call gives one text for each, which the harness's own don't. An
  input of over 2000 parts is given as its JSON, in one.
- One such read runs at once, in a place of its own (`callSlot`), so none takes a place
  from a conversation. It ends at the next line when the page has gone. One that hangs
  on a disk keeps the place, and those behind it are `unreadable` after 10 seconds. The
  wait counts in those 10 seconds, so of several long searches asked for at once, as
  after a large record was replaced, the last can be `unreadable` with nothing wrong.
- An error's words never leave the read, since a decoder's can quote the record, and
  neither do a panic's.

## How often niwa lists sessions

Every listing and lineage read is run by `core/internal/watch`: one `Loop`,
made in `api.New`, that `main.go` runs through `Server.Watch`. It puts the list,
each session and each workspace's lineage in the store (`core/internal/store`)
and answers bunki-core's lookups. At most one listing, and one lineage read per
workspace, runs at a time; whoever needs one joins it.

With no page open the loop still runs niwa, but only on a sign that it could
answer differently: while nothing changes it runs none, however long that lasts.
So whatever bunki takes from niwa's answers needs a sign of its own, and a new use
of them needs one looked at too. `TestNiwaOnSignsAlone` has a case for each. Once
a second the loop looks at:

- `.niwa/sessions`, `.niwa/watch` (sessions under review), `.niwa-launch`,
  `.niwa-launch/session-state` and `.niwa-lineage` in each workspace, the last for
  the lineage alone.
- `.niwa/workspace.toml` in each workspace, which goes with the workspace's folder,
  and niwa's own `config.toml`, which names the workspaces (`niwarun.ConfigFile`:
  under `XDG_CONFIG_HOME`, else `~/.config`). Whether they changed is all that's
  looked at, never what's in them. On the first look one that's missing has no time,
  so the time of the folder it was in stands for it. A workspace niwa's answer calls
  missing that's there at the first look at it has the sessions listed once more: a
  disk put in between the two gives its files no new time.
- The harness's status records and the listed sessions' job state files. A record
  of a session niwa hasn't listed has one listing run, and so does a job state that
  came, went or names the session differently: niwa goes by a session's job when it
  says whether the session is there. A session whose last status record goes has one
  run too, whatever its mark was, as an extra look at the point where most sessions
  change.
- The turns of a session a window shows, when niwa holds its mode as `auto` and koto's
  last answer left the mode to niwa's facts, or koto hasn't been asked. When a person
  last used it, which its mode then goes by, has no file of its own bunki looks at.
  So the start of a turn, and leaving a permission request, a question or a dialog,
  have the sessions listed (`signTurn` in `core/internal/watch/stops.go`). A stop
  whose mode rests on niwa's facts goes by the last listing when that began after
  both the newest prompt in the conversation record and the last time the session
  left one of those, and has one run when none did.
- Whether niwa's answer goes with those files, for a session with no process. One
  niwa counted as there with no job state left ended before the first look at it.
  One niwa couldn't tell of has a job state that can be read by now, or none any
  more, as when niwa was asked while the job's folder was being removed. Either has the
  sessions listed once for each answer niwa gives (`signEnds` in
  `core/internal/watch/status.go`).

Seven things have no sign. niwa counts another agent's session as ended once it has
been idle for a day, but bunki shows those as Can't tell whatever niwa says. A
folder niwa may no longer read, though its time can still be read, shows as out of
date only after the next listing that something else runs. A person's use of a
session that no look saw working, as when a second question follows the first
within a second, counts from its next turn on. And a session
niwa couldn't tell of twice, since its job's folder was still there at the second
listing, stays Can't tell until the next one that something else runs: bunki looks at
the job's state file, not at the folder. The same holds when niwa couldn't tell
because it doesn't trust the folder all jobs are in, and that's then put right. A
workspace that goes and comes back between two looks, with the old times on its files,
was never seen to be away. A `.niwa/sessions`, or another folder of a workspace the
loop looks at, that's a link counts as missing, so nothing in it signs. The
last is one session's own file, niwa's record of it or its state, that can't be read
while its folder can: niwa's answer then lacks the session, or its mode, until the
next listing after the permission is given back.

The clock runs niwa only to try again what couldn't be read: a minute after the
last listing the sessions are listed again (`unsighted` in
`core/internal/watch/watch.go`) in each of these cases.

- A workspace is marked out of date, because niwa couldn't read it, bunki's own look
  hangs, or the harness's `sessions` folder can't be read. niwa says that it couldn't
  read one in three ways, `root-unreadable`, `mid-refresh` and `sessions-unreadable`,
  and all three count (`Unread` in `core/internal/tasks/tasks.go`). Giving a
  permission back moves no time.
- The look at niwa's configuration hangs.
- niwa's last answer was no listing, so the session records stand in for it. A niwa
  that's updated or repaired moves nothing bunki looks at.
- A workspace named with `--workspace-root` isn't there. The loop looks only at the
  ones that are.

The lineage isn't read on the clock in these cases: once a workspace's files can be
looked at again, the look finds whether its folder changed. A lineage read that failed
is tried again after a minute, or 2 seconds after it ended on a sign. A listing that
failed is tried again after 5 seconds, sign or not.

A file dated up to 50 milliseconds (`clockLag`) before a run began counts as
written after it, since Linux dates files by a clock that's a little behind;
without that, a session's record could pass for one the listing had left out, and
niwa wouldn't be asked again. It costs a record one more listing at most. A clock
that jumped is a sign too. A run only a sign asks for starts 2 seconds or more after
the last one ended; what bunki itself did and a make's end don't wait for that. The folder looks are one
goroutine per place, since a look at a volume that doesn't answer never returns;
after 10 seconds its workspace alone is marked out of date, or every one when
it's the harness's folder. A link, or anything else that isn't the kind of file
expected, counts as missing, with two exceptions. At the harness's `sessions` folder
a link is followed, since the page's list reads it so, and one that can't be read as
a folder marks every list out of date. At niwa's `config.toml` and a workspace's
`.niwa/workspace.toml` a link is followed because niwa follows it, so a change to the
file it leads to is a sign. The look at the harness's folder also marks the
sessions ([core-marks.md](core-marks.md#marks-in-the-watch-loop)).

A listing that fails, or takes 10 seconds, marks the list out of date and why,
keeps the sessions, and is tried again 5 seconds later. When four that were
given up or cancelled still haven't come back, no other listing is run until one
has, and it fails with that as its reason; each workspace's lineage reads have
the same limit of their own. A failed lineage read marks only its workspace's
lineage.

A listing begun before niwa answered a start, a message or a removal can't
know of it, so it's cancelled and run again, and no one gets its answer. After
two in a row thrown away the next one stands, or steady sends would keep the
list from ever coming; whoever asked after the last of them still gets a newer
one, and a session removed meanwhile stays out of it. A start does the same to
the lineage reads. A session niwa says it removed is out of every lookup before
the removal is answered. One niwa gave no readable answer about takes nothing
from the page, a message or a permission answer say, until a listing has told of
it, and a listing that can't read its workspace hasn't. A message already held for it is still tried when it's
due, as one for a session that isn't listed is, and niwa refuses it when the
session is gone.

Who looks a session up decides how long it may wait:

- A message, a removal, a permission answer, a presence word and the first look
  of the permission hook's match (`ForAct`, `BySession`) go ahead on what's known, however old, so
  a niwa that hangs holds up none of them. A session that isn't known has one new listing, or the one another miss
  has just set off. Since a message can go to the session id a resume elsewhere
  has just replaced, a refusal that takes the message box away holds only until
  niwa lists the session with another id.
  What a request gets when the session isn't found (`findToAct` in
  `core/internal/api/api.go`): 404 only when a listing read every workspace
  the session may be in and the session isn't in it, and 503 with the reason
  `sessions-unreadable` when that listing failed or took too long, the request
  ended before it answered, or it couldn't read one of those workspaces
  (`WorkspaceUnread` in `core/internal/watch/listing.go`): the session may be
  there (bunki#374). For a session bunki has listed since it started, only that
  session's own workspace counts (`homeByID`, `homeBySession`): one that was
  removed, or that niwa stopped listing, gets the 503 while its workspace can't
  be read, since only a listing that reads it tells the two apart, and 404
  whatever becomes of the others. When the listing doesn't name that workspace
  at all, any unread one counts: niwa gives the path a workspace was registered
  with while it can't follow that to the folder, and lists sessions by the
  folder. Such a session stays in the list too (`withUnread`), and so do those of
  a workspace niwa dropped, until every workspace bunki-core lists is read. For one
  it never listed, any of them counts,
  so an unknown id gets the 503 for as long as one stays unread. An unread
  workspace outside the ones named with `--workspace-root` doesn't count. One
  that's named does though bunki-core can't use its folder, as long as niwa
  lists it as unread (`Counting` in `core/internal/tasks/tasks.go`); a named
  folder niwa says nothing of is a mistake and counts for nothing. Nothing has been done
  for the session by then: no message is sent or held before the lookup. So the
  page says a message with that 503 wasn't sent and keeps its text, and says "couldn't read niwa's answer" for any other 503. For an answer
  to a request it says to try again, and for a removal that it can't tell.
- The permission hook's match (`AwaitSession`) then goes on for a session that
  isn't found, whatever the reason, until its request has waited 30 seconds: niwa
  may be starting the session just now. It looks again each time a listing that
  worked stands, and runs none for that: a start's end and a change in a sessions
  folder set one off anyway. In case no change was noticed, the lookups that wait
  share one listing of their own (`askForWaiters`), asked for when the oldest has
  waited 15 seconds, so that even one that takes its full 10 seconds ends within
  the 30. One that has to wait first, for a slow listing under way or for the 5
  seconds after a failed one, may come too late, and the request goes back. It
  counts for every lookup that has waited 10 seconds by then; a later one asks
  again. So a request costs at most two niwa runs of its own, the first look's
  among them. A group shares the late one, and a first look is shared by those
  that come while the same niwa run is under way. The page's own acts (`ForAct`)
  don't wait: the page has a session's id only from a listing or a start that
  ended, and by then the record is there.
- The held messages' and the presence leases' loops (`Tasks`) never wait once
  the first listing has ended. A waiting message's session that isn't known sets
  off one listing, not one per look.
- A request that only reads something of a session (its conversation, steps,
  wait, raiser's wait and mode, the lineage) takes the
  listing under way, else the last one while it's at most `RecentList` (10 s,
  twice the page's refresh) old and nothing was started or sent since, else a new
  one (bunki#215). After a listing that failed or couldn't read a workspace, a
  conversation read of a session it lacks gets what an act on it would, so the page keeps what it shows; the steps, needs, wait,
  raiser's wait and mode reads still get 404, since most of them use a 503 for
  "busy, ask again" and the page would have a failing niwa list its sessions
  once more each time. `recent=1` and the needs reads go on
  with the last one after a
  start or a message too, since both only need the session to be listed.
- The page's list takes a new listing, or the one under way.

The workspaces a presence word may name, and the ones the default folder for a
new workspace is worked out from, are the last listing's too (`Workspaces`), so
neither runs `niwa workspace list`; a start and the new-session form still do.
Before the first listing there are none. A presence word is refused then, and the
page says it again; the default folder waits for that listing (`FirstEnded`),
since the form asks for it once, and is the home folder when the listing fails.
A workspace made a moment
ago counts once the listing its make's end sets off is in. A folder that's gone
since the last listing isn't offered, nor one that doesn't answer a look within 2
seconds (`parentWait`).

The workspace check has no age limit. While niwa fails, it goes by the last
listing niwa gave, however long ago that was, and so does the session's. A
presence word for a session bunki knows is therefore answered 200 where it was a
503 when each word ran `niwa workspace list`. All such a word can do is take or
release the 120-second lease on that session. A permission answer goes ahead the
same way, but still has to match a request that's held. A word for a session
bunki doesn't know is a 503 while niwa fails or can't read a workspace the
session may be in, by the same rule as an act, whichever workspace it names, but for a `left` or `away` that lets go of a lease
still held. `Workspaces` leaves out one that's `root-unreadable` or
`mid-refresh`, so a word that names it, with no session or with one bunki
knows, gets 404 until niwa reads it. There a `left` or `away` for a held lease is
refused too, and the lease runs out by itself. `open` gets none of these
checks and no lease (`core-own-sessions.md`).

What niwa prints that's neither a listing nor a refusal is answered from the
session records (`core/internal/tasks/records`). That counts as a listing that
worked, so its sessions replace the ones known: none at all unless workspaces
were named with `--workspace-root`. The records name no workspace, so
`Workspaces` keeps the ones of the last listing niwa gave.

Marks, waits and permission
requests are read afresh on every request, not taken from the list, but for
two things only niwa reports: a session with no process record reads `gone` or
`not_running` from the list's `exists`, and the mode route takes niwa's mode
and person activity from it. The
page's timer also waits, after a list read slower than about 3.3 seconds
ends, half as long as it took (`listRest` in `ui/src/App.tsx`), so slow
listings don't run back to back; a start and a moved change count don't wait, and a read that timed out sets no wait. `core/internal/api/pace_test.go` counts the fake niwa's listings
over the page's requests, `core/internal/watch`'s tests count them over a clock
of their own, and `ui/test/listrest.test.tsx` covers the timer.

## The agents a session started

`GET /api/tasks/{id}/agents` (`bunki.agents/v1`, `core/internal/api/agents.go`)
lists them, from `transcript.Agents` in `core/internal/transcript/agents.go`. The
sessions niwa's lineage lists as started by a session are no agents and never
in it. The harness doesn't document the files, so what's below was looked up by
field name in records of harness versions 2.1.266 to 2.1.358 before the code was
written: the names and the small files across sessions, what the records hold in
samples of each version.

What the files hold:

- An agent's record is `<session>/subagents/agent-<id>.jsonl` beside the session's
  own, and its small file `agent-<id>.meta.json`. Ids are letters, digits and
  dashes. An agent of an agent is in the same folder. A few records have no small
  file.
- The small file, always short, has `description`, `agentType`, `toolUseId`
  (the call that started it) and, for an agent an agent started, `parentAgentId`.
  It has no time. That of an agent started under a name, as a member of a team,
  has the `name` and names no call.
- `finished` in it is there from 2.1.301 on, only ever as `true`. Agents whose
  notice says `failed` have it too, so with no notice it can hide a failure: the
  agent is listed as finished. Agents that were killed don't have it.
  `stoppedByUser` is rare, and was never seen beside it.
- The notice of an end starts with `<task-notification>` and has `task-id`, the
  agent's id, and `status`: `completed`, `failed`, `killed` or `stopped`. Its
  `tool-use-id` can be missing or another call's, so nothing goes by that. It's in
  the starter's record, or for an agent of an agent in the session's.
- A notice is on a `queue-operation` line (`operation` `enqueue`, text in
  `content`), and again where it's delivered: a `user` line whose `origin.kind` is
  `task-notification`, or an `attachment` line of type `queued_command` whose
  `commandMode` is. In 2.1.266 to 2.1.281 the attachment has no `origin`. In an
  agent's record the `user` line is marked `isMeta` and words of the harness stand
  ahead of the tag. The first copy's time is taken for the end's. The second mostly
  comes soon after, but can come much later.
- An agent can end twice in the same words. One text is rarely queued twice: mostly
  almost at once and with no work between, which is one end, and sometimes well
  apart with work between. So a text queued again more than 5 seconds after it first
  was is another end, at that time.
- The result of the call that started an agent has `toolUseResult.agentId`. With
  `status` `async_launched`, or `teammate_spawned` for one started under a name, it says
  nothing of the end. With `completed` the call waited for the agent and its end is
  there.
- An agent started under a name has no notice and no `finished`. Each time its turn
  ends the harness tells the session so, on a `user` line with `idle_notification` in
  it. That isn't read. The line can come much later, when the session next takes
  messages, or never, it has no mark that says whose it is, and another agent's text
  can copy it.
- An answer that ended its agent's turn has the `stop_reason` `end_turn`. Written as
  several lines it has that on each, and the text is in the last. One that failed is
  marked `isApiErrorMessage`, with `stop_sequence`. A turn that was broken off ends
  with the harness's line `[Request interrupted by user]`, or `[Request interrupted
  by user for tool use]`, alone in its `user` line. Behind an end the harness can
  still write lines with a time, but of other types than `user` and `assistant`.
- An agent's record is rarely written to more than 5 seconds after its newest end.

Which call started an agent: the one its small file names. When it names none, the
first call by time whose result names the agent. That's nothing to go by while the
records are still being read, or when that of its starter can't be, so the call is
absent then.

How an agent started under a name stands: the last `user` or `assistant` line of its
own record decides. An answer with text that ended its turn makes it finished, a
failed one failed, and the harness's word that it was broken off stopped. No other
line does, also not one with a `stop_reason` that isn't known: an agent that works
must not be told as done. The next line puts it back to work, with no 5 seconds'
grace, since new work can come within a moment. It's finished too while it waits for
a task it left running.

How an agent stands: its newest end decides, and for one started under a name that
last line is an end too. For the others, a line in their own record more than 5
seconds after the end, by the times on the lines, means they're at work again. With no
end read, `stoppedByUser` gives stopped, `finished` finished, and an error as the
result of the call that started it unknown. Any other is working while its session is
working or waiting on the person, and unknown otherwise. It's unknown too when the
record of the agent that started it can't be read, since that may hold its end.

What isn't known, and what follows:

- How a call that waited marks an agent that failed or was stopped. Its result is
  taken to be an error then, and the agent reads unknown.
- An agent started under a name that was stopped in the middle of its work, with no
  word of that in its record, has nothing that says so. It reads working while its
  session does. So does one that has ended but has no small file, or one that's torn
  or too big: the `status` of its call's result isn't asked whether it was started
  under a name.
- Whether the harness ever gives an agent more on an `attachment` line right after an
  end. It would read as ended until its next `user` or `assistant` line.
- Whether a later call's result names an agent too. If the starter's record is
  missing, or the first call's result shares its line, the later call is told as the
  one that started it.
- Other agents were seen to go on by themselves after they were broken off. One
  started under a name would read stopped until then.
- What a notice with no `status` means (rarely seen, in 2.1.347). It's passed over.
- An agent with no small file, or one that's torn or too big, isn't known to be
  another agent's. When it is, and its notice is only in that agent's record, that
  record isn't read for it, and the agent can read working.
- An agent's agent whose notices are only in its starter's record can't be told to
  have ended twice in the same words: a delivered copy can come late, so only a text
  queued twice counts. Whether that happens isn't known.
- An agent whose own record can't be read can't be told to have gone back to work
  after its end: it keeps the end that was read. One started under a name has no end
  when its record can't be read for the first time or since it changed, and reads
  working while its session does.
- With no notice, `finished` or `stoppedByUser` also hides that an agent was given
  more and works again.
- With no agents' folder at all, a session whose only launch still waits for its
  agent has no result to show it, so the list is `none`, not `unreadable`.
- A starter that has no record is still named as an agent's starter, though it
  isn't in the list.
- A folder on the way swapped for a link after it was checked and before a file in
  it is opened would be followed. Only a process of the same user can do that, and
  the session's own record has the same gap.
- A session that was started again may have agents its earlier process left with
  no end. They read working while the session works.
- Agents of the harness's workflows have their files in
  `subagents/workflows/<folder>/`. They aren't listed, and how their ends look
  isn't known. What `subagents/<folder>/*.record` and `subagents/agent-<id>.json`
  hold isn't known either.
- A session's record can name agents whose files are under another session, seen in
  2.1.295 to 2.1.316. They aren't listed or looked for. When a session has only
  such agents the list is `unreadable`, not `none`.
- A `queue-operation` line doesn't say who wrote its text, so a person who types a
  whole notice with an agent's id changes how that agent reads.

How it reads:

- Only the route reads any of this, the loop doesn't. What's kept, for the 32
  sessions asked for last, is how far each starter's record was read, when each agent
  started and ended, the ids of the calls that started them, and what the small files
  say, an agent's description included. No text of a record or a notice is kept. So
  an answer has what was recorded before it was asked for.
- A request reads what the records grew by itself, up to 4 MiB (`atOnce`). More is
  read in the background, one session at a time, in a place of its own: a
  conversation never waits for it. The list says `reading` and gives no state
  meanwhile. It's read line by line, at most 64 MiB in one go, and it ends when
  bunki-core stops. When it fails the next answer is `unreadable`, and the one after
  that reads again.
- No folder on the way to an agent's file and no such file may be a link. An id
  with anything but letters, digits and dashes is no agent's. A small file over 64
  KiB isn't read, and its agent goes by its id.
- With more than 200 agents, ones that aren't at work are left out first. An agent
  counts as at work while one it started is, so the cut never leaves an agent
  without the listed one that started it.
- A session that's dropped from the 32 while its read in the background goes on, or
  waits, is read again when it's asked for.
- Four lists are read at once, in places of their own. With all taken the answer is
  the 503 a conversation gives then.
- The first and the last line with a time are looked for in 16 MiB of a record. With
  none there an agent has no start, or counts as not at work again. One started under
  a name has no end then.

`GET /api/tasks/{id}/agents/{agent}/conversation` (`bunki.agent/v1`) gives one
agent's conversation, with `limit`, `from` and `before` as a session's takes them.
It's the session's reader with another rule for which lines count (`whose` in
`agenttalk.go`), so its items, its calls' facts and its cursors are the same. What
the records hold, and what the rule makes of it:

- Every line of an agent's record is marked `isSidechain` and has the agent's
  `agentId`. A line that names another agent, or none, isn't shown.
- The first prompt is a plain `user` line. A later one is a `user` line marked
  `isMeta` whose `origin.kind` is `coordinator` (whoever started the agent) or
  `peer` (another agent), or an `attachment` line of type `queued_command` with the
  same `origin` inside the attachment (every one seen has it). Each is an item of kind `asked`, and no item
  is a `prompt`: nobody typed any of them.
- For a `peer` the text is `origin.body`, without the harness's words around it.
  For a `coordinator` the harness's first and last line are taken off when both are
  there; in any other wording the whole text is shown.
- A turn that ends because the agent was given more has no closing words to miss, so
  only the record's end can say `no_closing`.
- An agent's id becomes part of a path only once it's one of a file in the session's
  folder. Any other is a 404 that doesn't repeat it. When the folder or the session's
  record can't be read, whether there is such an agent isn't known, and the answer is
  `unreadable`. `Agents.recordOf` checks that
  and gives the record's path with the rule for its lines. Whatever else reads one
  agent starts there, and reads the lines through `whose.classify`.
- A link in place of a folder on the way makes the list `unreadable`, since something
  is there that isn't read, and an agent asked for by its id a 404, since it isn't one
  of the session's.
- The windows kept between polls are 32 for sessions and agents together. One that's
  pushed out is read again from its start.
- Two such reads run at once, in places of their own, so they never take one from a
  session's conversation. Neither the list nor an agent's conversation is on the
  feed.
