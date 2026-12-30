// The order of the Waiting screen's cards (cardOrder.ts), on the whole page:
// permission requests first, then questions with a button for every answer, then
// the rest, the longest wait first in each. It's settled once, when the times of the permission requests
// are read or a second after the screen opened, and nothing moves after that.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { App, POLL_MS } from "../src/App";
import { SETTLE_MS } from "../src/cardPlace";
import { ORDER_WAIT_MS } from "../src/cardOrder";
import type { LineageLink, Need, TaskEntry } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
const { createRoot } = await import("react-dom/client");

const WS = "/work/ws";
const LONG_AFTER = 5000;

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

const byClass = (root: FakeElement, name: string) => elements(root).filter((e) => e.hasClass(name));

// CARD is how high each card is drawn, and LINE each button in it.
const CARD = 200;
const LINE = 30;

class Page {
  now = 10_000;
  tasks: TaskEntry[] = [];
  links: LineageLink[] = [];
  needs = new Map<string, Need[]>();
  // raised is how many minutes ago each session's permission request came.
  raised = new Map<string, number>();
  // hung are the sessions whose conversation read gets no answer until
  // answer is called, and failing those whose read fails.
  hung = new Set<string>();
  failing = new Set<string>();
  asked: string[] = [];
  // slots is how many conversation reads the core takes at once, reading how
  // many it's at, and most the most it was ever at.
  slots = Infinity;
  reading = 0;
  most = 0;
  // notices are the sessions whose conversation says to answer elsewhere, down
  // says no read gets through, and listed holds the session list back.
  notices = new Set<string>();
  down = false;
  listed: Promise<void> | undefined;
  posts: string[] = [];
  private readonly waiting = new Map<string, () => void>();

  constructor(
    readonly t: TestContext,
    readonly root: FakeElement,
  ) {}

  // session adds one that started started minutes ago; the list has the newest
  // first, whatever waits longest.
  session(id: string, started: number, over: Partial<TaskEntry> = {}): void {
    this.tasks.push({ id, name: id, created: new Date(Date.UTC(2026, 10, 30, 10) - started * 60_000).toISOString(), agent: "claude", workspace_root: WS, mark: "working", ...over });
  }

  permission(id: string, started: number, minutes: number): void {
    this.session(id, started, { mark: "waiting", wait: { kind: "permission", card: true } });
    this.raised.set(id, minutes);
  }

  // question adds a session whose question is minutes old, listed with those of
  // top, the session it's under.
  question(id: string, started: number, minutes: number, top = id): void {
    this.session(id, started);
    this.asks(id, minutes, top);
  }

  // asks gives a session that's there a question.
  asks(id: string, minutes: number, top = id): void {
    this.needs.set(top, [{ identity: `q-${id}`, need_kind: "ask", text: `Question of ${id}?`, shortened: false, notify_text: `Question of ${id}?`, choices: [], age_seconds: minutes * 60, raised_by: { name: `anchor-${id}`, task_id: id } }]);
  }

  // stopped is a session at a dialog, which has no time that can be read.
  stopped(id: string, started: number): void {
    this.session(id, started, { mark: "waiting", wait: { kind: "dialog", card: false } });
  }

  // late holds a read back, by its path.
  late = new Map<string, Promise<void>>();
  readonly fetch: Fetch = async (input, init) => {
    await this.late.get(input);
    return this.served(input, init);
  };

