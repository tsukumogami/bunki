// A row of the session list never opens on a press that was meant for what was
// there before it. The whole page is rendered into the fake DOM (see dom.ts)
// against a fake core, and Rows below gives the list a layout, so a press is
// made at a point and lands on whatever row the page has there by then.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { App, POLL_MS } from "../src/App";
import type { TaskEntry } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

// The guard sums what's scrolled around a row through this, which the fake DOM
// has no other need of.
Object.defineProperty(FakeElement.prototype, "parentElement", {
  configurable: true,
  get(this: FakeElement) {
    return this.parentNode instanceof FakeElement ? this.parentNode : null;
  },
});
for (const size of ["scrollHeight", "clientHeight"]) {
  Object.defineProperty(FakeElement.prototype, size, { configurable: true, value: 0 });
}
const resizes = new EventTarget();
for (const how of ["addEventListener", "removeEventListener"] as const) {
  Reflect.set(dom.window, how, (type: string, fn: () => void) => {
    if (type === "resize") {
      resizes[how](type, fn);
    }
  });
}

const WS = "/work/ws";
const ROW = 30;
const TOP = 100;
const BAND = 40;
// SETTLED is the first moment after a move that a row takes a press again.
const SETTLED = 700;

function task(id: string, minute: number): TaskEntry {
  return { id, name: id, created: `2026-11-30T10:${String(minute).padStart(2, "0")}:00Z`, agent: "claude", workspace_root: WS, mark: "working" };
}

function reply(body: unknown): Response {
  return new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });
}

class Page {
  now = 10_000;
  tasks: TaskEntry[] = [task("one", 3), task("two", 2), task("three", 1)];
  links: { id: string; parent: string }[] = [];
  failing = false;
  // checked is when bunki-core has the workspaces' answer, with the setup's.
  checked: Promise<void> = Promise.resolve();

  constructor(
    private readonly t: TestContext,
    readonly root: FakeElement,
  ) {}

  readonly fetch: Fetch = async (input) => {
    // An answer never comes in the same task as the press that asked for it.
    await new Promise((resolve) => setTimeout(resolve, 5));
    if (input === "/api/tasks") {
      return reply({ schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: this.tasks });
    }
    if (input === "/api/workspaces") {
      await this.checked;
      const setup = this.failing ? [{ id: "claude-sign-in", state: "unknown", sentence: "Claude Code may not be signed in.", fix: [] }] : [];
      return reply({ schema: "bunki.workspaces/v1", state: "ready", workspaces: [{ name: "ws", root: WS, skills: true }], setup });
    }
    if (input.startsWith("/api/lineage?root=")) {
      return reply({ schema: "bunki.lineage/v1", workspace_root: WS, status: "ok", links: this.links });
    }
    const m = /^\/api\/tasks\/([^/]+)\/conversation/.exec(input);
    if (m?.[1] !== undefined) {
      return reply({ schema: "bunki.conversation/v1", task: { id: m[1], name: m[1] }, status: "ok", items: [] });
    }
    return new Response("{}", { status: 404 });
  };

  find(want: (e: FakeElement) => boolean): FakeElement[] {
    return elements(this.root).filter(want);
  }

  rows(): FakeElement[] {
    return this.find((e) => e.localName === "button" && e.hasClass("task"));
  }

  list(): FakeElement {
    const found = this.find((e) => e.hasClass("task-list"))[0];
    assert.ok(found, "the list shows");
    return found;
  }

  row(id: string): FakeElement {
    const found = this.rows().find((e) => e.getAttribute("data-settles") === `row:${id}`);
    assert.ok(found, `the list shows ${id}`);
    return found;
  }

