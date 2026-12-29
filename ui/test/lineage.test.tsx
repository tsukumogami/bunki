// Lineage on the page: which task is drawn under which, and when the page
// asks the core for it. The page is rendered into a fake DOM (see dom.ts)
// with node:test's mocked timers and a fake core answering its fetches.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { CHANGES_PATH, LINEAGE_TIMEOUT_MS, lineagePath, type Fetch } from "../src/api";
import { App, POLL_MS } from "../src/App";
import { withNeeds } from "./needsfake";
import { arrange, lineageRoots, type LineageByRoot, type RootLineage, type TreeNode } from "../src/lineage";
import { TREE_UNREADABLE } from "../src/SessionTree";
import type { Lineage, LineageLink, TaskEntry, TaskList as TaskListDoc } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const WS = "/work/ws";
const OTHER = "/work/other";

function task(id: string, name: string, root = WS): TaskEntry {
  return { id, name, created: "2026-11-30T10:00:00Z", agent: "claude", workspace_root: root, mark: "working" };
}

function json(doc: unknown, status = 200): Response {
  return new Response(JSON.stringify(doc), { status, headers: { "Content-Type": "application/json" } });
}

function link(id: string, parent: string): LineageLink {
  return { id, parent };
}

// ok is a root's lineage answer with these links.
function ok(root: string, ...links: LineageLink[]): () => Response {
  const doc: Lineage = { schema: "bunki.lineage/v1", workspace_root: root, status: "ok", links };
  return () => json(doc);
}

// FakeCore answers the task list from its tasks and each root's lineage
// from the answer set for it, a 404 when there's none. A held path waits
// until it's released and ignores the abort, like a core that took the
// request and went quiet.
class FakeCore {
  tasks: TaskEntry[] = [];
  lineage = new Map<string, () => Response>();
  calls: string[] = [];
  private holding = new Set<string>();
  private waiting = new Map<string, (() => void)[]>();

  readonly fetch: Fetch = async (input) => {
    this.calls.push(input);
    if (this.holding.has(input)) {
      await new Promise<void>((resolve) => {
        this.waiting.set(input, [...(this.waiting.get(input) ?? []), resolve]);
      });
    }
    if (input === "/api/tasks") {
      const doc: TaskListDoc = { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: this.tasks };
      return json(doc);
    }
    for (const [root, answer] of this.lineage) {
      if (input === lineagePath(root)) {
        return answer();
      }
    }
    return new Response("not found", { status: 404 });
  };

  hold(path: string): void {
    this.holding.add(path);
  }

  release(path: string): void {
    this.holding.delete(path);
    const waiting = this.waiting.get(path) ?? [];
    this.waiting.delete(path);
    for (const go of waiting) {
      go();
    }
  }

  // callsSince leaves out the change count read every second, which
  // test/changes.test.tsx covers.
  callsSince(n: number): string[] {
    return this.calls.slice(n).filter((c) => c !== CHANGES_PATH).sort();
  }

