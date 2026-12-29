// The window model, written without electron so `npm test` runs it under
// plain Node. Each window shows one niwa workspace: bunki-core's page with
// the workspace's root in the address's query (WORKSPACE_PARAM). A window
// with no workspace in its address shows the page's chooser.
//
// The main process keeps one record, windows.json in the app's own folder:
// the default workspace, which the person picked last in a chooser, and the
// workspaces whose windows are open, and where each workspace's window was
// last. At the next start it opens a window on each open workspace, else one
// on the default, else one chooser.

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

/** A box on the screen, or a display's area free of docks and menu bars. */
export interface Area {
  x: number;
  y: number;
  width: number;
  height: number;
}

/**
 * Where a window is: its box when it isn't maximized, whether or not it is
 * now, and whether it's maximized.
 */
export interface Place extends Area {
  maximized: boolean;
}

/** The place of the window on one workspace, as the record holds it. */
export interface WorkspacePlace extends Place {
  root: string;
}

export interface WindowRecord {
  version: 1;
  /** The workspace root picked last in a chooser, or null before any pick. */
  default: string | null;
  /** The roots of the open workspace windows, in the order they opened. */
  open: string[];
  /**
   * Where each workspace's window was last, open or not, the one used last at
   * the end. The file may leave it out: a version of bunki that doesn't know
   * the field reads the rest, and writes the record without it.
   */
  places: WorkspacePlace[];
}

export const EMPTY_RECORD: WindowRecord = { version: 1, default: null, open: [], places: [] };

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
 * are read, and each once. A place that doesn't read is dropped alone, and
 * never costs the open windows.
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
  const { version, default: def, open, places } = doc as Record<string, unknown>;
  if (version !== 1 || (def !== null && !isRoot(def)) || !Array.isArray(open) || !open.every(isRoot)) {
    return EMPTY_RECORD;
  }
  return { version: 1, default: def, open: unique(open).slice(0, MAX_OPEN), places: parsePlaces(places) };
}

/** The most windows a start opens. */
export const MAX_OPEN = 20;

/** The most workspaces whose windows' places are kept, the ones used last. */
export const MAX_PLACES = 20;

// Further than any desktop reaches, and small enough for the window system.
const MAX_COORDINATE = 100_000;

function isPlace(value: Record<string, unknown>): boolean {
  const { x, y, width, height, maximized } = value;
  const within = (n: unknown, least: number): boolean => Number.isInteger(n) && (n as number) >= least && (n as number) <= MAX_COORDINATE;
  return within(x, -MAX_COORDINATE) && within(y, -MAX_COORDINATE) && within(width, 1) && within(height, 1) && typeof maximized === "boolean";
}

function parsePlaces(value: unknown): WorkspacePlace[] {
  if (!Array.isArray(value)) {
    return [];
  }
  const places = new Map<string, Place>();
  for (const entry of value as unknown[]) {
    if (typeof entry === "object" && entry !== null) {
      const fields = entry as Record<string, unknown>;
      if (isRoot(fields.root) && isPlace(fields)) {
        keepPlace(places, fields.root, fields as unknown as Place);
      }
    }
  }
  return listPlaces(places);
}

function samePlace(a: Place, b: Place): boolean {
  return a.x === b.x && a.y === b.y && a.width === b.width && a.height === b.height && a.maximized === b.maximized;
}

/** Makes place the one root was used at last, at the end of places, and drops the oldest past MAX_PLACES. */
function keepPlace(places: Map<string, Place>, root: string, place: Place): void {
  const { x, y, width, height, maximized } = place;
  places.delete(root);
  places.set(root, { x, y, width, height, maximized });
  for (const oldest of places.keys()) {
    if (places.size <= MAX_PLACES) {
      break;
    }
    places.delete(oldest);
  }
}

function listPlaces(places: Map<string, Place>): WorkspacePlace[] {
  return [...places].map(([root, place]) => ({ root, ...place }));
}

function unique(roots: string[]): string[] {
  return [...new Set(roots)];
}

/** The record's text, as the main process writes it. */
export function serializeRecord(record: WindowRecord): string {
  return JSON.stringify({ version: 1, default: record.default, open: unique(record.open), places: record.places }, null, 2) + "\n";
}

/** The smallest a window gets. */
export const MIN_SIZE = { width: 480, height: 320 };

