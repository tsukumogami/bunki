---
schema: design/v1
status: Planned
problem: |
  bunki's release workflow builds a .deb, a Linux tarball and two macOS zips, but
  nothing turns one tag into six working install routes. The per-user Linux
  unpack can't start Chromium's sandbox on Ubuntu 24.04, the .deb's version
  sorts a release candidate above its final release, there's no .dmg and no
  Homebrew publishing, and the tsuku route needs tsuku features that haven't
  shipped. This design settles what bunki builds, what tsuku must add and what
  only the owner can do, per route.
decision: |
  The release gains a dpkg-ordered .deb version (first '-' becomes '~'), a .dmg
  per macOS architecture from electron-builder's dmg target, and a
  `bunki-launcher` script added to the Linux tarball only, which starts bunki
  with --no-sandbox only while Ubuntu's namespace restriction is on. The install
  script installs the release .deb through apt with sudo on Ubuntu and stays per
  user on macOS. A gated `homebrew` job pushes the cask to
  tsukumogami/homebrew-tap, keeping quarantine. bunki's tsuku recipe covers Linux
  and macOS and merges once a tsuku release carries its launcher entry
  (tsuku#2857), a proposed notice field and checksum_asset on app_bundle
  (tsuku#2856), with tsuku#2737 referenced. One
  procedure per route and an owner checklist close tsukumogami/bunki#31.
rationale: |
  The .deb is the only per-machine install that keeps Chromium's sandbox on
  Ubuntu 24.04, so every route that can use it does, and the one per-user route
  decides at launch rather than at install. Using electron-builder's own targets
  and options keeps the build single, with one repack that a check pins.
  Publishing jobs stay behind owner switches, every route checks what it
  downloads, and tsuku gaps become tsuku pull requests rather than bunki
  workarounds, so nothing here needs undoing when tsuku catches up.
upstream: docs/prds/PRD-bunki-install-routes.md
decision_provenance: inline-resolved
---

# DESIGN: bunki install routes

## Status

Planned

## Context and Problem Statement

The release workflow (`.github/workflows/release.yml`) already runs, on a pushed
`v<version>` tag, a Linux job that builds `bunki_<version>_amd64.deb` and
`bunki-<version>-linux-x64.tar.gz` with electron-builder, a macOS job that builds
an arm64 and an x64 zip, a core job for the four bunki-core archives, an assets
job that pins those nine files and writes `checksums.txt`, a release job, and an
apt job gated on `vars.APT_PUBLISH`. `install.sh` installs per user on both
systems, and `packaging/homebrew/` holds a cask template and its fill script, but
nothing publishes the cask. The PRD this design answers asks for six routes fed
from that one release: tsuku on both systems, the release .deb, a signed apt
source, a Homebrew cask, a .dmg, and the install script. Each has to end with
bunki in the launcher, and each gets one written procedure.

Four technical problems stand between today's workflow and that.

**The sandbox on Ubuntu 24.04.** Ubuntu 24.04 sets
`kernel.apparmor_restrict_unprivileged_userns=1`. Chromium's namespace sandbox
then can't create a user namespace for a binary that has no AppArmor profile
granting `userns`, and Electron exits with status 133 before any JavaScript runs.
The .deb installs `/etc/apparmor.d/bunki`, which grants it, so the .deb keeps the
sandbox. Any per-user copy, which is what tsuku and today's `install.sh` produce,
has no profile and can't start unless the sandbox is turned off on its command
line (`--no-sandbox`). The PRD requires that only the tsuku route ever runs
without the sandbox, only when the restriction is on at launch, and that the
install says so when it finishes (its R4). Because the failure happens before the
app's own code runs, the decision has to be made outside the Electron main
process.

**Version ordering.** `release.yml` takes the version from the tag verbatim
(`version=${TAG#v}`), so `v0.1.0-rc.1` produces a .deb with
`Version: 0.1.0-rc.1`. dpkg reads that as upstream `0.1.0`, revision `rc.1`, which
sorts above plain `0.1.0`: an apt user on a release candidate never gets the
final release. The PRD requires the .deb version to replace the first `-` with
`~` (`0.1.0~rc.1` < `0.1.0~rc.2` < `0.1.0`) while every other file keeps the
tag's version as written (R2). The workflow's own check at `release.yml:138`
asserts the .deb version equals `BUNKI_VERSION`, so it changes too.

**New release files and publishing.** The PRD's release holds a .dmg per macOS
architecture beside the zips (R1, R9), and a Homebrew cask in
`tsukumogami/homebrew-tap` updated by the workflow for each non-prerelease
release, using SHA-256 values from that release's `checksums.txt` (R8). The
assets job pins nine files today; it will pin eleven. The cask's handling of the
quarantine attribute decides what a Homebrew user sees on first open, and the
procedure has to match whichever the cask does.

**tsuku's missing pieces.** `tsuku install tsukumogami/bunki` reads a recipe at
`.tsuku-recipes/<name>.toml` on bunki's default branch. tsuku can download the
Linux tarball and check it against `checksums.txt` today (`github_archive` with
`checksum_asset` and `install_mode = "directory"`). It can't yet write a Linux
launcher entry (tsukumogami/tsuku#2857, open), print a recipe's notice at the end
of an install (no issue yet; a step's `note` is parsed and never printed), check a
macOS app bundle against `checksums.txt` (`app_bundle` takes only a literal
SHA-256; tsukumogami/tsuku#2856), or put a real app bundle in `~/Applications`
that Launchpad and Spotlight index (it symlinks; tsukumogami/tsuku#2737). The PRD
requires that each gap is named with its issue and the bunki behaviour until it
ships, that no recipe pins a literal checksum, and that no route installs an
unchecked file (R13, R15).

The install script on Ubuntu changes meaning: the PRD requires it to install the
release .deb through apt with sudo (so the sandbox works) rather than unpack per
user, to clean up the per-user copy an earlier script left, and to refuse
unsupported systems (R10). tsukumogami/bunki#31 asked for exactly this split and
is resolved by it (R14).

## Decision Drivers

- **One release, every route (PRD R1).** Every route reads only from the tagged
  release's files, and apt serves the same .deb byte for byte.
- **The sandbox stays on everywhere but one place (R4, R6).** Only the tsuku
  route on Ubuntu, only when the namespace restriction is on, starts bunki with
  `--no-sandbox`. No other installed file carries the flag.
- **Integrity before install (R15).** tsuku and `install.sh` check against
  `checksums.txt`, Homebrew against the cask's SHA-256, apt against the repository
  signature; nothing installs an unchecked file.
- **No sudo outside the machine-wide routes (R17).** tsuku and the macOS script
  write only under the home and temporary folders.
- **tsuku gaps are proposed in tsuku, not patched around in ways that outlive
  them (R13).** A bunki-side stand-in is acceptable when it keeps working after
  tsuku ships the real feature.
- **Checked in CI before any tag (R16).** Every new file and route gets a CI check
  that runs on pull requests, using the existing `scripts/check-*.sh` and
  `packaging/*/test-*.sh` pattern.
- **Owner-only resources stay behind switches (R12).** Publishing steps read their
  secrets only when their variable is `true`, and skip with a warning naming the
  missing setting otherwise.
- **Small, reviewable changes.** Each route's change should land as its own pull
  request in bunki, with tsuku changes as their own pull requests in tsuku.
- **Keep electron-builder doing what it does.** Prefer its own targets and
  options over post-processing where they produce the required file, and
  post-process only where they can't.

## Considered Options

### Decision 1: Starting the tsuku Linux copy without the sandbox only when needed

Resolved inline.

The tsuku route on Ubuntu installs per user, so it has no AppArmor profile, and on
Ubuntu 24.04 Electron exits with status 133 before any of bunki's code runs unless
`--no-sandbox` is on its command line. The PRD allows that on this route only, only
while `kernel.apparmor_restrict_unprivileged_userns` is 1 at launch, and forbids
the flag on every other route's installed files (R4, R6).

Key assumptions:
- tsuku's `desktop_entry` (tsukumogami/tsuku#2857) can name any file the recipe
  installs as a binary, a shell script included.
- electron-builder's `linux.extraFiles` goes into both the .deb and the tarball,
  so a file meant for the tarball alone has to be added after the build.
- A kernel without the AppArmor sysctl has no such restriction, so a missing file
  means "start sandboxed".

#### Chosen: a launcher script added only to the Linux tarball

A POSIX shell script, `bunki-launcher`, sits at the top of the tarball beside the
`bunki` binary. At every launch it reads
`/proc/sys/kernel/apparmor_restrict_unprivileged_userns`; if the value is `1` it
runs `exec "$dir/bunki" --no-sandbox "$@"`, and otherwise
`exec "$dir/bunki" "$@"`. The path it reads is fixed in the script; no
environment variable can change it, so nothing at launch can force the flag on a
system where the restriction is off. The Linux build job adds it to the tarball
after electron-builder writes it, so the .deb never carries it: the job unpacks
the tarball, copies the script in with mode 0755, and repacks with `tar
--numeric-owner --owner=0 --group=0`, keeping every other entry's mode and
symlink as it was (`chrome-sandbox` included). The tsuku recipe names
`bunki-launcher` as the binary its launcher entry runs.

The check runs outside the app because the failure happens before the main
process starts. It runs at launch, not install, because the setting can change
between the two. And it works with `desktop_entry` as #2857 has it (one binary,
no arguments), staying correct if tsuku later adds arguments.

#### Alternatives Considered

**`--no-sandbox` as a launcher-entry argument.** Needs an `exec_args` option tsuku
doesn't have, and would turn the sandbox off even where the restriction is off.
Rejected because R4 requires the sandbox wherever it can run.

**Turning the sandbox off from the main process**
(`app.commandLine.appendSwitch("no-sandbox")`). Rejected: the zygote that fails
starts before the main process's code runs, so the switch comes too late.

**`ELECTRON_DISABLE_SANDBOX=1` in the launcher entry.** A desktop entry can't make
it conditional, so it has the same always-off problem, and it would need
`env`-style Exec lines tsuku doesn't write. Rejected.

**Shipping the script through `linux.extraFiles`.** Simpler build, but it puts
`--no-sandbox` into `/opt/bunki` on the .deb route, which R4's check forbids.
Rejected.

**A second electron-builder call for the tarball alone.** `desktop/package.json`
builds `--linux deb tar.gz` in one call; a second, tarball-only call with its own
`extraFiles` would add the script without a repack. It packages the app twice,
lengthening the Linux job, and the two packagings could differ in ways no check
compares, while the .deb and tarball are meant to hold the same app. Rejected in
favour of one build and a repack that `check-tar.sh` pins.

### Decision 2: The tsuku recipe and the tsuku gaps

Resolved inline.

tsuku installs `tsukumogami/bunki` from a recipe at `.tsuku-recipes/<name>.toml` on
the repository's default branch. Of what the route needs, tsuku today has the
download and checksum check for the Linux tarball; it lacks the Linux launcher
entry (tsukumogami/tsuku#2857, an open pull request), an end-of-install notice (no
issue yet), a checksum for a macOS app bundle read from `checksums.txt`
(tsukumogami/tsuku#2856), and a real app bundle in `~/Applications`
(tsukumogami/tsuku#2737). R13 requires each gap named with its interim behaviour,
no literal checksum in the recipe, and no unchecked install.

Key assumptions:
- tsuku#2857 merges in roughly its current form.
- tsuku will take a small recipe-level notice field printed after a successful
  install, also under `-y`.
- tsuku's `tools/current` link resolves an Electron app's relative resources; a CI
  check confirms it before the recipe merges.

#### Chosen: one recipe in bunki for both systems, with three tsuku pull requests

`.tsuku-recipes/bunki.toml` declares `[version] source = "github_releases"`,
`github_repo = "tsukumogami/bunki"` with the `v` prefix stripped, and two
platform-gated step sets. On Linux: `github_archive` with
`asset_pattern = "bunki-{version}-linux-x64.tar.gz"`,
`checksum_asset = "checksums.txt"`, `install_mode = "directory"`, the binary
`bunki-launcher`, and a `desktop_entry` (name "bunki", exec `bunki-launcher`, icon
`bunki.png`, category Development). On macOS: `app_bundle` with the release zip
for the machine's architecture and `checksum_asset = "checksums.txt"`, the
option the third tsuku pull request below adds, so the recipe never pins a
literal SHA-256.

The recipe merges to bunki's default branch only once a released tsuku carries
the launcher entry, the notice field and `checksum_asset` on `app_bundle`.
tsuku reads the recipe from the default branch, so merging earlier would give a
person running the one-liner an unsandboxed app with no notice and no procedure
in sight, or a recipe their tsuku can't parse. Until then the recipe and its CI
jobs live on a pull request, built against tsuku by commit, and the tsuku
procedure says the route isn't available yet.

Three tsuku pull requests add what's missing. None of them holds back bunki's
first tag:
1. A recipe `notice` field, gatable by platform, printed as the last block of a
   successful install, under `-y` too and not under `--quiet`. bunki's recipe uses
   it for the R4 statement on Linux.
2. A `startup_wm_class` option on `desktop_entry`, on top of #2857, so the dock
   groups bunki's window under its entry.
3. `checksum_asset` on `app_bundle`, which answers tsukumogami/tsuku#2856's
   open question. bunki's macOS steps use it.
tsukumogami/tsuku#2737 (a real copy instead of a symlink, so Launchpad and
Spotlight list the app) is referenced, not re-proposed.

#### Alternatives Considered

**The recipe in tsuku's own registry.** Every bunki release change would need a
tsuku review, and the recipe could fall out of step with the release files.
Rejected.

**macOS through `app_bundle` with a pinned checksum.** Forbidden by R13 and stale at
every release. Rejected.

**macOS through `github_archive` alone.** Checks the zip, but leaves the app inside
`$TSUKU_HOME` with nothing in `~/Applications`, so it fails R5. Rejected.

**Printing the sandbox notice from the launcher script at first run.** A message on
a GUI launch goes nowhere a person reads. Rejected; the tsuku procedure states it
until the notice field ships.

### Decision 3: A .deb version that sorts prereleases first

Resolved inline.

The tag's version goes into the .deb unchanged, so `0.1.0-rc.1` sorts above `0.1.0`
for dpkg (R2).

Key assumptions:
- electron-builder forwards `deb.fpm` arguments to fpm after its own, and fpm's
  last `--version` wins.

#### Chosen: compute `DEB_VERSION` once and pass it to the .deb build

The `version` job in `release.yml` (and the matching step in `ci.yml`'s desktop
job) outputs `deb_version`, the version with its first `-` replaced by `~`. The
Linux job exports it as `DEB_VERSION`, electron-builder's `deb` section passes
`fpm: ["--version", "${env.DEB_VERSION}"]` and names the file
`bunki_${env.DEB_VERSION}_amd64.deb`, and the check at `release.yml:138` and
`scripts/check-deb.sh` compare the control `Version` with `DEB_VERSION`. A CI step
runs `dpkg --compare-versions` over `0.1.0~rc.1`, `0.1.0~rc.2` and `0.1.0`. If fpm
turns out to ignore the override, the fallback is to rewrite the control file with
`dpkg-deb -R` and `dpkg-deb -b` in the same job, checked the same way.

#### Alternatives Considered

**Leave the tag's version.** Release-candidate users would never upgrade to the
final release. Rejected.

**Always repack the .deb.** Works, but adds a rebuild that has to keep the AppArmor
profile and maintainer scripts intact on every release. Kept only as the
fallback.

**Forbid prerelease tags.** Drops release candidates, which the PRD keeps.
Rejected.

### Decision 4: The .dmg and the Homebrew cask

Resolved inline.

The PRD adds a .dmg per macOS architecture (R9) and a cask the release workflow
keeps current in `tsukumogami/homebrew-tap` (R8), and leaves to this design whether
the cask clears the quarantine attribute.

Key assumptions:
- electron-builder's `dmg` target builds on the macOS runner with the ad-hoc
  identity (`identity: "-"`) the zips already use.
- A fine-grained token with contents write on the tap repository alone can push
  the cask.

#### Chosen: electron-builder's dmg target, a gated publish job, and quarantine left alone

`desktop/electron-builder.yml` adds `dmg` beside `zip` for both architectures,
named `bunki-${version}-macos-${arch}.dmg`. A new `scripts/check-dmg.sh` attaches
each image with `hdiutil attach -readonly`, checks that it holds `bunki.app` and an
`Applications` link, and runs `check-zip.sh`'s checks (signature, architecture,
bundled bunki-core, Electron fuses) on the app inside. A new `homebrew` job in
`release.yml` runs after `release`, only for tags without `-`, and only when
`vars.HOMEBREW_PUBLISH == 'true'` and `secrets.HOMEBREW_TAP_TOKEN` is set;
otherwise it prints a `::warning::` naming what's missing and exits 0. It fills
`packaging/homebrew/bunki.rb` with `update-cask.sh` from the release's
`checksums.txt`, clones the tap with the token, writes `Casks/bunki.rb`, and pushes
one commit. The cask has no `postflight` touching the quarantine attribute, so a
Homebrew install meets the same Open Anyway steps as the .dmg, and the Homebrew
procedure says so.

#### Alternatives Considered

**`hdiutil create` in a workflow step.** Rebuilds what the target already does.
Rejected.

**Clearing quarantine in a `postflight`.** Gives a prompt-free first open, but hides
Gatekeeper from people whose package manager keeps it on purpose, and Homebrew has
been removing ways to skip it. Rejected in favour of documenting one prompt.

**Updating the cask by hand after each release.** R8 forbids it. Rejected.

### Decision 5: The install script on Ubuntu

Resolved inline.

The PRD requires the script to install the release .deb through apt with sudo on
Ubuntu, clean up the per-user copy an earlier script left, and refuse unsupported
systems (R10).

Key assumptions:
- The script can find the .deb's file name in `checksums.txt` (the line ending in
  `_amd64.deb`), so it needn't compute the `~` mapping itself.

#### Chosen: check, download, verify, then `sudo apt-get install ./file.deb`

On Linux, before downloading anything, `install.sh` requires `uname -m` to be
`x86_64`, `apt-get` on `PATH`, and `sudo -v` to succeed; otherwise it stops with a
message naming the supported systems or the need for sudo. It downloads
`checksums.txt` into a private directory from `mktemp -d` (mode 0700), requires
exactly one line ending in `_amd64.deb`, downloads that .deb into the same
directory, checks the SHA-256, prints that it is about
to ask for an administrator password, and runs
`sudo apt-get install -y ./bunki_<deb-version>_amd64.deb`. After that succeeds,
it removes an earlier per-user copy (`$XDG_DATA_HOME/bunki/<versions>` and
`current`, `applications/bunki.desktop`, the hicolor icon) and prints each path,
keeping `~/.config/bunki`. `--uninstall` runs `sudo apt-get remove -y bunki`,
`--purge` adds `~/.config/bunki`. The macOS branch keeps its per-user install and
gains a `sw_vers -productVersion` check for 15 or later.

#### Alternatives Considered

**Keep the per-user unpack and add `--no-sandbox`.** A second unsandboxed route,
against R4. Rejected.

**Stop on Ubuntu and point to the docs.** The README's one-liner would stop
installing anything on Ubuntu. Rejected.

**`dpkg -i`.** Doesn't pull in the .deb's dependencies. Rejected.

### Decision 6: Where the procedures and owner steps live

Resolved inline. (Found while writing the architecture; no alternative needed
research.)

#### Chosen: `docs/install/<route>.md` per route and `docs/release/owner-setup.md`

Six procedures (`tsuku.md`, `deb.md`, `apt.md`, `homebrew.md`, `dmg.md`,
`install-script.md`) replace `docs/install/macos.md` and `docs/install/ubuntu.md`;
the README links each. The owner checklist goes in one file beside the release
notes, not in `packaging/apt/README.md`, because it covers apt, Homebrew and the
first tag together.

#### Alternatives Considered

**One procedure per system.** Mixes routes with different prompts in one page,
which R11 rules out. Rejected.

**Owner steps spread across `packaging/*/README.md`.** Splits one checklist across
three files. Rejected.

## Decision Outcome

One tag still produces one release, now with eleven files plus
`checksums.txt`: the .deb under a dpkg-ordered version, the Linux tarball carrying `bunki-launcher`, two zips, two .dmg images,
the four bunki-core archives and `install.sh`. Every route reads from it.

On Ubuntu, the .deb is the sandboxed install, and three routes end in it: the
downloaded .deb, the apt repository the existing `apt` job publishes, and the
install script, which now installs the .deb with sudo. The tsuku route is the one
per-user install; its launcher entry runs `bunki-launcher`, which turns the sandbox
off only while the namespace restriction is on, and the flag exists in no other
route's files. On macOS, the zips feed Homebrew and the install script, the .dmg
serves people who don't use a terminal, and Homebrew keeps quarantine so its
procedure names the same Open Anyway steps as the .dmg.

tsuku's part is one recipe in bunki for both systems that merges once a tsuku
release carries #2857, the notice field and `checksum_asset` on `app_bundle`;
until then the tsuku procedure says so and points elsewhere. Nothing in bunki pins a checksum or works around
tsuku in a way that has to be removed later: `bunki-launcher` stays useful after
tsuku can pass arguments, because the decision it makes depends on the system at
launch.

tsukumogami/bunki#31 asked for a per-user install that starts on Ubuntu 24.04 and
for docs per route. This design answers it by moving the script to the .deb,
keeping the one per-user route (tsuku) working with a conditional, announced
sandbox exception, and writing a procedure per route. The documentation pull
request closes the issue with a comment naming those changes.

## Solution Architecture

### Overview

The work splits into release changes (new and renamed files, publishing), route
code (`bunki-launcher`, `install.sh`, the recipe, the cask), checks in CI for each,
documents, and proposed tsuku changes. The release workflow stays the only place
release files are made; every route consumes them.

### Per-route summary

| Route | What bunki builds | What tsuku must add | Owner steps |
|---|---|---|---|
| tsuku, Ubuntu | `bunki-launcher` in the tarball; `.tsuku-recipes/bunki.toml` (Linux steps), merged once a tsuku release has the launcher entry and notice; a CI install of the recipe against CI-built files | launcher entry (tsukumogami/tsuku#2857), recipe notice field (new pull request), `startup_wm_class` (new, optional) | none |
| tsuku, macOS | the recipe's macOS steps, once tsuku can check the zip | `checksum_asset` on `app_bundle` (tsukumogami/tsuku#2856); a real copy in `~/Applications` (tsukumogami/tsuku#2737) | none |
| .deb | `DEB_VERSION` mapping; check-deb updates | nothing | the first tag |
| apt | a CI test serving a test-key repository over HTTP and fetching `bunki-archive-keyring.gpg` from it | nothing | bucket and HTTPS address, signing key, `APT_GPG_PRIVATE_KEY`, `APT_S3_ACCESS_KEY_ID`, `APT_S3_SECRET_ACCESS_KEY`, `APT_S3_ENDPOINT`, `APT_S3_BUCKET`, `APT_PUBLISH=true` |
| Homebrew | the `homebrew` publish job; CI cask install, uninstall and wrong-SHA checks | nothing | create `tsukumogami/homebrew-tap`, a token with contents write on it as `HOMEBREW_TAP_TOKEN`, `HOMEBREW_PUBLISH=true` |
| .dmg | the dmg target; `scripts/check-dmg.sh` | nothing | the first tag |
| install script | the Ubuntu .deb branch, old-copy removal, refusals, macOS version check | nothing | the first tag |

### Components

- **`.github/workflows/release.yml`.** The `version` job adds the `deb_version`
  output. The `linux` job builds with `DEB_VERSION` set, then runs
  `desktop/scripts/add-launcher.sh` to add `bunki-launcher` to the tarball
  (Decision 1's repack) before `check-tar.sh` runs at `release.yml:137` and
  before checksums are taken. The `macos` job builds zip and dmg. The `assets`
  job pins eleven files. A new `homebrew` job follows `release`. The `apt` job
  keeps building the name from `BUNKI_VERSION`; that is correct only because it
  skips tags containing `-`, the only tags where `DEB_VERSION` differs, and a
  comment there says so. The `homebrew` job relies on the same skip.
- **`.github/workflows/ci.yml`.** The `desktop` job builds the same way, its
  `deb=` output (line 285) uses `DEB_VERSION`, and it runs the new checks; the
  `desktop-macos` job runs `check-dmg.sh` and the cask checks.
- **`desktop/linux/bunki-launcher`.** The script from Decision 1, about ten lines,
  `set -eu`, resolving its own folder with `dirname "$(readlink -f "$0")"`.
  `desktop/linux/bunki.desktop.in` and its `extraFiles` entry go away, since no
  route writes a launcher entry from the tarball any more (tsuku writes its own).
- **`desktop/electron-builder.yml`.** `deb.fpm` and `deb.artifactName` use
  `DEB_VERSION`; `mac.target` adds `dmg` for both architectures with
  `dmg.artifactName: bunki-${version}-macos-${arch}.${ext}`.
- **`desktop/scripts/check-deb.sh`, `check-tar.sh`, `check-zip.sh`, new
  `check-dmg.sh`, new `check-launcher.sh`.** check-deb asserts `Version` equals
  `DEB_VERSION` and that no file under `/opt/bunki` contains `no-sandbox` or
  `ELECTRON_DISABLE_SANDBOX`. check-tar asserts `bunki-launcher` is present with
  mode 0755 and that `chrome-sandbox` and every other entry keep the modes and
  symlinks electron-builder wrote. check-zip gains an app-folder mode that
  check-dmg calls on the mounted image's app, and both assert the app holds no
  `no-sandbox` or `ELECTRON_DISABLE_SANDBOX` string; the cask test greps the cask
  for the same. check-launcher copies the script into a scratch folder with its
  sysctl path rewritten by `sed` to a test file holding `1`, `0` or nothing, runs
  it against a stub `bunki`, and checks the arguments the stub received; the
  shipped script has no test hook.
- **`install.sh` and `packaging/test-install.sh`.** Decision 5's Linux branch,
  refusals and macOS version check; the test runs in the Ubuntu and macOS CI jobs
  against local release files (`BUNKI_RELEASE_BASE` pointing at a local server,
  as the test does today), including a tampered file, no sudo, an old per-user
  copy, `--uninstall`, `--purge`, and a stubbed `uname`/`sw_vers`.
- **`packaging/homebrew/`.** `update-cask.sh` reads `checksums.txt`; a new
  `publish-cask.sh` clones the tap and pushes; `test-update-cask.sh` gains
  `brew style`, `brew audit --cask`, a local-tap install and uninstall, and a
  wrong-SHA install that must fail.
- **`packaging/apt/test-repo.sh`.** Serves the built repository with
  `python3 -m http.server`, fetches the keyring from
  `<address>/bunki-archive-keyring.gpg`, adds the source as the apt procedure
  says, installs, upgrades from a newer build, and refuses a repository signed
  with another key.
- **`.tsuku-recipes/bunki.toml`** and a CI job that, with a tsuku built from the
  branch carrying #2857 and the notice field, installs it against CI-built files
  under a scratch `TSUKU_HOME`, checks the launcher entry and the notice, then
  runs `tsuku remove`. The recipe merges to `main` only once a released tsuku
  carries both (Decision 2).
- **Documents.** `docs/install/{tsuku,deb,apt,homebrew,dmg,install-script}.md`,
  `docs/release/owner-setup.md`, README links and its no-sudo line narrowed to
  macOS; `docs/install/macos.md` and `ubuntu.md` removed.

### Key Interfaces

- **`bunki-launcher` contract.** Arguments pass through unchanged. Reads
  `/proc/sys/kernel/apparmor_restrict_unprivileged_userns`, a path no variable
  overrides; exactly `1` adds `--no-sandbox` as the first argument; anything
  else, or an unreadable file, adds nothing. Exit status is `bunki`'s.
- **Release file names.** `bunki_${DEB_VERSION}_amd64.deb`,
  `bunki-${VERSION}-linux-x64.tar.gz`, `bunki-${VERSION}-macos-{arm64,x64}.zip`,
  `bunki-${VERSION}-macos-{arm64,x64}.dmg`,
  `bunki-core_${VERSION}_{linux,darwin}_{amd64,arm64}.tar.gz`, `install.sh`,
  `checksums.txt`. `install.sh`, the recipe and the cask build URLs only under
  `https://github.com/tsukumogami/bunki/releases/`.
- **Workflow switches.** `vars.APT_PUBLISH`, `vars.HOMEBREW_PUBLISH`;
  `secrets.HOMEBREW_TAP_TOKEN` plus the existing apt secrets. Both publishing jobs
  skip prerelease tags.
- **Proposed tsuku recipe field.** `[metadata] notice = { text = "...", when = { os = ["linux"] } }`
  (exact shape is tsuku's call in its pull request).

### Data Flow

A pushed tag runs `version` (version and deb_version), then `linux`, `macos` and
`core` in parallel, then `assets`, which checks the eleven names and writes
`checksums.txt`, then `release`, which publishes them. After `release`, `apt`
publishes the .deb to the bucket and `homebrew` pushes the cask, each only if
switched on. Routes read the release: tsuku reads the recipe from the default
branch and the tarball plus `checksums.txt` from the release; the script reads
`releases/latest/download/install.sh`, then `checksums.txt` and its file;
Homebrew reads the cask from the tap and the zip from the release; apt reads the
bucket.

## Implementation Approach

### Phase 1: Release files

The .deb version mapping, `bunki-launcher` in the tarball with its checks, and
the .dmg target with `check-dmg.sh`, each with the `assets` job's file list
updated. Everything else reads these names, so they come first.

Deliverables:
- `release.yml` and `ci.yml` version and build changes; `electron-builder.yml`
- `desktop/linux/bunki-launcher`, `scripts/add-launcher.sh`,
  `scripts/check-launcher.sh`, `check-deb.sh`, `check-tar.sh`
- `scripts/check-dmg.sh`

### Phase 2: Install script on Ubuntu

The .deb branch, the old-copy cleanup, the refusals and the macOS version check,
with their tests. Depends on Phase 1's .deb name.

Deliverables:
- `install.sh`, `packaging/test-install.sh`, the README's no-sudo line

### Phase 3: Publishing

The Homebrew job and its checks, and the apt CI test over HTTP. Depends on Phase
1's file names.

Deliverables:
- `release.yml` `homebrew` job, `packaging/homebrew/publish-cask.sh`,
  `test-update-cask.sh`
- `packaging/apt/test-repo.sh` changes

### Phase 4: tsuku route

The recipe and its CI job in bunki; the notice field and `startup_wm_class` pull
requests in tsuku, and a pull request for #2856's `checksum_asset`, which the
recipe's macOS steps use.

Deliverables:
- `.tsuku-recipes/bunki.toml`, CI job
- tsuku pull requests (notice field; `startup_wm_class`; `app_bundle`
  `checksum_asset`)

### Phase 5: Procedures and owner steps

Six procedures, the owner checklist, README links, removal of
`docs/install/macos.md` and `docs/install/ubuntu.md`, and the closing comment on tsukumogami/bunki#31. Manual check results
(R16) are recorded in this pull request.

Deliverables:
- `docs/install/*.md`, `docs/release/owner-setup.md`, `README.md`

## Security Considerations

**Downloaded files.** Every route installs files it downloads, so each checks
them before installing and installs nothing on a mismatch. tsuku and
`install.sh` compare SHA-256 against the release's `checksums.txt`; Homebrew
compares against the SHA-256 the `homebrew` job copied into the cask from that
same file; apt verifies the repository's signature with the key the procedure
fetches over HTTPS from `<address>/bunki-archive-keyring.gpg`. A CI check asserts
that `install.sh`, the recipe and the cask build download URLs only under
`https://github.com/tsukumogami/bunki/releases/`. `bunki-launcher` reads one
sysctl file at a fixed path and passes its arguments through as `"$@"`; it
evaluates nothing, and no variable can redirect the file it reads, so nothing
in a launch environment can force `--no-sandbox` where the restriction is off.

`install.sh` keeps its test overrides (`BUNKI_DOWNLOAD_BASE`,
`BUNKI_RELEASE_BASE`, and `file://` for a local base). They let whoever sets the
environment choose the files, and with sudo in the path that now reaches root.
Someone who controls the environment of the person running the script already
controls what that person runs (`PATH`, `sudo` itself), so the overrides don't
widen that. The script still refuses any base that isn't `https://` or
`file://`, and prints the base it is using when an override is set, so a
redirected install is visible. The .deb is downloaded into a `mktemp -d` folder
(mode 0700) and installed from there, so another local user can't swap it
between the checksum and `apt-get`.

Residual risk: `checksums.txt` comes from the same workflow run as the files it
covers. It catches corruption and tampering in transit or on a mirror, not a
compromised release workflow. The apt route is the only one with an independent
signing key. Signing and notarization, which would close this, are out of scope.

**Elevated permissions.** The install script on Ubuntu now runs
`sudo apt-get install` on a downloaded .deb, and it reaches people through
`curl | bash`. sudo is used only for `apt-get install` and `apt-get remove` of
bunki, on a .deb that has already passed its checksum, and the script prints a
line before the password prompt. The install-script procedure shows how to
download `install.sh` and read it before running it. The .deb's AppArmor profile
and maintainer scripts don't change. The tsuku route and the macOS script never
run sudo and write only under the home and temporary folders, which CI checks.

**The unsandboxed tsuku copy.** On Ubuntu 24.04 the tsuku-installed app runs its
renderer without Chromium's sandbox, so a compromised renderer isn't contained.
bunki loads only its own bunki-core page on 127.0.0.1 and no remote content,
which limits what can reach the renderer, but the exposure is real. It's limited
to that one route, only while the namespace restriction is on, and the person is
told at install and in the procedure, with the .deb named as the sandboxed
alternative. No other route's files contain `--no-sandbox`, which CI checks on
the .deb, the zips, the .dmg images and the cask. The recipe reaches `main` only
once tsuku prints the notice, so the route is never live without it.

The controls that keep remote content out of the renderer already exist and
aren't changed here: the window blocks navigation away from bunki-core's page
(`will-navigate`) and refuses new windows (`setWindowOpenHandler`) in
`desktop/src/main/window.ts`, bundled pages carry a `default-src 'none'`
Content-Security-Policy, and bunki-core rejects data requests without the
per-launch `X-Bunki-Credential` header (`core/internal/guard`), so another local
user or a web page can't drive it. The PRD accepted the unsandboxed route
(its R4); these controls are what that acceptance rests on, and the owner sees
the trade in the PRD and in the tsuku procedure.

**Publishing credentials.** `HOMEBREW_TAP_TOKEN` can push to
`tsukumogami/homebrew-tap`, so whoever holds it can change what every Homebrew
install fetches. It is a fine-grained token with contents write on that one
repository, read only by the `homebrew` job, which runs only for non-prerelease
tags after the release is published. It is passed to git through
`http.extraheader` from an environment variable, never in a clone URL, so it
doesn't land in logs or `.git/config`. The owner checklist names its scope and
says to set an expiry. The apt signing key stays in `APT_GPG_PRIVATE_KEY`, read
only by the `apt` job; the checklist says how to rotate it and the apt procedure
says how people fetch the new key.

**The recipe's source.** tsuku reads bunki's recipe from the default branch, so
anyone who can merge to `main` changes what tsuku installs, the same as for
`install.sh`. Branch protection and review on `main` cover both. tsuku asks once
before trusting a new source; `-y` skips that question, and the tsuku procedure
says so.

**The build itself.** Tag names reach shell steps, and the `version` job already
refuses a tag that doesn't match its version pattern; the new `deb_version`
output and the `homebrew` job take the version from that job's output through
`env`, not by interpolating the tag into `run:` lines. The new job pins its
actions by commit SHA like the existing jobs, and the build keeps using the
lockfiles it uses today. The dmg target and the `fpm` argument add no new
dependency.

**Data.** None of the routes sends user data anywhere. `--purge` deletes local
data folders only when asked.

## Consequences

### Positive

- One tag feeds six routes, and each route's file has a CI check before any tag.
- The sandbox stays on for every install except one, and that one says so.
- The install script on Ubuntu leaves an app that starts, which closes the gap
  tsukumogami/bunki#31 reported.
- Release-candidate users on apt move to the final release.

### Negative

- The Ubuntu install script now asks for a password, where it used to run without
  sudo.
- The tsuku route doesn't work on Ubuntu until a tsuku release carries the launcher
  entry and the notice, and not at all on macOS until #2856 ships.
- Without `startup_wm_class`, the dock may show bunki's window under a generic
  icon on the tsuku route.
- The tarball is repacked after electron-builder writes it, one more step that can
  drift from what electron-builder would produce.
- A Homebrew user meets the Open Anyway prompt on first open.

### Mitigations

- The script prints a line before the password prompt, and its procedure explains
  why the .deb needs it; macOS keeps the no-sudo install.
- The tsuku procedure names the tsuku releases it needs and points to the .deb,
  Homebrew or the script meanwhile.
- The `startup_wm_class` pull request is small and proposed with the rest.
- `check-tar.sh` pins the repacked tarball's layout, so drift fails CI.
- The Homebrew and .dmg procedures show the Open Anyway steps.
