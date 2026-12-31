// The window's side of the feed (ui/src/feed/client.ts): the conversation it
// puts together, how it finds the hub, and that nothing the page loads uses it.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtempSync, readdirSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test, type TestContext } from "node:test";
import { setFlagsFromString } from "node:v8";
import { runInNewContext } from "node:vm";
import { Client, NAMES, openLink, workerAddress, WORKER_META, type Connect } from "../src/feed/client";
import { Hub, type Clock, type FeedState, type FromHub, type ToHub } from "../src/feed/hub";
import type { Shown } from "../src/feed/requests";
import { Store, type Line, type Talk, type TalkItem } from "../src/store";
import { FakeClock, item, session, settle, StandInCore, talk } from "./standinfeed";

const A = "/w/a";
const ALL = [item("i0", 0), item("i1", 10), item("i2", 20), item("i3", 30)];

// overPort links a window to a hub with messages that are copied and delayed,
// as over a port.
const overPort = (hub: Hub): Connect => (receive) => {
  const post = <T>(message: T, to: (message: T) => void): void => {
    const copy = structuredClone(message);
    queueMicrotask(() => to(copy));
  };
  const said = hub.join((message) => post(message, receive));
  return { send: (message) => post(message, said), again: () => false };
};

// TestWindow is a window of the page as far as the feed goes: a client and a
// store.
class TestWindow {
  readonly store = new Store();
  readonly states: { at: number; state: FeedState }[] = [];
  readonly lines: Line[] = [];
  readonly page = new EventTarget();
  readonly client: Client;

  constructor(link: Connect, clock: Clock, shown: Shown, credential = "cred") {
    this.client = new Client({
      link,
      credential,
      shown,
      onLine: (line) => {
        this.lines.push(line);
        assert.ok(this.store.apply(line), "the store was given a line that doesn't fit what it holds");
      },
      onState: (state) => this.states.push({ at: clock.now(), state }),
      page: this.page,
      clock,
    });
  }

  // said are the states it was told, without the times.
  get said(): FeedState[] {
    return this.states.map(({ state }) => state);
  }
}

function start(first: Talk): { clock: FakeClock; core: StandInCore; hub: Hub; open: (shown?: Partial<Shown>) => TestWindow } {
  const clock = new FakeClock();
  const core = new StandInCore(clock);
  core.commit({ "session/a": session("a", A), "talk/a": first });
  const hub = new Hub(core.fetch, clock);
  return { clock, core, hub, open: (shown = {}) => new TestWindow(overPort(hub), clock, { workspace: A, open: "a", ...shown }) };
}

const got = (window: TestWindow): Talk | undefined => window.store.get("talk/a");
const texts = (window: TestWindow): string => (got(window)?.items ?? []).map((i) => i.text).join(" ");

// Each row is a conversation's next value; after each, what the window put
// together has to equal it.
const CHANGES: { name: string; to: Talk }[] = [
  { name: "gains an item", to: talk([item("i0", 0), item("i1", 10), item("i2", 20)]) },
  { name: "gains two more", to: talk([...ALL, item("i4", 40)]) },
  { name: "changes in the middle", to: talk([item("i0", 0), item("i1", 10, "other"), item("i2", 20), item("i3", 30), item("i4", 40)]) },
  { name: "changes at its end alone", to: talk([item("i0", 0), item("i1", 10, "other"), item("i2", 20), item("i3", 30), item("i4", 40, "longer")]) },
  { name: "loses its end", to: talk([item("i0", 0), item("i1", 10, "other")]) },
  { name: "changes in its head alone", to: talk([item("i0", 0), item("i1", 10, "other")], { unlisted: true, sent: [] }) },
  { name: "is emptied", to: talk([]) },
  { name: "gains a line of bunki's own", to: talk([item("i0", 0), { id: "own", kind: "permission", tool: "Bash", outcome: "allowed" } as TalkItem, item("i1", 10)]) },
  { name: "is of another record", to: talk([item("n0", 0), item("n1", 5)], { record: "r2" }) },
  { name: "can't be read", to: { status: "unreadable", error: "no such file", items: [] } },
  { name: "can be read again", to: talk([item("n0", 0), item("n1", 5), item("n2", 9)], { record: "r2" }) },
];

test("the conversation put together from tails is the whole one after every change", async () => {
  const { core, open } = start(talk([item("i0", 0), item("i1", 10)]));
  const window = open();
  await settle();
  assert.deepEqual(got(window), talk([item("i0", 0), item("i1", 10)]));
  for (const { name, to } of CHANGES) {
    core.commit({ "talk/a": to });
    await settle();
    assert.deepEqual(got(window), to, `after it ${name}`);
  }
  assert.equal(core.opens.length, 1, "a change took a new feed");
  assert.deepEqual(window.lines.filter((l) => Object.keys(l.talks ?? {}).length > 0), [], "the store was handed a tail");
});

