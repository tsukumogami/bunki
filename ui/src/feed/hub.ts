import type { Fetch } from "../api";
import type { Entry, Key, Line, List, Session, Tail, Talk } from "../store";
import { MAX_WINDOWS, openFeed, tellInterest, type Shown, type ShownWindow } from "./requests";

// The hub reads bunki-core's feed once for all windows. It keeps the latest
// value of each entry and passes each commit on to the windows that show one
// of its keys. It keeps nothing outside memory. It's a plain module: a shared
// worker (worker.ts) runs one for every window, and in a browser without shared
// workers a page runs its own (client.ts).

// ToHub is what a window says. A hello comes first, with the page's
// credential, and keeps when it already shows entries. Anything it says counts
// as an answer.
export type ToHub =
  | { kind: "hello"; credential: string; shown: Shown; keeps?: boolean }
  | { kind: "show"; shown: Shown }
  | { kind: "here" }
  | { kind: "bye" };

// FromHub is what the hub says: a line of the feed as this window is to take
// it in, how the feed is, a question whether the window is there, which it
// answers with here, or what went wrong, since nobody sees a shared worker's
// console.
export type FromHub = { kind: "line"; line: Line } | { kind: "state"; state: FeedState } | { kind: "ask" } | { kind: "error"; text: string };

// FeedState is how the feed is, as a window may say it. It's connecting until
// the first whole line, and connected through a break that's soon over.
export type FeedState = "connecting" | "connected" | "lost" | "refused";

// Clock is the time and the timer the hub needs, so tests can pass a fake.
export interface Clock {
  now(): number;
  after(ms: number, run: () => void): void;
}

export const realClock: Clock = {
  now: () => Date.now(),
  after: (ms, run) => void setTimeout(run, ms),
};

// ASK_MS is how often each window is asked whether it's there. One that
// hasn't answered by the next time is silent, and GONE_MS after its last
// answer it's dropped.
const ASK_MS = 5_000;
const GONE_MS = 30_000;

// SILENCE_MS in which nothing at all arrives means the connection is broken; a
// beat comes every 5 seconds. Part of a line counts, since a long one can take
// its time. A feed asked for has OPEN_MS to say its first word.
export const SILENCE_MS = 12_000;
const OPEN_MS = 5_000;

// RETRY_MS are the waits before each try to open a broken feed again; the last
// one repeats. They start over once a feed has stood long enough for a beat,
// so one that breaks as soon as it opens isn't asked for without pause.
const RETRY_MS = [0, 1_000, 2_000, 4_000, 5_000];

// The windows are told that the connection is lost LOST_MS after it broke, or
// LOST_SILENT_MS after the last line when that's sooner.
const LOST_MS = 10_000;
export const LOST_SILENT_MS = 15_000;

// TELL_AGAIN_MS is the wait before an interest that failed is sent again.
const TELL_AGAIN_MS = 1_000;

// SETTLE_MS is how long a window that keeps what it shows waits for entries
// that may never come. Once bunki-core has taken an interest it sends none when
// it holds nothing newly covered, and after a whole line the conversation of a
// session that was opened again has still to be read.
const SETTLE_MS = 2_000;

// The timer runs at least every TICK_MS. One that's more than JUMP_MS late, or
// a clock that went back, means that the computer slept, its clock was set, or
// the browser slows the timers of a hidden page that runs its own hub.
const TICK_MS = 1_000;
const JUMP_MS = 5_000;

// keepTime runs act whenever the next of times is due, until times gives
// nothing at all. When the timer was late or the clock went back it runs jumped
// in act's place.
export function keepTime(
  clock: Clock,
  times: () => (number | undefined)[] | undefined,
  act: (now: number) => void,
  jumped: (now: number, back: boolean) => void,
): void {
  const from = clock.now();
  const all = times();
  if (all === undefined) {
    return;
  }
  const next = all.filter((time) => time !== undefined);
  const due = Math.max(from, Math.min(from + TICK_MS, ...next));
  clock.after(due - from, () => {
    const now = clock.now();
    if (now < from || now > due + JUMP_MS) {
      jumped(now, now < from);
    } else {
      act(now);
    }
    keepTime(clock, times, act, jumped);
  });
}

