// A stand-in for bunki-core's feed, for the tests of ui/src/feed: a store and
// readers that follow core/internal/store's reader.go, behind a fake fetch,
// with a clock the test moves. Where that file settles nothing, on the routes
// and their refusals, it follows what ui/src/feed/requests.ts expects.
import assert from "node:assert/strict";
import { CREDENTIAL_HEADER, type Fetch } from "../src/api";
import type { Clock, FeedState, FromHub, Hub, ToHub } from "../src/feed/hub";
import type { Shown, ShownWindow } from "../src/feed/requests";
import { Store, type Entry, type Key, type Line, type List, type Session, type Tail, type Talk, type TalkItem } from "../src/store";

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

// Covers is what windows show, with each workspace settled to its folder, and
// those folders by the names the windows gave.
interface Covers {
  windows: ShownWindow[];
  folders: Record<string, string>;
}

interface Reader {
  id: string;
  // windows are as they were said, and covers is what comes of them.
  windows: ShownWindow[];
  covers: Covers;
  sent: Map<Key, number>;
  // folders are the ones it was last sent.
  folders: Record<string, string>;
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
  // links are where the names of workspaces lead, and listed what niwa's last
  // list of workspaces said of that.
  private readonly links = new Map<string, string>();
  private listed: ReadonlyMap<string, string> = new Map();
  // unread are what a bunki-core that has just started has still to read for
  // the windows.
  private readonly unread = new Map<Key, Entry<Key>>();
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
    this.setInterest(reader, windows);
    return new Response(null, { status: 204 });
  };

  // leads makes a name for a workspace lead to a folder. bunki-core knows
  // nothing of it before readWorkspaces.
  leads(name: string, folder: string): void {
    this.links.set(name, folder);
  }

  // readWorkspaces has niwa list the workspaces, which bunki-core does as it
  // starts and when a page asks for them, never for a feed. A feed that's open
  // hears of it after its next beat.
  readWorkspaces(): void {
    this.listed = new Map(this.links);
  }

  // restart ends bunki-core and starts another. That one takes only its own
  // credential. It holds an empty list alone until niwa has listed the
  // workspaces and sessions, after the time given, and has conversations, steps
  // and raisers still to read once a window shows them. A conversation's record
  // has another name then.
  restart(credential: string, listing = 1_000): void {
    this.breakFeeds();
    this.credential = credential;
    this.listed = new Map();
    const before = [...this.entries].map(([key, { value }]) => [key, value] as const);
    const none: List = { sessions: [], mode: "listing", problems: [], waiting: false, stale_workspaces: [] };
    const list = (this.entries.get("list")?.value as List | undefined) ?? none;
    this.entries.clear();
    this.commit({ list: { ...list, sessions: [], waiting: true } });
    this.clock.after(listing, () => {
      this.readWorkspaces();
      const later = /^(talk|steps|raiser)\//;
      for (const [key, value] of before.filter(([key]) => later.test(key))) {
        const { record } = value as Partial<Talk>;
        this.unread.set(key, record === undefined ? value : ({ ...value, record: `${record} of ${credential}` } as Entry<Key>));
      }
      this.commit({ ...(Object.fromEntries(before.filter(([key]) => !later.test(key))) as { [K in Key]?: Entry<K> }), list });
      this.readers.forEach((reader) => this.readFor(reader));
    });
  }

  // readFor reads what's unread of what a feed's windows show, each in a commit
  // of its own.
  private readFor(reader: Reader): void {
    let wait = 0;
    for (const [key, value] of [...this.unread]) {
      if (this.covered(reader.covers, key)) {
        this.unread.delete(key);
        this.clock.after((wait += 200), () => this.commit({ [key]: value } as { [K in Key]?: Entry<K> }));
      }
    }
  }

  // setInterest is Reader.SetInterest: the next line is whole when this newly
  // covers something held.
  private setInterest(reader: Reader, windows: ShownWindow[]): void {
    const covers = this.coversOf(windows);
    reader.whole ||= [...this.entries.keys()].some((key) => this.covered(covers, key) && !this.covered(reader.covers, key));
    reader.windows = windows;
    reader.covers = covers;
    this.write(reader);
    this.readFor(reader);
  }

  private coversOf(windows: ShownWindow[]): Covers {
    const folder = (name: string): string => this.listed.get(name) ?? name;
    const named = windows.map((w) => w.workspace).filter((name) => name !== "");
    return {
      windows: windows.map((w) => ({ ...w, workspace: folder(w.workspace) })),
      folders: Object.fromEntries(named.map((name) => [name, folder(name)])),
    };
  }

  private stream(windows: ShownWindow[], signal: AbortSignal | undefined): ReadableStream<Uint8Array> {
    return new ReadableStream<Uint8Array>({
      start: (out) => {
        const covers = this.coversOf(windows);
        const reader: Reader = { id: `f${++this.feeds}`, windows, covers, sent: new Map(), folders: {}, whole: true, out, open: true };
        this.readers.push(reader);
        signal?.addEventListener("abort", () => this.end(reader, new Error("aborted")));
        this.say(reader, { kind: "hello", feed: reader.id });
        this.write(reader);
        this.readFor(reader);
        const beat = (): void => {
          if (reader.open) {
            if (!this.quiet) {
              this.say(reader, { kind: "beat" });
            }
            // As settleAgain in core/internal/api's feed.go.
            if (JSON.stringify(this.coversOf(reader.windows)) !== JSON.stringify(reader.covers)) {
              this.setInterest(reader, reader.windows);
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
      if (!this.entries.has(key) || !this.covered(reader.covers, key)) {
        line.drop.push(key);
        reader.sent.delete(key);
      }
    }
    for (const [key, held] of this.entries) {
      const last = reader.sent.get(key);
      if (last === held.seq || !this.covered(reader.covers, key)) {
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
    // As bunki-core's JSON, the line has no folders when there are none to say.
    const { folders } = reader.covers;
    const names = Object.keys(folders);
    const changed = names.length !== Object.keys(reader.folders).length || names.some((name) => folders[name] !== reader.folders[name]);
    const says = names.length > 0 && (reader.whole || changed);
    if (reader.whole || says || line.drop.length + Object.keys(line.put).length + Object.keys(line.talks).length > 0) {
      reader.whole = false;
      reader.folders = folders;
      this.say(reader, says ? { ...line, folders } : line);
    }
  }

  private covered({ windows }: Covers, key: Key): boolean {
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

// TestWindow is a window as far as the hub goes: it says what it shows, answers
// the hub's questions and keeps a store. Its messages are copied and delayed, as
// a port does.
export class TestWindow {
  readonly store = new Store();
  // states are the ones that were news to it.
  readonly states: { at: number; state: FeedState }[] = [];
  readonly lines: Line[] = [];
  // folders are those it holds: the last ones it was told, and none after a
  // whole line without any.
  folders: Line["folders"];
  // crashed loses every message to and from the window.
  crashed = false;
  private readonly tellHub: (message: ToHub) => void;

  constructor(
    hub: Hub,
    private readonly clock: Clock,
    private shown: Shown,
    private readonly credential = "cred",
  ) {
    this.tellHub = hub.join((message) => this.post(message, (copy) => this.hears(copy)));
    this.hello();
  }

  // show says that the window shows something else.
  show(shown: Shown): void {
    this.shown = shown;
    this.say({ kind: "show", shown });
  }

  // leave says goodbye, as a page that goes away does, and comeBack is the same
  // page shown again.
  leave(): void {
    this.say({ kind: "bye" });
  }

  comeBack(): void {
    this.hello();
  }

  // hears takes a message as from the hub.
  hears(message: FromHub): void {
    switch (message.kind) {
      case "ask":
        this.say({ kind: "here" });
        return;
      case "state":
        if (message.state !== this.said.at(-1)) {
          this.states.push({ at: this.clock.now(), state: message.state });
        }
        return;
      case "line":
        this.lines.push(message.line);
        assert.ok(this.store.apply(message.line), "the window was sent a line that doesn't fit what it holds");
        this.folders = message.line.folders ?? (message.line.whole === true ? undefined : this.folders);
        return;
      case "error":
    }
  }

  private hello(): void {
    this.say({ kind: "hello", credential: this.credential, shown: this.shown, keeps: this.lines.length > 0 });
  }

  private say(message: ToHub): void {
    this.post(message, this.tellHub);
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
