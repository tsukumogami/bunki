# What a person can do in the window

This is the list of what a person can see and do in bunki's window on a niwa session, whoever
started the session. Each entry names what proves it still works. Look here before you change
the window: whatever is listed has to keep working, or its entry has to change with it.

Continuous integration checks the list on every pull request, with
`go run ./core/tools/windowlist`. It fails when an entry has no proof, when a test an entry
names is gone, always skipped or run by no step, and when such a test has changed since
somebody last read it against the entry. The check has a step of its own, "Window list", in a
job that waits for no other, and fails when that step has moved elsewhere.

## How to change an entry

An entry is a heading holding its id, then a sentence or two saying what a person can do, then
its proofs. The id stays the same when the wording changes. The wording says what a person can
do, not how it looks. A proof is one of three:

- A `test:` line names an automated test by its file and its name as written there. The 12
  digits at the end stand for that one test's source. A test that draws one part of the page
  alone gives it what it needs, so it doesn't show that the page hands it that; name a test of
  the whole page as well.
- A `hand:` line says what is done with the real tools, what counts as a pass, and what hosted
  tests can't show. An entry has one at most. A release is refused until each has
  passed, or its failure is waived, in `docs/window-hand-run.md`, which an agent session writes
  by running `scripts/hand-run.sh`. A version tag pushed by hand is held to it too.
- An `eye:` line says why only a person looking can tell. It never holds up a release, and
  never stands beside a `hand:` line.

When you change a listed test, the check fails and shows the entry. If a person can still do
exactly what the entry says, run `go run ./core/tools/windowlist -refresh`, which writes the new
digits and nothing else. If what they can do has changed, first reword the entry to say what a
person does now, then run the same command. Commit the list with your change.

A new thing the window offers gets an entry of its own, with 12 zeros after each test's name
until the refresh fills them in. To retire an entry, delete it in the pull request that takes
the behaviour away, and say why in that pull request's description.

## What the check can't notice

Whoever writes or reviews a change has to watch for these:

- A behaviour that changed while its test still passes.
- A new thing the window offers that nobody listed.
- A change in a helper that a listed test calls, or a skip made there. The digits cover the
  test's own lines alone.
- A test that never really runs, because a condition or a list outside its own lines ends it
  early or leaves it nothing to go through. A list that loses only some of its rows isn't
  noticed either.
- A workflow that starts for fewer changes, through a path filter under `on:`, or a `GOFLAGS`
  that narrows which tests run.
- A `shell:` that hides a test's failure, such as `bash {0} || true`, on the step that runs the
  test or in the defaults it gets its shell from.
- Digits refreshed without rewording an entry that needed it.
- An entry deleted together with its test.
- One change to `ci.yml` that takes this check's own step out and also skips the `core` job,
  itself or through the `page` job it waits for. The test that would notice the missing step is in
  `core`, so on that pull request it goes unnoticed.

## Opening the app

### open-to-sessions

Start bunki as any other app is started, with the tools it needs in place, and it opens on the
sessions its workspace already has. With none, it says so.

- test: `desktop/test/installed.test.mjs` "the installed app finds the toolkit, shows the task list and leaves nothing behind" e38a51b6c63a
- test: `desktop/test/installed.test.mjs` "a healthy install whose niwa lists no tasks shows bunki-core's empty list" 29b1191a7459

### open-the-start-link

Open the link bunki-core printed in a browser, and that tab is signed in, one that already shows
bunki too. When the link was already used in another window of the same browser, this one opens by
itself once that window's sign-in is there.

- test: `ui/test/startlink.test.tsx` "a tab opened with the start link signs in as it loads, and once bunki has started again a new link opened there signs it in" d50b532f1ae3
- test: `ui/test/session.test.tsx` "page: after bunki started again, its new link opened in the old tab signs the tab in" b8c9175ed2ee
- test: `ui/test/session.test.tsx` "page: a second link opened while the first one's exchange runs signs the tab in, and stays when the first ${what} later" a685dc81977d
- test: `ui/test/session.test.tsx` "page: a window whose link was already used takes the sign-in another window stored during the exchange" 0dbd2705f221
- test: `ui/test/session.test.tsx` "page: a window whose link was already used takes the sign-in another window stores later, and never one it was refused with" afecc3d0e2b2

### told-what-to-install

When a tool bunki needs is missing, too old or couldn't be checked, or the shirabe plugin is
missing, read which one it is and the command, or the page, that puts it right, as bunki starts, or
in an open window once a later check finds it, where no session can be started until then. As bunki
starts it also says what it found, and once that's fixed, checking again, in either place, goes on
without starting bunki anew, except in an open window when the tool is now in a folder made since
bunki started. Over an open conversation in a low window, that part scrolls, so Send stays in view.

- test: `desktop/test/installed.test.mjs` "in the smallest window the setup band gives way to an open conversation and Send shows whole, and a band with room doesn't scroll" e47bf2235803
- test: `ui/test/setup.test.tsx` "with a failing item, the new-task control and the new-task form aren't in the document, in the rail, Overview or the chooser" 02fcf486f873
- test: `ui/test/setup.test.tsx` "Check again on the band reads the workspaces again: the band goes, and the form comes back with what was typed" 1fc787dfaf8b
- test: `desktop/test/installed.test.mjs` "with niwa missing and koto too old, the installed app shows the tool check and starts nothing" 88b5756e4a8c
- test: `desktop/test/installed.test.mjs` "with every tool fine but no shirabe plugin, the installed app names the plugin and starts nothing" 7b77a22b135e
- test: `desktop/test/installed.test.mjs` "Check again on the tool-check page finds niwa put in ~/.niwa/bin and opens the session list with one bunki-core" e6529b17fc78
- test: `ui/test/setup.test.tsx` "with a failing item, the setup band shows its sentence and its fix as selectable text, under the top bar" 5b501045f4b2
- test: `ui/test/setup.test.tsx` "a window opened later asks for one check as it opens and draws what it found" 03f70d86ea52
- test: `desktop/test/installed.test.mjs` "Check again on the band says when it found the same answer, and clears the band once Claude Code is signed in, with no restart" 6024b27ce892
- test: `desktop/test/toolcheck.test.mjs` "an unreadable version says why" 44f4e19ecd66
- test: `desktop/test/toolcheck.test.mjs` "the setup line names each failing item by one of the six item ids, none twice, inside bunki-core's limits" 8a1881747fae
- test: `core/cmd/bunki-core/setup_test.go` "TestSetupSecondLineTurnsARefusedStartIntoAnAcceptedOne" 0ddffdf93bb7
- test: `core/internal/appenv/appenv_test.go` "TestResolveKeepsOnlyExistingDirectories" 6461f866cfcb
- test: `ui/test/handedon.test.tsx` "a page opened with no start code asks the app for one check as it opens, and one opened with the code asks for none" ba542a576cf7

### told-to-sign-in

When Claude Code looks signed out, read that in the window with the command that signs in, and
go on using bunki meanwhile. Checking again after signing in clears it, with no restart.

- test: `desktop/test/installed.test.mjs` "with Claude Code signed out, the window keeps the task list, shows the sign-in band and still starts a session" f0bffb0bec62
- test: `desktop/test/installed.test.mjs` "Check again on the band says when it found the same answer, and clears the band once Claude Code is signed in, with no restart" 6024b27ce892
- test: `ui/test/setup.test.tsx` "signed out, the window still offers New session and Make a workspace, and a start that fails shows its own error" 8f9dd3d22fc7

### told-why-it-stopped

When bunki can't start, the part of it that reads sessions stops while it's open, or the link its
page was opened with no longer works, the window says what happened in place of an empty or frozen
list. Opened while the bunki closed just before is still cleaning up, it says that, and to try
again in a few seconds.

- test: `ui/test/session.test.tsx` "page: a spent code with no working credential says the link was used" 3fec81f33a7c
- test: `desktop/test/installed.test.mjs` "a bunki-core that exits 3 shows the stopped-core page with the status and its last error line as text" 3066d85e7dc0
- test: `desktop/test/installed.test.mjs` "a bunki-core killed while the task list shows is replaced by the stopped-core page" b150d63c2b3d
- test: `desktop/test/installed.test.mjs` "with port 7471 taken, the app says the port is busy and leaves nothing running" f78bb86dd5a8
- test: `core/internal/api/api_test.go` "TestExchange" 9eb40265db92
- test: `desktop/test/core.test.mjs` "an earlier bunki-core still cleaning up is told apart from a data folder in use" 6f49f504bab4
- test: `desktop/test/corestopped.test.mjs` "a start during an earlier bunki-core's clean-up says bunki is still cleaning up, with no error line" 0ea5c3b46ed2
- test: `core/cmd/bunki-core/cleaningstart_test.go` "TestStartDuringACleanupSaysSo" 26a671f62770

### told-what-quitting-waits-for

Quit bunki while niwa is still cleaning up a workspace, and if that takes more than a moment, a
window says what bunki waits for. Closing that window or quitting again doesn't cut the clean-up
short, and starting bunki again opens it again. bunki closes by itself once niwa is done, or after
about 12 seconds if niwa still isn't.

- test: `desktop/test/quit.test.mjs` "a second and a third quit end at the clean-up's limit when bunki-core says ${when} that it waits for niwa, and never exits" fabf55607f0a
- test: `desktop/test/installed.test.mjs` "a quit during niwa's clean-up says what bunki waits for, and closing that window doesn't cut it short" 233a03aa7636
- test: `desktop/test/installed.test.mjs` "a second launch during niwa's clean-up opens the closed waiting window again, starts no second bunki-core and doesn't hold up the quit" 164a58f340dd
- test: `desktop/test/core.test.mjs` "a bunki-core still waiting for niwa at the clean-up's limit is killed, and no sooner" 38a989ac6b34

### reopen-running-app

Start bunki again while it's running, and the window already open comes forward, out of
minimized too. No second copy starts.

- test: `desktop/test/installed.test.mjs` "a second launch over the task list brings the first window forward and starts no second bunki-core" 9c566eff457b

## Windows and moving around

### choose-workspace

Pick which workspace a window shows. The next start opens on the workspaces whose windows were open
when bunki quit, or on the last one picked when none was, and asks again when niwa no longer has
one. A workspace registered through a symbolic link is one choice, named by the folder the link
leads to, and a window saved under the link opens on it.

- test: `desktop/test/installed.test.mjs` "the first start asks which workspace the window shows, and the next start opens on it without asking" 1d801c4414bb
- test: `desktop/test/installed.test.mjs` "a window whose workspace niwa no longer lists opens on the chooser, saying so, and the record waits for a pick" 8c6bb3fc6dd4
- test: `desktop/test/installed.test.mjs` "a window saved under a link to its workspace signs in, and opens on the folder with its sessions" 5bc9340f5ffc
- test: `ui/test/window.test.tsx` "a window with no workspace shows the chooser, and a pick shows that workspace" ab466f561bec
- test: `desktop/test/windows.test.mjs` "a start opens the open windows, else the default, else a chooser" bf5f2072d0da
- test: `desktop/test/windows.test.mjs` "a pick in a chooser sets the default; a load doesn't" 58d1b9d4fa6c

### open-the-workspaces

Open the list of workspaces from any screen: by All workspaces in the menu under the workspace's
name in the title bar, or by Workspaces in the list's menu and in the bar of icons. The name says
the whole of itself and its folder on resting the pointer on it. A window without a workspace shows
the list by itself. The list is read as it opens and again every few seconds while it shows, so a
workspace made elsewhere comes by itself, also in the choice of the new-session form. If it couldn't
be read, or lacks the window's own workspace, it's read again every few seconds on any screen until
it's right. Coming back to the window reads it once, so a workspace renamed in a terminal has its new
name in the title bar. When the window's last session leaves the list, it's read once too, so a window
whose workspace has gone says so by itself; one that had no sessions says so on coming back to it, or
once the menu, the form or this screen opens. A page that's hidden, or has had no input and no focus
for five minutes, stops reading and starts again at once when a person is back.

- test: `ui/test/workspacereads.test.tsx` "a window says without a press that niwa no longer lists its workspace, once the sessions have left the list" 891c9491a013
- test: `ui/test/workspacereads.test.tsx` "the last session of a workspace that's still listed has the workspaces read once, and nothing on the screen changes" 90234bd7cb8a
- test: `ui/test/workspacereads.test.tsx` "an empty list that came with a problem doesn't have the workspaces read, and the first good one after it does" e2eff47f0a08
- test: `ui/test/workspacereads.test.tsx` "when the read after the last session fails, the page tries again by itself" 2239508d505f
- test: `ui/test/workspacereads.test.tsx` "a hidden window whose sessions have gone reads the workspaces only once it's in sight, and once" e52e755dc00c
- test: `ui/test/workspacereads.test.tsx` "a read that was out when the last session went is followed by another" 1a0d3afd0e90
- test: `ui/test/workspacereads.test.tsx` "a window that changes to a workspace with no sessions reads nothing for that" e802a8afcfbf
- test: `ui/test/workspacereads.test.tsx` "sessions that come back while the window is hidden leave no read owed" f62747c55f12
- test: `ui/test/workspacereads.test.tsx` "the read made for a workspace that can be read again waits while the window is hidden, and rests as any other once it failed" b5137be5da3d
- test: `ui/test/workspacereads.test.tsx` "a workspace that can't be read once more, and then can, has the workspaces read again each time" 611abd6809ca
- test: `ui/test/workspacereads.test.tsx` "the read made for a workspace that can be read again leaves the open form too when it finds niwa not ready" 0931cba64da7
- test: `ui/test/window.test.tsx` "a window whose workspace has gone says to choose another only while niwa lists one" 83c0ae5e8964
- test: `ui/test/workspacereads.test.tsx` "the open form reads the workspaces every few seconds, and at once as it opens after a while, and one made elsewhere can be chosen" 6ad19bb24303
- test: `ui/test/workspacereads.test.tsx` "a read nobody asked for that finds niwa not ready leaves the open form as it is, and is made again" 86a649736477
- test: `ui/test/workspacereads.test.tsx` "after a read that brought no list the workspaces are read every few seconds on any screen, until one does" b91883bfe613
- test: `ui/test/workspacereads.test.tsx` "a window with no workspace whose first read failed shows the workspaces by itself" e5b4748891aa
- test: `ui/test/workspacereads.test.tsx` "while niwa doesn't list the window's workspace they're read on any screen, and the window is right by itself once it's back" 1532404adbca
- test: `ui/test/workspacereads.test.tsx` "coming back to the window reads the workspaces once, unless they were read just now, and a rename shows" 9b9cff392300
- test: `ui/test/workspacereads.test.tsx` "a window with nothing wrong reads no workspaces in ten minutes, whatever is pressed in it" be24446e9e47
- test: `ui/test/workspacereads.test.tsx` "a hidden window reads no workspaces, whatever is wrong or open" 996c8cc564ec
- test: `ui/test/workspaces.test.tsx` "${kind} says that the workspaces couldn't be read, and Workspaces reads them again at once" 751333c5ee8a
- test: `ui/test/workspacereads.test.tsx` "one read is out at a time, whatever is opened meanwhile" bc782fb0090d
- test: `ui/test/workspacereads.test.tsx` "a read that ends while the page is hidden starts no other, until the page is in sight" 4519f83dea63
- test: `ui/test/workspacereads.test.tsx` "the open form reads no more often while its workspace is missing" 8773e7e18a9c
- test: `ui/test/workspacereads.test.tsx` "the reads go on after the clock was set back" c60601ff02f5
- test: `ui/test/workspacereads.test.tsx` "after a failed read the menu and the screen say the page tries again by itself, and it does" 438045dedb11
- test: `ui/test/workspacereads.test.tsx` "the Workspaces screen reads them every few seconds, and a workspace made elsewhere comes by itself" 34c1d2f4eb28
- test: `ui/test/workspacereads.test.tsx` "the reads go on in a window that's in sight without the focus" ed5dd919aa80
- test: `ui/test/workspacereads.test.tsx` "the reads stop while the page is hidden, and start again at once when it's in sight" 4a8f808fe06e
- test: `ui/test/workspacereads.test.tsx` "the reads stop five minutes after the last input or focus, and start again at once with either" 96e3e4bd9a24
- test: `ui/test/workspaces.test.tsx` "the title bar's workspace is a button with an arrow that opens a menu, its name whole in its tooltip, and the menu leads to the screen" 5a66cdd614b5
- test: `ui/test/workspaces.test.tsx` "the list's menu and the icon bar have Workspaces right after Overview, marked while the screen shows" 0d10e75812a1
- test: `ui/test/workspaces.test.tsx` "the screen reads the workspaces again as it's opened, and says while it has read none yet" 2529d1de619b

### change-the-workspace

Change the window to another workspace, in the menu under the workspace's name or on the Workspaces
screen, and see which one it shows. The menu closes on Escape, on a press elsewhere and when the
window loses the focus, and the arrow keys move in it. Two workspaces with one name
show their folders, and every one says its folder on resting the pointer on it. Choosing the one the
window shows only closes the menu; on the screen it goes to the summary of its sessions. The window stays where it is on the screen. What
was being written, to a session or for a new one, is still there on coming back to its workspace,
and none of it is sent or moved; a message niwa refused meanwhile says so then. Nothing of one
workspace shows under another's name, however late its answer comes. From the screen a new
workspace can be made once the list has been read or the read has failed, unless something bunki
needs is missing: the way there opens the new-session form, with its button for that in sight where
the list has been read.

- test: `ui/test/workspacereads.test.tsx` "choosing the window's own workspace in the menu only closes it" 7f2484591c8f
- test: `ui/test/workspacereads.test.tsx` "an entry takes a press at once in a menu the person has just opened, by pointer or by key" 2e6b25eb3a2c
- test: `ui/test/workspacereads.test.tsx` "a double-click on the name opens no window and changes no workspace" 396b5187561b
- test: `ui/test/pane.test.tsx` "Escape closes the title bar's menu before it goes back from the enlarged pane" d645648d3ce3
- test: `ui/test/pane.test.tsx` "Escape closes the title bar's menu alone, with the conversation expanded and under a list laid over it" a9c3e1adc7ed
- test: `ui/test/workspacereads.test.tsx` "a list that comes late to an open menu takes no press where it puts the entries, for a moment" cb5212a9eef7
- test: `ui/test/workspacereads.test.tsx` "a workspace that's gone, and an empty list, are said once and stand through the reads" 44ae2813160c
- test: `ui/test/workspacemenu.test.tsx` "the menu has the workspaces with the window's own marked, a line, New window and All workspaces, in that order" 32b7f7167a79
- test: `ui/test/workspacemenu.test.tsx` "an entry closes the menu, does its one thing and leaves the focus on the name" fc3d716342cd
- test: `ui/test/workspacemenu.test.tsx` "two workspaces with one name show their folders, and no other does" 1a20f1822190
- test: `ui/test/workspacemenu.test.tsx` "with no list the menu says so, and New window and All workspaces still work" 99927c4ef701
- test: `ui/test/workspacemenu.test.tsx` "an arrow key opens the menu at the end it names, also while the button takes no click" cfcbfe889407
- test: `ui/test/workspacemenu.test.tsx` "the keys move over every entry, and Escape closes the menu alone" cb5137155058
- test: `ui/test/workspacemenu.test.tsx` "the menu closes when the window loses the focus, and follows it only while it's open" 9ca983a9108c
- test: `ui/test/workspacemenu.test.tsx` "a screen reader hears why the menu has no workspaces as it opens, and nothing more once it has them" fedb3e93ab1d
- test: `ui/test/workspacemenu.test.tsx` "the menu ends inside the window at every width, with and without room for the window's controls" 5ba254d41009
- test: `ui/test/workspacereads.test.tsx` "the menu reads the workspaces as it opens and every few seconds while it's open, and nothing does once it's closed" 3c75be072a1a
- test: `ui/test/workspacereads.test.tsx` "an entry a new list has just moved takes no press for a moment" ed0778e0cfa5
- test: `ui/test/workspaces.test.tsx` "the Workspaces screen has a line for each workspace, and says which one the window shows" 0dcfce12a6eb
- test: `ui/test/workspaces.test.tsx` "a line's tooltip and its name for a screen reader hold the folder, which shows only where two workspaces have one name" 2f8769a45fef
- test: `ui/test/workspaces.test.tsx` "a press on another workspace's line shows that workspace, and one on the window's own leads to Overview" fd911cbd463d
- test: `ui/test/workspaces.test.tsx` "Make a workspace leads from the screen to its form, and isn't there while a setup item is failing" b5514ba186ca
- test: `ui/test/workspaces.test.tsx` "each visit by the screen's Make a workspace opens More options, also after the person closed it, and keeps what was written" 51842b3b3e80
- test: `ui/test/workspaces.test.tsx` "the screen's Make a workspace brings the form's into view, and a second click right after it presses nothing there" 73ead7eed6cf
- test: `ui/test/workspaces.test.tsx` "Make a workspace isn't on the screen while the first list is being read, and is once it's read or the read has failed" b2043d6f2286
- test: `ui/test/workspaces.test.tsx` "Make a workspace comes once a core that never answers has had its time" 9b9f166c1848
- test: `ui/test/workspaces.test.tsx` "a message being written stays in its session through a change of workspace, and is neither sent nor moved" 34f66e3efa40
- test: `ui/test/workspaces.test.tsx` "a send refused after the workspace changed keeps its text, and says why once its session is opened again" 05b5ad5b81c4
- test: `ui/test/workspaces.test.tsx` "the new-session form keeps what's written in it for each workspace apart" 4739e305a395
- test: `ui/test/workspaces.test.tsx` "a start answered after the workspace changed opens nothing in the next one, and clears the form it came from" 1c26577c9798
- test: `ui/test/workspaces.test.tsx` "a start refused after the workspace changed says so in the form it came from, and in no other" f9bb24dac3dd
- test: `ui/test/workspaces.test.tsx` "a removal that ends after the workspace changed leaves the session opened since where it is" e5ddc7a3972f
- test: `ui/test/workspaces.test.tsx` "a conversation that answers after the change isn't shown" 0bed45adcaf9
- test: `ui/test/workspaces.test.tsx` "neither a list asked for before the change nor a lost connection shows one workspace's sessions under another's name" 7b2b0c337f78
- test: `ui/test/workspaces.test.tsx` "by keyboard the change leaves the focus in the main area, and a way that stays keeps it" ed9581271d00
- test: `desktop/test/windows.test.mjs` "a window that had a workspace, listed or not, stays where it is when another is picked in it, and that one's kept place stands until the window is moved" 035539dbf7c6