// Window is one window as the hub knows it.
interface Window {
  send: (message: FromHub) => void;
  // shown is undefined before its hello and after its goodbye.
  shown: Shown | undefined;
  // answered is when it last said anything. asked is set while a question
  // hasn't been answered, silent once the next one was due.
  answered: number;
  asked: boolean;
  silent: boolean;
  // sent is the value of each entry it was last sent; undefined until it's
  // been sent a whole line.
  sent: Map<Key, Entry<Key>> | undefined;
  // folders are the ones it was last sent.
  folders: Readonly<Record<string, string>>;
  // keeps is set while it shows entries it has from another hub, from an
  // earlier feed, or from before it was dropped. A whole line would take away
  // those it lacks, so the window gets its first one when the feed has brought
  // what it shows. had are the entries this hub had sent it by then. late is set
  // when it said it shows what the feed wasn't for: that's still to be read.
  keeps: boolean;
  had: readonly Key[];
  late: boolean;
}

// Feed is one try at a feed, from the request on.
interface Feed {
  credential: string;
  controller: AbortController;
  // id comes with the hello. whole is set by the first commit.
  id: string | undefined;
  whole: boolean;
  // spoke is set by the first data that arrives, and heard is when some last
  // did, or when the feed was asked for.
  spoke: boolean;
  heard: number;
  // told is the interest it last took, undefined when one failed, since
  // bunki-core may have taken that; telling is set while one is on its way,
  // and tellAt is when one that failed may be sent again.
  told: string | undefined;
  telling: boolean;
  tellAt: number;
  // partial is set while the last line that began hasn't ended.
  partial: boolean;
  // shows are the windows whose entries it has brought, once whole is set.
  // coming are those of an interest on its way or just taken, whose entries
  // come in a whole line. At settleAt nothing more is waited for, and settled
  // is set from then until the next interest or whole line.
  shows: readonly ShownWindow[];
  coming: readonly ShownWindow[] | undefined;
  settleAt: number | undefined;
  settled: boolean;
  // listed is set once niwa's first listing has answered or failed: a bunki-core
  // that has just started has no sessions before. The windows that kept what an earlier
  // feed had sent them wait until keptUntil, whatever interests come meanwhile.
  listed: boolean;
  keptUntil: number | undefined;
}

export class Hub {
  private readonly fetchFn: Fetch;
  private readonly clock: Clock;

  // windows are those that count, the one that last chose what it shows last.
  private readonly windows = new Set<Window>();

  // entries are the latest values, kept while the feed is broken. They're
  // undefined until the first whole line. No value in it is ever changed.
  private entries: ReadonlyMap<Key, Entry<Key>> | undefined;
  private seq = 0;
  // folders give the folder of each workspace the windows show, by the name a
  // window has for it, which may be a link. The entries name the folder.
  private folders: Readonly<Record<string, string>> = {};

  private state: FeedState = "connecting";
  private feed: Feed | undefined;

  // credentials are the ones the windows handed over, the latest last, and
  // refused those bunki-core didn't take, which are never tried again. All are
  // kept, since the latest isn't always the good one: a window left from an
  // earlier bunki-core can say hello after one from this bunki-core did.
  private readonly credentials = new Set<string>();
  private readonly refused = new Set<string>();

  private tries = 0;
  // Each is a time, or undefined when there's nothing to wait for: the next
  // try, saying that the connection is lost, and the next question.
  private retryAt: number | undefined;
  private lostAt: number | undefined;
  private askAt: number | undefined;

  constructor(fetchFn: Fetch, clock: Clock = realClock) {
    this.fetchFn = fetchFn;
    this.clock = clock;
  }

  // join takes in a window, which is sent messages through send, and gives the
  // function that takes what the window says.
  join(send: (message: FromHub) => void): (message: ToHub) => void {
    const window: Window = { send, shown: undefined, answered: 0, asked: false, silent: false, sent: undefined, folders: {}, keeps: false, had: [], late: false };
    return (message) => this.said(window, message);
  }