test("a reader that fell behind, a break and a new whole line all end in the same conversation", async () => {
  const { clock, core, open } = start(talk([item("i0", 0)]));
  const window = open();
  await settle();
  core.behind = true;
  for (const { to } of CHANGES.slice(0, 4)) {
    core.commit({ "talk/a": to });
  }
  await settle();
  assert.equal(texts(window), "i0");
  core.behind = false;
  core.catchUp();
  await settle();
  assert.deepEqual(got(window), CHANGES[3]?.to);

  core.down = true;
  core.breakFeeds();
  await settle();
  core.commit({ "talk/a": talk([item("i0", 0), item("i9", 90)]) });
  core.down = false;
  await clock.pass(5_000);
  assert.equal(texts(window), "i0 i9");
  core.commit({ "talk/a": talk([item("i0", 0), item("i9", 90), item("i10", 100)]) });
  await settle();
  assert.equal(texts(window), "i0 i9 i10");
});

test("a conversation that goes and is made again is taken from its first item", async () => {
  const { core, open } = start(talk(ALL));
  const window = open();
  await settle();
  core.commit({}, ["talk/a"]);
  await settle();
  assert.equal(got(window), undefined);
  core.commit({ "talk/a": talk([item("i0", 0), item("i1", 10)]) });
  await settle();
  assert.equal(texts(window), "i0 i1");
});

test("another window's earlier start adds nothing to what a window shows", async () => {
  const late = talk(ALL.slice(2), { start: 20, earlier: true });
  const { core, open } = start(late);
  const window = open();
  await settle();
  assert.deepEqual(got(window), late);

  // The second window asks for the record from 0, and bunki-core reads it from
  // there for both.
  const second = open({ start: 0, record: "r1" });
  await settle();
  assert.deepEqual(core.interests.at(-1)?.windows.map((w) => [w.start, w.record]).sort(), [[0, "r1"], [20, "r1"]]);
  core.commit({ "talk/a": talk(ALL, { asked: 0 }) });
  await settle();
  assert.equal(texts(second), "i0 i1 i2 i3");
  assert.equal(texts(window), "i2 i3");
  assert.deepEqual([got(window)?.start, got(window)?.earlier], [20, true]);

  // What's new reaches both.
  core.commit({ "talk/a": talk([...ALL, item("i4", 40)], { asked: 0 }) });
  await settle();
  assert.deepEqual([texts(second), texts(window)], ["i0 i1 i2 i3 i4", "i2 i3 i4"]);

  // The first asks for as much, and has it at once from what's held.
  core.hangs = true;
  window.client.show({ workspace: A, open: "a", start: 10, record: "r1" });
  assert.equal(texts(window), "i1 i2 i3 i4");
});

test("lines of bunki's own stay with the items they stand among when a window's part is cut", async () => {
  const own = { id: "own", kind: "permission", tool: "Bash", outcome: "allowed" } as TalkItem;
  const { open } = start(talk([item("i0", 0), own, item("i1", 10), own, item("i2", 20)]));
  const window = open({ start: 10, record: "r1" });
  await settle();
  assert.deepEqual(got(window)?.items.map((i) => i.id), ["i1", "own", "i2"]);
  const last = open({ start: 25, record: "r1" });
  await settle();
  assert.deepEqual(got(last)?.items, []);
});

test("a start in another record gives way to the conversation as it is", async () => {
  const { core, open } = start(talk(ALL.slice(1), { record: "r2", start: 10 }));
  const window = open({ start: 0, record: "r1" });
  await settle();
  assert.equal(texts(window), "i1 i2 i3");
  // The window names the new place from then on.
  assert.deepEqual(core.interests.at(-1)?.windows, [{ workspace: A, open: "a", start: 10, record: "r2" }]);
});

test("a start bunki-core couldn't use gives way too, and one it hasn't read yet leaves what's shown", async () => {
  const { core, open } = start(talk(ALL.slice(1), { start: 10 }));
  const window = open();
  await settle();
  window.client.show({ workspace: A, open: "a", start: 5, record: "r1" });
  await settle();
  assert.equal(texts(window), "i1 i2 i3");
  // Read again from a later place, before the start was asked for: what the
  // window has stays.
  core.commit({ "talk/a": talk(ALL.slice(2), { start: 20 }) });
  await settle();
  assert.equal(texts(window), "i1 i2 i3");
  // Read with the start asked for, which couldn't be used.
  core.commit({ "talk/a": talk(ALL.slice(2), { start: 20, asked: 5 }) });
  await settle();
  assert.equal(texts(window), "i2 i3");
  assert.equal(core.interests.at(-1)?.windows[0]?.start, 20);
});

test("a conversation that can't be read for a while comes back from the window's own start", async () => {
  const { core, open } = start(talk(ALL.slice(1), { start: 10, earlier: true }));
  const window = open();
  await settle();
  core.commit({ "talk/a": { status: "unreadable", error: "denied", items: [] } });
  await settle();
  assert.equal(got(window)?.status, "unreadable");
  core.commit({ "talk/a": talk(ALL) });
  await settle();
  assert.equal(texts(window), "i1 i2 i3");
});