### several-windows

Open more windows with New window, in the menu under the workspace's name in the title bar, each on
a workspace of its own and naming it. A window opened that way asks which workspace to show, and
marks the one shown in the window it came from. A window with no workspace has no name, and so no
menu. After quitting with several open, the ones showing a workspace come back at the next start, up
to 20.

- test: `desktop/test/installed.test.mjs` "two windows on two workspaces each list their own sessions, a quit reopens both, and only bunki-core's page opens a window" 72e9e675d88a
- test: `desktop/test/windows.test.mjs` "a record keeps each open root once and at most 20" bdee60afdc3d
- test: `ui/test/window.test.tsx` "New window asks for another window on the chooser" 673d27415465
- test: `ui/test/window.test.tsx` "the window New window opens marks the workspace of the window it came from, and doesn't say that it shows it" 7e3c0533e89a
- test: `ui/test/window.test.tsx` "an opener left in the storage counts for a short time, once, and only on the chooser" 3752a56a33b1
- test: `ui/test/window.test.tsx` "a window lists only its own workspace's sessions and names the workspace" ddd833d85eeb

### move-and-size-window

Move the window by dragging its top, resize it by dragging its right or bottom edge, and
minimize, maximize, restore or close it. It gets no smaller than 720 by 680 pixels. A workspace's
window keeps the size and place it's left at for the next time it opens.

- test: `desktop/test/installed.test.mjs` "the window has no system title bar: the top bar drags and maximizes it, its controls and the window controls work, and every edge resizes it" cb1ffb62538d
- test: `desktop/test/installed.test.mjs` "the window can't be dragged narrower or lower than the app's smallest size" 302e231d7da5

### window-comes-back-in-place

Close a workspace's window, or quit, and it comes back later at the size and place it had, and
maximized if it was. That holds too when it's opened again with New window and picked there: it
moves a moment after the pick, and a double click on the workspace opens nothing. Only a window
without a workspace moves: one that has had a workspace, also one niwa no longer lists, stays where
it is when another is picked in it, and once it's moved or resized its place becomes that
workspace's. With two windows on one workspace, the first one's place is the one that comes back. A place that's no longer on a
display comes back on one that is. Where the system doesn't tell an app its window's place, as
under Wayland, only the size comes back. A window saved under a symbolic link to its workspace
opens at its place too, and comes back where it was left if it's open when bunki quits. If it was
closed before that, New window or the next start may not have its last place, until the workspace
has been picked once.

- test: `desktop/test/installed.test.mjs` "windows come back at their own size and place, on the screen, and maximized when they were" e63d24084e46
- test: `desktop/test/windows.test.mjs` "a workspace's place outlives its window, and a chooser's becomes that of the workspace picked in it" 4ab79ce431da
- test: `desktop/test/windows.test.mjs` "a place is taken half a second after the last change, and at once on close" 0ea57452f0b2
- test: `desktop/test/installed.test.mjs` "a closed window opened again with New window goes back to its place when its workspace is picked, and a double click opens nothing" c4dfd9dc3bdb
- test: `desktop/test/installed.test.mjs` "a window saved under a link opens at its size and place, and the record keeps them for the folder from then on" 45babdc5af6f
- test: `desktop/test/windows.test.mjs` "a chooser goes to the place kept for the workspace picked, and its own place isn't kept meanwhile" 51c790927937
- test: `desktop/test/windows.test.mjs` "a window that had a workspace, listed or not, stays where it is when another is picked in it, and that one's kept place stands until the window is moved" 035539dbf7c6
- test: `desktop/test/windows.test.mjs` "a window that had a workspace gives its place to a picked one that has none" 2e8dbd873c8f
- test: `desktop/test/windows.test.mjs` "a window that has gone to its workspace's place stays there at the next pick" 202a4547f42d
- test: `desktop/test/windows.test.mjs` "a second window on a workspace stays put and never writes its place while the first is open" 3fc63d7ae121
- test: `desktop/test/windows.test.mjs` "a double click's second click reaches nothing, and a click after the window moved does" 7f961dc81ecb
- test: `desktop/test/windows.test.mjs` "a place on a display that's gone is centred on the first" 698b6fc43c45
- test: `desktop/test/windows.test.mjs` "where the system keeps places to itself, the size alone comes back" b9f2d210b061
- test: `desktop/test/windows.test.mjs` "where the system keeps places to itself, a window's size is kept and the position kept before stays" bf7f50719e14
- test: `desktop/test/windows.test.mjs` "a place is kept in whole numbers, which the next start can read" 6c4add99f3b2

### follow-system-dark-mode

Switch the system between light and dark, and bunki follows, with nothing to set in bunki itself.

- test: `desktop/test/installed.test.mjs` "the page draws in the design's colours and typefaces, light and dark, and asks no other origin for anything" 5244876a553a
- test: `desktop/test/windows.test.mjs` "the window controls take the top bar's colours from the page's tokens" 7d7071216808

### see-what-a-click-lands-on

Point at a button, a row or a link and it changes, so it's clear what a click would land on. Press
it and it changes again. Nothing moves or resizes meanwhile, and a button that's off stays as it is.
So do the name and the question on a card of the Waiting screen, which open what they name.

- test: `ui/test/answers.test.tsx` "every button, row and link on every view changes its fill under the pointer, Tree and Flat their word's ink, and its fill while pressed, and nothing else, and a Waiting card's name and question stay as they are" 7e8f97311d42
- test: `ui/test/answers.test.tsx` "a grey icon or word around the sheet turns to ink under the pointer and New session's edge to the accent, and no other control may" eaa35d7bfae3
- test: `desktop/test/installed.test.mjs` "the page draws in the design's colours and typefaces, light and dark, and asks no other origin for anything" 5244876a553a

### open-only-what-i-pressed

Open the session that was pressed, never one that took its place just then. A line that just
appeared takes a click or a key at once, in the first list after a window opens too, unless another
button was in that place a moment before: then it takes one a moment later. So does a line that moved
on the screen, but for one the person scrolled or moved with their own press, a key or the list's
edge. Where a line got wider over a place where a button just was, only that place takes a press a
moment later; the rest of the line, and the keyboard, press it at once. A button on a
card of the Waiting screen takes one a moment after it arrives or moves.

- test: `ui/test/settle.test.tsx` "a row brought under the pointer by ${what} takes no press for ${SETTLED} ms" 38ad0cba1caf
- test: `ui/test/settle.test.tsx` "${what} takes ${how} as soon as the first list shows, and as soon as one that couldn't be read is back" 8aa9ef27391e
- test: `ui/test/settle.test.tsx` "a branch's toggle that comes with its row takes ${how} at once" 7a95ec85cd41
- test: `ui/test/settle.test.tsx` "a branch's toggle that comes where its row reached folds nothing until it has settled" 745caffc7e1b
- test: `ui/test/settle.test.tsx` "where a toggle ${beside ? "beside" : "over"} its row went with the last session under it, the row takes no press for ${SETTLED} ms" 7e2007820c05
- test: `ui/test/settle.test.tsx` "a row whose toggle ${beside ? "beside" : "over"} it went takes a press at once anywhere else, and by a key or a screen reader" f9fda1f6a9f6
- test: `ui/test/settle.test.tsx` "a list that gets wider by itself over the entries' place waits there alone" 10e1d6f6fcba
- test: `ui/test/settle.test.tsx` "${what}, holds up neither a row nor an entry" f241b42d9be5
- test: `ui/test/settle.test.tsx` "a row that a new session pushes down while the list's edge is dragged waits" 72a252648d0d
- test: `ui/test/settle.test.tsx` "the second click of a double-click on an entry opens no row that lay under it" 143da54de17f
- test: `ui/test/settle.test.tsx` "the keys that open and fold the list hold up no entry they move, and the same move by itself does" 6596c0d70401
- test: `ui/test/settle.test.tsx` "a row that gets wider over a button's place some time after it went waits ${SETTLED} ms from when that one went" d3174ccd40ed
- test: `ui/test/settle.test.tsx` "a row that only gets wider or narrower, where no other button stood, takes ${how} at once" 66121496fe65
- test: `ui/test/settle.test.tsx` "a row that comes over an entry ${covered ? "nobody could press takes a press at once" : "that could be pressed waits"}" 3131c0de27d6
- test: `ui/test/settle.test.tsx` "a new row waits ${SETTLED} ms where another row was, and takes a press at once where none was" fb3cfbc8f22c
- test: `ui/test/settle.test.tsx` "the second click of a double-click on a workspace opens no session of a list ${when}" d8c7f8f1cfea
- test: `ui/test/settle.test.tsx` "a workspace's line takes ${how} as soon as ${held ? "the first list of workspaces is read" : "the window opens with its list"}" 9369307cd494
- test: `ui/test/settle.test.tsx` "on a Waiting screen's card, ${what} waits ${SETTLED} ms though nothing stood there" 24d5384602df
- test: `ui/test/settle.test.tsx` "a second card of the same name adds a line to the first, whose button takes no press for ${SETTLED} ms after it moved" 7631933453ec
- test: `ui/test/settle.test.tsx` "a press that began before its row moved opens nothing, however long it's held" ffff71ad9052
- test: `ui/test/settle.test.tsx` "the person's own scrolling holds nothing up" 84117fac18fd
- test: `ui/test/settle.test.tsx` "a finger that scrolls longer than half a second holds nothing up" eb7015418928
- test: `ui/test/settle.test.tsx` "a row the browser scrolls under the pointer as the list got shorter takes no press, though the wheel just turned" 461cb5c43dbb
- test: `ui/test/settle.test.tsx` "a guarded row ${where} the window that something moves in under the pointer takes no press for ${SETTLED} ms, and then does" 5cb0e20c1fd7
- test: `ui/test/settle.test.tsx` "a guarded row that comes where a button without the guard stood a moment ago takes no press for ${SETTLED} ms" 4bfb9cc922c1
- test: `ui/test/settle.test.tsx` "Overview that Esc brings takes a press at once, and an entry that moved by itself doesn't" e37734c3a1ed
- test: `ui/test/settle.test.tsx` "a row that moved by itself goes on waiting though a press of the pointer elsewhere moves it again" 4af96fa1a465
- test: `ui/test/settle.test.tsx` "a row that moved by itself goes on waiting through a key that changes the page but doesn't move it" c187b8fa68a5
- test: `ui/test/settle.test.tsx` "what the person's own press moves is ready at once" 8c9172532333
- test: `ui/test/workspaces.test.tsx` "a line that has just moved takes no press for a moment, by click, Enter or Space, and one a list first shows does" afc016dae193
- test: `ui/test/waitingcount.test.tsx` "every button that opens a session, on the Waiting screen and Overview, is under the guard for what moves, by a name of its own" 3fd41663c090

### get-around-by-keyboard

Reach every control with Tab, always seeing which one has the focus, and use it with Enter or
Space. Control with K, or Command with K on a Mac, goes to the search over the list from anywhere,
and brings the list back first if it's folded. The same with B folds the list and brings it back.
Outside a field, Escape goes back to the summary of every session, but one press does one thing: a
card beside a session is put away first, then the menu under the workspace's name, then a list laid
over the page, then the menu in a conversation's header is closed or an answer that waits to be confirmed is taken
back, then a search is emptied, or a
pane in the conversation's place gives it back. While bunki asks whether to remove a session, Escape keeps the session, Tab keeps to
the two answers and the two keys do nothing. While the session is being removed, Escape still puts
away a card beside a session, the workspace's menu, or a list or a pane laid over the page, but it doesn't close the
question, empty a search or go back to the summary.

- test: `ui/test/remove.test.tsx` "Tab and Shift+Tab go between the prompt's two buttons, never to what it's drawn over" e32a076853b0
- test: `desktop/test/installed.test.mjs` "the window opens on Overview, the keyboard reaches every control with its outline, and the wordmark and Esc go home, where a second click on a row doesn't" d9a34641669e
- test: `ui/test/moremenu.test.tsx` "the arrows, Home and End move in the menu and round its ends" bae54e44159c
- test: `ui/test/moremenu.test.tsx` "Escape closes only the menu, and it and Tab give the focus back to the dots" eab69ba1fc8d
- test: `ui/test/home.test.tsx` "Tab goes from the wordmark through the rail's button, the count, the search, the control and the rows, then into the main area" 440a51746e38
- test: `ui/test/home.test.tsx` "Esc outside a field goes home and clears the selected look; Esc in the message box stays" 42646e1dab9f
- test: `ui/test/remove.test.tsx` "Esc closes the question, sends nothing and stays on the session" 7f133ad22fe3
- test: `ui/test/keys.test.tsx` "Control with K puts the focus in the search field, and Control with B folds and opens the list" 6e86329233fb
- test: `ui/test/keys.test.tsx` "K opens a folded list first, and one laid over the main area too" 9e27e4d5255e
- test: `ui/test/keys.test.tsx` "with the header's menu open, K closes it on the way to the search, and Escape closes it before it empties the search" f6c10e11ac44
- test: `ui/test/keys.test.tsx` "Escape empties the search from anywhere on the page, then goes home; held down it does one of them" d053350c7777
- test: `ui/test/keys.test.tsx` "Escape does one thing at a time too in a window that began with no workspace" de606a753b88
- test: `ui/test/keys.test.tsx` "in a prompt that has to be answered first, neither key does anything" 1f024d4a3285
- test: `ui/test/rowcard.test.tsx` "Escape closes the card alone, leaves the focus on the row, and held down closes nothing more" 7f747bc44c50
- test: `ui/test/pane.test.tsx` "Escape closes the title bar's menu before it answers the question whether to remove the session, and while the session is being removed" bf4bedde8ca8
- test: `ui/test/answerask.test.tsx` "with the workspace's menu open over a confirmation, one Escape closes the menu and the next takes the answer back" ce34cb0934f2
- test: `ui/test/answerask.test.tsx` "with the list laid over a confirmation, one Escape puts the list away and the next takes the answer back" 02e49186be84

### use-the-macos-menu

On macOS, copy, paste, minimize a window or quit from the menu bar, or with the usual shortcuts.

- eye: Only a person on a Mac can try its menu bar. The whole-app tests run on Linux, where bunki
  has no menu, and the hand run opens no window. This never holds up a release.

### open-links-in-browser

Follow a web link in a session's text and it opens in the default browser, while the window stays
where it was.

- test: `desktop/test/installed.test.mjs` "outside links open in the default browser and the window stays on bunki-core" 1305bcb71672
- test: `ui/test/markdown.test.tsx` "a web link opens in a new window, which the app hands to the browser" b2a1a22e4f80
- test: `ui/test/misclick.test.tsx` "a card whose buttons would come under the pointer on ${place.name}: ${name} ${MEANT}" 0931675acf91

## The session list

### see-workspace-sessions

See every niwa session of the workspace, once each, whether it was started from bunki or from a
terminal.

- test: `core/cmd/bunki-core/tasklist_test.go` "TestTaskListFixtures" caa588b5a710
- test: `core/cmd/bunki-core/terminal_test.go` "TestEndToEndTerminalSession" fe3a59dee0c1
- test: `ui/test/rail.test.tsx` "every listed session has exactly one row, whatever the links say" 61f9818db747
- test: `ui/test/window.test.tsx` "a window lists only its own workspace's sessions and names the workspace" ddd833d85eeb
- hand: Start a session with niwa, giving it a name. Passes when bunki lists it under its id and
  the name niwa made from that one. Hosted tests can't show it: their niwa is a stand-in, so they
  can't notice a real one listing its sessions in a new way.

### see-who-started-whom

See which session started which, to any depth. Once niwa gives any session a role, the top level
puts the running sessions first, and among them those niwa calls directors, then managers, then the
rest, a session with no role among these whatever it started.

- test: `core/cmd/bunki-core/lineage_test.go` "TestLineageEndToEnd" b6843e39534b
- test: `ui/test/rail.test.tsx` "the tree groups sessions by workspace and nests each under the session that dispatched it" 40851fdc9616
- test: `ui/test/rail.test.tsx` "the tree's top level is directors, managers with no director, workers, then every Not running session in the same order" 8a04df93dfa2
- test: `ui/test/lineage.test.tsx` "a dispatched task is drawn inside the item of the task that dispatched it" 6b13917b869e
- test: `core/cmd/bunki-core/tasklist_test.go` "TestTaskListFixtures" caa588b5a710

### switch-to-flat-list

Show the sessions as one list, newest first with gone sessions last, in place of the tree, and go
back. The choice is kept the next time the window opens.

- test: `ui/test/rail.test.tsx` "the control switches between the tree and one flat run, and says which is chosen" 1544ce371131
- test: `desktop/test/installed.test.mjs` "the rail opens as a tree, keeps Flat across a reload, and reads any other stored value as Tree" 7347137a2260
- test: `ui/test/rail.test.tsx` "a gone session sorts after every live sibling, newest first within each, in the tree and the flat run" 95a9065be514

### fold-a-branch

Hide everything under a session and bring it back, with an arrow at the end of its line, as tall as
the line. It takes the place of the state's word under the pointer or with the focus, and shows at
all times, after the word, where a finger can press. While the branch is hidden a small arrow stays.
A press on it opens no session, and one anywhere else on the line does. Hidden, the session says how
many are below it, how many of those are stuck, and whether the one being read is among them.

- test: `ui/test/rail.test.tsx` "every tree node with children collapses and expands, and its whole subtree hides and comes back" 18589156b085
- test: `ui/test/rail.test.tsx` "a collapsed node that holds the selected session says so, and one that doesn't says nothing" e2891a03e027
- test: `ui/test/unarmed.test.tsx` "a collapsed node shows a small Stuck mark and the number of Stuck sessions it hides; one hiding none shows nothing" eab1bbd54001
- test: `desktop/test/installed.test.mjs` "a press on either edge of a branch's arrow folds it and brings it back, also just after a scroll, and one beside it opens the session" efc653785cb7
- test: `ui/test/rail.test.tsx` "a toggle and its large arrow show at all times where a finger can press, after the state's word" ea80fbf754cf
- test: `ui/test/rail.test.tsx` "a toggle is its row's last 24 pixels, as tall as the row, with its ring inside, and at rest a collapsed row's word keeps 4 pixels off the small arrow" 89fd1783df27
- test: `ui/test/rail.test.tsx` "a press on a toggle folds and opens no session, and one anywhere else on the row opens it and folds nothing" f813a95c6143
- test: `ui/test/rail.test.tsx` "an open node's toggle shows only under the pointer and with the focus, a collapsed one's always, and neither takes room from the row" cd59b0654325
- test: `ui/test/home.test.tsx` "Esc outside a field goes home and clears the selected look; Esc in the message box stays" 42646e1dab9f
- test: `ui/test/modepoll.test.tsx` "the page asks for the mode of an unarmed stop only, and draws its answer" d2e8132ba218
- test: `core/cmd/bunki-core/e2e_test.go` "TestEndToEndMode" fd037f138977

### find-a-session-by-name

Type part of a name above the list and see only the sessions that have it, in any letter case, as
one list in the usual order, those under another session or in a hidden branch too. When none has
it, the list says so. Emptying the field, or pressing Escape anywhere but in another field, brings the list back as it was,
with the same branches hidden and at the same place. What's typed stays when a session is picked.
A result that just moved, or came where another button was, opens nothing for 700 ms. Once the
field is empty, the sessions that come back can be opened at once.

- test: `ui/test/findfield.test.tsx` "a layout turned to during a search stands at its top once the field is empty, and turned back at its old place" d7244030fd60
- test: `ui/test/findfield.test.tsx` "typing a name draws one flat run of the sessions that have it, those under others too, in the list's order" 72affb9ce3b8
- test: `ui/test/findfield.test.tsx` "a branch folded away is searched too, and is still folded once the field is empty" f2d426cbe91e
- test: `ui/test/findfield.test.tsx` "only a session's name is searched, not its state or its id" 1196b5ac32ea
- test: `ui/test/findfield.test.tsx` "the list goes back to its place though a shorter one can't be scrolled that far" 2046efcceb9f
- test: `ui/test/findfield.test.tsx` "a name no session has is answered in words" e69b601d434d
- test: `ui/test/findfield.test.tsx` "the list goes back to its place once the field is empty, and what's found is read from its top" a8876f586b11
- test: `ui/test/findfield.test.tsx` "Escape empties the field and does nothing else, and in an empty field it does what it did" 7fe4ec97be3f
- test: `ui/test/keys.test.tsx` "Escape empties the search from anywhere on the page, then goes home; held down it does one of them" d053350c7777
- test: `ui/test/keys.test.tsx` "Escape held down doesn't go home, and in another field it leaves the search alone" 9a4c91aa9a8b
- test: `ui/test/findfield.test.tsx` "with the list laid over the page, Escape puts the list away and leaves what's typed" 891b9cb57522
- test: `ui/test/findfield.test.tsx` "what's typed stays after a session is picked and through a fold, in one field" 800a5375c49c
- test: `ui/test/findfield.test.tsx` "${strike} on a result that came where another was as the name was typed opens nothing for ${SETTLE_MS} ms, and then it does" 099df9a02d1e
- test: `ui/test/findfield.test.tsx` "${strike} on a result that words typed with a space moved under the pointer opens nothing" 607e687b1966
- test: `ui/test/findfield.test.tsx` "the count of waiting sessions is the same while something is sought" e0d261a3b1f3
- test: `ui/test/findfield.test.tsx` "a result that stays where it was can be opened at once" 53b36a86195b
- test: `ui/test/findfield.test.tsx` "once the field is emptied by typing${blank === "" ? "" : ", but for a blank"}, the rows that come back take a press at once, and a double click reaches no other" 87a9b88a29ae

### find-while-the-list-is-folded

