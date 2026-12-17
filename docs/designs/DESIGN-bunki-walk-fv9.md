---
schema: design/v1
status: Accepted
problem: |
  The FV9 walk on v0.6.0 has to become two files a reviewer and a later
  walker can use: a results file, desktop/test/walks-v0.6.0.md, written
  from walk notes held outside the repository, and a release-free J6
  section in desktop/test/app-walks.md. Both have to fit the shape the
  earlier walks set, carry three verdict values plus a new one for the
  owner's cuts, link defects in two repositories, and stay inside the
  walk record's privacy rule.
decision: |
  The procedure goes into a new J6 section of desktop/test/app-walks.md,
  with sub-clauses J6a to J6f (the three install routes, the long
  conversation, niwa missing and too old, and the close), a fourth result
  value, "cut by the owner" with the decision's date, and a link rule that
  allows tsukumogami's public repositories. The results go into
  desktop/test/walks-v0.6.0.md in the earlier walks' shape: the release
  digests, the Ubuntu setup and one result line per sub-clause, each walked
  route followed by what it asked and what its guide lists, then the six
  Evidence clauses quoted with an Ubuntu line naming its sub-clauses and a
  macOS line cut by the owner, then the three defects. Paths and names from
  the walker's notes are rewritten so nothing private is committed.
rationale: |
  FV10 and FV15 already keep a release-free procedure in app-walks.md and
  their results in a per-release file, so following them keeps every walk
  repeatable and lets a reviewer read this one beside the others. A
  dedicated cut value stops the owner's decisions reading as failures or as
  gaps the walker left, which "not walked" or an intro sentence would not.
  Putting the asked prompts beside the guide's prompts under each route
  line makes clause 1's "exactly what the steps say" checkable on the page
  without breaking the one-line result grammar. Pointing J6 at the install
  guides keeps one source of route steps and minimums.
upstream: docs/prds/PRD-bunki-walk-fv9.md
decision_provenance: inline-resolved
---

# DESIGN: bunki FV9 walk on v0.6.0

## Status

Accepted

## Context and Problem Statement

The walk itself is done. On 2026-12-17 a walker installed bunki v0.6.0 on an
Ubuntu 24.04 VM three ways (`tsuku install tsukumogami/bunki`, the .deb with
`sudo apt install`, and the install script piped from the release), opened
it from rofi each time, and read the prompts, the renderer's sandbox, the
tsuku notice, a 330-message conversation, the tool-check page with niwa
missing and too old, and the process list after each close. The notes sit
outside the repository. What's left is a documentation change, and the
technical problem is how to lay those notes down so they can be checked.

Two files change. `desktop/test/walks-v0.6.0.md` is new. Earlier results
files (`walks-v0.5.0.md`, `walks-v0.4.1.md`) set its shape: a `## Release`
digest table, a `## Ubuntu 24.04` section of setup prose then one result line
per sub-clause, a clause-by-clause section quoting each Evidence clause, and
`## Defects`. FV9 needs that shape stretched in three places it hasn't been
before. Each install route has to show what it asked in order beside what
its guide lists, so a reader can judge "asked for exactly what the steps
say". Routes and a whole system the owner cut (apt and Homebrew on
2026-12-17; macOS, and the .dmg with it, on 2026-12-16) need a value that
isn't held, not held or not walked. And two of the three defects are
tsuku's (tsuku#2871 and tsuku#2872, beside bunki#160), which
`app-walks.md`'s privacy rule doesn't allow linking today, since it allows
`github.com` links only to bunki's own issues and pull requests.

`desktop/test/app-walks.md` is the walk procedure. It holds J1 to J5 for
FV10 and FV15, names no release, and treats installing as setup rather than
a walked step. FV9 walks the install itself, so it needs its own section,
J6, with sub-clauses J6a to J6f, plus a fourth result value and a wider link
rule. Every addition has to name no version number of bunki or any tool, so
the section still fits any release; the toolkit minimums stay in
`docs/install/`, which J6 points to.

The PRD sets what the two files must hold. This design answers its rules
for the release and setup facts (R1 to R4), the three route lines and their
sandbox readings (R5, R6), the long conversation, the niwa checks and the
close (R7 to R9), the clause section and the cut lines (R10, R11), the J6
section, its result value and its link rule (R12, R13, R15), the defect
links (R14), the results file's headings and the single pull request (R16),
and the docs-only and privacy rules (R17, R18).

## Decision Drivers

- A reviewer reads the results file side by side with the earlier walks, so
  it keeps their headings, line grammar and tone.
