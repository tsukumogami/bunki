---
schema: plan/v1
status: Active
execution_mode: coordinated
split_mode_source: intent
split_rationale: |
  Hard Constraint. bunki's tsuku recipe may merge only after a tsuku release
  carries the launcher entry (tsukumogami/tsuku#2857), the recipe notice field
  and checksum_asset on app_bundle, a merge condition no single pull request
  can hold. Inside bunki each group is also independently useful on its own (a
  sortable .deb, a tarball that starts on Ubuntu 24.04, .dmg images, an
  install script that installs the .deb, a published cask, a tested apt
  repository, the procedures, the recipe). The tsuku changes are separate
  pull requests in tsukumogami/tsuku, listed at the end, not nodes of this plan.
tracking_level: none
upstream: docs/designs/DESIGN-bunki-install-routes.md
milestone: "bunki install routes"
issue_count: 8
---

# PLAN: bunki install routes

## Status

Active

## Scope Summary

Give bunki a supported, checked install route per platform (tsuku, the release
.deb, apt, Homebrew, a .dmg and the install script) that starts on Ubuntu 24.04
and macOS 15, with a written procedure per route and an owner checklist, and
close tsukumogami/bunki#31. Eight bunki pull requests in dependency order, and
three tsuku pull requests the recipe's merge waits on.

## Decomposition Strategy

**Horizontal decomposition.** The design changes an existing release pipeline
and the scripts around it; its stable interface is the set of release file
names, so the work is cut by route on top of those names rather than as a
walking skeleton.

Issue 1 comes first because Decision 3 renames the .deb (`DEB_VERSION`, first
`-` becomes `~`) and every later route, check and procedure reads that name.
Issues 2 to 6 each change one route and only need the new name, so they can run
in parallel after it: Decision 1's `bunki-launcher` repack touches only the
tarball, Decision 4 splits into the .dmg target and the Homebrew job because
they publish to different places and need different owner steps, Decision 5's
install script is its own sudo-bearing change, and the apt test is a check on
the existing `apt` job. Issue 7 writes the procedures once the routes they
describe exist, and is where tsukumogami/bunki#31 is closed (Decision 6).

The tsuku route crosses repositories. Decision 2 keeps the recipe off `main`
until a released tsuku prints its notice, writes the launcher entry and checks
an `app_bundle` download against `checksums.txt`. The three tsuku pull requests
that add what's missing (tsuku changes A to C, after the issue outlines) stand
alone in tsukumogami/tsuku and are not nodes here; the bunki recipe (Issue 8)
is built and checked against them by commit, and its merge waits on their
release. The launcher entry itself is tsukumogami/tsuku#2857, which this plan
references and doesn't implement; tsukumogami/tsuku#2737 (a real bundle in
`~/Applications`, so Launchpad and Spotlight list it) is referenced only. Owner steps (the apt host, signing
key and secrets, the `tsukumogami/homebrew-tap` repository and its token, and
the first tag) stay outside every issue and are listed in the owner checklist
Issue 7 writes.

## Issue Outlines

### Issue 1: feat(release): give the .deb a dpkg-ordered version

**Repo**: tsukumogami/bunki

**Group**: deb-version

**Complexity**: testable

**Goal**: Give the release .deb a version that dpkg sorts correctly, so a prerelease such as `0.1.0~rc.1` sorts below the final `0.1.0`, and make `check-deb.sh` assert that Version and that nothing under `/opt/bunki` carries a sandbox-disabling string.

**Acceptance Criteria**:

- [ ] The `version` job in `.github/workflows/release.yml` gains a `deb_version` output equal to `version` with its first `-` replaced by `~` (`0.1.0` stays `0.1.0`; `0.1.0-rc.1` becomes `0.1.0~rc.1`), computed from the already-validated `version` and passed to later steps through `env`, never by interpolating the tag into a `run:` line.
- [ ] The `linux` job exports `DEB_VERSION` from that output; `desktop/electron-builder.yml`'s `deb` section sets `fpm: ["--version", "${env.DEB_VERSION}"]` and `artifactName: bunki_${env.DEB_VERSION}_amd64.${ext}`.
- [ ] Every reference in `release.yml` to the .deb's file name in the `linux` job (check, upload) and the `assets` job's expected-file list uses `DEB_VERSION`; the line-138 check compares `dpkg-deb -f <deb> Version` with `DEB_VERSION`. The tarball, zips and bunki-core archives keep `BUNKI_VERSION`.
- [ ] The `apt` job keeps naming the .deb from `BUNKI_VERSION`, with a comment stating this is correct only because the job skips tags containing `-` (the only tags where the two differ).
- [ ] `.github/workflows/ci.yml`'s desktop job "Name the build" step sets `DEB_VERSION` in `GITHUB_ENV` and its `deb=` output uses it, so every later step that reads `steps.build.outputs.deb` (check-deb, the broken-fuse check, test-repo, the apt install, the SHA-256 publish, the upload) finds the file.
- [ ] `desktop/scripts/check-deb.sh` fails when the .deb's control `Version` differs from `DEB_VERSION` (read from the environment or a new argument; the usage line documents which), and passes when they match.
- [ ] `desktop/scripts/check-deb.sh` fails, naming the file, when any file under `/opt/bunki` in the unpacked .deb contains the string `no-sandbox` or `ELECTRON_DISABLE_SANDBOX`; a CI step builds a copy of the .deb with such a file planted (via `dpkg-deb -R` / `dpkg-deb --root-owner-group -b`, as the existing broken-fuse step does) and asserts check-deb.sh rejects it.
- [ ] A CI step runs `dpkg --compare-versions` and asserts `0.1.0~rc.1 lt 0.1.0~rc.2`, `0.1.0~rc.2 lt 0.1.0`, and that the shell mapping used in the `version` job turns `0.1.0-rc.1` into `0.1.0~rc.1` and `0.1.0` into `0.1.0`.
- [ ] A CI build of the .deb with `DEB_VERSION` set to a value containing `~` produces `release/bunki_<that value>_amd64.deb` whose control `Version` equals that value (proves fpm honours the override, or that the fallback repack is in place).
- [ ] `ci.yml` and `release.yml` pass `actionlint` (the existing lint job).
- [ ] Must deliver: the `deb_version` output and `DEB_VERSION` variable in the `linux` job, and a `check-deb.sh` that already rejects `no-sandbox` under `/opt/bunki` (required by <<ISSUE:2>>, which adds `bunki-launcher` to the tarball only and relies on this check to prove the .deb stays free of it).
- [ ] Must deliver: an `assets` job file list keyed on `DEB_VERSION` for the .deb, in a shape that takes two more names (required by <<ISSUE:3>>, which adds the .dmg images and raises the pinned count).
- [ ] Must deliver: release .deb file names of the form `bunki_<deb-version>_amd64.deb` listed in `checksums.txt`, so the line ending in `_amd64.deb` is the one to download (required by <<ISSUE:4>>, whose install script finds the .deb that way instead of computing the `~` mapping).
- [ ] Must deliver: the `version` job's outputs as the single source of the release version for later jobs (required by <<ISSUE:5>>, whose `homebrew` job reads the version from that job and relies on the same prerelease skip as `apt`).
- [ ] Must deliver: a CI desktop job whose `steps.build.outputs.deb` names the `DEB_VERSION`-named .deb (required by <<ISSUE:6>>, whose apt-over-HTTP test is passed that file).

