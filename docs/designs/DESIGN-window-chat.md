---
schema: design/v1
status: Planned
problem: |
  A conversation reaches the page as items in which a run of tool calls is a
  count and a list of tool names. bunki-core reads each call's input and result
  and drops both, and never reads the records of a session's own agents. The
  page draws the newest item first under labels, with the message box on top
  and the workflow's steps above that, and its frame has no place for detail
  beside the conversation. What's missing has to come from files that can be
  replaced or removed between two reads, that can hold secrets, and that can be
  hundreds of megabytes long, without a timer in the page.
decision: |
  bunki-core adds the facts of each tool call to the conversation's items: the
  row's words, files, state, times and size. A call's text is read from the
  record only when a person opens it, at a noted place and by the call's own
  id. A session's agents and an agent's conversation are two more entries of the window
  store, filled by the loop that already watches the session. The page draws
  the conversation oldest first over a fixed message box and keeps the
  reader's place itself, and the pane is one more part of the window's frame.
rationale: |
  Facts are small enough to send with every change, while text can be large
  or secret, so it leaves bunki-core only for the call or the agent a person opens.
  Finding it by id is what keeps a replaced record from showing another
  call's output. The store and its loop already bring changes to the page, so
  agents need no timer, and an agent's conversation can be drawn with the
  session's own parts. The price is that output the harness has removed can't
  be shown, which the pane says.
upstream: docs/prds/PRD-window-chat.md
decision_provenance: inline-resolved
---

# DESIGN: a conversation that reads as a conversation, with its detail beside it

## Status

Planned

## Context and Problem Statement

`core/internal/transcript` turns a session's record into items. A run of tool calls
between two texts becomes one `burst` item with `calls`, a number, and `tools`, the names.
For each call `calls.go` already keeps, inside bunki-core, its tool, its times, a digest
of its input and where its line starts. Of a result it reads only which call it ends. What
ran, which file it touched, whether it failed and what it printed are decoded and dropped.

The record can be 256 MiB with lines of 16 MiB. It belongs to the harness, which can
replace it, cut it short or remove it. Some long results are in files of their own in a
folder beside it, and so are the records of the session's agents, each with a small file
about it. bunki-core opens none of those today.

