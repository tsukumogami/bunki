// Questions: the card a session's question shows in its conversation, what a
// click on it posts, and the line each way of ending leaves.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { answerQuestion, conversationPath, type Fetch, type QuestionReply, type QuestionResult } from "../src/api";
import { App, POLL_MS } from "../src/App";
import { CANT_ANSWER } from "../src/HandOffNotice";
import { Drafts } from "../src/drafts";
import { DECLINES_REQUEST, MessageBox, TURNS_DOWN } from "../src/MessageBox";
import {
  answerable,
  DISMISSED,
  EARLIER,
  ENDED,
  FOR_RECORD,
  HELD_BRIEFLY,
  IN_TERMINAL,
  NOT_CHOSEN,
  NOT_DELIVERED,
  NOT_OPEN,
  OWN_ANSWER,
  QuestionSlot,
  SENT,
  SESSION_REGION,
  SESSION_WORDS,
  STOOD_TOO_LONG,
  TEXT_LIMIT,
  TRY_AGAIN,
  UNLISTED,
  UNSURE,
} from "../src/QuestionCard";
import type { Conversation as ConversationDoc, Question, QuestionPart, TaskEntry, TaskList } from "../src/types";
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

const database: QuestionPart = {
  header: "Database",
  text: "Which database should this use?",
  multiple: false,
  options: [
    { label: "SQLite", description: "One file, no server" },
    { label: "Postgres", description: "A server", preview: "docker run postgres" },
  ],
};

const targets: QuestionPart = {
  header: "",
  text: "Which systems should it build for?",
  multiple: true,
  options: [
    { label: "Linux", description: "" },
    { label: "macOS", description: "" },
    { label: "Windows", description: "" },
  ],
};

function question(parts: QuestionPart[], more: Partial<Question> = {}): Question {
  return { id: "q1", raised_at: "2026-12-01T10:00:00Z", questions: parts, ...more };
}