/** The size of a workspace window or a chooser with no place kept. */
export const DEFAULT_SIZE = { width: 1200, height: 800 };

/** How much of place lies on area. */
function overlap(place: Area, area: Area): number {
  const across = Math.min(place.x + place.width, area.x + area.width) - Math.max(place.x, area.x);
  const down = Math.min(place.y + place.height, area.y + area.height) - Math.max(place.y, area.y);
  return Math.max(0, across) * Math.max(0, down);
}

/** place's size, cut to area's and never under MIN_SIZE. */
function sizeWithin(place: Area, area: Area): { width: number; height: number } {
  return {
    width: Math.max(MIN_SIZE.width, Math.min(place.width, area.width)),
    height: Math.max(MIN_SIZE.height, Math.min(place.height, area.height)),
  };
}

/** Moves a side that starts at start and is length long inside the side from edge on, extent long. */
function moveWithin(start: number, length: number, edge: number, extent: number): number {
  return Math.max(edge, Math.min(start, edge + extent - length));
}

/**
 * place as a window can open there now, areas being what the displays have
 * free, the main one's first: cut to the display that holds most of it and
 * moved wholly onto that display, or centred on the first when none holds
 * any of it.
 */
export function fitPlace(place: Place, areas: Area[]): Place {
  const [first] = areas;
  if (first === undefined) {
    return place;
  }
  const most = areas.reduce((best, area) => (overlap(place, area) > overlap(place, best) ? area : best), first);
  const { width, height } = sizeWithin(place, most);
  const { maximized } = place;
  if (overlap(place, most) === 0) {
    const x = Math.max(most.x, most.x + Math.floor((most.width - width) / 2));
    const y = Math.max(most.y, most.y + Math.floor((most.height - height) / 2));
    return { x, y, width, height, maximized };
  }
  return {
    x: moveWithin(place.x, width, most.x, most.width),
    y: moveWithin(place.y, height, most.y, most.height),
    width,
    height,
    maximized,
  };
}

/** What a workspace window or a chooser opens with. Without x and y the system places it. */
export interface Opening {
  width: number;
  height: number;
  x?: number;
  y?: number;
  maximized: boolean;
}

/**
 * How to open a window whose kept place is place, undefined when it has none.
 * With givesPlaces false (systemGivesPlaces) only the size comes back, cut to
 * the largest display, since nothing says which one the window opens on.
 */
export function openingAt(place: Place | undefined, areas: Area[], givesPlaces: boolean): Opening {
  if (place === undefined) {
    return { ...DEFAULT_SIZE, maximized: false };
  }
  if (givesPlaces) {
    return fitPlace(place, areas);
  }
  const [first, ...rest] = areas;
  const largest = rest.reduce((best, area) => (best !== undefined && area.width * area.height > best.width * best.height ? area : best), first);
  return { ...sizeWithin(place, largest ?? place), maximized: place.maximized };
}

/**
 * Whether the system tells an app where its window is and lets it say where
 * one opens. Wayland does neither. On Linux the runtime draws on Wayland in a
 * Wayland session unless its --ozone-platform switch, here ozonePlatform
 * ("" when it isn't given), names another. A session whose type isn't said is
 * Wayland's when it has a Wayland display and no X one.
 */
export function systemGivesPlaces(platform: string, env: Record<string, string | undefined>, ozonePlatform: string): boolean {
  if (platform !== "linux" || ozonePlatform === "x11") {
    return true;
  }
  if (ozonePlatform === "wayland" || env.XDG_SESSION_TYPE === "wayland") {
    return false;
  }
  return !env.WAYLAND_DISPLAY || Boolean(env.DISPLAY);
}

/** What readPlace asks a window. */
export interface PlacedWindow {
  getNormalBounds(): Area;
  isMaximized(): boolean;
  isMinimized(): boolean;
  isFullScreen(): boolean;
}

/**
 * Where win is now. A minimized or full-screen window doesn't say whether
 * it's maximized underneath, so then before, the place kept last, does. Where
 * givesPlaces is false the window's own position means nothing, so before's
 * stays: one kept under X11 is still there after a Wayland session. box is
 * the unmaximized box when the window itself can't be asked (NormalBox).
 */
