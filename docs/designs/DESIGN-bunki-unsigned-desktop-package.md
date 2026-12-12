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
The app starts bunki-core with a pipe on standard input and never writes to
it. On quit it closes the pipe and waits up to 3 seconds for bunki-core to
exit, then kills it. If the main process dies, the pipe closes by itself. The
change uses `io` and `os` only, so the lint bans and dependency allowlist
don't move, and without the flag bunki-core behaves exactly as today.

#### Alternatives Considered

- **Handle SIGTERM in bunki-core.** Needs `syscall` in `main.go`, which the
  read-only guards ban, and does nothing when the main process is killed with
  SIGKILL and never sends a signal.
- **Linux parent-death signal.** Linux only, and needs `syscall` too.
- **Poll the parent's process id.** Adds latency to every exit, and a reused
  process id can keep an orphan alive.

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

Every pull request and every push to main has to produce three separately
downloadable packages, each checked before it's offered, and a failed build
has to fail the checks.

Key assumptions:

- An Apple Silicon macOS runner can build the Intel DMG with electron-builder.
- Fourteen days is within the repository's artifact retention limit.

#### Chosen: one `desktop` job with a macOS and an Ubuntu leg

A new `desktop` job in `ci.yml`, after the `ui` job, runs on `macos-latest`
(both DMGs) and `ubuntu-latest` (the deb, plus the Electron end-to-end tests
under `xvfb-run`). Each leg builds bunki-core with `go build -tags embedui`
for each architecture it packages, the same flags the `core` job uses,
installs the desktop dependencies with `npm ci --ignore-scripts`, runs
electron-builder, checks the result, and uploads each file with
`actions/upload-artifact` set to `archive: false` and `retention-days: 14`.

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
       4. bunki-core --port 7471 --exit-with-stdin   (env E with PATH P, stdin pipe)
             └─ niwa sessions --json  (own process group, env cut down as today)
       5. BrowserWindow on http://127.0.0.1:7471/   (sandboxed renderer)
```

### Components

- **`desktop/`**, a new npm package beside `ui/`, with its own
  `package.json` (exact versions), `package-lock.json`, `tsconfig.json` and
  `electron-builder.yml`. It holds no page code: the window shows what
  bunki-core serves.
- **`desktop/src/main/main.ts`**: app start-up and lifetime. Sets the name,
  takes the single-instance lock (a second launch focuses the existing window
  and exits), runs the toolkit check, starts bunki-core, opens the window, and
  quits on `window-all-closed` on both systems.
- **`desktop/src/main/toolkit.ts`**: the shared toolkit finder. Reads the login
  shell, builds the PATH, resolves the four tools, reads and compares their
  versions, and returns a result the tool-check page renders. Has no Electron
  dependency, so it's unit-tested under plain Node with a stand-in shell and
  stand-in tools.
- **`desktop/src/main/core.ts`**: starts bunki-core from
  `process.resourcesPath/bunki-core`, waits up to 5 seconds for its first
  output line, recognizes the busy-port exit, keeps the last line of its error
  output, and stops it on quit.
- **`desktop/src/main/window.ts`**: the `BrowserWindow` with
  `sandbox: true`, `contextIsolation: true`, `nodeIntegration: false` and no
  preload script. `will-navigate` and `will-redirect` cancel any navigation
  away from bunki-core's origin; `setWindowOpenHandler` denies every new
  window and hands `http:` and `https:` addresses to `shell.openExternal`.
- **`desktop/src/pages/`**: two static HTML pages packaged with the app, one
  listing failing tools and one for a stopped or unreachable bunki-core. The
  main process loads them with a query string carrying the data; they hold no
  script beyond rendering it. These are the only pages besides bunki-core's
  that the window shows.
- **bunki-core**: unchanged except for `--exit-with-stdin` in
  `core/cmd/bunki-core/main.go`.
- **`docs/install/macos.md`** and **`docs/install/ubuntu.md`**: the install
  steps, linked from the README.
- **CI `desktop` job** in `.github/workflows/ci.yml`.

### Key Interfaces

bunki-core's command line gains one flag:

```
bunki-core [--port N] [--workspace-root DIR]... [--exit-with-stdin]
```

With the flag, end of file on standard input ends bunki-core as an interrupt
does (exit 0 after a shutdown of at most 5 seconds). The app relies on two
existing outputs: the first standard-output line, `http://127.0.0.1:7471/`, and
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
  tools: ToolResult[];
}
function findToolkit(opts?: { shell?: string; home?: string; platform?: NodeJS.Platform;
                              shellTimeoutMs?: number; versionTimeoutMs?: number }): Promise<Toolkit>;
