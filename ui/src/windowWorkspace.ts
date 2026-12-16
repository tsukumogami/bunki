// Each bunki window shows one workspace, named by its root in the page's
// address (`?workspace=<root>`). The desktop app opens each window on the
// workspace it showed at the last quit; a window with none shows the
// chooser. Picking one rewrites the address in place, which the app reads
// as the window's new workspace and its new default. Another window opens
// through window.open on the page's own origin and root path, which the app
// turns into a window of its own.

export const WORKSPACE_PARAM = "workspace";

// WindowWorkspace is what the page knows and does about its window's
// workspace. The page takes it from the address; tests pass their own.
export interface WindowWorkspace {
  // root is the workspace the window shows, or null for the chooser.
  root: string | null;
  // choose makes root the window's workspace.
  choose(root: string): void;
  // open asks for another window, on root or, with null, on the chooser.
  open(root: string | null): void;
}

// rootFrom reads the workspace from an address's query: an absolute path,
// else null.
export function rootFrom(search: string): string | null {
  const root = new URLSearchParams(search).get(WORKSPACE_PARAM);
  return root !== null && root.startsWith("/") ? root : null;
}

// windowAddress is the page's own address at its root path, on root when
// given.
export function windowAddress(origin: string, root: string | null): string {
  const u = new URL("/", origin);
  if (root !== null) {
    u.searchParams.set(WORKSPACE_PARAM, root);
  }
  return u.toString();
}

// addressWorkspace is the window's workspace as the page's address names it.
export function addressWorkspace(win: Window): WindowWorkspace {
  return {
    root: rootFrom(win.location.search),
    choose(root) {
      const u = new URL(win.location.href);
      u.searchParams.set(WORKSPACE_PARAM, root);
      u.hash = "";
      win.history.replaceState(null, "", u.toString());
    },
    open(root) {
      win.open(windowAddress(win.location.origin, root), "_blank");
    },
  };
}
