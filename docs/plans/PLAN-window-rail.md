---
schema: plan/v1
status: Active
execution_mode: coordinated
split_mode_source: intent
split_rationale: |
  Hard Constraint. Two merges of other work stand between the steps. Steps 1
  and 2 wait for neither. A part gets a new surface only once it draws from the
  window store, so the count and its screens (3), the frame and the list (4) and
  the card and keys (5) wait for step 16 of the store's plan (bunki#300), and the
  conversation's sheet (6) for its step 17. One pull request can't sit on both
  sides of a gate. Steps 3 to 5 share a gate and are apart because each builds on
  the one before it, is large enough to be read by itself, and leaves a window
  that looks finished.
tracking_level: none
upstream: docs/designs/DESIGN-window-rail.md
milestone: "a window that reads at a glance"
issue_count: 6
---

# PLAN: a window that reads at a glance

## Status

Active

## Scope Summary

Six pull requests in this repository give bunki's window readable type and
controls that answer the pointer, a count that opens everything waiting on the
person, a sessions list that folds into a bar of icons, one-line rows with
search and keys, and the conversation on a raised sheet. The app also brings
each window back at its size and place.

No step edits the permission card, the question card or `ui/src/cardPlace.tsx`,
and none changes the message box or the conversation's rows beyond type sizes
and colours. No step draws a side pane. How one shares the window's width, and
remembering whether it was open, come with the pane.

## Decomposition Strategy

Horizontal, along the design's own phases. A thin slice through all of it would
need the list and the conversation on the window store at once, and they arrive
there one after the other.

**The count comes before the frame.** The frame would seem the first thing to
build once the list draws from the store. But the bar's badge needs a count, and
the count needs a screen to open, or the folded list would hide the questions.
So step 3 brings those, on today's rail, and step 4 the frame. Both can be
started the day the store's step 16 is on `main`: step 4's
`ui/src/frame.ts` and its tests touch nothing step 3 does.

**The new list appears whole.** Step 4 brings the fold, the one-line rows and the
search together, so nobody sees the new frame round the old rows. That makes it
the biggest step, so its commits are in an order that lets each be read by
itself. If its review finds it too big, there's one place to split it: the rows
and the search, commits 7 and 8, go into a pull request of their own after the
fold, and the Find icon goes with the search. Both parts are then in the same
release.

**Some of the code began as a trial.** Steps 3 and 4 start from
`trial/folding-list` at 1c415eea, a trial of the folding list on the page as it
was before the window store. It isn't in this repository's branches. Its code is
moved over by hand, since the parts have to read the store, and gets the same
tests and review as any other. Three things in it don't hold, and each needs a
test that fails on the trial and passes here: a press outside the list laid over
the conversation also presses what's under it, nothing guards against a press
sent just after something moved, and the count is of questions, so it can differ
from the rows. Those tests drive the whole page by its words and roles, so the
same test runs on both, and the pull request says what each showed on the trial.

**The window's size and place is a step of its own.** It draws nothing and
changes only the desktop app, so it needn't wait for the list.

**What merges when.** Drafts can be opened at any time. No step merges before
bunki#286 is on `main` with its checks passed, and none while `main` is closed
for cutting bunki 0.13.0. Once bunki#286 is there, each step changes the entries
of `docs/window-list.md` for what it replaces, in the same pull request.

**The bar for every step.**

- Every CI job passes at the final head, the three macOS ones included.
- The changed entries are in `docs/window-list.md`, a new test starts with twelve
  zeros there, and `go run ./core/tools/windowlist -refresh` has filled in the
  digits. Where the builder's machine can't run Go, the refresh runs on a hosted
  Linux runner and its lines are committed.
- Before a step leaves draft, its builder looks at pictures of the whole window
  in a headless browser with made-up sessions, at 1200 by 800 and 480 by 320, in
  light and dark, new parts beside the ones not yet changed. The pull request
  shows them, and names each part with a new surface and the test that shows it
  draws from the window store.
- From step 3 on, `ui/test/answers.test.tsx`, step 1's test of hover and pressed
  looks, renders every view and control the step adds.
- Text and background pairs hold 4.5 to 1 and marks 3 to 1 in
  `npm run contrast`, and no text is under 12 pixels.
- Every word on the page says "session", and `ui/test/words.test.tsx` renders
  every new view.
- `docs/wireframes/visual-design/index.html` shows the step's look, and notes go
  on the page under `docs/notes/` their subject belongs to.
- Step 1 is read by one reviewer when it's built, and by three once bunki#286 is
  on `main` and the step has taken `main` in. Steps 2 to 6 are each read by
  three, once, at the final head.

## Issue Outlines

### Issue 1: feat(ui): make text readable and controls answer the pointer

**Repo**: tsukumogami/bunki

**Group**: type-and-answers

