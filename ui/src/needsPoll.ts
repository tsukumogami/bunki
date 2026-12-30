import { useEffect, useRef, useState } from "react";
import { getNeeds, type Fetch, type NeedsResult } from "./api";
import type { NeedsByTop, TreeRead } from "./lineage";
import { realClock, type Clock as Timers } from "./poller";
import { needContent, sending } from "./needContent";
import type { Elsewhere, Need, NeedChoice, NeedKind } from "./types";

// NEEDS_CYCLE_MS is how often each top session's needs are read, while
// reading them all takes no longer than a quarter of it.
export const NEEDS_CYCLE_MS = 5000;
// NEEDS_CYCLE_MAX_MS is the longest a cycle gets, however many top sessions
// there are. While koto answers within 3 seconds a need has to show within 10
// seconds of being raised (R12 in docs/prds/PRD-window-needs.md): it can wait
// a whole cycle for the next read of its tree and then for that read.
// Requests waiting on a niwa listing can also hold the browser's connections, and a needs read behind them, for
// as long as the listing runs. bunki-core keeps a raiser's name
// readable for over twice as long (RaiserTTL in core/internal/api/raisers.go).
export const NEEDS_CYCLE_MAX_MS = 7000;
// NEEDS_REST is how many times as long as a cycle's reads took the poller
// rests after them, between the two bounds above. Each read runs koto over
// the whole session store, so with many top sessions a fixed cycle keeps a
// processor busy for as long as the window is open (bunki#215).
export const NEEDS_REST = 3;
// NEEDS_IN_FLIGHT is how many needs reads the window has in flight at once,
// the number of needs slots bunki-core has.
export const NEEDS_IN_FLIGHT = 2;
// NEEDS_RETRY_MS is how long after a busy answer (503) a read is asked again,
// once, within its cycle.
export const NEEDS_RETRY_MS = 1000;
// NEEDS_OLD_MS is how long ago a session's last answer came, while its next
// one is slow, before the page says it may be out of date.
export const NEEDS_OLD_MS = 20_000;

// needsCycle is how long a cycle whose reads ran for readMs lasts, from its
// start.
export function needsCycle(readMs: number): number {
  return Math.min(NEEDS_CYCLE_MAX_MS, Math.max(NEEDS_CYCLE_MS, readMs * (1 + NEEDS_REST)));
}

// Clock is the poller's timers and the time they run on, so tests can run
// both by hand.
export interface Clock extends Timers {
  time(): number;
}

const pageClock: Clock = { ...realClock, time: () => performance.now() };

// Top is what the poller tracks of one top session. retried says its one
// retry after a busy answer this cycle was used; retry is that retry's
// timer while it waits. last is its last ok answer, which a failed or partial
// read falls back to, and at is when that was read.
interface Top {
  inFlight: boolean;
  queued: boolean;
  retried: boolean;
  retry: unknown;
  last?: TreeRead & { state: "ok" };
  at: number;
}

// NeedsPoller reads each top session's needs, at most NEEDS_IN_FLIGHT at a
// time, from one queue in turn: each cycle adds every top session not
// already queued or in flight to the queue's end, so with more sessions than
// a cycle can read, the ones a cycle didn't reach go first in the next, and
// every session is read within a bounded time. A session the reads haven't
// reached yet keeps its last answer, or has none; it never reads failed for
// that. A cycle lasts NEEDS_CYCLE_MS, or longer when its reads took long
// (needsCycle). A busy answer is asked again once after NEEDS_RETRY_MS within the
// cycle, and otherwise waits for the next cycle, its last answer standing.
// That, and an answer that koto is still reading, leave a session with no
// answer yet reading, and mark a last good one slow once it's NEEDS_OLD_MS old.
//
// A read that fails, or says koto is too old, keeps the session's last good
// answer, marked held, so the band keeps its place and only notes the
// failure; a session with no good answer yet reads failed (or update_koto).
// A read koto left partly unread is put together with the answer before it: a
// need it leaves out stays, marked unchecked. So is every need of an answer
// held slow. A content once read stays while a later answer says it's still
// being read or couldn't be, as after bunki-core restarted. onChange gets every answer held, by top session
// id, each time one changes.
export class NeedsPoller {
  private readonly tops = new Map<string, Top>();
  private readonly answers = new Map<string, TreeRead>();
  private queue: string[] = [];
  private running = 0;
  private cycle: unknown = undefined;
  // When this cycle began, how long reads have run in it so far, and since
  // when some have been running, if any are.
  private began = 0;
  private readMs = 0;
  private readingSince: number | undefined = undefined;
  private stopped = true;

