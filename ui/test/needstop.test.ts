// Covers whether a need's raiser is stopped on it: needStop, which reads it
// from the raiser's wait answer, raiserSource and waitTargets, which pick
// the read under the tree that owns the need, the target keys, and the
// order needsBand gives a tree's needs by their marks. band.test.tsx draws
// it; raisers.test.tsx counts the reads a rendered page makes.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { getRaiserWait, raiserWaitPath, type Fetch } from "../src/api";
import { arrange, needsBand, placementOf, railOrder, type LineageByRoot, type NeedsBand, type NeedsByTop, type RootLineage, type TreeRead } from "../src/lineage";
import type { LineageLink, Mark, Need, TaskEntry, WaitDoc, WaitRecord } from "../src/types";
import {
  needStop,
  parseTarget,
  RAISER_STALE_MS,
  raiserKey,
  raiserSource,
  splitAnswers,
  stopRead,
  waitKey,
  waitTargets,
  type RaiserAnswers,
  type WaitRead,
  type WaitsBySession,
} from "../src/waits";

const NOW = 1_000_000;

function task(id: string, mark: Mark = "working", over: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: "2026-12-18T10:00:00Z", agent: "claude", workspace_root: "/ws", mark, ...over };
}

function need(identity: string, raiser: string, over: Partial<Need> = {}): Need {
  return {
    identity,
    need_kind: "ask",
    text: identity,
    shortened: false,
    notify_text: identity,
    choices: [],
    age_seconds: 60,
    raised_by: { name: `anchor-${raiser}`, task_id: raiser },
    ...over,
  };
}

// IN_EFFECT is a wait that hasn't ended, ENDED one that has.
const IN_EFFECT: WaitRecord = { recorded_at: "2026-12-18T09:55:00Z", activity_hook: "seen", items: [], ended_at: null };
const ENDED: WaitRecord = { ...IN_EFFECT, ended_at: "2026-12-18T09:58:00Z" };

// answer is an ok raiser answer that lists ids, each blocking or not, with a
// wait in effect unless over says otherwise.
function answer(needs: [string, boolean][], over: Partial<WaitDoc> = {}, at: number = NOW): WaitRead {
  return {
    state: "read",
    doc: { status: "ok", armed: true, session: "anchor-r", wait: IN_EFFECT, needs: needs.map(([identity, blocking]) => ({ identity, need_kind: "ask", blocking })), ...over },
    at,
  };
}

const N = need("n1", "r");

test("needStop: holding, not holding, or none, as the raiser's answer and mark say", () => {
  const blocking = answer([["n1", true]]);
  const cases: [string, TaskEntry | undefined, WaitRead | undefined, boolean, string][] = [
    ["blocking, raiser at its turn", task("r", "your_turn"), blocking, false, "holding"],
    ["blocking, raiser waiting on the person", task("r", "waiting"), blocking, false, "holding"],
    ["blocking, raiser not listed", undefined, blocking, false, "holding"],
    ["blocking, raiser Working", task("r", "working"), blocking, false, "not_holding"],
    ["listed, not blocking", task("r", "your_turn"), answer([["n1", false]]), false, "not_holding"],
    ["not in the answer's needs", task("r", "your_turn"), answer([["other", true]]), false, "not_holding"],
    ["no needs at all", undefined, answer([]), false, "not_holding"],
    ["no answer yet", task("r", "your_turn"), undefined, false, "none"],
    ["failed", task("r", "your_turn"), { state: "failed" }, false, "none"],
    ["unreadable", task("r", "your_turn"), { state: "read", doc: { status: "unreadable" } }, false, "none"],
    ["unconfirmed", task("r", "your_turn"), { state: "read", doc: { status: "unconfirmed" } }, false, "none"],
    ["update koto", task("r", "your_turn"), { state: "read", doc: { status: "update_koto" } }, false, "none"],
    ["not stopped", task("r", "your_turn"), { state: "read", doc: { status: "not_stopped" } }, false, "none"],
    ["raiser Not running", task("r", "not_running"), blocking, false, "none"],
    ["raiser Can't tell", task("r", "unknown"), blocking, false, "none"],
    ["raiser gone", task("r", "gone"), blocking, false, "none"],
    ["raiser's mark unknown to the page", task("r", "thinking" as Mark), blocking, false, "none"],
    ["connection lost", task("r", "your_turn"), blocking, true, "none"],
  ];
  for (const [what, raiser, read, lost, want] of cases) {
    assert.equal(needStop(N, raiser, read, NOW, lost), want, what);
  }
});

