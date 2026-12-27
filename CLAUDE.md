# bunki

bunki is a desktop app for starting agent tasks and following each one through. It
builds on koto (workflow engine), shirabe (workflow skills) and niwa (workspace
manager), all in the tsukumogami org.

## Repo Visibility: Public

## Default Scope: Tactical

## Where the notes are

This file holds the commands, the rules every change follows and this index, and
CI fails when it grows past its size limit. Notes about one part of bunki are in
the pages below. Before you change something, read the page its subject belongs
to, and put your change's own notes there, not here. A subject with no page gets
a new one under `docs/notes/` and a line in this table.

By folder: for `ui/`, read the two `ui-` pages, `core-permission-requests.md` for
the permission card, and any other page the table names for your subject. For
`core/`, read
`core-guards.md` and the `core-` page that names your package or subject. For
`desktop/`, read the `desktop-` page that names your subject, or `packaging.md`
for its build and package scripts. For `packaging/`, read `packaging.md`,
`releases.md`, or `install-docs.md` for what the tests read in the guides.

| Read | when a change touches |
|------|-----------------------|
| [core-sessions.md](docs/notes/core-sessions.md) | how bunki-core runs niwa: the task list, starts, sends, held messages, makes, the conversation reader, removal, lineage; `core/internal/niwarun`, `tasks`, `held`, `makes`, `skills`, `transcript`, `conversation`, `lineage`, `refusal`, `watch` |
| [core-marks.md](docs/notes/core-marks.md) | a session's mark, the hand-off notice, sending to a waiting session, signals that leave the window; `core/internal/marks` |
| [core-koto-reads.md](docs/notes/core-koto-reads.md) | the steps, needs, wait, raiser and mode routes, the schemas; `core/internal/kotorun`, `steps`, `needs`, `waits`, `pagedata` |
| [core-permission-requests.md](docs/notes/core-permission-requests.md) | the plugin, `bunki-core hook`, the permission card, the change count; `core/internal/permreq`, `hookclient`, `shown` |
| [core-own-sessions.md](docs/notes/core-own-sessions.md) | `core/internal/sessions`, `core/internal/hostlib`, `permreq.Hosted` |
| [core-guards.md](docs/notes/core-guards.md) | anything bunki-core writes, dials, imports or runs, an API route, `core/internal/api`, `guard`, `appdata`, `appenv`, `fsread`, `child`, `wstrust`, `presence`, `readonlycheck`, `.golangci.yml` |
| [core-tests.md](docs/notes/core-tests.md) | a new Go test package, a test that needs a `HOME` or `PATH`, the scripted session, the fake niwa and koto, the sentinel, the strace allow-list, the timed tests, the hand run (`core/tools/handrun`) |
| [ui-look.md](docs/notes/ui-look.md) | the page's styles, tokens, contrast, fonts, Markdown reader and mark drawings |
| [ui-views.md](docs/notes/ui-views.md) | the rail, the band, the home view, the conversation, the new-session form, which of niwa's start warnings show, the question card, how a card keeps its place and drops stray clicks |
| [desktop-start.md](docs/notes/desktop-start.md) | the toolkit, setup and GitHub checks, how the app starts bunki-core, the tool-check and core-stopped pages |
| [desktop-windows.md](docs/notes/desktop-windows.md) | the app's windows, the workspace chooser, navigation, preload, notifications, quitting, fuses, and how bunki-core itself shuts down |
| [desktop-installed-test.md](docs/notes/desktop-installed-test.md) | `npm run test:installed`, or what it checks |
| [packaging.md](docs/notes/packaging.md) | how the deb, the tarball, the zips, the disk images and the icon are built and checked |
| [install-docs.md](docs/notes/install-docs.md) | the README, `docs/install/`, `docs/release/owner-setup.md`, and what `install.sh` repeats from the app and the guides |
| [releases.md](docs/notes/releases.md) | cutting a release, the release workflows, how `install.sh` works (what must change with it is in `install-docs.md`), the Homebrew cask, the apt repository, the tsuku recipe |
| [ci.md](docs/notes/ci.md) | `.github/workflows/ci.yml` and `published-install.yml`; also read it before merging |

## Rules for every change

Before merging, read the opening of [ci.md](docs/notes/ci.md): it says
which jobs to check at the final head.

