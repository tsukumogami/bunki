// A row of the session list never opens on a press that was meant for what was
// there before it. The whole page is rendered into the fake DOM (see dom.ts)
// against a fake core, and Rows below gives the list a layout, so a press is
// made at a point and lands on whatever row the page has there by then.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { TALK_POLL_MS } from "../src/agentTalk";
import type { Fetch } from "../src/api";
import { App, POLL_MS } from "../src/App";
import { COPY_FAILED } from "../src/HandOffNotice";
import { ASK_REMOVE } from "../src/MoreMenu";
import type { Card, Held, Need, TaskEntry } from "../src/types";
import type { WindowWorkspace } from "../src/windowWorkspace";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { chooseIn, dots, menuItem } from "./menu";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
Reflect.set(dom.document, "oninput", null);
// React asks for this before it passes a browser's composition events on.
Reflect.set(dom.window, "CompositionEvent", FakeEvent);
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

// VIEW is the window's height, and copied what was put on its clipboard.
const VIEW = 900;
Reflect.set(dom.window, "innerHeight", VIEW);
const copied: string[] = [];
const noClipboard = globalThis.navigator;
const clipboard = { writeText: async (text: string) => void copied.push(text) };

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

const STRIKES = ["a click", "Enter", "Space"] as const;
type Strike = (typeof STRIKES)[number];

const NEED: Need = {
  identity: "q1",
  need_kind: "ask",
  text: "Which one?",
  shortened: false,
  notify_text: "Which one?",
  choices: [],
  age_seconds: 60,
  raised_by: { name: "elsewhere", task_id: "elsewhere" },
};

class Page {
  now = 10_000;
  // tick is how far the clock goes on each time it's read.
  tick = 0;
  tasks: TaskEntry[] = [task("one", 3), task("two", 2), task("three", 1)];
  links: { id: string; parent: string }[] = [];
  failing = false;
  // unread says bunki-core can't read the list, and answers with none.
  unread = false;
  // asks says that session one asks a question of its own and one for another
  // session, and has a command to copy.
  asks = false;
  // stands says that session one waits on a question in its terminal, so its
  // conversation has the notice with a command to copy.
  stands = false;
  // permission is the request session one waits on.
  permission: Card | undefined;
  // said is what session one's conversation holds.
  said: { id: string; kind: string; text: string }[] = [];
  // refusal is what a removal is answered.
  refusal: unknown;
  // listed is when bunki-core has the list.
  listed: Promise<void> = Promise.resolve();
  // rest is how long the first list has stood there when a test begins.
  rest = 5000;
  // under lays Overview's entries under the rows, each a row lower.
  under = false;
  // roots are the workspaces niwa lists.
  roots = [WS];
  // makes says that Make a workspace has a place too.
  makes = false;
  // beside gives a branch's toggle a place of its own after the row.
  beside = false;
  // width is a row's.
  width = 304;
  // spoken lays the messages' Copy buttons where Overview's entries were, each a
  // row lower.
  spoken = false;
  // arrow is where the message box's arrow is, undefined for nowhere, and posts
  // holds the messages it sent.
  arrow: number | undefined;
  posts: string[] = [];
  // refuses says that a message sent is refused.
  refuses = false;
  // atOnce is where the waiting message's button is that sends it at once,
  // undefined for nowhere.
  atOnce: number | undefined;
  // across is from where to where it goes in the line, undefined for the whole width.
  across: readonly [number, number] | undefined;
  // head lays the three dots of a conversation's header over the first entry's
  // place.
  head = false;
  // main is where Overview's entries begin, right of the list.
  main = 400;
  // wraps is what an entry of Overview says when it needs a second line for it.
  wraps = "";
  // checked is when bunki-core has the workspaces' answer, with the setup's.
  checked: Promise<void> = Promise.resolve();

  constructor(
    private readonly t: TestContext,
    readonly root: FakeElement,
  ) {}

  readonly fetch: Fetch = async (input, init) => {
    // An answer never comes in the same task as the press that asked for it.
    await new Promise((resolve) => setTimeout(resolve, 5));
    if (init?.method === "POST" && input.endsWith("/messages")) {
      this.posts.push((JSON.parse(String(init.body)) as { text: string }).text);
      if (this.refuses) {
        return reply({ result: "refused", reason: "busy", sentence: "niwa turned this down.", detail: "" });
      }
      return reply({ result: "delivered", declined: [] });
    }
    if (init?.method === "DELETE" && input.endsWith("/held?message=h1")) {
      return reply({ text: WAITING.text });
    }
    if (init?.method === "POST" && input.endsWith("/held/h1/send")) {
      this.posts.push((JSON.parse(String(init.body)) as { mode: string }).mode);
      return reply({ result: "held", reason: "waiting", declined: [] });
    }
    if (input === "/api/tasks") {
      await this.listed;
      const problems = this.unread ? [{ subject: "niwa", error: "the list can't be read" }] : [];
      return reply({ schema: "bunki.task-list/v1", mode: "listing", problems, tasks: this.unread ? [] : this.tasks });
    }
    if (input.endsWith("/remove") && this.refusal !== undefined) {
      return reply(this.refusal);
    }
    if (input === "/api/workspaces") {
      await this.checked;
      const setup = this.failing ? [{ id: "claude-sign-in", state: "unknown", sentence: "Claude Code may not be signed in.", fix: [] }] : [];
      return reply({ schema: "bunki.workspaces/v1", state: "ready", workspaces: this.roots.map((root) => ({ name: "ws", root, skills: true })), setup });
    }
    if (input.startsWith("/api/lineage?root=")) {
      return reply({ schema: "bunki.lineage/v1", workspace_root: WS, status: "ok", links: this.links });
    }
    const m = /^\/api\/tasks\/([^/]+)\/conversation/.exec(input);
    if (m?.[1] !== undefined) {
      return reply({ schema: "bunki.conversation/v1", task: { id: m[1], name: m[1] }, status: "ok", items: m[1] === "one" ? this.said : [], ...((this.asks || this.stands) && m[1] === "one" ? { notice: { kind: "question", attach: "claude attach one" } } : {}), ...(this.permission !== undefined && m[1] === "one" ? { card: this.permission } : {}) });
    }
    return new Response("{}", { status: 404 });
  };

  find(want: (e: FakeElement) => boolean): FakeElement[] {
    return elements(this.root).filter(want);
  }

  rows(): FakeElement[] {
    return this.find((e) => e.localName === "button" && e.hasClass("task"));
  }

  copies(): FakeElement[] {
    return this.find((e) => e.hasClass("message-copy"));
  }

