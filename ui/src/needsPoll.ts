import { useEffect, useRef, useState } from "react";
import { getNeeds, type Fetch, type NeedsResult } from "./api";
import type { NeedsByTop, TreeRead } from "./lineage";
import type { Need, NeedChoice, NeedKind } from "./types";

// NEEDS_CYCLE_MS is how often each top session's needs are read.
export const NEEDS_CYCLE_MS = 5000;
// NEEDS_IN_FLIGHT is how many needs reads the window has in flight at once,
// the number of needs slots bunki-core has.
export const NEEDS_IN_FLIGHT = 2;
// NEEDS_RETRY_MS is how long after a busy answer (503) a read is asked again,
// once, within its cycle.
export const NEEDS_RETRY_MS = 1000;

// Clock sets and clears the poller's timers, so tests can run them by hand.
export interface Clock {
  set(fn: () => void, ms: number): unknown;
  clear(handle: unknown): void;
}

const realClock: Clock = {
  set: (fn, ms) => setTimeout(fn, ms),
  clear: (handle) => clearTimeout(handle as ReturnType<typeof setTimeout>),
};

// Top is what the poller tracks of one top session. due says the session
// was a top when the current cycle began, so the cycle's end judges it:
// unanswered by then, it reads failed. One that joins mid-cycle is asked at
// once but first judged at the end of the next cycle. answered says a read
// answered within the cycle; retried that its one retry after a busy answer
// was used; retry is that retry's timer while it waits.
interface Top {
  due: boolean;
  answered: boolean;
  inFlight: boolean;
  queued: boolean;
  retried: boolean;
  retry: unknown;
}

// NeedsPoller reads each top session's needs once a cycle, at most
// NEEDS_IN_FLIGHT at a time. A busy answer is asked again once after
// NEEDS_RETRY_MS within the cycle. A top session keeps its last answer while
// its next read is in flight; one whose cycle ends unanswered loses it and
// reads failed, so an earlier answer never stands in for a read that didn't
// come. onChange gets every answer held, by top session id, each time one
// changes.
export class NeedsPoller {
  private readonly tops = new Map<string, Top>();
  private readonly answers = new Map<string, TreeRead>();
  private queue: string[] = [];
  private running = 0;
  private cycle: unknown = undefined;
  private stopped = true;

  constructor(
    private readonly read: (id: string) => Promise<NeedsResult>,
    private readonly onChange: (answers: NeedsByTop) => void,
    private readonly onRefused: () => void = () => {},
    private readonly clock: Clock = realClock,
  ) {}

  // start begins the cycles; the first starts now.
  start(): void {
    if (!this.stopped) {
      return;
    }
    this.stopped = false;
    this.boundary();
  }

  // stop ends the cycles, clears every timer and forgets every top session
  // and answer, so a start after it reads afresh. Reads in flight finish,
  // but their answers are dropped.
  stop(): void {
    this.stopped = true;
    this.clock.clear(this.cycle);
    for (const top of this.tops.values()) {
      this.clock.clear(top.retry);
    }
    this.tops.clear();
    this.answers.clear();
    this.queue = [];
  }

  // setTops names the top sessions to read. One no longer named loses its
  // answer; a new one is asked at once, within the current cycle.
  setTops(ids: readonly string[]): void {
    const wanted = new Set(ids);
    let changed = false;
    for (const [id, top] of this.tops) {
      if (!wanted.has(id)) {
        this.clock.clear(top.retry);
        this.tops.delete(id);
      }
    }
    for (const id of [...this.answers.keys()]) {
      if (!wanted.has(id)) {
        this.answers.delete(id);
        changed = true;
      }
    }
    this.queue = this.queue.filter((id) => wanted.has(id));
    for (const id of wanted) {
      if (!this.tops.has(id)) {
        this.tops.set(id, { due: false, answered: false, inFlight: false, queued: false, retried: false, retry: undefined });
        this.enqueue(id);
      }
    }
    if (changed) {
      this.emit();
    }
    this.pump();
  }

  // boundary ends one cycle and starts the next: every top session asked at
  // the last cycle's start and not answered since reads failed, and every
  // top session is asked again unless its read is still in flight, in which
  // case that read's answer counts for the new cycle.
  private boundary(): void {
    if (this.stopped) {
      return;
    }
    let changed = false;
    for (const [id, top] of this.tops) {
      if (top.due && !top.answered) {
        this.answers.set(id, { state: "failed" });
        changed = true;
      }
      this.clock.clear(top.retry);
      top.retry = undefined;
      top.retried = false;
      top.due = true;
      top.answered = false;
      if (!top.inFlight) {
        this.enqueue(id);
      }
    }
    if (changed) {
      this.emit();
    }
    this.cycle = this.clock.set(() => this.boundary(), NEEDS_CYCLE_MS);
    this.pump();
  }

  private enqueue(id: string): void {
    const top = this.tops.get(id);
    if (top !== undefined && !top.queued && !top.inFlight) {
      top.queued = true;
      this.queue.push(id);
    }
  }