With the list folded into the bar of icons, press Find in the bar, or go to the summary of every
session, and type part of a name in the field there. The sessions that have it take the place of
the headings, the same ones in the same order as the field above the list finds, each with its
state. Pressing one opens it. When none has the name, the page says so. Escape empties the field
first, and only the next press does anything else. The text goes when a session is opened, on
going to another screen, with another workspace, and on pressing Find, the summary's own icon or
bunki's name, and it's never the list's own. A result that
moved as the name was typed opens nothing for 700 ms. Once the name is deleted, or Escape pressed,
everything can be opened at once. While the list is open or lies over the page, its own field is there instead.

- test: `ui/test/overviewfind.test.tsx` "Find is the bar's last icon and isn't in the open list's menu, beside the page or over it" 8b8cd59b3b46
- test: `ui/test/overviewfind.test.tsx` "Find opens Overview with the focus in its empty field, from another screen, from a session and from Overview itself" 99b10e3df284
- test: `ui/test/overviewfind.test.tsx` "the field is on Overview only while the list is folded, and the list's own is the one to use otherwise" 795d4879da0b
- test: `ui/test/overviewfind.test.tsx` "Overview finds the sessions the list finds for the same text, in the same order, with no heading" bcb2170292cc
- test: `ui/test/overviewfind.test.tsx` "a session that's found says its state's word alone, and pressing it opens it" c34db940e8de
- test: `ui/test/overviewfind.test.tsx` "a name no session has is answered in words on Overview, but not in a workspace with no sessions" b58c2ec99e94
- test: `ui/test/overviewfind.test.tsx` "the two searches are apart: the list's text stays, and Overview's goes with a session, another screen, Overview's own icon and another workspace" 9ae9a175d5b2
- test: `ui/test/overviewfind.test.tsx` "Escape empties Overview's field first, and only the next press does what it did before" cb39a1bf94c6
- test: `ui/test/overviewfind.test.tsx` "with the list laid over Overview, Escape puts it away and leaves both texts, and the next one empties Overview's" eda2949b32e1
- test: `ui/test/overviewfind.test.tsx` "Control or Command with K goes to the list's field from Overview's, and brings the list back first" ba6818c7cbdd
- test: `ui/test/overviewfind.test.tsx` "${how} on an entry that typing a name moved opens nothing for ${SETTLE_MS} ms, and then it does" 8edd57a3006f
- test: `ui/test/overviewfind.test.tsx` "once ${emptied} emptied Overview's field, ${how} on an entry that came back opens it at once" b915b92edd48

### fold-the-list

Fold the session list into a narrow bar of icons and bring it back with the same button. The bar
starts a session, says how many sessions wait on the person and shows them, goes back to the
conversation last open, with the number of replies it has given since, shows the summary of
every session, shows the workspaces, and finds a session by its name. In a window too narrow for both, the list folds by itself, and the button lays it
over the page until a session is picked, Escape is pressed, or the page beside it or the title bar
is pressed. After each of these the next press works at once. Only the spot where the person picked
something in the laid-over list, or pressed beside it, takes no second press within 700 ms, nor does
that of a press on the button when folding moved it, as zoomed in on a low window. When the list
folds or comes back by itself, everything it changed waits that long. In a conversation scrolled up,
the first item whose top is in view stays where it was, or the line at the upper edge when one item
fills the view. One at its end stays there. A message half written stays as it is. When the list
hides or covers what had the focus, the button gets it.

- test: `ui/test/boxplace.test.tsx` "scrolled up, folding the list, bringing it back and moving its edge leave what's being read where it is" 4069772d10fa
- test: `ui/test/fold.test.tsx` "one button folds the list into the bar and brings it back, in its place in both shapes, and never both are drawn" 90f7832f5fdb
- test: `ui/test/fold.test.tsx` "the list folds for want of room and comes back with it, but not when the person folded it" c26d7d4ceb13
- test: `ui/test/fold.test.tsx` "a message half written stays in its box as the list folds, comes back and lies over the conversation" fb0a3bc0be13
- test: `ui/test/boxplace.test.tsx` "scrolled up with a long message cut by the upper edge, another width leaves the first item whose start shows where it is" 67e453d66d76
- test: `ui/test/boxplace.test.tsx` "scrolled up in a message that fills the view, another width leaves the line at the upper edge there" 3fb091687de2
- test: `ui/test/fold.test.tsx` "each icon shows its screen and leaves the list folded, at 480 and 1200 wide" 5e61f764cc51
- test: `ui/test/fold.test.tsx` "the bar says how many sessions wait on the person, in the open list's number, colour and words" f465277e9159
- test: `ui/test/fold.test.tsx` "Chat goes back to the conversation left, says how many replies came meanwhile, and is off once its session is gone" 55884aec695d
- test: `ui/test/overlist.test.tsx` "the button lays the list over the main area and puts it away, and nothing of it is remembered" da2bb51699a4
- test: `ui/test/overlist.test.tsx` "the list goes when something else changes what it lies over, and with a press on the title bar" ac0c85794eba
- test: `ui/test/overlist.test.tsx` "${what} puts the list away, and only the spot that was pressed takes no press for 700 ms" ccd1de65d375
- test: `ui/test/overlist.test.tsx` "a list put away by a key, or by what stays where it was, leaves nothing over the main area" 7f2e4654caa8
- test: `ui/test/overlist.test.tsx` "a list that goes by itself leaves the layer over the whole main area for 700 ms" cb951b847e0f
- test: `ui/test/fold.test.tsx` "the first press counts at once after ${what} opened the list, beside the main area or over it, or folded it" a3f3abe227d9
- test: `ui/test/fold.test.tsx` "a press on the bar just after the list folded by itself does nothing, nor one on a row just after it came back" d21b46cd1c53
- test: `ui/test/overlist.test.tsx` "picking a session puts the list away and the focus on the main area, also when it's the open one" 424f103a085c
- test: `ui/test/overlist.test.tsx` "focus in what the list is laid over goes to the fold button, and stays there once the list is put away" 072c3e0f75dc
- test: `ui/test/overviewfind.test.tsx` "a workspace whose list isn't folded gives the focus to the main area, also after a resize that folded nothing" c2b1f8a66e40
- test: `ui/test/overviewfind.test.tsx` "when the list comes while the focus is in Overview's field, the fold button gets it, and an entry keeps it" ff289fa5e8bb

### set-the-list-width

Make the session list wider or narrower by dragging its edge or with the arrow keys. A pane beside
the conversation keeps its width meanwhile. The list's width, and whether it's folded, are the same
at the next start, for each workspace.

- test: `ui/test/fold.test.tsx` "the list's edge follows the arrow keys between 240 and 400, and stops where the main area would get too narrow" e959f49b5a5d
- test: `ui/test/pane.test.tsx` "the list dragged wider stops where the conversation has 400, and the pane keeps its width" 632b8026257d
- test: `ui/test/pane.test.tsx` "the keys on the list's edge leave the pane its width too, so each way can be gone back" 16d49ab40a07
- test: `ui/test/fold.test.tsx` "a drag moves the edge as it goes, is written once at its end, and leaves the old width when it's called off" d5f89cab95e9
- test: `ui/test/fold.test.tsx` "a workspace's fold and width come back at the next start, and another's are its own" 088b2621f170

### tell-session-state

Tell, for each session, which of eight states it's in, by a shape and a word on its line of the
list: Working, Waiting on you, Replied, Will resume, Stuck, Not running, Session gone or Can't
tell. However long the session's name is, the word shows whole, but for Waiting on you, which reads
Waiting deep in the tree. In a narrow list a session whose branch is hidden gives up its word, then
the count of hidden ones, before its name gets shorter than six letters; the shape stays, and the
number of stuck ones. Resting the pointer on a line, or reaching it with the keyboard, opens a card
beside it with the whole name, the state in full, what the session waits for or how long ago it
replied, what to do about a stuck one, and who started it and when. The card goes with the pointer
or the focus, on any press and on Escape. When it goes, moves or gets smaller under the pointer, or
is pressed, the place it covered takes a press a moment later; when it goes because the pointer left
the line, at once. The line keeps its height when what the session waits for changes.

- test: `core/cmd/bunki-core/marks_test.go` "TestMarks" f824d7ed5b4f
- test: `core/cmd/bunki-core/tasklist_test.go` "TestTaskListFixtures" caa588b5a710
- test: `ui/test/mark.test.tsx` "each state shows the same shape and word in the rail's rows and in the conversation's header" 6a30321536d8
- test: `desktop/test/installed.test.mjs` "three levels deep, a Waiting on you row shows at least 12 characters of a long name, and the card beside it all of it" 062f85467da5
- test: `ui/test/rowcard.test.tsx` "a card opens after the pointer rested on a row for 500 ms, and goes with it" bf6ebccb59fa
- test: `ui/test/rowcard.test.tsx` "a card opens at once when a row gets the keyboard's focus, and goes when the focus leaves" 7157324ab895
- test: `ui/test/rowcard.test.tsx` "a Stuck session's sentences say what the person can do, and a session that replied says how long ago" 32335b6848ab
- test: `ui/test/rowcard.test.tsx` "the card stands beside its row, and inside the window at every width from 480 up" 544b6d589373
- test: `ui/test/rowcard.test.tsx` "the card stays inside the window it's in: with the list laid over at 480, and when the window gets lower" 57c848c8a4dd
- test: `ui/test/rowcard.test.tsx` "the card has the shape, the word and the time of its session's wait, and with the connection lost what its row says" 218ad09ea37e
- test: `ui/test/rowcard.test.tsx` "Escape closes a card the pointer opened too, and only that" 1d4184f3a638
- test: `ui/test/rowcard.test.tsx` "any press closes the card, and one elsewhere does what it's for" e36a75f0acf4
- test: `ui/test/rowcard.test.tsx` "for 700 ms after a card went from under the pointer, its place takes no press, and other places do" 8f3c37dfe607
- test: `ui/test/rowcard.test.tsx` "a second press where a card was pressed does nothing, by mouse or finger" c82b783262d2
- test: `ui/test/rowcard.test.tsx` "a card that moves or gets smaller under the pointer leaves a place that takes no press" c8c5ffa155aa
- test: `ui/test/rowcard.test.tsx` "a card that goes, moves or gets smaller away from the pointer leaves no wait" 7e8c9606f42e
- test: `ui/test/rowcard.test.tsx` "a pointer that leaves the row straight into the card's place can press there at once" 3f58d7ca8e56
- test: `ui/test/rowcard.test.tsx` "a card's place still waits after the pointer left another row, or the row of a card the keyboard opened" 38e1b6376889
- test: `ui/test/rowcard.test.tsx` "a finger that was lifted is no longer in a card's place" ae1481ce1d73
- test: `ui/test/rowcard.test.tsx` "the message box gets the focus with the first press after a row whose card lay over it was pressed" 602bd4826c07
- test: `ui/test/rail.test.tsx` "a Waiting on you row has the whole word in its text once, and a deep one shows its beginning" b8fb1aca6cf9
- test: `ui/test/rail.test.tsx` "a row is its mark's shape, its name and its state's word at the end, on one line" e643ff1d83c5
- test: `ui/test/rail.test.tsx` "a collapsed row's name keeps room for six letters: the state's word goes first, then the count of hidden sessions, and the shape and the Stuck count stay" a37b9547cbb2
- test: `core/cmd/bunki-core/e2e_test.go` "TestEndToEnd" 8c803368b6bb
- test: `ui/test/lost.test.tsx` "a failed poll says the connection is lost once, marks every task Can't tell and stops sends until a poll answers" 76a5a154ae4c
- test: `ui/test/lost.test.tsx` "a task whose instance is gone reads Session gone in the list and the header, never Replied" b4bdd9511332
- hand: Ask the session for a command that needs permission, then allow it. Passes when bunki
  shows the session waiting, with the request, before the answer, and working after it. Hosted
  tests can't show it: they write the record a session's state is read from, and Claude Code may
  change it.

### see-what-it-waits-for

When a stopped session waits for something, such as checks, another session or a time, read what
that is, in short in the card beside its line in the list and under its conversation's header, and in
full at the end of the conversation. That list scrolls with the messages and stands over a question or
a permission request, which it never moves. When the line under the header says all of the wait, there's
no list, and when the wait was recorded stands after that line. A question it asked another session shows that session's
name, or "another session" when that one isn't in the list, and never reads Waiting on you; when
nothing says whom a question is for, it says so. For a session that asks permission, the card and
Overview say what for, such as to run a command, when bunki has the request and words for its tool,
and otherwise that it asks for permission.

- test: `ui/test/waitingcount.test.tsx` "the row's card, Overview and the Waiting screen say what a permission is for, and follow the next request" 853d0763d683
- test: `core/internal/api/watched_test.go` "TestAWaitNamesTheToolAlone" 564be5b20583
- test: `ui/test/elsewhere.test.tsx` "once the person's question in an item is settled, the other session it names is all the page says" 4904bf947e30
- test: `ui/test/elsewhere.test.tsx` "the row of a session armed on a question to another session names that session" 03b76bd51a18
- test: `ui/test/elsewhere.test.tsx` "the conversation's list names the session a question waits on" 21951ac0306f
- test: `ui/test/elsewhere.test.tsx` "the row of a session that stopped with nothing armed names the session its question waits on" 0beebf3810a6
- test: `ui/test/elsewhere.test.tsx` "a question to another session never reads Waiting on you, in any state, and is never counted" 289e5e63e53c
- test: `ui/test/elsewhere.test.tsx` "a question no answer says the addressee of can't be told, and never reads Waiting on you" 819b656d136f
- test: `core/cmd/bunki-core/e2e_test.go` "TestEndToEndWait" 21017958fec1
- test: `ui/test/waitlines.test.tsx` "a rail row says its wait in its description, not on the row, with the wait's mark" db76a50f4308
- test: `ui/test/waitlines.test.tsx` "the header is named by the session's name, its mark word and its line, and the whole wait is listed after the messages, right before the cards" d559bcff32b6
- test: `ui/test/waitlines.test.tsx` "a wait for one thing alone is said once, under the header, with when it was recorded after it" 43139526353e
- test: `ui/test/waitlines.test.tsx` "a wait whose line doesn't say all of it keeps its list, with when it was recorded at the list's end alone" 1f1ea6bd2607
- test: `ui/test/conversationheader.test.tsx` "once a question is answered neither its line nor when it was recorded is left under the header" 8b5f42689403
- test: `ui/test/boxplace.test.tsx` "${at.size}: ${name} ${comes ? "that arrives" : "there as the session opens"} stands where it would without a list of ten things over it" 25a990fef2aa
- test: `ui/test/boxplace.test.tsx` "${at.size}: ${name} stays where it is as the list over it comes, grows and goes${up > 0 ? ", also for a person who scrolled up" : ""}" b21b1844e27a
- test: `ui/test/sessionwait.test.ts` "each lead kind has its words" 1d0cdc05e848
- test: `ui/test/sessionwait.test.ts` "a time reads H:MM today and D Mon H:MM on another day, in the viewer's zone" 9855ec1441ac
- test: `core/cmd/bunki-core/waits_test.go` "TestWaitRouteOK" f9bcfb988399
- test: `ui/test/rail.test.tsx` "a stopped session waiting on checks says so in its row's description and reads Will resume; a Working row's doesn't and it isn't read" a025d5bfa7df
- test: `ui/test/unarmed.test.tsx` "the wait lines are worked out against a clock that moves on: a today time and Recorded N min change past midnight and past a minute" b6b26c7e9289

### spot-a-stuck-session

Tell a session that stopped with nothing set to wake it from one that finished its turn, and read
why it's stuck.

- test: `core/cmd/bunki-core/e2e_test.go` "TestEndToEndMode" fd037f138977
- test: `ui/test/modewait.test.ts` "a stop that isn't interactive is Stuck, with its reason's line" 132527b19fd2
- test: `ui/test/overview.test.tsx` "the second line is a reply's closing line, the wait's sentence, or the state's word with the wait's line, then the children" 8acb8ce91556
- test: `ui/test/groups.test.ts` "a session in each of the eight states is in its group, in the design's order" 135b91d98de9
- test: `core/cmd/bunki-core/script_test.go` "TestScriptWaits" c3a6b109c9ea
- test: `ui/test/modepoll.test.tsx` "the page asks for the mode of an unarmed stop only, and draws its answer" d2e8132ba218

### recognise-by-name-and-age

Know a session by its name, the new one if it was renamed, and by how long ago it was started,
which the card beside its line in the list says. A name too long for the line shows in full there
too.

- test: `core/internal/tasks/tasks_test.go` "TestShapeNamesARenamedSessionByItsCurrentName" 637e60e75c91
- test: `ui/test/home.test.tsx` "a session renamed after dispatch shows its current name in the tree row, Overview entry and conversation header" 869732e9f320
- test: `ui/test/rail.test.tsx` "ages read now, minutes, hours and days, in entries and rows alike" 2f1292ee4a31
- test: `ui/test/rail.test.tsx` "a row's description says in full what its line has no room for" 09469dbfba63
- test: `core/cmd/bunki-core/tasklist_test.go` "TestTaskListFixtures" caa588b5a710

### see-home-summary

Open a window on an overview of its sessions, and go back to it from any of them, by bunki's name, by
Escape or by Overview in the list: how many are working, how many of them bunki knows to
wait on a person, whether those numbers may be short, and what's wrong with the list. Every
session is there once, one started by another too, under what it's doing: waiting on the person,
in progress, replied, needs a look, not running, or can't be told or gone. Under its name a session
says what it asks for or waits for, or, when it replied, the last line it wrote, read again every half a minute, or
nothing when a later part of its record is too long to read. Pressing one opens it; no question is
shown or answered there. In a workspace with no session it offers to start one.

- test: `ui/test/home.test.tsx` "a session list with a problem and ${what} says on the list and Overview that it may be short, until the problem goes" 8079787d6ab7
- test: `ui/test/home.test.tsx` "on opening, the main area shows Overview: the counts and every session, and no question" d6ae6d7ae0e6
- test: `ui/test/home.test.tsx` "closingLine is the last line with words of the last closing message" 904a988cec2a
- test: `ui/test/home.test.tsx` "Overview shows each session at its turn with its closing message's last line, read again every few refreshes" 44e8e9111da8
- test: `ui/test/groups.test.ts` "a session in each of the eight states is in its group, in the design's order" 135b91d98de9
- test: `ui/test/groups.test.ts` "every session is in one group, a child too, newest first, and an empty group is left out" e41f171dd85f
- test: `ui/test/overview.test.tsx` "the second line is a reply's closing line, the wait's sentence, or the state's word with the wait's line, then the children" 8acb8ce91556
- test: `ui/test/overviewpage.test.tsx` "a session that changes state is in its new group after one refresh, and ${how} opens it only ${SETTLED} ms later" 7e6b64e259e0
- test: `ui/test/overviewpage.test.tsx` "a session that arrives where another was opens only after it has stood there a moment" 78d5dfb6b5c5
- test: `ui/test/overview.test.tsx` "what's wrong with the list stands above the groups, with the line that notifications are off" 707b762efea6
- test: `ui/test/overview.test.tsx` "a workspace with no sessions says so and offers a new one, and a short list never says it" db1f2f4be82a
- test: `ui/test/overviewpage.test.tsx` "after a change of workspace while the connection is lost, nothing of the one before is on Overview" a2da82e15a91
- test: `desktop/test/installed.test.mjs` "the window opens on Overview, the keyboard reaches every control with its outline, and the wordmark and Esc go home, where a second click on a row doesn't" d9a34641669e
- test: `core/cmd/bunki-core/marks_test.go` "TestMarks" f824d7ed5b4f
- test: `core/cmd/bunki-core/needs_test.go` "TestNeedsFixtures" 522166579b87
- test: `core/cmd/bunki-core/waits_test.go` "TestWaitRouteOK" f9bcfb988399
- test: `core/cmd/bunki-core/lineage_test.go` "TestLineageEndToEnd" b6843e39534b
- test: `core/cmd/bunki-core/conversation_test.go` "TestConversationFixtures" 3a30084d6112
- test: `ui/test/modepoll.test.tsx` "the page asks for the mode of an unarmed stop only, and draws its answer" d2e8132ba218

### told-what-cannot-be-read

When bunki can't read the window's workspace, a session, who started whom, what a session asks of a
person or the messages it holds, read what it couldn't, while everything it could read stays listed.
While reading what a session asks takes long, the window says it's still being read, or that what it
shows may be out of date.

- test: `ui/test/waitingscreen.test.tsx` "a tree whose needs can't be read keeps every card, and the count takes a plus and says whose" f7efefcf1878
- test: `ui/test/waitingscreen.test.tsx` "what the count can't tell changes its number, its name and the sentences alone: every row and entry is the same, in the same order" e736961ed951
- test: `ui/test/bridge.test.tsx` "a need koto was slow to list shows and goes out in the snapshot once its read has ended, and stays through the next slow one" 3742712ede8e
- test: `ui/test/held.test.tsx` "the list says when held messages couldn't be read and shows those of unlisted tasks" b496a776a5c4
- test: `core/cmd/bunki-core/tasklist_test.go` "TestTaskListRejectsInvalidSessions" 1b7936b14524
- test: `ui/test/page.test.tsx` "the task list shows problems and a failed refresh" a65996b77f4b
- test: `ui/test/page.test.tsx` "a list with only problems names them and doesn't say there are no tasks" 2ed002180d4b
- test: `ui/test/window.test.tsx` "a problem with ${what}" f37fd42d59cb
- test: `ui/test/rail.test.tsx` "a workspace whose tree can't be read shows its sessions at the top level with a line saying so" dc3b1fc89b3d
- test: `ui/test/lineage.test.tsx` "a root whose lineage can't be read draws its tasks at the top level until a read is ok again" b93405a1da18
- test: `ui/test/needs.test.ts` "treeRead keeps ok, update_koto and failed apart, and a document for another session is failed" 7786c57c94f8
- test: `core/cmd/bunki-core/tasklist_test.go` "TestTaskListFixtures" caa588b5a710
- test: `core/cmd/bunki-core/lineage_test.go` "TestLineageEndToEnd" b6843e39534b
- test: `core/cmd/bunki-core/needs_test.go` "TestNeedsFixtures" 522166579b87
- test: `core/cmd/bunki-core/held_test.go` "TestHeldMessages" b94d7570a2c3

### stay-on-an-unread-workspace

