// Covers what a stopped session's wait read says (src/waits.ts): the kind,
// the mark and the line of each answer, every lead kind's words in lead
// order, " +N more", the 120 code point cut, the time form, harness holds,
// the can't-tell lines, and the whole wait the selected session's header
// lists. The clock and the time zone are pinned.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import type { NeedsByTop } from "../src/lineage";
import type { Need, NeedKind, TaskEntry, WaitDoc, WaitItem } from "../src/types";
import {
  CANT_TELL,
  CANT_TELL_UNCONFIRMED,
  CANT_TELL_UPDATE,
  cutLine,
  HEADER_ITEMS,
  MORE,
  LEAD_ORDER,
  sessionWait,
  sessionWaits,
  STUCK_SENTENCE,
  timeWords,
  WAIT_NEXT,
  WAIT_TASK,
  type WaitContext,
  type WaitRead,
} from "../src/waits";

// NOW is 10:00 on 17 Dec 2026 in London, where the tests read times.
const NOW = Date.parse("2026-12-17T10:00:00Z");
const ZONE = "Europe/London";

function task(id: string, extra: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: null, agent: "claude", workspace_root: "/ws", mark: "your_turn", ...extra };
}

function need(identity: string, text: string, kind: NeedKind = "ask"): Need {
  return { identity, need_kind: kind, text, shortened: false, notify_text: text, choices: [], age_seconds: 60, raised_by: { name: "anchor-a" } } as Need;
}

// needs is one tree's ok needs answer holding the needs given.
function needs(...held: Need[]): NeedsByTop {
  return new Map([["top", { state: "ok", needs: held, unread: false, familyUnread: false }]]);
}

const PORT = "a1b2c3d4-0000-4000-8000-000000000001";

const ctx: WaitContext = {
  needs: needs(need(PORT, "Pick a port")),
  names: new Map([["fix-id", "fix-docs"]]),
  now: NOW,
  timeZone: ZONE,
};

// armed is an ok answer, armed, with a wait in effect holding items.
function armed(items: WaitItem[], over: Partial<WaitDoc> = {}): WaitRead {
  return {
    state: "read",
    doc: {
      status: "ok",
      armed: true,
      reason: "koto",
      session: "anchor-a",
      wait: { recorded_at: "2026-12-17T09:55:00Z", activity_hook: "seen", items, ended_at: null },
      needs: [],
      ...over,
    },
  };
}

// line is the line a your-turn session's armed wait of items shows.
function line(items: WaitItem[], c: WaitContext = ctx): string | undefined {
  return sessionWait(task("a"), armed(items), c).line;
}

const CHECKS: WaitItem = { kind: "checks", checks: ["build", "lint"], met: "unknown" };

test("a failed read right after an answer draws that answer, marked stale, and alone reads can't tell", () => {
  const good = armed([CHECKS]);
  const fresh = sessionWait(task("a"), good, ctx);
  assert.equal(fresh.stale, undefined);
  const kept = sessionWait(task("a"), { state: "failed", last: good as Extract<WaitRead, { state: "read" }> }, ctx);
  assert.deepEqual(kept, { ...fresh, stale: true }, "the same line, items and mark, marked stale");
  assert.deepEqual(sessionWait(task("a"), { state: "failed" }, ctx), { kind: "cant_tell", line: CANT_TELL });
});

test("the header lists at most HEADER_ITEMS items and counts the rest on a +N more line", () => {
  const many: WaitItem[] = Array.from({ length: HEADER_ITEMS + 3 }, (_, i) => ({ kind: "checks", checks: [`c${i}`], met: i === 0 }));
  const items = sessionWait(task("a"), armed(many), ctx).items ?? [];
  assert.equal(items.length, HEADER_ITEMS + 1);
  assert.equal(items[HEADER_ITEMS], `+3 ${MORE}`);
  assert.ok(items.slice(0, HEADER_ITEMS).every((i) => !i.includes("(done)")), "the unmet items come first, and the met one is among those counted");
  assert.equal((sessionWait(task("a"), armed(many.slice(0, HEADER_ITEMS)), ctx).items ?? []).length, HEADER_ITEMS, "exactly HEADER_ITEMS lists them all");
});

