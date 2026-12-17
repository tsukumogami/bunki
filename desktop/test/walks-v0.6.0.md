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

- J6a, the tsuku route, Ubuntu: held. `tsuku install tsukumogami/bunki` (tsuku 0.16.3) in a login shell at 17:19:13, which ended with exit 0 at 17:19:27, the install command the only terminal step; tsuku's entry, `~/.local/share/applications/tsuku-bunki.desktop`, with its icon under `~/.local/share/icons/`, was picked in rofi at 17:19:48 and the window opened on the workspace chooser (a fresh data folder) and, once a workspace was picked, on the session list. The install's last output was the notice as the guide gives it, `Notice from bunki:` then "bunki installed with tsuku runs without Chromium's sandbox on Ubuntu 24.04 and later, because the system restricts unprivileged user namespaces.", then the guide's two lines pointing to the .deb guide and to the sandbox exception. The system journal over the install's minutes showed no sudo run, and no password was asked. Because the sysctl read 1, the renderer ran with `--no-sandbox` and its `Seccomp` read 0, in the shell's own user and pid namespaces, as `docs/install/tsuku.md` says this route does; this route isn't read as sandboxed.
  - Asked: tsuku's `Install from unregistered source "tsukumogami/bunki"? (y/N)`, answered `y`; tsuku then printed that it registered the source. Nothing else.
  - The guide lists: tsuku's question about an unregistered source, `Install from unregistered source "tsukumogami/bunki"? (y/N)`, the first time only; then nothing from the system, no password, no sudo and no confirmation; then, last, bunki's notice.
  - Also printed: tsuku's note that the recipe declares no upstream checksum, though the recipe checks the tarball against `checksums.txt` ([tsuku#2871](https://github.com/tsukumogami/tsuku/issues/2871)); tsuku's warning that the `app_bundle` step works only on macOS and will be skipped, though the step is limited to macOS, and its warning about a missing bin folder under a temporary validation folder ([tsuku#2872](https://github.com/tsukumogami/tsuku/issues/2872)).
- J6b, the .deb, Ubuntu: held. Downloaded the package and `checksums.txt` with curl from the release's download addresses into `~/Downloads`, since the guest has no browser (the guide downloads them from the release page), checked them as above, and ran `sudo apt install ./bunki_0.6.0_amd64.deb` at 17:29:28, which ended with exit 0 at 17:29:41; the deb's entry, `/usr/share/applications/bunki.desktop`, was picked in rofi and the window opened at 17:30:00, on the workspace chooser (a fresh data folder) and, once a workspace was picked, on the session list. The renderer ran sandboxed: no bunki process had `--no-sandbox`, a broker process was present, the renderer's `Seccomp` read 2, and its user, pid and network namespaces were its own, not the shell's.
  - Asked: sudo's password, `[sudo] password for <user>:`, answered with the password. Nothing else: apt asked no `Do you want to continue? [Y/n]`, since the package needed no new libraries.
  - The guide lists: your password (`[sudo] password for <you>:`); then, only when bunki needs libraries the system doesn't have, `Do you want to continue? [Y/n]`; then, at the end, the notice line starting `N: Download is performed unsandboxed as root`.
  - Also printed: apt's `update-alternatives` line for `/usr/bin/bunki`; and needrestart's scan (a pending kernel upgrade, deferred service restarts), which is the guest's own, from its cloud image's needrestart package, not bunki's.
- J6c, the install script, Ubuntu: held. The guide's one-line command, `curl` of the latest release's `install.sh` piped into `bash`, in a login shell at 17:37:28, with v0.6.0 the latest release, which ended with exit 0 at 17:37:50; the deb's entry, `/usr/share/applications/bunki.desktop`, was picked in rofi and the window opened at 17:38:47, on the workspace chooser (a fresh data folder) and, once a workspace was picked, on the session list. The script's own lines, in order: the line announcing the password prompt, then, after the password, `bunki: downloading bunki_0.6.0_amd64.deb`, `bunki: checked bunki_0.6.0_amd64.deb against checksums.txt` and `bunki: installing bunki_0.6.0_amd64.deb with sudo apt-get`; after apt, `bunki: installed bunki from bunki_0.6.0_amd64.deb. Open it from your app launcher.`, the line naming the niwa it found (0.56.0, under `~/.local/bin`) against the 0.49.0 minimum, and the line saying bunki also needs koto, shirabe and Claude Code. The renderer ran sandboxed: no bunki process had `--no-sandbox`, a broker process was present, the renderer's `Seccomp` read 2, and its user, pid and network namespaces were its own, not the shell's.
  - Asked: sudo's password, `[sudo] password for <user>:`, once, answered with the password. Nothing else: apt listed bunki as new and went on, answered by `-y`.
  - The guide lists: the line announcing the password prompt; your password (`[sudo] password for <you>:`), asked again only if the download outlasts sudo's memory of it; apt's `Do you want to continue? [Y/n]`, answered by the script's `-y`; then, at the end, maybe the notice line starting `N: Download is performed unsandboxed as root`.
  - Also printed: debconf's lines saying its Dialog frontend can't initialize without a controlling terminal and that it falls back to Readline ([bunki#160](https://github.com/tsukumogami/bunki/issues/160)); apt's `update-alternatives` line for `/usr/bin/bunki`; and needrestart's scan, the guest's own, as on the .deb route.
- apt, Ubuntu: cut by the owner (2026-12-17). The owner cut the apt repository from the first version; `docs/install/apt.md` still describes its publishing as off until the owner switches it on.
- Homebrew, macOS: cut by the owner (2026-12-17). The owner cut the Homebrew cask from the first version; `docs/install/homebrew.md` still describes its publishing as off until the owner switches it on.
- .dmg, macOS: cut by the owner (2026-12-16). The owner cut macOS walks from this roadmap, and the .dmg with them.

- J6d, a long conversation, Ubuntu: held. On the .deb install, opened from the launcher: the session list showed in bunki's own window, as it did on every route. The session held 330 numbered notes, 62 from an earlier walk and 63 to 330 asked for from the tsuku install's window between 17:21:04 and 17:26:57. Reading oldest first, Earlier messages was pressed from 17:30:43 to 17:32:31 until it was gone and the record's start showed, then the conversation was scrolled from the first message to the last by mouse wheel, 17:32:42 to 17:33:02, 34 screens, each with drawn content, the last ending on notes 322 to 330 and the closing message. A DevTools count on the same install (Earlier messages pressed until gone, then every item scrolled into view, 17:35:35 to 17:36:32) found 340 items, 330 messages, 4 prompts, 5 closing messages and 1 request, each with height and text; notes 1 to 330 in order, none missing and none repeated.
- J6e, niwa missing and too old, Ubuntu: held. On the tsuku install. With niwa moved off the path (`command -v niwa` found none in the login shell, and none was in the folders bunki's tool check searches), bunki opened from the launcher at 17:28:15 on the tool-check page, "bunki needs one more tool before it can start", with the row `niwa | not found | none found | - | 0.49.0` and "Fix the tools above, then open bunki again." With niwa 0.48.0 put in its place, it opened at 17:28:38 on the same page with the row `niwa | too old | ~/.local/bin/niwa | 0.48.0 | 0.49.0`. No bunki-core process ran either time, no bunki process was left after either close, and niwa 0.56.0 was restored.
- J6f, the close, Ubuntu: held. After each route the window was closed with its close button, and `ps` sampled every half second showed no `bunki` or `bunki-core` process: tsuku, closed at 17:27:52.476, none from 17:27:52.979 to 17:27:58.7; the .deb, closed at 17:33:20.416, none from 17:33:20.920 to 17:33:23.484; the install script, closed at 17:39:08.655, none from 17:39:09.158 to 17:39:11.717.

## FV9's Evidence, clause by clause

> "A reviewer, on a Mac and on an Ubuntu 24.04 machine that didn't build the package, each with the four tools installed, downloads it, installs it by the written steps, and is asked for exactly what the steps say."

Ubuntu: held. Rests on J6a, J6b and J6c, each held: each route asked only what its guide lists.

macOS: cut by the owner (2026-12-16).

> "The reviewer does that once by each route its system has: tsuku, the .deb, apt and the install script on Ubuntu; tsuku, Homebrew, the install script and the .dmg on macOS. After each, bunki is in the launcher and opens from it. The tsuku route is the one command, with no sudo and no other terminal step."

Ubuntu: held. Rests on J6a, J6b and J6c, each held: each route was walked once, bunki opened from the launcher after each, and tsuku's route was the one command with no sudo. apt cut by the owner (2026-12-17).

macOS: cut by the owner (2026-12-16).

> "On Ubuntu 24.04, the reviewer sees the app's renderer running sandboxed after the .deb, apt and install-script installs, and sees the notice at the end of the tsuku install."

Ubuntu: held. Rests on J6a (the notice), J6b and J6c, each held: the renderer ran sandboxed after the .deb and install-script installs, and the tsuku install ended with the notice. apt cut by the owner (2026-12-17).

macOS: cut by the owner (2026-12-16).

> "The reviewer opens the app from the launcher, not a terminal, sees their tasks in its own window, opens a task whose conversation runs to several hundred messages, scrolls from its first message to its last, and sees every message drawn."

Ubuntu: held. Rests on J6d, held.

macOS: cut by the owner (2026-12-16).

> "With niwa taken off the machine's path, and again with a niwa older than the stated minimum, the reviewer opens the app and sees it name the tool and what is needed, and start nothing."

Ubuntu: held. Rests on J6e, held.

macOS: cut by the owner (2026-12-16).

> "The reviewer closes the window and sees no bunki process left running."

Ubuntu: held. Rests on J6f, held.

macOS: cut by the owner (2026-12-16).

## Defects

Filed for this walk. Each is output beyond what a guide lists, none asked
anything, and none changes an FV9 verdict.

- [bunki#160](https://github.com/tsukumogami/bunki/issues/160): the install script on Ubuntu prints debconf's frontend lines, which `docs/install/install-script.md` doesn't mention (J6c). Open.
- [tsuku#2871](https://github.com/tsukumogami/tsuku/issues/2871): tsuku's note that a recipe declares no upstream checksum ignores `checksum_asset`, so it shows on bunki's install though the recipe checks `checksums.txt` (J6a). Open.
- [tsuku#2872](https://github.com/tsukumogami/tsuku/issues/2872): tsuku warns on Linux about bunki's macOS-only `app_bundle` step, and about a missing bin folder during validation (J6a). Open.
