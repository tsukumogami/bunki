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
`PATH` as they are, and the decoys then hold for both. With either changed, the
second process makes decoys of its own, which hide a fake the test put on `PATH`.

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
message sent with "Decline and send" (a plain retask, the hook exiting 0 with
no output) and one allowed while a message held behind its card waits past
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
a `sleep.txt` may hold a fraction of a second. A `decisions content read` run
answers the same way from the `content.`-prefixed files, or from
`content-at/<identity>/`, the identity's slash written as `+`; with no
`stdout.txt` and no `exit.txt` there it refuses as koto does a need with no
content, exit 2 and `decision_not_found` (`fixture.SetContentAt`
writes the second). bunki-core runs that read in the background, so a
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
reads, from `/`, and the needs route tests read `at` to check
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
with any shape but the ten, `session list --steps --execution-dir <folder>`,
`session list --execution-dir <folder>`, `decisions open --person owner
--at <anchor> --format v1`, whose anchor must be `anchor-` and a session id (`^anchor-[A-Za-z0-9][A-Za-z0-9._-]*$`),
`decisions content read -- <identity>`, whose identity must be a koto name, a
slash and 12 digits (`needArg` in `e2e_test.go`),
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
