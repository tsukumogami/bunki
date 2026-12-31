# How bunki works

bunki has two parts. bunki-core is a small local server that shows a page of
the sessions niwa knows about. The desktop app checks that the tools are in
order, starts bunki-core and shows that page in its windows.

This page describes what bunki-core does and how to run it from a clone. To
install the app, start from the [README](../README.md).

## The page

Each session in the list carries a mark:

| Mark | What it means |
|------|---------------|
| Working | the agent is working |
| Replied | its turn ended, and the next message is yours |
| Waiting on you | it's stopped on a permission, a question or something else only you can settle |
| Will resume | it's stopped until something other than you happens, such as a check, another session or a time |
| Stuck | it stopped with nothing set to wake it, though nobody is expected to answer it |
| Not running | its process has ended, and a message starts it again |
| Session gone | it no longer exists |
| Can't tell | bunki can't tell what it's doing, or can't reach it |

Each session takes one line: its mark, its name and that word. From the tree's
third level down Waiting on you is shortened to Waiting. The rest is in
the text the line shows when the pointer rests on it: the whole name, what the
session waits for, who started it and when. A session niwa refused a message
to reads Session gone when a part of it no longer exists, and Can't tell for
any other reason; that text says which. A selected session shows its conversation:
every prompt, a row for each thing the session ran, the answer to each permission
request beside the call it was for when bunki can tell which that was, and every
message the agent
writes, the last one in each turn marked as its closing message. The newest
comes first. A long conversation opens on its latest few dozen items, read
from the end of the record, and "Earlier messages" loads the ones before them.

### Starting a session

You start a session in one of niwa's workspaces, as a plain request or as a
shirabe skill, and bunki hands it to `niwa dispatch`.

When the workspace you want doesn't exist yet, "Make a workspace" takes a
name, the repositories to clone and a folder. The folder starts out beside
most of your existing workspaces, or in your home folder when you have none,
and follows the name until you change it. The form checks the name, the
repository lines and that the folder's parent exists before anything runs, and
bunki creates no directory itself. It hands them to `niwa workspace make` and
shows niwa's steps and each repository's clone as niwa reports them. Once the
workspace is made, the new-session form comes back with it chosen.

A repository that didn't clone shows why, with Retry, which hands it to
`niwa workspace retry`. You can go on without it instead, and the workspace
shows as "Not finished" until every repository is cloned or you dismiss
bunki's record of it. bunki stops a make that runs past 60 minutes, or a retry
past 30, and says it couldn't read niwa's answer. A make bunki was quitting
during, or one it finds still running when it starts, shows as cut off.

### Sending a message

A message goes to a session through `niwa retask`. While a session is Working
the message is held until its turn ends, unless you send it with Command (Control
elsewhere than on a Mac), which interrupts the session. A held message can still
be sent at once, or taken back. A send that finds the session still working is held too, and so is
one that finds it waiting on you: only "Decline and send" declines what it waits
on. While it waits in its terminal, a message waits for the turn's end; it can't be sent
by declining from here. bunki
keeps one held message per session, survives its own restart with it, and
delivers it once the turn ends. While niwa says that the session is busy or
that another niwa command has it, bunki keeps the message and tries again. It
gives the text back when niwa keeps saying so for too long, when niwa refuses
it for any other reason, or when bunki can't tell whether niwa got it. A
message it gave back stays, beside one you hold after it, until its session is
open in the page, which puts it in the message box; for a session that was
removed or is no longer listed, the list of sessions shows it until you remove
it. bunki never sends it again by itself, and the page shows it first, and the
held one once it's gone. bunki refuses a new message to a session, without
asking niwa, while more than 128 KiB of text it gave back for that session
waits for you. It also refuses one sent right away when the messages on their
way to the session would come to more than 1 MiB.

Every refusal reads as a sentence for niwa's reason word, with niwa's own
detail under it. When niwa says it started a copy of the session instead of
continuing it, there's no detail: the sentence says bunki can't tell whether
your message arrived, and to look at the conversation before sending it again.
Once niwa says a session can't take messages any more (it no
longer knows the session, or its harness entry, instance or conversation
record is gone), the page stops offering to send to it until niwa lists it
under another session id, as after a resume in a terminal, or bunki restarts.