export function readPlace(win: PlacedWindow, before: Place | undefined, givesPlaces: boolean, box: Area = win.getNormalBounds()): Place {
  const { width, height } = box;
  const { x, y } = givesPlaces ? box : (before ?? box);
  const covered = win.isMinimized() || win.isFullScreen();
  const maximized = win.isMaximized() || (covered && before?.maximized === true);
  return { x: Math.round(x), y: Math.round(y), width: Math.round(width), height: Math.round(height), maximized };
}

/** How long a window stays still before its place is kept. */
export const PLACE_SETTLE_MS = 500;

/** What watchPlace hears from a window. */
export interface MovingWindow {
  on(event: "move", listener: () => void): unknown;
  on(event: "resize", listener: () => void): unknown;
  on(event: "maximize", listener: () => void): unknown;
  on(event: "unmaximize", listener: () => void): unknown;
  on(event: "enter-full-screen", listener: () => void): unknown;
  on(event: "leave-full-screen", listener: () => void): unknown;
  on(event: "close", listener: () => void): unknown;
  on(event: "closed", listener: () => void): unknown;
}

/**
 * Calls take PLACE_SETTLE_MS after win last moved or changed size, and at once
 * when it's about to close, since a closed window's bounds can't be read. A
 * quit closes every window before it waits for anything, so nothing is lost
 * to one. take hears whether the window had been still.
 */
export function watchPlace(win: MovingWindow, take: (still: boolean) => void): void {
  let settling: ReturnType<typeof setTimeout> | undefined;
  const changed = (): void => {
    clearTimeout(settling);
    settling = setTimeout(() => take(true), PLACE_SETTLE_MS);
  };
  win.on("move", changed);
  win.on("resize", changed);
  win.on("maximize", changed);
  win.on("unmaximize", changed);
  win.on("enter-full-screen", changed);
  win.on("leave-full-screen", changed);
  win.on("close", () => {
    clearTimeout(settling);
    take(false);
  });
  win.on("closed", () => clearTimeout(settling));
}

/**
 * How long before a window turns out zoomed or full screen a box read from it
 * may already be one from the change, which macOS animates. The longer of the
 * two takes about a second.
 */
export const ZOOM_CHANGE_MS = 1500;

/**
 * A window's unmaximized box on macOS. There getNormalBounds gives the box
 * the window opened with once the person zooms it or makes it full screen, so
 * the box is remembered from while the window is neither. start is the box
 * until one is read: the kept place's, if there is one, since a window that
 * opens zoomed never says it.
 */
export class NormalBox {
  // The box read last from before any change that may be under way, and those
  // read since, which one that turns out to be under way takes back.
  private sure: Area;
  private recent: { box: Area; at: number }[] = [];
  private readonly win: PlacedWindow;
  // From enter-full-screen to leave-full-screen, which comes once the window
  // is back, while isFullScreen may say so earlier.
  private fullScreen = false;
  // Zoomed or full screen when last looked at, and not still since.
  private returning = false;

  constructor(win: PlacedWindow & MovingWindow, start: Area) {
    this.win = win;
    this.sure = start;
    win.on("maximize", () => this.read(false));
    win.on("enter-full-screen", () => {
      this.fullScreen = true;
      this.read(false);
    });
    win.on("leave-full-screen", () => (this.fullScreen = false));
    // A window that opens zoomed was zoomed before anyone listened.
    this.read(false);
  }

  /** The app puts the window at box itself. */
  set(box: Area): void {
    this.sure = box;
    this.recent = [];
  }

  /**
   * The box now. still says that the window has stopped changing: until then
   * one on its way back from a zoom or full screen has the box it goes back to.
   */
  read(still: boolean): Area {
    const now = Date.now();
    while (this.recent[0] !== undefined && this.recent[0].at < now - ZOOM_CHANGE_MS) {
      this.sure = this.recent.shift()!.box;
    }
    const changed = this.win.isMaximized() || this.win.isFullScreen() || this.fullScreen;
    if (changed) {
      this.recent = [];
    }
    const minimized = this.win.isMinimized();
    // Nothing says when a window comes back from the Dock, so being there
    // changes nothing for the reads after it.
    this.returning = changed || (this.returning && (!still || minimized));
    if (this.returning || minimized) {
      return this.recent.at(-1)?.box ?? this.sure;
    }
    const box = this.win.getNormalBounds();
    if (still) {
      this.recent.push({ box, at: now });
    }
    return box;
  }
}