test("a window that opens another session and comes back starts afresh", async () => {
  const { core, open } = start(talk(ALL));
  core.commit({ "session/b": session("b", A), "talk/b": talk([item("b0", 0)]) });
  const window = open({ start: 20, record: "r1" });
  await settle();
  assert.equal(texts(window), "i2 i3");
  window.client.show({ workspace: A, open: "b" });
  await settle();
  assert.equal(got(window), undefined);
  assert.equal(window.store.get("talk/b")?.items.length, 1);
  window.client.show({ workspace: A, open: "a" });
  await settle();
  assert.equal(texts(window), "i0 i1 i2 i3");
});

// Process is one run of a shared worker. Once it has ended nothing it holds
// says or does anything more, and its feed is broken off. A stuck one takes and
// sends no message and runs no timer until it's freed, and keeps its feed.
class Process {
  private readonly hub: Hub;
  private readonly cut = new AbortController();
  private held: (() => void)[] = [];
  stuck: boolean;

  constructor(readonly name: string, core: StandInCore, clock: FakeClock, stuck: boolean) {
    this.stuck = stuck;
    this.hub = new Hub(
      (path, init) => {
        const signal = AbortSignal.any([this.cut.signal, ...(init?.signal ? [init.signal] : [])]);
        return this.ended ? new Promise(() => {}) : core.fetch(path, { ...init, signal });
      },
      { now: () => clock.now(), after: (ms, run) => clock.after(ms, () => this.run(run)) },
    );
  }

  get ended(): boolean {
    return this.cut.signal.aborted;
  }

  end(): void {
    this.cut.abort();
  }

  free(): void {
    this.stuck = false;
    this.held.splice(0).forEach((run) => run());
  }

  private run(what: () => void): void {
    if (this.stuck) {
      this.held.push(() => this.run(what));
    } else if (!this.ended) {
      what();
    }
  }

  join(send: (message: FromHub) => void): (message: ToHub) => void {
    const pass = (what: () => void): void => queueMicrotask(() => this.run(what));
    const said = this.hub.join((message) => pass(() => send(message)));
    return (message) => pass(() => said(message));
  }
}

interface Made {
  at: number;
  address: string;
  options: { type: string; name: string };
}

interface Browser {
  clock: FakeClock;
  core: StandInCore;
  // stuck and unloadable say what becomes of a worker started from now on:
  // whether it hangs from the start, and whether its script doesn't load.
  worker: { stuck: boolean; unloadable: boolean };
  // made are the workers the windows asked for, and runs those started.
  made: Made[];
  runs: Process[];
  open: (shown?: Partial<Shown>, credential?: string) => TestWindow;
}

// browser gives the test shared workers, and windows that use them. Every
// worker of one address and name is in the same process, and a new one starts
// when that has ended.
function browser(t: TestContext): Browser {
  const { clock, core } = start(talk(ALL));
  const worker ={ stuck: false, unloadable: false };
  const made: Made[] = [];
  const runs: Process[] = [];
  class FakeWorker {
    onerror: (() => void) | null = null;
    readonly port: { onmessage: ((event: { data: FromHub }) => void) | null; postMessage: (message: ToHub) => void };

    constructor(address: string, options: Made["options"]) {
      made.push({ at: clock.now(), address, options });
      let run = runs.find((r) => r.name === options.name && !r.ended);
      if (run === undefined && worker.unloadable) {
        this.port = { onmessage: null, postMessage: () => {} };
        queueMicrotask(() => this.onerror?.());
        return;
      }
      if (run === undefined) {
        run = new Process(options.name, core, clock, worker.stuck);
        runs.push(run);
      }
      this.port = { onmessage: null, postMessage: run.join((data) => this.port.onmessage?.({ data })) };
    }
  }
  const scope = globalThis as { SharedWorker?: unknown };
  scope.SharedWorker = FakeWorker;
  t.after(() => delete scope.SharedWorker);
  const link = openLink(core.fetch, "/assets/worker-X.js", clock);
  const open: Browser["open"] = (shown = {}, credential) => new TestWindow(link, clock, { workspace: A, open: "a", ...shown }, credential);
  return { clock, core, worker, made, runs, open };
}

// grown is the conversation with one item more than ALL for each of the texts.
const grown = (...more: string[]): Talk => talk([...ALL, ...more.map((text, i) => item(text, 40 + 10 * i))]);

test("a window goes through the shared worker, and through a hub of its own only where there are none", async (t) => {
  const { clock, core } = start(talk(ALL));
  const alone = new TestWindow(openLink(core.fetch, "/assets/worker-X.js", clock), clock, { workspace: A, open: "a" });
  await clock.pass(60_000);
  assert.equal(texts(alone), "i0 i1 i2 i3", "nothing without shared workers");
  assert.deepEqual([core.opens.length, alone.said], [1, ["connecting", "connected"]]);

  const { made, open } = browser(t);
  const window = open();
  await settle();
  assert.deepEqual(made.map(({ address, options }) => ({ address, options })), [{ address: "/assets/worker-X.js", options: { type: "module", name: "bunki feed" } }]);
  assert.equal(texts(window), "i0 i1 i2 i3", "nothing through the worker");
});

