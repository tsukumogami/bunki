# CI

Read this before changing `.github/workflows/ci.yml`, and before merging. The commands it calls "above" are the ones in [CLAUDE.md](../../CLAUDE.md).

`.github/workflows/ci.yml` runs the jobs below on pull requests and on pushes to
`main`. A draft pull request runs the Linux ones only: the three macOS jobs,
`core-macos`, `desktop-macos` and `install-route-macos`, are skipped until it's
marked ready, which starts a new run of every job at the same head and cancels
one still going. Re-running all of a draft's run includes them too; re-running
only its failed jobs can leave them skipped. A run on `main` is always complete
and never cancelled. Branch protection requires none of these jobs today, so a
skipped or unfinished macOS job doesn't stop a merge: before each merge, check
that all three ran and passed at exactly the final head.

When a draft is marked ready seconds after a push, GitHub may start no second
run, and the only run skipped the macOS jobs. The pull request then shows
`macos-ran` red, with a message that names the skipped jobs. Run the command it
gives, `gh run rerun <run id>`: it starts the whole run again, the macOS jobs
included, and `macos-ran` with it. Re-running `macos-ran` alone, or only the
failed jobs, can leave them skipped. When the message says the draft state
couldn't be read, do the same if the pull request is ready; if it's a draft,
re-run `macos-ran` alone. A job is skipped too when one it waits for doesn't
pass. On a ready pull request the message names those jobs: fix them first, and
when the fix is a push, its own run is enough.

One case shows nothing red: the pull request is marked ready after `macos-ran`
has looked, and GitHub starts no new run. The check before each merge is all that
finds that one, so a green `macos-ran` doesn't replace it. The way out is the same.

A release waits for these jobs, except the ones it leaves out, so a new job goes into the
`required-checks` list of `prepare-release.yml` in the same pull request, or into
`.github/workflows/release-unlisted-jobs.txt` with the reason a release doesn't
wait for it. `release-required-checks.yml` fails until it's in one of them, and
also when a job of another workflow takes a name on the list
([releases](releases.md)).

- `skeleton` checks that the required files exist and aren't empty, that
  `LICENSE` is the unmodified Apache-2.0 text, that every YAML file parses, and
  runs actionlint on the workflows. Keep its name, since branch protection may
  require it by name.
- `page` installs the page's packages, builds the page and uploads `ui/dist` as
  the `ui-dist` artifact. Every job below that downloads `ui-dist` waits for this
  one, so a page that doesn't build skips them all.
- `ui` runs the page's commands above. No job waits for it, so the long jobs
  don't wait for the page's tests. When one of its checks fails, the run is red
  and the long jobs still run. A failing page test turns `core` on Linux red
  too, about a quarter of an hour in: its step that draws the served task list
  runs all the page's tests, and the steps after that one don't run.
- `core` downloads `ui-dist` and runs the core's commands above on Linux, and
  `core-macos` runs the same steps on macOS through a YAML alias, so a step is
  written once. The two checks are named `core (ubuntu-latest)` and
  `core (macos-latest)`, the names `prepare-release.yml` lists. gofmt,
  golangci-lint, the lint-guard fixture and govulncheck run on Linux
  only, since what they check doesn't differ by OS; strace runs on Linux only,
  since macOS runners have no equivalent. On Linux it also checks out shirabe
  at v0.75.0 and checks bunki's list of the kinds that open a pull request
  against it, failing if that test was skipped. On both it measures what an idle
  core takes without the race detector, which adds processor time of its own, and
  fails if nothing was measured. Also on Linux only, it
  runs the page's tests on the task list the end-to-end test was served
  (`BUNKI_E2E_TASK_LIST` keeps it, `BUNKI_TASK_LIST_DOC` hands it on), and fails
  if the list is missing or empty or the one test that draws it was skipped. In
  the `ui` job and in a local `npm test` there's no list, so that test skips.
  The workflow says why at each step.
- `desktop` downloads `ui-dist` and runs the desktop app's commands above on
  `ubuntu-24.04` (adding `bunki-launcher` to the tarball, running
  `check-launcher.sh` and checking the deb holds no `bunki-launcher`),
  checks that `check-deb.sh` and `check-tar.sh` fail a package
  whose bunki can run as Node and `check-tar.sh` a tarball whose
  `bunki-launcher` is missing or not executable, checks the tsuku recipe
  and installs it from the tarball, then uploads the deb and
  the tarball as their own downloads kept 14 days, with their SHA-256 in
  the job summary. A pull request from a fork runs the checks and the tests but uploads nothing.
