# The core's Go tests: what they keep away from, end to end, the sentinel and load

Read this before adding a Go test package or changing the scripted session, the fake niwa and koto, the strace allow-list or a timed test. What the sentinel guards is in [core-guards.md](core-guards.md).

## What `go test ./...` keeps away from

`go test ./...` starts no `niwa`, `claude` or `koto` installed on the machine,
reads nothing in the home folder of whoever runs it except Go's own settings and
caches, and doesn't start `sudo` unless asked. The one test that uses `sudo` checks
that for itself, as said below; `core/tools/offreal` keeps the rest so. Every test
package has a `TestMain` that runs its tests through `offreal.Run`, which
first gives the process:

- a decoy `HOME`, `CLAUDE_CONFIG_DIR` and XDG folders, all temporary;
- a `PATH` that starts with decoy `niwa`, `claude` and `koto`, and in which a
  folder holding a real one is replaced by links to everything else in it.

It also clears what the shell had set for niwa, koto and AWS, so that a
test, and whatever it starts, sees none of it:

- every `KOTO_*`, `NIWA_*` and `AWS_*` variable;
- `BUNKI_PARENT_DEATH_NIWA` and `BUNKI_LATE_KILL_NIWA`, with which
  `TestParentDeath` and `TestEndingNiwaLate` in `core/internal/niwarun` have
  their own test binary, started again, play another part.

A test that needs one of these sets it itself. No other variable is cleared:

- `GITHUB_ACTIONS` and `BUNKI_TEST_SUDO` have to stay. They decide whether the
  test below may use `sudo`, and without `GITHUB_ACTIONS` CI would skip that part
  with nobody seeing it.
- `BUNKI_CORE_AS_WRITER` and `BUNKI_CORE_AS_CORE` are read in the `TestMain` of
  `core/cmd/bunki-core` before `offreal.Run`, so clearing them there would change
  nothing.

A test that forgets to bring its own gets a decoy, never the real thing. When
the tests are done, `offreal.Run` fails the package if a decoy was started or
looked in, and names it: `started niwa sessions --json`, or `looked in the home
folder: ~/.claude/sessions`. It sees a look at the home folder by the access
time of the decoy's folders and links, so it refuses to run any test where the
temporary folder keeps no access times; `TMPDIR` can name one that does.

So a test sets `PATH`, `HOME` and `CLAUDE_CONFIG_DIR` itself with `t.Setenv`
when what it runs reads them; in `core/cmd/bunki-core`, `ownMachine` and
`ownHome` do that. A search path a test passes directly has the folder of its
fake first, before `/bin` and `/usr/bin`. A new test package needs this file,
and `TestEveryTestPackageUsesRun` fails without it:

```go
func TestMain(m *testing.M) { os.Exit(offreal.Run(m.Run)) }
```

A test that starts its own test binary again to run a test in it leaves `HOME` and
`PATH` as they are, and the decoys then hold for both. The second process clears
nothing either, so it gets every variable the test set for it. With `HOME` or
`PATH` changed, it makes decoys of its own, which hide a fake the test put on
`PATH`, and clears the variables above, the test's own included.

Only `_test.go` files may import the helper; `TestOnlyTestsImportThis` holds that.

What the check can't see:

- a program started by its full path, or found through a search path the test
  passes directly rather than through `PATH`;
- a real program in a folder a test's own `PATH` names, such as `/usr/bin`: that
  `PATH` replaces the one with the decoys, so a test sets it only when it brings
  a fake of every one of the three it starts;
- a look in the XDG folders, which are temporary but not watched, since Go's own
  tools use them;
- a home folder reached by a written-out path or from the account database
  rather than `HOME`;
- any other program or folder of the machine's, `sudo` among them;
- which test it was: run them one at a time with `-run`;
- on macOS, a lookup in the home folder that finds nothing. Listing a folder is
  what the check relies on there.

`TestListenHookRefusesAnotherAccount` runs a program as another account through
`sudo`. It does so in CI, and elsewhere only with `BUNKI_TEST_SUDO=1`; without
it the test skips and names the variable.

`TestTaskListSpeed` lists 100 sessions, 50 of them with a made-up session file
of about 4 KB, and says how many of those files it read.

