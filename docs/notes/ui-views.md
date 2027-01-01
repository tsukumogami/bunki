# The page's views

Read this before changing the rail, the count and its Waiting screen, the guard for rows that move, Overview, the Workspaces screen, the conversation, the new-session form, a start's warnings, the question card, or how a card keeps its place and drops stray clicks. The rest about the card is in [core-permission-requests.md](core-permission-requests.md).

## The rail and what waits

The rail shows every listed session once: grouped by workspace, each under the session
that dispatched it, or in one flat run (`ui/src/SessionTree.tsx`). `arrange`
in `ui/src/lineage.ts` works out all of it from the list, the lineage answers
and the workspace names, which come from the workspaces document the
new-session form already reads. `needsBand` there is the one rule for what
waits on the person, so a new way of waiting is added there. (The code still
calls its answer the band, after the part of the rail that once drew it.) It takes the
arranged rail and each top session's needs, which `useNeeds` in
`ui/src/needsPoll.ts` reads from `GET /api/tasks/{id}/needs` once the rail
has settled, with two reads in flight, from one queue in turn: each
cycle adds every top session not already queued or in flight to
its end, so one a cycle didn't reach goes first in the next, and it's never
marked failed for that. A cycle lasts four times as long as its reads took,
at least 5 seconds (`NEEDS_CYCLE_MS`) and at most 7 (`NEEDS_CYCLE_MAX_MS`),
since each read runs koto over the whole session store: few trees are read
every 5 seconds, many less often (bunki#215). A busy answer is asked again
once in its cycle. A second one, a 202 (koto is still reading, bunki#358), or
no answer within the page's 4 seconds (bunki-core can wait for niwa's listing
before its own 3 seconds begin) leaves a session with no answer yet `reading`,
and marks a last good answer that came over 20 seconds ago (`NEEDS_OLD_MS`)
`held: "slow"`. With a few sessions a koto that takes 5 seconds answers more
often than that; with about nine or more, which share the two slots, the mark
can come and go. A failed or
`update_koto` read keeps the last good answer, marked `held`, and a partial one
is put together with the answer before it (see "An ask, closed and open"), so a
read's trouble takes no row away (bunki#178). bunki-core answers a needs request from the last task-list
read that gave a list while it's at most `RecentList` (10 s) old and no list
read failed and niwa answered no removal since, rather than
waiting for niwa each time;
while the connection is lost or a root's lineage hasn't answered, App keeps
the poller on the last settled rail's top sessions, so a tree keeps its last
answer. App works out `arrange` (in the rail's order, `railOrder`) and
`needsBand` once per draw and hands both, as a `Rail`, to the rail, the Waiting
screen and Overview, together with the count (`waitingOf`, below), so none
of them can disagree. While the connection is lost the band's state is `lost`,
never `read`, and `arrange` gives no working count: nothing shows a number, says
that nothing is waiting, or draws any card but those with an ask that was open
when it was lost, while the session list keeps its
rows and their ages. The count's name and the Waiting screen both
say "Can't be read: connection lost." (`COUNT_LOST`); Overview
has the lost line in place of its counts and never says "No sessions yet.". The ordinary
words come back with the next list read that answers.

A tree is a top session and everything drawn under it. Its items are its
harness waits (a Waiting on you session, never one niwa refused a message to),
then its needs, oldest first; a question wait whose `dialog_needs` names an
open need its own session raised in the same tree is merged into that need
and counts once. A koto identity in two trees' answers is drawn once, under
the tree that holds its listed raiser, else the first newest first.
The Waiting screen draws the items as cards (`WaitingCards`, below), and says
over them, by the top session's name, whose needs couldn't be read; a failed or
unread needs read never draws a card or takes one out. A wait item is an entry with its permission card or hand-off
notice, or, only where neither is there to say it, one sentence of what it waits on
("Asks you a question."), the one the row's card has too. A question wait beside a
question the same session recorded comes last and says "The session is stopped on a
question in its conversation.": its dialog named no question, so it may be the recorded
one or another. A wait whose kind isn't known says "on something" there. Once the
conversation is read, its notice says it instead, over the recorded question.
A need is drawn by `NeedItem` (`ui/src/NeedItem.tsx`): the ask itself (see "An ask,
closed and open"), and one button naming the raiser, its mark word when it's listed, and
its age when the card holds more than one. Its kind (Ask,
Action, Check or Review) and its stop mark ("Session is stopped on this",
"Session isn't stopped on this", or "Can't tell if the session is stopped on this") are
in the ask's hover text and the item's name, and in sight once the ask is open.
A card's name and its button select its session, and a
need its listed raiser, or the top session when the raiser isn't listed.

The count is one button over the list (`WaitingCount` in
`ui/src/WaitingScreen.tsx`) that opens the Waiting screen. It's there in every
state, 32 pixels high while the list is open, so no question that opens or closes
moves a row; folded, it's an icon on the bar. A window that has yet to choose a
workspace has none. `waitingOf` in
`ui/src/waitingCount.ts` works the count out from the band, and it's the number
of sessions, not of items: a wait counts its own session, and a question the
listed session that raised it, or its tree's top when that one isn't listed or
its row has another word (gone, or refused by niwa). `cardsOf` sorts the items
that way, for the number and the Waiting screen's cards alike. A top session
whose own row has such a word isn't counted either: its card shows, the number
takes a plus, and a sentence names it (`notCounted`). The counted ones are the
sessions whose rows read Waiting on you, which `rowWaits` sees to: a session at
work that has asked something reads it too. A session whose own wait is on a question that
counts for another session reads Will resume, and one whose wait is on a question
no answer holds reads Can't tell.

koto's wait names a question without saying whom it's for, so the words come from
the needs answers (`askedOf` in `ui/src/waits.ts`), and a question reads Waiting
on you only when one of them holds it as the person's. One it names under
`elsewhere` reads "Waiting on" and the session's name as the list has it, and Will
resume while the wait is armed, or "another session" when that session isn't
listed: koto's name for it isn't shown. One no answer holds, as when the two reads
came at different times, says "Can't tell whom it waits on". One under `settled`
waits on nobody, so it leads no line, and the conversation's list has it as "Question
(done)". Neither list is ever counted, drawn as a card or sent as a notification.
A partial answer that names a kept question in either takes it out of the
person's (`merged` in `ui/src/needsPoll.ts`); one it merely leaves out stays.
An item can name several questions, and keeps naming them all until each is closed.
Beside a wait koto lists every open question of the session's run that was raised with a
`need_kind`. Only those have choices, and they go to a person. So one the needs answer
has as the person's, with choices, that koto's list lacks is answered, and the words
come from the item's other questions (`withoutAnswered` in `ui/src/waits.ts`). The list
says nothing of a question put straight to another session or of one without choices, so neither is
left out for being missing from it. The count goes by the needs answer alone: such a
question stays counted at the session that raised it until that answer drops it.

What couldn't be read puts a plus after the number, "2+", or "0+" with nobody
found, and a sentence for each reason goes in the button's name and hover text,
on the Waiting screen and in Overview's counts line. First comes
the list: not read yet (`LIST_READING`), or with `problems` (`LIST_MAY_LACK`),
since a session that waits may be missing from it. In a window with a workspace,
a problem whose subject is another workspace's folder neither counts nor shows in
the list; one about niwa, bunki-core, a session or the window's own workspace
does both. `concerns` in `lineage.ts` is the one rule for the text and the count.
A page with no window workspace shows and counts them all, and a window that has
yet to choose one shows them all. Then come the trees by kind of trouble
(`troubleSentences`): failed, a koto too old, still being read, out of date, some
left out, and raised after the session was continued. Each names up to three
sessions and counts the rest. With everything read there's no plus, and with
nobody waiting then no number, never a 0. Only then does a screen say that
nothing waits. A window with a workspace says "Nothing in this workspace is
waiting on you on this computer." (`BAND_EMPTY_HERE`), since it doesn't list
another workspace's sessions, which may be waiting; a page with no window
workspace, which lists every session, says "Nothing on this computer is waiting
on you." (`BAND_EMPTY`). A window that has yet to choose a workspace, or whose
workspace niwa no longer lists, shows the Workspaces screen in place of both.

The Waiting screen alone shows the questions; Overview only names what a session
asks. App keeps the asks' states and the trees as drawn, so an opened ask is
still open on coming back to the screen. It draws the items by the session that
waits: `WaitingCards`
(`ui/src/WaitingCards.tsx`) gives each its own card with a gold top edge, so the
cards are as many as the number says, but for a session that isn't counted. A
card has the session's name, how long it has waited (its oldest question, or its
permission request; "4 min" from `waitedWords` in `ui/src/waits.ts`, whose full
words a screen reader hears), "under" and its top session's name when it has one and another card has the same name, its
workspace when the list holds several, then its items. A permission request is
answered in the card itself, with no card of its own inside, and so is a question
whose every option has a button (see "Answering an ask"). A card with anything
else ends in "Open the session". A question
names its raiser only when that isn't the card's session. The screen draws what
has been read so far while the rest is coming, says every reason for a plus over
the cards rather than in one, and keeps the order it had when it opened
(`useCardOrder` in `ui/src/cardOrder.ts`): a new card comes last, and a new item
last in its card.

That order is: the sessions with a permission request bunki holds, then those with a
question whose every answer has a key in the needs list, then the rest, and in each the
longest wait first across all top sessions, a wait that isn't known last. A card counts by
its best item. The keys are there with the question, so the order doesn't wait for
bunki-core's look at it. A look that says no afterwards, or buttons that come later, leave
the card where it is until the screen is opened again (`hasButtons`). Since when a request waits is only
in its session's conversation, read after the screen opened, so the cards with
one move once among themselves: when all of those are read, or `ORDER_WAIT_MS`, a
second, after the first cards came, with what's known then. A screen opened while
the first questions are still being read puts all its cards in order at that
point, and a connection lost before it starts the second again once it's back. A
later answer fills its card and moves nothing. Nor does anything move once the person has opened a question,
put the focus in a card or scrolled. The move is one like any other to the guards
below. `ui/test/cardorder.test.tsx` covers it.
`ui/test/waitingcount.test.tsx` covers the count and that every place agrees with
it, `ui/test/waitingscreen.test.tsx` the drawing.

### A press after something moved

`useSettle` (`ui/src/settle.tsx`), which App calls once, guards every button that
carries `settles("...")`: the rows, a branch's toggle, the entries, the workspaces' lines, the
agents' rows with All agents, both kinds of Copy, the Output tab's way back and its names of calls,
the message box's arrow, the buttons under a message that waits,
the three dots of a conversation's header, which can come where an entry of Overview was pressed, and
Show all and Show less of a text that's cut (`CutText.tsx`). Give a new
list's buttons that attribute and they're covered. A button that moved on the
screen, or arrived, takes no click, Enter or Space for 700 ms (`SETTLE_MS`), judged by
when the press began. It covers any such button, not just the one under the
pointer.

A row, a toggle, an entry of Overview, a workspace's line, an agent's row or All agents
(`AT_ONCE`) that arrives waits only where
another button stood until less than 700 ms before, or stood already and stays, since a
press there may be meant for that one. Only buttons count, no link or text field, but for
one case: a link takes no click by pointer where a button under a waiting message stood
until less than 700 ms before, since a double-click on "Withdraw" or "Decline and send"
would open a link in the message that moves there. A key opens it, and so does a click
where the person scrolled the button away. A button under the list
laid over a narrow window (`inert`) doesn't count, and a message's Copy doesn't either. Any other button
without `settles` is measured only while it's in view, which an `IntersectionObserver`
tells: with 1,000 rows as buttons that takes about a sixth of the
time. One with `settles` is measured wherever it stands, since something may move it in
under the pointer. Anywhere else it takes a
press at once: in the first list after
the window opens, and in one that's back after it couldn't be read. The other
button needs no `settles`. Any button that isn't in `AT_ONCE`, like the three dots, waits
wherever it arrives. The second click of
a double-click on a workspace's line opens no session. A list that was read while the person chose comes with
their pick, as their own doing, and there too the entry under the pointer waits.

A message's Copy is guarded too: the second click of a double-click on a session in
Overview would otherwise copy the message that came under it. There's one Copy for each
message, and measuring them all on every scroll costs more the longer the conversation,
so the guard finds the first one in view by halving and measures only those in view.
It does that once for the conversation and once for the pane's body (`.pane-body`), since
an open agent has messages of its own beside the conversation's. In each of the two it
holds as long as they stand one under the other in the page's order and none is in a
closed or hidden part, where it has no place. Messages in a third column that scrolls by
itself, or side by side in one, need a halving of their own in `places()`.

A Copy the person scrolls into view takes a press at once. Copy in the hand-off notice is
guarded wherever the notice stands: `HandOffNotice` gives it a name of its own when it's
given none.

The message box's arrow (`arrow:`, the session's id and a count) is guarded only as it arrives,
since a session's draft is in the box as soon as the session opens, and the second click
of a double-click would send it half written. When it moves, as with a window
that gets another size, it takes a press at once: a send that did nothing would be
worse. When the person's own click brings it, as in opening a session, it waits only
under the pointer or within 32 pixels of it (`BESIDE`), its own size: the second click can
be a little off, and the arrow can move under it before then. Every guarded button but a
row, a toggle and an entry has that margin, the buttons under a waiting message
too. So a session opened from the list takes a click on the arrow at once.
Only a pointer's press waits for the arrow, no key and no screen reader, and one that's dropped
leaves the draft and the focus as they were. "Earlier messages" has no guard: a stray
press only brings in earlier messages.

The count in the arrow's name goes up each time the page puts a text into the box
(`puts` in `MessageBox.tsx`), so the arrow counts as new then and waits 700 ms wherever the
pointer is. A press that began before is dropped too. It would send words the person hasn't
seen: a click on the arrow ends a letter that's being composed, and a text that waited for
the letter goes into the box between the press and its release. The same wait keeps the
second click of a double-click on the arrow from sending a text again that was refused in
between. Typing, emptying the box and sending don't change the count.

The three buttons under a waiting message ("Interrupt and send now", "Decline and send",
"Withdraw") wait whenever they appear or move. Their keys name what they do, the
message and the open card's request or question, so one that comes to mean something
else counts as new. When the message has become an ordinary one nothing that takes a
press stands where they were: its Copy comes with a guard of its own, a card moved by it
starts its own again, and `ui/test/misclick.test.tsx` clicks there to hold that. A link is
the exception, as everywhere: once a declined request's card is gone the messages move
down, and a link in one can come there.

A button that stays where it is and gets wider or taller over a place another one
left, or whose neighbour goes from over it, takes no press by pointer in that place
until 700 ms after the other one went. A row does that when its branch's arrow goes
with the last session under it. The rest of the button takes a press at once, and so
do Enter, Space and a screen reader's click, which press no place. One that only
gets wider where none stood takes a press at once.

A toggle
lies over its row's last 24 pixels, so one that comes to a row already there waits, as
it does once the first list's links are read. One that comes with its row doesn't. The names on the
Waiting screen's cards wait wherever they arrive.

The person's own scrolling and what their own press moved don't count, but for a
button that their click brought under the pointer, which a double-click would hit,
and for rows the browser scrolls back because the list got shorter. Esc, Command or
Control with K or B, and the keys that move the list's edge are such presses, and so
are emptying a text field, such as the search, and what goes sideways while the edge is
dragged. What a drag also moves up or down still waits, and so do rows that move because
the links between sessions arrive, even just after the person opened the list. A scrollbar's thumb sends no pointer move while it's
dragged, so the scrolls of what the pointer is held down on count as the
person's. A key typed in a text field isn't scrolling. The cards keep their own
guard, `CardPlace`, and this one leaves them alone. `ui/test/settle.test.tsx`
covers it.

### The tree

One line stands over the rows and stays while they scroll: the heading
"Sessions" and the Tree and Flat control (`TaskListHeader`). The rows, and any
notice about the list, are in `.rail-scroll` under it. A list of one workspace has no
line that names it, since the top bar does; with several, each has its line.
Every tree node with children has
a toggle that collapses and expands its whole subtree. It's the row's own last
24 pixels and as tall as the row. Under the pointer or with the focus its arrow takes the
place of the state's word, which goes out of sight (`opacity`) and stays for a screen
reader. At rest an open node's doesn't show, and a collapsed one's is a small arrow at the
row's edge with 4 pixels of air before it, which the name gives up. Where a finger can
press (`hover: none` or `any-pointer: coarse`) every arrow shows, large, in 24 pixels of
its own after the word. The keyboard and a screen reader reach
all of them. A press on the toggle folds, and one anywhere else on the row opens the
session, never both.

A collapsed row's name keeps room for six letters down to the narrowest list, 240 pixels.
What gives way first in a narrow list, one after the other: " on you", the state's whole
word, then "+N". The shape and the count of Stuck sessions stay. A row whose whole word is
hidden ends in a count, so it has 24 pixels after it for the large arrow. That begins under 288
pixels (`NARROW`), and where a finger can press, just under the usual 304 (`snug`), since
the arrow takes room there.

Nothing may lie over the arrow, or a part of it that's drawn doesn't fold:
of the 8 pixels beside the rows the first is for the selected row's line, which lies
outside the row, and the list's scrollbar has the other 7, there whether it scrolls or
not (`scrollbar-gutter`), its thumb always in sight while the list scrolls, and the list's edge (`.list-edge`) begins a pixel inside the
list's right side, with its line on the sheet's edge. The list hides what's over sideways, since Chrome lays
out a sideways bar for a moment as a branch opens, which `useSettle` takes for a
shorter list. A collapsed row shows
"+N" for the sessions hidden below it, a collapsed row that hides the
selected session is marked (`holds-selected`, a dashed edge, and its count's
title says so), and the collapsed set is kept while
the page runs, not stored. Siblings come newest first, the order `arrange`
takes as its `order` argument (`newestFirst`), so a sort key can replace it
without touching the tree; what waits stays newest first whatever the order. A
link counts only between two listed sessions of one workspace root, lists
nest at most 100 deep (`MAX_NESTING`), and deeper rows stay in the hundredth
list with their true `aria-level`. A generation steps in by 14px on `.task-children`
and 8px on its items; from the third nested list on only by the 8px, and from
the fifth not at all, so a deep name keeps its room. The test fails if another
rule adds to them. A child's row steps back out by its indents, so its fill runs the
list's whole width, and its words in again; the branch lines lie over the fill and
take no press. The
Tree or Flat choice is kept in the
window's `localStorage` under `bunki.rail.view` (`ui/src/railView.ts`); only
the exact value `flat` reads as Flat. `ui/test/rail.test.tsx` covers these.

### The card beside a row

A row has no title. `useRowCards` (`ui/src/RowCard.tsx`), which `TaskList` calls, opens a
card beside it with what it leaves out: 500 ms (`REST_MS`) after the pointer came to rest on it, a
finger never, and at once when it gets the focus from the keyboard. The card holds the
whole name, the state's shape and word, and the sentences of `rowSentences`
(`ui/src/rowSentences.ts`): what the session waits for or how long ago it stopped, what to do
about a Stuck one (after whom it waits on, uncut, when a question that isn't known to be the
person's leads its wait: `notForYou` in `ui/src/waits.ts`), why it takes no messages, who started it and when, its workspace in a
list of several, and what's under it. A fact the page doesn't have is left out, and the
time of a state only stands there where a recorded wait gives it. The row's button has the
same sentences as its `aria-description`, so a screen reader hears them once, and the card
is hidden from it. Their times come from `waitedWords` (`ui/src/waits.ts`): "4 min ago" in
the card, "4 minutes ago" in the description.

The card is drawn in the page's body, since the list would cut it off, and moves
nothing. `cardPlace` puts it 10 pixels right of the row and keeps it in the window, also
at 480 with the list laid over the page, where it lies over the rows' ends. It goes with
the pointer or the focus, on any press, on Escape, and with its row.

A press on the card does nothing, and one elsewhere closes it and still does what it's
for. For `SETTLE_MS` after the card goes, moves or gets smaller under the pointer, or is
pressed, the place it covered takes no press. A card that goes because the pointer left its
row leaves no wait, wherever the pointer lands: a fast mouse is in the card's place before
the card is gone, and means what lies there. That's a listener on the document and not a layer as Frame's, so that the rows
in that place still show the pointer. The keyboard's own clicks pass.
`ui/test/rowcard.test.tsx` covers all of this.

## An ask, closed and open

`OpenAsk` (`ui/src/OpenAsk.tsx`) draws one ask, on the Waiting
screen. It takes the ask's identity, the need, its state and what to do on an
answer, and reads no list, selection or timer.

Closed, it's koto's question, on the button that opens it, so nothing below
moves when the content arrives, and under it the options as buttons once bunki
can take an answer (see "Answering an ask"). The button's hover text, which is its description too,
says what the ask needs and the lines its caller gives (`hint`): on the Waiting screen its
kind and whether the session is stopped on it. The content's own question shows in the
open ask, as "Question in full", only when it differs.

Open, it says those lines first, in sight, since a finger has no hover text; the
hover text goes then. A content that isn't there says why: "Reading the details", "No
details came with this ask", "The details couldn't be read" or "bunki can't show the
details of this ask". It opens in every case. Then come what's needed, or the content's
label when it doesn't say, the background, the problem, the command with a Copy button, the
possible answers with their reasons, what waits on the answer, and
`/shirabe:pending` with a Copy button, which is what to type in the session
that asked. The line before it says that the ask can't be answered in bunki, but
only once that's known (`NOT_HERE_LEAD`). All of it is koto's text as bunki-core escaped and cut it, put in
as text, so Markdown, HTML and links show as characters. A command comes whole
or not at all (`command_withheld`), and Copy copies the string that's drawn.

What a person did to an ask, that it's open, shown whole or copied, is kept by
koto's identity in `useAskStates` (`ui/src/askStates.ts`), which App calls, so
it's there on coming back to the Waiting screen. In another
workspace every ask starts closed. An ask that
moves to another session's tree is drawn afresh there: it's still open and says
the same, but focus and scroll place may not follow. One whose top session
leaves the list goes with it.

An open ask doesn't go because a read failed. A partial read is put together
with the answer before it (`ui/src/needsPoll.ts`): an ask it leaves out stays
as that answer had it, marked `unchecked`, and a new one is added. An answer
held slow is marked the same; a failed read keeps the whole last answer. The
poller can't tell an open ask from a closed one, so while koto can't read a
tree whole, a closed ask settled elsewhere stays listed too. While the
connection to bunki-core is lost, the Waiting screen shows no card but those with an ask
that was open then, and only that ask, even once it's closed (`useShownTrees`). While the connection is lost its raiser reads Can't tell and it
has no stop mark, nor the notice of the question it was merged with. An open ask the
last read didn't check says "bunki couldn't check this ask again. This is what
it said last." Only a whole read without it takes it away. An answer marked
`family_unread`, from a koto too old to list the whole family, counts as whole
here: such a koto never gives a better one, so a settled ask would otherwise
never leave. The poller also keeps a content once read while a later answer
says it's still being read or couldn't be, as just after bunki-core restarted.

Its buttons are behind the permission card's guard (`CardPlace` with
`everyButton`): for 700 ms after any of them appears or moves, a press does
nothing. No room is left above an ask, since that would move the rest of the
list. `ui/test/openask.test.tsx` covers this, but for an ask that moves to
another tree or whose top session leaves.

## Answering an ask

`AskAnswer` (`ui/src/AskAnswer.tsx`) is the place under a question where it's
answered. An option has a button when it has a `key` in the needs answer and
bunki-core said yes to a look (`GET .../answer`). An option with `own_words`, or
with no key beside others that have one, gets a sentence instead: that answer is
given in the session that asked.

The first press picks an option and sends nothing. The place then asks whether to send that
answer, with the option's own reason, whole, and the rule it sets for later, where it has
them, and "Send the answer" sends it once. One question at a time asks that: choosing on
another closes the first. If the question goes or reads otherwise meanwhile, that answer isn't
sent and the place says why. Details that were still being read then may arrive.
While bunki-core offers no key for the answer, the place says that it can't be sent just now.
Nothing takes an answer back, so that's the one question the page asks. Then the place says what came of it,
and keeps saying it until the person puts it away or answers again. Leaving the screen drops
two things: an answer that wasn't sent yet, and the plain word that one was recorded. "Try
again" is there only when bunki-core says a second try may help (`try_again`), the question
is still listed and it reads as it did when the person picked the answer (`asked`), with no
details that came since. It's a new press: the page never sends an answer again by itself, and the
sentence over it names the answer it sends.

Of an answer that bunki-core can't tell was recorded, there's nothing to press until the
question has been read again (`reread` in `ui/src/answering.ts`). Still open, its options come
back under what was said, with Dismiss. Picking one and not sending it, by Cancel, by choosing
on another question or by leaving the screen, brings back what was said of the first answer,
since that one may be recorded. So does putting away the word on a second answer that was turned
down or not recorded (`before`). When bunki-core can't tell of the second one either, the place
names both, and Dismiss goes back to the first. Gone from the list, the place says so and points to the
session. A partial answer that names it under `settled` or `elsewhere` says it's gone too
(`standing`), and neither list ever makes the page say that it's answered: a withdrawn
question is settled as well. One that comes back to the list is read again. The list's own
reads can't serve for that, since one that finds nothing new changes nothing. Each read goes
through the session that lists the question at that moment, and the reading ends as gone only
once the screen's list lacks the question too (`listed`): it may be back before the list
noticed, or listed by another session.

What came of a press is kept in the window's memory alone: after a reload a command to
run is gone. It's kept by workspace (`useAskStates`). In another workspace nothing of it shows,
and back in the first one its answers are there: those on their way, those that ended meanwhile,
and those that weren't put away. Until that workspace's questions have been read, nothing says
that one of them left the list (`listTells`), and a partial read says so only of one it names.

`ui/src/answerPress.ts` has both requests and `ui/src/answerWords.ts` a sentence
for each result and reason. Five rules hold there:

- The page says a question is answered only from what bunki-core said of a
  press, never because the question left the list.
- "Nothing was sent" and "wasn't recorded" are said only on bunki-core's own word,
  or on a status it gives before it runs koto. A wait of `PRESS_TIMEOUT_MS`, a lost
  connection, a 500 or a reply that can't be read is "bunki can't tell".
- A reason the page has no words for reads as not recorded, with what the person can do
  next, and its code is never shown. A result it doesn't know is "bunki can't tell".
- "Choose another answer" stands beside "Try again" or after an answer that was never sent.
  A refusal that names what's wrong has Dismiss alone, since another answer wouldn't help,
  and one that doesn't has "Choose an answer": the same one may do.
- A machine or a command that isn't in the reply may be one that koto gave and bunki-core
  left out. No sentence says that koto gave none. In place of a command stands the one
  koto usually gives, built from the question's identity, and said to be the usual one.

`useAnswering` (`ui/src/answering.ts`), which App calls, looks at each question once for as
long as the window shows its workspace, from the first time the Waiting screen draws it, and
at two at a time, as bunki-core does; more would only take up the browser's connections. A
look that got no word isn't a no: the question then has no buttons, and nothing says that it
can't be answered here. Nor does it while the question's details are still read, when no option
has its key yet. The look is made again by itself while the person stays on the screen: after
`LOOK_AGAIN_MS`, then after twice as long each time up to `LOOK_AGAIN_MOST_MS`, so a koto
that's already slow isn't given more to do, and never while the question has another look under
way. It stops when the question leaves the list, the page goes or the connection is lost.
When the person comes back to the screen, or a lost connection does, it's made at once and the
pauses start anew. `ui/test/answeragain.test.tsx` has this.

App calls `useAnswering` so that an answer sent before the person goes to another screen still
has its result there when they come back. The looks aren't kept by workspace, so back in the
first one its questions are looked at again.

One question at a time takes one answer, but nothing limits how many questions have an answer
on its way at once.

A card whose every question has all its buttons doesn't end with "Open the session". Once it
does, for what came of an answer, and holds that question alone, the button stands in the row
of "Dismiss" or "Try again" (`resultRow` in `ui/src/AskAnswer.tsx`). One does
whose question stands for the session's own stop as well (`item.wait`): the session may have a
dialog of its own open, which only the conversation shows.

A question that a press settled is taken out of the band at once
(`withoutAnswered` in `ui/src/lineage.ts`), so the count and the rows agree with
the card though koto's list may hold it for some seconds more. That lasts until every
tree was read and none holds the question (`offList`); a tree whose reads only fail isn't
waited for. koto can open a question again, for example when the session that holds its
answer is removed, and one listed after that waits and counts like any other. One that
opens again before a read has lacked it can't be told from the old state, and stays out.
A result that wasn't put away still stands on its card, and the options come back with
Dismiss. The Waiting screen
still draws it, marked `gone`, until its result is put away (`withPressed` in
`ui/src/askStates.ts`), and so does one that leaves the list while its answer is on
its way. A card that holds nothing else has a plain top edge in place of the gold one, and
its heading is the session's name alone, whatever came of the answer: a "Can't tell" over
"You answered ..." would read as if bunki couldn't tell whether the answer arrived. A card that
shows what came of an answer while something in it still waits keeps the mark and the word
Waiting on you, and leaves out any other state, as while the connection is lost.
An answer that was picked and withdrawn before it was sent counts too, by the same rule that
gives the card its sentence (`withdrawn` in `ui/src/AskAnswer.tsx`).
`ui/test/answeredcard.test.tsx` covers that.

koto has a recorded answer, but a session that ended its turn may not hear of it, and nothing
in bunki tells it. So the card says to write to the session if it has stopped (`WRITE_TO_IT` in
`ui/src/answerWords.ts`), and ends as the row of a Stuck session does. `WaitingCards` decides
where: only under an answer that was recorded, on the asking session's own card, once nothing else
is open there, and while the session is listed, takes messages, and is Stuck or in a state nobody can
tell (`mayHaveStopped`), as in the first moments after its turn ended. A session that works or
resumes by itself needs no message, and one that replied or isn't running may be done. Under a
parent's card there's no session to write to: the one that asked is gone, takes no messages or isn't
listed. "This question was already answered" and "Another answer stands" go without it, since nobody
knows whether the session heard of that answer. The sentence follows the state the session has now,
and nothing is remembered: a session that works and stops again has it again. That state comes from
the list (`sessions`), not from the card's item, which keeps its session as it was when koto's list
last had the question.
`ui/test/writetoit.test.tsx` covers that.

A press takes its own button away. Picking an option puts the focus on Cancel, so an Enter
that's still down sends nothing, and Cancel or Escape puts it back on that option. It also
scrolls the screen as far as it takes to show the whole confirmation with Cancel's outline, or its
start when it's taller than the screen (`bringIntoView`), since one that opens below the
edge looks as if the press did nothing. It jumps, with no glide, and nothing that comes later
scrolls. The guard counts the scroll as a move, for the other cards' buttons too.
`ui/test/answerscroll.test.tsx` covers that. After any
other press the place takes the focus itself; when it goes too, the question does, or the main
area once the card has gone. A confirmation that's withdrawn, because the question changed, left
the list or lost its key, leaves the focus on the place too. All its buttons are behind the
ask's guard, so a double-click on an option doesn't send it. While the connection is lost
they're disabled, but for Cancel and Dismiss. `ui/test/answerask.test.tsx` covers this section,
with a `focus()` of its own, since the fake DOM's does nothing.

## The fold

`ui/src/Frame.tsx` lays out the window and App fills it: the top bar, the left
side, the setup band over the main area, and the main area. The left side is one
of three shapes, and `frameOf` in `ui/src/frameShape.ts` alone says which, from the
window's width, what the person chose and whether they asked to see the list:

- The list, beside the main area, 304 pixels wide until its edge is moved, and
  240 to 400 after that. Under 304 it's marked `snug` and under 288 (`NARROW`)
  `narrow`, for what a collapsed row gives up (see "The tree"); a screen reader still hears
  it all.
- The bar, 80 pixels wide, with an icon and a word for each place. It's there when
  the person folded the list, and when the main area would get less than 400 pixels
  beside the list. Nothing is written in the second case, so a wider window has the
  list again. The app's smallest window, 720 pixels wide, has room for a list of up to
  312, so there it folds by itself only when it has been made wider, or zoomed in.
- The list laid over the main area, from the fold button in a window with no room
  for it. A pick, the fold button, Escape, a press beside it or on the title bar, and
  anything that changes the view under it put it away. The title bar moves the window
  and hears no press on its empty part, so it's `no-drag` as long as the list is there.

The panel under the title bar and the left side, and the sheet the main area is, are
in `ui-look.md`. The setup band stands on the panel, above the sheet.

The list and the bar are never there together. The list stays mounted while it's
folded, under the `hidden` attribute, so its open branches and its scroll are kept.
The fold button is one element at one place in all three shapes. Focus the change
took away goes to the main area after a pick and to the fold button otherwise.

After the person's own act the first press works at once, on the left side and in the
main area. Only the spot they pressed waits, so the second click of a double-click
hits nothing the first has uncovered. The laid-over list has a clear layer beside it
(`.veil`), which takes the press that puts the list away. After that press, or one that
picks something in the list, a square of the layer stays where they pressed (`SPOT`)
for `SETTLE_MS`. After a key none does, nor after a press on the title bar or the fold
button while they stay where they were: a second press on the fold button undoes the first.
Zoomed in on a low window the page itself scrolls under the list, and folding the list ends
that, so the button jumps down and the wordmark comes under the pointer. Then the square stays.

A change that comes by itself, as with the window's width or a notification, may come
under a hand already on its way. Then the whole layer stays for `SETTLE_MS`, and the left
side takes no pointer press for as long, the fold button included. The main area and the setup band are `inert` while
the list covers them.

The menu's rows and the bar's icons draw one array of `MenuItem` (`ui/src/Menu.tsx`),
so an icon does what its row does. The count of who waits is one of them
(`waitingItem` in `ui/src/WaitingScreen.tsx`): it draws its own row in the list, stays
above the list's scrolling part, and gives the bar the same number and name. Chat goes
back to the conversation last open and
counts the replies its session has given since the person left it (`ui/src/chat.ts`):
the turns that ended while this page looked, so a reload starts from none, and a
session that stops to ask has given none. Find, the bar's last, is `barOnly`: the open
list has its own field in its place.

A main area of another width wraps its text anew. A conversation keeps its own
reading place then (`useReadingPlace`), whatever changed the width: the list folded,
unfolded or dragged, or the window resized. Frame only sets the widths. A list laid
over the main area changes no width. The place on Overview and the Waiting screen
isn't kept.

The choice is in the window's `localStorage` under `bunki.frame`, by workspace, for
the 20 used last (`readFrame` and `writeFrame`). A drag writes once, at its end. The
page's policy allows no style attribute, so Frame sets the widths through the
elements' style objects before the browser draws. `ui/test/frameShape.test.ts`,
`fold.test.tsx`, `overlist.test.tsx` and `chat.test.ts` cover all of this.

Two keys work from anywhere in the window, with Control, or with Command on a Mac
(`ui/src/keys.ts`; Frame hears them). K puts the focus in the search field and opens the
list first if it's folded; B is the fold button. On a Mac, Control with either works too,
but in a text field it's the system's own editing key and is left alone. The browser's
meaning is stopped only where the page's applies, so K does nothing here while a window has
no field. In a prompt with `aria-modal`, which has to be answered first, neither does. The field and the fold button name their key in their hover text (`keyName`).

One press of Escape closes one thing, in this order: the card beside a row, the menu
under the workspace's name, the list laid over the main area, the header's menu, the question
before a removal or an answer's confirmation, what's typed in the search, then what the view does with it. Frame, the
question and the confirmation leave an Escape to the workspace's menu while it's open
(`menuOpen`, `MenuOpen`), the question also while the session is being removed. A pane in the conversation's place goes right after
the list, unless the focus is in a field that holds something. While the list or a pane
covers the question it takes no Escape, unless the session is being removed. Each
listener that used the press calls `preventDefault`, and the next one leaves a press with
`defaultPrevented` alone. One that's held down does nothing more. The listeners are all on
the document. Those of the card, the list, the menu and the question listen on the way
down (`capture`), so they're asked before the search fields' and the view's, whenever they
were added. Within each kind they're asked in the order they were added. The list's field comes only once
the window has a workspace, and Overview's with Overview, so App adds its own anew when either
may have come, after the field's.

How a test compares two elements is in [ui-tests.md](ui-tests.md).

## The search by name

`nameHolds` in `ui/src/find.ts` is the one place that says whether a name holds what
was typed. `FindField` (`ui/src/FindField.tsx`) is only the field and keeps nothing. There are
two, above the list and on Overview, and both find with `foundIn`, so the same text finds
the same sessions in the same order. `useFind`, called by App, holds the text
and the list's place. Frame draws the field between the menu and the part that scrolls,
and hides it with the list.

While something is sought, `TaskList` draws the sessions that have it with `FlatList`
and the usual rows, whatever the stored view, and leaves the view and the folded
branches alone. So there's nothing to put back but the scroll. `useFind` reads that
before the found rows are drawn, since a browser moves a list that got shorter at once.
Its `list` goes on the element that scrolls, `.rail-scroll` in `TaskList`. When Tree or Flat
turns the list into the other layout during a search, that one stands at its top once the
field is empty, since the place that was kept is the first one's.

Escape empties the field from anywhere but another text field, and stops there. When the
focus was in the list it goes to the field, since the row may be drawn anew. Frame hears
the key first, so a list laid over the page goes away and the text stays.

The found rows are under the guard in `ui/src/settle.tsx` as any row is: typing moves
them, and typing isn't the person's own scrolling, a space included. An
Escape that empties the field is the person's own press, so the rows it brings back open at
once. A window with no workspace has no field. `ui/test/find.test.ts`
and `findfield.test.tsx` cover this.

Overview's field shows only while the list is folded, which `Folded` (`ui/src/folded.ts`,
given by Frame) tells it, so one field at most isn't hidden. `FindField` leaves Escape alone while
it's hidden, or one press would empty both. App's own Escape leaves a hidden text on Overview
alone too. When the list comes while the focus is in Overview's field, Frame gives it to the
fold button. It does the same for anything in the main area that a list is laid over, a
half-written message included, and the fold button keeps the focus once the list is put away. Control or Command with K goes to the list's
field alone (`byKey`). Overview's text is App's (`sought`), apart from the list's, and `go`
empties it: with a session opened, another screen or workspace, and Overview's own icon. Find in the bar does the
same, then puts the focus in the field. While something is sought there, what's found takes the
headings' place as entries whose second line is the state's word alone. They're under the
guard as Overview's other entries are. `ui/test/overviewfind.test.tsx` covers this.

