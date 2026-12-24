---
schema: prd/v1
status: Done
problem: |
  People on Ubuntu 24.04 and macOS who already use niwa, koto, shirabe and Claude
  Code can't install bunki Desktop from a release. No version has been tagged, the
  install guides start from CI downloads that need a GitHub sign-in and expire after
  14 days, and the routes people expect (tsuku, a .deb or apt, Homebrew, a disk
  image, a one-line script) either don't exist or, like the script on Ubuntu 24.04,
  finish cleanly and leave an app that can't start.
goals: |
  One pushed version tag makes bunki installable by six routes: tsuku on both
  systems, the release .deb and a signed apt source on Ubuntu 24.04, a Homebrew cask
  and a .dmg on macOS, and the install script on both. Each route has one written
  procedure that names every prompt an unsigned app meets, and each ends with bunki
  opening from the launcher. Only the tsuku route on Ubuntu 24.04 runs without
  Chromium's sandbox, and it says so at the end of the install.
absorbed:
  - docs/briefs/BRIEF-bunki-install-routes.md
---

# PRD: bunki install routes

## Status

Done

Absorbed [BRIEF-bunki-install-routes](docs/briefs/BRIEF-bunki-install-routes.md); carried in Absorbed Brief.

## Absorbed Brief

The feature exists because nobody can install bunki Desktop from a release: no
tag has been pushed, the install guides start from CI downloads that need a
GitHub sign-in and expire, and the one route that exists on both systems, the
install script, finishes cleanly on Ubuntu 24.04 and leaves an app that can't
start. This document's Problem Statement states that in full.

The outcome it asked for is a person on Ubuntu 24.04 or macOS who already has the
toolkit, picks the route they use for other software, follows one written
procedure that names every question the system asks, and opens bunki from the
launcher; every route installs the same tagged release; the machine-wide routes
keep Chromium's sandbox and the per-user tsuku route on Ubuntu 24.04 says when it
finishes that it doesn't; and the maintainer makes a version available everywhere
by pushing one tag, with the owner-only steps written down once. The Goals and
User Stories carry that, along with the five paths it was framed around: a tsuku
user on either system, an Ubuntu user taking the .deb or the apt source, a macOS
user taking Homebrew or the .dmg, anyone running the install script, and the
maintainer cutting the first release.

Its boundary held in the six routes, one procedure per route replacing the
CI-download guides, the owner steps, the tsuku changes as proposals referencing
tsukumogami/tsuku#2857, #2856 and #2737, tsukumogami/bunki#31, and prerelease
versions that sort below the final one. It held out signing and notarization,
self-update, AppImage, Flatpak and Snap, the sandbox for a per-user install on
Ubuntu 24.04, creating any owner resource, and installing the toolkit; Out of
Scope carries those.

It builds on the packaging work in
[PRD-bunki-unsigned-desktop-package](docs/prds/PRD-bunki-unsigned-desktop-package.md)
and
[DESIGN-bunki-unsigned-desktop-package](docs/designs/current/DESIGN-bunki-unsigned-desktop-package.md),
which describe how the package and its release files are built today.

## Problem Statement

bunki Desktop is built and checked by CI on every change, but nobody outside that
CI can install it. No version has ever been tagged, so the release page is empty
and the release workflow has never run. The two install guides, one for macOS and
one for Ubuntu, start from a CI run's downloads, which need a signed-in GitHub
account and are deleted after 14 days. A person who wants to try bunki has to find
a workflow run, fetch its files and unpack them by hand.

The routes people reach for first don't offer bunki. On Ubuntu that's a downloaded
.deb or an apt source; on macOS it's Homebrew or a disk image dragged into
Applications; and the people bunki is for also use tsuku, the installer from the
same project as niwa, koto and shirabe. The one route that does exist on both
systems, the install script, makes things worse on Ubuntu 24.04. It exits 0 and
writes a launcher entry, but the copy it unpacks per user can't start Chromium's
sandbox under that release's default AppArmor rule
(`kernel.apparmor_restrict_unprivileged_userns=1`): the app exits with status 133
before showing a window, so clicking the entry does nothing. The README still says
the script installs on Linux without sudo; tsukumogami/bunki#31 records that the
claim is false on Ubuntu 23.10 and later.