If the page loses its connection to bunki, it says "Lost connection to
bunki.", shows every session as Can't tell, and starts or sends nothing until
bunki answers again.

## Sessions are niwa's, not bunki's

bunki doesn't own your sessions. A session you start from a terminal with
`niwa dispatch` shows in the window like one bunki started: its conversation,
its workflow step, its needs, and messages sent through `niwa retask`. Closing
the window or stopping bunki-core leaves every session running, and you can
keep driving it from a terminal with `niwa retask` or `claude attach`.

There are two known limits. The permission card covers only sessions bunki
started, because its permission hook rides on the tasks bunki launches, so a
session started elsewhere asks in its own terminal. And a Claude Code session
started without niwa isn't listed, since the list comes from niwa.

`TestEndToEndTerminalSession` checks bunki's side of this in CI, and
[the terminal sessions walk](walks/WALK-terminal-sessions.md) is the hand walk
against a real session, with its record.

## What bunki-core reads, runs and writes

It reads niwa's session and workspace listings, the agent's own conversation
record, Claude Code's status records for its processes and jobs, its list of
installed plugins, and the settings that say which plugins a workspace's
sessions load.

It asks niwa for the sessions, and for which session started which, when
something about them changes, whether or not a page is open. To notice that, it
looks once a second at the folders niwa keeps its session records in, at when the
files that name niwa's workspaces and configure them last changed, and at Claude
Code's status records. With no change it doesn't ask by itself, but while a page
is open it asks each time the page refreshes its list, every 5 seconds. When niwa
fails to list the sessions, it's asked again 5 seconds later, and while a
workspace can't be read, a workspace you named isn't there, the look at niwa's own
configuration doesn't come back, or niwa's answer isn't a list, once a minute. When
niwa fails to say which session started which, it's asked again after a minute, or
sooner when that changes. It's asked for both again when your computer's clock jumps,
as after a sleep.

The same look tells it which sessions are working, waiting on you or done, also
with no page open. A permission request you answered in the session's own terminal
is let go about 6 to 9 seconds after that, or a little sooner with a page open.

bunki-core can also ask koto about a stopped session only when something says the
answer may have changed: koto wrote one of its files on it, the session or one it
waits for did something, a time it waits for came, a window came to show its
workspace, you opened it with an answer over a minute old, or bunki's own mark that
you're there ran out. A question
koto couldn't answer is asked again after 5, 10, 30 and 60 seconds, then every 5
minutes until koto answers. For koto's files it looks at when they were last
written, and opens none of them. While a window shows a workspace it also asks koto
about every 5 seconds for the questions that wait on you there, and for the
workflow step of the session that's open. What a session wrote beside its
question is asked for once, whether for a window or for the page: once more after a
minute when there was nothing, and 5 minutes or more after koto couldn't say.

bunki-core can also follow the conversations that are open in a window. It then
looks at each one's record four times a second and reads it when it changed, and
reads the last message of each session that's done. It follows 32 conversations
at most, over all windows; one opened beyond those is read once another is closed.

A page asks for both by opening a feed, one answer that goes on for as long as the
page is open and tells it of each change. The feed also says which folder the workspace
of each window is, since a window can have it by a link and the sessions are listed
under the folder. bunki-core stops following what a window
showed about 30 seconds after the window went. bunki's own page opens no feed yet:
it still asks for each thing by the clock, so for now koto is asked when the page
asks, and none of those records is looked at or read for a window.

A conversation, however it's read, the page's own read every 5 seconds included,
also carries facts about each tool call: what it did in a few words, the file it
read or changed, whether it's at work or how it ended, when, and the size of its
result. The page makes its rows of them. All that a call was given and what it
answered is another answer, below. The few words for a command or an agent are
the description it was given, exactly as written up to 200 characters; a command
without one is told by its program's name at most. So a command of one word can be
there whole, and so can one that its description repeats. Nothing else a call was
given is among those facts, nor what it answered, and a file is named without its folder unless
it's clearly in the session's. A line about a permission request still shows the
command it asked about, as before.

