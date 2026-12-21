// A session the window doesn't have open asks for a permission: its row and
// the band read Waiting on you well inside the release checks' 5 seconds,
// without waiting for the page's 5-second list refresh (bunki#121). The
// fake core counts changes to the requests it holds as bunki-core does,
// answering GET /api/changes, and answers the list from its fields.
// Rendered into the fake DOM (see dom.ts), with node:test's mocked
// setInterval standing in for the page's timers.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { App } from "../src/App";
import type { Card, TaskEntry, TaskList as TaskListDoc } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const WS = "/ws";
const WAITING = "Waiting on you";
// LIMIT_MS is how long the row may take here: well inside the 5 seconds the
// release checks give, and short of the page's 5-second list refresh, so
// only a read the change itself started can meet it.
const LIMIT_MS = 2000;

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

function task(id: string, mark: TaskEntry["mark"]): TaskEntry {
  return { id, name: id, created: "2026-12-20T10:00:00Z", agent: "claude", workspace_root: WS, mark };
}

// FakeCore answers the page's reads from its fields as they are when each
// answer is made, and records every request.
class FakeCore {
  tasks: TaskEntry[] = [];
  cards = new Map<string, Card>();
  seq = 7;
  calls: string[] = [];
  // held, while set, keeps a plain list read from answering until it's
  // released; the list it answers is the one the core holds when it began.
  held: Promise<void> | null = null;

  readonly fetch: Fetch = withNeeds(async (input) => {
    this.calls.push(input);
    if (input === "/api/tasks" && this.held !== null) {
      const doc: TaskListDoc = { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: this.tasks };
      await this.held;
      return reply(200, doc);
    }
    if (input === "/api/changes") {
      return reply(200, { schema: "bunki.changes/v1", seq: this.seq });
    }
    if (input === "/api/tasks" || input === "/api/tasks?recent=1") {
      const doc: TaskListDoc = { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: this.tasks };
      return reply(200, doc);
    }
    if (input.startsWith("/api/lineage?root=")) {
      return reply(200, { schema: "bunki.lineage/v1", workspace_root: WS, status: "ok", links: [] });
    }
    const m = /^\/api\/tasks\/([^/]+)\/conversation/.exec(input);
    if (m !== null && m[1] !== undefined) {
      const id = decodeURIComponent(m[1]);
      const card = this.cards.get(id);
      return reply(200, { schema: "bunki.conversation/v1", task: { id, name: id }, status: "ok", items: [], ...(card === undefined ? {} : { card }) });
    }
    return reply(404, {});
  });

  // ask is p1-two asking for a Bash call: bunki-core holds the request,
  // which marks the task Waiting and moves the change count.
  ask(): void {
    this.tasks = this.tasks.map((t) => (t.id === "p1-two" ? { ...t, mark: "waiting" as const, wait: { kind: "permission" as const, card: true } } : t));
    this.cards.set("p1-two", {
      id: "r1",
      tool: "Bash",
      text: "touch /tmp/bunki-walk/one",
      shortened: false,
      touches_bunki: false,
      raised_at: "2026-12-20T10:01:00Z",
    });
    this.seq++;
  }
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 30; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

async function tick(t: TestContext, ms: number): Promise<void> {
  await act(async () => {
    t.mock.timers.tick(ms);
  });
  await settle();
}

// row is the rail's button for the task named name.
function row(root: FakeElement, name: string): FakeElement {
  const found = elements(root).filter(
    (e) => e.localName === "button" && e.childNodes.some((c) => c instanceof FakeElement && c.hasClass("task-name") && c.textContent === name),
  );
  assert.equal(found.length, 1, `one row named ${name}: ${root.textContent}`);
  return found[0] as FakeElement;
}

function bandHeading(root: FakeElement): string {
  const found = elements(root).filter((e) => e.hasClass("band-heading"));
  assert.equal(found.length, 1, `one band heading: ${root.textContent}`);
  return (found[0] as FakeElement).textContent;
}

test("a session that isn't open reads Waiting on you in its row and the band soon after it asks", async (t) => {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const core = new FakeCore();
  core.tasks = [task("p1-one", "your_turn"), task("p1-two", "working")];
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(<App fetchFn={core.fetch} />);
  });
  await settle();
  try {
    // p1-one is open, so p1-two isn't.
    await act(async () => {
      row(container, "p1-one").dispatchEvent(new FakeEvent("click"));
    });
    await settle();
    // A second goes by, so the page has read the count before the ask.
    await tick(t, 1000);
    assert.ok(row(container, "p1-two").textContent.includes("Working"), `p1-two reads Working first: ${row(container, "p1-two").textContent}`);

    core.ask();
    for (let waited = 0; waited < LIMIT_MS; waited += 500) {
      await tick(t, 500);
    }

    const two = row(container, "p1-two").textContent;
    assert.ok(two.includes(WAITING), `p1-two's row reads ${WAITING} within ${LIMIT_MS} ms of asking, with no 5-second refresh: it reads ${two}`);
    assert.ok(bandHeading(container).startsWith(`${WAITING} 1`), `the band counts p1-two: ${bandHeading(container)}`);
    assert.ok(row(container, "p1-one").textContent.includes("Your turn"), `p1-one is still Your turn: ${row(container, "p1-one").textContent}`);
    // The change's read is answered from the recent list, not a new niwa read.
    assert.ok(core.calls.includes("/api/tasks?recent=1"), `the page read the list from the recent read: ${core.calls.join(", ")}`);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
});

test("a count that doesn't move reads no list beyond the 5-second refresh", async (t) => {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const core = new FakeCore();
  core.tasks = [task("p1-one", "your_turn")];
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(<App fetchFn={core.fetch} />);
  });
  await settle();
  try {
    const before = core.calls.length;
    for (let waited = 0; waited < 4000; waited += 1000) {
      await tick(t, 1000);
    }
    const since = core.calls.slice(before);
    assert.deepEqual(
      since.filter((c) => c.startsWith("/api/tasks?") || c === "/api/tasks"),
      [],
      `no list read inside the 5 seconds: ${since.join(", ")}`,
    );
    assert.equal(since.filter((c) => c === "/api/changes").length, 4, `one count read a second: ${since.join(", ")}`);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
});

test("a change seen while a refresh is in flight reads the list once more after it", async (t) => {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const core = new FakeCore();
  core.tasks = [task("p1-one", "your_turn"), task("p1-two", "working")];
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(<App fetchFn={core.fetch} />);
  });
  await settle();
  try {
    await tick(t, 1000);
    // The 5-second refresh starts a list read that stays in flight, made
    // before the ask, so its answer still says Working.
    let release = () => {};
    core.held = new Promise<void>((resolve) => {
      release = resolve;
    });
    await tick(t, 4000);
    core.ask();
    const before = core.calls.length;
    await tick(t, 1000);
    await tick(t, 1000);
    assert.deepEqual(
      core.calls.slice(before).filter((c) => c.startsWith("/api/tasks?") || c === "/api/tasks"),
      [],
      `no list read joins or races the one in flight: ${core.calls.slice(before).join(", ")}`,
    );
    core.held = null;
    await act(async () => {
      release();
    });
    await settle();
    const reads = core.calls.slice(before).filter((c) => c === "/api/tasks?recent=1");
    assert.equal(reads.length, 1, `one recent read follows the refresh, for both checks that saw the change: ${core.calls.slice(before).join(", ")}`);
    const two = row(container, "p1-two").textContent;
    assert.ok(two.includes(WAITING), `p1-two reads ${WAITING} once the read after the refresh answers: ${two}`);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
});