  // asked counts the requests for path since call n.
  asked(path: string, n = 0): number {
    return this.calls.slice(n).filter((c) => c === path).length;
  }
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

interface Page {
  text(): string;
  // shape is the task list as drawn, every workspace's group in turn: one
  // entry per top-level row, a row with tasks under it written
  // "name[child[grandchild], child]". It fails when a group holds anything
  // but task buttons in nested lists, when a row has no mark or reports a
  // level other than its depth, or when the rows aren't the listed tasks,
  // each once.
  shape(): string[];
  // home is what waits as drawn: the count over the list, null when it shows
  // no number, and the names on the home view in order.
  home(): { count: string | null; names: string[] };
  refresh(): Promise<void>;
  tick(ms: number): Promise<void>;
}

function children(e: FakeElement, tag: string): FakeElement[] {
  return e.childNodes.filter((n): n is FakeElement => n instanceof FakeElement && n.localName === tag);
}

// rowName checks a task's button and returns its name.
function rowName(button: FakeElement): string {
  assert.ok(button.hasClass("task"), "a row is a button.task");
  const names = children(button, "span").filter((s) => s.hasClass("task-name"));
  const marks = children(button, "span").filter((s) => s.hasClass("mark"));
  assert.equal(names.length, 1, "a row has one .task-name");
  assert.equal(marks.length, 1, "a row has its mark");
  return (names[0] as FakeElement).textContent;
}

async function withPage(
  t: TestContext,
  core: FakeCore,
  body: (page: Page) => Promise<void>,
  timers: ("setInterval" | "setTimeout")[] = ["setInterval"],
): Promise<void> {
  t.mock.timers.enable({ apis: timers });
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(<App fetchFn={withNeeds(core.fetch)} />);
  });
  await settle();

  const page: Page = {
    text: () => container.textContent,
    shape() {
      const navs = elements(container).filter((e) => e.localName === "nav" && e.hasClass("task-list"));
      assert.equal(navs.length, 1, "one nav.task-list");
      const scrolls = children(navs[0] as FakeElement, "div").filter((d) => d.hasClass("rail-scroll"));
      assert.equal(scrolls.length, 1, "one part that scrolls");
      const groups = children(scrolls[0] as FakeElement, "section").filter((s) => s.hasClass("tree-group"));
      const drawn: string[] = [];
      // item writes one row and the rows nested in it, and checks the level
      // the row reports is the depth it's drawn at.
      const item = (li: FakeElement, depth: number): string => {
        assert.equal(li.getAttribute("aria-level"), String(depth), "a row reports the depth it's drawn at");
        // The row sits beside its collapse toggle, when it has one.
        const nodes = children(li, "div").filter((d) => d.hasClass("tree-node"));
        assert.equal(nodes.length, 1, "one node per item");
        const buttons = children(nodes[0] as FakeElement, "button").filter((b) => b.hasClass("task"));
        assert.equal(buttons.length, 1, "one button per row");
        const name = rowName(buttons[0] as FakeElement);
        drawn.push(name);
        const nested = children(li, "ul");
        if (nested.length === 0) {
          return name;
        }
        assert.equal(nested.length, 1, "one nested list per row");
        const under = children(nested[0] as FakeElement, "li").map((c) => item(c, depth + 1));
        assert.ok(under.length > 0, "a nested list isn't empty");
        return `${name}[${under.join(", ")}]`;
      };
      const shape = groups.flatMap((group) => {
        const lists = children(group, "ul");
        assert.equal(lists.length, 1, "one list of tasks per workspace");
        const top = children(lists[0] as FakeElement, "li").map((li) => item(li, 1));
        assert.ok(top.length > 0, "a workspace's group isn't empty");
        return top;
      });
      const rows = elements(container).filter((e) => e.localName === "button" && e.hasClass("task"));
      assert.equal(rows.length, core.tasks.length, "as many rows as listed tasks");
      assert.deepEqual([...drawn].sort(), core.tasks.map((x) => x.name).sort(), "every listed task is drawn once");
      return shape;
    },
    home() {
      const homes = elements(container).filter((e) => e.localName === "section" && e.hasClass("home"));
      assert.equal(homes.length, 1, "one home view");
      const counts = elements(container).filter((e) => e.hasClass("rail-count"));
      const names = elements(homes[0] as FakeElement)
        .filter((e) => e.hasClass("home-name"))
        .map((e) => e.textContent);
      return { count: counts.length === 0 ? null : (counts[0] as FakeElement).textContent, names };
    },
    async refresh() {
      const found = elements(container).filter((e) => e.localName === "button" && e.textContent === "Refresh");
      assert.equal(found.length, 1, "one refresh control");
      await act(async () => {
        (found[0] as FakeElement).dispatchEvent(new FakeEvent("click"));
      });
      await settle();
    },
    async tick(ms) {
      await act(async () => {
        t.mock.timers.tick(ms);
      });
      await settle();
    },
  };

  try {
    await body(page);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
}

