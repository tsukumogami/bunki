---
schema: design/v1
status: Current
problem: |
  bunki's install script brings the app alone, its tool search doesn't cover
  the folders niwa, koto and shirabe install into, its first-run page can't
  check again or look at the Claude Code sign-in, and bunki-core, the only
  place a start can be refused, may run nothing but niwa and koto. A newcomer
  following the README therefore can't reach a running task without guessing,
  and nothing warns them about a missing GitHub sign-in before a pull-request
  task fails on it.
decision: |
  The install script runs each tool's own installer with its defaults and
  adds the shirabe plugin through Claude Code's plugin commands, and bunki's
  search list gains the three folders those installers use. The app's main
  process checks the tools, the plugin and the Claude Code sign-in, and
  passes what's failing to bunki-core as data on the standard-input pipe it
  already holds, so the core can refuse a start without running anything
  new. The first-run page gains copyable fixes and a "Check again" button, a
  missing sign-in shows as a band over the session list, and the new-task
  form shows a GitHub sign-in notice for the kinds of task that open a pull
  request. The README's release link and install steps are tied to tests
  and to a check in both release workflows.
rationale: |
  Each choice keeps an existing boundary in place. The tools install the
  way their own documentation says, so nothing in them changes and they
  never learn bunki exists. bunki-core still runs only niwa and koto. The
  first-run page appears exactly when it does today, so sessions started
  from a terminal keep showing and stay drivable. Installing the tools into
  a folder of bunki's own, or letting the core run the status commands,
  would each have been tidier for bunki and broken one of those. The cost
  accepted is a route that installs whatever the tools' latest releases
  are and edits startup files through their installers.
upstream: docs/prds/PRD-bw2-newcomer-fifteen.md
decision_provenance: inline-resolved
---

# DESIGN: A newcomer's first fifteen minutes

## Status

Current

## Context and Problem Statement

The goal is a newcomer who reads bunki's README on a clean Ubuntu 24.04 or
macOS 15 machine, with Claude Code installed and signed in, and has a task
running in the window fifteen minutes later. Four parts of the repository
stand between today's state and that, and each one has a technical gap.

**The install script installs one thing.** `install.sh` fetches the app's
package from the release, checks it against `checksums.txt` and installs it:
through `sudo apt-get` on Ubuntu, into `~/Applications` on macOS. It then
looks for niwa the way the app does and prints one sentence about koto,
shirabe and Claude Code. The requirement is that the recommended route also
brings niwa, koto and shirabe at or above the minimums the app declares, and
the shirabe plugin for Claude Code, by public means only: each tool's own
published installer and Claude Code's documented plugin commands. Nothing in
those tools may change and none may be told bunki is the caller. A failure of
one item must not stop the others, a second run must change nothing, and
there has to be an app-only option.

**The app looks for tools in places their installers don't use.** The app is
started by a desktop launcher, so it doesn't inherit a terminal's `PATH`. It
builds its own in `desktop/src/main/toolkit.ts` (`buildPath`): the login
shell's `PATH`, read with a five-second limit and only for bash, zsh and sh,
followed by a fixed list (`~/.tsuku/bin`, `~/.tsuku/tools/current`,
`~/.local/bin`, `~/.claude/local`, then Homebrew's and the system's folders).
The tools' installers put them in `~/.niwa/bin`, `~/.koto/bin` and
`~/.shirabe/bin` and reach a terminal by appending a line to the person's
shell startup files. Whether a launcher start finds them depends today on
the login shell being one bunki reads and answering in time. The requirement
is that after the route finishes the app finds each tool on a launcher start
with no new terminal, sign-out or re-read of a startup file, and that the
install script judges "present" exactly as the app's search does.

**The first-run page is a dead end and misses the sign-in.** In
`desktop/src/main/main.ts`, `start()` runs the toolkit check once. When a
tool or the plugin fails it opens `pages/tool-check.html` with the report in
the query string, in a window with no preload, and returns before bunki-core
is started. That page can't ask for another check; its text says to open
bunki again. It lists each tool beside its project's front page. It never
looks at the Claude Code sign-in. The requirement is a check that runs on
every open and on request, covers the three tools, Claude Code, the plugin
and the sign-in, shows a fix for each failing item as text that can be
selected and copied, and withholds starting a session while anything fails.
The sign-in may be learned only by running `claude auth status` and reading
its exit status: 0 is signed in by any method, 1 is not, and anything else,
or no answer in five seconds, is "couldn't tell", which is reported and
doesn't block. A missing sign-in must not hide sessions that already exist
or stop the person from driving them, and sessions started from a terminal
must keep showing and stay drivable exactly as before.

