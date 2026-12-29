// The rail's list: the count of what waits on the person, then every listed
// session once, as a tree per workspace or one flat run, and the control
// that chooses between the two. The list is rendered into a fake DOM (see
// dom.ts); lineage.test.tsx covers when the page asks for lineage and what
// each answer does.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { act, type ReactElement } from "react";
import { readStylesheet, type CssNode } from "../scripts/css.mjs";
import { CREDENTIAL_KEY, type Fetch } from "../src/api";
import { App } from "../src/App";
import { withNeeds } from "./needsfake";
import { BAND_EMPTY, BAND_HEADING } from "../src/Band";
import {
  age,
  arrange,
  goneLast,
  needsBand,
  newestFirst,
  workspaceName,
  workspaceNames,
  type Arranged,
  type LineageByRoot,
  type NeedsBand,
  type Placed,
  type RootLineage,
  type TreeNode,
} from "../src/lineage";
import { RAIL_VIEW_KEY, storedRailView, type RailView, type RailViewStore } from "../src/railView";
import { MAX_NESTING, toggleLabel, TREE_UNREADABLE } from "../src/SessionTree";
import { HELD_UNREADABLE, LOST, TaskList } from "../src/TaskList";
import type { DispatchRole, LineageLink, TaskEntry, TaskList as TaskListDoc, Workspaces } from "../src/types";
import { QUESTIONS_READING } from "../src/waitingCount";
import { WaitingCount } from "../src/WaitingScreen";
import { STALE_TITLE, WAITING_ON_YOU, type SessionWaits } from "../src/waits";
import { answered } from "./answered";
import { Overview } from "./homeview";
import { allNeedsRead, railFor } from "./railfor";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const WS = "/work/ws";
const OTHER = "/work/other";
const NOW = Date.parse("2026-12-01T12:00:00Z");
const SECOND = 1000;
const MINUTE = 60 * SECOND;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

// ago is the time ms before NOW, as the list writes times.
function ago(ms: number): string {
  return new Date(NOW - ms).toISOString();
}

function task(id: string, over: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: ago(HOUR), agent: "claude", workspace_root: WS, mark: "working", ...over };
}

function doc(tasks: TaskEntry[], over: Partial<TaskListDoc> = {}): TaskListDoc {
  return { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks, ...over };
}

function link(id: string, parent: string): LineageLink {
  return { id, parent };
}

function lineage(...entries: [string, RootLineage][]): LineageByRoot {
  return new Map(entries);
}

function links(...l: LineageLink[]): RootLineage {
  return { state: "ok", links: l };
}

const NAMES = new Map([
  [WS, "tsuku"],
  [OTHER, "koto"],
]);

function kids(e: FakeElement, tag: string): FakeElement[] {
  return e.childNodes.filter((n): n is FakeElement => n instanceof FakeElement && n.localName === tag);
}

function byClass(root: FakeElement, name: string): FakeElement[] {
  return elements(root).filter((e) => e.hasClass(name));
}

function one(found: FakeElement[], what: string): FakeElement {
  assert.equal(found.length, 1, `one ${what}`);
  return found[0] as FakeElement;
}

// part is the text of the first element inside e with this class, or null
// when it has none.
function part(e: FakeElement, name: string): string | null {
  const found = elements(e).filter((c) => c !== e && c.hasClass(name));
  return found.length === 0 ? null : (found[0] as FakeElement).textContent;
}

// itemOf is the list item a row is drawn in: the row sits in the item's node,
// beside its collapse toggle.
function itemOf(r: FakeElement): FakeElement {
  const node = r.parentNode as FakeElement;
  assert.ok(node.hasClass("tree-node"), "a row sits in its item's node");
  return node.parentNode as FakeElement;
}

// rows are the sessions' buttons in the list, in the order drawn.
function rows(root: FakeElement): FakeElement[] {
  return elements(root).filter((e) => e.localName === "button" && e.hasClass("task"));
}

function rowNames(root: FakeElement): string[] {
  return rows(root).map((r) => part(r, "task-name") ?? "");
}

// said is what a screen reader hears of a row after its name and state, which is
// what its card says too (rowcard.test.tsx).
function said(r: FakeElement): string {
  assert.equal(r.getAttribute("title"), null, "a row has no title beside its card");
  return r.getAttribute("aria-description") ?? "";
}

function row(root: FakeElement, name: string): FakeElement {
  return one(
    rows(root).filter((r) => part(r, "task-name") === name),
    `row for ${name}`,
  );
}

function overviewOf(root: FakeElement): FakeElement {
  return one(byClass(root, "overview"), "Overview");
}

// count is the number over the list, null when it draws none.
function count(root: FakeElement): string | null {
  return part(one(byClass(root, "rail-waiting"), "count"), "rail-count");
}

// entries are Overview's entries beside the list, and entryNames their names, of
// one group when its heading is given.
function entries(root: FakeElement): FakeElement[] {
  return byClass(overviewOf(root), "overview-entry");
}

function entryNames(root: FakeElement, heading?: string): string[] {
  const names: string[] = [];
  let under = "";
  for (const e of elements(one(byClass(overviewOf(root), "overview-groups"), "groups"))) {
    if (e.localName === "h3") {
      under = e.textContent;
    } else if (e.hasClass("overview-name") && (heading === undefined || heading === under)) {
      names.push(e.textContent.replace(/ \(.*\)$/, ""));
    }
  }
  return names;
}

function groups(root: FakeElement): FakeElement[] {
  return elements(root).filter((e) => e.localName === "section" && e.hasClass("tree-group"));
}

// drawn writes each group as "name: row[child[grandchild], child], row".
function drawn(root: FakeElement): string[] {
  const item = (li: FakeElement): string => {
    // The row sits beside its collapse toggle, when it has one.
    const node = one(
      kids(li, "div").filter((d) => d.hasClass("tree-node")),
      "node per item",
    );
    const name =
      part(
        one(
          kids(node, "button").filter((b) => b.hasClass("task")),
          "button per row",
        ),
        "task-name",
      ) ?? "";
    const nested = kids(li, "ul");
    return nested.length === 0 ? name : `${name}[${nested.flatMap((ul) => kids(ul, "li").map(item)).join(", ")}]`;
  };
  return groups(root).map((g) => {
    const list = one(kids(g, "ul"), "list per group");
    return `${g.getAttribute("aria-label")}: ${kids(list, "li").map(item).join(", ")}`;
  });
}

// depth counts the lists e sits in.
function depth(e: FakeElement): number {
  let n = 0;
  for (let p = e.parentNode; p !== null; p = p.parentNode) {
    if (p instanceof FakeElement && p.localName === "ul") {
      n++;
    }
  }
  return n;
}

function control(root: FakeElement, label: RailView): FakeElement {
  const word = label === "tree" ? "Tree" : "Flat";
  return one(
    elements(root).filter((e) => e.localName === "button" && e.textContent === word),
    `${word} control`,
  );
}

async function click(el: FakeElement): Promise<void> {
  await act(async () => {
    el.dispatchEvent(new FakeEvent("click"));
  });
}

// mounted draws ui into the fake DOM and hands its container to body.
async function mounted(ui: ReactElement, body: (root: FakeElement, redraw: (next: ReactElement) => Promise<void>) => Promise<void>) {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(ui);
  });
  try {
    await body(container, async (next) => {
      await act(async () => {
        root.render(next);
      });
    });
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
}

interface ListProps {
  selected?: string | null;
  lost?: boolean;
  lineage?: LineageByRoot;
  names?: ReadonlyMap<string, string>;
  viewStore?: RailViewStore;
  onSelect?: (id: string) => void;
  waits?: SessionWaits;
}

// listOf is the list with the count over it and, beside it, Overview drawn from
// the same rail, so a test sees both say the same.
function listOf(list: TaskListDoc | null, props: ListProps = {}): ReactElement {
  const lost = props.lost ?? false;
  const onSelect = props.onSelect ?? (() => {});
  const rail = railFor(list, { lineage: props.lineage ?? answered(list), names: props.names ?? NAMES, lost });
  return (
    <>
      <WaitingCount waiting={rail.waiting} lost={lost} current={false} onOpen={() => {}} />
      <TaskList
        list={list}
        selected={props.selected ?? null}
        failed={false}
        lost={lost}
        onSelect={onSelect}
        rail={rail}
        viewStore={props.viewStore}
        waits={props.waits}
        now={NOW}
      />
      <main>
        <Overview list={list} rail={rail} onSelect={onSelect} now={NOW} />
      </main>
    </>
  );
}

// memory is storage that keeps what it's given, like localStorage.
function memory(start: Record<string, string> = {}): Pick<Storage, "getItem" | "setItem"> & { held: Map<string, string> } {
  const held = new Map(Object.entries(start));
  return {
    held,
    getItem: (key) => held.get(key) ?? null,
    setItem: (key, value) => {
      held.set(key, value);
    },
  };
}

// The count is of sessions that wait, not of those at their turn.
test("the parentless Waiting sessions are counted and listed newest first", async () => {
  const asks = { mark: "waiting" as const, wait: { kind: "question" as const, card: false } };
  const tasks = [
    task("old", { ...asks, created: ago(2 * DAY) }),
    task("busy"),
    task("new", { ...asks, created: ago(9 * MINUTE), workspace_root: OTHER }),
    task("mid", { ...asks, created: ago(3 * HOUR) }),
  ];
  const picked: string[] = [];
  await mounted(listOf(doc(tasks), { onSelect: (id) => picked.push(id) }), async (root) => {
    assert.equal(count(root), "3");

    assert.deepEqual(entryNames(root, WAITING_ON_YOU), ["new", "mid", "old"]);
    for (const e of entries(root).slice(0, 3)) {
      assert.equal(one(byClass(e, "mark-asks"), "Waiting mark").localName, "span");
    }

    await click(entries(root)[1] as FakeElement);
    assert.deepEqual(picked, ["mid"], "clicking an entry selects its session");
  });
});

test("a session at its turn isn't counted", async () => {
  const tasks = [
    task("turn", { mark: "your_turn", created: ago(MINUTE) }),
    task("asks", { mark: "waiting", created: ago(DAY), wait: { kind: "dialog", card: false } }),
  ];
  await mounted(listOf(doc(tasks)), async (root) => {
    assert.deepEqual([entryNames(root, WAITING_ON_YOU), entryNames(root, "Replied")], [["asks"], ["turn"]]);
    assert.equal(count(root), "1");
  });
  await mounted(listOf(doc([tasks[0] as TaskEntry])), async (root) => {
    assert.equal(count(root), null, "nothing counted");
  });
});

test("with nothing waiting the count has no number, and its name says so", async () => {
  await mounted(listOf(doc([task("busy"), task("off", { mark: "not_running" })])), async (root) => {
    const button = one(byClass(root, "rail-waiting"), "count");
    assert.equal(button.textContent, BAND_HEADING, "the words stay, with no number");
    assert.equal(button.getAttribute("aria-label"), "Waiting on you: No sessions.");
    assert.deepEqual(entryNames(root, WAITING_ON_YOU), []);
    assert.equal(BAND_EMPTY, "Nothing on this computer is waiting on you.");
    assert.equal(BAND_HEADING, "Waiting on you");
  });
});

test("every session has one row and one entry, a child and one that can't take messages too", async () => {
  const tasks = [
    task("parent", { mark: "working" }),
    task("child", { mark: "your_turn" }),
    task("alone", { mark: "your_turn" }),
    task("refused", { mark: "your_turn", can_message: false, message_reason: "instance-gone" }),
  ];
  await mounted(listOf(doc(tasks), { lineage: lineage([WS, links(link("child", "parent"))]) }), async (root) => {
    assert.deepEqual(entryNames(root).sort(), ["alone", "child", "parent", "refused"]);
    assert.deepEqual([entryNames(root, "Replied"), entryNames(root, "Can't tell or gone")], [["alone", "child"], ["refused"]]);
    assert.equal(count(root), null, "a session at its turn isn't counted");

    assert.deepEqual(rowNames(root).sort(), ["alone", "child", "parent", "refused"], "every session has one row below");
    assert.equal(part(row(root, "child"), "state-word"), "Replied", "the child shows once, below, at its turn");
    assert.equal(part(row(root, "alone"), "state-word"), "Replied", "and so does the parentless one");
    assert.equal(part(row(root, "refused"), "state-word"), "Session gone", "the refused one shows that it's gone in its row");
    // Created together, so they go by id.
    assert.deepEqual(drawn(root), ["tsuku: alone, parent[child], refused"]);
  });
});