  // failed tells every window's console what kind of error it was. The error's
  // own message can quote the line that couldn't be read, and so what a session
  // said, which goes into no log.
  failed(error: unknown): void {
    const text = error instanceof Error ? error.name : "an error without a name";
    for (const window of this.windows) {
      window.send({ kind: "error", text });
    }
  }

  private said(window: Window, message: ToHub): void {
    // One that wasn't counted was told nothing of how the feed is meanwhile.
    const joins = message.kind === "hello" || !this.windows.has(window);
    if (message.kind === "bye") {
      window.shown = undefined;
      this.windows.delete(window);
      this.tell();
      return;
    }
    if (message.kind === "hello") {
      window.sent = undefined;
      window.keeps = message.keeps === true;
      this.hand(message.credential);
    }
    if (message.kind !== "here") {
      window.shown = message.shown;
      window.late ||= !within(message.shown, this.feed?.shows ?? []);
      this.windows.delete(window);
    }
    if (window.shown === undefined) {
      return;
    }
    window.answered = this.clock.now();
    window.asked = false;
    window.silent = false;
    // One that was dropped is taken back by any word from it.
    this.windows.add(window);
    this.update(window);
    if (joins) {
      window.send({ kind: "state", state: this.state });
    }
    this.start();
    this.tell();
  }

  // hand takes a window's credential. The one in use stays until it's refused.
  // One that wasn't refused yet ends the refused state: it's about to be tried.
  private hand(credential: string): void {
    if (!this.refused.has(credential)) {
      this.credentials.delete(credential);
      this.credentials.add(credential);
      if (this.state === "refused") {
        this.become("connecting");
      }
    }
  }

  // start opens the first feed, or the next one after a refused credential,
  // and starts the timer.
  private start(): void {
    if (this.feed === undefined && this.retryAt === undefined) {
      this.open();
    }
    if (this.askAt === undefined) {
      this.askAt = this.clock.now() + ASK_MS;
      keepTime(this.clock, () => this.times(), (now) => this.act(now), (now, back) => this.slept(now, back));
    }
  }

  // open asks for a feed with the latest credential that wasn't refused.
  private open(): void {
    this.retryAt = undefined;
    const credential = [...this.credentials].at(-1);
    if (credential === undefined) {
      // Nothing is tried until a window hands over another one, so the
      // connection isn't lost: it's waiting for that.
      this.lostAt = undefined;
      this.become("refused");
      return;
    }
    const now = this.clock.now();
    // A retry keeps the time broke set. A first feed, or the first after a
    // sleep, starts its own, unless the windows were already told.
    this.lostAt ??= this.state === "lost" ? undefined : now + LOST_MS;
    const interest = this.interest();
    const feed: Feed = {
      credential,
      controller: new AbortController(),
      id: undefined,
      whole: false,
      spoke: false,
      heard: now,
      told: interest.name,
      telling: false,
      tellAt: 0,
      partial: false,
      shows: interest.windows,
      coming: undefined,
      settleAt: undefined,
      settled: false,
      listed: false,
      keptUntil: undefined,
    };
    this.feed = feed;
    void this.read(feed, interest.windows);
  }

  // read takes in a feed's lines until it ends. One that's no longer the
  // hub's feed is left alone.
  private async read(feed: Feed, windows: readonly ShownWindow[]): Promise<void> {
    const arrived = (partial: boolean): void => {
      feed.spoke = true;
      feed.partial = partial;
      feed.heard = this.clock.now();
    };
    const opened = await openFeed(this.fetchFn, feed.credential, windows, feed.controller.signal, arrived);
    if (this.feed !== feed) {
      return;
    }
    if (opened.kind === "refused") {
      this.refuse(feed);
      return;
    }
    if (opened.kind === "feed") {
      try {
        for await (const line of opened.lines) {
          if (this.feed !== feed) {
            return;
          }
          if (!this.take(feed, line)) {
            break;
          }
        }
      } catch (error) {
        // Broken in the middle, or a line that can't be read: both are a
        // break.
        if (this.feed === feed) {
          this.failed(error);
        }
      }
    }
    if (this.feed === feed) {
      this.broke();
    }
  }

