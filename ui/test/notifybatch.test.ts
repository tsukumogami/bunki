// Covers notifyBatch, the snapshot the page sends the desktop app at the
// end of each wait cycle: it carries each need the band drew with a stop
// mark that can tell, with the time of the read the band used, and leaves
// the rest out; the title, body and selection; and the contract with the
// desktop app's notification rule, the batches in testdata/notify, which
// desktop/test/notify.test.mjs runs through the main process's side.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { arrange, needsBand, railOrder, type LineageByRoot, type NeedsBand, type RootLineage, type TreeRead } from "../src/lineage";
import { cutText, notifyBatch, notifyBody, NOTIFY_MAX, windowBridge } from "../src/notify";
import type { LineageLink, Mark, Need, TaskEntry, WaitDoc, WaitRecord } from "../src/types";
import { raiserKey, type WaitRead } from "../src/waits";

// The contract, read from the repository's testdata; the bundle runs from
// ui/.test-build, as deep as ui/test.
const contract = JSON.parse(readFileSync(new URL("../../testdata/notify/batches.json", import.meta.url), "utf8")) as { batches: unknown[] };

function task(id: string, mark: Mark = "working"): TaskEntry {
  return { id, name: id, created: "2026-12-18T10:00:00Z", agent: "claude", workspace_root: "/ws", mark };
}

function lineage(links: LineageLink[]): LineageByRoot {
  return new Map<string, RootLineage>([["/ws", { state: "ok", links }]]);
}

function need(identity: string, name: string, kind: Need["need_kind"], text: string, age: number, taskId?: string): Need {
  return {
    identity,
    need_kind: kind,
    text,
    shortened: false,
    notify_text: text,
    choices: [],
    age_seconds: age,
    raised_by: taskId === undefined ? { name } : { name, task_id: taskId },
  };
}

// answer is an ok wait answer from session, its wait in effect, that names
// each need and marks it blocking, arrived at at.
function answer(session: string, blocking: string[], at: number): WaitRead {
  const wait: WaitDoc["wait"] = { recorded_at: "2026-12-18T09:55:00Z", activity_hook: "seen", items: [{ kind: "need", met: false, needs: blocking }], ended_at: null };
  const doc: WaitDoc = { status: "ok", armed: true, session, wait, needs: blocking.map((identity) => ({ identity, need_kind: "ask", blocking: true })) };
  return { state: "read", doc, at };
}

const N1 = "anchor-r-turn/000000000001";
const N2 = "anchor-u1/000000000002";

// band is the contract's band at one cycle: r-turn under top, its need
// read by name while it's Working and by its harness read at its turn, and
// anchor-u1's need read by name.
function band(mark: Mark, at: number, age: number): NeedsBand {
  const arranged = arrange([task("top"), task("r-turn", mark)], lineage([{ id: "r-turn", parent: "top" }]), undefined, false, railOrder);
  const needs = new Map<string, TreeRead>([
    [
      "top",
      { state: "ok", needs: [need(N1, "anchor-r-turn", "ask", "Ship the report?", age, "r-turn"), need(N2, "anchor-u1", "review", "Pick a port", age)], unread: false, familyUnread: false },
    ],
    ["r-turn", { state: "ok", needs: [], unread: false, familyUnread: false }],
  ]);
  const reads = new Map<string, WaitRead>();
  const raisers = new Map<string, WaitRead>([[raiserKey("top", "anchor-u1"), answer("anchor-u1", [N2], at)]]);
  if (mark === "working") {
    raisers.set(raiserKey("top", "anchor-r-turn"), answer("anchor-r-turn", [N1], at));
  } else {
    reads.set("r-turn", answer("anchor-r-turn", [N1], at));
  }
  return needsBand(arranged, needs, { reads, raisers, now: at });
}

test("notifyBatch gives the contract's batches, which the desktop app's rule takes", () => {
  assert.deepEqual(notifyBatch(band("working", 1_000_000, 60)), contract.batches[0]);
  assert.deepEqual(notifyBatch(band("your_turn", 1_005_000, 65)), contract.batches[1]);
});

