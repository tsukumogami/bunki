---
schema: prd/v1
status: Draft
problem: |
  A newcomer with Claude Code installed and signed in can't get from bunki's
  README to a task running in the window without guessing. The README says
  there's no release, every install route brings the app without the tools it
  runs on, the README stops before the first task, and the window's first-run
  check misses the Claude Code sign-in and the GitHub sign-in a pull-request
  task needs. Nobody has written down how the walk is timed.
goals: |
  Following only the README on a clean Ubuntu 24.04 or macOS 15 machine, a
  newcomer has a task running in the window within fifteen minutes. The window
  names anything still missing, with the command that fixes it, before it
  starts a session, and a person who did none of this work has a script for
  timing the walk.
upstream: docs/briefs/BRIEF-bw2-newcomer-fifteen.md
---

# PRD: A newcomer's first fifteen minutes

## Status

Draft

## Problem Statement

Someone who has never used bunki, niwa, koto or shirabe, and who has Claude
Code installed and signed in, should be able to read bunki's README and have a
task running in the window fifteen minutes later. Today that takes knowledge
the README doesn't hold.

The README's status paragraph says there's no release yet, while the releases
page carries a series of them with packages for Ubuntu and macOS. A newcomer
who reads past that finds six install routes under "Pick a route", two of
them switched off, and none recommended. Every route installs the app alone.
niwa, koto, shirabe and the shirabe plugin for Claude Code are named as
things bunki needs, with minimum versions, and no route says how to get
them; the install script checks for niwa at the end and mentions the rest in
one sentence.

The README also ends at the install. A fresh window can't start a task until
a workspace exists, and making one needs a repository address in a form the
window accepts. The README says nothing about opening the app, making a
workspace or starting a first task.

When a tool is missing, the window opens on a page that lists it beside its
project's front page, as plain text, and tells the person to quit and open
bunki again once they've fixed it. That page doesn't look at the Claude Code
sign-in, so a session can start and stall on a sign-in nobody mentioned. A
task that ends by opening a pull request needs a GitHub sign-in the window
never looks for, and the newcomer learns that from a failed step inside the
task.

Nobody has measured the walk either. There's no written start state, no
agreed points for the stopwatch, and no record of which steps need a guess.

## Goals

- A newcomer who follows the README from top to bottom reaches a running
  task in the window within fifteen minutes on Ubuntu 24.04 and on macOS 15,
  without opening another project's documentation.
- Nothing the newcomer installs surprises them: the README says what it will
  put on the machine, and what it will change, before the first command.
- When something is missing or too old the first time the window opens, the
  window says which thing and which command fixes it, and starts no session
  until everything is there.
- A newcomer about to start a task that opens a pull request, with no GitHub
  sign-in the task could use, hears about it from the window before the task
  starts.
- The person who later times the walk has a script that fixes the start
  state, the stopwatch points and the record, so two people timing it measure
  the same thing.

## User Stories

**A newcomer on a clean machine.** As a developer with Claude Code installed
and signed in and none of bunki's tools, I want the README to tell me the
current release, one way to install it on my system, and how to start my
first task, so that I reach a running task without reading four other
READMEs.

**A newcomer who skipped a step.** As a developer who installed the app but
is missing a tool, the plugin or the Claude Code sign-in, I want the window to
name each missing thing with the command that fixes it and to check again
when I ask, so that I can fix it and start without guessing or reinstalling.

**A newcomer whose task would open a pull request.** As a developer with
everything installed and no GitHub sign-in, I want the window to tell me the
sign-in is missing before I start a task that ends in a pull request, so that
I sign in first or pick another kind of task and don't find out from a failed
step.

**A person with sessions already running.** As someone who starts sessions
from a terminal, I want those sessions to keep showing in the window and to
stay drivable there whatever the first-run check finds about my sign-ins, so
that a lapsed sign-in doesn't hide work that's already running.

