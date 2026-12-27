---
schema: design/v1
status: Current
problem: |
  bunki-core is a Go server a developer starts by hand in a terminal, and its
  page is read in a browser tab. Turning it into an installable desktop app
  means wrapping the page in a window of its own, starting and stopping
  bunki-core with that window, finding niwa and the rest of the toolkit
  without the terminal's PATH, and producing unsigned macOS and Ubuntu 24.04
  packages from every change's build, all without widening what bunki-core may
  read, write or run.
decision: |
  An Electron app in a new desktop/ directory owns bunki-core's lifetime. On
  each start it reads the person's login shell under a 5-second limit, builds
  a PATH from it and a fixed list of install directories, checks niwa, koto,
  shirabe and Claude Code against their minimums, and only then starts
  bunki-core on 127.0.0.1 port 7471 with a new --exit-with-stdin flag, so
  bunki-core and its niwa end whenever the app does, killed or not. One
  sandboxed window stays on bunki-core's address. Files live in Electron's
  per-user folders under the name bunki. electron-builder makes an ad-hoc
  signed zip per Mac architecture, a Linux tarball and a deb with the
  AppArmor profile Ubuntu 24.04 needs, and two CI jobs check and upload each
  for 14 days. A version tag publishes the same packages, built in read-only
  jobs, to a GitHub release with one checksums.txt over every asset and a
  build-provenance attestation for each; only the publishing job can write.
  The release feeds four install routes: install.sh, a Homebrew cask, a
  signed apt repository and tsuku.
rationale: |
  Electron keeps the page in the same Chromium it's tested in and adds no
  language beyond Node and Go; electron-builder is the packager whose deb works
  with 24.04's sandbox rules, and an ad-hoc signature is what lets macOS offer
  its normal approval. Closing a pipe is the one exit signal the operating
  system delivers even when the app is killed, and reading it needs no
  package the read-only guards ban. Reading the login shell finds tools where
  the person's terminal does, while the fixed list and the time limit keep a
  broken shell from stopping bunki. The file locations and toolkit finder are
  set out in their own section so the task-starting feature reuses them.
upstream: docs/prds/PRD-bunki-unsigned-desktop-package.md
decision_provenance: inline-resolved
---

# DESIGN: bunki unsigned desktop package

## Status

Current

Since this design, the list of programs bunki-core runs grew by one, koto, in one
shape only: `koto session list --execution-dir <folder>`, run from a session's
instance folder to read the step its running workflow is at, and started only
by `core/internal/kotorun`. That added nothing else to what it
runs. The workflow step line design has the reasons.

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

- **Packages per change.** Every pull request that's ready for review and every
  push to main builds an Apple Silicon disk image, an Intel disk image and an
  Ubuntu 24.04 amd64 deb package. Each is a separate download named with its
  system, architecture and short commit hash, kept 14 days, and a failed package
  build fails the checks. A draft runs the Linux jobs only (#240). Each package
  holds a bunki-core of its own architecture from the same commit with the page
  embedded, and the app needs no network to start.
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
  page. bunki-core writes only under its data folder, which the app puts
  inside its own folder, and every existing check keeps passing. The
  window shows tasks within 10 seconds of the launcher click.

The technical problem is therefore four problems that meet in one process: a
desktop shell that owns bunki-core's lifetime, an environment reader that has
to run the person's shell without hanging on it, a bunki-core change small
enough to stay inside the read-only guards, and a CI build that produces and
checks three packages on two kinds of runner.

## Decision Drivers

- **bunki-core stays guarded.** Any change this feature makes to it has to pass
  the lint bans, the dependency allowlist and the sentinel unchanged. Its only
  writes are the ones the task-starting feature added, confined to
  `core/internal/appdata` and the data folder it's given. That rules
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

### Decision 1: Desktop shell and packaging toolchain

Resolved inline.

The app has to show the existing React page in a window, start a local Go
binary beside it, and come out as an ad-hoc signed macOS disk image per
architecture and a deb package that works with Ubuntu 24.04's sandbox rules.

Key assumptions:

- electron-builder 26.x keeps installing its AppArmor profile and
  `chrome-sandbox` permissions from its deb template.
- Electron's npm package can be installed with install scripts off, because
  electron-builder fetches the Electron runtime it packages on its own.

#### Chosen: Electron, packaged with electron-builder

The app is an Electron main process in TypeScript that starts bunki-core and
opens one `BrowserWindow` on its address. electron-builder builds a DMG per Mac
architecture with an ad-hoc signature (identity `-`) and a deb for amd64.
Electron runs the page in the same Chromium on both systems, so the page
behaves as it does in a browser today. The toolkit stays at Node and Go. The
deb target is the reason to pick electron-builder over Forge: it installs the
AppArmor profile that lets Chromium's sandbox create user namespaces on 24.04.
The ad-hoc signature matters on Apple Silicon, where macOS calls a fully
unsigned app "damaged" and offers no approval; ad-hoc signed, it gets the
ordinary "Apple could not verify" dialog and "Open Anyway".

#### Alternatives Considered

- **Electron Forge.** Its deb maker installs no AppArmor profile, so on 24.04
  the app would start only with the sandbox off.
- **Tauri.** Adds Rust and runs the page in the system web view (WKWebView on
  macOS, WebKitGTK on Ubuntu), so the page would render differently per system
  and differently from the browser it's tested in.
- **Wails.** Go, which the repository has, but the same split between system
  web views, and a second Go program inside the module the read-only guards
  watch.
- **AppImage for Ubuntu.** On stock 24.04 it runs without the sandbox or not at
  all without `libfuse2t64`, and it gets no launcher entry unless the person
  adds one.

### Decision 2: Building the PATH and environment, and checking versions

Resolved inline.

A launcher-started app gets the session's environment, not the terminal's. On
macOS that's launchd's `/usr/bin:/bin:/usr/sbin:/sbin`. On Ubuntu it's what
`~/.profile` set at login, which never includes what `~/.bashrc` adds, and on
a real machine it put a years-old koto ahead of the current one. The PRD sets
the rule: find tools where the person's login terminal would, fall back to a
fixed directory list, and keep the shell's environment for later tasks.

Key assumptions:

- bash, zsh and sh accept `-l -i -c <command>`; other shells (fish, nushell)
  get only the fixed list.
- Startup files may print text, so the environment is read between markers.

#### Chosen: read the login shell once, then append a fixed list

On every start, before bunki-core runs, the main process starts the person's
login shell (`os.userInfo().shell`, falling back to `$SHELL`, then
`/bin/sh`) as `<shell> -l -i -c '<print marker; env -0; print marker>'`, with
standard input from `/dev/null`, in its own process group, and kills the group
after 5 seconds. The text between the markers is the shell's environment. The
PATH bunki uses is that environment's PATH, then the fixed list (on both
systems `~/.tsuku/bin`, `~/.tsuku/tools/current`, `~/.local/bin`,
`~/.claude/local`; on macOS `/opt/homebrew/bin` and `/usr/local/bin`; on
Ubuntu `/usr/local/bin` and `/home/linuxbrew/.linuxbrew/bin`), then the
system default PATH, with duplicates removed. Each tool is the first
executable of its name on that PATH. Its version command runs with that
environment and a 5-second limit: `niwa --version`, `koto version --json`,
`shirabe --version`, `claude --version`. The first dotted version number in
the output (for koto, the `version` field) is compared with the minimum by
numeric major, minor and patch; anything after a hyphen is ignored.

