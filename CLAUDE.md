# bunki

bunki is a desktop app for starting agent tasks and following each one through. It
builds on koto (workflow engine), shirabe (workflow skills) and niwa (workspace
manager), all in the tsukumogami org.

## Repo Visibility: Public

## Default Scope: Tactical

## State

bunki has two parts. `core/` is bunki-core, a Go program (standard library only,
module at the repository root) that serves a page on 127.0.0.1: it lists
tasks by running `niwa sessions --json`, starts a task with `niwa dispatch --detach
--json --interactive --keep-alive=false --permission-mode default --environment -
[--name n] [--skill s] -- <prompt>` from the chosen workspace folder, its
environment document on stdin naming the search path and, in `plugin_dirs`,
`<data dir>/plugin` (the workspaces come from `niwa workspace
list --json`, the run-as list from the harness's installed-plugins record, read in
`core/internal/skills`), sends a message to a task with
`niwa retask --json [--interrupt] -- <target> <text>`, holds a message for a
task's turn end in `core/internal/held` (one owner-only file per task under
`<data dir>/held/`, written through `appdata`, delivered by a loop that ticks
every second and computes the task's mark through the same `marks.Marker` the
task list uses; an attempt bunki can't read the answer to, or one a crash cut
short, hands the text back rather than retrying), makes a workspace when the
person asks, with `niwa workspace make --json --repo <line> [--repo <line> ...]
<name> <folder>` run from the folder's parent, and retries a repository a make
didn't clone with `niwa workspace retry --json <name> <repo>` run from the
workspace's folder (`core/internal/makes`: one make or retry at a time, niwa's
progress lines read as they arrive into the state `GET /api/makes` serves, and
an owner-only record under `<data dir>/makes/`, read back at start, kept until
every repository is cloned or the person dismisses it, and removed at once when
niwa refuses the make; a make is ended after 60 minutes and a retry after 30,
and reads as unreadable; a record found still running at start, or a run bunki
ends because it is quitting, reads as cut off; at most 100 records are read, any that
doesn't parse shown by its file name with dismiss only), and shows a task's conversation from the
agent's own record: every prompt, one line per burst of tool calls, and each turn's
closing message. Once at start it runs `niwa sessions --json bunki-version-probe`
from `/`: a `usage` refusal means niwa is older than v0.49.0, and the page then
offers no start, as it does when niwa isn't on the search path. With a niwa that has no session listing, it reads niwa's
session record files under each `--workspace-root` instead; that fallback lives in
`core/internal/tasks/records` so it can be deleted on its own. The record reader in
`core/internal/transcript` opens only that one file, and only when it's a regular
file, not a symlink, under the harness's `projects/` directory. Each listed
task carries a mark (`working`, `waiting`, `your_turn`, `not_running` or
`unknown`) from `core/internal/marks`, which reads the harness's per-process
status records, `<harness home>/sessions/<pid>.json`, keeping only
`sessionId`, `status` and `waitingFor`, together with niwa's `exists` answer
and the kind of the transcript's last turn-bearing line; any read it can't
trust gives `unknown`, never `working`. A record whose `status` is `waiting`
gives `waiting`, and the entry's `wait` names its kind from `waitingFor`:
`permission prompt` is `permission`, `input needed` is `question`, and any
other string, an object or none is `dialog` (a number or a list is
`unknown`); `waitingFor` beside any other status is ignored. A task whose
permission request bunki holds is `waiting` with kind `permission` and
`card: true` whatever its record says. A Waiting task with no card has a
hand-off notice in its conversation (`notice`: the kind, for a permission
request `not_held` when bunki doesn't hold it, `stood_too_long` when bunki
held it until the standing time ran out or `not_delivered` when the page's
answer didn't reach the hook, and `claude attach <id>`, the
niwa listing's `short_id` or else the session id, only when that id is 1 to
64 letters, digits and dashes starting with a letter or digit). The page
shows Waiting on you with an icon only that mark carries, heads the list
with "N waiting on you", shows the notice with a Copy control for the
command, and warns in the message box that sending now declines the wait,
offering "Send when the turn ends" (held, the default) or "Decline and
send" (the send mode `decline`), card or notice. "Decline and send" runs
`niwa retask --json -- <target> <text>` without `--interrupt`, which ends
the prompt the session is stopped on; so does an `interrupt` send to a task
bunki-core itself marks Waiting, and only "Interrupt and send" for a
Working task adds `--interrupt`. When a send answers delivered and bunki
held a request for the task as it began, `permreq.Table.Decline` ends that
request as declined: its hook's connection is closed unanswered (the hook
exits 0 with no output), the card goes, its line reads `declined` (or, when
the harness ended the hook first, its `ended_in_session` line becomes
`declined`), and the answer carries `request_declined`, which the message
box's notice says. A refused (`busy` included, which still holds the
message) or unreadable send leaves the request and its card. The held loop
never delivers to a Waiting task, and a held request marks its task
Waiting, so a message held behind a card waits until the card is answered
and the mark leaves Waiting, then goes under the usual rules. Nothing
notifies outside the window: `ui/scripts/lint.mjs` and
`desktop/test/notifications.test.mjs` fail on a desktop notification, a
sound or a badge (`Notification`, `new Audio`, `setBadgeCount`,
`setAppBadge`, `dock.setBadge`, `dock.bounce`, `flashFrame`,
`setOverlayIcon`, `beep`), each with planted cases. A task niwa refused a message to with `unknown-target`,
`job-entry-gone`, `instance-gone` or `transcript-gone` (a send or a held
delivery) is listed with `can_message: false` and the reason's sentence; that
is kept in memory only, so the data directory still holds just `lock`,
`held/`, `makes/`, `plugin/` and `hook-path`, and `hook.sock` while
bunki-core runs. The page then shows that reason in place of the task's
mark (Instance gone, say), in the list and the conversation header, since
the harness process may still read idle and the mark alone would say Your
turn. The task list and
conversation documents' schemas, `schema/bunki.task-list.v1.json` and
`schema/bunki.conversation.v1.json`, are generated from the Go types by
`core/tools/schemagen`; rerun it after changing them.