```

The options exist for tests; the app calls it with none.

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
5. Quit closes bunki-core's standard input; bunki-core shuts down, which kills
   any running niwa's process group; the app kills bunki-core if it's still
   there after 3 seconds and exits.

No state is written besides Chromium's own files and the app log under the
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
adds its own files as subfolders of app data, and both install documents name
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
   `/opt/homebrew/bin` and `/usr/local/bin`, on Ubuntu `/usr/local/bin` and
   `/home/linuxbrew/.linuxbrew/bin`, then the system default PATH; duplicates
   are dropped, first one wins.
3. Each tool is the first executable file of its name on that PATH, found by
   path lookup, never by asking the shell (a shell function such as an
   interactive `niwa` wrapper doesn't count).
4. The environment handed on is the launcher's environment overlaid with the
   shell's, with PATH replaced by step 2's. It carries SSH_AUTH_SOCK, HOME,
   XDG_CONFIG_HOME, GH_CONFIG_DIR, GH_TOKEN, GITHUB_TOKEN and the GIT_
   variables when the shell sets them, so a later feature starting a task
   passes `Toolkit.env` to it unchanged.
5. Minimum versions are niwa 0.49.0, koto 0.48.0, shirabe 0.66.0 and Claude
   Code 2.1.183, read with `niwa --version`, `koto version --json`,
   `shirabe --version` and `claude --version`, 5 seconds each.

**The local address.** bunki-core listens on 127.0.0.1 port 7471 on every
start, and with `--exit-with-stdin` it never outlives the app, so the port is
free again by the next start. A later feature can hand a task
`http://127.0.0.1:7471/` and expect it to reach bunki after a restart.

## Implementation Approach

### Phase 1: bunki-core ends with its standard input

Add `--exit-with-stdin` to `core/cmd/bunki-core/main.go`: a goroutine reads
`os.Stdin` to end of file and cancels the run context. Unit test with a pipe;
end-to-end test that closing stdin ends the process and a fake niwa it was
running. The read-only checks, their self-tests and the sentinel run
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
message, navigation lock and external links, quit on window close, Quit and
the shortcut, and the app name and log path. Add Playwright Electron tests
that run on Linux under `xvfb-run` against `fakeniwa`: window shows the task
list, navigation stays put, closing leaves no bunki process, SIGKILL of the
main process takes bunki-core and its niwa with it within 5 seconds, a second
launch starts no second bunki-core, the busy-port and stopped-core messages,
and a 500-item conversation whose last item scrolls into view. Run the
existing ui test suite's page tests unchanged.

Deliverables:

- `desktop/package.json`, `package-lock.json`, `tsconfig.json`,
  `src/main/{main,core,window}.ts`, `src/pages/core-stopped.html`
- `desktop/test/` unit and Electron tests, `testdata` fixture of 500 items

### Phase 3: finding and checking the toolkit

Implement `toolkit.ts` and the tool-check page, and call it before bunki-core
starts. Unit tests under Node with stand-in shells (one that prints noise
around the environment, one that sleeps past 5 seconds, one that isn't bash,
zsh or sh) and stand-in tools (missing, old, exactly the minimum, a hanging
version command, no version printed, two failing at once). Electron test: a
missing niwa shows the page and no bunki-core runs.

Deliverables:

- `desktop/src/main/toolkit.ts`, `src/pages/tool-check.html`, tests

### Phase 4: packages and the CI job

Add `electron-builder.yml`: app id, product name `bunki`, mac target `dmg` for
`arm64` and `x64` with identity `-`, `minimumSystemVersion` 15.0, linux target
`deb` for `x64` with category Development, `extraResources` taking
`build/core/<os>-<arch>/bunki-core` to `bunki-core`, and artifact names
`bunki-<sha>-macos-arm64.dmg`, `bunki-<sha>-macos-x64.dmg` and
`bunki_<sha>_ubuntu-24.04_amd64.deb`. Add the `desktop` CI job with its checks:
`codesign --verify --deep --strict` on each app bundle; `lipo -archs` on the
app and bunki-core matching the image's architecture; `go version -m` on each
packaged bunki-core showing `-tags=embedui` and `vcs.revision` equal to the
build's commit; `dpkg-deb -c` listing an AppArmor profile for bunki and
`chrome-sandbox`; `npm ci --ignore-scripts` from the lockfile and a check that
every version in `desktop/package.json` is exact. Each file uploads on its own
with 14-day retention.

Deliverables:

- `desktop/electron-builder.yml`, `.github/workflows/ci.yml` (`desktop` job),
  `desktop/scripts/check-package.sh`

### Phase 5: install documents

