// Covers what waits on the person: needsBand, which turns the arranged rail,
// the marks, dialog_needs and each top session's needs read into trees with
// items, the Turn ended list, the one count and the read state; NeedsPoller,
// which reads each top session's needs on its own cycle; and getNeeds.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { getNeeds, needsPath, type Fetch, type NeedsResult } from "../src/api";
import { arrange, needsBand, needsTops, railOrder, type LineageByRoot, type NeedsBand, type NeedsByTop, type RootLineage, type TreeNode, type TreeRead } from "../src/lineage";
import { NEEDS_CYCLE_MAX_MS, NEEDS_CYCLE_MS, NEEDS_IN_FLIGHT, NEEDS_OLD_MS, NEEDS_RETRY_MS, NeedsPoller, treeRead, type Clock } from "../src/needsPoll";
import type { Need, Needs, TaskEntry } from "../src/types";

const WS = "/ws";
const OTHER = "/other";

function ago(minutes: number): string {
  return new Date(Date.now() - minutes * 60_000).toISOString();
}

function task(id: string, extra: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: ago(10), agent: "claude", workspace_root: WS, mark: "working", ...extra };
}

function waiting(id: string, extra: Partial<TaskEntry> = {}): TaskEntry {
  return task(id, { mark: "waiting", wait: { kind: "dialog", card: false }, ...extra });
}

function question(id: string, tags: string[], extra: Partial<TaskEntry> = {}): TaskEntry {
  return task(id, { mark: "waiting", wait: { kind: "question", card: false }, dialog_needs: tags, ...extra });
}

function need(identity: string, age: number, raisedBy?: string): Need {
  return {
    identity,
    need_kind: "ask",
    text: `question ${identity}`,
    shortened: false,
    notify_text: `question ${identity}`,
    choices: [],
    age_seconds: age,
    raised_by: raisedBy === undefined ? { name: "someone" } : { name: `anchor-${raisedBy}`, task_id: raisedBy },
  };
}

type Link = [child: string, parent: string];

function lineage(links: Link[], roots: string[] = [WS]): LineageByRoot {
  return new Map<string, RootLineage>(roots.map((r) => [r, { state: "ok", links: r === WS ? links.map(([id, parent]) => ({ id, parent })) : [] }]));
}

function ok(...needs: Need[]): TreeRead {
  return { state: "ok", needs, unread: false, familyUnread: false };
}

function band(tasks: TaskEntry[], links: Link[], needs: NeedsByTop, roots?: string[]): NeedsBand {
  return needsBand(arrange(tasks, lineage(links, roots), undefined), needs);
}

// shape draws a band as plain data: each tree's top and its items, a wait by
// its session, a need by its identity and any wait merged into it.
function shape(b: NeedsBand): string[][] {
  return b.trees.map((t) => [
    t.top.task.id + (t.failed ? " failed" : "") + (t.updateKoto ? " update_koto" : "") + (t.unread ? " unread" : ""),
    ...t.items.map((i) => (i.kind === "wait" ? `wait ${i.entry.task.id}` : `need ${i.need.identity}${i.wait === undefined ? "" : ` + ${i.wait.task.id}`}`)),
  ]);
}

test("a Waiting session is one item under its tree, and a need is one item", () => {
  const tasks = [task("top"), waiting("child")];
  const b = band(tasks, [["child", "top"]], new Map([["top", ok(need("n1", 30))]]));
  assert.deepEqual(shape(b), [["top", "wait child", "need n1"]]);
  assert.equal(b.count, 2);
  assert.equal(b.state, "read");
});

test("harness waits come first in the rail's order, then needs oldest first", () => {
  const tasks = [task("top", { created: ago(30) }), waiting("old", { created: ago(20) }), waiting("new", { created: ago(5) })];
  const b = band(tasks, [["old", "top"], ["new", "top"]], new Map([["top", ok(need("young", 10), need("aged", 500), need("mid", 60))]]));
  assert.deepEqual(shape(b), [["top", "wait new", "wait old", "need aged", "need mid", "need young"]]);
  assert.equal(b.count, 5);
});

test("trees with items come newest first, and a tree with no item and a read that answered is absent", () => {
  const tasks = [waiting("older", { created: ago(50) }), task("quiet", { created: ago(1) }), task("newer", { created: ago(2) })];
  const needs = new Map([
    ["older", ok()],
    ["quiet", ok()],
    ["newer", ok(need("n", 5))],
  ]);
  const b = band(tasks, [], needs);
  assert.deepEqual(shape(b), [["newer", "need n"], ["older", "wait older"]]);
  assert.deepEqual(b.turnEnded, []);
  assert.equal(b.count, 2);
});