## A test that writes a program and starts it

Linux refuses to start a file that any process has open for writing, with "text
file busy". A test closes the script it wrote, but a process that another
goroutine starts during the write has a copy of the open file until it runs its
own program. So nothing may start a process while a program is being written:
no parallel test, and no bunki-core running in the test's own process.

- A session of the test's own is a plain file that `core/tools/fakeclaude`,
  built in the package's `TestMain`, runs with `--fake-script <file>`. `/bin/sh`
  runs it in the launch's folder and with its input and output, but it gets none
  of the launch's flags. A file that isn't there ends it with status 6 and a
  sentence that says so.
- A test that isn't parallel itself writes its fake niwa or koto before its first
  `t.Parallel` subtest runs and before bunki-core starts. That goes for one that
  takes its place later too: it's written beside the first and only renamed then,
  as `stageNiwa` and `replaceNiwa` do.
- Inside a test that calls `t.Parallel` no moment is safe, since any other test
  may be starting a process. The program it needs is written or built in
  `TestMain`, and what differs between tests goes in as a plain file, a flag or
  a variable.

Don't try the start again on that error: it would also hide one from bunki-core.

## A test that keeps a bunki-core process running

It calls `ownSession` (`core/cmd/bunki-core/session_test.go`) on the command
before starting it, after making its temporary directories and before
registering its own clean-up that ends bunki-core. bunki-core gives niwa and koto process groups of their own,
so killing bunki-core leaves the ones it had started running, and one that makes
its log while the test's temporary directory is removed fails that removal.
`ownSession` has bunki-core lead a session, and a clean-up kills whatever is
still in that session and waits until nothing is, before the directory goes. It
kills nothing outside it, and a process listing it can't read fails the test.

The clean-up would hide a niwa or koto that bunki-core should have ended itself.
So a check for that belongs in the test's body, never in a clean-up.

## The scripted session