  private readonly served: Fetch = withNeeds(
    async (input, init) => {
      if (this.down) {
        throw new Error("the core is away");
      }
      if (init?.method === "POST") {
        this.posts.push(input);
        return reply(200, { applied: true });
      }
      if (input === "/api/tasks") {
        await this.listed;
        return reply(200, { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: this.tasks });
      }
      if (input === "/api/workspaces") {
        return reply(200, { schema: "bunki.workspaces/v1", state: "ready", workspaces: [{ name: "tools", root: WS, skills: true }] });
      }
      if (input === "/api/run-as") {
        return reply(200, { schema: "bunki.run-as/v1", options: [] });
      }
      if (input === "/api/makes") {
        return reply(200, { schema: "bunki.makes/v1", current: null, last: null, records: [] });
      }
      if (input.startsWith("/api/lineage?root=")) {
        return reply(200, { schema: "bunki.lineage/v1", workspace_root: WS, status: "ok", links: this.links });
      }
      const id = /^\/api\/tasks\/([^/]+)\/conversation/.exec(input)?.[1];
      if (id !== undefined) {
        this.asked.push(id);
        if (this.reading >= this.slots) {
          return reply(503, {});
        }
        if (this.failing.has(id)) {
          return reply(500, {});
        }
        this.most = Math.max(this.most, ++this.reading);
        try {
          await (this.hung.has(id)
            ? new Promise<void>((resolve, reject) => {
                this.waiting.set(id, resolve);
                init?.signal?.addEventListener("abort", () => reject(new Error("aborted")));
              })
            : new Promise<void>((resolve) => setImmediate(resolve)));
        } finally {
          this.reading--;
        }
        if (this.notices.has(id)) {
          return reply(200, { schema: "bunki.conversation/v1", task: { id, name: id }, status: "ok", items: [], notice: { kind: "permission", reason: "stood_too_long", attach: `claude attach ${id}` } });
        }
        const minutes = this.raised.get(id);
        const card = minutes === undefined ? {} : { card: { id: `r-${id}`, tool: "Bash", text: "make test", raised_at: new Date(Date.now() - minutes * 60_000).toISOString(), shortened: false, touches_bunki: false } };
        return reply(200, { schema: "bunki.conversation/v1", task: { id, name: id }, status: "ok", items: [], ...card });
      }
      return reply(404, {});
    },
    (id) => this.needs.get(id),
  );

  async answer(id: string): Promise<void> {
    this.hung.delete(id);
    await act(async () => this.waiting.get(id)?.());
    await settle();
  }

  // pass lets ms go by on the page's clock and its timers.
  async pass(ms: number): Promise<void> {
    this.now += ms;
    await act(async () => this.t.mock.timers.tick(ms));
    await settle();
  }

  async send(el: FakeElement | undefined, types: string[]): Promise<void> {
    assert.ok(el !== undefined, "the control is there");
    await act(async () => {
      for (const type of types) {
        el.dispatchEvent(new FakeEvent(type, { timeStamp: this.now, clientX: 10, clientY: this.rect(el).top + 1 }));
      }
      // The guard's own doing ends with a timer of no length.
      this.t.mock.timers.tick(1);
    });
    await settle();
  }

  press = (el: FakeElement | undefined) => this.send(el, ["pointerdown", "pointerup", "click"]);

  // open goes to Overview and from there to the Waiting screen.
  async open(): Promise<void> {
    await this.pass(LONG_AFTER);
    await this.press(byClass(this.root, "wordmark")[0]);
    this.asked = [];
    await this.press(byClass(this.root, "rail-waiting")[0]);
  }

  names = () => this.cards().map((c) => byClass(c, "home-name")[0]?.textContent);
  cards = () => byClass(this.root, "waiting-card");
  card = (name: string) => this.cards().find((c) => byClass(c, "home-name")[0]?.textContent === name) as FakeElement;
  button = (name: string, says: string) => elements(this.card(name)).find((e) => e.localName === "button" && e.textContent === says);
  filled = () => this.cards().filter((c) => elements(c).some((e) => e.textContent === "Allow once")).length;
  screens = () => byClass(this.root, "waiting-screen").length;