- Every verdict has to be checkable on the page: the guide's prompts sit
  next to what was asked, and each clause line names the sub-clauses it
  rests on.
- The owner's cuts must never read as failures or as gaps the walker left.
- `app-walks.md` stays release-free and the install guides stay the one
  source of route steps and toolkit minimums.
- Nothing private reaches a public repository: the VM's user name and home
  paths in the notes are rewritten as `~/` paths or dropped.
- The change is docs only, so CI checks nothing in it beyond the pull
  request body; the privacy and version greps are run by hand before the
  pull request opens.

## Considered Options

### Decision 1: Where the FV9 procedure lives

Resolved inline.

A later walker has to repeat a route on a newer package, so the steps that
decided each line (the reset, the launcher, how the sandbox and the close
were read) must sit somewhere that names no release. The install guides
under `docs/install/` already hold each route's commands and prompts.

Key assumptions:

- No test reads `app-walks.md`'s headings or its J numbering.

#### Chosen: A J6 section in app-walks.md

`desktop/test/app-walks.md` gains `## J6: FV9, installing and opening on
Ubuntu`, with J6a to J6f. Each sub-clause says what to do, which readings
decide it and what should be seen, and gives its result line; for the route
steps and the toolkit minimums it links the guide instead of copying it.
FV10 and FV15 kept their procedures in this file and their results in a
per-release file, and this follows them.

#### Alternatives Considered

- **Steps only in walks-v0.6.0.md.** A later walker would repeat a walk
  from a file named for one release. The FV10 walk's design turned this
  down as not repeatable.
- **A new procedure file for install walks.** No earlier walk did this, and
  it splits the walk order across two files.
- **Copying the route steps into J6.** Two copies of each prompt list that
  drift the first time a guide changes.

### Decision 2: How the owner's cuts read

Resolved inline.

FV9's clauses name apt, Homebrew, the .dmg and a Mac, none of which was
walked: the owner cut apt and Homebrew from the first version on
2026-12-17, and macOS walks from this roadmap on 2026-12-16. The record must
not let a reviewer mistake a cut for a failure or for a gap the walker left.

Key assumptions:

- The .dmg falls under the macOS cut, so it carries 2026-12-16.

#### Chosen: A fourth result value, "cut by the owner"

`app-walks.md`'s result-line rule gains `cut by the owner`, always followed
by the decision's date. The results file uses it on the apt, Homebrew and
.dmg route lines and on every clause's macOS line, and names apt as cut
inside the clause 2 and clause 3 Ubuntu lines.

#### Alternatives Considered

- **"not walked" with a reason.** The same words a walker's own gap uses;
  v0.3.0 used them for a deferral, which isn't a cut.
- **One sentence in the intro**, as v0.4.1 and v0.5.0 did for macOS. FV9's
  clauses name the cut routes themselves, so each clause needs a line a
  reviewer reads beside it.

### Decision 3: How a route line shows what was asked

Resolved inline.

The first clause asks that the person be "asked for exactly what the steps
say". A reviewer can judge that only with the asked prompts and the
guide's prompts in front of them, in order.

Key assumptions:

- GitHub renders a nested list under a result line as intended.

#### Chosen: The result line, then "Asked" and "The guide lists"

Each route keeps one result line in the app-walks grammar, which carries the
verdict, the command, the launcher entry and the opening time. Indented
under it come two items: "Asked:", every question in the order it came with
what was answered, and "The guide lists:", that guide's prompts in order.
Then "Also printed:" names any output the guide doesn't list, each item
with its issue or with "the VM's own".

#### Alternatives Considered

- **A table per route** of guide prompt against observed prompt. Unlisted
  output and conditional prompts make the rows uneven, and earlier files
  keep tables to the digest list.
- **Everything in one result line.** The order is hard to compare in one
  run of prose, and v0.5.0's lines were already long.
- **A subsection per route.** It breaks the one-line-per-sub-clause grammar
  `app-walks.md` fixes.

### Decision 4: What of the walker's notes reaches the record

Resolved inline.

The notes hold the VM user's home path, temporary folder names and process
ids. The record is public and must hold none of the first two.

#### Chosen: Rewrite paths, keep readings

A home path becomes its `~/` form (the tool-check page's found path is
written `~/.local/bin/niwa`), a temporary folder becomes the words "a
temporary folder", and the VM's user name and host name appear nowhere: a
quoted prompt that names the user, such as sudo's password prompt, is
written with `<user>` in its place (`[sudo] password for <user>:`). Process
ids, `ps` lines and journal lines are summarized, not quoted. The long
conversation's content is described by its count and numbering only, with
no session, workspace or repository name. The `Seccomp` value, namespaces
and times stay, since they're the readings that decide the lines.

