---
schema: prd/v1
status: In Progress
problem: |
  Someone who opens a session in bunki can't easily read what was asked and
  answered, and can't see what the agent did. The conversation runs newest
  first under labels and machine-form times, a run of tool calls is a number,
  and the session's own agents don't show at all, so people check a session's
  work in a terminal.
goals: |
  A conversation reads from top to bottom like any chat, with the message box
  always in one place. A person sees what the agent is doing now and what each
  step did, and opens an agent, a step's full output or the workflow's steps
  beside the conversation, in a pane they size and put away. It holds for a
  session bunki didn't start.
motivating_context: |
  The window's one record of what it shows is being built, and with it the page
  stops asking for the conversation on a timer. That is the first moment the
  conversation can be drawn afresh without what a person reads moving under them.
absorbed:
  - docs/briefs/BRIEF-window-chat.md
---

# PRD: a conversation that reads as a conversation, with its detail beside it

## Status

In Progress

Absorbed [BRIEF-window-chat](docs/briefs/BRIEF-window-chat.md); carried in Absorbed Brief.

## Absorbed Brief

**Why this feature.** Someone who opens a session wants to know what was asked, what the
agent answered and what it did in between, and bunki makes each hard to get: the
conversation reads backwards, nothing tells the person's words from the agent's at a
glance, what the agent did is a number, the workflow's steps push the messages down, and
the session's own agents don't show. So people leave the window for a terminal, and the
window can't replace it.

**What a person gets.** They read a session from top to bottom, with the message box
always in one place, and see what the agent is working on. What matters opens beside the
conversation, which stays where it was, and goes away when they're done with it. The user
stories below are the brief's five journeys: catching up after an hour away, checking a
result that looks wrong, following an agent, making room to read, and opening a session
whose detail is gone.

**Where its edges are.** In: the conversation's order and look, what the agent does, a
session's own agents, the side pane and the button that makes room. Out: what Out of Scope
lists.

## Problem Statement

A person opens a session in bunki to learn what was asked, what the agent answered and
what it did in between. The conversation shows the newest entry at the top, with the
message box above it, so following an exchange means reading up the page. Every entry
carries a label naming its kind and a time written for a machine, and on a wide window a
line of prose runs the whole width.

What the agent did is close to invisible. A run of tool calls shows as a number and the
tools' names. Which command ran, which file changed, whether it worked and what it printed
are in the session's record, but bunki doesn't show them. A session often hands work to
agents of its own, and each of those is one more tool call in the count. The workflow's
step history opens above the first message and pushes the conversation down.

So checking a session's work means going to a terminal.

## Goals

- A person reads a session the way they read any chat, and never loses their place in it.
- They can tell what the agent is doing now without asking it.
- They can check any single thing it did, down to what it printed.
- They can follow the session's own agents.
- Detail is on the screen only while they want it.
- bunki never shows one thing as another: where it can't tell, it says so.

## User Stories

- As a developer coming back to a session, I want to land at the newest message and read
  back to where I left off, so that new messages don't make me lose my place.
- As a developer reviewing an agent's claim that the tests pass, I want to open the row of
  that test run beside the claim, so that I can agree or object without a terminal.
- As a developer whose session handed work to two agents, I want to see how each stands
  and read the one still working, so that I know what's left.
- As a developer on a small screen, I want one press to give the conversation all the
  width and another to bring everything back, so that I can read a long answer.
- As a developer looking for an old decision, I want to be told when a step's output is no
  longer there, so that I don't take something else for it.
- As someone using the keyboard or a screen reader, I want to reach every row, tab and
  edge and to hear who wrote each message, so that the new look costs me nothing.

## Requirements

"Working", "Waiting on you" and the other states are the ones the sessions list uses. "The
page" is what the window draws.

### Reading

- **R1.** The oldest message is at the top and the newest at the bottom, directly above
  the message box. A conversation opens at its newest end.
- **R2.** The message box stays at the bottom of the conversation however far the person
  scrolls and whatever arrives. Its words, its keys and what it does are as they are
  today.
- **R3.** With the newest end in view, the conversation follows what arrives. Scrolled
  further up, the line being read stays where it is, and a "Newest messages" button over
  the conversation's lower edge goes to the end. The button says "Waiting on you" instead
  while a permission request or a question is out of view below.
- **R4.** "Earlier messages", at the top, brings in the part before, back to the first
  message, with nothing missing or shown twice, and what is being read doesn't move.