  // rect is where a row is, or a branch's toggle beside it, or an entry of the
  // home view's. Nothing else has a place.
  rect(el: FakeElement): { top: number; bottom: number; left: number; right: number } {
    const entry = (this.find((e) => e.hasClass("home-entry")) as unknown[]).indexOf(el);
    if (entry >= 0) {
      return { top: TOP + entry * ROW, bottom: TOP + (entry + 1) * ROW, left: 400, right: 800 };
    }
    const rows = this.rows();
    const toggle = el.hasClass("tree-toggle");
    const at = rows.findIndex((r) => (toggle ? r.parentNode === el.parentNode : (r as unknown) === el));
    if (at < 0) {
      return { top: 0, bottom: 0, left: 0, right: 0 };
    }
    const band = this.find((e) => e.hasClass("setup-band")).length > 0 ? BAND : 0;
    const top = TOP + band + at * ROW - this.list().scrollTop;
    return { top, bottom: top + ROW, left: toggle ? 280 : 0, right: toggle ? 304 : 280 };
  }

  // at is the row at a height.
  at(y: number): FakeElement {
    const found = this.rows().find((r) => y >= this.rect(r).top && y < this.rect(r).bottom);
    assert.ok(found, `a row lies at ${y}`);
    return found;
  }

  async send(target: FakeElement, types: string[], init: ConstructorParameters<typeof FakeEvent>[1] = {}): Promise<void> {
    await act(async () => {
      for (const type of types) {
        target.dispatchEvent(new FakeEvent(type, { timeStamp: this.now, ...init }));
      }
    });
    await settle();
  }

  async clickAt(y: number): Promise<void> {
    await this.send(this.at(y), ["pointerdown", "pointerup", "click"], { clientX: 50, clientY: y });
  }

  async strike(el: FakeElement, key: "Enter" | " "): Promise<void> {
    await this.send(el, key === "Enter" ? ["keydown", "click", "keyup"] : ["keydown", "keyup", "click"], { key });
  }

  // refresh is the page's own read on its timer.
  async refresh(): Promise<void> {
    this.now += POLL_MS;
    await act(async () => {
      this.t.mock.timers.tick(POLL_MS);
    });
    await settle();
  }

  opened(): string | undefined {
    return this.rows()
      .find((r) => r.getAttribute("aria-current") === "true")
      ?.getAttribute("data-settles")
      ?.slice("row:".length);
  }
}

// bridge is the desktop app's, which the setup band's Check again needs.
const bridge = {
  observe: () => {},
  listed: () => {},
  onSelect: () => () => {},
  notificationsOff: async () => false,
  onNotificationsOff: () => () => {},
  recheck: async () => {},
  githubSignIn: async () => "signed-in" as const,
};

// settle waits for the page's reads. What one brings is drawn as its act ends,
// and only then does the page ask for what follows from it.
async function settle(): Promise<void> {
  for (let i = 0; i < 6; i++) {
    await act(async () => {
      await new Promise<void>((resolve) => setTimeout(resolve, 8));
    });
  }
}

async function withPage(t: TestContext, body: (page: Page) => Promise<void>, before: (page: Page) => void = () => {}): Promise<void> {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const page = new Page(t, container);
  before(page);
  const proto = FakeElement.prototype as unknown as { getBoundingClientRect?: (this: FakeElement) => unknown };
  proto.getBoundingClientRect = function () {
    return page.rect(this);
  };
  t.mock.timers.enable({ apis: ["setInterval"] });
  t.mock.method(performance, "now", () => page.now);
  const root = createRoot(container as unknown as Element);
  try {
    await act(async () => {
      root.render(<App fetchFn={withNeeds(page.fetch)} bridge={bridge} />);
    });
    await settle();
    assert.equal(page.rows().length, page.tasks.length, "every session has a row");
    page.now += 5000;
    await body(page);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
    delete proto.getBoundingClientRect;
    t.mock.timers.reset();
    t.mock.restoreAll();
  }
}

// MIDDLE is the middle of the second row, where the pointer rests.
const MIDDLE = TOP + ROW + ROW / 2;