**The person timing the walk.** As someone who didn't write the README and
has never installed bunki, I want a walk script with the start state for each
system, the stopwatch points and a record to fill in, so that my timing says
whether fifteen minutes holds and where a guess was needed.

## Requirements

"The tools" below means niwa, koto and shirabe. "The plugin" means the
shirabe plugin for Claude Code, installed at user scope. "The recommended
route" is the one install route per system that the README puts first.

### The README

- **R1.** The README's status names the latest published release by version
  and links to it. It carries no statement that there is no release.
- **R2.** The repository has an automated check that fails when the version
  the README names differs from the version being released, so the status
  can't fall behind again unnoticed.
- **R3.** The README states the prerequisites before any install step:
  Ubuntu 24.04 or macOS 15, Claude Code installed and signed in, and git and
  curl on the machine. For each prerequisite a person might lack, it gives
  the command or the link that provides it.
- **R4.** Before the first install command, the README lists everything the
  recommended route puts on the machine (the app, the three tools and the
  plugin), where each lands, and every file outside those places that the
  route changes, shell startup files included. What it lists is what the
  route does.
- **R5.** The README gives one recommended route per system and presents it
  first. Other routes stay available and are marked as alternatives.
- **R6.** The README continues past the install to a first running task:
  opening the app, making a workspace, and starting a task. It names a public
  repository address a newcomer can type into the workspace form as written,
  one that clones without any credential.
- **R7.** Every command in the README's recommended path can be copied and
  run as written. No step asks the newcomer to choose a file, a version or
  an architecture.
- **R8.** The README describes only what the latest published release does.
  The README change and the release that carries the matching install
  behavior reach readers together.

### The install path

- **R9.** The recommended route on each system installs the app, the three
  tools at or above the minimum versions the app declares, and the plugin.
  A newcomer who runs it on a machine that meets R3 and then opens the
  window sees no first-run page.
- **R10.** After the recommended route finishes, the app finds each tool
  from a launcher start, not only from a terminal that has re-read its
  startup files.
- **R11.** The route gets each tool and the plugin by a public means any
  person or program could use: the tool's own published install method and
  Claude Code's documented plugin commands. Nothing in niwa, koto, shirabe
  or tsuku changes, and none of them is told that bunki is the caller.
- **R12.** The route never touches the Claude Code sign-in or a GitHub
  sign-in.
- **R13.** When the route can't install one of the tools or the plugin, it
  says which one failed and prints the command a person can run for that
  one, it still installs the app, and it exits with a non-zero status.
- **R14.** A tool that's already present at or above the minimum version is
  left as it is. Running the route a second time changes nothing and exits
  with status zero.
- **R15.** The route offers a way to install the app alone, for a person who
  manages the tools themselves, and the install guide documents it.
- **R16.** The route ends by printing what it installed, what it skipped,
  and the next step in the README.
- **R17.** The install guides for the alternative routes say how to get the
  tools and the plugin, by the same public means as R11, in place of naming
  minimum versions alone.

### The first-run check

- **R18.** The check covers niwa, koto, shirabe, Claude Code, the plugin and
  the Claude Code sign-in. For each one that's missing or too old, the
  window names it and shows, as text that can be copied, the command that
  fixes it. For the sign-in that command is `claude auth login`.
- **R19.** bunki reads the Claude Code sign-in state only through a means
  Claude Code documents for other programs. It never reads, writes or
  refreshes the stored sign-in, and it never signs anybody in or out.
- **R20.** While any item in R18 is missing or too old, the window offers no
  way to start a session, and a start request made any other way is refused
  with a message naming what's missing.
- **R21.** The window can run the check again without being quit. When the
  second check finds everything present, the person can start a task in the
  same window.
- **R22.** A missing Claude Code sign-in, or a missing GitHub sign-in, never
  hides sessions that already exist and never stops the person from driving
  them. Sessions started from a terminal keep showing in the window and stay
  drivable there, and sessions keep running when the window closes.
- **R23.** When bunki can't tell whether Claude Code is signed in (the
  installed Claude Code offers no documented way, or the check fails to
  run), the window says it couldn't tell, shows the sign-in command, and
  doesn't refuse to start a session for that reason alone.

