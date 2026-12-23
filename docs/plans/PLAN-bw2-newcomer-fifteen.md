---
schema: plan/v2
status: Active
execution_mode: single-pr
split_mode_source: none
tracking_level: none
upstream: docs/designs/DESIGN-bw2-newcomer-fifteen.md
milestone: "A newcomer's first fifteen minutes"
step_count: 6
---

# PLAN: A newcomer's first fifteen minutes

## Status

Active

## Scope Summary

One install command brings the app, niwa, koto, shirabe and the shirabe
plugin. The window names what's missing (a tool, the plugin, the Claude Code
sign-in) with a fix and a way to check again, refuses a start while setup is
incomplete, and warns about a missing GitHub sign-in before a task that opens
a pull request. The README is tied to the release and to the install route by
tests, and a dry-run record and a walk script go with it. The work lands as
one pull request, because the README must not describe a route or a window
behavior that isn't in the same release.

## Decomposition Strategy

Walking skeleton. Step 1 runs the one new path between processes end to end
on one input, a Claude Code that reports no sign-in: the main process runs
`claude auth status`, writes a setup line on bunki-core's standard input, the
core carries it on `GET /api/workspaces` and refuses `POST /api/tasks`, and
the page shows a band and withholds the new-task control. Step 2 adds the
recheck and the tool items on that same path. The later steps add the install
route, the GitHub notice, the README with its checks, and the dry run, each
on top of what already works.

## Steps

### Step 1: A signed-out Claude Code shows in the window and blocks a start

**Goal**: With a `claude` whose `auth status` exits 1, the app's main process learns the sign-in is missing, writes one setup line on bunki-core's standard input, and the core's page shows it: the session list is still there, a band names the sign-in and gives `claude auth login`, and a start is refused with reason `setup-incomplete`. This crosses main process -> setup line on standard input -> bunki-core -> page on that one input (R21, R23, R24, R25, R26).

**Acceptance Criteria**:

- [ ] With niwa, koto, shirabe, the plugin and Claude Code's version all passing and a `claude` whose `auth status` exits 1, the app opens the core's page, not the first-run page. The session list shows as it does today, an existing session's conversation opens and takes a message, a band across the page carries the sign-in sentence with `claude auth login` as selectable text, and the new-task control and form aren't on the page. The band's text is drawn as text: a sentence holding `<b>` shows those four characters.
- [ ] In that state `GET /api/workspaces` answers with a `setup` list holding one item with id `claude-sign-in`, state `failing`, the sentence the main process wrote word for word, and the fix line `claude auth login`. `POST /api/tasks` with a well-formed body and the page's credential and Origin answers `{"result":"refused","reason":"setup-incomplete","sentence":...}` with that same sentence, and niwa isn't run. With niwa missing as well, the answer keeps today's niwa reason, not `setup-incomplete`.
- [ ] With a `claude` whose `auth status` exits 0, the setup line carries an empty `items` list, the page shows no band, the new-task control is there, and a start reaches `niwa dispatch` as it does today.
- [ ] An undetermined sign-in is shown and blocks nothing: with a `claude` whose `auth status` exits 2, is ended by a signal, can't be started, or is still running after five seconds, the item's state is `unknown`, the band shows the "couldn't tell" sentence, the new-task control stays, and `POST /api/tasks` isn't refused for it. In the slow case the check answers in about five seconds and the `claude` process is still running at that moment.
- [ ] The check runs `claude auth status` with the environment a session gets. A stand-in that records its environment shows `PATH`, `HOME`, the locale and `XDG_` variables and `CLAUDE_CONFIG_DIR` and nothing else, and a stand-in that exits 0 only when a variable set in the app's own environment is present is reported as not signed in.
- [ ] `claude auth status` output never reaches a page or a log: with a stand-in that prints a marker string on both its output streams, the marker is absent from the setup line, from the `GET /api/workspaces` body, from the page, and from everything the app and bunki-core write to their own output and error streams.
- [ ] A malformed or oversized setup line is dropped whole and the previous state stays. After a valid line with a failing item, each of these leaves `GET /api/workspaces` and the refusal unchanged: a line that isn't JSON, one with another `schema` value, one over 64 KiB, one with seven items, one naming an id twice, one with an id outside `niwa`, `koto`, `shirabe`, `claude`, `plugin`, `claude-sign-in`, one with a state other than `failing` or `unknown`, one with a 501-character sentence, one with five fix lines, one with a 301-character fix line. A valid line sent afterwards replaces the state, and a line with empty `items` lifts the refusal. Closing standard input still stops the core.
- [ ] Started with `--exit-with-stdin --setup-on-stdin` and no line for five seconds, bunki-core then listens and prints its link, says on its error stream that it started with no setup state, answers `GET /api/workspaces` with no setup item, and refuses no start for setup. When the first line arrives at once, the link is printed only after that line is applied, so the first `GET /api/workspaces` already carries it.
- [ ] A core started without `--setup-on-stdin` behaves as today: whatever arrives on standard input is discarded, `GET /api/workspaces` carries no setup item, no start gets `setup-incomplete`, and the existing end-to-end and allow-list tests pass unchanged.
- [ ] `bunki-core --setup-on-stdin` without `--exit-with-stdin` is refused: it exits with a non-zero status before listening, prints no link, and names both flags in one line on its error stream.

