// A session's unsent text outlives its conversation view: the person opens
// another session or Overview and comes back, or an answer arrives after they
// left. The whole page is rendered into the fake DOM (see dom.ts) against a
// fake core whose answers a test can hold up.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { App, POLL_MS } from "../src/App";
import type { Held, TaskEntry, TaskList as TaskListDoc } from "../src/types";
import { elements, FakeEvent, installDom, type FakeElement } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
Reflect.set(dom.document, "oninput", null);
const { createRoot } = await import("react-dom/client");

const HANDED_BACK = "bunki couldn't read niwa's answer. Check the conversation before sending it again.";

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

function message(state: Held["state"], text: string, over: Partial<Held> = {}): Held {
  return { state, text, declined: [], created: "2026-12-01T10:00:00Z", ...over };
}

// Core lists two sessions at their turn, a and b, keeps at most one held
// message for each and answers the page's sends. A test holds up the answer
// to a take-out or a send by setting takeOut or send to a promise; the core
// has done what was asked by then, as bunki-core has.
class Core {
  held = new Map<string, Held>();
  sent: string[] = [];
  takeOut: Promise<void> | null = null;
  send: Promise<void> | null = null;
  sendAnswer: unknown = { result: "delivered" };

  readonly fetch: Fetch = async (input, init) => {
    const method = init?.method ?? "GET";
    const url = new URL(String(input), "http://bunki");
    const id = /^\/api\/tasks\/([ab])\//.exec(url.pathname)?.[1] ?? "";
    if (method === "GET" && url.pathname === "/api/tasks") {
      return reply(200, this.list());
    }
    if (method === "GET" && url.pathname.endsWith("/conversation")) {
      return reply(200, { schema: "bunki.conversation/v1", task: { id, name: id }, status: "ok", items: [] });
    }
    if (method === "DELETE" && url.pathname.endsWith("/held")) {
      const taken = this.held.get(id);
      if (taken === undefined) {
        return reply(404, {});
      }
      this.held.delete(id);
      await this.takeOut;
      return reply(200, { text: taken.state === "delivered" ? "" : taken.text });
    }
    if (method === "POST" && url.pathname.endsWith("/messages")) {
      this.sent.push(`${id}: ${(JSON.parse(String(init?.body)) as { text: string }).text}`);
      await this.send;
      return reply(200, this.sendAnswer);
    }
    return reply(404, {});
  };

  private list(): TaskListDoc {
    const tasks = ["a", "b"].map((id): TaskEntry => {
      const held = this.held.get(id);
      return { id, name: id, created: null, agent: "claude", workspace_root: "/work/ws", mark: "your_turn", ...(held === undefined ? {} : { held }) };
    });
    return { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks };
  }
}

// heldUp is a promise and the call that lets it go.
function heldUp(): { until: Promise<void>; answer: () => Promise<void> } {
  let release = () => {};
  const until = new Promise<void>((resolve) => {
    release = resolve;
  });
  return {
    until,
    answer: async () => {
      release();
      await settle();
    },
  };
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

async function withPage(t: TestContext, core: Core, body: (root: FakeElement) => Promise<void>): Promise<void> {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => root.render(<App fetchFn={withNeeds(core.fetch)} />));
  await settle();
  try {
    await body(container);
  } finally {
    await act(async () => root.unmount());
    container.remove();
  }
}

async function dispatch(el: FakeElement | undefined, event: FakeEvent): Promise<void> {
  assert.ok(el, "the control is there");
  await act(async () => {
    el.dispatchEvent(event);
  });
  await settle();
}

async function open(root: FakeElement, id: string): Promise<void> {
  const row = elements(root).find(
    (e) => e.localName === "button" && e.hasClass("task") && elements(e).some((c) => c.hasClass("task-name") && c.textContent === id),
  );
  await dispatch(row, new FakeEvent("click"));
}

async function goHome(root: FakeElement): Promise<void> {
  await dispatch(
    elements(root).find((e) => e.hasClass("wordmark")),
    new FakeEvent("click"),
  );
  assert.equal(box(root), undefined, "no session is open");
}

function box(root: FakeElement): FakeElement | undefined {
  return elements(root).find((e) => e.getAttribute("id") === "message-text");
}

// boxText is what the open session's box holds; the tests' textarea has no
// value until one is set.
function boxText(root: FakeElement): unknown {
  const el = box(root);
  assert.ok(el, "a session is open");
  return Reflect.get(el, "value") ?? "";
}

