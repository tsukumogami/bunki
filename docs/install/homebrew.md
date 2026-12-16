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

## Supported systems

macOS 15 (Sequoia) or later, on Apple Silicon or Intel, with
[Homebrew](https://brew.sh) installed.

## What bunki needs

bunki starts nothing until it finds each of these tools, at this version or
later. These are the minimums the app's `toolkit-minimums` file records:

| Tool | Minimum |
|------|---------|
| niwa | 0.49.0 |
| koto | 0.48.0 |
| shirabe | 0.66.0 |
| Claude Code (`claude`) | 2.1.183 |

If one is missing or older, bunki opens a page naming it and the version it
needs.

### The shirabe plugin for Claude Code

bunki's check looks for the `shirabe` program, but a session runs shirabe's
skills through shirabe's Claude Code plugin, and installing the program
doesn't add it. Without the plugin bunki still opens, but New session's
Run as list offers only "Plain request", and the Make a workspace form has no
"Let sessions here run shirabe's skills" box. Add the plugin once, in a
terminal:

```bash
claude plugin marketplace add "tsukumogami/shirabe" --scope user
claude plugin install shirabe@shirabe --scope user
```

The first command registers shirabe's plugin marketplace from GitHub. The
second installs the plugin for your user, which is the install bunki reads.
shirabe's own README installs it for one project with `--scope project`;
bunki's sessions start in many workspaces, so install it for your user
instead. If bunki is open, quit it and open it again: it reads the skills
when its window opens.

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

Open bunki from Launchpad (or double-click it in Applications). Because it
isn't notarized, macOS 15 shows these prompts, in this order:

1. **A dialog saying Apple could not verify bunki.** It reads
   "Apple could not verify "bunki" is free of malware that may harm your Mac or
   compromise your privacy." Click **Done**. Don't click **Move to Trash**.
2. **"Open Anyway" in System Settings.** Open Apple menu > System Settings >
   Privacy & Security and scroll down to **Security**. It says bunki was
   blocked. Click **Open Anyway**. The button stays there for about an hour
   after step 1; if it's gone, open bunki from Launchpad again and come back.
3. **Your password or Touch ID.** macOS asks you to confirm the change. Enter
   your login password or use Touch ID.
4. **The final "Open" confirmation.** A last dialog asks whether to open
   bunki. Click **Open**.

bunki then opens and shows your session list. macOS keeps it as an exception to
your security settings, so from then on it opens from Launchpad like any
other app.

These are macOS 15's prompts. Where macOS 26 names a button or a setting
differently, Apple's guide
[Open a Mac app from an unknown developer](https://support.apple.com/guide/mac-help/open-a-mac-app-from-an-unknown-developer-mh40616/mac),
with macOS 26 picked as the version, has its names.

bunki itself asks for no camera, microphone, notification or location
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
