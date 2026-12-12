---
schema: plan/v2
status: Active
execution_mode: single-pr
split_mode_source: none
tracking_level: none
upstream: docs/designs/DESIGN-bunki-unsigned-desktop-package.md
milestone: "bunki unsigned desktop package"
step_count: 6
---

# PLAN: bunki unsigned desktop package

## Status

Active

## Scope Summary

An Electron desktop app that owns bunki-core's lifetime, finds the toolkit when it's opened from a launcher, and ships as ad-hoc signed macOS disk images and an Ubuntu 24.04 deb that CI builds and checks on every change, plus written install steps for both systems.

## Decomposition Strategy

Walking skeleton. Step 1 crosses every new integration at once: bunki-core's `--exit-with-stdin` flag, the Electron main process that starts it, the window on its address, the electron-builder deb, and the CI job that builds, installs and tests that deb against fakeniwa. The risk sits in the packaged path, so it goes first. Step 2 puts the toolkit search and version check in front of that path. The later steps add crash and second-launch handling, the macOS images, the window's lock and hardening, and the install documents on top of the working app.

## Steps

### Step 1: an installed Ubuntu package opens the task list in its own window and closing it leaves nothing running

**Goal**: Someone who installs the deb from a CI run and opens bunki sees their task list in a window of its own, and closing that window ends bunki and bunki-core. The step crosses bunki-core's new `--exit-with-stdin` flag, the Electron main process, the window, the electron-builder deb and a new `desktop` CI job, and runs on fakeniwa printing a session listing fixture. It's a walking skeleton: the app inherits the launcher's PATH with no toolkit check, and macOS packages, crash handling, the navigation lock and the install documents come in later steps.

**Acceptance Criteria**:

- [ ] Started with `--exit-with-stdin`, bunki-core exits with status 0 within 5 seconds of its standard input closing, and a fakeniwa it was running at that moment is gone too.
- [ ] Started without the flag, bunki-core ignores its standard input closing and keeps serving, and the existing read-only checks (lint bans, dependency allowlist, sentinel and their self-tests) pass unchanged in CI.
- [ ] Opening `/opt/bunki/bunki` with fakeniwa first on PATH shows a window with no address bar whose page lists the fixture's tasks, the first task row visible.
- [ ] Closing that window quits the app, and 5 seconds later `pgrep -x bunki` and `pgrep -x bunki-core` (matching the process name, not the command line, which can hold the checkout path) find nothing.
- [ ] `dpkg-deb -c` on the built deb lists an AppArmor profile for bunki, and `go version -m` on the bunki-core inside it reports amd64, `-tags=embedui` and a `vcs.revision` equal to the build's commit.
- [ ] When the deb can't be built (electron-builder fails, or the AppArmor profile is missing from it), the `desktop` job fails and the pull request's checks show it red.
- [ ] The run page offers `bunki_<sha>_ubuntu-24.04_amd64.deb` as its own download kept 14 days, and a pull request from a fork runs the job's tests but produces no package download.
- [ ] After a launch and close, every new file the app wrote is under `~/.config/bunki` (or `$XDG_CONFIG_HOME/bunki`), and nothing appears elsewhere in the home directory.

**Check**: In the CI `desktop` job on `ubuntu-24.04`, build `bunki_<sha>_ubuntu-24.04_amd64.deb`, install it with `sudo apt install ./bunki_<sha>_ubuntu-24.04_amd64.deb`, then run the Electron test that launches `/opt/bunki/bunki` under `xvfb-run` with fakeniwa first on PATH and the session listing fixture as its output. It must see the first task row in the window, close the window, and find no `bunki` or `bunki-core` process 5 seconds later (`pgrep -x bunki` and `pgrep -x bunki-core` print nothing). The job passes, and the deb is downloadable as its own artifact from the run page.

**Dependencies**: None

**Files**: `core/cmd/bunki-core/main.go`, `core/cmd/bunki-core/main_test.go`, `core/cmd/bunki-core/e2e_test.go`, `desktop/package.json`, `desktop/package-lock.json`, `desktop/tsconfig.json`, `desktop/electron-builder.yml`, `desktop/src/main/main.ts`, `desktop/src/main/core.ts`, `desktop/src/main/window.ts`, `desktop/test/`, `.github/workflows/ci.yml`

### Step 2: bunki finds the toolkit from a launcher environment and names a missing or too-old tool without starting anything

**Goal**: Started with a launcher-like PATH, bunki reads the person's login shell (killed after 5 seconds), appends the fixed directory list, and checks niwa, koto, shirabe and Claude Code against their minimum versions. With all four in order it starts bunki-core with the environment it built; otherwise it shows the tool-check page and starts nothing.

