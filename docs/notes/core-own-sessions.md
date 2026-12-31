# Sessions bunki runs itself

Read this before changing `core/internal/sessions`, `core/internal/hostlib`, `core/internal/hostproc` or `permreq.Hosted`. `docs/designs/current/DESIGN-bunki-run-own-sessions.md` says why they are joined as they are. `core/internal/child` is in [core-guards.md](core-guards.md).

## The session manager

`core/internal/sessions` is the session manager: it starts, stops, resumes and
ends sessions whose process bunki holds itself, and reads them back after a
restart. The bunki-core that ships doesn't open it, so nothing on the page comes
from it: `run` in `core/cmd/bunki-core/main.go` gives `runWith` no
`hostlib.Library`, and only a test gives one ("How bunki-core opens it", below).
It starts no program: niwa's side is `hostlib.Library`
(`core/internal/hostlib`), an interface with only a fake so far
(`core/internal/hostlib/hostlibtest`), and a session's process is the
`Processes` interface in `sessions.go`, which `core/internal/hostproc`
implements ("The processes", below). A session is named by its session id,
which bunki picks new for each start, in the manager's methods and its log's
file name (`SessionID.Valid` first). A start checks the tools and niwa's
admission, then calls Prepare, logs `prepared`, calls Register and
ComposeLaunch (`manager.register`, the one place that knows that order), and
logs `registered`. The `prepared` line holds the workspace, the instance's folder
and the first message: it comes before Register so that a crash can't leave a session niwa
holds and bunki doesn't know, and niwa keeps the first message nowhere. Every start, a
resume's too, then goes through `manager.run`: log `starting`, start the
process, log `started` (or `resumed`) with its process id, start time and
program, wait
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
asked for. A log has no size limit and is never shortened: an open reads it line
by line (`Dir.ReadLines`) and keeps the newest 200 `request` lines, so the
memory it takes doesn't grow with the log, though the file and the time an open
takes do ("How long an open takes", below). A line may be 1 MiB (`maxLine`); a
longer one isn't written, so a start whose first message needs one is refused
before niwa registers the session. "A damaged log", below, says what an open
makes of a line it can't read. The requests are held by `permreq.Hosted` (`Config.Requests`), under
the session's dispatch id: the manager names its workspace with `Restore` as soon as
niwa has it registered, hands the `request` lines back with it at open, gives
each process its `Answerer`, and calls `Forget` at a dismiss.
An interrupt, a stop, an end and a quit call `Refuse` before they touch the
process, since one that has gone can't be told why; a stop and an end share one
reason. A quit waits at most 100 milliseconds (`quitRefuses`) for that before it
ends the process, and for the lines before it returns. `Refuse` waits for the
lines, which take the session's lock, so it's never called with that lock held.
Text sent with `Manager.Message` waits in the process for the turn to end, and an
open request holds its turn. So
declining and sending is an act of its own, `Manager.DeclineAndSend`:
`Hosted.Decline` ends every open request as declined, `Interrupt` stops the turn,
and the text goes once the turn has ended (`turnWait`, 5 seconds at most). A
request the turn raised before that is declined too, one still on its way to the
holder included: the turn's end carries how many were raised (`Event.Raised`), and
`Decline`'s `done` waits for them before it stops the declining and the text goes.
So the text's own turn keeps its requests, and a lock keeps any other message back
meanwhile. With nothing open it stops nothing; `Manager.InterruptAndSend` is the
same act for a person who wants the turn stopped either way. The window's
message that's to interrupt never gets that far with something open: it's held
instead ("Messages from the window", below). Only a request that opens after that
look is declined by it. What came of either act
(`Sent`) says whether a request was declined and whether the text still waits
behind the turn. When the text can't go after the declines, the error is
`ErrDeclinedNotSent`. Which turn these stop is in "Turn numbers", below. The
texts a process ends without getting go to `Config.Unsent` before the session
reads as stopped. A message that was written, in whole or, when it had waited behind
a turn, in part, and after which nothing was heard from Claude Code, may have
arrived or not: that one is given apart, as `unsure`, and mustn't be sent again
unasked. The session's first message is no exception. One whose send failed isn't
among them, since whoever sent it was told. One that was written and that Claude Code printed something after counts as
arrived. At open the manager joins the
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
log for it; a log that can't be read at all, as when bunki may not open it, reads
stopped and says so, and can't be ended; an ended one reads finished. A library that can't list
holds refuses `OwnHolds` as `holds-not-listed`: the logs alone then say what
there is, nothing new is taken for removed, so only a session whose log ends with
`removed` can be dismissed, and the process a log names is ended before a
resume, which is refused when that can't be confirmed or when the log stops at
`starting` with no process id. niwa composes a resume while a process lives, so
this check is all that keeps two off one conversation. Every 4 seconds the
manager reads the holds again, and a session whose hold is gone has its process
ended before it reads removed, within ten seconds. Its tests start no process
(`TestKilledAfterEachStep` ends a manager after each step of a start and opens
another, with holds listed and not).

