# bunki

bunki is a desktop app for starting agent tasks and following each one through. It
builds on koto (workflow engine), shirabe (workflow skills) and niwa (workspace
manager), all in the tsukumogami org.

## Repo Visibility: Public

## Default Scope: Tactical

## State

bunki has two parts. `core/` is bunki-core, a Go program (standard library only,
module at the repository root) that serves a page on 127.0.0.1: it lists
tasks by running `niwa sessions --json`, starts a task with `niwa dispatch --detach
--json --interactive --keep-alive=false --environment - [--name n] [--skill s] --
<prompt>` from the chosen workspace folder (the workspaces come from `niwa workspace
list --json`, the run-as list from the harness's installed-plugins record, read in
`core/internal/skills`), sends a message to a task with
`niwa retask --json [--interrupt] -- <target> <text>`, holds a message for a
task's turn end in `core/internal/held` (one owner-only file per task under
`<data dir>/held/`, written through `appdata`, delivered by a loop that ticks
every second and computes the task's mark through the same `marks.Marker` the
task list uses; an attempt bunki can't read the answer to, or one a crash cut
short, hands the text back rather than retrying), makes a workspace when the
person asks, with `niwa workspace make --json --repo <line> [--repo <line> ...]
<name> <folder>` run from the folder's parent, and retries a repository a make
didn't clone with `niwa workspace retry --json <name> <repo>` run from the
workspace's folder (`core/internal/makes`: one make or retry at a time, niwa's
progress lines read as they arrive into the state `GET /api/makes` serves, and
an owner-only record under `<data dir>/makes/`, read back at start, kept until
every repository is cloned or the person dismisses it, and removed at once when
niwa refuses the make; a record found still running at start, or a run bunki
ends itself, reads as cut off, and at most 100 records are read, any that
doesn't parse shown by its file name with dismiss only), and shows a task's conversation from the
agent's own record: every prompt, one line per burst of tool calls, and each turn's
closing message. Once at start it runs `niwa sessions --json bunki-version-probe`
from `/`: a `usage` refusal means niwa is older than v0.49.0, and the page then
offers no start, as it does when niwa isn't on the search path. With a niwa that has no session listing, it reads niwa's
session record files under each `--workspace-root` instead; that fallback lives in
`core/internal/tasks/records` so it can be deleted on its own. The record reader in
`core/internal/transcript` opens only that one file, and only when it's a regular
file, not a symlink, under the harness's `projects/` directory. Each listed
task carries a mark (`working`, `your_turn`, `not_running` or `unknown`) from
`core/internal/marks`, which reads the harness's per-process status records,
`<harness home>/sessions/<pid>.json`, keeping only `sessionId`, `status` and
`waitingFor`, together with niwa's `exists` answer and the kind of the
transcript's last turn-bearing line; any read it can't trust gives `unknown`,
never `working`. A task niwa refused a message to with `unknown-target`,
`job-entry-gone`, `instance-gone` or `transcript-gone` (a send or a held
delivery) is listed with `can_message: false` and the reason's sentence; that
is kept in memory only, so the data directory still holds just `lock`,
`held/` and `makes/`. The task list and
conversation documents' schemas, `schema/bunki.task-list.v1.json` and
`schema/bunki.conversation.v1.json`, are generated from the Go types by
`core/tools/schemagen`; rerun it after changing them. `ui/` is that page, written in TypeScript and React and
bundled with esbuild; bunki-core embeds the built page when built with the
`embedui` tag.

bunki-core writes files only under its `--data-dir` and runs no program but niwa,
found on the absolute entries of its PATH. That's enforced, not just stated.
`.golangci.yml` bans write calls, network clients and process starts (only
`core/internal/fsread` may open files to read, only `core/internal/appdata` may
write, and only under the data directory, and only `core/internal/niwarun` may
run niwa), `core/tools/readonlycheck` checks the whole dependency graph of the
binary the same way and holds niwa's arguments to constants and validated
values, and the sentinel runs the built binary and fails if any file under its
home, harness home or workspace changes. Each guard has a self-test with planted
violations, so a guard that stops catching things fails CI too.

Every `/api/` request but the start-code exchange needs the per-start credential
in `X-Bunki-Credential`, and requests that change something need the page's
exact Origin; `core/internal/guard` holds those rules.

The CI job `skeleton` lists the required files; add a file to its list when it
becomes required too.

### Build and test

The page, from `ui/` (Node 22):