// family is a core listing alpha, beta and gamma in one workspace, whose
// lineage says alpha dispatched beta.
function family(): FakeCore {
  const core = new FakeCore();
  core.tasks = [task("t-a", "alpha"), task("t-b", "beta"), task("t-c", "gamma")];
  core.lineage.set(WS, ok(WS, link("t-b", "t-a")));
  return core;
}

const NESTED = ["alpha[beta]", "gamma"];
const FLAT = ["alpha", "beta", "gamma"];

function lineageOf(entries: [string, RootLineage][]): LineageByRoot {
  return new Map(entries);
}

// written is a node and everything under it, as "id[child[grandchild],child]".
function written(node: TreeNode): string {
  return node.children.length === 0 ? node.task.id : `${node.task.id}[${node.children.map(written).join(",")}]`;
}

// count is how many tasks nodes hold, at any depth.
function count(nodes: TreeNode[]): number {
  return nodes.reduce((n, node) => n + 1 + count(node.children), 0);
}

test("arrange draws a task under the task that dispatched it, to any depth", () => {
  const tasks = [task("a", "a"), task("b", "b"), task("c", "c"), task("d", "d"), task("x", "x", OTHER), task("y", "y", OTHER)];
  const names = (lineage: LineageByRoot | undefined) =>
    arrange(tasks, lineage, undefined).groups.flatMap((g) => g.nodes.map(written));
  const flat = ["a", "b", "c", "d", "x", "y"];
  const links = (...l: LineageLink[]): RootLineage => ({ state: "ok", links: l });

  assert.deepEqual(names(undefined), flat, "no lineage at all");
  assert.deepEqual(names(lineageOf([])), flat, "a root with no answer yet");
  assert.deepEqual(names(lineageOf([[WS, { state: "pending" }]])), flat, "a pending root");
  assert.deepEqual(names(lineageOf([[WS, { state: "unreadable" }]])), flat, "an unreadable root");
  assert.deepEqual(names(lineageOf([[WS, links()]])), flat, "an ok root with no links");

  assert.deepEqual(names(lineageOf([[WS, links(link("b", "a"), link("d", "a"))]])), ["a[b,d]", "c", "x", "y"], "children keep list order");
  assert.deepEqual(names(lineageOf([[WS, links(link("a", "d"))]])), ["b", "c", "d[a]", "x", "y"], "a parent listed after its child");
  assert.deepEqual(
    names(lineageOf([[WS, links(link("b", "a"), link("c", "b"), link("d", "c"))]])),
    ["a[b[c[d]]]", "x", "y"],
    "a task dispatched by a nested task, and one below it, each sit one list further in",
  );
  assert.deepEqual(
    names(lineageOf([[WS, links(link("b", "a"), link("b", "c"))]])),
    ["a[b]", "c", "d", "x", "y"],
    "the first link for a task is the one drawn",
  );
  assert.deepEqual(names(lineageOf([[WS, links(link("b", "gone"), link("gone", "a"))]])), flat, "a link to or from a task not listed");
  assert.deepEqual(names(lineageOf([[WS, links(link("a", "a"))]])), flat, "a task naming itself");
  assert.deepEqual(names(lineageOf([[WS, links(link("a", "b"), link("b", "a"))]])), flat, "two tasks naming each other");
  assert.deepEqual(names(lineageOf([[WS, links(link("b", "x"))]])), flat, "a parent in another workspace");
  assert.deepEqual(names(lineageOf([[OTHER, links(link("b", "a"))]])), flat, "a link served for another root");
  assert.deepEqual(
    names(lineageOf([[WS, { state: "unreadable" }], [OTHER, links(link("y", "x"))]])),
    ["a", "b", "c", "d", "x[y]"],
    "one root unreadable, another ok",
  );

  // Three tasks naming each other in a ring would hang from one another and
  // never reach the top level: each loses its link, and a task under one of
  // them keeps its own.
  const ring = lineageOf([[WS, links(link("b", "a"), link("c", "b"), link("a", "c"), link("d", "a"))]]);
  assert.deepEqual(names(ring), ["a[d]", "b", "c", "x", "y"], "a ring of three, and a task under one of them");
  for (const lineage of [undefined, ring]) {
    const groups = arrange(tasks, lineage, undefined).groups;
    assert.equal(count(groups.flatMap((g) => g.nodes)), tasks.length, "every task is drawn once");
  }
});