When niwa can't read the window's workspace for a while, the window stays on it and says why its
sessions aren't listed. An open conversation and unsent text stay, and the sessions come back
without a restart. When bunki was started on a folder named through a symbolic link that it can't
follow for a while, the sessions niwa still lists there stay in the list, beside the reason. When
niwa can't follow the link either, that's a workspace niwa can't read. When the folder is gone, the
sessions leave the list.

- test: `ui/test/unread.test.tsx` "a window on a workspace in ${state} says so, ${first ? "from the first list" : "after a good list"}, and is right again without a restart" e99af5dc10c6
- test: `ui/test/unread.test.tsx` "an open session keeps its conversation and unsent text while its workspace is in ${state}" 0815743edd8b
- test: `core/cmd/bunki-core/linkedworkspace_test.go` "TestNamedLinkBreaksWhileBunkiRuns" 6324b25cfb95

## What waits on the person

### see-what-waits-on-me

Read over the list how many sessions wait on a person, the same ones whose lines say so, whatever
the window shows of its workspace. Press that to see them in one place, a card for each with its
name, how long it has waited and everything it asks, and go straight to a session from its card.
Where two cards have the same name, each also says which session it's under, if any.
When some sessions'
questions can't be read, are still being read or may be out of date, or the list of sessions may
lack some, the number has a plus after it, and its name and the screens say why. So it does when
a session that asked something can't be sent a message: that one isn't counted, and still shows. On
the screen the count opens, the sessions with a permission request come first, then those with a question
that has a button for every answer, then the rest, and in each the longest wait is on top. That order is settled within a second of the first
cards, and not once the person has begun to use it. Then what's there keeps its place while it's
open, and new things come last. An answer given in one place is settled in the others. A session that only finished its turn isn't
counted and has no card.

- test: `ui/test/home.test.tsx` "a session list with a problem and ${what} says on the list and Overview that it may be short, until the problem goes" 8079787d6ab7
- test: `ui/test/waitingcount.test.tsx` "the count, the rows, the Waiting screen and Overview say the same, before an answer and after it" 251cedf6057f
- test: `ui/test/waitingcount.test.tsx` "a session with two questions counts once, beside another with one: 2, and those two rows read Waiting on you" 678b7d45808b
- test: `ui/test/waitingcount.test.tsx` "whatever can't be read puts a plus beside the number and a sentence with the session's name beside its words" f25854106747
- test: `ui/test/waitingcount.test.tsx` "a session whose row can't read Waiting on you isn't counted: the screens still show what it asked, and a sentence says so" b4ac59c8e564
- test: `ui/test/waitingcount.test.tsx` "one session's questions share a card, and it says how long it has waited and how old each is" 3fe4564a0b07
- test: `ui/test/waitingcount.test.tsx` "on the open Waiting screen entries keep their order, one that's settled goes, and a new one comes last" c28614e10e2b
- test: `ui/test/cardorder.test.tsx` "the cards that can be answered on the screen come first, then the rest, in both the longest wait first across every top session" 1221517e4200
- test: `ui/test/cardorder.test.tsx` "a new card goes to the end of the open screen, whatever it is, and opening the screen again sorts anew" ff9b2b23c719
- test: `ui/test/cardorder.test.tsx` "permission requests come first, then questions with a button for every answer, then the rest, in each the longest wait first" 05157354ca83
- test: `ui/test/cardorder.test.tsx` "a question whose buttons come or go once the order is settled moves no card, and has its new place when the screen is opened again" a983bfc2eb8e
- test: `ui/test/answerask.test.tsx` "a question that turned out to take no answer in bunki stands after those that do once the screen is opened again, and not before" cffd726e39a0
- test: `ui/test/cardorder.test.tsx` "a read that hangs doesn't hold up the order: it's settled a second after the opening, a request without a time last in its part, and a late answer moves nothing" 2a29baa2a195
- test: `ui/test/cardorder.test.tsx` "once the person has ${what}, nothing moves until the screen is opened again" fea7db56a729
- test: `ui/test/cardorder.test.tsx` "after that move a press on any of a card's buttons does nothing for 700 ms, and then it counts" 8b72b84a7eea
- test: `core/cmd/bunki-core/needs_test.go` "TestNeedsRoute" 1a2628809c49
- test: `ui/test/waitingscreen.test.tsx` "three sessions that wait show three cards and the count 3, each named; needs show their question, and opened the rest; the card answers" 29e4cbf58e04
- test: `ui/test/waitingscreen.test.tsx` "cards of one name say what each is under, unless it's a top session, and a card whose name is its own says nothing" 39da303314e6
- test: `ui/test/waitingscreen.test.tsx` "a card opens its session, by its name and by its button, and a question no listed session raised is the top's; what only replied has no card" fa8c5d1d7b5b
- test: `ui/test/waitingscreen.test.tsx` "a tree whose needs can't be read keeps every card, and the count takes a plus and says whose" f7efefcf1878
- test: `ui/test/waitingscreen.test.tsx` "what the count can't tell changes its number, its name and the sentences alone: every row and entry is the same, in the same order" e736961ed951
- test: `ui/test/bridge.test.tsx` "a need koto was slow to list shows and goes out in the snapshot once its read has ended, and stays through the next slow one" 3742712ede8e
- test: `ui/test/home.test.tsx` "on opening, the main area shows Overview: the counts and every session, and no question" d6ae6d7ae0e6
- test: `core/cmd/bunki-core/marks_test.go` "TestMarks" f824d7ed5b4f
- test: `core/cmd/bunki-core/waits_test.go` "TestWaitRouteOK" f9bcfb988399
- test: `core/cmd/bunki-core/lineage_test.go` "TestLineageEndToEnd" b6843e39534b
- test: `ui/test/modepoll.test.tsx` "the page asks for the mode of an unarmed stop only, and draws its answer" d2e8132ba218

### read-a-need-in-full

Read what a session asks of a person: its question at a glance, and what it needs on resting the
pointer on it. Press it for what it needs, the background, the whole question, however long, the answers it offers and what each one means, a
command to copy, what waits on the answer, and what to type to answer it in the session instead. When the
details can't be read or shown, an open one couldn't be checked again, or copying fails, the window
says so. A press meant for something else, landing just as the question appears or moves, neither
opens nor closes it and copies nothing.

- test: `ui/test/openask.test.tsx` "a closed ask is its question alone, on the button that opens it" 1f625cff0890
- test: `ui/test/openask.test.tsx` "a closed ask is the same whatever the read of the details came to, and the open one says why it has none" 0050888e4142
- test: `ui/test/openask.test.tsx` "an open ask shows the whole of it, and where to answer, with no control that answers when no option has a key" c72c9a54b51e
- test: `ui/test/openask.test.tsx` "text shows as its characters, and a shortened one shows whole after Show all" 5c41bdfb1918
- test: `ui/test/openask.test.tsx` "a double-click on Copy copies the command as it's shown, and does nothing else" d40afd66a242
- test: `ui/test/openask.test.tsx` "an open ask a read couldn't check stays with its text and says so, until a read has it again" cd77de13df14
- test: `core/cmd/bunki-core/needs_test.go` "TestContentRoute" d249823e9964
- test: `core/cmd/bunki-core/needs_test.go` "TestNeedsFixtures" 522166579b87
- test: `ui/test/waitingscreen.test.tsx` "three sessions that wait show three cards and the count 3, each named; needs show their question, and opened the rest; the card answers" 29e4cbf58e04
- test: `ui/test/waitingscreen.test.tsx` "a long text shows its first part with (shortened) and Show all; escapes, Markdown and HTML show as text; no control inside the choices" ad6879084870
- test: `core/internal/needs/needs_test.go` "TestReadShowsTextAndChoicesThroughShown" fbbe15874245
- test: `ui/test/openask.test.tsx` "a press within 700 ms of an ask's buttons moving does nothing, and one after that works" adcfeafeef5b

### answer-a-need

Answer what a session asks from the Waiting screen: press one of the options under the question,
then send that answer or cancel, with Escape too. Before it's sent the window shows the option's own
reason, and scrolls just far enough to show it. Nothing is sent by the first press, and a double-click doesn't send either. Choosing on
another question closes the first, and a question that changed or went meanwhile takes no answer.
The window then says what came of it: that it's answered, that it wasn't recorded and why, or that
it can't tell. Under an answer that was recorded, on the asking session's own card with no other
question open, it also says to write to that session if it has stopped, while the session takes
messages and is stuck or in a state bunki can't tell. The window gives the machine to answer on or the command to run when it knows them, or
koto's usual command, said to be that, and a second try where one may help and the question hasn't
changed. That stays until the person presses Dismiss or answers again, and it's there again when they come back from another workspace. Leaving
the screen drops only an answer that wasn't sent yet and the plain word that one was recorded. When it
can't tell, the options come back once the question was read again and is still open. An answered
question that left koto's list and is opened again waits on the person as before. Only a question that waits on the person takes an answer, not one that's
settled or waits on another session. No button takes a press in the moment it appears or moves. A
rule that an option sets for later is said before it's sent. An option that needs the person's own
words, and a question the window can't take an answer to, say to answer in the session.
When bunki couldn't find out yet whether it can take one, it looks again by itself, and the options
come without leaving the screen. Once nothing on a card waits any more, only the session's name
heads it, not its state. A card whose question is still open says that it waits on the person,
beside what came of the answer. When the session's state is another one, or can't be told as
while the connection is lost, it's left out there too.

- test: `ui/test/answerask.test.tsx` "the options stand under the closed question; one press picks, a second sends it once, and the card says it's answered" 1f86a33653c4
- test: `ui/test/answerask.test.tsx` "the second click of a double-click sends nothing" 51c56273387d
- test: `ui/test/answerask.test.tsx` "the question of a session that runs under another is looked at and answered through the one whose list has it" dc1f4ac74a94
- test: `ui/test/answerask.test.tsx` "a recorded answer is read with all that bunki-core says of it" a648cf082c79
- test: `ui/test/answerask.test.tsx` "an answer goes out neither while another to the same question is on its way nor while the connection is lost, whatever the buttons let through" 6f3b25e4add4
- test: `ui/test/answerask.test.tsx` "an option whose label is cut short says so on its button, and what names it afterwards has the whole label, or says so too" 3e1bdeaeecee
- test: `ui/test/answerask.test.tsx` "an answer that couldn't be recorded can be tried again, by a new press" 8b36af0a8711
- test: `ui/test/answerask.test.tsx` "a session on another machine gets the machine's name, no second try, and nothing that looks answered" 813aea147cf7
- test: `ui/test/answerask.test.tsx` "a command to run is shown whole with a Copy button, and stays while the person is elsewhere" ea47d63bf7f9
- test: `ui/test/answerask.test.tsx` "Open the session stands in the row under a result when its card holds one question, and at the end of a card with two" bb8fbbd5f02b
- test: `ui/test/answerask.test.tsx` "no buttons without a yes from the look, or without a key; the open question says where to answer" 4bdfa55b34fc
- test: `ui/test/answerask.test.tsx` "an option that needs the person's own words says where to give it, beside the ones with a button" b4848ad4b255
- test: `ui/test/answerask.test.tsx` "a rule that goes with an option is said before it's sent" 9f94f17bf349
- test: `ui/test/answerask.test.tsx` "every end of a press has its own sentence, true with a machine or a command and without one" 5ef836119308
- test: `ui/test/answerask.test.tsx` "only bunki-core's own word says that nothing was sent: every other end of a press is not known" 5875f049451c
- test: `ui/test/answerask.test.tsx` "once the question is no longer in the list, its card offers no answer: not the options, not Send, not Try again" d41c43f137b0
- test: `ui/test/answerask.test.tsx` "picking an answer puts the focus on Cancel, and Cancel or Escape puts it back on that answer; sending keeps it in the place" 4fa60e42ef8f
- test: `ui/test/answerask.test.tsx` "leaving the Waiting screen drops an answer that wasn't sent and the plain word that one was recorded, and keeps everything else" 492b072f4cdc
- test: `ui/test/answerask.test.tsx` "a second answer that isn't sent after all leaves what was said of the first" dfedb56f26e8
- test: `ui/test/answerask.test.tsx` "Try again goes once the question reads otherwise, its details or the option's own rule included" d2cf0941dda1
- test: `ui/test/answerask.test.tsx` "a second answer that's turned down leaves what was said of the first, and one that settles the question doesn't" 0394b2cf382e
- test: `ui/test/answerask.test.tsx` "a refusal whose reason the page doesn't know reads as not recorded, with what to do next, and never as answered" e6cda7eb4cf6
- test: `ui/test/answerask.test.tsx` "the button under a refusal: another answer beside a second try, any answer when nothing says what would help, and else Dismiss" f295955ea9b6
- test: `ui/test/answerask.test.tsx` "Try again goes when details arrive that the person hadn't seen" f6df577fd155
- test: `ui/test/answerask.test.tsx` "a card keeps its gold edge while an answer to a question that left the list is on its way, and after it neither the edge nor the waiting word" 0714b74c4dcc
- test: `ui/test/answerask.test.tsx` "what comes of an answer is there when the person comes back to the screen, or to the workspace, whether it came before they left or meanwhile" a1c34b41e827
- test: `ui/test/answerask.test.tsx` "back in a workspace while its answer is on its way, the card says so and takes no other" 1260bf8f9fb2
- test: `ui/test/answerask.test.tsx` "back in a workspace whose questions aren't read yet, nothing says that the question is no longer in the list" 8652425a27be
- test: `ui/test/answerask.test.tsx` "a screen reader hears what comes of an answer: the same status line is there, empty, before the press" eab52d6ce381
- test: `ui/test/answerask.test.tsx` "a card whose question stands for the session's own stop keeps Open the session" 4027f78f0856
- test: `ui/test/answerask.test.tsx` "a look that got no word isn't a no: nothing says the question can't be answered here, and it's looked at again when the person comes back" ff2e01fa5ca4
- test: `ui/test/answeragain.test.tsx` "with koto too slow at first, the buttons come by themselves: no reload, and the person stays on the screen" 40203b2a60cb
- test: `ui/test/answeragain.test.tsx` "while a question's details are still read, nothing says that it can't be answered here" 8959d5451b5f
- test: `ui/test/answerscroll.test.tsx` "a confirmation that would open below the screen's edge is scrolled into view, just far enough to show it whole" 97c71ed8a708
- test: `ui/test/answerscroll.test.tsx` "a confirmation that's in view when it opens scrolls nothing" 6d509611957b
- test: `ui/test/answerscroll.test.tsx` "a confirmation taller than the screen shows its start, from below the edge and from above it" 07e5085a5252
- test: `ui/test/answerscroll.test.tsx` "the second click of a double click on an option near the screen's edge sends nothing, though the scroll brings Send the answer under the pointer" 29c1313d3c25
- test: `ui/test/answerscroll.test.tsx` "after that scroll another question's button takes no press either until it's at rest" ac4bebeed5e7
- test: `ui/test/answerscroll.test.tsx` "Send the answer takes no press just after the page scrolled with no wheel turned, though the focus is elsewhere" 05d37d6e3d3b
- test: `ui/test/answerscroll.test.tsx` "only the opening scrolls: not a later read, nor Cancel" 9f1f18072d84
- test: `ui/test/answerscroll.test.tsx` "the screen jumps and doesn't glide, whatever the person set about motion" 6ba20b303ca7
- test: `ui/test/misclick.test.tsx` "a mouse held on an open question's Send the answer, then a key pressed on the card: the focus goes back as the card moves, and a key pressed later answers nothing" cb5adfa547e8
- test: `ui/test/misclick.test.tsx` "the focus put on a button of ${what}: a key pressed later answers no other card" 72c386e2d617
- test: `ui/test/misclick.test.tsx` "the focus put on a button of ${what}: it isn't on the new card, and a key pressed later answers nothing" f7b72949ae71
- test: `ui/test/answerask.test.tsx` "while bunki-core can't be reached nothing can be sent, and what came of an answer can still be put away" a2d9cc122fbc
- test: `ui/test/answerask.test.tsx` "the confirmation has the option's own reason, whole, between the question and the buttons, and nothing for an option without one" 1900fda79b1e
- test: `ui/test/answerask.test.tsx` "Escape takes the confirmation back and sends nothing, and the Waiting screen stays" 4e5beae4283d
- test: `ui/test/answerask.test.tsx` "one confirmation is open at a time: choosing on another question closes the first and sends nothing" 053b30b1fe60
- test: `ui/test/answerask.test.tsx` "a question that changed while its answer waited to be confirmed takes none, and the card says why" 7c9f01c93f56
- test: `ui/test/answerask.test.tsx` "after an answer of which nothing is known the options come back only once the question was read again and is still open" e4c63f3b8acd
- test: `ui/test/answerask.test.tsx` "after an upload that's owed the person chooses an answer afresh, with the usual command there when koto's isn't" a3eb6e240e7e
- test: `ui/test/answerask.test.tsx` "only a question that waits on the person takes an answer: one the list names as settled or for another session has no buttons, nor keeps those it had" db050ae7512c
- test: `ui/test/answerask.test.tsx` "after an answer of which nothing is known a list that names the question as settled, or for another session, ends the reading, and the card doesn't say it's answered" 72680fd531dc
- test: `ui/test/answerask.test.tsx` "no button under a question takes a press within 700 ms of appearing or moving, and each takes one after that" dd301072c0e9
- test: `ui/test/answerask.test.tsx` "a confirmation that's withdrawn while it holds the focus leaves the focus on the place, and takes it from nowhere else" 7b0f561e054f
- test: `ui/test/answerask.test.tsx` "after an answer of which nothing is known the question is read until the list lacks it too, and through the session that lists it by then" a5a3ab6feaa1
- test: `ui/test/answerask.test.tsx` "a look that's turned down for the page's credential says so to the page, and is never a yes" 8c8582c5b960
- test: `ui/test/answerask.test.tsx` "a press that's turned down for the page's credential leaves the card as it was before, and says so to the page" 1d497a293c53
- test: `ui/test/answerask.test.tsx` "an answered question that koto opens again waits on the person again, and until the list has lacked it once it stays answered" fb5c41c4bf28
- test: `ui/test/answerask.test.tsx` "an answered question isn't off the list while another session's questions haven't been read" 97e8a3ec3593
- test: `ui/test/answeredcard.test.tsx` "once a question is answered its card is headed by the session's name alone, before and after the list lets it go" afcd4ac83f86
- test: `ui/test/answeredcard.test.tsx` "a card whose question left the list is headed by the session's name alone, whatever came of the answer and whatever the session's state" ff024fbc335f
- test: `ui/test/answeredcard.test.tsx` "a session that takes no messages has its name alone over an answer that didn't get through, with what became of it and the buttons" b883357e59b5
- test: `ui/test/answeredcard.test.tsx` "a card whose question is still open after an answer keeps the gold mark and the word Waiting on you" d9cfd34b1ec0
- test: `ui/test/answeredcard.test.tsx` "while the connection is lost a card that says what came of an answer isn't headed Can't tell" cf2f2b095cb9
- test: `ui/test/answeredcard.test.tsx` "an answer that's still being sent as the connection is lost says so under Can't tell, and once the connection is back its result stands there instead" 3da9c8d88b1a
- test: `ui/test/answeredcard.test.tsx` "a card that still waits says in words what became of the answer, whatever the end, and while the connection is lost too" 9ba2204caa38
- test: `ui/test/answeredcard.test.tsx` "while the connection is lost a card without an answer still says that the session's state can't be told" d0fc842fa918
- test: `ui/test/answeredcard.test.tsx` "a card with two questions keeps its mark and word while one of them waits, and has the name alone once both are answered" 652f2df45124
- test: `ui/test/answeredcard.test.tsx` "Try again after a press that bunki-core couldn't check sends the answer once, and so does a double click on it" 0f6e0c5b6984
- test: `ui/test/answeredcard.test.tsx` "an answer withdrawn before it was sent counts as one: its card isn't headed Can't tell while the connection is lost" d261e1c1131d
- test: `ui/test/writetoit.test.tsx` "a recorded answer is followed by what to do if the session that asked has stopped, uploaded or not, before and after the list lets the question go" c5f4474ab2a0
- test: `ui/test/writetoit.test.tsx` "the sentence about a stopped session isn't under an answer that wasn't recorded, or of which bunki can't tell" 1587dd0af3e1
- test: `ui/test/writetoit.test.tsx` "the sentence about a stopped session goes once the list shows the session working, and comes back when it stops again" 6aa4d0f683d0
- test: `ui/test/writetoit.test.tsx` "the sentence about a stopped session isn't there once the session says that it's done for now, will resume by itself, isn't running or hasn't stopped" 2b9c43e6117e
- test: `ui/test/writetoit.test.tsx` "the sentence about a stopped session isn't there while the session can't be written to: it's gone, off the list, or takes no message" 2f9d9eb9ccde
- test: `ui/test/writetoit.test.tsx` "the sentence about a stopped session isn't there while the session is stopped on something in its conversation" fdee5660b8df
- test: `ui/test/writetoit.test.tsx` "the sentence about a stopped session waits until nothing else is open on the card, and is there once for two answers" 7d5b365a018e
- test: `ui/test/writetoit.test.tsx` "the sentence about a stopped session is on a child session's own card, and not under its parent's" 0544783e233d
- test: `ui/test/writetoit.test.tsx` "the sentence about a stopped session goes while the connection is lost, when no message gets through, and is back after that" f722e287d075
- test: `core/internal/api/failedpress_test.go` "TestAPressWithNoListingSendsNothingAndTheNextSendsOnce" 4308958deac2

### see-which-need-blocks

Tell the questions a session is stopped on from the ones it isn't stopped on, and read the ones
it's stopped on first. The question says which it is on resting the pointer on it, and in sight once
it's open. When bunki can't tell which it is, it says so there.

- test: `core/cmd/bunki-core/raisers_test.go` "TestRaiserRoute" 783a90c29d8d
- test: `ui/test/needstop.test.ts` "needStop: holding, not holding, or none, as the raiser's answer and mark say" aa282003734e
- test: `ui/test/waitingscreen.test.tsx` "each need says whether its session is stopped on it, on the card of who raised it" a562b4cb297c
- test: `ui/test/waitingscreen.test.tsx` "a need item is a labelled group Tab reaches, named by its kind word, its stop word and its text" 5a0d94445a34
- test: `ui/test/raisers.test.tsx` "the page reads each need's raiser by name under its tree, skipping a Not running one and one its harness read covers, 4 wait reads in flight at most" a2db5ecfbed7