test("a question wait tagged with an open need of its tree that it raised merges into the need and counts once", () => {
  const tasks = [task("top"), question("asker", ["n1"])];
  const b = band(tasks, [["asker", "top"]], new Map([["top", ok(need("n1", 40, "asker"))]]));
  assert.deepEqual(shape(b), [["top", "need n1 + asker"]]);
  assert.equal(b.count, 1);
});

test("a tag naming another session's need, another tree's need or no open need leaves the wait its own item", () => {
  // Another session's need in the same tree.
  let b = band([task("top"), question("asker", ["n1"]), task("raiser")], [["asker", "top"], ["raiser", "top"]], new Map([["top", ok(need("n1", 40, "raiser"))]]));
  assert.deepEqual(shape(b), [["top", "wait asker", "need n1"]]);
  assert.equal(b.count, 2);

  // Another tree's need, raised by the asking session itself as koto tells it.
  b = band(
    [task("top", { created: ago(5) }), question("asker", ["n1"]), task("other", { created: ago(20) })],
    [["asker", "top"]],
    new Map([
      ["top", ok()],
      ["other", ok(need("n1", 40, "asker"))],
    ]),
  );
  assert.deepEqual(shape(b), [["top", "wait asker"], ["other", "need n1"]]);
  assert.equal(b.count, 2);

  // No open need.
  b = band([task("top"), question("asker", ["gone-need"])], [["asker", "top"]], new Map([["top", ok(need("n1", 40, "asker"))]]));
  assert.deepEqual(shape(b), [["top", "wait asker", "need n1"]]);
  assert.equal(b.count, 2);

  // A wait that isn't a question doesn't merge, whatever it carries.
  b = band([task("top"), waiting("asker", { dialog_needs: ["n1"] })], [["asker", "top"]], new Map([["top", ok(need("n1", 40, "asker"))]]));
  assert.deepEqual(shape(b), [["top", "wait asker", "need n1"]]);
});

test("one koto identity in two trees' answers counts once, under the tree that holds its raiser", () => {
  // The older tree holds the raiser, so the need goes there though the
  // newer tree comes first.
  const tasks = [task("newer", { created: ago(1) }), task("older", { created: ago(9) }), task("raiser", { created: ago(8) })];
  const shared = need("shared", 30, "raiser");
  const b = band(
    tasks,
    [["raiser", "older"]],
    new Map([
      ["newer", ok(shared, need("own", 10))],
      ["older", ok(shared)],
    ]),
  );
  assert.deepEqual(shape(b), [["newer", "need own"], ["older", "need shared"]]);
  assert.equal(b.count, 2);

  // A raiser neither tree holds leaves the need under the newest tree.
  const away = need("away", 30, "elsewhere");
  const c = band(
    tasks,
    [["raiser", "older"]],
    new Map([
      ["newer", ok(away)],
      ["older", ok(away)],
    ]),
  );
  assert.deepEqual(shape(c), [["newer", "need away"]]);
  assert.equal(c.count, 1);
});

test("counted and empty say whether the count shows and whether nothing waits", () => {
  const tasks = [task("a")];
  const reading = needsBand(arrange(tasks, lineage([]), undefined), new Map());
  assert.deepEqual([reading.state, reading.counted, reading.empty], ["reading", false, false], "nothing is said while reading");
  const nothing = band(tasks, [], new Map([["a", ok()]]));
  assert.deepEqual([nothing.counted, nothing.empty], [false, true]);
  const one = band(tasks, [], new Map([["a", ok(need("n", 3))]]));
  assert.deepEqual([one.counted, one.empty], [true, false]);
  const failed = band(tasks, [], new Map<string, TreeRead>([["a", { state: "failed" }]]));
  assert.deepEqual([failed.count, failed.counted, failed.empty], [0, false, false], "a failed read is neither a count of 0 nor nothing waiting");
});