**Dependencies**: None

### Issue 2: feat(desktop): start the tarball copy on Ubuntu 24.04 with bunki-launcher

**Repo**: tsukumogami/bunki

**Group**: tarball-launcher

**Complexity**: critical

**Goal**: Add `bunki-launcher` to the Linux tarball only, so a per-user copy starts on Ubuntu 24.04 by passing `--no-sandbox` only while `kernel.apparmor_restrict_unprivileged_userns` is `1`, with `check-tar.sh` pinning the repacked tarball's layout.

**Acceptance Criteria**:

The script

- [ ] `desktop/linux/bunki-launcher` exists: a POSIX `sh` script with `set -eu`, roughly ten lines, that resolves its own folder with `dirname "$(readlink -f "$0")"`.
- [ ] It reads only the literal path `/proc/sys/kernel/apparmor_restrict_unprivileged_userns`; the path is not built from any variable or environment value, and the script reads no environment variable that could change the decision.
- [ ] If the file's content is exactly `1`, it runs `exec "$dir/bunki" --no-sandbox "$@"`; if the content is anything else (`0`, empty, other text) or the file is missing or unreadable, it runs `exec "$dir/bunki" "$@"`. A missing file does not make the script exit non-zero.
- [ ] Arguments pass through unchanged, including ones containing spaces, quotes and empty strings; the script uses no `eval` and expands no argument.
- [ ] The exit status is `bunki`'s (the script `exec`s it).
- [ ] `shellcheck` passes on the script (add it to the `ci.yml` shellcheck step, which today covers `desktop/scripts/*.sh` but not `desktop/linux/`).

The repack

