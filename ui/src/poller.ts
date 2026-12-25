// Clock sets and clears a poller's timers, so tests can run them by hand.
export interface Clock {
  set(fn: () => void, ms: number): unknown;
  clear(handle: unknown): void;
}

export const realClock: Clock = {
  set: (fn, ms) => setTimeout(fn, ms),
  clear: (handle) => clearTimeout(handle as ReturnType<typeof setTimeout>),
};

// PollerRules are what a KeyedPoller does with its reads. R is a read's
// result and A the answer the poller holds for a key.
export interface PollerRules<R, A> {
  // cycleMs is how often each key is read.
  cycleMs: number;
  // inFlight is how many reads run at once: the number of slots bunki-core
  // has for this read.
  inFlight: number;
  // retryMs is how long after a busy answer (503) a read is asked again,
  // once, within its cycle.
  retryMs: number;
  // newcomersFirst, when set, asks a key newly named before every key
  // already queued, instead of after them.
  newcomersFirst?: boolean;
  read: (key: string) => Promise<R>;
  // thrown is the result of a read that threw.
  thrown: R;
  busy: (r: R) => boolean;
  refused: (r: R) => boolean;
  // answer is what a result says of its key.
  answer: (key: string, r: R) => A;
  // failed is the answer of a key whose cycle ended unanswered.
  failed: A;
  // keep, when set, makes the answer held from the one before it and the
  // new one, as each is set: a cycle's failed one and a read's alike.
  keep?: (prev: A | undefined, next: A) => A;
  // cycleEnd, when set, is called as each cycle ends, after its unanswered
  // keys read failed; not as the first cycle starts.
  cycleEnd?: () => void;
}

// Key is what the poller tracks of one key. due says the key was named when
// the current cycle began, so the cycle's end judges it: unanswered by then,
// it reads failed. One named mid-cycle is asked at once but first judged at
// the end of the next cycle. answered says a read answered within the cycle;
// retried that its one retry after a busy answer was used; retry is that
// retry's timer while it waits.
interface Key {
  due: boolean;
  answered: boolean;
  inFlight: boolean;
  queued: boolean;
  retried: boolean;
  retry: unknown;
}

// KeyedPoller reads each named key once a cycle, at most rules.inFlight at a
// time. A busy answer is asked again once after rules.retryMs within the
// cycle. A key keeps its last answer while its next read is in flight; one
// whose cycle ends unanswered loses it and reads failed, so an earlier
// answer never stands in for a read that didn't come. onChange gets every
// answer held, by key, each time one changes.
export class KeyedPoller<R, A> {
  private readonly keys = new Map<string, Key>();
  private readonly answers = new Map<string, A>();
  private queue: string[] = [];
  private running = 0;
  private cycle: unknown = undefined;
  private stopped = true;
  private started = false;

  constructor(
    private readonly rules: PollerRules<R, A>,
    private readonly onChange: (answers: ReadonlyMap<string, A>) => void,
    private readonly onRefused: () => void = () => {},
    private readonly clock: Clock = realClock,
  ) {}

  // start begins the cycles; the first starts now.
  start(): void {
    if (!this.stopped) {
      return;
    }
    this.stopped = false;
    this.started = false;
    this.boundary();
  }

  // stop ends the cycles, clears every timer and forgets every key and
  // answer, so a start after it reads afresh. Reads in flight finish, but
  // their answers are dropped.
  stop(): void {
    this.stopped = true;
    this.clock.clear(this.cycle);
    for (const key of this.keys.values()) {
      this.clock.clear(key.retry);
    }
    this.keys.clear();
    this.answers.clear();
    this.queue = [];
  }