This is what VS Code does for the same problem, adapted to the PRD's limit.
The fixed list means a shell that hangs or prints garbage still leaves bunki
able to find a tsuku-installed toolkit, and the result says the shell wasn't
read.

#### Alternatives Considered

- **Fixed directory list only.** Simple and fast, but it misses tools a person
  installed somewhere the list doesn't name, and it can't carry the SSH agent
  or git and GitHub settings to later tasks.
- **Non-interactive login shell.** Skips `~/.bashrc`, where tsuku, nvm and
  similar tools often add their directories, so it repeats the launcher's
  problem.
- **A shell-environment npm package.** About sixty lines of code for a new
  dependency, with no control over the process group or the timeout.

### Decision 3: Ending bunki-core when the app ends

Resolved inline.

The PRD needs bunki-core and anything it started gone within 5 seconds of a
quit and of a killed or crashed main process. bunki-core stops cleanly only on
an interrupt today, and a killed main process runs no cleanup.

Key assumptions:

- When a process dies, the operating system closes its end of every pipe, so a
  child reading the other end sees end of file. This holds on macOS and Linux
  whatever killed the parent.

#### Chosen: an `--exit-with-stdin` flag on bunki-core

With `--exit-with-stdin`, bunki-core reads standard input until end of file,
discarding what it reads, and treats end of file the way it treats an
interrupt: it shuts the server down, which cancels any running
`niwa sessions --json`, whose cancel already kills niwa's whole process group.
A task start's dispatch or a send's retask runs apart from the request, so it
gets 2 seconds to finish and is then cancelled the same way, which kills its
process group too; the whole shutdown takes at most 3 seconds. A workspace
make or a retry gets longer, and the app waits longer for it: see Decision 4
in [DESIGN-bunki-make-workspace.md](DESIGN-bunki-make-workspace.md).
The app starts bunki-core with a pipe on standard input and never writes to
it. On quit it closes the pipe and waits up to 3.5 seconds for bunki-core to
exit, longer than bunki-core's own shutdown, then kills
it, which leaves the app 1.25 of the PRD's 5 seconds for its own exit once
the kill below has read bunki-core's process groups. If the main process dies, the pipe closes by itself. The
change uses `io` and `os` only, so the lint bans and dependency allowlist
don't move, and without the flag bunki-core behaves exactly as today.

SIGTERM to the main process, as a logout, a system shutdown or `kill` sends
it, quits the app exactly as closing its last window does. Electron's main
process handles SIGTERM, SIGINT and SIGHUP itself: Chromium's shutdown
handler turns the first one into the app's ordinary quit, so `before-quit`
runs (every window open stays in the window record) and then `will-quit`,
which closes bunki-core's standard input and waits for it as above. A task
start or a send still waiting on niwa gets the same 2 seconds as at a window
close before bunki-core kills its process group, and the app exits only once
bunki-core has. The app adds no signal handler of its own: Chromium installs
its handler over Node's, so a `process.on('SIGTERM')` in the main process is
never called, and the installed-app test sends SIGTERM during a send and
holds the app to this. A second signal during that wait ends the main
process at once, as Chromium's handler allows only one graceful quit;
bunki-core then stops on its closed standard input, as it does when the app
is killed.

When bunki-core doesn't exit within the 3.5 seconds, the app ends the
process groups bunki-core started before it kills bunki-core, since a
bunki-core that is killed outright runs none of its own shutdown. It stops
bunki-core with SIGSTOP, so it can neither start another run nor reap one;
lists, with `ps`, every process whose parent is bunki-core and which leads
its own process group, which is each niwa and koto run bunki-core started;
sends SIGKILL to each of those groups; and then sends SIGKILL to bunki-core.
Reading the list while bunki-core is stopped means none of those process ids
can be reused before its group is killed. The read is limited to 250
milliseconds (`GROUP_READ_TIMEOUT_MS` in `desktop/src/main/core.ts`), and a
read that fails or runs out kills bunki-core alone, as before. The same
kill is used wherever the app kills bunki-core: at the stop, at the start
limit, and when it prints something other than its address. This works the
same on Linux and macOS and needs no change to bunki-core, and a group a run
started that left its parent's group on purpose (the detached session
`niwa dispatch --detach` starts) isn't touched, just as bunki-core's own
cancel leaves it. Three things it can't reach: a process a run started that
left the run's group on its own (with `setsid`, say), a group whose leader
has already exited, so that no child of bunki-core leads it any more, and,
if the app itself is killed during the read, bunki-core, which is then left
stopped. Each needs a run to misbehave or the app to die inside a window of
a quarter of a second, after bunki-core had already ignored its stop.

