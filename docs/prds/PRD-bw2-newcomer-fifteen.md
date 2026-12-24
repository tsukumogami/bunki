---
schema: prd/v1
status: Done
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
absorbed:
  - docs/briefs/BRIEF-bw2-newcomer-fifteen.md
---

# PRD: A newcomer's first fifteen minutes

## Status

Done

Absorbed [BRIEF-bw2-newcomer-fifteen](docs/briefs/BRIEF-bw2-newcomer-fifteen.md); carried in Absorbed Brief.

## Absorbed Brief

The feature exists because a newcomer with Claude Code installed and signed
in can't get from bunki's README to a running task without guessing: the
README says there's no release, the install routes bring the app without
niwa, koto, shirabe or the plugin, and the window notices a missing sign-in
only when a task fails on it. This document's Problem Statement states that
in full.

The outcome it asked for is a newcomer who follows the README alone on a
clean Ubuntu 24.04 or macOS 15 machine and watches a task they started run
in the window within fifteen minutes; a window that names whatever is
missing, with what to do, and starts no session until it's there; a warning
about a missing GitHub sign-in ahead of a task that opens a pull request;
and a script for the person who later times the walk. The Goals and User
Stories carry that, along with the four people it was framed around: the
newcomer on a clean machine, the newcomer who skipped a step, the newcomer
whose task would open a pull request, and the person timing the walk.

Its boundary held in the README's status and install steps, the tools and
the plugin arriving by the same path as the app, the first-run check with
the Claude Code sign-in, the GitHub notice, a dry run and a walk script. It
held out the timed walks themselves, signing or notarizing, an installer or
bundled tools, sessions bunki runs itself, any change to niwa, koto, shirabe
or tsuku, signing anybody in, and any change to how sessions started from a
terminal behave in the window. The Requirements and Out of Scope sections
carry both lists. The three questions it left open are settled under
Decisions and Trade-offs.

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
- Before the first command, the README has told the newcomer everything the
  install puts on the machine and every file it changes.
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
- **A kind of task**: one entry in the window's "Run as" choice on the
  new-task form. "Plain request" is one kind; each skill the installed
  plugin offers is another.
- **A usable GitHub sign-in**: a sign-in stored on the machine by the GitHub
  command-line program, `gh`, which a session started from the window can
  read. A token held only in an environment variable doesn't count, because
  the window doesn't hand its environment to the sessions it starts.

### The README

- **R1.** The README's status paragraph names a release by version and
  links to the releases page. It carries no statement that there is no
  release. The version it names is the release that carries the behavior
  the README describes: the latest published release when the change
  merges, or the release the pull request says will be cut from that merge.
  Once that release is published, it's the latest one until a later release
  is cut.
- **R2.** The release process includes an automated check that holds the
  version being tagged against the version in the README's status paragraph
  in the tagged commit, and fails the release when the README doesn't cover
  it. A minor or major release, and a prerelease, needs the README to name
  exactly that version. A patch release passes when the README names the
  same major and minor version, with a patch number no higher than its own
  and no prerelease suffix: a README naming 0.10.0 covers 0.10.1 and 0.10.2.
  Changing the README's version is therefore part of the pull request that
  brings a minor or major release's feature, and a patch release needs no
  README change.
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
  first. Other routes that work stay available and are marked as
  alternatives. A route that's switched off is marked as unavailable or
  left out.
- **R6.** The README continues past the install to a first running task:
  opening the app, making a workspace, and starting a task. It names one
  public repository address a newcomer can type into the workspace form as
  written, one that clones without any credential. The first task it has
  them start is a plain request, and it gives the text to type.
- **R7.** Each step on the README's recommended path gives exactly one
  command, or one thing to do in one control of the window, for the
  reader's system, with nothing to fill in and no choice of file, version
  or processor type. Each command runs as printed.
- **R8.** The README's recommended path describes only behavior present in
  the release it names under R1, and in the patch releases R2 lets follow it.

