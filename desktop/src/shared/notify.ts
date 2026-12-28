// The notification rule, written without electron so `npm test` runs it
// under plain Node, with the notifier, focus and clock handed in as
// shared/windows.ts has its own.
//
// Each bunki-core page sends, at the end of each 5-second cycle of its wait
// reads, a full snapshot of the needs its band drew with a stop mark that
// can tell (a batch), and after each task list whose ids changed, the ids it
// listed. NotifyState decides from those alone: a need that becomes stopped-on
// while no bunki window has the system's focus raises one notification. Its
// memory lasts until the app quits: when it started, the first listing it
// heard, the raisers it has seen read, each need's last state and when that
// was read, and an off latch that the first refusal sets. On macOS a gate
// (shared/permission.ts) says first whether macOS shows bunki's
// notifications, and the latch is set only when that can't be told.

/** The batch version the page sends. */
export const BATCH_VERSION = 1;

/** The most needs one batch may carry, and the most ids one listing may. */
export const MAX_NEEDS = 200;
export const MAX_IDS = 2000;

/** How long a group of transitions stays open for others to join. */
export const GROUP_MS = 1000;

/** The least time between two notifications, app-wide. */
export const FLOOR_MS = 30_000;

/** How often a window's batch is taken: one a second at most. */
export const BATCH_EVERY_MS = 1000;

/** How old an observation may be, by its readAt, and still be applied. */
export const STALE_MS = 10_000;

/** The longest title or body a notification carries, in characters. */
export const TEXT_MAX = 100;

/** Whether a need's raiser is stopped on it, as the band's mark said. */
export type StopState = "stopped_on" | "moved_past";

/**
 * One need the band drew with a stop mark that could tell: koto's identity
 * for it, its mark, when the raiser's answer arrived (the page's clock, in
 * milliseconds), the raiser's koto name and listed task id ("" when it isn't
 * a listed task), the need's age in seconds, the notification's title and
 * body, and the task the click selects.
 */
export interface Observation {
  identity: string;
  stop: StopState;
  readAt: number;
  raiser: string;
  task: string;
  age: number;
  title: string;
  body: string;
  select: string;
}

/** A page's snapshot of what its band drew, at the end of a wait cycle. */
export interface Batch {
  v: typeof BATCH_VERSION;
  needs: Observation[];
}

// The fields a batch and an observation hold: no more and no fewer.
const BATCH_FIELDS = ["needs", "v"];
const OBSERVATION_FIELDS = ["age", "body", "identity", "raiser", "readAt", "select", "stop", "task", "title"];

// koto's grammar for a need's identity, for a session name, and the shape
// of a listed task's id.
const IDENTITY = /^[A-Za-z0-9_~-][A-Za-z0-9._~-]{0,127}\/[0-9]{12}$/;
const KOTO_NAME = /^[A-Za-z][A-Za-z0-9._~-]{0,255}$/;
const TASK_ID = /^[A-Za-z0-9._-]{1,128}$/;

// The longest title or body a batch may carry before it's stripped and cut
// again here.
const MAX_SENT_TEXT = 400;

function hasExactly(o: object, fields: readonly string[]): boolean {
  const keys = Object.keys(o).sort();
  return keys.length === fields.length && keys.every((k, i) => k === fields[i]);
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v) && Object.getPrototypeOf(v) === Object.prototype;
}

function isTaskId(v: unknown): v is string {
  return typeof v === "string" && TASK_ID.test(v) && !v.includes("..");
}

function isText(v: unknown): v is string {
  return typeof v === "string" && v.length <= MAX_SENT_TEXT;
}

function observation(v: unknown): Observation | null {
  if (!isRecord(v) || !hasExactly(v, OBSERVATION_FIELDS)) {
    return null;
  }
  const { identity, stop, readAt, raiser, task, age, title, body, select } = v;
  if (
    typeof identity !== "string" ||
    !IDENTITY.test(identity) ||
    (stop !== "stopped_on" && stop !== "moved_past") ||
    typeof readAt !== "number" ||
    !Number.isFinite(readAt) ||
    typeof raiser !== "string" ||
    !KOTO_NAME.test(raiser) ||
    (task !== "" && !isTaskId(task)) ||
    typeof age !== "number" ||
    !Number.isFinite(age) ||
    age < 0 ||
    !isText(title) ||
    !isText(body) ||
    !isTaskId(select)
  ) {
    return null;
  }
  return { identity, stop, readAt, raiser, task: task as string, age, title: notifyText(title), body: notifyText(body), select };
}