  // rect stacks the cards one under the other, and each card's buttons in it.
  rect(el: FakeElement): { top: number; bottom: number; left: number; right: number } {
    const at = this.cards().findIndex((c) => c.contains(el));
    if (at < 0) {
      return { top: 0, bottom: 0, left: 0, right: 0 };
    }
    const line = elements(this.cards()[at] as FakeElement)
      .filter((e) => e.localName === "button")
      .findIndex((b) => b === el);
    const top = 100 + at * CARD + Math.max(line, 0) * LINE;
    return { top, bottom: top + LINE, left: 0, right: 100 };
  }
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 30; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

async function withPage(t: TestContext, fill: (page: Page) => void, body: (page: Page) => Promise<void>, opens = true): Promise<void> {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const page = new Page(t, container);
  fill(page);
  const proto = FakeElement.prototype as unknown as { getBoundingClientRect?: (this: FakeElement) => unknown };
  proto.getBoundingClientRect = function () {
    return page.rect(this);
  };
  t.mock.timers.enable({ apis: ["setInterval", "setTimeout"] });
  t.mock.method(performance, "now", () => page.now);
  const root = createRoot(container as unknown as Element);
  try {
    await act(async () => {
      root.render(<App fetchFn={page.fetch} />);
    });
    await settle();
    if (opens) {
      await page.open();
    }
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

test("the cards that can be answered on the screen come first, then the rest, in both the longest wait first across every top session", async (t) => {
  await withPage(
    t,
    (page) => {
      page.session("boss", 90);
      page.question("docs", 80, 12, "boss");
      page.permission("export", 70, 4);
      page.links = ["docs", "export"].map((id) => ({ id, parent: "boss" }));
      page.question("library", 1, 40);
      page.permission("deploy", 2, 9);
      page.permission("lint", 60, 30);
      page.stopped("dialog", 3);
    },
    async (page) => {
      assert.deepEqual(page.names(), ["lint", "deploy", "export", "library", "docs", "dialog"]);
    },
  );
});

test("a permission request that can't be answered on the screen isn't among the first", async (t) => {
  await withPage(
    t,
    (page) => {
      page.session("shut", 1, { mark: "waiting", wait: { kind: "permission", card: false } });
      page.question("asks", 30, 5);
      page.permission("held", 60, 2);
    },
    async (page) => {
      assert.deepEqual(page.names(), ["held", "asks", "shut"]);
    },
  );
});

test("a new card goes to the end of the open screen, whatever it is, and opening the screen again sorts anew", async (t) => {
  await withPage(
    t,
    (page) => {
      page.question("asks", 30, 5);
      page.permission("early", 20, 10);
    },
    async (page) => {
      assert.deepEqual(page.names(), ["early", "asks"]);
      page.permission("oldest", 40, 60);
      await page.pass(LONG_AFTER);
      assert.deepEqual(page.names(), ["early", "asks", "oldest"]);
      page.question("later", 50, 70);
      for (let i = 0; i < 8 && page.names().length < 4; i++) {
        await page.pass(LONG_AFTER);
      }
      assert.deepEqual(page.names(), ["early", "asks", "oldest", "later"], "though both waited longest");
      await page.open();
      assert.deepEqual(page.names(), ["oldest", "early", "later", "asks"]);
    },
  );
});

// three fills a page with three requests, listed as one, two, three, whose
// waits are the other way round, and a question under them.
function three(page: Page): void {
  page.permission("one", 1, 5);
  page.permission("two", 2, 10);
  page.permission("three", 3, 20);
  page.question("asks", 4, 90);
}
const AS_LISTED = ["one", "two", "three", "asks"];

test("a read that hangs doesn't hold up the order: it's settled a second after the opening, a request without a time last in its part, and a late answer moves nothing", async (t) => {
  await withPage(
    t,
    (page) => {
      three(page);
      page.hung.add("three");
    },
    async (page) => {
      assert.deepEqual(page.names(), AS_LISTED);
      await page.pass(ORDER_WAIT_MS / 2);
      assert.equal(page.filled(), 2, "those read before it can be answered");
      assert.ok(page.button("three", "Open the session") !== undefined, "and the one that hangs can be opened");
      assert.equal(page.button("two", "Open the session"), undefined);
      assert.deepEqual(page.names(), AS_LISTED, "nothing moves before the order is settled");
      await page.pass(ORDER_WAIT_MS / 2);
      const settled = ["two", "one", "three", "asks"];
      assert.deepEqual(page.names(), settled);
      page.raised.set("three", 60);
      await page.answer("three");
      assert.equal(page.filled(), 3, "the late one can be answered too");
      assert.deepEqual(page.names(), settled, "where it stood");
      await page.pass(LONG_AFTER);
      assert.deepEqual(page.names(), settled);
    },
  );
});

test("a read that fails holds back no other either", async (t) => {
  await withPage(
    t,
    (page) => {
      three(page);
      page.failing.add("two");
    },
    async (page) => {
      assert.equal(page.filled(), 2);
      await page.pass(ORDER_WAIT_MS);
      assert.deepEqual(page.names(), ["three", "one", "two", "asks"]);
      page.failing.clear();
      await page.pass(LONG_AFTER);
      assert.equal(page.filled(), 3);
      assert.deepEqual(page.names(), ["three", "one", "two", "asks"], "and its answer moves nothing");
    },
  );
});

// Each is something the person does on the screen while its reads are going.
const DOES: Record<string, (page: Page) => Promise<void>> = {
  "opened a question": (page) => page.press(elements(page.card("asks")).find((e) => e.getAttribute("aria-expanded") === "false")),
  "put the focus in a card": (page) => page.send(byClass(page.card("two"), "waiting-card-heading")[0], ["focusin"]),
  scrolled: async (page) => {
    const region = elements(page.root).find((e) => e.localName === "main") as FakeElement;
    region.scrollTop = 40;
    await page.send(region, ["scroll"]);
    region.scrollTop = 0;
    await page.send(region, ["scroll"]);
  },
};

for (const [what, does] of Object.entries(DOES)) {
  test(`once the person has ${what}, nothing moves until the screen is opened again`, async (t) => {
    await withPage(
      t,
      (page) => {
        three(page);
        page.hung.add("one");
      },
      async (page) => {
        await page.pass(SETTLE_MS);
        await does(page);
        await page.pass(ORDER_WAIT_MS);
        assert.deepEqual(page.names(), AS_LISTED, "at the limit");
        await page.answer("one");
        assert.equal(page.filled(), 3);
        assert.deepEqual(page.names(), AS_LISTED, "with every time read");
        await page.open();
        assert.deepEqual(page.names(), ["three", "two", "one", "asks"]);
      },
    );
  });
}

test("the scroll back to the top as the screen opens, and one of the session list, don't count as the person's", async (t) => {
  await withPage(
    t,
    (page) => {
      three(page);
      page.hung.add("one");
    },
    async (page) => {
      await page.send(elements(page.root).find((e) => e.localName === "main"), ["scroll"]);
      const list = byClass(page.root, "tasks")[0] as FakeElement;
      list.scrollTop = 40;
      await page.send(list, ["scroll"]);
      await page.answer("one");
      assert.deepEqual(page.names(), ["three", "two", "one", "asks"]);
    },
  );
});

test("after that move a press on any of a card's buttons does nothing for 700 ms, and then it counts", async (t) => {
  for (const says of ["Allow once", "Deny", "heading", "Open the session"]) {
    // With last's request the younger one, nothing moves, and a press at the
    // same moment counts: it's the move that holds it up.
    for (const [minutes, after, counts] of [
      [20, 100, false],
      [20, SETTLE_MS - 1, false],
      [20, SETTLE_MS, true],
      [2, 100, true],
    ] as const) {
      await withPage(
        t,
        (page) => {
          page.permission("first", 1, 5);
          page.asks("first", 1);
          page.permission("last", 2, minutes);
          page.hung.add("last");
        },
        async (page) => {
          // The first card also has a question, so it ends in Open the session,
          // and has been there long enough for its own buttons.
          page.now += LONG_AFTER;
          await page.answer("last");
          assert.deepEqual(page.names(), minutes === 20 ? ["last", "first"] : ["first", "last"]);
          page.now += after;
          await page.press(says === "heading" ? byClass(page.card("first"), "waiting-card-heading")[0] : page.button("first", says));
          const done = says === "Allow once" || says === "Deny" ? page.posts.length === 1 : page.screens() === 0;
          assert.equal(done, counts, `${says}, ${after} ms after a request ${minutes} minutes old`);
        },
      );
    }
  }
});

test("a screen opened before the session list is there puts its cards in the same order", async (t) => {
  let come = () => {};
  let tell = () => {};
  await withPage(
    t,
    (page) => {
      three(page);
      page.question("elder", 5, 120);
      page.listed = new Promise((resolve) => (come = resolve));
      page.late.set("/api/tasks/elder/needs", new Promise((resolve) => (tell = resolve)));
    },
    async (page) => {
      await page.press(byClass(page.root, "rail-waiting")[0]);
      assert.equal(page.screens(), 1);
      assert.deepEqual(page.names(), []);
      come();
      page.listed = undefined;
      await page.pass(1);
      assert.deepEqual(page.names(), [...AS_LISTED], "nothing moves while the first questions are being read");
      tell();
      await page.pass(1);
      assert.deepEqual(page.names(), ["three", "two", "one", "elder", "asks"]);
      page.permission("new", 6, 200);
      await page.pass(LONG_AFTER);
      assert.equal(page.names().at(-1), "new");
    },
    false,
  );
});

test("a connection lost before the order is settled settles it once it's back", async (t) => {
  await withPage(
    t,
    (page) => {
      three(page);
      page.hung.add("one");
    },
    async (page) => {
      // The screen opens just before the list is read again, so that read fails
      // while the order still waits.
      await page.pass(POLL_MS - ORDER_WAIT_MS / 2);
      await page.open();
      page.down = true;
      await page.pass(ORDER_WAIT_MS / 2);
      assert.deepEqual(page.names(), [], "nothing is told while it's lost");
      await page.pass(ORDER_WAIT_MS);
      page.down = false;
      await page.answer("one");
      await page.pass(POLL_MS);
      assert.equal(page.filled(), 3);
      assert.deepEqual(page.names(), ["three", "two", "one", "asks"]);
    },
    false,
  );
});

test("a question that's all the screen shows while the connection is lost keeps its place when the rest is back", async (t) => {
  await withPage(
    t,
    three,
    async (page) => {
      await page.pass(LONG_AFTER);
      await page.press(elements(page.card("asks")).find((e) => e.getAttribute("aria-expanded") === "false"));
      page.down = true;
      await page.pass(POLL_MS);
      await page.press(byClass(page.root, "wordmark")[0]);
      await page.press(byClass(page.root, "rail-waiting")[0]);
      assert.deepEqual(page.names(), ["asks"]);
      await page.send(byClass(page.card("asks"), "waiting-card-heading")[0], ["focusin"]);
      page.down = false;
      await page.pass(LONG_AFTER);
      await page.pass(LONG_AFTER);
      assert.equal(page.names().length, 4);
      assert.equal(page.names()[0], "asks");
    },
  );
});

test("a hand-off notice's Copy takes no press for 700 ms after its card moved", async (t) => {
  const copied: string[] = [];
  Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText: async (text: string) => void copied.push(text) } });
  for (const [after, says] of [
    [100, []],
    [SETTLE_MS, ["claude attach first"]],
  ] as const) {
    copied.length = 0;
    await withPage(
      t,
      (page) => {
        page.permission("first", 1, 5);
        page.notices.add("first");
        page.permission("last", 2, 20);
        page.hung.add("last");
      },
      async (page) => {
        page.now += LONG_AFTER;
        await page.answer("last");
        assert.deepEqual(page.names(), ["last", "first"]);
        page.now += after;
        await page.press(page.button("first", "Copy"));
        assert.deepEqual(copied, says, `${after} ms after`);
      },
    );
  }
});