An unsigned app also meets different questions on each route. A macOS app
downloaded by a browser is quarantined and needs System Settings > Privacy &
Security > Open Anyway on first open; one fetched by a command-line tool carries no
quarantine and opens without asking; Homebrew quarantines what it downloads. On
Ubuntu, anything installed for the whole machine asks for an administrator
password. No written procedure tells a person which of these they'll see on the
route they picked.

The work has to be finished before the first tag is pushed, because the first tag
is what every route reads from.

## Goals

A person on Ubuntu 24.04 or macOS who already has the toolkit picks the install
route they use for other software, follows the procedure written for that route,
and opens bunki from their launcher afterwards (on the macOS tsuku route, from
`~/Applications` until tsukumogami/tsuku#2737 ships; see R5). The procedure lists each question
the system asks on the way, in the order it asks them.

Every route installs the same tagged release, so a version number identifies what
anyone is running. The routes that install for the whole machine keep Chromium's
sandbox. The tsuku route on Ubuntu 24.04 is the one exception, and it tells the
person so when it finishes. The apt, Homebrew and tsuku routes bring later
versions with their normal upgrade command.

For the maintainer, pushing one tag is the whole release. The setup only the owner
can do (the apt host and signing key, the Homebrew tap repository and its token)
is written down as a checklist that can be carried out without rediscovering it.

## User Stories

**US1. tsuku on either system.** As a developer who manages tools with tsuku on
Ubuntu 24.04 or macOS, I want `tsuku install tsukumogami/bunki` to be the only
command I run, with no sudo, so that bunki is in my launcher afterwards like the
other tools tsuku gives me. On Ubuntu, the last thing the install prints tells me
the app runs without Chromium's sandbox there and why.

**US2. The release .deb on Ubuntu.** As a developer on Ubuntu 24.04, I want to
download the .deb from the release page and install it with apt, so that bunki is
installed for the machine with its sandbox working.

**US3. The apt source on Ubuntu.** As a developer on Ubuntu 24.04, I want to add
bunki's signed apt source once and run `sudo apt install bunki`, so that later
versions arrive with my normal `apt upgrade`.

**US4. Homebrew on macOS.** As a developer on macOS, I want to run
`brew install --cask tsukumogami/tap/bunki`, so that bunki installs and upgrades
the way my other apps do.

**US5. A disk image on macOS.** As a person on macOS who doesn't want a terminal,
I want to download a .dmg, open it and drag bunki into Applications, so that I can
install it the way I install other Mac apps.

**US6. The install script on either system.** As a developer who copies the
one-line command from the README, I want the script to leave an app that starts:
per user without sudo on macOS, and through the release .deb with sudo on Ubuntu.

**US7. Upgrading and removing.** As someone who installed bunki by any route, I
want the route's own upgrade command to bring the next release and its own removal
step to take bunki away, so that I never have to clean up by hand.

**US8. Moving off the old per-user copy.** As a developer on Ubuntu who ran an
earlier install script that unpacked bunki into my home folder, I want running the
new script to replace that copy with the .deb and remove the broken launcher
entry, so that I'm left with one bunki that starts.

**US9. The maintainer's releases.** As the maintainer, having done the owner setup
the docs list, I want to push one version tag and have every route install that
version, and to push a release-candidate tag that a later final release upgrades
over, so that a release is one step.

## Requirements

Terms used below.
- The **toolkit** is niwa, koto, shirabe and Claude Code, at the minimum versions
  bunki's `toolkit-minimums` file holds (niwa 0.49.0 today).
- A **route** is one of the six install methods R3 to R10 describe.
- The **release** is the GitHub release a pushed tag `v<version>` produces.
- A **launcher** is the macOS Applications folder, Launchpad and Spotlight, or the
  Ubuntu app grid.
- The **namespace restriction** is Ubuntu's
  `kernel.apparmor_restrict_unprivileged_userns=1`, on by default in 24.04.
- **Started** means: within 30 seconds of launch, a top-level window titled
  "bunki" exists and the app's main process hasn't exited (the failure this work
  removes is an exit with status 133 before any window).
- **Sandboxed** means: no bunki process has `--no-sandbox` on its command line,
  and every renderer process is in a different user namespace from the main
  process (`/proc/<pid>/ns/user` differs).
- The **supported systems** are Ubuntu 24.04 desktop on x86-64, and macOS 15 or
  later on Apple Silicon or Intel.

### Functional

**R1. One release feeds every route.** Pushing a tag `v<version>` produces one
release holding exactly these files, and nothing else:
`bunki_<deb-version>_amd64.deb`, `bunki-<version>-linux-x64.tar.gz`,
`bunki-<version>-macos-arm64.zip`, `bunki-<version>-macos-x64.zip`,
`bunki-<version>-macos-arm64.dmg`, `bunki-<version>-macos-x64.dmg`, the four
bunki-core archives `bunki-core_<version>_{linux,darwin}_{amd64,arm64}.tar.gz`,
`install.sh`, and `checksums.txt` listing the SHA-256 of every other file. Every
route downloads only from that release, except the apt route, which serves a .deb
byte-identical to the release's (R7).

**R2. Prerelease versions sort below the final version.** For a tag with a
prerelease suffix, the .deb's package version replaces the first `-` with `~`
(`v0.1.0-rc.1` gives `0.1.0~rc.1`), so dpkg orders `0.1.0~rc.1` below
`0.1.0~rc.2` below `0.1.0`. A tag without a suffix keeps its version unchanged.
Every other file name keeps the tag's version as written.

**R3. tsuku route, Ubuntu 24.04.** On a supported Ubuntu system with a tsuku
release that has the launcher-entry and install-notice support R13 names, `tsuku
install tsukumogami/bunki` installs the release's Linux tarball for the current
user, with no sudo and no other command. Afterwards the app grid holds an entry
named "bunki" whose icon file resolves, and opening it leaves bunki started.
tsuku's own one-time question about installing from a source not yet registered
is allowed; `-y` skips it.

**R4. Sandbox policy for the tsuku route.** The app installed by R3 starts
without Chromium's sandbox only when the namespace restriction is on at launch,
and sandboxed otherwise; the check is made at every launch, not at install. The
last block the install prints, on Linux only, states three things: that bunki
installed this way runs without Chromium's sandbox on Ubuntu 24.04 and later, that
the cause is the system's restriction on unprivileged user namespaces, and that
the .deb route (R6) keeps the sandbox, with the address of its procedure. No
other route starts bunki without the sandbox.

**R5. tsuku route, macOS.** On a supported macOS system with tsuku installed,
`tsuku install tsukumogami/bunki` installs the release's zip for the machine's
architecture for the current user, with no sudo and no other command. Afterwards
`~/Applications/bunki.app` exists, has no quarantine attribute, passes
`codesign --verify --deep --strict`, and opens with `open` without a Gatekeeper
prompt. Launchpad and Spotlight listing the app depends on
tsukumogami/tsuku#2737 and is checked by a person on a Mac (R16); it does not
block the first tag.

**R6. Release .deb route.** On a supported Ubuntu system, `sudo apt install
./bunki_<deb-version>_amd64.deb` with the release's .deb installs bunki under
`/opt/bunki` with its AppArmor profile at `/etc/apparmor.d/bunki`, puts an entry
named "bunki" in the app grid, and bunki opened from it is started and sandboxed,
whether the namespace restriction is on or off. `sudo apt remove bunki` removes
`/opt/bunki` and the app-grid entry.

**R7. Signed apt repository route.** When the owner has set `APT_PUBLISH` to
`true` and every apt setting R12 lists, each non-prerelease release is published
to a signed apt repository at the address the apt procedure names, serving the
release's .deb unchanged and the repository's public key at
`<address>/bunki-archive-keyring.gpg`. After a person adds the source and key as
the procedure says, `sudo apt install bunki` installs that package and, once a
later release is published, `sudo apt upgrade` installs it. apt refuses the
repository when its signature doesn't verify against the added key.

**R8. Homebrew route.** A cask `bunki` in the tap repository
`tsukumogami/homebrew-tap` at `Casks/bunki.rb` installs the release's zip for the
machine's architecture into `/Applications`, checked against the SHA-256 the cask
holds, so that `brew install --cask tsukumogami/tap/bunki` installs bunki and
`brew upgrade --cask bunki` moves it to a later release. When the owner has
supplied the tap and its token (R12), the release workflow updates the cask to
each non-prerelease release's version and SHA-256 values, taken from that
release's `checksums.txt`, with no hand edit. Whether the cask clears the quarantine
attribute is the design's choice; the Homebrew procedure states the first-open
behaviour that choice produces (nothing, or the Open Anyway steps of the .dmg
route), and the cask and the procedure never disagree.

**R9. Disk image route.** Each .dmg holds `bunki.app` for its architecture and a
link to `/Applications`. Dragging bunki onto the link installs it, and it opens
from Launchpad after the first-open steps the .dmg procedure names. CI checks each
.dmg's app the way it checks each zip's (ad-hoc signature, architecture, bundled
bunki-core, fuses) and fails a .dmg holding the wrong architecture.

**R10. Install script route.** The README's one-line command fetches the
release's `install.sh` and runs it.
- On Ubuntu (x86-64 with apt) it downloads the release's .deb, checks it against
  `checksums.txt`, says it is about to ask for an administrator password, and
  installs the .deb through apt with sudo, leaving bunki as R6 does. It refuses a
  .deb that doesn't match and installs nothing. Without a working `sudo` it stops
  before downloading, saying the .deb needs one.
- When it finds a per-user copy an earlier script left (the unpacked versions,
  launcher entry and icon under `${XDG_DATA_HOME:-~/.local/share}`), it removes
  them after the .deb installs, keeps bunki's data folders, and prints what it
  removed.
- On macOS it installs `bunki.app` into `~/Applications` without sudo, after
  checking the zip against `checksums.txt` and checking the unpacked app with
  `codesign --verify --deep --strict`.
- The README's one-line command fetches `install.sh` from the latest
  non-prerelease release (`releases/latest/download/install.sh`), and the script
  installs that release.
- `--uninstall` removes what that system's branch installs: on Ubuntu, the package
  through apt with sudo; on macOS, `~/Applications/bunki.app`. `--uninstall
  --purge` also removes bunki's data folders, exactly these: on Ubuntu
  `${XDG_CONFIG_HOME:-~/.config}/bunki`; on macOS
  `~/Library/Application Support/bunki`, `~/Library/Logs/bunki`,
  `~/Library/Preferences/dev.tsukumogami.bunki.plist` and
  `~/Library/Saved Application State/dev.tsukumogami.bunki.savedState`.
- On any other system or architecture (Linux without apt, Linux not on x86-64,
  macOS before 15) it stops with a message naming the supported systems and
  installs nothing.

**R11. One procedure per route.** `docs/install/` holds one procedure per route
(tsuku, .deb, apt, Homebrew, .dmg, install script), each linked from the README
and starting from the release. Each one:
- states the supported systems and the toolkit minimums, taken from
  `toolkit-minimums`;
- lists, in order, the questions the system asks on that route, at least those in
  the table below;
- ends with how to upgrade, how to uninstall, and which folders hold bunki's own
  files.

The tsuku procedure states the sandbox exception of R4 and the tsuku release it
needs (R13). The CI-download guides are removed.

Upgrade and removal per route, which each procedure states and which leave no
bunki file behind outside the data folders R10 lists:

| Route | Upgrade | Removal |
|---|---|---|
| tsuku | `tsuku update bunki` | `tsuku remove bunki`, which also removes the launcher entry and, on Linux, the icon |
| .deb | install the newer .deb the same way | `sudo apt remove bunki` |
| apt | `sudo apt upgrade` | `sudo apt remove bunki` |
| Homebrew | `brew upgrade --cask bunki` | `brew uninstall --cask bunki` |
| .dmg | drag the newer app over the old one | move `/Applications/bunki.app` to the Bin |
| install script | run the one-line command again | the one-line command with `--uninstall` |

| Route | Questions the procedure lists |
|---|---|
| tsuku | tsuku's one-time question about an unregistered source (and `-y`); none from the system |
| .deb | the sudo password; apt's Y/n confirmation when it adds dependencies; apt's notice that a local file is fetched unsandboxed |
| apt | the sudo password for adding the key, the source and installing; apt's Y/n confirmation |
| Homebrew | what the first open shows (R8) |
| .dmg | Gatekeeper's block on first open; System Settings > Privacy & Security > Open Anyway; the password or Touch ID request; the final Open |
| install script | Ubuntu: the sudo password and apt's confirmation; macOS: none |

**R12. Owner steps written down.** A document in the repository lists, as a
checklist, each step only the owner can take:
- apt: create the bucket and its public HTTPS address; create the signing key and
  its expiry; set the secrets `APT_GPG_PRIVATE_KEY`, `APT_S3_ACCESS_KEY_ID`,
  `APT_S3_SECRET_ACCESS_KEY` and the variables `APT_S3_ENDPOINT`,
  `APT_S3_BUCKET`, then `APT_PUBLISH=true`;
- Homebrew: create `tsukumogami/homebrew-tap`; create the token the release
  workflow uses to write to it, with write access to that one repository's
  contents only; set it as the secret `HOMEBREW_TAP_TOKEN`, then set the variable
  `HOMEBREW_PUBLISH=true`;
- the first tag: the command that pushes it and what to check afterwards.

The apt and Homebrew publishing steps are the only parts of the release that read
those secrets. When one is off or missing a setting, it is skipped, with a warning
in the workflow run naming the missing setting, and the rest of the release still
publishes.

**R13. tsuku changes proposed, not assumed.** Where the tsuku route needs tsuku to
do something no tsuku release does yet, the tsuku procedure and the design name
the tsuku change, its issue or pull request, and the bunki behaviour until it
ships:
- a Linux launcher entry, tsukumogami/tsuku#2857;
- printing a recipe's notice at the end of an install (new; proposed by this
  work as a tsuku pull request);