test("lineageRoots are the listed tasks' workspace roots, each once, a root with one task included", () => {
  assert.deepEqual(lineageRoots(null), []);
  const list: TaskListDoc = {
    schema: "bunki.task-list/v1",
    mode: "listing",
    problems: [],
    tasks: [task("a", "a", OTHER), task("b", "b"), task("c", "c", "/work/solo"), task("d", "d"), task("e", "e", OTHER)],
  };
  assert.deepEqual(lineageRoots(list), [OTHER, WS, "/work/solo"]);
});

test("a dispatched task is drawn inside the item of the task that dispatched it", async (t) => {
  const core = family();
  core.hold(lineagePath(WS));
  await withPage(t, core, async (page) => {
    assert.deepEqual(page.shape(), FLAT, "with no answer yet every task is at the top level");
    assert.equal(core.asked(lineagePath(WS)), 1, "the first load asks once for the listed root");

    core.release(lineagePath(WS));
    await settle();
    assert.deepEqual(page.shape(), NESTED, "the answer is drawn without waiting for a tick");
    assert.ok(page.text().includes("Working beta"), "a nested row keeps its mark");

    // A second workspace with no answer yet stays at the top level while the
    // first keeps its nesting, and is asked about as soon as it's listed.
    core.tasks = [...core.tasks, task("t-x", "xi", OTHER), task("t-y", "psi", OTHER)];
    core.lineage.set(OTHER, ok(OTHER, link("t-y", "t-x")));
    core.hold(lineagePath(OTHER));
    await page.refresh();
    assert.deepEqual(page.shape(), ["alpha[beta]", "gamma", "xi", "psi"]);
    assert.equal(core.asked(lineagePath(OTHER)), 1, "a newly listed root is asked at once");
    core.release(lineagePath(OTHER));
    await settle();
    assert.deepEqual(page.shape(), ["alpha[beta]", "gamma", "xi[psi]"]);
  });
});

test("each tick asks for lineage once per listed workspace root, never twice at once for one root", async (t) => {
  const core = family();
  core.tasks = [...core.tasks, task("t-x", "xi", OTHER), task("t-y", "psi", OTHER), task("t-s", "solo", "/work/solo")];
  core.lineage.set(OTHER, ok(OTHER));
  await withPage(t, core, async (page) => {
    assert.deepEqual(
      core.calls.filter((c) => c.startsWith("/api/lineage")).sort(),
      [lineagePath(OTHER), lineagePath(WS), lineagePath("/work/solo")].sort(),
      "the first load asks once for each listed root",
    );
    let before = core.calls.length;
    await page.refresh();
    assert.deepEqual(core.callsSince(before), ["/api/tasks"], "the Refresh control reads only the list");

    // The root with a single task is asked like the others.
    const everyRoot = ["/api/tasks", lineagePath(OTHER), lineagePath(WS), lineagePath("/work/solo")].sort();
    for (let i = 0; i < 3; i++) {
      before = core.calls.length;
      await page.tick(POLL_MS);
      assert.deepEqual(core.callsSince(before), everyRoot, `tick ${i + 1}`);
    }
    assert.deepEqual(page.shape(), ["alpha[beta]", "gamma", "xi", "psi", "solo"]);

    // While one root's read is in flight the page asks for that root no more.
    core.hold(lineagePath(WS));
    before = core.calls.length;
    for (let i = 0; i < 3; i++) {
      await page.tick(POLL_MS);
    }
    assert.equal(core.asked(lineagePath(WS), before), 1, "one request for the root whose read hasn't answered");
    assert.equal(core.asked(lineagePath(OTHER), before), 3, "the other root is still asked on every tick");
    assert.equal(core.asked("/api/tasks", before), 3, "and so is the list");

    core.release(lineagePath(WS));
    await settle();
    before = core.calls.length;
    await page.tick(POLL_MS);
    assert.deepEqual(core.callsSince(before), everyRoot, "once it answers the root is asked again");
  });
});