A task's permission requests come to the page. At start bunki-core writes,
through `appdata`, the plugin every task it starts carries
(`<data dir>/plugin`: `.claude-plugin/plugin.json` and `hooks/hooks.json`, a
PermissionRequest hook for every tool with a 2,760-second timeout) and
`hook-path`, the path of the running executable, and listens on the unix
socket `<data dir>/hook.sock`. The hook's command reads `hook-path`, changes
to the data directory and runs `bunki-core hook`, always exiting 0.
`bunki-core hook` (`core/internal/hookclient`) dials `hook.sock`, sends the
session, tool and input, and prints the harness's allow or deny line once the
person answers; anything else, SIGTERM included, ends it with no output, so
the request stands in the task's own terminal. `core/internal/permreq` holds
one request per session, matched to a listed task by session id, and shows
it as the conversation document's `card`. The card's text is a Bash call's
command, after a "Runs outside the sandbox." line when the call sets
`dangerouslyDisableSandbox`; an `Edit`, `Write` or `NotebookEdit` call's file
path, then its new content; and any other call's input as indented JSON.
Control, bidirectional, zero-width and other invisible format characters
show as escapes (`\u202e`), newlines and tabs excepted; a text past 2,000
characters is cut there, never inside an escape, with `shortened` set and
the whole escaped text in `full_text`; `touches_bunki` is set when the text
names the data directory as given, symlinks resolved, or under `~/` or
`$HOME/`. The page's `PermissionCard` renders the text as text, says
"(shortened)" with "Show all", keeps Allow once off until the whole text
has been shown (Deny never waits), warns when the request touches bunki's
own files, and posts to `POST /api/tasks/{id}/requests/{request}`,
which answers 200 `{"applied":true}` or 409 `{"applied":false,"reason":...}`
with reason `ended` or `not_delivered`: `ended` when the request isn't the
task's current one or a reading has marked it ended in the session,
`not_delivered` when the write to the hook failed. The
`allowed` or `denied` line is recorded only once that write succeeds, so a
failed one records nothing and leaves the request standing in the session.
The harness doesn't end a hook whose request was answered in the session,
so the session's status record ends it: `marks.Marker` hands each reading,
per session, to `permreq.Table.Observe` through a function (the record's
own state, before a held request marks the task Waiting, so a held session
reading `busy` counts as out of `waiting`). Only readings started at
least a second (`ReadingGap` in `core/internal/permreq`) after `Card`
first handed the request out, and after the last reading that counted,
count; one inside that gap changes nothing, but a permission wait still
starts the count again whenever it comes. One reading out of `waiting`
marks the request ended in the session, and an answer to it is then
refused as ended, with nothing written to the hook and no line; two in a row with no permission
wait, an unreadable reading counting, close the card and the hook's
connection unanswered. A second connection for a held session is closed
unanswered unless the held request is marked ended; then it replaces it,
closing the old connection unanswered. A request that ends leaves one line
in its task's conversation (item kind `permission`: tool, shortened text,
`outcome` `allowed`, `denied`, `declined` or `ended_in_session`, and time), merged
after the item it follows; the lines are kept per task in memory only and
go when bunki-core stops. A request bunki holds 45 minutes is dropped
unanswered with no line, and so is every one when bunki-core stops; one
whose hook goes away is dropped with its line. In each of those
cases, and with no bunki-core running or another holding the data
directory's lock, the hook exits 0 with no output, so the request stands
in the session and the page shows the hand-off notice. `permreq.Table`
remembers, in memory only, the sessions whose request it dropped at the
standing time, until a reading sees the session's record out of `waiting`
or a new request for it is held; `marks.NoticeFor` asks it through a function,
so `marks` doesn't import `permreq`, and gives `stood_too_long` for those.
When `WritePlugin` or `ListenHook` fails, bunki-core says so once and runs
on, starting tasks without `plugin_dirs`; the task list's
`requests_in_terminal` is then true and the page says each task's
permission requests stay in its own terminal. A test build of bunki-core
(`go test -c`, run with `BUNKI_CORE_AS_CORE=1` or `BUNKI_CORE_AS_WRITER=1`)
reads `BUNKI_TEST_STANDING_SECONDS` to shorten the standing time;
`readonlycheck` fails any non-test file of the binary that names a
`BUNKI_TEST_` variable, so the release binary ignores it.
`TestEndToEndHandOff` runs that test build through a request standing too
long, a hook killed mid-hold, a quit mid-hold and no bunki-core running.
The hook's three times are ordered: bunki-core
holds a request 45 minutes (`StandingTime` in `core/internal/permreq`), the
hook waits 45 minutes 30 seconds (`StandingTime` in
`core/internal/hookclient`) and the harness gives it 2,760 seconds
(`HookTimeout` in `core/internal/appdata`, which `core/tools/fixture`
checks); change them together. `ui/` is that page, written in TypeScript and React and
bundled with esbuild; bunki-core embeds the built page when built with the
`embedui` tag. `desktop/` is the Electron app that packages both. Before anything else, its
main process finds the toolkit (niwa, koto, shirabe and Claude Code) with
`desktop/src/main/toolkit.ts`: it reads the login shell's environment (bash,
zsh or sh only, killed after 5 seconds), builds PATH from it plus a fixed list
of install folders, and checks each tool's version against bunki's minimum.
That module doesn't import `electron`, so its tests run under plain Node. With
every tool in order the app starts bunki-core from its resources with that
environment, `--data-dir` set to the `core` folder inside the app's own
folder (`app.getPath('userData')`), and `--exit-with-stdin`, holding the other
end of that pipe so bunki-core never outlives the app, and shows the page in a
sandboxed window of its own, loading the exact link bunki-core prints so the
start code in its fragment reaches the page. Otherwise it shows its bundled tool-check page,
`desktop/src/pages/tool-check`, naming the failing tools, and starts nothing.
`desktop/src/main/core.ts` watches bunki-core: when it can't start, prints
nothing within 25 seconds (longer than its niwa version probe and its
`niwa workspace list`, 10 seconds each, which can run back to back before it
prints), finds port 7471 taken, or exits while its page
shows, the window shows the other bundled page, `desktop/src/pages/core-stopped`,
with its exit status and last error line, and nothing else starts. Only one
copy of the app runs: the single-instance lock is taken before the toolkit
check, and a second launch brings the first window forward and exits. Each
page's words come from a pure function in `desktop/src/shared/` that `npm test`
covers. The window stays on bunki-core's origin (`desktop/src/main/navigation.ts`,
also tested under plain Node): page content can't navigate it anywhere else or
open a second window, an outside `http:` or `https:` link goes to the default
browser, and every permission request and check is denied but one:
bunki-core's own page may write text to the clipboard
(`clipboard-sanitized-write`, `permissionGranted` in navigation.ts), which
the hand-off notice's Copy needs. On Linux the app
points its own XDG_DATA_HOME and XDG_CACHE_HOME inside its config folder, so
it starts `xdg-open` itself, detached, with the launcher's values put back
(`browserEnv` in navigation.ts); macOS uses `shell.openExternal`. Electron's
default menu, with Reload and Toggle Developer Tools, is replaced: Linux has
none, macOS only the app, Edit and Window menus. When the app quits it closes
bunki-core's standard input and kills it only after 3.5 seconds
(`STOP_TIMEOUT_MS` in `desktop/src/main/core.ts`), longer than bunki-core's
own shutdown of at most 3 seconds (`ShutdownLimit` in
`core/internal/api/runs.go`). In that shutdown a task start or a send still
waiting on niwa gets 2 seconds (`RunGrace`, beside it)
before bunki-core kills that niwa run's process group and waits up to half a
second for it (`KillWait` in `core/internal/niwarun/niwarun.go`), so no niwa
run outlives it; a send cut off that way is kept as a returned held message,
shown after the next start. All four fit inside the 5 seconds the PRD gives a
quit to end every bunki process, with 1.5 seconds left for the app's own
exit, which `npm test` checks. Change the four numbers together, and
`stopTimeout` in `core/cmd/bunki-core/e2e_test.go` with them. The packaged
runtime's fuses (`electronFuses` in `electron-builder.yml`) turn off
`ELECTRON_RUN_AS_NODE`, `NODE_OPTIONS` and the `--inspect` arguments and load
the app only from its checked `app.asar`; `scripts/check-fuses.mjs` reads them
back for both package checks.

