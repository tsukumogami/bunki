---
schema: prd/v1
status: In Progress
problem: |
  bunki's window asks bunki-core for everything on its own timers, one request
  per kind of fact, and redraws whole whenever any answer arrives. So a session
  that stops shows its mark, what it waits for and its question at three
  different moments, a message the person sent takes seconds to appear, a
  conversation they had open is fetched from nothing when they return to it,
  one slow niwa answer marks the whole window lost, and a window nobody touches
  keeps starting niwa and koto.
goals: |
  What the window says about a session comes from one place bunki-core keeps
  current, and the window is told when it changes. A stop shows whole within
  two seconds, a sent message within one and a reply within two of being
  written; a change to one session leaves everything else as it was; a slow or
  unreadable source marks only what it feeds; and while no session changes,
  bunki starts nothing to learn a session's state or read its turns.
upstream: docs/briefs/BRIEF-bunki-window-store.md
---

# PRD: the window follows its sessions from one kept-current source

## Status

In Progress

## Problem Statement

A person leaves bunki's window open beside their other work and glances at it
to learn which session needs them. The window can't be read at a glance,
because it's put together from separate answers that don't arrive together.

The page asks bunki-core for the session list every five seconds, for a change
count every second, and for needs, waits, modes, workflow steps, lineage and
the open conversation on timers of their own. bunki-core mostly answers by
running niwa or koto again. A session that stops therefore changes its mark on
one answer, gains its wait line on another and has its question listed on a
third, seconds apart, and in between the row disagrees with itself. A message
the person sends waits first for a full session listing, then for niwa, then
for the next read of the conversation.

The page also holds nearly everything in one place and redraws all of it on
every answer, changed or not. Selecting another session throws the open
conversation away, along with a half-written message, and going back starts
from an empty pane. When niwa takes too long to list sessions, the page
declares the connection to bunki lost and marks every session unknown, though
bunki-core is running and the conversation could still be followed. A
conversation bunki can't find is asked for again on every refresh.

All this asking costs the same whether or not anything happens. With a few
dozen sessions listed, an untouched window starts niwa and koto many times a
minute to be told what bunki already knew.

## Goals

- The person can believe the window at a glance: what it says about a session
  is one consistent statement, and what it's doing and waits for is at most
  seconds old.
- What the person was doing is left alone when a session they aren't looking at
  changes.
- Trouble with one source shows on what that source feeds, and clears by
  itself.
- An idle window costs next to nothing, and a maintainer can see what a change
  makes the page redraw.

## User Stories

- As someone running twenty sessions, I want a session that stops to say so and
  say what for in one step, so that a glance tells me whether it's mine to
  answer.
- As someone answering a session, I want my message in the conversation when I
  send it and the reply as it's written, so that I can hold a conversation.
- As someone comparing five sessions, I want each one I've opened there at once
  when I return, with my half-written message still in it, so that moving
  between them costs nothing.
- As someone on a loaded machine, I want a slow session list to say it's out of
  date while my open conversation keeps going, so that I can carry on working.
- As someone with several windows open, one per workspace, I want each to be
  told of changes as promptly as a single one, so that I can keep them all
  open.
- As someone who sends messages to sessions I started in a terminal, I want
  that to keep working as it does, so that using bunki doesn't mean moving my
  sessions into it.
- As a bunki maintainer, I want to count what each part of the page redraws, so
  that I can tell whether a change made the window restless again, and to count
  what an idle bunki starts, so that I can tell whether it went back to asking.

## Requirements

### Terms

- **Session content**: everything the window says about a session: its name,
  place in the list, mark, wait line, conversation, needs, workflow step,
  permission request, who started it and whether it can be messaged.
- **Stop**: the moment the harness records that a session stopped working,
  whether its turn ended or it's held on a permission request, a question or a
  dialog. The record is the session's own status record turning idle or
  waiting, or, when it's written first, the line that ends the turn in its
  conversation record. Times "from the stop" count from the earlier of the two.
- **Wait line**: the words under a stopped session's name saying what it waits
  for.
- **Change**: a difference in session content the window shows. An age counting
  up is not one.
- **Part**: a piece of the page that redraws by itself: one session's row, the
  list "Waiting on you", the open conversation, one of its items, the message
  box, the workflow step line, the home view and the top bar at least.

