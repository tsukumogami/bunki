// Permission requests: the card a held request shows in the conversation,
// with Allow once and Deny, and the answer it posts.
import { strict as assert } from "node:assert";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { act } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { answerRequest, type Fetch } from "../src/api";
import { Conversation } from "../src/Conversation";
import { ENDED, NOT_DELIVERED, NOT_SHOWN, PermissionCard } from "../src/PermissionCard";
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
  assert.ok(html.includes("Asks to use Bash"), html);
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
  assert.ok(container.textContent.includes("This request has already ended."), container.textContent);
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
  assert.ok(container.textContent.includes("All of the text is shown."), container.textContent);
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

test("Show all leaves its line in place at its height, so neither button comes up under the pointer", async () => {
  // A narrow window with one character left: the line under the text wraps,
  // and Show all stands on its last row. Were the line to go, or to get
  // shorter, Allow once and Deny would move up to where Show all was, and only
  // CardPlace would stand between them and the second click of a double click.
  // The page here lays nothing out; the installed app's test clicks twice in a
  // real window and measures where the buttons stand.
  const asked: string[] = [];
  const fetchFn: Fetch = async (input, init) => {
    asked.push(`${init?.method} ${input}`);
    return reply(200, { applied: true });
  };
  const c: Card = { ...long, text: "ab", full_text: "abc" };
  const { container, root } = await render(<PermissionCard taskId="d1" card={c} fetchFn={fetchFn} onAnswered={() => {}} />);
  const line = () => elements(container).find((e) => e.hasClass("shortened"));
  const offer = () => elements(container).find((e) => e.hasClass("offer")) ?? line();
  const before = offer();
  const words = before?.textContent;
  assert.ok(before && words?.includes("(shortened)"), words);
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

test("an ended permission request is one line saying how it ended", () => {
  const cases: [PermissionOutcome, string][] = [
    ["allowed", "Allowed Bash: make &lt;all&gt;"],
    ["denied", "Denied Bash: make &lt;all&gt;"],
    ["ended_in_session", "Bash request answered or ended in the session: make &lt;all&gt;"],
    ["declined", "Bash request declined by your message: make &lt;all&gt;"],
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
    assert.ok(html.includes(`<li data-item="p1" class="permission-line">${sentence} <time dateTime="2026-12-01T10:05:00Z">`), html);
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
