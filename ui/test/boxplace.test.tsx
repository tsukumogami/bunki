// The message box's place and text while cards come and go above it, and where
// the column over it stands as things arrive, go and are sent, over a made-up
// layout (column.ts). order.test.tsx covers the order, refresh.test.tsx the
// reading position in older items.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { readStylesheet, type CssNode } from "../scripts/css.mjs";
import type { Fetch } from "../src/api";
import { App, POLL_MS, SESSION_GONE } from "../src/App";
import { CANT_ANSWER } from "../src/HandOffNotice";
import { arrowSays, MAY_HAVE_ARRIVED } from "../src/MessageBox";
import { NOT_OPEN, STOOD_TOO_LONG } from "../src/QuestionCard";
import type { Conversation as ConversationDoc, Held, Item, Mark, Question, TaskEntry, TaskList, WaitDoc } from "../src/types";
import { WAIT_CYCLE_MS } from "../src/waits";
import { NEWEST_MESSAGES, RECORD_GONE, WAITING_ON_YOU } from "../src/Conversation";
import { SHOW_LESS } from "../src/CutText";
import { SHOW_ALL } from "../src/OpenAsk";
import { columnOf, layOut, STRIP, VIEW, type Heights, type LaidOut, type Rect } from "./column";
import { elements, FakeElement, FakeEvent, type FakeNode, installDom } from "./dom";
import { dots } from "./menu";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// React handles typing through input events only when the document has oninput.
Reflect.set(dom.document, "oninput", null);
const { createRoot } = await import("react-dom/client");
Reflect.set(globalThis, "requestAnimationFrame", () => 1);
Reflect.set(globalThis, "cancelAnimationFrame", () => undefined);

// HEADER is the header's height. It stands over what scrolls, on a low window too.
const HEADER = 63;

// HEIGHTS is each part's height, by class.
const HEIGHTS: [string, number][] = [
  ["conversation-head", HEADER],
  ["conversation-top", 40],
  ["held", 40],
  ["question-done", 50],
  ["question-card", 500],
  ["permission-card", 300],
  ["hand-off", 80],
  ["notice", 40],
  // The field with its arrow.
  ["message-field", 60],
  ["item", 100],
  ["own-message", 70],
];

function kindOf(el: FakeElement): string {
  if (el.getAttribute("data-item") !== null) {
    return "item";
  }
  return HEIGHTS.find(([name]) => el.hasClass(name))?.[0] ?? "";
}

// LAST is the end of a long command, which a card shows only once the person
// asks for all of it; the card is then WHOLE pixels taller.
const LAST = "the last line";
const WHOLE = 500;
// OVER_HEIGHT is a question card's height once only typed words are left.
const OVER_HEIGHT = 150;
// PART is in an item that's a part of a pixel taller, so the conversation ends
// between two pixels.
const PART = "part of a pixel";
const PART_HEIGHT = 0.4375;

function heightOf(el: FakeElement): number | undefined {
  const height = new Map(HEIGHTS).get(kindOf(el));
  if (height === undefined) {
    return undefined;
  }
  if (kindOf(el) === "question-card" && el.textContent.includes(NOT_OPEN)) {
    return OVER_HEIGHT;
  }
  if (kindOf(el) === "item" && el.textContent.includes(PART)) {
    return height + PART_HEIGHT;
  }
  return height + (["permission-card", "held"].includes(kindOf(el)) && el.textContent.includes(LAST) ? WHOLE : 0);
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
  readonly layout: LaidOut;
  mark: Mark = "waiting";
  held: Held | undefined;
  // listed says the session is still in the list.
  listed = true;
  // answer is what a send gets, once it's there, and posted what the page sent, to any path.
  answer: unknown = { result: "delivered" };
  posted: string[] = [];
  // wait is what koto says the session waits for, when it says anything.
  wait: WaitDoc | undefined;

  constructor(
    public doc: Partial<ConversationDoc>,
    private readonly t: TestContext,
    view: number,
    heights: Heights,
  ) {
    this.layout = layOut(heights, { view });
    dom.document.body.appendChild(this.container);
    this.root = createRoot(this.container as unknown as Element);
  }

  private readonly fetch: Fetch = async (input, init) => {
    const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });
    if (init?.method === "POST") {
      this.posted.push(input);
      return json(await this.answer);
    }
    if (input === "/api/tasks") {
      const entry: TaskEntry = { id: "t-a", name: "alpha", created: "2026-11-30T10:00:00Z", agent: "claude", workspace_root: "/ws", mark: this.mark };
      if (this.mark === "waiting") {
        entry.wait = { kind: "question", card: false };
      }
      if (this.held !== undefined) {
        entry.held = this.held;
      }
      const list: TaskList = { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: this.listed ? [entry] : [] };
      return json(list);
    }
    if (input === "/api/tasks/t-a/wait" && this.wait !== undefined) {
      return json(this.wait);
    }
    if (this.listed && input.startsWith("/api/tasks/t-a/conversation")) {
      return json({ schema: "bunki.conversation/v1", task: { id: "t-a", name: "alpha" }, status: "ok", items: [], start: "0", end: "1", ...this.doc });
    }
    return new Response("not found", { status: 404 });
  };

  async open(): Promise<void> {
    await act(async () => this.root.render(<App fetchFn={withNeeds(this.fetch)} />));
    await settle();
    const row = this.all().find((e) => e.localName === "button" && e.textContent.includes("alpha"));
    assert.ok(row, "the session's row");
    await this.fire(row, "click");
    await settle();
  }

  all(): FakeElement[] {
    return elements(this.container);
  }

  dots(): FakeElement {
    const el = dots(this.container);
    assert.ok(el, "the header's three dots");
    return el;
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
    // The page knows the field by its id, which the tests' DOM keeps only as an
    // attribute. Without it the line under the field wouldn't count to it.
    Reflect.set(el, "id", "message-text");
    return el;
  }

  typed(): unknown {
    return Reflect.get(this.field(), "value");
  }

  send(): FakeElement {
    return this.all().find((e) => e.localName === "button" && e.getAttribute("type") === "submit")!;
  }

  top(el: FakeElement): number {
    return this.layout.rect(el).top;
  }

  async fire(el: FakeElement, type: string): Promise<void> {
    await act(async () => {
      el.dispatchEvent(new FakeEvent(type));
    });
  }

  column(): FakeElement {
    return columnOf(this.container);
  }

  // whole is what scrolls on a low window.
  whole(): FakeElement {
    return this.shown("conversation");
  }

  async wholeTo(top: number): Promise<void> {
    this.whole().scrollTop = top;
    await this.fire(this.whole(), "scroll");
  }

  // sized makes the window low or not, and view pixels high. What watches sizes
  // in a browser looks on a scroll event here.
  async sized(low: boolean, view: number): Promise<void> {
    Object.assign(this.layout, { low, view });
    await this.fire(this.column(), "scroll");
  }

  // fromEnd is how much of what the column holds is under its lower edge.
  fromEnd(): number {
    const el = this.column();
    return Math.round(Reflect.get(el, "scrollHeight") - Reflect.get(el, "clientHeight") - el.scrollTop);
  }

  // within says an element shows whole in the column.
  within(el: FakeElement): boolean {
    const [at, column] = [this.layout.rect(el), this.layout.rect(this.column())];
    return at.top >= column.top && at.bottom <= column.bottom;
  }

  async scrollTo(top: number): Promise<void> {
    this.column().scrollTop = top;
    await this.fire(this.column(), "scroll");
  }

  item(id: string): FakeElement {
    return this.all().find((e) => e.getAttribute("data-item") === id)!;
  }

  shown(name: string): FakeElement {
    return this.all().find((e) => e.hasClass(name))!;
  }

  // newest is the button over the column's lower edge, if it shows.
  newest(): FakeElement | undefined {
    return this.all().find((e) => e.localName === "button" && (e.parentNode as FakeElement).hasClass("to-newest"));
  }

  async submit(): Promise<void> {
    await this.fire(this.all().find((e) => e.localName === "form" && e.hasClass("message-box"))!, "submit");
    await settle();
  }

  async type(text: string): Promise<void> {
    Reflect.set(this.field(), "value", text);
    await this.fire(this.field(), "input");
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
    this.layout.remove();
  }
}

async function withPage(t: TestContext, start: Partial<ConversationDoc>, body: (page: Page) => Promise<void>, view = VIEW, heights: Heights = heightOf): Promise<void> {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const page = new Page(start, t, view, heights);
  try {
    await page.open();
    await body(page);
  } finally {
    await page.close();
  }
}

const CARDS = [
  ["question", { question }],
  ["permission request", { card }],
] as const;

for (const [name, shown] of CARDS) {
  test(`a ${name} that comes, grows and goes, its session's mark unchanged, leaves the message box, its text and Send where they were`, async (t) => {
    await withPage(t, { items: items(1) }, async (page) => {
      await page.type("half a thought");
      const field = page.field();
      const places = () => [page.top(page.field()), page.top(page.send())];
      const before = places();
      const holds = (when: string) => {
        assert.deepEqual(places(), before, when);
        assert.ok(page.field() === field, `${when}: another box, so the focus is lost`);
        assert.equal(page.typed(), "half a thought", when);
      };
      await page.poll({ items: items(1), ...shown });
      assert.ok(page.all().some((e) => e.hasClass(name === "question" ? "question-card" : "permission-card")), "the card came");
      holds("it comes");
      await page.poll({ items: items(1), question, card: { ...card, text: LAST } });
      holds("another comes beside it, or it grows");
      await page.poll({ items: items(1) });
      holds("they go");
    });
  });
}

test("a question that comes and goes beside a permission card leaves that card where it was", async (t) => {
  // With enough over the card: a column that isn't full yet has nowhere to keep it.
  await withPage(t, { items: items(12), card }, async (page) => {
    const at = () => page.top(page.all().find((e) => e.hasClass("permission-card"))!);
    const before = at();
    await page.poll({ items: items(12), question, card });
    assert.ok(page.all().some((e) => e.hasClass("question-card")));
    assert.equal(at(), before);
    await page.poll({ items: items(12), card });
    assert.equal(at(), before);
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
    doc: { items: [ended("ended_in_session")] },
    mark: "not_running",
    says: [NOT_OPEN, "Question ended in the session: Which database should this use?"],
    stillAsked: false,
  },
  {
    way: "ended as its session was removed",
    doc: { items: [ended("ended_in_session")] },
    mark: "gone",
    says: [NOT_OPEN, SESSION_GONE, "Question ended in the session: Which database should this use?"],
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
      assert.ok(page.text().includes("MariaDB, please"), "the words typed in the card");
      assert.equal(page.typed(), "half a thought", "the words typed in the message box");
      assert.equal(page.top(page.field()), box, "the message box hasn't moved");
    });
  });
}

for (const [name, shown] of [...CARDS, ["hand-off notice", { notice }]] as const) {
  test(`a session that leaves the list takes its ${name} with it, and leaves what was typed`, async (t) => {
    await withPage(t, { items: items(1), ...shown }, async (page) => {
      const cards = () => page.all().filter((e) => ["question-card", "permission-card", "hand-off"].some((c) => e.hasClass(c)));
      assert.equal(cards().length, 1);
      await page.type("half a thought");
      page.listed = false;
      await page.poll({});
      assert.ok(page.text().includes("This session is no longer listed."), page.text());
      assert.ok(page.text().includes("Note 0."), "the conversation stays");
      assert.equal(cards().length, 0, page.text());
      assert.equal(page.typed(), "half a thought");
    });
  });
}

test("a message sent while scrolled up takes the view to the end, where it shows; a refused one leaves the view", async (t) => {
  await withPage(t, { items: items(20) }, async (page) => {
    page.mark = "your_turn";
    await page.poll({ items: items(20) });
    assert.equal(page.fromEnd(), 0, "it opens at the end");
    await page.scrollTo(300);
    const read = page.top(page.item("m3"));

    page.answer = { result: "refused", reason: "busy", sentence: "The session is busy.", detail: "" };
    await page.type("and the docs");
    await page.submit();
    assert.equal(page.posted.length, 1);
    assert.ok(page.text().includes("The session is busy."), page.text());
    assert.equal(page.column().scrollTop, 300, "the refusal leaves the view");
    assert.equal(page.top(page.item("m3")), read);

    page.answer = { result: "delivered" };
    await page.submit();
    assert.equal(page.typed(), "");
    assert.equal(page.fromEnd(), 0, "the sent message will show at the end");

    // And from there the view goes on with what arrives.
    await page.poll({ items: items(21) });
    assert.equal(page.fromEnd(), 0);
    assert.ok(page.within(page.item("m20")));
  });
});

test("a message sent while scrolled up, with a card waiting, shows the end and the whole card over the box", async (t) => {
  await withPage(t, { items: items(20), card }, async (page) => {
    await page.scrollTo(300);
    assert.equal(page.newest()?.textContent, WAITING_ON_YOU);
    await page.type("and the docs");
    await page.submit();
    assert.equal(page.fromEnd(), 0);
    assert.ok(page.within(page.shown("permission-card")), "the card is in view");
    assert.ok(page.newest() === undefined, `the button over the column's end shows: ${page.newest()?.textContent}`);
  });
});

test("a card taller than a short column can be read to its end, and the box stays", async (t) => {
  await withPage(
    t,
    { items: items(20) },
    async (page) => {
      const box = () => [page.top(page.field()), page.top(page.send())];
      const before = box();
      await page.poll({ items: items(20), card: { ...card, text: LAST } });
      const [column, at] = [page.layout.rect(page.column()), () => page.layout.rect(page.shown("permission-card"))];
      assert.ok(at().bottom - at().top > column.bottom - column.top, "it's taller than the column");
      assert.equal(at().top, column.top, "it shows from its start");
      assert.deepEqual(box(), before);
      await page.scrollTo(page.column().scrollTop + page.fromEnd());
      assert.equal(at().bottom, page.layout.rect(page.column()).bottom, "and scrolls to its end");
      assert.deepEqual(box(), before);
    },
    500,
  );
});

