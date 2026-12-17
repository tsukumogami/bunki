---
schema: prd/v1
status: In Progress
problem: |
  The reviewer deciding whether FV15 clause 1 of bunki's first-version
  roadmap holds has no record of it on a real desktop. v0.5.0 ships the
  Oldest first / Newest first control (bunki#106) and three conversation
  fixes (bunki#140, bunki#141, bunki#142), checked only by page tests and a
  headless app, so nobody has seen either order, or the fixes, on the
  installed package.
goals: |
  The repository holds a record of FV15 clause 1 walked on v0.5.0 on Ubuntu,
  saying held or not held with what each order showed, plus one line each
  for #140, #141 and #142 from the same install, with a bunki issue for
  every defect found, so a reviewer can decide from it alone whether the
  clause holds.
absorbed:
  - docs/briefs/BRIEF-bunki-walk-fv15.md
---

# PRD: bunki FV15 walk on v0.5.0

## Status

In Progress

Absorbed [BRIEF-bunki-walk-fv15](docs/briefs/BRIEF-bunki-walk-fv15.md); carried in Absorbed Brief.

## Absorbed Brief

The brief framed this as a gap in the record rather than in the product:
v0.5.0 carries the Oldest first / Newest first control and three
conversation fixes, all checked only by page tests and a headless app, so
nobody can close or keep open FV15 clause 1 on evidence. The outcome it set:
a reviewer who wasn't at the desktop reads one results file for v0.5.0 and
sees what the same conversation looked like with the setting off and on,
plus a line each for #140, #141 and #142, with every defect leading to its
own bunki issue. Its three paths, the walker repeating the check from the
procedure, the reviewer deciding whether the clause holds, and a defect
becoming its own issue, are the User Stories below; its boundary, walk and
record on Ubuntu only, fix nothing and leave clause 2 to the owner, is the
Requirements and Out of Scope below.

## Problem Statement

FV15 of bunki's first-version roadmap asks that a conversation can read
newest first. Its first clause is checked by a reviewer at a real desktop:

> "A reviewer opens a conversation with the setting off and sees it read
> oldest first, as it does today. They turn the setting on and see the same
> conversation read newest first, with the message box and the
> conversation's other controls at the top."

The setting is the Oldest first / Newest first control
[bunki#106](https://github.com/tsukumogami/bunki/pull/106) added to the
conversation header. v0.5.0, released on 2026-12-17, carries it together
with three changes to how a conversation reads: every message the agent
writes now shows
([bunki#140](https://github.com/tsukumogami/bunki/issues/140)), the agent's
messages render as Markdown
([bunki#141](https://github.com/tsukumogami/bunki/issues/141)), and a long
conversation sends a recent window with an Earlier messages control that
loads the window before it
([bunki#142](https://github.com/tsukumogami/bunki/issues/142),
[bunki#147](https://github.com/tsukumogami/bunki/pull/147)). Each was
checked by page tests and a headless app with a fake niwa. The FV10 walk on
v0.4.1 ([walks-v0.4.1.md](../../desktop/test/walks-v0.4.1.md)) saw Markdown
shown raw, which #141 fixes, and never opened a conversation long enough
to need a window.

Nobody has installed v0.5.0, opened a long conversation from the launcher
and looked at it in each order. FV15 clause 1 can't be closed or kept open
on evidence, and the three fixes have no check on the installed app.

## Goals

- A reviewer who wasn't at the desktop reads one results file for v0.5.0
  and decides from it alone whether FV15 clause 1 holds on Ubuntu: what the
  conversation showed with the setting off, and what the same conversation
  showed with it on, including where the message box and the other
  controls sat.
- The same file says, in one line each, what the installed app showed for
  every agent message in a long conversation (#140), Markdown (#141) and
  Earlier messages in both orders (#142).
- Every defect the walk finds leads to its own bunki issue, linked from the
  line it broke.

## User Stories

- As the walker, an agent driving the existing Ubuntu 24.04 walk VM over
  ssh with screenshots, xdotool and the app's DevTools port, I want a
  written procedure for the conversation-order check, so that I can install
  the release, open a long conversation from the launcher, record each
  order and each fix, and the next walker can repeat it the same way.
- As the roadmap's reviewer deciding whether FV15 clause 1 is done, I want
  one results file with the clause quoted, an Ubuntu line under it, a line
  per fix and a link for every defect, so that I can decide without having
  been at the desktop or reading page tests.
- As a contributor picking up a fix, I want each defect filed as its own
  bunki issue naming the step, what was seen, Ubuntu 24.04, v0.5.0 and the
  steps to reproduce, so that the work starts from a filed symptom.

## Requirements

Result lines use new sub-clause names that continue the walk procedure's
step numbering: J5a for the setting off, J5b for the setting on, J5c for
#140, J5d for #141 and J5e for #142. A sub-clause is the unit a result line
is recorded against. "The setup" means the setup paragraphs under the
results file's Ubuntu 24.04 heading, before the result lines.

### Functional

- **R1. Release named.** The results file names v0.5.0, the asset installed
  (`bunki_0.5.0_amd64.deb`), its sha256, that the sha256 matched both
  GitHub's digest for the asset and its line in the release's
  `checksums.txt`, and the version `dpkg-query -W bunki` reports. If the
  digest doesn't match, the install fails or the version isn't 0.5.0, every
  result line and the clause line read not walked with that reason.
- **R2. Same VM, from the launcher.** The walk runs in the Ubuntu 24.04 VM
  the earlier walks used, named in the setup by its Ubuntu point release and
  display (Xvfb with openbox). Every bunki window left from earlier walks is
  closed first, and the deb is installed over the earlier package with the
  apt command in bunki's Ubuntu install guide
  ([docs/install/deb.md](../install/deb.md)); the setup quotes the command
  run. bunki is opened through the installed desktop entry picked by name in
  rofi, and the setup names the entry picked. The setup records the niwa,
  koto, shirabe and Claude Code versions on the VM, and whether the VM has a
  default web browser (`xdg-settings get default-web-browser`).
- **R3. No git or GitHub credential brought in.** The conversation needs no
  git or GitHub credential, and none is brought onto the VM, signed in or
  copied in for this walk. The agent session runs on the Claude Code sign-in
  the VM already holds from the earlier walks, unchanged. The setup records
  the presence checks it ran (`gh auth status`, `git config
  credential.helper`, `ssh-add -l`) and what each printed.
- **R4. A long conversation.** The walker makes the conversation in a real
  session in a workspace on the VM, through bunki's message box, not from a
  fixture. It holds at least 60 agent messages numbered consecutively from
  1, written across at least two turns, at least one of them written
  between two tool calls in the same turn; at least one tool call, so the
  tool-call control shows; and one agent message holding a heading, a
  bulleted list, bold text, inline code, a fenced code block, a table, an
  https link and an HTML tag. When the conversation is opened, Earlier
  messages shows at its old end. The setup says how the conversation was
  made, the number of turns, numbered messages and tool calls, and which
  numbered message was written between tool calls.
- **R5. Setting off first.** The setup records what the order control
  showed when the conversation first opened. If it read Newest first, as a
  reused install might, the walker picks Oldest first before J5a and the
  setup says so.
- **R6. J5a, the setting off.** With Oldest first chosen, J5a holds when
  all three are seen: the items run from oldest at the top to newest at the
  bottom, the message box sits below the items, and Earlier messages sits
  above them. The line names the first and last numbered message in the
  window and where the message box, the tool-call control and Earlier
  messages sat.
- **R7. J5b, the setting on.** The walker picks Newest first on the same
  conversation. J5b holds when all of these are seen: from the top of the
  conversation, the message box comes first under the header, then the
  permission card or hand-off notice if one is showing, then the tool-call
  control, then the items with the newest at the top; Earlier messages
  sits below the items; and the conversation's scroll position reads 0 (the
  top) right after the switch, read through DevTools. The line names the
  first and last numbered message seen, gives the order of the controls
  from the top, and says whether a card or notice was showing.
- **R8. J5c, #140.** After loading Earlier messages until the record's
  start is shown, J5c holds when every numbered agent message from R4 shows
  in the conversation, in order, including the one written between two tool
  calls. The line gives how many numbered messages were written, how many
  showed, and which, if any, were missing.
- **R9. J5d, #141.** J5d holds when the Markdown message from R4 shows each
  element rendered with none of its Markdown marks: the heading as larger
  text with no `#`, the list as bullets with no leading `-`, bold text
  without asterisks, inline code in a code face without backticks, the code
  block as a block without its fences, the table as a grid without pipes,
  and the link as its text without brackets or parentheses; the HTML tag
  shows as literal text; and clicking the link leaves bunki's window on the
  conversation rather than loading the page there. The line names each
  element and how it showed, and what the system did with the link (a
  browser opened, or nothing opened because the VM has no browser).
- **R10. J5e, #142.** Before each order is checked, the conversation is
  opened afresh (another session selected, then this one again), so it
  starts on the latest window. J5e holds when, in each order, Earlier
  messages loads the window before the one shown, the loaded items sit at
  the old end (above the items reading oldest first, below them reading
  newest first), and across the seam the numbered messages run with no gap
  and no repeat. The line gives, for each order, where the loaded items went
  and the numbers either side of the seam.
- **R11. Results per sub-clause.** Each of J5a to J5e has exactly one line,
  `- <sub-clause>, Ubuntu: <held|not held|not walked>. <what was seen>`. A
  not-walked line says why. When a sub-clause is tried more than once, the
  line records every try and reads held only if the last try held, saying
  what changed between tries. A sub-clause that isn't held doesn't stop the
  walk: the later sub-clauses are still walked.
- **R12. The clause and the fixes.** A section quotes FV15 clause 1 word for
  word as the Problem Statement above quotes it, and gives under it one
  Ubuntu line. The line reads held when J5a and J5b both held, not walked
  when either was not walked and neither was not held, and not held
  otherwise, naming the sub-clause that wasn't held; it says what was seen.
  A second part gives one line each for #140, #141 and #142, linking the
  issue and saying what the installed v0.5.0 showed, taken from J5c, J5d
  and J5e.
- **R13. Defects filed.** Before filing, the walker searches bunki's open
  issues for the symptom's key words; an open issue describing the same
  symptom on the same step is linked instead of filing a new one. Each new
  defect is filed as its own bunki issue naming the sub-clause or step,
  what was seen, Ubuntu 24.04 and v0.5.0, and the steps to reproduce it.
  The line the defect broke links the issue, a not-walked line caused by a
  defect links it too, and a defect seen outside J5a to J5e (at install or
  launch, say) is linked from the setup. A Defects section lists every
  issue linked, saying whether it was filed in this walk or already open
  and, for an already-open one, the search that found it; with none, it
  says none.
- **R14. Procedure kept current.** The walk procedure in
  [app-walks.md](../../desktop/test/app-walks.md) gains a J5 section with
  J5a to J5e, each giving its actions and expected sights, and the way to
  make the long conversation of R4. It still names no bunki release number.
- **R15. Results home.** The results land in a new
  `desktop/test/walks-v0.5.0.md` with the headings `## Release`,
  `## Ubuntu 24.04` (setup, then the J5a to J5e lines), `## FV15 clause 1`
  (the clause, its Ubuntu line and the three fix lines) and `## Defects`.
  It lands in one docs pull request together with the procedure update.

### Non-functional

- **R16. Docs only.** The pull request changes only `.md` files under
  `docs/` and `desktop/test/`.
- **R17. Public record.** Nothing in the results file, the app-walks.md
  change, the filed issues or the pull request body names a private
  repository or a path in one, or holds a session id, a home-directory
  path, the VM's user name, a GitHub login other than in an issue or PR
  link, a token or a screenshot. No committed content references a `wip/`
  path.

## Acceptance Criteria

- [ ] The results file names v0.5.0, `bunki_0.5.0_amd64.deb`, its sha256,
      that it matched GitHub's digest and `checksums.txt`, and that
      `dpkg-query -W bunki` reported 0.5.0; a mismatch or failed install
      makes every result line and the clause line not walked with that
      reason (R1).
- [ ] The setup names the VM's Ubuntu point release and display, says the
      earlier bunki windows were closed, quotes the apt install command,
      names rofi and the desktop entry picked, gives the niwa, koto,
      shirabe and Claude Code versions, and says whether a default browser
      is set (R2).
- [ ] The setup lists `gh auth status`, `git config credential.helper` and
      `ssh-add -l` with what each printed, and says no git or GitHub
      credential was brought in and Claude Code's existing sign-in was left
      as it was (R3).
- [ ] The setup says how the conversation was made and gives the number of
      turns, of numbered messages (60 or more) and of tool calls, names the
      numbered message written between tool calls, lists the Markdown
      message's eight elements, and says Earlier messages showed when the
      conversation opened (R4).
- [ ] The setup says what the order control showed when the conversation
      first opened, and whether Oldest first had to be picked (R5).
- [ ] The J5a line names the first and last numbered message in the window
      and where the message box, tool-call control and Earlier messages
      sat; it reads held only if the items ran oldest to newest downward,
      the message box was below them and Earlier messages above them (R6).
- [ ] The J5b line gives, from the top, the order of the message box, any
      card or notice, the tool-call control and the items, names the first
      and last numbered message, places Earlier messages, and gives the
      scroll position read after the switch; it reads held only if the
      message box came first, the items ran newest to oldest downward,
      Earlier messages was below them and the scroll position was 0 (R7).
- [ ] The J5c line gives the count of numbered messages written and shown,
      and names any missing; it reads held only if none was missing,
      the one written between tool calls included (R8).
- [ ] The J5d line names all seven rendered elements and how each showed,
      how the HTML tag showed, and what happened when the link was clicked;
      it reads held only if no element showed its Markdown marks, the tag
      showed as text and bunki's window stayed on the conversation (R9).
- [ ] The J5e line covers both orders, each opened afresh, says where the
      loaded items went and gives the numbers either side of the seam; it
      reads held only if, in both orders, the loaded items sat at the old
      end and the numbers ran with no gap or repeat (R10).
- [ ] Exactly one line exists for each of J5a, J5b, J5c, J5d and J5e, each
      reading held, not held or not walked; each not-walked line gives a
      reason; a line tried more than once records each try; every
      sub-clause after a not-held one has its own line (R11).
- [ ] FV15 clause 1 is quoted identically to this PRD's Problem Statement
      and followed by one Ubuntu line whose reading follows R12's rule from
      the J5a and J5b readings and names any sub-clause not held; #140, #141
      and #142 each have one line linking the issue and saying what v0.5.0
      showed (R12).
- [ ] Every not-held line, and every not-walked line caused by a defect,
      links a bunki issue; each issue filed in this walk names the
      sub-clause or step, what was seen, Ubuntu 24.04 and v0.5.0, and steps
      to reproduce; the Defects section lists every linked issue as filed
      in this walk or already open, giving the search for an already-open
      one, or says none (R13).
- [ ] app-walks.md has a J5 section with J5a to J5e, each with actions and
      expected sights, and the way to make the long conversation;
      `git diff origin/main... -- desktop/test/app-walks.md | grep -E '^\+.*v?0\.[0-9]+\.[0-9]+'`
      prints nothing (R14).
- [ ] `desktop/test/walks-v0.5.0.md` exists with the headings
      `## Release`, `## Ubuntu 24.04`, `## FV15 clause 1` and
      `## Defects`, and `gh pr list` shows exactly one open pull request
      carrying it and the app-walks.md change (R15).
- [ ] `git diff --name-only origin/main...` lists only `.md` files under
      `docs/` and `desktop/test/` (R16).
- [ ] Over the added lines of `desktop/test/` in the PR's diff, the bodies
      of the filed issues and the PR body: `grep -nE '/home/|/Users/'`,
      `grep -nE '[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}'`,
      `grep -nE 'gh[pousr]_'` and a grep for the VM's user name find
      nothing; no image is added or embedded; every `github.com/` link
      points into one of tsukumogami's public repositories (tsuku, koto,
      niwa, shirabe, bunki, dot-niwa, .github); and `git grep -n 'wip/'`
      finds no reference outside this PRD's and its design's own rule text
      (R17).

## Out of Scope

- FV15 clause 2, which is the roadmap owner's judgement rather than a walk.
- Fixing anything the walk finds; each defect gets its own issue and a
  later change.
- macOS, which was cut from this roadmap's walks.
- Re-walking FV10 or any other roadmap item, or any release but v0.5.0.
- Bringing any git or GitHub credential onto the VM, or signing in there.
- Checking that the order choice survives a restart or follows across
  windows, and making Earlier messages fail on purpose; page tests cover
  both, and the clause asks neither.
- Merging the pull request, tagging, closing issues or cutting a release.

## Known Limitations

- The window is at least 40 items, counted back to a point the reader can
  start a window at, and hidden tool calls count toward it, so fewer than
  40 lines may show before Earlier messages. The walk judges the seam by
  the numbered messages, not by counting lines.
- The VM's display is Xvfb with openbox, not a GNOME session, so bunki is
  opened from rofi rather than GNOME's app grid.
- The walker is an agent driving the VM, not a person's hands. Order and
  placement are read off screenshots, and DevTools reads of the page are
  used where a screenshot leaves them in doubt.

## Decisions and Trade-offs

- **Same shape as walks-v0.4.1.md.** The results follow the last walk's
  sections, so a reviewer reads the walks side by side.
- **A real session, not a fixture.** A generated record runs against a fake
  niwa with no tool calls or Markdown, so it couldn't show #140 or #141. The
  conversation is made in a session on the VM through bunki's message box,
  with numbered messages so a gap or repeat can be seen.
- **New J5 sub-clauses.** app-walks.md's J1 to J4 are FV10's. FV15's check
  gets its own section, J5, rather than being folded into an FV10 step.
- **Claude Code's existing sign-in is used.** A real session needs Claude
  Code signed in, which the VM already is from the earlier walks. The rule
  against bringing credentials in covers git and GitHub, which this walk
  doesn't need at all.
- **Link opening judged from bunki's side.** The VM may have no browser, so
  J5d holds when bunki's window stays on the conversation, and the line
  records what the system did with the link.
- **Persistence left to tests.** The clause asks only that turning the
  setting on changes the order, so the walk doesn't restart the app to check
  the choice is kept.
- **Defects are filed.** The task asks that each defect be filed as a bunki
  issue and linked, so new defects are filed rather than only proposed.