  constructor(
    private readonly read: (id: string) => Promise<NeedsResult>,
    private readonly onChange: (answers: NeedsByTop) => void,
    private readonly onRefused: () => void = () => {},
    private readonly clock: Clock = pageClock,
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
        this.tops.set(id, { inFlight: false, queued: false, retried: false, retry: undefined, at: 0 });
        this.enqueue(id);
      }
    }
    if (changed) {
      this.emit();
    }
    this.pump();
  }

  // boundary ends one cycle and starts the next: every top session not
  // already queued or in flight joins the queue's end, so one the last cycle
  // didn't reach keeps its place ahead of the rest. Nothing reads failed
  // here: a session is judged only by a read that answered.
  private boundary(): void {
    if (this.stopped) {
      return;
    }
    for (const [id, top] of this.tops) {
      this.clock.clear(top.retry);
      top.retry = undefined;
      top.retried = false;
      this.enqueue(id);
    }
    this.began = this.clock.time();
    this.readMs = 0;
    this.readingSince = this.running > 0 ? this.began : undefined;
    this.endCycleAfter(this.running > 0 ? NEEDS_CYCLE_MAX_MS : NEEDS_CYCLE_MS);
    this.pump();
  }

  // endCycleAfter sets this cycle to end ms after it began.
  private endCycleAfter(ms: number): void {
    this.clock.clear(this.cycle);
    this.cycle = this.clock.set(() => this.boundary(), Math.max(0, this.began + ms - this.clock.time()));
  }

  // drained sets this cycle's end once no read is running or queued, since
  // how long its reads took is then known; until then the cycle runs to its
  // longest. A retry, or a session first named later in the cycle, reads
  // again and sets it again.
  private drained(): void {
    if (this.stopped || this.running > 0 || this.readingSince === undefined) {
      return;
    }
    this.readMs += this.clock.time() - this.readingSince;
    this.readingSince = undefined;
    this.endCycleAfter(needsCycle(this.readMs));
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
      if (this.readingSince === undefined) {
        this.readingSince = this.clock.time();
        this.endCycleAfter(NEEDS_CYCLE_MAX_MS);
      }
      void this.read(id)
        .catch((): NeedsResult => ({ ok: false, reason: "failed" }))
        .then((r) => {
          this.running--;
          this.answer(id, top, r);
          this.pump();
          this.drained();
        });
    }
  }

  private answer(id: string, top: Top, r: NeedsResult): void {
    top.inFlight = false;
    if (this.stopped || this.tops.get(id) !== top) {
      return;
    }
    if (!r.ok && (r.reason === "busy" || r.reason === "reading")) {
      const last = this.answers.get(id);
      // No answer yet. A cycle's first busy one is asked again and changes
      // nothing; any other leaves it reading, or slow once its last is old.
      if (r.reason === "busy" && !top.retried) {
        top.retried = true;
        top.retry = this.clock.set(() => {
          top.retry = undefined;
          this.enqueue(id);
          this.pump();
        }, NEEDS_RETRY_MS);
      } else if (last === undefined) {
        this.put(id, { state: "reading" });
      } else if (last.state === "ok" && last.held === undefined && this.clock.time() - top.at >= NEEDS_OLD_MS) {
        this.put(id, { ...last, needs: last.needs.map((n) => ({ ...n, unchecked: true })), held: "slow" });
      }
      return;
    }
    if (!r.ok && r.reason === "refused") {
      this.onRefused();
    }
    const read = treeRead(id, r);
    if (read.state === "ok") {
      top.at = this.clock.time();
      read.needs = keepContents(read.needs, top.last?.needs ?? []);
    }
    this.put(id, held(top, read));
  }

  // put holds next as id's answer, and says so when it changes anything.
  private put(id: string, next: TreeRead): void {
    if (!sameRead(this.answers.get(id), next)) {
      this.answers.set(id, next);
      this.emit();
    }
  }

  // emit hands onChange a copy, so a map it was given never changes after.
  private emit(): void {
    this.onChange(new Map(this.answers));
  }
}

// treeRead is what a read's result says of a tree: ok with its needs, a
// koto too old to read it whole, or failed for anything else, a needs
// document for another session included.
export function treeRead(id: string, r: NeedsResult): Exclude<TreeRead, { state: "reading" }> {
  if (!r.ok || r.value.task_id !== id) {
    return { state: "failed" };
  }
  switch (r.value.status) {
    case "ok":
      return Array.isArray(r.value.needs)
        ? {
            state: "ok",
            needs: r.value.needs.flatMap(need),
            ...beside(
              listOf(r.value.elsewhere).flatMap(elsewhere),
              listOf(r.value.settled).filter((id): id is string => typeof id === "string"),
            ),
            unread: r.value.unread === true,
            familyUnread: r.value.family_unread === true,
          }
        : { state: "failed" };
    case "update_koto":
      return { state: "update_koto" };
    default:
      return { state: "failed" };
  }
}

