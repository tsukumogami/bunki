---
schema: prd/v1
status: Draft
problem: |
  bunki's "Waiting on you" band and its count are built by guessing from
  session state, one entry per session. A need a session records in koto
  while it keeps working shows nowhere, even though koto now holds it typed,
  with the person's choices, and can list every need open in a session tree
  in one read. A question asked in prose still lands in the band as "your
  turn", so the count says how many sessions stopped, not what is asked.
goals: |
  The band lists, under each top session the window shows, every need open
  in that session's tree, in koto's own words with its choices, from
  sessions still working as well as stopped ones, beside the harness's own
  waits. Its one count is the sum of those items, follows needs as they open
  and settle without a reload, and never reads as zero when koto can't be
  read.
upstream: docs/briefs/BRIEF-wo8-window-needs.md
---

# PRD: the window shows every open need per session tree

## Status

Draft

## Problem Statement

bunki's window opens its rail with a band headed "Waiting on you", and that
band's count is the one figure that says how much needs the person. Today it
holds sessions, not requests. A session enters it when the harness reports it
stopped on a prompt or dialog, when bunki holds a permission request from it,
or when it's a top session whose turn has ended. The home view lists the same
sessions under the line "N working · M waiting on you".

koto now lets a session record what it needs from the person as a typed need:
an ask, an action, a check or a review, with the options the person has and
what each one means. Recording it doesn't stop the session, and koto can list
every need open at a session and at the sessions below it in one read. The
window reads none of it. A session that raised a need and kept working reads
as Working; if it runs two levels below its top session, nothing in the band
hints at it. The person learns of the need when the session finally stops, or
when they open its conversation and read.

The band also counts what nobody recorded. A top session that ended its turn
with a question in its last paragraph is in the band as "your turn", and so is
one that ended its turn having asked nothing. The person opens each to find
out which.

## Goals

The person opens bunki's window and, under each top session it shows, sees
every need open at that session and the sessions below it, each in koto's text
with its choices and with whether the session that raised it is still working.
Permission prompts and dialogs the harness is holding sit in the same place.
The band's one count is the sum of those items, and it is what is asked of the
person and nothing else: a question asked only in prose adds nothing, and a
need from a tree the window doesn't show never appears. Needs settled
elsewhere leave the list without a reload, and when koto's records can't be
read the window says so instead of showing an empty list.

## User Stories

- As a person running three session trees on one machine, I want to open the
  window and see the confirmation a session two levels down asked for while it
  kept working, the choice a since-stopped session is waiting on, and the
  permission prompt a third tree is holding, each under its own tree's top
  session and counted as three, so that I can answer what's asked before any
  of it holds work up.
- As the same person, I want a need I answer from a terminal to leave the list
  and the count within seconds without touching the window, so that the count
  stays something I can trust.
- As a person with sessions in two workspaces, I want a need raised in a tree
  this window doesn't show to change nothing here, so that each window's count
  is about what it shows.
- As a person whose session ended its turn with a question in prose, I want
  that question to add nothing to the list, so that the list only holds what a
  session actually recorded, and I can still see the session's turn has ended
  from its mark.
- As a person whose koto store has become unreadable, I want the band to say
  the needs can't be read, so that an empty band never misleads me into
  thinking nothing is waiting.

## Requirements

### Functional

- **R1. Trees read.** A tree is a top session the window shows: a listed
  session of the window's workspace with no listed session above it, as the
  rail already places them, gone sessions excepted. For each tree, bunki-core
  reads the needs open at that session and at every session below it through
  koto's read scoped to that session. It never lists needs across the whole
  workspace or the whole machine.
- **R2. Which needs.** A need is shown when koto lists it as open in the
  tree's read and waiting on the person, whatever its kind: ask, action, check,
  review, or a kind koto adds later, shown by koto's name for it. A need koto
  lists as settled, or as closed on the person's relayed word, is not shown. A
  question one session in the tree is waiting on from another session is not
  shown.