## Turn numbers

`core/internal/child` counts a process's turns from 1, one for each message sent
to it, and starts again at 1 with the next process. The number is on each turn's
start and end (`Event.Turn`) and on each request (`child.Request.Turn`), and
`Interrupt` names the turn it's for: for any other it stops nothing and answers
`child.ErrNoTurn`. `DeclineAndSend` stops the newest turn that a declined request
came in, and declines what that turn or an earlier one still asks. A message that
was already waiting in the process may have started a later turn by then, which
goes on, with its requests open. The manager also goes by the number to tell the
end it waits for from an earlier turn's end that it reads only then.

Claude Code can start a turn by itself, as after a notice from work it left in
the background. bunki sees no message for it, so that turn has no number:

- It gives no `TurnStarted` or `TurnEnded`, and the session doesn't read as working.
- A request it makes has turn 0. It gets a card like any other, and declining it
  stops nothing.
- No interrupt can name it, so `Interrupt` answers `child.ErrNoTurn` and the turn
  goes on.

When bunki sends a message during such a turn, the message's own turn is counted
as started at once. Until Claude Code gets to the message, a request of the other
turn has the message's number, and an interrupt for that number may stop the other
turn instead. A result that names no message is taken for the message's
(`resultLine.answers`), so its turn can read as ended too early. And if the process
ends then, a message that had waited counts as arrived because the other turn
printed something, though Claude Code may never have got to it. All of this is read
from bunki's code, and none of it was tried with a real Claude Code.

## The processes

`core/internal/hostproc` starts a session's process with `core/internal/child` and
passes its events on. It asks niwa nothing, so niwa's library is called by the
manager alone. An exit's reason goes into
the log, so it's the process's status or signal, or bunki's own words, and never
what Claude Code printed.

A process an earlier bunki left is ended only when it still runs the program it was
started as. The log's `started` and `resumed` lines have that program's path
(`program`). A log from before that has none, and neither has a process only niwa
names: then it's the `claude` on bunki's own search path (`Processes.Claude`), and
a process that runs another one is left alone, unconfirmed.

`hostproc.Env` makes `Config.Env` from bunki-core's own environment. It leaves out
every `BUNKI_` variable, every entry that holds the API's credential, and the
variables that identify the Claude Code session bunki-core was started from or
connect to it, which are listed in `env.go`. A session with those would pass for
that other one. A person's own settings stay, `CLAUDE_CONFIG_DIR` for one, so
don't leave out everything that starts with `CLAUDE_`. Four more were seen in a
session's environment, and it isn't known whether they're that session's or a
setting, so they stay: `CLAUDE_EFFORT`, `CLAUDE_CODE_EXECPATH`,
`CLAUDE_CODE_HOST_SHORT_TEMP_DIRS` and `CLAUDE_CODE_STARTER_READS_FOLDER_SETTINGS`.
niwa composes the final environment and may set `NIWA_CALLER_KEY` itself, so
`child` refuses only `CLAUDECODE` and `CLAUDE_CODE_ENTRYPOINT` there.

Never change bunki-core's own environment, with `os.Unsetenv` or otherwise: niwa's
library reads it to tell whether an agent's session is behind a launch. Filter
only the list that's handed over.

## A line after `removed`

niwa can list a hold again after bunki logged its session as `removed`, and the
session then goes on. Where niwa lists holds, an open goes by them, whatever the
log says of a removal. Where it lists none, the log decides: a session reads
removed only when `removed` is the last line of its log. Any line after it takes
it back, whatever it says, and so does one that can't be read or was cut short.
The session then reads as the rest of its log has it, and a dismiss is refused.

