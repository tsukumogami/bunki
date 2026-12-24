// The message box's place and text while cards come and go above it, over a
// fake layout (Pane) that stacks the conversation's parts and keeps the
// region's scroll in range as a browser does. order.test.tsx covers the
// order, refresh.test.tsx the reading position in older items.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { App, POLL_MS } from "../src/App";
import { CANT_ANSWER } from "../src/HandOffNotice";
import { ANSWER_ABOVE } from "../src/MessageBox";
import { NOT_OPEN, STOOD_TOO_LONG } from "../src/QuestionCard";
import type { Conversation as ConversationDoc, Item, Mark, Question, TaskEntry, TaskList } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// React handles typing through input events only when the document has oninput.
Reflect.set(dom.document, "oninput", null);
const { createRoot } = await import("react-dom/client");

// VIEW is the region's height. HEIGHTS is each part's, by class.
const VIEW = 900;
const HEIGHTS: [string, number][] = [
  ["conversation-head", 100],
  ["question-done", 50],
  ["question-card", 500],
  ["permission-card", 300],
  ["hand-off", 80],
  ["message-text", 60],
  ["message-send", 30],
  ["answer-above", 20],
  ["send-mode", 70],
  ["item", 100],
];

function kindOf(el: FakeElement): string {
  if (el.localName === "header" && el.parentNode instanceof FakeElement && el.parentNode.hasClass("conversation")) {
    return "conversation-head";
  }
  if (el.getAttribute("data-item") !== null) {
    return "item";
  }
  if (el.getAttribute("id") === "message-text") {
    return "message-text";
  }
  if (el.localName === "button" && el.getAttribute("type") === "submit") {
    return "message-send";
  }
  return HEIGHTS.find(([name]) => el.hasClass(name))?.[0] ?? "";
}

// LAST is the end of a long command, which a card shows only once the person
// asks for all of it; the card is then WHOLE pixels taller.
const LAST = "the last line";
const WHOLE = 400;
// OVER_HEIGHT is a question card's height once only typed words are left.
const OVER_HEIGHT = 150;

function heightOf(el: FakeElement): number {
  const height = new Map(HEIGHTS).get(kindOf(el)) ?? 0;
  if (kindOf(el) === "question-card" && el.textContent.includes(NOT_OPEN)) {
    return OVER_HEIGHT;
  }
  return height + (kindOf(el) === "permission-card" && el.textContent.includes(LAST) ? WHOLE : 0);
}

function padding(el: FakeElement, side: "paddingTop" | "paddingBottom"): number {
  return Number.parseFloat(el.style[side] ?? "") || 0;
}

// flow is where each element under region starts, from the content's top, and
// how tall the content is.
function flow(region: FakeElement): { tops: Map<FakeElement, number>; height: number } {
  const tops = new Map<FakeElement, number>();
  let y = 0;
  const walk = (el: FakeElement) => {
    tops.set(el, y);
    y += padding(el, "paddingTop");
    const height = heightOf(el);
    if (height > 0) {
      // What a part holds sits inside it, each control 10 pixels under the
      // one before.
      elements(el).forEach((inner, i) => tops.set(inner, y + 10 * i));
      y += height;
    } else {
      for (const c of el.childNodes) {
        if (c instanceof FakeElement) {
          walk(c);
        }
      }
    }
    y += padding(el, "paddingBottom");
  };
  walk(region);
  return { tops, height: y };
}

function regionOf(el: FakeElement): FakeElement | null {
  for (let n: FakeElement["parentNode"] = el; n !== null; n = n.parentNode) {
    if (n instanceof FakeElement && n.hasClass("main")) {
      return n;
    }
  }
  return null;
}