test("two windows whose worker died meet in a new one, with what they show and their starts, on one feed", async (t) => {
  const { clock, core, made, runs, open } = browser(t);
  const first = open({ start: 20, record: "r1" });
  const second = open({ workspace: "/w/b" });
  await clock.pass(8_000);
  // The second is told something the first isn't, so it notices later.
  core.commit({ "session/b": session("b", "/w/b") });
  await settle();
  runs[0]?.end();
  core.commit({ "talk/a": talk([...ALL, item("i4", 40)]) });
  assert.equal(core.open, 0);
  await clock.pass(8_000);
  assert.equal(made.length, 2);
  assert.deepEqual([texts(first), texts(second)], ["i2 i3", "i0 i1 i2 i3"], "what the windows showed went");
  await clock.pass(2_000);
  assert.equal(made.length, 3, "the two noticed together");
  await clock.pass(5_000);
  assert.deepEqual([texts(first), texts(second)], ["i2 i3 i4", "i0 i1 i2 i3 i4"]);
  assert.equal(got(first)?.start, 20);
  assert.deepEqual([runs.length, made.length], [2, 4], "the windows aren't in one new worker");
  assert.equal(core.open, 1);
  // They were back before the loss was worth saying.
  assert.deepEqual([first.said, second.said], [["connecting", "connected"], ["connecting", "connected"]]);

  // The new worker is watched as the first was.
  runs[1]?.end();
  await clock.pass(15_000);
  assert.deepEqual([runs.length, core.open], [3, 1]);
});

test("a window whose worker died says lost within 15 seconds when bunki-core is gone too, and connected once it's back", async (t) => {
  const { clock, core, runs, open } = browser(t);
  const window = open();
  await clock.pass(6_000);
  const died = clock.now();
  core.down = true;
  runs[0]?.end();
  await clock.pass(40_000);
  assert.deepEqual(window.said, ["connecting", "connected", "lost"]);
  const lost = (window.states.at(-1)?.at ?? 0) - died;
  assert.ok(lost > 10_000 && lost <= 15_000, `lost after ${lost} ms`);
  assert.equal(texts(window), "i0 i1 i2 i3");
  core.down = false;
  await clock.pass(5_000);
  assert.equal(window.said.at(-1), "connected");
});

test("a window that knows its workspace by a link is told the folder, by a new worker too", async (t) => {
  const { clock, core, runs, open } = browser(t);
  core.leads("/link", A);
  core.readWorkspaces();
  const window = open({ workspace: "/link" });
  await clock.pass(6_000);
  assert.deepEqual(window.lines.map((l) => [l.whole, l.folders]), [[true, { "/link": A }]]);
  runs[0]?.end();
  await clock.pass(15_000);
  assert.equal(runs.length, 2);
  assert.deepEqual(window.lines.map((l) => [l.whole, l.folders]), [[true, { "/link": A }], [true, { "/link": A }]]);
  assert.equal(texts(window), "i0 i1 i2 i3");
});

const SEVEN = Array.from({ length: 7 });

test("seven windows whose worker hangs are in the second one within 20 seconds, and so is a window opened then", async (t) => {
  const { clock, core, made, runs, open } = browser(t);
  const windows = SEVEN.map(() => open());
  await clock.pass(6_000);
  assert.ok(runs[0]);
  runs[0].stuck = true;
  core.commit({ "talk/a": grown("i4") });
  await clock.pass(19_000);
  assert.deepEqual(runs.map((run) => run.name), [NAMES[0], NAMES[1]]);
  assert.deepEqual(windows.map(texts), windows.map(() => "i0 i1 i2 i3 i4"));
  assert.deepEqual(windows.map((w) => w.said.at(-1)), windows.map(() => "connected"));
  assert.equal(core.open, 2, "the hung worker's feed and the second one's");
  // Each window tried the first name again before the second.
  assert.deepEqual(made.slice(-14).map((m) => m.options.name), [...windows.map(() => NAMES[0]), ...windows.map(() => NAMES[1])]);

  const late = open();
  await clock.pass(6_000);
  assert.deepEqual([texts(late), late.said, runs.length, core.open], ["i0 i1 i2 i3 i4", ["connected"], 2, 2]);

  // The first goes on: none of the windows takes what it held for them, or
  // what comes after.
  const lines = windows.map((w) => w.lines.length);
  runs[0].free();
  await clock.pass(10_000);
  assert.deepEqual(windows.map((w) => w.lines.length), lines, "a window took a line from the worker it left");
  core.commit({ "talk/a": grown("i4", "i5") });
  await clock.pass(60_000);
  assert.deepEqual(windows.map((w) => w.lines.length), lines.map((n) => n + 1), "a window is in two workers");
  assert.deepEqual([runs.length, core.open], [2, 2]);
});