`docs/install/` holds one procedure per install route, each linked from the
README: `tsuku.md`, `deb.md`, `apt.md`, `homebrew.md`, `dmg.md` and
`install-script.md`. Each starts from the release, states the supported
systems and the toolkit minimums, lists every prompt in order and ends with
the upgrade, the removal and the folders the app keeps its files in. They
name the release file names, the toolkit minimums in `toolkit.ts`, the
messages `install.sh` prints, the apt commands in `packaging/apt/README.md`
and the folders the app keeps its files in, so change them when any of those
change. `tsuku.md`'s heading "The sandbox exception on Ubuntu" is linked from
the tsuku recipe's notice, so keep its wording. `docs/release/owner-setup.md`
is the owner's checklist for the apt repository, the Homebrew tap and the
first tag; it names every secret and variable the release workflow's `apt`
and `homebrew` jobs read, so add a name there when a job reads a new one.
`install.sh` repeats two lists from elsewhere: the folders it searches for niwa
(in `check_niwa`) must stay the ones `toolkit.ts` searches, and the folders
`--purge` removes must stay the ones the app keeps its files in, which the
Homebrew cask's `zap` also lists. Change all of them together. The niwa
minimum isn't repeated: `install.sh` reads it from the package's
`toolkit-minimums`, which `npm run build` writes from `toolkit.ts`.