test("a question is stopped_on only while a wait in effect names it, while the page's mark goes by the session's own", () => {
  const NAMES: WaitRecord = {
    recorded_at: "2026-12-18T09:55:00Z",
    activity_hook: "seen",
    items: [{ kind: "time", met: false, at: "2026-12-19T10:00:00Z" }, { kind: "need", met: false, needs: [N2, N1] }],
    ended_at: null,
  };
  const ENDED: WaitRecord = { ...NAMES, ended_at: "2026-12-18T09:58:00Z" };
  // Later waits in effect that don't name the question, beside which koto
  // keeps it blocking: one a workflow state's wait: marker recorded, and one a
  // host program did.
  const STATE: WaitRecord = { ...NAMES, items: [{ kind: "time", met: false, at: "2026-12-19T10:00:00Z" }] };
  const HOST: WaitRecord = { ...NAMES, activity_hook: "host", items: [{ kind: "next-instruction", met: "unknown" }] };
  const { items: _, ...itemless } = NAMES;
  // drawn is the page's mark on r-turn's question and what the app is told
  // of it, when koto marks the question blocking and gives this wait. An
  // unlisted raiser has no mark of its own.
  const drawn = (mark: Mark, wait: WaitRecord | null | undefined, listed = true) => {
    const read = answer("anchor-r-turn", [N1], 1_000_000) as Extract<WaitRead, { state: "read" }>;
    const doc: WaitDoc = { ...read.doc };
    if (wait === undefined) {
      delete doc.wait;
    } else {
      doc.wait = wait;
    }
    const told: WaitRead = { ...read, doc };
    const arranged = arrange([task("r-turn", mark)], lineage([]), undefined, false, railOrder);
    const needs = new Map<string, TreeRead>([
      ["r-turn", { state: "ok", needs: [need(N1, "anchor-r-turn", "ask", "Ship the report?", 60, listed ? "r-turn" : undefined)], unread: false, familyUnread: false }],
    ]);
    const raisers = new Map([[raiserKey("r-turn", "anchor-r-turn"), told]]);
    const b = needsBand(arranged, needs, { reads: new Map([["r-turn", told]]), raisers, now: 1_000_000 });
    const marks = b.trees.flatMap((t) => t.items).flatMap((i) => (i.kind === "need" ? [i.stop] : []));
    return [...marks, ...notifyBatch(b).needs.map((o) => o.stop)];
  };
  assert.deepEqual(drawn("your_turn", NAMES), ["holding", "stopped_on"], "stopped on it for the first time");
  assert.deepEqual(drawn("working", ENDED), ["not_holding", "moved_past"], "at work again");
  assert.deepEqual(drawn("your_turn", ENDED), ["holding", "moved_past"], "that turn's end");
  assert.deepEqual(drawn("waiting", ENDED), ["holding", "moved_past"], "waiting, its wait ended");
  assert.deepEqual(drawn("your_turn", null), ["holding", "moved_past"], "no wait");
  assert.deepEqual(drawn("your_turn", undefined), ["holding", "moved_past"], "an answer without the field");
  assert.deepEqual(drawn("your_turn", STATE), ["holding", "moved_past"], "a workflow state's wait, which doesn't name it");
  assert.deepEqual(drawn("your_turn", HOST), ["holding", "moved_past"], "a host program's wait, which doesn't name it");
  assert.deepEqual(drawn("your_turn", { ...NAMES, items: [{ kind: "need", met: false, needs: [N2] }] }), ["holding", "moved_past"], "a wait that names another question");
  assert.deepEqual(drawn("your_turn", { ...NAMES, items: [{ kind: "need", met: false }, { kind: "later", met: false, needs: [N1] }] }), ["holding", "moved_past"], "items bunki doesn't know");
  assert.deepEqual(drawn("your_turn", itemless as WaitRecord), ["holding", "moved_past"], "a wait without items");
  assert.deepEqual(drawn("working", NAMES), ["not_holding", "moved_past"], "at work, a new wait that names it recorded");
  assert.deepEqual(drawn("your_turn", NAMES), ["holding", "stopped_on"], "stopped on the new wait");
  assert.deepEqual(drawn("working", NAMES, false), ["holding", "stopped_on"], "unlisted, a wait that names it");
  assert.deepEqual(drawn("working", STATE, false), ["holding", "moved_past"], "unlisted, a workflow state's wait, which doesn't name it");
  assert.deepEqual(drawn("working", HOST, false), ["holding", "moved_past"], "unlisted, a host program's wait, which doesn't name it");
});