**Goal**: Change text sizes, typeface, contrast, and how today's controls and rows look under the pointer and while pressed. Nothing else: no new surface or panel, no change to the rail's width or the title bar's buttons.

**Acceptance Criteria**:
- [ ] `tokens.css` holds the design's sizes, and a check over the page's styles fails on each of these, planted one at a time: text under 12 pixels, 12-pixel text (none is allowed until the bar exists), a session name in the list that isn't 14, conversation text that isn't 15, and a typeface other than the system's anywhere but on machine values and the wordmark.
- [ ] The bundled interface typeface is gone from the build, and the wordmark's and machine values' files stay.
- [ ] One shared rule gives every button and row a hover and a pressed look, on the navy rail and on the main area. A test finds every kind of row and button on the rendered page and fails for one with either look missing, for a planted control that has none, and for one whose look changes its size, border width or place. Buttons that are off don't change.
- [ ] The permission card's buttons have both looks, and so do the question card's once that card is on `main`. The change touches neither card's files.
- [ ] Every hover and pressed pair, on the rail too, is in `ui/contrast.json` and passes in light and dark.
- [ ] With twenty made-up sessions, some with names too long for the rail and one with a question waiting, no text is cut off or overlaps at the new sizes, beyond the names, the closed line of a waiting question, and who started a session in the band's second line. All three end in an ellipsis when they're too long, as today. Opening the question shows it whole; the band's line keeps the kind of wait and the age whole. The rail's width, the title bar's buttons, the order and number of controls, and the areas of every screen are as before. Only type sizes change a height. No page test lays text out, so this is measured on the rendered page in a headless browser, and the pull request says what was measured.
- [ ] The step merges only once bunki#286 is on `main` and this branch has taken `main` in.

**Dependencies**: None

**Type**: code

**Files**: `ui/src/tokens.css`, `ui/src/styles.css`, `ui/src/fonts.css`, `ui/contrast.json`, `ui/scripts/css.mjs`, `ui/css-exceptions.json`, `ui/test/tokens.test.ts`, `ui/test/fonts.test.ts`, `ui/test/answers.test.tsx`, `docs/wireframes/visual-design/index.html`, `docs/notes/ui-look.md`, `docs/window-list.md`

### Issue 2: feat(desktop): bring each window back at its size and place

**Repo**: tsukumogami/bunki

**Group**: window-place

**Goal**: Keep each workspace window's size, place and maximized state in `windows.json`, and use them when the window is opened again.

**Acceptance Criteria**:
- [ ] Two workspaces' windows moved and resized differently come back, after a quit and a start, each at its own size and place. So does a window closed on its own and opened again, with New window and the chooser too. A window that already shows a workspace stays where it is when another is picked in it. A maximized one comes back maximized, and unmaximizing it gives the size it had before.
- [ ] Bounds are written half a second after a move or resize ends, and on a window's `close` event, before its bounds are gone. A quit within that half second loses nothing.
- [ ] A place on a display that's no longer there comes back wholly on one that is. A place larger than its display is cut to it, and none is under 480 by 320.
- [ ] `parseRecord` drops a place that has a missing, fractional or out-of-range number, keeps the others, and takes the last of two with the same root. When `places` isn't a list it's read as empty. The open windows survive every one of these. A record without `places` reads as today, and one with it still reads as version 1. At most 20 are kept, the last used.
- [ ] Where the system doesn't give an app its window's place, the size alone comes back, and a test covers that branch.
- [ ] Only workspace windows are remembered. The chooser, the tool-check page, the stopped-core page and the window that says a quit waits for niwa open at the sizes they have today and write no place. A chooser window that turns to a workspace with a kept place takes that place, fitted to the displays, maximized if it was, or the size alone where the system gives no place. With none kept, the chooser's place becomes the workspace's. While another window shows the same workspace, the chooser stays where it is and that window's kept place isn't overwritten.
- [ ] The second click of a double-click on a workspace does nothing in a chooser window that goes to a kept place: the window moves 700 milliseconds after the pick, and no press reaches the page before then.
- [ ] A test goes through the chooser: two workspaces, one window closed, its workspace opened again with New window and picked, then a quit and a start.
- [ ] Reading, pruning and fitting a place are plain functions in `desktop/src/shared/windows.ts`, tested without Electron. The last places are written before the quit starts to wait for niwa.
- [ ] `docs/window-list.md` has an entry for the remembered size and place, and "move and size the window" is changed.
- [ ] The step merges only once bunki#286 is on `main` and this branch has taken `main` in.

**Dependencies**: None

**Type**: code

**Files**: `desktop/src/shared/windows.ts`, `desktop/src/main/main.ts`, `desktop/src/main/window.ts`, `desktop/test/windows.test.mjs`, `desktop/test/installed.test.mjs`, `docs/notes/desktop-windows.md`, `docs/window-list.md`