- reading the macOS zip's checksum from the release's `checksums.txt`,
  tsukumogami/tsuku#2856;
- a real app bundle in `~/Applications` that Launchpad and Spotlight list,
  tsukumogami/tsuku#2737.

Until a tsuku release carries the launcher entry and the notice, the tsuku
procedure says the Ubuntu route needs that release and offers the .deb meanwhile.
Until tsuku can check the macOS zip against `checksums.txt`, the macOS tsuku route
either checks it some other way a released tsuku supports, or is withheld with the
procedure pointing to Homebrew or the install script; the design picks which. It
never installs an unchecked zip. bunki's recipe is never edited by hand to pin one
release's checksum.

**R14. bunki#31 resolved.** tsukumogami/bunki#31 is closed by this work, with a
comment naming what resolved it, or updated to say exactly what remains and where
that is tracked.

### Non-functional

**R15. Integrity.** Every route checks what it downloads before installing it and
installs nothing when the check fails: tsuku and the install script against the
release's `checksums.txt` (on macOS, tsuku against a checksum taken from
`checksums.txt`, R13), Homebrew against the SHA-256 in the cask, apt against the
repository's signature. No procedure asks the person to turn a check off.

**R16. Checked before the tag.** The CI criteria below run on the files CI
builds, on every pull request that's ready for review and every push to main,
before any tag. A draft pull request runs the Linux jobs only (#240). A person
runs the checks CI can't (a desktop session on Ubuntu 24.04 with the namespace
restriction on, and a Mac) from CI-built files before the first tag, and records
each result, pass, fail or not run, in the pull request that lands that route's
procedure.
The first tag waits on the manual Ubuntu check of the .deb, which the install
script also installs, and a failure there blocks it. It doesn't wait on a tsuku release: the
manual tsuku checks are recorded as "not run: tsuku release absent" until that
release exists, and are run then. A failed manual check on macOS doesn't block
the tag; it is recorded and tracked as an issue.

