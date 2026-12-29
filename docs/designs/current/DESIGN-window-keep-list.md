---
schema: design/v1
status: Current
problem: |
  What a person can do in bunki's window is spread over page code, bunki-core
  and some 780 page and app tests, and nothing ties a test to what a person
  would lose without it. A pull request can change behaviour and test
  together, and a release waits only on jobs that say the tests pass. What
  needs a real Claude Code session is tried by hand, on no schedule, and
  nothing in the release path reads whether it was.
decision: |
  One Markdown list, docs/window-list.md, names the proof of each thing a
  person can do. A Go command in the snapshot job checks that every named test
  exists, runs and still matches a fingerprint of its own source. Another Go
  command, started by an agent session, runs the hand steps against one real
  session and writes a dated record. A bash script refuses a release, in the
  preflight and in a job the release waits on, when the record is more than 7
  days old, when it was made for an older minor version of bunki or on an older
  one of Claude Code, or when a hand step has no passing or waived result. A
  newer niwa, koto or shirabe is a warning.
rationale: |
  Each part runs where its needs are met: finding a test's extent takes a
  parser, so the list check is Go, while the release check needs only gh and
  git, so it's bash. Fingerprints cover one test because shared test files
  back many entries. The hand run starts its session with niwa directly,
  since bunki-core doesn't pass on what niwa needs to let an agent remove it,
  and changing that would change what ships.
upstream: docs/prds/PRD-window-keep-list.md
decision_provenance: inline-resolved
---

# DESIGN: window keep list

## Status

Current

## Context and Problem Statement

bunki's tests live in three places. `ui/test/` holds about 590 page tests on a hand-written
DOM, `desktop/test/` about 190 app tests, some of which drive the installed app under a
virtual display, and Go tests sit beside bunki-core's packages. Each is named for the
detail it checks. No file says which of them a person's use of the window rests on, so
three things go unseen: a behaviour removed together with its test, a test renamed or left
out of `desktop/package.json`'s hand-kept file list, and a test that never runs.

The release path has two places a check can stand. `ci.yml`'s jobs run on every pull
request and on `main`, and `prepare-release.yml` hands shirabe's release workflow the list
of those that must be green on the released commit. `prepare-release.yml` also has a job
of its own, `readme-version`, which the `release` job waits on.
`scripts/release-preflight.sh` runs earlier still, on the releaser's machine, before a
draft exists.

Hosted checks have no Claude Code sign-in and use stand-ins for niwa and koto. What only
real tools show is written as a manual page, `docs/walks/WALK-terminal-sessions.md`, last
followed on 2026-12-21. Its last step couldn't be finished from an agent session: niwa
refuses to stop or remove a session for a caller it can't place, and the page strips the
environment that places it.

So the design needs a list a machine can read and a person wants to read, a check that ties
it to test source, a command that runs the hand steps unattended, a record it writes, and
a release check that reads the record.

## Decision Drivers

- **D1. A person's words first.** The list is read by contributors deciding what they may
  change. Whatever the check needs can't bury that.
- **D2. Tests in three languages.** Go, TypeScript and plain JavaScript, with names that are
  sometimes template text, inside loops or `describe` blocks. Seven Go test names exist in
  more than one package.
- **D3. No false alarm that teaches people to ignore it.** An edit elsewhere in a test file,
  or a skip that never applies in continuous integration, passes.
- **D4. The release check runs in two places**: a hosted job and the releaser's machine, on
  a commit that isn't checked out there.
- **D5. niwa decides who may stop and remove a session.** An agent session may act only on
  sessions it dispatched from its own workspace root, recognised by `NIWA_CALLER_KEY`.
- **D6. The freshness rule may change.** Which tools stop a release, and whether age counts,
  has to be one small edit.
- **D7. Nothing that ships changes.** No page, desktop or bunki-core code.
- **D8. Bash or Go's standard library**, and conventions the repository has: `core/tools/`
  for Go commands, `scripts/` with a `_test.sh` beside each script.

## Considered Options

### Decision 1: how the list is written, and where its check lives

Resolved inline.

The list has about fifty entries. Each carries an id, a sentence for people, and proofs a
program resolves. The check reads Go, TypeScript and JavaScript source, `ci.yml` and two
`package.json` files, on every pull request, inside a job a release needs green.

#### Chosen: one Markdown file, read by a Go command in the `snapshot` job

