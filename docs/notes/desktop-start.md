# The desktop app's checks and start

Read this before changing the toolkit, setup or GitHub checks, how the app starts bunki-core, or the tool-check and core-stopped pages. The page these notes start from is the one bunki-core serves, described in [core-sessions.md](core-sessions.md).

`ui/` is that page, written in TypeScript and React and
bundled with esbuild; bunki-core embeds the built page when built with the
`embedui` tag. `desktop/` is the Electron app that packages both. Before anything else, its
main process finds the toolkit (niwa, koto, shirabe and Claude Code) with
`desktop/src/main/toolkit.ts`: it reads the login shell's environment (bash,
zsh or sh only, killed after 5 seconds), builds PATH from it plus a fixed list
of install folders, and checks each tool's version against bunki's minimum.
It also checks for the shirabe plugin for Claude Code (`checkPlugin`), which
the shirabe program doesn't install: it reads the installed-plugins record
under the built environment's `CLAUDE_CONFIG_DIR`, or `~/.claude`, as
bunki-core does, and the plugin is there when some `shirabe@<marketplace>`
key has an entry with an absolute `installPath`, the entries
`core/internal/skills` chooses from; no record or none such is missing, and
a record it can't read or parse, or past 4 MiB, is unreadable.
That module doesn't import `electron`, so its tests run under plain Node. With
every tool and the plugin in order the app starts bunki-core from its resources with that
environment, `--data-dir` set to the `core` folder inside the app's own
folder (`app.getPath('userData')`), `--exit-with-stdin` and `--setup-on-stdin`,
holding the other end of that pipe so bunki-core never outlives the app (on Linux, Node's spawn
also hands bunki-core every descriptor Electron opened without close-on-exec,
so bunki-core's first act is to mark each descriptor above 2 close-on-exec,
`niwarun.KeepInheritedFromChildren`, and no niwa or koto it starts, the
observer niwa leaves running among them, holds the window's files or its
DevTools socket), and shows the page in
sandboxed windows, one per workspace, all on that one bunki-core. The first
window loads the exact link bunki-core prints, so the start code in its
fragment reaches the page; each window's workspace is the page's
`?workspace=<root>` query (`desktop/src/shared/windows.ts`, `ui/src/windowWorkspace.ts`).
On that same pipe the app writes the setup lines: one JSON document per line
(`bunki-setup/1`, built by `toSetupLine` in `desktop/src/shared/toolcheck.ts`)
saying what the app's setup check (`desktop/src/main/setup.ts`) found failing.
That check is the toolkit check and, when Claude Code passed, `claude auth
status` run with a session's environment and read by its exit status alone (0
signed in, 1 not, anything else or no answer in five seconds unknown). That
environment is `sessionEnv` in `setup.ts`, the names `niwarun.Env` keeps for
every niwa run (`PATH`, `HOME`, `USER`, `LOGNAME`, `TMPDIR`, `LANG`, the `LC_`
and `XDG_` variables, `CLAUDE_CONFIG_DIR`): change the two together. A line
names each failing item by one of six ids, `niwa`, `koto`, `shirabe`, `claude`,
`plugin` and `claude-sign-in`, in constant words only. bunki-core starts only
once the tools and the plugin pass, so the first line can hold only the
sign-in; a later check, which never stops a running bunki-core, can send any.
bunki-core reads the lines in `core/cmd/bunki-core/main.go`, drops any outside
the limits in `core/internal/api/setup.go`, waits up to five seconds for the
first before printing its link, carries the items as `setup` on `GET
/api/workspaces` and refuses `POST /api/tasks` with `setup-incomplete` while
one is `failing`; the page draws them in a band (`ui/src/SetupBand.tsx`) and
withholds the new-session control and form while one is failing. The sign-in
is never sent as failing: a signed-in person was once reported as signed out,
the cause hasn't been measured (a sign-in the command couldn't read is the
likely one), so a signed-out answer and one that couldn't be told are both
`unknown`, a notice worded as doubt that leaves New session and Make a
workspace in place and refuses no start. In the app
the band has a "Check again" button (none in a page without the bridge),
which reads "Checking..." until the page has the new answer and then says
beside it when the check was over and whether the answer is the same:
`recheck` has main run the check and write the new line, and the page then
reads `GET /api/workspaces` again, whose `setup` bunki-core reads last, after
niwa answers. The form stays mounted, so what was typed is there when the
last failing item clears. A window opened later than the first asks for one
check as its page opens (`checkOnOpen` in `ui/src/Start.tsx`). A bunki-core
keeps the search path it started with, so a tool that moved to a folder that
didn't exist then needs the app restarted.

