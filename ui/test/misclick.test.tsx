// A permission card or a question never takes a click or a key press that was
// meant for what was there before it. The whole page is rendered into the fake DOM (see
// dom.ts) against a fake core, and Layout below gives its main area a simple
// block layout, so a click is made at a point, as a person makes it, and
// lands on whatever the page has there by then.
//
// How tall the parts of a real page are depends on its text, its fonts and
// the window's width, so each place is tried over a range of card heights, or
// of room under the card's buttons, and must hold at every one.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { keepWarnings, type Fetch } from "../src/api";
import { App, POLL_MS } from "../src/App";
import type { Card, Item, Need, Question, TaskEntry } from "../src/types";
import { elements, FakeElement, FakeEvent, FakeNode, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
Reflect.set(dom.document, "oninput", null);
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const WS = "/work/ws";
const VIEW_HEIGHT = 900;
const MEANT = "takes nothing that was meant for what was there before";
// AT_ONCE is a click or a key press already on its way as the page changes,
// and LATER one the person makes after seeing it.
const AT_ONCE = 30;
const LATER = 5000;

type ButtonName = "Allow once" | "Deny";
const BUTTONS: ButtonName[] = ["Allow once", "Deny"];

// Where Layout puts the two buttons of a card, across.
const ACROSS: Record<ButtonName, number> = { "Allow once": 50, Deny: 158 };

interface Rect {
  top: number;
  bottom: number;
  left: number;
  right: number;
}

const BLOCKS = new Set(["main", "section", "div", "header", "form", "fieldset", "ul", "ol", "li", "p", "pre", "h1", "h2", "h3", "label", "legend", "textarea", "button"]);
const LEAVES: Record<string, number> = { textarea: 60, button: 30, label: 24 };

// Layout stacks the main area's blocks, one under the other, in a region
// scrolled as a browser scrolls it: scrollTop stays between 0 and the end of
// what the region holds. A card's two buttons sit side by side, a question's
// Send answer and Dismiss where Allow once and Deny do. below is the
// room under a card's buttons, and wrapped how many more lines a card's text
// takes while the page's fonts aren't there yet.
class Layout {
  below = 16;
  wrapped = 0;
  private at = 0;

  constructor(readonly region: FakeElement) {
    const layout = this;
    Object.defineProperty(region, "scrollTop", {
      configurable: true,
      get: () => layout.at,
      set(v: number) {
        layout.at = Math.max(0, Math.min(v, layout.height(region) - VIEW_HEIGHT));
      },
    });
    const proto = FakeElement.prototype as unknown as { getBoundingClientRect?: (this: FakeElement) => Rect };
    proto.getBoundingClientRect = function () {
      return layout.rect(this);
    };
  }

  remove(): void {
    delete (FakeElement.prototype as unknown as { getBoundingClientRect?: unknown }).getBoundingClientRect;
  }

  private blocks(el: FakeElement): FakeElement[] {
    return el.childNodes.filter((c): c is FakeElement => c instanceof FakeElement && BLOCKS.has(c.localName));
  }

  height(el: FakeElement): number {
    if (el.hasAttribute("hidden")) {
      return 0;
    }
    const leaf = LEAVES[el.localName];
    if (leaf !== undefined) {
      return leaf;
    }
    // The room the page leaves above a card is an empty box of a set height.
    if (el.childNodes.length === 0 && el.localName === "div") {
      return Number.parseFloat(el.style.height ?? "") || 0;
    }
    if (el.localName === "pre") {
      return 20 * (el.textContent.split("\n").length + this.wrapped);
    }
    if (el.hasClass("actions") || el.hasClass("question-actions")) {
      return 30;
    }
    const inside = this.blocks(el);
    const own = inside.length === 0 ? 24 : inside.reduce((sum, c) => sum + this.height(c), 0);
    return own + (el.hasClass("permission-card") ? this.below : 0);
  }

  rect(el: FakeElement): Rect {
    if (el === this.region) {
      return { top: 0, bottom: VIEW_HEIGHT, left: 0, right: 800 };
    }
    const parent = el.parentNode;
    if (!(parent instanceof FakeElement) || !this.region.contains(el)) {
      return { top: -9999, bottom: -9999, left: -9999, right: -9999 };
    }
    const outer = this.rect(parent);
    if (!BLOCKS.has(el.localName)) {
      return outer;
    }
    const siblings = this.blocks(parent);
    if (parent.hasClass("actions") || parent.hasClass("question-actions")) {
      const left = 108 * siblings.indexOf(el);
      return { top: outer.top, bottom: outer.top + 30, left, right: left + 100 };
    }
    let top = outer.top - (parent === this.region ? this.at : 0);
    for (const s of siblings.slice(0, siblings.indexOf(el))) {
      top += this.height(s);
    }
    return { top, bottom: top + this.height(el), left: outer.left, right: outer.right };
  }

  // hit is the innermost element at a point.
  hit(x: number, y: number): FakeElement {
    let found = this.region;
    for (;;) {
      const next = found.childNodes.find((c): c is FakeElement => {
        if (!(c instanceof FakeElement) || c.hasAttribute("hidden") || (!BLOCKS.has(c.localName) && c.localName !== "a")) {
          return false;
        }
        const r = this.rect(c);
        return x >= r.left && x < r.right && y >= r.top && y < r.bottom;
      });
      if (next === undefined) {
        return found;
      }
      found = next;
    }
  }
}

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

class FakeCore {
  tasks: TaskEntry[] = [];
  items = new Map<string, Item[]>();
  cards = new Map<string, Card>();
  questions = new Map<string, Question>();
  // answers are the answers the page posted to permission requests and
  // questions.
  answers: string[] = [];

  readonly fetch: Fetch = async (input, init) => {
    if ((init?.method ?? "GET") === "POST" && input.includes("/requests/")) {
      this.answers.push(`${input.split("/").pop() ?? ""} ${String(init?.body)}`);
      return reply(200, { applied: true });
    }
    if (input === "/api/tasks") {
      return reply(200, { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: this.tasks });
    }
    if (input.startsWith("/api/lineage?root=")) {
      return reply(200, { schema: "bunki.lineage/v1", workspace_root: WS, status: "ok", links: [] });
    }
    const m = /^\/api\/tasks\/([^/]+)\/conversation$/.exec(input);
    if (m?.[1] !== undefined) {
      const id = decodeURIComponent(m[1]);
      const card = this.cards.get(id);
      const question = this.questions.get(id);
      return reply(200, {
        schema: "bunki.conversation/v1",
        task: { id, name: id },
        status: "ok",
        items: this.items.get(id) ?? [],
        ...(card === undefined ? {} : { card }),
        ...(question === undefined ? {} : { question }),
      });
    }
    return reply(404, {});
  };
}

function task(id: string, minute: number, over: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: `2026-11-30T10:${String(minute).padStart(2, "0")}:00Z`, agent: "claude", workspace_root: WS, mark: "working", ...over };
}

// card is a request whose text is lines lines long.
function card(id: string, lines: number): Card {
  const text = Array.from({ length: lines }, (_, i) => `echo ${i}`).join("\n");
  return { id, tool: "Bash", text, raised_at: "2026-11-30T10:05:00Z", shortened: false, touches_bunki: false };
}

const PERMISSION = { mark: "waiting", wait: { kind: "permission", card: true } } as const;

