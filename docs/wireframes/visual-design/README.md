# Wireframes: bunki's visual design

This folder holds bunki's visual design: its colours, type, status marks and
main screens. It's what the page and the desktop window should look like.
Whoever styles bunki's page, or adds a screen to it, starts here.

Open `index.html` in a browser. It's one self-contained page with inline CSS
and SVG. The only thing it fetches is two fonts from Google Fonts; offline
it falls back to system faces and everything else still draws. The packaged
app must bundle the fonts rather than fetch them, since bunki-core's page
makes no outside requests.

The screens are drawn from bunki-core running on a working machine on
2026-12-13: many sessions, with their real marks, dispatch
lineage, workflow steps and the shape of their conversations. Session names
and message text are stand-ins for the real ones.

## What it decides

**Sessions, not tasks.** Every word on screen says session: "New session",
"The session is working", "Select a session to read its conversation". Most
sessions have a role. A coordinator carries a mono tag, `DIR` or `MGR`;
workers carry none, since most sessions are workers.

**The identity.** bunki means branching, and dispatch makes that literal: a
director dispatches managers, a manager dispatches workers, and a worker
can dispatch its own. The rail draws the dispatch lineage as a tree with
branch lines from parent to child. The palette is indigo cloth with kerria
gold. Gold means "waiting on you" and nothing else: the count in the top
bar, the band at the top of the rail, the permission card's top edge.

**Density.** Between a trading terminal and a chat app, much nearer the
chat app. Two regions are open by default, the rail and the conversation;
context opens on the right only when asked. Each session in the tree is one
line: mark, name, tag, the state's word. The terminal shows up in four places only: a
`GO` command line, a short live line in the top bar, the mono role tags,
and machine values (addresses, workflow ids, commands) in mono,
exactly as niwa and koto report them.

**Marks.** Each has its own shape and is always followed by its word, so
none depends on colour. Gold means the session is waiting on you, and nothing
else; the one triangle is a fault.

| Mark | Shape | Comes from |
|------|-------|------------|
| Working | ring with a turning arc, still under reduced motion | `working` |
| Replied | blue speech bubble | `your_turn` |
| Waiting on you | filled gold diamond with an exclamation mark | `waiting`, or a need the session raised |
| Will resume | ring with a clock hand | an armed wait on something other than the person |
| Stuck | triangle in the danger colour | stopped with nothing that will wake it |
| Not running | hollow circle | `not_running` |
| Can't tell | dotted circle | `unknown`, a lost connection, or a send niwa refused for a reason that doesn't say the session is gone |
| Session gone | dashed circle with a slash | `gone`, or a send niwa refused because a part of the session is gone |

A red square is kept for refusals and errors, never for a session's mark. The
screens on the page still draw a hollow diamond where a session's manager owes
the next message, which is proposed and not built, and an age at the end of
a list row, where the built row has the state's word.

**Type.** The computer's own typeface for every word a person reads, Shippori
Mincho B1 for the wordmark alone, and M PLUS 1 Code for machine values. The
two bundled faces are open-licensed. The scale is on the page, as are spacing
(4, 8, 12, 16, 24, 32, 48) and radius (4, 8, 12, and 5, 7 and 9 for the list's
Tree and Flat and New session). No text in the window is
smaller than 12 pixels.

**Answers.** Every button and row changes its fill under the pointer and again
while it's pressed, and nothing else about it changes, but for controls with a
rule of their own, such as the three dots in a conversation's header and Tree and
Flat in the list. The dots, drawn in grey to stay behind the session's name, turn
to the text's ink too. Of Tree and Flat, the one that isn't chosen keeps its fill
under the pointer, and its word turns to the full ink. Each surface has its own
pair of fills (`--main-hover` and `--main-press`, `--rail-hover` and
`--rail-press`), and so do each filled button and the rail's selected row
(`--rail-selected-hover` and `--rail-selected-press`), which still reads as
selected then. The list's own entries, Tree or Flat and the pane's tab, where one is
chosen, turn a little further in dark while pressed (`--rail-current-press`). In dark
the red of Stuck is a little lighter on the selected row's two fills
(`--rail-danger-lit`), or it would be too faint to read. A link in running text takes no fill: its underline thickens
under the pointer, and it turns to the text's ink while it's pressed.

**Colour tokens.** Light and dark, each about fifty named tokens with hex
values, listed at the bottom of `index.html` in the `T` object and as CSS
custom properties at its top. The page computes every pair's contrast in
the browser and shows the table: text pairs need 4.5:1 (WCAG AA), marks
3:1, and all pass.

## The screens

| Screen | Section of `index.html` |
|--------|-------------------------|
| A manager mid-run, tree view, light | "The window · tree" |
| Home, with no session selected | "The window · nothing selected" |
| A worker asks permission, flat view, dark | "The window · flat, dark" |
| The permission card: open, allowed, denied, handed back | "The permission card" |
| The new-session form, light and dark | "Starting one" |
| Lost connection, can't take messages, step unreadable, send refused, held message, old niwa | "When things go wrong" |

With no session selected the middle of the window shows the home view: what
waits on the person first, where a permission request can be answered in
place, then each running manager with its workflow step and the marks of the
sessions under it. Esc or clicking the wordmark clears the selection and
returns there, and bunki opens on it. Clicking the selected row again
leaves its session open.

## What the design assumes that bunki doesn't have yet

- **Code that reads lineage.** niwa already gives each session's parent:
  `niwa lineage list --json` (`niwa.lineage.list/v1`) lists every dispatch
  in a workspace with its worker session id and parent session id, and
  entries outlive the instance. bunki-core doesn't call it yet. The tree,
  the path above a session's title, a manager's roster and the home view's
  per-manager counts come from joining it to `niwa sessions --json` by
  session id, run from each workspace's folder since the read is per
  workspace. It's a new niwa command for bunki-core, so it joins the
  allow-list the strace check and `readonlycheck` hold. Where the read
  fails, the rail shows the flat list and says why.
- **Who owes the next message.** "Waiting on its manager" splits
  `your_turn`: a session with no parent is always the person's, so is any
  session bunki has sent a message to, and any other session's turn belongs
  to the session above it. bunki would have to remember which sessions it
  wrote to. It's proposed, not decided.
- **Roles.** `DIR` and `MGR` come from the coordinate record or the skill a
  session was started with; niwa's listing doesn't carry them.

## What stays the same

The step line follows the workflow step line's requirements once they
land: koto's id, state and time shown as they are, with no counts. The
permission card offers Allow once and Deny, stands for up to 45 minutes,
and then hands the request back to Claude Code with `claude attach <id>` and
a copy control. The failure states keep bunki's current wording, with
"task" made "session".