### Gate: list-draws-from-the-store

**Before**: Issue 3

**Condition**: step 16 of the plan in bunki#300, "draw the list, the band and the home view from the store", is on `main` with its own checks passed. The one that counts most here is its first: a stop changes its own row in one redraw and moves no other row. Whoever starts step 3 finds that test's name and its passing run on `main`, and writes both in the pull request. An ask's content also reaches the page through the store: all that `OpenAsk` draws today, which is what's needed, the question in full, the background, the problem, the command, the possible answers and what waits on the answer. A test on `main` feeds a need with that content through the store and finds it on the page. If there's none, step 3 doesn't start.

### Issue 3: feat(ui): open everything that waits from one count

**Repo**: tsukumogami/bunki

**Group**: waiting-count

**Goal**: Replace the questions above the rows with one count of the sessions that wait, which opens a Waiting screen from anywhere. Turn the home view into Overview, give the states their new words and shapes, and bring the guard against stray presses.

**Acceptance Criteria**:
- [ ] `ui/src/waiting.ts` gives the waiting sessions, the count's text and its sentences from `needsBand`, and the rows, the count and the Waiting screen all read it. The count equals the rows reading Waiting on you when one session has two questions, when a permission request is among them, and when a working session has one. A folded branch leaves the count as it is.
- [ ] For each row of the design's table of what `needs/` says but its last, each with and without an open item in that session, the count reads "9+" beside nine others and "0+" beside none. Its accessible name and the Waiting screen name the session and say which case it is: `reading` never reads as a failed read, `slow` reads as an old answer, and `read_failed` wins over the `status` beside it. With every read whole there's no plus sign, and with the connection lost there's no number.
- [ ] For each of the four ways the session list can fall short, which are `waiting`, `out_of_date`, an entry of `stale_workspaces` with this window's root and a problem that concerns this window, the count reads "2+" with two waiting and "0+" with none. Its accessible name and the Waiting screen say which it is, and nothing on the page says that nobody waits. A problem or a stale entry about another workspace changes nothing. bunki#394 describes the last case.
- [ ] With sessions of two workspaces in the store, the rows, the count, the Waiting screen, Overview and the notices show only this window's. Held messages for sessions no longer listed carry no workspace, so they show in every window, as today.
- [ ] A page test with one session asking two questions, beside another asking one, finds a count of 2 and two rows reading Waiting on you. It fails on the trial.
- [ ] From the conversation, Overview, Workspaces and the new-session form, one press on the count shows every open question and permission request, each in the words it has today, each with today's card, hand-off notice and possible answers. During the first read the screen shows what's been read so far, the permission cards included, and says the rest is coming.
- [ ] The permission card's and `cardPlace.tsx`'s tests pass on the Waiting screen, and neither file changes.
- [ ] `OpenAsk`, which shows a whole ask, moves to the Waiting screen as it is on `main`, with its tests. An entry's opening moves the entries below it only on the person's own press. An entry left open is still open after going to another screen and back, with the connection lost meanwhile too, and a change of workspace clears it. Answering in bunki is bunki#186's. If it reaches `main` before this step, this step moves it along with `OpenAsk`, with its tests, and a half-typed answer is kept and cleared as the open entry is.
- [ ] With the pointer resting on a row, a question opens in one session and another closes elsewhere: every row's place and height is the same after each redraw. The test sends both through the store.
- [ ] Each of the eight states shows the design's word and shape, no two share either, and gold is on Waiting on you alone. A session gone or refused keeps its state when it also has a wait, a wait on a question counted for another session reads Will resume, a wait on a question that no needs answer holds reads Can't tell, also beside one counted for another session, and so does "Unknown to niwa". The rail's own inks are kept.
- [ ] Overview lists every session once, children included, in the design's six groups and their order, with the troubles and the notifications-off line above them. A test with a session in each of the eight states finds each in its group. The Waiting on you group holds exactly the sessions of the count's set. Its entries show no question, card or answer, and pressing one opens the session. A closing line arriving moves no entry.
- [ ] A session on Overview that changes state is in its new group after one redraw. A press sent within 700 milliseconds on an entry that moved or arrived at the pointer or the focus opens nothing, and at 701 it does. That test fails on the trial. With the connection lost no entry changes group, and an Overview opened after the loss has the groups from before it, Waiting on you included. After a change of workspace during the loss, nothing of the workspace before it is on Overview.
- [ ] One `Screen` value says which screen shows, and going away from a half-written form or message and back loses nothing it keeps today.
- [ ] `ui/src/settle.tsx` drops a click, an Enter and a Space sent within 700 milliseconds of a row, Waiting entry or Overview entry arriving or moving at the pointer or the focus, and lets them through at 701. Tests cover an entry added above, one removed, the setup band pushing the whole list down, and a scroll the page made. A scroll by the person drops nothing. Waiting entries keep their order while the screen is open.
- [ ] A system notification still fires for what it does today, and pressing one opens its session.
- [ ] The pictures of this step show today's rail with the count and no questions above the rows, in light and in dark.
- [ ] No state word that changed is left in its old form in the README or the guides.
- [ ] The entries for seeing what waits, the state words, the home view and notifications are changed in `docs/window-list.md`.
- [ ] With the redraw count on, a question that opens in one session draws that session's row, the count and nothing else of the list. A further need raised by a session that already waits draws no row.