### The GitHub sign-in notice

- **R24.** bunki keeps its own list of the kinds of task that end by opening
  a pull request. No other tool is changed to supply it.
- **R25.** When the person picks a kind of task on that list and the session
  the window would start has no GitHub sign-in to use, the window says so
  before the task starts, and shows the command that signs in.
- **R26.** The notice in R25 doesn't refuse the start. The person can sign
  in and start, pick another kind of task, or start anyway.
- **R27.** bunki decides whether a GitHub sign-in exists by a check that
  changes nothing and prints no credential, and it judges the sign-in from
  the started session's side: a credential present only in the window's own
  environment, which the session wouldn't receive, doesn't count.

### The dry run and the walk script

- **R28.** A dry run of the README's recommended path is carried out in a
  private home folder with none of bunki, niwa, koto or shirabe on the
  search path, on at least one of the two systems. Its record lists each
  step, what happened, and each step where a guess was needed. The record
  says which system it ran on and which it didn't.
- **R29.** Every guess the dry run records is either removed by a README or
  install change in the same work, or listed in the record as still open
  with the reason.
- **R30.** Where the dry run or the design finds that the install path needs
  something a tool doesn't offer publicly, the gap is written down as a
  finding with the tool's name and what's missing. It isn't built here.
- **R31.** A walk script is committed beside the existing walk documents. It
  gives, per system: the exact start state, the point where the stopwatch
  starts, the point where it stops, the points timed in between, and a
  record a person fills in with a time for each point and a column for
  guesses.
- **R32.** The walk script fixes these terms. The start state is a clean
  install of the system with Claude Code installed and signed in, git and
  curl present, and no bunki, niwa, koto, shirabe or plugin. The stopwatch
  starts when the person opens the README. It stops when the window lists
  the task they started as running.
- **R33.** The walk script names the task to start: a plain request in a
  workspace made from the public repository the README names. It needs no
  GitHub account and no GitHub sign-in.

### Non-functional

- **R34.** On a machine that meets the start state, the recommended path
  from README to running task fits inside fifteen minutes of wall-clock
  time, every prompt the system shows on that path included.
- **R35.** The recommended route on macOS is one on which the system's
  refusal to open an unverified app doesn't appear. On Ubuntu it asks for
  nothing beyond the administrator password the app's own package needs.
  The README names each prompt the route shows.
- **R36.** Every download on the recommended route is checked against a
  published checksum before it's used, wherever the publisher provides one.
- **R37.** Committed text follows the repository's writing rules and names
  no resource a public reader can't open.

## Acceptance Criteria

### The README

- [ ] `README.md` contains no sentence saying there's no release, and the
      version it names equals the latest published release when the change
      merges.
- [ ] An automated check in the repository fails when run with a release
      version that differs from the version the README names, and passes
      when they match.
- [ ] The README has a prerequisites list ahead of the first install
      command that names the two systems, Claude Code installed and signed
      in, git and curl.
- [ ] Ahead of the first install command the README lists the app, niwa,
      koto, shirabe and the plugin, the folder each lands in, and every
      shell startup file the route changes. An automated test of the route
      in an empty home folder finds no changed file outside that list.
- [ ] The install section puts one route first per system and labels the
      rest as alternatives.
- [ ] The README has steps for opening the app, making a workspace with a
      named public repository address, and starting a task. Typing that
      address into the workspace form as written makes a workspace on a
      machine with no GitHub credential.
- [ ] No step on the recommended path contains a placeholder the newcomer
      has to fill in.
- [ ] The pull request that changes the README states which release
      carries the install behavior it describes, and the README isn't
      merged ahead of that release being available.

### The install path

- [ ] An automated test runs the recommended route in an empty home folder
      with none of the tools on the search path, then runs the app's own
      tool check with a launcher-style environment, and the check reports
      niwa, koto and shirabe present at or above the minimums.