Step 1 left `main.ts` holding `launchEnv`, a copy of the environment taken before the app changes anything, and passing it to `startCore`; on Linux the main process then points its own `XDG_DATA_HOME` inside app data. The toolkit finder takes `launchEnv` as its input, and the login-shell read and the version commands run with `launchEnv` or the environment the finder built, never `process.env`. The finder lives in a module that doesn't import `electron`, so its tests run under plain Node through a new `npm test` script beside the existing `test:installed`. The tool-check page is a file shipped with the app (built into `dist/` and listed in the packaged files), its results passed as data and rendered as text. fakeniwa learns to answer `--version` with `niwa 0.49.0`. The installed test keeps step 1's allowance for `~/.cache/fontconfig`, which Chromium writes before any app code runs.

**Acceptance Criteria**:

- [ ] A stand-in bash login shell whose startup file adds a directory to PATH makes a tool that exists only in that directory resolve to that file, while a shell function of the same name that the startup file defines is not counted as the tool.
- [ ] A stand-in login shell that sleeps for 30 seconds is killed, with its whole process group, about 5 seconds into the read; niwa is still found in `~/.tsuku/tools/current`, the result reports the shell read as timed out, and when the tool-check page shows it says the login shell wasn't read.
- [ ] A login shell that isn't bash, zsh or sh (a stand-in named `fish`) is never run: the result reports an unsupported shell and the tools are found through the fixed list alone.
- [ ] A startup file that prints text before and after the environment, or prints a line imitating the markers with a guessed value and a bogus `PATH=/tmp/evil`, leaves the environment and PATH exactly what the shell set; a startup file that prints more than 1 MiB is reported as a failed read and leaves only the fixed list on PATH.
- [ ] For each of niwa (0.49.0), koto (0.48.0), shirabe (0.66.0) and Claude Code (2.1.183), a stand-in one patch below the minimum is reported too old, one exactly at the minimum (including with a `-rc1` suffix) is reported fine, and no file of that name on the PATH is reported missing.
- [ ] A stand-in tool whose version command hangs is reported unreadable with a timeout about 5 seconds after the check starts (all four version commands run at once, so four hanging tools still finish in about 5 seconds), and one that prints no dotted version number is reported unreadable with "no version" as the reason.
- [ ] With niwa missing and koto too old at the same time, the tool-check page lists both together, each with the file found (or none), the version read, the version needed and its install address, rendered as text.
- [ ] While the tool-check page shows, no bunki-core process exists, and closing the page's window quits bunki with no bunki process left running.
- [ ] When the login shell sets SSH_AUTH_SOCK, GH_CONFIG_DIR and a GIT_ variable, and the launcher environment carries LD_PRELOAD and NODE_OPTIONS, the running bunki-core's environment (read from `/proc/<pid>/environ`) holds the first three and neither of the last two, and its PATH has no empty or relative entry.
- [ ] bunki-core's existing test that niwa receives only PATH, HOME, LANG, the LC_ variables and the XDG directory variables still passes unchanged.

**Check**: Run the toolkit unit tests under plain Node with `npm test` in `desktop/` and see every stand-in shell and stand-in tool case above pass, then run `go test ./core/...` and see the niwa environment allowlist test pass. In the CI `desktop` job, the Electron tests against the installed deb under `xvfb-run` start `/opt/bunki/bunki` with `PATH=/usr/bin:/bin` and fakeniwa installed only as `~/.tsuku/tools/current/niwa` (with stand-in koto, shirabe and claude at their minimums) and see the task list; with that niwa removed they see the tool-check page naming niwa as missing, and `pgrep -x bunki-core` finds nothing.

**Dependencies**: Step 1

**Files**: `desktop/src/main/toolkit.ts`, `desktop/src/main/main.ts`, `desktop/src/main/window.ts`, `desktop/src/pages/tool-check.html`, `desktop/test/`, `desktop/package.json`, `desktop/scripts/build.mjs`, `desktop/electron-builder.yml`, `core/tools/fakeniwa/main.go`, `.github/workflows/ci.yml`, `CLAUDE.md`

### Step 3: a killed app, a second launch, a busy port and a stopped core each end in the state the PRD names

SIGKILL of the main process takes bunki-core and its niwa with it within 5 seconds, a second launch focuses the existing window, port 7471 taken shows the busy-port message, and a core that exits shows the stopped-core page.

### Step 4: macOS disk images for Apple Silicon and Intel build, verify and download from every change

The macOS leg builds both ad-hoc signed disk images with signature, architecture and embedded-page checks and uploads each with its checksum.

### Step 5: the window stays on bunki-core, outside links open in the browser, and a 500-item conversation scrolls end to end

Navigation lock, outside links, permission denial, runtime fuses and a 500-item scroll test, each shown by the Electron tests.

### Step 6: a person installs bunki on macOS or Ubuntu 24.04 by written steps that name every prompt

Install documents for both systems, walked on real machines with CI-built packages, linked from the README.

## Implementation Sequence

The steps run in order in one pull request. Steps 3, 4 and 5 each depend only on step 1, so any of them can run beside step 2. Step 6 waits for step 2 and step 4, because its install steps describe the tool-check page and the macOS images.