// messages is a conversation n messages long, each with a link in it.
function messages(n: number): Item[] {
  return Array.from({ length: n }, (_, i): Item => {
    return { id: `m${i}`, kind: "message", time: "2026-11-30T10:01:00Z", text: `Part ${i} is done.\n\nNothing else changed.\n\n[See its log](https://example.com/${i})` };
  });
}

interface Point {
  x: number;
  y: number;
}

class Page {
  // now is the time on performance.now()'s clock.
  now = 10_000;
  readonly layout: Layout;

  constructor(
    private readonly t: TestContext,
    readonly root: FakeElement,
  ) {
    this.layout = new Layout(this.all((e) => e.localName === "main", "main area"));
  }

  all(want: (e: FakeElement) => boolean, what: string): FakeElement {
    const found = this.find(want);
    assert.equal(found.length, 1, `one ${what}`);
    return found[0] as FakeElement;
  }

  find(want: (e: FakeElement) => boolean): FakeElement[] {
    return elements(this.root).filter(want);
  }

  button(name: string): FakeElement {
    return this.all((e) => e.localName === "button" && e.textContent === name, `button ${name}`);
  }

  middle(el: FakeElement, x: number): Point {
    const r = this.layout.rect(el);
    const y = (r.top + r.bottom) / 2;
    assert.ok(y > 0 && y < VIEW_HEIGHT, `${el.localName} is in view, not at ${y}`);
    return { x, y };
  }

  private async send(target: FakeNode, types: string[], init: ConstructorParameters<typeof FakeEvent>[1]): Promise<void> {
    await act(async () => {
      for (const type of types) {
        target.dispatchEvent(new FakeEvent(type, { timeStamp: this.now, ...init }));
      }
    });
    await settle();
  }

  // point rests the pointer somewhere, without pressing.
  async point(p: Point): Promise<void> {
    await this.send(this.layout.hit(p.x, p.y), ["pointermove"], { clientX: p.x, clientY: p.y });
  }

  async clickAt(p: Point): Promise<void> {
    await this.send(this.layout.hit(p.x, p.y), ["pointermove", "pointerdown", "pointerup", "click"], { clientX: p.x, clientY: p.y });
  }

  // enter presses Enter with focus on el, which a browser turns into a
  // click on it.
  async enter(el: FakeElement): Promise<void> {
    await this.send(el, ["keydown", "click", "keyup"], { key: "Enter" });
  }

  // coast is a wheel event a trackpad sends once the fingers are off it.
  async coast(): Promise<void> {
    await this.send(this.layout.region, ["wheel"], {});
  }

  async keydown(el: FakeElement, key: string): Promise<void> {
    await this.send(el, ["keydown"], { key });
  }

  // type presses a key with focus on a button: Enter clicks as it goes down,
  // Space as it's let go.
  async type(el: FakeElement, key: string): Promise<void> {
    await this.send(el, key === " " ? ["keydown", "keyup", "click"] : ["keydown", "click", "keyup"], { key });
  }

  async press(el: FakeElement): Promise<void> {
    await this.send(el, ["click"], {});
  }

  async scrollTo(top: number): Promise<void> {
    this.layout.region.scrollTop = top;
    await this.send(this.layout.region, ["wheel", "scroll"], {});
  }

  // shifted is a scroll with no wheel: by the keyboard or the scrollbar, or the
  // browser's own, to make up for something that changed above.
  async shifted(by: number): Promise<void> {
    this.layout.region.scrollTop += by;
    await this.send(this.layout.region, ["scroll"], {});
  }

  // strike presses key with the focus on el, a button, which a browser turns
  // into a click on it. held is a key held down since before the focus got there.
  async strike(key: "Enter" | " ", el: FakeElement, held = false): Promise<void> {
    await act(async () => {
      for (const type of ["keydown", "click", "keyup"]) {
        const event = new FakeEvent(type, { timeStamp: this.now, ...(type === "click" ? {} : { key }) });
        Reflect.set(event, "repeat", held && type === "keydown");
        el.dispatchEvent(event);
      }
    });
    await settle();
  }

  // move presses a key that moves the focus from one control to another, or
  // leaves it where it is, and scrolls by pixels. As in a browser, an arrow key
  // also clicks the radio it moves to, before the page hears of the scroll. A
  // key press that's cancelled does none of it. It returns what has the focus.
  async move(key: string, from: FakeElement, to: FakeElement, by: number, repeat = false): Promise<FakeElement> {
    const send = async (target: FakeElement, event: FakeEvent) => {
      await act(async () => {
        target.dispatchEvent(event);
      });
      return !event.defaultPrevented;
    };
    const down = new FakeEvent("keydown", { timeStamp: this.now, key });
    Reflect.set(down, "repeat", repeat);
    if (!(await send(from, down))) {
      return from;
    }
    this.layout.region.scrollTop += by;
    if (key.startsWith("Arrow") && to.localName === "input") {
      Reflect.set(to, "checked", true);
      await send(to, new FakeEvent("click", { timeStamp: this.now }));
    }
    await settle();
    await this.send(this.layout.region, ["scroll"], {});
    return to;
  }

  // pressThenType presses el and then types " on" in whatever has the focus, as
  // a browser does both: the mousedown moves the focus to what it lands on,
  // unless it's cancelled, and a space presses a focused button. It returns
  // what had the focus. With touch the mousedown comes as the tap ends, held
  // ms later.
  async pressThenType(el: FakeElement, focused: FakeElement, held: number, later: number): Promise<FakeElement> {
    const send = async (target: FakeElement, type: string, key?: string): Promise<boolean> => {
      const event = new FakeEvent(type, { timeStamp: this.now, ...(key === undefined ? {} : { key }) });
      await act(async () => {
        target.dispatchEvent(event);
      });
      return !event.defaultPrevented;
    };
    await send(el, "pointerdown");
    this.now += held;
    if (await send(el, "mousedown")) {
      focused = el;
    }
    await send(el, "click");
    await settle();
    this.now += later;
    for (const key of [" ", "o", "n"]) {
      if (!(await send(focused, "keydown", key))) {
        continue;
      }
      if (focused.localName === "textarea") {
        Reflect.set(focused, "value", `${Reflect.get(focused, "value")}${key}`);
        await send(focused, "input");
      } else if (key === " ") {
        await send(focused, "click");
      }
    }
    await settle();
    return focused;
  }

  // fontsArrive is the page's fonts finishing loading, which lays a card's text
  // out again, wrapped lines longer than with all of them, with no change to the
  // page's elements.
  async fontsArrive(wrapped = 0): Promise<void> {
    this.layout.wrapped = wrapped;
    await act(async () => {
      fonts.dispatchEvent(new Event("loadingdone"));
    });
    await settle();
  }

  // refresh is the page's 5-second read, which brings what the core has now,
  // later milliseconds after whatever came before it.
  async refresh(later = POLL_MS): Promise<void> {
    this.now += later;
    await act(async () => {
      this.t.mock.timers.tick(POLL_MS);
    });
    await settle();
  }