Every word a person reads on the page or hears from a screen reader, and every
sentence bunki-core sends for the page, says "session". The names nobody reads
keep "task": file, package and component names, the `/api/tasks` routes, the
`bunki.task-list/v1` schema, the `tasks` and `task` fields, and the class names
the tests select by. Two tests hold that, each with planted violations:
`core/tools/wordcheck` (run by `go test ./...`) reads every string in
bunki-core's source and allows only the wire names it lists, and
`ui/test/words.test.tsx` renders every view from fixtures and reads every string
in `ui/src`. A new wire name that holds "task" goes on `wordcheck`'s list.

A change to what a person can do in the window edits its entry in
[window-list.md](docs/window-list.md) in the same pull request, and a new thing
they can do gets an entry. An entry is retired by deleting it in the pull request
that takes the behaviour away, whose description says why.

The CI job `skeleton` lists the required files; add a file to its list when it
becomes required too.

A prerelease's tag is pushed by hand. `release.yml` holds it to what every
release passes: the README names that version, every job of `ci.yml` is green on
the commit, and the hand-run record is current. A tag runs the `release.yml` of
its own commit, so one on an older commit, or on a branch cut before these checks,
isn't held to them all: commits up to v0.9.9 check none of the three, and those from
v0.10.0 to v0.14.0 only the README. Where they are there, a tag on any branch but main
is refused, a maintenance branch included, since only `ci.yml`'s runs for main count.

## Conventions

- Commit messages and pull request titles follow Conventional Commits
  (`feat:`, `fix:`, `chore:`, `docs:`, `ci:`).
- Pull requests are squash-merged; the commit takes the pull request's title and body.
- No emojis in code or committed documentation.
- No AI attribution or co-author lines in commits or pull requests.

## Build and test

The page, from `ui/` (Node 22):

```bash
npm ci --ignore-scripts
npm run typecheck
npm run lint
npm run contrast
node scripts/contrast.mjs --self-test
npm test
npm run build
```

The core, from the repository root (Go version from `go.mod`). The `embedui`
build and `readonlycheck` need `ui/dist`, so build the page first:

```bash
test -z "$(gofmt -l .)" || { gofmt -l .; exit 1; }
go vet ./...
go install "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.12.2"
golangci-lint run ./...
go run ./core/tools/lintfixture golangci-lint
go run ./core/tools/readonlycheck
go run ./core/tools/readonlycheck -self-test
go run ./core/tools/readonlycheck -self-test-deps
scripts/hand-run_test.sh
go run "golang.org/x/vuln/cmd/govulncheck@v1.1.4" ./...
go test -race -timeout 20m ./...
go run ./core/tools/schemagen -check
go test -run 'TestTaskListFixtures|TestTaskListRejectsInvalidSessions|TestTaskListSpeed' -v ./core/cmd/bunki-core
go test -run 'TestConversationFixtures|TestConversationSpeed' -v ./core/cmd/bunki-core
go test -run TestPromptness -v ./core/cmd/bunki-core
go test -run TestLoadWaits -v ./core/cmd/bunki-core
go test -run TestStraceAllowList -v ./core/cmd/bunki-core
go test -run 'TestStepsFixtures|TestStepsRoute' -v ./core/cmd/bunki-core
go test -run 'TestNeedsFixtures|TestNeedsRoute' -v ./core/cmd/bunki-core
go test -run TestFeedSchema -v ./core/cmd/bunki-core
go test -count=1 -run '^TestIdleCost$' -v ./core/internal/watch | tee "$RUNNER_TEMP/idle.txt"
grep -E '[0-9]m?s of processor time$' "$RUNNER_TEMP/idle.txt" || { echo "the processor time of an idle core wasn't measured"; exit 1; }
CGO_ENABLED=0 go build -tags embedui -o "$RUNNER_TEMP/bunki-core" ./core/cmd/bunki-core
BUNKI_E2E_TASK_LIST="$RUNNER_TEMP/task-list.json" BUNKI_CORE_BIN="$RUNNER_TEMP/bunki-core" go test -run TestEndToEnd -v ./core/cmd/bunki-core
(cd ui && BUNKI_TASK_LIST_DOC="$RUNNER_TEMP/task-list.json" npm test) | tee "$RUNNER_TEMP/page.txt"
grep -E "^ok [0-9]+ - the rail draws the end-to-end task list's gone session last, as Session gone, and out of the band\$" "$RUNNER_TEMP/page.txt" || { echo "the page test on the served task list didn't run and pass"; exit 1; }
go run ./core/tools/sentinel -bin "$RUNNER_TEMP/bunki-core"
go test -c -o "$RUNNER_TEMP/bunki-core-writer" ./core/cmd/bunki-core
go run ./core/tools/sentinel -bin "$RUNNER_TEMP/bunki-core-writer" -expect-change -env BUNKI_CORE_AS_WRITER=1
BUNKI_TEST_SHIRABE="$GITHUB_WORKSPACE/_shirabe" go test -count=1 -run '^TestPullRequestKindsAreSkills$' -v ./core/internal/skills | tee "$RUNNER_TEMP/kinds.txt"
grep -q -e '^--- PASS: TestPullRequestKindsAreSkills' "$RUNNER_TEMP/kinds.txt" || { echo "the list wasn't checked against shirabe"; exit 1; }
```

