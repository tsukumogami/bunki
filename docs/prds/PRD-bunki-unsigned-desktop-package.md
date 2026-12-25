---
schema: prd/v1
status: Done
problem: |
  bunki only runs for someone who clones it, builds it, starts it in a terminal and
  opens a browser tab. People who already have niwa, koto, shirabe and Claude Code
  can't install it and open it like other desktop software, an app opened from a
  launcher doesn't see the PATH or credentials their shell sets up, and nothing
  names a missing or outdated tool. Later bunki features are meant to be tried in
  the installed app, so this has to exist first.
goals: |
  A person with the four tools installed downloads an unsigned bunki package for
  macOS or Ubuntu 24.04, installs it by a short written procedure that names every
  prompt the system shows, opens bunki from the launcher, and reads their tasks in
  its own window. A missing or too-old tool is named with what's needed and nothing
  is started, and closing the window leaves no bunki process running.
absorbed:
  - docs/briefs/BRIEF-bunki-unsigned-desktop-package.md
---

# PRD: bunki unsigned desktop package

## Status

Done

Absorbed [BRIEF-bunki-unsigned-desktop-package](docs/briefs/BRIEF-bunki-unsigned-desktop-package.md); carried in Absorbed Brief.

## Absorbed Brief

The feature exists because bunki can only be reached by building it from source
and opening a browser tab, which isn't how anyone tries desktop software. The
people it's for already use niwa, koto, shirabe and Claude Code. They should get
bunki as one download for macOS or Ubuntu 24.04, install it by written steps that
name every prompt an unsigned app meets, and open it from their launcher into its
own window showing the task list and conversation page that exists today.

Four situations frame it: a first install on a Mac, where the system can't verify
the developer; a first install on Ubuntu 24.04, whose prompts and sandbox rules
differ; a toolkit that's missing a tool or has one too old, where bunki must name
the problem and start nothing instead of showing an empty list; and closing the
window at the end of the day, which must leave nothing of bunki running.

The edges were drawn there too. Signing, notarization, updates, other systems,
notifications, a release, starting tasks and installing the toolkit are out. Where
the app keeps its files and how a launcher-opened app finds the tools are in, and
are decided in a form the next bunki feature adopts unchanged, without ruling out
a local address that survives a restart.

## Problem Statement

bunki today is bunki-core, a local server that shows a read-only page of a
developer's niwa tasks and the conversation of the one they pick. Reaching that
page takes a clone, Node and Go toolchains, a build, a terminal kept open and a
browser tab pointed at a loopback address. The people bunki is for already have
the toolkit (niwa, koto, shirabe and Claude Code) installed, but they have no
package to download, no launcher entry and no window of bunki's own.

Three things stand between them and an installed app. First, an app that isn't
signed by a known developer meets prompts on both systems: macOS blocks it until
the person approves it in System Settings, and Ubuntu 24.04 restricts the user
namespaces Chromium-based apps use for their sandbox. Without warning, a person
can't tell a normal step from a fault. Second, an app opened from a launcher
doesn't read the person's shell setup. On macOS its PATH is the system default;
on Ubuntu it's whatever the login profile set, which on a real machine can put a
stale copy of a tool ahead of the current one. The places the toolkit installs
to, such as tsuku's tool directory or `~/.local/bin`, aren't found unless bunki
looks. Third, when a tool is missing or older than bunki needs, nothing says so;
the page shows an empty list or an error that doesn't name the cause.

Every later bunki feature (starting a task, talking to it, answering its
permission requests) is meant to be tried in the installed app, so the app has to
install and open first.

## Goals

A developer who uses the toolkit gets bunki the way they get other desktop
software: one download for their system, a short page of steps, and every
question the system asks is one the steps told them to expect. bunki then sits in
their launcher and opens in its own window to the task list and conversation page
that already exists, with their own tasks in it, including long conversations
read from first message to last.

When a tool bunki depends on is missing or too old, the window says which tool,
where bunki looked or what it found, and what version is needed, and bunki starts
nothing else. Closing the window ends bunki entirely. The way bunki finds the
toolkit and where it keeps its own files are settled once, here, so the next
bunki feature reuses them instead of deciding them again.

## User Stories

