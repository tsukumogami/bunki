# Releases

Read this before cutting a release, or changing a release workflow, `install.sh`, the Homebrew cask, the apt repository or the tsuku recipe. The package commands are in [CLAUDE.md](../../CLAUDE.md#build-and-test), and what `install.sh` must keep the same as the app and the guides is in [install-docs.md](install-docs.md). Read the newest `Published install` run before the cut and again after publishing: [ci.md](ci.md) says who reads it, when and why.

## Cutting a release

A release is cut with `/shirabe:release`, never by pushing a tag by hand. The
skill reads `.claude/shirabe-extensions/release.md` (its release check,
`scripts/release-preflight.sh`, and the tsuku update and checks it runs on
the releaser's machine afterwards), creates a draft release with the notes,
and dispatches `.github/workflows/prepare-release.yml`. That calls shirabe's
reusable release workflow, which refuses unless every job of `ci.yml` on the
`required-checks` list is green on the release commit, then tags the
commit `v<version>` with the notes as the tag's message and pushes the tag
with the secret `RELEASE_PAT` (a tag pushed with github.token starts no
workflow). Which commit that is, the job `commit` settles once, first: the one
the dispatch names, or else the branch's tip at that moment. Every later job
takes it from there. The job also refuses a tag that isn't `v` and the version.
bunki has no `.release/set-version.sh`: the version lives only in
the tag, so the push carries no commit, which main's branch protection would
refuse. Before that call, the job `readme-version` runs
`scripts/check-readme-version.sh` on the commit being released with a
read-only token, and the `release` job needs it, so a README that
doesn't cover the version pushes no tag. A minor or major release and a
prerelease need the link under the README's Status heading to name exactly
that version, and the pull request that brings a minor or major release's
feature changes it. A patch release (patch above 0, no suffix) also passes
when the README names the same major and minor version with a lower patch
number and no suffix, so it needs no README change; a README naming a newer
version never passes.

While main collects changes for the next minor version, a patch of the last one is
released from a maintenance branch, named `release/<major>.<minor>` and nothing
more: `release/0.16`, made from the tag `v0.16.0`. Nobody pushes to a maintenance
branch except through a pull request: each fix goes in through one with that branch as
its base, and the push of its merge runs `ci.yml` as on main. The README needs no
change there. The hand-run record has to be current on that branch, so a new one is
merged into it. Cut the release with the checkout on the branch, and name in the
dispatch the branch, twice, and the commit:
`gh workflow run prepare-release.yml -R tsukumogami/bunki --ref release/0.16 -f version=0.16.1 -f tag=v0.16.1 -f ref=release/0.16 -f commit=<full sha>`.
`/shirabe:release` writes `ref=main`, which is wrong for a patch: with no commit
named, it could tag main's newest commit as 0.16.1, since main's README still names
0.16.0 until the next minor version's feature is merged. With the commit named, the
shared release workflow refuses one that isn't on the branch in `ref`, so a wrong
branch stops the release. Release a patch before the next minor version is out.
GitHub calls the release published last the latest, whatever its number, so new
installs would go back to the patch.

The `release` job also needs `window-record`, which runs
`scripts/check-window-record.sh` on the same commit with a read-only token. It
reads `docs/window-hand-run.md`, the record of the last hand run, and refuses
the release when:

- there's no record, it can't be read, or a `hand:` line of
  `docs/window-list.md` has no result or a failed one the owner hasn't waived
  for this version;
- the record lists no niwa command, or has a line among them that isn't one;
- the record doesn't say, in the form the run writes, whether the run's own session
  was removed;
- the hand run was more than 7 days ago, or the record's time is more than five
  minutes ahead, since such a record would pass for longer than 7 days;
- it was made for an older minor version of bunki than this release;
- it was made on an older minor version of Claude Code than the newest, or the
  newest can't be read.

A session the run couldn't remove stops nothing. The run removes it with niwa
directly, so a refusal says nothing about bunki's own removal. The record and
the check's output name the session, for a person to remove by hand. niwa's list
shows that name with underscores for its hyphens and an ending of its own. The
check also prints what the record adds about a session that was removed, such as
that bunki's list still held it.

A newer minor version of niwa, koto or shirabe than the record names, or one
that can't be read, is a warning and holds nothing up. Patch versions never
count, so a patch release passes on the record of its minor version while that
record is 7 days old at most. The table at the top of the script, with the
7 days beside it, is the one place to change which tools stop a release and how
old a record may be. The five minutes stand just below, as `max_ahead_seconds`.

When the `release` job fails, start a new dispatch. GitHub's "Re-run failed jobs"
keeps the `window-record` result from before, so a record that has gone out of
date since would still pass.

When `window-record` itself refuses, merge a new record, or the owner's waiver for
a failed step, and start a new dispatch. Re-running the job reads the same
commit again, so it only helps when Claude Code's newest version couldn't be
read.

The preflight asks the same question first, on the releaser's machine and
before a draft exists, about the commit being released, so a record nobody has
merged doesn't count. To make a new record, a dispatched agent session runs
`scripts/hand-run.sh <version>`, and the file it writes is merged. Keep what
the run prints in a file outside the repository: when something fails, it says
more than the record does. It can hold session ids, folders of the machine and
niwa's own error text, so it's never committed.
`.claude/shirabe-extensions/release.md` has what its exit statuses mean, how a
waiver is written, how to run it in the background and which tools to update
first. The run also answers a question on bunki's card, after leaving it there for
20 seconds. A run where nothing is in the way takes about five minutes. It takes 30 at
most: up to five for its checks and bunki-core's build, then
up to 25 from bunki-core's first start to its last stop, removing its session
included. Up to 13 of those are a wait, when a program of the machine's own setup
still uses the session's folder or the workspace's check before a removal keeps
it. It stops itself at each limit; compiling the command itself comes
first and has none. "The hand run" in [core-tests.md](core-tests.md) says how it
works, and lists every command it can give niwa. A new command there, or a new
option on one of them, needs its own go-ahead from the maintainer before it's
used.

The first release of a minor version needs a hand run of its own. Run
`scripts/hand-run.sh <version>` with the new version on the code to be
released, merge the record, then cut the release. Nothing in the source changes
first, since the command is given the version. That also means the version in
the record is what the caller said it was preparing, and nothing proves the
code it ran on became that release. A pass prints the commit the record was
made on beside the one being released. Compare them: they differ at least by
the record's own pull request, which stops nothing.

`release-required-checks.yml` runs
`scripts/check-release-required-checks.sh` on any pull request that changes
a workflow, `scripts/`, the README, the release extension, the window's list
or its hand-run record, so a renamed `ci.yml` job can't silently refuse every
release, and tests it, the preflight, the job that settles the commit, the
README's version check, the record's, and the checks `release.yml` makes on a
pushed tag. It also runs `scripts/check-macos-ran_test.sh`, which isn't about a
release ([CI](ci.md)). `check-release-required-checks.sh` fails the other way round
too, when a job of `ci.yml`
isn't in the list. A job that can't be green on a release commit, one that runs
only on pull requests say, is left out with a line `<job id>: <reason>` in
`.github/workflows/release-unlisted-jobs.txt`; `macos-ran` is the one today. A job whose check
names can't be worked out fails until it gets names that can be, or is left out,
and one that calls a reusable workflow until it's left out.

Each name on the list also stands for one check only. The release reads the newest
result of a name on the commit, whichever workflow it came from, and `release.yml`
runs on the very commit a release checked. So the check fails when a job of
another workflow has a name on the list, whatever starts that workflow, and names
the job and its file, or both files when both run on every push to main. A matrix
job counts under each of its names and under its name without the values, which
GitHub reports when it skips the job. A job whose name or matrix can't be worked out, or
that calls a reusable workflow, fails when one of its checks could have a name on
the list; otherwise a run that passes prints a note about it. The other jobs of
`ci.yml` are held to the same rule, the ones left out of the list among them.

The tests of the record's check write records of their own:
a record a pull request changes isn't checked there. The dispatch takes `dry-run: true` to check everything, the README's
version and the hand-run record included, and tag nothing.

## The release workflow

Pushing a version tag (`v<major>.<minor>.<patch>`, optionally `-suffix`) runs
`.github/workflows/release.yml`; a prerelease tag, which the skill doesn't
cut, is still pushed by hand, and needs the README to name that prerelease:
`prepare-release.yml` can't push it, since the shirabe workflow it calls takes
only versions without a suffix.
Its `version` job, which every other job waits on, checks the tag's form and
then checks the tagged commit itself, for every tag:
`scripts/check-readme-version.sh`, `scripts/check-ci-green.sh` and
`scripts/check-window-record.sh`. A tag one of them refuses builds nothing and
publishes nothing, and the step says what to do next. Whether a release was
already cut from a later commit is something only `prepare-release.yml` asks.

`check-ci-green.sh` takes the job names from `prepare-release.yml`'s
`required-checks`, so there's one list, and their results from `ci.yml`'s own
newest run for a push of that commit to main or a maintenance branch, whose name the
script checks itself; a pull request's run doesn't
count, since it tests a merge with its base. It doesn't look them up by name among all
the commit's checks: `release.yml` had a job named `ui` too until after v0.14.0.
`check-release-required-checks.sh` now refuses such a name in a pull request, and
reading `ci.yml`'s own run doesn't depend on that. It doesn't wait: a release
cut the usual way has its tag on the commit `prepare-release.yml` found green.
Before pushing a prerelease's tag, wait for `ci.yml` on that commit; a tag refused
because it was still running passes when the job is re-run after it.
`scripts/release-tag-checks_test.sh` runs the `version` job's steps with
stand-ins for the checks, and fails when another job could run after one refused.
It fails too when a check's step names a variable other than the version and the
token, when the job or the workflow sets one, or when the job runs in a container,
which can: such a variable could change what a check reads.
It also fails when `prepare-release.yml` gains a job, a step or a release input it
doesn't know: a check added there belongs in the `version` job and in this test too.

A tag runs the `release.yml` of its own commit, so a tag on an older commit, or
on a branch cut before these checks, isn't held to them all. The commits up to
v0.9.9 check none of the three, and those from v0.10.0 to v0.14.0 only the README.
None of those looks again at which commit the tag names before it publishes, as
described below. Where the three checks are there, a tag on any branch but main
or a maintenance branch is refused, since only `ci.yml`'s runs for those count.

`.claude/shirabe-extensions/release.md` has the commands that push a prerelease's
tag and delete a refused one.

No job of `release.yml` may make a check with the name of one of `ci.yml`'s. A
release takes the newest check of each name on its commit, whichever workflow made
it, so a job skipped behind a refused tag would stop the next release of that
commit. `release-tag-checks_test.sh` compares the names as GitHub shows them, a
matrix job's included. Until after v0.14.0 the job `release-page` was named `ui`, so
a refused tag on such a commit leaves `ui` skipped there. Running `ci.yml`'s `ui` job
again on the commit frees it.

Its `linux` and `macos` jobs build, check and
install-test the deb, the Linux tarball and the two macOS zips, and build
and check the two macOS disk images, from the tagged commit, as above, with
a read-only token. So does the `core` job,
where goreleaser builds bunki-core with `.goreleaser.yaml` (Linux and macOS,
amd64 and arm64, always with `-tags embedui`) without publishing, skipping
its own page build (`--skip=publish,before`) so the archives embed the same
`ui-dist` as the packages. The read-only `assets` job puts those four
archives, the packages and `install.sh` in one folder and writes one
`checksums.txt` over them with `packaging/checksums.sh`. Only the `release`
job can write, and it checks out and builds nothing: it checks the assets
against `checksums.txt`, attests every file's build provenance, puts the
files on the tag's draft (the skill's, or one it creates from the tag's
message when there is none, failing on two drafts or leftover files), and
publishes it. Nothing is code-signed beyond the macOS
apps' ad-hoc signature.

The `release` job publishes only the files of the commit its tag names. A refused
tag can be deleted and pushed again on another commit while the first run goes on,
or before that run's `release` job alone is re-run. (A job that checks out the tag
stops by itself then.) So the job asks GitHub which commit the tag names, before
the attestation and again right before it publishes, and stops when that isn't the
commit it built, when the tag is gone and when GitHub gives no answer. A tag that
moves in the seconds between the second look and the publishing isn't noticed.