- **R3. One session's records cover all of it.** A tree's needs include
  those raised while the top session's record continued under a later name
  after a close or a move, and those of every session and workflow below it on
  this machine. If koto's read can't give that from one name, bunki-core reads
  what it must to cover it, or koto's read is widened, and each need still
  counts once.
- **R4. What an item shows.** Each need shows, in this order: its kind in
  words; koto's text for it; its choices, each with its label and what
  choosing it means (confirmed, declined, overturned, done) in words; the
  session that raised it, by its listed name, with that session's mark word
  (so a need from a Working session reads apart from one from a stopped
  session), or by koto's name for it when the session isn't listed; and how
  long ago it was raised. A need with no choices shows no choice list.
- **R5. Text is text.** koto's text and choice labels render as plain text.
  Markup is never interpreted, control, bidirectional and invisible format
  characters show as escapes the way the permission card shows them, and a
  text past 2,000 characters is cut there with a way to show the rest.
- **R6. Choices are shown, not acted on.** In this feature a choice is not a
  control: nothing in an item settles the need or sends anything to a
  session.
- **R7. The harness's own waits.** A listed session in a tree that shows the
  Waiting mark (the harness holds it on a permission prompt, a question dialog
  or another dialog) is one item under that tree, counted once, whatever koto
  holds for it. Where bunki holds the permission request, the item is the
  permission card exactly as it is today, answerable as today. Where it
  doesn't, the item says what kind of wait it is and carries today's hand-off
  notice.
- **R8. Layout.** The band groups its items by tree. Each tree with at least
  one item shows its top session's mark, name and the number of items under
  it, then its items: the harness's waits first, then needs, oldest first.
  Trees come newest first, as the band orders sessions today. Selecting a tree
  heading selects its top session; selecting an item selects the session that
  raised it when that session is listed. A tree with no items doesn't show in
  the band. The home view lists the same trees and items, with permission
  cards answerable in place as today.
- **R9. One count.** The band's count, and the "M waiting on you" of the home
  view's line, is the sum of the items across the trees the window shows.
  With no items and every read answered, the band shows "Nothing is waiting on
  you." as today.
- **R10. Your turn no longer counts.** A session at its turn adds nothing to
  the band, the home view's list or the count, whether or not it has a parent.
  Its Your turn mark stays in the tree and the flat list, unchanged. A top
  session at its turn that has an open need shows in the band because of the
  need, not its turn.
- **R11. Nothing is inferred.** No item comes from a conversation's text, a
  closing line, a session's name or a mark other than Waiting. A session that
  asks in prose and records nothing adds no item.
- **R12. Live.** A need opened, settled or withdrawn in koto shows in or
  leaves the band within 10 seconds while the window is open, with no reload
  and no action by the person. A permission request keeps today's timing.
- **R13. Can't be read.** When a tree's read fails (koto can't be run, its
  store can't be read, it refuses, it answers out of shape or it runs past its
  time), that tree shows in the band with the line "This session's needs can't
  be read." in place of its needs, while its harness waits still show. The
  band then never shows "Nothing is waiting on you.", and its count and the
  home view's carry the words "and some can't be read". When the next read of
  that tree succeeds, its needs come back. A failure never shows as an empty
  tree.
- **R14. Nothing recorded is not a failure.** A top session that has never
  written anything to koto has no needs; its tree shows no needs and no error.
  bunki-core tells this case from an unreadable store by koto's own answer,
  never by guessing; if koto's answer can't tell them apart, koto's read is
  changed so it does.
- **R15. A part koto couldn't read.** When koto's answer for a tree lists
  parts of that tree it couldn't read, the tree shows its needs and the line
  "Some of this session's needs can't be read.", and R13's words show on the
  count.
- **R16. This machine only.** The window reads this machine's koto store
  only. A need raised on another machine is not shown and not counted, and
  nothing in the window claims to cover other machines.
- **R17. Before the first answer.** Until each tree's first read answers, the
  band holds its count the way it holds it today until lineage answers, so the
  first count drawn is a complete one.

### Non-functional