Write `docs/install/macos.md` and `docs/install/ubuntu.md` from a walk-through
on each system with a CI-built package: the GitHub sign-in and 14-day expiry
first, the minimum versions, each prompt in order, the macOS terminal
fallback (`xattr -dr com.apple.quarantine /Applications/bunki.app`), the
folders the app writes, and uninstall. Link both from the README.

Deliverables:

- `docs/install/macos.md`, `docs/install/ubuntu.md`, `README.md`

## Security Considerations

**Unsigned packages from CI.** The packages carry an ad-hoc signature, which
proves nothing about who built them, and the person approves them by hand. A
reviewer can only trust a package as far as they trust the pull request's CI
run that built it. The install documents send people to the build page of the
repository's own workflow runs and nowhere else, and say that a file from
anywhere else shouldn't be approved. Downloads need a signed-in GitHub account
with read access, so the files aren't linkable by strangers. Signing and
notarization are deliberately out of scope; until they exist, this is the trust
model, and the documents say so.

**Supply chain.** The app adds Electron, electron-builder and their
dependencies. `desktop/package.json` pins exact versions, `package-lock.json`
pins the tree with integrity hashes, and CI installs with
`npm ci --ignore-scripts`, so no dependency runs code at install time. The new
CI steps pin third-party actions by commit hash, as the existing jobs do, and
run with the workflow's read-only token. electron-builder downloads the
Electron runtime during packaging; it verifies the download against the
checksum file Electron publishes for that version.

**Running the person's shell.** The shell read runs the person's own startup
files, which is what their terminal does every time they open it, so it runs
nothing the person doesn't already run. It runs with no terminal and standard
input from `/dev/null`, so a startup file can't wait on a prompt, and the whole
process group is killed at 5 seconds. Its output is parsed only between the
markers, as `NAME=value` pairs; nothing in it is executed or passed to a shell.
Tool paths are resolved by file lookup and run with `execFile`, never through a
shell string.

**Credentials in the environment.** The environment the app keeps can hold
GH_TOKEN, GITHUB_TOKEN and SSH_AUTH_SOCK. It goes to bunki-core and nowhere
else: it isn't logged, isn't written to disk, and bunki-core still passes niwa
only PATH, HOME, LANG, the LC_ variables and the XDG directory variables, an
allowlist with a test that this design doesn't change. The renderer never sees
the environment, because it has no Node access and no preload script.

**The window.** The renderer runs with Chromium's sandbox on, context isolation
on and Node off. The window can't navigate away from
`http://127.0.0.1:7471/` or open a second window; outside links go to the
default browser only when they're `http:` or `https:`, so a `file:` or custom
scheme link in a conversation does nothing. The two app pages take their data
from a query string and render it as text, never as HTML. On Ubuntu the
sandbox depends on the AppArmor profile the deb installs, and CI fails a deb
without it.

**Local exposure.** bunki-core keeps its loopback-only listener and its Host
and Origin checks, so any local process can read the page as it can today, and
no more. A fixed port lets another local program take 7471 first; bunki then
shows the busy-port message and starts nothing, and never connects the window
to a server it didn't start, because it only loads the address its own
bunki-core printed.

**Files.** The app writes only under the per-user folders in the shared
decisions section, with the person's own permissions. It installs nothing
setuid besides Chromium's `chrome-sandbox` helper, which the deb sets as
electron-builder's template does and which only applies where user namespaces
are unavailable.

**Residual risk.** A person who approves a package from an untrusted source
runs untrusted code; that's inherent to unsigned distribution and is named in
the install documents. Nothing here needs escalation before implementation.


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
- Every pull request gives a reviewer three installable files.

### Negative

- Electron adds roughly 100 MB to each download and a second npm package with
  its own lockfile to keep current.
- The shell read runs the person's startup files on every launch, which costs
  up to 5 seconds when they're slow and can pick up whatever they print or do.
- Unsigned packages ask the person to approve the app by hand, and macOS's
  approval flow can change between releases.
- The Intel DMG is only checked, never launched, in CI.
- Downloads need a signed-in GitHub account and expire after 14 days.

### Mitigations

- Exact versions, a committed lockfile and install scripts off keep the
  dependency set reviewable; the end-to-end tests catch an Electron upgrade that
  breaks the window or the lifetime.
- The fixed directory list keeps bunki working when the shell is slow, the
  tool-check page says the shell wasn't read, and the read never takes a
  terminal or waits on input.
- The install documents name every prompt and give the macOS terminal fallback.
- The architecture and signature checks run on the Intel image, and the install
  walk-through includes an Intel Mac when one is available.
- The install documents state the sign-in and expiry up front.
