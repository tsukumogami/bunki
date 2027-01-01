---
schema: plan/v1
status: Active
execution_mode: coordinated
split_mode_source: intent
split_rationale: |
  Hard Constraint. Merges of other work stand between the steps. The facts of
  calls build on step 9 of the store's plan (bunki#300), a call's text and the
  agents on its step 11, no new look may stand on a part of the page that a timer still feeds,
  so the page's steps wait for its step 17, and the pane's Steps tab waits for
  its step 19. One pull request can't sit on both sides of a gate. Each step
  also leaves a window that looks finished.
tracking_level: none
upstream: docs/designs/DESIGN-window-chat.md
milestone: "a conversation that reads as one, with detail beside it"
issue_count: 10
---

# PLAN: a conversation that reads as one, with detail beside it

## Status

Active

## Scope Summary

Ten pull requests in this repository. Three in bunki-core give it the facts of each tool
call, a call's text on request, and a session's agents. Seven on the page put the
conversation in reading order with the box at the bottom, give it its look, show what the
agent did, and open a pane beside it with an output, an agent or the workflow's steps.
The last adds the button that gives the conversation the whole window.

The requirements are in `docs/prds/PRD-window-chat.md` and are named here by number.

No step changes the message box's words or keys, what a message does to a working session,
or the words and behaviour of the permission card, the question card and the hand-off
notice. The sessions list, the title bar's other buttons and the raised sheet come from
the plan in bunki#377.

## Decomposition Strategy

Horizontal at the start, then one visible thing at a time. A thin slice through all of it
would need the conversation on the window store and the raised sheet first, and the core's
work would wait for both with no reason to.

**What can start early.** Steps 1, 2 and 3 change bunki-core alone and add nothing to the
page. Step 1 can be built today on the branch of bunki#391, and merges after it. Step 2 can
be built on step 1, with its tests saying what's open. It merges once the stream of changes
is there, since only that tells bunki-core which conversations a window has open. Step 3
follows step 2.

**What waits for the page to draw from the store.** Step 4, and through it every later
one. Until then the conversation is read by a timer, and a new look there would be drawn
twice.

**Order before look.** Step 4 turns the conversation round and puts the box under it, and
changes no shape or colour. It's the change people notice most and it's useful at once, so
it doesn't wait for the raised sheet, which step 5 needs for its colours.

**Rows are text before they're buttons.** Step 6 shows what ran, and step 7 brings the
pane that a row opens. Between the two nothing looks pressable that isn't.

**The pane is born with one tab.** With only Output it has a title and no row of tabs. The
Agents and Steps tabs each arrive with something in them, in either order.

**Where a step can be split.** Step 7 is the biggest. If its review finds it too big,
enlarging the pane over the conversation goes into a pull request of its own after it,
with its button. Nothing else in it can be taken out and leave a finished window.

**What merges when.** Drafts can be opened at any time. No step merges before bunki#286 is
on `main` with its checks passed, and none while `main` is closed for cutting bunki
0.13.0. Step 1 builds on bunki#397, which is on `main` and changed
`core/internal/transcript/transcript.go`. bunki#401 changes `ui/src/cardPlace.tsx` and
`ui/src/styles.css`, which steps 4 and 5 meet first, and the later ones the styles too. It
also changes `core/internal/pagedata/pagedata.go`, which steps 1 to 3 meet,
`core/internal/api/api.go`, `core/cmd/bunki-core/main.go` and
`core/tools/schemagen/main.go`, which steps 2 and 3 meet, `ui/src/types.ts`, which steps
6 to 8 meet, and `ui/src/Mark.tsx`, which step 8 meets.

**The bar for every step.**

- Every CI job passes at the final head, the three macOS ones included. A new speed or
  fixture test has a name that the patterns in CI already run, or the pull request changes
  `ci.yml` and `CLAUDE.md` together.
- A step that replaces something `docs/window-list.md` names changes that entry in the
  same pull request, and one that brings something new adds an entry. A new test starts
  with twelve zeros there and `go run ./core/tools/windowlist -refresh` has filled in the
  digits, on a hosted Linux runner if need be.
- Each criterion that shows on the page is checked on a made-up session with no sign of
  having been started by bunki. (R33)
- Nothing the step adds to the page reads by a timer of its own. (R30)
- For the page's steps: before one leaves draft, its builder looks at pictures of the
  whole window in a headless browser with made-up sessions, at 1200 by 800 and 480 by 320,
  in light and dark, new parts beside the ones not yet changed. The pull request shows
  them, and names each part with a new surface and the test that shows it draws from the
  window store. (R34, R35)
- `ui/test/answers.test.tsx`, the test of hover and pressed looks from bunki#388, renders
  every control the step adds, and each can be reached by key and shows its focus. Pairs
  hold 4.5 to 1 for text and 3 to 1 for marks in `npm run contrast`, and no text is under
  12 pixels. In the installed app's test at 480 by 320, with the step's parts showing, the
  page doesn't scroll sideways. (R34)
- Every word on the page says "session", and `ui/test/words.test.tsx` renders every new
  view.
- `docs/wireframes/visual-design/index.html` shows the step's look, and notes go on the
  page under `docs/notes/` their subject belongs to.
- Each step is read by three reviewers, once, at the final head. For steps 1, 2, 3 and 7
  one of them reads for secrets and for which files can be reached.

## Issue Outlines

### Gate: conversations-in-the-store