test("each lead kind has its words", () => {
  assert.equal(line([{ kind: "need", needs: [PORT], met: false }]), "Waiting on you: Ask Pick a port");
  assert.equal(line([{ kind: "need", needs: [PORT], met: false }], { ...ctx, needs: new Map() }), CANT_TELL, "no ok needs answer holds it, so nothing says whom it waits on");
  assert.equal(
    sessionWait(task("a"), armed([{ kind: "need", needs: [PORT], met: false }], { needs: [{ identity: PORT, need_kind: "review", blocking: true }] }), { ...ctx, needs: new Map() }).line,
    CANT_TELL,
    "the wait read's own needs don't say whom it waits on either",
  );
  assert.equal(line([{ kind: "next-instruction", met: false }]), "Waiting for your next instruction");
  assert.equal(line([{ kind: "session", sessions: [{ name: "anchor-x", task: "fix-id" }], met: false }]), "Waiting on fix-docs", "the listed name");
  assert.equal(line([{ kind: "session", sessions: [{ name: "anchor-x" }], met: false }]), "Waiting on anchor-x", "koto's name when it isn't listed");
  assert.equal(line([{ kind: "session", sessions: [{ name: "a" }, { name: "b" }, { name: "c" }], met: false }]), "Waiting on 3 sessions");
  assert.equal(line([CHECKS]), "Waiting on checks: build, lint");
  assert.equal(line([{ kind: "task", task: "t1", met: false }]), "Waiting on a background task");
  assert.equal(line([{ kind: "event", event: "deploy-done", met: false }]), "Waiting on: deploy-done");
  assert.equal(line([{ kind: "webhook", met: false }]), "Waiting on: webhook");
  assert.equal(WAIT_NEXT, "Waiting for your next instruction");
  assert.equal(WAIT_TASK, "Waiting on a background task");
});

test("the sentence says what a session asks or what it goes on after, and a vague or unknown reason has none", () => {
  const said = (items: WaitItem[], over: Partial<WaitDoc> = {}, c: WaitContext = ctx) => sessionWait(task("a"), armed(items, over), c).sentence;
  const asks = (kind: NeedKind) => said([{ kind: "need", needs: [PORT], met: false }], {}, { ...ctx, needs: needs(need(PORT, "Pick a port", kind)) });
  assert.deepEqual((["ask", "action", "check", "review"] as const).map(asks), ["Asks you a question.", "Asks you to do something.", "Asks you to check something.", "Asks you for a review."]);
  const unread = { ...ctx, needs: new Map() };
  assert.equal(said([{ kind: "need", needs: [PORT], met: false }], { needs: [{ identity: PORT, need_kind: "review", blocking: true }] }, unread), undefined, "no needs answer says it's the person's");
  assert.equal(said([{ kind: "need", needs: [PORT], met: false }], {}, unread), undefined, "no answer says its kind");

  const cases: [WaitItem, string | undefined][] = [
    [{ kind: "time", at: "2026-12-17T22:45:00Z", met: false }, "Goes on by itself at 22:45."],
    [{ kind: "time", at: "2026-12-18T14:30:00Z", met: false }, "Goes on by itself on 18 Dec at 14:30."],
    [{ kind: "time", met: false }, undefined],
    [{ kind: "session", sessions: [{ name: "anchor-x", task: "fix-id" }], met: false }, "Goes on by itself when fix-docs finishes."],
    [{ kind: "session", sessions: [{ name: "a" }, { name: "b" }, { name: "c" }], met: false }, "Goes on by itself when 3 sessions finish."],
    [CHECKS, "Goes on by itself when the checks finish."],
    [{ kind: "task", task: "t1", met: false }, "Goes on by itself when background work finishes."],
    [{ kind: "event", event: "deploy-done", met: false }, undefined],
    [{ kind: "webhook", met: false }, undefined],
  ];
  for (const [item, sentence] of cases) {
    assert.equal(said([item]), sentence, JSON.stringify(item));
  }
  // koto wakes a session for each item it waits on, so with two nothing says
  // which one it goes on after. A met one is no longer waited on.
  const time: WaitItem = { kind: "time", at: "2026-12-17T22:45:00Z", met: false };
  assert.equal(said([CHECKS, time]), undefined);
  assert.equal(said([{ ...CHECKS, met: true }, time]), "Goes on by itself at 22:45.");
  assert.equal(said([{ kind: "next-instruction", met: false }]), undefined);
});

