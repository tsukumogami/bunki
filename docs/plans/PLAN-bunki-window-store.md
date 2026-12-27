---
schema: plan/v1
status: Active
execution_mode: coordinated
split_mode_source: intent
split_rationale: |
  Hard Constraint. Three merge gates stand between the steps: bunki#255,
  bunki#261, bunki#273 and bunki#292 have to merge before the step that tells
  the holders of requests and questions which conversations are open, and
  before the step that moves the cards; the list of what the window does today
  has to be merged with its checks before what the page draws changes; and
  bunki-core
  has to open the session manager, and bunki#231 has to be done, before its
  sessions can be shown. One pull
  request can't sit on both sides of a gate. Each step also ships alone and
  leaves the window working.
tracking_level: none
upstream: docs/designs/DESIGN-bunki-window-store.md
milestone: "bunki window store"
issue_count: 22
---

# PLAN: bunki window store

## Status

Active

## Scope Summary

bunki-core keeps one record of what the window shows about sessions, notices changes to it by itself, and tells every window over one kept-open stream; the page draws from a store and stops asking on timers. This plan covers all nine phases of the design, from the empty store to sessions bunki runs itself, in 22 pull requests: the core first, the page after it, and the removal of what nothing uses near the end.

No step changes `desktop/src/main/core.ts`, `desktop/src/main/toolkit.ts`, `desktop/src/main/setup.ts`, `core/internal/child` or `core/internal/sessions`, and none splits the held-request table in `core/internal/permreq`: the one addition there is the method on `permreq.Hosted` that the design names. No step adds a Go module to bunki-core.

## Decomposition Strategy

Horizontal, by layer, because the design's layers have narrow interfaces and the page can't use any of them until the feed exists. The store comes first, then the loop that fills it one source at a time, then the feed, then the page's side of the feed, then the page's parts. While both ways exist, the routes the page reads today answer as they do now, so every core step can merge without the page knowing.

Two parts are built out of the order of the design's phases, as the design says too. The hold on a stop, from Phase 3, is step 12, after the feed, so its limits are timed on the stream in the same step. The ids of held messages, from Phase 4, are step 4, since they need nothing else here and step 5 changes the same routes.

Each step is one pull request and one group. A step that changes behaviour updates its own part of the documentation: `docs/bunki-core.md`, and its notes. The last page step finishes both.

**The design while steps are open.** `main` doesn't hold the design until the steps are built. So each step's pull request links to the design at a fixed commit, the one the step was built from. Whoever changes the design while steps are open tells the people working on those steps, in a comment on each open step's pull request.

**Where notes go.** A step's notes go on the page under `docs/notes/` its subject belongs to and not in `CLAUDE.md`. The file lists name the page. `CLAUDE.md` is listed only in steps 5 and 21, for the lines of its index that say which page to read, since those steps add and remove what it names.

