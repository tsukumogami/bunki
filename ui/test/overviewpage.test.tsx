// Overview inside the whole page: an entry that moved takes no press for a
// moment, a lost connection moves nothing, and a change of workspace leaves
// nothing behind. The page is rendered into the fake DOM (see dom.ts) against a
// fake core, and rect below gives each entry a place.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { App, POLL_MS } from "../src/App";
import type { TaskEntry, Workspaces } from "../src/types";
import type { WindowWorkspace } from "../src/windowWorkspace";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

// The guard sums what's scrolled around a button through this, which the fake
// DOM has no other need of.
Object.defineProperty(FakeElement.prototype, "parentElement", {
  configurable: true,
  get(this: FakeElement) {
    return this.parentNode instanceof FakeElement ? this.parentNode : null;
  },
});

const WS = "/work/ws";
const OTHER = "/work/other";
const ENTRY = 50;
// SETTLED is how long an entry that moved takes no press.
const SETTLED = 700;

const BOTH: Workspaces = {
  schema: "bunki.workspaces/v1",
  state: "ready",
  workspaces: [
    { name: "ws", root: WS, skills: true },
    { name: "other", root: OTHER, skills: true },
  ],
};

function task(id: string, minute: number, over: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: `2026-11-30T10:${String(minute).padStart(2, "0")}:00Z`, agent: "claude", workspace_root: WS, mark: "working", ...over };
}

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

// Page is the page with its core. down makes the core give no session list, as
// when the connection is lost. armed are the sessions that go on by themselves
// later, and a wait read answers only once waits has.
class Page {
  now = 10_000;
  down = false;
  readonly armed = new Set<string>();
  waits: Promise<void> = Promise.resolve();

  constructor(
    private readonly t: TestContext,
    readonly at: FakeElement,
    public tasks: TaskEntry[],
    private readonly workspaces: Workspaces,
  ) {}

  readonly fetch: Fetch = async (input) => {
    // An answer never comes in the same task as the press that asked for it.
    await new Promise((resolve) => setTimeout(resolve, 5));
    if (input === "/api/tasks") {
      return this.down ? reply(500, {}) : reply(200, { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: this.tasks });
    }
    if (input === "/api/workspaces") {
      return reply(200, this.workspaces);
    }
    if (input.startsWith("/api/lineage?root=")) {
      const root = decodeURIComponent(input.slice("/api/lineage?root=".length));
      return reply(200, { schema: "bunki.lineage/v1", workspace_root: root, status: "ok", links: [] });
    }
    const m = /^\/api\/tasks\/([^/]+)\/conversation/.exec(input);
    if (m?.[1] !== undefined) {
      return reply(200, { schema: "bunki.conversation/v1", task: { id: m[1], name: m[1] }, status: "ok", items: [] });
    }
    const stopped = /^\/api\/tasks\/([^/]+)\/wait/.exec(input)?.[1];
    if (stopped !== undefined && this.armed.has(stopped)) {
      await this.waits;
      const wait = { recorded_at: "2026-11-30T10:30:00Z", activity_hook: "seen", ended_at: null, items: [{ kind: "time", met: false, at: "2099-11-30T12:00:00Z" }] };
      return reply(200, { schema: "bunki.wait/v1", status: "ok", needs: [], session: null, armed: true, wait });
    }
    return reply(404, {});
  };

  find(className: string): FakeElement[] {
    return elements(this.at).filter((e) => e.hasClass(className));
  }

  id(entry: FakeElement): string {
    return (entry.getAttribute("data-settles") ?? "").slice("overview:".length);
  }

  // shown is Overview from top to bottom: each heading, then its sessions with
  // the word each has for a screen reader.
  shown(): string[] {
    return this.find("overview")
      .flatMap((view) => elements(view))
      .flatMap((e) => {
        if (e.localName === "h3") {
          return [`# ${e.textContent}`];
        }
        return e.hasClass("overview-entry") ? [`${this.id(e)}: ${elements(e).find((w) => (w.hasClass("mark-word") || w.hasClass("overview-line")) && w.textContent !== "")?.textContent.split(". ")[0]}`] : [];
      });
  }

  entry(id: string): FakeElement {
    const found = this.find("overview-entry").find((e) => this.id(e) === id);
    assert.ok(found, `Overview shows ${id}`);
    return found;
  }