test("a harness hold's sentence names what it asks, and a stop with nothing to wake it says so", () => {
  const hold = (kind: string, tagged: string[] = []) =>
    sessionWait(task("a", { mark: "waiting", wait: { kind, card: false } as NonNullable<TaskEntry["wait"]>, dialog_needs: tagged }), undefined, ctx).sentence;
  assert.deepEqual(["permission", "question", "dialog", "another"].map((k) => hold(k)), [
    "Asks for permission.",
    "Asks you a question.",
    "Shows a dialog that waits for your answer.",
    undefined,
  ]);
  assert.equal(hold("dialog", [PORT]), "Asks you a question.", "the tagged question's own kind");
  const stopped: WaitRead = { state: "read", doc: { status: "ok", armed: false, wait: null, needs: [] } as unknown as WaitDoc };
  const modes = new Map([["a", { state: "read" as const, doc: { status: "not_interactive" as const } }]]);
  assert.equal(sessionWaits([task("a")], new Map([["a", stopped]]), ctx, modes as never).get("a")?.sentence, STUCK_SENTENCE);
});

test("a time reads HH:MM today and D Mon HH:MM on another day, in the viewer's zone", () => {
  assert.equal(line([{ kind: "time", at: "2026-12-17T14:30:00Z", met: false }]), "Waiting until 14:30");
  assert.equal(line([{ kind: "time", at: "2026-12-18T14:30:00Z", met: false }]), "Waiting until 18 Dec 14:30");
  // The zone decides the hour and the day: 19:30 UTC is 14:30 in New York,
  // and 03:00 UTC on the 18th is still the 17th there.
  assert.equal(timeWords("2026-12-17T19:30:00Z", NOW, "America/New_York"), "14:30");
  assert.equal(timeWords("2026-12-18T03:00:00Z", NOW, "America/New_York"), "22:00");
  assert.equal(timeWords("2026-12-18T03:00:00Z", NOW, ZONE), "18 Dec 03:00");
  assert.equal(timeWords("2026-01-02T08:05:00Z", NOW, ZONE), "2 Jan 08:05");
  assert.equal(timeWords("soon", NOW, ZONE), "soon", "a time the page can't read shows as koto gave it");
});

test("the lead follows the kind order, whatever koto's order, and +N more counts the other unmet items", () => {
  const all: WaitItem[] = [
    { kind: "webhook", met: false },
    { kind: "event", event: "deploy-done", met: false },
    { kind: "time", at: "2026-12-17T14:30:00Z", met: false },
    { kind: "task", task: "t1", met: false },
    CHECKS,
    { kind: "session", sessions: [{ name: "anchor-x", task: "fix-id" }], met: false },
    { kind: "next-instruction", met: false },
    { kind: "need", needs: [PORT], met: false },
  ];
  const leads = ["Waiting on you: Ask Pick a port", WAIT_NEXT, "Waiting on fix-docs", "Waiting on checks: build, lint", WAIT_TASK, "Waiting until 14:30", "Waiting on: deploy-done", "Waiting on: webhook"];
  assert.deepEqual(LEAD_ORDER, ["need", "next-instruction", "session", "checks", "task", "time", "event"]);
  // Taking the lead away each time shows the next one in the order.
  for (let i = 0; i < leads.length; i++) {
    const left = all.slice(0, all.length - i);
    const more = left.length - 1;
    assert.equal(line(left), more > 0 ? `${leads[i]} +${more} more` : leads[i], `with ${left.length} items`);
  }
  // Two kinds bunki doesn't know keep koto's order.
  assert.equal(line([{ kind: "zeta", met: false }, { kind: "alpha", met: false }]), "Waiting on: zeta +1 more");
});

test("met true is skipped, met unknown counts as unmet", () => {
  assert.equal(line([{ ...CHECKS, met: true }, { kind: "task", task: "t", met: "unknown" }, { kind: "event", event: "e", met: false }, { kind: "time", at: "x", met: false }]), `${WAIT_TASK} +2 more`);
  assert.equal(line([{ kind: "need", needs: [PORT], met: true }, CHECKS]), "Waiting on checks: build, lint");
});

test("a need item naming three needs reads its first open one, and the others don't count toward +N more", () => {
  const first = "a1b2c3d4-0000-4000-8000-000000000009";
  const third = "a1b2c3d4-0000-4000-8000-000000000003";
  const c = { ...ctx, needs: needs(need(PORT, "Pick a port"), need(third, "Name the branch", "check")) };
  assert.equal(line([{ kind: "need", needs: [first, PORT, third], met: false }], c), "Waiting on you: Ask Pick a port");
  assert.equal(line([{ kind: "need", needs: [first, PORT, third], met: false }, CHECKS], c), "Waiting on you: Ask Pick a port +1 more");
});

