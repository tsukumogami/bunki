# bunki

[![CI](https://github.com/tsukumogami/bunki/actions/workflows/ci.yml/badge.svg)](https://github.com/tsukumogami/bunki/actions/workflows/ci.yml)

A desktop app for starting agent tasks and following each one through, built on
[koto](https://github.com/tsukumogami/koto),
[shirabe](https://github.com/tsukumogami/shirabe) and
[niwa](https://github.com/tsukumogami/niwa).

## Status

There's no release yet. What exists is bunki-core, a small local server that shows
a read-only page of the tasks niwa knows about and, for a selected task, its
conversation: every prompt, one line per burst of tool calls, and each turn's
closing message. It reads niwa's session listing and the agent's own
conversation record; it never writes a file, never sends anything to a session,
and runs no program but niwa.

To build and run it from a clone, with Node 22 and the Go version in `go.mod`:

```bash
(cd ui && npm ci --ignore-scripts && npm run build)
go build -tags embedui -o bunki-core ./core/cmd/bunki-core
./bunki-core
```

It prints the address to open, on 127.0.0.1 (port 7471 unless you pass
`--port`). Any local user can read that page, so don't run it on a shared
machine.

By default the page lists the tasks of every workspace niwa knows about. Pass
`--workspace-root <dir>` (repeat it for more than one) to show only those
workspaces. A niwa older than the session listing (`niwa sessions --json`)
can't list tasks itself; bunki-core then reads niwa's session records under each
`--workspace-root` directly, says so above the list, and shows nothing until you
name at least one root.

bunki-core stops on Ctrl-C. With `--exit-with-stdin` it also stops when its
standard input closes, and a `niwa sessions --json` it's running at that moment
is stopped too. The desktop app starts it this way, holding the other end of a
pipe, so bunki-core never outlives the app even when the app is killed.

The desktop app isn't released yet either. Each CI run builds it as an
unsigned Ubuntu 24.04 package and as two ad-hoc signed macOS disk images, one
for Apple Silicon and one for Intel, needing macOS 15 or later; a pull request
from a branch in this repository offers them as downloads on its run page.
To install one, follow [Install bunki on macOS](docs/install/macos.md) or
[Install bunki on Ubuntu 24.04](docs/install/ubuntu.md); each lists the prompts
you'll see and how to uninstall.

To see that fallback without a real niwa, put a fake one that has no session
listing first on `PATH`; `testdata/niwa/v0.45.0` holds what it prints and
`testdata/niwa/workspaces/` holds fixture workspace roots:

```bash
mkdir -p /tmp/fake-niwa
cp testdata/niwa/v0.45.0/* /tmp/fake-niwa/
go build -o /tmp/fake-niwa/niwa ./core/tools/fakeniwa
PATH=/tmp/fake-niwa ./bunki-core --workspace-root "$PWD/testdata/niwa/workspaces/alpha"
```

## Contributing

See the organization's
[contributing guide](https://github.com/tsukumogami/.github/blob/main/CONTRIBUTING.md).
Every pull request runs the checks in `.github/workflows/ci.yml`.

## License

[Apache License 2.0](LICENSE)