test("a conversation with no answer yet is read before those that have one", async (t) => {
  await withPage(
    t,
    (page) => {
      three(page);
      page.failing.add("three");
    },
    async (page) => {
      assert.deepEqual(page.asked, ["one", "two", "three"]);
      page.asked = [];
      page.failing.clear();
      await page.pass(5000);
      assert.deepEqual(page.asked, ["three", "one", "two"]);
    },
  );
});

for (const from of ["the Waiting screen", "Overview"]) {
  test(`${from} reads one conversation at a time, a slow one too, so a session opened meanwhile shows at once, and leaving ends the read`, async (t) => {
    await withPage(
      t,
      (page) => {
        if (from === "Overview") {
          for (const [i, id] of ["one", "two", "three"].entries()) {
            page.session(id, i + 1, { mark: "your_turn" });
          }
          page.question("asks", 4, 90);
        } else {
          three(page);
        }
        page.slots = 2;
        page.hung = new Set(["one", "two", "three"]);
      },
      async (page) => {
        if (from === "Overview") {
          await page.press(byClass(page.root, "wordmark")[0]);
        }
        await page.pass(ORDER_WAIT_MS);
        await page.pass(ORDER_WAIT_MS);
        assert.equal(page.reading, 1);
        assert.equal(page.most, 1);
        await page.press(elements(page.root).find((e) => e.hasClass("task") && e.textContent.includes("asks")));
        assert.equal(page.asked.at(-1), "asks");
        assert.ok(!page.root.textContent.includes("bunki isn't responding."), page.root.textContent);
        assert.ok(!page.root.textContent.includes("Loading..."), page.root.textContent);
        assert.equal(page.reading, 0, "the read of the screen that's gone is over");
      },
    );
  });
}

