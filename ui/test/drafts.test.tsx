// A session's unsent text outlives its conversation view: the person opens
// another session or Overview and comes back, or an answer arrives after they
// left. The whole page is rendered into the fake DOM (see dom.ts) against a
// fake core whose answers a test can hold up.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { App, POLL_MS } from "../src/App";
import { MAY_HAVE_ARRIVED } from "../src/MessageBox";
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

let made = 0;

// message is a held message with an id of its own, as each has in bunki-core.
function message(state: Held["state"], text: string, over: Partial<Held> = {}): Held {
  made++;
  return { id: `m${made}`, state, text, declined: [], created: "2026-12-01T10:00:00Z", ...over };
}

// Core lists two sessions at their turn, a and b, keeps the messages a test
// holds for each and answers the page's sends. It lists a session's first
// message, so a test holds the handed-back one before one that waits beside
// it. A request that names a message takes out that one or finds nothing; one
// that names none takes the first. A test holds up the answer to a take-out
// or a send by setting takeOut or send to a promise; the core has done what
// was asked by then, as bunki-core has. missing is the answer to a take-out
// that finds nothing.
class Core {
  held = new Map<string, Held[]>();
  asked: string[] = [];
  missing = 404;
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
      const named = url.searchParams.get("message");
      this.asked.push(`${id}: ${named}`);
      const taken = this.held.get(id)?.find((h) => named === null || h.id === named);
      if (taken === undefined) {
        return reply(this.missing, {});
      }
      this.held.set(id, this.left(id, taken));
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

  hold(id: string, ...messages: Held[]) {
    this.held.set(id, [...(this.held.get(id) ?? []), ...messages]);
  }

  // left are the session's messages, without one that's taken out.
  left(id: string, taken?: Held): Held[] {
    return (this.held.get(id) ?? []).filter((h) => h !== taken);
  }

  private list(): TaskListDoc {
    const tasks = ["a", "b"].map((id): TaskEntry => {
      const held = this.left(id)[0];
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

// poll lets the page's next timed read of the list happen.
async function poll(t: TestContext): Promise<void> {
  await act(async () => t.mock.timers.tick(POLL_MS));
  await settle();
}

// warnings counts how often the open box shows the handed-back warning.
function warnings(root: FakeElement): number {
  return form(root).textContent.split(HANDED_BACK).length - 1;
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

// heard is what a screen reader hears of a send on its way.
function heard(root: FakeElement): string | undefined {
  return elements(form(root)).find((e) => e.hasClass("only-heard"))?.textContent;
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
  core.hold("a", message("returned", "heron", { reason: "unreadable", sentence: HANDED_BACK }));
  const late = heldUp();
  core.takeOut = late.until;
  await withPage(t, core, async (root) => {
    await open(root, "a");
    assert.deepEqual(core.left("a"), [], "bunki-core has let the message go");
    await open(root, "b");
    await late.answer();
    assert.equal(boxText(root), "", "the open box took another session's message");
    assert.ok(!root.textContent.includes(HANDED_BACK), "the open box shows another session's warning");
    await open(root, "a");
    assert.equal(boxText(root), "heron");
    assert.ok(form(root).textContent.includes(HANDED_BACK));
  });
});

test("a message handed back while another session is open goes into its own session's box once, with its warning", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    await open(root, "a");
    await type(root, "wren");
    await open(root, "b");
    const back = message("returned", "heron", { reason: "unreadable", sentence: HANDED_BACK });
    const waits = message("waiting", "kestrel");
    core.hold("a", back, waits);
    await poll(t);
    assert.equal(boxText(root), "", "the open box took another session's message");
    assert.equal(warnings(root), 0, "the open box shows another session's warning");
    assert.deepEqual(core.left("a"), [back, waits], "the message left bunki before its session was open");

    await open(root, "a");
    const once = () => {
      assert.equal(boxText(root), "wren\n\nheron");
      assert.equal(warnings(root), 1);
    };
    once();
    await poll(t);
    once();
    await open(root, "b");
    assert.equal(boxText(root), "");
    await open(root, "a");
    once();
    assert.deepEqual(core.asked, [`a: ${back.id}`]);
    assert.deepEqual(core.left("a"), [waits], "the waiting message was taken out too");
  });
});

// The box's memory of the messages it has dealt with goes with it, so a
// session opened again before the answer is in asks for the same one again.
// bunki-core has let it go by then, so the second request finds nothing, or
// fails some other way.
for (const [name, missing] of [
  ["finds nothing", 404],
  ["fails", 500],
] as const) {
  test(`a session opened again while a handed-back message is on its way gets it once, when the second request ${name}`, async (t) => {
    const core = new Core();
    const back = message("returned", "heron", { reason: "unreadable", sentence: HANDED_BACK });
    const waits = message("waiting", "kestrel");
    core.hold("a", back, waits);
    core.missing = missing;
    const late = heldUp();
    core.takeOut = late.until;
    await withPage(t, core, async (root) => {
      await open(root, "a");
      assert.deepEqual(core.left("a"), [waits], "bunki-core has let the message go");
      await open(root, "b");
      await open(root, "a");
      assert.deepEqual(core.asked, [`a: ${back.id}`, `a: ${back.id}`], "the box opened again asks for the same message");
      assert.equal(boxText(root), "", "nothing is in the box before the answer");
      const notices = () => elements(form(root)).filter((e) => e.hasClass("notice"));
      assert.equal(notices().length, 0, "the second request left a notice");

      await late.answer();
      const once = () => {
        assert.equal(boxText(root), "heron");
        assert.equal(warnings(root), 1);
        assert.equal(notices().length, 1, "something besides the warning shows");
      };
      once();
      await poll(t);
      once();
      await open(root, "b");
      assert.equal(boxText(root), "");
      assert.equal(warnings(root), 0);
      await open(root, "a");
      once();
      assert.deepEqual(core.left("a"), [waits], "the second request took the waiting message");
    });
  });
}

test("a withdrawn message whose answer comes after the person left goes into its own session's text", async (t) => {
  const core = new Core();
  core.hold("a", message("waiting", "heron"));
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
    assert.equal(heard(root), "", "nothing is on its way");
  });
});

