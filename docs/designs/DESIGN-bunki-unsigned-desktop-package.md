---
schema: design/v1
status: Draft
problem: |
  bunki-core is a Go server a developer starts by hand in a terminal, and its
  page is read in a browser tab. Turning it into an installable desktop app
  means wrapping the page in a window of its own, starting and stopping
  bunki-core with that window, finding niwa and the rest of the toolkit
  without the terminal's PATH, and producing unsigned macOS and Ubuntu 24.04
  packages from every change's build, all without widening what bunki-core may
  read, write or run.
upstream: docs/prds/PRD-bunki-unsigned-desktop-package.md
---

# DESIGN: bunki unsigned desktop package

## Status

Draft

## Context and Problem Statement

Today bunki is one Go binary, bunki-core (`core/cmd/bunki-core`). It listens on
127.0.0.1 port 7471 by default (`--port` changes it, 0 picks a free one),
prints its address as the first line of its output, and serves a React page
(`ui/`) that's embedded when the binary is built with the `embedui` tag. It
reads niwa's session listing by running `niwa sessions --json` in its own
process group with an environment cut down to PATH, HOME, LANG, the LC_
variables and the three XDG directory variables. It stops cleanly only on an
interrupt (Ctrl-C); any other signal ends it at once, and a niwa it had
started at that moment keeps running. The repository holds read-only guards
around it: lint bans, a dependency allowlist, a sentinel that runs the built
binary and checks it changed nothing, and self-tests that prove each guard
still catches a planted violation. CI builds and tests bunki-core on Ubuntu and
macOS and builds a release snapshot with goreleaser; a version tag publishes
bunki-core archives. There's no desktop code, no packaging, and no install
document.

The requirements set by the PRD, restated in the terms this design answers:

- **Packages per change.** Every pull request and every push to main builds an
  Apple Silicon disk image, an Intel disk image and an Ubuntu 24.04 amd64 deb
  package. Each is a separate download named with its system, architecture and
  short commit hash, kept 14 days, and a failed package build fails the checks.
  Each holds a bunki-core of its own architecture from the same commit with the
  page embedded, and the app needs no network to start.
- **Install without surprises.** The macOS app is ad-hoc signed so macOS 15 and
  later offer "Open Anyway" in System Settings, with a terminal fallback that
  clears the quarantine flag. The Ubuntu package installs with
  `sudo apt install` and runs with the Chromium sandbox on under 24.04's
  user-namespace restriction, with no setting changed. Written steps for both
  systems list every prompt, the GitHub sign-in a download needs, the minimum
  tool versions, the folders bunki writes, and how to uninstall.
- **A window of its own.** The app appears as "bunki" in the launcher and shows
  bunki-core's page in a window with no address bar. The window never leaves
  bunki-core's address; a link elsewhere opens in the default browser.
- **Finding the toolkit.** A launcher-started app doesn't get the PATH the
  person's terminal has: on macOS it gets `/usr/bin:/bin:/usr/sbin:/sbin`, and
  on Ubuntu it gets what `~/.profile` sets, which may put an old tool first and
  never includes directories that only `~/.bashrc` adds. The app must build its
  PATH from the person's login shell, read with a 5-second limit, followed by a
  fixed list of install directories, and keep the rest of that shell's
  environment (SSH agent, git and GitHub settings and tokens) for a later
  feature that starts tasks. What bunki-core passes to niwa doesn't change.
- **Checking versions.** niwa 0.49.0, koto 0.48.0, shirabe 0.66.0 and Claude
  Code 2.1.183 are the minimums. Each version command gets 5 seconds. When any
  tool is missing, too old or unreadable, the window lists each one with the
  file found, the version read, the version needed and where its install
  instructions are, and nothing else starts.
- **Lifetime.** Closing the window, Quit, or the quit shortcut ends every bunki
  process within 5 seconds. If the app's main process is killed or crashes,
  bunki-core and its children end within 5 seconds anyway. A second launch
  brings the existing window forward. bunki-core always listens on port 7471;
  a busy port is named. If bunki-core can't start, is slow to print its
  address, or exits, the window says so with its exit status and last error
  line.
- **Files.** bunki writes only to `~/Library/Application Support/bunki` and
  `~/Library/Logs/bunki` on macOS and `$XDG_CONFIG_HOME/bunki` (or
  `~/.config/bunki`) on Ubuntu.
- **Limits held.** A conversation of 500 items opens with every item in the
  page. bunki-core stays read-only and every existing check keeps passing. The
  window shows tasks within 10 seconds of the launcher click.

The technical problem is therefore four problems that meet in one process: a
desktop shell that owns bunki-core's lifetime, an environment reader that has
to run the person's shell without hanging on it, a bunki-core change small
enough to stay inside the read-only guards, and a CI build that produces and
checks three packages on two kinds of runner.

## Decision Drivers

- **bunki-core stays read-only and guarded.** Any change to it has to pass the
  lint bans, the dependency allowlist and the sentinel unchanged. That rules
  out, for example, importing `syscall` into `main.go` to watch more signals.
- **Nothing outlives the app.** The lifetime guarantee has to hold when the
  main process is killed, not only on a clean quit, so it can't depend on the
  app running cleanup code.
- **The Chromium sandbox stays on.** On Ubuntu 24.04 that needs an AppArmor
  profile installed by the package; on both systems the page runs with no Node
  access.
- **No certificates, no release infrastructure.** Signing is ad-hoc, packages
  come from CI artifacts, and nothing updates itself.
- **The person's shell is untrusted for timing.** Shell startup files can hang,
  prompt, or print noise. The read must be bounded, must never take a terminal,
  and must survive output before and after the environment.
- **Reused as-is by the next feature.** Where the app keeps its files and how
  it finds the toolkit are settled here once, in a form the task-starting
  feature adopts without change.
- **Small, checkable builds.** Exact dependency versions, a committed lockfile,
  install scripts off, and CI checks that fail a package before anyone
  downloads it.
- **One toolchain each.** The repository already uses Node 22 for the page and
  Go for bunki-core. The desktop app should add no third language.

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