  // setKeys names the keys to read. One no longer named loses its answer; a
  // new one is asked at once, within the current cycle.
  setKeys(ids: readonly string[]): void {
    const wanted = new Set(ids);
    let changed = false;
    for (const [id, key] of this.keys) {
      if (!wanted.has(id)) {
        this.clock.clear(key.retry);
        this.keys.delete(id);
      }
    }
    for (const id of [...this.answers.keys()]) {
      if (!wanted.has(id)) {
        this.answers.delete(id);
        changed = true;
      }
    }
    this.queue = this.queue.filter((id) => wanted.has(id));
    const newcomers = [...wanted].filter((id) => !this.keys.has(id));
    for (const id of newcomers) {
      this.keys.set(id, { due: false, answered: false, inFlight: false, queued: false, retried: false, retry: undefined });
    }
    // Ahead of the queue, newcomers are put in reverse so they keep their
    // order; the keys keep it either way, for the cycles after.
    const first = this.rules.newcomersFirst === true;
    for (const id of first ? [...newcomers].reverse() : newcomers) {
      this.enqueue(id, first);
    }
    if (changed) {
      this.emit();
    }
    this.pump();
  }

  // now asks every key again within the current cycle, which goes on. One whose
  // read is in flight isn't asked twice: bunki-core moves the count again when
  // a change came in the middle of a read.
  now(): void {
    for (const id of this.keys.keys()) {
      this.enqueue(id);
    }
    this.pump();
  }

  // boundary ends one cycle and starts the next: every key asked at the last
  // cycle's start and not answered since reads failed, and every key is
  // asked again unless its read is still in flight, in which case that
  // read's answer counts for the new cycle.
  private boundary(): void {
    if (this.stopped) {
      return;
    }
    let changed = false;
    for (const [id, key] of this.keys) {
      if (key.due && !key.answered) {
        this.set(id, this.rules.failed);
        changed = true;
      }
      this.clock.clear(key.retry);
      key.retry = undefined;
      key.retried = false;
      key.due = true;
      key.answered = false;
      if (!key.inFlight) {
        this.enqueue(id);
      }
    }
    if (changed) {
      this.emit();
    }
    if (this.started) {
      this.rules.cycleEnd?.();
    }
    this.started = true;
    this.cycle = this.clock.set(() => this.boundary(), this.rules.cycleMs);
    this.pump();
  }

  // enqueue queues a key's read, at the queue's end or, with first, ahead
  // of every key already queued.
  private enqueue(id: string, first = false): void {
    const key = this.keys.get(id);
    if (key !== undefined && !key.queued && !key.inFlight) {
      key.queued = true;
      if (first) {
        this.queue.unshift(id);
      } else {
        this.queue.push(id);
      }
    }
  }

  // pump starts queued reads while fewer than rules.inFlight run. Reads of
  // keys no longer named still count until they end.
  private pump(): void {
    while (!this.stopped && this.running < this.rules.inFlight) {
      const id = this.queue.shift();
      if (id === undefined) {
        return;
      }
      const key = this.keys.get(id);
      if (key === undefined) {
        continue;
      }
      key.queued = false;
      key.inFlight = true;
      this.running++;
      void this.rules
        .read(id)
        .catch((): R => this.rules.thrown)
        .then((r) => {
          this.running--;
          this.answer(id, key, r);
          this.pump();
        });
    }
  }

  private answer(id: string, key: Key, r: R): void {
    key.inFlight = false;
    if (this.stopped || this.keys.get(id) !== key) {
      return;
    }
    if (this.rules.busy(r) && !key.retried) {
      key.retried = true;
      key.retry = this.clock.set(() => {
        key.retry = undefined;
        this.enqueue(id);
        this.pump();
      }, this.rules.retryMs);
      return;
    }
    if (this.rules.refused(r)) {
      this.onRefused();
    }
    key.answered = true;
    this.set(id, this.rules.answer(id, r));
    this.emit();
  }

  // set holds a key's new answer, through rules.keep when it's set.
  private set(id: string, next: A): void {
    const keep = this.rules.keep;
    this.answers.set(id, keep === undefined ? next : keep(this.answers.get(id), next));
  }

  // emit hands onChange a copy, so a map it was given never changes after.
  private emit(): void {
    this.onChange(new Map(this.answers));
  }
}