test("the state says the first that holds of a failed read, a first read still going and an old answer", () => {
  const tasks = [task("a"), task("b"), task("c", { created: ago(1) }), task("d", { created: ago(2) })];
  const old: TreeRead = { state: "ok", needs: [need("n", 3)], unread: false, familyUnread: false, held: "slow" };
  const reads = new Map<string, TreeRead>([["a", { state: "failed" }], ["b", { state: "reading" }], ["c", old], ["d", ok(need("m", 1))]]);
  for (const [state, without] of [["some_unreadable", "a"], ["some_reading", "b"], ["some_old", "c"], ["read", ""]] as const) {
    const b = band(tasks.filter((x) => reads.has(x.id)), [], reads);
    assert.equal(b.state, state);
    assert.equal(b.counted, true, "one tree's trouble never hides the others' needs");
    assert.deepEqual(shape(b), without === "" ? [["d", "need m"]] : [["c", "need n"], ["d", "need m"]], "a slow read isn't a failed one");
    reads.delete(without);
  }
  // With nothing found, a slow read is never a 0 nor nothing waiting.
  for (const read of [{ state: "reading" }, { ...old, needs: [] }] as TreeRead[]) {
    const b = band([task("a")], [], new Map([["a", read]]));
    assert.deepEqual([b.counted, b.empty], [false, false]);
  }
});

test("one koto identity in two trees' answers with no listed raiser counts once, under the tree that comes first", () => {
  const tasks = [task("first", { created: ago(1) }), task("second", { created: ago(9) })];
  const b = band(
    tasks,
    [],
    new Map([
      ["first", ok(need("shared", 30))],
      ["second", ok(need("shared", 30), need("own", 10))],
    ]),
  );
  assert.deepEqual(shape(b), [["first", "need shared"], ["second", "need own"]]);
  assert.equal(b.count, 2);
});

test("a top session at its turn with no item is under Turn ended, a failed read too; with an item it is a tree, never both", () => {
  const turn = (id: string, created: string) => task(id, { mark: "your_turn", created });
  const tasks = [turn("idle", ago(1)), turn("asked", ago(2)), turn("broken", ago(3)), task("parent", { created: ago(4) }), task("below", { mark: "your_turn", created: ago(5) })];
  const b = band(
    tasks,
    [["below", "parent"]],
    new Map<string, TreeRead>([
      ["idle", ok()],
      ["asked", ok(need("n", 1))],
      ["broken", { state: "failed" }],
      ["parent", ok()],
    ]),
  );
  assert.deepEqual(shape(b), [["asked", "need n"]], "a failed read never puts a tree in the band");
  assert.deepEqual(
    b.turnEnded.map((p) => p.task.id),
    ["idle", "broken"],
    "a session at its turn below a listed session is in neither",
  );
  assert.equal(b.count, 1);
  assert.equal(b.state, "some_unreadable");
});

test("the state is reading until every root's lineage has answered and every top session has had a needs answer", () => {
  const tasks = [task("a"), task("b", { workspace_root: OTHER })];
  const pending = new Map<string, RootLineage>([
    [WS, { state: "ok", links: [] }],
    [OTHER, { state: "pending" }],
  ]);
  const unsettled = arrange(tasks, pending, undefined);
  assert.equal(needsBand(unsettled, new Map([["a", ok()], ["b", ok()]])).state, "reading");
  assert.deepEqual(needsTops(unsettled), [], "no needs read before the rail is settled");

  const settled = arrange(tasks, lineage([], [WS, OTHER]), undefined);
  assert.deepEqual(needsTops(settled), ["a", "b"]);
  assert.equal(needsBand(settled, new Map([["a", ok()]])).state, "reading", "b has had no needs answer");
  assert.equal(needsBand(settled, new Map([["a", ok()], ["b", ok()]])).state, "read");
});

test("a failed, update_koto or unread tree keeps its harness waits and makes the count's ending show", () => {
  const tasks = [task("top"), waiting("child")];
  const links: Link[] = [["child", "top"]];
  for (const [read, label] of [
    [{ state: "failed" }, "top failed"],
    [{ state: "update_koto" }, "top failed update_koto"],
  ] as const) {
    const b = band(tasks, links, new Map<string, TreeRead>([["top", read]]));
    assert.deepEqual(shape(b), [[label, "wait child"]]);
    assert.equal(b.count, 1);
    assert.equal(b.state, "some_unreadable");
  }
  const unread = band(tasks, links, new Map<string, TreeRead>([["top", { state: "ok", needs: [need("n", 1)], unread: true, familyUnread: false }]]));
  assert.deepEqual(shape(unread), [["top unread", "wait child", "need n"]]);
  assert.equal(unread.state, "some_unreadable");

  // An unread or failed tree with nothing open isn't in the band; only the
  // heading says something is incomplete.
  for (const read of [{ state: "ok", needs: [], unread: true, familyUnread: false }, { state: "failed" }, { state: "update_koto" }] as TreeRead[]) {
    const empty = band([task("top")], [], new Map<string, TreeRead>([["top", read]]));
    assert.deepEqual(shape(empty), []);
    assert.equal(empty.count, 0);
    assert.deepEqual([empty.counted, empty.empty], [false, false]);
    assert.equal(empty.state, "some_unreadable");
  }
});