- [ ] The same test, with a stand-in `claude` on the search path that
      records its arguments, shows the route ran the documented commands
      that add the shirabe marketplace and install the plugin at user
      scope, and ran no sign-in or sign-out command.
- [ ] No file under the niwa, koto, shirabe or tsuku repositories changes,
      and the route passes no argument or variable to a tool's installer
      that names bunki.
- [ ] With one tool's download made to fail, the route prints that tool's
      name and a command for installing it, leaves the app installed, and
      exits non-zero.
- [ ] A second run of the route in the same home folder exits zero and
      leaves the tools' files unchanged.
- [ ] A documented option installs the app alone; with it the test finds
      the app installed and none of the tools fetched.
- [ ] The route's last lines list what was installed and what was skipped,
      and point to the README's next step.
- [ ] Each guide under `docs/install/` for an alternative route contains
      the commands that install the three tools and the plugin.

### The first-run check

- [ ] With each of niwa, koto, shirabe, Claude Code and the plugin missing
      or too old in turn, the page names that item and shows a command, not
      only a project address.
- [ ] With all tools and the plugin present and Claude Code reporting that
      it isn't signed in, the window names the sign-in as missing and shows
      `claude auth login`.
- [ ] In that state the window shows no control that starts a task, and a
      start request sent to the app's start interface is refused with a
      message that names the sign-in.
- [ ] After the missing item is fixed, using the window's check-again
      control, without quitting, leads to a window where a task can be
      started.
- [ ] With Claude Code not signed in and a session already started from a
      terminal, the window lists that session and a message sent to it from
      the window is delivered.
- [ ] With a Claude Code that gives no answer to the sign-in check, the
      window says it couldn't tell, shows `claude auth login`, and still
      lets a task start.
- [ ] A test asserts bunki opens no file in Claude Code's credential
      storage and runs no command that signs in or out.

### The GitHub sign-in notice

- [ ] The repository contains bunki's list of task kinds that open a pull
      request, with a test that fails when a listed kind isn't among the
      kinds the window offers.
- [ ] With no GitHub sign-in the session could use, picking a listed kind
      shows the notice and the sign-in command before any task starts;
      picking an unlisted kind shows no notice.
- [ ] With the notice showing, the person can still start the task.
- [ ] With a GitHub token set only in the window's environment and no
      stored sign-in, the notice still shows for a listed kind.
- [ ] The GitHub check's command line contains no option that prints a
      token, and a test shows nothing the check returns is written to the
      window or a log beyond signed-in or not.

### The dry run and the walk script

- [ ] A committed dry-run record lists every step of the README's
      recommended path with its result and a guess column, names the system
      it ran on, and names the system it didn't.
- [ ] Each guess in the record is marked as removed, with the change that
      removed it, or as open, with a reason.
- [ ] Each gap found in a tool is written as a finding naming the tool and
      what's missing, and no commit in this work touches that tool.
- [ ] A walk script exists under `docs/walks/` with, for Ubuntu 24.04 and
      for macOS 15, a start state, a stopwatch start, a stopwatch stop, the
      points in between, and a blank record with a time column and a guess
      column.
- [ ] The script's start state for each system lists Claude Code installed
      and signed in, git and curl present, and bunki, niwa, koto, shirabe
      and the plugin absent. Its clock starts at "README opened" and stops
      at "the window lists the started task as running", and the task it
      names is a plain request in a workspace made from the README's public
      repository.
- [ ] The dry-run record's times for the steps a machine performs add up to
      less than fifteen minutes, and the record says a person's timed walk
      is still owed.
- [ ] The README names the administrator password prompt on Ubuntu, and the
      macOS section of the dry-run record or the walk script has a line for
      recording whether any system prompt about an unverified app appeared.

## Out of Scope

- The timed walks themselves and finding newcomers to do them. A person who
  did none of this work runs them later with the walk script.
- Signing or notarizing the packages. They stay unsigned on Ubuntu and
  ad-hoc signed on macOS.