bunki-core can also list the agents a session started, with how each stands. It
reads that only when it's asked: which files the harness keeps for the session's
agents, the small file about each, and what says which call started them and how they ended in the session's
record, in those of the agents that started others and at the end of each agent's own. Asked for one agent of that
list, it reads the agent's record and answers with its conversation as it does for a
session's: what the agent was asked, what it wrote, and the same few facts about each
call. bunki's own page asks for the list while the pane's Agents tab or an agent's
call shows, or the row of a call that started an agent is in view, and for one agent's
conversation while that agent is open there or a call of its shows.

Asked for one call of a conversation that a window has open or that was read in the last
30 seconds, a session's or one of its agents', bunki-core reads the record again and
answers with all the call was given and what it answered, tokens and passwords
included if they were there. A
text of more than 256 KiB is given as its first and last 128 KiB. A result the
harness kept in a file of its own is read from the folder it keeps for that
session, and from nowhere else. When that file is gone, the answer has the part the
record holds and says that the rest is missing. The text is in this one answer: bunki-core keeps
none of it, logs none and writes none to a file. When the record is gone or can't
be read, the answer says so. bunki's own page asks for a
call that a person opened, in the conversation or in an agent's, for as long as the Output
tab shows it: again while it runs, as it ends, and once the connection is back. It drops
the text once the tab shows something else or goes. For an older call of an agent's, it can
have the whole of that agent's record read back, part by part from its end.

It writes files only under its data directory, with one exception. When you
make a workspace with the form's boxes ticked, bunki adds one `[claude]` block
to that new workspace's `.niwa/workspace.toml`, so sessions can start there
and run shirabe's skills.

It runs no program but niwa and koto. (The code that will start Claude Code
itself is in `core/internal/child`; nothing uses it yet.) It asks koto which
step a session's workflow is at, what a session needs from you, what a stopped
session is waiting for and whether a session is interactive. It can hand koto your
answer to a question too, when you send one from the Waiting screen. For that
one koto run, and to see whether an answer is possible, it reads where the asking
session's record is kept from the settings file in that session's own folder. It
keeps none of it, logs none of it and gives the page none of it. It also tells koto you're
there while a session is open in the window you're using, and stops once you
move to another window or touch nothing for five minutes. When koto can't be
run, the Steps tab in the pane beside the conversation reads "The workflow step
can't be read." When koto gives a run's step but not the steps before it, the
tab reads "The step history can't be read." over the step it's at.

koto lists the questions waiting on you by going through its whole store, so
that read slows down as the store grows. bunki-core lets it run for up to 30
seconds, two at a time, and the window shows the questions once it ends.
The number beside "Waiting on you" has a plus after it while it may be too low,
and pressing it says why: a session's first read still goes on, a later one does
and the last answer came over 20 seconds ago, a read failed or left some out, or
the session list itself may be missing some sessions, because niwa, the window's
workspace or a session's record couldn't be read.
Every other koto read is cut at 3 seconds, but for the look at a question before and
after your answer to it, which has 20. The answer itself has 45. If koto is stopped
there, bunki says it isn't known whether the answer was recorded.

It needs niwa 0.71.0 or later. With an older niwa, or none on its `PATH`, the
page says so and doesn't offer to start a session, and bunki-core refuses to
remove one: a niwa older than that can remove a folder that a koto session still
needs. It reads niwa's version again before each removal, and also refuses when
it can't read a version number there, as with a development build of niwa. It needs koto 0.56.0 or
later, the first with `wait show` and `session mode get`. Handing over an answer
needs koto 0.64.0, the first that refuses one given on a machine where the asking
session doesn't run; with an older koto bunki sends none.

## Build and run it from a clone

Each release also carries bunki-core on its own, already built, as
`bunki-core_<version>_<system>_<processor>.tar.gz`. To build it yourself,
with Node 22 and the Go version in `go.mod`:

```bash
(cd ui && npm ci --ignore-scripts && npm run build)
go build -tags embedui -o bunki-core ./core/cmd/bunki-core
./bunki-core --data-dir ~/.bunki
```