**Before**: Issue 1

**Condition**: step 9 of the plan in bunki#300, "keep open conversations in the store" (draft bunki#391), is on `main` with its own checks passed. Step 1 can be built on that branch before.

### Issue 1: feat(core): keep the facts of each tool call

**Repo**: tsukumogami/bunki

**Group**: call-facts

**Goal**: Give each run of calls in a conversation its list of calls, with the words, files, state, times and size of each, and nothing more of what a call was given or answered. The page ignores the new fields.

**Acceptance Criteria**:
- [ ] Before the rest is built, the ids of calls and the marks of an end are looked up by field name in the records of several versions of the harness and in one of a session that another program hosts. No session is started for it. `docs/notes/core-sessions.md` says what was found.
- [ ] `docs/notes/core-sessions.md` and the pull request say how a refusal by the host is marked in the record, both a person's (`user_reject`) and one given because nobody was there or time ran out (`config`), and what the row says for each. What no record at hand shows is named there as not known. Where a refusal leaves no mark, they say what the row reads beside bunki's own line that it was refused.
- [ ] A made-up record with one call of each kind gives the words R13 names: a described command, `git status`, `TOKEN=planted npm test`, `./run.sh`, a read, a change, a call of another tool with "planted" in a field named `description`, one with no fields, and a description of 300 characters cut to 200 with an ellipsis.
- [ ] With "planted" in a command, an input, a result and the folder of a file outside the session's, the bytes bunki-core sends for the conversation don't hold it.
- [ ] Each state in the design's table comes out of a record that says so, for calls alone and several at once: an error, a refusal by a person and by a rule, an interruption, a call sent to the background before its notice and after a notice that it completed, failed, was stopped or was killed, and a result whose end is unknown. A command with an error reads `failed` when its result arrives in the same read as the next turn.
- [ ] A call with no result is `running`, turns to `unknown` when a later turn begins, and is never `done` or `failed`. The same call stays `running` while other calls in its run end. An unknown command, which starts a turn, makes a call still at work `unknown` too, and a result that comes later gives the call the state it says.
- [ ] A run split by a permission request gives each side its own calls, in order, with none lost or shown twice. A run of 205 lists its latest 200 and says 5 came before.
- [ ] A command's files are absent, not zero. A change to files in and out of the session's folder gives the path inside it, and the bare name.
- [ ] A call has the same id after the conversation is read again from another place, and two calls with the same input have different ones.
- [ ] A result on a line over 16 MiB leaves its call without a size, and a part of the record that can't be read leaves an open call before it `unknown`.
- [ ] In an earlier part, a call whose result lies past the part's end has its state, up to 4 MiB on. One whose result lies further is `unknown`, never `running`, and one sent to the background stays `background`.
- [ ] Today's page still reads its window of the conversation every 5 seconds until it draws from the store. That repeated read, with the facts in it, stays inside the limit `TestConversationSpeed` holds now, and `docs/bunki-core.md` says that it carries them.
- [ ] With 200 turns of ten calls each, opening the conversation sends at most 100 KiB more than the same one with its facts left out. With a record of 256 MiB, a call's end is in the store within 2 seconds, on the CI runner.

**Dependencies**: None

**Type**: code

