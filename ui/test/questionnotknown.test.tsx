// A reply to a question that bunki-core has but can't tell the end of yet (a
// 202). The card says so and takes no other reply, and once the conversation has
// the question's line, the card says how it ended. The whole page over a fake
// core, with node:test's mocked setInterval standing in for the page's timers.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { answerQuestion, type Fetch, type QuestionReply } from "../src/api";
import { App, POLL_MS } from "../src/App";
import { DISMISSED, NOT_DELIVERED, NOT_KNOWN, SENT, TAKEN_BACK, TRY_AGAIN, UNSURE } from "../src/QuestionCard";
import type { Item, PermissionOutcome, Question, TaskEntry } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// React handles typing through input events only when the document has oninput.
Reflect.set(dom.document, "oninput", null);
const { createRoot } = await import("react-dom/client");

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 30; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

function asks(id: string, text: string): Question {
  return {
    id,
    raised_at: "2026-12-01T10:00:00Z",
    questions: [{ header: "Database", text, multiple: false, options: [{ label: "Postgres", description: "" }, { label: "SQLite", description: "" }] }],
  };
}

function line(outcome: PermissionOutcome, reason?: string): Item {
  const item: Item = { id: "request-q1", kind: "permission", tool: "AskUserQuestion", text: "Which database?", outcome, time: "2026-12-01T10:01:00Z" };
  return reason === undefined ? item : { ...item, reason };
}

class Page {
  readonly posts: string[] = [];
  question: Question | undefined = asks("q1", "Which database?");
  items: Item[] = [];
  // down makes the next reply fail with no answer from bunki-core.
  down = false;
  readonly container = dom.document.createElement("div");
  private readonly root;

  constructor(private readonly t: TestContext) {
    dom.document.body.appendChild(this.container);
    this.root = createRoot(this.container as unknown as Element);
  }

  readonly fetch: Fetch = async (input, init) => {
    if (input === "/api/tasks") {
      const entry: TaskEntry = { id: "t-a", name: "alpha", created: "2026-11-30T10:00:00Z", agent: "claude", workspace_root: "/ws", mark: "waiting", wait: { kind: "question", card: false } };
      return reply(200, { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: [entry] });
    }
    if (input.startsWith("/api/tasks/t-a/requests/")) {
      this.posts.push(`${input} ${String(init?.body)}`);
      if (this.down) {
        this.down = false;
        throw new TypeError("no answer");
      }
      // bunki-core has taken the reply, so it shows the question no more.
      this.question = undefined;
      return reply(202, { reason: "not_known" });
    }
    if (input.startsWith("/api/tasks/t-a/conversation")) {
      const doc = { schema: "bunki.conversation/v1", task: { id: "t-a", name: "alpha" }, status: "ok", items: this.items, start: "0", end: "1" };
      return reply(200, this.question === undefined ? doc : { ...doc, question: this.question });
    }
    return new Response("not found", { status: 404 });
  };

  async open(): Promise<void> {
    await act(async () => this.root.render(<App fetchFn={withNeeds(this.fetch)} />));
    await settle();
    await this.press(this.find("button", (e) => e.textContent.includes("alpha")));
  }

  find(name: string, fits: (e: FakeElement) => boolean): FakeElement {
    const el = elements(this.container).find((e) => e.localName === name && fits(e));
    assert.ok(el, `no such ${name} in ${this.container.textContent}`);
    return el;
  }

  async press(el: FakeElement): Promise<void> {
    await act(async () => {
      el.dispatchEvent(new FakeEvent("click"));
    });
    await settle();
  }

  async type(text: string): Promise<void> {
    const card = this.find("section", (e) => e.hasClass("question-card"));
    const area = elements(card).find((e) => e.localName === "textarea");
    assert.ok(area, "the card's text box");
    await act(async () => {
      Reflect.set(area, "value", text);
      area.dispatchEvent(new FakeEvent("input"));
    });
  }

  async poll(): Promise<void> {
    await act(async () => this.t.mock.timers.tick(POLL_MS));
    await settle();
  }

  cards(): string[] {
    return elements(this.container).filter((e) => e.hasClass("question-card")).map((e) => e.textContent);
  }

  controls(): string[] {
    return elements(this.container)
      .filter((e) => e.hasClass("question-card"))
      .flatMap((card) => elements(card))
      .filter((e) => ["button", "input", "textarea"].includes(e.localName))
      .map((e) => e.textContent);
  }

  async close(): Promise<void> {
    await act(async () => this.root.unmount());
    this.container.remove();
  }
}

async function withPage(t: TestContext, body: (page: Page) => Promise<void>): Promise<void> {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const page = new Page(t);
  try {
    await page.open();
    await body(page);
  } finally {
    await page.close();
    t.mock.timers.reset();
  }
}