The last two need `BUNKI_TEST_SHIRABE` to name a checkout of
`tsukumogami/shirabe` at v0.75.0, which CI fetches into `_shirabe`; nothing
from it is run. Without the variable the test says it's skipped, and the
`grep` then fails.

Set `RUNNER_TEMP` to any scratch directory when running these locally.

The desktop app's Ubuntu package, from `desktop/` (Node 22.18 or later, whose
type stripping `npm test` relies on, and Go as above, Linux, after the page's
build). `npm ci --ignore-scripts` leaves out the Electron runtime, so the next
line fetches it; it checks the download against the SHA-256 list the electron
package ships.

The packaging scripts at the
repository root then run against these packages (`apt-ftparchive` from
apt-utils, `gpg`, `python3`, `curl`, `shellcheck` and `strace` needed):

```bash
npm run check-versions
npm ci --ignore-scripts
node node_modules/electron/install.js
npm run typecheck
npm test
npm run build
(cd .. && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags embedui -o desktop/build/core/linux-x64/bunki-core ./core/cmd/bunki-core)
export BUNKI_VERSION="$(git rev-parse --short=7 HEAD)"
export DEB_VERSION="$(../packaging/deb-version.sh "0.0.0-ci.$BUNKI_VERSION")"
npm run package:linux
scripts/add-launcher.sh "release/bunki-$(git rev-parse --short=7 HEAD)-linux-x64.tar.gz"
scripts/check-launcher.sh
scripts/check-deb.sh "release/bunki_${DEB_VERSION}_amd64.deb" "$(git rev-parse HEAD)"
listing=$(dpkg-deb -c "release/bunki_${DEB_VERSION}_amd64.deb")
if grep -q 'bunki-launcher' <<<"$listing"; then echo "the deb holds bunki-launcher, which only the tarball may carry"; exit 1; fi
scripts/check-tar.sh "release/bunki-$(git rev-parse --short=7 HEAD)-linux-x64.tar.gz" "$(git rev-parse HEAD)"
(cd .. && shellcheck install.sh packaging/*.sh packaging/homebrew/*.sh packaging/apt/*.sh packaging/tsuku/*.sh desktop/scripts/*.sh desktop/linux/bunki-launcher)
(cd .. && packaging/test-deb-version.sh)
(cd .. && packaging/repeat-on-outage_test.sh)
(cd .. && BUNKI_TEST_APT=real packaging/apt/test-repo.sh "desktop/release/bunki_${DEB_VERSION}_amd64.deb")
(cd .. && packaging/homebrew/test-update-cask.sh)
(cd .. && packaging/homebrew/test-publish-cask.sh)
(cd .. && packaging/test-install.sh desktop/release "$(git rev-parse --short=7 HEAD)")
(cd .. && packaging/tsuku/check-recipe.sh)
(cd .. && packaging/tsuku/check-recipe.sh --self-test)
(cd .. && packaging/tsuku/macos-path_test.sh)
(cd .. && packaging/tsuku/test-recipe.sh desktop/release "$(git rev-parse --short=7 HEAD)")
sudo apt install "./release/bunki_${DEB_VERSION}_amd64.deb"
xvfb-run -a -s "-screen 0 1600x1000x24" sh -c 'openbox & npm run test:installed'
```

The macOS zips and disk images, from `desktop/` on a Mac (Node and Go as
above), a zip and a .dmg for Apple Silicon and the same for Intel: each zip
holds `bunki.app` alone, and each image, mounted, shows `bunki.app` beside an
`Applications` link.