test("a card that arrives while the person types leaves the focus, the text and the field, and none of the box's keys answers it", async (t) => {
  await withPage(t, { items: items(20) }, async (page) => {
    const field = page.field();
    dom.document.activeElement = field;
    await page.type("half a");
    const at = page.top(field);
    const key = async (type: string, name: string) => {
      const event = new FakeEvent(type, { key: name, shiftKey: name === "Enter" });
      await act(async () => {
        dom.document.activeElement.dispatchEvent(event);
      });
      assert.equal(event.defaultPrevented, false, `the field takes ${JSON.stringify(name)} itself`);
    };
    // Each key goes down before the card is there and comes up after.
    for (const [i, name] of ["Enter", " "].entries()) {
      await page.poll({ items: items(20) });
      await key("keydown", name);
      await page.poll({ items: items(20), card: { ...card, id: `r${i}` } });
      assert.ok(page.shown("permission-card"), "the card came");
      await key("keyup", name);
      await key("keydown", name);
      await key("keyup", name);
      assert.ok(dom.document.activeElement === field, `the focus went to ${dom.document.activeElement?.localName}`);
      assert.ok(page.field() === field, "the field is another one");
      assert.equal(page.typed(), "half a");
      assert.equal(page.top(field), at);
      assert.deepEqual(page.posted, [], "nothing was answered or sent");
    }
    // An Enter that goes down with the card there sends the text, and answers nothing.
    await act(async () => {
      field.dispatchEvent(new FakeEvent("keydown", { key: "Enter" }));
    });
    await settle();
    assert.deepEqual(page.posted, ["/api/tasks/t-a/messages"]);
  });
});

test("Send's hover text changes with the session", async (t) => {
  await withPage(t, { items: items(1) }, async (page) => {
    for (const [mark, turn] of [["waiting", "waiting"], ["working", "working"], ["your_turn", null]] as const) {
      page.mark = mark;
      await page.poll({ items: items(1) });
      assert.equal(page.send().getAttribute("title"), arrowSays(turn));
    }
  });
});

test("a press in the box beside the text puts the focus in the field and keeps it there", async (t) => {
  await withPage(t, { items: items(1) }, async (page) => {
    const press = async (on: FakeElement) => {
      const event = new FakeEvent("mousedown");
      await act(async () => {
        on.dispatchEvent(event);
      });
      return event.defaultPrevented;
    };
    let focused = 0;
    Reflect.set(page.field(), "focus", () => focused++);
    assert.equal(await press(page.shown("message-field")), true, "the press would take the focus from the field");
    assert.equal(focused, 1);
    assert.equal(await press(page.field()), false, "the field takes its own presses");
    assert.equal(await press(page.send()), false, "so does the arrow");
    assert.equal(focused, 1);
  });
});

test("the field and the arrow stay where they are as the session starts, works, waits and ends its turn, with a text and without", async (t) => {
  await withPage(t, { items: items(1) }, async (page) => {
    const places = () => [page.top(page.field()), page.top(page.send())];
    for (const text of ["", "half a thought"]) {
      await page.type(text);
      const before = places();
      for (const mark of ["not_running", "working", "waiting", "working", "your_turn", "unknown"] as const) {
        page.mark = mark;
        await page.poll({ items: items(1) });
        assert.deepEqual(places(), before, mark);
      }
    }
  });
});

// A browser that puts one text in another's place takes the old one out first.
// The page then never sees a field that's one line high for a moment.
test("the field keeps its height from before an edit until the edit is done, also one that changes nothing", async (t) => {
  await withPage(t, { items: items(1) }, async (page) => {
    const field = page.field();
    Reflect.set(field, "offsetHeight", 200);
    field.dispatchEvent(new FakeEvent("beforeinput"));
    assert.equal(field.style["minHeight"], "200px");
    await page.type("another text");
    assert.equal(field.style["minHeight"], "");
    field.dispatchEvent(new FakeEvent("beforeinput"));
    assert.equal(field.style["minHeight"], "200px");
    await new Promise((resolve) => setTimeout(resolve, 5));
    assert.equal(field.style["minHeight"], "");
  });
});

test("every notice of the box stands over the field, so none moves the field or the arrow", async (t) => {
  await withPage(t, { items: items(1) }, async (page) => {
    const places = () => [page.top(page.field()), page.top(page.send())];
    const before = places();
    for (const answer of [
      { result: "refused", reason: "busy", sentence: "The session is busy.", detail: "exit status 1" },
      { result: "unreadable", sentence: "bunki couldn't read niwa's answer.", declined: [] },
      { result: "delivered", declined: [{ tool: "Bash", label: "make" }] },
    ]) {
      page.answer = answer;
      await page.type("and the docs");
      await page.submit();
      const parts = elements(page.shown("message-box"));
      const notice = parts.findIndex((e) => e.hasClass("notice"));
      assert.ok(notice > 0 && notice < parts.indexOf(page.shown("message-field")), `${answer.result}: ${page.text()}`);
      assert.deepEqual(places(), before, answer.result);
    }
  });
});

// The place for the page's own messages is empty as yet. What comes to stand
// there counts as the newest thing: at the end the view goes with it as it
// comes and goes, and scrolled up nothing moves.
test("something in the empty place after the last item, coming and going, follows at the end and moves nothing scrolled up", async (t) => {
  await withPage(t, { items: items(20) }, async (page) => {
    const own = page.shown("conversation-own");
    const message = dom.document.createElement("div");
    message.className = "own-message";
    const comes = async (n: number) => {
      own.appendChild(message);
      await page.poll({ items: items(n) });
    };
    const goes = async (n: number) => {
      own.removeChild(message);
      await page.poll({ items: items(n) });
    };
    await comes(20);
    assert.equal(page.fromEnd(), 0);
    assert.ok(page.within(message));
    assert.equal(page.top(message), page.layout.rect(page.item("m19")).bottom, "it's right after the last item");
    // It goes as the record has the message, in one commit or in two.
    await goes(21);
    assert.equal(page.fromEnd(), 0);
    assert.ok(page.within(page.item("m20")));

    await page.scrollTo(300);
    const read = page.top(page.item("m3"));
    await comes(21);
    assert.equal(page.top(page.item("m3")), read);
    assert.equal(page.newest()?.textContent, NEWEST_MESSAGES);
    await goes(22);
    assert.equal(page.top(page.item("m3")), read);
  });
});

test("something in the empty place moves no button of a card under it, at the end", async (t) => {
  await withPage(t, { items: items(20), card }, async (page) => {
    const at = page.top(page.shown("permission-card"));
    const message = dom.document.createElement("div");
    message.className = "own-message";
    page.shown("conversation-own").appendChild(message);
    await page.poll({ items: items(20), card });
    assert.equal(page.top(page.shown("permission-card")), at);
    page.shown("conversation-own").removeChild(message);
    await page.poll({ items: items(21), card });
    assert.equal(page.top(page.shown("permission-card")), at);
  });
});

test("the button over the column's end shows once the end is out of view, names what waits, and goes to it", async (t) => {
  await withPage(t, { items: items(20) }, async (page) => {
    assert.ok(page.newest() === undefined, `the button over the column's end shows: ${page.newest()?.textContent}`);
    await page.scrollTo(300);
    assert.equal(page.newest()?.textContent, NEWEST_MESSAGES);
    await page.fire(page.newest()!, "click");
    assert.equal(page.fromEnd(), 0);
    assert.ok(page.newest() === undefined, `the button over the column's end shows: ${page.newest()?.textContent}`);

    // A card that comes while the person reads further up moves nothing, and
    // the button takes them to its start.
    await page.scrollTo(300);
    const read = page.top(page.item("m3"));
    await page.poll({ items: items(20), card: { ...card, text: LAST } });
    assert.equal(page.top(page.item("m3")), read);
    assert.equal(page.newest()?.textContent, WAITING_ON_YOU);
    await page.fire(page.newest()!, "click");
    assert.equal(page.top(page.shown("permission-card")), page.layout.rect(page.column()).top);
  });
});

for (const [name, shown] of [["last message", {}], ...CARDS] as const) {
  test(`at the end no button to the newest end lies over the ${name}, and scrolled up from there one shows`, async (t) => {
    await withPage(t, { items: items(20), ...shown }, async (page) => {
      const last = "question" in shown ? page.shown("question-card") : "card" in shown ? page.shown("permission-card") : page.item("m19");
      assert.equal(page.fromEnd(), 0);
      assert.ok(page.within(last), "all of it is in view");
      assert.ok(page.newest() === undefined, `at the end: ${page.newest()?.textContent}`);
      const end = page.column().scrollTop;
      await page.scrollTo(300);
      assert.equal(page.newest()?.textContent, name === "last message" ? NEWEST_MESSAGES : WAITING_ON_YOU);
      await page.scrollTo(end);
      assert.ok(page.newest() === undefined, `at the end again: ${page.newest()?.textContent}`);
    });
  });
}

// long is a question with enough options to keep its buttons well under its start.
const long: Question = {
  ...question,
  questions: [{ header: "Port", text: "Which port?", multiple: false, options: Array.from({ length: 12 }, (_, i) => ({ label: `Port ${i}`, description: "Free" })) }],
};

// The header and the message box take 163 pixels of the view, so the column is 127
// high and then 128, the least with room for both (LOW_COLUMN).
for (const [view, over] of [
  [290, undefined],
  [291, WAITING_ON_YOU],
] as const) {
  test(`a card whose buttons are further down shows from its start, ${over === undefined ? "with no button over its words in a short column" : "with the button where there's room for both"}`, async (t) => {
    await withPage(
      t,
      { items: items(20) },
      async (page) => {
        await page.scrollTo(300);
        await page.poll({ items: items(20), question: long });
        assert.equal(page.newest()?.textContent, WAITING_ON_YOU, "the card isn't in view yet");
        await page.fire(page.newest()!, "click");
        const column = page.layout.rect(page.column());
        assert.equal(page.top(page.shown("question-card")), column.top);
        assert.equal(column.bottom - column.top, over === undefined ? 127 : 128);
        assert.ok(page.layout.rect(page.shown("question-card")).bottom > column.bottom, "it goes on below");
        assert.equal(page.newest()?.textContent, over);
      },
      view,
    );
  });
}

for (const [name, shown] of [["nothing", {}], ...CARDS] as const) {
  test(`scrolling up by a few pixels at a time leaves the end, with ${name} there, and what arrives then moves nothing`, async (t) => {
    await withPage(t, { items: items(12), ...shown }, async (page) => {
      const start = page.fromEnd();
      for (let i = 1; i <= 5; i++) {
        await page.scrollTo(page.column().scrollTop - 1);
        await page.poll({ items: items(12), ...shown });
        assert.equal(page.fromEnd(), start + i);
      }
      const read = page.top(page.item("m11"));
      await page.poll({ items: items(13), ...shown });
      assert.equal(page.top(page.item("m11")), read);
      // Back at the end it follows again.
      await page.scrollTo(page.column().scrollTop + page.fromEnd());
      await page.poll({ items: items(14), ...shown });
      assert.equal(page.fromEnd(), 0);
    });
  });
}

test("a request that comes above a question whose buttons stay in view gets the button, which goes to it", async (t) => {
  await withPage(
    t,
    { items: items(12), question },
    async (page) => {
      await page.poll({ items: items(12), question, card });
      const column = page.layout.rect(page.column());
      assert.ok(page.layout.rect(page.shown("permission-card")).bottom <= column.top, "the request is out of sight");
      assert.equal(page.newest()?.textContent, WAITING_ON_YOU);
      await page.fire(page.newest()!, "click");
      assert.equal(page.top(page.shown("permission-card")), column.top);
      await page.poll({ items: items(13), question, card });
      assert.ok(page.within(page.shown("permission-card")), "and it stays in view");
    },
    640,
  );
});

test("a notice that comes under the line an answered question left shows whole, and scrolled up it moves nothing", async (t) => {
  for (const up of [0, 150]) {
    await withPage(t, { items: items(12), question }, async (page) => {
      page.answer = { applied: true };
      const dismiss = page.all().find((e) => e.localName === "button" && e.textContent === "Dismiss");
      assert.ok(dismiss, "the question can be dismissed");
      await page.fire(dismiss, "click");
      await settle();
      await page.poll({ items: items(12) });
      assert.ok(page.within(page.shown("question-done")), "the line it left shows");
      if (up > 0) {
        await page.scrollTo(page.column().scrollTop - up);
      }
      const read = page.top(page.item("m9"));
      await page.poll({ items: items(12), notice: { kind: "question", attach: "claude attach abc" } });
      assert.ok(page.shown("question-done"), "the line is still there");
      if (up > 0) {
        assert.equal(page.top(page.item("m9")), read);
        assert.equal(page.newest()?.textContent, WAITING_ON_YOU);
      } else {
        assert.ok(page.within(page.shown("hand-off")), "the notice shows whole");
        assert.equal(page.fromEnd(), 0);
        assert.ok(page.newest() === undefined, `the button over the column's end shows: ${page.newest()?.textContent}`);
      }
    });
    t.mock.timers.reset();
  }
});

test("the browser scrolling a shortened conversation back to its end isn't the person going there", async (t) => {
  await withPage(t, { items: items(12) }, async (page) => {
    page.mark = "your_turn";
    page.held = { id: "h1", state: "waiting", text: "then the docs", declined: [], created: "2026-12-01T10:00:00Z" };
    await page.poll({ items: items(12) });
    await page.scrollTo(page.column().scrollTop - 30);
    page.held = undefined;
    await page.poll({ items: items(12) });
    await page.fire(page.column(), "scroll");
    const read = page.top(page.item("m11"));
    await page.poll({ items: items(13) });
    assert.equal(page.top(page.item("m11")), read);
    assert.equal(page.newest()?.textContent, NEWEST_MESSAGES);
  });
});

// The message box gets lower as its text leaves, and the browser scrolls the column back
// to its new end. A quick answer brings the message that waits in the same frame, so the
// page sees both at once; the scroll event comes later.
const FIELD_LINE = 24;
const heldBack = (text: string): Held => ({ id: "h1", state: "waiting", text, declined: [], created: "2026-12-01T10:00:00Z" });