const REPLIES = [
  { control: "Send answer", body: '{"answer":"choose","picks":[{"question":0,"options":[],"text":"MariaDB"}]}', went: "answered", words: SENT },
  { control: "Dismiss", body: '{"answer":"deny"}', went: "dismissed", words: DISMISSED },
] as const;

test("answerQuestion reads a 202 as not known, and one with no such reason as failed", async () => {
  const answers: QuestionReply[] = [{ picks: [{ question: 0, options: [1], text: "" }] }, "dismiss"];
  for (const answer of answers) {
    assert.deepEqual(await answerQuestion(async () => reply(202, { reason: "not_known" }), "d1", "q1", answer), { ok: false, reason: "not_known" });
    assert.deepEqual(await answerQuestion(async () => reply(202, { applied: true }), "d1", "q1", answer), { ok: false, reason: "failed" });
  }
});

const DROPPED = [
  { why: "the process had exited", item: line("refused", "exited"), words: NOT_DELIVERED, not: TAKEN_BACK },
  { why: "the session took its question back", item: line("withdrawn"), words: TAKEN_BACK, not: NOT_DELIVERED },
] as const;

for (const { control, body, went, words } of REPLIES) {
  test(`${control}: a reply bunki can't tell the end of counts, and its line then replaces the sentence`, async (t) => {
    await withPage(t, async (page) => {
      await page.type("MariaDB");
      await page.press(page.find("button", (e) => e.textContent === control));
      assert.deepEqual(page.posts, [`/api/tasks/t-a/requests/q1 ${body}`]);
      assert.deepEqual(page.cards(), [NOT_KNOWN], "the conversation was read again, and nothing typed is called unsent");
      assert.deepEqual(page.controls(), [], "nothing offers a second reply");
      assert.ok(!page.container.textContent.includes(TRY_AGAIN) && !page.container.textContent.includes(UNSURE), page.container.textContent);
      const said = page.find("p", (e) => e.getAttribute("role") === "status" && e.textContent === NOT_KNOWN);

      await page.poll();
      assert.deepEqual(page.cards(), [NOT_KNOWN], "a read with no line of it changes nothing");

      page.items = [{ ...line("refused", "no_answer"), id: "request-q0" }];
      await page.poll();
      assert.deepEqual(page.cards(), [NOT_KNOWN], "nor does another question's line");

      page.items = [line(went)];
      await page.poll();
      assert.deepEqual(page.cards(), [words]);
      assert.equal(said.textContent, words, "the same element says it, so it's read out and keeps the focus");
      assert.equal(page.posts.length, 1);
    });
  });

  for (const dropped of DROPPED) {
    test(`${control}: a reply dropped because ${dropped.why} says so and gives back what was typed`, async (t) => {
      await withPage(t, async (page) => {
        await page.type("MariaDB");
        await page.press(page.find("button", (e) => e.textContent === control));
        page.items = [dropped.item];
        await page.poll();
        const [card] = page.cards();
        assert.ok(card?.includes(dropped.words) && card.includes("What you typed, not sent:") && card.includes("MariaDB"), card);
        assert.ok(!card.includes(NOT_KNOWN) && !card.includes(dropped.not), card);
        assert.deepEqual(page.controls(), ["Close"]);

        page.items = [];
        await page.poll();
        assert.ok(page.cards()[0]?.includes(dropped.words), "it stays when the line has scrolled out of the conversation");
      });
    });
  }
}

test("a dropped reply after a try nobody could tell the end of leaves no doubt about what was typed", async (t) => {
  await withPage(t, async (page) => {
    await page.type("MariaDB");
    page.down = true;
    await page.press(page.find("button", (e) => e.textContent === "Send answer"));
    assert.ok(page.cards()[0]?.includes(UNSURE), page.cards()[0]);
    await page.press(page.find("button", (e) => e.textContent === "Send answer"));
    assert.deepEqual(page.cards(), [NOT_KNOWN]);
    page.items = [line("refused", "exited")];
    await page.poll();
    const [card] = page.cards();
    assert.ok(card?.includes("What you typed, not sent:") && !card.includes("maybe not sent"), card);
    assert.equal(page.posts.length, 2);
  });
});

test("a new question takes the place of a reply nobody can tell the end of", async (t) => {
  await withPage(t, async (page) => {
    await page.type("MariaDB");
    await page.press(page.find("button", (e) => e.textContent === "Send answer"));
    page.question = asks("q2", "Which region?");
    await page.poll();
    assert.equal(page.cards().length, 1);
    assert.ok(page.cards()[0]?.includes("Which region?") && !page.cards()[0]?.includes(NOT_KNOWN), page.cards()[0]);

    page.items = [line("refused", "exited")];
    await page.poll();
    const cards = page.cards();
    assert.equal(cards.length, 2, "the dropped reply's card comes back beside the new question");
    assert.ok(cards.some((c) => c.includes(NOT_DELIVERED) && c.includes("MariaDB")), cards.join(" | "));
    assert.ok(cards.some((c) => c.includes("Which region?")), cards.join(" | "));
  });
});