test("the band carries the read each stop was told from: its arrival, whether it was the harness read or a read by name, and whether a wait in effect named it", () => {
  const items = band("your_turn", 1_005_000, 65).trees.flatMap((t) => t.items);
  const read = (identity: string) => {
    const item = items.find((i) => i.kind === "need" && i.need.identity === identity);
    return item?.kind === "need" ? item.read : undefined;
  };
  assert.deepEqual(read(N1), { at: 1_005_000, source: "harness", named: true });
  assert.deepEqual(read(N2), { at: 1_005_000, source: "raiser", named: true });
});

test("a need whose stop mark can't tell is left out: a stale, failed or missing read, a raiser that can't be read, a raiser koto wouldn't name", () => {
  const arranged = arrange(
    [task("top"), task("r-off", "not_running")],
    lineage([{ id: "r-off", parent: "top" }]),
    undefined,
    false,
    railOrder,
  );
  const now = 2_000_000;
  const needs = new Map<string, TreeRead>([
    [
      "top",
      {
        state: "ok",
        needs: [
          need("anchor-stale/000000000001", "anchor-stale", "ask", "stale", 5),
          need("anchor-failed/000000000002", "anchor-failed", "ask", "failed", 5),
          need("anchor-none/000000000003", "anchor-none", "ask", "no answer", 5),
          need("anchor-r-off/000000000004", "anchor-r-off", "ask", "not running", 5, "r-off"),
          need("x/000000000005", "9bad name", "ask", "odd raiser", 5),
          need("anchor-told/000000000006", "anchor-told", "ask", "told", 5),
        ],
        unread: false,
        familyUnread: false,
      },
    ],
    ["r-off", { state: "ok", needs: [], unread: false, familyUnread: false }],
  ]);
  const raisers = new Map<string, WaitRead>([
    [raiserKey("top", "anchor-stale"), answer("anchor-stale", ["anchor-stale/000000000001"], now - 11_000)],
    [raiserKey("top", "anchor-failed"), { state: "failed" }],
    [raiserKey("top", "9bad name"), answer("9bad name", ["x/000000000005"], now)],
    [raiserKey("top", "anchor-told"), answer("anchor-told", [], now)],
  ]);
  const b = needsBand(arranged, needs, { raisers, now });
  assert.equal(b.count, 6, "every need still counts in the band");
  assert.deepEqual(
    notifyBatch(b).needs.map((o) => [o.identity, o.stop]),
    [["anchor-told/000000000006", "moved_past"]],
  );
});

test("the body is the kind word, a space and the text, at most 100 characters; the title is koto's name when the raiser isn't listed", () => {
  assert.equal(notifyBody("check", "Is it green?"), "Check Is it green?");
  const long = notifyBody("ask", "x".repeat(150));
  assert.equal([...long].length, NOTIFY_MAX);
  assert.equal(long, `Ask ${"x".repeat(93)}...`);
  assert.equal(cutText("日本語".repeat(40), 100), "日本語".repeat(40).slice(0, 97) + "...");
  assert.equal(cutText("short", 100), "short");
  const batch = notifyBatch(band("working", 1_000_000, 60));
  const u1 = batch.needs.find((o) => o.identity === N2);
  assert.equal(u1?.title, "anchor-u1");
  assert.equal(u1?.task, "");
  assert.equal(u1?.select, "top", "an unlisted raiser's click selects the tree's top session");
});

test("windowBridge takes the preload's bridge only when it's the seven functions", () => {
  const fn = () => () => {};
  const seven = { observe: fn, listed: fn, onSelect: fn, notificationsOff: fn, onNotificationsOff: fn, recheck: fn, githubSignIn: fn };
  assert.equal(windowBridge({ bunki: seven } as unknown as Window), seven);
  assert.equal(windowBridge({} as unknown as Window), undefined, "a plain browser tab has none");
  assert.equal(windowBridge({ bunki: { ...seven, observe: "no" } } as unknown as Window), undefined);
  assert.equal(windowBridge({ bunki: { ...seven, githubSignIn: undefined } } as unknown as Window), undefined);
  assert.equal(windowBridge({ bunki: { recheck: fn } } as unknown as Window), undefined, "the tool-check page's bridge isn't it");
});