// inOneFrame gives a made-up layout in which comes brings that message, and first happens
// just before it: when the page measures with the message there for the first time, first
// runs over a layout that doesn't hold it yet.
function inOneFrame(t: TestContext, heights: Heights): { heights: Heights; comes: (page: Page, text: string, first: () => void) => Promise<void> } {
  let before: { page: Page; first: () => void } | undefined;
  let without = false;
  return {
    heights: (el) => {
      if (before !== undefined && before.page.shown("held") !== undefined) {
        const { first } = before;
        before = undefined;
        without = true;
        first();
        without = false;
      }
      return without && kindOf(el) === "held" ? 0 : heights(el);
    },
    comes: async (page, text, first) => {
      page.held = heldBack(text);
      before = { page, first };
      await act(async () => t.mock.timers.tick(POLL_MS));
      await settle();
      assert.ok(before === undefined, "the message that waits came");
    },
  };
}

// withLines opens a conversation at its end over a field so many lines higher than an
// empty one. emptied is the box as its text left, and at how high the field and what's
// over the column are.
async function withLines(
  t: TestContext,
  lines: number,
  n: number,
  body: (page: Page, comes: (first: () => void) => Promise<void>, emptied: () => void, at: { lines: number; over: number }) => Promise<void>,
): Promise<void> {
  const at = { lines, over: 40 };
  const { heights, comes } = inOneFrame(t, (el) => {
    const kind = kindOf(el);
    return kind === "message-field" ? 60 + at.lines * FIELD_LINE : kind === "conversation-top" ? at.over : heightOf(el);
  });
  await withPage(
    t,
    { items: items(n) },
    async (page) => {
      page.mark = "working";
      await page.poll({ items: items(n) });
      const emptied = () => {
        at.lines = 0;
        // Like a browser, the made-up column keeps scrollTop within its end, once it's read.
        void page.column().scrollTop;
      };
      await body(page, (first) => comes(page, LAST, first), emptied, at);
    },
    VIEW,
    heights,
  );
}

for (const [lines, n] of [
  [2, 20],
  [7, 20],
  // All of it fits once the box is empty.
  [7, 7],
] as const) {
  test(`the end shows when a message that waits comes in the frame in which the box got ${lines} lines lower, under ${n} items`, async (t) => {
    await withLines(t, lines, n, async (page, comes, emptied) => {
      const before = page.column().scrollTop;
      assert.ok(before > 0 && page.fromEnd() === 0, "there's something to scroll, and the end shows");
      await comes(() => {
        emptied();
        assert.ok(page.column().scrollTop < before, "the browser scrolled it back");
      });
      assert.equal(page.fromEnd(), 0, `it doesn't stop short of its end: ${page.fromEnd()} pixels`);
      await page.poll({ items: items(n + 1) });
      assert.equal(page.fromEnd(), 0, "it follows what comes next");
    });
  });
}

test("the end shows when the box gets lower in two steps, and a message that waits comes with the second", async (t) => {
  await withLines(t, 7, 20, async (page, comes, emptied, at) => {
    at.lines = 3;
    await page.scrollTo(page.column().scrollTop);
    assert.equal(page.fromEnd(), 0, "the end shows after the first step");
    await comes(emptied);
    assert.equal(page.fromEnd(), 0);
    page.held = undefined;
    await page.poll({ items: items(21) });
    assert.equal(page.fromEnd(), 0, "it follows what comes in the next frame");
  });
});

for (const [what, first] of [
  ["the window got higher", (page: Page) => void (page.layout.view += 100)],
  ["what stands over the column went", (_: Page, at: { over: number }) => void (at.over = 0)],
] as const) {
  test(`the end shows when a message that waits comes in the frame in which ${what}`, async (t) => {
    await withLines(t, 0, 20, async (page, comes, _, at) => {
      const before = page.column().scrollTop;
      await comes(() => {
        first(page, at);
        assert.ok(page.column().scrollTop < before, "the browser scrolled it back");
      });
      assert.equal(page.fromEnd(), 0);
    });
  });
}

test("the end shows when a message that waits comes in the frame in which the box got higher", async (t) => {
  await withLines(t, 0, 20, async (page, comes, _, at) => {
    const before = page.column().scrollTop;
    await comes(() => {
      at.lines = 7;
      assert.equal(page.column().scrollTop, before, "the browser didn't scroll it");
    });
    assert.equal(page.fromEnd(), 0);
  });
});

// On a zoomed page heights end between pixels, and the browser, it's assumed, rounds scrollTop
// to a pixel of the screen. The end worked out from rounded heights is then up to 1.63 pixels
// off at 80 percent zoom.
test("the end shows when a message that waits comes in the frame in which the box got lower, on a zoomed page", async (t) => {
  await withLines(t, 7, 20, async (page, comes, emptied, at) => {
    const parts = items(20).map((item, i) => (i < 6 ? { ...item, text: PART } : item));
    at.over = 39.6;
    await page.poll({ items: parts });
    assert.ok(page.fromEnd() <= 1, "the end shows");
    const worked = Reflect.get(page.column(), "scrollHeight") - Reflect.get(page.column(), "clientHeight") - 7 * FIELD_LINE;
    await comes(() => {
      emptied();
      page.column().scrollTop = worked - 1.63;
      assert.equal(page.column().scrollTop, worked - 1.63);
    });
    assert.ok(page.fromEnd() <= 1, `it stops short of its end: ${page.fromEnd()} pixels`);
  });
});

// The box also gets lower without a send, as when a person deletes their text. After a send
// the view goes to the end, wherever it stood.
for (const [up, moved] of [
  [30, true],
  [300, false],
] as const) {
  test(`${up} pixels over the end what's read stays when a message that waits comes in the frame in which the box got lower`, async (t) => {
    await withLines(t, 7, 20, async (page, comes, emptied) => {
      await page.scrollTo(page.column().scrollTop - up);
      const before = page.column().scrollTop;
      const read = page.top(page.item("m16"));
      await comes(() => {
        emptied();
        assert.equal(page.column().scrollTop < before, moved, "whether the browser scrolled it back");
      });
      assert.equal(page.top(page.item("m16")), read);
      await page.poll({ items: items(21) });
      assert.equal(page.top(page.item("m16")), read, "it doesn't follow what comes next");
    });
  });
}

for (const up of [2.1, 4, 200]) {
  test(`a scroll up by ${up} pixels stands in the frame in which the box got lower and a message that waits comes`, async (t) => {
    await withLines(t, 7, 20, async (page, comes, emptied) => {
      let read = 0;
      await comes(() => {
        emptied();
        page.column().scrollTop -= up;
        read = page.top(page.item("m14"));
      });
      assert.equal(page.top(page.item("m14")), read);
      await page.poll({ items: items(21) });
      assert.equal(page.top(page.item("m14")), read, "it doesn't follow what comes next");
    });
  });
}

test("a scroll down to the end stands in the frame in which the box got lower and a message that waits comes", async (t) => {
  await withLines(t, 7, 20, async (page, comes, emptied) => {
    await page.scrollTo(page.column().scrollTop - 300);
    let read = 0;
    await comes(() => {
      emptied();
      page.column().scrollTop += page.fromEnd();
      read = page.top(page.item("m16"));
    });
    assert.equal(page.top(page.item("m16")), read);
  });
});

test("a request's buttons keep their distance from the box when a message that waits comes in the frame in which it got lower", async (t) => {
  await withLines(t, 7, 20, async (page, comes, emptied) => {
    await page.poll({ items: items(20), card });
    const over = () => {
      const last = elements(page.shown("permission-card")).filter((e) => e.localName === "button").at(-1);
      assert.ok(last, "the request's last button");
      return page.layout.rect(page.column()).bottom - page.layout.rect(last).bottom;
    };
    const before = over();
    assert.ok(before >= 0 && page.fromEnd() === 0, "the buttons and the end show");
    await comes(emptied);
    assert.equal(over(), before);
  });
});

test("a rounding of half a pixel at the end isn't a scroll up, and half pixels that add up are", async (t) => {
  for (const [steps, follows] of [
    [1, true],
    [4, false],
  ] as const) {
    await withPage(t, { items: items(12) }, async (page) => {
      for (let i = 0; i < steps; i++) {
        await page.scrollTo(page.column().scrollTop - 0.5);
      }
      await page.poll({ items: items(13) });
      assert.equal(page.fromEnd() === 0, follows, `${steps} steps`);
    });
    t.mock.timers.reset();
  }
});

for (const [name, shown] of CARDS) {
  test(`a slow scroll up from an end between two pixels isn't undone, with a ${name} in view`, async (t) => {
    const parted = items(12).map((item, i) => (i === 0 ? { ...item, text: PART } : item));
    await withPage(t, { items: parted, ...shown }, async (page) => {
      // The page goes to a whole pixel; the person scrolls on to the very end.
      await page.scrollTo(page.column().scrollTop + 10);
      const from = page.column().scrollTop;
      assert.equal(from % 1, PART_HEIGHT);
      for (let i = 1; i <= 4; i++) {
        await page.scrollTo(page.column().scrollTop - 1);
        assert.equal(page.column().scrollTop, from - i);
      }
    });
  });
}

test("the conversation's column, a Tab stop, is named by the session's name", async (t) => {
  await withPage(t, { items: items(2) }, async (page) => {
    const column = page.column();
    assert.equal(column.getAttribute("tabindex"), "0");
    assert.equal(column.getAttribute("role"), "group");
    const by = page.all().filter((e) => e.getAttribute("id") === column.getAttribute("aria-labelledby"));
    assert.deepEqual(by.map((e) => [e.localName, e.textContent]), [["h2", "alpha"]]);
  });
});

test("the box growing and shrinking keeps the end at its upper edge, and the line being read where it is", async (t) => {
  await withPage(t, { items: items(20) }, async (page) => {
    page.mark = "your_turn";
    await page.poll({ items: items(20) });
    const height = page.layout.rect(page.column()).bottom;
    page.answer = { result: "refused", reason: "busy", sentence: "The session is busy.", detail: "" };
    await page.type("then the docs");
    await page.submit();
    await page.poll({ items: items(20) });
    assert.ok(page.layout.rect(page.column()).bottom < height, "the box grew upward");
    assert.equal(page.fromEnd(), 0);
    // Emptying the box drops what it said about the text.
    await page.type("");
    await page.poll({ items: items(20) });
    assert.equal(page.layout.rect(page.column()).bottom, height);
    assert.equal(page.fromEnd(), 0);

    await page.scrollTo(300);
    const read = page.top(page.item("m3"));
    await page.type("then the docs");
    await page.submit();
    await page.poll({ items: items(20) });
    assert.equal(page.top(page.item("m3")), read);
    await page.type("");
    await page.poll({ items: items(20) });
    assert.equal(page.top(page.item("m3")), read);
  });
});

for (const [name, doc] of [["with no card", {}], ["with a card under it", { card }]] as const) {
  test(`the waiting message ${name} stands after the newest item, and coming, being sent and going it moves neither the box, nor the card, nor the line being read`, async (t) => {
    const held: Held = { id: "h1", state: "waiting", text: "then the docs", declined: [], created: "2026-12-01T10:00:00Z" };
    const prompt: Item = { id: "p1", kind: "prompt", time: "2026-12-01T10:30:00Z", text: "then the docs" };
    const states: [string, Held | undefined, Item[]][] = [
      ["it waits", held, items(20)],
      ["it's joined by another", { ...held, text: "then the docs\n\nand the tests" }, items(20)],
      ["it's being sent", { ...held, state: "sending", last_attempt: "2026-12-01T10:30:00Z" }, items(20)],
      ["it's sent", { ...held, state: "delivered", last_attempt: "2026-12-01T10:30:00Z" }, items(20)],
      ["it's an ordinary message", undefined, [...items(20), prompt]],
    ];
    await withPage(t, { items: items(20), ...doc }, async (page) => {
      const box = () => [page.top(page.field()), page.top(page.send())];
      const before = box();
      const run = async (check: (when: string) => void) => {
        for (const [when, now, all] of states) {
          page.held = now;
          await page.poll({ items: all, ...doc });
          assert.deepEqual(box(), before, when);
          check(when);
        }
        await page.poll({ items: items(20), ...doc });
      };
      // Over the box's upper edge, which "Sent" stands on once it's sent.
      const over = () => (!("card" in doc) ? undefined : page.layout.rect(page.column()).bottom - page.top(page.shown("permission-card")));
      const at = over();
      await run((when) => {
        assert.equal(page.fromEnd(), 0, when);
        assert.equal(over(), at, when);
        const bubble = page.all().find((e) => e.hasClass("held"));
        assert.equal(bubble === undefined, when === "it's an ordinary message");
        if (bubble !== undefined) {
          assert.equal(page.top(bubble), page.layout.rect(page.item("m19")).bottom, when);
          assert.ok(page.within(bubble), when);
        }
      });
      await page.scrollTo(300);
      const read = page.top(page.item("m3"));
      await run((when) => assert.equal(page.top(page.item("m3")), read, when));
    });
  });
}

test("a long message that waits stays where it's being read as answers arrive over it", async (t) => {
  await withPage(
    t,
    { items: items(20) },
    async (page) => {
      page.held = { id: "h1", state: "waiting", text: `then the docs ${LAST}`, declined: [], created: "2026-12-01T10:00:00Z" };
      await page.poll({ items: items(20) });
      const bubble = () => page.all().find((e) => e.hasClass("held"))!;
      // Its start is out of view over the column, and so is its end under it.
      await page.scrollTo(page.column().scrollTop + page.top(bubble()) - page.top(page.column()) + 20);
      const at = page.top(bubble());
      assert.ok(at < page.top(page.column()) && page.fromEnd() > 0, "only the message is in view");
      await page.poll({ items: items(22) });
      assert.equal(page.top(bubble()), at);
    },
    500,
  );
});

