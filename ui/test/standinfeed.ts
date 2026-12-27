// A stand-in for bunki-core's feed, for the tests of ui/src/feed: a store and
// readers that follow core/internal/store's reader.go, behind a fake fetch,
// with a clock the test moves. Where that file settles nothing, on the routes
// and their refusals, it follows what ui/src/feed/requests.ts expects.
import { CREDENTIAL_HEADER, type Fetch } from "../src/api";
import { Client, type Connect } from "../src/feed/client";
import type { Clock, FeedState, FromHub, Hub, ToHub } from "../src/feed/hub";
import type { Shown, ShownWindow } from "../src/feed/requests";
import { Store, type Entry, type Key, type Line, type Session, type Tail, type Talk, type TalkItem } from "../src/store";

// settle lets everything that waits on a promise or a stream run.
export async function settle(): Promise<void> {
  for (let i = 0; i < 6; i++) {
    await new Promise((resolve) => setImmediate(resolve));
  }
}

export class FakeClock implements Clock {
  private time = 1_000_000;
  private timers: { at: number; run: () => void }[] = [];

  now(): number {
    return this.time;
  }

  after(ms: number, run: () => void): void {
    this.timers.push({ at: this.time + ms, run });
  }

  // pass runs every timer due in the next ms, each at its own time.
  async pass(ms: number): Promise<void> {
    const end = this.time + ms;
    await settle();
    for (;;) {
      const next = this.timers.filter((t) => t.at <= end).sort((a, b) => a.at - b.at)[0];
      if (next === undefined) {
        break;
      }
      this.timers.splice(this.timers.indexOf(next), 1);
      this.time = Math.max(this.time, next.at);
      next.run();
      await settle();
    }
    this.time = end;
  }

  // sleep moves the time on while nothing runs. A timer that was waiting has
  // as long to go as before, as after a computer's sleep.
  sleep(ms: number): void {
    this.time += ms;
    for (const timer of this.timers) {
      timer.at += ms;
    }
  }
}

interface Held {
  value: Entry<Key>;
  seq: number;
  // changed is, for a conversation, the commit that last changed each position.
  changed: number[];
}

interface Reader {
  id: string;
  windows: ShownWindow[];
  sent: Map<Key, number>;
  whole: boolean;
  out: ReadableStreamDefaultController<Uint8Array>;
  open: boolean;
}

export interface Asked {
  at: number;
  method: string;
  path: string;
  credential: string;
  windows: ShownWindow[];
}

export class StandInCore {
  credential = "cred";
  // down refuses connections, hangs leaves requests unanswered, quiet stops the
  // beats, behind keeps commits from the readers until it's cleared, and
  // withheld keeps every one back, so that a test can write its own.
  down = false;
  hangs = false;
  quiet = false;
  behind = false;
  withheld = false;
  // rereads has a conversation that is opened again go and come back after so
  // long, as in core/internal/watch, which reads it anew.
  rereads: number | undefined;
  // interestStatus answers every interest with this status when it's set.
  interestStatus: number | undefined;
  // atInterest, when set, holds each interest's answer until it settles.
  atInterest: (() => Promise<void>) | undefined;

  readonly asked: Asked[] = [];
  private readonly entries = new Map<Key, Held>();
  private readers: Reader[] = [];
  private seq = 0;
  private feeds = 0;

  constructor(private readonly clock: FakeClock) {}

  // opens are the requests for a feed, and interests those that changed one.
  get opens(): Asked[] {
    return this.asked.filter((a) => a.method === "POST");
  }

  get interests(): Asked[] {
    return this.asked.filter((a) => a.method === "PUT");
  }

  // open are the feeds now open.
  get open(): number {
    return this.readers.length;
  }