/**
 * Reads a batch as the page sent it, or null when any of it fails a check:
 * the version, the fields of the batch and of each observation (a closed
 * set), each field's kind and characters, finite numbers, and at most
 * MAX_NEEDS needs. A message that fails one check is dropped whole. Title
 * and body come back stripped and cut again (notifyText).
 */
export function parseBatch(raw: unknown): Batch | null {
  if (!isRecord(raw) || !hasExactly(raw, BATCH_FIELDS) || raw.v !== BATCH_VERSION || !Array.isArray(raw.needs) || raw.needs.length > MAX_NEEDS) {
    return null;
  }
  const needs: Observation[] = [];
  for (const v of raw.needs) {
    const o = observation(v);
    if (o === null) {
      return null;
    }
    needs.push(o);
  }
  return { v: BATCH_VERSION, needs };
}

/** Reads a listing as the page sent it: at most MAX_IDS task ids, or null. */
export function parseListed(raw: unknown): string[] | null {
  if (!Array.isArray(raw) || raw.length > MAX_IDS || !raw.every(isTaskId)) {
    return null;
  }
  return [...raw];
}

// unshown are the characters a notification never carries: control,
// format (bidirectional overrides and isolates, zero-width characters),
// line and paragraph separators, the replacement character, variation
// selectors and the characters that draw blank without being spaces; and
// <, > and &, since a Linux notification server may draw a subset of markup
// in the body.
const unshown = /[\p{Cc}\p{Cf}\p{Zl}\p{Zp}\p{Variation_Selector}\uFFFD\u034F\u115F\u1160\u3164\uFFA0\u180E\u2800<>&]/gu;

/**
 * cut is s at most max characters: as it is, or its first max - 3 and
 * "...".
 */
export function cut(s: string, max: number): string {
  const chars = [...s];
  return chars.length <= max ? s : chars.slice(0, Math.max(0, max - 3)).join("") + "...";
}

/**
 * notifyText is s as a notification may carry it: what never shows
 * removed, and cut at TEXT_MAX characters.
 */
export function notifyText(s: string): string {
  return cut(s.replace(unshown, ""), TEXT_MAX);
}

/** What the notifier shows, and where its click goes. */
export interface Shown {
  title: string;
  body: string;
  /** The task the click selects. */
  select: string;
  /** The window that sent the transition, and the workspace it showed. */
  window: number;
  root: string | null;
}

/** Shows a notification; false when the system refused it. */
export interface Notifier {
  show(n: Shown): boolean;
}

/**
 * What a due notification does: "show" it, "drop" it because the system
 * wouldn't show it, or "keep" it while the system's own question is open.
 */
export type Verdict = "show" | "drop" | "keep";

/** Knows whether the system shows bunki's notifications, on macOS. */
export interface Gate {
  /** Finds out and answers, now or later, always once. */
  check(fn: (verdict: Verdict) => void): void;
  /** Whether it takes care of a failed notification, so nothing is turned off. */
  failed(): boolean;
}

/** Tells the time and sets and clears timers, so tests can run them by hand. */
export interface NotifyClock {
  now(): number;
  set(fn: () => void, ms: number): unknown;
  clear(handle: unknown): void;
}

export interface NotifyDeps {
  notifier: Notifier;
  /** Whether one of bunki's windows has the system's focus. */
  focused: () => boolean;
  clock: NotifyClock;
  /** Called once, when the first refusal sets the off latch. */
  onOff: () => void;
  /** Asked before each notification; none on Linux, where each one is shown. */
  gate?: Gate | undefined;
}

interface NeedRecord {
  stop: StopState;
  readAt: number;
}

interface Transition {
  o: Observation;
  window: number;
  root: string | null;
}