async function type(root: FakeElement, text: string): Promise<void> {
  const el = box(root);
  assert.ok(el, "a session is open");
  Reflect.set(el, "value", text);
  await dispatch(el, new FakeEvent("input"));
}

function form(root: FakeElement): FakeElement {
  const el = elements(root).find((e) => e.localName === "form" && e.hasClass("message-box"));
  assert.ok(el, "the message box is there");
  return el;
}

async function send(root: FakeElement): Promise<void> {
  await dispatch(form(root), new FakeEvent("submit"));
}

function sendButton(root: FakeElement): FakeElement {
  const el = elements(form(root)).find((e) => e.localName === "button" && e.getAttribute("type") === "submit");
  assert.ok(el, "Send is there");
  return el;
}

test("a session's unsent text is still in its box after the person opens another session and comes back", async (t) => {
  await withPage(t, new Core(), async (root) => {
    await open(root, "a");
    await type(root, "heron");
    await open(root, "b");
    assert.equal(boxText(root), "", "b's box has its own text");
    await type(root, "kestrel");
    await open(root, "a");
    assert.equal(boxText(root), "heron", "the text is lost when the person opens another session");
    await open(root, "b");
    assert.equal(boxText(root), "kestrel");
  });
});

test("a session's unsent text is still in its box after Overview", async (t) => {
  await withPage(t, new Core(), async (root) => {
    await open(root, "a");
    await type(root, "heron");
    await goHome(root);
    await open(root, "a");
    assert.equal(boxText(root), "heron");
  });
});

test("a handed-back message whose answer comes after the person left goes into its own session's text", async (t) => {
  const core = new Core();
  core.held.set("a", message("returned", "heron", { reason: "unreadable", sentence: HANDED_BACK }));
  const late = heldUp();
  core.takeOut = late.until;
  await withPage(t, core, async (root) => {
    await open(root, "a");
    assert.equal(core.held.size, 0, "bunki-core has let the message go");
    await open(root, "b");
    await late.answer();
    assert.equal(boxText(root), "", "the open box took another session's message");
    assert.ok(!root.textContent.includes(HANDED_BACK), "the open box shows another session's warning");
    await open(root, "a");
    assert.equal(boxText(root), "heron");
    assert.ok(form(root).textContent.includes(HANDED_BACK));
  });
});

test("a withdrawn message whose answer comes after the person left goes into its own session's text", async (t) => {
  const core = new Core();
  core.held.set("a", message("waiting", "heron"));
  const late = heldUp();
  core.takeOut = late.until;
  await withPage(t, core, async (root) => {
    await open(root, "a");
    await type(root, "kestrel");
    await dispatch(
      elements(root).find((e) => e.localName === "button" && e.textContent === "Withdraw"),
      new FakeEvent("click"),
    );
    await open(root, "b");
    await late.answer();
    assert.equal(boxText(root), "", "the open box took another session's message");
    await open(root, "a");
    assert.equal(boxText(root), "kestrel\n\nheron");
  });
});

test("sending clears only its own session's text, whenever its answer comes", async (t) => {
  const core = new Core();
  const late = heldUp();
  core.send = late.until;
  await withPage(t, core, async (root) => {
    await open(root, "b");
    await type(root, "heron");
    await open(root, "a");
    await type(root, "heron");
    await send(root);
    await open(root, "b");
    await late.answer();
    assert.deepEqual(core.sent, ["a: heron"]);
    assert.equal(boxText(root), "heron", "a's answer cleared b's text");
    await open(root, "a");
    assert.equal(boxText(root), "");
    assert.equal(sendButton(root).textContent, "Send");
  });
});

test("handed-back text comes back with its warning, also once another message was delivered", async (t) => {
  const core = new Core();
  core.held.set("a", message("returned", "heron", { reason: "unreadable", sentence: HANDED_BACK }));
  await withPage(t, core, async (root) => {
    await open(root, "a");
    assert.equal(boxText(root), "heron");
    assert.ok(form(root).textContent.includes(HANDED_BACK));
    await open(root, "b");
    assert.ok(!form(root).textContent.includes(HANDED_BACK));

    core.held.set("a", message("delivered", "kestrel"));
    await act(async () => t.mock.timers.tick(POLL_MS));
    await settle();
    await open(root, "a");
    assert.equal(boxText(root), "heron");
    assert.ok(form(root).textContent.includes("Sent: kestrel"));
    assert.ok(form(root).textContent.includes(HANDED_BACK), "the delivered notice took the warning's place");
    await goHome(root);
    await open(root, "a");
    assert.equal(boxText(root), "heron");
    assert.ok(form(root).textContent.includes(HANDED_BACK), "the text came back without its warning");

    // The warning is the text's: it goes with it, and doesn't come back.
    await type(root, "");
    assert.ok(!form(root).textContent.includes(HANDED_BACK));
    await goHome(root);
    await open(root, "a");
    assert.ok(!form(root).textContent.includes(HANDED_BACK));
  });
});