**Check**: Run the tests, then walk the path by hand.

Tests, each from the named folder of the repository:

- repository root: `go vet ./...`, `go test -race ./...` and `go run ./core/tools/schemagen -check` all pass. `go test -race -run 'Setup' -v ./core/cmd/bunki-core ./core/internal/api` lists passing tests for the flag refusal, the five-second wait, each dropped line, an `unknown` item accepted and the `setup-incomplete` refusal. `go test -run TestStraceAllowList -v ./core/cmd/bunki-core` passes with its allow-list untouched.
- `desktop`: `npm run typecheck` and `npm test` pass, and the `npm test` output names the sign-in check's tests (stand-ins exiting 0, 1 and 2, and one that sleeps past the limit) and the test that the core is started with `--setup-on-stdin` and receives a first line. A test file that isn't in the `test` script's list doesn't run, so look for the names in the output.
- `ui`: `npm run typecheck`, `npm run lint`, `npm run contrast` and `npm test` pass, and the output names tests for the band and for the withheld new-task control.

By hand, on a machine where niwa, koto, shirabe, the plugin and Claude Code already pass the app's check:

1. Write a stand-in in a scratch folder, `<scratch>/bin/claude`, as a shell script: when its arguments are `auth status` it appends the line `auth status` to `<scratch>/calls`, prints `MARKER-account@example.test` on both streams and exits 1; for any other arguments it runs the real `claude` by its full path with the same arguments. Make it executable.
2. From the repository root run `CGO_ENABLED=0 go build -tags embedui -o <scratch>/bunki-core ./core/cmd/bunki-core` (after `npm run build` in `ui`), then `npm run build` in `desktop`.
3. Run `<scratch>/bunki-core --port <a free port> --data-dir <scratch>/data --setup-on-stdin < /dev/null` and see a non-zero exit status, no link, and one line naming both flags.
4. In `desktop`, start the unpackaged app with the stand-in first on `PATH` and its error stream kept: `PATH="<scratch>/bin:$PATH" BUNKI_CORE_BIN=<scratch>/bunki-core npx electron . 2> <scratch>/app.log`. If the unpackaged app starts another way in this checkout, start it that way with the same two variables.
5. Look for: the core's page with the session list, a band naming the Claude Code sign-in with `claude auth login` that can be selected and copied, and no new-task control. Open an existing session and see its conversation. `<scratch>/calls` holds `auth status`, which shows the stand-in was the one run; if it's empty, the login shell put another `claude` ahead, so move the stand-in's folder ahead of it there and start again.
6. In the page's developer tools, the response to `GET /api/workspaces` shows the `setup` list with `claude-sign-in` and `failing`. From the console, `fetch("/api/tasks", {method: "POST", ...})` with the headers the page's own requests carry and a body the form would send answers `refused` with reason `setup-incomplete`. `MARKER` appears nowhere in that response, on the page, or in `<scratch>/app.log`.
7. Quit the app, change the stand-in's exit status to 0, start again, and see no band and the new-task control back. Change it to 2, start again, and see the band with the "couldn't tell" sentence and the new-task control still there.