  async select(id: string): Promise<void> {
    const row = this.find((e) => e.localName === "button" && e.childNodes.some((c) => c instanceof FakeElement && c.hasClass("task-name") && c.textContent === id))[0];
    assert.ok(row, `the rail lists ${id}`);
    await this.press(row);
    this.now += LATER;
  }
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 12; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

// fonts stands in for document.fonts.
const fonts = new EventTarget();
Reflect.set(dom.document, "fonts", fonts);

const prepared = new WeakSet<TestContext>();
let current: Page | null = null;

async function withPage(t: TestContext, core: FakeCore, body: (page: Page) => Promise<void>, needs?: (id: string) => Need[] | undefined): Promise<void> {
  if (!prepared.has(t)) {
    prepared.add(t);
    t.mock.timers.enable({ apis: ["setInterval"] });
    t.mock.method(performance, "now", () => current?.now ?? 10_000);
  }
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(<App fetchFn={withNeeds(core.fetch, needs)} />);
  });
  await settle();
  const page = new Page(t, container);
  current = page;
  try {
    await body(page);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
    page.layout.remove();
    current = null;
  }
}

// range is from, from + step and so on, up to to.
function range(from: number, to: number, step: number): number[] {
  return Array.from({ length: Math.floor((to - from) / step) + 1 }, (_, i) => from + i * step);
}

// Place is somewhere the pointer rests in a conversation as a card arrives.
interface Place {
  name: string;
  mark: Partial<TaskEntry>;
  items: number;
  scroll: number;
  target: (page: Page) => FakeElement;
  // tries are the cards that arrive there: their lines, and the room under
  // their buttons.
  tries: { lines: number; below: number }[];
}

function optionNamed(name: string): (page: Page) => FakeElement {
  return (page) => page.all((e) => e.localName === "label" && e.textContent.trim() === name, `option ${name}`);
}

const NEWEST_LINK = (page: Page) => page.find((e) => e.localName === "a")[0] as FakeElement;
const SHORT_CARDS = range(1, 8, 1).map((lines) => ({ lines, below: 16 }));
const ROOM_BELOW = range(0, 240, 20).map((below) => ({ lines: 4, below }));

const PLACES: Place[] = [
  { name: "a link in the newest message, short conversation", mark: {}, items: 1, scroll: 0, target: NEWEST_LINK, tries: SHORT_CARDS },
  { name: "a link in the newest message, long conversation", mark: {}, items: 12, scroll: 0, target: NEWEST_LINK, tries: SHORT_CARDS },
  { name: "Send when the turn ends, scrolled", mark: {}, items: 12, scroll: 60, target: optionNamed("Send when the turn ends"), tries: ROOM_BELOW },
  { name: "Interrupt and send, scrolled", mark: {}, items: 12, scroll: 60, target: optionNamed("Interrupt and send"), tries: ROOM_BELOW },
  {
    name: "the message text field, scrolled, with the session waiting for the person",
    mark: { mark: "waiting", wait: { kind: "permission", card: false } },
    items: 12,
    scroll: 60,
    target: (page) => page.all((e) => e.getAttribute("id") === "message-text", "message text field"),
    tries: ROOM_BELOW,
  },
];

for (const place of PLACES) {
  for (const name of BUTTONS) {
    test(`a card arriving with the pointer on ${place.name}: ${name} ${MEANT}`, async (t) => {
      for (const { lines, below } of place.tries) {
        const core = new FakeCore();
        core.tasks = [task("alpha", 0, place.mark)];
        core.items.set("alpha", messages(place.items));
        await withPage(t, core, async (page) => {
          page.layout.below = below;
          await page.select("alpha");
          await page.scrollTo(place.scroll);
          const at = page.middle(place.target(page), ACROSS[name]);
          await page.point(at);

          core.tasks = [task("alpha", 0, PERMISSION)];
          core.cards.set("alpha", card("r1", lines));
          await page.refresh();
          page.button(name);
          const where = `a card of ${lines} lines with ${below} pixels under its buttons ${MEANT}`;
          page.now += AT_ONCE;
          await page.clickAt(at);
          assert.deepEqual(core.answers, [], `${where}, clicked at once`);
          page.now += LATER;
          if (page.find((e) => e.hasClass("permission-card")).length === 1) {
            await page.clickAt(at);
            assert.deepEqual(core.answers, [], `${where}, clicked later without moving the pointer`);
          }
        });
      }
    });
  }
}

// homeCore lists a session that is asking for permission above one with a
// question, both waiting on the person.
function homeCore(): FakeCore {
  const core = new FakeCore();
  core.tasks = [task("asks", 9, PERMISSION), task("other", 1, { mark: "waiting", wait: { kind: "question", card: false } })];
  return core;
}