**The process that refuses a start can't run the check.** Starts go through
bunki-core's `POST /api/tasks` (`core/internal/api/start.go`), which already
refuses when niwa is missing or too old (`notReady`). bunki-core is held to
running niwa and koto only: `core/tools/readonlycheck` and the strace test
`TestStraceAllowList` enforce it. So `claude auth status` has to run in the
desktop app's main process, and the result has to reach bunki-core, because
the requirement is that bunki refuses a start request from the form and from
its own local start interface, with a message naming what failed. The same
limit applies to the GitHub check: a session started from the window gets
only `PATH`, `HOME`, `USER`, `LOGNAME`, `TMPDIR` (these three since #253),
the locale variables, the `XDG_` variables and
`CLAUDE_CONFIG_DIR` (`core/internal/niwarun`), so a token in the window's
environment never reaches it, and the only sign-in that counts is one `gh`
has stored. The window must look for that sign-in when the person picks a
kind of task that ends by opening a pull request, and again when they press
start, and show a notice that warns without refusing. Which kinds those are
is a list bunki keeps itself.

**The README and the release can drift apart, and the walk is unmeasured.**
The README's status paragraph says there's no release while the latest is
v0.9.8, it offers six routes with none recommended, and it stops at the
install. The requirement is a status paragraph that names a release version,
a release process that refuses a tag the README doesn't cover, one
recommended route per system with every changed file listed before the first
command, and steps that continue to a first plain request in a workspace
made from a public repository that clones without a credential. A dry run of
those steps in a private home folder and a walk script under `docs/walks/`
close the loop: the requirement is under fifteen minutes in all, with the
machine-wait steps under five, and the script fixes the start state and the
stopwatch points for the person who times it later. The dry run stopped
before Start, so it can't show those limits are met; the timed walk has to.

Out of scope here, as in the requirements: signing or notarizing, an
installer program or bundled tools, sessions bunki runs itself, any change
to niwa, koto, shirabe or tsuku, signing anybody in, and the timed walks
themselves.

## Decision Drivers

- **Public means only.** The tools and the plugin arrive by what any person
  or program could run. A gap in a tool's installer is written down as a
  finding and not worked around inside the tool.
- **One judgment of "present".** The install script and the app must agree
  on whether a tool is there, or the script skips something the window then
  reports missing.
- **A launcher start is the case that counts.** Nothing may depend on the
  terminal the person installed from.
- **bunki-core's process limit stays.** It runs niwa and koto and nothing
  else; the allow-list tests keep passing unchanged.
- **Terminal sessions are untouched.** No new state may hide the session
  list, block a message to a running session, or tie a session's life to the
  window.
- **bunki never touches a sign-in.** It runs two read-only status commands,
  keeps only which case applies, and never asks for a token.
- **What the README says is checked.** The install command, the version and
  the list of changed files are each compared with what the route does by a
  test, so the README can't drift without a failure.
- **Few moving parts for a fifteen-minute path.** One command per system
  for the install; no extra program a newcomer has to learn first.
- **Testable without the network where it can be.** The route test needs
  stand-ins for the tools' installers, `claude`, `gh` and `sudo`, so the
  script needs a narrow, test-only way to be pointed at them.
- **Lands in one pull request.** The repository merges one pull request at a
  time and reruns CI on each; the work should not need a chain of them.

## Considered Options

### Decision 1: How the route brings the tools, and where they land

Resolved inline.

The recommended route has to leave the app, niwa, koto and shirabe at or
above the app's minimums, and the plugin, on a machine that had none of
them (R9), using only each tool's published install method and Claude
Code's documented plugin commands (R11). Each tool publishes an `install.sh`
on its default branch and tells people to pipe it to a shell. Run with no
options, each one puts its binary in `~/.<tool>/bin`, writes an `env` file
beside that folder, and appends a line that sources it to the person's
shell startup files: `~/.zshenv` for zsh; `~/.bashrc` when it exists and
`~/.bash_profile` or `~/.profile` for bash. Each also accepts
`--no-modify-path`, and an install-folder override.

The question is which of those the route uses and how the app, started
from a launcher, then finds the result (R10). It's bound up with the
judgment of "present" (R14): the script must skip, update or install a tool
by the same search the app runs, or the two disagree.

Key assumptions:

- Each tool keeps publishing `install.sh` at the address its README gives.
  If one moves, that item fails and is reported with its command, and the
  app and the other items still install.
- The tools keep their default folders. If one changes, the login-shell
  read still finds it for bash and zsh.

#### Chosen: run each tool's installer with its defaults, and add the tools' folders to bunki's search

After the app is installed, `install.sh` works through niwa, koto and
shirabe in turn. For each it runs the app's search (the login shell's
`PATH` read with a five-second limit, then the fixed folders), reads the
version, and compares it with the minimum from the `toolkit-minimums` file
the installed package carries. At or above the minimum, the tool is left
alone and reported as skipped. Otherwise the script downloads that tool's
`install.sh` over HTTPS into its private temporary folder and feeds it on
standard input to the shell the tool's README names, with no options, and
with every `BUNKI_` variable removed from the environment, so nothing the
installer receives says who called it, and without `INSTALL_DIR` and
`KOTO_INSTALL_DIR`, which would put a tool where bunki doesn't look. It then runs the search again: a
tool now found at or above the minimum is reported as installed (or
updated, when an older one was found before); anything else is a failure
for that item.

The plugin comes last. The script finds `claude` by the same search. When
the installed-plugins record already lists a shirabe plugin, the plugin is
reported as skipped. Otherwise the script runs the two documented commands,
`claude plugin marketplace add "tsukumogami/shirabe" --scope user` and
`claude plugin install shirabe@shirabe --scope user`. No `claude` at all is
a failure for the plugin item only.

The app's fixed search list, in `buildPath` and in the script's copy of it,
gains `~/.niwa/bin`, `~/.koto/bin` and `~/.shirabe/bin`, placed after the
per-user folders it already has. Nothing that's found today resolves
differently, and a launcher start no longer depends on the login shell
being one bunki reads or on its startup files finishing in five seconds.

A failed item never stops the ones after it (R13). The script ends with one
line per item (installed, updated, skipped or failed), the command for each
failed one, and the README's next step (R16), and exits non-zero when any
item failed. `--app-only` stops after the app (R15). The app's own failure
modes are unchanged: a download that fails or doesn't match
`checksums.txt` stops the script before anything is installed (R40).

This fits "public means only" exactly: the route does what each tool's
README says, so the tools are also on the person's terminal `PATH`, which
anyone who starts sessions from a terminal needs. The cost is that the
route now edits shell startup files through the tools' installers. The
README lists those files before the first command (R4), and the script's
existing promise of touching no startup file holds only with `--app-only`.

#### Alternatives Considered

**The tools' installers with `--no-modify-path`, all into `~/.local/bin`.**
That folder is already on bunki's list, so no startup file and no search
change would be needed. Rejected because the installers don't support it
cleanly: niwa and shirabe take the parent of the install folder as their
home and koto takes the home directly, so all three would write
`~/.local/env`, each overwriting the last, and koto's `env` file names
`~/.koto/bin` whatever folder it was given. On macOS nothing puts
`~/.local/bin` on a terminal's `PATH`, so the tools would be missing there.

**The tools' installers with `--no-modify-path`, in their default
folders.** bunki would find them through the added folders and no startup
file would change. Rejected because niwa, koto and shirabe would then be
missing from every terminal until the person edits a startup file by hand.
That's a guess the README would have to explain, and it breaks the first
thing a newcomer does after a tool's own documentation tells them to run
it.

**bunki's script downloads the tools' release binaries itself.** It could
check each against the tool's published checksums and put them in a folder
of bunki's own. Rejected because it copies each tool's asset naming and
checksum handling into bunki, it isn't the tool's published install method,
and a private copy of the tools is bundling by another name, which is out
of scope.

**A second script for the tools.** `install.sh` would stay app-only and a
new release asset would install the rest. Rejected because it adds a step
to a path that has fifteen minutes, and leaves a state between the two
commands where the window opens on its first-run page by design.

### Decision 2: How a check bunki-core may not run reaches the process that refuses a start

