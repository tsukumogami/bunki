# bunki windows: the walks on a GNOME desktop and a Mac

This is the procedure for the window checks, W1 to W8: one window per
workspace, the chooser, the windows a quit remembers, and bunki's own top
bar in place of the system title bar. CI runs the installed app under
openbox on X11 only, so these walks are what show the same behavior on a
real desktop. Walk them on each of:

- Ubuntu 24.04 under GNOME on Wayland ("Ubuntu" at the login screen),
- Ubuntu 24.04 under GNOME on X11 ("Ubuntu on Xorg"),
- macOS 15 or later.

It names no release: a release walk follows it as it stands and records
what it saw in that release's results file, `walks-<version>-fv7-fv13.md` beside
this one. The setup below
also serves the permission checks of a release walk, P1 to P5, which are
C1 to C5 in [permission-walks.md](permission-walks.md).

Each clause (W1a, W1b, and so on) gets one line per platform in the
results file:

```text
- <clause>, <platform>: <held|not held|not walked>. <what was seen>
```

A not-walked line says why. A not-held line links the issue filed for it.
Describe what showed in words: no session lists, session ids,
home-directory paths or screenshots, since the results are public.

## Setup

Do this once per platform, and on Ubuntu once per GNOME session. Note each
fact marked "record" for the platform's setup notes in the results file.

### 1. Download the release and check it

Set the release under walk, putting its version in place of `<version>`
(for example `0.3.0`):

```bash
VERSION=<version>
TAG="v$VERSION"
```

On Ubuntu, download the deb and print the digest GitHub lists for it:

```bash
gh release download "$TAG" --repo tsukumogami/bunki --pattern "bunki_${VERSION}_amd64.deb"
sha256sum "bunki_${VERSION}_amd64.deb"
gh release view "$TAG" --repo tsukumogami/bunki --json assets \
  --jq ".assets[] | select(.name == \"bunki_${VERSION}_amd64.deb\") | .digest"
```

The last command prints
`sha256:` and a digest. The digest `sha256sum` printed must be the same
64 characters. **If they differ, stop: don't install it and don't walk.**
Download it again, and if it still differs, record that and walk nothing.

On macOS, do the same for the disk image for your Mac,
`bunki-${VERSION}-macos-arm64.dmg` (Apple Silicon) or
`bunki-${VERSION}-macos-x64.dmg` (Intel), comparing
`shasum -a 256 <image>` with its listed digest. A mismatch stops the walk
the same way.

Record the file name and its digest.

### 2. Install it

On Ubuntu:

```bash
sudo apt install "./bunki_${VERSION}_amd64.deb"
dpkg-query -W bunki
```

`dpkg-query` must print `bunki` and the release's version, `$VERSION`. Record it. Anything else isn't the release: stop.

On macOS, install from the image as [the .dmg route](../../docs/install/dmg.md)
says: drag bunki into Applications and confirm it once in System Settings,
Privacy & Security, with Open Anyway. Never strip quarantine or turn
Gatekeeper off. Then check the version:

```bash
defaults read /Applications/bunki.app/Contents/Info.plist CFBundleShortVersionString
```

It must print the release's version. Record it. Walk the Mac under a
separate user account with nothing else signed in.

### 3. Confirm the session type (Ubuntu)

Log in choosing "Ubuntu" for Wayland or "Ubuntu on Xorg" for X11 (the gear
at the bottom right of the password screen), then, in a terminal of that
session:

```bash
echo $XDG_SESSION_TYPE
```

It prints `wayland` or `x11`. Record what it printed, not what you picked:
the results go under the session it names.

### 4. Record the window buttons and the double-click setting

On Ubuntu:

```bash
gsettings get org.gnome.desktop.wm.preferences button-layout
gsettings get org.gnome.desktop.wm.preferences action-double-click-titlebar
```

Record both as found. If the button layout shows only close (for example
`'appmenu:close'`), W6 can't be walked, so show all three and record the
change:

```bash
gsettings set org.gnome.desktop.wm.preferences button-layout 'appmenu:minimize,maximize,close'
```

bunki follows the desktop's layout on purpose, so a layout with only close
is not a defect.

On macOS, record System Settings, Desktop & Dock, "Double-click a window's
title bar to" as it is set.

### 5. Two workspaces with a session each

Have two niwa workspaces with neutral names, such as `walk-a` and `walk-b`,
made for the walk with niwa or with the chooser's Make a workspace. Each
needs at least one session, so W2b can tell them apart: start one in each
from the page's New session with a neutral prompt such as "Say hello".

### 6. Start from no remembered windows

Quit bunki if it runs, then move its remembered windows aside:

- Ubuntu: `mv ~/.config/bunki/windows.json ~/.config/bunki/windows.json.walk`
  (inside `$XDG_CONFIG_HOME` when you've set it).
- macOS: `mv ~/Library/Application\ Support/bunki/windows.json ~/Library/Application\ Support/bunki/windows.json.walk`

If there is no file, there's nothing to move. Put it back once the walk is
done.

### How to quit

A quit has to close every open window together. bunki remembers the
windows open when it quits, and a window closed more than about a second
and a half before the others drops out of what it remembers, so closing
windows one at a time tests how fast you click, not W1 or W3.

- Ubuntu: right-click bunki's icon in the dash and choose Quit (with two
  windows open it reads "Quit 2 Windows"). bunki has no menu on Linux.
- macOS: Cmd+Q, or bunki, Quit bunki in the menu bar.