**R17. No sudo outside the system-wide routes.** The tsuku route on both systems
and the install script on macOS never run sudo, and write nothing outside the
person's home folder and the system's temporary folder.

## Acceptance Criteria

Criteria marked (manual) are run by a person under R16; the rest run in CI.

- [ ] The release workflow's build and assets jobs, run without the publishing
      job on a commit in this repository, produce exactly the R1 file set for
      that version, and `checksums.txt` has one line per other file whose
      SHA-256 matches. (R1)
- [ ] `install.sh`, the tsuku recipe and the cask name no download address
      outside `https://github.com/tsukumogami/bunki/releases/`. (R1)
- [ ] For tags `v0.1.0-rc.1`, `v0.1.0-rc.2` and `v0.1.0`, the .deb versions are
      `0.1.0~rc.1`, `0.1.0~rc.2` and `0.1.0`, `dpkg --compare-versions` orders
      them in that sequence, and the zip, tarball and .dmg names contain
      `0.1.0-rc.1` for the first tag. (R2)
- [ ] (manual) On an Ubuntu 24.04 desktop with the namespace restriction on, with
      sudo unavailable to the user, `tsuku install -y tsukumogami/bunki` succeeds;
      the app grid shows "bunki" with its icon; opening it leaves bunki started;
      `tsuku remove bunki` then leaves no "bunki" entry in the app grid. Recorded
      as not run until a tsuku release carries the R13 changes. (R3, R11, R17)
