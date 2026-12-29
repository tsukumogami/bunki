// A double click on Cancel or on Remove session in the Remove prompt acts on
// the prompt alone: its second click, which comes once the prompt has gone or
// shrunk, reaches nothing that lay under it or that took its place. The whole
// page is rendered into the fake DOM (see dom.ts) against a fake core, and
// Layout below places it for a window of a given width, so a click is made at
// a point and lands on whatever the page has there by then.
//
// Layout's sizes are taken from the page in headless Chrome at 1280, 640 and
// 480 pixels wide, where the prompt's sentence wraps to 2, 5 and 10 lines, and
// Cancel goes under Remove session at 480. With a permission request waiting,
// the message box then lies under both buttons there.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test, type TestContext } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { App } from "../src/App";
import { REMOVE_CANCEL, REMOVE_SESSION, REMOVE_UNKNOWN } from "../src/Conversation";
import type { TaskEntry } from "../src/types";
import { readStylesheet, type CssNode } from "../scripts/css.mjs";
import { elements, FakeElement, FakeEvent, FakeNode, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
Reflect.set(dom.document, "oninput", null);
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const WS = "/work/ws";
const WIDTHS = [1280, 640, 480];
const PRESSED = [REMOVE_CANCEL, REMOVE_SESSION];
// GAP is the time between a double click's two clicks, within the 500 ms a Mac
// allows.
const GAP = 120;
// LATER is when a person who saw the page change clicks again.
const LATER = 1000;

interface Rect {
  top: number;
  left: number;
  width: number;
  height: number;
}

const RAIL = 304;
const TOP = 60;
const LINE = 22;
const LETTER = 6.1;
const BLOCKS = new Set(["main", "section", "div", "header", "form", "fieldset", "ul", "ol", "li", "p", "pre", "h1", "h2", "h3", "label", "legend", "textarea", "button"]);
// How tall these are with the room round them, whatever their text.
const TALL: Record<string, number> = { textarea: 76, button: 32, legend: 104, label: 36 };
const LABEL_OVER_BOX = 54;
// Remove session and Cancel, across.
const BUTTON_WIDTH: Record<string, number> = { [REMOVE_SESSION]: 123, [REMOVE_CANCEL]: 67 };

function px(value: string | undefined): number {
  return Number.parseFloat(value ?? "") || 0;
}

// Layout stacks the main area's blocks one under the other, with text wrapped
// to the area's width. The prompt lies over them from its place, and an element
// with a place on the screen in its style lies over everything.
class Layout {
  constructor(
    private readonly root: FakeElement,
    readonly width: number,
  ) {
    const layout = this;
    Reflect.set(FakeElement.prototype, "getBoundingClientRect", function (this: FakeElement) {
      const r = layout.rect(this);
      return { ...r, bottom: r.top + r.height, right: r.left + r.width };
    });
  }

  private get main(): FakeElement {
    const main = elements(this.root).find((e) => e.localName === "main");
    assert.ok(main);
    return main;
  }

  remove(): void {
    Reflect.deleteProperty(FakeElement.prototype, "getBoundingClientRect");
  }

  private over(el: FakeElement): boolean {
    return el.hasClass("remove-confirm") || this.fixed(el);
  }

  private fixed(el: FakeElement): boolean {
    return el.style.top !== undefined && el.style.left !== undefined;
  }

  private blocks(el: FakeElement): FakeElement[] {
    return el.childNodes.filter((c): c is FakeElement => c instanceof FakeElement && BLOCKS.has(c.localName) && !this.over(c));
  }

  private lines(text: string, width: number): number {
    return Math.max(1, Math.ceil(text.length / Math.floor(width / LETTER)));
  }

  private heightOf(el: FakeElement, width: number): number {
    if (el.hasAttribute("hidden")) {
      return 0;
    }
    const tall = el.localName === "label" && el.hasClass("label") ? LABEL_OVER_BOX : TALL[el.localName];
    if (tall !== undefined) {
      return tall;
    }
    if (el.hasClass("remove-confirm")) {
      const sentence = el.childNodes[0]?.textContent ?? "";
      const last = this.promptButtons(el, { top: 0, left: 0, width }).at(-1);
      return last === undefined ? LINE * this.lines(sentence, width - 26) + 18 : last.rect.top + last.rect.height + 13;
    }
    const inside = this.blocks(el);
    if (inside.length > 0) {
      return inside.reduce((sum, c) => sum + this.heightOf(c, width), 0);
    }
    if (el.localName === "div" && el.textContent === "") {
      return px(el.style.height);
    }
    return el.childNodes.some((c) => c instanceof FakeElement && this.over(c)) ? 0 : LINE * this.lines(el.textContent, width);
  }

  // promptButtons places the prompt's buttons in a row under its sentence, a
  // button that doesn't fit starting the next row 36 px down. The prompt's
  // edge and padding are 9 px over the sentence and 13 at its sides, and 8 lie
  // between the sentence and the buttons and between two buttons.
  private promptButtons(prompt: FakeElement, at: Omit<Rect, "height">): { el: FakeElement; rect: Rect }[] {
    let top = at.top + 9 + LINE * this.lines(prompt.childNodes[0]?.textContent ?? "", at.width - 26) + 8;
    let left = at.left + 13;
    return this.blocks(prompt)
      .filter((b) => b.localName === "button")
      .map((el) => {
        const width = BUTTON_WIDTH[el.textContent] ?? 100;
        if (left > at.left + 13 && left + width > at.left + at.width - 13) {
          left = at.left + 13;
          top += 36;
        }
        const rect = { top, left, width, height: 32 };
        left += width + 8;
        return { el, rect };
      });
  }

  rect(el: FakeElement): Rect {
    const inner = { top: TOP, left: RAIL + 16, width: this.width - RAIL - 32 };
    if (el === this.main) {
      return { ...inner, height: 840 };
    }
    const parent = el.parentNode;
    if (!(parent instanceof FakeElement) || !this.main.contains(el)) {
      return { top: -9999, left: -9999, width: 0, height: 0 };
    }
    if (this.fixed(el)) {
      return { top: px(el.style.top), left: px(el.style.left), width: px(el.style.width), height: px(el.style.height) };
    }
    const outer = this.rect(parent);
    if (parent.hasClass("remove-confirm")) {
      const button = this.promptButtons(parent, outer).find((b) => b.el === el);
      return button?.rect ?? { ...outer, height: outer.height / 2 };
    }
    if (el.hasClass("remove-confirm")) {
      return { ...outer, height: this.heightOf(el, outer.width) };
    }
    if (!BLOCKS.has(el.localName)) {
      return outer;
    }
    let top = outer.top;
    const before = this.blocks(parent);
    for (const s of before.slice(0, before.indexOf(el))) {
      top += this.heightOf(s, outer.width);
    }
    return { ...outer, top, height: this.heightOf(el, outer.width) };
  }

  // hit is the innermost element at a point, what lies over the page first.
  hit(x: number, y: number): FakeElement {
    const holds = (e: FakeElement): boolean => {
      const r = this.rect(e);
      return x >= r.left && x < r.left + r.width && y >= r.top && y < r.top + r.height;
    };
    const all = elements(this.main);
    let found = all.find((e) => this.fixed(e) && holds(e)) ?? all.find((e) => e.hasClass("remove-confirm") && holds(e)) ?? this.main;
    for (;;) {
      const next = this.blocks(found).find((e) => !e.hasAttribute("hidden") && holds(e));
      if (next === undefined) {
        return found;
      }
      found = next;
    }
  }
}

type Answer = "none yet" | "removed" | "refused" | "unreadable" | "credential refused";
const ANSWERS: Answer[] = ["none yet", "removed", "refused", "unreadable", "credential refused"];

function json(doc: unknown, status = 200): Response {
  return new Response(JSON.stringify(doc), { status, headers: { "Content-Type": "application/json" } });
}

function task(id: string, over: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: "2026-11-30T10:00:00Z", agent: "claude", workspace_root: WS, mark: "your_turn", ...over };
}