**Dependencies**: None

**Files**: `desktop/src/main/setup.ts`, `desktop/src/main/core.ts`, `desktop/src/main/main.ts`, `desktop/src/shared/toolcheck.ts`, `desktop/test/setup.test.mjs`, `desktop/test/core.test.mjs`, `desktop/test/toolcheck.test.mjs`, `desktop/package.json`, `core/cmd/bunki-core/main.go`, `core/cmd/bunki-core/main_test.go`, `core/internal/api/api.go`, `core/internal/api/start.go`, `core/internal/api/api_test.go`, `core/internal/api/start_test.go`, `schema/`, `ui/src/App.tsx`, `ui/src/Home.tsx`, `ui/src/Band.tsx`, `ui/src/api.ts`, `ui/src/types.ts`, `ui/src/styles.css`, `ui/test/home.test.tsx`, `ui/test/newtask.test.tsx`, `ui/test/refusal.test.tsx`

### Step 2: "Check again" picks up a fix without a restart, and tools in their installers' folders are found

**Goal**: Someone who opens bunki from a launcher with something missing sees a fix they can copy for each failing item, runs it in a terminal, presses "Check again", and lands in the app without quitting it; the sign-in band from Step 1 clears the same way. niwa, koto and shirabe installed by their own installers into `~/.niwa/bin`, `~/.koto/bin` and `~/.shirabe/bin` are found even when the login shell isn't read.

**Acceptance Criteria**:

- [ ] With `PATH=/usr/bin:/bin`, a login shell that isn't read, and niwa, koto and shirabe present only in `~/.niwa/bin`, `~/.koto/bin` and `~/.shirabe/bin`, the check reports all three as found with those paths and no first-run page opens. The search path the app builds lists the three folders in that order, after `~/.claude/local` and before Homebrew's and the system's folders, so a tool that also sits in `~/.tsuku/bin` or `~/.local/bin` still resolves to the copy found today.
- [ ] The first-run page appears exactly when niwa, koto, shirabe or Claude Code is missing, too old or unreadable, or the shirabe plugin is missing or unreadable, and no bunki-core process runs while it shows. With all of those fine and only the sign-in missing or not determinable, no first-run page appears: bunki-core starts and its page opens with the session list (R24).
- [ ] On the first-run page each failing item shows its fix as text that can be selected and copied: the tool's own install command for niwa, koto and shirabe, the two `claude plugin` commands for the plugin, the address of Claude Code's install page for Claude Code, and `claude auth login` for the sign-in. A path, version or fix holding markup characters shows as those characters, not as markup, and nothing on the page runs or opens a fix (R20).
- [ ] Pressing "Check again" on the first-run page after fixing the failing items, with the app left open, closes the first-run window and opens bunki-core's window on the session list; one bunki-core process is then running. Pressing it while a tool, Claude Code or the plugin still fails keeps the page, redrawn from the new result, so an item fixed in the meantime is gone from it and the rest remain (R22).
- [ ] With the sign-in band showing, signing in from a terminal and pressing the band's "Check again" removes the band and brings back the new-task control without a restart; `GET /api/workspaces` then answers with an empty `setup` list and a start that was refused with `setup-incomplete` is accepted. The reverse holds too: when a tool that passed at launch fails on a later check, bunki-core keeps running, `setup` names that item by its id, and a start is refused with that item's sentence.
- [ ] The setup line bunki-core receives names each failing item by one of the six ids `niwa`, `koto`, `shirabe`, `claude`, `plugin` and `claude-sign-in`, no id twice; a sign-in that couldn't be determined is sent as `unknown` and refuses no start; a check with nothing failing sends an empty `items` list.
- [ ] While the band is up, a session started from a terminal appears in the session list, opens to its conversation, and takes a message sent from the page (R24, R25).
- [ ] A recheck call from a frame other than the window's top frame, or from a top frame at an address the main process didn't load, gets no answer: it doesn't resolve with a report, no check runs, and no setup line is sent. The first-run page's window object carries `recheck` and no other function from the app, and what `recheck` resolves with holds no environment variable.
- [ ] No text on the first-run page or in the band tells the person to open bunki again to have an item checked: the plugin's closing line, the page's closing line and both sign-in sentences Step 1 wrote say to press "Check again" instead. The stopped-core page keeps its own "open bunki again". A page opened outside the app, which has no bridge, shows the band without a "Check again" button.
- [ ] While an item is failing the page still offers no way to make a workspace, since that form is part of the new-session form; when "Check again" clears the last failing item, both come back, with anything typed in the new-session form still there.
- [ ] Two recheck calls made together start one check: one login-shell read and one `claude auth status` process run, and both calls resolve with the same result. A call made within two seconds of a check finishing resolves with that check's result and starts no process; a call made later than that starts a new check. A call that passes any argument is treated as one with none.