for (const name of BUTTONS) {
  test(`a card arriving in the home view with the pointer on another session's entry: ${name} ${MEANT}`, async (t) => {
    for (const lines of range(1, 8, 1)) {
      const core = homeCore();
      await withPage(t, core, async (page) => {
        const at = page.middle(page.find((e) => e.hasClass("home-entry"))[1] as FakeElement, ACROSS[name]);
        await page.point(at);
        core.cards.set("asks", card("r1", lines));
        await page.refresh();
        page.button(name);
        page.now += AT_ONCE;
        await page.clickAt(at);
        assert.deepEqual(core.answers, [], `a card of ${lines} lines ${MEANT}, clicked at once`);
        page.now += LATER;
        if (page.find((e) => e.hasClass("home")).length === 1) {
          await page.clickAt(at);
          assert.deepEqual(core.answers, [], `a card of ${lines} lines ${MEANT}, clicked later without moving the pointer`);
        }
      });
    }
  });

  test(`a second click where the home view's first card was: ${name} of the card that moves up ${MEANT}`, async (t) => {
    const core = homeCore();
    core.tasks = [task("asks", 9, PERMISSION), task("other", 1, PERMISSION)];
    core.cards.set("asks", card("r1", 2));
    core.cards.set("other", card("r2", 2));
    await withPage(t, core, async (page) => {
      page.now += LATER;
      const at = page.middle(page.find((e) => e.localName === "button" && e.textContent === name)[0] as FakeElement, ACROSS[name]);
      core.tasks = [task("asks", 9), task("other", 1, PERMISSION)];
      core.cards.delete("asks");
      await page.clickAt(at);
      assert.equal(core.answers.length, 1, "the first card is answered");
      await page.refresh();
      assert.equal(page.find((e) => e.hasClass("permission-card")).length, 1, "the second card is left");
      page.now += AT_ONCE;
      await page.clickAt(at);
      page.now += LATER;
      await page.clickAt(at);
      assert.equal(core.answers.length, 1, `the second card ${MEANT}`);
    });
  });

  for (const view of ["conversation", "home view"]) {
    test(`a key press as a card arrives in the ${view}: ${name} ${MEANT}, and answers a press made later`, async (t) => {
      const core = homeCore();
      await withPage(t, core, async (page) => {
        if (view === "conversation") {
          await page.select("asks");
        }
        core.cards.set("asks", card("r1", 3));
        await page.refresh();
        // Tab, pressed for the control that was next, reached the card's
        // button instead, and Enter follows it.
        page.now += AT_ONCE;
        await page.enter(page.button(name));
        assert.deepEqual(core.answers, [], `the card ${MEANT}`);
        page.now += LATER;
        await page.enter(page.button(name));
        assert.equal(core.answers.length, 1, "the person can still answer from the keyboard");
      });
    });
  }

  test(`a second click where Dismiss was: ${name} ${MEANT}`, async (t) => {
    const kept = new Map<string, string>();
    Reflect.set(globalThis.window, "localStorage", {
      getItem: (k: string) => kept.get(k) ?? null,
      setItem: (k: string, v: string) => void kept.set(k, v),
      removeItem: (k: string) => void kept.delete(k),
    });
    t.after(() => Reflect.deleteProperty(globalThis.window, "localStorage"));
    for (const lines of range(1, 20, 1)) {
      keepWarnings("alpha", { lines: Array.from({ length: lines }, (_, i) => `niwa: warning: number ${i}`), leftOut: 0 });
      const core = new FakeCore();
      core.tasks = [task("alpha", 0, PERMISSION)];
      core.items.set("alpha", messages(12));
      core.cards.set("alpha", card("r1", 3));
      await withPage(t, core, async (page) => {
        await page.select("alpha");
        const at = page.middle(page.button("Dismiss"), ACROSS[name]);
        await page.clickAt(at);
        assert.equal(page.find((e) => e.textContent === "Dismiss").length, 0, "the warnings are gone");
        page.now += AT_ONCE;
        await page.clickAt(at);
        assert.deepEqual(core.answers, [], `the card under ${lines} warnings ${MEANT}, clicked twice`);
        page.now += LATER;
        await page.clickAt(at);
        assert.deepEqual(core.answers, [], `the card under ${lines} warnings ${MEANT}, clicked again later`);
      });
    }
  });

  test(`a click or a key press 650 milliseconds after a card arrives: ${name} ${MEANT}`, async (t) => {
    const core = homeCore();
    await withPage(t, core, async (page) => {
      await page.select("asks");
      core.cards.set("asks", card("r1", 3));
      await page.refresh();
      page.now += 650;
      await page.clickAt(page.middle(page.button(name), ACROSS[name]));
      await page.enter(page.button(name));
      assert.deepEqual(core.answers, [], `the card ${MEANT}`);
    });
  });

  for (const [how, held] of [
    ["a dropped mouse press", 0],
    ["a dropped tap that ends once the card has settled", LATER],
  ] as const) {
    test(`${how} leaves the focus in the message box, so typing on answers nothing: ${name}`, async (t) => {
      const core = homeCore();
      await withPage(t, core, async (page) => {
        await page.select("asks");
        const box = page.all((e) => e.localName === "textarea", "message box");
        Reflect.set(box, "value", "carry");
        await act(async () => {
          box.dispatchEvent(new FakeEvent("input"));
        });
        core.cards.set("asks", card("r1", 3));
        await page.refresh();
        page.now += AT_ONCE;
        const focused = await page.pressThenType(page.button(name), box, held, LATER);
        assert.deepEqual(core.answers, [], `the card ${MEANT}`);
        assert.equal(focused.localName, "textarea", "the press moved the focus");
        assert.equal(Reflect.get(page.all((e) => e.localName === "textarea", "message box"), "value"), "carry on", "a letter was lost");
      });
    });
  }

  test(`the person can still answer ${name} with the pointer, in the conversation and in the home view`, async (t) => {
    for (const view of ["conversation", "home view"]) {
      const core = homeCore();
      await withPage(t, core, async (page) => {
        if (view === "conversation") {
          await page.select("asks");
        }
        core.cards.set("asks", card("r1", 3));
        await page.refresh();
        page.now += 1000;
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.equal(core.answers.length, 1, `a second after it arrived, the ${view}'s card answers`);
        assert.ok(core.answers[0]?.includes(name === "Deny" ? "deny" : "allow"), core.answers[0]);
      });
    }
  });
}

for (const name of BUTTONS) {
  for (const view of ["conversation", "home view"]) {
    test(`a second click as the next request replaces the one just answered in the ${view}: ${name} ${MEANT}`, async (t) => {
      for (const lines of range(1, 8, 1)) {
        const core = homeCore();
        core.cards.set("asks", card("r1", 2));
        await withPage(t, core, async (page) => {
          if (view === "conversation") {
            await page.select("asks");
          }
          page.now += LATER;
          const at = page.middle(page.button(name), ACROSS[name]);
          core.cards.set("asks", card("r2", lines));
          await page.clickAt(at);
          await page.refresh();
          page.now += AT_ONCE;
          await page.clickAt(at);
          page.now += LATER;
          await page.clickAt(at);
          assert.deepEqual(core.answers.map((a) => a.split(" ")[0]), ["r1"], `the next card, of ${lines} lines, ${MEANT}`);
        });
      }
    });
  }

  test(`a card arriving above one already open in the home view: ${name} of either ${MEANT}`, async (t) => {
    for (const lines of range(1, 8, 1)) {
      const core = homeCore();
      core.tasks = [task("asks", 9), task("other", 1, PERMISSION)];
      core.cards.set("other", card("r1", 6));
      await withPage(t, core, async (page) => {
        page.now += LATER;
        const at = page.middle(page.all((e) => e.localName === "pre", "text of the open card"), ACROSS[name]);
        await page.point(at);
        core.tasks = [task("asks", 9, PERMISSION), task("other", 1, PERMISSION)];
        core.cards.set("asks", card("r2", lines));
        await page.refresh();
        assert.equal(page.find((e) => e.hasClass("permission-card")).length, 2, "both cards show");
        page.now += AT_ONCE;
        await page.clickAt(at);
        page.now += LATER;
        await page.clickAt(at);
        assert.deepEqual(core.answers, [], `a card of ${lines} lines above it: neither ${MEANT}`);
      });
    }
  });

  test(`a scroll without the wheel: ${name} ${MEANT}, and the card scrolls on past the pointer`, async (t) => {
    const core = new FakeCore();
    core.tasks = [task("alpha", 0, PERMISSION)];
    core.items.set("alpha", messages(40));
    core.cards.set("alpha", card("r1", 3));
    await withPage(t, core, async (page) => {
      await page.select("alpha");
      await page.scrollTo(60);
      page.now += LATER;
      const top = () => page.layout.rect(page.button(name)).top;
      const from = top();
      const at = { x: ACROSS[name], y: from - 30 };
      await page.point(at);
      for (let by = 10; by <= 100; by += 10) {
        await page.shifted(10);
        assert.equal(top(), from - by, `the button after scrolling ${by} pixels`);
        page.now += AT_ONCE;
        await page.clickAt(at);
        assert.deepEqual(core.answers, [], `scrolled ${by} pixels, the card ${MEANT}`);
      }
    });
  });

  test(`a card that grows by a line with the pointer just under its buttons: ${name} ${MEANT}`, async (t) => {
    const core = new FakeCore();
    core.tasks = [task("alpha", 0, PERMISSION)];
    core.items.set("alpha", messages(12));
    core.cards.set("alpha", card("r1", 3));
    await withPage(t, core, async (page) => {
      await page.select("alpha");
      page.now += LATER;
      const r = page.layout.rect(page.button(name));
      const at = { x: ACROSS[name], y: r.bottom + 5 };
      await page.point(at);
      core.cards.set("alpha", card("r1", 4));
      await page.refresh();
      assert.notEqual(page.layout.rect(page.button(name)).top, r.top, "the button moved");
      page.now += LATER;
      await page.clickAt(at);
      assert.deepEqual(core.answers, [], `the card ${MEANT}`);
    });
  });
}