**Order of work**, each a commit with its tests:

1. Read what the store's step 16 left. It keeps `needsBand` and `arrange`, and moves where their input comes from. Note which derived values it declares, how a test feeds it (`ui/test/feedfake.ts`), and whether the row still gets its data from `App.tsx`. Where this plan names a derived value that's there under another name, use the one that's there.
2. `needsBand` gains the list of top sessions whose read has a trouble, with which one, by the design's table of what `needs/` says and in its order. The page's `Needs` type in `ui/src/store.ts` gets `slow` and the status `reading` if the store's steps haven't given it them. `whileChoosing` empties the list too, so the chooser shows no "0+". `ui/test/band.test.tsx` gets each case with and without an open item, and `read_failed` with each status.
3. `waiting.ts`: `waitingOf(band, listed, lost)` is a plain function, tested by itself. `listed` says which of the four troubles the session list has for this window. A second plain function, `listedFor(list, root)`, works it out from `waiting`, `out_of_date`, `stale_workspaces` and, with `concerns` and `shortFor` from `ui/src/lineage.ts`, `problems`. Those two are on `main` since the fix for bunki#394 and take the place of the trial's `partlyListed`. A derived value wraps `waitingOf`, and a second one by session id says whether one row waits. Tests change the store with `apply` and check that an equal answer is the same object.
4. The words and shapes, in `Mark.tsx` and `waits.ts`. One function, `stateOf(session, wait, waits, asked, lost)`, gives one of eight names, and the table of words and shapes is keyed by it. `asked` gives, for the identity of each question the wait is on and that isn't settled, the session it counts for, or nothing when no needs answer holds that identity. A plain function beside `waitingOf` works it out from the same trees. Nothing there gives Can't tell, and another session gives Will resume. Its test runs the design's order of rules over every mark, refusal reason and wait mark there is, so a new one without a rule fails. The word "Waiting on you" comes from `waitingOf` alone.
5. `settle.tsx`, tested by itself on a made-up list, with element boxes set by the test. It measures after each redraw and resize, keeps what it last saw for each guarded element by key, and listens in the capture phase on the frame. It leaves alone anything inside a `CardPlace`.
6. The `Screen` value in `App.tsx`: `selected`, `formOpen` and the chooser's condition become one value and one function that sets it. `goHome`, `openForm` and `show` keep what they do to the conversation and the drafts. The form stays mounted, as today. `App.tsx` also takes over `useAskStates` from `Band.tsx` and `Home.tsx`, with the trees `useShownTrees` remembers, and keeps the last waiting ids and states from before a lost connection. It clears all of these when the workspace changes.
7. `Waiting.tsx`, from the parts of `Home.tsx` that draw the band's trees, kept nearly whole, as the trial does. Two things in them change for the first read: `useShownTrees` in `askStates.ts`, which gives only the opened asks while reading, and the `!settled` stop in `Home.tsx`, which reads no card until every read is done. The order the entries had when that screen opened is a list of keys the screen holds: a key that has gone is dropped, a new one goes to the end. `Overview.tsx` draws the groups from one plain function, `groupsOf`, that takes each session's state and the waiting set and gives each group's ids, and keeps the reader of closing lines from `Home.tsx`.
8. The band leaves `TaskList.tsx`, and the count takes its place at the top, on today's rail and in its colours. The tests that name the band in the list move to the Waiting screen with their checks kept, starting from the trial's moved tests and its helper `ui/test/homeview.ts`. The pull request lists each one that moved.
9. The guides, `docs/window-list.md`, the design page and the pictures.

**What to check first**: whether anything outside the page reads the words that change. `desktop/test/installed.test.mjs`, the README and `docs/install/` do today.

**Dependencies**: Blocked by <<ISSUE:1>>

**Type**: code