#### Alternatives Considered

- **Handle SIGTERM in bunki-core.** Needs `syscall` in `main.go`, which the
  read-only guards ban, and does nothing when the main process is killed with
  SIGKILL and never sends a signal.
- **Linux parent-death signal.** Linux only, and needs `syscall` too.
- **Poll the parent's process id.** Adds latency to every exit, and a reused
  process id can keep an orphan alive.
- **A signal handler in the main process for SIGTERM.** Chromium's handler
  replaces Node's, so `process.on('SIGTERM')` never runs, and Electron's own
  handling already does what the window close does.
- **A parent-death signal on every niwa run, for the kill.** Linux has one
  (bunki-core already sets it for a workspace make), macOS has none, so it
  would leave the kill's orphans on macOS.
- **bunki-core writing the process groups it started to a file the app
  reads.** Another write the read-only guards would have to allow, and a file
  left by a crash could name a group whose id was since reused.

### Decision 4: Where the app keeps its files

Resolved inline.

Chromium writes window state, caches and local storage; the app writes a log.
The PRD limits all of it to per-user folders each system designates, and the
next feature has to store its own files in the same place.

Key assumptions:

- Setting the app name to `bunki` before Electron's `ready` event makes every
  Electron path use it.

#### Chosen: Electron's per-user paths with the name fixed to "bunki"

The app calls `app.setName('bunki')` before `ready`, then uses Electron's own
paths: `userData` is `~/Library/Application Support/bunki` on macOS and
`$XDG_CONFIG_HOME/bunki` (or `~/.config/bunki`) on Ubuntu. Logs go to
`~/Library/Logs/bunki` on macOS (`app.setAppLogsPath()` with no argument) and
to `logs/` inside `userData` on Ubuntu. No crash reporter is started, so crash
dumps stay local. The next feature gets the same folders from
`app.getPath('userData')` and `app.getPath('logs')` with no code of its own.

#### Alternatives Considered

- **`~/.bunki`.** A dot folder the systems' own tools don't know about, and one
  more place to document.
- **`$XDG_STATE_HOME/bunki` for Ubuntu logs.** The XDG-correct place, but a
  second folder to name and remove at uninstall, for no reader who needs it.

### Decision 5: Building, checking and publishing the packages in CI

Resolved inline.

Every pull request that's ready for review (#240) and every push to main has to
produce three separately downloadable packages, each checked before it's
offered, and a failed build has to fail the checks.

Key assumptions:

- An Apple Silicon macOS runner can build the Intel DMG with electron-builder.
- Fourteen days is within the repository's artifact retention limit.

#### Chosen: a `desktop` job on Ubuntu and a `desktop-macos` job on macOS

Two new jobs in `ci.yml` run after the `ui` job, which built the page when
this was decided. A job of its own, `page`, builds it now, and both wait for
that one; [the CI notes](../../notes/ci.md) describe today's jobs. `desktop` runs on
`ubuntu-24.04`: it builds the deb, checks it with `scripts/check-deb.sh`,
installs it with `apt` and runs the installed-app test against it under
`xvfb-run` with openbox. `desktop-macos` runs on `macos-latest`: it builds
both macOS packages (first DMGs, now zips; see Phase 4) and checks each with
its check script. Each job builds
bunki-core with `go build -tags embedui` for each architecture it packages,
the same flags the `core` job uses, installs the desktop dependencies with
`npm ci --ignore-scripts`, runs the unit tests and electron-builder, checks
the result, and uploads each file with `actions/upload-artifact` set to
`archive: false` and `retention-days: 14`.

#### Alternatives Considered

- **goreleaser for the desktop packages.** It builds bunki-core well but has no
  Electron packaging.
- **Build only on version tags.** The PRD asks for packages per change so a
  reviewer can try a pull request.
- **One universal macOS image.** Twice the download, and a single file hides
  which architecture failed a check.

## Decision Outcome

The five choices fit as one shape: an Electron app in a new `desktop/`
directory owns bunki-core's life. On start it reads the person's login shell
under a 5-second limit, builds a PATH from it and a fixed list, checks the four
tools' versions, and only then starts bunki-core on port 7471 with
`--exit-with-stdin` and the person's environment. It opens one sandboxed window
on bunki-core's address and keeps it there. Its files live in Electron's
per-user folders under the name `bunki`. Closing the window quits the app,
which closes bunki-core's standard input; a killed app closes it too, so
bunki-core never outlives the app. CI packages the app with electron-builder
into ad-hoc signed DMGs and a deb carrying the AppArmor profile, checks each,
and offers each as its own download for 14 days.

The one change to bunki-core is a flag that reads standard input. Everything
else is new code outside the module the read-only guards watch, so the guards,
their self-tests and the existing CI jobs run unchanged.

## Solution Architecture

### Overview

```
launcher
  └─ bunki (Electron main process, desktop/src/main)
       1. single-instance lock
       2. read login shell (5 s) ──> environment E, PATH P
       3. version checks on P (5 s each) ──fail──> tool-check page, start nothing
       4. bunki-core --port 7471 --data-dir <userData>/core --exit-with-stdin
             (env E with PATH P, stdin pipe)
             └─ niwa sessions --json  (own process group, env cut down as today)
       5. BrowserWindow on http://127.0.0.1:7471/#<start code>   (sandboxed renderer)
```

### Components

- **`desktop/`**, a new npm package beside `ui/`, with its own
  `package.json` (exact versions), `package-lock.json`, `tsconfig.json` and
  `electron-builder.yml`. esbuild (the bundler `ui/` already uses) compiles the
  main process to one file. The modules with no Electron dependency have unit
  tests under plain Node, and the installed-app test
  (`desktop/test/installed.test.mjs`) starts the installed app with
  `--remote-debugging-port=0` and drives its window over the DevTools protocol,
  through playwright-core's `connectOverCDP`. Apart from its two bundled pages
  it holds no page code: the window shows what bunki-core serves.
