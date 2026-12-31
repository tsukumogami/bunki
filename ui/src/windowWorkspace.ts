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
  // from is the workspace of the window that opened this one, where this one
  // was opened on the chooser a moment ago.
  from?: string | null;
  // choose makes root the window's workspace.
  choose(root: string): void;
  // open asks for another window, on root or, with null, on the chooser.
  // With started, a start in root's workspace that opened that session
  // ("" when niwa's answer named none) is handed to the window on root,
  // which opens it with the start's notice.
  open(root: string | null, started?: string): void;
  // started calls fn with each start handed to root's window, one left
  // before the call included, and answers a function that stops it.
  started?(root: string, fn: (session: string) => void): () => void;
}

// STARTED_KEY is where a start waits, in the storage every bunki window
// shares, for its workspace's window to take it.
export const STARTED_KEY = "bunki.started";

// STARTED_FOR_MS is how long a start waits there: long enough for a window
// to open and read its credential, short enough that a window opened later
// on that workspace doesn't open an old start.
export const STARTED_FOR_MS = 60_000;

// OPENER_KEY is where a window leaves its workspace for the window it opens on
// the chooser, in the same storage, and OPENER_FOR_MS how long it counts there.
export const OPENER_KEY = "bunki.opener";
export const OPENER_FOR_MS = 20_000;

// openerIn reads a stored opener: its workspace when it's no older than
// OPENER_FOR_MS, else null, as for anything that isn't one.
export function openerIn(value: string | null, now: number): string | null {
  if (value === null) {
    return null;
  }
  try {
    const { root, at } = Object(JSON.parse(value)) as Record<string, unknown>;
    const good = typeof root === "string" && root.startsWith("/") && typeof at === "number" && now >= at && now - at <= OPENER_FOR_MS;
    return good ? root : null;
  } catch {
    return null;
  }
}

// MAX_SESSION is the longest session id a hand-off carries.
const MAX_SESSION = 256;

// handOff is the stored form of a start in root's workspace.
export function handOff(root: string, session: string, now: number): string {
  return JSON.stringify({ root, session, at: now });
}

// handedTo reads a stored start: its session when it's for root and no
// older than STARTED_FOR_MS, else null. Anything that doesn't parse, or
// holds the wrong kinds, reads as null.
export function handedTo(value: string | null, root: string, now: number): string | null {
  if (value === null) {
    return null;
  }
  let doc: unknown;
  try {
    doc = JSON.parse(value);
  } catch {
    return null;
  }
  if (typeof doc !== "object" || doc === null || Array.isArray(doc)) {
    return null;
  }
  const { root: r, session, at } = doc as Record<string, unknown>;
  if (r !== root || typeof session !== "string" || session.length > MAX_SESSION || typeof at !== "number") {
    return null;
  }
  const age = now - at;
  return age >= 0 && age <= STARTED_FOR_MS ? session : null;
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
// A start handed to another window travels through the window's
// localStorage, which every bunki window shares: the window on that
// workspace takes it when its page loads, if it opens for the start, or on
// the storage event, if it was open already. Taking a start removes it, so
// it opens once. A window opened on the chooser takes its opener's workspace
// the same way, as its page loads, and removes whatever waits there. Storage
// that throws hands nothing over; the other window still opens, on Overview or
// on a chooser that marks none.
export function addressWorkspace(win: Window, now: () => number = Date.now): WindowWorkspace {
  const take = (root: string): string | null => {
    try {
      const session = handedTo(win.localStorage.getItem(STARTED_KEY), root, now());
      if (session !== null) {
        win.localStorage.removeItem(STARTED_KEY);
      }
      return session;
    } catch {
      return null;
    }
  };
  const takeOpener = (): string | null => {
    try {
      const left = win.localStorage.getItem(OPENER_KEY);
      win.localStorage.removeItem(OPENER_KEY);
      return openerIn(left, now());
    } catch {
      return null;
    }
  };
  const root = rootFrom(win.location.search);
  return {
    root,
    from: root === null ? takeOpener() : null,
    choose(root) {
      const u = new URL(win.location.href);
      u.searchParams.set(WORKSPACE_PARAM, root);
      u.hash = "";
      win.history.replaceState(null, "", u.toString());
    },
    open(root, started) {
      if (root !== null && started !== undefined) {
        try {
          win.localStorage.setItem(STARTED_KEY, handOff(root, started, now()));
        } catch {
          // The window still opens, on Overview.
        }
      }
      // The address holds the workspace the window shows now.
      const shows = rootFrom(win.location.search);
      if (root === null && shows !== null) {
        try {
          win.localStorage.setItem(OPENER_KEY, JSON.stringify({ root: shows, at: now() }));
        } catch {
          // The window still opens, and marks none.
        }
      }
      win.open(windowAddress(win.location.origin, root), "_blank");
    },
    started(root, fn) {
      const onStorage = (event: Event) => {
        const e = event as StorageEvent;
        if (e.key !== STARTED_KEY || e.newValue === null) {
          return;
        }
        const session = take(root);
        if (session !== null) {
          fn(session);
        }
      };
      win.addEventListener("storage", onStorage);
      const left = take(root);
      if (left !== null) {
        fn(left);
      }
      return () => win.removeEventListener("storage", onStorage);
    },
  };
}
