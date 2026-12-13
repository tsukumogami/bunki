# Install bunki on macOS

These steps install a bunki zip built by CI on macOS 15 (Sequoia) or later.
The app in it isn't notarized: it's ad-hoc signed, with no Apple developer
certificate, so macOS asks you to confirm it once before it opens. Every prompt
you'll see is listed below, in the order it appears.

## Before you start

- **A GitHub account.** CI builds are downloads on a run's page, and GitHub
  only offers them to a signed-in account that can read this repository.
- **14 days.** Each run keeps its files for 14 days, then GitHub deletes them.
  Take the newest green run you can find.
- **The toolkit.** bunki starts nothing until it finds each of these, at this
  version or later:

  | Tool | Minimum |
  |------|---------|
  | niwa | 0.49.0 |
  | koto | 0.48.0 |
  | shirabe | 0.66.0 |
  | Claude Code (`claude`) | 2.1.183 |

  If one is missing or older, bunki opens a page naming it and what it needs.
- **Safari keeps the zip.** Safari unpacks a downloaded zip and deletes it
  unless Safari > Settings > General > "Open 'safe' files after downloading"
  is off. Turn it off before you download, so step 2 has a file to check.
  Other browsers keep the zip as it is.

## 1. Download the zip

1. Sign in to GitHub and open the repository's
   [CI runs](https://github.com/tsukumogami/bunki/actions/workflows/ci.yml).
   Pick a green run, either a push to `main` or a pull request.
2. On the run's summary page, under **Artifacts**, download the zip for your
   Mac. Apple menu > About This Mac shows which one you have:

   | Mac | Zip |
   |-----|-----|
   | Apple Silicon (chip: Apple M1 or later) | `bunki-<commit>-macos-arm64.zip` |
   | Intel (processor: Intel) | `bunki-<commit>-macos-x64.zip` |

   `<commit>` is the first seven characters of the commit the run built.

## 2. Check the download

The same summary page has a **macOS zips** section listing each zip's
SHA-256. In Terminal, print your copy's:

```bash
shasum -a 256 ~/Downloads/bunki-<commit>-macos-arm64.zip
```

(Use the `x64` name for an Intel zip.) The long hex string it prints must be
exactly the one on the summary page for that file name. If it isn't, delete
the file and download it again; don't open it.

## 3. Install

1. Double-click the zip in Downloads. Archive Utility puts `bunki` (the app,
   `bunki.app`) beside it.
2. Drag `bunki` into your Applications folder.
3. You can delete the zip afterwards.

## 4. Open bunki the first time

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

bunki then opens. macOS keeps it as an exception to your security settings,
so from now on it opens from Launchpad like any other app.

These are macOS 15's prompts. Where macOS 26 names a button or a setting
differently, Apple's guide
[Open a Mac app from an unknown developer](https://support.apple.com/guide/mac-help/open-a-mac-app-from-an-unknown-developer-mh40616/mac),
with macOS 26 picked as the version, has its names.

bunki itself asks for no camera, microphone, notification or location
permission.

### If there's no "Open Anyway"

If Privacy & Security doesn't offer **Open Anyway** for bunki, remove the download quarantine from the installed app in Terminal:

```bash
xattr -dr com.apple.quarantine /Applications/bunki.app
```

Then open bunki from Launchpad. It opens with no prompt.

## 5. Check that it works

Each part below is one thing to see. None needs a terminal except where it
says so.

### The task list in bunki's own window

Open bunki from Launchpad, not from Terminal. A bunki window opens showing your
task list, the same tasks `niwa` knows about.

### A long conversation, end to end

Open a task whose conversation runs to several hundred messages (a long-running
task, or one with many turns). Scroll from the first message to the last. Every
message is drawn as it scrolls into view; none is blank or cut off.

### niwa missing

1. Quit bunki (bunki > Quit bunki).
2. In Terminal, find niwa and move it aside. If tsuku installed it:

   ```bash
   mv ~/.tsuku/tools/current/niwa ~/.tsuku/tools/current/niwa.aside
   ```

   If niwa lives elsewhere, `command -v niwa` prints where; move that file
   aside the same way. bunki looks on your login shell's PATH and in
   `~/.tsuku/bin`, `~/.tsuku/tools/current`, `~/.local/bin`, `~/.claude/local`,
   `/opt/homebrew/bin`, `/usr/local/bin`, `/usr/bin`, `/bin`, `/usr/sbin` and
   `/sbin`, so niwa has to be in none of them. Open a new terminal and run
   `command -v niwa`: it should print nothing. If it prints a path, move that
   file aside too, and put it back when you restore niwa below.
3. Open bunki from Launchpad. Instead of the task list it shows a page saying
   bunki needs one more tool before it can start, with niwa listed as not
   found and 0.49.0 as the version it needs. Nothing else starts.
4. Quit bunki and put niwa back:

   ```bash
   mv ~/.tsuku/tools/current/niwa.aside ~/.tsuku/tools/current/niwa
   ```

### niwa too old

1. Quit bunki. In Terminal, note your current niwa version, then switch to an
   older one beside it with tsuku:

   ```bash
   niwa --version
   tsuku install niwa@0.48.2
   tsuku activate niwa 0.48.2
   ```

2. Open bunki from Launchpad. The page lists niwa as too old, with 0.48.2 as the
   version found and 0.49.0 as the one it needs. Nothing else starts.
3. Quit bunki and switch back, using the version `niwa --version` printed in
   step 1:

   ```bash
   tsuku activate niwa <your version>
   ```

### Nothing left running

Close bunki's window. bunki quits with it. In Activity Monitor, search for
`bunki`: no `bunki` or `bunki-core` process is listed. Or, in Terminal:

```bash
pgrep -x bunki
pgrep -x bunki-core
```

Both print nothing.

## Uninstall

1. Quit bunki.
2. In Finder, open Applications and move `bunki` to the Trash, then empty the
   Trash.
3. Delete the two folders bunki keeps its files in:

   ```bash
   rm -rf ~/Library/Application\ Support/bunki ~/Library/Logs/bunki
   ```

   The `core` folder inside the first is bunki-core's: `lock`, `held/`
   (messages waiting for a task's turn to end), `makes/` (workspace makes),
   `plugin/` (the permission hook every task bunki starts carries),
   `hook-path` (the program that hook runs) and, while bunki runs, the
   socket `hook.sock`. A task still running after you remove bunki asks for
   permission in its own terminal again, since the hook finds nothing to
   run.

4. macOS itself may also have left two files of its own for bunki: its
   preferences, `~/Library/Preferences/dev.tsukumogami.bunki.plist`, and the
   saved window state, `~/Library/Saved Application State/dev.tsukumogami.bunki.savedState`.
   Delete them if they're there (`rm -rf` says nothing when they aren't):

   ```bash
   rm -rf ~/Library/Preferences/dev.tsukumogami.bunki.plist \
     ~/Library/Saved\ Application\ State/dev.tsukumogami.bunki.savedState
   ```
