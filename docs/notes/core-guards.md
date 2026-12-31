# What bunki-core may write, dial and run

Read this before adding a file write, a connection, a program start, an import or an API route to bunki-core, or changing `core/internal/child`, `core/internal/wstrust`, `.golangci.yml` or `core/tools/readonlycheck`.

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
directories (niwa refuses a search path holding any other). koto runs in twelve
shapes only, `koto session list --steps --execution-dir <folder>` and `koto
session list --execution-dir <folder>`, each run from that folder, and `koto
decisions open --person owner --at <anchor> --format v1`, `koto decisions
content read -- <identity>`, `koto wait show
--harness-session <id> --format v1`, `koto wait show <name> --format v1`,
`koto session mode get <id>`, the presence lease's take and release, `koto
session mode lease <session-id> --holder <holder> --for 120` and the same
with `--release` in place of `--for 120`, and the auto launch, `koto session
mode launch <session-id> --mode auto --by person --at <time> --label
dispatch`, which nothing calls yet, and the read of what stands on a question,
`koto decisions history -- <identity>`, each run from `/`, with
niwa's environment plus `KOTO_SESSION_BACKEND=local` and no other
`KOTO_SESSION_` variable. The twelfth is a person's answer to a question, `koto
decisions answer --program bunki --by person:owner --option=<label> --
<session> <decision id>`, run from the instance folder of the session that asked
and with that session's own store settings in place of the local ones
("The settings an answer runs with", below). One more package may start a program:
`core/internal/child`, which starts, feeds, interrupts and ends one Claude
Code process for a session. Only `core/internal/hostproc` calls it, for the session
manager, which bunki-core opens only when it's given niwa's library
(`core/cmd/bunki-core/ownsessions.go`). `main` gives none, and no flag, setting or
variable does, so the program runs no claude. It runs the `claude` its launch names (`child.Program`), never one
from bunki-core's own PATH, in one shape, `claude -p --input-format
stream-json --output-format stream-json --verbose --permission-prompt-tool
stdio` and then the launch's own arguments (`child.Args`), which must name the
session id once and carry no flag the package sets itself. `Start` refuses a
launch holding this start's API credential, `CLAUDECODE` or
`CLAUDE_CODE_ENTRYPOINT`, or naming a plugin folder that is, or is inside,
bunki's own, and it sends no message: the caller checks the
session and then calls `Send`. With no turn running, `Send` returns once the
message is written to the process, and during a turn once it's queued; it returns
`ErrEnded` as soon as the process ends or is being ended. An exit's reason is a failed turn's error only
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
write, and only under the data directory (its `cleaning` lock is described in
[desktop-windows.md](desktop-windows.md)), `core/internal/wstrust` aside, only `core/internal/hookclient` may
dial, only `core/internal/niwarun` may
run niwa, only `core/internal/kotorun` may run koto and only
`core/internal/child` may run claude), `core/tools/readonlycheck` checks the whole dependency graph of the
binary the same way and holds niwa's arguments to constants and validated
values and koto's to twelve exact shapes, the lease's take and release and
the auto launch among them, each built from a `niwarun.SessionID` and a
`kotorun.Holder` or `kotorun.LaunchTime` with `dir:` `RootDir`: the two listings, each ending in
one unchanged `Dir` parameter's `Arg()` with `dir:` that same parameter's
`Arg()` (a planted `--steps` after the folder, `--steps=` value, added flag,
`Anchor`'s `Arg()` as the folder or other run folder fails it), and the
needs read, `decisions open --person owner --at`, one unchanged `Anchor`
parameter's `Arg()` and `--format v1`, with `dir:` the constant `RootDir`,
`/` (a planted added flag, changed word, unvalidated `--at` value, other run
folder or added `KOTO_SESSION_` variable fails it), and the content read,
`decisions content read --` and one unchanged `NeedID` parameter's `Arg()`,
with `dir:` `RootDir` (a planted flag on either side of the `--`, a missing
`--`, `content write`, a second identity, plain string, `Anchor` value or other
run folder fails it), and the wait read,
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
`kotorun.NeedID`,
`kotorun.HarnessID`, `kotorun.SessionName`, `kotorun.Holder`,
`kotorun.LaunchTime`, `kotorun.Option`, `kotorun.Decision`,
`kotostore.Settings`, `niwarun.SessionID` and `niwarun.Folder`,
`child.Args` and `child.Program`, may appear
only in that type's constructor, `AnchorFor`, `NewDir`, `NewNeedID`, `HarnessIDFor`,
`NewSessionName`, `HolderFor`, `LaunchTimeOf`, `NewOption`,
`DecisionOf`, kotostore's `Read`, `NewSessionID`, `NewFolder`,
`NewArgs` or `NewProgram`
(rule `validated-literal`; the empty literal, the zero value, is allowed),
so no value reaches a shape unchecked. `NewSessionName` checks a name's
form, not whose it is, so any reference to it, a call or a function value,
outside `core/internal/needs`, kotorun's own besides its declaration
included, fails rule `ctor-caller`; the self-test plants calls from
another package, from `core/internal/api` with the request's name, a
function value and a call inside kotorun, and a call from the needs parse
as a control. `NewNeedID` and `NewOption` are held to the same package the same way. It also holds the hook to one
`net.DialTimeout("unix", "hook.sock", ...)`, a unix listen to `appdata`, and
`ApplyAnswer` and `AnswerQuestion`, which answer a permission request or a question,
to the answer endpoint's handler in `core/internal/api`, and koto's session
settings to `kotorun`'s one `KOTO_SESSION_BACKEND=local` but for the answer to a
question (below, "The settings an answer runs with"), and `wstrust`'s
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

## The settings an answer runs with

One koto run, the answer to a question, gets the settings that say where the
asking session's record is kept, since koto refuses an answer whose record it
can't reach. `core/internal/kotostore` reads them from `.claude/settings.json` in
that session's own instance folder, only when a person presses an answer or a
card asks whether it can have buttons, and keeps nothing. It refuses a file
that lies outside the instance once links are followed, one other users can read,
and one that lacks a name koto needs. It never fills a missing one in. The path style
is the one name koto can do without: left out it isn't passed, and given blank or not
as text it makes the file one that lacks a name.

`readonlycheck` is there to catch somebody who leaves this path by mistake: with a
new caller, a copied method, a renamed function, a second file. It isn't there to
stop code written to get round it, and doesn't. It doesn't look for log lines as such:
inside kotorun one can print the values unseen by it (below). In the files built for the system
it runs on, tests aside, it holds (rules `koto-backend`, `store-settings`,
`runner-shape`, `runner-args`, `run-dir`, `perm-answer`, `ctor-caller` and
`validated-literal`):

- Only `core/internal/kotostore/settings.go` may hold a string that begins with the
  name of one of the seven variables, and no file one that begins with another
  `KOTO_SESSION_` name. kotorun's own `KOTO_SESSION_BACKEND=local` is the one
  exception. `kotostore` may not call `os`'s reads of the environment, and may import
  only `fsread` from this module.
- That package is the one file `settings.go`, held byte for byte to a digest in the
  check's `pinned.go` (rule `pinned-file`), as `child`'s `command.go` is. Any change
  to it, a comment's too, fails until the digest there is renewed. Whoever renews it
  is asked to read first where the values go; the check can't tell whether they did.
- Only `Server.answerSettings` in `core/internal/api`, which serves the look and the press,
  may call `kotostore.Read`.
- In `kotostore` only the method `Settings.StoreEnv` may read the values from the
  type, and `Settings` may have no field but the one that rule names. The method may
  stand only as the `store:` of the answer's invocation, uncalled, and only
  `Runner.AnswerNeed` in kotorun may build that invocation, written out as an argument
  of `run`. No other koto run may have a `store:`, the history read included, and
  only `Runner.run` may read it.
- No package of bunki-core may import `text/template` or `html/template`, which call a
  method by a name in a string (rule `reflect-import`). None does today.
- The answer has one shape, with one person, one program name and a validated
  option, session name and decision id. `kotorun.NewOption` is called only from
  `core/internal/needs`.
- Only `Server.pressAnswer` in `core/internal/api`, the handler of a person's press, may
  call `AnswerNeed`.

The check reads the source one expression at a time, by names and not by following
values. These things it doesn't hold, and the person who reads a change has to:

- Inside `kotostore` the digest says only that nothing changed since the review. No
  rule says what `Read`, `pick` and `StoreEnv` do with the values.
- Inside kotorun `Runner.run` holds the values to start koto, and no rule says what
  it does with them, nor what `holdsAny` does, which gets them from it. A log line in
  either passes the check, and so does one anywhere else on the answer's way but in
  `kotostore`, where the digest refuses it. Tests
  look for those:
  - `TestSettingsReachNobodyButKoto` in `core/internal/api` presses through the real
    runner with a koto that succeeds, refuses, fails, says it wrote nothing, is killed,
    prints too much, can't be started, leaves something that holds its output open, or
    is stopped at its limit or with bunki-core. It wants nothing at all in the server's
    log, through `os.Stdout`, `os.Stderr` and Go's own logger, and
    `TestNothingGoesPastTheProgramsOutput` runs it again in a process whose whole output
    it reads.
  - `TestNothingIsPrinted` in `core/internal/api`, `kotorun`, `needs`, `fsread` and
    `kotostore` runs
    the package's tests of an answer once more in a process of their own
    (`offreal.Quiet`) and fails on any output, on every way those tests take. A new
    test of the answer has to match the pattern it gives, and a new branch needs a
    test that takes it. In api and kotorun the pattern names the tests by the start of
    their names; in needs, fsread and kotostore it's every test.

  A line on a way no test takes isn't found. That was measured with a log line on one
  branch at a time, in the functions that send an answer and those they call
  with a setting, koto's text or an environment in reach: all of `answer.go` in api, needs and
  kotorun, kotorun's `run`, `find` and `Env`, niwarun's `Env`, fsread's `ReadPrivate`,
  the escaping in needs and shown, `writeJSON`, and all of kotostore. One such way is
  left there, the `return` after the loop in `askersInstance`, and the program can't
  take it: `RaiserTask` gives the id of a session in the list it was handed, and the
  loop looks for that id in the same list. No settings have been read there yet. One
  branch of kotostore's `Read`, for a file that can't be opened, is taken only when the
  tests don't run as root. A file that
  opens and then can't be described or read, as on a network drive, is one fsread's
  tests stand in for (`readOpened`).

  What runs before the settings are read isn't covered: finding the asking session in
  the list, and working out how a folder is spelled. A line there can't print them, and
  many of its branches are taken by none of these tests. Nor is what no answer runs.
  One of those has bunki-core's whole environment in hand, `hostproc.Env`, which makes
  the environment of bunki's own sessions, and `TestEnvPrintsNothing` there takes each
  of its branches and wants no output. The bunki-core that ships opens no such sessions
  yet, and what carries that environment on from `Env` wasn't measured.

  A line sent to the system's log isn't found, by these tests or by `readonlycheck`.

  The `Result` `run`
  returns keeps the values behind `HoldsSetting`, which tells its caller only yes or
  no, for as long as the `Result` is kept.
- The rule on names reads one string at a time, from its start. A name in the middle
  of a string or put together from pieces, or code that passes on every variable of a file or of an environment, isn't seen.
- `answerSettings` hands a `Settings` to its two callers. No rule says how long they
  keep it. It prints as a fixed word, and only `AnswerNeed` may take the values out.
- `answerSettings` and `pressAnswer` are held by their name, their type and their
  package. No rule says who calls them, or what else stands in them, a function
  literal included: that only the route calls `pressAnswer` is for the reader to see.
- The digest covers `settings.go` alone, not the `fsread` it calls, nor kotorun.
- No rule says which text `needs` makes an option of. Today it's the labels koto keeps
  for the question.
- A file of `kotostore` built only for another system isn't read here. CI runs the
  check on Linux amd64 and macOS arm64, and nothing reads one built for neither.

koto is handed the values, so its own output can repeat them. What of it bunki passes
on, and the check it goes through first, is in
[core-koto-reads.md](core-koto-reads.md), "Answering a question".

`Settings` prints as a fixed word in every `fmt` form and in JSON, and its
errors say only which kind of thing was wrong. In a koto run's description the values
sit behind a function, so no print of one shows them either. Three limits stand:
another program of the same user can read koto's environment while koto runs; Go can't
promise that a key is wiped from memory once it was read; and a program of the same
user that swaps a folder for a link right after the place of the file was checked, or
made the file a second name (a hard link) of one outside the instance, isn't noticed.
Such a program could as well write its own settings into the file. A niwa command that
gives an answer these settings itself could one day replace reading the file.

## The page's address

`GET /` answers the page, with one exception. When its `workspace` is another
spelling of a workspace niwa lists, one registered through a symbolic link, it
answers 307 to `/` with the resolved folder in its place, every other parameter kept, and
`Cache-Control: no-store`. Only a spelling in niwa's last workspace list is sent
on, to the folder bunki last found it to lead to. Asking for the page looks at
nothing on disk, and the address sent is on this server whatever the parameter
holds. It has no fragment, so the browser keeps the one the window
came with, which holds the start code. The route needs no credential, so all it
tells is that niwa lists a workspace by a link the asker already named, and where
that link leads. Before niwa's first list the page waits for it, 5 seconds at most.

## API requests

Every `/api/` request but the start-code exchange needs the per-start credential
in `X-Bunki-Credential`, and requests that change something need the page's
exact Origin; `core/internal/guard` holds those rules.

`GET /api/tasks/{id}/calls/{call}` is the one route that answers with all a call was
given and answered. Its rules, which hold that no request names a file or a text to
look for, are in [core-sessions.md](core-sessions.md#what-one-call-was-given-and-answered).
`TestACallsTextGoesNowhereElse` and `TestAgentsWordsStayWhereTheyBelong` hold that
the text is in no other answer, log line or file.

## The feed

`core/internal/api/feed.go` tells a page of changes over one answer that doesn't
end. What the page says its windows show decides what the watch loop reads
(`core/internal/watch/open.go`).

- `POST /api/feed` with `{"windows": [{"workspace", "open", "start", "record",
  "silent"}]}` answers one JSON document a line: a hello with the feed's id, a
  commit of all the store holds of what the windows show, then a commit for each
  change, and a beat every 5 seconds whatever else is sent. The lines' schema is
  `schema/bunki.feed.v1.json`, and `TestFeedSchema` holds each kind to it.
- `PUT /api/feed/{feed}/interest` takes the same body and answers 204, or 404 once
  the feed has ended.
- A window's `workspace`, and a refresh's, may be another spelling of one niwa lists.
  The server settles it (`core-sessions.md`, "One spelling for a workspace's folder").
- A commit's `folders` give the folder each window's workspace was settled to, by the
  name the window gave. A whole commit always says them, and one without the field means
  that no window named a workspace. Another commit has them only when they changed,
  together with the entries that come or go for it. They replace the ones sent before.
  When the last name goes, a commit that isn't whole leaves the field out. A page keeps
  the names it holds even so: one that comes back with the same folder may not be sent
  again. A page looks its workspace up there before it
  compares it with an entry's. After it said a new name, the folder isn't known until
  the next commit that has it.
- `POST /api/refresh` with `{"workspace", "open"}`, `open` optional, answers 204 at
  once. What it finds comes over the feeds.
- A refused credential is 403 with `credential-refused` before anything else is
  looked at. A 33rd feed gets 503, over 64 KiB 413, over 20 windows or a body that
  can't be read 400.
- The feed's id is random and lets nobody in. Keep the credential, and an error
  that could hold what a session said, out of every line and log.
- The server's limits on reading and writing are for whole requests, and a feed
  lasts past both. net/http lifts the limit on reading once the request's body has
  been read to its end, and from then on notices a page that goes away. The feed
  sets a limit of its own on each write.
- Each 64 KiB written has 5 seconds to find room (`stallLimit`), and a feed whose
  reader has stopped is dropped. A slow reader isn't promised its feed: the system's
  buffers grow to megabytes, and a write that found them full goes on only once a good
  part is free. A window that took 100 KB a second lost its feed on macOS after 5 to 8
  seconds, and a smaller send buffer didn't help (bunki#444).
- That a reader is behind is noticed only once the system's buffers are full. On a
  quiet feed it can take very long, and until then the reader costs one of the 32
  places, a goroutine, and the reads its windows ask for. What ends it is a line that
  no longer fits (beats alone take a day or more to get there), its connection
  closing, or bunki-core stopping.
- No lock is held while a line is encoded or written, so no reader holds up
  another, a send or an answer.
- A feed ends as the run's context does: `context.AfterFunc` moves the write
  deadline to now, or a stuck write would outlast `ShutdownLimit`. The handler
  waits for an `AfterFunc` that has begun, since `http.ResponseController` mustn't
  be used after the handler returned.