test("a blocking question holds up a raiser that isn't listed only while its wait is in effect; a listed one goes by its mark", () => {
  const { wait: _, ...waitless } = (answer([["n1", true]]) as Extract<WaitRead, { state: "read" }>).doc;
  const outside: [string, WaitRead][] = [
    ["no wait", answer([["n1", true]], { wait: null })],
    ["an ended wait", answer([["n1", true]], { wait: ENDED })],
    ["an answer without the field", { state: "read", doc: waitless, at: NOW }],
  ];
  for (const [what, read] of outside) {
    assert.deepEqual(stopRead(N, undefined, read, NOW, false), { stop: "not_holding", told: true }, `not listed, ${what}`);
    assert.equal(needStop(N, task("r", "your_turn"), read, NOW), "holding", `listed at its turn, ${what}`);
    assert.equal(needStop(N, task("r", "waiting"), read, NOW), "holding", `listed and waiting, ${what}`);
    assert.equal(needStop(N, task("r", "working"), read, NOW), "not_holding", `listed and Working, ${what}`);
  }
  assert.deepEqual(stopRead(N, undefined, answer([["n1", true]]), NOW, false), { stop: "holding", told: true }, "not listed, a wait in effect");
  assert.equal(needStop(N, undefined, answer([["n1", false]]), NOW), "not_holding", "not listed, a wait in effect, not blocking");
});

test("an answer older than 10 seconds can't tell; one without a time counts as fresh", () => {
  assert.equal(RAISER_STALE_MS, 10_000);
  const raiser = task("r", "your_turn");
  assert.equal(needStop(N, raiser, answer([["n1", true]], {}, NOW - RAISER_STALE_MS), NOW), "holding", "exactly 10 seconds still tells");
  assert.equal(needStop(N, raiser, answer([["n1", true]], {}, NOW - RAISER_STALE_MS - 1), NOW), "none");
  const { at: _, ...timeless } = answer([["n1", true]]) as Extract<WaitRead, { state: "read" }>;
  assert.equal(needStop(N, raiser, timeless, NOW + 60_000), "holding");
});

test("stopRead tells a read that can't tell from a raiser whose mark rules a read out", () => {
  assert.deepEqual(stopRead(N, task("r", "your_turn"), { state: "failed" }, NOW, false), { stop: "none", told: false });
  assert.deepEqual(stopRead(N, task("r", "your_turn"), undefined, NOW, false), { stop: "none", told: false });
  assert.deepEqual(stopRead(N, task("r", "your_turn"), answer([], {}, 0), NOW, false), { stop: "none", told: false }, "stale");
  assert.deepEqual(stopRead(N, task("r", "not_running"), undefined, NOW, false), { stop: "none", told: true });
  assert.deepEqual(stopRead(N, task("r", "your_turn"), answer([["n1", true]]), NOW, false), { stop: "holding", told: true });
});

test("target keys name a harness read or a raiser read, the raiser split at its last colon", () => {
  assert.equal(waitKey("a"), "wait:a");
  assert.equal(raiserKey("top", "anchor-x"), "raiser:top:anchor-x");
  assert.deepEqual(parseTarget("wait:a:b"), { kind: "wait", id: "a:b" });
  assert.deepEqual(parseTarget(raiserKey("a:b", "anchor-x.y~z")), { kind: "raiser", top: "a:b", name: "anchor-x.y~z" });
  assert.equal(parseTarget("mode:a"), undefined);
  assert.equal(parseTarget("raiser:nocolon"), undefined);
  const split = splitAnswers(
    new Map<string, WaitRead>([
      ["wait:a", { state: "failed" }],
      [raiserKey("t", "n"), { state: "failed" }],
      ["stray", { state: "failed" }],
    ]),
  );
  assert.deepEqual([...split.waits.keys()], ["a"]);
  assert.deepEqual([...split.raisers.keys()], ["raiser:t:n"]);
});

test("getRaiserWait asks the raiser route by top and koto name, and reads 503 busy and 404 gone", async () => {
  let asked = "";
  const answering =
    (body: unknown, status = 200): Fetch =>
    async (input) => {
      asked = input;
      return new Response(JSON.stringify(body), { status });
    };
  const doc: WaitDoc = { status: "ok", armed: true, needs: [] };
  assert.deepEqual(await getRaiserWait(answering(doc), "a/b", "anchor-x"), { ok: true, value: doc });
  assert.equal(asked, "/api/tasks/a%2Fb/raisers/anchor-x/wait");
  assert.equal(raiserWaitPath("a/b", "anchor-x"), asked);
  assert.deepEqual(await getRaiserWait(answering("busy", 503), "a", "n"), { ok: false, reason: "busy" });
  assert.deepEqual(await getRaiserWait(answering({}, 404), "a", "n"), { ok: false, reason: "gone" });
});

function lineage(links: LineageLink[]): LineageByRoot {
  return new Map<string, RootLineage>([["/ws", { state: "ok", links }]]);
}

