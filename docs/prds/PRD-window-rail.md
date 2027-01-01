---
schema: prd/v1
status: In Progress
problem: |
  Someone running many sessions can't take in bunki's window at a glance: few
  sessions fit in the list, waiting questions push its rows down, the text is
  small and partly faint, the list can't be put away, and many controls don't
  show that they noticed the pointer or a press.
goals: |
  With twenty sessions and ten questions, a person sees at least fifteen
  sessions at once, one line each, and reaches every question from one count
  that never hides a failed read. The list folds and unfolds from one spot, the
  window reads well in light and dark, and it opens again as it was left.
absorbed:
  - docs/briefs/BRIEF-window-rail.md
---

# PRD: a window that reads at a glance

## Status

In Progress

Absorbed [BRIEF-window-rail](docs/briefs/BRIEF-window-rail.md); carried in Absorbed Brief.

## Absorbed Brief

**Why this feature.** A person with twenty sessions looks at bunki for a second
at a time, and the window makes that look slow: few sessions fit, waiting
questions push the rows about, the text is small and partly faint, and the list
can't be put away.

**The outcome a person should have.** Most sessions are in view, one line each,
with the state in a word. One count says how many wait, shows when something
couldn't be read, and opens all of them. The list folds and unfolds from one
spot, everything pressed answers, and the window comes back as it was left.
The User Stories below are the brief's journeys, and its scope is in the
Requirements and Out of Scope.

## Problem Statement

A person with twenty sessions keeps bunki's window open beside their work and
looks at it for a second at a time. A session's row takes two or more lines, so
only some sessions show. Questions waiting on the person sit above the list, and
each new one pushes every row down, away from the pointer that was aiming at it.
With ten questions, the sessions are off the screen.

Text is as small as 12 pixels on a 16-pixel line, some of it is faint, and
several states are told apart only by a mark whose meaning has to be learned.
The title bar, the list and the conversation are flat areas side by side. Most
rows and buttons look the same under the pointer and when pressed.

The list can't be put away, so in a narrow window the conversation is cramped.
Finding a session means reading the list from the top. The window opens at its
default size and place every time. And the question asked before a session is
removed doesn't say plainly that one of its answers can't be undone.

## Goals

- A glance is enough: most sessions in view, each state in a word, one count of
  what waits.
- The count can be believed, because a failed read shows in it.
- The person decides how much room the list takes, and the window remembers.
- Nothing moves away from the pointer, and everything pressed answers.
- The window is comfortable to read in light and in dark, and the conversation
  stands forward from what surrounds it.

## User Stories

- As someone with twenty sessions, I want each on one line with its state in a
  word, so that a glance tells me how things stand.
- As someone with ten questions waiting, I want one count that opens all of them
  in words, so that I can answer the urgent one first.
- As someone deep in one conversation, I want to fold the list away and still
  see the count, so that I have room without missing anything.
- As someone who recalls part of a session's name, I want to find and open it
  from the keyboard, so that I don't read the whole list.
- As someone with a narrow window, I want the list to come over the conversation
  and go away once I've picked, so that the conversation stays readable.
- As someone clearing out sessions, I want the answer that can't be undone
  marked, so that I don't pick it by mistake.
- As someone who quits every evening, I want the window back as I left it, so
  that I don't set it up again each morning.

## Requirements

### The sessions list

- **R1.** Each session is one line of one height: its mark, its name cut with
  an ellipsis when too long, and its state in a word. The states are Waiting on
  you, Stuck, Replied, Working, Will resume, Not running, Can't tell and Session
  gone. Each has a word and a shape of its own; the repository's design page
  (`docs/wireframes/visual-design/index.html`) gives the shapes.
- **R2.** A session has one state. Any open question or permission request makes
  it Waiting on you, even while it works; gold is used for nothing else in the
  list. Replied means its turn ended and nothing is asked. The other states hold
  in the cases they do today, under today's names where those differ (see
  Decisions and Trade-offs).