// bandSessions are the sessions the band draws an entry for when nothing
// but harness waits is in it.
function bandSessions(band: NeedsBand): Placed[] {
  return band.trees.flatMap((t) => t.items.flatMap((i) => (i.kind === "wait" ? [i.entry] : [])));
}

// banded is what the band draws an entry for, from arrange and needsBand
// with every needs read answered and holding no need.
function banded(a: Arranged): string[] {
  return bandSessions(needsBand(a, allNeedsRead([...a.placed.values()].map((p) => p.task)))).map((p) => p.task.id);
}

test("needsBand is the one rule for the band, and arrange gives the working count", () => {
  const tasks = [
    task("w1"),
    task("w2", { workspace_root: OTHER }),
    task("w-gone", { can_message: false }),
    task("turn", { mark: "your_turn", created: ago(MINUTE) }),
    task("turn-2", { mark: "your_turn", created: ago(SECOND), workspace_root: OTHER }),
    task("turn-refused", { mark: "your_turn", can_message: false }),
    task("off", { mark: "not_running" }),
  ];
  const got = arrange(tasks, undefined, NAMES);
  const band = needsBand(got, allNeedsRead(tasks));
  assert.deepEqual(band.trees, []);
  assert.equal(band.count, 0);
  assert.equal(got.working, 2, "a session that can't take messages doesn't read Working");

  const lost = arrange(tasks, undefined, NAMES, true);
  assert.deepEqual(
    needsBand(lost, allNeedsRead(tasks)),
    { trees: [], count: 0, state: "lost", listShort: false, counted: false, empty: false, troubles: [] },
    "while the connection is lost nobody can tell what waits, so it's never empty",
  );
  assert.equal(lost.working, null);
  assert.equal(lost.flat.length, tasks.length);
});

// The trees come newest first by their top session.
test("a session marked Waiting is listed and counted whatever dispatched it, once, with its mark", async () => {
  const tasks = [
    task("parent", { mark: "working", created: ago(3 * HOUR) }),
    task("asks", { mark: "waiting", created: ago(9 * MINUTE), wait: { kind: "permission", card: true } }),
    task("turn-under", { mark: "your_turn", created: ago(MINUTE) }),
    task("questions", { mark: "waiting", created: ago(2 * DAY), workspace_root: OTHER, wait: { kind: "question", card: false } }),
    task("alone", { mark: "your_turn", created: ago(3 * HOUR), workspace_root: OTHER }),
    task("refused", { mark: "waiting", can_message: false, message_reason: "instance-gone" }),
  ];
  const tree = lineage([WS, links(link("asks", "parent"), link("turn-under", "parent"), link("refused", "parent"))], [OTHER, links()]);

  const got = arrange(tasks, tree, NAMES);
  assert.deepEqual(
    banded(got),
    ["asks", "questions"],
    "the parent's tree with its Waiting child, then the parentless Waiting one's",
  );

  for (const view of ["tree", "flat"] as const) {
    await mounted(listOf(doc(tasks), { lineage: tree, viewStore: { get: () => view, set: () => {} } }), async (root) => {
      assert.deepEqual(entryNames(root, WAITING_ON_YOU), ["asks", "questions"], view);
      assert.deepEqual(entryNames(root, "Replied"), ["turn-under", "alone"], view);
      assert.equal(count(root), "2", `${view}: each waiting session is counted once`);
      const marks = entries(root).map((e) => one(byClass(e, "mark"), "mark per entry"));
      assert.deepEqual(
        marks.map((m) => m.hasClass("mark-asks")),
        [true, true, false, false, false, false],
        `${view}: a Waiting entry shows the Waiting mark`,
      );
      assert.equal(byClass(marks[0] as FakeElement, "mark-gold").length, 1, "the gold diamond");

      // In the list every session has exactly one row, the Waiting
      // ones with the same mark and word.
      assert.deepEqual(rowNames(root).sort(), ["alone", "asks", "parent", "questions", "refused", "turn-under"], view);
      assert.equal(part(row(root, "asks"), "state-word"), "Waiting on you", view);
      assert.equal(one(byClass(row(root, "asks"), "mark").filter((e) => e.hasClass("mark-asks")), "Waiting mark in the row").localName, "span");
      assert.equal(part(row(root, "questions"), "state-word"), "Waiting on you", view);
      assert.equal(part(row(root, "turn-under"), "state-word"), "Replied", `${view}: at its turn under a parent, below only`);
      assert.equal(part(row(root, "refused"), "state-word"), "Session gone", `${view}: a refused Waiting session reads its refusal`);
      assert.equal(byClass(row(root, "refused"), "mark-asks").length, 0);

      // No heading counts what waits.
      const counts = elements(root).filter((e) => e.localName === "h2" && /\d/.test(e.textContent));
      assert.deepEqual(counts.map((e) => e.textContent), [], `${view}: a heading holds a count`);
      assert.equal(byClass(root, "waiting-count").length, 0);
    });
  }

  await mounted(listOf(doc(tasks), { lineage: tree }), async (root) => {
    assert.deepEqual(drawn(root), ["tsuku: parent[turn-under, asks, refused]", "koto: alone, questions"]);
  });

  // While the connection is lost nothing is known to wait, Waiting included.
  assert.deepEqual(banded(arrange(tasks, tree, NAMES, true)), []);
});

test("the tree groups sessions by workspace and nests each under the session that dispatched it", async () => {
  const tasks = [
    task("A", { created: ago(3 * HOUR) }),
    task("B", { created: ago(2 * HOUR) }),
    task("C", { created: ago(HOUR) }),
    task("older", { created: ago(5 * HOUR) }),
    task("newer", { created: ago(MINUTE) }),
    task("undated", { created: null }),
    task("B-old", { created: ago(2 * DAY) }),
    task("B-new", { created: ago(30 * MINUTE) }),
    task("k1", { workspace_root: OTHER, created: ago(HOUR) }),
    task("k2", { workspace_root: OTHER, created: ago(MINUTE) }),
    task("stray", { workspace_root: "/somewhere/else/unnamed/" }),
  ];
  const tree = lineage([WS, links(link("B", "A"), link("C", "B"), link("B-old", "A"), link("B-new", "A"))], [OTHER, links()]);
  await mounted(listOf(doc(tasks), { lineage: tree }), async (root) => {
    const heading = elements(root).filter((e) => e.localName === "h2" && e.textContent === "Sessions");
    assert.equal(heading.length, 1, "the tree sits under the heading Sessions");
    assert.deepEqual(drawn(root), [
      "tsuku: newer, A[B-new, B[C], B-old], older, undated",
      "koto: k2, k1",
      "unnamed: stray",
    ]);
    assert.deepEqual(
      groups(root).map((g) => one(byClass(g, "tree-group-name"), "group heading").textContent),
      ["tsuku", "koto", "unnamed"],
      "each group is headed by its workspace's name",
    );
    assert.equal(rows(root).length, tasks.length);

    // Each row says its depth, and the lists carry no tree role.
    const level = (name: string) => itemOf(row(root, name)).getAttribute("aria-level");
    assert.deepEqual([level("A"), level("B"), level("C"), level("newer")], ["1", "2", "3", "1"]);
    for (const e of elements(root)) {
      assert.ok(!["tree", "treeitem", "group"].includes(e.getAttribute("role") ?? "") || e.hasClass("rail-view"), `role ${e.getAttribute("role")}`);
    }
    for (const r of rows(root)) {
      assert.equal(r.textContent.split("Working").length - 1, 1, `${r.textContent} holds its state's word once`);
    }
  });
});

test("a workspace is named from the workspaces document, or by the last element of its root", () => {
  const read: Workspaces = {
    schema: "bunki.workspaces/v1",
    state: "ready",
    workspaces: [
      { name: "tsuku", root: WS },
      { name: "", root: "/work/blank" },
    ],
  };
  const names = workspaceNames(read);
  assert.equal(workspaceName(names, WS), "tsuku");
  assert.equal(workspaceName(names, OTHER), "other", "a root the document doesn't name");
  assert.equal(workspaceName(names, "/work/blank"), "blank", "a root the document names with nothing");
  assert.equal(workspaceName(workspaceNames(null), WS), "ws", "no document read");
  assert.equal(workspaceName(undefined, "/work/trailing/"), "trailing");
  assert.equal(workspaceName(undefined, "/"), "/", "a root with no element to show");
  assert.equal(workspaceName(workspaceNames({ ...read, state: "unreadable", workspaces: [] }), WS), "ws", "a document that couldn't be read");
});

test("every listed session has exactly one row, whatever the links say", async () => {
  const listed = [
    task("a", { created: ago(4 * HOUR) }),
    task("b", { mark: "your_turn", created: ago(3 * HOUR) }),
    task("c", { mark: "your_turn", created: ago(2 * HOUR) }),
    task("x", { workspace_root: OTHER, mark: "your_turn", created: ago(HOUR) }),
  ];
  const fixtures: [string, LineageByRoot, string[]][] = [
    [
      "a link to a session the page doesn't list",
      lineage([WS, links(link("b", "gone"), link("gone", "a"))], [OTHER, links()]),
      ["tsuku: c, b, a", "koto: x"],
    ],
    [
      "a link between sessions of two workspace roots",
      lineage([WS, links(link("b", "x"))], [OTHER, links(link("x", "a"))]),
      ["tsuku: c, b, a", "koto: x"],
    ],
    [
      "a link still carried for a session that has just left the list",
      lineage([WS, links(link("left", "a"), link("c", "left"), link("b", "a"))], [OTHER, links()]),
      ["tsuku: c, a[b]", "koto: x"],
    ],
    [
      "a session naming itself, and two naming each other",
      lineage([WS, links(link("a", "a"), link("b", "c"), link("c", "b"))], [OTHER, links()]),
      ["tsuku: c, b, a", "koto: x"],
    ],
  ];
  for (const [name, tree, shape] of fixtures) {
    await mounted(listOf(doc(listed), { lineage: tree }), async (root) => {
      assert.deepEqual(drawn(root), shape, name);
      assert.equal(rows(root).length, listed.length, `${name}: as many rows as listed sessions`);
      assert.deepEqual(rowNames(root).sort(), ["a", "b", "c", "x"], `${name}: each session once, and none that isn't listed`);
      assert.deepEqual(entryNames(root), ["a", "x", "c", "b"], `${name}: one entry each on Overview`);
    });
  }
});

test("a workspace whose tree can't be read shows its sessions at the top level with a line saying so", async () => {
  const tasks = [
    task("A", { created: ago(3 * HOUR) }),
    task("B", { mark: "your_turn", created: ago(HOUR) }),
    task("k1", { workspace_root: OTHER, created: ago(2 * HOUR) }),
    task("k2", { workspace_root: OTHER, mark: "your_turn", created: ago(HOUR) }),
  ];
  const other: [string, RootLineage] = [OTHER, links(link("k2", "k1"))];
  const read = lineage([WS, links(link("B", "A"))], other);
  await mounted(listOf(doc(tasks), { lineage: read }), async (root, redraw) => {
    assert.deepEqual(drawn(root), ["tsuku: A[B]", "koto: k1[k2]"]);
    assert.equal(root.textContent.includes(TREE_UNREADABLE), false);

    await redraw(listOf(doc(tasks), { lineage: lineage([WS, { state: "unreadable" }], other) }));
    assert.deepEqual(drawn(root), ["tsuku: B, A", "koto: k1[k2]"], "its rows are at the top level, newest first; the other tree is unchanged");
    const [first, second] = groups(root);
    assert.equal(one(byClass(first as FakeElement, "tree-note"), "line").textContent, TREE_UNREADABLE);
    assert.equal(byClass(second as FakeElement, "tree-note").length, 0, "the other workspace has no line");
    assert.equal(TREE_UNREADABLE, "The session tree can't be read for this workspace.");

    await redraw(listOf(doc(tasks), { lineage: read }));
    assert.deepEqual(drawn(root), ["tsuku: A[B]", "koto: k1[k2]"]);
    assert.equal(root.textContent.includes(TREE_UNREADABLE), false, "the line goes with the next ok answer");

    // No answer yet, and an ok answer with no links: top level, no line.
    for (const state of [lineage(other), lineage([WS, { state: "pending" }], other), lineage([WS, links()], other)]) {
      await redraw(listOf(doc(tasks), { lineage: state }));
      assert.deepEqual(drawn(root), ["tsuku: B, A", "koto: k1[k2]"]);
      assert.equal(root.textContent.includes(TREE_UNREADABLE), false);
    }
  });
});

