// Covers how the page asks whether a stopped session is interactive:
// ModePoller, which reads the mode of each session whose wait answer has
// nothing armed on the wait reads' 5-second cycle, two at a time, newcomers
// first; getMode; and, rendered, which sessions the page asks for at all.
// modewait.test.ts covers what a mode answer makes of a stop.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act } from "react";
import { getMode, modePath, type Fetch, type ModeResult } from "../src/api";
import { App } from "../src/App";
import type { Clock } from "../src/poller";
import { STUCK_ADVICE } from "../src/rowSentences";
import type { TaskEntry, WaitDoc } from "../src/types";
import { MODE_IN_FLIGHT, ModePoller, STUCK_SENTENCE, WAIT_CYCLE_MS, WAIT_RETRY_MS, type ModesBySession } from "../src/waits";
import { elements, FakeElement, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

// FakeClock runs the poller's timers when the test moves time on.
class FakeClock implements Clock {
  now = 0;
  private timers = new Map<number, { at: number; fn: () => void }>();
  private next = 0;

  set(fn: () => void, ms: number): unknown {
    const id = ++this.next;
    this.timers.set(id, { at: this.now + ms, fn });
    return id;
  }

  clear(handle: unknown): void {
    this.timers.delete(handle as number);
  }

  async advance(ms: number): Promise<void> {
    const end = this.now + ms;
    for (;;) {
      const due = [...this.timers.entries()].filter(([, t]) => t.at <= end).sort((a, b) => a[1].at - b[1].at || a[0] - b[0])[0];
      if (due === undefined) {
        break;
      }
      this.timers.delete(due[0]);
      this.now = due[1].at;
      due[1].fn();
      await flush();
    }
    this.now = end;
    await flush();
  }
}

async function flush(): Promise<void> {
  for (let i = 0; i < 5; i++) {
    await new Promise<void>((resolve) => setImmediate(resolve));
  }
}

// FakeReads answers each read when the test says, and counts what's in flight.
class FakeReads {
  asked: string[] = [];
  inFlight = 0;
  most = 0;
  private waiting: { id: string; resolve: (r: ModeResult) => void }[] = [];

  read = (id: string): Promise<ModeResult> => {
    this.asked.push(id);
    this.inFlight++;
    this.most = Math.max(this.most, this.inFlight);
    return new Promise((resolve) => this.waiting.push({ id, resolve }));
  };

  answer(id: string, r: ModeResult): void {
    const i = this.waiting.findIndex((w) => w.id === id);
    assert.ok(i >= 0, `a read of ${id} is in flight`);
    const [w] = this.waiting.splice(i, 1);
    this.inFlight--;
    w?.resolve(r);
  }

  pending(): string[] {
    return this.waiting.map((w) => w.id);
  }
}

const NOT_INTERACTIVE: ModeResult = { ok: true, value: { status: "not_interactive" } };

test("each named session's mode is read every 5 seconds, at most 2 in flight", async () => {
  assert.equal(MODE_IN_FLIGHT, 2);
  const clock = new FakeClock();
  const reads = new FakeReads();
  let last: ModesBySession = new Map();
  const p = new ModePoller(reads.read, (a) => (last = a), undefined, clock);
  p.start();
  p.setKeys(["a", "b", "c"]);
  await flush();
  assert.deepEqual(reads.pending(), ["a", "b"], "two reads start, the third waits");
  reads.answer("a", NOT_INTERACTIVE);
  await flush();
  assert.deepEqual(reads.pending(), ["b", "c"]);
  reads.answer("b", NOT_INTERACTIVE);
  reads.answer("c", { ok: false, reason: "failed" });
  await flush();
  assert.equal(reads.most, 2);
  assert.equal(reads.asked.length, 3, "each read once in the cycle");
  assert.deepEqual(last.get("a"), { state: "read", doc: { status: "not_interactive" } });
  assert.deepEqual(last.get("c"), { state: "failed" });

  await clock.advance(WAIT_CYCLE_MS - 1);
  assert.equal(reads.asked.length, 3, "nothing more until the cycle ends");
  await clock.advance(1);
  assert.deepEqual(reads.pending(), ["a", "b"], "the next cycle reads each again");
  p.stop();
});

test("a session whose mode couldn't be read is asked again in the next cycle, and its answer then stands", async () => {
  const clock = new FakeClock();
  const reads = new FakeReads();
  let last: ModesBySession = new Map();
  const p = new ModePoller(reads.read, (a) => (last = a), undefined, clock);
  p.start();
  p.setKeys(["a"]);
  await flush();
  reads.answer("a", { ok: false, reason: "failed" });
  await flush();
  assert.deepEqual(last.get("a"), { state: "failed" });
  await clock.advance(WAIT_CYCLE_MS);
  assert.deepEqual(reads.pending(), ["a"], "asked again by itself");
  reads.answer("a", NOT_INTERACTIVE);
  await flush();
  assert.deepEqual(last.get("a"), { state: "read", doc: { status: "not_interactive" } });
  p.stop();
});

test("a failed read right after an answer keeps that answer as last, for one cycle only", async () => {
  const clock = new FakeClock();
  const reads = new FakeReads();
  let last: ReadonlyMap<string, unknown> = new Map();
  const p = new ModePoller(reads.read, (a) => (last = a), undefined, clock);
  p.start();
  p.setKeys(["a"]);
  await flush();
  reads.answer("a", NOT_INTERACTIVE);
  await flush();
  await clock.advance(WAIT_CYCLE_MS);
  reads.answer("a", { ok: false, reason: "failed" });
  await flush();
  assert.deepEqual(last.get("a"), { state: "failed", last: { state: "read", doc: { status: "not_interactive" } } });
  await clock.advance(WAIT_CYCLE_MS);
  await flush();
  await clock.advance(WAIT_CYCLE_MS);
  assert.deepEqual(last.get("a"), { state: "failed" }, "a second failure in a row carries nothing");
  p.stop();
});

test("a session newly named is asked before those already queued", async () => {
  const clock = new FakeClock();
  const reads = new FakeReads();
  const p = new ModePoller(reads.read, () => {}, undefined, clock);
  p.start();
  p.setKeys(["a", "b", "c", "d"]);
  await flush();
  assert.deepEqual(reads.pending(), ["a", "b"]);
  p.setKeys(["a", "b", "c", "d", "new1", "new2"]);
  await flush();
  reads.answer("a", NOT_INTERACTIVE);
  reads.answer("b", NOT_INTERACTIVE);
  await flush();
  assert.deepEqual(reads.pending(), ["new1", "new2"], "the newcomers go first, in their order");
  reads.answer("new1", NOT_INTERACTIVE);
  reads.answer("new2", NOT_INTERACTIVE);
  await flush();
  assert.deepEqual(reads.pending(), ["c", "d"], "then the queue goes on");
  p.stop();
});

test("a busy mode answer is asked again once after 1 second", async () => {
  const clock = new FakeClock();
  const reads = new FakeReads();
  let last: ModesBySession = new Map();
  const p = new ModePoller(reads.read, (a) => (last = a), undefined, clock);
  p.start();
  p.setKeys(["a"]);
  await flush();
  reads.answer("a", { ok: false, reason: "busy" });
  await flush();
  assert.equal(last.has("a"), false, "a busy answer isn't held");
  await clock.advance(WAIT_RETRY_MS - 1);
  assert.deepEqual(reads.pending(), []);
  await clock.advance(1);
  assert.deepEqual(reads.pending(), ["a"], "asked again once");
  reads.answer("a", { ok: false, reason: "busy" });
  await flush();
  assert.deepEqual(last.get("a"), { state: "failed" }, "a second busy answer is failed");
  await clock.advance(WAIT_RETRY_MS);
  assert.deepEqual(reads.pending(), [], "no second retry");
  p.stop();
});

test("getMode asks for the session's own path, takes a document by its status and reads a 503 as busy", async () => {
  let asked = "";
  const fetchFn: Fetch = async (input) => {
    asked = input;
    return new Response(JSON.stringify({ status: "interactive" }), { status: 200 });
  };
  assert.deepEqual(await getMode(fetchFn, "a/b"), { ok: true, value: { status: "interactive" } });
  assert.equal(asked, "/api/tasks/a%2Fb/mode");
  assert.equal(modePath("a/b"), asked);
  const answering = (body: unknown, status = 200): Fetch => async () => new Response(JSON.stringify(body), { status });
  for (const status of ["interactive", "not_interactive", "unreadable", "not_asked"]) {
    assert.deepEqual(await getMode(answering({ status }), "a"), { ok: true, value: { status } });
  }
  assert.deepEqual(await getMode(answering({ status: "yes" }), "a"), { ok: false, reason: "failed" }, "a status the core doesn't write");
  assert.deepEqual(await getMode(answering({}), "a"), { ok: false, reason: "failed" });
  assert.deepEqual(await getMode(answering("busy", 503), "a"), { ok: false, reason: "busy" });
  assert.deepEqual(await getMode(answering({}, 500), "a"), { ok: false, reason: "failed" });
});

// The page: only a session at its turn with no hold whose wait answer is ok
// with nothing armed, or whose wait is null or ended, has its mode read.
test("the page asks for the mode of an unarmed stop only, and draws its answer", async () => {
  const task = (id: string, over: Partial<TaskEntry> = {}): TaskEntry => ({ id, name: id, created: null, agent: "claude", workspace_root: "/ws", mark: "your_turn", ...over });
  const tasks = [
    task("unarmed"),
    task("ended"),
    task("nothing"),
    task("armed"),
    task("unread"),
    task("held", { mark: "waiting", wait: { kind: "permission", card: true } }),
    task("busy", { mark: "working" }),
  ];
  const wait = (over: Partial<WaitDoc>): WaitDoc => ({
    status: "ok",
    armed: false,
    reason: "none-declared",
    session: "anchor-x",
    wait: { recorded_at: "2026-12-17T09:55:00Z", activity_hook: "seen", items: [{ kind: "checks", checks: ["build"], met: false }], ended_at: null },
    needs: [],
    ...over,
  });
  const waits: Record<string, WaitDoc> = {
    unarmed: wait({}),
    ended: wait({ armed: true, wait: { recorded_at: "2026-12-17T09:55:00Z", activity_hook: "seen", items: [], ended_at: "2026-12-17T09:58:00Z" } }),
    nothing: wait({ armed: true, wait: null }),
    armed: wait({ armed: true, reason: "koto" }),
    unread: { status: "unreadable" },
    held: wait({}),
    busy: wait({}),
  };
  const calls: string[] = [];
  const fetchFn: Fetch = async (input) => {
    calls.push(input);
    const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });
    if (input === "/api/tasks") {
      return json({ schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks });
    }
    const m = /^\/api\/tasks\/([^/]+)\/(wait|mode)$/.exec(input);
    if (m?.[2] === "wait") {
      return json(waits[m[1] ?? ""]);
    }
    if (m?.[2] === "mode") {
      return json({ status: "not_interactive" });
    }
    return new Response("not found", { status: 404 });
  };
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(<App fetchFn={withNeeds(fetchFn)} />);
  });
  try {
    await act(async () => {
      for (let i = 0; i < 30; i++) {
        await new Promise<void>((resolve) => setImmediate(resolve));
      }
    });
    assert.deepEqual(
      calls.filter((c) => c.endsWith("/mode")).sort(),
      ["/api/tasks/ended/mode", "/api/tasks/nothing/mode", "/api/tasks/unarmed/mode"],
      "one mode request for each unarmed stop, and none for any other session",
    );
    const row = (name: string) => {
      const found = elements(container).filter(
        (e) => e.localName === "button" && e.childNodes.some((c) => c instanceof FakeElement && c.hasClass("task-name") && c.textContent === name),
      );
      assert.equal(found.length, 1, `one row for ${name}`);
      return found[0] as FakeElement;
    };
    const unarmed = row("unarmed");
    assert.ok(elements(unarmed).some((e) => e.hasClass("mark-stuck")), "the unarmed stop draws the Stuck mark");
    const said = unarmed.getAttribute("aria-description") ?? "";
    assert.ok(said.startsWith(STUCK_ADVICE), said);
    assert.ok(!elements(row("armed")).some((e) => e.hasClass("mark-stuck")), "an armed stop doesn't");
    // Overview is given each session's wait: each stop whose mode was asked, with
    // nothing to wake it, says so there too, and no other does.
    const stuck = elements(container).filter((e) => e.hasClass("overview-entry") && e.textContent.includes(STUCK_SENTENCE));
    assert.deepEqual(stuck.map((e) => elements(e).find((n) => n.hasClass("overview-name"))?.textContent).sort(), ["ended", "nothing", "unarmed"]);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
});