- [ ] (manual) The last block that install prints contains the three statements
      of R4. (R4)
- [ ] The Linux launcher the tsuku route's entry runs, started in CI with the
      namespace restriction on, starts bunki with `--no-sandbox`; started with it
      off, starts bunki sandboxed. (R4)
- [ ] The installed .deb's launcher entry, `/opt/bunki`, the macOS app bundles and
      the cask contain no `--no-sandbox` and no `ELECTRON_DISABLE_SANDBOX`. (R4)
- [ ] On a macOS CI runner, `tsuku install -y tsukumogami/bunki` with the recipe
      from the branch, pointed at CI-built files, leaves `~/Applications/bunki.app`
      that passes `codesign --verify --deep --strict` and carries no
      `com.apple.quarantine` attribute; no sudo was run, and no file outside
      `$HOME` and `$TMPDIR` is newer than the install's start. Runs once the
      macOS tsuku route is not withheld (R13). (R5, R17)
- [ ] (manual) On a Mac, the result of opening bunki from Launchpad and finding it
      with Spotlight after the tsuku install is recorded, with the tsuku release
      used. (R5)
- [ ] (manual) On a Mac, what the first open of a Homebrew-installed bunki shows
      is recorded and matches the Homebrew procedure. (R8)
- [ ] On an Ubuntu 24.04 CI runner, `sudo apt install ./bunki_<v>_amd64.deb`
      installs `/opt/bunki` and `/etc/apparmor.d/bunki`, and bunki is started and
      sandboxed with the namespace restriction on and with it off; `sudo apt
      remove bunki` leaves no `/opt/bunki` and no app-grid entry. (R6)
