# Install bunki on Ubuntu 24.04

These steps install a bunki package built by CI on Ubuntu 24.04 (amd64). The
package isn't signed and comes from no apt repository: you install the file
directly, and the package manager's own prompts are the only ones you'll see.
Every prompt is listed below, in the order it appears. No step here asks you to
change a system setting, pass an extra flag or change a file's permissions. The
package itself installs an AppArmor profile, `/etc/apparmor.d/bunki`, which
lets bunki's sandbox run on 24.04, but only when AppArmor is enabled (as on a
standard 24.04 desktop) and accepts the profile. Otherwise the package
installs no profile, and bunki's sandbox runs without one. Uninstalling
removes the profile.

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

## 1. Download the package

1. Sign in to GitHub and open the repository's
   [CI runs](https://github.com/tsukumogami/bunki/actions/workflows/ci.yml).
   Pick a green run, either a push to `main` or a pull request from a branch
   of this repository; a pull request from a fork builds no package.
2. On the run's summary page, under **Artifacts**, download
   `bunki_<commit>_amd64.deb` into your Downloads folder.
   `<commit>` is the first seven characters of the commit the run built.
   Download it from the page in your browser: `gh run download` can't fetch
   this artifact and fails with `zip: not a valid zip file`.

## 2. Check the download

The same summary page has an **Ubuntu 24.04 package and Linux tarball** section with the
package's SHA-256. In a terminal, print your copy's:

```bash
cd ~/Downloads
sha256sum bunki_<commit>_amd64.deb
```

The long hex string it prints must be exactly the one on the summary page. If
it isn't, delete the file and download it again; don't install it.

## 3. Install

In the same terminal:

```bash
sudo apt install ./bunki_<commit>_amd64.deb
```

Keep the `./`: it tells apt this is a file, not a package name. You'll see, in
this order:

1. **Your password.** `sudo` asks for it (`[sudo] password for <you>:`). Type
   it and press Enter; nothing shows as you type.
2. **A yes-or-no confirmation, sometimes.** If bunki needs libraries your
   system doesn't have yet, apt lists them and asks
   `Do you want to continue? [Y/n]`. Press Enter to accept. On a default
   Ubuntu 24.04 desktop they're usually already there and apt doesn't ask.
3. **A notice about the download sandbox.** At the end apt may print a line
   starting `N: Download is performed unsandboxed as root as file ...
   couldn't be accessed by user '_apt'`. It's harmless here: apt normally
   downloads as its own restricted user, which can't read your home folder,
   so it reads the local file as root instead. The package is installed.

## 4. Check that it works

Each part below is one thing to see.

### The task list in bunki's own window

Open bunki from the app grid (Show Apps, then search for `bunki`), not from a
terminal. A bunki window opens showing your task list, the same tasks `niwa`
knows about.

### A long conversation, end to end

Open a task whose conversation runs to several hundred messages (a long-running
task, or one with many turns). Scroll from the first message to the last. Every
message is drawn as it scrolls into view; none is blank or cut off.

### niwa missing

1. Close bunki's window.
2. In a terminal, find niwa and move it aside. If tsuku installed it:

   ```bash
   mv ~/.tsuku/tools/current/niwa ~/.tsuku/tools/current/niwa.aside
   ```

   If niwa lives elsewhere, `command -v niwa` prints where; move that file
   aside the same way. bunki looks on your login shell's PATH and in
   `~/.tsuku/bin`, `~/.tsuku/tools/current`, `~/.local/bin`, `~/.claude/local`,
   `/usr/local/bin`, `/home/linuxbrew/.linuxbrew/bin`, `/usr/local/sbin`,
   `/usr/sbin`, `/usr/bin`, `/sbin` and `/bin`,
   so niwa has to be in none of them. Open a new terminal and run
   `command -v niwa`: it should print nothing. If it prints a path, move that
   file aside too, and put it back when you restore niwa below.
3. Open bunki from the app grid. Instead of the task list it shows a page
   saying bunki needs one more tool before it can start, with niwa listed as
   not found and 0.49.0 as the version it needs. Nothing else starts.
4. Close the window and put niwa back:

   ```bash
   mv ~/.tsuku/tools/current/niwa.aside ~/.tsuku/tools/current/niwa
   ```

### niwa too old

1. Close bunki's window. In a terminal, note your current niwa version, then
   switch to an older one beside it with tsuku:

   ```bash
   niwa --version
   tsuku install niwa@0.48.2
   tsuku activate niwa 0.48.2
   ```

2. Open bunki from the app grid. The page lists niwa as too old, with 0.48.2
   as the version found and 0.49.0 as the one it needs. Nothing else starts.
3. Close the window and switch back, using the version `niwa --version`
   printed in step 1:

   ```bash
   tsuku activate niwa <your version>
   ```

### Nothing left running

Close bunki's window. In a terminal:

```bash
pgrep -x bunki
pgrep -x bunki-core
```

Both print nothing.

## Uninstall

1. Close bunki's window.
2. Remove the package. `sudo` asks for your password, and apt asks
   `Do you want to continue? [Y/n]`; press Enter:

   ```bash
   sudo apt purge bunki
   ```

   `purge` rather than `remove`: `remove` leaves the package listed in
   `dpkg -l` as removed but not purged (`rc`); `purge` clears that too. Both
   remove the AppArmor profile, when one was installed.

   At the end apt may say that some packages "were automatically installed
   and are no longer required". Most are libraries installed along with
   bunki that nothing else uses now, but the list can also hold packages left
   over from before, such as old kernels. To remove them, run the command
   below; apt lists them and asks `Do you want to continue? [Y/n]`. Read the
   list, then press Enter, or answer `n` if it names anything you still need:

   ```bash
   sudo apt autoremove
   ```

3. Delete the folder bunki keeps its files in:

   ```bash
   rm -rf "${XDG_CONFIG_HOME:-$HOME/.config}/bunki"
   ```

   That's `~/.config/bunki` unless you've set `XDG_CONFIG_HOME`. Its `core`
   folder is bunki-core's: `lock`, `held/` (messages waiting for a task's
   turn to end), `makes/` (workspace makes), `plugin/` (the permission hook
   every task bunki starts carries), `hook-path` (the program that hook
   runs) and, while bunki runs, the socket `hook.sock`. A task still running
   after you remove bunki asks for permission in its own terminal again,
   since the hook finds nothing to run.

4. If you want nothing from bunki left, delete the font cache too:

   ```bash
   rm -rf "${XDG_CACHE_HOME:-$HOME/.cache}/fontconfig"
   ```

   bunki's first start creates `~/.cache/fontconfig` when no other program
   has yet. Other programs share it and rebuild it when it's missing, so
   leaving it in place does no harm.
