---
schema: design/v1
status: Current
problem: |
  v0.5.0 ships the Oldest first / Newest first control and three fixes to
  how a conversation reads, checked only by page tests and a headless app
  against a fake niwa. FV15 clause 1 needs the installed package opened
  from the launcher on the Ubuntu walk VM, a real conversation long enough
  to need Earlier messages, and each order observed precisely enough to
  call, with the results and a J5 procedure landed as docs.
decision: |
  Walk FV15 clause 1 on the earlier walks' Ubuntu 24.04 VM with the checked
  v0.5.0 deb, opened from rofi with the installed entry and a DevTools port
  added by rofi's command template. Make one real session in bunki of 60
  numbered messages over two turns, each followed by a read-only Glob, the
  second turn closing on a Markdown message, and count the written
  messages from the session's own record. Read each order from a fresh
  open, screenshot first and DevTools second. File defects after the walk,
  then write walks-v0.5.0.md and a J5 section after J4 in app-walks.md, in
  one docs pull request.
rationale: |
  Alternating messages with tool calls is the only way one turn yields many
  separate agent messages, which gives #140's case and a window-sized
  conversation at once, and the record gives a count bunki can't skew.
  rofi's template keeps the installed entry as the one picked while giving
  the scroll offset J5b needs; a shadowing entry or a shell start would not
  count as the launcher. J5 after J4 leaves FV10's steps as they are, and
  filing after the walk keeps the switch reads uninterrupted.
upstream: docs/prds/PRD-bunki-walk-fv15.md
decision_provenance: inline-resolved
---

# DESIGN: bunki FV15 walk on v0.5.0

## Status

Current

## Context and Problem Statement

