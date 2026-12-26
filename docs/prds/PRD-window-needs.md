---
schema: prd/v1
status: In Progress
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
  and settle without a reload, and never reads as complete when koto can't
  be read.
absorbed:
  - docs/briefs/BRIEF-window-needs.md
---

# PRD: the window shows every open need per session tree

## Status

In Progress

Absorbed [BRIEF-window-needs](docs/briefs/BRIEF-window-needs.md); carried in Absorbed Brief.

## Absorbed Brief

The feature frames one gap: the window's "Waiting on you" band guesses from
session state, one entry per session, so a need a session records in koto
while it keeps working shows nowhere until the session runs out of work and
stops, the latest moment to be asked. The outcome is a band that, under each
top session the window shows, lists every need open in that session's tree in
koto's own words with its choices, from working and stopped sessions alike,
beside the permission requests the harness holds, under one count that is
what is asked of the person and nothing else. Five journeys exercise it (three
trees seen at once, a need settled from a terminal, a need from a tree the
window doesn't show, a question asked only in prose, and an unreadable koto
store); the User Stories below carry them. The boundary holds settling a need
in the window, what a stopped session waits for, notifications, inference
from prose or state, and any change to the permission card outside, and asks
that room be left for settling and for wait display without building either.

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
  and the count within 10 seconds without touching the window, so that the
  count stays something I can trust.
- As a person with sessions in two workspaces, I want a need raised in a tree
  this window doesn't show to change nothing here, so that each window's count
  is about what it shows.
- As a person whose top session ended its turn with a question in prose, I
  want that question to add no item and nothing to the count, while the
  session still shows apart as having ended its turn, so that the count holds
  only what a session recorded and I still don't lose sight of it.
- As a person whose koto store has become unreadable, or whose koto is too old,
  I want the band to say the needs can't be read, so that an empty band never
  misleads me into thinking nothing is waiting.

## Definitions

- **Tree.** A listed session of the window's workspace with no listed session
  above it in the rail, as the rail places sessions from niwa's lineage, and
  every session below it. A gone session is never a tree. The top session is
  the tree's first session.
- **Need.** An entry in koto's read for a tree whose `waiting_on` is the
  person (`person:owner`) and whose `kind` is `open` or `carried`. An entry
  whose `kind` is `settled-on-intent` (closed on the person's relayed word), a
  settled entry, and an entry waiting on a session rather than the person are
  not needs. A need's kind is koto's `need_kind`: `ask`, `action`, `check`,
  `review`, or another value koto adds later.
- **Harness wait.** A listed session showing the Waiting on you mark: the
  harness holds it on a permission prompt, a question dialog or another
  dialog.
- **Item.** One need or one harness wait. Items are what the band lists and
  counts.
- **Mark words.** The words bunki shows for a session's mark: "Working",
  "Waiting on you", "Your turn", "Not running", "Unknown".

## Requirements

### Functional

- **R1. Trees read.** For each tree, bunki-core reads the needs open at the
  top session and every session below it through koto's read scoped to that
  session. It never lists needs across the whole workspace or the whole
  machine.
- **R2. Which needs.** Every need, as the definitions say, is shown, whatever
  its kind. A kind bunki doesn't know shows as koto's own word for it.
- **R3. A top session's whole record.** A tree's needs include those raised
  after koto continued the top session's record under a later name (after the
  session was closed and resumed, or moved), and those of every session and
  workflow koto links below it on this machine. Each need is one item, keyed
  by koto's identity for it (`<session>/<decision id>`), however many names
  or trees it was read under. When two trees' reads return the same need, it
  shows and counts once, under the tree that comes first in the band.