  rect(el: FakeElement): { top: number; bottom: number; left: number; right: number } {
    // A heading takes as much room as an entry here.
    const at = this.find("overview")
      .flatMap((view) => elements(view))
      .filter((e) => e.localName === "h3" || e.hasClass("overview-entry"))
      .findIndex((e) => (e as unknown) === el);
    return at < 0 ? { top: 0, bottom: 0, left: 0, right: 0 } : { top: at * ENTRY, bottom: (at + 1) * ENTRY, left: 400, right: 900 };
  }

  async send(target: FakeElement | undefined, types: string[], init: ConstructorParameters<typeof FakeEvent>[1] = {}): Promise<void> {
    assert.ok(target, "the control is there");
    await act(async () => {
      for (const type of types) {
        target.dispatchEvent(new FakeEvent(type, { timeStamp: this.now, ...init }));
      }
    });
    await this.settle();
  }

  async press(target: FakeElement, how: "a click" | "Enter" | "Space"): Promise<void> {
    if (how === "a click") {
      await this.send(target, ["pointerdown", "pointerup", "click"], { clientX: 500, clientY: this.rect(target).top + ENTRY / 2 });
    } else {
      await this.send(target, how === "Enter" ? ["keydown", "click", "keyup"] : ["keydown", "keyup", "click"], { key: how === "Enter" ? "Enter" : " " });
    }
  }

  async refresh(): Promise<void> {
    this.now += POLL_MS;
    await act(async () => {
      this.t.mock.timers.tick(POLL_MS);
    });
    await this.settle();
  }

  async settle(): Promise<void> {
    for (let i = 0; i < 6; i++) {
      await act(async () => new Promise<void>((resolve) => setTimeout(resolve, 8)));
    }
  }
}

async function withPage(t: TestContext, tasks: TaskEntry[], body: (page: Page) => Promise<void>, workspace?: WindowWorkspace, workspaces = BOTH): Promise<void> {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const page = new Page(t, container, tasks, workspaces);
  const proto = FakeElement.prototype as unknown as { getBoundingClientRect?: (this: FakeElement) => unknown };
  proto.getBoundingClientRect = function () {
    return page.rect(this);
  };
  t.mock.timers.enable({ apis: ["setInterval"] });
  t.mock.method(performance, "now", () => page.now);
  const root = createRoot(container as unknown as Element);
  try {
    await act(async () => root.render(<App fetchFn={withNeeds(page.fetch)} workspace={workspace} />));
    await page.settle();
    page.now += 5000;
    await body(page);
  } finally {
    await act(async () => root.unmount());
    container.remove();
    delete proto.getBoundingClientRect;
    t.mock.timers.reset();
    t.mock.restoreAll();
  }
}

for (const how of ["a click", "Enter", "Space"] as const) {
  test(`a session that changes state is in its new group after one refresh, and ${how} opens it only ${SETTLED} ms later`, async (t) => {
    await withPage(t, [task("one", 1), task("two", 2), task("three", 3)], async (page) => {
      assert.deepEqual(page.shown(), ["# In progress", "three: Working", "two: Working", "one: Working"]);
      page.tasks = [task("one", 1, { mark: "your_turn" }), task("two", 2), task("three", 3)];
      await page.refresh();
      assert.deepEqual(page.shown(), ["# In progress", "three: Working", "two: Working", "# Replied", "one: Replied"]);
      const moved = page.now;
      for (const later of [0, SETTLED - 1]) {
        page.now = moved + later;
        await page.press(page.entry("one"), how);
        assert.equal(page.find("overview").length, 1, `${later} ms after, it opens nothing`);
      }
      page.now = moved + SETTLED + 1;
      await page.press(page.entry("one"), how);
      assert.equal(page.find("overview").length, 0, `${SETTLED + 1} ms after, it opens the session`);
      const open = page.find("task").find((row) => row.getAttribute("aria-current") === "true");
      assert.equal(open?.getAttribute("data-settles"), "row:one");
    });
  });
}

test("a session that arrives where another was opens only after it has stood there a moment", async (t) => {
  await withPage(t, [task("one", 1), task("two", 2)], async (page) => {
    page.tasks = [task("one", 1), task("two", 2), task("new", 3)];
    await page.refresh();
    assert.deepEqual(page.shown(), ["# In progress", "new: Working", "two: Working", "one: Working"]);
    const came = page.now;
    page.now = came + SETTLED - 1;
    await page.press(page.entry("new"), "a click");
    assert.equal(page.find("overview").length, 1, "too soon, it opens nothing");
    page.now = came + SETTLED + 1;
    await page.press(page.entry("new"), "a click");
    assert.equal(page.find("overview").length, 0);
  });
});

