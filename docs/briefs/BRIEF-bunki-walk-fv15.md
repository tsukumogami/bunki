---
schema: brief/v1
status: Accepted
problem: |
  The reviewer deciding whether FV15 clause 1 holds has no record of it on a
  real desktop. v0.5.0 ships the conversation order setting and three
  conversation fixes, checked only by page tests and a headless app, so
  nobody has seen either order, or the fixes, on the installed package.
outcome: |
  A reviewer who wasn't at the desktop reads one results file for v0.5.0
  and sees FV15 clause 1 quoted with an Ubuntu line saying held or not held
  and what each order showed, one line each for #140, #141 and #142, and a
  bunki issue for every defect found.
---

# BRIEF: bunki FV15 walk on v0.5.0

## Status

Accepted

## Problem Statement

FV15 of bunki's first-version roadmap asks that a conversation can read
newest first. Its first clause is a reviewer's check at a real desktop: "A
reviewer opens a conversation with the setting off and sees it read oldest
first, as it does today. They turn the setting on and see the same
conversation read newest first, with the message box and the conversation's
other controls at the top." The setting is the Oldest first / Newest first
control [bunki#106](https://github.com/tsukumogami/bunki/pull/106) added to
the conversation header.

v0.5.0, released on 2026-12-17, carries that control and three changes to
how a conversation reads: every message the agent writes now shows
([bunki#140](https://github.com/tsukumogami/bunki/issues/140)), the agent's
messages render as Markdown
([bunki#141](https://github.com/tsukumogami/bunki/issues/141)), and a long
conversation sends a recent window with an Earlier messages control that
loads older ones ([bunki#142](https://github.com/tsukumogami/bunki/issues/142),
[bunki#147](https://github.com/tsukumogami/bunki/pull/147)). Each was checked
by page tests and a headless app with a fake niwa. Nobody has installed the
release, opened a long conversation from the launcher, and looked at it in
each order. So FV15 clause 1 can't be closed or kept open on evidence, and
the three fixes, two of which the FV10 walk saw as defects on v0.4.1, have
no check on the installed app.

## User Outcome

A reviewer who wasn't at the desktop opens one results file for v0.5.0 and
decides from it alone whether FV15 clause 1 holds on Ubuntu. They see what
the conversation looked like with the setting off and with it on: which end
the newest message sat at, and where the message box and the other controls
were. They also see, in one line each, whether the installed app showed
every agent message in a long conversation, rendered Markdown, and loaded
Earlier messages in both orders. Anything that didn't hold has its own bunki
issue linked from the line it broke, so the next change starts from a filed
symptom rather than a memory of the walk.

## User Journeys

### The walker repeats the walk from the procedure

The walker, an agent driving the existing Ubuntu 24.04 walk VM over ssh with
screenshots, xdotool and the app's DevTools port, installs the v0.5.0 deb
after checking its digest against the release, opens bunki from rofi, and
opens a conversation long enough to need Earlier messages. With the setting
off it records what the conversation shows; it turns the setting on and
records the same conversation again; it checks the agent's messages, their
Markdown and Earlier messages in each order. It writes the results from the
written procedure, so the next walker can repeat the check the same way.

### The reviewer decides whether FV15 clause 1 holds

The roadmap's reviewer, deciding whether FV15 clause 1 is done, reads the
results file: the clause quoted, its Ubuntu line, the three fix lines and
any linked defects. They decide without having been at the desktop, and
without reading page tests.

### A defect becomes its own issue

When a check doesn't hold, a contributor picking up the fix finds a bunki
issue that names the step, what was seen, Ubuntu 24.04 and v0.5.0, and how to
reproduce it, linked from the results line it broke.

## Scope Boundary

**In:**

- Walking FV15 clause 1 on Ubuntu 24.04 in the existing walk VM, on v0.5.0
  installed from the release's deb with its digest checked, opened from the
  launcher.
- One line each for #140, #141 and #142, saying what the installed v0.5.0
  showed in a long conversation, with Earlier messages checked in both
  orders.
- Adding the conversation-order check to the walk procedure, so it can be
  repeated.
- Filing a bunki issue for each defect found and linking it from the
  results.
- One docs pull request in bunki carrying the results and the procedure
  change.

**Out:**

- FV15 clause 2, which is the roadmap owner's judgement rather than a walk.
- Fixing anything the walk finds; each defect gets its own issue and a
  later change.
- macOS, which was cut from this roadmap's walks.
- Re-walking FV10 or any other roadmap item, or any release but v0.5.0.
- Merging the pull request, tagging, closing issues or cutting a release.

## Downstream Artifacts

None yet.

## References

- [walks-v0.4.1.md](../../desktop/test/walks-v0.4.1.md): the FV10 walk on
  v0.4.1, whose shape and VM this walk follows.
- [app-walks.md](../../desktop/test/app-walks.md): the walk procedure this
  walk extends.
