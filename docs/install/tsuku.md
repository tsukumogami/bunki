# Install bunki with tsuku

[tsuku](https://tsuku.dev) installs bunki for your user alone, with no sudo
and nothing written outside your home folder and the system's temporary
folder. It reads bunki's recipe, `.tsuku-recipes/bunki.toml`, from this
repository's main branch and downloads the files of the latest release from
[bunki's releases](https://github.com/tsukumogami/bunki/releases/), checking
each against the release's `checksums.txt` before it installs anything.

On Ubuntu this is the one route that runs bunki without Chromium's sandbox;
[The sandbox exception on Ubuntu](#the-sandbox-exception-on-ubuntu) below says
when and why. If you want the sandbox, install
[the .deb](deb.md) instead.

The recommended route is [the install script](install-script.md), which also
installs niwa, koto, shirabe and the shirabe plugin. This one installs bunki
alone.

## Supported systems

- Ubuntu 24.04 desktop on x86-64.
- macOS 15 (Sequoia) or later, on Apple Silicon or Intel.

## What bunki needs

bunki starts nothing until it finds each of these tools, at this version or
later. These are the minimums the app's `toolkit-minimums` file records:

| Tool | Minimum |
|------|---------|
| niwa | 0.71.0 |
| koto | 0.56.0 |
| shirabe | 0.66.0 |
| Claude Code (`claude`) | 2.1.183 |

If one is missing or older, bunki opens a page naming it and the version it
needs.

### Installing the tools

This route installs bunki alone, so the tools and the plugin are yours to
install. niwa, koto and shirabe each have an installer that also updates them.
Run the ones you need in a terminal:

```bash
curl -fsSL https://raw.githubusercontent.com/tsukumogami/niwa/main/install.sh | sh
curl -fsSL https://raw.githubusercontent.com/tsukumogami/koto/main/install.sh | bash
curl -fsSL https://raw.githubusercontent.com/tsukumogami/shirabe/main/install.sh | bash
```

They install into `~/.niwa/bin`, `~/.koto/bin` and `~/.shirabe/bin`, which
bunki searches whether or not your shell does. Each installer also adds a line
to your shell startup files;
[the install script's guide](install-script.md#what-the-script-changes) lists
which ones. For Claude Code, follow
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

## The tsuku this route needs

The route needs tsuku v0.16.0 or later. That's the release that carries what
bunki's recipe uses:

- the launcher entry on Linux, the `desktop_entry` action
  ([tsukumogami/tsuku#2857](https://github.com/tsukumogami/tsuku/pull/2857)),
  with `StartupWMClass` so the dock groups bunki's window under its entry
  ([#2858](https://github.com/tsukumogami/tsuku/pull/2858));
- the recipe notice, which prints the sandbox notice at the end of an install
  ([#2859](https://github.com/tsukumogami/tsuku/pull/2859));
- `checksum_asset` on `app_bundle`, which checks the macOS zip against the
  release's `checksums.txt`
  ([#2860](https://github.com/tsukumogami/tsuku/pull/2860), answering
  [#2856](https://github.com/tsukumogami/tsuku/issues/2856)).

An older tsuku can't read the recipe. Check yours:

```bash
tsuku --version
```

If it prints a version below 0.16.0, update tsuku itself, then check again:

```bash
tsuku self-update
```

If you don't have tsuku yet, [tsuku.dev](https://tsuku.dev) shows how to
install it.

## Install

```bash
tsuku install tsukumogami/bunki
```

You'll see one question, and only the first time you install anything from
this repository:

1. **tsuku's question about an unregistered source.** tsuku asks
   `Install from unregistered source "tsukumogami/bunki"? (y/N)`. Type `y`
   and press Enter. tsuku then registers the source and doesn't ask again.
   To skip the question, run `tsuku install -y tsukumogami/bunki`.

The system asks nothing: there's no password, no sudo and no confirmation.

On Ubuntu, tsuku installs the release's `bunki-<version>-linux-x64.tar.gz`
under `~/.tsuku/tools/` and writes a launcher entry,
`~/.local/share/applications/tsuku-bunki.desktop`, with bunki's icon beside
it under `~/.local/share/icons/` (inside `$XDG_DATA_HOME` when you've set
it). The entry runs `bunki-launcher`, which starts bunki. The last thing the
install prints is bunki's notice:

```text
Notice from bunki:
bunki installed with tsuku runs without Chromium's sandbox on Ubuntu 24.04 and later, because the system restricts unprivileged user namespaces.
The .deb keeps the sandbox: https://github.com/tsukumogami/bunki/blob/main/docs/install/deb.md
Why: https://github.com/tsukumogami/bunki/blob/main/docs/install/tsuku.md#the-sandbox-exception-on-ubuntu
```

On macOS, tsuku installs the release's zip for your Mac's architecture,
`bunki-<version>-macos-arm64.zip` or `bunki-<version>-macos-x64.zip`, under
`~/.tsuku/apps/`, and links it into `~/Applications` as `bunki.app`. It
prints no notice there. tsuku doesn't mark the app as downloaded from the
internet, so macOS opens it without the Gatekeeper prompts the .dmg and
Homebrew routes show.

## Open bunki

On Ubuntu, open bunki from the app grid (Show Apps, then search for
`bunki`).

On macOS, open Finder, choose Go > Home, open Applications and double-click
bunki. Launchpad and Spotlight don't list an app tsuku links into
`~/Applications` yet: they will once
[tsukumogami/tsuku#2737](https://github.com/tsukumogami/tsuku/issues/2737),
which is still open, ships and tsuku puts a real copy of the app there.

A bunki window opens and asks "Which workspace should this window show?".

- If niwa already has workspaces, each one is a button. Press the one you want.
- On a computer where niwa has none yet, the window says
  "niwa lists no workspaces yet." The install worked; there's just nothing to
  list. Press **Make a workspace**. The README's
  [Start your first task](../../README.md#start-your-first-task) goes through
  the form that opens.

If the window says "Claude Code may not be signed in.", you can carry on: the
check behind it can be wrong, and it takes nothing away. If a session doesn't
start, or says it isn't signed in, run `claude auth login` in a terminal, then
press **Check again**.

Once you've chosen a workspace, the window shows its session list. Starting the
first session in a workspace you've just made opens a window on that workspace,
with the session listed.

## The sandbox exception on Ubuntu

bunki installed with tsuku runs without Chromium's sandbox on Ubuntu 24.04 and later, because the system restricts unprivileged user namespaces.

The cause is Ubuntu's restriction on unprivileged user namespaces, the
setting `kernel.apparmor_restrict_unprivileged_userns`, which is on by
default from 24.04. Chromium's sandbox needs those namespaces. A program is
let through only by an AppArmor profile, and only root can install one, so a
per-user install like tsuku's has none, and bunki couldn't start at all with
the sandbox on.

The decision is made at every launch, not at install. `bunki-launcher` reads
`/proc/sys/kernel/apparmor_restrict_unprivileged_userns`: when it holds `1`,
it starts bunki with `--no-sandbox`; when it holds anything else or can't be
read, it starts bunki with the sandbox. To see which applies on your system:

```bash
sysctl kernel.apparmor_restrict_unprivileged_userns
```

The .deb route keeps the sandbox: it installs bunki under `/opt/bunki` with
an AppArmor profile, and bunki runs sandboxed whether the restriction is on
or off. To switch, remove the tsuku copy (below) and follow
[Install bunki from the .deb](deb.md). The install script on Ubuntu installs
the same .deb.

Without the sandbox, bunki's window still loads only bunki's own page, served
by bunki-core on 127.0.0.1, which limits what it's exposed to; it's still
weaker than the other routes. On macOS, tsuku's copy runs with the sandbox,
like every other route.

## Upgrade

```bash
tsuku update bunki
```

## Uninstall

1. Close bunki's window (on macOS, quit bunki).
2. Remove it:

   ```bash
   tsuku remove bunki
   ```

   This also removes the launcher entry and, on Linux, the icon; on macOS it
   removes the link in `~/Applications`.

## Where bunki keeps its files

`tsuku remove` leaves bunki's own data in place. Delete these folders if you
want nothing from bunki left:

- Ubuntu: `~/.config/bunki` (inside `$XDG_CONFIG_HOME` when you've set it).
- macOS: `~/Library/Application Support/bunki` and `~/Library/Logs/bunki`,
  and the two files macOS keeps for the app,
  `~/Library/Preferences/dev.tsukumogami.bunki.plist` and
  `~/Library/Saved Application State/dev.tsukumogami.bunki.savedState`.