## The window and the new-session form

The window is a top bar over two regions, the rail and the main area, which
takes the width the rail leaves, but for 8 pixels. A conversation's pane is a
third region: beside the conversation it reaches the window's edge, without those
8 pixels, and the main area has what the list and the pane leave. Folded it isn't in
the markup. The window itself never
scrolls: each region scrolls on its own, but for the main area while a
conversation shows, whose own column scrolls then, or on a low window the whole
conversation. Each is positioned (`.rail-scroll` and `.column` in
`ui/src/styles.css`), so a box drawn out of the flow in it, such as the
rail's hidden mark words, stays inside it. A box laid out against the window
instead makes the window as tall as the region's content, and a scroll that
reaches the region's end runs on until the window is empty.
`ui/test/scrollend.test.tsx` checks every region holds what it draws: the
rail in both views, the Waiting screen, Overview, and a conversation with
what its session ran hidden and shown. The top bar also has
the window's workspace, a button that opens the menu under it (below). It has no
button that reads again: a read that failed is made again by itself. While the window
chooses its workspace the main area
shows the Workspaces screen instead of Overview or a conversation. The main area
otherwise shows
one of five views: Overview (`ui/src/Overview.tsx`) when no session is
selected and no other view was asked for, the Waiting screen, the Workspaces screen (below), a session's conversation, or the
form (`ui/src/NewTask.tsx`), opened by the list's "New session" button, or by
Overview's while the workspace has no session. A start niwa answers hides the form at once, as it always has,
and shows the new session (or Overview, when the answer names none)
with the form's "Started. The session shows in the list in a moment." over
it (`startedNotice` in `App.tsx`), until a read of that session holds more
items than the first read after the start, or the person goes elsewhere;
with no session named it stays until the person moves, and a start in
another workspace shows in that workspace's window only, with the same notice.
When the person has left the form for a session or Overview before the
answer comes (`movedOn` in `App.tsx`), the page keeps that view and the new
session is only listed; a start that names no session still shows its notice
there. A start handed over from another window always opens its session.