- `desktop-macos` downloads `ui-dist` and runs the macOS zips' and images'
  commands above on `macos-latest`, then checks that `check-zip.sh` fails a
  zip holding the other architecture's bunki-core, a bunki that can run
  as Node and a file that turns the sandbox off, and that `check-dmg.sh`
  fails an image with no `Applications` link, the other architecture's
  bunki-core and a file that turns the sandbox off, leaving it detached,
  validates the tsuku recipe and checks the runner's zip unpacks to a signed
  `bunki.app`, runs the Homebrew cask
  checks and, with the app from the Apple Silicon zip, `npm run test:feed`
  ([its notes](desktop-installed-test.md#the-shared-worker-in-the-packaged-app)),
  and uploads each zip and image as its
  own download kept 14 days, with their SHA-256 in the job summary. A pull
  request from a fork runs the checks but uploads nothing.
- `install-route` and `install-route-macos`, which share their steps the same
  way and are named `install-route (ubuntu-24.04)` and
  `install-route (macos-latest)`, download `ui-dist`, build the deb on
  `ubuntu-24.04` and the Apple Silicon zip on `macos-latest`, and run
  `packaging/test-install.sh`
  with `--real-installers`: `install.sh` with the real install scripts of
  niwa, koto and shirabe and a stand-in `claude`, in a fresh home. They fail on
  a changed file the guide or the README doesn't name, on a tool or plugin the app's own
  check refuses, and on a second run that doesn't skip them all. When the only
  thing wrong is a tool's installer that couldn't be downloaded, because its
  server was out of reach, `packaging/repeat-on-outage.sh` runs the whole check
  again from a new home, twice at most, after 30 and then 60 seconds. Each
  repeat is a warning on the run's page that names the file, so a green run can
  still show an outage. Every other failure is red at once, and so is one beside
  a failed download, a 404, and an installer that arrives and then fails.
  `failed_downloads` in `packaging/test-install.sh` lists curl's errors that
  count. Both jobs have the read-only token and upload nothing. Only they and
  `published-install.yml` run those installers. `prepare-release.yml`'s
  `required-checks` names both runs.
- `snapshot` runs the release configuration's commands above on Linux, with the
  workflow's read-only token, so a broken `.goreleaser.yaml` fails before a tag
  is pushed.
- `macos-ran` runs last, on pull requests only, and fails when a job was skipped
  and the pull request isn't a draft. It asks GitHub for the draft state at that
  moment, since the one in the run's event can be out of date, and fails too when
  it can't read it. On a draft it's green. A failed job doesn't stop it, and in a
  cancelled run it doesn't run. A new job goes into its `needs`, or
  `scripts/check-macos-ran_test.sh` fails. A job that a ready pull request skips
  on purpose has to be named in `scripts/check-macos-ran.sh`; there is none today.

`.github/workflows/published-install.yml` checks what a person gets today. On a
clean `ubuntu-24.04` and a clean `macos-latest` runner it runs the README's
install command, as printed at the latest published release's tag, against that
release, in a fresh home with no override. `packaging/test-published-install.sh`
passes when the command reports the app at that version and niwa, koto, shirabe
and the plugin as `installed`, and the installed app, started by
`packaging/ask-installed-app.mjs`, opens bunki-core's page and not its
tool-check page. Claude Code is a stand-in. The job summary says how long the
command took; however long that is, it fails nothing, so the install jobs set no
time limit (the installed app does have a minute to open its page). It
runs after each run of the Release workflow (which publishes with
`github.token`, so its release starts no workflow by itself), on a release
published by hand, every day, by hand, and on a pull request that changes the
check. It installs software, so the script refuses outside GitHub Actions. The
workflow runs `packaging/test-readme-command.sh` before it, which tests the
README reader and runs anywhere.

The release and its README are read by `packaging/read-published-release.sh`, in
a step of its own before anything is installed. Each read is tried four times
within about three minutes, and the step fails for one reason: GitHub couldn't
be read, which it says in those words. A release or README that GitHub answers
is missing isn't that; the install check then fails and names it.

Whoever cuts a release reads the newest run of this workflow twice: before the
release is cut, since a broken installer or download would reach whoever installs
the new one too, and again after it's published, when the run that follows the
Release workflow has ended. No issue tells them about that second run, since only
the daily run writes one.

When the daily run fails, its `tell-maintainers` job opens an issue titled "The
daily published-install run failed", from `github-actions[bot]`, with the run's
link, which system's job failed, and whether the install failed, GitHub couldn't
be read, a step before or after the install failed, or the job didn't finish. The
checks that failed are in the linked run's summary: the job uses nothing the install
jobs wrote, since those run other projects' installers. While that issue is open:

- a later failed run adds a comment;
- the first run that passes after a failure says so in a comment, and further
  passing runs add nothing;
- no run closes it. Close it once the cause is known. A failure after that opens
  a new issue, and passing runs with none open write nothing.

The job finds the issue by its author and either its title or a hidden marker in
its text, so changing one of those, or the `nightly-failure` label, loses
nothing. When it can't read how the install jobs ended, the open issues or their
comments, or can't write the issue or the comment, the job is red and nothing is
opened. When only the label can't be put on, the issue stays and the job passes
with a warning. A run started again by hand from a daily one counts as a daily
run, and its link names the attempt. Runs from a pull request, a release or by
hand never write. `packaging/install-run-issue.sh` is the job's script; it and
the reading script are tested against a stand-in for `gh` by the `alert-tests`
job, on Linux and macOS, on a pull request that changes the check.

`skeleton` also fails when `CLAUDE.md` is over the limit its step sets
(`CLAUDE_MD_LIMIT`, in bytes, counted with `wc -c`). Every session loads that file whole, so a note about one part of bunki
goes to the page under `docs/notes/` its subject belongs to. The limit leaves
room for a new command or a new line in the index, not for a component's notes.
