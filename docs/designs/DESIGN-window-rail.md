---
schema: design/v1
status: Planned
problem: |
  bunki's page draws its frame, its session list and the questions waiting on
  the person as one fixed column beside one flat area. Nothing holds the shape
  of the window, the list shows questions among its rows, and the styles have
  no rule for how a control answers. Those parts are also being moved from
  timers to the window store, so the new look has to land in an order that
  never puts a new surface on a part still fed by timers.
decision: |
  One pure function works out the frame's shape from the window's width and a
  choice stored for each workspace: the list, a bar of icons in its place, or
  the list laid over the conversation. One derived set of sessions waiting on
  the person feeds the rows, the count and the badges, and the questions
  themselves move from the list to a screen the count opens. One guard drops
  presses on what moved or arrived. The desktop app keeps each window's size and
  place in the record it already writes. Type and pointer answers change first,
  the panel once the list draws from the window store, and the raised sheet once
  the conversation does.
rationale: |
  Questions leaving the list is what keeps rows to one line and still, and a
  count needs a screen to open in any case. A stylesheet alone can't fold a list
  whose width the person drags, and counting questions can't be checked against
  the rows. Keeping the new surfaces until each part draws from the store costs
  a flat main area for a few steps, and in return no step puts a new look on a
  part that is about to be rebuilt.
upstream: docs/prds/PRD-window-rail.md
decision_provenance: inline-resolved
---

# DESIGN: a window that reads at a glance

## Status

Planned

## Context and Problem Statement

`ui/src/App.tsx` lays the page out as a two-column grid: a rail of 12 to 18 rem
and a main area, under a 44-pixel top bar. What the main area shows follows from
three separate values (the selected session, whether the form is open, whether
the window has a workspace), so there's no one thing a menu item could set.

`ui/src/TaskList.tsx` draws, from the top: trouble notices, the questions
waiting (`Band.tsx`), then the sessions. Notices and questions arrive while the
person aims at a row, and each one moves every row under them. `needsBand` in
`ui/src/lineage.ts` counts open items, so a session with two questions counts
twice, and it puts sessions whose turn merely ended in the same place.

Type sizes run from 12/16 to 22/30 in `ui/src/tokens.css`, with a bundled
Japanese typeface for the interface. Four selectors have a hover rule and two a
pressed one. The rail is navy in both modes and the areas have no depth.

In the desktop app, `windows.json` keeps the open workspaces' roots and nothing
of size or place, and every window opens at 1200 by 800.