- **R5.** The person's messages stand at the right in a rounded shape of their own shade
  with one squared corner, as they were typed. The agent's text stands at the left with no
  shape round it, formatted as today. Nothing visible names a kind of message; a screen
  reader hears who wrote each.
- **R6.** No line of prose is wider than 700 pixels at 15-pixel text, about a hundred
  characters, however wide the window. A wide table or code block scrolls inside the
  column.
- **R7.** The first message of a day has the day and time above it: "Today, 9:12",
  "Yesterday, 9:12", then "12 March, 9:12", with the year when it isn't this one. Each
  message's time, and a Copy button for its text, show when the pointer is on it or the
  focus is in it, in room that's always kept for them. No time is in machine form.
- **R8.** Everything else the conversation says today (a permission request's outcome, a
  part left out, a command the workspace doesn't have, a session no longer listed) keeps
  its words and its place in the order. A permission request, a question and a hand-off
  notice show after the newest message, above the box.

### What the agent does

- **R9.** While the session is Working, one line after the newest message says what it's
  doing: the words of the call that started last and how long it has run, as "Run the
  import tests, 40 seconds so far", with "and 2 more" when others run too, or "Working"
  when no call is running. In any other state, Waiting on you among them, there's no such
  line.
- **R10.** Each tool call has a row where it happened. Calls next to each other, with no
  message between, share a row when they all read files, "Read 4 files", or all change
  files, "Changed reader/rows, 2 files": the deepest folder they share, then how many
  different files. A run of calls with more than six rows shows its last five and "Show 25
  earlier", which opens the others in place and then offers to hide them.
- **R11.** A row says how its call stands: "Running"; "Sent to the background", until the
  record says how that ended; "Failed" when the result is an error; "Refused" when a
  person or a rule said no to it; "Didn't finish" when the record says it was stopped; or
  "Can't tell how it ended". A call that ended without an error says nothing more. A
  shared row says "Running" while any of its calls runs, and otherwise how many didn't end
  well, each kind with its count, as "1 failed" or "1 failed, 1 refused", since there
  bunki counted them itself.
- **R12.** Only a result, or a notice of the end of something sent to the background, says
  how a call ended. A call with neither is running while its session is Working or Waiting
  on you and no later turn has begun. Otherwise it reads "Can't tell how it ended", from
  the moment the window shows the session in another state. A result that says only that
  the call was sent to the background isn't its end, and such a call isn't counted as
  running.
- **R13.** A row's words are, in this order: for a command or the start of an agent, the
  agent's own description of it, exactly as written; for a call that reads or changes one
  file, "Read" or "Changed" and the file; for a command, "Ran" and the command's first
  word, or "Ran a command" when that word isn't a plain program name; and otherwise "Used"
  and the tool's name. Words over 200 characters are cut and end in an ellipsis. Apart
  from that first word a row never holds a command's text or its arguments. A file inside
  the session's folder shows by its path there, and any other by its name alone.
- **R14.** The rows show when a conversation is opened. "Hide what it ran" in the header's
  menu, and Ctrl+O, hide them and bring them back, in an agent's conversation too. Hiding
  them never hides a permission request, a question or the line of R9. Remove session is
  in the same menu.

### A call's output

- **R15.** Opening a row shows, in the pane, everything that was run or changed and the
  result's text, up to 256 KiB of each. Of anything longer it shows the first and last 128
  KiB and says between them how much was left out. An image is named, not drawn. A changed
  file shows the lines taken out and put in. A shared row lists its calls, each openable.
- **R16.** bunki keeps the facts of a call (its words, files, state, times and the size of
  its result) and reads the text only for a row a person opened. For a call still running
  the pane says so and shows what was run. When the stream says the call ended, the page
  reads the result once and shows it, within 2 seconds of the end. The text itself never
  travels on the stream. What an agent was asked and what it answered are messages of its
  own conversation, and reach a window that has that conversation open as messages do.
- **R17.** The pane never shows one call's text as another's. When the text can't be had,
  it says which of these holds, and the row keeps its words and state:
  - the record is gone: "This session's record is no longer on this computer, so the
    output can't be shown."
  - the record is there without the call, because it was replaced or cut short: "This
    output is no longer in the session's record."
  - the record names output kept in a file of its own that is gone or has another size: what
    the record itself holds, and "The rest of this output is no longer on this computer."
  - reading failed: "bunki couldn't read this output.", with "Try again".

  A conversation that's open when its record goes keeps its messages and rows, with
  today's sentence after them. When a record is replaced by another, the conversation
  shows the new one's, and an open output keeps its row's words and state in the pane.
- **R18.** A call's command, input and output stay on the computer, and leave bunki-core
  only as the answer for a call a person opened, or as the messages of an agent they
  opened (R16). They're in no log, no notification, no crash or error report, no window
  title or address, and no file or storage of bunki's. The words of a row are in none of
  those either. The page forgets a call's text once the pane shows something else, is
  folded or belongs to another conversation. It remembers, until the window closes, which
  call was open, and reads it again when that comes back in view. A call's text in the
  pane is shown as plain text, so nothing in it becomes a link, formatting or a picture.

### The session's own agents

- **R19.** The pane's Agents tab lists the agents the session started and those they
  started in turn, each under its starter when that's known. Among those with the same
  starter the working ones come first, then the latest started, and one counts as working
  here while any agent below it is. Up to 200 show, and a line says how many more there
  are. The call that started an agent has one row in the conversation, never shared, with
  the agent's name and the agent's state in place of the call's. It opens the agent.
- **R20.** An agent is Working, Finished, Failed, Stopped or Can't tell, by a shape and a
  word, worked out from the agent's own files, what its starter was told of it, and the
  result of the call that started it only when that call waited for the agent. An agent
  with no end on record is Working while its session is Working or Waiting on you, and
  otherwise Can't tell. Stopped is for one the record says was stopped.
- **R21.** Opening an agent, from the list or its row, shows in the pane its name and
  state, a way back to all agents, "Asked by" and the name of the session or agent that
  started it with what it was asked, or only what it was asked when the starter isn't
  known, and its conversation in the look of R5 to R14, which grows while it works and
  goes back to its start. There the agent's own state stands for the session's in R9 and
  R12. It has no message box; a line at its end says to write in the conversation. The
  main conversation stays where it was.

### The pane

- **R22.** The pane stands at the right of a conversation, with the tabs Agents, Output
  and Steps, and goes away on any other screen. What it shows is always of the
  conversation beside it: choosing another session shows what was last open for that one,
  or the tab with nothing opened. A workspace opened for the first time has the pane
  folded. Each tab with nothing to show says why in one sentence.
- **R23.** It's 352 pixels wide at first. Its edge can be dragged, or moved with the arrow
  keys, down to 320 and up to where the conversation would be under 400. The conversation
  rewraps during the drag, and the line being read stays in view.
- **R24.** One button in the title bar, at one spot, folds the pane, whose room the
  conversation takes, and brings it back. Where the pane has no room, bringing it back
  lays it over the conversation as R25 says. A button in the pane enlarges it over the
  conversation's room, and "Back to the conversation" ends that. Beside the conversation
  the pane has the panel's surface, so that it and the left column read as one panel with
  the conversation raised on it. Enlarged, or laid over the conversation, the pane is what's
  raised: it has the conversation's sheet, with its colour, corners and shadow.
- **R25.** The conversation is never under 400 while something beside it can give way.
  First the pane narrows, down to 320, then it folds, then the sessions list folds. Each
  comes back when there's room, the pane at the width the person gave it, unless the
  person had folded it. Opening something where the pane has no room lays the pane over
  the conversation until the person goes back; if the window gets wide enough meanwhile,
  the pane moves beside it.
- **R26.** Quitting and reopening finds the pane open or folded, as wide and on the same
  tab as the person left it, for each workspace. A fold by the button of R28 counts as the
  person's. A fold for lack of room, the pane enlarged or laid over, and which call or
  agent was open aren't remembered.
- **R27.** The Steps tab holds the workflow's step history, in today's words with its
  times as R7 gives them, and the header names the current step after the session's state.
  Nothing of it stands above the messages any more. When the step can't be read, both say
  so as today.

### Room to read

- **R28.** A button in the conversation's header folds the sessions list to its bar and
  the pane away, and then offers to go back, whichever way that arrangement came about.
  Going back brings the last arrangement that had either of them, less what has no room
  now. When that leaves nothing, or the window was opened with both folded, it brings back
  the list. The count of what waits stays in sight throughout.
- **R29.** The button is there only when pressing it would change something: it's gone
  while neither the list nor the pane has room, and back when one has. While the pane is
  enlarged or lies over the conversation it's gone too, with the header it stands in. Opening an agent or
  an output after expanding opens the pane, and the button offers to expand again.

### Limits every part holds

- **R30.** Nothing on the page reads by a timer of its own. What changes by itself reaches
  the page by the window's one stream of changes; a call's text and earlier messages are
  read when a person asks. A time that counts up on the screen reads nothing.
- **R31.** Something new in an open conversation, a call's end, or an agent's start or end
  shows within 2 seconds, with a record of 256 MiB too. Opening a call's output takes at
  most 1 second there, or 10 when the record was rewritten since and has to be searched.
  What this work adds to a conversation of 200 turns as it opens is at most 100 KiB.
- **R32.** Nothing that arrives or moves takes a click or a key press meant for what was
  there. For 700 milliseconds after the pane opens, folds or changes width in one step,
  whether the person or bunki did it, a press on what it moved or covered does nothing,
  except on the button that did it. Dragging the edge is not such a step.
- **R33.** All of this holds for a session bunki didn't start. When a source is missing or
  can't be read, the part that needs it says so and every other part works.
- **R34.** Every row, button, tab and edge can be reached and used from the keyboard,
  shows its focus, and changes under the pointer and while pressed. Text is at least 4.5
  to 1 against its background and marks 3 to 1, in light and dark. At the smallest window,
  480 by 320, nothing scrolls sideways but tables and code.
- **R35.** Each step of the work leaves a window that looks finished: a part gets its new
  look only with the behaviour under it, and a tab or button only once it has something to
  do. Whatever the list of what the window does names keeps working, or its entry changes
  in the same pull request.

## Acceptance Criteria

Each is checked on made-up sessions, in light and dark, unless it says otherwise.

- [ ] A session of 25 turns opens with its last message directly above the box and its
  first at the top once scrolled there. The box's position is the same at five scroll
  positions and as items, a card and a notice arrive. (R1, R2)
- [ ] A record holding a permission's outcome, a part left out and an unknown command, of
  a session no longer listed, shows each in today's words at its place in the order. A
  permission request, a question and a hand-off notice each stand between the newest
  message and the box. (R8)
- [ ] Scrolled up, with ten items, a permission request and a question arriving, the line
  being read moves by less than a pixel, "Newest messages" shows and then reads "Waiting
  on you", and a press goes to the end. At the end, the view follows. (R3)
- [ ] A record of 500 items is walked back to its first with none missing or twice, and
  the line being read stays put at each load. (R4)
- [ ] A person's message and the agent's differ in side, shape and shade; a search of the
  page's visible text finds none of today's kind labels and no time in machine form; the
  accessibility tree names the writer of each. (R5, R7)
- [ ] On a window 2,560 wide no prose line is wider than 700 pixels, and a 40-column table
  scrolls in the column. (R6)
- [ ] Messages on three dates have three day headings. A message's time and Copy show on
  hover and on focus and nothing changes place; Copy gives the text as written. (R7)
- [ ] With one call running for 40 seconds the line gives its words and the time; with
  three, the words of the last started and "and 2 more"; with none, "Working"; once the
  session waits on the person or its turn ends there's no line. (R9)
- [ ] Rows for a command with a description, a command without one, one that failed, a
  call of another tool with a planted word in a field named description, four reads in a
  row of which one failed, three changes to two files, and a description of 300 characters
  read as R10, R11 and R13 say, the shared row with "1 failed". A run of 30 rows shows
  five and a button. (R10, R11, R13)
- [ ] A call with no result reads "Running" while its session is Working or Waiting on
  you, and "Can't tell how it ended" in the same draw that shows the session in any other
  state, and once a later turn begins. (R12)
- [ ] A call a person refused and one a rule refused read "Refused", one that was
  interrupted "Didn't finish", and one sent to the background "Sent to the background"
  until the record has its notice, and then what the notice says. A command's row, whose
  files aren't known, never says that it touched none. (R11, R12)
- [ ] With the record holding `TOKEN=planted npm test`, `curl -H "Authorization: planted"`
  and a file outside the session's folder, the word "planted" and that file's folder are
  in no row and no message the core sends before the call is opened. (R13)
- [ ] Ctrl+O and the menu each hide and show the rows, in the conversation and in an open
  agent's. A working session's line stays, and so do a waiting one's card and question.
  Remove session works from the menu. (R14)
- [ ] Opening a call shows its whole command and result. One of 256 KiB shows whole; one
  of 2 MiB shows its two ends and the number of bytes between; an image is named; a
  changed file shows both sets of lines; a shared row lists its calls. (R15)
- [ ] Until a row is opened, what the core sends holds a call's words, files, state, times
  and size and none of its text. The pane opened on a running call says it's running, and
  shows the result within 2 seconds of its being recorded with no press. (R16)
- [ ] After the record is read and before a row is opened, the record is in turn deleted,
  replaced by one with a different call at the same place, cut short, and rewritten with
  the call further on. The first three give R17's sentences and never the other call's
  text; the last gives the right text. The same for a separate output file that's removed
  or changed in size. With the record made unreadable the pane says bunki couldn't read it, and
  "Try again" shows the text once it's readable. In each case the row keeps its words and
  state. An answer that comes after another row was opened isn't shown. (R17)
- [ ] An open conversation whose record is deleted, and one whose record can't be read any
  more, keep their messages and rows with today's sentence after them. Opened after that,
  when no window had it open, each shows the sentence alone. (R17)
- [ ] With a planted word in a command, a description and an output, a session is opened,
  its output opened, a notification raised, and errors forced in the core, the page and
  the app. The word is in no log, notification, error report, file of bunki's, window
  title, address or browser storage. Once a second output is opened, the first one's word
  is nowhere in the page. Output holding markup and links shows as typed. (R18)
- [ ] A session with 205 agents, some started by others, lists 200 in R19's order, a
  finished one with a working one under it among the working, and says "5 more". Each
  state shows for an agent whose files say so, with the call that started it already
  ended, on its row and in the list. An agent with no end on record turns from Working to
  Can't tell when its session is no longer Working or Waiting on you, and one that a
  notice says was stopped reads Stopped. (R19, R20)
- [ ] An agent opened from the list and from its row shows what it was asked and its
  conversation, which gains an item within 2 seconds of its record, while the main
  conversation's scroll place stays. There's no message box in the pane. While the agent
  is Working, its running call reads "Running" and its working line shows. One agent was
  started by another, whose name follows "Asked by", and one's starter isn't known. (R21)
- [ ] Each empty tab gives its sentence. The pane is gone on every other screen. With an
  output open in one session, choosing a second shows nothing of the first, and going back
  shows that output again. (R22)
- [ ] The pane is 352 wide at first, drags to 320 and no narrower, and stops with the
  conversation at 400; the conversation's lines rewrap before the pointer is let go, with
  the line being read in view; the arrow keys do the same. (R23)
- [ ] The title bar's button folds the pane, the conversation takes its room, and a press
  at the same spot brings it back. The pane's own button gives it the conversation's room,
  and "Back to the conversation" brings back both widths and the place being read. In light
  and dark, the pane beside the conversation has the panel's surface, with no edge, corners
  or shadow of its own; enlarged or laid over, it has the raised sheet's surface, corners
  and shadow. (R24)
- [ ] With list and pane open, narrowing takes the pane to 320, folds it and then folds
  the list, and widening brings both back at their widths; one the person folded stays
  folded. An agent opened at 900 wide with the list open covers the conversation, and
  going back returns to the same place. (R25)
- [ ] Two workspaces left with different panes find them again after a quit; one quit
  while folded for lack of room or enlarged comes back open beside. The first opening of a
  workspace has the pane folded. (R22, R26)
- [ ] The Steps tab shows every case the step tests hold today, in the same words with
  times as R7 gives them, and nothing of it is above the messages. The header gives the
  current step after the state. (R27)
- [ ] The button, with the count in view each time (R28, R29):
  - both open: a press folds both and it offers to go back; a second press opens both
  - the pane folded by hand and then the list: it offers to go back, and a press opens the
    list alone; in the other order, the pane alone
  - a window opened with both folded: it offers to go back, and a press opens the list
  - narrowed until neither has room: no button; widened again: the button
  - expanded, then an output opened: the pane is open, the list still folded, and it
    offers to expand
- [ ] Over one minute with nothing changing but a running call's time, with the pane open
  on each tab in turn, the page asks for no session content. (R30)
- [ ] On the CI runner, with a made-up record of 256 MiB, a new item, a call's end and an
  agent's end each show within 2 seconds and an output opens within 1. Opening 200 turns
  of ten calls each sends at most 100 KiB more than the same session with its calls' facts
  left out. (R31)
- [ ] With the pointer over a row, or a row focused, a click or an Enter within 700
  milliseconds of the pane opening, folding or changing width in one step does nothing,
  and after that it works; the button that did it works throughout. An item or a
  permission request that arrives under the pointer just before a click isn't pressed by
  it. (R32)
- [ ] Every criterion above runs on a session with no sign of having been started by
  bunki. With the agents' files, the separate outputs and the workflow engine each missing
  and unreadable in turn, the part concerned gives its sentence and the conversation still
  reads. (R22, R33)
- [ ] A test lists every control and fails on one that can't be reached by key, lacks a
  visible focus, or doesn't change under the pointer and while pressed. The contrast check
  passes. At 480 by 320 the page doesn't scroll sideways. (R34)
- [ ] Each pull request shows pictures of the whole window with its new part beside
  today's others, and the check of the list of what the window does passes. (R35)
- [ ] Someone other than the builder walks through R1 to R29 in the installed app on two
  real sessions of 20 turns or more that started agents, one started by bunki and one not,
  and finds the same on both. (R33)
- [ ] Sign-off, not a test: the repository's owner compares the finished window with the
  accepted drawing and with what they asked for, once it's released, and accepts it. (R1 to
  R29)