const PERMISSION = { mark: "waiting", wait: { kind: "permission", card: true } } as const;

// Core lists the session to remove among others, and records every request the
// page makes that isn't a read.
class Core {
  listed = true;
  readonly writes: string[] = [];

  constructor(
    readonly answer: Answer,
    readonly over: Partial<TaskEntry> = {},
  ) {}

  readonly fetch: Fetch = async (input, init) => {
    if ((init?.method ?? "GET") !== "GET") {
      this.writes.push(input);
    }
    if (input === "/api/tasks") {
      const others = Array.from({ length: 20 }, (_, i) => task(`other-${i}`));
      return json({ schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: this.listed ? [task("fix-report", this.over), ...others] : others });
    }
    if (input === "/api/tasks/fix-report/remove") {
      switch (this.answer) {
        case "none yet":
          return new Promise<Response>(() => {});
        case "removed":
          this.listed = false;
          return json({ result: "removed", declined: [] });
        case "refused":
          return json({ result: "refused", reason: "unpushed-work", sentence: "niwa didn't remove the session.", detail: "2 commits not pushed", declined: [] });
        case "unreadable":
          return json({ result: "unreadable", sentence: "x", declined: [] });
        case "credential refused":
          return json({ reason: "credential-refused" }, 403);
      }
    }
    const m = /^\/api\/tasks\/([^/]+)\/conversation(?:\?questions=1)?$/.exec(input);
    if (m?.[1] !== undefined) {
      const items = Array.from({ length: 12 }, (_, i) => ({ id: `m${i}`, kind: "message", time: "2026-11-30T10:01:00Z", text: `Part ${i} is done.` }));
      const card = { id: "r1", tool: "Bash", text: "echo one", raised_at: "2026-11-30T10:05:00Z", shortened: false, touches_bunki: false };
      const waits = m[1] === "fix-report" && this.over.mark === "waiting";
      return json({ schema: "bunki.conversation/v1", task: { id: m[1], name: m[1] }, status: "ok", items, ...(waits ? { card } : {}) });
    }
    return json({}, 404);
  };
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 12; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

interface Point {
  x: number;
  y: number;
}

class Page {
  now = 10_000;
  // reached is what each click of the pointer got to, past any guard.
  reached: string[] = [];
  // refusals counts the page's calls to say its credential is refused.
  refusals = 0;
  readonly layout: Layout;