  column(): FakeElement | undefined {
    return this.find((e) => e.hasClass("conversation-column"))[0];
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

  // rect is where a row is, or a branch's toggle over its end, or an entry of
  // Overview's, or what lies where an entry comes: a workspace to choose, or a
  // button on the one card of the Waiting screen. Nothing else has a place.
  rect(el: FakeElement): { top: number; bottom: number; left: number; right: number } {
    if (this.arrow !== undefined && el.hasClass("message-send")) {
      return { top: this.arrow, bottom: this.arrow + ROW, left: this.main, right: 800 };
    }
    if (this.atOnce !== undefined && el.getAttribute("data-settles")?.startsWith("held:")) {
      const [left, right] = this.across ?? [this.main, 800];
      return { top: this.atOnce, bottom: this.atOnce + ROW, left, right };
    }
    if (this.atOnce !== undefined && el.getAttribute("data-settles")?.startsWith("withdraw:")) {
      const top = this.atOnce - (this.column()?.scrollTop ?? 0);
      return { top, bottom: top + ROW, left: 800, right: 900 };
    }
    if (this.spoken && el.hasClass("message-copy")) {
      const top = TOP + (this.copies() as unknown[]).indexOf(el) * ROW - (this.column()?.scrollTop ?? 0);
      return { top, bottom: top + ROW, left: this.main, right: 800 };
    }
    if (this.makes && el.hasClass("chooser-make")) {
      // Below the workspaces, so where the first one comes while there are none.
      const top = TOP + this.find((e) => e.hasClass("chooser-choice")).length * ROW;
      return { top, bottom: top + ROW, left: 400, right: 800 };
    }
    // Each kind on the card has a place of its own, so none moves as others come.
    // The hand-off notice's Copy has the place of its kind whether it's guarded or not.
    const kinds = ["card:", "need:", "copy:", "open:"];
    const onCard = (el.parentNode as FakeElement | null)?.hasClass("attach") ? kinds.indexOf("copy:") : kinds.findIndex((kind) => el.getAttribute("data-settles")?.startsWith(kind) === true);
    const kind = el.hasClass("chooser-choice") ? "chooser-choice" : "overview-entry";
    const entry = onCard >= 0 ? onCard : (this.find((e) => e.hasClass(kind)) as unknown[]).indexOf(el);
    if (entry >= 0) {
      // What a card's session is under is a line between the name and the rest.
      const card = this.find((e) => e.hasClass("waiting-card") && elements(e).some((x) => (x as unknown) === el))[0];
      const line = onCard > 0 && card !== undefined && elements(card).some((e) => e.hasClass("waiting-under"));
      const second = (e: FakeElement) => this.wraps !== "" && elements(e).some((x) => x.hasClass("overview-line") && x.textContent === this.wraps);
      const above = onCard >= 0 ? 0 : this.find((e) => e.hasClass(kind)).slice(0, entry).filter(second).length;
      const top = TOP + (entry + above + (this.under || line ? 1 : 0)) * ROW;
      return { top, bottom: top + (second(el) ? 2 : 1) * ROW, left: this.under ? 0 : this.main, right: 800 };
    }
    if (this.head && (dots(this.root) as unknown) === el) {
      return { top: TOP, bottom: TOP + ROW, left: 700, right: 736 };
    }
    const rows = this.rows();
    const toggle = el.hasClass("tree-toggle");
    const at = rows.findIndex((r) => (toggle ? r.parentNode === el.parentNode : (r as unknown) === el));
    if (at < 0) {
      return { top: 0, bottom: 0, left: 0, right: 0 };
    }
    const band = this.find((e) => e.hasClass("setup-band")).length > 0 ? BAND : 0;
    const top = TOP + band + at * ROW - this.list().scrollTop;
    // A toggle lies over its row's last 24 pixels, and the row keeps its width,
    // but while beside is set the row ends where its toggle begins.
    const branch = (rows[at]?.parentNode as FakeElement).childNodes.length > 1;
    return { top, bottom: top + ROW, left: toggle ? 280 : 0, right: toggle ? 304 : this.beside && branch ? 280 : this.width };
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

  entry(id: string): FakeElement {
    const found = this.find((e) => e.getAttribute("data-settles") === `overview:${id}`)[0];
    assert.ok(found, `Overview shows ${id}`);
    return found;
  }

  // press clicks in the middle of a button, or strikes a key on it.
  async press(el: FakeElement, how: Strike): Promise<void> {
    if (how !== "a click") {
      return this.strike(el, how === "Enter" ? "Enter" : " ");
    }
    const { top, left, right } = this.rect(el);
    await this.send(el, ["pointerdown", "pointerup", "click"], { clientX: (left + right) / 2, clientY: top + ROW / 2 });
  }

  // pressRunning clicks while the clock runs, so that what the click takes away
  // is gone for a moment by the page's next look, as in a browser.
  async pressRunning(el: FakeElement): Promise<void> {
    this.tick = 0.001;
    await this.press(el, "a click");
    this.tick = 0;
  }

  async strike(el: FakeElement, key: "Enter" | " "): Promise<void> {
    await this.send(el, key === "Enter" ? ["keydown", "click", "keyup"] : ["keydown", "keyup", "click"], { key });
  }

  // sendsNow is the waiting message's button that sends it at once.
  sendsNow(): FakeElement {
    const found = this.find((e) => e.getAttribute("data-settles")?.startsWith("held:") === true)[0];
    assert.ok(found, "a message waits");
    return found;
  }

  sender(): FakeElement {
    const found = this.find((e) => e.hasClass("message-send"))[0];
    assert.ok(found, "the box has its arrow");
    return found;
  }

  field(): FakeElement {
    const found = this.find((e) => e.localName === "textarea")[0];
    assert.ok(found, "the box has its field");
    return found;
  }

  text(): unknown {
    return Reflect.get(this.field(), "value") ?? "";
  }

  async type(text: string): Promise<void> {
    Reflect.set(this.field(), "value", text);
    await this.send(this.field(), ["input"]);
  }

  // pressArrow presses the arrow, and sends the form if the press got through,
  // as a browser does. It says whether the pointer's press was held back.
  async pressArrow(how: Strike): Promise<{ down: boolean }> {
    const el = this.sender();
    const { top, left, right } = this.rect(el);
    const where = { timeStamp: this.now, clientX: (left + right) / 2, clientY: top + ROW / 2 };
    const types = { "a click": ["pointerdown", "mousedown", "pointerup", "mouseup", "click"], Enter: ["keydown", "click", "keyup"], Space: ["keydown", "keyup", "click"] }[how];
    const events = types.map((type) => new FakeEvent(type, how === "a click" ? where : { timeStamp: this.now, key: how === "Enter" ? "Enter" : " " }));
    await act(async () => {
      for (const event of events) {
        el.dispatchEvent(event);
        if (event.type === "click" && !event.defaultPrevented) {
          this.find((e) => e.hasClass("message-box"))[0]?.dispatchEvent(new FakeEvent("submit"));
        }
      }
    });
    await settle();
    return { down: events.some((e) => e.type === "mousedown" && e.defaultPrevented) };
  }

  // pressArrowFrom presses the arrow from the field, where a letter may be under way:
  // the press ends the letter with ends and takes the focus. between is what the
  // person sees before they let go.
  async pressArrowFrom(ends: string[], between: () => void): Promise<void> {
    const el = this.sender();
    const { top, left, right } = this.rect(el);
    const where = { timeStamp: this.now, clientX: (left + right) / 2, clientY: top + ROW / 2 };
    await this.send(el, ["pointerdown", "mousedown"], where);
    await this.send(this.field(), [...ends, "focusout"]);
    between();
    this.now += 80;
    const click = new FakeEvent("click", { ...where, timeStamp: this.now });
    await act(async () => {
      for (const type of ["pointerup", "mouseup"]) {
        el.dispatchEvent(new FakeEvent(type, { ...where, timeStamp: this.now }));
      }
      el.dispatchEvent(click);
      if (!click.defaultPrevented) {
        this.find((e) => e.hasClass("message-box"))[0]?.dispatchEvent(new FakeEvent("submit"));
      }
    });
    await settle();
  }

  // refresh is the page's own read on its timer.
  // before runs as that read is due.
  async refresh(before: () => Promise<void> = async () => {}): Promise<void> {
    this.now += POLL_MS;
    await before();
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

async function withPage(t: TestContext, body: (page: Page) => Promise<void>, before: (page: Page) => void = () => {}, workspace?: WindowWorkspace): Promise<void> {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const page = new Page(t, container);
  before(page);
  const proto = FakeElement.prototype as unknown as { getBoundingClientRect?: (this: FakeElement) => unknown };
  proto.getBoundingClientRect = function () {
    return page.rect(this);
  };
  t.mock.timers.enable({ apis: ["setInterval"] });
  t.mock.method(performance, "now", () => (page.now += page.tick));
  const root = createRoot(container as unknown as Element);
  try {
    await act(async () => {
      root.render(<App fetchFn={withNeeds(page.fetch, (id) => (page.asks && id === "one" ? [NEED] : undefined))} bridge={bridge} workspace={workspace} />);
    });
    await settle();
    assert.equal(page.rows().length, workspace === undefined ? page.tasks.length : 0, "every session has a row, once there's a workspace");
    page.now += page.rest;
    await body(page);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
    delete proto.getBoundingClientRect;
    Object.defineProperty(globalThis, "navigator", { configurable: true, value: noClipboard });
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

const FIRST: Record<string, { target: (page: Page) => FakeElement; done: (page: Page) => boolean }> = {
  "a row": { target: (page) => page.row("three"), done: (page) => page.opened() === "three" },
  "an entry of Overview": { target: (page) => page.entry("three"), done: (page) => page.opened() === "three" },
};

for (const [what, { target, done }] of Object.entries(FIRST)) {
  for (const how of STRIKES) {
    test(`${what} takes ${how} as soon as the first list shows, and as soon as one that couldn't be read is back`, async (t) => {
      const atOnce = (page: Page) => {
        page.rest = 0;
      };
      await withPage(
        t,
        async (page) => {
          await page.press(target(page), how);
          assert.ok(done(page), "the first list");
        },
        atOnce,
      );
      await withPage(
        t,
        async (page) => {
          page.unread = true;
          await page.refresh();
          assert.equal(page.rows().length, 0, "no list");
          page.unread = false;
          await page.refresh();
          await page.press(target(page), how);
          assert.ok(done(page), "a list that's back");
        },
        atOnce,
      );
    });
  }
}

const ON_A_CARD: Record<string, { key: string; done: (page: Page) => boolean }> = {
  "the name": { key: "card:one", done: (page) => page.opened() === "one" },
  "Open the session": { key: "open:one", done: (page) => page.opened() === "one" },
  "who asks": { key: "need:q1:one", done: (page) => page.opened() === "one" },
  // The tests' page has no clipboard, and the notice says so.
  Copy: { key: "copy:one", done: (page) => page.find((e) => e.hasClass("hand-off")).some((e) => e.textContent.includes(COPY_FAILED)) },
};

for (const [what, { key, done }] of Object.entries(ON_A_CARD)) {
  test(`on a Waiting screen's card, ${what} waits ${SETTLED} ms though nothing stood there`, async (t) => {
    for (const how of STRIKES) {
      await withPage(t, async (page) => {
        await page.send(page.find((e) => e.hasClass("rail-waiting"))[0] as FakeElement, ["click"]);
        const others = page.tasks.slice(1);
        page.tasks = others;
        await page.refresh();
        page.now += 5000;
        // Its questions are read as soon as it's in the list.
        page.asks = true;
        page.tasks = [{ ...task("one", 3), mark: "waiting", wait: { kind: "question", card: false } }, ...others];
        await page.refresh();
        const there = () => page.find((e) => e.getAttribute("data-settles") === key)[0];
        const button = () => {
          const found = there();
          assert.ok(found, `the card has ${what}`);
          return found;
        };
        page.now += SETTLED - 1;
        await page.press(button(), how);
        assert.ok(!done(page), `${how}, too soon`);
        page.now += 1;
        await page.press(button(), how);
        assert.ok(done(page), how);
      });
    }
  });
}

test(`a second card of the same name adds a line to the first, whose button takes no press for ${SETTLED} ms after it moved`, async (t) => {
  const waits = (id: string, minute: number): TaskEntry => ({ ...task(id, minute), name: "fix", mark: "waiting", wait: { kind: "question", card: false } });
  for (const how of STRIKES) {
    await withPage(
      t,
      async (page) => {
        await page.send(page.find((e) => e.hasClass("rail-waiting"))[0] as FakeElement, ["click"]);
        page.now += 5000;
        const button = () => page.find((e) => e.getAttribute("data-settles") === "open:one")[0] as FakeElement;
        const lines = () => page.find((e) => e.hasClass("waiting-under")).map((e) => e.textContent);
        const before = page.rect(button()).top;
        assert.deepEqual(lines(), []);
        page.tasks = [...page.tasks, waits("second", 4)];
        await page.refresh();
        assert.deepEqual(lines(), ["under two"]);
        assert.equal(page.rect(button()).top, before + ROW, "the line moved the button");
        page.now += SETTLED - 1;
        await page.press(button(), how);
        assert.equal(page.opened(), undefined, `${how}, too soon`);
        page.now += 1;
        await page.press(button(), how);
        assert.equal(page.opened(), "one", how);
      },
      (page) => {
        page.tasks = [waits("one", 3), task("two", 2)];
        page.links = [{ id: "one", parent: "two" }];
      },
    );
  }
});

test(`an entry whose sentence grows by a line takes no press for ${SETTLED} ms where the one below was, nor does that one, and its own first line takes one at once`, async (t) => {
  const waits = (kind: "permission" | "question") => [{ ...task("one", 3), mark: "waiting" as const, wait: { kind, card: false } }, { ...task("two", 2), mark: "waiting" as const, wait: { kind: "permission" as const, card: false } }];
  // Where the pointer is, and whether a press there opens nothing at first.
  for (const [y, id, held] of [
    [TOP + ROW / 2, "one", false],
    [TOP + ROW + ROW / 2, "one", true],
    [TOP + 2 * ROW + ROW / 2, "two", true],
  ] as const) {
    await withPage(
      t,
      async (page) => {
        const press = () => page.send(page.entry(id), ["pointerdown", "pointerup", "click"], { clientX: 500, clientY: y });
        assert.deepEqual([page.rect(page.entry("one")).bottom, page.rect(page.entry("two")).top], [TOP + ROW, TOP + ROW]);
        page.tasks = waits("question");
        await page.refresh();
        assert.deepEqual([page.rect(page.entry("one")).bottom, page.rect(page.entry("two")).top], [TOP + 2 * ROW, TOP + 2 * ROW], "it grew over the other's place");
        if (held) {
          page.now += SETTLED - 1;
          await press();
          assert.equal(page.opened(), undefined, `at ${y}, too soon`);
          page.now += 1;
        }
        await press();
        assert.equal(page.opened(), id, `at ${y}`);
      },
      (page) => {
        page.tasks = waits("permission");
        page.wraps = "Asks you a question.";
      },
    );
  }
});

test("a row that was gone for a moment takes a press at once in the place it had", async (t) => {
  await withPage(t, async (page) => {
    const listed = page.tasks;
    page.tasks = listed.slice(0, 2);
    await page.refresh();
    page.tasks = listed;
    page.now += 100 - POLL_MS;
    await page.refresh();
    await page.press(page.row("three"), "a click");
    assert.equal(page.opened(), "three");
  });
});

for (const how of STRIKES) {
  test(`a branch's toggle that comes with its row takes ${how} at once`, async (t) => {
    await withPage(
      t,
      async (page) => {
        page.tasks = [...page.tasks, task("older", 0), task("child", 0)];
        await page.refresh();
        assert.equal(page.rows().length, 5);
        await page.press(page.find((e) => e.hasClass("tree-toggle"))[0] as FakeElement, how);
        assert.equal(page.rows().length, 4, "the branch is folded");
      },
      (page) => {
        page.links = [{ id: "child", parent: "older" }];
      },
    );
  });
}

test(`a new row waits ${SETTLED} ms where another row was, and takes a press at once where none was`, async (t) => {
  await withPage(t, async (page) => {
    page.tasks = [task("new", 9), ...page.tasks, task("older", 0)];
    await page.refresh();
    const arrived = page.now;
    for (const later of [0, SETTLED - 1]) {
      page.now = arrived + later;
      for (const how of STRIKES) {
        await page.press(page.row("new"), how);
        // Checked each time: a second press would close what the first opened.
        assert.equal(page.opened(), undefined, `${how}, ${later} ms after`);
      }
    }
    page.now = arrived + SETTLED;
    await page.press(page.row("new"), "a click");
    assert.equal(page.opened(), "new");
  });
  await withPage(t, async (page) => {
    page.tasks = [task("new", 9), ...page.tasks, task("older", 0)];
    await page.refresh();
    await page.press(page.row("older"), "a click");
    assert.equal(page.opened(), "older", "at once");
  });
});

test(`a new row waits where another row was until less than ${SETTLED} ms ago, and no longer`, async (t) => {
  for (const [since, opens] of [
    [SETTLED - 1, false],
    [SETTLED, true],
  ] as const) {
    await withPage(t, async (page) => {
      page.tasks = page.tasks.slice(0, 2);
      await page.refresh();
      page.now += since - POLL_MS;
      page.tasks = [...page.tasks, task("older", 0)];
      await page.refresh();
      await page.press(page.row("older"), "a click");
      assert.equal(page.opened() === "older", opens, `${since} ms after`);
    });
  }
});

for (const [when, late] of [
  ["read while the person chose", false],
  ["that comes after the choice", true],
] as const) {
  test(`the second click of a double-click on a workspace opens no session of a list ${when}`, async (t) => {
    for (const [on, after, opened] of [
      ["one", 0, undefined],
      ["one", SETTLED - 1, undefined],
      ["one", SETTLED, "one"],
      // No workspace stood where the second entry is.
      ["two", 0, "two"],
    ] as const) {
      let list = () => {};
      await withPage(
        t,
        async (page) => {
          const choices = () => page.find((e) => e.hasClass("chooser-choice"));
          await page.press(choices()[0] as FakeElement, "a click");
          assert.equal(choices().length, 0, "the workspace is chosen");
          if (late) {
            page.now += 200;
            list();
            await settle();
          }
          assert.equal(page.rows().length, 3, "its list shows");
          page.now += after;
          await page.press(page.entry(on), "a click");
          assert.equal(page.opened(), opened, `on ${on}, ${after} ms after the list`);
        },
        (page) => {
          if (late) {
            page.listed = new Promise((resolve) => (list = resolve));
          }
        },
        { root: null, choose: () => {}, open: () => {} },
      );
    }
  });
}

for (const held of [true, false]) {
  for (const how of STRIKES) {
    test(`a workspace's line takes ${how} as soon as ${held ? "the first list of workspaces is read" : "the window opens with its list"}`, async (t) => {
      for (const line of [0, 1]) {
        let chosen = "";
        await withPage(
          t,
          async (page) => {
            const choices = () => page.find((e) => e.hasClass("chooser-choice"));
            if (held) {
              assert.equal(choices().length, 0, "the workspaces are still being read");
              answer();
              await settle();
            }
            assert.equal(choices().length, 2, "the list shows");
            await page.press(choices()[line] as FakeElement, how);
            assert.equal(chosen, page.roots[line], `the press on line ${line + 1} was dropped`);
          },
          (page) => {
            page.roots = [WS, "/work/other"];
            page.makes = true;
            page.rest = 0;
            if (held) {
              page.checked = new Promise((resolve) => (answer = resolve));
            }
          },
          { root: null, choose: (root) => void (chosen = root), open: () => {} },
        );
      }
    });
  }
}

test("a branch's toggle that comes where its row reached folds nothing until it has settled", async (t) => {
  await withPage(t, async (page) => {
    page.links = [{ id: "two", parent: "one" }];
    await page.refresh();
    const press = async () => {
      const toggle = page.find((e) => e.hasClass("tree-toggle"))[0] as FakeElement;
      await page.send(toggle, ["pointerdown", "pointerup", "click"], { clientX: 300, clientY: TOP + 5 });
      return page.rows().length;
    };
    assert.equal(await press(), 3, "at once");
    page.now += SETTLED + 1;
    assert.equal(await press(), 2, "later");
  });
});

for (const beside of [false, true]) {
  const pressRow = (page: Page, x: number) => page.send(page.row("one"), ["pointerdown", "pointerup", "click"], { clientX: x, clientY: TOP + 5 });
  // went runs body just after session one's toggle went with the last session
  // under it.
  const went = (t: TestContext, body: (page: Page) => Promise<void>) =>
    withPage(
      t,
      async (page) => {
        assert.equal(page.find((e) => e.hasClass("tree-toggle")).length, 1);
        page.tasks = page.tasks.filter((one) => one.id !== "two");
        await page.refresh();
        assert.equal(page.find((e) => e.hasClass("tree-toggle")).length, 0, "the toggle went");
        assert.equal(page.rect(page.row("one")).top, TOP, "its row stays where it was");
        await body(page);
      },
      (page) => {
        page.links = [{ id: "two", parent: "one" }];
        page.beside = beside;
      },
    );

  test(`where a toggle ${beside ? "beside" : "over"} its row went with the last session under it, the row takes no press for ${SETTLED} ms`, async (t) => {
    await went(t, async (page) => {
      const at = page.now;
      for (const [later, opened] of [
        [0, undefined],
        [SETTLED - 1, undefined],
        [SETTLED, "one"],
      ] as const) {
        page.now = at + later;
        await pressRow(page, 281);
        assert.equal(page.opened(), opened, `${later} ms after`);
      }
    });
  });

  test(`a row whose toggle ${beside ? "beside" : "over"} it went takes a press at once anywhere else, and by a key or a screen reader`, async (t) => {
    const ways: Record<string, (page: Page) => Promise<void>> = {
      "a click on its name": (page) => pressRow(page, 50),
      "a click just before where the toggle was": (page) => pressRow(page, 279),
      Enter: (page) => page.press(page.row("one"), "Enter"),
      Space: (page) => page.press(page.row("one"), "Space"),
      "a screen reader's click": (page) => page.send(page.row("one"), ["click"], { clientX: 290, clientY: TOP + 5, detail: 0 }),
    };
    for (const [way, press] of Object.entries(ways)) {
      await went(t, async (page) => {
        await press(page);
        assert.equal(page.opened(), "one", way);
      });
    }
  });
}

// WIDER is how far the rows reach once the list is wider, over a part of where
// Overview's entries began.
const WIDER = 420;

// widen lays the page out with the wider list, which the next look sees.
function widen(page: Page): void {
  page.width = WIDER;
  page.main = WIDER + 20;
}

const listEdge = (page: Page) => page.find((e) => e.getAttribute("role") === "separator")[0] as FakeElement;

test("a list that gets wider by itself over the entries' place waits there alone", async (t) => {
  for (const [x, opened] of [
    [410, undefined],
    [390, "one"],
  ] as const) {
    await withPage(t, async (page) => {
      widen(page);
      await act(async () => void resizes.dispatchEvent(new Event("resize")));
      await page.send(page.row("one"), ["pointerdown", "pointerup", "click"], { clientX: x, clientY: TOP + 5 });
      assert.equal(page.opened(), opened, `at ${x}`);
    });
  }
});

const WIDENS: Record<string, (page: Page) => Promise<void>> = {
  "a drag of the list's edge, seen as it goes": async (page) => {
    const edge = listEdge(page);
    Reflect.set(edge, "setPointerCapture", () => {});
    await page.send(edge, ["pointerdown"], { clientX: 304, buttons: 1 });
    widen(page);
    await page.send(edge, ["pointermove"], { clientX: 390, buttons: 1 });
    await page.send(edge, ["pointerup"], { clientX: 390 });
  },
  "a drag of the list's edge, seen as it ends": async (page) => {
    const edge = listEdge(page);
    Reflect.set(edge, "setPointerCapture", () => {});
    await page.send(edge, ["pointerdown"], { clientX: 304, buttons: 1 });
    await page.send(edge, ["pointermove"], { clientX: 380, buttons: 1 });
    widen(page);
    await page.send(edge, ["pointerup"], { clientX: 390 });
  },
  "an arrow key on the list's edge": async (page) => {
    widen(page);
    await page.send(listEdge(page), ["keydown", "keyup"], { key: "ArrowRight" });
  },
};
for (const [what, wider] of Object.entries(WIDENS)) {
  test(`${what}, holds up neither a row nor an entry`, async (t) => {
    await withPage(t, async (page) => {
      await wider(page);
      assert.equal(page.rect(page.row("one")).right, WIDER);
      await page.send(page.row("one"), ["pointerdown", "pointerup", "click"], { clientX: 410, clientY: TOP + 5 });
      assert.equal(page.opened(), "one", "a row, where an entry was");
    });
    await withPage(t, async (page) => {
      await wider(page);
      await page.press(page.entry("two"), "a click");
      assert.equal(page.opened(), "two", "an entry");
    });
  });
}

test("a row that a new session pushes down while the list's edge is dragged waits", async (t) => {
  await withPage(t, async (page) => {
    const edge = listEdge(page);
    Reflect.set(edge, "setPointerCapture", () => {});
    await page.send(edge, ["pointerdown"], { clientX: 304, buttons: 1 });
    page.tasks = [task("new", 9), ...page.tasks];
    await page.refresh();
    assert.equal(page.rect(page.row("one")).top, TOP + ROW, "it moved down");
    await page.send(edge, ["pointerup"], { clientX: 304 });
    await page.press(page.row("one"), "a click");
    assert.equal(page.opened(), undefined);
    page.now += SETTLED;
    await page.press(page.row("one"), "a click");
    assert.equal(page.opened(), "one");
  });
});

test("the second click of a double-click on an entry opens no row that lay under it", async (t) => {
  await withPage(
    t,
    async (page) => {
      const at = { clientX: 50, clientY: MIDDLE };
      page.tick = 0.01; // Only the look that finds the entry gone may count.
      assert.equal(page.rect(page.entry("one")).top, page.rect(page.row("two")).top, "the entry lies over the row");
      await page.send(page.entry("one"), ["pointerdown", "pointerup", "click"], at);
      assert.equal(page.opened(), "one");
      page.now += 200;
      await page.send(page.row("two"), ["pointerdown", "pointerup", "click"], at);
      assert.equal(page.opened(), "one", "the second click");
      page.now += SETTLED;
      await page.send(page.row("two"), ["pointerdown", "pointerup", "click"], at);
      assert.equal(page.opened(), "two");
    },
    (page) => {
      page.under = true;
    },
  );
});

// asked is what of the header's removal shows.
function asked(page: Page): string {
  return page.find((e) => ["menu", "alertdialog"].includes(e.getAttribute("role") ?? "")).map((e) => e.getAttribute("role")).join();
}

function overTheDots(page: Page): void {
  page.head = true;
}

test("the second click of a double-click on an entry opens neither the header's menu nor its question, and a click of its own does", async (t) => {
  await withPage(
    t,
    async (page) => {
      const at = { clientX: 718, clientY: TOP + ROW / 2 };
      const click = ["pointerdown", "pointerup", "click"];
      const button = (): FakeElement => {
        const found = dots(page.root);
        assert.ok(found, "the header has its three dots");
        return found;
      };
      await page.send(page.entry("one"), click, at);
      assert.equal(page.opened(), "one");
      page.now += 180;
      await page.send(button(), click, at);
      assert.equal(asked(page), "", "the second click");
      page.now += SETTLED;
      await page.send(button(), click, at);
      assert.equal(asked(page), "menu", "a click of its own");
      const item = menuItem(page.root, ASK_REMOVE);
      assert.ok(item);
      await page.send(item, click, { clientX: 650, clientY: TOP + 3 * ROW });
      assert.equal(asked(page), "alertdialog", "and the item's question");
    },
    overTheDots,
  );
});

test(`the button for all of a long reason takes no press for ${SETTLED} ms after it comes, nor after it moves`, async (t) => {
  let top = 0;
  const all = Object.getOwnPropertyDescriptor(FakeElement.prototype, "scrollHeight") as PropertyDescriptor;
  Object.defineProperty(FakeElement.prototype, "scrollHeight", {
    configurable: true,
    get(this: FakeElement) {
      return this.hasClass("cut-text") ? 1020 : 0;
    },
  });
  try {
    await withPage(
      t,
      async (page) => {
        const button = () => page.find((e) => e.localName === "button" && (e.parentNode as FakeElement).hasClass("cut-more"))[0] as FakeElement;
        const click = (el: FakeElement) => page.send(el, ["pointerdown", "pointerup", "click"], { clientX: 710, clientY: 400 });
        const whole = () => page.find((e) => e.hasClass("whole-text")).length;
        await page.send(page.entry("one"), ["click"]);
        page.now += SETTLED;
        await chooseIn(page.root, ASK_REMOVE, click);
        page.now += SETTLED;
        await click(page.find((e) => e.hasClass("remove-danger"))[0] as FakeElement);
        assert.ok(button() !== undefined, "the reason is cut");
        page.now += SETTLED - 1;
        await click(button());
        assert.equal(whole(), 0, "just after it came");
        page.now += SETTLED;
        top = 40;
        await page.refresh();
        await click(button());
        assert.equal(whole(), 0, "just after it moved");
        page.now += SETTLED;
        await click(button());
        assert.equal(whole(), 1);
        page.now += SETTLED - 1;
        await click(button());
        assert.equal(whole(), 1, "just after it moved up to where the lines were");
        page.now += SETTLED;
        await click(button());
        assert.equal(whole(), 0, "and it's back under the lines");
      },
      (page) => {
        page.refusal = { result: "refused", reason: "unpushed-work", sentence: "The session wasn't removed.", detail: "a long reason", declined: [] };
        const places = page.rect.bind(page);
        page.rect = (el) => {
          if (el.localName !== "button" || !(el.parentNode instanceof FakeElement) || !el.parentNode.hasClass("cut-more")) {
            return places(el);
          }
          const at = 400 + top - (page.find((e) => e.hasClass("cut-text")).length === 0 ? 60 : 0);
          return { top: at, bottom: at + 30, left: 700, right: 760 };
        };
      },
    );
  } finally {
    Object.defineProperty(FakeElement.prototype, "scrollHeight", all);
  }
});

for (const key of ["Enter", " "] as const) {
  test(`${key === " " ? "Space" : key} opens a session and then the header's menu with no wait`, async (t) => {
    await withPage(
      t,
      async (page) => {
        await page.strike(page.entry("one"), key);
        assert.equal(page.opened(), "one");
        const button = dots(page.root);
        assert.ok(button);
        await page.strike(button, key);
        assert.equal(asked(page), "menu");
      },
      overTheDots,
    );
  });
}

test("an arrow key opens the header's menu while the three dots still take no click, and leaves nothing for the next one", async (t) => {
  await withPage(
    t,
    async (page) => {
      const at = { clientX: 718, clientY: TOP + ROW / 2 };
      const click = ["pointerdown", "pointerup", "click"];
      await page.send(page.entry("one"), click, at);
      page.now += 180;
      const button = dots(page.root);
      assert.ok(button);
      // The click the key makes comes now, as in a browser, not long after.
      button.click = () => void button.dispatchEvent(new FakeEvent("click", { timeStamp: page.now, detail: 0 }));
      await page.send(button, ["keydown", "keyup"], { key: "ArrowDown" });
      assert.equal(asked(page), "menu", "the key");
      page.now += SETTLED;
      await page.send(button, click, at);
      assert.equal(asked(page), "", "the next click closes it");
    },
    overTheDots,
  );
});

test("the keys that open and fold the list hold up no entry they move, and the same move by itself does", async (t) => {
  for (const key of ["b", "k", undefined]) {
    await withPage(t, async (page) => {
      const field = page.find((e) => e.localName === "input" && e.getAttribute("type") === "search")[0] ?? page.find((e) => e.localName === "input")[0];
      Reflect.set(field as FakeElement, "select", () => {});
      await page.send(page.root, ["keydown", "keyup"], { key: "b", ctrlKey: true });
      assert.ok(page.find((e) => e.hasClass("icon-bar")).length === 1, "the list is folded");
      page.now += 5000;
      page.main = 500;
      if (key === undefined) {
        await act(async () => void resizes.dispatchEvent(new Event("resize")));
      } else {
        await page.send(page.root, ["keydown", "keyup"], { key, ctrlKey: true });
        assert.equal(page.find((e) => e.hasClass("icon-bar")).length, 0, "and open again");
      }
      await page.press(page.entry("one"), "a click");
      assert.equal(page.opened(), key === undefined ? undefined : "one", key ?? "by itself");
    });
  }
});

for (const opened of [false, true]) {
  test(`rows that late links between sessions move wait ${SETTLED} ms${opened ? ", also when the person has just opened the list" : ""}`, async (t) => {
    await withPage(t, async (page) => {
      if (opened) {
        await page.send(page.root, ["keydown", "keyup"], { key: "b", ctrlKey: true });
        await page.send(page.root, ["keydown", "keyup"], { key: "b", ctrlKey: true });
      }
      // Session three goes under session one, and two moves down a row.
      page.links = [{ id: "three", parent: "one" }];
      await page.refresh();
      const moved = page.now;
      assert.equal(page.at(MIDDLE).getAttribute("data-settles"), "row:three");
      for (const later of [0, SETTLED - 1]) {
        page.now = moved + later;
        await page.clickAt(MIDDLE);
        await page.clickAt(MIDDLE + ROW);
        assert.equal(page.opened(), undefined, `${later} ms after`);
      }
      page.now = moved + SETTLED;
      await page.clickAt(MIDDLE);
      assert.equal(page.opened(), "three");
    });
  });
}

test(`a row that gets wider over a button's place some time after it went waits ${SETTLED} ms from when that one went`, async (t) => {
  await withPage(
    t,
    async (page) => {
      page.width = 280;
      page.tasks = page.tasks.filter((one) => one.id !== "two");
      await page.refresh();
      assert.equal(page.rect(page.row("one")).right, 280, "the row ends where its toggle began");
      const went = page.now;
      page.now = went + 400;
      page.width = 304;
      await act(async () => void resizes.dispatchEvent(new Event("resize")));
      for (const [later, opened] of [
        [SETTLED - 1, undefined],
        [SETTLED, "one"],
      ] as const) {
        page.now = went + later;
        await page.send(page.row("one"), ["pointerdown", "pointerup", "click"], { clientX: 290, clientY: TOP + 5 });
        assert.equal(page.opened(), opened, `${later} ms after`);
      }
    },
    (page) => {
      page.links = [{ id: "two", parent: "one" }];
      page.beside = true;
    },
  );
});

for (const how of STRIKES) {
  test(`a row that only gets wider or narrower, where no other button stood, takes ${how} at once`, async (t) => {
    for (const width of [340, 280]) {
      await withPage(t, async (page) => {
        page.width = width;
        await act(async () => void resizes.dispatchEvent(new Event("resize")));
        await page.press(page.row("one"), how);
        assert.equal(page.opened(), "one", `${width} wide`);
      });
    }
  });
}

for (const covered of [true, false]) {
  test(`a row that comes over an entry ${covered ? "nobody could press takes a press at once" : "that could be pressed waits"}`, async (t) => {
    await withPage(
      t,
      async (page) => {
        const main = page.find((e) => e.hasClass("main"))[0] as FakeElement;
        if (covered) {
          main.setAttribute("inert", "");
        }
        // This look sees that it's covered.
        await page.refresh();
        page.tasks = [...page.tasks, task("older", 0)];
        await page.refresh();
        const row = page.row("older");
        assert.equal(page.rect(page.entry("three")).top, page.rect(row).top, "an entry stands there, and stays");
        await page.clickAt(page.rect(row).top + ROW / 2);
        assert.equal(page.opened(), covered ? "older" : undefined);
      },
      (page) => {
        page.under = true;
      },
    );
  });
}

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

test("Overview that Esc brings takes a press at once, and an entry that moved by itself doesn't", async (t) => {
  const replied = (page: Page) => {
    page.tasks = [{ ...task("one", 3), mark: "your_turn" }, task("two", 2)];
  };
  const entry = (page: Page) => page.find((e) => e.getAttribute("data-settles") === "overview:one")[0] as FakeElement;
  const pressEntry = async (page: Page) => {
    const { top } = page.rect(entry(page));
    await page.send(entry(page), ["pointerdown", "pointerup", "click"], { clientX: 500, clientY: top + 5 });
  };
  await withPage(
    t,
    async (page) => {
      await page.clickAt(TOP + ROW + 5);
      assert.equal(page.opened(), "two");
      page.now += 5000;
      await page.send(page.root, ["keydown", "keyup"], { key: "Escape" });
      assert.equal(page.opened(), undefined, "Esc went to Overview");
      await pressEntry(page);
      assert.equal(page.opened(), "one");
    },
    replied,
  );
  await withPage(t, async (page) => {
    replied(page);
    await page.refresh();
    await pressEntry(page);
    assert.equal(page.opened(), undefined, "a session that just replied");
    page.now += SETTLED + 1;
    await pressEntry(page);
    assert.equal(page.opened(), "one");
  });
});

test("a row that moved by itself goes on waiting through a key that changes the page but doesn't move it", async (t) => {
  await withPage(t, async (page) => {
    await page.clickAt(TOP + 5);
    assert.equal(page.opened(), "one");
    page.now += 5000;
    page.tasks = [task("new", 9), ...page.tasks];
    await page.refresh();
    page.now += 100;
    await page.send(page.root, ["keydown", "keyup"], { key: "Escape" });
    assert.equal(page.opened(), undefined, "Esc went to Overview");
    await page.clickAt(MIDDLE);
    assert.equal(page.opened(), undefined, "the row is where it moved to by itself");
    page.now += SETTLED;
    await page.clickAt(MIDDLE);
    assert.equal(page.opened(), "one");
  });
});

test("a row that moved by itself goes on waiting though a press of the pointer elsewhere moves it again", async (t) => {
  await withPage(
    t,
    async (page) => {
      page.tasks = [...page.tasks, task("new", 2)];
      await page.refresh();
      assert.equal(page.at(TOP + 3 * ROW + 5).getAttribute("data-settles"), "row:three", "a new session pushed it down");
      page.now += 100;
      const toggle = page.find((e) => e.hasClass("tree-toggle"))[0] as FakeElement;
      await page.send(toggle, ["pointerdown", "pointerup", "click"], { clientX: 290, clientY: TOP + 5 });
      const y = TOP + 2 * ROW + 5;
      assert.equal(page.at(y).getAttribute("data-settles"), "row:three", "folding the branch moved it up");
      await page.clickAt(y);
      assert.equal(page.opened(), undefined);
      page.now += SETTLED;
      await page.clickAt(y);
      assert.equal(page.opened(), "three");
    },
    (page) => {
      page.links = [{ id: "two", parent: "one" }];
    },
  );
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

// says gives session one this many messages, and their Copy buttons a place.
const says = (count: number) => (page: Page) => {
  page.spoken = true;
  page.said = Array.from({ length: count }, (_, i) => ({ id: `m${i}`, kind: "message", text: `Message ${i}.` }));
  copied.length = 0;
  Object.defineProperty(globalThis, "navigator", { configurable: true, value: { clipboard } });
};

test("the second click of a double-click on an entry copies no message that came under it", async (t) => {
  await withPage(
    t,
    async (page) => {
      const at = { clientX: 600, clientY: TOP + ROW / 2 };
      await page.send(page.entry("one"), ["pointerdown", "pointerup", "click"], at);
      assert.equal(page.opened(), "one");
      const copy = page.copies()[0] as FakeElement;
      assert.equal(page.rect(copy).top, TOP, "a Copy came where the entry was");
      page.now += 180;
      await page.send(copy, ["pointerdown", "pointerup", "click"], at);
      assert.deepEqual(copied, [], "the second click");
      page.now += SETTLED;
      await page.send(copy, ["pointerdown", "pointerup", "click"], at);
      assert.deepEqual(copied, ["Message 0."]);
    },
    says(3),
  );
});

test("the second click of a double-click on an entry doesn't copy the command of a notice that came under it", async (t) => {
  await withPage(
    t,
    async (page) => {
      const entry = page.entry("one");
      const { top } = page.rect(entry);
      const at = { clientX: 600, clientY: top + ROW / 2 };
      await page.send(entry, ["pointerdown", "pointerup", "click"], at);
      assert.equal(page.opened(), "one");
      const copy = page.find((e) => e.localName === "button" && (e.parentNode as FakeElement).hasClass("attach"))[0] as FakeElement;
      assert.ok(copy, "the conversation has the notice");
      assert.equal(page.rect(copy).top, top, "its Copy came where the entry was");
      page.now += 180;
      await page.send(copy, ["pointerdown", "pointerup", "click"], at);
      assert.deepEqual(copied, [], "the second click");
      page.now += SETTLED;
      await page.send(copy, ["pointerdown", "pointerup", "click"], at);
      assert.deepEqual(copied, ["claude attach one"]);
    },
    (page) => {
      says(0)(page);
      page.stands = true;
      // The third entry is the one that lies where the notice's Copy comes.
      page.tasks = [task("two", 3), task("three", 2), task("one", 1)].map((one) => ({ ...one, mark: "waiting", wait: { kind: "question", card: false } }));
    },
  );
});

for (const how of STRIKES) {
  test(`a message's Copy that moved by itself takes ${how} only after ${SETTLED} ms`, async (t) => {
    await withPage(
      t,
      async (page) => {
        await page.press(page.row("one"), "a click");
        page.now += SETTLED;
        page.main = 500;
        await act(async () => void resizes.dispatchEvent(new Event("resize")));
        page.now += SETTLED - 1;
        await page.press(page.copies()[1] as FakeElement, how);
        assert.deepEqual(copied, []);
        page.now += 1;
        await page.press(page.copies()[1] as FakeElement, how);
        assert.deepEqual(copied, ["Message 1."]);
      },
      says(3),
    );
  });
}

for (const [who, wheel, when] of [["the person", true, "at once"], ["the page", false, `only after ${SETTLED} ms`]] as const) {
  test(`a message's Copy that ${who} scrolled into view takes a press ${when}`, async (t) => {
    await withPage(
      t,
      async (page) => {
        await page.press(page.row("one"), "a click");
        page.now += 5000;
        const last = page.copies()[99] as FakeElement;
        const column = page.column() as FakeElement;
        assert.ok(page.rect(last).top > VIEW, "it's below the window's edge");
        if (wheel) {
          await page.send(column, ["wheel"]);
        }
        column.scrollTop = 90 * ROW;
        await page.send(column, ["scroll"]);
        await page.press(last, "a click");
        assert.deepEqual(copied, wheel ? ["Message 99."] : []);
      },
      says(100),
    );
  });
}

test(`the Copy of a message that comes just after the person scrolled takes a press only after ${SETTLED} ms`, async (t) => {
  await withPage(
    t,
    async (page) => {
      await page.press(page.row("one"), "a click");
      const column = page.column() as FakeElement;
      page.said = [...page.said, { id: "m3", kind: "message", text: "Message 3." }];
      await page.refresh(() => page.send(column, ["wheel", "scroll"]));
      const last = page.copies()[3] as FakeElement;
      assert.ok(last, "the message came");
      await page.press(last, "a click");
      assert.deepEqual(copied, []);
      page.now += SETTLED;
      await page.press(last, "a click");
      assert.deepEqual(copied, ["Message 3."]);
    },
    says(3),
  );
});

const DRAFT = "Half a thou";

// drafted leaves a draft in session one, whose arrow comes where its entry in
// Overview is, and goes back to Overview.
async function drafted(page: Page): Promise<void> {
  page.arrow = page.rect(page.entry("one")).top;
  await page.press(page.row("one"), "a click");
  await page.type(DRAFT);
  await page.send(page.find((e) => e.hasClass("menu-item"))[0] as FakeElement, ["click"]);
  assert.equal(page.opened(), undefined, "Overview shows");
  page.now += 5000;
}

test("the second click of a double-click on an entry doesn't send the draft in the box that came under it", async (t) => {
  await withPage(t, async (page) => {
    await drafted(page);
    await page.press(page.entry("one"), "a click");
    assert.equal(page.opened(), "one");
    assert.equal(page.text(), DRAFT, "the draft is in the box");
    const before = JSON.stringify([page.sender().className, page.sender().getAttribute("disabled")]);
    page.now += 180;
    const { down } = await page.pressArrow("a click");
    assert.deepEqual(page.posts, [], "the second click");
    assert.equal(down, true, "the press takes no focus");
    assert.equal(page.text(), DRAFT, "the draft stays");
    page.now += SETTLED - 181;
    await page.pressArrow("a click");
    assert.deepEqual(page.posts, [], "a click 699 ms after");
    page.now += 1;
    assert.equal(JSON.stringify([page.sender().className, page.sender().getAttribute("disabled")]), before, "the arrow looks the same");
    assert.deepEqual(await page.pressArrow("a click"), { down: false });
    assert.deepEqual(page.posts, [DRAFT]);
  });
});

const BESIDE: Record<string, (page: Page) => Promise<void>> = {
  "stays there": async () => {},
  "then comes under it": async (page) => {
    page.arrow = (page.arrow ?? 0) - 24;
    await act(async () => void resizes.dispatchEvent(new Event("resize")));
  },
};

for (const [what, change] of Object.entries(BESIDE)) {
  test(`the second click of a double-click on an entry doesn't send the draft when the arrow comes just beside the pointer and ${what}`, async (t) => {
    await withPage(t, async (page) => {
      await drafted(page);
      const entry = page.entry("one");
      page.arrow = page.rect(entry).top + ROW / 2 + 10;
      await page.pressRunning(entry);
      page.now += 100;
      await change(page);
      page.now += 80;
      await page.pressArrow("a click");
      assert.deepEqual(page.posts, []);
      page.now += SETTLED;
      await page.pressArrow("a click");
      assert.deepEqual(page.posts, [DRAFT]);
    });
  });
}

test("the arrow takes a click at once in a session opened from the list, away from the pointer", async (t) => {
  await withPage(t, async (page) => {
    await drafted(page);
    await page.pressRunning(page.row("one"));
    await page.pressArrow("a click");
    assert.deepEqual(page.posts, [DRAFT]);
  });
});

const PERMISSION: Card = { id: "r1", tool: "Bash", text: "make", raised_at: "2026-11-30T10:29:00Z", shortened: false, touches_bunki: false };
const WAITING: Held = { id: "h1", state: "waiting", text: "and the docs", declined: [], created: "2026-11-30T10:30:00Z" };

for (const [name, mark, mode] of [["Decline and send", "waiting", "decline"], ["Interrupt and send now", "working", "interrupt"]] as const) {
  test(`the second click of a double-click on an entry doesn't press ${name}, which came under it`, async (t) => {
    await withPage(t, async (page) => {
      page.tasks = page.tasks.map((one) => (one.id === "one" ? { ...one, mark, held: WAITING } : one));
      page.permission = mark === "waiting" ? PERMISSION : undefined;
      await page.refresh();
      page.now += 5000;
      page.atOnce = page.rect(page.entry("one")).top;
      await page.press(page.entry("one"), "a click");
      assert.equal(page.opened(), "one");
      assert.equal(page.sendsNow().textContent, name);
      page.now += 180;
      await page.press(page.sendsNow(), "a click");
      assert.deepEqual(page.posts, [], "the second click");
      page.now += SETTLED - 180;
      await page.press(page.sendsNow(), "a click");
      assert.deepEqual(page.posts, [mode]);
    });
  });
}

// linked opens session one, whose message has a link, with a message that waits, and
// gives what a click on the link at the button called name does. It says whether the
// link opens.
async function linked(page: Page, name: string): Promise<{ button: FakeElement; follow(types?: string[]): Promise<boolean> }> {
  const mark = name === "Interrupt and send now" ? "working" : "waiting";
  page.said = [{ id: "m0", kind: "message", text: "See [the docs](https://example.com/docs)." }];
  page.tasks = page.tasks.map((one) => (one.id === "one" ? { ...one, mark, held: WAITING } : one));
  page.permission = mark === "waiting" ? PERMISSION : undefined;
  page.atOnce = 600;
  await page.refresh();
  await page.press(page.row("one"), "a click");
  page.now += 5000;
  const button = page.find((e) => e.localName === "button" && e.textContent === name)[0];
  assert.ok(button, name);
  const { top, left, right } = page.rect(button);
  return {
    button,
    async follow(types = ["pointerdown", "pointerup", "click"]) {
      const link = page.find((e) => e.localName === "a")[0];
      assert.ok(link, "the link");
      const events = types.map((type) => new FakeEvent(type, { timeStamp: page.now, ...(type.startsWith("key") ? { key: "Enter" } : { clientX: (left + right) / 2, clientY: top + ROW / 2 }) }));
      await act(async () => {
        for (const event of events) {
          link.dispatchEvent(event);
        }
      });
      return !events.some((event) => event.defaultPrevented);
    },
  };
}

for (const name of ["Decline and send", "Interrupt and send now", "Withdraw"]) {
  test(`the second click of a double-click on ${name} opens no link that came there, and one 900 ms later does`, async (t) => {
    await withPage(t, async (page) => {
      const { button, follow } = await linked(page, name);
      if (name === "Withdraw") {
        page.tasks = page.tasks.map(({ held: _, ...one }) => one);
      }
      await page.press(button, "a click");
      await settle();
      assert.ok(!page.find((e) => e.localName === "button").includes(button), "the button is gone");
      page.now += 180;
      assert.equal(await follow(), false, "the second click");
      assert.equal(await follow(["keydown", "click", "keyup"]), true, "Enter on the link");
      assert.equal(await follow(["click"]), true, "a screen reader's click");
      page.now += SETTLED - 181;
      assert.equal(await follow(), false, "just before the time is over");
      page.now += 201;
      assert.equal(await follow(), true, "900 ms after the first click");
    });
  });
}

test("a link opens at once where the person scrolled Withdraw away", async (t) => {
  await withPage(t, async (page) => {
    const { button, follow } = await linked(page, "Withdraw");
    const before = page.rect(button).top;
    const column = page.column() as FakeElement;
    await page.send(column, ["wheel"]);
    column.scrollTop = ROW * 2;
    await page.send(column, ["scroll"]);
    assert.equal(page.rect(button).top, before - ROW * 2);
    page.now += 180;
    assert.equal(await follow(), true);
  });
});

// The button is laid out by hand: ACROSS is from where to where Chrome drew it, first
// as "Interrupt and send now" and then as "Decline and send", in a window this wide.
const ACROSS = [
  [1200, [876, 1024], [912, 1024]],
  [480, [230, 378], [266, 378]],
] as const;

for (const [wide, working, waiting] of ACROSS) {
  test(`${wide} wide, a click meant for Interrupt and send now declines nothing within ${SETTLED} ms of the button saying Decline and send`, async (t) => {
    await withPage(t, async (page) => {
      const to = async (mark: "working" | "waiting", across: readonly [number, number]) => {
        page.across = across;
        page.permission = mark === "waiting" ? PERMISSION : undefined;
        page.tasks = page.tasks.map((one) => (one.id === "one" ? { ...one, mark, held: WAITING } : one));
        await page.refresh();
      };
      page.atOnce = 600;
      await to("working", working);
      await page.press(page.row("one"), "a click");
      page.now += 5000;
      assert.equal(page.sendsNow().textContent, "Interrupt and send now");
      await to("waiting", waiting);
      assert.equal(page.sendsNow().textContent, "Decline and send");
      for (const wait of [0, 180, SETTLED - 181]) {
        page.now += wait;
        await page.press(page.sendsNow(), "a click");
        assert.deepEqual(page.posts, []);
      }
      page.now += 1;
      await page.press(page.sendsNow(), "a click");
      assert.deepEqual(page.posts, ["decline"]);
    });
  });
}

// A request that's read while the list still marks the session as working turns the one
// button into the other in one update.
for (const [wide, working, waiting] of ACROSS) {
  test(`${wide} wide, a click where Interrupt and send now turns into Decline and send in one update does nothing, and one 900 ms later declines`, async (t) => {
    await withPage(t, async (page) => {
      page.atOnce = 600;
      page.across = working;
      page.tasks = page.tasks.map((one) => (one.id === "one" ? { ...one, held: WAITING } : one));
      await page.refresh();
      await page.press(page.row("one"), "a click");
      page.now += 5000;
      const at = { clientX: (working[0] + working[1]) / 2, clientY: page.atOnce + ROW / 2 };
      const click = () => page.send(page.sendsNow(), ["pointerdown", "pointerup", "click"], at);

      // Each look of the guard's asks where the buttons are, so drawn has what it saw.
      const drawn: (string | null)[] = [];
      const rect = page.rect.bind(page);
      page.rect = (el) => {
        const now = page.find((e) => e.getAttribute("data-settles")?.startsWith("held:") === true).map((e) => e.textContent).join() || null;
        if (drawn.at(-1) !== now) {
          drawn.push(now);
        }
        return rect(el);
      };
      await page.refresh();
      page.across = waiting;
      page.permission = PERMISSION;
      // The clock runs here, as in a browser. If it stood still, the guard would take the
      // old button to have gone at its latest look, and drop the click for that alone.
      page.tick = 0.001;
      await page.refresh();
      page.tick = 0;
      assert.deepEqual(drawn, ["Interrupt and send now", "Decline and send"], "nothing is drawn in between");
      const { left, right } = page.rect(page.sendsNow());
      assert.ok(left < at.clientX && at.clientX < right, "the pointer is on the new button");

      await click();
      assert.deepEqual(page.posts, [], "right after the change");
      page.now += 900;
      await click();
      assert.deepEqual(page.posts, ["decline"], "900 ms later");
    });
  });
}

for (const how of ["Enter", "Space"] as const) {
  test(`the arrow takes ${how} at once in a session just opened`, async (t) => {
    await withPage(t, async (page) => {
      await drafted(page);
      await page.press(page.entry("one"), "a click");
      await page.pressArrow(how);
      assert.deepEqual(page.posts, [DRAFT]);
    });
  });
}

const STAYS: Record<string, (page: Page) => Promise<void>> = {
  "typing": (page) => page.type("Now a whole thought"),
  "text that makes the box grow and moves the arrow": async (page) => {
    page.arrow = (page.arrow ?? 0) + 2 * ROW;
    await page.type("One.\nTwo.\nThree.");
    // Typing alone changes nothing the guard watches; anything else soon does.
    await act(async () => void resizes.dispatchEvent(new Event("resize")));
  },
  "the session's turn ending": async (page) => {
    page.tasks = page.tasks.map((one) => ({ ...one, mark: "your_turn" }));
    await page.refresh();
  },
};

for (const [what, change] of Object.entries(STAYS)) {
  test(`the arrow takes a click right after ${what}`, async (t) => {
    await withPage(t, async (page) => {
      await drafted(page);
      await page.press(page.entry("one"), "a click");
      page.now += SETTLED;
      await change(page);
      const text = page.text();
      await page.pressArrow("a click");
      assert.deepEqual(page.posts, [text]);
    });
  });
}

// openWithDraft opens session one with its draft, long enough ago that the arrow
// waits no more for having come.
async function openWithDraft(page: Page): Promise<void> {
  await drafted(page);
  await page.press(page.row("one"), "a click");
  page.now += SETTLED;
}

const COMPOSING = {
  "an input method": [["compositionstart"], {}, ["compositionend"]],
  "a dead key": [["keydown"], { key: "Dead" }, []],
} as const;

for (const [how, [starts, init, ends]] of Object.entries(COMPOSING)) {
  test(`a click on the arrow that ends a letter composed with ${how} doesn't send the text that waited for it`, async (t) => {
    await withPage(t, async (page) => {
      await openWithDraft(page);
      await page.type("grey wren");
      await page.send(page.field(), [...starts], init);
      page.tasks = page.tasks.map((one) => (one.id === "one" ? { ...one, held: { ...WAITING, state: "returned" } } : one));
      await page.refresh();
      page.now += 5000;
      const both = `grey wren\n\n${WAITING.text}`;
      assert.equal(page.text(), "grey wren", "the text waits for the letter");
      const put = page.now;
      await page.pressArrowFrom([...ends], () => assert.equal(page.text(), both, "it's in before the person lets go"));
      assert.deepEqual(page.posts, []);
      assert.equal(page.text(), both);
      page.now = put + SETTLED - 1;
      await page.pressArrow("a click");
      assert.deepEqual(page.posts, [], "a click 699 ms after");
      page.now = put + SETTLED;
      await page.pressArrow("a click");
      assert.deepEqual(page.posts, [both]);
    });
  });

  test(`a click on the arrow that ends a letter composed with ${how} sends at once when no text waits`, async (t) => {
    await withPage(t, async (page) => {
      await openWithDraft(page);
      await page.type("grey wr");
      await page.send(page.field(), [...starts], init);
      await page.type("grey wren");
      await page.pressArrowFrom([...ends], () => assert.equal(page.text(), "grey wren"));
      assert.deepEqual(page.posts, ["grey wren"]);
    });
  });
}

test("the second click of a double-click on the arrow doesn't send a text again that was refused in between", async (t) => {
  await withPage(t, async (page) => {
    page.refuses = true;
    await openWithDraft(page);
    // Each refusal in the same box holds the arrow anew.
    for (const sent of [[DRAFT], [DRAFT, DRAFT], [DRAFT, DRAFT, DRAFT]]) {
      await page.pressArrow("a click");
      assert.deepEqual(page.posts, sent, "the first click");
      assert.equal(page.text(), DRAFT, "the refused text is back");
      page.now += 180;
      await page.pressArrow("a click");
      assert.deepEqual(page.posts, sent, "the second click");
      page.now += SETTLED;
    }
  });
});

test("a click on the arrow right after a waiting message is withdrawn doesn't send its text", async (t) => {
  await withPage(t, async (page) => {
    await openWithDraft(page);
    page.tasks = page.tasks.map((one) => (one.id === "one" ? { ...one, held: WAITING } : one));
    await page.refresh();
    page.now += 5000;
    await page.press(page.find((e) => e.getAttribute("data-settles")?.startsWith("withdraw:") === true)[0] as FakeElement, "a click");
    const both = `${DRAFT}\n\n${WAITING.text}`;
    assert.equal(page.text(), both, "the withdrawn text is in");
    page.now += 180;
    await page.pressArrow("a click");
    assert.deepEqual(page.posts, []);
    page.now += SETTLED;
    await page.pressArrow("a click");
    assert.deepEqual(page.posts, [both]);
  });
});

const KEYS: Record<string, (page: Page) => Promise<unknown>> = {
  "Enter on the arrow": (page) => page.pressArrow("Enter"),
  "Space on the arrow": (page) => page.pressArrow("Space"),
  "Enter in the field": (page) => page.send(page.field(), ["keydown"], { key: "Enter" }),
  "Ctrl and Enter in the field": (page) => page.send(page.field(), ["keydown"], { key: "Enter", ctrlKey: true }),
};

for (const [what, press] of Object.entries(KEYS)) {
  test(`${what} sends a text at once that the page has just put into the box`, async (t) => {
    await withPage(t, async (page) => {
      page.refuses = true;
      await openWithDraft(page);
      await page.pressArrow("a click");
      assert.equal(page.text(), DRAFT, "the refused text is back");
      await press(page);
      assert.deepEqual(page.posts, [DRAFT, DRAFT]);
    });
  });
}

test("typing, emptying the box and sending leave the arrow the one it was for the guard, and a text the page puts in doesn't", async (t) => {
  await withPage(t, async (page) => {
    await openWithDraft(page);
    const name = () => page.sender().getAttribute("data-settles");
    const first = name();
    for (const text of ["w", "wr", "wren", "", "wren"]) {
      await page.type(text);
      assert.equal(name(), first, `after ${JSON.stringify(text)}`);
    }
    await page.pressArrow("a click");
    assert.deepEqual(page.posts, ["wren"]);
    assert.equal(name(), first, "after a send");
    page.refuses = true;
    await page.type("heron");
    await page.pressArrow("a click");
    assert.equal(page.text(), "heron", "the refused text is back");
    assert.notEqual(name(), first);
  });
});

test("only the Copy buttons in view are measured, however many messages there are", async (t) => {
  await withPage(
    t,
    async (page) => {
      await page.clickAt(TOP + ROW / 2);
      assert.equal(page.opened(), "one");
      const column = page.column() as FakeElement;
      assert.equal(page.copies().length, 300, "every message has its Copy");
      column.scrollTop = 150 * ROW;
      let measured = 0;
      const rect = page.rect.bind(page);
      page.rect = (el) => {
        measured += el.hasClass("message-copy") ? 1 : 0;
        return rect(el);
      };
      await page.send(column, ["scroll"]);
      assert.ok(measured >= VIEW / ROW, "those in view are");
      // Halving the 300 finds the first in view, and one past the edge ends the walk.
      assert.ok(measured <= VIEW / ROW + Math.ceil(Math.log2(300)) + 1, `${measured} were measured`);
    },
    says(300),
  );
});

// Beside is session one's conversation and an agent's beside it, each with Copy
// buttons a row lower than the last, and with some of them scrolled over the
// window's top.
interface Beside {
  said: number;
  above: number;
  told: number;
  over: number;
}

class TwoColumns {
  // told is what the agent's conversation holds.
  told: { id: string; kind: string; text: string }[] = [];
  constructor(
    readonly page: Page,
    private readonly at: Beside,
  ) {
    says(at.said)(page);
    this.tell(at.told);
    const { fetch } = page;
    const both: Fetch = async (input, init) => {
      if (input === "/api/tasks/one/agents") {
        return reply({ schema: "bunki.agents/v1", task: { id: "one", name: "one" }, status: "read", agents: [{ id: "a1", name: "check the readers", call: "c1", state: "working" }] });
      }
      if (input.startsWith("/api/tasks/one/agents/a1/conversation")) {
        return reply({ schema: "bunki.agent/v1", task: { id: "one", name: "one" }, agent: "a1", status: "ok", start: "0", end: "1", earlier: false, items: this.told });
      }
      return fetch(input, init);
    };
    Reflect.set(page, "fetch", both);
    const rect = page.rect.bind(page);
    // The agents' one row is where the agent's first Copy in view comes.
    page.rect = (el) => (el.hasClass("agent-row") ? this.place(0, 900, 1200) : el.hasClass("message-copy") ? this.copyRect(el) : rect(el));
  }

  tell(count: number): void {
    this.told = Array.from({ length: count }, (_, i) => ({ id: `t${i}`, kind: "message", text: `Told ${i}.` }));
  }

  private place(top: number, left: number, right: number) {
    return { top, bottom: top + ROW, left, right };
  }

  private copyRect(el: FakeElement) {
    const inAgent = el.closest(".pane-body") !== null;
    const at = ((inAgent ? this.agents() : this.conversations()) as unknown[]).indexOf(el);
    return inAgent ? this.place((at - this.at.over) * ROW, 900, 1200) : this.place(at * ROW - (this.page.column()?.scrollTop ?? 0), 400, 800);
  }

  agents(): FakeElement[] {
    return this.page.copies().filter((e) => e.closest(".pane-body") !== null);
  }

  conversations(): FakeElement[] {
    return this.page.copies().filter((e) => e.closest(".pane-body") === null);
  }

  inView(copies: FakeElement[]): FakeElement[] {
    return copies.filter((e) => this.page.rect(e).bottom > 0 && this.page.rect(e).top < VIEW);
  }

  // ready opens session one and scrolls its conversation, and gives the agent's row.
  async ready(): Promise<FakeElement> {
    const { page, at } = this;
    await page.clickAt(TOP + ROW / 2);
    assert.equal(page.opened(), "one");
    const column = page.column() as FakeElement;
    column.scrollTop = at.above * ROW;
    await page.send(column, ["scroll"]);
    page.now += 5000;
    const row = page.find((e) => e.hasClass("agent-row"))[0];
    assert.ok(row, "the pane lists the agent");
    return row;
  }
}

async function withAgent(t: TestContext, at: Beside, body: (columns: TwoColumns) => Promise<void>): Promise<void> {
  let columns: TwoColumns | undefined;
  Reflect.set(window, "innerWidth", 1600);
  try {
    await withPage(
      t,
      () => body(columns as TwoColumns),
      (page) => {
        columns = new TwoColumns(page, at);
      },
    );
  } finally {
    Reflect.deleteProperty(window, "innerWidth");
  }
}

const DOUBLE: Record<string, Beside> = {
  "the conversation scrolled further": { said: 300, above: 150, told: 60, over: 0 },
  "the agent scrolled further": { said: 60, above: 3, told: 40, over: 12 },
};

for (const [how, at] of Object.entries(DOUBLE)) {
  test(`the second click of a double-click on an agent's row copies none of its messages, with ${how}`, async (t) => {
    await withAgent(t, at, async (columns) => {
      const { page } = columns;
      const row = await columns.ready();
      const { top } = page.rect(row);
      await page.press(row, "a click");
      const copy = columns.agents()[at.over] as FakeElement;
      assert.equal(page.rect(copy).top, top, "a Copy came where the row was");
      await page.press(copy, "a click");
      assert.deepEqual(copied, []);
      page.now += SETTLED;
      await page.press(copy, "a click");
      assert.deepEqual(copied, [`Told ${at.over}.`]);
    });
  });
}

// Each has new messages come below, which move nothing. more brings them.
const UNMOVED: Record<string, { at: Beside; more: (columns: TwoColumns) => Promise<void>; copy: (columns: TwoColumns) => FakeElement | undefined; text: string }> = {
  "in the conversation, with the agent scrolled further": {
    at: { said: 14, above: 3, told: 15, over: 12 },
    more: async ({ page }) => {
      page.said = [...page.said, { id: "m14", kind: "message", text: "Message 14." }, { id: "m15", kind: "message", text: "Message 15." }];
      await page.refresh();
    },
    copy: (columns) => columns.conversations()[5],
    text: "Message 5.",
  },
  "in the agent, with the conversation scrolled further": {
    at: { said: 50, above: 15, told: 49, over: 12 },
    more: async (columns) => {
      columns.tell(51);
      await act(async () => {
        await new Promise<void>((resolve) => setTimeout(resolve, TALK_POLL_MS));
      });
      await settle();
    },
    copy: (columns) => columns.agents()[14],
    text: "Told 14.",
  },
};

for (const [where, { at, more, copy, text }] of Object.entries(UNMOVED)) {
  test(`a Copy that didn't move takes a click right after new messages, ${where}`, async (t) => {
    await withAgent(t, at, async (columns) => {
      const { page } = columns;
      await page.press(await columns.ready(), "a click");
      page.now += 5000;
      const before = page.copies().length;
      const button = copy(columns) as FakeElement;
      const { top } = page.rect(button);
      assert.ok(top > 0 && top < VIEW, "it's in view");
      await more(columns);
      assert.equal(page.copies().length, before + 2, "two more messages came");
      assert.ok(copy(columns) === button && page.rect(button).top === top, "and moved nothing");
      await page.press(button, "a click");
      assert.deepEqual(copied, [text]);
    });
  });
}

test("only the Copy buttons in view are measured with an agent beside the conversation, and each has a name of its own", async (t) => {
  await withAgent(t, { said: 300, above: 150, told: 200, over: 100 }, async (columns) => {
    const { page } = columns;
    await page.press(await columns.ready(), "a click");
    const names = page.copies().map((e) => e.getAttribute("data-settles"));
    assert.equal(names.length, 500);
    assert.equal(new Set(names).size, 500, "no two share a name");
    const measured = new Map<FakeElement, number>();
    const rect = page.rect;
    page.rect = (el) => {
      if (el.hasClass("message-copy")) {
        measured.set(el, (measured.get(el) ?? 0) + 1);
      }
      return rect(el);
    };
    await page.send(page.column() as FakeElement, ["scroll"]);
    page.rect = rect;
    for (const copies of [columns.conversations(), columns.agents()]) {
      const seen = columns.inView(copies);
      assert.ok(seen.length > 0 && seen.every((e) => measured.has(e)), "those in view are");
      const times = copies.reduce((sum, e) => sum + (measured.get(e) ?? 0), 0);
      // Halving finds each column's first in view, and one past the edge ends its walk.
      assert.ok(times <= seen.length + Math.ceil(Math.log2(copies.length)) + 1, `${times} of ${copies.length} were measured`);
    }
  });
});

// Views stands in for the browser's IntersectionObserver over a window HEIGHT
// high. tell() is a frame drawn: it reports what came into view or left it since,
// and each button at first.
const HEIGHT = 400;
class Views {
  static all = new Set<Views>();
  // clipped are the buttons scrolled out of a column of their own.
  static clipped = new Set<FakeElement>();
  static watch(el: FakeElement): boolean {
    return [...Views.all].some((views) => views.seen.has(el));
  }
  private readonly seen = new Map<FakeElement, boolean | undefined>();
  constructor(private readonly report: (entries: unknown[]) => void) {
    Views.all.add(this);
  }
  observe(el: FakeElement): void {
    this.seen.set(el, undefined);
  }
  unobserve(el: FakeElement): void {
    this.seen.delete(el);
  }
  disconnect(): void {
    Views.all.delete(this);
  }
  static tell(page: Page): void {
    for (const views of Views.all) {
      const entries = [];
      for (const [target, was] of views.seen) {
        const boundingClientRect = page.rect(target);
        const isIntersecting = !Views.clipped.has(target) && boundingClientRect.bottom > Math.max(boundingClientRect.top, 0) && boundingClientRect.top < HEIGHT;
        if (isIntersecting !== was) {
          views.seen.set(target, isIntersecting);
          entries.push({ target, isIntersecting, boundingClientRect });
        }
      }
      views.report(entries);
    }
  }
}

// withPlain is withPage in a browser that reports what's in view, with a button
// without the guard on the page, such as a conversation's row is. It lies at() in
// the list's column, or nowhere.
async function withPlain(t: TestContext, body: (page: Page, plain: FakeElement, lay: (at: (() => number) | null) => void) => Promise<void>): Promise<void> {
  Reflect.set(globalThis, "IntersectionObserver", Views);
  try {
    await withPage(t, async (page) => {
      const plain = dom.document.createElement("button");
      let at: (() => number) | null = null;
      const rect = page.rect.bind(page);
      page.rect = (el) => {
        if (el !== plain) {
          return rect(el);
        }
        const top = at?.() ?? 0;
        return { top, bottom: at === null ? top : top + ROW, left: 0, right: page.width };
      };
      await body(page, plain, (to) => (at = to));
    });
    assert.equal(Views.all.size, 0, "the page stops watching as it goes");
  } finally {
    Reflect.deleteProperty(globalThis, "IntersectionObserver");
    Views.clipped.clear();
  }
}

// scrollTo scrolls the list, by the person's wheel or by itself.
async function scrollTo(page: Page, top: number, wheel: boolean): Promise<void> {
  if (wheel) {
    await page.send(page.list(), ["wheel"]);
  }
  page.list().scrollTop = top;
  await page.send(page.list(), ["scroll"]);
}

for (const [where, away] of [
  ["above", 300],
  ["below", -400],
] as const) {
  test(`a guarded row ${where} the window that something moves in under the pointer takes no press for ${SETTLED} ms, and then does`, async (t) => {
    await withPlain(t, async (page) => {
      await scrollTo(page, away, true);
      Views.tell(page);
      const { top, bottom } = page.rect(page.row("two"));
      assert.ok(bottom <= 0 || top >= HEIGHT, "it's out of the window");
      page.now += 5000;
      await scrollTo(page, 0, false);
      const moved = page.now;
      for (const later of [0, SETTLED - 1]) {
        page.now = moved + later;
        for (const how of STRIKES) {
          await page.press(page.row("two"), how);
          assert.equal(page.opened(), undefined, `${how}, ${later} ms after`);
        }
      }
      page.now = moved + SETTLED;
      await page.press(page.row("two"), "a click");
      assert.equal(page.opened(), "two");
    });
  });
}

test(`a guarded row that comes where a button without the guard stood a moment ago takes no press for ${SETTLED} ms`, async (t) => {
  for (const [came, first] of [
    ["in view from the start", 0],
    ["that was scrolled into view", 600],
  ] as const) {
    await t.test(came, async (t) => {
      await withPlain(t, async (page, plain, lay) => {
        page.tasks = page.tasks.slice(0, 2);
        await page.refresh();
        // The row that comes takes the third place in the list.
        let scrolled = first;
        lay(() => (page.rows().length === 3 ? 5000 : TOP + 2 * ROW + scrolled));
        await act(async () => {
          dom.document.body.appendChild(plain);
        });
        Views.tell(page);
        // The row's answer is under way as the button comes into view, so nothing
        // looks at the page between the frame that shows it and the row.
        let answered = () => {};
        page.listed = new Promise((resolve) => (answered = resolve));
        page.tasks = [...page.tasks, task("older", 0)];
        await page.refresh();
        assert.equal(page.rows().length, 2, "no answer yet");
        page.now += 1000;
        scrolled = 0;
        Views.tell(page);
        const looks: number[] = [];
        const rect = page.rect;
        page.rect = (el) => {
          if (el === page.row("one") && page.rows().length === 2) {
            looks.push(page.now);
          }
          return rect(el);
        };
        answered();
        await settle();
        const arrived = page.now;
        for (const later of [0, SETTLED - 1]) {
          page.now = arrived + later;
          for (const how of STRIKES) {
            await page.press(page.row("older"), how);
            assert.equal(page.opened(), undefined, `${how}, ${later} ms after`);
          }
        }
        page.now = arrived + SETTLED;
        await page.press(page.row("older"), "a click");
        assert.equal(page.opened(), "older");
        assert.deepEqual(looks, [], "no look came between");
        plain.remove();
      });
    });
  }
});

test("where the browser says what's in view, the person's own scrolling still holds nothing up", async (t) => {
  await withPlain(t, async (page) => {
    await scrollTo(page, 300, true);
    Views.tell(page);
    await scrollTo(page, ROW, true);
    await page.clickAt(MIDDLE);
    assert.equal(page.opened(), "three");
  });
});

test("a button without the guard is measured only while it's in view, and a guarded one always", async (t) => {
  await withPlain(t, async (page, plain, lay) => {
    let top = HEIGHT;
    lay(() => top);
    dom.document.body.appendChild(plain);
    let measured = new Set<unknown>();
    const look = async () => {
      const rect = page.rect;
      measured = new Set();
      page.rect = (el) => {
        measured.add(el);
        return rect(el);
      };
      await page.send(page.list(), ["scroll"]);
      page.rect = rect;
    };
    await look();
    assert.ok(measured.has(plain), "until the browser has said where it is");
    await scrollTo(page, 300, true);
    Views.tell(page);
    await look();
    assert.ok(measured.has(page.row("one")), "the row above the window");
    assert.ok(!measured.has(plain), "the button below it");
    top = HEIGHT - 1;
    Views.tell(page);
    await look();
    assert.ok(measured.has(plain), "the button in view again");
    plain.remove();
  });
});

test("a button without the guard that's scrolled out of its column to behind a guarded one doesn't count as gone from there", async (t) => {
  await withPlain(t, async (page, plain, lay) => {
    let top = TOP + 3 * ROW;
    lay(() => top);
    dom.document.body.appendChild(plain);
    await page.send(page.list(), ["scroll"]);
    Views.tell(page);
    page.now += 5000;
    top = TOP + 2 * ROW;
    Views.clipped.add(plain);
    await page.send(page.list(), ["wheel", "scroll"]);
    Views.tell(page);
    await page.send(page.list(), ["scroll"]);
    await page.press(page.row("three"), "a click");
    assert.equal(page.opened(), "three", "at once");
    plain.remove();
  });
});

test("a button that gets the guard while it's out of view is measured at every look from then on", async (t) => {
  await withPlain(t, async (page, plain, lay) => {
    lay(() => HEIGHT);
    dom.document.body.appendChild(plain);
    await page.send(page.list(), ["scroll"]);
    Views.tell(page);
    let measured = 0;
    const rect = page.rect;
    page.rect = (el) => {
      measured += el === plain ? 1 : 0;
      return rect(el);
    };
    await page.send(page.list(), ["scroll"]);
    assert.equal(measured, 0, "not while it has none");
    plain.setAttribute("data-settles", "entry:plain");
    // The change itself has the guard look once.
    await settle();
    for (const _ of [1, 2, 3]) {
      measured = 0;
      await page.send(page.list(), ["scroll"]);
      assert.equal(measured, 1);
    }
    plain.remove();
  });
});

test("a button that leaves the page is no longer watched", async (t) => {
  await withPlain(t, async (page, plain, lay) => {
    for (const at of [TOP + 3 * ROW, HEIGHT]) {
      lay(() => at);
      dom.document.body.appendChild(plain);
      await page.send(page.list(), ["scroll"]);
      assert.ok(Views.watch(plain));
      Views.tell(page);
      await act(async () => {
        plain.remove();
      });
      await settle();
      assert.ok(!Views.watch(plain), at === HEIGHT ? "out of view" : "in view");
    }
  });
});