test("seven windows whose new worker doesn't load go on to the second name together", async (t) => {
  const { clock, core, worker, runs, open } = browser(t);
  const windows = SEVEN.map(() => open());
  await clock.pass(6_000);
  worker.unloadable = true;
  runs[0]?.end();
  await clock.pass(13_000);
  worker.unloadable = false;
  core.commit({ "talk/a": grown("i4") });
  await clock.pass(6_000);
  assert.deepEqual(runs.map((run) => run.name), [NAMES[0], NAMES[1]]);
  assert.deepEqual(windows.map((w) => [texts(w), w.said.at(-1)]), windows.map(() => ["i0 i1 i2 i3 i4", "connected"]));
  assert.equal(core.open, 1);
});

test("with all three names silent the windows say lost and go on looking, on at most three feeds, until one answers", async (t) => {
  const { clock, core, made, runs, open } = browser(t);
  const windows = SEVEN.map(() => open());
  // Each worker hangs once the windows are in it, so each keeps a feed.
  for (const [i, name] of NAMES.entries()) {
    await clock.pass(i === 0 ? 6_000 : 30_000);
    const run = runs[i];
    assert.ok(run?.name === name);
    assert.deepEqual(windows.map((w) => w.said.at(-1)), windows.map(() => "connected"), `not in ${name}`);
    run.stuck = true;
    assert.equal(core.open, i + 1);
  }
  const hung = clock.now();
  await clock.pass(60_000);
  assert.deepEqual(windows.map((w) => w.said.at(-1)), windows.map(() => "lost"));
  const lost = (windows[0]?.states.at(-1)?.at ?? 0) - hung;
  assert.ok(lost > 5_000 && lost <= 15_000, `lost ${lost} ms after the last one hung`);
  assert.deepEqual(windows.map(texts), windows.map(() => "i0 i1 i2 i3"), "what the windows showed went");
  assert.deepEqual([runs.length, core.open], [3, 3]);
  // In order, from the first again after the third.
  const names = made.filter((_, i) => i % windows.length === 0).slice(-6).map((m) => m.options.name);
  const from = NAMES.findIndex((name) => name === names[0]);
  assert.deepEqual(names, names.map((_, i) => NAMES[(from + i) % 3]));

  core.commit({ "talk/a": grown("i4") });
  runs[1]?.free();
  await clock.pass(20_000);
  assert.deepEqual(windows.map((w) => [texts(w), w.said.at(-1)]), windows.map(() => ["i0 i1 i2 i3 i4", "connected"]));
  assert.deepEqual([runs.length, core.open], [3, 3]);
});

test("a worker that answers after 6 seconds has lost the window to the next name", async (t) => {
  const { clock, core, worker, runs, open } = browser(t);
  worker.stuck = true;
  const window = open();
  await clock.pass(4_900);
  worker.stuck = false;
  await clock.pass(1_100);
  assert.deepEqual([runs.length, window.said], [2, ["connecting", "connected"]]);
  // The slow worker's feed will be the second one opened.
  const told = (): unknown[] => core.interests.filter((asked) => asked.path === "/api/feed/f2/interest").map((asked) => asked.windows);
  runs[0]?.free();
  await clock.pass(1_000);
  // The first opened its feed for the hello it had waiting, and then took the
  // goodbye behind it.
  assert.equal(core.open, 2);
  assert.deepEqual(told(), [[]]);
  const lines = window.lines.length;
  core.commit({ "talk/a": grown("i4") });
  await clock.pass(20_000);
  assert.deepEqual([texts(window), window.lines.length], ["i0 i1 i2 i3 i4", lines + 1]);
  assert.deepEqual(told(), [[]]);
});

test("while no load of the worker works, a window starts one in 5 seconds at most, and runs no hub of its own", async (t) => {
  const { clock, core, worker, made, runs, open } = browser(t);
  worker.unloadable = true;
  const window = open();
  await clock.pass(40_000);
  assert.deepEqual([runs.length, core.opens.length, window.said], [0, 0, ["lost"]]);
  assert.equal(window.states[0] && window.states[0].at - (made[0]?.at ?? 0), 15_000);
  assert.equal(made.length, 9);
  made.slice(1).forEach((m, i) => assert.ok(m.at - (made[i]?.at ?? 0) >= 5_000, `two within ${m.at - (made[i]?.at ?? 0)} ms`));
  worker.unloadable = false;
  await clock.pass(5_000);
  assert.deepEqual([runs.length, core.open, window.said], [1, 1, ["lost", "connected"]]);
});