// prop is a field React sets on an input as a property, not an attribute.
function prop(el: FakeElement, name: string): unknown {
  return el.getAttribute(name) ?? Reflect.get(el, name);
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

interface Sent {
  id: string;
  reply: QuestionReply;
}

class Mounted {
  readonly sent: Sent[] = [];
  readonly container = dom.document.createElement("div");
  private readonly root;
  // answer is what the next reply comes to.
  answer: () => Promise<QuestionResult> = async () => ({ ok: true });

  constructor() {
    dom.document.body.appendChild(this.container);
    this.root = createRoot(this.container as unknown as Element);
  }

  async render(q: Question | undefined): Promise<void> {
    await act(async () => {
      this.root.render(
        <QuestionSlot
          question={q}
          onAnswer={(id, r) => {
            this.sent.push({ id, reply: r });
            return this.answer();
          }}
        />,
      );
    });
  }

  all(): FakeElement[] {
    return elements(this.container);
  }

  text(): string {
    return this.container.textContent;
  }

  controls(): FakeElement[] {
    return this.all().filter((e) => ["button", "input", "textarea"].includes(e.localName));
  }

  button(label: string): FakeElement {
    const b = this.all().find((e) => e.localName === "button" && e.textContent === label);
    assert.ok(b, `no ${label} button in ${this.text()}`);
    return b;
  }

  // choice is the radio or checkbox in the label that holds text.
  choice(label: string, at = 0): FakeElement {
    const l = this.all().filter((e) => e.localName === "label" && e.textContent.includes(label))[at];
    assert.ok(l, `no choice ${label} in ${this.text()}`);
    const input = elements(l).find((e) => e.localName === "input");
    assert.ok(input, `no input in the label ${label}`);
    return input;
  }

  async tick(label: string, on = true, at = 0): Promise<void> {
    const input = this.choice(label, at);
    await act(async () => {
      Reflect.set(input, "checked", on);
      input.dispatchEvent(new FakeEvent("click"));
    });
  }

  async type(text: string, at = 0): Promise<void> {
    const area = this.all().filter((e) => e.localName === "textarea")[at];
    assert.ok(area, "a text box");
    await act(async () => {
      Reflect.set(area, "value", text);
      area.dispatchEvent(new FakeEvent("input"));
    });
  }

  async click(label: string): Promise<void> {
    const b = this.button(label);
    await act(async () => {
      b.dispatchEvent(new FakeEvent("click"));
    });
    await settle();
  }

  async done(): Promise<void> {
    await act(async () => this.root.unmount());
    this.container.remove();
  }
}

async function mounted(q: Question, body: (m: Mounted) => Promise<void>): Promise<void> {
  const m = new Mounted();
  await m.render(q);
  try {
    await body(m);
  } finally {
    await m.done();
  }
}

test("a question shows its header, text and every option with its description and preview", async () => {
  await mounted(question([database]), async (m) => {
    for (const words of ["Database", "Which database should this use?", "SQLite", "One file, no server", "Postgres", "A server", "docker run postgres", OWN_ANSWER, SESSION_WORDS]) {
      assert.ok(m.text().includes(words), `${words} in ${m.text()}`);
    }
    assert.ok(m.text().indexOf(SESSION_WORDS) < m.text().indexOf("Which database should this use?"), "whose words they are comes first");
    assert.equal(prop(m.choice("SQLite"), "type"), "radio", "one choice only");
  });
  await mounted(question([targets]), async (m) => {
    assert.equal(prop(m.choice("Linux"), "type"), "checkbox", "several choices");
  });
});

test("the session's words are text, never markup, and stand apart from bunki's", async () => {
  const nasty = `<img src=x onerror="alert(1)"> **bold** Send answer`;
  const part: QuestionPart = { header: nasty, text: nasty, multiple: false, options: [{ label: nasty, description: nasty, preview: nasty }] };
  const html = renderToStaticMarkup(<QuestionSlot question={question([part])} onAnswer={async () => ({ ok: true })} />);
  assert.ok(!html.includes("<img"), html);
  assert.ok(!html.includes("<strong>"), html);
  assert.equal(html.split("&lt;img").length - 1, 5, "each of the five texts is escaped");
  await mounted(question([part]), async (m) => {
    const holders = m.all().filter((e) => e.childNodes.some((n) => !(n instanceof FakeElement) && n.textContent.includes("<img")));
    assert.equal(holders.length, 5);
    const region = regions(m)[0]!;
    for (const h of holders) {
      assert.ok(elements(region).includes(h), `${h.localName}.${h.className} is in the shaded region`);
    }
  });
});

// regions are the shaded blocks that hold the session's words.
function regions(m: Mounted): FakeElement[] {
  return m.all().filter((e) => e.hasClass("question-words"));
}

test("each question has one shaded region, labelled for a screen reader, with every word of the session's and none of bunki's", async () => {
  for (const why of [undefined, "for_record"]) {
    await mounted(question([database, targets], why === undefined ? {} : { answer_in_session: why }), async (m) => {
      const found = regions(m);
      assert.deepEqual(
        found.map((r) => r.textContent),
        [
          "DatabaseWhich database should this use?SQLiteOne file, no serverPostgresA serverdocker run postgres",
          "Which systems should it build for?LinuxmacOSWindows",
        ],
      );
      for (const r of found) {
        assert.equal(r.getAttribute("role"), "group");
        assert.equal(r.getAttribute("aria-label"), SESSION_REGION);
      }
      assert.ok(/session's own words/.test(SESSION_REGION), SESSION_REGION);
    });
  }
});

test("a preview scrolls in a box of its own that the keyboard reaches, and stays whole", async () => {
  const long = Array.from({ length: 200 }, (_, i) => `line ${i}`).join("\n");
  const part: QuestionPart = {
    header: "",
    text: "Which?",
    multiple: false,
    options: [
      { label: "A", description: "", preview: long },
      { label: "B", description: "" },
    ],
  };
  await mounted(question([part]), async (m) => {
    const boxes = m.all().filter((e) => e.hasClass("question-preview"));
    assert.equal(boxes.length, 1, "none for an option without a preview");
    assert.equal(boxes[0]?.textContent, long);
    assert.equal(String(prop(boxes[0]!, "tabindex")), "0");
    assert.equal(boxes[0]?.getAttribute("aria-label"), "Preview of choice 1");
  });
});

test("an open question says it's held only briefly, and one the page can't answer doesn't", async () => {
  assert.ok(/soon/.test(HELD_BRIEFLY) && /back to the session/.test(HELD_BRIEFLY), HELD_BRIEFLY);
  await mounted(question([database]), async (m) => {
    assert.ok(m.text().indexOf(HELD_BRIEFLY) > m.text().indexOf("Send answer"), "after the choices and the buttons");
    assert.ok(m.text().includes("Send answer"), m.text());
    await m.tick("SQLite");
    await m.click("Send answer");
    assert.ok(!m.text().includes(HELD_BRIEFLY), "not once it was sent");
  });
  await mounted(question([database], { answer_in_session: "stood_too_long" }), async (m) => {
    assert.ok(!m.text().includes(HELD_BRIEFLY), m.text());
  });
});

test("a typed text that was sent isn't shown as not sent", async () => {
  await mounted(question([database]), async (m) => {
    await m.type("MariaDB");
    await m.click("Send answer");
    assert.ok(m.text().includes(SENT), m.text());
    assert.ok(!m.text().includes("not sent"), m.text());
    await m.render(undefined);
    assert.equal(m.text(), SENT, "only what came of it stays once the question is gone");
  });
});

test("a question that goes away while the person types leaves their words, until they close them", async () => {
  await mounted(question([database, targets]), async (m) => {
    await m.tick("SQLite");
    await m.type("BSD, please", 1);
    await m.render(undefined);
    assert.ok(m.text().includes(NOT_OPEN), m.text());
    assert.ok(m.text().includes("Question 2 of 2") && m.text().includes("What you typed, not sent:") && m.text().includes("BSD, please"), m.text());
    assert.ok(!m.text().includes("Which database"), "only the person's words are kept");
    assert.deepEqual(
      m.controls().map((c) => c.textContent),
      ["Close"],
    );
    // The next question gets its own card, first, beside the words kept.
    await m.render(question([database], { id: "q2" }));
    assert.ok(m.text().indexOf("Which database") < m.text().indexOf("BSD, please"), m.text());
    await m.tick("Postgres");
    await m.click("Send answer");
    assert.deepEqual(m.sent, [{ id: "q2", reply: { picks: [{ question: 0, options: [1], text: "" }] } }]);
    await m.click("Close");
    assert.ok(!m.text().includes("BSD, please"), m.text());
    await m.render(undefined);
    assert.equal(m.text(), SENT);
  });
});

test("a question that goes away while its answer is on the way isn't called unsent, and one nobody answered for says so", async () => {
  await mounted(question([database]), async (m) => {
    let finish: (r: QuestionResult) => void = () => {};
    m.answer = () => new Promise((resolve) => (finish = resolve));
    await m.type("MariaDB");
    await m.click("Send answer");
    await m.render(undefined);
    assert.ok(m.text().includes("Which database") && !m.text().includes(NOT_OPEN), "nothing changes before the answer is in");
    assert.equal(m.button("Send answer").hasAttribute("disabled"), true);
    await act(async () => finish({ ok: true }));
    assert.equal(m.text(), SENT);
  });
  await mounted(question([database]), async (m) => {
    m.answer = async () => ({ ok: false, reason: "failed" });
    await m.type("MariaDB");
    await m.click("Send answer");
    await m.render(undefined);
    assert.ok(m.text().includes("What you typed, maybe not sent:") && m.text().includes("MariaDB"), m.text());
  });
});

test("a question that goes away with nothing typed leaves nothing", async () => {
  await mounted(question([database]), async (m) => {
    await m.tick("SQLite");
    await m.render(undefined);
    assert.equal(m.text(), "");
  });
});

test("what came of a reply stays once the question is gone, with the focus on it, until the next question", async () => {
  for (const [control, words] of [
    ["Send answer", SENT],
    ["Dismiss", DISMISSED],
  ] as const) {
    await mounted(question([database]), async (m) => {
      await m.type("MariaDB");
      const said = m.all().find((e) => e.getAttribute("role") === "status");
      assert.ok(said);
      let focused = 0;
      Reflect.set(said, "focus", () => focused++);
      await m.click(control);
      assert.equal(focused, 1, "the focus goes to what came of it");
      await m.render(undefined);
      assert.equal(m.text(), words);
      assert.ok(m.all().find((e) => e.getAttribute("role") === "status") === said, "another element, so the focus is lost");
      assert.deepEqual(m.controls(), []);
      await m.render(question([database], { id: "q2" }));
      assert.ok(m.text().includes("Which database") && !m.text().includes(words), m.text());
      await m.render(undefined);
      assert.equal(m.text(), "", "and it doesn't come back");
    });
  }
});

test("a reply that failed keeps saying so once the question is gone, until the person closes it", async () => {
  for (const [reason, words] of [
    ["ended", ENDED],
    ["not_delivered", NOT_DELIVERED],
    ["gone", UNLISTED],
    ["failed", UNSURE],
  ] as const) {
    await mounted(question([database]), async (m) => {
      m.answer = async () => ({ ok: false, reason });
      await m.tick("SQLite");
      await m.click("Send answer");
      await m.render(undefined);
      assert.ok(m.text().includes(words), `${reason}: ${m.text()}`);
      const said = m.all().find((e) => e.getAttribute("role") === "status");
      assert.equal(said?.textContent, words, "still read out");
      assert.deepEqual(m.controls().map((c) => c.textContent), ["Close"]);
      await m.click("Close");
      assert.equal(m.text(), "");
    });
  }
  // The question goes while the reply is still on its way, and text was typed.
  await mounted(question([database]), async (m) => {
    let finish: (r: QuestionResult) => void = () => {};
    m.answer = () => new Promise((resolve) => (finish = resolve));
    await m.type("MariaDB");
    await m.click("Send answer");
    await m.render(undefined);
    await act(async () => finish({ ok: false, reason: "not_delivered" }));
    assert.ok(m.text().includes(NOT_DELIVERED) && m.text().includes("What you typed, not sent:") && m.text().includes("MariaDB"), m.text());
  });
});

test("a second try that finds the question over doesn't call the first one's text unsent", async () => {
  await mounted(question([database]), async (m) => {
    m.answer = async () => ({ ok: false, reason: "failed" });
    await m.type("MariaDB");
    await m.click("Send answer");
    m.answer = async () => ({ ok: false, reason: "ended" });
    await m.click("Send answer");
    await m.render(undefined);
    assert.ok(m.text().includes(ENDED) && m.text().includes("What you typed, maybe not sent:"), m.text());
  });
});

test("a refusal after a try nobody can tell about says that one may have arrived", async () => {
  for (const [reason, words] of [
    ["ended", ENDED],
    ["gone", UNLISTED],
  ] as const) {
    await mounted(question([database]), async (m) => {
      m.answer = async () => ({ ok: false, reason: "failed" });
      await m.tick("SQLite");
      await m.click("Send answer");
      m.answer = async () => ({ ok: false, reason });
      await m.click("Send answer");
      assert.deepEqual(m.sent[1], m.sent[0], "the option chosen is still chosen");
      assert.ok(m.text().includes(`${words} ${EARLIER}${reason === "ended" ? ` ${TRY_AGAIN}` : ""}`), m.text());
      await m.render(undefined);
      assert.ok(m.text().includes(`${words} ${EARLIER}`), m.text());
    });
  }
});

test("closing a newer card doesn't bring back what came of an older question", async () => {
  await mounted(question([database]), async (m) => {
    await m.tick("SQLite");
    await m.click("Send answer");
    assert.ok(m.text().includes(SENT));
    m.answer = async () => ({ ok: false, reason: "not_delivered" });
    await m.render(question([database], { id: "q2" }));
    await m.tick("Postgres");
    await m.click("Send answer");
    await m.render(undefined);
    assert.ok(m.text().includes(NOT_DELIVERED) && !m.text().includes(SENT), m.text());
    await m.click("Close");
    assert.equal(m.text(), "");
  });
});

test("closing a card the focus is on sends the focus to the main area, not to the page", async () => {
  await mounted(question([database]), async (m) => {
    m.answer = async () => ({ ok: false, reason: "not_delivered" });
    await m.tick("SQLite");
    await m.click("Send answer");
    await m.render(undefined);
    const slot = m.all().find((e) => e.hasClass("question-card"))?.parentNode?.parentNode;
    assert.ok(slot, "the element the cards stand in");
    let focused = 0;
    Reflect.set(slot, "closest", (selector: string) => (selector === ".main" ? { focus: () => focused++ } : null));
    const close = m.button("Close");
    await act(async () => {
      close.dispatchEvent(new FakeEvent("focusin"));
    });
    await m.click("Close");
    assert.equal(m.text(), "");
    assert.equal(focused, 1);
  });
});

test("the message box says what Decline and send does to what a card above it waits for", () => {
  const box = (mark: "waiting" | "working" | "your_turn", waits: "question" | "permission" | undefined, blocked: string | null = null) => {
    const drafts = new Drafts();
    drafts.change("d1", () => ({ text: "heron" }));
    return renderToStaticMarkup(<MessageBox taskId="d1" fetchFn={async () => reply(200, {})} mark={mark} waits={waits} blocked={blocked} drafts={drafts} />);
  };
  // The card counts before the list's next read says that the session waits.
  for (const mark of ["waiting", "working", "your_turn"] as const) {
    assert.ok(box(mark, "question").includes(`title="${TURNS_DOWN}"`), mark);
    assert.ok(box(mark, "permission").includes(`title="${DECLINES_REQUEST}"`), mark);
    assert.ok(box(mark, "question").includes(">Decline and send<") && !box(mark, "question").includes("Interrupt and send"), mark);
  }
  assert.ok(!box("waiting", undefined).includes(TURNS_DOWN) && !box("waiting", undefined).includes(DECLINES_REQUEST));
  assert.ok(!box("waiting", "question", "It can't take messages.").includes("and send"));
});

test("an option goes out by its place, with the id the card showed", async () => {
  await mounted(question([database]), async (m) => {
    assert.equal(m.button("Send answer").hasAttribute("disabled"), true, "nothing chosen yet");
    await m.tick("Postgres");
    await m.click("Send answer");
    assert.deepEqual(m.sent, [{ id: "q1", reply: { picks: [{ question: 0, options: [1], text: "" }] } }]);
  });
});

test("one choice replaces the last, and several add up in the order offered", async () => {
  await mounted(question([database, targets]), async (m) => {
    await m.tick("SQLite");
    await m.tick("Postgres");
    await m.tick("Windows");
    await m.tick("Linux");
    await m.tick("macOS");
    await m.tick("macOS", false);
    await m.click("Send answer");
    assert.deepEqual(m.sent[0]?.reply, {
      picks: [
        { question: 0, options: [1], text: "" },
        { question: 1, options: [0, 2], text: "" },
      ],
    });
  });
});

test("a typed text is an answer of its own, beside the options only where several are allowed", async () => {
  await mounted(question([database, targets]), async (m) => {
    await m.tick("SQLite");
    await m.type("MariaDB", 0);
    await m.tick("Linux");
    await m.type("BSD", 1);
    await m.click("Send answer");
    assert.deepEqual(m.sent[0]?.reply, {
      picks: [
        { question: 0, options: [], text: "MariaDB" },
        { question: 1, options: [0], text: "BSD" },
      ],
    });
  });
});

test("going back to an option leaves the typed text out, and blank text is no answer", async () => {
  await mounted(question([database]), async (m) => {
    await m.type("   ");
    assert.equal(m.button("Send answer").hasAttribute("disabled"), true, "blank text");
    await m.type("MariaDB");
    await m.tick("SQLite");
    await m.click("Send answer");
    assert.deepEqual(m.sent[0]?.reply, { picks: [{ question: 0, options: [0], text: "" }] });
  });
});

test("a skipped question has no pick, and the card says how many are answered", async () => {
  await mounted(question([database, targets]), async (m) => {
    assert.ok(m.text().includes("0 of 2 questions answered."), m.text());
    await m.tick("macOS");
    assert.ok(m.text().includes("1 of 2 questions answered. The other one goes out without an answer."), m.text());
    await m.click("Send answer");
    assert.deepEqual(m.sent[0]?.reply, { picks: [{ question: 1, options: [1], text: "" }] });
  });
});

test("a typed text may have 2,000 characters, counted as the core counts them", async () => {
  assert.equal(TEXT_LIMIT, 2000);
  await mounted(question([database]), async (m) => {
    // Each of these is one character to the core and two to a string's length.
    await m.type("\u{1F600}".repeat(TEXT_LIMIT));
    assert.equal(m.button("Send answer").hasAttribute("disabled"), false);
    await m.type("a".repeat(TEXT_LIMIT + 1));
    assert.equal(m.button("Send answer").hasAttribute("disabled"), true);
    assert.ok(m.text().includes("2,001 of 2,000 characters"), m.text());
    const area = m.all().find((e) => e.localName === "textarea");
    assert.equal(area?.getAttribute("aria-invalid"), "true");
    const said = m.all().find((e) => e.getAttribute("id") === area?.getAttribute("aria-describedby"));
    assert.ok(said?.textContent.includes("2,001"), "the text box is described by the limit");
  });
});

test("an answer is sent once: a second click does nothing, and then the card says it was sent", async () => {
  await mounted(question([database]), async (m) => {
    let finish: (r: QuestionResult) => void = () => {};
    m.answer = () => new Promise((resolve) => (finish = resolve));
    await m.tick("SQLite");
    const send = m.button("Send answer");
    await act(async () => {
      send.dispatchEvent(new FakeEvent("click"));
      send.dispatchEvent(new FakeEvent("click"));
    });
    assert.equal(m.sent.length, 1);
    await act(async () => finish({ ok: true }));
    assert.ok(m.text().includes(SENT), m.text());
    assert.deepEqual(m.controls(), [], "nothing left to click");
    // A refresh that still carries the question changes nothing.
    await m.render(question([database]));
    assert.ok(m.text().includes(SENT));
    assert.deepEqual(m.controls(), []);
  });
});

test("a question the page can answer promises no terminal, since a session bunki runs itself has none", async () => {
  await mounted(question([database]), async (m) => {
    assert.ok(!m.text().includes("terminal"), m.text());
    const title = m.button("Dismiss").getAttribute("title") ?? "";
    assert.match(title, /no answer/);
    assert.doesNotMatch(title, /terminal/);
  });
});

test("dismissing closes the question and carries no answer, whatever was chosen", async () => {
  await mounted(question([database]), async (m) => {
    await m.tick("SQLite");
    await m.click("Dismiss");
    assert.deepEqual(m.sent, [{ id: "q1", reply: "dismiss" }]);
    assert.ok(m.text().includes(DISMISSED), m.text());
    assert.match(DISMISSED, /If the session has a terminal, the question still waits there/);
    assert.ok(!m.text().includes(SENT));
    assert.deepEqual(m.controls(), []);
  });
});

test("a reply refused as no answer keeps the question and what was chosen, to choose again", async () => {
  await mounted(question([database]), async (m) => {
    m.answer = async () => ({ ok: false, reason: "not_chosen" });
    await m.tick("SQLite");
    await m.click("Send answer");
    assert.ok(m.text().includes(NOT_CHOSEN), m.text());
    m.answer = async () => ({ ok: true });
    await m.tick("Postgres");
    await m.click("Send answer");
    assert.deepEqual(m.sent[1]?.reply, { picks: [{ question: 0, options: [1], text: "" }] });
    assert.ok(m.text().includes(SENT) && !m.text().includes(NOT_CHOSEN), m.text());
  });
});

// bunki-core refuses a reply as ended after one reading of the session that shows
// no wait, and takes it again after the next that shows one.
test("a reply refused as ended says nothing was sent, and the same question can be answered again", async () => {
  for (const press of ["Send answer", "Dismiss"]) {
    await mounted(question([database]), async (m) => {
      m.answer = async () => ({ ok: false, reason: "ended" });
      await m.type("MariaDB");
      await m.click(press);
      assert.ok(m.text().includes(`${ENDED} ${TRY_AGAIN}`), m.text());
      // The page reads again after the refusal, and the question is still there.
      await m.render(question([database]));
      m.answer = async () => ({ ok: true });
      await m.click("Send answer");
      assert.deepEqual(m.sent.at(-1), { id: "q1", reply: { picks: [{ question: 0, options: [], text: "MariaDB" }] } });
      assert.ok(m.text().includes(SENT) && !m.text().includes(ENDED), m.text());
    });
  }
});

test("a question refused as ended that then went, or went to the terminal, offers no second try", async () => {
  for (const next of [undefined, question([database], { answer_in_session: "stood_too_long" })]) {
    await mounted(question([database]), async (m) => {
      m.answer = async () => ({ ok: false, reason: "ended" });
      await m.tick("SQLite");
      await m.click("Send answer");
      await m.render(next);
      assert.ok(m.text().includes(ENDED) && !m.text().includes(TRY_AGAIN), m.text());
      assert.ok(!m.text().includes("Send answer"), m.text());
    });
  }
});

test("a reply that didn't reach the session, or to one that's gone, says nothing was sent and can't be repeated", async () => {
  for (const [reason, words] of [
    ["not_delivered", NOT_DELIVERED],
    ["gone", UNLISTED],
  ] as const) {
    assert.ok(words.startsWith("Nothing was sent"), words);
    await mounted(question([database]), async (m) => {
      m.answer = async () => ({ ok: false, reason });
      await m.tick("SQLite");
      await m.click("Send answer");
      assert.ok(m.text().includes(words), m.text());
      assert.deepEqual(m.controls(), [], reason);
    });
  }
});

test("no answer from bunki-core says the page can't tell, and the person may try again", async () => {
  assert.match(UNSURE, /can't tell whether that was sent/);
  await mounted(question([database]), async (m) => {
    m.answer = async () => ({ ok: false, reason: "failed" });
    await m.tick("SQLite");
    await m.click("Send answer");
    assert.ok(m.text().includes(UNSURE), m.text());
    assert.equal(m.button("Send answer").hasAttribute("disabled"), false);
  });
});

test("a question answered in the session's terminal shows in full with nothing to click and says why", async () => {
  assert.notEqual(FOR_RECORD, STOOD_TOO_LONG);
  assert.match(FOR_RECORD, /can't be given here\. Answer it there\.$/);
  for (const [why, words] of [
    ["for_record", FOR_RECORD],
    ["stood_too_long", STOOD_TOO_LONG],
    ["some_later_reason", IN_TERMINAL],
    ["constructor", IN_TERMINAL],
  ] as const) {
    assert.ok(words.includes("terminal"), words);
    const q = question([database], { answer_in_session: why });
    assert.equal(answerable(q), false);
    await mounted(q, async (m) => {
      assert.ok(m.text().includes(words), m.text());
      assert.ok(m.text().includes("Which database should this use?") && m.text().includes("Postgres"), m.text());
      assert.deepEqual(m.controls(), [], why);
    });
  }
  assert.equal(answerable(question([database])), true);
});

test("a question left to the terminal while the person typed keeps the words they typed on the card", async () => {
  await mounted(question([database]), async (m) => {
    await m.type("MariaDB, please");
    await m.render(question([database], { answer_in_session: "stood_too_long" }));
    assert.ok(m.text().includes("What you typed, not sent:"), m.text());
    assert.ok(m.text().includes("MariaDB, please"));
    assert.deepEqual(m.controls(), []);
  });
});

test("another question gets a card of its own, with nothing of the last one's answer", async () => {
  await mounted(question([database]), async (m) => {
    await m.tick("SQLite");
    await m.render(question([database], { id: "q2" }));
    assert.equal(m.button("Send answer").hasAttribute("disabled"), true);
    await m.tick("Postgres");
    await m.click("Send answer");
    assert.equal(m.sent[0]?.id, "q2");
  });
});

test("every control has a name a screen reader can say, and each question's choices are one named group", async () => {
  await mounted(question([database, targets]), async (m) => {
    const byId = (id: string) => m.all().find((e) => e.getAttribute("id") === id);
    const named = (e: FakeElement) =>
      (e.getAttribute("aria-labelledby") ?? "")
        .split(" ")
        .map((id) => byId(id)?.textContent ?? "")
        .join(" ");
    const groups = m.all().filter((e) => e.hasClass("question-part"));
    assert.deepEqual(groups.map((g) => g.getAttribute("role")), ["radiogroup", "group"]);
    assert.ok(named(groups[0]!).includes("Question 1 of 2") && named(groups[0]!).includes("Which database"), named(groups[0]!));
    assert.ok(named(groups[1]!).includes("Question 2 of 2") && named(groups[1]!).includes("Which systems"), named(groups[1]!));
    const radios = elements(groups[0]!).filter((e) => prop(e, "type") === "radio");
    assert.equal(radios.length, 3, "the two options and the person's own");
    assert.equal(new Set(radios.map((r) => prop(r, "name"))).size, 1, "arrow keys move within one group");
    const postgres = m.choice("Postgres");
    const said = (postgres.getAttribute("aria-describedby") ?? "").split(" ").map((id) => byId(id)?.textContent);
    assert.deepEqual(said, ["A server", "docker run postgres"]);
    for (const area of m.all().filter((e) => e.localName === "textarea")) {
      assert.ok(named(area).includes(OWN_ANSWER), named(area));
      assert.ok(/Question \d of 2/.test(named(area)), named(area));
    }
    const section = m.all().find((e) => e.localName === "section");
    assert.equal(section?.getAttribute("aria-label"), "Question from the session");
    assert.ok(m.all().some((e) => e.getAttribute("role") === "status"), "a place results are read out from");
  });
});

test("answerQuestion posts picks or a deny, and reads each answer the core gives", async () => {
  const asked: string[] = [];
  const picks = [{ question: 0, options: [1], text: "" }];
  const ok: Fetch = async (input, init) => {
    asked.push(`${init?.method} ${input} ${String(init?.body)}`);
    return reply(200, { applied: true });
  };
  assert.deepEqual(await answerQuestion(ok, "d1", "q1", { picks }), { ok: true });
  assert.deepEqual(await answerQuestion(ok, "d1", "q1", "dismiss"), { ok: true });
  assert.deepEqual(asked, [
    'POST /api/tasks/d1/requests/q1 {"answer":"choose","picks":[{"question":0,"options":[1],"text":""}]}',
    'POST /api/tasks/d1/requests/q1 {"answer":"deny"}',
  ]);
  const cases: [number, unknown, string][] = [
    [409, { applied: false, reason: "not_chosen" }, "not_chosen"],
    [409, { applied: false, reason: "not_delivered" }, "not_delivered"],
    [409, { applied: false, reason: "ended" }, "ended"],
    [409, {}, "ended"],
    [404, {}, "gone"],
    [403, { reason: "credential-refused" }, "credential"],
    [403, {}, "failed"],
    [400, {}, "failed"],
    [500, {}, "failed"],
  ];
  for (const [status, body, reason] of cases) {
    assert.deepEqual(await answerQuestion(async () => reply(status, body), "d1", "q1", { picks }), { ok: false, reason }, `${status} ${JSON.stringify(body)}`);
  }
  const down: Fetch = async () => {
    throw new Error("down");
  };
  assert.deepEqual(await answerQuestion(down, "d1", "q1", { picks }), { ok: false, reason: "failed" });
});

test("only a read of the open conversation says the page draws questions", () => {
  assert.equal(conversationPath("d1", { open: true }), "/api/tasks/d1/conversation?questions=1");
  assert.equal(conversationPath("d1", { from: "55", open: true }), "/api/tasks/d1/conversation?from=55&questions=1");
  assert.equal(conversationPath("d1", { from: "55" }), "/api/tasks/d1/conversation?from=55");
  assert.equal(conversationPath("d1", { before: "55" }), "/api/tasks/d1/conversation?before=55");
  assert.equal(conversationPath("d1"), "/api/tasks/d1/conversation");
});

// The whole page, over a fake core whose conversation document the test sets.

const PATH = "/api/tasks/t-a/conversation";

async function withPage(t: TestContext, start: Partial<ConversationDoc>, body: (page: Page) => Promise<void>): Promise<void> {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const page = new Page(start, t);
  try {
    await page.open();
    await body(page);
  } finally {
    await page.close();
  }
}

class Page {
  readonly calls: string[] = [];
  readonly container = dom.document.createElement("div");
  private readonly root;
  // answer is the status and body a reply to a request gets.
  answer: [number, unknown] = [200, { applied: true }];

  constructor(
    public doc: Partial<ConversationDoc>,
    private readonly t: TestContext,
  ) {
    dom.document.body.appendChild(this.container);
    this.root = createRoot(this.container as unknown as Element);
  }

  readonly fetch: Fetch = async (input, init) => {
    this.calls.push(`${init?.method ?? "GET"} ${input}${init?.body === undefined ? "" : ` ${String(init.body)}`}`);
    if (input === "/api/tasks") {
      const entry: TaskEntry = { id: "t-a", name: "alpha", created: "2026-11-30T10:00:00Z", agent: "claude", workspace_root: "/ws", mark: "waiting", wait: { kind: "question", card: false } };
      const list: TaskList = { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: [entry] };
      return reply(200, list);
    }
    if (input.startsWith(`/api/tasks/t-a/requests/`)) {
      return reply(...this.answer);
    }
    if (input.startsWith(PATH)) {
      return reply(200, { schema: "bunki.conversation/v1", task: { id: "t-a", name: "alpha" }, status: "ok", items: [], ...(this.doc.status === "nothing_recorded" ? {} : { start: "0", end: "1" }), ...this.doc });
    }
    return new Response("not found", { status: 404 });
  };

  async open(): Promise<void> {
    await act(async () => this.root.render(<App fetchFn={withNeeds(this.fetch)} />));
    await settle();
  }

  async select(): Promise<void> {
    const row = elements(this.container).find((e) => e.localName === "button" && e.textContent.includes("alpha"));
    assert.ok(row, "the session's row");
    await this.press(row);
  }

  async press(el: FakeElement): Promise<void> {
    await act(async () => {
      el.dispatchEvent(new FakeEvent("click"));
    });
    await settle();
  }

  async poll(): Promise<void> {
    await act(async () => this.t.mock.timers.tick(POLL_MS));
    await settle();
  }

  cards(): FakeElement[] {
    return elements(this.container).filter((e) => e.hasClass("question-card"));
  }

  async close(): Promise<void> {
    await act(async () => this.root.unmount());
    this.container.remove();
  }
}

const notice = { kind: "question" as const, attach: "claude attach abc" };

test("page: Overview says that a question waits and draws no card, and the conversation draws it", async (t) => {
  await withPage(t, { question: question([database]), notice }, async (page) => {
    assert.equal(page.cards().length, 0, "none on Overview");
    assert.ok(page.container.textContent.includes("Asks you a question."), page.container.textContent);
    assert.ok(!page.calls.some((c) => c.includes("questions=1")), "Overview's reads don't say the card is drawn");
    await page.select();
    assert.equal(page.cards().length, 1);
    assert.ok(!page.container.textContent.includes(CANT_ANSWER), "no notice beside a question the page can answer");
  });
});

test("page: a question answered in the terminal keeps the hand-off notice and its command", async (t) => {
  await withPage(t, { question: question([database], { answer_in_session: "for_record" }), notice }, async (page) => {
    await page.select();
    assert.equal(page.cards().length, 1);
    assert.ok(page.container.textContent.includes("claude attach abc"), page.container.textContent);
  });
});

test("page: a permission request and a question show together, each with its own card", async (t) => {
  const card = { id: "r1", tool: "Bash", text: "make", raised_at: "2026-12-01T10:00:00Z", shortened: false, touches_bunki: false };
  await withPage(t, { question: question([database]), card }, async (page) => {
    await page.select();
    assert.equal(page.cards().length, 1);
    assert.equal(elements(page.container).filter((e) => e.hasClass("permission-card")).length, 1);
  });
});

test("page: every poll of the open conversation says the page draws questions, once per refresh", async (t) => {
  await withPage(t, {}, async (page) => {
    await page.select();
    const before = page.calls.length;
    await page.poll();
    await page.poll();
    const reads = page.calls.slice(before).filter((c) => c.startsWith(`GET ${PATH}`));
    assert.deepEqual(reads, [`GET ${PATH}?from=0&questions=1`, `GET ${PATH}?from=0&questions=1`]);
  });
});

test("page: a session with no record yet says from its first read that the page draws questions, and one asked after that read shows its card", async (t) => {
  const none = { status: "nothing_recorded" as const };
  await withPage(t, none, async (page) => {
    const before = page.calls.length;
    await page.select();
    const reads = () => page.calls.slice(before).filter((c) => c.startsWith(`GET ${PATH}`));
    assert.deepEqual(reads(), [`GET ${PATH}?questions=1`], "the first read, before the question");
    assert.equal(page.cards().length, 0);
    page.doc = { ...none, question: question([database]), notice };
    await page.poll();
    assert.deepEqual(reads(), [`GET ${PATH}?questions=1`, `GET ${PATH}?questions=1`]);
    assert.equal(page.cards().length, 1);
    assert.ok(!page.container.textContent.includes(CANT_ANSWER), page.container.textContent);
  });
});

test("page: an answer posts once with the question's id, then the conversation is read again and the line takes the card's place", async (t) => {
  await withPage(t, { question: question([database]), notice }, async (page) => {
    await page.select();
    const label = elements(page.container).find((e) => e.localName === "label" && e.textContent.includes("Postgres"));
    const radio = elements(label!).find((e) => e.localName === "input");
    await act(async () => {
      Reflect.set(radio!, "checked", true);
      radio!.dispatchEvent(new FakeEvent("click"));
    });
    page.doc = { items: [{ id: "p1", kind: "permission", tool: "AskUserQuestion", text: "Which database should this use?", outcome: "answered", time: "2026-12-01T10:01:00Z" }] };
    const send = elements(page.container).find((e) => e.localName === "button" && e.textContent === "Send answer");
    await page.press(send!);
    const posts = page.calls.filter((c) => c.startsWith("POST /api/tasks/"));
    assert.deepEqual(posts, ['POST /api/tasks/t-a/requests/q1 {"answer":"choose","picks":[{"question":0,"options":[1],"text":""}]}']);
    assert.deepEqual(page.cards().map((c) => c.textContent), [SENT], "read again without waiting for the timer, and still said");
    assert.ok(page.container.textContent.includes("You answered the question: Which database should this use?"), page.container.textContent);
  });
});

test("page: an answer that didn't reach the session says so after the conversation is read again", async (t) => {
  await withPage(t, { question: question([database]), notice }, async (page) => {
    await page.select();
    const label = elements(page.container).find((e) => e.localName === "label" && e.textContent.includes("Postgres"));
    const radio = elements(label!).find((e) => e.localName === "input");
    await act(async () => {
      Reflect.set(radio!, "checked", true);
      radio!.dispatchEvent(new FakeEvent("click"));
    });
    page.answer = [409, { applied: false, reason: "not_delivered" }];
    page.doc = { notice };
    const reads = page.calls.filter((c) => c.startsWith(`GET ${PATH}`)).length;
    await page.press(elements(page.container).find((e) => e.localName === "button" && e.textContent === "Send answer")!);
    assert.ok(page.calls.filter((c) => c.startsWith(`GET ${PATH}`)).length > reads, "read again");
    assert.ok(page.container.textContent.includes(NOT_DELIVERED), page.container.textContent);
  });
});

test("page: an answer refused as ended reads the conversation again, and the question still shown takes a second one", async (t) => {
  await withPage(t, { question: question([database]), notice }, async (page) => {
    await page.select();
    const label = elements(page.container).find((e) => e.localName === "label" && e.textContent.includes("Postgres"));
    const radio = elements(label!).find((e) => e.localName === "input");
    await act(async () => {
      Reflect.set(radio!, "checked", true);
      radio!.dispatchEvent(new FakeEvent("click"));
    });
    const send = () => page.press(elements(page.container).find((e) => e.localName === "button" && e.textContent === "Send answer")!);
    page.answer = [409, { applied: false, reason: "ended" }];
    const reads = page.calls.filter((c) => c.startsWith(`GET ${PATH}`)).length;
    await send();
    assert.ok(page.calls.filter((c) => c.startsWith(`GET ${PATH}`)).length > reads, "read again");
    assert.ok(page.container.textContent.includes(`${ENDED} ${TRY_AGAIN}`), page.container.textContent);
    page.answer = [200, { applied: true }];
    await send();
    const posts = page.calls.filter((c) => c.startsWith("POST /api/tasks/"));
    assert.equal(posts.length, 2);
    assert.equal(posts[1], posts[0], "the same choice, to the same question");
    assert.ok(page.container.textContent.includes(SENT), page.container.textContent);
  });
});

test("page: the card and the notice stand over the message box, whose button turns the question down only while the page can answer it", async (t) => {
  await withPage(t, { question: question([database]), notice }, async (page) => {
    await page.select();
    const at = (name: string) => elements(page.container).findIndex((e) => e.hasClass(name));
    assert.ok(at("question-card") >= 0 && at("question-card") < at("message-box"));
    await act(async () => {
      const field = elements(page.container).find((e) => prop(e, "id") === "message-text")!;
      Reflect.set(field, "value", "heron");
      field.dispatchEvent(new FakeEvent("input"));
    });
    const does = () => elements(page.container).find((e) => e.hasClass("message-at-once"))?.getAttribute("title");
    assert.equal(does(), TURNS_DOWN);
    page.doc = { question: question([database], { answer_in_session: "stood_too_long" }), notice };
    await page.poll();
    assert.ok(at("hand-off") >= 0 && at("hand-off") < at("message-box"));
    assert.notEqual(does(), TURNS_DOWN, "the card no longer takes an answer");
  });
});

test("page: words typed for a question that ended elsewhere stay until the person leaves the conversation", async (t) => {
  await withPage(t, { question: question([database]) }, async (page) => {
    await page.select();
    const area = elements(page.container).find((e) => e.localName === "textarea" && prop(e, "id") !== "message-text");
    await act(async () => {
      Reflect.set(area!, "value", "MariaDB, please");
      area!.dispatchEvent(new FakeEvent("input"));
    });
    page.doc = {};
    await page.poll();
    assert.ok(page.container.textContent.includes("MariaDB, please"), page.container.textContent);
    assert.ok(!elements(page.container).some((e) => e.localName === "button" && e.textContent === "Send answer"), "nothing is left to answer");
    await page.select();
    await page.select();
    assert.ok(!page.container.textContent.includes("MariaDB, please"), "gone after leaving and coming back");
  });
});