  constructor(
    private readonly t: TestContext,
    readonly root: FakeElement,
    width: number,
  ) {
    this.layout = new Layout(root, width);
    root.addEventListener("click", (e) => {
      const el = e.target as FakeElement;
      this.reached.push(`${el.localName} "${el.textContent.trim().slice(0, 40)}"`);
    });
  }

  find(want: (e: FakeElement) => boolean): FakeElement | undefined {
    return elements(this.root).find(want);
  }

  // has says whether the page shows an element of this class. A test compares
  // its answer and not the element, which would print the whole page.
  has(className: string): boolean {
    return this.find((e) => e.hasClass(className)) !== undefined;
  }

  // heading is the main area's own: the session's name, or Overview's.
  heading(): string | undefined {
    const main = this.find((e) => e.localName === "main");
    return main && elements(main).find((e) => e.localName === "h2")?.textContent;
  }

  // showing is what the page shows and holds that a stray click could change.
  showing(): unknown {
    return {
      prompt: this.find((e) => e.getAttribute("role") === "alertdialog")?.textContent,
      heading: this.heading(),
      selected: elements(this.root).filter((e) => e.localName === "button" && e.hasClass("task") && e.hasAttribute("aria-current")).map((e) => e.textContent),
      choice: elements(this.root).filter((e) => e.localName === "input" && Reflect.get(e, "checked") === true).map((e) => e.parentNode?.textContent),
      card: this.find((e) => e.hasClass("permission-card"))?.textContent,
      focus: focusNow(),
    };
  }

  async later(ms: number): Promise<void> {
    this.now += ms;
    await act(async () => {
      this.t.mock.timers.tick(ms);
    });
    await settle();
  }

  private async send(target: FakeNode, type: string, init: ConstructorParameters<typeof FakeEvent>[1]): Promise<FakeEvent> {
    const event = new FakeEvent(type, { timeStamp: this.now, ...init });
    await act(async () => {
      target.dispatchEvent(event);
    });
    return event;
  }

  // clickAt clicks a point as a browser does: the mousedown moves the focus to
  // the nearest control that takes it, unless it's cancelled.
  async clickAt(p: Point): Promise<void> {
    const init = { clientX: p.x, clientY: p.y };
    const el = this.layout.hit(p.x, p.y);
    await this.send(el, "pointerdown", init);
    if (!(await this.send(el, "mousedown", init)).defaultPrevented) {
      let on: FakeNode | null = el;
      while (on instanceof FakeElement && !(["button", "textarea", "a"].includes(on.localName) || on.hasAttribute("tabindex"))) {
        on = on.parentNode;
      }
      (on instanceof FakeElement ? on : dom.document.body).focus();
    }
    await this.send(el, "pointerup", init);
    await this.send(el, "click", init);
    // A click on a label is a click on its radio button too.
    const radio = el.localName === "label" ? elements(el).find((e) => e.localName === "input") : undefined;
    if (radio !== undefined && this.reached.length > 0) {
      await act(async () => {
        Reflect.set(radio, "checked", true);
        radio.dispatchEvent(new FakeEvent("click", { timeStamp: this.now }));
      });
    }
    await settle();
  }