`docs/window-list.md` is ordinary Markdown: a heading per group, a heading per entry whose
text is the id, a sentence or two, and proof lines in a fixed form.
`core/tools/windowlist` parses it and the tests it names. It runs as a step of `snapshot`,
which `prepare-release.yml` already requires, which runs on drafts, and which waits for no
other job. `core`, where the listed Go tests run, waits for `page`, which builds the page:
anything that skipped `page` would skip the tests and, had the check run there too, the check
with them. (When this was decided the `ui` job built the page and `core` waited for that one;
[the CI notes](../../notes/ci.md) describe today's jobs.)

This differs from the first idea of a shell script under `scripts/`. Finding where one
test starts and ends needs a parser for Go, which the standard library has, and careful
line work for the rest. In shell both would be patterns, and D3 is where patterns fail.

#### Alternatives Considered

**A bash script in the `skeleton` job.** It needs no toolchain and matches the other
release scripts. Rejected because telling a skip inside an `if` from one that always
applies, and one Go test's extent from the next, needs a parser.

**A data file (TOML or JSON) with the Markdown generated from it.** It's easier to parse.
Rejected on D1: the file people edit wouldn't be the one they read, and Go's standard
library has no TOML.

**A tag comment beside each test, with the list built from the tags.** The tag moves with
the test, so a rename costs nothing. Rejected because deleting a test would delete its
entry's proof with no edit to any list, which is the accident this exists to catch.

### Decision 2: what the fingerprint covers

Resolved inline.

A changed test has to be noticed, without every edit to a shared test file setting it off.
`desktop/test/installed.test.mjs` alone backs more than twenty entries.

#### Chosen: the exact source of one test

The fingerprint is the first 12 hexadecimal digits of the SHA-256 of the test's own lines,
from its declaration to its end. For Go that's the function as `go/parser` gives it,
without its doc comment. For TypeScript and JavaScript it runs from the `test(` line to the
first later line, at the same indentation, that closes the call.

A test is identified by its file and the text of its name as written in source, so a name
like `with ${what} in view` is one test. Whether it's skipped is read from source too.

#### Alternatives Considered

**A fingerprint of the whole file.** It also notices a changed helper in that file.
Rejected on D3: a file that backs twenty entries would need twenty refreshes for one
edit, and people would refresh without reading.

**The commit that last touched the test, from git.** Nothing to store as a hash. Rejected
because pull requests are squashed and hosted checkouts are shallow, so the commit isn't
known in the pull request that needs it.

**Ignoring comments and spacing.** Fewer refreshes for tidying. Rejected because it needs a
TypeScript tokenizer, and the refresh is one command that the failure prints.

### Decision 3: how a release reads the record

Resolved inline.

The check has to run in a hosted job on the released commit and on the releaser's machine
against a commit that may not be checked out, and compare four tools with their newest
releases.

#### Chosen: a bash script beside `check-readme-version.sh`, reading releases through `gh`

`scripts/check-window-record.sh <version> [<commit>]` reads the list's hand steps and the
record, from the working tree or, given a commit, with `git show`. A new job,
`window-record`, runs it in `prepare-release.yml` beside `readme-version`, and
`release-preflight.sh` runs it with `RELEASE_VERSION` and `RELEASE_COMMIT`. A table at the
top of the script says, per tool, where its releases are and whether being behind stops
the release or warns, and beside it stands the age limit, 7 days. bunki and Claude Code
stop a release; niwa, koto and shirabe warn. Each of those three ships a minor version every
few days, so stopping on them would ask for a new hand run before most releases, and a run at
most 7 days ago, on tools up to date then, has met a recent version of each.

The newest version of a tool is the highest plain `v<major>.<minor>.<patch>` among its
latest 100 releases that are neither draft nor prerelease. GitHub's own "latest" release
isn't used, since a patch to an older minor can carry that label.

#### Alternatives Considered

**A mode of the Go command.** One parser for the list. Rejected because the preflight and
the release job would then need a Go toolchain, where the scripts beside it need `gh`
and `git`. The script needs only entry ids and `hand:` lines, which `awk` reads.

**A required check in `ci.yml` instead of a release job.** Refusals would show up sooner.
Rejected because a new niwa release would turn every open pull request red.

**Comparing with the versions installed on the releaser's machine.** No network. Rejected
because the promise is about tools people have now, and the hosted job has none
installed.

**No age limit, with every tool stopping a release.** One rule for all five. Rejected
because niwa, koto and shirabe would then ask for a run before most releases, while a bunki
patch on an unchanged Claude Code minor could rest on a record months old.

### Decision 4: how the hand steps run unattended

Resolved inline.

Each hand step needs a real session that works, waits, finishes and answers on cue,
through bunki-core's own routes, started and removed without a person. bunki-core passes
niwa a short list of environment variables that leaves out `NIWA_CALLER_KEY`, so a
session started or removed through bunki's routes isn't recognised as the calling
session's, and niwa refuses to remove it.

#### Chosen: a Go command that dispatches one session itself and drives it through its own bunki-core

`core/tools/handrun` builds bunki-core from the checkout, starts it on a free port with a
new data folder, and calls `niwa dispatch` from the workspace's root with the arguments
bunki uses and the same short list of variables plus `NIWA_CALLER_KEY`. The session is then
in the caller's own subtree, so `niwa stop` and `niwa cleanup` work. It drives what
comes between those through bunki-core's HTTP routes with a small client of its own, but for
the one message niwa carries while bunki-core is stopped.
`fixture.Client` was first meant for that, but it belongs to the tests and would bring
their stand-ins into a command that acts on real sessions. `scripts/hand-run.sh` builds and
starts it, because `go run` reports every failure as exit 1.

What this doesn't show is bunki itself starting or removing a session against real niwa.
Tests against a stand-in niwa hold bunki's side of both.

#### Alternatives Considered

**Pass the key on in bunki-core.** Small, and the run could then start and remove through
bunki. Rejected under D7: it changes shipped code and four tests that pin the list of
variables. It's reported as a finding instead.

**A stand-in `niwa` on the search path that puts the key back.** No shipped change.
Rejected because bunki hands its search path to the worker, so the worker's own niwa calls
would act as the caller.

**A throwaway workspace for each run.** It keeps the run away from real work. Rejected
because niwa lets only a person remove a workspace, and an agent can't remove sessions
under another workspace root.

**A Go test behind an environment variable.** It would reuse the test helpers. Rejected
because `go test ./...` must never be able to start a real Claude.

## Decision Outcome

**Chosen: a Markdown list checked by a Go command, per-test fingerprints, a bash release
check, and a Go command that runs the hand steps.**

`docs/window-list.md` holds every entry. On every pull request the `snapshot` job runs
`go run ./core/tools/windowlist`. It fails when an entry has no proof, an id repeats, a
named test is missing, ambiguous, always skipped or run by no step, or a test's source no
longer matches its fingerprint. The message carries the entry's words and says which of two
things to do. With `-refresh`, the same command rewrites the fingerprints and nothing else.

Before a release, a dispatched agent session runs `scripts/hand-run.sh <version>`. It builds
what it needs, then dispatches one session, takes it through every hand step, removes it,
and writes `docs/window-hand-run.md`: the time, five versions, the commit, a result per
hand step, and whether the session was removed. Only the steps decide whether the run
passes. From bunki-core's first start to its last stop often takes a few minutes, and never more
than 25; the checks and bunki-core's build before it never take more than five. That file
goes in with a pull request.

When the release starts, the preflight and then the `window-record` job run
`scripts/check-window-record.sh`. It refuses when the record is more than 7 days old, when it
was made for an older minor version of bunki or on an older one of Claude Code, when Claude
Code's newest version can't be read, or when a hand step has no result or a failed one
without a waiver for this exact version. It warns when niwa, koto or shirabe has a newer
minor version than the record names, or one that can't be read.

The first release of a minor version needs a record made for it. The source doesn't change
first: `scripts/hand-run.sh <version>` is given the version and runs on the code to be
released, the record is merged, and the release is cut. Its patch releases pass on that
record for as long as it isn't too old.

The four parts meet only in two text files. The list's `hand:` lines say what the run must
cover and what the record must answer, so an entry that gains a hand step stops the next
release until somebody runs it. Splitting Go from bash follows where each runs: the parts
that parse code or drive a session have a Go toolchain, the part that runs at release time
has `gh`. Three choices trade reach for quiet: a fingerprint covers one test and not its
helpers, the record isn't tied to the released commit, and the run starts its session
itself. Each is stated where a reader of the list or the record will meet it.

The version in the record is what the caller of the hand run said it was preparing, and
nothing proves the code it ran on became that release. When the check passes, it prints the
commit the record was made on beside the one being released, so a releaser can compare them.
A difference stops nothing, because the record's own pull request moves `main` past the
commit it names.

## Solution Architecture

### Overview

```
docs/window-list.md ──> core/tools/windowlist ──> ci.yml: snapshot
        │                  reads test source, package.json, ci.yml
        │ hand: lines
        ├──> core/tools/handrun ──writes──> docs/window-hand-run.md
        │      (scripts/hand-run.sh)               │
        └──────────> scripts/check-window-record.sh <── newest releases, through gh
                       run by release-preflight.sh, prepare-release.yml: window-record
```

### The list: `docs/window-list.md`

It opens with what the list is for, how to change an entry, and what the check can't
notice: a behaviour that changed while its test still passes, a new thing nobody listed, a
change in a helper a test calls, a list outside a test that loses rows, a workflow that
starts for fewer changes, a fingerprint refreshed without rewording, and an entry deleted
with its test. An entry looks like this:

```markdown
### hold-a-message

Leave a message for a working session to get when its turn ends, or take it back before
then.

- test: `core/cmd/bunki-core/held_test.go` "TestHeldMessages" 3f2a9c1d04be
- test: `ui/test/held.test.tsx` "withdrawing puts the held text back in the box" 91c07ae2b6d5
- hand: Hold a message while the session works, restart bunki-core, let the turn end. Passes
  when the message is still held after the restart and the session then answers it. Hosted
  tests can't show it: their niwa is a stand-in that decides itself when a session is busy.
```

- An entry is a `###` heading whose text is a kebab-case id, then its wording, then proof
  lines. A `##` heading starts a group or prose; `###` is used for nothing else.
- `- test:` has the file in backticks, the name in double quotes as it appears in source,
  and the fingerprint. The name runs to the last double quote on the line.
- `- hand:` has what is done, what passes, and what hosted tests can't show. An entry has
  one at most, so its result is keyed by the entry's id.
- `- eye:` says why no other proof will do, and that it doesn't block a release. It never
  stands beside `hand:`. Three entries carry it: `get-notified` and `open-from-notification`,
  beside the tests that hold the rule for when a notification is raised and which window a
  click goes to, and `use-the-macos-menu`, which has no test.
- A line starting `- ` with any other word, or a proof line that doesn't parse, is an error.

The entries are the groups and ids below. **Bold** ones carry a hand step.

| Group | Entries |
|---|---|
| Opening the app | open-to-sessions, told-what-to-install, told-to-sign-in, told-why-it-stopped, told-what-quitting-waits-for, reopen-running-app |
| Windows and moving around | choose-workspace, several-windows, move-and-size-window, follow-system-dark-mode, get-around-by-keyboard, use-the-macos-menu, open-links-in-browser |
| The session list | **see-workspace-sessions**, see-who-started-whom, switch-to-flat-list, fold-a-branch, **tell-session-state**, see-what-it-waits-for, spot-a-stuck-session, recognise-by-name-and-age, see-home-summary, told-what-cannot-be-read, stay-on-an-unread-workspace |
| What waits on the person | see-what-waits-on-me, read-a-need-in-full, see-which-need-blocks, get-notified, open-from-notification, sessions-know-i-am-here |
| Reading a conversation | **read-a-conversation**, read-back-to-the-start, read-formatted-messages, show-tool-calls, **follow-workflow-steps**, told-why-nothing-shows, stay-up-to-date, told-when-out-of-date |
| Acting on a session | **send-a-message**, **hold-a-message**, **interrupt-a-session**, told-why-not-sent, keep-unsent-text, remove-a-session, **answer-a-permission-request**, read-what-is-asked, answer-only-on-purpose, **decline-with-a-message**, **answer-in-the-terminal**, **keep-sessions-after-quitting** |
| Starting work | **start-a-session**, **choose-how-it-runs**, keep-a-draft, read-start-warnings, start-in-another-workspace, make-a-workspace, settle-an-unfinished-workspace |

That's 57 entries, 13 of them with a hand step. Walking the window while writing the list
added `use-the-macos-menu` and `settle-an-unfinished-workspace`. An entry is left out only when the
window doesn't do it.

### The check: `core/tools/windowlist`

`go run ./core/tools/windowlist` from the repository root exits 0 when the list holds and 1
with every fault printed. `-refresh` rewrites the 12 digits on each `test:` line whose test
is found and leaves every other byte alone. It still exits 1 for faults a refresh can't
settle. It writes a new file and renames it over the old one.

**Finding a test.** A path is relative, has no `..`, and is under `core/`, `ui/test/` or
`desktop/test/`.

- Go: `go/parser` on the file; the top-level function with that name. Subtests can't be
  named; the whole function is.
- TypeScript and JavaScript: a line that, after indentation, starts `test(` followed by a
  string in double quotes or backticks. The text between the quotes is the name. The test
  ends on that line if it closes there, or else at the first later line that has the same
  indentation and starts with `}` and ends with `);`. A declaration with no such end is an
  error, never a guess.

No match, and more than one, are both errors.

**Whether it runs.**

- Always skipped: `test.skip`, `test.todo`, a `todo` option, or a `t.skip(` at the body's own
  indentation; in Go, a `Skip` call that is a statement of the function itself.
- Skipped on a condition: this passes only when the condition is an environment variable
  that the `ci.yml` step running the test sets, on its `run:` line or in its `env:` block.
  In JavaScript that's a `skip` option of the form `process.env["X"] === undefined`; any
  other `skip` option is refused. In Go it's an `if` in the function's own body, over a
  value read with `os.Getenv`, that calls `Skip`. A skip inside a subtest's function
  isn't counted, since the test around it still runs. One page test needs
  `BUNKI_TASK_LIST_DOC`, which a step sets, but that step's command is piped, so the test
  can't be a proof.
- Run for `ui/test/`: a file directly in the folder, ending `.test.ts` or `.test.tsx`, as
  `ui/scripts/test.mjs` picks them, and `npm test` in `ci.yml`'s `ui` job.
- Run for `desktop/test/`: a file named in the `test` or `test:installed` script of
  `desktop/package.json`, and that script run in the `desktop` job.
- Run for Go: the `go test` lines of the `core` job. `./...` with no `-run` runs every test.
  A test with a conditional skip needs a step that sets its variable, names its package and
  has a `-run` pattern that matches it. That is how the end-to-end tests, which need
  `BUNKI_CORE_BIN`, count as run.
- A job with an `if:` or `continue-on-error` runs nothing for sure, and neither does one that
  needs such a job, directly or through others.

**Its own step.** The check fails unless a step named "Window list" runs it in a job with no
`needs:` and no `if:`, after the checkout and the step that sets up Go. No `shell:` may be set
for it, on the step or as a default, since a shell can be a command that drops the failure. A
pull request that takes the step out doesn't run the check at all, so the check's own tests,
which run in `core`, read the same `ci.yml` and fail there. A change that takes
the step out and also skips the `core` job, itself or through the `page` job it waits for, goes
unnoticed on that pull request, and the list's page says so.

`ci.yml` is read as text: a job is the block from its two-space key to the next. An
unexpected shape is an error that says what was looked for.

**The message for a changed test:**

```
docs/window-list.md:212: hold-a-message: the test it rests on has changed
  what a person can do: Leave a message for a working session to get when its turn ends, or
    take it back before then.
  test: core/cmd/bunki-core/held_test.go "TestHeldMessages"
  If a person can still do exactly that, run:
    go run ./core/tools/windowlist -refresh
  If what they can do has changed, first reword the entry in docs/window-list.md to say what
  a person does now, then run the same command. Commit the list with your change.
```

A refresh prints each entry it touched with its wording, so whoever runs it reads what they
are vouching for.

### The hand run: `scripts/hand-run.sh` and `core/tools/handrun`

`scripts/hand-run.sh <version> [--instance <folder>]` takes the bunki version being prepared,
builds the command into a new private folder and replaces itself with it, so signals and the
exit status reach the caller. Exit 0 is every step passed; 1 a step failed; 2 there's no new
record. It writes `docs/window-hand-run.md` once the steps are over and it has tried to remove
its session, whether the steps passed or failed. When its session can't be removed, the record
and the output say so and name it, and the exit status is still the one the steps give. The
run removes its session with niwa directly, so a refusal says nothing about bunki's own
removal, and nobody should have to keep a list of niwa's texts to tell a harmless refusal from
another.

Exit 2 has four cases, and the earlier record stays as it was: when the tool couldn't
run the steps, after a signal, when the record couldn't be written, and when it can't read
which Claude Code ran the session. The last is always so when the dispatch gave no id, as when
niwa refused it, because a record has to name the Claude Code it was made with.
`scripts/hand-run_test.sh` checks the wrapper's exit statuses and signals with a stand-in
command.

A signal ends the steps, removes the session as any other end does, and exits 2 with no
record written. A record made then would hold a failure for every step not reached and would
replace the last full one, over a run nobody let finish. If the removal fails too, the tool
prints what it prints for any failed removal, and there is still no record: the caller who
sent the signal has the output.

**Before starting anything** it checks that:

- the checkout has no uncommitted change outside `docs/`, so the commit it records is what
  it built;
- niwa, koto and git are on the search path;
- it could remove a session. `NIWA_CALLER_KEY` is set, `CLAUDE_CODE_SESSION_ID` is a
  lower-case UUID, and `niwa authority check --json --session <that id> -C <folder>` exits 0
  with the schema `niwa.authority.check/v1` and `"state": "bound"`: niwa dispatched this
  session into the instance that holds the folder. A person at a terminal is turned away,
  because niwa lets a person remove any session and the run would lose that guard;
- niwa, koto and shirabe each give a released version for the record.

The folder is the checkout's root, or the one `--instance` names. A checkout can be a
worktree in one instance while the session that runs the command was dispatched into another.
niwa then answers `not-dispatched`, never a false `bound`, and the message says to pass
`--instance` with a folder in the session's own instance.

Any of these failing is exit 2 with nothing started. The message says what to put right, and
holds neither the session's id nor what niwa printed. The checks and bunki-core's build have
five minutes together, so a program that hangs there can't hold a run nobody watches. That
limit is apart from the 25 minutes below, which count from bunki-core's first start, before
the dispatch, and hold its last stop too. So the command takes 30 at most. The checks and the build normally take seconds, and only a first build
on a machine takes longer. The wrapper's own build of the command comes before all of that
and has no limit.

**What it starts.** It builds bunki-core without the page and starts it with `--port 0`, a
new data folder of mode 0700 under a short path, `--exit-with-stdin` and `--workspace-root`.
That root isn't the folder above, which is inside an instance. bunki takes the root of a new
session from a row of `niwa workspace list --json`, and the tool reads the same list and
takes the listed root that holds the folder. An instance is inside its workspace's root, so
this finds it whichever instance of the workspace the checkout is in. No listed root holding
the folder is exit 2. The tool then dispatches one session, named
`throwaway_dont_approve_handrun_` and eight random hexadecimal digits, so that whoever meets it
in a list leaves its prompts to the tool, with bunki's own argument list and an environment
document naming that data folder's plugin, so permission requests reach this bunki-core and no other.
niwa's own environment is the list `niwarun.Env` keeps, plus `NIWA_CALLER_KEY`. The name is
printed before the dispatch, and the id with the command that removes it as soon as niwa
gives it. The environment document's path list names no folder twice, since niwa refuses one
that does. The tool passes `--model opus`, the one argument bunki's own start doesn't have.
A test runs bunki's start and the tool's against the stand-in niwa, compares arguments and
environment and allows that one difference by name, so they can't drift apart. What niwa
writes on standard error can carry identifiers, so the tool never records it, and prints it
only for a stop or a cleanup niwa didn't carry out, as "Removal" below says.

**Every niwa command is printed before it first runs,** whole, with its options, whether the
tool runs it or asks its bunki-core to. What the tool runs itself is printed each time.
bunki-core reads niwa's lists by itself whenever it needs them, who started whom in the run's
workspace among them, and those commands are printed once at each of its starts. It also tries
the held `PING1` again by itself, and only the first is printed. Two arguments are left out and
the line says so: the text of the first prompt and the calling session's id. The commands are built in one file, and a
test fails when one is added, or when one has a word such as "force" or "discard" in it. The
record lists them too, each once, with a placeholder for a folder, a session's id or a name.

**The first refusal ends the run.** When niwa refuses the dispatch, a message or a list of
sessions, no other form is tried and no later step runs, and the tool says what niwa's reason
was. That holds for the held message too: once bunki hands it back because niwa refused it, the
run ends there with bunki's reason. Any other failure of the held-message step ends the run too,
because the message may still be waiting: bunki goes on trying one that niwa refuses as busy or
with concurrency, for longer than the step's own minute for a reply. The ordinary removal is still made, unless
what niwa refused was the removal's own command. One refusal is met by the same command again, below, and one constant turns that off.

It never calls `/api/presence`, whose lease would carry the installed app's label, and never
connects to port 7471. Its bunki-core lists the workspace's other sessions too, so one value
in the tool holds the recorded id, and every niwa call and every session route takes its
target from there. A test lists a second session and checks nothing reaches it.

**Making a session act on cue.** The tool writes one script, `hold.sh`, in its folder. Run
with a number, it creates `started-<n>`, waits for `release-<n>`, for its folder to go or for
120 seconds, creates `ended-<n>` and exits. `ended-<n>` tells a command that was cut off from
one that came to its own end: without it, step 9 would pass when the message had only waited
for the command. The first prompt asks the session to run exactly that command when told
`RUN` and a number, and to answer any other message `GOT <message>`. It also says that niwa
can put a line of its own ahead of a message it delivers, and that the line changes nothing
about the answer. The word is there because a bare number could be taken from inside other
text. Running the command needs permission, its effect is a file the tool can see, and the
turn lasts until the tool lets go. A person's own rules can allow a command with no request,
so a `started-<n>` that appears before the tool allowed it ends the steps, says so, and goes
to removal.

The first prompt ends by asking for four things in the first turn: `hold.sh 5`, a question with
two options, the command that goes with the option the person picks, `hold.sh 6` for the first and
`hold.sh 7` for the second, and one more question. A hook on the machine can refuse the question
tool in a turn that a delivered message starts, so no message asks for one, and the two steps
about questions come right after the start. A session whose tool is refused is told not to try
again and to reply `REFUSED`.

bunki holds a question for its card only while a page that draws questions has the conversation
open. So the tool reads the conversation as the page does while `hold.sh 5` waits, and leaves the
question on the card for 20 seconds, read every five, before it answers. bunki closes a question
when the session's status stops saying that it waits, and an answer given at once would hide that.
The second question is for the terminal: `hold.sh 7` is let go only once bunki no longer counts
the conversation as open.

| Step | Entry | What happens | Passes when |
|---|---|---|---|
| 1 | start-a-session, see-workspace-sessions | dispatch with bunki's arguments | bunki lists it under its id and name |
| 2 | answer-a-question | allow `hold.sh 5`, open the conversation, release 5; leave the question on the card, then pick the second option | the question stays on the card, bunki takes the answer, and the session asks for `hold.sh 7` |
| 3 | answer-in-the-terminal | wait until the conversation no longer counts as open, release 7; send nothing | waiting on a question, with the hand-off notice and its attach command; and a later step sent `NEXT` to decline it, which arrived exactly once for each time it was sent |
| 4 | choose-how-it-runs | `GET /api/run-as` | shirabe's skills are offered, read from the real install |
| 5 | tell-session-state, answer-a-permission-request | ask for `hold.sh 1`; then allow | first waiting with a card and no `started-1`; after, the file exists and it reads working |
| 6 | hold-a-message | hold `PING1`; restart bunki-core; release 1 | still held after the restart, then `GOT PING1` |
| 7 | answer-a-permission-request | ask for `hold.sh 2`; deny | no `started-2`, and the turn ends |
| 8 | send-a-message, read-a-conversation | send `PING2` at the person's turn | delivered, and prompt and `GOT PING2` read in order |
| 9 | interrupt-a-session | allow `hold.sh 3`, then interrupt with `PING3` | `GOT PING3`, with 3 never released and no `ended-3` |
| 10 | decline-with-a-message | ask for `hold.sh 4`; decline with `PING4` | card gone, no `started-4`, `GOT PING4` |
| 11 | follow-workflow-steps | at the person's turn, `GET` steps, needs, wait and mode | koto answers each in the shape bunki reads |
| 12 | keep-sessions-after-quitting | stop bunki-core; `niwa retask` with `PONG`; start it again | bunki-core exits 0, and `GOT PONG` shows |

After them the tool removes the session, whatever they gave. That isn't a step: "Removal" below
says what it does and what the record says of it. `remove-a-session` rests on tests alone. Tests
against the stand-in niwa cover bunki's own removal, and that bunki drops a session niwa no longer
lists. No test shows the real niwa removing a session; the entry says so, and the record's `removal`
line says how that went at the last hand run.

Two entries promise less than their names suggest, and their `hand:` lines say so. Step 1 calls
niwa directly, as the session that runs the tool. It shows that niwa's own command still starts
a session on this machine, not that niwa takes it from bunki. The removal calls niwa directly
too, so the run says nothing about bunki starting or removing a session. Messages do go through
bunki, all but `PONG`, and so do its listings. Step 11 shows koto answering for a session with no
workflow.

An entry that two steps cover passes only when both do. A step that fails is recorded with a
fixed sentence for what was missing, and the run goes on where the next step doesn't depend
on it, except after the held message, whose failure ends it; one that couldn't be tried is recorded as failed, naming the step it depended on. A
prompt the session didn't follow is sent once more, and the record says so. That goes for
`RUN` and `PING2`, sent at the person's turn. A held message, an interruption, a
decline and the message niwa carries aren't sent again, since a second one would show
something else than the step is about. Neither question is asked for again. Step 2 says what was
missing: the session's first turn, the question, its place on the card, bunki's yes to the answer,
or the picked option's command. Step 3
fails when the first turn ended with no question open, when its time ran out with neither
a confirmed end nor a question, or when bunki didn't list the session at the last look, and the
record says which. An end first seen at the last look isn't confirmed. However late a question
opens, the next step that sends something declines it first, through bunki with `NEXT`. niwa can answer that a message is delivered before the
session has written it down, and until then the turn before still reads as the last one,
ended. So a turn counts as over without what was asked for only once the conversation holds
one more prompt with that message than before it was sent, and a read made after bunki showed
the session at the person's turn still doesn't hold it. bunki shows a turn that is still going
like one that ended without a closing message, and what was asked for can come between a read
of the conversation and one of the list. A step that waits for the person's turn before it goes
on counts bunki's mark only for a prompt it had already seen before it read the mark. Before
`RUN` is sent once more, its `release-<n>` is removed, so that the command waits again. No card
or reply within a step's limit is a failure, not a skip.

`NEXT` has to arrive once each time it's sent, and more than one question can be declined in a
run. The tool counts it in the prompts of the conversation right before another one is sent, at
the person's turn that follows, and again at one last read right before the session is stopped,
since a second delivery can come late. niwa can put a line ahead of a message, so `NEXT` is looked for inside each prompt, and a prompt
that holds it twice counts as two. These reads ask bunki for up to 500 items, because the 40 the
page asks for can leave out the first turns. More arrivals than sends, or fewer at the last read,
fail step 3, each in its own words, and so does a last read that couldn't be made or that left
out the start of the conversation. The other steps go on.

Once step 3 has seen the question, it passes only when `NEXT` arrived. A `NEXT` that was refused
fails it, and so do a question that closed by itself before `NEXT` was sent and a run that ended
before a step got to send it, each in its own words. A refusal also fails the step that sent it and
ends the run. When step 3 saw no question and none opened later, there's nothing to count.

Several steps pass because something is gone, such as a request, and the look at bunki's list
after the removal wants the session gone. bunki answers even when it couldn't read niwa's list, with a problem and no sessions, so such
a look counts as unread and is taken again. When the last look of a step was one, the step
fails, saying that bunki couldn't read the list or the conversation. After the removal the
record's line on it says so instead.

**Time.** The clock starts at bunki-core's first start. The dispatch and the steps stop at
ten minutes, whatever is running, and at least fifteen are kept for the removal and bunki-core's
last stop: thirteen for the wait described under "Removal", and two for what comes before and
after it. A dispatch still going is told to end twelve seconds before that, so that the time it's
given to end is over by ten minutes too. The removal ends twenty seconds before 25, which
is what bunki-core is given to stop. One still going then is cut off and reported like one
niwa refused, saying it didn't finish in time. That can happen to a cleanup that is only slow:
bunki itself allows one five minutes, and here it can have little more than one when it's the
last try of a wait. The limit stays, because a
run nobody watches has to end; niwa may still have removed the session, so the tool says that
the removal wasn't confirmed and prints the plain cleanup to run again. bunki allows a dispatch ten minutes, and source
readings put a whole run at five to seven, with no wait for the removal in it. On a busy machine niwa's commands
can take two to three times as long, which is why the steps have ten. One real dispatch and removal, timed
before the tool was built, took 58 and 18 seconds. The page tells the agent to run the command in the background, since a tool's own
time limit would kill it before it cleans up.

**Removal.** The session's id is kept from the moment niwa prints it, and only that id is ever
stopped or removed. niwa makes a slug of the name it's given: a hyphen becomes an
underscore, and the slug is cut at 40 characters.
`throwaway_dont_approve_handrun_5b35fb10` has 39 and no hyphen, so it's listed whole, with a
hyphen and the instance's own suffix after it.

With no id, the tool runs neither `niwa stop` nor `niwa cleanup`. A name alone doesn't show
that a session is this run's, so it isn't looked up. The tool says how the name would start in
niwa's list and how to remove the session by its id, and exits 2. A dispatch that is cut short
is told to end with `SIGTERM` and given twelve seconds before it's killed, because niwa takes
back a half-made instance on that signal and allows itself ten. When niwa
refuses the dispatch, the tool prints niwa's reason and says there should be no session. Two reasons don't mean that. `session-unknown` comes after niwa has launched the
session, so the tool says that Claude Code may still be running it where niwa can't stop it,
and that it then has to be ended by hand. `failed` is niwa's word for any other error, before
the launch or after it. After that one, as after a dispatch that was cut short or gave no
readable answer, the tool says a session may be left. A signal that comes before the dispatch
starts no session, so there's none to remove.

On every other way out, `SIGINT`, `SIGTERM` and `SIGHUP` included, the tool
releases every `hold.sh`, runs `niwa stop` and `niwa cleanup` on that one id, closes
bunki-core's input and removes its folder. Before either verb it reads the session back from
niwa and goes on only when the id and the name both match. A list niwa can't give is read
again for ten seconds, because giving up on it leaves the session running; after that the
tool says the list couldn't be read, not that the session isn't in it. An answer with no row
for this workspace, or one whose state isn't `ok`, counts as one niwa can't give, because
niwa then leaves out that workspace's sessions.

Before the stop the tool also withdraws any message its bunki-core still holds for the
session, because bunki-core would send it again and niwa would wake the stopped session for
it. It asks bunki the way the page does and only for a message the tool itself sent. Then it has
to be sure that nothing is left: bunki's list was read and shows no undelivered message for the
session, the tool's or anybody's, and bunki answered every message the tool sent. A send cut
short can still become a held message later. When it isn't sure, it says why, stops its
bunki-core before `niwa stop`, notes that in the record and still removes the session. When it is
sure, the same bunki-core runs on to the end and shows that its list drops the session.

The tool never starts bunki-core again once it has asked for the stop, because a bunki-core that
starts sends what it still holds. When none is running after the removal, nothing can show that
bunki's list drops the session, and the tool and the record's line say so. A message still held then is removed with the run's folder.

A program of this machine's own setup that starts with every session can still be using
the instance when the cleanup runs, and niwa then refuses. The workspace's own check before a
removal, which asks koto whether anything still needs the session, can also keep it for a while,
and niwa then refuses as well. The tool waits for those two reasons, alone or together, and no
other: `niwa stop` succeeded, every reason niwa gives is one of the two, and the id and name have
matched again. It goes by niwa's reason words, `instance-in-use` for the program and
`removal-gate` for the check, and never by niwa's texts, which would be a list somebody has to
keep. niwa also says `removal-gate` for an open question or an unfinished run, which won't pass by
itself. The whole wait is then spent for nothing, and that's accepted. Each try has niwa and the
check look afresh, so nothing is removed that niwa would refuse. The tool runs the same plain
`niwa cleanup` about every ten seconds, for at most 13 minutes, since such a program can run for
several. The wait also ends a minute before the removal does, which leaves
room for a last cleanup, up to 20 seconds so far, and for the looks that follow it, which share
30: 50 of the 60 seconds. The first cleanup is tried whatever the time. The run's limit is made
from the wait, so the wait is whole when it begins by 10:40 on the run's clock, which leaves 40
seconds for the stop after steps that took all ten minutes. One constant, `repeatCleanup`, turns this off, and the removal then ends
at that refusal as at any other. The limit is read again after the list, so a list niwa was slow
to give adds no try after it. It ends no process and adds no option. The record says when it had
to wait, and for which. Any other reason, one beside it, or an answer the tool doesn't recognise stops it at once.

niwa's answer that it removed the session isn't taken as proof. The tool reads
`niwa sessions --json` once more, where no row may hold the id, under any name, and looks for the
folder niwa named when it started the session, which has to be gone. niwa answers only after it
has deleted the folder and then the record its list is made from, so neither look waits for one
that lags; only a list that can't be read is read again, for ten seconds. An id still listed, a
folder still there, a list that couldn't be read, a folder that couldn't be looked up and a path
that was missing or relative each have words of their own. With any of them the session is
recorded as not removed: the tool says what it saw, that the session may still be there and the
plain cleanup to run. After both looks bunki's list has to drop the session, in what is
left of the 30 seconds.

When niwa refuses for good, or the time for the wait runs out, the tool prints the id, what niwa
says is in the way and the plain `niwa cleanup -- <id>`. It says the removal
wasn't confirmed, not that the session is still there, because niwa may have removed it and
been cut off before it answered. In its own words it never names
niwa's option that discards unpushed work, or advises ending a process
by hand. Tests against the stand-in niwa cover a refusal that clears, one that doesn't, a
different refusal, and niwa's own form of the name.

A cleanup can also begin and not finish, as when a command the workspace runs at the end of a
removal fails. niwa's reason is then `cleanup-incomplete`, and there's no second try. The tool
prints that niwa removed the session's folder but couldn't finish
the removal only when the tool looked for the folder niwa had named and it wasn't there.
Otherwise it says that niwa couldn't finish removing the session.

What went wrong is known only to niwa, so for a stop or a cleanup it didn't carry out, the tool
prints niwa's own error text and what its answer says beyond the reason. Each line says that the
words are niwa's, since they can hold the option and the advice above. The error text isn't
searched for programs, so it may name one that is in the way with its first argument; only the
programs the answer lists are named without theirs. The text is limited in
length, its control characters are made harmless and the caller's key is replaced. None of it
goes into the record, which has niwa's reason words alone, and no other command's error text is printed.

**Versions.** niwa's and koto's come from their `version` commands, shirabe's from
the installed-plugins record, which the tool opens at `skills.RecordPath` and parses itself.
It takes the install bunki itself takes its skills from: a user-scope one ahead of the rest,
and then the highest version. A test gives both the same records and compares them. When
that one is a development build the run is refused, even with a released one beside it, since
the released one isn't what bunki would offer. Claude Code's comes from the `version` field
in the session's own conversation record, so the version recorded is the one that ran. A
version that can't be read, or isn't in a strict form, is exit 2.

### The record: `docs/window-hand-run.md`

One file, replaced by each run; git history keeps the rest.

```markdown
# Window hand run

Written by scripts/hand-run.sh. Only a `waived` block is added by hand.

- date: 2027-01-12T09:30:00Z
- bunki: 0.12.0
- bunki commit: 0123456789abcdef0123456789abcdef01234567
- niwa: 0.69.0
- koto: 0.61.0
- shirabe: 0.78.0
- claude code: 2.1.358
- removal: not removed, session throwaway_dont_approve_handrun_5b35fb10 (removal-gate, instance-in-use)

## Commands

Each niwa command the run gave, or asked its bunki-core to run, once. What names a folder, a session or a text of its own has a placeholder.

- `niwa --version`
- `niwa stop --json -- <session id>`

## Results

- hold-a-message: pass
- interrupt-a-session: fail (no reply to PING3 within 60 seconds)
  - waived for bunki: 0.12.0
  - fails: an interrupt is delivered but the session doesn't answer it
  - means: a person has to send the message again
  - waived by: <who>
  - waived on: 2027-01-13
```

`date` is the UTC time the record was written, to the second: after the steps and the removal,
so up to about 15 minutes after the last step. The release check counts the record's age from
it, so it reads no other form there. `waived on` is a day. The commands are there for a person
to read; the check only refuses a record without any, or with a line that isn't one or has a
path or a session's id in it. It can't tell a session's name, or a folder written without a
slash, from other words.

`removal` stands apart from the results and has one of three forms:

- `removed`;
- `removed (<sentence>)`, when bunki's list still held the session or couldn't be looked at;
- `not removed, session <name> (<why>)`, with the name the tool gave the session. The reason is
  niwa's reason words, each in the form the tool checks and with commas between them. When niwa
  gave none, it's a fixed sentence of the tool's: the time was over, an answer or a list couldn't
  be read, or niwa answered that it removed the session and its list or the folder still shows it.

niwa's own text can name folders and programs of the machine, and the record is public, so that
text is only printed.

### The release check: `scripts/check-window-record.sh`

Usage: `check-window-record.sh <version> [<commit>]`. Exit 0 the release may go on, 1 it's
refused with every reason printed, 2 usage or a missing program. At its top:

```bash
# What stops a release, in one place. Each line: the tool as the record names
# it | where its releases are | stop or warn when the record is behind, or when
# the tool's latest version can't be read.
policy='
niwa|tsukumogami/niwa|warn
koto|tsukumogami/koto|warn
shirabe|tsukumogami/shirabe|warn
claude code|anthropics/claude-code|stop
bunki||stop
'
# Days after which a record is too old. 0 turns the limit off.
max_age_days=7
```

- For bunki the needed version is `<version>`. For the rest it's read with
  `gh api 'repos/<repo>/releases?per_page=100'`.
- Behind means the record's major and minor, compared as numbers, are lower than the
  needed ones. A lower patch passes, and so does a newer version. A prerelease `<version>`
  is compared by its major and minor.
- A newest version that can't be read is handled as its row says: a refusal for Claude Code,
  and for niwa, koto and shirabe a warning that it couldn't be read, so nobody takes the
  record's version for the newest.
- A record is too old when its time lies more than 7 days before now, to the second: one
  exactly 7 days old passes. `date` gives the time now and `awk` turns both times into
  seconds, since GNU's and macOS's `date` read a time in different ways. The caller can't set
  the time now. A record dated more than five minutes ahead is a refusal, because it would
  pass for longer than 7 days; five minutes allows for two clocks that differ.
- A pass prints the commit the record was made on and the one being released: the commit
  given, or the work tree's `HEAD`.
- A missing file, a key that is missing, repeated or not in its form, or a result for an id
  the list doesn't give a hand step, is a refusal. So is a hand step with no result.
- `removal` is a key like the others. A session that wasn't removed is no refusal. A
  pass prints what the line says unless that's a plain `removed`, and so names a session that's left.
- A failed result needs all five waiver lines, and `waived for bunki` must equal `<version>`
  exactly. A waiver for another version is named as such.
- Values from the record are matched against strict forms and printed with `%q`. None is
  run or used as a pattern.

A warning and a refusal read like this:

```
check-window-record: warning: niwa: the hand part was done on 0.69.0 and 0.70.0 is out
check-window-record: claude code: the hand part was done on 2.1.358 and 2.2.0 is out. Have an
agent session run scripts/hand-run.sh 0.12.0 with claude code 2.2.0 installed, and merge the
record.
```

### Where they run

`ci.yml`, in `snapshot`, right after Go is set up:

```yaml
      # Every entry of docs/window-list.md names a check that exists, runs in
      # this workflow and hasn't changed since the entry was last read against
      # it. It's here and not in core because this job waits for no other, so
      # it still runs when the job holding the listed tests is skipped.
      - name: Window list
        run: go run ./core/tools/windowlist
```

The `skeleton` job's list of files that must be present gains each new document and script in
the change that adds it. `CLAUDE.md`'s command list, which mirrors these steps, gains the same
line.

`prepare-release.yml` gains two jobs. The first, `commit`, settles which commit the run is
about: the `commit` input, or else the tip of `ref`, read once. It gives out a full sha or
fails, since `release` would take an empty one for the tip, and it refuses a `tag` that isn't
`v` and the version. The README's check, the record's check and `release` all take the commit
from it, so a merge while they run can't put an unchecked commit under the tag. The second
checks the record:

```yaml
  # What hosted tests can't show was tried by hand in the last 7 days: the
  # record in docs/window-hand-run.md covers this minor version of bunki and
  # Claude Code's newest one. A newer niwa, koto or shirabe is a warning.
  window-record:
    needs: commit
    runs-on: ubuntu-latest
    timeout-minutes: 5
    permissions:
      contents: read
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          ref: ${{ needs.commit.outputs.sha }}
          persist-credentials: false

      - name: The window's hand part is current
        env:
          VERSION: ${{ inputs.version }}
          GH_TOKEN: ${{ github.token }}
        run: bash scripts/check-window-record.sh "$VERSION"

  release:
    needs: [commit, readme-version, window-record]
```

`release-required-checks.yml` runs both scripts' tests, and a test of the commit job's
script, and gains `docs/window-list.md` and `docs/window-hand-run.md` in its paths. The tests
write records of their own, so a record a pull request changes is checked only when a release
is cut. `release-preflight.sh` calls the script first when
`RELEASE_VERSION` is set and prints a note when it isn't. With no `RELEASE_COMMIT`, or an
empty one, it gives the script the sha of `HEAD`, as a release of the branch's tip does. It
always gives a commit, because without one the script reads the work tree, where a record
nobody has committed would pass. A `RELEASE_COMMIT` the clone doesn't have is a refusal that
says to fetch.

### The rule and the pages

`CLAUDE.md` gains a short paragraph under "Rules for every change": a change to what a
person can do in the window edits its entry in the same pull request, a new thing gets an
entry, and an entry is retired by deleting it in the pull request that takes the behaviour
away, whose description says why. CI limits that file's size, so what the release does with
the record is told in `docs/notes/releases.md`, and nothing longer than the rule and the
check's command goes in `CLAUDE.md`.
`.claude/shirabe-extensions/release.md` gains the hand part under "Before a release": the
command, who runs it (an agent session, not the owner), what its exit statuses mean, that the
record is merged within the 7 days, the waiver's form, and that a failed step blocks a
release unless the owner waives it. `docs/walks/WALK-terminal-sessions.md`
keeps its record and says at its top that the command now covers its steps.

## Implementation Approach

One pull request, since the list, its check and the release check are only useful together.
The order puts the workflow lines early, so they can be read before the rest is ready.

### Phase 1: the check and the workflow lines

`core/tools/windowlist` with its tests, a first `docs/window-list.md` holding its opening
text and one group, the `ci.yml` step, `scripts/check-window-record.sh` with its test, the
`window-record` job, `CLAUDE.md`'s command line, the job's note in
`docs/notes/releases.md`, and the changes to `release-required-checks.yml`. A release started
from this branch would be refused, since there's no record yet, and nothing releases from a
branch.

### Phase 2: the whole list

Walk the window and `ui/src`, write every entry from what the window does, name its tests,
and refresh. Defects found are reported, not fixed.

### Phase 3: the hand run

`core/tools/handrun` and `scripts/hand-run.sh`, tested against the stand-in niwa.

### Phase 4: the rule

What stops a release and what warns, in the check's table with its age limit, `CLAUDE.md`'s
rule, `docs/notes/releases.md`, the release page, the walk page, and the preflight's call.

### Phase 5: the first record

A dispatched agent session runs the command on the newest versions and commits the record.
Last, because it proves the command and names a commit whose code is final.

## Security Considerations

**Running text from files.** The list, the record and the version are text a pull request can
change, read in jobs that hold a token. The Go check opens only paths under three test
folders, after refusing `..` and absolute paths, and never runs what it reads. The release
script matches each value against a strict form before comparing it and prints it quoted. A
commit has to be 7 to 40 hexadecimal digits before it reaches `git show`, so it can't be read
as an option. The workflow passes the version through the environment, never into the
script's text.

**Tokens.** `window-record` gets `contents: read` and `github.token`, used only to read
public releases. It never sees `RELEASE_PAT`, which only the `release` job is given. Both
new workflow pieces use the action pin the file already has.

**What the hand run is allowed to do.** It starts a real Claude Code session with the
caller's access, in the `default` permission mode, where a command asks first unless the
person's own rules allow it. If one runs unasked, the run ends. The tool allows a request
only when it's its own session's, for the shell tool, unshortened, and its command is exactly
the `hold.sh` command asked for. bunki shows every field of a call, so the rest of the text
is accounted for as well: beside the command there may be a one-line description, a time
limit and a word that it runs in the foreground, which a session adds by itself and which
change nothing the command does. A call that would run in the background or outside the
sandbox, or that has any other field, is denied like one for another command, and recorded
as a failure. The session gets
the short list of variables bunki gives it, not the caller's whole environment. The first
prompt is fixed text. The credential for its bunki-core stays in memory, the data folder is
readable only by its user, and the port is on 127.0.0.1.

**Removing sessions.** Removing the wrong one would destroy someone's work. The tool acts on
one id, the one its own dispatch returned, and without it stops and removes nothing. It reads the session back and checks both before acting. niwa's own rule is a second
guard: an agent caller can't stop or remove a session outside those it dispatched, which is
why only an agent session may run this. The one-id rule covers messages, interrupts and
answers too. `niwa cleanup` refuses unpushed work, and the tool never overrides that or prints
how. As with any dispatch, niwa first clears away sessions that already finished.

**What gets published.** The record goes into a public repository. It holds versions, a
commit, the niwa commands with placeholders, entry ids and results. A failure's text is written by the tool from fixed sentences
and never quotes the conversation, a path, a workspace or a session's name. Only the line on the
removal has a name, the one the tool made up for its own session, and niwa's reason words, taken
only as lower-case letters, digits and hyphens. A waiver is
written by a person, who knows it's public.

**What's left.** The release list comes from GitHub, so whoever can publish a release of
Claude Code can make bunki's release wait. A release withdrawn or marked as a prerelease by
mistake lets a record on an older version through, until it's 7 days old. A run killed
outright can't clean up; the name and id it printed first say what to remove. Nothing checks
who wrote a waiver or a record; review does, as for any file. Guarding against somebody who
means to get past the check is out of scope.

## Consequences

### Positive

- A contributor can look up what the window must keep doing, in one file, and learns from
  their own pull request when they touch it.
- A listed test that is renamed, dropped from a file list or skipped fails at once.
- Trying bunki on recent tools becomes one command an agent session runs, and a dispatched
  release can't go out unless that was done in the 7 days before it.
- Changing what stops a release is one word in one table, or one number beside it.

### Negative

- Any edit inside a listed test needs a refresh, and a merge between two pull requests can
  leave `main` with a stale fingerprint that neither had.
- A release more than 7 days after the last hand run needs a new one, whether or not a tool
  has moved.
- A release can go out untried on the newest niwa, koto or shirabe, and on a newer patch of
  Claude Code, with a warning for the first only. The hand run uses what's installed and
  doesn't compare it with the newest, so the release page says to have the tools up to date
  first.
- The hand run depends on a model following a prompt, and on Claude Code and niwa behaviour
  that isn't documented.
- bunki's own start and removal against real niwa stay unproven.
- A release can go out while a session of the hand run's is still there. The record and the
  check name it, and a person removes it.
- The line-based reading of TypeScript rests on the repository's formatting.

### Mitigations

- The failure gives the one command, and the stale fingerprint turns `snapshot` red on `main`,
  which a release needs green, so it can't slip into one.
- A hand run takes minutes and no person, and the warning names both versions, so a releaser
  who wants the newest niwa, koto or shirabe tried can ask for a run first.
- One retry per prompt, fixed limits, and a record that says what was seen. A waiver lets an
  urgent release out.
- The list says which steps go through niwa directly.
- A test whose end can't be found is an error, never a wrong fingerprint.