  readonly fetch: Fetch = async (path, init) => {
    const credential = new Headers(init?.headers).get(CREDENTIAL_HEADER) ?? "";
    const { windows } = JSON.parse(String(init?.body)) as { windows: ShownWindow[] };
    this.asked.push({ at: this.clock.now(), method: init?.method ?? "GET", path, credential, windows });
    if (this.down) {
      throw new TypeError("connection refused");
    }
    const signal = init?.signal ?? undefined;
    if (this.hangs) {
      return new Promise((_, reject) => signal?.addEventListener("abort", () => reject(new Error("aborted"))));
    }
    if (credential !== this.credential) {
      return Response.json({ reason: "credential-refused" }, { status: 403 });
    }
    if (init?.method === "POST" && path === "/api/feed") {
      return new Response(this.stream(windows, signal));
    }
    await this.atInterest?.();
    const reader = this.readers.find((r) => path === `/api/feed/${r.id}/interest`);
    if (reader === undefined) {
      return Response.json({}, { status: 404 });
    }
    if (this.interestStatus !== undefined) {
      return Response.json({}, { status: this.interestStatus });
    }
    for (const { open } of windows) {
      const talk = open === undefined ? undefined : this.entries.get(`talk/${open}`);
      if (this.rereads !== undefined && talk !== undefined && !this.readers.some((r) => r.windows.some((w) => w.open === open))) {
        this.entries.delete(`talk/${open}`);
        this.clock.after(this.rereads, () => this.commit({ [`talk/${open}`]: talk.value } as { [K in Key]?: Entry<K> }));
      }
    }
    // As Reader.SetInterest: whole when this newly covers something held.
    const newly = [...this.entries.keys()].some((key) => this.covered(windows, key) && !this.covered(reader.windows, key));
    reader.whole ||= newly;
    reader.windows = windows;
    this.write(reader);
    return new Response(null, { status: 204 });
  };

  private stream(windows: ShownWindow[], signal: AbortSignal | undefined): ReadableStream<Uint8Array> {
    return new ReadableStream<Uint8Array>({
      start: (out) => {
        const reader: Reader = { id: `f${++this.feeds}`, windows, sent: new Map(), whole: true, out, open: true };
        this.readers.push(reader);
        signal?.addEventListener("abort", () => this.end(reader, new Error("aborted")));
        this.say(reader, { kind: "hello", feed: reader.id });
        this.write(reader);
        const beat = (): void => {
          if (reader.open) {
            if (!this.quiet) {
              this.say(reader, { kind: "beat" });
            }
            this.clock.after(5_000, beat);
          }
        };
        this.clock.after(5_000, beat);
      },
    });
  }

  // say writes a line in two pieces, so that no reader counts on a line coming
  // in one.
  say(reader: Reader, line: Line): void {
    const bytes = new TextEncoder().encode(`${JSON.stringify(line)}\n`);
    const cut = Math.floor(bytes.length / 2);
    reader.out.enqueue(bytes.slice(0, cut));
    reader.out.enqueue(bytes.slice(cut));
  }

  // sayAll writes a line of the test's own to every feed.
  sayAll(line: Line): void {
    for (const reader of this.readers) {
      this.say(reader, line);
    }
  }

  // sayText writes text that needn't be a line to every feed.
  sayText(text: string): void {
    for (const reader of this.readers) {
      reader.out.enqueue(new TextEncoder().encode(text));
    }
  }

  // breakFeeds ends every feed as a lost connection does.
  breakFeeds(): void {
    for (const reader of [...this.readers]) {
      this.end(reader, new Error("connection lost"));
    }
  }

  private end(reader: Reader, error: Error): void {
    if (reader.open) {
      reader.open = false;
      this.readers = this.readers.filter((r) => r !== reader);
      reader.out.error(error);
    }
  }

  // commit puts entries in and takes keys out, and tells the readers.
  commit(put: { readonly [K in Key]?: Entry<K> }, drop: Key[] = []): void {
    this.seq++;
    for (const key of drop) {
      this.entries.delete(key);
    }
    for (const [key, value] of Object.entries(put) as [Key, Entry<Key>][]) {
      const held = this.entries.get(key);
      const items = (value as Partial<Talk>).items ?? [];
      const before = (held?.value as Partial<Talk> | undefined)?.items ?? [];
      const changed = items.map((item, i) => (JSON.stringify(item) === JSON.stringify(before[i]) ? (held?.changed[i] ?? this.seq) : this.seq));
      this.entries.set(key, { value, seq: this.seq, changed });
    }
    this.catchUp();
  }

