# bunki v0.2.0: the release walks

These are the results of walking bunki v0.2.0's permission checks (P1 to
P5) and window checks (W1 to W8) on the released packages, clause by
clause and platform by platform.

- Release: [v0.2.0](https://github.com/tsukumogami/bunki/releases/tag/v0.2.0)
- Ubuntu package: `bunki_0.2.0_amd64.deb`, sha256
  `bc281d57fe3174dec3c27d295ae28b395727555717e34e4eae01dfcb9b530030`, the
  digest GitHub lists for that asset.
- The window procedure: [window-walks.md](window-walks.md).
- The permission procedure: [permission-walks.md](permission-walks.md),
  whose C1 to C5 are P1 to P5.
- The macOS walk: [bunki#111](https://github.com/tsukumogami/bunki/issues/111).

Each result is one line:

```text
- <clause>, <platform>: <held|not held|not walked>. <what was seen>
```

A timed clause adds its measured time, a not-walked line says why, and a
not-held line links its issue.

## Ubuntu 24.04 on Wayland

Setup: `bunki_0.2.0_amd64.deb` installed with `sudo apt install`, its
sha256sum matching the listed digest; `dpkg-query -W bunki` reported
0.2.0. `echo $XDG_SESSION_TYPE` printed `wayland` in the running session,
and `loginctl` reported the session's type as wayland. GNOME's button
layout as found was `':minimize,maximize,close'`, left unchanged; the
title-bar double-click setting was `'toggle-maximize'`. `windows.json` was
moved aside before the first start. The app was quit with the dash's Quit,
which closes every window together ("Quit 2 Windows" with two open).

- W1a, Ubuntu Wayland: held. The first start showed the chooser asking which workspace to open, listing the walk's workspaces; picking one showed that workspace's sessions.
- W1b, Ubuntu Wayland: held. After quitting with no bunki process left and starting again, the same workspace opened without the chooser.

## Ubuntu 24.04 on X11

Setup: to be recorded when the X11 walk runs, as the window procedure's
setup lists.

## macOS

Setup: the macOS results come from
[bunki#111](https://github.com/tsukumogami/bunki/issues/111) once the owner
confirms the Mac session's comment there; its setup facts and lines are
copied here unchanged, with links to that comment and the confirmation.

## Defects

None recorded yet.