test("an Overview opened after the connection was lost has the groups from before it", async (t) => {
  const tasks = [task("asks", 1, { mark: "waiting", wait: { kind: "permission", card: true } }), task("ended", 2, { mark: "not_running" }), task("works", 3)];
  await withPage(t, tasks, async (page) => {
    const before = ["# Waiting on you", "asks: Waiting on you", "# In progress", "works: Working", "# Not running", "ended: Not running"];
    assert.deepEqual(page.shown(), before);
    await page.press(page.entry("works"), "a click");
    assert.deepEqual(page.shown(), [], "the conversation shows");
    page.down = true;
    await page.refresh();
    await page.send(page.find("wordmark")[0], ["click"]);
    assert.deepEqual(
      page.shown(),
      before.map((line) => (line.startsWith("#") ? line : line.replace(/: .*/, ": Can't tell"))),
    );
    page.down = false;
    await page.refresh();
    assert.deepEqual(page.shown(), before);
  });
});

test("once the connection is back, a session reads Can't tell on Overview and in the list until its wait is read again", async (t) => {
  await withPage(t, [task("later", 1, { mark: "your_turn" }), task("works", 2)], async (page) => {
    const row = () => page.find("task").find((e) => e.getAttribute("data-settles") === "row:later")?.textContent ?? "";
    page.armed.add("later");
    page.down = true;
    await page.refresh();
    page.down = false;
    await page.refresh();
    assert.deepEqual(page.shown(), ["# In progress", "works: Working", "later: Will resume"]);
    assert.match(row(), /Will resume/);
    page.down = true;
    await page.refresh();
    let answer = () => {};
    page.waits = new Promise<void>((resolve) => (answer = resolve));
    page.down = false;
    await page.refresh();
    assert.deepEqual(page.shown(), ["# In progress", "works: Working", "later: Can't tell"]);
    assert.match(row(), /Can't tell/);
    answer();
    await page.settle();
    assert.deepEqual(page.shown(), ["# In progress", "works: Working", "later: Will resume"]);
    assert.match(row(), /Will resume/);
  });
});

test("an open conversation's header reads Can't tell while the connection is lost, and after it until the session's wait is read again", async (t) => {
  await withPage(t, [task("later", 1, { mark: "your_turn" }), task("works", 2)], async (page) => {
    page.armed.add("later");
    const row = () => page.find("task").find((e) => e.getAttribute("data-settles") === "row:later");
    page.now += 1000;
    await page.press(row() as FakeElement, "a click");
    // The list is read anew, and the wait with it.
    page.down = true;
    await page.refresh();
    page.down = false;
    await page.refresh();
    const state = () => page.find("conversation-head").flatMap((head) => elements(head)).filter((e) => e.hasClass("mark-word")).map((e) => e.textContent);
    assert.deepEqual(state(), ["Will resume"]);
    page.down = true;
    await page.refresh();
    assert.deepEqual(state(), ["Can't tell"], "while it's lost");
    let answer = () => {};
    page.waits = new Promise<void>((resolve) => (answer = resolve));
    page.down = false;
    await page.refresh();
    assert.deepEqual(state(), ["Can't tell"], "the wait isn't read yet");
    answer();
    await page.settle();
    assert.deepEqual(state(), ["Will resume"]);
  });
});

test("after a change of workspace while the connection is lost, nothing of the one before is on Overview", async (t) => {
  const workspace: WindowWorkspace = { root: WS, choose: () => {}, open: () => {} };
  const tasks = [task("before", 1, { mark: "your_turn" }), task("after", 2, { workspace_root: OTHER, mark: "your_turn" })];
  // niwa no longer lists the window's workspace, so the window asks for one.
  const left: Workspaces = { ...BOTH, workspaces: BOTH.workspaces.filter((w) => w.root !== WS) };
  await withPage(
    t,
    tasks,
    async (page) => {
      page.down = true;
      await page.refresh();
      await page.send(
        page.find("chooser-choice").find((b) => b.textContent.includes(OTHER)),
        ["click"],
      );
      assert.deepEqual(page.shown(), ["# Can't tell or gone", "after: Can't tell"]);
      page.down = false;
      await page.refresh();
      assert.deepEqual(page.shown(), ["# Replied", "after: Replied"]);
    },
    workspace,
    left,
  );
});