// Each brings another row to MIDDLE, and gives which.
// answer has a held workspaces read answer.
let answer = () => {};
const MOVES: Record<string, { lead: (page: Page) => Promise<void>; then: string; before?: (page: Page) => void }> = {
  "a session that starts above it": {
    lead: async (page) => {
      page.tasks = [task("new", 9), ...page.tasks];
      await page.refresh();
    },
    then: "one",
  },
  "a session that's removed above it": {
    lead: async (page) => {
      page.tasks = page.tasks.slice(1);
      await page.refresh();
    },
    then: "three",
  },
  "the setup band coming": {
    before: (page) => {
      page.failing = true;
      page.checked = new Promise((resolve) => (answer = resolve));
    },
    lead: async (page) => {
      assert.equal(page.find((e) => e.hasClass("setup-band")).length, 0, "no answer yet");
      answer();
      await settle();
      assert.equal(page.find((e) => e.hasClass("setup-band")).length, 1, "the band is there");
    },
    then: "one",
  },
  "the setup band going away": {
    before: (page) => {
      page.failing = true;
    },
    lead: async (page) => {
      page.failing = false;
      await page.send(page.find((e) => e.hasClass("setup-check"))[0] as FakeElement, ["click"]);
      assert.equal(page.find((e) => e.hasClass("setup-band")).length, 0, "the band is gone");
    },
    then: "two",
  },
  "a scroll the page made": {
    lead: async (page) => {
      page.list().scrollTop = ROW;
      await page.send(page.list(), ["scroll"]);
    },
    then: "three",
  },
};

for (const [what, { lead, then, before }] of Object.entries(MOVES)) {
  test(`a row brought under the pointer by ${what} takes no press for ${SETTLED} ms`, async (t) => {
    await withPage(
      t,
      async (page) => {
        await lead(page);
        const moved = page.now;
        assert.equal(page.at(MIDDLE).getAttribute("data-settles"), `row:${then}`, "another row lies there now");
        for (const later of [0, 30, SETTLED - 1]) {
          page.now = moved + later;
          await page.clickAt(MIDDLE);
          assert.equal(page.opened(), undefined, `a click ${later} ms after opens nothing`);
          await page.strike(page.row(then), "Enter");
          assert.equal(page.opened(), undefined, `Enter ${later} ms after opens nothing`);
          await page.strike(page.row(then), " ");
          assert.equal(page.opened(), undefined, `Space ${later} ms after opens nothing`);
        }
        page.now = moved + SETTLED + 1;
        await page.clickAt(MIDDLE);
        assert.equal(page.opened(), then, `a click ${SETTLED + 1} ms after opens it`);
      },
      before,
    );
  });
}

for (const key of ["Enter", " "] as const) {
  test(`${key === " " ? "Space" : key} opens a row that moved, once it has settled`, async (t) => {
    await withPage(t, async (page) => {
      page.tasks = [task("new", 9), ...page.tasks];
      await page.refresh();
      page.now += SETTLED + 1;
      await page.strike(page.row("one"), key);
      assert.equal(page.opened(), "one");
    });
  });
}

test("a press that began before its row moved opens nothing, however long it's held", async (t) => {
  await withPage(t, async (page) => {
    await page.send(page.row("one"), ["pointerdown"], { clientX: 50, clientY: TOP + 5 });
    page.tasks = [task("new", 9), ...page.tasks];
    await page.refresh();
    page.now += 3000;
    await page.send(page.row("one"), ["pointerup", "click"], { clientX: 50, clientY: TOP + 5 });
    assert.equal(page.opened(), undefined);
  });
});

