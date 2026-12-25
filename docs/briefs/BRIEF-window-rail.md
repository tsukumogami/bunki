---
schema: brief/v1
status: Accepted
problem: |
  Someone running many sessions can't take in bunki's window at a glance. Few
  sessions fit in the list, its text is small and dim, the waiting questions
  push rows down, and the list keeps its space even when only the conversation
  matters. Many controls give no sign that they noticed the pointer or a press.
outcome: |
  With twenty sessions running, a person sees most of them at once, reads each
  one's state in a word, and reaches everything waiting on them from one count.
  They put the list away and back with one button, and the window opens again
  as they left it.
---

# BRIEF: a window that reads at a glance

## Status

Accepted

## Problem Statement

A person with twenty sessions keeps bunki open beside their work and looks at
it for a second at a time. The window makes that look slow.

A session's row takes two or more lines, so only some of the sessions show and
the rest need scrolling. The questions waiting on the person sit above the list,
and each new one pushes every row down, so the row they were about to click is
no longer under the pointer. When ten questions wait, the questions fill the
column and the sessions are gone from sight.

The text is small, and some of it is faint. Several states are told apart by a
small mark whose meaning has to be learned. The list, the title bar and the
conversation are flat areas side by side, so nothing says which one is the work
and which one is the way around it. Most buttons and rows stay the same when the
pointer is on them or when they're pressed, so a person can't tell whether a
click was taken.

The list always takes its share of the width. In a narrow window that leaves the
conversation cramped, and there's no way to put the list away. Finding a session
means reading the list from the top. After a restart the window opens at its
default size and place, however the person had set it up. And the question asked before a
session is removed doesn't say plainly that one of its answers can't be undone.

## User Outcome

A person glances at the window and knows where things stand: most of their
sessions are in view, one line each, with the state in a word, and one count
says how many wait on them. If some session's questions couldn't be read, the
count says so, and a clean number can be believed.

When they want only the conversation, they fold the list to a narrow bar that
still shows the count, and unfold it from the same spot. Rows stay where they
are while they aim. Everything they can press answers the pointer and the press.
The conversation stands forward from what surrounds it, in light and in dark,
and all of it is comfortable to read. When they quit and come back, the window
is as they left it.

## User Journeys

### Seeing what twenty sessions are doing

A developer with twenty sessions, ten of them asking something, looks over from
their editor. Most of the sessions are in view on one line each and the count
says ten wait. One click on the count gives them all ten in words, and they
answer the urgent one first.

### Working in one conversation

A developer in the middle of a long exchange folds the list away for room. The
narrow bar left behind shows the count go from two to three. They open what
waits from there, answer, go back to the conversation, and the list is still
folded. They quit for the night, and in the morning the window opens the same
size, in the same place, with the list still folded.

### Finding one session among many

A developer recalls part of a session's name. Without the mouse they reach the
search field, type three letters, move down the matches and open the one they
meant.

### Using a narrow window

A developer on a laptop keeps bunki in a thin strip beside a browser. The
conversation stays readable there. When they want another session, they bring
the list over the conversation, pick one, and the list goes away again.

### Removing a session on purpose

A developer clears out an old session. The question that follows shows which of
its two answers can't be undone, so tired hands don't pick the wrong one.

## Scope Boundary

**In:**

- The window's frame: the title bar, the sessions list and its folded form, and
  the raised area the conversation sits on
- One-line session rows with their state in words, a search by name, and moving
  between sessions with the keyboard
- One count of what waits on the person, and the full list behind it
- What the window remembers across a quit
- Text sizes, typefaces, colours in light and dark, and how every control and
  row answers the pointer and a press
- The question asked before a session is removed
- The room a side pane will need in the frame, so later work can use it

**Out:**

- What a side pane shows; it's later work that fills the room left for it
- The conversation's own messages and rows, and the message box
- The permission and question cards themselves: the full list shows them, and how
  they look and answer stays as it is
- How the window learns about sessions, which is separate work already under way
- New facts about a session that bunki doesn't read today, such as when it last
  did something
