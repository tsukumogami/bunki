// The window model, written without electron so `npm test` runs it under
// plain Node. Each window shows one niwa workspace: bunki-core's page with
// the workspace's root in the address's query (WORKSPACE_PARAM). A window
// with no workspace in its address shows the page's chooser.
//
// The main process keeps one record, windows.json in the app's own folder:
// the default workspace, which the person picked last in a chooser, and the
// workspaces whose windows are open. At the next start it opens a window on
// each open workspace, else one on the default, else one chooser.

/** The query parameter that names a window's workspace. */
export const WORKSPACE_PARAM = "workspace";

/** The record's file name, in the app's own folder. */
export const RECORD_FILE = "windows.json";

/**
 * How long a window that closed still counts as open. A desktop's Quit
 * closes every window one after another, and so does logging out; the app
 * ends when the last one goes. Windows closed that close together are all
 * still open when the app ends, so all of them reopen at the next start. A
 * window closed while another stays open for longer leaves the record.
 */
export const CLOSE_GRACE_MS = 1500;

export interface WindowRecord {
  version: 1;
  /** The workspace root picked last in a chooser, or null before any pick. */
  default: string | null;
  /** The roots of the open workspace windows, in the order they opened. */
  open: string[];
}

export const EMPTY_RECORD: WindowRecord = { version: 1, default: null, open: [] };

// A root is an absolute path, as niwa lists it: no control characters and
// not longer than a path a system takes.
function isRoot(value: unknown): value is string {
  return (
    typeof value === "string" &&
    value.startsWith("/") &&
    value.length <= 4096 &&
    // eslint-disable-next-line no-control-regex
    !/[\u0000-\u001f\u007f]/.test(value)
  );
}

/**
 * Reads the record's text. Anything that doesn't parse, or holds a root that
 * isn't an absolute path, reads as the empty record, so the next start asks
 * again rather than open something it can't trust. At most 20 open roots
 * are read, and each once.
 */
export function parseRecord(text: string): WindowRecord {
  let doc: unknown;
  try {
    doc = JSON.parse(text);
  } catch {
    return EMPTY_RECORD;
  }
  if (typeof doc !== "object" || doc === null || Array.isArray(doc)) {
    return EMPTY_RECORD;
  }
  const { version, default: def, open } = doc as Record<string, unknown>;
  if (version !== 1 || (def !== null && !isRoot(def)) || !Array.isArray(open) || !open.every(isRoot)) {
    return EMPTY_RECORD;
  }
  return { version: 1, default: def, open: unique(open).slice(0, MAX_OPEN) };
}

/** The most windows a start opens. */
export const MAX_OPEN = 20;

function unique(roots: string[]): string[] {
  return [...new Set(roots)];
}

/** The record's text, as the main process writes it. */
export function serializeRecord(record: WindowRecord): string {
  return JSON.stringify({ version: 1, default: record.default, open: unique(record.open) }, null, 2) + "\n";
}

/**
 * What a start opens: a window on each open workspace, else one on the
 * default, else one chooser (null).
 */
export function startPlan(record: WindowRecord): (string | null)[] {
  if (record.open.length > 0) {
    return record.open;
  }
  return [record.default];
}

/**
 * The address a window on root loads: url with the workspace in its query
 * and anything else kept, the fragment (where bunki-core's start code
 * travels) included. With root null, url as given.
 */
export function windowAddress(url: string, root: string | null): string {
  if (root === null) {
    return url;
  }
  const u = new URL(url);
  u.searchParams.set(WORKSPACE_PARAM, root);
  return u.toString();
}

/**
 * The workspace address names when it's an address on coreOrigin: its
 * root, or null for a chooser. Any other address, or a workspace that isn't
 * an absolute path, gives undefined: it says nothing about the window's
 * workspace.
 */