### get-notified

While another app has the focus, get a desktop notification when a session raises a question through
its workflow and stops on it, unless bunki found the question already there: the first one it sees
from a session that was already listed when bunki started, or one raised before then by a session
bunki doesn't list. A question left open while its session goes on to something else notifies again
only when the session stops on that question again, or after a turn in which it used no tool.
Questions that arrive close together make one notification, and at most one shows every 30 seconds.
When the system refuses notifications, the window says they're off.

- test: `ui/test/notifybatch.test.ts` "notifyBatch gives the contract's batches, which the desktop app's rule takes" 918e028a0662
- test: `ui/test/notifybatch.test.ts` "a question is stopped_on only while a wait in effect names it, while the page's mark goes by the session's own" 93cbde3210ee
- test: `desktop/test/notify.test.mjs` "the contract's batches, taken in order, show the one notification it names" 53e32e5d8c2a
- test: `desktop/test/notify.test.mjs` "a need that becomes stopped-on raises one notification, a second after" 182be09dc44c
- test: `desktop/test/notify.test.mjs` "a need bunki found already there is a baseline: never notified until it moves past and back" fdedda7b06be
- test: `desktop/test/notify.test.mjs` "while a bunki window has the focus the group counts as notified and nothing shows" d0d9d3f21542
- test: `ui/test/bridge.test.tsx` "the list says notifications are off once a refusal turns them off, and a page opened later asks" 726f971cfd55
- test: `ui/test/bridge.test.tsx` "at the end of each wait cycle the page sends a snapshot of the band it drew, never before" 977e9c2ba304
- test: `ui/test/bridge.test.tsx` "the page sends the unfiltered ids after each task list whose ids changed, and only then" 054061c33450
- test: `desktop/test/bridge.test.mjs` "the page's batches and listings go on their channels as they are" 0c6d778d2abb
- test: `desktop/test/notify.test.mjs` "a refusal turns notifications off once, until the app restarts" c7cbfcd95d63
- test: `desktop/test/installed.test.mjs` "Check again on the band says when it found the same answer, and clears the band once Claude Code is signed in, with no restart" 6024b27ce892
- test: `desktop/test/notify.test.mjs` "transitions within a second make one notification naming the oldest, ending \" and 1 more\"" 06279fba95e3
- test: `desktop/test/notify.test.mjs` "at most one notification every 30 seconds: a group closing sooner waits it out, taking in what arrives" dcd7ff4e9d1f
- eye: Only a person sees the desktop show the notification. No test checks the app's own part,
  from what the page sends it to the notification, so look for all of it: with another app in
  front, a session stops on a new question, and one notification naming it shows. The hand run
  opens no window. This never holds up a release.

### open-from-notification

Click a notification, and the window it came from comes forward with the session it's about open. If
that window changes its workspace just then, the session's own workspace opens in a window, without
the session.

- test: `ui/test/workspaces.test.tsx` "a notification of the workspace the window left opens that workspace's window, and shows its session under no other name" 2b7294f30ad2
- test: `desktop/test/notify.test.mjs` "a click goes to the window that sent it while it still shows that workspace, else the one on it, else a new one" eac0bae7eb50
- test: `ui/test/bridge.test.tsx` "a click on a notification selects the session it names" a936fddb484e
- test: `desktop/test/bridge.test.mjs` "a listener hears only what it expects, never the IPC event, and unsubscribes" a17fc88ef8bd
- eye: Only a person can click a notification on a real desktop. No test runs what the app does
  with the click, so look for all of it: the window comes forward, out of minimized too, and the
  session the notification named opens in it. The tests hold only which window is chosen and what
  the page does once it's told. The hand run opens no window. This never holds up a release.

### sessions-know-i-am-here

While a person has a session open in the focused window and is at the keyboard, its workflow
knows it can wait for them, and stops counting on them once they leave. The window says so when it
couldn't tell the workflow.

- test: `core/cmd/bunki-core/e2e_test.go` "TestEndToEndPresenceLease" 7e44ea55a91f
- test: `ui/test/presence.test.tsx` "the page says present for the conversation the rail opens, left when another opens or it goes home" cc1f9cced4c8
- test: `ui/test/presence.test.tsx` "with no counted input for 300 seconds the page says away at the mark, and input says present again" 7a1945488a45
- test: `ui/test/presence.test.tsx` "a blur says away at once and stops the beat" d1b76a7a515e
- test: `ui/test/presence.test.tsx` "the conversation shows the notice while the open session's lease failed" d639ce8faa0f
- test: `core/internal/presence/presence_test.go` "TestAFailedTakeIsFailedAndNotRunAgain" d23ae21d70da
- test: `ui/test/main.test.tsx` "a page started as the window starts it watches the browser it's in, and says when the person is in a session and when they leave" 514c2388d6d7

## Reading a conversation

### read-a-conversation

Open a session and read what it was asked and what it wrote back, latest last: what was sent to it
at the right, what it wrote at the left, and a screen reader hears who wrote each. It opens at the
latest. Pressing the open session in the list again, once or twice, leaves it as it is. When a permission request the window shows is allowed, denied,
declined, or ended in the session, a line there says which (none for one that goes back to the
terminal after 45 minutes), for the newest 200 of that session, until bunki is quit or 256 other
sessions have had such lines since.

- test: `core/cmd/bunki-core/conversation_test.go` "TestConversationFixtures" 3a30084d6112
- test: `ui/test/page.test.tsx` "a conversation shows prompts, bursts, messages, closings and missing closings, oldest first" 8a139ba64bdb
- test: `ui/test/page.test.tsx` "the conversation names the task and shows its request as text" 25bcadfa584c
- test: `ui/test/home.test.tsx` "a second click on the selected session's row leaves its conversation showing, in Tree and in Flat; another row still selects" 5607b50d58aa
- test: `ui/test/permission.test.tsx` "an ended permission request is one line saying how it ended" d069310acbdf
- test: `core/internal/permreq/permreq_test.go` "TestLines" e0c96575350f
- test: `desktop/test/installed.test.mjs` "a permission request shows as a card in the window and Allow once, Deny and Decline and send reach its hook" 566c9273bb7d
- test: `core/internal/permreq/permreq_test.go` "TestLinesKeepTheNewest200" 8b7499c1ef9c
- hand: Give the session a prompt and let it reply, then open its conversation. Passes when the
  prompt and the reply are both there, in order. Hosted tests can't show it: they write the
  record a conversation is read from, and Claude Code may change it.
- test: `ui/test/messagelook.test.tsx` "each message names who wrote it for a screen reader, and shows no name of its kind" 4cab72f2e10b

### see-when-each-message-came

Read over the first message of each day which day it was and when it came: today, yesterday, or
the date. The time of any other message shows with the pointer on it or the keyboard in it.

- test: `ui/test/messagelook.test.tsx` "the day stands over the first message of each day, and only a message begins one" 1d6554910c59
- test: `ui/test/messagelook.test.tsx` "past midnight Today becomes Yesterday, with no new read of the conversation" a06b8f9320d5
- test: `ui/test/times.test.ts` "a day reads Today, Yesterday, then its date, with the year when it isn't this one's" 6d459c458910
- test: `ui/test/messagelook.test.tsx` "the row with the time and Copy takes its room always, and shows on the message under the pointer or with the focus" 48ce9a953e72

### copy-a-message

Copy one message, as it was written, and be told that it was copied or that it couldn't be. A
press within 700 ms after the button came or moved by itself does nothing, nor does one just
after a click that brought the button under the pointer, so the second click of a double-click
on a session copies no message.

- test: `ui/test/messagelook.test.tsx` "Copy gives the message as it was written, says so for a while, and says when it couldn't" 03eac9c61a09
- test: `ui/test/settle.test.tsx` "the second click of a double-click on an entry copies no message that came under it" 441d75088268
- test: `ui/test/settle.test.tsx` "a message's Copy that moved by itself takes ${how} only after ${SETTLED} ms" 7147d3803bce
- test: `ui/test/settle.test.tsx` "a message's Copy that ${who} scrolled into view takes a press ${when}" 8a607f63891d
- test: `ui/test/settle.test.tsx` "the Copy of a message that comes just after the person scrolled takes a press only after ${SETTLED} ms" d19903638b90

### read-back-to-the-start

However long a conversation is, go back through it to the first message, with nothing missing or
shown twice. The first message stands at the top, and a button over the earliest one shown brings
in those before it. When earlier messages can't be read, the window says so and they can be asked
for again.

- test: `ui/test/earlier.test.tsx` "a long conversation opens on its latest window, and Earlier messages walks back to its start with no gap or repeat" 8c0cc9facced
- test: `desktop/test/installed.test.mjs` "a 500-item conversation scrolls from its first item to its last with every item drawn" 8d3c496e7904
- test: `ui/test/earlier.test.tsx` "Earlier messages says it's loading while the read runs, and says so when the read fails" 9f2a384cb08f

### go-to-the-newest-messages

Read further up in a conversation without being moved as new messages arrive. When the window gets
wider or narrower, what's being read stays in view as well as the new width allows. Go back to the newest with one button. It says so when something there
waits for an answer, and goes to that. At the end the conversation goes on with what arrives,
and sending a message goes there too, except in a low window for someone who scrolled on to the
message box. In a low window the lines under the header, the messages and the message
box scroll as one, the header stays, and what arrives while someone types there leaves the field where it is.
Only a request or a question none of whose words would show then comes into view from its start.

- test: `ui/test/boxplace.test.tsx` "on a low window a conversation shows its end over the strip, follows it, and stays with the line being read" a0713013e46f
- test: `ui/test/boxplace.test.tsx` "on a low window a card that arrives while the person types moves neither the field nor the view to itself, and no key in the field answers it" eb423a847253
- test: `ui/test/boxplace.test.tsx` "on a low window ${tall} high with ${count} on it, ${name} coming while the person types leaves the field where it is" df365ae1d016
- test: `ui/test/boxplace.test.tsx` "on a low window ${name} that comes under a person at the box shows from its start when none of its words would show, and the focus stays in the field" 5ecce22c4b98
- test: `ui/test/boxplace.test.tsx` "on a low window a request leaves a person who scrolled up where they read, ${name}" 1eeebcbd9301
- test: `ui/test/boxplace.test.tsx` "at 480x320 a whole line of a request's command shows over Allow once with the field in view, with ${draft}" c00cc2670214
- test: `ui/test/boxplace.test.tsx` "the button over the column's end shows once the end is out of view, names what waits, and goes to it" d5a18f38746c
- test: `ui/test/misclick.test.tsx` "the button to the newest end takes no press for 700 ms after it comes" 811dd45b9736
- test: `ui/test/boxplace.test.tsx` "scrolled up with a long message cut by the upper edge, another width leaves the first item whose start shows where it is" 67e453d66d76
- test: `ui/test/boxplace.test.tsx` "scrolled up in a message that fills the view, another width leaves the line at the upper edge there" 3fb091687de2
- test: `ui/test/boxplace.test.tsx` "a message sent while scrolled up takes the view to the end, where it shows; a refused one leaves the view" 4f1e633a65f9
- test: `ui/test/refresh.test.tsx` "scrolled up into older items, the view stays put as new items arrive below, and goes with them at the end" 8740db132cd9
- test: `desktop/test/installed.test.mjs` "a conversation opens on its last message over the box, which stays put, and scrolled up nothing that arrives moves the line being read" aee57deeaee5

### read-formatted-messages

Read what the agent wrote with its headings, lists, tables, code and emphasis drawn as such. What
a person wrote stays as they typed it.

- test: `ui/test/markdown.test.tsx` "the closing message renders as Markdown and a person's prompt stays plain" 76f36eab73be
- test: `ui/test/markdown.test.tsx` "a message the agent writes mid-turn renders as Markdown, as the closing message does" e2e2e83c23ac
- test: `ui/test/markdown.test.tsx` "strong, emphasis and strikethrough render as those elements" 19eff3de6e97
- test: `ui/test/markdown.test.tsx` "a fenced code block keeps its lines as written" d086f54452f0
- test: `ui/test/markdown.test.tsx` "lists render as lists, nested and ordered" 0b60730b6d3a
- test: `ui/test/markdown.test.tsx` "headings, quotes and rules render as those elements" 1e367ad47bc9
- test: `ui/test/markdown.test.tsx` "a table renders as a table, with its alignment as a class (bunki#67)" e48104469506

### read-the-header

Over a conversation, read the session's name, its state and the workflow step it's at, however far
the conversation is scrolled and however low the window. A name that's cut off, and the step's own
name, show whole with the pointer on them or on reaching them with Tab. What else there is to say,
such as the wait or a removal that was refused, stands in lines under it, which never scroll by
themselves.

- test: `ui/test/conversationheader.test.tsx` "the header has the name, then the state's word, a dot and the last active workflow's step in words" 7d95c51f9bb9
- test: `ui/test/conversationheader.test.tsx` "the raw name of the step shows while the pointer is on it and while it has the focus" ba0eff56147e
- test: `ui/test/conversationheader.test.tsx` "a name cut off can be read in full by pointer and key, and one that fits takes no Tab" a51bbeab9f39
- test: `ui/test/conversationheader.test.tsx` "the lines under the header are no stop for Tab: their box never scrolls" 6a1892da0ce0
- test: `ui/test/messagelook.test.tsx` "adding up the styles, nothing over the messages scrolls by itself or is cut off, with every line there at its longest: ${width}x${height}" f322a5e59492
- test: `ui/test/remove.test.tsx` "the notice of a removal stands among the lines under the header, and the header and the question outside every box that scrolls" c5802be78dbe

### show-tool-calls

See what a session ran, and what an opened agent ran, where in the conversation and how each call
stands, or hide those rows again, from the menu in the conversation's header or with Ctrl+O. A
conversation opens with them in view.

- test: `ui/test/moremenu.test.tsx` "the dots open the menu, which offers what there is and nothing else" cfc4fabc9777
- test: `ui/test/tools.test.tsx` "what a session ran shows at first and Ctrl+O hides and shows it, with ${what} in view throughout" 18bdb53c61d7
- test: `ui/test/page.test.tsx` "a conversation shows prompts, bursts, messages, closings and missing closings, oldest first" 8a139ba64bdb
- test: `core/cmd/bunki-core/conversation_test.go` "TestConversationFixtures" 3a30084d6112
- test: `ui/test/handedon.test.tsx` "what's hidden in one session's conversation shows in the next one opened" a7e8cfe1c250
- test: `ui/test/runs.test.tsx` "a call's end in an earlier part shows with no press, and moves nothing" 19de02e4e34c
- test: `ui/test/agentpane.test.tsx` "hiding what the session ran hides what the opened agent ran too, and its last line stays" 92d0839d1e2f

### read-what-a-call-gave

Press a row of what a session ran and read in the pane what that call was given and what came
back, also a long one's beginning and end, or why there's nothing to read. A row of several calls
lists them first, and one picked there counts as the row opened. The row is marked until another
row, an agent or the list of agents is opened from the conversation, or an agent from that list or
a file of an agent's row in the pane, though not while the pane is folded, and a session shows its
open row again when you come back to it. Where the pane has no room it covers the conversation, and
going back leads to the row. In an opened agent the rows open the same way, with a way back to that
agent.

- test: `ui/test/openoutput.test.tsx` "a press on a row opens its text in the pane and marks the row, and a second press leaves it open" 4b120cb6b030
- test: `ui/test/openoutput.test.tsx` "a row of several files lists them, and one of them opens" b05138a540fd
- test: `ui/test/openoutput.test.tsx` "a call of an earlier part has that part read again, not the newest" d718630f70f4
- test: `ui/test/openoutput.test.tsx` "a running call shows its result once it has ended, without a press" 1ef6d2fbd6bb
- test: `ui/test/openoutput.test.tsx` "a running call's result shows without a new read of the conversation" 380b0c638138
- test: `ui/test/openoutput.test.tsx` "a call that the record lost says so, and one whose part couldn't be read can be tried again" c31ab5903de8
- test: `ui/test/openoutput.test.tsx` "another session shows none of it, and the first one's row is open again on the way back" caefd661153b
- test: `ui/test/openoutput.test.tsx` "a lost connection keeps the row open and says that it may have changed" 181a47d95a15
- test: `ui/test/openoutput.test.tsx` "where the pane has no room it covers the conversation, and the way back leads to the row" e88256f17c32
- test: `ui/test/outputtab.test.tsx` "a read that failed can be tried again, and other reasons can't" 401eac668d14
- test: `ui/test/agentoutput.test.tsx` "a row of an opened agent opens the agent's call, and the way back leads to that row" abf418b58cf2
- test: `ui/test/agentoutput.test.tsx` "an agent's row of several files leads to one, to the list and to the agent" 512b8dd3c007
- test: `ui/test/agentoutput.test.tsx` "a call that bunki-core no longer knows shows once the agent's conversation is read again" e978b16c1696
- test: `ui/test/agentoutput.test.tsx` "a call that started an agent the page can't match opens the list of agents" 3e3ecdbc046c
- test: `ui/test/agentoutput.test.tsx` "one row at most is marked, the one opened last, on every tab" 4bc296f472ed
- test: `ui/test/agentoutput.test.tsx` "no row is marked while the pane is folded, by hand or for want of room, and the mark is back with the pane" 64a62a78a1f9
- test: `ui/test/agentoutput.test.tsx` "folding the pane and opening it draws no item of the conversation again" 35eaf2e0652c
- test: `ui/test/agentoutput.test.tsx` "each session has its own row opened last, marked on the way back to it" 4af138b95104

### see-what-it-does-now

While a session is working, read under its messages what it's doing and for how long, and how many
other calls run beside that.

- test: `ui/test/runs.test.tsx` "the line of what a session does now follows the state in the header, and hides with nothing" 234be89488be
- test: `ui/test/workingline.test.tsx` "one call at work for 40 seconds, counting on with nothing else drawn again" 76a258286977

### show-earlier-rows

In a long run of calls, which shows its last five rows, open the earlier ones in place and hide
them again.

- test: `ui/test/runs.test.tsx` "opening a long run's earlier rows leaves the button where it is, ${where}" 8e488bf54491
- test: `ui/test/runs.test.tsx` "in a conversation shorter than its column, opening a run's earlier rows leaves the button where it is, ${fits}" 445cbb80c9fa

### keep-conversation-without-record

Go on reading an open conversation, what the session ran included, when its record goes.

- test: `ui/test/runs.test.tsx` "an open conversation whose record goes keeps its messages and rows, with the sentence for that under them" 8dc64ca2f1a8

### follow-workflow-steps

For a session running a workflow, read which step it's at beside its state in the header, and in the
pane's Steps tab every step it went through, with the time it entered each. When the step can't be
read, the tab says so.

- test: `core/cmd/bunki-core/steps_test.go` "TestStepsRoute" 3bf82bd2d8d7
- test: `core/cmd/bunki-core/stepsfixtures_test.go` "TestStepsFixtures" 5b05159ac563
- test: `ui/test/steps.test.tsx` "a running workflow and its history show in the Steps tab, and neither in the conversation" d10acb43aeb5
- test: `ui/test/steps.test.tsx` "a run's step history lists every state it entered with its time, oldest first, repeats kept" 17bf8490d4e6
- test: `ui/test/steps.test.tsx` "an unreadable answer says the step can't be read" efd26484d12f
- hand: Read the steps, the needs, the wait and the mode of a session that runs no workflow.
  Passes when koto answers each in the shape bunki reads. It doesn't show a running workflow's
  steps, since this session has none. Hosted tests can't show it: their koto is a stand-in, so
  they can't notice a real one changing its answers.

### see-the-agents

In the pane, see the agents a session started and those they started in turn, each with its name,
its state and who started it, those at work first. A new agent, or an agent's end, shows within 10
seconds. When the agents can't be read, or the connection is lost, the window says so and no agent
is left as working.

- test: `ui/test/agentpane.test.tsx` "the pane has Agents left of Steps, and shows the session's agents" 53d4730587fa
- test: `ui/test/agentstab.test.tsx` "each row says its agent's name, its state's word and who started it" d2294d1c7493
- test: `ui/test/agentpane.test.tsx` "an end shows on the row at the next read, and after the connection is lost no agent is left Working" eb9e206f863d
- test: `ui/test/agentpane.test.tsx` "another session shows nothing of the former's agents, also when an answer comes late, and each keeps what was opened" 7a16dafe7d83

### read-an-agent

Open an agent from that list and read what it was asked, by whom, and its conversation as it goes
on. All agents leads back to the list, at the same place. After a look at another tab of the pane, the
agent shows the line that was being read again. An agent takes no messages, and its last
line says where to write.

- test: `ui/test/agentview.test.tsx` "opening an agent takes the focus to All agents, and going back brings it to the row, at the place the list was" 6ec83bdc177d
- test: `ui/test/agentview.test.tsx` "an agent that shows again stands at the line that was being read, also once it has written more" 650fa3328d37
- test: `ui/test/agentview.test.tsx` "Asked by names the session or the agent that started it, and only what's known" 6838034b0c64
- test: `ui/test/agentview.test.tsx` "each state has its word in the head and its line at the end" 1dc56afd3890
- test: `ui/test/agentview.test.tsx` "a record is said to be gone only when the core says so, and a failed read says it couldn't be read" e65ebe535dcd

### open-an-agent-from-the-conversation

In the conversation, see an agent's name and state on the row of the call that started it, and press
the row to open the agent beside the conversation. The row is marked while its agent is what was
opened last there, though not while the pane is folded. In a window with no room for that, the agent
covers the conversation, and going back leads to the same row.

- test: `ui/test/agentpane.test.tsx` "the row of a call that started an agent has the agent's name and state, and its press opens it beside the conversation" 41f324b24563
- test: `ui/test/agentpane.test.tsx` "without room the agent covers the conversation, and going back gives the focus to its row" 55e2c7eee987
- test: `ui/test/agentpane.test.tsx` "an agent opened over the conversation keeps its name, state and starter while the list is read again" fb2135d88da1
- test: `ui/test/agentpane.test.tsx` "a row that can't be matched to an agent opens none and claims no more than its call" bf9e9226c36f

