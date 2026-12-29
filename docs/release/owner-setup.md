# Owner setup for bunki's releases

Pushing a tag `v<version>` builds and publishes a GitHub release with no
setup: the .deb, the Linux tarball, the macOS zips and disk images, the
bunki-core archives, `install.sh` and `checksums.txt`. Two routes publish
somewhere else afterwards, and only the repository's owner can set them up:
the apt repository (the `apt` job in `.github/workflows/release.yml`) and the
Homebrew cask (the `homebrew` job). Each stays off until its switch is set,
and skips prerelease tags (any tag with a `-`). With a switch on and a
setting missing, the job prints a warning naming what's missing, publishes
nothing, and the release itself still goes out.

Secrets and variables below are set in the repository's Settings, under
Secrets and variables > Actions.

## Cutting a release

A release is cut with `/shirabe:release`, which dispatches
`.github/workflows/prepare-release.yml` to tag and push. That needs one
secret:

- [ ] **Secret `RELEASE_PAT`:** a token that can push tags to
      `tsukumogami/bunki` (a fine-grained token with Contents: read and
      write on this repository). The tag is pushed with it because a tag
      pushed with the workflow's own token starts no workflow, so the
      release would never build. `scripts/release-preflight.sh`, which the
      skill runs first, fails while it's missing.

## apt repository

[`packaging/apt/README.md`](../../packaging/apt/README.md) has the detail for
each step.

- [ ] **Bucket and address.** Make an S3-compatible bucket (Cloudflare R2
      with a public custom domain, or Amazon S3 behind CloudFront), serve it
      at a public HTTPS address, and make an access key that can list, read
      and write that bucket only. Put the address in
      [`docs/install/apt.md`](../install/apt.md) in place of `<address>`, and
      remove its note that the repository isn't live yet.
- [ ] **Signing key and its expiry.** Make a key used only for this
      repository, with no passphrase, on a machine you trust, and note its
      expiry:

      ```bash
      export GNUPGHOME="$(mktemp -d)"
      gpg --batch --passphrase '' --quick-gen-key 'bunki apt repository <you@example.com>' ed25519 sign 2y
      gpg --armor --export-secret-keys > bunki-apt-private.asc
      ```

      Keep `bunki-apt-private.asc` offline once it's stored as a secret.
- [ ] **Rotating the key.** Before the expiry, either extend the key
      (`gpg --quick-set-expire <fingerprint> 2y` in the same `GNUPGHOME`,
      then export it again) or make a new one as above. Either way, store the
      new export as `APT_GPG_PRIVATE_KEY`, then open the latest release's
      run of the release workflow under the repository's Actions tab and
      re-run its `apt` job, which uploads the new `bunki-archive-keyring.gpg`.
      The workflow starts only on a tag push, so there's no separate button
      to run it; a new release tag publishes the new key too.
      People who added the old key fetch the new one as
      [`docs/install/apt.md`](../install/apt.md#when-the-key-changes) says.
- [ ] **Secret `APT_GPG_PRIVATE_KEY`:** the contents of
      `bunki-apt-private.asc`.
- [ ] **Secret `APT_S3_ACCESS_KEY_ID`:** the bucket access key's ID.
- [ ] **Secret `APT_S3_SECRET_ACCESS_KEY`:** the bucket access key's secret.
- [ ] **Variable `APT_S3_ENDPOINT`:** the S3 API endpoint, for R2
      `https://<account id>.r2.cloudflarestorage.com`.
- [ ] **Variable `APT_S3_BUCKET`:** the bucket's name.
- [ ] **Variable `APT_PUBLISH` set to `true`**, last, once everything above is
      in place.

## Homebrew tap

- [ ] **The tap repository.** Create the public repository
      `tsukumogami/homebrew-tap`. It can start empty: the `homebrew` job's
      first push creates `Casks/bunki.rb` on `main`. Homebrew reads it as the
      tap `tsukumogami/tap`.
- [ ] **The token.** Make a fine-grained personal access token with the
      resource owner `tsukumogami`, access to the one repository
      `tsukumogami/homebrew-tap`, the permission Contents: read and write and
      nothing else, and an expiry date. Note the date: the job warns and
      publishes nothing once it lapses, until you make a new one.
- [ ] **Secret `HOMEBREW_TAP_TOKEN`:** that token.
- [ ] **Variable `HOMEBREW_PUBLISH` set to `true`**, last.

## The first tag

- [ ] **Before tagging,** check that the manual Ubuntu 24.04 check of the
      .deb passed: a CI-built .deb installed with `sudo apt install ./<file>`
      opens from the app grid and runs sandboxed. The first tag waits on it.
- [ ] **Name the version in the README.** On `main`, the link under the
      README's Status heading has to end in the tag you're about to push,
      `/releases/tag/v0.1.0` for 0.1.0. If it doesn't, merge a pull request
      that changes it first: the release workflow refuses a tag the README
      doesn't cover, and builds nothing. Every minor or major release and
      every prerelease needs its exact version there. A later patch release,
      0.1.1 say, needs no change while the README names an earlier 0.1
      release that isn't a prerelease.
- [ ] **Check the commit.** The release workflow also refuses a tag, and
      builds nothing, unless every job of `ci.yml` that `prepare-release.yml`
      lists is green on the tagged commit and `docs/window-hand-run.md` there
      holds a current hand run for the version. `docs/notes/releases.md` says how one is made.
- [ ] **Push the tag** from an up-to-date `main`, for example for 0.1.0:

      ```bash
      git switch main
      git pull --ff-only
      git tag -a v0.1.0 -m "bunki 0.1.0"
      git push origin v0.1.0
      ```

- [ ] **Afterwards, check:**
  - The release workflow's run for the tag is green, and the `apt` and
    `homebrew` jobs either ran or printed a warning naming what's missing.
  - The release page lists `bunki_0.1.0_amd64.deb`,
    `bunki-0.1.0-linux-x64.tar.gz`, `bunki-0.1.0-macos-arm64.zip`,
    `bunki-0.1.0-macos-x64.zip`, `bunki-0.1.0-macos-arm64.dmg`,
    `bunki-0.1.0-macos-x64.dmg`, the four `bunki-core_0.1.0_*.tar.gz`
    archives, `install.sh` and `checksums.txt`, and
    `sha256sum --check checksums.txt` in a folder holding all of them
    prints `OK` for each.
  - With apt on, `<address>/dists/stable/InRelease` and
    `<address>/bunki-archive-keyring.gpg` are there, and the steps in
    [`docs/install/apt.md`](../install/apt.md) install bunki 0.1.0 on
    Ubuntu 24.04.
  - With Homebrew on, `tsukumogami/homebrew-tap` has a commit
    `bunki 0.1.0` with `Casks/bunki.rb`, and
    `brew install --cask tsukumogami/tap/bunki` installs it on a Mac.
  - The install script's one-line command, from the README, installs the
    release on Ubuntu 24.04 and on macOS.
