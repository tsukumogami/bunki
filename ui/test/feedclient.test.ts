// The window's side of the feed (ui/src/feed/client.ts): the conversation it
// puts together, how it finds the hub, and that nothing the page loads uses it.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtempSync, readdirSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test, type TestContext } from "node:test";
import { openLink, workerAddress, WORKER_META } from "../src/feed/client";
import { Hub, type FromHub, type ToHub } from "../src/feed/hub";
import type { Shown } from "../src/feed/requests";
import type { Talk, TalkItem } from "../src/store";
import { FakeClock, item, session, settle, StandInCore, talk, TestWindow } from "./standinfeed";

const A = "/w/a";
const ALL = [item("i0", 0), item("i1", 10), item("i2", 20), item("i3", 30)];

function start(first: Talk): { clock: FakeClock; core: StandInCore; hub: Hub; open: (shown?: Partial<Shown>) => TestWindow } {
  const clock = new FakeClock();
  const core = new StandInCore(clock);
  core.commit({ "session/a": session("a", A), "talk/a": first });
  const hub = new Hub(core.fetch, clock);
  return { clock, core, hub, open: (shown = {}) => new TestWindow(hub, clock, { workspace: A, open: "a", ...shown }) };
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

// Process is one run of the shared worker. Once it has ended nothing it holds
// says or does anything more, and its feed is broken off. A stuck one takes and
// sends no message until it's freed.
class Process {
  private readonly hub: Hub;
  private readonly cut = new AbortController();
  private held: (() => void)[] = [];
  stuck: boolean;

  constructor(core: StandInCore, clock: FakeClock, stuck: boolean) {
    this.stuck = stuck;
    this.hub = new Hub((path, init) => {
      const signal = AbortSignal.any([this.cut.signal, ...(init?.signal ? [init.signal] : [])]);
      return this.ended ? new Promise(() => {}) : core.fetch(path, { ...init, signal });
    }, clock);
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

  join(send: (message: FromHub) => void): (message: ToHub) => void {
    const pass = (run: () => void): void => (this.stuck ? void this.held.push(() => pass(run)) : queueMicrotask(() => this.ended || run()));
    const said = this.hub.join((message) => pass(() => send(message)));
    return (message) => pass(() => said(message));
  }
}

// FakeWorker stands in for a browser's shared worker: every one of the same
// address and name is in the same process, and a new one starts when that has
// ended.
class FakeWorker {
  static made: { address: string; options: unknown }[] = [];
  static runs: Process[] = [];
  static start: () => Process;
  static last: FakeWorker;
  onerror: (() => void) | null = null;
  readonly port: { onmessage: ((event: { data: FromHub }) => void) | null; postMessage: (message: ToHub) => void };

  constructor(address: string, options: unknown) {
    FakeWorker.made.push({ address, options });
    FakeWorker.last = this;
    let run = FakeWorker.runs.at(-1);
    if (run === undefined || run.ended) {
      run = FakeWorker.start();
      FakeWorker.runs.push(run);
    }
    this.port = { onmessage: null, postMessage: run.join((data) => this.port.onmessage?.({ data })) };
  }
}

interface Browser {
  clock: FakeClock;
  core: StandInCore;
  // worker says whether the workers started from now on are stuck, and runs
  // are those started so far.
  worker: { stuck: boolean };
  runs: Process[];
  open: (shown?: Partial<Shown>) => TestWindow;
}

// browser gives the test shared workers, and windows that use them.
function browser(t: TestContext): Browser {
  const { clock, core, hub } = start(talk(ALL));
  const worker = { stuck: false };
  Object.assign(FakeWorker, { made: [], runs: [], start: () => new Process(core, clock, worker.stuck) });
  const scope = globalThis as { SharedWorker?: unknown };
  scope.SharedWorker = FakeWorker;
  t.after(() => delete scope.SharedWorker);
  const link = openLink(core.fetch, "/assets/worker-X.js", clock);
  return { clock, core, worker, runs: FakeWorker.runs, open: (shown = {}) => new TestWindow(hub, clock, { workspace: A, open: "a", ...shown }, "cred", link) };
}

test("a window goes through the shared worker, and through a hub of its own where there's none or it doesn't load", async (t) => {
  const { clock, core, hub } = start(talk(ALL));
  const alone = new TestWindow(hub, clock, { workspace: A, open: "a" }, "cred", openLink(core.fetch, "/assets/worker-X.js", clock));
  await settle();
  assert.equal(texts(alone), "i0 i1 i2 i3", "nothing without shared workers");

  const shared = browser(t);
  const none = new TestWindow(hub, shared.clock, { workspace: A, open: "a" }, "cred", openLink(shared.core.fetch, null, shared.clock));
  await settle();
  assert.equal(texts(none), "i0 i1 i2 i3", "nothing without the worker's address");
  assert.equal(FakeWorker.made.length, 0);

  const window = shared.open();
  await settle();
  assert.deepEqual(FakeWorker.made, [{ address: "/assets/worker-X.js", options: { type: "module", name: "bunki feed" } }]);
  assert.equal(texts(window), "i0 i1 i2 i3", "nothing through the worker");

  const opens = shared.core.opens.length;
  FakeWorker.last.onerror?.();
  await settle();
  assert.equal(shared.core.opens.length, opens + 1, "the window's own hub opened no feed");
  shared.core.commit({ "talk/a": talk([...ALL, item("i4", 40)]) });
  await settle();
  assert.equal(texts(window), "i0 i1 i2 i3 i4");
  assert.equal(FakeWorker.made.length, 1);
});

test("two windows whose worker died meet in a new one, with what they show and their starts, on one feed", async (t) => {
  const { clock, core, runs, open } = browser(t);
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
  assert.equal(FakeWorker.made.length, 2);
  assert.deepEqual([texts(first), texts(second)], ["i2 i3", "i0 i1 i2 i3"], "what the windows showed went");
  await clock.pass(2_000);
  assert.equal(FakeWorker.made.length, 3, "the two noticed together");
  await clock.pass(5_000);
  assert.deepEqual([texts(first), texts(second)], ["i2 i3 i4", "i0 i1 i2 i3 i4"]);
  assert.equal(got(first)?.start, 20);
  assert.deepEqual([runs.length, FakeWorker.made.length], [2, 4], "the windows aren't in one new worker");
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

test("a window runs its own hub while the worker started again says nothing, and joins the worker once it speaks", async (t) => {
  const { clock, core, worker, runs, open } = browser(t);
  const window = open({ start: 20, record: "r1" });
  await clock.pass(6_000);
  worker.stuck = true;
  runs[0]?.end();
  await clock.pass(20_000);
  assert.deepEqual([runs.length, core.open], [2, 1]);
  assert.deepEqual(window.said, ["connecting", "connected", "lost", "connected"]);
  core.commit({ "talk/a": talk([...ALL, item("i4", 40)]) });
  await clock.pass(60_000);
  assert.equal(texts(window), "i2 i3 i4");
  assert.equal(FakeWorker.made.length, 2, "it went on starting workers");

  // The worker is told what the window shows by then.
  window.client.show({ workspace: A, open: "a", start: 10, record: "r1" });
  await settle();
  runs[1]?.free();
  await clock.pass(10_000);
  assert.equal(core.open, 1, "the window's own hub kept its feed");
  assert.equal(core.interests.at(-1)?.windows[0]?.start, 10);
  assert.equal(texts(window), "i1 i2 i3 i4");
  runs[1]?.end();
  assert.equal(core.open, 0, "the window isn't in the worker");
  worker.stuck = false;
  await clock.pass(15_000);
  assert.deepEqual([runs.length, core.open, window.said.at(-1)], [3, 1, "connected"]);
});

test("a window's own hub that's waiting to try again when the worker speaks opens no feed after it", async (t) => {
  const { clock, core, worker, runs, open } = browser(t);
  const window = open();
  await clock.pass(6_000);
  worker.stuck = true;
  core.down = true;
  runs[0]?.end();
  await clock.pass(40_000);
  assert.equal(core.open, 0);
  // Half a second before its next try, which is 5 seconds after the last.
  const tried = core.opens.at(-1)?.at ?? 0;
  await clock.pass(tried + 4_500 - clock.now());
  core.down = false;
  runs[1]?.free();
  await clock.pass(60_000);
  assert.deepEqual([core.open, window.said.at(-1)], [1, "connected"]);
  runs[1]?.end();
  assert.equal(core.open, 0, "the window's own hub opened a feed");
});

test("a worker that was only stuck takes its windows back, each once", async (t) => {
  const { clock, core, runs, open } = browser(t);
  const windows = [open(), open({ start: 20, record: "r1" })];
  await clock.pass(6_000);
  const [run] = runs;
  assert.ok(run);
  run.stuck = true;
  await clock.pass(20_000);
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
  const { clock, core, runs, open } = browser(t);
  const window = open();
  for (const ms of [60_000, 3_600_000, -60_000]) {
    await clock.pass(7_300);
    clock.sleep(ms);
    await clock.pass(7_300);
  }
  assert.deepEqual([FakeWorker.made.length, runs.length, core.open], [1, 1, 1]);
  assert.ok(!window.said.includes("lost"));
  // One that died meanwhile is still noticed.
  runs[0]?.end();
  clock.sleep(60_000);
  await clock.pass(15_000);
  assert.deepEqual([runs.length, core.open, window.said.at(-1)], [2, 1, "connected"]);
});

test("a window that's away starts no worker, and one that comes back after its worker died is taken in by a new one", async (t) => {
  const { clock, core, runs, open } = browser(t);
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
  assert.equal(FakeWorker.made.length, 1);
  window.page.dispatchEvent(new Event("pagehide"));
  runs[0]?.end();
  await clock.pass(60_000);
  assert.equal(FakeWorker.made.length, 1);
  window.page.dispatchEvent(new Event("pageshow"));
  await clock.pass(15_000);
  assert.deepEqual([runs.length, core.open, window.said.at(-1)], [2, 1, "connected"]);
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

test("what went wrong in the hub is written to the window's console", async (t) => {
  const written = t.mock.method(console, "error", () => {});
  const { hub, open } = start(talk([]));
  open();
  await settle();
  hub.failed(new Error("no such thing"));
  await settle();
  assert.deepEqual(written.mock.calls.map((call) => call.arguments), [["bunki's feed: Error: no such thing"]]);
});

test("the two requests and the reading of their answers are in requests.ts alone", () => {
  for (const file of readdirSync(join(ui, "src", "feed"))) {
    if (file !== "requests.ts") {
      assert.doesNotMatch(readFileSync(join(ui, "src", "feed", file), "utf8"), /\/api\/|\.status\b|credential-refused|MAX_WINDOWS =/, file);
    }
  }
});

test("the build writes the worker under a name with its hash, which the page's HTML carries and doesn't load", (t) => {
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
  const address = workerAddress(page(html)) ?? "";
  assert.match(address, /^\/assets\/worker-[0-9A-Z]{8}\.js$/);
  assert.match(readFileSync(join(out, address), "utf8"), /onconnect/);
  assert.equal(html.split(address).length, 2, "the HTML names the worker in another place too");
  assert.equal(html.split(WORKER_META).length, 2);
  const scripts = [...html.matchAll(/<script [^>]*src="([^"]*)"/g)].map((m) => m[1] ?? "");
  assert.equal(scripts.length, 1);
  assert.match(scripts[0] ?? "", /^\/assets\/main-/);
  const main = readFileSync(join(out, scripts[0] ?? ""), "utf8");
  assert.ok(!main.includes("/api/feed") && !main.includes(WORKER_META), "the page's script holds the feed");
  assert.equal(workerAddress(page("<title>bunki</title>")), null);
});
