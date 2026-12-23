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

Terms used below:

- **The tools**: niwa, koto and shirabe.
- **The plugin**: the shirabe plugin for Claude Code, installed at user
  scope.
- **The recommended route**: the one install route per system that the
  README puts first. There are two, one for Ubuntu 24.04 and one for
  macOS 15, and every requirement about "the recommended route" holds for
  both.
- **A launcher start**: the app started from the desktop launcher (the
  application menu on Ubuntu, Launchpad or Finder on macOS), so that no
  terminal the person has open passes its environment to the app.
- **A usable GitHub sign-in**: a sign-in stored on the machine by the GitHub
  command-line program, `gh`, which a session started from the window can
  read. A token held only in an environment variable doesn't count, because
  the window doesn't hand its environment to the sessions it starts.

### The README

- **R1.** The README's status names a release by version and links to the
  releases page. It carries no statement that there is no release. When the
  README change merges, the version it names is the latest published
  release.
- **R2.** The release process includes an automated check that compares the
  version being tagged with the version the README names in the tagged
  commit, and fails the release when they differ. Bumping the README's
  version is therefore part of preparing each later release.
- **R3.** The README states the prerequisites before any install step:
  Ubuntu 24.04 on x86-64, or macOS 15 on Apple silicon or Intel; Claude Code
  installed and signed in; git and curl on the machine. For Claude Code it
  links to Claude Code's install page. For git and curl it gives the command
  that installs them on each system.
- **R4.** Before the first install command, the README lists everything the
  recommended route puts on the machine (the app, the three tools and the
  plugin), where each lands, and every file outside those places that the
  route changes, shell startup files included. What it lists is what the
  route does.
- **R5.** The README gives one recommended route per system and presents it
  first. Other routes stay available and are marked as alternatives.
- **R6.** The README continues past the install to a first running task:
  opening the app, making a workspace, and starting a task. It names one
  public repository address a newcomer can type into the workspace form as
  written, one that clones without any credential.
- **R7.** Each step on the README's recommended path gives exactly one
  command or one action for the reader's system, with nothing to fill in
  and no choice of file, version or processor type. Each command runs as
  printed.
- **R8.** The README's recommended path describes only behavior present in
  the release the README names. The install and first-run behavior is
  released first, or in the release cut from the same merge as the README
  change; the README never sits on the default branch describing behavior
  that no published release has for longer than that one release takes to
  publish.

### The install path

- **R9.** The recommended route installs the app, the three tools at or
  above the minimum versions the app declares, and the plugin. A newcomer
  who runs it on a machine that meets R3 and then opens the window sees no
  first-run page.
- **R10.** After the recommended route finishes, the app finds each tool on
  a launcher start, with no terminal opened or startup file re-read in
  between.
- **R11.** The route gets each tool and the plugin by a public means any
  person or program could use: the tool's own published install method and
  Claude Code's documented plugin commands. Nothing in niwa, koto, shirabe
  or tsuku changes, and none of them is told that bunki is the caller.
- **R12.** The route never touches the Claude Code sign-in or a GitHub
  sign-in, and runs no `gh` command.
- **R13.** When the route can't install one of the tools or the plugin, it
  still installs the app and attempts every remaining item. It then says
  which items failed, prints for each the command a person can run to
  install that one, and exits with a non-zero status.
- **R14.** A tool the app's own search would find, at or above the minimum
  version, is left as it is, wherever it's installed, and reported as
  skipped. A tool that's present but older than the minimum is installed
  afresh by the tool's own method and reported as updated. Running the
  route a second time changes no file it installed or edited and exits with
  status zero.
- **R15.** The route offers a documented option that installs the app
  alone, for a person who manages the tools themselves.
- **R16.** The route ends by printing what it installed, updated and
  skipped, and the next step in the README.
- **R17.** The install guide for each alternative route that is switched on
  says how to get the tools and the plugin, by the same public means as
  R11, in place of naming minimum versions alone.
