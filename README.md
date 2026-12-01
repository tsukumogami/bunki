# bunki

[![CI](https://github.com/tsukumogami/bunki/actions/workflows/ci.yml/badge.svg)](https://github.com/tsukumogami/bunki/actions/workflows/ci.yml)

A desktop app for starting agent tasks and following each one through, built on
[koto](https://github.com/tsukumogami/koto),
[shirabe](https://github.com/tsukumogami/shirabe) and
[niwa](https://github.com/tsukumogami/niwa).

## Status

There's no release yet. What exists is bunki-core, a small local server that shows
a read-only page of the tasks niwa knows about and, for a selected task, the
request that started it. It reads niwa's session listing and the agent's own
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

## Contributing

See the organization's
[contributing guide](https://github.com/tsukumogami/.github/blob/main/CONTRIBUTING.md).
Every pull request runs the checks in `.github/workflows/ci.yml`.

## License

[Apache License 2.0](LICENSE)
