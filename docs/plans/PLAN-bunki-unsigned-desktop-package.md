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

**Goal**: The installed app ends in the state the PRD names in four failure cases. Killing its main process with SIGKILL takes bunki-core and the niwa it was running with it within 5 seconds. A second launch, whether the first shows the task list or the tool-check page, brings the existing window forward and starts no second bunki-core. Port 7471 already taken shows a page saying port 7471 is busy and starts nothing else. bunki-core failing to start, not printing its address within 5 seconds, or exiting while the window is open replaces the page with a stopped-core page that gives its exit status and the last line of its error output.

Step 2 left `main.ts` running `findToolkit(launchEnv)` before `whenReady`, then either `startCore({ binary, env: toolkit.env })` and `openWindow(core.url)`, or `openToolCheckWindow(report)` with nothing started. A `CoreStartError` today shows `dialog.showErrorBox` and quits; this step replaces that with the stopped-core page. `window.ts` has a shared `newWindow()` and loads bundled pages with `loadFile` and a JSON query (the tool-check page). `scripts/build.mjs` builds `src/pages/tool-check.ts` into `dist/pages/` and `electron-builder.yml` packages `dist/pages/**`. The new `core-stopped` page follows the same pattern: a static file, data passed in the query, rendered only with `textContent` under the same CSP, its strings built by a pure function in `src/shared/` that `npm test` covers under plain Node. The single-instance lock is taken before the toolkit check starts, so a second launch never reads the login shell. `core.ts` must tell the busy-port exit (status 1 with `bunki-core: can't listen on 127.0.0.1 port 7471: ...` on its error output) apart from other start failures, and keep watching the running core so an exit while the window is open is noticed. The installed test's helpers (`setUp`, `launch`, `closeAndCheckGone`, `checkWrites`, `pgrep`) take the new cases; each launch uses step 2's `PATH=/usr/bin:/bin` with the toolkit in `~/.tsuku/tools/current`.

**Acceptance Criteria**:

- [ ] SIGKILL of the installed app's main process while the task list shows leaves no `bunki-core` process (`pgrep -x bunki-core`) and no fakeniwa process within 5 seconds, including when fakeniwa was hanging on a read at that moment.
- [ ] A second launch of `/opt/bunki/bunki` while the first shows the task list exits on its own within 5 seconds, the first window comes forward, and exactly one bunki-core process exists before and after.
- [ ] A second launch while the first shows the tool-check page exits on its own, starts no bunki-core, and the first window still shows the tool-check page.
- [ ] With another program listening on 127.0.0.1 port 7471, the window shows a page naming port 7471 as busy, no bunki-core process is left running, and closing the window quits bunki with no bunki process left.
- [ ] A bunki-core that exits with a non-zero status before printing its address shows the stopped-core page with that exit status and the last line of its error output, rendered as text.
- [ ] A bunki-core that prints nothing for 5 seconds is killed and the stopped-core page shows; one killed while the window shows the task list replaces the task list with the stopped-core page within 5 seconds.
- [ ] While the stopped-core or busy-port page shows, bunki starts nothing else, and closing the window quits bunki with no bunki process left.
- [ ] A healthy install whose fixture lists no tasks shows bunki-core's own empty list, not the stopped-core page.
- [ ] The stopped-core page's strings (heading, exit status, last error line, busy-port wording) come from a pure function covered by `npm test`, and an error line holding HTML is shown as literal text.

**Check**: Run `npm test` in `desktop/` and see the stopped-core and busy-port string cases pass beside step 2's toolkit tests. In the CI `desktop` job, the Electron tests against the installed deb under `xvfb-run` kill the main process with SIGKILL and find no `bunki-core` and no fakeniwa 5 seconds later; launch a second copy and see it exit with one bunki-core running; hold port 7471 with a listener and see the busy-port page with `pgrep -x bunki-core` empty; start bunki-core through a stand-in that exits 3 with an error line and see the stopped-core page show `3` and that line; and close each page's window and find no `bunki` process 5 seconds later.