// READ_ON marks a long prompt, whose lines hold a character for every 10 pixels
// of the column's width and are LINE pixels high each.
const READ_ON = "Read on. ";
const LINE = 20;
const longPrompt = (id: string, length: number): Item => ({ id, kind: "prompt", time: "2026-12-01T10:00:00Z", text: READ_ON.padEnd(length, "x") });

// Wrapped is the made-up layout of the long prompts: how wide the column is,
// and how much taller each is by what's open under its text.
class Wrapped {
  width = 800;
  open = 0;

  perLine(): number {
    return this.width / 10;
  }

  height(el: FakeElement): number | undefined {
    const text = el.getAttribute("data-item") === null ? "" : textIn(el);
    return text === "" ? undefined : Math.ceil(text.length / this.perLine()) * LINE + this.open;
  }

  // line is where the line that holds a character stands.
  line(layout: LaidOut, item: FakeElement, at: number): number {
    return layout.rect(item).top + Math.floor(at / this.perLine()) * LINE;
  }

  // atEdge is the character that starts the line at the column's upper edge.
  atEdge(layout: LaidOut, item: FakeElement, column: FakeElement): number {
    return Math.floor((layout.rect(column).top - layout.rect(item).top) / LINE) * this.perLine();
  }
}

// textIn is a long prompt's text, or "" for any other element.
function textIn(el: FakeElement): string {
  return elements(el).find((e) => e.localName === "p" && e.textContent.startsWith(READ_ON))?.textContent ?? "";
}

// withWrapped opens a conversation scrolled up, over a layout in which long
// prompts break their lines at the column's width. resize gives it another one.
async function withWrapped(
  t: TestContext,
  start: Item[],
  body: (page: Page, wrapped: Wrapped, resize: (width: number) => Promise<void>) => Promise<void>,
): Promise<void> {
  const wrapped = new Wrapped();
  await withPage(
    t,
    { items: start },
    async (page) => {
      page.mark = "your_turn";
      await page.poll({ items: start });
      const itemOf = (node: FakeNode): FakeElement => {
        for (let n: FakeNode | null = node; n !== null; n = n.parentNode) {
          if (n instanceof FakeElement && n.getAttribute("data-item") !== null) {
            return n;
          }
        }
        throw new Error("a range outside the items");
      };
      // As much of a Range as the page uses: over an element's content, or over
      // some of a text's characters.
      class FakeRange {
        private node!: FakeNode;
        private from = 0;
        private to = 0;
        selectNodeContents(node: FakeNode): void {
          [this.node, this.from, this.to] = [node, 0, node.textContent.length];
        }
        setStart(node: FakeNode, at: number): void {
          [this.node, this.from] = [node, at];
        }
        setEnd(node: FakeNode, at: number): void {
          [this.node, this.to] = [node, at];
        }
        getBoundingClientRect(): { top: number; bottom: number; height: number } {
          const item = itemOf(this.node);
          const whole = page.layout.rect(item);
          let [top, bottom] = [whole.top, whole.top + LINE];
          if (this.node === item) {
            bottom = whole.bottom;
          } else if (this.node.textContent.startsWith(READ_ON)) {
            [top, bottom] = [wrapped.line(page.layout, item, this.from), wrapped.line(page.layout, item, this.to - 1) + LINE];
          }
          return { top, bottom, height: bottom - top };
        }
      }
      Reflect.set(dom.document, "createRange", () => new FakeRange());
      Object.defineProperty(FakeElement.prototype, "clientWidth", { configurable: true, get: () => wrapped.width });
      try {
        // What watches sizes in a browser looks on a scroll event here.
        await body(page, wrapped, async (width) => {
          wrapped.width = width;
          await page.fire(page.column(), "scroll");
        });
      } finally {
        Reflect.deleteProperty(FakeElement.prototype, "clientWidth");
        Reflect.deleteProperty(dom.document, "createRange");
      }
    },
    VIEW,
    (el) => wrapped.height(el) ?? heightOf(el),
  );
}

test("scrolled up with a long message cut by the upper edge, another width leaves the first item whose start shows where it is", async (t) => {
  const start = [...items(3), longPrompt("long", 4000), ...items(12).slice(4)];
  await withWrapped(t, start, async (page, _, resize) => {
    const edge = page.top(page.column());
    await page.scrollTo(page.column().scrollTop + page.layout.rect(page.item("long")).bottom - edge - 60);
    assert.ok(page.top(page.item("long")) < edge, "the long message is cut");
    const [at, scrolled] = [page.top(page.item("m4")), page.column().scrollTop];
    assert.equal(at, edge + 60);
    for (const width of [500, 200, 400]) {
      await resize(width);
      assert.equal(page.top(page.item("m4")), at, `${width} wide`);
    }
    await resize(800);
    assert.equal(page.column().scrollTop, scrolled, "back at the first width it shows what it did");

    await page.scrollTo(Number.MAX_SAFE_INTEGER);
    for (const width of [300, 800]) {
      await resize(width);
      assert.equal(page.fromEnd(), 0, `at the end, ${width} wide`);
    }
  });
});

test("scrolled up in a message that fills the view, another width leaves the line at the upper edge there", async (t) => {
  await withWrapped(t, [...items(3), longPrompt("long", 20_000), ...items(12).slice(4)], async (page, wrapped, resize) => {
    const item = page.item("long");
    const edge = page.top(page.column());
    // 7 pixels of the line at the edge are cut.
    await page.scrollTo(page.column().scrollTop + page.top(item) - edge + 100 * LINE + 7);
    const scrolled = page.column().scrollTop;
    const read = wrapped.atEdge(page.layout, item, page.column());
    assert.equal(read, 100 * 80);
    assert.ok(page.layout.rect(item).bottom > page.layout.rect(page.column()).bottom, "it fills the view");
    // Many small steps, there and back: what each rounds to a line doesn't add up.
    const widths = Array.from({ length: 30 }, (_, i) => 790 - 20 * i);
    for (const width of [...widths, ...widths.reverse()]) {
      await resize(width);
      assert.equal(wrapped.line(page.layout, item, read) - edge, -7, `${width} wide`);
    }
    await resize(800);
    assert.equal(page.column().scrollTop, scrolled, "back at the first width it shows what it did");
  });
});

test("scrolled up, folding the list, bringing it back and moving its edge leave what's being read where it is", async (t) => {
  Reflect.set(window, "innerWidth", 1200);
  t.after(() => void Reflect.deleteProperty(window, "innerWidth"));
  await withWrapped(t, [...items(3), longPrompt("long", 4000), ...items(12).slice(4)], async (page, _, resize) => {
    // The column gets what the list or the bar leaves of the window.
    const lists = () => Number.parseInt(page.shown("layout").style["gridTemplateColumns"] ?? "", 10);
    const take = () => resize(1200 - lists());
    const fold = async () => {
      await page.fire(elements(page.shown("fold-row")).find((e) => e.localName === "button")!, "click");
      await take();
    };
    await take();
    await page.scrollTo(page.column().scrollTop + page.layout.rect(page.item("long")).bottom - page.top(page.column()) - 60);
    const [at, scrolled, open] = [page.top(page.item("m4")), page.column().scrollTop, lists()];
    await fold();
    assert.ok(lists() < open, "the list folded");
    assert.notEqual(page.column().scrollTop, scrolled, "the long message has fewer lines");
    assert.equal(page.top(page.item("m4")), at, "folded");
    await fold();
    assert.equal(lists(), open);
    assert.equal(page.top(page.item("m4")), at, "back");
    assert.equal(page.column().scrollTop, scrolled);
    await act(async () => void page.shown("list-edge").dispatchEvent(new FakeEvent("keydown", { key: "End" })));
    await take();
    assert.ok(lists() > open, "the list got wider");
    assert.equal(page.top(page.item("m4")), at, "with a wider list");
  });
});

test("scrolled at one width, another width keeps what's read now, not what was read before", async (t) => {
  await withWrapped(t, [...items(3), longPrompt("long", 4000), ...items(13).slice(4)], async (page, _, resize) => {
    await page.scrollTo(page.column().scrollTop + page.layout.rect(page.item("long")).bottom - page.top(page.column()) - 60);
    await resize(500);
    await page.scrollTo(page.column().scrollTop - 400);
    const [long, scrolled] = [page.top(page.item("long")), page.column().scrollTop];
    await page.scrollTo(scrolled + 520);
    const read = page.top(page.item("m5"));
    assert.ok(page.top(page.item("m4")) < page.top(page.column()) && read > page.top(page.column()), "another item is the first whose start shows");
    assert.equal(page.top(page.item("long")), long - 520);
    await resize(800);
    assert.equal(page.top(page.item("m5")), read);
  });
});

test("the end of the scroll can keep what's read from its place, and it's back there once there's room", async (t) => {
  await withWrapped(t, [...items(12), longPrompt("long", 4000)], async (page, _, resize) => {
    await page.scrollTo(page.column().scrollTop + page.top(page.item("m11")) - page.top(page.column()) - 10);
    const [at, scrolled] = [page.top(page.item("m11")), page.column().scrollTop];
    assert.ok(page.fromEnd() > 0, "scrolled up");
    await resize(8000);
    assert.equal(page.fromEnd(), 0, "the wide view stands at its end");
    assert.ok(page.top(page.item("m11")) > at, "there was room to keep the item in place");
    await resize(800);
    assert.equal(page.top(page.item("m11")), at);
    assert.equal(page.column().scrollTop, scrolled);

    await resize(8000);
    const wide = page.top(page.item("m11"));
    await page.poll({ items: [...items(12), longPrompt("long", 4000), ...items(20).slice(12)] });
    assert.equal(page.top(page.item("m11")), wide, "at the same width room below moves nothing");
  });
});

test("the start of the scroll can keep what's read from its place, and it's back there once there's room", async (t) => {
  await withWrapped(t, [longPrompt("long", 4000), ...items(12)], async (page, _, resize) => {
    const edge = page.top(page.column());
    await page.scrollTo(page.column().scrollTop + page.layout.rect(page.item("long")).bottom - edge - 400);
    const [at, scrolled] = [page.top(page.item("m0")), page.column().scrollTop];
    assert.ok(page.top(page.item("long")) < edge, "the long message is cut");
    await resize(8000);
    assert.equal(page.column().scrollTop, 0, "the wide view stands at its start");
    assert.ok(page.top(page.item("m0")) < at, "there was room to keep the item in place");
    await resize(800);
    assert.equal(page.top(page.item("m0")), at);
    assert.equal(page.column().scrollTop, scrolled);
  });
});

test("scrolled up, something opened in a message cut by the upper edge opens downward: at the same width the message stays", async (t) => {
  await withWrapped(t, [...items(3), longPrompt("long", 4000), ...items(12).slice(4)], async (page, wrapped) => {
    const edge = page.top(page.column());
    await page.scrollTo(page.column().scrollTop + page.layout.rect(page.item("long")).bottom - edge - 260);
    const [at, after] = [page.top(page.item("long")), page.top(page.item("m4"))];
    assert.ok(at < edge, "the message is cut");
    wrapped.open = 120;
    await page.fire(page.column(), "scroll");
    assert.equal(page.top(page.item("long")), at);
    assert.equal(page.top(page.item("m4")), after + 120, "what's under it made room");
  });
});

for (const [what, lost, says] of [
  ["deleted", { status: "nothing_recorded" }, RECORD_GONE],
  ["unreadable", { status: "unreadable", error: "it isn't JSON" }, "Couldn't read this session's record: it isn't JSON"],
] as const) {
  test(`a record that's ${what} while its conversation is open: the sentence shows over the box, what was typed stays, and the end shows once it's back`, async (t) => {
    await withPage(t, { items: items(30) }, async (page) => {
      await page.type("half a thought");
      const field = page.field();
      const box = page.top(field);
      await page.poll(lost);
      const notice = elements(page.column()).find((e) => e.localName === "p" && e.textContent === says);
      assert.ok(notice !== undefined && page.within(notice), page.text());
      assert.ok(page.field() === field && page.typed() === "half a thought" && page.top(field) === box, "the box, its place and its text stay");
      assert.ok(page.within(page.item("m29")), "the newest message stays over the sentence");
      assert.ok(page.newest() === undefined, "nothing is further down");
      await page.poll({ items: items(30) });
      assert.equal(page.fromEnd(), 0);
      assert.ok(page.within(page.item("m29")), "the newest message shows");
    });
  });

  test(`a record that's ${what} while someone reads further up moves nothing, and the button leads to the sentence`, async (t) => {
    await withPage(t, { items: items(30) }, async (page) => {
      await page.scrollTo(100);
      const read = page.top(page.item("m2"));
      await page.poll(lost);
      assert.equal(page.top(page.item("m2")), read, "the line being read stays");
      assert.equal(page.newest()?.textContent, NEWEST_MESSAGES);
      await page.fire(page.newest()!, "click");
      const notice = elements(page.column()).find((e) => e.localName === "p" && e.textContent === says);
      assert.ok(notice !== undefined && page.within(notice), page.text());
    });
  });
}

// LOW_VIEW is a low window's height, and SEEN where what can be seen of it ends:
// the strip lies under that.
const LOW_VIEW = 320;
const SEEN = LOW_VIEW - STRIP;

// A permission card's parts as Chrome draws them: what's over its words, a line of
// them, and what's from there to the next part. Allow once is ALLOW under the last line.
const CARD_PARTS: Record<string, number> = { label: 60, "text-line": 20, actions: 78 };
const ALLOW = 23;
const TEN_LINES = Array.from({ length: 10 }, (_, i) => `make part-${i}`).join("\n");

// asDrawn is heightOf with a permission card as high as its words make it.
const asDrawn: Heights = (el) => {
  if (el.hasClass("permission-card")) {
    return undefined;
  }
  const part = Object.keys(CARD_PARTS).find((name) => el.hasClass(name));
  return part === undefined ? heightOf(el) : CARD_PARTS[part];
};