## The Workspaces screen, and a window that changes its workspace

`ui/src/Chooser.tsx` draws the screen in both kinds of window. App opens it with
`openWorkspaces`, which also reads the workspaces again unless a read is out. A window that has no workspace, or whose
workspace is gone, shows it by itself (`choosing`), with "Which workspace should this window show?"
or the sentence that says it's gone. The list's menu has Workspaces there too, and a press
on it while the screen shows reads them at once. A read that fails before the page has had any is said on the screen
(`notRead`); one that fails later leaves the last lines. Make a workspace isn't drawn while the page
has no list and one is being read: the lines come where it would stand, so each would drop a press
for 700 ms (`settle.tsx`). After a failed read, that press takes it away again until its read ends.

`ui/src/WorkspaceMenu.tsx` is the workspace's name in the title bar and the menu under it: the
workspaces, a line, and the ways after it, New window (only where the page can open one) and All
workspaces, which opens the screen. A further way is one more line in `ways`. How it opens, closes and
is moved in is `ui/src/openMenu.ts`, which the menu in a conversation's header uses too. Its
entries wait the 700 ms wherever a new list puts them, as `settle.tsx` does for every key but those it
names. In a menu the person has just opened they take a press at once: `settle.tsx` lets a click's own
changes through, so the arrow keys open the menu with a click on its button, and by themselves where a
button that just came, as the three dots do, takes none yet. Only the header's menu closes when a list
or a pane covers the main area (`outOfReach`). The own workspace's entry only closes the menu. The bar
lies over the page while the menu is open (`.topbar:has(.workspace-menu)`), and can't be dragged then,
since a drag region takes the press that would close the menu.

`ui/src/workspaceReads.ts` has the workspaces read again 5 seconds after each read has ended, while
the menu, the screen or the new-session form shows, and on any screen while the last read brought no
list or one without the window's own workspace (`amiss` in App.tsx). Each read runs
`niwa workspace list` once. The reads go on in a window without the focus. They rest while the page is
hidden, and from `IDLE_MS` (`presence.ts`) after the last input or focus. The next one, or the page
coming back into sight, reads at once. The desktop app's windows aren't throttled in the background,
so a minimized one counts as in sight, and it's the five minutes that end its reads. At all other
times the workspaces are read once as the window gets the focus or comes back into sight, if the last
read is 5 seconds old, and on no timer: a window with nothing wrong has no niwa process started for it.
So a workspace renamed while its window keeps the focus has its old name there until the next of these
reads. One more comes when the window's last session leaves the list (`useReadOnceEmptied`), since the
session list doesn't say that niwa no longer lists the workspace: once per change, not for an empty
list with a problem, and in a hidden page only once it's in sight. A window whose workspace had no
sessions hears of it with the next of the other reads. And one comes when a workspace that niwa couldn't
read, and so left out, can be read again (`askWorkspaces` in `ui/src/unread.ts`), in a hidden page also
only once it's in sight. After a failure the timer makes it again, not each session list.
A read that nobody asked for and that finds niwa not ready leaves an open form as it is
(`keepsForm` in NewTask.tsx). These reads say nothing by themselves: an answer equal to the last
changes nothing on the page, and one that misses no workspace the last one had doesn't ask for a new
session list (`hear` in `ui/src/unread.ts`), or "niwa no longer lists the workspace" would go and come
back with each of them.

