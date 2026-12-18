---
schema: prd/v1
status: In Progress
problem: |
  The reviewer deciding whether FV11 of bunki's first-version roadmap holds
  has no record of the released app on a desktop. Every piece of FV11 is
  merged and shipped in v0.7.0, and niwa v0.60.0 now reports the role a
  session was dispatched with, but CI only checks colour pairs and page
  behaviour against stand-ins, so nobody has seen FV11's eleven Evidence
  clauses hold in the packaged app against real niwa sessions.
goals: |
  The repository holds one results file for the v0.7.0 FV11 walk on Ubuntu
  24.04, quoting each Evidence clause with an Ubuntu line saying held, not
  held or not walked with what was seen and a macOS line reading cut by the
  owner, with the tree's order checked against niwa's own output and every
  defect linked to its bunki issue, plus a release-free J7 procedure a later
  walker can repeat.
absorbed:
  - docs/briefs/BRIEF-bunki-walk-fv11.md
---

# PRD: bunki FV11 walk on v0.7.0

## Status

In Progress

Absorbed [BRIEF-bunki-walk-fv11](docs/briefs/BRIEF-bunki-walk-fv11.md); carried in Absorbed Brief.

## Absorbed Brief

The brief framed this as a gap in the record rather than in the product:
every piece of FV11 shipped in v0.7.0 and niwa v0.60.0 reports the role a
session was dispatched with, but nobody has seen the packaged app meet
FV11's eleven Evidence clauses on a real desktop against real niwa sessions,
so FV11 can't be closed or kept open on evidence, and a defect that only
shows with a real workspace would go unfound. The outcome it set: a reviewer
who wasn't at the desktop reads one results file and calls FV11 on Ubuntu
clause by clause, with the two clauses that waited on niwa judged against
what niwa reports, macOS reading as cut by the owner, and every defect
leading to its bunki issue. Its three journeys, the owner calling FV11, a
walker repeating the walk on a later release and a maintainer following a
defect to its issue, are the User Stories below; its boundary, walk all
eleven clauses on Ubuntu 24.04 in the existing walk VM with a workspace
whose roles niwa gave at dispatch, write one results file and a J7
procedure in one docs pull request, and fix, release or decide nothing
else, is the Requirements and Out of Scope below.

## Problem Statement

FV11 of bunki's first-version roadmap says a person works in bunki in its own
visual design. The page wears the design from `docs/wireframes/visual-design/`
in light and dark, says "session" where it said "task", opens its list with
what waits on the person, shows the sessions as a tree of who dispatched whom
or as a flat list, and has a home view to get back to. Its Evidence has eleven
clauses:

> "A reviewer opens the app with the system in light mode and again in dark,
> and sees each mode's tokens, type and layout match the design's views. A
> check in CI reads the page's tokens and fails any text pair under 4.5:1 or
> mark under 3:1."

> "The reviewer brings about a session in each state the app can show
> (working, your turn, not running, unknown, and one niwa refuses a message
> to) and names each from its shape and word with the page in greyscale."

> "The reviewer finds no "task" in the page's words, and sees the sessions
> waiting on them above the rest of the list, the permission card's gold edge
> (once FV7 has landed) matching that band, and gold used nowhere else."

> "In a workspace where a manager has dispatched workers and one worker has
> dispatched its own, the reviewer sees each session under its parent, joined
> by branch lines, matching `niwa lineage list` run in that workspace. A
> session that waits on them shows both in the band on top and in its place
> in the tree. They switch to the flat list and back."

> "With the lineage read made to fail, the reviewer sees the flat list and a
> line saying the tree can't be read, and no stale tree."

> "The reviewer selects a session, then gets back to the home view with Esc,
> again by clicking the selected row, and again from the wordmark, and sees
> what waits on them at its top."

> "The packaged app shows the design's fonts with the network off."

> "In a workspace holding a director with its tree, a manager with no
> director and its tree, a worker with no manager, and a top-level session of
> each kind that is Not running, the reviewer opens the tree and sees
> directors with their trees first, then managers without a director with
> their trees, then workers without a manager (a session niwa reports with no
> role sits in this last group). Every top-level session that is Not running
> comes after all three groups, in the same group order, and within a group
> the newest comes first. This clause waits on tsukumogami/niwa#1005, which
> has niwa report the role a session was dispatched with."

> "In the same workspace the reviewer finds a control on every node that has
> children, at every level of the tree, collapses a node, sees its whole
> subtree hidden, and expands it again."

