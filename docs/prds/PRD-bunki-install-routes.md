---
schema: prd/v1
status: Draft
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
upstream: docs/briefs/BRIEF-bunki-install-routes.md
---

# PRD: bunki install routes

## Status

Draft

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
route they use for other software, follows one short procedure written for that
route, and opens bunki from their launcher afterwards. Nothing about the unsigned
app surprises them, because the procedure names each question the system asks.

Every route installs the same tagged release, so a version number identifies what
anyone is running. The routes that install for the whole machine keep Chromium's
sandbox. The tsuku route on Ubuntu 24.04 is the one exception, and it tells the
person so when it finishes. The apt route brings later versions with a normal
upgrade.

For the maintainer, pushing one tag is the whole release. The setup only the owner
can do (the apt host and signing key, the Homebrew tap repository) is written down
once, precisely enough to carry out without rediscovering it.

## User Stories

**US1. tsuku on either system.** As a developer who manages tools with tsuku on
Ubuntu 24.04 or macOS, I want `tsuku install tsukumogami/bunki` to be the only
command I run, with no sudo, so that bunki is in my launcher afterwards like the
other tools tsuku gives me. On Ubuntu, the last lines of the install tell me the
app runs without Chromium's sandbox there and why.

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

**US7. The maintainer's first release.** As the maintainer, having done the owner
setup the docs list, I want to push one version tag and have every route above
install that version, so that a release is one step.

## Requirements

Terms used below. The **toolkit** is niwa, koto, shirabe and Claude Code. A
**route** is one of the six install methods R3 to R10 describe. The **release** is
the GitHub release a pushed tag `v<version>` produces. A **launcher** is the macOS
Applications folder, Launchpad and Spotlight, or the Ubuntu app grid. The
**namespace restriction** is Ubuntu's
`kernel.apparmor_restrict_unprivileged_userns=1`, on by default in 24.04.

### Functional

**R1. One release feeds every route.** Pushing a tag `v<version>` produces one
release holding every file a route reads: the .deb for amd64, the Linux tarball
for x64, a .dmg and a zip for each of macOS arm64 and x64, the bunki-core
archives, `install.sh`, and one `checksums.txt` listing the SHA-256 of every other
file. No route downloads a file from anywhere but that release, except the apt
route, which reads the same .deb from the apt host (R7).

**R2. Prerelease versions sort below the final version.** A tag with a prerelease
suffix (`v0.1.0-rc.1`) gives a .deb whose package version dpkg orders below the
final version's (`0.1.0`), so a machine that installed a release candidate
upgrades to the final release. The file names keep the tag's version as written.

**R3. tsuku route, Ubuntu 24.04.** On an Ubuntu 24.04 desktop with tsuku
installed, `tsuku install tsukumogami/bunki` installs the release's Linux tarball
for the current user, with no sudo and no other command. Afterwards bunki is in
the app grid under the name "bunki" with its icon, and opening it from there shows
bunki's window. tsuku's own one-time question about installing from a source not
yet registered is allowed; `-y` skips it.

**R4. Sandbox policy for the tsuku route.** The app installed by R3 runs without
Chromium's sandbox only when the namespace restriction is on, and with it
otherwise. When the install finishes, tsuku prints a notice saying that bunki
installed this way runs without Chromium's sandbox on this system, why, and which
route keeps it (the .deb, R6). No other route starts bunki without the sandbox.

**R5. tsuku route, macOS.** On macOS 15 or later with tsuku installed, `tsuku
install tsukumogami/bunki` installs the release's zip for the machine's
architecture for the current user, with no sudo and no other command, and bunki
then opens from the Applications folder in the person's home, Launchpad and
Spotlight without a Gatekeeper prompt.

**R6. Release .deb route.** On Ubuntu 24.04, `sudo apt install
./bunki_<version>_amd64.deb` with the release's .deb installs bunki under
`/opt/bunki` with its AppArmor profile, puts bunki in the app grid, and the app
runs with Chromium's sandbox on while the namespace restriction is on.

**R7. Signed apt repository route.** The release workflow can publish the
release's .deb to a signed apt repository at an address the docs name. After a
person adds the source and its signing key as the apt procedure says, `sudo apt
install bunki` installs the same package R6 installs, and once a later release is
published `sudo apt upgrade` brings it. apt rejects the repository if its
signature doesn't verify. The publishing stays off until the owner turns it on
(R12).

**R8. Homebrew route.** A cask `bunki` in the tap repository
`tsukumogami/homebrew-tap` (`Casks/bunki.rb`) installs the release's zip for the
machine's architecture, checked against its SHA-256, into `/Applications`, so that
`brew install --cask tsukumogami/tap/bunki` installs bunki and `brew upgrade`
moves it to a later release. After a release is published, the cask is updated to
that release's version and checksums by the release workflow, without a hand edit,
once the owner has supplied the tap and its token (R12). The cask declares the
macOS minimum in a form current Homebrew accepts without a deprecation warning.

**R9. Disk image route.** Each release carries a .dmg for macOS arm64 and one for
x64. Opening one shows bunki and a link to Applications; dragging bunki onto the
link installs it, and it opens from Launchpad after the first-open steps the macOS
procedure names. CI checks each .dmg the way it checks each zip (signature,
architecture, contents).

**R10. Install script route.** The one-line command in the README fetches the
release's `install.sh` and runs it.
- On Ubuntu it downloads the release's .deb, checks it against `checksums.txt`,
  installs it through apt with sudo, and leaves bunki as R6 does. It refuses a .deb
  that doesn't match and installs nothing.
- On macOS it installs per user into `~/Applications` without sudo, as it does
  today.
- On an earlier copy installed per user by an older script on Linux, it tells the
  person how to remove that copy.
- Its uninstall option removes what that system's branch installed.