The window store (tsukumogami/bunki#300) is replacing the page's timers. Its
step 16 moves the list, the band and the home view to the store, and its step 17
the open conversation. Both edit the files named here.

## Decision Drivers

- No question, answer or notice may move a row (R6), and nothing that arrives or
  moves may take a press meant for what was there (R26).
- The count and the rows that say Waiting on you have to agree, and a failed read
  has to show in the count (R7, R9).
- A part gets a new surface only once it draws from the store, and the window
  looks finished between any two merges (R27).
- The permission and question cards aren't edited, and keep how they hold their
  place (`ui/src/cardPlace.tsx`).
- The list, the bar, the type sizes and the surfaces are laid down once, so the
  later pane and conversation work can use them.
- Every colour stays a token, every pair stays in `ui/contrast.json`, and
  `ui/test/tokens.test.ts` keeps the page equal to the design page.

## Considered Options

### Decision 1: What decides the frame's shape

Resolved inline.

The list is open, folded to the bar, or laid over the conversation. That depends
on the window's width, the list's width and the person's choice, and the choice has to survive a quit for each workspace.

#### Chosen: one pure function over the width and a stored choice

`ui/src/frame.ts` holds `frameOf(width, choice, over)`, which returns what the
left column shows and how wide it is. A side pane can join later as one more
argument, without a second layout. The page calls it when the window or the
choice changes. The choice (`folded`, `width`) is
kept in `localStorage` under the workspace's root. The app's bunki-core listens
on a fixed port, so the storage is there at the next start. Being over the
conversation is never stored, so a fold for lack of room isn't either.

#### Alternatives Considered

**CSS media queries**: the stylesheet folds the list at a width. Rejected
because the width depends on how wide the person dragged the list, and because
the page has to know the shape anyway, for focus, Escape and which search field
is there.

**State inside the list's component**: Rejected because the bar, Overview's
field and later the pane need the same answer.

### Decision 2: What is counted, and where the questions live

Resolved inline.

Today the questions sit above the rows and are counted one by one.

#### Chosen: one set of waiting sessions, and a screen for the questions

`ui/src/waiting.ts` works out from `needsBand` the set of sessions that wait on
the person. The rows' marks, the count, the bar's badge and the full list all
read that one set, so they can't disagree. The questions leave the list for a
Waiting screen in the main area, drawn as the home view draws them today.

#### Alternatives Considered

**Keep counting questions**: matches today's number. Rejected because it can't be
checked against the rows, and one session asking twice looks like two sessions.

**Keep the band in the list at a fixed height, scrolling inside**: rows would
stay put. Rejected because it takes the room of six rows from every window, and
the folded list would need a second place for the questions anyway.

### Decision 3: How a stray press does nothing

Resolved inline.

`cardPlace.tsx` already keeps a permission card's buttons still and drops a press
for 700 milliseconds after they move. Rows, full-list entries, Overview's entries
and the list laid over the conversation need the same promise.

#### Chosen: one guard round the frame

`ui/src/settle.tsx` wraps the frame's parts, not the cards. After each redraw or
resize it compares where each guarded element is on the screen, less what the
person scrolled. One that moved or arrived at the pointer or the focus is
stamped, and a click or key press on it within 700 milliseconds is dropped. A
move of a whole area counts, and so does scrolling the page did itself.

The list laid over the conversation also hides things that then come back under
the pointer, a card's buttons among them, which have long stopped moving. So a
clear layer lies between that list and the main area. It takes the press that
puts the list away, and goes on taking presses for 700 milliseconds after the
list has gone, however it went. The card beside a row covers things too, and
does the same for every place it no longer covers.

#### Alternatives Considered

**Wrap every row and entry in `CardPlace`**: one mechanism. Rejected because it
also makes room above a card to keep its buttons clear, which would move rows,
and it belongs to the cards' work.

**No guard, since rows no longer move for a question**: Rejected because rows
still move when a session starts, stops or is removed, and the list still
arrives over the conversation.

### Decision 4: Where a window's size and place are kept

Resolved inline.

#### Chosen: an optional field in `windows.json`

The record stays at version 1 and gains `places`, one entry per workspace root.
Today's reader takes a record with a field it doesn't know, so an older bunki
still opens the same windows. A place that doesn't read is dropped alone.

#### Alternatives Considered

**Version 2 of the record**: Rejected because today's reader treats any other
version as empty, so going back a version would forget the open windows.

**A file of its own**: safe for older versions too. Rejected because it's a
second file to write whole and prune for the same windows at the same moments.

### Decision 5: The order the look changes in

Resolved inline.

#### Chosen: type and answers on today's surfaces, then one surface at a time

First the sizes, typeface, contrast, and hover and pressed looks change, with
the same areas in the same places. The panel's colours arrive with the folding
list, and the sheet's with the last step. Between them the main area stays flat
with a line at the panel's edge, as it is today.

#### Alternatives Considered

**All colours first**: Rejected because the raised sheet would be drawn round a
conversation still fed by timers, which breaks the rule that a new surface waits
for the store.

**One change with everything**: Rejected because it couldn't start until the
conversation draws from the store, and would be too much to review at once.

## Decision Outcome

The page gets one frame whose shape is worked out in one place, one set of
sessions that wait on the person, and one guard against stray presses. The
desktop app remembers each window's size and place in the record it already
keeps. The look changes in four moves: type and answers now, the count and full
list, the panel with its folding list and rows once those parts draw from the
store, and the sheet once the conversation does.

The pieces hold each other up. Questions leaving the list is what lets rows be
one line and stay still, and it's what the count needs, since the count then has
a screen to open. The frame's one function is what lets the buttons share a
spot, the bar's icons never fold anything, and a pane join later without
another layout. The price is a new screen between the count and an answer, one
press more than today when the list is open.

## Solution Architecture

### The frame

`Frame.tsx` lays out a 44-pixel title bar, and under it a left column, the main
area. The setup band moves to the top of the main area, so
the left column always starts right under the title bar.

| Part | Size |
|------|------|
| List | 304 wide, dragged from 240 to 400 |
| Icon bar | 80 wide |
| Main area | never under 400 while the list is open |
| Window | 480 by 320 at least, as today |

`frameOf` folds the list when the main area would be under 400, and brings it
back when there's room unless the person had folded it. An
8-pixel gutter at the window's right edge comes off first. In a 480-wide window
the main area is then 392 beside the bar, under 400 because nothing is left to
fold, and its text has 360 with 16 on each side. How a side
pane shares the width, and remembering whether it was open, come with the pane.

The button in the conversation's header that hides the pane and folds the list
together comes with the pane, since without one it would only repeat the fold
button. Nothing here changes the header for it.

The person's choice is `bunki.frame` in `localStorage`: `{v: 1, roots: {<root>:
{folded, width}}}`, for the 20 workspaces used last. A value that doesn't read
gives the default. A field this version doesn't know is skipped when reading and
kept when writing, so a later one, such as a pane's state, can join it without
losing the rest. The value is read again before each write and
only the window's own root is changed. Two windows on one workspace each keep
their shape while open, and the last to change it is what's remembered.

Unfolding without room lays the list over the main area, with a shadow, and
picking a session or menu item, pressing outside or Escape puts it away.

The fold button and the unfold button are 64 by 34, 8 from the window's left and
4 under the title bar, in every shape (R10). Focus goes from one to the other
when pressed. The guard keeps the second press of a double-click from undoing
the first. The list's edge has a 9-pixel grip, also moved with the arrow keys.

### Screens

A `Screen` value replaces the three separate ones: `conversation`, `overview`,
`waiting`, `workspaces` or `new`. Menu items, the bar's icons and the title bar
set it. The title bar has the wordmark (Overview), the workspace's name
(Workspaces, cut with an ellipsis where the window's own controls leave little
room) with a small down arrow after it, and Refresh and New window as icons,
each with its accessible name and hover text. Its colour and `desktop/src/shared/titlebar.ts`'s
follow the panel's.

- **Waiting** is the full list: a heading per top session, then its questions and
  permission requests in today's words, with today's card, hand-off notice and
  stop marks, then the sentences for reads that failed. While the first read is
  still going it draws what has been read, with a line that the rest is coming.
  Entries keep the order they had when the screen opened; new ones go to the end.
  An entry opens in place to show the whole ask, one at a time or several. That's
  `OpenAsk`, which is on `main`. It shows the ask and its possible answers and
  says how to answer in the session, and it moves to this screen as it is, with
  its tests. The entries below one move only when the person opens or closes it,
  and the guard covers the entries around it.

  Which asks are open is `useAskStates`, by koto's identity for each ask. Today
  the list and the home view each hold their own, so it's lost with the view.
  `App.tsx` holds one instead, above the screens, together with what
  `useShownTrees` remembers of the trees last drawn, and hands both to the
  Waiting screen. So an ask is still open after going to another screen and back.
  A change of workspace clears them. `useShownTrees` changes in one way: while a
  read is under way it gives every tree read so far and keeps the asks the person
  had open, where today it gives those asks alone. The Waiting screen reads the
  cards of what it draws during that time too, where the home view waits for the
  read to finish.

  Answering an ask in bunki isn't on `main`: that's tsukumogami/bunki#186. Until
  it is, a question is answered in its session, as today, and a permission
  request on its card. Whoever builds it puts it on the Waiting screen, keeps a
  half-typed answer in the ask's state in `App.tsx`, and clears it on a change of
  workspace. No step here waits for it.
- **Overview** lists every session once, children too, one entry each: mark,
  name, word and age. The groups, in this order, are Waiting on you, Needs a look
  (Stuck), Replied, In progress (Working and Will resume), Not running, and Can't
  tell or gone. What needs the person comes first and what's over comes last, so
  a long list is still read from the top. A group with nothing in it isn't drawn,
  and within one the order is the list's Flat order. The troubles and the
  notifications-off line follow the counts line, above the groups, where a long
  list can't push them out of sight.

  The first group is `Waiting.ids`, the set the count and the rows read. An entry
  there opens its session like any other. It shows no question and no answer,
  which stay on the Waiting screen and in the conversation. A Replied entry has a
  second line for the closing message, with its room kept from the first draw,
  so the line arriving moves nothing.

  An entry whose state changes goes to its new group at once. The guard covers
  the entries as it does rows, so one that moves or arrives at the pointer or the
  focus takes no press for 700 milliseconds, and focus stays on the entry that
  had it. While the connection is lost each entry reads Can't tell and keeps the
  group it had, so losing it doesn't move the whole page. `needsBand` gives no
  trees then, so the groups come from the last `Waiting.ids` and states before
  the loss, which `App.tsx` keeps for an Overview opened during it. A change of
  workspace clears those too, along with the asks' states. While the list is
  folded there's a search field over every session, and its matches are one flat
  run.
- **Workspaces** is today's chooser, and **new** today's form.

### The list and the bar

The list, from the top: the fold button and New session; Waiting on you with its
count, Overview, Workspaces; the search field; the Sessions heading with Tree and
Flat; the rows; and a foot for notices (connection lost, sources that can't be
read, held messages, notifications off). The foot is outside the rows'
scrolling area, takes at most 80 pixels and scrolls inside, so a
notice arriving moves no row. At 1200 by 800 that leaves room for 17 rows with
no notice and 15 with one. In a window under 480 high the list scrolls as a
whole under its first row, foot included, so every part can be reached.

The bar has six icons of 72 by 52 with 12-pixel words: New, Waiting, Chat,
Overview, Workspaces, Find, which scroll under the unfold button when the window
is too low for them. Icons only set the screen. Overview carries a mark while
the foot would have a notice.

Chat returns to the conversation last open. Its badge counts how often that
session has gone from Working to a stopped state since the person left it, as
the page saw it; a reload starts again from none. A change of workspace clears
both, so Chat never opens another workspace's conversation.

### Rows

`SessionRow.tsx` draws one 30-pixel line: mark, name, word. Children are indented
with branch lines. A folded branch keeps today's `+n` and its count of stuck
sessions. Rows keep today's order, which no question changes. One row is a Tab
stop; Up, Down, Home and End move, Enter opens, Left and Right fold and unfold a
branch. A card beside the row, after 500 milliseconds or on keyboard focus,
holds the full name, state, age, who started it, what it waits for, and its
workspace in Flat. Until step 5 brings the card, the row's hover text and
accessible description hold the same facts.

The card has nothing to press, and no press goes through it. Opened by the
keyboard, it can lie over a permission card's Allow once with the pointer
resting there, and that button hasn't moved, so `CardPlace` would let the press
through. So the card takes a press that lands on it and does nothing with it.
Any press of the pointer while the card is open closes it, and one that lands
elsewhere still does what it's for. Enter and Space on its row do the same. The
card also goes as soon as the pointer moves off the row or the focus leaves it,
which is how Up, Down, Home and End close it. Escape closes it and leaves the
focus on the row, in the order under Finding and keys. Any other key leaves it
open. Once closed it stays away until the pointer or the focus comes to a row
again.

The card can also uncover that button while it stays open. Rows are newest
first, so a session that starts elsewhere pushes the row down and its card with
it, and a card gets smaller when what it says does. So whenever the card goes,
moves or gets smaller, a clear layer stays for 700 milliseconds over every place
it no longer covers, and takes the presses there. The layer is there before the
change is drawn. The card is measured when the guard measures, after each redraw
and resize, and the layer is as large as the card was and lies under it.

Going down the rows quickly leaves several such places within 700 milliseconds.
Each has a layer and an end time of its own. The frame holds the layers, not the
list or the card, so they outlive a card that has gone and a list that's folded.

| Word | Shape | When |
|------|-------|------|
| Waiting on you | gold diamond with an exclamation mark | in the waiting set |
| Stuck | triangle | today's Unarmed |
| Replied | blue speech bubble | today's Your turn, outside the waiting set |
| Working | turning ring | as today |
| Will resume | ring with a hand | today's Waiting, but for the case under Can't tell, and a session whose wait is on a question counted for another |
| Not running | hollow circle | as today |
| Can't tell | dotted circle | today's Unknown, refusals that don't say why, and a session whose wait is on a question of its own that couldn't be read |
| Session gone | dashed circle with a slash | gone, and refusals saying a part of it is gone |

A wait names each question it's on by koto's identity for it. The needs answers
say which session each question counts for. One that counts for another session
gives Will resume. One that no needs answer holds is a question that couldn't be
read, so the state is Can't tell, also when the wait has a second question that
counts for another session.

The first row that holds wins, except that a session that's gone or refused takes
only the last two, as today, and that while the connection is lost every row
says Can't tell. The reason behind a refusal moves to the card and the conversation.

### The count

```ts
interface Waiting {
  ids: string[];   // sessions that wait on the person, in the rail's order
  text: string;    // "9", "9+", "0+", or "" for none
  why: string[];   // a sentence per kind of trouble, naming sessions
}
```

A harness wait counts its own session. A need counts the listed session that
raised it, or its top session when that one isn't listed or is gone. A wait
merged with a need counts once.

The session list itself can leave a waiting session out, or hold an old state
for one. The store says so in four ways, and each ends `text` in a plus as well,
with a sentence of its own in `why`:

| `list` | Why the count may be short |
|--------|----------------------------|
| `waiting` | the first listing hasn't answered |
| `out_of_date` | the listing failed or hangs, so a session started since then is missing |
| `stale_workspaces` names this window's root | this workspace's sessions are as last read, so one that has just stopped can still read Working |
| `problems` holds one that concerns this window | a source couldn't be read (bunki#394) |

`concerns` and `shortFor` in `lineage.ts` already tell which problems are the
window's. An entry of `problems` or `stale_workspaces` about another workspace
adds nothing. The plus shows with sessions waiting and with none, so "0+" and
never an empty count, and nothing on the page then says that nobody waits.
Overview's counts line says the same, and the foot says how old the list is.

`needsBand` drops a tree with no open item, and says nothing in its state when
only the needs raised after a session was continued can't be read. So it gains a
list of the top sessions whose read failed, was partial in either way, hasn't
come yet or is old, whether they have items or not. `text` ends in a plus
whenever that list isn't empty or the session list has one of the four troubles.
`why` has one sentence for each kind, naming its sessions where it knows them,
and the count's accessible name includes them. A window that has yet to choose a
workspace counts nothing and shows no plus: `whileChoosing` empties the new list
too. While the connection is lost there's no number, and
the lost line says so. `needsBand` stays the only place that decides what is
open and what was read; `waiting.ts` only reads it.

### What each part reads

The page's store (`ui/src/store.ts`) holds entries by key and tells a part of
the page only when something that part read has changed. So each new part reads
for itself, through `useEntry` and `useDerived`, and `App.tsx` hands none of it
down. That's what keeps a stop to one redraw of one row.

`list` holds the sessions of every workspace. One derived value keeps the ids of
those whose `workspace_root` is this window's, as `App.tsx` does today, and the
rows, the count, the Waiting screen, Overview and the foot all start from it.
Held messages are the exception. One whose session isn't listed carries no
workspace, so the foot shows those in every window, as the rail does today.

| Part | Reads |
|------|-------|
| The order and nesting of the rows | `list`, each root's `lineage/`, and `created`, `parent`, `name`, `dispatch_role`, `workspace_root` and whether it's Not running or gone, of each `session/` |
| One row | its own `session/`, its wait's mark, and whether its id is in `Waiting.ids` |
| The card beside a row | the same session's entry in full, while the card is open |
| The count and the bar's badge | `Waiting.text` and `Waiting.why`, which are worked out from the needs, the connection and `list`'s `waiting`, `out_of_date`, `stale_workspaces` and `problems` |
| The Waiting screen | `needsBand`'s trees, whose cards and notices come with each `session/` |
| Overview | the ids of each group, one derived value over every session's state and `Waiting.ids`; each entry then reads its own session, with `closing` for a reply |
| The foot, and the mark on Overview's icon | one derived list of notices: `list`'s `out_of_date`, those of its `problems` and `stale_workspaces` that concern this window, the lineage that failed, the connection, held messages, notifications off |

The derived values are declared once at the top of a module. One gives plain
arrays and objects, since the store compares by content and a `Set` is equal
only to itself. None reads a clock: ages are worked out where they're drawn, by
a part that holds the time. What differs per session, such as whether a row
waits, is a derived value kept in a map by session id.

A tree's needs tell the count what it can rely on. The first row that holds
gives the sentence, and every row but the last gives the plus:

| `needs/<top session>` | The count |
|-----------------------|-----------|
| no entry yet | the first read is under way |
| `read_failed` | the last read failed; the answer before it is still shown |
| `status` is `reading` | a read is under way: the tree's first, or the first since another session joined it, beside the needs it had |
| `status` is anything else but `ok` | the read failed, and there's no answer to show |
| `slow` | an old answer, still shown; the next read hasn't answered |
| `unread` | some couldn't be read |
| `family_unread` | those raised after the session was continued couldn't be read |
| none of these | read whole |

`read_failed` comes first because `status` then says how that read failed, or
`reading`, while the needs beside it are still the ones to count. A status the
page doesn't know counts as a failed read.

### Finding and keys

`matches(name, text)` compares without letter case. Typing in the list's field
shows a flat run and keeps what Tree, folded branches and scroll were, for when
the field is cleared. Escape closes one thing at a time: the list laid over the
conversation, and a row's card with it; then a card that's open; then it clears a
search; then it does what it does today. A held Escape repeats, and a repeat is
ignored, so one press never closes two. Ctrl or Command with K goes to the
search field from
anywhere, through Find when the list is folded. Ctrl or Command with B folds and
unfolds. Down from the field goes to the first match. Both keys are named in
hover text.

### Look

`tokens.css` gets these sizes, with nothing under 12: 20/28 screen titles, 17/24
session name, 15/24 conversation, 14/20 rows and buttons, 13/18 state words and
notes, 13/20 machine values, 12/16 for the bar's words and badges alone, and
16/24 for the wordmark. `--f-ui` becomes the system's typeface, and the bundled
interface typeface goes; the wordmark's and the machine values' stay.

Buttons and rows share one pair of rules: `:hover` paints `--hover` and
`:active` paints `--press`, each surface naming its own pair. Filled buttons
have a hover and a press of their own. No rule changes a size, a border's width
or a place. The shared rule reaches the cards' buttons without an edit to them.

| Token | Dark | Light |
|-------|------|-------|
| `--panel` | `#0A1022` | `#E8ECF5` |
| `--panel-line` | `#27335A` | `#C5CEDF` |
| `--panel-hover` / `--panel-press` | `#182242` / `#121B38` | `#DAE0EE` / `#CCD5E7` |
| `--panel-selected` | `#2B3A6E` | `#FFFFFF`, edged `#B4BFD6` |
| `--rail-selected-hover` / `--rail-selected-press` | `#30498C` / `#1E3474` | `#2E4A9A` / `#1E3884` |
| `--sheet` | `#19233F` | `#FFFFFF` |
| `--sheet-line` | `#2C3961` | `#BFC9DB` |
| `--sheet-hover` / `--sheet-press` | `#222E52` / `#141D37` | `#EFF2F9` / `#E0E6F2` |
| `--sunken` | `#111932` | `#F1F4F9` |
| `--ink` / `--ink-2` / `--ink-3` | `#E8ECF5` / `#B9C4DD` / `#A0ACC8` | `#131F3A` / `#404C66` / `#55617A` |
| `--waiting` / `--waiting-mark` | `#F6C453` / `#F6C453` | `#704700` / `#A56C00` |
| `--idle` / `--off` | `#C6CFEA` / `#A3AEC8` | `#4B5A86` / `#5A667E` |