Resolved inline.

The Claude Code sign-in is learned by running `claude auth status` (R21).
bunki-core can't run it: the core is held to niwa and koto by tests this
work must leave passing. The desktop app's main process can. But the
refusal has to come from bunki, for a request from the form and for one
sent straight to the local start interface (R23), and that interface is
bunki-core's `POST /api/tasks`. So the result has to cross from the main
process to the core, and has to be replaceable while the core runs, because
the person can ask for the check again (R22).

The core's API is guarded: every request needs the page's credential, and
one that changes something needs the page's exact Origin. The main process
holds one other line to the core already: the pipe on the core's standard
input, which it keeps open so that the core stops when the app does
(`--exit-with-stdin`). The core discards whatever arrives on it.

Key assumptions:

- The desktop app is the only parent that passes the new flag. A core run
  by hand has no setup gate, as today.

#### Chosen: setup lines on the standard-input pipe

A new flag, `--setup-on-stdin`, tells bunki-core to read that pipe as
lines. Each line is one JSON document, the whole current setup state: a
list of items, each with an id from a closed set (`niwa`, `koto`,
`shirabe`, `claude`, `plugin`, `claude-sign-in`), a state (`failing` or
`unknown`), a sentence that says what's wrong and what to do, and the fix
lines. The main process writes the sentence whole; the core passes it on
word for word and composes nothing. A new line replaces the state. A
line that's too long, isn't that JSON, or names an id outside the set is
dropped, and the previous state stays. End of input still stops the core.

With the flag, the core holds back its link until the first line is
applied, for at most five seconds. Its port may already be listening, but
nothing is answered without the start code the link carries, so no request
is answered ahead of the first check. The main process writes that line as
it starts the core, so in practice there's no wait; a line
that's five seconds late leaves the core starting with no setup state, as
a core run by hand has. The main process writes another line after each
later check. The app passes the new flag together with
`--exit-with-stdin`; the new flag alone is refused.

The core uses the state in two places. `GET /api/workspaces` carries the
list, so the page can show it and withhold the new-task control. And
`POST /api/tasks` refuses, with a new reason `setup-incomplete` and the
first failing item's sentence, while any item is `failing`. An item that is
`unknown` is shown and refuses nothing, which is what "couldn't tell" asks
for (R26). Nothing else in the core consults the state: the task list, a
session's conversation and sending a message behave as they do today, so a
missing sign-in hides no session and blocks no message (R24, R25). Since
#253 the main process sends the sign-in only as `unknown`, whatever the check
found: a signed-in person was reported as signed out and couldn't start a
session. A sign-in result therefore refuses no start, which replaces what R21
and R23 say for that item. In the
page, the form that makes a workspace is part of the new-session form, so
it's withheld with it while an item is failing and comes back when the
check passes. The core still accepts a request to make one.

#### Alternatives Considered

**A file in bunki's data folder.** The main process writes the state and
the core reads it on each start request. Rejected because a file outlives
the run that wrote it: after a crash, or between the core starting and the
first write, the core would read an answer from another time. Any process
of the same user could also write it.

**A new API route the main process calls.** Rejected because the guard
admits one client, the page. Letting a second client change the core's
state means a second credential and a second rule in the code that
protects starts, a larger change to that surface than this feature needs.

**bunki-core runs `claude auth status` itself.** The simplest data flow.
Rejected because it breaks the rule that the core runs niwa and koto only,
which the allow-list tests enforce on purpose.

**Gate in the page alone.** The page learns the sign-in state from the
bridge and hides the control. Rejected because a request sent to the local
start interface would still be accepted, which the requirement rules out.

### Decision 3: How the window checks again, and what it shows

Resolved inline.

Today the check runs once, in `start()`. When a tool or the plugin fails,
the app opens a static page in a window with no preload and never starts
bunki-core; the page tells the person to open bunki again. The requirement
is a check on every open and on request, covering six items, with a fix
shown as copyable text for each failing one (R19, R20, R22), and no
first-run page in any case where there's none today (R24).

Key assumptions:

- `claude auth status` answers well inside five seconds on a working
  install. One that's slower reads as "couldn't tell", which is shown and
  doesn't block.

#### Chosen: one check in the main process, behind a recheck channel on both pages

A single function in the main process, `checkSetup`, runs the toolkit
search, the plugin check and, only when Claude Code was found at or above
its minimum, `claude auth status` with a five-second limit. Exit status 0
is signed in, 1 is reported as not signed in, and any other status, a signal,
a spawn error or a timeout is "couldn't tell". Its output is discarded. It runs
when the app starts, when a new window is opened, and when a page asks.

What the window shows depends on what failed, by today's rule:

- A tool, Claude Code or the plugin fails, and bunki-core isn't running:
  the first-run page, as today. The page now has a small preload that
  exposes one function, `recheck`. Each failing item shows its fix as
  selectable text: the tool's own install command for niwa, koto and
  shirabe; the two plugin commands; the address of Claude Code's install
  page; `claude auth login`. A "Check again" button calls `recheck`. When
  the new result has no failing tool, Claude Code or plugin item, the main
  process starts bunki-core, opens its window and closes the first-run
  page; otherwise the page redraws from the new result.
- Only the sign-in is reported missing or can't be told: bunki-core starts and its page
  opens as usual, with the session list. A band across the page carries the
  sentence, `claude auth login` as selectable text and a "Check again"
  button. The new-task control and form stay, since the item is only ever
  `unknown`. The bridge the page already has gains `recheck`; after it
  resolves, the page reads the workspaces document again, and the band says
  when the check was over and whether the answer changed.
- Something that passed at launch fails on a later check while bunki-core
  is running: the core isn't stopped. The item goes into the setup state as
  `failing`, the band shows it, and starts are refused until a check
  passes.

#### Alternatives Considered

**Relaunch the app on "Check again".** One line of code, and the check
already runs at launch. Rejected because it closes every open window, and
it can't serve the sign-in case at all: there bunki-core is running and
the person is looking at their sessions.

**Check on a timer while something is failing.** The page would clear by
itself once the person fixed the item. Rejected because it starts a login
shell and Claude Code in the background every few seconds for as long as
the page is open, for something a button does when asked. Whether the
status command contacts a server isn't documented, which is one more
reason not to run it unasked.

**Always start bunki-core and show every setup item in its page.** One
page instead of two. Rejected because it changes when the first-run page
appears and what the installed-app tests assert about it (that no core
runs behind it), and a core with no niwa has nothing to show.