### show-the-pane

Have a pane at the right of a conversation, open at first. Its Steps tab has the steps of the
workflows running in that session: which are done, which one it's at, and when each began. Under
the pointer, or on reaching it by key, a step shows the workflow's own name for it and the day and
time in full. The button at the right end of the title bar folds the pane away and opens it again.
Another session keeps the pane as it is, with that session's steps. In a narrower window the pane
gets narrower, then folds, before the list does, and comes back with the room.

- test: `ui/test/pane.test.tsx` "the pane is open beside a conversation from the start, 352 wide, with its session's steps, and no other view has it or its button" 35bd77484c33
- test: `ui/test/pane.test.tsx` "the button stands last in the title bar, folds the pane away and opens it again, and keeps the focus" 4d297fad254a
- test: `ui/test/pane.test.tsx` "a narrower window narrows the pane to 320, folds it, and folds the list last, and room brings all of it back" 735a3dc8e7f1
- test: `ui/test/pane.test.tsx` "a session picked brings the conversation back from under the pane, and a pane beside it stays with that session's steps alone" 1c2e52cccfb2
- test: `ui/test/sidepane.test.tsx` "the steps stand oldest first, ticked but for the current one, with the day of a time that isn't today's" d65aaac7fca7
- test: `ui/test/sidepane.test.tsx` "a step's name as koto has it and its full time show by pointer and by key" 1148c4a4565c
- test: `ui/test/sidepane.test.tsx` "none, unreadable and a lost connection are each said in a sentence, and nothing is said before the first read" 8379e9b33105

### expand-the-conversation

Give the conversation all the room there is: a button in its header folds the list and the pane,
and what waits on the person stays in sight in the icon bar. Pressed again, it brings back what was
there before, and its name says what that is: the list, the pane, or both. A list the person had
folded before stays folded. With both folded by hand it leads back too. Opening the pane ends it. In
a window too narrow for the list the button isn't there.

- test: `ui/test/pane.test.tsx` "the button in the conversation's header expands it: the pane and the list fold, and a second press brings both back" 57bc76d03b88
- test: `ui/test/pane.test.tsx` "a list the person folded before expanding stays folded: only the pane comes back, and the tip says so" e4f2638fe936
- test: `ui/test/pane.test.tsx` "a pane opened while the conversation is expanded ends that, and the way back from the next press is the pane alone" 721e2e2b88e1
- test: `ui/test/pane.test.tsx` "with the list and the pane folded by hand the header's button leads back, and after a new start to the list" b50b916950b6
- test: `ui/test/pane.test.tsx` "where the list has no room the header has no such button, and its focus goes to the conversation" bc86016f8d56

### read-the-pane-large

Give the pane the conversation's place, to read it large, and go back. A pane opened in a window
with no room for it beside the conversation takes that place too, until there's room. The way back
is its button, Escape, the title bar's button, or picking a session. After Escape the keyboard's
focus is on what opened it there. What was typed in the conversation is still there, and the
session goes on counting the person as there.

- test: `ui/test/pane.test.tsx` "opened without room the pane covers the conversation until it's left, and is beside it once there's room" 7bd7c2c3843d
- test: `ui/test/pane.test.tsx` "the pane enlarged stays so at every width, and its button leads back beside the conversation" e592e847838b
- test: `ui/test/pane.test.tsx` "the conversation under the pane can't be reached, keeps what's typed in it, and is the same one afterwards" 3ffc1024ae54
- test: `ui/test/pane.test.tsx` "the person counts as present while the pane covers the conversation" 1c81671dbb21
- test: `ui/test/pane.test.tsx` "Escape puts away a list, then goes back from the pane, then leaves the conversation" 4c62fe652772
- test: `ui/test/pane.test.tsx` "Escape gives the focus back to what opened the covering pane, wherever it went since" 8dc4d1d9b855
- test: `ui/test/pane.test.tsx` "where the pane was, the conversation takes no press for 700 ms, and all of it none when the pane went by itself" 4352683af275

### set-the-pane-width

Make the pane wider or narrower by dragging its edge or with the arrow keys, from 320 pixels to
where the conversation has 400. Its width, whether it's open and the tab
it shows are the same at the next start, for each workspace.

- test: `ui/test/pane.test.tsx` "the pane's edge follows the arrow keys from 320 to where the conversation has 400" f3ed5a58d4eb
- test: `ui/test/pane.test.tsx` "the tab last picked comes back at the next start, for each workspace, and the first one shows until then" 8ac854b02e18
- test: `ui/test/pane.test.tsx` "a remembered tab that isn't there falls back to Steps, and stays remembered" a144cbf52dc8
- test: `ui/test/pane.test.tsx` "a drag of the pane's edge moves it as it goes and is written once at its end" 5de6f329954e
- test: `ui/test/pane.test.tsx` "the pane and its width come back at the next start, and neither the list's choice nor the pane's writes over the other" d759db3a47d2
- test: `ui/test/pane.test.tsx` "a window that changes its workspace takes that one's pane, and leaves nothing of the enlarged one behind" ba0d1aea2218

### told-why-nothing-shows

When a conversation has nothing to show, read why: nothing is recorded yet, the record can't be
read, another agent wrote it, the session is no longer listed, or it was started with a command its
workspace doesn't have. Where only a part of the record is too long to read, the conversation says
at that place that something is left out.

- test: `core/cmd/bunki-core/conversation_test.go` "TestConversationFixtures" 3a30084d6112
- test: `ui/test/omitted.test.tsx` "a part left out shows as a notice at its place" 6cae3cf04d7e
- test: `ui/test/page.test.tsx` "conversation statuses each get a message" f24eac7a2768
- test: `ui/test/runas.test.tsx` "a session that stopped on an unknown command says so instead of showing nothing" 9ece452012af
- test: `core/internal/transcript/unknowncommand_test.go` "TestConversationShowsAnUnknownCommand" a55800304766
- test: `ui/test/refresh.test.tsx` "a selected task that drops out of the list keeps its conversation until another is selected" df7e930cb834
- test: `core/internal/api/api_test.go` "TestGuard" 222a3e60a814

### stay-up-to-date

Leave the window open and new sessions, messages and states show by themselves within seconds,
without moving what's being read. There's no button for it. After the window has taken a new
sign-in, a late refusal of the old one closes no session and loses no half-written request.

- test: `ui/test/refresh.test.tsx` "every 5 seconds, with no action, new tasks and new conversation items appear" 3e7c12d0bd97
- test: `ui/test/workspaces.test.tsx` "the title bar has the wordmark and the workspace's name, and no other button" bcf22203d41f
- test: `ui/test/refresh.test.tsx` "scrolled up into older items, the view stays put as new items arrive below, and goes with them at the end" 8740db132cd9
- test: `ui/test/changes.test.tsx` "a session that isn't open reads Waiting on you in its row and the count soon after it asks" e10b2acb6e0f
- test: `core/cmd/bunki-core/promptness_test.go` "TestPromptness" b8dd691a41c6
- test: `ui/test/window.test.tsx` "a session opened with the new credential stays open when a read with the old one is refused late" 221eaee313fc
- test: `ui/test/window.test.tsx` "a ${what} refused with the old credential after the page took the new one changes nothing" b21488afef3d

### told-when-out-of-date

When the window can't get fresh answers, read that it can't, while the sessions and the conversation
it last showed stay. Once it says the list of sessions is lost, no session is shown in a state bunki
can't vouch for, the window says what waits on the person can't be read and gives no number for it,
and it sends no message and starts no session until the list is back.

- test: `ui/test/home.test.tsx` "with the connection lost and ${what}, the list and Overview give no number and say so, until it's back" 5845a2a7de95
- test: `ui/test/lost.test.tsx` "a failed poll says the connection is lost once, marks every task Can't tell and stops sends until a poll answers" 76a5a154ae4c
- test: `ui/test/lost.test.tsx` "while the connection is lost Start is disabled and a start is refused before it's asked for" 6ea829f945c7
- test: `ui/test/overviewpage.test.tsx` "an Overview opened after the connection was lost has the groups from before it" 28900813b14f
- test: `ui/test/overviewpage.test.tsx` "an open conversation's header reads Can't tell while the connection is lost, and after it until the session's wait is read again" cd540ee73900
- test: `ui/test/overviewpage.test.tsx` "once the connection is back, a session reads Can't tell on Overview and in the list until its wait is read again" ea9e0b1b546d
- test: `ui/test/refresh.test.tsx` "a failed refresh keeps what the page shows and says bunki isn't responding once, until both answer" 5aed9dd9cfea
- test: `ui/test/handedon.test.tsx` "Start goes off in an open form once the list is lost, and comes back with it" e83fbe23caec

## Acting on a session

### send-a-message

Write a message to a session that has finished its turn, isn't running or is marked Can't tell, and
send it. The session gets exactly that text. The box is empty at once and keeps the focus. When
the answer takes longer than half a second, a line over it says Sending and the text until the answer. A
line says that it was sent. A press on the arrow while it's off, as with an empty box, puts the focus
in the field. What's typed meanwhile stays, and
Enter and the arrow send nothing before the answer. When a click
opens the session and the arrow comes where that click was, or just beside it, a click on the arrow
does nothing for 700 ms, so a double-click on a session doesn't send the draft in its box. The same
holds when the arrow comes later than the session. After bunki puts a text into the box, one that was
refused, handed back or withdrawn, a click on the arrow does nothing for 700 ms either, also one
that began before, so nobody sends a text they haven't seen, and a double-click on the arrow doesn't
send a refused one twice. Enter and Space on the arrow send at once. In the
field Enter sends too, and Shift with Enter starts a new line. An Enter that belongs to a text being
put together by an input method or a dead key, or that repeats while it's held down, sends nothing.
Three lines of a long notice over the field show, and Show all puts all of it into the conversation until
Show less. The view goes on to the end when all of the text still fits there.
Several notices at once share one such text: why nothing can be sent, then in a short line that the message may have arrived, then the others, the newest first,
and last the whole warning that it may have arrived.

- test: `ui/test/boxplace.test.tsx` "all of a notice's text shows in the conversation, with the view and the focus, and goes again${low ? ", also on a low window" : ""}" 8279ffef9d64
- test: `ui/test/boxplace.test.tsx` "${what}, once all of it is asked for" 34015b4022b7
- test: `ui/test/boxplace.test.tsx` "the view stays at the end as another text takes the place of ${what}, with Show all under both" 213d9c9c2152
- test: `ui/test/boxplace.test.tsx` "with two whole texts open in the conversation, ${goes} goes and the other stays where it's read" fd42f4dbb7da
- test: `ui/test/drafts.test.tsx` "a short line that a text may have arrived stands first, over a long newer refusal and the whole warning" 8d13ae02db8b
- test: `ui/test/held.test.tsx` "a warning that a message may have arrived is said in one short line where other notices stand with it, and in full where it's alone" d2e654b40d02
- test: `ui/test/boxplace.test.tsx` "several notices share one text of three lines, the warning that a message may have arrived first" 1385469affa6
- test: `core/cmd/bunki-core/send_test.go` "TestSendMessage" 5fe13c88cfde
- test: `ui/test/session.test.tsx` "sendMessage posts the text now to the task's own path" 19ee0200515e
- test: `ui/test/session.test.tsx` "a delivery clears the box and shows the text as sent; other answers keep it" b224467b367c
- test: `ui/test/session.test.tsx` "notices show the sentence and niwa's detail as text" 394e4665f010
- test: `ui/test/lost.test.tsx` "a failed poll says the connection is lost once, marks every task Can't tell and stops sends until a poll answers" 76a5a154ae4c
- test: `ui/test/held.test.tsx` "Enter with ${what} sends nothing" b78e8a2dc67b
- test: `ui/test/held.test.tsx` "Enter while a dead key waits for its letter sends nothing, and the next one sends" f6700dca68db
- test: `core/cmd/bunki-core/send_test.go` "TestSendToASessionNotRunningOrUnknown" 6290e0c16119
- test: `ui/test/cannotmessage.test.tsx` "a message to a session marked ${mark} goes out at once, and shows as sent" 8982834d8271
- hand: Send a message once the session's turn has ended. Passes when the send answers
  delivered and the session replies to that text. Hosted tests can't show it: their niwa is a
  stand-in, and no session answers.
- test: `ui/test/settle.test.tsx` "the second click of a double-click on an entry doesn't send the draft in the box that came under it" 76fe446d41dc
- test: `ui/test/settle.test.tsx` "the second click of a double-click on an entry doesn't send the draft when the arrow comes just beside the pointer and ${what}" 024cb37b4019
- test: `ui/test/settle.test.tsx` "the arrow takes a click at once in a session opened from the list, away from the pointer" eff2c67d8e77
- test: `ui/test/settle.test.tsx` "the arrow takes ${how} at once in a session just opened" 7a55432ce0c4
- test: `ui/test/settle.test.tsx` "the arrow takes a click right after ${what}" c92417053b47
- test: `ui/test/settle.test.tsx` "a click on the arrow that ends a letter composed with ${how} doesn't send the text that waited for it" 2862089b9ba7
- test: `ui/test/settle.test.tsx` "a click on the arrow that ends a letter composed with ${how} sends at once when no text waits" ce47f26c6776
- test: `ui/test/settle.test.tsx` "the second click of a double-click on the arrow doesn't send a text again that was refused in between" faff48533c0f
- test: `ui/test/settle.test.tsx` "a click on the arrow right after a waiting message is withdrawn doesn't send its text" 27f4b3a06b91
- test: `ui/test/settle.test.tsx` "${what} sends a text at once that the page has just put into the box" d5728db50d27
- test: `ui/test/settle.test.tsx` "typing, emptying the box and sending leave the arrow the one it was for the guard, and a text the page puts in doesn't" f9a8c928c540
- test: `ui/test/drafts.test.tsx` "at the press the box is empty, and a line comes that says what's being sent, until the answer" 954357bdd408
- test: `ui/test/drafts.test.tsx` "the line that says what's being sent stands over the field, and so does the one that it was sent" b5af2532be74
- test: `ui/test/drafts.test.tsx` "Enter twice sends once, and Enter during a send sends nothing and keeps the words" b80620fb615c
- test: `ui/test/drafts.test.tsx` "a send with the focus on the arrow puts it in the field, once" 18be3edbd15c
- test: `ui/test/drafts.test.tsx` "a press on the arrow while it's off goes to the field, and its hover text stays" 7a58b0afd9cd

### hold-a-message

Leave a message for a session that's working, or waiting on a person, to get when its turn ends, or
take it back before then. Enter and the arrow do that whenever the session works or waits, and the
arrow's hover text says so. The box is empty at the press here too. When the answer takes longer than
half a second, a line over it says Sending and the text until the message is held. The message
stands at the conversation's end with a dashed edge, over an
open card, and "Withdraw" under it puts its text back in the box. At the turn's end it says that it's
being sent, and stays until the conversation shows it as sent. Its buttons take no press for 700 ms
after they come, move or change, "Interrupt and send now" turning into "Decline and send" included,
nor does anything where they stood once the message is an ordinary one. Right after
the session opens the arrow is held back from a double-click, as when sending a message. The field
and the arrow stay where they are as a turn starts or ends. When bunki fails to take back a message it
still holds, the window says so. A second message left while the first still waits is added to it, and one sent at once to a
session that turns out to be busy is held too. So is one sent, as an interrupt or not, to a session
that has meanwhile stopped on a person: it declines nothing, and the window says why it waits. An
earlier message bunki handed back is kept as well, also across a restart, and shows first. A message
held for a session no longer listed shows under the session list, where it can be cleared once it
was sent.

- test: `ui/test/held.test.tsx` "the list says when held messages couldn't be read and shows those of unlisted tasks" b496a776a5c4
- test: `ui/test/held.test.tsx` "an unlisted task's delivered message shows as sent with its declined calls, and its notice is cleared" 20a9c2771b99
- test: `core/cmd/bunki-core/held_test.go` "TestHeldMessages" b94d7570a2c3
- test: `core/cmd/bunki-core/held_test.go` "TestHeldBesideReturned" 13e622d5582a
- test: `core/cmd/bunki-core/held_test.go` "TestSendModes" fd66931dea37
- test: `core/cmd/bunki-core/held_test.go` "TestHeldMessageAfterAnInterrupt" a84772c86799
- test: `ui/test/held.test.tsx` "a message is held while the session works or waits, and only one that works can be interrupted" c5bb7683e7d3
- test: `ui/test/held.test.tsx` "once an interrupting send is ${answer.result}, the next one goes back to waiting for the turn's end" 1898475e8ff2
- test: `ui/test/held.test.tsx` "the held message shows with Withdraw while it waits, and without once it's being sent or sent" e8ab9a4584e0
- test: `ui/test/held.test.tsx` "two messages held one after the other stand as one, with a blank line between them and the buttons once" 2da7f29d5613
- test: `ui/test/held.test.tsx` "the message at the conversation's end goes as the conversation shows it as an ordinary one, not for the same words sent before" 21a509663fee
- test: `ui/test/boxplace.test.tsx` "the waiting message ${name} stands after the newest item, and coming, being sent and going it moves neither the box, nor the card, nor the line being read" ca6bba8b3c5a
- test: `ui/test/misclick.test.tsx` "${name} takes no press for ${SETTLED} ms after the waiting message comes" 01cf491d3b41
- test: `ui/test/misclick.test.tsx` "${name} takes no press for ${SETTLED} ms after it moves, nor one begun before that" bf6610845003
- test: `ui/test/misclick.test.tsx` "a press where ${name} just was reaches nothing as the waiting message becomes an ordinary one" f7a236c7a20f
- test: `ui/test/settle.test.tsx` "the second click of a double-click on ${name} opens no link that came there, and one 900 ms later does" d312a99f1b39
- test: `ui/test/settle.test.tsx` "a link opens at once where the person scrolled Withdraw away" bcc9a80b4101
- test: `ui/test/misclick.test.tsx` "Withdraw takes no press for ${SETTLED} ms after another message takes the place of the one it was for" e45fecbd9263
- test: `ui/test/misclick.test.tsx` "a card that moves as the waiting message goes takes no press until it has settled" 91f067150197
- test: `ui/test/held.test.tsx` "withdrawing puts the held text back in the box" a8a09e7ee57c
- test: `ui/test/settle.test.tsx` "the second click of a double-click on an entry doesn't press ${name}, which came under it" 826f83306f43
- test: `ui/test/waiting.test.tsx` "the box of a Waiting task offers nothing that declines the wait, and Send says a message waits" 3544ca8d12ac
- test: `ui/test/removeclicks.test.tsx` "${width} px: with a permission request waiting, a double click on ${name} sends none of the text in the message box and leaves the request" 777a133d50d9
- test: `ui/test/lost.test.tsx` "a task that can't take messages shows the sentence over the field and no Send, and its held message can still be withdrawn" 98149563307f
- test: `core/internal/api/held_test.go` "TestHeldElsewhereCarriesTheState" f3fb220a11c0
- test: `ui/test/handedon.test.tsx` "${label} on the ${message.state} message of a session no longer listed reaches bunki-core, and the list is read again without it" 197dedfdbadc
- test: `ui/test/held.test.tsx` "a message sent at once to a session that turns out to be busy leaves the box, and the window says it's held" 8954acac0ce6
- test: `core/internal/api/interruptwaits_test.go` "TestInterruptNeverDeclines" ac930aab1f31
- test: `core/internal/api/interruptwaits_test.go` "TestAnInterruptHeldForAWaitGoesAtTheTurnsEnd" aaedd4358aec
- test: `core/internal/api/interruptwaits_test.go` "TestInterruptNeverDeclinesInAnOwnSession" d03a7327562c
- test: `core/internal/api/interruptwaits_test.go` "TestPlainSendNeverDeclines" 795133311d3f
- test: `core/internal/api/interruptwaits_test.go` "TestPlainSendNeverDeclinesInAnOwnSession" c6d3a75ac76b
- test: `ui/test/held.test.tsx` "a plain send that finds the session waiting on the person is held, and the window says that's why" da5d66ebe148
- test: `ui/test/held.test.tsx` "an interrupt that finds the session waiting on the person is held, and the window says that's why" fc322861e228
- test: `ui/test/held.test.tsx` "a withdrawal that fails says so and leaves the held message where it is" 3ac0db30469d
- test: `ui/test/held.test.tsx` "why a message is held follows the session: one that worked and now waits says it waits" e5e06ac88cb4
- test: `ui/test/settle.test.tsx` "${wide} wide, a click meant for Interrupt and send now declines nothing within ${SETTLED} ms of the button saying Decline and send" ec7e4b4da500
- test: `ui/test/settle.test.tsx` "${wide} wide, a click where Interrupt and send now turns into Decline and send in one update does nothing, and one 900 ms later declines" 3fa2b1dff07c
- test: `ui/test/boxplace.test.tsx` "nothing stands under the message field, and the styles give 20 pixels under it, or 4 on a low window" 0d169f529abd
- test: `ui/test/boxplace.test.tsx` "the field and the arrow stay where they are as the session starts, works, waits and ends its turn, with a text and without" a2eb14b07fd8
- hand: Hold a message while the session works, restart bunki-core, let the turn end. Passes
  when the message is still held after the restart and the session then answers it. Hosted
  tests can't show it: their niwa is a stand-in that decides itself when a session is busy.

### interrupt-a-session

Stop what a working session is doing and give it a message to act on instead: with Command on a Mac
and Control elsewhere, held with Enter or with a click on the arrow (on a Mac Control works with
Enter too), or afterwards with "Interrupt and send now" under a message that waits. The arrow's hover
text names the keys. While the session waits on a person the keys hold the message and decline
nothing. The focus is in the field afterwards. A message sent this way goes once, also when two
windows send it, and one that can't go comes back to the box with the reason.

