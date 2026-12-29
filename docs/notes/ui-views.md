# The page's views

Read this before changing the rail, the band, the home view, the conversation, the new-session form, a start's warnings, the question card, or how a card keeps its place and drops stray clicks. The rest about the card is in [core-permission-requests.md](core-permission-requests.md).

## The rail and the band

The rail's list opens with a band, "Waiting on you" (`ui/src/Band.tsx`), then
shows every listed session once: grouped by workspace, each under the session
that dispatched it, or in one flat run (`ui/src/SessionTree.tsx`). `arrange`
in `ui/src/lineage.ts` works out all of it from the list, the lineage answers
and the workspace names, which come from the workspaces document the
new-session form already reads. `needsBand` there is the one rule for what
waits on the person, so a new way of waiting is added there. It takes the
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
`needsBand` once per draw and hands both, as a `Rail`, to the rail and the
home view; the band's `counted` and `empty` say whether the count shows and
whether nothing waits. While the connection is lost the band's state is
`lost`, never `read`, and `arrange` gives no working count: neither the band
nor the home view shows a number or that nothing is waiting, or any tree
but those with an ask that was open when it was lost, whose heading has no
number, while the session list
below the band keeps its rows and their ages. Under the
heading both say "Can't be read: connection lost." (`BAND_LOST`), which is the
heading's hover text in the rail and part of its accessible name in both; the
home view leaves out its counts line, and neither view says "No sessions yet.".
When the connection is lost before any list was read, only the home view says
it: the rail draws no band yet, just its alert. The ordinary words come back
with the next list read that answers.