### Decision 4: Where the GitHub check runs, and where the list of pull-request kinds lives

Resolved inline.

A session started from the window receives a fixed, short environment, so
the only GitHub sign-in it can use is one `gh` has stored. The window has
to look for that when the person picks a kind of task that ends by opening
a pull request and again when they press start, show a notice in three
cases (no `gh`; `gh` reports no sign-in; couldn't tell within five
seconds), and refuse nothing (R28, R29). The check may change nothing,
never ask for a token, and keep only which case applies (R30). The list of
kinds is bunki's own (R27).

Key assumptions:

- A `gh` that doesn't know `--no-refresh` is old enough that
  `gh auth status` doesn't refresh a stored token, so stopping it after
  five seconds can't lose one. `gh`'s own help warns against interrupting a
  refresh, which is why the option is passed.
- The nine kinds below are the shirabe skills whose instructions open a
  pull request as of shirabe 0.75.0.

#### Chosen: the list beside the core's skill reader, the check in the main process

The list lives in `core/internal/skills`, next to the code that
enumerates the installed plugin's skills: `brief`, `coordinate`,
`deliver`, `design`, `execute`, `roadmap`, `scope`, `strategy` and
`work-on`. Each option in the run-as document gains a boolean,
`opensPullRequest`. "Plain request" is never on the list.

The check runs in the main process, reached through the bridge as
`githubSignIn()`. It finds `gh` on the `PATH` bunki built and runs
`gh auth status --hostname github.com --no-refresh`, with the environment a
session would get (`PATH`, `HOME`, `USER`, `LOGNAME`, `TMPDIR`, the locale
and `XDG_` variables) and
nothing else, so a token in the window's environment can't make it pass.
No `gh` is the first case. Exit status 0 is signed in. Exit status 1 is
"reports no sign-in", unless the error text says the option is unknown, in
which case the command runs once more without it. Anything else, or no
answer in five seconds, is "couldn't tell". Standard output is discarded,
the error text is looked at for that one marker and dropped, and neither
is logged. The option that prints a token is never passed.

