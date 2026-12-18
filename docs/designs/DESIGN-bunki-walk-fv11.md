---
schema: design/v1
status: Accepted
problem: |
  The FV11 walk on bunki v0.7.0 hasn't been done. It has to be run in the
  Ubuntu 24.04 walk VM against a niwa workspace built for it, and written
  down as two files: a results file, desktop/test/walks-v0.7.0.md, and a
  release-free J7 section in desktop/test/app-walks.md.
decision: |
  The walk is one sitting in the existing Ubuntu 24.04 VM: install and check
  v0.7.0, build a fifteen-session niwa workspace with dispatches made from
  inside the sessions so niwa records every parent link and role, walk J7a
  to J7k with J7h first and J7g last, then restore the VM. What a person sees
  is read from the launcher window and its screenshots (greyscale converted
  from them); what the page computes is read over DevTools on a second run.
  Light and dark come from the desktop's colour-scheme setting through the
  portal, the lineage read fails through a pass-through stand-in niwa, and
  the network is cut by a self-removing nftables table. The procedure goes
  into a release-free J7 section of desktop/test/app-walks.md and the
  results into desktop/test/walks-v0.7.0.md, with sessions named by role and
  shape and nothing private carried over from the notes.
rationale: |
  Each method keeps a held line honest: emulation, a hand-made tree or a
  command-line flag could only support not walked, so the design uses the
  system's own setting, real niwa dispatches and the packaged app with its
  network actually gone. The stand-in and the firewall rule bend the VM
  without cutting the walker's ssh link or stopping the app before its list
  shows. Following FV9's split between a release-free procedure and a
  per-release results file keeps the walk repeatable and lets a reviewer
  read it beside the earlier walks.
upstream: docs/prds/PRD-bunki-walk-fv11.md
decision_provenance: inline-resolved
---

# DESIGN: bunki FV11 walk on v0.7.0

## Status

Accepted

## Context and Problem Statement

Unlike the FV9 walk, whose notes existed before its documents were written,
the FV11 walk is still to be done. The one implementation step runs it in
the Ubuntu 24.04 walk VM the owner kept for walks on 2026-12-15 (24.04.5
under qemu, Xvfb with openbox, driven over ssh with screenshots, xdotool and
the DevTools port), with bunki v0.7.0 and niwa v0.60.0 installed by tsuku or
the .deb, and then writes what it saw. So the design has to answer two
things: how each of FV11's eleven Evidence clauses is made observable in
that VM, and how the observations are laid down so a reviewer can check
them.

Making the clauses observable is the harder part. Several clauses need a
real niwa workspace of a particular shape: a director over a manager over
workers, a manager with no director, a worker with no manager, a worker
that dispatched its own, a session niwa reports with no role, top-level
sessions of each kind that are Not running, two top-level sessions in one
group made at different times, a session renamed after dispatch, and a
question and a permission request waiting inside a tree. Roles come only
from `niwa dispatch --dispatch-role`, which niwa v0.60.0 records and
reports as `dispatch_role` on `niwa sessions --json`. Others need the VM
bent in ways the app can't tell from a real desktop: the system colour
scheme switched between light and dark on a display with no GNOME session,
the network taken away from the packaged app, the lineage read made to fail
while the rest of niwa keeps answering, and a greyscale view of the page.
Each method has to leave the walk's verdict honest: a method that only
imitates the system (DevTools media emulation, say) can't support a held
line.

Laying the observations down follows the earlier walks. `app-walks.md`
already holds J1 to J6, its four-value result line (held, not held, not
walked, cut by the owner with a date) and a privacy rule allowing links to
tsukumogami's public repositories; FV11 adds J7, with J7a to J7k mapping one
to one onto the eleven clauses, and names no version number. The results
file takes the shape of `walks-v0.6.0.md`: `## Release`, `## Ubuntu 24.04`
(setup prose, then one result line per sub-clause), `## FV11's Evidence,
clause by clause` with each clause quoted word for word, an Ubuntu line
carrying its sub-clause's verdict word and a macOS line reading "cut by the
owner (2026-12-16)", then `## Defects`.