for (const past of ["the message box in view", "the message box scrolled past"]) {
  test(`a refresh after Show all leaves the card's buttons where they are, with ${past}`, async (t) => {
    const core = new FakeCore();
    core.tasks = [task("alpha", 0, PERMISSION)];
    core.items.set("alpha", messages(40));
    core.cards.set("alpha", { ...card("r1", 3), shortened: true, full_text: card("r1", 18).text });
    await withPage(t, core, async (page) => {
      await page.select("alpha");
      const top = page.layout.rect(page.all((e) => e.hasClass("permission-card"), "card")).top;
      await page.scrollTo(past === "the message box in view" ? 40 : top + 10);
      await page.clickAt(page.middle(page.button("Show all"), ACROSS.Deny));
      const opened = page.layout.rect(page.button("Deny")).top;
      for (let i = 0; i < 2; i++) {
        await page.refresh();
        assert.equal(page.layout.rect(page.button("Deny")).top, opened, "Deny stays where Show all left it");
      }
    });
  });
}

for (const [size, lines] of [
  ["short", 2],
  ["tall", 60],
] as const) {
  for (const scroll of [0, 60, 150]) {
    test(`the message box keeps its place, text and focus as a ${size} card arrives and leaves, scrolled ${scroll}`, async (t) => {
      const core = new FakeCore();
      // At the top nothing can make up for the line a session's header gains
      // as the session stops, which moves the box with or without a card, so
      // there the session has stopped before its card arrives.
      const before = scroll === 0 ? PERMISSION : {};
      core.tasks = [task("alpha", 0, before)];
      core.items.set("alpha", messages(12));
      await withPage(t, core, async (page) => {
        await page.select("alpha");
        await page.scrollTo(scroll);
        const box = page.all((e) => e.getAttribute("id") === "message-text", "message text field");
        Reflect.set(box, "value", "half a sentence");
        await act(async () => {
          box.dispatchEvent(new FakeEvent("input"));
        });
        dom.document.activeElement = box;
        const top = page.layout.rect(box).top;

        const holds = (when: string) => {
          assert.strictEqual(page.all((e) => e.getAttribute("id") === "message-text", "message text field"), box, `the same field ${when}`);
          assert.equal(Reflect.get(box, "value"), "half a sentence", `its text ${when}`);
          assert.strictEqual(dom.document.activeElement, box, `its focus ${when}`);
          assert.equal(page.layout.rect(box).top, top, `its place ${when}`);
        };
        core.tasks = [task("alpha", 0, PERMISSION)];
        core.cards.set("alpha", card("r1", lines));
        await page.refresh();
        page.button("Deny");
        holds("once the card is there");
        core.tasks = [task("alpha", 0, before)];
        core.cards.delete("alpha");
        await page.refresh();
        assert.equal(page.find((e) => e.hasClass("permission-card")).length, 0);
        holds("once the card is gone");
        dom.document.activeElement = dom.document.body;
      });
    });
  }
}

for (const name of BUTTONS) {
  for (const view of ["conversation", "home view"]) {
    // opened shows the first card after the page opened, whose text takes
    // a line more until its font is there.
    const opened = async (t: TestContext, rest: (page: Page) => Promise<Point | null>, body: (page: Page, core: FakeCore, at: Point | null) => Promise<void>) => {
      const core = homeCore();
      await withPage(t, core, async (page) => {
        page.layout.wrapped = 1;
        if (view === "conversation") {
          await page.select("asks");
        }
        core.cards.set("asks", card("r1", 3));
        await page.refresh();
        await body(page, core, await rest(page));
      });
    };
    const nowhere = async () => null;

    test(`a card whose text wraps differently once its font is there, in the ${view}: ${name} ${MEANT}`, async (t) => {
      for (const into of [1, 3, 6, 11]) {
        await opened(
          t,
          async (page) => {
            // Where the button comes once the text takes a line less.
            const at = { x: ACROSS[name], y: page.layout.rect(page.button(name)).top - 20 + into };
            await page.point(at);
            return at;
          },
          async (page, core, at) => {
            assert.ok(at !== null);
            page.now += LATER;
            // The first fonts to load change nothing here, the next ones do.
            await page.fontsArrive(1);
            page.now += LATER;
            const text = page.all((e) => e.localName === "pre", "text of the card");
            const before = page.layout.height(text);
            await page.fontsArrive();
            assert.equal(page.layout.height(text), before - 20, "the text takes a line less");
            page.now += AT_ONCE;
            await page.clickAt(at);
            assert.deepEqual(core.answers, [], `the pointer ${into} pixels inside, clicked at once`);
            page.now += LATER;
            await page.clickAt(at);
            assert.deepEqual(core.answers, [], `the pointer ${into} pixels inside, clicked later without moving the pointer`);
          },
        );
      }
    });

    test(`a card its fonts moved, in the ${view}: ${name} takes a deliberate click right after the page's next change`, async (t) => {
      await opened(t, nowhere, async (page, core) => {
        page.now += AT_ONCE;
        await page.fontsArrive();
        const was = page.layout.rect(page.button(name)).top;
        core.tasks = core.tasks.map((e) => (e.id === "other" ? { ...e, name: "renamed" } : e));
        await page.refresh();
        assert.equal(page.layout.rect(page.button(name)).top, was, "the change moves nothing");
        page.now += 150;
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.equal(core.answers.length, 1, "the card hadn't moved since its fonts came");
      });
    });

    test(`a card its fonts moved, and that moves again later, in the ${view}: ${name} takes no click for 700 milliseconds`, async (t) => {
      await opened(t, nowhere, async (page, core) => {
        page.now += LATER;
        await page.fontsArrive();
        page.now += 650;
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.deepEqual(core.answers, [], "moved by the fonts");
        core.cards.set("asks", card("r1", 5));
        await page.refresh();
        page.now += 650;
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.deepEqual(core.answers, [], "moved by a longer text");
        page.now += 100;
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.equal(core.answers.length, 1, "750 milliseconds after the move it answers");
      });
    });

    test(`a card that moves 100 milliseconds after it opened, while it waits after its fonts, in the ${view}: ${name} takes no click for 700 milliseconds more`, async (t) => {
      await opened(t, nowhere, async (page, core) => {
        page.now += AT_ONCE;
        await page.fontsArrive();
        core.cards.set("asks", card("r1", 5));
        const was = page.layout.rect(page.button(name)).top;
        await page.refresh(100 - AT_ONCE);
        assert.notEqual(page.layout.rect(page.button(name)).top, was, "the longer text moves the button");
        // The fonts' own wait is over by then.
        page.now += 690;
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.deepEqual(core.answers, [], "690 milliseconds after the move");
        page.now += 60;
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.equal(core.answers.length, 1, "750 milliseconds after the move it answers");
      });
    });

    test(`fonts that move nothing, in the ${view}: ${name} takes a deliberate click at once`, async (t) => {
      await opened(t, nowhere, async (page, core) => {
        page.now += LATER;
        await page.fontsArrive();
        page.now += LATER;
        await page.fontsArrive();
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.equal(core.answers.length, 1);
      });
    });
  }
}

// question is one with choices options, one line each.
function question(choices: number): Question {
  const options = Array.from({ length: choices }, (_, i) => ({ label: `Choice ${i}`, description: "" }));
  return { id: "q1", raised_at: "2026-11-30T10:05:00Z", questions: [{ header: "", text: "Which one?", multiple: false, options }] };
}