- **R4. What an item shows.** A need shows, top to bottom: its kind as a word
  ("Ask", "Action", "Check", "Review", or koto's word); koto's text for it; its
  choices as a list, each with its label and what choosing it means, in words
  ("confirms", "declines", "overturns", "marks done"); then one line with the
  session that raised it and that session's mark word, or koto's name for the
  session and no mark word when it isn't listed, and the age since it was
  raised in the band's existing age form ("5m", "2h", "3d"), refreshed each
  cycle. A need with no choices shows no choice list. A harness wait shows as
  R7 says.
- **R5. Text is text.** koto's text and choice labels render as plain text:
  Markdown and HTML show as their characters. Control, bidirectional,
  zero-width and other invisible format characters, newlines and tabs
  excepted, show as `\u` escapes (`\u202e`). A text over 2,000 characters
  shows its first 2,000, never cut inside an escape, then "(shortened)" and a
  "Show all" button that shows the whole text in place.
- **R6. Choices are shown, not acted on.** A choice is list text, not a button
  or link. Nothing in an item settles a need or sends anything to koto, niwa
  or a session.
- **R7. Harness waits.** A harness wait is one item under its tree. Where
  bunki holds the permission request, the item is the permission card as it
  is today, answerable with Allow once and Deny. Where it doesn't, the item
  names the wait ("Permission prompt", "Question", "Dialog") and carries the
  hand-off notice with its Copy control. A question dialog whose text holds
  the tag koto gives a need of the same tree (`[need <identity>]`) is that
  need: it shows once, as the need, with the hand-off notice, and counts
  once. Only a dialog without such a tag is an item of its own. A session
  that is a harness wait and also raised other needs gives one item for the
  wait plus one per other need.
- **R8. Layout.** The band groups items by tree. A tree with at least one item
  shows a heading (the top session's mark, name and the number of items in
  the tree), then its harness waits, then its needs, oldest first. Trees with
  items come newest first by the top session's start, the band's order today.
  Selecting a heading selects the top session; selecting an item selects the
  session that raised it, or the top session when the raiser isn't listed.
  The home view lists the same trees and items in the same order, with
  permission cards answerable in place.
- **R9. One count.** The band's count, shown beside "Waiting on you", and the
  M of the home view's line "N working · M waiting on you", is the number of
  items across all trees. With no items and every tree's read answered, the
  band shows no count and says that nothing waits: "Nothing in this workspace
  is waiting on you on this computer." in a window with a workspace, and
  "Nothing on this computer is waiting on you." on a page with no window
  workspace. A window that has yet to choose a workspace, or whose workspace
  niwa no longer lists, shows no count and says "Choose a workspace to see
  what's waiting on you."
- **R10. Turn ended.** A session at its turn adds no item and nothing to the
  count. Below the trees with items, the band shows the heading "Turn ended"
  followed by each top session at its turn that has no item, newest first,
  with its mark, name and age, uncounted and selectable. A session at its
  turn that has a listed session above it shows nowhere in the band. A top
  session at its turn with an item shows as a tree (R8), never under "Turn
  ended" as well; one whose tree's read failed and that has no item shows under
  "Turn ended" (R13). The home view shows the same part after its list.
- **R11. Nothing is inferred.** No item comes from conversation text, a
  closing line, a session's name, or a mark other than Waiting on you.
- **R12. Live.** The page reads every tree each cycle: every 5 seconds, or up
  to 7 when reading all the trees takes long (bunki#215). A need opened,
  settled or withdrawn in koto shows in or leaves the band, and the count
  follows, within 10 seconds while the window is open, with no reload. Harness
  waits keep the timing they have today. The 10 seconds hold while koto
  answers a read within 3 seconds. A slower koto isn't cut there: its read may
  take up to 30 seconds, and the need shows with the page's next request after
  it ends, at most 7 seconds later. With two reads at once, a tree can first
  wait for the slow reads ahead of it; every tree gets its turn. After a slow
  read koto rests 8 seconds before it reads that tree again, so a change made
  meanwhile waits for the read under way, the rest and the next read
  (bunki#358).
- **R13. Can't be read.** When a tree's read fails (koto can't be run, its
  store can't be read, it refuses, its answer is out of shape, or it runs past
  30 seconds), the tree keeps its place, its harness waits and the needs of
  its last good read, with the line "This session's needs can't be read." A
  tree with nothing to show isn't drawn for a failed read. While any tree's
  read is failed, the band never says that nothing waits (R9), and the
  count beside "Waiting on you" and the home view's line both end with "·
  incomplete", with "Some sessions' questions can't be read." as the hover
  text and in the heading's name. A read koto is still at isn't a failed one:
  while a tree's first read is, the ending is "· reading" ("Some sessions'
  questions are still being read."), and once a tree's last answer came over 20
  seconds ago and its next is still being read, "· may be old" ("Some
  sessions' questions may be out of date."). Only the first of the three that
  holds shows, and the heading stays on one line. With nothing to count,
  there's no 0: the band says the ending's sentence. When a tree's next read
  succeeds, its needs come up to date and its line goes.
- **R14. Nothing recorded is not a failure.** A top session that has never
  written to koto has no needs and no error line. bunki-core tells that case
  from an unreadable store from koto's answer alone, and koto's read gives a
  distinct answer for each.
- **R15. A part koto couldn't read.** When koto's answer for a tree has a
  non-empty `unread` list, the tree shows its needs and the line "Some of this
  session's needs can't be read.", and the count carries R13's ending.
- **R16. This machine only.** The window reads this machine's koto store only.
  A need raised on another machine is not shown and not counted, and no text
  in the window says it covers other machines.
- **R17. Before the first answer.** Until every tree has had one read answer,
  fail or turn out slow (it runs past 3 seconds, or finds both slots taken
  twice), the band shows "Waiting on you" with no count and the line "Reading
  needs...", and the home view's line shows only "N working".

### Non-functional

- **R18. Read-only.** bunki-core stays read-only. The new koto read is admitted
  by the read-only check and the strace sentinel as one exact argument shape
  whose only variable value is a validated session name, run with
  `KOTO_SESSION_BACKEND=local` and no other `KOTO_SESSION_` variable. The check
  fails on any added flag, changed word, unvalidated value or added variable.
- **R19. Cost.** At most 2 koto needs reads run at once, one for a tree, each
  cut at 30 seconds. With 20 trees and a store of 1,000 sessions, R12's 10 seconds
  holds, and the page's task list and conversation reads keep answering
  within their 4-second page timeout. koto's read at the top session of a
  1,000-session store holding 200 open needs answers within 0.5 seconds on
  the machine the feature's demo runs on, recorded in the demo.
- **R20. koto stays apart.** Any change koto needs is a general read any
  program can use; no file in koto's repository mentions bunki.
- **R21. koto versions.** With a koto whose answer doesn't give R14's
  distinction, every tree with an item shows "This session's needs can't be
  read. Update koto to read them." in place of R13's line, and the heading
  carries R13's ending.
- **R22. Words and signals.** Every word a person reads says "session", never
  "task". Nothing reaches the person outside the window: no notification,
  sound or badge. Gold colours the band while it has an item, and its items;
  "Turn ended" uses no gold beyond the Your turn mark.
- **R23. Accessible.** Each tree heading, item and "Turn ended" entry is
  reachable with Tab and selectable with Enter. An item's choices are a list
  element whose entries are list items.

## Acceptance Criteria

- [ ] AC1 (R1, R8, R9). Three trees on one host: one with an ask raised by a
  Working session two levels below the top, one with an ask from a session
  now at its turn, one with a permission request bunki holds. The band shows
  three tree headings each with the number 1, and the count 3.
- [ ] AC2 (R4). In AC1, the first need shows "Ask", its text, each choice's
  label with its meaning word, and its raiser's name with "Working"; the
  second shows its raiser with "Your turn"; both show an age like "1m".
- [ ] AC3 (R7). In AC1, the third tree's item is the permission card, and
  Allow once answers it as today.
- [ ] AC4 (R12). Settling the second need with koto from a terminal makes it
  leave the band and the count read 2 within 10 seconds with no reload;
  raising a new need makes it appear within 10 seconds; withdrawing it makes
  it leave within 10 seconds.
- [ ] AC5 (R1). A need raised in a tree of another workspace, while this
  window shows its own, changes neither the count nor any shown tree.
- [ ] AC6 (R10, R11). A top session that ends its turn with a question in its
  closing message and records nothing in koto adds no item, leaves the count
  unchanged, and shows under "Turn ended".
- [ ] AC7 (R10). A session at its turn with a listed session above it shows
  nowhere in the band or the home view's list; a top session at its turn with
  an open need shows as a tree with that need, not under "Turn ended".
- [ ] AC8 (R13). With koto's session store made unreadable, every tree with an
  item shows "This session's needs can't be read.", the band doesn't say
  that nothing waits, and the band's heading and the home view's line
  end with "· incomplete". Restoring the store brings the needs back within 10
  seconds.
- [ ] AC9 (R13). With a fake koto that, for one of two trees, exits
  unexpectedly, prints a non-JSON answer, or never ends (one run each, the
  last with a short limit), that tree shows the can't-be-read line and its harness wait, and the
  other tree's needs and count share are unchanged.
- [ ] AC10 (R13). With no koto on the search path, every tree with an item
  shows the can't-be-read line, and with no item in any tree the band says
  "Some sessions' questions can't be read." and shows no count.
- [ ] AC11 (R14). With the store readable, a top session that never wrote to
  koto shows no needs and no error line.
- [ ] AC12 (R2). A tree holding, all waiting on the person, one open ask, one
  action, one check, one review and one of kind `poll`, plus one settled need,
  one `settled-on-intent` entry and one question waiting on a session, shows
  five needs with "Ask", "Action", "Check", "Review" and "poll".
- [ ] AC13 (R3). A need raised in the top session's later record (the top
  session closed and resumed so koto continued it under a new name) shows
  under that tree, once.
- [ ] AC14 (R3). A fake koto returning the same need identity in two trees'
  answers gives one item, under the first tree, and a count of 1.
- [ ] AC15 (R5). A need whose text holds `\u202e`, `**bold**`, `<b>x</b>` and
  3,000 characters shows `\u202e` as that escape, the Markdown and HTML as
  plain characters, the first 2,000 characters with "(shortened)", and "Show
  all" reveals the rest; a 2,000-character text shows whole with no
  "(shortened)"; a choice label with a zero-width space shows it escaped.
- [ ] AC16 (R6). An item's choices contain no button or link element, and
  clicking one leaves the fake koto and niwa logs with no new call.
- [ ] AC17 (R7). A session held on a question dialog bunki doesn't hold is one
  item "Question" with the hand-off notice; a Waiting on you session that also
  raised one need its dialog doesn't tag gives two items and adds 2 to the
  count.
- [ ] AC17b (R7). A session held on a question dialog whose text holds
  `[need <identity>]` for an open need of the same tree gives one item, the
  need, with the hand-off notice, and adds 1 to the count; the same tag
  naming a need of another tree, or no open need, leaves the dialog its own
  item.
- [ ] AC18 (R8). With two trees whose top sessions started a minute apart, the
  newer shows first; in a tree with a harness wait and two needs raised a
  minute apart, the wait shows first, then the older need, then the newer,
  and the heading shows 3; selecting the heading selects the top session and
  selecting a need selects its listed raiser; a tree with no items has no
  heading; the home view shows the same order.
- [ ] AC19 (R9). With every read answered and no items, the band shows
  "Nothing in this workspace is waiting on you on this computer." and no
  count, also while a session of another workspace waits, and the home view's
  line reads "N working · 0 waiting on you". A page with no window workspace
  shows "Nothing on this computer is waiting on you.".
- [ ] AC20 (R15). When koto's answer has one `unread` entry, the tree shows
  its needs and "Some of this session's needs can't be read.", and the count
  ends with "· incomplete".
- [ ] AC21 (R16). A need in a session record that exists only in koto's cloud
  store, not this machine's, is not shown or counted.
- [ ] AC22 (R17). On first load, with one tree's read held by the fake koto
  for 2 seconds, the band shows "Reading needs..." and no count until it
  answers, then the count.
- [ ] AC23 (R18). The read-only check passes with the new shape and fails, in
  its self-test, on each planted violation: an added flag, a changed word, an
  unvalidated session value, an added `KOTO_SESSION_` variable. The strace
  sentinel's run exercises the new shape.
- [ ] AC24 (R19). With 20 trees and a fake koto that takes 0.5 seconds per
  read, no more than 2 needs reads run at once (counted from the fake's log),
  every task list and conversation read answers within 4 seconds, and a need
  removed from any tree's answer leaves the band within 10 seconds.
- [ ] AC25 (R19). The real koto's read, at a top session of a 1,000-session
  store holding 200 open needs, answers within 0.5 seconds on the machine
  the demo runs on, with the machine and the timing recorded in the demo.
- [ ] AC26 (R20). `git grep -i bunki` in koto's repository after any koto
  change this feature makes finds nothing.
- [ ] AC27 (R21). With a fake koto answering the old way (the same refusal for
  an unreadable store and an unknown session), every tree with an item shows
  "This session's needs can't be read. Update koto to read them."
- [ ] AC28 (R22). The words test, the core word check, the notification lint
  and the gold lint pass over the new views.
- [ ] AC29 (R23). A rendered band test tabs to every heading, item and "Turn
  ended" entry in order, Enter selects each, and each item's choices are a
  `ul` of `li`.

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
- Remembering which items the person has seen, and sorting or filtering
  controls on the band.
- Changes to marks, the rail's tree, how the window starts sessions, or
  whether a session counts as interactive.
- Changes to the permission card or how bunki takes permission requests.

## Known Limitations

- **"Turn ended" is a stopgap.** A top session that finished and wants its
  next instruction has nothing in koto to say so yet. It shows under "Turn
  ended", uncounted, until sessions can declare what they wait for; then that
  part gives way to what they declare.
- **koto must be updated first.** The window needs a koto whose read tells an
  unreadable store from a session with no records. Until that koto is
  released, the band says needs can't be read and asks for an update.
- **A tree is bunki's, its contents are koto's.** The band's trees come from
  niwa's lineage as the rail draws them; a tree's needs come from koto's links
  between sessions. A session started without koto's link to the session that
  started it keeps its needs in a koto tree of its own, which this window
  reads only if that session is itself a top session here.

## Decisions and Trade-offs

- **Layout: grouped under each tree, with a number per tree.** The band
  becomes a list of trees, each headed by its top session and its number of
  items, rather than a flat list of items each naming its tree. Items sit
  under their tree by the feature's terms; a number per tree costs one figure
  and tells the person which tree to open first. Items are oldest first
  within a tree because the oldest has waited longest; trees keep the band's
  newest-first order.
- **Read frequency: every 5 seconds, up to 7 with many trees, bound by 10
  seconds.** The page already refreshes every 5 seconds, and few trees are read
  as often. Each read runs koto over the whole session store, so with many
  trees the cycle lasts four times its reads, at most 7 seconds, which
  with a koto that answers within 3 seconds makes 10. koto slows down as its
  store grows, so a slower read goes on, up to 30 seconds, and the band says
  what it doesn't know yet rather than cut every read and never show a
  question (bunki#358). A read can also wait behind the page's
  requests while a niwa listing runs (bunki#215). A push from koto was
  rejected: koto has no watch, and adding one for this window would make koto
  serve a reader it mustn't know.
- **Needs from another machine: not shown.** bunki reads koto with its local
  backend only, because the cloud listing takes far longer than a read can
  wait, and the trees the window shows are this machine's sessions. A second,
  slower read whose failures look like this one's isn't worth it here.
- **Harness waits are items, dialogs included.** A permission prompt, a
  question dialog and another dialog all stop the session on the person and
  are typed by the harness, which stays their source. Each is one item.
  Leaving dialogs out of the count would hide a stop the person must answer.
  bunki's first-version reviewer agreed.
- **Your turn leaves the count; top sessions keep an uncounted place.** A
  session at its turn recorded nothing asked of the person, so it adds no
  item and nothing to the count, and a prose question can't count. Dropping
  top sessions from the band altogether was the first draft; bunki's
  first-version reviewer pointed out that a top session asking in prose would
  then be visible only by its mark until sessions can declare their waits.
  The band keeps them in their own uncounted "Turn ended" part, apart from
  the items, so the list of what's asked still holds only records. Sessions
  below a top session drop now: the session above them reads them, not the
  person.
- **A failed read is shown per tree.** Failing the whole band on one tree's
  failure would hide needs that read fine. Each tree with an item says it can't
  be read, and the count ends "· incomplete".
- **koto changes its read, bunki doesn't guess.** Today koto answers an
  unreadable store and a session with no records the same way. bunki could
  look at koto's store on disk to tell them apart, but that ties bunki to
  koto's layout. koto's read gives a distinct answer instead, as a general
  improvement.
- **Room for later work.** Each item is keyed by koto's identity for the need,
  so settling it in the window later doesn't reshape the list, and the
  choices are drawn where controls would go. Each tree heading carries the
  top session's mark, where what it waits for can later show. Neither is
  built here.
- **Requirements this replaces.** This PRD replaces, for the band and the home
  view's waiting list and count, R13, R14 and the band sentence of R18 of
  PRD-bunki-visual-design-adoption, the waiting list and count of its R22 and
  the criteria that test them, and R3 of PRD-bunki-permission-requests. R1 and
  R2 there (the Waiting on you mark) and R3 of PRD-bunki-gone-and-destroy (a
  gone session never asks for attention) still hold.
