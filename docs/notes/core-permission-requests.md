# Permission requests from sessions niwa runs

Read this before changing the plugin, `bunki-core hook`, `core/internal/permreq`, the permission card or the change count. Requests from the sessions bunki runs itself are in [core-own-sessions.md](core-own-sessions.md), and how the card keeps its place and drops stray clicks is in [ui-views.md](ui-views.md#the-home-view-and-the-conversation).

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
/api/tasks/{id}/conversation` with `questions=1` (`drawsQuestions` in
`core/internal/api/api.go`) in the last 15 seconds (`ViewedFor`), with or
without `?from=`, but never one with `?before=`. The page adds `questions=1`
to every read of the open conversation, the first one and those of a session
with no record yet included, neither of which has a window to name in `from`
(bunki#476). Overview, the Waiting screen and Earlier messages leave it out, so they hold
none. A question raised before bunki-core has taken in the page's first read
still goes to the session's terminal. A held one
shows as the conversation document's `question`, beside the hand-off notice,
which the page leaves out while it can answer the question itself, and a newer
question of the session takes an older one's place. The page draws it as the
[question card](ui-views.md#the-question-card). `POST /api/tasks/{id}/requests/{request}` with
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
it as the conversation document's `card`. The match (`Server.AwaitSession`
in `core/internal/api/changes.go`) looks in the last listing that worked,
however old, and, only when the session isn't there, in a fresh one, so a
request is held without waiting for a whole niwa listing. A session still not
there is waited for ("A request from a session that isn't listed yet", below).
The table counts every change to the set
it holds (`Table.Changes`: a request or a question held, and one ended however
it ends, answered, declined, replaced, dropped or closed by readings), and `GET
/api/changes` answers that count, with `permreq.Hosted`'s added when there is one, as
`{"schema":"bunki.changes/v1","seq":N}`, 0 with neither, reading nothing else. The page reads it every second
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

## The card and its answer

Over the text a sentence says what the session wants to do, the same in the
conversation and on the Waiting screen (`ui/src/toolWords.ts`): "Asks permission to
run a command:" and the like for the harness's own tools, and for any other "Asks
permission to use" and the tool's name made readable, "create event (calendar)" for
`mcp__calendar__create_event`. The tool's own name is the sentence's hover text for
the first kind. For the second it shows under the readable one on hover and with the
focus, and a screen reader hears both, since a readable name alone could hide which
tool it is.
Where the card isn't, on the card beside a row, on Overview and on the Waiting screen until
the conversation is read, `asksPermission` in the same file gives the sentence from the same
words: "Asks permission to run a command." A tool without words gets "Asks for permission."
there and its name isn't shown, as does a prompt that stands only in the session's
terminal, whose tool bunki doesn't know.
The card's text is a Bash call's
command, after a "Runs outside the sandbox." line when the call sets
`dangerouslyDisableSandbox`, with labelled lines for whether it runs in the
background (before the command, where a long one can't put it past the cut),
its timeout and its description when the call has them; a `Write` call's file
path, then its content; an
`Edit` call's file, a line saying so when it replaces every match, then the
replaced text and the new text (or the deleted text alone), and a
`NotebookEdit` call's notebook, cell, what happens to the cell and the new
source, each part under a label of bunki's; and any other call's input as
indented JSON. Those four tools' fields are read by their exact names, since a
key that differs only in case isn't the harness's. A call of theirs with a field
bunki has no label for says so on the card's first line, before anything a cut could hide it
behind, and shows each such field last, one per line, its name and value as
JSON; a `Bash` call's sandbox, background, timeout or description field that
holds another type than its own counts as one. A call of theirs without a field
its card is built from (the command, the file, the texts), or with one in
another type, shows as indented JSON too, with no such line. On a card with labels every line
of a command starts with `$ `, of text that goes with `- `, of text that comes
with `+ ` and of an unknown field with `* `, and a path, description, cell or
cell type shows its line breaks as `\n`, so no line of the call's starts as a
label does. A `Bash` or `Write` card with nothing to label shows the call's
lines as they are, unless one of them reads as a line of bunki's (`imitates`),
lookalike letters included: then it gets the labels and markers too. A new line
of bunki's on those cards goes in `ownLines`, or a command could imitate it
(`core/internal/permreq/text.go`). The piece of a long line that wraps has no
marker, so the page draws each line as a block of its own and sets that piece
in from the edge the labels stand at (`.text-line` in `ui/src/styles.css`).
`core/internal/shown` owns the escaping and the cut, for the card and for a
need's question and choices alike: control, bidirectional, zero-width and
other invisible characters, those Unicode only reserves among them, show as
escapes (`\u202e`), newlines and tabs excepted, and so do every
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
"(shortened)" with how many characters, on how many lines, aren't shown yet
and "Show all", keeps Allow once off until the whole text has been shown (Deny
never waits), then keeps that line's room, with "All of the text is shown." in
it, so neither button moves up to where "Show all" was and takes a second click
meant for it, warns when the request touches bunki's
own files, and posts to `POST /api/tasks/{id}/requests/{request}`,
which answers 200 `{"applied":true}` or 409 `{"applied":false,"reason":...}`
with reason `ended`, `not_delivered` or `not_shown` (a session bunki-core runs
itself can also get a 202, see [core-own-sessions.md](core-own-sessions.md)): `ended` when the request isn't the
task's current one or is marked ended in the session,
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
failed one records nothing. bunki-core can't tell then whether the request
still stands in the session or was answered there first, and a request refused
as `ended` can become answerable again without the page being told, so neither
of the page's sentences for them says which (`NOT_DELIVERED` and `ENDED` in
`ui/src/PermissionCard.tsx`, and the notice's in `ui/src/HandOffNotice.tsx`).

## How a request ends

The harness doesn't end a hook whose request was answered in the session,
so the session's status record ends it: `marks.Marker` hands each reading,
per session, to `permreq.Table.Observe` through a function (the record's
own state, before a held request marks the task `waiting`, so a held session
reading `busy` counts as out of `waiting`). Only readings started at
least a second (`ReadingGap` in `core/internal/permreq`) after `Card`
first handed the request out, and after the last reading that counted,
count; one inside that gap changes nothing, but a permission wait there still
starts the count again. Readings can come out of order, when one read is held
up while a later one finishes: one that started before the newest taken never
counts, and a late permission wait starts the count again unless it started
before the last reading that counted. A wait that's still held up when the
second miss comes can't: the card closes, though that wait started between the
two. That's left as it is on purpose. When the second miss comes, nothing says that
an older look still out holds a wait, so keeping the card would mean waiting for
every such look, and one that hangs would keep a card up whose request has ended.
It takes a miss, a look held up with the wait in it, and another miss from a look
that began later and finished first. The request itself isn't lost: its hook's
connection closes unanswered and it stands in the terminal. One reading out of
`waiting` marks the request ended in the session, and an answer to it is then
refused as ended, with nothing written to the hook and no line. A permission
wait that starts the count again clears the mark too, so a card that stays on
the page takes an answer (bunki#333). The record doesn't say which request
waits, so that wait may be the session's next request's, raised after the held
one was answered in the terminal. The old card can then be answered until the
next request's hook connects (about 0.3 seconds after it was raised, as measured
in the design doc, plus the session's lookup), or, if that hook never does, for
as long as the session waits, up to the 45 minutes a request may stand. bunki
writes such an answer only to the old request's own connection, never to the
next request's (from reading the code); what the harness does with it while the
next dialog stands isn't measured. If the old hook
is gone, the answer is refused and leaves no `allowed` or `denied` line
(measured, and held by `TestAnswerAfterHookGone`). If it's still connected, as it
stays after an answer in the terminal (measured in the design doc), the page
takes the answer and the conversation gets an `allowed` or `denied` line for a
request already answered in the terminal (measured). When no reading catches the
session out of `waiting` between the two requests, the old card can be answered
the same way, and the next request, closed unanswered, doesn't replace it.
Closing either case needs a record that names the request. Two readings in a
row with no permission wait close the card and the hook's connection unanswered.

A reading that couldn't tell the session's status, one marked `unknown`, says
nothing to the table (`marks.WhenRead`): for a request and a question alike it
doesn't count toward closing and doesn't start the count again, whether a page or
the watch loop read it. `unknown` is more than a failed read:

- the whole `sessions` folder can't be listed, or holds more than
  `marks.MaxRecords` records;
- the session's status isn't one of the four known words, or its `waitingFor` is a
  number, a true or false, or a list. A string other than `permission prompt` and
  `input needed`, an object or none is a dialog wait, whose reading does count
  toward closing a permission request;
- it has no record, and niwa hasn't said whether it exists, or some record in the
  folder can't be read and might be its;
- it has several records. That's the one case that isn't dropped whole. A crashed
  process can leave its record beside the resumed session's for hours. When all of
  them read and none waits on a permission, the reading counts as another wait
  does: two of them close a request, and don't mark it ended. A question stays open
  on them, answered in its terminal or not. When one waits on a permission, it may
  be this request's, and the reading is a permission wait: it keeps the request and
  starts the count again. The mark stays `unknown`.

A record that can't be read says nothing for its session either when a good one
stands beside it, unless the good one waits on a permission. That
takes knowing whose the bad one is: the watch loop does once it has read the file
(`marks.StatusRecord.Session`), and a page, which keeps nothing of earlier reads,
never does. A file nobody has read could be any session's. A session with a good
record goes by that one all the same, or one stray file would keep every session's
cards.

What that costs: a request answered in its terminal while the readings say
nothing, or show a wait that a crashed process left, keeps its card until its hook
goes or the 45 minutes run out. The card takes an answer in that time, for a
request that's already settled (bunki#348 made longer), a message held for the
session waits, and the session's next requests are closed without a card, since no
counted reading has seen it out of `waiting`. That lasts as long as the cause does:
a folder that can't be listed, a record that stays unreadable, a status word a
newer harness brings in, a `waitingFor` that stays of the wrong type, or a crashed
process's record that itself stopped at a permission wait (bunki#371). A session
that has ended while a stray record can't be read has its request go with its
hook's connection.

Two readings were meant to be a page's refresh apart, 5 seconds. The watch loop
looks once a second, and up to four times while a stop waits to be settled. Two of
its looks could close a request that's still open, when its record is out of
`waiting` for a moment. So the loop picks which readings it hands on (`handOn` in
`core/internal/watch/status.go`): a permission wait at once, and one without it
only after 5 seconds of looks that all lacked it (`lullLasts`, which goes with
the page's `POLL_MS`). The 5 seconds start again at each wait and with each new
request, and count from when a look had read the record, not from when a look that
hung began. The time from a look that couldn't read the record to the next that
could is left out of them. With every other look failing, the good ones come 2
seconds apart and 1 of those counts, so the 5 seconds take 10, and the second
reading the table needs comes 2 later: the request closes after 12 seconds, or 14
when the look at 10 falls just short of the 5. A
record that can't be read stands for one look in the marks, and that look counts
as unreadable here too (`StatusRecord.Torn`). For a question, any reading that
says something and isn't out of `waiting` goes on at once, since that's what keeps
one open. A request answered in its terminal so closes
about 6 to 9 seconds later with no window open: the 5 seconds and `ReadingGap`
are whole looks, so a look a hair early costs one more at each. For the 5 seconds
that's the usual case: they start once a look has read the records and are
measured where a later one begins. A page's own
readings count beside the loop's, as they always did. With one window that reads
every 5 seconds it's 5 to 7, up to 8 when a refresh comes late; with a page alone
it was 5 to 10. An answer from the page can still be taken until the first
counted reading out of `waiting`: about 5 seconds after the one in the terminal,
or up to 7 when the refresh is late. When a page's reading catches the record
missing or out of `waiting` for a moment, answers are refused until the next
reading that sees the wait, which is the loop's next look. A record that reads
fine but shows no wait for that long, while its request still stands, closes it
sooner and more surely than a page alone did, which needed two refreshes to fall
in that time. The loop never calls `Viewed`, so it keeps no question held.

A second connection for a held session is closed
unanswered unless a counted reading has seen the held request's session out of
`waiting`, whether or not a wait has cleared the mark since; then it replaces
it, closing the old connection unanswered. A request that ends leaves one line
in its task's conversation (item kind `permission`: tool, shortened text,
`outcome` `allowed`, `denied`, `declined`, `ended_in_session` or, for a question,
`answered`, and time; three more outcomes, `refused` with a `reason`,
`withdrawn` and `dismissed`, are for the sessions bunki runs itself, [below](core-own-sessions.md#permission-requests-and-questions)).
`permissionLine` in `ui/src/Conversation.tsx` has the words for each outcome and
reason, and `endedWords` in `ui/src/toolWords.ts` names the tool in them as its card did;
the tool's own name is the line's title, and its time shows on hover and with the focus. One added in `pagedata` needs words there and a row in `LINES` in
`ui/test/endedlines.test.tsx`, which fails until it has one; an outcome also joins
`PermissionOutcome` in `ui/src/types.ts`. The line is placed
right after the call it was for, which splits the call's burst in two there
when more calls follow
(`placeLines` in `core/internal/conversation`). The harness gives the hook no
call id, so the call is the one of the request's tool and whole input
(`transcript.InputDigest`) that was made and had no result yet when the request
was raised. When none or several fit, when an open call can't be compared (a
relative `file_path` or `notebook_path`, say), or when two requests fit one
call, the line goes after the item it follows (`mergeLines`), or, when an earlier
turn in the window has no closing message, before that turn's `no_closing` item,
even when it's a later turn's line.

A line whose call fits isn't placed by that call when a line of the record too
long to read (an `omitted` item) stands in the call's turn: it can hold an equal
call beside a long text, so the request can be that one's. An omitted item doesn't
count when a message written after the request stands between the call and it,
because the item is then newer than the request (`omittedInTurn`). One before the
call always counts, so one early in a long turn has every later line of that turn
placed by its time, however long after it the call was made.

Such a line has its usual text and goes by its time (`laterPlace`): after its
call, and before the first call or item later than the request's end, splitting a
group when it has to. So it never stands after a call made since bunki saw the
request end, the time the line has. An omitted item has no time, so the line goes
after one that comes before any later call. A call's own result can be the line
too long to read, and nothing says so: the call's line then moves from beside the
call to after that item. The line can still stand right after an equal call that
was made before the request ended and isn't its own, with nothing on it to say so,
as a line that fits several calls can. Every window's `items` follow this rule.
The lines of a session bunki runs itself go by their time alone (`mergeLines`), so
this rule doesn't affect them.

A call from before the window that may still wait counts too. A line that is
its, or could be, goes ahead of the window's first item, beside none of the
window's calls. So does the line of a request raised before the window's first
item: a request answered in the session leaves its line only when bunki notices,
which can be after its call's result and the agent's next message. Once the
earlier messages are loaded, a line ahead of the window follows the last item
before it. That's usually its call's group, but the group can end with an equal
call that isn't its own. So the text of every line ahead of a window starts with
"(call not identified)", as in "Denied a command: (call not identified) make". The
words come first because the page cuts a long line at its end.

Only a window that starts at a text line, in the middle of a turn, has such
calls. `earlierCalls` in `core/internal/transcript/earlier.go` reads back from
there to the start of the agent message that text is part of, at most 4 MB. It
stops there because the model API takes all of a message's results together,
right after it, and the harness was seen, in one session's record, to write them
before the next message. If that's ever false, the older call is left out and its
line can go beside an equal call in the window.
When the 4 MB end first, that turn's lines all go ahead of the first item. The
read back is made when a window opens and once more on its first poll, then not
again while bunki-core keeps that window's reader.

The answer for an earlier part of a conversation (`before=`) can hold a second
list, `items_with_lines`. `items` never has a line that ended after that part,
so a page that reads only `items` shows what it always did: the marked line stays
where it is. `items_with_lines` is `items` with each such line whose call is in
that part put right after the call, under the id it has ahead of the later window
and without the mark. The field is left out when no line is added. To use it, a
page draws that list for the part and hides the line it holds under the same id.
A line can end after the page loaded the part its call is in, so such a page
has to read that part again to get it. A session bunki runs itself never has the list:
its lines are placed by time alone, and none is marked.

A group's `list` of calls is split with it. Each piece lists the latest 200 of
its own calls and has its own `more`, so for a group of more than 200 calls the
pieces' lists joined can hold calls that the group's own list in `items` leaves
out. The state of a call can also change after the page loaded its part: one
that was running there ends later, whoever runs the session. A page that shows
the states has to read the part again for that. Today's page doesn't show them,
and it keeps an earlier part as it first read it.

- A line's id is made once, when its request arrives, and never changes.
- A line that splits a group leaves the group's id to the first piece. A later
  piece takes the id of its first call: its record line's uuid, followed by
  `#1`, `#2` and so on for a block after the first in that line.
- When another line cuts a piece again, that piece keeps its id with fewer
  calls, and only the new piece has a new id. So another added line takes no id
  away.
- An added line can go again. When a later line fits that call and no other,
  neither is surely that call's, so the part read again has neither. It can go
  too when the record grows past what the read on, below, reaches. The pieces the
  line split are then joined, the field is absent if no added line is left, and
  the line is only in its own window, marked. So a page draws the part from its
  newest answer, and hides its marked copy of a line only while that answer has
  the line; it doesn't throw the copy away.
- Take out the added lines and join the pieces they split, and the list is
  `items`, but for the `list` and `more` of a group of more than 200 calls.

A line is added only when exactly one call fits it and no other line fits that
call alone. The part alone can't show that: its calls' results, and equal calls,
can be past its end. `CallsWithLater` in `core/internal/transcript/later.go`
reads on from there until every call that waited has its result or the turn
ends, at most 4 MB. When the 4 MB end first, no line that a call not reached
could fit is added, and when the record can't be read none is; the page keeps
the marked one. With an `omitted` item in the part, in the call's turn, no line
is added either, by the same rule and with the same exception as for `items`
above. One earlier in that turn, before the part starts, can
count too, but not when a readable line of an older message of the main agent
stands between it and the part: the read back above ends there. One after the
part can count only when the read on gets to it while a call still waits. Neither
read is told of a line that long: it ends there, since the 4 MB are fewer than the
16 MB a line may have, and `TestReadsPastAWindowEndAtALineLeftOut` holds that.

A request that isn't the main conversation's own, a subagent's, or whose call
isn't in the record yet, could still be put beside an equal call that is
running at that moment. The lines are
kept per task in memory only and go when bunki-core stops. A request bunki holds 45 minutes is dropped
unanswered with no line, and so is every one when bunki-core stops; one
whose hook goes away is dropped with its line. In each of those
cases, and with no bunki-core running or another holding the data
directory's lock, the hook exits 0 with no output, so the request stands
in the session and the page shows the hand-off notice. `permreq.Table`
remembers, in memory only, the sessions whose request it dropped at the
standing time, until a reading started since then sees the session's record
out of `waiting` or a new request for it is held; `marks.NoticeFor` asks it through a function,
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

## The hook's three times

The hook's three times are ordered: bunki-core
holds a request 45 minutes (`StandingTime` in `core/internal/permreq`), the
hook waits 45 minutes 30 seconds (`StandingTime` in
`core/internal/hookclient`) and the harness gives it 2,760 seconds
(`HookTimeout` in `core/internal/appdata`, which `core/tools/fixture`
checks); change them together. A question's are shorter: bunki-core holds it 2
minutes and the hook waits 2 minutes 30 seconds (`QuestionTime` in the same two
packages), but only once bunki-core has sent the line that says it's holding the
question (`hookclient.Holding`), for which the hook waits 2 seconds
(`FirstWordTime`), so a bunki-core that hangs or is still starting gives a question
back within seconds; `core/cmd/bunki-core/timeouts_test.go` checks both orders.

## A request from a session that isn't listed yet

niwa starts a session's harness first and writes the record its listing goes by
afterwards, so a session's first request can reach bunki before niwa lists it
(bunki#496). Such a request waits up to 30 seconds from when it came
(`permreq.LookupLimit`), listings included, and gets its card once a listing has
the session. niwa gives a start the same 30 seconds to find the session it
started, and takes the start back after that (read in niwa v0.73.1,
`dispatchCaptureTimeout`). A request from a session that never appears goes back
at 30 seconds, unanswered.

The person at the terminal isn't held up meanwhile: the session shows its own
dialog while the hook waits (measured on Claude Code 2.1.346, in
`docs/designs/current/DESIGN-bunki-permission-requests.md`). Only sessions bunki
started run the hook, so nothing else waits like this. Each waiting request
holds one of the 64 connections (`MaxOpen`).

`Loop.AwaitSession` in `core/internal/watch/listing.go` does the waiting, and
[core-sessions.md](core-sessions.md) says which listings it goes by.

The 45 minutes a request may stand count from when it came too, so bunki gives up
before the hook does, however long the lookup took.

Three things end the wait early, each with no card and nothing written to the
hook:

- The hook goes away. `handle` reads the connection during the lookup and
  cancels the lookup when it ends.
- The session asks again. The harness asks one request at a time and doesn't end
  the hook of one answered in the terminal, so the older one is over. This is
  only for a request with no card yet; a card shown is replaced by the readings'
  rule above. Another process that forges a request can so end the wait of a real
  one, which then stands in the session.
- The request was answered in the terminal. Its hook stays, so the status record
  has to tell (`Marker.MovedOn`, `Table.answeredMeanwhile`). A request found a
  second (`ReadingGap`) or more after it came is checked before its card shows:
  two looks a second apart, both showing the session out of its permission wait,
  give it back. A record that's missing, unreadable, doubled or of no known shape
  says nothing, and the card shows. The record doesn't say which request a wait
  is for, so one that shows the session's next request already waiting, before
  that one's hook connects, reads as this one still waiting: the card then shows
  for the request that's over, and the next one stands in the session. One
  found sooner isn't checked, since the record can trail the hook, and the
  readings after its card close it.
