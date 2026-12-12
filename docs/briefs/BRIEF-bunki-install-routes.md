---
schema: brief/v1
status: Draft
problem: |
  Nobody can install bunki Desktop from a release yet: no tag has been pushed, the
  install guides walk through CI downloads that need a GitHub sign-in and expire,
  and the routes people already use on Ubuntu 24.04 and macOS either don't exist
  or, like the one-line script on Ubuntu 24.04, finish cleanly and leave a dead app.
outcome: |
  A person on Ubuntu 24.04 or macOS installs bunki the way they already install
  software (tsuku, the .deb or apt, Homebrew or a .dmg, or the install script),
  follows one short written procedure for that route, and opens bunki from the
  launcher. Every route installs the same tagged release.
---

# BRIEF: bunki install routes

## Status

Draft

## Problem Statement

bunki Desktop can be built and packaged, but it can't be installed by anyone who
doesn't follow its CI. No version has ever been tagged, so the release page is
empty. The two install guides, one per system, start from a CI run's downloads,
which need a GitHub sign-in and disappear after 14 days. A person who wants to try
bunki has to find a workflow run, download its files and unpack them by hand.

The routes people reach for first don't help. On Ubuntu the habit is a package
manager or a downloaded .deb; on macOS it's Homebrew or a disk image dragged to
Applications; the people bunki is for also use tsuku, the toolkit's own installer.
None of these offers bunki today. The one route that exists for both systems, the
install script, makes things worse on Ubuntu 24.04: it exits without error and
writes a launcher entry, but the app it unpacked per user can't start Chromium's
sandbox under that release's default AppArmor rules, so clicking the entry does
nothing at all. The README still says that script installs on Linux without sudo,
and tsukumogami/bunki#31 records that the claim is false there.

Each route also asks something different of a person installing an unsigned app.
macOS blocks a browser-downloaded app until it's allowed in System Settings, while
a file fetched by a command-line tool opens without asking; Ubuntu asks for an
administrator password for anything installed system-wide. Nothing written today
tells a person which of these they'll meet on the route they picked.

## User Outcome

A person on Ubuntu 24.04 or macOS who already has the toolkit picks the install
route they use for other software, reads one short procedure written for that
route, runs it, and then finds bunki in their launcher and opens it like any other
app. The procedure names every question the system asks on the way, so nothing
about an unsigned app comes as a surprise.

Every route delivers the same tagged release, so a bug report says a version, not
a CI run. The routes that install for the whole machine keep Chromium's sandbox.
The tsuku route on Ubuntu 24.04, which installs per user, is the one route that
runs without it, and the install tells the person so when it finishes rather than
leaving them to find out. A person who installs from an apt source gets later
versions through their normal upgrades.

For the maintainer, pushing one tag is what makes a version available everywhere;
the steps only the owner can take, such as standing up the apt host and the
Homebrew tap, are written down once and don't have to be rediscovered.

## User Journeys

### A tsuku user installs on either system

A developer who manages their tools with tsuku runs `tsuku install
tsukumogami/bunki` on Ubuntu 24.04 or macOS. No sudo, no second command. When it
finishes, bunki is in the launcher; on Ubuntu the last lines say the app runs
without Chromium's sandbox there and why. This journey validates that the
toolkit's own installer is a complete route and that the one sandbox exception is
stated, not hidden.

### An Ubuntu user installs the .deb or adds the apt source

A developer on Ubuntu 24.04 downloads the release's .deb and installs it with apt,
or adds bunki's signed apt source once and runs `sudo apt install bunki`. Either
way bunki lands system-wide with its sandbox working, and on the apt route a later
`apt upgrade` brings the next version. This journey validates the routes that
trade one administrator password for the sandbox.

### A macOS user installs with Homebrew or a disk image

A developer on macOS runs `brew install --cask tsukumogami/tap/bunki`, or
downloads the .dmg in a browser, opens it and drags bunki to Applications. The
written procedure says exactly what the first open asks for on each path, since a
browser download meets Gatekeeper and a Homebrew install may not. This journey
validates the two routes a Mac user expects, including the one that needs no
terminal.

### Anyone runs the install script

A developer copies the one-line command from the README. On macOS it installs into
their own Applications folder without sudo, as it does today. On Ubuntu it fetches
the release's .deb, checks it against the release checksums and installs it with
sudo, so the app it leaves behind starts. This journey validates that the script no
longer reports success for an app that can't open.

### The maintainer cuts the first release

The maintainer, having done the owner-only setup the docs list, pushes a version
tag. The release that results carries every file each route needs, and every
route above installs that version. This journey validates that one tag feeds all
routes.

## Scope Boundary

**In scope:**

- The tsuku route on Ubuntu 24.04 and macOS: bunki's recipe, the launcher entry it
  leaves, how the app starts without the sandbox on Ubuntu 24.04 and the notice
  that says so, and the tsuku changes this route depends on (as proposals and
  references to tsukumogami/tsuku#2857, #2856 and #2737).
- The .deb route, the signed apt repository route, the Homebrew cask route, the
  .dmg route and the install script on both systems, each fed from one tagged
  release.
- One written procedure per route under the docs, each naming what an unsigned
  app asks on each system, replacing the CI-download guides.
- The owner-only steps each route needs (apt host, signing key and secrets, the
  Homebrew tap repository and any token, the first tag), described precisely
  enough to carry out.
- Resolving tsukumogami/bunki#31, or updating it to say what remains.
- Release versioning that keeps a prerelease sorting below its final version for
  the package manager.

**Out of scope:**

- Code signing and notarization on either system; the app stays unsigned, so the
  prompts are documented rather than removed.
- Self-update inside the app; updates come from the route (apt, Homebrew, tsuku),
  or by installing again.
- AppImage, Flatpak and Snap packages, and any system other than Ubuntu 24.04 and
  macOS.
- Running the per-user tsuku install with the sandbox on Ubuntu 24.04; only a
  root-installed AppArmor profile makes that work, and the tsuku route takes no
  sudo step.
- Creating the apt host, the signing key, the secrets, the tap repository or the
  first tag; those are the owner's, and this work only says what each needs.
- Installing the toolkit (niwa, koto, shirabe, Claude Code) itself; bunki's
  existing tool check still names a missing or old tool.

## References

- docs/prds/PRD-bunki-unsigned-desktop-package.md: the packaging feature this one
  makes installable.
- docs/designs/current/DESIGN-bunki-unsigned-desktop-package.md: how the package
  and its release files are built today.