The `--rail-selected-` pair is for the selected row on today's rail, so it still
reads as selected under the pointer and while pressed. When the panel takes the
rail's place, `--panel-selected` gets such a pair too.

Accent, danger and filled-gold colours stay as they are. State words use
`--ink-2`, since the light `--ink-3` and `--off` fall under 4.5 to 1 on a pressed
row (4.22 and 3.92). Panel and sheet differ by only about 1.2 to 1, so the sheet
is told apart by its 12-pixel corners, its edge line and a shadow, in both
modes. Shadows are tokens too, so `ui/scripts/css.mjs` learns to read them.
Pressed and hovered pairs go into `ui/contrast.json`. Motion stops under
`prefers-reduced-motion`.

`docs/wireframes/visual-design/index.html` is brought up to each step's look in
that step, since the page's test holds the tokens to it.

### The desktop app

`windows.json` gains `places: [{root, x, y, width, height, maximized}]`, whole
numbers within bounds, for the 20 workspaces used last, whether their windows
are open or not. `openWindow` takes a place. `fitPlace(place, areas)` keeps the
size within the display that holds most of the window, moves it wholly onto that
display, and centres it on the first display when none does. The app writes
places half a second after a move or resize ends, and on a window's `close`
event, since its bounds can't be read once it has closed. It takes the
unmaximized bounds. Where the system doesn't tell an app its
window's place, or let it set one, as under Wayland, only the size comes back.