- **R18. Read-only.** bunki-core stays read-only. The new koto read is admitted
  by the existing guards as narrowly as the two koto reads it runs today: one
  exact argument shape with validated values, run with
  `KOTO_SESSION_BACKEND=local` and no other session setting, under the same
  time bound, and covered by the strace sentinel.
- **R19. Cost.** With 20 trees shown and a store of 1,000 sessions, the
  needs reads keep the 10-second bound of R12 and never stop the task list,
  conversation or step reads from answering within their own bounds. No more
  koto processes run at once for needs than a fixed cap the design states.
- **R20. koto stays apart.** Any change koto needs for this feature is a
  general read any program can use. koto's code, docs and tests don't name
  bunki.
- **R21. koto versions.** With a koto too old to give R14's distinction, the
  band shows R13's line for every tree, and the line says koto must be
  updated. bunki never shows needs it can't vouch for.
- **R22. Words and signals.** Every word a person reads says "session", never
  "task". Nothing reaches the person outside the window: no notification,
  sound or badge. Gold marks the band and its items as it marks the band
  today.
- **R23. Accessible.** Tree headings and items are reachable and readable by
  keyboard and screen reader the way band entries are today, and an item's
  choices read as a list.

## Acceptance Criteria

- [ ] AC1 (R1, R2, R4, R7, R8, R9). With three trees on one host, one holding
  an ask raised by a Working session two levels below the top, one an ask from
  a session that has since stopped, and one a permission request bunki holds,
  the band shows three trees, each with one item, and the count 3; the two
  needs show koto's text and each choice with its meaning; the first shows its
  raiser's Working mark word and the second its raiser's stopped mark word;
  the third shows the permission card.
- [ ] AC2 (R12). Settling the second need with koto from a terminal makes it
  leave the band and the count read 2 within 10 seconds, with no reload.
- [ ] AC3 (R1). A need raised in a session tree of another workspace, while
  this window shows only its own, changes neither the count nor any shown
  tree.
- [ ] AC4 (R10, R11). A top session that ends its turn with a question in its
  closing message and records nothing in koto adds no item and leaves the
  count unchanged; it shows the Your turn mark in the tree.
- [ ] AC5 (R13). With koto's session store made unreadable, every tree with a
  top session shows "This session's needs can't be read.", the band doesn't
  show "Nothing is waiting on you.", and the count carries "and some can't be
  read". Making the store readable again brings the needs back within 10
  seconds.
- [ ] AC6 (R14). A top session that never wrote to koto shows no needs and no
  error line, with the store readable.
- [ ] AC7 (R2). In a tree whose sessions hold one open ask, one action, one
  check and one review, all waiting on the person, plus one settled need and
  one question waiting on another session, the tree shows four needs, each
  with its kind in words.
- [ ] AC8 (R3). A need raised after the top session's koto record continued
  under a later name shows under that tree, once.
- [ ] AC9 (R3, R9). A need returned by two trees' reads is counted once.
- [ ] AC10 (R5). A need whose text holds a right-to-left override, Markdown
  and 3,000 characters shows the override as an escape, the Markdown as plain
  characters, and the first 2,000 characters with a control that shows the
  rest.
- [ ] AC11 (R6). An item's choices are not buttons or links, and selecting
  them sends nothing to koto or niwa (the fake koto and niwa logs show no
  write).
- [ ] AC12 (R7). A session held on a dialog bunki doesn't hold is one item
  under its tree with the dialog kind and the hand-off notice, counted once.
- [ ] AC13 (R8). In a tree with a harness wait and two needs raised a minute
  apart, the wait shows first, then the older need, then the newer; the
  heading shows the number 3; selecting the heading selects the top session.
- [ ] AC14 (R15). When koto's answer lists an unreadable part, the tree shows
  its needs and "Some of this session's needs can't be read.".
- [ ] AC15 (R17). On first load with a tree whose read hasn't answered, no
  count is drawn until it does or fails.
- [ ] AC16 (R18). The read-only check and the strace sentinel pass with the
  new koto shape and fail on a planted extra flag or value.
- [ ] AC17 (R19). With 20 trees and a 1,000-session store, a need settled in
  koto leaves the band within 10 seconds, and task list and conversation
  reads keep answering within their bounds during the reads.
