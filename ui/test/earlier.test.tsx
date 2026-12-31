// A conversation read a window at a time: the latest window on opening,
// Earlier messages for the windows before it, and polls from the latest
// window's start that append. Rendered into a fake DOM (see dom.ts) with
// setInterval mocked for the 5-second timer and a fake core that answers
// windows of a record the test holds.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { App, POLL_MS } from "../src/App";
import { withNeeds } from "./needsfake";
import { EARLIER_FAILED, EARLIER_LOADING, EARLIER_MESSAGES } from "../src/Conversation";
import type { Conversation as ConversationDoc, Item, TaskEntry, TaskList as TaskListDoc } from "../src/types";
import { columnOf, HEIGHTS, layOut, type LaidOut } from "./column";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
const { createRoot } = await import("react-dom/client");

const TASK = "t-a";
const PATH = `/api/tasks/${TASK}/conversation`;

function json(doc: unknown): Response {
  return new Response(JSON.stringify(doc), { status: 200, headers: { "Content-Type": "application/json" } });
}

// itemAt is item i of the record: a prompt on even places, a closing
// message on odd ones, each naming its place.
function itemAt(i: number): Item {
  return i % 2 === 0
    ? { id: `i${i}`, kind: "prompt", time: "2026-11-30T10:00:05Z", text: `Item ${i}`, request: i === 0 }
    : { id: `i${i}`, kind: "closing", time: "2026-11-30T10:01:00Z", text: `Item ${i}` };
}

// WindowCore answers the conversation in windows of size items over a record
// of n items, each item's cursor its place: the latest window, from=<s> as
// the items from s on, and before=<b> as the window ending at b. A cursor past
// the record's end is stale and gets the latest window, as bunki-core does.
class WindowCore {
  n: number;
  size: number;
  calls: string[] = [];
  failBefore = false;
  private held: (() => void)[] = [];
  holding = false;

  constructor(n: number, size: number) {
    this.n = n;
    this.size = size;
  }

  readonly fetch: Fetch = async (input) => {
    this.calls.push(input);
    if (input === "/api/tasks") {
      const task: TaskEntry = { id: TASK, name: "alpha", created: "2026-11-30T10:00:00Z", agent: "claude", workspace_root: "/ws", mark: "working" };
      const doc: TaskListDoc = { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: [task] };
      return json(doc);
    }
    if (!input.startsWith(PATH)) {
      return new Response("not found", { status: 404 });
    }
    const query = new URLSearchParams(input.slice(PATH.length));
    if (query.has("before")) {
      if (this.holding) {
        await new Promise<void>((resolve) => this.held.push(resolve));
      }
      if (this.failBefore) {
        return new Response("busy", { status: 503 });
      }
    }
    return json(this.window(query));
  };

  release(): void {
    this.holding = false;
    for (const go of this.held.splice(0)) {
      go();
    }
  }