**Check**: In `desktop/`, run `npm run typecheck` and `npm test`; both exit 0, and the test output includes the new setup tests (`test/setup.test.mjs` has to be on the `test` script's file list to run) with cases named for the three installer folders, the six item ids, the single-flight join, the two-second reuse and the refused frame. In `ui/`, run `npm run typecheck` and `npm test`. At the repository root, run `go test ./...`; the case that feeds a second setup line on the pipe shows a refused start becoming an accepted one. The windowed cases live in `desktop/test/installed.test.mjs` and run with `npm run test:installed` against an installed build, which CI does under `xvfb-run` in the packaging job: look for the case that removes a tool, sees the first-run page, puts the tool back in `~/.niwa/bin`, presses "Check again" and finds the session list with one bunki-core running. Then walk it by hand in the unpackaged app from `npm run build`, with a private home folder, a private data folder, a free port, and stand-in niwa, koto, shirabe and claude in that home; never move, sign out or change the machine's own tools or its running bunki. Clear every `KOTO_SESSION_` variable from the app's environment, so a mistake can't reach real koto sessions. Start with `PATH=/usr/bin:/bin`: (1) leave koto out of `~/.koto/bin` and open the app; the first-run page names koto with its install command as selectable text, and no bunki-core runs. (2) Put the stand-in koto there and press "Check again"; the first-run window closes and the session list opens, with no restart. (3) Make the stand-in `claude` exit 1 for `auth status` and press "Check again" or open a new window; the band shows `claude auth login` and "Check again", and the new-session control is gone. (4) With the band up, add a session to the fixture as a terminal start would; it appears in the list, opens, and a message sent from the page reaches the stand-in niwa. (5) Make `auth status` exit 0 and press "Check again"; the band goes and the control returns. (6) Press "Check again" several times quickly and read the stand-in's call log; no two `auth status` runs overlap.

**Dependencies**: Step 1

**Files**: `desktop/src/main/toolkit.ts`, `desktop/src/main/setup.ts`, `desktop/src/main/main.ts`, `desktop/src/main/core.ts`, `desktop/src/main/window.ts`, `desktop/src/shared/toolcheck.ts`, `desktop/src/shared/channels.ts`, `desktop/src/preload/api.ts`, `desktop/src/preload/bridge.ts`, `desktop/src/preload/setup.ts`, `desktop/src/pages/tool-check.ts`, `desktop/src/pages/tool-check.html`, `desktop/src/pages/tool-check.css`, `desktop/scripts/build.mjs`, `desktop/package.json`, `desktop/test/toolkit.test.mjs`, `desktop/test/toolcheck.test.mjs`, `desktop/test/setup.test.mjs`, `desktop/test/bridge.test.mjs`, `desktop/test/webprefs.test.mjs`, `desktop/test/installed.test.mjs`, `ui/src/SetupBand.tsx`, `ui/src/App.tsx`, `ui/src/api.ts`, `ui/src/types.ts`, `ui/src/styles.css`, `ui/test/setup.test.tsx`, `core/cmd/bunki-core/setup_test.go`, `core/internal/api/setup_test.go`, `CLAUDE.md`, `docs/install/`

### Step 3: The install command brings niwa, koto, shirabe and the plugin and says what it did

**Goal**: Someone with none of the tools runs the one documented command and ends with bunki, niwa, koto, shirabe and the shirabe plugin in place, each through its own published means, and a closing list saying what happened to each item. Opening bunki from a launcher straight afterwards finds all of them, using the folders Step 2 added to the app's search. A person who manages the tools themselves passes `--app-only` and gets the app alone.

**Acceptance Criteria**:

- [ ] In a home with none of the tools, `install.sh` installs the app, then niwa, koto and shirabe. Each tool's `https://raw.githubusercontent.com/tsukumogami/<name>/main/install.sh` is fetched with the app download's HTTPS-only `curl` options into the script's private temporary folder, and run only once the whole file has arrived, from standard input with no options, by `sh` for niwa and `bash` for koto and shirabe. No `BUNKI_` variable, and nothing else that says bunki is the caller, reaches an installer or `claude`.
- [ ] The script judges a tool present with the app's own search: `check_niwa` becomes a general `find_tool <name>` over the same ordered folders `buildPath` uses, reads the version with the command the app uses (`koto version --json` for koto, `--version` for the others), and compares it with that tool's line in the installed package's `toolkit-minimums`. A tool found at or above its minimum is left as it is and `skipped`; one found below it is `updated`; one that search doesn't find is `installed`, even when some other folder holds it. A tool counts as installed or updated only when a second search, after its installer ran, finds it at or above the minimum; anything else is `failed`. When the second search still finds an older copy first, the script names that copy's path.
- [ ] The plugin comes last. When Claude Code's installed-plugins record (under `CLAUDE_CONFIG_DIR` when set, else `~/.claude`) already lists a `shirabe@<marketplace>` install the app's `checkPlugin` accepts, it's `skipped` and `claude` isn't run. Otherwise the two commands in `PLUGIN_COMMANDS` (`desktop/src/shared/toolcheck.ts`) run through the `claude` the same search finds, and it's `installed` only when the record then lists it. No `claude`, or a command that fails, makes the plugin alone `failed`. A test runs the script's judgment and `checkPlugin` over the same records (present, absent, another plugin only, unreadable) and they agree on each.
- [ ] A failed item never stops the ones after it, and the app stays installed. The script ends with one line per item in the fixed order app, niwa, koto, shirabe, plugin, in the design's form: the item, then `installed`, `updated`, `skipped` or `failed`, then the version, for a skipped tool its path too, and for a failed item `run:` and the command a person can run, which for a tool is its `INSTALL_COMMANDS` text exactly and for the plugin both `PLUGIN_COMMANDS`. A last line names the README's next step. The exit status is zero when nothing failed and non-zero otherwise.
- [ ] `--app-only` installs the app alone: no tool installer is fetched, `claude` is never run, no shell startup file changes, and the closing lines name the app only. `--help` and the script's header describe it, say that without it the tools' own installers add a line to shell startup files, and no longer promise that no startup file changes. It's refused together with `--uninstall`, which still removes only what bunki installed and says the tools and the plugin stay.
- [ ] A second run in the same home exits zero, reports the three tools and the plugin as skipped, and leaves every file the first run installed or edited with the same content.
- [ ] An unsupported system or processor is refused before anything changes or is downloaded, naming what was found and what's supported. An app download that fails or doesn't match `checksums.txt` stops the script before any tool is attempted. `sudo` runs only for the app's package on Ubuntu, and `sudo -k` drops the cached password before anything fetched runs; on macOS `sudo` is never run. No `gh` and no `claude auth` command runs.
- [ ] `BUNKI_TOOL_INSTALLER_BASE` replaces the address the tools' installers come from, under the rule `BUNKI_DOWNLOAD_BASE` follows: `https://` or `file://` only, anything else refused before a download. When it's set, the script prints the address on a line of its own before it fetches anything from it, and again in its closing lines.
- [ ] `docs/install/install-script.md` lists every shell startup file and folder the tools' installers may change, says before its first command that they do, documents `--app-only`, and says that the tools' install scripts are neither pinned to a commit nor checked against a published checksum. The other guides, and the README's own install section, are Step 5's.
- [ ] Every existing job that runs `packaging/test-install.sh`, the two in `release.yml` included, runs only the stand-in cases: nothing fetched from another repository is executed there. The tools' real installers run in one CI job of their own on Ubuntu and macOS, with a read-only token and nothing uploaded, which isn't in `release.yml`. `prepare-release.yml`'s `required-checks` list names it, and `scripts/check-release-required-checks.sh` passes.
- [ ] No test or CI step needs an Anthropic API key, a signed-in Claude Code or any other real credential. `claude` is a stand-in in every run, one that records its arguments and writes a plugin record.

**Check**: `shellcheck install.sh packaging/*.sh` passes. `packaging/test-install.sh <packages folder> <version>` passes on Ubuntu and on macOS against packages built from the branch, in scratch homes, with recording stand-ins for the tools' installers, `sudo`, `gh` and `claude`. Its output names a case for each of: a home with nothing; one tool's installer failing (the other two and the plugin still attempted, non-zero exit, that tool's command printed); an installer download cut short (nothing of it run); the plugin command failing; no `claude` at all; a tool one version below its minimum; an older copy still found first after the installer ran; a tool at its minimum; a tool only in a folder the search doesn't cover; `--app-only`; an unsupported system and an unsupported processor; a second run; and nothing an installer or `claude` received holding "bunki". The CI job with the real installers runs the route in a fresh home with the stand-in `claude`; compares the home before and after, and fails on a changed file outside those the guide lists; runs the app's own check (`findToolkit` and `checkPlugin`) with `PATH=/usr/bin:/bin` and no variable from the installing shell, expecting every item ok; and runs the route again, expecting every item skipped. In `desktop/`, `npm test` passes with the plugin parity test, and with a test that the commands `install.sh` prints are the ones in `INSTALL_COMMANDS` and `PLUGIN_COMMANDS`. A local run uses scratch homes and stand-ins only: the tools' real installers run in CI and never on a person's machine as part of this check, and no local run touches the machine's own tools, home folder or running bunki.

**Dependencies**: Step 2

**Files**: `install.sh`, `packaging/test-install.sh`, `.github/workflows/ci.yml`, `.github/workflows/prepare-release.yml`, `desktop/test/toolkit.test.mjs`, `desktop/test/toolcheck.test.mjs`, `docs/install/install-script.md`, `CLAUDE.md`

### Step 4: Picking a kind of task that opens a pull request shows a GitHub sign-in notice

On the new-task form, choosing one of the listed pull-request kinds with `gh` signed out or missing shows a notice with what to do, again on start, and never refuses the start.

### Step 5: The README names its release, gives the one command and the first task, and a stale release link fails the release

Following the README alone installs everything and reaches a first plain request in a workspace made from bunki's repository, and `scripts/check-readme-version.sh` fails both release workflows when the README's release link isn't the version being released.

### Step 6: A dry run in a private home is on record and the walk script is ready to time

`docs/walks/RECORD-first-task-dry-run.md` records the README followed by hand in a private home folder, and `docs/walks/WALK-first-task.md` is the script a timed walk on a clean machine follows.

## Implementation Sequence

The steps run in order, as commits in one pull request. Step 4 needs only
step 1 and could be done beside steps 2 and 3. The plan's owner details step
3 once step 2's work is done, and each later step the same way, in a commit
that touches only this plan. The timed walk on a clean machine is not part of
this plan: step 6 leaves the script ready for it.