bunki-core writes files only under its `--data-dir`, opens no outbound
connection but the hook's dial of `hook.sock`, and runs no program but niwa,
found on the absolute entries of its PATH that exist as directories (niwa
refuses a search path holding any other). That's enforced, not just stated.
`.golangci.yml` bans write calls, network clients and process starts (only
`core/internal/fsread` may open files to read, only `core/internal/appdata` may
write, and only under the data directory, only `core/internal/hookclient` may
dial, and only `core/internal/niwarun` may
run niwa), `core/tools/readonlycheck` checks the whole dependency graph of the
binary the same way and holds niwa's arguments to constants and validated
values, the hook to one `net.DialTimeout("unix", "hook.sock", ...)`, a unix
listen to `appdata`, and `ApplyAnswer`, which answers a permission request,
to the answer endpoint's handler in `core/internal/api`, and the sentinel runs the built binary and fails if any file under its
home, harness home or workspace changes. Each guard has a self-test with planted
violations, so a guard that stops catching things fails CI too.

Every `/api/` request but the start-code exchange needs the per-start credential
in `X-Bunki-Credential`, and requests that change something need the page's
exact Origin; `core/internal/guard` holds those rules.

The CI job `skeleton` lists the required files; add a file to its list when it
becomes required too.

### Build and test

The page, from `ui/` (Node 22):

```bash
npm ci --ignore-scripts
npm run typecheck
npm run lint
npm test
npm run build
```

The core, from the repository root (Go version from `go.mod`). The `embedui`
build and `readonlycheck` need `ui/dist`, so build the page first:

```bash
test -z "$(gofmt -l .)" || { gofmt -l .; exit 1; }
go vet ./...
go install "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.12.2"
golangci-lint run ./...
go run ./core/tools/lintfixture golangci-lint
go run ./core/tools/readonlycheck
go run ./core/tools/readonlycheck -self-test
go run ./core/tools/readonlycheck -self-test-deps
go run "golang.org/x/vuln/cmd/govulncheck@v1.1.4" ./...
go test -race ./...
go run ./core/tools/schemagen -check
go test -run 'TestTaskListFixtures|TestTaskListRejectsInvalidSessions|TestTaskListSpeed' -v ./core/cmd/bunki-core
go test -run 'TestConversationFixtures|TestConversationSpeed' -v ./core/cmd/bunki-core
go test -run TestPromptness -v ./core/cmd/bunki-core
go test -run TestStraceAllowList -v ./core/cmd/bunki-core
CGO_ENABLED=0 go build -tags embedui -o "$RUNNER_TEMP/bunki-core" ./core/cmd/bunki-core
BUNKI_CORE_BIN="$RUNNER_TEMP/bunki-core" go test -run TestEndToEnd -v ./core/cmd/bunki-core
go run ./core/tools/sentinel -bin "$RUNNER_TEMP/bunki-core"
go test -c -o "$RUNNER_TEMP/bunki-core-writer" ./core/cmd/bunki-core
go run ./core/tools/sentinel -bin "$RUNNER_TEMP/bunki-core-writer" -expect-change -env BUNKI_CORE_AS_WRITER=1
```

