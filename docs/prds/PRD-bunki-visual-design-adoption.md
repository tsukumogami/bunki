---
schema: prd/v1
status: Done
problem: |
  bunki's page still looks and reads like a first working draft: system
  fonts, no palette, marks that are words alone, and "task" everywhere. A
  person running many sessions can't see at a glance which ones wait on
  them, or who dispatched whom, and nothing checks that text stays readable
  as colours are added.
goals: |
  The page follows the visual design in light and dark, says "session",
  opens with what waits on the person, and shows every session under the
  session that dispatched it, or in a plain list when the person prefers.
  Each state reads from a shape and a word, the typefaces come with the
  app, and a check in CI keeps the colours readable.
absorbed:
  - docs/briefs/BRIEF-bunki-visual-design-adoption.md
---

# PRD: bunki visual design adoption

## Status

Done

Absorbed [BRIEF-bunki-visual-design-adoption](docs/briefs/BRIEF-bunki-visual-design-adoption.md); carried in Absorbed Brief.

## Absorbed Brief

The feature exists because bunki has a visual design and the page a person
opens doesn't follow it. The brief framed the gap as four costs to someone
running many sessions: they can't find what waits on them, they can't see
who dispatched whom, a session's state depends on reading a word, and the
page says "task" and has nowhere to rest. Beside those it named a page with
no identity of its own and no check on contrast. The Problem Statement
below states all of it.

The outcome it set: a person reads the window top to bottom in the order
that matters to them, first what waits on them, flat and on top, then every
session under the one that dispatched it, or the plain list if they prefer.
Each state is a shape followed by its word and survives greyscale; gold
means "waiting on you" and nothing else; the window follows the system's
light or dark setting, says "session", rests on a home view, and needs no
network. When lineage can't be read the person sees the flat list and a
line saying so, never an older tree. Goals carries this outcome.

It drew seven scenarios (checking what needs them, following work down its
dispatches, preferring the plain list, not relying on colour, working
offline in dark mode, lineage that can't be read, and a contributor
changing a colour), which the User Stories carry, with one added for
keyboard and screen-reader use. Its boundary took in the look, the marks,
the word, the band, the tree and flat list, the home view with three ways
back, bundled typefaces, the contrast check and a read-only lineage read,
and left out role tags, a "Waiting on its manager" mark, the permission
request's behaviour, the home view's step line and counts, the top bar's
command and live lines, packaging and any new power over a session.
Requirements and Out of Scope carry that boundary. The brief left three
questions open (one workspace in the tree or all, what else the home view
lists, whether the tree-or-flat choice is remembered); Decisions and
Trade-offs settles each.

## Problem Statement

bunki has a visual design, drawn from bunki running on a working machine
with many sessions. It lives in
`docs/wireframes/visual-design/`. The page a person opens doesn't follow it
yet, and the gap costs them in four ways.

**They can't find what waits on them.** The list is one flat run of
sessions, newest first. A session whose turn it is to hear from the person
gets a bold word and nothing else, wherever it falls. With a few dozen
sessions the person scrolls and reads every row to learn whether anything
needs them.

**They can't see who dispatched whom.** A coordinating session starts
workers, and a worker can start its own. The flat list shows each as a peer
of every other, so the person can't tell which workers belong to which
piece of work, or what a stalled session is holding up.

**A session's state depends on reading a word.** Working, Your turn, Not
running and Unknown are plain text of one weight and colour. No shape
catches the eye.

**The page says "task" and has nowhere to rest.** bunki shows sessions; the
page calls them tasks. With nothing selected the middle of the window is
one sentence, and once a session is selected there is no way back to an
overview.

Alongside these, the page has no identity: system fonts, the browser's
default colours, and no check that text stays readable once colours arrive.

## Goals

- A person sees first, apart from everything else, the sessions that wait
  on them.
- A person sees each session under the one that dispatched it, and can
  switch to a plain list and back.
- A person tells every state apart by shape and word, without relying on
  colour.
- The window looks like bunki in light and in dark, following the system
  setting, with the network off.
- The words say "session" throughout.
- A colour that falls under the design's contrast floors can't merge.
- bunki gains the ability to read dispatch lineage and nothing else: no new
  way to change anything.

## User Stories

- **Checking what needs them.** As a developer back from an hour away, with
  a coordinating session and eight workers running, I want the sessions
  whose turn it is to hear from me on top and apart from the rest, so that
  I answer them without reading every row. After answering one I press Esc
  and I'm back on the home view with the next one still on top.
- **Following work down its dispatches.** As a developer wondering why a
  delivery stalled, I want each worker drawn under the session that
  dispatched it, so that I find the session that isn't running and see what
  it holds up. A session that waits on me shows both on top and in its
  place in the tree.
