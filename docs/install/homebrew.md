# Install bunki with Homebrew

bunki's Homebrew cask installs the app from the zip each
[bunki release](https://github.com/tsukumogami/bunki/releases/) carries, the
one for your Mac's architecture, and checks it against the SHA-256 the cask
holds, which the release workflow copies from the release's `checksums.txt`.
The cask lives in the tap `tsukumogami/tap`, the repository
`tsukumogami/homebrew-tap`.

The route only goes live once the project's owner has made that tap and
switched publishing on (the `HOMEBREW_PUBLISH` setting in the release
workflow). Until then `brew install` finds no cask: use
[the .dmg](dmg.md) or [the install script](install-script.md) instead.
Prereleases never reach the tap.

The app is ad-hoc signed, not notarized: it carries no Apple developer
certificate. The cask leaves Homebrew's download quarantine on it, so macOS
asks you to confirm it once, the first time you open it, as it does for the
.dmg.

The recommended route is [the install script](install-script.md), which also
installs niwa, koto, shirabe and the shirabe plugin. This one installs bunki
alone.

## Supported systems

macOS 15 (Sequoia) or later, on Apple Silicon or Intel, with
[Homebrew](https://brew.sh) installed.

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

## Install

In Terminal:

```bash
brew install --cask tsukumogami/tap/bunki
```

The fully qualified name, `tsukumogami/tap/bunki`, taps the repository and
installs the cask in one step. Since Homebrew 6.0 it also trusts that one
cask from this tap, which isn't one of Homebrew's own, so you aren't asked
to trust anything else. Homebrew puts `bunki.app` in `/Applications`.

If you'd rather tap first and install by the short name, Homebrew 6.0 or
later needs you to trust the cask itself before the short name works:

```bash
brew tap tsukumogami/tap
brew trust --cask tsukumogami/tap/bunki
brew install --cask bunki
```

Trust the one cask, not the whole tap.

## Open bunki the first time

Open bunki from Launchpad on macOS 15, or from Apps on macOS 26 and later,
which replaced Launchpad. You can also double-click it in Applications.
Because it isn't notarized, macOS asks you to confirm it once, and the
prompts differ between versions.

On macOS 15, in this order:

1. **A dialog saying Apple could not verify bunki.** It reads
   "Apple could not verify "bunki" is free of malware that may harm your Mac or
   compromise your privacy." Click **Done**. Don't click **Move to Trash**.
2. **"Open Anyway" in System Settings.** Open Apple menu > System Settings >
   Privacy & Security and scroll down to **Security**. It says bunki was
   blocked. Click **Open Anyway**. The button stays there for about an hour
   after step 1; if it's gone, open bunki again and come back.
3. **Your password or Touch ID.** macOS asks you to confirm the change. Enter
   your login password or use Touch ID.
4. **The final "Open" confirmation.** A last dialog asks whether to open
   bunki. Click **Open**.

On macOS 27, as seen on an Apple Silicon Mac, in this order (macOS 26 hasn't
been checked, but Apple's guide
[Open a Mac app from an unknown developer](https://support.apple.com/guide/mac-help/open-a-mac-app-from-an-unknown-developer-mh40616/mac),
with macOS 26 picked as the version, has its names):

1. **"bunki" Not Opened.** The dialog reads "Apple could not verify "bunki" is
   free of malware that may harm your Mac or compromise your privacy." Click
   **Done**. Don't click **Move to Trash**.
2. **"Open Anyway" in System Settings.** Open Apple menu > System Settings >
   Privacy & Security and scroll down to **Security**. It says
   `"bunki" was blocked to protect your Mac.` Click **Open Anyway**.
3. **Open "bunki"?** A dialog says Apple is not able to verify that bunki is
   free from malware. Click **Open Anyway**. Don't click **Move to Trash**.
4. **An administrator's name and password.** The dialog reads "You are
   attempting to open an app that may cause harm to your Mac or compromise
   your privacy" and asks for a name and password to continue with Privacy &
   Security. Enter them and click **OK**. Touch ID may be offered instead
   when it's set up.

bunki then opens. macOS keeps it as an exception to your security settings, so
from then on it opens like any other app, with no prompt.

The first time, bunki's window asks "Which workspace should this window show?".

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

The first time the list shows, macOS asks whether bunki may show notifications.
bunki uses them to tell you when a session stops on a question. You can change
your answer in System Settings. bunki asks for no camera, microphone or location
permission.

## Upgrade

```bash
brew upgrade --cask bunki
```

A new version is a new download, so the first open after an upgrade may show
the prompts above again.

## Uninstall

1. Quit bunki (bunki > Quit bunki).
2. Remove it:

   ```bash
   brew uninstall --cask bunki
   ```

## Where bunki keeps its files

`brew uninstall` leaves bunki's own data in place:

- `~/Library/Application Support/bunki`
- `~/Library/Logs/bunki`
- `~/Library/Preferences/dev.tsukumogami.bunki.plist`, which macOS keeps for
  the app
- `~/Library/Saved Application State/dev.tsukumogami.bunki.savedState`, also
  macOS's

`brew uninstall --zap --cask bunki` removes the app and all four. To delete
them by hand instead:

```bash
rm -rf ~/Library/Application\ Support/bunki ~/Library/Logs/bunki \
  ~/Library/Preferences/dev.tsukumogami.bunki.plist \
  ~/Library/Saved\ Application\ State/dev.tsukumogami.bunki.savedState
```
