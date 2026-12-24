---
schema: design/v1
status: Draft
problem: |
  bunki's window learns everything by asking. The page runs its own timers for the session list, the open conversation, needs, waits, modes, steps and who started whom, each answer arrives apart from the others and redraws the whole page, and every open window asks again. So a session that stops shows its mark in one refresh and what it waits for in a later one, a sent message shows about ten seconds after it's sent, one slow niwa listing reads as a lost connection, and an untouched window keeps starting niwa and koto processes.
upstream: docs/prds/PRD-bunki-window-store.md
---

# DESIGN: bunki window store

## Status

Draft

## Context and Problem Statement

The page draws from `useState` values held in one component, `App`, and fills
them from separate timers: `GET /api/tasks` and the open conversation every 5
seconds, needs every 5 to 7, waits, raisers' waits and modes on a cycle of
their own, steps and lineage on the first timer, and `/api/changes` every
second for permission requests. Nothing on the page uses `memo` or a store a
part can subscribe to, so any answer redraws everything. Which session's needs,
wait and mode to ask for is worked out on the page from answers it already has,
so what a stopped session waits for can't be asked until its new mark has come
back, been drawn and started another cycle.

bunki-core has no memory to match. It runs `niwa sessions --json` for a list
request, shares that answer for ten seconds with requests that only look a
session up, and reads the marks from the harness's files each time it's asked.
It never notices anything by itself except for held messages. A send looks its
session up in a new listing, so it waits for niwa to list everything first.

Four technical problems follow.

- **Noticing.** bunki-core has to learn that something changed without being
  asked, with the standard library alone. Files can be checked with a stat.
  Needs, waits and steps live in koto, which only a koto process can answer
  for. Which sessions exist is niwa's to say.
- **Joining.** A session's mark comes from the harness's files at once. What it
  waits for comes from koto a moment later, and sometimes from niwa too. To
  change a row once, something has to hold the first until the second is in,
  and stop holding when that takes too long.
- **Telling.** Every window sits on one loopback address, and Chromium opens at
  most six HTTP/1.1 connections to one address for all of them together. A
  connection kept open per window uses them up.
- **Drawing.** The page needs a place to keep what it's told that isn't one
  component's state, so that a changed session redraws that session, and so
  that drafts, opened conversations and scroll positions outlive a selection.

This design covers bunki-core's side of all four, the way the page is told, and
how the page is divided. It doesn't change how anything looks.

## Decision Drivers

- **One origin per fact, one change per event.** Session content comes from one
  record in bunki-core, and a stop's mark and wait line reach the page in one
  piece.
- **Time.** From the stop, 2 seconds to show the mark and wait line together;
  5 when the turn left no turn-end record; the mark alone in time when koto and
  niwa take more than 1.5 seconds in all. 1 second for a sent message, 2 for a
  reply as it's written, 10 for a need once koto lists it.
- **Quiet.** With no session changing and nobody at the window, no niwa or koto
  process runs to learn a session's state or read its turns. Membership and
  lineage are asked for at most once a minute each per workspace. Noticing
  costs under 1% of a core for 50 sessions.
- **Several windows.** Six windows on six workspaces keep every time above, up
  to 20 still show every change, and a question for niwa or koto is put once
  however many show the answer.
- **Trouble stays where it is.** A slow listing marks the list, a failed koto
  read marks what it feeds, and only an unreachable bunki-core is a lost
  connection.
- **What the core may do.** No module outside the standard library, no outbound
  connection, no program but niwa and koto in the shapes `readonlycheck` holds
  them to, the same credential and origin rules, and a stop inside 3 seconds.
- **Sessions of both kinds.** Any listed session can be messaged whoever started
  it. A session whose process bunki holds takes its state from bunki's manager.
- **Room for later.** The record can be limited to one workspace by what's put
  in it. When niwa or koto can say that something changed, that replaces a
  check in bunki-core and nothing on the page.
- **Small landings.** Each step passes every check, leaves the window working,
  and puts the page's files last, since other work is changing them.
- **What the window does today stays.** Order, grouping, words, counts,
  notifications, permission requests, presence, starting, removing and making.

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
