// A permission card or a question never takes a click or a key press that was
// meant for what was there before it. The whole page is rendered into the fake DOM (see
// dom.ts) against a fake core, and Layout below gives its main area a simple
// block layout, so a click is made at a point, as a person makes it, and
// lands on whatever the page has there by then.
//
// Each misclick test file holds the tests of one part of this; what they share
// is here. Importing this file installs the fake DOM, with what the page needs
// of it added.
//
// How tall the parts of a real page are depends on its text, its fonts and
// the window's width, so each place is tried over a range of card heights, or
// of room under the card's buttons, and must hold at every one.
import { strict as assert } from "node:assert";
import type { TestContext } from "node:test";
import { act, type ComponentProps } from "react";
import type { Fetch } from "../src/api";
import { App, POLL_MS } from "../src/App";
import type { Card, Item, Need, Question, TaskEntry } from "../src/types";
import { elements, FakeElement, FakeEvent, FakeNode, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
export const dom = installDom();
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
export class FakeResizeObserver {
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
export const resizes = new EventTarget();
for (const how of ["addEventListener", "removeEventListener"] as const) {
  Reflect.set(dom.window, how, (type: string, fn: () => void) => {
    if (type === "resize") {
      resizes[how](type, fn);
    }
  });
}

export const WS = "/work/ws";
export const VIEW_HEIGHT = 900;
// STRIP is the height of the strip over a low window's lower edge.
const STRIP = 40;
export const MEANT = "takes nothing that was meant for what was there before";
// AT_ONCE is a click or a key press already on its way as the page changes,
// and LATER one the person makes after seeing it.
export const AT_ONCE = 30;
export const LATER = 5000;
// SETTLED is the first moment a card that has just appeared or moved takes a
// press again.
export const SETTLED = 700;

export type ButtonName = "Allow once" | "Deny";
export const BUTTONS: ButtonName[] = ["Allow once", "Deny"];

// Where Layout puts the two buttons of a card, across.
export const ACROSS: Record<ButtonName, number> = { "Allow once": 50, Deny: 158 };

// STACK is how far a card's second button is under the first, when they stand
// one over the other: a button and the gap.
const STACK = 38;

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
    if (!BLOCKS.has(el.localName)) {
      return outer;
    }
    if (el.hasClass("to-newest")) {
      return this.low ? { ...outer, top: outer.bottom - STRIP } : { ...outer, top: outer.bottom - 8, bottom: outer.bottom - 8 };
    }
    if (parent.hasClass("to-newest")) {
      const width = el.textContent === "Newest messages" ? 130 : 110;
      const top = this.low ? outer.top + 5 : outer.top - 30;
      return { top, bottom: top + 30, left: this.lidEnd - width, right: this.lidEnd };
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

export class FakeCore {
  tasks: TaskEntry[] = [];
  items = new Map<string, Item[]>();
  cards = new Map<string, Card>();
  questions = new Map<string, Question>();
  // answers are the answers the page posted to permission requests and
  // questions.
  answers: string[] = [];
  workspaces: unknown = {};
  // starts is the session a start gives, listed from then on.
  starts: TaskEntry | null = null;

  readonly fetch: Fetch = async (input, init) => {
    if ((init?.method ?? "GET") === "POST" && input.includes("/requests/")) {
      this.answers.push(`${input.split("/").pop() ?? ""} ${String(init?.body)}`);
      return reply(200, { applied: true });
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

export function task(id: string, minute: number, over: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: `2026-11-30T10:${String(minute).padStart(2, "0")}:00Z`, agent: "claude", workspace_root: WS, mark: "working", ...over };
}

// card is a request whose text is lines lines long.
export function card(id: string, lines: number): Card {
  const text = Array.from({ length: lines }, (_, i) => `echo ${i}`).join("\n");
  return { id, tool: "Bash", text, raised_at: "2026-11-30T10:05:00Z", shortened: false, touches_bunki: false };
}

export const PERMISSION = { mark: "waiting", wait: { kind: "permission", card: true } } as const;

// messages is a conversation n messages long, each with a link in it.
export function messages(n: number): Item[] {
  return Array.from({ length: n }, (_, i): Item => {
    return { id: `m${i}`, kind: "message", time: "2026-11-30T10:01:00Z", text: `Part ${i} is done.\n\nNothing else changed.\n\n[See its log](https://example.com/${i})` };
  });
}

export interface Point {
  x: number;
  y: number;
}

export class Page {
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

export async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 12; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

// fonts stands in for document.fonts.
export const fonts = new EventTarget();
Reflect.set(dom.document, "fonts", fonts);

const prepared = new WeakSet<TestContext>();
let current: Page | null = null;

export async function withPage(t: TestContext, core: FakeCore, body: (page: Page) => Promise<void>, needs?: (id: string) => Need[] | undefined, props: Partial<ComponentProps<typeof App>> = {}): Promise<void> {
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
export function range(from: number, to: number, step: number): number[] {
  return Array.from({ length: Math.floor((to - from) / step) + 1 }, (_, i) => from + i * step);
}

// Place is somewhere the pointer rests in a conversation as a card arrives.
export interface Place {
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

// linkFrom is the link in the message n above the newest.
export const linkFrom = (n: number) => (page: Page) => page.find((e) => e.localName === "a").at(-1 - n) as FakeElement;
const NEWEST_LINK = linkFrom(0);
const SHORT_CARDS = range(1, 8, 1).map((lines) => ({ lines, below: 16 }));
const ROOM_BELOW = range(0, 240, 20).map((below) => ({ lines: 4, below }));

// A card arrives at the conversation's end here, where its buttons stand at the
// column's lower edge whatever its height: none of them comes under the pointer
// in these places, with or without the guard. IN_THE_WAY has the places where
// one does.
export const PLACES: Place[] = [
  { name: "a link in the newest message, short conversation", mark: {}, items: 1, scroll: 0, target: NEWEST_LINK, tries: SHORT_CARDS },
  { name: "a link in the newest message, long conversation", mark: {}, items: 12, scroll: 0, target: NEWEST_LINK, tries: SHORT_CARDS },
  { name: "Send when the turn ends", mark: {}, items: 12, scroll: 0, target: optionNamed("Send when the turn ends"), tries: ROOM_BELOW },
  { name: "Interrupt and send", mark: {}, items: 12, scroll: 0, target: optionNamed("Interrupt and send"), tries: ROOM_BELOW },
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
export const IN_THE_WAY: Place[] = [1, 2].map((n) => ({ name: `the link in message ${n + 1} from the newest`, mark: {}, items: 12, scroll: 0, target: linkFrom(n), tries: ROOM_BELOW }));

// waitingCore lists a session that is asking for permission above one with a
// question, both waiting on the person.
export function waitingCore(): FakeCore {
  const core = new FakeCore();
  core.tasks = [task("asks", 9, PERMISSION), task("other", 1, { mark: "waiting", wait: { kind: "question", card: false } })];
  return core;
}

// longAgo is a question asks put long before any request, so its card is above
// the other's.
export const longAgo = (id: string): Need[] =>
  id !== "asks" ? [] : [{ identity: "q1", need_kind: "ask", text: "Which one?", shortened: false, notify_text: "Which one?", choices: [], age_seconds: 1e8, raised_by: { name: "anchor-asks", task_id: "asks" } }];

// withFocus gives the fake elements a focus that moves, for one test.
export function withFocus(t: TestContext): void {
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

export const STILL = "under a still pointer, takes nothing";

// movingCard gives what the tests of a card that moves share, for one of its buttons
// in one view.
export function movingCard(name: ButtonName, view: string) {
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
  return { settled, still };
}

// shift presses the Shift key where the focus is.
export const shift = (page: Page) => page.send(dom.document.activeElement, ["keydown", "keyup"], { key: "Shift" });

// The keys that scroll the page, each with how far: Tab by bringing the next
// button into view, the others by themselves.
export const SCROLLING_KEYS = [
  ["Tab", 120],
  ["PageDown", 60],
  ["ArrowDown", 40],
  ["ArrowUp", -40],
  ["End", 120],
] as const;

// question is one with choices options, one line each.
export function question(choices: number): Question {
  const options = Array.from({ length: choices }, (_, i) => ({ label: `Choice ${i}`, description: "" }));
  return { id: "q1", raised_at: "2026-11-30T10:05:00Z", questions: [{ header: "", text: "Which one?", multiple: false, options }] };
}

// pickAt clicks at p and, as a browser does for a label whose click nobody
// cancelled, then clicks the radio in it.
export async function pickAt(page: Page, p: Point): Promise<void> {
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

// asked opens a conversation with a question of four choices, long enough to
// scroll, and gives its radios. before is how many messages stand above it: the
// fewer, the faster it draws.
export async function asked(t: TestContext, body: (page: Page, core: FakeCore, radios: FakeElement[]) => Promise<void>, before = 40): Promise<void> {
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

export const roomLeft = (page: Page) => page.find((e) => e.hasClass("card-room") || e.hasClass("card-room-below")).reduce((sum, e) => sum + page.layout.height(e), 0);

export function twoWait(): FakeCore {
  const core = new FakeCore();
  core.tasks = [task("alpha", 0, PERMISSION)];
  core.items.set("alpha", messages(12));
  core.cards.set("alpha", card("r1", 4));
  core.questions.set("alpha", question(5));
  return core;
}