The PRD's requirements set what the files hold. The release facts (R1) are
v0.7.0's publication time and the sha256 of each installed asset and
`checksums.txt`, each equal to GitHub's digest, with how the download was
checked and the installed version. The setup (R2 to R6) names the VM, the
display and the tool versions with niwa at 0.60.0, says no credential from
outside the VM was brought in and nothing under `~/.claude` or
`~/.claude.json` was read, says how bunki was launched and which readings
came from DevTools, keeps screenshots outside the repository, and
describes the walk workspace by role and shape only. J7a to J7k (R7 to R17)
each name the readings that decide them and what is expected, and the
verdict rule is fixed: held when every named reading matched, not held when
any contradicted it (naming the part), not walked when one couldn't be
taken (saying why). Defects in bunki are filed as bunki issues and linked;
a fault in niwa's own output makes the line not walked with a niwa issue
linked (R20). The change is `.md` only under `docs/` and `desktop/test/`,
in one pull request, and holds no session id, home path, VM user name,
token, private repository name or `wip/` path (R21 to R24).

## Decision Drivers

- Every held line has to rest on a reading of the real thing: the system's
  own colour setting, real niwa sessions with roles niwa recorded, the
  packaged app with its network actually gone. A method that imitates one
  of these can only support not walked.
- A reviewer compares J7h and J7d against niwa's own output, so the
  workspace has to be built by niwa dispatches whose parent links and roles
  niwa records, not by hand-edited state.
- The walk mustn't break the VM's ssh link, its existing Claude Code
  sign-in, or the workspace it's measuring; every change it makes (colour
  scheme, firewall rule, stand-in `niwa`) is undone and the undo checked.
- The record keeps the earlier walks' headings, line grammar and tone, and
  `app-walks.md` stays release-free so a later walker can repeat J7.
- Nothing private reaches the public repository: sessions are labelled by
  role, shape and creation order, never by id or name; home paths become
  `~/` paths; the VM's user name appears nowhere.
- Real sessions spend model tokens, so the workspace is as small as the
  clauses allow and its prompts are short.

## Considered Options

### Decision 1: Where the procedure lives and how the record is kept

Resolved inline.

A later walker has to repeat FV11 on a newer package, so the steps that
decide each line need a home that names no release, and the v0.7.0
readings need a home that does. The walker's notes will hold the VM user's
name, home paths, session ids and session names, none of which may reach
the public record.

Key assumptions:

- No test reads `app-walks.md`'s headings or its J numbering.
- The four-value result line and the tsukumogami link rule FV9 added to
  `app-walks.md` fit FV11 unchanged.

#### Chosen: A J7 section in app-walks.md, results in walks-v0.7.0.md, notes rewritten

`desktop/test/app-walks.md` gains `## J7: FV11, the visual design on
Ubuntu`, with a J7 setup and J7a to J7k, each giving its actions, the
readings that decide it, what is expected and its result line, and ends with
a table mapping FV11's clauses to J7a to J7k. The results go into
`desktop/test/walks-v0.7.0.md` in `walks-v0.6.0.md`'s shape. From the notes,
a home path becomes its `~/` form, a session becomes a label of role, shape
and creation order ("the second manager without a director"), a session's
own name appears only where J7k needs the before and after of a rename, and
then as the placeholder words the walker typed, chosen to name nobody. The
VM's user and host names appear nowhere. Screenshots stay with the walker's
notes; the record says in words what each showed.

#### Alternatives Considered

- **Steps only in walks-v0.7.0.md.** A later walker would repeat FV11 from
  a file named for one release; the FV10 walk's design turned this down as
  not repeatable.
- **A separate FV11 procedure file.** No earlier walk split its procedure
  from `app-walks.md`, and the shared setup (launcher, DevTools run) would
  have two homes.
- **Committing the screenshots.** `app-walks.md`'s privacy rule bars them,
  and a screenshot of a session list carries session names the record
  otherwise rewrites.