## Out of Scope

- The message box's words and keys, and what a message does to a session that's working.
  That's separate work on the same part of the page. The two share the box's place, the
  order of the messages and the room below the newest one, where a message on its way will
  stand.
- The sessions list, the title bar's other buttons and the raised sheet, which another
  piece of work builds.
- Questions and permission requests in the pane.
- Messages a session gets from other sessions. bunki doesn't show them today.
- Writing to a session's agent.
- Colouring code, or drawing a picture that a call returned.

## Decisions and Trade-offs

- **bunki keeps the facts of a call and reads its text on demand.** Keeping every result
  would hold megabytes in memory and send them to a page that shows almost none of them,
  and would put output in more places than the record it's already in. The price is that
  output removed from the record can't be shown later, which R17 says plainly.
- **256 KiB of an output, both ends kept.** It's far more than anyone reads in a pane, and
  nearly every output is shorter. A failure is usually said at the end and its cause near
  the start, so the middle is what goes.
- **Without a description, only the program's name.** A command's line can hold a password
  or a token. The row is always on screen and travels with the conversation, so it holds
  less than the pane, which shows the whole command to someone who asks.
- **The pane starts folded.** Detail is there when wanted; the conversation comes first.
- **Cards stand after the newest message, not fixed over the box.** Fixed, a long request
  would take most of a small window. R3's button says that one waits below.