That rests on `recordLocked`, which writes nothing more to the log of a session
that reads removed, not even a request that ends late, so a later line can only
come from a bunki that found the hold again
(`TestARemovedSessionsLogTakesNoLine`). A session whose hold came back and that
got no line since still reads removed where niwa lists none, and can be dismissed:
its log is the same as that of a session that's really gone.

## A damaged log

bunki never repairs or rewrites a log. An open skips a line it can't read and
keeps the rest: one longer than `maxLine`, which `Dir.ReadLines` reads past
without holding it, one that isn't JSON, and one of no event bunki writes. An
older bunki therefore calls a log damaged when a newer one added an event it
doesn't know, rather than pass over a line that may have moved the session. The
count is `replayed.skipped`, and for a log with any the manager writes one line to
bunki-core's own log (`Config.Log`) at each open, with the session and the count.
Never add any of the line's text to it: a log holds the first message.

Any skipped line may have been the one that moved the session, so from there on
the log is `damaged`, until a later line settles where the session stands by
itself: a process starting, a stop that left none, or `ended`. A line skipped
after `ended` changes nothing. `removed` settles nothing: niwa can list the hold
again, and the session then goes on from where it stood. A damaged session reads
stopped, with `WhyDamaged` as its reason, or `WhyUnconfirmed` while a process the
log or niwa names can't be confirmed gone, and never "app ended" or finished on
the word of the lines that are left. The open logs no `stopped` line for it, since
the next open would take that line's word. While the first message may not have
gone, a skipped line also makes it unsure, so no resume sends it twice.

A damaged session can be ended, and its `ended` line settles the log. It can be
resumed where niwa lists holds and names no live process. Where niwa lists none, a
resume is refused, since a process only the lost line named could still be on the
conversation. An end is allowed there, or such a session would stay for good. When
the log lost the folder's line and no hold names the folder either, an end goes
without the instance's lock, damaged or since settled, and a resume is refused. A
process the log does name must still be gone first. Once its hold is gone the
session reads removed, and a dismiss deletes the log; an open never deletes a log
with a skipped line.

A last line with no newline is what a crash leaves, and isn't damage unless it's
over-long. It's passed over and not counted: niwa, a process and the first message
each wait for a line of their own (`prepared`, `starting`, `sending`), so the
lines before it allow for whatever had happened by then. That trusts the cut to be
a crash's: if something else cuts a `sending` line that had been written whole,
the next resume sends the first message again. The next line written ends it, and
later opens then count it as any other line they can't read. That next line is
mostly a `starting`, or a `stopped` that left no process, which settles the log.
Since the cut line can no longer be told from other damage, a first message that
hadn't gone reads unsure from then on, and a session whose process wasn't known to
be gone at that first open reads damaged. Where niwa lists no holds, that one can
be ended but not resumed. What an open does when that line is the log's
only one is next.

A log with no newline at all is read by what it holds, since niwa is asked for a
session only once its first line and that line's newline are written:

- Nothing, or what can be the start of a first line cut short: an unfinished object
  with nothing but a time before its event, which is `prepared` as far as it goes
  (`startsFirstLine`). An open deletes the log.
- A `prepared` line that lacks only its newline. It's read as if it had one, since
  it may have lost it after niwa was asked. The next line written starts on a line
  of its own.
- Anything else has lost its line breaks. The log is kept and counts as one skipped
  line, and its session is a damaged one.

Each time an open deletes a log, bunki-core's own log says so with the session's
name and none of the log's text (`dropLog`). That covers the first of these three,
and, where niwa lists holds and has none for it, a log that stops at `prepared`.

## How long an open takes

Logs are read one after another, about 4 to 5 ms for each MB. Measured on made-up
logs, their sizes a guess at real use: the first two sets stand for usual use, the
others for far more. The files were already in the system's cache, so a first open
after a reboot takes longer (Apple M6, 3 cores, other work running, the median of
7 opens):

| Logs | Lines in each | In all | Open |
|------|---------------|--------|------|
| 20 | 300 | 0.9 MB | 6 ms |
| 20, first open after a crash | 300 | 0.9 MB | 266 ms |
| 200 | 2,000 | 56 MB | 406 ms |
| 200 | 20,000 | 557 MB | 2.6 s |