#### Alternatives Considered

- **Quote the notes as they are.** Puts the VM's user name and home path in
  a public repository, against the walk record's privacy rule.
- **Summarize every reading in words.** Loses the values (times, `Seccomp`
  2, digests) a reviewer checks the verdicts against.

## Decision Outcome

The results go into `desktop/test/walks-v0.6.0.md` in the shape of
`walks-v0.5.0.md`, and the procedure into a J6 section of
`desktop/test/app-walks.md`. J6 names six checks, J6a to J6f, so each route
and check gets one result line and each clause line can name what it rests
on. The cut routes and macOS read `cut by the owner` with the date, a value
`app-walks.md` now defines, so a reviewer never sees them as failures. Each
walked route's line is followed by what it asked and what its guide lists,
side by side in order, and by any unlisted output linked to its issue in
bunki or tsuku, which the wider link rule allows. Paths from the walker's
notes are rewritten so nothing private reaches the record.

Read together: the procedure and its result grammar live in one
release-free file, the evidence in one per-release file, and the verdict
for each clause can be traced from its quote to the sub-clause lines and
from there to the guide each route was held to.

## Solution Architecture

### Overview

Two Markdown files carry the walk; the pull request also carries this
design and its PRD, and nothing else. `app-walks.md` gets the rules
and the J6 procedure; `walks-v0.6.0.md` applies them to the v0.6.0 walk.
The walker's notes are the only source of facts, and every fact in the
results file is one the notes hold or is written as not read.

### Components

**`desktop/test/app-walks.md`, changed in four places:**

- The title and intro name FV9 beside FV10 and FV15, and say J6 is walked on
  Ubuntu only, because the owner cut macOS walks.
- The result-line rule lists four values: held, not held, not walked, and
  `cut by the owner (<date>)`.
- The privacy rule allows `github.com` links to issues and pull requests in
  tsukumogami's public repositories instead of bunki's only.
- A new `## J6: FV9, installing and opening on Ubuntu` section, after J5:
  - Setup for J6: a machine kept for walks that didn't build the package
    (J6 changes sudo and niwa and puts both back), the four tools
    and tsuku installed, sudo set to ask for a password, rofi started with
    an empty environment and `PATH=/usr/bin:/bin` as the launcher. Before
    the first route and between routes: no bunki process, the package
    purged, `~/.config/bunki` removed, `/opt/bunki`,
    `/etc/apparmor.d/bunki` and the launcher entries checked absent.
  - J6a, the tsuku route; J6b, the .deb; J6c, the install script. Each
    follows its guide in `docs/install/` and records the prompts in order
    with the answers, the guide's prompts, any other output, the launcher
    entry and when the window opened. J6a records whether sudo ran (the
    system journal) and quotes the notice. J6b and J6c read the sandbox
    from `ps` and `/proc/<pid>/status` (no `--no-sandbox`, broker present,
    `Seccomp: 2`) and `/proc/<pid>/ns` (own user, pid and network
    namespaces); J6a records `--no-sandbox` with the sysctl value.
  - J6d, the long conversation: open from the launcher, see the session
    list, open a session of at least 300 numbered messages, press Earlier
    messages until its start shows, scroll to its end, count with DevTools.
  - J6e, niwa missing and too old: move niwa off the path and check it's
    absent from the login shell's path and the folders the tool check
    searches, open bunki, read the niwa row; then put a niwa older than the
    minimum `docs/install/` gives and do it again; confirm no bunki-core
    each time; restore niwa.
  - J6f, the close: close the window and sample `ps` every half second for
    at least 2 seconds for `bunki` or `bunki-core`, leaving out
    `bunki-core hook`.
  - The result line of each sub-clause, and the clause-to-sub-clause map
    below as a table, so a later results file can name the same
    sub-clauses.

**`desktop/test/walks-v0.6.0.md`, new:**

1. Title, `# bunki v0.6.0 walks: FV9 results`, then an intro naming FV9,
   v0.6.0, Ubuntu 24.04, the J6 procedure, the cuts with their dates, and
   that times are UTC on 2026-12-17.
2. `## Release`: publication time (16:44:16), then a digest table of
   `bunki-0.6.0-linux-x64.tar.gz`, `bunki_0.6.0_amd64.deb`, `install.sh`
   and `checksums.txt`, and how each route checked its download.