Stopped at the second look, the job leaves its files on the draft, which stays
unpublished. The next run for the tag replaces every file with the same name and
refuses to publish beside any other. One `release` job runs at a time for a tag,
so the first run can't upload over it. GitHub keeps only one more waiting and
cancels that one when a third comes; if the cancelled one was the right run's,
re-run it.

Keep the draft: it can hold the release's notes. A draft the first run made itself
has the message of the first tag as its notes, so read the notes over once the
release is out. `release-tag-checks_test.sh` runs the whole job with a stand-in
for `gh`.

## The install routes a release feeds

The release feeds six install routes, one procedure each under
`docs/install/`: the .deb and the .dmg, downloaded from the release and
opened by hand; `install.sh`; the Homebrew cask; the apt repository; and
tsuku's recipe. `install.sh`, fetched from
`releases/latest/download/install.sh`, installs the release's .deb with
`sudo apt-get install` on Ubuntu x86-64 (the one `_amd64.deb` line in
`checksums.txt`, downloaded into an owner-only `mktemp -d` folder), saying
first that it's about to ask for an administrator password; sudo runs only
`apt-get install` and `apt-get remove`, after a `sudo -v` check. Once the deb
is in, it removes the per-user copy earlier versions of the script unpacked
under `${XDG_DATA_HOME:-~/.local/share}` (version folders, `current` link,
launcher entry, icon), printing each path. On macOS 15 or later it stays per
user without sudo: `~/Applications/bunki.app` (copied with `ditto`,
signature kept). Another architecture, Linux without `apt-get`, a failing
sudo and macOS before 15 are refused before anything is downloaded. It
checks the download against `checksums.txt` and fails when neither
`sha256sum` nor `shasum` is there. Once the app is in, and on Ubuntu after
`sudo -k`, it brings niwa, koto and shirabe: `find_tool` looks for each where
the app does (the login shell's PATH and the folders `toolkit.ts` searches)
and compares its version with the package's `toolkit-minimums`; one the app
would accept is left alone, and for any other `ensure_tool` downloads that
tool's own `install.sh` from its main branch, whole, over HTTPS, and runs it
from stdin with no options, `sh` for niwa and `bash` for the others. Those
scripts aren't pinned or checked against a checksum, and they add a line to
the shell startup files. `ensure_plugin` then adds the shirabe plugin with the
`claude` the same search finds, unless the installed-plugins record lists it.
No `BUNKI_` variable reaches an installer or `claude` (`plain_environment`).
What a second search or the record says decides each result, a failed item
never stops the next, and the closing lines give the app, niwa, koto, shirabe
and the plugin in that order as `installed`, `updated`, `skipped` or `failed`,
a failed one with the command to run; the exit status is 1 when any failed.
`--app-only` leaves the tools and the plugin out, and then no startup file
changes. `--uninstall` removes bunki alone (on Ubuntu with `sudo apt-get
remove -y bunki`) and `--purge` the app's data too; `BUNKI_VERSION`,
`BUNKI_DOWNLOAD_BASE` and `BUNKI_TOOL_INSTALLER_BASE` (the last two `https://`
or `file://`, printed when set) override the version, the package's download
place and the tools' installers' (`<base>/<tool>/main/install.sh`), which
`packaging/test-install.sh` uses. That test's tool installers, `claude` and
`gh` are stand-ins that record what they receive, and so are sudo, apt-get and
dpkg-query on Linux unless `BUNKI_TEST_APT=real`, which the `desktop` and
`install-route` jobs and the release's `linux` job set so the deb is really
installed and removed on the runner. With `--real-installers`, which runs on
GitHub Actions only and which only the `install-route` and `install-route-macos`
jobs pass, it runs the route once with the tools' real installers instead, and
ends with status 75 when only their download failed ([CI](ci.md)). The Homebrew cask
`packaging/homebrew/bunki.rb` is a template `update-cask.sh` fills from a
release's `checksums.txt`. The `homebrew` job fills it from the published
`checksums.txt` and pushes it to `tsukumogami/homebrew-tap` as
`Casks/bunki.rb` with `packaging/homebrew/publish-cask.sh`, whose tap
address is a constant and whose token (`HOMEBREW_TAP_TOKEN`) reaches git
only as a `-c http.extraheader`; it stays off until the owner sets
`HOMEBREW_PUBLISH` to `true`, skips prerelease tags, and warns and does
nothing when the token is missing. The cask keeps quarantine. The `apt` job builds an apt
repository new from the release's deb, checked against the published
`checksums.txt`, signs it with `packaging/apt/build-repo.sh` and uploads it
to an S3-compatible bucket, never reading the bucket back; it stays off until the owner sets it up as
`packaging/apt/README.md` says. `packaging/apt/test-repo.sh` serves a
repository it builds over HTTP on 127.0.0.1, fetches the keyring from there
and reads it with apt through the README's source line; with
`BUNKI_TEST_APT=real`, which the `desktop` job sets, it also installs and
upgrades bunki through the system's apt, checks another key is refused, and
removes bunki, the source and the keyring on exit.

## The tsuku recipe

The tsuku recipe, `.tsuku-recipes/bunki.toml`, is read from main by
`tsuku install tsukumogami/bunki` (tsuku v0.16.0 or later), which takes the
version and the files from the latest release, so it works only once a
release exists. On Linux it installs the tarball under `~/.tsuku/tools/`
with a launcher entry running `bunki-launcher`, and prints a notice that
bunki runs without Chromium's sandbox on Ubuntu 24.04 and later; on macOS it
installs the zip for the Mac's architecture under `~/.tsuku/apps/`, linked into
`~/Applications`, and prints nothing. Both check the download against the
release's `checksums.txt`; the recipe pins no checksum. The notice's lines
are the ones `docs/install/tsuku.md` shows, its first a whole line under
that doc's heading "The sandbox exception on Ubuntu";
`packaging/tsuku/check-recipe.sh` checks that, that every address in the
recipe is under the release's download folder or the docs, that the recipe
never turns the sandbox off, and that its one app_bundle step, filled in as
tsuku fills it, names `bunki-<version>-macos-arm64.zip` on arm64 and
`bunki-<version>-macos-x64.zip` on amd64 under the release's download folder,
with `checksums.txt` and `bunki.app`, with a planted-violation `--self-test`.
That last check is static because tsuku v0.16.0 can't show the address
without a download: `tsuku eval --os darwin` fetches `checksums.txt` while it
builds the plan. `packaging/tsuku/test-recipe.sh` uses tsuku v0.16.0, built
from the commit that tag names (the commit is a constant in the script). On
Linux it installs the recipe against a package built on the machine. tsuku
can't be pointed at local files, so the test runs `core/tools/fakegithub`, an
HTTPS proxy with a certificate authority made for the run, which answers for
github.com, api.github.com and raw.githubusercontent.com with the recipe and
a release `v<version>` holding the package, and refuses every other host;
tsuku trusts it through `SSL_CERT_FILE` and runs under strace, and the test
fails on any write outside its scratch folder or any sudo. On macOS it
installs nothing: Go there trusts only the system's trust settings, and a
hosted runner refuses to let a job change them (`security authorizationdb
write` answers `NO (-60005)`), so the install from a real release is checked
by hand on a Mac. It runs `tsuku validate --json` on the recipe with both
proxies at a closed port, unpacks the zip with `ditto` to `bunki.app` alone
and runs `codesign --verify --deep --strict` on it, needing neither root nor
the network. `packaging/tsuku/macos-path_test.sh` runs that path on any
system with stand-ins for `uname`, tsuku, `ditto`, `codesign`, and `sudo`
and `security` answering as the runner did, and fails if it runs either.
