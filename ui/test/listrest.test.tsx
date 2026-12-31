// The page's timer after a slow task list (bunki#215): rendered into a fake
// DOM with node:test's mocked timers, and a clock of the test's own behind
// performance.now, so how long a read took never depends on the machine.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { App, listRest, POLL_MS } from "../src/App";
import type { TaskList } from "../src/types";
import { withNeeds } from "./needsfake";
import { elements, FakeEvent, installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
Reflect.set(dom.document, "oninput", null);
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

interface Page {
  // lists is when each task list was asked for, in ms since the page opened.
  lists: number[];
  // recent is the same for the lists asked of bunki-core's last reading.
  recent: number[];
  // seq is bunki-core's change count.
  seq: number;
  // pass moves the clock and the timers on by ms.
  pass(ms: number): Promise<void>;
  // start starts a session with the form, whose core answers at once.
  start(text: string): Promise<void>;
}

// withPage renders the page over a core whose every task list takes tookMs.
async function withPage(t: TestContext, tookMs: number, body: (page: Page) => Promise<void>): Promise<void> {
  t.mock.timers.enable({ apis: ["setInterval", "setTimeout"] });
  let now = 0;
  t.mock.method(performance, "now", () => now);
  const lists: number[] = [];
  const recent: number[] = [];
  const json = (doc: unknown) => new Response(JSON.stringify(doc), { status: 200, headers: { "Content-Type": "application/json" } });
  const list: TaskList = { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: [] };
  const fetchFn: Fetch = async (input, init) => {
    if (init?.method === "POST" && input === "/api/tasks") {
      return json({ result: "started", id: "started-1" });
    }
    if (input === "/api/workspaces") {
      return json({ schema: "bunki.workspaces/v1", state: "ready", workspaces: [{ name: "heron", root: "/work/heron", skills: true }] });
    }
    if (input === "/api/changes") {
      return json({ schema: "bunki.changes/v1", seq: page.seq });
    }
    if (input === "/api/tasks?recent=1") {
      recent.push(now);
      return json(list);
    }
    if (input !== "/api/tasks") {
      return new Response("not found", { status: 404 });
    }
    lists.push(now);
    await new Promise<void>((resolve) => setTimeout(resolve, tookMs));
    return json(list);
  };
  const step = 100;
  const page: Page = {
    lists,
    recent,
    seq: 1,
    async pass(ms) {
      for (let left = ms; left > 0; left -= step) {
        now += step;
        await act(async () => {
          t.mock.timers.tick(step);
        });
        await settle();
      }
    },
    async start(text) {
      const send = async (which: (e: ReturnType<typeof elements>[number]) => boolean, event: string, value?: string) => {
        const el = elements(container).find(which);
        assert.ok(el, `nothing takes the ${event}`);
        if (value !== undefined) {
          Reflect.set(el, "value", value);
        }
        await act(async () => {
          el.dispatchEvent(new FakeEvent(event));
        });
        await settle();
      };
      await send((e) => e.hasClass("rail-new"), "click");
      await send((e) => e.getAttribute("id") === "new-task-text", "input", text);
      await send((e) => e.hasClass("new-task-form"), "submit");
    },
  };
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(<App fetchFn={withNeeds(fetchFn)} />);
  });
  await settle();
  try {
    await body(page);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
}

test("a list read rests half as long as it took", () => {
  assert.equal(listRest(4000), 2000);
  assert.equal(listRest((POLL_MS * 2) / 3), 0, "a read up to two thirds of the timer has rested by the next tick");
});

test("a list that answers quickly is read on every tick", async (t) => {
  await withPage(t, 3000, async (page) => {
    await page.pass(15_000);
    assert.deepEqual(page.lists, [0, 5000, 10_000, 15_000]);
  });
});

test("a list about as slow as the timer is never read back to back", async (t) => {
  for (const took of [3500, 4500, 4900, 9800]) {
    await t.test(`${took} ms`, async (st) => {
      await withPage(st, took, async (page) => {
        await page.pass(40_000);
        assert.ok(page.lists.length > 2, `the timer goes on reading: ${page.lists.join(", ")}`);
        page.lists.slice(1).forEach((at, i) => {
          const gap = at - (page.lists[i] ?? 0);
          assert.ok(gap >= took * 1.5, `a read started ${gap} ms after the one before: ${page.lists.join(", ")}`);
        });
      });
    });
  }
});

test("a change of the change count is read during the timer's rest", async (t) => {
  await withPage(t, 4500, async (page) => {
    await page.pass(5500);
    assert.deepEqual([page.lists, page.recent], [[0], []], "the tick at 5 seconds waits out the rest");
    page.seq++;
    await page.pass(1000);
    assert.equal(page.recent.length, 1, "the next check of the count reads the list");
    assert.deepEqual(page.lists, [0], "and the rest isn't over yet");
    await page.pass(1000);
    assert.deepEqual(page.lists, [0, 6800], "the timer's own read comes after it");
  });
});

test("the list is read at once after a session was started, also during the timer's rest", async (t) => {
  await withPage(t, 4500, async (page) => {
    await page.pass(5500);
    assert.deepEqual(page.lists, [0], "the tick at 5 seconds waits out the rest");
    await page.start("a long job");
    assert.deepEqual(page.lists, [0, 5500]);
  });
});
