// Permission requests: the card a held request shows in the conversation,
// with Allow once and Deny, and the answer it posts.
import { strict as assert } from "node:assert";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { act } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { answerRequest, type Fetch } from "../src/api";
import { Conversation, permissionLine } from "../src/Conversation";
import { ENDED, NOT_DELIVERED, NOT_KNOWN, NOT_SHOWN, PermissionCard, SHOWN_ALL } from "../src/PermissionCard";
import type { Card, Conversation as ConversationDoc, PermissionOutcome } from "../src/types";
import { elements, FakeEvent, installDom, type FakeElement } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
const { createRoot } = await import("react-dom/client");

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

const card: Card = {
  id: "r1",
  tool: "Bash",
  text: "rm -rf build && <make> release",
  raised_at: "2026-12-01T10:00:00Z",
  shortened: false,
  touches_bunki: false,
};

const doc: ConversationDoc = {
  schema: "bunki.conversation/v1",
  task: { id: "d1", name: "fix-report" },
  status: "ok",
  items: [],
  card,
};

test("the conversation shows the card's tool and command, escaped, with Allow once and Deny", () => {
  const html = renderToStaticMarkup(
    <Conversation
      name="fix-report"
      conversation={doc}
      state="shown"
      card={<PermissionCard taskId="d1" card={card} fetchFn={async () => reply(200, {})} onAnswered={() => {}} />}
    />,
  );
  assert.ok(html.includes("Asks permission to run a command:"), html);
  assert.ok(html.includes("rm -rf build &amp;&amp; &lt;make&gt; release"), html);
  assert.ok(html.includes(">Allow once</button>"), html);
  assert.ok(html.includes(">Deny</button>"), html);
});

test("answerRequest posts the answer and reads applied, ended and refusals", async () => {
  let asked = "";
  let body = "";
  const ok = await answerRequest(
    async (input, init) => {
      asked = `${init?.method} ${input}`;
      body = String(init?.body);
      return reply(200, { applied: true });
    },
    "d1",
    "r1",
    "deny",
  );
  assert.deepEqual(ok, { ok: true });
  assert.equal(asked, "POST /api/tasks/d1/requests/r1");
  assert.deepEqual(JSON.parse(body), { answer: "deny" });

  assert.deepEqual(await answerRequest(async () => reply(409, { applied: false, reason: "ended" }), "d1", "r1", "allow"), {
    ok: false,
    reason: "ended",
  });
  assert.deepEqual(await answerRequest(async () => reply(409, { applied: false, reason: "not_delivered" }), "d1", "r1", "allow"), {
    ok: false,
    reason: "not_delivered",
  });
  assert.deepEqual(await answerRequest(async () => reply(409, {}), "d1", "r1", "allow"), { ok: false, reason: "ended" });
  assert.deepEqual(await answerRequest(async () => reply(202, { reason: "not_known" }), "d1", "r1", "allow"), { ok: false, reason: "not_known" });
  assert.deepEqual(await answerRequest(async () => reply(202, { applied: true }), "d1", "r1", "allow"), { ok: false, reason: "failed" });
  assert.deepEqual(await answerRequest(async () => reply(404, {}), "d1", "r1", "allow"), { ok: false, reason: "gone" });
  assert.deepEqual(await answerRequest(async () => reply(403, { reason: "credential-refused" }), "d1", "r1", "allow"), {
    ok: false,
    reason: "credential",
  });
  assert.deepEqual(
    await answerRequest(async () => {
      throw new Error("down");
    }, "d1", "r1", "allow"),
    { ok: false, reason: "failed" },
  );
});

async function render(node: React.ReactNode) {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(node);
  });
  return { container, root };
}