test("a worker that was only stuck takes its windows back, each once", async (t) => {
  const { clock, core, runs, open } = browser(t);
  const windows = [open(), open({ start: 20, record: "r1" })];
  await clock.pass(6_000);
  const [run] = runs;
  assert.ok(run);
  run.stuck = true;
  // They ask it again after 12 seconds, and it speaks before they give it up.
  await clock.pass(14_000);
  run.free();
  // Before the hub would drop a window that no longer answers.
  for (const window of windows) {
    window.client.show({ workspace: A, open: "a", start: 10, record: "r1" });
  }
  await clock.pass(5_000);
  assert.deepEqual([runs.length, core.open], [1, 1]);
  assert.deepEqual(core.interests.at(-1)?.windows, [{ workspace: A, open: "a", start: 10, record: "r1" }]);
  assert.deepEqual(windows.map(texts), ["i1 i2 i3", "i1 i2 i3"]);
});

test("windows on two workspaces that change workers keep what they show until the feed has brought it", async (t) => {
  const { clock, core, runs, open } = browser(t);
  core.commit({ "session/b": session("b", "/w/b"), "talk/b": talk([item("j0", 0)]) });
  const first = open();
  const second = open({ workspace: "/w/b", open: "b" });
  await clock.pass(6_000);
  const shows = (): unknown[] => [first.store.get("session/a")?.id, texts(first), second.store.get("session/b")?.id, second.store.get("talk/b")?.items.length];
  const before = shows();
  assert.deepEqual(before, ["a", "i0 i1 i2 i3", "b", 1]);
  const lines = [first.lines.length, second.lines.length];

  // The new worker's feed is opened for one of them, and bunki-core takes the
  // interest that names the other only later.
  let take = (): void => {};
  core.atInterest = () => new Promise((resolve) => (take = resolve));
  runs[0]?.end();
  await clock.pass(14_000);
  assert.equal(core.open, 1);
  assert.deepEqual(shows(), before, "a window lost what it showed");
  core.atInterest = undefined;
  take();
  await clock.pass(2_000);
  assert.deepEqual(shows(), before);
  const wholes = [first, second].map((window, i) => window.lines.slice(lines[i]).filter((line) => line.whole === true).length);
  assert.ok(wholes.every((n) => n > 0), `whole lines after the change: ${wholes.join(" ")}`);
  assert.deepEqual([first.said, second.said], [["connecting", "connected"], ["connecting", "connected"]]);
});

test("a window that comes back to a worker every window had left keeps what it shows until the feed is back", async (t) => {
  const { clock, core, runs, open } = browser(t);
  const window = open();
  await clock.pass(6_000);
  const [first] = runs;
  assert.ok(first);
  first.stuck = true;
  await clock.pass(25_000);
  assert.equal(runs.length, 2);
  // It hears the goodbye, and its feed is told that nothing is shown.
  first.free();
  await clock.pass(6_000);
  assert.deepEqual(core.interests.at(-1)?.windows, []);
  const lines = window.lines.length;
  const shows = texts(window);
  assert.notEqual(shows, "");
  core.rereads = 1_500;

  runs[1]?.end();
  core.down = true;
  await clock.pass(14_000);
  assert.equal(runs.length, 2, "it didn't come back to the first");
  assert.equal(window.lines.length, lines, "it was given a line with no feed to have it from");
  assert.equal(texts(window), shows);

  core.down = false;
  for (let second = 0; second < 12; second++) {
    await clock.pass(1_000);
    assert.equal(texts(window), shows, `after ${second + 1} seconds`);
  }
  assert.equal(window.lines[lines]?.whole, true);
  assert.equal(texts(window), shows);
  assert.equal(window.said.at(-1), "connected");
  assert.equal(core.open, 1);
});

test("a window that sleeps while it changes hubs has its time to say lost start over", async (t) => {
  const { clock, core, runs, open } = browser(t);
  const window = open();
  await clock.pass(6_000);
  core.down = true;
  runs[0]?.end();
  await clock.pass(12_500);
  clock.sleep(3_600_000);
  await clock.pass(5_000);
  assert.ok(!window.said.includes("lost"), "lost right after the sleep");
  await clock.pass(12_000);
  assert.equal(window.said.at(-1), "lost");
});

test("a window whose timers slept, or whose clock was set, keeps its worker", async (t) => {
  const { clock, core, made, runs, open } = browser(t);
  const window = open();
  for (const ms of [60_000, 3_600_000, -60_000]) {
    await clock.pass(7_300);
    clock.sleep(ms);
    await clock.pass(7_300);
  }
  assert.deepEqual([made.length, runs.length, core.open], [1, 1, 1]);
  assert.ok(!window.said.includes("lost"));
  // One that died meanwhile is still noticed.
  runs[0]?.end();
  clock.sleep(60_000);
  await clock.pass(15_000);
  assert.deepEqual([runs.length, core.open, window.said.at(-1)], [2, 1, "connected"]);
});

test("a window that's away starts no worker, and one that comes back after its worker died is taken in by a new one", async (t) => {
  const { clock, core, made, runs, open } = browser(t);
  const window = open();
  await clock.pass(6_000);
  // One whose worker lives is taken back by that, though it takes a while.
  window.page.dispatchEvent(new Event("pagehide"));
  await clock.pass(60_000);
  assert.ok(runs[0]);
  runs[0].stuck = true;
  window.page.dispatchEvent(new Event("pageshow"));
  await clock.pass(3_000);
  runs[0].free();
  await clock.pass(6_000);
  assert.equal(made.length, 1);
  window.page.dispatchEvent(new Event("pagehide"));
  runs[0]?.end();
  await clock.pass(60_000);
  assert.equal(made.length, 1);
  window.page.dispatchEvent(new Event("pageshow"));
  await clock.pass(15_000);
  assert.deepEqual([runs.length, core.open, window.said.at(-1)], [2, 1, "connected"]);
});