// layOut gives every element a box and the region a scroll kept in range.
function layOut(t: TestContext): void {
  const proto = FakeElement.prototype as unknown as { getBoundingClientRect?: () => { top: number; bottom: number } };
  proto.getBoundingClientRect = function (this: FakeElement) {
    const region = regionOf(this);
    if (region === null || region === this) {
      return { top: 0, bottom: region === null ? 0 : VIEW };
    }
    const { tops } = flow(region);
    const top = (tops.get(this) ?? 0) - region.scrollTop;
    // A part's own height, or, for what only holds parts, down to its last one.
    const end = Math.max(...elements(this).map((e) => (tops.get(e) ?? 0) + heightOf(e)));
    return { top, bottom: end - region.scrollTop };
  };
  // A browser fires focusout as the element with the focus is taken out.
  const nodes = FakeElement.prototype;
  const remove = nodes.removeChild;
  nodes.removeChild = function (this: FakeElement, child) {
    const active = dom.document.activeElement;
    if (child instanceof FakeElement && child.contains(active)) {
      dom.document.activeElement = dom.document.body;
      active.dispatchEvent(new FakeEvent("focusout"));
    }
    return remove.call(this, child) as typeof child;
  };
  t.after(() => {
    delete proto.getBoundingClientRect;
    Reflect.deleteProperty(nodes, "removeChild");
  });
}

function scrolls(region: FakeElement): void {
  let at = 0;
  const range = () => Math.max(0, flow(region).height - VIEW);
  Object.defineProperties(region, {
    clientHeight: { get: () => VIEW },
    scrollHeight: { get: () => Math.max(VIEW, flow(region).height) },
    scrollTop: { get: () => (at = Math.min(at, range())), set: (v: number) => (at = Math.min(Math.max(0, v), range())) },
  });
}

const question: Question = {
  id: "q1",
  raised_at: "2026-12-01T10:00:00Z",
  questions: [
    {
      header: "Database",
      text: "Which database should this use?",
      multiple: false,
      options: [
        { label: "SQLite", description: "One file" },
        { label: "Postgres", description: "A server", preview: "docker run postgres" },
      ],
    },
  ],
};
const card = { id: "r1", tool: "Bash", text: "make", raised_at: "2026-12-01T10:00:00Z", shortened: false, touches_bunki: false };

function items(n: number): Item[] {
  return Array.from({ length: n }, (_, i) => ({ id: `m${i}`, kind: "message", time: "2026-12-01T10:00:00Z", text: `Note ${i}.` }));
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

class Page {
  readonly container = dom.document.createElement("div");
  private readonly root;
  mark: Mark = "waiting";

  constructor(
    public doc: Partial<ConversationDoc>,
    private readonly t: TestContext,
  ) {
    dom.document.body.appendChild(this.container);
    this.root = createRoot(this.container as unknown as Element);
  }

  private readonly fetch: Fetch = async (input) => {
    const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });
    if (input === "/api/tasks") {
      const entry: TaskEntry = { id: "t-a", name: "alpha", created: "2026-11-30T10:00:00Z", agent: "claude", workspace_root: "/ws", mark: this.mark };
      if (this.mark === "waiting") {
        entry.wait = { kind: "question", card: false };
      }
      const list: TaskList = { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: [entry] };
      return json(list);
    }
    if (input.startsWith("/api/tasks/t-a/conversation")) {
      return json({ schema: "bunki.conversation/v1", task: { id: "t-a", name: "alpha" }, status: "ok", items: [], start: "0", end: "1", ...this.doc });
    }
    return new Response("not found", { status: 404 });
  };

  async open(): Promise<void> {
    await act(async () => this.root.render(<App fetchFn={withNeeds(this.fetch)} />));
    await settle();
    scrolls(this.region());
    const row = this.all().find((e) => e.localName === "button" && e.textContent.includes("alpha"));
    assert.ok(row, "the session's row");
    await this.fire(row, "click");
    await settle();
  }

  all(): FakeElement[] {
    return elements(this.container);
  }

  text(): string {
    return this.container.textContent;
  }

  region(): FakeElement {
    return this.all().find((e) => e.hasClass("main"))!;
  }

  field(): FakeElement {
    const el = this.all().find((e) => e.getAttribute("id") === "message-text");
    assert.ok(el, "the message box");
    return el;
  }

  typed(): unknown {
    return Reflect.get(this.field(), "value");
  }

  send(): FakeElement {
    return this.all().find((e) => kindOf(e) === "message-send")!;
  }

  top(el: FakeElement): number {
    return (flow(this.region()).tops.get(el) ?? Number.NaN) - this.region().scrollTop;
  }

  // under is the part shown at a height in the region.
  under(y: number): string {
    const hit = this.all().find((e) => kindOf(e) !== "" && regionOf(e) !== null && this.top(e) <= y && y < this.top(e) + heightOf(e));
    return hit === undefined ? "" : kindOf(hit);
  }

  // kept is the empty room the page holds above and below.
  kept(): number {
    return this.all().reduce((sum, e) => sum + padding(e, "paddingTop") + padding(e, "paddingBottom"), 0);
  }

  async fire(el: FakeElement, type: string): Promise<void> {
    await act(async () => {
      el.dispatchEvent(new FakeEvent(type));
    });
  }

  async focus(el: FakeElement): Promise<void> {
    dom.document.activeElement = el;
    await this.fire(el, "focusin");
  }

  async blur(): Promise<void> {
    const el = dom.document.activeElement;
    dom.document.activeElement = dom.document.body;
    await this.fire(el, "focusout");
  }

  async type(text: string): Promise<void> {
    Reflect.set(this.field(), "value", text);
    await this.fire(this.field(), "input");
  }

  async scroll(top: number): Promise<void> {
    this.region().scrollTop = top;
    await this.fire(this.region(), "scroll");
  }

  async poll(doc: Partial<ConversationDoc>): Promise<void> {
    this.doc = doc;
    await act(async () => this.t.mock.timers.tick(POLL_MS));
    await settle();
  }

  async close(): Promise<void> {
    dom.document.activeElement = dom.document.body;
    await act(async () => this.root.unmount());
    this.container.remove();
  }
}