test("the control switches between the tree and one flat run, and says which is chosen", async () => {
  const tasks = [
    task("A", { created: ago(3 * HOUR) }),
    task("B", { mark: "your_turn", created: ago(HOUR) }),
    task("k1", { workspace_root: OTHER, created: ago(2 * HOUR), mark: "your_turn" }),
    task("undated", { workspace_root: OTHER, created: null }),
  ];
  const tree = lineage([WS, links(link("B", "A"))], [OTHER, { state: "unreadable" }]);
  await mounted(listOf(doc(tasks), { lineage: tree }), async (root) => {
    const pressed = () => [control(root, "tree").getAttribute("aria-pressed"), control(root, "flat").getAttribute("aria-pressed")];
    assert.deepEqual(pressed(), ["true", "false"], "a first draw is the tree");
    assert.deepEqual(drawn(root), ["tsuku: A[B]", "koto: k1, undated"]);
    assert.ok(root.textContent.includes(TREE_UNREADABLE));
    const band = entryNames(root);
    assert.deepEqual([...band].sort(), ["A", "B", "k1", "undated"]);

    // The control sits below the count, in a named group of two buttons.
    const group = one(byClass(root, "rail-view"), "control");
    assert.equal(group.getAttribute("role"), "group");
    assert.deepEqual(
      kids(group, "button").map((b) => b.textContent),
      ["Tree", "Flat"],
    );
    const order = elements(root);
    assert.ok(order.indexOf(one(byClass(root, "rail-waiting"), "count")) < order.indexOf(group), "the count comes before the control");

    await click(control(root, "flat"));
    assert.deepEqual(pressed(), ["false", "true"]);
    assert.deepEqual(groups(root), [], "no group");
    assert.equal(elements(root).filter((e) => e.localName === "h3" && !overviewOf(root).contains(e)).length, 0, "no group heading");
    assert.equal(byClass(root, "tree-note").length, 0, "no line, even for the unreadable workspace");
    const flat = one(byClass(root, "flat"), "flat run");
    assert.deepEqual(rowNames(root), ["B", "k1", "A", "undated"], "every session, newest first");
    assert.deepEqual(
      rows(root).map((r) => part(r, "task-workspace")),
      ["tsuku", "koto", "tsuku", "koto"],
      "each row shows its workspace's name",
    );
    assert.equal(elements(flat).filter((e) => e !== flat && e.localName === "ul").length, 0, "no nested list");
    assert.equal(byClass(root, "task-children").length, 0);
    assert.equal(elements(root).filter((e) => e.hasAttribute("aria-level")).length, 0);
    assert.deepEqual(entryNames(root), band, "Overview is the same in both");

    await click(control(root, "tree"));
    assert.deepEqual(pressed(), ["true", "false"]);
    assert.deepEqual(drawn(root), ["tsuku: A[B]", "koto: k1, undated"], "Tree brings the groups back");
    assert.equal(part(row(root, "A"), "task-workspace"), null, "a row under its group's heading doesn't repeat the workspace");
  });
});

test("the choice is kept under its own key, and anything but a stored flat reads as Tree", async () => {
  assert.equal(RAIL_VIEW_KEY, "bunki.rail.view");
  assert.notEqual(RAIL_VIEW_KEY, CREDENTIAL_KEY);

  assert.equal(storedRailView(memory()).get(), "tree", "a first launch");
  assert.equal(storedRailView(memory({ [RAIL_VIEW_KEY]: "flat" })).get(), "flat");
  for (const value of ["tree", "FLAT", "Flat", "", " flat", "flat ", "list", "null"]) {
    assert.equal(storedRailView(memory({ [RAIL_VIEW_KEY]: value })).get(), "tree", `stored ${JSON.stringify(value)}`);
  }
  assert.equal(storedRailView(memory({ [CREDENTIAL_KEY]: "flat" })).get(), "tree", "the credential's key isn't read");
  const unreadable = storedRailView({
    getItem: () => {
      throw new Error("storage is blocked");
    },
    setItem: () => {},
  });
  assert.equal(unreadable.get(), "tree", "storage that throws when read");

  const tasks = [task("A"), task("B")];
  const storage = memory({ [CREDENTIAL_KEY]: "secret" });
  await mounted(listOf(doc(tasks), { viewStore: storedRailView(storage) }), async (root) => {
    assert.equal(groups(root).length, 1, "opens on Tree");
    await click(control(root, "flat"));
    assert.equal(storage.held.get(RAIL_VIEW_KEY), "flat");
    assert.equal(storage.held.get(CREDENTIAL_KEY), "secret", "the credential is left as it was");
  });
  // A reload: a new list reading the same storage.
  await mounted(listOf(doc(tasks), { viewStore: storedRailView(storage) }), async (root) => {
    assert.equal(groups(root).length, 0, "Flat after a reload");
    assert.equal(byClass(root, "flat").length, 1);
    assert.equal(control(root, "flat").getAttribute("aria-pressed"), "true");
    await click(control(root, "tree"));
    assert.equal(storage.held.get(RAIL_VIEW_KEY), "tree");
  });
  storage.held.set(RAIL_VIEW_KEY, "FLAT");
  await mounted(listOf(doc(tasks), { viewStore: storedRailView(storage) }), async (root) => {
    assert.equal(groups(root).length, 1, "Tree after the stored value is set to something else");
  });
});

test("with storage that throws when written, choosing Flat still switches the list", async () => {
  let writes = 0;
  const store = storedRailView({
    getItem: () => null,
    setItem: () => {
      writes++;
      throw new Error("storage is full");
    },
  });
  await mounted(listOf(doc([task("A"), task("B")]), { viewStore: store }), async (root) => {
    assert.equal(groups(root).length, 1);
    await click(control(root, "flat"));
    assert.equal(writes, 1, "the write was tried");
    assert.equal(groups(root).length, 0);
    assert.deepEqual(rowNames(root), ["A", "B"]);
    await click(control(root, "tree"));
    assert.equal(groups(root).length, 1, "and nothing broke");
  });
});

// chain is n sessions in one workspace, each dispatched by the one before.
function chain(n: number): { tasks: TaskEntry[]; tree: LineageByRoot } {
  const tasks = Array.from({ length: n }, (_, i) => task(`s${i + 1}`));
  const all = tasks.slice(1).map((t, i) => link(t.id, (tasks[i] as TaskEntry).id));
  return { tasks, tree: lineage([WS, links(...all)]) };
}

test("a chain of 150 draws every row with no list nested more than 100 deep", async () => {
  assert.equal(MAX_NESTING, 100);
  const { tasks, tree } = chain(150);
  await mounted(listOf(doc(tasks), { lineage: tree }), async (root) => {
    const all = rows(root);
    assert.equal(all.length, 150);
    assert.deepEqual(
      rowNames(root),
      tasks.map((t) => t.id),
      "each row follows its parent, in order",
    );
    const items = all.map(itemOf);
    assert.deepEqual(
      items.map((li) => li.getAttribute("aria-level")),
      tasks.map((_, i) => String(i + 1)),
      "every row reports its true level, 1 to 150",
    );
    assert.deepEqual(
      items.map(depth),
      tasks.map((_, i) => Math.min(i + 1, 100)),
      "rows past the hundredth level are drawn in the hundredth list",
    );
    const lists = elements(root).filter((e) => e.localName === "ul" && (e.hasClass("tree") || e.hasClass("task-children")));
    assert.equal(Math.max(...lists.map((ul) => depth(ul) + 1)), 100, "no list is nested more than 100 deep");
    // The rows past the hundredth are items of one list, after their parent.
    const deepest = (items[99] as FakeElement).parentNode as FakeElement;
    assert.deepEqual(
      kids(deepest, "li").map((li) => li.getAttribute("aria-level")),
      Array.from({ length: 51 }, (_, i) => String(100 + i)),
    );
  });
});

test("past the hundredth level a branching family keeps each parent before its children", async () => {
  const { tasks, tree } = chain(101);
  const extra = [
    task("twin", { created: ago(2 * HOUR) }),
    task("under-twin", { created: ago(2 * HOUR) }),
    task("under-last", { created: ago(2 * HOUR) }),
  ];
  const state = tree.get(WS) as { state: "ok"; links: LineageLink[] };
  const more = lineage([WS, links(...state.links, link("twin", "s100"), link("under-twin", "twin"), link("under-last", "s101"))]);
  await mounted(listOf(doc([...tasks, ...extra]), { lineage: more }), async (root) => {
    assert.equal(rows(root).length, 104);
    const tail = rows(root).slice(99);
    assert.deepEqual(
      tail.map((r) => `${part(r, "task-name")}@${itemOf(r).getAttribute("aria-level")}`),
      ["s100@100", "s101@101", "under-last@102", "twin@101", "under-twin@102"],
    );
    assert.ok(tail.every((r) => depth(itemOf(r)) === 100));
  });
});

test("a chain 50 deep draws 50 levels", async () => {
  const { tasks, tree } = chain(50);
  await mounted(listOf(doc(tasks), { lineage: tree }), async (root) => {
    const items = rows(root).map(itemOf);
    assert.equal(items.length, 50);
    assert.deepEqual(
      items.map(depth),
      tasks.map((_, i) => i + 1),
    );
    assert.equal((items[49] as FakeElement).getAttribute("aria-level"), "50");
  });
});

test("ages read now, minutes, hours and days, in entries and rows alike", async () => {
  assert.equal(age(ago(30 * SECOND), NOW), "now");
  assert.equal(age(ago(59 * SECOND), NOW), "now");
  assert.equal(age(ago(MINUTE), NOW), "1m");
  assert.equal(age(ago(9 * MINUTE), NOW), "9m");
  assert.equal(age(ago(59 * MINUTE + 59 * SECOND), NOW), "59m");
  assert.equal(age(ago(HOUR), NOW), "1h");
  assert.equal(age(ago(3 * HOUR), NOW), "3h");
  assert.equal(age(ago(23 * HOUR + 59 * MINUTE), NOW), "23h");
  assert.equal(age(ago(DAY), NOW), "1d");
  assert.equal(age(ago(2 * DAY), NOW), "2d");
  assert.equal(age(ago(400 * DAY), NOW), "400d");
  assert.equal(age(null, NOW), "", "no creation time");
  assert.equal(age("not a time", NOW), "", "a time the page can't read");
  assert.equal(age(ago(-HOUR), NOW), "now", "a time ahead of now");

  const tasks = [
    task("s30", { mark: "your_turn", created: ago(30 * SECOND) }),
    task("m9", { mark: "your_turn", created: ago(9 * MINUTE) }),
    task("h3", { mark: "your_turn", created: ago(3 * HOUR) }),
    task("d2", { mark: "your_turn", created: ago(2 * DAY) }),
    task("none", { mark: "your_turn", created: null }),
  ];
  await mounted(listOf(doc(tasks)), async (root) => {
    assert.deepEqual(entryNames(root), ["s30", "m9", "h3", "d2", "none"]);
    assert.deepEqual(
      entries(root).map((e) => one(byClass(e, "overview-name"), "name").getAttribute("title")),
      ["s30, started just now", "m9, started 9 min ago", "h3, started 3 h ago", "d2, started 2 d ago", "none"],
      "the titles of Overview's names",
    );
    assert.deepEqual(rowNames(root), ["s30", "m9", "h3", "d2", "none"]);
    const started = ["Started by you, just now.", "Started by you, 9 minutes ago.", "Started by you, 3 hours ago.", "Started by you, 2 days ago.", "Started by you."];
    assert.deepEqual(rows(root).map(said), started, "what the rows say in the tree");
    await click(control(root, "flat"));
    assert.deepEqual(rows(root).map(said), started, "what the rows say in the flat run");
    assert.ok(rows(root).every((r) => part(r, "age") === null), "a row itself says no age");
  });
});

test("the selected session's row is current, and every click on an entry or a row is reported", async () => {
  const tasks = [task("turn", { mark: "your_turn" }), task("busy")];
  const picked: string[] = [];
  const onSelect = (id: string) => picked.push(id);
  const current = (root: FakeElement) => elements(root).filter((e) => e.getAttribute("aria-current") === "true");
  await mounted(listOf(doc(tasks), { onSelect }), async (root, redraw) => {
    assert.deepEqual(current(root), []);
    assert.equal(byClass(root, "selected").length, 0);

    await redraw(listOf(doc(tasks), { onSelect, selected: "turn" }));
    const entry = entries(root).find((e) => e.textContent.includes("turn")) as FakeElement;
    assert.equal(current(root).length, 1);
    assert.ok(current(root)[0] === row(root, "turn"), "its row is current");
    assert.ok(row(root, "turn").hasClass("selected"));
    assert.equal(byClass(root, "selected").length, 1);

    // A click on the selected entry or row still reaches the caller.
    await click(entry);
    await click(row(root, "turn"));
    await click(row(root, "turn"));
    await click(row(root, "busy"));
    assert.deepEqual(picked, ["turn", "turn", "turn", "busy"]);

    await redraw(listOf(doc(tasks), { onSelect, selected: "busy" }));
    assert.deepEqual(current(root), [row(root, "busy")], "another session has one current element too");

    await redraw(listOf(doc(tasks), { onSelect, selected: "left-the-list" }));
    assert.deepEqual(current(root), [], "a selected session no longer listed marks nothing");
    assert.equal(byClass(root, "selected").length, 0);
  });
});