const ASKS = { mark: "waiting", wait: { kind: "question", card: false } } as const;

// Where the pointer rests across: over Send answer, or over Dismiss. A choice
// is under both.
const SIDES = [ACROSS["Allow once"], ACROSS.Deny];

// pickAt clicks at p and, as a browser does for a label whose click nobody
// cancelled, then clicks the radio in it.
async function pickAt(page: Page, p: Point): Promise<void> {
  const label = page.layout.hit(p.x, p.y);
  // A click the guard drops never gets as far as the document.
  let cancelled = true;
  const see = (e: Event) => {
    cancelled = e.defaultPrevented;
  };
  dom.document.addEventListener("click", see as never);
  await page.clickAt(p);
  dom.document.removeEventListener("click", see as never);
  const radio = label.localName === "label" ? elements(label).find((e) => e.localName === "input") : undefined;
  if (radio !== undefined && !cancelled) {
    await act(async () => {
      Reflect.set(radio, "checked", true);
      radio.dispatchEvent(new FakeEvent("click", { timeStamp: page.now }));
    });
  }
}

// untouched says nothing was sent and nothing is chosen, which would turn Send
// answer on.
function untouched(core: FakeCore, page: Page, where: string): void {
  assert.deepEqual(core.answers.filter((a) => a.startsWith("q1")), [], `${where}: nothing is sent`);
  assert.equal(page.button("Send answer").hasAttribute("disabled"), true, `${where}: nothing is chosen`);
}

// A question is taller than a permission card's few lines, so its controls also
// land where the next messages' links were.
const MORE_LINKS = range(1, 4, 1).map(
  (n): Place => ({ name: `the link in message ${n + 1} from the top`, mark: {}, items: 12, scroll: 0, target: (page) => page.find((e) => e.localName === "a")[n] as FakeElement, tries: [] }),
);

for (const place of [...PLACES, ...MORE_LINKS]) {
  test(`a question arriving with the pointer on ${place.name}: it ${MEANT}`, async (t) => {
    for (const x of SIDES) {
      for (const choices of range(1, 8, 1)) {
        const core = new FakeCore();
        core.tasks = [task("alpha", 0, place.mark)];
        core.items.set("alpha", messages(place.items));
        await withPage(t, core, async (page) => {
          await page.select("alpha");
          await page.scrollTo(place.scroll);
          const at = page.middle(place.target(page), x);
          await page.point(at);
          core.tasks = [task("alpha", 0, ASKS)];
          core.questions.set("alpha", question(choices));
          await page.refresh();
          const where = `a question with ${choices} choices, the pointer at ${x}`;
          page.now += AT_ONCE;
          await pickAt(page, at);
          untouched(core, page, `${where}, clicked at once`);
          page.now += LATER;
          await pickAt(page, at);
          untouched(core, page, `${where}, clicked later without moving the pointer`);
        });
      }
    }
  });
}

for (const name of BUTTONS) {
  test(`a second click on ${name} as the question under the card moves up into its place: the question ${MEANT}`, async (t) => {
    for (const lines of range(1, 16, 1)) {
      const core = new FakeCore();
      core.tasks = [task("alpha", 0, PERMISSION)];
      core.items.set("alpha", messages(1));
      core.cards.set("alpha", card("r1", lines));
      core.questions.set("alpha", question(5));
      await withPage(t, core, async (page) => {
        await page.select("alpha");
        const at = page.middle(page.button(name), ACROSS[name]);
        core.cards.delete("alpha");
        await page.clickAt(at);
        assert.equal(core.answers.length, 1, "the permission request is answered");
        await page.refresh();
        assert.equal(page.find((e) => e.hasClass("permission-card")).length, 0, "its card is gone");
        const where = `the question that was under a card of ${lines} lines`;
        page.now += AT_ONCE;
        await pickAt(page, at);
        untouched(core, page, `${where}, clicked at once`);
        page.now += LATER;
        await pickAt(page, at);
        untouched(core, page, `${where}, clicked later without moving the pointer`);
      });
    }
  });
}

test("a click or a key press 650 milliseconds after a question arrives or moves does nothing, and a later one answers it", async (t) => {
  const core = homeCore();
  await withPage(t, core, async (page) => {
    await page.select("other");
    core.questions.set("other", question(2));
    await page.refresh();
    const dismiss = () => page.button("Dismiss");
    const early = async (when: string) => {
      page.now += 650;
      await page.clickAt(page.middle(dismiss(), ACROSS.Deny));
      await page.enter(dismiss());
      untouched(core, page, when);
    };
    await early("just arrived");
    page.now += LATER;
    core.tasks = [task("asks", 9, PERMISSION), task("other", 1, PERMISSION)];
    core.cards.set("other", card("r1", 3));
    const before = page.layout.rect(dismiss()).top;
    await page.refresh();
    assert.notEqual(page.layout.rect(dismiss()).top, before, "the card above moved it");
    await early("just moved");
    page.now += LATER;
    await pickAt(page, page.middle(page.all((e) => e.localName === "label" && e.textContent === "Choice 1", "Choice 1"), 50));
    await page.clickAt(page.middle(page.button("Send answer"), ACROSS["Allow once"]));
    assert.deepEqual(core.answers, ['q1 {"answer":"choose","picks":[{"question":0,"options":[1],"text":""}]}']);
  });
});

for (const [how, held] of [
  ["a dropped mouse press", 0],
  ["a dropped tap that ends once the question has settled", LATER],
] as const) {
  for (const name of ["Dismiss", "Choice 0"]) {
    test(`${how} on a question's ${name} leaves the focus in the message box, so typing on answers nothing`, async (t) => {
      const core = homeCore();
      await withPage(t, core, async (page) => {
        await page.select("other");
        const box = page.all((e) => e.getAttribute("id") === "message-text", "message text field");
        Reflect.set(box, "value", "carry");
        await act(async () => {
          box.dispatchEvent(new FakeEvent("input"));
        });
        core.questions.set("other", question(2));
        await page.refresh();
        page.now += AT_ONCE;
        const pressed = page.all((e) => (e.localName === "button" || e.localName === "label") && e.textContent === name, name);
        const focused = await page.pressThenType(pressed, box, held, LATER);
        untouched(core, page, name);
        assert.ok(focused === box, "the press moved the focus");
        assert.equal(Reflect.get(page.all((e) => e.getAttribute("id") === "message-text", "message text field"), "value"), "carry on", "a letter was lost");
      });
    });
  }
}

test("typing in a question's own answer goes on as a permission card arrives above it, and no letter is lost", async (t) => {
  const core = homeCore();
  await withPage(t, core, async (page) => {
    await page.select("other");
    core.questions.set("other", question(2));
    await page.refresh();
    page.now += LATER;
    const field = page.all((e) => e.localName === "textarea" && e.getAttribute("id") !== "message-text", "own answer");
    Reflect.set(field, "value", "carry");
    await act(async () => {
      field.dispatchEvent(new FakeEvent("input"));
    });
    core.tasks = [task("asks", 9, PERMISSION), task("other", 1, PERMISSION)];
    core.cards.set("other", card("r1", 3));
    await page.refresh();
    page.now += AT_ONCE;
    const focused = await page.pressThenType(page.button("Dismiss"), field, 0, AT_ONCE);
    assert.ok(focused === field, "the press moved the focus");
    assert.deepEqual(core.answers, []);
    const now = page.all((e) => e.localName === "textarea" && e.getAttribute("id") !== "message-text", "own answer");
    assert.ok(now === field, "it's still the same field");
    assert.equal(Reflect.get(now, "value"), "carry on");
  });
});