A tree is a top session and everything drawn under it. Its items are its
harness waits (a Waiting on you session, never one niwa refused a message to),
then its needs, oldest first; a question wait whose `dialog_needs` names an
open need its own session raised in the same tree is merged into that need
and counts once. A koto identity in two trees' answers is drawn once, under
the tree that holds its listed raiser, else the first newest first. The
band draws each tree that has an item, and only those: a read that failed or
left needs unread never draws a tree or takes one out. Each is drawn as a
heading button (the top session's mark,
name, workspace and its number of items), then the tree's lines, "This
session's needs can't be read." (followed by "Update koto to read them."
for `update_koto`) or "Some of this session's needs can't be read.", and,
for an answer with `family_unread`, the plain note "Needs raised after this
session was continued can't be read. Update koto to read them.", then its
items. That note never draws a tree by itself, ends the count or marks the
tree failed: a tree with nothing open is left out or under Turn ended as
any read tree is. A wait item is an entry whose second line, `BandLine` in
`Band.tsx`, says what it waits on ("Permission prompt", "Question",
"Dialog"), who started it ("started by you" or "started by" the session
that dispatched it, left out until the root's lineage has answered) and its
age. A need is drawn by `NeedItem` (`ui/src/NeedItem.tsx`): its kind (Ask,
Action, Check or Review) with its stop mark ("Session is stopped on this" or
"Session isn't stopped on this"), the ask itself (see "An ask, closed and
open"), and one button naming the raiser, its mark word when it's listed, and
its age.
Selecting a heading selects the top session, a wait its session, and a
need its listed raiser, or the top session when the raiser isn't listed.
Under "Turn ended" the band lists the top sessions at their turn whose tree
isn't drawn, uncounted and with nothing gold, each
with the mark its row has, there and in the home view, so a stop with nothing
declared reads Stuck; a
session at its turn under a listed session is in neither. The count is the
number of items, followed by the first ending that holds. While the session
list has `problems`, a session that waits may be missing from it, so the band is
`listShort` and ends in " · incomplete", with "Some sessions may be missing."
as its sentence (`LIST_SHORT` in `Band.tsx`), before the needs have answered
too. In a window with a workspace, a problem whose subject is another
workspace's folder neither counts nor shows in the list; one about niwa,
bunki-core, a session or the window's own workspace does both. `concerns` in
`lineage.ts` is the one rule for the text and the count. A page with
no window workspace shows and counts them all, and a window that has yet to
choose one shows them all. While the list is short, the heading
doesn't say that a listed session's questions can't be read, are still being
read or may be old; only a drawn tree's own line does, for a read that failed or left some out. With a
whole list the ending is one of three (`TROUBLES`): " · incomplete" while any
tree failed or left needs unread, " · reading" while any tree's first read is
still going, and " · may be old" while any tree's answer is held slow. The ending's full sentence is the
heading's hover text and part of its accessible name. The heading keeps one
line and ends in an ellipsis when it's too long, so while there's a count the
rows below don't move as an ending comes or goes: each ending has to fit 240 px
with a count of 12, the rail's room beside a 15 px scrollbar, and the widest
take 238. With no count, the sentence under the heading takes a second line (16
px) in the rail for "reading" and "may be old", and beside a scrollbar for
"incomplete", and what's below moves by it. A tree
whose read is only slow gets no line of its own. Until every top session's
needs have answered once, or are known to be slow, the band says "Reading
needs..." and shows no count. With nothing to count it shows no count either,
never a 0: with the list whole and every tree read it says that nothing waits,
and otherwise the ending's sentence. A window with a workspace says "Nothing in
this workspace is waiting on you on this computer." (`BAND_EMPTY_HERE`), since
it doesn't list another workspace's sessions, which may be waiting; a page with
no window workspace, which lists every session, says "Nothing on this computer
is waiting on you." (`BAND_EMPTY`). A window that has yet to choose a workspace,
or whose workspace niwa no longer lists, says nothing of what waits: its band
holds only "Choose a workspace to see what's waiting on you." (`BAND_CHOOSE`,
`whileChoosing`), with no count, and the chooser takes the home view's place. The band and the home view both take the line from
`bandSentence`. In the rail both take two lines, where `BAND_LOST` and
`LIST_SHORT`'s sentence take one, so the session list below moves by a line (16
px) as one of those takes the place of the other. The rail's band reads no
conversations: the permission card and the hand-off notice show in the home
view and the conversation.
`ui/test/band.test.tsx` covers the drawing. Every tree node with children has
a toggle that collapses and expands its whole subtree; a collapsed row shows
"+N" for the sessions hidden below it, a collapsed row that hides the
selected session is marked (`holds-selected`, a dashed edge, and its count's
title says so), and the collapsed set is kept while
the page runs, not stored. Siblings come newest first, the order `arrange`
takes as its `order` argument (`newestFirst`), so a sort key can replace it
without touching the tree; the band stays newest first whatever the order. A
link counts only between two listed sessions of one workspace root, lists
nest at most 100 deep (`MAX_NESTING`), and deeper rows stay in the hundredth
list with their true `aria-level`. A generation steps in by 14px on `.task-children`
and 8px on its items; from the third nested list on only by the 8px, and from
the fifth not at all, so a deep name keeps its room. The test fails if another
rule adds to them. The
Tree or Flat choice is kept in the
window's `localStorage` under `bunki.rail.view` (`ui/src/railView.ts`); only
the exact value `flat` reads as Flat. `ui/test/rail.test.tsx` covers these.

## An ask, closed and open

`OpenAsk` (`ui/src/OpenAsk.tsx`) draws one ask, in the band and the home view
alike. It takes the ask's identity, the need, its state and what to do on an
answer, and reads no list, selection or timer. Nothing calls `onAnswer` yet:
answering is bunki#186, and until then the open ask has no control that answers
or looks like it does.

Closed, it's two lines: what the ask needs, a button that opens it, and koto's
question. The first line is there from the first draw, one line high and cut
with an ellipsis, so nothing below moves when the content arrives. Until then,
or when there's none, it says so: "Reading the details", "No details came with
this ask", "The details couldn't be read" or "bunki can't show the details of
this ask". A content that doesn't say what's needed leads with its label, and
one without that with "Details". It opens in every case. The question is always
koto's own text, for the same reason; the content's shows in the open ask, as
"Question in full", only when it differs.

Open, it adds the background, the problem, the command with a Copy button, the
possible answers with their reasons, what waits on the answer, and
`/shirabe:pending` with a Copy button, which is what to type in the session
that asked. All of it is koto's text as bunki-core escaped and cut it, put in
as text, so Markdown, HTML and links show as characters. A command comes whole
or not at all (`command_withheld`), and Copy copies the string that's drawn.

What a person did to an ask, that it's open, shown whole or copied, is kept by
koto's identity in `useAskStates` (`ui/src/askStates.ts`), which the view calls
and not a row. The rail and the home view each keep their own. An ask that
moves to another session's tree is drawn afresh there: it's still open and says
the same, but focus and scroll place may not follow. One whose top session
leaves the list goes with it.

An open ask doesn't go because a read failed. A partial read is put together
with the answer before it (`ui/src/needsPoll.ts`): an ask it leaves out stays
as that answer had it, marked `unchecked`, and a new one is added. An answer
held slow is marked the same; a failed read keeps the whole last answer. The
poller can't tell an open ask from a closed one, so while koto can't read a
tree whole, a closed ask settled elsewhere stays listed too. While the
connection to bunki-core is lost, or a session that has just started hasn't
answered yet, the band shows no tree but those with an ask that was open then,
and only that ask, even once it's closed (`useShownTrees`), with no number in
the tree's heading. While the connection is lost its raiser reads Can't tell and it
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

## The window and the new-session form

The window is a top bar over two regions, the rail and the main area, which
takes all the width the rail leaves (`ui/src/App.tsx`); the empty third
column is still in the markup, with `display: none`. The window itself never
scrolls: each region scrolls on its own, but for the main area while a
conversation shows, whose own column scrolls then, or on a low window the whole
conversation. Each is positioned (`.column`
in `ui/src/styles.css`), so a box drawn out of the flow in it, such as the
rail's hidden mark words, stays inside it. A box laid out against the window
instead makes the window as tall as the region's content, and a scroll that
reaches the region's end runs on until the window is empty.
`ui/test/scrollend.test.tsx` checks every region holds what it draws: the
rail with its band in both views, the home view, and a conversation with its
tool calls hidden and shown. The top bar also names
the window's workspace and, in the app, has "New window", which opens a
window on the chooser. While the window chooses its workspace the main area
shows the chooser instead of the home view or a conversation. The main area
otherwise shows
one of three views: the home view (`ui/src/Home.tsx`) when no session is
selected and the new-session form is closed, a session's conversation, or the
form (`ui/src/NewTask.tsx`), opened by the rail's "New session" button or the
home view's. A start niwa answers hides the form at once, as it always has,
and shows the new session (or the home view, when the answer names none)
with the form's "Started. The session shows in the list in a moment." over
it (`startedNotice` in `App.tsx`), until a read of that session holds more
items than the first read after the start, or the person goes elsewhere;
with no session named it stays until the person moves, and a start in
another workspace shows in that workspace's window only, with the same notice.
When the person has left the form for a session or the home view before the
answer comes (`movedOn` in `App.tsx`), the page keeps that view and the new
session is only listed; a start that names no session still shows its notice
there. A start handed over from another window always opens its session.

## A workspace niwa can't read

niwa's session list gives a workspace it couldn't read one of three states, and
bunki-core puts a problem naming the workspace in the task list for each. None
of its sessions are listed then. A window on that workspace shows:

| niwa's state | The line in the list |
|--------------|----------------------|
| `root-unreadable` | "niwa can't open this workspace's folder, so its sessions aren't listed. They're still there." |
| `mid-refresh` | "niwa's refresh of this workspace stopped partway, so its sessions aren't listed. They're still there." |
| `sessions-unreadable` | "this workspace's sessions are unreadable: niwa couldn't read its session records" |

The line has `role="status"`. With each, the band's heading ends in "incomplete" and the sentence is "Some
sessions may be missing.", never that nothing waits. A window on another
workspace says nothing of it.

`GET /api/workspaces` leaves out a workspace in the first two states just as it
leaves out one that's gone, so that answer alone can't say which. `ui/src/unread.ts`
puts it together with the task list, which can. The two answers come in either
order, so a window calls its workspace gone, and shows the chooser, only once a
task list asked for after the workspaces arrived came from niwa and has no
problem naming it. When the workspaces lack the window's, or there are none, the
page asks for that list at once rather than at its next refresh. When a problem
ends for a workspace the answer lacks, the page reads the workspaces again, so
an open window comes right without a restart. A task list niwa didn't give (a
problem about niwa or bunki-core) neither calls a workspace gone nor ends a
problem. A list can join a listing already under way, so a workspace that drops
out during that listing can be called gone until the next one.