/**
 * NotifyState is the one place a notification is decided. Observations
 * apply in readAt order, and one no newer than the last applied for its
 * need is ignored, so two windows on one workspace, or a slow one, can't
 * flap a need. A raiser's first observation is a baseline, recorded and
 * never notified, when the raiser is in the first listing, or isn't a
 * listed task and its need was raised before the state started. Otherwise
 * stopped_on after nothing or moved_past is a transition: a need notifies
 * at most once while it stays stopped-on, and again only after moved-past.
 *
 * The first transition opens a group that stays open GROUP_MS, which
 * transitions from any window join. When it closes and a bunki window has
 * the focus, the group counts as notified and nothing shows. Otherwise one
 * notification names the oldest need in it, ending " and N more" when it
 * holds more; a need that has moved past by then drops out of it. At most
 * one shows every FLOOR_MS: a group that closes sooner waits that time out,
 * taking in what arrives meanwhile, and shows then if no bunki window has
 * the focus. A refusal sets the off latch: nothing
 * shows again until the app restarts.
 *
 * With a gate, a group that would show is first put to it. One it drops is
 * gone, and nothing is latched. One it keeps waits for answered, which takes
 * each session's newest need that a read of the last STALE_MS still found
 * stopped-on, and closes them as one group.
 */
export class NotifyState {
  private readonly deps: NotifyDeps;
  private readonly started: number;
  private first: ReadonlySet<string> | undefined;
  private readonly listings = new Map<number, ReadonlySet<string>>();
  private readonly raisers = new Set<string>();
  private readonly needs = new Map<string, NeedRecord>();
  private readonly lastBatch = new Map<number, number>();
  private group: Transition[] = [];
  private readonly kept = new Map<string, Transition>();
  private checking = false;
  private timer: unknown = undefined;
  private lastShown: number | undefined;
  private latch = false;

  constructor(deps: NotifyDeps) {
    this.deps = deps;
    this.started = deps.clock.now();
  }

  /** Whether a refusal has turned notifications off. */
  get off(): boolean {
    return this.latch;
  }

  /**
   * A window's listing: the first one heard from any window is the first
   * listing, and each window's latest is kept for the click. False when
   * the message fails its checks.
   */
  listed(window: number, raw: unknown): boolean {
    const ids = parseListed(raw);
    if (ids === null) {
      return false;
    }
    const set = new Set(ids);
    this.first ??= set;
    this.listings.set(window, set);
    return true;
  }

  /** The ids a window listed last, if it has listed any. */
  listing(window: number): ReadonlySet<string> | undefined {
    return this.listings.get(window);
  }

  /** Forgets a window that closed. */
  closed(window: number): void {
    this.listings.delete(window);
    this.lastBatch.delete(window);
  }

  /**
   * A window's batch, sent from a page on root. Taken at most once a
   * BATCH_EVERY_MS per window, and only once the first listing is heard.
   * False when it isn't taken: too soon, or failing its checks. An
   * observation older than STALE_MS, or as far in the future, is dropped on
   * its own.
   */
  observe(window: number, root: string | null, raw: unknown): boolean {
    const now = this.deps.clock.now();
    const last = this.lastBatch.get(window);
    if (last !== undefined && now - last < BATCH_EVERY_MS) {
      return false;
    }
    const batch = parseBatch(raw);
    if (batch === null) {
      return false;
    }
    this.lastBatch.set(window, now);
    if (this.first === undefined) {
      return true;
    }
    const fresh = batch.needs.filter((o) => Math.abs(now - o.readAt) <= STALE_MS).sort((a, b) => a.readAt - b.readAt);
    const newRaisers = new Set(fresh.map((o) => o.raiser).filter((r) => !this.raisers.has(r)));
    for (const o of fresh) {
      const was = this.needs.get(o.identity);
      if (was !== undefined && o.readAt <= was.readAt) {
        continue;
      }
      this.needs.set(o.identity, { stop: o.stop, readAt: o.readAt });
      if (newRaisers.has(o.raiser) && this.baseline(o)) {
        continue;
      }
      if (o.stop === "stopped_on" && was?.stop !== "stopped_on") {
        this.transition({ o, window, root });
      }
    }
    for (const r of newRaisers) {
      this.raisers.add(r);
    }
    return true;
  }

  /**
   * The system refused a notification: nothing shows again, unless the gate
   * takes care of it.
   */
  refused(): void {
    if (this.latch || this.deps.gate?.failed() === true) {
      return;
    }
    this.latch = true;
    this.group = [];
    this.kept.clear();
    this.deps.clock.clear(this.timer);
    this.timer = undefined;
    this.deps.onOff();
  }

