// Covers what a stopped session waits for: sessionWait, which turns a wait
// read into the rail's line; WaitPoller, which reads each stopped session's
// wait on its own cycle; and getWait.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { getWait, waitPath, type Fetch, type WaitResult } from "../src/api";
import type { Clock } from "../src/poller";
import type { TaskEntry, WaitDoc } from "../src/types";
import { sessionWait, WAIT_CYCLE_MS, WAIT_IN_FLIGHT, WAIT_RETRY_MS, WaitPoller, waitLines, type WaitRead, type WaitsBySession } from "../src/waits";

function task(id: string, extra: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: new Date().toISOString(), agent: "claude", workspace_root: "/ws", mark: "your_turn", ...extra };
}

// CHECKS is koto's armed checks wait, as the core passes it on.
const CHECKS: WaitDoc = {
  status: "ok",
  armed: true,
  reason: "koto",
  session: "anchor-a",
  wait: { recorded_at: "2026-12-17T20:40:00Z", activity_hook: "seen", items: [{ kind: "checks", checks: ["build", "lint"], met: "unknown" }], ended_at: null },
  needs: [],
};

function read(doc: WaitDoc): WaitRead {
  return { state: "read", doc };
}

test("a Your-turn session waiting on checks has the checks line; a Working one has none", () => {
  assert.deepEqual(sessionWait(task("a"), read(CHECKS)), { kind: "other", line: "Waiting on checks: build, lint" });
  assert.deepEqual(sessionWait(task("a", { mark: "waiting", wait: { kind: "dialog", card: false } }), read(CHECKS)), {
    kind: "other",
    line: "Waiting on checks: build, lint",
  });
  assert.deepEqual(sessionWait(task("a", { mark: "working" }), read(CHECKS)), { kind: "none" });
  assert.deepEqual(sessionWait(task("a", { mark: "not_running" }), read(CHECKS)), { kind: "none" });
});

test("no line without an ok armed wait in effect led by checks", () => {
  const t = task("a");
  assert.deepEqual(sessionWait(t, undefined), { kind: "none" }, "no answer yet");
  assert.deepEqual(sessionWait(t, { state: "failed" }), { kind: "none" });
  for (const status of ["unconfirmed", "unreadable", "update_koto", "not_stopped"] as const) {
    assert.deepEqual(sessionWait(t, read({ status })), { kind: "none" }, status);
  }
  assert.deepEqual(sessionWait(t, read({ ...CHECKS, armed: false })), { kind: "none" }, "unarmed");
  assert.deepEqual(sessionWait(t, read({ ...CHECKS, wait: null })), { kind: "none" }, "no wait");
  const wait = CHECKS.wait ?? assert.fail("CHECKS has a wait");
  assert.deepEqual(sessionWait(t, read({ ...CHECKS, wait: { ...wait, ended_at: "2026-12-17T20:41:00Z" } })), { kind: "none" }, "ended");
  assert.deepEqual(sessionWait(t, read({ ...CHECKS, wait: { ...wait, items: [{ kind: "checks", checks: ["build"], met: true }] } })), { kind: "none" }, "every item met");
  assert.deepEqual(
    sessionWait(t, read({ ...CHECKS, wait: { ...wait, items: [{ kind: "checks", checks: ["build"], met: true }, { kind: "checks", checks: ["lint"], met: false }] } })),
    { kind: "other", line: "Waiting on checks: lint" },
    "the lead is the first item not met",
  );
});

test("waitLines holds a line only for the sessions that have one", () => {
  const tasks = [task("a"), task("b", { mark: "working" }), task("c")];
  const waits: WaitsBySession = new Map([
    ["a", read(CHECKS)],
    ["b", read(CHECKS)],
  ]);
  assert.deepEqual([...waitLines(tasks, waits)], [["a", "Waiting on checks: build, lint"]]);
});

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
  private waiting: { id: string; resolve: (r: WaitResult) => void }[] = [];

  read = (id: string): Promise<WaitResult> => {
    this.asked.push(id);
    this.inFlight++;
    this.most = Math.max(this.most, this.inFlight);
    return new Promise((resolve) => this.waiting.push({ id, resolve }));
  };

  answer(id: string, r: WaitResult): void {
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

const OK: WaitResult = { ok: true, value: CHECKS };

test("each stopped session's wait is read every 5 seconds, at most 4 in flight", async () => {
  assert.equal(WAIT_CYCLE_MS, 5000);
  assert.equal(WAIT_IN_FLIGHT, 4);
  const clock = new FakeClock();
  const reads = new FakeReads();
  let last: WaitsBySession = new Map();
  const p = new WaitPoller(reads.read, (a) => (last = a), undefined, clock);
  p.start();
  p.setKeys(["a", "b", "c", "d", "e", "f"]);
  await flush();
  assert.deepEqual(reads.pending(), ["a", "b", "c", "d"], "four reads start, the rest wait");
  reads.answer("a", OK);
  await flush();
  assert.deepEqual(reads.pending(), ["b", "c", "d", "e"]);
  for (const id of ["b", "c", "d", "e"]) {
    reads.answer(id, OK);
  }
  await flush();
  reads.answer("f", OK);
  await flush();
  assert.equal(reads.most, 4);
  assert.equal(reads.asked.length, 6, "each read once in the cycle");
  assert.deepEqual(last.get("f"), { state: "read", doc: CHECKS });

  await clock.advance(WAIT_CYCLE_MS - 1);
  assert.equal(reads.asked.length, 6, "nothing more until the cycle ends");
  await clock.advance(1);
  assert.deepEqual(reads.pending(), ["a", "b", "c", "d"], "the next cycle reads each again");
  p.stop();
});

test("a busy wait answer is asked again once after 1 second", async () => {
  assert.equal(WAIT_RETRY_MS, 1000);
  const clock = new FakeClock();
  const reads = new FakeReads();
  let last: WaitsBySession = new Map();
  const p = new WaitPoller(reads.read, (a) => (last = a), undefined, clock);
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

test("getWait asks for the session's own path, takes a document by its status and reads a 503 as busy", async () => {
  let asked = "";
  const fetchFn: Fetch = async (input) => {
    asked = input;
    return new Response(JSON.stringify(CHECKS), { status: 200 });
  };
  assert.deepEqual(await getWait(fetchFn, "a/b"), { ok: true, value: CHECKS });
  assert.equal(asked, "/api/tasks/a%2Fb/wait");
  assert.equal(waitPath("a/b"), asked);
  const answering = (body: unknown, status = 200): Fetch => async () => new Response(JSON.stringify(body), { status });
  assert.deepEqual(await getWait(answering({ status: "not_stopped" }), "a"), { ok: true, value: { status: "not_stopped" } });
  assert.deepEqual(await getWait(answering({ status: "running" }), "a"), { ok: false, reason: "failed" }, "a status the core doesn't write");
  assert.deepEqual(await getWait(answering({ schema: "bunki.needs/v1" }), "a"), { ok: false, reason: "failed" });
  assert.deepEqual(await getWait(answering("busy", 503), "a"), { ok: false, reason: "busy" });
  assert.deepEqual(await getWait(answering({}, 500), "a"), { ok: false, reason: "failed" });
});
