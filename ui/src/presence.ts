import { useEffect, useRef, useState } from "react";
import { postPresence, type Fetch, type Lease, type PresenceResult, type PresenceState, type PresenceWord } from "./api";

// The page tells bunki-core whether the person is in the open session, so
// bunki-core can hold a koto lease on it. The person counts as present while
// a conversation is open, the window has focus, and the last counted input is
// under IDLE_MS old. bunki-core takes, renews and releases the lease; the
// page only says what it sees, on every change and on a beat while a
// conversation is open. The beat of a window that's away says open, which tells
// bunki-core that the window is still there and leaves the lease alone.

// IDLE_MS is how long the page waits after the last counted input before it
// says the person is away.
export const IDLE_MS = 300_000;

// BEAT_MS is how often the page says present again while it stays present, and
// open while it's away. bunki-core stops renewing a lease once the page has been
// silent for 30 seconds, so a beat of 10 survives one lost word.
export const BEAT_MS = 10_000;

// PRESENCE_FAILED is the conversation's notice while bunki-core says the
// lease for the open session failed.
export const PRESENCE_FAILED = "bunki can't tell koto you're here, so this session may be treated as unattended";

// OpenSession is the session the window shows: its workspace root and id.
export interface OpenSession {
  workspace: string;
  task: string;
}

// InputEvent is the part of a window event the tracker reads.
export interface InputEvent {
  type: string;
  isTrusted: boolean;
  screenX?: number;
  screenY?: number;
}

// PresenceHost is what the tracker reads from the page and the clock: the
// window's events, whether it has focus, the time, and timers. browserHost
// is the real one; tests pass fakes.
export interface PresenceHost {
  addEventListener(type: string, fn: (event: InputEvent) => void, capture: boolean): void;
  removeEventListener(type: string, fn: (event: InputEvent) => void, capture: boolean): void;
  hasFocus(): boolean;
  // hidden says whether the page can't be seen: another tab, a minimized
  // window, a locked screen.
  hidden(): boolean;
  now(): number;
  setTimeout(fn: () => void, ms: number): unknown;
  clearTimeout(handle: unknown): void;
}

// browserHost is the tracker's host in the page: the window's events and
// focus, Date.now and the window's timers. visibilitychange is the
// document's event, so it's listened to there.
export function browserHost(win: Window): PresenceHost {
  const target = (type: string): EventTarget => (type === "visibilitychange" ? win.document : win);
  return {
    addEventListener: (type, fn, capture) => target(type).addEventListener(type, fn as unknown as EventListener, capture),
    removeEventListener: (type, fn, capture) => target(type).removeEventListener(type, fn as unknown as EventListener, capture),
    hasFocus: () => win.document.hasFocus(),
    hidden: () => win.document.hidden,
    now: () => Date.now(),
    setTimeout: (fn, ms) => win.setTimeout(fn, ms),
    clearTimeout: (handle) => win.clearTimeout(handle as number),
  };
}

// Post sends one word and answers what came of it; keepalive is set for the
// word sent as the page goes away.
export type Post = (word: PresenceWord, keepalive: boolean) => Promise<PresenceResult>;

// COUNTED are the inputs that show a person at the window. scroll isn't one:
// the page scrolls itself as a conversation streams in, and a person's own
// scroll arrives as a wheel, a key or a press anyway.
const COUNTED = ["keydown", "pointerdown", "wheel", "pointermove"];

// PresenceTracker works out the person's presence in the open session and
// posts it. It posts only when the state or the session changes, plus the
// beat; switching sessions says left for the old one before anything for the
// new one. An open for the new one follows at once, and its present or away once
// that left is answered.
export class PresenceTracker {
  // id names this window to bunki-core. It's kept in memory only: a page
  // loaded again counts its words from 1, and a copied tab copies what the
  // browser stored for the first.
  private readonly id = crypto.randomUUID();
  private open: OpenSession | null = null;
  private focused = false;
  private lastInput = 0;
  private pointer: { x: number; y: number } | null = null;
  // sent is the last word posted for the open session, if any. An open isn't
  // kept: it changes nothing about what was said before it.
  private sent: { task: string; state: PresenceState } | null = null;
  private beat: unknown = null;
  private idle: unknown = null;
  private started = false;
  // outcomes holds the last lease outcome answered for each session, and
  // answered the number of the word it answered, so a late answer to an
  // earlier word doesn't replace a newer one.
  private readonly outcomes = new Map<string, { lease: Lease; word: number }>();
  private words = 0;
  // leaving settles once the left said for the session the window last
  // left has been answered, or has failed. Every word but an open, or one sent
  // as the page goes away, waits for it, so bunki-core never hears a new
  // session's present before the old one's left: heard the other way round, it
  // would release the new session's lease.
  private leaving: Promise<void> | null = null;
  private readonly watchers = new Set<() => void>();

