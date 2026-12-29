// Covers, rendered, the page's side of the desktop notification: App with a
// fake bridge against fake needs and wait answers sends the unfiltered ids
// after each task list whose ids changed, a snapshot of the band at the end
// of each wait cycle, selects the session a click on a notification names,
// and says "Notifications are off" in the list once a refusal
// turns them off, asking as it mounts. notifybatch.test.ts covers the
// snapshot on its own.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { App } from "../src/App";
import { NEEDS_CYCLE_MAX_MS } from "../src/needsPoll";
import { NOTIFICATIONS_OFF, type Batch, type Bridge } from "../src/notify";
import type { Need, TaskEntry, WaitDoc } from "../src/types";
import { WAIT_CYCLE_MS } from "../src/waits";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const WS = "/ws";
const IDENTITY = "anchor-r/000000000001";

function task(id: string, mark: TaskEntry["mark"], created: string, root = WS): TaskEntry {
  return { id, name: `name ${id}`, created, agent: "claude", workspace_root: root, mark };
}

const NEED: Need = {
  identity: IDENTITY,
  need_kind: "check",
  text: "Is the build green?",
  shortened: false,
  notify_text: "Is the build green?",
  choices: [],
  age_seconds: 30,
  raised_by: { name: "anchor-r", task_id: "r" },
};

// r is at its turn and its harness read marks its need blocking.
const WAIT: WaitDoc = {
  status: "ok",
  armed: true,
  reason: "koto",
  session: "anchor-r",
  wait: { recorded_at: "2026-12-18T09:55:00Z", activity_hook: "seen", items: [{ kind: "need", needs: [IDENTITY], met: false }], ended_at: null },
  needs: [{ identity: IDENTITY, need_kind: "check", blocking: true }],
};

// FakeBridge records what the page sends and lets the test play the main
// process's part.
class FakeBridge implements Bridge {
  observed: Batch[] = [];
  listings: string[][] = [];
  off = false;
  private select = new Set<(id: string) => void>();
  private offs = new Set<() => void>();
  observe(batch: Batch): void {
    this.observed.push(batch);
  }
  listed(ids: string[]): void {
    this.listings.push(ids);
  }
  onSelect(fn: (id: string) => void): () => void {
    this.select.add(fn);
    return () => this.select.delete(fn);
  }
  notificationsOff(): Promise<boolean> {
    return Promise.resolve(this.off);
  }
  recheck(): Promise<void> {
    return Promise.resolve();
  }
  githubSignIn(): Promise<unknown> {
    return Promise.resolve("signed-in");
  }

  onNotificationsOff(fn: () => void): () => void {
    this.offs.add(fn);
    return () => this.offs.delete(fn);
  }
  sendSelect(id: string): void {
    for (const fn of this.select) {
      fn(id);
    }
  }
  turnOff(): void {
    for (const fn of this.offs) {
      fn();
    }
  }
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 30; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

function mockTimers(t: TestContext): void {
  t.mock.timers.enable({ apis: ["setTimeout", "setInterval"] });
}

interface Page {
  container: FakeElement;
  asked: string[];
  tasks: TaskEntry[];
  bridge: FakeBridge;
  tick(ms: number): Promise<void>;
  refresh(): Promise<void>;
  lines(): string[];
}

// withPage renders App with bridge against a fake core listing tasks: top
// at the root of the window's workspace, r below it at its turn on the
// need, and one session of another workspace the window filters out.
// While slow says so, top's needs are still being read (a 202).
// The test's timers are mocked once, by mockTimers, before the first page.
async function withPage(t: TestContext, bridge: FakeBridge, body: (page: Page) => Promise<void>, slow: () => boolean = () => false): Promise<void> {
  const asked: string[] = [];
  const page = {
    asked,
    bridge,
    tasks: [task("top", "working", "2026-12-18T09:00:00Z"), task("r", "your_turn", "2026-12-18T09:10:00Z"), task("far", "working", "2026-12-18T09:20:00Z", "/elsewhere")],
  } as Page;
  const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });
  const fetchFn: Fetch = async (input) => {
    asked.push(input);
    if (input === "/api/tasks") {
      return json({ schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: page.tasks });
    }
    if (input.startsWith("/api/lineage?root=")) {
      return json({ schema: "bunki.lineage/v1", workspace_root: decodeURIComponent(input.slice("/api/lineage?root=".length)), status: "ok", links: [{ id: "r", parent: "top" }] });
    }
    if (input === "/api/tasks/r/wait") {
      return json(WAIT);
    }
    return new Response("not found", { status: 404 });
  };
  const workspace = { root: WS, choose: () => {}, open: () => {} };
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  page.container = container;
  page.tick = async (ms) => {
    await act(async () => {
      t.mock.timers.tick(ms);
    });
    await settle();
  };
  page.refresh = async () => {
    const found = elements(container).filter((e) => e.localName === "button" && e.textContent === "Refresh");
    assert.equal(found.length, 1, "one refresh control");
    await act(async () => {
      (found[0] as FakeElement).dispatchEvent(new FakeEvent("click"));
    });
    await settle();
  };
  page.lines = () =>
    elements(container)
      .filter((e) => e.localName === "p")
      .map((e) => e.textContent);
  const answered = withNeeds(fetchFn, (id) => (id === "top" ? [NEED] : undefined));
  const withSlow: Fetch = async (input, init) => (input === "/api/tasks/top/needs" && slow() ? new Response(null, { status: 202 }) : answered(input, init));
  await act(async () => {
    root.render(<App fetchFn={withSlow} workspace={workspace} bridge={bridge} />);
  });
  try {
    await settle();
    await body(page);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
}