- [ ] `desktop/scripts/add-launcher.sh <tar.gz>` unpacks the tarball into a `mktemp -d` folder, copies `desktop/linux/bunki-launcher` to `bunki-<version>-linux-x64/bunki-launcher` with mode 0755, and repacks to the same path with `tar --numeric-owner --owner=0 --group=0`.
- [ ] It refuses (non-zero exit, message on stderr) a file not named `bunki-*-linux-x64.tar.gz` or one that already holds `bunki-launcher`.
- [ ] `release.yml`'s `linux` job and `ci.yml`'s `desktop` job run `add-launcher.sh` on the tarball after `npm run package:linux` and before `check-tar.sh`; the release job's upload step uploads the repacked file.
- [ ] The .deb is not touched: `bunki-launcher` does not appear in `dpkg-deb -c` of the built .deb, and `check-deb.sh` (which since the deb-version change rejects any non-ELF file under the .deb's `/opt/bunki` holding `no-sandbox` or `ELECTRON_DISABLE_SANDBOX`, and requires `DEB_VERSION` exported) still passes on it in the `desktop` job.

check-tar.sh

- [ ] `desktop/scripts/check-tar.sh` fails when `bunki-<version>-linux-x64/bunki-launcher` is missing, isn't mode 0755, or differs byte for byte from `desktop/linux/bunki-launcher`.
- [ ] It fails when any entry other than `bunki-launcher` has a different mode, type (file, folder, symlink) or symlink target than electron-builder wrote. Pin this with an explicit expectation for `chrome-sandbox` and `bunki` modes and by checking that every symlink in the tarball still resolves inside the top folder; state in the script's header comment which entries it pins and why.
- [ ] It fails when any tarball entry is not owned by uid 0 / gid 0 (`tar -tvzf --numeric-owner`).
- [ ] The header comment and success line mention `bunki-launcher`.
- [ ] A `ci.yml` step, in the style of "check-tar.sh fails a tarball whose bunki can run as Node" (`ci.yml:313`), builds a broken tarball without `bunki-launcher` and one with it at mode 0644, and asserts `check-tar.sh` fails on each with a message naming `bunki-launcher`.

check-launcher.sh

- [ ] `desktop/scripts/check-launcher.sh` copies `bunki-launcher` into a scratch folder, rewrites only its sysctl path with `sed` to a test file, places a stub `bunki` beside it that records its arguments one per line, and asserts:
  - test file holds `1`: the stub receives `--no-sandbox` as its first argument followed by the original arguments;
  - test file holds `0`: the stub receives exactly the original arguments;
  - test file is empty: exactly the original arguments;
  - test file is missing: exactly the original arguments, and the launcher exits with the stub's status;
  - the arguments include one with a space, one with a `$` and an empty string, all received unchanged;
  - a stub exiting with 7 makes the launcher exit 7;
  - launched through a symlink to the script in another folder, it still runs the stub next to the real script.
- [ ] check-launcher.sh asserts the `sed` rewrite changed exactly one line, so the test fails if the shipped path moves or is duplicated. The shipped script carries no test hook.
- [ ] `ci.yml`'s `desktop` job runs `check-launcher.sh` on every pull request.

Docs in the repo

- [ ] The `linux:` comment block in `desktop/electron-builder.yml` and the packaging paragraph in `CLAUDE.md` describe `bunki-launcher` as added to the tarball after the build and absent from the .deb.

Downstream

- [ ] Must deliver: `bunki-launcher` at the top of `bunki-<version>-linux-x64.tar.gz` (beside `bunki` and `bunki.png`), mode 0755, with the launch contract above stated in the script's header comment, so the recipe can name it as its binary and as its launcher entry's exec (required by <<ISSUE:8>>).
- [ ] Must deliver: the exact condition under which the sandbox is off (sysctl at that path reads `1` at launch), stated in the script header, so the tsuku procedure can describe it and name the .deb as the sandboxed alternative (required by <<ISSUE:7>>).

**Dependencies**: <<ISSUE:1>>

### Issue 3: feat(release): publish .dmg images for macOS

**Repo**: tsukumogami/bunki

**Group**: dmg

**Complexity**: testable

**Goal**: Each release carries a `.dmg` per macOS architecture beside the zips, built by electron-builder's `dmg` target and checked in CI by a new `check-dmg.sh` that reuses `check-zip.sh` through a new app-folder mode.

**Acceptance Criteria**:

- [ ] `desktop/electron-builder.yml` lists `dmg` beside `zip` under `mac.target` for `arm64` and `x64`, and the dmg is named `bunki-${env.BUNKI_VERSION}-macos-${arch}.dmg`, matching how the zips are named today.
- [ ] `npm run package:mac:arm64` and `npm run package:mac:x64` each produce both `release/bunki-<version>-macos-<arch>.zip` and `release/bunki-<version>-macos-<arch>.dmg` (the `--mac zip` argument in `desktop/package.json` is updated to build both).
- [ ] `desktop/scripts/check-zip.sh` gains an app-folder mode that runs every existing check (signature verifies and is ad-hoc, architecture of the app, framework and bunki-core, bunki-core commit and embedded page, Info.plist bundle id and 15.0 minimum, bundled pages, toolkit-minimums, Electron fuses) on a given `bunki.app` folder without unpacking a zip; the existing `check-zip.sh <zip> <arch> <commit>` usage keeps working unchanged.
- [ ] `check-zip.sh`, in both modes, fails if any file in the app contains the string `no-sandbox` or `ELECTRON_DISABLE_SANDBOX`.
- [ ] New `desktop/scripts/check-dmg.sh <dmg> <arm64|x64> <commit>` attaches the image with `hdiutil attach -readonly` at a private mount point, fails unless the image holds `bunki.app` and an `Applications` symlink, runs `check-zip.sh`'s app-folder mode on the mounted `bunki.app`, and detaches the image on every exit path (a failed check leaves no image attached in `hdiutil info`).
- [ ] `ci.yml`'s `desktop-macos` job runs `check-dmg.sh` on both dmgs and passes on a pull request.
- [ ] `ci.yml`'s `desktop-macos` job has a negative step proving `check-dmg.sh` fails on a bad image (for example an image built from the arm64 app with the x64 bunki-core swapped in, or with no `Applications` link) and greps the expected error line, in the style of the existing "check-zip.sh fails a zip whose bunki-core is the other architecture's" step.
- [ ] `release.yml`'s `macos` job builds and checks both dmgs, and its `macos-packages` artifact includes `bunki-${BUNKI_VERSION}-macos-arm64.dmg` and `bunki-${BUNKI_VERSION}-macos-x64.dmg`.
- [ ] `release.yml`'s `assets` job requires a `checksums.txt` line for each dmg and asserts 11 lines instead of 9; its expected-file loop keeps naming the .deb by `DEB_VERSION`, as the deb-version change left it, and adds the two dmgs by `BUNKI_VERSION`; the header comment at the top of `release.yml` lists the dmgs.
- [ ] The comment above `mac:` in `electron-builder.yml` describes the dmg target alongside the zips.
- [ ] Must deliver: the final dmg file names `bunki-<version>-macos-arm64.dmg` and `bunki-<version>-macos-x64.dmg`, published on every tagged release and listed in `checksums.txt`, and a description of what the mounted image shows (`bunki.app` beside an `Applications` link) so the dmg procedure can describe the drag-to-Applications step and the Open Anyway prompt for an ad-hoc signed app (required by <<ISSUE:7>>).

**Dependencies**: <<ISSUE:1>>

### Issue 4: feat(install): install the release .deb through apt on Ubuntu

**Repo**: tsukumogami/bunki

**Group**: install-script

**Complexity**: critical

**Goal**: Make `install.sh` on Ubuntu check and install the release .deb through `sudo apt-get install`, refuse unsupported systems before it downloads anything, remove the per-user copy an earlier script left, and require macOS 15 or later on macOS.

**Acceptance Criteria**:

Refusals (Linux, all before any download):
- [ ] When `uname -m` isn't `x86_64`, the script exits non-zero with a message naming the supported systems, and nothing is downloaded or installed.
- [ ] When `apt-get` isn't on `PATH`, the script exits non-zero with a message saying it installs bunki through apt and naming the other routes (the .deb, tsuku), and nothing is downloaded.
- [ ] When `sudo -v` fails, the script exits non-zero with a message saying it needs sudo to install the .deb, and nothing is downloaded.

Install:
- [ ] The script downloads `checksums.txt` into a folder made by `mktemp -d` whose mode is 0700, and the .deb into the same folder.
- [ ] It requires exactly one line in `checksums.txt` ending in `_amd64.deb`; zero or two or more such lines stop the script with a message, and nothing is installed.
- [ ] It checks the .deb's SHA-256 against that line; on a mismatch it exits non-zero, names both values, and never invokes `sudo apt-get`.
- [ ] Before the password prompt it prints a line saying it's about to ask for an administrator password to install the .deb.
- [ ] It runs `sudo apt-get install -y ./bunki_<deb-version>_amd64.deb` from the temp folder (not `dpkg -i`), and after it succeeds `dpkg-query -W -f='${Status}' bunki` reports `install ok installed`.
- [ ] sudo is used only for `apt-get install` and `apt-get remove` of bunki; `grep -n sudo install.sh` shows no other sudo command.
- [ ] When `BUNKI_DOWNLOAD_BASE` is set, the script prints the base it's using; a base that isn't `https://` or `file://` is still refused.

Old per-user copy:
- [ ] After the .deb installs, the script removes `$XDG_DATA_HOME/bunki/<version>` folders, `$XDG_DATA_HOME/bunki/current`, `$XDG_DATA_HOME/applications/bunki.desktop` and `$XDG_DATA_HOME/icons/hicolor/512x512/apps/bunki.png` (with `~/.local/share` when `XDG_DATA_HOME` is unset), printing each path it removes.
- [ ] `~/.config/bunki` is left in place by an install.
- [ ] If `apt-get install` fails, the old per-user copy is left untouched.

Uninstall:
- [ ] On Linux, `--uninstall` runs `sudo apt-get remove -y bunki` and keeps `~/.config/bunki`; `--uninstall --purge` also removes `~/.config/bunki`. `--purge` without `--uninstall` is still refused.

macOS:
- [ ] On macOS, when `sw_vers -productVersion` reports a major version below 15, the script exits non-zero with a message naming macOS 15 as the minimum, before downloading anything.
- [ ] On macOS 15 or later the install stays per user: no sudo, files only under `$HOME` and the temp folder, `~/Applications/bunki.app` as today.

Tests and docs:
- [ ] `packaging/test-install.sh` covers, on Linux: a clean .deb install; a tampered .deb (no `apt-get` call, nothing installed); a `checksums.txt` with no `_amd64.deb` line; failing sudo (a stub `sudo` on `PATH` that exits 1); a non-x86_64 `uname` stub; an old per-user copy that is removed with each path printed and `~/.config/bunki` kept; `--uninstall`; `--uninstall --purge`. On macOS: a `sw_vers` stub reporting 14.x refused and 15.x accepted, and the existing per-user install checks.
- [ ] The test runs in the Ubuntu and macOS jobs of `ci.yml` and `release.yml` that already call `packaging/test-install.sh` (the `desktop` and `desktop-macos` jobs in `ci.yml`, the `linux` and `macos` jobs in `release.yml`), against locally built release files through `BUNKI_DOWNLOAD_BASE`, and passes. The .deb those jobs build is named by `DEB_VERSION` (`bunki_0.0.0~ci.<commit>_amd64.deb` on a pull request), so the test finds it by the `_amd64.deb` suffix, not by `BUNKI_VERSION`.
- [ ] `CLAUDE.md`'s paragraph on the release's install routes says `install.sh` installs the .deb with `sudo apt-get` on Ubuntu (no longer a per-user version folder) and stays per user on macOS, and its note that the folders `--purge` removes match the Homebrew cask's `zap` still holds.
- [ ] `install.sh`'s header comment and `usage` text describe the Ubuntu .deb install and the macOS per-user install, not "no sudo" on both.
- [ ] The README's no-sudo line (`README.md:99`) is narrowed to macOS and says the script installs the .deb with sudo on Ubuntu.
- [ ] `install.sh` builds download URLs only under `https://github.com/tsukumogami/bunki/releases/` (or the override).
- [ ] Must deliver: the final user-visible behaviour of `install.sh` (refusal messages, the password-prompt line, the list of old-copy paths it removes, what `--uninstall` and `--purge` remove on each system, the macOS 15 minimum) settled in the merged script, so the install-script procedure can describe it exactly (required by <<ISSUE:7>>).

**Dependencies**: <<ISSUE:1>>

### Issue 5: feat(packaging): publish the Homebrew cask from the release workflow

**Repo**: tsukumogami/bunki

**Group**: homebrew

**Complexity**: critical

**Goal**: Add a `homebrew` job to the release workflow that, when switched on, pushes a cask filled from the release's `checksums.txt` to `tsukumogami/homebrew-tap` after every final release, and check the cask in CI with style, audit, install, uninstall and wrong-SHA runs.

**Acceptance Criteria**:

**Publish job**

- [ ] `release.yml` has a `homebrew` job with `needs` including `version` and `release`, and an `if:` that requires `vars.HOMEBREW_PUBLISH == 'true'` and `!contains(github.ref_name, '-')`.
- [ ] When `HOMEBREW_PUBLISH` is `true` but `HOMEBREW_TAP_TOKEN` is empty, a gating step prints a `::warning::` that names `HOMEBREW_TAP_TOKEN`, every later step is skipped, and the job ends successfully.
- [ ] The job downloads `checksums.txt` from the published release with `gh release download` and fills the cask with `packaging/homebrew/update-cask.sh` from it; no SHA-256 is computed from a local build or written by hand.
- [ ] The version reaches the job's `run:` lines only through `env` from `needs.version.outputs.version`; no `run:` line interpolates `${{ github.ref_name }}` or `${{ needs.* }}` directly.
- [ ] The job's `permissions` are `contents: read` only; it writes to the tap with `HOMEBREW_TAP_TOKEN`, not `github.token`.
- [ ] Every action the job uses is pinned by full commit SHA, matching the existing jobs.
- [ ] A comment on the job says it relies on the prerelease skip, like the `apt` job's comment.

**publish-cask.sh**

- [ ] `packaging/homebrew/publish-cask.sh <filled-cask> <version>` clones `tsukumogami/homebrew-tap` into a temporary folder, writes the file to `Casks/bunki.rb`, and pushes exactly one commit whose message names the version.
- [ ] The token is read from an environment variable and passed with `git -c http.extraheader=...`; after a run, `.git/config` in the clone contains no token, and the clone and push URLs contain no credentials (checked by a test that greps both).
- [ ] When the filled cask is identical to the tap's current `Casks/bunki.rb`, the script prints that nothing changed and exits 0 without pushing.
- [ ] The tap's address is a constant in the script; no environment variable or argument redirects the push to another repository.
- [ ] `shellcheck` passes on the script under both the runner's shellcheck and 0.11 (the `desktop` job's "shellcheck install.sh and the packaging scripts" step globs `packaging/homebrew/*.sh`, so it covers it); a trap-only function disables both SC2317 and SC2329, as `desktop/scripts/check-dmg.sh` does.
- [ ] A CI test runs `publish-cask.sh` against a local bare repository standing in for the tap (through a test-only seam that the shipped constant does not read in release runs), and checks the pushed `Casks/bunki.rb` equals the filled cask and that a second identical run pushes nothing.