**What can start now.** Steps 1, 2, 3 and 4 wait for nothing, share no file but perhaps `docs/window-list.md`, use none of each other's types, and can be worked on at the same time. Step 1 leaves held messages out of the store's values for that reason, and step 6 adds them. Step 5 needs steps 1, 3 and 4. Step 3 is merged (bunki#334). While 4 (bunki#337) is open, step 5 is built on top of it, says so in its pull request, and merges after it. Step 2 was merged as bunki#320 and taken out again by bunki#328, because it let an older reading reach the request table after a newer one, which can close a permission card too early (bunki#330). It comes back as a new pull request, with a test for overlapping reads, now that bunki#332 has fixed bunki#330 in `main`. Step 6 is the first to use what it adds, so step 6 and the steps after it that build on it wait for that. Steps 5 to 12 wait for no gate. Step 13 is the first that waits for one. No core step waits for the page's gate.

**The turn-end timing.** How soon the harness writes the turn-end line after the status record turns idle, and how many turns leave none, isn't established. No step waits for it. Until a timed run on real sessions settles it, the 2-second limit for an ordinary turn's end is neither set nor claimed for real sessions. If the run shows the limit can't be met, it goes back to the requirements.

**Reading the file lists.** Every file a step touches is listed as new, changed or removed. The lists are what the tree and the design show today. Before starting a step, read the live list of open pull requests for ones that touch the same files, and settle the order with whoever has them. Files marked in "Needs review from" belong to other areas of work: the window's cards and requests work (bunki#255, bunki#261, bunki#273 and bunki#292), the sessions work (bunki#231) and the starting and making work (bunki#275 and bunki#293) each review the changes to theirs. The step names that area as a reviewer, and asks it when its pull request leaves draft.

**The bar for every step.** Every job of CI passes at the step's final commit. The checks on what the window does today pass with their words, order and limits unchanged, except where a step names a behaviour the PRD changes. `core/tools/readonlycheck`, the sentinel and `core/tools/wordcheck` pass, and the core's build lists no module but its own and those already in `core/tools/readonlycheck/modules.txt`, which no step changes. Once bunki#286 is merged, a step that changes a test its list names runs the list's refresh and commits `docs/window-list.md`, and rewords or adds the entry when what a person can do has changed. That holds for core steps too, whether or not their Files name the list.

**Overlapping reads.** Several callers read the same session at once, and a read that started earlier can finish later. So a step that changes code in use has a test for that before it merges: an older read is held up, the session's record changes, a newer read finishes, and the older one finishes after it. The test shows that what the window says, and what the request table is told, still follow the newer read. It holds the older read at each place the step lets another read pass it, and it fails without the step's handling of that order. A step whose code nothing uses yet says so in its pull request, and the step that first uses it has the test.

## Issue Outlines

### Issue 1: feat(core): keep the window's record in one store

**Goal**: Add `core/internal/store`: entries by key, commits, readers with an interest, and the table that names each fact's one origin. Nothing uses it yet.

**Acceptance Criteria**:
- [ ] A test walks every field of every entry type against the origins table and fails when a field has no origin, has two, or the table names a field that no longer exists.
- [ ] The session's value declares the task entry's fields itself and doesn't hold `pagedata.TaskEntry`, and neither it nor the list's value has held messages yet. Step 6 adds those with their origin, so step 4 can change their type meanwhile.
- [ ] A reader waiting in `Next` during a commit of three entries gets all three in one line. A test that runs commits and readers at once under the race detector never sees part of a commit.
- [ ] Committing values whose encoded bytes equal the ones held reports no change, spends no sequence number and wakes no reader.
- [ ] A reader that misses 100 commits to one key gets the latest value once, and what it holds grows with the number of keys, not of commits.
- [ ] For a conversation, a reader is sent only the items after the longest unchanged start of what it last got. The cases are an item gained, a middle item changed, an earlier start asked for, a start that names another record, and an entry dropped and made again.
- [ ] `Interest` carries, per window, the workspace, the open session, the start as a pointer so that place 0 differs from none, the record that start is in, and `Silent`. Changing the interest sends the entries it newly covers as a whole commit.
- [ ] The package opens no file, starts no process and reads no clock, and it calls nothing of its callers' while its lock is held.

**Dependencies**: None

**Type**: code

**Files**: `core/internal/store/store.go` (new), `core/internal/store/reader.go` (new), `core/internal/store/values.go` (new), `core/internal/store/origins.go` (new), `core/internal/store/store_test.go` (new), `core/internal/store/reader_test.go` (new), `core/internal/store/origins_test.go` (new)

**Repo**: tsukumogami/bunki

**Group**: store

### Issue 2: feat(core): let the marker work from records already read

**Goal**: Give `marks.Marker` a second way in, which takes records the caller has read and says, for an idle session, since when, whether its turn-end line is there and whether work is still running.

**Acceptance Criteria**:
- [ ] For every case the package's tests hold today, the new way in gives the same mark as the old one from the same records.
- [ ] An idle session with a turn-end line, one without, and one idle with background work still running are three different answers.
- [ ] A test with a folder that fails every read shows the new way in opens nothing itself.
- [ ] The list route's marks and their timing are unchanged.
- [ ] Overlapping reads are no worse than before this step: an older reading of a session is held up, its record changes, a newer one finishes, and the older one finishes after it. No permission card closes early and no hand-off reason is forgotten, in each place the older reading can be held up, its transcript read included. What a session's mark says after such an overlap is as right as it was before this step. The cases step 12 mends (bunki#329) may still be wrong, and none is wrong that was right.

**Dependencies**: None

**Type**: code

**Files**: `core/internal/marks/marks.go` (changed), `core/internal/marks/records_test.go` (new)

**Repo**: tsukumogami/bunki

**Group**: marks-from-records

### Issue 3: test(core): let the fixture write the signs of niwa, koto and the harness

**Goal**: The fixture writes the files the loop will watch, so later steps can change one and time what follows: niwa's workspace state, koto's store laid out as koto writes it, and the harness's status and conversation records.

**Acceptance Criteria**:
- [ ] A test compares the fixture's koto store with a recorded one that koto wrote, by path and file shape, and fails when either drifts.
- [ ] The fixture can stop a session at a koto question, at a harness question, at a permission request and at an ordinary turn's end, and can leave the turn-end line out or write it late by a time the test gives.
- [ ] The fixture can make its niwa and its koto hang, fail, answer something unreadable or answer late, each on its own, and count runs by kind.
- [ ] The fixture's koto writes the time of its answer in `read_at` in every mode answer, a lease renewal's included, as koto does.
- [ ] The recorded files hold no real session's text, name or path.
- [ ] The existing suites that use the fixture pass unchanged.

**Dependencies**: None

**Type**: code

**Files**: `core/tools/fixture/signs.go` (new), `core/tools/fixture/signs_test.go` (new), `core/tools/fixture/fixture.go` (changed), `core/tools/fixture/lineage.go` (changed), `testdata/koto/store/README.txt` (new), `testdata/koto/store/` (new)

**Repo**: tsukumogami/bunki

**Group**: fixture-signs

### Issue 4: feat(core): keep a handed-back message beside a held one

**Goal**: Each held message has an id, a message bunki hands back stays beside one that's held, and the route that takes a held message out can say which one.

**Acceptance Criteria**:
- [ ] With one message handed back and another then held for the same session, both are in the answer, each with its own id, and both are there after bunki-core restarts.
- [ ] A second message handed back while one is still there joins it under a new id, with both texts in it, and taking out the first id then changes nothing. A new message too long to join what's already handed back is refused in today's words for one that's too long, and nothing already kept is lost.
- [ ] A direct send cut off as bunki-core stops is never lost for its length: with 100 KiB already handed back and 60 KiB on its way, both texts are there and shown after the next start, and so are they when both are made of `<`, `>` and `&`, which the file writes longer than they are. One session's direct sends on their way hold at most 1 MiB of text between them, with or without an id from the page, and one more is refused before niwa is asked. A message still waiting is handed back with it, as today. While what's handed back is over today's limit, a new send is refused before niwa is asked.
- [ ] `DELETE /api/tasks/{id}/held` with an id takes out that message and leaves the other. An id that names neither changes nothing and says so.
- [ ] The same route without an id takes out the message today's page shows, so a page from before this step keeps working.
- [ ] The page names the message it takes out, by the id of the one it shows, wherever it does so: a returned one, a delivered one's notice, the Withdraw button, and the rail's messages of sessions no longer listed. With two windows on a session that has a handed-back message and a waiting one, both ask for the handed-back one and the waiting one is still there afterwards. An older list that still shows a handed-back message already taken out takes nothing else out. A delivered notice cleared after the message changed leaves the new message where it is.
- [ ] The page knows a message it has already dealt with by its id too, so one that other text joined, which keeps its time but has a new id, is shown as new.
- [ ] A held file written before this step is read, its message kept and given an id.
- [ ] The message is sent once: the existing deliverer tests pass, and a handed-back message is never sent by itself.
- [ ] Overlapping reads leave held messages right: an older read of the held file or of the session is held up, a message is handed back or taken out, a newer read finishes, and the older one finishes after it. No message comes back, disappears or is sent twice, on disk or in what the routes answer afterwards.

**Dependencies**: None

**Type**: code

**Files**: `core/internal/held/held.go` (changed), `core/internal/held/deliver.go` (changed), `core/internal/held/held_test.go` (changed), `core/internal/api/api.go` (changed), `core/internal/api/held.go` (changed), `core/internal/api/held_test.go` (changed), `core/internal/pagedata/pagedata.go` (changed), `schema/bunki.task-list.v1.json` (changed), `core/cmd/bunki-core/held_test.go` (changed), `ui/src/api.ts` (changed), `ui/src/types.ts` (changed), `ui/src/MessageBox.tsx` (changed), `ui/src/TaskList.tsx` (changed), `ui/test/held.test.tsx` (changed), `docs/bunki-core.md` (changed), `docs/notes/core-sessions.md` (changed), `docs/notes/ui-views.md` (changed)

**Needs review from**: the window's cards and requests work, for `core/internal/pagedata/pagedata.go`.

**Repo**: tsukumogami/bunki

**Group**: held-ids

### Issue 5: feat(core): notice listing and lineage changes in one loop

**Goal**: Add `core/internal/watch` with its tick, its lookers, the listing and the lineage, started from `main.go`. bunki-core's own lookups of a session read the store and stop waiting on niwa.

**Acceptance Criteria**:
- [ ] With niwa's listing hanging, a send to a listed session reaches niwa's message command within 1 second, and a permission answer, a removal and a held message's withdrawal each go through without waiting. A session that can't be messaged is refused in today's words.
- [ ] A lookup tells "not listed", "not listed yet" and "the listing failed" apart. An act that misses sets off one listing and waits for it, and ten at once set off one.
- [ ] The held-message loop, which looks every second, sets off one listing when it first misses a session and then waits for the ones that run anyway. A test runs it for 30 seconds against a missing session and counts one.
- [ ] A page's word that a person is there runs no niwa: its workspace is checked against the last listing's names. A workspace niwa doesn't name is still refused as today, and so is one when no listing has answered.
- [ ] A listing that fails, or runs 10 seconds, sets the `list` entry to out of date with the reason and keeps the sessions. It's tried again 5 seconds later as a new niwa run, and its answer is committed when it arrives. Before the first answer, the entry says it's waiting for niwa.
- [ ] A listing begun before a start, a removal or a send answered is thrown away and run again, so a removed session never comes back.
- [ ] Over ten idle minutes on the fake clock, listing runs at most ten times in all, and lineage at most ten times per workspace. A changed sign sets off one run, an unasked listing starts at least 2 seconds after the end of the one before, and one listing runs at a time.
- [ ] A lineage read that fails marks only `lineage/<root>`, and who started whom stays.
- [ ] A look that hangs holds up no other looker and no commit; after 10 seconds, the workspace it names is out of date.
- [ ] A look at a link, or at anything of another kind than expected, counts as missing.
- [ ] Each list request from the page still has a listing run for it by the loop's one runner, with marks worked out afresh. The tests that count a listing per lookup now count the loop's, with the same limits.
- [ ] Filling a store from two workspaces' files with a scope of one finds nothing of the other's in it.
- [ ] Looking at 50 unchanged sessions for five minutes takes under 1% of one processor core on average, measured by a benchmark kept with the package.
- [ ] Ending bunki-core ends the loop's niwa runs inside the limit it has to stop.
- [ ] The folder offered for a new workspace comes from the loop's last listing, and from the home folder when there is none, as today. A listing older than a workspace made a moment ago neither offers a folder that's gone nor leaves the new workspace out without a word: a test holds what it does then, and the commit says it.
- [ ] A session started a moment ago that the store hasn't seen gets one fresh look before it's called unknown. One removed a moment ago that the store still holds takes no send and no answer. The workspace check in `presence.go` is no weaker than before.
- [ ] Overlapping reads leave the list right: an older listing or lineage read is held up, the sessions change, a newer one finishes, and the older one finishes after it. What a lookup, the list route and the held-message loop go by still follows the newer one, and no session comes back or goes missing.
- [ ] `core/internal/api/start.go` is read afresh when this step starts, since bunki#275 changed it. A workspace listing bunki can't read, and a start niwa refuses for its command line, still put the reading of niwa's version in doubt, and the tests bunki#275 added pass unchanged.

**Dependencies**: Blocked by <<ISSUE:1>>, <<ISSUE:3>>, <<ISSUE:4>>

**Type**: code

**Files**: `core/internal/watch/watch.go` (new), `core/internal/watch/looks.go` (new), `core/internal/watch/listing.go` (new), `core/internal/watch/lineage.go` (new), `core/internal/watch/watch_test.go` (new), `core/internal/watch/looks_test.go` (new), `core/internal/watch/listing_test.go` (new), `core/internal/watch/lineage_test.go` (new), `core/internal/watch/cost_test.go` (new), `core/cmd/bunki-core/main.go` (changed), `core/internal/api/api.go` (changed), `core/internal/api/changes.go` (changed), `core/internal/api/held.go` (changed), `core/internal/api/remove.go` (changed), `core/internal/api/lineage.go` (changed), `core/internal/api/needs.go` (changed), `core/internal/api/steps.go` (changed), `core/internal/api/waits.go` (changed), `core/internal/api/mode.go` (changed), `core/internal/api/niwareads.go` (changed), `core/internal/api/requests.go` (changed), `core/internal/api/presence.go` (changed), `core/internal/api/start.go` (changed), `core/internal/api/makes.go` (changed), `core/internal/tasks/tasks.go` (changed), `core/internal/tasks/listing/listing.go` (changed), `core/internal/tasks/listing/listing_test.go` (changed), `core/internal/api/api_test.go` (changed), `core/internal/api/pace_test.go` (changed), `core/internal/api/changes_test.go` (changed), `core/internal/api/needs_test.go` (changed), `core/internal/api/dropreads_test.go` (changed), `core/internal/api/niwareads_test.go` (changed), `core/internal/api/lineage_test.go` (changed), `core/internal/api/presence_test.go` (changed), `core/internal/api/remove_test.go` (changed), `core/internal/api/requests_test.go` (changed), `core/cmd/bunki-core/listingexit_test.go` (changed), `core/cmd/bunki-core/lineage_test.go` (changed), `core/cmd/bunki-core/send_test.go` (changed), `docs/bunki-core.md` (changed), `docs/notes/core-sessions.md` (changed), `CLAUDE.md` (changed, its index only)

**Needs review from**: the window's cards and requests work, for `core/internal/api/requests.go` and `core/internal/api/presence.go`; the starting and making work, for `core/internal/api/start.go` and `core/internal/api/makes.go`.

**Repo**: tsukumogami/bunki

**Group**: watch-listing

### Issue 6: feat(core): work out marks in the loop

**Goal**: Add `status.go`: the loop reads the harness's records on their own signs, marks each session through the one shared marker, gives the request table its readings, and puts what bunki-core itself knows of a session (its request, its notice, its held messages, whether it can be messaged) into the entries.

**Acceptance Criteria**:
- [ ] A changed status record changes that session's entry in the store and no other's.
- [ ] A held permission request, a hand-off notice, a held message, a handed-back one, and niwa's word that a session can't be messaged each appear in that session's entry at the next look and go at the next look after they end, in one commit each. A test does this for each through the code that makes it, not by writing the entry.
- [ ] The held messages, both of them with their ids, are declared in the store's values here, each with bunki's own state as its origin, and the origins test passes.
- [ ] A held message whose session isn't listed is in `list`, moves to its session's entry when niwa lists it, and is never in both. `list` also says when requests can only be answered in the terminal, as the list route does today.
- [ ] The entries and the list route give the same request, notice, held messages and can-message answer for the same state.
- [ ] A session nothing changed about keeps the same mark at every sample over five minutes while twenty others change.
- [ ] A held permission request that's answered in its own terminal is closed after the readings the request table asks for today, with no window open and none ever opened. The loop looks about once a second. It gives the request table a wait at once, and a reading without one only after 5 seconds of looks that all lacked it. The table closes a request on two such readings, a rule made for looks a page refresh apart: two of them a second apart could close one that's still open.
- [ ] With niwa's listing hanging, the marks of listed sessions go on changing.
- [ ] The list route's marks keep the times they have today, held by a test.
- [ ] The harness's folder not answering marks every workspace's list out of date and keeps the entries; the mark goes when the folder answers.
- [ ] The loop hands its records to `marks.MarkRecords`, which step 2 added, and reads them with the loop's own lock released, so a record that's slow to read holds up no lookup, message or commit.
- [ ] The request table stays as it is. The loop takes a request with `Card` and a question with `Question`, so the readings that close one count from the loop's first look that finds it held, whether or not a window shows it. That look isn't taken for a window showing it: the loop never calls `Viewed`, so a question no window has open is let go as soon as it is today, and a test holds that.
- [ ] Overlapping looks leave the marks right. Where `MarkRecords` is called twice, the second call can put back an idle time an older look found (bunki#329), and no test in the marker makes both calls: a test here holds an older look up, changes the record, lets a newer look finish and then the older one. The mark, the idle time and the readings given to the request table follow the newer one. A second call for the same look passes the same `At`.
- [ ] A home folder that can't be found out is an error and never reads as a folder that isn't there, so it marks the lists out of date and turns no session Not running.
- [ ] niwa's word that a session is gone or can't be messaged, and the marks, live in the loop's own state and not only in the entry, so an entry written again keeps them.
- [ ] The marker's rule for a record that says a session waits on a person is in one place, shared by the mark and by `IsWaiting`, the last look before a held message goes out (bunki#342). A test runs that last look together with the loop.

The page still reads the routes after this step, not the store.

**Dependencies**: Blocked by <<ISSUE:2>>, <<ISSUE:5>>

**Type**: code

**Files**: `core/internal/watch/status.go` (new), `core/internal/watch/status_test.go` (new), `core/internal/watch/watch.go` (changed), `core/internal/watch/looks.go` (changed), `core/internal/store/values.go` (changed), `core/internal/store/origins.go` (changed), `core/cmd/bunki-core/main.go` (changed), `core/internal/api/api.go` (changed), `core/internal/api/held.go` (changed), `core/internal/api/requests.go` (changed), `core/internal/api/held_test.go` (changed), `core/internal/api/requests_test.go` (changed), `core/cmd/bunki-core/marks_test.go` (changed), `core/cmd/bunki-core/held_test.go` (changed), `core/internal/marks/marks.go` (changed), `core/internal/marks/iswaiting_test.go` (changed), `docs/bunki-core.md` (changed), `docs/notes/core-marks.md` (changed)

**Needs review from**: the window's cards and requests work, for `core/internal/api/requests.go` and `core/internal/api/requests_test.go`. That change goes in one commit of its own, the last.

**Repo**: tsukumogami/bunki

**Group**: watch-marks

### Issue 7: feat(core): read waits and modes on a sign

**Goal**: Add `koto.go` with the waits and the modes: each read is set off by a sign that its answer may have changed, and the loop and the old routes take koto's slots from one place.

**Acceptance Criteria**:
- [ ] Over ten idle minutes with every session covered by an interest, no failed read and no lease of bunki's on a session, no koto process runs for a wait or a mode.
- [ ] A table test has one row for each sign that a stopped session's wait may have changed, and each row sets off exactly one read of that wait, whose answer changes one entry. The rows are: the session's status record changing; its job state changing; bunki-core's cold start; a window coming to show the workspace; a listing that first names a session already stopped; a session the wait names stopping; one starting; one ending; a clock time in the wait falling due; the wait pointer moving; the log of the koto session last named moving; and a person opening the session when the answer is over a minute old. Opening it when the answer is younger sets off none. The rows for the tree's needs, a message, Refresh and a held stop come with steps 8, 10, 11 and 12.
- [ ] A read whose sign moved while it ran is run again, and its first answer isn't kept. After two in a row were thrown away the third is kept, so a log that moves all the time can't keep every answer from showing, and another read always follows it: once the log stops moving, the entry ends on the right answer. A test moves the log through three reads, stops, and finds the last answer in the entry.
- [ ] A mode that turns because a person last used the session 15 minutes ago turns at that moment on the fake clock, with no koto and no niwa run. The person using the session again moves the moment.
- [ ] bunki's own renewal of its lease on a session, which changes only the lease in the mode file, starts no mode read, checked over ten minutes of renewals while a person is there. koto's answers to them differ in `read_at` too, and that doesn't count as a change. The lease's first take, its release, and a renewal that finds anything else in the file changed each start one.
- [ ] When a lease of bunki's ends with neither a renewal nor a release, because the person went away, the mode is read once, about two minutes after the last renewal, and not again while they stay away. A test counts exactly one read over an hour away. A change something else made while koto was ending the last renewal shows by then at the latest.
- [ ] A new anchor in the session's family starts a mode read, and a move of an older anchor's mode doesn't.
- [ ] A failed read marks the entry as unreadable at the first failure, is tried again 5, 10, 30 and 60 seconds after each failure in a row, then every 5 minutes until it succeeds. A sign starts it over from 5 seconds. What another read does changes nothing, and only sessions a window shows are read. A test goes through every order of a break and its end, overlapping reads included, and counts what the retries cost.
- [ ] A koto session's name from a wait answer is held to koto's name form before it's part of a path. A name with a separator, or off the form in any other way, is never looked at. No file under koto's folder is opened, and the folder isn't listed.
- [ ] With the old routes and the loop both asking, at most four waits and two modes run at once in total, held by a test that counts koto's processes.
- [ ] A session no interest covers has nothing asked of koto. With no feed yet, nothing here runs outside tests.
- [ ] The wait and mode routes answer as they do today.
- [ ] koto's folder has a looker of its own, as the harness's folder and each workspace do. While a look at it hangs, waits and modes say they can't be read, the answers they had are kept and stand again when it comes back, and no mark or listing is held up. bunki-core stops inside its limit with that look still out.
- [ ] A wait read or a mode read that began before a newer one of the same session never puts its answer over the newer one's. A test holds the older read up, moves the sign, lets the newer read finish and then the older one.
- [ ] A session that starts working again, or leaves the list, while its wait or mode is read gets no answer from that read.
- [ ] What bunki#358 gave the needs route stays as it is: its longer limit, its line, its rest and its kept answer. Only the slots of waits and modes are shared with the loop here.

Until step 6 is merged, this step is built on top of its branch and its pull request says so.

**Dependencies**: Blocked by <<ISSUE:6>>

**Type**: code

**Files**: `core/internal/watch/koto.go` (new), `core/internal/watch/koto_test.go` (new), `core/internal/watch/looks.go` (changed), `core/internal/waits/waits.go` (changed), `core/internal/waits/waits_test.go` (changed), `core/internal/waits/mode.go` (changed), `core/internal/waits/mode_test.go` (changed), `core/internal/presence/presence.go` (changed), `core/internal/presence/presence_test.go` (changed), `core/internal/api/shared.go` (changed), `core/internal/api/waits.go` (changed), `core/internal/api/mode.go` (changed), `core/cmd/bunki-core/main.go` (changed), `docs/bunki-core.md` (changed), `docs/notes/core-koto-reads.md` (changed)

**Needs review from**: the window's cards and requests work, for `core/internal/presence/presence.go` and its test. That change goes in one commit of its own, the last.

**Repo**: tsukumogami/bunki

**Group**: watch-waits

### Issue 8: feat(core): read needs, raisers and steps in the loop

**Goal**: Move the needs cycle, the raisers' waits and the workflow steps into the loop, with one set of cases that both languages read for which tree a session is in and which name raised a need.

**Acceptance Criteria**:
- [ ] A need koto lists is in `needs/<top>` within 10 seconds, under the terms of R12 in `docs/prds/PRD-window-needs.md`, in one commit that touches no session's entry. With reads that answer fast, that holds with 20 trees and 1,000 sessions (R19 there). One test has reads that take just under 3 seconds and finds the need within 10. Another has slow reads and finds it with the first read after the rest.
- [ ] Two needs answers that differ only in a need's age make one commit. The entry keeps the time the need was raised, worked out once when bunki-core first saw it, and holds no age. The needs route goes on answering with the age, as today.
- [ ] A change in the needs of a tree sets off exactly one wait read for each stopped session of that tree, and an answer that didn't change sets off none. A tree's first answer is no change. A move of a raiser's koto log, a change in the needs that name it, a stop, a start or the end of a session its answer names, or a time it waits for falling due sets off one read of that raiser.
- [ ] A raiser is read by today's rule and by no other: not one that's stopped in the same tree and whose own wait names the same koto session, and not a listed one that's Not running, Unknown or gone.
- [ ] Needs and steps are read no more often than the page reads them today, but for a cycle of needs reads that may end up to one tick (0.25 seconds) early, a limit a test holds, and only for trees an interest covers. A stop brings its tree's next needs read forward and adds none: a tree has at most one read more than there were cycles.
- [ ] A failed needs read keeps the needs and marks them as not read; a failed steps read says so until the next cycle. Neither touches any other entry, and both clear at the next answer.
- [ ] What bunki#358 gives the needs read stays when it moves into the loop, with its tests: a time limit of its own, while waits, modes and steps keep 3 seconds; at most one needs read for each session and two in all; a rest counted from the end of a slow read; and an end to a running read when bunki stops. The entry tells a first read that's still going from needs that can't be read, and neither counts as 0. What a slow read does to when a need shows, and to the trees behind it, is as R12 in `docs/prds/PRD-window-needs.md` says. It holds up no other kind of entry.
- [ ] What bunki#372 reads about an ask keeps its rules when the needs move into the loop. An ask that was read is never read again. One found without content is looked at once more, a minute later. One that couldn't be read is tried again no sooner than 5 minutes after the last failure. A further needs cycle, a second window or a refresh adds no read of its own, held by a test that counts koto's processes. An ask whose content couldn't be read says so in the entry and still shows its question. The step takes the fields bunki#372 gives them once that's on `main`, as its last commits; until then the step isn't done.
- [ ] The needs route and the loop share one read of a tree: with both asking at once koto runs once, and an answer that ended before another began never takes its place in the entry.
- [ ] A read that waits for koto holds up no tick and no wait or mode read. One that waits alone holds up no other tree's entry; with two at once, the other trees wait as R12 in `docs/prds/PRD-window-needs.md` says. When the last window stops showing a tree, nothing more is read for it but the contents of asks already listed, those in line and the one more look a minute later, and its entry goes by the rule step 7 set for koto's answers.
- [ ] The shared cases run in a Go test and in a page test over the page's present code. Changing the expected answer of one case fails both. They hold a session that's gone with others below it, a parent niwa doesn't list, a circle in who started whom, and a need two trees list.
- [ ] A raiser's name as koto wrote it is in no entry, held by the test that walks the entry types, and `core/tools/readonlycheck` still finds that only the needs read makes that type.

**Dependencies**: Blocked by <<ISSUE:7>>

**Type**: code

**Files**: `core/internal/watch/needs.go` (new), `core/internal/watch/needs_test.go` (new), `core/internal/watch/steps.go` (new), `core/internal/watch/steps_test.go` (new), `core/internal/watch/koto.go` (changed), `core/internal/lineage/tops.go` (new), `core/internal/lineage/tops_test.go` (new), `core/internal/api/shared.go` (changed), `core/internal/watch/lineage.go` (changed), `core/internal/api/needs.go` (changed), `core/internal/api/raisers.go` (changed), `core/internal/api/steps.go` (changed), `core/internal/needs/needs.go` (changed), `core/internal/needs/needs_test.go` (changed), `core/internal/pagedata/pagedata.go` (changed), `core/internal/store/values.go` (changed), `core/internal/store/origins.go` (changed), `core/cmd/bunki-core/main.go` (changed), `testdata/lineage/tops.json` (new), `ui/test/tops.test.ts` (new), `docs/bunki-core.md` (changed), `docs/notes/core-koto-reads.md` (changed)

**Needs review from**: the window's cards and requests work, for `core/internal/pagedata/pagedata.go`.

**Repo**: tsukumogami/bunki

**Group**: watch-needs

### Issue 9: feat(core): keep open conversations in the store

**Goal**: Add `talk.go`: an open conversation is read when its record changes and put together by the code the route uses, which moves out of `api` into its own package. Closing messages for the home view are read at each stop, and again when a record that was still being written moves.

**Acceptance Criteria**:
- [ ] An item appended to an open conversation's record is committed within 2 seconds, and the commit touches only that conversation's entry.
- [ ] The conversation route and the store give the same items in the same places for every case the route's tests hold, permission lines included.
- [ ] A conversation whose record is missing has its status in its entry and is read once in a minute. When the record appears, it's read with nobody asking. Opening it again reads it once more, also when the record gave no sign.
- [ ] Two conversations at most are read at a time, counted over the loop and the route; closing messages wait behind open conversations; one session's conversation is read once however many interests name it.
- [ ] When the record has its turn-end line, the closing message of a session that stopped is read once for that stop, however many interests cover it and however long it stays stopped. It's in the session's entry, and no open conversation is needed for it.
- [ ] While a stopped session's record has no turn-end line, the record is looked at once a second, until the line comes or the session leaves idle. When it moves, its end is read again, and a closing message that differs is committed by itself. A record that doesn't move is never read again, and no process runs for any of it.
- [ ] A session that leaves the list while an interest has it open keeps its conversation, marked as no longer listed, until no interest does.
- [ ] A record replaced by another under the same name gets another record id, and a start from the old one gets the latest window. So does one that got shorter while bunki-core wasn't running.
- [ ] The code that places lines in an earlier part (bunki#345) moves with the rest: the route's `items_with_lines` is the same before and after the move, for every case its tests hold.
- [ ] `api` holds no copy of the assembly code after the move.
- [ ] A read of a conversation or of a closing message that began before a newer one of the same session never puts its answer over the newer one's. A test holds the older read up, moves the record, lets the newer read finish and then the older one.
- [ ] A session that starts working again, or leaves the list, while its closing message is read gets none from that read.
- [ ] Conversations are read by lookers of their own. While one hangs, the marks, the listing, the waits and the other sessions' conversations go on, the entry keeps the items it had, and bunki-core stops inside its limit with the read still out.
- [ ] After a listing that failed, the conversation route still answers 503 with the reason `sessions-unreadable`, and 404 only when a listing was read without the session (bunki#362).
- [ ] With no feed yet, nothing here runs outside tests, and the conversation route answers as it does today in every other case.

Until step 6 is merged, this step is built on top of its branch and its pull request says so. The changes in the files named under "Needs review from" go in commits of their own, the last ones.

**Dependencies**: Blocked by <<ISSUE:6>>

**Type**: code

**Files**: `core/internal/watch/talk.go` (new), `core/internal/watch/talk_test.go` (new), `core/internal/watch/looks.go` (changed), `core/internal/conversation/conversation.go` (new), `core/internal/conversation/conversation_test.go` (new), `core/internal/api/api.go` (changed), `core/internal/api/requests.go` (changed), `core/internal/api/placelines_test.go` (changed), `core/internal/api/requests_test.go` (changed), `core/internal/api/window_test.go` (changed), `core/internal/api/export_test.go` (changed), `core/internal/transcript/transcript.go` (changed), `core/internal/transcript/poll.go` (changed), `core/internal/transcript/window_test.go` (changed), `core/internal/pagedata/pagedata.go` (changed), `core/internal/store/values.go` (changed), `core/internal/store/origins.go` (changed), `core/cmd/bunki-core/main.go` (changed), `core/cmd/bunki-core/conversation_test.go` (changed), `docs/bunki-core.md` (changed), `docs/notes/core-sessions.md` (changed)

**Needs review from**: the window's cards and requests work, for `core/internal/api/requests.go`, `core/internal/transcript/transcript.go`, `core/internal/transcript/poll.go` and `core/internal/pagedata/pagedata.go`.

**Repo**: tsukumogami/bunki

**Group**: watch-conversations

### Issue 10: feat(core): keep a sent message until its session's record holds it

**Goal**: A message sent with the page's id is kept with its state in the conversation's entry and matched against the record, so it's never shown twice. A refused or unknown one can be taken out.

**Acceptance Criteria**:
- [ ] The message is in the conversation's entry with the state "on its way" before niwa answers, checked with niwa slowed to 5 seconds.
- [ ] Each of the five states is reached by a test: on its way, taken by niwa and not yet in the record, held because niwa said the session is busy, refused, and bunki can't tell. An unreadable answer from niwa is the last. A message that's held moves to the held messages in the same commit.
- [ ] A message sent to a stopped session sets off exactly one read of its wait.
- [ ] When the record holds the message, one commit takes the kept one out and puts the record's item in. No commit has both or neither. Two messages with the same text match two items.
- [ ] A prompt with the same text that was written before the send began isn't taken for the message.
- [ ] A message whose text the harness rewrote shows once: when it's the only one taken and a prompt no send matches appears after it, the two are tied after 5 seconds. With two taken messages open, neither is tied that way.
- [ ] The same id sent twice reaches niwa once, for an hour after the message settles, and the second request waits for the first's outcome and gets the same answer.
- [ ] `DELETE /api/tasks/{id}/sent/{message}` takes out a refused message or one bunki can't tell about, and refuses for one on its way or taken.
- [ ] An id that isn't 32 hexadecimal digits is refused. A send with no id is answered as today.
- [ ] A session keeps at most 50 messages on their way or taken, and 1 MiB of text over all it keeps. One more is refused before niwa is asked. A message niwa took goes after an hour if the record never holds it.
- [ ] A known limit step 4 left: each message cut off as bunki-core stops rewrites its session's file, so 128 messages of 8 KiB on their way to one session took 5 to 12 seconds to keep, against the 3 seconds a stop allows, and some could be lost. With the bound of 50 above and 1 MiB of text, a stop at that moment keeps every message within the 3 seconds, by writing the file once for all of them if that's what it takes. A test cuts off 50 sends to one session at a stop and finds each text once afterwards; the time is measured and named in the pull request.
- [ ] End to end on the stream, a sent message arrives within 1 second, also with six readers on six workspaces. This check moved here from step 11, which is built before this step and doesn't show it.
- [ ] A held message becomes a sent one, already taken, only when niwa takes it, and then shows once. While niwa calls the session busy, it stays a held message.

**Dependencies**: Blocked by <<ISSUE:4>>, <<ISSUE:7>>, <<ISSUE:9>>, <<ISSUE:11>>

**Type**: code

**Files**: `core/internal/watch/talk.go` (changed), `core/internal/watch/sent_test.go` (new), `core/internal/watch/koto.go` (changed), `core/internal/watch/koto_test.go` (changed), `core/internal/api/api.go` (changed), `core/internal/api/api_test.go` (changed), `core/internal/api/held.go` (changed), `core/internal/api/held_test.go` (changed), `core/tools/schemagen/main.go` (changed), `core/internal/held/held.go` (changed), `core/internal/held/deliver.go` (changed), `core/internal/held/held_test.go` (changed), `core/internal/pagedata/pagedata.go` (changed), `core/internal/store/values.go` (changed), `core/internal/store/origins.go` (changed), `schema/bunki.conversation.v1.json` (changed), `core/cmd/bunki-core/main.go` (changed), `core/cmd/bunki-core/send_test.go` (changed), `core/cmd/bunki-core/feed_test.go` (changed), `docs/bunki-core.md` (changed), `docs/notes/core-sessions.md` (changed)

**Needs review from**: the window's cards and requests work, for `core/internal/pagedata/pagedata.go`.

**Repo**: tsukumogami/bunki

**Group**: sent-messages

### Issue 11: feat(core): tell windows of changes over one stream

**Goal**: Serve the store: `POST /api/feed`, the interest route, `POST /api/refresh` and the feed's schema. `open.go` works out which conversations are open over all feeds. Telling the holders of requests and questions comes with step 13.

**Acceptance Criteria**:
- [ ] End to end on the stream, a reply arrives within 2 seconds. The same limit holds with six readers on six workspaces, and with 20 windows named, each gets every change. The limits for a stop come with step 12. The check that a sent message arrives within 1 second moved to step 10, which comes after this one: this step doesn't show it, and its pull request says so.
- [ ] While six readers are receiving changes, a send, a selection and an answered request each reach bunki-core within 1 second.
- [ ] The benchmark from step 5, run again with every look in place on 50 unchanged sessions, stays under 1% of one processor core.
- [ ] Over ten idle minutes, with a feed open, every session covered, no failed read and no lease of bunki's on a session, no niwa or koto process runs for state or turns, listing runs at most ten times in all, and lineage at most ten times per workspace.
- [ ] With three windows on one workspace, the count of niwa and koto processes over five minutes is within one per question of the count with one window.
- [ ] A feed or an interest without the credential, or from another origin, is refused. A 33rd feed is answered 503. An interest over 20 windows or 64 KiB is refused. A 33rd open conversation has the status `unreadable` and says that too many are open, and is read with no click when a place is free.
- [ ] The stream's tests cover a conversation that gains an item, one whose middle changes, a new whole commit, a second window with an earlier start, an entry dropped and made again, a start that names another record, and a reader that fell behind.
- [ ] A beat arrives every 5 seconds. A feed stays open past the server's limits on reading and writing. A reader that stops reading is dropped after 5 seconds and holds up no other reader.
- [ ] bunki-core stops inside its limit with six readers being told of changes, with a stalled one, and with a look that hangs.
- [ ] A window the interest names as silent has its conversation counted as open until 30 seconds after its last answer, and no longer.
- [ ] When a feed ends, what its windows had open counts as open for 15 seconds more. A new feed inside them that names the same conversation keeps it open throughout.
- [ ] A closed window's place is given up at once. As the last window leaves, needs are read no more, as step 8 says, and neither are the steps of a session no window has open, but for the 15 seconds in which an ended feed's still counts as open. A conversation is read for 30 seconds more. The entries of all three go 30 seconds after the last window, and so do the wait and mode answers of a workspace no window shows. A window that shows it again after that gets none until koto has answered anew.
- [ ] Every kind of line the feed writes is checked against `schema/bunki.feed.v1.json`.
- [ ] The two routes answer as the page's reader of step 14 expects: `POST /api/feed` and `PUT /api/feed/{feed}/interest` take `{"windows": [...]}`, a feed that ended answers 404, and a refused credential 403 with `credential-refused`.
- [ ] An interest that newly covers an entry bunki-core already holds gets the whole entry in the next line, not only what changed in it.
- [ ] A page that connects again and again, or names the same windows again, gives a failing wait or mode read no new tries.
- [ ] One failed look at the harness's folder drops no wait or mode answer. An answer goes when no window has shown the session for 30 seconds, or when the session works again or leaves niwa's list.
- [ ] After an update of koto that brings waits but no mode read, the modes are read once koto can answer, with no other sign needed.
- [ ] A test fails when `main.go` leaves out what gives the loop its koto reads or its leases.
- [ ] `POST /api/refresh` runs a listing and a lineage read of the workspace and reads the open session's wait again. It's also a sign for each failed wait or mode read of the sessions that window shows, so nobody has to wait out the 5 minutes between tries. Pressed again and again, it starts no second read of a session while one is under way.

**Dependencies**: Blocked by <<ISSUE:8>>, <<ISSUE:9>>

**Type**: code

**Files**: `core/internal/api/feed.go` (new), `core/internal/api/feed_test.go` (new), `core/internal/watch/open.go` (new), `core/internal/watch/open_test.go` (new), `core/internal/watch/watch.go` (changed), `core/internal/watch/koto.go` (changed), `core/internal/watch/koto_test.go` (changed), `core/internal/watch/talk.go` (changed), `core/internal/watch/talk_test.go` (changed), `core/internal/watch/cost_test.go` (changed), `core/internal/api/api.go` (changed), `core/internal/api/runs.go` (changed), `core/cmd/bunki-core/main.go` (changed), `core/tools/schemagen/main.go` (changed), `schema/bunki.feed.v1.json` (new), `core/internal/store/values.go` (changed), `core/internal/store/origins.go` (changed), `core/tools/fixture/script.go` (changed), `core/tools/sentinel/main.go` (changed), `core/cmd/bunki-core/feed_test.go` (new), `core/cmd/bunki-core/shutdown_test.go` (changed), `.github/workflows/ci.yml` (changed), `docs/bunki-core.md` (changed), `docs/notes/core-guards.md` (changed)

**Repo**: tsukumogami/bunki

**Group**: feed

### Issue 12: feat(core): show a stop's mark and wait line in one commit

**Goal**: Add `stops.go`: a stop is held while its wait line is read and then committed whole, with a limit on how long the mark can be kept back. It's built on what the design says the row shows when the turn-end line is late or missing, so it doesn't wait for that line's timing. The comment in `marks.go` that gives the timing says instead that it isn't established.

**Acceptance Criteria**:

These hold whatever the timing turns out to be:
- [ ] For a stop on a koto question, a harness question, a permission request and an ordinary turn's end, the mark and the wait line are in one commit, and that commit touches one session's entry.
- [ ] A permission request, a harness question and a dialog, which the status record settles by itself, are committed within 2 seconds of the stop. So is a turn's end, a koto question's included, when the fixture writes the turn-end line within 1.5 seconds of the idle record.
- [ ] End to end on the stream, the stops above arrive within those 2 seconds and an interrupted turn within 5, mark and wait line together. The same limits hold with six readers on six workspaces.
- [ ] `TestLateTurnEndLineShowsMarkAndWaitTogether` in `core/internal/watch` writes the turn-end line after the status record and finds one commit with both.
- [ ] `TestMissingTurnEndLineSettlesAfterThreeSeconds` in `core/internal/watch` never writes the line and finds the mark and the wait line together within 5 seconds, and not before the 3 seconds are up.
- [ ] `TestLateReplyPutsClosingMessageRight` in `core/internal/watch` writes the turn's last reply at 4 seconds, after the stop was committed, and the turn-end line at 6. It finds the new closing message in one commit that leaves the mark and the wait line as they were, and no koto or niwa run for it. After the line, the record isn't looked at any more for this stop.
- [ ] With koto, and in a second run niwa, slowed to 2.5 seconds, and the turn-end line written at once by the fixture, the mark is committed within 2 seconds of the stop and the wait line in exactly one commit after it.
- [ ] With no turn-end line, and a wait read and then a mode read of 2.5 seconds each, the mark is committed by itself within 5 seconds of the stop, not before the 3 seconds are up, and the wait line in exactly one commit after it.
- [ ] A stop whose mode turns on niwa's facts uses the last listing when that began after both the newest prompt and the last time the session left a request, a question or a dialog, and starts no other. When none did, it runs one. The start of a turn sets off a listing for a session whose mode koto didn't know, so an ordinary stop finds a recent one.
- [ ] A session whose background work ends while it's already idle opens a stop.
- [ ] A session found idle at bunki-core's first look, and already stopped by today's rule, opens none: its mark is committed at once. One idle for under 3 seconds with no turn-end line reads Working at first and opens a stop at that look, settled 3 seconds after the time in its record. A test covers each.
- [ ] A session that starts working again while its stop is held never shows the stop.
- [ ] A session that goes idle, busy and idle again between two looks, with no turn-end line for the second stop, settles 3 seconds after the second idle began and not before. What step 2 built keeps the first idle time it saw, as the marker always has, so `Idle.Since` can be early by the time between the two and the stop could show up to 3 seconds too soon. A status record older than the one already seen, read late, doesn't move the time back either. A test covers each.
- [ ] Overlapping looks at one session settle by the newest one (bunki#329). Look A lists the records and is held up, the record changes, look B starts later and finishes, and then A finishes. A test covers each of these, and all four are wrong in the marker as it was before this plan:
  - A saw idle and B saw busy, and the session is idle again before the next look: it settles 3 seconds after the second idle began, with nothing kept from A.
  - A saw idle and B saw idle with a later time, and no look saw the busy between: it settles 3 seconds after the later time.
  - A saw busy and B saw idle, in a record that gives no time: it settles 3 seconds after B's look, and A finishing doesn't start the count again.
  - An earlier look saw idle, A saw busy, and B saw idle with a later time: B itself says Working until 3 seconds after the later time.
- [ ] A permission card and a wait that is read in time but handed over too late: settled, or left as it is on purpose. A look that counts as a miss is followed by look A, which reads the permission wait and is held up before its reading reaches the request table. Look B starts later, sees no wait and finishes first. Its miss is the second in a row, so the card closes, though a wait lay between the two. `docs/notes/core-permission-requests.md` describes the case. The step either keeps the card, with a test that has a last look see the wait again and the card take its answer, or leaves the case, with the reason in that page and in the pull request. It isn't made more frequent either way.
- [ ] A stop sets off exactly one wait read, which goes before every other read waiting for a slot. Its tree's needs are read next, so the need is there in one further commit.
- [ ] A stop in a workspace no interest covers asks koto nothing. When the last window leaves during a hold, the mark is committed as soon as the stop is settled.
- [ ] The held-message loop and a send work out the mark afresh and don't wait for a held stop.
- [ ] A held message never goes to a session that has just started waiting on a person (bunki#342). Once the mark says the message is due, the session's status record and its held permission request are read once more, with no transcript or job state read after them, and it's sent only if neither shows a wait. Otherwise it stays held, with no try counted and no look counted by the request table. A test has the session start waiting while its transcript is read, once by the status record and once by a held request, and finds nothing sent. So does one where the 10-second retry is due and the session starts waiting. If a fix of its own has already done this, its tests pass unchanged here.
- [ ] A held message isn't sent on bunki's own account while its session's status can't be read (bunki#369). Today it goes out after 10 seconds and can decline a prompt that stands only in the terminal. The person sees that it waits because bunki can't tell what the session is doing, and can send it anyway from there; the message box in `ui/src/MessageBox.tsx` says so and has the button. Once the status can be read, the usual rules apply. That goes for a question bunki shows as well: the session counts as waiting only for a permission request bunki holds, so a message is sent into an open question too. Tests cover each, one of them with a status that never becomes readable and one with an open question.
- [ ] The list route's marks keep the times they have today.

This one is about a claim, and holds from the start:
- [ ] The pull request and the documentation don't say that an ordinary turn's end shows within 2 seconds on real sessions, unless a timed run has settled the turn-end line's timing and shows it. This step can merge without that run. If the run shows the limit can't be met, the limit goes back to the requirements, and what this step built stays.

**Dependencies**: Blocked by <<ISSUE:7>>, <<ISSUE:8>>, <<ISSUE:9>>, <<ISSUE:11>>

**Type**: code

**Files**: `core/internal/watch/stops.go` (new), `core/internal/watch/stops_test.go` (new), `core/internal/watch/status.go` (changed), `core/internal/watch/listing.go` (changed), `core/internal/watch/listing_test.go` (changed), `core/internal/watch/koto.go` (changed), `core/internal/watch/koto_test.go` (changed), `core/internal/watch/talk.go` (changed), `core/internal/watch/watch.go` (changed), `core/internal/marks/marks.go` (changed), `core/internal/marks/late_readings_test.go` (changed), `core/internal/held/deliver.go` (changed), `core/internal/held/held_test.go` (changed), `core/cmd/bunki-core/main.go` (changed), `core/internal/api/feed_test.go` (changed), `core/cmd/bunki-core/feed_test.go` (changed), `ui/src/MessageBox.tsx` (changed), `ui/test/held.test.tsx` (changed), `docs/bunki-core.md` (changed), `docs/notes/core-marks.md` (changed), `docs/notes/core-permission-requests.md` (changed)

**Repo**: tsukumogami/bunki

**Group**: hold-stops

### Gate: cards-and-questions

**Before**: Issue 13, Issue 17

**Condition**: bunki#255, bunki#261, bunki#273 and bunki#292 are merged. With them bunki-core holds a terminal session's question and can be told that a window has its conversation open, the page draws the card for one, and the permission card has the layout and the buttons these steps have to keep.

### Issue 13: feat(core): tell the holders of requests and questions which conversations are open

**Goal**: From `open.go`, tell the holder of a terminal session's question, each second while an answering window has that conversation open, and put the held question in the session's entry. `permreq.Hosted` gains the one method that lets a crashed window's new requests go. No window takes a conversation from the feed before step 17, which waits for this one. When this step starts, check where bunki#231 stands, which serves the cards of sessions bunki runs itself. It isn't a condition here, only for step 22.

**Acceptance Criteria**:
- [ ] `TestCrashedWindowLetsItsRequestsGo` in `core/internal/watch` has a window stop answering and a request come in at second 10, and finds it let go by second 30. A request from before keeps its time, and one whose conversation another window has open stays.
- [ ] A request that came while another answering window had the conversation open isn't let go at second 30, even when that window has left it by then. It keeps the time a person who leaves gives it.
- [ ] The new method on `permreq.Hosted` refuses, as left, only the open requests of one session that came since the time given. No other behaviour of the held-request table changes and its tests pass unchanged.
- [ ] When a feed ends and none follows in its 15 seconds, a request that came in during them is let go at their end. A new feed inside them that names the same conversation leaves its requests alone.
- [ ] Nothing takes a request's card having been handed out for a window having shown it: every reading of the marks hands it out too. A test reads the marks with no window open and finds nothing told that the conversation is open.
- [ ] While a window on the feed has the conversation open, a question from that terminal session is held for the page and is in its entry within 1 second.
- [ ] When the last window with it open closes, or stops answering, the holder is no longer told, and the question goes back to the terminal in the time the holder's own limit gives. The holder isn't told during the 15 seconds after a feed ends either.
- [ ] `TestCrashedWindowLetsItsRequestsGo` covers a question as well as a permission request. For a terminal session's question the 30 seconds depend on `ViewedFor` in `core/internal/permreq`, which bunki#255 sets to 15 seconds: up to about 10 seconds to notice the silent window and those 15 make about 25. A test compares the constant with the limit and fails when the two times no longer fit in 30 seconds, and its message names `ViewedFor`.
- [ ] The conversation route's own signal goes on working for the page in use.
- [ ] The loop's own looks and a closing message read for the home view never count as showing a conversation. A question in a session no window has open is let go as soon as it is today.

**Dependencies**: Blocked by <<ISSUE:11>>

**Type**: code

**Files**: `core/internal/watch/open.go` (changed), `core/internal/watch/open_test.go` (changed), `core/internal/watch/status.go` (changed), `core/internal/watch/status_test.go` (changed), `core/internal/store/values.go` (changed), `core/internal/store/origins.go` (changed), `schema/bunki.feed.v1.json` (changed), `core/cmd/bunki-core/main.go` (changed), `core/cmd/bunki-core/question_test.go` (changed, once bunki#255 adds it), `core/internal/permreq/hosted.go` (changed), `core/internal/permreq/hosted_test.go` (changed), `docs/bunki-core.md` (changed), `docs/notes/core-permission-requests.md` (changed), `docs/notes/core-own-sessions.md` (changed)

**Needs review from**: the window's cards and requests work, for `core/internal/permreq/hosted.go`, `core/internal/permreq/hosted_test.go` and `core/cmd/bunki-core/question_test.go`, and since this calls its holder.

**Repo**: tsukumogami/bunki

**Group**: question-holder

### Gate: window-list-and-page-work

**Before**: Issue 16, Issue 17, Issue 18, Issue 19, Issue 20, Issue 21

**Condition**: the list of what the window does today, which bunki#286 brings, is merged with its checks, and the window's page work and cards now in open pull requests have landed, the card for a terminal session's question among them. Steps 14 and 15 don't wait: they add new files the page doesn't use yet, and the few existing files step 14 changes are in none of those pull requests. If bunki#286 merges after step 14, there's no list for that step to refresh. No core step waits either: step 8 adds a page test file, `ui/test/tops.test.ts`, and changes none.

### Issue 14: feat(ui): read the feed once for all windows in a shared worker

**Goal**: Add the page's side of the stream: the hub that reads it, the worker that runs the hub for every window, and the client each window uses. The worker is a second entry point of the build. The page doesn't use them yet.

**Acceptance Criteria**:
- [ ] With three clients on one hub, one feed is open. Each client gets the entries its interest covers and none of the others'.
- [ ] A client that joins late gets the current entries at once, with no new request for them.
- [ ] A broken feed is opened again within 5 seconds and brings a whole commit. The clients are told the connection is lost 10 to 15 seconds after it went, and never when it's back before that.
- [ ] Any data that arrives on the feed counts as a word from it, for the first commit and for every later line, not only a line that's finished. A long line that comes in slowly keeps the feed, however long it takes, and a line that stops halfway counts as a break after 12 seconds. A test holds each.
- [ ] A client that stops answering is reported with its seconds of silence; one that says goodbye is gone at once.
- [ ] A conversation's tail put together by the client equals the whole conversation, for every case the feed's Go tests hold.
- [ ] A refused credential is told apart from a lost connection.
- [ ] When the worker dies under its windows, each one notices after 12 seconds without a word from it and starts it again, and they meet in the same new one. Each says the connection is lost 15 seconds after the last word if no feed is back by then, and never when one is. Its entries stay shown meanwhile. A window whose own timer was late, or whose clock jumped, starts its count over first.
- [ ] A window looks for a worker under three names, always in the same order from the first, and leaves one that hasn't answered after 5 seconds, or didn't load, for the next. After the third it begins again with the first, for as long as it's open. It runs the hub itself only in a browser without shared workers.
- [ ] With seven windows and a worker that hangs and keeps its feed, all seven are in the same second worker within 20 seconds of the last word, and a window opened then arrives there too. With a worker that fails to load once, all seven recover the same way. With all three names silent, each window says the connection is lost, goes on looking, and recovers when one answers. In every case at most three feeds are open at once, so a request still gets a connection.
- [ ] When a worker answers after 6 seconds, the window that left it for the next name takes no line from it and isn't in its interest.
- [ ] When every load of the worker fails at once, a window starts at most one worker in 5 seconds.
- [ ] The build writes the worker under a name with its content's hash that the HTML carries. `core/cmd/bunki-core/e2e_test.go` finds bunki-core serving it under that name, with the script type and the page's own headers.
- [ ] In the packaged app, a window under the page's own content policy starts the worker, two windows get the same one, and the policy refuses nothing. The same address under another of the three names gives a separate worker, on Linux and on macOS.

It can be built before step 11 is merged, from the lines `core/internal/store/reader.go` has declared since step 1. It merges after step 11, whose interest route, refusals and test cases the client has to pass.

It takes the types of the feed's lines from step 15's `store.ts`.

**Dependencies**: Blocked by <<ISSUE:11>>, <<ISSUE:15>>

**Type**: code

**Files**: `ui/src/feed/hub.ts` (new), `ui/src/feed/worker.ts` (new), `ui/src/feed/client.ts` (new), `ui/test/hub.test.ts` (new), `ui/test/feedclient.test.ts` (new), `ui/scripts/build.mjs` (changed), `ui/tsconfig.json` (changed), `core/cmd/bunki-core/e2e_test.go` (changed), `desktop/test/installed.test.mjs` (changed), `docs/window-list.md` (changed)

**Repo**: tsukumogami/bunki

**Group**: page-feed

### Issue 15: feat(ui): add the page's store, what it keeps, and the redraw count

**Goal**: Add `store.ts`, `kept.ts` and `redraws.ts` with their tests, unused by the page.

**Acceptance Criteria**:
- [ ] A part subscribed to one key is told of a commit to that key and not of one to another. A commit of three keys tells a part that reads all three once.
- [ ] A derived value equal to the last one is the same object, so a part that reads it doesn't redraw.
- [ ] Kept conversations number at least the ten most recently opened, and the oldest goes first.
- [ ] A draft is kept per session. A handed-back message is kept on the page before bunki-core is asked to take it out, and stays in bunki-core when the page goes away before that.
- [ ] A sent message shown at the press is matched by its id with the one the feed brings, and is there once at every step.
- [ ] With the redraw count off, as it is by default, nothing is counted or kept. It can be switched on in a release build and read from the page.
- [ ] `store.ts` exports the types of the feed's lines and entries under the names `core/internal/store` gives them in JSON, and applies a line as `reader.go` describes it: a whole line replaces every entry, a dropped key goes, and a conversation keeps the first items the line names and takes the rest from it. A test does each. A line that keeps more items than the store holds changes nothing and is told to whoever applied it, so the caller can ask for a whole one.
- [ ] In an entry put again, the parts whose content didn't change are the same objects, items of a conversation among them, and an entry equal to the last one tells nobody.
- [ ] A subscriber that unsubscribes, or subscribes, while a commit is told misses and repeats nothing, and a derived value that throws doesn't keep the others from being told.
- [ ] A whole line after a reconnect touches no draft and no opened conversation that's kept.
- [ ] `kept.ts` keeps for each session what `ui/src/drafts.ts` keeps today: the text, whether a send of it hasn't answered, and the warnings that belong to it. `drafts.ts` and its tests stay as they are; step 18 moves the page over.
- [ ] The page's own files import none of the three, and the built page is what it was. `ui/package.json` gains nothing.

**Dependencies**: None

**Type**: code

**Files**: `ui/src/store.ts` (new), `ui/src/kept.ts` (new), `ui/src/redraws.ts` (new), `ui/test/store.test.tsx` (new), `ui/test/kept.test.ts` (new), `ui/test/redraws.test.tsx` (new)

**Repo**: tsukumogami/bunki

**Group**: page-store

### Issue 16: feat(ui): draw the list, the band and the home view from the store

**Goal**: The session list, lineage, needs, waits, raisers, modes, "Waiting on you", the home view, notifications and the connection line read the store together. They stop asking on timers. The step starts from `ui/src/cardPlace.tsx` as it is on `main` then: bunki#304, which measures again when fonts finish loading, and what's left of bunki#299, a resize and the home view's own scrolling among it, are still changing it.

**Acceptance Criteria**:
- [ ] bunki#444 is settled before this step starts: a window that's slow but still reads keeps its feed, or its reader never leaves the connection standing, tried with a window on Linux and on macOS. This is the first step whose page reads the feed.
- [ ] A stop changes its row's mark and wait line in one redraw, and no other row's words or place. The need joins "Waiting on you" in one further change, with the list's scroll position where it was.
- [ ] With niwa's listing hanging, failing or answering something unreadable, the list says it's out of date within 11 seconds of the listing's start, in words that name the list and niwa; the rows stay; "Lost connection to bunki." never shows; and the list is current within 5 seconds of niwa's answer with no click.
- [ ] While a listing fails, or couldn't read a session's workspace, the messages held for its sessions stay with them. Before the first answer they don't stand under a heading that says their sessions are no longer listed. One whose session is missing from a list that was read still does (bunki#375).
- [ ] While niwa can't read a workspace's sessions, can't open the workspace, or a refresh of it stopped partway, the sessions listed before stay in the list, marked as possibly out of date, and the list is current again once niwa reads the workspace. A test holds each of the three states. This closes bunki#400, whose other points come with a pull request of their own before this step.
- [ ] With the listing hanging from the first load for two minutes, the list says it's waiting for niwa, and the sessions show within 5 seconds of the answer.
- [ ] With the connection cut and restored, the lost-connection line shows within 15 seconds, the page keeps its rows and conversation, with every mark Unknown and Start and Send off, as today, and the current state shows within 7 seconds of its return, a change made in between included. A restarted bunki-core gets today's words for a refused credential.
- [ ] The home view asks for no conversation. A test fails if it requests one.
- [ ] Refresh calls `POST /api/refresh` in place of reading the list, and the open session's wait is read again.
- [ ] `startSession` checks a stored credential with `GET /api/run-as`, which runs no niwa, in place of the list route, which step 21 removes. A spent link with a good stored credential still opens the window, with niwa hanging too, and one bunki-core refuses still says the link was used.
- [ ] With koto failing, only wait lines, needs and the step line say so; with the lineage read failing, sessions keep their places.
- [ ] An ask drawn from the feed opens with all it shows today. Step 8 puts what bunki#372 reads about an ask in the need's entry. A page test feeds a commit with such an entry, opens the ask, and finds its question, its background and each possible answer with its reason. A second case goes from bunki-core's own feed to the page's store and finds the same content there, so a need sent without it fails. An ask whose content is still being read, isn't there, couldn't be read or can't be shown keeps today's words for each, and a commit that brings the content fills in an ask that's already open.
- [ ] In the packaged app, seven windows open one feed between them, counted at bunki-core, and a send from the seventh reaches bunki-core within 1 second.
- [ ] A raiser's answer stands for as long as its entry says so. With nothing changing for five minutes, no need leaves its raiser's group, and the rule that drops an answer after 10 seconds is gone from `ui/src/waits.ts`.
- [ ] Notifications fire in the same cases, with the same words and grouping, by the shared cases in `testdata/notify`.
- [ ] Snapshots for notifications go out at least 1.25 seconds apart, the last one always goes, none goes before main has the list of sessions, and a page waits 1.25 seconds after it loads before its first. A test sends snapshots through `NotifyState` with uneven delays and a reload in between, and no notification is lost or shown twice.
- [ ] A session whose mark becomes Not running moves to its place by the list's order, as today.
- [ ] A permission card in the home view keeps what bunki#285 gave it, with commits in place of polls. A commit that leaves its request unchanged keeps the same card element, the room above it, the focus and what's left of its 700 milliseconds. A commit that brings a card, or moves one because something above it changed, leaves Allow once and Deny clear of a resting pointer, and no click or key press answers it for 700 milliseconds after. Every case in `ui/test/misclick.test.tsx` keeps its checks, with the home view's fed by commits, and one more commits a change to another session in the middle of the 700 milliseconds.
- [ ] The timer tests for these parts now feed commits, and what they say about words, order and behaviour is unchanged. The open conversation still works as before this step. Until step 17, a commit that changes the open session's entry has its conversation read again at once, and the one-second change check stays for it. So does its read every 5 seconds, which shows new items and has a terminal session's question held for the page.
- [ ] After this step, `ui/src/poller.ts` and `ui/src/needsPoll.ts` are imported by nothing in the page but each other, and by `ui/test/needs.test.ts` alone among the tests. No test imports `ui/test/needsfake.ts`.

**Dependencies**: Blocked by <<ISSUE:8>>, <<ISSUE:12>>, <<ISSUE:14>>, <<ISSUE:15>>

**Type**: code

**Files**: `docs/window-list.md` (changed), `ui/src/App.tsx` (changed), `ui/src/Start.tsx` (changed), `ui/src/main.tsx` (changed), `ui/src/TaskList.tsx` (changed), `ui/src/SessionTree.tsx` (changed), `ui/src/Band.tsx` (changed), `ui/src/Home.tsx` (changed), `ui/src/NeedItem.tsx` (changed), `ui/src/lineage.ts` (changed), `ui/src/waits.ts` (changed), `ui/src/notify.ts` (changed), `ui/src/railView.ts` (changed), `ui/src/api.ts` (changed), `ui/src/types.ts` (changed), `ui/src/styles.css` (changed), `ui/test/feedfake.ts` (new), `ui/test/api.test.ts` (changed), `ui/test/session.test.tsx` (changed), `ui/test/railfor.ts` (changed), `ui/test/band.test.tsx` (changed), `ui/test/bridge.test.tsx` (changed), `ui/test/cannotmessage.test.tsx` (changed), `ui/test/changes.test.tsx` (changed), `ui/test/earlier.test.tsx` (changed), `ui/test/github.test.tsx` (changed), `ui/test/held.test.tsx` (changed), `ui/test/home.test.tsx` (changed), `ui/test/lineage.test.tsx` (changed), `ui/test/listrest.test.tsx` (changed), `ui/test/lost.test.tsx` (changed), `ui/test/mark.test.tsx` (changed), `ui/test/marks.test.tsx` (changed), `ui/src/cardPlace.tsx` (changed), `ui/test/dom.ts` (changed), `ui/test/misclick.test.tsx` (changed), `ui/test/question.test.tsx` (changed, once bunki#261 adds it), `ui/test/boxplace.test.tsx` (changed, once bunki#261 adds it), `ui/test/modepoll.test.tsx` (changed), `ui/test/modewait.test.ts` (changed), `ui/test/needs.test.ts` (changed), `ui/test/needstop.test.ts` (changed), `ui/test/newtask.test.tsx` (changed), `ui/test/openask.test.tsx` (changed), `ui/test/notifybatch.test.ts` (changed), `ui/test/page.test.tsx` (changed), `ui/test/presence.test.tsx` (changed), `ui/test/rail.test.tsx` (changed), `ui/test/raisers.test.tsx` (changed), `ui/test/readmesteps.test.ts` (changed), `ui/test/refresh.test.tsx` (changed), `ui/test/refusal.test.tsx` (changed), `ui/test/remove.test.tsx` (changed), `ui/test/reopen.test.tsx` (changed), `ui/test/scrollend.test.tsx` (changed), `ui/test/sessionwait.test.ts` (changed), `ui/test/setup.test.tsx` (changed), `ui/test/steps.test.tsx` (changed), `ui/test/tops.test.ts` (changed), `ui/test/unarmed.test.tsx` (changed), `ui/test/waiting.test.tsx` (changed), `ui/test/waitlines.test.tsx` (changed), `ui/test/waitmark.test.tsx` (changed), `ui/test/waits.test.ts` (changed), `ui/test/window.test.tsx` (changed), `ui/test/words.test.tsx` (changed), `desktop/test/notify.test.mjs` (changed), `desktop/test/installed.test.mjs` (changed), `docs/notes/ui-views.md` (changed)

**Needs review from**: the window's cards and requests work, for `ui/src/cardPlace.tsx`, `ui/test/misclick.test.tsx`, `ui/test/question.test.tsx`, `ui/test/boxplace.test.tsx` and the card in `ui/src/Home.tsx`.

**Repo**: tsukumogami/bunki

**Group**: page-list

### Issue 17: feat(ui): draw the open conversation from the store

**Goal**: The conversation, its header, the permission request and question cards and the hand-off notice read the store. The page asks for a conversation only for earlier messages. When this step starts, check where bunki#231 stands, which serves the cards of sessions bunki runs itself. It isn't a condition here, only for step 22. Like step 16, this one starts from `ui/src/cardPlace.tsx` as it is on `main` then, with what bunki#304 and bunki#299 have changed in it.

**Acceptance Criteria**:
- [ ] An item written to the open conversation's record shows within 2 seconds, and with niwa's listing hanging too.
- [ ] Opening a conversation bunki can't find or read says so, and over one minute it's asked for once. When its record appears, the conversation shows with no click. Selecting another session and then this one again asks for it once more.
- [ ] A selected session that leaves the list keeps its conversation and says it's no longer listed.
- [ ] A conversation scrolled part way stays there while three items arrive, and one at its end follows them.
- [ ] A permission request and a question show, are answered and go in the same cases, words and order as today, with every existing card test's checks kept.
- [ ] The guard against misclicks stays keyed by request id, or by question id for a question, so a stream event that brings no new card can't remount it.
- [ ] The conversation's permission card keeps what bunki#285 gave it, and the question card what bunki#261 gives it. Items arriving, and commits that leave the request or the question unchanged, keep the same card element, the room above it, the focus and what's left of its 700 milliseconds, for the permission card and the question card alike. That takes the question card to be under the same guard, as asked for on bunki#261; if it's merged with a wait of its own, that wait is the one kept. The question card keeps its own key rules from bunki#261, which are for arrow keys only: one pressed during the wait does nothing, and after a scroll an arrow key made, the next arrow key acts at once. The second is set by an option of the guard, which the permission card never sets. A commit that brings a card or moves it leaves Allow once and Deny clear of a resting pointer, and no click or key press answers it for 700 milliseconds after. Every case in `ui/test/misclick.test.tsx` keeps its checks, fed by commits, and one more has an item arrive in the middle of the 700 milliseconds.
- [ ] With the conversation scrolled, the message box keeps its place, its text and the focus when a commit brings, changes or takes away a card or a notice, also when only that part of the conversation redraws.
- [ ] A terminal session's question is still held for a window that has its conversation open, now by the feed's signal alone.
- [ ] With the page's own list and conversation reads gone from its timer, a gap in the session's record shorter than 5 seconds closes no question that's still open, with one window and with two (bunki#382), and a question that ended in the session still closes in about today's time.
- [ ] Earlier messages still load, and the place in the conversation is kept when they do.
- [ ] After earlier messages are joined, a permission line whose call is now on the page sits beside that call, once, without "(call not identified)" (bunki#336). A line that still can't be tied to one call keeps the mark. Both are tested through the join the page does, not only through the code that places lines, and one test has a line that ended after the earlier part did. bunki-core says which call a line belongs to, and the page doesn't work it out. What bunki-core adds for that is on `main` since bunki#345, from the window's cards and requests work: an earlier part's answer has a second list, `items_with_lines`, when a line from outside the part has its call in it. It's the part's `items` with those lines beside their calls and the groups of calls split there. A line it can't be sure of stays out. The page draws that list in place of `items`, and at every join shows a line id once, in the earliest part that has it.
- [ ] The page draws each part from its newest answer alone, since an id in `items_with_lines` can be gone at the next read of the same part: a later line that fits the same call has bunki-core place the lines and split the group again, and the field can be absent. So the page hides its own marked copy of a line only while the newest answer has that line, and never deletes the copy. A test has a part whose first answer has the line and whose next one doesn't: the marked copy shows again. The answers for a session bunki runs itself never have the field, and its conversation draws from `items`.
- [ ] A line can end after the page loaded the part its call is in. When a part the page holds, the latest one included, begins with a permission line the page hasn't looked for yet, the page reads the earlier parts it holds again, each up to its own end, once for each line, and puts the answer in the old one's place. A test has a request answered while its call's part is already on the page: the line ends up beside its call, once, and the place in the conversation is kept. In another, a second line claims the same call, and both lines show with the mark. A line id the page hasn't seen is the only trigger. A mark isn't one, since some lines stay marked for good: a test has such a line on the page while the conversation goes on, and the earlier parts are read once for it and not again.
- [ ] Two windows can hold different starts of one conversation. A line that ended after the later start, and whose call is before it, still shows in the window with the later start, ahead of its items and with the mark, as the route shows it. The store places that line beside its call, ahead of that start, so the window must not drop it with the other items there. A test has the two windows and that line.

**Dependencies**: Blocked by <<ISSUE:13>>, <<ISSUE:16>>

**Type**: code

**Files**: `docs/window-list.md` (changed), `ui/src/App.tsx` (changed), `ui/src/Conversation.tsx` (changed), `ui/src/HandOffNotice.tsx` (changed), `ui/src/PermissionCard.tsx` (changed), `ui/src/QuestionCard.tsx` (changed, once bunki#261 adds it), `ui/src/cardPlace.tsx` (changed), `ui/src/conversationOrder.ts` (changed), `ui/test/dom.ts` (changed), `ui/test/misclick.test.tsx` (changed), `ui/test/question.test.tsx` (changed, once bunki#261 adds it), `ui/test/boxplace.test.tsx` (changed, once bunki#261 adds it), `desktop/test/installed.test.mjs` (changed), `ui/src/api.ts` (changed), `ui/src/types.ts` (changed), `ui/test/answered.ts` (changed), `ui/test/api.test.ts` (changed), `ui/test/band.test.tsx` (changed), `ui/test/bridge.test.tsx` (changed), `ui/test/cannotmessage.test.tsx` (changed), `ui/test/cardband.test.ts` (changed), `ui/test/changes.test.tsx` (changed), `ui/test/earlier.test.tsx` (changed), `ui/test/github.test.tsx` (changed), `ui/test/held.test.tsx` (changed), `ui/test/home.test.tsx` (changed), `ui/test/lost.test.tsx` (changed), `ui/test/mark.test.tsx` (changed), `ui/test/markdown.test.tsx` (changed), `ui/test/marks.test.tsx` (changed), `ui/test/order.test.tsx` (changed), `ui/test/page.test.tsx` (changed), `ui/test/permission.test.tsx` (changed), `ui/test/presence.test.tsx` (changed), `ui/test/refresh.test.tsx` (changed), `ui/test/refusal.test.tsx` (changed), `ui/test/remove.test.tsx` (changed), `ui/test/runas.test.tsx` (changed), `ui/test/scrollend.test.tsx` (changed), `ui/test/session.test.tsx` (changed), `ui/test/setup.test.tsx` (changed), `ui/test/steps.test.tsx` (changed), `ui/test/tools.test.tsx` (changed), `ui/test/unarmed.test.tsx` (changed), `ui/test/waiting.test.tsx` (changed), `ui/test/waitlines.test.tsx` (changed), `ui/test/waitmark.test.tsx` (changed), `ui/test/window.test.tsx` (changed), `ui/test/words.test.tsx` (changed), `docs/notes/ui-views.md` (changed)

**Needs review from**: the window's cards and requests work, for `ui/src/PermissionCard.tsx`, `ui/src/QuestionCard.tsx`, `ui/src/cardPlace.tsx` and their tests.

**Repo**: tsukumogami/bunki

**Group**: page-conversation

### Issue 18: feat(ui): keep drafts and opened conversations, and show a message at the press

**Goal**: A draft stays with its session, the ten most recently opened conversations draw at once when selected again, and a sent message shows when Send is pressed.

**Acceptance Criteria**:
- [ ] With niwa taking 5 seconds to answer a send, the message is in the conversation within 1 second of the press with its state, and shows once after the record holds it, at every redraw in between.
- [ ] A refused message, and one bunki can't tell about, say so where the message stands, and their text can be put back in the box.
- [ ] A send whose request breaks is sent again with the same id once bunki-core can be reached, for up to 15 seconds, and niwa gets it once. With no answer by then, or when a restarted bunki-core refuses the credential, the message says bunki can't tell what happened to it and the page sends nothing more by itself.
- [ ] A refused message, or one bunki can't tell about, can be dismissed. It goes from the conversation in every window, stays gone after a reload, and leaves the draft as it was.
- [ ] Taking a message out by its id, which the page does since step 4, still holds with drafts kept: step 4's tests for two windows, an older list and a changed message pass unchanged.
- [ ] With two windows on a session that has a handed-back message, both may put its text in the box. The one bunki-core tells that it's gone already takes it out again, unless the person has changed it, so the text is left in one box. A window whose own request to take it out got no answer keeps the text when it asks again and is told the message is gone.
- [ ] A half-typed message, a conversation scrolled part way, a list scrolled part way and the selection are all unchanged after three other sessions each change and three items arrive in the open conversation. One test holds them together.
- [ ] Clicking between ten opened sessions, twice round, never draws an empty or loading conversation. One that grew meanwhile shows its new items within 1 second.
- [ ] Text typed for one session is in its box after selecting two others and after going to the home view, and stays while three other sessions change. The fix for bunki#339 has the page keep each session's text above the conversation before this step. This step takes that over, and its tests pass unchanged.
- [ ] Three faults of the message box that are older than step 4 are gone, each with a test. When Withdraw is told that the message is gone, the message leaves the box at once, not at the next list. A notice that a message was sent doesn't take the place of the warning on a handed-back one whose text is still in the box; the fix for bunki#339 did this already, and its test passes unchanged. Withdraw on a list older than what bunki-core holds says so when the message was already delivered, and when the message was handed back in the meantime its text comes with its warning.
- [ ] `Kept.takeBack` asks bunki-core once for each message. When that asking fails or isn't made, the page asks again by itself, no faster than the next criterion allows, and the text goes into the box once only. `withText` moves out of `MessageBox.tsx` first, or the box and `kept.ts` import each other.
- [ ] While a box stays open, a delivered or handed-back message whose take-out keeps failing isn't asked for again at every refresh. A test counts the requests; today none does, and removing the box's memory of the messages it dealt with fails no test.
- [ ] A handed-back message survives the window closing before it was shown, and stands beside a held one without either replacing the other.
- [ ] The test that said typed text is gone after going home says it's kept, as the PRD asks, which the fix for bunki#339 changes. No other check changes its meaning.

**Dependencies**: Blocked by <<ISSUE:10>>, <<ISSUE:17>>

**Type**: code

**Files**: `docs/window-list.md` (changed), `ui/src/App.tsx` (changed), `ui/src/MessageBox.tsx` (changed), `ui/src/Conversation.tsx` (changed), `ui/src/TaskList.tsx` (changed), `ui/src/drafts.ts` (changed), `ui/src/kept.ts` (changed), `ui/src/api.ts` (changed), `ui/src/types.ts` (changed), `ui/src/styles.css` (changed), `ui/test/drafts.test.tsx` (changed), `ui/test/sent.test.tsx` (new), `ui/test/kept.test.ts` (changed), `ui/test/home.test.tsx` (changed), `ui/test/held.test.tsx` (changed), `ui/test/refresh.test.tsx` (changed), `ui/test/cannotmessage.test.tsx` (changed), `ui/test/waiting.test.tsx` (changed), `ui/test/words.test.tsx` (changed), `docs/notes/ui-views.md` (changed)

**Repo**: tsukumogami/bunki

**Group**: page-messages

### Issue 19: feat(ui): draw the workflow step line from the store

**Goal**: The step line of the open session reads its entry in place of asking for it.

**Acceptance Criteria**:
- [ ] The step line shows today's words for every case its tests hold, fed by commits.
- [ ] A failed steps read shows today's words for it on the step line and nowhere else, and clears at the next answer.
- [ ] A change to another session's steps doesn't touch the open one's line.
- [ ] Over one minute with nothing changing, the page sends no request for session content but its one open feed, and a change made after that minute still shows.

**Dependencies**: Blocked by <<ISSUE:17>>

**Type**: code

**Files**: `docs/window-list.md` (changed), `ui/src/StepLine.tsx` (changed), `ui/src/App.tsx` (changed), `ui/test/steps.test.tsx` (changed), `ui/test/scrollend.test.tsx` (changed), `ui/test/refresh.test.tsx` (changed)

**Repo**: tsukumogami/bunki

**Group**: page-steps

### Issue 20: perf(ui): redraw only the parts whose content changed

**Goal**: Each part redraws by itself, and the redraw count holds it to that in the tests and in the packaged app.

**Acceptance Criteria**:
- [ ] On twenty sessions with another one open, a changed mark on one counts a redraw for its row, and for "Waiting on you" only when what that lists changed. Every other row, the conversation, its items, the message box and the step line count zero.
- [ ] With the changed session open, its header counts too, and its message box only when what the box offers changed. With the home view showing, the home view counts too.
- [ ] An item that arrives in the open conversation redraws no earlier item and no row.
- [ ] A session whose mark becomes Not running moves to its place, and only its own row counts a redraw.
- [ ] Every case in `ui/test/misclick.test.tsx` passes with its checks unchanged. When only one part of the page redraws, a permission card that this moves still takes no click for 700 milliseconds, and the message box still keeps its place.
- [ ] A session nobody touches shows the same mark, word and wait line at every sample over five minutes while others change, its age aside.
- [ ] In the packaged app, the page holds no count with it off, and counts once it's switched on, with no special build.

**Dependencies**: Blocked by <<ISSUE:18>>, <<ISSUE:19>>

**Type**: code

**Files**: `docs/window-list.md` (changed), `ui/src/App.tsx` (changed), `ui/src/Band.tsx` (changed), `ui/src/SessionTree.tsx` (changed), `ui/src/TaskList.tsx` (changed), `ui/src/Home.tsx` (changed), `ui/src/Conversation.tsx` (changed), `ui/src/MessageBox.tsx` (changed), `ui/src/StepLine.tsx` (changed), `ui/src/redraws.ts` (changed), `ui/src/conversationOrder.ts` (changed), `ui/test/redrawcount.test.tsx` (new), `ui/test/misclick.test.tsx` (changed), `desktop/test/installed.test.mjs` (changed), `docs/bunki-core.md` (changed), `docs/notes/ui-views.md` (changed)

**Needs review from**: the window's cards and requests work, for `ui/test/misclick.test.tsx` and how the cards redraw.

**Repo**: tsukumogami/bunki

**Group**: page-redraws

### Issue 21: refactor: remove the page's pollers and the routes only they used

**Goal**: Delete what nothing uses any more and move the tests that read it to the feed with their limits kept, so one way of learning a session's state is left.

**Acceptance Criteria**:
- [ ] `ui/src/poller.ts` and `ui/src/needsPoll.ts` are gone, and a test finds no timer in the page that asks for session content.
- [ ] The routes that read the list, changes, lineage, needs, waits, modes, steps and raisers are gone, with their handlers and limits. A read of each is refused as an address or a method bunki-core doesn't serve. Starting a session still answers at `POST /api/tasks`. Nothing in the page calls a removed route: Refresh and the check of a stored credential left them in step 16, and what the tests of those two check stays.
- [ ] A session started with niwa in a terminal while bunki wasn't running is listed on the feed and takes a message sent from the window, in `core/cmd/bunki-core/terminal_test.go`.
- [ ] The conversation route answers only for earlier messages, and still shares the limit of two reads at a time with the loop. It no longer tells the question's holder anything: only the feed does. The two tests from bunki#255 that have the route tell it, `core/internal/api/question_test.go` and `core/cmd/bunki-core/question_test.go`, are moved to the feed.
- [ ] The promptness and load runs read the feed, with every limit they hold today kept or made tighter to the PRD's.
- [ ] No behaviour check is deleted without its replacement on the feed named in the pull request.
- [ ] `core/tools/wordcheck` finds no name left over from a removed route, and `core/tools/schemagen` writes every schema that's left with no difference.
- [ ] `docs/bunki-core.md` and the notes describe the store, the loop and the feed, and no longer describe a poll that's gone. The index in `CLAUDE.md` names no removed route.

**Dependencies**: Blocked by <<ISSUE:20>>

**Type**: code

**Files**: `docs/window-list.md` (changed), `ui/src/poller.ts` (removed), `ui/src/needsPoll.ts` (removed), `ui/src/App.tsx` (changed), `ui/src/api.ts` (changed), `ui/src/types.ts` (changed), `ui/test/needsfake.ts` (removed), `ui/test/needs.test.ts` (changed), `ui/test/api.test.ts` (changed), `ui/test/session.test.tsx` (changed), `core/internal/tasks/tasks.go` (changed), `core/internal/tasks/tasks_test.go` (changed), `core/internal/api/api.go` (changed), `core/internal/api/changes.go` (removed), `core/internal/api/raisers.go` (removed), `core/internal/api/lineage.go` (changed), `core/internal/api/needs.go` (changed), `core/internal/api/steps.go` (changed), `core/internal/api/waits.go` (changed), `core/internal/api/mode.go` (changed), `core/internal/api/shared.go` (changed), `core/internal/api/requests.go` (changed), `core/internal/api/niwareads.go` (changed), `core/internal/api/api_test.go` (changed), `core/internal/api/changes_test.go` (removed), `core/internal/api/raisers_test.go` (removed), `core/internal/api/lineage_test.go` (changed), `core/internal/api/needs_test.go` (changed), `core/internal/api/steps_test.go` (changed), `core/internal/api/pace_test.go` (changed), `core/internal/api/dropreads_test.go` (changed), `core/internal/api/niwareads_test.go` (changed), `core/internal/api/remove_test.go` (changed), `core/internal/api/requests_test.go` (changed), `core/internal/api/question_test.go` (changed, once bunki#255 adds it), `core/internal/api/window_test.go` (changed), `core/internal/pagedata/pagedata.go` (changed), `core/cmd/bunki-core/main.go` (changed), `core/cmd/bunki-core/e2e_test.go` (changed), `core/cmd/bunki-core/held_test.go` (changed), `core/cmd/bunki-core/listingexit_test.go` (changed), `core/cmd/bunki-core/make_test.go` (changed), `core/cmd/bunki-core/refusal_test.go` (changed), `core/cmd/bunki-core/send_test.go` (changed), `core/cmd/bunki-core/start_test.go` (changed), `core/cmd/bunki-core/promptness_test.go` (changed), `core/cmd/bunki-core/load_test.go` (changed), `core/cmd/bunki-core/tasklist_test.go` (changed), `core/cmd/bunki-core/conversation_test.go` (changed), `core/cmd/bunki-core/marks_test.go` (changed), `core/cmd/bunki-core/modes_test.go` (changed), `core/cmd/bunki-core/needs_test.go` (changed), `core/cmd/bunki-core/steps_test.go` (changed), `core/cmd/bunki-core/stepsfixtures_test.go` (changed), `core/cmd/bunki-core/waits_test.go` (changed), `core/cmd/bunki-core/raisers_test.go` (changed), `core/cmd/bunki-core/lineage_test.go` (changed), `core/cmd/bunki-core/permissionlines_test.go` (changed), `core/cmd/bunki-core/question_test.go` (changed, once bunki#255 adds it), `core/cmd/bunki-core/terminal_test.go` (changed), `core/cmd/bunki-core/shutdown_test.go` (changed), `core/tools/fixture/script.go` (changed), `core/tools/fixture/permission.go` (changed), `core/tools/sentinel/main.go` (changed), `core/tools/schemagen/main.go` (changed), `core/tools/wordcheck/check.go` (changed), `core/tools/wordcheck/check_test.go` (changed), `schema/bunki.lineage.v1.json` (removed), `schema/bunki.mode.v1.json` (removed), `schema/bunki.needs.v1.json` (removed), `schema/bunki.steps.v1.json` (removed), `schema/bunki.task-list.v1.json` (removed), `schema/bunki.wait.v1.json` (removed), `.github/workflows/ci.yml` (changed), `docs/bunki-core.md` (changed), `docs/notes/core-sessions.md` (changed), `docs/notes/core-koto-reads.md` (changed), `docs/notes/core-permission-requests.md` (changed), `docs/notes/core-tests.md` (changed), `docs/notes/ui-views.md` (changed), `CLAUDE.md` (changed, its index only)

**Needs review from**: the window's cards and requests work, for `core/internal/pagedata/pagedata.go`, `core/internal/api/requests.go`, `core/internal/api/requests_test.go`, `core/internal/api/question_test.go`, `core/cmd/bunki-core/question_test.go`, `core/cmd/bunki-core/permissionlines_test.go` and `core/tools/fixture/permission.go`.

**Repo**: tsukumogami/bunki

**Group**: remove-pollers

### Gate: session-manager-open

**Before**: Issue 22

**Condition**: bunki-core opens the session manager when it starts, the manager's list gives each session's workspace and name, and bunki#231 is done, so that bunki-core serves the requests and questions of the sessions it runs and takes the answers to them.

### Issue 22: feat(core): show the sessions bunki runs itself from their own manager

**Goal**: Add `hosted.go`: a session whose process bunki holds gets its state from the manager's reports and its requests' counters, and never from the harness's files.

**Acceptance Criteria**:
- [ ] With a stand-in process, a session the manager holds changes on the feed from the manager's report alone. The stand-in's harness files say something else, and a test finds none of them read for its state.
- [ ] Its stop has the mark and the wait line in one commit within 2 seconds of the manager reporting it. The manager saying that no turn is in flight settles it at that look, with no turn-end line and no 3 seconds waited for.
- [ ] A request and a question held for such a session are in its entry at the next look, go at the next look after they end, and an answer from the page reaches their holder once.
- [ ] A session listed by niwa and held by the manager has one entry, and its state comes from the manager.
- [ ] With two windows on one workspace and a request in each one's conversation, closing one window lets only its own request run out. In a crashed window, a request or a question that came in since is let go by 30 seconds.
- [ ] `Viewed` is called with the task's id for both arguments, held by a test in which the task's id and the harness session's id differ, and a request in the open conversation is still held after 3 seconds.
- [ ] A message held for such a session stays held while the session has a request or a question open, one that came up just before the send included. The last check before a send finds both in what bunki holds itself. Until this step it finds a held question only by the session's status record, since `Pending` in `core/internal/permreq` answers for permission requests alone.
- [ ] Nothing in the entry says which kind of session it is, beyond what the page shows today.

**Dependencies**: Blocked by <<ISSUE:11>>, <<ISSUE:12>>, <<ISSUE:13>>

**Type**: code

**Files**: `core/internal/watch/hosted.go` (new), `core/internal/watch/hosted_test.go` (new), `core/internal/watch/watch.go` (changed), `core/internal/watch/open.go` (changed), `core/internal/watch/open_test.go` (changed), `core/cmd/bunki-core/main.go` (changed), `core/cmd/bunki-core/hosted_test.go` (new), `core/internal/api/held.go` (changed), `docs/bunki-core.md` (changed), `docs/notes/core-marks.md` (changed), `docs/notes/core-own-sessions.md` (changed)

**Needs review from**: the sessions work, whose manager this reads. A change found necessary in `core/internal/sessions` or `core/internal/child` is theirs to make first.

**Repo**: tsukumogami/bunki

**Group**: hosted-sessions

## Dependency Graph

```mermaid
graph TD
    I1["#1: the store"]
    I2["#2: marks from records already read"]
    I3["#3: the fixture's sign files"]
    I4["#4: held messages with ids"]
    I5["#5: the loop, listing and lineage"]
    I6["#6: marks in the loop"]
    I7["#7: waits and modes on a sign"]
    I8["#8: needs, raisers and steps"]
    I9["#9: conversations in the store"]
    I10["#10: sent messages"]
    I11["#11: the feed"]
    I12["#12: a stop held and shown whole"]
    I13["#13: telling the holders"]
    I14["#14: the shared worker"]
    I15["#15: the page's store"]
    I16["#16: list, band and home view"]
    I17["#17: the open conversation"]
    I18["#18: drafts and sent messages"]
    I19["#19: the step line"]
    I20["#20: redraws per part"]
    I21["#21: pollers and routes removed"]
    I22["#22: sessions bunki runs itself"]

    I1 --> I5
    I3 --> I5
    I4 --> I5
    I2 --> I6
    I5 --> I6
    I6 --> I7
    I7 --> I8
    I6 --> I9
    I4 --> I10
    I7 --> I10
    I9 --> I10
    I8 --> I11
    I9 --> I11
    I11 --> I10
    I7 --> I12
    I8 --> I12
    I9 --> I12
    I11 --> I12
    I11 --> I13
    I11 --> I14
    I15 --> I14
    I14 --> I16
    I8 --> I16
    I12 --> I16
    I15 --> I16
    I13 --> I17
    I16 --> I17
    I10 --> I18
    I17 --> I18
    I17 --> I19
    I18 --> I20
    I19 --> I20
    I20 --> I21
    I11 --> I22
    I12 --> I22
    I13 --> I22

    classDef done fill:#c8e6c9
    classDef ready fill:#bbdefb
    classDef blocked fill:#fff9c4

    class I1,I2,I3,I4,I15 ready
    class I5,I6,I7,I8,I9,I10,I11,I12,I13,I14,I16,I17,I18,I19,I20,I21,I22 blocked
```

**Legend**: Green = done, Blue = ready, Yellow = blocked

The gates aren't drawn: `cards-and-questions` stands before 13 and 17, `window-list-and-page-work` before 16 to 21, and `session-manager-open` before 22.

## Implementation Sequence

Once bunki#286 is merged, any two steps side by side may both change `docs/window-list.md`; the second to merge runs the refresh again.

**Start now, side by side**: 1, 2, 3 and 4. That list aside, they share no file, and none uses a type another changes.

**The core**: 5, then 6. After 6, two lines run side by side: 7 then 8, and 9. They meet at 11, the feed. 10 comes after it, when there's room. The two lines share `core/internal/watch/looks.go`, `core/internal/watch/koto.go`, `core/internal/pagedata/pagedata.go`, `core/internal/store/values.go`, `core/internal/store/origins.go`, `core/cmd/bunki-core/main.go` and `docs/bunki-core.md`, so the second to merge takes the first's changes in. Step 10 also waits for 7, since a message sent to a stopped session is a sign for its wait, and for 11, since it times a sent message on the stream.

**After the feed**: 12, 13 and 14 can go side by side. 12 and 14 wait for no gate, and 13 waits for its own. 12 and 13 both change `core/internal/watch/status.go` and `docs/bunki-core.md`, and the second to merge takes the first's changes in. 22 follows 12 and 13, since its requests are let go by the method 13 adds, so the four pull requests before 13 hold it up too, and so does bunki#231, which its own gate names. It can run beside the page's steps. It shares `docs/bunki-core.md` with 20 and 21, and `core/cmd/bunki-core/main.go` with 21. The timed run of the turn-end line holds up no step, only the claim of 2 seconds for an ordinary turn's end.

**The page**: 15, 14, 16, 17, then 18 and 19 side by side with `ui/src/App.tsx`, `ui/test/refresh.test.tsx` and `docs/window-list.md` in common, then 20 and 21. Step 16 waits for 12, since its rows show a stop whole. Step 17 waits for 13 as well, since moving the conversation off its route would otherwise end the signal that has a terminal session's question held.

15 waits for nothing and comes first here. 14 follows it and can be built beside the core's steps, so 16 comes as early as it can: once 12 is in, since 16 merges after 12. Steps 17 to 21 come after 16 and take in whatever has changed the page since, the session list's new look among it.

The longest line is 1, 5, 6, 7, 8, 11, 12, 16, 17, 18, 20, 21.

### Where each requirement lands

| Requirement | Step |
|-------------|------|
| One origin for each fact (R1) | 1; no timer left in the page: 19, 21 |
| The window is told (R2) | 11, 14, 19 |
| A stop whole within 2 seconds (R3) | 12 in the store and on the stream, 16 on the page. For an ordinary turn's end the 2 seconds are claimed only once the turn-end line's timing is settled |
| An interrupted turn within 5 seconds; a slow koto or niwa (R4) | 12, 16 |
| The need follows once (R5) | 8, 12, 16 |
| Other sessions stay put (R6) | 6, 16, 20 |
| What the person was doing survives (R7) | 16, 17, 18 |
| Drafts and handed-back messages (R8) | 4, 15, 18 |
| Opened conversations at once (R9) | 15, 18 |
| A sent message within 1 second, once (R10) | 10, 11, 18 |
| Sending doesn't wait on a listing (R11) | 5 |
| A reply within 2 seconds (R12) | 9, 11, 17 |
| A slow listing marks only the list out of date (R13) | 5, 6, 16 |
| Each source marks its own part (R14) | 5, 7, 8, 16, 19 |
| An unreadable conversation asked for once (R15) | 9, 17 |
| A lost connection is only that (R16) | 14, 16 |
| No niwa or koto process for state or turns in ten idle minutes (R17) | 5, 7, 11 |
| Asked once for all windows (R18) | 9, 11, 14 |
| Six and twenty windows (R19) | 11, 12, 14, 16 |
| Sending needs no import (R20) | 5, and the terminal-session run moved to the feed at 21 |
| Sessions bunki runs itself (R21) | 13, 22 |
| Redraws counted per part (R22) | 15, 20 |
| Nothing else changes (R23) | every step |
| Standard library only, small core (R24) | every core step |
| The same guard and a stop in time (R25) | 5, 11 |
| Checking is cheap (R26) | 5, and measured again at 11 with every look in place |
| Room for one workspace (R27) | 5 |
| Delivered in steps (R28) | every step |
| Earlier choices amended (R29) | the pull request that brings the design |

### Open issues and the step that settles them

| Issue | Step |
|-------|------|
| bunki#444, a slow window can lose its feed after 5 seconds though it still reads | Its own pull request settles it, before 16 has the page read the feed. |
| bunki#66, a conversation answered 404 is asked for forever | 17 settles it. |
| bunki#103, the home view reads every waiting session's conversation | 16 settles it. |
| bunki#69, on macOS the list stays on niwa's timeout after the system's prompt is allowed | 5 brings the 5-second retry and 16 the words. The issue stays open until someone tries it by hand on a Mac with the workspace folder on a removable volume, since why the old retries kept failing isn't known. |
