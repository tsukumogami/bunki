---
schema: design/v1
status: Draft
problem: |
  v0.5.0 ships the Oldest first / Newest first control and three fixes to
  how a conversation reads, checked only by page tests and a headless app
  against a fake niwa. FV15 clause 1 needs the installed package opened
  from the launcher on the Ubuntu walk VM, a real conversation long enough
  to need Earlier messages, and each order observed precisely enough to
  call, with the results and a J5 procedure landed as docs.
upstream: docs/prds/PRD-bunki-walk-fv15.md
---

# DESIGN: bunki FV15 walk on v0.5.0

## Status

Draft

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
  first, with Earlier messages below them; oldest first reverses that. The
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

Not written yet: a later /design phase replaces this line.

## Decision Outcome

Not written yet: a later /design phase replaces this line.

## Solution Architecture

Not written yet: a later /design phase replaces this line.

## Implementation Approach

Not written yet: a later /design phase replaces this line.

## Security Considerations

Not written yet: a later /design phase replaces this line.

## Consequences

Not written yet: a later /design phase replaces this line.