- [ ] (manual) On an Ubuntu 24.04 desktop, bunki opened from the app grid after the
      .deb install is started and sandboxed. (R6)
- [ ] In CI, an apt repository built from the .deb with a key made for the run is
      served over HTTP and added as the apt procedure says, with the key fetched
      from `<address>/bunki-archive-keyring.gpg`; `apt install bunki` installs a package
      whose .deb SHA-256 equals the one in `checksums.txt`; a repository built
      from a newer version upgrades it; a repository signed with a different key
      is refused. (R7, R15)
- [ ] The apt job doesn't run for a prerelease tag. (R7)
- [ ] With the apt settings and the Homebrew token absent, the release workflow
      publishes the release, and each publishing step is skipped with a warning
      naming the missing setting. (R7, R8, R12)
- [ ] The cask filled from a `checksums.txt` has the URL and SHA-256 of each
      architecture's zip from that file; `brew style` and `brew audit --cask` with
      the Homebrew on the CI macOS runner report no error or deprecation for it;
      installing it from a local tap on that runner puts `bunki.app` in
      `/Applications`, `brew uninstall --cask bunki` removes it, and a cask whose
      SHA-256 is wrong fails to install. (R8, R11, R15)
- [ ] The release workflow's Homebrew step, given a scratch tap repository and a
      token for it, commits a cask for the release's version whose SHA-256 values
      match `checksums.txt`, and does nothing for a prerelease tag. (R8)