**The cask**

- [ ] `bunki.rb` has no `postflight`, `preflight` or `xattr` call, and contains neither `no-sandbox` nor `ELECTRON_DISABLE_SANDBOX`; `test-update-cask.sh` greps the filled cask for all of these and fails if any is present.
- [ ] Every `url` in the filled cask starts with `https://github.com/tsukumogami/bunki/releases/`; `test-update-cask.sh` fails otherwise.
- [ ] The cask's header comment no longer says it isn't published anywhere, and names the `homebrew` job as what publishes it.

**CI checks on macOS**

- [ ] The `desktop-macos` job in `ci.yml`, after building both zips and both dmgs (the cask installs the zip, not the dmg), writes a `checksums.txt` for them, fills the cask with `update-cask.sh`, points its URLs at the locally built zips, and puts it in a local tap.
- [ ] `brew style` on the filled cask passes in that job.
- [ ] `brew audit --cask` on the filled cask passes in that job (online-only checks may be skipped; the skipped ones are named in a comment).
- [ ] `brew install --cask` from the local tap installs `bunki.app` into the job's Applications folder, and `brew uninstall --cask bunki` removes it; the step checks the app is present after install and absent after uninstall.
- [ ] A cask with one SHA-256 changed to a wrong value fails `brew install --cask`, the step asserts the non-zero exit, and no `bunki.app` is left behind.
- [ ] All of the above run on pull requests, so they fail before any tag is pushed.

**Downstream**

- [ ] Must deliver: the exact names `vars.HOMEBREW_PUBLISH` and `secrets.HOMEBREW_TAP_TOKEN`, the token's required scope (fine-grained, contents read and write on `tsukumogami/homebrew-tap` only), the tap path `Casks/bunki.rb`, and the fact that prerelease tags are skipped, stated in the `homebrew` job's comment so the owner checklist can copy them (required by <<ISSUE:7>>)
- [ ] Must deliver: a cask that keeps quarantine, so the Homebrew procedure documents the same Open Anyway steps as the .dmg, and the install command people run (`brew install --cask tsukumogami/tap/bunki`) confirmed by the local-tap CI install (required by <<ISSUE:7>>)

**Dependencies**: <<ISSUE:1>>

### Issue 6: test(apt): check the apt repository over HTTP with its keyring

**Repo**: tsukumogami/bunki

**Group**: apt-test

**Complexity**: testable

**Goal**: Make `packaging/apt/test-repo.sh` check the apt route the way a person uses it: serve the built repository over HTTP, fetch `bunki-archive-keyring.gpg` from that address, add the source as the apt procedure says, install and upgrade bunki through apt, and refuse a repository signed with another key.

**Acceptance Criteria**:

- [ ] `packaging/apt/test-repo.sh` starts `python3 -m http.server` bound to `127.0.0.1` on a free port, serving the directory `build-repo.sh` wrote, and stops it on exit (including on failure) through the existing `trap cleanup EXIT`.
- [ ] The keyring is fetched with `curl -fsSL http://127.0.0.1:<port>/bunki-archive-keyring.gpg`, not copied from the repository folder, and the fetched file is byte-identical to `bunki-archive-keyring.gpg` in the built repository.
- [ ] The apt source line the test uses is the same shape as the procedure's: `deb [signed-by=<keyring path> arch=amd64] http://127.0.0.1:<port> stable main`. No `file:` source remains in the install, upgrade or refusal checks.
- [ ] The test installs bunki with `apt-get install` from the HTTP source at the version of the deb passed in (or the stand-in when none is given), and afterwards `dpkg-query -W -f='${Version}' bunki` prints that version.
- [ ] The test adds a newer build to the repository with `build-repo.sh`, runs `apt-get update` and `apt-get install --only-upgrade bunki` (or `apt-get upgrade`), and `dpkg-query` then prints the newer version. The newer build's version sorts above the first under `dpkg --compare-versions`, including when the first is a `~rc` version from <<ISSUE:1>> and when it is the `0.0.0~ci.<commit>` version a pull request's deb carries (the CI case).
- [ ] With a keyring for a different key (the existing `other` key) fetched or exported in place of the real one, `apt-get update` on the HTTP source fails or reports `W:`/`E:` lines naming the signature, and the test asserts that it does; bunki's installed version is unchanged after that attempt.
- [ ] The existing checks stay: gpgv verification of `InRelease` and `Release.gpg`, `Packages` naming the deb and its SHA-256, a different file under a published name refused by `build-repo.sh`, and an index changed after signing refused by apt.
- [ ] Steps that need root (writing under `/etc/apt/keyrings` and `/etc/apt/sources.list.d`, `apt-get install`, `apt-get remove`) are only run when the script is invoked with an explicit opt-in (an environment variable or flag, named in the script's header comment) that CI sets; without it the script keeps today's behaviour of touching nothing outside its scratch folder and says it skipped the install checks.
- [ ] With the opt-in, the script removes everything it added on exit, success or failure: `apt-get remove -y bunki`, the `/etc/apt/sources.list.d` file and the `/etc/apt/keyrings` file it wrote, followed by an `apt-get update`, so the two later steps in the same `desktop` job, `packaging/test-install.sh` with `BUNKI_TEST_APT=real` (which installs and removes the same deb with `sudo apt-get`) and the step that runs `sudo apt install "./<deb>"`, start from a system with no bunki and no test source.
- [ ] The step in `.github/workflows/ci.yml` that runs `packaging/apt/test-repo.sh` sets the opt-in and passes the deb built in that job; it passes on a pull request.
- [ ] `shellcheck packaging/apt/*.sh` (the existing CI step) passes on the changed script under both the runner's shellcheck and 0.11; a trap-only function disables both SC2317 and SC2329, as `desktop/scripts/check-dmg.sh` does. No `cmd | grep -q` check under pipefail: capture output into a variable first.
- [ ] The "Testing" section of `packaging/apt/README.md` describes what the test now does (HTTP server, fetched keyring, install, upgrade, refusal under another key), and the user command block in that README matches the source line the test uses.
- [ ] Must deliver: a source line format, keyring URL path (`<address>/bunki-archive-keyring.gpg`) and command sequence (keyring fetch, source file, `apt update`, `apt install bunki`, upgrade) that the test exercises and that `docs/install/apt.md` can copy verbatim (required by <<ISSUE:7>>).

**Dependencies**: <<ISSUE:1>>

### Issue 7: docs(install): write a procedure per route and the owner checklist

**Repo**: tsukumogami/bunki

**Group**: docs

**Complexity**: simple

**Goal**: Write one install procedure per route under `docs/install/`, an owner checklist at `docs/release/owner-setup.md`, and the README links to them, remove the CI-download guides, and record the manual check results and the comment that resolves tsukumogami/bunki#31.

**Acceptance Criteria**:

- [ ] `docs/install/` contains exactly these procedures: `tsuku.md`, `deb.md`, `apt.md`, `homebrew.md`, `dmg.md`, `install-script.md`. `docs/install/macos.md` and `docs/install/ubuntu.md` no longer exist.
- [ ] `grep -rniE 'Actions|artifact|workflow run' docs/install/` prints nothing.
- [ ] Each procedure starts from the release (`https://github.com/tsukumogami/bunki/releases/`, or for tsuku `tsuku install tsukumogami/bunki`) and states the supported systems (Ubuntu 24.04 x86-64 and/or macOS 15 or later, as the route allows) and the toolkit minimums as `toolkit-minimums` records them.
- [ ] Each procedure lists, in this order, at least the questions the PRD's R11 table names for its route:
  - tsuku: tsuku's one-time question about an unregistered source, and that `-y` skips it; none from the system.
  - .deb: the sudo password; apt's Y/n confirmation when it adds dependencies; apt's notice that a local file is fetched unsandboxed.
  - apt: the sudo password for adding the key, the source and installing; apt's Y/n confirmation.
  - Homebrew: the Gatekeeper block on first open and the Open Anyway steps (the cask keeps quarantine; Homebrew applies the quarantine attribute to cask downloads). The install command is the fully qualified `brew install --cask tsukumogami/tap/bunki`, which since Homebrew 6.0 trusts that one cask from the non-official tap; the procedure says that the short form `brew install --cask bunki` after `brew tap tsukumogami/tap` first needs `brew trust --cask tsukumogami/tap/bunki`, and doesn't tell people to trust the whole tap.
  - .dmg: Gatekeeper's block on first open; System Settings > Privacy & Security > Open Anyway; the password or Touch ID request; the final Open.
  - install script: on Ubuntu, the line the script prints before the password prompt, the sudo password and apt's confirmation; on macOS, none.
- [ ] Each procedure ends with its upgrade command and removal command exactly as the R11 table gives them (`tsuku update bunki` / `tsuku remove bunki`; install the newer .deb / `sudo apt remove bunki`; `sudo apt upgrade` / `sudo apt remove bunki`; `brew upgrade --cask bunki` / `brew uninstall --cask bunki`; drag the newer app over / move `/Applications/bunki.app` to the Bin; the one-line command again / the one-line command with `--uninstall`), followed by the folders that hold bunki's own data.
- [ ] `apt.md` gives the commands that fetch the key from `<address>/bunki-archive-keyring.gpg` over HTTPS and add the source, using the same steps `packaging/apt/test-repo.sh` runs, and says how to fetch a new key after rotation.
- [ ] `install-script.md` shows how to download `install.sh` and read it before running it, says the Ubuntu branch installs the release .deb with sudo and removes an earlier per-user copy (keeping `~/.config/bunki`), and documents `--uninstall` and `--purge`.
- [ ] `tsuku.md` contains the three R4 statements: bunki installed this way runs without Chromium's sandbox on Ubuntu 24.04 and later; the cause is the system's restriction on unprivileged user namespaces; the .deb route keeps the sandbox, with a link to `deb.md`.
- [ ] `tsuku.md` says the route needs tsuku v0.16.0 or later, the release that carries the launcher entry (`desktop_entry`, tsukumogami/tsuku#2857, with `StartupWMClass` from #2858), the recipe notice (#2859) and `checksum_asset` on `app_bundle` (#2860), and how to check the installed tsuku's version and update it; says that on macOS the app is linked into `~/Applications`, which Finder opens, and that Launchpad and Spotlight list it only once tsukumogami/tsuku#2737 (still open) ships.
- [ ] `docs/release/owner-setup.md` is a checklist with one item for each of: the apt bucket and its public HTTPS address; the signing key and its expiry, and how to rotate it; `APT_GPG_PRIVATE_KEY`, `APT_S3_ACCESS_KEY_ID`, `APT_S3_SECRET_ACCESS_KEY`, `APT_S3_ENDPOINT`, `APT_S3_BUCKET`, `APT_PUBLISH=true`; creating `tsukumogami/homebrew-tap`; a fine-grained token with contents write on that one repository and an expiry, set as `HOMEBREW_TAP_TOKEN`; `HOMEBREW_PUBLISH=true`; the command that pushes the first tag and what to check afterwards.
- [ ] Every `secrets.*` and `vars.*` name read by the `apt` and `homebrew` jobs in `.github/workflows/release.yml` appears in `docs/release/owner-setup.md` (check: extract the names with `grep -oE '(secrets|vars)\.[A-Z_]+'` from those jobs and grep each in the checklist).
- [ ] `README.md` links all six procedures and `docs/release/owner-setup.md`, no longer links `docs/install/macos.md` or `docs/install/ubuntu.md`, and no longer says the install script installs on Linux without sudo.
- [ ] `CLAUDE.md` no longer refers to `docs/install/macos.md` or `docs/install/ubuntu.md` and names the new procedures instead.
- [ ] `grep -rn 'docs/install/macos.md\|docs/install/ubuntu.md' --exclude-dir=node_modules --exclude-dir=docs .` prints nothing (design and PRD documents may keep historical mentions).
- [ ] The pull request description records a result (pass, fail, or not run with its reason) for every manual criterion in the PRD; the manual Ubuntu 24.04 .deb check is recorded as pass; the manual tsuku checks are recorded as "not run: the recipe lands in the next pull request; checked in the Ubuntu 24.04 walk", and the macOS checks as "not run: deferred to the Mac walk".
- [ ] A comment on tsukumogami/bunki#31 names what resolved it (the install script now installs the .deb, the tsuku route's conditional sandbox exception, one procedure per route) and what remains, if anything, and where that's tracked. The step closes nothing: whether to close the issue goes to the coordinator in the report.
- [ ] Nothing the step writes (documents, the pull request body, the bunki#31 comment) names or links a private repository or references a `wip/` path; package file names match what the release builds (`bunki_<deb-version>_amd64.deb`, where a prerelease tag's `-` becomes `~`; `bunki-<version>-linux-x64.tar.gz`; `bunki-<version>-macos-<arm64|x64>.zip` and `.dmg`).
- [ ] `apt.md`'s upgrade step is `sudo apt upgrade` as the R11 table gives it, and also gives `sudo apt install --only-upgrade bunki` to upgrade bunki alone, which is the form `packaging/apt/test-repo.sh` exercises.
- [ ] Must deliver: `docs/install/tsuku.md` at that path, with the R4 statements and a stable heading for the sandbox exception, so the recipe's Linux notice can link its address and the recipe's CI job can match the notice text against it (required by <<ISSUE:8>>).

**Dependencies**: <<ISSUE:2>>, <<ISSUE:3>>, <<ISSUE:4>>, <<ISSUE:5>>, <<ISSUE:6>>

**Type**: docs

### Issue 8: feat(recipe): install bunki through tsuku on Linux and macOS

**Repo**: tsukumogami/bunki

**Group**: recipe

**Complexity**: critical

**Goal**: Add `.tsuku-recipes/bunki.toml` so `tsuku install tsukumogami/bunki` installs bunki per user on both systems, checked against the release's `checksums.txt`: on Linux the tarball with a launcher entry that runs `bunki-launcher`, on macOS the zip for the machine's architecture through `app_bundle`. A CI job installs and removes it under a scratch `TSUKU_HOME` on each system, from files built in the same run.

**Acceptance Criteria**:

Recipe content:
- [ ] `.tsuku-recipes/bunki.toml` exists with `[version] source = "github_releases"`, `github_repo = "tsukumogami/bunki"`, and the `v` tag prefix stripped, so the resolved version for tag `v0.1.0` is `0.1.0`.
- [ ] Its Linux steps are gated to Linux (`when` with `os = ["linux"]`) and its macOS steps to macOS; no step runs on both.
- [ ] The Linux download step is `github_archive` with `asset_pattern = "bunki-{version}-linux-x64.tar.gz"`, `checksum_asset = "checksums.txt"`, `install_mode = "directory"`, `strip_dirs = 1`, and `bunki-launcher` as its binary.
- [ ] The recipe has a Linux `desktop_entry` with name `bunki`, exec `bunki-launcher`, icon `bunki.png`, category `Development` and `startup_wm_class = "bunki"` (tsukumogami/tsuku#2858, in v0.16.0).
- [ ] The macOS step is `app_bundle` with a url under `https://github.com/tsukumogami/bunki/releases/download/v{version}/` naming `bunki-{version}-macos-<arch>.zip` for the machine's architecture (arm64 or x64), `checksum_asset = "checksums.txt"` (tsuku change C), and app name `bunki.app`.
- [ ] The recipe carries a `[metadata.notice]` table (tsukumogami/tsuku#2859, v0.16.0: `text` plus a `when` clause parsed like a step's) gated to Linux. Its text holds, on a whole line, the sentence `docs/install/tsuku.md` carries under "## The sandbox exception on Ubuntu": "bunki installed with tsuku runs without Chromium's sandbox on Ubuntu 24.04 and later, because the system restricts unprivileged user namespaces." It names the .deb as the sandboxed alternative and links `https://github.com/tsukumogami/bunki/blob/main/docs/install/tsuku.md#the-sandbox-exception-on-ubuntu`. No notice is printed on macOS.
- [ ] A test (Go or the CI job) fails when the notice's sentence is not a whole line of `docs/install/tsuku.md` under that heading, so the two can't drift.
- [ ] `docs/install/tsuku.md` loses its paragraph saying the route isn't open yet, and `CLAUDE.md`'s count of install routes and its description of them name the tsuku route and the .dmg.
- [ ] The recipe has a `[verify]` command that passes on a headless CI runner without starting the Electron window.
- [ ] `grep -E '[0-9a-f]{64}' .tsuku-recipes/bunki.toml` finds nothing (no literal checksum), and every URL the recipe can produce is under `https://github.com/tsukumogami/bunki/releases/`.
- [ ] `grep -n 'no-sandbox\|ELECTRON_DISABLE_SANDBOX' .tsuku-recipes/bunki.toml` finds nothing; the flag comes only from `bunki-launcher`.

CI job, Linux (runs on pull requests, Ubuntu runner):
- [ ] A CI job builds tsuku at the v0.16.0 tag, checked out by its commit SHA `bcbdc4ac8ac5f993144878700b69c1e7784f4868` (or installs the released v0.16.0 binary checked against that release's checksums), and installs the recipe against the Linux tarball and `checksums.txt` built earlier in the same run, under a `TSUKU_HOME` created with `mktemp -d`.
- [ ] The job asserts that after install `$TSUKU_HOME` holds an executable `bunki-launcher` beside `bunki`, and that `chrome-sandbox` and `resources/app.asar` are present.
- [ ] The job asserts the launcher entry tsuku wrote exists, its `Exec=` line runs the installed `bunki-launcher` path with no `--no-sandbox` argument, and its `Icon=` points at the installed `bunki.png`.
- [ ] The job asserts the install output's last block is the notice text, including when run with `-y`.
- [ ] The job runs the install a second time against a `checksums.txt` whose tarball line has a different SHA-256, and asserts the install exits non-zero and leaves no `bunki` tool directory under the scratch `TSUKU_HOME`.
- [ ] The job runs `tsuku remove bunki` and asserts the tool directory and the launcher entry are both gone.
- [ ] The job asserts nothing was written outside the scratch `TSUKU_HOME`, the scratch home and the temporary folder, and that `sudo` was never invoked.
- [ ] The job confirms tsuku's `tools/current` link resolves the app's relative resources: `bunki-launcher` run through the installed path, with `bunki` replaced by a stub that prints its arguments, reaches the stub with `--no-sandbox` only when a test copy of the launcher reads `1`.

CI job, macOS (runs on pull requests, macOS runner):
- [ ] The job gets tsuku v0.16.0 the same way as the Linux job, installs the recipe against the runner architecture's zip and `checksums.txt` built earlier in the same run under a scratch `TSUKU_HOME` and scratch home, and asserts `~/Applications/bunki.app` exists, opens to a bundle whose `codesign --verify` passes, and carries no quarantine attribute.
- [ ] The job asserts no notice is printed, that a `checksums.txt` with a changed zip line makes the install fail with nothing left under `$TSUKU_HOME/apps` or `~/Applications`, and that `tsuku remove bunki` removes the app from both.

Merge gate:
- [ ] The pull request description says tsuku v0.16.0 carries everything the recipe uses (the launcher entry, tsukumogami/tsuku#2857 and #2858; the notice field, #2859; `checksum_asset` on `app_bundle`, #2860), that the CI jobs run that release, and that `tsuku install tsukumogami/bunki` resolves a version from bunki's GitHub releases, so it works for a person only once the owner pushes the first tag; `tsuku.md` says the same.

**Dependencies**: <<ISSUE:2>>, <<ISSUE:7>>

## Dependency Graph

```mermaid
graph TD
    I1["#1: dpkg-ordered .deb version"]
    I2["#2: bunki-launcher in the tarball"]
    I3["#3: .dmg images for macOS"]
    I4["#4: install script installs the .deb"]
    I5["#5: publish the Homebrew cask"]
    I6["#6: apt repository test over HTTP"]
    I7["#7: procedures and owner checklist"]
    I8["#8: bunki tsuku recipe, Linux and macOS"]
    I1 --> I2
    I1 --> I3
    I1 --> I4
    I1 --> I5
    I1 --> I6
    I2 --> I7
    I3 --> I7
    I4 --> I7
    I5 --> I7
    I6 --> I7
    I2 --> I8
    I7 --> I8
    classDef done fill:#c8e6c9
    classDef ready fill:#bbdefb
    classDef blocked fill:#fff9c4
    classDef needsDesign fill:#e1bee7
    classDef needsPrd fill:#b3e5fc
    classDef needsSpike fill:#ffcdd2
    classDef needsDecision fill:#d1c4e9
    classDef tracksDesign fill:#FFE0B2,stroke:#F57C00,color:#000
    classDef tracksPlan fill:#FFE0B2,stroke:#F57C00,color:#000
    class I1 ready
    class I2,I3,I4,I5,I6,I7,I8 blocked
```

**Legend**: Green = done, Blue = ready, Yellow = blocked, Purple = needsDesign, Light blue = needsPrd, Red = needsSpike, Violet = needsDecision, Orange = tracksDesign/tracksPlan

## Implementation Sequence

**Critical path:** Issue 1, then Issue 2, then Issue 7, then Issue 8, whose
pull request is opened and checked here but merges only after a tsuku release
carries what it needs.

**Start immediately:** Issue 1 in bunki, and the three tsuku pull requests
below, which are not nodes of this plan. tsuku change B builds on the
`desktop_entry` action from tsukumogami/tsuku#2857, so it targets that branch
or waits for it to merge.

**After Issue 1:** Issues 2, 3, 4, 5 and 6 are independent and can land in any
order; each touches a different route and its own checks.

**After Issues 2 to 6:** Issue 7 writes the procedures against the merged routes,
records the manual check results, and closes tsukumogami/bunki#31. The first tag
waits only on the manual .deb check recorded there; it doesn't wait on any tsuku
change.

**Last:** Issue 8 merges once a tsuku release carries the launcher entry, the
notice field and `checksum_asset` on `app_bundle`. Until then the tsuku
procedure says the route isn't available yet and points to the .deb on Ubuntu
and to Homebrew or the install script on macOS.

**Owner steps** (not issues): the apt bucket, HTTPS address, signing key and
secrets with `APT_PUBLISH=true`; creating `tsukumogami/homebrew-tap`, its
`HOMEBREW_TAP_TOKEN` and `HOMEBREW_PUBLISH=true`; pushing the first tag;
reviewing, merging and releasing the tsuku pull requests. Issue 7's owner
checklist lists each.

## tsuku Pull Requests

### tsuku change A: feat(recipe): add a recipe notice field tsuku prints at install

**Repository**: tsukumogami/tsuku (a pull request the owner reviews and merges; not a node of this plan)

**Complexity**: testable

**Goal**: Add a recipe-level `notice` field that tsuku prints as the last block of a successful `tsuku install` on platforms the notice's `when` clause matches, so a recipe can tell the person something they must know about the install it just finished.

**Acceptance Criteria**:

- [ ] `MetadataSection` gains a `notice` field with a `text` string and an optional `when` of type `WhenClause`; a recipe without `notice` parses and installs exactly as before.
- [ ] Recipe validation rejects a `notice` whose `text` is empty or whitespace-only, with an error naming the field.
- [ ] After a successful `tsuku install <tool>` on a platform the `when` clause matches, the notice text is printed once, after every other line the install prints (including deferred warnings such as the PATH hint), visually set apart (for example under a `Notice from <tool>:` heading).
- [ ] On a platform the `when` clause doesn't match, nothing from the notice is printed.
- [ ] The notice is printed when the install runs with `-y` / `--yes`.
- [ ] The notice is not printed when the install runs with `-q` / `--quiet`.
- [ ] The notice is not printed when the install fails, or when the tool is already installed and nothing is installed (the "is already installed" path in `cmd/tsuku/install_deps.go`).
- [ ] The notice is printed only for the tool named on the command line, not for recipes installed as its dependencies.
- [ ] The notice works for a distributed recipe (`tsuku install <owner>/<repo>` reading `.tsuku-recipes/<name>.toml`), which is the path bunki's recipe takes; a test covers it with a local or test-server recipe.
- [ ] The text is printed as written: no template expansion, and terminal control characters (ESC and other C0 controls except newline and tab) are stripped or escaped so a recipe can't rewrite the terminal.
- [ ] Unit tests cover parsing, validation, `when` matching (match, no match, empty `when`), and the `-y`, `--quiet`, failure and already-installed cases above; `go test ./...` passes.
- [ ] The recipe format documentation (the guide that documents `[metadata]` fields, such as `docs/guides/GUIDE-distributed-recipe-authoring.md`) describes `notice`, its `when` clause, and when it is and isn't printed.

**Depends on**: nothing in this plan.

### tsuku change B: feat(actions): let desktop_entry set StartupWMClass

**Repository**: tsukumogami/tsuku (a pull request the owner reviews and merges; not a node of this plan)

**Complexity**: testable

**Goal**: Give tsuku's `desktop_entry` action an optional `startup_wm_class` parameter that writes a `StartupWMClass=` line into the generated desktop entry, so a launcher entry groups with the app's window in the dock.

**Acceptance Criteria**:

- [ ] `desktop_entry` accepts an optional `startup_wm_class` string parameter. When it's absent, the rendered entry is byte-for-byte what it is today (an existing render test, or a new one, asserts no `StartupWMClass` line appears).
- [ ] When `startup_wm_class = "bunki"` is set, the written `$XDG_DATA_HOME/applications/tsuku-<tool>.desktop` contains exactly one line `StartupWMClass=bunki`, inside the `[Desktop Entry]` group; a test in `internal/actions/desktop_entry_test.go` that runs `Execute` against a scratch `XDG_DATA_HOME` reads the file and asserts it.
- [ ] `Preflight` reports an error naming `startup_wm_class` when the value is not a string, is an empty string, or contains a newline or other control character; table cases in `TestDesktopEntryAction_Preflight` cover each, plus a passing case with a valid value.
- [ ] `renderDesktopEntry` refuses a `StartupWMClass` value containing a control character and escapes a backslash as the Desktop Entry Specification requires; `TestRenderDesktopEntry_Escaping` gains a case showing `a\b` renders as `StartupWMClass=a\\b`.
- [ ] The `desktop_entry` section of `docs/guides/GUIDE-actions-and-primitives.md` and the `desktop_entry` entry in `plugins/tsuku-recipes/skills/recipe-author/references/action-reference.md` list `startup_wm_class` as optional, say it becomes the entry's `StartupWMClass` and should match the app's window class (`WM_CLASS`), and show it in the example recipe.
- [ ] A recipe that sets `startup_wm_class` passes `tsuku validate` (or the repository's recipe validation test), and one that sets it to a non-string fails with a message naming the parameter.
- [ ] `go test ./internal/actions/...` and `go vet ./...` pass, and the pull request's CI is green.
- [ ] The pull request targets tsuku#2857's branch, or `main` after #2857 merges, and its description says it depends on #2857.

**Depends on**: nothing in this plan.

### tsuku change C: feat(actions): verify app_bundle downloads against a checksum asset

**Repository**: tsukumogami/tsuku (a pull request the owner reviews and merges; not a node of this plan)

**Complexity**: critical

**Goal**: Let `app_bundle` verify its download against a checksum file published in the same GitHub release (`checksum_asset`), the same way `github_archive` already does, so a macOS app recipe no longer needs a literal SHA-256 per version.

**Acceptance Criteria**:

- [ ] `app_bundle` accepts an optional `checksum_asset` parameter. Preflight passes when exactly one of `checksum` or `checksum_asset` is set. It errors when neither is set, and errors when both are set, with a message naming both fields (matching the `github_archive` wording at `composites.go:470`).
- [ ] `checksum_asset` is template-expanded with `{version}`, `{os}` and `{arch}`, and resolves to the `url` with its last path segment replaced by the expanded asset name. A unit test covers `url = "https://github.com/o/r/releases/download/v1.2.3/app-1.2.3-macos-arm64.zip"` with `checksum_asset = "checksums.txt"` resolving to `https://github.com/o/r/releases/download/v1.2.3/checksums.txt`.
- [ ] Preflight rejects `checksum_asset` when `url` isn't an `https://` URL, and rejects an asset value containing `/`, so the checksum file can only come from the same directory as the archive.
- [ ] At plan time (`tsuku eval` and install-time planning), a step with `checksum_asset` fetches the checksum file and sets the resolved step's `checksum` to the SHA-256 on the line whose file name equals the `url`'s base name. A test against a local HTTP server checks that the generated plan's `app_bundle` step carries that exact hex value and no `checksum_asset`-dependent work is left for `Execute`.
- [ ] Planning fails with an error naming the asset and the file name when the checksum file can't be fetched, when it has no line for the file name, or when the matching line isn't a 64-character hex SHA-256. No plan is produced and nothing is installed.
- [ ] End to end on darwin (test with a local server and a fixture zip holding a minimal `.app`): a matching `checksums.txt` installs the app; a `checksums.txt` whose entry differs by one hex digit makes `tsuku install` fail at download verification and leaves nothing under `$TSUKU_HOME/apps` or `~/Applications`.
- [ ] `app_bundle` stays non-decomposable. A plan stored before this change with a literal `checksum` still passes `ValidatePlan` and executes unchanged; an existing test or a new one proves it.
- [ ] Recipes using a literal `checksum` (`recipes/i/iterm2.toml`, `recipes/g/ghostty.toml`, and the cask builder output) produce byte-identical plans before and after the change, shown by the existing plan or golden tests passing unmodified.
- [ ] `docs/guides/GUIDE-actions-and-primitives.md`'s `app_bundle` section documents `checksum_asset`, its mutual exclusion with `checksum`, and an example using `github_releases` with `url = "https://github.com/<owner>/<repo>/releases/download/v{version}/<app>-{version}-macos-{arch}.zip"`.
- [ ] `go test ./...`, `go vet ./...` and gofmt pass; the change lands as a pull request in tsukumogami/tsuku that says it resolves tsukumogami/tsuku#2856's `app_bundle` question.

**Depends on**: nothing in this plan.