- **`desktop/src/main/main.ts`**: app start-up and lifetime. Sets the name,
  takes the single-instance lock (a second launch focuses the existing window
  and exits), runs the toolkit check, starts bunki-core, opens the window, and
  quits on `window-all-closed` on both systems.
- **`desktop/src/main/toolkit.ts`**: the shared toolkit finder. Reads the login
  shell, builds the PATH, resolves the four tools, reads and compares their
  versions (all four version commands at once, so the check takes at most 5
  seconds after the shell read), and returns a result the tool-check page
  renders. The page has no retry button: the person fixes the tool and opens
  bunki again, as the PRD describes. Has no Electron
  dependency, so it's unit-tested under plain Node with a stand-in shell and
  stand-in tools.
- **`desktop/src/main/core.ts`**: starts bunki-core from
  `process.resourcesPath/bunki-core` with `--data-dir` set to the `core`
  folder inside the app's own folder (Electron's `userData`, so
  `~/.config/bunki/core` on Ubuntu), waits up to 25 seconds for its first
  output line (longer than the two niwa calls bunki-core makes before
  printing: the 10-second version probe and, when held messages are left
  over, the 10-second workspace list, both limits in
  `core/internal/niwarun/niwarun.go`), recognizes the busy-port exit, keeps the last line of its error
  output, and stops it on quit, killing it, with the process groups it
  started, if it's still running after 3.5 seconds.
- **`desktop/src/main/window.ts`**: the `BrowserWindow` with
  `sandbox: true`, `contextIsolation: true`, `nodeIntegration: false`,
  `webviewTag: false` and no preload script. `will-navigate`,
  `will-frame-navigate` and `will-redirect` cancel any navigation page content
  starts away from bunki-core's origin (the main process's own `loadFile` of a
  bundled page doesn't pass through them); `setWindowOpenHandler` denies every
  new window. An outside `http:` or `https:` address goes to the default
  browser: on macOS through `shell.openExternal`, on Linux by starting
  `xdg-open` detached with the app's environment but the launcher's own
  `XDG_DATA_HOME` and `XDG_CACHE_HOME` (or neither, when the launcher set
  neither), since the app points its own at folders inside its app data. The
  rule for which addresses leave the window lives in `navigation.ts`, which
  has no Electron dependency. Electron's default menu, with Reload and Toggle
  Developer Tools, is replaced: Linux has no menu, and macOS has only the app,
  Edit and Window menus, built from their roles. main.ts's session permission
  request and check handlers deny everything.
- **`desktop/src/pages/`**: two static HTML pages packaged with the app, one
  listing failing tools and one for a stopped or unreachable bunki-core. The
  main process loads them with a query string carrying the data; their only
  script renders it as text, and a content security policy allows nothing but
  their own packaged script and style. These are the only pages besides bunki-core's
  that the window shows.
- **bunki-core**: unchanged except for `--exit-with-stdin` in
  `core/cmd/bunki-core/main.go`, which also makes the server's request
  contexts children of the run context (`http.Server.BaseContext`), so a
  `niwa sessions --json` in flight is cancelled, with its process group, the
  moment standard input closes. A dispatch or retask in flight, which runs
  apart from its request, gets 2 seconds (`RunGrace` in
  `core/internal/api/runs.go`) and is then cancelled with its process group;
  a retask cut off this way keeps its text as a returned held message.
- **`docs/install/macos.md`** and **`docs/install/ubuntu.md`**: the install
  steps, linked from the README.
- **CI `desktop` and `desktop-macos` jobs** in `.github/workflows/ci.yml`,
  with `desktop/scripts/check-deb.sh` and `desktop/scripts/check-zip.sh` (and the tarball with `check-tar.sh`)
  checking the packages they build.

### Key Interfaces

bunki-core's command line gains one flag:

```
bunki-core --data-dir DIR [--port N] [--workspace-root DIR]... [--exit-with-stdin]
```

With the flag, end of file on standard input ends bunki-core as an interrupt
does (exit 0 after a shutdown of at most 3 seconds). The task-starting
feature later made `--data-dir DIR` required; the app passes the `core` folder
inside its own folder. The app relies on two existing outputs: the first
standard-output line, `http://127.0.0.1:7471/#<start code>`, and
the error line `bunki-core: can't listen on 127.0.0.1 port 7471: ...` with exit
status 1 when the port is taken, which the app shows as "port 7471 is busy".

`toolkit.ts` exports:

```ts
type ToolName = 'niwa' | 'koto' | 'shirabe' | 'claude';
interface ToolResult {
  name: ToolName;
  path: string | null;          // file found, or null when none
  version: string | null;       // version read, or null
  minimum: string;              // e.g. "0.49.0"
  installUrl: string;
  problem: 'ok' | 'missing' | 'too-old' | 'unreadable';
  detail?: string;              // why unreadable (timeout, exit status, no version)
}
interface Toolkit {
  env: Record<string, string>;  // launcher env overlaid with the shell's, PATH rebuilt
  shellRead: 'ok' | 'timeout' | 'failed' | 'unsupported-shell';
  shell: string;                // the login shell's name, e.g. "fish"
  shellTimeoutMs: number;       // the shell read's limit, which the page states
  tools: ToolResult[];
}
interface FindOptions {
  shell?: string;
  home?: string;
  platform?: NodeJS.Platform;
  shellTimeoutMs?: number;
  versionTimeoutMs?: number;
  systemDirs?: string[];        // replaces the system folders
}
function findToolkit(launchEnv: NodeJS.ProcessEnv, opts?: FindOptions): Promise<Toolkit>;
```

`launchEnv` is the environment the app was started with, copied before the
app changes its own. The options exist for tests; the app passes none.

### Data Flow

1. The launcher starts the main process with the session environment.
2. `findToolkit()` reads the shell and the versions. With every tool `ok`,
   `env` goes to bunki-core; otherwise the tool-check page shows each failing
   `ToolResult`, plus the shell-read status when it isn't `ok`, and nothing
   else starts.