// The page is drawn anew for a new credential, in the same browser window.
test("a page drawn anew for a new credential has a client of its own, and the closed one is never heard of again", async (t) => {
  const { clock, core, made, runs, open } = browser(t);
  const old = open({ workspace: "/w/b" });
  await clock.pass(6_000);
  core.restart("new");
  await clock.pass(3_000);
  assert.equal(old.said.at(-1), "refused");
  assert.equal(texts(old), "i0 i1 i2 i3");

  const told = [old.lines.length, old.states.length];
  // What's on its way to it when it's closed is dropped too.
  const next = open({}, "new");
  await Promise.resolve();
  old.client.close();
  await clock.pass(6_000);
  assert.deepEqual([next.said.at(-1), texts(next)], ["connected", "i0 i1 i2 i3"]);
  assert.equal(got(next)?.record, "r1 of new");
  assert.deepEqual(core.asked.at(-1)?.windows.map((w) => w.workspace), [A], "the closed one still counts as a window");

  // Nothing brings it back: not its page, not what it's told to show, and not
  // the end of its worker.
  for (const event of ["pagehide", "pageshow"]) {
    old.page.dispatchEvent(new Event(event));
  }
  await clock.pass(2_000);
  assert.deepEqual(core.asked.at(-1)?.windows.map((w) => w.workspace), [A], "its page brought it back");
  old.client.show({ workspace: "/w/c" });
  await clock.pass(6_000);
  assert.deepEqual(core.asked.at(-1)?.windows.map((w) => w.workspace), [A], "a word on what it shows brought it back");
  const before = made.length;
  runs[0]?.end();
  await clock.pass(40_000);
  assert.deepEqual([made.length - before, runs.length, core.open], [1, 2, 1]);
  assert.deepEqual([old.lines.length, old.states.length], told);
});

test("the timer of a client that was closed ends", async (t) => {
  const clock = new FakeClock();
  const window = new TestWindow(() => ({ send: () => {}, again: () => false }), clock, { workspace: A });
  const after = t.mock.method(clock, "after");
  await clock.pass(3_000);
  assert.equal(after.mock.callCount(), 3);
  window.client.close();
  await clock.pass(10_000);
  assert.equal(after.mock.callCount(), 3);
});

test("a client that was closed lets go of the conversations it held, though its page and its port still hold it", async () => {
  setFlagsFromString("--expose-gc");
  const collect = runInNewContext("gc") as () => void;
  const page = new EventTarget();
  let receive: ((message: FromHub) => void) | undefined;
  const link: Connect = (to) => {
    receive = to;
    return { send: () => {}, again: () => false };
  };
  const client = new Client({ link, credential: "cred", shown: { workspace: A, open: "a" }, onLine: () => {}, onState: () => {}, page, clock: new FakeClock() });
  const give = (): WeakRef<TalkItem> => {
    const { items, ...head } = talk([item("i0", 0)]);
    receive?.({ kind: "line", line: { kind: "commit", seq: 1, whole: true, talks: { "talk/a": { head, keep: 0, items } } } });
    return new WeakRef(items[0] as TalkItem);
  };
  const held = give();
  // What a WeakRef gave stays until the running job ends.
  const kept = async (): Promise<boolean> => {
    await new Promise((resolve) => setImmediate(resolve));
    collect();
    return held.deref() !== undefined;
  };
  assert.equal(await kept(), true, "the client doesn't hold what it was given");
  client.close();
  assert.equal(await kept(), false, "the closed client still holds it");
  // Both are still in use here, as a page and a port would have them.
  page.dispatchEvent(new Event("pageshow"));
  receive?.({ kind: "ask" });
});

test("a page that's gone isn't counted again for what it shows meanwhile, and says it as it comes back", async (t) => {
  const { clock, core, open } = browser(t);
  open();
  const gone = open({ workspace: "/w/b" });
  await clock.pass(6_000);
  gone.page.dispatchEvent(new Event("pagehide"));
  gone.client.show({ workspace: "/w/c" });
  await clock.pass(2_000);
  const named = (): string[] | undefined => core.asked.at(-1)?.windows.map((w) => w.workspace).sort();
  assert.deepEqual(named(), [A]);
  gone.page.dispatchEvent(new Event("pageshow"));
  await clock.pass(2_000);
  assert.deepEqual(named(), [A, "/w/c"]);
});

const ui = process.cwd();