test("a lineage request that never answers doesn't delay the list", async (t) => {
  const core = family();
  core.hold(lineagePath(WS));
  await withPage(t, core, async (page) => {
    await page.tick(POLL_MS);
    assert.equal(core.asked(lineagePath(WS)), 1);
    assert.deepEqual(page.shape(), FLAT);

    core.tasks = [...core.tasks, task("t-d", "delta")];
    const before = core.calls.length;
    await page.tick(POLL_MS);
    assert.deepEqual(core.callsSince(before), ["/api/tasks"], "the next poll reads the list and joins nothing");
    assert.deepEqual(page.shape(), [...FLAT, "delta"], "the new task shows while lineage is still unanswered");
    assert.equal(page.text().includes("Lost connection to bunki."), false, page.text());
    core.release(lineagePath(WS));
    await settle();
  });
});

test("a root whose lineage can't be read draws its tasks at the top level until a read is ok again", async (t) => {
  const failures: [string, () => Response][] = [
    ["status unreadable", () => json({ schema: "bunki.lineage/v1", workspace_root: WS, status: "unreadable", links: [] })],
    ["400", () => json({ reason: "bad-root" }, 400)],
    ["404", () => new Response("not found", { status: 404 })],
    ["500", () => new Response("internal error", { status: 500 })],
    [
      "a failed request",
      () => {
        throw new TypeError("fetch failed");
      },
    ],
    ["a body that isn't JSON", () => new Response("<html>", { status: 200 })],
    ["another schema", () => json({ schema: "bunki.task-list/v1", workspace_root: WS, status: "ok", links: [link("t-b", "t-a")] })],
    ["another root's document", () => json({ schema: "bunki.lineage/v1", workspace_root: OTHER, status: "ok", links: [link("t-b", "t-a")] })],
  ];
  for (const [name, answer] of failures) {
    await t.test(name, async (st) => {
      const core = family();
      await withPage(st, core, async (page) => {
        await page.tick(POLL_MS);
        assert.deepEqual(page.shape(), NESTED);

        core.lineage.set(WS, answer);
        await page.tick(POLL_MS);
        assert.deepEqual(page.shape(), FLAT, "beta is back at the top level");
        assert.ok(page.text().includes(TREE_UNREADABLE), "the workspace says its tree can't be read");
        await page.tick(POLL_MS);
        assert.deepEqual(page.shape(), FLAT, "and stays there while reads keep failing");
        assert.equal(page.text().includes("Lost connection to bunki."), false, "the list itself is fine");

        core.lineage.set(WS, ok(WS, link("t-b", "t-a")));
        await page.tick(POLL_MS);
        assert.deepEqual(page.shape(), NESTED, "the next ok puts beta under alpha again");
        assert.equal(page.text().includes(TREE_UNREADABLE), false, "and the line goes");
      });
    });
  }
});