  // catchUp writes to each reader what it lacks.
  catchUp(): void {
    if (!this.behind) {
      this.readers.forEach((reader) => this.write(reader));
    }
  }

  // write is Reader.take in reader.go.
  private write(reader: Reader): void {
    if (this.withheld) {
      return;
    }
    const line = { kind: "commit" as const, seq: this.seq, whole: reader.whole, put: {} as Record<string, Entry<Key>>, talks: {} as Record<string, Tail>, drop: [] as Key[] };
    if (reader.whole) {
      reader.sent.clear();
    }
    for (const key of [...reader.sent.keys()]) {
      if (!this.entries.has(key) || !this.covered(reader.windows, key)) {
        line.drop.push(key);
        reader.sent.delete(key);
      }
    }
    for (const [key, held] of this.entries) {
      const last = reader.sent.get(key);
      if (last === held.seq || !this.covered(reader.windows, key)) {
        continue;
      }
      if (key.startsWith("talk/")) {
        const { items, ...head } = held.value as Talk;
        const kept = held.changed.findIndex((n) => n > (last ?? 0));
        const keep = kept < 0 ? held.changed.length : kept;
        line.talks[key] = { head, keep, items: items.slice(keep) };
      } else {
        line.put[key] = held.value;
      }
      reader.sent.set(key, held.seq);
    }
    if (reader.whole || line.drop.length + Object.keys(line.put).length + Object.keys(line.talks).length > 0) {
      reader.whole = false;
      this.say(reader, line);
    }
  }

  private covered(windows: ShownWindow[], key: Key): boolean {
    const cut = key.indexOf("/");
    const kind = cut < 0 ? key : key.slice(0, cut);
    const rest = key.slice(cut + 1);
    const root = (id: string): string => (this.entries.get(`session/${id}`)?.value as Session | undefined)?.workspace_root ?? "";
    const shows = (ws: string): boolean => ws !== "" && windows.some((w) => w.workspace === ws);
    const opens = windows.some((w) => w.open === rest);
    switch (kind) {
      case "list":
        return windows.length > 0;
      case "session":
        return opens || shows(root(rest));
      case "talk":
      case "steps":
        return opens;
      case "needs":
        return shows(root(rest));
      case "raiser":
        return shows(root(rest.split("/")[0] ?? ""));
      default:
        return shows(rest);
    }
  }
}

// TestWindow is a window of the page as far as the feed goes: a client on the
// hub, over a link that copies and delays messages as a port does, and a store.
export class TestWindow {
  readonly store = new Store();
  readonly states: { at: number; state: FeedState }[] = [];
  readonly lines: Line[] = [];
  readonly page = new EventTarget();
  readonly client: Client;
  // crashed loses every message to and from the window.
  crashed = false;
  // hears gives the window a message as the hub would.
  hears: (message: FromHub) => void = () => {};

  constructor(hub: Hub, clock: Clock, shown: Shown, credential = "cred", link?: Connect) {
    this.client = new Client({
      link: link ?? ((receive) => {
        this.hears = receive;
        const said = hub.join((message: FromHub) => this.post(message, receive));
        return { send: (message: ToHub) => this.post(message, said), again: () => false };
      }),
      credential,
      shown,
      onLine: (line) => {
        this.lines.push(line);
        this.store.apply(line);
      },
      onState: (state) => this.states.push({ at: clock.now(), state }),
      page: this.page,
      clock,
    });
  }

  private post<T>(message: T, to: (message: T) => void): void {
    const copy = structuredClone(message);
    queueMicrotask(() => {
      if (!this.crashed) {
        to(copy);
      }
    });
  }

  // said are the states it was told, without the times.
  get said(): FeedState[] {
    return this.states.map(({ state }) => state);
  }
}

export function session(id: string, workspace: string, more: Partial<Session> = {}): Session {
  return { id, name: id, created: null, agent: "claude", workspace_root: workspace, mark: "working", can_message: true, ...more };
}

export function talk(items: TalkItem[], more: Partial<Talk> = {}): Talk {
  return { status: "ok", record: "r1", start: 0, items, ...more };
}

export function item(id: string, at: number, text = id): TalkItem {
  return { id, kind: "message", time: "2026-12-01T10:00:00Z", text, at };
}
