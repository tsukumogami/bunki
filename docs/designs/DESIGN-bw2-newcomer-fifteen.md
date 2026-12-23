---
schema: design/v1
status: Draft
problem: |
  bunki's install script brings the app alone, its tool search doesn't cover
  the folders niwa, koto and shirabe install into, its first-run page can't
  check again or look at the Claude Code sign-in, and bunki-core, the only
  place a start can be refused, may run nothing but niwa and koto. A newcomer
  following the README therefore can't reach a running task without guessing,
  and nothing warns them about a missing GitHub sign-in before a pull-request
  task fails on it.
upstream: docs/prds/PRD-bw2-newcomer-fifteen.md
---

# DESIGN: A newcomer's first fifteen minutes

## Status

Draft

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
only `PATH`, `HOME`, the locale variables, the `XDG_` variables and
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
a release process that refuses a tag the README doesn't name, one
recommended route per system with every changed file listed before the first
command, and steps that continue to a first plain request in a workspace
made from a public repository that clones without a credential. A dry run of
those steps in a private home folder and a walk script under `docs/walks/`
close the loop: the dry run must come in under fifteen minutes with the
machine-wait steps under five, and the script fixes the start state and the
stopwatch points for the person who times it later.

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

Not written yet: a later /design phase replaces this line.

## Decision Outcome

Not written yet: a later /design phase replaces this line.

## Solution Architecture

Not written yet: a later /design phase replaces this line.

## Implementation Approach

Not written yet: a later /design phase replaces this line.

## Security Considerations

Not written yet: a later /design phase replaces this line.

## Consequences

Not written yet: a later /design phase replaces this line.