test("a session opened again while its send is on its way doesn't offer the text to be sent again", async (t) => {
  const core = new Core();
  const late = heldUp();
  core.send = late.until;
  core.sendAnswer = { result: "refused", reason: "busy", sentence: "niwa turned this down.", detail: "" };
  await withPage(t, core, async (root) => {
    await open(root, "a");
    await type(root, "heron");
    await send(root);
    await open(root, "b");
    await type(root, "kestrel");
    assert.equal(sendButton(root).hasAttribute("disabled"), false, "b's text can be sent meanwhile");
    await open(root, "a");
    assert.equal(sendButton(root).hasAttribute("disabled"), true);
    assert.equal(sendButton(root).textContent, "Sending...");
    await send(root);
    assert.deepEqual(core.sent, ["a: heron"], "the same text was sent twice");

    // Refused, it's the person's again, with niwa's sentence beside it.
    await late.answer();
    assert.equal(boxText(root), "heron");
    assert.equal(sendButton(root).hasAttribute("disabled"), false);
    assert.ok(form(root).textContent.includes("niwa turned this down."));
  });
});

test("a message taken back during a send stays once the sent text is delivered, with its own warning", async (t) => {
  const core = new Core();
  const late = heldUp();
  core.send = late.until;
  await withPage(t, core, async (root) => {
    await open(root, "a");
    await type(root, "heron");
    await send(root);
    core.held.set("a", message("returned", "kestrel", { reason: "unreadable", sentence: HANDED_BACK }));
    await act(async () => t.mock.timers.tick(POLL_MS));
    await settle();
    assert.equal(boxText(root), "heron\n\nkestrel");
    await late.answer();
    assert.equal(boxText(root), "kestrel", "the delivered text is offered to be sent again");
    assert.ok(form(root).textContent.includes(HANDED_BACK));
    assert.equal(sendButton(root).hasAttribute("disabled"), false);
  });
});

test("two texts in one box each keep their warning, whichever came first", async (t) => {
  const core = new Core();
  core.sendAnswer = { result: "refused", reason: "busy", sentence: "niwa turned this down.", detail: "" };
  await withPage(t, core, async (root) => {
    const handBack = async () => {
      core.held.set("a", message("returned", "kestrel", { reason: "unreadable", sentence: HANDED_BACK }));
      await act(async () => t.mock.timers.tick(POLL_MS));
      await settle();
    };
    const bothShow = () => {
      assert.ok(form(root).textContent.includes("niwa turned this down."));
      assert.ok(form(root).textContent.includes(HANDED_BACK));
    };
    await open(root, "a");
    await type(root, "heron");
    await send(root);
    await handBack();
    assert.equal(boxText(root), "heron\n\nkestrel");
    bothShow();
    await open(root, "b");
    await open(root, "a");
    bothShow();

    // The other way round: the message comes back while the send runs.
    await type(root, "heron");
    const late = heldUp();
    core.send = late.until;
    await send(root);
    core.held.set("a", message("returned", "kestrel", { created: "2026-12-01T11:00:00Z", reason: "unreadable", sentence: HANDED_BACK }));
    await act(async () => t.mock.timers.tick(POLL_MS));
    await settle();
    await late.answer();
    assert.equal(boxText(root), "heron\n\nkestrel");
    bothShow();
  });
});

test("a refused send whose text was cleared meanwhile leaves no warning behind", async (t) => {
  const core = new Core();
  const late = heldUp();
  core.send = late.until;
  core.sendAnswer = { result: "refused", reason: "busy", sentence: "niwa turned this down.", detail: "" };
  await withPage(t, core, async (root) => {
    await open(root, "a");
    await type(root, "heron");
    await send(root);
    await type(root, "");
    await late.answer();
    assert.ok(form(root).textContent.includes("niwa turned this down."), "the person who sent it is told");
    await goHome(root);
    await open(root, "a");
    assert.equal(boxText(root), "");
    assert.ok(!form(root).textContent.includes("niwa turned this down."));
  });
});