Set `RUNNER_TEMP` to any scratch directory when running these locally. The
sentinel and the end-to-end test run the same scripted session
(`core/tools/fixture/script.go`): a start, a message sent now, a held message
withdrawn before delivery and another delivered once the fixture's turn ends,
two Bash permission requests, raised by running the exact command from
`hooks.json` through `sh -c` from the test process, one denied (after an
answer under another listed task's id and two the guard refuses apply
nothing) and one allowed, one answered in the session whose card two
task-list readings close, a second request refused while one is held and a
third replacing it after one reading out of `waiting`, one declined by a
message sent with "Decline and send" (a plain retask, the hook exiting 0 with
no output) and one allowed while a message held behind its card waits past
the held loop's 10-second fallback, delivered once the card is answered and
the turn has ended, each ending in its line in the conversation, then a make that fails one repository (niwa v0.49.0's recorded stream) and a
retry that clones it. The sentinel then interrupts the core and fails unless it
exits within `ShutdownLimit`; the end-to-end test also replays the recorded
make in both orders niwa may report the repositories in.
On Linux, CI also sets `BUNKI_E2E_STRACE=1` for the end-to-end test, which then
runs the binary under `strace` and fails if it starts any program but niwa,
if its own process makes any connect, or a bind or listen on anything but
`hook.sock` and its own 127.0.0.1 port (Go's loopback IPv6 probes aside),
or if it
runs niwa with a shape other than the six on its allow-list
(`sessions --json [target]`, `workspace list --json`, the one `dispatch` shape,
`retask --json [--interrupt] -- <target> <prompt>`,
`workspace make --json --repo <line> [--repo <line> ...] <name> <folder>` and
`workspace retry --json <name> <repo>`);
`readonlycheck` holds the source to the same words, so a planted
`workspace destroy` fails it; `TestStraceAllowList`
is that check's self-test, planting among its cases a connect, a bind and
a listen the core's own process mustn't make. `TestPromptness` lists 20 tasks and measures how
soon a started task, a new conversation item, a mark change, a task
turning Waiting, its leaving Waiting, a permission request's card, that
card's going once its request is answered in the session (two readings),
a card's going once a "Decline and send" on it answers delivered and a held
message's delivery show, against limits of 5, 10, 10, 5, 10, 5, 10, 5 and
15 seconds.

The desktop app's Ubuntu package, from `desktop/` (Node 22.18 or later, whose
type stripping `npm test` relies on, and Go as above, Linux, after the page's
build). `npm ci --ignore-scripts` leaves out the Electron runtime, so the next
line fetches it; it checks the download against the SHA-256 list the electron
package ships. The installed-app test then runs `/opt/bunki/bunki` (or the app
`BUNKI_APP` names) as a launcher would, with `PATH=/usr/bin:/bin` and the
tools in `~/.tsuku/tools/current`: with a fake niwa, where the window shows
the task list; with niwa missing and koto too old, where it shows the
tool-check page and no bunki-core runs; and through the failure cases (the
main process killed, a second launch, port 7471 taken, bunki-core exiting,
silent or killed, and an empty task list), then the window itself (the exact
link bunki-core prints, its start code and an added query included; outside links reaching a
stand-in `xdg-open`, which must see the launcher's XDG data and cache
folders, not bunki's, while refused navigations leave the window put; every
permission denied but the clipboard write; `ELECTRON_RUN_AS_NODE=1` not
running Node; a 500-item conversation, from `go run ./core/tools/fixturedir
-items 500`, scrolled item by item to its last), then a task's permission
requests, raised by running the exact command from the data folder's
`plugin/hooks/hooks.json` through `sh -c`: the task marked Waiting on you
and its card naming the tool and command, Allow once and Deny printing the
allow and deny lines from the hook and leaving `allowed` and `denied`
lines, Decline and send running a `retask` without `--interrupt`, closing
the card within 5 seconds and leaving the hook exiting 0 with no output,
and a hook still held when the window closes ending the same way; and a
hand-off notice for an `input needed` record, whose Copy puts exactly
`claude attach <id>` on the clipboard, read back by pasting into the
message box. Every process check leaves out `bunki-core hook` processes,
which belong to a task's session, and a case of its own checks that a
leftover `bunki-core` is still caught. The fuses turn off Node's inspector, so the test starts the
app with `--remote-debugging-port=0` and drives the window over the DevTools
protocol; it can't reach the main process. The cases that need a failing or
altered bunki-core swap a stand-in into the app's resources and put the real
one back, using `sudo -n` when the file isn't writable, as under `/opt/bunki`.
It needs a display with a window manager (`xvfb-run` with openbox in CI),
`xdotool` and `xwininfo`, through which the second-launch case minimizes the
window and reads it back, and port 7471 free. Without a display,
`BUNKI_APP_ARGS="--ozone-platform=headless --ozone-override-screen-size=1600,1000"`
runs every case but that one, with the windows at their real size.

Every package but the deb is named by `BUNKI_VERSION`: the short commit on a
pull request or a push to `main`, the tag without its `v` in a release (which
also passes `-c.extraMetadata.version="$BUNKI_VERSION"` so the app carries it;
elsewhere it says 0.0.0). The deb is named by `DEB_VERSION`, which is also its
control `Version`: `packaging/deb-version.sh` replaces the first `-` with `~`,
so dpkg sorts `0.1.0~rc.1` below `0.1.0`. A release maps the tag's version, CI
maps `0.0.0-ci.<commit>`, and `check-deb.sh` reads `DEB_VERSION` from the
environment. `npm run build` writes the 512-pixel icon
(`scripts/make-icon.mjs`, drawn in code) and `toolkit-minimums`, the
`toolkit.ts` minimums one tool per line, which every package carries in its
resources for `install.sh`. `package:linux` makes both the deb and
`bunki-<version>-linux-x64.tar.gz`, the app folder with `bunki.png` and the
launcher entry template `bunki.desktop.in` (from `linux/`) at its top.
`scripts/add-launcher.sh` then repacks the tarball, owned by root, with
`bunki-launcher` (from `linux/`) beside `bunki`: a `sh` script that starts
`bunki` with `--no-sandbox` only while
`/proc/sys/kernel/apparmor_restrict_unprivileged_userns` reads `1`, as on
Ubuntu 24.04, where a per-user copy has no AppArmor profile. It's added after
the build so the deb, made from the same app folder, never holds it.
`scripts/check-launcher.sh` runs it against a stub `bunki` and a stand-in
sysctl file. `scripts/check-tar.sh` checks the tarball as `check-deb.sh`
checks the deb, fuses included, and also `bunki-launcher`, root ownership and
every entry's mode and symlink target; CI checks that both fail a package
whose bunki can run as Node, and that `check-tar.sh` fails a tarball without
`bunki-launcher` or with it not executable. The packaging scripts at the
repository root then run against these packages (`apt-ftparchive` from
apt-utils, `gpg`, `python3`, `curl` and `shellcheck` needed):

```bash
npm run check-versions
npm ci --ignore-scripts
node node_modules/electron/install.js
npm run typecheck
npm test
npm run build
(cd .. && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags embedui -o desktop/build/core/linux-x64/bunki-core ./core/cmd/bunki-core)
export BUNKI_VERSION="$(git rev-parse --short=7 HEAD)"
export DEB_VERSION="$(../packaging/deb-version.sh "0.0.0-ci.$BUNKI_VERSION")"
npm run package:linux
scripts/add-launcher.sh "release/bunki-$(git rev-parse --short=7 HEAD)-linux-x64.tar.gz"
scripts/check-launcher.sh
scripts/check-deb.sh "release/bunki_${DEB_VERSION}_amd64.deb" "$(git rev-parse HEAD)"
listing=$(dpkg-deb -c "release/bunki_${DEB_VERSION}_amd64.deb")
if grep -q 'bunki-launcher' <<<"$listing"; then echo "the deb holds bunki-launcher, which only the tarball may carry"; exit 1; fi
scripts/check-tar.sh "release/bunki-$(git rev-parse --short=7 HEAD)-linux-x64.tar.gz" "$(git rev-parse HEAD)"
(cd .. && shellcheck install.sh packaging/*.sh packaging/homebrew/*.sh packaging/apt/*.sh desktop/scripts/*.sh desktop/linux/bunki-launcher)
(cd .. && packaging/test-deb-version.sh)
(cd .. && BUNKI_TEST_APT=real packaging/apt/test-repo.sh "desktop/release/bunki_${DEB_VERSION}_amd64.deb")
(cd .. && packaging/homebrew/test-update-cask.sh)
(cd .. && packaging/homebrew/test-publish-cask.sh)
(cd .. && packaging/test-install.sh desktop/release "$(git rev-parse --short=7 HEAD)")
sudo apt install "./release/bunki_${DEB_VERSION}_amd64.deb"
xvfb-run -a -s "-screen 0 1600x1000x24" sh -c 'openbox & npm run test:installed'
```

The macOS zips and disk images, from `desktop/` on a Mac (Node and Go as
above), a zip and a .dmg for Apple Silicon and the same for Intel: each zip
holds `bunki.app` alone, and each image, mounted, shows `bunki.app` beside an
`Applications` link. The electron
package's script fetches only one architecture into
`node_modules/electron/dist`, so it runs once per architecture and each
runtime moves to `build/electron/darwin-<arch>`, which the `package:mac:*`
scripts name. The apps are ad-hoc signed; electron-builder skips signing on a
pull request unless `CSC_FOR_PULL_REQUEST` is `true`, which CI sets.
`scripts/check-zip.sh` unpacks a zip with `ditto` and checks the signature,
each binary's architecture, bunki-core's build settings and commit, the
minimum macOS version, the bundled pages, `toolkit-minimums`, the fuses and
that no file but a Mach-O binary holds `no-sandbox` or
`ELECTRON_DISABLE_SANDBOX`; with `--app <bunki.app>` it checks an app folder
in place. `scripts/check-dmg.sh` attaches an image read-only at a private
mount point, checks for `bunki.app` and the `Applications` link, runs
`check-zip.sh --app` on the mounted app and detaches the image however it
ends. CI also checks that `check-zip.sh` fails an Apple Silicon zip holding
the Intel bunki-core, a bunki that can run as Node and a script setting
`ELECTRON_DISABLE_SANDBOX`, and that
`check-dmg.sh` fails an Apple Silicon image with no `Applications` link, the
Intel bunki-core and a script passing `--no-sandbox`, then installs the
runner's zip with `install.sh` as on Linux, checking the installed app's
signature:

```bash
npm run check-versions
npm ci --ignore-scripts
mkdir -p build/electron
for arch in arm64 x64; do
  rm -rf node_modules/electron/dist node_modules/electron/path.txt
  npm_config_arch="$arch" node node_modules/electron/install.js
  mv node_modules/electron/dist "build/electron/darwin-$arch"
done
npm run typecheck
npm test
npm run build
(cd .. && CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -tags embedui -o desktop/build/core/darwin-arm64/bunki-core ./core/cmd/bunki-core)
(cd .. && CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -tags embedui -o desktop/build/core/darwin-x64/bunki-core ./core/cmd/bunki-core)
BUNKI_VERSION="$(git rev-parse --short=7 HEAD)" CSC_FOR_PULL_REQUEST=true npm run package:mac:arm64
BUNKI_VERSION="$(git rev-parse --short=7 HEAD)" CSC_FOR_PULL_REQUEST=true npm run package:mac:x64
scripts/check-zip.sh "release/bunki-$(git rev-parse --short=7 HEAD)-macos-arm64.zip" arm64 "$(git rev-parse HEAD)"
scripts/check-zip.sh "release/bunki-$(git rev-parse --short=7 HEAD)-macos-x64.zip" x64 "$(git rev-parse HEAD)"
scripts/check-dmg.sh "release/bunki-$(git rev-parse --short=7 HEAD)-macos-arm64.dmg" arm64 "$(git rev-parse HEAD)"
scripts/check-dmg.sh "release/bunki-$(git rev-parse --short=7 HEAD)-macos-x64.dmg" x64 "$(git rev-parse HEAD)"
(cd .. && packaging/test-install.sh desktop/release "$(git rev-parse --short=7 HEAD)")
(cd .. && packaging/homebrew/test-cask-install.sh desktop/release "$(git rev-parse --short=7 HEAD)")
```

`test-cask-install.sh` needs Homebrew: it fills the cask from a
`checksums.txt` over those four files, runs `brew style` and `brew audit
--cask` on it in a local tap, installs it from the local zips into a
scratch Applications folder, uninstalls it, and checks a wrong SHA-256
fails the install.

Afterwards `node_modules/electron/dist` is gone; `node node_modules/electron/install.js`
puts the host's runtime back.

The release configuration, from the repository root with goreleaser v2 (Node 22
and Go as above). The snapshot build runs the page's install and build itself,
then builds the four embedded binaries into `dist/`. goreleaser writes no
checksums file: `packaging/checksums.sh` writes one `checksums.txt` over a
folder of assets, as the release does over all of them. The checks after it
use `sha256sum`, as on Linux, and need `RUNNER_TEMP` set as for the core:

```bash
goreleaser check
goreleaser release --snapshot --clean
test "$(find dist -maxdepth 1 -name 'bunki-core_*.tar.gz' | wc -l)" -eq 4 || { echo "expected 4 archives in dist"; exit 1; }
test ! -e dist/checksums.txt || { echo "goreleaser wrote dist/checksums.txt; its checksum should be disabled"; exit 1; }
mkdir "$RUNNER_TEMP/assets"
cp dist/bunki-core_*.tar.gz install.sh "$RUNNER_TEMP/assets/"
packaging/checksums.sh "$RUNNER_TEMP/assets"
test "$(wc -l < "$RUNNER_TEMP/assets/checksums.txt")" -eq 5 || { echo "expected 5 lines in checksums.txt"; exit 1; }
(cd "$RUNNER_TEMP/assets" && sha256sum --check --strict checksums.txt)
test "$(find dist -mindepth 2 -type f -name bunki-core -exec go version -m {} \; | grep -c -e '-tags=embedui$')" -eq 4 || { echo "expected 4 binaries built with -tags=embedui"; exit 1; }
test "$(find dist -mindepth 2 -type f -name bunki-core -exec go version -m {} \; | grep -c -e 'CGO_ENABLED=0$')" -eq 4 || { echo "expected 4 binaries built with CGO_ENABLED=0"; exit 1; }
```

### Releases

Pushing a version tag (`v<major>.<minor>.<patch>`, optionally `-suffix`) runs
`.github/workflows/release.yml`. Its `linux` and `macos` jobs build, check and
install-test the deb, the Linux tarball and the two macOS zips, and build
and check the two macOS disk images, from the tagged commit, as above, with
a read-only token. So does the `core` job,
where goreleaser builds bunki-core with `.goreleaser.yaml` (Linux and macOS,
amd64 and arm64, always with `-tags embedui`) without publishing, skipping
its own page build (`--skip=publish,before`) so the archives embed the same
`ui-dist` as the packages. The read-only `assets` job puts those four
archives, the packages and `install.sh` in one folder and writes one
`checksums.txt` over them with `packaging/checksums.sh`. Only the `release`
job can write, and it checks out and builds nothing: it checks the assets
against `checksums.txt`, attests every file's build provenance, and
publishes the release from a draft. Nothing is code-signed beyond the macOS
apps' ad-hoc signature.

The release feeds four install routes. `install.sh`, fetched from
`releases/latest/download/install.sh`, installs the release's .deb with
`sudo apt-get install` on Ubuntu x86-64 (the one `_amd64.deb` line in
`checksums.txt`, downloaded into an owner-only `mktemp -d` folder), saying
first that it's about to ask for an administrator password; sudo runs only
`apt-get install` and `apt-get remove`, after a `sudo -v` check. Once the deb
is in, it removes the per-user copy earlier versions of the script unpacked
under `${XDG_DATA_HOME:-~/.local/share}` (version folders, `current` link,
launcher entry, icon), printing each path. On macOS 15 or later it stays per
user without sudo: `~/Applications/bunki.app` (copied with `ditto`,
signature kept). Another architecture, Linux without `apt-get`, a failing
sudo and macOS before 15 are refused before anything is downloaded. It
checks the download against `checksums.txt` and fails when neither
`sha256sum` nor `shasum` is there, never edits shell startup files, and
reports a missing or too-old niwa (read from the package's
`toolkit-minimums`, found from the login shell's PATH and the folders
`toolkit.ts` searches) without failing. `--uninstall` removes what it
installed (on Ubuntu with `sudo apt-get remove -y bunki`) and `--purge` the
app's data too; `BUNKI_VERSION` and `BUNKI_DOWNLOAD_BASE` (`https://` or
`file://`, printed when set) override the version and the download place,
which `packaging/test-install.sh` uses. That test stands in for sudo,
apt-get and dpkg-query on Linux unless `BUNKI_TEST_APT=real`, which the
`desktop` job and the release's `linux` job set so the deb is really
installed and removed on the runner. The Homebrew cask
`packaging/homebrew/bunki.rb` is a template `update-cask.sh` fills from a
release's `checksums.txt`. The `homebrew` job fills it from the published
`checksums.txt` and pushes it to `tsukumogami/homebrew-tap` as
`Casks/bunki.rb` with `packaging/homebrew/publish-cask.sh`, whose tap
address is a constant and whose token (`HOMEBREW_TAP_TOKEN`) reaches git
only as a `-c http.extraheader`; it stays off until the owner sets
`HOMEBREW_PUBLISH` to `true`, skips prerelease tags, and warns and does
nothing when the token is missing. The cask keeps quarantine. The `apt` job builds an apt
repository new from the release's deb, checked against the published
`checksums.txt`, signs it with `packaging/apt/build-repo.sh` and uploads it
to an S3-compatible bucket, never reading the bucket back; it stays off until the owner sets it up as
`packaging/apt/README.md` says. `packaging/apt/test-repo.sh` serves a
repository it builds over HTTP on 127.0.0.1, fetches the keyring from there
and reads it with apt through the README's source line; with
`BUNKI_TEST_APT=real`, which the `desktop` job sets, it also installs and
upgrades bunki through the system's apt, checks another key is refused, and
removes bunki, the source and the keyring on exit.