test("nothing outside src/feed imports it, so the page is as it was", () => {
  const files = readdirSync(join(ui, "src"), { recursive: true, encoding: "utf8" });
  const others = files.filter((f) => /\.tsx?$/.test(f) && !f.startsWith("feed"));
  assert.ok(others.length > 10);
  for (const file of others) {
    assert.doesNotMatch(readFileSync(join(ui, "src", file), "utf8"), /["'](?:\.\.?\/)+feed\//, `${file} imports the feed`);
  }
});

test("the kind of what went wrong in the hub is written to the window's console, and none of its words", async (t) => {
  const written = t.mock.method(console, "error", () => {});
  const { hub, open } = start(talk([]));
  open();
  await settle();
  hub.failed(new TypeError("said in confidence"));
  await settle();
  assert.deepEqual(written.mock.calls.map((call) => call.arguments), [["bunki's feed: TypeError"]]);
});

test("the two requests and the reading of their answers are in requests.ts alone", () => {
  for (const file of readdirSync(join(ui, "src", "feed"))) {
    if (file !== "requests.ts") {
      assert.doesNotMatch(readFileSync(join(ui, "src", "feed", file), "utf8"), /\/api\/|\.status\b|credential-refused|MAX_WINDOWS =/, file);
    }
  }
});

// runWorker runs the built worker's script and gives what it listens with. The
// script sees nothing of a browser but what's given here.
function runWorker(script: string, core: StandInCore): { connect: (port: object) => void; hears: Map<string, (event: object) => void> } {
  const hears = new Map<string, (event: object) => void>();
  const scope: { onconnect?: (event: object) => void } & Record<string, unknown> = {
    fetch: core.fetch,
    addEventListener: (type: string, listener: (event: object) => void) => hears.set(type, listener),
    Error, Object, AbortController, AbortSignal, Headers, TextDecoder, setTimeout: () => 0,
  };
  runInNewContext(script, scope);
  return { connect: (port) => scope.onconnect?.({ ports: [port] }), hears };
}

test("the build writes the worker under a name with its hash, which the page's HTML carries and doesn't load, and it runs", async (t) => {
  const out = mkdtempSync(join(tmpdir(), "bunki-worker-"));
  t.after(() => rmSync(out, { recursive: true, force: true }));
  execFileSync(process.execPath, [join(ui, "scripts", "build.mjs"), out], { cwd: ui, stdio: "pipe" });
  const html = readFileSync(join(out, "index.html"), "utf8");
  // A page that holds the one element the client looks for.
  const page = (text: string): Document => {
    const querySelector = (selector: string): { getAttribute: (name: string) => string | null } | null => {
      const name = /^meta\[name="([^"]+)"\]$/.exec(selector)?.[1];
      const tag = text.match(/<meta [^>]*>/g)?.find((meta) => meta.includes(`name="${name}"`));
      return tag === undefined ? null : { getAttribute: (attribute) => new RegExp(` ${attribute}="([^"]*)"`).exec(tag)?.[1] ?? null };
    };
    return { querySelector } as unknown as Document;
  };
  const address = workerAddress(page(html));
  assert.match(address, /^\/assets\/worker-[0-9A-Z]{8}\.js$/);
  // Two windows connect to it and share one feed. What goes wrong in it reaches
  // both without a word of the error's own.
  const { core } = start(talk(ALL));
  const { connect, hears } = runWorker(readFileSync(join(out, address), "utf8"), core);
  const heard: FromHub[][] = [[], []];
  for (const got of heard) {
    const port: { postMessage: (message: FromHub) => void; onmessage?: (event: { data: ToHub }) => void } = { postMessage: (message) => got.push(structuredClone(message)) };
    connect(port);
    port.onmessage?.({ data: { kind: "hello", credential: "cred", shown: { workspace: A, open: "a" } } });
  }
  await settle();
  assert.deepEqual(heard.map((got) => got.filter((m) => m.kind === "line").map((m) => m.line.talks?.["talk/a"]?.items.length)), [[4], [4]]);
  assert.equal(core.opens.length, 1);
  hears.get("error")?.({ message: "said in confidence", error: new RangeError("said in confidence") });
  hears.get("unhandledrejection")?.({ reason: new TypeError("said in confidence") });
  for (const got of heard) {
    assert.deepEqual(got.filter((m) => m.kind === "error"), [{ kind: "error", text: "RangeError" }, { kind: "error", text: "TypeError" }]);
  }
  assert.equal(html.split(address).length, 2, "the HTML names the worker in another place too");
  assert.equal(html.split(WORKER_META).length, 2);
  const scripts = [...html.matchAll(/<script [^>]*src="([^"]*)"/g)].map((m) => m[1] ?? "");
  assert.equal(scripts.length, 1);
  assert.match(scripts[0] ?? "", /^\/assets\/main-/);
  const main = readFileSync(join(out, scripts[0] ?? ""), "utf8");
  assert.ok(!main.includes("/api/feed") && !main.includes(WORKER_META), "the page's script holds the feed");
  assert.throws(() => workerAddress(page("<title>bunki</title>")), /doesn't name the feed's worker/);
});
