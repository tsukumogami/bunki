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
  // pass moves the clock and the timers on by ms.
  pass(ms: number): Promise<void>;
  refresh(): Promise<void>;
}

// withPage renders the page over a core whose every task list takes tookMs.
async function withPage(t: TestContext, tookMs: number, body: (page: Page) => Promise<void>): Promise<void> {
  t.mock.timers.enable({ apis: ["setInterval", "setTimeout"] });
  let now = 0;
  t.mock.method(performance, "now", () => now);
  const lists: number[] = [];
  const fetchFn: Fetch = async (input) => {
    if (input !== "/api/tasks") {
      return new Response("not found", { status: 404 });
    }
    lists.push(now);
    await new Promise<void>((resolve) => setTimeout(resolve, tookMs));
    const doc: TaskList = { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: [] };
    return new Response(JSON.stringify(doc), { status: 200, headers: { "Content-Type": "application/json" } });
  };
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(<App fetchFn={withNeeds(fetchFn)} />);
  });
  await settle();
  const step = 100;
  try {
    await body({
      lists,
      async pass(ms) {
        for (let left = ms; left > 0; left -= step) {
          now += step;
          await act(async () => {
            t.mock.timers.tick(step);
          });
          await settle();
        }
      },
      async refresh() {
        const button = elements(container).find((e) => e.localName === "button" && e.textContent === "Refresh");
        assert.ok(button, "a Refresh control");
        await act(async () => {
          button.dispatchEvent(new FakeEvent("click"));
        });
        await settle();
      },
    });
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

test("the Refresh control reads the list during the timer's rest", async (t) => {
  await withPage(t, 4500, async (page) => {
    await page.pass(5500);
    assert.deepEqual(page.lists, [0], "the tick at 5 seconds waits out the rest");
    await page.refresh();
    assert.deepEqual(page.lists, [0, 5500]);
  });
});