3. bunki-core starts with `env`, prints its address, and the window loads it.
   bunki-core passes niwa only its existing cut-down environment, so the extra
   variables stay with bunki-core for a later feature.
4. The page fetches `/api/...` from bunki-core as in a browser.
5. Quit, from the last window closing or from SIGTERM, closes bunki-core's
   standard input. bunki-core cancels every request
   context, which kills any running listing niwa's process group within
   niwarun's half-second wait, and shuts the server down. A dispatch or
   retask still running gets 2 seconds, then is cancelled the same way, so
   bunki-core exits within 3 seconds. If bunki-core is somehow still
   there after 3.5 seconds, the app stops it, kills the process group of
   each niwa or koto run it started, then kills it and exits, so the kill
   can't leave a run behind. Both limits are longer when a workspace make or
   a retry is running.

No state is written besides Chromium's own files, the app log and
bunki-core's data folder (`core/`, its lock and held messages) under the
folders named in the next section.

## Shared Decisions: App Files and Finding the Toolkit

This section is written to be adopted as-is by the next bunki feature, the one
that starts tasks and talks to them. Both decisions live in code the app
already exports, so that feature calls them rather than re-deciding them.

**Where the app keeps its files.** The app name is fixed to `bunki` before
Electron starts, and every file the app writes goes under Electron's per-user
paths:

| What | macOS | Ubuntu 24.04 |
|------|-------|--------------|
| App data (`app.getPath('userData')`): window and browser-engine state, and any file a later feature stores | `~/Library/Application Support/bunki` | `$XDG_CONFIG_HOME/bunki`, or `~/.config/bunki` when unset |
| Logs (`app.getPath('logs')`) | `~/Library/Logs/bunki` | `~/.config/bunki/logs` (inside app data) |

Nothing is written anywhere else: not in the toolkit's directories, not in
any workspace or repository, not in the harness's records. A later feature
adds its own files as subfolders of app data, as bunki-core now does: the app
starts it with `--data-dir` set to `core` inside app data, which bunki-core
makes owner-only (mode 0700) and is the only place it writes. Both install documents name
these folders as the ones to delete for a full uninstall.

**How a launcher-opened app finds the toolkit.** A launcher doesn't start apps
from the person's terminal, so its PATH isn't the terminal's. On macOS it's
launchd's `/usr/bin:/bin:/usr/sbin:/sbin`. On Ubuntu it's what `~/.profile`
set at login, so `~/.tsuku/tools/current`, where tsuku puts niwa, koto and
shirabe, is not on a launcher PATH unless the person's `~/.profile` adds it,
and anything `~/.bashrc` adds is missing. `findToolkit()` in
`desktop/src/main/toolkit.ts` settles it on every start:

1. Run the login shell from the user record as an interactive login shell
   (`-l -i -c`), standard input from `/dev/null`, in its own process group,
   killed after 5 seconds, and read its environment between markers. bash,
   zsh and sh are read this way; other shells, a timeout or a failure give no
   shell environment, and the result records which.
2. Build PATH as: the shell's PATH, then `~/.tsuku/bin`,
   `~/.tsuku/tools/current`, `~/.local/bin`, `~/.claude/local`, then on macOS
   `/opt/homebrew/bin`, `/usr/local/bin`, `/usr/bin`, `/bin`, `/usr/sbin` and
   `/sbin`, on Ubuntu `/usr/local/bin`, `/home/linuxbrew/.linuxbrew/bin`,
   `/usr/local/sbin`, `/usr/sbin`, `/usr/bin`, `/sbin` and `/bin`; duplicates
   are dropped, first one wins.
