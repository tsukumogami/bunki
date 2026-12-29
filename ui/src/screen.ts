// Which screen the window's main area shows. App.tsx holds one Screen value,
// what the person last asked for, and sets it in one place, its `go`. What's
// drawn is shownScreen's answer, since two things outside the person's choice
// can stand in the way: a window with no workspace, and a setup item that's
// failing.

// A conversation always names its session, so no session is ever selected
// while another screen shows.
export type Screen =
  | { name: "conversation"; id: string }
  | { name: "new-session" }
  | { name: "waiting" }
  | { name: "overview" }
  | { name: "workspaces" };

// Go shows a screen. It's the only way the page changes the one it's on.
export type Go = (to: Screen) => void;

export const OVERVIEW: Screen = { name: "overview" };
export const WAITING: Screen = { name: "waiting" };
export const NEW_SESSION_FORM: Screen = { name: "new-session" };
export const WORKSPACES: Screen = { name: "workspaces" };

export function sameScreen(a: Screen, b: Screen): boolean {
  return a.name === "conversation" && b.name === "conversation" ? a.id === b.id : a.name === b.name;
}

// openedSession is the session a screen has open, or null.
export function openedSession(screen: Screen): string | null {
  return screen.name === "conversation" ? screen.id : null;
}

// shownScreen is the screen that's drawn when `asked` was asked for. While no
// session can start (`withheld`), the new-session form gives way to Overview.
// While the window has no workspace to show (`choosing`), every screen but the
// form gives way to the workspaces, since the form is how a workspace is made.
export function shownScreen(asked: Screen, { choosing, withheld }: { choosing: boolean; withheld: boolean }): Screen {
  if (asked.name === "new-session" && !withheld) {
    return asked;
  }
  if (choosing) {
    return WORKSPACES;
  }
  return asked.name === "new-session" ? OVERVIEW : asked;
}