/** What moveTo asks of a window. */
export interface MovableWindow {
  isMaximized(): boolean;
  unmaximize(): void;
  setBounds(bounds: { width: number; height: number; x?: number; y?: number }): void;
  maximize(): void;
}

/**
 * Puts an open window where opening says, as if it had opened there. The box
 * is set while the window isn't maximized, so it's the one unmaximizing gives
 * back, and the one readPlace then reads.
 */
export function moveTo(win: MovableWindow, { maximized, ...bounds }: Opening): void {
  if (win.isMaximized()) {
    win.unmaximize();
  }
  win.setBounds(bounds);
  if (maximized) {
    win.maximize();
  }
}

/**
 * How long a window waits after a pick in its chooser before it moves: longer
 * than a double click usually takes, and as long as the page's permission card
 * takes no press after it moves (SETTLE_MS in ui/src/cardPlace.tsx).
 */
export const PICK_SETTLE_MS = 700;

/** What a mouse event's listener may do with it. */
interface Preventable {
  preventDefault(): void;
}

type MouseListener = (event: Preventable, mouse: { type: string }) => void;

/** What afterPick hears from a window and its page. */
export interface PickedWindow {
  isFullScreen(): boolean;
  once(event: "leave-full-screen", listener: () => void): unknown;
  on(event: "closed", listener: () => void): unknown;
  webContents: {
    on(event: "before-mouse-event", listener: MouseListener): unknown;
    off(event: "before-mouse-event", listener: MouseListener): unknown;
  };
}

/**
 * Calls move PICK_SETTLE_MS after a pick in win's chooser, and keeps every
 * press made before then from the page. Were the window to move at once, a
 * double click's second click would land on whatever came under the pointer:
 * a row, the title bar, which the page can't guard, or another window. While
 * the window stays, it lands where the first did, and does nothing. A press
 * made after the move is the page's. Keys aren't kept from it: they go to what
 * has the focus, wherever the window is. A full-screen window fills its
 * display, so it moves once it leaves full screen, and a closed one never does.
 */
