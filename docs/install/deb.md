# Install bunki from the .deb

Each bunki release carries a Debian package you install with apt. It puts
bunki under `/opt/bunki`, adds an entry to the app grid, and installs an
AppArmor profile, `/etc/apparmor.d/bunki`, which lets bunki run with
Chromium's sandbox on Ubuntu 24.04. bunki installed this way runs sandboxed
whether or not Ubuntu restricts unprivileged user namespaces.

The package isn't signed. You check it against the release's `checksums.txt`
before installing it. If you'd rather have apt fetch it and its updates, see
[Install bunki from the apt repository](apt.md); the
[install script](install-script.md) also installs this same package.

## Supported systems

Ubuntu 24.04 desktop on x86-64. There's no package for arm64.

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

## 1. Download

Open the [latest release](https://github.com/tsukumogami/bunki/releases/latest)
and, under **Assets**, download two files into your Downloads folder:

- `bunki_<deb-version>_amd64.deb`, the package. `<deb-version>` is the
  release's version, except that a prerelease's first `-` becomes `~`, so the
  package for `v0.1.0-rc.1` is `bunki_0.1.0~rc.1_amd64.deb`. That makes apt
  sort a prerelease below the final version.
- `checksums.txt`.

## 2. Check the download

In a terminal:

```bash
cd ~/Downloads
sha256sum --check --ignore-missing checksums.txt
```

It must print `bunki_<deb-version>_amd64.deb: OK`. If it prints `FAILED`, or
nothing about the package, delete the package and download it again; don't
install it.

## 3. Install

```bash
sudo apt install ./bunki_<deb-version>_amd64.deb
```

Keep the `./`: it tells apt this is a file, not a package name. You'll see,
in this order:

1. **Your password.** `sudo` asks for it (`[sudo] password for <you>:`). Type
   it and press Enter; nothing shows as you type.
2. **A yes-or-no confirmation, sometimes.** If bunki needs libraries your
   system doesn't have yet, apt lists them and asks
   `Do you want to continue? [Y/n]`. Press Enter to accept. On a default
   Ubuntu 24.04 desktop they're usually there already and apt doesn't ask.
3. **A notice about the download sandbox.** At the end apt may print a line
   starting `N: Download is performed unsandboxed as root as file ...
   couldn't be accessed by user '_apt'`. It's harmless here: apt normally
   reads packages as its own restricted user, which can't read your home
   folder, so it reads the local file as root instead. The package is
   installed.

## 4. Open bunki

Open bunki from the app grid (Show Apps, then search for `bunki`). A bunki
window opens showing your session list, the same sessions `niwa` knows about.

## Upgrade

Download the newer release's package and `checksums.txt`, check them as in
step 2, and install the newer package the same way as in step 3. apt
replaces the old version.

## Uninstall

1. Close bunki's window.
2. Remove the package. `sudo` asks for your password, and apt asks
   `Do you want to continue? [Y/n]`; press Enter:

   ```bash
   sudo apt remove bunki
   ```

   This removes `/opt/bunki`, the app-grid entry and the AppArmor profile.
   apt keeps the package listed in `dpkg -l` as removed (`rc`) until you run
   `sudo apt purge bunki`, which clears that too.

## Where bunki keeps its files

Removing the package leaves bunki's own data in `~/.config/bunki` (inside
`$XDG_CONFIG_HOME` when you've set it). Delete that folder if you want
nothing from bunki left:

```bash
rm -rf "${XDG_CONFIG_HOME:-$HOME/.config}/bunki"
```

bunki's first start may also create the font cache, `~/.cache/fontconfig`,
when no other program has yet. Other programs share it and rebuild it when
it's missing, so you can leave it.