test("the page sends the unfiltered ids after each task list whose ids changed, and only then", async (t) => {
  mockTimers(t);
  await withPage(t, new FakeBridge(), async (page) => {
    assert.deepEqual(page.bridge.listings, [["top", "r", "far"]], "the first list, the other workspace's session included");
    await page.refresh();
    assert.equal(page.bridge.listings.length, 1, "the same ids again send nothing");
    page.tasks = [...page.tasks, task("new", "working", "2026-12-18T09:30:00Z")];
    await page.refresh();
    assert.deepEqual(page.bridge.listings.at(-1), ["top", "r", "far", "new"]);
    assert.equal(page.bridge.listings.length, 2);
  });
});

test("at the end of each wait cycle the page sends a snapshot of the band it drew, never before", async (t) => {
  mockTimers(t);
  await withPage(t, new FakeBridge(), async (page) => {
    assert.ok(
      page.asked.includes("/api/tasks/r/wait"),
      "r's harness read was made",
    );
    assert.deepEqual(page.bridge.observed, [], "nothing as the first cycle starts");
    await page.tick(WAIT_CYCLE_MS);
    assert.equal(page.bridge.observed.length, 1, "one snapshot as the cycle ends");
    const batch = page.bridge.observed[0] as Batch;
    assert.equal(batch.v, 1);
    assert.equal(batch.needs.length, 1);
    const { readAt, ...rest } = batch.needs[0] ?? { readAt: 0 };
    assert.ok(typeof readAt === "number" && readAt > 0, "the arrival of the read the band used");
    assert.deepEqual(rest, {
      identity: IDENTITY,
      stop: "stopped_on",
      raiser: "anchor-r",
      task: "r",
      age: 30,
      title: "name r",
      body: "Check Is the build green?",
      select: "r",
    });
    await page.tick(WAIT_CYCLE_MS);
    assert.equal(page.bridge.observed.length, 2, "a whole snapshot each cycle, not a change");
  });
});

test("a need koto was slow to list shows and goes out in the snapshot once its read has ended, and stays through the next slow one", async (t) => {
  mockTimers(t);
  let slow = true;
  await withPage(
    t,
    new FakeBridge(),
    async (page) => {
      const shown = () => page.container.textContent.includes(NEED.text);
      const count = elements(page.container).find((e) => e.hasClass("rail-waiting"));
      assert.ok(count !== undefined, "the count that opens the Waiting screen");
      await act(async () => {
        count.dispatchEvent(new FakeEvent("click"));
      });
      await page.tick(WAIT_CYCLE_MS);
      assert.equal(shown(), false);
      assert.ok(page.lines().some((l) => l.includes("Questions of name top are still being read.")), page.lines().join(" | "));
      assert.deepEqual(page.bridge.observed.flatMap((b) => b.needs), []);
      // The read has ended, and the next request gets its answer.
      slow = false;
      await page.tick(NEEDS_CYCLE_MAX_MS);
      assert.equal(shown(), true);
      await page.tick(WAIT_CYCLE_MS);
      assert.deepEqual(page.bridge.observed.at(-1)?.needs.map((n) => n.identity), [IDENTITY]);
      slow = true;
      await page.tick(NEEDS_CYCLE_MAX_MS);
      await page.tick(WAIT_CYCLE_MS);
      assert.equal(shown(), true, "a second slow read leaves the first one's needs");
      assert.deepEqual(page.bridge.observed.at(-1)?.needs.map((n) => n.identity), [IDENTITY]);
    },
    () => slow,
  );
});

test("a click on a notification selects the session it names", async (t) => {
  mockTimers(t);
  await withPage(t, new FakeBridge(), async (page) => {
    // Overview reads r's conversation too, for its last line, so a read of it
    // doesn't say that it's open.
    const open = () => elements(page.container).filter((e) => e.hasClass("conversation")).length;
    assert.equal(open(), 0, "nothing selected yet");
    await act(async () => {
      page.bridge.sendSelect("r");
    });
    await settle();
    assert.equal(open(), 1, "r's conversation is open");
    const selected = elements(page.container).filter((e) => e.localName === "button" && e.hasClass("task") && e.hasClass("selected"));
    assert.equal(selected.length, 1, "r's row is selected");
  });
});

test("the list says notifications are off once a refusal turns them off, and a page opened later asks", async (t) => {
  mockTimers(t);
  await withPage(t, new FakeBridge(), async (page) => {
    assert.ok(!page.lines().includes(NOTIFICATIONS_OFF));
    await act(async () => {
      page.bridge.turnOff();
    });
    await settle();
    assert.ok(page.lines().includes(NOTIFICATIONS_OFF));
    const overview = elements(page.container).find((e) => e.hasClass("overview"));
    assert.ok(overview?.textContent.includes(NOTIFICATIONS_OFF), "Overview says it too");
  });
  const later = new FakeBridge();
  later.off = true;
  await withPage(t, later, async (page) => {
    assert.ok(page.lines().includes(NOTIFICATIONS_OFF), "a window opened after the refusal says so as it mounts");
  });
});