- **Preferring the plain list.** As a developer running a handful of
  unrelated sessions, I want to switch the list to flat, newest first, and
  have bunki remember that, so that the tree doesn't get in my way.
- **Not relying on colour.** As a person with a colour vision deficiency,
  or reading from a washed-out projector, I want each state to have its own
  shape and its word, so that I tell working, your turn, not running,
  unknown and can't-take-messages apart in greyscale.
- **Using a keyboard or a screen reader.** As a person who doesn't use a
  pointer, I want to reach every row and control by keyboard, see where
  focus is, and hear each session's state, workspace and depth in the
  tree, so that the tree tells me what it shows everyone else.
- **Working offline in dark mode.** As a developer on a train with the
  system set to dark and no network, I want the window dark, in bunki's
  palette and typefaces, so that it reads the same as at my desk.
- **When lineage can't be read.** As a developer in a workspace whose
  record of dispatches is unreadable, I want the plain list and a line
  saying the tree can't be read, so that I never act on a tree from an
  earlier read.
- **Changing a colour.** As a contributor adjusting a colour, I want CI to
  fail my pull request when a text pair falls under the contrast the design
  requires, so that I pick a value that passes before it merges.

## Requirements

"The design" below means `docs/wireframes/visual-design/README.md` and
`index.html`. "The page" means what bunki-core serves from `ui/`. "The
rail" is the session list's column; "the main area" is the rest of the
window. Four more terms:

- **Newest first** orders sessions by the creation time niwa's session
  list gives, latest on top, as today's list does. A session with no
  creation time sorts last, and ties keep today's order.
- **Age** is the time since that creation time, in M PLUS 1 Code: `now`
  under a minute, then whole minutes (`9m`), whole hours (`3h`) under a
  day, and whole days (`2d`). A session with no creation time shows no
  age.
- **Today's** behaviour or words means what the page and bunki-core do on
  the commit this feature branches from, as their existing tests pin it.
- **bunki's own words** are the text bunki's source supplies. Session
  names, requests, workspace names and conversation text come from the
  person and their agents, and no rule here about wording applies to
  them.

### Look

- **R1. Colour tokens.** The page defines every colour token the design
  names, with the design's values, once for light and once for dark, and
  takes every colour it draws from those tokens. The page's stylesheets
  hold no colour value outside the token definitions.
- **R2. Light and dark.** The page shows the light tokens when the system
  setting is light or unset and the dark tokens when it is dark, and
  follows a change of the setting without a reload. The page offers no
  control of its own for this. The rail is dark indigo in both, as the
  design draws it.
- **R3. Type.** The page uses the design's three families in the places the
  design assigns them: Shippori Mincho B1 (600, 700) for the wordmark, the
  selected session's title and view headings; Zen Kaku Gothic New (400,
  500, 700) for the interface; M PLUS 1 Code (400, 500) for machine values
  such as ids, folders, commands and ages. The page defines the design's
  spacing steps (4, 8, 12, 16, 24, 32, 48 pixels) and radii (4, 8, 12
  pixels) as tokens and takes its spacing and corner radii from them. Type
  sizes follow the design's scale: body 14 on a 22 line, rail rows 13.5 on
  20, mark words 12.5 on 16, band headings 12 on 16, titles 22 on 30.
  Changed since by [PRD-window-rail](PRD-window-rail.md) (R22): the interface
  is set in the system's own typeface, Zen Kaku Gothic New is no longer
  bundled, Shippori Mincho B1 is on the wordmark alone, and the sizes are new.
- **R4. Bundled typefaces.** The typeface files ship inside the page that
  bunki-core embeds and are served from the page's own origin. The page
  makes no request to any other origin, for fonts or anything else. The
  bundled files cover Latin text and every character the page's own words
  use, the wordmark's 分岐 included. A character outside what's bundled,
  in a session's name or conversation, falls back to a system face.
- **R5. Typeface size and licences.** The typeface files add no more than
  1 MB in total to the built page. Each family's licence text is committed
  beside its files.
- **R6. Two regions.** The window has a top bar holding the wordmark, the
  rail on the left, and the main area. The main area shows one of three
  things: the home view, a session's conversation, or the new-session
  form.

### Marks

- **R7. A shape and its word.** Wherever a session's state shows (rail
  rows, band entries, the home view, the conversation's header), it shows
  as the design's shape for that state followed by its visible word:

  | State | Shape | Word |
  |-------|-------|------|
  | `working` | ring with a turning arc | Working |
  | `your_turn` | filled diamond | Your turn |
  | `not_running` | hollow circle | Not running |
  | `unknown` | dotted circle | Unknown |
  | a session niwa refused a message to | dashed circle with a slash | the reason's word bunki uses today: Instance gone, Session gone, Record gone, Unknown to niwa, or Can't take messages |

  As today, the refused state replaces the session's mark wherever the mark
  shows.