// withLow opens a conversation in a low window, where the lines, the column and
// the box scroll as one under the header.
async function withLow(t: TestContext, start: Partial<ConversationDoc>, body: (page: Page) => Promise<void>, heights: Heights = heightOf): Promise<void> {
  await withPage(
    t,
    start,
    async (page) => {
      await page.sized(true, LOW_VIEW);
      await body(page);
    },
    VIEW,
    heights,
  );
}

test("on a low window a conversation shows its end over the strip, follows it, and stays with the line being read", async (t) => {
  await withLow(t, { items: items(20) }, async (page) => {
    page.mark = "your_turn";
    await page.poll({ items: items(20) });
    const bottom = (id: string) => page.layout.rect(page.item(id)).bottom;
    assert.equal(bottom("m19"), SEEN, "the newest message ends at the strip");
    assert.ok(page.newest() === undefined, "the end is in view");
    await page.poll({ items: items(22) });
    assert.equal(bottom("m21"), SEEN, "what arrives shows");
    await page.wholeTo(page.whole().scrollTop - 150);
    const read = page.top(page.item("m19"));
    await page.poll({ items: items(25) });
    assert.equal(page.top(page.item("m19")), read, "scrolled up, nothing moves");
    assert.equal(page.newest()?.textContent, NEWEST_MESSAGES);
    assert.ok((page.newest()!.parentNode as FakeElement).parentNode === page.whole(), "the button stands in what scrolls");
    await page.fire(page.newest()!, "click");
    await settle();
    assert.equal(bottom("m24"), SEEN, "the button goes to the end");
    assert.equal(page.column().scrollTop, 0, "the column never scrolls by itself");
  });
});

// The lines under the header are as tall as what's in them here, and a removal's
// notice as tall as the test says.
const withNotice = (tall: number): Heights => (el) => {
  if (el.hasClass("remove-notice")) {
    return tall;
  }
  return el.hasClass("conversation-top") ? undefined : heightOf(el);
};

for (const [what, answer] of [
  ["a refusal", { result: "refused", reason: "unpushed-work", sentence: "The session wasn't removed.", detail: "", declined: [] }],
  ["bunki can't tell", { result: "unreadable", sentence: "x", declined: [] }],
] as const) {
  for (const [where, from] of [["at the start", 0], ["in the middle", 900], ["at the end", undefined]] as const) {
    for (const tall of [60, 400]) {
      test(`on a low window a removal's notice shows and stays as more arrives: ${what}, ${tall} high, the person ${where}`, async (t) => {
        await withPage(t, { items: items(20) }, async (page) => {
          await page.sized(true, LOW_VIEW);
          page.answer = answer;
          if (from !== undefined) {
            await page.wholeTo(from);
          }
          await page.fire(page.dots(), "click");
          await page.fire(page.shown("more-remove"), "click");
          await page.fire(page.shown("remove-danger"), "click");
          await settle();
          const at = () => page.layout.rect(page.shown("remove-notice"));
          const shows = (when: string) => assert.ok(tall > SEEN - HEADER ? at().top === HEADER : at().top >= HEADER && at().bottom <= SEEN, `${when}: ${JSON.stringify(at())}`);
          shows("as it comes");
          const first = at();
          await page.poll({ items: items(23) });
          assert.deepEqual(at(), first, "new messages");
          await page.poll({ items: items(23), card });
          assert.deepEqual(at(), first, "a card");
        }, VIEW, withNotice(tall));
      });
    }
  }
}

test("on a low window a removal's notice stays when all of a short conversation showed and more arrives, and the end is followed again once the person goes there", async (t) => {
  await withPage(t, { items: items(1) }, async (page) => {
    await page.sized(true, 600);
    page.answer = { result: "unreadable", sentence: "x", declined: [] };
    await page.fire(page.dots(), "click");
    await page.fire(page.shown("more-remove"), "click");
    await page.fire(page.shown("remove-danger"), "click");
    await settle();
    const at = () => page.layout.rect(page.shown("remove-notice"));
    const first = at();
    assert.ok(first.top >= HEADER && page.whole().scrollTop === 0, "all of it shows");
    await page.poll({ items: items(1) });
    await page.poll({ items: items(8) });
    assert.deepEqual(at(), first, "new messages");
    const end = () => page.layout.rect(page.item("m7")).bottom - (600 - STRIP);
    assert.ok(end() > 0, "the end is further down");
    await page.wholeTo(page.whole().scrollTop + end());
    await page.poll({ items: items(10) });
    assert.equal(page.layout.rect(page.item("m9")).bottom, 600 - STRIP, "the end again");
  }, VIEW, withNotice(60));
});

// Only a whole text goes on to the end of the conversation once it's shown.
test("on a low window a removal's notice that's in view leaves the view where it is, however near the end of the conversation is", async (t) => {
  await withPage(t, { items: items(5) }, async (page) => {
    // The end is NEAR further down, and the notice at least that far under the header, so
    // it would still show at the end.
    const NEAR = 5;
    await page.sized(true, 600);
    await page.wholeTo(0);
    await page.sized(true, page.layout.rect(page.column()).bottom + STRIP - NEAR);
    page.answer = { result: "unreadable", sentence: "x", declined: [] };
    await page.fire(page.dots(), "click");
    await page.fire(page.shown("more-remove"), "click");
    await page.fire(page.shown("remove-danger"), "click");
    await settle();
    const seen = page.layout.view - STRIP;
    assert.ok(page.top(page.shown("remove-notice")) - NEAR >= HEADER, `the notice would still show at the end: it's at ${page.top(page.shown("remove-notice"))}`);
    assert.equal(page.layout.rect(page.column()).bottom - seen, NEAR, "nothing moved");
    assert.equal(page.whole().scrollTop, 0);
  });
});

test("on a low window a waiting card taller than what can be seen shows from its start, and once scrolled to its end it stays there", async (t) => {
  await withLow(t, { items: items(20) }, async (page) => {
    await page.poll({ items: items(20), card });
    const at = () => page.layout.rect(page.shown("permission-card"));
    assert.equal(at().top, HEADER, "it shows from its start");
    await page.wholeTo(page.whole().scrollTop + at().bottom - SEEN);
    assert.equal(at().bottom, SEEN);
    await page.poll({ items: items(23), card });
    assert.equal(at().bottom, SEEN, "it stays as more arrives over it");
  });
});

test("on a low window a card that arrives while the person types moves neither the field nor the view to itself, and no key in the field answers it", async (t) => {
  await withLow(t, { items: items(20) }, async (page) => {
    await page.wholeTo(Number.MAX_SAFE_INTEGER);
    const field = page.field();
    dom.document.activeElement = field;
    await page.type("half a");
    const at = page.top(field);
    assert.ok(at >= HEADER && page.layout.rect(field).bottom <= SEEN, "the field is in view");
    await page.poll({ items: items(22) });
    assert.equal(page.top(field), at, "messages go up from the box");
    page.held = { id: "h1", state: "waiting", text: "then the docs", declined: [], created: "2026-12-01T10:00:00Z" };
    await page.poll({ items: items(22), card: { ...card, text: TEN_LINES } });
    assert.ok(page.shown("held"), "the waiting message came at the conversation's end too");
    assert.equal(page.top(field), at, "the field stays");
    assert.ok(page.layout.rect(page.shown("permission-card")).bottom <= at, "the card is over the box");
    assert.ok(page.newest() === undefined, "its buttons are in view, so nothing leads to it");
    for (const key of ["Enter", " "]) {
      for (const type of ["keydown", "keyup"]) {
        const event = new FakeEvent(type, { key, shiftKey: key === "Enter" });
        await act(async () => {
          field.dispatchEvent(event);
        });
      }
      await settle();
    }
    assert.ok(dom.document.activeElement === field && page.field() === field, "the focus stays in the field");
    assert.equal(page.typed(), "half a");
    assert.deepEqual(page.posted, [], "nothing was answered or sent");
    await page.wholeTo(300);
    assert.equal(page.newest()?.textContent, WAITING_ON_YOU);
    await page.fire(page.newest()!, "click");
    await settle();
    assert.equal(page.top(page.shown("permission-card")), HEADER, "the button leads to the card's start");
    dom.document.activeElement = dom.document.body;
  }, asDrawn);
});

// A refusal keeps its place in the box as a request comes, and takes room from it.
const refusedOf = (heights: Heights, lines: number): Heights => (el) => (el.hasClass("message-notes") ? 20 * lines : heights(el));
for (const [name, lines, asks] of [
  ["a request", 6, { card }],
  ["a question", 6, { question }],
  ["a question, with no refusal there,", 0, { question }],
] as const) {
  test(`on a low window ${name} that comes under a person at the box shows from its start when none of its words would show, and the focus stays in the field`, async (t) => {
    await withLow(t, { items: items(20) }, async (page) => {
      const field = page.field();
      if (lines > 0) {
        page.answer = { result: "refused", reason: "busy", sentence: "The session is busy.", detail: "" };
        await page.type("and the docs");
        await page.submit();
      }
      await page.wholeTo(Number.MAX_SAFE_INTEGER);
      dom.document.activeElement = field;
      const at = page.top(field);
      await page.poll({ items: items(22) });
      assert.equal(page.top(field), at, "messages go up from the box");
      await page.poll({ items: items(22), ...asks });
      assert.equal(page.top(page.shown("question" in asks ? "question-card" : "permission-card")), HEADER, "from its start, under the header");
      assert.ok(dom.document.activeElement === field && page.field() === field, "the focus stays");
      if (lines > 0) {
        assert.equal(page.typed(), "and the docs");
        assert.ok(page.text().includes("The session is busy."), "and so does the refusal");
      }
      dom.document.activeElement = dom.document.body;
    }, refusedOf(asDrawn, lines));
  });
}

for (const [name, lines] of [["with a refusal in the box", 6], ["with none", 0]] as const) {
  test(`on a low window a request leaves a person who scrolled up where they read, ${name}`, async (t) => {
    await withLow(t, { items: items(20) }, async (page) => {
      if (lines > 0) {
        page.answer = { result: "refused", reason: "busy", sentence: "The session is busy.", detail: "" };
        await page.type("and the docs");
        await page.submit();
      }
      dom.document.activeElement = page.field();
      await page.wholeTo(300);
      const read = page.top(page.item("m5"));
      await page.poll({ items: items(20), card });
      assert.equal(page.top(page.item("m5")), read);
      assert.equal(page.newest()?.textContent, WAITING_ON_YOU);
      dom.document.activeElement = dom.document.body;
    }, refusedOf(asDrawn, lines));
  });
}

// lengthOf reads a length of the stylesheet, in pixels, for a window tall pixels high.
function lengthOf(value: string | undefined, tall: number): number {
  const calc = /^calc\(([0-9]+)vh - ([0-9]+)px\)$/.exec(value ?? "");
  if (calc !== null) {
    return (Number(calc[1]) / 100) * tall - Number(calc[2]);
  }
  const token = /^var\((--[a-z0-9-]+)\)$/.exec(value ?? "");
  const px = /^([0-9.]+)px$/.exec(token === null ? (value ?? "") : (new RegExp(`${token[1]}: ([^;]+);`).exec(readFileSync("src/tokens.css", "utf8"))?.[1] ?? ""));
  assert.ok(px !== null, `a length this test can't read: ${value}`);
  return Number(px[1]);
}

// At 480x320 Chrome ends the header at 107. The field's border and padding and the
// room over it are from the stylesheet too, as is the room under it; the card's
// parts are Chrome's (CARD_PARTS).
for (const [draft, wants] of [["an empty field", 32], ["a long draft", 1000]] as const) {
  test(`at 480x320 a whole line of a request's command shows over Allow once with the field in view, with ${draft}`, async (t) => {
    const low = 320;
    const header = 107;
    const [over, side] = (valueOf(".conversation-foot", "padding", null) ?? "").split(" ");
    assert.deepEqual([over, side], ["6px", "20px"]);
    const [inTop, , inBottom] = (valueOf(".message-box > .message-field", "padding", null) ?? "").split(" ");
    const under = lengthOf(valueOf(".conversation-foot", "padding-bottom", LOW_WINDOW) ?? valueOf(".conversation-foot", "padding", null)?.split(" ")[2], low);
    const least = lengthOf(valueOf(".message-field textarea", "min-height", null), low);
    const most = lengthOf(valueOf(".message-field textarea", "max-height", LOW_WINDOW), low);
    const field = Math.max(least, Math.min(wants, most)) + lengthOf(inTop, low) + lengthOf(inBottom, low) + 2;
    const columnEnd = lengthOf(valueOf(".conversation-column", "padding", null)?.split(" ")[2], low);
    const above = columnEnd + lengthOf(over, low);
    const heights: Heights = (el) => (el.hasClass("conversation-head") ? header : el.hasClass("message-field") ? above + field + under : asDrawn(el));
    for (const text of ["make", TEN_LINES]) {
      await withPage(
        t,
        { items: items(20) },
        async (page) => {
          await page.sized(true, low);
          await page.wholeTo(Number.MAX_SAFE_INTEGER);
          dom.document.activeElement = page.field();
          await page.poll({ items: items(20), card: { ...card, text } });
          const lines = page.all().filter((e) => e.hasClass("text-line")).map((e) => page.layout.rect(e));
          const allow = page.top(page.shown("actions")) + ALLOW;
          const whole = lines.filter((line) => line.top >= header && line.bottom <= allow);
          assert.ok(whole.length > 0, `the last line is at ${lines.at(-1)?.top}, the header ends at ${header}`);
          const box = page.layout.rect(page.shown("message-field"));
          assert.ok(box.bottom - under <= low - STRIP, `the field ends at ${box.bottom - under}`);
          t.mock.timers.reset();
        },
        low,
        heights,
      );
    }
  });
}