Only 5 ms of the open after a crash was reading. The rest is most likely the
synced `stopped` line each session gets, which was not timed by itself; it's
written once, grows with the number of sessions and not with their logs. Logs stay small because they get
lines for starts, stops, what a person does and requests that ended, not for what
a session prints. So nothing is built to make an open faster. Look again when a
real set of logs takes more than half a second to open, other than right after a
crash. The first choice then is to read a few at once: on the 56 MB set, reading
alone took 230 ms one after another and 94 ms three at a time, and no log is
rewritten. Shortening logs, or reading them
on demand, comes after that.

## Whose a session is

`Server.whoseIs` (`core/internal/api/whose.go`) decides it, and nothing else does.
Every route that acts on a session, and the held messages' loop, asks it through
`RunsItself` (bunki holds the process and can act on it) or `KeptFromNiwa` (why niwa
may not be asked). `whose_test.go` holds the list of those routes and fails on a new
one that's in neither of its lists.

It goes by niwa's dispatch id first. A log can lose that id to a damaged line while
niwa doesn't list the hold; the session is then found by its own id, the log's file
name (`Manager.Has`), and can't be reached: a message gets `own-session` and a held one
comes back. A session's own id isn't enough alone. bunki picks it at the start and
every resume keeps it, but a `/clear` gives the session a new one inside Claude Code,
and niwa's listing may then carry either.

So a session can still be taken for niwa's in three cases, all with no hold listed:
its log lost the dispatch id and it was cleared, its whole log file is gone, or this
bunki was built without niwa's library and an earlier one with it. A fourth has a hold,
but one with a session id that isn't valid, which bunki never makes: `open` logs it
and leaves it alone. There's a moment at a start too, between niwa's registering a
session and the manager's telling `Hosted`, when niwa already lists it and a message
or a removal would go to niwa. No route starts one yet; the one that does has to close
that moment first, as by having `Manager.Has` know the id before it's registered.

A removal is refused for every session of bunki's own, since `niwa cleanup` knows
nothing of its process.

## Messages from the window

A message to a session `Hosted` owns never reaches niwa (`Server.RunsItself`,
`ownsend.go`), and neither niwa's listing nor the marks are read for it. It goes to
the session manager (`Server.SetManager`, called where bunki-core opens it); without
one each is refused with `own-session`. A text whose first word is
`/compact` or `/clear` is refused as `own-command` before anything else, held in no
mode: niwa's retask refuses the same (`checkRetaskPrompt`, niwa 0.73.0), and here
Claude Code would run it. Where any other goes, the first line that fits:

| The session | The message |
|-------------|-------------|
| has no process | is refused, with `own-stopped`, `own-finished` or `own-removed` |
| is registered, but its first process isn't started yet | is refused, with `own-session` |
| "send when the turn ends" was picked | is held |
| has a request or a question open | is held, with the reason `waiting`, and declines nothing, whatever its mode |
| the turn is to be interrupted | `InterruptAndSend` |
| works on a turn, or is still starting | is held |
| has an earlier message held, and this is a plain send | is held, joined to that one |
| is idle | `Message` |

A message that goes now while an earlier one is held leaves that one held, and it
goes after this one's turn. The line before the last is the one difference from
niwa's sessions, where a plain send overtakes the held message.

A held message sent before its turn's end (`sendHeldOwn`, whose route is in
[core-sessions.md](core-sessions.md#held-messages)) goes by the same table, but it's
never held anew, only left waiting, and it alone can decline: "Decline and send" names
the request or question it was offered for, and goes as `DeclineAndSend` when that one is
open. One that names another, or none, is left waiting, and one that finds nothing open any more sends the message
when the turn has ended. The one compared is the one that stands first on
the page; a second one open behind it is declined with it, since both belong to the
turn that stops.

A request's context ends when bunki-core is told to stop, as it does when the page
goes away. Neither may lose the text, so the look for the session then gets a second
of its own (`lookUp`), and a text whose session still isn't found is held. A send that
ends unsure with the request's context over is handed back, and so is a text refused
because its session's process is gone, with that refusal's reason (`turnAway`); one refused because of the stop
itself is held. The log names the session, not the text, when even that can't be kept
or can't be saved. A text that can't be held is only logged, not kept in memory.

Whoever opens the manager keeps the held messages' store open until `Quit` has
returned. The held messages' loop may still run beside it; `stoppedByQuit`, below, is
why it doesn't hand back as `own-stopped` what should wait for the next start.

Look a session up with `Manager.ByDispatch`, never through `Manager.List`: `List`
waits for every session, and one whose log can't be written just now makes it wait
as long as that takes. A click on another session must not wait for that. The
manager's sends take no notice of a context, so the route stops waiting when
bunki-core's grace for its runs is over, says it can't tell whether the message
arrived, and keeps the text as handed back.

The held messages' loop sends to one of these sessions too (`Deliverer.Own`), at the
first look that finds its turn ended and nothing open, with none of the delays niwa's
sessions need. A held message goes once:

- It's marked `sending` in its file before the process can have it. A bunki-core
  that ends before the answer is recorded finds that at its next start, and hands
  the text back as `unreadable`.
- A send that fails is handed back as `unreadable` too. Only a refusal of the
  manager's, which comes before anything is written, lets it wait on (the process is
  still starting, or bunki is quitting) or come back with a reason.
