---
schema: brief/v1
status: Accepted
problem: |
  bunki's window does about fifty things for a person following niwa sessions,
  and no one place says what they are. A change can take one of them away, and a
  release can ship without it, before anybody notices.
outcome: |
  A person who relies on the window keeps what it does today from one release to
  the next. Something it does goes away only when a contributor replaces it on
  purpose and says so, and a release that would lose it by accident stops first.
---

# BRIEF: window keep list

## Status

Accepted

## Problem Statement

People follow their niwa sessions in bunki's window: they see which session is
working and which waits on them, read a conversation, send a message or leave one
to go when the turn ends, answer a permission request, remove a finished session.
Many of those sessions were started from a terminal, not from the window. People
have come to count on all of it.

Nothing written down says so. What the window does is spread over the page's code,
hundreds of tests named for the detail each one checks, and a few hand walks written
for past releases. A contributor who reshapes a message box or the session list can't
look up what a person must still be able to do afterwards. If a test stood in the
way, they can change it along with the code, and the pull request reads like any
other. Nobody reviewing it is told that something a person did yesterday is gone.

Some things no hosted test can show, because they need a real Claude Code session:
that a session answers a message sent from the window, for example. Those were last
tried by hand on whatever day somebody thought to. bunki also stands on niwa, koto,
shirabe and Claude Code, which each release on their own schedule, so something that
worked then may not work now with bunki itself unchanged.

The releaser can't see those gaps. The checks a release waits on say the tests pass.
They don't say which of the things people rely on those tests cover, which nobody has
tried since the tools under bunki moved, or which are known to be broken.

## User Outcome

Someone who follows sessions in the window can update bunki without wondering what
they'll lose. What worked before the update works after it, unless the owner decided, on
record, to ship that release with something known to be broken. Where something is done
differently, that was a decision, and they can read what to do now instead.

A contributor can read, in a person's terms, what the window has to keep doing: a list
of entries, each a promise about something a person can do. They
learn from their own pull request, not from a complaint after a release, that a
change touches one of those things. Changing it stays easy: say what a person does
now, in the same change. Tidying a test costs them a moment, not an argument.

A releaser knows before anything is cut whether every promise has been shown to hold
on current versions of the tools, and when one hasn't, which one and what to do about
it. The part no hosted check can do is short, and a session does it from a terminal, so
nobody has to sit down at a screen before each release.

## User Journeys

### A contributor breaks something without meaning to

A contributor reworking how messages are sent changes the code that keeps a held
message, and it no longer survives a restart of bunki. Their pull request fails, and
the failure leads them to the promise it breaks, in words about what a person does.
They fix the code; nobody using the window ever sees the loss.

### A contributor replaces something on purpose

A contributor gives the window a new way to do something it already does. In the same
pull request they reword the promise to say what a person does now, and the change
passes. Had they left the wording alone, it would have failed and told them what to
do. The reviewer sees the old and new wording side by side and judges the trade.

### A contributor only tidies a test

A contributor with a pull request already open renames a variable inside a test one
of the promises rests on. The failure says what to do when nothing a person sees has
changed, and it's one step. Their pull request moves on.

### A releaser cuts a release after a tool moved

A releaser starts a release a week after Claude Code's last minor version. They're
told, before a draft exists, that the hand part was last done on the older version,
and what to run. An agent session runs it in about ten minutes, the dated result goes
in with a pull request, and the release goes ahead.

### The owner ships with a known failure

A hand check fails on the day of an urgent fix. The owner decides the fix matters more,
and that decision is written beside the failed check: what fails, what it means for
someone using the window, who decided and when. That one release goes out. The next
one stops again until the failure is fixed or decided on afresh.

## Scope Boundary

**IN:**

- One list of what a person can see and do in the window on a niwa session, whether
  the session was started from the window or from a terminal.
- For every entry, the proof that it holds: an existing automated test, or short steps
  that pass or fail. An entry that needs a person's eye says so, and doesn't hold up a
  release.
- Noticing, on a pull request, that an entry's proof has gone, no longer runs or has
  changed while the entry stayed the same.
- A dated record of the last time the hand part was done, on which versions, with
  each result.
- Stopping a release whose hand part is out of date or failed, and the owner's way of
  letting one release through anyway.
- The rule for contributors and releasers, where each of them already looks.
- Saying plainly what the list can't notice.

**OUT:**

- Any change to what the window does or how it looks. A defect found while writing the
  list is reported and fixed elsewhere.
- Promising what doesn't work today, such as the window remembering its size. The list
  holds what works.
- Sessions bunki hosts itself. The work that ships them adds them to the list.
- How each thing looks: wording, colour and layout are free to change under an entry
  that still holds. The visual rules have their own checks.
- Installing and updating bunki, which the install checks cover already.
- Guarding against someone who means to get around the list. It catches accidents.
- Running the hand part in hosted checks, which have no real Claude Code session.