New window always opens the chooser, and a workspace picked there may have a
place kept from a window that was closed. The chooser's window then takes that
place, fitted as at a start. With none kept, the place it has becomes the
workspace's. While another window shows the same workspace, the chooser stays
where it is and writes nothing over that window's place. A window that already
shows a workspace stays where it is when it turns to another. A chooser's
window moves 700 milliseconds after the pick, and until then no press reaches
the page, so a double-click's second click does nothing.

### The removal question

The question is "Remove this session?", then what today's sentence says is
removed, kept and refused. **Keep it** is outlined and has the focus. **Remove
session** is filled in the danger colour, with "This can't be undone." beside
it. Tab stays between the two, Escape keeps the session, and the room that keeps
the question clear of a double-click stays (`remove-cover`).

## Implementation Approach

1. **Sizes, typeface, contrast and answers** on today's surfaces. No store, no
   layout change.
2. **The window's size and place**, in the desktop app alone. No store.
3. **The count, the Waiting screen, Overview and the state words**, with the
   `Screen` value and the guard over rows and entries. The words keep the rail's
   own inks until step 4. After the window store's step 16 is on `main` with its
   checks passed, above all the one that a stop changes its own row in one redraw
   and moves no other row. An ask's content has to reach the page through the
   store as well, since the Waiting screen shows it.