**Files**: `ui/src/waiting.ts`, `ui/src/Waiting.tsx`, `ui/src/Overview.tsx`, `ui/src/settle.tsx`, `ui/src/lineage.ts`, `ui/src/App.tsx`, `ui/src/TaskList.tsx`, `ui/src/Band.tsx`, `ui/src/Home.tsx`, `ui/src/askStates.ts`, `ui/src/store.ts`, `ui/src/Mark.tsx`, `ui/src/waits.ts`, `ui/src/styles.css`, `ui/src/tokens.css`, `ui/scripts/lint-css.mjs`, `ui/contrast.json`, `ui/test/waitingscreen.test.tsx`, `ui/test/openask.test.tsx`, `ui/test/overview.test.tsx`, `ui/test/waiting.test.tsx`, `ui/test/settle.test.tsx`, `ui/test/band.test.tsx`, `ui/test/home.test.tsx`, `ui/test/mark.test.tsx`, `ui/test/homeview.ts`, `ui/test/answers.test.tsx`, `README.md`, `docs/window-list.md`, `docs/wireframes/visual-design/index.html`, `docs/notes/ui-views.md`

### Issue 4: feat(ui): fold the sessions list into a bar of icons

**Repo**: tsukumogami/bunki

**Group**: folding-list

**Goal**: Add the frame and the new list in it: the title bar and the list in one colour, the list folding to a bar of six icons and laid over the conversation when there's no room, with the shape remembered, each session on one line with its state in a word, and a search by name.

**Acceptance Criteria**:
- [ ] `ui/src/frame.ts` is a pure function. Tests give its answer at every width where it changes, with the list at 240, 304 and 400: folded when the main area would be 399 wide, open at 400, and back when there's room unless the person folded it.
- [ ] Folding leaves only the bar and unfolding only the list. Both buttons have the same place on screen at 480, 712, 1024 and 1600 pixels wide, with the setup band showing, and while the list lies over the conversation. The title bar has neither. Focus goes from one to the other, and a double-click folds once.
- [ ] The bar has New, Waiting, Chat, Overview, Workspaces and Find, each with its word. At 480 and 1200 wide, pressing each shows its screen and leaves the list folded. Find's has the focus in Overview's search field, and typing there leaves the sessions whose names hold the text, in any letter case, with words for no match. The search covers every session on Overview, those waiting and those not running included. Clearing the field brings back the groups, the troubles and the scroll place. Overview's hover text says it shows the sessions. Chat is off with no conversation to return to.
- [ ] Waiting's badge shows step 3's count, plus sign included, and one press opens the full list with the list folded or not. After two replies in a session left for Overview, Chat's badge shows 2, and going back clears it. After a change of workspace Chat is off and has no badge until a conversation there is opened. `docs/window-list.md` says that this badge counts only replies the page saw, and starts again from none at a reload.
- [ ] With the list folded, a lost connection, a source that can't be read and a held message for a session no longer listed each put a mark on Overview's icon and are said on Overview. With none there's no mark. With the list open they're in its foot, outside the rows' scrolling area, and one arriving moves no row.
- [ ] Laid over the conversation, the list goes away on picking a session, picking a menu item, a press outside and Escape, and what the person chose for a wider window is unchanged. With a settled permission card under it, a double-click on the open session's row and a press outside on Allow answer nothing. A press sent 701 milliseconds after the list has gone does. The test of the press outside fails on the trial.
- [ ] The list's edge drags from 240 to 400 and stops there, and the arrow keys move it too.
- [ ] Quit and start again: for two workspaces with different settings, the fold the person chose and the list's width come back, together with step 2's size and place. A quit while folded for lack of room comes back open when there's room. A stored value that doesn't read gives the default. One with a field this version doesn't know still gives its fold and width, and the field is still there after the next write. With two windows on one workspace, writing in turn, neither loses another workspace's settings and the last write is what comes back.
- [ ] At 480 by 320 the conversation's text is at least 360 wide, the page doesn't scroll sideways, and every control on every screen can be reached, with the list folded and with it laid over.
- [ ] The title bar, the list and the bar have one background with no line between them, and the window's own buttons sit on the same colour in both modes. The main area is flat, with a line at the list's edge.
- [ ] In the title bar, Refresh and New window are icon buttons, each with its accessible name and hover text, and a small down arrow, hidden from screen readers, follows the workspace's name inside its button. A long name is cut before the arrow, and all three work as they do today, by pointer and by keyboard.
- [ ] The size check allows 12 pixels on the bar's words and badges alone, and a planted 12-pixel word elsewhere fails.
- [ ] The list laid over the conversation has a shadow. Shadows are tokens that `ui/scripts/css.mjs` reads, and a planted shadow outside the tokens fails the lint.
- [ ] A window with no workspace folds and drags like any other, and stores nothing.
- [ ] At 1200 by 800 with twenty sessions, ten questions waiting and one notice in the foot, at least fifteen rows are wholly in view, all 30 pixels high, each with its mark, its name and its state word. A long name ends in an ellipsis and never pushes the word out, at 240 wide too. The row's hover text and accessible description hold the full name, age, who started it and what it waits for, until step 5's card.
- [ ] With the pointer on a row, a question opening and another closing elsewhere changes no row's place or height.
- [ ] Tree, Flat, folding a branch, `+n` and a folded branch's stuck count work as today.
- [ ] "PORT" finds "import from file", children included, in one flat run, in the list's field and in Overview's. The two fields keep their own text. "zzz" shows words for no match. Clearing brings back the layout, the folded branches and the scroll place, and the count doesn't change while searching.
- [ ] A click or Enter within 700 milliseconds of a search result or row moving to the pointer or focus opens nothing.
- [ ] With the redraw count on and twenty sessions, a stop draws one row, and each letter typed after the first draws only the rows that come or go.
- [ ] Workspaces marks the workspace this window shows.
- [ ] `docs/window-list.md` has entries for folding and for finding a session by name, and those for choosing a workspace, several windows, moving and sizing, the rows' names and age, and what a session waits for are changed.
- [ ] With the redraw count on, folding and unfolding draws no conversation item, and a commit that changes one row draws neither the bar nor the title bar.