// asked opens a conversation with a question of four choices, long enough to
// scroll, and gives its radios.
async function asked(t: TestContext, body: (page: Page, core: FakeCore, radios: FakeElement[]) => Promise<void>): Promise<void> {
  const core = homeCore();
  core.items.set("other", messages(40));
  await withPage(t, core, async (page) => {
    await page.select("other");
    core.questions.set("other", question(4));
    await page.refresh();
    const radios = elements(page.all((e) => e.hasClass("question-card"), "question"))
      .filter((e) => e.localName === "input")
      // The last one is the own answer.
      .slice(0, 4);
    assert.equal(radios.length, 4);
    await body(page, core, radios);
  });
}

// sent presses Enter on Send answer and gives the choices that were sent.
async function sent(page: Page, core: FakeCore): Promise<number[]> {
  await page.enter(page.button("Send answer"));
  const answer = core.answers.find((a) => a.startsWith("q1 "));
  assert.ok(answer !== undefined, "the answer is sent");
  return (JSON.parse(answer.slice(3)) as { picks: { options: number[] }[] }).picks[0]?.options ?? [];
}

test("arrow keys that scroll the page keep choosing what they move to, however soon the next one comes", async (t) => {
  await asked(t, async (page, core, radios) => {
    page.now += LATER;
    let at = radios[0] as FakeElement;
    for (const next of radios.slice(1)) {
      at = await page.move("ArrowDown", at, next, 40);
      page.now += 300;
    }
    assert.ok(at === radios[3], "three presses move the focus three times");
    page.now += LATER;
    assert.deepEqual(await sent(page, core), [3], "what's sent is the choice that has the focus");
  });
});

for (const [what, happens] of [
  ["the question has just come", async () => {}],
  [
    "a card above has just moved the question",
    async (page: Page, core: FakeCore) => {
      core.tasks = [task("asks", 9, PERMISSION), task("other", 1, PERMISSION)];
      core.cards.set("other", card("r1", 3));
      await page.refresh();
    },
  ],
  ["a scroll that no key in the question made has just moved it", (page: Page) => page.shifted(40)],
  [
    "a card above has just moved the question, while the last arrow key's scroll was still fresh",
    async (page: Page, core: FakeCore, radios: FakeElement[]) => {
      await page.move("ArrowDown", radios[0] as FakeElement, radios[1] as FakeElement, 40);
      core.tasks = [task("asks", 9, PERMISSION), task("other", 1, PERMISSION)];
      core.cards.set("other", card("r1", 3));
      await page.refresh(100);
    },
  ],
] as [string, (page: Page, core: FakeCore, radios: FakeElement[]) => Promise<void>][]) {
  test(`an arrow key pressed as ${what} moves neither the focus nor the choice`, async (t) => {
    await asked(t, async (page, core, radios) => {
      const [, second, third] = radios as [FakeElement, FakeElement, FakeElement, FakeElement];
      const arrives = what === "the question has just come";
      if (!arrives) {
        page.now += LATER;
        await page.move("ArrowDown", radios[0] as FakeElement, second, 0);
        page.now += LATER;
      }
      await happens(page, core, radios);
      for (const later of [AT_ONCE, 600]) {
        page.now += later;
        assert.ok((await page.move("ArrowDown", second, third, 40)) === second, `the focus stays, ${later} milliseconds on`);
      }
      if (!arrives) {
        page.now += LATER;
        assert.deepEqual(await sent(page, core), [1], "the choice stays");
        return;
      }
      page.now += LATER;
      assert.ok((await page.move("ArrowDown", second, third, 40)) === third, "a later press moves it");
      page.now += LATER;
      assert.deepEqual(await sent(page, core), [2]);
    });
  });
}

test("an arrow key held down moves the focus and the choice once, together", async (t) => {
  await asked(t, async (page, core, radios) => {
    page.now += LATER;
    let at = await page.move("ArrowDown", radios[0] as FakeElement, radios[1] as FakeElement, 0);
    for (const next of radios.slice(2)) {
      page.now += 40;
      at = await page.move("ArrowDown", at, next, 0, true);
    }
    assert.ok(at === radios[1], "the focus");
    page.now += LATER;
    assert.deepEqual(await sent(page, core), [1], "the choice");
  });
});

test("a click after an arrow key's scroll still waits for the question to settle", async (t) => {
  await asked(t, async (page, core, radios) => {
    page.now += LATER;
    await page.move("ArrowDown", radios[0] as FakeElement, radios[1] as FakeElement, 40);
    page.now += 300;
    const at = page.middle(page.button("Dismiss"), ACROSS.Deny);
    await page.clickAt(at);
    assert.deepEqual(core.answers, [], "300 milliseconds after the scroll");
    page.now += LATER;
    await page.clickAt(at);
    assert.equal(core.answers.length, 1);
  });
});

for (const key of ["Enter", " "] as const) {
  test(`${key === " " ? "Space" : key} on Send answer soon after an arrow key's scroll does nothing, and a later Enter sends`, async (t) => {
    await asked(t, async (page, core, radios) => {
      page.now += LATER;
      await page.move("ArrowDown", radios[0] as FakeElement, radios[1] as FakeElement, 40);
      page.now += 300;
      await page.strike(key, page.button("Send answer"));
      assert.deepEqual(core.answers, [], "300 milliseconds after the scroll");
      page.now += LATER;
      assert.deepEqual(await sent(page, core), [1]);
    });
  });
}

for (const [when, wait] of [
  ["a settled question", LATER],
  ["a question that has just come", 400],
] as const) {
  test(`a click or a key press soon after Tab scrolled ${when} does nothing, though the wheel turned just before the Tab`, async (t) => {
    for (const press of ["click", "Enter", " "] as const) {
      await asked(t, async (page, core) => {
        page.now += wait;
        await page.scrollTo(20);
        page.now += 100;
        const to = page.button("Dismiss");
        await page.move("Tab", page.button("Send answer"), to, 40);
        const answer = () => (press === "click" ? page.clickAt(page.middle(to, ACROSS.Deny)) : page.strike(press, to));
        page.now += 300;
        await answer();
        assert.deepEqual(core.answers, [], `${press}, 300 milliseconds after the scroll`);
        page.now += LATER;
        await answer();
        assert.equal(core.answers.length, 1, `${press}, later`);
      });
    }
  });
}