async function withPage(t: TestContext, start: Partial<ConversationDoc>, body: (page: Page) => Promise<void>): Promise<void> {
  t.mock.timers.enable({ apis: ["setInterval"] });
  layOut(t);
  const page = new Page(start, t);
  try {
    await page.open();
    await body(page);
  } finally {
    await page.close();
  }
}

const LENGTHS = [
  ["a short conversation", 1],
  ["a long conversation", 40],
] as const;
const CARDS = [
  ["question", { question }],
  ["permission request", { card }],
] as const;

for (const [length, n] of LENGTHS) {
  for (const [name, shown] of CARDS) {
    test(`${length}: a ${name} that comes and goes leaves the message box, its text and Send where they were`, async (t) => {
      const ways = { focus: "with the focus in the box", text: "with text in the box and the focus elsewhere", pointer: "with only the pointer on the box" };
      for (const [using, way] of Object.entries(ways)) {
        await t.test(way, async (st) => {
          await withPage(st, { items: items(n) }, async (page) => {
            if (using === "pointer") {
              const form = page.field().parentNode as FakeElement;
              Reflect.set(form, "matches", (selector: string) => selector === ":hover");
            } else {
              await page.focus(page.field());
            }
            if (using === "text") {
              await page.type("half a thought");
              await page.blur();
            }
            const [box, send] = [page.top(page.field()), page.top(page.send())];
            const field = page.field();
            assert.equal(page.under(send + 15), "message-send");

            await page.poll({ items: items(n), ...shown });
            assert.ok(page.all().some((e) => e.hasClass(name === "question" ? "question-card" : "permission-card")), "the card came");
            assert.equal(page.top(page.field()), box, "the box stays as the card comes");
            assert.equal(page.top(page.send()), send, "so does Send");
            assert.equal(page.under(send + 15), "message-send", "a click aimed at Send still lands on it");

            await page.poll({ items: items(n) });
            assert.equal(page.top(page.field()), box, "the box stays as the card goes");
            assert.equal(page.under(send + 15), "message-send");
            assert.equal(page.field(), field, "the same box, so it keeps the focus and what was typed");
            assert.equal(page.typed(), using === "text" ? "half a thought" : "");
            assert.equal(page.kept(), 0, "no room is left over once the scroll is enough");
          });
        });
      }
    });
  }

  test(`${length}: opened with a card, the box stays as the card goes, and the room above it goes once the box is left empty`, async (t) => {
    await withPage(t, { items: items(n), question }, async (page) => {
      const box = page.top(page.field());
      await page.focus(page.field());
      await page.type("half a thought");
      await page.poll({ items: items(n) });
      assert.equal(page.top(page.field()), box);
      assert.equal(page.kept(), 500, "the card's room is kept, since there's nothing to scroll");

      await page.blur();
      assert.equal(page.top(page.field()), box, "the box still holds text");
      await page.focus(page.field());
      await page.type("");
      assert.equal(page.top(page.field()), box, "the box still has the focus");
      await page.blur();
      assert.equal(page.kept(), 0, "gone at once");
      assert.equal(page.top(page.field()), box - 500);
    });
  });
}

