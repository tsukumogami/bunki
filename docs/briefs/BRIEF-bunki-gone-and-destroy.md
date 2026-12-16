---
schema: brief/v1
status: Accepted
problem: |
  bunki's list draws a session whose Claude Code job is gone exactly like one
  that's only stopped and can be resumed, and offers both a message box, so a
  person learns a session is gone only when a send fails. And a person can't
  remove a finished session from bunki at all; that takes niwa in a terminal.
outcome: |
  A person reading bunki's list can tell at a glance which sessions are gone
  for good, and a resumable session looks as it does today. A person done with
  a session destroys it from bunki after confirming and sees it leave the list,
  or reads niwa's own reason when niwa won't, with the session left as it was.
---

# BRIEF: bunki gone and destroyed sessions

## Status

Accepted

## Problem Statement

bunki lists every session niwa knows about in a workspace and draws each with
a mark: Working, Waiting on you, Your turn, Not running or Unknown. A session
that isn't running gets Not running whether it can still be resumed or not.
niwa already tells the two apart: its session listing reports, for each
session, whether its Claude Code job still exists, and says no exactly when
the job has been removed, by `claude rm` or by a reap. Those rows stay in niwa's
listing on purpose, sometimes for a long while: a reap keeps a record while
its instance holds unpushed work, or while the workspace's on-reap command
hasn't yet run. On one busy workspace, 17 of the listed sessions were gone
this way.

bunki reads that answer only to know that niwa answered, so a gone session
reads Not running and offers a message box, the same as a stopped one. A
person can't tell which sessions they can still pick up and which are over.
They find out by typing a message and having niwa refuse it.

The second half of the gap is getting rid of a session. Once a session is
finished, or was started by mistake, the only way to remove it and its
instance is to leave bunki, open a terminal in the workspace and run niwa
there. Until they do, the session keeps its row in bunki's list, and the gone
and finished sessions crowd out the ones the person is still working with.

## User Outcome

A person opens bunki and reads, in the rail, the band, the home view and a
session's own header, which sessions are gone for good. A gone session has a
mark and a word of its own, and its page offers no message box and says why,
without a send having to fail first. A session that's stopped but can be
resumed looks exactly as it does today, and so does one whose state niwa
couldn't say.

A person who's done with a session destroys it from bunki. They're asked to
confirm first, and once niwa has removed it the session leaves the list. When
niwa won't remove it, because the instance holds unpushed work, the session is
still running or another niwa command holds it, the person reads niwa's own
reason on the page and the session stays exactly as it was. They never leave
bunki to tidy up after their sessions, and they never lose work by accident.

## User Journeys

### Spotting the sessions that are gone

A developer comes back to a workspace after a day of dispatching sessions,
some of which they've since removed from Claude Code. They open bunki's window
for that workspace. In the rail, the gone sessions carry their own mark and
word, distinct from Not running, and they don't crowd the live sessions. The
developer can tell, without opening or messaging anything, which sessions they
can still resume.

### Opening a gone session

The same developer opens one of the gone sessions to read what it did. The
conversation shows as before, the header carries the gone mark, and where the
message box would be the page says the session was removed and can't be
resumed or messaged. Opening a stopped, resumable session next, they find its
message box there as usual.

### Destroying a finished session

A developer has a session whose work is merged and done. From its page they
choose to destroy it. bunki asks them to confirm and says what goes with it.
They confirm, the page shows the destroy under way, and once niwa has removed
the session it leaves the list, and the page moves off it.

### A destroy niwa refuses

Another session still has a commit that was never pushed. The developer asks
to destroy it and confirms. niwa refuses, and the page shows niwa's own reason
naming the unpushed work. The session keeps its row, its mark and its
conversation, and the developer can go push the work and try again.

## Scope Boundary

**IN:**

- A mark and word of its own for a session niwa reports as gone, in the rail,
  the band, the home view and the conversation header, with no message box or
  held message offered for it and a sentence saying why.
- Keeping today's look for a session niwa reports as still there but not
  running, and for one whose state niwa couldn't tell.
- Keeping gone sessions from crowding the live ones in the list.
- Destroying one session from bunki: a confirmation before anything runs, the
  session leaving the list once niwa has removed it, and niwa's refusal shown
  in niwa's words with the session left as it was.
- bunki asking niwa to destroy a session, as the one new thing it may ask niwa
  to change, while still being unable to ask niwa for any other change.
- Every new word on the page saying "session", as the rest of bunki does.

**OUT:**

- Destroying several sessions at once, or a whole workspace. One session at a
  time only.
- Forcing a destroy past niwa's refusal. A refusal is shown, never overridden
  from bunki.
- Removing a session's Claude Code job alone while keeping its instance, or
  any of niwa's other cleanup actions, such as reaping or stopping.
- Resuming a stopped session from bunki.
- Any change to niwa, Claude Code or koto, or reliance on an unreleased
  version of them.
- Any change bunki makes itself to the sessions, their folders or their
  records. niwa does the removing; bunki only asks.

Left to the design on purpose: exactly what a destroy removes (session,
instance, job), what happens to the destroyed session's children and to a
conversation open in another window, which niwa command bunki runs and how
bunki's guards admit it and nothing else, and how the person confirms.