// keyed gives a session's question the answers named, each with a button but those in without.
function keyed(page: Page, id: string, without: string[] = []): void {
  page.needs.set(
    id,
    (page.needs.get(id) ?? []).map((n) => ({
      ...n,
      choices: ["Approve", "Send back"].map((label) => ({ label, label_shortened: false, meaning: "confirmed", meaning_shortened: false, ...(without.includes(label) ? { own_words: true } : { key: label }) })),
    })),
  );
}

test("permission requests come first, then questions with a button for every answer, then the rest, in each the longest wait first", async (t) => {
  await withPage(
    t,
    (page) => {
      page.stopped("dialog", 95);
      page.question("words", 90, 80);
      keyed(page, "words", ["Send back"]);
      page.question("plain", 85, 70);
      page.question("young", 80, 3);
      keyed(page, "young");
      page.question("old", 75, 50);
      keyed(page, "old");
      page.permission("quick", 70, 1);
      page.permission("slow", 65, 6);
      page.question("both", 60, 2);
      keyed(page, "both");
      page.permission("both", 60, 2);
      page.tasks = page.tasks.filter((e, i) => e.id !== "both" || i === page.tasks.length - 1);
    },
    async (page) => {
      assert.deepEqual(page.names(), ["slow", "both", "quick", "old", "young", "words", "plain", "dialog"]);
    },
  );
});

test("a question whose buttons come or go once the order is settled moves no card, and has its new place when the screen is opened again", async (t) => {
  await withPage(
    t,
    (page) => {
      page.question("goes", 30, 20);
      keyed(page, "goes");
      page.question("stays", 25, 10);
      keyed(page, "stays");
      page.question("comes", 20, 40);
      page.question("plain", 15, 30);
    },
    async (page) => {
      const before = ["goes", "stays", "comes", "plain"];
      assert.deepEqual(page.names(), before);
      await page.pass(ORDER_WAIT_MS);
      keyed(page, "goes", ["Approve", "Send back"]);
      keyed(page, "comes");
      for (let i = 0; i < 8; i++) {
        await page.pass(LONG_AFTER);
        assert.deepEqual(page.names(), before);
      }
      await page.open();
      assert.deepEqual(page.names(), ["comes", "stays", "plain", "goes"]);
    },
  );
});