**Files**: `core/internal/transcript/callfacts.go` (new), `core/internal/transcript/callfacts_test.go` (new), `core/internal/transcript/calls.go`, `core/internal/transcript/calls_test.go`, `core/internal/transcript/transcript.go`, `core/internal/transcript/poll.go`, `core/internal/transcript/later.go`, `core/internal/transcript/later_test.go`, `core/internal/conversation/conversation.go`, `core/internal/conversation/conversation_test.go`, `core/internal/pagedata/pagedata.go`, `core/internal/store/origins.go`, `core/internal/watch/talk.go`, `core/internal/watch/talk_test.go`, `core/cmd/bunki-core/conversation_test.go`, `schema/bunki.conversation.v1.json`, `schema/bunki.feed.v1.json` (once the store's step 11 adds it), `docs/bunki-core.md`, `docs/notes/core-sessions.md`

### Gate: changes-reach-the-page-by-one-stream

**Before**: Issue 2

**Condition**: step 11 of the plan in bunki#300, "tell windows of changes over one stream", is on `main` with its own checks passed. Step 2 can be built and tested before.

### Issue 2: feat(core): read one call's text when a person asks for it

**Repo**: tsukumogami/bunki

**Group**: call-text

**Goal**: Add the route that answers with what one call was given and what it answered, or says why it can't, and let an open conversation keep its items when its record goes.

**Acceptance Criteria**:
- [ ] A command, a read, a change of two edits and a call that returned an image each give their input in labelled parts and their result as recorded. A call that's still running gives its input with `no_result`.
- [ ] A call from an earlier part, read through the conversation route, gives its text like one from the newest part.
- [ ] A result of 256 KiB comes whole. One of 2 MiB comes as its first and last 128 KiB with the number of bytes between, and neither cut falls inside a character. The same holds for an input.
- [ ] Between the read of the conversation and the request, the record is in turn removed, replaced by one with a different call at the same place, cut short, and rewritten with the call further on. The answers are `record_gone`, `not_in_record` twice, and the right text. None holds a word of the other call.
- [ ] A result kept in a file of its own is read from that file. With the file removed, changed in size, or a link, the answer is what the record holds, marked as missing its rest. A result whose text names another call's file, as a command could print, isn't given that file.
- [ ] A test plants links and `..` at each part of the path to a record and to a result's own file, and none is followed. The route takes ids and no path, and an id that isn't in the session's table reads no file. A search that stops at the limit of one read, set small for the test, answers `unreadable`.
- [ ] A record that can't be read answers `unreadable` within 10 seconds, and the same request answers with the text once it can. A request that's dropped stops the read at its next line, and twenty requests at once don't delay the conversation's own read.
- [ ] With "planted" in a command, a description and a result, and errors forced at each read, the word is in no log line, no error answer, no file bunki-core wrote and, apart from the description, which is the row's words, no line of the stream. The answer has `no-store`, and the route refuses a request without the credential, for another host or from another origin.
- [ ] While a conversation is open its record is deleted: its items and facts stay in the store with the reason beside them. When the record is replaced by another, the new one's items show.
- [ ] Kept items last while any window has the conversation open: with two windows on it, closing one keeps them, and once no window counts as having it open the store's entry and the table of calls are gone. A session that leaves the list, or is dismissed, while its conversation is open keeps its items there, marked as no longer listed. A request for the text of one of its calls gives the text while the record is there and `record_gone` when it isn't.
- [ ] With a record of 256 MiB a call's text is answered within 1 second when the record only grew, and within 10 when it was rewritten, on the CI runner.

**Dependencies**: Blocked by <<ISSUE:1>>

**Type**: code

**Files**: `core/internal/api/calls.go` (new), `core/internal/api/calls_test.go` (new), `core/internal/api/api.go`, `core/internal/transcript/calltext.go` (new), `core/internal/transcript/calltext_test.go` (new), `core/internal/transcript/callfacts.go`, `core/internal/transcript/calls.go`, `core/internal/transcript/transcript.go`, `core/internal/conversation/conversation.go`, `core/internal/fsread/fsread.go`, `core/internal/fsread/fsread_test.go`, `core/internal/watch/talk.go`, `core/internal/watch/talk_test.go`, `core/internal/pagedata/pagedata.go`, `core/cmd/bunki-core/main.go`, `core/cmd/bunki-core/conversation_test.go`, `core/tools/schemagen/main.go`, `schema/bunki.call.v1.json` (new), `docs/bunki-core.md`, `docs/notes/core-guards.md`, `docs/notes/core-sessions.md`

### Issue 3: feat(core): follow the agents a session started

**Repo**: tsukumogami/bunki

**Group**: agents

**Goal**: Keep in the store, for each open conversation, the agents its session started with how each stands, and the conversation of the one a window has open.

**Acceptance Criteria**:
- [ ] Before the rest is built, the files about agents and the notices of their ends are looked up by field name in the records of several versions of the harness, and `docs/notes/core-sessions.md` says what was found.
- [ ] A made-up session with agents that completed, failed, were stopped, were killed, are at work and have no small file lists each with the state R20 gives it, its starter and the call that started it. One whose call ended at once and that works on is `working`.
- [ ] When the notice and the finish mark disagree, the notice decides. An agent whose record grows more than 5 seconds after its newest end is `working` again, by the times in the files, also when bunki-core starts after both.
- [ ] With 205 agents the store has 200 and says 5 more. The one that's cut is never a working one while a finished one is listed, and a finished agent with a working one under it stands among the working.
- [ ] Until the starters' records have been read through the list says `reading` and gives no state. The conversation itself doesn't wait for that read, with a record of 256 MiB too.
- [ ] An agent's conversation opens at its newest part, goes back to its first item with none missing or twice, and shows every prompt it was given as asked of it, and no line of its session's. Its calls have facts, and their text comes from the route of step 2 with the agent's id, for a call in an earlier part too.
- [ ] An agent's id that isn't in the session's list and one with a slash or dots open nothing. Links and `..` are planted at each part of the path to an agent's record and to its small file, the folders included, and none is followed. A small file over 64 KiB is refused.
- [ ] With planted words in an agent's record, its small file and a notice, and errors forced at each read, none is in a log line, an error answer or a file bunki-core wrote. On the stream, one from a prompt or the agent's own text is only in the open agent's items, one from its name only where names show, and one from a command, an input or a result of the agent's calls nowhere.
- [ ] With no agents' folder the list is `none`, and `unreadable` when the record has calls that started some. One file that can't be read leaves the other agents as they were.
- [ ] A new agent, an agent's end and an item in the open agent's conversation each reach a window within 2 seconds of being recorded, on the CI runner. With no conversation open bunki-core looks at no agent's file.
- [ ] A window that has no agent open is sent no agent's conversation.

**Dependencies**: Blocked by <<ISSUE:1>>, <<ISSUE:2>>

**Type**: code

**Files**: `core/internal/transcript/agents.go` (new), `core/internal/transcript/agents_test.go` (new), `core/internal/transcript/transcript.go`, `core/internal/transcript/poll.go`, `core/internal/watch/agents.go` (new), `core/internal/watch/agents_test.go` (new), `core/internal/watch/talk.go`, `core/internal/watch/open.go`, `core/internal/watch/open_test.go`, `core/internal/watch/cost_test.go`, `core/internal/conversation/conversation.go`, `core/internal/api/calls.go`, `core/internal/api/calls_test.go`, `core/internal/api/feed.go`, `core/internal/api/feed_test.go`, `core/internal/api/api.go`, `core/internal/pagedata/pagedata.go`, `core/internal/store/store.go`, `core/internal/store/reader.go`, `core/internal/store/reader_test.go`, `core/internal/store/values.go`, `core/internal/store/origins.go`, `core/internal/store/origins_test.go`, `core/cmd/bunki-core/main.go`, `core/cmd/bunki-core/feed_test.go`, `core/tools/schemagen/main.go`, `schema/bunki.feed.v1.json`, `docs/bunki-core.md`, `docs/notes/core-sessions.md`, `docs/notes/core-guards.md`

### Gate: conversation-draws-from-the-store

**Before**: Issue 4

**Condition**: step 17 of the plan in bunki#300, "draw the open conversation from the store", is on `main` with its own checks passed. So is bunki#388, which brings `ui/test/answers.test.tsx`.

### Issue 4: feat(ui): put the newest message at the bottom, above the message box

**Repo**: tsukumogami/bunki

**Group**: reading-order

**Goal**: Show the conversation oldest first and open it at its newest end, with the message box fixed under it and what waits on the person between the two. Shapes, colours and words of what's there stay.

**Acceptance Criteria**:
- [ ] A session of 25 turns opens with its last message directly above the box and its first at the top once scrolled there. The box is at the same place at five scroll positions and as items, a permission request, a question and a notice arrive. (R1, R2)
- [ ] At the newest end the view follows what arrives. Scrolled up, with ten items, a request and a question arriving, the line being read moves by less than a pixel, and "Newest messages" shows, then reads "Waiting on you", and goes to the end. The page tests can't measure pixels, so this one runs in the installed app's test. (R3)
- [ ] A record of 500 items is walked back from the button at the top to its first with none missing or twice, and the line being read stays put at each load, also when an item arrives during one. (R4)
- [ ] A permission's outcome, a part left out, an unknown command and a session no longer listed keep today's words, each at its place in the order. A request, a question and a hand-off notice stand after the newest message. (R8)
- [ ] Every test of the permission card, the question card and the message box passes with its expectations of words, keys and dropped clicks as they were. A click sent just after a request arrives under the pointer answers nothing. (R32)
- [ ] With the record deleted, and in a second case made unreadable, while the conversation is open, its messages stay with today's sentence after them. Opened after that, when no window had it open, the sentence stands alone. (R17)
- [ ] The box takes the keys it took before, a growing draft pushes the conversation and not itself out of view, and at 480 by 320 at least one line of the conversation shows above it.
- [ ] `read-a-conversation` and `read-back-to-the-start` say the new order in `docs/window-list.md`, and "Newest messages" has an entry.

**Dependencies**: None

**Type**: code

**Files**: `ui/src/Conversation.tsx`, `ui/src/conversationOrder.ts`, `ui/src/MessageBox.tsx`, `ui/src/cardPlace.tsx`, `ui/src/App.tsx`, `ui/src/styles.css`, `ui/test/order.test.tsx`, `ui/test/earlier.test.tsx`, `ui/test/scrollend.test.tsx`, `ui/test/newest.test.tsx` (new), `ui/test/misclick.test.tsx`, `ui/test/boxplace.test.tsx` (once bunki#261 adds it), `ui/test/answers.test.tsx`, `ui/test/words.test.tsx`, `desktop/test/installed.test.mjs`, `docs/window-list.md`, `docs/wireframes/visual-design/index.html`, `docs/notes/ui-views.md`

### Gate: raised-sheet

**Before**: Issue 5

**Condition**: step 6 of the plan in bunki#377, "set the conversation on a raised sheet", is on `main` with its own checks passed. Its earlier steps, the frame among them, are then there too.

### Issue 5: feat(ui): give a conversation its look

**Repo**: tsukumogami/bunki

**Group**: conversation-look

**Goal**: Set the person's messages apart from the agent's by side, shape and shade, keep prose to a readable width, replace machine times by days and times, and move Remove session and showing tool calls into a menu in the header.

**Acceptance Criteria**:
- [ ] The person's message is at the right, in its own shade, with three round corners and one squared, and shows line breaks, markup and links as typed. The agent's is at the left with no shape, formatted as before. (R5)
- [ ] A search of the visible text finds none of today's labels for kinds of message, and no time in machine form, in the step line above the messages too, whose words are otherwise as they were. The accessibility tree names who wrote each message. (R5, R7)
- [ ] On a window 2,560 wide no line of prose is wider than 700 pixels at 15-pixel text. A table of 40 columns and a long line of code scroll in themselves, and at 480 by 320 nothing else scrolls sideways. (R6)
- [ ] Messages on three dates have three day headings in the words of R7, one of them last year's. With the clock moved past midnight "Today" becomes "Yesterday" without a read. Across a change to summer time the day is the computer's own. (R7)
- [ ] A message's time and Copy show on hover and on focus and nothing changes place. Copy gives the text as written, not as formatted, and says that it did. (R7)
- [ ] The header's menu has today's "tool calls" choice, with Ctrl+O doing the same, and Remove session, which asks its question and can be answered as before. It opens, moves and closes by key, and closes with Escape without closing anything else. (R14)
- [ ] The entries for reading a conversation, showing tool calls and removing a session are changed, and Copy and the days have one.

**Dependencies**: Blocked by <<ISSUE:4>>

**Type**: code

**Files**: `ui/src/Item.tsx` (new), `ui/src/when.ts` (new), `ui/src/StepLine.tsx`, `ui/test/steps.test.tsx`, `ui/src/Conversation.tsx`, `ui/src/Menu.tsx`, `ui/src/markdown.tsx`, `ui/src/styles.css`, `ui/src/tokens.css`, `ui/contrast.json`, `ui/test/look.test.tsx` (new), `ui/test/when.test.ts` (new), `ui/test/markdown.test.tsx`, `ui/test/tools.test.tsx`, `ui/test/remove.test.tsx`, `ui/test/removeclicks.test.tsx`, `ui/test/answers.test.tsx`, `ui/test/words.test.tsx`, `desktop/test/installed.test.mjs`, `docs/window-list.md`, `docs/wireframes/visual-design/index.html`, `docs/notes/ui-views.md`, `docs/notes/ui-look.md`

### Issue 6: feat(ui): show what the agent ran and what it's doing now

**Repo**: tsukumogami/bunki

**Group**: call-rows

**Goal**: Replace the line that counts tool calls by a row for each, joined where they read or change files, and end a working session's conversation with a line that says what it's doing and for how long.

**Acceptance Criteria**:
- [ ] Rows for a command with a description and one without, a failed one, four reads in a row of which one failed, three changes to two files, a refused call, an interrupted one, one sent to the background and an agent's start read as R10, R11 and R13 say. The reads share a row with "1 failed", a message between two reads parts them, and an agent's start shares with nothing.
- [ ] A shared row reads "Running" while one of its calls runs, and "1 failed, 1 refused" when that's how two of them ended. (R11)
- [ ] A run of six rows shows them all, and one of seven its last five and "Show 2 earlier". (R10)
- [ ] When the record of an open conversation goes, its rows stay with their words, before the sentence for that. (R17)
- [ ] A run of 30 rows shows its last five and "Show 25 earlier", which opens the rest without moving the line being read and then offers to hide them. A run with calls left out says how many came before.
- [ ] A call with no result reads "Running" while the session is Working or Waiting on you. In the same draw that shows the session in any other state it reads "Can't tell how it ended". So it does when the stream is lost. (R12)
- [ ] With one call running for 40 seconds the last line gives its words and "40 seconds so far", and counts on without a read and without another part redrawing. With three it gives the last started and "and 2 more", and with none "Working". Once the session waits on the person or its turn ends the line is gone. A call sent to the background isn't counted. (R9)
- [ ] Rows show when a conversation is opened. "Hide what it ran" in the menu and Ctrl+O hide and show them, and the working line, a permission request and a question stay. (R14)
- [ ] Rows are plain text: none takes the focus, changes under the pointer or has a button's role, except "Show 25 earlier".
- [ ] A row's words with markup in them show as typed. (R18)
- [ ] By the count of redraws in `ui/src/redraws.ts`, a call's end redraws its own run and the working line and nothing else, in a conversation of 200 turns of ten calls each.
- [ ] `show-tool-calls` says that rows show at first, and the working line and a long run's earlier rows have entries.

**Dependencies**: Blocked by <<ISSUE:1>>, <<ISSUE:5>>

**Type**: code

**Files**: `ui/src/rows.ts` (new), `ui/src/Rows.tsx` (new), `ui/src/WorkingLine.tsx` (new), `ui/src/Item.tsx`, `ui/src/Conversation.tsx`, `ui/src/when.ts`, `ui/src/types.ts`, `ui/src/styles.css`, `ui/contrast.json`, `ui/test/callrows.test.ts` (new), `ui/test/callrowsview.test.tsx` (new), `ui/test/workingline.test.tsx` (new), `ui/test/tools.test.tsx`, `ui/test/answers.test.tsx`, `ui/test/words.test.tsx`, `docs/window-list.md`, `docs/wireframes/visual-design/index.html`, `docs/notes/ui-views.md`

### Issue 7: feat(ui): open a call's output in a pane beside the conversation

**Repo**: tsukumogami/bunki

**Group**: pane-and-output

**Goal**: Add the pane at the conversation's right, with its button in the title bar, its edge to drag and its enlarging, and let a press on a row show there what was run and what it answered.

**Acceptance Criteria**:
- [ ] Pressing a row, or Enter on it, opens the pane with the whole command and its result. A result of 2 MiB shows its two ends and how much is between, a change shows the lines taken out and put in, an image is named, and a shared row lists its calls, each openable. An agent's row gives what it was asked and what it answered, until step 8. (R15)
- [ ] Opened on a running call the pane shows what was run and that it's running, and the result within 2 seconds of its being recorded, with no press and one read. (R16)
- [ ] For each answer of step 2's route the pane gives R17's sentence, and the row keeps its words and state. "Try again" shows the text once it can be read. An answer that arrives after another row, or another session, was opened isn't shown. (R17)
- [ ] With a planted word in a command, a description and an output, and errors forced in the page and in the app, it's in no window title, address, notification, browser storage, error report or app log. After a second output is opened, the pane is folded or another session is chosen, the first one's word is nowhere in the page. Markup, links and terminal codes show as typed. (R18)
- [ ] With an output open in one session, choosing a second shows nothing of the first, and coming back shows it again. On every other screen the pane and its button are gone. A workspace opened for the first time has the pane folded, and a pane with nothing opened says so in one sentence. (R22)
- [ ] The pane is 352 wide at first, drags to 320 and no narrower, and stops with the conversation at 400. The arrow keys do the same. In the installed app the lines rewrap before the pointer is let go, and the line being read stays in view. (R23)
- [ ] The title bar's button folds the pane, the conversation takes its room, and at the same spot it brings the pane back, over the conversation where there's no room beside it. Enlarged, the pane has the conversation's room, and "Back to the conversation" or Escape gives back both widths and the place being read. (R24)
- [ ] Beside the conversation the pane has the panel's surface, the same as the left column's, with no edge line, corners or shadow of its own. Enlarged, and laid over for lack of room, it has the raised sheet's surface, edge line, corners and shadow, and there's no other sheet. Its rows take the hover and pressed colours of the surface they're on. A test in the installed app reads the drawn colours, those of a row under the pointer and pressed among them, and the edge, corners and shadow in each of the three places, in light and dark, and again after going back. The pull request shows pictures of all six. (R24)
- [ ] `frameOf` is still one pure function. A table of widths, choices and what's shown gives R25's order for narrowing and widening, and the conversation is never under 400 while something beside it can give way. An output opened at 900 wide with the list open lies over the conversation, and moves beside it when the window gets wide enough. (R25)
- [ ] Two workspaces left with different panes find them after a quit and a new start. One quit while folded for lack of room, laid over or enlarged comes back beside. A field of the stored state that this version doesn't know is still there afterwards. The call that was open isn't opened again, and nothing about it is in the stored state. (R26)
- [ ] For 700 milliseconds after the pane opens, folds or changes width in one step, by the person or by a narrower window, a click or Enter on a row, on a permission request's buttons or on the list does nothing. The button that did it works at once, and a drag isn't held up. A permission request that comes back into view when an enlarged or laid-over pane closes takes no press for as long, a second press at the spot of the button that closed it included. (R32)
- [ ] Over a minute with the pane open and nothing changing the page asks for no session content, apart from today's read of the step line while step 19 of the plan in bunki#300 isn't in. (R30)
- [ ] Opening an output, the pane's width, folding and enlarging have entries in `docs/window-list.md`.

**Dependencies**: Blocked by <<ISSUE:2>>, <<ISSUE:6>>

**Type**: code

**Files**: `ui/src/Pane.tsx` (new), `ui/src/OutputTab.tsx` (new), `ui/src/output.ts` (new), `ui/src/frame.ts`, `ui/src/Frame.tsx`, `ui/src/settle.tsx`, `ui/src/Icon.tsx`, `ui/src/Rows.tsx`, `ui/src/Conversation.tsx`, `ui/src/conversationOrder.ts`, `ui/src/App.tsx`, `ui/src/api.ts`, `ui/src/types.ts`, `ui/src/styles.css`, `ui/src/tokens.css`, `ui/contrast.json`, `desktop/src/shared/titlebar.ts`, `ui/test/frame.test.ts`, `ui/test/pane.test.tsx` (new), `ui/test/output.test.tsx` (new), `ui/test/settle.test.tsx`, `ui/test/callrowsview.test.tsx`, `ui/test/answers.test.tsx`, `ui/test/words.test.tsx`, `desktop/test/installed.test.mjs`, `docs/window-list.md`, `docs/wireframes/visual-design/index.html`, `docs/notes/ui-views.md`, `docs/notes/desktop-windows.md`

### Issue 8: feat(ui): follow a session's agents in the pane

**Repo**: tsukumogami/bunki

**Group**: agents-tab

**Goal**: Add the Agents tab, with the list of a session's agents and the conversation of the one that's opened, while the main conversation stays where it was.

**Acceptance Criteria**:
- [ ] A session with 205 agents, some started by others, lists 200 in R19's order, each under its starter, and says "5 more". Each state shows by a shape and a word. (R19, R20)
- [ ] A session that started no agents says "This session has started no agents." (R22)
- [ ] An agent's row in the conversation gives its name and its own state, not the call's, and opens the agent here, no longer in Output. Until the list is read the row and the tab say so and give no state. (R19)
- [ ] An agent with no end on record turns from Working to "Can't tell" in the draw that shows its session no longer Working or Waiting on you. (R20)
- [ ] Opened from the list and from its row, an agent shows "All agents", its name and state, "Asked by" with who started it, or only what it was asked when that isn't known, and its conversation in the look of steps 5 and 6. A new item shows within 2 seconds, earlier ones load back to the first, and the main conversation's place doesn't move. (R21)
- [ ] There's no message box in the pane, and its last line says to write in the conversation. While the agent is Working its running call reads "Running" and it has its own working line. (R21)
- [ ] A call in an agent's conversation opens in Output, and going back to Agents shows the same agent at the same place. Ctrl+O and the menu hide and show rows in both conversations. (R14, R15)
- [ ] The selected tab has the panel's selected colour beside the conversation, and the accent's tint when the pane is enlarged or laid over, in light and dark. This and step 9 both hold it, since either can bring the first row of tabs. (R24)
- [ ] The two tabs can be moved between by key, the tab is found again after a quit, and choosing another session shows that one's own agent or list. (R22, R26, R34)
- [ ] With the agents' folder missing, one file unreadable and an agent whose record is gone, the tab says so in a sentence, and the conversation still reads. (R33)
- [ ] After a switch from Output to Agents the output's text is nowhere in the page. An answer for a call of one agent that arrives after another agent was opened isn't shown. (R17, R18)
- [ ] Over a minute with an agent open and nothing changing the page asks for no session content, apart from the step line's read as in step 7. (R30)
- [ ] Following an agent has entries in `docs/window-list.md`.

**Dependencies**: Blocked by <<ISSUE:3>>, <<ISSUE:7>>

**Type**: code

**Files**: `ui/src/AgentsTab.tsx` (new), `ui/src/agents.ts` (new), `ui/src/Pane.tsx`, `ui/src/Rows.tsx`, `ui/src/rows.ts`, `ui/src/WorkingLine.tsx`, `ui/src/Conversation.tsx`, `ui/src/Item.tsx`, `ui/src/Mark.tsx`, `ui/src/store.ts`, `ui/src/feed/client.ts`, `ui/src/feed/hub.ts`, `ui/src/App.tsx`, `ui/src/types.ts`, `ui/src/styles.css`, `ui/contrast.json`, `ui/test/agentstab.test.tsx` (new), `ui/test/agents.test.ts` (new), `ui/test/pane.test.tsx`, `ui/test/callrowsview.test.tsx`, `ui/test/feedclient.test.ts`, `ui/test/hub.test.ts`, `ui/test/answers.test.tsx`, `ui/test/words.test.tsx`, `desktop/test/installed.test.mjs`, `docs/window-list.md`, `docs/wireframes/visual-design/index.html`, `docs/notes/ui-views.md`

### Gate: step-line-draws-from-the-store

**Before**: Issue 9

**Condition**: step 19 of the plan in bunki#300, "draw the workflow step line from the store", is on `main` with its own checks passed.

### Issue 9: feat(ui): move a workflow's steps into the pane

**Repo**: tsukumogami/bunki

**Group**: steps-tab

**Goal**: Put the workflow's step history in a Steps tab, name the current step in the header after the session's state, and take the step line from above the messages.

**Acceptance Criteria**:
- [ ] Every case that `ui/test/steps.test.tsx` holds today shows in the tab in the same words, with times as R7 gives them, the history and each reason it can't be read among them. (R27)
- [ ] The header names the current step after the state, and when it can't be read says so as the line did. With a long name and at 480 wide the name of the session and its state stay whole and the step is cut. (R27)
- [ ] Nothing of the workflow is above the messages, and the room it had goes to them.
- [ ] A session with no workflow says so in the tab and has nothing after its state. A step that changes while the tab is open changes there and in the header in one draw, with no read of the page's own. (R22, R30)
- [ ] After a switch from Output to Steps the output's text is nowhere in the page. Over a minute with this tab open and nothing changing the page asks for no session content at all. (R18, R30)
- [ ] The tab stands beside those that are there, works by key, and is found again after a quit. (R26)
- [ ] The selected tab has the panel's selected colour beside the conversation, and the accent's tint when the pane is enlarged or laid over, in light and dark. This and step 8 both hold it, since either can bring the first row of tabs. (R24)
- [ ] `follow-workflow-steps` says where the steps are now.

**Dependencies**: Blocked by <<ISSUE:7>>

**Type**: code

**Files**: `ui/src/StepLine.tsx`, `ui/src/StepsTab.tsx` (new), `ui/src/Pane.tsx`, `ui/src/Conversation.tsx`, `ui/src/App.tsx`, `ui/src/styles.css`, `ui/contrast.json`, `ui/test/steps.test.tsx`, `ui/test/pane.test.tsx`, `ui/test/answers.test.tsx`, `ui/test/words.test.tsx`, `desktop/test/installed.test.mjs`, `docs/window-list.md`, `docs/wireframes/visual-design/index.html`, `docs/notes/ui-views.md`

### Issue 10: feat(ui): give the conversation the whole window with one button

**Repo**: tsukumogami/bunki

**Group**: expand

**Goal**: Add the button in the conversation's header that folds the sessions list to its bar and the pane away, and brings back what was there, and finish the work with a walk on real sessions. The owner compares after the release.

**Acceptance Criteria**:
- [ ] With list and pane open a press folds both, the count of what waits stays in sight, and a second press opens both at their widths. (R28)
- [ ] With the pane folded by hand and then the list, it offers to go back, and a press opens the list alone. In the other order it opens the pane alone. In a window opened with both folded a press opens the list. (R28)
- [ ] When the last arrangement has only a part with no room now, a press brings back the list if it has room. (R28)
- [ ] Narrowed until neither has room there's no button, and widened again there is. A table of widths and choices shows that the button is there exactly when pressing it would change what `frameOf` answers and the pane is neither enlarged nor laid over the conversation. (R29)
- [ ] After expanding, opening an output or an agent opens the pane with the list still folded, and the button offers to expand again. (R29)
- [ ] After expanding and quitting, the window opens as it was left, and the button offers to go back. (R26)
- [ ] The guard of 700 milliseconds holds after each press, and the button itself works throughout. (R32)
- [ ] The button's words, its key and its state are read out by a screen reader. The button has an entry in `docs/window-list.md`.
- [ ] The acceptance criteria of `docs/prds/PRD-window-chat.md` are gone through one by one on the finished window, all but the owner's sign-off, and the pull request says where each is shown.
- [ ] Someone other than the builder walks through every line of "What shows that it's done" but the owner's in the installed app, on two real sessions of 20 turns or more that started agents, one started by bunki and one not, and finds the same on both. The pull request says only that it was done and what was found wrong, and shows nothing of the sessions. (R33)
- [ ] After the release that holds this step, the repository's owner compares the window with the accepted drawing and with what they asked for, in light and dark, and accepts it. This one is still open when the pull request merges. An issue in this repository holds it from then on, and the work isn't done until it's closed.

**Dependencies**: Blocked by <<ISSUE:8>>, <<ISSUE:9>>

**Type**: code

**Files**: `ui/src/frame.ts`, `ui/src/Frame.tsx`, `ui/src/Conversation.tsx`, `ui/src/Icon.tsx`, `ui/src/settle.tsx`, `ui/src/styles.css`, `ui/contrast.json`, `ui/test/frame.test.ts`, `ui/test/expand.test.tsx` (new), `ui/test/answers.test.tsx`, `ui/test/words.test.tsx`, `desktop/test/installed.test.mjs`, `docs/window-list.md`, `docs/wireframes/visual-design/index.html`, `docs/notes/ui-views.md`

## Dependency Graph

```mermaid
graph TD
    G1{{"store step 9 on main"}}
    I1["#1: the facts of calls"]
    I2["#2: a call's text"]
    G2{{"store step 11 on main"}}
    I3["#3: a session's agents"]
    G3{{"store step 17 and bunki#388 on main"}}
    I4["#4: newest at the bottom"]
    G4{{"rail step 6 on main"}}
    I5["#5: the look"]
    I6["#6: rows and the working line"]
    I7["#7: the pane and Output"]
    I8["#8: the Agents tab"]
    G5{{"store step 19 on main"}}
    I9["#9: the Steps tab"]
    I10["#10: the expand button"]

    G1 --> I1
    I1 --> I2
    G2 --> I2
    I1 --> I3
    I2 --> I3
    G3 --> I4
    I4 --> I5
    G4 --> I5
    I1 --> I6
    I5 --> I6
    I2 --> I7
    I6 --> I7
    I3 --> I8
    I7 --> I8
    I7 --> I9
    G5 --> I9
    I8 --> I10
    I9 --> I10

    class I1,I2,I3,I4,I5,I6,I7,I8,I9,I10 blocked
```

**Legend**: a blocked step waits on another step or a gate. Step 1 waits on a gate alone,
and can be built on that gate's branch today.

## Implementation Sequence

**In bunki-core, early**: 1, then 2, then 3. They're one line because all three change how
`watch/talk.go` reads a record, and 3 answers for an agent's calls through the route that
2 brings. 1 merges after the store's step 9, 2 and 3 after its step 11. The page doesn't
change, so nothing else holds them.

**On the page, once the conversation draws from the store**: 4. It needs none of the
core's steps, and of other page work only what its gate names.

**Once the raised sheet is on `main`**: 5, 6 and 7, one after the other. 8 and 9 can then
be built side by side, and whichever lands second refreshes `docs/window-list.md` again. 10
is last.

The longest line is 4, 5, 6, 7, 8, 10. Before starting a step, read the open pull requests
for ones that touch its files, and settle the order with whoever has them. The store's
steps 18 and 20 change `Conversation.tsx` and `MessageBox.tsx` too, and the coming work on
the message box starts from the place step 4 gives it.

| After | What a person sees |
|-------|--------------------|
| 1, 2 and 3 | today's window |
| 4 | the conversation in reading order, with the box under it, in today's look |
| 5 | messages that differ by who wrote them, in a readable column, with days and times |
| 6 | what the session ran, and what it's doing now |
| 7 | the output of any of it, beside the conversation |
| 8 | the agents too, each with its conversation |
| 9 | the workflow's steps beside the conversation, and nothing above the messages |
| 10 | the finished window |

### What shows that it's done

Each line is something a person can see or a test can show, with the requirement that asks
for it and the step that brings it.

| What's shown | Requirements | Steps |
|--------------|--------------|-------|
| Once it's released, the owner compares the window with the accepted drawing and with what they asked for, and accepts it | R1 to R29 | 10 |
| A conversation of 20 turns or more reads from its first message at the top to its newest directly above the box. The box stays in place at every scroll position. No line of prose is wider than about a hundred characters | R1, R2, R6 | 4, 5 |
| The person's messages stand apart from the agent's, with no visible label for a kind of message and no time in machine form | R5, R7 | 5 |
| While the session works a line says what it's doing. A call that ended opens from its row, and shows what was run or which file it touched, and the result | R9 to R17 | 1, 2, 6, 7 |
| The agents a session started are listed with how each stands. One opens in the pane at the right while the main conversation stays in place | R19 to R21 | 3, 8 |
| The pane's edge drags, the conversation rewraps during the drag, and neither gets too narrow to read. Folding the pane gives the conversation its width. Quitting and reopening finds it open or folded, at the width and on the tab it was left | R22 to R26 | 7 |
| The button in the header folds the pane, and the list to its bar with the count in sight, and a press brings both back | R28 | 10 |
| With both folded by hand the button offers to go back, and a press brings the last arrangement that had one of them. In a window opened with both folded it brings back the list | R28 | 10 |
| In a window too narrow for either there's no button, and widening it brings the button back | R25, R29 | 7, 10 |
| After expanding, opening an agent or an output opens the pane, and the button offers to expand again | R29 | 10 |
| All of it on a session bunki didn't start | R33 | every step, and the walk in 10 |

What's left of the requirements: R3 and R4 come with step 4, R8 with 4, R18 with 1, 2, 6
and 7, R27 with 9, and R30 to R32, R34 and R35 with every step they touch.