  private window(query: URLSearchParams): ConversationDoc {
    let start = Math.max(0, this.n - this.size);
    let end = this.n;
    const from = query.get("from");
    const before = query.get("before");
    if (from !== null && Number(from) <= this.n) {
      start = Number(from);
    } else if (before !== null && Number(before) <= this.n) {
      end = Number(before);
      start = Math.max(0, end - this.size);
    }
    const items: Item[] = [];
    for (let i = start; i < end; i++) {
      items.push(itemAt(i));
    }
    return {
      schema: "bunki.conversation/v1",
      task: { id: TASK, name: "alpha" },
      status: "ok",
      items,
      start: String(start),
      end: String(end),
      ...(start > 0 ? { earlier: true } : {}),
    };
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
  // texts are the items shown, in the order shown.
  texts(): string[];
  // control is the Earlier messages control's paragraph, if shown.
  control(): FakeElement | undefined;
  // controlBeforeItems says the control comes before the items' list.
  controlBeforeItems(): boolean;
  earlier(): Promise<void>;
  tick(ms: number): Promise<void>;
  text(): string;
}

async function withPage(t: TestContext, core: WindowCore, body: (page: Page) => Promise<void>): Promise<void> {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(<App fetchFn={withNeeds(core.fetch)} />);
  });
  await settle();
  const all = () => elements(container);
  const click = async (el: FakeElement) => {
    await act(async () => {
      el.dispatchEvent(new FakeEvent("click"));
    });
    await settle();
  };
  const row = all().find((e) => e.localName === "button" && e.textContent.includes("alpha"));
  assert.ok(row !== undefined, "the session's row");
  await click(row);

  const page: Page = {
    texts() {
      const list = all().find((e) => e.hasClass("items"));
      if (list === undefined) {
        return [];
      }
      return list.childNodes
        .filter((n): n is FakeElement => n instanceof FakeElement && n.hasAttribute("data-item"))
        .map((li) => elements(li).find((e) => e.hasClass("text"))?.textContent ?? li.textContent);
    },
    control: () => all().find((e) => e.hasClass("earlier-control")),
    controlBeforeItems() {
      const order = all().filter((e) => e.hasClass("earlier-control") || e.hasClass("items"));
      return order[0]?.hasClass("earlier-control") === true;
    },
    async earlier() {
      const button = page.control()?.childNodes.find((n): n is FakeElement => n instanceof FakeElement && n.localName === "button");
      assert.ok(button !== undefined, `an Earlier messages button: ${container.textContent}`);
      await click(button);
    },
    async tick(ms) {
      await act(async () => {
        t.mock.timers.tick(ms);
      });
      await settle();
    },
    text: () => container.textContent,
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

// range is the items from..to-1 as the page shows them, oldest first.
function range(from: number, to: number): string[] {
  const out: string[] = [];
  for (let i = from; i < to; i++) {
    out.push(`Item ${i}`);
  }
  return out;
}

test("a long conversation opens on its latest window, and Earlier messages walks back to its start with no gap or repeat", async (t) => {
  const core = new WindowCore(95, 40);
  await withPage(t, core, async (page) => {
    assert.deepEqual(page.texts(), range(55, 95), "only the latest window is shown");
    assert.ok(core.calls.includes(`${PATH}?questions=1`), "the first read names no cursor");
    assert.ok(page.control() !== undefined && page.controlBeforeItems(), "the control is over the items");
    assert.ok(page.text().includes(EARLIER_MESSAGES));

    await page.earlier();
    assert.ok(core.calls.includes(`${PATH}?before=55`), core.calls.join(" "));
    assert.deepEqual(page.texts(), range(15, 95));

    await page.earlier();
    assert.ok(core.calls.includes(`${PATH}?before=15`), core.calls.join(" "));
    assert.deepEqual(page.texts(), range(0, 95), "every item once, in order");
    assert.ok(page.control() === undefined, `the control still shows: ${page.control()?.textContent}`);
  });
});

test("the Earlier messages control is over the items, at their old end", async (t) => {
  const core = new WindowCore(60, 40);
  await withPage(t, core, async (page) => {
    assert.deepEqual(page.texts(), range(20, 60));
    assert.ok(page.control() !== undefined && page.controlBeforeItems(), "the control is over the items");
    await page.earlier();
    assert.deepEqual(page.texts(), range(0, 60));
    assert.ok(page.control() === undefined, `the control still shows: ${page.control()?.textContent}`);
  });
});

test("a poll reads from the latest window's start and adds new items, keeping the earlier ones loaded", async (t) => {
  const core = new WindowCore(95, 40);
  await withPage(t, core, async (page) => {
    await page.earlier();
    assert.deepEqual(page.texts(), range(15, 95));

    core.n = 98;
    const before = core.calls.length;
    await page.tick(POLL_MS);
    const polls = core.calls.slice(before).filter((c) => c.startsWith(PATH));
    assert.deepEqual(polls, [`${PATH}?from=55&questions=1`], "the poll reads from the window's start");
    assert.deepEqual(page.texts(), range(15, 98), "the new items show at the end, the earlier ones stay");
  });
});

test("a poll the core answers with another window replaces what the page holds", async (t) => {
  const core = new WindowCore(95, 40);
  await withPage(t, core, async (page) => {
    await page.earlier();
    assert.deepEqual(page.texts(), range(15, 95));

    // The record is cut short: the window's start is past its end, so the
    // core answers its latest window.
    core.n = 50;
    await page.tick(POLL_MS);
    assert.deepEqual(page.texts(), range(10, 50), "only the core's new latest window is shown");
    await page.earlier();
    assert.deepEqual(page.texts(), range(0, 50));
  });
});

test("Earlier messages says it's loading while the read runs, and says so when the read fails", async (t) => {
  const core = new WindowCore(95, 40);
  await withPage(t, core, async (page) => {
    core.holding = true;
    await page.earlier();
    assert.ok(page.text().includes(EARLIER_LOADING), page.text());
    const button = page.control()?.childNodes.find((n): n is FakeElement => n instanceof FakeElement && n.localName === "button");
    assert.equal(button?.getAttribute("disabled"), "", "the control is off while it reads");
    core.release();
    await page.tick(0);
    assert.deepEqual(page.texts(), range(15, 95));

    core.failBefore = true;
    await page.earlier();
    assert.ok(page.text().includes(EARLIER_FAILED), page.text());
    assert.deepEqual(page.texts(), range(15, 95), "a failed read leaves what's shown");

    core.failBefore = false;
    await page.earlier();
    assert.ok(!page.text().includes(EARLIER_FAILED), page.text());
    assert.deepEqual(page.texts(), range(0, 95));
  });
});

// region is the column the conversation scrolls in: 700 pixels, from 100 down.
function region(): FakeElement {
  return columnOf(dom.document.body);
}

let layout: LaidOut;

function laidOut(t: TestContext): void {
  layout = layOut();
  t.after(layout.remove);
}

// topOf is how far the item naming text is under the column's upper edge.
function topOf(text: string): number {
  const li = elements(dom.document.body).find((e) => e.getAttribute("data-item") !== null && elements(e).some((c) => c.hasClass("text") && c.textContent === text));
  assert.ok(li !== undefined, `${text} is shown`);
  return layout.rect(li).top - layout.rect(region()).top;
}

async function scrollTo(top: number): Promise<void> {
  const el = region();
  el.scrollTop = top;
  await act(async () => {
    el.dispatchEvent(new FakeEvent("scroll"));
  });
}

const KEPT = "the item being read before the click stays where it was";

// Earlier messages puts the older window over the items shown, so the view
// moves with them. Items a poll adds go under the item the person reads and
// move nothing.
test("Earlier messages keeps the reading position, at the end of the view and scrolled up", async (t) => {
  laidOut(t);
  const core = new WindowCore(95, 40);
  await withPage(t, core, async (page) => {
    assert.equal(topOf("Item 94"), 600, "it opens with the latest item at the end");

    // At the end the latest item stays last: the older window goes over the
    // items, out of view.
    await page.earlier();
    assert.deepEqual(page.texts(), range(15, 95));
    assert.equal(topOf("Item 94"), 600, KEPT);

    // Scrolled up 60 pixels into Item 15, under the control's 40, it's the
    // first item in view. The next load keeps it there, though the control
    // over it goes.
    await scrollTo(100);
    assert.equal(topOf("Item 15"), -60);
    await page.earlier();
    assert.deepEqual(page.texts(), range(0, 95));
    assert.ok(page.control() === undefined, `the control still shows: ${page.control()?.textContent}`);
    assert.equal(topOf("Item 15"), -60, KEPT);
    assert.equal(region().scrollTop, 1560);
  });
});

test("the day over the first message goes to an earlier one that loads, and the message being read stays put", async (t) => {
  // A day line's row and the gap under it are 26 pixels.
  layout = layOut((el) => (el.hasClass("day-line") ? 26 : HEIGHTS(el)));
  t.after(layout.remove);
  // Item 55 is the first loaded, under the control's 40 and its day. The
  // person reads it part of the way down, or has its day at the view's top.
  for (const [scrolled, top] of [[96, -30], [50, 16]] as const) {
    await withPage(t, new WindowCore(95, 40), async (page) => {
      const days = () => elements(dom.document.body).filter((e) => e.hasClass("day-line")).length;
      await scrollTo(scrolled);
      assert.deepEqual([topOf("Item 55"), days()], [top, 1]);
      await page.earlier();
      assert.deepEqual(page.texts(), range(15, 95));
      assert.deepEqual([topOf("Item 55"), days()], [top, 1], KEPT);
    });
    t.mock.timers.reset();
  }
});

test("reading back when a poll adds items during and after an Earlier load, the item being read stays put", async (t) => {
  laidOut(t);
  const core = new WindowCore(95, 40);
  await withPage(t, core, async (page) => {
    // Under the control's 40 pixels, Item 58 is the first item in view, at 0.
    await scrollTo(340);
    assert.equal(topOf("Item 58"), 0);
    core.holding = true;
    await page.earlier();
    assert.ok(page.text().includes(EARLIER_LOADING), page.text());

    // Three new items land at the end while the read runs: nothing moves.
    core.n = 98;
    await page.tick(POLL_MS);
    assert.deepEqual(page.texts(), range(55, 98));
    assert.equal(region().scrollTop, 340);
    assert.equal(topOf("Item 58"), 0, KEPT);

    // The older window lands over the items: the view moves down by its 4,000
    // pixels, so Item 58 stays where it was.
    core.release();
    await page.tick(0);
    assert.deepEqual(page.texts(), range(15, 98));
    assert.equal(region().scrollTop, 4340);
    assert.equal(topOf("Item 58"), 0, KEPT);

    // Right after the load, more items land at the end and Item 58 still
    // stays put.
    core.n = 100;
    await page.tick(POLL_MS);
    assert.deepEqual(page.texts(), range(15, 100));
    assert.equal(region().scrollTop, 4340);
    assert.equal(topOf("Item 58"), 0, KEPT);
  });
});

test("at the end of the view, items a poll adds during an Earlier load show at the end and the view goes with them", async (t) => {
  laidOut(t);
  const core = new WindowCore(95, 40);
  await withPage(t, core, async (page) => {
    core.holding = true;
    await page.earlier();
    core.n = 98;
    await page.tick(POLL_MS);
    assert.deepEqual(page.texts(), range(55, 98));
    assert.equal(topOf("Item 97"), 600, "the newest item shows last");

    core.release();
    await page.tick(0);
    assert.deepEqual(page.texts(), range(15, 98));
    assert.equal(topOf("Item 97"), 600);
  });
});