### The install path

- **R9.** The recommended route installs the app, the three tools at or
  above the minimum versions the app declares, and the plugin. A newcomer
  who runs it on a machine that meets R3 and then opens the window sees no
  first-run page.
- **R10.** After the recommended route finishes, the app finds each tool on
  a launcher start. The person doesn't have to open a new terminal, sign
  out, or re-read a startup file first.
- **R11.** The route gets each tool and the plugin by a public means any
  person or program could use: the tool's own published install method and
  Claude Code's documented plugin commands. Nothing in niwa, koto, shirabe
  or tsuku changes, and none of them is told that bunki is the caller.
- **R12.** The route never touches the Claude Code sign-in or a GitHub
  sign-in, and runs no `gh` command.
- **R13.** When the route can't install one of the tools or the plugin
  (Claude Code being absent included), it still installs the app and
  attempts every remaining item. It then says which items failed, prints
  for each the command a person can run to install that one, and exits with
  a non-zero status. When the app itself can't be downloaded, the route
  stops, names the file, exits non-zero and leaves no partial app behind.
- **R14.** The route judges whether a tool is present the way the app's own
  search does. A tool that search finds, at or above the minimum version,
  is left as it is and reported as skipped. A tool that search finds but
  that's older than the minimum, and a tool that search doesn't find (even
  if some terminal would), is installed by the tool's own method and
  reported as updated or installed. A plugin that's already installed is
  reported as skipped. Running the route a second time changes no file it
  installed or edited and exits with status zero.
- **R15.** The route offers a documented option that installs the app
  alone, for a person who manages the tools themselves.
- **R16.** The route ends by printing what it installed, updated and
  skipped, and the next step in the README.
- **R17.** The install guides for the alternative routes that work today
  (the release package for Ubuntu, the disk image for macOS, and tsuku) say
  how to get the tools and the plugin, by the same public means as R11, in
  place of naming minimum versions alone.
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
  - the plugin missing, or its record unreadable: the two documented Claude
    Code commands that add the shirabe marketplace and install the plugin
    at user scope;
  - Claude Code missing, not runnable, or older than the minimum: the
    address of Claude Code's install page;
  - Claude Code not signed in: `claude auth login`.
- **R21.** bunki learns the Claude Code sign-in state only by running the
  status command Claude Code documents for that purpose,
  `claude auth status`, and reading its exit status: 0 means signed in, by
  any method Claude Code accepts, and 1 means not signed in. It runs that
  command only when Claude Code is present and new enough. It never opens
  Claude Code's stored sign-in, never runs a command that signs in or out,
  and never signs anybody in.
- **R22.** The window has a control that runs the check again without the
  app being quit. When that check finds everything present, the person can
  start a task in the same window.
- **R23.** While the most recent check found any item in R19 failing, the
  window shows no control that starts a session, and bunki refuses any
  start request it receives, from the new-task form or from its own local
  start interface, with a message naming what failed.
- **R24.** A Claude Code that isn't signed in never hides sessions that
  already exist and never stops the person from driving them: with the
  tools, Claude Code and the plugin present, the window lists sessions and
  delivers messages to them whatever the sign-in state. When a tool, Claude
  Code or the plugin is missing or too old, the window may stay on its
  first-run page as it does today; this work doesn't require the session
  list in that state, and must not make that page appear in any case where
  it doesn't appear today.
- **R25.** Sessions started from a terminal keep showing in the window and
  stay drivable there, and sessions keep running when the window closes,
  exactly as before this work.
- **R26.** When Claude Code is present and new enough and bunki still can't
  tell whether it's signed in, the window says it couldn't tell, shows
  `claude auth login`, and doesn't refuse to start a session for that
  reason. "Can't tell" means the status command exits with a status other
  than 0 or 1, or gives no result within five seconds.

### The GitHub sign-in notice

