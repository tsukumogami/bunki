# The install guides and the README

Read this before changing the README, `docs/install/`, `docs/release/owner-setup.md` or `install.sh`. The Releases rule it mentions is in [releases.md](releases.md).

## The install guides

`docs/install/` holds one procedure per install route, each linked from the
README: `tsuku.md`, `deb.md`, `apt.md`, `homebrew.md`, `dmg.md` and
`install-script.md`. Each starts from the release, states the supported
systems and the toolkit minimums, lists every prompt in order and ends with
the upgrade, the removal and the folders the app keeps its files in. They
name the release file names, the toolkit minimums in `toolkit.ts`, the
messages `install.sh` prints, the apt commands in `packaging/apt/README.md`
and the folders the app keeps its files in, so change them when any of those
change. `tsuku.md`'s heading "The sandbox exception on Ubuntu" is linked from
the tsuku recipe's notice, so keep its wording. `docs/release/owner-setup.md`
is the owner's checklist for the apt repository, the Homebrew tap and the
first tag; it names every secret and variable the release workflow's `apt`
and `homebrew` jobs read, so add a name there when a job reads a new one.
`install.sh` repeats some things from elsewhere: the folders it searches for
the tools (in `read_search_dirs`) must stay the ones `buildPath` in
`toolkit.ts` searches, in its order, and the folders `--purge` removes must
stay the ones the app keeps its files in, which the Homebrew cask's `zap` also
lists. Change all of them together. Its `plugin_listed` judges the
installed-plugins record as `checkPlugin` does, and `tool_command` and
`plugin_command` print `INSTALL_COMMANDS` and `PLUGIN_COMMANDS`; `npm test`
holds those three and the search folders to the app's. The minimums aren't repeated: `install.sh`
reads them from the package's `toolkit-minimums`, which `npm run build` writes
from `toolkit.ts`. The table under "What the script changes" in
`install-script.md` names every file and folder the tools' installers and
Claude Code may change, and the CI jobs `install-route` and `install-route-macos`
fail on a changed one it doesn't name.

## The README

The README is the newcomer's path: the release it describes, what to have
first, one install command per system, what that changes, and a first task.
`docs/bunki-core.md` holds the longer account of bunki-core and the run from
a clone. Five checks read the README. `scripts/check-readme-version.sh
<version>` holds the version against the first link ending
`/releases/tag/v<version>` under its "Status" heading (the rule is under
Releases).
`packaging/test-install.sh`, before its cases, takes the first bash block
under "### Ubuntu" and "### macOS", which must be the command the cases stand
for, and the table under "### What the install changes", which must hold the
paths of `install-script.md`'s table plus `/opt/bunki` and
`~/Applications/bunki.app`; with `--real-installers` a changed file must be in
both tables. `packaging/test-published-install.sh` runs the same block of the
README at the latest published release's tag ([CI](ci.md)); both take it through
`packaging/readme-command.sh`, which fails on a README without one.
`ui/test/readme.test.ts` hands the workspace name and repository
address printed under "Start your first task" to the make form's
`checkFields`, and holds the controls named there to the page's own words.
`ui/test/readmesteps.test.ts` follows the numbered steps after "Then, on both:"
in the page, from the chooser with no workspace to the started session, and
fails with any acting step left out but the one choosing Plain request, which
the form starts on. It reads a step as "In **field**, type `text`", "In
**field**, choose **option**" or "press **button**", so keep to those forms.
`ui/test/installguides.test.ts` holds the quoted texts and bold buttons in each
guide's "Open bunki" part, and the question `desktop/test/app-walks.md` expects
at J1a, to the app's constants; `install-script.md` has no such part, and the
test says so by name.
Each fails when it finds nothing to read, so change a heading and its check
together. The install script is the recommended route; the other guides say
so, and that their route leaves the tools and the plugin to the reader.