- A process that ends with a text it never got hands it on (`Config.Unsent`, which
  `Server.HandBackUnsent` takes), and `held.Store.HandBackNotGot` keeps it with
  `own-not-got`. When that text is the held message, its `sending` or `delivered`
  goes, so it isn't also said to have arrived. One the process may have got comes
  back as `unreadable`. When their file can't be written, or is one bunki couldn't
  read and so never replaces, they're still shown and can be taken back until bunki
  ends. The message then has `unsaved` set in the task list, and bunki-core's log
  says it too. The next write that works clears it.
- What it can't help: when bunki-core itself is killed, a text that waits in the
  process behind a turn is lost, and one the process hasn't read yet reads as sent.
  A text that is `unsaved` when bunki ends is lost too, and so is one handed back
  as bunki ends whose file can't be written: only the log says that one. A disk that
  hangs at a stop, rather than fails, can lose what waits in a process and what's
  just being held, with no word in the log: `Quit` waits for a session's log no longer
  than its limit.

A message handed back carries `may_have_arrived` in the task list when any text in it
may have, since `joinReturned` keeps the reason that says so.

Nothing handed back is ever sent again without a person. The file is written under
the workspace as niwa's list writes it, since the next start reads back only files of
a workspace niwa lists; when no listing has had the session yet, it's the spelling
its start was given.

## Permission requests and questions

`permreq.Hosted` (`core/internal/permreq/hosted.go`) holds the permission requests
and the questions of the sessions bunki runs itself, as `permreq.Table` holds the
permission requests of the sessions niwa runs. The session manager fills it, and
the API serves it (`Server.SetHosted`). Without a library bunki-core calls neither,
so nothing on the page comes from it. For a session it owns (`Hosted.Owns`,
by the id niwa dispatched it with), the conversation document's `card`,
`question` and lines and the answer route go to it and never to `permreq.Table`,
with no hand-off notice, since the session has no terminal. An answer to one
doesn't wait for niwa's listing. How messages reach one is in "Messages from the
window", above. Its lines say nothing
of their calls, so they go among the messages by time alone. Every presence word
that names a session, a window and its number goes to `Hosted.Viewed` before
bunki checks its workspace and session with niwa, so also when no listing is in yet and the word is refused:
`present`, `away` and `open` all mean its conversation is open, and only `left`
closes it. The holder checks the word itself. It counts only for a session the
holder has, named with that session's own workspace, character for character in one
of the ways the holder was given. The session manager gives the one on the log's
first line (`prepared`), or, when the log was lost, the folder the instance is in,
in the spelling `spelling.Settler` settles on, which is the one the session list has.
The API gives the session list's (`Hosted.Spelled`) from each listing it reads,
before the page can have it from there, since the page's words are written that way
and one folder can be reached by two paths. The holder keeps the last four. They all belong to
that one session, so a word with an earlier one counts too, and one that names
another workspace is still ignored. Until a listing has the session only
`StartRequest.Workspace` is known, so write that as the session list writes it.