**R11. One procedure per route.** `docs/install/` holds one procedure per route
(tsuku, .deb, apt, Homebrew, .dmg, install script), linked from the README, each
starting from the release rather than from a CI run. Each names, in order, every
question the system asks on that route (password prompts, apt's confirmation,
Gatekeeper's block and Open Anyway, tsuku's source question), names the minimum
versions of the toolkit and of the system, and ends with how to uninstall and
which folders hold bunki's own files. The tsuku procedure states the sandbox
exception of R4. The CI-download guides are removed or replaced.

**R12. Owner steps written down.** The repository documents each step only the
owner can take, with exactly what it needs: for apt, the bucket or host, the
public address, the signing key and where its public half is published, and the
names of every secret and variable the release workflow reads including
`APT_PUBLISH`; for Homebrew, the tap repository and the token the release
workflow uses to update it, with its minimum permissions; and the first tag. No
route's code path depends on a secret being present except the apt and Homebrew
publishing steps, which skip with a visible message when theirs is missing.

**R13. tsuku changes proposed, not assumed.** Where the tsuku route needs tsuku
to do something it can't do in a released version (a Linux launcher entry,
tsukumogami/tsuku#2857; a real app bundle in `~/Applications` that Launchpad and
Spotlight list, tsukumogami/tsuku#2737; reading a checksum from a release's
checksums file, tsukumogami/tsuku#2856; printing a recipe's notice at the end of
an install), the work names the tsuku change, its state, and what bunki's recipe
does until it ships. bunki's recipe never pins a single release's checksum by hand
edit.

**R14. bunki#31 resolved.** tsukumogami/bunki#31 is closed by this work, or
updated to say exactly what remains and where it's tracked.

### Non-functional

**R15. Integrity.** Every route checks what it downloads before installing it:
tsuku and the install script against the release's `checksums.txt`, Homebrew
against the SHA-256 in the cask, apt against the repository's signature. No route
asks the person to turn a check off.

**R16. Checked before the tag.** Every route that can run on a CI runner is
exercised by CI against the files CI builds, before any tag: the .deb install and
start, the install script on both systems against a local copy of the release
files including a tampered file, the .dmg check, the apt repository build with a
test key, the cask fill from a checksums file, and the tsuku recipe's parse and
the Linux launcher script. A final manual walk of the Ubuntu routes runs on an
Ubuntu 24.04 desktop from CI artifacts before the first tag.

**R17. No sudo outside the system-wide routes.** The tsuku route on both systems
and the install script on macOS never run sudo or write outside the person's home
directory.

## Acceptance Criteria

- [ ] A tag push in a fork or a dry run of the release workflow produces a release
      whose file list matches R1, and every file but `checksums.txt` appears in
      `checksums.txt` with its SHA-256. (R1)
- [ ] For tag `v0.1.0-rc.1`, `dpkg --compare-versions <deb version> lt 0.1.0`
      succeeds, and the file name contains `0.1.0-rc.1`. (R2)
- [ ] On an Ubuntu 24.04 desktop with the namespace restriction on, after `tsuku
      install tsukumogami/bunki` and no other command, bunki is in the app grid
      and opening it shows bunki's window; the install ran no sudo. (R3, R17)
- [ ] The same install's last output lines contain the sandbox notice of R4. (R4)
- [ ] On a Linux machine with the namespace restriction off, the tsuku-installed
      app starts with its sandbox on (no `--no-sandbox` in its command line). (R4)
- [ ] The tsuku recipe in bunki installs the latest release on both systems with
      no edit to the recipe after the release is published. (R13)
- [ ] On macOS 15, after `tsuku install tsukumogami/bunki`, bunki is in
      `~/Applications` and opens with no Gatekeeper prompt; whether Launchpad and
      Spotlight list it is checked by a person on a Mac and recorded against
      tsukumogami/tsuku#2737. (R5)
- [ ] On a clean Ubuntu 24.04 install with the namespace restriction on, `sudo apt
      install ./bunki_<version>_amd64.deb` installs `/opt/bunki`, the AppArmor
      profile is loaded, and the running app's renderer processes are sandboxed
      (`chrome://sandbox` or the process's namespace shows it). (R6)
- [ ] In CI, an apt repository built from the .deb with a key made for the run is
      added as a source, `apt install bunki` succeeds, a second build with a newer
      version upgrades it, and a repository signed with a different key is
      refused. (R7, R15)
- [ ] The release workflow's apt and Homebrew publishing steps each skip with a
      message naming the missing setting when it isn't configured, and the rest of
      the release still publishes. (R7, R8, R12)
- [ ] `brew style` and `brew audit` on the filled cask report no error or
      deprecation for its macOS requirement, and the filled cask's URLs and
      SHA-256 values match the release's `checksums.txt`. (R8)
- [ ] CI checks each .dmg's signature, architecture and contents and fails a .dmg
      holding the wrong architecture. (R9)
- [ ] On Ubuntu 24.04 in CI, `install.sh` against local release files installs the
      .deb through apt and the installed app starts; given a tampered .deb it exits
      non-zero and installs nothing. (R10, R15)
- [ ] On macOS in CI, `install.sh` installs into `~/Applications` of a scratch
      home without sudo. (R10, R17)
- [ ] `docs/install/` has one procedure for each of the six routes, each linked
      from the README, each listing its prompts, minimum versions and uninstall
      steps; no install document mentions downloading from a CI run. (R11)
- [ ] The README no longer says the install script installs on Linux without
      sudo. (R10, R14)
- [ ] The owner-steps document names every secret and variable the release
      workflow reads, and every name it lists appears in the workflow. (R12)
- [ ] tsukumogami/bunki#31 is closed with a comment naming what resolved it, or
      updated with what remains. (R14)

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