// Typing draws only the message box again. In a browser it's a ResizeObserver
// that then has the view put right; without one here, a scroll's event does.
test("on a low window the field grows upwards while the person types, and the box's lower edge stays", async (t) => {
  let tall = 60;
  await withPage(t, { items: items(20) }, async (page) => {
    await page.sized(true, LOW_VIEW);
    await page.wholeTo(Number.MAX_SAFE_INTEGER);
    dom.document.activeElement = page.field();
    const grow = async (text: string, to: number) => {
      tall = to;
      await page.type(text);
      await page.fire(page.whole(), "scroll");
    };
    await grow("one line", 60);
    const field = page.shown("message-field");
    const end = page.layout.rect(field).bottom;
    for (const [text, to] of [["one line\nand another", 84], ["one line", 60]] as const) {
      await grow(text, to);
      assert.equal(page.layout.rect(field).bottom, end, `${to} high`);
    }
    dom.document.activeElement = dom.document.body;
  }, VIEW, (el) => (el.hasClass("message-field") ? tall : heightOf(el)));
});

test("a window dragged lower and higher again while the person types keeps the field in view", async (t) => {
  await withPage(t, { items: items(20) }, async (page) => {
    await page.sized(false, 660);
    const field = page.field();
    dom.document.activeElement = field;
    await page.type("half a");
    const heights = [638, 620, 600, 560, 500, 400, 320, 400, 500, 560, 600, 620, 638];
    const tops: number[] = [];
    for (const tall of heights) {
      await page.sized(true, tall);
      const { top, bottom } = page.layout.rect(field);
      assert.ok(top >= HEADER && bottom <= tall - STRIP, `${tall} high: the field is at ${top} to ${bottom}`);
      tops.push(top);
    }
    assert.deepEqual(tops, [...tops].reverse(), "it comes back the way it went");
    dom.document.activeElement = dom.document.body;
  });
});

// The box can be in view without a scroll on to it: in a short conversation, and
// once a card over it is gone.
for (const [name, count, tall] of [
  ["a request", 1, 380],
  ["a request", 1, 580],
  ["a question", 2, 580],
  ["three messages", 1, 580],
] as const) {
  test(`on a low window ${tall} high with ${count} on it, ${name} coming while the person types leaves the field where it is`, async (t) => {
    await withLow(t, { items: items(count) }, async (page) => {
      await page.sized(true, tall);
      const field = page.field();
      dom.document.activeElement = field;
      await page.type("half a");
      const at = page.top(field);
      assert.equal(page.whole().scrollTop, 0, "nobody scrolled");
      const more = { "a request": { card }, "a question": { question }, "three messages": {} }[name];
      await page.poll({ items: items(name === "three messages" ? count + 3 : count), ...more });
      assert.equal(page.top(field), at);
      await page.poll({ items: items(count + 6), ...more });
      assert.equal(page.top(field), at, "and as more comes");
      dom.document.activeElement = dom.document.body;
    }, asDrawn);
  });
}

test("on a low window a person who types after a card over the box went keeps the field where it is", async (t) => {
  await withLow(t, { items: items(2), card }, async (page) => {
    await page.sized(true, 580);
    await page.wholeTo(0);
    await page.poll({ items: items(2) });
    const field = page.field();
    dom.document.activeElement = field;
    await page.type("half a");
    const at = page.top(field);
    assert.ok(at >= HEADER && page.layout.rect(field).bottom <= 580 - STRIP, "the field is in view");
    await page.poll({ items: items(4) });
    assert.equal(page.top(field), at);
    dom.document.activeElement = dom.document.body;
  });
});

// This holds what a low window does today, not what it should: the box ought to stay.
test("on a low window the box goes down by a message that waits, when it comes in the frame in which the window got higher", async (t) => {
  const { heights, comes } = inOneFrame(t, heightOf);
  await withLow(t, { items: items(20) }, async (page) => {
    page.mark = "working";
    await page.poll({ items: items(20) });
    await page.wholeTo(Number.MAX_SAFE_INTEGER);
    const field = page.field();
    dom.document.activeElement = field;
    await page.type("then the docs");
    const under = () => page.layout.rect(field).bottom - page.layout.view;
    const [at, before] = [under(), page.whole().scrollTop];
    await comes(page, "then the docs", () => {
      page.layout.view += 100;
      assert.equal(page.whole().scrollTop, before - 100, "the browser scrolled it back");
    });
    assert.equal(under(), at + 40);
    dom.document.activeElement = dom.document.body;
  }, heights);
});

test("on a low window a person in the box who hasn't the focus in a field keeps the box where it is", async (t) => {
  await withLow(t, { items: items(20) }, async (page) => {
    await page.wholeTo(Number.MAX_SAFE_INTEGER);
    const at = page.top(page.shown("conversation-foot"));
    await page.poll({ items: items(22), card });
    assert.equal(page.top(page.shown("conversation-foot")), at);
  }, asDrawn);
});

// In a browser a focus scrolls its element into view unless it's told not to.
test("on a low window a refused send leaves the view with a person who scrolled up from the box while it ran", async (t) => {
  await withLow(t, { items: items(20), card }, async (page) => {
    await page.wholeTo(Number.MAX_SAFE_INTEGER);
    const field = page.field();
    let focused = 0;
    Reflect.set(field, "focus", (how?: FocusOptions) => {
      focused++;
      if (how?.preventScroll !== true) {
        page.whole().scrollTop += page.layout.rect(field).bottom - SEEN;
      }
    });
    await page.type("and the docs");
    let refuse = (_: unknown) => {};
    page.answer = new Promise((done) => (refuse = done));
    await page.fire(page.shown("message-box"), "submit");
    assert.equal(page.posted.length, 1);
    await page.wholeTo(300);
    const read = page.top(page.item("m5"));
    await act(async () => refuse({ result: "refused", reason: "busy", sentence: "The session is busy.", detail: "" }));
    await settle();
    assert.equal(focused, 0);
    assert.equal(page.top(page.item("m5")), read);
  });
});

// Each way over the limit of a low window: its height, and the column's width.
for (const [by, wide] of [
  ["height", 800],
  ["width", 400],
] as const) {
  test(`a window that gets low by its ${by} and stops being low again keeps the end, a waiting card and the line being read`, async (t) => {
    const start = [...items(3), longPrompt("long", 4000), ...items(20).slice(4)];
    await withWrapped(t, start, async (page, wrapped) => {
      const cross = async (low: boolean) => {
        wrapped.width = low ? wide : 800;
        await page.sized(low, low && by === "height" ? LOW_VIEW : VIEW);
      };
      const seen = (low: boolean) => (low ? page.layout.view - STRIP : page.layout.rect(page.column()).bottom);
      const edge = (low: boolean) => (low ? HEADER : page.layout.rect(page.column()).top);
      const bottom = (el: FakeElement) => page.layout.rect(el).bottom;
      for (const low of [true, false]) {
        await cross(low);
        assert.equal(bottom(page.item("m19")), seen(low), `low ${low}: the end stays the end`);
      }

      await page.scrollTo(page.column().scrollTop - 400);
      const first = page.item("m9");
      const over = page.top(first) - edge(false);
      const scrolled = page.column().scrollTop;
      assert.ok(over >= 0 && over < 100, `m9 is the first message whose start shows, ${over} down`);
      for (const low of [true, false, true, false]) {
        await cross(low);
        assert.equal(page.top(first) - edge(low), over, `low ${low}: the line being read keeps its distance from the upper edge`);
        await page.poll({ items: start });
        assert.equal(page.top(first) - edge(low), over, `low ${low}: a refresh with nothing new moves nothing`);
      }
      assert.equal(page.column().scrollTop, scrolled);

      page.mark = "waiting";
      await page.scrollTo(Number.MAX_SAFE_INTEGER);
      await page.poll({ items: start, card });
      const request = () => page.shown("permission-card");
      assert.equal(bottom(request()), seen(false));
      for (const low of [true, false]) {
        await cross(low);
        const { top, bottom: end } = page.layout.rect(request());
        assert.ok(top === edge(low) || (top > edge(low) && end === seen(low)), `low ${low}: the card shows from its start, or whole: ${top} to ${end}`);
      }
    });
  });
}

test("a window that gets low while the person types keeps the field in view", async (t) => {
  await withPage(t, { items: items(20) }, async (page) => {
    dom.document.activeElement = page.field();
    await page.type("half a");
    await page.sized(true, LOW_VIEW);
    const { top, bottom } = page.layout.rect(page.field());
    assert.ok(top >= HEADER && bottom <= SEEN, `the field is at ${top} to ${bottom}`);
    dom.document.activeElement = dom.document.body;
  });
});

// The limits, the strip and the caps, as the stylesheet has them. A browser keeps
// what Tab reaches, and the line being typed, clear of the lower edge by the
// scroll padding, so that has to be as high as the strip.
const STYLES = readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css") as CssNode[];
function valueOf(selector: string, property: string, media: string | null): string | undefined {
  return STYLES.flatMap((node) => (node.type === "rule" && node.media === media && node.selectors.includes(selector) ? node.declarations : []))
    .filter((d) => d.property === property)
    .at(-1)?.value;
}
const LOW_WINDOW = "(max-height: 39.99rem) and (max-width: 56.24rem), (max-height: 34.99rem)";

// waitOn is koto's answer for a stop that waits for n things.
const waitOn = (n: number): WaitDoc => ({
  status: "ok",
  armed: true,
  reason: "koto",
  session: "a",
  wait: { recorded_at: "2026-12-01T09:55:00Z", activity_hook: "seen", items: Array.from({ length: n }, (_, i) => ({ kind: "event", event: `event-${i}`, met: false })), ended_at: null },
  needs: [],
});

// SIZES are the two windows, with the heights Chrome gives these parts there: the
// line under the header, a line of the list and a question's card, at their
// longest.
const SIZES = [
  { size: "1280x800", line: 36, each: 32, asks: 440 },
  { size: "480x800", line: 76, each: 47, asks: 482 },
] as const;

// withWait opens a conversation of twenty items in a window 800 high, for a session
// that has stopped with a wait for n things, or none.
async function withWait(t: TestContext, { line, each, asks }: (typeof SIZES)[number], n: number | undefined, start: Partial<ConversationDoc>, body: (page: Page, waitFor: (n: number | undefined) => Promise<void>) => Promise<void>): Promise<void> {
  const heights: Heights = (el) => {
    if (el.hasClass("conversation-wait-items")) {
      return each * el.childNodes.length;
    }
    if (el.hasClass("whole-text")) {
      return 1038;
    }
    return el.hasClass("conversation-top") ? line : el.hasClass("question-card") ? asks : heightOf(el);
  };
  // The wait is read on a timer of its own.
  t.mock.timers.enable({ apis: ["setInterval", "setTimeout"] });
  const page = new Page({ items: items(20), ...start }, t, 800, heights);
  page.mark = "your_turn";
  const say = (count: number | undefined) => (page.wait = count === undefined ? { status: "ok", armed: false, reason: "none", session: "a", wait: null, needs: [] } : waitOn(count));
  say(n);
  try {
    await page.open();
    await settle();
    await body(page, async (count) => {
      say(count);
      await act(async () => t.mock.timers.tick(WAIT_CYCLE_MS));
      await settle();
    });
  } finally {
    await page.close();
    t.mock.timers.reset();
  }
}

const listOf = (page: Page) => page.all().find((e) => e.hasClass("conversation-wait-items"));
const TEN = [...Array.from({ length: 8 }, (_, i) => `Waiting on: event-${i}`), "+2 more"];

for (const at of SIZES) {
  for (const [name, shown, part] of [
    ["a question", { question }, "question-card"],
    ["a permission request", { card }, "permission-card"],
  ] as const) {
    const stands = async (t: TestContext, n: number | undefined, comes: boolean): Promise<[number, number]> => {
      let top: [number, number] = [0, 0];
      await withWait(t, at, n, comes ? {} : shown, async (page) => {
        if (comes) {
          await page.poll({ items: items(20), ...shown });
        }
        const box = page.layout.rect(page.shown(part));
        top = [box.top, box.bottom];
        const list = listOf(page);
        assert.equal(list !== undefined, n !== undefined);
        if (list !== undefined) {
          const said = list.childNodes.map((c) => (c as FakeElement).textContent);
          assert.deepEqual(said.slice(0, 9), TEN);
          assert.match(said[9] ?? "", /^Recorded /);
          assert.equal(page.layout.rect(list).top, page.layout.rect(page.item("m19")).bottom, "right after the last message");
          assert.equal(page.layout.rect(list).bottom, box.top, "right over the card");
        }
        assert.ok(page.layout.rect(page.column()).bottom <= page.top(page.field()), "the message box comes next");
      });
      return top;
    };

    for (const comes of [false, true]) {
      test(`${at.size}: ${name} ${comes ? "that arrives" : "there as the session opens"} stands where it would without a list of ten things over it`, async (t) => {
        const without = await stands(t, undefined, comes);
        assert.deepEqual(await stands(t, 10, comes), without);
      });
    }

    for (const up of [0, 120]) {
      test(`${at.size}: ${name} stays where it is as the list over it comes, grows and goes${up > 0 ? ", also for a person who scrolled up" : ""}`, async (t) => {
        await withWait(t, at, undefined, shown, async (page, waitFor) => {
          if (up > 0) {
            await page.scrollTo(page.column().scrollTop - up);
          }
          const el = page.shown(part);
          const before = page.layout.rect(el);
          assert.ok(before.top < page.layout.rect(page.column()).bottom, "it's in view");
          for (const n of [2, 10, 3, undefined]) {
            await waitFor(n);
            assert.equal(listOf(page) !== undefined, n !== undefined);
            assert.ok(page.shown(part) === el);
            assert.deepEqual(page.layout.rect(el), before, `${n} things`);
          }
        });
      });
    }
  }

  test(`${at.size}: the message being read stays where it is as the list comes, grows and goes, and at the end the end stays`, async (t) => {
    await withWait(t, at, undefined, {}, async (page, waitFor) => {
      for (const n of [2, 10, undefined]) {
        await waitFor(n);
        assert.equal(page.fromEnd(), 0, `${n} things: the list shows`);
      }
      await page.scrollTo(500);
      const read = page.top(page.item("m6"));
      for (const n of [2, 10, undefined]) {
        await waitFor(n);
        assert.equal(page.top(page.item("m6")), read, `${n} things`);
      }
    });
  });

  test(`${at.size}: all of a refusal's reason shows from its start over the list, stays there as the page reads the list and messages arrive, and going gives the end back`, async (t) => {
    await withWait(t, at, 10, {}, async (page, waitFor) => {
      const laid = Object.getOwnPropertyDescriptor(FakeElement.prototype, "scrollHeight") as PropertyDescriptor;
      Object.defineProperty(FakeElement.prototype, "scrollHeight", {
        configurable: true,
        get(this: FakeElement) {
          return this.hasClass("cut-text") ? 1020 : laid.get!.call(this);
        },
      });
      const button = (label: string) => page.all().find((e) => e.localName === "button" && e.textContent === label) as FakeElement;
      page.answer = { result: "refused", reason: "unpushed-work", sentence: "The session wasn't removed.", detail: "a long reason", declined: [] };
      await page.fire(page.dots(), "click");
      for (const name of ["more-remove", "remove-danger"]) {
        await page.fire(page.shown(name), "click");
      }
      await settle();
      assert.equal(page.fromEnd(), 0);
      await page.fire(button(SHOW_ALL), "click");
      const whole = page.shown("whole-text");
      const from = () => page.top(whole) - page.layout.rect(page.column()).top;
      assert.equal(from(), 0, "its start is at the upper edge");
      assert.equal(page.layout.rect(whole).bottom, page.top(listOf(page)!), "the list comes after it");
      await page.poll({ items: items(20) });
      await page.poll({ items: items(23) });
      await waitFor(3);
      assert.ok(page.shown("whole-text") === whole);
      assert.equal(from(), 0, "it stays");
      await page.fire(button(SHOW_LESS), "click");
      assert.ok(page.shown("whole-text") === undefined);
      assert.equal(page.fromEnd(), 0, "the end shows, not what stood far above");
      await page.poll({ items: items(25) });
      assert.equal(page.fromEnd(), 0, "and is followed again");
    });
  });
}