3. `## Ubuntu 24.04`: setup paragraphs (the VM: Ubuntu 24.04.5, kernel
   6.8.0-147, Xvfb with openbox, the sysctl reading 1, didn't build the
   package; versions: niwa 0.56.0, shirabe 0.67.0, Claude Code 2.1.348,
   tsuku 0.16.3, and koto "not read", since the notes don't hold it;
   rofi as the launcher; the reset; sudo). Then the result lines in order:
   J6a, J6b, J6c each with Asked / The guide lists / Also printed under it;
   the apt and Homebrew lines (`- apt, Ubuntu: cut by the owner
   (2026-12-17).`) and the .dmg line (`- .dmg, macOS: cut by the owner
   (2026-12-16).`); J6d; J6e; J6f, one span per route.
4. `## FV9's Evidence, clause by clause`: the six clauses as blockquotes,
   each followed by `Ubuntu: <value>.` naming its sub-clauses and `macOS:
   cut by the owner (2026-12-16).`
5. `## Defects`: bunki#160, tsuku#2871, tsuku#2872, each filed for this
   walk and changing no FV9 verdict.

### Key Interfaces

The result line is the contract between the two files:

```text
- <sub-clause or route>, <Ubuntu|macOS>: <held|not held|not walked|cut by the owner (<date>)>. <what was seen>
```

A walked route's line carries the comparison under it:

```text
- J6b, the .deb, Ubuntu: held. <command>; the launcher entry; opened at <time>.
  - Asked: <each question, in order, with the answer>.
  - The guide lists: <the guide's prompts, in order>.
  - Also printed: <output the guide doesn't list, each with its issue or "the VM's own">.
```

The clause-to-sub-clause map, which J6 gives as a table and the results
file's clause lines follow:

| Clause | Rests on |
|---|---|
| 1, asked exactly what the steps say | J6a, J6b, J6c |
| 2, each route, the launcher, tsuku's one command | J6a, J6b, J6c (apt cut) |
| 3, sandboxed renderer and the tsuku notice | J6a (notice), J6b, J6c (apt cut) |
| 4, the long conversation | J6d |
| 5, niwa missing and too old | J6e |
| 6, no process after the close | J6f |

### Data Flow

The walker's notes feed the results file, rewritten by Decision 4. Each
route's guide in `docs/install/` feeds its "The guide lists" item. Each
result line feeds the clause line that rests on it, by the map above. What
the notes hold for each sub-clause, all on 2026-12-17:

- J6a: tsuku 0.16.3, 17:19:13 to 17:19:27, exit 0. It asked only
  `Install from unregistered source "tsukumogami/bunki"? (y/N)`, answered
  y. The notice was printed as the guide gives it. The journal showed no
  sudo. It also printed the checksum note (tsuku#2871) and the `app_bundle`
  and bin dir warnings (tsuku#2872). The entry `tsuku-bunki.desktop`
  opened at 17:19:48. The renderer ran `--no-sandbox` with `Seccomp` 0.
- J6b: the checksum check said OK. `sudo apt install` asked only the
  password, with no `[Y/n]`. It also printed the guide's `N:` line and
  the VM's needrestart scan. The window opened at 17:30:00. The renderer
  had no `--no-sandbox`, `Seccomp` 2, its own user, pid and network
  namespaces, and a broker beside it.
- J6c: 17:37:28 to 17:37:50. It printed the announcing line, then asked
  the password once. Its own download, check and install lines followed,
  then the debconf frontend lines (bunki#160), the VM's needrestart scan,
  the `N:` line, the installed line and the niwa line. The window opened at
  17:38:47. The renderer had `Seccomp` 2, its own namespaces, and a broker.
- J6d: a session of 330 numbered notes. On the .deb install, Earlier
  messages was pressed 17:30:43 to 17:32:31, then the session was scrolled
  top to bottom over 34 screens 17:32:42 to 17:33:02, every message drawn.
  A DevTools read counted 340 items (330 messages, 4 prompts, 5 closing, 1
  request), notes 1 to 330 in order, none missing. The session list showed
  in bunki's own window on every route.
- J6e, on the tsuku install. At 17:28:15, with niwa missing, the row read
  `niwa | not found | none found | - | 0.49.0`, with "Fix the tools above,
  then open bunki again.". At 17:28:38, with niwa 0.48.0, it read `niwa |
  too old | ~/.local/bin/niwa | 0.48.0 | 0.49.0`. No bunki-core ran either
  time, and niwa 0.56.0 was restored.
- J6f, by route:
  - tsuku: closed 17:27:52.476, none from 17:27:52.979 to 17:27:58.7.
  - .deb: closed 17:33:20.416, none until 17:33:23.484.
  - Script: closed 17:39:08.655, none 17:39:09.158 to 17:39:11.717.

## Implementation Approach

### Phase 1: The procedure

Edit `desktop/test/app-walks.md`: title and intro, the result-line rule,
the privacy rule, and the J6 section. Grep the added lines for version
numbers before committing.

Deliverables:

- `desktop/test/app-walks.md`

### Phase 2: The results

Write `desktop/test/walks-v0.6.0.md` from the walker's notes, following
the components above and the J6 result grammar. Where the J6f spans are
shorter than 2 seconds of half-second samples, or a fact isn't in the notes
(koto's version, the first sample time on the .deb close), write what the
notes hold and say what wasn't read rather than filling it in. Compare
each digest with `gh release view v0.6.0 --json assets`. Run the privacy
greps from `app-walks.md`, plus `password for [^<]`, an `@` outside a
link, an IPv4 address and the VM's host name, the cut grep and
`git grep -n 'wip/'` over the change, the commit messages and the pull
request body before committing. The three defect issues are already filed;
this phase only links them.

Deliverables:

- `desktop/test/walks-v0.6.0.md`

Both phases land in one docs pull request with the chain's documents.

## Security Considerations

The change adds and edits Markdown only: it downloads, runs and parses
nothing, so there's no artifact handling to secure. The risks are in what
the record says and in what the procedure asks a walker to do.

**The public record.** The walker's notes hold the VM user's name, its host
name, home paths, temporary folder names, process ids and a 330-message
conversation, and the record is public. Decision 4 rewrites home paths to
their `~/` form, writes a prompt that names the user with `<user>` in its
place (sudo's password prompt is the one the routes print), summarizes
`ps`, journal and needrestart output rather than quoting it, and describes
the conversation by its count and numbering only. Before the pull request
opens, the privacy greps from `app-walks.md` (home paths, UUIDs, token
prefixes, the VM's user name) run with `password for [^<]`, an `@` outside a
link, an IPv4 address and the VM's host name added, over the added lines,
the commit messages and the pull request body. Every link points into a
tsukumogami public repository, and no screenshot is added. The three defect
issues were filed before this change and sit outside it.

**The verdicts a reader may lean on.** A wrong digest would point a reader
at the wrong file, so each is compared with `gh release view v0.6.0 --json
assets`. The install script's route pipes `install.sh` from the release;
the record says how its bytes were checked, and writes "not read" if the
notes don't say. Clause 3 holds for tsuku on its notice, not on a sandbox:
the tsuku line says that renderer ran with `--no-sandbox` and `Seccomp` 0
because the sysctl read 1, so no reader takes the tsuku install as
sandboxed. tsuku's "declares no upstream checksum" note is named as wrong
for this recipe (tsuku#2871), which does check `checksums.txt`.

**The procedure's own changes to a machine.** J6 has the walker set sudo
to ask for a password, purge packages, remove bunki's folders and move
niwa off the path. J6 says to do this only on a machine kept for walks and
gives the command that puts each back, and the results file says sudo and
niwa were restored.

**Residual risk.** Three things stay. A private detail with no pattern can
pass the greps; the draft pull request's reviewer reads the diff before it
merges, and a leak found after merge is removed by a follow-up commit,
knowing history keeps it. The readings are self-attested from notes outside
the repository; repeating a J6 sub-clause is how one is checked. And a
tsuku install on Ubuntu 24.04 runs without Chromium's sandbox; that's
tsuku's documented exception, which the record reports and doesn't change.

## Consequences

### Positive

- A reviewer reads FV9's verdict clause by clause and can trace each one to
  the route lines and the guide they were held to.
- The cuts read as the owner's decisions, dated, everywhere they come up.
- A later walker repeats any route from J6 and the guides, with no release
  baked into the steps.
- The tsuku defects are linked where they were seen, so a tsuku maintainer
  starts from the symptom.

### Negative

- The record is only as true as the walker's notes, which stay outside the
  repository; no check in the pull request can confirm a reading.
- The .deb close's notes give the last sample time but not the first, so
  J6f may not show the half-second sampling for that route.
- Widening the link rule lets any tsukumogami public repository be linked
  from a walk record, not just the two this walk needs.
- J6 is Ubuntu only. If the owner brings macOS walks back, J6 needs Mac
  sub-clauses.

### Mitigations

- A doubted line is checked by repeating its J6 sub-clause; the procedure
  exists for that.
- Facts the notes lack are written as not read, so a gap is visible rather
  than hidden.
- The rule still bars private repositories and anything outside
  tsukumogami, which is what it existed to stop.
- J6's setup names it Ubuntu only, so a Mac walk would add sub-clauses
  rather than reinterpret these.