- [ ] AC18 (R20). koto's repository holds no mention of bunki after any koto
  change this feature makes.
- [ ] AC19 (R21). With a koto that lacks the distinction, every tree shows the
  can't-be-read line naming the koto update.
- [ ] AC20 (R22, R23). The words test, the core word check, the notification
  lint and the gold lint pass; a keyboard user reaches each heading and item
  and a screen reader reads an item's choices as a list.

## Out of Scope

- Settling a need from the window: controls on the choices, the write to koto,
  telling the session that raised it, and "not yet".
- Showing what a stopped session waits for (checks, another session, a time,
  the next instruction), telling an armed stop from an unarmed one, marking
  which needs a session is stopped on, and whether an unarmed stop counts.
- Desktop notifications of any kind.
- Reading context, problem or each option's reason for a need; the item shows
  what koto's tree read carries.
- Needs raised on another machine.
- Whether a session counts as interactive, and how the window starts sessions.
- Changes to the permission card or how bunki takes permission requests.

## Known Limitations

- **A top session at its turn drops out of the band.** Until sessions declare
  that they wait for their next instruction, a top session that finished and
  wants one shows only its Your turn mark in the tree, not in the band. The
  band holds only what's recorded.
- **koto must be updated first.** The window needs a koto whose read can tell
  an unreadable store from a session with no records. Until that koto ships,
  the band says needs can't be read.
- **A tree is bunki's, its contents are koto's.** The band's trees come from
  niwa's lineage as the rail draws them; a tree's needs come from koto's links
  between sessions. A session dispatched without koto's link to its parent
  keeps its needs in a tree of its own in koto, which this window doesn't
  read unless that session is itself a top session here.

## Decisions and Trade-offs

- **Layout: grouped under each tree, with a figure per tree.** The band
  becomes a list of trees, each headed by its top session and the number of
  items under it, rather than a flat list of items each naming its tree. The
  coordinator fixed that items sit under their tree; a figure per tree costs
  one number and tells the person which tree to open first. Items are ordered
  oldest first within a tree because the oldest need has waited longest;
  trees keep the band's newest-first order so the role-grouped rail and the
  band read the same way.
- **Read frequency: on the window's 5-second cycle, bound by 10 seconds.** The
  page already refreshes its list every 5 seconds, so needs are read on that
  cycle and shown within two of them. A push from koto was rejected: koto has
  no watch, and adding one for this window would make koto serve a reader it
  must not know.
- **Needs from another machine: not shown.** bunki reads koto with its local
  backend only, because the cloud listing takes far longer than a read can
  wait, and the trees the window shows are this machine's sessions. Showing a
  tree's needs from other machines would mean a second, slower read whose
  failures look like this one's; it's left out and stated.
- **Harness waits are items, not a second list.** A permission prompt, a
  question dialog and another dialog all stop the session on the person and
  are typed by the harness, which stays their source. Each is one item in its
  tree. Leaving question dialogs out of the count would hide a stop the
  person must answer.
- **Your turn leaves the count.** A session at its turn has recorded nothing
  asked of the person, and the count is now what's asked. Keeping it would
  make a prose question count, which this feature rules out. Its mark stays
  where it is.
- **A failed read is shown per tree.** Failing the whole band on one tree's
  failure would hide needs that read fine. Each tree says it can't be read,
  and the count says some can't.
- **Room for later work.** Each item is keyed by koto's identity for the need,
  so a later change can settle it in the window without reshaping the list;
  the choices are already drawn where controls would go. Each tree heading
  has the top session's mark, the place a later change can show what the
  session waits for. Neither is built here.
- **Requirements this replaces.** This PRD replaces, for the band and the home
  view's waiting list and count, R13 and R14 and the band sentence of R18 of
  PRD-bunki-visual-design-adoption, the waiting list and count of its R22,
  and R3 of PRD-bunki-permission-requests. R1 and R2 there (the Waiting mark)
  and R3 of PRD-bunki-gone-and-destroy (a gone session never asks for
  attention) still hold.