for (const goes of ["the refused removal's", "the message box's"] as const) {
  test(`with two whole texts open in the conversation, ${goes} goes and the other stays where it's read`, async (t) => {
    await withWait(t, SIZES[0], undefined, {}, async (page) => {
      const laid = Object.getOwnPropertyDescriptor(FakeElement.prototype, "scrollHeight") as PropertyDescriptor;
      t.after(() => Object.defineProperty(FakeElement.prototype, "scrollHeight", laid));
      Object.defineProperty(FakeElement.prototype, "scrollHeight", {
        configurable: true,
        get(this: FakeElement) {
          return this.hasClass("cut-text") ? 1020 : laid.get!.call(this);
        },
      });
      const press = async (part: string, label: string) => {
        const within = page.shown(part);
        await page.fire(page.all().find((e) => e.localName === "button" && e.textContent === label && within.contains(e)) as FakeElement, "click");
      };
      const wholes = () => page.all().filter((e) => e.hasClass("whole-text"));
      page.answer = { result: "refused", reason: "unpushed-work", sentence: "The session wasn't removed.", detail: "why it stays", declined: [] };
      await page.fire(page.dots(), "click");
      for (const name of ["more-remove", "remove-danger"]) {
        await page.fire(page.shown(name), "click");
      }
      await settle();
      page.answer = { result: "refused", reason: "busy", sentence: "The session is busy.", detail: "why it wasn't sent" };
      await page.type("and the docs");
      await page.submit();
      // The one opened last is the one read, and it's the one that stays.
      const parts = ["remove-notice", "message-notes"];
      const [first, last] = goes === "the refused removal's" ? parts : parts.reverse();
      await press(first!, SHOW_ALL);
      await press(last!, SHOW_ALL);
      assert.deepEqual(wholes().map((e) => e.textContent).sort(), ["why it stays", "why it wasn't sent"]);
      const read = wholes().find((e) => e.textContent === (last === "message-notes" ? "why it wasn't sent" : "why it stays"))!;
      const { top } = page.layout.rect(page.column());
      assert.equal(page.top(read), top, "the last one opened starts at the upper edge");
      await press(first!, SHOW_LESS);
      // A browser sends a scroll as the column gets shorter; the tests' DOM doesn't.
      await page.scrollTo(page.column().scrollTop);
      assert.equal(wholes().length, 1);
      assert.ok(wholes()[0] === read, "the other stays");
      assert.equal(page.top(read), top, "where it was");
      await page.poll({ items: items(23) });
      assert.equal(page.top(read), top, "also as messages arrive");
      await press(last!, SHOW_LESS);
      assert.equal(wholes().length, 0);
      assert.equal(page.fromEnd(), 0, "the end shows again");
    });
  });
}

// withWarnings opens a session whose start niwa warned of. Every text that can be cut is
// longer than its three lines here, and all of one is taller than the column.
const WARNINGS = ["niwa: warning: a repository was skipped", "niwa: warning: another one"];
const WARNED = `niwa printed warnings as it started this session.\n${WARNINGS.join("\n")}`;
async function withWarnings(t: TestContext, low: boolean, body: (page: Page, press: (part: string, label: string) => Promise<void>) => Promise<void>): Promise<void> {
  const kept = new Map([["bunki.start.warnings", JSON.stringify([{ id: "t-a", lines: WARNINGS, leftOut: 0 }])]]);
  Reflect.set(globalThis.window, "localStorage", { getItem: (key: string) => kept.get(key) ?? null, setItem: (key: string, value: string) => void kept.set(key, value) });
  const own = FakeElement.prototype.focus;
  // The tests' DOM leaves the focus where it is.
  FakeElement.prototype.focus = function (this: FakeElement) {
    dom.document.activeElement = this;
  };
  t.after(() => {
    Reflect.deleteProperty(globalThis.window, "localStorage");
    FakeElement.prototype.focus = own;
  });
  // The layout gives what stands over the conversation no box, so three lines with a
  // height of their own are more than fits there, and the warnings are cut as they come.
  const heights: Heights = (el) => (el.hasClass("whole-text") ? 1038 : el.hasClass("cut-text") ? 60 : heightOf(el));
  await withPage(t, { items: items(20) }, async (page) => {
    // The layout takes this away again with the rest.
    const laid = Object.getOwnPropertyDescriptor(FakeElement.prototype, "scrollHeight") as PropertyDescriptor;
    Object.defineProperty(FakeElement.prototype, "scrollHeight", {
      configurable: true,
      get(this: FakeElement) {
        return this.hasClass("cut-text") ? 1020 : laid.get!.call(this);
      },
    });
    page.layout.low = low;
    await body(page, async (part, label) => {
      const within = page.shown(part);
      const button = page.all().find((e) => e.localName === "button" && e.textContent === label && within.contains(e));
      assert.ok(button, `${label} in ${part}`);
      await page.fire(button, "click");
    });
  }, VIEW, heights);
}

for (const [where, low] of [["a window of the usual height", false], ["a low window", true]] as const) {
  test(`in ${where} a start's warnings are cut to three lines above the header, and all of them show in the conversation, with the view and the focus, until they go again or are dismissed`, async (t) => {
    await withWarnings(t, low, async (page, press) => {
      const notice = () => page.shown("start-warnings");
      const said = () => elements(notice()).filter((e) => e.localName === "p").map((e) => e.textContent);
      const parts = page.region().childNodes as FakeElement[];
      const [own, header] = [parts.indexOf(notice()), parts.indexOf(page.shown("conversation-head"))];
      assert.ok(own >= 0 && own < header, "it stands in the main area itself, above the header, not in what scrolls");
      assert.equal(page.shown("cut-text").textContent, WARNED);
      const end = page.fromEnd();

      await press("start-warnings", SHOW_ALL);
      const whole = page.shown("whole-text");
      assert.equal(whole.textContent, WARNED);
      assert.equal(whole.getAttribute("aria-label"), "All the warnings from the start");
      assert.deepEqual(said(), ["niwa printed warnings as it started this session."], "the notice keeps its first sentence");
      const texts = whole.parentNode as FakeElement;
      assert.ok(texts.hasClass("conversation-texts"), "it's in the conversation");
      const flow = (texts.parentNode as FakeElement).childNodes as FakeElement[];
      const after = flow.slice(flow.indexOf(texts) + 1);
      assert.ok(after.some((e) => e.hasClass("conversation-cards")) && !after.some((e) => e.contains(page.item("m19"))), "after the last message, before what waits");
      assert.ok(dom.document.activeElement === whole, "it has the focus");
      const { top } = page.layout.rect(low ? page.shown("conversation") : page.column());
      assert.equal(page.top(whole), top, "its start is at the upper edge");
      await page.poll({ items: items(23) });
      assert.equal(page.top(whole), top, "it stays as messages arrive");

      await press("start-warnings", SHOW_LESS);
      assert.ok(page.shown("whole-text") === undefined);
      assert.deepEqual(said(), [WARNED]);
      assert.equal(page.fromEnd(), end, "the end shows again");

      await press("start-warnings", SHOW_ALL);
      await press("start-warnings", "Dismiss");
      assert.ok(notice() === undefined && page.shown("whole-text") === undefined, "dismissed, both go");
    });
  });
}

for (const goes of ["the start's warnings", "the message box's"] as const) {
  test(`with a start's warnings and the message box's text both open in the conversation, ${goes} go first and the other stays where it's read`, async (t) => {
    await withWarnings(t, false, async (page, press) => {
      page.answer = { result: "refused", reason: "busy", sentence: "The session is busy.", detail: "why it wasn't sent" };
      await page.type("and the docs");
      await page.submit();
      const wholes = () => page.all().filter((e) => e.hasClass("whole-text"));
      const parts = [["start-warnings", WARNED], ["message-notes", "why it wasn't sent"]] as const;
      const [first, last] = goes === "the start's warnings" ? parts : [parts[1], parts[0]];
      await press(first[0], SHOW_ALL);
      await press(last[0], SHOW_ALL);
      assert.deepEqual(wholes().map((e) => e.textContent).sort(), [WARNED, "why it wasn't sent"].sort());
      assert.equal(new Set(wholes().map((e) => e.getAttribute("aria-label"))).size, 2, "each has a name of its own");
      assert.equal(new Set(wholes().map((e) => e.getAttribute("id"))).size, 2);
      const read = wholes().find((e) => e.textContent === last[1])!;
      const { top } = page.layout.rect(page.column());
      assert.equal(page.top(read), top, "the last one opened starts at the upper edge");
      assert.ok(dom.document.activeElement === read, "and has the focus");
      await press(first[0], SHOW_LESS);
      // A browser sends a scroll as the column gets shorter; the tests' DOM doesn't.
      await page.scrollTo(page.column().scrollTop);
      assert.equal(wholes().length, 1);
      assert.ok(wholes()[0] === read, "the other stays");
      assert.equal(page.top(read), top, "where it was");
      await page.poll({ items: items(23) });
      assert.equal(page.top(read), top, "also as messages arrive");
      await press(last[0], SHOW_LESS);
      assert.equal(wholes().length, 0);
      assert.equal(page.fromEnd(), 0, "the end shows again");
    });
  });
}

test("the question before a removal keeps a start's warnings from use, as it does the header", async (t) => {
  await withWarnings(t, false, async (page) => {
    const kept = () => ["start-warnings", "conversation-head"].map((name) => page.shown(name).hasAttribute("inert"));
    assert.deepEqual(kept(), [false, false]);
    await page.fire(page.dots(), "click");
    await page.fire(page.shown("more-remove"), "click");
    assert.deepEqual(kept(), [true, true]);
    await page.fire(page.shown("remove-keep"), "click");
    assert.deepEqual(kept(), [false, false]);
  });
});

test("the strip on a low window is as high as what the browser keeps clear of it, and as the room after Send", () => {
  const strip = valueOf(".conversation > .to-newest::before", "height", null);
  assert.equal(strip, `${STRIP / 16}rem`);
  assert.equal(valueOf(".main:has(.conversation) > .conversation", "scroll-padding-bottom", LOW_WINDOW), strip);
  assert.equal(valueOf(".conversation-foot::after", "height", LOW_WINDOW), strip);
});

test("nothing stands under the message field, and the styles give 20 pixels under it, or 4 on a low window", async (t) => {
  await withPage(t, { items: items(1) }, async (page) => {
    // With a draft the box stays for a session that's gone too.
    await page.type("half a thought");
    for (const mark of ["working", "waiting", "your_turn", "not_running", "gone"] as const) {
      page.mark = mark;
      await page.poll({ items: items(1) });
      const beside = (page.shown("message-field").parentNode as FakeElement).childNodes as FakeElement[];
      const under = beside.slice(beside.indexOf(page.shown("message-field")) + 1);
      assert.deepEqual(under.map((e) => e.getAttribute("class")), ["only-heard"], mark);
    }
  });
  // The room for the strip comes after the 4 (the test above).
  const given = STYLES.flatMap((node) =>
    node.type === "rule" && node.selectors.some((selector) => selector.endsWith(".conversation-foot"))
      ? node.declarations.filter((d) => d.property.startsWith("padding")).map((d) => [d.property, d.value, node.media])
      : [],
  );
  assert.deepEqual(given, [
    ["padding", "6px 20px 20px", null],
    ["padding-bottom", "var(--s-1)", LOW_WINDOW],
  ]);
  assert.match(readFileSync("src/tokens.css", "utf8"), /--s-1: 4px;/);
});

test("the buttons under a waiting message stand 16 pixels apart in every window", () => {
  const given = STYLES.flatMap((node) =>
    node.type === "rule" && node.selectors.some((selector) => selector.endsWith(".held-buttons"))
      ? node.declarations.filter((d) => d.property.endsWith("gap")).map((d) => [d.property, d.value, node.media])
      : [],
  );
  // The first is the row's own, with the words beside them. The last one counts.
  assert.deepEqual(given, [
    ["gap", "var(--s-2)", null],
    ["gap", "var(--s-4)", null],
  ]);
  assert.match(readFileSync("src/tokens.css", "utf8"), /--s-4: 16px;/);
});