The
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
message that was held first and then sent by its id with the request's (a plain
retask, the hook exiting 0 with no output) and one allowed while a message held behind its card waits past
the held loop's 10-second fallback, delivered once the card is answered and
the turn has ended, each ending in its line in the conversation, then a make that fails one repository (niwa v0.49.0's recorded stream) and a
retry that clones it. The sentinel then interrupts the core and fails unless it
exits within `ShutdownLimit`; the end-to-end test also replays the recorded
make in both orders niwa may report the repositories in.

A shell script that stands in for niwa and handles SIGTERM starts its
background child before it sets the handler, since a child forked with one set
loses a SIGTERM that lands before its exec. It then loops over short sleeps
instead of a `wait`, around which macOS's bash 3.2 can miss the signal or
crash, and counts them, so it ends by itself when nothing stops it.

The fake niwa logs each run to `calls.log` beside it, and as `koto` to
`koto-calls.log`, one JSON line per run with its arguments and `at`, the
time it started; the steps route tests read `at` to check that no two koto
runs for one folder overlap. A koto run that answers then appends a second
line, its `pid` and `end`, which `fixture.ReadCalls` folds into the run's
`End`; a run killed at the 3-second cut logs no end. The system shows a long
write page by page, so a reader can meet half of a last line. The fake locks
its log until the line is whole, and `ReadCalls` leaves an unfinished last
line for the next read while that lock is held. With the lock free it's an
error, as is a broken line anywhere else. Read these logs with `ReadCalls`. An `authority check`
without `--session` or `-C` exits 2, as niwa's does. As `koto`, a run with `--steps` answers from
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
a `sleep.txt` may hold a fraction of a second. A `decisions content read` run
answers the same way from the `content.`-prefixed files, or from
`content-at/<identity>/`, the identity's slash written as `+`; with no
`stdout.txt` and no `exit.txt` there it refuses as koto does a need with no
content, exit 2 and `decision_not_found` (`fixture.SetContentAt`
writes the second). A `decisions history` run answers from the
`history.`-prefixed files and a `decisions answer` run from the `answer.`-prefixed
ones (`fixture.SetHistory`, `fixture.SetAnswer`); neither changes the other. The
fixture's instance has a settings file with made-up store settings, whose values
`fixture.StoreEnv` gives. bunki-core runs the content read in the background, so a
test that counts koto's other runs, or reads which came first, counts
`fixture.WithoutContentReads(calls)`, and one that compares a whole needs
answer compares `fixture.WithoutContents(doc)`. A `wait show` run answers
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
its five needs reads, a content read at least, and its wait, raiser and mode
reads, from `/`, and one answer, from the instance's folder, right after a read of
what stands on the question from `/`. The end-to-end test checks that the answer got
the instance's store settings and that no other run did. Beside it, the needs route tests read `at` to check
that an anchor's requests share one koto run.
On Linux, CI also sets `BUNKI_E2E_STRACE=1` for the end-to-end test, which then
runs the binary under `strace` and fails if it starts any program but niwa
and koto, if its own process makes any connect, or a bind or listen on anything but
`hook.sock` and its own 127.0.0.1 port (Go's loopback IPv6 probes aside),
or if it
runs niwa with a shape other than the ten on its allow-list
(`--version`, `sessions --json`, `workspace list --json`, the `dispatch` shape
and the same without `--interactive`,
`retask --json [--interrupt] -- <target> <prompt>`,
`workspace make --json --repo <line> [--repo <line> ...] <name> <folder>`,
`workspace retry --json <name> <repo>`, `lineage list --json` and
`cleanup --json -- <session-id>`, whose one value mustn't start with `-`), or koto
with any shape but the twelve, `session list --steps --execution-dir <folder>`,
`session list --execution-dir <folder>`, `decisions open --person owner
--at <anchor> --format v1`, whose anchor must be `anchor-` and a session id (`^anchor-[A-Za-z0-9][A-Za-z0-9._-]*$`),
`decisions content read -- <identity>`, whose identity must be a koto name, a
slash and 12 digits (`needArg` in `e2e_test.go`),
`decisions history -- <identity>`, held the same way,
`decisions answer --program bunki --by person:owner --option=<label> -- <name>
<digits>`, the one run that may have the store settings and must,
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
task, a new conversation item, a mark change, a task turning `waiting`, its
leaving `waiting`, a permission request's card, that card's going once its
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
mode, a top's needs or a need's content, or when the need listed in two trees'
answers costs more than one read of its raiser in a wait cycle. For the
contents it fails when two are read at once, when one is read more than twice,
or when none is. A change to one session's
wait must show within 10 seconds, and every task-list and conversation
request must answer within 4 seconds. It takes about 40 seconds.

## Changing one file and timing what follows

`core/tools/fixture/signs.go` writes the files niwa, koto and the harness
change as a session moves, each by a call of its own, so a test can change one
and time what follows. `Create` writes none of them but the harness's status
and conversation records.

`Layout.Signed()` is the fixture's own session. For another, fill in a `Signed`
with its id, its process and a copy of the layout whose `Instance` is its folder.
`StopAtTurnEnd`, `StopAtKotoQuestion`, `StopAtQuestion` and `StopAtPermission`
stop it at an ordinary turn's end, a koto question, a harness question and a
permission request. The first two take a `TurnEndLine`, which has the harness's
turn-end line written at once, late by the time given, or never. `Stop.At` is
when the status record changed. `Stop.Wait` returns when the line was written,
and a test that doesn't wait for a late one calls `Stop.Cancel`.

`OpenAnchor`, `OpenWorkflow`, `RecordWait` and `WriteKotoMode` write koto's
store under the fixture's home. `SetKotoMode` also has the fake koto answer in
that mode. `testdata/koto/store/` holds a store koto 0.61.1 wrote, with
made-up names, and `TestKotoStoreMatchesTheRecording` fails when the
fixture's store and that one differ in a path or a file's shape; its README
says how it was recorded. When koto changes its store, record again and make
the fixture follow. The fixture leaves out what nothing in bunki watches, a
closed anchor and a need's own decision files among them; the test's
`unwritten` list names every path left out, and what changes inside one of
those goes unseen. `WriteMapping`, `WriteLaunch`, `WriteSessionState` and
`WriteLineage` write niwa's files, and `SetJob` the harness's job state. No
recording holds those.

`TroubleNiwa` and `TroubleKoto` make one kind of run (`RunListing`, `RunMode`
and so on, or `EveryRun`) hang, fail, print something unreadable or answer
late, and leave the other kinds and the other fake alone. The zero `Trouble`
takes it away, which also ends a run that hangs. `NiwaRuns` and `KotoRuns`
count the runs so far by kind, from the `kind` each line of the logs carries.
A run reads its answer after a hang or a late wait, so to have one come back
with old data, set the new answer once the run has ended. A lease run writes
nothing to koto's store: to change the mode file as koto does on a renewal,
call `WriteKotoMode` or `SetKotoMode`.

The fake koto puts the time it answers in `read_at` in every v1 mode answer: a
read, a lease, its renewal and release, and a launch. So two answers that say
the same differ in `read_at`, as koto's do. `LeaseAnswer` and `LaunchAnswer`,
the answers it gives until a test sets others, aren't in koto's v1 shape and
get none; `SetKotoMode` sets ones that are.

## The terminal session test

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

## The hand run

`scripts/hand-run.sh <version> [--instance <folder>]` builds
`core/tools/handrun` and starts one real Claude Code session, so no test and no
CI step runs it for real. It's for an agent session niwa dispatched, before a
release. It takes the session through every `hand:` line of
`docs/window-list.md`, removes it and writes `docs/window-hand-run.md`. When
the checkout is in another instance than the calling session's, `--instance`
names a folder in the session's own.

`allSteps` in `core/tools/handrun/steps.go` says which entries each step covers.
`TestListIsCovered` fails when the list gains or loses a `hand:` line and the
steps don't. A failure's text goes into a public file, so every `fault` is a
fixed sentence, never a path, a name or something a program printed.

Only the steps decide whether the run passes: it exits 0 when all of them did and
1 when one didn't, whether or not the session could be removed. 2 is a run with
no record of its own: it couldn't run the steps, a signal ended them, it can't
tell which Claude Code ran the session, or it couldn't write the record. The run
removes its session with niwa directly, so a refusal says nothing about bunki's
own removal.

`TestRun` runs all of it against the fake niwa and koto, a bunki-core built
from the checkout and the plugin's own hook. `standIn` in `standin_test.go`
plays the session: it watches `calls.log`, and writes the conversation and
status records and raises the requests a session would. One subtest compares
the dispatch with the one bunki's own start makes, so a change to bunki's
arguments or environment has to be made in `dispatchCommand` too. A change to a
step needs its line in the list, `standIn` and the design's table read with it.
`TestUnreadIsNotGone` gives each look that passes because something is gone a
list or a conversation bunki couldn't read. A lasting problem bunki reports with
any other session leaves the look at bunki's list after the removal unread for
the same reason, and the record's removal line then says so.
`scripts/hand-run_test.sh` tests the script with a stand-in `go` and command.

### Every command it can run

`commands.go` builds every niwa command below, and `TestCommands` fails when one
is added or changed. A new command or option needs its own go-ahead first; see
[releases.md](releases.md). The test also fails when another file changes a
command's arguments, or when a new place in the package starts a program. Each
command the program runs itself is printed before it runs, every time. Of
bunki-core's, its own reads are printed once at each start, and a message is
printed when the program asks for it, so a repeat of the held `PING1` isn't. In
these, `<id>` is the session id this run's own dispatch returned, and no other.

The program itself runs:

- `niwa --version`
- `niwa authority check --json --session <the calling session's id> -C <folder>`
- `niwa workspace list --json`
- `niwa dispatch --detach --json --interactive --keep-alive=false --permission-mode default --environment - --model opus --name throwaway_dont_approve_handrun_<8 hex digits> -- <the first prompt>`,
  once
- `niwa sessions --json`, before the stop, before each cleanup and after the one
  niwa carried out, and again for up to ten seconds each time while its answer
  can't be read
- `niwa retask --json -- <id> PONG`, once, while bunki-core is stopped
- `niwa stop --json -- <id>`, once
- `niwa cleanup --json -- <id>`, and again only while every reason niwa gives is
  `instance-in-use`, a program still uses the instance, or `removal-gate`, the
  workspace's check before a removal kept it: every ten seconds, for 13 minutes at
  most (`removalWait`, from which the run's limit of 25 minutes is made). `passes`
  decides that by these two words alone, so nobody has to keep a list of niwa's
  texts. niwa also says `removal-gate` for an open question or an unfinished run,
  and the whole wait is then spent on it. Each try has niwa and its check look
  afresh, so nothing goes that niwa would keep. The wait ends sooner when the
  removal's own end is near: `afterRetries` keeps the last minute before 24:40
  free, so no repeat begins at 23:40 or later. `repeatCleanup` turns the repeat
  off.
- `koto version`, and `git status` and `git rev-parse HEAD` in the checkout
- `go build -buildvcs=false -o <its folder>/bunki-core ./core/cmd/bunki-core`

The dispatch's environment document has two fields: `path`, the folders of the
search path, and `plugin_dirs`, the one plugin folder in this run's data folder.
A test fails when a third is added, or when bunki-core's credential is in the
document or in that folder.

The bunki-core it starts, on a free port and never 7471, runs:

- `niwa --version`, from `/`, and `niwa sessions --json`,
  by itself, whenever it needs them
- `niwa lineage list --json`, from the workspace's folder, by itself too: once its
  list holds a session there, when that workspace's record of who started whom
  changes, and again after a minute when a read failed. `--workspace-root` keeps
  it to this run's workspace.
- `niwa workspace list --json`, once at every start, to know the other spellings of
  a workspace's folder, and once more when it starts with a held message left from
  before
- `niwa retask --json -- <id> <text>`, for `RUN <number>`, `NEXT`, `PING1`,
  `PING2` and `PING4`, each only because this run sent or held that message.
  `NEXT` is the one of these that doesn't go through bunki, which declines nothing at a
  question in the terminal: the run gives it to its own niwa itself, to end a question
  that is still open when a step calls `ready`, and the record says so.
  `PING1` is held, so bunki-core tries it again after niwa answers that the
  session is busy: that's the feature the step is about, not another form of a
  refused command.
- `niwa retask --json --interrupt -- <id> PING3`. This is the only command that can
  carry `--interrupt`: `interruptCommand` builds what's printed, and only the
  step `interrupt` asks for it.
- `koto session list --steps --execution-dir <the session's folder>`, or without
  `--steps` for a koto that doesn't have it
- `koto decisions open --person owner --at anchor-<id> --format v1`
- `koto decisions content read -- <need>`, by itself, for a need of this run's
  session that the read above lists
- `koto wait show --harness-session <id> --format v1`
- `koto session mode get <id>`

Apart from that read of a need, it runs koto only when this run asks for the
session's steps, needs, wait or mode. Every one of these only reads. It has
other niwa and koto commands, which no route this run calls leads to: its own
`dispatch` and `cleanup`, and making a workspace. It has no `niwa stop`. The two
koto commands that write, `session mode lease` and `session mode launch`, need a
page that says a person is there, and this run never does. `TestRun` reads the
calls the fake niwa and koto were given, with other sessions in niwa's list, and
fails when one writes to koto or names another session.

Neither starts `claude`. niwa does, for the session. Any niwa command can also
start niwa's own session watcher, or replace one that's running. That's niwa's
behaviour, not a command of this run.

### The order, and the two questions

Both questions come right after the start, because only the first prompt asks for
them. A hook on the machine can refuse the question tool in a turn that a
delivered message starts, so no message asks for one. The first is answered on
bunki's card and the second is left to the terminal, so that one can't come first:
declining it ends the turn.

`choose`, in `choose.go`, answers the first. bunki holds a question for the card
only while it counts the conversation as open: for 15 seconds (`ViewedFor`) after a
read such as this run makes, one that names the conversation's start and says
`questions=1`. A session that has just begun has no start to name. It therefore
runs a command before it asks, and the run lets go of that command only after two
such reads. So this step doesn't show what happens to a question asked right at
the start.

The question then stays on the card for 20 seconds (`standOnCard`), read every
five as the page does, and the constant's comment says why it isn't answered at
once. Each of its options goes with a command of its own, and the run picks the
second. The command the session asks for next says which option it went on with.
When something is wrong, the step says which: the first turn never showed, which
is also what a folder Claude Code doesn't trust looks like; the turn ended with
no question, or none came in time; bunki left the question to the terminal, or
closed it before the answer; bunki refused the answer, or didn't say that it took
it; or the session went on with something else, or not at all. `TestChoose` takes each of these.

`question` looks for the second. It first waits until bunki no longer counts the
conversation as open, and only then lets go of the command ahead of the question.
It does so when `choose` failed too, so that the question left to the terminal
still gets a result of its own where the session comes to one.

`question` sends nothing and tries once. It passes when bunki shows the session
waiting on a question, with the notice and its attach command, and with no
question on its card: the notice stands beside a held one too. It fails when bunki
still holds the question for its card at the last look, when the first turn ended
without a question, when the time ran out with neither a question nor a confirmed
end, or when the last look read bunki's list and the session wasn't in it, and
says which. The run goes on after each of these. The next step doesn't send anything;
the first one after it that does starts with `ready`, which ends a question
that is open by then with `NEXT`, sent with the run's own niwa (`endQuestion`). `turn` decides that a turn has ended, for this
step and for the messages that are sent once more. It wants two looks in a row
that find the end, so one first seen at the last look isn't confirmed.

`NEXT` has to reach the session once each time it's sent. `next.go` counts it:
`ready` right before it sends one and at the person's turn after it, and
`countNext` at the last read before `niwa stop`, so that a second delivery that
comes late shows too. All ask bunki for up to 500 items (`whole`), since the
page's 40 can leave out the first turns. What is wrong goes to
`answer-in-the-terminal`: too many, too few, or a last read that failed or left
out the start. The step that sent `NEXT` goes on, unless niwa refused it or gave no
answer that can be read: then that step fails with niwa's words, `NEXT` isn't sent
again, and the run ends. `answer-in-the-terminal` fails as well then,
since `NEXT` never arrived, and so it does when it saw the question and no
`NEXT` was sent, because the question closed by itself or the run ended first.
Such a run is repeated. With no question seen and no `NEXT` sent nothing is
counted. `TestNextArrivesOnce` takes each of these. Two cases it can't tell. With
two questions ended, a second copy of the first `NEXT` that comes just after
the second is sent looks like the second, should that one be lost. And a second
copy that comes only after the last read, which follows the reply to `PONG` at
once, isn't seen. So a test whose stand-in session writes a second copy in that
last turn writes it before the reply.

### What a removal has to show

`remove` runs `niwa stop` and `niwa cleanup` itself, so it says nothing about
bunki's own removal, and isn't a step. Messages, but for `PONG`, and listings do
go through bunki. What came of it is the record's `removal` line, which
`recorded` writes and `check-window-record.sh` reads in these forms alone:

- `removed`
- `removed (<sentence>)`: bunki's list still held the session, or couldn't be
  looked at.
- `not removed, session throwaway_dont_approve_handrun_<8 hex digits> (<why>)`:
  niwa's reason words with commas between them or, when it gave none, a sentence
  of the program's own.

The session's name says that its prompts aren't for a person to answer: until the
run answers them they stand in the machine's lists beside real ones. niwa cuts a
name at 40 characters and this one has 39, so a purpose can be one character
longer than `handrun` and no more. `TestSessionName` holds that. A record from
before the change names the session `bunki-release-check-<8 hex digits>`, and the
check takes that name too. It takes each name with hyphens or with underscores
between its words, and no mixture. `namePrefix` and `removal_form` change together.

Once niwa answers that it removed the session, `gone` looks: niwa's list may not
hold the id under any name, and the folder niwa named at the start has to be
gone. Neither lags behind niwa's answer, so only a list that can't be read is
read again. Then bunki's list has to drop the session. The three share the 30
seconds of `drop`; with a cleanup of up to 20 that is 50 of the 60 seconds
`afterRetries` keeps free, so a change to one needs that sum read again. A niwa
that takes most of the 30 to list its sessions leaves bunki's list one look, so
the line can then say that bunki's list still held a session it was about to
drop. When one of the first two shows something left, or can't be made, the
session is recorded as not removed: the run says what may be left, and doesn't
look at bunki's list. `TestRemoval` takes each case. The tests' niwa is the stand-in behind a
script (`removingNiwa`) that changes the list and removes the folder before a
cleanup returns.

### What it prints of niwa's words

`call` throws niwa's standard error away, since it can name things that don't
belong in this command's output. The stop and the cleanup are the exception:
when niwa doesn't carry one out, `end` has `quote` print niwa's error text and
the words of its answer that say what failed, each line after
`niwa stop said:` or `niwa cleanup said:`. `shown` keeps the last 4000
characters and 40 lines, replaces the caller's key and turns every control
character into a question mark. The output can therefore name folders and
sessions of the machine. `detailsIn` leaves out the programs the answer lists,
but nothing looks for programs in the error text, which may name one that is in
the way with its first argument. The record never holds any of it, which `TestRun` checks
with a marker. Of a refused removal it holds niwa's reason words alone, and only
those of the form `reasonForm` takes.

### How it keeps to its own session

`start` takes the id from niwa's answer to the dispatch and keeps it in
`hand.session`. Every message goes through `send` or `restart`, which take it
from there. `remove` gives only that id to `stopCommand` and `cleanupCommand`,
and before each `confirmed` reads niwa's list and wants one session under both
the id and the name. With no id, `nameless` says what to look for, and neither
command runs. None of the commands has a force, discard, kill, reap or destroy
in it.

The first command niwa refuses ends the run: `refuse` keeps `runSteps` from
trying another step, and no other form is sent. `handedBack` finds a held `PING1`
that niwa refused, or whose answer bunki couldn't read, and ends the run too.
Any other failure of the step `hold` also ends it, because the message may still
be waiting: while niwa refuses it as `busy` or with `concurrency`, bunki goes on
trying it. Only `held.LockedLimit` for `concurrency`, and `held.BusyTurnEnded`
for a `busy` once the turn reads as ended, put an end to that.
`remove` still runs then. It ends at the first refusal of its own, but for the
cleanup's repeat, and `leave` says what is left to do. `cleanup-incomplete` is
niwa's reason for a cleanup that began and didn't finish. It isn't tried again.
The output says that the session's folder is gone only when `incomplete` looked for the folder niwa named and it wasn't there.

bunki-core keeps a message niwa refuses as `busy`, and a held one it refuses with
`concurrency`, and sends it again by itself, so a run that ended with one held
would have niwa wake the session it had stopped.
`takeBack` therefore withdraws it before the stop, with
`DELETE /api/tasks/<id>/held?message=<message id>`, the page's own request, and
the id bunki's list has just given. That is a call to bunki that starts no niwa,
koto or `claude` command. It withdraws only what is held for this run's session
and reads as something this run sent, and with nothing held it isn't sent. bunki
may answer that the message is already gone. Until the withdrawal, bunki-core can
still try the message again, as the same plain `niwa retask --json -- <id> <text>`.

`takeBack` also says whether it's sure that nothing is left to send. It isn't
when a withdrawal failed, the list or the held messages couldn't be read, a
message this run didn't send is held for the session, or bunki never answered one
of this run's own. The reason is printed, `remove` stops bunki-core before
`niwa stop`, and the record notes that. When it's sure, bunki-core runs on.

Once `niwa stop` has been asked for, bunki-core is never started again: it looks
at its held messages every second, so a new start could send one after the stop.
With none running after the cleanup, because `remove` stopped it or because it
failed to start again in an earlier step, nothing can show that bunki's list
drops the session. The run and the record's removal line say so. A message still held then goes with
the run's folder, which is removed as the run ends.

One case is left. A bunki-core that hangs when it's told to end is killed after
20 seconds, and a `niwa retask` it had already started for this run's session can
outlive it. bunki-core normally ends such a call within about three seconds.

A signal (`SIGINT`, `SIGTERM` or `SIGHUP`) ends the steps through `untilSignal`,
and `carryOut` still removes the session, under a context the signal doesn't
end. No record is written. A dispatch under way is told to stop, and niwa takes
back what it had half made. The time limit does the same to the steps, ten
minutes after bunki-core's first start: the removal has until 24:40, and a record
is written with the steps not reached as failed, unless no session id is known.
A removal that isn't over then is cut off, and `leave` prints the session's id and the commands that remove it.
`SIGKILL` can't be answered: the session stays, and its name and id are the last
thing printed about it. The run's folder, `/tmp/bunki-hand-run.` and six
characters, stays too.