export function workspaceOf(address: string, coreOrigin: string): string | null | undefined {
  let u: URL;
  try {
    u = new URL(address);
  } catch {
    return undefined;
  }
  if (u.origin !== coreOrigin) {
    return undefined;
  }
  const root = u.searchParams.get(WORKSPACE_PARAM);
  if (root === null || root === "") {
    return null;
  }
  return isRoot(root) ? root : undefined;
}

/**
 * The open windows' workspaces, as the record keeps them. The main process
 * tells it when a window opens, shows another workspace and closes, and
 * when the person picks in a chooser; record() is what to write.
 */
export class OpenWindows {
  private defaultRoot: string | null;
  // In opening order; a chooser window's root is null.
  private readonly windows = new Map<number, string | null>();
  // Windows closed within CLOSE_GRACE_MS, with when they closed.
  private readonly closing = new Map<number, { root: string | null; at: number }>();

  constructor(start: WindowRecord) {
    this.defaultRoot = start.default;
  }

  opened(id: number, root: string | null): void {
    this.windows.set(id, root);
  }

  /**
   * Window id now shows root. A pick in the page, an in-page change of the
   * address to another root, also sets the default; an in-page change that
   * keeps the root (the page stripping its start code) isn't a pick.
   */
  shows(id: number, root: string | null, picked: boolean): void {
    const was = this.windows.get(id);
    if (was === undefined) {
      return;
    }
    this.windows.set(id, root);
    if (picked && root !== null && root !== was) {
      this.defaultRoot = root;
    }
  }

  closed(id: number, now: number): void {
    const root = this.windows.get(id);
    if (root === undefined) {
      return;
    }
    this.windows.delete(id);
    this.closing.set(id, { root, at: now });
  }

  /** Drops the windows that closed more than CLOSE_GRACE_MS before now. */
  settle(now: number): void {
    for (const [id, c] of this.closing) {
      if (now - c.at >= CLOSE_GRACE_MS) {
        this.closing.delete(id);
      }
    }
  }

  /**
   * The workspace open window id shows: its root, null for a chooser, or
   * undefined when it isn't an open workspace window.
   */
  rootOf(id: number): string | null | undefined {
    return this.windows.get(id);
  }

  /** The id of an open window on root, if any. */
  windowOn(root: string): number | undefined {
    for (const [id, r] of this.windows) {
      if (r === root) {
        return id;
      }
    }
    return undefined;
  }

  /**
   * What to write: the default and every workspace window open or closed
   * within the grace, closed ones first since they opened earlier.
   */
  record(): WindowRecord {
    const roots: string[] = [];
    for (const { root } of this.closing.values()) {
      if (root !== null) {
        roots.push(root);
      }
    }
    for (const root of this.windows.values()) {
      if (root !== null) {
        roots.push(root);
      }
    }
    return { version: 1, default: this.defaultRoot, open: unique(roots).slice(0, MAX_OPEN) };
  }
}

/** What the app does when someone opens it while it already runs. */
export interface OpenedAgain<W> {
  /** The focused window, else any open one. */
  openWindow: () => W | undefined;
  bringForward: (win: W) => void;
  /** Opens the window that says a quit waits for niwa's clean-up; does nothing when none waits. */
  showCleaning: () => void;
}

/**
 * Handles both ways Electron says bunki was opened again. A second process
 * gives "second-instance". On macOS the Dock, Finder and `open` start no second
 * process, and give "activate" instead. With no window open, a quit may be
 * waiting for niwa with its window not open yet, or closed, so that window
 * opens. macOS brings open windows forward by itself.
 */
export function onOpenedAgain<W>(
  app: { on(event: "second-instance", listener: () => void): unknown; on(event: "activate", listener: () => void): unknown },
  does: OpenedAgain<W>,
): void {
  app.on("second-instance", () => {
    const win = does.openWindow();
    if (win === undefined) {
      does.showCleaning();
    } else {
      does.bringForward(win);
    }
  });
  app.on("activate", () => {
    if (does.openWindow() === undefined) {
      does.showCleaning();
    }
  });
}