  // take takes in a line. It's false when the line can't be, and then nothing
  // has changed and the feed has to be opened again.
  private take(feed: Feed, line: Line): boolean {
    if (line.kind === "hello") {
      feed.id = line.feed;
      this.tell();
    } else if (line.kind === "beat") {
      this.tries = 0;
    } else if (line.kind === "commit") {
      if (!feed.whole && line.whole !== true) {
        return false;
      }
      const next = apply(this.entries, line);
      if (next === undefined) {
        return false;
      }
      if (line.whole === true) {
        // The first one answers what the feed was opened with. A later one
        // needn't be for the interest on its way: a link that's settled to
        // another folder brings one too. It names the workspaces of all that
        // bunki-core had been told of by then.
        const { folders = {} } = line;
        if (feed.whole && feed.coming?.every(({ workspace }) => workspace === "" || Object.hasOwn(folders, workspace))) {
          this.arrive(feed);
        }
      }
      const listed = !feed.listed && (next.entries.get("list") as List | undefined)?.waiting !== true;
      if (listed) {
        feed.listed = true;
        feed.keptUntil = this.clock.now() + SETTLE_MS;
      }
      if (line.whole === true || listed) {
        // While an interest is on its way or has failed, bunki-core may not
        // know it yet, so the wait for its entries starts with its answer.
        feed.settleAt = feed.telling || feed.told === undefined ? undefined : this.clock.now() + SETTLE_MS;
        feed.settled = false;
      }
      const first = !feed.whole;
      feed.whole = true;
      this.entries = next.entries;
      this.seq = line.seq ?? 0;
      this.folders = line.folders ?? (line.whole === true ? {} : this.folders);
      this.lostAt = undefined;
      for (const window of this.windows) {
        if (line.whole === true) {
          // A bunki-core that has just started has niwa's sessions still to
          // read, and then conversations, steps and raisers. Each window keeps
          // what it shows until then.
          if (first) {
            keep(window, feed.shows);
          }
          window.sent = undefined;
        }
        this.update(window, next.tails);
      }
      this.become("connected");
      this.tell();
    }
    return true;
  }

  // arrive notes that the feed has brought the entries of the interest it was
  // last told.
  private arrive(feed: Feed): void {
    feed.shows = feed.coming ?? feed.shows;
    feed.coming = undefined;
  }

  // settle ends the wait for entries, unless a line is still coming in: that
  // may be the one waited for.
  private settle(feed: Feed, now: number): void {
    if (!feed.whole || feed.partial) {
      feed.settleAt = now + SETTLE_MS;
      return;
    }
    this.arrive(feed);
    feed.settleAt = undefined;
    feed.settled = true;
    for (const window of this.windows) {
      this.update(window);
    }
  }

  // release ends the wait of the windows that kept an earlier feed's entries,
  // unless a line is still coming in. One the feed wasn't for from its start,
  // such as a page that came back meanwhile, waits on as after any interest.
  private release(feed: Feed, now: number): void {
    if (feed.partial) {
      feed.keptUntil = now + SETTLE_MS;
      return;
    }
    feed.keptUntil = undefined;
    for (const window of this.windows) {
      if (window.had.length > 0 && !window.late) {
        window.keeps = false;
        this.update(window);
      }
    }
  }

  // brought says whether the feed has brought what a window shows, its open
  // conversation and all it had too, or has nothing more to bring: more windows
  // than bunki-core takes aren't all named. What it had of a session that's
  // gone isn't waited for.
  private brought(shown: Shown, had: readonly Key[]): boolean {
    const feed = this.feed;
    if (feed?.whole !== true || !feed.listed) {
      return false;
    }
    if (within(shown, feed.shows)) {
      const opened: Key = `session/${shown.open}`;
      const gone = had.includes(opened) && this.entries?.has(opened) !== true;
      const still: Shown = gone ? { workspace: shown.workspace } : shown;
      const waits = had.filter((key) => this.covers(still, key));
      if (still.open !== undefined) {
        waits.push(`talk/${still.open}`);
      }
      return feed.settled || waits.every((key) => this.entries?.has(key));
    }
    return feed.settled && feed.told === this.interest().name;
  }