export function afterPick(win: PickedWindow, move: () => void): void {
  let waiting = true;
  // Whether the press now held down began while waiting, so its release goes
  // with it even when that comes after the move.
  let pressed = false;
  const onMouse: MouseListener = (event, mouse) => {
    if (mouse.type === "mouseDown") {
      pressed = waiting;
      if (waiting) {
        event.preventDefault();
      }
    } else if (mouse.type === "mouseUp" && pressed) {
      pressed = false;
      event.preventDefault();
    }
    if (!waiting && !pressed) {
      win.webContents.off("before-mouse-event", onMouse);
    }
  };
  win.webContents.on("before-mouse-event", onMouse);
  const timer = setTimeout(() => {
    waiting = false;
    if (!pressed) {
      win.webContents.off("before-mouse-event", onMouse);
    }
    if (win.isFullScreen()) {
      win.once("leave-full-screen", move);
    } else {
      move();
    }
  }, PICK_SETTLE_MS);
  win.on("closed", () => clearTimeout(timer));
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
 * The open windows' workspaces, as the record keeps them, and each
 * workspace's place. The main process tells it when a window opens, shows
 * another workspace, moves and closes, and when the person picks in a
 * chooser; record() is what to write.
 */
export class OpenWindows {
  private defaultRoot: string | null;
  // In opening order; a chooser window's root is null.
  private readonly windows = new Map<number, string | null>();
  // Windows closed within CLOSE_GRACE_MS, with when they closed.
  private readonly closing = new Map<number, { root: string | null; at: number }>();
  // By workspace root, the one used last at the end.
  private readonly places = new Map<string, Place>();
  // Which window came to which workspace, in that order. A workspace can show
  // in two windows, after a pick of one that's open already; the first to come
  // is the one whose place is kept. A closed window stays here for as long as
  // it counts as open, so a quit that closes it first doesn't hand its
  // workspace's place to the other.
  private claims: { id: number; root: string }[] = [];
  // Chooser windows on their way to the place of the workspace picked.
  private readonly returning = new Set<number>();
  // Windows that stayed where they were when another workspace was picked in
  // them, one with a place of its own: where that is, null until it's told.
  private readonly stayed = new Map<number, Place | null>();

  constructor(start: WindowRecord) {
    this.defaultRoot = start.default;
    for (const { root, ...place } of start.places) {
      keepPlace(this.places, root, place);
    }
  }

  opened(id: number, root: string | null): void {
    this.claim(id, root);
    this.windows.set(id, root);
    const place = this.placeOn(root);
    if (root !== null && place !== undefined) {
      keepPlace(this.places, root, place);
    }
  }

  /** Whether an open window other than id shows root. */
  private openElsewhere(id: number, root: string): boolean {
    return [...this.windows].some(([other, r]) => other !== id && r === root);
  }

  private claim(id: number, root: string | null): void {
    // With no other window open on root, id is the one: a claim still there is
    // a closed window's.
    const alone = root !== null && !this.openElsewhere(id, root);
    this.claims = this.claims.filter((c) => c.id !== id && !(alone && c.root === root));
    if (root !== null) {
      this.claims.push({ id, root });
    }
  }

  /**
   * Window id is at place, which is its workspace's from now on. A chooser
   * has none to keep it for. Neither has a window on its way to its
   * workspace's place, nor one whose workspace another window showed first,
   * while that one is open. One that stayed where it was at a pick leaves the
   * workspace's place alone until it's moved or resized. A place the next start
   * couldn't read isn't kept.
   */
  placed(id: number, place: Place): void {
    const root = this.windows.get(id);
    if (root === undefined || root === null || this.returning.has(id) || !isPlace({ ...place })) {
      return;
    }
    const at = this.stayed.get(id);
    if (at === null) {
      this.stayed.set(id, { ...place });
      return;
    }
    if (at !== undefined && samePlace(at, place)) {
      return;
    }
    this.stayed.delete(id);
    if (this.claims.find((c) => c.root === root)?.id === id) {
      keepPlace(this.places, root, place);
    }
  }

  /** The place kept for root's window, if any; a chooser, null, has none. */
  placeOn(root: string | null): Place | undefined {
    return root === null ? undefined : this.places.get(root);
  }

  /**
   * Window id now shows root. A pick in the page, an in-page change of the
   * address to another root, also sets the default; an in-page change that
   * keeps the root (the page stripping its start code) isn't a pick.
   *
   * The answer is whether the window goes to root's kept place: a window that
   * had no workspace does when there is one and no other window is open on
   * root. Until arrives(id) its own place isn't kept. A pick made while the
   * window is on its way sends it to the newer place, by the arrives(id)
   * that's due already. Any other window stays where it is, also when niwa no
   * longer lists the workspace it had. After a pick the place kept for root
   * then stands until the person moves or resizes the window; a page that
   * loads another workspace brings the window's place with it.
   */
  shows(id: number, root: string | null, picked: boolean): boolean {
    const was = this.windows.get(id);
    if (was === undefined || root === was) {
      return false;
    }
    this.claim(id, root);
    this.windows.set(id, root);
    const due = this.returning.delete(id);
    if (picked && root !== null) {
      this.defaultRoot = root;
    }
    this.stayed.delete(id);
    const chooser = was === null || due;
    const kept = this.placeOn(root);
    if (!chooser && picked && root !== null && kept !== undefined) {
      this.stayed.set(id, null);
      keepPlace(this.places, root, kept);
    }
    if (!chooser || root === null || this.openElsewhere(id, root) || !this.places.has(root)) {
      return false;
    }
    this.returning.add(id);
    return !due;
  }

  /**
   * Window id goes to its workspace's place now: that place, or undefined when
   * the window has closed or shows something else since shows() said it goes.
   */
  arrives(id: number): Place | undefined {
    return this.returning.delete(id) ? this.placeOn(this.windows.get(id) ?? null) : undefined;
  }

  closed(id: number, now: number): void {
    const root = this.windows.get(id);
    if (root === undefined) {
      return;
    }
    this.windows.delete(id);
    this.returning.delete(id);
    this.stayed.delete(id);
    this.closing.set(id, { root, at: now });
  }

  /** Drops the windows that closed more than CLOSE_GRACE_MS before now. */
  settle(now: number): void {
    for (const [id, c] of this.closing) {
      if (now - c.at >= CLOSE_GRACE_MS) {
        this.closing.delete(id);
        this.claims = this.claims.filter((claim) => claim.id !== id);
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
   * What to write: the default, every workspace window open or closed
   * within the grace, closed ones first since they opened earlier, and the
   * places.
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
    return { version: 1, default: this.defaultRoot, open: unique(roots).slice(0, MAX_OPEN), places: listPlaces(this.places) };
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