function ok(...needs: Need[]): TreeRead {
  return { state: "ok", needs, unread: false, familyUnread: false };
}

test("raiserSource skips a raiser that can't be read, takes the tree's harness read naming the same session, and reads the rest by name", () => {
  const members = new Set(["top", "r"]);
  const listed = (mark: Mark) => new Map([["r", task("r", mark)]]);
  const harness = (session: string | null): WaitsBySession => new Map([["r", { state: "read", doc: { status: "ok", session, needs: [] } }]]);
  for (const mark of ["not_running", "unknown", "gone"] as const) {
    assert.deepEqual(raiserSource(N, "top", members, listed(mark), new Map()), { kind: "skip" }, mark);
  }
  assert.deepEqual(raiserSource(N, "top", members, listed("your_turn"), harness("anchor-r")), { kind: "harness", id: "r" });
  assert.deepEqual(raiserSource(N, "top", members, listed("waiting"), harness("anchor-r")), { kind: "harness", id: "r" });
  assert.deepEqual(raiserSource(N, "top", members, listed("your_turn"), harness("anchor-other")), { kind: "raiser", key: "raiser:top:anchor-r" }, "another session");
  assert.deepEqual(raiserSource(N, "top", members, listed("your_turn"), new Map([["r", { state: "failed" }]])), { kind: "raiser", key: "raiser:top:anchor-r" }, "harness read failed");
  assert.deepEqual(raiserSource(N, "top", members, listed("your_turn"), new Map()), { kind: "pending" }, "its harness answer may cover it");
  assert.deepEqual(raiserSource(N, "top", members, listed("working"), harness("anchor-r")), { kind: "raiser", key: "raiser:top:anchor-r" }, "a Working raiser is read");
  assert.deepEqual(raiserSource(N, "top", new Set(["top"]), listed("your_turn"), harness("anchor-r")), { kind: "raiser", key: "raiser:top:anchor-r" }, "not the tree's own");
  const unlisted = need("u", "x", { raised_by: { name: "anchor-far" } });
  assert.deepEqual(raiserSource(unlisted, "top", members, new Map(), new Map()), { kind: "raiser", key: "raiser:top:anchor-far" });
});

test("waitTargets: stopped sessions' harness reads, then each owned need's raiser under its tree, once; none while lost", () => {
  const tasks = [task("top", "working"), task("w", "working"), task("idle", "your_turn"), task("off", "not_running"), task("other", "working")];
  const arranged = arrange(tasks, lineage([{ id: "w", parent: "top" }, { id: "idle", parent: "top" }, { id: "off", parent: "top" }]), undefined, false, railOrder);
  const needs: NeedsByTop = new Map([
    ["top", ok(need("a", "w"), need("b", "w"), need("c", "off"), need("d", "idle"), need("e", "x", { raised_by: { name: "anchor-far" } }))],
    ["other", ok()],
  ]);
  const harness: WaitsBySession = new Map([["idle", { state: "read", doc: { status: "ok", session: "anchor-idle", needs: [] } }]]);
  assert.deepEqual(waitTargets(arranged, needs, harness), ["wait:idle", "raiser:top:anchor-w", "raiser:top:anchor-far"]);
  // Without the harness answer the stopped raiser waits for it.
  assert.deepEqual(waitTargets(arranged, needs, new Map()), ["wait:idle", "raiser:top:anchor-w", "raiser:top:anchor-far"]);
  // With a harness answer for another session, it's read by name.
  const another: WaitsBySession = new Map([["idle", { state: "read", doc: { status: "ok", session: "anchor-old", needs: [] } }]]);
  assert.deepEqual(waitTargets(arranged, needs, another), ["wait:idle", "raiser:top:anchor-w", "raiser:top:anchor-idle", "raiser:top:anchor-far"]);
  const lost = arrange(tasks, lineage([]), undefined, true, railOrder);
  assert.deepEqual(waitTargets(lost, needs, harness), []);
});

// shape is each tree's top and its items, a need with its mark and group.
function shape(b: NeedsBand): string[][] {
  return b.trees.map((t) => [t.top.task.id, ...t.items.map((i) => (i.kind === "wait" ? `wait ${i.entry.task.id}` : `${i.need.identity} ${i.stop}/${i.group}`))]);
}