- **R8. Shape alone is enough.** The five shapes differ from one another
  with colour removed. Each shape is hidden from assistive technology and
  its word is not, so a screen reader reads the word once.
- **R9. Reduced motion.** When the system asks for reduced motion, the
  Working arc is drawn and doesn't turn. It is not removed, so Working
  still differs in shape from Not running.
- **R10. Gold means waiting on you.** The design's gold tokens colour only
  the Your turn mark, the band of R13 while it holds at least one session,
  and the edge of a permission request once that separate work lands.
  Nothing else on the page is gold: not the wordmark, not the person's own
  messages.
- **R11. Red is for refusals and errors.** The design's danger tokens
  colour error and refusal messages only, never a session's mark.

### Words

- **R12. Session, not task.** None of bunki's own words that a person can
  read on the page, or hear from a screen reader, says "task" or "tasks":
  headings, buttons,
  labels, placeholders, empty and loading lines, accessible names, and the
  sentences bunki-core sends for the page to show (refusal reasons, errors,
  name rules). Where the design gives wording ("New session", "The session
  is working", "Select a session to read its conversation"), the page uses
  it; elsewhere today's sentence stays with "session" in place of "task".
  Mark words don't change. Names a person doesn't read on the page (web
  addresses under `/api/`, schema names, field names, file names) aren't
  covered.

### The rail

- **R13. The band.** The rail's list opens with a band headed "Waiting on
  you" and a count. It holds, flat and newest first, every session that
  shows the Your turn mark and has no parent among the listed sessions,
  from every workspace bunki lists. A session niwa refused a message to
  shows its refused state in place of its mark (R7), so it never enters
  the band. An entry shows the mark with its word, the session's name, its
  workspace's name and its age. Selecting an entry selects the session.
  With nothing waiting, the band shows the line "Nothing is waiting on
  you." and no gold.
- **R14. In the band and in place.** A session in the band also shows in
  its place in the tree or the flat list below. A session at its turn that
  has a listed parent shows only in its place, with the Your turn mark.
- **R15. The tree.** Below the band, under the heading "Sessions", the rail
  groups sessions by workspace, each group under the workspace's name.
  Within a group every session shows under its parent, indented one level
  per generation and joined to it by the design's branch lines, to any
  depth. Sessions with no listed parent sit at the group's top level.
  Siblings, and top-level sessions, are ordered newest first. A row shows
  the mark with its word, the session's name and its age.
- **R16. Who is a parent.** A session's parent is the session niwa's
  lineage record for that workspace names as its parent session, matched to
  the listed sessions by session id, whatever source niwa gives for the
  link. When several lineage entries name the same session, the one with
  the latest `written_at` counts, and of two written at the same time the
  one niwa lists first. A session whose parent isn't listed, or which has
  no entry, or whose entry can't be read, sits at the top level; no row is
  drawn for a session bunki doesn't list. Every session on a loop of
  recorded parents, a session naming itself included, sits at the top
  level. Every listed session shows exactly once below the band, whatever
  the lineage record holds.
- **R16a. The tree read aloud.** Assistive technology can read the
  structure the tree draws: each workspace group carries its workspace's
  name, and each row exposes how many levels deep it sits.
- **R17. Tree or flat.** A two-part control labelled "Tree" and "Flat" sits
  above the band. Flat lists every session of every workspace in one run,
  newest first, each row also showing its workspace's name, with no
  grouping and no branch lines. The band shows in both. A first launch
  opens on Tree. bunki remembers the choice across launches, for that copy
  of the app on that machine; if what it remembered is missing, unreadable
  or neither of the two choices, it opens on Tree.
- **R18. Lineage that can't be read.** When bunki can't read a workspace's
  lineage (niwa fails, doesn't answer within 10 seconds, answers something
  bunki can't parse, or is a niwa with no lineage command), that
  workspace's sessions show flat, newest first, under its heading, with
  the line "The session tree can't be read for this workspace." Each of
  its sessions shows once below the band, at the top level. Other
  workspaces keep their trees. bunki never draws a parent link from an earlier read after a
  later read of that workspace failed. In that workspace every session at
  its turn counts as having no parent, so it shows in the band. A workspace
  with no lineage record at all is not a failure: its sessions sit at the
  top level with no line.
- **R19. Fresh lineage.** A session newly listed by niwa with a lineage
  entry shows under its parent within 10 seconds of both being readable.
- **R20. The list never waits on lineage.** A lineage read that is slow or
  failing doesn't keep the sessions from being listed. The limits the
  promptness test holds today (a started session within 5 seconds, a mark
  change within 10) still hold with lineage being read from four
  workspaces of 200 entries each.
- **R21. Selection.** The selected session's row is marked as the design
  draws it, in the band and in its place both. When the selected session
  leaves the list, the main area keeps showing it with today's line for a
  session no longer listed (with R12 applied) until the person goes
  elsewhere. Problems reading a workspace's sessions, held messages for
  sessions no longer listed, and the Refresh control keep today's
  behaviour and words (with R12 applied).

### Home and the new-session form

- **R22. The home view.** With no session selected and the new-session form
  closed, the main area shows the home view, and bunki opens on it. It
  holds: the line "N working · M waiting on you", where N is the number of
  listed sessions showing the Working mark and M is the band's count;
  under the heading "Waiting on you", the same sessions as the band, each
  with its mark and word, name, workspace name and age, each selecting its
  session; when there are none, the line "Nothing in this workspace is
  waiting on you on this computer.", or "Nothing on this computer is waiting
  on you." on a page with no window workspace; and a "New session" button with
  the line "or pick a session on the left to read its conversation". With no
  sessions listed at all it says "No sessions yet." in place of the counts.
  On the home view only the Your turn marks are gold.
- **R23. Three ways home.** Pressing Esc, clicking the selected session's
  row again, or clicking the wordmark clears the selection and shows the
  home view. While focus is in an `input`, a `textarea` or a `select`, Esc
  is left to that control and doesn't clear the selection. Going home
  keeps unsent text in the message box, as selecting another session
  does.
- **R24. The wordmark.** The wordmark reads "分岐 bunki" in the top bar. It
  is a button, reachable and operable by keyboard, with the accessible name
  "bunki, home".
- **R25. The new-session form.** A "New session" button at the top of the
  rail, and the one on the home view, open the new-session form in the main
  area. The form keeps today's fields, their order, their rules and what
  starting does, the making of a workspace included; it gains the design's
  look and R12's words. Starting a session closes the form and selects the
  new session as today. Esc outside a field, or the wordmark, closes the
  form and shows the home view.
- **R26. Keyboard and focus.** Every control this feature adds (band
  entries, rows, the Tree and Flat control, the wordmark, the New session
  buttons) is reachable by Tab and operable by Enter and by Space. When
  focused by keyboard it shows an outline at least 2 pixels wide, in a
  colour token that R31's pair list holds at 3:1 against the surface
  behind it, on the rail and in the main area both.

### What bunki runs

- **R27. One more read-only command.** bunki-core reads lineage by running
  `niwa lineage list --json`, with exactly those words, from the folder of
  each workspace whose sessions it lists. It runs no other new command and
  no other form of this one.
- **R28. The guards know it.** `readonlycheck` and the strace check accept
  that one shape and still refuse every other, `niwa lineage show` and
  `niwa lineage list` without `--json` among them; each check's self-test
  plants such a violation and fails on it. The scripted session the
  end-to-end test and the sentinel share reads lineage, and the sentinel
  still finds no file changed under the home, the harness home or the
  workspace.
- **R29. The same niwa minimum.** bunki's minimum niwa version doesn't
  change. With a niwa that has no lineage command, R18 applies to every
  workspace.

### The contrast check

- **R30. A check over the page's tokens.** A check that runs in CI on every
  pull request reads the token values from the page's own source, not from
  a copy, and computes the WCAG contrast ratio of every listed pair in
  light and in dark. It fails when a text pair is under 4.5:1 or a mark
  pair is under 3:1, naming the pair, the mode and the ratio.
- **R31. The pair list.** A committed list names each pair and whether it
  is text or a mark. It holds at least the pairs the design lists, plus
  every rail mark colour on the selected-row colour and the focus outline
  on each surface it shows on. The check fails when the page defines a
  colour token that is in no pair and not on a committed list of
  decorative tokens (branch lines, hairlines, washes), so a new colour
  can't skip the check.
- **R32. The check checks itself.** The check has a self-test that plants a
  failing text pair and a failing mark pair and fails unless both are
  caught.

### Staying in step

- **R33. Documents and commands.** The repository's `CLAUDE.md` names the
  new command and the new count of allowed shapes, and its build commands
  match the CI steps, the contrast check included. The install guides and
  the README say "session" where they quote the page.
- **R34. The other tests follow.** The page's tests, the end-to-end test,
  the installed-app test and the fixtures they share pass against the new
  words and the new list, with a lineage answer in the fixtures.

## Acceptance Criteria

Look:

- [ ] AC1 (R1). The page's source defines each token name in the design's
  light and dark token blocks with the design's value; a comparison of the
  two sets, run in the page's tests, finds no missing name and no
  differing value.
- [ ] AC2 (R1). A search of the page's stylesheets for hex, `rgb(`, `hsl(`
  and named colours outside the token definitions finds none; the page's
  lint fails when one is added.
- [ ] AC3 (R2). With the system setting dark, the page's canvas colour
  computes to the dark `--canvas` value; with it light, to the light
  value; switching the emulated setting changes it without a reload. The
  rail's background computes to the mode's `--rail` value in both.
- [ ] AC4 (R3, R4). In the packaged app with the network off, the computed
  font of the wordmark resolves to Shippori Mincho B1, of a rail row's
  name to Zen Kaku Gothic New, and of a row's age to M PLUS 1 Code, and
  `document.fonts.check` is true for each at the weights R3 lists. (Since
  PRD-window-rail, the row's name is in the system's typeface.)
- [ ] AC5 (R4). Loading the page and opening a session, the home view and
  the new-session form, the browser records no request to an origin other
  than bunki-core's.
- [ ] AC6 (R5). The typeface files in the built page total 1 MB or less,
  checked by the page's build or tests; a licence file sits beside each
  family's files.
- [ ] AC7 (R6). The window shows the top bar with the wordmark, the rail
  and one main area; at no time are the conversation and the new-session
  form shown together.

Marks:

- [ ] AC8 (R7). For a list holding one session in each of the five states,
  each rail row shows the state's shape followed by the word in R7's
  table; the same holds in the conversation's header for each when
  selected.
- [ ] AC9 (R8). The five shapes are five different drawings: a test
  compares their geometry with colour stripped and finds no two alike.
  Each shape carries `aria-hidden`, and each row's accessible text holds
  the state's word exactly once.
- [ ] AC10 (R9). With reduced motion emulated, the Working mark's arc is
  present in the rendered mark and has no running animation; without it,
  the arc animates.
- [ ] AC11 (R10, R11). In the page's stylesheets, the gold tokens are used
  only by the rules for the Your turn mark, the band and the
  permission-request edge, and the danger tokens only by error and refusal
  rules; a lint or test fails on any other use. The wordmark's colour is
  not a gold token.

Words:

- [ ] AC12 (R12). A test renders every view (home with and without
  sessions, the list loading, empty and filled, a conversation in each
  status, the message box in each state, the new-session form and its
  workspace-making states, each error line) from fixtures whose session
  names, requests and conversation text hold no "task", and finds no
  "task" in visible text or accessible names, in any letter case.
- [ ] AC13 (R12). A test over bunki-core's sentences that reach the page
  (refusal reasons, the unreadable-answer sentence, the name rule, error
  bodies the page shows) finds no "task".
- [ ] AC14 (R12). The page shows "New session", "The session is working"
  and "Select a session to read its conversation" where it showed "New
  task", "The task is working" and "Select a task to read its
  conversation.".

The rail:

- [ ] AC15 (R13). With three sessions at their turn and no parent, in two
  workspaces, the band shows the heading "Waiting on you", the count 3 and
  the three entries newest first, each with the Your turn mark and word,
  name, workspace name and age; clicking one selects that session.
- [ ] AC16 (R13). With no session at its turn, the band shows "Nothing is
  waiting on you." and no element in it computes to a gold token.
- [ ] AC17 (R14). A session at its turn with no parent appears twice in the
  rail, once in the band and once below. A session at its turn whose
  parent is listed appears once, below, with the Your turn mark, and not
  in the band.
- [ ] AC18 (R15, R16). Given a workspace with a session A, a session B
  whose lineage names A as parent, and a session C whose lineage names B,
  the tree shows B one level under A and C one level under B, joined by
  branch lines, under the workspace's name.
- [ ] AC19 (R15). Two workspaces' sessions show in two groups, each under
  its workspace's name; siblings show newest first.
- [ ] AC20 (R16). A session whose lineage names a parent that isn't listed
  shows at the top level, and no row is drawn for the missing parent. A
  session with no lineage entry shows at the top level.
- [ ] AC21 (R16). Given lineage in which A names B as parent and B names
  A, both show at the top level, each once, and the list still answers
  within its usual time. The same holds for a loop of three (A names B, B
  names C, C names A) and for a session naming itself. A chain 50 sessions
  deep draws 50 levels. Given two entries for one session naming different
  parents, the session shows under the parent of the entry with the later
  `written_at`.
- [ ] AC22 (R16). For any lineage answer in the fixtures, the number of
  rows below the band equals the number of listed sessions.
- [ ] AC23 (R17). The control shows "Tree" and "Flat". Choosing Flat shows
  every session in one run, newest first, each with its workspace's name,
  with no group headings and no branch lines, and the band unchanged.
  Choosing Tree restores the groups.
- [ ] AC24 (R17). After choosing Flat and reloading the page, the rail
  shows Flat. With the remembered value removed, made unreadable, or set
  to a value that is neither choice, it shows Tree.
- [ ] AC25 (R18). With a fake niwa whose `lineage list` exits 1 in one of
  two workspaces, that workspace's group shows its sessions flat with the
  line "The session tree can't be read for this workspace.", and the other
  workspace shows its tree.
- [ ] AC26 (R18). The same result shows when the fake niwa's `lineage
  list` prints something that isn't a lineage document, prints a document
  with another schema name, exits 2 as a niwa without the command does, or
  doesn't answer within 10 seconds.
- [ ] AC27 (R18). After a read that drew B under A, the next read of that
  workspace fails: on the page's next refresh B is no longer drawn under
  A, and the line shows. When a later read succeeds the tree returns.
- [ ] AC28 (R18). With a workspace's lineage unreadable, a session at its
  turn that an earlier read placed under a parent shows in the band.
- [ ] AC29 (R18). A workspace for which `lineage list` answers with no
  entries shows its sessions at the top level and no line.
- [ ] AC30 (R19). In the promptness test, a session that appears in the
  fake niwa's session list and lineage shows under its parent within 10
  seconds.
- [ ] AC31 (R20). With a fake niwa whose `lineage list` never answers, the
  page lists the sessions within 5 seconds of opening. The promptness
  test's existing limits pass with four workspaces of 200 lineage entries
  each.
- [ ] AC32 (R21). The selected session's band entry and its row both carry
  the selected look; a workspace whose sessions can't be read still shows
  its problem line; the Refresh control still refreshes.

Home and the new-session form:

- [ ] AC33 (R22). On opening, no session is selected and the main area
  shows the home view with its counts line, the "Waiting on you" heading,
  one entry per band session and the "New session" button with its line.
  Clicking an entry selects the session.
- [ ] AC34 (R22). With sessions listed and none at its turn, the home view
  shows "Nothing in this workspace is waiting on you on this computer."; with
  no sessions listed, it shows "No sessions yet.".
- [ ] AC35 (R23). With a session selected, each of pressing Esc, clicking
  the selected row and clicking the wordmark shows the home view with no
  row selected. Pressing Esc with focus in the message box leaves the
  session selected, and pressing it with focus in a field or the workspace
  `select` of the new-session form leaves the form open.
- [ ] AC35a (R23). With text typed and not sent in a session's message
  box, going home and selecting that session again shows that text in the
  box, as selecting another session and coming back does.
- [ ] AC36 (R24). The wordmark's text is "分岐 bunki"; it is a button with
  the accessible name "bunki, home", focusable by Tab and activated by
  Enter.
- [ ] AC37 (R25). The rail's "New session" button and the home view's each
  open the form in the main area. The form shows Workspace, Name, Run as
  and Request in that order. Every assertion the page's existing tests
  make about the form (its fields, each validation message, what a start
  sends, each state of making a workspace and retrying a repository) still
  holds, with "session" for "task" in the expected words. Starting closes
  the form and selects the new session; Esc outside a field closes it and
  shows the home view.
- [ ] AC38 (R26). Tabbing from the top of the page reaches the wordmark,
  the New session button, the Tree and Flat control, each band entry and
  each row, then the main area's controls; Enter on a row selects it and
  so does Space. Each of those controls, and the home view's entries and
  button, has a computed outline at least 2 pixels wide when focused by
  keyboard, in a token the pair list holds.

Edges and details, across the groups above:

- [ ] AC50 (R3). The page's source defines the seven spacing tokens and
  three radius tokens with R3's values, and its lint fails on a margin,
  padding, gap or border-radius length that isn't a token, zero, or on a
  committed list of exceptions. The computed font size and line height of
  body text, a rail row's name, a mark's word, a band heading and the
  selected session's title match R3's five pairs.
- [ ] AC51 (R4). A session named with a character outside the bundled
  files (for example 猫) shows that name, readable, with the rest of the
  row unchanged.
- [ ] AC52 (R7). A session refused with each of `instance-gone`,
  `job-entry-gone`, `transcript-gone` and `unknown-target` shows the
  dashed circle with a slash and the words Instance gone, Session gone,
  Record gone and Unknown to niwa; one refused with a reason bunki has no
  word for shows Can't take messages.
- [ ] AC53 (R13). A parentless session whose mark is `your_turn` and which
  niwa refused a message to shows its refused state in its row and is not
  in the band or the band's count.
- [ ] AC54 (R16). Given lineage entries whose parent links carry the
  sources `observed`, `handed`, `keyed` and `unverified`, each child shows
  under its parent.
- [ ] AC55 (R16a). In the accessibility tree, each workspace group has its
  workspace's name as its accessible name, and a row one level and two
  levels under a top-level session exposes levels 2 and 3.
- [ ] AC56 (R21). When the selected session is no longer in the list after
  a refresh, the main area still shows it with the line "This session is
  no longer listed." and no row is marked selected.
- [ ] AC57 (R22). With two sessions working, two parentless sessions at
  their turn and one session at its turn under a listed parent, the home
  view's line reads "2 working · 2 waiting on you" and the band's count
  is 2.
- [ ] AC58 (R29, R18). With a fake niwa whose `lineage list` exits 2 for
  every workspace, each of two workspaces shows its sessions flat with the
  line, the Tree and Flat control still switches, and starting a session
  and sending a message work as before.
- [ ] AC59 (Requirements' terms). Sessions created 30 seconds, 9 minutes,
  3 hours and 2 days ago show the ages `now`, `9m`, `3h` and `2d`; one
  with no creation time shows none and sorts last.
- [ ] AC60 (R10). With a populated band, the only elements on the page
  whose colour, background or border computes to a gold token are Your
  turn marks and the band's heading and count.

What bunki runs:

- [ ] AC39 (R27, R28). The end-to-end test under strace passes with
  `lineage list --json` on its allow-list, records that the run used it
  from a workspace's folder, and fails a run that uses `lineage show` or
  `lineage list` without `--json`; `TestStraceAllowList` covers both
  rejected forms.
- [ ] AC40 (R28). `readonlycheck` passes on the source; its self-test
  plants a `niwa lineage show` call and a `lineage list` call without
  `--json` and fails on each.
- [ ] AC41 (R28). The sentinel passes on the built binary after the
  scripted session, which includes a lineage read.
- [ ] AC42 (R29). The minimum niwa version in `toolkit.ts` and the install
  guides is unchanged by this feature.

The contrast check:

- [ ] AC43 (R30). The check runs in the CI job that tests the page and in
  the page's documented commands. Changing one text token in the page's
  source so a pair falls to 4.4:1 fails it with a message naming the pair,
  the mode and the ratio; changing a mark token so a pair falls to 2.9:1
  does the same.
- [ ] AC44 (R30). The check takes its values from the same source file the
  page's stylesheet is built from: changing a value there, and nowhere
  else, changes what the check computes.
- [ ] AC45 (R31). The pair list holds every pair in the design's contrast
  table, each rail mark colour on the selected-row colour, and the focus
  outline on the rail and on the main surfaces. Adding a colour token to
  the page that is in no pair and not on the decorative list fails the
  check.
- [ ] AC46 (R32). The check's self-test fails when either planted pair is
  not reported, and CI runs it.

Staying in step:

- [ ] AC47 (R33). `CLAUDE.md` lists `lineage list --json` among the shapes
  bunki-core may run and gives the count as seven; each command it lists
  for the page and the core appears as a CI step and the reverse.
- [ ] AC48 (R33). A search of `README.md` and `docs/install/` for "task"
  finds no sentence that quotes or describes the page's words.
- [ ] AC49 (R34). `npm test` in `ui/`, `go test -race ./...`, the
  end-to-end test, the sentinel and the installed-app test pass.

## Out of Scope

- **Role tags** on coordinating sessions. Nothing bunki reads today says
  what role a session has.
- **A "Waiting on its manager" mark.** A worker at its turn reads "Your
  turn". The design proposes the split and it isn't decided.
- **The permission request's behaviour and its mark.** It is being built
  separately on the same page. This feature leaves its behaviour alone,
  keeps its own changes to the page's styling, words and list so the two
  merge cleanly, and reserves gold for its edge and the band for its
  entries.
- **The workflow step line and per-coordinator counts** on the home view,
  and the last line of a session's closing message there. They need data
  the session list doesn't carry.
- **The design's command line and live line** in the top bar, and its
  workspace chooser.
- **Folding sessions that aren't running** into one counted line. Every
  listed session keeps a row.
- **The design's display names** (a session's name with its id and role
  prefix dropped), the path above a session's title, the panel of sessions
  below, and any change to how a conversation's items are drawn beyond
  colour and type.
- **The desktop app's own two pages** (the tool check and the stopped
  page). They keep their look.
- **A light or dark control** on the page.
- **Packaging, install routes and cutting a release.**
- **Any change to what bunki can do to a session.** Starting, messaging,
  holding a message and making a workspace keep their behaviour.
- **Renaming** the page's web addresses, schema names or fields from
  "task".

## Known Limitations

- **A worker's turn is gold.** Without the "Waiting on its manager" split,
  a worker at its turn carries the same gold Your turn mark as a session
  that waits on the person, though only parentless sessions enter the
  band. Gold in the tree therefore means "at its turn", which is looser
  than the design intends.
- **A failed lineage read fills the band.** While a workspace's lineage
  can't be read, bunki can't tell workers from top-level sessions there,
  so every session at its turn in that workspace shows in the band.
- **Most recorded parents aren't listed.** niwa keeps lineage after a
  session's instance is gone, so many sessions name a parent bunki doesn't
  list. They sit at the top level, and a top-level session at its turn
  enters the band even though a session, not the person, started it.
- **With an older niwa the tree never shows.** bunki's niwa minimum is
  older than the lineage command. On such a niwa every workspace shows the
  line of R18 until niwa is updated.
- **Names in other scripts fall back.** The bundled typefaces cover Latin
  and the page's own words. A session name in Japanese beyond the wordmark
  draws in a system face.
- **The remembered choice is per machine and per app copy.** It lives with
  the page's own stored settings, not in bunki-core's data folder.

## Decisions and Trade-offs

- **The tree shows every workspace at once, grouped by workspace.** The
  design draws one workspace at a time behind a chooser; the lineage read
  is per workspace either way. Grouping was chosen because today's list
  already spans every workspace, a chooser would hide sessions that wait
  on the person's attention elsewhere, and lineage never crosses a
  workspace, so a group per workspace is the natural unit, including for
  failure (R18 degrades one group, not the list). The chooser can come
  later without undoing this.
- **The band spans every workspace and holds only parentless sessions.**
  What waits on the person doesn't depend on which workspace they're
  looking at. Holding only parentless sessions keeps a coordinating
  session's workers, whose turn their coordinator answers, out of the
  person's queue; the alternative, every session at its turn, would bury
  the person's own sessions under workers.
- **The home view lists what waits on the person, counts, and a way to
  start a session, and nothing else.** With the step line, per-coordinator
  counts and closing lines out, the design's other home content has no
  data behind it. A thinner home view that is true was chosen over
  placeholders.
- **The tree-or-flat choice is remembered across launches.** A person who
  prefers the plain list would otherwise switch at every launch.
  Remembering it in the page's own stored settings keeps bunki-core's data
  folder to what it holds today. Not remembering was the alternative and
  was rejected as a daily annoyance for a small saving.
- **Every row shows the mark's word.** The design's tree rows draw the
  shape alone and leave the word to headers. This feature's framing settled
  that each mark is a shape with its word, and the word is what makes a
  state readable to someone meeting a shape for the first time, so the
  word stays visible in every row.
- **The flat list stays newest first.** The design groups its flat view by
  state. Newest first is today's order and what the plain-list story describes for a
  person who prefers the plain list; the band already lifts what waits on
  the person.
- **Gold is held to waiting on you, with no brand exception.** The design
  draws the wordmark's characters and the person's own message edge in
  gold while saying gold means one thing. The rule won: the wordmark and
  own messages take other tokens.
- **Under reduced motion the Working arc holds still.** The design's text
  says so and its stylesheet hides the arc instead. Hiding it would leave
  a ring too close to Not running's circle, so the text is followed.
- **Any recorded parent link counts, whatever its source.** niwa records
  how it learned each link. Counting only links it observed directly would
  drop most of the tree on a working machine. bunki shows niwa's record as
  stored and doesn't second-guess it.
- **A missing parent leaves the child at the top level.** Drawing a
  stand-in row for a session bunki doesn't list was the alternative; it
  would put rows in the list that can't be selected or read.
- **Lineage failure is per workspace.** One unreadable workspace doesn't
  cost the others their trees. "No stale tree" is kept as a rule about
  each workspace's own reads.
- **The new-session form opens in the main area.** Today it sits open in
  the list's column, which would push the band off the top of the rail.
  The design gives the rail a New session button; the form keeps its
  fields and behaviour and moves.
- **The niwa minimum stays.** Raising it for a view would lock out people
  whose niwa runs everything else bunki does. They get the flat list and
  the line.
- **Typefaces are capped at 1 MB, covering Latin and the page's own
  words.** Shipping the families whole, with full Japanese coverage, would
  add tens of megabytes to every package for names few sessions have. How
  the files are produced and bundled is the design's to settle.
- **Wire names keep "task".** They aren't words a person reads, and
  renaming them would touch every fixture and guard for no visible gain.