test("handed-back text comes back with its warning, also once another message was delivered", async (t) => {
  const core = new Core();
  core.hold("a", message("returned", "heron", { reason: "unreadable", sentence: HANDED_BACK }));
  await withPage(t, core, async (root) => {
    await open(root, "a");
    assert.equal(boxText(root), "heron");
    assert.ok(form(root).textContent.includes(HANDED_BACK));
    await open(root, "b");
    assert.ok(!form(root).textContent.includes(HANDED_BACK));

    core.hold("a", message("delivered", "kestrel"));
    await poll(t);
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
    assert.equal(heard(root), "Sending");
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
    core.hold("a", message("returned", "kestrel", { reason: "unreadable", sentence: HANDED_BACK }));
    await poll(t);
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
      core.hold("a", message("returned", "kestrel", { reason: "unreadable", sentence: HANDED_BACK }));
      await poll(t);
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
    core.hold("a", message("returned", "kestrel", { created: "2026-12-01T11:00:00Z", reason: "unreadable", sentence: HANDED_BACK }));
    await poll(t);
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

// MAYBE is a refusal that leaves it open whether the message arrived.
const MAYBE = { result: "refused", reason: "wake-unconfirmed", sentence: "It may have arrived.", detail: "", may_have_arrived: true };
const LATER = { result: "refused", reason: "busy", sentence: "niwa turned this down.", detail: "" };

// shows counts how often the open box shows text.
function shows(root: FakeElement, text: string): number {
  return form(root).textContent.split(text).length - 1;
}

test("a text sent again and refused for another reason keeps the warning that it may have arrived, above the new one", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    await open(root, "a");
    await type(root, "heron");
    core.sendAnswer = MAYBE;
    await send(root);
    core.sendAnswer = LATER;
    await send(root);
    const text = form(root).textContent;
    assert.ok(text.includes(`${MAY_HAVE_ARRIVED}\n${LATER.sentence}\n\n${MAYBE.sentence}`), text);

    // A refusal that says the message wasn't sent goes with the next try.
    await send(root);
    assert.equal(shows(root, LATER.sentence), 1);
    assert.equal(shows(root, MAYBE.sentence), 1);

    // The same answer twice shows once.
    core.sendAnswer = MAYBE;
    await send(root);
    assert.equal(shows(root, MAYBE.sentence), 1);
    assert.equal(shows(root, LATER.sentence), 0);

    core.sendAnswer = { result: "delivered" };
    await send(root);
    assert.equal(shows(root, MAYBE.sentence), 0, "a delivery ends the warning");
  });
});

test("an answer nobody could read keeps its warning when the text is sent again and refused", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    await open(root, "a");
    await type(root, "heron");
    core.sendAnswer = { result: "unreadable" };
    await send(root);
    core.sendAnswer = LATER;
    await send(root);
    assert.equal(shows(root, "bunki couldn't read niwa's answer."), 1);
    assert.equal(shows(root, LATER.sentence), 1);
  });
});