- An installer program, or tools bundled inside the app. niwa, koto and
  shirabe stay separate programs installed by their own means.
- Sessions bunki runs itself. The newcomer's task is a niwa session started
  from the window.
- Any change to niwa, koto, shirabe or tsuku.
- Signing the person in to Claude Code or GitHub.
- Passing a GitHub credential from the window into a session. The notice
  reports what the session would have; it doesn't change it.
- Telling the person about a missing GitHub sign-in for a plain request.
  A plain request can open a pull request too, and the window can't know
  that from the request.
- Curating or renaming the kinds of task the window offers.
- Turning the switched-off install routes back on.

## Known Limitations

- The list in R24 is kept by hand. A new kind of task that opens a pull
  request gets no notice until someone adds it.
- R34 can only be shown in full by a person's timed walk. The dry run gives
  the machine's share of the time and nothing about reading and typing.
- Parts of the fifteen minutes sit outside the newcomer's control: the size
  of the repository they clone, the network, and how long niwa takes to set
  up a session.
- Whether macOS 15 shows no prompt for an app fetched by the recommended
  route rests on the install guide's account, with no recorded first open
  on that system. The walk script records it.
- A Claude Code older than the app's minimum is already reported as too
  old; R23 covers a Claude Code that meets the minimum yet can't report its
  sign-in.

## Decisions and Trade-offs

**What the README asks a newcomer to install.** Decided: the app, niwa, koto,
shirabe and the plugin, by one recommended route per system, with Claude
Code, git and curl as stated prerequisites. The alternatives were to add a
package manager as a fifth thing to install first, or to list separate
commands for each tool. A package manager adds a program the newcomer didn't
come for, with its own startup-file changes, and on Ubuntu its copy of the
app runs without the browser sandbox. Separate commands leave five places to
go wrong and are what the newcomer has today. The GitHub command-line
program is not on the list: only a task that opens a pull request needs it,
and the notice covers that case.

**Whether the task has to reach GitHub inside the fifteen minutes.**
Decided: no. The timed task is a plain request in a workspace cloned from a
public repository, which needs no GitHub account or sign-in. Requiring a
pull request inside the time would add an account, a sign-in and a
repository the newcomer can push to, none of which the README can provide,
and would time GitHub more than bunki. The cost is that the walk doesn't
show a pull-request task working for a newcomer; the notice is tested on its
own.

**Whether an unsigned package's warning is inside the fifteen minutes.**
Decided: every prompt the recommended route shows is inside the time, and
the recommended route is chosen so the macOS refusal for an unverified app
doesn't appear on it. Warnings on the alternative routes are outside the
timed walk, since the walk follows the README's first route. Excluding
prompts from the clock would make the number easier to hit and less honest.

**Git and curl are prerequisites, not installed by the README.** Decided:
the start state includes them. On macOS, git arrives with Apple's developer
tools, a download that can take longer than the whole walk and that no
README step can shorten. The alternative, starting the clock without them,
would measure that download. This one is an assumption a person may want to
overrule: the milestone's wording says only "with Claude Code installed and
signed in".

**The check withholds starting, not the session list.** Decided: a missing
sign-in stops new sessions and nothing else. The alternative was to treat
the sign-in like a missing tool and keep the whole window closed. That
would hide sessions started from a terminal whenever a sign-in lapsed,
which this work must not do.

**The GitHub notice warns and doesn't refuse.** Decided: the person can
start anyway. bunki's view of the sign-in can be wrong, and a task on the
list may finish without reaching GitHub. Refusing was the alternative; it
would block work on a guess.

**An unknown sign-in state doesn't block.** Decided: when bunki can't tell,
it says so and lets the person start. Refusing on "unknown" would lock out a
person whose Claude Code is signed in by a means the check doesn't
understand.

**Where the stopwatch starts and stops.** Decided: README opened to task
listed as running. Starting at the first command would leave out reading
and choosing, which is where a newcomer loses time today. Stopping at the
task's first output would add the model's response time, which bunki
doesn't control.
