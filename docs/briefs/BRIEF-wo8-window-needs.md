---
schema: brief/v1
status: Accepted
problem: |
  The window's "Waiting on you" band is built by guessing from session state,
  one entry per session. A need a session records in koto while it keeps
  working shows nowhere, so the person learns of it only once the session
  runs out of other work and stops, which is the latest moment to be asked.
outcome: |
  The person opens the window and sees, under each top session, every need
  open anywhere in that session's tree, in koto's own words with its choices,
  whether the session that raised it is still working or has stopped. The one
  count is the sum, and a need never shows under a tree it wasn't raised in.
---

# BRIEF: the window shows every open need per session tree

## Status

Accepted

## Problem Statement

bunki's window opens its rail with a band headed "Waiting on you", and that
band's count is the one figure that says how much needs the person. Today it
is filled by reading session state: a session the harness reports as stopped
on a prompt or dialog, a session holding a permission request bunki took from
it, and a top session whose turn has ended. Each entry is a session, not a
thing the person is asked to do.

That leaves out what matters most. A session often needs something from the
person that doesn't hold up everything it's doing: it wants a choice made,
something done, an assumption checked or a result looked at. koto now lets a
session record that as a typed need, with the options the person has and what
each means, and keep working. Nothing in the window reads those records. The
person finds out only when the session runs out of other work and stops, or
when they open its conversation and read the last paragraphs. A session
working under another one is worse off still: its need is two levels down,
and the band shows its top session as busy.

The band also infers. A session that asked its question in prose and stopped
lands in the band as "your turn" whether or not it asked anything, and the
band can't say what it wants, only that it stopped. So the person opens each
entry and reads to find out.

## User Outcome

The person opens bunki's window and, for each top session the window shows,
sees every need open at that session and at the sessions below it. Each need
reads in koto's own text with its choices, and it shows whether the session
that raised it is still working or has already stopped. Permission requests
the harness is holding for a session in that tree sit in the same place. The
band's one count is the sum of what the trees show, so the person can trust
that the number is what is asked of them and nothing else.

What the person sees comes from records only. A question asked in prose adds
nothing, and a need raised in a tree the window doesn't show never appears.
When a need is settled anywhere, from a terminal or another tool, it leaves
the list and the count falls without the person reloading. When bunki can't
read koto's records, the window says so; it never shows an empty list that
looks like nothing is waiting.

## User Journeys

### Seeing what three running trees need

A person has three session trees running on one machine. In the first, a
session two levels down has asked them to confirm an assumption and kept
working. In the second, a session asked which of two approaches to take and
has since stopped. In the third, the top session is holding a permission
request. They open the window and see three items under a count of three,
each under its own tree's top session, the two needs in koto's words with the
choices each offers and the request as the card they already know.

### Settling a need somewhere else

The person answers the second tree's need from a terminal, with koto. Within
a few seconds, without touching the window, the item leaves the list and the
count reads two.

### A need from a tree the window doesn't show

A session tree that was started in another workspace, which this window
doesn't show, raises a need. The count and every tree the window shows stay
as they were.

### A question asked only in prose

A session ends its turn with a question in its closing paragraph and records
no need. The list doesn't grow. The session's own mark still says its turn has
ended, and the person can read its last line, but nothing is counted as asked
of them.

### When koto can't be read

koto's session store becomes unreadable on the machine. The list says the
needs can't be read, in place of the items it would show, and doesn't claim
that nothing is waiting. When the store can be read again, the items come
back.

## Scope Boundary

**IN:**

- Reading, for each top session the window shows, the needs open in its tree
  through koto's read scoped to that session and the sessions below it, never
  a workspace-wide listing.
- Showing each need under its tree's top session with koto's text, its kind,
  its choices, the session that raised it, and needs from working sessions
  next to those from stopped ones.
- Permission requests the harness holds, shown under the same tree with the
  permission card bunki already has, unchanged.
- One count, the sum over the trees shown, and changing it as needs open and
  settle, without a reload.
- Saying so when koto's records can't be read.
- Any read koto has to add for the window to do this, kept free of any
  knowledge of bunki.
- Leaving room in the window's requirements for the person settling a need
  in the window, and for each session reading as what it waits for, without
  building either.

**OUT:**

- Settling a need from the window: the controls, the write to koto and
  telling the session that raised it. A need's choices are shown, not acted
  on.
- Showing what a stopped session is waiting for (checks, another session, a
  time), telling an armed stop from an unarmed one, or marking which needs a
  session is stopped on.
- Desktop notifications of any kind; the window stays the only signal.
- Inferring needs from conversations, prose questions or session state.
- Whether a session counts as interactive, and any change to how the window
  starts sessions.
- Changing the permission card or how bunki takes permission requests.