```bash
npm ci --ignore-scripts
npm run typecheck
npm run lint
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
go run "golang.org/x/vuln/cmd/govulncheck@v1.1.4" ./...
go test -race ./...
go run ./core/tools/schemagen -check
go test -run 'TestTaskListFixtures|TestTaskListRejectsInvalidSessions|TestTaskListSpeed' -v ./core/cmd/bunki-core
go test -run 'TestConversationFixtures|TestConversationSpeed' -v ./core/cmd/bunki-core
go test -run TestPromptness -v ./core/cmd/bunki-core
go test -run TestStraceAllowList -v ./core/cmd/bunki-core
CGO_ENABLED=0 go build -tags embedui -o "$RUNNER_TEMP/bunki-core" ./core/cmd/bunki-core
BUNKI_CORE_BIN="$RUNNER_TEMP/bunki-core" go test -run TestEndToEnd -v ./core/cmd/bunki-core
go run ./core/tools/sentinel -bin "$RUNNER_TEMP/bunki-core"
go test -c -o "$RUNNER_TEMP/bunki-core-writer" ./core/cmd/bunki-core
go run ./core/tools/sentinel -bin "$RUNNER_TEMP/bunki-core-writer" -expect-change -env BUNKI_CORE_AS_WRITER=1
```

Set `RUNNER_TEMP` to any scratch directory when running these locally. The
sentinel and the end-to-end test run the same scripted session
(`core/tools/fixture/script.go`): a start, a message sent now, a held message
withdrawn before delivery and another delivered once the fixture's turn ends.
On Linux, CI also sets `BUNKI_E2E_STRACE=1` for the end-to-end test, which then
runs the binary under `strace` and fails if it starts any program but niwa, or
runs niwa with a shape other than the six on its allow-list
(`sessions --json [target]`, `workspace list --json`, the one `dispatch` shape,
`retask --json [--interrupt] -- <target> <prompt>`,
`workspace make --json --repo <line> [--repo <line> ...] <name> <folder>` and
`workspace retry --json <name> <repo>`);
`readonlycheck` holds the source to the same words, so a planted
`workspace destroy` fails it; `TestStraceAllowList`
is that check's self-test. `TestPromptness` lists 20 tasks and measures how
soon a started task, a new conversation item, a mark change and a held
message's delivery show, against limits of 5, 10, 10 and 15 seconds.

The release configuration, from the repository root with goreleaser v2 (Node 22
and Go as above). The snapshot build runs the page's install and build itself,
then builds the four embedded binaries into `dist/`; the checks after it use
`sha256sum`, as on Linux:

```bash
goreleaser check
goreleaser release --snapshot --clean
test "$(find dist -maxdepth 1 -name 'bunki-core_*.tar.gz' | wc -l)" -eq 4 || { echo "expected 4 archives in dist"; exit 1; }
test "$(wc -l < dist/checksums.txt)" -eq 4 || { echo "expected 4 lines in dist/checksums.txt"; exit 1; }
(cd dist && sha256sum --check --strict checksums.txt)
test "$(find dist -mindepth 2 -type f -name bunki-core -exec go version -m {} \; | grep -c -e '-tags=embedui$')" -eq 4 || { echo "expected 4 binaries built with -tags=embedui"; exit 1; }
test "$(find dist -mindepth 2 -type f -name bunki-core -exec go version -m {} \; | grep -c -e 'CGO_ENABLED=0$')" -eq 4 || { echo "expected 4 binaries built with CGO_ENABLED=0"; exit 1; }
```

### Releases

Pushing a version tag (`v*`) runs `.github/workflows/release.yml`: goreleaser
builds bunki-core from the tagged commit with `.goreleaser.yaml` (Linux and
macOS, amd64 and arm64, always with `-tags embedui`), publishes the archives and
`checksums.txt` to the tag's GitHub release, and the workflow attests the
archives' build provenance. Only that job gets write permissions. The binaries
aren't code-signed yet.

## Conventions

- Commit messages and pull request titles follow Conventional Commits
  (`feat:`, `fix:`, `chore:`, `docs:`, `ci:`).
- Pull requests are squash-merged; the commit takes the pull request's title and body.
- No emojis in code or committed documentation.
- No AI attribution or co-author lines in commits or pull requests.

## CI

`.github/workflows/ci.yml` runs four jobs on every pull request and on pushes to
`main`:

- `skeleton` checks that the required files exist and aren't empty, that
  `LICENSE` is the unmodified Apache-2.0 text, that every YAML file parses, and
  runs actionlint on the workflows. Keep its name, since branch protection may
  require it by name.
- `ui` runs the page's commands above and uploads `ui/dist` as the `ui-dist`
  artifact.
- `core` downloads `ui-dist` and runs the core's commands above, on Linux and
  macOS. gofmt, golangci-lint, the lint-guard fixture and govulncheck run on Linux
  only, since what they check doesn't differ by OS; strace runs on Linux only,
  since macOS runners have no equivalent. The workflow says why at each step.
- `snapshot` runs the release configuration's commands above on Linux, with the
  workflow's read-only token, so a broken `.goreleaser.yaml` fails before a tag
  is pushed.

Keep the commands above and the CI steps the same; change both together.