test("within a tree: harness waits, then holding, not holding and unmarked needs, each oldest first, ties in koto's order", () => {
  const tasks = [task("top"), task("asks", "waiting", { wait: { kind: "permission", card: true } }), task("r", "your_turn")];
  const arranged = arrange(tasks, lineage([{ id: "asks", parent: "top" }, { id: "r", parent: "top" }]), undefined, false, railOrder);
  const far = (id: string, age: number) => need(id, "x", { raised_by: { name: `anchor-${id}` }, age_seconds: age });
  const needs: NeedsByTop = new Map([
    [
      "top",
      ok(far("none-young", 10), far("hold-young", 10), far("not-old", 300), far("hold-old", 300), far("none-old", 300), far("not-young", 10), far("hold-tie", 300)),
    ],
  ]);
  const raisers: RaiserAnswers = new Map(
    [
      ["hold-young", answer([["hold-young", true]])],
      ["hold-old", answer([["hold-old", true]])],
      ["hold-tie", answer([["hold-tie", true]])],
      ["not-old", answer([["not-old", false]])],
      ["not-young", answer([])],
      ["none-old", { state: "failed" } as WaitRead],
    ].map(([id, read]) => [raiserKey("top", `anchor-${id as string}`), read as WaitRead]),
  );
  const b = needsBand(arranged, needs, { raisers, now: NOW });
  assert.deepEqual(shape(b), [
    [
      "top",
      "wait asks",
      "hold-old holding/holding",
      "hold-tie holding/holding",
      "hold-young holding/holding",
      "not-old not_holding/not_holding",
      "not-young not_holding/not_holding",
      "none-old none/none",
      "none-young none/none",
    ],
  ]);
  assert.equal(b.count, 8, "marks add or take away no item");
  assert.equal(needsBand(arranged, needs).count, 8, "the same count with no wait answers at all");
});

test("a need whose read can't tell keeps the group its last good read gave it; one first seen with none is unmarked", () => {
  const tasks = [task("top")];
  const arranged = arrange(tasks, lineage([]), undefined, false, railOrder);
  const far = (id: string, age: number) => need(id, "x", { raised_by: { name: `anchor-${id}` }, age_seconds: age });
  const needs: NeedsByTop = new Map([["top", ok(far("a", 10), far("b", 20), far("c", 30))]]);
  const key = (id: string) => raiserKey("top", `anchor-${id}`);
  const good: RaiserAnswers = new Map([
    [key("a"), answer([["a", true]])],
    [key("b"), answer([["b", false]])],
  ]);
  const first = needsBand(arranged, needs, { raisers: good, now: NOW });
  assert.deepEqual(shape(first), [["top", "a holding/holding", "b not_holding/not_holding", "c none/none"]]);
  const again = needsBand(arranged, needs, { raisers: good, prior: placementOf(first), now: NOW });
  assert.deepEqual(shape(again), shape(first), "the same answers move nothing");
  for (const [what, read, now] of [
    ["failed", { state: "failed" }, NOW],
    ["unreadable", { state: "read", doc: { status: "unreadable" }, at: NOW }, NOW],
    ["stale", answer([["a", true]]), NOW + RAISER_STALE_MS + 1],
  ] as [string, WaitRead, number][]) {
    const later = needsBand(arranged, needs, { raisers: new Map([...good, [key("a"), read]]), prior: placementOf(again), now });
    assert.equal(shape(later)[0]?.[1], "a none/holding", what);
  }
  const unanswered = needsBand(arranged, needs, { raisers: new Map([[key("b"), answer([["b", false]])]]), prior: placementOf(again), now: NOW });
  assert.deepEqual(shape(unanswered), [["top", "a none/holding", "b not_holding/not_holding", "c none/none"]], "no answer after an ok one");
  // A raiser whose mark rules out a read is told: unmarked.
  const off = arrange([task("top"), task("r", "not_running")], lineage([{ id: "r", parent: "top" }]), undefined, false, railOrder);
  const offNeeds: NeedsByTop = new Map([["top", ok(need("z", "r"))]]);
  const prior = new Map([["top\u0000z", "holding" as const]]);
  assert.deepEqual(shape(needsBand(off, offNeeds, { prior, now: NOW })), [["top", "z none/none"]]);
});

test("a tagged dialog stays one need item, with its need's mark from the raiser's harness read", () => {
  const asker = task("asker", "waiting", { wait: { kind: "question", card: false }, dialog_needs: ["n1"] });
  const arranged = arrange([task("top"), asker], lineage([{ id: "asker", parent: "top" }]), undefined, false, railOrder);
  const needs: NeedsByTop = new Map([["top", ok(need("n1", "asker"))]]);
  const reads: WaitsBySession = new Map([["asker", answer([["n1", true]], { session: "anchor-asker" })]]);
  const b = needsBand(arranged, needs, { reads, now: NOW });
  assert.deepEqual(shape(b), [["top", "n1 holding/holding"]]);
  assert.equal(b.count, 1);
  const item = b.trees[0]?.items[0];
  assert.ok(item?.kind === "need" && item.wait?.task.id === "asker", "the dialog is merged into the need");
});