3. Each tool is the first executable file of its name on that PATH, found by
   path lookup, never by asking the shell (a shell function such as an
   interactive `niwa` wrapper doesn't count).
4. The environment handed on is the launcher's environment overlaid with the
   shell's, with PATH replaced by step 2's. It carries SSH_AUTH_SOCK, HOME,
   XDG_CONFIG_HOME, GH_CONFIG_DIR, GH_TOKEN, GITHUB_TOKEN and the GIT_
   variables when the shell sets them, so a later feature starting a task
   passes `Toolkit.env` to it unchanged. `LD_PRELOAD`, `LD_LIBRARY_PATH`,
   `DYLD_*`, `NODE_OPTIONS` and `ELECTRON_RUN_AS_NODE` are removed, and empty
   or relative PATH entries are dropped. The shell's output is read between
   markers carrying a per-read random value, and more than 1 MiB of it counts
   as a failed read.
5. Minimum versions are niwa 0.49.0, koto 0.48.0, shirabe 0.66.0 and Claude
   Code 2.1.183, read with `niwa --version`, `koto version --json`,
   `shirabe --version` and `claude --version`, all four at once, 5 seconds
   each. This list and step 2's directories are the source the code follows;
   Decision 2 explains why they were chosen.

**The local address.** bunki-core listens on 127.0.0.1 port 7471 on every
start, and with `--exit-with-stdin` it never outlives the app, so the port is
free again by the next start. A later feature can hand a task
`http://127.0.0.1:7471/` and expect it to reach bunki after a restart. The
port is predictable, so what guards the routes that change state is the
start code: bunki-core prints a single-use code in its address's fragment,
the window loads that address, and the page exchanges the code for a
credential that only lasts for that start. The task-starting feature's design
([DESIGN-bunki-start-and-talk-to-task.md](DESIGN-bunki-start-and-talk-to-task.md))
owns that code and credential, how they're made, where they live and how the
page gets them, and this design adds no second mechanism. The packaged app
asks only two things of it. The window loads the exact address bunki-core
prints, fragment included, so the start code reaches the page. And because
bunki-core starts fresh with every launch on the same port, a page that finds
a credential left from an earlier start must still accept the new one its
launch address carries.

## Implementation Approach

### Phase 1: bunki-core ends with its standard input

Add `--exit-with-stdin` to `core/cmd/bunki-core/main.go`: a goroutine reads
`os.Stdin` to end of file and cancels the run context, and the server's
`BaseContext` returns that context so in-flight niwa runs end with it. A
dispatch or retask, which runs apart from its request, gets a 2-second grace
and is then cancelled. Unit test with a pipe;
end-to-end tests that closing stdin ends the process and a fake niwa it was
running, and that a hanging dispatch and retask end within bunki-core's 3-second shutdown limit, under the app's 3.5-second
wait with the retask's text kept as a returned held message. The read-only checks, their self-tests and the sentinel run
unchanged. This goes first because the app depends on it and it's the only
change inside the guarded module.

Deliverables:

- `core/cmd/bunki-core/main.go`, `main_test.go`, `e2e_test.go`
- README flag description

### Phase 2: the desktop app with its window and lifetime

Create `desktop/` with Electron, TypeScript and esbuild at exact versions.
Implement `main.ts`, `core.ts`, `window.ts` and the stopped-core page: single
instance, start bunki-core with `--exit-with-stdin` from the resources folder
(or `BUNKI_CORE_BIN` in development), the 5-second start limit, the busy-port
message, navigation lock and external links, the replaced menu, quit on
window close, and the app name and log path. Unit tests under plain Node cover
`core.ts` against stand-in bunki-core scripts, the navigation rule and the
browser's environment in `navigation.ts`, and the stopped-core page's words.
The app's own behaviour is tested once it's installed (Phase 4). The existing
ui tests run unchanged.

Deliverables:

- `desktop/package.json`, `package-lock.json`, `tsconfig.json`,
  `src/main/{main,core,window,navigation}.ts`, `src/pages/core-stopped.html`
- `desktop/test/` unit tests

### Phase 3: finding and checking the toolkit

Implement `toolkit.ts` and the tool-check page, and call it before bunki-core
starts. Unit tests under Node with stand-in shells (one that prints noise
around the environment, one that sleeps past 5 seconds, one that isn't bash,
zsh or sh) and stand-in tools (missing, old, exactly the minimum, a hanging
version command, no version printed, two failing at once). The installed-app
test adds that a missing niwa shows the page and no bunki-core runs.

Deliverables:

- `desktop/src/main/toolkit.ts`, `src/pages/tool-check.html`, tests

### Phase 4: packages and the CI jobs

Add `electron-builder.yml`: app id, product name `bunki`, the runtime fuses
from the security section, mac target `zip` for
`arm64` and `x64` with identity `-`, `minimumSystemVersion` 15.0, linux
targets `deb` and `tar.gz` for `x64` with category Development,
`extraResources` taking `build/core/<os>-<arch>/bunki-core` to `bunki-core`
and the toolkit minimums to `toolkit-minimums`, and artifact names
`bunki-<version>-macos-arm64.zip`, `bunki-<version>-macos-x64.zip`,
`bunki-<version>-linux-x64.tar.gz` and `bunki_<version>_amd64.deb`, where
`<version>` (`BUNKI_VERSION`) is the short commit in CI and the tag without
its `v` in a release. The tarball also carries a 512-pixel icon, drawn by
`scripts/make-icon.mjs`, and a launcher entry template at its top. The
packages started as DMGs and a deb named for Ubuntu 24.04; the zip and the
tarball replaced the DMGs so one file per platform serves `install.sh`, the
Homebrew cask and a person unpacking it by hand. Both CI jobs install with
`npm ci --ignore-scripts` from the lockfile and check that every version in
`desktop/package.json` is exact.

The `desktop` job, on `ubuntu-24.04`, checks the deb with
`scripts/check-deb.sh`: an AppArmor profile for `/opt/bunki/bunki` and
`chrome-sandbox` in the package, the fuses read back by
`scripts/check-fuses.mjs`, and `go version -m` on the packaged bunki-core
showing an amd64 build with `-tags=embedui` and `vcs.revision` equal to the
build's commit. It also checks that the script fails a deb whose bunki can
run as Node. It then installs the deb with `apt` and runs the installed-app
test under `xvfb-run` with openbox, against a fake niwa: the window shows the
task list, a missing niwa and an old koto show the tool-check page with no
bunki-core running, closing or killing the app leaves no bunki, bunki-core or
niwa process, a second launch brings the first window forward, the busy-port
and stopped-core pages, the exact address bunki-core prints, outside links
reaching a stand-in `xdg-open` with the launcher's own XDG folders while
refused navigations leave the window put, every permission denied,
`ELECTRON_RUN_AS_NODE=1` not running Node, and a 500-item conversation whose
last item scrolls into view. The test starts the app with
`--remote-debugging-port=0` and drives the window over the DevTools protocol,
since the fuses turn off Node's inspector. Running the installed app covers
the packaged AppArmor profile and helper; a person still confirms it on a
desktop install, where the namespace restriction is certain to be on.

The same job checks the tarball with `scripts/check-tar.sh` (the same
contents and fuses as the deb, plus the icon's size and the launcher entry
template) and that it fails a tarball whose bunki can run as Node.

The `desktop-macos` job, on `macos-latest`, checks each zip with
`scripts/check-zip.sh`: `codesign --verify --deep --strict` and an ad-hoc
signature, `lipo -archs` on the app, its Electron framework and bunki-core
matching the zip's architecture, bunki-core's build settings and commit,
the bundle id and minimum macOS version in `Info.plist`, the bundled pages and
the fuses. It also checks that the script fails a zip holding the other
architecture's bunki-core and a bunki that can run as Node. The apps are not
launched in CI.

Each file uploads on its own with 14-day retention, and its SHA-256 goes to
the job summary. Upload runs for pushes to main and for pull requests from
branches in this repository; a fork's pull request runs the checks only.

Deliverables:

- `desktop/electron-builder.yml`, `.github/workflows/ci.yml` (`desktop` and
  `desktop-macos` jobs), `desktop/scripts/check-deb.sh`,
  `desktop/scripts/check-tar.sh`, `desktop/scripts/check-zip.sh`,
  `desktop/scripts/check-fuses.mjs`, `desktop/scripts/make-icon.mjs`,
  `desktop/linux/bunki.desktop.in`, `desktop/test/installed.test.mjs`

### Phase 5: install documents

Write `docs/install/macos.md` and `docs/install/ubuntu.md` from a walk-through
on each system with a CI-built package: the GitHub sign-in and 14-day expiry
first, the minimum versions, each prompt in order, the macOS terminal
fallback (`xattr -dr com.apple.quarantine /Applications/bunki.app`), the
folders the app writes, and uninstall. Link both from the README.

Deliverables:

- `docs/install/macos.md`, `docs/install/ubuntu.md`, `README.md`

### Phase 6: releases and the install routes

A version tag publishes the packages from one release, which four install
routes read: `install.sh`, a Homebrew cask, an apt repository and tsuku.

`release.yml` builds and checks the deb, the tarball and both zips from the
tagged commit in jobs with a read-only token, as CI does, with the tag's
version set into the packages. Another read-only job has goreleaser build
the bunki-core archives without publishing (its own checksums file is
turned off), embedding the same page build as the packages, and a third
gathers them with the packages and `install.sh` and writes one
`checksums.txt` over every file with `packaging/checksums.sh`. The one job
with write permissions checks out and builds nothing: it checks the files
against `checksums.txt`, attests each file's build provenance, and creates
the release as a draft before publishing it, so no one sees half a release.
The `snapshot` CI job runs the same checksum step over its archives.

`install.sh`, at the repository root and attached to every release, installs
per user without sudo and never edits shell startup files. It picks the zip
or the tarball for the machine, checks it against `checksums.txt` (failing
when there's no SHA-256 tool), copies `bunki.app` into `~/Applications` with
`ditto` on macOS, and on Linux unpacks into a version folder under
`${XDG_DATA_HOME:-~/.local/share}/bunki` with a `current` link, a launcher
entry pointing at it and the icon. It looks for niwa the way `toolkit.ts`
does, reading the minimum from the package's `toolkit-minimums` so it isn't
written down twice, and reports a missing or old niwa without failing.
`--uninstall` and `--purge` remove what it installed and the app's data.
`packaging/test-install.sh` runs it in a scratch home against the packages
each CI run builds, including a tampered package that must be refused.

`packaging/homebrew/bunki.rb` is a cask template that
`packaging/homebrew/update-cask.sh` fills from a release's `checksums.txt`;
nothing publishes it. `packaging/apt/build-repo.sh` builds an apt
repository signed with gpg, and a `release.yml` job runs it on the
release's deb alone, downloaded from the release and checked against its
`checksums.txt`, then uploads the result to an S3-compatible bucket, since
the deb is too large for GitHub Pages. It never reads the bucket back, so a
file planted there is never signed; apt offers only the latest release. That job
stays off until the owner sets `APT_PUBLISH` and the key and bucket settings
`packaging/apt/README.md` lists. CI tests it with a signing key made for the
run.

Deliverables:

- `.github/workflows/release.yml`, `.goreleaser.yaml`, `install.sh`,
  `packaging/checksums.sh`, `packaging/test-install.sh`,
  `packaging/homebrew/`, `packaging/apt/`

## Security Considerations

**Unsigned packages from CI.** The packages carry an ad-hoc signature, which
proves nothing about who built them, and the person approves them by hand. A
reviewer can trust a package only as far as they trust the pull request whose
CI run built it. bunki is a public repository, so any signed-in GitHub account
can download a build's files; the sign-in requirement limits anonymous
scraping, not who can fetch them. Three rules follow. Packages are built and
uploaded only for pushes to main and for pull requests whose branch is in this
repository; a pull request from a fork runs the tests but uploads no package,
so the build page never offers an installable file made from an outside
contributor's code. Each job writes the SHA-256 of every file it uploads to
the job summary, so a person can check that the file they approved is the one
CI built. The install documents send people only to this repository's own
workflow runs and say that a file from anywhere else shouldn't be approved.

**Released packages.** A version tag publishes the same packages, built from
the tagged commit, to the tag's GitHub release; that and CI's run pages are
the two places bunki comes from. The packages, the bunki-core archives and
`install.sh` are built, and one `checksums.txt` is written over every asset,
in jobs with the workflow's read-only token. Only the publishing job has
write permissions (`contents`, `id-token` and `attestations`), and it checks
out and builds nothing: it takes the gathered assets, checks them against
`checksums.txt`, attests each asset's build provenance with GitHub's
attestation action, and publishes the release from a draft so it never
shows half its files. Each install route checks against that file:
`install.sh` refuses a download whose SHA-256 doesn't match, and refuses to
run when there's no SHA-256 tool, the Homebrew cask carries the SHA-256 from
it, and the apt repository is signed with its own key and built new each time
from the release's own deb, checked against that release's `checksums.txt`. A
person can check a file's provenance with `gh attestation verify`. Signing
with a developer certificate and notarization stay out of scope; until they
exist, this is the trust model, and the documents say so.

**Supply chain.** The app adds Electron, electron-builder, esbuild,
`@electron/fuses` and playwright-core (the installed-app test's DevTools
protocol client) and their dependencies. `desktop/package.json` pins exact versions,
`package-lock.json` pins the tree with integrity hashes, and CI installs with
`npm ci --ignore-scripts`, so no dependency runs code at install time. The
Electron runtime is fetched in one explicit step, for the tests and for
packaging, and checked against the SHA-256 list Electron publishes with that
release. That list comes from the same GitHub release as the runtime, so it
catches a corrupted download, not a compromised Electron release; the pinned
version is the control for that. New CI steps pin third-party actions by commit
hash, as the existing jobs do, and run with the workflow's read-only token;
in the release workflow, only the publishing job described above can write,
and the apt job has no GitHub write permission, only the bucket's
credentials.

**Running the person's shell.** The shell read runs the person's own startup
files, which is what their terminal does every time they open it, so it runs
nothing the person doesn't already run, though a startup file that starts a
background program will now do so on every bunki launch too. It runs with no
terminal and standard input from `/dev/null`, so a startup file can't wait on a
prompt, and the whole process group is killed at 5 seconds. The markers around
the environment carry a random value generated for each read, so a startup file
can't forge them, and output past 1 MiB is discarded and counts as a failed
read. Only `NAME=value` pairs between the markers are kept; nothing in the
output is executed or passed to a shell. Empty and relative PATH entries are
dropped. Tool paths are resolved by file lookup and run with `execFile`, never
through a shell string.

**Credentials in the environment.** The environment the app keeps can hold
GH_TOKEN, GITHUB_TOKEN and SSH_AUTH_SOCK, and it reaches bunki-core in this
feature even though nothing here uses them, because the PRD requires the
environment to be in place for the task-starting feature. Before it's handed
on, loader and runtime-injection variables are removed: `LD_PRELOAD`,
`LD_LIBRARY_PATH`, `DYLD_*`, `NODE_OPTIONS` and `ELECTRON_RUN_AS_NODE`. It goes
to bunki-core and nowhere else: it isn't logged or written to disk, and
bunki-core still passes niwa only PATH, HOME, LANG, the LC_ variables and the
XDG directory variables, an allowlist with a test that this design doesn't
change. The renderer never sees it, because it has no Node access and no
preload script.

**The window and the Electron runtime.** The renderer runs with Chromium's
sandbox on, context isolation on, Node off and the `webview` tag off. The app
denies every permission request (camera, notifications, clipboard reads and the
rest) with session permission handlers. Navigation started by page content, in
the main frame or a sub-frame, is cancelled unless it stays on
`http://127.0.0.1:7471/`; the two bundled pages are loaded only by the main
process, which page content can't do. No second window opens; outside links go
to the default browser only when they're `http:` or `https:`, so a `file:` or
custom-scheme link in a conversation does nothing. On Linux the browser gets
the launcher's own XDG data and cache folders, not the ones the app set for
itself, so a browser it starts doesn't keep its files in bunki's folder. The
app replaces Electron's default menu, so Reload and Toggle Developer Tools
can't be reached from a menu or its shortcuts. The two bundled pages carry
a content security policy that allows only their own packaged script and
style, and render the data they're given as text, never as HTML. The packaged
runtime's fuses are set at build time: running as plain Node, the Node
inspector arguments and `NODE_OPTIONS` are off, and the app loads only from its
own archive with its integrity checked, so the installed `bunki` binary can't
be turned into a general-purpose Node interpreter.

**Ubuntu's sandbox pieces.** The deb installs two things that touch system
security, both from electron-builder's template. An AppArmor profile for
`/opt/bunki/bunki` is the unconfined kind Ubuntu itself ships for browsers: it
confines nothing and exists to let the app create user namespaces under 24.04's
restriction, which Chromium's sandbox needs. The `chrome-sandbox` helper is
installed setuid root, as in every Electron deb; it's Chromium's own fallback
sandbox, used only when namespaces aren't available. CI fails a deb without the
profile, and the install documents name both.

**Local exposure.** bunki-core keeps its loopback-only listener and its Host
and Origin checks, and its routes that change state accept only the
credential the page got for the start code in the printed address's
fragment, as the task-starting feature's design
([DESIGN-bunki-start-and-talk-to-task.md](DESIGN-bunki-start-and-talk-to-task.md))
describes. That code, not a secret port, is what guards the fixed port
7471. What changes is that it now
runs for a whole session at a known port and holds the person's tokens in its
environment. Any local process, including another user's on a shared machine,
can read the page, as with today's bunki-core; the install documents repeat
bunki-core's warning about shared machines. If another program takes port 7471
first, bunki shows the busy-port message and starts nothing, and the window
never loads an address its own bunki-core didn't print.

**Files.** The app writes only under the per-user folders in the shared
decisions section, with the person's own permissions. That includes
bunki-core, which writes only under the data folder the app gives it, the
owner-only `core` folder inside the app's own folder, so the folders the
uninstall steps list cover everything bunki wrote.

**Escalated to later features.**

- Signing with a developer certificate and notarization are the next step
  for package trust. Until then the same-repository rule, the release's
  `checksums.txt` and the build provenance attestations are the control.

**Residual risk.** A person who approves a package from an untrusted source
runs untrusted code; that's inherent to unsigned distribution and is named in
the install documents.

## Consequences

### Positive

- The page runs in the same Chromium the browser version uses, so nothing about
  how it renders changes.
- bunki-core's guarded code changes by one flag, and every existing check runs
  as before.
- The lifetime guarantee doesn't depend on the app's cleanup running, so a crash
  or a kill leaves nothing behind.
- The next feature inherits the file locations, the environment and the port as
  calls it can make, not decisions it has to repeat.
- Every pull request that's ready for review (#240) gives a reviewer four
  installable files, and every release offers the same four through install.sh,
  Homebrew, apt and tsuku.

### Negative

- Electron adds roughly 100 MB to each download and a second npm package with
  its own lockfile to keep current.
- The shell read runs the person's startup files on every launch, which costs
  up to 5 seconds when they're slow and can pick up whatever they print or do.
- Unsigned packages ask the person to approve the app by hand, and macOS's
  approval flow can change between releases.
- The macOS zips are only checked, never launched, in CI.
- CI-run downloads need a signed-in GitHub account and expire after 14 days;
  released packages don't.

### Mitigations

- Exact versions, a committed lockfile and install scripts off keep the
  dependency set reviewable; the end-to-end tests catch an Electron upgrade that
  breaks the window or the lifetime.
- The fixed directory list keeps bunki working when the shell is slow, the
  tool-check page says the shell wasn't read, and the read never takes a
  terminal or waits on input.
- The install documents name every prompt and give the macOS terminal fallback.
- The architecture and signature checks run on both images, and the install
  walk-through includes an Intel Mac when one is available.
- The install documents state the sign-in and expiry up front.