## Conventions

- Commit messages and pull request titles follow Conventional Commits
  (`feat:`, `fix:`, `chore:`, `docs:`, `ci:`).
- Pull requests are squash-merged; the commit takes the pull request's title and body.
- No emojis in code or committed documentation.
- No AI attribution or co-author lines in commits or pull requests.

## CI

`.github/workflows/ci.yml` runs six jobs on every pull request and on pushes to
`main`:

- `skeleton` checks that the required files exist and aren't empty, that
  `LICENSE` is the unmodified Apache-2.0 text, that every YAML file parses, and
  runs actionlint on the workflows. Keep its name, since branch protection may
  require it by name.
- `ui` runs the page's commands above and uploads `ui/dist` as the `ui-dist`
  artifact.
- `core` downloads `ui-dist` and runs the core's commands above, on Linux and
  macOS. gofmt, golangci-lint, the lint-guard fixture and govulncheck run on Linux
  only, since what they check doesn't differ by OS; strace runs on Linux only,
  since macOS runners have no equivalent. The workflow says why at each step.
- `desktop` downloads `ui-dist` and runs the desktop app's commands above on
  `ubuntu-24.04` (adding `bunki-launcher` to the tarball, running
  `check-launcher.sh` and checking the deb holds no `bunki-launcher`),
  checks that `check-deb.sh` and `check-tar.sh` fail a package
  whose bunki can run as Node and `check-tar.sh` a tarball whose
  `bunki-launcher` is missing or not executable, then uploads the deb and
  the tarball as their own downloads kept 14 days, with their SHA-256 in
  the job summary. A pull request from a fork runs the checks and the tests but uploads nothing.
- `desktop-macos` downloads `ui-dist` and runs the macOS zips' and images'
  commands above on `macos-latest`, then checks that `check-zip.sh` fails a
  zip holding the other architecture's bunki-core, a bunki that can run
  as Node and a file that turns the sandbox off, and that `check-dmg.sh`
  fails an image with no `Applications` link, the other architecture's
  bunki-core and a file that turns the sandbox off, leaving it detached,
  runs the Homebrew cask checks, and uploads each zip and image as its
  own download kept 14 days, with their SHA-256 in the job summary. A pull
  request from a fork runs the checks but uploads nothing.
- `snapshot` runs the release configuration's commands above on Linux, with the
  workflow's read-only token, so a broken `.goreleaser.yaml` fails before a tag
  is pushed.

Keep the commands above and the CI steps the same; change both together.
