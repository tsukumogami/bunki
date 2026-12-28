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
        .filter((n): n is FakeElement => n instanceof FakeElement)
        .map((li) => /Item \d+/.exec(li.textContent)?.[0] ?? li.textContent);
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

// range is the items from..to-1 as the page shows them, newest first.
function range(from: number, to: number): string[] {
  const out: string[] = [];
  for (let i = to - 1; i >= from; i--) {
    out.push(`Item ${i}`);
  }
  return out;
}

test("a long conversation opens on its latest window, and Earlier messages walks back to its start with no gap or repeat", async (t) => {
  const core = new WindowCore(95, 40);
  await withPage(t, core, async (page) => {
    assert.deepEqual(page.texts(), range(55, 95), "only the latest window is shown");
    assert.ok(core.calls.includes(`${PATH}?questions=1`), "the first read names no cursor");
    assert.ok(page.control() !== undefined && !page.controlBeforeItems(), "the control is under the items");
    assert.ok(page.text().includes(EARLIER_MESSAGES));

    await page.earlier();
    assert.ok(core.calls.includes(`${PATH}?before=55`), core.calls.join(" "));
    assert.deepEqual(page.texts(), range(15, 95));

    await page.earlier();
    assert.ok(core.calls.includes(`${PATH}?before=15`), core.calls.join(" "));
    assert.deepEqual(page.texts(), range(0, 95), "every item once, in order");
    assert.equal(page.control(), undefined, "at the record's start there's no control");
  });
});

test("the Earlier messages control is under the items, at their old end", async (t) => {
  const core = new WindowCore(60, 40);
  await withPage(t, core, async (page) => {
    assert.deepEqual(page.texts(), range(20, 60));
    assert.ok(page.control() !== undefined && !page.controlBeforeItems(), "the control is under the items");
    await page.earlier();
    assert.deepEqual(page.texts(), range(0, 60));
    assert.equal(page.control(), undefined);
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
    assert.deepEqual(page.texts(), range(15, 98), "the new items show at the top, the earlier ones stay");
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

// laidOut gives every element a box, as a browser lays the page out: the
// main region's top is the view's top edge, and each conversation item is
// 100 pixels tall, its list starting 200 pixels into the region, scrolled by
// the region's scrollTop. It answers a function that takes the boxes away.
function laidOut(): () => void {
  const proto = FakeElement.prototype as unknown as { getBoundingClientRect?: () => { top: number; bottom: number } };
  proto.getBoundingClientRect = function (this: FakeElement) {
    if (this.hasClass("main")) {
      return { top: 0, bottom: 900 };
    }
    let region: FakeElement | null = null;
    for (let n = this.parentNode; n !== null; n = n.parentNode) {
      if (n instanceof FakeElement && n.hasClass("main")) {
        region = n;
        break;
      }
    }
    const index = (this.parentNode?.childNodes ?? []).filter((c) => c instanceof FakeElement).indexOf(this);
    const top = 200 + 100 * index - (region?.scrollTop ?? 0);
    return { top, bottom: top + 100 };
  };
  return () => {
    delete proto.getBoundingClientRect;
  };
}

// region is the main area, the region the conversation scrolls in.
function region(): FakeElement {
  const found = elements(dom.document.body).filter((e) => e.hasClass("main"));
  assert.equal(found.length, 1, "one conversation region");
  return found[0] as FakeElement;
}

// topOf is where the item naming text sits under the region's top edge, as
// laidOut places it.
function topOf(text: string): number {
  const list = elements(dom.document.body).find((e) => e.hasClass("items"));
  const rows = (list?.childNodes ?? []).filter((n): n is FakeElement => n instanceof FakeElement);
  const index = rows.findIndex((li) => /Item \d+/.exec(li.textContent)?.[0] === text);
  assert.ok(index >= 0, `${text} is shown`);
  return 200 + 100 * index - region().scrollTop;
}

async function scrollTo(top: number): Promise<void> {
  const el = region();
  el.scrollTop = top;
  await act(async () => {
    el.dispatchEvent(new FakeEvent("scroll"));
  });
}

const KEPT = "the item being read before the click stays where it was";

// Earlier messages puts the older window under the items shown, below the
// item the person reads, so a load moves nothing; items a poll adds go above
// it, and the view moves with them.
test("Earlier messages keeps the reading position, at the top of the view and scrolled down", async (t) => {
  t.after(laidOut());
  const core = new WindowCore(95, 40);
  await withPage(t, core, async (page) => {
    assert.equal(region().scrollTop, 0);
    assert.equal(topOf("Item 94"), 200);

    // At the top the latest item stays first: the older window goes under
    // the items, out of view.
    await page.earlier();
    assert.deepEqual(page.texts(), range(15, 95));
    assert.equal(region().scrollTop, 0);
    assert.equal(topOf("Item 94"), 200, KEPT);

    // Reading back, scrolled 3,800 pixels down, Item 58 is the first item
    // reaching below the top, at 0. The next load keeps it there.
    await scrollTo(3800);
    assert.equal(topOf("Item 58"), 0);
    await page.earlier();
    assert.deepEqual(page.texts(), range(0, 95));
    assert.equal(topOf("Item 58"), 0, KEPT);
    assert.equal(region().scrollTop, 3800);
  });
});

test("reading back when a poll adds items during and after an Earlier load, the item being read stays put", async (t) => {
  t.after(laidOut());
  const core = new WindowCore(95, 40);
  await withPage(t, core, async (page) => {
    // Scrolled 500 pixels down, Item 91 is the first item reaching below the
    // top, at 0.
    await scrollTo(500);
    assert.equal(topOf("Item 91"), 0);
    core.holding = true;
    await page.earlier();
    assert.ok(page.text().includes(EARLIER_LOADING), page.text());

    // Three new items land at the top while the read runs: the view moves
    // down by their 300 pixels, so Item 91 stays where it was.
    core.n = 98;
    await page.tick(POLL_MS);
    assert.deepEqual(page.texts(), range(55, 98));
    assert.equal(region().scrollTop, 800);
    assert.equal(topOf("Item 91"), 0, KEPT);

    // The older window lands under the items: nothing moves.
    core.release();
    await page.tick(0);
    assert.deepEqual(page.texts(), range(15, 98));
    assert.equal(region().scrollTop, 800);
    assert.equal(topOf("Item 91"), 0, KEPT);

    // Right after the load, more items land at the top and Item 91 still
    // stays put.
    core.n = 100;
    await page.tick(POLL_MS);
    assert.deepEqual(page.texts(), range(15, 100));
    assert.equal(region().scrollTop, 1000);
    assert.equal(topOf("Item 91"), 0, KEPT);
  });
});

test("at the top of the view, items a poll adds during an Earlier load show at the top and the view stays there", async (t) => {
  t.after(laidOut());
  const core = new WindowCore(95, 40);
  await withPage(t, core, async (page) => {
    core.holding = true;
    await page.earlier();
    core.n = 98;
    await page.tick(POLL_MS);
    assert.deepEqual(page.texts(), range(55, 98));
    assert.equal(region().scrollTop, 0);
    assert.equal(topOf("Item 97"), 200, "the newest item shows first");

    core.release();
    await page.tick(0);
    assert.deepEqual(page.texts(), range(15, 98));
    assert.equal(region().scrollTop, 0);
    assert.equal(topOf("Item 97"), 200);
  });
});
