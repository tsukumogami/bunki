// Overview's groups (groups.ts): every session once, each under the heading its
// own word belongs to, the count's sessions first, and nothing moved by a lost
// connection.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { GROUP_ORDER, groupHeadings, groupsOf, type OverviewGroup } from "../src/groups";
import { markWord, type WaitMarkValue } from "../src/Mark";
import type { NeedsByTop, Rail } from "../src/lineage";
import type { Need, TaskEntry, TaskList } from "../src/types";
import type { SessionWait } from "../src/waits";
import { allNeedsRead, answeredRail, railFor } from "./railfor";

const WS = "/work/ws";

// task is a session made `minute` minutes past ten, so a later one is listed
// first.
function task(id: string, minute: number, over: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: `2026-11-30T10:${String(minute).padStart(2, "0")}:00Z`, agent: "claude", workspace_root: WS, mark: "working", ...over };
}

function doc(...tasks: TaskEntry[]): TaskList {
  return { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks };
}

function wait(mark: WaitMarkValue): SessionWait {
  return { kind: "other", mark, line: "" };
}

function asks(id: string): Need {
  return { identity: `q-${id}`, need_kind: "ask", text: "Which?", shortened: false, notify_text: "Which?", choices: [], age_seconds: 60, raised_by: { name: `anchor-${id}`, task_id: id } };
}

function named(groups: readonly OverviewGroup[]): Record<string, string[]> {
  return Object.fromEntries(groups.map((g) => [groupHeadings[g.name], g.ids]));
}

// eight has a session in each of the eight states, the oldest first.
const eight = doc(
  task("on-you", 1, { mark: "waiting", wait: { kind: "permission", card: true } }),
  task("stuck", 2, { mark: "your_turn" }),
  task("replied", 3, { mark: "your_turn" }),
  task("working", 4),
  task("resumes", 5, { mark: "your_turn" }),
  task("ended", 6, { mark: "not_running" }),
  task("cant-tell", 7, { mark: "unknown" }),
  task("gone", 8, { mark: "gone" }),
);
const eightWaits = new Map([
  ["stuck", wait("unarmed")],
  ["resumes", wait("wait")],
]);

test("a session in each of the eight states is in its group, in the drawing's order", () => {
  const rail = answeredRail(eight, { waits: eightWaits });
  const words = eight.tasks.map((t) => markWord(t, false, rail.waits?.get(t.id)?.mark));
  assert.equal(new Set(words).size, 8, "the list has every state once");
  const groups = groupsOf(rail);
  assert.deepEqual(groups.map((g) => g.name), GROUP_ORDER);
  assert.deepEqual(Object.entries(named(groups)), [
    ["Waiting on you", ["on-you"]],
    ["In progress", ["resumes", "working"]],
    ["Replied", ["replied"]],
    ["Needs a look", ["stuck"]],
    ["Not running", ["ended"]],
    ["Can't tell or gone", ["cant-tell", "gone"]],
  ]);
});

test("every session is in one group, a child too, newest first, and an empty group is left out", () => {
  const list = doc(task("top", 1), task("child", 9), task("grandchild", 5));
  const links = [
    { id: "child", parent: "top" },
    { id: "grandchild", parent: "child" },
  ];
  const rail = railFor(list, { lineage: new Map([[WS, { state: "ok", links }]]) });
  assert.equal(rail.arranged.groups[0]?.nodes.length, 1, "the tree has one top");
  assert.deepEqual(groupsOf(rail), [{ name: "progress", ids: ["child", "grandchild", "top"] }]);
  assert.deepEqual(groupsOf(answeredRail(doc())), []);
});

test("Waiting on you holds the count's own sessions, one at work included, and a refused one that asked isn't among them", () => {
  const list = doc(task("works", 1), task("refused", 2, { can_message: false, message_reason: "instance-gone" }), task("other", 3));
  const needs: NeedsByTop = new Map([
    ...allNeedsRead(list.tasks),
    ["works", { state: "ok", needs: [asks("works"), { ...asks("works"), identity: "q2" }], unread: false, familyUnread: false }],
    ["refused", { state: "ok", needs: [asks("refused")], unread: false, familyUnread: false }],
  ]);
  const rail = answeredRail(list, { needs });
  const groups = groupsOf(rail);
  assert.deepEqual(rail.waiting.ids, ["works"]);
  assert.deepEqual([...(groups[0]?.ids ?? [])].sort(), [...rail.waiting.ids].sort());
  assert.deepEqual(named(groups), { "Waiting on you": ["works"], "In progress": ["other"], "Can't tell or gone": ["refused"] });
});

test("a refused session is gone or can't be told, whatever its wait says", () => {
  const list = doc(
    task("instance", 1, { mark: "your_turn", can_message: false, message_reason: "instance-gone" }),
    task("elsewhere", 2, { mark: "your_turn", can_message: false, message_reason: "a reason of tomorrow" }),
  );
  const waits = new Map([
    ["instance", wait("wait")],
    ["elsewhere", wait("unarmed")],
  ]);
  assert.deepEqual(named(groupsOf(answeredRail(list, { waits }))), { "Can't tell or gone": ["elsewhere", "instance"] });
});

test("with the connection lost every session stays in the group it had", () => {
  const before = groupsOf(answeredRail(eight, { waits: eightWaits }));
  const lost: Rail = answeredRail(eight, { waits: eightWaits, lost: true });
  assert.deepEqual(lost.waiting.ids, [], "the count has nobody then");
  assert.deepEqual(groupsOf(lost, before), before);
});

test("with the connection lost, a session nothing was known of can't be told, and one no longer listed is left out", () => {
  const before: OverviewGroup[] = [{ name: "replied", ids: ["removed", "known"] }];
  const lost = answeredRail(doc(task("known", 1), task("new", 2)), { lost: true });
  assert.deepEqual(groupsOf(lost, before), [
    { name: "replied", ids: ["known"] },
    { name: "unknown", ids: ["new"] },
  ]);
});

test("while connected the groups from before count for nothing", () => {
  const before: OverviewGroup[] = [{ name: "waiting", ids: ["a"] }];
  assert.deepEqual(groupsOf(answeredRail(doc(task("a", 1))), before), [{ name: "progress", ids: ["a"] }]);
});
