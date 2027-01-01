# Packages

Read this before changing how the deb, the tarball, the zips, the disk images or the icon are built or checked, or a package pinned under `overrides` in `desktop/package.json`. The commands these notes describe, the macOS ones that check an installed app's signature included, are in [CLAUDE.md](../../CLAUDE.md#build-and-test). The cask test's four files are the two macOS zips and the two disk images.

## Names, icons and the Linux packages

Every package but the deb is named by `BUNKI_VERSION`: the short commit on a
pull request or a push to `main`, the tag without its `v` in a release (which
also passes `-c.extraMetadata.version="$BUNKI_VERSION"` so the app carries it;
elsewhere it says 0.0.0). The deb is named by `DEB_VERSION`, which is also its
control `Version`: `packaging/deb-version.sh` replaces the first `-` with `~`,
so dpkg sorts `0.1.0~rc.1` below `0.1.0`. A release maps the tag's version, CI
maps `0.0.0-ci.<commit>`, and `check-deb.sh` reads `DEB_VERSION` from the
environment. `npm run build` writes the icons and `toolkit-minimums`, the
`toolkit.ts` minimums one tool per line, which every package carries in its
resources for `install.sh`. The icon is two committed drawings,
`icon/bunki.svg` (a dispatch tree on the indigo tile) for 64 pixels and up
and `icon/bunki-small.svg` (the tree cut to one generation) below that.
`scripts/make-icon.mjs` draws them with a reader of its own, which refuses
any element, attribute, colour form or path command outside the small subset
the drawings use, so it fetches and installs nothing and writes the same
bytes every run: `dist/icons/<n>x<n>.png` at 16, 24, 32, 48, 64, 128, 256 and
512 pixels (linux.icon in `electron-builder.yml`; the deb installs each under
`/usr/share/icons/hicolor`, the tarball carries the 512-pixel one as
`bunki.png`), and `dist/bunki.icns` (mac.icon), whose images keep Apple's
margin of 100 pixels in 1024. `test/icon.test.mjs` covers the reader, the
sizes and the .icns; `check-deb.sh`, `check-tar.sh` and `check-zip.sh`
compare the packages' icons with the files the build drew. To change the
icon, edit the drawings. `package:linux` makes both the deb and
`bunki-<version>-linux-x64.tar.gz`, the app folder with `bunki.png` and the
launcher entry template `bunki.desktop.in` (from `linux/`) at its top.
`scripts/add-launcher.sh` then repacks the tarball, owned by root, with
`bunki-launcher` (from `linux/`) beside `bunki`: a `sh` script that starts
`bunki` with `--no-sandbox` only while
`/proc/sys/kernel/apparmor_restrict_unprivileged_userns` reads `1`, as on
Ubuntu 24.04, where a per-user copy has no AppArmor profile. It's added after
the build so the deb, made from the same app folder, never holds it.
`scripts/check-launcher.sh` runs it against a stub `bunki` and a stand-in
sysctl file. `scripts/check-tar.sh` checks the tarball as `check-deb.sh`
checks the deb, fuses included, and also `bunki-launcher`, root ownership and
every entry's mode and symlink target; CI checks that both fail a package
whose bunki can run as Node, and that `check-tar.sh` fails a tarball without
`bunki-launcher` or with it not executable.

## The macOS packages

The electron
package's script fetches only one architecture into
`node_modules/electron/dist`, so it runs once per architecture and each
runtime moves to `build/electron/darwin-<arch>`, which the `package:mac:*`
scripts name. The apps are ad-hoc signed; electron-builder skips signing on a
pull request unless `CSC_FOR_PULL_REQUEST` is `true`, which CI sets.

CI and a release run those scripts through `scripts/package-mac.sh <arch>`,
which runs the whole command once more when dmgbuild failed. dmgbuild is the
tool electron-builder makes the disk image with. It calls `/usr/bin/hdiutil`
itself, tries only a detach again, and loses hdiutil's exit code: whatever
hdiutil says, dmgbuild ends with 1. So a busy image can't be told from any
other dmgbuild failure, each of them gets the second run, and one that lasts
ends one run later. Any other failure ends at once, with its own exit code.
The script knows dmgbuild's failure by electron-builder's line
`<path>/dmgbuild process failed <code>`. Before the second run it detaches
that build's image if it's still attached and removes its app folder, zip and
images; if it can't, there's no second run. It detaches an image by its path,
with `hdiutil-retry.sh detach-image`, which looks the image's disk up right
before each try: a disk number can go to another image between two tries. A
second run is a warning on the job with dmgbuild's last lines: when it shows up
often, look for the cause. `scripts/package-mac_test.sh` checks this in the
Linux job against a stand-in npm and hdiutil, with the failure's line made by
the installed electron-builder, so an upgrade that words it another way fails
there.