test("the count, entries, rows and both parts of the control are plain buttons a keyboard reaches", async () => {
  const tasks = [task("turn", { mark: "your_turn" }), task("busy")];
  await mounted(listOf(doc(tasks)), async (root) => {
    const reached = [...byClass(root, "rail-waiting"), ...entries(root), ...rows(root), control(root, "tree"), control(root, "flat")];
    assert.equal(reached.length, 7);
    for (const b of reached) {
      // A button element takes Tab, Enter and Space from the browser unless
      // it's disabled or taken out of the tab order.
      assert.equal(b.localName, "button", b.textContent);
      assert.equal(b.getAttribute("type"), "button");
      assert.equal(b.hasAttribute("disabled"), false);
      assert.equal(b.hasAttribute("tabindex"), false);
      assert.equal(b.getAttribute("role"), null);
    }
  });
});

test("the rail keeps its lines: loading, empty, problems, records, held messages", async () => {
  await mounted(listOf(null), async (root) => {
    assert.ok(root.textContent.includes("Loading sessions..."));
    assert.equal(count(root), "0+", "before the first list the count has a plus");
    assert.equal(control(root, "tree").getAttribute("aria-pressed"), "true", "the control is there from the start");
  });
  await mounted(listOf(doc([])), async (root) => {
    assert.ok(root.textContent.includes("No sessions yet."));
    assert.equal(count(root), null);
    assert.equal(elements(root).filter((e) => e.localName === "h2" && e.textContent === "Sessions").length, 1, "the heading stands with nothing under it too");
    assert.deepEqual(groups(root), []);
  });
  const full = doc([task("turn", { mark: "your_turn" })], {
    mode: "records",
    problems: [{ subject: "/work/broken", error: "couldn't be read" }],
    held_unreadable: true,
    held_elsewhere: [{ id: "left", name: "left", held: { state: "waiting", text: "Later.", created: ago(HOUR) } }],
  } as Partial<TaskListDoc>);
  await mounted(listOf(full), async (root) => {
    const said = root.textContent;
    assert.ok(!said.includes("records"), "where the list was read from says nothing to a person");
    assert.ok(said.includes("/work/broken: couldn't be read"), said);
    assert.ok(said.includes(HELD_UNREADABLE), said);
    assert.ok(said.includes("Messages for sessions no longer listed"), said);
    assert.deepEqual(entryNames(root), ["turn"]);
  });
});

test("while the connection is lost every row reads Can't tell and nothing is counted, on Overview too", async () => {
  const tasks = [task("turn", { mark: "your_turn" }), task("busy"), task("gone", { can_message: false, message_reason: "instance-gone" })];
  await mounted(listOf(doc(tasks), { lost: true }), async (root) => {
    assert.ok(root.textContent.includes(LOST));
    assert.deepEqual(
      rows(root).map((r) => part(r, "state-word")),
      ["Can't tell", "Can't tell", "Can't tell"],
    );
    assert.deepEqual(
      entries(root).map((e) => part(e, "overview-line")),
      ["Can't tell", "Can't tell", "Can't tell"],
    );
    assert.equal(count(root), null);
  });
});

test("the heading and the Tree and Flat control share a line that stays while the rows scroll", async () => {
  assert.equal(declared(".rail-scroll", "overflow-y"), "auto");
  assert.equal(declared(".rail-scroll", "position"), "relative", "a box drawn out of the flow in it stays inside it");
  for (const tasks of [[], [task("turn", { mark: "your_turn" })]]) {
    await mounted(listOf(doc(tasks)), async (root) => {
      const line = one(byClass(root, "rail-header"), "line over the rows");
      const scroller = one(byClass(root, "rail-scroll"), "scrolling part");
      assert.equal(one(kids(line, "h2"), "heading").textContent, "Sessions");
      assert.ok(line.contains(control(root, "tree")) && line.contains(control(root, "flat")), "the control is on the line");
      assert.ok(!scroller.contains(line), "the line is outside what scrolls");
      const order = elements(root);
      assert.ok(order.indexOf(line) < order.indexOf(scroller), "and over it");
      for (const t of tasks) {
        assert.ok(scroller.contains(row(root, t.name)), "the rows scroll");
      }
    });
  }
});

// The page: workspace names reach the rail from the one read of the
// workspaces document the new-session form makes.
test("the page names workspaces from the document the new-session form reads, with no request of its own", async () => {
  const calls: string[] = [];
  let answerWorkspaces = true;
  const tasks = [task("a"), task("x", { workspace_root: OTHER })];
  const fetchFn: Fetch = async (input) => {
    calls.push(input);
    const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });
    if (input === "/api/tasks") {
      return json(doc(tasks));
    }
    if (input === "/api/workspaces" && answerWorkspaces) {
      const read: Workspaces = { schema: "bunki.workspaces/v1", state: "ready", workspaces: [{ name: "tsuku", root: WS }] };
      return json(read);
    }
    return new Response("not found", { status: 404 });
  };
  const settle = async () => {
    await act(async () => {
      for (let i = 0; i < 20; i++) {
        await new Promise<void>((resolve) => setImmediate(resolve));
      }
    });
  };
  await mounted(<App fetchFn={withNeeds(fetchFn)} />, async (root) => {
    await settle();
    assert.deepEqual(drawn(root), ["tsuku: a", "other: x"], "niwa's name, and the root's last element for one it doesn't list");
    assert.equal(calls.filter((c) => c === "/api/workspaces").length, 1, "the form's one read");
  });

  // A document that can't be read: every workspace falls back.
  calls.length = 0;
  answerWorkspaces = false;
  await mounted(<App fetchFn={withNeeds(fetchFn)} />, async (root) => {
    await settle();
    assert.deepEqual(drawn(root), ["ws: a", "other: x"]);
    assert.equal(calls.filter((c) => c === "/api/workspaces").length, 1);
  });
});

// The page: a stopped session's row says what it waits for, from
// the wait read the page makes for it; a Working session's says nothing of the
// kind and isn't read.
test("a stopped session waiting on checks says so in its row's description and reads Will resume; a Working row's doesn't and it isn't read", async () => {
  const calls: string[] = [];
  const tasks = [task("turn", { mark: "your_turn" }), task("busy", { mark: "working" })];
  const checks = {
    status: "ok",
    armed: true,
    reason: "koto",
    session: "anchor-turn",
    wait: { recorded_at: ago(MINUTE), activity_hook: "seen", items: [{ kind: "checks", checks: ["build", "lint"], met: "unknown" }], ended_at: null },
    needs: [],
  };
  const fetchFn: Fetch = async (input) => {
    calls.push(input);
    const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });
    if (input === "/api/tasks") {
      return json(doc(tasks));
    }
    if (input.startsWith("/api/tasks/") && input.endsWith("/wait")) {
      return json(checks);
    }
    return new Response("not found", { status: 404 });
  };
  const started = Date.now();
  await mounted(<App fetchFn={withNeeds(fetchFn)} />, async (root) => {
    await act(async () => {
      for (let i = 0; i < 20; i++) {
        await new Promise<void>((resolve) => setImmediate(resolve));
      }
    });
    assert.ok(Date.now() - started < 5 * SECOND, "within one 5-second cycle");
    const turn = row(root, "turn");
    const goesOn = "Goes on by itself when the checks finish.";
    assert.ok(said(turn).startsWith(goesOn), `the row says: ${said(turn)}`);
    assert.equal(turn.textContent.trim(), "turn Will resume", "the row itself is the name and the word");
    assert.ok(!/Goes on|Waiting/.test(said(row(root, "busy"))), "a Working row says nothing of the kind");
    assert.deepEqual(
      calls.filter((c) => c.endsWith("/wait")),
      ["/api/tasks/turn/wait"],
      "only the stopped session's wait is read",
    );
  });
});

// The fake DOM lays nothing out, so how far a generation steps in is read
// from the stylesheet: the rules that can move a list or an item of the rail
// sideways are the reset and the design's two lengths, and no others. A
// second rule that indents a nested list, as the one-level tree once had,
// fails here. A child's row steps back out by the same lengths, so its fill
// starts at the list's edge, and in again inside.
test("a generation of the tree steps in by the design's two lengths and nothing else", () => {
  const design = readFileSync("../docs/wireframes/visual-design/index.html", "utf8");
  // The design's stylesheet is one rule a line, with no spaces around the
  // braces.
  const designRule = (selector: string): string => {
    const at = design.indexOf(`\n${selector}{`);
    assert.ok(at >= 0, `the design has no ${selector} rule`);
    return design.slice(at + selector.length + 2, design.indexOf("}", at));
  };
  const one = (text: string, re: RegExp, what: string): string => {
    const found = re.exec(text)?.[1];
    assert.ok(found !== undefined, `the design's ${what} wasn't read`);
    return found;
  };
  const list = one(designRule(".tree ul"), /(?:^|;)padding:0 0 0 ([0-9.]+px)(?:;|$)/, "nested list's padding");
  const item = one(designRule(".tree ul > li"), /(?:^|;)padding-left:([0-9.]+px)(?:;|$)/, "item's padding");
  const branch = one(designRule(".tree ul > li::after"), /(?:^|;)width:([0-9.]+px)(?:;|$)/, "branch's length");
  const before = Number.parseFloat(/^0 (\d+)px$/.exec(declared(".task", "padding") ?? "")?.[1] ?? "");
  assert.ok(Number.parseFloat(branch) < Number.parseFloat(item) + before, "the branch ends in the row's own room, before its mark");
  // From the third nested list on a generation steps in by the item's length
  // alone, and from the fifth not at all, in the design and the page alike.
  assert.equal(designRule(".tree ul ul ul"), "padding-left:0");
  assert.equal(designRule(".tree ul ul ul ul ul > li"), "padding-left:0");

  const STYLES = "src/styles.css";
  type Rule = Extract<CssNode, { type: "rule" }>;
  const rules = readStylesheet(readFileSync(STYLES, "utf8"), STYLES).filter((n): n is Rule => n.type === "rule");
  // A selector that reaches a list or an item of the rail's tree.
  const reaches = (selector: string) => /\.task-children(?![-\w])|\.tree(?![-\w])|\.flat(?![-\w])|(?:^|[\s>+~])(?:ul|li)(?![-\w])/.test(selector);
  const sideways = rules
    .filter((r) => r.selectors.some((s) => reaches(s) && !/ \.task(\.closed)?$/.test(s)))
    .flatMap((r) =>
      r.declarations
        .filter((d) => /^(padding|margin)(-|$)/.test(d.property))
        .map((d) => `${r.selectors.join(", ")} { ${d.property}: ${d.value.replace("var(--s-2)", "8px")} }`),
    );
  assert.deepEqual(sideways.sort(), [
    ".task-children .task-children .task-children .task-children .task-children > li { padding-left: 0 }",
    `.task-children > li { padding-left: ${item} }`,
    ".task-list .task-children .task-children .task-children { padding-left: 0 }",
    `.task-list .task-children { padding-left: ${list} }`,
    ".task-list ul, .items { margin: 0 }",
    ".task-list ul, .items { padding: 0 }",
  ]);

  const [listStep, itemStep] = [Number.parseFloat(list), Number.parseFloat(item)];
  const own = Number.parseFloat(/^0 (\d+px)$/.exec(declared(".task", "padding") ?? "")?.[1] ?? "");
  let out = 0;
  for (let level = 1; level <= 4; level++) {
    out += (level < 3 ? listStep : 0) + itemStep;
    const selector = `${".task-children ".repeat(level)}.task`;
    assert.equal(declared(selector, "margin-left"), `-${out}px`, `level ${level}: the fill starts at the list's edge`);
    assert.equal(declared(selector, "padding-left"), `${out + own}px`, `level ${level}: the words start after the branch`);
  }
  assert.equal(rules.filter((r) => r.selectors.some((s) => / \.task$/.test(s)) && r.declarations.some((d) => d.property === "margin-left")).length, 4, "a deeper row steps in no further");
  for (const line of ["before", "after"]) {
    assert.equal(declared(`.task-children > li::${line}`, "pointer-events"), "none", "a press on the branch is a press on the row under it");
    assert.equal(declared(`.task-children > li::${line}`, "z-index"), "1", "the branch shows over a filled row");
  }

  const after = rules.filter((r) => r.selectors.includes(".task-children > li::after")).flatMap((r) => r.declarations);
  assert.equal(after.find((d) => d.property === "width")?.value, branch, "the branch is the design's length");
  assert.equal(after.find((d) => d.property === "left")?.value, "0", "the branch starts at the line");
});