test(`a row that has just arrived takes no press for ${SETTLED} ms, though no other moved`, async (t) => {
  await withPage(t, async (page) => {
    page.tasks = [...page.tasks, task("older", 0)];
    await page.refresh();
    const arrived = page.now;
    for (const later of [0, SETTLED - 1]) {
      page.now = arrived + later;
      await page.clickAt(TOP + 3 * ROW + 5);
      // Checked between the two: a second press would close what the first opened.
      assert.equal(page.opened(), undefined, `a click, ${later} ms after`);
      await page.strike(page.row("older"), "Enter");
      assert.equal(page.opened(), undefined, `Enter, ${later} ms after`);
    }
    page.now = arrived + SETTLED + 1;
    await page.clickAt(TOP + 3 * ROW + 5);
    assert.equal(page.opened(), "older");
  });
});

test("a branch's toggle that has just arrived folds nothing until it has settled", async (t) => {
  await withPage(t, async (page) => {
    page.links = [{ id: "two", parent: "one" }];
    await page.refresh();
    const press = async () => {
      const toggle = page.find((e) => e.hasClass("tree-toggle"))[0] as FakeElement;
      await page.send(toggle, ["pointerdown", "pointerup", "click"], { clientX: 290, clientY: TOP + 5 });
      return page.rows().length;
    };
    assert.equal(await press(), 3, "at once");
    page.now += SETTLED + 1;
    assert.equal(await press(), 2, "later");
  });
});

test("a row that stayed where it was takes a press at once", async (t) => {
  await withPage(t, async (page) => {
    page.tasks = [...page.tasks, task("older", 0)];
    await page.refresh();
    assert.equal(page.rows().length, 4);
    await page.clickAt(MIDDLE);
    assert.equal(page.opened(), "two");
  });
});

test("the person's own scrolling holds nothing up", async (t) => {
  for (const how of ["wheel", "PageDown"]) {
    await t.test(how, async (st) => {
      await withPage(st, async (page) => {
        await page.send(page.list(), [how === "wheel" ? "wheel" : "keydown"], how === "wheel" ? {} : { key: how });
        page.list().scrollTop = ROW;
        await page.send(page.list(), ["scroll"]);
        await page.clickAt(MIDDLE);
        assert.equal(page.opened(), "three");
      });
    });
  }
});

test("a finger that scrolls longer than half a second holds nothing up", async (t) => {
  await withPage(t, async (page) => {
    await page.send(page.list(), ["pointerdown", "pointermove", "pointercancel"], { clientX: 50, clientY: MIDDLE });
    page.now += 600;
    await page.send(page.list(), ["touchmove"]);
    page.list().scrollTop = ROW;
    await page.send(page.list(), ["scroll"]);
    await page.clickAt(MIDDLE);
    assert.equal(page.opened(), "three");
  });
});

test("dragging the scrollbar's thumb holds nothing up however long it takes, and a scroll after it's let go of does", async (t) => {
  for (const last of [[], ["pointerup"], ["pointercancel"]]) {
    await withPage(t, async (page) => {
      // The browser sends no pointermove meanwhile.
      await page.send(page.list(), ["pointerdown"], { clientX: 298, clientY: TOP });
      page.now += 2000;
      await page.send(page.list(), last);
      page.list().scrollTop = ROW;
      await page.send(page.list(), ["scroll"]);
      await page.clickAt(MIDDLE);
      assert.equal(page.opened(), last.length === 0 ? "three" : undefined, last.join() || "held");
    });
  }
});

test("a row the browser scrolls under the pointer as the list got shorter takes no press, though the wheel just turned", async (t) => {
  await withPage(t, async (page) => {
    // The list shows three rows and is scrolled to its end.
    page.tasks = [task("new", 9), ...page.tasks];
    await page.refresh();
    const list = page.list();
    let top = ROW;
    Object.defineProperty(list, "scrollHeight", { configurable: true, get: () => page.rows().length * ROW });
    Object.defineProperty(list, "clientHeight", { configurable: true, get: () => 3 * ROW });
    Object.defineProperty(list, "scrollTop", { configurable: true, get: () => Math.min(top, (page.rows().length - 3) * ROW), set: (v: number) => (top = v) });
    await page.send(list, ["scroll"]);
    assert.equal(page.at(MIDDLE).getAttribute("data-settles"), "row:two");
    page.now += POLL_MS - 100;
    await page.send(list, ["wheel"]);
    page.now += 100 - POLL_MS;
    page.tasks = page.tasks.slice(0, -1);
    await page.refresh();
    assert.equal(page.at(MIDDLE).getAttribute("data-settles"), "row:one", "another row lies there now");
    await page.clickAt(MIDDLE);
    assert.equal(page.opened(), undefined);
  });
});