## The GitHub check

Beside that check is the GitHub one, which isn't part of the setup and which
bunki-core knows nothing of. When a person picks a kind with
`opensPullRequest`, and again when they press Start on one, the form
(`ui/src/NewTask.tsx`) asks the app through `githubSignIn`, and main runs
`checkGithub` (`desktop/src/main/setup.ts`): `gh auth status --hostname
github.com --no-refresh`, without a shell, `gh` looked for on the PATH of the
latest setup check, and once more without `--no-refresh` when gh refuses that
flag. The answer is one word, by exit status alone: `gh-missing`, `signed-in`
(0), `not-signed-in` (1) or `unknown` (anything else, or no answer in five
seconds over both runs, when gh's process group is killed). gh gets PATH,
HOME, USER, LOGNAME, TMPDIR, LANG and the `LC_` and `XDG_` variables only
(`sessionEnv`'s names without `CLAUDE_CONFIG_DIR`), so a token in the app's
environment never makes it pass; its output is discarded, its error text read
up to 4 KiB for the refused flag and dropped. A `Rechecker` of its own shares
one run as the setup check's does. The notice (`ui/src/GithubNotice.tsx`)
gives the command to copy and only advises: with the notice for the same case
already showing, Start posts; a case that wasn't showing shows first, and the
next press starts. An unlisted kind, or a page without the bridge, asks
nothing. `ui/test/github.test.tsx` covers the form.

## The tool-check page, when a tool or the plugin is missing, and when bunki-core stops

Otherwise it shows its bundled tool-check page,
`desktop/src/pages/tool-check`, naming the failing tools, and starts nothing;
a missing or unreadable plugin there gets a note with the install guides'
two user-scope `claude plugin` commands and "Then press Check again." Under
the table each failing tool has its fix as text to copy: niwa's, koto's and
shirabe's own install command (`INSTALL_COMMANDS` in
`desktop/src/shared/toolcheck.ts`, the text `docs/install/` gives, which
`npm test` compares) or Claude Code's install page, and a signed-out or
undetermined sign-in shows too, though it never opens the page by itself
(`needsToolCheck`). The page's "Check again" runs the check anew through a
preload of its own (`desktop/src/preload/setup.ts`, built to
`dist/setup-preload.js`, whose `window.bunki` is `recheck` alone): while
something still fails the page is redrawn from the new report, and once
nothing does the app starts bunki-core, opens its windows and closes this one.
Every check goes through one `Rechecker` (`desktop/src/main/setup.ts`), the
one at launch included: calls made while a check runs share it, and one within
2 seconds of its finish (`RECHECK_REUSE_MS`) gets its result and starts
nothing. Both "Check again" handlers in `main.ts` answer only the window's
top frame at the page main loaded (`asksFromPage`) and take no argument.
`desktop/src/main/core.ts` watches bunki-core: when it can't start, prints
nothing within 25 seconds (longer than its niwa version probe and its
`niwa workspace list`, 10 seconds each, which can run back to back before it
prints), finds port 7471 taken, or exits while its page
shows, the window shows the other bundled page, `desktop/src/pages/core-stopped`,
with its exit status and last error line, and nothing else starts. A quit
during a make or a retry shows that page too, saying it waits for niwa
([desktop-windows.md](desktop-windows.md)). Only one
copy of the app runs: the single-instance lock is taken before the toolkit
check, and a second launch brings the focused window, else the first,
forward and exits. With no window open while a quit waits for niwa, it opens
the page that says so. Each
page's words come from a pure function in `desktop/src/shared/` that `npm test`
covers.