- **R18.** On a system or processor type outside R3, the route stops with a
  message naming what it found and what it supports, before changing
  anything.

### The first-run check

- **R19.** The check runs every time the window opens and every time the
  person asks for it again (R22). It covers niwa, koto, shirabe, Claude
  Code, the plugin and the Claude Code sign-in.
- **R20.** For each item that fails the check, the window names it and
  shows what to do as text that can be selected and copied:
  - niwa, koto or shirabe missing or older than the minimum: that tool's
    own published install command;
  - the plugin missing: the two documented Claude Code commands that add
    the shirabe marketplace and install the plugin at user scope;
  - Claude Code missing or older than the minimum: the address of Claude
    Code's install page;
  - Claude Code not signed in: `claude auth login`.
- **R21.** bunki learns the Claude Code sign-in state only by running the
  status command Claude Code documents for that purpose,
  `claude auth status`, and reading its exit status. It never opens Claude
  Code's stored sign-in, never runs a command that signs in or out, and
  never signs anybody in.
- **R22.** The window has a control that runs the check again without the
  app being quit. When that check finds everything present, the person can
  start a task in the same window.
- **R23.** While the most recent check found any item in R19 failing, the
  window shows no control that starts a session, and bunki refuses any
  start request it receives, from the new-task form or from its own local
  start interface, with a message naming what failed.
- **R24.** A Claude Code that isn't signed in never hides sessions that
  already exist and never stops the person from driving them: with the
  tools and the plugin present, the window lists sessions and delivers
  messages to them whatever the sign-in state. When a tool or the plugin is
  missing, the window may stay on its first-run page as it does today; this
  work doesn't require the session list in that state, and must not make
  that page appear in any case where it doesn't appear today.
- **R25.** Sessions started from a terminal keep showing in the window and
  stay drivable there, and sessions keep running when the window closes,
  exactly as before this work.
- **R26.** When bunki can't tell whether Claude Code is signed in, the
  window says it couldn't tell, shows `claude auth login`, and doesn't
  refuse to start a session for that reason. "Can't tell" means one of: the
  status command exits with a status other than 0 or 1, it gives no result
  within five seconds, or it can't be run at all.

### The GitHub sign-in notice

- **R27.** bunki keeps its own list of the kinds of task that end by opening
  a pull request. No other tool is changed to supply it.
- **R28.** When the person picks a kind of task on that list, the window
  checks for a usable GitHub sign-in before the task starts and shows a
  notice in three cases:
  - `gh` isn't installed: the notice says so, gives the address of the
    GitHub command-line program's install page, and gives `gh auth login`
    as the command to run afterwards;
  - `gh` is installed and reports no sign-in: the notice says so and gives
    `gh auth login`;
  - the check can't be completed within five seconds or fails some other
    way: the notice says bunki couldn't tell, and gives `gh auth login`.

  With a usable sign-in, no notice shows. For a kind of task not on the
  list, no check runs and no notice shows.
- **R29.** The notice doesn't refuse the start. The person can sign in and
  start, pick another kind of task, or start anyway.
- **R30.** The check for a GitHub sign-in changes nothing on the machine,
  never asks `gh` to print a token, and keeps nothing from `gh`'s reply
  beyond which of the cases in R28 applies.
- **R31.** The notice affects only the task about to start. It never hides
  or changes sessions that already exist.

### The dry run and the walk script

- **R32.** A dry run of the README's recommended path is carried out in a
  private home folder with none of bunki, niwa, koto or shirabe on the
  search path, on at least one of the two systems. Its record lists each
  step, what happened, how long it took, each prompt the system showed, and
  each step where a guess was needed. The record names the system, the
  machine and the network connection it ran on, and names the system it
  didn't run on.
- **R33.** Every guess the dry run records is either removed by a README or
  install change in the same work, or listed in the record as still open
  with the reason.
- **R34.** Where the dry run or the design finds that the install path needs
  something a tool doesn't offer publicly, the gap is written down as a
  finding with the tool's name and what's missing. It isn't built here.