New window leaves this window's workspace in the page's storage (`OPENER_KEY` in
`ui/src/windowWorkspace.ts`). A window that opens without a workspace takes it out as its page loads,
and marks that workspace's line until it has one of its own. It counts for 20 seconds.

`choose` in App.tsx changes the workspace without loading the page again, so what a session or a
start left behind outlives it. An answer that comes late must look at what the window shows by
then, not at what it showed when it asked:

- Drafts, sends on their way and held messages are kept by session, so nothing is sent, lost or
  moved. A send refused meanwhile is told only once its session is opened again.
- The new-session form keeps a set of entries for each workspace (`AllEntered` in `NewTask.tsx`),
  as long as the page lives. What's written before the window has a workspace goes with it to the
  first one. A start's answer goes to the set it was sent from, and opens its session only if the
  window still shows that workspace (`rootNow`, `startedSession`). A workspace that's made, or a
  record dismissed, is chosen in the set the button was pressed in.
- What a start that named no session warned of shows in the workspace it was sent from, or, sent
  before the window had one, in its first.
- A list asked for before the change isn't shown, and a lost connection leaves the last list, cut
  to the workspace the window shows.
- A notification's click for a session of another workspace asks for that workspace's window
  (`selectNotified`). The session itself isn't opened there.
- The open conversation, Chat and both search texts end with the change. The fold and the list's
  width are each workspace's own.

`ui/test/workspaces.test.tsx` covers all of it. Where the window goes on the screen is main's
([desktop-windows.md](desktop-windows.md)).

## A workspace niwa can't read

niwa's session list gives a workspace it couldn't read one of three states, and
bunki-core puts a problem naming the workspace in the task list for each. None
of its sessions are listed then. A window on that workspace shows:

| niwa's state | The line in the list |
|--------------|----------------------|
| `root-unreadable` | "niwa can't open this workspace's folder, so its sessions aren't listed. They're still there." |
| `mid-refresh` | "niwa's refresh of this workspace stopped partway, so its sessions aren't listed. They're still there." |
| `sessions-unreadable` | "this workspace's sessions are unreadable: niwa couldn't read its session records" |

The line has `role="status"`. With each, the count takes a plus and the sentence
is that some sessions may be missing, never that nothing waits. A window on another
workspace says nothing of it.

`GET /api/workspaces` leaves out a workspace in the first two states just as it
leaves out one that's gone, so that answer alone can't say which. `ui/src/unread.ts`
puts it together with the task list, which can. The two answers come in either
order, so a window calls its workspace gone, and shows the Workspaces screen, only once a
task list asked for after the workspaces arrived came from niwa and has no
problem naming it. When the workspaces lack the window's, or there are none, the
page asks for that list at once rather than at its next refresh. When a problem
ends for a workspace the answer lacks, the page reads the workspaces again, so
an open window comes right without a restart. A task list niwa didn't give (a
problem about niwa or bunki-core) neither calls a workspace gone nor ends a
problem. A list can join a listing already under way, so a workspace that drops
out during that listing can be called gone until the next one.

With no workspace niwa can read, the Workspaces screen and the form say "niwa lists no
workspace it can read right now." (`UNREAD_WORKSPACES`) rather than that there
are none, and that they're reading until a list has told which. They say the
first too once a list asked for since has failed.

The form asks what the session should do and for a name, and has Start under them. The workspace,
Run as and Make a workspace are in the closed part under Start, More options (`MoreOptions`). The
line under the title (`whereLine`) says where the session starts, with the folder when two
workspaces share a name, and how it runs when that isn't a plain request, so a choice in the closed
part is never out of sight. The part opens by itself when a choice in it is needed
(`choiceNeeded`): no workspace is chosen, or the chosen one takes no start. It opens too as the person comes from the
Workspaces screen's Make a workspace (`toMake`), which leads to the button in it: that button is
brought into view, and for a moment the form drops a second click meant for the screen. It closes
as a session starts and as the person leaves the form; nothing else closes it by itself. It's the page's state (`more` in `Entered`), so
a read leaves it as the person did.

What stops a start stands above Start, outside the closed part, and Start is off then. With only the
text missing Start is on: a press, or Enter in the name's field, sends nothing, puts the focus in
the box and says "Write what the session should do first." beside Start (`unwritten`). The line
stands beside the button, so neither Start nor a field moves as it comes and goes. It has no role of
its own: the box is described by it, and it's in the page before the focus comes, so a screen reader
says it once.

The open form never changes its workspace by itself (`presetFor` in
`NewTask.tsx`). When the window's workspace reads again it's chosen the next
time the form opens, unless the person has picked or made one. A picked
workspace that a read leaves out stays chosen, marked "not in niwa's list now".
While it's out of the list Start can't be pressed and the form says why
(`cannotStart`): the session list's own words when niwa can't read it, else that
it isn't in niwa's list now. One that's listed though niwa can't read its session
records takes a start, as bunki-core does. While the chosen workspace is missing
or has a problem, opening the form reads the workspaces again; while it's open
they're read every few seconds anyway (`workspaceReads.ts`). Such a read that
fails, or that finds niwa couldn't list its workspaces, leaves the form as it is,
and another is made. One that brings a failing setup item takes the form's place
with Overview and the band, as bunki-core refuses starts then. An answer older
than one already taken is dropped (`readWorkspaces`). The Run as choice is the person's too: a read never changes
it, though the form shows, and sends, Plain request in a workspace that doesn't
offer it.

A session open when its workspace drops out keeps its conversation and its
draft. Its conversation read gets a 503 then, and the window doesn't add "bunki
isn't responding.", since the list already says what's wrong. A page with no
window workspace can't tell whose session the read failed for, so it says both.
A removed session's conversation stays "no longer listed" while only another
workspace can't be read. `ui/test/unread.test.tsx` covers the three states in
the window, the order of the answers, the Workspaces screen and the form.

## Warnings shown over a new session