- **R3.** Resting the pointer on a row for half a second, or reaching it with
  the keyboard, shows a card with the full name, state, age, who started it and
  what it waits for. There's nothing to press on the card, and a press on it
  never reaches what it covers. Escape closes it.
- **R4.** At the size bunki first opens at, 1200 by 800, at least fifteen
  sessions show without scrolling with twenty listed and ten questions waiting.
- **R5.** The Tree and Flat layouts, folding a branch, and what a folded branch
  says about the sessions it hides stay as they are.
- **R6.** A question or permission request that opens or closes changes no row's
  place or height.

### What waits on the person

- **R7.** One count says how many sessions wait on the person. It equals the
  number of sessions that are Waiting on you, those hidden by a folded branch or
  a search included. It shows on the list and on the folded list's bar.
- **R8.** One press on the count, from any screen and with the list folded or
  not, opens the full list: every open question and every permission request,
  each in the words it has today, answered as today.
- **R9.** When any session's questions can't be read, or are only partly read,
  the count is followed by a plus sign, "9+" for nine others and "0+" for none,
  and its accessible name and the full list say which sessions' reads failed. The
  same holds while questions are first being read or may be out of date. It also
  holds while the list of sessions hasn't been read yet or is out of date, for
  every workspace or for this one, and when it came back with a problem that
  could hide one of this window's. Each has its own sentence.

### Folding

- **R10.** The person sees the list or a narrow bar of icons, never both. One
  button folds and one unfolds; both are at the same spot in the window at every
  width, including while the list lies over the conversation. Neither is in the
  title bar.
- **R11.** The bar has an icon and a word for each item of the list's menu: New,
  Waiting, Overview, Workspaces and Find, plus Chat, which returns to the
  conversation last open and is disabled while there's none to return to.
  Pressing any of them never folds or unfolds the list.
- **R12.** Waiting carries the count. Chat carries the number of times the
  session last open has replied since the person left its conversation, and
  returning clears it. Overview's hover text says it shows the sessions. Find
  opens Overview, which has a search field of its own while the list is folded,
  with that field focused.
