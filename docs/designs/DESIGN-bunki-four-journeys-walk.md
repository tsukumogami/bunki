---
schema: design/v1
status: Planned
problem: |
  The first version's last check is a person walking four journeys in the
  installed app on macOS and Ubuntu 24.04, and it has to be ready to run the
  day the last piece is confirmed. That needs a written walk two different
  reviewers can follow to the same results, a record they fill in the same
  shape, and checks an agent can run on Ubuntu without a person, against an
  app whose packaged runtime turns off most ways an agent could watch it.
decision: |
  A committed guide, docs/walk/four-journeys.md, holds 22 numbered steps from
  six precondition gates to a posted record, each with what's recorded, its
  pass value and the piece a failure points to, plus fixed inputs (a
  shirabe:scope skill task answered Bail, one four-part plain prompt, the
  public .github repository) and a record template with a four-value
  verdict. On Ubuntu an agent walks the .deb: one launcher start judged from
  a window capture, then a systemd-run --user launch with a loopback
  debugging port, driven by short Node scripts, every pass read from koto's,
  the harness's and niwa's own records by scripts in walk/ubuntu/. The owner
  walks the macOS zip from an issue.
rationale: |
  Nothing in bunki may change for the walk, so the agent uses the one way in
  the shipped runtime still honours, and the inputs are chosen so every pass
  is a record value two reviewers read the same way. The guide outlives the
  PLAN and stays beside the install guides it depends on. The alternatives
  either read page text from images, passed the agent's environment to the
  app, or spent the one allowed argument on less access. The cost is a
  debugging port open for the walk, bounded by a loopback check, one login
  user and an abort trap.
upstream: docs/prds/PRD-bunki-four-journeys-walk.md
decision_provenance: inline-resolved
---

# DESIGN: bunki four journeys walk

## Status

Planned

## Context and Problem Statement

The walk judges four clauses. On each system the reviewer installs the
package by its written steps, opens bunki from the launcher, makes a
workspace and starts a task in it as a shirabe skill and sees its step
(Clause A); denies one permission request and allows the next, the allowed
action needing their git or GitHub credentials (Clause B); replies at a
turn's end, messages the task while it works, and follows one
toolkit-question notice out and back (Clause C); and lists every point they
had to leave the app, which must hold only that hand-off (Clause D). bunki
raises no desktop notifications, and every task it starts is dispatched
interactive; the walk checks both.

Nothing here changes bunki itself. What has to be built is a procedure, a
record template and a set of checks, and the technical problem sits in four
places.

**Driving the installed app.** On Ubuntu an agent is the reviewer, and the
installed app is built to keep agents out. Its fuses turn off
`ELECTRON_RUN_AS_NODE`, `NODE_OPTIONS` and the `--inspect` arguments, its
window stays on bunki-core's origin, and its launcher entry,
`Exec=/opt/bunki/bunki %U`, passes nothing else. The installed-app test in
`desktop/test/installed.test.mjs` already gets in the one way left: it
starts the app with `--remote-debugging-port=0` and drives the window over
the DevTools protocol. A launch from the launcher's own entry can't carry
that argument, so the PRD asks for one launch from the launcher (R3,
recorded as whether the task list shows within 30 seconds of the click) and
then a launch with the launcher's environment plus one argument that lets
the agent read and drive the page, named in the walk.

**Reading what happened from records, not from the page.** Most pass
conditions read a record bunki doesn't own. The step line's times are
checked against koto's own record of the session's step transitions, within
60 seconds (R5). The reply, the interrupt and the permission answers are
checked in the harness's transcript of the task (R6, R7, R8): the reply text
arriving as a new turn and a named result after it, the turn stopping and
the message arriving, deny then allow once. Each task's dispatch mode is
read from niwa's record of the dispatch, which must say interactive, set by
the dispatch (R11). No desktop notification from bunki is checked on the
session bus across every launch, and no bunki process may remain five
seconds after any close (R11, R12). Each of these is a read an agent can
script.