// listOf is a list the answer may lack, or hold as something else.
function listOf(v: unknown): unknown[] {
  return Array.isArray(v) ? v : [];
}

// beside is the questions that aren't the person's, each list left out when
// it's empty, as bunki-core leaves it out.
function beside(others: Elsewhere[], settled: string[]): Pick<OkRead, "elsewhere" | "settled"> {
  return { ...(others.length > 0 ? { elsewhere: others } : {}), ...(settled.length > 0 ? { settled } : {}) };
}

// elsewhere is one question for somebody else as the page holds it, or none
// when it has no identity. An addressee the page can't read is unknown.
function elsewhere(v: unknown): Elsewhere[] {
  const { identity, waiting_on } = (v ?? {}) as Partial<Elsewhere>;
  if (typeof identity !== "string") {
    return [];
  }
  const { kind, name, task_id } = (waiting_on ?? {}) as Partial<Elsewhere["waiting_on"]>;
  return [
    {
      identity,
      waiting_on: {
        kind: kind === "session" || kind === "person" ? kind : "unknown",
        ...(typeof name === "string" ? { name } : {}),
        ...(typeof task_id === "string" ? { task_id } : {}),
      },
    },
  ];
}

// held is what top's session reads as after read answered, and records an
// ok read in top. An ok read koto read whole stands as it is. A partial one is
// put together with the answer before it (merged) and says it's partial. A
// failed or update_koto read keeps the last ok answer, marked held; with none,
// it stands as it is. An answer marked familyUnread counts as whole here,
// though bunki-core forgets no content by one: a koto too old to list the
// family never answers better, so a settled need would otherwise never leave.
function held(top: Top, read: Exclude<TreeRead, { state: "reading" }>): TreeRead {
  if (read.state !== "ok") {
    return top.last === undefined ? read : { ...top.last, held: read.state };
  }
  top.last = read.unread && top.last !== undefined ? { ...read, ...merged(top.last, read) } : read;
  return top.last;
}

type OkRead = Extract<TreeRead, { state: "ok" }>;

// merged is the needs before, each as the partial read has it now, or marked
// unchecked when that read leaves it out, and then the ones it has that are
// new. What's before is the last answer, not the last whole one, so a need the
// read leaves out keeps what came since, its content above all. One the read
// itself says waits on somebody else, or is settled, isn't a need any more, and
// the questions for somebody else and the settled ones are kept the same way.
function merged(last: OkRead, now: OkRead): Pick<OkRead, "needs" | "elsewhere" | "settled"> {
  const read = new Map(now.needs.map((n) => [n.identity, n]));
  const had = new Set(last.needs.map((n) => n.identity));
  const [others, settled] = [now.elsewhere ?? [], now.settled ?? []];
  const gone = new Set([...others.map((q) => q.identity), ...settled]);
  const before = last.needs.filter((n) => !gone.has(n.identity));
  const unsaid = (identity: string) => !gone.has(identity) && !read.has(identity);
  return {
    needs: [...before.map((n) => read.get(n.identity) ?? { ...n, unchecked: true }), ...now.needs.filter((n) => !had.has(n.identity))],
    ...beside([...others, ...(last.elsewhere ?? []).filter((q) => unsaid(q.identity))], [...settled, ...(last.settled ?? []).filter(unsaid)]),
  };
}

// keepContents is needs with each content an earlier answer had read, where
// the new answer has none yet or couldn't read it.
function keepContents(needs: readonly Need[], before: readonly Need[]): Need[] {
  const had = new Map(before.map((n) => [n.identity, n.content]));
  return needs.map((n) => {
    const content = had.get(n.identity);
    return content?.status === "read" && (n.content === undefined || n.content.status === "reading" || n.content.status === "unreadable") ? { ...n, content } : n;
  });
}

// sameRead says two answers would draw alike, so an answer that changes
// nothing doesn't redraw.
function sameRead(a: TreeRead | undefined, b: TreeRead): boolean {
  return a !== undefined && JSON.stringify(a) === JSON.stringify(b);
}

const KINDS: readonly NeedKind[] =["ask", "action", "check", "review"];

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
    // A core older than notify_text gives none; the notification then
    // carries the kind word alone.
    notify_text: typeof n.notify_text === "string" ? n.notify_text : "",
    choices: Array.isArray(n.choices) ? n.choices.flatMap(choice) : [],
    age_seconds: n.age_seconds,
    raised_by: typeof raiser.task_id === "string" ? { name: raiser.name, task_id: raiser.task_id } : { name: raiser.name },
  };
  if (typeof n.full_text === "string") {
    out.full_text = n.full_text;
  }
  if (n.content !== undefined) {
    out.content = needContent(n.content);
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
  return [{ ...out, ...sending(c) }];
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
