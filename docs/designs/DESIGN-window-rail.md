---
schema: design/v1
status: Draft
problem: |
  bunki's page draws its frame, its session list and the questions waiting on
  the person as one fixed column beside one flat area. Nothing holds the shape
  of the window, the list shows questions among its rows, and the styles have
  no rule for how a control answers. Those parts are also being moved from
  timers to the window store, so the new look has to land in an order that
  never puts a new surface on a part still fed by timers.
upstream: docs/prds/PRD-window-rail.md
---

# DESIGN: a window that reads at a glance

## Status

Draft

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

Not written yet: a later /design phase replaces this line.

## Decision Outcome

Not written yet: a later /design phase replaces this line.

## Solution Architecture

Not written yet: a later /design phase replaces this line.

## Implementation Approach

Not written yet: a later /design phase replaces this line.

## Security Considerations

Not written yet: a later /design phase replaces this line.

## Consequences

Not written yet: a later /design phase replaces this line.
