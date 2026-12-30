// The sizes of the window's parts, in pixels.
export const LIST = { min: 240, usual: 304, max: 400 };
// NARROW is the width under which a collapsed row has no room for all it says:
// styles.css has what gives way there. For a finger, whose arrow takes room of its
// own, that begins just under the usual width (the class snug).
export const NARROW = 288;
export const BAR = 80;
// The gutter at the window's right edge, and the least the main area has
// while the list is open beside it.
export const GUTTER = 8;
export const MAIN_LEAST = 400;

// FrameChoice is what the person chose: the list folded or not, and how wide
// it is.
export interface FrameChoice {
  folded: boolean;
  width: number;
}

export const USUAL: FrameChoice = { folded: false, width: LIST.usual };

// Frame is what the window's left side shows. "over" is the list laid over
// the main area, which then has the bar's room beside it and no bar.
export interface Frame {
  left: "list" | "bar" | "over";
  // column is the room the left side takes from the main area.
  column: number;
  // list is how wide the list is drawn, or would be once it's open.
  list: number;
  // room says whether the list fits beside the main area.
  room: boolean;
}

export function listWidth(width: number): number {
  return Number.isFinite(width) ? Math.min(LIST.max, Math.max(LIST.min, Math.round(width))) : LIST.usual;
}

// frameOf says what the left side shows in a window this wide. over is the
// person's wish to see the list where it has no room; with room it means
// nothing. No width changes the choice, so a list folded for lack of room is
// back when there's room again, and one the person folded stays folded.
export function frameOf(width: number, choice: FrameChoice, over: boolean): Frame {
  const list = listWidth(choice.width);
  const room = width - GUTTER - list >= MAIN_LEAST;
  if (room && !choice.folded) {
    return { left: "list", column: list, list, room };
  }
  return { left: !room && over ? "over" : "bar", column: BAR, list, room };
}

// The choices are kept per workspace, by its root, in one item of the storage
// every window of bunki shares: {v: 1, roots: {<root>: {folded, width, paneOpen,
// paneWidth}}}, the last two being the pane's (paneShape.ts). The workspace used
// last is the last in roots.
export const FRAME_KEY = "bunki.frame";
export const ROOTS_KEPT = 20;

export type Fields = Record<string, unknown>;

function fields(value: unknown): Fields | undefined {
  return typeof value === "object" && value !== null && !Array.isArray(value) ? (value as Fields) : undefined;
}

function stored(storage: Pick<Storage, "getItem">): Fields {
  try {
    const doc = fields(JSON.parse(storage.getItem(FRAME_KEY) ?? "null"));
    return doc?.["v"] === 1 ? doc : {};
  } catch {
    return {};
  }
}

// entries are the workspaces' own fields, the one used last at the end. A Map,
// since an object would sort a root that reads as a number to the front.
function entries(doc: Fields): Map<string, unknown> {
  return new Map(Object.entries(fields(doc["roots"]) ?? {}));
}

// kept is what's stored for a workspace, unread. A window with no workspace
// has none.
export function kept(storage: Pick<Storage, "getItem">, root: string | null): Fields | undefined {
  return root === null ? undefined : fields(entries(stored(storage)).get(root));
}

// readFrame gives the choice kept for a workspace. Whatever doesn't read gives
// the usual one.
export function readFrame(storage: Pick<Storage, "getItem">, root: string | null): FrameChoice {
  const mine = kept(storage, root);
  const width = mine?.["width"];
  return {
    folded: typeof mine?.["folded"] === "boolean" ? mine["folded"] : USUAL.folded,
    width: typeof width === "number" ? listWidth(width) : USUAL.width,
  };
}

// keep stores some of a workspace's fields. It reads what's stored again first,
// so two windows writing in turn lose nothing of another workspace's, and it
// leaves every other field as it is: the pane's when the list's are written, the
// other way round, and one a later version may have written. A storage that
// can't be written keeps nothing.
export function keep(storage: Pick<Storage, "getItem" | "setItem">, root: string | null, some: Fields): void {
  if (root === null) {
    return;
  }
  const doc = stored(storage);
  const roots = entries(doc);
  const before = fields(roots.get(root));
  roots.delete(root);
  roots.set(root, { ...before, ...some });
  try {
    storage.setItem(FRAME_KEY, JSON.stringify({ ...doc, v: 1, roots: Object.fromEntries([...roots].slice(-ROOTS_KEPT)) }));
  } catch {
    // The choice then holds until the window closes.
  }
}

export function writeFrame(storage: Pick<Storage, "getItem" | "setItem">, root: string | null, choice: FrameChoice): void {
  keep(storage, root, { folded: choice.folded, width: listWidth(choice.width) });
}