With no workspace niwa can read, the chooser and the form say "niwa lists no
workspace it can read right now." (`UNREAD_WORKSPACES`) rather than that there
are none, and that they're reading until a list has told which. They say the
first too once a list asked for since has failed.

The open form never changes its workspace by itself (`presetFor` in
`NewTask.tsx`). When the window's workspace reads again it's chosen the next
time the form opens, unless the person has picked or made one. A picked
workspace that a read leaves out stays chosen, marked "not in niwa's list now".
While it's out of the list Start can't be pressed and the form says why
(`cannotStart`): the session list's own words when niwa can't read it, else that
it isn't in niwa's list now. One that's listed though niwa can't read its session
records takes a start, as bunki-core does. While the chosen workspace is missing
or has a problem, opening the form reads the workspaces again, and so does the
session list of each of the timer's turns while it's open, one read at a time. A
turn's read that fails, or that finds niwa couldn't list its workspaces, leaves
the form as it is, and the next turn makes another. A list asked for over a
workspaces document starts none, however long it takes, or the two would go
round without a pause. An answer older than one already taken is dropped
(`readWorkspaces`). The Run as choice is the person's too: a read never changes
it, though the form shows, and sends, Plain request in a workspace that doesn't
offer it.

A session open when its workspace drops out keeps its conversation and its
draft. Its conversation read gets a 503 then, and the window doesn't add "bunki
isn't responding.", since the list already says what's wrong. A page with no
window workspace can't tell whose session the read failed for, so it says both.
A removed session's conversation stays "no longer listed" while only another
workspace can't be read. `ui/test/unread.test.tsx` covers the three states in
the window, the order of the answers, the chooser and the form; the band's words
while a window chooses are in `ui/test/window.test.tsx`.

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
warnings over the home view, in that load only, until the next such start.