  // update sends a window what its entries have changed by since it was last
  // sent any, whether by a commit or by what it shows. A conversation goes as
  // the feed's own tail when the window holds what that adds to.
  private update(window: Window, tails?: ReadonlyMap<Key, FedTail>): void {
    const shown = window.shown;
    if (this.entries === undefined || shown === undefined) {
      return;
    }
    const whole = window.sent === undefined;
    if (whole && window.keeps && !this.brought(shown, window.had)) {
      return;
    }
    window.keeps = false;
    window.had = [];
    const sent = window.sent ?? new Map<Key, Entry<Key>>();
    window.sent = sent;
    const drop = [...sent.keys()].filter((key) => !this.entries?.has(key) || !this.covers(shown, key));
    for (const key of drop) {
      sent.delete(key);
    }
    const put: Record<string, Entry<Key>> = {};
    const talks: Record<string, Tail> = {};
    for (const [key, value] of this.entries) {
      const had = sent.get(key);
      if (had === value || !this.covers(shown, key)) {
        continue;
      }
      sent.set(key, value);
      if (!key.startsWith("talk/")) {
        put[key] = value;
        continue;
      }
      const fed = tails?.get(key);
      const { items, ...head } = value as Talk;
      talks[key] = fed !== undefined && had !== undefined && fed.on === had ? fed.tail : { head, keep: 0, items };
    }
    // A name whose folder bunki-core hasn't said yet is left out, and follows in
    // a line of its own.
    const folder = this.folders[shown.workspace];
    const settled = folder !== undefined && (whole || folder !== window.folders[shown.workspace]);
    if (whole || settled) {
      window.folders = settled ? { [shown.workspace]: folder } : {};
    }
    if (whole || settled || drop.length + Object.keys(put).length + Object.keys(talks).length > 0) {
      const line: Line = { kind: "commit", seq: this.seq, whole, ...(settled && { folders: window.folders }), put, talks, drop };
      window.send({ kind: "line", line });
    }
  }

  // covers says whether a window shows an entry. It's the rule that
  // core/internal/store's reader.go has for a feed, for one window alone.
  private covers(shown: Shown, key: Key): boolean {
    const [kind, ...parts] = key.split("/");
    const rest = parts.join("/");
    switch (kind) {
      case "list":
        return true;
      case "session":
        return rest === shown.open || this.inWorkspace(shown, rest);
      case "talk":
      case "steps":
        return rest === shown.open;
      case "needs":
        return this.inWorkspace(shown, rest);
      case "raiser":
        return this.inWorkspace(shown, parts[0] ?? "");
      case "lineage":
        return shown.workspace !== "" && rest === this.folderOf(shown);
      default:
        return false;
    }
  }

  private inWorkspace(shown: Shown, id: string): boolean {
    const session = this.entries?.get(`session/${id}`) as Session | undefined;
    return shown.workspace !== "" && session?.workspace_root === this.folderOf(shown);
  }

  // folderOf is the folder of a window's workspace. Until bunki-core has said
  // it, it's the window's own name for it: most windows have the folder itself,
  // and get at once what's held for another window that shows it.
  private folderOf(shown: Shown): string {
    return this.folders[shown.workspace] ?? shown.workspace;
  }

  // interest is what the windows show now, and a name for it that stays the
  // same while only the seconds of silence go on: bunki-core counts on
  // from the ones it was last told. Windows that show the same
  // are named once, as the one that answered last. When there are more than
  // bunki-core takes, those that answer go first, and then the latest.
  private interest(): { windows: ShownWindow[]; name: string } {
    const now = this.clock.now();
    const named = new Map<string, { window: ShownWindow; silent: boolean }>();
    const windows = [...this.windows].reverse().sort((a, b) => silence(a, now) - silence(b, now));
    for (const window of windows) {
      const { workspace = "", open, start, record } = window.shown ?? {};
      // Always in this order, so that windows that show the same get the same
      // name whatever order their fields came in.
      const shown: Shown = {
        workspace,
        ...(open !== undefined && { open }),
        ...(start !== undefined && { start }),
        ...(record !== undefined && { record }),
      };
      const name = JSON.stringify(shown);
      if (!named.has(name) && named.size < MAX_WINDOWS) {
        const silent = silence(window, now);
        named.set(name, { window: silent > 0 ? { ...shown, silent } : shown, silent: silent > 0 });
      }
    }
    const names = [...named].map(([name, { silent }]) => `${name}${silent ? " silent" : ""}`);
    return { windows: [...named.values()].map(({ window }) => window), name: names.sort().join("\n") };
  }