  // key presses a key on whatever has the focus, which clicks a button.
  async key(key: string): Promise<void> {
    const on = dom.document.body.contains(dom.document.activeElement) ? dom.document.activeElement : dom.document.body;
    const down = await this.send(on, "keydown", { key });
    if (!down.defaultPrevented && on.localName === "button") {
      await this.send(on, "click", {});
    }
    await settle();
  }

  // open selects the session and opens its Remove prompt.
  async open(): Promise<void> {
    const row = this.find((e) => e.localName === "button" && e.hasClass("task") && e.textContent.includes("fix-report"));
    assert.ok(row);
    await this.send(row, "click", {});
    await settle();
    await this.later(LATER);
    const opener = this.find((e) => e.hasClass("remove-session"));
    assert.ok(opener);
    await this.send(opener, "click", {});
    await settle();
    await this.later(LATER);
    this.reached = [];
  }

  // spot is the middle of one of the prompt's buttons.
  spot(name: string): Point {
    const prompt = this.find((e) => e.hasClass("remove-confirm"));
    const button = prompt && elements(prompt).find((e) => e.localName === "button" && e.textContent === name);
    assert.ok(button, `the prompt has ${name}`);
    const r = this.layout.rect(button);
    const p = { x: r.left + r.width / 2, y: r.top + r.height / 2 };
    assert.ok(this.layout.hit(p.x, p.y) === button, `${name} is on top at its own place`);
    return p;
  }
}

function focusNow(): string {
  const on = dom.document.activeElement;
  return dom.document.body.contains(on) ? `${on.localName} ${on.localName === "button" ? on.textContent : ""}` : "body ";
}

let current: Page | null = null;

async function opened(t: TestContext, core: Core, width: number, run: (page: Page) => Promise<void>): Promise<void> {
  t.mock.timers.enable({ apis: ["setInterval", "setTimeout"] });
  t.mock.method(performance, "now", () => current?.now ?? 10_000);
  t.mock.method(FakeElement.prototype, "focus", function (this: FakeElement) {
    dom.document.activeElement = this;
  });
  dom.document.activeElement = dom.document.body;
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  const page = new Page(t, container, width);
  current = page;
  await act(async () => {
    root.render(<App fetchFn={withNeeds(core.fetch)} onRefused={() => page.refusals++} />);
  });
  await settle();
  try {
    await page.open();
    await run(page);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
    page.layout.remove();
    current = null;
  }
}

// doubleClick double-clicks one of the prompt's buttons and holds that the
// second click reached nothing and changed nothing.
async function doubleClick(page: Page, core: Core, name: string): Promise<void> {
  const at = page.spot(name);
  await page.clickAt(at);
  assert.equal(page.reached.length, 1, `the first click is ${name}'s`);
  await page.later(GAP);
  const before = page.showing();
  const writes = [...core.writes];
  page.reached = [];
  await page.clickAt(at);
  assert.deepEqual(page.reached, [], `the second click on ${name} reached what lies under it`);
  assert.deepEqual(page.showing(), before, `the second click on ${name} changed what the page shows`);
  assert.deepEqual(core.writes, writes, `the second click on ${name} sent a request`);
}

for (const width of WIDTHS) {
  test(`${width} px: the second click of a double click on Cancel reaches nothing`, async (t) => {
    const core = new Core("none yet");
    await opened(t, core, width, async (page) => {
      await doubleClick(page, core, REMOVE_CANCEL);
      assert.equal(page.has("remove-confirm"), false, "the prompt closed");
      assert.deepEqual(core.writes, [], "nothing was sent");
      assert.equal(focusNow(), `button ${REMOVE_SESSION}`, "the focus stays on the header's button");
    });
  });

  for (const answer of ANSWERS) {
    test(`${width} px: the second click of a double click on Remove session reaches nothing, answer: ${answer}`, async (t) => {
      const core = new Core(answer);
      await opened(t, core, width, async (page) => {
        await doubleClick(page, core, REMOVE_SESSION);
        assert.deepEqual(core.writes, ["/api/tasks/fix-report/remove"], "one request");
        assert.equal(page.refusals, 0, "a refused credential takes the page away only once the cover has gone");
        await page.later(LATER);
        const heading = page.heading();
        assert.equal(heading === "fix-report", answer !== "removed", `no other session was opened, and only a removal goes home: ${heading}`);
        assert.ok(!heading?.startsWith("other-"));
        assert.equal(page.refusals, answer === "credential refused" ? 1 : 0);
        if (answer === "unreadable") {
          assert.ok(page.root.textContent.includes(REMOVE_UNKNOWN));
        }
      });
    });
  }

  for (const name of PRESSED) {
    test(`${width} px: with a permission request waiting, a double click on ${name} sends none of the text in the message box and leaves the request`, async (t) => {
      const core = new Core("none yet", PERMISSION);
      await opened(t, core, width, async (page) => {
        const field = page.find((e) => e.getAttribute("id") === "message-text")!;
        Reflect.set(field, "value", "skip the deploy");
        await act(async () => {
          field.dispatchEvent(new FakeEvent("input"));
        });
        page.now += LATER;
        assert.equal(page.find((e) => e.hasClass("message-send"))?.hasAttribute("disabled"), false, "there's a text to send");
        await doubleClick(page, core, name);
        await page.later(LATER);
        assert.deepEqual(core.writes, name === REMOVE_CANCEL ? [] : ["/api/tasks/fix-report/remove"], "no message and no answer");
        assert.ok(page.find((e) => e.hasClass("permission-card")), "the request still waits");
      });
    });

    test(`${width} px: a click where ${name} was is taken again once the person has seen the prompt go`, async (t) => {
      const core = new Core("refused");
      await opened(t, core, width, async (page) => {
        const at = page.spot(name);
        await page.clickAt(at);
        page.reached = [];
        await page.later(LATER);
        assert.equal(page.has("remove-cover"), false, "the cover has gone");
        await page.clickAt(at);
        assert.ok(page.reached.length > 0);
      });
    });

    test(`${width} px: a click elsewhere right after ${name} isn't held up`, async (t) => {
      const core = new Core("none yet");
      await opened(t, core, width, async (page) => {
        await page.clickAt(page.spot(name));
        await page.later(GAP);
        page.reached = [];
        const last = elements(page.root).filter((e) => e.localName === "li" && e.hasClass("message")).at(-1);
        assert.ok(last);
        const r = page.layout.rect(last);
        await page.clickAt({ x: r.left + 5, y: r.top + 5 });
        assert.equal(page.reached.length, 1, "the click was taken");
      });
    });
  }

  for (const key of ["Enter", " "]) {
    test(`${width} px: ${key === " " ? "Space" : key} pressed twice on Cancel or Remove session sends no second request and opens no session`, async (t) => {
      for (const name of PRESSED) {
        await t.test(name, async (sub) => {
          const core = new Core("none yet");
          await opened(sub, core, width, async (page) => {
            assert.equal(focusNow(), `button ${REMOVE_CANCEL}`);
            if (name === REMOVE_SESSION) {
              await page.key("Tab");
            }
            await page.key(key);
            await page.later(GAP);
            await page.key(key);
            assert.deepEqual(core.writes, name === REMOVE_CANCEL ? [] : ["/api/tasks/fix-report/remove"]);
            assert.equal(page.heading(), "fix-report");
          });
        });
      }
    });
  }
}

test("a prompt opened and closed again by key gets the whole of its own cover", async (t) => {
  const core = new Core("none yet");
  await opened(t, core, 1280, async (page) => {
    const at = page.spot(REMOVE_CANCEL);
    await page.key("Enter");
    await page.later(300);
    await page.key("Enter");
    await page.later(300);
    await page.key("Enter");
    assert.equal(page.has("remove-confirm"), false, "closed for the second time");
    // The first cover's time is up by now, and the second's is not.
    await page.later(300);
    page.reached = [];
    await page.clickAt(at);
    assert.deepEqual(page.reached, []);
    await page.later(LATER);
    assert.equal(page.has("remove-cover"), false);
  });
});

// Layout puts the cover on top without reading the stylesheet, so its rule is
// held here.
test("the stylesheet fixes the cover to the screen, over the prompt", () => {
  const rules = readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css").filter((n): n is Extract<CssNode, { type: "rule" }> => n.type === "rule");
  const declared = (selector: string, property: string) =>
    rules
      .filter((r) => r.media === null && r.selectors.includes(selector))
      .flatMap((r) => r.declarations)
      .filter((d) => d.property === property)
      .at(-1)?.value;
  assert.equal(declared(".remove-cover", "position"), "fixed");
  assert.ok(Number(declared(".remove-cover", "z-index")) > Number(declared(".remove-confirm", "z-index")));
});