test("a line past 120 code points is cut to exactly 120 ending ..., never inside an escape", () => {
  const long = line([{ kind: "checks", checks: ["c".repeat(300)], met: false }]) ?? "";
  assert.equal([...long].length, 120);
  assert.ok(long.endsWith("..."));
  assert.ok(long.startsWith("Waiting on checks: ccc"));
  // A run of emoji counts code points, not UTF-16 units.
  const emoji = line([{ kind: "event", event: "\u{1F600}".repeat(200), met: false }]) ?? "";
  assert.equal([...emoji].length, 120);
  assert.ok(emoji.endsWith("\u{1F600}..."));
  // An escape that would straddle the cut is dropped whole.
  for (let pad = 110; pad <= 118; pad++) {
    const text = "x".repeat(pad) + "\\u202e" + "y".repeat(20);
    const cut = cutLine(text);
    assert.ok([...cut].length <= 120 && cut.endsWith("..."), `${pad}: ${cut}`);
    // What's kept before the ... is the x's up to the room, then the whole
    // escape or none of it: never a piece.
    const kept = cut.slice(0, -3);
    const xs = "x".repeat(Math.min(pad, 117));
    assert.ok(kept === xs || kept.startsWith(xs + "\\u202e"), `${pad}: the escape is whole or gone: ${cut}`);
  }
  assert.equal(cutLine("x".repeat(115) + "\\u202e" + "y"), "x".repeat(115) + "...", "the escape straddling 117 is dropped");
  assert.equal(cutLine("x".repeat(120)), "x".repeat(120), "120 code points stay whole");
  assert.equal(cutLine("x".repeat(121)), "x".repeat(117) + "...");
  assert.equal(cutLine("x".repeat(111) + "\\U0001f600" + "y".repeat(10)), "x".repeat(111) + "...", "a long escape too");
});

test("the mark follows the lead: need is Waiting on you, next instruction Replied, any other armed lead Will resume", () => {
  const kind = (items: WaitItem[]) => {
    const w = sessionWait(task("a"), armed(items), ctx);
    return [w.kind, w.mark];
  };
  assert.deepEqual(kind([{ kind: "need", needs: [PORT], met: false }]), ["need", "waiting"]);
  assert.deepEqual(kind([{ kind: "next-instruction", met: false }]), ["next", "your_turn"]);
  for (const item of [
    { kind: "session", sessions: [{ name: "x" }], met: false },
    CHECKS,
    { kind: "task", task: "t", met: false },
    { kind: "time", at: "2026-12-17T14:30:00Z", met: false },
    { kind: "event", event: "e", met: false },
    { kind: "webhook", met: false },
  ] as WaitItem[]) {
    assert.deepEqual(kind([item]), ["other", "wait"], item.kind);
  }
});

test("a harness hold keeps Waiting on you whatever its wait answer says, with the tagged need's line or the hold's words", () => {
  const held = (kind: "permission" | "question" | "dialog", over: Partial<TaskEntry> = {}) => task("h", { mark: "waiting", wait: { kind, card: false }, ...over });
  for (const read of [armed([CHECKS]), { state: "read", doc: { status: "update_koto" } }, { state: "read", doc: { status: "unreadable" } }, { state: "failed" }, undefined] as (WaitRead | undefined)[]) {
    assert.deepEqual(sessionWait(held("question", { dialog_needs: [PORT] }), read, ctx), { kind: "hold", mark: "waiting", line: "Waiting on you: Ask Pick a port", sentence: "Asks you a question." });
    assert.deepEqual(sessionWait(held("permission"), read, ctx), { kind: "hold", mark: "waiting", line: "Permission prompt", sentence: "Asks for permission." });
    assert.deepEqual(sessionWait(held("question"), read, ctx), { kind: "hold", mark: "waiting", line: "Question", sentence: "Asks you a question." });
    assert.deepEqual(sessionWait(held("dialog"), read, ctx), { kind: "hold", mark: "waiting", line: "Dialog", sentence: "Shows a dialog that waits for your answer." });
  }
  // A tag naming a need no ok needs answer holds reads the hold's words.
  assert.equal(sessionWait(held("question", { dialog_needs: ["a1b2c3d4-0000-4000-8000-00000000000f"] }), armed([CHECKS]), ctx).line, "Question");
});

