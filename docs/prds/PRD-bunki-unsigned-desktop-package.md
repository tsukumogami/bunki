---
schema: prd/v1
status: Draft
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
upstream: docs/briefs/BRIEF-bunki-unsigned-desktop-package.md
---

# PRD: bunki unsigned desktop package

## Status

Draft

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

### Functional

**R1. Packages per change.** The project's automated build produces, for every
pull request and every push to the main branch, three installable files: a macOS
disk image for Apple Silicon, a macOS disk image for Intel, and an Ubuntu 24.04
package for amd64. Each is downloadable on its own from that build, its file name
names its system, its architecture and the commit it was built from, and the
build states how long it's kept. No versioned release is cut by this feature.

**R2. What a package holds.** Each package holds the desktop app and a bunki-core
built for the same system and architecture, with the page embedded, from the
same commit. The installed app needs no network access to start and talks only to
its own bunki-core on the loopback address.

**R3. macOS install procedure.** The repository carries written install steps
for macOS, linked from the README, that start from the download and end with
bunki open from Launchpad. They name every prompt macOS shows an unsigned app on
macOS 15 and later, including the "can't verify" dialog and the System Settings
approval with the password it asks for, and give a fallback for when that approval
isn't offered. They also say how to uninstall.

**R4. Ubuntu install procedure.** The repository carries written install steps
for Ubuntu 24.04, linked from the README, from the download to bunki open from
the app grid. They name every prompt the install shows, including the password
and confirmation. The installed app runs with its sandbox on under 24.04's
default user-namespace restriction, with no step asking the person to change a
system setting, pass a command-line flag or change file permissions. They also
say how to uninstall.

**R5. Download access stated.** Both procedures say up front that downloading a
build needs a signed-in GitHub account with read access to the repository, and
that builds expire after the stated retention.

**R6. Launcher entry.** Once installed, bunki appears under the name "bunki" in
the macOS Applications folder and Launchpad, and in the Ubuntu app grid, and opens
from there without a terminal.

**R7. Own window, same page.** bunki opens in a window of its own showing the
page bunki-core serves (task list on the left, conversation in the middle),
reading and showing exactly what it does in a browser. The window loads nothing
but bunki-core's own address; a link to anywhere else is not opened inside it.

**R8. Finding the toolkit from the launcher.** Opened from the launcher, bunki
finds niwa, koto, shirabe and Claude Code where a login terminal of the same
person would find them, including tool directories that are on the person's
shell PATH but not on the launcher's (tsuku's tool directory, `~/.local/bin`, a
Homebrew prefix). When the person's shell can't be read in time, bunki falls back
to a fixed list of known install directories and says so in its tool check
result.

**R9. The person's environment for later tasks.** bunki keeps the environment the
person's login shell sets up (including the SSH agent socket, HOME and the
configuration git and GitHub's CLI read) available to the programs it runs, so a
later feature that starts tasks can hand those tasks the person's git and GitHub
credentials without a new mechanism. bunki-core's existing rule on what it passes
to niwa when listing sessions doesn't widen in this feature.

**R10. Minimum versions.** bunki states a minimum version for each tool: niwa
0.49.0, koto 0.48.0, shirabe 0.66.0 and Claude Code 2.1.183. All four are released
versions. The install procedures list them, and the app checks them on every
start.

**R11. A failed tool check starts nothing.** When a tool is missing, older than
its minimum, or reports a version bunki can't read, the window says so for each
such tool: its name, the file bunki found (or that none was found), the version it
reported, the version needed, and where that tool's install instructions are.
bunki then starts no bunki-core and no other program, and stays on that message
until the person closes it.

**R12. Closing quits.** Closing bunki's window, or quitting it from the menu or
keyboard, quits bunki on both systems. Within five seconds no bunki process is
left running: not the app, not bunki-core, and no program bunki-core started.

**R13. Nothing outlives a crash.** If the app process ends without a clean quit
(killed or crashed), bunki-core and any program it started end within five
seconds without anyone stopping them.

**R14. One copy at a time.** Opening bunki while it's already running brings the
existing window forward and starts nothing new.

**R15. A stable local address.** bunki-core listens on the same loopback address
every time bunki starts, so a later feature can give a task an address that still
reaches bunki after a restart. If that address is taken by another program,
bunki says which port is busy and starts nothing else.

**R16. Where bunki keeps its files.** bunki keeps its own files (window and
browser-engine state, logs) in the per-user location each system designates for
applications, and nowhere else. It writes nothing in the toolkit's directories,
in any workspace or repository, or in the harness's records. The location is
documented for the person and for later bunki features.

**R17. Long conversations.** A conversation of at least 500 items opens in the
window, every item is drawn, and the person can scroll from the first item to the
last.

**R18. The core stays read-only.** bunki-core inside the package is the same
read-only program: it writes no file and runs no program but niwa, and the checks
that enforce that keep passing. Any change this feature makes to bunki-core (for
example, ending when the app ends) stays inside those checks.

### Non-functional

