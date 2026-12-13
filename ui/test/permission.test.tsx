// Permission requests: the card a held request shows in the conversation,
// with Allow once and Deny, and the answer it posts.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { answerRequest, type Fetch } from "../src/api";
import { Conversation } from "../src/Conversation";
import { PermissionCard } from "../src/PermissionCard";
import type { Card, Conversation as ConversationDoc } from "../src/types";
import { elements, FakeEvent, installDom, type FakeElement } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
const { createRoot } = await import("react-dom/client");

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

const card: Card = { id: "r1", tool: "Bash", text: "rm -rf build && <make> release", shortened: false, raised_at: "2026-12-01T10:00:00Z" };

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