> "The reviewer opens a conversation in which the session ran tools and sees
> no tool call shown. They press the one keyboard shortcut that toggles them,
> on either system, and see the tool calls; they press it again and see them
> hidden. With a question or a permission request waiting on them in that
> conversation, they see it shown with tool calls hidden and with them
> shown."

> "The reviewer renames a session after it was dispatched and sees its
> current name in its tree row and in its conversation header. This clause
> waits on tsukumogami/niwa#1003, which has niwa report a session's current
> name."

All of that code has merged. bunki v0.7.0, published 2026-12-17 at 23:07:46
UTC, carries the last of it: the tree's top level grouped by dispatch role
(bunki#163), a renamed session shown under its current name (bunki#156), and
newest first as the conversation's only order (bunki#159). niwa v0.60.0,
published 2026-12-18 at 00:37:39 UTC, adds `niwa dispatch --dispatch-role`
and a `dispatch_role` field on `niwa sessions --json` (niwa#1173, closing
niwa#1005); niwa already reports a session's current name (niwa#1003).

CI checks the page's colour pairs and its behaviour against stand-ins. It
never opens the packaged app, never drives sessions niwa dispatched with a
role, never renames one, and never takes the network away. So nobody has seen
FV11 hold on a real desktop, and the owner can't close it or keep it open on
evidence. The owner also cut macOS walks from this roadmap on 2026-12-16; a
record that leaves macOS blank or calls it not held would misstate why it's
missing.

## Goals

- A reviewer who wasn't at the desktop decides from one results file, clause
  by clause, whether FV11 holds on Ubuntu, without asking the walker.
- The two clauses that waited on niwa, the tree's order and the current name,
  are judged against what niwa reports in the same workspace, so a bunki
  defect reads apart from a niwa one.
- macOS reads as cut by the owner with the date of the decision, never as not
  held or not walked.
- Every defect the walk finds leads to its own bunki issue.
- A later walker finds a release-free J7 procedure beside the earlier walks
  and repeats it on a newer package.

## User Stories

- As the roadmap's owner deciding whether FV11 is done for the first
  version, I want each Evidence clause quoted with an Ubuntu line and a macOS
  line, so that I can close FV11 or keep it open from the results file alone.
- As a walker checking a release after v0.7.0 on Ubuntu, I want the
  workspace, the readings and the result lines written down without a
  release number, so that I can repeat the FV11 walk and compare my file with
  v0.7.0's line for line.
- As a bunki maintainer, I want each line that saw a defect to link the bunki
  issue filed for it, so that I can pick the defect up from the symptom the
  walk saw.

## Requirements

"The procedure" is the new J7 section of `desktop/test/app-walks.md`; "the
results file" is `desktop/test/walks-v0.7.0.md`; "the setup" is the setup
paragraphs under the results file's `## Ubuntu 24.04` heading, before its
result lines. J7a to J7k are the procedure's sub-clauses, one per Evidence
clause in the order the Problem Statement quotes them. "The walk workspace"
is the niwa workspace R6 defines. A reading "over DevTools" is taken with a
DevTools-protocol script run on the VM against the app's remote-debugging
port, as J5's setup describes. Sessions are told apart in the record by
labels of role, shape and creation order ("the second manager without a
director"), never by id or name.

A sub-clause reads held when every reading its requirement names was taken
and matched what that requirement expects; not held when any reading was
taken and contradicted it, naming the part that failed even if the rest
matched; and not walked when a reading it needs couldn't be taken, saying
which and why. A clause's Ubuntu line carries the same verdict word as the
sub-clause it rests on.

### Functional

- **R1. Release named.** The results file names v0.7.0, its publication time
  and the sha256 of each asset the walk installed and of `checksums.txt`, each
  equal to GitHub's digest for that asset. It says how the download was
  checked (for the .deb, `sha256sum --check --ignore-missing checksums.txt`
  printing OK) and that `dpkg-query -W bunki` read 0.7.0. If the walk
  installed with tsuku instead, it says so and gives `tsuku list`'s version.
- **R2. The machine and the tools.** The setup names the VM's Ubuntu point
  release and kernel, the display (Xvfb, its size, openbox), that the VM
  didn't build the package, and the version of niwa (0.60.0), koto, shirabe,
  Claude Code and tsuku. Any fact the walk didn't read is written "not read",
  never filled in.
- **R3. No credential brought in.** The setup says no git or GitHub
  credential, nor any credential from outside the VM, was brought into the
  VM; that nothing under `~/.claude` or `~/.claude.json` in the VM was read;
  and that the sessions ran on the Claude Code sign-in the VM already held,
  used as it was.
- **R4. Launcher and DevTools.** The setup says bunki was opened from rofi's
  application list, with rofi started under an empty environment and
  `PATH=/usr/bin:/bin` as earlier walks did, and each J7 result line says
  whether its readings came from that window or from a run started with
  `--remote-debugging-port`. A sub-clause whose reading needed the port reads
  not walked if no port listened.
- **R5. Screenshots.** The walker takes a screenshot at each visual reading
  (J7a to J7f and J7h to J7k, and J7g's rendered fonts) and keeps it outside
  the repository. The record describes in words what each showed, as earlier
  walks did, and commits no image.
- **R6. The walk workspace.** The setup describes, by role and shape only, a
  niwa workspace in the VM holding a director with its tree (at least one
  manager under it with workers of its own, so the tree is at least three
  levels deep), a manager with no director and its tree, a worker with no
  manager, a worker that dispatched its own, a session dispatched with no
  role, at least one top-level director, manager and worker that are Not
  running, a session renamed after dispatch, and, inside a tree, one session
  waiting on a question and one waiting on a permission request. At least
  two top-level sessions share a group, made at different times, so newest
  first can be seen within it; the setup names that group. Every session but
  the role-less one was started with `niwa dispatch --dispatch-role`, and each
  parent dispatched its children itself, so niwa records the link. The setup
  says how sessions were made Not running, Unknown and refused (R8).
- **R7. J7a, light and dark.** J7a says how the system's colour scheme was
  set to light and to dark and confirms the page followed it (the page's
  `prefers-color-scheme` reading over DevTools). For each mode it compares
  every colour token the design's stylesheet in
  `docs/wireframes/visual-design/index.html` defines for that mode with the
  page's computed value, expecting each to be equal; names the type families
  the page uses beside the design's; and names the design views the layout
  was compared with and each difference seen, or "none seen". It names the CI job and step that run the contrast check
  (`npm run contrast` and its self-test) and its result on the v0.7.0
  commit. J7a reads held only if a system-level setting switched the mode; if
  only DevTools emulation did, it reads not walked for that reason and still
  records the emulated readings.
- **R8. J7b, states in greyscale.** J7b names, for each of Working, Your
  turn, Not running, Unknown and a session niwa refused a message to, how the
  walker brought it about and the shape and word read from a greyscale view
  of the page (how the greyscale was made, in words), expecting the five to
  differ from one another by shape and word. The refused session is one whose
  message niwa turned away, and the line gives the word bunki showed for it.
  The setup names the action that made each of Unknown and refused; a state
  the walker couldn't bring about leaves J7b not walked, naming it.
- **R9. J7c, words, band and gold.** J7c says how the page's words were
  searched for "task" (visible text plus labels and titles, read over
  DevTools, case-insensitive, whole word) and what was found; that the band
  of sessions waiting on the person sat above the rest of the list; the
  computed colour of a permission card's edge beside the band's; and where
  the gold colours appear on the page, from a DevTools sweep of computed
  colours against the gold tokens. FV7's permission card ships in v0.7.0, so
  the card is expected. J7c is held only if no "task" is found, the band is
  on top, the card's edge computes to a gold the band uses, and no element
  outside the band and the permission card computes to a gold token.
- **R10. J7d, tree and flat.** In the walk workspace, J7d says each session
  sat under the parent `niwa lineage list` names for it, joined by branch
  lines, and that `niwa lineage list` was run in that workspace at the same
  time; that a session waiting on the person showed in the band and in its
  place in the tree; and that the list switched to Flat and back to Tree.
- **R11. J7e, a failed lineage read.** J7e says how the lineage read was made
  to fail (a stand-in `niwa` on the app's path that fails `niwa lineage` and
  passes everything else through), says a tree was on screen before the
  failure, quotes the line the page showed, says the sessions then showed as
  a flat run with none of that tree's nesting left, and says the stand-in was
  removed and the tree came back.
- **R12. J7f, the home view.** J7f says that with a session selected, Esc,
  a click on the selected row and a click on the wordmark each brought back
  the home view, and what the home view showed at its top.
- **R13. J7g, fonts offline.** J7g says how the network was taken away from
  the app and checked gone (a request to an outside host failing), that the
  packaged app was started with it gone, which font faces `document.fonts`
  reported loaded beside the design's families, and that the computed
  `font-family` of the page's body, heading and code text resolves to a
  loaded face. It says the network was restored.
- **R14. J7h, the tree's order.** Before reading the app, the walker writes
  the expected top-level order from `niwa sessions --json` (each session's
  `dispatch_role`, running state and creation time) and `niwa lineage list
  --json`, both run in the walk workspace. J7h gives that expected order and
  the order the tree showed, by role and state only, and says whether they
  match: directors with their trees, then managers without a director, then
  workers without a manager and sessions with no role, then the Not running
  top-level sessions in the same group order, newest first within each group.
  It says where the role-less session sat and names the group where newest
  first was seen.
- **R15. J7i, collapse controls.** J7i says a control showed on every node
  with children at each level of the walk workspace's tree, names the levels
  checked (at least three), and says a collapsed node hid its whole subtree
  and came back when expanded.
- **R16. J7j, tool calls.** J7j names a conversation in which the session ran
  tools, says no tool call showed when it opened, that Ctrl+O showed them and
  hid them again, and that a question or permission request waiting in that
  conversation showed both with tool calls hidden and shown.
- **R17. J7k, the current name.** J7k says how a session was renamed after
  dispatch, that `niwa sessions --json` then gave a `current_name` differing
  from its `session_name`, and that the new name showed in its tree row and
  its conversation header.
- **R18. Result lines.** Each of J7a to J7k has one line in the results file,
  `- <sub-clause>, Ubuntu: <held|not held|not walked>. <what was seen>`,
  following app-walks.md's result-line rule. A not-walked line says why; a
  not-held line links its bunki issue.
- **R19. The clauses.** A section quotes each of the eleven Evidence clauses
  word for word, as the Problem Statement quotes them, with an Ubuntu line
  under each naming the J7 sub-clause it rests on and carrying that
  sub-clause's verdict word, and a macOS line reading "cut by the owner
  (2026-12-16)" under every clause, the tool-call clause's "on either system"
  included; its Ubuntu line covers Ctrl+O on Ubuntu only.
- **R20. Defects linked.** Each defect the walk finds in bunki is filed as
  its own bunki issue, after a search of open issues for one already filed,
  and linked from the line that saw it. A `## Defects` section lists each
  issue with the sub-clause that saw it, the search terms used, and whether
  it changes a verdict (it does when a sub-clause reads not held because of
  it). With none, the section says none was found. Where niwa's own output is
  at fault (`niwa lineage list` and `niwa sessions --json` disagree, or
  `current_name` is wrong), the line reads not walked, names niwa as the
  cause and links a tsukumogami/niwa issue, and the defect isn't filed
  against bunki.
- **R21. Procedure.** app-walks.md gains a J7 section for FV11 on Ubuntu with
  a J7 setup (the walk workspace, the launcher and DevTools run, the greyscale
  view, the network cut) and J7a to J7k, each giving its actions, the
  readings that decide it, what is expected and its result line, and a table
  mapping FV11's clauses to J7a to J7k. Its title and intro name FV11 beside
  FV9, FV10 and FV15. The section names no version number of bunki or any
  tool.
- **R22. Results home.** The results land in a new
  `desktop/test/walks-v0.7.0.md` with the headings `## Release`,
  `## Ubuntu 24.04`, `## FV11's Evidence, clause by clause` and
  `## Defects`, in that order, in one docs pull request with the app-walks.md
  change and the documents this chain keeps under `docs/`.

### Non-functional

- **R23. Docs only.** The pull request changes only `.md` files under
  `docs/` and `desktop/test/`.
- **R24. Public record.** Nothing committed or in the pull request body names
  a private repository or a path in one, or holds a session id, a
  home-directory path (`~/` paths are fine), the VM's user name, a token or a
  screenshot; no committed content references a `wip/` path. Sessions are
  named by role and shape, never by id. The results file says once, in its
  intro, that its times are UTC.

## Acceptance Criteria

Diffs below are against `origin/main` after `git fetch`, taken as
`origin/main...HEAD` on the pull request's branch.

- [ ] The results file names v0.7.0 and its publication time; each digest it
      lists equals the one `gh release view v0.7.0 --repo tsukumogami/bunki
      --json assets` gives for that asset; it says how the download was
      checked, lists the digest of `checksums.txt` itself, and gives the
  installed version read as 0.7.0 (R1).
- [ ] The setup names the Ubuntu point release, the kernel, Xvfb with its
      size and openbox, and that the VM didn't build the package, and gives a
      version or "not read" for niwa, koto, shirabe, Claude Code and tsuku,
      with niwa reading 0.60.0 (R2).
- [ ] The setup says no git, GitHub or outside credential was brought in,
      nothing under `~/.claude` or `~/.claude.json` was read, and the
      existing Claude Code sign-in was used as it was (R3).
- [ ] The setup names rofi, its empty environment and its `PATH`, and each
      J7 result line names the launcher window or the DevTools run as its
      source; a line whose source is the DevTools run with no port reads not
      walked (R4).
- [ ] `git diff --name-only origin/main...HEAD` lists no image file, and the
      results file says the screenshots were kept outside the repository
      (R5).
- [ ] The setup describes a director with a tree at least three levels deep,
      a manager with no director and its tree, a worker with no manager, a
      worker that dispatched its own, a session with no role, a Not-running
      top-level director, manager and worker, a session renamed after
      dispatch, a question and a permission request waiting inside a tree,
      and a group holding two top-level sessions made at different times;
      says each but the role-less one was started with `niwa dispatch
      --dispatch-role` and each child by its parent; and says how sessions
      were made Not running, Unknown and refused (R6).
- [ ] J7a names the method that set the system colour scheme for each mode,
      the page's `prefers-color-scheme` reading, each design token with the
      page's value for light and for dark, the type families, the design
      views compared with each difference or "none seen", and the CI job,
      steps and result for the contrast check; it reads held only if the
      method is a system-level setting, and an emulation-only line reads not
      walked and still lists the emulated readings (R7).
- [ ] J7b names all five states, each with how it was brought about and the
      shape and word read in greyscale, and says how the greyscale was made
      (R8).
- [ ] J7c gives the "task" search method (case-insensitive, whole word,
      text plus labels and titles) and its result, the band's place, the card
      edge's colour beside the band's, and every place gold showed; a held
      line has no "task" found and gold only on the band and the card (R9).
- [ ] J7d says each session sat under the parent `niwa lineage list` gives,
      that a waiting session showed in the band and the tree, and that Flat
      and back to Tree were both seen (R10).
- [ ] J7e names the stand-in, says a tree showed before the failure, quotes
      the page's line, says none of that tree's nesting was left after it,
      and says the stand-in was removed and the tree came back (R11).
- [ ] J7f names Esc, the selected row and the wordmark, each bringing back
      the home view, and what showed at its top (R12).
- [ ] J7g says how the network was cut and checked gone, that the app was
      started with it gone, lists the loaded font faces beside the design's
      families, gives the computed `font-family` of body, heading and code
      text, and says the network was restored (R13).
- [ ] J7h gives an expected order derived from `niwa sessions --json` and
      `niwa lineage list --json` and the order the tree showed, both by role
      and state with no id, says whether they match, says where the role-less
      session sat, and names the group where newest first was seen (R14).
- [ ] J7i names at least three levels checked and says collapse hid the
      whole subtree and expand brought it back (R15).
- [ ] J7j says no tool call showed on opening, Ctrl+O showed then hid them,
      and the waiting question or permission request showed both ways (R16).
- [ ] J7k says how the session was renamed, that `current_name` differed from
      `session_name`, and that the new name showed in the tree row and the
      conversation header (R17).
- [ ] J7a to J7k each have exactly one Ubuntu result line in the results
      file, each reading held, not held or not walked; every not-walked line
      gives a reason and every not-held line links a bunki issue (R18).
- [ ] The clause section has eleven blockquotes, each matching the Problem
      Statement's quote of that clause word for word, each followed by an
      Ubuntu line naming its J7 sub-clause with the same verdict word as that
      sub-clause's result line, and a macOS line reading "cut by the owner
      (2026-12-16)"; no macOS line reads not held or not walked (R19).
- [ ] Every not-held line and every bunki defect mentioned links a
      `github.com/tsukumogami/bunki/issues/` issue; every line blaming niwa
      reads not walked and links a `github.com/tsukumogami/niwa/issues/`
      issue; and `## Defects` lists each bunki issue with its sub-clause, the
      search terms and whether it changes a verdict, or says none was found
      (R20).
- [ ] app-walks.md has a J7 section with a J7 setup, J7a to J7k each giving
      actions, readings, expected sights and a result line, and a table
      mapping FV11's clauses to them; its title and intro name FV9, FV10,
      FV11 and FV15; and `git diff origin/main...HEAD --
      desktop/test/app-walks.md | grep -E '^\+.*(\bv?[0-9]+\.[0-9]+\.[0-9]+|\bv[0-9]+\.[0-9]+)'`
      prints nothing (R21).
- [ ] `desktop/test/walks-v0.7.0.md` has `## Release`, `## Ubuntu 24.04`,
      `## FV11's Evidence, clause by clause` and `## Defects` in that order,
      and the one pull request whose head is the walk's branch carries it,
      the app-walks.md change and this chain's documents (R22).
- [ ] `git diff --name-only origin/main...HEAD` lists only `.md` files under
      `docs/` and `desktop/test/` (R23).
- [ ] Over the pull request's added lines and its body,
      `grep -nE '/home/|/Users/'`,
      `grep -nE '[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}'`,
      `grep -nE '(ghp|gho|github_pat)_|\bsk-[A-Za-z0-9]{20,}'`, a grep for
      the VM's user name as `whoami` printed it in the VM, and a grep for the
      names of the workspace's private repositories (kept with the walker's
      notes, not in the record) print nothing; every `github.com/` link points into
      a tsukumogami public repository; `git grep -n 'wip/'` finds nothing
      outside rule text; and the results file's intro says its times are UTC
      (R24).

## Out of Scope

- Walking on macOS: the owner cut macOS walks on 2026-12-16, and every macOS
  line says so.
- Fixing any defect the walk finds; each is its own issue.
- Changing bunki's code, the visual design, niwa, the install guides or the
  CI contrast check.
- Re-deciding the conversation's order (newest first only, bunki#159) or how
  niwa reports a session's role (`niwa dispatch --dispatch-role` and
  `dispatch_role` on `niwa sessions --json`).
- Updating the roadmap or FV11's status there; that's the owner's call from
  this record.
- Merging the pull request, tagging, closing issues or cutting a release.
- Any other first-version roadmap feature.

## Known Limitations

- The VM's display is Xvfb with openbox, not a GNOME session, so "the system
  in light mode" is whatever system-level colour setting Chromium reads there;
  J7a records which one, and reads not walked if none worked.
- Sessions in the walk workspace are real Claude Code sessions and spend
  model tokens; their prompts are kept short.
- niwa has no rename command; the rename is made in the session itself, the
  way a person would.
- The refused and Unknown states need a session niwa turns a message away
  from or can't classify, which means altering one of the walk's own
  sessions in the VM; the setup names the action, and a state that can't be
  made leaves J7b not walked.
- The walker is an agent driving the VM over ssh with xdotool, screenshots
  and DevTools; the acceptance criteria check that the record says what it
  must, not that it's true. A reviewer who doubts a line repeats that
  sub-clause from J7.

## Decisions and Trade-offs

- **The .deb as the walk's install.** It gives a digest check against
  `checksums.txt`, a version from `dpkg-query -W bunki`, and the same binary
  path J5 uses for the DevTools run. tsuku stays allowed, and R1 says what to
  record if it's used.
- **A system setting, not emulation, for light and dark.** The clause asks
  for "the system in light mode and again in dark". DevTools media emulation
  shows the tokens but not that the app follows the system, so emulation
  alone leaves J7a not walked rather than held.
- **A failing stand-in for the lineage read.** A `niwa` on the app's path
  that fails only `niwa lineage` takes the page down its unreadable branch at
  once and leaves sessions readable; a read slower than bunki's timeout would
  reach the same branch more slowly.
- **One sub-clause per clause.** J7a to J7k map one to one onto the eleven
  clauses, so each clause line rests on exactly one result line.
- **Roles given at dispatch.** The owner settled role reporting as
  `niwa dispatch --dispatch-role` and `dispatch_role` on `niwa sessions
  --json`; the walk uses exactly that and infers no role.
- **Screenshots kept, not committed.** Earlier walks committed no image and
  described what showed in words; this walk keeps its screenshots as the
  walker's evidence on the same rule.
- **Owner decisions carried as settled.** macOS walks cut (2026-12-16), the
  existing Ubuntu 24.04 VM reused (2026-12-15), and newest first as the
  conversation's only order (bunki#159, 2026-12-17).
