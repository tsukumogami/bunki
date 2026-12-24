# bunki

[![CI](https://github.com/tsukumogami/bunki/actions/workflows/ci.yml/badge.svg)](https://github.com/tsukumogami/bunki/actions/workflows/ci.yml)

A desktop app for starting agent tasks and following each one through, built on
[koto](https://github.com/tsukumogami/koto),
[shirabe](https://github.com/tsukumogami/shirabe) and
[niwa](https://github.com/tsukumogami/niwa).

## Status

There's no release yet. What exists is bunki-core, a small local server that shows
a page of the sessions niwa knows about, each marked Working, Your turn, Not
running or Unknown, and, for a selected session, its conversation: every prompt,
one line per burst of tool calls, and every message the agent writes, the
last one in each turn marked as its closing message. A long conversation opens
on its latest few dozen items, read from the end of the record, and "Earlier
messages" loads the ones before them. From the page you can start a session in one of niwa's
workspaces, as a plain request or as a shirabe skill, which bunki hands to
`niwa dispatch`, and send a message to a session, which it hands to `niwa retask`.
When the workspace you want doesn't exist yet, "Make a workspace" takes a name,
the repositories to clone and a folder, which starts out beside most of your
existing workspaces and follows the name until you change it. The form checks
the name, the repository lines and that the folder's parent exists before
anything runs, and bunki creates no directory itself. It hands them to `niwa workspace make`, and
shows niwa's steps and each repository's clone as niwa reports them; once it's
made, the new-session box comes back with the new workspace chosen. A repository
that didn't clone shows why, with Retry, which hands it to
`niwa workspace retry`; you can go on without it instead, and the workspace
shows as "Not finished" until every repository is cloned or you dismiss
bunki's record of it. bunki stops a make that runs past 60 minutes, or a
retry past 30, and says it couldn't read niwa's answer; a make bunki was
quitting during, or one it finds still running when it starts, shows as cut
off.
While a session is Working you choose between interrupting it and holding the
message until its turn ends, the default; a send that finds the session still
working is held too. bunki keeps one held message per session, survives its own
restart with it, delivers it once the turn ends, and gives the text back
whenever niwa refuses it or bunki can't tell whether niwa got it.
Every refusal reads as a sentence for niwa's reason word, with niwa's own
detail under it. Once niwa says a session can't take messages any more (it no
longer knows the session, or its harness entry, instance or conversation record is
gone), the page stops offering to send to it until bunki restarts. If the page
loses its connection to bunki, it says "Lost connection to bunki.", shows every
session as Unknown and starts or sends nothing until bunki answers again.
It reads niwa's session and workspace listings, the agent's own conversation
record, the harness's per-process status records and its list of installed
plugins, writes files only under its
data directory (and, when the make form's trust box is ticked, the
`[claude] trust_instances = true` line in the configuration of the workspace
it just made, so a session can start there), and runs no program but niwa and
koto. (The code that will start Claude Code itself is in
`core/internal/child`; nothing uses it yet.) koto runs in two shapes
only, both from a session's instance folder, to read the step its running
workflow is at and the steps it entered: `koto session list --steps
--execution-dir <folder>`, and, only when koto refuses `--steps` (as koto
v0.51.0 and older do) or answers with more than 1 MiB, `koto session list
--execution-dir <folder>`. It needs niwa v0.49.0 or
later; with an older niwa, or none on its `PATH`, the page says so and doesn't
offer to start a session. It needs koto v0.56.0 or later, the first koto
with `wait show` and `session mode get`; without koto, the
step line reads "The workflow step can't be read." The step history needs
koto v0.52.0 or later; with an older koto each run says "The step history
can't be read."

To build and run it from a clone, with Node 22 and the Go version in `go.mod`:

```bash
(cd ui && npm ci --ignore-scripts && npm run build)
go build -tags embedui -o bunki-core ./core/cmd/bunki-core
./bunki-core --data-dir ~/.bunki
```

`--data-dir` names the directory bunki keeps its own files in; it's created
owner-only if missing, and bunki refuses one that's a symlink, someone else's,
or readable by others. It holds a `lock` file, `held/`, one file per held
message, and `makes/`, the record of a workspace make while niwa runs it, kept
afterwards when the make didn't finish, until a retry clones every repository
or you dismiss it. A make or retry bunki ended before niwa answered shows as
not finished the next time bunki starts. It also holds `plugin/`, the
permission hook every task bunki starts carries, `hook-path`, the program
that hook runs, and, while bunki-core runs, the socket `hook.sock`. Once bunki
runs sessions itself, which it doesn't yet, it also holds `copy-id`, a random id
for this directory, and `sessions/`, one log per session of when it started,
stopped, resumed and ended and why, and when you sent it a message or
interrupted it, with its folder and its first message but no later message and
no setting in it, kept until the session has been removed and you dismiss it. A
task still running after you remove bunki asks for permission in its own
terminal again, since the hook finds nothing to run. bunki-core prints one
line, the address to open, on 127.0.0.1 (port 7471 unless you pass `--port`),
ending in a one-time start code after `#`. Opening it lets that browser use the
page; the page keeps the credential it gets for that start, so a reload or a
second tab keeps working. Restarting bunki-core prints a new link.

By default the page lists the sessions of every workspace niwa knows about. Pass
`--workspace-root <dir>` (repeat it for more than one) to show only those
workspaces. A niwa older than the session listing (`niwa sessions --json`)
can't list sessions itself; bunki-core then reads niwa's session records under each
`--workspace-root` directly, says so above the list, and shows nothing until you
name at least one root.

To see that fallback without a real niwa, put a fake one that has no session
listing first on `PATH`; `testdata/niwa/v0.45.0` holds what it prints and
`testdata/niwa/workspaces/` holds fixture workspace roots:

```bash
mkdir -p /tmp/fake-niwa
cp testdata/niwa/v0.45.0/* /tmp/fake-niwa/
go build -o /tmp/fake-niwa/niwa ./core/tools/fakeniwa
PATH=/tmp/fake-niwa ./bunki-core --data-dir /tmp/bunki-data --workspace-root "$PWD/testdata/niwa/workspaces/alpha"
```

bunki-core stops on Ctrl-C. With `--exit-with-stdin` it also stops when its
standard input closes, and a `niwa sessions --json` it's running at that moment
is stopped too. A session start or a message already handed to niwa gets 2
seconds to finish and is then stopped, so bunki-core is gone within 3 seconds
and leaves no niwa running; a message cut off that way shows up as returned,
with its text, the next time bunki-core starts. The desktop app starts it this way, holding the other end of a pipe, so
bunki-core never outlives the app even when the app is killed, with its data
directory in a `core` folder inside the app's own folder.

bunki doesn't own your sessions. A session you start from a terminal with
`niwa dispatch` shows in the window like one bunki started: its conversation,
its workflow step, its needs, and messages sent through `niwa retask`. Closing
the window or stopping bunki-core leaves every session running, and you can
keep driving it from a terminal with `niwa retask` or `claude attach`. There
are two known limits. The permission card covers only sessions bunki started,
because its permission hook rides on the tasks bunki launches, so a session
started elsewhere asks in its own terminal. And a Claude Code session started
without niwa isn't listed, since the list comes from niwa.
`TestEndToEndTerminalSession` checks bunki's side of this in CI, and
[docs/walks/WALK-terminal-sessions.md](docs/walks/WALK-terminal-sessions.md)
is the hand walk against a real session, with its record.

## Install

The desktop app runs on Ubuntu 24.04 desktop (x86-64) and on macOS 15 or later
(Apple Silicon or Intel). Each release on
[the releases page](https://github.com/tsukumogami/bunki/releases/) carries an
unsigned Ubuntu .deb (`bunki_<deb-version>_amd64.deb`, where a prerelease's
first `-` becomes `~`), a Linux tarball (`bunki-<version>-linux-x64.tar.gz`),
ad-hoc signed macOS zips and disk images
(`bunki-<version>-macos-<arm64|x64>.zip` and `.dmg`), bunki-core's archives,
`install.sh`, and one `checksums.txt` covering them all. Pick a route; each
procedure lists the prompts you'll see, how to upgrade, how to uninstall and
where bunki keeps its files:

- [tsuku](docs/install/tsuku.md): per user on Ubuntu and macOS, no sudo. On
  Ubuntu 24.04 it runs bunki without Chromium's sandbox; the procedure says
  why.
- [The .deb](docs/install/deb.md): on Ubuntu, with sudo, sandboxed.
- [The apt repository](docs/install/apt.md): the same .deb through apt, with
  updates.
- [Homebrew](docs/install/homebrew.md): on macOS,
  `brew install --cask tsukumogami/tap/bunki`.
- [The .dmg](docs/install/dmg.md): on macOS, drag to Applications.
- [The install script](docs/install/install-script.md): one command on
  either system.

The project's owner sets up the apt repository, the Homebrew tap and the
first release with [the owner checklist](docs/release/owner-setup.md).

The install script is `install.sh` from the latest release. On macOS 15 or
later (Apple Silicon or Intel) it installs the app for the current user without
sudo; on Ubuntu x86-64 it installs the release's .deb with `sudo apt-get`,
telling you first that it's about to ask for your password:

```bash
curl -fsSL https://github.com/tsukumogami/bunki/releases/latest/download/install.sh | bash
```

It checks the download against `checksums.txt`, never edits your shell
startup files, and tells you if niwa is missing or too old. To take it out,
run it with `--uninstall`, adding `--purge` to remove the app's data too:

```bash
curl -fsSL https://github.com/tsukumogami/bunki/releases/latest/download/install.sh | bash -s -- --uninstall
```

## Contributing

See the organization's
[contributing guide](https://github.com/tsukumogami/.github/blob/main/CONTRIBUTING.md).
Every pull request runs the checks in `.github/workflows/ci.yml`.

## License

[Apache License 2.0](LICENSE)