- As a developer on macOS with the toolkit installed, I want to download bunki,
  approve it the way the written steps say when macOS can't verify the developer,
  and open it from Launchpad, so that I can read my tasks without building
  anything.
- As a developer on Ubuntu 24.04 with the toolkit installed, I want to install
  bunki's package with the steps for my system, meet only the prompts they name,
  and open it from the app grid, so that the same promise holds on my system.
- As a developer whose niwa is missing or older than bunki needs, I want bunki to
  tell me which tool is the problem, which file it found and what version I need,
  so that I can fix it and reopen bunki instead of staring at an empty list.
- As a developer closing bunki at the end of the day, I want closing the window
  to quit it with nothing left running, so that the window is the app and the next
  morning's launch starts clean.
- As a reviewer checking a proposed change, I want to download the packages that
  change's automated build produced, so that I can try exactly that change
  installed, on a machine that didn't build it.

## Requirements

Terms used below. The **toolkit** is niwa, koto, shirabe and Claude Code. A
**conversation item** is one row of the conversation list as bunki-core's
conversation document defines it: a prompt, a line for a burst of tool calls, a
closing message, or a "no closing message yet" line. A **bunki process** is the
desktop app's own processes, bunki-core, and every process descended from
either of them.

### Functional

**R1. Packages per change.** The project's automated build produces, for every
pull request that's ready for review and every push to the main branch, three
installable files: a macOS disk image for Apple Silicon, a macOS disk image for
Intel, and an Ubuntu 24.04 deb package for amd64. Each is downloadable on its
own from that build's page, not wrapped in a further archive. Its file name
names its system, its architecture and the short commit hash it was built from.
Each is kept for 14 days, which the build page shows as its expiry. A build that
fails to produce any of the three fails the pull request's checks. A draft pull
request runs the Linux jobs only (#240). No versioned release is cut by this
feature.

**R2. What a package holds.** Each package holds the desktop app and a bunki-core
built from the same commit for the same system and architecture, with the page
embedded. The installed app needs no network access to start and makes network
connections only to its own bunki-core on 127.0.0.1.

**R3. macOS install procedure.** The repository carries written install steps
for macOS, linked from the README. The steps start from the download and end
with bunki open from Launchpad, and they list, in order, each prompt macOS 15
and macOS 26 show for this ad-hoc signed app: the dialog saying Apple could not
verify bunki, the "Open Anyway" button under System Settings > Privacy &
Security, the password or Touch ID request it leads to, and the final "Open"
confirmation. For a system that doesn't offer "Open Anyway", the steps give one
terminal command that removes the download quarantine from the installed app.
The steps end with how to uninstall: move bunki from Applications to the Trash
and, to remove bunki's own files, delete the folders R16 names.

**R4. Ubuntu install procedure.** The repository carries written install steps
for Ubuntu 24.04, linked from the README, from the download to bunki open from
the app grid. They list each prompt a default 24.04 desktop install shows: the
password for the package manager, its yes-or-no confirmation when it has to
install other packages, and its notice that it downloads without its own sandbox,
which they say is harmless for a local file. The installed app runs with the
Chromium sandbox on under 24.04's default user-namespace restriction, with no
step asking the person to change a system setting, pass a command-line flag or
change file permissions. The steps end with how to uninstall with the package
manager and, to remove bunki's own files, delete the folders R16 names.

**R5. Download access stated.** Both procedures say, before the first step, that
downloading a build needs a signed-in GitHub account with read access to the
repository, and that each build's files are kept for 14 days.

**R6. Launcher entry.** Once installed, bunki appears under the name "bunki" in
the macOS Applications folder and Launchpad, and in the Ubuntu app grid, and opens
from there without a terminal.

**R7. Own window, same page.** bunki opens in a window of its own, with no
browser address bar or tabs, showing the page bunki-core serves (task list on the
left, conversation in the middle) with the same data bunki-core serves to a
browser and no desktop-specific change to its content. The window only ever shows
bunki-core's own address. A link to any other address opens in the person's
default browser and the window stays where it was.

**R8. Finding the toolkit from the launcher.** On every start, bunki builds the
PATH it searches in two parts, in this order:

1. The PATH the person's login shell sets up, read by starting their login shell
   (from the system's user record) as an interactive login shell with no
   terminal and asking it for its environment. bash, zsh and sh are read this
   way. A different login shell, a read that takes longer than 5 seconds, or a
   read that fails gives no first part.
2. A fixed list of known install directories, appended whether or not the first
   part was read: on both systems `~/.tsuku/bin`, `~/.tsuku/tools/current`,
   `~/.local/bin` and `~/.claude/local`; on macOS also `/opt/homebrew/bin` and
   `/usr/local/bin`; on Ubuntu also `/usr/local/bin` and
   `/home/linuxbrew/.linuxbrew/bin`; then the system's default PATH.

Each tool is the first executable file of that name found on that PATH. When the
first part couldn't be read, the tool check result says so and says why.

**R9. The person's environment for later tasks.** bunki keeps the whole
environment the person's login shell sets up, layered over the environment the
launcher gave the app, and passes it to bunki-core, so a later feature that
starts tasks can hand them the person's git and GitHub credentials without a new
mechanism. That includes, when set, SSH_AUTH_SOCK, HOME, XDG_CONFIG_HOME,
GH_CONFIG_DIR, GH_TOKEN and GITHUB_TOKEN, and the GIT_ variables. What bunki-core
passes to niwa when listing sessions doesn't change in this feature: PATH, HOME,
LANG, the LC_ variables and the three XDG directory variables, and nothing else.

**R10. Minimum versions.** bunki states a minimum version for each tool: niwa
0.49.0, koto 0.48.0, shirabe 0.66.0 and Claude Code 2.1.183. All four are released
versions. A tool passes when the version it reports is equal to or newer than its
minimum. The install procedures list the four minimums, and the app checks them
on every start.

**R11. A failed tool check starts nothing.** Each tool's version command gets 5
seconds. A tool fails the check when no executable is found, when its version is
older than the minimum, or when its version can't be read (the command fails,
takes longer than 5 seconds, or prints no version bunki can parse). When any tool
fails, the window lists every failing tool, each with its name, the file bunki
found (or that none was found), the version it reported (or why none could be
read), the version needed, and the web address of that tool's install
instructions. When the first part of R8's PATH wasn't read, the list says so too.
Beyond the shell read and the version commands, bunki then starts nothing: no
bunki-core and no other program. It stays on that message until the person
closes the window, which quits bunki.

**R12. Closing quits.** Closing bunki's window, choosing Quit from its menu, or
pressing the system's quit shortcut quits bunki on both systems. Within five
seconds no bunki process is left running. A quit while niwa is making a
workspace or retrying a repository may take a little over ten seconds, so niwa
can clean up, and a window says so.

**R13. Nothing outlives a crash.** If the app's main process ends without a
clean quit (killed or crashed), bunki-core and every process it started end
within five seconds without anyone stopping them, or a little over ten when niwa
was making a workspace or retrying a repository.

**R14. One copy at a time.** Opening bunki while it's already running, whether it
shows the task list or a tool-check message, brings the existing window forward
and starts nothing new.

**R15. A stable local address.** bunki-core listens on 127.0.0.1 port 7471 every
time bunki starts, so a later feature can give a task an address that still
reaches bunki after a restart. If that port is taken, bunki shows a message naming
port 7471 as busy, starts nothing else, and quits when the window is closed.

**R16. Where bunki keeps its files.** bunki keeps its own files (window and
browser-engine state, logs) only in these per-user folders: on macOS
`~/Library/Application Support/bunki` and `~/Library/Logs/bunki`; on Ubuntu
`$XDG_CONFIG_HOME/bunki` (`~/.config/bunki` when the variable is unset). It
writes nothing in the toolkit's directories, in any workspace or repository, or in
the harness's records. Both install procedures name these folders.

**R17. Long conversations.** A conversation of at least 500 conversation items
opens in the window with all of its items in the page, and the person can scroll
from the first item to the last.

**R18. The core stays confined.** bunki-core inside the package runs no program
but niwa and writes only under its data folder, which bunki puts inside its own
folder from R16 (`core` within it), so the folders the uninstall steps list
cover everything bunki-core writes. Its routes that change state are guarded by
the start code it prints in its address's fragment, which the window loads, as
the task-starting design
([DESIGN-bunki-start-and-talk-to-task.md](../designs/current/DESIGN-bunki-start-and-talk-to-task.md))
describes; that code, not a hidden port, is what makes the fixed port of R15
safe. Any change this feature makes to bunki-core (for example, ending when the
app ends) stays within the repository's checks on what bunki-core may write and
run.

**R19. When the core fails.** If bunki-core can't start, doesn't print its
address within 25 seconds (longer than the two niwa calls it may make before
printing, each limited to 10 seconds), or exits while the window is open, the window replaces
the page with a message saying bunki-core stopped, with its exit status and the
last line it wrote to its error output, and bunki starts nothing else. Closing
the window quits bunki. A healthy install with no tasks shows the page's own
empty list, not this message.

### Non-functional

**R20. Start time.** On a machine with the toolkit installed and a passing tool
check, the window shows the task list within 10 seconds of the person choosing
bunki in the launcher, the shell read of R8 included.

**R21. Reproducible, checked builds.** Packages build from committed lockfiles
with exact dependency versions and no install scripts run. The build checks each
package before offering it and fails when a check fails: the macOS app's ad-hoc
signature verifies over the whole bundle, bunki-core included; the Ubuntu package
carries an AppArmor profile for bunki; and each package's bunki-core is built for
the package's architecture, with the page embedded, from the build's commit.

**R22. Existing checks unchanged.** Every check the repository runs on pull
requests today keeps running and passing: the read-only lint bans, the
dependency-graph check, the sentinel and their self-tests, and the unit,
end-to-end and release-snapshot checks. The desktop build adds checks and removes
none.

## Acceptance Criteria

Packages and builds:

- [ ] For every pull request that's ready for review (#240), the build page
      offers three separately downloadable files, an Apple Silicon macOS disk
      image, an Intel macOS disk image and an Ubuntu amd64 deb package, each
      named with its system, architecture and short commit hash and each showing a
      14-day expiry; a push to the main branch produces the same three. (R1)
- [ ] When one of the three package builds fails, the pull request's checks fail.
      (R1)
- [ ] The build fails when the macOS bundle's ad-hoc signature doesn't verify,
      when the Ubuntu package has no AppArmor profile for bunki, or when a
      package's bunki-core is for another architecture, lacks the embedded page, or
      records a different commit than the build's. (R2, R21)
- [ ] The desktop app's dependencies install from a committed lockfile with
      install scripts disabled, and every dependency version in its package
      manifest is exact. (R21)
- [ ] On the pull request that adds the desktop app, the read-only lint bans,
      the dependency-graph check, the sentinel, their self-tests, and the unit,
      end-to-end and release-snapshot checks all run and pass. (R18, R22)

Installing (each run on a machine that didn't build the package, with the
toolkit installed):

- [ ] On macOS 15 or later, a reviewer follows the macOS steps from the download,
      and the prompts they meet are, in order, the ones the steps list; the steps
      say before the first step that a signed-in GitHub account is needed and
      that files expire after 14 days. (R3, R5)
- [ ] On a Mac where "Open Anyway" isn't used, the reviewer runs the steps'
      terminal command instead, and bunki then opens from Launchpad. (R3)
- [ ] On a default Ubuntu 24.04 desktop install, a reviewer follows the Ubuntu
      steps, and the prompts they meet are the ones the steps list; no step
      changes a system setting, passes a flag or changes permissions; the steps
      say the same about GitHub sign-in and expiry. (R4, R5)
- [ ] On that Ubuntu machine, the running bunki's processes were started without
      a flag that turns the sandbox off, and the system log shows no AppArmor
      denial for bunki. (R4)
- [ ] After install, "bunki" is listed in the macOS Applications folder and
      Launchpad, and in the Ubuntu app grid. (R6)
- [ ] Following each system's uninstall steps removes bunki from the launcher and
      removes the folders R16 names. (R3, R4)
- [ ] Both install procedures list niwa 0.49.0, koto 0.48.0, shirabe 0.66.0 and
      Claude Code 2.1.183 as the minimums and name the folders R16 names. (R10,
      R16)

Opening and using:

- [ ] On each system, the reviewer opens bunki from the launcher, and within 10
      seconds of choosing it sees the first row of their task list in a bunki
      window that has no address bar or tabs. (R6, R7, R20)
- [ ] An automated test loads a 500-item conversation into the page and finds
      all 500 items in the page, and after scrolling the conversation to its end
      the 500th item is within the visible area. On each system the reviewer opens
      a task of at least 500 items and scrolls from its first item to its last.
      (R17)
- [ ] Clicking a link to an outside address in bunki's window opens it in the
      default browser, and bunki's window still shows its page. An automated test
      checks the window never leaves bunki-core's address. (R7)
- [ ] With the network disconnected, bunki opens and shows the task list. (R2)
- [ ] A healthy install whose niwa lists no sessions shows the page's empty task
      list, not a failure message. (R19)

Finding the toolkit:

- [ ] On a machine where niwa is installed only in a directory the person's login
      shell adds to PATH, and not in a directory of R8's fixed list, bunki opened
      from the launcher finds niwa and shows tasks. (R8)
- [ ] With a login shell whose startup takes longer than 5 seconds, bunki still
      finds a niwa in `~/.tsuku/tools/current`, shows tasks, and its tool check
      result says the shell couldn't be read in time. An automated test of the
      PATH-building code covers the same case with a stand-in shell. (R8)
- [ ] An automated test of the environment bunki builds shows SSH_AUTH_SOCK, HOME,
      XDG_CONFIG_HOME, GH_CONFIG_DIR and a GIT_ variable set by a stand-in login
      shell reaching bunki-core's environment, and bunki-core's existing test of
      what it passes to niwa still passes unchanged. (R9)

Failed tool checks (each opened from the launcher):

- [ ] With niwa removed from every directory on R8's PATH, the window names niwa,
      says none was found, names 0.49.0 as needed and gives niwa's install
      address; no bunki-core process runs while it shows. (R11)
- [ ] With a niwa reporting 0.48.0 first on the PATH, the window names niwa, the
      file found, 0.48.0 and 0.49.0 as needed; no bunki-core runs. With a niwa
      reporting exactly 0.49.0, the check passes. (R10, R11)
- [ ] With koto, shirabe and Claude Code each in turn below its minimum, the window
      names that tool, its file, its version and its minimum; no bunki-core runs.
      (R10, R11)
- [ ] With two tools failing at once, the window lists both. (R11)
- [ ] With a stand-in tool whose version command never exits, and another that
      prints no version, the window names each as unreadable after at most 5
      seconds for each, and no bunki-core runs. (R11)
- [ ] While a tool-check message shows, opening bunki again brings that window
      forward; closing it quits bunki with no bunki process left. (R11, R14)

Quitting and crashing, with no workspace being made and no repository being
retried:

- [ ] On each system, after closing bunki's window, and separately after choosing
      Quit from its menu and after pressing the quit shortcut, no bunki process is
      running five seconds later. (R12)
- [ ] On each system, after the app's main process is killed with SIGKILL while
      bunki-core is running, bunki-core and every process it started are gone
      within five seconds. (R13)
- [ ] Opening bunki from the launcher while it's running brings the existing
      window forward, and exactly one bunki-core process runs. (R14)
- [ ] bunki-core listens on 127.0.0.1:7471 after bunki is quit and opened again.
      With port 7471 taken by another program, opening bunki shows a message
      naming port 7471 and no bunki-core runs. (R15)
- [ ] When bunki-core is made to exit while the window is open, the window shows
      the stopped-core message with its exit status and last error line; closing
      it quits bunki with no bunki process left. (R19)
- [ ] After opening, using and closing bunki, every file bunki created or changed
      is under the folders R16 names; nothing changed under the toolkit's
      directories, any workspace, or the harness's record directory. (R16)

## Out of Scope

- **Code signing with a developer certificate, notarization and automatic
  updates.** They need certificates and release infrastructure this first package
  goes without; the ad-hoc signature on macOS is only what Apple Silicon needs to
  run the app at all.
- **Ubuntu 22.04, other Linux distributions, Linux on arm64, macOS 14 and earlier,
  and Windows.** One version of each system proves the package; more come later.
  The macOS app declares macOS 15 as its minimum, so an older macOS refuses to
  open it; the deb package makes no promise on any Ubuntu but 24.04.
- **Crash reporting and usage telemetry.** The app sends nothing anywhere.
- **An AppImage or other Ubuntu formats.** The deb package is the one format that
  keeps the sandbox on under 24.04's defaults and adds a launcher entry.
- **Desktop notifications.** A later feature decides what deserves one.
- **Cutting a versioned release.** Packages come from each change's build;
  publishing a release is a separate step with its own review.
- **Starting tasks, the workflow step line and the permission card.** Later bunki
  features. This one only keeps a stable local address possible for the card's
  hook (R15).
- **Installing or upgrading the toolkit.** bunki names what's missing and points
  to each tool's own instructions.
- **Fixing workspace instance names containing a plus sign**, which bunki-core
  refuses today. That's tracked separately.
- **A check-again button on the tool-check message.** The person fixes the tool and
  reopens bunki; a retry control can come with the later features that need the
  window to stay open longer.

## Known Limitations

- macOS's handling of unsigned apps changes between releases. Reports differ on
  whether the newest macOS still offers the System Settings approval for an
  ad-hoc signed app, so the procedure carries a terminal fallback, and the steps
  are only as good as the last macOS version someone walked them on.
- The Intel macOS image is built on an Apple Silicon runner. It can be checked for
  architecture and signature in the build, but only a launch on an Intel Mac
  proves it runs.
- The automated build can't prove the Ubuntu desktop case: GitHub's Ubuntu runners
  may not have the same user-namespace restriction as a desktop install, so the
  sandbox behaviour is confirmed by a person on a real 24.04 machine.
- Downloads need a signed-in GitHub account. People without one can't try a build
  until a release exists.
- Any local process can read the loopback page, as today. The installed app
  doesn't change who can reach bunki-core's port.

## Decisions and Trade-offs

**A deb package for Ubuntu, not an AppImage.** On stock 24.04 an AppImage runs
without the browser sandbox (or not at all without a FUSE library) and gets no
launcher entry unless the person adds one. A deb package can install the
sandbox profile 24.04 needs and its launcher entry, and uninstalls with the
package manager. The cost is a password prompt at install, which the procedure
names.

**A disk image per Mac architecture, ad-hoc signed.** A fully unsigned Apple
Silicon app is reported by macOS as damaged, and only a terminal command gets
past that. An ad-hoc signature, which needs no certificate, turns that into the
ordinary "can't verify" approval in System Settings. A disk image with a
drag-to-Applications step keeps the app from running from a quarantined
Downloads folder. A single universal image was the alternative; two images keep
each download smaller and let the build check each architecture separately.

**Minimum versions from what niwa itself requires.** niwa 0.49.0 is the owner's
floor. koto 0.48.0 is the oldest koto niwa 0.49.0 accepts, so a lower koto would
pass bunki's check and fail later in niwa. Claude Code 2.1.183 is the floor niwa
0.49.0 encodes for its hooks. shirabe has no documented lower bound, so its
minimum is the current release, 0.66.0; it can come down when a reason to support
an older one appears.

**Name the file, not just the tool.** A launcher-started app on a real machine
found a years-old koto ahead of the current one because the login profile put its
directory first. A message that said only "koto too old" would send the person to
upgrade a koto they had already upgraded. The message names the file bunki found.

**A fixed port over a random one.** Asking the core for any free port would avoid
collisions, but the address would change on every start, and a later feature
needs an address that still reaches bunki after a restart. A fixed port plus
"bunki-core ends when the app ends" (R12, R13) removes the common cause of a busy
port, a leftover core, and a busy port that remains is named.

**Builds per change, behind a GitHub sign-in.** The automated build's own
download links need no new infrastructure and match "no release is cut". A
mirror that serves them without signing in would add a third-party service; it
isn't worth it before a release exists.

**The person's environment, kept for later.** This feature's bunki-core only
lists sessions and needs no credentials. The way bunki reads the person's
environment still has to carry what a task needs later (the SSH agent and the
configuration git and GitHub's CLI read), so the next feature doesn't invent a
second mechanism (R9).