**Order of work**, each a commit with its tests:

1. `frame.ts`, which can be built beside step 3. `frameOf(width, choice, over)` is one table of widths, and its test goes through every width from 480 to 1600 for each list width and choice, and holds three rules: the main area is never under 400 while the list is open beside it, nothing the person folded comes back by itself, and the stored choice is never changed by a width. It stays one pure function that a pane can join as an argument. Reading and writing `bunki.frame` are two more plain functions there, tested with a value that doesn't read, one with an unknown field, a missing root, a 21st root, and storage that throws.
2. `Frame.tsx` with today's list inside, always open: title bar, left column, main area, the setup band moved to the top of the main area. It holds the window's width and the choice, and is the only part that calls `frameOf`. Nothing looks different yet but the setup band's place, so the page's tests pass before anything folds.
3. The panel's colours on the title bar and the list, with `titlebar.ts` in the same commit, the title bar's two icon buttons and the arrow beside the workspace's name, and `lint-css.mjs`'s and the size check's new allowances.
4. The menu, the bar and the fold, from the trial's `Menu.tsx` and `Icon.tsx`. One list of menu items, made once, draws both the list's menu and the bar, so an icon can't do anything its item doesn't. The fold and unfold buttons are one element that stays mounted in both shapes, which is what keeps its place and the focus. The list stays mounted while it's folded, so its open branches, search and scroll are kept. Chat's badge is new: a count the page keeps, by reading the mark of the conversation last open.
5. The list laid over, with the clear layer. The layer is a plain element between the list and the main area, taken away by a timer of 700 milliseconds after the list has gone. `Frame.tsx` holds the layers as a list, each with its place and its own end, so that step 5 can add more and none goes when the list folds. The trial's way of closing on a press anywhere outside doesn't come over. Test it with a card that has settled, on the first press, on the second and at 701.
6. The grip and its keys. A drag writes the width once, at its end.
7. The rows. `SessionRow.tsx` is given a session's id, its level and what a folded branch hides, and reads its own entry, so `TaskList.tsx` and `SessionTree.tsx` no longer pass a row function down and only draw ids. The name, word and wait mark come from step 3's `stateOf`. One line of 30 pixels, from the trial's styles, with the branch lines drawn by the style sheet. The rows' height test measures it in a headless browser at 240, 304 and 400 wide, since the page's tests lay nothing out.
8. The search, from the trial's `FindField.tsx`: one matching function in `find.ts` and one field, used by the list and by Overview. While there's text, the list draws one flat run in the rail's order. The folded branches and the scroll place are kept beside the text and put back when it's cleared.
9. The notices: the foot, and the mark on Overview's icon, from the one derived list. They leave the top of `TaskList.tsx` here.
10. `docs/window-list.md`, the design page and the pictures.

The trial's `ui/test/fold.test.tsx` is where the tests of commits 4, 5, 7 and 8 start.

**What to check first**: that nothing keeps its place by the page's own scrolling. `cardPlace.tsx` measures the area that scrolls round a card, so the main area stays the element that scrolls, with the same class.

**Dependencies**: Blocked by <<ISSUE:2>>, <<ISSUE:3>>

**Type**: code