- **R27.** bunki keeps its own list of the kinds of task that end by opening
  a pull request. No other tool is changed to supply it.
- **R28.** When the person picks a kind of task on that list, the window
  checks for a usable GitHub sign-in, and checks again when they press
  start, so a sign-in made in between is seen. It shows a notice in three
  cases:
  - `gh` isn't installed: the notice says so, gives the address of the
    GitHub command-line program's install page, and gives `gh auth login`
    as the command to run afterwards;
  - `gh` is installed and reports no sign-in: the notice says so and gives
    `gh auth login`;
  - the check gives no result within five seconds, or `gh` exits in a way
    that means neither signed in nor not signed in: the notice says bunki
    couldn't tell, and gives `gh auth login`.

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
  point where it stops, the points timed in between (at least: install
  finished, window open, workspace made, start pressed), and a record a person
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

- **R38.** The dry run's whole elapsed time, from its first README step to
  the task showing as running, is under fifteen minutes, every prompt
  included. Within it, the steps that wait on the machine (downloads,
  installs, the workspace's clone, and the time from pressing start to the
  task showing as running) take under five minutes. Whether a newcomer
  meets fifteen minutes is for the later timed walk to show.
- **R39.** The recommended route on Ubuntu asks the person for nothing
  beyond the administrator password the app's own package needs, and the
  README says so. On macOS the README names each prompt the route shows;
  the system's refusal to open an unverified app is not among them, and the
  walk on macOS records whether it appeared.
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
runs in CI on Ubuntu 24.04 and on the macOS runner the repository's CI
already uses, and every criterion that names it
holds on both. In it, "the app is installed" means what the repository's
existing install test, `packaging/test-install.sh`, already asserts for
that system.

### The README

- [ ] `README.md` contains no sentence saying there's no release, and its
      status paragraph names a version and links to the releases page. The
      pull request that changes the README names the release that carries
      the behavior it describes, and that is the version the README names.
      Once that release is published, it is the latest published release.
- [ ] The release workflow has a step that fails when the README's status
      paragraph doesn't cover the tag's version, shown by a test that runs
      the step's check with these: the README's own version passes; a README
      at 0.10.0 passes for 0.10.1 and fails for 0.11.0, 1.0.0 and
      0.10.1-rc.1; a README at 0.10.2 fails for 0.10.1.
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
- [ ] The install section puts one route first per system, labels every
      other working route as an alternative, and marks each switched-off
      route as unavailable or leaves it out.
- [ ] The README has steps for opening the app, making a workspace with one
      named public repository address, and starting a plain request whose
      text it gives. A test submits
      that address, exactly as the README prints it, to the workspace form's
      own input check and it's accepted; and the address clones with
      `git clone` in an environment holding no GitHub credential.
- [ ] Each step on the README's recommended path has one command or action
      per system, with no placeholder and no "or" between alternatives. A
      test extracts the install command for each system from the README and
      fails when it differs from the command the route test runs.

### The install path