test("a lineage read with no answer in 25 seconds leaves its root at the top level", async (t) => {
  const core = family();
  await withPage(
    t,
    core,
    async (page) => {
      await page.tick(POLL_MS);
      assert.deepEqual(page.shape(), NESTED);

      core.hold(lineagePath(WS));
      const before = core.calls.length;
      await page.tick(POLL_MS);
      assert.equal(core.asked(lineagePath(WS), before), 1);
      // The list reads answer at once, so only the lineage read is waiting.
      await page.tick(LINEAGE_TIMEOUT_MS - POLL_MS);
      assert.deepEqual(page.shape(), NESTED, "what was read last stays while the read waits");
      assert.equal(core.asked(lineagePath(WS), before), 1, "no second request while it waits");

      await page.tick(POLL_MS);
      assert.deepEqual(page.shape(), FLAT, "after 25 seconds the root is unreadable");

      // Releasing answers the request that timed out, which the page no
      // longer listens to; a read asked after it puts beta back.
      core.release(lineagePath(WS));
      await settle();
      await page.tick(POLL_MS);
      assert.deepEqual(page.shape(), NESTED);
    },
    ["setInterval", "setTimeout"],
  );
});

test("a link whose child or parent the page doesn't list isn't drawn", async (t) => {
  const core = family();
  core.lineage.set(WS, ok(WS, link("t-b", "t-a"), link("t-c", "t-gone"), link("t-gone", "t-a"), link("t-late", "t-c")));
  await withPage(t, core, async (page) => {
    await page.tick(POLL_MS);
    assert.deepEqual(page.shape(), NESTED, "only the link between two listed tasks is drawn");
    assert.equal(page.text().includes("t-gone"), false, page.text());

    // The parent leaves the list the page holds while the link is still
    // served: its child is a top-level row at once.
    core.tasks = [task("t-b", "beta"), task("t-c", "gamma")];
    await page.refresh();
    assert.deepEqual(page.shape(), ["beta", "gamma"]);

    // A task the lineage already names shows up in the list: it's drawn
    // under its parent with the links the page holds.
    core.tasks = [...core.tasks, task("t-late", "late")];
    await page.refresh();
    assert.deepEqual(page.shape(), ["beta", "gamma[late]"]);
  });
});

// A manager that dispatched two workers, one at its turn and one Waiting on
// a dialog, and a session at its turn that nothing dispatched. The home view
// has the Waiting worker, under the manager's tree, and draws the last
// under Turn ended, uncounted; the worker at its turn is in neither.
function managed(): FakeCore {
  const core = new FakeCore();
  const turn = (id: string, name: string): TaskEntry => ({ ...task(id, name), mark: "your_turn" });
  const asks = (id: string, name: string): TaskEntry => ({ ...task(id, name), mark: "waiting", wait: { kind: "dialog", card: false } });
  core.tasks = [task("t-m", "manager"), turn("t-w1", "worker one"), asks("t-w2", "worker two"), turn("t-s", "solo")];
  core.lineage.set(WS, ok(WS, link("t-w1", "t-m"), link("t-w2", "t-m")));
  return core;
}

test("the home view is right from the first draw: no session at its turn shows before the first lineage read answers, and one that waits does", async (t) => {
  const core = managed();
  core.hold(lineagePath(WS));
  await withPage(t, core, async (page) => {
    const first = page.home();
    assert.deepEqual(
      first.names.filter((n) => n === "worker one" || n === "solo"),
      [],
      `the home view lists a session at its turn before the first lineage read has answered: ${JSON.stringify(first)}`,
    );
    assert.ok(first.names.includes("worker two"), JSON.stringify(first));
    assert.equal(first.count, "1+", `the count says there may be more: ${JSON.stringify(first)}`);

    // The lineage read answers: the count has the Waiting worker under its
    // manager, and holds the one session nothing dispatched, uncounted.
    core.release(lineagePath(WS));
    await settle();
    await page.tick(POLL_MS);
    const read = page.home();
    assert.equal(read.count, "1", JSON.stringify(read));
    assert.ok(read.names.includes("worker two") && read.names.includes("solo") && !read.names.includes("worker one"), JSON.stringify(read));
    assert.deepEqual(page.shape(), ["manager[worker one, worker two]", "solo"]);
  });
});