4. **The frame and the new list**: panel colours, title bar, folding list, icon
   bar, what's remembered, the guard over the list laid over the conversation,
   one-line rows, search, and the foot for notices. After 3.
5. **The card and the keys**: the card beside a row, moving by key, the two
   shortcuts and Escape's order. After 4.
6. **The sheet, the removal question and the finish.** After 5 and the window
   store's step 17.

Between 1 and 3 the window is today's with better type. After 3 the list is
today's rail with a count in place of the questions. After 4 the list folds,
its rows are one line and it can be searched. After 5 the main area is still
flat. Each is a
whole look of its own.

## Security Considerations

This work adds no network call, no route, no dependency and no new process, and
gives the page no permission it lacks today. The rest is what can go wrong
inside those limits.

- **A press that answers something else.** Allowing a permission request by
  accident is the worst outcome here. The Waiting screen shows the same card
  under the same `CardPlace`, which this work doesn't edit, and entries around it
  keep their order. The card's own tests run against the new screen too. A still
  card under the list laid over it would be live the moment that list went, so
  the clear layer takes those presses. Its tests press twice on the open
  session's row, and once outside the list on a card's button. A row's card
  opened by the keyboard can hide a still card's button in the same way, so it
  takes the presses on it and leaves a clear layer over each place it gives up,
  by going, moving or getting smaller. The guard covers
  what isn't a card. It never sends a press, and a move it misses leaves a press
  as unguarded as today.