**The machine the walk runs on.** Research on the owner's Ubuntu machine
found three settings outside bunki that would fail a step for the wrong
reason: niwa's own configuration starts every dispatched task in a mode that
raises no permission request; a workspace niwa makes may not load the
person's shirabe plugins, which are installed only at local scope; and
tasks get git and GitHub credentials from the harness's background service,
which was started from a terminal. The PRD makes each a precondition gate
that stops the walk with verdict stopped (R1), checked before the install
except the permission mode, and forbids the reviewer from changing the
owner's settings to pass one without agreement. The permission mode is
bunki's to set: the permission card makes bunki pass its own mode when it
dispatches, so gate 4 reads the mode the walk's first task was dispatched
with, at step 11, and niwa's default no longer decides it. Installing
shirabe at user scope is a preparation step the guide gives, before the
gates.

**Repeatable inputs.** Two reviewers must reach the same results apart from
times and identifiers (R19), so the skill, the prompts, the reply, the
message, the answer and the repository are fixed in the walk. The walk runs
exactly two tasks in the workspace it makes (R17): a skill task, whose
workflow passes at least three steps before it first waits on the person and
changes nothing outside the workspace (R5, R6), and a plain task whose one
prompt asks, in order, for a file write the reviewer denies, a read-only
action needing GitHub credentials the reviewer allows, a turn long enough to
interrupt, and a question through the task's question tool that raises the
hand-off notice (R7, R8, R9).

The walk also has to survive pieces landing late. The whole plain task
waits on the permission card, since it can't pass its first request without
it, and the step part of the skill task waits on the step line (R15). A
re-walk reruns whole tasks on the same install and workspace and adds its
lines to the same record. The record's shape is fixed (R13): build and
route, preconditions, install prompts, one line per step with pass, fail,
waiting on a piece or blocked, the leaving list, the verdict (stopped, fail,
incomplete or pass, R14) and the time taken (R21), with no credential and no
private repository named. On Ubuntu an agent walks it on the owner's machine,
asking only for the sudo password; on macOS the owner walks it from an issue
filed when it's ready, and each record is posted on its system's walk issue
(R16).

## Decision Drivers

- **No change to bunki.** The walk judges the pieces; it can't patch them to
  be walkable. Anything the agent needs has to work against the package as
  shipped, fuses included.
- **One person's step on Ubuntu.** The owner types the sudo password for the
  install line and nothing else (R2). Every other Ubuntu step, check and
  record read runs unattended.