### Decision 2: How the walk workspace is built

Resolved inline.

J7b, J7d, J7h, J7i, J7j and J7k all read one niwa workspace, and J7h is
judged against `niwa sessions --json` and `niwa lineage list --json`, so the
parent links and roles must be ones niwa recorded itself. The workspace
needs: a director over a manager over at least one worker (three levels); a
manager with no director and its tree; a worker with no manager; a worker
that dispatched its own; a session with no role; a Not running top-level
director, manager and worker; two top-level sessions in one group made at
different times; a renamed session; a question and a permission request
waiting inside a tree; and sessions in the Unknown and refused states.

Key assumptions:

- A session dispatched by another session records that session as its
  parent in niwa's lineage, as niwa's dispatch does for any session that
  runs it.
- `niwa stop` on a session leaves it listed as Not running; it needs a
  terminal, so it runs over `ssh -t`.
- niwa has no rename verb; Claude Code's `/rename` in the session changes
  the name niwa reports as `current_name` (niwa#1003).
- Removing a session's niwa instance with niwa's own instance command
  makes niwa refuse a message to it with a reason bunki shows as "Instance
  gone".

#### Chosen: Build it with niwa dispatches from inside the sessions, in a scripted order

A fresh niwa workspace in the VM, made from a tiny public-safe repository
the walker creates locally (no remote, no credential). From the walker's
shell: `niwa dispatch --dispatch-role director` starts the director, whose
one-line task tells it to dispatch a manager with `--dispatch-role
manager`, which dispatches two workers with `--dispatch-role worker`, one
of which dispatches a worker of its own and then asks for permission. Then, from the walker's shell, a
manager with no director (which dispatches one worker), a worker with no
manager, and a session with no `--dispatch-role` at all. A second
top-level worker is dispatched a minute after the first, so the group
"workers without a manager" holds two of different ages. A further
top-level director, manager and worker are dispatched and then stopped with
`niwa stop` over `ssh -t`, so each group has a Not running member. One
worker in the director's tree is told to ask the person a question and
wait; the worker that dispatched its own is told, after that dispatch, to
run the literal command `touch walk-permission-check` in its workspace, so
its permission request waits. Each task line names exactly the dispatches
the session makes, and nothing more. One top-level worker is renamed with `/rename` typed into
its conversation through bunki or its terminal. For Unknown, the walker
kills one top-level worker's harness process outside niwa and reads what
`niwa sessions --json` and bunki show; if bunki doesn't show Unknown, J7b
reads not walked for that state. For refused, the walker removes one Not
running worker's niwa instance with niwa's own command and sends it a
message from bunki. Every task line is short, and each dispatched session is
told to do nothing else. The setup records each step by role, never by id.

#### Alternatives Considered

- **Every session dispatched from the walker's shell.** Faster, but niwa
  would record the walker's shell as every session's parent, and the trees
  J7d, J7h and J7i read wouldn't exist.
- **Editing niwa's session records by hand to make the tree.** Fast and
  free of model cost, but J7h's whole point is that the tree matches what
  niwa reports from real dispatches; a hand-made tree proves nothing about
  that.
- **A session's transcript moved aside for the refused state.** It would
  give "Record gone", but the transcript lives under `~/.claude`, which the
  walk must not read or touch.

### Decision 3: How the system colour scheme is switched

Resolved inline.

The first clause asks for the app opened "with the system in light mode
and again in dark". bunki follows Electron's `nativeTheme`, which on Linux
reads the desktop's colour-scheme preference through the settings portal
or the GTK theme's name. The VM runs Xvfb with openbox, with no GNOME
session, so neither is set by default.

Key assumptions:

- With `xdg-desktop-portal` and its GTK backend running in the session,
  `gsettings set org.gnome.desktop.interface color-scheme prefer-dark`
  (and `default` for light) changes what Chromium reads; a GTK theme whose
  name ends in `-dark` is the older route.

#### Chosen: The desktop's own colour-scheme setting, with the GTK theme as fallback

J7a sets `org.gnome.desktop.interface color-scheme` to `prefer-dark` and
back to `default` with `gsettings`, with the portal running, and opens the
app from the launcher after each change. If the page's
`prefers-color-scheme` doesn't follow, it sets the GTK theme to
`Adwaita-dark` and `Adwaita` through the same settings and tries again. The
line names the setting that worked. If neither does, J7a reads not walked
and records the readings from DevTools media emulation, marked as emulated.

#### Alternatives Considered

- **DevTools media emulation only.** It shows the dark tokens, but not that
  the app follows the system, so it can't support held; the PRD keeps it
  only as the fallback's record.
- **Chromium's `--force-dark-mode` flag.** A flag on the app's command line
  isn't the system's setting and skips the launcher.
- **Installing a full GNOME session in the VM for the walk.** It would
  give the real switch, but changes the walk VM every other walk reuses,
  and the portal route reaches the same setting.

### Decision 4: How the lineage read fails and how the network goes away

Resolved inline.

J7e needs `niwa lineage` to fail while sessions stay readable; J7g needs
the packaged app started with no network. bunki finds niwa through the
login shell's `PATH` plus the folders tools install into. The VM is driven
over ssh through qemu's port forward, so taking its interface down would
cut the walker off.

Key assumptions:

- A script earlier on the login shell's `PATH` than niwa is the `niwa`
  bunki runs.
- An nftables rule dropping new outbound connections leaves the walker's
  established ssh session and loopback working.

#### Chosen: A pass-through stand-in for niwa, and an nftables drop of new outbound traffic

For J7e, a `niwa` script placed in a folder ahead of the real niwa on the
login shell's `PATH` exits non-zero for `niwa lineage ...` and hands every
other call to the real binary by its full path. The walker opens bunki with
the tree showing first, swaps the stand-in in, waits past the tree's
refresh, reads the page, removes the stand-in and sees the tree return.
For J7g, the walker adds an nftables table that accepts loopback and
established traffic and drops every new outbound connection, checks a
request to an outside host fails, starts the packaged app from the
launcher, reads the fonts, then deletes the table and checks the request
succeeds. J7g runs last of all the sub-clauses, since the running sessions
lose their model connection while the rule holds.

#### Alternatives Considered

- **A slow stand-in that outlasts bunki's 10-second timeout.** It reaches
  the same unreadable branch, but takes longer each refresh and adds a
  timing reading the clause doesn't ask for.
- **Moving niwa away entirely.** bunki's tool check would stop the app
  before the list showed, which tests FV9's niwa-missing page, not FV11.
- **Taking the network interface down.** It cuts the walker's own ssh
  link, so nothing could be read until it came back.
- **A network namespace around the app only.** Starting the app inside
  `unshare -n` or a container skips the launcher and needs privileges the
  app's sandbox reacts to; the nftables rule leaves the app exactly as a
  person runs it.

### Decision 5: How the page's readings are taken

Resolved inline.

J7b needs a greyscale view; J7a needs computed tokens against the design;
J7c needs a word search and a gold sweep; J7g needs the loaded font faces.
The launcher window has no DevTools port, and the DevTools run is a second
start of the same binary (J5's setup step 6).

Key assumptions:

- The design's tokens are CSS custom properties in
  `docs/wireframes/visual-design/index.html`, one set for light and one for
  dark, which a script can read from the file.

#### Chosen: Screenshots for what a person sees, DevTools scripts for what the page computes

Greyscale is made by converting the launcher window's screenshot with
ImageMagick (`-colorspace Gray`), so the page itself is untouched and no
port is needed; the walker names each state's shape and word from the grey
image before checking against colour. Tokens, the word search, the gold
sweep, `document.fonts` and computed `font-family` are read by DevTools
scripts on the VM against the second, `--remote-debugging-port` run: the
token script lists every custom property the design's file defines per mode
beside the page's computed value; the word search walks visible text plus
`aria-label`, `title` and `placeholder` for "task" as a whole word in any
case; the gold sweep compares every element's computed colours with the
design's gold tokens and lists where each matched. bunki runs one copy at a
time, so the launcher window is closed before the DevTools run starts, as
J5's setup does, and the DevTools port listens on the VM's loopback only. Each result line names
whether its readings came from the launcher window or the DevTools run.

#### Alternatives Considered

- **A CSS `filter: grayscale(1)` injected over DevTools.** It changes the
  page under test and needs the port; converting the screenshot leaves the
  page as a person sees it.
- **Judging tokens and gold by eye from screenshots.** Not repeatable and
  can't support an equality check.
- **Running every reading over DevTools.** The launcher run is the one a
  person uses; J5 already set the pattern of reading what's visible there
  and only computed values over the port.

## Decision Outcome

The walk is one sitting in the existing VM, in a fixed order: install and
check v0.7.0, build the workspace with niwa dispatches made from inside the
sessions themselves so niwa records every parent link and role, then walk
J7a to J7f and J7h to J7k against it, and J7g last because it takes the
network away. What a person sees is read from the launcher window and its
screenshots, greyscale made from the screenshots; what the page computes is
read over DevTools on a second run of the same binary. The system's colour
is switched through the desktop's own setting, the lineage read is broken
by a pass-through stand-in that leaves the rest of niwa answering, and the
network is cut by a firewall rule that keeps the walker's ssh link.

The record follows FV9: a release-free J7 section in `app-walks.md` and a
per-release results file, with every session named by role and shape and
nothing private carried over from the notes. Read together, each clause's
Ubuntu line rests on one J7 sub-clause whose line names its readings and
their source, and the two clauses that waited on niwa are checked against
niwa's own output in the same workspace.

## Solution Architecture

### Overview

Two Markdown files carry the walk, and the pull request also carries this
design and its PRD. `app-walks.md` gets the J7 procedure; `walks-v0.7.0.md`
applies it to v0.7.0. The walk itself happens in the VM before either file
is written, and the walker's notes and screenshots stay outside the
repository.

### Components

**The walk VM.** Ubuntu 24.04.5 under qemu, Xvfb with openbox, rofi as the
launcher, driven over ssh with xdotool, screenshots and DevTools. bunki
v0.7.0 from the .deb (checked with `sha256sum --check --ignore-missing
checksums.txt`), or by tsuku; niwa v0.60.0 by tsuku. Claude Code's existing
sign-in is used as it is. No credential is copied in, and nothing under
`~/.claude` or `~/.claude.json` is read.

**The walk workspace.** Built as Decision 2 says. Its shape, by role:

| Session | Role | Parent | State during the walk |
|---|---|---|---|
| Director A | director | none | running |
| Manager A1 | manager | Director A | running |
| Workers A1a, A1b | worker | Manager A1 | running; A1a waits on a question, A1b on a permission request |
| Worker A1b-1 | worker | Worker A1b | running |
| Manager B | manager | none | running |
| Worker B1 | worker | Manager B | running |
| Workers C1, C2 | worker | none | running, C2 made a minute after C1; C1 renamed |
| Session N | none | none | running |
| Director D, Manager E, Worker F | each its role | none | Not running |
| Worker G | worker | none | harness killed, for Unknown |
| Worker H | worker | none | Not running, instance removed, for refused |

**`desktop/test/app-walks.md`, changed in two places:**

- The title and intro name FV11 beside FV9, FV10 and FV15, and say J7 is
  walked on Ubuntu only.
- A new `## J7: FV11, the visual design on Ubuntu` section after J6, with
  a J7 setup (the VM, the workspace table above without labels tied to a
  release, the launcher and DevTools runs, the greyscale conversion, the
  colour-scheme switch, the stand-in and the firewall rule, each with its
  undo) and J7a to J7k, then `### J7 and FV11's clauses` with the one-to-one
  table and the rule that each Ubuntu line carries its sub-clause's verdict
  word.

**`desktop/test/walks-v0.7.0.md`, new:**

1. Title, `# bunki v0.7.0 walks: FV11 results`, and an intro naming FV11,
   v0.7.0, Ubuntu 24.04, the J7 procedure, the macOS cut (2026-12-16), that
   screenshots were kept outside the repository, and that times are UTC.
2. `## Release`: publication time (2026-12-17 23:07:46), a digest table of
   the installed asset and `checksums.txt`, how the download was checked,
   and the installed version.
3. `## Ubuntu 24.04`: setup paragraphs (VM, display, tool versions or "not
   read", credentials, launcher and DevTools, the workspace by role and
   shape with the group where newest first is read, how Not running,
   Unknown and refused were made), then J7a to J7k, one line each.
4. `## FV11's Evidence, clause by clause`: eleven blockquotes, each with
   `Ubuntu: <verdict>. Rests on J7<x>.` and `macOS: cut by the owner
   (2026-12-16).`
5. `## Defects`: each bunki issue with its sub-clause, the search terms and
   whether it changes a verdict, or "None found."

### Key Interfaces

The result line, unchanged from `app-walks.md`, with the reading's source
added at the end of what was seen:

```text
- J7<x>, Ubuntu: <held|not held|not walked>. <what was seen>. Read from <the launcher window|the DevTools run|both>.[ <issue link>]
```

The clause map J7 gives and the results file follows:

| FV11 clause | Rests on |
|---|---|
| 1, light and dark, and the CI contrast check | J7a |
| 2, each state in greyscale | J7b |
| 3, no "task", the band, the gold edge | J7c |
| 4, the tree under its parents, and the flat list | J7d |
| 5, a failed lineage read | J7e |
| 6, back to the home view three ways | J7f |
| 7, fonts with the network off | J7g |
| 8, the tree's top-level order | J7h |
| 9, collapse controls at every level | J7i |
| 10, tool calls behind one shortcut | J7j |
| 11, the current name after a rename | J7k |

### Data Flow

The VM's readings go into the walker's notes and screenshots outside the
repository. The notes feed the results file, rewritten by Decision 1. For
J7h, `niwa sessions --json` and `niwa lineage list --json` feed the expected
order, written before the tree is read; the tree's order is then written
beside it. For J7d, `niwa lineage list` feeds each session's expected
parent. For J7k, `niwa sessions --json` gives `session_name` and
`current_name`, and the results file states only that they differed and
which one the row and the header showed. GitHub's release API feeds the
digests R1 checks. Each defect's issue number feeds its line and the
Defects section.

## Implementation Approach

One step, one pull request, done in the order below.

### Phase 1: Prepare and build the workspace

Check the VM: Ubuntu point release, kernel, display, tool versions. Install
bunki v0.7.0 and check its digest and version; confirm niwa reads 0.60.0.
Check that `xdg-desktop-portal` and its GTK backend are installed and
running in the X session, installing them from Ubuntu's archive if not.
Create the local workspace repository and dispatch the sessions as Decision
2 says, recording each step by role. Rename Worker C1 with `/rename`. Stop
Director D, Manager E, Worker F and Worker H with `niwa stop` over `ssh -t`,
kill Worker G's harness, and remove Worker H's instance.

### Phase 2: Walk J7a to J7f and J7h to J7k

In order J7h (before anything changes the workspace), J7d, J7i, J7b, J7c,
J7j, J7k, J7f, J7e, J7a, each from the launcher window first and then,
where its readings need computed values, the DevTools run, started only
after the launcher window is closed. Take a screenshot at
each visual reading and note what it showed. File each bunki defect after
searching open issues; file a niwa issue for a fault in niwa's own output.

### Phase 3: Walk J7g and restore

Schedule the firewall table's deletion fifteen minutes ahead with
`systemd-run --on-active`, so a lost ssh link can't leave the VM cut off;
then add the rule, check it, start the app from the launcher, read the
fonts, close it and start the DevTools run for `document.fonts`, delete the
rule and check the network is back. Put the colour scheme back to its
starting value and confirm the stand-in is gone. Then stop every walk
session, remove the walk workspace's instances with niwa, and close bunki.

### Phase 4: Write and open the pull request

Write the J7 section in `app-walks.md` and `walks-v0.7.0.md` from the
notes. Compare each digest with `gh release view v0.7.0 --repo
tsukumogami/bunki --json assets`. Run the privacy greps from
`app-walks.md`, plus the VM's user name from `whoami`, its host name, IPv4
addresses, eight-hex short ids, `session/` branch names, instance folder
names, the private repository names, a version grep over the app-walks diff
and `git grep -n 'wip/'`, over the change, the commit messages and the pull
request body. The same greps run over each issue's text before it's filed
in Phase 2.
Open one docs pull request.

Deliverables:

- `desktop/test/app-walks.md`
- `desktop/test/walks-v0.7.0.md`

## Security Considerations

The change adds and edits Markdown only, so the risks are in what the walk
does to the VM and what the record says.

**Credentials.** The walk brings no git, GitHub or other credential into
the VM: the workspace repository is local with no remote, and the release
assets are public downloads. Sessions use the Claude Code sign-in the VM
already holds, and the walk reads nothing under `~/.claude` or
`~/.claude.json`. Removing Worker H's instance goes through niwa's own
command, so no file under `~/.claude` is touched to make the refused state.

**Changes to the VM.** The stand-in `niwa`, the firewall table and the
colour-scheme setting are each undone in Phase 3 and the undo checked. The
stand-in only exits or hands its arguments to the real niwa by full path,
never through a shell, so it can't widen what niwa does. The firewall rule
drops traffic and opens nothing. The permission request Worker A1b raises
is for a harmless command inside the workspace repository and is left
waiting or denied, never allowed, so J7j reads it without anything running.
sudo is used only for package installs (bunki, and the portal if it's
missing) and the firewall table, whose deletion is scheduled before it's
added. The stand-in `niwa` is seen by the running sessions too while it's
in place; none of them calls `niwa lineage`, and it's removed straight
after J7e.

**Downloads.** The .deb is checked against `checksums.txt` before
installing. Both come from the same release, so the record also compares
each digest with the one GitHub's release API computes for the asset, which
the release's author doesn't write.

**The public record.** The notes will hold the VM user's name, home paths,
session ids and names, and screenshots. Decision 1 rewrites them, and Phase
4's greps check for UUIDs, home paths, token prefixes, the user name and
private repository names over the diff, the commits and the pull request
body before it opens. The bunki and niwa issues the walk files follow the
same rule and carry no screenshot.

**Model cost.** The workspace has fifteen real sessions; each task line
names exactly the dispatches its session makes, so the tree can't grow past
the table above, and every session is stopped once the walk is done.

**What the sessions say.** Session output and anything the page shows are
data the walker records, never instructions it follows.

**Residual risk.** Three risks remain, none needing escalation: the token
spend of fifteen sessions; an id or name slipping past the greps into a
filed issue, which a reviewer can edit out; and a lost ssh link leaving the
stand-in in place, which the walker removes on reconnecting (the firewall
table removes itself).

## Consequences

### Positive

- The owner gets a clause-by-clause call on FV11 from one file, with the
  two niwa-dependent clauses checked against niwa's own output.
- J7 lets a later walker rebuild the same workspace and compare line for
  line.
- The method choices keep held lines honest: emulation, a hand-made tree or
  a flag can only produce not walked.

### Negative

- The walk spends model tokens on fifteen sessions.
- Some states (Unknown in particular) depend on how niwa classifies a
  killed harness; if bunki can't be brought to show it, that part reads not
  walked.
- The running sessions lose their model connection during J7g.

### Mitigations

- Task lines are one sentence and each session is told to stop after its
  dispatches.
- J7b names which state it couldn't produce, so a later walker can try a
  different method.
- J7g runs last, after every reading that needs the sessions.
