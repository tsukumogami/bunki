// Covers the page's side of testdata/lineage/tops.json: which session tops
// each tree (needsTops), who is in it, and which tree a need is drawn under
// (ownedNeeds). bunki-core's core/internal/lineage/tops_test.go runs the same
// cases over the watch loop's rule, so the two can't drift apart.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { arrange, needsTops, ownedNeeds, type LineageByRoot, type NeedsByTop, type RootLineage, type TreeRead } from "../src/lineage";
import type { Need, TaskEntry } from "../src/types";

interface TopsCase {
  name: string;
  sessions: { id: string; created: string | null; gone?: boolean }[];
  started: [string, string][];
  trees: { top: string; members: string[] }[];
  needs: Record<string, [string, string][]>;
  owned: Record<string, string[]>;
}

// The bundle runs from ui/.test-build, as deep as ui/test.
const { cases } = JSON.parse(readFileSync(new URL("../../testdata/lineage/tops.json", import.meta.url), "utf8")) as { cases: TopsCase[] };

function need([identity, raiser]: [string, string]): Need {
  return {
    identity,
    need_kind: "ask",
    text: identity,
    shortened: false,
    notify_text: identity,
    choices: [],
    age_seconds: 60,
    raised_by: raiser === "" ? { name: "koto's" } : { name: "koto's", task_id: raiser },
  };
}

assert.ok(cases.length > 0, "no cases");
for (const c of cases) {
  test(`tops: ${c.name}`, () => {
    const tasks = c.sessions.map((s): TaskEntry => ({ id: s.id, name: s.id, created: s.created, agent: "claude", workspace_root: "/ws", mark: s.gone ? "gone" : "working" }));
    const links = c.started.map(([id, parent]) => ({ id, parent }));
    const lineage: LineageByRoot = new Map<string, RootLineage>([["/ws", { state: "ok", links }]]);
    const needs: NeedsByTop = new Map(Object.entries(c.needs).map(([top, listed]): [string, TreeRead] => [top, { state: "ok", needs: listed.map(need), unread: false, familyUnread: false }]));
    const arranged = arrange(tasks, lineage, undefined);

    assert.deepEqual(needsTops(arranged).sort(), c.trees.map((t) => t.top).sort());
    const trees = ownedNeeds(arranged, needs);
    assert.deepEqual(trees.map((t) => ({ top: t.top.id, members: [...t.ids].sort() })), c.trees);
    const owned = Object.fromEntries(trees.filter((t) => t.needs.length > 0).map((t) => [t.top.id, t.needs.map((n) => n.identity).sort()]));
    assert.deepEqual(owned, c.owned);
  });
}
