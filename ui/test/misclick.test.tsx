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
import { readFileSync } from "node:fs";
import { test, type TestContext } from "node:test";
import { act, type ComponentProps } from "react";
import { readStylesheet, type CssNode } from "../scripts/css.mjs";
import { keepWarnings, type Fetch } from "../src/api";
import { App, POLL_MS } from "../src/App";
import type { Card, Held, Item, Need, Question, TaskEntry } from "../src/types";
import { elements, FakeElement, FakeEvent, FakeNode, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
Reflect.set(dom.document, "oninput", null);
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

// The page looks at what's around a card through these two, which the fake
// DOM has no other need of.
Object.defineProperty(FakeElement.prototype, "parentElement", {
  configurable: true,
  get(this: FakeElement) {
    return this.parentNode instanceof FakeElement ? this.parentNode : null;
  },
});
Object.defineProperty(FakeElement.prototype, "children", {
  configurable: true,
  get(this: FakeElement) {
    return this.childNodes.filter((c) => c instanceof FakeElement);
  },
});

// FakeResizeObserver tells of the elements whose height changed since it last
// did, as a browser does between laying a frame out and drawing it. Only
// Page.frame makes a frame.
class FakeResizeObserver {
  static readonly all = new Set<FakeResizeObserver>();
  private readonly sizes = new Map<FakeElement, number | undefined>();

  constructor(private readonly callback: () => void) {
    FakeResizeObserver.all.add(this);
  }

  observe(el: FakeElement): void {
    this.sizes.set(el, undefined);
  }

  disconnect(): void {
    this.sizes.clear();
    FakeResizeObserver.all.delete(this);
  }

  look(layout: Layout): void {
    let told = false;
    for (const [el, was] of this.sizes) {
      const { top, bottom } = layout.rect(el);
      if (bottom - top !== was) {
        this.sizes.set(el, bottom - top);
        told = true;
      }
    }
    if (told) {
      this.callback();
    }
  }
}
Reflect.set(globalThis, "ResizeObserver", FakeResizeObserver);

// The fake window takes no listeners; this gives it the ones for a resize.
const resizes = new EventTarget();
for (const how of ["addEventListener", "removeEventListener"] as const) {
  Reflect.set(dom.window, how, (type: string, fn: () => void) => {
    if (type === "resize") {
      resizes[how](type, fn);
    }
  });
}

const WS = "/work/ws";
const VIEW_HEIGHT = 900;
// STRIP is the height of the strip over a low window's lower edge.
const STRIP = 40;
const MEANT = "takes nothing that was meant for what was there before";
// AT_ONCE is a click or a key press already on its way as the page changes,
// and LATER one the person makes after seeing it.
const AT_ONCE = 30;
const LATER = 5000;
// SETTLED is the first moment a card that has just appeared or moved takes a
// press again.
const SETTLED = 700;

type ButtonName = "Allow once" | "Deny";
const BUTTONS: ButtonName[] = ["Allow once", "Deny"];

// Where Layout puts the two buttons of a card, across.
const ACROSS: Record<ButtonName, number> = { "Allow once": 50, Deny: 158 };

// STACK is how far a card's second button is under the first, when they stand
// one over the other: a button and the gap.
const STACK = 38;

interface Rect {
  top: number;
  bottom: number;
  left: number;
  right: number;
}

const BLOCKS = new Set(["main", "section", "div", "header", "form", "fieldset", "ul", "ol", "li", "p", "pre", "h1", "h2", "h3", "label", "legend", "textarea", "button", "aside"]);
const LEAVES: Record<string, number> = { textarea: 60, button: 30, label: 24 };
// HEAD is the height of a conversation's header, its two lines in their padding.
const HEAD = 63;

// Layout stacks the main area's blocks, one under the other, in a region
// scrolled as a browser scrolls it: scrollTop stays between 0 and the end of
// what the region holds, so a page that gets shorter is scrolled back. The
// region is the main area, or a conversation's column when one shows: the
// conversation takes the height the main area has left, the column what the
// conversation's top and the message box leave of that, and what the column
// holds stands at its lower end when it's shorter. A
// card's two buttons sit side by side, a question's Send answer and Dismiss
// where Allow once and Deny do. below is the room under a card's buttons,
// and wrapped how many more lines a card's text takes while the page's fonts
// aren't there yet, or in a narrower window. noticed is how much taller than
// one line the "Started" notice is, and aside how far to the right of their
// places a card's buttons are. stacked is a column so narrow that a card's
// second button stands under the first. taller is how many pixels an element gained in
// height with no change to what's in it. under is the height of what stands
// under the cards in a conversation's column, as a question does under a
// permission card: without it the column's end is right under the last card's
// buttons, and no scroll leaves them in view. What stands under the column gets
// a line shorter for each line a text takes more, so the lower edge the buttons
// keep to moves as far as buttons do on a page that keeps to its top. low is a
// low window, view pixels high, where the conversation scrolls as one, the message
// box included, and the button to the newest end stands on a strip over the whole
// lower edge.
class Layout {
  under = 0;
  below = 16;
  wrapped = 0;
  noticed = 0;
  aside = 0;
  stacked = false;
  // lidEnd is the right end of the button to the newest end, which stands over the
  // column's lower edge, clear of a card's buttons unless a test moves it.
  lidEnd = 800;
  low = false;
  view = VIEW_HEIGHT;
  readonly taller = new Map<FakeElement, number>();
  private readonly at = new Map<FakeElement, number>();
  // worked is what one question about a place has worked out so far. A height is
  // asked for many times on the way, by what's in the box and by what's around it.
  private worked: { heights: Map<FakeElement, number>; rects: Map<FakeElement, Rect> } | null = null;

  constructor(readonly main: FakeElement) {
    const layout = this;
    this.scrolls(main);
    Reflect.set(globalThis, "getComputedStyle", (el: FakeElement) => ({
      overflowY: layout.low && !el.hasClass("conversation") ? "visible" : "auto",
      scrollPaddingBottom: layout.low ? `${STRIP}px` : "auto",
    }));
    const measured = (get: (el: FakeElement) => unknown) => ({
      configurable: true,
      get(this: FakeElement) {
        return get(this);
      },
    });
    Object.defineProperties(FakeElement.prototype, {
      getBoundingClientRect: {
        configurable: true,
        value(this: FakeElement) {
          void layout.region;
          return layout.rect(this);
        },
      },
      clientHeight: measured((el) => layout.shown(el)),
      // A narrower window stacks a card's buttons. Lines that wrap don't change
      // the width here: the page would keep the item being read, or a card, in
      // its place then, and the cases that wrap lines are about a card that moves.
      clientWidth: measured(() => (layout.stacked ? 600 : 800)),
      scrollHeight: measured((el) => Math.max(layout.shown(el), layout.held(el))),
    });
  }

  remove(): void {
    Reflect.deleteProperty(globalThis, "getComputedStyle");
    for (const name of ["getBoundingClientRect", "clientHeight", "clientWidth", "scrollHeight"]) {
      Reflect.deleteProperty(FakeElement.prototype, name);
    }
  }

  // region is what scrolls.
  get region(): FakeElement {
    const column = elements(this.main).find((e) => e.hasClass("conversation-column"));
    if (column === undefined) {
      return this.main;
    }
    const whole = elements(this.main).find((e) => e.hasClass("conversation")) as FakeElement;
    for (const el of [column, whole]) {
      if (!this.at.has(el)) {
        this.scrolls(el);
      }
    }
    return this.low ? whole : column;
  }

  // seen is where what can be seen of the region ends.
  get seen(): number {
    return this.rect(this.region).bottom - (this.low ? STRIP : 0);
  }

  // newest is how far the region is scrolled with its newest end in view: the
  // top of the Waiting screen, and in a conversation the last card at the column's
  // lower edge.
  get newest(): number {
    const { region } = this;
    if (this.low && region !== this.main) {
      const foot = this.blocks(region).find((e) => e.hasClass("conversation-foot")) as FakeElement;
      return Math.max(0, this.held(region) - this.height(foot) - this.shown(region) - this.under);
    }
    return region === this.main ? 0 : Math.max(0, this.held(region) - this.shown(region) - this.under);
  }

  private scrolls(el: FakeElement): void {
    this.at.set(el, el.scrollTop);
    const within = (v: number) => Math.max(0, Math.min(v, this.held(el) - this.shown(el)));
    Object.defineProperty(el, "scrollTop", {
      configurable: true,
      get: () => {
        const now = within(this.at.get(el) ?? 0);
        this.at.set(el, now);
        return now;
      },
      set: (v: number) => {
        this.at.set(el, within(v));
      },
    });
  }

  // shown is the height an element takes on the screen, and held that of what
  // it holds.
  private shown(el: FakeElement): number {
    const { top, bottom } = this.rect(el);
    return bottom - top;
  }

  private held(el: FakeElement): number {
    // A low window's conversation has room for the strip after the box.
    const strip = this.low && el.hasClass("conversation") ? STRIP : 0;
    return this.blocks(el).reduce((sum, c) => sum + this.height(c), strip);
  }

  // left is the height a box of a set height has left for one of its blocks.
  private left(box: FakeElement, height: number, el: FakeElement): number {
    return Math.max(100, height - this.blocks(box).reduce((sum, c) => sum + (c === el ? 0 : this.height(c)), 0));
  }

  // over is the height of the setup band, which stands above the region and
  // takes its room.
  private over(): number {
    return elements(this.main.parentNode as FakeElement).some((e) => e.hasClass("setup-band")) ? 40 : 0;
  }

  private blocks(el: FakeElement): FakeElement[] {
    return el.childNodes.filter((c): c is FakeElement => c instanceof FakeElement && BLOCKS.has(c.localName));
  }

  // once works out what's asked of an element, or gives what the same question has
  // worked out already. Nothing is kept for the next question, before which the
  // page or a test can have changed anything.
  private once<K extends "heights" | "rects", V>(kind: K, el: FakeElement, work: () => V): V {
    const first = this.worked === null;
    this.worked ??= { heights: new Map(), rects: new Map() };
    const known = this.worked[kind] as Map<FakeElement, unknown>;
    try {
      if (!known.has(el)) {
        known.set(el, work());
      }
      return known.get(el) as V;
    } finally {
      if (first) {
        this.worked = null;
      }
    }
  }

  height(el: FakeElement): number {
    return this.once("heights", el, () => this.heightOf(el));
  }

  private heightOf(el: FakeElement): number {
    if (el.hasAttribute("hidden")) {
      return 0;
    }
    const leaf = LEAVES[el.localName];
    if (leaf !== undefined) {
      return leaf;
    }
    if (el.hasClass("conversation-head")) {
      return HEAD;
    }
    if (el.hasClass("conversation") && el.parentNode === this.main) {
      return this.left(this.main, this.view - this.over(), el);
    }
    if (this.low && (el.hasClass("conversation-view") || el.hasClass("conversation-column"))) {
      // A short conversation's column takes up the room that's left.
      const view = el.hasClass("conversation-view") ? el : (el.parentNode as FakeElement);
      const section = view.parentNode as FakeElement;
      const others = this.blocks(section).reduce((sum, c) => sum + (c === view ? 0 : this.height(c)), STRIP);
      return Math.max(this.held(el), this.height(section) - others);
    }
    if (el.hasClass("conversation-view")) {
      const box = el.parentNode as FakeElement;
      return this.left(box, this.height(box), el);
    }
    if (el.hasClass("conversation-column")) {
      return this.height(el.parentNode as FakeElement);
    }
    // The button to the newest end lies over the column.
    if (el.hasClass("to-newest")) {
      return 0;
    }
    // The room the page leaves over or under a card is an empty box of a set
    // height.
    if (el.childNodes.length === 0 && el.localName === "div") {
      return Number.parseFloat(el.style.height ?? "") || 0;
    }
    if (el.localName === "pre") {
      return 20 * (el.textContent.split("\n").length + this.wrapped);
    }
    if (el.hasClass("actions") || el.hasClass("question-actions")) {
      return this.stacked ? 30 + STACK * (this.blocks(el).length - 1) : 30;
    }
    if (el.parentNode === this.main && el.textContent.startsWith("Started.")) {
      return 24 + this.noticed;
    }
    if (el.hasClass("held-when")) {
      return 30;
    }
    const inside = this.blocks(el);
    const own = inside.length === 0 ? 24 : inside.reduce((sum, c) => sum + this.height(c), 0);
    const more = el.hasClass("permission-card") ? this.below : el.hasClass("conversation-flow") ? this.under : el.hasClass("conversation-foot") ? -20 * this.wrapped : 0;
    return own + more + (this.taller.get(el) ?? 0);
  }

  rect(el: FakeElement): Rect {
    return this.once("rects", el, () => this.rectOf(el));
  }

  private rectOf(el: FakeElement): Rect {
    if (el === this.main) {
      return { top: this.over(), bottom: this.view, left: 0, right: 800 };
    }
    const parent = el.parentNode;
    if (!(parent instanceof FakeElement) || !this.main.contains(el)) {
      return { top: -9999, bottom: -9999, left: -9999, right: -9999 };
    }
    const outer = this.rect(parent);
    // The held message's buttons stand where a card's do, across, with the words
    // before them out of the way.
    if (parent.hasClass("held-buttons")) {
      const left = el.textContent === "Withdraw" ? 108 : 0;
      return { ...outer, left, right: left + 100 };
    }
    if (parent.hasClass("held-when")) {
      return el.localName === "p" ? { ...outer, left: 300 } : { ...outer, right: 300 };
    }
    if (!BLOCKS.has(el.localName)) {
      return outer;
    }
    if (el.hasClass("to-newest")) {
      return this.low ? { ...outer, top: outer.bottom - STRIP } : { ...outer, top: outer.bottom - 8, bottom: outer.bottom - 8 };
    }
    if (parent.hasClass("to-newest")) {
      const width = el.textContent === "Newest messages" ? 152 : 129;
      const top = this.low ? outer.top + 4 : outer.top - 32;
      return { top, bottom: top + 32, left: this.lidEnd - width, right: this.lidEnd };
    }
    const siblings = this.blocks(parent);
    if (parent.hasClass("actions") || parent.hasClass("question-actions")) {
      const nth = siblings.indexOf(el);
      const left = (this.stacked ? 0 : 108 * nth) + this.aside;
      const top = outer.top + (this.stacked ? STACK * nth : 0);
      return { top, bottom: top + 30, left, right: left + 100 };
    }
    let top = outer.top;
    if (this.at.has(parent)) {
      top += parent.hasClass("conversation-column") ? Math.max(0, outer.bottom - outer.top - this.held(parent)) : 0;
      top -= parent.scrollTop;
    }
    for (const s of siblings.slice(0, siblings.indexOf(el))) {
      top += this.height(s);
    }
    return { top, bottom: top + this.height(el), left: outer.left, right: outer.right };
  }

  // hit is the innermost element at a point.
  hit(x: number, y: number): FakeElement {
    let found = this.main;
    for (;;) {
      // The button to the newest end lies over all else in the region, and on a low
      // window its strip does.
      const strip = this.low && found.hasClass("conversation") ? this.blocks(found).find((e) => e.hasClass("to-newest")) : undefined;
      if (strip !== undefined && y >= this.rect(strip).top) {
        found = strip;
      }
      const lid = found.hasClass("conversation-column") || found === strip ? elements(found).find((e) => e.localName === "button" && (e.parentNode as FakeElement).hasClass("to-newest")) : undefined;
      const over = lid === undefined ? undefined : this.rect(lid);
      if (lid !== undefined && over !== undefined && x >= over.left && x < over.right && y >= over.top && y < over.bottom) {
        return lid;
      }
      const next = found.childNodes.find((c): c is FakeElement => {
        if (!(c instanceof FakeElement) || c.hasAttribute("hidden") || (!BLOCKS.has(c.localName) && c.localName !== "a" && !c.hasClass("held-buttons"))) {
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
  // sent are the messages the page posted, each with how it should go.
  sent: string[] = [];
  workspaces: unknown = {};
  // starts is the session a start gives, listed from then on.
  starts: TaskEntry | null = null;

  readonly fetch: Fetch = async (input, init) => {
    if ((init?.method ?? "GET") === "POST" && input.includes("/requests/")) {
      this.answers.push(`${input.split("/").pop() ?? ""} ${String(init?.body)}`);
      return reply(200, { applied: true });
    }
    if (init?.method === "POST" && input.endsWith("/messages")) {
      this.sent.push(String(init.body));
      return reply(200, { result: "held", declined: [] });
    }
    // A held message, sent at once or taken back.
    if (init?.method === "DELETE" || (init?.method === "POST" && input.endsWith("/send"))) {
      this.sent.push([init.method, input, init.body].filter((part) => part !== undefined).join(" "));
      return reply(200, init.method === "DELETE" ? { text: "" } : { result: "held", reason: "waiting", declined: [] });
    }
    if (input === "/api/tasks" && init?.method === "POST" && this.starts !== null) {
      this.tasks = [...this.tasks, this.starts];
      return reply(200, { result: "started", id: this.starts.id });
    }
    if (input === "/api/workspaces") {
      return reply(200, this.workspaces);
    }
    if (input === "/api/tasks") {
      return reply(200, { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: this.tasks });
    }
    if (input.startsWith("/api/lineage?root=")) {
      return reply(200, { schema: "bunki.lineage/v1", workspace_root: WS, status: "ok", links: [] });
    }
    const m = /^\/api\/tasks\/([^/]+)\/conversation(?:\?questions=1)?$/.exec(input);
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
    assert.ok(y > 0 && y < this.layout.view, `${el.localName} is in view, not at ${y}`);
    return { x, y };
  }

  async send(target: FakeNode, types: string[], init: ConstructorParameters<typeof FakeEvent>[1]): Promise<void> {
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

  // scrollTo turns the wheel until the region is by pixels further down than
  // its newest end, and turned turns it by pixels.
  async scrollTo(by: number): Promise<void> {
    await this.turned(this.layout.newest + by - this.layout.region.scrollTop);
  }

  async turned(by: number): Promise<void> {
    this.layout.region.scrollTop += by;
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

  // frame is the browser laying out and drawing what there is now, with no
  // change to the page's elements before it.
  async frame(): Promise<void> {
    await act(async () => {
      for (const o of FakeResizeObserver.all) {
        o.look(this.layout);
      }
    });
    await settle();
  }

  // resize is the window resized so that a card's text takes wrapped lines
  // more.
  async resize(wrapped: number): Promise<void> {
    this.layout.wrapped = wrapped;
    await act(async () => {
      resizes.dispatchEvent(new Event("resize"));
    });
    await settle();
  }

  // down is a mouse press at a point, not let go of: it brings the focus to
  // the button it lands on, unless that's refused.
  async down(p: Point): Promise<FakeElement> {
    const el = this.layout.hit(p.x, p.y);
    const init = { clientX: p.x, clientY: p.y };
    await this.send(el, ["pointermove", "pointerdown"], init);
    const event = new FakeEvent("mousedown", { timeStamp: this.now, ...init });
    await act(async () => {
      el.dispatchEvent(event);
    });
    if (!event.defaultPrevented) {
      dom.document.activeElement = el.localName === "button" || el.localName === "textarea" ? el : dom.document.body;
    }
    return el;
  }

  // second is the mouse's second button pressed at a point while its first is
  // held. The browser says so with a mousedown and no pointerdown.
  async second(p: Point): Promise<void> {
    const el = this.layout.hit(p.x, p.y);
    const event = new FakeEvent("mousedown", { timeStamp: this.now, clientX: p.x, clientY: p.y, buttons: 3 });
    await act(async () => {
      el.dispatchEvent(event);
    });
    if (!event.defaultPrevented) {
      dom.document.activeElement = el;
    }
    await settle();
  }

  // hover moves a pointer to a point with no button down, or with buttons.
  async hover(p: Point, buttons = 0, pointerId = 1): Promise<void> {
    await this.send(this.layout.hit(p.x, p.y), ["pointermove"], { clientX: p.x, clientY: p.y, buttons, pointerId });
  }

  // up lets go of it over the element it went down on, which is a click.
  async up(on: FakeElement): Promise<void> {
    await this.send(on, ["pointerup", "click"], {});
  }

  // space types a space in whatever has the focus, which presses a button.
  async space(): Promise<void> {
    const el = dom.document.activeElement;
    await this.send(el, el.localName === "button" ? ["keydown", "keyup", "click"] : ["keydown", "keyup"], { key: " " });
  }

  // tap is a finger down and up at once. The browser says the pointer has
  // left the page as the finger does, and only then sends the click. Chrome
  // gives all of it to a button less than 16 pixels from the finger when
  // there's none under it; here, the nearest.
  async tap(p: Point): Promise<void> {
    const el = this.layout.hit(p.x, p.y);
    const [by] = this.find((e) => e.localName === "button")
      .map((e) => {
        const at = this.layout.rect(e);
        const across = Math.max(at.left - p.x, p.x - at.right, 0);
        const down = Math.max(at.top - p.y, p.y - at.bottom, 0);
        return { e, reached: Math.max(across, down) < 16, away: Math.hypot(across, down) };
      })
      .filter((b) => b.reached)
      .sort((a, b) => a.away - b.away);
    const on = el.localName === "button" ? el : (by?.e ?? el);
    await act(async () => {
      for (const [target, type] of [
        [on, "pointerdown"],
        [on, "pointerup"],
        [dom.document.documentElement, "pointerleave"],
        [on, "mousedown"],
        [on, "click"],
      ] as const) {
        const event = new FakeEvent(type, { timeStamp: this.now, clientX: p.x, clientY: p.y });
        Reflect.set(event, "pointerType", "touch");
        target.dispatchEvent(event);
      }
    });
    await settle();
  }

  // room is the room the card has above it or, at a conversation's end, under
  // it: the page's only card, or the one that holds the element given.
  room(within?: FakeElement): number {
    const of = (e: FakeElement) => within === undefined || (e.parentNode as FakeElement).contains(within);
    const under = this.find((e) => e.hasClass("card-room-below") && of(e));
    return [this.all((e) => e.hasClass("card-room") && of(e), "room above the card"), ...under].reduce((sum, e) => sum + this.layout.height(e), 0);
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

  // midway opens a conversation and scrolls it so that something is left under
  // what waits on the person. The page then keeps what's being read in place,
  // and a card that gets taller moves its buttons down, as on the Waiting screen.
  async midway(id: string): Promise<void> {
    this.layout.under = 400;
    await this.select(id);
    await this.scrollTo(100);
  }

  async select(id: string): Promise<void> {
    const row = this.find((e) => e.localName === "button" && e.childNodes.some((c) => c instanceof FakeElement && c.hasClass("task-name") && c.textContent === id))[0];
    assert.ok(row, `the rail lists ${id}`);
    await this.press(row);
    this.now += LATER;
  }

  // show opens one of the two places a card shows in.
  async show(view: string): Promise<void> {
    if (view === "conversation") {
      return this.select("asks");
    }
    assert.equal(view, "Waiting screen");
    await this.press(this.all((e) => e.hasClass("rail-waiting"), "count"));
    this.all((e) => e.hasClass("waiting-screen"), view);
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

async function withPage(t: TestContext, core: FakeCore, body: (page: Page) => Promise<void>, needs?: (id: string) => Need[] | undefined, props: Partial<ComponentProps<typeof App>> = {}): Promise<void> {
  if (!prepared.has(t)) {
    prepared.add(t);
    t.mock.timers.enable({ apis: ["setInterval"] });
    t.mock.method(performance, "now", () => current?.now ?? 10_000);
  }
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(<App fetchFn={withNeeds(core.fetch, needs)} {...props} />);
  });
  await settle();
  const page = new Page(t, container);
  current = page;
  // A card may be there already, from before the layout was.
  await page.frame();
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
  // typed is what the message box holds by then.
  typed?: string;
  // tries are the cards that arrive there: their lines, and the room under
  // their buttons.
  tries: { lines: number; below: number }[];
}

// inBox is a button of the message box, by its class.
function inBox(name: string): (page: Page) => FakeElement {
  return (page) => page.all((e) => e.localName === "button" && e.hasClass(name), name);
}

// linkFrom is the link in the message n above the newest.
const linkFrom = (n: number) => (page: Page) => page.find((e) => e.localName === "a").at(-1 - n) as FakeElement;
const NEWEST_LINK = linkFrom(0);
const SHORT_CARDS = range(1, 8, 1).map((lines) => ({ lines, below: 16 }));
const ROOM_BELOW = range(0, 240, 20).map((below) => ({ lines: 4, below }));

// A card arrives at the conversation's end here, where its buttons stand at the
// column's lower edge whatever its height: none of them comes under the pointer
// in these places, with or without the guard. IN_THE_WAY has the places where
// one does.
const PLACES: Place[] = [
  { name: "a link in the newest message, short conversation", mark: {}, items: 1, scroll: 0, target: NEWEST_LINK, tries: SHORT_CARDS },
  { name: "a link in the newest message, long conversation", mark: {}, items: 12, scroll: 0, target: NEWEST_LINK, tries: SHORT_CARDS },
  { name: "the arrow that sends", mark: {}, items: 12, scroll: 0, target: inBox("message-send"), typed: "carry on", tries: ROOM_BELOW },
  {
    name: "the message text field, with the session waiting for the person",
    mark: { mark: "waiting", wait: { kind: "permission", card: false } },
    items: 12,
    scroll: 0,
    target: (page) => page.all((e) => e.getAttribute("id") === "message-text", "message text field"),
    tries: ROOM_BELOW,
  },
];

// Here the room under a card's buttons brings them up to the pointer.
const IN_THE_WAY: Place[] = [1, 2].map((n) => ({ name: `the link in message ${n + 1} from the newest`, mark: {}, items: 12, scroll: 0, target: linkFrom(n), tries: ROOM_BELOW }));

for (const place of PLACES) {
  for (const name of BUTTONS) {
    test(`a card arriving at the end with the pointer on ${place.name}: ${name} doesn't come there and ${MEANT}`, async (t) => {
      await arrives(t, place, name);
    });
  }
}

for (const place of IN_THE_WAY) {
  for (const name of BUTTONS) {
    test(`a card whose buttons would come under the pointer on ${place.name}: ${name} ${MEANT}`, async (t) => {
      await arrives(t, place, name);
    });
  }
}

// fill types a text into the message box, if there's one to type.
async function fill(page: Page, text: string | undefined): Promise<void> {
  if (text === undefined) {
    return;
  }
  const field = page.all((e) => e.getAttribute("id") === "message-text", "message text field");
  Reflect.set(field, "value", text);
  await act(async () => {
    field.dispatchEvent(new FakeEvent("input"));
  });
  page.now += LATER;
}

async function arrives(t: TestContext, place: Place, name: ButtonName): Promise<void> {
  for (const { lines, below } of place.tries) {
    const core = new FakeCore();
    core.tasks = [task("alpha", 0, place.mark)];
    core.items.set("alpha", messages(place.items));
    await withPage(t, core, async (page) => {
      page.layout.below = below;
      await page.select("alpha");
      await page.scrollTo(place.scroll);
      await fill(page, place.typed);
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
}

// waitingCore lists a session that is asking for permission above one with a
// question, both waiting on the person.
function waitingCore(): FakeCore {
  const core = new FakeCore();
  core.tasks = [task("asks", 9, PERMISSION), task("other", 1, { mark: "waiting", wait: { kind: "question", card: false } })];
  return core;
}

// longAgo is a question asks put long before any request, so its card is above
// the other's.
const longAgo = (id: string): Need[] =>
  id !== "asks" ? [] : [{ identity: "q1", need_kind: "ask", text: "Which one?", shortened: false, notify_text: "Which one?", choices: [], age_seconds: 1e8, raised_by: { name: "anchor-asks", task_id: "asks" } }];

// On the Waiting screen, which scrolls whole and has no conversation, a request
// that arrives in the first card moves the one under it down.
for (const name of BUTTONS) {
  test(`a card arriving at the top of the Waiting screen with the pointer on another card's button: ${name} of either ${MEANT}`, async (t) => {
    for (const lines of range(1, 8, 1)) {
      const core = waitingCore();
      core.tasks = [task("asks", 9, PERMISSION), task("other", 1, PERMISSION)];
      core.cards.set("other", card("r1", 6));
      await withPage(t, core, async (page) => {
        await page.press(page.all((e) => e.hasClass("rail-waiting"), "count"));
        page.now += LATER;
        page.all((e) => e.hasClass("waiting-screen"), "Waiting screen");
        const button = page.button(name);
        const at = page.middle(button, ACROSS[name]);
        await page.point(at);
        core.cards.set("asks", card("r2", lines));
        await page.refresh();
        assert.equal(page.find((e) => e.hasClass("permission-card")).length, 2, "both cards show");
        assert.ok(page.layout.rect(button).top > at.y, "the card that was there moved down");
        page.now += AT_ONCE;
        await page.clickAt(at);
        page.now += LATER;
        await page.clickAt(at);
        assert.deepEqual(core.answers, [], `a card of ${lines} lines above it`);
      }, longAgo);
    }
  });
}

for (const name of BUTTONS) {
  test(`a card arriving on the Waiting screen with the pointer on another session's name: ${name} ${MEANT}`, async (t) => {
    for (const lines of range(1, 8, 1)) {
      const core = waitingCore();
      await withPage(t, core, async (page) => {
        await page.show("Waiting screen");
        const at = page.middle(page.find((e) => e.hasClass("waiting-card-heading"))[1] as FakeElement, ACROSS[name]);
        await page.point(at);
        core.cards.set("asks", card("r1", lines));
        await page.refresh();
        page.button(name);
        page.now += AT_ONCE;
        await page.clickAt(at);
        assert.deepEqual(core.answers, [], `a card of ${lines} lines ${MEANT}, clicked at once`);
        page.now += LATER;
        if (page.find((e) => e.hasClass("waiting-screen")).length === 1) {
          await page.clickAt(at);
          assert.deepEqual(core.answers, [], `a card of ${lines} lines ${MEANT}, clicked later without moving the pointer`);
        }
      }, longAgo);
    }
  });

  test(`a second click where the Waiting screen's first card was: ${name} of the card that moves up ${MEANT}`, async (t) => {
    const core = waitingCore();
    core.tasks = [task("asks", 9, PERMISSION), task("other", 1, PERMISSION)];
    core.cards.set("asks", card("r1", 2));
    core.cards.set("other", card("r2", 2));
    await withPage(t, core, async (page) => {
      await page.show("Waiting screen");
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

  test(`a card arriving above others with the pointer on a button further down: ${name} ${MEANT}`, async (t) => {
    for (const lines of range(1, 8, 1)) {
      const core = waitingCore();
      core.tasks = [task("asks", 9, PERMISSION), task("other", 5, PERMISSION), task("last", 1, PERMISSION)];
      core.cards.set("other", card("r2", 2));
      core.cards.set("last", card("r3", 2));
      await withPage(t, core, async (page) => {
        await page.show("Waiting screen");
        const buttons = () => page.find((e) => e.localName === "button" && e.textContent === name);
        assert.equal(buttons().length, 2);
        page.now += LATER;
        const at = page.middle(buttons()[1] as FakeElement, ACROSS[name]);
        await page.point(at);
        core.cards.set("asks", card("r1", lines));
        await page.refresh();
        assert.equal(buttons().length, 3, "the new card is there");
        page.now += AT_ONCE;
        await page.clickAt(at);
        assert.deepEqual(core.answers, [], `with a card of ${lines} lines arrived, no card's ${name} ${MEANT}, clicked at once`);
      }, longAgo);
    }
  });

  for (const view of ["conversation", "Waiting screen"]) {
    test(`a key press as a card arrives in the ${view}: ${name} ${MEANT}, and answers a press made later`, async (t) => {
      const core = waitingCore();
      await withPage(t, core, async (page) => {
        await page.show(view);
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
    const core = waitingCore();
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
      const core = waitingCore();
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

  test(`the person can still answer ${name} with the pointer, in the conversation and on the Waiting screen`, async (t) => {
    for (const view of ["conversation", "Waiting screen"]) {
      const core = waitingCore();
      await withPage(t, core, async (page) => {
        await page.show(view);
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
  for (const view of ["conversation", "Waiting screen"]) {
    test(`a second click as the next request replaces the one just answered in the ${view}: ${name} ${MEANT}`, async (t) => {
      for (const lines of range(1, 8, 1)) {
        const core = waitingCore();
        core.cards.set("asks", card("r1", 2));
        await withPage(t, core, async (page) => {
          await page.show(view);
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

  test(`a card arriving above one already open on the Waiting screen: ${name} of either ${MEANT}`, async (t) => {
    for (const lines of range(1, 8, 1)) {
      const core = waitingCore();
      core.tasks = [task("asks", 9), task("other", 1, PERMISSION)];
      core.cards.set("other", card("r1", 6));
      await withPage(t, core, async (page) => {
        await page.show("Waiting screen");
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
      }, longAgo);
    }
  });

  test(`a scroll without the wheel: ${name} ${MEANT}, and the card scrolls on past the pointer`, async (t) => {
    const core = new FakeCore();
    core.tasks = [task("alpha", 0, PERMISSION)];
    core.items.set("alpha", messages(40));
    core.cards.set("alpha", card("r1", 3));
    await withPage(t, core, async (page) => {
      page.layout.under = 400;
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
      await page.midway("alpha");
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

for (const past of ["the card's buttons in view", "the view at the conversation's end"]) {
  test(`a refresh after Show all leaves the card's buttons where they are, with ${past}`, async (t) => {
    const core = new FakeCore();
    core.tasks = [task("alpha", 0, PERMISSION)];
    core.items.set("alpha", messages(40));
    core.cards.set("alpha", { ...card("r1", 3), shortened: true, full_text: card("r1", 18).text });
    await withPage(t, core, async (page) => {
      await page.select("alpha");
      const top = page.layout.rect(page.all((e) => e.hasClass("permission-card"), "card")).top;
      await page.scrollTo(past === "the card's buttons in view" ? -5 : top + 10);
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
  for (const up of [0, 60, 150]) {
    test(`the message box keeps its place, text and focus as a ${size} card arrives and leaves, scrolled up by ${up}`, async (t) => {
      const core = new FakeCore();
      core.tasks = [task("alpha", 0)];
      core.items.set("alpha", messages(12));
      await withPage(t, core, async (page) => {
        await page.select("alpha");
        await page.scrollTo(-up);
        const box = page.all((e) => e.getAttribute("id") === "message-text", "message text field");
        Reflect.set(box, "value", "half a sentence");
        await act(async () => {
          box.dispatchEvent(new FakeEvent("input"));
        });
        dom.document.activeElement = box;
        const top = page.layout.rect(box).top;

        const holds = (when: string) => {
          assert.ok(page.all((e) => e.getAttribute("id") === "message-text", "message text field") === box, `the same field ${when}`);
          assert.equal(Reflect.get(box, "value"), "half a sentence", `its text ${when}`);
          assert.ok(dom.document.activeElement === box, `its focus ${when}`);
          assert.equal(page.layout.rect(box).top, top, `its place ${when}`);
        };
        core.tasks = [task("alpha", 0, PERMISSION)];
        core.cards.set("alpha", card("r1", lines));
        await page.refresh();
        page.button("Deny");
        holds("once the card is there");
        core.tasks = [task("alpha", 0)];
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
  for (const view of ["conversation", "Waiting screen"]) {
    // opened shows the first card after the page opened, whose text takes
    // a line more until its font is there.
    const opened = async (t: TestContext, rest: (page: Page) => Promise<Point | null>, body: (page: Page, core: FakeCore, at: Point | null) => Promise<void>) => {
      const core = waitingCore();
      core.items.set("asks", messages(12));
      await withPage(t, core, async (page) => {
        page.layout.wrapped = 1;
        if (view === "conversation") {
          await page.midway("asks");
        } else {
          await page.show(view);
        }
        core.cards.set("asks", card("r1", 3));
        await page.refresh();
        if (view === "conversation") {
          await page.scrollTo(100);
        }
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

// withFocus gives the fake elements a focus that moves, for one test.
function withFocus(t: TestContext): void {
  const proto = FakeElement.prototype;
  const { focus, blur } = proto;
  proto.focus = function () {
    dom.document.activeElement = this;
  };
  proto.blur = function () {
    if (dom.document.activeElement === this) {
      dom.document.activeElement = dom.document.body;
    }
  };
  t.after(() => {
    Object.assign(proto, { focus, blur });
    dom.document.activeElement = dom.document.body;
  });
}

// strikeFocused presses a key in whatever has the focus, which a browser turns
// into a click on a button.
async function strikeFocused(page: Page, key: string): Promise<void> {
  const el = dom.document.activeElement as FakeElement;
  if (el.localName === "button") {
    await page.type(el, key);
  } else {
    await page.keydown(el, key);
  }
}

const STILL = "under a still pointer, takes nothing";

for (const view of ["conversation", "Waiting screen"]) {
  // resting shows a settled card and leaves a finger, or a mouse, at x, by
  // pixels under the top of its buttons.
  const resting = async (t: TestContext, x: number, by: number, body: (page: Page, core: FakeCore, at: Point) => Promise<void>, pointerType = "touch") => {
    const core = waitingCore();
    core.items.set("asks", messages(12));
    core.cards.set("asks", card("r1", 3));
    await withPage(t, core, async (page) => {
      if (view === "conversation") {
        await page.midway("asks");
      } else {
        await page.show(view);
      }
      await page.frame();
      page.now += LATER;
      const at = { x, y: page.layout.rect(page.button("Deny")).top + by };
      const event = new FakeEvent("pointermove", { timeStamp: page.now, clientX: at.x, clientY: at.y });
      Reflect.set(event, "pointerType", pointerType);
      await act(async () => {
        page.layout.hit(at.x, at.y).dispatchEvent(event);
      });
      await body(page, core, at);
    });
  };

  test(`a card that moves sideways in the ${view}: Deny, brought to where a finger was on Allow once, takes nothing`, async (t) => {
    await resting(t, 50, 15, async (page, core, at) => {
      page.layout.aside = -60;
      await page.resize(0);
      page.now += LATER;
      await page.tap(at);
      assert.deepEqual(core.answers, []);
    });
  });

  test(`a card that moves down and sideways in the ${view}: Deny, brought near where a finger was on Allow once, takes nothing`, async (t) => {
    await resting(t, 50, 5, async (page, core, at) => {
      page.layout.aside = -57;
      await page.resize(1);
      page.now += LATER;
      await page.tap(at);
      assert.deepEqual(core.answers, []);
    });
  });

  for (const [where, x, aside] of [
    ["on Allow once", 95, -10],
    ["on Deny", 110, 6],
    ["already there", 104, 0],
  ] as const) {
    test(`a card in the ${view} that moves so that a mouse ${where} rests between the two buttons gets room, and a click there answers nothing`, async (t) => {
      await resting(
        t,
        x,
        15,
        async (page, core, at) => {
          page.layout.aside = aside;
          // Down a little, so that it moved however far aside it went.
          await page.resize(0.25);
          assert.ok(page.room() > 0, "room above the card");
          page.now += LATER;
          await page.clickAt(at);
          assert.deepEqual(core.answers, []);
        },
        "mouse",
      );
    });
  }

  for (const [kind, clear] of [
    ["mouse", 8],
    ["touch", 24],
  ] as const) {
    test(`a card in the ${view} that moves to ${clear} pixels from a ${kind} pointer gets room, one pixel further off none`, async (t) => {
      for (const off of [clear, clear + 1]) {
        for (const [side, by, lines] of [
          ["above", -20 - off, -1],
          ["under", 50 + off, 1],
        ] as const) {
          await resting(
            t,
            50,
            by,
            async (page, _core, at) => {
              const before = page.layout.rect(page.button("Deny")).top;
              await page.resize(lines);
              const { top } = page.layout.rect(page.button("Deny"));
              if (off > clear) {
                assert.equal(page.room(), 0, `${off} pixels ${side} the buttons`);
                assert.equal(top - before, 20 * lines, "the card moved");
              } else {
                assert.ok(page.room() > 0, `${off} pixels ${side} the buttons`);
                assert.equal(top - at.y, clear + 1, "the buttons start just clear of the pointer");
              }
            },
            kind,
          );
        }
      }
    });
  }

  test(`the room above a card in the ${view} goes when the card moves to where it needs none`, async (t) => {
    await resting(
      t,
      50,
      39,
      async (page) => {
        await page.resize(1);
        assert.ok(page.room() > 0, "room above the card");
        // Without the room, the buttons now end 9 pixels above the pointer.
        await page.resize(0);
        assert.equal(page.room(), 0);
      },
      "mouse",
    );
  });

  test(`the room above a card in the ${view} stays once the mouse has left the page, though the card moves again`, async (t) => {
    await resting(
      t,
      50,
      35,
      async (page) => {
        await page.resize(1);
        const room = page.room();
        assert.ok(room > 0, "room above the card");
        await page.send(dom.document.documentElement, ["pointerleave"], {});
        await page.resize(2);
        assert.equal(page.room(), room);
      },
      "mouse",
    );
  });

  test(`a card that moves a little under a finger on Deny in the ${view} gets no room, though Allow once is near`, async (t) => {
    await resting(t, 115, 25, async (page) => {
      await page.resize(1);
      assert.equal(page.room(), 0);
    });
  });
}

for (const name of BUTTONS) {
  for (const view of ["conversation", "Waiting screen"]) {
    // settled shows a card of three lines, long there, with the pointer resting
    // by pixels under the top of the button.
    const settled = async (t: TestContext, by: number, body: (page: Page, core: FakeCore, at: Point) => Promise<void>) => {
      const core = waitingCore();
      core.items.set("asks", messages(40));
      core.cards.set("asks", card("r1", 3));
      await withPage(t, core, async (page) => {
        await page.show(view);
        await page.frame();
        page.now += LATER;
        const at = { x: ACROSS[name], y: page.layout.rect(page.button(name)).top + by };
        await page.point(at);
        await body(page, core, at);
      });
    };
    // still clicks at a point without moving the pointer, soon and late.
    const still = async (page: Page, core: FakeCore, at: Point, what: string) => {
      page.now += AT_ONCE;
      await page.clickAt(at);
      page.now += LATER;
      await page.clickAt(at);
      assert.deepEqual(core.answers, [], `${what} brought ${name} ${STILL}`);
    };

    test(`a window resize that moves a settled card in the ${view}: ${name} ${STILL}, and answers 700 ms on`, async (t) => {
      await settled(t, 35, async (page, core, at) => {
        await page.resize(1);
        await still(page, core, at, "a resize");
        await page.resize(4);
        page.now += SETTLED - 1;
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.deepEqual(core.answers, [], "699 ms after the resize");
        page.now += 1;
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.equal(core.answers.length, 1, "700 ms after it");
      });
    });

    test(`a font that arrives before the last one and moves a card in the ${view}: ${name} ${STILL}`, async (t) => {
      await settled(t, 35, async (page, core, at) => {
        page.layout.wrapped = 1;
        await page.frame();
        await still(page, core, at, "one font of several");
      });
    });

    test(`a font that moved a card in the ${view} takes a deliberate click 700 ms on, before the last font is there: ${name}`, async (t) => {
      await settled(t, 35, async (page, core) => {
        page.layout.wrapped = 1;
        await page.frame();
        page.now += SETTLED;
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.equal(core.answers.length, 1);
      });
    });

    test(`a font that moves a card in the ${view} as the person scrolls: ${name} ${STILL}`, async (t) => {
      await settled(t, 35, async (page, core, at) => {
        page.layout.wrapped = 1;
        await page.scrollTo(4);
        await page.frame();
        await page.fontsArrive(1);
        await still(page, core, at, "a font as the wheel turned");
      });
    });

    // The Waiting screen here is too short to scroll that far.
    if (view === "conversation") {
      test(`a scroll that makes up for a font above the buttons: ${name} takes a deliberate click at once`, async (t) => {
        await settled(t, 15, async (page, core) => {
          page.layout.under = 400;
          await page.scrollTo(100);
          page.now += LATER;
          const at = page.middle(page.button(name), ACROSS[name]);
          await page.point(at);
          const { top } = page.layout.rect(page.button(name));
          page.layout.wrapped = 1;
          await page.shifted(20);
          await page.frame();
          assert.equal(page.layout.rect(page.button(name)).top, top, "the button stays where it was");
          await page.clickAt(at);
          assert.equal(core.answers.length, 1);
        });
      });
    }

    test(`a click before the page has drawn what moved a card in the ${view}: ${name} ${STILL}`, async (t) => {
      await settled(t, 35, async (page, core, at) => {
        page.layout.wrapped = 1;
        await still(page, core, at, "a move not drawn yet");
      });
    });

    test(`a card that something moves in mid-press in the ${view}: ${name} takes neither the press nor a space typed later`, async (t) => {
      withFocus(t);
      await settled(t, 15, async (page, core) => {
        for (const from of ["textarea", "button"]) {
          const field = dom.document.createElement(from);
          dom.document.activeElement = field;
          const on = await page.down(page.middle(page.button(name), ACROSS[name]));
          assert.ok(on === page.button(name), "the press reached the button");
          assert.ok(dom.document.activeElement === on, "the press brought the focus to the button");
          await page.resize(page.layout.wrapped + 1);
          page.now += LATER;
          await page.up(on);
          assert.ok(dom.document.activeElement === (from === "textarea" ? field : dom.document.body), `the focus, once in a ${from}`);
          await page.space();
          assert.deepEqual(core.answers, [], "moved in mid-press");
        }
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.equal(core.answers.length, 1, "the next press answers");
      });
    });

    test(`a press that ended before a card moves in the ${view}: focus that Tab then brings to ${name} stays`, async (t) => {
      withFocus(t);
      await settled(t, 15, async (page, core) => {
        const field = dom.document.createElement("textarea");
        dom.document.activeElement = field;
        await page.resize(1);
        const el = page.button(name);
        // Too early, so it answers nothing.
        await page.up(await page.down(page.middle(el, ACROSS[name])));
        assert.deepEqual(core.answers, []);
        assert.ok(dom.document.activeElement === field, "the focus stays in the field");
        el.focus();
        page.now += LATER;
        await page.resize(2);
        assert.ok(dom.document.activeElement === el, "the focus stays on the button");
      });
    });

    for (const [what, happens] of [
      ["the mouse moves with its button still down", (page: Page, at: Point) => page.hover(at, 1)],
      ["another pointer moves with no button down", (page: Page, at: Point) => page.hover(at, 0, 2)],
      // The keys go to the page's body here. A browser sends a key to the
      // button that has the focus.
      [
        "Tab with Ctrl, Alt or Meta held",
        async (page: Page) => {
          for (const held of ["ctrlKey", "altKey", "metaKey"]) {
            await page.send(dom.document.body, ["keydown"], { key: "Tab", [held]: true });
          }
        },
      ],
    ] as const) {
      test(`${what} in mid-press, before a card moves in the ${view}: ${name} still drops the press and gives the focus back`, async (t) => {
        withFocus(t);
        await settled(t, 15, async (page, core) => {
          const field = dom.document.createElement("textarea");
          dom.document.activeElement = field;
          const at = page.middle(page.button(name), ACROSS[name]);
          const on = await page.down(at);
          await happens(page, at);
          await page.resize(1);
          assert.ok(dom.document.activeElement === field, "the focus goes back to the field");
          page.now += LATER;
          await page.up(on);
          assert.deepEqual(core.answers, []);
        });
      });
    }

    // The release is left out here; nobody has shown a browser losing one.
    for (const [then, moves] of [
      ["Tab alone", false],
      ["Tab with Shift held", false],
      ["the mouse moved with no button down", true],
    ] as const) {
      test(`a press that never ends, then ${then}, in the ${view}: focus that then comes to ${name} stays as the card moves`, async (t) => {
        withFocus(t);
        await settled(t, 15, async (page, core) => {
          dom.document.activeElement = dom.document.createElement("textarea");
          const text = page.middle(page.all((e) => e.localName === "pre", "text of the card"), ACROSS[name]);
          await page.down(text);
          const el = page.button(name);
          if (moves) {
            await page.hover(text);
          } else {
            await page.send(dom.document.body, ["keydown"], { key: "Tab", shiftKey: then === "Tab with Shift held" });
          }
          el.focus();
          await page.resize(1);
          assert.ok(dom.document.activeElement === el, "the focus stays on the button");
          page.now += LATER;
          await page.space();
          assert.equal(core.answers.length, 1, "a space pressed later answers");
        });
      });
    }

    // A press stays as early as it was, whatever else is pressed while it's
    // held. Each case moves the card at least once in between. A key goes to
    // what has the focus, but Tab to the body: the field here is on no page.
    const shift = (page: Page) => page.send(dom.document.activeElement, ["keydown", "keyup"], { key: "Shift" });
    for (const [held, what, happens] of [
      [
        "mouse",
        "a key pressed and let go before the card moves",
        async (page: Page) => {
          await shift(page);
          await page.resize(1);
        },
      ],
      [
        "mouse",
        "Tab pressed and let go on it before the card moves",
        async (page: Page, el: FakeElement) => {
          await page.send(el, ["keydown", "keyup"], { key: "Tab" });
          await page.resize(1);
        },
      ],
      [
        "mouse",
        "Tab to the button between two moves, then another key",
        async (page: Page, el: FakeElement) => {
          await page.resize(1);
          await page.keydown(dom.document.body, "Tab");
          el.focus();
          await page.resize(2);
          page.now += LATER;
          await shift(page);
        },
      ],
      [
        "finger",
        "Tab to the button before the card moves, then another key",
        async (page: Page, el: FakeElement) => {
          await page.keydown(dom.document.body, "Tab");
          el.focus();
          await page.resize(1);
          page.now += LATER;
          await shift(page);
        },
      ],
      [
        "finger",
        "a mouse pressed there whose release never comes",
        async (page: Page, el: FakeElement) => {
          const at = page.middle(el, ACROSS[name]);
          await page.down(at);
          await page.hover(at);
          await page.resize(1);
        },
      ],
      [
        "finger",
        "a mouse pressed there and let go",
        async (page: Page, el: FakeElement) => {
          await page.send(await page.down(page.middle(el, ACROSS[name])), ["pointerup"], {});
          await page.resize(1);
        },
      ],
    ] as const) {
      test(`a ${held} held on a card that moves in the ${view}, with ${what}: ${name} drops the press and takes the next`, async (t) => {
        withFocus(t);
        await settled(t, 15, async (page, core) => {
          dom.document.activeElement = dom.document.createElement("textarea");
          const el = page.button(name);
          const at = page.middle(el, ACROSS[name]);
          // A finger moves the focus only as it lifts. The mouse is pointer 1.
          const pointerId = held === "finger" ? 5 : 1;
          if (held === "finger") {
            await page.send(el, ["pointerdown"], { clientX: at.x, clientY: at.y, pointerId });
          } else {
            assert.equal(await page.down(at), el);
          }
          await happens(page, el);
          page.now += LATER;
          await page.send(el, ["pointerup", "click"], { pointerId });
          assert.deepEqual(core.answers, [], "the held press answers nothing");
          await page.clickAt(page.middle(el, ACROSS[name]));
          assert.equal(core.answers.length, 1, "the next press answers");
        });
      });
    }

    test(`a space held as a card moves in the ${view}, with another key pressed and let go: ${name} drops it and takes the next`, async (t) => {
      withFocus(t);
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        el.focus();
        await page.keydown(el, " ");
        await page.resize(1);
        page.now += LATER;
        await page.send(el, ["keydown", "keyup"], { key: "Shift" });
        await page.send(el, ["keyup", "click"], { key: " " });
        assert.deepEqual(core.answers, [], "the held space answers nothing");
        await page.space();
        assert.equal(core.answers.length, 1, "the next one answers");
      });
    });

    // A press the page never heard the end of doesn't hold up an honest one.
    for (const [by, press] of [
      ["the mouse", (page: Page, el: FakeElement) => page.clickAt(page.middle(el, ACROSS[name]))],
      ["a finger", (page: Page, el: FakeElement) => page.send(el, ["pointerdown", "pointerup", "click"], { pointerId: 2 })],
      ["Enter", (page: Page, el: FakeElement) => page.type(el, "Enter")],
      ["a space", (page: Page, el: FakeElement) => page.type(el, " ")],
    ] as const) {
      test(`a press whose release never comes as a card moves in the ${view}: ${name} pressed later with ${by} answers`, async (t) => {
        withFocus(t);
        await settled(t, 15, async (page, core) => {
          const el = page.button(name);
          await page.down(page.middle(el, ACROSS[name]));
          await page.resize(1);
          page.now += LATER;
          await press(page, el);
          assert.equal(core.answers.length, 1);
        });
      });
    }

    test(`a press held as a card moves in the ${view}, whose click comes with no release heard: ${name} drops it`, async (t) => {
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        await page.down(page.middle(el, ACROSS[name]));
        await page.resize(1);
        page.now += LATER;
        await page.press(el);
        assert.deepEqual(core.answers, []);
      });
    });

    // Firefox numbers the mouse 0.
    test(`a mouse with the number 0 held on a card that moves in the ${view}: ${name} drops the press and takes the next`, async (t) => {
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        await page.send(el, ["pointerdown"], { pointerId: 0 });
        await page.resize(1);
        page.now += LATER;
        await page.send(el, ["pointerup", "click"], { pointerId: 0 });
        assert.deepEqual(core.answers, [], "the held press answers nothing");
        await page.send(el, ["pointerdown", "pointerup", "click"], { pointerId: 0 });
        assert.equal(core.answers.length, 1, "the next press answers");
      });
    });

    // With another button of the mouse still down, letting one go is a move, not
    // a release.
    test(`a mouse button let go with another still down, after a card moved in mid-press in the ${view}: ${name} drops the click and takes the next`, async (t) => {
      withFocus(t);
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        const at = page.middle(el, ACROSS[name]);
        await page.down(at);
        await shift(page);
        await page.resize(1);
        page.now += LATER;
        const leftUp = async () => {
          await page.hover(at, 3);
          await page.hover(at, 2);
          await page.send(el, ["click"], { pointerId: 1 });
        };
        await leftUp();
        assert.deepEqual(core.answers, [], "the held press answers nothing");
        await leftUp();
        assert.equal(core.answers.length, 1, "the next click answers");
      });
    });

    test(`a mouse button pressed on ${name} in the ${view}, let go with another still down and pressed again before the card moves: its click answers nothing`, async (t) => {
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        const at = page.middle(el, ACROSS[name]);
        await page.down(at);
        await page.hover(at, 3);
        await page.hover(at, 2);
        await page.hover(at, 3);
        await page.resize(1);
        page.now += LATER;
        await page.send(el, ["pointerup", "click"], { pointerId: 1 });
        assert.deepEqual(core.answers, []);
      });
    });

    for (const [what, between, clickId] of [
      ["a key goes down", (page: Page, el: FakeElement) => page.send(el, ["keydown"], { key: "Shift" }), 5],
      ["another finger comes down", (page: Page, el: FakeElement) => page.send(el, ["pointerdown"], { pointerId: 6 }), 5],
      ["nothing happens, but the click names a pointer that never pressed", async () => {}, 9],
    ] as const) {
      test(`a tap just too early on a card in the ${view}, where ${what} before its click comes: ${name} drops it`, async (t) => {
        await settled(t, 15, async (page, core) => {
          const el = page.button(name);
          await page.resize(1);
          page.now += 650;
          await page.send(el, ["pointerdown"], { pointerId: 5 });
          page.now += 90;
          await page.send(el, ["pointerup"], { pointerId: 5 });
          page.now += 5;
          await between(page, el);
          page.now += 5;
          await page.send(el, ["click"], { pointerId: clickId });
          assert.deepEqual(core.answers, []);
          page.now += LATER;
          await page.send(el, ["pointerdown", "pointerup", "click"], { pointerId: 7 });
          assert.equal(core.answers.length, 1, "a later tap answers");
        });
      });
    }

    test(`a key whose release goes elsewhere, after a card moved in the ${view}: a click on ${name} by the page's script answers`, async (t) => {
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        await page.keydown(el, "c");
        await page.resize(1);
        page.now += LATER;
        await page.send(dom.document.body, ["keydown", "keyup"], { key: "c" });
        await page.send(el, ["click"], { pointerId: -1 });
        assert.equal(core.answers.length, 1);
      });
    });

    test(`a click that doesn't say what made it, with a mouse press held as a card moved in the ${view}: ${name} drops it and the held one, and takes the next`, async (t) => {
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        const at = page.middle(el, ACROSS[name]);
        await page.down(at);
        await page.resize(1);
        page.now += LATER;
        await page.send(el, ["keydown"], { key: "Enter" });
        await page.press(el);
        await page.send(el, ["keyup"], { key: "Enter" });
        assert.deepEqual(core.answers, [], "it may be the held press's");
        await page.up(el);
        assert.deepEqual(core.answers, [], "the held press answers nothing");
        await page.clickAt(page.middle(el, ACROSS[name]));
        assert.equal(core.answers.length, 1, "the next press answers");
      });
    });

    for (const [what, pointerId] of [
      ["says no pointer made it", -1],
      ["doesn't say what made it", undefined],
    ] as const) {
      test(`a click with no press on a card that moved and settled in the ${view}, that ${what}: ${name} takes it`, async (t) => {
        await settled(t, 15, async (page, core) => {
          await page.resize(1);
          page.now += LATER;
          await page.send(page.button(name), ["click"], pointerId === undefined ? {} : { pointerId });
          assert.equal(core.answers.length, 1);
        });
      });
    }

    // The clicks here say what a browser says: below zero for a key's own.
    test(`Enter or Space held down since before the focus came to ${name} in the ${view}, with clicks that say a key made them, answers nothing`, async (t) => {
      for (const key of ["Enter", " "]) {
        await settled(t, 15, async (page, core) => {
          const el = page.button(name);
          for (let i = 0; i < 3; i++) {
            page.now += 40;
            const down = new FakeEvent("keydown", { timeStamp: page.now, key });
            Reflect.set(down, "repeat", true);
            await act(async () => {
              el.dispatchEvent(down);
            });
            if (key === "Enter") {
              await page.send(el, ["click"], { key });
            }
          }
          await page.send(el, key === "Enter" ? ["keyup"] : ["keyup", "click"], { key });
          assert.deepEqual(core.answers, [], `"${key}"`);
        });
      }
    });

    test(`a space held as a card moves in the ${view}, with Enter pressed too early and dropped: ${name} drops the space too`, async (t) => {
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        await page.keydown(el, " ");
        await page.resize(1);
        await page.send(el, ["keydown", "click", "keyup"], { key: "Enter" });
        page.now += LATER;
        await page.send(el, ["keyup", "click"], { key: " " });
        assert.deepEqual(core.answers, []);
      });
    });

    test(`a mouse press held as a card moved in the ${view}: a click on ${name} by the page's script answers`, async (t) => {
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        await page.down(page.middle(el, ACROSS[name]));
        await page.resize(1);
        page.now += LATER;
        await page.send(el, ["click"], { pointerId: -1 });
        assert.equal(core.answers.length, 1);
      });
    });

    test(`a tap just too early on a card in the ${view} that makes no click, before the card moves again: a later click on ${name} that doesn't say what made it answers`, async (t) => {
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        await page.resize(1);
        await page.send(el, ["pointerdown", "pointercancel"], { pointerId: 5 });
        await page.resize(2);
        page.now += LATER;
        await page.press(el);
        assert.equal(core.answers.length, 1);
      });
    });

    test(`a mouse held on ${name} in the ${view}, then a key pressed on the card: the focus goes back as the card moves, and a key pressed later answers nothing`, async (t) => {
      withFocus(t);
      for (const key of [" ", "Enter"]) {
        for (const typing of [true, false]) {
          await settled(t, 15, async (page, core) => {
            const before = typing ? dom.document.createElement("textarea") : dom.document.body;
            dom.document.activeElement = before;
            const el = page.button(name);
            await page.down(page.middle(el, ACROSS[name]));
            assert.ok(dom.document.activeElement === el, "the press brings the focus");
            await shift(page);
            await page.resize(1);
            const after = dom.document.activeElement;
            await page.up(el);
            page.now += LATER;
            await strikeFocused(page, key);
            assert.deepEqual(core.answers, [], `${key === " " ? "Space" : key} pressed later answers the card`);
            assert.ok(after === before, "the focus is where it was before the press");
          });
        }
      }
    });

    test(`a mouse held on ${name} in the ${view}, then a finger put on the card: the focus goes back as the card moves, and a space typed later answers nothing`, async (t) => {
      withFocus(t);
      await settled(t, 15, async (page, core) => {
        const field = dom.document.createElement("textarea");
        dom.document.activeElement = field;
        const el = page.button(name);
        await page.down(page.middle(el, ACROSS[name]));
        await page.send(el, ["pointerdown"], { pointerId: 5 });
        await page.resize(1);
        const after = dom.document.activeElement;
        await page.send(el, ["pointercancel"], { pointerId: 5 });
        await page.up(el);
        page.now += LATER;
        await strikeFocused(page, " ");
        assert.deepEqual(core.answers, []);
        assert.ok(after === field, "the focus is where it was before the press");
      });
    });

    test(`a mouse held on ${name} in the ${view}, then a finger held beside its buttons: the focus goes back as the card moves, and a space typed later answers nothing`, async (t) => {
      withFocus(t);
      await settled(t, 15, async (page, core) => {
        const field = dom.document.createElement("textarea");
        dom.document.activeElement = field;
        const el = page.button(name);
        const beside = page.all((e) => e.hasClass("permission-card"), "card");
        await page.down(page.middle(el, ACROSS[name]));
        await page.send(beside, ["pointerdown"], { pointerId: 5 });
        await page.resize(1);
        const after = dom.document.activeElement;
        await page.send(beside, ["pointercancel"], { pointerId: 5 });
        await page.up(el);
        page.now += LATER;
        await strikeFocused(page, " ");
        assert.deepEqual(core.answers, []);
        assert.ok(after === field, "the focus is where it was before the press");
      });
    });

    test(`a mouse held on a card's other button in the ${view} and slid to ${name}, where its second button is pressed: the focus goes back as the card moves, and a key pressed later answers nothing`, async (t) => {
      withFocus(t);
      const other = name === "Deny" ? "Allow once" : "Deny";
      for (const key of [" ", "Enter"]) {
        await settled(t, 15, async (page, core) => {
          const field = dom.document.createElement("textarea");
          dom.document.activeElement = field;
          const el = page.button(name);
          await page.down(page.middle(page.button(other), ACROSS[other]));
          await page.second(page.middle(el, ACROSS[name]));
          assert.ok(dom.document.activeElement === el, "the second button brings the focus");
          await page.resize(1);
          const after = dom.document.activeElement;
          await page.send(dom.document.body, ["pointerup"], {});
          page.now += LATER;
          await strikeFocused(page, key);
          assert.deepEqual(core.answers, [], `${key === " " ? "Space" : key} pressed later answers the card`);
          assert.ok(after === field, "the focus is where it was before the press");
        });
      }
    });

    // A script's click comes with no press before it.
    test(`a press that ended before a card moves in the ${view}: once another ends off the card, a click on ${name} that no press made answers`, async (t) => {
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        await page.resize(1);
        // Too early, so it answers nothing.
        await page.up(await page.down(page.middle(el, ACROSS[name])));
        assert.deepEqual(core.answers, []);
        await page.resize(2);
        page.now += LATER;
        await page.send(dom.document.body, ["pointerdown", "pointerup", "click"], {});
        await page.press(el);
        assert.equal(core.answers.length, 1);
      });
    });

    test(`a key held as a card moves in the ${view}: ${name} drops it, keeps the focus and takes the next`, async (t) => {
      withFocus(t);
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        el.focus();
        const send = async (types: string[]) => {
          await act(async () => {
            for (const type of types) {
              el.dispatchEvent(new FakeEvent(type, { timeStamp: page.now, key: " " }));
            }
          });
          await settle();
        };
        await send(["keydown"]);
        await page.resize(1);
        page.now += LATER;
        await send(["keyup", "click"]);
        assert.deepEqual(core.answers, [], "moved while the key was down");
        assert.ok(dom.document.activeElement === el, "the focus stays");
        await send(["keydown", "keyup", "click"]);
        assert.equal(core.answers.length, 1, "the next key press answers");
      });
    });

    for (const [what, types, init] of [
      ["a press the browser cancelled", ["pointerdown", "pointercancel"], {}],
      ["a key let go of", ["keydown", "keyup"], { key: "Shift" }],
    ] as const) {
      test(`${what} before a card moves in the ${view}: ${name} takes a later click that has no press of its own`, async (t) => {
        await settled(t, 15, async (page, core) => {
          const el = page.button(name);
          await page.send(el, [...types], init);
          await page.resize(1);
          page.now += LATER;
          // As a script clicks.
          await page.press(el);
          assert.equal(core.answers.length, 1);
        });
      });
    }

    test(`a press dropped as a card moves in the ${view} drops no more than itself: ${name} takes a later click that has no press of its own`, async (t) => {
      await settled(t, 15, async (page, core) => {
        await page.resize(1);
        const el = page.button(name);
        await page.up(await page.down(page.middle(el, ACROSS[name])));
        assert.deepEqual(core.answers, [], "the press comes too early");
        page.now += LATER;
        await page.press(el);
        assert.equal(core.answers.length, 1);
      });
    });

    test(`a card in the ${view} that moves by less than a pixel: ${name} takes a click at once, and none after a move of two`, async (t) => {
      for (const [lines, answers] of [
        [0.04, 1],
        [0.1, 0],
      ] as const) {
        await settled(t, 15, async (page, core) => {
          await page.resize(lines);
          await page.clickAt(page.middle(page.button(name), ACROSS[name]));
          assert.equal(core.answers.length, answers, `moved by ${20 * lines} pixels`);
        });
      }
    });

    test(`a mouse press on ${name} as a card moves in the ${view}: focus that was there before, or has gone elsewhere since, stays`, async (t) => {
      withFocus(t);
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        el.focus();
        await page.down(page.middle(el, ACROSS[name]));
        await page.resize(1);
        assert.ok(dom.document.activeElement === el, "it was on the button already");
        page.now += LATER;
        await page.up(el);
        dom.document.activeElement = dom.document.createElement("textarea");
        await page.down(page.middle(el, ACROSS[name]));
        const elsewhere = dom.document.createElement("textarea");
        elsewhere.focus();
        await page.resize(2);
        assert.ok(dom.document.activeElement === elsewhere, "it has gone elsewhere");
        page.now += LATER;
        await page.up(el);
        assert.deepEqual(core.answers, []);
      });
    });

    test(`a mouse press on ${name} as a card moves in the ${view}: the focus goes back to a one-line field, and the page isn't scrolled to it`, async (t) => {
      withFocus(t);
      await settled(t, 15, async (page) => {
        const field = dom.document.createElement("input");
        let how: FocusOptions | undefined;
        Reflect.set(field, "focus", (options?: FocusOptions) => {
          how = options;
          dom.document.activeElement = field;
        });
        dom.document.activeElement = field;
        await page.down(page.middle(page.button(name), ACROSS[name]));
        await page.resize(1);
        assert.ok(dom.document.activeElement === field, "the focus goes back");
        assert.equal(how?.preventScroll, true);
      });
    });

    test(`a card that moves in the ${view} as Tab, still down, brings the focus to ${name}: it stays`, async (t) => {
      withFocus(t);
      await settled(t, 15, async (page) => {
        const other = page.button(name === "Deny" ? "Allow once" : "Deny");
        other.focus();
        await page.keydown(other, "Tab");
        const el = page.button(name);
        el.focus();
        await page.resize(1);
        assert.ok(dom.document.activeElement === el);
      });
    });

    test(`a card that moves in the ${view} after a finger lifts from ${name}, before the tap's click: it's dropped and moves no focus`, async (t) => {
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        await page.send(el, ["pointerdown", "pointerup"], {});
        await page.resize(1);
        const down = new FakeEvent("mousedown", { timeStamp: page.now });
        await act(async () => {
          el.dispatchEvent(down);
        });
        assert.ok(down.defaultPrevented, "the focus stays where it was");
        await page.press(el);
        assert.deepEqual(core.answers, []);
      });
    });

    test(`another key let go of in mid-press, before a card moves in the ${view}: ${name} still drops the press`, async (t) => {
      withFocus(t);
      await settled(t, 15, async (page, core) => {
        const field = dom.document.createElement("textarea");
        const el = page.button(name);
        const send = async (types: string[], key: string) => {
          await act(async () => {
            for (const type of types) {
              el.dispatchEvent(new FakeEvent(type, { timeStamp: page.now, key }));
            }
          });
          await settle();
        };
        dom.document.activeElement = field;
        await page.down(page.middle(el, ACROSS[name]));
        assert.ok(dom.document.activeElement === el, "the press brings the focus");
        await send(["keyup"], "Shift");
        await page.resize(1);
        assert.ok(dom.document.activeElement === field, "the focus goes back to the field");
        await page.up(el);
        assert.deepEqual(core.answers, [], "a mouse press");
        page.now += LATER;
        el.focus();
        await send(["keydown"], " ");
        await send(["keyup"], "Shift");
        await page.resize(2);
        await send(["keyup", "click"], " ");
        assert.deepEqual(core.answers, [], "a space");
        page.now += LATER;
        await send(["keydown", "keyup", "click"], " ");
        assert.equal(core.answers.length, 1, "the next key press answers");
      });
    });

    test(`a finger that taps where a card then comes in the ${view}: ${name} ${STILL}, and takes a tap on it at 700 ms`, async (t) => {
      const core = waitingCore();
      core.items.set("asks", messages(12));
      core.cards.set("asks", card("r1", 2));
      await withPage(t, core, async (page) => {
        await page.show(view);
        page.now += LATER;
        const at = page.middle(page.button(name), ACROSS[name]);
        core.cards.set("asks", card("r2", 2));
        await page.tap(at);
        assert.equal(core.answers.length, 1, "a whole tap on a settled card answers");
        await page.refresh();
        page.now += LATER;
        await page.tap(at);
        assert.equal(core.answers.length, 1, `the next card's ${name}, ${STILL} where the finger was`);
        core.cards.set("asks", card("r3", 2));
        await page.refresh();
        page.now += SETTLED;
        await page.tap(page.middle(page.button(name), ACROSS[name]));
        assert.equal(core.answers.length, 2, "a tap on the button itself, 700 ms on");
      });
    });

    test(`a mouse that has left the page leaves no room above a card in the ${view} for ${name}`, async (t) => {
      await settled(t, 15, async (page, core) => {
        await act(async () => {
          dom.document.documentElement.dispatchEvent(new FakeEvent("pointerleave"));
        });
        core.cards.set("asks", card("r2", 3));
        await page.refresh();
        assert.equal(page.room(), 0);
      });
    });

    test(`the next request's card in the ${view}: ${name} takes no press for 700 ms, and a click or a key at 700 ms`, async (t) => {
      for (const how of ["a click", "a key"]) {
        await settled(t, 15, async (page, core) => {
          core.cards.set("asks", card("r2", 3));
          await page.refresh();
          const press = async () => {
            const el = page.button(name);
            await (how === "a click" ? page.clickAt(page.middle(el, ACROSS[name])) : page.enter(el));
          };
          page.now += SETTLED - 1;
          await press();
          assert.deepEqual(core.answers, [], `${how} at 699 ms`);
          page.now += 1;
          await press();
          assert.equal(core.answers.length, 1, `${how} at 700 ms`);
        });
      }
    });

    test(`a key held down so that it repeats in the ${view}: ${name} takes nothing, and the next press answers`, async (t) => {
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        await act(async () => {
          for (let i = 0; i < 3; i++) {
            el.dispatchEvent(new FakeEvent("keydown", { timeStamp: page.now, key: "Enter", repeat: true }));
            el.dispatchEvent(new FakeEvent("click", { timeStamp: page.now }));
          }
        });
        await settle();
        assert.deepEqual(core.answers, []);
        await page.enter(el);
        assert.equal(core.answers.length, 1);
      });
    });
  }

  test(`a refresh of a scrolled conversation after a font left room above the card: ${name} ${STILL}`, async (t) => {
    const core = waitingCore();
    core.items.set("asks", messages(40));
    core.cards.set("asks", card("r1", 40));
    await withPage(t, core, async (page) => {
      await page.midway("asks");
      await page.scrollTo(300);
      await page.frame();
      page.now += LATER;
      const at = { x: ACROSS[name], y: page.layout.rect(page.button(name)).top + 35 };
      await page.point(at);
      page.layout.wrapped = 1;
      await page.frame();
      assert.ok(page.room() > 0, "the font leaves room above the card");
      const top = page.layout.rect(page.button(name)).top;
      await page.refresh();
      assert.equal(page.layout.rect(page.button(name)).top, top, "the refresh doesn't move the button");
      page.now += LATER;
      await page.clickAt(at);
      assert.deepEqual(core.answers, []);
    });
  });

  // The first is there before the card. The second comes after it, straight into
  // the region, which stays as high as it is.
  for (const what of ["an entry", "a line added later"]) {
    test(`${what} above a card on the Waiting screen that gets taller with no change to the page: ${name} has room before anything is pressed`, async (t) => {
      const core = waitingCore();
      core.tasks = [task("asks", 9, PERMISSION), task("other", 1, PERMISSION)];
      core.cards.set("other", card("r1", 3));
      await withPage(t, core, async (page) => {
        await page.show("Waiting screen");
        await page.frame();
        const el = page.button(name);
        const { region } = page.layout;
        const line = dom.document.createElement("p");
        let above = page.find((e) => e.hasClass("waiting-card"))[0] as FakeElement;
        if (what === "a line added later") {
          await act(async () => {
            region.insertBefore(line, region.firstChild);
          });
          await page.frame();
          above = line;
        }
        assert.ok(!above.contains(el));
        page.now += LATER;
        const { top } = page.layout.rect(el);
        await page.point({ x: ACROSS[name], y: top + 35 });
        page.layout.taller.set(above, 20);
        assert.equal(page.layout.rect(el).top, top + 20, "it moves the card");
        await page.frame();
        assert.ok(page.room(el) > 0);
        line.remove();
      }, longAgo);
    });
  }

  test(`a page that gets shorter near its end leaves no more room than the pointer needs: ${name}`, async (t) => {
    const core = waitingCore();
    core.items.set("asks", messages(40));
    core.cards.set("asks", card("r1", 40));
    await withPage(t, core, async (page) => {
      await page.show("Waiting screen");
      // A new card under the pointer gets room above it.
      await page.scrollTo(9999);
      await page.point({ x: ACROSS[name], y: page.layout.rect(page.button(name)).top + 29 });
      core.cards.set("asks", card("r2", 40));
      await page.refresh();
      // The page is 20 pixels from its end, and the pointer 13 above a button,
      // as the card's text loses 4 lines and the browser scrolls back.
      await page.scrollTo(9999);
      await page.turned(-20);
      page.now += LATER;
      const at = { x: ACROSS[name], y: page.layout.rect(page.button(name)).top - 13 };
      await page.point(at);
      core.cards.set("asks", card("r2", 36));
      await page.refresh();
      assert.equal(page.layout.rect(page.button(name)).top - at.y, 9, "the 8 pixels a mouse gets, and one more");
    });
  });

  test(`a page that gets shorter near its end, with room above the card: ${name} ${STILL}`, async (t) => {
    // short is how far the page is from its end. The shorter page moves the
    // buttons up by that much and no more, since it's scrolled back, and then
    // taking the room away can't move them any further.
    for (const view of ["conversation", "Waiting screen"]) {
      for (const short of [15, 20, 30, 38]) {
        // Never as far as to where the button already is.
        for (const into of [2, 7, 14]) {
          const core = waitingCore();
          // A new card that a conversation can't hold shows from its start, with
          // its buttons out of view.
          const lines = view === "conversation" ? 20 : 40;
          core.items.set("asks", messages(40));
          core.cards.set("asks", card("r1", lines));
          await withPage(t, core, async (page) => {
            await page.show(view);
            await page.scrollTo(9999);
            // The next card takes the place of the first, with room so its
            // buttons are clear of the pointer.
            // At a conversation's end the room is under the card, and the buttons
            // go up.
            await page.point({ x: ACROSS[name], y: page.layout.rect(page.button(name)).top + (view === "conversation" ? 8 : 29) });
            core.cards.set("asks", card("r2", lines));
            await page.refresh();
            assert.ok(page.room() > 30, `room above the card, ${page.room()}`);
            await page.scrollTo(9999);
            await page.turned(-short);
            page.now += LATER;
            const at = { x: ACROSS[name], y: page.layout.rect(page.button(name)).top - short + into };
            await page.point(at);
            core.cards.set("asks", card("r2", lines - 4));
            await page.refresh();
            page.now += LATER;
            await page.clickAt(at);
            assert.deepEqual(core.answers, [], `${view}, ${short} pixels from the end, ${into} into the button: ${STILL}`);
          });
        }
      }
    }
  });

  // A conversation's column gives or takes what the page needs over it, so what
  // comes or goes there leaves the card where it is. On the Waiting screen the setup
  // band still moves it.
  test(`a header line, the "Started" notice or the setup band leaves a conversation's card in its place: ${name} takes a click at once, and on the Waiting screen the band moves it: ${name} ${STILL}`, async (t) => {
    const workspaces = (failing: boolean) => ({
      schema: "bunki.workspaces/v1",
      state: "ready",
      workspaces: [{ name: "ws", root: WS, skills: true }],
      setup: failing ? [{ id: "claude-sign-in", state: "unknown", sentence: "Claude Code may not be signed in.", fix: [] }] : [],
    });
    // Each gets the page ready and gives how to move the card once it's
    // settled.
    type Mover = (page: Page, core: FakeCore) => Promise<() => Promise<void>>;
    const started: Mover = async (page, core) => {
      core.starts = task("fresh", 10, PERMISSION);
      core.cards.set("fresh", card("r9", 3));
      await page.press(page.all((e) => e.hasClass("rail-new"), "New session"));
      const field = page.all((e) => e.getAttribute("id") === "new-task-text", "request field");
      Reflect.set(field, "value", "Tidy the notes.");
      await act(async () => {
        field.dispatchEvent(new FakeEvent("input"));
      });
      await act(async () => {
        page.all((e) => e.localName === "form" && e.contains(field), "form").dispatchEvent(new FakeEvent("submit"));
      });
      await settle();
      assert.ok(page.root.textContent.includes("Started."), "the notice shows");
      return async () => {
        core.items.set("fresh", messages(1));
        await page.refresh();
        assert.ok(!page.root.textContent.includes("Started."), "the notice is gone");
      };
    };
    const movers: Record<string, Mover> = {
      "a header line": async (page, core) => {
        await page.select("asks");
        return async () => {
          core.tasks = [task("asks", 9, PERMISSION)];
          await page.refresh();
        };
      },
      "the Started notice": started,
      "a Started notice that wraps": async (page, core) => {
        await started(page, core);
        return async () => {
          page.layout.noticed = 20;
          await page.frame();
        };
      },
      "the setup band": async (page, core) => {
        await page.select("asks");
        return bandGoes(page, core);
      },
      "the setup band over the Waiting screen": async (page, core) => {
        await page.show("Waiting screen");
        return bandGoes(page, core);
      },
    };
    const bandGoes = (page: Page, core: FakeCore) => async () => {
      core.workspaces = workspaces(false);
      await page.press(page.all((e) => e.hasClass("setup-check"), "Check again"));
      assert.equal(page.find((e) => e.hasClass("setup-band")).length, 0, "the band is gone");
    };
    const bridge = {
      observe: () => {},
      listed: () => {},
      onSelect: () => () => {},
      notificationsOff: async () => false,
      onNotificationsOff: () => () => {},
      recheck: async () => {},
      githubSignIn: async () => "signed-in" as const,
    };
    for (const [what, prepare] of Object.entries(movers)) {
      let by = 0;
      // The first pass measures how far the card goes; in the second the
      // pointer rests where the button then comes.
      for (const pass of ["measured", "pressed"]) {
        const core = waitingCore();
        const waiting = what === "the setup band over the Waiting screen";
        core.workspaces = workspaces(what.startsWith("the setup band"));
        core.tasks = [task("asks", 9, waiting ? PERMISSION : {})];
        core.cards.set("asks", card("r1", 3));
        await withPage(
          t,
          core,
          async (page) => {
            const move = await prepare(page, core);
            await page.frame();
            page.now += LATER;
            const top = page.layout.rect(page.button(name)).top;
            const at = { x: ACROSS[name], y: top + by + 15 };
            if (pass === "pressed") {
              await page.point(at);
            }
            await move();
            if (!waiting) {
              assert.equal(page.layout.rect(page.button(name)).top, top, `${what} leaves the card in its place`);
              await page.clickAt({ x: ACROSS[name], y: top + 15 });
              assert.equal(core.answers.length, 1, `${what}: a click at once`);
              return;
            }
            if (pass === "measured") {
              by = page.layout.rect(page.button(name)).top - top;
              assert.notEqual(by, 0, `${what} moves the card`);
              return;
            }
            // A press on the button itself waits too.
            page.now += SETTLED - 1;
            await page.enter(page.button(name));
            assert.deepEqual(core.answers, [], `moved by ${what}: a key 699 ms on`);
            page.now += LATER;
            await page.clickAt(at);
            assert.deepEqual(core.answers, [], `moved by ${what}: ${STILL}`);
          },
          undefined,
          { bridge },
        );
      }
    }
  });
}

test("a card that goes takes every listener it added with it", async (t) => {
  // on counts the listeners there are, by the kind of event.
  const on = new Map<string, number>();
  for (const [where, target] of Object.entries({ document: dom.document, fonts, window: resizes })) {
    for (const [how, by] of [
      ["addEventListener", 1],
      ["removeEventListener", -1],
    ] as const) {
      const real = (target as unknown as EventTarget)[how];
      t.mock.method(target as unknown as EventTarget, how, function (this: EventTarget, ...args: Parameters<EventTarget["addEventListener"]>) {
        const kind = `${where} ${args[0]}`;
        on.set(kind, (on.get(kind) ?? 0) + by);
        real.apply(this, args);
      });
    }
  }
  const core = waitingCore();
  await withPage(t, core, async (page) => {
    await page.select("asks");
    const before = new Map(on);
    const observers = FakeResizeObserver.all.size;
    core.cards.set("asks", card("r1", 3));
    await page.refresh();
    for (const kind of ["document wheel", "document keydown", "document scroll", "document pointerup", "fonts loadingdone", "window resize"]) {
      assert.equal(on.get(kind), (before.get(kind) ?? 0) + 1, `the card listens for ${kind}`);
    }
    assert.equal(FakeResizeObserver.all.size, observers + 1);
    core.cards.delete("asks");
    await page.refresh();
    assert.equal(page.find((e) => e.hasClass("permission-card")).length, 0, "the card is gone");
    for (const [kind, n] of on) {
      assert.equal(n, before.get(kind) ?? 0, `listeners left for ${kind}`);
    }
    assert.equal(FakeResizeObserver.all.size, observers);
  });
});

test("a card that goes stops watching the page for changes", async (t) => {
  // The tests' DOM keeps the observers that are watching.
  const { watching } = MutationObserver as unknown as { watching: ReadonlySet<unknown> };
  const core = waitingCore();
  await withPage(t, core, async (page) => {
    await page.select("asks");
    const before = watching.size;
    core.cards.set("asks", card("r1", 3));
    await page.refresh();
    assert.equal(watching.size, before + 1, "the card watches");
    core.cards.delete("asks");
    await page.refresh();
    assert.equal(page.find((e) => e.hasClass("permission-card")).length, 0, "the card is gone");
    assert.equal(watching.size, before);
  });
});

test("the browser's own scroll anchoring, which could bring a button under a still pointer, is off wherever a card shows", () => {
  const rules = readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css").filter(
    (n): n is Extract<CssNode, { type: "rule" }> => n.type === "rule" && n.media === null,
  );
  for (const view of [".conversation", ".home"]) {
    const set = rules.filter((r) => r.selectors.includes(view)).flatMap((r) => r.declarations.filter((d) => d.property === "overflow-anchor"));
    assert.equal(set.at(-1)?.value, "none", view);
  }
});

test("a card's two buttons wrap in a conversation and on the Waiting screen, in their order, and only there", () => {
  const rules = readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css").filter((n): n is Extract<CssNode, { type: "rule" }> => n.type === "rule");
  const wrapping = rules.filter((r) => r.selectors.some((s) => /actions$/.test(s)) && r.declarations.some((d) => d.property === "flex-wrap"));
  assert.deepEqual(
    wrapping.map((r) => [r.media, r.selectors, r.declarations.map((d) => [d.property, d.value])]),
    [
      [null, [".conversation-cards .actions", ".conversation-cards .question-actions"], [["flex-wrap", "wrap"]]],
      [null, [".waiting-card .permission-card .actions"], [["flex-wrap", "wrap"]]],
    ],
  );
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
  // scrolled shows a settled card in a conversation that scrolls, part of the way down.
  const scrolled = async (t: TestContext, body: (page: Page, core: FakeCore) => Promise<void>) => {
    const core = new FakeCore();
    core.tasks = [task("alpha", 0, PERMISSION)];
    core.items.set("alpha", messages(8));
    core.cards.set("alpha", card("r1", 30));
    await withPage(t, core, async (page) => {
      page.layout.under = 400;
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

  // Each turns the wheel and presses a key, in some order, and the page then
  // scrolls.
  const ORDERS: Record<string, (page: Page) => Promise<void>> = {
    "a key's scroll that comes 450 ms after it": async (page) => {
      await page.scrollTo(210);
      page.now += 20;
      await page.keydown(dom.document.body, "PageDown");
      page.now += 430;
      await page.coast();
      page.now += 20;
    },
    "a key just before the wheel turns": async (page) => {
      await page.keydown(dom.document.body, "PageDown");
      page.now += 50;
      await page.coast();
      page.now += 16;
    },
    "a key held down so that it repeats": async (page) => {
      await page.scrollTo(210);
      for (let i = 0; i < 25; i++) {
        await page.send(dom.document.body, ["keydown"], { key: "ArrowDown", repeat: i > 0 });
        page.now += 33;
      }
      await page.coast();
      page.now += 16;
    },
    "a key the page was too busy to hear of for 600 ms": async (page) => {
      const pressed = page.now;
      page.now += 600;
      await page.send(dom.document.body, ["keydown"], { key: "End", timeStamp: pressed });
      await page.coast();
      page.now += 16;
    },
  };
  for (const [what, before] of Object.entries(ORDERS)) {
    test(`${what}, with the wheel turned too: ${name} takes nothing for 700 ms, and then does`, async (t) => {
      for (const how of ["click", "Enter", " "]) {
        await scrolled(t, async (page, core) => {
          const answer = () => {
            const el = page.button(name);
            return how === "click" ? page.clickAt(page.middle(el, ACROSS[name])) : page.type(el, how);
          };
          await before(page);
          await page.shifted(60);
          page.now += SETTLED - 1;
          await answer();
          assert.deepEqual(core.answers, [], `${how} at 699 ms`);
          page.now += 1;
          await answer();
          assert.equal(core.answers.length, 1, `${how} at 700 ms`);
        });
      }
    });
  }

  test(`a scroll half a second after the wheel turned isn't the wheel's: ${name} takes no click right after it, and does after one a millisecond sooner`, async (t) => {
    for (const [after, answers] of [
      [499, 1],
      [500, 0],
    ] as const) {
      await scrolled(t, async (page, core) => {
        await page.scrollTo(210);
        page.now += after;
        await page.shifted(20);
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.equal(core.answers.length, answers, `${after} ms after the wheel`);
      });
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

for (const [kind, names] of [
  ["permission request", ["Allow once", "Deny"]],
  ["question", ["Send answer", "Dismiss"]],
] as const) {
  for (const [change, stacked] of [
    ["narrower, so that they stand one over the other", true],
    ["wider, so that they stand side by side again", false],
  ] as const) {
    for (const [where, midway] of [
      ["at the end", false],
      ["scrolled up", true],
    ] as const) {
      test(`the window made ${change}, with the pointer on a ${kind}'s button, ${where}: a press takes nothing`, async (t) => {
        for (const [nth, name] of names.entries()) {
          const core = waitingCore();
          core.items.set("asks", messages(12));
          if (kind === "question") {
            core.questions.set("asks", question(2));
          } else {
            core.cards.set("asks", card("r1", 3));
          }
          await withPage(t, core, async (page) => {
            page.layout.stacked = !stacked;
            await (midway ? page.midway("asks") : page.select("asks"));
            await page.frame();
            page.now += LATER;
            if (kind === "question") {
              // With a choice made, Send answer would send.
              await pickAt(page, page.middle(page.find((e) => e.localName === "label" && e.textContent.includes("Choice 0"))[0] as FakeElement, 50));
              assert.equal(page.button("Send answer").hasAttribute("disabled"), false, "a choice is made");
              page.now += LATER;
            }
            const at = page.middle(page.button(name), stacked ? 50 + 108 * nth : 50);
            assert.ok(page.layout.hit(at.x, at.y) === page.button(name), "the pointer rests on it");
            await page.point(at);
            page.layout.stacked = stacked;
            await page.resize(0);
            page.now += AT_ONCE;
            await page.clickAt(at);
            assert.deepEqual(core.answers, [], `${name}, clicked at once`);
            page.now += LATER;
            // Its own button may have stayed under the pointer; no other one comes there.
            const under = page.layout.hit(at.x, at.y);
            assert.ok(under.localName !== "button" || under === page.button(name), `${name}: not ${under.textContent}`);
          });
        }
      });
    }
  }
}

// A question is taller than a permission card's few lines, so its controls also
// land where the next messages' links were.
const MORE_LINKS = range(1, 4, 1).map(
  (n): Place => ({ name: `the link in message ${n + 1} from the newest`, mark: {}, items: 12, scroll: 0, target: linkFrom(n), tries: [] }),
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
          await fill(page, place.typed);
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
  const core = waitingCore();
  core.items.set("other", messages(12));
  await withPage(t, core, async (page) => {
    await page.midway("other");
    core.questions.set("other", question(2));
    await page.refresh();
    await page.scrollTo(100);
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
    // The line being read stayed, which left the buttons under the column's edge.
    // The question shows cut off there, and the button says that it waits. The
    // person scrolls to them, and the click comes 650 milliseconds after the move.
    const [asked, column] = [page.layout.rect(page.all((e) => e.hasClass("question-card"), "question card")), page.layout.rect(page.layout.region)];
    assert.ok(asked.top < column.bottom && page.layout.rect(page.button("Send answer")).bottom > column.bottom);
    assert.equal(page.all((e) => e.hasClass("to-newest"), "newest button").textContent, "Waiting on you");
    await page.turned(100);
    const on = page.middle(dismiss(), ACROSS.Deny);
    assert.ok(page.layout.hit(on.x, on.y) === dismiss(), "the click lands on Dismiss");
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
      const core = waitingCore();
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
  const core = waitingCore();
  core.items.set("other", messages(12));
  await withPage(t, core, async (page) => {
    await page.midway("other");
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
// scroll, and gives its radios. before is how many messages stand above it: the
// fewer, the faster it draws.
async function asked(t: TestContext, body: (page: Page, core: FakeCore, radios: FakeElement[]) => Promise<void>, before = 40): Promise<void> {
  const core = waitingCore();
  core.items.set("other", messages(before));
  await withPage(t, core, async (page) => {
    await page.midway("other");
    core.questions.set("other", question(4));
    await page.refresh();
    await page.scrollTo(100);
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

test("a tap just too early on a question's Dismiss, with an arrow key on a choice let go before its click comes, answers nothing", async (t) => {
  await asked(t, async (page, core, radios) => {
    page.now += LATER;
    const choice = await page.move("ArrowDown", radios[0] as FakeElement, radios[1] as FakeElement, 40);
    page.now += 600;
    // An arrow key doesn't wait for the scroll the last one made; a tap does.
    await page.keydown(choice, "ArrowUp");
    page.now += 50;
    const dismiss = page.button("Dismiss");
    await page.send(dismiss, ["pointerdown"], { pointerId: 5 });
    page.now += 90;
    await page.send(dismiss, ["pointerup"], { pointerId: 5 });
    page.now += 5;
    await page.send(choice, ["keyup"], { key: "ArrowUp" });
    page.now += 5;
    await page.send(dismiss, ["click"], { pointerId: 5 });
    assert.deepEqual(core.answers, []);
  });
});

test("Enter pressed too early on a question's choice, where it clicks nothing, doesn't cost the next arrow key its choice", async (t) => {
  await asked(t, async (page, _core, radios) => {
    page.now += 650;
    await page.send(radios[0] as FakeElement, ["keydown", "keyup"], { key: "Enter" });
    page.now += LATER;
    await page.keydown(radios[0] as FakeElement, "ArrowDown");
    const click = new FakeEvent("click", { timeStamp: page.now, key: "ArrowDown" });
    await act(async () => {
      (radios[1] as FakeElement).dispatchEvent(click);
    });
    assert.equal(click.defaultPrevented, false);
  });
});

// A click on a choice's label makes the browser send a second one, to the radio
// in it. Chrome gives that one the number of the pointer that clicked the label;
// another browser may say no pointer made it.
const moves = async (page: Page) => {
  const was = page.layout.rect(page.button("Dismiss")).top;
  await page.shifted(40);
  assert.notEqual(page.layout.rect(page.button("Dismiss")).top, was, "the question moved");
};
for (const [before, does] of [
  ["an arrow key pressed too early", async (page, radio) => {
    page.now += 650;
    await page.send(radio, ["keydown", "keyup"], { key: "ArrowDown" });
  }],
  ["an arrow key held down until it repeated", async (page, radio) => {
    page.now += LATER;
    await page.send(radio, ["keydown"], { key: "ArrowDown", repeat: true });
    await page.send(radio, ["keyup"], { key: "ArrowDown" });
  }],
  ["a space typed too early in the question's own answer", async (page, _radio, field) => {
    page.now += 650;
    await page.send(field, ["keydown", "keyup"], { key: " " });
  }],
  ["a space held down in the question's own answer until it repeated", async (page, _radio, field) => {
    page.now += LATER;
    await page.send(field, ["keydown"], { key: " ", repeat: true });
    await page.send(field, ["keyup"], { key: " " });
  }],
  ["Enter held down in the question's own answer as the question moved", async (page, _radio, field) => {
    page.now += LATER;
    await page.keydown(field, "Enter");
    await moves(page);
    await page.send(field, ["keyup"], { key: "Enter" });
  }],
  ["Enter held down as the question moved, whose release the page never heard", async (page, _radio, field) => {
    page.now += LATER;
    await page.keydown(field, "Enter");
    await moves(page);
  }],
  ["Enter held down on Dismiss as the question moved, whose release the page never heard", async (page) => {
    page.now += LATER;
    await page.keydown(page.button("Dismiss"), "Enter");
    await moves(page);
  }],
  ["a finger down as the question moved, whose release the page never heard", async (page, radio) => {
    page.now += LATER;
    await page.send(radio.parentNode as FakeElement, ["pointerdown"], { pointerId: 5 });
    await moves(page);
  }],
] as [string, (page: Page, radio: FakeElement, field: FakeElement) => Promise<void>][]) {
  for (const [second, pointerId] of [["the pointer's number", 1], ["a number that says no pointer made it", -1]] as const) {
    test(`a click on a choice's label, after ${before}: the click it makes on the choice, with ${second}, chooses it`, async (t) => {
      await asked(t, async (page, _core, radios) => {
        const field = page.all((e) => e.localName === "textarea" && e.getAttribute("id") !== "message-text", "own answer");
        await does(page, radios[0] as FakeElement, field);
        page.now += LATER;
        const radio = radios[1] as FakeElement;
        await page.send(radio.parentNode as FakeElement, ["pointerdown", "pointerup"], { pointerId: 1 });
        for (const [on, id] of [[radio.parentNode as FakeElement, 1], [radio, pointerId]] as const) {
          const click = new FakeEvent("click", { timeStamp: page.now, pointerId: id });
          await act(async () => {
            on.dispatchEvent(click);
          });
          assert.equal(click.defaultPrevented, false, `the click on the ${on.localName}`);
        }
      });
    });
  }
}

// The page's own click() says no pointer made it. It comes after a key that was
// pressed too early and made no click, and another press once the card had
// settled, if there was one.
for (const [before, does] of [
  ["a space in the question's own answer", async (page, _radio, field) => {
    await page.send(field, ["keydown", "keyup"], { key: " " });
  }],
  ["Enter in the question's own answer, let go of once a letter was typed", async (page, _radio, field) => {
    await page.keydown(field, "Enter");
    page.now += LATER;
    await page.send(field, ["keydown", "keyup"], { key: "b" });
    await page.send(field, ["keyup"], { key: "Enter" });
  }],
  ["a space in the question's own answer, let go of once a letter was typed", async (page, _radio, field) => {
    await page.keydown(field, " ");
    page.now += LATER;
    await page.keydown(field, "b");
    await page.send(field, ["keyup"], { key: " " });
    await page.send(field, ["keyup"], { key: "b" });
  }],
  ["an arrow key on a choice, and Tab", async (page, radio) => {
    await page.send(radio, ["keydown", "keyup"], { key: "ArrowDown" });
    page.now += LATER;
    await page.send(radio, ["keydown", "keyup"], { key: "Tab" });
  }],
  ["a space on Dismiss, let go of elsewhere, and a letter", async (page, radio) => {
    await page.keydown(page.button("Dismiss"), " ");
    page.now += LATER;
    await page.send(radio, ["keyup"], { key: " " });
    await page.send(radio, ["keydown", "keyup"], { key: "b" });
  }],
  ["a space on Dismiss, still down, and a letter", async (page, radio) => {
    await page.keydown(page.button("Dismiss"), " ");
    page.now += LATER;
    await page.keydown(radio, "b");
  }],
] as [string, (page: Page, radio: FakeElement, field: FakeElement) => Promise<void>][]) {
  test(`a click made by the page's script on a question's Dismiss, after ${before}, answers`, async (t) => {
    await asked(t, async (page, core, radios) => {
      const field = page.all((e) => e.localName === "textarea" && e.getAttribute("id") !== "message-text", "own answer");
      page.now += 650;
      await does(page, radios[0] as FakeElement, field);
      page.now += LATER;
      await page.send(page.button("Dismiss"), ["click"], { pointerId: -1 });
      assert.equal(core.answers.length, 1);
    });
  });
}

test("a click that doesn't say what made it, by a mouse after an arrow key pressed too early on a question's choice, answers", async (t) => {
  await asked(t, async (page, core, radios) => {
    page.now += 650;
    await page.send(radios[0] as FakeElement, ["keydown", "keyup"], { key: "ArrowDown" });
    page.now += LATER;
    await page.clickAt(page.middle(page.button("Dismiss"), ACROSS.Deny));
    assert.equal(core.answers.length, 1);
  });
});

test("an arrow key on a question's choice, with Enter pressed too early on Dismiss and still down, chooses the next one", async (t) => {
  await asked(t, async (page, _core, radios) => {
    page.now += 650;
    await page.keydown(page.button("Dismiss"), "Enter");
    page.now += LATER;
    await page.keydown(radios[0] as FakeElement, "ArrowDown");
    const click = new FakeEvent("click", { timeStamp: page.now, pointerId: -1 });
    await act(async () => {
      (radios[1] as FakeElement).dispatchEvent(click);
    });
    assert.equal(click.defaultPrevented, false);
  });
});

test("a mouse pressed in a question's own answer, with Enter pressed too early on Dismiss and still down, may put the focus there", async (t) => {
  await asked(t, async (page) => {
    const field = page.all((e) => e.localName === "textarea" && e.getAttribute("id") !== "message-text", "own answer");
    page.now += 650;
    await page.keydown(page.button("Dismiss"), "Enter");
    page.now += LATER;
    await page.send(field, ["pointerdown"], { pointerId: 1 });
    const down = new FakeEvent("mousedown", { timeStamp: page.now });
    await act(async () => {
      field.dispatchEvent(down);
    });
    assert.equal(down.defaultPrevented, false);
  });
});

test("a space pressed too early on a question's Dismiss, let go after a mouse pressed elsewhere on the question, answers nothing", async (t) => {
  await asked(t, async (page, core, radios) => {
    page.now += 650;
    const dismiss = page.button("Dismiss");
    await page.keydown(dismiss, " ");
    page.now += LATER;
    await page.send(radios[0] as FakeElement, ["pointerdown", "pointerup"], {});
    await page.send(dismiss, ["keyup", "click"], { key: " " });
    assert.deepEqual(core.answers, []);
  });
});

test("a space pressed too early on a question's choice doesn't choose it as it's let go of", async (t) => {
  await asked(t, async (page, core, radios) => {
    page.now += 650;
    const choice = radios[2] as FakeElement;
    await page.keydown(choice, " ");
    page.now += LATER;
    await page.send(choice, ["keyup"], { key: " " });
    const click = new FakeEvent("click", { timeStamp: page.now, key: " " });
    await act(async () => {
      choice.dispatchEvent(click);
    });
    assert.ok(click.defaultPrevented);
    assert.deepEqual(core.answers, []);
  });
});

// With Option down on a Mac, the space bar types a space that doesn't break.
for (const { how, down, up } of [
  { how: "with Option down", down: "\u00a0", up: "\u00a0" },
  { how: "with Option pressed after it", down: " ", up: "\u00a0" },
  { how: "with Option let go of before it", down: "\u00a0", up: " " },
]) {
  test(`a space pressed too early on a question's Dismiss, ${how}, answers nothing, and the next one does`, async (t) => {
    await asked(t, async (page, core) => {
      page.now += 650;
      const dismiss = page.button("Dismiss");
      await page.send(dismiss, ["keydown"], { key: down, code: "Space" });
      page.now += LATER;
      await page.send(dismiss, ["keyup", "click"], { key: up, code: "Space" });
      assert.deepEqual(core.answers, []);
      await page.send(dismiss, ["keydown", "keyup", "click"], { key: "\u00a0", code: "Space" });
      assert.equal(core.answers.length, 1);
    });
  });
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

test("a click on a choice of a question that has just come is cancelled, so the browser doesn't choose it either", async (t) => {
  await asked(t, async (page, _core, radios) => {
    const event = new FakeEvent("click", { timeStamp: page.now });
    await act(async () => {
      (radios[1]?.parentNode as FakeElement).dispatchEvent(event);
    });
    assert.ok(event.defaultPrevented);
  });
});

test("an arrow key in the question's own answer still moves the caret as the question has just come", async (t) => {
  await asked(t, async (page) => {
    const field = page.all((e) => e.localName === "textarea" && e.getAttribute("id") !== "message-text", "own answer");
    const event = new FakeEvent("keydown", { timeStamp: page.now, key: "ArrowLeft" });
    await act(async () => {
      field.dispatchEvent(event);
    });
    assert.equal(event.defaultPrevented, false);
  });
});

test("a click with no press of its own, soon after an arrow key's scroll, waits for the question to settle", async (t) => {
  await asked(t, async (page, core, radios) => {
    page.now += LATER;
    await page.move("ArrowDown", radios[0] as FakeElement, radios[1] as FakeElement, 40);
    page.now += 300;
    await page.press(page.button("Dismiss"));
    assert.deepEqual(core.answers, [], "300 milliseconds after the scroll");
    page.now += LATER;
    await page.press(page.button("Dismiss"));
    assert.equal(core.answers.length, 1);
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
    const core = waitingCore();
    core.items.set("asks", messages(40));
    core.cards.set("asks", card("r1", 3));
    await withPage(t, core, async (page) => {
      await page.midway("asks");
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
  const core = waitingCore();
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
  const core = waitingCore();
  core.items.set("alpha", messages(12));
  core.tasks = [task("alpha", 0)];
  await withPage(t, core, async (page) => {
    await page.select("alpha");
    await page.scrollTo(-60);
    const read = () => page.layout.rect(page.all((e) => e.getAttribute("data-item") === "m11", "item")).top;
    const before = read();
    core.items.set("alpha", messages(13));
    await page.refresh();
    assert.equal(read(), before);
  });
});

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
            }, 8);
          }
        }
      }
    }
  });
}

for (const name of ["Send answer", "Dismiss"] as const) {
  test(`a question moved with no change to the page's elements, in mid-press or not: ${name} takes neither that press nor one within 700 ms, and then does`, async (t) => {
    withFocus(t);
    await asked(t, async (page, core, radios) => {
      // A font that arrives wraps the text of the permission card above, at the same width.
      core.tasks = [task("asks", 9, PERMISSION), task("other", 1, PERMISSION)];
      core.cards.set("other", card("r1", 3));
      await page.refresh();
      await page.scrollTo(250);
      page.now += LATER;
      await pickAt(page, page.middle(radios[1]?.parentNode as FakeElement, 50));
      const at = () => page.middle(page.button(name), name === "Dismiss" ? ACROSS.Deny : ACROSS["Allow once"]);
      page.now += LATER;
      const field = page.all((e) => e.getAttribute("id") === "message-text", "message text field");
      dom.document.activeElement = field;
      const before = page.layout.rect(page.button(name)).top;
      const on = await page.down(at());
      assert.equal(on, page.button(name));
      await page.resize(1);
      assert.notEqual(page.layout.rect(on).top, before, "the resize moved it");
      page.now += LATER;
      await page.up(on);
      assert.ok(dom.document.activeElement === field, "the focus goes back to the message box");
      assert.deepEqual(core.answers, [], "moved in mid-press");
      await page.resize(2);
      page.now += 699;
      await page.clickAt(at());
      assert.deepEqual(core.answers, [], "699 ms after the resize");
      page.now += 1;
      await page.clickAt(at());
      assert.equal(core.answers.length, 1, "700 ms after it");
    });
  });

  test(`a mouse held on a question's ${name}, then a key pressed on the card: the focus goes back as the card moves, and a key pressed later answers nothing`, async (t) => {
    withFocus(t);
    for (const key of [" ", "Enter"]) {
      for (const typing of [true, false]) {
        await asked(t, async (page, core, radios) => {
          page.now += LATER;
          await pickAt(page, page.middle(radios[1]?.parentNode as FakeElement, 50));
          await page.scrollTo(250);
          page.now += LATER;
          const before = typing ? dom.document.createElement("textarea") : dom.document.body;
          dom.document.activeElement = before;
          const el = page.button(name);
          const top = page.layout.rect(el).top;
          const on = await page.down(page.middle(el, name === "Dismiss" ? ACROSS.Deny : ACROSS["Allow once"]));
          assert.ok(on === el && dom.document.activeElement === el, "the press brings the focus");
          await page.send(el, ["keydown", "keyup"], { key: "Shift" });
          await page.shifted(40);
          assert.notEqual(page.layout.rect(el).top, top, "the card moved");
          const after = dom.document.activeElement;
          await page.up(el);
          page.now += LATER;
          await strikeFocused(page, key);
          assert.deepEqual(core.answers, [], `${key === " " ? "Space" : key} pressed later answers the card`);
          assert.ok(after === before, "the focus is where it was before the press");
        });
      }
    }
  });
}

test("a mouse held in a question's answer field, then a key typed there: the focus stays there as the card moves", async (t) => {
  withFocus(t);
  await asked(t, async (page) => {
    page.now += LATER;
    dom.document.activeElement = dom.document.createElement("textarea");
    const field = page.all((e) => e.localName === "textarea" && e.getAttribute("id") !== "message-text", "own answer");
    await page.send(field, ["pointerdown", "mousedown"], {});
    field.focus();
    await page.send(field, ["keydown", "keyup"], { key: "a" });
    const top = page.layout.rect(field).top;
    await page.shifted(40);
    assert.notEqual(page.layout.rect(field).top, top, "the card moved");
    assert.ok(dom.document.activeElement === field);
  });
});

test("a mouse held on a question's choice, then a finger tapping the answer field: the focus stays there as the card moves", async (t) => {
  withFocus(t);
  await asked(t, async (page, _core, radios) => {
    page.now += LATER;
    dom.document.activeElement = dom.document.createElement("textarea");
    const [first] = radios as [FakeElement];
    const field = page.all((e) => e.localName === "textarea" && e.getAttribute("id") !== "message-text", "own answer");
    await page.send(first, ["pointerdown", "mousedown"], {});
    first.focus();
    await page.send(field, ["pointerdown", "pointerup", "mousedown"], { pointerId: 5 });
    field.focus();
    const top = page.layout.rect(field).top;
    await page.shifted(40);
    assert.notEqual(page.layout.rect(field).top, top, "the card moved");
    assert.ok(dom.document.activeElement === field);
  });
});

test("a mouse held on a question's choice, then an arrow key to the next one: the focus stays there as the card moves", async (t) => {
  withFocus(t);
  await asked(t, async (page, _core, radios) => {
    page.now += LATER;
    dom.document.activeElement = dom.document.createElement("textarea");
    const [first, second] = radios as [FakeElement, FakeElement];
    await page.send(first, ["pointerdown", "mousedown"], {});
    first.focus();
    assert.ok((await page.move("ArrowDown", first, second, 0)) === second, "the arrow key moves on");
    second.focus();
    const top = page.layout.rect(second).top;
    page.now += LATER;
    await page.shifted(40);
    assert.notEqual(page.layout.rect(second).top, top, "the card moved");
    assert.ok(dom.document.activeElement === second);
  });
});

test("a mouse held on a question's choice, then an arrow key to the next one and another back: the focus stays there as the card moves", async (t) => {
  withFocus(t);
  await asked(t, async (page, _core, radios) => {
    page.now += LATER;
    dom.document.activeElement = dom.document.createElement("textarea");
    const [first, second] = radios as [FakeElement, FakeElement];
    await page.send(first, ["pointerdown", "mousedown"], {});
    first.focus();
    assert.ok((await page.move("ArrowDown", first, second, 0)) === second, "the arrow key moves on");
    second.focus();
    assert.ok((await page.move("ArrowUp", second, first, 0)) === first, "the arrow key moves back");
    first.focus();
    const top = page.layout.rect(first).top;
    page.now += LATER;
    await page.shifted(40);
    assert.notEqual(page.layout.rect(first).top, top, "the card moved");
    assert.ok(dom.document.activeElement === first);
  });
});

test("a mouse held on a question's Send answer, then a finger and an arrow key on its choices, then the mouse's second button pressed there: the focus goes back to the choice as the card moves", async (t) => {
  withFocus(t);
  await asked(t, async (page, core, radios) => {
    page.now += LATER;
    dom.document.activeElement = dom.document.createElement("textarea");
    const [first, second] = radios as [FakeElement, FakeElement];
    const el = page.button("Send answer");
    await page.send(el, ["pointerdown", "mousedown"], {});
    el.focus();
    await page.send(first, ["pointerdown"], { pointerId: 5 });
    first.focus();
    assert.ok((await page.move("ArrowDown", first, second, 0)) === second, "the arrow key moves on");
    second.focus();
    const event = new FakeEvent("mousedown", { timeStamp: page.now, buttons: 3 });
    await act(async () => {
      el.dispatchEvent(event);
    });
    assert.ok(!event.defaultPrevented);
    el.focus();
    const top = page.layout.rect(el).top;
    page.now += LATER;
    await page.shifted(40);
    assert.notEqual(page.layout.rect(el).top, top, "the card moved");
    assert.ok(dom.document.activeElement === second, "the focus is where the arrow key put it");
    assert.deepEqual(core.answers, []);
  });
});

test("a mouse held on a question's choice, then an arrow key that repeats, held since before: the focus goes back as the card moves", async (t) => {
  withFocus(t);
  await asked(t, async (page, _core, radios) => {
    page.now += LATER;
    const before = dom.document.createElement("textarea");
    dom.document.activeElement = before;
    const [first, second] = radios as [FakeElement, FakeElement];
    await page.send(first, ["pointerdown", "mousedown"], {});
    first.focus();
    assert.ok((await page.move("ArrowDown", first, second, 0, true)) === first, "the arrow key moves nothing");
    const top = page.layout.rect(first).top;
    await page.shifted(40);
    assert.notEqual(page.layout.rect(first).top, top, "the card moved");
    assert.ok(dom.document.activeElement === before, "the focus is where it was before the press");
  });
});

// chosen is the elements that hold the two ends of the text selected on the
// page, or the one a press put a caret in, or nothing. Only the tests set it.
let chosen: FakeElement[] = [];
Reflect.set(dom.document, "getSelection", () => ({
  type: ["None", "Caret", "Range"][chosen.length],
  containsNode: (node: FakeElement, partly: boolean) => {
    const held = chosen.filter((end) => node.contains(end));
    return partly ? held.length > 0 : held.length === 2;
  },
}));

// dragged shows a question under a permission request, with the focus in a text
// field, presses the mouse on the question's words and selects from there to
// what ends gives. It gives the question, its words and the field.
async function dragged(t: TestContext, ends: (page: Page, words: FakeElement) => FakeElement[], body: (page: Page, core: FakeCore, el: { card: FakeElement; words: FakeElement; field: FakeElement; radios: FakeElement[] }) => Promise<void>): Promise<void> {
  withFocus(t);
  t.after(() => {
    chosen = [];
  });
  await asked(t, async (page, core, radios) => {
    core.cards.set("other", card("r1", 3));
    core.tasks = [task("asks", 9, PERMISSION), task("other", 1, PERMISSION)];
    await page.refresh();
    await page.scrollTo(250);
    page.now += LATER;
    const field = dom.document.createElement("textarea");
    dom.document.activeElement = field;
    const held = page.all((e) => e.hasClass("question-card"), "question");
    const words = elements(held).filter((e) => e.textContent === "Which one?").at(-1) as FakeElement;
    await page.send(words, ["pointerdown", "mousedown"], {});
    held.focus();
    chosen = ends(page, words);
    await body(page, core, { card: held, words, field, radios });
  });
}

const resized = (page: Page) => page.resize(1);
for (const [what, key, move, out] of [
  ["as the card moves", undefined, resized, false],
  ["then Shift pressed, as the card moves", "Shift", resized, false],
  ["on past the conversation's edge, which scrolls it", undefined, (page: Page) => page.shifted(40), true],
] as const) {
  test(`a question's words selected with the mouse, ${what}: the selection stays, and a key pressed later answers nothing`, async (t) => {
    const ends = (page: Page, words: FakeElement) => [words, out ? page.all((e) => e.getAttribute("data-item") === "m39", "message above") : words];
    await dragged(t, ends, async (page, core, { card: held, words }) => {
      if (key !== undefined) {
        await page.send(held, ["keydown", "keyup"], { key });
      }
      const { top } = page.layout.rect(words);
      await move(page);
      assert.notEqual(page.layout.rect(words).top, top, "the card moved");
      assert.ok(dom.document.activeElement === held, "the focus stays on the question, or the selection would end");
      await page.send(words, ["pointerup", "click"], {});
      page.now += LATER;
      for (const later of [" ", "Enter"]) {
        await strikeFocused(page, later);
      }
      assert.deepEqual(core.answers, []);
    });
  });
}

test("a mouse held on a question as it moves: the focus goes back unless the press is on its words and some of them are selected", async (t) => {
  const button = (page: Page) => page.button("Send answer");
  const above = (page: Page) => page.all((e) => e.getAttribute("data-item") === "m39", "message above");
  const none = (_page: Page, words: FakeElement) => [words];
  const inside = (_page: Page, words: FakeElement) => [words, words];
  const elsewhere = (page: Page) => [above(page), above(page)];
  for (const [what, ends, pressed] of [
    ["its words, nothing selected", none, undefined],
    ["its words, text selected elsewhere", elsewhere, undefined],
    ["Send answer, its words selected", inside, button],
    ["Send answer, text selected elsewhere", elsewhere, button],
    ["a choice, its words selected", inside, (_page: Page, radios: FakeElement[]) => radios[1] as FakeElement],
    ["the answer field, its words selected", inside, (page: Page) => page.all((e) => e.localName === "textarea" && e.getAttribute("id") !== "message-text", "own answer")],
  ] as const) {
    await dragged(t, ends, async (page, core, { words, field, radios }) => {
      const on = pressed?.(page, radios) ?? words;
      if (on !== words) {
        await page.send(words, ["pointerup"], {});
        field.focus();
        await page.send(on, ["pointerdown", "mousedown"], {});
        on.focus();
      }
      const { top } = page.layout.rect(words);
      await page.resize(1);
      assert.notEqual(page.layout.rect(words).top, top, "the card moved");
      assert.ok(dom.document.activeElement === field, `${what}: the focus goes back`);
      await page.send(on, ["pointerup", "click"], {});
      assert.deepEqual(core.answers, [], what);
    });
  }
});

for (const choices of [4, 8]) {
  test(`a request that comes above a question of ${choices} choices, with the person scrolled up and the pointer anywhere, leaves the line being read and answers nothing`, async (t) => {
    for (const up of [20, 60, 200]) {
      for (let y = 400; y <= 690; y += 29) {
        const core = waitingCore();
        core.items.set("other", messages(12));
        core.questions.set("other", question(choices));
        await withPage(t, core, async (page) => {
          await page.select("other");
          await page.turned(-up);
          const at = { x: 50, y };
          await page.point(at);
          const line = () => page.layout.rect(page.all((e) => e.getAttribute("data-item") === "m11", "m11")).top;
          const read = line();
          core.cards.set("other", card("r1", 3));
          await page.refresh();
          assert.equal(line(), read, `scrolled up ${up}, the pointer at ${y}`);
          page.now += AT_ONCE;
          await page.clickAt(at);
          assert.deepEqual(core.answers, [], `scrolled up ${up}, the pointer at ${y}`);
        });
      }
    }
  });
}

test("a turn of the wheel by a few pixels scrolls a card at the conversation's end, and its buttons still take a click", async (t) => {
  const core = waitingCore();
  core.items.set("other", messages(12));
  core.cards.set("other", card("r1", 3));
  await withPage(t, core, async (page) => {
    await page.select("other");
    page.now += LATER;
    const from = page.layout.region.scrollTop;
    await page.turned(-3);
    assert.equal(page.layout.region.scrollTop, from - 3);
    page.now += AT_ONCE;
    await page.clickAt(page.middle(page.button("Deny"), ACROSS.Deny));
    assert.equal(core.answers.length, 1);
  });
});

// lidOver has a request's button stand under the button to the newest end, as in a
// narrow window, and the pointer rest on that one, over the request's.
async function lidOver(page: Page, name: ButtonName, says: string, x: number = ACROSS[name], end = name === "Deny" ? 210 : 100): Promise<Point> {
  page.layout.lidEnd = end;
  const edge = page.layout.rect(page.layout.region).bottom;
  await page.turned(page.layout.rect(page.button(name)).bottom - (edge - 8));
  page.now += LATER;
  const at = page.middle(page.button(name), x);
  assert.ok(page.layout.hit(at.x, at.y) === page.button(says), `the pointer rests on ${says}`);
  await page.point(at);
  return at;
}

const lidOf = (page: Page) => page.find((e) => e.hasClass("to-newest"))[0];
const roomLeft = (page: Page) => page.find((e) => e.hasClass("card-room") || e.hasClass("card-room-below")).reduce((sum, e) => sum + page.layout.height(e), 0);

function twoWait(): FakeCore {
  const core = new FakeCore();
  core.tasks = [task("alpha", 0, PERMISSION)];
  core.items.set("alpha", messages(12));
  core.cards.set("alpha", card("r1", 4));
  core.questions.set("alpha", question(5));
  return core;
}

// overIt types an answer and has the question end, which leaves a card that only
// keeps the words.
async function overIt(core: FakeCore, page: Page): Promise<void> {
  const answer = page.find((e) => e.localName === "textarea" && e.getAttribute("id") !== "message-text")[0] as FakeElement;
  Reflect.set(answer, "value", "MariaDB, please");
  await page.send(answer, ["input"], {});
  core.questions.delete("alpha");
  await page.refresh();
}

for (const says of ["Waiting on you", "Newest messages"]) {
  for (const name of BUTTONS) {
    test(`${says} going away by itself from over ${name}: a press meant for it answers nothing`, async (t) => {
      const core = twoWait();
      await withPage(t, core, async (page) => {
        await page.select("alpha");
        if (says === "Newest messages") {
          await overIt(core, page);
        }
        const at = await lidOver(page, name, says);
        if (says === "Waiting on you") {
          core.questions.delete("alpha");
          await page.refresh();
        } else {
          await page.enter(page.button("Close"));
        }
        // The room lowers the request's button, partly out of view, so the button to
        // the newest end comes back over it and a press does what it was meant for.
        assert.ok(roomLeft(page) > 0, "room is left");
        assert.ok(page.layout.hit(at.x, at.y) !== page.button(name), `${name} isn't under the pointer`);
        page.now += AT_ONCE;
        await page.clickAt(at);
        assert.deepEqual(core.answers, [], "clicked at once");
        page.now += LATER;
        await page.clickAt(at);
        assert.deepEqual(core.answers, [], "clicked later without moving the pointer");
        page.now += LATER;
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.equal(core.answers.length, 1, "a press on the button itself answers");
      });
    });
  }
}

// The part of Allow once is narrower than a finger's room, so the button still
// stands close to all of it.
for (const [name, end, x] of [["Deny", 269, 130], ["Allow once", 144, 3]] as const) {
  test(`Newest messages turning into the narrower Waiting on you uncovers a part of ${name}: a press there answers nothing`, async (t) => {
    const core = twoWait();
    await withPage(t, core, async (page) => {
      await page.select("alpha");
      await overIt(core, page);
      const at = await lidOver(page, name, "Newest messages", x, end);
      core.questions.set("alpha", { ...question(5), id: "q2" });
      await page.refresh();
      assert.equal(lidOf(page)?.textContent, "Waiting on you");
      page.now += AT_ONCE;
      await page.clickAt(at);
      assert.deepEqual(core.answers, [], "clicked at once");
      page.now += LATER;
      await page.clickAt(at);
      assert.deepEqual(core.answers, [], "clicked later without moving the pointer");
    });
  });
}

test("Waiting on you going away by itself with the mouse beside it and beside Deny leaves the card in its place", async (t) => {
  const core = twoWait();
  await withPage(t, core, async (page) => {
    page.layout.under = 60;
    await page.select("alpha");
    const deny = () => page.layout.rect(page.button("Deny"));
    page.layout.lidEnd = deny().right + 10 + 129;
    await page.turned(deny().bottom - (page.layout.rect(page.layout.region).bottom - 8));
    page.now += LATER;
    await page.point({ x: deny().right + 5, y: page.middle(page.button("Deny"), 0).y });
    const before = deny().top;
    core.questions.delete("alpha");
    await page.refresh();
    assert.ok(lidOf(page) === undefined, "it's gone");
    assert.equal(deny().top, before, "Deny stays where it was");
    assert.equal(roomLeft(page), 0, "no room is left");
  });
});

// A finger's tap that lands on no button goes to one close by.
for (const [name, where] of [["Deny", "beside"], ["Deny", "under"], ["Allow once", "under"]] as const) {
  test(`Waiting on you going away from close ${where} ${name}: a tap meant for it answers nothing`, async (t) => {
    const core = twoWait();
    await withPage(t, core, async (page) => {
      // Something under the cards, so the request stays where it is as the question goes.
      page.layout.under = 60;
      await page.select("alpha");
      const button = () => page.layout.rect(page.button(name));
      const edge = page.layout.rect(page.layout.region).bottom;
      const lid = () => page.layout.rect(lidOf(page)?.childNodes[0] as FakeElement);
      page.layout.lidEnd = where === "beside" ? button().right + 4 + 129 : button().right;
      await page.turned(button().bottom - (edge - (where === "beside" ? 8 : 8 + 32 + 4)));
      page.now += LATER;
      const at = where === "beside" ? { x: lid().left + 3, y: page.middle(page.button(name), 0).y } : { x: ACROSS[name], y: lid().top + 3 };
      assert.ok(page.layout.hit(at.x, at.y) === page.button("Waiting on you"), "it's there");
      core.questions.delete("alpha");
      await page.refresh();
      assert.ok(lidOf(page) === undefined, "it's gone");
      page.now += SETTLED - 50;
      await page.tap(at);
      assert.deepEqual(core.answers, [], "tapped at once");
      page.now += LATER;
      await page.tap(page.middle(page.button(name), ACROSS[name]));
      assert.equal(core.answers.length, 1, "a tap on the button itself answers");
    });
  });
}

for (const name of BUTTONS) {
  for (const how of ["pressed", "scrolled away with the wheel"]) {
    test(`Waiting on you ${how} from over ${name}: the card takes no press for 700 ms and stays where that put it`, async (t) => {
      const core = twoWait();
      core.questions.clear();
      await withPage(t, core, async (page) => {
        await page.select("alpha");
        await page.scrollTo(-60);
        page.layout.lidEnd = name === "Deny" ? 210 : 100;
        page.now += LATER;
        const at = page.middle(lidOf(page)?.childNodes[0] as FakeElement, ACROSS[name]);
        await page.point(at);
        await (how === "pressed" ? page.clickAt(at) : page.turned(60));
        assert.ok(lidOf(page) === undefined, "it's gone");
        assert.ok(page.layout.hit(at.x, at.y) === page.button(name), `${name} is under the pointer`);
        assert.equal(roomLeft(page), 0, "no room is left");
        page.now += SETTLED - 10;
        await page.clickAt(at);
        assert.deepEqual(core.answers, [], "clicked too soon");
        page.now += LATER;
        await page.clickAt(at);
        assert.equal(core.answers.length, 1, "clicked later");
      });
    });
  }
}

test("the button to the newest end takes no press for 700 ms after it comes", async (t) => {
  const core = twoWait();
  core.questions.clear();
  await withPage(t, core, async (page) => {
    await page.select("alpha");
    await page.scrollTo(-60);
    const at = page.middle(lidOf(page)?.childNodes[0] as FakeElement, 750);
    page.now += SETTLED - 10;
    await page.clickAt(at);
    assert.ok(lidOf(page) !== undefined, "too soon: the view stays");
    page.now += 20;
    await page.clickAt(at);
    assert.ok(lidOf(page) === undefined, "it went to the end");
  });
});

test("the button to the newest end going away with the focus gives it to the conversation's column, where Enter answers nothing", async (t) => {
  withFocus(t);
  const core = twoWait();
  core.questions.clear();
  await withPage(t, core, async (page) => {
    await page.select("alpha");
    await page.scrollTo(-60);
    (lidOf(page)?.childNodes[0] as FakeElement).focus();
    await page.shifted(60);
    assert.ok(lidOf(page) === undefined, "the End key took the view there");
    const on = dom.document.activeElement;
    assert.ok(on === page.layout.region, `the focus is on ${on?.localName}.${on?.className}`);
    page.now += LATER;
    await page.enter(on as FakeElement);
    assert.deepEqual(core.answers, []);
    // Without the focus on it, nothing takes the focus from where it is.
    await page.scrollTo(-60);
    const field = page.all((e) => e.getAttribute("id") === "message-text", "message text field");
    field.focus();
    await page.shifted(60);
    assert.ok(lidOf(page) === undefined && dom.document.activeElement === field, "the focus stays in the message box");
  });
});

test("a key that scrolls, pressed on the main area, goes to the conversation's column, and any other doesn't", async (t) => {
  withFocus(t);
  const core = twoWait();
  await withPage(t, core, async (page) => {
    await page.select("alpha");
    for (const [key, goes] of [["PageUp", true], ["End", true], [" ", true], ["a", false], ["Enter", false]] as const) {
      page.layout.main.focus();
      await page.keydown(page.layout.main, key);
      assert.ok(dom.document.activeElement === (goes ? page.layout.region : page.layout.main), key);
    }
    const field = page.all((e) => e.getAttribute("id") === "message-text", "message text field");
    field.focus();
    await page.keydown(field, "End");
    assert.ok(dom.document.activeElement === field, "a key in the message box stays there");
  });
});

// On a low window the conversation scrolls as one. LOW_VIEW is such a window's height.
// What scrolls is 320 pixels high there, under the header.
const LOW_VIEW = HEAD + 320;

// low opens a conversation in a low window, by pixels further down than its newest
// end, or at the message box.
async function low(page: Page, by: number | "box"): Promise<void> {
  Object.assign(page.layout, { low: true, view: LOW_VIEW });
  await page.select("alpha");
  await (by === "box" ? page.turned(9999) : page.scrollTo(by));
  page.now += LATER;
}

const messageField = (page: Page) => page.all((e) => e.getAttribute("id") === "message-text", "message text field");

// Each thing that can move a waiting card there, by itself.
const CHANGES: [string, (core: FakeCore) => void, (core: FakeCore, page: Page) => void | Promise<void>][] = [
  ["a request coming", (core) => core.cards.clear(), (core) => void core.cards.set("alpha", card("r2", 3))],
  ["a request's text getting longer", () => {}, (core) => void core.cards.set("alpha", card("r1", 7))],
  ["messages coming", () => {}, (core) => void core.items.set("alpha", messages(15))],
  ["a question under the request going", (core) => void core.questions.set("alpha", question(5)), (core) => void core.questions.delete("alpha")],
];

for (const [what, before, change] of CHANGES) {
  for (const by of [0, -30, "box"] as const) {
    const where = by === "box" ? "at the message box" : by === 0 ? "at the end" : "scrolled up";
    test(`on a low window ${where}, ${what} with the pointer anywhere: a press without moving it answers only a button it was on already`, async (t) => {
      let shown = 0;
      for (const [i, name] of BUTTONS.entries()) {
        for (let y = 6 + 23 * i; y < LOW_VIEW; y += 46) {
          const core = twoWait();
          core.questions.clear();
          core.cards.set("alpha", card("r1", 3));
          before(core);
          await withPage(t, core, async (page) => {
            await low(page, by);
            const at = { x: ACROSS[name], y };
            await page.point(at);
            const on = page.layout.hit(at.x, at.y);
            const box = () => page.layout.rect(page.all((e) => e.hasClass("conversation-foot"), "the message box")).top;
            const stood = box();
            await change(core, page);
            await page.refresh();
            await page.frame();
            const says = `${name}, the pointer at ${y}`;
            if (by === "box") {
              assert.equal(box(), stood, `the box stays: ${says}`);
            }
            const card = page.button(name);
            const inView = page.layout.rect(card);
            shown += inView.bottom > 0 && inView.top < page.layout.seen ? 1 : 0;
            for (const later of [AT_ONCE, LATER]) {
              page.now += later;
              await page.clickAt(at);
              if (!BUTTONS.some((own) => own === on.textContent)) {
                assert.deepEqual(core.answers, [], `${later} ms later: ${says}`);
              }
            }
          });
        }
      }
      // One that comes while the person is scrolled up, or at the box, may be out of view.
      if (by === 0) {
        assert.ok(shown > 0, "the card shows");
      }
    });
  }
}

// A window gets low as it's made lower, and stops being low as it's made wider, with
// its height as it was.
for (const [getting, from, to] of [
  ["getting low", { low: false, view: VIEW_HEIGHT }, { low: true, view: LOW_VIEW }],
  ["no longer low", { low: true, view: 630 }, { low: false, view: 630 }],
] as const) {
  for (const typing of [false, true]) {
    for (const name of BUTTONS) {
      test(`on a window ${getting}, ${typing ? "typing, " : ""}the pointer where ${name} comes: a press there answers nothing, and one on the button does`, async (t) => {
        withFocus(t);
        // Where the button comes with the pointer out of the way.
        let at: Point = { x: ACROSS[name], y: 0 };
        for (const pointed of [false, true]) {
          const core = twoWait();
          core.questions.clear();
          core.cards.set("alpha", card("r1", 3));
          await withPage(t, core, async (page) => {
            Object.assign(page.layout, from);
            await page.select("alpha");
            if (typing) {
              await page.turned(9999);
              messageField(page).focus();
            }
            page.now += LATER;
            if (pointed) {
              await page.point(at);
              assert.ok(page.layout.hit(at.x, at.y) !== page.button(name), `${name} isn't there yet`);
            }
            Object.assign(page.layout, to);
            await page.refresh();
            await page.frame();
            const r = page.layout.rect(page.button(name));
            if (!pointed) {
              at = { x: ACROSS[name], y: (r.top + r.bottom) / 2 };
              assert.ok(page.layout.hit(at.x, at.y) === page.button(name), `${name} comes into view, at ${at.y}`);
              return;
            }
            assert.ok(roomLeft(page) > 0 && (r.bottom < at.y || r.top > at.y), "the button keeps clear of the pointer");
            for (const later of [AT_ONCE, LATER]) {
              page.now += later;
              await page.clickAt(at);
              assert.deepEqual(core.answers, [], `${later} ms later`);
            }
            page.now += LATER;
            await page.clickAt(page.middle(page.button(name), ACROSS[name]));
            assert.equal(core.answers.length, 1, "a press on the button answers");
          });
        }
      });
    }
  }
}

for (const name of BUTTONS) {
  test(`on a low window a request that comes while the person types, with the pointer where ${name} would come: the field stays, a press there answers nothing, and one on the button does`, async (t) => {
    withFocus(t);
    const core = twoWait();
    core.questions.clear();
    const request = core.cards.get("alpha") as Card;
    // Where the button comes with the pointer out of the way.
    let at: Point = { x: ACROSS[name], y: 0 };
    for (const pointed of [false, true]) {
      core.cards.clear();
      await withPage(t, core, async (page) => {
        await low(page, "box");
        messageField(page).focus();
        const top = page.layout.rect(messageField(page)).top;
        if (pointed) {
          await page.point(at);
        }
        core.cards.set("alpha", request);
        await page.refresh();
        assert.equal(page.layout.rect(messageField(page)).top, top, "the field stays");
        assert.ok(dom.document.activeElement === messageField(page), "and keeps the focus");
        const r = page.layout.rect(page.button(name));
        if (!pointed) {
          at = { x: ACROSS[name], y: (r.top + r.bottom) / 2 };
          assert.ok(page.layout.hit(at.x, at.y) === page.button(name), `${name} comes into view, at ${at.y}`);
          return;
        }
        assert.ok(roomLeft(page) > 0 && r.bottom < at.y, "the button went up, clear of the pointer");
        for (const later of [AT_ONCE, LATER]) {
          page.now += later;
          await page.clickAt(at);
        }
        assert.deepEqual(core.answers, []);
        await page.scrollTo(0);
        page.now += LATER;
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.equal(core.answers.length, 1, "a press on the button answers");
      });
    }
  });

  test(`on a low window with ${name} under the strip, a question under the request going: the strip stays, and a press on it answers nothing`, async (t) => {
    const core = twoWait();
    await withPage(t, core, async (page) => {
      // Something under the cards, so the request stays where it is as the question goes.
      page.layout.under = 60;
      await low(page, 0);
      await page.turned(page.layout.rect(page.button(name)).bottom - (LOW_VIEW - 2));
      page.now += LATER;
      const at = { x: ACROSS[name], y: LOW_VIEW - 15 };
      assert.ok(page.layout.hit(at.x, at.y).hasClass("to-newest"), "the pointer rests on the strip");
      await page.point(at);
      const stood = page.layout.rect(page.button(name)).top;
      core.questions.delete("alpha");
      await page.refresh();
      assert.ok(page.layout.hit(at.x, at.y).hasClass("to-newest"), "it's still there");
      assert.equal(page.layout.rect(page.button(name)).top, stood, "and the button stays under it");
      page.now += AT_ONCE;
      await page.clickAt(at);
      page.now += LATER;
      await page.clickAt(at);
      assert.deepEqual(core.answers, []);
    });
  });
}

// The message that waits, at the conversation's end, and its buttons.
const heldMessage = (id: string): Held => ({ id, state: "waiting", text: "And the docs.", declined: [], created: "2026-11-30T10:06:00Z" });

const NOW = "/api/tasks/alpha/held/h1/send";
// Each button: what the session does while it shows, where it is across, and what
// a press on it sends.
const ON_HELD = [
  ["Interrupt and send now", {}, 50, `POST ${NOW} {"mode":"interrupt","request":""}`],
  ["Decline and send", PERMISSION, 50, `POST ${NOW} {"mode":"decline","request":"r1"}`],
  ["Withdraw", {}, 158, "DELETE /api/tasks/alpha/held?message=h1"],
] as const;

for (const [name, mark, x, sends] of ON_HELD) {
  // holding is a core whose session is open with the message held or not.
  const holding = (held: boolean): FakeCore => {
    const core = new FakeCore();
    core.tasks = [task("alpha", 0, { ...mark, ...(held ? { held: heldMessage("h1") } : {}) })];
    core.items.set("alpha", messages(12));
    if (name === "Decline and send") {
      core.cards.set("alpha", card("r1", 2));
    }
    return core;
  };

  test(`${name} takes no press for ${SETTLED} ms after the waiting message comes`, async (t) => {
    const core = holding(false);
    await withPage(t, core, async (page) => {
      await page.select("alpha");
      core.tasks = holding(true).tasks;
      await page.refresh();
      const at = page.middle(page.button(name), x);
      for (const wait of [0, 180, SETTLED - 181]) {
        page.now += wait;
        await page.clickAt(at);
        await page.type(page.button(name), "Enter");
        assert.deepEqual(core.sent, [], "too soon");
      }
      page.now += 1;
      await page.clickAt(at);
      assert.deepEqual(core.sent, [sends]);
    });
  });

  test(`${name} takes no press for ${SETTLED} ms after it moves, nor one begun before that`, async (t) => {
    const core = holding(true);
    await withPage(t, core, async (page) => {
      await page.select("alpha");
      const was = page.middle(page.button(name), x);
      const on = await page.down(was);
      assert.ok(on === page.button(name), "the pointer is on it");
      // The window gets another size, and the conversation's end with it. With an
      // open card the page keeps its place then, so it's scrolled by no one instead.
      if (name === "Decline and send") {
        await page.shifted(-20);
      } else {
        await page.resize(1);
      }
      const at = page.middle(page.button(name), x);
      assert.notEqual(at.y, was.y, "it moved");
      await page.up(on);
      assert.deepEqual(core.sent, [], "begun before the move");
      page.now += SETTLED - 1;
      await page.clickAt(at);
      assert.deepEqual(core.sent, [], "too soon after the move");
      page.now += 1;
      await page.clickAt(at);
      assert.deepEqual(core.sent, [sends]);
    });
  });

  test(`a press where ${name} just was reaches nothing as the waiting message becomes an ordinary one`, async (t) => {
    const prompt: Item = { id: "p1", kind: "prompt", time: "2026-11-30T10:07:00Z", text: "And the docs." };
    const answers = messages(3).map((item, i) => ({ ...item, id: `a${i}`, text: `Answer ${i}.` }));
    // What comes with it: nothing, answers, or a card, whose buttons stand here
    // just where this one was across. A declined request's card goes with it, and
    // the messages move down into its room, and a link in one can come there.
    for (const [what, more, asks] of [
      ["nothing else", [], false],
      ["an answer", answers.slice(0, 1), false],
      ["three answers", answers, false],
      ["a request", [], true],
    ] as const) {
      for (const under of [0, 30, 60, 90, 120]) {
        const core = holding(true);
        await withPage(t, core, async (page) => {
          page.layout.below = under;
          await page.select("alpha");
          const at = page.middle(page.button(name), x);
          const reached: string[] = [];
          page.root.addEventListener("click", ((e: FakeEvent) => {
            for (let n = e.target; n instanceof FakeElement; n = n.parentNode) {
              if (n.localName === "button" || n.localName === "a") {
                reached.push(n.textContent || n.className);
              }
            }
          }) as never);
          core.tasks = [task("alpha", 0, asks ? PERMISSION : {})];
          core.items.set("alpha", [...messages(12), prompt, ...more]);
          core.cards.delete("alpha");
          if (asks) {
            core.cards.set("alpha", card("r2", 2));
          }
          await page.refresh();
          assert.equal(page.find((e) => e.hasClass("held")).length, 0, "it's an ordinary message now");
          for (const wait of [0, 180, SETTLED - 181]) {
            page.now += wait;
            await page.clickAt(at);
            assert.deepEqual([reached, core.sent, core.answers], [[], [], []], `with ${what}, ${under} pixels under a card's buttons`);
          }
        });
      }
    }
  });
}

test("a press on Interrupt and send now that ends once it says Decline and send does neither, and the new button waits its time", async (t) => {
  const core = new FakeCore();
  const held = heldMessage("h1");
  core.tasks = [task("alpha", 0, { held })];
  core.items.set("alpha", messages(12));
  await withPage(t, core, async (page) => {
    await page.select("alpha");
    const at = page.middle(page.button("Interrupt and send now"), 50);
    const on = await page.down(at);
    core.tasks = [task("alpha", 0, { ...PERMISSION, held })];
    core.cards.set("alpha", card("r1", 2));
    await page.refresh();
    assert.ok(page.button("Decline and send") === on, "the same button says something else");
    await page.up(on);
    assert.deepEqual(core.sent, [], "begun before the change");
    const now = page.middle(page.button("Decline and send"), 50);
    page.now += SETTLED - 1;
    await page.clickAt(now);
    assert.deepEqual(core.sent, [], "too soon after the change");
    page.now += 1;
    await page.clickAt(now);
    assert.deepEqual(core.sent, [`POST ${NOW} {"mode":"decline","request":"r1"}`]);
  });
});

test("where Interrupt and send now was, a press reaches nothing once the session waits in its terminal, and Withdraw stays where it stood", async (t) => {
  const core = new FakeCore();
  const held = heldMessage("h1");
  core.tasks = [task("alpha", 0, { held })];
  core.items.set("alpha", messages(12));
  await withPage(t, core, async (page) => {
    await page.select("alpha");
    const at = page.middle(page.button("Interrupt and send now"), 50);
    const withdraw = page.middle(page.button("Withdraw"), 158);
    const on = await page.down(at);
    core.tasks = [task("alpha", 0, { mark: "waiting", wait: { kind: "permission", card: false }, held })];
    await page.refresh();
    await page.up(on);
    for (const wait of [0, 180, SETTLED]) {
      page.now += wait;
      await page.clickAt(at);
      assert.deepEqual(core.sent, [], `${wait} ms later`);
    }
    assert.ok(!page.find((e) => e.localName === "button").some((e) => e.textContent === "Decline and send"), "nothing here declines it");
    assert.deepEqual(page.middle(page.button("Withdraw"), 158), withdraw);
    await page.clickAt(withdraw);
    assert.deepEqual(core.sent, ["DELETE /api/tasks/alpha/held?message=h1"]);
  });
});

// Both say Decline and send, in the same place, before and after.
for (const [kind, mark, raise] of [
  ["request", PERMISSION, (core: FakeCore, id: string) => core.cards.set("alpha", card(id, 2))],
  ["question", ASKS, (core: FakeCore, id: string) => core.questions.set("alpha", { ...question(2), id })],
] as const) {
  test(`Decline and send takes no press for ${SETTLED} ms after another ${kind} takes the place of the one it was for, and then names the new one`, async (t) => {
    const core = new FakeCore();
    core.tasks = [task("alpha", 0, { ...mark, held: heldMessage("h1") })];
    core.items.set("alpha", messages(12));
    raise(core, "w1");
    await withPage(t, core, async (page) => {
      await page.select("alpha");
      const at = page.middle(page.button("Decline and send"), 50);
      raise(core, "w2");
      await page.refresh();
      assert.deepEqual(page.middle(page.button("Decline and send"), 50), at, "it stands where it stood");
      page.now += SETTLED - 1;
      await page.clickAt(at);
      assert.deepEqual(core.sent, [], "a press meant for the first one");
      page.now += 1;
      await page.clickAt(at);
      assert.deepEqual(core.sent, [`POST ${NOW} {"mode":"decline","request":"w2"}`]);
    });
  });
}

test(`Withdraw takes no press for ${SETTLED} ms after another message takes the place of the one it was for`, async (t) => {
  const core = new FakeCore();
  core.tasks = [task("alpha", 0, { held: heldMessage("h1") })];
  core.items.set("alpha", messages(12));
  await withPage(t, core, async (page) => {
    await page.select("alpha");
    const at = page.middle(page.button("Withdraw"), 158);
    core.tasks = [task("alpha", 0, { held: heldMessage("h2") })];
    await page.refresh();
    page.now += SETTLED - 1;
    await page.clickAt(at);
    assert.deepEqual(core.sent, []);
    page.now += 1;
    await page.clickAt(at);
    assert.deepEqual(core.sent, ["DELETE /api/tasks/alpha/held?message=h2"]);
  });
});

test("a card that moves as the waiting message goes takes no press until it has settled", async (t) => {
  for (const name of BUTTONS) {
    const core = new FakeCore();
    core.tasks = [task("alpha", 0, { ...PERMISSION, held: heldMessage("h1") })];
    core.items.set("alpha", messages(12));
    core.cards.set("alpha", card("r1", 2));
    await withPage(t, core, async (page) => {
      await page.select("alpha");
      await page.scrollTo(-30);
      page.now += LATER;
      const at = () => page.middle(page.button(name), ACROSS[name]);
      const was = at();
      core.tasks = [task("alpha", 0, PERMISSION)];
      await page.refresh();
      assert.notEqual(at().y, was.y, "the card moved");
      page.now += AT_ONCE;
      await page.clickAt(at());
      assert.deepEqual(core.answers, [], name);
      page.now += LATER;
      await page.clickAt(at());
      assert.equal(core.answers.length, 1);
    });
  }
});

// Shown is what each session waits on, by the ids of its request, of the
// question it asks in the conversation, and of its open question on the
// Waiting screen.
interface Shown {
  request?: Record<string, string>;
  question?: string;
  open?: Record<string, string>;
}

const REQUEST_BUTTONS = ["Allow once", "Deny"];
const QUESTION_BUTTONS = ["Send answer", "Dismiss"];

// byKey opens a view with the focus put on a card's button by the person, as
// with Tab, then shows what comes next. It gives that button, and presses, which
// strikes a key with the guard's time over and gives the ids of what was answered.
async function byKey(t: TestContext, view: string, first: Shown, button: string, next: Shown, body: (el: FakeElement, page: Page, presses: (key: string) => Promise<string[]>, was: Point) => Promise<void>): Promise<void> {
  if (!prepared.has(t)) {
    prepared.add(t);
    // Open questions are read on a timeout, the rest on an interval.
    t.mock.timers.enable({ apis: ["setInterval", "setTimeout"] });
    t.mock.method(performance, "now", () => current?.now ?? 10_000);
  }
  const core = new FakeCore();
  let open: Record<string, string> = {};
  const show = (now: Shown) => {
    open = now.open ?? {};
    // The oldest is topmost on the Waiting screen: r1 of the requests, k1 of the
    // open questions.
    const raised = (request: string) => ({ ...card(request, 3), text: `echo ${request}\necho 1\necho 2`, raised_at: `2026-11-30T10:0${request.slice(1)}:00Z` });
    core.cards = new Map(Object.entries(now.request ?? {}).map(([id, request]) => [id, raised(request)]));
    core.questions = new Map(now.question === undefined ? [] : [["asks", { ...question(2), id: now.question, questions: question(2).questions.map((q) => ({ ...q, text: `Which one, ${now.question}?` })) }]]);
    core.tasks = ["first", "asks", "last"].map((id, i) => task(id, i + 1, core.cards.has(id) ? PERMISSION : core.questions.has(id) ? ASKS : {}));
  };
  show(first);
  const answered: string[] = [];
  const choice = (label: string) => ({ label, label_shortened: false, meaning: "confirmed", meaning_shortened: false, key: label }) as const;
  const needs = (id: string): Need[] =>
    open[id] === undefined
      ? []
      : [{ identity: open[id], need_kind: "ask", text: `Question ${open[id]}?`, shortened: false, notify_text: `Question ${open[id]}?`, choices: [choice("Approve"), choice("Send back")], age_seconds: 600 - 60 * Number(open[id].slice(1)), raised_by: { name: `anchor-${id}`, task_id: id } }];
  const fetchFn: Fetch = async (input, init) => {
    if (!input.endsWith("/answer")) {
      return core.fetch(input, init);
    }
    if ((init?.method ?? "GET") === "GET") {
      return reply(200, { schema: "bunki.need-answer/v1", buttons: true });
    }
    answered.push(input.split("/").at(-2) ?? "");
    return reply(200, { schema: "bunki.need-answered/v1", result: "recorded" });
  };
  await withPage(
    t,
    core,
    async (page) => {
      await page.show(view);
      page.now += LATER;
      // With a card above, the second one is meant.
      const buttonOf = (name: string) => page.find((e) => e.localName === "button" && e.textContent === name)[Object.keys(first.request ?? first.open ?? {}).indexOf("first") === 0 && name !== "Send the answer" ? 1 : 0] as FakeElement;
      if (button === "Send the answer") {
        await page.press(buttonOf("Approve"));
        page.now += LATER;
      }
      if (button === "Send answer") {
        const choices = elements(page.all((e) => e.hasClass("question-card"), "question")).filter((e) => e.localName === "label");
        await pickAt(page, page.middle(choices[0] as FakeElement, 50));
        page.now += LATER;
      }
      const el = buttonOf(button);
      const rect = page.layout.rect(el);
      const was = { x: button === "Deny" || button === "Dismiss" ? ACROSS.Deny : ACROSS["Allow once"], y: (rect.top + rect.bottom) / 2 };
      el.focus();
      show(next);
      await page.refresh();
      const asking = () => page.find((e) => e.hasClass("ask-toggle")).map((e) => e.textContent);
      const wanted = Object.values(next.open ?? {}).map((id) => `Question ${id}?`);
      const own = REQUEST_BUTTONS.includes(button) ? "request" : "open";
      const stays = QUESTION_BUTTONS.includes(button) ? first.question === next.question : first[own]?.asks === next[own]?.asks;
      // One that went before its answer was sent stays, to say so.
      if (!stays && button === "Send the answer") {
        wanted.unshift(`Question ${first.open?.asks}?`);
      }
      // Each card that's to be there now, by the words it alone says, and a
      // button on it that answers. The one whose answer is being confirmed
      // shows only the button that sends it.
      const due = [
        ...Object.entries(next.request ?? {}).filter(([id]) => id === "asks" || view !== "conversation").map(([, id]) => ["permission-card", `echo ${id}`, "Allow once"] as const),
        ...(next.question === undefined ? [] : [["question-card", `Which one, ${next.question}?`, "Send answer"] as const]),
        ...Object.entries(next.open ?? {}).map(([id, asks]) => ["ask", `Question ${asks}?`, stays && id === "asks" ? button : "Approve"] as const),
      ];
      const missing = () =>
        due
          .filter(([kind, words, answers]) => !page.find((e) => e.hasClass(kind) && e.textContent.includes(words)).some((c) => elements(c).some((e) => e.localName === "button" && e.textContent === answers)))
          .map(([, words]) => words);
      const there = () => missing().length === 0 && asking().join() === wanted.join() && page.find((e) => e.localName === "button").includes(el) === stays;
      for (let i = 0; i < 12 && !there(); i++) {
        await page.refresh();
      }
      assert.deepEqual(missing(), [], "each card that's to come is drawn, with a button that answers");
      assert.ok(there(), `the open questions there are now: ${asking().join()}`);
      page.now += LATER;
      await body(
        el,
        page,
        async (key) => {
          await strikeFocused(page, key);
          return [...core.answers.map((a) => a.split(" ")[0] ?? ""), ...answered];
        },
        was,
      );
    },
    needs,
    { fetchFn: withNeeds(fetchFn, needs) },
  );
}

test("a mouse held on an open question's Send the answer, then a key pressed on the card: the focus goes back as the card moves, and a key pressed later answers nothing", async (t) => {
  withFocus(t);
  for (const key of [" ", "Enter"]) {
    for (const typing of [true, false]) {
      // The request's card stands above and grows as the window is resized.
      const shown = { request: { last: "r1" }, open: { asks: "k1" } };
      await byKey(t, "Waiting screen", shown, "Send the answer", shown, async (el, page, presses, was) => {
        const before = typing ? dom.document.createElement("textarea") : dom.document.body;
        dom.document.activeElement = before;
        const on = await page.down(was);
        assert.ok(on === el && dom.document.activeElement === el, "the press brings the focus");
        await page.send(el, ["keydown", "keyup"], { key: "Shift" });
        const top = page.layout.rect(el).top;
        await page.resize(1);
        assert.notEqual(page.layout.rect(el).top, top, "the card moved");
        const after = dom.document.activeElement;
        await page.up(el);
        page.now += LATER;
        assert.deepEqual(await presses(key), [], `${key === " " ? "Space" : key} pressed later answers the card`);
        assert.ok(after === before, "the focus is where it was before the press");
      });
    }
  }
});

for (const [what, view, own, buttons, first, next, over] of [
  ["a permission request on the Waiting screen, as the card above goes and the next one's button takes its place", "Waiting screen", "r2", REQUEST_BUTTONS, { request: { first: "r1", asks: "r2", last: "r3" } }, { request: { asks: "r2", last: "r3" } }, true],
  ["an open question on the Waiting screen, as the card above goes", "Waiting screen", "k2", ["Send the answer"], { open: { first: "k1", asks: "k2", last: "k3" } }, { open: { asks: "k2", last: "k3" } }, false],
  ["a permission request in the conversation, as a question comes", "conversation", "r1", REQUEST_BUTTONS, { request: { asks: "r1" } }, { request: { asks: "r1" }, question: "q1" }, false],
  ["a question in the conversation, as a permission request comes", "conversation", "q1", QUESTION_BUTTONS, { question: "q1" }, { question: "q1", request: { asks: "r2" } }, false],
] as const satisfies readonly (readonly [string, string, string, readonly string[], Shown, Shown, boolean])[]) {
  test(`the focus put on a button of ${what}: a key pressed later answers no other card`, async (t) => {
    withFocus(t);
    for (const button of buttons) {
      for (const key of [" ", "Enter"]) {
        await byKey(t, view, first, button, next, async (el, page, presses, was) => {
          if (over) {
            const there = page.layout.hit(was.x, was.y);
            assert.ok(there !== el && there.textContent === button, "another card's button is where this one was");
          }
          assert.ok(dom.document.activeElement === el, "the focus stays on the button");
          assert.deepEqual(await presses(key), [own], `${button}, ${key === " " ? "Space" : key}`);
        });
      }
    }
  });
}

for (const [what, view, buttons, first, next] of [
  ["a permission request in the conversation, as the next one takes its place", "conversation", REQUEST_BUTTONS, { request: { asks: "r1" } }, { request: { asks: "r2" } }],
  ["a permission request in the conversation, as a question takes its place", "conversation", REQUEST_BUTTONS, { request: { asks: "r1" } }, { question: "q1" }],
  ["a question in the conversation, as the next one takes its place", "conversation", QUESTION_BUTTONS, { question: "q1" }, { question: "q2" }],
  ["a question in the conversation, as a permission request takes its place", "conversation", QUESTION_BUTTONS, { question: "q1" }, { request: { asks: "r1" } }],
  ["a permission request on the Waiting screen, as the same session's next one takes its place", "Waiting screen", REQUEST_BUTTONS, { request: { asks: "r1" } }, { request: { asks: "r2" } }],
  ["a permission request on the Waiting screen, as another session's takes its place", "Waiting screen", REQUEST_BUTTONS, { request: { asks: "r1", last: "r2" } }, { request: { last: "r2" } }],
  ["an open question on the Waiting screen, as the same session's next one takes its place", "Waiting screen", ["Approve", "Send the answer"], { open: { asks: "k1" } }, { open: { asks: "k2" } }],
  ["an open question on the Waiting screen, as a permission request takes its place", "Waiting screen", ["Approve", "Send the answer"], { open: { asks: "k1" } }, { request: { asks: "r1" } }],
] as const satisfies readonly (readonly [string, string, readonly string[], Shown, Shown])[]) {
  test(`the focus put on a button of ${what}: it isn't on the new card, and a key pressed later answers nothing`, async (t) => {
    withFocus(t);
    for (const button of buttons) {
      for (const key of [" ", "Enter"]) {
        await byKey(t, view, first, button, next, async (el, page, presses) => {
          const on = dom.document.activeElement as FakeElement;
          assert.ok(on !== el && !page.find((e) => e.localName === "button").some((e) => e === on), "the focus is on no button");
          assert.deepEqual(await presses(key), [], `${button}, ${key === " " ? "Space" : key}`);
        });
      }
    }
  });
}