- [ ] After the route test's run, the app is installed, and the app's own
      tool check, run with the environment a launcher start gives it (the
      system's default search path, no variable from the installing shell),
      reports niwa, koto and shirabe present at or above the minimums. With
      the stand-in `claude` below reporting the plugin installed and signed
      in, the app's whole first-run check reports no failing item.
- [ ] In the route test, a stand-in `claude` that records its arguments
      shows the route ran the documented commands that add the shirabe
      marketplace and install the plugin at user scope, and ran no
      `claude auth` command. A stand-in `gh` that records its arguments
      shows the route never ran it.
- [ ] No file under the niwa, koto, shirabe or tsuku repositories changes.
      With each tool's installer replaced by a stand-in that records its
      arguments and environment, no recorded argument or variable contains
      "bunki".
- [ ] With one tool's download made to fail, the route prints that tool's
      name and a command for installing it, installs the app and the other
      two tools, still runs the plugin commands, and exits non-zero.
- [ ] With the stand-in `claude` made to fail the plugin install, the route
      names the plugin, prints the two plugin commands, installs the app
      and the tools, and exits non-zero. With no `claude` on the search
      path at all, the result is the same.
- [ ] With a tool already in a folder the app's search covers, at the
      minimum version, the route leaves that tool's file unchanged and its
      closing lines list the tool as skipped. With that tool one version
      below the minimum, the route installs it and lists it as updated.
      With the tool only in a folder the app's search doesn't cover, the
      route installs it and lists it as installed.
- [ ] A second run of the route in the same home folder exits zero, and a
      comparison of the home folder before and after it shows no changed
      file.
- [ ] With the documented app-only option, the app is installed, no tool
      download is attempted, and the stand-in `claude` is never run.
- [ ] The route's closing lines list each of the app, the three tools and
      the plugin as installed, updated or skipped, and name the README's
      next step.
- [ ] The guides `docs/install/deb.md`, `docs/install/dmg.md` and
      `docs/install/tsuku.md` each contain the commands that install the
      three tools and the plugin.
- [ ] Run with the system reported as an unsupported one, and again with
      the processor type reported as an unsupported one, the route prints
      what it found and what it supports, exits non-zero, and the home
      folder is unchanged.
- [ ] On Ubuntu, with a stand-in `sudo` that records its arguments, the
      route calls it only for installing the app's package, and the route
      reads nothing else from the person.
- [ ] With the app's download made to fail outright, the route names the
      file, exits non-zero, and the app is not installed.
- [ ] With an app download altered so its checksum doesn't match, the route
      names the file, exits non-zero, and the app is not installed.

### The first-run check

- [ ] With each of niwa, koto and shirabe missing, and again with each
      older than its minimum, the page names that tool and shows the tool's
      published install command as selectable text.
- [ ] With the plugin missing, and again with its record unreadable, the
      page shows the two plugin commands. With Claude Code missing, not
      executable, or older than its minimum, the page shows the address of
      Claude Code's install page. Both are selectable text.
- [ ] With all tools and the plugin present and a stand-in `claude` whose
      `auth status` exits 1, the window names the Claude Code sign-in as
      missing and shows `claude auth login` as selectable text. With
      `auth status` exiting 0, the window names no sign-in problem.
- [ ] In each failing state above, the window shows no control that starts
      a task, and a request to the app's local start interface is refused
      with a message naming the failing item.
- [ ] After the failing item is fixed, pressing the window's check-again
      control, without quitting the app, leads to a window where the
      new-task form is available and a start request is accepted. Pressing
      it while the item is still failing leaves the page and the refusal
      in place.
- [ ] Quitting the app, breaking an item that passed, and opening the app
      again shows that item as failing: the check ran on the second open.
- [ ] With the tools and plugin present, `auth status` exiting 1, and a
      session already started from a terminal, the window lists that
      session and a message sent to it from the window is delivered.
- [ ] With a stand-in `claude` that reports a good version and whose
      `auth status` exits 2, and one whose `auth status` sleeps past five
      seconds, the window in each case says it couldn't tell, shows `claude auth login`, and accepts a
      start request.
- [ ] Across a first-run check, the recording stand-in `claude` shows
      `auth status` was run and no `auth login` or `auth logout` was. No
      source file in the app names a path inside Claude Code's stored
      sign-in.
- [ ] The repository's existing end-to-end test for sessions started from
      a terminal (showing in the window, driven from it, outliving it)
      passes with its assertions unchanged.
- [ ] With the tools, Claude Code and the plugin present, the window opens
      past the first-run page for each sign-in result: `auth status`
      exiting 0, 1 or 2, and timing out.

### The GitHub sign-in notice

- [ ] The repository contains bunki's list of task kinds that open a pull
      request, with a test that fails when a listed kind isn't among the
      kinds the installed plugin offers.
- [ ] For a listed kind: with no `gh` on the search path the notice names
      the missing program, its install page and `gh auth login`; with a
      stand-in `gh` reporting no sign-in the notice gives `gh auth login`;
      with a stand-in `gh` that sleeps past five seconds, and one that
      exits with an unexpected status, the notice says bunki couldn't
      tell; with a stand-in `gh` reporting a sign-in no
      notice shows.
- [ ] For a kind not on the list, no notice shows and the recording
      stand-in `gh` is never run.
- [ ] With the notice showing, a start request is still accepted. When the
      stand-in `gh` changes to reporting a sign-in after the notice showed,
      pressing start shows no notice.
- [ ] With a GitHub token set only in the window's environment and a
      stand-in `gh` reporting no stored sign-in, the notice still shows for
      a listed kind.
- [ ] The recording stand-in `gh` shows the check passed no option that
      prints a token. With a stand-in that prints a marker string in its
      reply, the marker appears nowhere in the window's text or the app's
      logs. The home folder is the same before and after the check.
- [ ] With the notice showing and a session already running, the session
      list and that session's view are the same as without the notice.

### The dry run and the walk script

- [ ] A committed dry-run record lists every step of the README's
      recommended path with its result, its duration, the prompts shown and
      a guess column. It says it ran in a private home folder with none of
      the tools on the search path, and names the system, machine and
      network it ran on and the system it didn't run on.
- [ ] Each guess in the record is marked as removed, with the change that
      removed it, or as open, with a reason.
- [ ] Each gap found in a tool is written as a finding naming the tool and
      what's missing, and no commit in this work touches that tool.
- [ ] A walk script exists under `docs/walks/` with, for Ubuntu 24.04 and
      for macOS 15, a start state, a stopwatch start, a stopwatch stop, the
      points in between (install finished, window open, workspace made,
      start pressed), and a blank record with a time column, a guess
      column and a prompts column.
- [ ] The script's start state for each system lists Claude Code installed
      and signed in, git and curl present, and bunki, niwa, koto, shirabe
      and the plugin absent. Its clock starts at "README opened" and stops
      at "the window lists the started task as running", and the task it
      names is a plain request in a workspace made from the README's public
      repository.
- [ ] In the dry-run record, the elapsed time from the first README step
      to the task showing as running is under fifteen minutes, and the
      durations of the steps that wait on the machine (downloads, installs,
      the clone, and start to running) add up to under five minutes. The
      record says these come from one run on one system and that a
      person's timed walk is still owed.
- [ ] The prompts the dry-run record lists for its system are the prompts
      the README names for that system, no more and no fewer. The walk
      script's macOS record has a line for whether the system refused to
      open the app as unverified.
- [ ] The repository's document checks pass on the PRD, the walk script
      and the dry-run record, and every link in the README, the install guides and
      the walk script returns a successful response to a request made with
      no credential, as the pull request's description records.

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
- R38 is **not met**. The dry run stopped before Start, so it reached no
  running task and shows neither time limit. It gives part of the machine's
  share of the time, without the app's download, and nothing about reading
  and typing. The fifteen minutes can only be shown by a person's timed walk.
- R41 is **not met** for links. The committed documents pass their checks,
  and every relative link in the README, the install guides and the walk
  script resolves, but nobody opened their web links. The v0.10.0 release
  link can't open until that release is out.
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

**Signed in means whatever Claude Code accepts.** Decided: the check reads
the status command's exit status and doesn't ask how the person signed in.
Someone who uses Claude Code with an API key or through a cloud provider
counts as signed in when Claude Code says so. Requiring a subscription
sign-in was the alternative; it would lock out people whose Claude Code
works.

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
doesn't cover. A patch release is covered by a README naming an earlier
release of the same minor version, since a patch brings no feature the README
would have to describe, and the install command fetches the latest release
either way. Asking for the exact version there too would hold every fix back
until a README change had merged. The alternative, a README that names no
version and only links to the latest release, can't fall behind but also
can't be checked against what a reader will get.