test("a tree koto read only as the session's own is read, not unreadable: counted, and drawn only for its items", () => {
  const tasks = [task("top"), waiting("child")];
  const links: Link[] = [["child", "top"]];
  const own = band(tasks, links, new Map<string, TreeRead>([["top", { state: "ok", needs: [need("n", 1)], unread: false, familyUnread: true }]]));
  assert.deepEqual(shape(own), [["top", "wait child", "need n"]]);
  assert.equal(own.count, 2);
  assert.equal(own.state, "read", "the count has no ending");
  assert.equal(own.trees[0]?.familyUnread, true);
  assert.equal(own.trees[0]?.failed, false);

  // With nothing open the tree isn't drawn: the band says nothing waits,
  // and the top session at its turn goes under Turn ended.
  const idle = band([task("top", { mark: "your_turn" })], [], new Map<string, TreeRead>([["top", { state: "ok", needs: [], unread: false, familyUnread: true }]]));
  assert.deepEqual(shape(idle), []);
  assert.equal(idle.empty, true);
  assert.equal(idle.state, "read");
  assert.deepEqual(
    idle.turnEnded.map((p) => p.task.id),
    ["top"],
  );
});

test("a gone session is never a tree: the sessions under it top their own", () => {
  const tasks = [task("old", { mark: "gone" }), waiting("orphan")];
  const arranged = arrange(tasks, lineage([["orphan", "old"]]), undefined);
  assert.deepEqual(needsTops(arranged), ["orphan"]);
  assert.deepEqual(shape(needsBand(arranged, new Map([["orphan", ok()]]))), [["orphan", "wait orphan"]]);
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

  time(): number {
    return this.now;
  }

  // advance moves time on by ms, running each timer due on the way in order.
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

function doc(id: string, extra: Partial<Needs> = {}): NeedsResult {
  return { ok: true, value: { schema: "bunki.needs/v1", task_id: id, status: "ok", needs: [], unread: false, ...extra } };
}

// FakeReads answers each read when the test says, and counts what's in flight.
class FakeReads {
  asked: string[] = [];
  inFlight = 0;
  most = 0;
  private waiting: { id: string; resolve: (r: NeedsResult) => void }[] = [];

  read = (id: string): Promise<NeedsResult> => {
    this.asked.push(id);
    this.inFlight++;
    this.most = Math.max(this.most, this.inFlight);
    return new Promise((resolve) => this.waiting.push({ id, resolve }));
  };

  answer(id: string, r: NeedsResult): void {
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

function poller(reads: FakeReads, clock: FakeClock): { p: NeedsPoller; last: () => NeedsByTop } {
  let last: NeedsByTop = new Map();
  const p = new NeedsPoller(reads.read, (a) => (last = a), undefined, clock);
  return { p, last: () => last };
}

test("each top session's needs are read every 5 seconds, at most 2 in flight", async () => {
  assert.equal(NEEDS_CYCLE_MS, 5000);
  assert.equal(NEEDS_IN_FLIGHT, 2);
  const clock = new FakeClock();
  const reads = new FakeReads();
  const { p, last } = poller(reads, clock);
  p.start();
  p.setTops(["a", "b", "c"]);
  await flush();
  assert.deepEqual(reads.pending(), ["a", "b"], "two reads start, the third waits");
  reads.answer("a", doc("a"));
  await flush();
  assert.deepEqual(reads.pending(), ["b", "c"]);
  reads.answer("b", doc("b"));
  reads.answer("c", doc("c", { unread: true }));
  await flush();
  assert.equal(reads.most, 2);
  assert.deepEqual([...last().entries()].sort(), [
    ["a", { state: "ok", needs: [], unread: false, familyUnread: false }],
    ["b", { state: "ok", needs: [], unread: false, familyUnread: false }],
    ["c", { state: "ok", needs: [], unread: true, familyUnread: false }],
  ]);

  await clock.advance(NEEDS_CYCLE_MS - 1);
  assert.equal(reads.asked.length, 3, "nothing more until the cycle ends");
  await clock.advance(1);
  assert.deepEqual(reads.pending(), ["a", "b"], "the next cycle reads each again");
  p.stop();
});

// passGaps reads tops top sessions' needs for a few cycles, each read taking
// readMs, and gives the times between one top's reads starting.
async function passGaps(tops: number, readMs: number): Promise<number[]> {
  const clock = new FakeClock();
  const starts: number[] = [];
  const read = (id: string): Promise<NeedsResult> => {
    if (id === "t0") {
      starts.push(clock.time());
    }
    return new Promise((resolve) => clock.set(() => resolve(doc(id)), readMs));
  };
  const p = new NeedsPoller(read, () => {}, undefined, clock);
  p.start();
  p.setTops(Array.from({ length: tops }, (_, i) => `t${i}`));
  await clock.advance(60_000);
  p.stop();
  return starts.slice(1).map((at, i) => at - (starts[i] ?? 0));
}

test("few top sessions are read every 5 seconds, many less often, a need always showing within 10 (bunki#215)", async () => {
  // The longest cycle and then a read that runs to bunki-core's 3-second cut.
  assert.ok(NEEDS_CYCLE_MAX_MS + 3000 <= 10_000);
  const each = async (tops: number, readMs: number, want: number) => {
    const gaps = await passGaps(tops, readMs);
    assert.ok(gaps.length >= 5, `${tops} tops were read ${gaps.length + 1} times in a minute`);
    assert.deepEqual([...new Set(gaps)], [want], `${tops} tops at ${readMs} ms a read`);
  };
  // Reads two at a time: 3 tops take 800 ms, well within a quarter of 5 s.
  await each(1, 400, NEEDS_CYCLE_MS);
  await each(3, 400, NEEDS_CYCLE_MS);
  // 8 take 1.6 s, so the poller rests 4.8 s more.
  await each(8, 400, 6400);
  // 14 take 2.8 s and 30 take 6 s: the longest cycle holds for both.
  await each(14, 400, NEEDS_CYCLE_MAX_MS);
  await each(30, 400, NEEDS_CYCLE_MAX_MS);
  // 40 take 8 s, longer than a cycle: they're read back to back, and none
  // waits longer than that for its next read.
  assert.equal(Math.max(...(await passGaps(40, 400))), 8000);
});

test("a busy answer is asked again once after 1 second within the cycle", async () => {
  assert.equal(NEEDS_RETRY_MS, 1000);
  const clock = new FakeClock();
  const reads = new FakeReads();
  const { p, last } = poller(reads, clock);
  p.start();
  // Two cycles run before the busy answer. The top joins just after a
  // cycle began, so its first read belongs to the next cycle, and that read
  // answers ok, so the busy answer later has an earlier answer to keep.
  await clock.advance(NEEDS_CYCLE_MS);
  p.setTops(["a"]);
  await flush();
  await clock.advance(NEEDS_CYCLE_MS);
  reads.answer("a", doc("a"));
  await flush();
  // The next cycle: a busy answer, then the retry a second later.
  await clock.advance(NEEDS_CYCLE_MS);
  assert.deepEqual(reads.pending(), ["a"]);
  reads.answer("a", { ok: false, reason: "busy" });
  await flush();
  assert.deepEqual(last().get("a"), { state: "ok", needs: [], unread: false, familyUnread: false }, "a busy answer keeps the last one for now");
  await clock.advance(NEEDS_RETRY_MS - 1);
  assert.deepEqual(reads.pending(), []);
  await clock.advance(1);
  assert.deepEqual(reads.pending(), ["a"], "asked again once");
  reads.answer("a", { ok: false, reason: "busy" });
  await flush();
  assert.deepEqual(last().get("a"), { state: "ok", needs: [], unread: false, familyUnread: false }, "a second busy answer read nothing, so the last answer stands");
  await clock.advance(NEEDS_RETRY_MS);
  assert.deepEqual(reads.pending(), [], "no second retry");
  p.stop();
});

test("a tree whose cycle ends unanswered keeps its old answer and is never failed for it (bunki#178)", async () => {
  const clock = new FakeClock();
  const reads = new FakeReads();
  const { p, last } = poller(reads, clock);
  p.start();
  p.setTops(["a"]);
  await flush();
  reads.answer("a", doc("a", { needs: [need("n", 3)] }));
  await flush();
  assert.equal(last().get("a")?.state, "ok");

  // The next read hangs past the cycle's end.
  await clock.advance(NEEDS_CYCLE_MS);
  assert.deepEqual(reads.pending(), ["a"]);
  assert.equal(last().get("a")?.state, "ok", "the old answer stands while the read is in flight");
  await clock.advance(NEEDS_CYCLE_MS * 3);
  assert.deepEqual(last().get("a"), { state: "ok", needs: [need("n", 3)], unread: false, familyUnread: false });
  assert.deepEqual(reads.pending(), ["a"], "no second read of a top whose read is in flight");

  // A session no longer named loses its answer.
  p.setTops([]);
  assert.equal(last().has("a"), false);
  p.stop();
});

test("treeRead keeps ok, update_koto and failed apart, and a document for another session is failed", () => {
  assert.deepEqual(treeRead("a", doc("a", { status: "update_koto" })), { state: "update_koto" });
  assert.deepEqual(treeRead("a", doc("a")), { state: "ok", needs: [], unread: false, familyUnread: false }, "family_unread left out reads false");
  assert.deepEqual(treeRead("a", doc("a", { family_unread: true })), { state: "ok", needs: [], unread: false, familyUnread: true });
  assert.deepEqual(treeRead("a", doc("a", { status: "unreadable" })), { state: "failed" });
  assert.deepEqual(treeRead("a", doc("b")), { state: "failed" });
  assert.deepEqual(treeRead("a", { ok: false, reason: "failed" }), { state: "failed" });
  const read = treeRead("a", doc("a", { needs: [{ ...need("n", 1), need_kind: "strange" as Need["need_kind"] }] }));
  assert.equal(read.state === "ok" ? read.needs[0]?.need_kind : undefined, "ask", "a kind the page doesn't know reads ask");
});

test("a first read that's slow, or finds no slot twice, reads as reading until it answers; one that failed stays failed", async () => {
  const clock = new FakeClock();
  const reads = new FakeReads();
  const { p, last } = poller(reads, clock);
  p.start();
  p.setTops(["a", "b"]);
  await flush();
  reads.answer("a", { ok: false, reason: "reading" });
  reads.answer("b", { ok: false, reason: "busy" });
  await flush();
  assert.deepEqual(last().get("a"), { state: "reading" });
  assert.equal(last().get("b"), undefined, "b is asked again before anything is said");
  await clock.advance(NEEDS_RETRY_MS);
  reads.answer("b", { ok: false, reason: "busy" });
  await flush();
  assert.deepEqual(last().get("b"), { state: "reading" });

  // The next cycle a's need comes, and b's read ends at its limit.
  await clock.advance(NEEDS_CYCLE_MAX_MS);
  reads.answer("a", doc("a", { needs: [need("n", 3)] }));
  reads.answer("b", doc("b", { status: "unreadable" }));
  await flush();
  assert.deepEqual(last().get("a"), ok(need("n", 3)));
  assert.deepEqual(last().get("b"), { state: "failed" });
  await clock.advance(NEEDS_CYCLE_MAX_MS);
  reads.answer("b", { ok: false, reason: "reading" });
  await flush();
  assert.deepEqual(last().get("b"), { state: "failed" }, "a new try doesn't take back what the last one said");
  p.stop();
});

test("a later read that's slow keeps the last needs, and marks them old only once they're over 20 seconds old", async () => {
  assert.equal(NEEDS_OLD_MS, 20_000);
  const clock = new FakeClock();
  const reads = new FakeReads();
  const { p, last } = poller(reads, clock);
  p.start();
  p.setTops(["a"]);
  await flush();
  const fresh = ok(need("n", 3));
  reads.answer("a", doc("a", { needs: [need("n", 3)] }));
  await flush();
  const answeredAt = clock.now;
  // Each cycle's request ends still reading.
  let marked = false;
  while (!marked) {
    assert.ok(clock.now - answeredAt < 2 * NEEDS_OLD_MS, "the page stopped asking");
    await clock.advance(1000);
    if (!reads.pending().includes("a")) {
      continue;
    }
    reads.answer("a", { ok: false, reason: "reading" });
    await flush();
    marked = clock.now - answeredAt >= NEEDS_OLD_MS;
    assert.deepEqual(last().get("a"), marked ? { ...ok({ ...need("n", 3), unchecked: true }), held: "slow" } : fresh, `${clock.now - answeredAt} ms after the last answer`);
  }
  assert.ok(clock.now - answeredAt < NEEDS_OLD_MS + NEEDS_CYCLE_MAX_MS, "said within a cycle of the 20 seconds");

  // A failed read says so at once, and an answer clears both.
  await clock.advance(NEEDS_CYCLE_MAX_MS);
  reads.answer("a", { ok: false, reason: "failed" });
  await flush();
  assert.deepEqual(last().get("a"), { ...fresh, held: "failed" });
  await clock.advance(NEEDS_CYCLE_MAX_MS);
  reads.answer("a", { ok: false, reason: "reading" });
  await flush();
  assert.deepEqual(last().get("a"), { ...fresh, held: "failed" }, "still what the last read that ended said");
  await clock.advance(NEEDS_CYCLE_MAX_MS);
  reads.answer("a", doc("a", { needs: [need("n", 9)] }));
  await flush();
  assert.deepEqual(last().get("a"), ok(need("n", 9)));
  p.stop();
});

test("getNeeds asks for the session's own path and reads a 503 as busy and a 202 as reading", async () => {
  assert.deepEqual(await getNeeds(async () => new Response(null, { status: 202 }), "a"), { ok: false, reason: "reading" });
  let asked = "";
  const fetchFn: Fetch = async (input) => {
    asked = input;
    return new Response(JSON.stringify({ schema: "bunki.needs/v1", task_id: "a/b", status: "ok", needs: [], unread: false }), { status: 200 });
  };
  const r = await getNeeds(fetchFn, "a/b");
  assert.equal(r.ok, true);
  assert.equal(asked, "/api/tasks/a%2Fb/needs");
  assert.equal(needsPath("a/b"), asked);
  assert.deepEqual(await getNeeds(async () => new Response("busy", { status: 503 }), "a"), { ok: false, reason: "busy" });
  assert.deepEqual(await getNeeds(async () => new Response("{}", { status: 500 }), "a"), { ok: false, reason: "failed" });
});

test("with more top sessions than a cycle can read, each is read in turn and none reads failed for it (bunki#178)", async () => {
  const clock = new FakeClock();
  const reads = new FakeReads();
  const { p, last } = poller(reads, clock);
  const tops = ["a", "b", "c", "d", "e", "f"];
  p.start();
  p.setTops(tops);
  await flush();
  // Each cycle, only the two reads in flight answer before it ends.
  for (let cycle = 0; cycle < 6; cycle++) {
    for (const id of reads.pending()) {
      reads.answer(id, doc(id));
    }
    await flush();
    await clock.advance(NEEDS_CYCLE_MAX_MS);
    for (const read of last().values()) {
      assert.equal(read.state, "ok", "a session the reads didn't reach is never failed");
    }
  }
  assert.deepEqual(reads.asked.slice(0, 12), [...tops, ...tops], "the reads go round every session in turn");
  p.stop();
});

test("a failed or update_koto read keeps the last good answer, held; a partial one keeps the last whole read's needs (bunki#178)", async () => {
  const clock = new FakeClock();
  const reads = new FakeReads();
  const { p, last } = poller(reads, clock);
  p.start();
  p.setTops(["a"]);
  await flush();
  reads.answer("a", { ok: false, reason: "failed" });
  await flush();
  assert.deepEqual(last().get("a"), { state: "failed" }, "with no good answer yet a failed read reads failed");

  const good = { state: "ok", needs: [need("n", 3)], unread: false, familyUnread: false } as const;
  const next = async (r: NeedsResult) => {
    await clock.advance(NEEDS_CYCLE_MS);
    reads.answer("a", r);
    await flush();
  };
  await next(doc("a", { needs: [need("n", 3)] }));
  assert.deepEqual(last().get("a"), good);
  await next({ ok: false, reason: "failed" });
  assert.deepEqual(last().get("a"), { ...good, held: "failed" });
  await next(doc("a", { status: "update_koto" }));
  assert.deepEqual(last().get("a"), { ...good, held: "update_koto" });
  await next(doc("a", { needs: [], unread: true }));
  assert.deepEqual(last().get("a"), { ...good, needs: [{ ...need("n", 3), unchecked: true }], unread: true }, "a partial read doesn't drop a need the whole read had, but says it wasn't checked");
  await next(doc("a", { needs: [need("n", 3)] }));
  assert.deepEqual(last().get("a"), good, "the next whole read clears every note");
  p.stop();
});

// layout is where every row of the tree, the band and Turn ended sits, and
// the count: what a refresh must leave alone when nothing changed.
function layout(tasks: TaskEntry[], links: Link[], needs: NeedsByTop): string {
  const a = arrange(tasks, lineage(links), undefined, false, railOrder);
  const b = needsBand(a, needs);
  const tree: string[] = [];
  const walk = (nodes: TreeNode[]) => {
    for (const n of nodes) {
      tree.push(`${n.level}:${n.task.id}`);
      walk(n.children);
    }
  };
  walk(a.groups.flatMap((g) => g.nodes));
  return JSON.stringify({ tree, band: shapeItems(b), turnEnded: b.turnEnded.map((t) => t.task.id), count: b.count });
}

function shapeItems(b: NeedsBand): string[][] {
  return b.trees.map((t) => [t.top.task.id, ...t.items.map((i) => (i.kind === "wait" ? `wait ${i.entry.task.id}` : `need ${i.need.identity}`))]);
}

test("a run of needs reads where some fail, come back partial, go unanswered or busy moves no row (bunki#178)", async () => {
  const tasks = [
    task("asks", { mark: "your_turn", created: ago(1) }),
    task("idle", { mark: "your_turn", created: ago(2) }),
    task("busy", { created: ago(3) }),
    waiting("child", { created: ago(4) }),
    task("old", { mark: "not_running", created: ago(5) }),
  ];
  const links: Link[] = [["child", "busy"]];
  const tops = needsTops(arrange(tasks, lineage(links), undefined, false, railOrder));
  const clock = new FakeClock();
  const reads = new FakeReads();
  const { p, last } = poller(reads, clock);
  p.start();
  p.setTops(tops);
  const answers: Record<string, NeedsResult> = {
    asks: doc("asks", { needs: [need("q", 30, "asks")] }),
    idle: doc("idle"),
    busy: doc("busy"),
    old: doc("old"),
  };
  const answerAll = async (r: (id: string) => NeedsResult | undefined) => {
    for (let round = 0; round < tops.length; round++) {
      for (const id of reads.pending()) {
        const a = r(id);
        if (a !== undefined) {
          reads.answer(id, a);
        }
      }
      await flush();
    }
  };
  await answerAll((id) => answers[id]);
  const before = layout(tasks, links, last());
  assert.deepEqual(JSON.parse(before).band, [["asks", "need q"], ["busy", "wait child"]]);
  assert.deepEqual(JSON.parse(before).turnEnded, ["idle"]);

  const steps: [string, (id: string) => NeedsResult | undefined][] = [
    ["every read fails", () => ({ ok: false, reason: "failed" })],
    ["every read says update koto", (id) => doc(id, { status: "update_koto" })],
    ["every read is partial and empty", (id) => doc(id, { unread: true })],
    ["every read is busy", () => ({ ok: false, reason: "busy" })],
    ["no read answers in time", () => undefined],
    ["every read answers as before", (id) => answers[id]],
  ];
  for (const [what, r] of steps) {
    await clock.advance(NEEDS_CYCLE_MS);
    await answerAll(r);
    await clock.advance(NEEDS_CYCLE_MS);
    assert.equal(layout(tasks, links, last()), before, `${what}: no row moves`);
  }
  p.stop();
});

test("a running session's mark changing between list reads moves no tree row, and ties go by id (bunki#178)", () => {
  const at = ago(3);
  const rows = (marks: Record<string, TaskEntry["mark"]>, flip = false) => {
    const list = [
      task("d1", { dispatch_role: "director", created: ago(1), mark: marks.d1 }),
      task("w2", { dispatch_role: "worker", created: at, mark: marks.w2 }),
      task("w1", { dispatch_role: "worker", created: at, mark: marks.w1 }),
      task("kid", { created: ago(2), mark: marks.kid }),
      task("off", { created: ago(4), mark: "not_running" }),
    ];
    return flip ? list.reverse() : list;
  };
  const links: Link[] = [["kid", "d1"]];
  const tree = (tasks: TaskEntry[]) => JSON.parse(layout(tasks, links, new Map())).tree as string[];
  const first = tree(rows({ d1: "working", w2: "working", w1: "your_turn", kid: "waiting" }));
  assert.deepEqual(first, ["1:d1", "2:kid", "1:w1", "1:w2", "1:off"], "w1 and w2 were created together, so they go by id");
  for (const marks of [
    { d1: "your_turn", w2: "unknown", w1: "working", kid: "working" },
    { d1: "waiting", w2: "your_turn", w1: "waiting", kid: "your_turn" },
    { d1: "unknown", w2: "working", w1: "unknown", kid: "unknown" },
  ] as Record<string, TaskEntry["mark"]>[]) {
    assert.deepEqual(tree(rows(marks)), first);
    assert.deepEqual(tree(rows(marks, true)), first, "nor does the order the list came in");
  }
});