FV15 clause 1 asks a reviewer to open a conversation with the setting off,
see it read oldest first, turn the setting on, and see the same
conversation read newest first with the message box and the
conversation's other controls at the top. The setting is the Oldest first
/ Newest first control bunki#106 added to the conversation header. v0.5.0
also carries three fixes this walk checks on the same install: every
message the agent writes shows, including text written between tool calls
(bunki#140); the agent's messages render as Markdown (bunki#141); and a
long conversation opens on a recent window with an Earlier messages
control that loads the window before it (bunki#142).

None of this has been seen on the installed package. The page tests and
the headless app run against a fake niwa whose generated records have no
tool calls and no Markdown, so they can't show #140 or #141 the way a real
session produces them, and the FV10 walk on v0.4.1 never opened a
conversation long enough to need a window.

The technical problem is making the observation trustworthy rather than
changing any code. Three things are hard:

- **A conversation that exercises everything at once.** It has to come
  from a real session in a workspace on the VM, typed into bunki's message
  box, not a fixture. It needs at least 60 agent messages numbered
  consecutively from 1 across at least two turns, one of them written
  between two tool calls in the same turn, at least one tool call so the
  tool-call control shows, and one message holding a heading, a bulleted
  list, bold text, inline code, a fenced code block, a table, an https link
  and an HTML tag. It has to be long enough that Earlier messages shows
  when the conversation opens. An agent asked to write numbered messages
  may merge or skip some, so the count bunki shows needs a count of what
  was actually written to compare against.
- **Reading order and placement exactly.** The newest-first layout puts,
  from the top, the header, the message box, then any permission card or
  hand-off notice, then the tool-call control, then the items newest
  first, with Earlier messages below them. (Since bunki#234 the card or
  notice stands above the message box.) Oldest first puts the header,
  the tool-call control, Earlier messages, the items oldest first, any card
  or notice, and the message box at the foot. The
  PRD's J5b check also needs the conversation's scroll position, read
  through DevTools, to be 0 right after the switch. A screenshot shows
  order but not the scroll offset, and the app has to be opened from the
  installed launcher entry, which carries no debugging argument.
- **Seams between windows.** Earlier messages must load the window before
  the one shown, put it at the old end in each order (above the items
  oldest first, below them newest first), and leave no gap or repeat in
  the numbering across the seam. Each order is checked from a fresh open
  of the conversation so both start on the latest window.

The walk runs on the Ubuntu 24.04 VM the earlier walks used: Xvfb with
openbox, rofi as the launcher, driven over ssh with screenshots, xdotool
and the app's DevTools port. The deliverable is one docs pull request: a
new `desktop/test/walks-v0.5.0.md` and a J5 section in
`desktop/test/app-walks.md`. The results file follows walks-v0.4.1.md's
shape, with the headings `## Release`, `## Ubuntu 24.04`,
`## FV15 clause 1` and `## Defects`.

## Decision Drivers

- **Release identity first.** The results name v0.5.0, the asset
  `bunki_0.5.0_amd64.deb`, its sha256, that it matched both GitHub's
  digest for the asset and its line in the release's `checksums.txt`, and
  the version `dpkg-query -W bunki` reports. A mismatch, a failed install
  or a version other than 0.5.0 makes every result line and the clause
  line read not walked with that reason (R1).
- **Same VM, opened from the launcher.** The earlier walks' Ubuntu 24.04
  VM, its point release and display named; earlier bunki windows closed
  first; the deb installed over the earlier package with the apt command
  from docs/install/deb.md, quoted; bunki opened through the installed
  desktop entry picked by name in rofi; niwa, koto, shirabe and Claude
  Code versions recorded, and whether a default web browser is set (R2).
- **No git or GitHub credential brought in.** The conversation needs none
  and none is signed in or copied onto the VM. The session runs on the
  Claude Code sign-in the VM already holds. `gh auth status`,
  `git config credential.helper` and `ssh-add -l` are recorded with what
  each printed (R3).
- **A real, countable conversation.** At least 60 consecutively numbered
  agent messages across two or more turns, one written between two tool
  calls, at least one tool call, one Markdown message with the eight
  elements, and Earlier messages showing on open (R4).
- **Each held rule checkable from the line.** J5a: items oldest to newest
  downward, message box below them, Earlier messages above (R6). J5b: from
  the top the message box, any card or notice, the tool-call control, the
  items newest first, Earlier messages below them, and scroll position 0
  after the switch, read through DevTools (R7). J5c: every numbered
  message shows in order after loading back to the start, the one between
  tool calls included (R8). J5d: each Markdown element rendered without
  its marks, the HTML tag shown as text, and bunki's window left on the
  conversation when the link is clicked (R9). J5e: in each order, opened
  afresh, Earlier messages loads the window before at the old end with no
  gap or repeat across the seam (R10).
- **One line per sub-clause.** `- <sub-clause>, Ubuntu: <held|not held|not
  walked>. <what was seen>`, every try recorded, a not-held line not
  stopping the walk (R11); the clause quoted word for word with one Ubuntu
  line, held only when J5a and J5b held, plus one line each for #140, #141
  and #142 (R12).
- **Defects filed once.** Open bunki issues searched by the symptom's key
  words first; a match linked, anything new filed with the step, what was
  seen, Ubuntu 24.04, v0.5.0 and steps to reproduce; a Defects section
  listing every link, or none (R13).
- **The procedure stays release-free.** app-walks.md gains a J5 section,
  J5a to J5e with actions and expected sights and the way to make the long
  conversation, and still names no bunki release (R14).
- **Small and public.** One docs pull request touching only `.md` files
  under `docs/` and `desktop/test/` (R15, R16); nothing committed, filed or
  posted names a private repository, a session id, a home path, the VM's
  user name, a token or a screenshot, and no committed content references
  a `wip/` path (R17).
- **Repeatable by the next walker.** The method should be something the
  procedure can describe in a few lines and a later walker can run on the
  same VM without new tooling.

## Considered Options

### Decision 1: How the long conversation is made

Resolved inline.

The conversation has to come from a real session typed into bunki's
message box, and it has to carry at least 60 numbered agent messages, one
written between two tool calls, at least one tool call, and one Markdown
message with eight elements. It also has to be long enough that Earlier
messages shows on open. An agent asked to number its messages can merge or
skip some, so J5c needs a count of what was written that doesn't come from
bunki.

Key assumptions:

- The workspace the earlier walks made on the VM is still there, and a new
  session can be started in it from bunki without a skill.
- A read-only tool call (Glob or Read inside the workspace) runs under the
  session's default permission mode without a permission card.
- Claude Code keeps each text block written between tool calls as its own
  assistant message in the session's record on the VM.

#### Chosen: Two prompted turns alternating numbered messages with a read-only tool call

The walker starts a new session in the earlier walks' workspace from
bunki and types the first prompt into the message box. It asks the agent
to write messages numbered 1 to 30, each as its own short message reading
`Message <n>.`, with one Glob call of the workspace's files after each
message, so every message sits between two tool calls except the first
and last. When the turn ends, a second prompt asks for messages 31 to 60
the same way, and for one closing message holding a heading, a bulleted
list, bold text, inline code, a fenced code block, a table, an https link
and an inert HTML tag, `<kbd>Ctrl</kbd>`. Before the first prompt the
walker records the session's permission mode and goes on only in the
default mode, where a read-only Glob needs no card. Two turns of 30
messages and 30 tool calls give about 120
items, about three 40-item windows, so Earlier messages shows on open and
J5c has to load twice to reach the start.

The written count comes from the session's own record on the VM: the
walker counts the assistant text blocks matching `Message <n>.` in the
Claude Code record with `jq`, and names which numbers, if any, the agent
skipped or merged. If the agent skipped a range, a further turn asks for
it and the setup says so. Only counts and numbers reach the results file;
the record's path holds a home path and a session id and is never quoted.

#### Alternatives Considered

**One message per turn, 60 turns.** Rejected: it takes 60 round trips,
and with no tool call inside a turn no message is written between two tool
calls, so #140's case never arises.

**A generated record.** Rejected: the PRD rules it out, and the generator
runs against a fake niwa with no tool calls and no Markdown.

**A `claude -p` run outside bunki, opened in bunki afterwards.** Rejected:
the prompt isn't typed through bunki's message box, so the conversation
doesn't come from the path the clause describes.

### Decision 2: How order, placement and scroll position are read

Resolved inline.

Every result line has to describe what a person would see, and J5b also
needs the conversation's scroll position read through DevTools right after
the switch. bunki has to be opened from the installed desktop entry picked
by name in rofi, and that entry carries no debugging argument.

Key assumptions:

- rofi's application mode applies its `-run-command` template to the
  entry's own command line.
- The v0.5.0 package still honors `--remote-debugging-port`, as
  `desktop/test/installed.test.mjs` relies on for the installed app.

#### Chosen: Screenshots for every reading, DevTools added through rofi's command template

The walker starts rofi as
`rofi -show drun -show-icons -run-command '{cmd} --remote-debugging-port=0'`
from its xdotool session with only the launcher's environment, types
`bunki`, checks the bunki entry with its icon is the one picked, and
presses Enter. rofi runs the installed entry's own command with the
argument appended, so the entry picked is still
`/usr/share/applications/bunki.desktop`. The walker reads the port from
`DevToolsActivePort` in bunki's config folder, deleting the file before
the launch and after the close since Electron never does, and reaches it
through a local forward on its ssh connection; the port listens on the
VM's loopback only.

Each reading takes a screenshot of the display first. DevTools then reads
the same page: the vertical order of the header, `form.message-box`, any
permission card or hand-off notice, `p.tools-control`, `ol.items` and
`p.earlier-control`; the numbered messages in `ol.items` from top to
bottom; and the conversation's `scrollTop`. Where the screenshot and the
read disagree, the line gives both.

If no port is listening after the launch, the walk goes on from
screenshots, the scroll reading isn't made, and J5b reads not walked with
that reason. The launch isn't repeated from a shell to get a port, since a
shell start doesn't count as the launcher.

#### Alternatives Considered

**Screenshots only.** Rejected: a screenshot shows order but not the
scroll offset R7 asks for, and leaves tightly packed items to guesswork.

**A user copy of the entry that adds the argument.** Rejected: a copy in
`~/.local/share/applications` shadows the installed entry, so the entry
picked in rofi is no longer the installed one.

**Starting `/opt/bunki/bunki --remote-debugging-port=0` from a shell.**
Rejected: app-walks.md says a shell start doesn't count as opening from
the launcher.

### Decision 3: Where the procedure goes and when defects are filed

Resolved inline.

app-walks.md's J1 to J4 are FV10's walk; J4 records the points of leaving
across J1a to J3e. The new check needs actions, expected sights and the
recipe for the conversation, and the procedure must still name no bunki
release.

Key assumptions:

- The release-free rule for app-walks.md covers the new section too.

#### Chosen: A J5 section after J4, defects searched and filed after the walk

app-walks.md gains `## J5: Conversation order and long conversations`
after J4, with a setup paragraph giving Decision 1's recipe and Decision
2's launch, then J5a to J5e in walk order, each with Setup, Do and Expect
as the earlier steps have. J4 stays as it is. Defects are noted with their
step and screenshot time during the walk; after it, the walker searches
bunki's open issues for each symptom's key words, links a match or files a
new issue, then writes the results file once with every link.

#### Alternatives Considered

**A separate procedure file for FV15.** Rejected: the PRD names
app-walks.md, and a second file splits the walk procedure in two places.

**Folding the checks into J1 to J3.** Rejected: those steps decide FV10,
and mixing in FV15's checks muddles which roadmap item a line decides.

**Filing each defect the moment it shows.** Rejected: it interrupts the
switch and reload reads, which are taken right after the action.

## Decision Outcome

The walk installs the checked v0.5.0 deb on the earlier walks' Ubuntu VM,
opens bunki from rofi with the installed entry and a debugging port added
by rofi's command template, and makes one real conversation of 60 numbered
messages over two turns, each message followed by a read-only tool call,
the second turn closing on a Markdown message. The same conversation is
then read in each order, screenshot first and DevTools second, with a
fresh open before each order so both start on the latest window.

The three decisions fit together: the alternating recipe gives a
conversation about three windows long with a message between tool calls
and a countable record, which is what J5c and J5e need; the screenshot and
DevTools reads give the control order, the item order and the scroll
offset J5a and J5b need without opening bunki any way but the launcher;
and J5 as its own section after J4 lets the next walker repeat the same
recipe and launch from app-walks.md. Defects are linked or filed after the
walk and the results written once.

## Solution Architecture

### Overview

No product code changes. The deliverable is two Markdown files in one pull
request: the new results file `desktop/test/walks-v0.5.0.md` and a J5
section in `desktop/test/app-walks.md`. The walk itself runs in the VM and
produces the evidence the results file describes; screenshots and notes
stay in scratch space outside the repository.

### Components

- **Walk VM.** Ubuntu 24.04 under Xvfb with openbox, reached over ssh;
  rofi as the launcher; bunki from `bunki_0.5.0_amd64.deb` installed with
  the apt command docs/install/deb.md gives; niwa, koto, shirabe and Claude
  Code as installed there, Claude Code on the sign-in the VM already holds.
- **Workspace and session.** The workspace the earlier walks made; a new
  session started in it from bunki with no skill, used only for this
  conversation.
- **Observation.** Screenshots of the display, xdotool for input, and the
  app's DevTools port on the VM's loopback reached through the walker's ssh
  connection.
- **`desktop/test/walks-v0.5.0.md`** (new). Release, Ubuntu 24.04 (setup,
  then J5a to J5e), FV15 clause 1 (the clause, its Ubuntu line, the three
  fix lines), Defects.
- **`desktop/test/app-walks.md`** (changed). A J5 section after J4.
- **bunki issues.** One per new defect, or a link to a matching open one.

### Key Interfaces

- **Result line:** `- <sub-clause>, Ubuntu: <held|not held|not walked>.
  <what was seen>[ <issue link>]`, one per sub-clause, every try recorded.
- **Clause line:** FV15 clause 1 quoted word for word as the PRD quotes it,
  then one Ubuntu line: held when J5a and J5b held, not walked when either
  was not walked and neither was not held, not held otherwise, naming the
  sub-clause not held.
- **Fix lines:** one each for
  [bunki#140](https://github.com/tsukumogami/bunki/issues/140),
  [bunki#141](https://github.com/tsukumogami/bunki/issues/141) and
  [bunki#142](https://github.com/tsukumogami/bunki/issues/142), taken from
  J5c, J5d and J5e.
- **Release block:** v0.5.0, the asset, its sha256 checked against
  GitHub's digest and `checksums.txt`, and `dpkg-query -W bunki`'s version.
- **The order control:** the header group labelled "Message order" with
  the buttons Oldest first and Newest first; the chosen one is pressed.
  The choice is kept in the page's local storage, so a reused install may
  open on Newest first, which the setup records and corrects before J5a.
- **J5a, setting off:** Oldest first chosen; expect the numbered messages
  to run from oldest at the top to newest at the bottom, Earlier messages
  above the items, the tool-call control above that and the message box
  at the foot.
- **J5b, setting on:** Newest first picked on the same conversation;
  expect from the top the header, the message box, any card or notice, the
  tool-call control, the items newest first, then Earlier messages; and
  `scrollTop` 0 read right after the switch.
- **J5c, #140:** with Oldest first chosen, Earlier messages pressed until
  the start of the record shows; expect every number from 1 to the last written, in order,
  including the ones written between tool calls; compare against the count
  from the session's record.
- **J5d, #141:** the closing Markdown message; expect each of the seven
  elements rendered without its marks, the HTML tag as literal text, and
  bunki's window still on the conversation after the link is clicked, with
  what the system did with the link recorded.
- **J5e, #142:** for each order, another session selected and this one
  again, then Earlier messages pressed once; expect the loaded window at
  the old end, above the items oldest first and below them newest first,
  with the numbers across the seam running on with no gap or repeat.

The procedure text uses bunki's own words for the controls, and the
results file uses the same words, so the next walker compares like with
like.

### Data Flow

1. Download the deb and `checksums.txt` with curl from the release's
   download addresses, check the sha256 against GitHub's digest and
   `checksums.txt`, close earlier bunki windows, install with apt, and
   record `dpkg-query -W bunki`, the toolkit versions, the default-browser
   check and the credential presence checks.
2. Open bunki from rofi, start the session, run the two prompted turns,
   and count the numbered messages in the session's record.
3. Open the conversation and record what the order control showed; pick
   Oldest first if needed.
4. Walk J5a, J5b, J5c, J5d and J5e, a screenshot and a DevTools read for
   each reading, noting defects with their step.
5. Search open bunki issues per defect; link a match or file a new issue.
6. Write walks-v0.5.0.md (Phase 1), then the J5 section of app-walks.md
   from what the walk did (Phase 2).
7. Run the public-record greps over the changed files, the filed issue
   bodies and the PR body, and open one docs pull request.

## Implementation Approach

### Phase 1: Walk in the VM and write the results

Steps 1 to 5 of the data flow on the VM, then the results file from the
notes. The walk must run before anything can be written, and filing
defects comes before the results so each line can link its issue.

Deliverables:

- `desktop/test/walks-v0.5.0.md`
- any bunki issues the walk files

### Phase 2: Add the J5 procedure and open the pull request

Write the J5 section in app-walks.md from what the walk actually did, so
the recipe and the launch are the ones that worked, run the public-record
checks and the release-number grep, and open one docs pull request
carrying both files.

Deliverables:

- `desktop/test/app-walks.md`
- one docs pull request

## Security Considerations

**Downloaded package.** The walk installs `bunki_0.5.0_amd64.deb` as root,
so a corrupted or swapped asset is the main risk. Its sha256 is checked
against GitHub's digest for the asset and the release's `checksums.txt`
before install, and `dpkg-query -W bunki` must report 0.5.0; any mismatch
makes every line not walked. The install happens only in the walk VM.

**Permissions.** Root in the VM is used for apt only. The walker records
the session's permission mode before the first prompt and starts only in
the default mode. The session's tool calls are read-only Glob calls inside
the workspace, which need no card there; if a permission card shows
anyway, it is denied and noted, never allowed, so the session gets no
write, network or credentialed action. The workspace holds only the
earlier walks' localhost repository, so what the agent reads is the walks'
own seeded files.

**The DevTools port.** Whoever reaches the port controls the page, so it
listens on the VM's loopback only, on a port the system picks, and is
reached through a local forward on the walker's ssh connection bound to
127.0.0.1 at both ends, never exposed on another interface. The walker
uses it only to read the page (element order, text and `scrollTop`);
every click and keystroke goes through xdotool, as a person's would. It closes with bunki, and
`DevToolsActivePort` is deleted before the launch and after the close. The
walk VM has one login user.

**Credentials.** No git or GitHub credential is brought onto the VM or
signed in there; the conversation needs none. `gh auth status`,
`git config credential.helper` and `ssh-add -l` are recorded with what each
printed when that names no account, and as present otherwise. The
walker's ssh connection forwards no agent. Claude Code runs on the sign-in
the VM already holds; the walk neither reads nor copies it. That sign-in is the one valuable
thing on the VM, and a package installed as root could reach it: the
release checks below are what protects it, and the residual risk is
stated there. The VM is not reset after the walk, since later walks reuse
it as the owner asked; the downloaded deb and `checksums.txt` are deleted
once installed.

**Content in the conversation.** The prompts ask for numbered lines and a
fixed Markdown sample whose link points at bunki's public repository, so
the conversation carries nothing private. The HTML tag is the inert
`<kbd>Ctrl</kbd>`, expected shown as text; it is never a script or a tag
that loads anything. Clicking the link hands it to the system's handler,
which opens that public page or nothing.

**Release checks.** GitHub's asset digest and `checksums.txt` come from the
same release, so together they catch a corrupted or swapped download but
not a compromised release; the walk trusts the release as published, which
is what it is testing. A compromised release installed as root could reach
the VM's Claude Code sign-in; that residual risk is accepted for a release
the project itself published, and the owner can revoke the sign-in if a
release is ever found compromised.

**Public record.** The results, any filed issues and the pull request are
public. Only counts and message numbers come from the session's record,
never its path or ids. Before committing and before opening the pull
request, the walker greps the added lines, issue bodies and PR body for
home-directory paths, UUIDs, token prefixes, email addresses, IP
addresses, the VM's user name,
`github.com/` links outside tsukumogami's public repositories and `wip/`
references, and commits no screenshot. Residual risk is an identifier the
greps don't match, such as a host or account name in quoted app text or a
path shown in a tool call; the walker reads each line for that, and quotes
no tool-call path, before the pull request opens.

## Consequences

### Positive

- A reviewer gets one file that decides FV15 clause 1 on Ubuntu for
  v0.5.0, read side by side with walks-v0.4.1.md.
- The three conversation fixes get their first check on the installed
  package, against a real session with tool calls and Markdown.
- J5c's count rests on the session's own record, not on what bunki shows.
- The next walk inherits a recipe and a launch it can repeat.

### Negative

- The agent may not number its messages exactly as asked, which costs a
  further turn and makes the recipe less predictable.
- The debugging port comes from rofi's command template, which a person
  opening bunki from a desktop wouldn't use; if rofi ignores the template,
  J5b's scroll reading can't be made.
- The walk uses Xvfb with openbox and rofi, not a GNOME desktop.
- Screenshots aren't committed, so the record rests on the walker's
  descriptions.

### Mitigations

- The setup records how many turns it took and which numbers were skipped
  or re-asked, so a reviewer knows what the conversation was.
- The argument changes nothing bunki shows; the setup names the template,
  and a failed port makes J5b not walked rather than read another way.
- The setup names the display and launcher, as the earlier walks did.
- Each line states what was seen precisely enough to check against a
  re-walk, with DevTools reads backing the screenshot where they agree.
