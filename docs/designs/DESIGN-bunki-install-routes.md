---
schema: design/v1
status: Draft
problem: |
  bunki's release workflow builds a .deb, a Linux tarball and two macOS zips, but
  nothing turns one tag into six working install routes. The per-user Linux
  unpack can't start Chromium's sandbox on Ubuntu 24.04, the .deb's version
  sorts a release candidate above its final release, there's no .dmg and no
  Homebrew publishing, and the tsuku route needs tsuku features that haven't
  shipped. This design settles what bunki builds, what tsuku must add and what
  only the owner can do, per route.
upstream: docs/prds/PRD-bunki-install-routes.md
---

# DESIGN: bunki install routes

## Status

Draft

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

Not written yet: a later /design phase replaces this line.

## Decision Outcome

Not written yet: a later /design phase replaces this line.

## Solution Architecture

Not written yet: a later /design phase replaces this line.

## Implementation Approach

Not written yet: a later /design phase replaces this line.

## Security Considerations

Not written yet: a later /design phase replaces this line.

## Consequences

Not written yet: a later /design phase replaces this line.