```bash
npm run check-versions
npm ci --ignore-scripts
mkdir -p build/electron
for arch in arm64 x64; do
  rm -rf node_modules/electron/dist node_modules/electron/path.txt
  npm_config_arch="$arch" node node_modules/electron/install.js
  mv node_modules/electron/dist "build/electron/darwin-$arch"
done
npm run typecheck
npm test
npm run build
(cd .. && CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -tags embedui -o desktop/build/core/darwin-arm64/bunki-core ./core/cmd/bunki-core)
(cd .. && CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -tags embedui -o desktop/build/core/darwin-x64/bunki-core ./core/cmd/bunki-core)
BUNKI_VERSION="$(git rev-parse --short=7 HEAD)" CSC_FOR_PULL_REQUEST=true npm run package:mac:arm64
BUNKI_VERSION="$(git rev-parse --short=7 HEAD)" CSC_FOR_PULL_REQUEST=true npm run package:mac:x64
scripts/check-zip.sh "release/bunki-$(git rev-parse --short=7 HEAD)-macos-arm64.zip" arm64 "$(git rev-parse HEAD)"
scripts/check-zip.sh "release/bunki-$(git rev-parse --short=7 HEAD)-macos-x64.zip" x64 "$(git rev-parse HEAD)"
work=$(mktemp -d)
ditto -x -k "release/bunki-$(git rev-parse --short=7 HEAD)-macos-arm64.zip" "$work"
BUNKI_APP="$work/bunki.app/Contents/MacOS/bunki" node --test --test-reporter=tap --test-name-pattern="another name is another worker|a busy page keeps its feed" test/installed.test.mjs | tee "$work/tap"
grep -q '^# pass 2$' "$work/tap" || { echo "the two tests of the feed's worker didn't both run"; exit 1; }
scripts/check-dmg.sh "release/bunki-$(git rev-parse --short=7 HEAD)-macos-arm64.dmg" arm64 "$(git rev-parse HEAD)"
scripts/check-dmg.sh "release/bunki-$(git rev-parse --short=7 HEAD)-macos-x64.dmg" x64 "$(git rev-parse HEAD)"
(cd .. && packaging/test-install.sh desktop/release "$(git rev-parse --short=7 HEAD)")
(cd .. && packaging/repeat-on-outage_test.sh)
(cd .. && packaging/tsuku/test-recipe.sh desktop/release "$(git rev-parse --short=7 HEAD)")
(cd .. && packaging/homebrew/test-cask-install.sh desktop/release "$(git rev-parse --short=7 HEAD)")
```

The `install-route` job builds the deb, and `install-route-macos` the Apple
Silicon zip, with the commands above, and each then runs the whole install route
with the tools' real installers. Don't run this one on your own machine: the script refuses
outside GitHub Actions, since it runs whatever the tools' main branches hold.

```bash
(cd .. && BUNKI_TEST_APT=real packaging/repeat-on-outage.sh packaging/test-install.sh desktop/release "$(git rev-parse --short=7 HEAD)" --real-installers)
```

Afterwards `node_modules/electron/dist` is gone; `node node_modules/electron/install.js`
puts the host's runtime back.

The window list's check, then the release configuration, from the repository
root with goreleaser v2 (Node 22 and Go as above). The snapshot build runs the page's install and build itself,
then builds the four embedded binaries into `dist/`. goreleaser writes no
checksums file: `packaging/checksums.sh` writes one `checksums.txt` over a
folder of assets, as the release does over all of them. The checks after it
use `sha256sum`, as on Linux, and need `RUNNER_TEMP` set as for the core:

```bash
go run ./core/tools/windowlist
goreleaser check
goreleaser release --snapshot --clean
test "$(find dist -maxdepth 1 -name 'bunki-core_*.tar.gz' | wc -l)" -eq 4 || { echo "expected 4 archives in dist"; exit 1; }
test ! -e dist/checksums.txt || { echo "goreleaser wrote dist/checksums.txt; its checksum should be disabled"; exit 1; }
mkdir "$RUNNER_TEMP/assets"
cp dist/bunki-core_*.tar.gz install.sh "$RUNNER_TEMP/assets/"
packaging/checksums.sh "$RUNNER_TEMP/assets"
test "$(wc -l < "$RUNNER_TEMP/assets/checksums.txt")" -eq 5 || { echo "expected 5 lines in checksums.txt"; exit 1; }
(cd "$RUNNER_TEMP/assets" && sha256sum --check --strict checksums.txt)
test "$(find dist -mindepth 2 -type f -name bunki-core -exec go version -m {} \; | grep -c -e '-tags=embedui$')" -eq 4 || { echo "expected 4 binaries built with -tags=embedui"; exit 1; }
test "$(find dist -mindepth 2 -type f -name bunki-core -exec go version -m {} \; | grep -c -e 'CGO_ENABLED=0$')" -eq 4 || { echo "expected 4 binaries built with CGO_ENABLED=0"; exit 1; }
```

Keep the commands above and the CI steps the same; change both together.