What niwa warned of on standard error as it started the session shows there
too, above the conversation, until the person presses Dismiss
(`StartWarningsView` in `ui/src/NewTask.tsx`). The start's answer carries it as
`warnings` and `warnings_left_out`, each left out when empty, and
`warnings_cut_short`, set when bunki stopped waiting for the rest of niwa's
output ([core-sessions.md](core-sessions.md#a-run-whose-output-is-cut-short)).
The notice then ends with "This session started. bunki stopped waiting for the
rest of niwa's output, so some of its warnings may be missing." (`CUT_SHORT`),
and shows for that alone when no warning arrived, without the line that says
niwa printed warnings. The filter in
`core/internal/niwarun/dispatch.go` (`warningLines`) reads every line as it
comes, so niwa never waits on a full pipe, and keeps the first 20 that start
with `niwa dispatch: warning:` or `niwa: warning:`, each cut at 1,000 bytes;
`shown.Show` then escapes them. That's a match on the prefix with two
exclusions, a line holding `://` and one about an on-reap command, not a list
of known warnings, so a line shown can carry another program's error text. The
two exclusions and any other line with `warning:` at its start or after one
`name: ` are only counted, since an address, that command's output and git's
messages can hold a credential. So is a warning with a terminal escape, such as
a colour code, in it, and, once, a shown warning that goes on past its first
line. The line after a shown warning is taken for the rest of it unless it's
blank or starts with `niwa`, so an ordinary line there is counted too. What's
counted is kept nowhere, and the notice says how many were left out. Any other
line is dropped, a warning niwa words without `warning:` included, and so are
the warnings of a start that was refused or whose answer can't be read, which
has no session to show them by. When the output was cut short, a last line with
no newline is dropped too, since it may be half read.
The browser keeps the warnings of the last 20 starts under
`bunki.start.warnings` in `localStorage` (`keepWarnings` in `ui/src/api.ts`),
by session, so they survive a reload; a start that names no session shows its
warnings over Overview, in that load only, until the next such start.

Over a conversation the notice is one text, cut to three lines, with "Show all" beside
Dismiss when that cuts it (`Cut` in `MessageBox.tsx`, which is `useCutText`). "Show all" puts
all of it into the conversation, in `.conversation-texts`, with the view and the focus, and the
notice keeps its first sentence meanwhile. `Conversation` draws the notice there (`over`), so
that it can reach that place and turns `inert` under the question before a removal. Over
Overview, which has no such place and scrolls itself, every line shows.

## Overview

Overview (`ui/src/Overview.tsx`) is the screen a window opens on. It has every
session of the workspace once, a child too, under a heading for its state, and
only opens them: it shows no question, card or answer. It takes the sessions,
their waits and the count from the same `Rail` as the list and the Waiting
screen. `groupsOf` (`ui/src/groups.ts`) goes by the word the session's row
reads, so an entry can't stand under a heading its word contradicts: Waiting on
you (the count's own set), In progress (Working, Will resume), Replied, Needs a
look (Stuck), Not running, and Can't tell or gone. `GROUP_ORDER` is their order,
and a group with no session is left out. Inside a group the order is Flat's.
While the connection is lost every entry reads Can't tell and keeps the group it
had; App holds the groups (`useGroups`), so a screen opened after the loss has
them too, and drops them when the window changes its workspace. Once it's back every wait
is read again, and a session whose wait has no answer yet keeps its group and
Can't tell until then, so one that will resume doesn't pass through Replied. Its row in the list reads
Can't tell for as long, and its parent's entry counts it so (`untold`, from
`useGroups`), and so does the header of its open conversation. One that was under Waiting on you isn't kept, since that group is the count's. A
session that has just stopped, or one on a page that has just opened, does read
Replied until its first wait read answers, in the list as here.

Over the groups stand the counts line, "N working, M waiting on you.", with the
count's own text for M and its sentences behind it, then what's wrong with the
list in the list's own words, then that notifications are off. A session at work
that asked something isn't among the working ones, since its row reads Waiting on
you. "No sessions yet." shows, with a New session button, only when the list has
none and says nothing may be missing.

An entry is the state's mark, the name on one line, cut where it ends, and under it
what the session says, which wraps, so an entry is as high as that needs. When it
grows by a line, the entries below move, and `useSettle` drops a press meant for
one of them. `secondLine` gives what it says: a session that
replied has its closing message's last line; one whose wait has a sentence
(`SessionWait.sentence` in `ui/src/waits.ts`: what it asks for, when it goes on,
or that nothing is set to wake it) has that; any other has its state's word, with
the wait's line after Will resume. A parent's counts of the sessions right under
it come last. When the line leaves the state's word out, the mark carries it for
a screen reader. koto wakes a session for each of several things it waits on, so
with more than one unmet there's no sentence to give, and Will resume and the
wait's line stay ("Will resume. Waiting until 14:30."). The time it was started is in the hover text.

The headings and the entries are one run of siblings, so an entry that changes
group is the same element and keeps the focus. Each entry is under the guard for
rows that move, as `overview:<id>`.

It reads the conversation of each session that replied (`useConversations` in
`ui/src/conversations.ts`) as the session comes into Replied, the others' not
again for it, then all of them every sixth refresh (`CLOSING_TICKS`, about 30 seconds): one read at a time,
since bunki-core answers 503 to a conversation read past its two slots and the
session opened next needs the other one (bunki#579 has the case of another
window). Those never tried come first, then the longest due, so one that keeps
failing doesn't hold back the others. Leaving the screen ends its read. So a session that took a whole turn
between two refreshes can show its old line for that long. `closingLine` takes
the last line with words of the last closing
message, as plain text: `lastLineText` in
`ui/src/markdown.tsx` reads the message with the conversation's own Markdown
reader and takes the text of its last block with words, so no Markdown mark
shows (a table row's cells are joined with a middle dot, a code block gives
its last line of code). It's empty when an `omitted` item comes after that
message.

`ui/test/groups.test.ts`, `overview.test.tsx` and `overviewpage.test.tsx` cover
Overview, the last with the whole page.

## The conversation

A part of the record that's too long to read is an `omitted` item. In the conversation that item is a plain notice, in the `notice` class
and with no role, saying something is left out there. A conversation opens with what the
session ran in view: an item of the header's menu, there once the session ran anything,
and Ctrl+O on Linux and macOS alike (`isToolsShortcut` in `ui/src/Conversation.tsx`)
hide those rows and show them again, never the line that says what the session is doing
now, the permission card, the question card or the hand-off notice, and a conversation
opened again shows them; `ui/test/tools.test.tsx` covers it.
What was sent to a session stands at the right on a shade of its own, as typed,
and what the session wrote at the left with no shape. No name of a message's kind shows: a
hidden line (`.message-by`) says "Request", "Sent to the session" or "The session".
The record doesn't say who sent a message, and another session can, so it never says
"you". The day line over a day's first message is a list element with no
`data-item`, so the reading place is kept by the message and not by the day, which
goes to an earlier message once that loads. Only messages begin a day. The row under
a message with its time and Copy (`ui/src/MessageTools.tsx`) always takes its room
and only its opacity changes, so nothing moves under the pointer; its Copy is a
Tab stop on each message. Under what the session wrote the row reaches a little below the message, and the
column's lower padding holds that, or a conversation that fits would scroll.
Every time of day in the page comes from `ui/src/times.ts`, and
`useToday` there draws the days anew past midnight; `ui/test/times.test.ts` fails on
another way of writing one. `ui/test/messagelook.test.tsx` covers the rest.
The messages, the cards and Earlier messages stand in a column at most 700 pixels
wide, centred in the part that scrolls, which itself runs to the sheet's edges: the main
area has no padding while a conversation shows, and each part brings its own.
A conversation reads oldest first, as a chat does, with no setting and no other
order. The header, and under it the lines about the session (`.conversation-top`), stay
at the top and the message box at the bottom. The notice a refused or unclear removal
leaves is among the lines. Nothing up there scrolls by itself, in a normal window or a
low one, so whatever can get long goes into the column instead. Three lines of a refusal's
reason show in the notice, and Show all puts the whole reason, as plain text, into the column.
The notice then has only its sentence and Show less
(`useCutText` in `ui/src/CutText.tsx`: `short` for the notice, `whole` for the column).
Whether a new text is cut is measured with Show all's row in place, which goes in the same
step if it isn't. Measured without it, the column is higher for a moment, the browser scrolls
it back, and the view is no longer at its end.
In a low window the page scrolls to the
notice when it comes (`show` in `useReadingPlace`, below). Between them a column scrolls by itself
(`.conversation-column`, a Tab stop named by the session's name, so the keys that
scroll reach it): Earlier
messages, the items with the latest last, the line for what the session does now (`WorkingLine`),
the place where the person's message that waits is drawn (`.conversation-own`), so that its
buttons don't move as that line comes or goes at the end,
the box's whole texts (`.conversation-texts`), the whole reason of a refusal while it's shown, the
list of what the session waits for (`WaitItems`), then the permission card, the question card
or the hand-off notice. A wait for one thing whose line under the header has that thing's very
words has no list (`lineSaysAll` in `ui/src/waits.ts`): when it was recorded stands after the line,
or below it where there's no room. A card is always last, and stays where it is on the screen when
what stands between the messages and it comes, changes or goes. The working line isn't counted in that yet: when
it goes, a card partly in view can move by a line for someone scrolled up. The main region never scrolls while a conversation
shows. A notice of a start over it is cut to three lines, and takes at most 40 percent of the main
area: only in a window too low for those does it scroll. The lines and the box take the height they need, and nothing in them scrolls
but the message field. When the window is too low for that, the column keeps 4rem and
the field gives up lines, down to one (`.message-field`). The setup band over the main area gives way
before that, and scrolls: its row in `.layout` gets what the main area doesn't need, and at least
3.5rem, one item's room. With room for both it has its whole height and doesn't scroll. So Send
stays in the window from the app's smallest size up (`MIN_SIZE` in
`desktop/src/shared/windows.ts`), with one setup item and two long notices at once. Three (a start's
warnings, a refused removal and a refused message) put it under the edge there (bunki#696), and so can
fewer in a page zoomed in or a browser's window below that, but not low yet. The wheel
doesn't bring it. A
conversation shorter than the column stands at its lower end, over the box.
The page decides itself what the column shows (`useReadingPlace` in
`ui/src/conversationOrder.ts`, with `overflow-anchor: none` on the column), after
every commit and whenever the column or what it holds changes size. A
conversation opens at its end and follows it: new items show there. A scroll up,
of half a pixel or more, stops that, and the first item in view then stays where it is, whatever arrives,
loads or goes above or below it. When the column's width changes, a long item cut by
the upper edge breaks its lines anew over the edge too. So then the first item or
card whose top is in view stays instead, or, when one item fills the view, the line
at the upper edge does. Where the scroll's own end or start keeps it from its place,
it's back there once another width leaves room. At the same width the cut item stays, so what's opened in it
opens downward from what was pressed. A scroll back to the end starts it again, and so
do a message that leaves the box and the button that shows over the column's lower
edge while the end is out of view. At the end it's away, so it lies over neither the last
message nor a card there, but for the one case below. It has the look of the question card's plain
button, and is 32 pixels high, which the strip on a low window has room for. It says "Newest messages", or
"Waiting on you" while a card out of view waits for an answer, and then goes to
the start of a card the person hasn't seen yet. It says that at the end too, when a
request came above a question whose buttons kept their place. In a column too low for both, it
doesn't show once a waiting card stands in the upper half, whose words it would
cover. A column the browser itself scrolled back, since what it holds got shorter
or the message box under it got lower, counts as neither. For the box that holds when a
message arrives in the same frame too, but not on a low window. A known limit, with a message
in that frame or without: a scroll up by the person right after the browser's counts as the
browser's when it's one or two pixels, and can up to just under four. The first frame of an
arrow key or a fine step of the wheel can be that short. The view goes on following then, and
the next movement counts as the person's. A longer scroll is lost only when the column gets
higher before its scroll event has come. Tried in Chrome, that took a scroll set by script; the
wheel, an arrow key and Page Up weren't lost. Nothing under 80 percent zoom is measured or
covered: the roundings can add up to the two pixels at 50 percent. Comparing the last line's
place with the column's lower edge, with no rounded heights, would end the short scrolls'
part (bunki#716).
While the view follows the end, a card in it keeps its buttons where they are on
the screen as items arrive above it or its own text grows. One whose buttons
aren't in view keeps its start instead, and one taller than the column shows from
its start.
On a low window there's no room for so many parts, so the lines, the column and the box
scroll as one, `section.conversation`, and the box doesn't stay in place. The header
stands beside that section, not in it, so it stays there too. A window is
low under 640 pixels high when it's narrower than 900, and under 560 otherwise. One
media query in `ui/src/styles.css` says so and nothing else does: `scrollerOf` in
`ui/src/conversationOrder.ts` asks the column's style what scrolls. The above
holds there too, with the end where the column's end meets the lower edge and the box
after it, but for two things: a message sent by a person who has scrolled on to the box
leaves the view there, and the button also shows over a waiting card in the upper half. The field with the focus stays where it is as long as it's in view, and what
arrives goes up from there: a card that comes isn't scrolled to, and "Waiting on you"
shows once its buttons are out of view. One exception (`unread`): a request or a question that comes
with no whole line of what it asks in view, as with a refusal's notice in the box, shows from its
start. The field keeps the focus, and the next key brings it back into view. Without the focus in a field, the box stays
once the person has scrolled on to it. As the window gets lower or higher, either goes
with its lower edge. A short conversation still fills the window, so
what arrives takes up its empty room first. When a removal's notice comes, the view
goes to it from anywhere and stays there as more arrives, a short conversation's too,
until the person scrolls or presses the button. `show` has to run after the hold that
follows every commit, which would otherwise move the view on by the notice's height.
That button stands on a strip over the
whole lower edge, 2.5rem high. What's under the strip counts as out of view whether
the strip shows or not, and `scroll-padding-bottom` keeps what Tab reaches and the line
being typed clear of it, so the two heights go together. As a window gets low or stops
being low, the end stays the end, and else the first item whose start is in view keeps
its distance from the upper edge.
In a narrow window a card's two buttons stand one over the other, the first on top, so
that they don't stick out and scroll the column sideways.
The message box is one field with the arrow that sends inside it. The warnings and what
came of the last send stand over it (`.message-notes`), so the
box grows upward and the field and the arrow keep their places. What can get long in a
notice, niwa's explanation, the text that was sent and the calls niwa declined, is cut to
three lines with "Show all" (`useCutText`), which puts all of it into the conversation,
in `.conversation-texts` after the message that waits (`TextPlace`), with the view and
the focus. The view goes on to the conversation's end if the text's start still shows there, so
"Newest messages" doesn't lie over the text (`show` in `ui/src/conversationOrder.ts`).
Several notices at once would push the arrow out of a low window. They share one such
text (`Notices` in `MessageBox.tsx`): why nothing can be sent, then
`MAY_HAVE_ARRIVED`, then the others, the newest first, and last the whole warnings that a
message may have arrived. Those take up to five lines at 480 pixels, so the short line says it
within the three that show. A warning that stands alone has no short line. Nothing stands under the
field, in any state. Enter sends and Shift with Enter starts a new line; an Enter that
belongs to an input method or a dead key, or repeats while held down, sends nothing.
While the session is Working or Waiting on you Enter and the arrow hold the message for the
turn's end. Command or Control with Enter, or with a click on the arrow, interrupts work and sends at
once (`sendMode` in `MessageBox.tsx`); while the session waits on the person it holds the message too, so
no key declines a request by itself. The arrow's title and description say both
(`arrowSays`), with Command on a Mac, where it's the only modifier for a click: Control
with a click opens the context menu there. An open card counts as waiting before the
list's next read says so (`turnOf`). Tab goes from the field to the arrow. For a session
that can't take messages the arrow goes, and the sentence that says why stands over the
field with the other notices.
A message that waits stands at the conversation's end as it will look once it's sent,
but for a dashed edge that slowly comes and goes, and stands still under reduced
motion. `MessageBox` draws it there through a portal (`OwnPlace` in
`conversationOrder.ts`), since what comes of it ends in the box. It's an `aside`, by which
the reading place finds it. There's one at most: bunki-core joins a second
message to the first after a blank line. Under it stand "Interrupt and send now", or "Decline
and send" while a request or a question is open that bunki has the id of, whose
description says what it declines, and "Withdraw", which puts the text back in the box.
A press sends the message by its id and names the request or question the button was
drawn for; when another one is open by then bunki-core leaves the message waiting, and
the box says why. For a wait in the session's terminal, of which bunki has only a
notice, "Withdraw" stands alone and the message goes at the turn's end: nothing here
could say which wait a press was for (`sendsNow` in `MessageBox.tsx`). From the press until the
next task list it says "Sending", and once it's sent, "Sent", until the conversation has it as
an item (`recorded`), so there's no moment without it. When a button goes with the
focus on it, the focus goes to the field, without scrolling the view there.
The field is one line high when empty and grows to eight, then scrolls in itself. On a
low window it grows less, to one line at 320 pixels high, and the box has 4 pixels under it, not
20, since the strip's room comes after them. Both leave a waiting request a whole line of its
command over Allow once at 480x320 (`boxplace.test.tsx`). That rule has the same
condition as the one that makes the header, the messages and the box scroll as one.
Everything the box shows of the focus is on the field's box (`:focus-within`), arrow
included, so the textarea's own outline is transparent. It isn't `none`: where the
system forces its own colours the box's ring isn't drawn, and that outline is.
A switched session opens at its end. `ui/test/order.test.tsx`,
`ui/test/refresh.test.tsx`, `ui/test/boxplace.test.tsx` and the reading-position
cases in `ui/test/earlier.test.tsx` cover it, over the made-up layout in
`ui/test/column.ts`.
A permission card or a question never takes a click or a key press meant for
what was there before (`CardPlace` in `ui/src/cardPlace.tsx`, around a
permission card in the conversation and on the Waiting screen alike, and around each
question card, whose choices, answer field and buttons its `controls` name).
When the card appears, or anything but a scroll moves it, so that Allow once or
Deny, or one of a question's controls, would sit under the resting pointer, it
leaves room above the card before the page is drawn. In a conversation the card
stands at the end of a column that shows its end. When the buttons have no place
left below the pointer there, the room goes under the card instead (`card-room-below`)
and the column scrolls by as much, which lifts them over the pointer. It does so
only while the view follows the end: scrolled up, the room goes above, as elsewhere,
and the line being read stays. The room
stays, though a later move that brings a button to the pointer takes it away if
the buttons would be clear without it. On a low window with the person at the message
box, the room always goes under the card and the buttons go up, over the upper edge if
they must, since room above would push the field down as they type. The room above a question also goes once the question is
answered and gone. For 700
milliseconds (`SETTLE_MS`) after that, and after a scroll that isn't the wheel's
moves the card, it drops every click on the card, one a key makes included,
judged by the time the press was made. A mouse press or a tap it drops doesn't
move the focus either, or the next space typed would press the button.
The button to the newest end lies over the column's lower edge, and in a narrow
window over a card's buttons; on a low window its strip does. When it goes, moves or gets narrower and so leaves
free a part of one it lay over or stood close beside, that counts as a move of the card too, and what the
button lay over counts as not having been under the pointer. When it went by itself,
as when a question ends elsewhere, and the pointer was on it, the card makes room as above. After a press on it,
or the person's own scroll, no room is made: the card stays where that put it, and
only takes no press for the 700 milliseconds. The button takes none itself for as
long after it comes. If it has the focus as it goes, the column gets it, where the
keys go on scrolling and Enter answers nothing.
It looks for a move when the page's elements change, when the window is resized,
when the card or anything around it changes size (a font that arrives), once all
the fonts are there, when the page is scrolled, and as each press begins. A
press that's under way as the card moves is dropped too: the focus it brought to
the button goes back to the text field it came from, or to nothing when it came
from anywhere else, unless a key was pressed on the card meanwhile. A key's
press leaves the focus alone. The card remembers for each press whether it was
too early, and looks up the one a click came from by the click's `pointerId`,
which is below zero when Enter, a space or a script made it, so whatever else is
pressed meanwhile doesn't let a held press through. A space is the exception:
when a click that may have been its own is dropped while it's held, as a
script's may be, or any press's in an old browser, letting go of it may answer.
A click that doesn't say where it came from is dropped if any press the card
still knows of was too early. A press ends when it's let go of, or, if it's a
mouse's and the page didn't hear the release, when the mouse moves with no button
down. A pointer's press and a space stay known after that, until the card next
moves, since their click comes later, and one on a choice's label makes a second,
on the choice. A space let go of is also forgotten at the next press on the card,
and Enter and an arrow key as they're let go of. Enter and a space typed in the
answer field click nothing, so they aren't remembered at all. Otherwise a key
that made no click could cost a later press its answer. The space bar
counts as a space even where Option makes it type another one. Once Tab is
pressed, without Ctrl, Alt or Meta, the focus isn't the press's doing, so the
card leaves it where Tab brings it.
For half a second (`WHEEL_MS`) after a key press anywhere on the page no scroll
counts as the wheel's, so one that Tab or PageDown makes right after a turn of
the wheel starts the 700 milliseconds again, even while a trackpad still sends
wheel events. No scroll changes the room, or the card would stick at the pointer
as the person scrolls past it, but a scroll accounts only for as far as it went,
so a font that moves the card in the same moment still counts.
Near the end of a page, less room above the card can make the page too short to
stay where it was, so the buttons are measured again after the room changes. A
finger's place is kept once it lifts, a mouse's only while it's on the page, and
the buttons keep further from it (`TOUCH_CLEAR`), since Chrome gives a tap to a
button less than 16 pixels away; the tests' tap does the same. A mouse that a
move leaves resting between Allow once and Deny is beside both, so it gets the
room too, even if it was on one of them before; a click there hits neither. The
Waiting screen turns the browser's own scroll anchoring off, as the conversation
does, since that could bring a button under a still pointer; so there the view
moves as something arrives above what the person reads.
A question card sets `CardPlace`'s `arrows`, which the permission card leaves
off and which changes two things for an arrow key on a choice. One that comes in
the 700 milliseconds is dropped whole, so the focus and the choice never part.
And a scroll that one made holds up no further arrow key on a choice, though a
click, Enter and Space still wait; a card that comes or changes holds up all of
them.
When the card moves, the conversation notes its reading position again, so a
refresh doesn't undo the move or scroll back past text Show all opened.
`ui/test/misclick.test.tsx` covers it with a small layout of its own, since the
tests' DOM has none.
The cover left where something was pressed (`pressCover.tsx`) relies on `CardPlace` dropping presses for the first
700 milliseconds with no buttons inside, so it must hold no button whose class
starts with `permission-`, which would be measured as a card's.
Once an answer to a permission request was taken, or bunki-core can't tell yet
whether it went, Allow once and Deny stay off for that request until its card is
gone. bunki-core would refuse a second press as `ended`, and the card would say
that no answer was sent. `PermissionCard` keeps this by the request's id, and
both places that draw it key its `CardPlace` by that id too, so the next
request's card has its buttons on. After any other reply the card can be answered
again, though Allow once waits for Show all if the card went back to shortened. A
button that's switched off loses the focus, so once an answer was taken the focus
goes to the main area, where another Enter answers nothing, unless the person has
moved it off the card. While bunki-core can't tell, the focus isn't moved, since
the card then holds a note to read. `ui/test/permission.test.tsx` covers it.
A refused send says its refusal sentence once, in the message box's notice
or as the session's blocked reason, never both. The wordmark in the top bar (a
button named "bunki, home") and Esc pressed outside a field each go home, to
Overview, as its row in the list does. A press on the selected session's own row, or
Enter on it, leaves its conversation as it is. Esc closes one thing at a time: a
list laid over the page or a pane in the conversation's place first, then the header's
menu or the question before a removal, and only then does it go home. That list and that
pane close the menu as they come, since the menu would lie under them (`ui/src/covered.ts`). Leaving a session keeps what was typed
and not sent in its message box until the page is loaded again or its
credential is refused, as after a bunki-core restart: `App.tsx` holds every
session's draft (`drafts.ts`), and the box, drawn anew for each session, reads
its own. A draft is the text, the text of a send still unanswered (`onItsWay`),
and the warnings that belong to the text, such as why bunki handed it back.

The box is empty from the press on, and the focus goes from the arrow to the field. While
the arrow is off it lets a press through to the place under it, so the second press of a
double click leaves the focus there too. So does any press on the arrow while it's off,
as with an empty box, and any press in the box beside its text and buttons; neither scrolls
the page to the field, since both go through `toField`, which every other way of giving the field
the focus from this box uses too (`preventScroll`). When no answer has come half a second after the
press (`LINE_AFTER_MS`), "Sending: " and the text stand over the field until it does, where
"Sent: " and the text do afterwards. Before that the text is in neither place, on purpose:
most answers come within a few frames, and a line that comes and goes that fast moves the
conversation twice and can leave it off its end. The draft keeps the text from the press
on, and a screen reader hears "Sending" from the press on too. That holds for every kind of
send, since the session can turn busy, or stop being busy, after the page last read it.

Whatever is typed from the press on is new, also the same words again. So no comparison of
texts decides what's in the box: a message that was delivered or held changes nothing there
(`answered` in `MessageBox.tsx`). Any other answer, a refused credential too, puts the sent text in front of what was typed
since, a blank line between, or alone into an empty box or one that holds only white
space. A held message handed back during the send goes in front of the typed text as
well (`handedBack`), and one that comes back later in the same send goes after the earlier
ones. So the order is the failed text, the handed-back ones as they came, the typed one.
`onItsWay.back` holds the handed-back ones for that, until the answer. It's compared with
the start of the box: when the person has changed or deleted them meanwhile, their end can't
be told from the typed words any more, so the next one goes in front of everything, and `back`
starts again with it.
When a text comes only after the send failed, it goes to the end, as at any other time.
The box sends nothing else before the answer: Enter and the arrow do nothing and the words stay.

The caret and a selection stay with their words, since the draft says where a text was put
in and how long it is (`putIn`): what was before that place stays, what was from there on
moves with its words, and so does the place a long text is scrolled to. During a send a
caret at the end of the box stays at the end. With none under way the text goes after the
caret's words, sets no `putIn`, and the caret stays where it is. Of a selection that has the
new text come into its middle, only the later part stays selected, or the next key would take
that text away.

While an input method or a dead key composes a letter, a text that
comes back waits (`whenComposed` in `drafts.ts`), and the send counts as unanswered until
it's in. The wait also ends when the field goes, as with a session that's gone while its box is empty.

Emptying the box drops its warnings, and so does
pressing Send, which the person does having read them: a send that then fails
puts its own there. A warning that the message may have arrived is the
exception (`mayHaveArrived` in `MessageBox.tsx`): an unreadable answer, or a
refusal or handed-back message with `may_have_arrived`. It goes with
the text through Send, shows during the whole send, also when the person empties the box
meanwhile, and its short line stands above the next refusal, because that refusal's "wasn't sent" is only
about the last try. When both say the same sentence, only the last one shows. When the
text is held it leaves the box with it (`heldWarnings` in `drafts.ts`), and
comes back with it when the person withdraws the message or niwa refuses it.
bunki-core can keep two messages of a session, and joins returned texts under a
new id, so the page finds a held warning by its text (`warningsWith`), not by
the id. It goes once the page sees the text delivered; after a delivery the page
didn't see, only the same text held again brings it back. Emptying the box drops
only the warnings in the box, not a held text's. Both kinds go, as every draft
does, when the page is loaded again: a message held before that comes back
without its warning.
After emptying the box, unless a send is under way, nothing on the page says so any more, though niwa's
`wake-unconfirmed` can mean the message still arrives when the session next
starts. Answers write to the draft of the session they were asked
for, whichever is open; `ui/test/drafts.test.tsx` covers that. Notices about a
message that left the box go with the view. The form stays mounted while another
view shows, under a `hidden` attribute, so its fields, a make's progress and
the workspace names the rail reads from it are kept. The wordmark's two
characters are written once, in `App.tsx`, and are the only characters the
display face is subset for beyond its Latin; the fonts test sets them aside
by name. `ui/test/home.test.tsx` covers these.

The rail lists messages held for sessions it has no row for under "Messages for
sessions no longer listed", or, while the whole task list has any problem,
"Messages for sessions not in this list", since such a session may only be in a
workspace niwa can't read. That goes by every problem, also one the window
doesn't show, because a held message's workspace isn't known.

The waiting message at the conversation's end, and that row, take a held
message out by the `id` of the one they show (`withdrawHeld`). A list can be
older than what bunki-core holds, and another window can have taken that
message already: the answer is then "gone", and whatever else is held stays.
The box knows a delivered or handed-back message it has dealt with by that id
too (`heldKey`), since one that other text joined keeps its time.
`ui/test/held.test.tsx` covers it with a fake that keeps messages by id.
What the box has dealt with goes with the view, unlike the draft: a session
opened again while a handed-back message is on its way can ask for that id
once more. The answer that carries the text puts it, with its warning, in the
session's draft; the other finds nothing and shows nothing.
`ui/test/drafts.test.tsx` covers that through the whole page.

### What a session ran

`Rows` (`ui/src/Rows.tsx`) draws one run of calls and `WorkingLine`
(`ui/src/WorkingLine.tsx`) the line under the last message that says what the
session is doing now. The conversation draws the first in each `burst` item, and the
second after the items, outside what "Hide what it ran" hides. `ui/src/callRows.ts` works
out their words. It isn't called `rows.ts`, since a Mac's disk takes that and `Rows.tsx`
for one name and the build then can't tell the two imports apart.

Neighbours that read files share a row, and so do neighbours that change them; a
command, an agent, any other tool and a call with no file named stand alone. The
caller ends a run at a message, so nothing joins across one. A row keeps its key,
and with it the focus, while calls join it, and also when bunki-core leaves out the
oldest of more than 200 calls and the row loses its first (`useRowKeys`). Six rows show
whole; of a longer run the last five show, under a button for the others.

`live` says that the session is Working or Waiting on you, that the page still
hears from it and that its record can be read. Without it a call with no result says "Can't tell how it ended",
never "Running", and the working line names no call. The page hears nothing when the list can't be
read, which makes the mark "Can't tell", or when the last read of the conversation got no
answer (`unheard`). One answer that bunki-core is busy isn't silence: what's shown stays
until the next read. A second in a row counts as no answer. Descriptions are shown as somebody wrote them, but for the first
word of a command's: "Run the import tests" says "Ran" in the row once the command
finished or failed, and "Running" in the working line. `ui/src/commandVerbs.ts` lists
the verbs with both forms, and says when one stays as written. A failed command's
description also stays when the past would say that it worked, as in "Installed the
dependencies" or "Checked out the branch". The working line also
turns the words bunki-core makes itself ("Ran npm" becomes "Running npm"),
and it can't tell a description that reads the same ("Ran tests") from those.
An agent at work says "Working" and one that ended well "Finished", where another call
says "Running" and nothing. One sent to the background has the dotted ring of
"can't tell", since no end of it was read and it may still be at work.

Files are counted by the name bunki-core gives. One outside the session's folder
comes as its bare name, so two such files of one name count as one.

Without `onOpen` the rows are plain text: no button, no focus and no chevron. Only the
row of an agent the page knows can be pressed then too (An agent's row in the
conversation). `OpensRows` (`ui/src/openOutput.tsx`) passes it, for the Output tab. A row
that can be opened is a button, and gives its kind and all its calls' ids.

`Conversation` hands `open`, the id of the open call, and `onOpen` down to `Rows`. Only
the item that lists that call gets `open`, so a press draws the item it opens and the
one it closes, and no other (`openrow.test.tsx`). `onOpen` has to stay one function for
that.

In the working line the comma after the words belongs to the dots that cut them
(`text-overflow` with a text of its own), so it stands right after them. A browser
that doesn't take a text there shows the dots without it; Chrome 159 takes it.

The working line's clock is its own and draws nothing else again. It wakes when
its words change: each second for a minute, then each minute. The words and the next
wake go by one reading of the clock. It takes the last running call for the one that started
last, so its list has to be in the record's order. It has
`aria-live="off"`, so that no screen reader speaks the seconds; a view that puts it
in a live region has to keep them out of it.

The line stands while the header says "Working" and the page hears from the session. When
only the record is gone or can't be read, it stands without a call, under the sentence for
that. While it stands, the open turn's "No closing message yet." isn't drawn, since the two
say the same; an earlier turn that ended without a closing message keeps its own. bunki-core gives a call as running only in the
open turn, so the line takes every running call the page holds, whichever part of the
conversation it began in.

A read gives every item anew. `keepItems` (`ui/src/conversationParts.ts`) keeps the
object of each one that didn't change, and an item is drawn again only for another object,
so a call's end draws its own run and the working line. `Rows` is drawn again only for
another list, handler, open call or `live`, so whoever else draws it has the same to do.
Whatever is handed to an item has to hold still too: `today` is the day's first moment, and `live` is true only for a run with a
call at work. `ui/test/runs.test.tsx` counts the draws in a conversation of 200 turns.

Earlier messages keeps each part it loads apart, with its two edges. A part with a
running call is read again after each read of the latest one, and no other part is. They're
read one after another, since bunki-core takes two conversation reads at once from every
window together, and a round that's still under way isn't joined by a second. A part
that can't be read again, or comes with other edges, shows "Can't tell how it ended" for
those calls until a later read says more. It's also read on while bunki-core can't tell what
became of a call the page saw running (`awaited`), since a prompt that came in between makes it
say so and the result can still follow. After twelve such reads in a row the page gives up
(`UNSURE_READS`), as some calls never get a result; a later one shows once the conversation
is opened again. A call sent to the background from an earlier part
says so for good: bunki-core looks for no notice of its end past the part's own.

When the record of an open conversation goes, its messages and rows stay with
`RECORD_GONE` under them, and nothing reads as running. A record that can't be read
keeps the sentence it has without messages.

Two of its lengths are none of the tokens and stand in `ui/css-exceptions.json`. A row's margin is
-8 pixels at both sides, as much as its padding, so that the fill reaches past the text's
column and the icon still stands at its edge. The gap between the state and the chevron is 6
pixels, which lies between two tokens.

Opening or closing a run's earlier rows leaves the button where it is (`folding` in
`useReadingPlace`). At the end of the conversation that stops the view from following the
end, until it's there again. A conversation shorter than its column stands at the lower
edge, so for as long the room over it stays too, as the flow's padding (`roomOver`). Once
the view is at the end that room is given up, and closing the rows then lets the button
down with the lower edge.

Two things wait for rows that can be opened. A run that grows moves its oldest shown row
behind the button, also when that row has the keyboard's focus or is the open one. And
hiding what a session ran takes the open row off the page, and folds the earlier rows again.

### The conversation's header

`ConversationHeader.tsx`, `MoreMenu.tsx` and `RemoveQuestion.tsx` are the header,
its menu and the question before a removal. `Conversation.tsx` draws the header and the
question beside `section.conversation` in the main area, so neither is in a box that
scrolls, and the lines (`HeaderLines`) inside it. `ui/test/headerpage.tsx` draws them without
the rest for the tests that need no more; `remove.test.tsx` and `removeclicks.test.tsx`
go through the whole conversation.

The state's line is one line. The state's word and the dot after it always show whole,
and a step too long for the rest is cut off, with all of it in a tip. Nothing over the
messages scrolls, so a second line would take its height from them. While the connection is lost the state is Can't tell, and after it
until the session's wait is read again, as in the list.

The step is the last active workflow's state with its separators read as spaces
(`stepWords.ts`), never a title made up for it. The state's own name shows beside
it under the pointer and on focus, and so does a session name that's cut off,
which takes a Tab only then. A state that can't be read leaves no dot and no gap
in the header, and the pane's Steps tab says so.

The menu and the question take Escape on the way down, before the page's own
Escape would go home, and keep taking it while the key stays down
(`escapeKey.ts`), so one press closes one thing. An Escape that ends the
composing of a letter is the keyboard's and closes neither. While the card says
"Removing the session…" Escape neither closes the card, empties the search nor goes
home; a row's card and a list laid over the page are still put away first.
Another session still opens from the list meanwhile. A line that changes under the
header closes neither and moves no focus. Opened by key the menu puts the focus on
an item; opened with the mouse it takes the focus itself, and the first arrow goes
to the first item. The menu itself never has the page's ring, which a browser would
draw around it when the keyboard was used before; an item reached by key has it. The question covers the main area only, so the
list stays usable; what draws it has to make the header and the conversation under
it `inert` while `open` is true, and to put it in a box that doesn't scroll itself, or the dimming
scrolls away. A start's warnings, which stand above the header, turn `inert` with it. After a press on an item or a button, `pressCover.tsx` keeps an
empty box in the same place for a moment, so a double click's second click reaches
nothing. The box is drawn at the end of the page's body, since the header turns
`inert` as the question opens and an inert box lets a click through. An answer that takes the conversation away waits for that box to go.

A refusal, or an answer that can't be read, closes the question and is said under
the header, after the wait's lines. The menu offers the removal again.

## The pane beside a conversation

`paneOf` in `ui/src/paneShape.ts` says what a window of a given width shows of the
pane: beside the conversation, in its place, or folded. The pane gives way before the
list does. Its room is the window without the list as the person chose it and without
the 400 pixels the main area keeps. It narrows with that room from the chosen width
down to 320 pixels, and then folds. A list that folded for lack of room therefore
leaves the pane none. No width changes what the person chose.

The pane takes the conversation's place for one of two reasons. Opened where it has
no room, it does so only until there is room. Enlarged, it stays there until the
person goes back. Opening is a choice that's kept, and going back isn't one.
`ui/test/paneShape.test.ts` has the widths where each of this changes.

`SidePane` in `ui/src/SidePane.tsx` draws the tabs and one button, which enlarges the
pane or goes back to the conversation. It's the same element in both places, so it
keeps the focus. For `SETTLE_MS` after a change of place the pane takes no press of
the pointer, since something else is under it then. Another session keeps the picked
tab and starts its content anew. A tab calls `onGone` when what holds the focus in it
is about to go, and the focus then moves to the tab's button.

`Frame.tsx` is the only component that calls `paneOf` or `frameOf`, and App gives it the tabs
while a conversation is open. Without them there's no pane and no title bar button.
Beside the conversation the pane has the layout's third column. While it's in the
conversation's place the main area stays mounted, `inert` and with `visibility: hidden`,
so what's typed and where it was scrolled to are kept. Open and enlarged are different
things: only the first is stored, in the entry of `bunki.frame` that holds the list's
choice. `keep` in `frameShape.ts` writes some of an entry's fields and leaves the rest,
so neither choice writes over the other. The tab the pane last showed by a press, on the
tab or on something in the conversation, is stored there too. One that isn't among the
pane's tabs gives way to Steps and stays stored, and with none stored the first tab shows.

A part of the conversation opens the pane on a named tab through `OpenPane`
(`ui/src/paneContext.ts`), which `Frame.tsx` gives as one function that never changes,
so nothing is drawn again for it. Where the pane then covers the conversation, the focus
goes back to what was pressed once that ends. `Covered` tells what's in the conversation
that the pane lies over it.

Focus that was in a pane that went, or in a conversation the pane now covers, goes to
the title bar's button. `SidePane` says so from a layout effect's cleanup, which React
runs before it takes the pane off the page. When the pane was opened over the
conversation, the focus goes back to what the person pressed for that (`opener`)
instead, if it's still there, and after Escape it does so from anywhere: the focus
may be on the title bar's button or further on by then. `onPaneButton` is the title
bar button's, and folds an open pane too, so a row that opens the pane calls it only
while the pane is folded, with its own element for `opener`. A list laid over the
pane takes the focus from it to the fold button. Escape puts away a laid-over list
first and then the covering pane, but in a search field with a word in it that word
goes first. A change of what the main area shows ends the covering too.

After a press on the pane's own button a square of the clear layer stays where it was,
as after a pick in the laid-over list. A pane that gave the place back by itself, once the
window had room, leaves the whole layer.

The pane keeps the width it's shown at while the person moves the list's edge, which
stops where the conversation has its 400 pixels. A pane that the window had narrowed is
shown at less than its chosen width, and would take what a narrower list leaves, so the
list couldn't have it back. So a move of the list's edge makes the shown width the
chosen one there. A press that moves nothing and a drag that's called off don't.

Two cases are left. The pane has no room when the window is narrower than the list's
width and 720. A narrower list can bring it back, from a window 960 wide on, and then
the list can be as wide as it was only once the pane is folded or enlarged: that's up to
1023 with the list at 304, and up to 1119 with the list at its widest, 400. The drag that brought the pane
back can still go to where it began. And while the pane is enlarged the list can be made
wider than leaves the pane its 320: in a window 1100 wide a list of 400 leaves it 300, so
"Back to the conversation" shows the conversation with the pane folded. A narrower list
brings the pane back there too.

Both edges show one line, drawn by one rule, under the pointer and through a drag.

`ExpandButton` in the conversation's header folds the list and the pane, and brings
back what was there. "Expanded" isn't kept anywhere: it's the list and the pane both
folded, however that came about, so the button can't disagree with what's on the
screen. `expandOf` in `paneShape.ts` gives its name and what a press does. `Frame.tsx`
remembers the last arrangement that wasn't the widest, one for the whole window and not
stored: a conversation shown with its list or its pane in another workspace replaces it,
and a restart forgets it. So a list the person had folded before stays folded on the way back.
Without such an arrangement, or when it would change nothing at this width, the list
comes back. A pane that's chosen open but has no room stays chosen open through that
press. The button isn't there where the window has no room for the list, and focus
that was on it goes to the main area then. It reads what it needs from `ExpandContext`,
so the header it stands in passes nothing on.

Beside the conversation the pane is part of the panel and has its colours. In the
conversation's place it's the sheet, with the text at a conversation's size, so a
rule for the sheet's place or its corners names `.pane.over` beside `.main`.

The Steps tab (`ui/src/StepsTab.tsx`) is the only place that lists the steps; the
conversation shows no workflow and no history. App reads them for the selected session
and keeps their state, `StepLineState` in `StepLine.tsx`, which draws nothing itself.
The tab lists each workflow's steps, oldest first and the current one last. A state's name is put in
words by `stepWords`, with koto's own name and the full time (`fullWords` in
`times.ts`, in the computer's zone like the short one) in a box that shows by pointer and
by key. That box opens over its row, and under it where the scrolled pane would cut it
off at its top. Where neither side has room, it lies over the row, wholly inside what the
pane shows. `put` measures its place as it comes, at each new drawing, and as the pane
scrolls or gets another size. A box higher than all the pane shows takes its place in the row
instead, under the step, so the list scrolls past it and its end can be read. It keeps
that place until it goes, even if it would fit by then, since in the row it's wider and
so less high. Where scrollbars take up room a box that stands out below brings one, and
the rows wrap differently beside it, so `put` measures a second time once the box has
moved. A workflow without
`history` says "The step history can't be read." over the one step that's known, its
state now, which has no time then.
`core-koto-reads.md` says when the core leaves the history out. No workflow, a failed
read and a lost connection each have a sentence, and no list.
`ui/test/sidepane.test.tsx` covers the pane and the tab, `ui/test/pane.test.tsx` the
whole page with it, and `ui/test/steps.test.tsx` what the tab says as answers come late,
out of order or not at all.

## The Output tab

`ui/src/OutputTab.tsx` draws what a row's calls were given and what came back, and
`ui/src/output.ts` reads it (`GET /api/tasks/{id}/calls/{call}`, `core-sessions.md`) and
has its words. `ui/src/openOutput.tsx` keeps which row is open and takes the presses.
`ui/test/openoutput.test.tsx` holds the three together in the whole page, and
`ui/test/agentoutput.test.tsx` does for the rows of an opened agent.
`ui/test/outputway.test.tsx` holds where the way back and the focus go as a row changes.

- `useOutput` remembers each session's open row until the page is closed: the call that was
  pressed, the row as last seen and the window of the conversation it's in, never a text. The
  row's words and states come from the conversation shown. A call the page no longer holds
  keeps its last words, but isn't said to run. It's asked for all the same while the session
  is at work, since nothing else would tell that it ended.
- With this tab the pane's head holds three tabs and "Back to the conversation". The tabs
  keep their width. In a narrow window, 480 pixels wide for example, the way back has its
  words in two lines, set to the left as drawn, and covers no tab.
- Back on a session, the open row is there before its conversation has come. Until then a call
  that had no end may have ended or still run, so with no result the tab says what it says
  while reading, and the list says nothing of the call. The same goes for an agent's call until
  the list of agents and the agent's conversation have come. While the session or the agent is
  at work, `unsure` is "unread" then, and "left" once the page no longer holds the open row.
  Once a read of the conversation has failed, no call is said to run or to be read, as in its
  rows (`conversationFailed`).
- The page holds at most the latest 200 calls of a burst, so an open row can lose its first
  ones, and a line that comes between two of its calls parts it. With a call's text shown,
  the open row is the one that holds that call, and without one it's found by any call it
  had, the call that was last shown before the others. A press does nothing only on that row.
- `refresh` asks for that window again, `from` its start for the newest part and `before` its
  end for an older one. It changes nothing the conversation shows. It asks again after a
  busy answer, as `seekCall` does (`pastBusy`). A running call that left the page is read
  again the same way once bunki-core no longer knows it.
- `OpensRows` is inside the frame, since `OpenPane` is only there, and only around the
  conversation. What the pane draws gets it from there, through `output.opens`. A call that
  started an agent the page can't match opens the list of agents and no output.
- An agent's row is open the same way, with the agent's id beside it. One row is open at a
  time, the session's or an agent's, and only where it belongs is it marked. In the
  session's conversation the mark has a rule of its own, below. `AgentsOutput`
  has the agent's conversation read (`AgentTalk`) for as long as the call shows, takes the
  row's words and states from it, and reads it again with `again`. A call that isn't in it
  is gone from the record only when nothing earlier is left out before it. A reader made
  anew holds the latest part alone, so for a call before that `seekCall` reads back from
  the end, 500 items at a time, until it has the part with the call or the record's start.
  That can be many reads, so it runs only when a call is opened or come back to, after Try
  again and once the connection is back, one at a time, and ends with the call's view. Each
  time a running call is asked for again it's not allowed (`search`), so one that bunki-core
  forgot meanwhile gets Try again. That takes 30 seconds without any read of the session's
  conversation or of the agent's, as when the computer slept or another session was shown.
  It asks again after a busy answer, and waits while the window is hidden. On a made-up
  record of 20,000 calls the way to the oldest took 81 reads and 3.7 seconds.
- A hidden window reads nothing of an agent's, so what was asked for in one is asked for
  again once it shows.
- The reader comes from `OneTalk`, which ends it once its agent isn't the opened one. The
  row stays open in the Output tab when the person goes on to another agent or to the list,
  so then the tab makes a reader of its own.
- From an agent's call the way back leads to that agent, at the line that was being read. A
  press between the two takes its own button away, so `way` says that one has just been
  made: the focus goes to the way back, and from there to the row. With the row gone it goes
  to the tab's button. A row that newer calls have folded away is unfolded for it. An agent
  that isn't the opened one any more is opened anew: its row is marked once it's read, and the
  focus is on the way to all agents, as after any press that opens an agent. A tab picked by
  hand moves no focus.
- A row of one call names it in `picked`. Without that name the view goes to the list when
  more calls join the row.
- Each call has a view of its own, by its key. A read ends with its view, and an answer that
  names another session, agent or call is refused, so no answer shows under another call.
  The text is in the view's state alone and goes with it.
- A call is read again when it ends or its size changes, and once the connection is back.
  While that's lost the tab says so above what it had, and until the new read is there it
  says that it's reading.
- The result of a running call has to show within 2 seconds, and the conversation is read
  every 5. So while its text says `no_result`, the tab asks for the call itself again,
  `RUNNING_MS` after each answer, as long as the session is at work and the window can be
  seen. bunki-core reads the record from the call's line on for it. This is a timer of the
  tab's own, for as long as nothing tells the page of a change as it happens. Once something
  does, the tab can ask on that instead. When nothing is at work any longer the call is read
  once more: with its row off the page, nothing else would show a result from just before.
- bunki-core finds a call only in a conversation it has read for the page in the last 30
  seconds, or holds open on the feed. On
  `not_in_record` the tab runs `refresh` once, which has to read the part of the
  conversation, or the agent's conversation, that holds the call, and then asks again.
  `refresh` says whether that part was read, whether or not the call was in it. Only then
  does a second `not_in_record` say that the record lost the call. Otherwise the tab says
  that the output couldn't be read, and "Try again" reads the part again. A read of the call
  that fails before a search is no such answer either. bunki-core gives
  its latest window where the record has none at the place asked for. That one isn't the
  part, so it counts only when it lists the call or is the whole record.
- "Try again" carries no `settles`, unlike the way back and the names of calls: all a
  stray press on it does is read again, so it takes a press the moment it comes.
- "Try again" is there only when another try can help: for `unreadable`, and when no answer
  came. A status the page doesn't know gets a sentence too. When bunki-core has no such
  session or agent any more (a 404), the tab says that it's no longer listed (`NOT_LISTED`),
  and not that the record is gone, which only `record_gone` says: a 404 doesn't tell. For
  an agent's call every sentence that names a record names the agent's, since that's the one
  that was read.
- What had the focus and goes (that button, a text's box, the way back, a name of the
  list) hands it to the tab's own button, unless a press in the tab says where it goes. When
  that place is gone too, it goes to the tab's button after all.
- The lines an edit takes out and puts in come as two parts. They share a box, with "-" and
  "+" before each line, unless something was left out at the end of the first: then the
  second starts a box of its own, so the gap isn't taken for the other's.
- The first look is the drawing's: under the title stands the box with what came back, or
  a change's lines, with no name above it. What the call was given comes below, and what
  the title says in full isn't said again, nor is a command's description whose first word
  the title has in the past. A file at the top of the session's folder still
  gets its box, since the title can't tell it from one elsewhere, which it names by its last
  part alone.
- What a change that went well answered is left out, since it says nothing the lines don't.
  One that failed, was refused or didn't finish shows it: the lines alone would read as made.
  The answer can come before the conversation tells how the change went, and waits for that,
  but not once the change has left what the page holds.
- A row of several calls has their files' names in one box, each name a button on a line of
  the drawing's height.
- The texts are plain: `<pre dir="ltr">`, one `<code>` for each piece, which keeps signs that
  turn the writing direction inside their piece.
- A box can be focused and scrolled by key. The view's first line has `role="status"` and
  says when the text has come, never the text itself. Pressing a call takes its button
  away, so the focus goes to the way back, and from there to the call again.

## The agents of a session

`ui/src/AgentsTab.tsx` draws the agents a session started, from
`GET /api/tasks/{id}/agents` ([what it answers](core-sessions.md)). It's the pane's
first tab. The sessions started through niwa aren't agents and never show there.

`AgentReads` (`ui/src/agents.ts`) does the reading, outside the components.
Whatever shows something of a session's agents calls `useAgents` with the session's
id, and only those parts are drawn again when the answer changes. The page asks at
once, then every 5 seconds, and gives a read up after 4, so a new agent or an
agent's end shows within 10. It asks for nothing while nobody watches, or while the
window is hidden. An answer that comes for a session left meanwhile is dropped, also
when that session is chosen again.

A failed read, two busy answers in a row or a lost connection put a sentence in the
list's place at once, so an old Working never stands. When the core answers that it
reads the records again, the list stays until 10 seconds after it was last read. A
row that goes while it has the focus hands it to the list's box and gets it back
when it returns, and the scroll place comes back too.

A list outlives its last watcher by the same 10 seconds. An agent opened over the
conversation needs that: the row it was opened from has stopped watching before the
tab starts, and the agent would lose its state until the next answer.

The agents' rows and All agents are under the guard for rows that move
(`ui/src/settle.tsx`), since the list and an opened agent take each other's place. The
second click of a double-click opens and closes nothing.

An agent stands under the one that started it, 22 pixels further in for each level
and no further after the third. Among those with one starter the agents at work come
first, one with an agent at work below it included, then the one started last. The
rows are one flat list in the markup, so a screen reader hears the starter in the
row itself: only what the core says of it, and nothing when it doesn't know.

`ui/src/AgentMark.tsx` has the shapes and words of the five states. Working, Can't
tell and Stopped's hollow circle are the session marks' own; Failed is that circle
with a small cross in it, in the same grey. `ui/test/agents.test.ts` and
`ui/test/agentstab.test.tsx` cover all of this.

### An agent opened

Pressing a row puts `ui/src/AgentView.tsx` in the list's place. Its head, with the
way back, the name and the state, stays at the top of whatever scrolls it. A name too
long for the pane is cut with dots, and its tooltip has it whole.
Under it stands what the agent was asked at its start and by whom, then its
conversation, drawn by the main conversation's own `Items`, and a last line, which says
where to write while the agent is in the list, since an agent takes no messages. There's no `WorkingLine`, as in the
design: the row of the call at work says "Running" and the last line "Still working.", so
it would mostly say the same a third time. How long the call has run isn't shown then.
Hiding what the session ran hides it here too. Going back
gives the focus to the row that was pressed, puts the list where it was, and scrolls
it only as far as that row needs to be seen.

While the list is being read the view shows no state: that isn't yet to say it can't
be told. The name and the starter stay from what the page last knew, also after
another tab was shown (`Opened` in `ui/src/agentsShown.ts`). The core lists at most 200
agents and leaves out those not at work first, but still gives their conversations. So an
opened agent can leave the list and stay readable: its state is then "Can't tell", and
the last line says that it's no longer in the list.

`AgentTalk` (`ui/src/agentTalk.ts`) reads the conversation from
`GET /api/tasks/{id}/agents/{agent}/conversation`, one second and a half from one
start to the next, so what's recorded shows within 2 seconds. It asks for nothing
while the window is hidden or no agent is opened. Each poll reads from the first
message held to the record's end. Earlier messages moves that start back, so a call
at work in them is read again with the rest.

The core reads two of these conversations at once and answers 503 to a third. The
polls take one place. The other is for Earlier messages and for one look, up to 500
items back, for what the agent was asked at its start. When that's further back
still, the box says so.

The core answers 404 both for an agent it doesn't know and for a session that left
its list. So the page says that a record is no longer on this computer only when
the core says there's none, or answers 404 for an agent whose conversation was read
before while the session's agents can still be read. A read that failed says that it
couldn't be read. What was read before stays on the page in both cases.

`OneTalk`, in the same file, holds the opened agent's `AgentTalk` outside the tab, one
at most. So a call of the agent, shown where the tab was, reads through the same one,
and what was read is there when the agent shows again. Opening another agent, another
session or the list ends it (`useAgentsHere`), also for whoever still watches it. It
reads only while something watches it.

`AgentsTab` takes `onOpen`, which opens a call of the opened agent's, and `open`, the
id of the call that's open. `onOpen` gets the pressed row, the agent's id and its
`AgentTalk`, and has to stay the same function, or every item is drawn again.
`AgentsPane` (`ui/src/openOutput.tsx`) passes the two, for the Output tab. The row of a call
that started an agent the page can't match goes to the list of agents instead. `AgentTalk.again` reads the held
window at once, for a call the core no longer knows, and says whether that worked and
which items came. It joins a read under way, and nothing repeats it. Whoever asks has
to watch the talk first: while nothing does, the answer is at once that it didn't work.

`useKeptLine` (`ui/src/linePlace.ts`) brings an agent that shows again back to the line
that was being read, also when more was written or read in front meanwhile. It keeps
the item at the upper edge and how far down that item the edge is, in `Opened`. In a
pane of another width that's a share of the item's height, so there the line is close
and not exact. When the item is gone, or the person was at the end, the agent shows its
end. A press on another agent starts at the end too, and so does one on the same agent's
row while the pane shows another tab. While the agent itself shows, a press on its row
only moves the focus. The
runs of calls the person unfolded are unfolded again (`useUnfolded`), since the line can
be in one of them. The session's own conversation stays while its session is open,
so nothing keeps that for it.

What an agent was asked later (the item kind `asked`) stands where it came, in the
same box (`ui/src/Asked.tsx`), and never looks like the person's own message.
`ui/test/agentTalk.test.ts` and `ui/test/agentview.test.tsx` cover this.

### An agent's row in the conversation

The row of a call that started an agent (`AgentRowView` in `ui/src/Rows.tsx`) finds
the agent by the call's id, with `useAgentOfCall` (`ui/src/agentOfCall.ts`). It then
has the agent's name, mark and state, and a press opens the agent in the pane.

"Finished" comes from the agent's own state wherever that can be had, since a call's
end isn't always its agent's: one that was given more works on after it. When the
connection is lost or the list can't be read, an end that was read stays on the row,
and an agent last seen at work is "Can't tell". A row whose agent was never found has
what its call alone tells, but for a call that's done: "Can't tell" while the list
can't be read or the connection is lost, and neither word nor shape while the first
list is on its way. It has none either while the list is read again for an agent last
seen at work. A list that was read but has no single agent for a call keeps the call's
own "Finished". That's so when the agent has no record, when two agents name the same
call, and when the agent was cut from a list that's too long. An agent's own small file
names its call. Only where it names none, as for an agent started under a name, or can't
be read, is the call found through its result instead, and then there's no agent for it
either when the result shares its line with another's or the record of the agent that made
the call can't be read.

The row has the agents read only while it's in view (`ui/src/inView.ts`) and the pane
doesn't cover the conversation. It draws itself alone, and only when its own agent
changes. What the row and the tab share comes through the context `AgentsHere`
(`ui/src/agentsHere.ts`), not through the views between them. `AgentsShown`
(`ui/src/agentsShown.ts`) holds which agent is opened in each session, so another
session shows what was last opened there, and a press doesn't draw the conversation
again.

In a session's conversation at most one row is marked: the one opened last, an agent's
or an output's, whichever tab the pane shows. An agent opened from the tab's own list
counts too, and an agent's row keeps the mark while the pane shows that list. A file
picked from a row's list in the Output tab counts as that row, or as its agent when the
row is an agent's; the way back to the list opens nothing. After a press in the
session's conversation on an agent's call that no agent can be found for, which opens the
list of agents, no row is marked. Nor is one while the pane is folded, and the mark comes
back with the pane. `AgentsShown` holds that apart from what the pane shows, so neither
the opened agent nor the opened output is let go for it. A row asks for its own mark
(`ui/src/rowMark.ts`), so only the rows whose mark changes are drawn again, and folding
the pane draws no item of the conversation. An agent's conversation in the pane isn't
part of this: its open row stays marked, since the way back from the call's text finds
the row by that mark.

A row opens the pane through `OpenPane` (`ui/src/paneContext.ts`), which `Frame.tsx`
gives: it shows the tab named, and opens a folded pane as the title bar's button
does. The focus goes to All agents. When the pane had to cover the conversation, going
back gives the focus to the row, or to the title bar's button if the row is gone.
`ui/test/agentpane.test.tsx` covers this in the whole page.

## The page's store, not in use yet

`ui/src/store.ts`, `ui/src/kept.ts` and `ui/src/redraws.ts` are there for the
page to move over to, part by part. Nothing the page loads imports the first two, so
the rest of these notes still describes the page.

`store.ts` holds the entries bunki-core's store sends, by key. `Store.apply`
takes a line of the feed whole or, when a conversation keeps more items than
the page has, not at all. What didn't change stays the same object, which is
what `memo` and the two hooks, `useEntry` and `useDerived`, go by. A derived
value is a function declared once, outside the parts that read it, since the
function itself is what the store knows it by. It reads through its `get` alone,
so never the clock: an age is worked out where it's drawn.

The types there repeat the Go types in `core/internal/store`, and
`ui/test/store.test.tsx` reads the Go source and fails when a JSON name or an
`omitempty` differs. A change to a field in `reader.go` or `values.go` changes
`store.ts` with it.

`kept.ts` holds what isn't the feed's to change: the drafts, the ten
conversations opened last, and the messages sent that the feed hasn't brought
yet. `drafts.ts` is still the one the page uses.

`redraws.ts` counts how often each part is drawn. Each item of a conversation, the
working line and the texts of the Output tab count themselves (`useRedrawCount`), but only
the tests switch the count on: nothing in the page calls `countRedraws` yet. Once it does,
a window whose `localStorage` has `bunki.redraws` set to `1` as the page loads counts, and
`window.bunkiRedraws()` gives the counts by part and id.

## The page's side of the feed, not in use yet

`ui/src/feed/` reads the feed that `core-guards.md` describes, for the store above.
Only the tests run it: nothing the page loads imports it.

One hub (`hub.ts`) reads one feed for all of bunki's windows and hands each the entries
it shows. It's made to run in a worker the windows share (`worker.ts`), and each window
talks to it through a `Client` (`client.ts`). `requests.ts` alone knows the two routes
and their refusals.

- The worker reads on while a page is busy, so a long conversation doesn't cost the
  window its feed. In a browser without shared workers the page runs the hub itself. It
  can then be too busy to read, lose the feed after 5 seconds and read everything again.
  Don't move the reading into the page.
- A window looks for a worker under three names, in the same order as every other
  window, so windows that lose theirs meet again. A browser gives bunki-core six
  connections, and three names leave three for requests. A fourth name would take one
  of those.
- A conversation comes in tails, and the client puts it together. The store only ever
  gets a whole one.
- What a window shows stays while it changes workers.
- A broken feed is asked for again at once, then after 1, 2, 4 and 5 seconds. A
  window is told it's lost 10 seconds after the break, or 15 after the last word
  when that's sooner, and never when the feed is back by then.
- Anything that arrives counts as a word from the feed, a part of a line too.
  After 12 seconds of nothing the feed counts as broken, and a worker as gone.
- Each window is asked every 5 seconds whether it's there. One that doesn't answer is
  named to bunki-core as silent, and dropped 30 seconds after its last answer.
- A window can name its workspace by a link, and the entries name the folder. The hub
  compares by the feed's `folders`, and by the window's own name only until the feed has
  said that one's folder. It passes each window the folder of its own workspace. A whole
  line has it when it's known, another line when it's new, so a window keeps the last one
  it was given until a whole line comes without.
- When a line can't be read, or the connection breaks midway, the windows' consoles get
  the name of the error alone: its message can quote the line.
- A window that already shows entries when it comes to a hub, or comes back to one, says
  so with `keeps`. It's sent nothing until the feed has brought what it shows, or for 2
  seconds after bunki-core took the interest, so that its rows don't go and come back.
  A whole line that comes while an interest is on its way counts for it only when its
  `folders` name all the interest's workspaces: one can come of a link's new folder too.
- The first whole line of a new feed is held back in the same way, until everything the
  window had of the sessions still there has come again, or for 2 seconds. Those begin
  once the list no longer says `waiting`: a bunki-core that has just started has niwa's
  sessions still to read, and then conversations, steps and raisers. A page that comes
  back meanwhile waits from its own interest's answer on, since bunki-core reads its
  conversation again.
- bunki-core makes a new credential at each start, and refuses the old one. The windows
  are told `refused` until one of them hands the hub the new one, and then all are
  connected again. `Start.tsx` draws the page anew for a new credential, so the old
  page's client has to be closed (`close`), or it stays in the hub as a window.
- bunki-core knows where a link leads only once it has read niwa's workspaces, which it
  does at its start and for `GET /api/workspaces`, never for a feed. A feed hears of it
  after its next beat. Until then a window that came by a link has the list and its open
  session, and nothing else of its workspace.

`scripts/build.mjs` writes the worker as a file of its own, under a name with its hash,
and puts its address in the page's `bunki-feed-worker` meta element.
`ui/test/hub.test.ts` and `ui/test/feedclient.test.ts` run both sides against
`ui/test/standinfeed.ts`, which follows the core's `reader.go`: a change there changes
the stand-in too. `npm run test:feed` runs both sides in the packaged app
([its notes](desktop-installed-test.md#the-shared-worker-in-the-packaged-app)). It builds the
client with `ui/scripts/settings.mjs`, the settings `build.mjs` uses.

## The question card

A question of the session that bunki-core holds
([how](core-permission-requests.md)) shows as `ui/src/QuestionCard.tsx`, in the
conversation only, after the items and any permission card, with the
session's words in one shaded block per question and bunki's outside them, under "The
session asks, in its own words:". Words
typed for a question that goes away before they're sent, and the sentence that
says a reply failed, stay there until the person closes them or leaves the
conversation. What came of an answer or a Dismiss stays until the next question.
A reply bunki-core refuses as `ended` leaves the card usable while the question
shows: one reading of the session without its wait is enough for that refusal,
and the watch loop's next look, about a second later, can make the same question
answerable again without the page being told.
After a 202 (`not_known`) the card is as after a reply that went, but says that
bunki can't tell yet. Once the conversation has the question's line, whose id is
`request-` and the question's, the card says that the reply went, or that nothing was
sent and why, with the typed words back. A reply dropped that late brings its card back
even under a newer question.
While a question the page can answer shows, the message box says that the session
waits on the person, as it does for a permission card, and the description of "Decline
and send" says that it turns the question down. A session bunki runs itself has no terminal, so what the card says
of a question the page can answer promises none.
`ui/test/question.test.tsx` and `ui/test/questionnotknown.test.tsx` cover the card.