test("the home view that Esc brings takes a press at once, and one that comes by itself doesn't", async (t) => {
  const replied = (page: Page) => {
    page.tasks = [{ ...task("one", 3), mark: "your_turn" }, task("two", 2)];
  };
  const entry = (page: Page) => page.find((e) => e.hasClass("home-entry"))[0] as FakeElement;
  await withPage(
    t,
    async (page) => {
      await page.clickAt(TOP + ROW + 5);
      assert.equal(page.opened(), "two");
      page.now += 5000;
      await page.send(page.root, ["keydown", "keyup"], { key: "Escape" });
      assert.equal(page.opened(), undefined, "Esc went to the home view");
      await page.send(entry(page), ["pointerdown", "pointerup", "click"], { clientX: 500, clientY: TOP + 5 });
      assert.equal(page.opened(), "one");
    },
    replied,
  );
  await withPage(t, async (page) => {
    replied(page);
    await page.refresh();
    await page.send(entry(page), ["pointerdown", "pointerup", "click"], { clientX: 500, clientY: TOP + 5 });
    assert.equal(page.opened(), undefined, "a session that just replied");
    page.now += SETTLED + 1;
    await page.send(entry(page), ["pointerdown", "pointerup", "click"], { clientX: 500, clientY: TOP + 5 });
    assert.equal(page.opened(), "one");
  });
});

test("a key typed in a text field is no scroll of the person's: what the page then scrolls under the pointer takes no press", async (t) => {
  for (const field of ["input", "textarea"]) {
    for (const key of [" ", "Home", "End", "ArrowUp", "ArrowDown"]) {
      await t.test(`${JSON.stringify(key)} in ${field}`, async (st) => {
        await withPage(st, async (page) => {
          const typed = dom.document.createElement(field);
          page.root.appendChild(typed);
          await page.send(typed, ["keydown", "keyup"], { key });
          page.list().scrollTop = ROW;
          await page.send(page.list(), ["scroll"]);
          await page.clickAt(MIDDLE);
          const opened = page.opened();
          typed.remove();
          assert.equal(opened, undefined);
        });
      });
    }
  }
});

test("a row that moved while the person scrolled takes no press, as any that moved", async (t) => {
  await withPage(t, async (page) => {
    page.tasks = [task("new", 9), ...page.tasks];
    page.now += POLL_MS - 10;
    await page.send(page.list(), ["wheel"]);
    page.now += 10 - POLL_MS;
    await page.refresh();
    await page.clickAt(MIDDLE);
    assert.equal(page.opened(), undefined);
  });
});

test("what the person's own press moves is ready at once", async (t) => {
  await withPage(
    t,
    async (page) => {
      const toggle = page.find((e) => e.hasClass("tree-toggle"))[0] as FakeElement;
      await page.send(toggle, ["pointerdown", "pointerup", "click"], { clientX: 290, clientY: TOP + 5 });
      assert.equal(page.rows().length, 2, "the branch is folded");
      await page.clickAt(MIDDLE);
      assert.equal(page.opened(), "three");
    },
    (page) => {
      page.links = [{ id: "two", parent: "one" }];
    },
  );
});

test("a window resized moves its rows too", async (t) => {
  await withPage(t, async (page) => {
    page.list().scrollTop = ROW;
    await act(async () => {
      resizes.dispatchEvent(new Event("resize"));
    });
    await page.clickAt(MIDDLE);
    assert.equal(page.opened(), undefined);
  });
});