- **R35.** A walk script is committed under `docs/walks/`. It gives, per
  system: the exact start state, the point where the stopwatch starts, the
  point where it stops, the points timed in between, and a record a person
  fills in with a time for each point, a column for guesses and a column
  for prompts the system showed.
- **R36.** The walk script fixes these terms. The start state is a clean
  install of the system with Claude Code installed and signed in, git and
  curl present, and no bunki, niwa, koto, shirabe or plugin. The stopwatch
  starts when the person opens the README. It stops when the window lists
  the task they started as running.
- **R37.** The walk script names the task to start: a plain request in a
  workspace made from the public repository the README names. It needs no
  GitHub account and no GitHub sign-in.

### Non-functional

- **R38.** On a machine that meets the start state, the recommended path
  from README to running task fits inside fifteen minutes of wall-clock
  time, every prompt the system shows on that path included. Of that, the
  steps that wait on the machine (downloads, installs, the workspace's
  clone, and the time from pressing start to the task showing as running)
  take under five minutes in the dry run.
- **R39.** The recommended route on Ubuntu asks the person for nothing
  beyond the administrator password the app's own package needs, and the
  README says so. On macOS the route is chosen so that the system's refusal
  to open an unverified app is not expected on it; the walk on macOS
  records whether it appeared.
- **R40.** The route checks each file it downloads for the app against the
  release's published checksums before using it, and stops with a non-zero
  status, naming the file, on a mismatch. The tools' downloads are checked
  by the tools' own install methods.
- **R41.** Committed documents pass the repository's document checks, and
  every link in the README, the install guides and the walk script opens
  without a sign-in.

## Acceptance Criteria

"The route test" below is an automated test that runs the recommended
route in an empty home folder with none of the tools on the search path. It
runs in CI on Ubuntu 24.04 and on macOS, and every criterion that names it
holds on both. In it, "the app is installed" means what the repository's
existing install test already asserts for that system.

### The README

- [ ] `README.md` contains no sentence saying there's no release; it names
      a version and links to the releases page; and when the change merges
      that version equals the latest published release.
- [ ] The release workflow has a step that fails when the tag's version
      differs from the version the README names, shown by a test that runs
      the step's check once with a matching version (passes) and once with
      a different one (fails).
- [ ] Ahead of the first install command, the README has a prerequisites
      list naming Ubuntu 24.04 on x86-64, macOS 15 on Apple silicon or
      Intel, Claude Code installed and signed in with a link to its install
      page, and git and curl with the command that installs them on each
      system.
- [ ] Ahead of the first install command, the README lists the app, niwa,
      koto, shirabe and the plugin, the folder each lands in, and every
      shell startup file the route changes. The route test compares the
      home folder before and after and finds no new or changed file outside
      the places that list names.
- [ ] The install section puts one route first per system and labels every
      other route as an alternative.
- [ ] The README has steps for opening the app, making a workspace with one
      named public repository address, and starting a task. A test submits
      that address, exactly as the README prints it, to the workspace form's
      own input check and it's accepted; and the address clones with
      `git clone` in an environment holding no GitHub credential.
- [ ] Each step on the README's recommended path has one command or action
      per system, with no placeholder and no "or" between alternatives. A
      test extracts the install command for each system from the README and
      fails when it differs from the command the route test runs.
- [ ] The pull request that changes the README names the release that
      carries the behavior it describes. Once that release is published,
      the latest published release equals the version the README names.

### The install path