- **Differences from the accepted drawing.** The drawing isn't in this repository. What it
  decides is in the requirements, apart from these:
  - A single call that failed says "Failed", not a count such as "1 failed". The record
    says that a result is an error and not how many things failed.
  - A row and the working line give the agent's own words as written, "Run the import
    tests", not "Ran the import tests". Turning them into another tense would mean
    rewriting sentences in any language.
  - An agent's state comes from its own record. The call that starts one often ends at
    once, while the agent works on.
  - "Newest messages", the button for a long run's earlier rows, and the words "Sent to
    the background", "Refused", "Didn't finish" and "Can't tell how it ended" aren't in
    the drawing. Without them a person scrolled up isn't told of news, a long run buries
    the text round it, an unfinished call would seem to run forever, and a refused one to
    have failed.

## Known Limitations

- In the earlier parts of a conversation a call sent to the background keeps "Sent to the
  background", and one that ended much later reads "Can't tell how it ended". bunki
  doesn't read the rest of the record for them.
- What an agent writes about a call is taken at its word: a description that names a
  secret shows it, as the agent's messages would.
- The record, the agents' files and the separately kept outputs belong to the agent's own
  program, which can change them. When it does, rows lose detail and say so.
- An agent's row can't say what went wrong in it, only that it failed. Agents in older
  records often have no end on record and read "Can't tell".
- One run of calls lists its latest 200 and says how many came before.
- Another tool's own description isn't shown, since it can be the content being sent.
- The files a command touched aren't known. Its row names none and says nothing of files.
- A result on a line longer than 16 MiB has no size or text to show, and bunki reads
  at most 256 MiB of a record at once (tsukumogami/bunki#350).
- A separate output file replaced by another of the same size is shown as that call's.