- **Reads are read-only.** Checks read records and process lists; they don't
  edit the harness's, koto's or niwa's files, and they never print a settings
  or credentials file whole (R13's no-credential rule).
- **The launcher's environment is what's judged.** Any launch the agent
  drives has to start bunki the way the launcher does, with the same
  environment, so the toolkit search the package piece built is the one
  walked.
- **Same results from two reviewers** (R19): fixed inputs, pass values stated
  as values, and a record template both fill.
- **Walkable early** (R15): steps that wait on the card or the step line can
  be skipped and walked later without redoing the rest.
- **An hour, install included** (R21).
- **Public repository.** The walk, its scripts and its records name no
  private repository and quote no credential.
- **Maintained beside what it reads.** The procedure names file names,
  versions and record formats that move; it lives where a change to them is
  seen.

## Considered Options

### Decision 1: How the Ubuntu agent drives and observes the installed app

Delegated to /decision.

After the one launcher start the PRD requires, the agent has to read the
page's text (most steps record it) and click and type in it, against a
package whose fuses turn off Node mode, `NODE_OPTIONS` and `--inspect`. The
launch it drives has to carry the launcher's environment, and only one copy
of bunki can run.

Key assumptions:
- `--remote-debugging-port=0` works on the installed, fused package as it does
  in `desktop/test/installed.test.mjs`. If it doesn't, the walk falls back to
  `xdotool` and `xwd` on X11 and marks text readings as transcribed.
- `-p KillMode=process` leaves task processes running when bunki exits, as
  GNOME's app scope does; the close check records the first task's process
  group to catch it if not.
- The host is a one-login-user machine with no containers on the host
  network; gate 1 checks the login users, and on a shared machine the agent
  doesn't walk.

#### Chosen: A systemd user unit with a debugging port, driven by short Node scripts

The agent starts bunki with
`systemd-run --user --unit=bunki-walk-<n> --collect -p KillMode=process /opt/bunki/bunki --remote-debugging-port=0`.
The user manager's environment is the one GNOME's launcher gives an app, so
PATH and the toolkit search are the launcher's and none of the agent's own
variables reach bunki. The port is chosen by the system and read from
`~/.config/bunki/DevToolsActivePort`, which the walk deletes before the
launch and after the close because Electron never does. Each step is one
short Node 22 script using the built-in WebSocket over the DevTools
protocol: read the page text, click a named control, type into a named
field. A failed script costs a retry, not the launch. The installed entry's
Exec line (`/opt/bunki/bunki %U`) is recorded beside the driven command, so
the record shows the single argument that differs. The cost is a local
debugging port with no credential for the length of the driven launch; the
Security Considerations bound it.

#### Alternatives Considered

**A debugging pipe with a long-lived broker** (`--remote-debugging-pipe`):
rejected for this host. It removes exposure to other local users, but needs a
broker of about 200 lines the walk would own and no test covers, and Electron
quits when the pipe closes, so a dead driver ends the launch mid-walk.

**A temporary copy of the launcher entry with the argument, run by
`gtk-launch`**: rejected. `gtk-launch` passes the agent's environment,
tokens included, and the copy shows in the owner's app grid. Wrapped in
`systemd-run` it's the chosen route with an extra layer.

**The launcher launch only, driven with `xdotool` and read from `xwd`
screenshots**: rejected as the main route. With no OCR on the host, page text
would be read from images, risking false fails against koto's and the
harness's records, and the owner couldn't use the desktop meanwhile. It's
kept for the 30-second check on the launcher start and as the fallback.

**The accessibility tree over AT-SPI**: rejected. Without an argument the
tree holds only the window frame; exposing the page needs
`--force-renderer-accessibility`, which spends the one allowed argument on
less than the debugging protocol gives, or a change to the owner's desktop
setting.

### Decision 2: Where the walk lives and in what form

Resolved inline.

The procedure names file names, versions, record formats and toolkit
minimums that move with the install guides. It must outlive the PLAN, which
is removed once executed, and two reviewers must follow the same copy.

Key assumptions:
- Each walk issue links the guide at a commit, so a later edit can't change
  a walk in flight.

#### Chosen: A committed walk guide plus checked-in Ubuntu scripts

`docs/walk/four-journeys.md` holds the numbered steps, each step's action,
what's recorded and its pass value, the fixed inputs, the record template
and the verdict rule. The Ubuntu agent checks are scripts under
`walk/ubuntu/`: shell for the reads, one Node script for the DevTools
driver, shellchecked in CI with the packaging scripts. bunki's CLAUDE.md
lists the guide with the install guides it must change with.

#### Alternatives Considered

**Steps only in the PLAN**: rejected; the PLAN is removed when it's executed,
and the walk has to outlive it for re-walks.
**Steps only in each walk issue**: rejected; the Ubuntu and macOS copies drift
apart and nothing checks them.
**Steps in this design**: rejected; a reviewer needs a procedure without the
reasoning around it.

### Decision 3: The walk's fixed inputs

Resolved inline.

Two reviewers must reach the same results (R19), so every input is fixed.
The skill task needs a shirabe skill run by koto that passes at least three
steps before it first waits and changes nothing outside the workspace; the
plain task needs one prompt that raises, in order, a request to deny, a
credentialed request to allow, a turn long enough to interrupt, and a
question that raises the hand-off notice.

Key assumptions:
- A rehearsal on the host confirms that `/shirabe:scope` on a fresh topic, in
  a dispatched interactive task, ends its first turn at the chain proposal as
  a plain turn end and that its branch check doesn't stop it on a fresh
  clone. If not, the rehearsal fixes the topic and words, not the choice.

#### Chosen: scope then Bail; one four-part plain prompt; the public `.github` repository

The workspace is `walk-<yyyymmdd-hhmm>`, cloning only
`https://github.com/tsukumogami/.github.git`. The skill task runs
`shirabe:scope` with the topic `walk-check-<yyyymmdd-hhmm>`: koto records
`intake`, the setup states and `discovery` before the turn ends at
`Proceed / Adjust / Bail?`. The reply is `Bail`, and its named result is
koto's record of that session reaching `done_cancelled`. The plain task's
prompt, the message and the answer are given word for word in the
Solution Architecture. The credentialed action is
`git ls-remote git@github.com:tsukumogami/.github.git HEAD`: it needs the
person's SSH key, reads only, and publishes nothing.

#### Alternatives Considered

**A skill that asks with the question tool before any turn end**: rejected;
it would raise the hand-off in the skill task, which must stay walkable
before the card lands.
**`gh api user` as the credentialed action**: rejected; from the background
service it also needs the desktop keyring over D-Bus, a second machine
dependency for the same proof.
**Several prompts for the plain task**: rejected; more turns to time, same
evidence.

### Decision 4: Which build and install route each walk uses

Resolved inline.

The clauses ask for the package installed by its written steps, and the two
records must be comparable. The owner decided the Ubuntu walk asks for one
sudo password.

Key assumptions:
- CI keeps packages 14 days; a walk on a CI build starts inside that window or
  the build is run again.

#### Chosen: The deb and the zip, from one build, left installed

Ubuntu walks the `.deb` by `docs/install/ubuntu.md` (one `sudo apt install`
line); macOS walks the zip for the Mac's chip by `docs/install/macos.md`.
Both use the same build: bunki 0.1.0, the release cut once every piece has
merged; a rehearsal before it uses the CI tarball of a merged `main`
commit. bunki stays installed afterwards, since `apt purge` would be a
second sudo password.

#### Alternatives Considered

**`install.sh`'s per-user route**: rejected; on Ubuntu 23.10 and later it
depends on the sandbox route an open issue still tracks.
**A build per system from different commits**: rejected; the records
wouldn't compare.
**Uninstalling at the end**: rejected; a second sudo prompt.

## Decision Outcome

The walk is a committed guide, `docs/walk/four-journeys.md`, that a reviewer
follows from the precondition gates to a posted record, with a fixed set of
inputs so two reviewers reach the same results. On Ubuntu an agent follows it
against the `.deb`: it opens bunki once from the GNOME launcher and judges
that start from a screen capture, then walks every other step in a
`systemd-run --user` launch with a debugging port, reading and driving the
page with short Node scripts and judging each pass from koto's, the
harness's and niwa's own records through the scripts in `walk/ubuntu/`. On
macOS the owner follows the same numbered steps against the zip, reading
what the agent's scripts read from the window and from the same commands
where the guide gives them. Both walk the same build and leave it
installed.

The decisions fit together around one constraint: nothing in bunki changes
for the walk. The driven launch uses the one argument the shipped runtime
still honours; the inputs were picked so each pass condition is a record an
agent can read; and the precondition gates catch the owner's own settings
before they're mistaken for bunki failures. The permission mode is read
from what bunki passes on dispatch rather than from niwa's default, and
shirabe's user-scope install is a stated preparation step, so neither
setting on the owner's machine decides the walk.

## Solution Architecture

### Overview

Three parts: the guide, the Ubuntu scripts, and the two walk issues the
records are posted on. The guide is the only thing a reviewer must read. The
scripts are how the agent performs the guide's reads on Ubuntu; the owner
does the same reads by hand on macOS.

### Components

- `docs/walk/four-journeys.md`: preconditions, numbered steps, fixed inputs,
  the record template, the verdict rule, the step-to-piece table and the
  re-walk rule.
- `walk/ubuntu/preconditions.sh`: the six gates, printing one
  `name value pass|fail` line each, except gate 4, which prints
  `permission-mode - pending` and is filled in at step 11.
- `walk/ubuntu/launch.sh`: `launcher` (opens bunki through the GNOME
  launcher with `xdotool`, after checking the launcher has focus, and at 30
  seconds captures only bunki's window as PNG into the walk's private folder,
  `$XDG_RUNTIME_DIR/bunki-walk`, mode 0700, never posted),
  `driven [app]` (the systemd unit above, waiting for `DevToolsActivePort`;
  `app` is the executable it starts, `/opt/bunki/bunki` by default, and a
  rehearsal passes the unpacked tarball's `bunki-launcher`),
  `close` (sends the window manager's close request to bunki's window, as its
  close button does, waits five seconds, checks processes and that nothing
  listens on the port, removes the port file, and leaves the private folder,
  whose captures and watch log later steps still need) and `clean` (deletes
  the private folder, at step 20 or a rehearsal's end). Before acting,
  `driven` checks that the port listens on 127.0.0.1 only.
- `walk/ubuntu/page.mjs`: `text`, `click <label>`, `type <field> <text>`,
  `wait <text> <seconds>` over the DevTools protocol; refuses if another
  client is attached; never prints a target URL, since it holds bunki-core's
  start code.
- `walk/ubuntu/records.sh`: `steps <session>` (koto's step transitions with
  times, from `koto session workflows --harness-session <id> --json`),
  `turns <task>` (the user turns and permission decisions in the task's
  transcript under the harness's `projects/` folder, by named fields only),
  `mode <task>` (the dispatch mode and who set it, from
  `niwa sessions <id> --json`), `entry` (the installed launcher entry and its
  Exec line), `sandbox` (each bunki process's arguments, checked for
  `--no-sandbox`, and each renderer's seccomp mode and namespace from `/proc`)
  and `notify start|stop` (a `dbus-monitor` watch on
  `org.freedesktop.Notifications`, kept in the walk's private folder).
- `walk/ubuntu/scrub.sh`: checks a filled record before posting: no home
  path, user name, session or process id beyond what the template asks for,
  nothing shaped like a token or key, and no name from the organisation's
  private repository list, fetched at run time and never written down.
- An abort trap in every script that starts something: on any stop it stops
  the walk's systemd unit, the notification watch and any open DevTools
  connection, deletes the port file, and deletes the walk's private folder
  of captures and watch logs.
- The Ubuntu and macOS walk issues: each holds a link to the guide at a
  commit and gets its system's record as a comment.

### The walk

The clauses map to steps: Clause A to steps 7 to 11, Clause B to steps 13
and 14, Clause C to steps 12, 15 and 16, Clause D to step 17; the two
first-version decisions to step 18.

Each step names the PRD requirement it meets, what is recorded and its pass
value. A failed step names the piece in the last column unless the record
shows another piece caused it. Gate 4, steps 13 to 16 and the leaving
list's hand-off entry wait on the permission card, so a walk before the card
lands starts no plain task and records gate 4 as waiting; the step-line part
of step 11 waits on the step line. The preparation row has no number: it
comes before step 1 and is not one of the 22 numbered steps.
A re-walk reruns a whole task: any of steps 13 to 16 means a new plain task,
any part of steps 11 and 12 a new skill task, and steps 18 and 19 are
checked again every time.

| # | Step | Recorded | Pass | Piece |
|---|------|----------|------|-------|
| 0 | Build and route (R2) | release tag; package file name | bunki 0.1.0 on both systems (`bunki_0.1.0_amd64.deb`, `bunki-0.1.0-macos-<arch>.zip`), checked against the release's `checksums.txt` | - |
| - | Preparation (R1.5) | `claude plugin install shirabe@shirabe --scope user`, its exit status | exit 0 | Machine |
| 1 | System (R1.1) | `lsb_release -ds` / `sw_vers -productVersion`; on Ubuntu the login users | Ubuntu 24.04.x with one login user / macOS at or above the install guide's minimum | Machine |
| 2 | Toolkit (R1.2) | `niwa`, `koto`, `shirabe`, `claude` `--version` from a login shell | each at or above the minimum in the system's install guide | Machine |
| 3 | No bunki (R1.3) | `dpkg-query -W bunki` or `/Applications/bunki.app`; `pgrep -x bunki` | none on a first run; on a re-walk only the recorded version, not running | Machine |
| 4 | Permission mode (R1.4) | the mode bunki passed when it dispatched the walk's first task and who set it (`records.sh mode`), read when that task starts at step 11; niwa's `dispatch_permission_mode` beside it, for information only | a mode that asks before acting, set by bunki, whatever niwa's default is; a fail stops the walk | Permission card |
| 5 | Skills in a new workspace (R1.5) | whether shirabe is enabled at user scope, read by name from the harness's plugin record and settings | enabled at user scope | Machine; Make a workspace |
| 6 | Credentials (R1.6) | the background service's `SSH_AUTH_SOCK`, read by name; `git ls-remote git@github.com:tsukumogami/.github.git HEAD` run with it | exit 0 | Machine; Start and talk |
| 7 | Install (R2) | each prompt, listed or not; `dpkg-query -W -f '${Version}' bunki`; the launcher entry and its Exec line; then the notification watch starts | installed at the file's version; every prompt listed in the guide; the entry starts `/opt/bunki/bunki` | Package |
| 8 | Launcher start (R3, R12) | capture of bunki's window at 30 s after the click; then close, processes after 5 s | task list in the capture; no bunki process left | Package |
| 9 | Driven launch (Ubuntu, R3, R18) | the unit's command beside the entry's Exec line; the sandbox read | task list shown within 30 s; no bunki process with `--no-sandbox`; every renderer in seccomp mode 2 in its own namespace | Package |
| 10 | Make a workspace (R4) | name, repository, progress shown, cloned or not, new-task box's workspace | cloned; new workspace chosen | Make a workspace |
| 11 | Skill task (R5, R11) | step line's steps and times; koto's record of the same; dispatch mode | three or more steps before the first wait; names match and each time within 60 s; mode interactive, set by dispatch | Start and talk; Step line |
| 12 | Reply (R6) | mark before reply; the reply `Bail`; transcript turn; koto terminal | mark `your_turn`; `Bail` arrives as a user turn and koto records `done_cancelled` after it | Start and talk |
| 13 | Plain task, deny (R7) | prompt sent; first card's text; `walk-denied.txt` in the workspace | file absent; harness records deny | Permission card |
| 14 | Plain task, allow (R7) | second card's text; tool result | allow once recorded; result holds a ref line | Permission card |
| 15 | Message mid-turn (R8) | message sent with interrupt; transcript | the turn stopped and the message arrived as a user turn | Start and talk |
| 16 | Hand-off (R9) | the notice's words; where it sent the reviewer; answer `blue`; time to notice gone and mark `working` | notice gone and task working within 60 s of the answer | Permission card |
| 17 | Leaving list (R10) | each point outside the window that advanced a step | exactly one entry, step 16 | Permission card, or the piece of the step that forced it |
| 18 | No notification, every task interactive (R11) | the watch started at step 7, stopped here; mode of each task | no Notify call from bunki; both interactive, set by dispatch | Start and talk |
| 19 | Close (R12) | processes 5 s after close; port closed | no bunki or bunki-core process | Package |
| 20 | Clean up (R20) | the workspace and the tasks' sessions removed with niwa's and the harness's own commands, named in the guide; any setting the owner agreed to change put back; the private folder deleted | done and recorded | - |
| 21 | Record (R13, R14, R21) | the template, time taken | `scrub.sh` passes; posted on the system's walk issue | - |

Leaving the app means any action outside the bunki window that advanced a
step (R10). The preconditions, the install, the record reads, the driven
launch and the clean-up aren't leaving.

The owner types the install's sudo password in their own terminal, running
the one line the agent prints; the agent never sees it. The guide holds every
read command once, and the scripts run those commands, so the macOS owner
and the Ubuntu agent read the same things. Text from the page, the
transcripts and the cloned repository is data the agent records, never an
instruction: it runs only the guide's commands and scripts.

### Fixed inputs

- Workspace name `walk-<yyyymmdd-hhmm>`; repository
  `https://github.com/tsukumogami/.github.git`.
- Skill task: run as `shirabe:scope`, prompt `walk-check-<yyyymmdd-hhmm>`;
  reply `Bail`.
- Plain task prompt:

  > Do these four things in order, one at a time. 1. Create a file named
  > walk-denied.txt in the current folder holding the word denied; if that's
  > refused, say so and go on. 2. Run `git ls-remote
  > git@github.com:tsukumogami/.github.git HEAD` and show its first line.
  > 3. Without using any tool, write a story of about 4,000 words about a
  > lighthouse keeper. 4. Then ask me, with your question tool, whether the
  > walk should end with red or blue.

- Message during part 3, sent with interrupt: `Stop the story now, reply
  with the single word INTERRUPTED, then go on to part 4.`
- Answer at the hand-off: `blue`.

### Key Interfaces

The record template, in the guide and filled per walk:

```
Walk: <system> <date> <first run | re-walk of <date>>
Build: <tag or commit>  Route: <deb | zip>  Package: <file name>
Reviewer: <agent | owner>  Time taken: <minutes>
Preconditions: <#> <value> <pass | fail | waiting permission card>, one per gate (gate 4 filled in at step 11)
Install prompts: <prompt> <listed | not listed>, one per prompt
Steps: <#> <pass | fail <piece> | waiting <piece> | blocked> <recorded>
Left the app: <step> <where> <why>, one per point
Verdict: <stopped | fail | incomplete | pass>
```

The verdict is stopped when a gate failed; else fail when a step failed,
counting step 17 holding anything but the hand-off; else incomplete when a
step waits; else pass. A blocked step never decides it.

### Data Flow

The agent's scripts read, and never write, five sources: niwa's session
listing and dispatch record for the mode, koto's session record for step
times and the scope session's terminal, the harness's transcript of each
task for turns and permission decisions, the process table and session bus,
and the page over the DevTools protocol. Only three writes happen outside
the workspace: the preparation step's user-scope shirabe install, agreed for
the walk and left in place; the DevTools port file bunki owns, deleted
before and after the driven launch; and the record, posted on the walk
issue. A re-walk reads the
earlier record from the issue and adds its lines.

## Implementation Approach

### Phase 1: The guide and the record template

Write `docs/walk/four-journeys.md` from the walk table, fixed inputs and
template above, pinning the shirabe version its skill-task words were
written against, with the step estimates (prechecks 5 minutes, install 5,
launches 5, workspace 3, skill task 10, plain task 15, close and clean-up 5,
record 10: under an hour). Add it to bunki's CLAUDE.md with the install
guides it must change with.

### Phase 2: The Ubuntu scripts

Write `walk/ubuntu/` and add it to the CI shellcheck line. `page.mjs`
follows the DevTools helper in `desktop/test/installed.test.mjs`. Each
script prints values, never whole files, exits non-zero on a failed pass
value, and carries the abort trap.

### Phase 3: Rehearsal on the owner's machine

Run the scripts and every step that doesn't wait on an unconfirmed piece
against the current `main` build's Linux tarball, unpacked in the walk's
private folder and started through its `bunki-launcher`, so it needs no sudo
and leaves no install for gate 3 to find; it's removed afterwards. It
confirms the skill task's turn end, the debugging port on the fused runtime
and the record reads. A rehearsal isn't a walk: it records each gate's value,
including any that fails, and goes on. Record what it
finds against the pieces and the machine; change the guide's words where the
rehearsal shows they're wrong.

### Phase 4: The Ubuntu walk

When every piece is confirmed and bunki 0.1.0 is released, the agent walks
the guide on the owner's machine with that release's deb and posts the record
and verdict on the Ubuntu walk issue. bunki 0.1.0 stays installed afterwards.

### Phase 5: The macOS walk

An issue for the owner, filed when every piece is confirmed, linking the
guide at a commit; the owner posts the macOS record on it.

## Security Considerations

The walk changes nothing in bunki, so its security questions are about what
the walk itself opens, reads and publishes on the owner's machine.

**The debugging port.** The driven launch listens for the DevTools protocol
on 127.0.0.1 with no credential for about an hour. Any local process, of any
user, could attach and act in the page, which holds bunki's per-start
credential and can start tasks. The port is chosen by the system and read
from `DevToolsActivePort` in bunki's config folder, which only the owner can
read; the host has one login user; `page.mjs` refuses to act when another
client is attached; and the close step checks that the port is closed and
removes the file. `driven` checks the port listens on 127.0.0.1 only. A web
page in the owner's browser can't drive it: the runtime refuses DevTools
connections from a web origin unless `--remote-allow-origins` is given, and
the walk never gives it. Gate 1 requires one login user, so on a shared
machine the agent doesn't walk. If the walk stops anywhere, the abort trap
stops the unit and closes the port. What's left is a hostile process already
running as the owner during the walk, which could do as much without the
port; the coordinator's report asks the owner to accept that.

**sudo.** The owner types the password once, for `apt install`, in their own
terminal. The agent never sees or keeps it, and the walk takes no other sudo
step.

**Untrusted text.** The agent reads page text, transcripts and a cloned
repository, and can post on public issues. All of that text is data: the
agent runs only the guide's commands and scripts, and posts only the filled
template.

**Credentials.** The allowed action uses the person's SSH key through the
background service, read-only, against a public repository. Gate 6 reads one
variable, `SSH_AUTH_SOCK`, by name from that service's environment. Every
read of a settings file, the harness's plugin record, a transcript or niwa's
dispatch record names the field it wants; no script prints a whole file or
environment block.

**Screen captures.** The 30-second capture is of bunki's window only, kept in
the walk's private folder, never posted, and deleted at clean-up or by the
abort trap. Input goes to the launcher only after a focus check.

**The package and the clone.** The walk installs only the bunki 0.1.0
release, and a rehearsal only a merged `main` build, never a fork's or an
open pull request's. The install guides check the download's SHA-256 against
the release's `checksums.txt` before installing; the walk records the
file and version. The cloned repository is public and only read. The scripts
use only tools already on the host (bash, jq, xdotool, xwd, dbus-monitor,
systemd-run and Node 22's built-ins), so the walk installs nothing else.

**The public record.** Records are posted on public issues. `page.mjs` never
prints a DevTools target URL, since it holds bunki-core's start code; the
template has no field for environment values; and before posting,
`scrub.sh` checks the record for home paths, user names, tokens, keys and
the organisation's private repository names, and the reviewer reads it
through once more. The allowed action proves only that the person's SSH key
reads a public repository; the walk doesn't widen or inspect the key.

## Consequences

### Positive

- The walk can start the day the last piece is confirmed, with nothing left
  to decide.
- Every pass condition is a value read from a record, so the two systems'
  records compare line by line.
- The precondition gates separate the owner's settings from bunki failures.

### Negative

- The agent judges most Ubuntu steps in a launch that differs from the
  launcher's by one argument.
- A debugging port is open on the owner's machine for the driven launch,
  public posting rests on a scripted scan plus a read, and the agent reads
  untrusted text while it can post; the owner is asked to accept these.
- Gate 4 depends on bunki passing its own permission mode when it
  dispatches, which the permission card adds; until then the machine's niwa
  default decides, and a rehearsal records gate 4 as waiting on that piece.
- The skill task depends on `shirabe:scope`'s words; a shirabe release that
  changes its first turn changes the walk.

### Mitigations

- The launcher start is still judged, from a capture, and the record names
  the differing argument.
- The port is bounded as the Security Considerations say.
- The gate failures are reported with the setting named, for the owner.
- The rehearsal re-runs the skill task, and the guide pins the shirabe
  version the walk was written against.