async function clickButton(container: FakeElement, label: string) {
  const button = elements(container).find((e) => e.tagName.toLowerCase() === "button" && e.textContent === label);
  assert.ok(button, `no ${label} button in ${container.textContent}`);
  await act(async () => {
    button.dispatchEvent(new FakeEvent("click"));
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

test("Allow once posts allow and reads the conversation again", async () => {
  const asked: string[] = [];
  let answered = 0;
  const fetchFn: Fetch = async (input, init) => {
    asked.push(`${init?.method} ${input} ${String(init?.body)}`);
    return reply(200, { applied: true });
  };
  const { container, root } = await render(<PermissionCard taskId="d1" card={card} fetchFn={fetchFn} onAnswered={() => answered++} />);
  await clickButton(container, "Allow once");
  assert.deepEqual(asked, ['POST /api/tasks/d1/requests/r1 {"answer":"allow"}']);
  assert.equal(answered, 1);
  await act(() => root.unmount());
});

test("Deny on a request that has ended says so and reads the conversation again", async () => {
  let answered = 0;
  const { container, root } = await render(
    <PermissionCard taskId="d1" card={card} fetchFn={async () => reply(409, { applied: false, reason: "ended" })} onAnswered={() => answered++} />,
  );
  await clickButton(container, "Deny");
  assert.ok(container.textContent.includes(ENDED), container.textContent);
  assert.equal(answered, 1);
  await act(() => root.unmount());
});

test("an answer that didn't reach the session says so and reads the conversation again", async () => {
  for (const label of ["Allow once", "Deny"]) {
    let answered = 0;
    const { container, root } = await render(
      <PermissionCard
        taskId="d1"
        card={card}
        fetchFn={async () => reply(409, { applied: false, reason: "not_delivered" })}
        onAnswered={() => answered++}
      />,
    );
    await clickButton(container, label);
    assert.ok(container.textContent.includes(NOT_DELIVERED), container.textContent);
    assert.ok(!container.textContent.includes(ENDED), container.textContent);
    assert.equal(answered, 1);
    await act(() => root.unmount());
  }
});

// PRESS_SENT_NOTHING is the whole of what a refused press says, spelled out so
// that a change to the words is made here too. bunki-core gives the same refusal
// for a request that ended and for one that a later permission wait makes
// answerable again, and doesn't tell the page which, so the words claim neither.
const PRESS_SENT_NOTHING =
  "That press sent no answer, because the request couldn't be answered just then. If it's still shown, you can try again.";

const noticeOf = (container: FakeElement) => elements(container).find((e) => e.className === "notice")?.textContent;

test("a request refused as ended and then answerable again never reads as ended, and the next press answers it", async () => {
  for (const label of ["Allow once", "Deny"]) {
    const replies = [reply(409, { applied: false, reason: "ended" }), reply(200, { applied: true })];
    let answered = 0;
    const node = () => (
      <PermissionCard taskId="d1" card={{ ...card }} fetchFn={async () => replies.shift() ?? reply(500, {})} onAnswered={() => answered++} />
    );
    const { container, root } = await render(node());
    await clickButton(container, label);
    assert.equal(noticeOf(container), PRESS_SENT_NOTHING);
    // The conversation is read again and still has the card.
    await act(() => root.render(node()));
    assert.equal(noticeOf(container), PRESS_SENT_NOTHING);
    await clickButton(container, label);
    assert.equal(replies.length, 0, "the second press was sent");
    assert.equal(noticeOf(container), undefined);
    assert.equal(answered, 2);
    await act(() => root.unmount());
  }
});

test("a second press after an answer that got through speaks of that press only", async () => {
  // The second press is in another window, whose card is still there and on.
  const replies = [reply(200, { applied: true }), reply(409, { applied: false, reason: "ended" })];
  const node = <PermissionCard taskId="d1" card={card} fetchFn={async () => replies.shift() ?? reply(500, {})} onAnswered={() => {}} />;
  const first = await render(node);
  const second = await render(node);
  await clickButton(first.container, "Allow once");
  assert.equal(noticeOf(first.container), undefined);
  await clickButton(second.container, "Allow once");
  assert.equal(noticeOf(second.container), PRESS_SENT_NOTHING);
  assert.equal(noticeOf(first.container), undefined);
  await act(() => first.root.unmount());
  await act(() => second.root.unmount());
});

test("after an answer that was taken a second press sends and says nothing, and the next request can be answered", async () => {
  for (const label of ["Allow once", "Deny"]) {
    for (const again of ["Allow once", "Deny"]) {
      const asked: string[] = [];
      // As bunki-core does: a request it no longer holds is refused as ended.
      const fetchFn: Fetch = async (input) => {
        const held = !asked.includes(input);
        asked.push(input);
        return held ? reply(200, { applied: true }) : reply(409, { applied: false, reason: "ended" });
      };
      const node = (id: string) => <PermissionCard taskId="d1" card={{ ...card, id }} fetchFn={fetchFn} onAnswered={() => {}} />;
      const { container, root } = await render(node("r1"));
      const off = () => ["Allow once", "Deny"].map((each) => button(container, each)?.hasAttribute("disabled"));
      await clickButton(container, label);
      await clickButton(container, again);
      assert.equal(noticeOf(container), undefined, `${label}, then ${again}: ${noticeOf(container)}`);
      assert.deepEqual(asked, ["/api/tasks/d1/requests/r1"]);
      assert.deepEqual(off(), [true, true]);
      // A read made before the answer still has the card.
      await act(() => root.render(node("r1")));
      assert.deepEqual(off(), [true, true]);

      await act(() => root.render(node("r2")));
      assert.deepEqual(off(), [false, false]);
      await clickButton(container, again);
      assert.deepEqual(asked, ["/api/tasks/d1/requests/r1", "/api/tasks/d1/requests/r2"]);
      assert.equal(noticeOf(container), undefined);
      await act(() => root.unmount());
    }
  }
});

test("after an answer that didn't reach the session both buttons are on again, and the next press answers", async () => {
  for (const label of ["Allow once", "Deny"]) {
    const replies = [reply(409, { applied: false, reason: "not_delivered" }), reply(200, { applied: true })];
    let posts = 0;
    const fetchFn: Fetch = async () => replies[posts++]!;
    const { container, root } = await render(<PermissionCard taskId="d1" card={card} fetchFn={fetchFn} onAnswered={() => {}} />);
    const off = () => ["Allow once", "Deny"].map((each) => button(container, each)?.hasAttribute("disabled"));
    await clickButton(container, label);
    assert.equal(noticeOf(container), NOT_DELIVERED);
    assert.deepEqual(off(), [false, false], label);
    await clickButton(container, label);
    assert.equal(posts, 2);
    assert.equal(noticeOf(container), undefined);
    assert.deepEqual(off(), [true, true], label);
    await act(() => root.unmount());
  }
});

test("once an answer was taken the focus goes from the card to the main area, and any other end leaves it", async () => {
  const taken = () => reply(200, { applied: true });
  const { body } = dom.document;
  // at is where the focus is when the reply comes: a button that's switched off
  // loses it to the page.
  for (const [what, end, at, moves] of [
    ["taken, the focus lost with the button", taken, "page", 1],
    ["taken, the focus still on the button", taken, "button", 1],
    ["taken, the person in another field by then", taken, "field", 0],
    ["taken, the card gone by then", taken, "gone", 1],
    ["ended", () => reply(409, { applied: false, reason: "ended" }), "page", 0],
    ["not delivered", () => reply(409, { applied: false, reason: "not_delivered" }), "page", 0],
    ["not known", () => reply(202, { reason: "not_known" }), "page", 0],
    ["failed", () => reply(503, { reason: "sessions-unreadable" }), "page", 0],
  ] as const) {
    let answer = (_: Response) => {};
    const fetchFn: Fetch = () => new Promise<Response>((resolve) => (answer = resolve));
    const page = (shown: boolean) => (
      <main className="column main sheet">
        {shown && <PermissionCard taskId="d1" card={card} fetchFn={fetchFn} onAnswered={() => {}} />}
        <textarea />
      </main>
    );
    const { container, root } = await render(page(true));
    const find = (name: string) => {
      const found = elements(container).find((e) => e.localName === name);
      assert.ok(found, name);
      return found;
    };
    let focused = 0;
    Reflect.set(find("main"), "focus", () => focused++);
    await clickButton(container, "Allow once");
    if (at === "gone") {
      await act(() => root.render(page(false)));
    }
    dom.document.activeElement = at === "button" ? find("button") : at === "field" ? find("textarea") : body;
    try {
      await act(async () => {
        answer(end());
        for (let i = 0; i < 20; i++) {
          await new Promise<void>((resolve) => setImmediate(resolve));
        }
      });
      assert.equal(focused, moves, what);
    } finally {
      dom.document.activeElement = body;
      await act(() => root.unmount());
    }
  }
});

test("an answer that didn't reach the session doesn't say the request is still open", async () => {
  for (const label of ["Allow once", "Deny"]) {
    const { container, root } = await render(
      <PermissionCard taskId="d1" card={card} fetchFn={async () => reply(409, { applied: false, reason: "not_delivered" })} onAnswered={() => {}} />,
    );
    await clickButton(container, label);
    assert.equal(
      noticeOf(container),
      "Your answer didn't reach the session. A terminal attached to the session shows whether the request is still open.",
    );
    await act(() => root.unmount());
  }
});

test("an answer bunki couldn't look the session up for asks to try again, and the card stays", async () => {
  for (const label of ["Allow once", "Deny"]) {
    const { container, root } = await render(
      <PermissionCard taskId="d1" card={card} fetchFn={async () => reply(503, { reason: "sessions-unreadable" })} onAnswered={() => {}} />,
    );
    await clickButton(container, label);
    assert.ok(container.textContent.includes("bunki isn't responding. Try again."), container.textContent);
    assert.ok(!container.textContent.includes("no longer listed"), container.textContent);
    assert.ok(!button(container, label)?.hasAttribute("disabled"), `${label} can be pressed again`);
    await act(() => root.unmount());
  }
});

test("an answer bunki can't tell the end of says so and takes no second press", async () => {
  for (const label of ["Allow once", "Deny"]) {
    let posts = 0;
    const { container, root } = await render(
      <PermissionCard
        taskId="d1"
        card={card}
        fetchFn={async () => {
          posts++;
          return reply(202, { reason: "not_known" });
        }}
        onAnswered={() => {}}
      />,
    );
    await clickButton(container, label);
    assert.ok(container.textContent.includes(NOT_KNOWN), container.textContent);
    assert.ok(!container.textContent.includes(ENDED), container.textContent);
    assert.ok(!container.textContent.includes("Try again"), container.textContent);
    for (const each of ["Allow once", "Deny"]) {
      assert.ok(button(container, each)?.hasAttribute("disabled"), `${each} is off after ${label}`);
      await clickButton(container, each);
    }
    assert.equal(posts, 1);
    await act(() => root.unmount());
  }
});

function button(container: FakeElement, label: string): FakeElement | undefined {
  return elements(container).find((e) => e.tagName.toLowerCase() === "button" && e.textContent === label);
}

const long: Card = {
  ...card,
  id: "r2",
  text: "echo start",
  shortened: true,
  full_text: "echo start && echo the rest of it",
};

test("a shortened card keeps Allow once off until Show all, and Deny on throughout", async () => {
  const asked: string[] = [];
  const fetchFn: Fetch = async (input, init) => {
    asked.push(`${init?.method} ${input} ${String(init?.body)}`);
    return reply(200, { applied: true });
  };
  const { container, root } = await render(<PermissionCard taskId="d1" card={long} fetchFn={fetchFn} onAnswered={() => {}} />);
  assert.ok(container.textContent.includes("(shortened)"), container.textContent);
  assert.ok(!container.textContent.includes("the rest of it"), container.textContent);
  assert.equal(button(container, "Allow once")?.hasAttribute("disabled"), true, "Allow once is off while shortened");
  assert.equal(button(container, "Deny")?.hasAttribute("disabled"), false, "Deny is on while shortened");

  await clickButton(container, "Allow once");
  assert.deepEqual(asked, [], "a disabled Allow once posts nothing");

  await clickButton(container, "Show all");
  assert.ok(container.textContent.includes("echo start && echo the rest of it"), container.textContent);
  assert.ok(elements(container).some((e) => e.hasClass("spent") && e.textContent.includes("(shortened)")), "the offer is unseen");
  assert.ok(container.textContent.includes(SHOWN_ALL), container.textContent);
  assert.equal(button(container, "Show all")?.hasAttribute("disabled"), true);
  assert.equal(button(container, "Allow once")?.hasAttribute("disabled"), false, "Allow once is on once all is shown");
  assert.equal(button(container, "Deny")?.hasAttribute("disabled"), false);

  // A new request starts shortened again.
  await act(async () => {
    root.render(<PermissionCard taskId="d1" card={{ ...long, id: "r3" }} fetchFn={fetchFn} onAnswered={() => {}} />);
  });
  assert.equal(button(container, "Allow once")?.hasAttribute("disabled"), true, "a new request resets Show all");
  assert.ok(container.textContent.includes("(shortened)"), container.textContent);
  await act(() => root.unmount());
});

test("Show all keeps its line, unseen and with the same words, above both buttons", async () => {
  // Were the line to go, or to get shorter, Allow once and Deny would move up
  // to where Show all was, and only CardPlace would stand between them and the
  // second click of a double click. The page here lays nothing out, so this
  // holds what keeps the line's height; the installed app's test clicks twice
  // in narrow windows and measures where the buttons stand.
  const asked: string[] = [];
  const fetchFn: Fetch = async (input, init) => {
    asked.push(`${init?.method} ${input}`);
    return reply(200, { applied: true });
  };
  const c: Card = { ...long, text: "ab", full_text: "abc" };
  const { container, root } = await render(<PermissionCard taskId="d1" card={c} fetchFn={fetchFn} onAnswered={() => {}} />);
  const offer = () => elements(container).find((e) => e.hasClass("offer"));
  const before = offer();
  const words = before?.textContent;
  assert.ok(before && words?.includes("1 more character isn't shown yet."), words);
  await clickButton(container, "Show all");
  assert.ok(offer() === before, "the line is gone or drawn anew, so Allow once and Deny move up to where Show all was");
  assert.equal(before.textContent, words, "the line holds other words, which may take fewer rows");
  assert.ok(before.hasClass("spent"));
  assert.equal(before.getAttribute("aria-hidden"), "true");
  assert.ok(elements(before).some((e) => e.localName === "button" && e.hasAttribute("disabled")), "Show all is off");
  const order = elements(container).filter((e) => e.hasClass("shortened") || /^permission-/.test(e.className));
  assert.deepEqual(
    order.map((e) => e.className),
    ["permission-card", "shortened", "permission-allow", "permission-deny"],
    "the line stays above both buttons",
  );
  // Unseen, not taken out of the layout.
  const spent = /\.permission-card \.shortened \.spent \{([^}]*)\}/.exec(readFileSync("src/styles.css", "utf8"))?.[1];
  assert.equal(spent?.trim(), "visibility: hidden;");
  assert.deepEqual(asked, [], "Show all answers nothing");
  assert.ok(dom.document.activeElement === dom.document.body, "the focus isn't moved to a button");

  // A new request offers Show all again.
  await act(async () => {
    root.render(<PermissionCard taskId="d1" card={{ ...c, id: "r3" }} fetchFn={fetchFn} onAnswered={() => {}} />);
  });
  assert.equal(offer()?.hasClass("spent"), false);
  assert.equal(button(container, "Show all")?.hasAttribute("disabled"), false);
  await act(() => root.unmount());
});

test("Show all keeps the lines already drawn, so the reader's place holds", async () => {
  // The browser holds the reader's place by a line on the screen. Were the
  // lines drawn anew, it would hold the buttons under them instead, and take
  // the reader past the text just asked for.
  const c: Card = { ...long, text: "one\ntwo\nthr", full_text: "one\ntwo\nthree\nfour\nfive" };
  const { container, root } = await render(<PermissionCard taskId="d1" card={c} fetchFn={async () => reply(200, {})} onAnswered={() => {}} />);
  const lines = () => elements(container).filter((e) => e.getAttribute("class") === "text-line");
  const drawn = lines();
  assert.deepEqual(drawn.map((e) => e.textContent), ["one\n", "two\n", "thr"]);
  await clickButton(container, "Show all");
  assert.deepEqual(lines().map((e) => e.textContent), ["one\n", "two\n", "three\n", "four\n", "five"]);
  drawn.forEach((e, i) => assert.ok(lines()[i] === e, `line ${i + 1} is drawn anew`));
  await act(() => root.unmount());
});

// shortenedLine is what a card says under its text when it's shortened.
function shortenedLine(text: string, full: string | undefined): string {
  const { full_text: _, ...rest } = long;
  const c: Card = full === undefined ? { ...rest, text } : { ...rest, text, full_text: full };
  const html = renderToStaticMarkup(<PermissionCard taskId="d1" card={c} fetchFn={async () => reply(200, {})} onAnswered={() => {}} />);
  const line = /<p class="shortened"><span class="offer"[^>]*>(.*?)<button/.exec(html)?.[1];
  assert.ok(line !== undefined, html);
  return line.replaceAll("&#x27;", "'").trim();
}

test("a shortened card says how much of its text isn't shown yet", () => {
  const cases: [string, string, string][] = [
    ["ab", "abcde", "(shortened) 3 more characters aren't shown yet."],
    ["ab", "abc", "(shortened) 1 more character isn't shown yet."],
    ["ab", "ab" + "x".repeat(1234567), "(shortened) 1,234,567 more characters aren't shown yet."],
    // A character outside the basic plane counts once, as bunki-core counts it.
    ["ab", "ab\u{1f600}\u{1f600}", "(shortened) 2 more characters aren't shown yet."],
    // The rest of the line the cut falls in counts as a line.
    ["ab", "abc\nd\n\ne", "(shortened) 6 more characters on 4 lines aren't shown yet."],
    // A cut at a line's end leaves nothing of that line to show.
    ["ab", "ab\nc", "(shortened) 2 more characters aren't shown yet."],
    ["ab", "ab\nc\nd", "(shortened) 4 more characters on 2 lines aren't shown yet."],
    // A last line break starts no line of its own.
    ["ab", "abc\n", "(shortened) 2 more characters aren't shown yet."],
    ["ab", "ab\n", "(shortened) 1 more character isn't shown yet."],
  ];
  for (const [text, full, want] of cases) {
    assert.equal(shortenedLine(text, full), want);
  }
  assert.equal(shortenedLine("ab", undefined), "(shortened)", "with no whole text the card can't say how much");
});

test("each line of the card's text is a block of its own, with every character kept", async () => {
  const text = "File: /w/a.go\n\nNew text:\n+ \ta  b\n+ ";
  const { container, root } = await render(
    <PermissionCard taskId="d1" card={{ ...card, text }} fetchFn={async () => reply(200, {})} onAnswered={() => {}} />,
  );
  const lines = elements(container).filter((e) => /^text-line\b/.test(e.getAttribute("class") ?? ""));
  assert.deepEqual(lines.map((l) => l.textContent), ["File: /w/a.go\n", "\n", "New text:\n", "+ \ta  b\n", "+ "]);
  // Only a line that holds a tab takes the set-in that keeps its tab stops.
  assert.deepEqual(lines.map((l) => l.getAttribute("class")), ["text-line", "text-line", "text-line", "text-line tabbed", "text-line"]);
  assert.equal(elements(container).find((e) => e.tagName.toLowerCase() === "pre")?.textContent, text);
  await act(() => root.unmount());
});

test("a wrapped piece of a line is set in from where lines start", () => {
  const css = readFileSync("src/styles.css", "utf8");
  const rule = (selector: string) => css.split(`\n${selector} {`)[1]?.split("}")[0] ?? "";
  const line = rule(".permission-card .text-line");
  assert.match(line, /display: block;/);
  assert.match(line, /padding-left: var\(--s-5\);/);
  assert.match(line, /text-indent: calc\(-1 \* var\(--s-5\)\);/);
  // A tab stop is counted from the padded edge, every 8 characters. In a line
  // with a tab, a set-in of any other width moves the stops, and columns lined
  // up with tabs drift.
  const tabbed = rule(".permission-card .text-line.tabbed");
  assert.match(tabbed, /padding-left: 8ch;/);
  assert.match(tabbed, /text-indent: -8ch;/);
  assert.doesNotMatch(css, /tab-size/);
});

test("Deny on a shortened card posts deny without Show all", async () => {
  const asked: string[] = [];
  const fetchFn: Fetch = async (input, init) => {
    asked.push(`${init?.method} ${input} ${String(init?.body)}`);
    return reply(200, { applied: true });
  };
  const { container, root } = await render(<PermissionCard taskId="d1" card={long} fetchFn={fetchFn} onAnswered={() => {}} />);
  await clickButton(container, "Deny");
  assert.deepEqual(asked, ['POST /api/tasks/d1/requests/r2 {"answer":"deny"}']);
  await act(() => root.unmount());
});

test("the data-directory warning shows only when the text touches bunki's files", () => {
  const plain = renderToStaticMarkup(<PermissionCard taskId="d1" card={card} fetchFn={async () => reply(200, {})} onAnswered={() => {}} />);
  assert.ok(!plain.includes("bunki&#x27;s own files"), plain);
  assert.ok(!plain.includes("class=\"warning\""), plain);
  const touching = renderToStaticMarkup(
    <PermissionCard taskId="d1" card={{ ...card, touches_bunki: true }} fetchFn={async () => reply(200, {})} onAnswered={() => {}} />,
  );
  assert.ok(touching.includes('<p class="warning">This touches bunki&#x27;s own files.</p>'), touching);
});

test("the card's text renders as text, never HTML", () => {
  const html = renderToStaticMarkup(
    <PermissionCard taskId="d1" card={{ ...card, text: "<b>x</b>" }} fetchFn={async () => reply(200, {})} onAnswered={() => {}} />,
  );
  assert.ok(html.includes("&lt;b&gt;x&lt;/b&gt;"), html);
  assert.ok(!html.includes("<b>"), html);
});

test("a question a message ended says that the message closed it", () => {
  const line = (tool: string) => permissionLine({ id: "q1", kind: "permission", tool, text: "Which <one>?", outcome: "declined" });
  assert.equal(line("AskUserQuestion"), "Question closed by your message: Which <one>?");
  assert.equal(line("Bash"), "Request to run a command declined by your message: Which <one>?");
});

test("an ended permission request is one line saying how it ended", () => {
  const cases: [PermissionOutcome, string][] = [
    ["allowed", "Allowed a command: make &lt;all&gt;"],
    ["denied", "Denied a command: make &lt;all&gt;"],
    ["ended_in_session", "Request to run a command answered or ended in the session: make &lt;all&gt;"],
    ["declined", "Request to run a command declined by your message: make &lt;all&gt;"],
  ];
  for (const [outcome, sentence] of cases) {
    const html = renderToStaticMarkup(
      <Conversation
        name="fix-report"
        conversation={{
          schema: "bunki.conversation/v1",
          task: { id: "d1", name: "fix-report" },
          status: "ok",
          items: [{ id: "p1", kind: "permission", time: "2026-12-01T10:05:00Z", tool: "Bash", text: "make <all>", outcome }],
        }}
        state="shown"
      />,
    );
    assert.ok(html.includes(`<li data-item="p1" class="permission-line" tabindex="0"><span class="permission-words" title="Bash">${sentence}</span> <time dateTime="2026-12-01T10:05:00Z">`), html);
  }
});

function sha256(text: string): string {
  return createHash("sha256").update(text, "utf8").digest("hex");
}

// The page's digest comes from crypto.subtle, which Node answers from its
// thread pool, so an allow's answer can take longer than clickButton's
// turns of the event loop on a busy machine. Wait for what the test expects,
// up to two seconds.
async function waitUntil(done: () => boolean) {
  await act(async () => {
    for (let waited = 0; !done() && waited < 2000; waited += 10) {
      await new Promise<void>((resolve) => setTimeout(resolve, 10));
    }
  });
}

test("answerRequest sends the digest of the shown text with an allow, and reads not_shown", async () => {
  const bodies: string[] = [];
  const fetchFn: Fetch = async (_input, init) => {
    bodies.push(String(init?.body));
    return reply(200, { applied: true });
  };
  const shownText = "echo start && echo the rest of it \u00e9";
  assert.deepEqual(await answerRequest(fetchFn, "d1", "r2", "allow", shownText), { ok: true });
  assert.deepEqual(await answerRequest(fetchFn, "d1", "r2", "deny", shownText), { ok: true });
  assert.deepEqual(
    bodies.map((b) => JSON.parse(b)),
    [{ answer: "allow", shown_sha256: sha256(shownText) }, { answer: "deny" }],
  );
  assert.deepEqual(await answerRequest(async () => reply(409, { applied: false, reason: "not_shown" }), "d1", "r2", "allow", "x"), {
    ok: false,
    reason: "not_shown",
  });
});

test("Allow once on a shortened card sends the digest of the whole text it showed", async () => {
  const asked: string[] = [];
  const fetchFn: Fetch = async (input, init) => {
    asked.push(`${init?.method} ${input} ${String(init?.body)}`);
    return reply(200, { applied: true });
  };
  const { container, root } = await render(<PermissionCard taskId="d1" card={long} fetchFn={fetchFn} onAnswered={() => {}} />);
  await clickButton(container, "Show all");
  await clickButton(container, "Allow once");
  await waitUntil(() => asked.length > 0);
  assert.deepEqual(asked, [
    `POST /api/tasks/d1/requests/r2 {"answer":"allow","shown_sha256":"${sha256(long.full_text ?? "")}"}`,
  ]);
  await act(() => root.unmount());
});

test("an allow bunki refuses as not shown says so, keeps the card and shortens it again", async () => {
  let answered = 0;
  const { container, root } = await render(
    <PermissionCard
      taskId="d1"
      card={long}
      fetchFn={async () => reply(409, { applied: false, reason: "not_shown" })}
      onAnswered={() => answered++}
    />,
  );
  await clickButton(container, "Show all");
  await clickButton(container, "Allow once");
  await waitUntil(() => container.textContent.includes(NOT_SHOWN));
  assert.ok(container.textContent.includes(NOT_SHOWN), container.textContent);
  assert.ok(!container.textContent.includes(ENDED), container.textContent);
  assert.ok(container.textContent.includes("(shortened)"), container.textContent);
  assert.equal(button(container, "Allow once")?.hasAttribute("disabled"), true);
  assert.equal(answered, 0);
  await act(() => root.unmount());
});