The page calls it when an option with `opensPullRequest` is picked and
shows the notice for the case that came back, with `gh auth login` (and
the install page for `gh`, when it's missing) as selectable text. Pressing
start calls it again. With a sign-in, any notice is cleared and the start
goes out. Without one, the start goes out if the notice for that case was
already showing; if it wasn't, the notice appears and the next press
starts. So a start never leaves before the person has seen the notice that
applies, and the notice never refuses.

A test keeps the list honest: it fails when a listed name isn't a skill of
the shirabe release CI checks out for it. The workflow names that release
by tag (v0.75.0 to begin with) and it's raised by hand together with the
list, so a new shirabe release can't fail bunki's CI unasked.

#### Alternatives Considered

**Work the list out at run time by searching the installed skills' text
for the pull-request command.** It would follow shirabe without anyone
editing a list. Rejected because it's a guess over another project's
prose (a skill that mentions the command in passing would be flagged), and
the requirement is a list bunki keeps.

**Keep the list in the page's code.** Rejected because the run-as
document already comes from the core, where the skills are read; a second
copy of the names in the page would have to be matched against it.

**Check only when start is pressed.** One call instead of two. Rejected
because the requirement is a notice when the kind is picked, so the person
can sign in while they write the request.

**Have bunki-core run `gh`.** Rejected for the reason in Decision 2: the
core runs niwa and koto only.

### Decision 5: Keeping the README in step with the release and the route

Resolved inline.

The README has to name a release by version (R1), the release process has
to refuse a tag the README doesn't cover (R2), and the install command, the
list of changed files and the workspace address the README prints have to
be what the route and the window accept (R4, R6, R7). bunki's version
lives only in the tag: nothing in the tree carries it, and main is
protected, so the release can't push a bump.

Key assumptions:

- The first release cut after this work merges is the one the README
  names. The pull request says which version that is.

#### Chosen: a release link in the status paragraph, a script in both release workflows, and tests that read the README

The status paragraph names the release as a link whose address ends in
`/releases/tag/v<version>`. A script, `scripts/check-readme-version.sh`,
takes a version, finds the first such link under the README's Status
heading and exits non-zero when there's none or the version it names
doesn't cover the one given. A minor or major release (patch number 0) and a
prerelease need the exact version. A patch release also passes when the
README names the same major and minor version with a lower patch number and
no suffix, so a fix can go out without a README change. A README naming a
newer version than the one being cut never passes. It
runs in `prepare-release.yml` before the tag is pushed, so a mismatch
stops a release before a tag exists, and in `release.yml` against the
tagged commit before anything is built, which is the check the requirement
names. A test script runs it with versions on both sides of each rule.

Three tests read the README itself. One extracts the install command for
each system and fails when it differs from the command the route test
runs. One takes the paths the README lists as installed or changed and
gives them to the route test as the only places a before-and-after
comparison of the home folder may differ. One extracts the repository
address and hands it to the workspace form's own input check.

#### Alternatives Considered

**Write the version into the README at release time.** The README could
never be behind. Rejected because the release can't push to protected
main, and a README changed only in the release's artifacts isn't the one
people read.

**Ask for the exact version on every release.** The simplest check, and
the README would always show the newest number. Rejected because every patch
release would wait for a README pull request that changes a number and
nothing a reader acts on: the install command fetches the latest release, and
an earlier release's page stays up.

**Check every pull request against the latest published release.**
Rejected because the pull request that describes the next release's
behavior has to name the next release, and would fail.

### Decision 6: The repository the first workspace clones

Resolved inline.

The README names one public address the workspace form accepts as written
and that clones with no credential (R6), and the walk script's task runs
there (R37).

Key assumptions:

- The form takes a full `https://` address as a repository line. An
  earlier walk found that form to be the one that worked.

#### Chosen: bunki's own repository

`https://github.com/tsukumogami/bunki`. It's under 3 MB, public, kept by
the same people, and the newcomer is already reading its README, so the
plain request the README gives ("Read README.md and tell me in three
sentences what this project does. Don't change any files.") has an
obvious right answer.

#### Alternatives Considered

**A well-known third-party sample repository.** Tiny and familiar.
Rejected because bunki doesn't control whether it stays, and a README step
that 404s is a failed walk.

**A new sample repository made for the purpose.** Rejected because it's
one more thing to create and keep, with nothing a newcomer gains over
bunki's own.

## Decision Outcome

**Chosen: tool installers with defaults + widened search; setup lines on standard input; recheck on both pages; list in the core and `gh` check in the main process; a checked release link; bunki's own repository**

### Summary

One command still installs everything. `install.sh` installs the app as it
does today, then finds each of niwa, koto and shirabe the way the app does
and, for any that's missing or below the minimum, runs that tool's own
installer with its defaults. It then adds the shirabe plugin through
Claude Code's two plugin commands unless the plugin is already recorded.
Each item is reported as installed, updated, skipped or failed; a failure
names the command to run and doesn't stop the rest. The app's search list
gains the three folders the tools install into, so the window finds them
from a launcher whatever the login shell does.

When the window opens, the main process checks the tools, Claude Code, the
plugin and, with `claude auth status`, the sign-in. A failing tool, Claude
Code or plugin leads to the first-run page as today, which now shows a
copyable fix per item and a "Check again" button that leads into the app
once the check passes. A missing sign-in doesn't lead there: bunki-core
starts, the session list shows, and a band says Claude Code may not be
signed in and gives `claude auth login`. The main process tells
bunki-core what's failing over the standard-input pipe it already holds,
and the core refuses `POST /api/tasks` while anything is failing. The
sign-in is never sent as failing: one reported missing, like one the check
couldn't determine, is shown and blocks nothing.

On the new-task form, picking one of nine listed kinds of task makes the
page ask the main process whether `gh` has a stored sign-in; the answer
shows as a notice with what to do, checked again on start, and never
refuses. The README names its release with a link a script holds against
the tag in both release workflows, recommends the script on both systems,
lists what it installs and changes, and continues to a first plain request
in a workspace made from bunki's own repository. A dry-run record and a
walk script go under `docs/walks/`.

### Rationale

Every choice keeps an existing boundary where it is. The tools install the
way their own documentation says, so nothing in them changes and they work
in a terminal. bunki-core still runs niwa and koto only, because the two
status commands run in the main process and reach the core as data on a
pipe that already exists. The first-run page appears exactly when it does
today, so nothing about terminal sessions moves; the sign-in gate touches
one route. And each thing the README states is tied to a test or a
workflow step, so it can't drift quietly. The price is a route that edits
startup files through the tools' installers, tool versions that are
whatever is latest, and a hand-kept list of kinds.

## Solution Architecture

### Overview

The work touches four places: the install script and its test, the desktop
app's main process and its two pages, bunki-core's start path, and the
documents. No file under niwa, koto, shirabe or tsuku changes.

### Components

**`install.sh`** gains, after the app is installed:

- `find_tool <name>`: today's `check_niwa` search made general. It builds
  the search folders (login-shell `PATH`, then `~/.tsuku/bin`,
  `~/.tsuku/tools/current`, `~/.local/bin`, `~/.claude/local`,
  `~/.niwa/bin`, `~/.koto/bin`, `~/.shirabe/bin`, then Homebrew's and
  the system's, as today),
  takes the first executable file of that name and reads its version with
  the command the app uses (`koto version --json` for koto, `--version`
  for the others).
- `ensure_tool <name>`: skip, or fetch
  `https://raw.githubusercontent.com/tsukumogami/<name>/main/install.sh`
  with the same HTTPS-only `curl` options the app's download uses, run it
  from standard input (`sh` for niwa, `bash` for koto and shirabe, as each
  README says) with `BUNKI_` variables unset, and search again.
- `ensure_plugin`: reads Claude Code's installed-plugins record (under
  `CLAUDE_CONFIG_DIR` when set, else `~/.claude`) for a
  `shirabe@<marketplace>` key by the app's own rule, with perl's JSON
  reader, or by a text match where perl or that reader is missing; when
  absent, the two plugin commands.
- a result list printed at the end, and the exit status.
- `--app-only`, and one test-only variable, `BUNKI_TOOL_INSTALLER_BASE`,
  which replaces the address the tools' installers are fetched from under
  the same rule as `BUNKI_DOWNLOAD_BASE` (an `https://` or `file://`
  address).

It refuses an unsupported system or processor before changing anything,
as it does today (R18), and calls `sudo` only for the app's package on
Ubuntu (R39), then drops the cached administrator credential with
`sudo -k` before it runs anything it fetched. It runs no `gh` command and no `claude auth` command (R12).

**`desktop/src/main/toolkit.ts`**: `buildPath` gains the three folders.

**`desktop/src/main/setup.ts`** (new): `checkSetup()` returns the
toolkit (with its environment, which stays in the main process) and a
`ToolCheckReport`, the type both pages already share, which gains one
optional field, `signIn: "ok" | "missing" | "unknown" | "not-checked"`.
`checkSignIn(env, claudePath)` runs `claude auth status` with no shell, in
its own process group, and with the environment a session would get
(`PATH`, `HOME`, `USER`, `LOGNAME`, `TMPDIR`, the locale and `XDG_`
variables, `CLAUDE_CONFIG_DIR`), so
a credential that only the app's environment holds can't make it pass. It
waits five seconds for an exit status. A command still running then is
reported as "couldn't tell" and left to finish; the app ends it only if
it's still there after a minute (one that hangs while the app quits is left
running), and a later check waits on that same process
instead of starting a second.
`checkGithub(env)` runs the `gh` command described in Decision 4 and
returns `"signed-in" | "not-signed-in" | "gh-missing" | "unknown"`.

**`desktop/src/shared/toolcheck.ts`** gains the words and fixes for every
item (`INSTALL_COMMANDS` for the three tools, the sign-in sentence, the
"couldn't tell" sentence) and `toSetupLine(report)`, which builds the line
sent to the core. Both pages and the install guides use the same command
text; a test fails when a guide's command differs from the constant.

**`desktop/src/main/main.ts`**: `start()` calls `checkSetup()`, opens the
first-run page or starts the core as described in Decision 3, and
registers three handlers: `bunki:recheck` (the core's page; resolves with
nothing), `bunki:setup-recheck` (the first-run page; resolves with the new
report) and `bunki:github-sign-in`. The channel names live in
`desktop/src/shared/channels.ts`.

**`desktop/src/main/core.ts`**: `startCore`, which builds bunki-core's
arguments and owns its standard input, passes `--setup-on-stdin`, writes
the first line and returns a `sendSetup(line)` for later ones.

**`desktop/src/main/window.ts`**: the first-run window is opened with the
new preload, and can be replaced by the core's window.

**`desktop/src/preload`**: the bridge gains `recheck()` and
`githubSignIn()`; a second, smaller preload for the first-run page exposes
`recheck()` alone, on its own channel.

**`desktop/src/pages/tool-check.ts`**: draws the fix for each item in a
selectable block, adds the sign-in item, the "Check again" button and a
redraw from the result `recheck()` returns.

**`core/cmd/bunki-core`**: the `--setup-on-stdin` flag and the line
reader. **`core/internal/api`**: a `setup` value on the server, set by the
reader; the `setup` list on the workspaces document; the refusal in
`start`. **`core/internal/skills`**: the list of pull-request kinds, and
`opensPullRequest` on each run-as option.

**`ui/src`**: the band and the withheld new-task control, driven by the
workspaces document; the GitHub notice in `NewTask.tsx`, driven by the
bridge. With no bridge (the page opened outside the app) there's no
"Check again" button and no GitHub notice.

**Scripts and workflows**: `scripts/check-readme-version.sh` and its test;
a step in `prepare-release.yml` and one in `release.yml`.
`packaging/test-install.sh` grows into the route test.

**Documents**: `README.md`; `docs/install/install-script.md`, `deb.md`,
`dmg.md` and `tsuku.md`; `docs/walks/WALK-first-task.md` (the walk
script) and `docs/walks/RECORD-first-task-dry-run.md`.

### Key Interfaces

The setup line, one per line on bunki-core's standard input:

```json
{"schema":"bunki-setup/1","items":[
  {"id":"claude-sign-in","state":"unknown",
   "sentence":"Claude Code may not be signed in. Its own check says it isn't, which can be wrong. If a session doesn't start, or says it isn't signed in, run claude auth login in a terminal, then press Check again.",
   "fix":["claude auth login"]}]}
```

An empty `items` list means nothing is failing. Limits the core applies: a
line of at most 64 KiB, at most six items and no id twice, a sentence of
at most 500
characters, at most 4 fix lines of 300 characters each, ids from the
closed set, states `failing` or `unknown`. A line outside them is dropped
whole.

The workspaces document gains the same list:

```json
{"schema":"...","state":"ready","workspaces":[...],
 "setup":[{"id":"claude-sign-in","state":"unknown","sentence":"...","fix":["claude auth login"]}]}
```

A refused start carries the first failing item's sentence unchanged:
`{"result":"refused","reason":"setup-incomplete","sentence":"..."}`. The
sign-in is never that item. The existing refusal for a missing or old niwa is checked
first and keeps its own reason.

A run-as option: `{"id":"shirabe:work-on","label":"...",
"opensPullRequest":true}`.

The bridge: `recheck(): Promise<void>` and
`githubSignIn(): Promise<"signed-in" | "not-signed-in" | "gh-missing" |
"unknown">`. The first-run page's preload: `recheck():
Promise<ToolCheckReport>`, where the report now carries the sign-in item.
Each handler takes no argument from the page, answers only a window's top
frame at the address the main process loaded, and is single-flight: a call
made while a check is running joins it, and a call within two seconds of
the last check finishing gets that check's result.

The install script's closing lines, one per item, in a fixed order:

```text
bunki: app       installed  0.10.0
bunki: niwa      installed  0.67.11
bunki: koto      skipped    0.59.2 at /home/p/.koto/bin/koto
bunki: shirabe   failed     run: curl -fsSL https://raw.githubusercontent.com/tsukumogami/shirabe/main/install.sh | bash
bunki: plugin    installed
bunki: next: open bunki from your applications (README, "Start your first task")
```

### Data Flow

Install: README command, then `install.sh`: system check, app download and
checksum, app install, then per tool search, installer, search again, then
the plugin, then the result lines and exit status.

Open: launcher, then `start()`, then `checkSetup()`. With a tool, Claude
Code or the plugin failing: first-run page, "Check again", `recheck`,
`checkSetup()`, and either a redraw or the core's window. Otherwise:
`startCore` with the first setup line, the core listens, waits for that
line and prints its address, the page reads the workspaces document and shows or withholds the new-task
control. "Check again" on the band: `recheck`, `checkSetup()`, a new line,
and the page reads the document again.

Start: the form posts to `POST /api/tasks`; the core refuses while an item
is `failing`, and otherwise hands the request to `niwa dispatch` as it
does today. For a listed kind the page has already asked `githubSignIn()`
on pick and asks once more before posting.

### The route test, the dry run and the walk script

`packaging/test-install.sh` already serves a package from a local folder
and installs it in a scratch home. It gains two kinds of run. A real run
fetches the tools' real installers, with a stand-in `claude` in the
scratch home that records its arguments and writes a plugin record; it
then runs the app's tool check under a launcher's environment (the
system's default `PATH`, no variable from the installing shell) and
expects every item to pass, compares the home folder before and after
with the README's list, and runs the route a second time expecting no
change. Stand-in runs point `BUNKI_TOOL_INSTALLER_BASE` at recording
scripts to cover one item failing, an old tool, a tool outside the search,
no `claude`, `--app-only`, an unsupported system, and the absence of
"bunki" in anything an installer received. Stand-ins for `sudo` and `gh`
record their arguments.

Where each kind runs matters. The stand-in runs execute nothing fetched
from another repository, and run wherever the install test runs today,
the release workflow's package jobs included. The real run executes the
tools' unpinned installers, so it never runs in a job whose output is
published or uploaded: it gets a CI job of its own, on Ubuntu and on
macOS, with a read-only token, that builds or downloads the package,
runs the route and uploads nothing. `release.yml` doesn't run it.

The dry run follows the README by hand in a private home folder with none
of bunki or the tools on the search path. The release the README names
doesn't exist until after the merge, so the dry run runs the branch's
`install.sh` with `BUNKI_DOWNLOAD_BASE` pointing at a package built from
the branch, and the record says so.

Claude Code's sign-in can't be created or copied for it, and the dry run
never uses the machine's own Claude Code configuration. Every step runs
with a private Claude Code configuration folder, which also shows the
window naming the missing sign-in (and, before #253, offering no start). The steps in the
window after that run with a stand-in `claude` that answers only the
version and the sign-in check, and they stop at the form ready for Start.
Pressing Start and the first task running are left to the timed walk, and
so is the elapsed time they're part of.

The window comes from a second build of the same commit with only the
port and the application id changed, so that it can run beside a bunki
already open on the machine. It's started directly with its data folder
given, since `open` would use the account's real home folder. The record
says which screens came from the stand-in, and a step the environment
can't run is listed as open with the reason. The record carries a
duration, the prompts shown and a guess column per step, and names the
system it didn't run on.

The walk script gives, for each system, the start state (a clean install,
Claude Code installed and signed in, git and curl present, none of bunki,
the tools or the plugin), the stopwatch start ("README opened") and stop
("the window lists the started task as running"), the points in between
(install finished, window open, workspace made, start pressed), and a
blank record with a time, a guess and a prompts column. The macOS record
has a line for whether the system refused to open the app as unverified.

### Findings for the tools

Written down, not built (R34):

- niwa's and shirabe's installers take no version; koto's does. The route
  can't pin the tools to versions bunki was tested with.
- None of the three publishes a checksum for its install script. The
  script is trusted as served over HTTPS from the tool's default branch;
  each then checks its binary against the release's checksums, but only
  warns and installs anyway when neither `sha256sum` nor `shasum` is there.
- With an install-folder override, niwa and shirabe write their `env` file
  in the folder's parent when the folder is named `bin`, and in the folder
  itself otherwise. koto writes its in the folder it's given, with the
  binary in `bin` under it, and that file names `bin` under `KOTO_HOME`, or
  `~/.koto`, whatever the override. So niwa and shirabe, given the same
  folder, overwrite each other's `env` file, and koto, given that folder
  too, overwrites the same file unless the folder is named `bin`: then
  theirs is in the parent and koto's is in the folder itself.

## Implementation Approach

The work lands as one pull request. The phases below are an order of work
inside it, each one a commit that leaves the tests passing. They're cut by
process boundary (the check, the core, the window, the form), then the
route, then the documents that describe the route, so that nothing is
written about a behavior before a test can run it.

### Phase 1: The search and the setup check

The widened search list and `checkSetup` with the sign-in check, with unit
tests against stand-in `claude` programs (exit 0, 1, 2, and one that
sleeps past the limit).

Deliverables:

- `desktop/src/main/toolkit.ts`, `desktop/src/main/setup.ts`
- `desktop/src/shared/toolcheck.ts` (words, fixes and `toSetupLine`)
- `desktop/test/toolkit.test.mjs`, a new `desktop/test/setup.test.mjs`
- one check by hand that a sign-in survives a `claude auth status` that is
  ended early. It needs a sign-in, so it wasn't shown: the dry run's record
  lists it as open, for the timed walk or a person to do

### Phase 2: The core's setup state

The flag, the line reader, the workspaces field and the start refusal,
tested in Go with lines fed on a pipe: each item id refused by name, an
`unknown` item accepted, a malformed line ignored, no flag meaning no
gate. The existing terminal-session end-to-end test and the allow-list
tests run unchanged.

Deliverables:

- `core/cmd/bunki-core/main.go`, `core/internal/api/start.go` and tests

### Phase 3: The window

The recheck channel on both pages, the first-run page's fixes and button,
the band and the withheld control. Depends on Phases 1 and 2.

Deliverables:

- `desktop/src/main/main.ts`, `desktop/src/main/core.ts`,
  `desktop/src/main/window.ts`, `desktop/src/preload/`, `desktop/src/shared/channels.ts`,
  `desktop/src/pages/tool-check.ts`
- `ui/src` (band, new-task control), `desktop/test/installed.test.mjs`

### Phase 4: The GitHub notice

The list, the run-as field, the `gh` check and the notice. Depends on
Phase 3 for the bridge.

Deliverables:

- `core/internal/skills`, `core/internal/api/start.go`
- `desktop/src/main/setup.ts`, `ui/src/NewTask.tsx` and tests
- a CI step that checks out shirabe at a pinned release tag for the list
  test

### Phase 5: The install route

The script's tool and plugin steps, `--app-only`, the result lines, and
the route test. Depends on Phase 1 for the search list both sides share.

Deliverables:

- `install.sh`, `packaging/test-install.sh`, the CI jobs that run it
- the parity test for the plugin check

### Phase 6: The README, the guides and the release check

Written after the route exists, so every command is one the route test
runs.

Deliverables:

- `README.md`, `docs/install/*.md`
- `scripts/check-readme-version.sh` and its test, the two workflow steps
- the tests that read the README and the guides, and the route test's
  comparison with the README's list, which is wired here because the list
  doesn't exist before

### Phase 7: The dry run and the walk script

Last, against the finished README. Each guess the dry run finds is
removed by a change in this pull request or listed as open with its
reason.

Deliverables:

- `docs/walks/RECORD-first-task-dry-run.md`, `docs/walks/WALK-first-task.md`

## Security Considerations

This design downloads and runs other projects' scripts, starts two more
programs from the app, and adds a channel into bunki-core, so each of the
usual dimensions applies.

### Scripts fetched and run by the install route

The route runs three install scripts fetched from niwa's, koto's and
shirabe's default branches. They aren't pinned to a commit and have no
published checksum, so whoever can push to one of those branches can run
code as the person installing. That is the same trust the route already
asks for: bunki's own script is piped from a release of the same
organization, and each tool's README tells people to pipe that same
script. What the route adds, it bounds:

- Each script is fetched with HTTPS required for the request and every
  redirect, from a fixed host and path, into the script's owner-only
  temporary folder, and is run only after the whole file has arrived, so a
  cut connection can't run half a script.
- None runs with administrator rights. On Ubuntu the route has just used
  `sudo` for the app's package, which leaves a cached credential a later
  script could use without a prompt; the route runs `sudo -k` straight
  after the package step and before it runs anything it fetched. On a
  machine where `sudo` never asks for a password, as on CI runners, that
  bounds nothing.
- `BUNKI_TOOL_INSTALLER_BASE` can point the fetch elsewhere. It accepts
  only an `https://` or `file://` address. A command line someone copies
  can set it, like any variable, so the script prints the address on a
  line of its own before it fetches anything from it and again in its
  closing lines.
- Each tool's script checks the binary it downloads against its release's
  checksums, when `sha256sum` or `shasum` is there to do it. bunki's script keeps checking the app's package against
  `checksums.txt` before installing it.

The plugin commands make Claude Code clone the shirabe marketplace and
install a plugin whose hooks run inside sessions. That is the same step
the install guides give today, now run for the person.

Residual risk, accepted and recorded as a finding for the tools: the
route installs whatever each tool's default branch and latest release hold
that day, with no pin and no checksum on the install scripts themselves,
and whatever the shirabe marketplace holds for the plugin. Whoever
approves this design is accepting that.

Because of it, the route test's real run is kept away from anything that
gets published: it runs in a CI job that uploads nothing, and never in
the release workflow's package jobs, where a fetched script could alter a
package before it's checksummed.

### Programs the app starts

`claude auth status` and `gh auth status` are started without a shell,
with fixed arguments and nothing from a page or a document on the command
line. Each is found on the `PATH` bunki builds, the same way
`claude --version` is found and run today, so a planted program earlier
on that `PATH` is no new exposure.

For `claude auth status` only the exit status is read. Its output, which
can name the account, is discarded: not parsed, logged or sent to a page.
It runs with the short environment a session gets, so the answer is about
the sign-in a session would have. bunki opens nothing in Claude Code's
stored sign-in and runs no command that signs in or out. Whether the
command contacts a server or renews a sign-in isn't documented, so bunki
doesn't stop it at five seconds: it stops waiting, reports "couldn't
tell", and lets the command finish, ending it only after a minute. An app
that quits before then leaves it running. That a
sign-in survives a status command ended that way takes one check by hand
with a sign-in. It hasn't been shown: the dry run's record lists it as
open, for the timed walk or a person to do.

`gh auth status` gets a short, fixed environment (`PATH`, `HOME`,
`USER`, `LOGNAME`, `TMPDIR`, the locale and `XDG_` variables), so no token in the app's environment
reaches it. It's passed `--no-refresh`, because `gh` warns that stopping
it during a token refresh can lose the sign-in, and never the option that
prints a token. A `gh` too old to know `--no-refresh` is run once more
without it; that such a `gh` doesn't refresh during a status check is an
assumption, stated in Decision 4. Its standard output is discarded; its error text is read
up to a fixed size for one marker (an unknown option) and dropped. The
page receives one of four words.

### The channels added

**Setup lines into bunki-core.** The write end of the core's standard
input belongs to the app's main process. Another process of the same user
can sometimes reach it (on Linux, through the core's entry under
`/proc`), and such a process can already start sessions with niwa
directly. The core treats each line as data it didn't write: a size
limit, a closed set of ids and states, bounded text, and a line outside
those dropped whole. Sentences and fix lines are shown as text by the
page and never run or interpreted as markup. The gate is a convenience
for the person, not a control against them: someone who can reach the
local start interface with the page's credential can also run niwa
directly. If no line arrives in five seconds the core starts with no
setup state and says so on its error stream; it doesn't hang.

**`recheck` and `githubSignIn` from the pages.** The core's page shows
text written by agents, so the handlers assume a page could misbehave.
They take no arguments. Each answers only a window's top frame at the
address the main process loaded into it. Each is single-flight: a call
made while a check is running joins that check and starts no second
process, and a call within two seconds of the last one finishing gets its
result, so a page can neither multiply login shells nor run them in a
tight loop. `recheck` gives the core's
page nothing back and the first-run page a report without the
environment, which never leaves the main process, as today.
`githubSignIn` gives back one word.

### Data

Nothing new is stored. The sign-in results live in memory, in the main
process and in bunki-core's setup state, and are gone when the app
stops. The install script's plugin check reads the one record the app
already reads and nothing else under Claude Code's configuration folder.

The dry-run record and the walk script are committed to a public
repository. The record names the system, the kind of machine and the
kind of network connection. It carries no user name, home-folder path,
host name, account name or address.

### The workflows

`scripts/check-readme-version.sh` receives the version as an argument,
checks it against the release-version pattern before using it, and never
evaluates it. The version read from the README has to be a plain
`<major>.<minor>.<patch>` before its numbers are compared. The workflow
steps pass the version being released through an environment variable,
not by writing it into the step's script. The CI step that checks out
shirabe for the list test uses a release tag, keeps no credential, and
only lists directory names; nothing from the checkout is run. The route
test's real run executes the tools' installers on a CI runner in a job
that holds no secret but the workflow's read-only token.

### Not applicable

Nothing here opens a network listener, changes file permissions outside
what the installers already do, or widens what bunki-core may run.

## Consequences

### Positive

- One command takes a clean machine to a window that opens straight into
  the app, and the same command repairs a machine that's missing one tool.
- The window gets out of its own first-run page, and a lapsed sign-in is
  named before a session stalls on it, without hiding anything.
- bunki-core's refusal covers its local interface, not only the form.
- A launcher start finds the tools whatever the login shell is.
- The README's version, command, file list and address are each held by a
  test or a workflow step.

### Negative

- The route edits shell startup files, through the tools' installers. The
  install script's promise of not doing so now needs `--app-only`.
- Tool versions are whatever each tool's latest release is on the day. A
  tool release that breaks bunki reaches newcomers before bunki reacts.
- The script runs three more scripts fetched from other repositories'
  default branches.
- An older copy of a tool earlier on the search path than the tool's own
  folder isn't replaced by the tool's installer, so that item fails.
- The list of pull-request kinds is kept by hand and can fall behind
  shirabe.
- `gh auth status` reports a stored sign-in it couldn't verify (no
  network, say) the same way as none, so the notice can show for someone
  who is signed in.
- Where perl or its JSON reader is missing, the script's plugin check
  falls back to a text match, narrower than the app's reading of the same
  record.
- Every later minor or major release, and every prerelease, needs a README
  change merged before it. After a patch release the README names an earlier
  release than the latest.
- The real route test downloads from the network in CI.

### Mitigations

- The README lists the startup files before the first command, and
  `--app-only` is documented beside it.
- A failed item prints the exact command and the window repeats it; the
  three tool findings are recorded for their projects.
- The shadowed-tool failure names the older file's path.
- The list test fails when a listed kind disappears from shirabe, and the
  limitation is stated in the requirements.
- The notice never refuses: with it showing, Start starts the session.
  Its words don't cover that case, though. It says "gh isn't signed in" to
  someone whose sign-in `gh` couldn't verify.
- A parity test feeds the same plugin records to the script's check and
  the app's, and when they'd differ the window still shows the commands.
- `prepare-release.yml` fails before a tag exists, with the line to change.
- The stand-in runs of the route test need no network; only the one real
  run does.