- [ ] After the route test's run, the app is installed, and the app's own
      tool check, run with the environment a launcher start gives it (the
      system's default search path, no variable from the installing shell),
      reports niwa, koto and shirabe present at or above the minimums.
- [ ] In the route test, a stand-in `claude` that records its arguments
      shows the route ran the documented commands that add the shirabe
      marketplace and install the plugin at user scope, and ran no
      `claude auth` command. A stand-in `gh` that records its arguments
      shows the route never ran it.
- [ ] No file under the niwa, koto, shirabe or tsuku repositories changes,
      and the route passes no argument or variable naming bunki to a tool's
      installer.
- [ ] With one tool's download made to fail, the route prints that tool's
      name and a command for installing it, installs the app and the other
      two tools, and exits non-zero.
- [ ] With the stand-in `claude` made to fail the plugin install, the route
      names the plugin, prints the two plugin commands, installs the app
      and the tools, and exits non-zero.
- [ ] With a tool already on the search path at the minimum version, the
      route leaves that tool's file unchanged and its closing lines list
      the tool as skipped. With that tool one version below the minimum,
      the route installs it and lists it as updated.
- [ ] A second run of the route in the same home folder exits zero, and a
      comparison of the home folder before and after it shows no changed
      file.
- [ ] With the documented app-only option, the app is installed, no tool
      download is attempted, and the stand-in `claude` is never run.
- [ ] The route's closing lines list each of the app, the three tools and
      the plugin as installed, updated or skipped, and name the README's
      next step.
- [ ] Each guide under `docs/install/` for a switched-on alternative route
      contains the commands that install the three tools and the plugin.
- [ ] Run with the system reported as an unsupported one, the route prints
      what it found and what it supports, exits non-zero, and the home
      folder is unchanged.
- [ ] With an app download altered so its checksum doesn't match, the route
      names the file, exits non-zero, and the app is not installed.

### The first-run check

- [ ] With each of niwa, koto and shirabe missing, and again with each
      older than its minimum, the page names that tool and shows the tool's
      published install command as selectable text.
- [ ] With the plugin missing, the page shows the two plugin commands. With
      Claude Code missing or older than its minimum, the page shows the
      address of Claude Code's install page.
- [ ] With all tools and the plugin present and a stand-in `claude` whose
      `auth status` exits 1, the window names the Claude Code sign-in as
      missing and shows `claude auth login`.
- [ ] In each failing state above, the window shows no control that starts
      a task, and a request to the app's local start interface is refused
      with a message naming the failing item.
- [ ] After the failing item is fixed, pressing the window's check-again
      control, without quitting the app, leads to a window where the
      new-task form is available and a start request is accepted.
- [ ] With the tools and plugin present, `auth status` exiting 1, and a
      session already started from a terminal, the window lists that
      session and a message sent to it from the window is delivered.
- [ ] With a stand-in `claude` whose `auth status` exits 2, one that sleeps
      past five seconds, and one that can't be executed, the window in each
      case says it couldn't tell, shows `claude auth login`, and accepts a
      start request.
- [ ] Across a first-run check, the recording stand-in `claude` shows
      `auth status` was run and no `auth login` or `auth logout` was, and a
      marker file placed where Claude Code stores its sign-in has an
      unchanged access time.
- [ ] The repository's existing tests for terminal-started sessions showing
      in the window, being driven from it, and outliving it pass with their
      assertions unchanged. In every state where today's window opens past
      the first-run page, the changed window does too, whatever the Claude
      Code sign-in state.

### The GitHub sign-in notice

- [ ] The repository contains bunki's list of task kinds that open a pull
      request, with a test that fails when a listed kind isn't among the
      kinds the installed plugin offers.
- [ ] For a listed kind: with no `gh` on the search path the notice names
      the missing program, its install page and `gh auth login`; with a
      stand-in `gh` reporting no sign-in the notice gives `gh auth login`;
      with a stand-in `gh` that sleeps past five seconds the notice says
      bunki couldn't tell; with a stand-in `gh` reporting a sign-in no
      notice shows.
- [ ] For a kind not on the list, no notice shows and the recording
      stand-in `gh` is never run.
- [ ] With the notice showing, a start request is still accepted.
- [ ] With a GitHub token set only in the window's environment and a
      stand-in `gh` reporting no stored sign-in, the notice still shows for
      a listed kind.
- [ ] The recording stand-in `gh` shows the check passed no option that
      prints a token. With a stand-in that prints a marker string in its
      reply, the marker appears nowhere in the window's text or the app's
      logs.
- [ ] With the notice showing and a session already running, the session
      list and that session's view are the same as without the notice.

### The dry run and the walk script

- [ ] A committed dry-run record lists every step of the README's
      recommended path with its result, its duration, the prompts shown and
      a guess column. It names the system, machine and network it ran on,
      and the system it didn't run on.
- [ ] Each guess in the record is marked as removed, with the change that
      removed it, or as open, with a reason.
- [ ] Each gap found in a tool is written as a finding naming the tool and
      what's missing, and no commit in this work touches that tool.
- [ ] A walk script exists under `docs/walks/` with, for Ubuntu 24.04 and
      for macOS 15, a start state, a stopwatch start, a stopwatch stop, the
      points in between, and a blank record with a time column, a guess
      column and a prompts column.
- [ ] The script's start state for each system lists Claude Code installed
      and signed in, git and curl present, and bunki, niwa, koto, shirabe
      and the plugin absent. Its clock starts at "README opened" and stops
      at "the window lists the started task as running", and the task it
      names is a plain request in a workspace made from the README's public
      repository.
- [ ] In the dry-run record, the durations of the steps that wait on the
      machine (downloads, installs, the clone, and start to running) add up
      to under five minutes, and the record says a person's timed walk is
      still owed for the fifteen-minute figure.
- [ ] The prompts the dry-run record lists for its system are the prompts
      the README names for that system, no more and no fewer. The walk
      script's macOS record has a line for whether the system refused to
      open the app as unverified.
- [ ] The repository's document checks pass on the PRD, the walk script
      and the dry-run record, and a link check run with no credential opens
      every link in the README, the install guides and the walk script.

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
- Signing the person in to Claude Code or GitHub, or installing the GitHub
  command-line program for them.
- Changing how sessions started from a terminal show and are driven in the
  window. They keep showing there and stay drivable, and sessions keep
  outliving the window.
- Passing a GitHub credential from the window into a session. The notice
  reports what the session would have; it doesn't change it.
- Telling the person about a missing GitHub sign-in for a plain request.
  A plain request can open a pull request too, and the window can't know
  that from the request.
- Curating or renaming the kinds of task the window offers.
- Turning the switched-off install routes back on.

## Known Limitations

- The list in R27 is kept by hand. A new kind of task that opens a pull
  request gets no notice until someone adds it.
- The fifteen minutes in R38 can only be shown by a person's timed walk. The
  dry run gives the machine's share of the time and nothing about reading
  and typing.
- Parts of the fifteen minutes sit outside the newcomer's control: the size
  of the repository they clone, the network, and how long niwa takes to set
  up a session.
- Whether macOS 15 shows no prompt for an app fetched by the recommended
  route rests on the install guide's account, with no recorded first open
  on that system. The walk script records it.
- A Claude Code older than the app's minimum is already reported as too
  old; R26 covers a Claude Code that meets the minimum yet can't report its
  sign-in.
- The status command's exit status says a sign-in is stored, not that it
  still works. A sign-in that has expired can pass the check and fail in
  the session.
- The dry run may cover one system only. The other system's route is then
  shown by the route test in CI and by the later timed walk, not by a dry
  run.
- A newcomer has no `gh` on a clean machine, so the first pull-request task
  they pick shows the notice. The README's recommended path doesn't install
  `gh`; the notice is where they learn of it.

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

**What counts as a GitHub sign-in.** Decided: a sign-in stored by the GitHub
command-line program. The window doesn't pass its own environment to the
sessions it starts, so a token in an environment variable wouldn't reach the
task, and counting it would hide the notice from the people who need it.
Passing the token through was the alternative; it changes what sessions
receive and is left out of this work.

**The README and the release it names.** Decided: the README names a
version, and the release process refuses a tag whose version the README
doesn't name. The alternative, a README that names no version and only
links to the latest release, can't fall behind but also can't be checked
against what a reader will get.