  // tell sends bunki-core what the windows show when that has changed, one
  // request at a time and always the latest.
  private tell(): void {
    const feed = this.feed;
    if (feed?.id === undefined || feed.telling || this.clock.now() < feed.tellAt) {
      return;
    }
    const interest = this.interest();
    if (interest.name === feed.told) {
      return;
    }
    // The answer to an interest can come before its whole line. That line
    // would pass for the next one's, so a window that keeps what it shows has
    // the next one wait for it.
    const waits = [...this.windows].some((window) => window.sent === undefined && window.keeps);
    if (feed.coming !== undefined && feed.settleAt !== undefined && waits) {
      return;
    }
    feed.telling = true;
    // What the new interest leaves out is dropped before anyone hears of it.
    feed.shows = feed.shows.filter((window) => within(window, interest.windows));
    // One that covers nothing more brings no line.
    feed.coming = interest.windows.every((window) => within(window, feed.shows)) ? undefined : interest.windows;
    feed.settleAt = undefined;
    feed.settled = false;
    void tellInterest(this.fetchFn, feed.credential, feed.id, interest.windows, feed.controller.signal).then((told) => {
      if (this.feed !== feed) {
        return;
      }
      feed.telling = false;
      switch (told) {
        case "ended":
          this.broke();
          return;
        case "refused":
          this.refuse(feed);
          return;
        case "failed":
          feed.told = undefined;
          feed.tellAt = this.clock.now() + TELL_AGAIN_MS;
          return;
        case "taken":
        case "unusable":
          feed.told = interest.name;
          feed.settleAt = this.clock.now() + SETTLE_MS;
          this.tell();
      }
    });
  }

  // broke drops the feed and sets when it's opened again, and when the
  // windows are told if it isn't back by then.
  private broke(): void {
    const now = this.clock.now();
    if (this.feed?.whole === true) {
      this.lostAt = Math.min(now + LOST_MS, this.feed.heard + LOST_SILENT_MS);
    }
    this.end();
    this.retryAt = now + (RETRY_MS[Math.min(this.tries, RETRY_MS.length - 1)] ?? 0);
    this.tries++;
    if (this.retryAt === now) {
      this.open();
    }
  }

  // refuse gives up the feed's credential and goes on with the one handed over
  // before it, if there's one left.
  private refuse(feed: Feed): void {
    this.refused.add(feed.credential);
    this.credentials.delete(feed.credential);
    this.end();
    this.open();
  }

  private end(): void {
    const feed = this.feed;
    this.feed = undefined;
    feed?.controller.abort();
  }

  // become tells every window how the feed is, when that's new.
  private become(state: FeedState): void {
    if (state === this.state) {
      return;
    }
    this.state = state;
    for (const window of this.windows) {
      window.send({ kind: "state", state });
    }
  }

  // times are when something may be due.
  private times(): (number | undefined)[] {
    const times = [this.retryAt, this.lostAt, this.askAt, this.feed && silentAt(this.feed), this.feed?.settleAt, this.feed?.keptUntil];
    for (const window of this.windows) {
      times.push(window.answered + GONE_MS);
    }
    return times;
  }

