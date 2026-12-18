// Covers rule 5 of what a stopped session's wait says (src/waits.ts): a stop
// with nothing armed is decided by the mode read. An interactive session is
// the person's turn, one that isn't is the Unarmed fault with its reason's
// line, a mode read that can't tell (or a koto with no mode read at all) is
// can't tell, and before the first mode answer the stop stays pending. It
// covers too which sessions get a mode read and the collapsed node's count.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import type { TaskEntry, WaitDoc, WaitItem } from "../src/types";
import {
  CANT_TELL,
  modeIds,
  needsMode,
  OWNER_TURN,
  sessionWait,
  sessionWaits,
  UNARMED_ALL_MET,
  UNARMED_NONE,
  unarmedHidden,
  type ModeRead,
  type WaitContext,
  type WaitRead,
} from "../src/waits";

const NOW = Date.parse("2026-12-17T10:00:00Z");
const ctx: WaitContext = { now: NOW, timeZone: "Europe/London" };

function task(id: string, extra: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: null, agent: "claude", workspace_root: "/ws", mark: "your_turn", ...extra };
}

const CHECKS: WaitItem = { kind: "checks", checks: ["build", "lint"], met: false };

// unarmed is an ok answer koto says isn't armed, for reason, with a wait in
// effect holding items.
function unarmed(reason: string, items: WaitItem[] = [CHECKS], over: Partial<WaitDoc> = {}): WaitRead {
  return {
    state: "read",
    doc: {
      status: "ok",
      armed: false,
      reason,
      session: "anchor-a",
      wait: { recorded_at: "2026-12-17T09:55:00Z", activity_hook: "seen", items, ended_at: null },
      needs: [],
      ...over,
    },
  };
}

const INTERACTIVE: ModeRead = { state: "read", doc: { status: "interactive" } };
const NOT_INTERACTIVE: ModeRead = { state: "read", doc: { status: "not_interactive" } };
const UNREADABLE: ModeRead = { state: "read", doc: { status: "unreadable" } };
const FAILED: ModeRead = { state: "failed" };

test("an interactive stop with nothing armed is the person's turn: Your turn, Turn ended", () => {
  for (const read of [unarmed("none-declared"), unarmed("no-signal"), unarmed("all-met", [{ ...CHECKS, met: true }])]) {
    const w = sessionWait(task("a"), read, ctx, INTERACTIVE);
    assert.equal(w.kind, "owner_turn");
    assert.equal(w.mark, "your_turn");
    assert.equal(w.line, OWNER_TURN);
    assert.equal(OWNER_TURN, "Turn ended");
  }
});

test("a stop that isn't interactive is Unarmed, with its reason's line", () => {
  const cases: [string, WaitRead, string][] = [
    ["none-declared", unarmed("none-declared"), "Stopped with nothing declared"],
    ["no-signal", unarmed("no-signal"), "Waiting on checks: build, lint, but nothing will wake it"],
    ["all-met", unarmed("all-met", [{ ...CHECKS, met: true }]), "Its wait is over, but nothing woke it"],
    ["a null wait", unarmed("no-signal", [], { wait: null }), "Stopped with nothing declared"],
    ["an ended wait", unarmed("no-signal", [CHECKS], { wait: { recorded_at: "2026-12-17T09:55:00Z", activity_hook: "seen", items: [CHECKS], ended_at: "2026-12-17T09:58:00Z" } }), "Stopped with nothing declared"],
  ];
  for (const [name, read, want] of cases) {
    const w = sessionWait(task("a"), read, ctx, NOT_INTERACTIVE);
    assert.equal(w.kind, "unarmed", name);
    assert.equal(w.mark, "unarmed", name);
    assert.equal(w.line, want, name);
  }
  assert.equal(UNARMED_NONE, "Stopped with nothing declared");
  assert.equal(UNARMED_ALL_MET, "Its wait is over, but nothing woke it");
});

test("a no-signal line takes its lead in lead order, with the other unmet items counted, and still ends with its words when cut", () => {
  const two = sessionWait(task("a"), unarmed("no-signal", [{ kind: "time", at: "2026-12-17T12:00:00Z", met: false }, CHECKS]), ctx, NOT_INTERACTIVE);
  assert.match(two.line ?? "", /^Waiting on checks: build, lint \+1 more, but nothing will wake it$/);
  const long = sessionWait(task("a"), unarmed("no-signal", [{ ...CHECKS, checks: Array.from({ length: 40 }, (_, i) => `check-${i}`) }]), ctx, NOT_INTERACTIVE);
  assert.ok((long.line ?? "").endsWith(", but nothing will wake it"), long.line);
  assert.ok([...(long.line ?? "")].length <= 120, `${[...(long.line ?? "")].length} code points`);
});

