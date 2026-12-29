# release extension: bunki

bunki's declarations for shirabe's `/shirabe:release`, read when it cuts a
bunki release. The skill creates the draft with the notes and dispatches
`.github/workflows/prepare-release.yml`, which pushes the tag; the tag runs
`.github/workflows/release.yml`, which builds every asset, puts them on the
draft and publishes it.

## Before a release

Read the newest run of the `Published install` workflow
(`.github/workflows/published-install.yml`) before the release is cut, and again
after it's published, once the run that follows the Release workflow has ended.
[docs/notes/ci.md](../../docs/notes/ci.md) says why.

The README of the commit being released has to cover the version. A minor or
major release needs the link under the README's Status heading,
`/releases/tag/v<version>`, to name exactly that version, and the pull request
that brings its feature is the one that changes it. A patch release needs no
README change while the README names the same minor version, nothing newer and
no prerelease: a README naming 0.10.0 covers 0.10.1 and 0.10.2, and one naming
0.10.0-rc.1 covers neither.
`scripts/check-readme-version.sh <version>` checks it: `prepare-release.yml`
runs it before it pushes a tag, a dry run included, and `release.yml` runs it
on the tagged commit before it builds anything. The link opens once the
release it names is published.

A prerelease tag is pushed by hand, so `prepare-release.yml` never sees it.
`release.yml` checks the tagged commit itself, for every tag, before it builds
anything:

- the README names that prerelease (`/releases/tag/v0.11.0-rc.1`, say);
- every job of `ci.yml` that `prepare-release.yml` lists is green in its run for
  the push to main, or to the maintenance branch the commit is on. The check
  doesn't wait for that run, so wait for it before you push the tag; a tag refused
  for it needs the job re-run once CI is green;
- the hand-run record below covers the version and is current. The hand run needs
  no tag, so make it and merge its record before you push one. A record made for
  0.11.0-rc.1 covers 0.11.0 too while it's current, unless it rests on a waiver,
  which is for the one version it names.

Once all three hold, tag the commit of main you checked and push the tag:

```bash
git fetch origin main
git tag -a v0.11.0-rc.1 -m "bunki 0.11.0-rc.1" <commit>
git push origin v0.11.0-rc.1
```

A tag it refuses builds and publishes nothing, and the failed step says what to
do next. When that's to delete the tag, and the version was never released,
delete it on GitHub and in your checkout, then tag the right commit as above:

```bash
git push origin --delete v0.11.0-rc.1
git tag -d v0.11.0-rc.1
```

Don't re-run the refused run after that: it's for the first commit, and it stops
because the tag now names another. If the version has a draft release, keep it,
since it can hold the notes.

A tag runs the `release.yml` of its own commit, so one on an older commit, or on a
branch cut before these checks, isn't held to them all: commits up to v0.9.9 check
none of the three, and those from v0.10.0 to v0.14.0 only the README. Tag a current
commit of main. Where the checks are there, a tag on any other branch is refused,
except on a maintenance branch, named `release/<major>.<minor>`. Nobody pushes to
one except through a pull request.

A patch released from a maintenance branch is dispatched with that branch in both
places, and with the commit to release:

```bash
gh workflow run prepare-release.yml -R tsukumogami/bunki --ref release/0.16 \
  -f version=0.16.1 -f tag=v0.16.1 -f ref=release/0.16 -f commit=<full sha>
```

`ref=main`, which the skill writes, is wrong for it: with no commit named, it could
tag main's newest commit as the patch, since main's README still names the same minor
version until the next one's feature is merged. With the commit named, the shared
release workflow refuses one that isn't on the branch in `ref`, so a wrong branch
stops the release.
[docs/notes/releases.md](../../docs/notes/releases.md) says how such a patch is made.

What hosted tests can't show has to have been tried by hand in the last 7 days,
for this minor version of bunki and on Claude Code's newest one. A dispatched
agent session does that, not the owner. The run uses the niwa, koto, shirabe and
Claude Code that are installed and doesn't ask whether they're the newest, so
have them up to date first. The session runs this from the repository root, in
the background, on the code to be released:

```bash
scripts/hand-run.sh <version>
```

When the checkout is in another niwa instance than the session's own, add
`--instance <folder>` with a folder in the session's. The command starts one
real session, takes it through every `hand:` line of `docs/window-list.md`,
removes it and writes `docs/window-hand-run.md`. Its exit status says what came
of it:

- 0: every step passed. Merge the record.
- 1: a step failed, and the record says which.
- 2: no record was written, and the earlier one is left as it was. It couldn't
  run the steps, a signal ended them, it can't tell which Claude Code ran the
  session, or it couldn't write the record. It prints which.

A session it couldn't remove changes none of these and stops no release. The
record's `removal` line and the output name it. The output also has the commands
that remove it or, when niwa never gave that session's id, the name to look for
in niwa's list.

The record has to be merged and the release cut within 7 days of the run. When
`prepare-release.yml`'s `release` job fails, start a new dispatch rather than
re-running the failed job, which would keep the record check's earlier result.
When its `window-record` job refuses, merge a new record, or the waiver below,
and start a new dispatch too: a re-run reads the same commit again, so it only
helps when Claude Code's newest version couldn't be read. A failed step blocks
the release unless the owner waives it, for that one version of bunki. The
waiver is five lines under the step's result in the record, and the next version
needs a new one:

```markdown
- interrupt-a-session: fail (no reply to PING3 within 60 seconds)
  - waived for bunki: <version>
  - fails: <what doesn't work>
  - means: <what that means for a person using the window>
  - waived by: <who>
  - waived on: <yyyy-mm-dd>
```

## Release checks

- `scripts/release-preflight.sh`: fail when `scripts/check-window-record.sh`
  refuses the record of the hand part for `RELEASE_VERSION` on the commit being
  released, `RELEASE_COMMIT` or else `HEAD` (prepare-release.yml asks it again
  before it tags; with `RELEASE_VERSION` unset the record isn't checked, and a
  note says so); when the repository has no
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