**Files**: `ui/src/frame.ts`, `ui/src/Frame.tsx`, `ui/src/Menu.tsx`, `ui/src/Icon.tsx`, `ui/src/SessionRow.tsx`, `ui/src/SessionTree.tsx`, `ui/src/find.ts`, `ui/src/FindField.tsx`, `ui/src/Overview.tsx`, `ui/src/Chooser.tsx`, `ui/src/settle.tsx`, `ui/src/App.tsx`, `ui/src/TaskList.tsx`, `ui/src/Home.tsx`, `ui/src/SetupBand.tsx`, `ui/src/styles.css`, `ui/src/tokens.css`, `ui/scripts/css.mjs`, `ui/scripts/lint-css.mjs`, `ui/contrast.json`, `ui/test/answers.test.tsx`, `ui/test/tokens.test.ts`, `desktop/src/shared/titlebar.ts`, `desktop/test/installed.test.mjs`, `ui/test/frame.test.ts`, `ui/test/fold.test.tsx`, `ui/test/overlist.test.tsx`, `ui/test/rows.test.tsx`, `ui/test/find.test.tsx`, `ui/test/rail.test.tsx`, `ui/test/listrest.test.tsx`, `docs/window-list.md`, `docs/wireframes/visual-design/index.html`, `docs/notes/ui-views.md`

### Issue 5: feat(ui): show a session's card and move between sessions by key

**Repo**: tsukumogami/bunki

**Group**: rows-and-search

**Goal**: Show what a row leaves out on a card beside it, and let the person find and move between sessions from the keyboard.

**Acceptance Criteria**:
- [ ] After 500 milliseconds under the pointer, and at once on keyboard focus, a card shows the full name, state, age, who started it and what it waits for. It goes as soon as the pointer moves off the row or the focus leaves it, on a press of the pointer anywhere, on Enter or Space on its row, and on Escape, which leaves the focus on the row and the conversation open. Other keys leave it open.
- [ ] No press goes through the card. With a row's card opened by the keyboard over a settled permission card, and the pointer resting on Allow once under it, a click answers nothing and closes the card. A second click within 700 milliseconds answers nothing either, and at 701 one does. The same holds when the card went because the focus moved on. A press elsewhere closes the card and does what it's for. The test fails when the card is made to take no pointer events.
- [ ] Whenever the card goes, moves or gets smaller, every place it no longer covers takes presses for 700 milliseconds and does nothing with them. With the focus on a row, its card over a settled permission card and the pointer on Allow once under the card's top edge, a session added above the row moves the card down, and a click in the uncovered strip answers nothing; at 701 one does. The same holds for a card that gets shorter. The test fails when a layer is left only where the card goes.
- [ ] Moving down three rows within 700 milliseconds leaves three places, each with its own 700 milliseconds, and folding the list in that time takes none of them away.
- [ ] With no pointer events, a test goes to the search from the conversation, the message box and the folded list, finds a session by part of its name, opens it, opens the next one, folds a branch, and folds and unfolds the list, with a visible focus ring at each stop. The hover text of the field and the fold button names their keys.
- [ ] Escape closes one thing at a time: the list laid over the conversation, with a row's card if one is open; then an open card; then it clears a search; then it does what it does today. One press closes one thing however long it's held: a repeated Escape (`event.repeat`) is ignored, and a test that holds the key with the list laid over, a search typed and a card open finds only the list and that card gone and the search still there.
- [ ] The rows' hover text from step 4 is gone once the card shows the same facts, so the two never show together.
- [ ] The entries for the keyboard, the rows' names and age, and what a session waits for are changed in `docs/window-list.md`.

**Order of work**, each a commit with its tests:

1. `RowCard.tsx`: one card for the whole list, placed beside the row it's for. It's drawn outside the rows' scrolling area and is named by the row's `aria-describedby`. It takes the presses that land on it and does nothing with them. When it goes, moves or gets smaller, it hands the place it had to `Frame.tsx`, which puts one of step 4's clear layers there for 700 milliseconds, under the card and before the change is drawn. It's measured whenever `settle.tsx` measures.
2. The keys. One row is a Tab stop, and which one is the list's state, by session id. When that row goes, the next one takes its place. What today's Tab order reaches, a branch's fold button included, stays reachable by Left and Right.
3. Ctrl or Command with K and with B, listened for on the window in one place, and Escape's order, which is one function over what's open.
4. `docs/window-list.md`, the design page and the pictures.

**What to check first**: which keys the message box, the forms and the browser already use, `ui/src/MessageBox.tsx` and Ctrl+O among them, and that Command with B does nothing else in the app's menu on a Mac.

**Dependencies**: Blocked by <<ISSUE:4>>

**Type**: code

**Files**: `ui/src/RowCard.tsx`, `ui/src/Frame.tsx`, `ui/src/settle.tsx`, `ui/src/SessionRow.tsx`, `ui/src/SessionTree.tsx`, `ui/src/TaskList.tsx`, `ui/src/FindField.tsx`, `ui/src/Menu.tsx`, `ui/src/App.tsx`, `ui/src/styles.css`, `ui/contrast.json`, `ui/test/rowcard.test.tsx`, `ui/test/keys.test.tsx`, `ui/test/rail.test.tsx`, `ui/test/answers.test.tsx`, `docs/window-list.md`, `docs/wireframes/visual-design/index.html`, `docs/notes/ui-views.md`