test("a mode read that can't tell, or failed, reads can't tell and keeps the harness mark", () => {
  for (const mode of [UNREADABLE, FAILED]) {
    const w = sessionWait(task("a"), unarmed("none-declared"), ctx, mode);
    assert.equal(w.kind, "cant_tell");
    assert.equal(w.mark, undefined, "the harness mark stays");
    assert.equal(w.line, CANT_TELL);
  }
});

test("a koto with the wait read but no mode read makes every unarmed stop can't tell, never Unarmed", () => {
  // The mode run exits 2 on such a koto, which the core maps to unreadable.
  for (const read of [unarmed("none-declared"), unarmed("no-signal"), unarmed("all-met", [{ ...CHECKS, met: true }]), unarmed("no-signal", [], { wait: null })]) {
    const w = sessionWait(task("a"), read, ctx, UNREADABLE);
    assert.equal(w.kind, "cant_tell");
    assert.notEqual(w.mark, "unarmed");
  }
});

test("before the first mode answer, and for a not_asked one, the stop stays pending", () => {
  assert.deepEqual(sessionWait(task("a"), unarmed("none-declared"), ctx), { kind: "pending" });
  assert.deepEqual(sessionWait(task("a"), unarmed("none-declared"), ctx, { state: "read", doc: { status: "not_asked" } }), { kind: "pending" });
});

test("an armed wait, a hold and a session that isn't stopped never take the mode answer", () => {
  assert.equal(sessionWait(task("a"), unarmed("koto", [CHECKS], { armed: true }), ctx, NOT_INTERACTIVE).kind, "other");
  assert.equal(sessionWait(task("a", { mark: "working" }), unarmed("none-declared"), ctx, NOT_INTERACTIVE).kind, "none");
  assert.equal(sessionWait(task("a", { mark: "waiting", wait: { kind: "permission", card: true } }), unarmed("none-declared"), ctx, NOT_INTERACTIVE).kind, "hold");
});

test("only a session at its turn with no hold whose wait answer is ok with nothing armed gets a mode read", () => {
  const ended: WaitRead = unarmed("no-signal", [CHECKS], { armed: true, wait: { recorded_at: "2026-12-17T09:55:00Z", activity_hook: "seen", items: [CHECKS], ended_at: "2026-12-17T09:58:00Z" } });
  const none: WaitRead = unarmed("none-declared", [], { armed: true, wait: null });
  const armed: WaitRead = unarmed("koto", [CHECKS], { armed: true });
  assert.equal(needsMode(unarmed("none-declared")), true);
  assert.equal(needsMode(ended), true, "an ended wait");
  assert.equal(needsMode(none), true, "a null wait");
  assert.equal(needsMode(armed), false);
  assert.equal(needsMode({ state: "read", doc: { status: "unreadable" } }), false);
  assert.equal(needsMode({ state: "read", doc: { status: "update_koto" } }), false);
  assert.equal(needsMode({ state: "failed" }), false);
  // A wait read that failed right after an answer keeps that answer's mode
  // read going, so the stale line doesn't lose its mode for a cycle.
  assert.equal(needsMode({ state: "failed", last: unarmed("none-declared") as Extract<WaitRead, { state: "read" }> }), true);
  assert.equal(needsMode(undefined), false);

  const tasks = [
    task("unarmed"),
    task("ended"),
    task("none"),
    task("armed"),
    task("unread"),
    task("held", { mark: "waiting", wait: { kind: "permission", card: true } }),
    task("busy", { mark: "working" }),
    task("refused", { can_message: false, message_reason: "instance-gone" }),
  ];
  const waits = new Map<string, WaitRead>([
    ["unarmed", unarmed("none-declared")],
    ["ended", ended],
    ["none", none],
    ["armed", armed],
    ["held", unarmed("none-declared")],
    ["busy", unarmed("none-declared")],
    ["refused", unarmed("none-declared")],
  ]);
  assert.deepEqual(modeIds(tasks, waits), ["unarmed", "ended", "none"]);
});

test("unarmedHidden counts the hidden sessions whose wait reads Unarmed", () => {
  const tasks = [task("a"), task("b"), task("c"), task("d")];
  const waits = sessionWaits(
    tasks,
    new Map([
      ["a", unarmed("none-declared")],
      ["b", unarmed("none-declared")],
      ["c", unarmed("none-declared")],
    ]),
    ctx,
    new Map<string, ModeRead>([
      ["a", NOT_INTERACTIVE],
      ["b", INTERACTIVE],
      ["c", NOT_INTERACTIVE],
    ]),
  );
  assert.equal(unarmedHidden(["a", "b", "c", "d"], waits), 2);
  assert.equal(unarmedHidden(["b", "d"], waits), 0);
  assert.equal(unarmedHidden([], waits), 0);
});