- test: `core/cmd/bunki-core/held_test.go` "TestSendModes" fd66931dea37
- test: `core/internal/api/requests_test.go` "TestSendWhileWaiting" 05c8704ea707
- test: `ui/test/held.test.tsx` "a message is held while the session works or waits, and only one that works can be interrupted" c5bb7683e7d3
- test: `ui/test/held.test.tsx` "once an interrupting send is ${answer.result}, the next one goes back to waiting for the turn's end" 1898475e8ff2
- test: `ui/test/held.test.tsx` "marked ${mark}, Enter and a click send as ${plain}, with Control or Command as ${atOnce}" 8668595cd253
- test: `ui/test/held.test.tsx` "Control-click on the arrow on a Mac sends nothing, and the browser shows its menu" 8f31e29b1ad3
- test: `ui/test/held.test.tsx` "Send says how a message goes at once only while there's work to interrupt, with this system's key" ffcee0a827d9
- test: `ui/test/held.test.tsx` "marked ${mark}, with ${open} open, the waiting message offers ${offers}" 4d4e8b21350c
- test: `ui/test/held.test.tsx` "that the request was declined stands before the sent text, so a text of three lines doesn't push it behind Show all" c847ecd56ed3
- test: `ui/test/held.test.tsx` ""Decline and send" ${declined ? "says that the request was declined" : "that declined no request says nothing of one"}, and has the page read again" 3fa322eccaed
- test: `ui/test/held.test.tsx` "${label}${waitsId === undefined ? "" : " on a request"} sends the message once by its id, and it says Sending until the list has what came of it" 32436faa493b
- test: `ui/test/held.test.tsx` "${label} pressed twice before the first answer sends once" 8694f0bdf21d
- test: `ui/test/held.test.tsx` "${DECLINE_AND_SEND} names the request it was pressed for, though another takes its place before the message goes out" 4be0826ec833
- test: `ui/test/held.test.tsx` "a message that couldn't be sent at once goes back to the box with the reason, after what's there" 75a50dd77290
- test: `ui/test/held.test.tsx` "${label} pressed from the keyboard leaves the focus in the message field as the buttons go" 50f324bc3dfd
- test: `core/internal/api/sendheld_test.go` "TestSendHeldNow" efe5e3e1c110
- test: `core/internal/api/sendheld_test.go` "TestSendHeldTakesOnlyTheSessionsOwnWaitingMessage" 04b05f065631
- test: `core/internal/api/sendheld_test.go` "TestSendHeldTwiceSendsOnce" 2bfaa869beb5
- test: `core/internal/api/sendheld_test.go` "TestSendHeldFromManyWindowsAtOnce" 725007e5cad6
- hand: Interrupt the session with a message while a command it runs hasn't finished. Passes
  when the session replies to the message and the command was never let finish. Hosted tests
  can't show it: whether a turn really stops is up to niwa and Claude Code.

### told-why-not-sent

When a message can't be delivered, read why in the window, with the text still there, or only that
it wasn't sent when more than 128 KiB of text bunki handed back already waits for that session.
When bunki can't tell whether niwa delivered it, or couldn't read niwa's answer, it says so, and
whether to look at the conversation or the session list before sending it again. Once a session is
marked gone, a line saying so replaces its message box, or stands over the field when something was
typed there or a message is on its way. What was typed stays to be copied, without the arrow. A held
message that couldn't go to it shows under the session list, with why and its text, until it's taken
back.

- test: `core/cmd/bunki-core/copy_refusal_test.go` "TestCopyRefusalOfAMessageSentNow" 97b1ecf2ee76
- test: `core/cmd/bunki-core/copy_refusal_test.go` "TestCopyRefusalOfAHeldMessage" 3c681e9d7baa
- test: `core/cmd/bunki-core/send_test.go` "TestSendMessageRefused" 27ff392ebe4f
- test: `core/internal/api/held_test.go` "TestASendCutShortIsKeptWhateverItsLength" e5d653a7a68d
- test: `core/cmd/bunki-core/held_test.go` "TestHeldMessageReturned" e4e2c1408ab0
- test: `core/internal/api/held_test.go` "TestGoneSessionsHeldMessageIsHeldElsewhere" 33db9417cc90
- test: `ui/test/session.test.tsx` "sendMessage reads refusals, unreadable answers and a refused credential" 21fc30f5a780
- test: `ui/test/session.test.tsx` "a delivery clears the box and shows the text as sent; other answers keep it" b224467b367c
- test: `ui/test/session.test.tsx` "notices show the sentence and niwa's detail as text" 394e4665f010
- test: `ui/test/refusal.test.tsx` "after a refused send, the refusal sentence shows once, with niwa's detail, when the list then marks the session gone" 6606564ebbea
- test: `ui/test/held.test.tsx` "a returned message comes back to the box with its sentence, and is taken back" 0fe38d5e960d
- test: `ui/test/held.test.tsx` "an unlisted task's returned message shows its sentence and text, and is cleared" e3118d64f8fa
- test: `ui/test/cannotmessage.test.tsx` "a gone session shows the cannot-message paragraph and no message box" af72b39ecf92
- test: `ui/test/drafts.test.tsx` "a session marked gone during a send that's then ${how}, with ${what}, says so and loses no words" 10c7a0e6dfbd
- test: `ui/test/drafts.test.tsx` "after an answer that ${how} the text is back in front of what was typed since, with why" 8756f720619a
- test: `ui/test/drafts.test.tsx` "the warning that a text may have arrived stays in sight while it's sent again, whatever is typed, until it's delivered" 77cbe8c8d646
- test: `ui/test/boxplace.test.tsx` "a question ${way}: nothing is left to answer, the conversation says what happened, and typed words stay" de9420ad2160
- test: `ui/test/held.test.tsx` "a send that didn't go keeps the text and both ways to send it, for a retry" 6fc261c60c18
- test: `ui/test/lost.test.tsx` "a task that can't take messages shows the sentence over the field and no Send, and its held message can still be withdrawn" 98149563307f
- test: `core/cmd/bunki-core/refusal_test.go` "TestRefusalsAndDeclined" 1afb5161b860
- test: `core/cmd/bunki-core/e2e_test.go` "TestEndToEnd" 8c803368b6bb
- test: `ui/test/handedon.test.tsx` "${label} on the ${message.state} message of a session no longer listed reaches bunki-core, and the list is read again without it" 197dedfdbadc

### keep-unsent-text

Type to a session without sending, open another session or go home, and the text is still in its
message box on coming back, each session with its own, until the page is loaded again. Text that
bunki handed back or couldn't send comes back with the reason, also when another message is held by
then, and while a message is on its way its text can't be sent a second time. What's typed while a
message is on its way stays as typed once that's sent or held, also when it's the same words. When the
message couldn't be sent, its text comes back in front of that, a blank line between, and the caret stays
with the words it was in. Waiting messages handed back or withdrawn meanwhile stand between the two, in
the order they came back; once the person has changed those in the box, the next one stands before
them. A letter being put together by an input method or a dead key is finished first.

- test: `ui/test/drafts.test.tsx` "a session's unsent text is still in its box after the person opens another session and comes back" 044ba4bd43f9
- test: `ui/test/drafts.test.tsx` "a session's unsent text is still in its box after Overview" 07c7d8be0001
- test: `ui/test/home.test.tsx` "text typed and not sent is kept after going home either way and selecting the session again" 62004882cda1
- test: `desktop/test/installed.test.mjs` "the window opens on Overview, the keyboard reaches every control with its outline, and the wordmark and Esc go home, where a second click on a row doesn't" d9a34641669e
- test: `ui/test/drafts.test.tsx` "sending clears only its own session's text, whenever its answer comes" 42875a863608
- test: `ui/test/drafts.test.tsx` "a handed-back message whose answer comes after the person left goes into its own session's text" f13da9419813
- test: `ui/test/drafts.test.tsx` "a message handed back while another session is open goes into its own session's box once, with its warning" e1b7e3b37c7e
- test: `ui/test/drafts.test.tsx` "handed-back text comes back with its warning, also once another message was delivered" 66423fd83384
- test: `ui/test/drafts.test.tsx` "two texts in one box each keep their warning, whichever came first" 16a9ccab7ae6
- test: `ui/test/drafts.test.tsx` "a session opened again while its send is on its way doesn't offer the text to be sent again" cf95262a6410
- test: `ui/test/drafts.test.tsx` "after a refused send the text is back in front of what was typed since, with why, and nothing twice" 72227c3c6ab6
- test: `ui/test/drafts.test.tsx` "during a send, ${what}: the box keeps exactly that once the message is ${how}, and the next Enter sends only that" 1dd75b26bd16
- test: `ui/test/drafts.test.tsx` "during a send, ${what}: a refusal puts the sent text in front of it" b030a8f6b3ac
- test: `ui/test/drafts.test.tsx` "what was typed during a send is kept through another session and back, and the message is ${how} meanwhile" 9f5a29e5d14f
- test: `ui/test/drafts.test.tsx` "a held message with the same words that comes back during a send stays in the box once the send is ${how}" d4946e6f1f46
- test: `ui/test/drafts.test.tsx` "a send that needs a sign-in puts the text back in front of what was typed since" d341db66c54a
- test: `ui/test/drafts.test.tsx` "the ${what} stays with its words as a refused text comes back in front of them" e3173fd6108d
- test: `ui/test/drafts.test.tsx` "three messages handed back during a send that's ${how}, with ${what}, stand in the order they came back" 084c7b7ad87b
- test: `ui/test/drafts.test.tsx` "three messages handed back while a letter is being composed come in together, in their order, and the caret stays with its words" 6c31eaaebf01
- test: `ui/test/drafts.test.tsx` "three messages that may have arrived, handed back during a send, each keep their warning as they're sent on together" 829256855554
- test: `ui/test/drafts.test.tsx` "as a second message is handed back during a send, ${where}" e11a6eae34f9
- test: `ui/test/drafts.test.tsx` "a second message handed back during a send goes in front of everything once the first was ${what}" 44113b73531f
- test: `ui/test/drafts.test.tsx` "while a letter is being composed with ${how} the texts that come back wait, and Enter sends nothing" 303f5adee1c0
- test: `ui/test/drafts.test.tsx` "a withdrawn message that's back while a letter is being composed with ${how} waits for the letter" 6355ce1e77af
- test: `ui/test/drafts.test.tsx` "a key let go while a letter is still being composed with ${how} brings no text into the box" 1a8dda7a0716
- test: `ui/test/drafts.test.tsx` "a text handed back after a dead key's empty field went with its session comes in at once" 16a8c31de6c5
- test: `ui/test/drafts.test.tsx` "a text that waits for a dead key's letter comes back when the session is gone and its empty field with it" 02c7301d1ee3

### remove-a-session