**Dependencies**: Step 1

**Files**: `desktop/src/main/main.ts`, `desktop/src/main/core.ts`, `desktop/src/main/window.ts`, `desktop/src/shared/`, `desktop/src/pages/core-stopped.html`, `desktop/src/pages/core-stopped.ts`, `desktop/src/pages/core-stopped.css`, `desktop/scripts/build.mjs`, `desktop/test/`, `core/tools/fakeniwa/main.go`, `.github/workflows/ci.yml`, `CLAUDE.md`

### Step 4: macOS disk images for Apple Silicon and Intel build, verify and download from every change

**Goal**: Every pull request from this repository and every push to main produces two macOS disk images, `bunki-<sha>-macos-arm64.dmg` and `bunki-<sha>-macos-x64.dmg`, each ad-hoc signed (identity `-`) with a minimum system version of 15.0, each checked before it's offered, and each uploaded as its own 14-day download with its SHA-256 in the job summary. A failed build or a failed check turns the pull request's checks red.

Steps 1 to 3 left `desktop/electron-builder.yml` with a Linux `deb` target only, its `files` taking `dist/main.js`, `dist/pages/**` (the tool-check and stopped-core pages) and `package.json`, `electronDist: node_modules/electron/dist`, and `extraResources` taking `build/core/linux-x64/bunki-core`. The `desktop` CI job runs on `ubuntu-24.04` only and ends with the installed-app test under `xvfb-run`, which is Linux only and stays there. This step adds a `mac` section (target `dmg` for `arm64` and `x64`, `identity: "-"`, `minimumSystemVersion: "15.0"`, `extraResources` taking `build/core/darwin-${arch}/bunki-core`, artifact name `bunki-${env.BUNKI_SHA}-macos-${arch}.${ext}`) and a macOS leg on `macos-latest` (Apple Silicon) that builds bunki-core twice with `CGO_ENABLED=0 GOOS=darwin GOARCH=<arch> go build -tags embedui`, runs `npm ci --ignore-scripts`, the version check, typecheck, `npm test` (the toolkit, core-start and page-string tests run on macOS too) and `npm run build`, then packages both images. The Electron runtime is fetched by `node_modules/electron/install.js`, which checks it against the package's SHA-256 list but fetches only the host's architecture; the x64 image needs the x64 runtime fetched and checked the same way (for example `npm_config_arch=x64` into its own directory) and `electronDist` pointed at it for that build, so the Intel image doesn't ship the arm64 runtime. A `scripts/check-dmg.sh <dmg> <arch> <commit>`, beside `check-deb.sh`, attaches each image read-only and checks it.

**Acceptance Criteria**:

- [ ] The run page of a pull request from a branch in this repository, and of a push to main, offers `bunki-<sha>-macos-arm64.dmg` and `bunki-<sha>-macos-x64.dmg` as separate downloads kept 14 days, beside step 1's deb, and the job summary lists each image's SHA-256; a fork's pull request runs the macOS checks but uploads nothing.
- [ ] `codesign --verify --deep --strict` passes on `bunki.app` inside each image, and `codesign -dv` reports an ad-hoc signature, covering the bundled bunki-core.
- [ ] `lipo -archs` on `bunki.app/Contents/MacOS/bunki` and on `Contents/Resources/bunki-core` prints exactly `arm64` in the Apple Silicon image and exactly `x86_64` in the Intel image, and the Electron framework in each image is that image's architecture.
- [ ] `go version -m` on each image's bunki-core shows `GOOS=darwin`, the image's `GOARCH`, `-tags=embedui` and a `vcs.revision` equal to the build's commit.
- [ ] Each image's `Info.plist` has `LSMinimumSystemVersion` 15.0 and bundle id `dev.tsukumogami.bunki`, and the app bundle holds `dist/pages/tool-check.html` and `dist/pages/core-stopped.html` inside its asar archive.
- [ ] When electron-builder fails for either architecture, or `check-dmg.sh` fails on either image (a signature that doesn't verify, a wrong architecture, a missing embedded page or a different commit), the macOS leg fails and the pull request's checks show it red; `check-dmg.sh` run on a deliberately broken image (for example one whose bunki-core was swapped for the other architecture's) exits non-zero naming the failure.
- [ ] The Ubuntu leg's steps and its deb are unchanged apart from the cache fix below, its installed-app test passes, and the existing `ui`, `core` and `snapshot` jobs run unchanged.
- [ ] The Ubuntu installed-app test's write check passes in CI: the GPU driver's shader cache (`~/.cache/mesa_shader_cache`, which CI run 48993502898 found written by the tool-check case) lands under the app's data folder or isn't written, because the app's own processes on Linux are given a cache location inside app data (as step 1 did for `XDG_DATA_HOME`) or have the GPU disk cache turned off. bunki-core and the tools still get the launch environment unchanged, and the write check's allowance is not widened beyond step 1's `~/.cache/fontconfig`.

**Check**: In the CI `desktop` job's macOS leg on `macos-latest`, build both images, run `scripts/check-dmg.sh release/bunki-<sha>-macos-arm64.dmg arm64 <commit>` and `scripts/check-dmg.sh release/bunki-<sha>-macos-x64.dmg x64 <commit>` and see both pass (codesign verify, `lipo -archs` arm64 and x86_64, `go version -m` with embedui and the commit, the minimum version), and see the two images listed as their own downloads with a 14-day expiry on the run page next to the deb, with their SHA-256 in the job summary. Locally on a Mac, `check-dmg.sh` on an image whose bunki-core is the other architecture's exits non-zero.

**Dependencies**: Step 1

**Files**: `desktop/electron-builder.yml`, `desktop/scripts/check-dmg.sh`, `desktop/src/main/main.ts`, `desktop/test/installed.test.mjs`, `desktop/package.json`, `.github/workflows/ci.yml`, `CLAUDE.md`, `README.md`

### Step 5: the window stays on bunki-core, outside links open in the browser, and a 500-item conversation scrolls end to end

**Goal**: The window shows only bunki-core's own pages and the two bundled pages. A link to anywhere else opens in the person's default browser, the window never navigates away or opens a second window, every permission request (camera, microphone, notifications, geolocation and the rest) is denied, and the packaged app's Electron fuses are set so it can't be run as plain Node or load code from outside its asar. A conversation of 500 items scrolls from first to last in the window.

Steps 1 to 4 left one sandboxed window (`sandbox: true`, `contextIsolation: true`, no Node) created in `desktop/src/main/window.ts`, loading bunki-core's `http://127.0.0.1:7471` address or a bundled `dist/pages/*.html` page, with no `will-navigate`, `setWindowOpenHandler` or permission handler yet. `desktop/electron-builder.yml` builds the Ubuntu deb and, since step 4, two ad-hoc signed macOS images (`mac.identity: "-"`, `hardenedRuntime: false`); `scripts/check-deb.sh` and `scripts/check-dmg.sh` check them in the `desktop` and `desktop-macos` CI jobs. This step adds the navigation, window-open and permission handlers in the main process, an `electronFuses` section in `electron-builder.yml` (RunAsNode off, NodeOptions and NodeCliInspect off, OnlyLoadAppFromAsar on, EmbeddedAsarIntegrityValidation on), and checks of the fuses in both check scripts. Fuses are written before signing, so the macOS signature still verifies after them; check-dmg.sh's codesign check shows it.

**Acceptance Criteria**:

- [ ] A link on bunki-core's page to an `https://` address outside 127.0.0.1:7471 opens in the default browser (in the test, a stand-in `xdg-open` records the URL) and the window's URL is unchanged; `window.open` and `target=_blank` open no second window.
- [ ] A navigation to any address other than bunki-core's origin or a bundled page (another port, `file://` outside the app, `javascript:`) is refused and the window stays where it was; a non-`http(s)` outside link (for example `file:` or a custom scheme) is not handed to the browser.
- [ ] Every permission request and permission check from the window is denied.
- [ ] `npx @electron/fuses read --app` on the unpacked Linux app and on each macOS image's app shows RunAsNode, EnableNodeOptionsEnvironmentVariable and EnableNodeCliInspectArguments disabled and OnlyLoadAppFromAsar and EmbeddedAsarIntegrityValidation enabled; `check-deb.sh` and `check-dmg.sh` fail when they aren't, and `check-dmg.sh`'s codesign checks still pass on both images.
- [ ] `ELECTRON_RUN_AS_NODE=1 /opt/bunki/bunki -e 'process.exit(7)'` doesn't run as Node in the installed deb.
- [ ] With a fixture conversation of 500 items, the installed-app test scrolls the conversation from its first item to its last and sees every one of the 500 drawn: each item, brought into view in order, has its own text in the page and a non-empty box, and none is missing, blank or out of order.
- [ ] The window loads the exact address bunki-core prints, fragment and query included, and the navigation lock treats an address on bunki-core's origin with a fragment or query as its own; a test where the stand-in core prints an address with a `#` fragment sees the window's URL keep it until the page itself changes it.
- [ ] Steps 1 to 4's installed-app cases and the macOS image checks still pass.

**Check**: In the CI `desktop` job, the installed-app test under `xvfb-run` loads an address with a fragment and sees it kept, clicks the outside link, sees the stand-in browser get the URL and the window stay on bunki-core, tries the refused navigations and the `window.open`, sees the permission requests denied, runs the app with `ELECTRON_RUN_AS_NODE=1` and sees no Node, and scrolls the 500-item fixture item by item to its last and sees every item drawn; `check-deb.sh` reports the fuses. In the `desktop-macos` job, `check-dmg.sh` reports the fuses and the signature on both images.

**Dependencies**: Step 1

**Files**: `desktop/src/main/window.ts`, `desktop/src/main/main.ts`, `desktop/electron-builder.yml`, `desktop/scripts/check-deb.sh`, `desktop/scripts/check-dmg.sh`, `desktop/test/installed.test.mjs`, `core/tools/fixture` (500-item conversation), `.github/workflows/ci.yml`, `CLAUDE.md`

### Step 6: a person installs bunki on macOS or Ubuntu 24.04 by written steps that name every prompt

**Goal**: A person with a GitHub account that can read this repository downloads a CI-built package and installs bunki on macOS 15 or later or on Ubuntu 24.04 by following written steps, meets only the prompts those steps name, in the order named, opens bunki from Launchpad or the app grid, and can uninstall it the same way.

Steps 1 to 5 left the packages and their checks in place. The `desktop` CI job builds `bunki_<short sha>_ubuntu-24.04_amd64.deb` and the `desktop-macos` job builds `bunki-<short sha>-macos-arm64.dmg` and `bunki-<short sha>-macos-x64.dmg` (ad-hoc signed, `hardenedRuntime: false`, macOS 15.0 minimum). Each is uploaded as its own download (`archive: false`), kept 14 days, with its SHA-256 in the job summary, on pushes and on pull requests from branches in this repository. The packaged runtime's fuses are set and checked, the window stays on bunki-core and denies every permission (so the app itself raises no camera, microphone, notification or location prompt), and outside links open in the default browser. bunki checks for niwa 0.49.0, koto 0.48.0, shirabe 0.66.0 and Claude Code 2.1.183 or later and shows its tool-check page when one is missing or older. bunki's own files live in `~/Library/Application Support/bunki` and `~/Library/Logs/bunki` on macOS and `$XDG_CONFIG_HOME/bunki` (`~/.config/bunki`) on Ubuntu. The README's desktop paragraph says the builds exist but links no install steps. None of steps 1 to 5's installed-app cases or macOS image checks had been seen green in CI when step 5 finished, so this step starts from a green CI run of the branch and takes its packages from that run.

This step writes the two install documents and links them from the README, then walks each on a machine that didn't build the package, using that green run's packages.

**Acceptance Criteria**:

- [ ] A macOS document, linked from the README, says before the first step that downloading needs a signed-in GitHub account with read access and that each build's files are kept 14 days; names which image to take for Apple Silicon and for Intel and how to check its SHA-256 against the job summary; lists the tool minimums; and lists, in order, each prompt macOS 15 (and macOS 26 where it differs) shows for the ad-hoc signed app: the dialog saying Apple could not verify bunki, "Open Anyway" under System Settings > Privacy & Security, the password or Touch ID request, and the final "Open" confirmation.
- [ ] For a Mac that doesn't offer "Open Anyway", the macOS document gives one terminal command that removes the download quarantine from the installed app, and bunki then opens from Launchpad.
- [ ] An Ubuntu 24.04 document, linked from the README, says the same about GitHub sign-in and the 14 days, installs with `sudo apt install ./<deb>`, lists the tool minimums and each prompt a default 24.04 desktop install shows (the package manager's password, its yes-or-no confirmation when it installs other packages, and its notice that it downloads without its own sandbox, which it says is harmless for a local file), and has no step that changes a system setting, passes a flag or changes file permissions.
- [ ] Each document ends with uninstall steps: on macOS, bunki moved from Applications to the Trash; on Ubuntu, removal with the package manager; on both, deleting the folders bunki keeps its files in, named exactly.
- [ ] Each document ends its install with a "Check that it works" section a reviewer can follow without reading code, one part per thing to see: open bunki from Launchpad or the app grid (not a terminal) and see the task list in bunki's own window; open a task whose conversation runs to several hundred messages and scroll from the first to the last, every message drawn; make niwa unreachable (move `~/.tsuku/tools/current/niwa` aside, or whatever puts it off the path bunki builds, and say how to put it back), open bunki and see it name niwa and what is needed and start nothing; then the same with a niwa older than 0.49.0 (say how to get one, for example installing an older release beside the current one, and how to undo it); and close the window and see no bunki process left (`pgrep -x bunki` and `pgrep -x bunki-core` print nothing on Ubuntu, Activity Monitor or the same `pgrep` on macOS).
- [ ] Every command in the Ubuntu document, from downloading the CI-built deb to its removal, runs as written on a fresh `ubuntu:24.04` system as a normal user with sudo, against a real package from this branch's green CI run: the install meets exactly the prompts the document lists, the installed `.desktop` entry started the way the app grid starts it (`gio launch` or `gtk-launch` on the installed entry, with a launcher-like environment, not a shell PATH) opens bunki, the tool-check part shows niwa named when it is moved aside, and the uninstall leaves no bunki entry, package or folder. This walk is recorded in the step's summary, not committed.
- [ ] The macOS document's commands are each ones that exist on macOS 15 with no extra install (`shasum -a 256`, `xattr`, `pgrep`, `open`), each image name matches what the `desktop-macos` job uploads, and the prompts it lists are the ones macOS 15 shows for an ad-hoc signed app downloaded through a browser; where a statement can't be checked without a Mac, the document says nothing beyond what Apple's own documentation for macOS 15 states.

**Check**: CI on the branch is green for the `desktop` and `desktop-macos` jobs, including the installed-app test and both images' checks. The Ubuntu document is walked as written in a fresh `ubuntu:24.04` container with that run's deb (download, install, launch through the installed `.desktop` entry, the tool-check part, uninstall) and the walk is recorded in the step summary. Walks on a real Mac and on a real Ubuntu 24.04 desktop are not part of this step: they follow the pull request, by a reviewer or the owner.

**Dependencies**: Step 4, Step 5

**Files**: `docs/install-macos.md`, `docs/install-ubuntu.md` (or the repository's existing docs layout), `README.md`, `CLAUDE.md`

## Implementation Sequence

The steps run in order in one pull request. Steps 3, 4 and 5 each depend only on step 1, so any of them can run beside step 2. Step 6 waits for step 2 and step 4, because its install steps describe the tool-check page and the macOS images.