### Functional

- **R1. One source.** All session content the page shows comes from one record
  bunki-core keeps, in which each fact has one named origin (a harness file,
  niwa, koto, or bunki-core's own state). No part of the page asks for session
  content on a timer.
- **R2. The window is told.** When session content changes, bunki-core tells
  every window that shows it, without the window asking.
- **R3. A stop shows whole.** When a session stops, its mark and its wait line
  change together, in one redraw of its row, within 2 seconds of the stop. The
  wait line comes from a read the stop itself sets off.
- **R4. The two stops that can take longer.** (a) A session interrupted or
  ended in a way that leaves no turn-end record shows its mark and wait line,
  still together, within 5 seconds, since nothing but a settling time tells it
  from a turn still being written. (b) When everything the stop asked of koto
  and niwa takes more than 1.5 seconds in all, the mark shows by itself within
  the 2 seconds and the wait line follows, in one further change, when the
  answer comes. When both hold, the mark shows by itself within the 5 seconds.
- **R5. The need follows once.** A need the stopping session raised joins
  "Waiting on you" as one further change, within 10 seconds of koto listing it,
  under the terms of R12 in `PRD-window-needs.md`.
  It moves no row of the session list and no scroll position.
- **R6. Other sessions stay put.** A change to one session changes no other
  session's name, mark, wait line or place, except where the changed fact is
  part of what they say: a wait line that names the changed session, a tree
  that gains or loses it, and the places the list's own order gives a session
  whose mark becomes Not running or Session gone. A session nothing changed
  about keeps the same mark, word and wait line for as long as nothing changes.
- **R7. What the person was doing survives.** A half-typed message, the reading
  position in the conversation, the scroll position of the session list and the
  selected session are kept while other sessions change, and while the open one
  does.
- **R8. Drafts are kept across sessions.** Text typed for a session and not
  sent is still in its message box when the person selects another session and
  returns, for as long as the window's page is loaded. So is a message bunki
  hands back because it couldn't be delivered: it's never removed from
  bunki-core before the window has it kept.
- **R9. Opened conversations are there at once.** Selecting a session whose
  conversation the window has already shown draws that conversation in the same
  redraw as the selection, with no empty or loading pane, for at least the ten
  most recently opened sessions. If it had moved on, it's brought up to date
  within 1 second.
- **R10. A sent message shows at the press.** Within 1 second of the person
  pressing Send, the message is in the conversation, marked as theirs and with
  a state that says which of these holds: it's on its way; niwa took it and the
  session's record doesn't hold it yet; it was refused; or bunki can't tell
  what happened to it. Once the record holds it, it shows once, never twice.
  The text of a refused message, or of one bunki can't tell about, can be put
  back in the message box. A message held until the turn ends isn't a sent one:
  it shows where held messages show today until bunki sends it.
- **R11. Sending doesn't wait on a listing.** A send to a listed session goes
  to niwa without waiting for niwa to list every session first. A session that
  can't be messaged is still refused as it is today.
- **R12. A reply shows as it's written.** A new item in the record of an open
  conversation shows within 2 seconds of being written.
- **R13. Listing trouble marks the list.** When niwa's listing of sessions
  fails, or has run 10 seconds with no answer, the session list says within 1
  second that it's out of date and keeps what it last showed, marks included
  where bunki-core still reads them itself. The open conversation goes on
  updating and messages can still be sent. The words name the list and niwa,
  not the connection to bunki. A listing that failed or was given up is tried
  again within 10 seconds. When niwa answers, the list is current within 5
  seconds of the answer, with no click. Before niwa's first answer there's
  nothing to keep, so the list says it's waiting for niwa.
- **R14. Each source marks its own part.** A koto or lineage read that fails
  marks only what that read feeds, and the mark goes when a later read answers.
  Each keeps what it does today on a failed read: needs stay as last read, with
  the line that some can't be read; the wait line and the workflow step say
  they can't be read; and sessions keep the places the last lineage answer gave
  them.
- **R15. An unreadable conversation is said once.** Opening a conversation that
  bunki can't find or read says so once, and it isn't asked for again until the
  person opens it again or bunki-core learns that its record changed. A
  selected session that leaves the list keeps the conversation it showed and
  says it's no longer listed.
- **R16. A lost connection is only that.** "Lost connection to bunki." shows
  only when the window can't reach bunki-core. It shows within 15 seconds of
  the loss. While it shows, the rows and the conversation stay, every mark is
  Unknown, and nothing is started or sent until bunki answers, as today. The
  window tries again at least every 5 seconds, and on success
  shows the current state of everything within 2 seconds, with nothing that
  changed in between missing. A bunki-core that was restarted refuses the
  window's credential, and the window says what it says today for that.
- **R17. Quiet when idle.** While no session changes and nobody touches the
  window, bunki starts no niwa or koto process to learn a session's state
  (whether it's working, stopped or waiting, and what for) or to read its
  turns. It may still ask niwa which sessions exist, at most once a minute, and
  which session started which, at most once a minute per workspace, when nothing
  suggests the answer changed, and koto for needs and workflow steps, no more often than
  today, but for a cycle of needs reads that may end up to a quarter of a second
  early, until koto can say that they changed. A wait or mode read that failed
  may be tried again after 5, 10, 30 and 60 seconds and then every 5 minutes
  until it succeeds, and a session's mode may be read once when bunki's own mark
  that a person is there runs out; a failed listing is tried again as R13 says.
- **R18. Asked once for all windows.** A question bunki-core has to put to niwa
  or koto is put once, however many windows show the answer.
- **R19. Several windows.** With six windows open on one bunki-core, each on
  its own workspace, every timing here holds in each of them, and the person's
  own actions (selecting, sending, answering a request) aren't held up by the
  other windows. More windows may open, up to the 20 the app allows, and each
  still shows every change.
- **R20. Sending needs no import.** Every listed session can be messaged
  whoever started it and wherever it runs. Nothing here makes a message depend
  on bunki running the session or taking it over.
- **R21. Sessions bunki runs itself.** For a session whose process bunki holds,
  its state comes from bunki's own manager of that process and the counters of
  its requests, never worked out again from the harness's files. The window
  can't tell the two kinds apart by how promptly they show.
- **R22. A redraw count.** A maintainer can switch on, without a special build,
  a count of redraws per part, and read it from the page. It's off by default
  and shows nothing to the person.
- **R23. Nothing else changes.** What the window shows and does today stays:
  the order and grouping of the list, the marks and their words, "Waiting on
  you" and its count, notifications and when they fire, the permission request
  and its answer, the home view, the note that a person is present, and
  starting, removing and making. Each keeps the promptness its own requirements
  give it.

### Non-functional

- **R24. The core stays small.** bunki-core adds no module outside the standard
  library, opens no outbound connection, writes nothing new outside its data
  folder and starts no program but niwa and koto in the shapes it's held to.
- **R25. The same guard.** The way the window is told needs the same credential
  and origin as every other request, and ends inside the time bunki-core has to
  stop.
- **R26. Checking is cheap.** What bunki-core does to notice changes, on 50
  listed sessions with none changing, takes under 1% of one processor core on
  average, niwa's and koto's own processes aside.
- **R27. Room for one workspace.** The record can later be held for a single
  workspace by choosing what is put in it, with no change to what the page
  reads.
- **R28. Delivered in steps.** The work can land in steps, each of which passes
  every check the repository has at that point, R23's among them.
- **R29. The earlier choices are amended.** Each bunki design that chose asking
  on a timer over telling the window says what changed, why its reason no
  longer holds, and where the new arrangement is written.

## Acceptance Criteria

Unless a criterion says otherwise, the window is on a workspace of at least
twenty niwa sessions.

- [ ] Over one minute with nothing changing, an open window that has loaded
      sends bunki-core no request for session content, one kept-open request
      aside, and a change made after that minute still shows (R1, R2).
- [ ] The record names one origin for each fact, and a test fails when a fact
      has none or two (R1).
- [ ] One session stops at a question it raised in koto: its mark and wait line
      change in the same redraw, within 2 seconds of the stop, and no other row
      changes or moves (R3, R6).
- [ ] The same for a stop on a permission request, on a harness question, and
      at the end of an ordinary turn (R3).
- [ ] A session interrupted mid-turn shows its mark and wait line together
      within 5 seconds (R4).
- [ ] With koto, and in a second run niwa, made to take 2.5 seconds, the mark
      shows within 2 seconds of the stop and the wait line in exactly one
      further change (R4).
- [ ] With no turn-end record, and two koto answers the stop needs one after the
      other taking 2.5 seconds each, the mark shows by itself within 5 seconds of
      the stop, not while the settling time is still running, and the wait line
      in exactly one further change (R4).
- [ ] The need from the koto question above joins "Waiting on you" in one further
      change, within 10 seconds of koto listing it under R12's terms in
      `PRD-window-needs.md`, and the list's rows and scroll position don't move
      (R5).
- [ ] With the redraw count on and another session open, a changed mark on one
      of twenty sessions counts a redraw for that session's row, and for
      "Waiting on you" only when what it lists changed, and none for any other
      row or anything in the main area. With the changed session open, its
      conversation's header counts too, and its message box only when what the
      box offers changed. With the home view showing, the home view counts too
      (R6, R22).
- [ ] With the count off, as it is by default, the page holds no count; it's
      switched on in the released build (R22).
- [ ] A session whose mark becomes Not running moves to its place in the list's
      order, and only its own row redraws (R6).
- [ ] A half-typed message, a conversation scrolled part way, a list scrolled
      part way and the selection are unchanged after three other sessions each
      change, and after three items arrive in the open conversation (R7).
- [ ] Text typed for one session is in its box after selecting two others and
      returning (R8). A handed-back message survives the same, and survives the
      window being closed before it was shown (R8).
- [ ] A session nobody touches shows the same mark, word and wait line at every
      sample over five minutes while others change (R6).
- [ ] Clicking between ten opened sessions, twice round, never draws an empty
      or loading conversation (R9).
- [ ] A conversation that grew while another was selected shows its new items
      within 1 second of being selected again (R9).
- [ ] A message sent to an idle session is in the conversation within 1 second
      of the press, while niwa takes 5 seconds to answer the send, and shows
      once after the session's record holds it (R10).
- [ ] A refused send shows as refused where the message stands, and its text
      can be put back in the box. So does one whose answer from niwa can't be
      read, which says bunki can't tell (R10).
- [ ] With niwa's listing hanging, a send to a listed session reaches niwa's
      message command within 1 second of the press. A session that can't be
      messaged is still refused, with the words it has today (R11).
- [ ] An item appended to the open conversation's record shows within 2 seconds
      (R12).
- [ ] With niwa's listing hanging, the list says it's out of date within 11
      seconds of the listing's start, an item appended to the open conversation
      still shows within 2 seconds, and "Lost connection to bunki." never
      shows. When niwa answers, the list is current within 5 seconds with no
      click. The same when the listing exits with an error or answers something
      unreadable (R13, R16).
- [ ] When the listing hangs from the window's first load for two minutes, as
      when the system holds niwa behind a permission prompt, the list says
      within 11 seconds that it's waiting for niwa, "Lost connection to bunki."
      never shows, and the sessions show within 5 seconds of niwa's answer with
      no click (R13, R16).
- [ ] With koto failing, only wait lines, needs and the workflow step say they
      can't be read; with the lineage read failing, sessions keep their places
      and nothing else changes. Both clear at the next answer (R14).
- [ ] Opening a conversation whose record is missing says so, and over one
      minute it's asked for once. When the record then appears, the
      conversation shows with no click (R15).
- [ ] Opening such a conversation again asks for it once more, also when nothing
      about its record changed (R15).
- [ ] A selected session that leaves the list keeps its conversation and says
      it's no longer listed (R15).
- [ ] With the window's connection to a running bunki-core cut and restored,
      the window says the connection is lost within 15 seconds, with every mark
      Unknown and Start and Send off until bunki answers, then shows the
      current state within 7 seconds of its return with no click, a change made
      in between included (R16).
- [ ] After bunki-core is stopped and started again behind an open window, the
      window says what it says today when its credential is refused (R16).
- [ ] Over ten minutes with no session changing and nobody touching the window,
      no failed wait or mode read and no mark of bunki's that a person is there,
      no niwa or koto process runs for a session's state or turns, and niwa
      lists sessions at most ten times and reads lineage at most ten times per
      workspace (R17).
- [ ] With three windows on the same workspace, the number of niwa and koto
      processes over five minutes is within one per question of the number with
      one window (R18).
- [ ] With six windows open on six workspaces, the stop, send and reply
      criteria hold in each, and a send, a selection and an answered request in
      one window each reach bunki-core within 1 second while the others are
      receiving changes. With 20 open, a change shows in every one (R19).
- [ ] A session started with niwa in a terminal, with bunki not running at the
      time, can be messaged from the window as before (R20).
- [ ] With a stand-in process, a session bunki's own manager holds changes in
      the window from the manager's report alone, with no harness file of its
      read for state (R21).
- [ ] The checks for list order, the band, notifications, the permission
      request, presence, starting, removing and making pass with their expected
      words, order and limits as they are today (R23).
- [ ] bunki-core's build lists no module but its own, and its checks on what it
      may open, write and run pass (R24).
- [ ] A request for changes without the credential, or from another origin, is
      refused; bunki-core stops within its limit while six windows are being
      told of changes (R25).
- [ ] The cost of noticing changes is measured on 50 unchanged sessions over
      five minutes and is under the limit (R26).
- [ ] A test builds the record for one of two workspaces and finds nothing of
      the other's in it (R27).
- [ ] Every job of CI passes at each step's final commit (R28).
- [ ] Each design under `docs/designs/current/` that rejected a push channel
      names this feature's design and the reason that no longer holds (R29).

## Out of Scope

- What the window looks like, and any new panel, view or setting.
- Running sessions inside bunki, and bringing a running session into it.
- The permission request's and the question's own form and wording.
- The wording and look of loading and failure everywhere in the window. Only
  the words R13, R14, R15 and R16 need are in.
- Changes to niwa or koto. Where one of them can't yet say that something
  changed, bunki-core goes on asking, once for all windows.
- Settling a need or changing a wait from the window, and catching every change
  to a wait as it happens (see Known Limitations).
- Sessions on other machines, and a separate bunki per workspace.
- Keeping drafts, or the record itself, across a restart of bunki.

## Known Limitations

- Which sessions exist, their names and who started them are still learned by
  asking niwa. bunki-core asks as soon as it sees a sign that the answer
  changed. The few changes that leave no sign show with the next listing that
  something else sets off, or when the person presses Refresh.
- Needs and workflow steps are still asked of koto on an interval inside
  bunki-core, so they keep today's promptness and part of today's cost.
- A wait that changes while its session stays stopped, with nothing else about
  the session changing, may show late, since only a stop or another sign of
  change sets off that read. The design says which signs count.

## Decisions and Trade-offs

- **A fixed settling time stays for stops with no turn-end record.** The
  harness marks a session idle a moment before it finishes writing the turn, so
  showing the stop on that mark alone would let the mark show ahead of the
  reply. A turn that ends with the record meets the 2 seconds if the record
  follows the idle mark within about 1.5 seconds. That's an assumption: how soon
  it follows, and how many turns leave none, has to be timed before the 2
  seconds are claimed for an ordinary turn's end. The rest wait out the settling
  time and get 5 seconds.
- **The mark goes first only when koto is slow.** Holding the mark until koto
  answers, however long, would keep the row consistent but leave a stopped
  session reading as working for up to koto's 3-second limit. Saying "stopped"
  on time matters more, so past 1.5 seconds the mark goes alone.
- **A sent message is shown before it's accepted.** Waiting for niwa first
  can't meet the second, since the send itself can take longer. Showing it with
  its own state keeps the window honest: it never says a message arrived before
  niwa does.
- **Drafts are kept.** The window drops a half-typed message on every switch
  today, by choice. Moving between sessions is one of the journeys this feature
  is for, and losing text is the worst thing that can happen on it.
- **No listing at rest.** Asking niwa which sessions exist is neither state nor
  turns, so R17 allows it once a minute. bunki-core needs less: it asks when it
  sees a sign that the answer changed, and once a minute only while something
  couldn't be read.
- **Six windows.** A browser engine opens at most six connections to one
  address, shared by every window, so six is where a window that kept one to
  itself would leave none for anything else. The timings are held to that
  number because it's where a careless answer breaks. No count of how many
  windows people open exists.