**R19. Start time.** On a machine with the toolkit installed and a passing tool
check, the window shows the task list within 10 seconds of opening bunki from the
launcher, the shell read included. The shell read gives up after a bounded time
and uses the fallback of R8.

**R20. Reproducible, checked builds.** Packages build from committed lockfiles
with pinned dependency versions and no install scripts run. The build checks each
package before offering it: the macOS app carries a valid ad-hoc signature over
the whole bundle, bunki-core included; the Ubuntu package carries the sandbox
profile 24.04 needs; and each holds a bunki-core of the right architecture built
with the page embedded.

**R21. Existing checks unchanged.** Every check the repository runs today on
pull requests keeps running and passing; the desktop build adds checks and
removes none.

## Acceptance Criteria

- [ ] A pull request's automated build offers three files to download, one
      Apple Silicon macOS disk image, one Intel macOS disk image and one Ubuntu
      amd64 package, each named with its system, architecture and commit, and the
      build states their retention. (R1, R5)
- [ ] On a Mac running macOS 15 or later that didn't build the package, a reviewer
      with the four tools installed downloads the image for their Mac, follows the
      macOS steps, and is asked for exactly what the steps say, no more and no
      fewer prompts. (R3, R6)
- [ ] On an Ubuntu 24.04 machine with default system settings that didn't build
      the package, a reviewer with the four tools installed downloads the package,
      follows the Ubuntu steps, and is asked for exactly what the steps say; no
      step changes a system setting, passes a flag or changes permissions. (R4, R6)
- [ ] On each system, the reviewer opens bunki from the launcher (Launchpad or the
      app grid), not a terminal, and within 10 seconds sees their own tasks in a
      bunki window that has no browser address bar. (R6, R7, R8, R19)
- [ ] On each system, the reviewer opens a task whose conversation has at least
      500 items, scrolls from the first item to the last, and every item is drawn.
      An automated test also renders a 500-item conversation and finds all 500
      items in the page. (R17)
- [ ] On a machine where niwa is installed only in a directory the login shell
      adds to PATH (not on the launcher's default PATH), bunki opened from the
      launcher finds niwa and shows tasks. (R8)
- [ ] With niwa removed from every directory bunki searches, opening bunki from
      the launcher shows a message naming niwa, saying none was found, and naming
      0.49.0 as needed; no bunki-core process is running while that message
      shows. (R11)
- [ ] With a niwa older than 0.49.0 first on the person's PATH, opening bunki
      shows a message naming niwa, the file it found, the version it reported and
      0.49.0 as needed; no bunki-core process is running while that message shows.
      (R10, R11)
- [ ] With a tool whose version output bunki can't parse, bunki names that tool
      as unreadable and starts nothing. (R11)
- [ ] The macOS and Ubuntu install steps list niwa 0.49.0, koto 0.48.0, shirabe
      0.66.0 and Claude Code 2.1.183 as the minimums, and the app enforces the
      same four values. (R10)
- [ ] After the reviewer closes bunki's window on each system, no process whose
      executable is bunki's app or bunki-core, and no niwa started by bunki-core,
      is running five seconds later. (R12)
- [ ] After the app process is killed with SIGKILL, bunki-core is gone within five
      seconds. (R13)
- [ ] Opening bunki from the launcher while it's already running brings the
      existing window forward and the number of bunki-core processes stays at
      one. (R14)
- [ ] bunki-core listens on the same loopback address after bunki is quit and
      opened again. With that port taken by another program, opening bunki shows
      a message naming the port and no bunki-core is running. (R15)
- [ ] After opening, using and closing bunki, the only files bunki created or
      changed are under the documented per-user location; nothing changed under
      the toolkit's directories, any workspace or the harness's record directory.
      (R16)
- [ ] The installed bunki window, pointed by a link in a conversation at an outside
      address, doesn't load that address inside itself. (R7)
- [ ] With the network disconnected, bunki opens and shows the task list. (R2)
- [ ] The repository's existing read-only checks (lint bans, dependency-graph
      check, sentinel) pass on the pull request that adds the desktop app, and
      their self-tests still catch their planted violations. (R18, R21)
- [ ] The build fails when the macOS bundle's ad-hoc signature doesn't verify,
      when the Ubuntu package lacks its sandbox profile, or when a package's
      bunki-core is for the wrong architecture or lacks the embedded page. (R20)
- [ ] The desktop app installs its dependencies from a committed lockfile with
      install scripts disabled. (R20)
- [ ] A program bunki starts can read SSH_AUTH_SOCK and HOME as the person's login
      shell sets them, checked by a test of the environment bunki builds. (R9)

## Out of Scope

- **Code signing with a developer certificate, notarization and automatic
  updates.** They need certificates and release infrastructure this first package
  goes without; the ad-hoc signature on macOS is only what Apple Silicon needs to
  run the app at all.
- **Ubuntu 22.04, other Linux distributions, Linux on arm64 and Windows.** One
  version of each system proves the package; more come later.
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