// A key that scrolls the page makes a permission card settle again, wherever
// the focus is, so a Space meant to scroll on allows nothing.
for (const name of BUTTONS) {
  const other = name === "Deny" ? "Allow once" : "Deny";

  const withSettled = async (t: TestContext, body: (page: Page, core: FakeCore) => Promise<void>) => {
    const core = homeCore();
    core.items.set("asks", messages(40));
    core.cards.set("asks", card("r1", 3));
    await withPage(t, core, async (page) => {
      await page.select("asks");
      page.now += LATER;
      await body(page, core);
    });
  };

  for (const key of ["PageDown", "ArrowDown", "Tab"]) {
    const scrolls = (page: Page) => page.move(key, page.button(key === "Tab" ? other : name), page.button(name), 40);

    test(`${key} scrolls a settled permission card, then Enter and Space on ${name}: the card ${MEANT}, and answers a later one`, async (t) => {
      await withSettled(t, async (page, core) => {
        await scrolls(page);
        for (const press of ["Enter", " "] as const) {
          page.now += 300;
          await page.strike(press, page.button(name));
          assert.deepEqual(core.answers, [], `"${press}" within 700 milliseconds`);
        }
        page.now += LATER;
        await page.strike("Enter", page.button(name));
        assert.equal(core.answers.length, 1);
      });
    });

    test(`${key} scrolls a permission card as another request or a longer text comes, then Enter and Space on ${name}: the card ${MEANT}`, async (t) => {
      for (const next of [card("r2", 5), card("r1", 5)]) {
        await withSettled(t, async (page, core) => {
          await scrolls(page);
          core.cards.set("asks", next);
          await page.refresh(500);
          // The scroll's own wait is over by the first of these.
          for (const press of ["Enter", " "] as const) {
            page.now += 300;
            await page.strike(press, page.button(name));
            assert.deepEqual(core.answers, [], `"${press}" within 700 milliseconds of ${next.id}`);
          }
        });
      }
    });
  }

  test(`Enter or Space held down since before the focus came to ${name} on a permission card answers nothing`, async (t) => {
    for (const press of ["Enter", " "] as const) {
      await withSettled(t, async (page, core) => {
        for (let i = 0; i < 30; i++) {
          page.now += 40;
          await page.strike(press, page.button(name), true);
        }
        assert.deepEqual(core.answers, [], `"${press}"`);
      });
    }
  });
}

test("the room left above a question goes once it's answered and gone", async (t) => {
  const core = homeCore();
  await withPage(t, core, async (page) => {
    await page.select("other");
    core.questions.set("other", question(2));
    await page.refresh();
    page.now += LATER;
    await page.clickAt(page.middle(page.button("Dismiss"), ACROSS.Deny));
    assert.equal(core.answers.length, 1);
    core.questions.delete("other");
    await page.refresh();
    const left = page.all((e) => e.hasClass("question-done"), "sentence that's left");
    assert.ok(left.parentNode instanceof FakeElement && left.parentNode.hasClass("question-over"));
  });
});

test("a conversation keeps the item being read, not the message box, until a question or a card shows", async (t) => {
  const core = homeCore();
  core.items.set("alpha", messages(12));
  core.tasks = [task("alpha", 0)];
  await withPage(t, core, async (page) => {
    await page.select("alpha");
    await page.scrollTo(60);
    const read = () => page.layout.rect(page.all((e) => e.getAttribute("data-item") === "m11", "item")).top;
    const before = read();
    core.items.set("alpha", messages(13));
    await page.refresh();
    assert.equal(read(), before);
  });
});

// The keys that scroll the page, each with how far: Tab by bringing the next
// button into view, the others by themselves.
const SCROLLING_KEYS = [
  ["Tab", 120],
  ["PageDown", 60],
  ["ArrowDown", 40],
  ["ArrowUp", -40],
  ["End", 120],
] as const;

for (const name of BUTTONS) {
  // scrolled shows a settled card in a long conversation, part of the way down.
  const scrolled = async (t: TestContext, body: (page: Page, core: FakeCore) => Promise<void>) => {
    const core = new FakeCore();
    core.tasks = [task("alpha", 0, PERMISSION)];
    core.items.set("alpha", messages(40));
    core.cards.set("alpha", card("r1", 30));
    await withPage(t, core, async (page) => {
      await page.select("alpha");
      await page.scrollTo(200);
      page.now += LATER;
      await body(page, core);
    });
  };

  test(`the wheel, then a key that scrolls, on the card or not, with the wheel coasting on or not: ${name} takes no click, Enter or Space for 700 ms, and then does`, async (t) => {
    for (const [key, by] of SCROLLING_KEYS) {
      for (const [where, coasting] of [
        ["the card", false],
        ["the card", true],
        ["elsewhere", false],
        ["elsewhere", true],
      ] as const) {
        for (const how of ["click", "Enter", " "]) {
          await scrolled(t, async (page, core) => {
            const answer = async () => {
              const el = page.button(name);
              if (how === "click") {
                await page.clickAt(page.middle(el, ACROSS[name]));
              } else {
                await page.type(el, how);
              }
            };
            const what = `${key} pressed on ${where}${coasting ? " as the wheel coasts on" : ""}, then ${how === " " ? "Space" : how}`;
            await page.scrollTo(210);
            page.now += 150;
            await page.keydown(where === "the card" ? page.button(name) : dom.document.body, key);
            page.now += 8;
            if (coasting) {
              await page.coast();
            }
            page.now += 8;
            await page.shifted(by);
            for (const wait of [300, 399]) {
              page.now += wait;
              await answer();
              assert.deepEqual(core.answers, [], what);
            }
            page.now += 1;
            await answer();
            assert.equal(core.answers.length, 1, `${what}, 700 ms on`);
          });
        }
      }
    }
  });

  test(`the wheel alone: ${name} takes a click right after it`, async (t) => {
    await scrolled(t, async (page, core) => {
      // A key pressed before the wheel turned has no part in its scroll.
      await page.keydown(dom.document.body, "PageDown");
      page.now += LATER;
      await page.scrollTo(260);
      page.now += AT_ONCE;
      await page.clickAt(page.middle(page.button(name), ACROSS[name]));
      assert.equal(core.answers.length, 1);
    });
  });
}

for (const name of ["Send answer", "Dismiss"] as const) {
  test(`the wheel, then a key that scrolls, on a question or not, with the wheel coasting on or not: ${name} takes no click, Enter or Space for 700 ms, and then does`, async (t) => {
    // The first two, since the permission card tries them all on the same guard.
    for (const [key, by] of SCROLLING_KEYS.slice(0, 2)) {
      for (const onCard of [true, false]) {
        for (const coasting of [true, false]) {
          for (const how of ["click", "Enter", " "]) {
            await asked(t, async (page, core, radios) => {
              page.now += LATER;
              await page.scrollTo(200);
              page.now += LATER;
              await pickAt(page, page.middle(radios[1]?.parentNode as FakeElement, 50));
              const answer = async () => {
                const el = page.button(name);
                if (how === "click") {
                  await page.clickAt(page.middle(el, name === "Dismiss" ? ACROSS.Deny : ACROSS["Allow once"]));
                } else {
                  await page.type(el, how);
                }
              };
              const what = `${key} pressed on ${onCard ? "the question" : "the page"}${coasting ? " as the wheel coasts on" : ""}, then ${how === " " ? "Space" : how}`;
              await page.scrollTo(210);
              page.now += 150;
              await page.keydown(onCard ? page.button(name) : dom.document.body, key);
              page.now += 8;
              if (coasting) {
                await page.coast();
              }
              page.now += 8;
              await page.shifted(by);
              for (const wait of [300, 399]) {
                page.now += wait;
                await answer();
                assert.deepEqual(core.answers, [], what);
              }
              page.now += 1;
              await answer();
              assert.equal(core.answers.length, 1, `${what}, 700 ms on`);
            });
          }
        }
      }
    }
  });
}