test("nothing under the conversation scrolls by itself, the message field gives up lines when the rest needs the room, a notice over the conversation takes at most 40 percent, and on a low window only the conversation scrolls", () => {
  for (const part of [".main:has(.conversation) > .notice", ".main:has(.conversation) > .remove-notice"]) {
    assert.equal(valueOf(part, "max-height", null), "40%", part);
    assert.equal(valueOf(part, "overflow-y", null), "auto", part);
  }
  for (const part of [".conversation-foot", ".message-box", ".message-box > .message-notes"]) {
    for (const property of ["max-height", "overflow", "overflow-y"]) {
      assert.equal(valueOf(part, property, null), undefined, `${part} ${property}`);
    }
  }
  // What keeps Send in the window: the conversation keeps 4rem and no more, the part and
  // the box in it get lower, the notices don't, and the field does, down to one line. Over
  // it the setup band gives way (below). In the app's smallest window, 720x680, that's
  // enough for setup items with two long notices at once, and not for three. This reads
  // the styles; where Send stands was measured in Chrome and in the app.
  for (const [part, property, value] of [
    [".conversation-top", "flex", "none"],
    [".conversation-view", "min-height", "4rem"],
    [".conversation-foot", "flex", "0 1 auto"],
    [".conversation-foot", "min-height", "0"],
    [".message-box", "min-height", "0"],
    [".message-box > *", "flex", "none"],
    [".message-box > .message-field", "flex", "0 1 auto"],
    [".message-box > .message-field", "min-height", "46px"],
  ] as const) {
    assert.equal(valueOf(part, property, null), value, `${part} ${property}`);
  }
  assert.equal(valueOf(".conversation-column", "max-height", LOW_WINDOW), "none");
  assert.equal(valueOf(".conversation-column", "overflow-y", LOW_WINDOW), "visible");
  assert.equal(valueOf(".conversation-foot", "flex", LOW_WINDOW), "none", "it keeps its height, as the conversation scrolls to its end");
  assert.equal(valueOf(".main:has(.conversation) > .conversation", "overflow-y", LOW_WINDOW), "auto");
  assert.equal(valueOf(".main:has(.conversation)", "overflow-y", null), "hidden");
  // The setup band over a conversation keeps its whole height while there's room: its row
  // has no other limit than what the main area needs, and its least height. The list and
  // the pane beside them would raise the main area's row, and its most leaves the band's
  // least.
  const both = ".layout:has(> .setup-band):has(.conversation)";
  const main = ".layout:has(> .setup-band) > .main:has(.conversation)";
  for (const [part, property, value] of [
    [both, "grid-template-rows", "44px minmax(3.5rem, auto) minmax(min-content, 1fr)"],
    [".layout:has(.conversation) > .setup-band", "overflow-y", "auto"],
    [`${both} > .tasks`, "contain", "size"],
    [`${both} > .pane`, "contain", "size"],
    [main, "max-height", "calc(100vh - 44px - 3.5rem - var(--s-2))"],
    [`${main} > .conversation`, "flex-basis", "auto"],
    [".setup-band", "max-height", undefined],
    [".setup-band", "overflow-y", undefined],
  ] as const) {
    assert.equal(valueOf(part, property, null), value, `${part} ${property}`);
  }
});

for (const low of [false, true]) {
  test(`all of a notice's text shows in the conversation, with the view and the focus, and goes again${low ? ", also on a low window" : ""}`, async (t) => {
    const heights: Heights = (el) => (el.hasClass("whole-text") ? 1038 : heightOf(el));
    await withPage(t, { items: items(20) }, async (page) => {
      page.layout.low = low;
      const laid = Object.getOwnPropertyDescriptor(FakeElement.prototype, "scrollHeight") as PropertyDescriptor;
      Object.defineProperty(FakeElement.prototype, "scrollHeight", {
        configurable: true,
        get(this: FakeElement) {
          return this.hasClass("cut-text") ? 1020 : laid.get!.call(this);
        },
      });
      const focused: FakeElement[] = [];
      const own = FakeElement.prototype.focus;
      t.after(() => (FakeElement.prototype.focus = own));
      FakeElement.prototype.focus = function (this: FakeElement) {
        focused.push(this);
      };
      const button = (label: string) => page.all().find((e) => e.localName === "button" && e.textContent === label) as FakeElement;
      page.answer = { result: "refused", reason: "busy", sentence: "The session is busy.", detail: "a long reason" };
      await page.type("and the docs");
      await page.submit();
      await page.fire(button(SHOW_ALL), "click");
      const whole = page.shown("whole-text");
      assert.equal(whole.textContent, "a long reason");
      assert.ok((whole.parentNode as FakeElement).hasClass("conversation-texts"), "it stands in the conversation");
      assert.ok(focused.at(-1) === whole, "it gets the focus");
      const { top } = page.layout.rect(low ? page.shown("conversation") : page.column());
      assert.equal(page.top(whole), top, "its start is at the upper edge");
      await page.poll({ items: items(23) });
      assert.equal(page.top(whole), top, "it stays as messages arrive");
      await page.fire(button(SHOW_LESS), "click");
      assert.ok(page.shown("whole-text") === undefined);
      assert.equal(page.fromEnd(), 0, "the end shows again");
    }, VIEW, heights);
  });
}

// AFTER is the room under a whole text with no card, as the conversation has at its end.
const AFTER = 24;

for (const [what, size, low, asked, end] of [
  ["a whole text that fits shows with the end of the conversation, and no button lies over it", 400, false, false, true],
  ["a whole text that fits shows with the end of the conversation on a low window too, not with the end of the message box", 400, true, false, true],
  ["a whole text taller than the column shows from its start, with the button to the newest messages", 1038, false, false, false],
  ["a whole text whose start a question under it would push out of view at the end stays in view", 400, false, true, false],
] as const) {
  test(`${what}, once all of it is asked for`, async (t) => {
    const heights: Heights = (el) =>
      el.hasClass("whole-text") ? size : el.hasClass("conversation-cards") && el.childNodes.length === 0 ? AFTER : heightOf(el);
    await withPage(t, { items: items(20), ...(asked ? { question } : {}) }, async (page) => {
      page.layout.low = low;
      const laid = Object.getOwnPropertyDescriptor(FakeElement.prototype, "scrollHeight") as PropertyDescriptor;
      Object.defineProperty(FakeElement.prototype, "scrollHeight", {
        configurable: true,
        get(this: FakeElement) {
          return this.hasClass("cut-text") ? 1020 : laid.get!.call(this);
        },
      });
      page.answer = { result: "refused", reason: "busy", sentence: "The session is busy.", detail: "a long reason" };
      await page.type("and the docs");
      await page.submit();
      await page.fire(page.all().find((e) => e.localName === "button" && e.textContent === SHOW_ALL)!, "click");
      const whole = page.layout.rect(page.shown("whole-text"));
      const { top } = page.layout.rect(low ? page.whole() : page.column());
      const edge = low ? page.layout.view - STRIP : page.layout.rect(page.column()).bottom;
      if (end) {
        assert.ok(whole.top >= top, "its start is in view");
        assert.equal(whole.bottom, edge - AFTER, "the conversation's end is at the lower edge");
        assert.ok(page.newest() === undefined, "no button lies over it");
      } else if (asked) {
        assert.ok(whole.top >= top && whole.bottom <= edge, "all of it is in view");
        assert.ok(whole.top - page.fromEnd() < top, "at the end its start would be out of view");
        assert.equal(page.newest()?.textContent, "Waiting on you");
      } else {
        assert.equal(whole.top, top, "its start is at the upper edge");
        assert.equal(page.newest()?.textContent, "Newest messages");
      }
    }, VIEW, heights);
  });
}

// showAll sends a message that's refused, presses Show all and hands body the whole text's
// place. high gives that text's height, asked once the refusal is on the page.
async function showAll(t: TestContext, high: (page: Page) => number, start: Partial<ConversationDoc>, low: boolean, body: (page: Page, whole: Rect) => Promise<void>): Promise<void> {
  let size = 0;
  const heights: Heights = (el) => (el.hasClass("whole-text") ? size : el.hasClass("conversation-cards") && el.childNodes.length === 0 ? AFTER : heightOf(el));
  await withPage(t, { items: items(20), ...start }, async (page) => {
    page.layout.low = low;
    // The layout takes this away again with the rest.
    const laid = Object.getOwnPropertyDescriptor(FakeElement.prototype, "scrollHeight") as PropertyDescriptor;
    Object.defineProperty(FakeElement.prototype, "scrollHeight", {
      configurable: true,
      get(this: FakeElement) {
        return this.hasClass("cut-text") ? 1020 : laid.get!.call(this);
      },
    });
    page.answer = { result: "refused", reason: "busy", sentence: "The session is busy.", detail: "a long reason" };
    await page.type("and the docs");
    await page.submit();
    size = high(page);
    await page.fire(page.all().find((e) => e.localName === "button" && e.textContent === SHOW_ALL)!, "click");
    await body(page, page.layout.rect(page.shown("whole-text")));
  }, VIEW, heights);
}

test("a whole text exactly as high as the room there is shows from its start with the end of the conversation under it", async (t) => {
  const room = (page: Page) => page.layout.rect(page.column());
  await showAll(t, (page) => room(page).bottom - room(page).top - AFTER, {}, false, async (page, whole) => {
    assert.equal(whole.top, room(page).top, "its start is at the upper edge");
    assert.equal(whole.bottom, room(page).bottom - AFTER, "the conversation's end is at the lower edge");
    assert.ok(page.newest() === undefined, "no button lies over it");
  });
});

test("on a low window a whole text with a question under it ends above the strip that holds the button to the newest end", async (t) => {
  await showAll(t, () => 700, { question }, true, async (page, whole) => {
    const strip = page.layout.view - STRIP;
    assert.equal(whole.bottom, strip, "its last line is right above the strip");
    assert.ok(whole.top >= page.layout.rect(page.whole()).top, "its start is in view");
    const rest = page.layout.rect(page.column()).bottom - strip;
    assert.ok(whole.top - rest < page.layout.rect(page.whole()).top, "at the end of the conversation its start would be out of view");
    assert.equal(page.newest()?.textContent, "Waiting on you");
  });
});

// A browser keeps scrollTop inside what the column holds as soon as something is
// measured, and tells of it with a scroll. So a text measured without the row for
// Show all, which then comes, would leave the view above the end.
for (const [what, part] of [["the message box's notice", "message-notes"], ["the refused removal's reason", "remove-notice"]] as const) {
  test(`the view stays at the end as another text takes the place of ${what}, with Show all under both`, async (t) => {
    const CUT: Record<string, number> = { "cut-text": 60, "cut-more": 28 };
    const heights: Heights = (el) => {
      const own = Object.keys(CUT).find((name) => el.hasClass(name));
      if (own !== undefined) {
        return CUT[own];
      }
      return el.hasClass("notice") || el.hasClass("message-notes") || el.hasClass("conversation-top") ? undefined : heightOf(el);
    };
    await withPage(t, { items: items(20) }, async (page) => {
      page.mark = "your_turn";
      await page.poll({ items: items(20) });
      const laid = Object.getOwnPropertyDescriptor(FakeElement.prototype, "scrollHeight") as PropertyDescriptor;
      t.after(() => Object.defineProperty(FakeElement.prototype, "scrollHeight", laid));
      Object.defineProperty(FakeElement.prototype, "scrollHeight", {
        configurable: true,
        get(this: FakeElement) {
          if (!this.hasClass("cut-text")) {
            return laid.get!.call(this);
          }
          // The read puts scrollTop back inside.
          return page.column().scrollTop >= 0 ? 1020 : 0;
        },
      });
      const refuse = async (detail: string, warns: boolean) => {
        // The notice before goes as this runs, and comes back with the answer.
        let refuse = (_: unknown) => {};
        page.answer = new Promise((done) => (refuse = done));
        if (part === "message-notes") {
          if (page.typed() !== "and the docs") {
            await page.type("and the docs");
          }
          await page.submit();
        } else {
          await page.fire(page.dots(), "click");
          for (const name of ["more-remove", "remove-danger"]) {
            await page.fire(page.shown(name), "click");
          }
          await settle();
        }
        await page.fire(page.column(), "scroll");
        await act(async () => refuse({ result: "refused", reason: "busy", sentence: `Refused for ${detail}.`, detail, declined: [], may_have_arrived: warns }));
        await settle();
        await page.fire(page.column(), "scroll");
      };
      for (const detail of ["a long reason", "another long reason", "a third"]) {
        // In the box a warning that a message may have arrived stays as the next send
        // runs, so one text takes the other's place in one step.
        await refuse(detail, part === "message-notes" && detail === "a long reason");
        assert.ok(page.shown(part).textContent.includes(detail) && page.shown(part).textContent.includes(SHOW_ALL), page.shown(part).textContent);
        assert.equal(page.fromEnd(), 0, detail);
        assert.ok(page.newest() === undefined, `${detail}: ${page.newest()?.textContent}`);
      }
    }, VIEW, heights);
  });
}

test("several notices share one text of three lines, the warning that a message may have arrived first", async (t) => {
  await withPage(t, { items: items(1) }, async (page) => {
    const notes = () => page.shown("message-notes").childNodes as FakeElement[];
    page.answer = { result: "refused", reason: "x", sentence: "It may have arrived.", detail: "exit status 1", may_have_arrived: true };
    await page.type("and the docs");
    await page.submit();
    assert.deepEqual(notes().map((e) => e.childNodes.map((c) => c.textContent)), [["It may have arrived.", "exit status 1"]]);
    page.answer = { result: "refused", reason: "x", sentence: "The session is busy.", detail: "" };
    await page.submit();
    assert.equal(notes().length, 1);
    assert.equal(notes()[0]!.getAttribute("role"), "alert");
    const cut = page.shown("cut-text");
    assert.equal(cut.textContent, `${MAY_HAVE_ARRIVED}\nThe session is busy.\n\nIt may have arrived.\nexit status 1`);
  });
});