test("the room goes only after a press that leaves the box has landed, so the press hits what it was aimed at", async (t) => {
  await withPage(t, { items: items(1), question }, async (page) => {
    await page.focus(page.field());
    await page.poll({ items: items(1) });
    const item = page.all().find((e) => kindOf(e) === "item")!;
    const at = page.top(item);
    await page.fire(item, "pointerdown");
    await page.blur();
    assert.equal(page.top(item), at, "still there while the button is down");
    await page.fire(item, "pointerup");
    assert.equal(page.top(item), at, "and until the click");
    await page.fire(item, "click");
    assert.equal(page.kept(), 0);
  });
});

test("Tab from the box to Send, still in the box, keeps the room", async (t) => {
  await withPage(t, { items: items(1), question }, async (page) => {
    await page.focus(page.field());
    await page.poll({ items: items(1) });
    const from = page.field();
    dom.document.activeElement = dom.document.body;
    const leaving = new FakeEvent("focusout");
    Reflect.set(leaving, "relatedTarget", page.send());
    await act(async () => {
      from.dispatchEvent(leaving);
    });
    assert.equal(page.kept(), 500);
    await page.focus(page.send());
    await page.poll({ items: items(1) });
    assert.equal(page.kept(), 500);
  });
});

test("with the pointer on Send, a question that brings the send choices above Send leaves Send under it", async (t) => {
  await withPage(t, { items: items(1) }, async (page) => {
    page.mark = "your_turn";
    await page.poll({ items: items(1) });
    await page.focus(page.field());
    await page.type("half a thought");
    for (const el of [page.send(), page.send().parentNode as FakeElement]) {
      Reflect.set(el, "matches", (selector: string) => selector === ":hover");
    }
    const send = page.top(page.send());
    page.mark = "waiting";
    await page.poll({ items: items(1), question });
    assert.ok(page.all().some((e) => e.hasClass("send-mode")), "the choices came");
    assert.equal(page.top(page.send()), send);
    assert.equal(page.under(send + 15), "message-send");
    page.mark = "your_turn";
    await page.poll({ items: items(1) });
    assert.equal(page.top(page.send()), send);
    assert.equal(page.typed(), "half a thought");
  });
});

test("two cards one after the other, and one leaving as another arrives, leave the box where it was", async (t) => {
  await withPage(t, { items: items(1) }, async (page) => {
    await page.focus(page.field());
    await page.type("half a thought");
    const [box, send] = [page.top(page.field()), page.top(page.send())];
    const steps: [string, Partial<ConversationDoc>][] = [
      ["a permission request", { card }],
      ["a question beside it", { card, question }],
      ["the permission request gone", { question }],
      ["the question gone as a permission request comes", { card: { ...card, id: "r2" } }],
      ["a question as that one goes", { question: { ...question, id: "q2" } }],
      ["nothing left", {}],
    ];
    for (const [step, doc] of steps) {
      await page.poll({ items: items(1), ...doc });
      assert.equal(page.top(page.field()), box, step);
      assert.equal(page.top(page.send()), send, step);
      assert.equal(page.typed(), "half a thought", step);
    }
    assert.equal(page.kept(), 0);
  });
});

for (const [name, shown] of CARDS) {
  test(`scrolled so the box is partly out of sight, a ${name} that comes and goes leaves it and its text there`, async (t) => {
    await withPage(t, { items: items(40) }, async (page) => {
      await page.focus(page.field());
      await page.type("half a thought");
      await page.blur();
      // 40 of the field's 60 pixels are above the region's top.
      await page.scroll(140);
      const send = page.top(page.send());
      assert.equal(page.top(page.field()), -40);
      for (const doc of [shown, {}]) {
        await page.poll({ items: items(40), ...doc });
        assert.equal(page.top(page.field()), -40);
        assert.equal(page.top(page.send()), send);
        assert.equal(page.typed(), "half a thought");
      }
    });
  });
}

test("scrolled up to the card, the room follows the scroll and nothing moves on the next refresh", async (t) => {
  await withPage(t, { items: items(1) }, async (page) => {
    await page.focus(page.field());
    await page.type("half a thought");
    await page.poll({ items: items(1), question });
    await page.scroll(0);
    const box = page.top(page.field());
    assert.equal(box, 600, "the card is in sight, the box under it");
    await page.poll({ items: items(1), question });
    assert.equal(page.top(page.field()), box);
    assert.equal(page.kept(), 0);
  });
});

