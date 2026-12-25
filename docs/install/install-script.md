# Install bunki with the install script

This is the recommended route on Ubuntu and on macOS, and the one
[the README](../../README.md) gives.

Each bunki release carries `install.sh`, a script that downloads that
release's package for your system from
[bunki's releases](https://github.com/tsukumogami/bunki/releases/), checks it
against the release's `checksums.txt`, and installs it. It then installs or
updates the tools bunki works with, niwa, koto and shirabe, and adds the
shirabe plugin to Claude Code. The tools' own installers edit your shell
startup files; [What the script changes](#what-the-script-changes) lists them.
To install bunki alone, use [`--app-only`](#install-bunki-alone).

- On Ubuntu it installs the release's .deb through apt, with sudo, so bunki
  ends up exactly as [the .deb route](deb.md) leaves it: under `/opt/bunki`,
  in the app grid, running with Chromium's sandbox.
- On macOS it installs `bunki.app` into `~/Applications` for your user
  alone, with no sudo.

## What the script changes

Besides bunki itself, a run of the script can change these in your home
folder:

| Path | What changes it |
|------|-----------------|
| `~/.niwa` | niwa's installer, which puts `niwa` in `~/.niwa/bin` |
| `~/.koto` | koto's installer, which puts `koto` in `~/.koto/bin` |
| `~/.shirabe` | shirabe's installer, which puts `shirabe` in `~/.shirabe/bin` |
| `~/.zshenv` | each tool's installer, when your shell is zsh |
| `~/.bashrc` | each tool's installer, when your shell is bash and the file exists |
| `~/.bash_profile` | each tool's installer, when your shell is bash; created when neither it nor `~/.profile` exists |
| `~/.profile` | each tool's installer, when your shell is bash, the file exists and `~/.bash_profile` doesn't |
| `~/.claude` | Claude Code, when the script has it add the shirabe plugin (the folder `CLAUDE_CONFIG_DIR` names, when you've set it) |
| `~/.claude.json` | Claude Code, which keeps its own state there and may write it whenever it runs |

In a startup file each installer adds one line, under a comment with the
tool's name, that reads the tool's `env` file, so a new terminal finds the
tool. It adds the line once, however often you run the script. With any other
shell no startup file changes, and the installer prints the line to add
yourself. bunki finds the tools either way.

The tools' install scripts are the ones each project publishes on its main
branch, downloaded over HTTPS. They're neither pinned to a commit nor checked
against a published checksum, so you get whatever that branch holds at the
time. Only bunki's own package is checked against a checksum. A tool that's
already new enough is left as it is, and its script isn't downloaded.

## Supported systems

- Ubuntu 24.04 desktop on x86-64, with apt.
- macOS 15 (Sequoia) or later, on Apple Silicon or Intel.

On any other system the script stops before it downloads anything, with a
message naming the systems it supports: Linux on another architecture, Linux
without `apt-get`, a `sudo` that fails, or macOS before 15.

## What bunki needs

bunki starts nothing until it finds each of these tools, at this version or
later. These are the minimums the app's `toolkit-minimums` file records:

| Tool | Minimum |
|------|---------|
| niwa | 0.71.0 |
| koto | 0.56.0 |
| shirabe | 0.66.0 |
| Claude Code (`claude`) | 2.1.183 |

The script installs or updates niwa, koto, shirabe and the shirabe plugin for
you. It doesn't install Claude Code: when it finds no `claude`, it installs
the rest and says the plugin is still to do. bunki itself names any tool
that's missing or older when it opens.

### Installing the tools

You need this only for a tool the script says failed, or after `--app-only`.
niwa, koto and shirabe each have an installer that also updates them. Run the
ones you need in a terminal:

```bash
curl -fsSL https://raw.githubusercontent.com/tsukumogami/niwa/main/install.sh | sh
curl -fsSL https://raw.githubusercontent.com/tsukumogami/koto/main/install.sh | bash
curl -fsSL https://raw.githubusercontent.com/tsukumogami/shirabe/main/install.sh | bash
```

They install into `~/.niwa/bin`, `~/.koto/bin` and `~/.shirabe/bin`, which
bunki searches whether or not your shell does. For Claude Code, follow
[its setup page](https://docs.anthropic.com/en/docs/claude-code/setup). If
bunki is showing its tool-check page, press **Check again** once they're in;
there's no need to restart it.

### The shirabe plugin for Claude Code

A session runs shirabe's skills through shirabe's Claude Code plugin, and
installing the `shirabe` program doesn't add it. bunki's check looks for the
plugin too: without it, bunki shows its tool-check page, which names the
plugin and gives the two commands below, and starts nothing. The script runs
both commands for you when it finds `claude`. To add the plugin yourself, run
them once, in a terminal:

```bash
claude plugin marketplace add "tsukumogami/shirabe" --scope user
claude plugin install shirabe@shirabe --scope user
```

The first command registers shirabe's plugin marketplace from GitHub. The
second installs the plugin for your user, which is the install bunki reads.
shirabe's own README installs it for one project with `--scope project`;
bunki's sessions start in many workspaces, so install it for your user
instead. Then open bunki, or press **Check again** if its tool-check page is
open.

## Install

The one-line command fetches the script from the latest release and runs it:

```bash
curl -fsSL https://github.com/tsukumogami/bunki/releases/latest/download/install.sh | bash
```

To read the script before it runs, download it first, read it, then run it:

```bash
curl -fsSLO https://github.com/tsukumogami/bunki/releases/latest/download/install.sh
less install.sh
bash install.sh
```

To install a particular release rather than the latest, set `BUNKI_VERSION`
to its version, for example `BUNKI_VERSION=0.1.0 bash install.sh`.

### Install bunki alone

With `--app-only` the script installs bunki and stops there. It downloads no
tool's installer, never runs `claude`, and changes no shell startup file:

```bash
curl -fsSL https://github.com/tsukumogami/bunki/releases/latest/download/install.sh | bash -s -- --app-only
```

bunki still needs the tools and the plugin before it starts anything, so
install them as [What bunki needs](#what-bunki-needs) says.

### What you'll see on Ubuntu

In this order:

1. **The line announcing the password prompt.** Before any download, the
   script prints
   `bunki: about to ask for an administrator password (sudo) to install the .deb with apt-get.`
2. **Your password.** `sudo` asks for it (`[sudo] password for <you>:`). Type
   it and press Enter; nothing shows as you type. If sudo fails, the script
   stops there and downloads nothing. The script then downloads and checks
   the package, which can take a while; if it takes longer than sudo
   remembers your password, sudo asks again when the install starts.
3. **apt's confirmation.** The script runs
   `sudo apt-get install -y ./bunki_<deb-version>_amd64.deb`, and the `-y`
   answers apt's `Do you want to continue? [Y/n]` for you: apt lists bunki
   and any libraries it adds, and goes on without stopping. At the end it may
   print a line starting `N: Download is performed unsandboxed as root`;
   it's harmless, and the package is installed.

The script runs nothing else as root: sudo runs `apt-get` alone, to install
the package and, with `--uninstall`, to remove it. Once the package is in, the
script has sudo forget your password (`sudo -k`), before it downloads any
tool's installer.

If an earlier version of the script installed bunki for your user under
`~/.local/share` (inside `$XDG_DATA_HOME` when you've set it), the script
removes that copy once the .deb is installed: the version folders and the
`current` link under `~/.local/share/bunki`, the launcher entry
`~/.local/share/applications/bunki.desktop` and the icon
`~/.local/share/icons/hicolor/512x512/apps/bunki.png`. It prints
`bunki: removed <path>` for each one. Your data in `~/.config/bunki` stays.
If apt can't install the package, the old copy is left untouched.

The tools come next, as [The tools and the plugin](#the-tools-and-the-plugin)
shows. Then open bunki from the app grid (Show Apps, then search for `bunki`).

### What you'll see on macOS

Nothing asks you anything. The script prints what it downloads and checks,
then
`bunki: installed bunki from bunki-<version>-macos-<arch>.zip in /Users/<you>/Applications/bunki.app. Open it from Apps (Launchpad before macOS 26) or from Applications in your home folder.`
The script downloads the zip itself rather than through a browser, so macOS
doesn't hold the app back for confirmation, and the script checks the app's
signature before installing it.

The tools come next, as below. Then open bunki from Apps on macOS 26 and
later, or from Launchpad on macOS 15.

### The tools and the plugin

The script looks for niwa, koto and shirabe in the folders bunki searches,
runs the installer of each one that's missing or too old, and then adds the
shirabe plugin. Each installer prints its own progress, and may tell you to
restart your shell or run a line so your terminal finds the tool. bunki finds
it without that. The run ends with one
line for each item, so a home with none of them ends like this:

```text
bunki: app       installed  0.3.0
bunki: niwa      installed  0.58.0
bunki: koto      installed  0.60.0
bunki: shirabe   installed  0.75.0
bunki: plugin    installed
bunki: next: open bunki from your applications (README, "Start your first task")
```

The second word is what happened:

- `installed`: it wasn't in any folder bunki searches, and now it is.
- `updated`: it was older than bunki needs, and now it isn't.
- `skipped`: it was already new enough, and nothing changed. A tool's line
  gives the version and where it is. The plugin is skipped when Claude Code
  already has it, and its line gives neither.
- `failed`: bunki still wouldn't accept it. The line gives the command to run
  by hand after `run:`, and a line above the list says what went wrong.

A failure doesn't stop the items after it, and bunki stays installed. The
script exits with status 1 when anything failed. When it says bunki still
finds an older copy first, update or remove the copy it names: that one comes
earlier in the folders bunki searches.

## Upgrade

Run the one-line command again. It installs the latest release over the one
you have, and updates a tool only when that release needs a newer one.

## Uninstall

Run the one-line command with `--uninstall`:

```bash
curl -fsSL https://github.com/tsukumogami/bunki/releases/latest/download/install.sh | bash -s -- --uninstall
```

On Ubuntu it prints
`bunki: about to ask for an administrator password (sudo) to remove bunki with apt-get.`,
sudo asks for your password, and it runs `sudo apt-get remove -y bunki`. It
also removes an earlier per-user copy if one is left. On macOS it removes
`~/Applications/bunki.app`. niwa, koto, shirabe, the shirabe plugin and the
lines in your startup files stay on both, and the script says so.
`--app-only` can't be combined with `--uninstall`.

`--uninstall` keeps bunki's data and says where it is. Add `--purge` to
remove that too (`--purge` works only with `--uninstall`). Run after a plain
`--uninstall`, it says bunki isn't installed and then removes the data that's
left:

```bash
curl -fsSL https://github.com/tsukumogami/bunki/releases/latest/download/install.sh | bash -s -- --uninstall --purge
```

## Where bunki keeps its files

These are the folders `--uninstall --purge` removes:

- Ubuntu: `~/.config/bunki` (inside `$XDG_CONFIG_HOME` when you've set it).
- macOS: `~/Library/Application Support/bunki`, `~/Library/Logs/bunki`, and
  the two files macOS keeps for the app,
  `~/Library/Preferences/dev.tsukumogami.bunki.plist` and
  `~/Library/Saved Application State/dev.tsukumogami.bunki.savedState`.