## The home view and the conversation

The home view takes its count of working sessions and
its trees, items, lines and Turn ended from the `Rail` the band draws, so
it draws what the band does, but for an ask kept open while the band has no
tree, which each view keeps by itself; its counts line reads "N working · M waiting on
you", with the band's ending and its sentence as hover text, and without the
"waiting on you" part until the needs have answered, or while nothing was found
and the list or some tree isn't read. A short list with no session reads
"0 working · incomplete" rather than "No sessions yet.". This line may wrap in
a narrow window. It reads the conversation of each waiting session and each Turn ended session on the page's 5-second timer,
once the band has settled, one read at a time and those with no answer yet
first, since bunki-core answers 503 to a conversation read past its two
slots (`useConversations` in `Home.tsx`): a session with a permission request bunki holds
shows its `PermissionCard` in place under its item, answerable there, any
other wait shows its hand-off notice, and a session under Turn ended shows
the last line with words of its last closing
message (`closingLine` in `Home.tsx`), as plain text: `lastLineText` in
`ui/src/markdown.tsx` reads the message with the conversation's own Markdown
reader and takes the text of its last block with words, so no Markdown mark
shows (a table row's cells are joined with a middle dot, a code block gives
its last line of code). It shows no line when an `omitted` item comes after that
message. In the conversation that item is a plain notice, in the `notice` class
and with no role, saying something is left out there. A conversation opens with its tool
calls hidden: one control above the items, and Ctrl+O on Linux and macOS
alike (`TOOLS_SHORTCUT` in `ui/src/Conversation.tsx`), shows and hides the
lines of tool calls, never the permission card, the question card or the
hand-off notice, and a conversation opened again starts hidden; `ui/test/tools.test.tsx` covers it.
A conversation reads oldest first, as a chat does, with no setting and no other
order. The header, its notices and the tool-call control stay at the top and the
message box at the bottom. The notice a refused or unclear removal leaves is one
of them: the top part scrolls when it's too tall, and the page scrolls it to the
notice when that comes (`showNotice` in `ui/src/Conversation.tsx`). Between them a column scrolls by itself
(`.conversation-column`, a Tab stop named by the session's name, so the keys that
scroll reach it): Earlier
messages, the items with the latest last, an empty place for messages the page
draws itself (`.conversation-own`), then the permission card, the question card
or the hand-off notice. The main region never scrolls while a conversation
shows: the header takes at most 30 percent of the conversation's height, the box 50,
and a notice of a start over it 40 percent of the main area, and each scrolls when it
needs more. A conversation shorter than the column stands at its lower end, over the
box.
The page decides itself what the column shows (`useReadingPlace` in
`ui/src/conversationOrder.ts`, with `overflow-anchor: none` on the column), after
every commit and whenever the column or what it holds changes size. A
conversation opens at its end and follows it: new items show there. A scroll up,
of half a pixel or more, stops that, and the first item in view then stays where it is, whatever arrives,
loads or goes above or below it. When the column's width changes, a long item cut by
the upper edge breaks its lines anew over the edge too. So then the first item or
card whose top is in view stays instead, or, when one item fills the view, the line
at the upper edge does. At the same width the cut item stays, so what's opened in it
opens downward from what was pressed. A scroll back to the end starts it again, and so
do a message that leaves the box and the button that shows over the column's lower
edge while the end is out of view. That button says "Newest messages", or
"Waiting on you" while a card out of view waits for an answer, and then goes to
the start of a card the person hasn't seen yet. It says that at the end too, when a
request came above a question whose buttons kept their place. In a column too low for both, it
doesn't show once a waiting card stands in the upper half, whose words it would
cover. A column the browser itself scrolled back, since what it holds got shorter,
counts as neither.
While the view follows the end, a card in it keeps its buttons where they are on
the screen as items arrive above it or its own text grows. One whose buttons
aren't in view keeps its start instead, and one taller than the column shows from
its start.
On a low window there's no room for three parts, so the header, the column and the box
scroll as one, `section.conversation`, and the box doesn't stay in place. A window is
low under 640 pixels high when it's narrower than 900, and under 560 otherwise. One
media query in `ui/src/styles.css` says so and nothing else does: `scrollerOf` in
`ui/src/conversationOrder.ts` asks the column's style what scrolls. All of the above
holds there too, with the end where the column's end meets the lower edge and the box
after it. The field with the focus stays where it is as long as it's in view, and what
arrives goes up from there: a card that comes isn't scrolled to, and "Waiting on you"
shows once its buttons are out of view. Without the focus in a field, the box stays
once the person has scrolled on to it. As the window gets lower or higher, either goes
with its lower edge. A short conversation still fills the window, so
what arrives takes up its empty room first. That button stands on a strip over the
whole lower edge, 2.5rem high. What's under the strip counts as out of view whether
the strip shows or not, and `scroll-padding-bottom` keeps what Tab reaches and the line
being typed clear of it, so the two heights go together. As a window gets low or stops
being low, the end stays the end, and else the first item whose start is in view keeps
its distance from the upper edge.
In a narrow window a card's two buttons stand one over the other, the first on top, so
that they don't stick out and scroll the column sideways.
In the message box everything that comes and goes stands over the field: the line
that says to answer above, the held message, the warnings, what came of the last
send and the choice of how to send. So the box grows upward, and the field and
Send keep their places. On a low window that part gets less room and scrolls,
showing its end, where the choice is; while the choice shows there, the field's
"Message" caption gives it its line and stays for screen readers only. Tab goes
from the choice to the field to Send, whose description names the chosen way.
A switched session opens at its end. `ui/test/order.test.tsx`,
`ui/test/refresh.test.tsx`, `ui/test/boxplace.test.tsx` and the reading-position
cases in `ui/test/earlier.test.tsx` cover it, over the made-up layout in
`ui/test/column.ts`.
A permission card or a question never takes a click or a key press meant for
what was there before (`CardPlace` in `ui/src/cardPlace.tsx`, around a
permission card in the conversation and the home view alike, and around each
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
home view turns the browser's own scroll anchoring off, as the conversation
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
The Remove prompt's cover relies on `CardPlace` dropping presses for the first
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
button named "bunki, home"), Esc pressed outside a field, and a second click
on the selected session each go home. Leaving a session keeps what was typed
and not sent in its message box until the page is loaded again or its
credential is refused, as after a bunki-core restart: `App.tsx` holds every
session's draft (`drafts.ts`), and the box, drawn anew for each session, reads
its own. A draft is the text, whether its send is still unanswered, and the
warnings that belong to the text, such as why bunki handed it back. So the text
comes back with them, and a session opened again during its send doesn't offer
the text a second time. Emptying the box drops its warnings, and so does
pressing Send, which the person does having read them: a send that then fails
puts its own there. A warning that the message may have arrived is the
exception (`mayHaveArrived` in `MessageBox.tsx`): an unreadable answer, or a
refusal or handed-back message with `may_have_arrived`. It stays through Send,
above the next refusal, because that refusal's "wasn't sent" is only about the
last try. When both say the same sentence, only the last one shows. When the
text is held it leaves the box with it (`heldWarnings` in `drafts.ts`), and
comes back with it when the person withdraws the message or niwa refuses it.
bunki-core can keep two messages of a session, and joins returned texts under a
new id, so the page finds a held warning by its text (`warningsWith`), not by
the id. It goes once the page sees the text delivered; after a delivery the page
didn't see, only the same text held again brings it back. Emptying the box drops
only the warnings in the box, not a held text's. Both kinds go, as every draft
does, when the page is loaded again: a message held before that comes back
without its warning.
After emptying the box nothing on the page says so any more, though niwa's
`wake-unconfirmed` can mean the message still arrives when the session next
starts. Answers write to the draft of the session they were asked
for, whichever is open; `ui/test/drafts.test.tsx` covers that. The choice
between holding and interrupting, and notices about a message that left the
box, go with the view. The form stays mounted while another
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

The message box, and that row, take a held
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

## The page's store, not in use yet

`ui/src/store.ts`, `ui/src/kept.ts` and `ui/src/redraws.ts` are there for the
page to move over to, part by part. Nothing the page loads imports them, so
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

`redraws.ts` counts how often each part is drawn, when the window's
`localStorage` has `bunki.redraws` set to `1` as the page loads.
`window.bunkiRedraws()` then gives the counts by part and id.

## The question card

A question of the session that bunki-core holds
([how](core-permission-requests.md)) shows as `ui/src/QuestionCard.tsx`, in the
conversation only, after the items and any permission card, with the
session's words in one shaded block per question and bunki's outside them. Words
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
While a question the page can answer shows, the message box says to answer it in
the card above, as it does for a permission card, and while the session is
Waiting on you also that "Decline and send" turns it down. A session bunki runs itself has no terminal, so what the card says
of a question the page can answer promises none.
`ui/test/question.test.tsx` and `ui/test/questionnotknown.test.tsx` cover the card.
