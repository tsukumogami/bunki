# bunki v0.3.0 walks: FV10 and FV14 results

The first-version roadmap's FV10 and FV14 clauses, walked on bunki v0.3.0
on Ubuntu 24.04 and on macOS. The steps are in
[app-walks.md](app-walks.md) (J1a to J4) and
[gone-and-remove-walks.md](gone-and-remove-walks.md) (G1a to G3b, and G4
from the merge record). The macOS walk travels through
[#115](https://github.com/tsukumogami/bunki/issues/115).

## Release

Release v0.3.0. Each digest below is GitHub's `digest` for the uploaded
asset (`gh release view v0.3.0 --repo tsukumogami/bunki --json assets`),
checked equal to that asset's line in the release's `checksums.txt`.

| Asset | sha256 |
|-------|--------|
| `bunki_0.3.0_amd64.deb` | `ad99765a1a87d8fd16f0922e1f46620b76b4e448e4e7f512b5196afe8114877f` |
| `bunki-0.3.0-macos-arm64.dmg` | `76dbadd69dd4cd5a6552123a519076d74a467fe8ddd1c6f4005a14204422bf3b` |
| `bunki-0.3.0-macos-x64.dmg` | `b090e4a6e1d2c09e68d077cb2310f15f447e431413101cfdc17790edb05ffebe` |

Each system's setup records the app's version (0.3.0) and the niwa, koto,
shirabe and Claude Code versions, with niwa at 0.56.0 or newer.

The macOS issue was filed at 2026-12-16T13:44:07Z, and its body hasn't
changed since. Its link went to the Mac side at 2026-12-16T13:59Z.

## Ubuntu 24.04

Setup: to be written by the Ubuntu walk.

- J1a, Ubuntu: to walk.
- J1b, Ubuntu: to walk.
- J1c, Ubuntu: to walk.
- J1d, Ubuntu: to walk.
- J2a, Ubuntu: to walk.
- J2b, Ubuntu: to walk.
- J3a, Ubuntu: to walk.
- J3b, Ubuntu: to walk.
- J3c, Ubuntu: to walk.
- J3d, Ubuntu: to walk.
- J4, Ubuntu: to walk.
- G1a, Ubuntu: to walk.
- G1b, Ubuntu: to walk.
- G2a, Ubuntu: to walk.
- G2b, Ubuntu: to walk.
- G3a, Ubuntu: to walk.
- G3b, Ubuntu: to walk.

Points of leaving: to be written by the Ubuntu walk.

## macOS

Setup: from the agreed results comment on #115.

- J1a, macOS: to walk.
- J1b, macOS: to walk.
- J1c, macOS: to walk.
- J1d, macOS: to walk.
- J2a, macOS: to walk.
- J2b, macOS: to walk.
- J3a, macOS: to walk.
- J3b, macOS: to walk.
- J3c, macOS: to walk.
- J3d, macOS: to walk.
- J4, macOS: to walk.
- G1a, macOS: to walk.
- G1b, macOS: to walk.
- G2a, macOS: to walk.
- G2b, macOS: to walk.
- G3a, macOS: to walk.
- G3b, macOS: to walk.

Points of leaving: from the agreed results comment on #115.

## Design order (G4)

- G4, record: held. #108, which carried the gone-and-remove design, merged at 2026-12-16T02:24:43Z as 0877bc3, with `docs/designs/DESIGN-bunki-gone-and-destroy.md` at Planned in that commit; #109, which built the removal, merged after it at 2026-12-16T05:39:01Z as 7162438.

## Defects

None yet.
