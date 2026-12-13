---
schema: brief/v1
status: Draft
problem: |
  bunki's page still looks and reads like a first working draft: system
  fonts, no palette, marks that are words alone, and "task" everywhere. A
  person running many sessions can't see at a glance which ones wait on
  them, or who dispatched whom.
outcome: |
  A person opens bunki, in light or dark, and sees first what waits on
  them, then every session in its place under the session that dispatched
  it. Each state is recognisable from a shape and a word, and the page
  reads the same with the network off.
---

# BRIEF: bunki visual design adoption

## Status

Draft

## Problem Statement

bunki has a visual design. It was drawn from bunki running on a working
machine with 41 sessions in four workspaces, and it lives in
`docs/wireframes/visual-design/`. The page a person actually opens doesn't
follow it yet, and the gap costs them in four ways.

**They can't find what waits on them.** The list is one flat run of
sessions, newest first. A session whose turn it is to hear from the person
gets a bold word and nothing else, wherever it happens to fall. With a few
dozen sessions the person scrolls and reads every row to learn whether
anything needs them.

**They can't see who dispatched whom.** Sessions dispatch other sessions: a
coordinating session starts workers, and a worker can start its own. The
flat list shows each of them as a peer of every other, so the person can't
tell which workers belong to which piece of work, or what a stalled session
is holding up.

**A session's state depends on reading a word.** Working, Your turn, Not
running and Unknown are all plain text of the same weight and colour. There
is no shape to catch the eye, and the one cue that exists is a tint, so it
carries nothing for a person who can't tell the tint apart.

**The page says "task" and has nowhere to rest.** bunki shows sessions;
the page calls them tasks. With nothing selected, the middle of the window
is one sentence asking the person to pick something, and once they have
picked there is no way back to an overview.

Alongside these, the page has no identity of its own: system fonts, no
colours beyond the browser's defaults, the same in light and dark only
because it sets nothing. Nothing checks that text stays readable as colours
are added.

## User Outcome

A person who runs agent sessions through bunki opens the window and reads
it top to bottom in the order that matters to them. First, flat and on top,
the sessions that wait on them. Below, every session under the one that
dispatched it, joined by branch lines, so a piece of work and its workers
read as one group. If they'd rather have the plain list, they switch to it
and back.

They recognise each session's state from its mark without reading closely,
because each mark is a shape followed by its word, and the shapes still
tell the states apart in greyscale. Gold means "waiting on you" and nothing
else, so anything gold is theirs to answer.

The window follows their system's light or dark setting and looks like
bunki in both. The words say "session" throughout. With no session
selected they see a home view that opens with what waits on them, and they
can return to it whenever they like. None of this depends on the network:
the fonts come with the app.

When bunki can't read who dispatched whom, the person isn't shown a tree
that might be out of date. They see the flat list and a line saying the
tree can't be read.

## User Journeys

### A developer checks what needs them

A developer has a coordinating session and eight workers running in one
workspace, and has been away for an hour. They bring the bunki window
forward. At the top of the list, apart from everything else, are the two
sessions whose turn it is to hear from them. They answer the first, press
Esc, and are back on the home view with the remaining one still on top.

### A developer follows a piece of work down its dispatches

A developer wants to know why a delivery has stalled. In the tree they find
the coordinating session, see its workers under it joined by branch lines,
and see that one worker has dispatched a session of its own that is not
running. They select that session and read its conversation. The session
that waits on them appears both in the band on top and in its place in the
tree, so they never have to choose between the two readings.

### A developer who prefers the plain list

A developer runs a handful of unrelated sessions and finds the tree adds
nothing. They switch the list to flat, see the sessions newest first under
the band of what waits on them, and later switch back when they start a
coordinated piece of work.

### A person who can't rely on colour

A person with a colour vision deficiency, or working on a washed-out
projector, looks at the list. They tell a working session from one waiting
on them, from one not running, from one bunki can't read, and from one that
can no longer take messages, by the shape of each mark and the word beside
it.

### A developer working offline in dark mode

A developer on a train, with the system set to dark and no network, opens
bunki. The window is dark, in bunki's palette and its own typefaces, and
nothing on the page tried to reach an outside address.

### A developer whose lineage can't be read

A developer opens bunki in a workspace where the record of dispatches is
unreadable. The list shows flat, with one line saying the tree can't be
read. When the record becomes readable again the tree returns; at no point
did they see a tree from an earlier read.

### A contributor changes a colour

A contributor adjusts one of the page's colours in a pull request. A check
reads the page's colours and fails the pull request because a text pair
fell under the contrast the design requires. They pick a value that passes.

## Scope Boundary

### In

- The page's colours, type, spacing and marks follow the visual design, in
  light and in dark, chosen by the system setting.
- Every mark is a shape with its word, for each state the app can show
  today: working, your turn, not running, unknown, and a session that can
  no longer take messages.
- The page says "session" wherever it said "task".
- What waits on the person sits flat at the top of the list.
- Below it, sessions show as a tree of who dispatched whom, or as a flat
  list, at the person's choice.
- A home view when no session is selected, and three ways back to it:
  Esc, clicking the selected row again, and the wordmark.
- The design's typefaces ship with the app, so the page makes no outside
  request.
- An automated check that the page's colour pairs meet the design's
  contrast floors.
- bunki learns who dispatched whom from niwa's own record of dispatches,
  and only reads it: the feature gives bunki no new way to change
  anything.
- When lineage can't be read, the flat list with a line saying so, and no
  tree from an earlier read.

### Out

- Role tags on coordinating sessions. The design draws them; nothing bunki
  reads today says what role a session has.
- The "Waiting on its manager" mark. A worker at its turn reads "Your
  turn". The design proposes the split and it isn't decided.
- The permission card's behaviour. It is being built separately on the
  same page; this feature styles around it and leaves its behaviour alone.
  The band on top holds permission requests once that work lands.
- The workflow step line and the per-coordinator counts the design draws
  on the home view. They depend on data bunki doesn't read yet.
- The design's command line and the live line in the top bar.
- Packaging, install routes and cutting a release.
- Any change to what bunki can do to a session: starting, messaging,
  holding a message and making a workspace keep their behaviour and gain
  only the new look and the word "session".

## Open Questions

- Should the tree show one workspace at a time, or every workspace bunki
  lists, given that lineage is recorded per workspace?
- Does the home view list anything beyond what waits on the person in this
  first pass, given the step line and counts are out?
- Is the tree-or-flat choice remembered between launches?
