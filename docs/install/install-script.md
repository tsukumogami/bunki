# Install bunki with the install script

Each bunki release carries `install.sh`, a script that downloads that
release's package for your system from
[bunki's releases](https://github.com/tsukumogami/bunki/releases/), checks it
against the release's `checksums.txt`, and installs it. It never edits your
shell startup files.

- On Ubuntu it installs the release's .deb through apt, with sudo, so bunki
  ends up exactly as [the .deb route](deb.md) leaves it: under `/opt/bunki`,
  in the app grid, running with Chromium's sandbox.
- On macOS it installs `bunki.app` into `~/Applications` for your user
  alone, with no sudo.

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
| niwa | 0.49.0 |
| koto | 0.56.0 |
| shirabe | 0.66.0 |
| Claude Code (`claude`) | 2.1.183 |

At the end of an install the script looks for niwa the way bunki does and
says whether it's missing or too old; the install stands either way. bunki
itself names any tool that's missing or older when it opens.

### Installing the tools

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
plugin and gives the two commands below, and starts nothing. Add the plugin
once, in a terminal:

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
the package and, with `--uninstall`, to remove it.

If an earlier version of the script installed bunki for your user under
`~/.local/share` (inside `$XDG_DATA_HOME` when you've set it), the script
removes that copy once the .deb is installed: the version folders and the
`current` link under `~/.local/share/bunki`, the launcher entry
`~/.local/share/applications/bunki.desktop` and the icon
`~/.local/share/icons/hicolor/512x512/apps/bunki.png`. It prints
`bunki: removed <path>` for each one. Your data in `~/.config/bunki` stays.
If apt can't install the package, the old copy is left untouched.

Then open bunki from the app grid (Show Apps, then search for `bunki`).

### What you'll see on macOS

Nothing asks you anything. The script prints what it downloads and checks,
then
`bunki: installed bunki from bunki-<version>-macos-<arch>.zip in /Users/<you>/Applications/bunki.app. Open it from Apps (Launchpad before macOS 26) or from Applications in your home folder.`
The script downloads the zip itself rather than through a browser, so macOS
doesn't hold the app back for confirmation, and the script checks the app's
signature before installing it.

Open bunki from Apps on macOS 26 and later, or from Launchpad on macOS 15.

## Upgrade

Run the one-line command again. It installs the latest release over the one
you have.

## Uninstall

Run the one-line command with `--uninstall`:

```bash
curl -fsSL https://github.com/tsukumogami/bunki/releases/latest/download/install.sh | bash -s -- --uninstall
```

On Ubuntu it prints
`bunki: about to ask for an administrator password (sudo) to remove bunki with apt-get.`,
sudo asks for your password, and it runs `sudo apt-get remove -y bunki`. It
also removes an earlier per-user copy if one is left. On macOS it removes
`~/Applications/bunki.app`.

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