- [ ] CI checks each .dmg: it holds `bunki.app` and an `Applications` link, and its
      app passes the same checks as the zip's; a .dmg holding the other
      architecture's app fails the check. (R9)
- [ ] (manual) On a Mac, the result of dragging bunki from the .dmg to
      Applications and opening it from Launchpad, with each prompt seen, is
      recorded. (R9)
- [ ] On an Ubuntu 24.04 CI runner, `install.sh` against local release files
      prints a line saying it will ask for an administrator password before its
      first sudo call, installs the .deb through apt and bunki is started; given a
      tampered .deb it
      exits non-zero and installs nothing; with `sudo` unavailable it exits
      non-zero before downloading. (R10, R15)
- [ ] On that runner, with an earlier script's per-user copy present, `install.sh`
      removes the copy's unpacked versions, launcher entry and icon, keeps the
      data folder and prints each path it removed. (R10)
- [ ] On that runner, `install.sh --uninstall` removes the package, and
      `--uninstall --purge` also removes `~/.config/bunki`. (R10)
- [ ] On a macOS CI runner, `install.sh` against local release files installs into
      `~/Applications` of a scratch home without sudo, and no file outside that
      home and `$TMPDIR` is newer than the run's start; given a tampered zip it
      exits non-zero and installs nothing; `--uninstall` removes the app. (R10,
      R15, R17)
- [ ] Run on a Linux without apt and with `uname -m` reporting `aarch64`,
      `install.sh` exits non-zero with a message naming the supported systems and
      installs nothing; the same holds on macOS with `sw_vers -productVersion`
      stubbed to report 14.7. (R10)
- [ ] `docs/install/` has one procedure per route, each linked from the README,
      each stating the supported systems and toolkit minimums, listing at least
      the questions the R11 table names for it in that order, and ending with
      the upgrade and removal the R11 table names and the data folders; no file under `docs/install/` contains
      "Actions", "artifact" or "workflow run". (R11)
- [ ] The tsuku procedure contains the R4 statements and names the tsuku release
      it needs. (R4, R11, R13)
- [ ] The README no longer says the install script installs on Linux without
      sudo. (R10, R14)
- [ ] The owner-steps document has a checklist item for every secret and variable
      the release workflow's apt and Homebrew steps read, the token's access, and
      the first tag; every secret or variable name in those steps appears in it.
      (R12)