  constructor(
    private readonly host: PresenceHost,
    private readonly post: Post,
    private readonly onRefused?: () => void,
  ) {}

  // start listens to the window. The person counts as having just been
  // there: the page was opened by them a moment ago.
  start(): void {
    if (this.started) {
      return;
    }
    this.started = true;
    this.focused = this.host.hasFocus();
    this.lastInput = this.host.now();
    for (const type of COUNTED) {
      this.host.addEventListener(type, this.onInput, true);
    }
    this.host.addEventListener("focus", this.onFocus, false);
    this.host.addEventListener("blur", this.onBlur, false);
    this.host.addEventListener("pagehide", this.onPageHide, false);
    this.host.addEventListener("visibilitychange", this.onVisibility, false);
    this.update();
  }

  // stop stops listening and stops the timers, and says left for the open
  // session with keepalive, as the page going away does: the tracker goes
  // when the view that holds it does, and nothing would say left after.
  stop(): void {
    if (!this.started) {
      return;
    }
    this.sayLeft();
    this.started = false;
    for (const type of COUNTED) {
      this.host.removeEventListener(type, this.onInput, true);
    }
    this.host.removeEventListener("focus", this.onFocus, false);
    this.host.removeEventListener("blur", this.onBlur, false);
    this.host.removeEventListener("pagehide", this.onPageHide, false);
    this.host.removeEventListener("visibilitychange", this.onVisibility, false);
    this.stopBeat();
    this.stopIdle();
  }

  // setOpen sets the session the window shows, or null for none. Leaving a
  // session says left for it first, and the words that follow wait for
  // that left to be answered. That can take as long as niwa does, and a request
  // of the next session waits only 3 seconds for its conversation to open, so
  // an open for it goes ahead of them. It leaves the lease alone.
  setOpen(next: OpenSession | null): void {
    const was = this.open;
    if (was?.task === next?.task && was?.workspace === next?.workspace) {
      return;
    }
    if (was !== null && this.sent !== null && this.sent.state !== "left") {
      const gate: Promise<void> = this.send(was, "left", false).then(() => {
        if (this.leaving === gate) {
          this.leaving = null;
        }
      });
      this.leaving = gate;
    }
    this.open = next;
    this.sent = null;
    this.stopBeat();
    if (this.started && next !== null && this.leaving !== null) {
      void this.send(next, "open", false);
    }
    this.update();
  }

  // failed says whether the last answer for the open session said its lease
  // failed.
  failed(): boolean {
    return this.open !== null && this.outcomes.get(this.open.task)?.lease === "failed";
  }

  // watch calls fn whenever an answer may have changed failed(); it returns
  // the call that stops it.
  watch(fn: () => void): () => void {
    this.watchers.add(fn);
    return () => this.watchers.delete(fn);
  }

  private present(): boolean {
    return this.open !== null && this.focused && !this.host.hidden() && this.host.now() - this.lastInput < IDLE_MS;
  }

  // update works out the state and posts it if it changed. While present,
  // the idle timer is set for the moment the last input turns IDLE_MS old.
  private update(): void {
    this.stopIdle();
    if (!this.started || this.open === null) {
      this.stopBeat();
      return;
    }
    const present = this.present();
    if (present) {
      this.idle = this.host.setTimeout(() => {
        this.idle = null;
        this.update();
      }, this.lastInput + IDLE_MS - this.host.now());
    }
    const state: PresenceState = present ? "present" : "away";
    // The browser hides a page after its pagehide. Whatever came after the left
    // said then would open the conversation again.
    if (this.sent?.state === "left" && this.host.hidden()) {
      return;
    }
    if (this.sent?.task === this.open.task && this.sent.state === state) {
      return;
    }
    this.stopBeat();
    void this.send(this.open, state, false);
    this.startBeat();
  }

  private startBeat(): void {
    this.beat = this.host.setTimeout(() => {
      this.beat = null;
      const present = this.present();
      if (this.open !== null && this.sent?.state === (present ? "present" : "away")) {
        void this.send(this.open, present ? "present" : "open", false);
        this.startBeat();
      } else {
        this.update();
      }
    }, BEAT_MS);
  }

  private stopBeat(): void {
    if (this.beat !== null) {
      this.host.clearTimeout(this.beat);
      this.beat = null;
    }
  }

  private stopIdle(): void {
    if (this.idle !== null) {
      this.host.clearTimeout(this.idle);
      this.idle = null;
    }
  }