test("a read that can't tell keeps the harness mark with its line", () => {
  const t = task("a");
  const said = (read: WaitRead | undefined) => sessionWait(t, read, ctx);
  assert.deepEqual(said({ state: "read", doc: { status: "update_koto" } }), { kind: "cant_tell", line: CANT_TELL_UPDATE });
  assert.deepEqual(said({ state: "read", doc: { status: "unreadable" } }), { kind: "cant_tell", line: CANT_TELL });
  assert.deepEqual(said({ state: "read", doc: { status: "unconfirmed" } }), { kind: "cant_tell", line: CANT_TELL_UNCONFIRMED });
  assert.deepEqual(said({ state: "failed" }), { kind: "cant_tell", line: CANT_TELL }, "a failed request");
  assert.deepEqual(said(armed([{ ...CHECKS, met: true }])), { kind: "cant_tell", line: CANT_TELL }, "armed with no unmet item");
  assert.equal(CANT_TELL_UPDATE, "Can't tell what it waits for. Update koto to read it.");
  assert.equal(CANT_TELL_UNCONFIRMED, "Can't tell what it waits for (its record can't be confirmed)");
});

test("an unarmed, null or ended wait, or no answer yet, is pending: the harness mark and no line", () => {
  const t = task("a");
  const read = armed([CHECKS]);
  const doc = read.state === "read" ? read.doc : assert.fail();
  const wait = doc.wait ?? assert.fail();
  for (const [name, r] of [
    ["no answer yet", undefined],
    ["unarmed", { state: "read", doc: { ...doc, armed: false } }],
    ["wait null", { state: "read", doc: { ...doc, wait: null } }],
    ["ended", { state: "read", doc: { ...doc, wait: { ...wait, ended_at: "2026-12-17T09:58:00Z" } } }],
    ["ended and unseen", { state: "read", doc: { ...doc, wait: { ...wait, activity_hook: "unseen", ended_at: "2026-12-17T09:58:00Z" } } }],
  ] as [string, WaitRead | undefined][]) {
    assert.deepEqual(sessionWait(t, r, ctx), { kind: "pending" }, name);
  }
});

test("a Working, not running, gone, refused or lost session has no wait, whatever answer the page holds", () => {
  const read = armed([CHECKS]);
  for (const t of [task("a", { mark: "working" }), task("a", { mark: "not_running" }), task("a", { mark: "gone" }), task("a", { can_message: false, message_reason: "instance-gone" })]) {
    assert.deepEqual(sessionWait(t, read, ctx), { kind: "none" }, JSON.stringify(t));
  }
  assert.deepEqual(sessionWait(task("a"), read, { ...ctx, lost: true }), { kind: "none" }, "lost");
  assert.deepEqual(sessionWait(task("a"), { state: "read", doc: { status: "not_stopped" } }, ctx), { kind: "none" }, "the core no longer reads it as stopped");
});

test("the whole wait lists unmet items, then met ones ending (done), each in lead order, then Recorded and its age", () => {
  const w = sessionWait(
    task("a"),
    armed([
      { kind: "event", event: "deploy-done", met: true },
      { kind: "task", task: "t", met: false },
      { ...CHECKS, met: true },
      { kind: "need", needs: [PORT], met: "unknown" },
    ]),
    ctx,
  );
  assert.deepEqual(w.items, ["Waiting on you: Ask Pick a port", WAIT_TASK, "Waiting on checks: build, lint (done)", "Waiting on: deploy-done (done)"]);
  assert.equal(w.recorded, "Recorded 5m");
  assert.equal(w.line, `Waiting on you: Ask Pick a port +1 more`);
});

test("sessionWaits says each listed session's wait by id", () => {
  const tasks = [task("a"), task("b", { mark: "working" }), task("c")];
  const got = sessionWaits(tasks, new Map([["a", armed([CHECKS])], ["b", armed([CHECKS])]]), ctx);
  assert.deepEqual([...got.keys()], ["a", "b", "c"]);
  assert.equal(got.get("a")?.line, "Waiting on checks: build, lint");
  assert.deepEqual(got.get("b"), { kind: "none" });
  assert.deepEqual(got.get("c"), { kind: "pending" });
});