  // pump starts queued reads while fewer than NEEDS_IN_FLIGHT run. Reads of
  // top sessions no longer named still count until they end.
  private pump(): void {
    while (!this.stopped && this.running < NEEDS_IN_FLIGHT) {
      const id = this.queue.shift();
      if (id === undefined) {
        return;
      }
      const top = this.tops.get(id);
      if (top === undefined) {
        continue;
      }
      top.queued = false;
      top.inFlight = true;
      this.running++;
      void this.read(id)
        .catch((): NeedsResult => ({ ok: false, reason: "failed" }))
        .then((r) => {
          this.running--;
          this.answer(id, top, r);
          this.pump();
        });
    }
  }

  private answer(id: string, top: Top, r: NeedsResult): void {
    top.inFlight = false;
    if (this.stopped || this.tops.get(id) !== top) {
      return;
    }
    if (!r.ok && r.reason === "busy" && !top.retried) {
      top.retried = true;
      top.retry = this.clock.set(() => {
        top.retry = undefined;
        this.enqueue(id);
        this.pump();
      }, NEEDS_RETRY_MS);
      return;
    }
    if (!r.ok && r.reason === "refused") {
      this.onRefused();
    }
    top.answered = true;
    this.answers.set(id, treeRead(id, r));
    this.emit();
  }

  // emit hands onChange a copy, so a map it was given never changes after.
  private emit(): void {
    this.onChange(new Map(this.answers));
  }
}

// treeRead is what a read's result says of a tree: ok with its needs, a
// koto too old to read it whole, or failed for anything else, a needs
// document for another session included.
export function treeRead(id: string, r: NeedsResult): TreeRead {
  if (!r.ok || r.value.task_id !== id) {
    return { state: "failed" };
  }
  switch (r.value.status) {
    case "ok":
      return Array.isArray(r.value.needs)
        ? { state: "ok", needs: r.value.needs.flatMap(need), unread: r.value.unread === true, familyUnread: r.value.family_unread === true }
        : { state: "failed" };
    case "update_koto":
      return { state: "update_koto" };
    default:
      return { state: "failed" };
  }
}

const KINDS: readonly NeedKind[] = ["ask", "action", "check", "review"];

// need keeps an entry of a needs document that is a need, so a document with
// anything else in its list can't break a draw. A kind the page doesn't know
// reads ask, as bunki-core reads a missing one.
function need(v: unknown): Need[] {
  if (typeof v !== "object" || v === null) {
    return [];
  }
  const n = v as Record<string, unknown>;
  const raiser = n.raised_by as Record<string, unknown> | null | undefined;
  if (
    typeof n.identity !== "string" ||
    typeof n.text !== "string" ||
    typeof n.age_seconds !== "number" ||
    !Number.isFinite(n.age_seconds) ||
    typeof raiser !== "object" ||
    raiser === null ||
    typeof raiser.name !== "string"
  ) {
    return [];
  }
  const out: Need = {
    identity: n.identity,
    need_kind: KINDS.includes(n.need_kind as NeedKind) ? (n.need_kind as NeedKind) : "ask",
    text: n.text,
    shortened: n.shortened === true,
    choices: Array.isArray(n.choices) ? n.choices.flatMap(choice) : [],
    age_seconds: n.age_seconds,
    raised_by: typeof raiser.task_id === "string" ? { name: raiser.name, task_id: raiser.task_id } : { name: raiser.name },
  };
  if (typeof n.full_text === "string") {
    out.full_text = n.full_text;
  }
  return [out];
}

function choice(v: unknown): NeedChoice[] {
  if (typeof v !== "object" || v === null) {
    return [];
  }
  const c = v as Record<string, unknown>;
  if (typeof c.label !== "string" || typeof c.meaning !== "string") {
    return [];
  }
  const out: NeedChoice = { label: c.label, label_shortened: c.label_shortened === true, meaning: c.meaning, meaning_shortened: c.meaning_shortened === true };
  if (typeof c.label_full_text === "string") {
    out.label_full_text = c.label_full_text;
  }
  if (typeof c.meaning_full_text === "string") {
    out.meaning_full_text = c.meaning_full_text;
  }
  return [out];
}

// useNeeds keeps a NeedsPoller running while the view is mounted, reading
// the needs of tops, and gives the answers it holds. It reads with the
// fetchFn of the latest draw.
export function useNeeds(fetchFn: Fetch, tops: string[], onRefused?: () => void): NeedsByTop {
  const [answers, setAnswers] = useState<NeedsByTop>(() => new Map());
  const latest = useRef({ fetchFn, onRefused });
  latest.current = { fetchFn, onRefused };
  const poller = useRef<NeedsPoller | null>(null);
  const key = tops.join("\n");

  useEffect(() => {
    const p = new NeedsPoller(
      (id) => getNeeds(latest.current.fetchFn, id),
      setAnswers,
      () => latest.current.onRefused?.(),
    );
    poller.current = p;
    p.start();
    return () => {
      p.stop();
      poller.current = null;
    };
  }, []);

  useEffect(() => {
    poller.current?.setTops(key === "" ? [] : key.split("\n"));
  }, [key]);

  return answers;
}