test("until a workspace's first lineage read answers, the count has a plus", async () => {
  const tasks = [
    task("manager", { created: ago(3 * HOUR) }),
    task("worker", { mark: "your_turn", created: ago(HOUR) }),
    task("asks", { mark: "waiting", created: ago(MINUTE), workspace_root: OTHER, wait: { kind: "permission", card: true } }),
  ];
  const pending = lineage([OTHER, links()]);
  assert.equal(arrange(tasks, pending, NAMES).settled, false, "a session at its turn in a workspace not read yet");
  // A Waiting session's tree turns on lineage too, so every listed root has
  // to answer once, whatever its sessions' marks.
  assert.equal(arrange(tasks, lineage([WS, links()]), NAMES).settled, false, "only a Waiting session is in the unread workspace");
  assert.equal(arrange(tasks, lineage([WS, links()], [OTHER, links()]), NAMES).settled, true, "every root has answered");
  assert.equal(arrange(tasks, lineage([WS, { state: "unreadable" }], [OTHER, links()]), NAMES).settled, true, "an unreadable answer is an answer");
  assert.equal(arrange(tasks, undefined, NAMES, true).settled, true, "with the connection lost nothing waits");

  await mounted(listOf(doc(tasks), { lineage: pending }), async (root) => {
    assert.equal(count(root), "1+", "what's known to wait so far, and a plus");
    assert.deepEqual(entryNames(root, WAITING_ON_YOU), ["asks"]);
    assert.equal(part(root, "overview-lead"), `1 working, 1+ waiting on you. ${QUESTIONS_READING}`);
    assert.deepEqual(rowNames(root).sort(), ["asks", "manager", "worker"], "every session still has its row");
  });

  await mounted(listOf(doc(tasks), { lineage: lineage([WS, links(link("worker", "manager"))], [OTHER, links()]) }), async (root) => {
    assert.deepEqual(entryNames(root, WAITING_ON_YOU), ["asks"]);
    assert.equal(count(root), "1");
  });
});

// The rail's stylesheet rules, for the layout tests below.
type StyleRule = Extract<CssNode, { type: "rule" }>;
const RAIL_RULES = readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css").filter(
  (n): n is StyleRule => n.type === "rule" && n.media === null,
);

// declared is the value the stylesheet's last plain rule for selector gives
// property, or undefined.
function declared(selector: string, property: string): string | undefined {
  let found: string | undefined;
  for (const r of RAIL_RULES.filter((r) => r.selectors.includes(selector))) {
    for (const d of r.declarations.filter((d) => d.property === property)) {
      found = d.value;
    }
  }
  return found;
}

test("a row is its mark's shape, its name and its state's word at the end, on one line", async () => {
  const tasks = [
    task("a-session-with-a-name-far-longer-than-the-rail-is-wide", { mark: "your_turn", created: ago(2 * DAY) }),
    task("short", { created: ago(MINUTE), workspace_root: OTHER }),
  ];
  for (const view of ["tree", "flat"] as const) {
    await mounted(listOf(doc(tasks), { viewStore: { get: () => view, set: () => {} } }), async (root) => {
      for (const r of rows(root)) {
        const parts = r.childNodes.filter((c): c is FakeElement => c instanceof FakeElement);
        // The flat run of two workspaces also names each row's own.
        assert.deepEqual(
          parts.map((p) => (p.getAttribute("class") ?? "").split(" ")[0]),
          view === "tree" ? ["mark", "task-name", "state-word"] : ["mark", "task-name", "task-workspace", "state-word"],
          `${view}: ${r.textContent}`,
        );
        assert.ok(parts[0]?.hasClass("compact") === true, `${view}: a row's mark is the shape alone`);
        assert.equal(parts[0]?.textContent, "", `${view}: the word is said once, at the end`);
      }
    });
  }

  // One line, 30 pixels high, whatever the row says: it doesn't wrap, and the
  // name gives way with an ellipsis before the word does. The workspace gives
  // way before both.
  assert.equal(declared(".task", "white-space"), "nowrap");
  assert.equal(declared(".task", "display"), "flex");
  assert.equal(declared(".task", "height"), "30px");
  assert.equal(declared(".task", "box-sizing"), "border-box");
  assert.equal(declared(".task", "padding"), "0 7px", "with the border, the 8 pixels the words stand in");
  assert.equal(declared(".task-name", "text-overflow"), "ellipsis");
  assert.equal(declared(".task-name", "overflow"), "hidden");
  // The name starts from no width and takes what's left, so a long one can't
  // push the word out; the word starts from its own.
  assert.equal(declared(".task-name", "flex"), "1 1 0");
  assert.equal(declared(".state-word", "flex"), "0 1 auto");
  // So the word is whole only while the row has room for it, which the rail's
  // one width gives: it doesn't shrink with the window.
  assert.match(declared(".layout", "grid-template-columns") ?? "", /^19rem /);
  // A selected row's weight is its name's alone, so its word takes no more room.
  assert.equal(declared(".state-word", "font-weight"), "400");
  assert.equal(declared(".task .task-workspace", "flex"), "0 1000 auto");
  // No other rule gives a row a height or lets it wrap, one for a session that
  // asks something or one for a selected row included.
  for (const r of RAIL_RULES.filter((r) => r.selectors.some((s) => /\.task(\.[a-z-]+|:[a-z-]+)*$/.test(s) && s !== ".task"))) {
    // A collapsed row ends 4 pixels sooner, before its small arrow, and one
    // whose word is hidden before the large one.
    const ends = [".task.closed", ".narrow .task.closed:has(.tree-stuck),.narrow .task-children .task.closed"];
    const sides = (property: string) => property === "padding-left" || (property === "padding-right" && ends.includes(r.selectors.join()));
    for (const d of r.declarations.filter((d) => !sides(d.property))) {
      assert.ok(!/^(height|min-height|max-height|padding|white-space|display|flex-wrap|line-height|border-width)/.test(d.property), `${r.selectors.join(", ")} sets ${d.property}`);
    }
  }
  // A branch meets its row at the design's height.
  const design = readFileSync("../docs/wireframes/visual-design/index.html", "utf8");
  const top = /\n\.tree ul > li::after\{[^}]*(?:^|;)top:([0-9.]+px)/.exec(design)?.[1];
  assert.equal(declared(".task-children > li::after", "top"), top, "the branch is drawn at the design's height");
  const end = /\n\.tree ul > li:last-child::before\{[^}]*(?:^|;)height:([0-9.]+px)/.exec(design)?.[1];
  assert.equal(declared(".task-children > li:last-child::before", "height"), end, "the last child's line ends at the design's height");
  // The line down starts a pixel over its row, on the line of the one before.
  const start = /\n\.tree ul > li::before\{[^}]*(?:^|;)top:(-?[0-9.]+px)/.exec(design)?.[1];
  assert.equal(declared(".task-children > li::before", "top"), start, "the line down starts at the design's height");
  // The branch is a line 1.5 pixels thick, so the line down reaches into it
  // and stops before its lower edge.
  const [from, to] = [Number.parseFloat(top ?? ""), Number.parseFloat(start ?? "") + Number.parseFloat(end ?? "")];
  assert.ok(to > from && to <= from + 1.5, `the line down ends at ${to}, its branch runs from ${from}`);
});

test("a Waiting on you row has the whole word in its text once, and a deep one shows its beginning", async () => {
  const asks = { mark: "waiting" as const, created: null, wait: { kind: "question" as const, card: false } };
  const tasks = [task("lead", { created: null }), task("middle", { created: null }), task("deep", asks), task("told", asks)];
  const tree = lineage([WS, links(link("middle", "lead"), link("deep", "middle"), link("told", "middle"))]);
  const line = `${WAITING_ON_YOU}: Question`;
  const waits: SessionWaits = new Map([["told", { kind: "other", mark: "waiting", line }]]);
  await mounted(listOf(doc(tasks), { lineage: tree, waits }), async (root) => {
    for (const name of ["deep", "told"]) {
      const word = one(byClass(row(root, name), "state-word"), `${name}'s word`);
      assert.equal(word.textContent, WAITING_ON_YOU, `${name}: the row's text`);
      assert.equal(one(byClass(word, "word-rest"), `${name}'s hidden part`).textContent, " on you", name);
    }
    // What the row says after its text doesn't say the word again, but where the
    // wait's own line has it.
    assert.equal(said(row(root, "deep")), "Started by middle.");
    assert.equal(said(row(root, "told")), `${line}. Started by middle.`);
    assert.equal(byClass(row(root, "lead"), "word-rest").length, 0, "another state's word has no part to hide");
    // Only a row with children has a toggle, which takes no room from it.
    for (const r of rows(root)) {
      const beside = (r.parentNode?.childNodes ?? []).filter((c): c is FakeElement => c instanceof FakeElement && c !== r);
      const name = part(r, "task-name") ?? "";
      assert.equal(beside.length, ["lead", "middle"].includes(name) ? 1 : 0, `${name}: what stands beside the row`);
    }
  });
  // It's hidden from the third level on, from sight alone. What a narrow list
  // hides has a test of its own.
  assert.equal(declared(".task-children .task-children .word-rest", "clip-path"), "inset(50%)");
});

// TOUCH is the condition the rules for a finger stand under.
const TOUCH = "(hover: none), (any-pointer: coarse)";
const TOUCH_RULES = readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css").filter((n): n is StyleRule => n.type === "rule" && n.media === TOUCH);

// How the widths come out only a browser tells. What may shrink, and what's
// hidden where, is in the styles.
test("a collapsed row's name keeps room for six letters: the state's word goes first, then the count of hidden sessions, and the shape and the Stuck count stay", () => {
  const FROM_SIGHT = ["position: absolute", "width: 1px", "height: 1px", "overflow: hidden", "clip-path: inset(50%)"];
  const written = (r: StyleRule) => r.declarations.map((d) => `${d.property}: ${d.value}`);
  // The word, for the eye alone: a screen reader hears all of it.
  const narrow = RAIL_RULES.filter((r) => r.selectors.some((s) => s.startsWith(".narrow") && s.includes(".state-word")));
  assert.deepEqual(
    narrow.map((r) => r.selectors),
    [[".task-children .task-children .word-rest", ".narrow .task-folded ~ .state-word .word-rest", ".narrow .tree-stuck ~ .state-word", ".narrow .task-children .task-folded ~ .state-word"]],
  );
  assert.deepEqual(written(narrow[0] as StyleRule), [...FROM_SIGHT, "white-space: nowrap"]);
  // For a finger the same goes from just under the usual width.
  const snug = TOUCH_RULES.filter((r) => r.selectors.some((s) => s.includes(".state-word") && !s.startsWith(".branch")));
  assert.deepEqual(
    snug.map((r) => r.selectors),
    [[".task-children .tree-stuck ~ .state-word .word-rest", ".snug .task-folded ~ .state-word .word-rest", ".snug .tree-stuck ~ .state-word", ".snug .task-children .task-folded ~ .state-word"]],
  );
  assert.deepEqual(written(snug[0] as StyleRule), FROM_SIGHT);
  // A row whose whole word is hidden ends in a count, and the large arrow has
  // its 24 pixels after that, by the same two cases.
  const room = RAIL_RULES.filter((r) => r.selectors.some((s) => s.startsWith(".narrow")) && r.declarations.some((d) => d.property === "padding-right"));
  assert.deepEqual(
    room.map((r) => [r.selectors, written(r)]),
    [[[".narrow .task.closed:has(.tree-stuck)", ".narrow .task-children .task.closed"], ["padding-right: var(--s-5)"]]],
  );
  // The name has its least width, and the count then gives all it has: it
  // shrinks long before the rest and goes whole, onto a line that's cut off.
  assert.equal(declared(".task.closed > .task-name", "min-width"), "60px");
  assert.equal(declared(".narrow .task.closed > .task-name", "min-width"), "68px");
  assert.deepEqual(
    ["flex", "flex-wrap", "overflow", "height", "min-width"].map((p) => declared(".task > .task-folded", p)),
    ["0 1000000 auto", "wrap", "hidden", "20px", "0"],
  );
  assert.equal(declared(".task > .task-folded::before", "height"), "20px");
  // These two never shrink, and no rule hides them.
  assert.equal(declared(".task > .mark", "flex"), "none");
  assert.equal(declared(".tree-stuck", "flex"), "none");
  for (const r of [...RAIL_RULES, ...TOUCH_RULES].filter((r) => r.selectors.some((s) => /(\.tree-stuck|\.mark(-shape)?)$/.test(s)))) {
    assert.ok(!r.declarations.some((d) => d.property === "clip-path" || d.value === "none" && d.property === "display"), r.selectors.join(", "));
  }
});