  /** The system's question ended: what was kept for it shows, or is dropped. */
  answered(show: boolean): void {
    const now = this.deps.clock.now();
    const newest = new Map<string, Transition>();
    for (const t of this.kept.values()) {
      const need = this.needs.get(t.o.identity);
      if (!show || need?.stop !== "stopped_on" || now - need.readAt > STALE_MS) {
        continue;
      }
      const other = newest.get(t.o.raiser);
      if (other === undefined || raisedAt(t.o) >= raisedAt(other.o)) {
        newest.set(t.o.raiser, t);
      }
    }
    this.kept.clear();
    for (const t of newest.values()) {
      this.transition(t);
    }
  }

  // baseline says a raiser's first observation is one bunki found already
  // there: the raiser is in the first listing, or it isn't a listed task
  // and its need was raised before the state started.
  private baseline(o: Observation): boolean {
    if (o.task !== "") {
      return this.first?.has(o.task) === true;
    }
    return raisedAt(o) < this.started;
  }

  private transition(t: Transition): void {
    if (this.latch || this.group.some((g) => g.o.identity === t.o.identity)) {
      return;
    }
    this.group.push(t);
    if (this.timer === undefined && !this.checking) {
      this.timer = this.deps.clock.set(() => this.close(false), GROUP_MS);
    }
  }

  // close ends the group: counted as notified while a bunki window has the
  // focus, held until FLOOR_MS has passed since the last notification, else
  // shown as one.
  private close(waited: boolean): void {
    this.timer = undefined;
    if (this.latch || this.group.length === 0) {
      return;
    }
    if (this.deps.focused()) {
      this.group = [];
      return;
    }
    const now = this.deps.clock.now();
    if (!waited && this.lastShown !== undefined && now - this.lastShown < FLOOR_MS) {
      this.timer = this.deps.clock.set(() => this.close(true), this.lastShown + FLOOR_MS - now);
      return;
    }
    const gate = this.deps.gate;
    if (gate === undefined) {
      this.show();
      return;
    }
    this.checking = true;
    gate.check((verdict) => this.told(verdict));
  }

  // told ends a group the gate was asked about. The focus is read again when
  // it shows, since the answer may have taken a moment.
  private told(verdict: Verdict): void {
    this.checking = false;
    if (this.latch) {
      return;
    }
    if (verdict === "show" && !this.deps.focused()) {
      this.show();
      return;
    }
    if (verdict === "keep") {
      for (const t of this.group) {
        this.kept.set(t.o.identity, t);
      }
    }
    this.group = [];
  }

  // show shows the group as one notification.
  private show(): void {
    // A need that moved past while the group was open, or held, no longer
    // waits on anyone: it drops out.
    const group = this.group.filter((t) => this.needs.get(t.o.identity)?.stop === "stopped_on");
    this.group = [];
    if (group.length === 0) {
      return;
    }
    const oldest = group.reduce((a, b) => (raisedAt(b.o) < raisedAt(a.o) ? b : a));
    const more = group.length - 1;
    const suffix = more > 0 ? ` and ${more} more` : "";
    const shown: Shown = {
      title: oldest.o.title,
      body: cut(oldest.o.body, TEXT_MAX - suffix.length) + suffix,
      select: oldest.o.select,
      window: oldest.window,
      root: oldest.root,
    };
    let ok: boolean;
    try {
      ok = this.deps.notifier.show(shown);
    } catch {
      ok = false;
    }
    if (!ok) {
      this.refused();
      return;
    }
    this.lastShown = this.deps.clock.now();
  }
}

// raisedAt is when a need was raised, from its age when its raiser was read.
function raisedAt(o: Observation): number {
  return o.readAt - o.age * 1000;
}

/**
 * Where a click on a notification goes: the window that sent the
 * transition while it still shows the same workspace, else the window on
 * that workspace, else a new one ("open").
 */
export function clickWindow(
  n: Pick<Shown, "window" | "root">,
  rootOf: (window: number) => string | null | undefined,
  windowOn: (root: string) => number | undefined,
): number | "open" {
  if (rootOf(n.window) === n.root) {
    return n.window;
  }
  if (n.root !== null) {
    return windowOn(n.root) ?? "open";
  }
  return "open";
}