- [ ] The tsuku procedure and the design each name tsukumogami/tsuku#2857, #2856,
      #2737 and the proposed notice change, with the interim behaviour; the recipe
      holds no literal SHA-256. (R13)
- [ ] A tsuku install of the Linux tarball whose `checksums.txt` line doesn't
      match fails and installs nothing. (R15)
- [ ] tsukumogami/bunki#31 is closed with a comment naming what resolved it, or
      updated with what remains. (R14)
- [ ] Every manual criterion above has a recorded result (pass, fail, or not run
      with its reason) in the pull request that lands its route's procedure, and
      the manual .deb check passed. (R16)

## Out of Scope

- **Code signing and notarization.** The app stays unsigned on both systems; the
  procedures name the prompts instead of removing them.
- **Self-update inside the app.** Updates come from the route (apt, Homebrew,
  tsuku) or from installing again.
- **AppImage, Flatpak and Snap**, and any system other than Ubuntu 24.04 and macOS
  15 or later.
- **The sandbox for a per-user install on Ubuntu 24.04.** Only a root-installed
  AppArmor profile makes it work there; the tsuku route takes no sudo step, so it
  runs without the sandbox and says so.
- **Creating the apt host, the signing key, secrets, the tap repository, or
  pushing a tag.** Those are the owner's (R12 says what each needs).
- **Installing the toolkit.** bunki's existing tool check still names a missing or
  old tool when it starts.
- **Desktop notifications.**

## Known Limitations

- Nobody working on this has a Mac, so the macOS routes are checked in CI where a
  runner allows it and by reading Apple's and Homebrew's documented behaviour
  otherwise. Whether Launchpad and Spotlight list an app tsuku puts in
  `~/Applications` depends on tsukumogami/tsuku#2737 and needs a person on a Mac.
- The apt repository offers only the latest release.
- When the apt signing key is rotated or expires, people who added the old key
  must fetch the new one; the apt procedure says how.
- Ubuntu on arm64 has no route: the release has no arm64 .deb or tarball, and the
  install script refuses it (R10).
- Until a tsuku release carries the changes R13 names, the tsuku route on Ubuntu
  doesn't meet R3 and R4, and its procedure sends people to the .deb meanwhile.
- The tsuku route on Ubuntu 24.04 runs bunki's renderer without Chromium's
  sandbox. bunki loads only its own bunki-core page on 127.0.0.1, which limits
  what an unsandboxed renderer is exposed to, but it is still weaker than the
  other routes.

## Decisions and Trade-offs

**Every standard route, tsuku included.** The owner settled that bunki supports
tsuku, the .deb, apt, Homebrew, a .dmg and the install script. AppImage, Flatpak
and Snap were dropped: each would need its own sandbox answer on Ubuntu 24.04 and
none is a route the people bunki is for asked for.

**Only the tsuku route runs without the sandbox.** A per-user install on Ubuntu
24.04 can start only with the sandbox off. The alternatives were a root step in
the tsuku route (tsuku runs no sudo, by design) or no tsuku route on Ubuntu. The
owner chose to allow the exception on this one route and to require that the
install says so.

**The install script installs the .deb with sudo on Ubuntu.** The script could
have kept its per-user install and turned the sandbox off, or stopped with
instructions. Installing the .deb keeps the sandbox and leaves an app that starts,
at the cost of one password prompt; the README's no-sudo line is narrowed to
macOS.

**A .dmg on macOS, beside the zips.** The zips feed the cask, the script and
tsuku; the .dmg is the route for a person who doesn't use a terminal.

**tsuku gaps are proposed in tsuku, not worked around in bunki.** Where tsuku
can't yet do what the route needs, the requirement names the tsuku change (R13).
The design decides, per gap, whether bunki can meet the requirement without it
(for example, a launcher script in the tarball instead of arguments on a launcher
entry).