test("an open node's toggle shows only under the pointer and with the focus, a collapsed one's always, and neither takes room from the row", () => {
  assert.equal(declared(".tree-toggle", "opacity"), "0");
  assert.equal(declared(".tree-toggle", "position"), "absolute");
  assert.deepEqual(
    ["display", "visibility", "pointer-events"].map((p) => declared(".tree-toggle", p)),
    ["grid", undefined, undefined],
    "the keyboard and a screen reader reach it at all times",
  );
  const shown = RAIL_RULES.filter((r) => r.selectors.some((s) => s.includes(".tree-toggle")) && r.declarations.some((d) => d.property === "opacity" && d.value === "1"));
  assert.deepEqual(shown.map((r) => r.selectors), [
    [".tree-node:hover > .tree-toggle", ".task:focus-visible ~ .tree-toggle", ".tree-toggle:focus-visible", '.tree-toggle[aria-expanded="false"]'],
  ]);
  // Then the arrow is large and the state's word under it can't be seen. A
  // screen reader hears it all the same.
  for (const where of [".tree-node:hover > .tree-toggle", ".task:focus-visible ~ .tree-toggle", ".tree-toggle:focus-visible"]) {
    assert.equal(declared(where, "--arrow"), "14px", where);
  }
  for (const where of [".branch:hover .state-word", ".branch:has(:focus-visible) .state-word"]) {
    const rules = RAIL_RULES.filter((r) => r.selectors.includes(where)).map((r) => r.declarations.map((d) => `${d.property}: ${d.value}`));
    assert.deepEqual(rules, [["opacity: 0"]], where);
  }
});

test("a toggle and its large arrow show at all times where a finger can press, after the state's word", () => {
  // These are all the rules there are for a finger: cascade.ts reads none of
  // them, so one more has to be named here.
  assert.deepEqual(
    TOUCH_RULES.map((r) => r.selectors),
    [
      [".tree-toggle"],
      [".branch > .task", ".branch > .task.closed"],
      [".task-children .tree-stuck ~ .state-word .word-rest", ".snug .task-folded ~ .state-word .word-rest", ".snug .tree-stuck ~ .state-word", ".snug .task-children .task-folded ~ .state-word"],
      [".branch:hover .state-word", ".branch:has(:focus-visible) .state-word"],
    ],
  );
  const alone = readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css").filter((n) => n.type === "rule" && n.media === "(hover: none)");
  assert.equal(alone.length, 0, "and none under the shorter condition, which cascade.ts skips too");
  const said = (selector: string) => TOUCH_RULES.filter((r) => r.selectors.includes(selector)).flatMap((r) => r.declarations.map((d) => `${d.property}: ${d.value}`));
  assert.deepEqual(said(".tree-toggle"), ["--arrow: 14px", "justify-items: center", "opacity: 1"]);
  // The row's words end where the toggle begins, so the word stays.
  assert.deepEqual(said(".branch > .task"), ["padding-right: var(--s-5)"]);
  assert.deepEqual(said(".branch > .task.closed"), ["padding-right: var(--s-5)"]);
  assert.deepEqual(said(".branch:hover .state-word"), ["opacity: 1"]);
  assert.deepEqual(said(".branch:has(:focus-visible) .state-word"), ["opacity: 1"]);
  assert.equal(declared(".tree-toggle", "width"), "24px", "as wide as that room");
});

test("a toggle is its row's last 24 pixels, as tall as the row, with its ring inside, and at rest a collapsed row's word keeps 4 pixels off the small arrow", () => {
  assert.deepEqual(
    ["top", "right", "width", "height", "--arrow", "justify-items"].map((p) => declared(".tree-toggle", p)),
    ["0", "0", "24px", declared(".task", "height"), "8px", "end"],
  );
  assert.deepEqual(
    [declared(".task.selected", "box-shadow"), declared(".task.selected", "position"), declared(".task.selected ~ .tree-toggle", "border")],
    ["0 0 0 1px var(--rail-selected-line)", "relative", undefined],
    "the selected row's line lies round it, outside its fill and the toggle's",
  );
  assert.deepEqual(
    ["border", "border-left", "border-radius"].map((p) => declared(".task:focus-visible ~ .tree-toggle", p)),
    ["2px solid var(--accent)", "0", "0 var(--r-2) var(--r-2) 0"],
    "and on a row with the focus with its ring",
  );
  assert.deepEqual(
    ["border", "border-left", "border-radius", "mask"].map((p) => declared(".task.holds-selected:not(:focus-visible) ~ .tree-toggle:not(:focus-visible)", p)),
    ["1px solid transparent", "0", "0 var(--r-2) var(--r-2) 0", "linear-gradient(var(--rail-ink) 0 0) padding-box"],
    "a dashed line is the row's own, with the fill inside it, and a ring is whole",
  );
  // The toggle's own ring is round on every row, a selected one too: the toggle
  // is round, and only the two rules above give it a straight side, neither of
  // them while it has the focus itself.
  assert.equal(declared(".tree-toggle", "border-radius"), "var(--r-2)");
  const corners = (readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css").filter((n) => n.type === "rule") as StyleRule[]).filter(
    (r) => r.selectors.some((s) => /\.tree-toggle[^ >~+]*$/.test(s)) && r.declarations.some((d) => /^border-.*radius$/.test(d.property)),
  );
  assert.deepEqual(
    corners.flatMap((r) => r.selectors),
    [".tree-toggle", ".task:focus-visible ~ .tree-toggle", ".task.holds-selected:not(:focus-visible) ~ .tree-toggle:not(:focus-visible)"],
    "nothing else gives a toggle corners, so its own ring is round on a selected row",
  );
  // No rule, for a finger or not, takes a part of the toggle from a press, on a
  // dashed row or any other. A mask doesn't.
  const lessened = ["pointer-events", "clip-path", "clip", "visibility", "transform", "scale"];
  const cut = (readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css").filter((n) => n.type === "rule") as StyleRule[]).filter(
    (r) => r.selectors.some((s) => /\.tree-(toggle|node|children)[^ >~+]*$/.test(s)) && r.declarations.some((d) => lessened.includes(d.property) || (d.property === "display" && d.value === "none")),
  );
  assert.deepEqual(cut.map((r) => r.selectors), [], "the whole toggle takes presses");
  const at = (selector: string) => RAIL_RULES.findIndex((r) => r.selectors.length === 1 && r.selectors[0] === selector);
  assert.ok(at(".task:focus-visible ~ .tree-toggle") > at(".task.selected ~ .tree-toggle"), "on a selected row the ring wins, being the later rule");
  assert.equal(declared(".tree-toggle:focus-visible", "outline-offset"), "-2px", "the part that scrolls would cut a ring outside it");
  const side = Number.parseFloat((declared(".task", "padding") ?? "").split(" ")[1] ?? "");
  const edge = Number.parseFloat((declared(".task", "border") ?? "").split(" ")[0] ?? "");
  const end = Number.parseFloat(declared(".task.closed", "padding-right") ?? "");
  assert.equal(edge + end - 8, 4, "after the arrow's 8 pixels");
  assert.equal(end - side, 4, "the name gives up no more than the air");
});

test("a press on a toggle folds and opens no session, and one anywhere else on the row opens it and folds nothing", async () => {
  const tasks = [task("A", { created: ago(HOUR) }), task("B", { created: ago(MINUTE) })];
  const chosen: string[] = [];
  await mounted(listOf(doc(tasks), { lineage: lineage([WS, links(link("B", "A"))]), onSelect: (id) => chosen.push(id) }), async (root) => {
    const toggle = () => one(byClass(root, "tree-toggle"), "toggle");
    const arrow = () => one(kids(toggle(), "svg"), "arrow");
    // The toggle stands beside the row's button, not in it, so a press goes to
    // one of the two.
    assert.ok(!elements(row(root, "A")).includes(toggle()));
    // It's a button Tab stops at, and the styles know a row that has one.
    assert.equal(toggle().localName, "button");
    assert.deepEqual([toggle().hasAttribute("tabindex"), toggle().hasAttribute("disabled")], [false, false]);
    assert.ok((toggle().parentNode as FakeElement).hasClass("branch"));
    assert.equal(byClass(root, "branch").length, 1, "the session with none under it isn't one");
    for (const target of [toggle, arrow, () => one(elements(arrow()).filter((e) => e.localName === "path"), "drawn arrow")]) {
      const before = rows(root).length;
      await click(target());
      assert.notEqual(rows(root).length, before, "it folds");
      assert.deepEqual(chosen, [], "and opens nothing");
    }
    assert.equal(rows(root).length, 1, "folded");
    assert.ok(row(root, "A").hasClass("closed"), "the styles know a collapsed row by this");
    for (const part of ["task-name", "state-word", "task-folded", "mark"]) {
      chosen.length = 0;
      await click(one(byClass(row(root, "A"), part), part));
      assert.deepEqual(chosen, ["A"], part);
      assert.equal(rows(root).length, 1, `${part}: still folded`);
    }
  });
});

// Where the arrow can be pressed only a browser tells: installed.test.mjs does.
test("the list's scrollbar has 7 of the 8 pixels beside the rows to itself, scrolled or not, the selected row's line the first, and there's no sideways one", () => {
  const list = ".task-list .rail-scroll";
  assert.deepEqual(
    ["padding-right", "scrollbar-gutter", "scrollbar-width", "scrollbar-color", "overflow-x"].map((p) => declared(list, p)),
    ["1px", "stable", "auto", "auto", "hidden"],
  );
  assert.equal(declared(`${list}::-webkit-scrollbar`, "width"), "7px");
  assert.deepEqual(
    ["background", "background-clip", "border-right"].map((p) => declared(`${list}::-webkit-scrollbar-thumb`, p)),
    ["var(--rail-line)", "padding-box", "1px solid transparent"],
    "its thumb is seen at rest too, 6 pixels wide",
  );
});

test("a list of one workspace has no line that names it, and says it to a screen reader", async () => {
  const one = [task("a"), task("b")];
  await mounted(listOf(doc(one)), async (root) => {
    assert.equal(byClass(root, "tree-group-name").length, 0);
    assert.deepEqual(groups(root).map((g) => g.getAttribute("aria-label")), ["tsuku"]);
    await click(control(root, "flat"));
    assert.equal(byClass(root, "task-workspace").length, 0, "nor do its rows in the flat run");
  });
  await mounted(listOf(doc([...one, task("c", { workspace_root: OTHER })])), async (root) => {
    assert.equal(byClass(root, "tree-group-name").length, 2, "with several, each is named");
    await click(control(root, "flat"));
    assert.equal(byClass(root, "task-workspace").length, 3, "and each row in the flat run names its own");
  });
});

test("the count is as high in every state: a fixed 32 pixels, on one line, with a border whether it's selected or not", () => {
  assert.equal(declared(".rail-waiting", "height"), "32px");
  assert.equal(declared(".rail-waiting", "border"), "1px solid transparent");
  for (const r of RAIL_RULES.filter((r) => r.selectors.some((s) => /^\.rail-waiting[.:]/.test(s)))) {
    for (const d of r.declarations) {
      assert.ok(!/^(height|min-height|max-height|margin|padding|border|border-width|line-height|font-size)/.test(d.property) || d.property === "border-color", `${r.selectors.join(", ")} sets ${d.property}`);
    }
  }
});

test("nothing draws a line between the title bar and the list", () => {
  for (const r of RAIL_RULES.filter((r) => r.selectors.some((s) => s === ".topbar" || s === ".tasks" || s === ".column.tasks"))) {
    for (const d of r.declarations) {
      assert.ok(!/^(border(-top|-bottom)?|box-shadow|outline)$/.test(d.property) || d.value === "0" || d.value === "none", `${r.selectors.join(", ")} sets ${d.property}: ${d.value}`);
    }
  }
});