bunki-core prints one line, the address to open, on 127.0.0.1 (port 7471
unless you pass `--port`), ending in a one-time start code after `#`. Opening
it lets that browser use the page, in a tab that already shows bunki too. The
page keeps the credential it gets for that start, so a reload or a second tab
keeps working. Restarting bunki-core prints a new link.

### The data directory

`--data-dir` names the directory bunki keeps its own files in. It's created
owner-only if missing, and bunki refuses one that's a symlink, someone else's,
or readable by others. It holds:

- `lock`, held while bunki-core runs;
- `cleaning`, an empty file bunki-core also holds locked while it's stopping and
  waits for niwa to clean up, so another bunki-core started then says that;
- `held/`, one file per session with a held message or one given back;
- `makes/`, the record of a workspace make while niwa runs it, kept afterwards
  when the make didn't finish, until a retry clones every repository or you
  dismiss it;
- `plugin/`, the permission hook every session bunki starts carries;
- `hook-path`, the program that hook runs;
- `hook.sock`, a socket, while bunki-core runs.

Once bunki runs sessions itself, which it doesn't yet, it also holds:

- `copy-id`, a random id for this directory;
- `sessions/`, one log per session of when it started, stopped, resumed and
  ended and why, and when you sent it a message or interrupted it, with its
  folder and its first message but no later message and no setting in it, kept
  until the session has been removed and you dismiss it.

A session still running after you remove bunki asks for permission in its own
terminal again, since the hook finds nothing to run.

### Which sessions it lists

By default bunki-core lists the sessions of every workspace niwa knows about.
Pass `--workspace-root <dir>` (repeat it for more than one) to list only those
workspaces. A niwa older than the session listing (`niwa sessions --json`)
can't list sessions itself. bunki-core then reads niwa's session records under
each `--workspace-root` directly, says so above the list, and shows nothing
until you name at least one root.

To see that fallback without a real niwa, put a fake one that has no session
listing first on `PATH`. `testdata/niwa/v0.45.0` holds what it prints and
`testdata/niwa/workspaces/` holds fixture workspace roots:

```bash
mkdir -p /tmp/fake-niwa
cp testdata/niwa/v0.45.0/* /tmp/fake-niwa/
go build -o /tmp/fake-niwa/niwa ./core/tools/fakeniwa
PATH=/tmp/fake-niwa ./bunki-core --data-dir /tmp/bunki-data --workspace-root "$PWD/testdata/niwa/workspaces/alpha"
```

### Stopping it

bunki-core stops on Ctrl-C. With `--exit-with-stdin` it also stops when its
standard input closes, and a `niwa sessions --json` it's running at that
moment is stopped too. A session start or a message already handed to niwa
gets 2 seconds to finish and is then stopped, so bunki-core is gone within 3
seconds and leaves no niwa running. A message cut off that way shows up as
returned, with its text, the next time bunki-core starts. While niwa is making a
workspace or retrying a repository, it gets up to 11 seconds to clean up
instead. bunki-core then prints `bunki-core: waiting for niwa to clean up`, and
is gone within 12 seconds, or as soon as niwa is done. A bunki-core started on
the same data directory meanwhile stops, saying that an earlier one is still
waiting for niwa to clean up.

## How the app runs it

The app starts bunki-core with `--exit-with-stdin`, holding the other end of a
pipe, so bunki-core never outlives the app even when the app is killed. Its
data directory is a `core` folder inside the app's own folder.

The app also passes `--setup-on-stdin` and writes on that pipe, one JSON
document per line, what its setup check found failing: niwa, koto, shirabe,
Claude Code, the shirabe plugin, or Claude Code's sign-in, which it learns from
the exit status of `claude auth status`. bunki-core shows the items in a band
over the page, and refuses a session start with the reason `setup-incomplete`
while one is failing. The sign-in is never failing: when Claude Code says it
isn't signed in, or the app couldn't tell, the band says so and refuses
nothing. `--setup-on-stdin` without `--exit-with-stdin` is refused.