- **R13.** What the list says about trouble (the connection lost, a source that
  can't be read, messages held for sessions no longer listed) stays reachable
  with the list folded: Overview shows it, and Overview's icon carries a mark
  while there is any.
- **R14.** The list can be dragged between 240 and 400 pixels wide.
- **R15.** When the conversation would be narrower than 400 pixels, the list
  folds by itself and comes back when there's room, unless the person had
  folded it. Unfolding it there lays it over the conversation; picking a
  session or a menu item in it, pressing outside it or Escape puts it away.
  Laying it over doesn't change what the person had chosen for a wider window.

- **R29.** Overview lists every session the window has, each once, in a group by
  its state: those waiting on the person first, then the stuck, the replied,
  those in progress, those not running, and those that can't be told or are
  gone. Pressing one opens its conversation. Questions are answered on the full
  list and in the conversation, never on Overview.

### Finding and moving

- **R16.** Typing part of a name, in any letter case, in the list's search field
  leaves only the sessions whose name holds it in the list, in one flat run; no
  match says so in words. Clearing the field brings the list back as it was.
  Overview's field, there while the list is folded, does the same to Overview.
- **R17.** From the keyboard alone a person can reach the search from anywhere,
  move through rows and results, open one, and fold and unfold the list. Focus
  is always visible.

### The window

- **R18.** The title bar and the list or its bar are one colour with no line
  between them. The conversation, and every other
  screen, sits on them as a raised sheet with rounded corners, told apart from
  them in light and in dark.
- **R20.** Quitting and reopening brings back each workspace window's size and
  place, whether the person had folded its list, and the list's width. A fold for
  lack of room isn't remembered. A place that no
  longer fits any screen is brought onto one.
- **R21.** At the smallest size, 480 by 320, the conversation's text is at least
  360 pixels wide, nothing scrolls sideways, and every control can be reached.

### Finish

- **R22.** No text is smaller than 12 pixels, and only the bar's words and badge
  numbers are that small. Session names in the list are 14 pixels, conversation
  text 15. Text uses the computer's own typeface, but for machine values and
  the wordmark.
- **R23.** Every text and background pair is at least 4.5 to 1, and every mark
  and focus ring at least 3 to 1, in light and dark, including under the pointer
  and while pressed.
- **R24.** Every row and control changes when the pointer is on it and changes
  again while it's pressed. Neither change moves or resizes anything.
- **R25.** The question before a session is removed has two answers that look
  different in shape or fill as well as colour, and the words by the removing
  one say it can't be undone. The other one has the focus when it opens.

### Limits every step holds

- **R26.** Nothing that arrives or moves takes a click or key press meant for
  what was there before it: for 700 milliseconds after something moves or
  arrives where the pointer or the focus is, a press there does nothing.
- **R27.** A part of the page gains a new surface only once that part draws from
  the window store, and the window looks finished between any two merges.
- **R28.** Everything on the list of what the window does keeps working, or its
  entry changes in the same pull request.

## Acceptance Criteria

Unless one says otherwise, each is checked on made-up sessions, in light and in
dark.

- [ ] With twenty sessions and ten questions at 1200 by 800, at least fifteen
  rows are wholly in view, all one height, each with its mark and state word;
  long names end in an ellipsis. (R1, R4)
- [ ] For each state, the row shows R1's word and the design page's shape, and no
  two states share either. A working
  session with an open question reads Waiting on you; one whose turn ended
  with nothing asked reads Replied and isn't gold. (R1, R2)
- [ ] Half a second after the pointer rests on a row, and at once on keyboard
  focus, the card shows the five facts. A press on it closes it and answers,
  opens and removes nothing under it. Neither does a press in any place it no
  longer covers, within 700 milliseconds after it goes, moves or gets smaller.
  (R3, R26)
- [ ] The tests that hold Tree, Flat and folding a branch pass. (R5)
- [ ] With the pointer resting on a row, one question opens and another closes
  elsewhere, and every row's place and height is unchanged. (R6)
- [ ] With every branch unfolded, the count on the list, and on the bar once
  folded, equals the number of rows reading Waiting on you, when one session
  has two questions and when a permission request is among them. Folding a
  branch or searching leaves it the same. (R7)
- [ ] From the conversation, Overview, Workspaces and the new-session form, with
  the list folded and unfolded, one press on the count shows every open
  question and permission request in its present words, and each can be
  answered there as today. (R8)
- [ ] With one session's questions failing to be read, and again partly read, the
  list and the bar read "9+" for nine others and "0+" for none, and the
  accessible name and the full list name the session. While the first read is
  under way or an answer is old, the plus sign shows with its own sentence.
  When a source of the session list can't be read, and while the list hasn't
  been read yet, is out of date, or is stale for this workspace, the count reads
  "2+" with two waiting and "0+" with none, and nothing says that nobody waits.
  (R9)
- [ ] Folding leaves only the bar and unfolding only the list. The two buttons
  have the same place on screen at 480, 712, 1024 and 1600 pixels wide, and
  the title bar has neither. (R10)
- [ ] Pressing each icon, at 480 and at 1200 pixels wide, leaves the list folded and
  shows its screen; Find's has the focus in the search field. Overview's hover
  text holds the word "sessions". (R11, R12)
- [ ] With a session in each of the eight states, one of them started by
  another, Overview shows each once and in its group, those waiting first, with
  nothing to answer on it. Pressing any of them opens it. The group waiting on
  the person holds as many sessions as the count says. (R29)
- [ ] After two replies in a session left for Overview, Chat shows 2, and
  returning clears it. (R12)
- [ ] With the list folded, a lost connection, a source that can't be read and a
  message held for a session no longer listed each mark Overview's icon and
  are said on Overview. With none of them there's no mark. (R13)
- [ ] Dragging stops at 240 and 400 pixels. (R14)
- [ ] With the list at 240 and at 400 wide, narrowing the window folds it when the
  conversation would be 399 wide and not at 400; widening brings it back, and a list
  the person folded stays folded. Over the conversation, each of the four ways
  puts it away. (R15)
- [ ] "PORT" finds "import from file"; "zzz" shows the words for no match;
  clearing restores the layout, folded branches and scroll place. With the list
  folded, Overview's field finds and clears the same way. (R16)
- [ ] With no pointer events, a test finds a session by part of its name and
  opens it, opens the next one, and folds and unfolds the list, with a visible
  focus ring at each stop. (R17)
- [ ] The title bar, the list and the bar have one background, the sheet another
  with an edge line or shadow round it, and pictures of both modes show it.
  (R18)
- [ ] A window moved, resized, with its list narrowed and folded, comes back so
  after a quit, for two workspaces with different settings. A stored place off
  every screen comes back on one. One quit while folded for lack of room comes
  back unfolded when there's room. (R20)
- [ ] At 480 by 320, the conversation's text is at least 360 wide, the page
  doesn't scroll sideways and every control can be reached. (R21)
- [ ] A check over the page's styles fails on text under 12 pixels, and on
  12-pixel text outside the bar's words and badges, session names that aren't
  14, conversation text that isn't 15, and another typeface anywhere but on
  machine values and the wordmark. (R22)
- [ ] The contrast check holds every pair used, the ones under the pointer and
  while pressed included. (R23)
- [ ] A test lists every kind of row and button on the page and fails for one
  with no change under the pointer or while pressed, or whose change alters
  its size or place. (R24)
- [ ] The removal question's answers differ in fill as well as colour, the words
  "can't be undone" stand with the removing one, and the focus starts on the
  other. (R25)
- [ ] A click, and an Enter or Space, sent within 700 milliseconds of a row, a
  full-list entry or the list itself moving or arriving at the pointer or the
  focus opens, answers and removes nothing. (R26)
- [ ] Each pull request shows pictures of the whole window with today's other
  parts beside its new ones, in light and dark, and names each part given a new
  surface with the test that shows it draws from the window store. (R27)
- [ ] Each pull request that changes something on the list of what the window
  does changes its entry, and the list's check passes. (R28)
- [ ] Screenshots of the built window, in light and dark, are compared with the
  accepted drawing, and what differs is fixed or named with its reason. An
  agent can do this; no person's sign-off is needed. (R1 to R25)

## Out of Scope

- A side pane: what it shows, how it shares the window's width, and whether the
  window remembers it was open. All of that comes with the pane.
- The conversation's messages and rows, its header's other controls and the
  message box. They take the new type sizes and colours and nothing else.
- The permission and question cards. The full list shows them as they are.
- How the window learns about sessions, which is the window store's work.
- When a session last did something. bunki doesn't read that today, so rows and
  cards show a session's age.
- A list that floats out when the pointer rests on an icon.

## Decisions and Trade-offs

- **The count is of sessions, not questions.** Counting questions would match
  today's number, but then the count and the gold rows disagree and neither can
  be checked against the other. The full list still shows every question.
- **An open question outranks Working.** The alternative, gold only when the
  session is held up, would leave questions the count can't reach. The full list
  goes on saying which questions hold something up.
- **One line, with the rest on a card.** What a session waits for leaves the row.
  Keeping it would halve the sessions in view; it's one rest of the pointer or
  one key away.
- **Names for states change** where today's need explaining: Your turn becomes
  Replied or Waiting on you, Waiting becomes Will resume, Unarmed becomes Stuck
  and Unknown becomes Can't tell.