`scripts/check-zip.sh` unpacks a zip with `ditto` and checks the signature,
each binary's architecture, bunki-core's build settings and commit, the
minimum macOS version, the bundled pages, `toolkit-minimums`, the fuses and
that no file but a Mach-O binary holds `no-sandbox` or
`ELECTRON_DISABLE_SANDBOX`; with `--app <bunki.app>` it checks an app folder
in place. `scripts/check-dmg.sh` attaches an image read-only at a private
mount point, checks for `bunki.app` and the `Applications` link, runs
`check-zip.sh --app` on the mounted app and detaches the image however it
ends. Its attach and detach, and every hdiutil call in CI's image self-test,
go through `scripts/hdiutil-retry.sh`, which tries a busy image (exit 16)
again up to five times three seconds apart. A busy detach that only unmounted
the image is tried again on the image's disk, and one that took the image off
after all counts as done. When both of `check-dmg.sh`'s detaches by mount point
fail, it detaches the image by its path, if `hdiutil info` listed it by that
path after the attach. An image counts as gone only when `hdiutil info`
succeeds and lists every image it says there is; an empty or incomplete answer
is a failure, and nothing more is detached by path. When an
hdiutil command fails for good, `hdiutil-retry.sh` keeps hdiutil's exit code
and prints to stderr, after hdiutil's own message, the command, the code and
what `hdiutil info` and `df -h` say. It refuses `-quiet`, which hides that
message: send stdout to `/dev/null` instead. `scripts/check-dmg_test.sh` checks all of it but the length of the
wait against a stand-in hdiutil in the Linux job. CI also checks that `check-zip.sh` fails an Apple Silicon zip holding
the Intel bunki-core, a bunki that can run as Node and a script setting
`ELECTRON_DISABLE_SANDBOX`, and that
`check-dmg.sh` fails an Apple Silicon image with no `Applications` link, the
Intel bunki-core and a script passing `--no-sandbox` (a writable copy of the
image just built, from `hdiutil convert`, changed in place while attached),
then installs the
runner's zip with `install.sh` as on Linux, checking the installed app's
signature:

## The pinned build packages

`overrides` in `desktop/package.json` pins packages that electron-builder's own
packages bring in. They still ask for older majors of `tar`, `minimatch` and
`node-gyp` than bunki builds with, so an entry names the major a package asks
for (`tar@7`) and gives the one exact version it gets instead. node-gyp is there
because its version 12 can't use tar 8.

A pin reaches only the packages that ask for the major it names, which is why
`tar` has two. `tar@7` covers app-builder-lib, and `tar@8` covers node-gyp, which
asks for tar 8 itself. Without the second, only the lock file held node-gyp's
copy, and raising `tar@7` alone left it at the old version. Change the pins of one
package together, always to the same version.

To change a pin, edit `desktop/package.json`, then in `desktop/` run
`npm install --package-lock-only --ignore-scripts`. Read the lock file's
difference and `npm ls <package> --package-lock-only`: only the pinned package and
what it asks for may move, and nothing may be called invalid. npm sometimes keeps
an old copy, as it did with `minimatch`. Then take that entry, and those of the
packages under it that have to move, out of the lock file and run the command
again. Let npm write the entries; don't type them in. `npm ci --ignore-scripts`
then installs from the lock file and checks each package it downloads against its
`integrity`.

A pin on an older major can go once no package asks for that major any more, since
it then replaces nothing. `tar@8` is there only to keep node-gyp on the same copy,
so it goes together with `tar@7`. While a pin is there, a later version of the
package needs an edit in `desktop/package.json`.

## The Homebrew cask's install test

`test-cask-install.sh` needs Homebrew: it fills the cask from a
`checksums.txt` over those four files, runs `brew style` and `brew audit
--cask` on it in a local tap, installs it from the local zips into a
scratch Applications folder, uninstalls it, and checks a wrong SHA-256
fails the install.