The window store (tsukumogami/bunki#300) holds each open conversation as an entry, fed by
one loop that looks at files every 250 milliseconds and reads the ones that changed. The
page draws from the store and asks for nothing by a timer once that work's step 17 lands.
That step also keeps a reader's place.

On the page, `Conversation.tsx` draws the message box, the cards and then the items newest
first, and `conversationOrder.ts` holds the reader's place against what's added at the
top. The rail's work gives the window a frame, whose shape comes from one function,
`frameOf`, with room left for a side pane.

## Decision Drivers

- What a person is reading never moves, and the message box never moves (R2 to R4).
- A command can hold a password. A call's text leaves bunki-core only for a call or an
  agent the person opened, and is in no log, notification, error report or file (R18).
- One call's text is never shown as another's, whatever happened to the record since
  (R17).
- Nothing in the page reads by a timer (R30). A new item, a call's end and an agent's
  change show within 2 seconds, an output opens within 1, and opening a conversation of
  200 turns costs at most 100 KiB more than today (R31).
- An agent's state can't be read off the call that started it, which often ends at once
  while the agent works on (R20).
- The same shape has to serve sessions whose process bunki holds, so nothing in it may
  name a file, a place in one or a harness.
- `transcript`, `pagedata` and the permission and question cards are shared with the work
  on permission requests. The cards aren't edited.
- Every step ships alone and leaves a finished-looking window (R35).

## Considered Options

### Decision 1: What bunki-core keeps of a call, and what it reads when asked

Resolved inline.

Rows need a call's facts at once and for every call. The pane needs the text of one call,
now and then. The text is large, can be secret, and is already on disk.

#### Chosen: facts in the item, text read for one call on request

Each burst item gains a list with one entry a call: the row's words, files, state, times
and size. The input and the result are read from the record when a person opens the row,
by the place noted as the record was read, and are kept nowhere after the answer.

It costs one thing: output removed from the record can't be shown later, and the page says
so in plain words.

#### Alternatives Considered

**Keep every result in the store, shortened**: a row would open at once, with no read.
Rejected because a conversation of 200 turns can hold megabytes of results that nobody
opens, they'd go to every window that shows it, and every secret a command printed would
sit in two processes' memory for as long as the conversation is open.

**Keep nothing, and have the page ask for a run's calls when it's opened**: smallest.
Rejected because then the rows can't say anything until pressed, and a call that failed
would have to be looked for.

**Keep the latest results in memory, the rest on request**: Rejected because it needs both
ways built, and the second answers the first's cases in one read.

### Decision 2: How a call is found again

Resolved inline.

Between reading a call and opening it, its record may have grown, been replaced, cut short
or removed.

#### Chosen: go to the noted place, and check the call's own id there

The harness gives every call an id, and its result names it. bunki-core keeps that id with
the noted places of the call and its result. On a request it reads the line at each place
and takes only the block with that id. When it isn't there, the record is searched once
from its start for the id. Not found is an answer of its own, and so is a missing record.

#### Alternatives Considered

**Trust the place while the file's size and time look right**: one check fewer. Rejected
because a replaced file can pass both, and what it would show is some other call's output.

**Search the record each time**: no place to keep. Rejected because a search of 256 MiB
takes seconds, for every row opened.

### Decision 3: How the page learns of a session's agents

Resolved inline.

#### Chosen: two more entries, filled by the same loop

`agents/<session>` lists the agents of an open conversation and `talk/<session>/<agent>`
holds the conversation of the one agent a window's pane shows. The loop that looks at the
session's record looks at the agents' files too, while the conversation is open and at no
other time. An agent's conversation has the same items as a session's, from the same
reader.

#### Alternatives Considered

**Read the list when the Agents tab is opened**: no looks while it's closed. Rejected
because an agent's row in the conversation shows its state too, and an open list would go
stale with nothing to bring it up to date but a timer.

**Work it out from the calls that start agents**: the record is read already. Rejected
because such a call often ends at launch, and an agent started by another agent isn't in
the session's record at all.

**Put the agents inside the conversation's entry**: one entry fewer. Rejected because each
agent's change would redraw the conversation.

### Decision 4: How a person's place is kept with the newest at the bottom

Resolved inline.

#### Chosen: turn round the page's own anchor

The items are drawn oldest first in a scrolling column, with the box outside it and under
it. At the end, the column follows. Anywhere else, the first item in view is measured
before each redraw and put back after it, as `conversationOrder.ts` does today for the
other direction. The same few lines serve new items, earlier messages, a card, a rewrap
while the pane's edge is dragged, and an agent's conversation in the pane.

#### Alternatives Considered

**The browser's own scroll anchoring**: no code. Rejected because it isn't used when the
scroll is at 0, which is where a person stands when earlier messages load above them, and
it picks its anchor by rules the page can't test for.

**A column laid out in reverse by the stylesheet**: it stays at its end by itself.
Rejected because the order on the screen and the order for the keyboard, a screen reader
and a selection would then differ.

### Decision 5: Where detail stands

Resolved inline.

#### Chosen: one pane, as one more part of the frame

`frameOf` takes the pane's state as one more argument and returns its width and whether
it's beside, over or folded. The choice joins `bunki.frame` as a field.

#### Alternatives Considered

**Open a row in place, inside the conversation**: no pane for outputs. Rejected because a
long result pushes away the very message a person wants to compare it with, and agents
would need a pane anyway.

**A second window of the app**: as much room as wanted. Rejected because it has to be
placed and closed by hand, and the browser page has no second window to match.

**A panel laid over the conversation always**: never narrows it. Rejected because
comparing a claim with an output needs both in view. It's kept for windows with no room.

## Decision Outcome

bunki-core tells the page the facts of each tool call as part of the conversation, and
reads a call's text only when a person opens it, by a noted place and a check of the
call's own id. A session's agents are entries in the same store, from the same loop and
the same reader. The page draws the conversation oldest first in a column over a fixed
message box and keeps the reader's place by its own anchor. The pane is one more part of
the frame.

The decisions hold each other up. Since rows carry facts alone, the store can send them on
every change. Since the text is read by id, a replaced record can't put a wrong text in
the pane. Since agents use the session's items, the pane draws them with the
conversation's own parts. And since each part takes its data from the store or from a
person's press, no timer is needed anywhere.

## Solution Architecture

### What an item says of its calls

`pagedata.Item` keeps `calls` and `tools` for a burst and gains `list` and `more`.

```go
// CallFact is what a row says of one call. It holds nothing of the call's input
// or result but what About and Files say.
type CallFact struct {
    ID        string   `json:"id"`                   // a hash of the id the harness gave it
    Kind      string   `json:"kind"`                 // command, read, change, agent or other
    About     string   `json:"about"`                // the row's words, at most 200 characters
    Files     []string `json:"files,omitempty"`      // at most 20
    FileCount int      `json:"file_count,omitempty"` // absent when not known
    State     string   `json:"state"`                // see the table below
    At        string   `json:"at,omitempty"`
    EndedAt   string   `json:"ended_at,omitempty"`
    Size      int64    `json:"size,omitempty"`       // of the result, in bytes; absent when not known
}
```

- `list` has a burst's calls in order, the latest 200 at most, and `more` says how many
  came before those.
- `ID` is the first 16 characters of a hash of the harness's id for the call, so it's the
  same wherever the call's line stands. A clash inside a session is very unlikely, and the
  harness's own id is checked at every read of a call's text.
- `About` is worked out in one function in a new `transcript/callfacts.go`. A command and
  the start of an agent give their own description. No other tool's does, since there a
  field of that name can be the content being sent. Otherwise it's "Read" or "Changed" and
  the file; else "Ran" and the command's first word, when that's made only of letters,
  digits and `. _ - + /`, of which its last part shows; else "Ran a command"; else "Used"
  and the tool's name. The page adds no words of its own but for shared rows, and "12
  earlier calls aren't shown" above a run with `more`.
- `Files` are relative to the session's folder, and a file outside it is its name alone.
  bunki-core compares paths as text and opens none of them.
- `Files` and `FileCount` are for calls that read or change a file. What a command touched
  isn't known: both are then absent, and the page says nothing of files.
- `State` comes from the record alone:

| `state` | When | Words |
|---------|------|-------|
| `running` | no result, and no later turn has begun | "Running" while the session is Working or Waiting on you, else "Can't tell how it ended" |
| `background` | the result says only that it was sent to the background | "Sent to the background" |
| `done` | a result that's no error, or a notice that it completed | none |
| `failed` | a result that's an error, or a notice that it failed | "Failed" |
| `denied` | the error result is marked as a refusal, by a person or a rule | "Refused" |
| `stopped` | the error result is marked as an interruption, or a notice says it was stopped or killed | "Didn't finish" |
| `unknown` | a later turn began with no result, the result says its end is unknown, or part of the record after the call couldn't be read | "Can't tell how it ended" |

`done` and `failed` never come from `Call.Done`, which `endCalls` also sets when the next
turn starts with no result there. The reader keeps the result's own mark in a field of its
own. An unknown command starts a turn as well, so a call still at work then becomes
`unknown`. A result or a notice that comes later wins over `unknown`.

One thing is open. In a session bunki hosts, a person's no goes to the harness as
`user_reject`, and one given because nobody was there or time ran out as `config`. What mark
either leaves in the record isn't known. If one leaves none, its call would read "Failed"
beside bunki's own line that it was refused. The first step finds out and writes down what
the row then says.

A notice names its call by the harness's id. The page judges `running` by the
session's mark, which it has from the same store, so the words change in the draw that
changes the mark, and no fact has two origins. `origins.go` lists the new fields as the
harness's.

`layOut`, which bunki#391 moves to `core/internal/conversation`, splits a burst at a
permission request and rebuilds `calls` and `tools` from the calls on each side. It
rebuilds `list` and `more` from the same calls, so each part has its own.

Whether a call is to be drawn in a shared row, and that row's words, is worked out on the
page in `ui/src/rows.ts` from these facts.

### A call's text

`GET /api/tasks/{id}/calls/{call}`, with `?agent=<id>` for a call of an agent, in
`api/calls.go`, answers `bunki.call/v1`:

```json
{ "schema": "bunki.call/v1", "call": "...", "status": "ok",
  "input":  { "parts": [ { "label": "command", "text": "...", "left_out": 0 } ] },
  "result": { "head": "...", "tail": "", "left_out": 0, "images": 0, "rest_gone": false } }
```

`status` is `ok`, `no_result` (the input alone), `record_gone`, `not_in_record` or
`unreadable`, and the pane takes its words for `no_result` from the row's state. The
answer also names the session, and the agent when there's one. A `change` has parts
labelled `removed` and `added` for each edit. Each of `input` and `result` holds at most
256 KiB of text. Longer ones hold their first and last 128 KiB, cut between two
characters, and the number of bytes left out.

For each open conversation, `watch` keeps a table beside the store, from bunki's id for a
call to the harness's id and the places of its line and its result's. It's the kind of
thing the loop already keeps there, and no field of an entry holds any of it. It lasts as
long as the conversation is open, whatever becomes of the record. The loop fills it from
what it reads, and the conversation route adds the calls of the earlier parts it reads for
the page, so a row far up opens like the newest. An agent's conversation has a table of
its own, filled the same way. A request goes like this:

1. The session has to be listed, or to have left the list while its conversation is still
   open, when its record is looked for where it was. A missing record is `record_gone`, whatever the table
   holds, and a call that isn't in the table is `not_in_record`.
2. The record is opened as the reader opens it, through `fsread`, at the noted place. The
   line has to start there, parse, and hold the call's id.
3. If not, the record is searched once for the id, and the table takes the places found.
   A search that stops at the 256 MiB read at once answers `unreadable`, since the call may
   lie past it.
4. A result kept in a file of its own is read from the session's folder for such files.
   Its name and size come from the fields the harness sets beside the result, never from
   the result's text, which a command could have printed. Only the last part of the name
   is used, the folder is resolved and has to be inside the session's own, a link isn't
   followed, and the size has to be the one given. Only the first and last 128 KiB are
   read, by a new function in `fsread`. Otherwise the answer is what the record holds,
   with `rest_gone`.

These reads have one place of their own, so an open conversation being read never holds
one up. A request waits for it, within 10 seconds in all, and then answers `unreadable`.
The read stops at its next line once the time is up or the page has dropped the request.
The answer is `no-store`, has the guard every route has, and no part of it is kept. The
page asks through one function in `ui/src/output.ts`, which drops an answer whose session,
agent or call isn't the one now open. It asks when a row is opened, when "Try again" is
pressed, when the tab comes back into view, and once when an open call's fact changes to
`done`, `failed`, `denied` or `stopped`.

A conversation that's open keeps its items when its record goes or can't be read, with the
sentence for that after them. Today the store's entry loses them, so the step that builds
the route changes that in `watch`. When a record is replaced the conversation is read
again and shows what the new one holds. The pane keeps the open row's words and state from
the page's memory, beside the sentence that its output can't be had.

Kept items last as long as some window has the conversation open. Once none
counts as having it open, the store's entry goes, and the table of calls with it. A session that leaves the list while
its conversation is open, removed or dismissed, keeps its items there under today's words
for that.

### Agents

The loop looks at a session's agents only while a window has its conversation open.

```go
type Agents struct {
    Status string      `json:"status"` // reading, read, none or unreadable
    Agents []AgentFact `json:"agents,omitempty"`
    More   int         `json:"more,omitempty"`
}
type AgentFact struct {
    ID, Name, Kind, Parent string
    Call                   string // the id of the call that started it
    State                  string // working, finished, failed, stopped or unknown
    At, EndedAt            string
}
```

`transcript/agents.go` reads them: the small file about each agent gives its name, its
kind, the call that started it and its starter. The page finds the agent of a row by
`Call`, which is known from the start. How it ended comes from the first of these that's
there: the notice in its starter's record, which says completed, failed, stopped or
killed; the result of the call that started it, when that call waited for it; and the
finish mark in the small file, which says only that it ended and so gives `finished`. With
none of them it's `working`, which the page shows as Working while the session is Working
or Waiting on you, and as "Can't tell" otherwise. A session's mark stays Working while an
agent runs on after its reply (`core/internal/marks`), so such an agent is still shown as
Working. An agent with a record and no small file is listed by its id. bunki-core puts
them in the order the list shows, working ones first, before it cuts the list at 200.

Notices and results can be far back in a record, before the part the conversation opened
on. So when a conversation whose session has agents is opened, the record of each starter
is read through once, in the conversation reads' places and after the conversation itself
shows. Of each line only the marks of an end are kept. From then on only what the record
grew by is read, and bunki-core remembers the marks until it stops. The list's `status` is
`reading` until that's done, and the tab and the agents' rows say so rather than give a
state that may change.

A finish mark that's missing proves nothing, since not every version of the harness writes
one, and the mark never says that an agent failed. A notice can be missing too, which is
why the row of a command sent to the background says where it went and never that it's
running.

An agent can be given more to do after it finished. Its newest end counts. When its record
was last written more than 5 seconds after that end, by the times the files and the notice
give and not by when bunki looked, it's `working` again. The files' layout and all these
marks are the harness's own and undocumented, so each step that reads them first checks
its rules against recorded sessions, and writes down what it found in
`docs/notes/core-sessions.md`. Every id used here comes from the record, for a session
bunki started itself too, so nothing rests on the ids in such a session's stream. The first
step looks up the fields in the record of a session that another program hosts.

In the store, `agents/<session>` is a new kind of value with its own origins.
`talk/<session>/<agent>` is a `Talk` like a session's. Both have to be known to `covered`,
which decides what a window is sent. The second is read by the session's reader with one
difference: it takes the lines that the reader drops in a session's record for being an
agent's. Every prompt in it, the first and any later one, is an item of kind `asked`,
never the person's. An interest's window gains `agent`, `agent_start` and `agent_record`
for the one its pane shows. Inside it the agent's own state stands where the session's
mark does for a session: for the words of `running` and for the working line. The id has
to be in the session's list before it becomes part of a path, and it may hold only
letters, digits and dashes. The conversation counts among the 32 that can be open.

What the loop does each 250 milliseconds for an open conversation with agents: one stat of
their folder, listed again when it changed, and, while the session is Working or Waiting
on you, one for each agent with no end. The record of the agent shown is looked at like
the session's. The other agents' files are looked at one eighth at a time, so each every 2
seconds.

### What reads when, and what it costs

Figures are estimates worked out from sizes. Nothing here has been timed; each step times
its own part.

| Part | How it reaches the page | Session of 200 turns, ten calls each | Record of 256 MiB |
|------|-------------------------|--------------------------------------|-------------------|
| Rows and the working line | in the conversation's entry | opens on its latest 40 items; at about 20 runs of ten, 200 calls of about 250 bytes, 50 KiB | the read the store already makes; the result's text is skipped, not copied |
| A call's end | the run's item again, by the feed, and the items after it | 2.5 KiB for the latest run; for a background call that ended late, all from its run on, at most what the page holds | the same: what the record grew by is read |
| A call's text | read when a person opens it | at most 512 KiB, sent once | two lines at known places, at most 16 MiB each; the whole record once if it was rewritten |
| The agents' list | its own entry | about 200 bytes an agent | the record read through once after opening, when the session has agents, and each starter's; then only what they grew by |
| An agent's conversation | its own entry, while the pane shows it | like a session's | like a session's |
| Steps | the store's `steps` entry, as today | nothing new | nothing new |
| Earlier messages | read when a person asks, as today | about 50 KiB more for 40 items | the store's read of a window |
| "40 seconds so far" | counted on the page from the call's start | nothing | nothing |

The burst that's changing is sent whole, so its limit is 200 calls, about 50 KiB. In
bunki-core a call in the table is about 100 bytes, so 10,000 of them are 1 MB.

### The conversation

`Conversation.tsx` becomes the header, the scrolling column, and the box under it.

- **Column**: `useScrollAnchor` is turned round as in Decision 4, and "Earlier messages"
  is the column's first row. `useAtEnd` says whether the newest end is in view. When it
  isn't, "Newest messages" floats 16 above the column's lower edge, and reads "Waiting on
  you" while a card or a question is below the view.
- **Cards**: the permission card, the question card and the hand-off notice are the
  column's last rows, under the `CardPlace` they have now, with the line about what the
  session waits for above them. Nothing in them changes. The notice that bunki couldn't
  say the person is here stays under the header.
- **Items**: `Item.tsx` draws one. The person's are at the right in `--bubble`, at most
  80% of the column wide, corners 14, 14, 5 and 14; the agent's are plain Markdown at the
  left. The column is at most 700 wide, 15/24. Wide tables and code scroll in themselves.
  Each item keeps a 20-high line under it for its time and Copy, shown on hover and focus.
  The writer's name is for screen readers only.
- **Days and times** are worked out in `ui/src/when.ts` in the computer's own zone.
- **Working line**: the last row while the session is Working. A small component counts
  its seconds, so nothing else redraws. For a session with calls in earlier parts, only
  calls of the open turn count.
- **Rows**: `Rows.tsx` draws the runs as `rows.ts` groups them, 14/20, with the state at
  the right and the open one on an accent tint. More than six become a button and the last
  five. Until the pane exists they're plain text and not buttons, so nothing looks
  pressable that isn't.
- **Header**: the name, then the state and the current step, the expand button when it has
  its place, and a menu with "Hide what it ran", which Ctrl+O does too, and Remove
  session. The workflow's step line stays under it, outside the column, until the pane has
  its Steps tab.

What it shares with the coming work on the message box: `MessageBox.tsx` keeps its words
and keys and moves under the column. A message on its way is drawn after the newest item,
before the working line, in the bubble's shape, and that work decides what it says.

### The pane

`frameOf(width, choice, over)` takes a fourth argument, the pane:

```ts
type PaneChoice = { open: boolean; width: number; tab: "agents" | "output" | "steps" };
type PaneNow = PaneChoice & { large: boolean; forced: boolean; shown: boolean };
// what frameOf adds to its answer
type PaneShape = { place: "beside" | "over" | "large" | "folded"; width: number };
```

The title bar gains a button at its right end that folds the pane and brings it back,
"Fold the pane away" and "Open the pane", which is there on a conversation alone. The
pane's own header has "Maximize the pane": it then covers the sheet, 15/24, and its button
reads "Back to the conversation". Escape does the same.

What's raised is what the person came to read, and the rest is one panel round it:

| Pane | Surface |
|------|---------|
| beside | the panel's, `--panel`, as the left column has. No edge line, corners or shadow of its own, so the two read as one panel that the conversation's sheet floats on. Rows and tabs take the panel's hover, pressed and selected colours |
| enlarged | the raised sheet's: `--sheet`, its edge line, 12-pixel corners and shadow, in the place where the conversation's sheet was, which isn't drawn. Rows and tabs take the sheet's hover and pressed colours, and the selected tab the accent's tint |
| laid over, for lack of room | the same as enlarged, with the same room. The left column stays as it is |

The names are the tokens the rail's plan brings, in light and dark, and the choice between
them follows `place` in what `frameOf` answers. When the pane goes back beside, the
conversation's sheet is drawn again and the pane is panel again, in one draw.

`shown` is whether the screen is a conversation, `large` that the person enlarged it,
which gives `large` wherever the pane isn't folded, and `forced` that they opened
something where it has no room. With the left column's width, the pane stands beside when
at least 400 is left for the conversation at a pane width between 320 and the person's. If
that fails, the list stays and the pane is folded, or over when `forced`. Only then is the
list folded, by the rule it has. So as a window narrows the pane goes to 320, then folds,
then the list folds, and widening runs the same way back since only choices are stored.

`Pane.tsx` has the edge, the tabs and one view for each:

| Tab | Shows | With nothing to show |
|-----|-------|----------------------|
| Agents | the list, or one agent: "All agents", its mark, name and state, "Asked by", its conversation and a line that says where to write | "This session has started no agents.", or that the list can't be read |
| Output | what was run, how it ended and the text in a sunken box, 13/20; a shared row's calls as a list | "Open something the agent ran to see what it printed." |
| Steps | the workflow's history, from the same component as today | "This session runs no workflow.", or today's sentence |

- A tab exists once its step has landed. With one, its name is the pane's title. Until the
  Agents tab does, an agent's row opens Output, which shows what it was asked and what it
  answered.
- The edge is a separator that takes the pointer and the arrow keys, 16 a press. The width
  changes with each frame of the drag, and the anchor holds the line being read.
- `bunki.frame` gains `pane: {open, width, tab}` for each workspace, kept by the rule that
  a field a version doesn't know stays. `large`, `forced`, what was open and the text are
  never stored. What was open, an id, is kept in the page's memory for each conversation;
  the text only while it's shown.
- The guard in `settle.tsx` covers the pane and the rows. A pane laid over has all of the
  conversation's room, so nothing of the conversation can be pressed beside it.

**The expand button** works on the frame's choices. `canExpand` asks `frameOf` whether
folding both would change its answer, and `canGoBack` whether bringing something back
would. The button is there when either holds, and offers to expand when either part shows.
The last arrangement with a part showing is kept in the page's memory: after the pane and
then the list are folded by hand, that's the list alone. The button is hidden while the
pane is enlarged or lies over the conversation, whose header can't be seen then.

### When a source is missing

| What | What's shown |
|------|--------------|
| A result's line is over 16 MiB | the row, without a size; opening it says that bunki couldn't read the output |
| More of a record than the 256 MiB read at once | what lies past that isn't shown, as today (bunki#350); a call's text there answers `unreadable` |
| The record can't be read, or is gone | an open conversation keeps its items, with today's sentence after them; one opened after that, when no window had it open, shows the sentence alone; an open output says its own |
| A line too long to read | today's "part left out"; an open call before it is "Can't tell how it ended" |
| No description, file or name in a call | "Used" and the tool's name |
| The agents' folder is missing | no agents, unless the record has calls that started some: then the tab says the list can't be read, and those rows say "Can't tell" |
| One agent's files can't be read | its row says "Can't tell" unless a notice gives its end; opening it says its conversation can't be read |
| koto doesn't answer | the Steps tab and the header say today's sentence |
| The feed is lost | what's shown stays, marks become Unknown as the store's design says, and open calls read "Can't tell how it ended" |

A hosted session, whose process bunki holds, fills this from its record; events may make
it sooner. A call's text is read from that record in the same way, so the pane needs no
second source.

An earlier part of a conversation ends where the page's older items begin. For a call still
open there its result is looked for past that end, at most 4 MiB on, by the function in
`later.go` that does so for permission requests today. One that isn't found by then is
`unknown`. No notice is looked for, so a call
sent to the background stays "Sent to the background" there, which is true either way.

### Notes and lists that change

`docs/window-list.md`: `read-a-conversation`, `read-back-to-the-start`, `show-tool-calls`,
`follow-workflow-steps`, and new entries for what's new, each in the step that changes it.
`docs/notes/ui-views.md`, `ui-look.md`, `core-sessions.md` and `core-guards.md` take the
notes. `docs/prds/PRD-bunki-read-only-page.md` says that no input of a tool shows and that
an agent's call counts as one. It gets a dated note that names this design, in the pull
request that brings these documents.

## Implementation Approach

The core's steps change no page file. The first two can start as soon as the conversation
is in the store (its step 9). The first can go in then. The second and third go in once the
feed is there (its step 11), which is what tells the loop what a window has open. The
page's wait for its step 17, so that no new look stands on a part fed by a timer.

1. **Facts of calls** in the items, built on bunki#391. Nothing on the page uses them yet.
   Until the page draws from the store its timed read of the conversation carries them too,
   and the step times that read.
2. **A call's text**: the table, the route and its answers, and the items kept when a
   record goes. After 1 and the feed.
3. **Agents**: the two entries. After 2.
4. **Order**: oldest first, the box at the bottom, cards above it. After the store's step
   17. It's useful alone and changes no shape.
5. **The look**: bubbles, the column, days, times, the menu. After 4 and the rail's sheet,
   whose colours it uses.
6. **Rows and the working line**, as plain text. After 1 and 5.
7. **The pane with Output**, its button in the title bar and its enlarging. After 2, 6 and
   the rail's frame. Rows become buttons.
8. **Agents tab**. After 3 and 7.
9. **Steps tab**. After 7 and the store's step 19.
10. **The expand button**, and the owner's comparison with the drawing. After 7 to 9.

Between 3 and 4 the page is as it was. After 4 it reads in order with today's look. After
6 a person sees what ran. After 7 they can check it. 8, 9 and 10 each add one thing to a
pane that already works. 8 and 9 can be built side by side.

## Security Considerations

This work opens files bunki-core didn't open before, and puts on the page what commands
ran and printed. It adds one route that only reads, one schema, no dependency, no process
and no network call.

- **Secrets in commands and output.** Both can hold a password or a token. The row, which
  is always on the screen and goes to every window showing the conversation, has the
  description of a command or of an agent's start, or a command's first word when it's a
  plain name, so `TOKEN=... npm test` becomes "Ran a command". A command's text, arguments
  and output are in no entry and no feed line. One exception: what an agent was asked and
  what it answered are messages of that agent's conversation, which only a window that has
  it open is sent. The rest leave only as the answer for the one
  call a person opened, with `no-store`, and the page drops them when the pane shows
  something else. No log line, error or notification is built from a call: errors are
  fixed words with bunki's own id, and a decoder's error is never passed on, since it can
  quote its input. A test plants a word in a command, a description and an output and
  looks for it in every log, notification, file, address, title and browser storage. What
  stays: a description that itself names a secret is shown, as the agent's messages are.
- **Another call's text.** A place in a file proves nothing about what's there now. The id
  is checked at every read, on the call and on its result, and the page checks the
  answer's session, agent and call against the open one. The name of a separate file comes
  only from the harness's own fields: a result can quote another's text, and with it the
  words that point to that one's file. Tests replace, cut, rewrite and remove the record
  between the two.
- **Which files can be reached.** The route takes a session's and a call's id, never a
  path. The record's place is worked out as today. A result's own file comes from a name
  in the record, which an agent could influence, so only its last part is used, as a
  regular file that's no link, in a folder that once resolved is inside that session's
  own, as the record's is held inside its own today. An agent's id is taken from the
  listing of its folder, checked for its letters, and its files get the same checks.
  `readonlycheck` holds how files are opened and not where, so a test of its own plants
  links and `..` names at each part of both paths.
- **Who may ask.** The route has the credential, host and origin checks of every route.
- **Text as text.** A command and an output are drawn as text by React, with no Markdown,
  no links and no terminal codes acted on. An agent's conversation goes through the same
  Markdown reader as a session's.
- **Size.** Lines over 16 MiB are refused and a read stops at 256 MiB, as today. Answers are
  cut to 256 KiB a side. A separate file is read only at its two ends, and the small file
  about an agent up to 64 KiB. One such read runs at a time and stops when its 10 seconds
  are up or nobody waits for it, so opening many rows can't hold bunki-core up. Lists stop
  at 200 calls and 200 agents.
- **A press that lands elsewhere.** A pane that opens moves the conversation, and with it
  the buttons of a permission card. The guard and the card's own `CardPlace` drop a press
  on anything moved for 700 milliseconds, and so does a card that comes back into view when
  a pane that lay over it closes.

What's left: any program running as this user can read the same files, as it can today. A
separate output file replaced by another of the same size would be shown as that call's.
Whoever looks at the screen sees what's opened on it.

## Consequences

**Better.** A person can check a session's work in the window. A run says what it did at a
glance, and agents can be followed. The page gains no timer, and bunki-core holds a few
hundred bytes a call instead of its output.

**Worse.**

- Output that the harness removed can't be shown. The pane says so. Keeping it would mean
  copying secrets.
- The agents' files and the separate outputs are undocumented and may change. Then those
  parts say they can't be read and the conversation goes on. The rules for them are in one
  file, `agents.go`, with recorded cases as tests.
- A row's words are as good as the agent's description. Without one they're short.
- Four areas of work meet in `Conversation.tsx` and the frame: the store, the rail, this
  and the message box. The steps are ordered so that this one follows the first two there,
  and the box's place is settled before its work starts.
- A person used to the newest message on top finds it at the bottom. It changes in one
  step, with the box, so there's no mix of the two.
