# bunki v0.6.0 walks: FV9 results

The first-version roadmap's FV9, walked on bunki v0.6.0 on Ubuntu 24.04:
bunki installed by each written route the owner kept, opened from the
launcher, and read for what each route asked, the renderer's sandbox, the
tsuku notice, a long conversation, the tool check with niwa missing and too
old, and what was left after the close. The steps are J6a to J6f in
[app-walks.md](app-walks.md). The owner cut apt and Homebrew from the first
version on 2026-12-17, and macOS walks, the .dmg with them, from this
roadmap on 2026-12-16; those read cut by the owner below, never not held or
not walked. Times are UTC, on 2026-12-17.

## Release

Release v0.6.0, published at 16:44:16. Each digest below equals GitHub's
`digest` for the uploaded asset.

| Asset | sha256 |
|-------|--------|
| `bunki-0.6.0-linux-x64.tar.gz` | `158bcb37dc827844fe282538a778bce92efe08383062d87f01b7fc7e406a5b76` |
| `bunki_0.6.0_amd64.deb` | `11810076d00d5aef917e985d4eb38e3b87990f14af1f23290ec7cd63e6374a97` |
| `install.sh` | `1cb285b8df3c0fd4de2f8b9650553500385fac8d328dbd4a404adc286af642e2` |
| `checksums.txt` | `2cdb226e093c1929002fafacbfa9d4788fb58e426e27f0212b83acf392b6e87a` |

Each route checked its download its own way. tsuku checked the tarball
against `checksums.txt` itself, and the digest it recorded for the tarball
equals the one above. For the .deb, `sha256sum --check --ignore-missing
checksums.txt` printed `bunki_0.6.0_amd64.deb: OK`. The install script
printed its own `checked bunki_0.6.0_amd64.deb against checksums.txt` line.

## Ubuntu 24.04

Setup: the Ubuntu 24.04.5 KVM guest of the earlier walks, kernel 6.8.0-147,
with an Xvfb display (1600 by 1000) running openbox, so no GNOME app grid.
The guest didn't build the package. `kernel.apparmor_restrict_unprivileged_userns`
read 1. Versions: niwa 0.56.0, shirabe 0.67.0, Claude Code 2.1.348 and
tsuku 0.16.3 (installed from tsuku.dev before the first route); koto 0.51.0,
read after the walk ended and not changed during it.

The launcher: bunki was opened each time from rofi's application window,
`rofi -show drun -show-icons`, started with an empty environment and
`PATH=/usr/bin:/bin`, as a launcher starts it, since the guest has no app
grid; that stands in for the guides' app grid step. `bunki` was typed, the
one entry "bunki", with its icon, was picked, and Enter pressed.

The reset: at 17:18:42, before the first route, no bunki process was
running, the v0.5.0 package from the earlier walks was purged and
`~/.config/bunki` removed, and `/opt/bunki`, `/etc/apparmor.d/bunki`,
`/usr/share/applications/bunki.desktop` and `~/.local/share/bunki` were
all absent. Between routes the same: after the tsuku route, `tsuku remove
bunki` (its launcher entry and icon gone) and `~/.config/bunki` removed;
after the .deb route, `sudo apt remove bunki` then a purge, with
`/opt/bunki`, the profile and the entry gone, and `~/.config/bunki`
removed.

sudo: the guest's sudo is passwordless, so before the .deb route a sudoers
drop-in set it to ask the walker for a password, and `sudo -n true` said a
password is required. The drop-in was removed after the last route, and
`sudo -n true` worked again.

- J6b, the .deb, Ubuntu: held. Downloaded the package and `checksums.txt` with curl from the release's download addresses into `~/Downloads`, since the guest has no browser (the guide downloads them from the release page), checked them as above, and ran `sudo apt install ./bunki_0.6.0_amd64.deb` at 17:29:28, which ended with exit 0 at 17:29:41; the deb's entry, `/usr/share/applications/bunki.desktop`, was picked in rofi and the window opened at 17:30:00, on the workspace chooser (a fresh data folder) and, once a workspace was picked, on the session list. The renderer ran sandboxed: no bunki process had `--no-sandbox`, a broker process was present, the renderer's `Seccomp` read 2, and its user, pid and network namespaces were its own, not the shell's.
  - Asked: sudo's password, `[sudo] password for <user>:`, answered with the password. Nothing else: apt asked no `Do you want to continue? [Y/n]`, since the package needed no new libraries.
  - The guide lists: your password (`[sudo] password for <you>:`); then, only when bunki needs libraries the system doesn't have, `Do you want to continue? [Y/n]`; then, at the end, the notice line starting `N: Download is performed unsandboxed as root`.
  - Also printed: the guide's `N: Download is performed unsandboxed as root` notice, as it says; apt's `update-alternatives` line for `/usr/bin/bunki`; and needrestart's scan (a pending kernel upgrade, deferred service restarts), which is the guest's own, from its cloud image's needrestart package, not bunki's.
- apt, Ubuntu: cut by the owner (2026-12-17). The owner cut the apt repository from the first version; `docs/install/apt.md` still describes its publishing as off until the owner switches it on.
- Homebrew, macOS: cut by the owner (2026-12-17). The owner cut the Homebrew cask from the first version; `docs/install/homebrew.md` still describes its publishing as off until the owner switches it on.
- .dmg, macOS: cut by the owner (2026-12-16). The owner cut macOS walks from this roadmap, and the .dmg with them.

## FV9's Evidence, clause by clause

> "A reviewer, on a Mac and on an Ubuntu 24.04 machine that didn't build the package, each with the four tools installed, downloads it, installs it by the written steps, and is asked for exactly what the steps say."

Ubuntu: rests on J6a, J6b and J6c.

macOS: cut by the owner (2026-12-16).

> "The reviewer does that once by each route its system has: tsuku, the .deb, apt and the install script on Ubuntu; tsuku, Homebrew, the install script and the .dmg on macOS. After each, bunki is in the launcher and opens from it. The tsuku route is the one command, with no sudo and no other terminal step."

Ubuntu: rests on J6a, J6b and J6c; apt cut by the owner (2026-12-17).

macOS: cut by the owner (2026-12-16).

> "On Ubuntu 24.04, the reviewer sees the app's renderer running sandboxed after the .deb, apt and install-script installs, and sees the notice at the end of the tsuku install."

Ubuntu: rests on J6a (the notice), J6b and J6c; apt cut by the owner (2026-12-17).

macOS: cut by the owner (2026-12-16).

> "The reviewer opens the app from the launcher, not a terminal, sees their tasks in its own window, opens a task whose conversation runs to several hundred messages, scrolls from its first message to its last, and sees every message drawn."

Ubuntu: rests on J6d.

macOS: cut by the owner (2026-12-16).

> "With niwa taken off the machine's path, and again with a niwa older than the stated minimum, the reviewer opens the app and sees it name the tool and what is needed, and start nothing."

Ubuntu: rests on J6e.

macOS: cut by the owner (2026-12-16).

> "The reviewer closes the window and sees no bunki process left running."

Ubuntu: rests on J6f.

macOS: cut by the owner (2026-12-16).

## Defects