Remove a session from the menu in its conversation's header after confirming it, or change your
mind and keep it; a double click on either choice does no more than one click. The second click of
a double click that opened the session from Overview opens neither the menu nor the question. While
the session is being removed another one still opens from the list. When the removal is refused, the
window says why and the session stays. Three lines of a long reason show, and Show all moves it
into the conversation, whole, until Show less or until the notice goes. When only a program that
still uses its folder, a check that ran out of time, or both are in the way, it says to try again
in a few minutes. When bunki can't tell whether it
went, the session's view, if still open, says so. Removing a session from the opened app needs niwa
0.74.0 or later. With 0.71.0 up to that version the window says "The session wasn't
removed.", and with an older one that bunki needs niwa v0.71.0 or later. Nothing is deleted either
way (tsukumogami/niwa#1947). No test here runs the real niwa. bunki
0.15.0 with niwa 0.74.0 was tried once on macOS with a stand-in for Claude Code: a session with no
repository and one with everything on the remote's main branch went, and one with an unpushed commit
was refused and kept its work. A branch that's pushed but not merged wasn't tried. The `removal` line
of `docs/window-hand-run.md` says how that went at the last hand run.

- test: `core/internal/api/remove_test.go` "TestRemoveAnswers" fa9b054196b7
- test: `core/internal/api/removeagain_test.go` "TestARefusedRemovalSaysWhenToTryAgain" 096f559e751b
- test: `ui/test/remove.test.tsx` "a listed ${mark} session's header offers its removal, and the question names it" fe604ddcb4f7
- test: `ui/test/remove.test.tsx` "Keep it closes the question and sends nothing" 897d12c2b333
- test: `ui/test/removeclicks.test.tsx` "${width} px: the second click of a double click on Keep it reaches nothing" 1864c5f486ae
- test: `ui/test/removeclicks.test.tsx` "${width} px: the second click of a double click on Remove session reaches nothing, answer: ${answer}" cfb9cbf74482
- test: `ui/test/removeclicks.test.tsx` "the stylesheet fixes the cover to the screen, over the question" 46e865075678
- test: `ui/test/settle.test.tsx` "the second click of a double-click on an entry opens neither the header's menu nor its question, and a click of its own does" 1a7a0fba2407
- test: `ui/test/settle.test.tsx` "${key === " " ? "Space" : key} opens a session and then the header's menu with no wait" 9826f9e9cea6
- test: `ui/test/settle.test.tsx` "an arrow key opens the header's menu while the three dots still take no click, and leaves nothing for the next one" 1b8171aa6e4d
- test: `ui/test/remove.test.tsx` "Esc while the session is being removed neither closes the card nor goes home, and another session still opens from the list" f41286728ef8
- test: `ui/test/remove.test.tsx` "removed goes home and reads the session list at once" cc97fb0339eb
- test: `ui/test/remove.test.tsx` "refused shows the sentence and niwa's detail and leaves the session as it was" 293b2693923e
- test: `core/internal/api/listoverlap_test.go` "TestASessionRemovedElsewhere" b0410c942043
- test: `core/internal/api/listoverlap_test.go` "TestAnOlderListingNeverWins" 42d18d044a7e
- test: `ui/test/remove.test.tsx` "${name} says bunki can't tell, reads the list and offers the removal again" e250c06213bf
- test: `ui/test/remove.test.tsx` "the notice of a removal scrolls nothing: ${answer}" 5df001d7b32d
- test: `ui/test/removequestion.test.tsx` "a reason of three lines or less has no button, and a longer one has all of it a press away, word for word and never as markup" 2d2a5f6e4c13
- test: `ui/test/removequestion.test.tsx` "all of a reason goes with its notice, and the same reason given again is cut again" 92885cb81261
- test: `ui/test/settle.test.tsx` "the button for all of a long reason takes no press for ${SETTLED} ms after it comes, nor after it moves" b78eef8755fa
- test: `core/internal/api/oldniwa_test.go` "TestTheRemoveRouteNeverRunsAnOldNiwa" 420ec5b78b16

### answer-a-permission-request

When a session bunki started asks permission for something, read in words what it wants to do, with
the tool's own name at hand, and allow it once or deny it, beside everything else
that waits, on the screen the count opens or in its conversation, and the session goes on accordingly. When
the request couldn't be answered just then, the window says that the press sent no answer, and the
person can try again while the request still shows. When an answer didn't reach the session, it says that for as long as the session still
waits, and that a terminal attached to the session shows whether the request is still open. The
line a request leaves in the conversation names it in the same words, and shows when it ended on
hover and with the focus on it.

- test: `ui/test/endedlines.test.tsx` "a tool is named in the words of its card" 337385c9e4b9
- test: `ui/test/messagelook.test.tsx` "an outcome's time keeps its place after the words, however long they are, and shows on the line under the pointer or with the focus" 9f3d44142d90
- test: `ui/test/messagelook.test.tsx` "a permission request says in words what the session wants to do" 91c5cac22b17
- test: `ui/test/messagelook.test.tsx` "the tool's own name is at hand: on hover for every tool, and for one bunki names itself with the keyboard and in what's heard" f3bb148a7815
- test: `ui/test/permission.test.tsx` "a request refused as ended and then answerable again never reads as ended, and the next press answers it" 250a6f402bc6
- test: `ui/test/permission.test.tsx` "an answer that didn't reach the session doesn't say the request is still open" b78ed58b1cb8
- test: `ui/test/waitingcount.test.tsx` "the count, the rows, the Waiting screen and Overview say the same, before an answer and after it" 251cedf6057f
- test: `ui/test/permission.test.tsx` "Deny on a request that has ended says so and reads the conversation again" 087caf149694
- test: `ui/test/permission.test.tsx` "an answer that didn't reach the session says so and reads the conversation again" f9224b721be8
- test: `desktop/test/installed.test.mjs` "a permission request shows as a card in the window and Allow once, Deny and Decline and send reach its hook" 566c9273bb7d
- test: `core/internal/permreq/permreq_test.go` "TestDenyAndAllow" 22066cbae6aa
- test: `ui/test/permission.test.tsx` "Allow once posts allow and reads the conversation again" 08631bc05c8e
- test: `ui/test/permission.test.tsx` "Deny on a shortened card posts deny without Show all" 8cdf8121f221
- test: `core/internal/permreq/permreq_test.go` "TestAnswerNotDelivered" 2c3ad07208d1
- test: `core/internal/api/requests_test.go` "TestAnswerOutcomes" ae46a3e9f819
- test: `core/internal/permreq/reopened_test.go` "TestCardAnswerAfterReadings" f936d1d85261
- hand: Ask the session for a command that needs permission and allow it, then ask for another
  and deny it. Passes when neither runs before its answer, the allowed one then runs, and the
  denied one never does and its turn ends. Hosted tests can't show it: they raise the request
  themselves, with no Claude Code to act on the answer.

### read-what-is-asked

Before answering a permission request, read which tool the session wants to use and the whole of
what it would do, with a warning when that touches bunki's own files; a long one says how much
isn't shown yet, and can't be allowed until all of it has been. For a command, that includes
whether it runs outside the sandbox or in the background, its time limit and what the session says
it's for; for a command, a new file or an edit, it includes any part bunki doesn't know.

- test: `core/internal/permreq/permreq_test.go` "TestCardText" a45d77c3c21d
- test: `core/internal/permreq/edittext_test.go` "TestEditCardText" 0669c992cd08
- test: `core/internal/permreq/edittext_test.go` "TestEditCardShowsUnknownFields" c43c546e4f41
- test: `ui/test/permission.test.tsx` "a shortened card says how much of its text isn't shown yet" 935c15d13715
- test: `core/internal/api/answer_shown_test.go` "TestAnswerShortenedNeedsWholeText" 76448ed6c6af
- test: `ui/test/permission.test.tsx` "the conversation shows the card's tool and command, escaped, with Allow once and Deny" 727ba5df5b8d
- test: `ui/test/permission.test.tsx` "a shortened card keeps Allow once off until Show all, and Deny on throughout" c5a92bd595d6
- test: `ui/test/permission.test.tsx` "Allow once on a shortened card sends the digest of the whole text it showed" d4a883076e15
- test: `ui/test/permission.test.tsx` "the data-directory warning shows only when the text touches bunki's files" 058f16f7a412
- test: `core/internal/permreq/permreq_test.go` "TestTouchesBunki" f34d53a1d57a
- test: `core/internal/permreq/permreq_test.go` "TestTouchesBunkiSpellings" 7db4207e5fa5
- test: `core/internal/permreq/edittext_test.go` "TestEditTouchesBunki" 364d4ec7e66a
- test: `core/internal/permreq/commandtext_test.go` "TestCommandAndWriteCards" fa796257c106
- test: `core/internal/permreq/commandtext_test.go` "TestAddedFieldsTouchBunki" 5d1922f3828c
- test: `core/internal/permreq/commandtext_test.go` "TestCallCantImitateTheCard" 1fe482d236bd
- test: `core/cmd/bunki-core/touches_test.go` "TestStartedCoreWarnsOfItsOwnFolder" af9737d0528e

### answer-only-on-purpose

A click or a key press meant for something else never allows or denies a permission request, even
when the request turns up or moves under the pointer just then. A person can still answer it a
moment later.

- test: `ui/test/misclick.test.tsx` "a card arriving at the top of the Waiting screen with the pointer on another card's button: ${name} of either ${MEANT}" b398e2be2b84
- test: `ui/test/misclick.test.tsx` "a card whose buttons would come under the pointer on ${place.name}: ${name} ${MEANT}" 0931675acf91
- test: `ui/test/misclick.test.tsx` "${says} going away by itself from over ${name}: a press meant for it answers nothing" 09cf74653d7f
- test: `ui/test/misclick.test.tsx` "Newest messages turning into the narrower Waiting on you uncovers a part of ${name}: a press there answers nothing" f58742370039
- test: `ui/test/misclick.test.tsx` "Waiting on you going away from close ${where} ${name}: a tap meant for it answers nothing" 7a2e0b40e830
- test: `ui/test/misclick.test.tsx` "Waiting on you ${how} from over ${name}: the card takes no press for 700 ms and stays where that put it" fe75c316ec9e
- test: `ui/test/misclick.test.tsx` "on a low window ${where}, ${what} with the pointer anywhere: a press without moving it answers only a button it was on already" bf353e154034
- test: `ui/test/misclick.test.tsx` "on a window ${getting}, ${typing ? "typing, " : ""}the pointer where ${name} comes: a press there answers nothing, and one on the button does" c25e346367bf
- test: `ui/test/misclick.test.tsx` "on a low window with ${name} under the strip, a question under the request going: the strip stays, and a press on it answers nothing" f7807e286719
- test: `ui/test/misclick.test.tsx` "a key press as a card arrives in the ${view}: ${name} ${MEANT}, and answers a press made later" 26c4804e8054
- test: `ui/test/misclick.test.tsx` "a click or a key press 650 milliseconds after a card arrives: ${name} ${MEANT}" 3addbb76aea7
- test: `ui/test/misclick.test.tsx` "a card that grows by a line with the pointer just under its buttons: ${name} ${MEANT}" 2f63ce2f7ae4
- test: `ui/test/misclick.test.tsx` "a card whose text wraps differently once its font is there, in the ${view}: ${name} ${MEANT}" 9ce0436d7d2d
- test: `ui/test/misclick.test.tsx` "the wheel, then a key that scrolls, on the card or not, with the wheel coasting on or not: ${name} takes no click, Enter or Space for 700 ms, and then does" 40d1eae68e3e
- test: `ui/test/misclick.test.tsx` "a mouse held on ${name} in the ${view}, then a key pressed on the card: the focus goes back as the card moves, and a key pressed later answers nothing" 4b04d2baa5cc
- test: `ui/test/misclick.test.tsx` "a mouse held on a card's other button in the ${view} and slid to ${name}, where its second button is pressed: the focus goes back as the card moves, and a key pressed later answers nothing" 0b2a3ef7386c
- test: `ui/test/misclick.test.tsx` "the focus put on a button of ${what}: a key pressed later answers no other card" 72c386e2d617
- test: `ui/test/misclick.test.tsx` "the focus put on a button of ${what}: it isn't on the new card, and a key pressed later answers nothing" f7b72949ae71
- test: `ui/test/removeclicks.test.tsx` "${width} px: with a permission request waiting, a double click on ${name} sends none of the text in the message box and leaves the request" 777a133d50d9
- test: `desktop/test/installed.test.mjs` "a second click where Show all was reaches neither Allow once nor Deny, however wide the window" 79cb0b7ad914

### answer-a-question

When a session bunki started asks a question while its conversation is open, read the whole question
there with every choice it offers, then pick one, or several where it allows that, or type an answer,
and the session gets it. Any of several questions asked together can be skipped, and Dismiss closes
the question here with no answer. The window says that it holds the question only briefly, what came
of an answer, and when the person can try again. A question it can't take an answer to still shows
whole, with why and the command that opens the session in a terminal. Words typed for a question that
ends first stay until the person closes them or leaves the conversation. A click or a key press meant
for something else, landing just as the question appears or moves, answers nothing.

- hand: Have the session ask a question while its conversation is read as the page reads an open
  one, leave the question on the card for about 20 seconds, then pick its second option through the
  route the card uses. Passes when the question is on the card all that time, bunki takes the
  answer, and the session goes on with the option that was picked. It draws no page, so it doesn't
  show how the card looks. Hosted tests can't show it: no real Claude Code takes the answer there,
  and they write the status record that has bunki keep the question or close it.
- test: `ui/test/question.test.tsx` "page: Overview says that a question waits and draws no card, and the conversation draws it" 513323135cc7
- test: `ui/test/question.test.tsx` "page: an answer posts once with the question's id, then the conversation is read again and the line takes the card's place" 4824e352bf4d
- test: `ui/test/question.test.tsx` "page: a session with no record yet says from its first read that the page draws questions, and one asked after that read shows its card" 274219c53611
- test: `ui/test/question.test.tsx` "page: every poll of the open conversation says the page draws questions, once per refresh" ff5ac7890afe
- test: `ui/test/question.test.tsx` "a question shows its header, text and every option with its description and preview" 7dce635253f6
- test: `ui/test/question.test.tsx` "one choice replaces the last, and several add up in the order offered" 9578cfd6f4c5
- test: `ui/test/question.test.tsx` "a typed text is an answer of its own, beside the options only where several are allowed" 7dd5baee1d04
- test: `ui/test/question.test.tsx` "a skipped question has no pick, and the card says how many are answered" eda4fd1a1c0d
- test: `ui/test/question.test.tsx` "dismissing closes the question and carries no answer, whatever was chosen" 6b2df805f393
- test: `ui/test/question.test.tsx` "page: an answer refused as ended reads the conversation again, and the question still shown takes a second one" 220048e5d2e0
- test: `ui/test/question.test.tsx` "page: an answer that didn't reach the session says so after the conversation is read again" dd2874114f54
- test: `ui/test/question.test.tsx` "no answer from bunki-core says the page can't tell, and the person may try again" faab2a2c399c
- test: `ui/test/question.test.tsx` "an open question says it's held only briefly, and one the page can't answer doesn't" 803e4b7eef48
- test: `ui/test/question.test.tsx` "page: a question answered in the terminal keeps the hand-off notice and its command" fff2c7d61fe0
- test: `ui/test/question.test.tsx` "a question answered in the session's terminal shows in full with nothing to click and says why" 3f65a47ce9a8
- test: `ui/test/question.test.tsx` "page: words typed for a question that ended elsewhere stay until the person leaves the conversation" fab8ccd56721
- test: `ui/test/boxplace.test.tsx` "a question ${way}: nothing is left to answer, the conversation says what happened, and typed words stay" de9420ad2160
- test: `ui/test/misclick.test.tsx` "a question arriving with the pointer on ${place.name}: it ${MEANT}" 235285c351d6
- test: `ui/test/misclick.test.tsx` "a second click on ${name} as the question under the card moves up into its place: the question ${MEANT}" 2cda90ce30c7
- test: `ui/test/misclick.test.tsx` "a click or a key press 650 milliseconds after a question arrives or moves does nothing, and a later one answers it" 4a93760cf365
- test: `ui/test/misclick.test.tsx` "arrow keys that scroll the page keep choosing what they move to, however soon the next one comes" 0b2033e0e08f
- test: `ui/test/misclick.test.tsx` "a mouse held on a question's ${name}, then a key pressed on the card: the focus goes back as the card moves, and a key pressed later answers nothing" 6e365099dd2c
- test: `ui/test/misclick.test.tsx` "the focus put on a button of ${what}: a key pressed later answers no other card" 72c386e2d617
- test: `ui/test/misclick.test.tsx` "the focus put on a button of ${what}: it isn't on the new card, and a key pressed later answers nothing" f7b72949ae71
- test: `core/internal/permreq/asked_test.go` "TestQuestionAnswered" 854893d5fa34
- test: `core/internal/permreq/asked_test.go` "TestQuestionLeftToTheTerminal" 4c3914caae88
- test: `core/cmd/bunki-core/question_test.go` "TestEndToEndQuestion" b6d2a2627870
- test: `core/cmd/bunki-core/question_test.go` "TestEndToEndQuestionWithoutARecord" 02b27dd3cbf2

### decline-with-a-message

When a session waits on a permission request or a question, turn it down by sending a message that
says what to do instead. The message is held first and stands at the conversation's end, where
"Decline and send" sends it; its hover text says what it turns down. A press does nothing for 700 ms
after the page shows another request or question in the place of the one before, and when another is
open by the time bunki-core has the press, the message stays and nothing is declined. The focus is in
the field afterwards. While a session waits in its terminal, a message waits for the turn's end; it
can't be sent by declining from here, and only "Withdraw" stands under it.

- test: `desktop/test/installed.test.mjs` "a permission request shows as a card in the window and Allow once, Deny and Decline and send reach its hook" 566c9273bb7d
- test: `core/internal/api/requests_test.go` "TestSendWhileWaiting" 05c8704ea707
- test: `core/internal/api/sendheld_test.go` "TestSendHeldNow" efe5e3e1c110
- test: `ui/test/waiting.test.tsx` "the box of a Waiting task offers nothing that declines the wait, and Send says a message waits" 3544ca8d12ac
- test: `ui/test/held.test.tsx` "marked ${mark}, with ${open} open, the waiting message offers ${offers}" 4d4e8b21350c
- test: `ui/test/misclick.test.tsx` "a press on Interrupt and send now that ends once it says Decline and send does neither, and the new button waits its time" 80ebabb58c98
- test: `ui/test/misclick.test.tsx` "Decline and send takes no press for ${SETTLED} ms after another ${kind} takes the place of the one it was for, and then names the new one" 6ec7ea948680
- test: `core/internal/api/requests_test.go` "TestAMessageDeclinesNothing" 719dda4c9277
- test: `ui/test/held.test.tsx` "as the session comes to wait in its terminal, the button that sends at once goes, its focus to the field, and Withdraw keeps its own" 5603f72f0b7d
- test: `ui/test/misclick.test.tsx` "where Interrupt and send now was, a press reaches nothing once the session waits in its terminal, and Withdraw stays where it stood" c087c228c3c9
- test: `ui/test/held.test.tsx` "${label} pressed from the keyboard leaves the focus in the message field as the buttons go" 50f324bc3dfd
- hand: Ask the session for a command that needs permission, then decline it with a message.
  Passes when bunki no longer shows the request, the command never runs, and the session replies
  to the message. Hosted tests can't show it: only a real niwa and Claude Code end the prompt
  the session is stopped on.

### answer-in-the-terminal

When the window can't answer what a session waits on, read what kind of wait it is and copy the
command that opens the session in a terminal, to answer it there or, after an answer from the window
that didn't get through, to see whether a request is still open. When copying fails, the window says
so and the command is there to select by hand. A press within 700 ms after the button came or moved
by itself does nothing, nor does one just after a click that brought the button under the pointer,
so the second click of a double-click on a session doesn't copy the command.

- test: `core/internal/api/requests_test.go` "TestConversationNoticeReason" 9074c723361d
- test: `ui/test/waiting.test.tsx` "the notice after an answer that didn't get through doesn't say a request is still open" 0569bbb54a16
- test: `desktop/test/installed.test.mjs` "a task waiting on a question shows the hand-off notice, and Copy puts exactly its attach command on the clipboard" ec05f56f2ccf
- test: `core/cmd/bunki-core/handoff_test.go` "TestEndToEndHandOff" c98cfa45e076
- test: `ui/test/waiting.test.tsx` "a hand-off notice names the wait, says the page can't answer it and shows the command" 65f6d5a738a2
- test: `ui/test/waiting.test.tsx` "Copy puts exactly the command on the clipboard and says so" ec268d779f93
- test: `ui/test/page.test.tsx` "a core that can't receive permission requests says they stay in each terminal" 705655903ba8
- test: `ui/test/settle.test.tsx` "the second click of a double-click on an entry doesn't copy the command of a notice that came under it" 0782c34a5eff
- test: `core/cmd/bunki-core/start_test.go` "TestHookUnavailableDispatchesWithoutPlugin" f9d6dc668a9a
- test: `ui/test/waiting.test.tsx` "a clipboard that refuses leaves the command to select by hand" 2f7f38c118c4
- hand: Have the session put a question to the person while no window has its conversation
  open. Passes when bunki shows it waiting on a question, with the notice and the command that
  attaches to it, and a message niwa then sends from a terminal ends the question and reaches the
  session exactly once. Hosted tests can't show it: they write
  the record that says a session waits on a question, and Claude Code may change it.

### keep-sessions-after-quitting

Quit bunki and every session goes on without it. It can still be messaged from a terminal, and
what it did meanwhile shows when bunki is opened again.

- test: `core/cmd/bunki-core/terminal_test.go` "TestEndToEndTerminalSession" fe3a59dee0c1
- hand: Stop bunki-core, message the session with niwa, start bunki-core again. Passes when
  bunki-core stops cleanly and the session's reply shows after the restart. Hosted tests can't
  show it: the session they leave running is a stand-in process that answers nothing, and they
  never open bunki again on it.

## Starting work

### start-a-session

Say what is wanted, optionally give a name, and start a session, in the window's workspace or in
another one chosen under More options. Start pressed with nothing written, or with spaces alone,
sends nothing and says what to write. The session opens once
niwa has started it, unless the person has moved to another view by then, and shows in the list.
While the chosen workspace isn't in niwa's list, also because niwa can't read it, it stays chosen,
no session can be started there, and the form says why.

- test: `core/cmd/bunki-core/start_test.go` "TestStartTask" c9c9ae42c472
- test: `core/cmd/bunki-core/start_test.go` "TestStartTaskShapes" a7dc890e46e7
- test: `ui/test/home.test.tsx` "starting a session closes the form and shows the new session's conversation with its row selected" fe0a6fca1a62
- test: `ui/test/home.test.tsx` "a session picked while a start waits for its answer stays open, and the start's warnings show once the new session is opened" c8197c77facc
- test: `ui/test/home.test.tsx` "Overview, gone to while a start waits for its answer, stays" 0fcc559ed093
- test: `ui/test/newtask.test.tsx` "page: Start over an empty box sends nothing, leads to the box, and says so beside Start until something is written" d03d6038c6f0
- test: `ui/test/workspaces.test.tsx` "every New session leaves More options closed where a workspace is chosen, also after a visit that made none, and keeps what was written" 9d6943cfff4f
- test: `ui/test/workspaces.test.tsx` "while a choice in More options is needed New session opens it again, though the person left the form" e95557615fae
- test: `ui/test/newtask.test.tsx` "page: More options opens by itself when a choice in it is needed, stays as the person leaves it, and never closes on a read" bce9c7c88f50
- test: `ui/test/unread.test.tsx` "with the picked workspace in ${state}, Start waits and says why, and the skill is there again with it" a12f3a9241f8
- hand: Start a session with niwa, passing what bunki passes and a model as well. Passes when niwa
  answers with the session's id and bunki lists that session. niwa is called directly here, as
  the calling session, so this shows that niwa's command still starts a session, not that niwa
  takes it from bunki. Hosted tests can't show it: their niwa is a stand-in that starts nothing.

### choose-how-it-runs

Start a session as a plain request or, in a workspace set up for shirabe, as one of its skills.
Quoting an example in the workspace description neither adds skills nor hides them. For
a skill that ends in a pull request, learn before starting if `gh` is missing or isn't signed in, or
if bunki can't tell, with what to do about it, and start it anyway if wanted. If pressing Start is
what finds this, press it again to start.

- test: `core/internal/skills/config_test.go` "TestEnabledReadsTheConfigsPlugins" 7d6c2aeda2fc
- test: `core/internal/api/start_test.go` "TestRunAsSaysWhichKindsOpenAPullRequest" 5eb71f13ef2e
- test: `ui/test/runas.test.tsx` "Run as offers skills only in a workspace whose sessions load shirabe" e282aa00535d
- test: `desktop/test/installed.test.mjs` "picking a kind that opens a pull request shows the GitHub notice while gh is signed out, and holds back no start" b41f3baff3ef
- test: `ui/test/home.test.tsx` "starting a session closes the form and shows the new session's conversation with its row selected" fe0a6fca1a62
- test: `core/cmd/bunki-core/start_test.go` "TestStartTaskShapes" a7dc890e46e7
- test: `core/internal/api/runas_test.go` "TestWorkspacesSayWhichRunSkills" c995c7a02cb8
- test: `ui/test/github.test.tsx` "picking a kind that opens a pull request asks once and shows the notice for ${problem}" 0ddd3e392a9f
- test: `ui/test/github.test.tsx` "a first press that finds a new case only shows its notice, keeping the request, and the next press starts" 5cc801970c46
- hand: Ask bunki-core how a session can run. Passes when it offers a plain request and the
  skills of the shirabe installed on the machine. Hosted tests can't show it: they write the
  record of installed plugins that bunki reads, and Claude Code may change it.

### keep-a-draft

Look at another session, or be refused a start, without losing what was typed and chosen for the new
one. A refusal says why. The same holds when the start was never sent, or when its answer couldn't
be read and the session may be there all the same, and the window says which.

- test: `ui/test/home.test.tsx` "what was typed and chosen in the form is still there after going home, to the Waiting screen or to a session" 154d06d6d6b8
- test: `ui/test/newtask.test.tsx` "a start clears the request and name; a refusal or unreadable answer keeps them" 489e9c13badf
- test: `ui/test/newtask.test.tsx` "a refusal shows the sentence with niwa's detail as text" ea8af400fb36
- test: `ui/test/setup.test.tsx` "signed out, the window still offers New session and Make a workspace, and a start that fails shows its own error" 8f9dd3d22fc7
- test: `ui/test/setup.test.tsx` "Check again on the band reads the workspaces again: the band goes, and the form comes back with what was typed" 1fc787dfaf8b
- test: `core/cmd/bunki-core/start_test.go` "TestStartTaskShapes" a7dc890e46e7
- test: `ui/test/home.test.tsx` "a start ${what} says so in the form and keeps what was typed" 3c274d8c49f2

### read-start-warnings

When niwa warns while it starts a session, read the warnings with that session, and how many bunki
left out. When bunki couldn't read all of them, or any, it says that some may be missing. All this
stays until it's dismissed, for the newest 20 starts that had any. Over the conversation three lines
of it show, and Show all puts the whole of it into the conversation until Show less.

- test: `core/cmd/bunki-core/start_test.go` "TestStartTaskWarnings" 38fab01bcc6b
- test: `ui/test/home.test.tsx` "niwa's warnings about a start show as text over its session, across a reload, until dismissed" 4f083f78dd6d
- test: `ui/test/boxplace.test.tsx` "in ${where} a start's warnings are cut to three lines above the header, and all of them show in the conversation, with the view and the focus, until they go again or are dismissed" 27b7a8fa6d09
- test: `ui/test/boxplace.test.tsx` "with a start's warnings and the message box's text both open in the conversation, ${goes} go first and the other stays where it's read" d5e43041e900
- test: `ui/test/boxplace.test.tsx` "the question before a removal keeps a start's warnings from use, as it does the header" 78d01514e308
- test: `ui/test/home.test.tsx` "all of a long warning shows in the conversation as plain text, its markup as the characters it came with" 839fbf300854
- test: `ui/test/home.test.tsx` "the browser keeps the last 20 starts' warnings, and reads anything malformed as none" 97d45a3e5502
- test: `ui/test/home.test.tsx` "a start whose warnings were cut short says so with none read, across a reload, until dismissed, and starts once" 9596bdf6a1eb

### start-in-another-workspace

Start a session in a workspace other than the window's, and it opens in that workspace's own
window.

- test: `ui/test/window.test.tsx` "a start into another workspace opens the session in that workspace's window, with the Started notice" f376bcd52cca
- test: `ui/test/window.test.tsx` "a window that opens for a start in its workspace opens the session, with the Started notice" 70e7e545597e
- test: `desktop/test/installed.test.mjs` "two windows on two workspaces each list their own sessions, a quit reopens both, and only bunki-core's page opens a window" 72e9e675d88a

### make-a-workspace

Make a workspace to start sessions in from a name, a folder and the repositories to clone, seeing
how far it has got or, when it can't be made, why, with what was typed kept; or go back without
making one. The window also says when the request never reached niwa, and when an answer couldn't be
read, so that the workspace may be there, or partly made. Once the make is known to have started,
the new-session view shows nothing but how far it has got until it ends, in this window and in one
opened meanwhile. Choose whether bunki has Claude Code trust the folders niwa makes there, so
sessions can start, and, with shirabe installed, whether it turns on shirabe's skills there.

- test: `ui/test/make.test.tsx` "page: Make a workspace shows the form, Make posts once, and a refusal comes back to the form with the fields kept" 47974b8a37b3
- test: `ui/test/makeform.test.tsx` "page: Make with fields at fault shows each sentence by its field and sends nothing" 5a582140e4bc
- test: `ui/test/makeform.test.tsx` "page: the core's answer that the folder's parent is missing shows next to the folder, fields kept" 3f5ca2bfc7c1
- test: `ui/test/makeform.test.tsx` "page: a refusal shows under the form with its detail as text and the fields kept" 186385944df9
- test: `ui/test/make.test.tsx` "page: unticking the trust box sends trust false, and a finished make shows what bunki did to the config" 28e0abbf644e
- test: `core/internal/api/makes_test.go` "TestStartMake" 269d4209279f
- test: `core/internal/makes/trust_test.go` "TestTrustIsAddedOnlyWhenAskedAndTheMakeAnswered" bb50fc8064d0
- test: `ui/test/makeskills.test.tsx` "page: Make a workspace offers the skills box when Run as lists a skill, and not when it lists none" cc820e625ebf
- test: `ui/test/makeskills.test.tsx` "the skills box shows only with shirabe installed, ticked by default, saying what it does" 92c670f1da96
- test: `ui/test/makeskills.test.tsx` "Make asks for skills while the box is ticked, and for none once it's unticked" e1bfa079cf06
- test: `ui/test/makeskills.test.tsx` "startMake sends skills only when asked" be93c94f681e
- test: `core/internal/api/runas_test.go` "TestAMakeAsksForTheInstalledPlugin" 920032e2a63d
- test: `core/internal/makes/plugin_test.go` "TestThePluginIsAddedWhenAskedBesideTrust" 8f5bccba3807
- test: `core/cmd/bunki-core/make_test.go` "TestMakeWorkspace" a2e2cf785c82
- test: `ui/test/readmesteps.test.ts` "the README's steps, followed in order, make the workspace and start the request" 859e13f53b48
- test: `ui/test/make.test.tsx` "page: opened mid-make, the box follows it every second and comes back with the new workspace chosen" f094f7b93b4b
- test: `core/cmd/bunki-core/make_test.go` "TestMakeRefusals" 3a306f6e711e
- test: `ui/test/home.test.tsx` "a make ${what} says so in its form and keeps what was typed" fcda84a9c59b
- test: `ui/test/home.test.tsx` "a make whose end bunki couldn't read brings the form back, saying the workspace may be partly made" 1beac834e1a9
- test: `ui/test/home.test.tsx` "while a workspace is being made the new-session view shows its progress and no form, and a session still opens" 6f15019f4792

### settle-an-unfinished-workspace

When a repository doesn't clone into a new workspace, read why, then retry it where bunki still can,
or read why it can't; leave it and come back to it later; or dismiss what's left to do and start
sessions without it, reading why when a retry or a dismissal is refused. When the making itself was
cut off, read what bunki knows of the workspace, then retry what can be retried, or dismiss it. A
workspace record bunki can't read can be dismissed too.

- test: `ui/test/retry.test.tsx` "page: Go on without them returns to the box with the workspace chosen, marked, and a Retry that opens the same view" 0d730345c47d
- test: `core/cmd/bunki-core/make_test.go` "TestRetryRepository" efa777fcbe04
- test: `ui/test/retry.test.tsx` "page: Retry posts web once, follows the retry, and on finished returns to the box with the workspace chosen" 2d17f41de13b
- test: `ui/test/retry.test.tsx` "page: a retry the core refuses shows its sentence under web and keeps Retry" 353f63cedf06
- test: `ui/test/retry.test.tsx` "page: a dismiss the core refuses stays on the view with its sentence" 96f0f12175be
- test: `ui/test/retry.test.tsx` "page: dismiss asks first; cancel sends nothing; confirming sends one DELETE and returns to the box unmarked" 51371906eaa6
- test: `ui/test/recovered.test.tsx` "page: a record bunki couldn't read opens to a view with dismiss only, and dismissing it removes it from the box" cc213614e5f6
- test: `ui/test/retry.test.tsx` "page: a retry niwa refuses comes back to the record view with the refusal under web" 5011261afae1
- test: `core/internal/api/retry_test.go` "TestDismissMake" d4d0e9c93670
- test: `core/cmd/bunki-core/make_test.go` "TestMakeAfterRestart" cc68059ce182
- test: `ui/test/recovered.test.tsx` "page: a make cut off ${what} opens from the box and says what bunki knows of it" fa9df7deea45