test("a card that grows as the person asks for its whole text stays where they're reading, and moves the box down", async (t) => {
  const long = { ...card, shortened: true, text: "make", full_text: `make\n${LAST}` };
  await withPage(t, { items: items(40), card: long }, async (page) => {
    await page.focus(page.field());
    await page.type("half a thought");
    await page.blur();
    const shown = page.all().find((e) => e.hasClass("permission-card"))!;
    const all = page.all().find((e) => e.localName === "button" && e.textContent.trim() === "Show all")!;
    const [at, box] = [page.top(shown), page.top(page.field())];
    await page.focus(all);
    await page.fire(all, "click");
    assert.ok(shown.textContent.includes(LAST), shown.textContent);
    assert.equal(page.top(shown), at);
    assert.equal(page.top(page.field()), box + WHOLE);

    await page.poll({ items: items(40), card: long, question });
    assert.equal(page.top(page.field()), box + WHOLE, "a question that comes then leaves the box there");
  });
});

test("with the box empty and the focus elsewhere, a card opens in sight at the top", async (t) => {
  await withPage(t, { items: items(40) }, async (page) => {
    await page.poll({ items: items(40), question });
    assert.equal(page.region().scrollTop, 0);
    assert.equal(page.kept(), 0);
    assert.equal(page.top(page.all().find((e) => e.hasClass("question-card"))!), 100, "right under the header");
  });
});

// Each way a question ends away from the page: what the conversation then
// says, with words typed in the card and in the message box.
const ended = (outcome: string, reason?: string): Item => ({
  id: "e1",
  kind: "permission",
  tool: "AskUserQuestion",
  text: "Which database should this use?",
  outcome: outcome as "refused",
  time: "2026-12-01T10:02:00Z",
  ...(reason === undefined ? {} : { reason }),
});
const notice = { kind: "question" as const, attach: "claude attach abc", reason: "stood_too_long" as const };
const ENDS: { way: string; doc: Partial<ConversationDoc>; mark: Mark; says: string[]; stillAsked: boolean }[] = [
  {
    way: "answered in the terminal",
    doc: { items: [ended("ended_in_session")] },
    mark: "working",
    says: [NOT_OPEN, "Question ended in the session: Which database should this use?"],
    stillAsked: false,
  },
  {
    way: "left standing too long",
    doc: { question: { ...question, answer_in_session: "stood_too_long" }, notice },
    mark: "waiting",
    says: [STOOD_TOO_LONG, CANT_ANSWER, "claude attach abc"],
    stillAsked: true,
  },
  {
    way: "ended with its session",
    doc: { items: [ended("refused", "exited")] },
    mark: "not_running",
    says: [NOT_OPEN, "bunki refused the question because the session's process exited: Which database should this use?"],
    stillAsked: false,
  },
];

for (const { way, doc, mark, says, stillAsked } of ENDS) {
  test(`a question ${way}: nothing is left to answer, the conversation says what happened, and typed words stay`, async (t) => {
    await withPage(t, { question }, async (page) => {
      const answer = page.all().find((e) => e.localName === "textarea" && e.getAttribute("id") !== "message-text")!;
      await act(async () => {
        Reflect.set(answer, "value", "MariaDB, please");
        answer.dispatchEvent(new FakeEvent("input"));
      });
      await page.type("half a thought");
      const box = page.top(page.field());
      page.mark = mark;
      await page.poll(doc);
      for (const words of says) {
        assert.ok(page.text().includes(words), `${words}: ${page.text()}`);
      }
      assert.equal(page.text().includes("SQLite"), stillAsked, "the question's choices show only while it's still asked");
      assert.ok(!page.all().some((e) => e.textContent === "Send answer"), "no way to answer it here");
      assert.ok(!page.text().includes(ANSWER_ABOVE), page.text());
      assert.ok(page.text().includes("MariaDB, please"), "the words typed in the card");
      assert.equal(page.typed(), "half a thought", "the words typed in the message box");
      assert.equal(page.top(page.field()), box, "the message box hasn't moved");
    });
  });
}