### Gate: conversation-draws-from-the-store

**Before**: Issue 6

**Condition**: step 17 of the plan in bunki#300, "draw the open conversation from the store", is on `main` with its own checks passed.

### Issue 6: feat(ui): set the conversation on a raised sheet

**Repo**: tsukumogami/bunki

**Group**: raised-sheet

**Goal**: Put the conversation and every other screen on a raised sheet with rounded corners and a shadow, make the removal question's two answers unmistakable, and finish the look.

**Acceptance Criteria**:
- [ ] The conversation, Overview, Waiting, Workspaces and the new-session form each sit on one sheet with 12-pixel corners, an edge line and a shadow, and nothing else has the sheet's look. The line at the list's edge from step 4 is gone. Pictures in both modes show the sheet apart from the panel.
- [ ] The conversation's rows, the message box and the cards get the new colours and nothing else, and every pair on the sheet, the bubbles and the sunken fields is in `ui/contrast.json` in both modes.
- [ ] The removal question has "Keep it", outlined and with the focus when it opens, and "Remove session", filled in the danger colour, with "can't be undone" beside it. The question says what today's says is removed, kept and refused. Tab stays between the two, Escape keeps the session, and a double-click on Remove answers nothing.
- [ ] With the pointer or focus anywhere on the sheet, step 3's and step 4's guard tests still pass.
- [ ] Under `prefers-reduced-motion` nothing on the page moves by itself.
- [ ] The test from step 1 that lists every row and button covers every control on the finished page.
- [ ] The acceptance criteria of `docs/prds/PRD-window-rail.md` are gone through one by one on the finished window, and the pull request says where each is shown.
- [ ] The built window is compared with the accepted drawing by screenshot, in light and dark: the list, the bar of icons, a row's card, Overview, Waiting and the conversation's sheet, with made-up sessions. Whoever builds the step, an agent included, does this and fixes what differs. The pull request shows the pictures and names each difference that stays, with its reason.
- [ ] The entries for removing a session and following the system's dark mode are changed in `docs/window-list.md`.

The plan is done once these checks and those of the steps before have passed. No person's sign-off is among them.

Answering an ask in bunki isn't part of this step: whoever builds it, for bunki#186, puts it on the Waiting screen, keeps a half-typed answer in the ask's state in `App.tsx`, and clears it on a change of workspace.

**Dependencies**: Blocked by <<ISSUE:5>>

**Type**: code

**Files**: `ui/src/Frame.tsx`, `ui/src/Conversation.tsx`, `ui/src/styles.css`, `ui/src/tokens.css`, `ui/scripts/lint-css.mjs`, `ui/contrast.json`, `ui/test/remove.test.tsx`, `ui/test/removeclicks.test.tsx`, `ui/test/answers.test.tsx`, `ui/test/tokens.test.ts`, `docs/window-list.md`, `docs/wireframes/visual-design/index.html`, `docs/notes/ui-look.md`

## Dependency Graph

```mermaid
graph TD
    I1["#1: readable text, controls that answer"]
    I2["#2: the window's size and place"]
    G1{{"store step 16 on main"}}
    I3["#3: one count, the Waiting screen"]
    I4["#4: the folding list, its rows and search"]
    I5["#5: the card and the keys"]
    G2{{"store step 17 on main"}}
    I6["#6: the raised sheet"]

    I1 --> I3
    G1 --> I3
    I3 --> I4
    I2 --> I4
    I4 --> I5
    I5 --> I6
    G2 --> I6

    class I1,I2 ready
    class I3,I4,I5,I6 blocked
```

**Legend**: a ready step can start now. A blocked one waits on another step or a gate.

## Implementation Sequence

**Now, side by side**: 1 and 2. Both are built as drafts and merge once
bunki#286 is on `main`. They share only `docs/window-list.md`, and the second to
merge refreshes it again.

**Once the store's step 16 is on `main`**: 3, with step 4's `frame.ts` beside
it, then 4, then 5. Each starts from `main` after the one before it.

**Once the store's step 17 is on `main`**: 6, after 5.

The longest line is 1, 3, 4, 5, 6. The store's later steps change some of the
same page files, `App.tsx`, `TaskList.tsx`, `Home.tsx` and `styles.css` among
them. Before starting a step, read the open pull requests for ones that touch
its files, and settle the order with whoever has them. The store's step 20 makes
each part of the page redraw by itself. Steps 3 to 5 build their new parts that
way from the start, so whichever lands second has less to change.

| After | What a person sees |
|-------|--------------------|
| 1 and 2 | today's window with better type, controls that answer, and its size and place kept |
| 3 | today's rail with a count where the questions were |
| 4 | a list that folds to icons, with one line per session and a search |
| 5 | the same with a card beside a row and keys to move by, beside a flat main area |
| 6 | the finished window |