- **A count that hides a request.** A count that reads clean while a session's
  request went unread would leave that session stopped. The plus sign and its
  sentences cover it, with tests for a failed, partial, first, slow and old read
  and for needs raised after a session was continued, each with and without an
  item, and for a session list that's late, out of date, stale for this
  workspace or short, each with and without a session that waits.
- **Text from sessions.** Names and questions are drawn as text by React, as
  today, on rows, cards, hover text and labels. The search compares strings and
  builds no pattern from what's typed.
- **Stored values.** `localStorage` and `windows.json` get numbers, flags and
  workspace paths. Both already hold paths, but now also those of up to 20
  workspaces whose windows are closed. A stored value is read field by
  field, with bounds, and one that doesn't fit gives the default. `windows.json`
  stays readable by its owner alone. Neither gets a name or a word a session
  wrote, or what was searched for.
- **A window off screen.** A stored place could put a window where nobody sees
  it, asking for an answer. `fitPlace` brings it onto a display.

What's left: within the 700 milliseconds after an entry moves away from the
pointer, a person may press again and find the first press did nothing. The
same goes for a row's card that opened because the pointer rested there: once it
closes, a deliberate press where it lay does nothing for 700 milliseconds. That's
the safe way round.

## Consequences

**Better:** most sessions are in view and stay still; the count and rows agree;
the layout has one owner; later work gets a frame, sizes and surfaces to build
on; the page ships one typeface less.

**Worse, and what's done about it:**

- Answering takes one press more than from today's list. The count is there from
  every screen, so it's always the same press.
- What a session waits for leaves its row. The card has it, and the Waiting
  screen has it in full.
- Text looks different on macOS and Linux, since it's each system's own
  typeface. Heights are fixed by the line heights, so the layout holds.
- The window store's later steps edit `App.tsx`, `styles.css` and the list too.
  Steps 3 to 6 each start from `main` after the store step they wait for.
- Many page tests name the band inside the list. They move to the Waiting screen
  with their checks kept.
