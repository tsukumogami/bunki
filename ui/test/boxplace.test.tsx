// The message box's place and text while cards come and go under it, at the
// top of the region, over a fake layout (flow) that stacks the conversation's
// parts. order.test.tsx covers the order, refresh.test.tsx the reading
// position in older items.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { App, POLL_MS, SESSION_GONE } from "../src/App";
import { CANT_ANSWER } from "../src/HandOffNotice";
import { ANSWER_BELOW } from "../src/MessageBox";
import { NOT_OPEN, STOOD_TOO_LONG } from "../src/QuestionCard";
import type { Conversation as ConversationDoc, Held, Item, Mark, Question, TaskEntry, TaskList } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// React handles typing through input events only when the document has oninput.
Reflect.set(dom.document, "oninput", null);
const { createRoot } = await import("react-dom/client");
Reflect.set(globalThis, "requestAnimationFrame", () => 1);
Reflect.set(globalThis, "cancelAnimationFrame", () => undefined);

// VIEW is the region's height. HEIGHTS is each part's, by class.
const VIEW = 900;
const HEIGHTS: [string, number][] = [
  ["conversation-head", 100],
  ["held", 40],
  ["question-done", 50],
  ["question-card", 500],
  ["permission-card", 300],
  ["hand-off", 80],
  ["message-text", 60],
  ["message-send", 30],
  ["answer-below", 20],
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

// flow is where each element under region starts, from the content's top, and
// how tall the content is.
function flow(region: FakeElement): { tops: Map<FakeElement, number>; height: number } {
  const tops = new Map<FakeElement, number>();
  let y = 0;
  const walk = (el: FakeElement) => {
    tops.set(el, y);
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
  t.after(() => {
    delete proto.getBoundingClientRect;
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
  held: Held | undefined;
  // listed says the session is still in the list.
  listed = true;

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
      if (this.held !== undefined) {
        entry.held = this.held;
      }
      const list: TaskList = { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: this.listed ? [entry] : [] };
      return json(list);
    }
    if (this.listed && input.startsWith("/api/tasks/t-a/conversation")) {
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

  line(): string | undefined {
    return elements(this.region()).find((e) => e.hasClass("answer-below"))?.textContent;
  }

  withdraw(): FakeElement {
    return elements(this.region()).find((e) => e.localName === "button" && e.textContent === "Withdraw")!;
  }

  top(el: FakeElement): number {
    return (flow(this.region()).tops.get(el) ?? Number.NaN) - this.region().scrollTop;
  }

  async fire(el: FakeElement, type: string): Promise<void> {
    await act(async () => {
      el.dispatchEvent(new FakeEvent(type));
    });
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
    test(`${length}: a ${name} that comes, grows and goes leaves the message box, its text, Withdraw and Send where they were`, async (t) => {
      await withPage(t, { items: items(n) }, async (page) => {
        page.held = { state: "waiting", text: "then the docs", declined: [], created: "2026-12-01T10:00:00Z" };
        await page.poll({ items: items(n) });
        await page.type("half a thought");
        const field = page.field();
        const places = () => [page.top(page.withdraw()), page.top(page.field()), page.top(page.send())];
        const before = places();
        const holds = (when: string) => {
          assert.deepEqual(places(), before, when);
          assert.equal(page.field(), field, `${when}: the same box, so it keeps the focus`);
          assert.equal(page.typed(), "half a thought", when);
        };
        await page.poll({ items: items(n), ...shown });
        assert.ok(page.all().some((e) => e.hasClass(name === "question" ? "question-card" : "permission-card")), "the card came");
        holds("it comes");
        await page.poll({ items: items(n), question, card: { ...card, text: LAST } });
        holds("another comes beside it, or it grows");
        await page.poll({ items: items(n) });
        holds("they go");
      });
    });
  }
}

test("a question that comes and goes beside a permission card leaves that card where it was", async (t) => {
  await withPage(t, { card }, async (page) => {
    const at = () => page.top(page.all().find((e) => e.hasClass("permission-card"))!);
    const [before, line] = [at(), page.line()];
    await page.poll({ question, card });
    assert.ok(page.all().some((e) => e.hasClass("question-card")));
    assert.equal(at(), before);
    assert.equal(page.line(), line, "the line above it stays as long as it was");
    await page.poll({ card });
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
      assert.ok(!page.text().includes(ANSWER_BELOW), page.text());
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
      assert.ok(!page.text().includes(ANSWER_BELOW), page.text());
      assert.equal(page.typed(), "half a thought");
    });
  });
}