test("a message handed back that may have arrived keeps its warning when it's sent again and refused", async (t) => {
  const core = new Core();
  core.sendAnswer = LATER;
  core.hold("a", message("returned", "kestrel", { reason: "unreadable", sentence: HANDED_BACK, may_have_arrived: true }));
  await withPage(t, core, async (root) => {
    await open(root, "a");
    assert.equal(boxText(root), "kestrel");
    await send(root);
    assert.equal(warnings(root), 1);
    assert.equal(shows(root, LATER.sentence), 1);

    await type(root, "");
    assert.equal(warnings(root), 0, "emptying the box drops it");
  });
});

// holdAfterMaybe sends a text that may have arrived again, and has it held.
async function holdAfterMaybe(t: TestContext, core: Core, root: FakeElement): Promise<void> {
  await open(root, "a");
  await type(root, "heron");
  core.sendAnswer = MAYBE;
  await send(root);
  core.sendAnswer = { result: "held" };
  await send(root);
  core.hold("a", message("waiting", "heron"));
  await poll(t);
  assert.equal(boxText(root), "");
  assert.equal(shows(root, MAYBE.sentence), 0, "the warning left the box with the text");
}

test("a short line that a text may have arrived stands first, over a long newer refusal and the whole warning", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    await open(root, "a");
    await type(root, "heron");
    core.sendAnswer = MAYBE;
    await send(root);
    core.sendAnswer = { ...LATER, detail: "exit status 1: ".repeat(100) };
    await send(root);
    const cut = elements(form(root)).find((e) => e.hasClass("cut-text"));
    assert.ok(cut !== undefined, "the notices share one text");
    const said = cut.textContent;
    assert.ok(said.startsWith(`${MAY_HAVE_ARRIVED}\n${LATER.sentence}\nexit status 1: `), said.slice(0, 200));
    assert.ok(said.endsWith(`\n\n${MAYBE.sentence}`), said.slice(-200));
  });
});

test("a text that may have arrived, held and then refused, comes back with both warnings", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    await holdAfterMaybe(t, core, root);
    // The person is elsewhere while niwa refuses it.
    await open(root, "b");
    core.held.set("a", [message("returned", "heron", { reason: "stop-failed", sentence: LATER.sentence })]);
    await poll(t);
    await open(root, "a");
    assert.equal(boxText(root), "heron");
    const text = form(root).textContent;
    assert.ok(text.includes(`${MAY_HAVE_ARRIVED}\n${LATER.sentence}\n\n${MAYBE.sentence}`), text);
  });
});

test("a held text that comes back with the warning it left with shows it once", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    await holdAfterMaybe(t, core, root);
    core.held.set("a", [message("returned", "heron", { reason: MAYBE.reason, sentence: MAYBE.sentence, may_have_arrived: true })]);
    await poll(t);
    assert.equal(boxText(root), "heron");
    assert.equal(shows(root, MAYBE.sentence), 1);
  });
});