  // send posts one word and settles once its answer is taken. A word sent
  // while a left is still unanswered waits for it, but for an open, which
  // doesn't touch the lease, and one sent with keepalive as the page goes away,
  // which can't wait. bunki-core puts them in order by their numbers.
  private send(session: OpenSession, state: PresenceState, keepalive: boolean): Promise<void> {
    if (session === this.open && state !== "open") {
      this.sent = { task: session.task, state };
    }
    const word = ++this.words;
    const task = session.task;
    const go = (): Promise<void> =>
      this.post({ workspace: session.workspace, task, state, window: this.id, word }, keepalive).then(
        (r) => this.answered(task, word, r),
        () => undefined,
      );
    if (this.leaving !== null && !keepalive && state !== "open") {
      return this.leaving.then(go);
    }
    return go();
  }

  // sayLeft says left with keepalive for the open session, unless left was
  // the last word for it, and stops the timers.
  private sayLeft(): void {
    this.stopBeat();
    this.stopIdle();
    if (this.open !== null && this.sent?.state !== "left") {
      void this.send(this.open, "left", true);
    }
  }

  // answered keeps a lease outcome for its session. A refusal or an answer
  // the page can't read says nothing about the lease, so it changes nothing,
  // and the next change or beat posts again; a credential the core no longer
  // takes goes the page's usual way.
  private answered(task: string, word: number, r: PresenceResult): void {
    if (r.result === "credential") {
      this.onRefused?.();
      return;
    }
    if (r.result !== "lease") {
      return;
    }
    const last = this.outcomes.get(task);
    if (last !== undefined && last.word > word) {
      return;
    }
    this.outcomes.set(task, { lease: r.lease, word });
    for (const fn of [...this.watchers]) {
      fn();
    }
  }

  // onInput counts a trusted key, press, wheel or moved pointer while the
  // window has focus. A pointer move counts only when the pointer's screen
  // position changed: Chromium also sends one when content shifts under a
  // still pointer, which an agent's output streaming in would do. Events a
  // script made (isTrusted false) never count.
  private readonly onInput = (event: InputEvent): void => {
    if (!event.isTrusted) {
      return;
    }
    if (event.type === "pointermove") {
      const x = event.screenX ?? 0;
      const y = event.screenY ?? 0;
      const moved = this.pointer === null || this.pointer.x !== x || this.pointer.y !== y;
      this.pointer = { x, y };
      if (!moved) {
        return;
      }
    }
    if (!this.focused) {
      return;
    }
    this.lastInput = this.host.now();
    this.update();
  };

  private readonly onFocus = (): void => {
    this.focused = true;
    this.update();
  };

  private readonly onBlur = (): void => {
    this.focused = false;
    this.update();
  };

  // onPageHide says left for the open session with keepalive, so the word
  // outlives the page. If it never arrives, the lease lapses once bunki-core
  // hears nothing more.
  private readonly onPageHide = (): void => {
    this.sayLeft();
  };

  // onVisibility follows the page being hidden or shown: hidden reads as
  // away, and shown again as present when the rest still holds.
  private readonly onVisibility = (): void => {
    this.update();
  };
}

// usePresence runs a tracker for the window while host is given, fed the
// open session, and answers whether the open session's lease failed. With
// no host, as in tests of other views, nothing is tracked or posted.
export function usePresence(
  host: PresenceHost | undefined,
  fetchFn: Fetch,
  open: OpenSession | null,
  onRefused?: () => void,
): boolean {
  const [failed, setFailed] = useState(false);
  const tracker = useRef<PresenceTracker | null>(null);
  // The latest fetch and refusal handler, read when a word is posted, so a
  // new one doesn't restart the tracker.
  const latest = useRef({ fetchFn, onRefused });
  latest.current = { fetchFn, onRefused };

  useEffect(() => {
    if (host === undefined) {
      return;
    }
    const t = new PresenceTracker(
      host,
      (word, keepalive) => postPresence(latest.current.fetchFn, word, keepalive),
      () => latest.current.onRefused?.(),
    );
    tracker.current = t;
    const unwatch = t.watch(() => setFailed(t.failed()));
    t.start();
    return () => {
      unwatch();
      t.stop();
      if (tracker.current === t) {
        tracker.current = null;
      }
    };
  }, [host]);

  const workspace = open?.workspace;
  const task = open?.task;
  useEffect(() => {
    const t = tracker.current;
    if (t === null) {
      return;
    }
    t.setOpen(workspace === undefined || task === undefined ? null : { workspace, task });
    setFailed(t.failed());
  }, [host, workspace, task]);

  return failed;
}