Each page load is a window with an id of its own (`window`), and its words are
numbered (`word`), so a `present` that arrives after the `left` that followed it
changes nothing. A session is left once no window has it open: two windows on one
workspace both count. A window behind another repeats `open` every 10 seconds. That
word goes to the holder alone, never to `presence.Table`, which keeps one state
for a workspace, so a repeated `away` there would release or renew the lease of the
window in front. Its answer is 204 whatever it names. It's also the one word that
doesn't wait for the answer to the last session's `left`, which can take as long as
niwa does: on a switch the page says it for the new session at once, or a request
there would be refused after 3 seconds as not open. The `present` or `away` that
waited has a lower number than a later `open`, so the holder ignores it and
`presence.Table` still takes it. A window silent for 3
minutes (`WindowWait`) is dropped the next time anything looks, and its session
counts as left from that moment, so a page has a minute to speak again after the
machine slept. A request raised in that minute waits for its end too. At most 100
windows are remembered (`MaxWindows`).

`Answerer` gives the function a process's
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
conversation each window has open. The limits go by the time of day, which each
held request reads again every second, and whatever shows, answers or refuses one
reads first, so one that passed while the machine slept can't be answered. Whatever ends a request first claims it under the
holder's lock; its line is shown, and the click answered, only once `child`
says whether the reply was still wanted. The line is written to the session's log
after that, so a log that's stuck holds up no click, nor `Hosted.Decline`.
`Manager.DeclineAndSend` can still wait for it, as an interrupt and a stop do, since
the write holds the session's lock (bunki#484). `Refuse` refuses every open request
and returns when each reply is queued and each line written; the caller then ends
or interrupts the process.

For these sessions `applied: true` means that the reply was queued to the
session's process, not that the process has read it. A click waits to hear that for
as long as its HTTP request lasts, and at most 5 seconds (`permreq.HandWait`).
After that the answer is 202 with `{"reason":"not_known"}` and no `applied`: bunki
has the answer and can't tell yet whether it went. The answer counts all the same.
It goes once, when it can, and the request takes no other: the card or question is
gone for every window, and a second press is `ended`. The page reads the conversation
every 5 seconds too, so a permission card has mostly gone before the 202 comes, and its
sentence for it shows only when that read is slow or fails. The question card stays, so
it shows its sentence on every 202 unless a newer question has come. The conversation gets
the line however it ends, and the change count moves with it. It has the line even when
the log can't be written, but only until bunki-core starts again, since the lines are
then read from the log. bunki-core's own log says when a line failed to be written, or
isn't there after 5 seconds, with the session and nothing of the request. A restart
sooner than that, or while the reply is still stuck, leaves no word.

A line (`Line`) holds none of the call's text, and no answer. Both holders build a
card's text with `cardFor`. Only
`Hosted.ApplyAnswer` and `Hosted.AnswerQuestion` may set `ByPerson` (rule
`by-person`).

## How bunki-core opens it

`core/cmd/bunki-core/ownsessions.go` has the one place that opens the manager and
gives it to the server. The library comes in as a parameter of `runWith`. Keep it
that way: a flag, a setting, an environment variable or a build tag would be a way
to turn these sessions on in a shipped bunki. `TestRunOpensNoSessionManager` looks
for the manager's files after a run without a library, and after one with it.

The manager opens before anything can ask the server about a session. When it can't,
because the data directory or niwa's holds can't be read, bunki-core goes on, but it
can't tell its own sessions from niwa's any more, and a message to one would have niwa
start that session a second time. So `Server.SetOwnUnread` has every message and every
removal refused (`own-unplaced`), the held messages wait, and the task list's
`own_unread` says it. bunki-core's log names the folder and what to do. The open is
tried again only at the next start, and until then a process that a killed bunki-core
left behind isn't looked for. One damaged log doesn't do this: it costs that session
alone.

Reading, marks, and starting a session through niwa go on, and so do answers to
permission requests. Without the manager a request can only come through the hook of
bunki's plugin, and `child.Launch` refuses to start an own session with that plugin
(`TestOwnSessionNeverHasTheHook`). A change that gives own sessions the hook has to
refuse the answers here too.

At a stop, `Quit` runs beside the server's drain and the last sends, not after them,
since `child.Grace` takes most of `api.ShutdownLimit`. So a message can find its
session already stopped by the quit. The server's context has ended by then, and
`stoppedByQuit` in `core/internal/api/ownsend.go` takes that for "wait for the next
start", not for a session that can't take messages. The data directory closes only
once `Quit` has returned, because the texts a process never got are written during it.

The marker asks `Server.WaitsOnPerson`, which looks in the request table for niwa's
sessions and in `permreq.Hosted` for these, where an open question counts too. It
needs no hook socket.
