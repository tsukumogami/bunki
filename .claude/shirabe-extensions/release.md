# release extension: bunki

bunki's declarations for shirabe's `/shirabe:release`, read when it cuts a
bunki release. The skill creates the draft with the notes and dispatches
`.github/workflows/prepare-release.yml`, which pushes the tag; the tag runs
`.github/workflows/release.yml`, which builds every asset, puts them on the
draft and publishes it.

## Release checks

- `scripts/release-preflight.sh`: fail when the repository has no
  `RELEASE_PAT` secret (prepare-release.yml pushes the tag with it, since a
  tag pushed with github.token starts no workflow), or when
  `.release/set-version.sh` exists (the release would then push a version
  commit to main, which main's branch protection refuses).

## After release

Run in order once the release is published. The version check stops the list
before the app check when the update didn't land the new release (tsuku
hasn't seen it yet, say).

- `tsuku update bunki`: update the installed bunki to the newest release.
- `tsuku list | awk -v v="$RELEASE_VERSION" '$1 == "bunki" && $2 == v && $3 == "(active)" { found = 1 } END { exit !found }'`:
  fail unless tsuku lists the released version as bunki's active one. It
  reads `tsuku list`, not `tsuku info`: with more than one version installed,
  `tsuku info` reports the oldest (tsukumogami/tsuku#2867), while `tsuku
  list` marks the active version `(active)`. awk compares whole fields, so
  0.3.1 doesn't match 0.3.10.
- `[ "$(uname -s)" != Darwin ] || test -d "${TSUKU_HOME:-$HOME/.tsuku}/apps/bunki-$RELEASE_VERSION.app"`:
  on macOS, fail unless the new app is in place under tsuku's apps folder.