test("a text that may have arrived, held and withdrawn, comes back with its warning", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    await holdAfterMaybe(t, core, root);
    await dispatch(
      elements(root).find((e) => e.localName === "button" && e.textContent === "Withdraw"),
      new FakeEvent("click"),
    );
    assert.equal(boxText(root), "heron");
    assert.equal(shows(root, MAYBE.sentence), 1);
  });
});

test("the delivery of a held text ends the warning it left with", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    await holdAfterMaybe(t, core, root);
    core.held.set("a", [message("delivered", "heron")]);
    await poll(t);
    core.held.set("a", [message("returned", "kestrel", { reason: "stop-failed", sentence: LATER.sentence })]);
    await poll(t);
    assert.equal(boxText(root), "kestrel");
    assert.equal(shows(root, LATER.sentence), 1);
    assert.equal(shows(root, MAYBE.sentence), 0);
  });
});

// withdraw presses Withdraw on the open session's held message.
async function withdraw(root: FakeElement): Promise<void> {
  await dispatch(
    elements(root).find((e) => e.localName === "button" && e.textContent === "Withdraw"),
    new FakeEvent("click"),
  );
}

test("a message refused while another is held leaves that one's warning with it", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    await open(root, "a");
    await type(root, "heron");
    core.sendAnswer = MAYBE;
    await send(root);
    // An earlier message is refused just before heron is held beside it.
    core.hold("a", message("returned", "kestrel", { reason: "stop-failed", sentence: LATER.sentence }), message("waiting", "heron"));
    core.sendAnswer = { result: "held" };
    await send(root);
    await poll(t);
    assert.equal(boxText(root), "kestrel");
    assert.equal(shows(root, LATER.sentence), 1);
    assert.equal(shows(root, MAYBE.sentence), 0, "the warning is about heron");

    await type(root, "");
    await poll(t);
    await withdraw(root);
    assert.equal(boxText(root), "heron");
    assert.equal(shows(root, MAYBE.sentence), 1);
  });
});

test("a held text the page didn't see delivered doesn't leave its warning to the next one", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    await holdAfterMaybe(t, core, root);
    // heron was delivered, and what was added meanwhile now waits.
    core.held.set("a", [message("waiting", "kestrel")]);
    await poll(t);
    await withdraw(root);
    assert.equal(boxText(root), "kestrel");
    assert.equal(shows(root, MAYBE.sentence), 0);
  });
});

test("the delivery of one held message leaves another's warning with it", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    await holdAfterMaybe(t, core, root);
    // A list read before heron was held can show an earlier delivery late.
    core.held.set("a", [message("delivered", "kestrel"), message("waiting", "heron")]);
    await poll(t);
    await poll(t);
    await withdraw(root);
    assert.equal(boxText(root), "heron");
    assert.equal(shows(root, MAYBE.sentence), 1);
  });
});

test("a held text that comes back joined to others brings its warning", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    await holdAfterMaybe(t, core, root);
    core.held.set("a", [message("waiting", "kestrel\n\nheron\n\ngrey heron")]);
    await poll(t);
    await withdraw(root);
    assert.equal(boxText(root), "kestrel\n\nheron\n\ngrey heron");
    assert.equal(shows(root, MAYBE.sentence), 1);
  });
});

test("a held text whose words another only contains doesn't pass its warning on", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    await holdAfterMaybe(t, core, root);
    core.held.set("a", [message("waiting", "grey heron")]);
    await poll(t);
    await withdraw(root);
    assert.equal(boxText(root), "grey heron");
    assert.equal(shows(root, MAYBE.sentence), 0);
  });
});

test("a refusal without an explanation draws no empty paragraph", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    await open(root, "a");
    const paragraphs = () => elements(form(root)).filter((e) => e.localName === "p").map((e) => e.textContent);
    await type(root, "heron");
    core.sendAnswer = LATER;
    await send(root);
    assert.deepEqual(paragraphs(), [LATER.sentence]);
    core.sendAnswer = { ...LATER, detail: "the worker is busy" };
    await send(root);
    assert.deepEqual(paragraphs(), [LATER.sentence, "the worker is busy"]);
  });
});