Never quit by closing windows one by one. After a quit, check nothing is
left (on Linux, `pgrep -x bunki` and `pgrep -x bunki-core` print nothing; on
macOS, `pgrep -x bunki-core` prints nothing and bunki no longer shows in
the Dock) before starting again. Record the quit method used.

## W1. The first start asks for a workspace, and the next one remembers it

**Setup:** no remembered windows (setup step 6); bunki not running.

**W1a.** Start bunki (from the app grid or the dash on Ubuntu, Launchpad on
macOS). Should see: one window showing the chooser, "Which workspace should
this window show?", listing your niwa workspaces. Pick `walk-a`. Should
see: the window shows `walk-a`'s sessions, and the top bar names `walk-a`.

**W1b.** Quit (see How to quit), check nothing is left, and start bunki
again. Should see: one window opens straight on `walk-a`, with its
sessions, and no chooser.

## W2. New window opens a second window on another workspace

**Setup:** one window open on `walk-a`, as W1 left it.

**W2a.** Click the workspace's name in the top bar, then New window in the
menu under it. It's the only way to open a second window: the app's own
menus have no item or shortcut for it. Should see: a second bunki window
opens showing the chooser, with `walk-a` marked as shown in the window you
came from.

**W2b.** In the second window, pick `walk-b`. Should see: both windows stay
open, the first listing only `walk-a`'s sessions and the second only
`walk-b`'s, each naming its own workspace in its top bar. Where the second
window lands on screen isn't judged.

## W3. A quit with two windows reopens both

**Setup:** the two windows W2 left, on `walk-a` and `walk-b`.

**W3.** Quit (see How to quit; on Ubuntu the dash reads "Quit 2 Windows"),
check nothing is left, and start bunki again. Should see: two windows
open, one on `walk-a` and one on `walk-b`, each listing its own sessions,
and no chooser.

## W4. No system title bar

**Setup:** any bunki window, not maximized.

**W4.** Look at the top of the window. Should see: bunki's own top bar
(the wordmark, the workspace's name and Refresh) is the
window's top edge. No system title bar, no strip with the window's title,
shows above it. On Ubuntu the window buttons sit over the top bar's end;
on macOS the three traffic lights sit inside the top bar at its left.

## W5. The top bar moves the window and takes the double-click

**Setup:** one window, not maximized, with room to move on the screen.

**W5a.** Press on an empty part of the top bar (not on a button or the
workspace's name) and drag. Should see: the window follows the pointer
and stays where you let go.

**W5b.** Double-click an empty part of the top bar. Should see: what the
double-click setting recorded in setup step 4 says. With GNOME's
`'toggle-maximize'` (the default) the window maximizes, and a second
double-click restores it; with macOS's Zoom or Fill the window grows to
fill the screen and a second double-click restores it. With another setting, judge
against that setting and say which in the line.

## W6. The window controls

**Setup:** two windows open, so closing one doesn't quit bunki; work in
one, not maximized. On Ubuntu, the button layout from setup step 4 shows
minimize, maximize and close.

On Ubuntu the three controls show over the top bar, in the order and at
the end the button layout puts them. On macOS they're the traffic lights
in the top bar's left.

**W6a, close.** Click close. Should see: that window closes and the other
stays open. Open a second window again with New window before going on.

**W6b, minimize.** Click minimize. Should see: the window leaves the
screen; clicking bunki's icon in the dash (Ubuntu) or the Dock (macOS)
brings it back as it was.

**W6c, maximize on Ubuntu, full screen on macOS.** On Ubuntu click
maximize. Should see: the window fills the screen; clicking the same
button again restores it to its earlier size and place. On macOS click
the green traffic light. Should see: the window goes full screen in its
own space; the green button again (move the pointer to the top to show
it) or Ctrl+Cmd+F brings it back.

## W7. Every edge and the corner resize the window

**Setup:** one window, not maximized and not full screen, with room on
every side.

For each part, move the pointer onto the window's edge, or just outside
it, until it turns into a resize pointer (record how far outside the
visible edge you pressed), then drag outward and back. Should see: the
window grows and shrinks from that edge as the pointer moves, and the
opposite edge stays put.

- **W7a, the left edge.** Under GNOME on X11 the left edge has been seen
  not to resize, wherever the window sits (bunki#102). If that's what you see
  there, the line reads not held and links
  [#102](https://github.com/tsukumogami/bunki/issues/102); don't file it
  again. Under Wayland and on macOS the left edge is expected to resize.
- **W7b, the right edge.**
- **W7c, the top edge.** Grab the very top edge, above the top bar's
  drag area. Dragging the top bar itself moves the window instead (W5a).
- **W7d, the bottom edge.**
- **W7e, the bottom-right corner.** Should see: the width and the height
  change together.

## W8. The top bar's own controls do their action and don't move the window

**Setup:** one window on `walk-a`, not maximized. Note where it sits on the
screen before each click.

**W8a, the wordmark.** Open a session from the rail, then click the
wordmark at the top bar's left. Should see: the main area goes back to
Overview, and the window doesn't move.

**W8b, New window.** Click New window, in the menu under the workspace's
name. Should see: a second window opens on the chooser, and the first window doesn't move. Close the second
window with its close control.

**W8c, Refresh.** Start a session in `walk-a` from a terminal
(`niwa dispatch --detach "Say hello"` run in `walk-a`'s folder) and, within a
second or two, click Refresh. Should see: the rail shows the new session
within a second of the click, sooner than the page's own 5-second
refresh would (if it was already listed before you clicked, dispatch
another and click sooner), no error
shows, and the window doesn't move.

## After the walk

Put `windows.json` back from `windows.json.walk`, and set the button layout
back if setup step 4 changed it.