test("a row's description says in full what its line has no room for", async () => {
  const sentence = "This session's niwa instance is gone, so it can't take messages.";
  const tasks = [
    task("manager", { created: ago(3 * HOUR) }),
    task("checks", { mark: "your_turn", created: ago(9 * MINUTE) }),
    task("refused", { mark: "your_turn", created: ago(MINUTE), can_message: false, message_reason: "instance-gone", message_sentence: sentence }),
    task("elsewhere", { created: null, workspace_root: OTHER }),
  ];
  const tree = lineage([WS, links(link("checks", "manager"))], [OTHER, { state: "unreadable" }]);
  const line = "Waiting on checks: build, lint and a third whose name is far too long for the row";
  const fresh: SessionWaits = new Map([["checks", { kind: "other", mark: "wait", line }]]);
  await mounted(listOf(doc(tasks), { lineage: tree, waits: fresh }), async (root, redraw) => {
    assert.equal(said(row(root, "manager")), "Started by you, 3 hours ago. In tsuku. One session under it.");
    assert.equal(said(row(root, "checks")), `${line}. Started by manager, 9 minutes ago. In tsuku.`);
    assert.equal(said(row(root, "refused")), `${sentence} Started by you, 1 minute ago. In tsuku.`);
    // With its workspace's lineage unreadable the row doesn't say who
    // started it; with no creation time, it doesn't say when.
    assert.equal(said(row(root, "elsewhere")), "In koto.");
    for (const r of rows(root)) {
      assert.ok(!r.textContent.includes("Waiting on checks"), `the row draws the wait: ${r.textContent}`);
    }
    // A wait line kept from before a read that failed says so.
    const stale: SessionWaits = new Map([["checks", { kind: "other", mark: "wait", line, stale: true }]]);
    await redraw(listOf(doc(tasks), { lineage: tree, waits: stale }));
    assert.equal(said(row(root, "checks")), `${line}. ${STALE_TITLE}. Started by manager, 9 minutes ago. In tsuku.`);
  });
});

test("every tree node with children collapses and expands, and its whole subtree hides and comes back", async () => {
  const tasks = [
    task("A", { created: ago(3 * HOUR) }),
    task("B", { created: ago(2 * HOUR) }),
    task("C", { created: ago(HOUR) }),
    task("D", { created: ago(30 * MINUTE) }),
    task("lone", { created: ago(MINUTE) }),
  ];
  const tree = lineage([WS, links(link("B", "A"), link("C", "B"), link("D", "A"))]);
  const selected: string[] = [];
  const toggles = (root: FakeElement) => byClass(root, "tree-toggle");
  const toggleOf = (root: FakeElement, name: string) =>
    one(
      toggles(root).filter((t) => [toggleLabel(name, true), toggleLabel(name, false)].includes(t.getAttribute("aria-label") ?? "")),
      `toggle for ${name}`,
    );
  await mounted(listOf(doc(tasks), { lineage: tree, onSelect: (id) => selected.push(id) }), async (root, redraw) => {
    assert.deepEqual(drawn(root), ["tsuku: lone, A[D, B[C]]"], "every node opens expanded");
    assert.deepEqual(
      toggles(root).map((t) => t.getAttribute("aria-label")),
      [toggleLabel("A", true), toggleLabel("B", true)],
      "a toggle for each node with children, none for a leaf",
    );
    for (const t of toggles(root)) {
      assert.equal(t.localName, "button");
      assert.equal(t.getAttribute("type"), "button");
      assert.equal(t.getAttribute("aria-expanded"), "true");
    }

    // Collapsing the deeper node hides only its own subtree.
    await click(toggleOf(root, "B"));
    assert.deepEqual(drawn(root), ["tsuku: lone, A[D, B]"]);
    assert.equal(toggleOf(root, "B").getAttribute("aria-expanded"), "false");
    assert.equal(toggleOf(root, "B").getAttribute("aria-label"), toggleLabel("B", false));
    assert.equal(part(row(root, "B"), "task-folded"), "+1", "a collapsed node counts what it hides");

    // Collapsing the top hides everything under it, at every depth.
    await click(toggleOf(root, "A"));
    assert.deepEqual(drawn(root), ["tsuku: lone, A"]);
    assert.deepEqual(rowNames(root), ["lone", "A"]);
    const folded = one(byClass(row(root, "A"), "task-folded"), "count of hidden sessions");
    assert.equal(folded.textContent, "+3");
    assert.match(said(row(root, "A")), / Three sessions hidden under it\.$/);
    assert.equal(selected.length, 0, "a toggle selects no session");

    // A refresh keeps what's collapsed.
    await redraw(listOf(doc([...tasks]), { lineage: tree, onSelect: (id) => selected.push(id) }));
    assert.deepEqual(drawn(root), ["tsuku: lone, A"], "still collapsed after a refresh");

    // Expanding the top brings back its subtree as it was left: B still
    // collapsed.
    await click(toggleOf(root, "A"));
    assert.deepEqual(drawn(root), ["tsuku: lone, A[D, B]"]);
    assert.equal(part(row(root, "A"), "task-folded"), null, "an expanded node counts nothing");
    await click(toggleOf(root, "B"));
    assert.deepEqual(drawn(root), ["tsuku: lone, A[D, B[C]]"], "and every row is back");
  });

  // The flat run has no nesting and so no toggles.
  await mounted(listOf(doc(tasks), { lineage: tree, viewStore: { get: () => "flat", set: () => {} } }), async (root) => {
    assert.equal(toggles(root).length, 0);
    assert.equal(rows(root).length, tasks.length);
  });
});

test("a collapsed node that holds the selected session says so, and one that doesn't says nothing", async () => {
  const tasks = [
    task("A", { created: ago(3 * HOUR) }),
    task("B", { created: ago(2 * HOUR) }),
    task("C", { created: ago(HOUR) }),
    task("D", { created: ago(30 * MINUTE) }),
    task("E", { created: ago(20 * MINUTE) }),
    task("F", { created: ago(10 * MINUTE) }),
  ];
  const tree = lineage([WS, links(link("B", "A"), link("C", "B"), link("D", "A"), link("F", "E"))]);
  const toggleOf = (root: FakeElement, name: string) =>
    one(
      byClass(root, "tree-toggle").filter((t) => [toggleLabel(name, true), toggleLabel(name, false)].includes(t.getAttribute("aria-label") ?? "")),
      `toggle for ${name}`,
    );
  const holds = (r: FakeElement) => r.hasClass("holds-selected");
  await mounted(listOf(doc(tasks), { lineage: tree, selected: "C" }), async (root, redraw) => {
    assert.ok(!holds(row(root, "A")) && !holds(row(root, "B")), "an expanded node marks nothing");

    // Collapsing the node right above the selected session.
    await click(toggleOf(root, "B"));
    assert.ok(holds(row(root, "B")), "a collapsed node that holds the selected session is marked");
    assert.match(said(row(root, "B")), / One session hidden under it, the selected one\.$/);
    assert.ok(!holds(row(root, "A")), "an expanded ancestor marks nothing");

    // Collapsing further up moves the mark to the node that now hides it.
    await click(toggleOf(root, "A"));
    assert.ok(holds(row(root, "A")), "the outermost collapsed node holds the selected session and is marked");
    assert.match(said(row(root, "A")), / Three sessions hidden under it, the selected one among them\.$/);

    // A collapsed node that doesn't hold the selection says only its count.
    await click(toggleOf(root, "E"));
    assert.ok(!holds(row(root, "E")), "a collapsed node that doesn't hold the selected session is not marked");
    assert.match(said(row(root, "E")), / One session hidden under it\.$/);

    // Selecting from elsewhere (Overview or the Waiting screen) marks the node that
    // hides the new selection, and the selected row itself is never marked.
    await redraw(listOf(doc(tasks), { lineage: tree, selected: "F" }));
    assert.ok(holds(row(root, "E")), "a selection made elsewhere marks the collapsed node that holds the selected session");
    assert.ok(!holds(row(root, "A")), "the old holder is no longer marked");
    await redraw(listOf(doc(tasks), { lineage: tree, selected: "A" }));
    assert.ok(!holds(row(root, "A")), "a selected collapsed node is selected, not marked");
    assert.ok(row(root, "A").hasClass("selected"));

    // Expanding brings the selected row back, and the mark goes.
    await redraw(listOf(doc(tasks), { lineage: tree, selected: "C" }));
    await click(toggleOf(root, "A"));
    assert.ok(holds(row(root, "B")), "B still holds the selected session");
    await click(toggleOf(root, "B"));
    assert.ok(!holds(row(root, "B")), "an expanded node marks nothing");
    assert.ok(row(root, "C").hasClass("selected"));
  });
});

test("past the hundredth level a collapsed node hides the rows that follow it in the deepest list", async () => {
  const tasks = Array.from({ length: 120 }, (_, i) => task(`n${i}`, { created: ago((120 - i) * MINUTE) }));
  const tree = lineage([WS, links(...tasks.slice(1).map((t, i) => link(t.id, `n${i}`)))]);
  await mounted(listOf(doc(tasks), { lineage: tree }), async (root) => {
    assert.equal(rows(root).length, 120);
    const deep = one(
      byClass(root, "tree-toggle").filter((t) => t.getAttribute("aria-label") === toggleLabel("n104", true)),
      "toggle at level 105",
    );
    await click(deep);
    assert.equal(rows(root).length, 105, "n105 to n119 are hidden");
    assert.equal(part(row(root, "n104"), "task-folded"), "+15");
    assert.equal(itemOf(row(root, "n104")).getAttribute("aria-level"), "105");
  });
});

test("arrange takes the order the tree's siblings are drawn in, and the band stays newest first", () => {
  const asks = { mark: "waiting" as const, wait: { kind: "dialog" as const, card: false } };
  const tasks = [
    task("b", { ...asks, created: ago(HOUR) }),
    task("a", { ...asks, created: ago(MINUTE) }),
    task("c", { ...asks, created: ago(DAY) }),
    task("c2", { created: ago(2 * HOUR) }),
    task("c1", { created: ago(3 * HOUR) }),
  ];
  const tree = lineage([WS, links(link("c2", "c"), link("c1", "c"))]);
  const names = (nodes: TreeNode[]): string => nodes.map((n) => (n.children.length > 0 ? `${n.task.name}[${names(n.children)}]` : n.task.name)).join(", ");
  assert.equal(names(arrange(tasks, tree, NAMES).groups[0]?.nodes ?? []), "a, b, c[c2, c1]", "newest first by default");
  const byName = arrange(tasks, tree, NAMES, false, (x, y) => x.name.localeCompare(y.name));
  assert.equal(names(byName.groups[0]?.nodes ?? []), "a, b, c[c1, c2]", "the given order, at every level");
  assert.deepEqual(banded(byName), ["a", "b", "c"], "the band is newest first whatever order the tree takes");
  const reversed = arrange(tasks, tree, NAMES, false, (x, y) => y.name.localeCompare(x.name));
  assert.deepEqual(banded(reversed), ["a", "b", "c"]);
  assert.equal(names(reversed.groups[0]?.nodes ?? []), "c[c2, c1], b, a");
});

test("a gone session sorts after every live sibling, newest first within each, in the tree and the flat run", async () => {
  const tasks = [
    task("live-old", { created: ago(DAY) }),
    task("gone-new", { mark: "gone", created: ago(MINUTE) }),
    task("live-new", { mark: "your_turn", created: ago(HOUR) }),
    task("gone-old", { mark: "gone", created: ago(2 * DAY) }),
    task("gone-parent", { mark: "gone", created: ago(3 * HOUR) }),
    task("kid-gone", { mark: "gone", created: ago(2 * HOUR) }),
    task("kid-live", { created: ago(4 * HOUR) }),
    task("k-gone", { mark: "gone", workspace_root: OTHER, created: ago(MINUTE) }),
    task("k-live", { workspace_root: OTHER, created: ago(DAY) }),
  ];
  const tree = lineage([WS, links(link("kid-gone", "gone-parent"), link("kid-live", "gone-parent"))], [OTHER, links()]);
  await mounted(listOf(doc(tasks), { lineage: tree }), async (root) => {
    assert.deepEqual(
      drawn(root),
      ["tsuku: live-new, live-old, gone-new, gone-parent[kid-live, kid-gone], gone-old", "koto: k-live, k-gone"],
      "gone last at every level, and a gone parent keeps its children under it",
    );
    assert.deepEqual(entryNames(root, "Can't tell or gone"), ["gone-new", "k-gone", "kid-gone", "gone-parent", "gone-old"]);
    assert.equal(part(row(root, "gone-new"), "state-word"), "Session gone");
    assert.equal(one(byClass(row(root, "gone-new"), "mark").filter((m) => m.hasClass("mark-gone")), "gone mark").localName, "span");

    await click(control(root, "flat"));
    // live-old and k-live were created together, so they go by id.
    assert.deepEqual(rowNames(root), ["live-new", "kid-live", "k-live", "live-old", "gone-new", "k-gone", "kid-gone", "gone-parent", "gone-old"]);
  });
  // The band keeps the plain order; goneLast changes nothing among
  // sessions that aren't gone.
  const live = tasks.filter((t) => t.mark !== "gone");
  assert.deepEqual([...live].sort(goneLast(newestFirst)), [...live].sort(newestFirst));
  assert.deepEqual(banded(arrange([task("g", { mark: "gone" })], lineage([WS, links()]), NAMES)), []);
  assert.equal(arrange(tasks, tree, NAMES, false, goneLast(newestFirst)).working, 3, "a gone session isn't counted as working");
});