  // act does what's due.
  private act(now: number): void {
    if (this.feed !== undefined && silentAt(this.feed) <= now) {
      this.broke();
    }
    if (this.feed?.settleAt !== undefined && this.feed.settleAt <= now) {
      this.settle(this.feed, now);
    }
    if (this.feed?.keptUntil !== undefined && this.feed.keptUntil <= now) {
      this.release(this.feed, now);
    }
    if (this.lostAt !== undefined && this.lostAt <= now) {
      this.lostAt = undefined;
      this.become("lost");
    }
    if (this.retryAt !== undefined && this.retryAt <= now) {
      this.open();
    }
    for (const window of this.windows) {
      if (window.answered + GONE_MS <= now) {
        this.windows.delete(window);
        // It's sent nothing more, so it starts over if it's taken back.
        window.sent = undefined;
        window.keeps = true;
      }
    }
    if (this.askAt !== undefined && this.askAt <= now) {
      this.askAt = now + ASK_MS;
      for (const window of this.windows) {
        window.silent = window.asked;
        window.asked = true;
        window.send({ kind: "ask" });
      }
    }
    this.tell();
  }

  // slept starts every count over: no window answered because nothing ran.
  // The feed is as good as broken and is opened again first, unless a line
  // came lately: then only the timer was late. When the clock went back every
  // time the feed holds is wrong, so it's always opened again.
  private slept(now: number, back: boolean): void {
    for (const window of this.windows) {
      window.answered = now;
      window.asked = false;
      window.silent = false;
    }
    this.askAt = now + ASK_MS;
    const heard = !back && this.feed?.whole === true && now - this.feed.heard < SILENCE_MS;
    if (this.state === "refused" || heard) {
      return;
    }
    this.end();
    this.tries = 0;
    this.lostAt = undefined;
    this.open();
  }
}

// keep has a window that was sent entries go on showing them until the feed has
// brought them again.
function keep(window: Window, shows: readonly Shown[]): void {
  window.late = window.shown === undefined || !within(window.shown, shows);
  if (window.sent !== undefined) {
    window.keeps = true;
    window.had = [...window.sent.keys()];
  }
}

// within says whether windows show all that one does, as far as bunki-core
// picks entries by it: its workspace and its open session.
function within(shown: Shown, windows: readonly Shown[]): boolean {
  const { workspace, open } = shown;
  return (workspace === "" || windows.some((w) => w.workspace === workspace)) && (open === undefined || windows.some((w) => w.open === open));
}

// silence is for how many seconds a window hasn't answered, 0 while it does.
function silence(window: Window, now: number): number {
  return window.silent ? Math.max(1, Math.round((now - window.answered) / 1000)) : 0;
}

// silentAt is when a feed that says nothing more counts as broken.
function silentAt(feed: Feed): number {
  return feed.heard + (feed.spoke ? SILENCE_MS : OPEN_MS);
}

// FedTail is a conversation's tail as the feed sent it, and the value it adds
// to.
interface FedTail {
  on: Entry<Key> | undefined;
  tail: Tail;
}

// apply gives the entries after a line, and the tails in it. It gives nothing
// when the line keeps more items of a conversation than are held.
function apply(
  held: ReadonlyMap<Key, Entry<Key>> | undefined,
  line: Line,
): { entries: ReadonlyMap<Key, Entry<Key>>; tails: ReadonlyMap<Key, FedTail> } | undefined {
  const entries = new Map(line.whole === true ? [] : held);
  const tails = new Map<Key, FedTail>();
  for (const key of line.drop ?? []) {
    entries.delete(key);
  }
  for (const [key, value] of Object.entries(line.put ?? {}) as [Key, Entry<Key>][]) {
    entries.set(key, value);
  }
  for (const [key, tail] of Object.entries(line.talks ?? {}) as [Key, Tail][]) {
    const on = entries.get(key) as Talk | undefined;
    const talk = join(on, tail);
    if (talk === undefined) {
      return undefined;
    }
    entries.set(key, talk);
    tails.set(key, { on, tail });
  }
  return { entries, tails };
}

// join puts a conversation together from what's held and a tail. It gives
// nothing when the tail keeps more items than are held.
export function join(held: Talk | undefined, tail: Tail): Talk | undefined {
  const items = held?.items ?? [];
  return tail.keep > items.length ? undefined : { ...tail.head, items: [...items.slice(0, tail.keep), ...tail.items] };
}