// BUNKI_TASK_LIST_DOC names the task list document bunki-core served in the
// end-to-end test (BUNKI_E2E_TASK_LIST there): the fixture's task and a
// session niwa says is gone. The rail drawn from it puts Session gone last in
// its workspace and keeps it out of what's listed as waiting.
test("the rail draws the end-to-end task list's gone session last, as Session gone, and out of the band", { skip: process.env["BUNKI_TASK_LIST_DOC"] === undefined }, async () => {
  const served = JSON.parse(readFileSync(process.env["BUNKI_TASK_LIST_DOC"] ?? "", "utf8")) as TaskListDoc;
  const gone = served.tasks.filter((t) => t.mark === "gone");
  assert.equal(gone.length, 1, "the served list holds one gone session");
  const goneTask = gone[0] as TaskEntry;
  const others = served.tasks.filter((t) => t.mark !== "gone");
  assert.ok(others.length > 0, "the served list holds the fixture's task too");
  await mounted(listOf(served, { names: new Map() }), async (root) => {
    const group = one(
      groups(root).filter((g) => rows(g).some((r) => part(r, "task-name") === goneTask.name)),
      "the gone session's workspace",
    );
    const names = rows(group).map((r) => part(r, "task-name") ?? "");
    assert.equal(names.at(-1), goneTask.name, `the gone session is the workspace's last row: ${names.join(", ")}`);
    for (const t of others.filter((o) => o.workspace_root === goneTask.workspace_root)) {
      assert.ok(names.indexOf(t.name) < names.indexOf(goneTask.name), `${t.name} is above the gone session`);
    }
    const last = row(root, goneTask.name);
    assert.equal(part(last, "state-word"), "Session gone");
    assert.equal(byClass(last, "mark").filter((m) => m.hasClass("mark-gone")).length, 1, "the row draws the gone mark, m-gone");
    assert.ok(entryNames(root, "Can't tell or gone").includes(goneTask.name), "the gone session is in Overview's last group");
    console.log(`the served list's gone session ${goneTask.name} is the last row of its workspace: ${names.join(", ")}`);
  });
});

// The rows of `niwa sessions --json` from a niwa built from main at
// f506ff840, the first with dispatch_role (testdata/niwa's
// main-f506ff840-dispatch-role, whose README says how it was made), as task
// entries: each row's name, creation time and role as niwa gave them. Which
// session dispatched which comes from lineage, and whether one runs from the
// harness, so the tests below give those.
const ROLE_FIXTURE = (() => {
  type Row = { session: { session_name: string }; created: string; dispatch_role: string };
  const listing = JSON.parse(readFileSync(new URL("../../testdata/niwa/main-f506ff840-dispatch-role/stdout.txt", import.meta.url), "utf8")) as { sessions: Row[] };
  return listing.sessions.map(
    (r): TaskEntry => ({
      id: r.session.session_name,
      name: r.session.session_name,
      created: r.created,
      agent: "claude",
      workspace_root: WS,
      mark: r.session.session_name.startsWith("stopped-") ? "not_running" : "your_turn",
      dispatch_role: r.dispatch_role as DispatchRole,
    }),
  );
})();

const ROLE_TREE = lineage([WS, links(link("lane-manager", "lead-director"), link("lane-unit", "lane-manager"), link("solo-manager-unit", "solo-manager"))]);

// topOf is the names of a workspace's top level as arrange orders it.
function topOf(tasks: TaskEntry[], tree: LineageByRoot = lineage([WS, links()])): string[] {
  return arrange(tasks, tree, NAMES).groups[0]?.nodes.map((n) => n.task.name) ?? [];
}

test("the role fixture is niwa's listing with a session of each role, none among them", () => {
  assert.equal(ROLE_FIXTURE.length, 11);
  assert.deepEqual(Object.fromEntries(ROLE_FIXTURE.map((t) => [t.name, t.dispatch_role])), {
    "lead-director": "director",
    "stopped-director": "director",
    "lane-manager": "manager",
    "solo-manager": "manager",
    "stopped-manager": "manager",
    "lane-unit": "worker",
    "solo-manager-unit": "worker",
    "lone-worker": "worker",
    "stopped-worker": "worker",
    "no-role-dispatch": "none",
    "hook-session": "none",
  });
});

test("the tree's top level is directors, managers with no director, workers, then every Not running session in the same order", async () => {
  await mounted(listOf(doc(ROLE_FIXTURE), { lineage: ROLE_TREE }), async (root) => {
    assert.deepEqual(drawn(root), [
      "tsuku: lead-director[lane-manager[lane-unit]], solo-manager[solo-manager-unit], hook-session, no-role-dispatch, lone-worker, stopped-director, stopped-manager, stopped-worker",
    ]);
  });
});

test("a Not running director comes after a running worker", () => {
  const tasks = [
    task("stopped-director", { mark: "not_running", dispatch_role: "director", created: ago(MINUTE) }),
    task("old-worker", { mark: "working", dispatch_role: "worker", created: ago(DAY) }),
  ];
  assert.deepEqual(topOf(tasks), ["old-worker", "stopped-director"]);
});

test("each role group and each Not running group is newest first", () => {
  const tasks = [
    task("w-old", { dispatch_role: "worker", created: ago(DAY) }),
    task("d-old", { dispatch_role: "director", created: ago(DAY) }),
    task("m-new", { dispatch_role: "manager", created: ago(MINUTE) }),
    task("w-new", { dispatch_role: "worker", created: ago(MINUTE) }),
    task("d-new", { dispatch_role: "director", created: ago(MINUTE) }),
    task("m-old", { dispatch_role: "manager", created: ago(DAY) }),
    task("sd-old", { mark: "not_running", dispatch_role: "director", created: ago(2 * DAY) }),
    task("sd-new", { mark: "not_running", dispatch_role: "director", created: ago(2 * MINUTE) }),
    task("sm", { mark: "not_running", dispatch_role: "manager", created: ago(3 * DAY) }),
    task("sw-old", { mark: "not_running", dispatch_role: "worker", created: ago(2 * DAY) }),
    task("sw-new", { mark: "not_running", dispatch_role: "worker", created: ago(30 * SECOND) }),
  ];
  assert.deepEqual(topOf(tasks), ["d-new", "d-old", "m-new", "m-old", "w-new", "w-old", "sd-new", "sd-old", "sm", "sw-new", "sw-old"]);
});

test("a session with role none, or with no role beside sessions that have one, sits with the workers", () => {
  const tasks = [
    task("no-field", { created: ago(MINUTE) }),
    task("none", { dispatch_role: "none", created: ago(2 * MINUTE) }),
    task("worker", { dispatch_role: "worker", created: ago(3 * MINUTE) }),
    task("manager", { dispatch_role: "manager", created: ago(DAY) }),
    task("stopped-none", { mark: "not_running", dispatch_role: "none", created: ago(30 * SECOND) }),
  ];
  assert.deepEqual(topOf(tasks), ["manager", "no-field", "none", "worker", "stopped-none"]);
});

test("the role comes only from dispatch_role, never from a name or children", () => {
  const tasks = [
    task("director-by-name", { dispatch_role: "worker", created: ago(MINUTE) }),
    task("has-children", { dispatch_role: "none", created: ago(2 * MINUTE) }),
    task("child", { dispatch_role: "worker", created: ago(3 * MINUTE) }),
    task("manager", { dispatch_role: "manager", created: ago(DAY) }),
  ];
  assert.deepEqual(topOf(tasks, lineage([WS, links(link("child", "has-children"))])), ["manager", "director-by-name", "has-children"]);
});

test("with a niwa that reports no role the tree is as it was: Not running sessions keep their place", async () => {
  const tasks = [
    task("stopped-new", { mark: "not_running", created: ago(MINUTE) }),
    task("running-old", { mark: "working", created: ago(DAY) }),
    task("gone-newest", { mark: "gone", created: ago(SECOND) }),
  ];
  await mounted(listOf(doc(tasks), { lineage: lineage([WS, links()]) }), async (root) => {
    assert.deepEqual(drawn(root), ["tsuku: stopped-new, running-old, gone-newest"]);
  });
  assert.deepEqual(topOf(tasks), ["gone-newest", "stopped-new", "running-old"], "newest first by default, as before");
});

test("grouping by role leaves subtrees, collapse, the flat run and gone sessions as they were", async () => {
  const tasks = [...ROLE_FIXTURE, task("gone-director", { mark: "gone", dispatch_role: "director", created: "2026-12-17T11:00:00Z" })];
  const toggleOf = (root: FakeElement, name: string) =>
    one(
      byClass(root, "tree-toggle").filter((t) => [toggleLabel(name, true), toggleLabel(name, false)].includes(t.getAttribute("aria-label") ?? "")),
      `toggle for ${name}`,
    );
  await mounted(listOf(doc(tasks), { lineage: ROLE_TREE }), async (root) => {
    assert.deepEqual(drawn(root), [
      "tsuku: lead-director[lane-manager[lane-unit]], solo-manager[solo-manager-unit], hook-session, no-role-dispatch, lone-worker, stopped-director, stopped-manager, stopped-worker, gone-director",
    ]);
    await click(toggleOf(root, "lead-director"));
    assert.deepEqual(drawn(root), [
      "tsuku: lead-director, solo-manager[solo-manager-unit], hook-session, no-role-dispatch, lone-worker, stopped-director, stopped-manager, stopped-worker, gone-director",
    ]);
    assert.equal(part(row(root, "lead-director"), "task-folded"), "+2");
    await click(control(root, "flat"));
    assert.deepEqual(rowNames(root), [...tasks].sort(goneLast(newestFirst)).map((t) => t.name), "the flat run isn't grouped");
  });
});

test("with lineage unreadable every session is at the top level, still grouped by role", async () => {
  await mounted(listOf(doc(ROLE_FIXTURE), { lineage: lineage([WS, { state: "unreadable" }]) }), async (root) => {
    assert.deepEqual(drawn(root), [
      "tsuku: lead-director, solo-manager, lane-manager, hook-session, no-role-dispatch, lone-worker, solo-manager-unit, lane-unit, stopped-director, stopped-manager, stopped-worker",
    ]);
  });
});

// How every control answers the pointer is answers.test.tsx's.
test("the rail's Tree and Flat switch has the page's focus ring, outside the button, and nothing around it cuts it off", async () => {
  assert.equal(declared(".rail-view-part:focus-visible", "outline-offset"), undefined);
  // What the switch lies in, up to the list's own part of the window. The first
  // three are held against what's drawn, below. Frame.tsx draws the last two,
  // which nothing here reads: when a class is renamed there, change it here by
  // hand, or this no longer looks at that element.
  const around = ["rail-view", "rail-header", "task-list", "rail-list", "tasks"];
  await mounted(listOf(doc([task("one")])), async (root) => {
    const list = one(byClass(root, "task-list"), "list");
    const seen: string[] = [];
    for (let e = control(root, "tree").parentNode as FakeElement; ; e = e.parentNode as FakeElement) {
      seen.push(e.getAttribute("class") ?? e.localName);
      if (e === list) {
        break;
      }
    }
    assert.deepEqual(seen, around.slice(0, 3), "the elements around the switch");
  });
  // Under any condition, and on the element itself, not on what's drawn in it.
  const cuts = (readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css").filter((n) => n.type === "rule") as StyleRule[]).flatMap((r) =>
    r.selectors
      .filter((s) => new RegExp(`\\.(${around.join("|")})(?![-\\w])[^ >~+]*$`).test(s) && !s.includes("::"))
      .flatMap((s) => r.declarations.filter((d) => /^(overflow(-[xy])?|clip-path|clip|contain|mask)$/.test(d.property)).map((d) => `${s} ${d.property}: ${d.value}`)),
  );
  assert.deepEqual(cuts, [".tasks overflow: visible"]);
  // The list's part of the window is a .column too, which scrolls, so the rule
  // that lets it show what sticks out comes later.
  const at = (selector: string, property: string) => RAIL_RULES.findIndex((r) => r.selectors.includes(selector) && r.declarations.some((d) => d.property === property));
  assert.ok(at(".column", "overflow-y") >= 0 && at(".tasks", "overflow") > at(".column", "overflow-y"));
});
