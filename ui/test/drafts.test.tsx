// A session's unsent text outlives its conversation view: the person opens
// another session or Overview and comes back, or an answer arrives after they
// left. The whole page is rendered into the fake DOM (see dom.ts) against a
// fake core whose answers a test can hold up.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test, type TestContext } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { App, POLL_MS, SESSION_GONE } from "../src/App";
import { Drafts } from "../src/drafts";
import { MAY_HAVE_ARRIVED, MessageBox } from "../src/MessageBox";
import type { Held, TaskEntry, TaskList as TaskListDoc } from "../src/types";
import { elements, FakeEvent, installDom, type FakeElement } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
Reflect.set(dom.document, "oninput", null);
// React asks for this before it passes a browser's composition events on.
Reflect.set(dom.window, "CompositionEvent", FakeEvent);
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
  marks: { [id: string]: TaskEntry["mark"] } = {};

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
      return { id, name: id, created: null, agent: "claude", workspace_root: "/work/ws", mark: this.marks[id] ?? "your_turn", ...(held === undefined ? {} : { held }) };
    });
    return { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks };
  }
}

// releases let go what a test holds up, once it's over.
const releases: (() => void)[] = [];

// heldUp is a promise and the call that lets it go.
function heldUp(): { until: Promise<void>; answer: () => Promise<void> } {
  let release = () => {};
  const until = new Promise<void>((resolve) => {
    release = resolve;
  });
  releases.push(release);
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

async function withPage(t: TestContext, core: Core, body: (root: FakeElement) => Promise<void>, onRefused?: () => void, apis: ("setInterval" | "setTimeout")[] = ["setInterval"]): Promise<void> {
  t.mock.timers.enable({ apis });
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => root.render(<App fetchFn={withNeeds(core.fetch)} {...(onRefused === undefined ? {} : { onRefused })} />));
  await settle();
  try {
    await body(container);
  } finally {
    // A send a failed test left unanswered would keep the file from ending.
    for (const release of releases.splice(0)) {
      release();
    }
    await settle();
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
    assert.equal(boxText(root), "kestrel");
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

test("after a refused send the text is back in front of what was typed since, with why, and nothing twice", async (t) => {
  const core = new Core();
  const late = heldUp();
  core.send = late.until;
  core.sendAnswer = { result: "refused", reason: "busy", sentence: "niwa turned this down.", detail: "" };
  await withPage(t, core, async (root) => {
    await open(root, "a");
    await type(root, "heron");
    await send(root);
    await type(root, "kestrel");
    await type(root, "");
    await type(root, "wren");
    await late.answer();
    assert.equal(boxText(root), "heron\n\nwren");
    assert.equal(shows(root, "niwa turned this down."), 1);
    await goHome(root);
    await open(root, "a");
    assert.equal(boxText(root), "heron\n\nwren");
    assert.equal(shows(root, "niwa turned this down."), 1);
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

// enter presses Enter in the open box.
async function enter(root: FakeElement): Promise<void> {
  await dispatch(box(root), new FakeEvent("keydown", { key: "Enter" }));
}

// pressedWith opens a unless it's open, sends text by Enter and leaves the answer out.
async function pressedWith(root: FakeElement, core: Core, text: string): Promise<() => Promise<void>> {
  const late = heldUp();
  core.send = late.until;
  if (box(root) === undefined) {
    await open(root, "a");
  }
  await type(root, text);
  await enter(root);
  return late.answer;
}

const ANSWERS = { sent: { result: "delivered" }, held: { result: "held" } };

test("at the press the box is empty, and a line comes that says what's being sent, until the answer", async (t) => {
  for (const [answer, after] of [[ANSWERS.sent, "Sent: heron"], [LATER, LATER.sentence]] as const) {
    const core = new Core();
    core.sendAnswer = answer;
    await withPage(t, core, async (root) => {
      const answered = await pressedWith(root, core, "heron");
      assert.equal(boxText(root), "");
      assert.equal(heard(root), "Sending");
      await pass(t, 500);
      assert.equal(shows(root, "Sending: heron"), 1);
      await type(root, "kestrel");
      assert.equal(shows(root, "Sending: heron"), 1);
      await answered();
      assert.equal(shows(root, "Sending: heron"), 0);
      assert.equal(shows(root, after), 1);
    }, undefined, CLOCK);
    t.mock.timers.reset();
  }
});

// Each is what the person does to the box while "heron" is on its way: the texts it
// holds one after the other.
const EDITS: [string, string[]][] = [
  ["the same words typed again", ["", "heron"]],
  ["more typed after a space", [" and a wren"]],
  ["more typed on a new line", ["\nwren"]],
  ["words put in front", ["wren", "grey wren"]],
  ["words put in the middle", ["grey wren", "grey little wren"]],
  ["a part deleted", ["grey wren", "wren"]],
  ["the sent text typed again with more", ["heron\n\nwren"]],
  ["everything deleted", ["wren", ""]],
  ["only a space", [" "]],
  ["only a line break", ["\n"]],
];

for (const [how, answer] of Object.entries(ANSWERS)) {
  for (const [what, texts] of EDITS) {
    test(`during a send, ${what}: the box keeps exactly that once the message is ${how}, and the next Enter sends only that`, async (t) => {
      const core = new Core();
      core.sendAnswer = answer;
      await withPage(t, core, async (root) => {
        const answered = await pressedWith(root, core, "heron");
        for (const text of texts) {
          await type(root, text);
        }
        const typed = texts.at(-1) ?? "";
        await answered();
        assert.equal(boxText(root), typed);
        await enter(root);
        assert.deepEqual(core.sent, typed.trim() === "" ? ["a: heron"] : ["a: heron", `a: ${typed}`]);
      });
    });
  }

  test(`a held message with the same words that comes back during a send stays in the box once the send is ${how}`, async (t) => {
    const core = new Core();
    core.sendAnswer = answer;
    await withPage(t, core, async (root) => {
      const answered = await pressedWith(root, core, "heron");
      await type(root, "wren");
      await type(root, "");
      core.hold("a", message("returned", "heron", { reason: "unreadable", sentence: HANDED_BACK }));
      await poll(t);
      await answered();
      assert.equal(boxText(root), "heron");
      assert.equal(warnings(root), 1);
    });
  });

  test(`what was typed during a send is kept through another session and back, and the message is ${how} meanwhile`, async (t) => {
    const core = new Core();
    core.sendAnswer = answer;
    await withPage(t, core, async (root) => {
      const answered = await pressedWith(root, core, "heron");
      await type(root, "wren");
      await open(root, "b");
      await type(root, "kestrel");
      await answered();
      assert.equal(boxText(root), "kestrel");
      await open(root, "a");
      assert.equal(boxText(root), "wren");
      await enter(root);
      assert.deepEqual(core.sent, ["a: heron", "a: wren"]);
    });
  });
}

for (const [what, texts] of EDITS) {
  test(`during a send, ${what}: a refusal puts the sent text in front of it`, async (t) => {
    const core = new Core();
    core.sendAnswer = LATER;
    await withPage(t, core, async (root) => {
      const answered = await pressedWith(root, core, "heron");
      for (const text of texts) {
        await type(root, text);
      }
      await answered();
      const typed = texts.at(-1) ?? "";
      assert.equal(boxText(root), typed.trim() === "" ? "heron" : `heron\n\n${typed}`);
      assert.equal(shows(root, LATER.sentence), 1);
    });
  });
}

test("a refusal that comes while another session is open changes only its own session's box", async (t) => {
  const core = new Core();
  core.sendAnswer = LATER;
  await withPage(t, core, async (root) => {
    const answered = await pressedWith(root, core, "heron");
    await type(root, "wren");
    await open(root, "b");
    await type(root, "kestrel");
    await answered();
    assert.equal(boxText(root), "kestrel");
    assert.equal(shows(root, LATER.sentence), 0);
    await open(root, "a");
    assert.equal(boxText(root), "heron\n\nwren");
    assert.equal(shows(root, LATER.sentence), 1);
  });
});

test("a send that needs a sign-in puts the text back in front of what was typed since", async (t) => {
  const core = new Core();
  const fetchFn = core.fetch;
  let refused = 0;
  Reflect.set(core, "fetch", async (input: Parameters<Fetch>[0], init: Parameters<Fetch>[1]) => {
    const r = await fetchFn(input, init);
    return init?.method === "POST" && String(input).endsWith("/messages") ? reply(403, { reason: "credential-refused" }) : r;
  });
  await withPage(t, core, async (root) => {
    const answered = await pressedWith(root, core, "heron");
    await type(root, "wren");
    await answered();
    assert.equal(boxText(root), "heron\n\nwren");
    assert.equal(sendButton(root).hasAttribute("disabled"), false);
  }, () => refused++);
  assert.ok(refused > 0, "the page asks for the link");
});

test("Enter twice sends once, and Enter during a send sends nothing and keeps the words", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    const late = heldUp();
    core.send = late.until;
    await open(root, "a");
    await type(root, "heron");
    // Both come before the page is drawn again.
    await act(async () => {
      box(root)?.dispatchEvent(new FakeEvent("keydown", { key: "Enter" }));
      box(root)?.dispatchEvent(new FakeEvent("keydown", { key: "Enter" }));
    });
    await settle();
    assert.deepEqual(core.sent, ["a: heron"]);
    await type(root, "wren");
    await enter(root);
    await send(root);
    assert.deepEqual(core.sent, ["a: heron"]);
    assert.equal(boxText(root), "wren");
    await late.answer();
    assert.equal(boxText(root), "wren");
  });
});

test("a send with the focus on the arrow puts it in the field, once", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    const late = heldUp();
    core.send = late.until;
    await open(root, "a");
    await type(root, "heron");
    let focused = 0;
    Reflect.set(box(root) ?? {}, "focus", () => focused++);
    dom.document.activeElement = sendButton(root);
    await send(root);
    assert.equal(focused, 1);
    await late.answer();
  });
});

test("a send leaves the focus where it is when that's outside the box", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    const late = heldUp();
    core.send = late.until;
    await open(root, "a");
    await type(root, "heron");
    let focused = 0;
    Reflect.set(box(root) ?? {}, "focus", () => focused++);
    const elsewhere = elements(root).find((e) => e.hasClass("wordmark"));
    assert.ok(elsewhere);
    dom.document.activeElement = elsewhere;
    await send(root);
    assert.deepEqual(core.sent, ["a: heron"]);
    assert.equal(focused, 0);
    await late.answer();
  });
});

// likeAField has the open box's caret go to the end when the page sets its text, as
// in a browser, and puts it from start to end.
function likeAField(root: FakeElement, start: number, end: number): FakeElement {
  const el = box(root);
  assert.ok(el, "a session is open");
  let value = String(boxText(root));
  Object.defineProperty(el, "value", {
    configurable: true,
    get: () => value,
    set: (v: string) => {
      if (v !== value) {
        value = v;
        el.setSelectionRange(v.length, v.length);
      }
    },
  });
  el.setSelectionRange(start, end, start === end ? "none" : "backward");
  return el;
}

for (const [what, start, end] of [["caret", 5, 5], ["selection", 5, 9]] as const) {
  test(`the ${what} stays with its words as a refused text comes back in front of them`, async (t) => {
    const core = new Core();
    core.sendAnswer = LATER;
    await withPage(t, core, async (root) => {
      const answered = await pressedWith(root, core, "heron");
      await type(root, "grey wren");
      const el = likeAField(root, start, end);
      core.hold("a", message("returned", "kestrel", { reason: "unreadable", sentence: HANDED_BACK }));
      await poll(t);
      await answered();
      const before = "heron\n\nkestrel\n\n".length;
      assert.equal(boxText(root), "heron\n\nkestrel\n\ngrey wren");
      assert.deepEqual([el.selectionStart, el.selectionEnd], [before + start, before + end]);
      assert.equal(el.selectionDirection, start === end ? "none" : "backward");
    });
  });
}

// handBack has the open session a's message text come back, as the next poll says.
async function handBack(t: TestContext, core: Core, text: string): Promise<void> {
  core.hold("a", message("returned", text, { reason: "unreadable", sentence: HANDED_BACK }));
  await poll(t);
}

for (const [how, answer, sent] of [["delivered", ANSWERS.sent, ""], ["refused", LATER, "heron\n\n"]] as const) {
  for (const [what, typed, after] of [["words typed meanwhile", "grey wren", "\n\ngrey wren"], ["nothing typed", "", ""]] as const) {
    test(`three messages handed back during a send that's ${how}, with ${what}, stand in the order they came back`, async (t) => {
      const core = new Core();
      core.sendAnswer = answer;
      await withPage(t, core, async (root) => {
        const answered = await pressedWith(root, core, "heron");
        if (typed !== "") {
          await type(root, typed);
        }
        await handBack(t, core, "kestrel");
        assert.equal(boxText(root), `kestrel${after}`);
        await handBack(t, core, "plover");
        assert.equal(boxText(root), `kestrel\n\nplover${after}`);
        await handBack(t, core, "dunnock");
        assert.equal(boxText(root), `kestrel\n\nplover\n\ndunnock${after}`);
        await answered();
        assert.equal(boxText(root), `${sent}kestrel\n\nplover\n\ndunnock${after}`);
      });
    });
  }
}

// The box holds "kestrel", a blank line and "grey wren", and "plover" comes in between.
const PUT = "plover\n\n".length;
for (const [where, from, to] of [
  ["the caret in the typed words moves with them", [14, 14], [14 + PUT, 14 + PUT]],
  ["the caret right before the typed words moves with them", [9, 9], [9 + PUT, 9 + PUT]],
  ["a selection in the typed words moves with them", [9, 13], [9 + PUT, 13 + PUT]],
  ["the caret in the first one stays there", [3, 3], [3, 3]],
  ["the caret at the end of the first one stays there", [7, 7], [7, 7]],
  ["a selection in the first one stays there", [0, 7], [0, 7]],
  ["a selection over both leaves the second one out", [3, 13], [9 + PUT, 13 + PUT]],
] as const) {
  test(`as a second message is handed back during a send, ${where}`, async (t) => {
    const core = new Core();
    core.sendAnswer = LATER;
    await withPage(t, core, async (root) => {
      const answered = await pressedWith(root, core, "heron");
      await type(root, "grey wren");
      await handBack(t, core, "kestrel");
      const el = likeAField(root, from[0], from[1]);
      await handBack(t, core, "plover");
      assert.equal(boxText(root), "kestrel\n\nplover\n\ngrey wren");
      assert.deepEqual([el.selectionStart, el.selectionEnd], to);
      await answered();
      const sent = "heron\n\n".length;
      assert.deepEqual([el.selectionStart, el.selectionEnd], [to[0] + sent, to[1] + sent]);
    });
  });
}

test("with nothing typed, the caret goes to the end of a second message handed back during a send", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    const answered = await pressedWith(root, core, "heron");
    await handBack(t, core, "kestrel");
    const el = likeAField(root, 7, 7);
    await handBack(t, core, "plover");
    const end = "kestrel\n\nplover".length;
    assert.deepEqual([el.selectionStart, el.selectionEnd], [end, end]);
    await answered();
  });
});

for (const [where, at, top] of [["the typed words", 14, 24 + 2 * 24], ["the first one", 3, 24]] as const) {
  test(`as a second message is handed back during a send, a field that scrolls keeps ${where} in place with the caret there`, async (t) => {
    const core = new Core();
    await withPage(t, core, async (root) => {
      const answered = await pressedWith(root, core, "heron");
      await type(root, "grey wren");
      await handBack(t, core, "kestrel");
      const el = likeAField(root, at, at);
      // Lines of 24 pixels.
      Object.defineProperty(el, "scrollHeight", { configurable: true, get: () => 24 * String(boxText(root)).split("\n").length });
      el.scrollTop = 24;
      await handBack(t, core, "plover");
      assert.equal(el.scrollTop, top);
      await answered();
    });
  });
}

for (const [where, at, to] of [["the typed words", 14, 14 + PUT], ["the first one", 3, 3]] as const) {
  test(`a second message and the refused text that waited for a composed letter leave the caret in ${where}`, async (t) => {
    const core = new Core();
    core.sendAnswer = LATER;
    await withPage(t, core, async (root) => {
      const answered = await pressedWith(root, core, "heron");
      await type(root, "grey wren");
      await handBack(t, core, "kestrel");
      const el = likeAField(root, at, at);
      await dispatch(box(root), new FakeEvent("compositionstart"));
      await answered();
      await handBack(t, core, "plover");
      assert.equal(boxText(root), "kestrel\n\ngrey wren");
      await dispatch(box(root), new FakeEvent("compositionend"));
      await moment();
      assert.equal(boxText(root), "heron\n\nkestrel\n\nplover\n\ngrey wren");
      const now = to + "heron\n\n".length;
      assert.deepEqual([el.selectionStart, el.selectionEnd], [now, now]);
    });
  });
}

for (const [what, held] of [
  ["changed", "kestrels\n\ngrey wren"],
  ["written on", "kestrel and\n\ngrey wren"],
  ["deleted", "grey wren"],
  ["moved to the end", "grey wren\n\nkestrel"],
] as const) {
  test(`a second message handed back during a send goes in front of everything once the first was ${what}`, async (t) => {
    const core = new Core();
    core.sendAnswer = LATER;
    await withPage(t, core, async (root) => {
      const answered = await pressedWith(root, core, "heron");
      await type(root, "grey wren");
      await handBack(t, core, "kestrel");
      await type(root, held);
      await handBack(t, core, "plover");
      assert.equal(boxText(root), `plover\n\n${held}`);
      // A third one goes after the second, which is as it came.
      await handBack(t, core, "dunnock");
      assert.equal(boxText(root), `plover\n\ndunnock\n\n${held}`);
      await answered();
      assert.equal(boxText(root), `heron\n\nplover\n\ndunnock\n\n${held}`);
    });
  });
}

test("a message handed back during a send goes in front of the same words as one handed back during the send before", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    const first = await pressedWith(root, core, "heron");
    await handBack(t, core, "kestrel");
    await first();
    const second = await pressedWith(root, core, "kestrel");
    await type(root, "kestrel\n\ngrey wren");
    await handBack(t, core, "plover");
    assert.equal(boxText(root), "plover\n\nkestrel\n\ngrey wren");
    await second();
  });
});

test("the caret is at the end of a refused text that comes back into an empty box", async (t) => {
  const core = new Core();
  core.sendAnswer = LATER;
  await withPage(t, core, async (root) => {
    const answered = await pressedWith(root, core, "heron");
    const el = likeAField(root, 0, 0);
    await answered();
    assert.equal(boxText(root), "heron");
    assert.deepEqual([el.selectionStart, el.selectionEnd], [5, 5]);
  });
});

// moment lets the box's own short wait after a composed letter pass.
async function moment(): Promise<void> {
  await act(async () => new Promise<void>((resolve) => setTimeout(resolve, 20)));
  await settle();
}

for (const [how, start, end] of [
  ["an input method", new FakeEvent("compositionstart"), [new FakeEvent("compositionend")]],
  ["a dead key", new FakeEvent("keydown", { key: "Dead" }), [new FakeEvent("keydown", { key: "e" }), new FakeEvent("keyup", { key: "e" })]],
  ["a dead key given up by leaving the field", new FakeEvent("keydown", { key: "Dead" }), [new FakeEvent("focusout")]],
] as const) {
  test(`while a letter is being composed with ${how} the texts that come back wait, and Enter sends nothing`, async (t) => {
    const core = new Core();
    core.sendAnswer = LATER;
    await withPage(t, core, async (root) => {
      const answered = await pressedWith(root, core, "heron");
      await type(root, "wren");
      await dispatch(box(root), start);
      await answered();
      await moment();
      assert.equal(boxText(root), "wren");
      await send(root);
      assert.deepEqual(core.sent, ["a: heron"]);
      core.hold("a", message("returned", "kestrel", { reason: "unreadable", sentence: HANDED_BACK }));
      await poll(t);
      assert.equal(boxText(root), "wren");
      for (const event of end) {
        await dispatch(box(root), event);
      }
      await moment();
      assert.equal(boxText(root), "heron\n\nkestrel\n\nwren");
      assert.equal(shows(root, LATER.sentence), 1);
      assert.equal(warnings(root), 1);
    });
  });
}

// The click on Withdraw takes the focus out of the field, so the letter is one begun
// after it, before the message is back.
for (const [how, start, end] of [
  ["an input method", new FakeEvent("compositionstart"), [new FakeEvent("compositionend")]],
  ["a dead key", new FakeEvent("keydown", { key: "Dead" }), [new FakeEvent("keydown", { key: "e" }), new FakeEvent("keyup", { key: "e" })]],
] as const) {
  test(`a withdrawn message that's back while a letter is being composed with ${how} waits for the letter`, async (t) => {
    const core = new Core();
    core.hold("a", message("waiting", "kestrel"));
    const late = heldUp();
    core.takeOut = late.until;
    await withPage(t, core, async (root) => {
      await open(root, "a");
      await type(root, "wren");
      const el = likeAField(root, 2, 2);
      await withdraw(root);
      await dispatch(box(root), start);
      await late.answer();
      await moment();
      assert.equal(boxText(root), "wren", "the letter was broken off");
      assert.deepEqual([el.selectionStart, el.selectionEnd], [2, 2]);
      for (const event of end) {
        await dispatch(box(root), event);
      }
      await moment();
      assert.equal(boxText(root), "wren\n\nkestrel");
      assert.deepEqual([el.selectionStart, el.selectionEnd], [2, 2]);
    });
  });
}

for (const [how, start, letGo] of [
  ["an input method", new FakeEvent("compositionstart"), new FakeEvent("keyup", { key: "w" })],
  ["a dead key", new FakeEvent("keydown", { key: "Dead" }), new FakeEvent("keyup", { key: "Dead" })],
] as const) {
  test(`a key let go while a letter is still being composed with ${how} brings no text into the box`, async (t) => {
    const core = new Core();
    core.sendAnswer = LATER;
    await withPage(t, core, async (root) => {
      const answered = await pressedWith(root, core, "heron");
      await type(root, "wren");
      await dispatch(box(root), start);
      await answered();
      await dispatch(box(root), letGo);
      await moment();
      assert.equal(boxText(root), "wren");
      await dispatch(box(root), new FakeEvent("focusout"));
      await dispatch(box(root), new FakeEvent("compositionend"));
      await moment();
      assert.equal(boxText(root), "heron\n\nwren");
    });
  });
}

test("a text handed back after a dead key's empty field went with its session comes in at once", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    await open(root, "a");
    const back = heldUp();
    core.takeOut = back.until;
    await handBack(t, core, "kestrel");
    await dispatch(box(root), new FakeEvent("keydown", { key: "Dead" }));
    core.marks = { a: "gone" };
    await poll(t);
    assert.equal(box(root), undefined, "an empty box of a gone session has no field");
    await back.answer();
    assert.equal(boxText(root), "kestrel");
    assert.equal(warnings(root), 1);
  });
});

test("a text that waits for a dead key's letter comes back when the session is gone and its empty field with it", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    await open(root, "a");
    const back = heldUp();
    core.takeOut = back.until;
    await handBack(t, core, "kestrel");
    await dispatch(box(root), new FakeEvent("keydown", { key: "Dead" }));
    await back.answer();
    assert.equal(boxText(root), "", "the text waits for the letter");
    core.marks = { a: "gone" };
    await poll(t);
    await moment();
    assert.equal(boxText(root), "kestrel");
    assert.equal(warnings(root), 1);
  });
});

test("a composition that ends because the person opens another session lets the text back in", async (t) => {
  const core = new Core();
  core.sendAnswer = LATER;
  await withPage(t, core, async (root) => {
    const answered = await pressedWith(root, core, "heron");
    await type(root, "wren");
    await dispatch(box(root), new FakeEvent("compositionstart"));
    await answered();
    await open(root, "b");
    await open(root, "a");
    assert.equal(boxText(root), "heron\n\nwren");
  });
});

test("a text sent again keeps the warning that it may have arrived when the box is emptied during the send", async (t) => {
  const core = new Core();
  core.sendAnswer = MAYBE;
  await withPage(t, core, async (root) => {
    await open(root, "a");
    await type(root, "heron");
    await send(root);
    core.sendAnswer = LATER;
    const answered = await pressedWith(root, core, "heron");
    await type(root, "wren");
    await type(root, "");
    await answered();
    assert.equal(boxText(root), "heron");
    assert.equal(shows(root, MAYBE.sentence), 1);
    assert.equal(shows(root, LATER.sentence), 1);
  });
});

test("a message handed back whose text comes only after the send was refused goes to the end of the box", async (t) => {
  const core = new Core();
  core.sendAnswer = LATER;
  await withPage(t, core, async (root) => {
    const answered = await pressedWith(root, core, "heron");
    await type(root, "wren");
    const back = heldUp();
    core.takeOut = back.until;
    core.hold("a", message("returned", "kestrel", { reason: "unreadable", sentence: HANDED_BACK }));
    await poll(t);
    await answered();
    assert.equal(boxText(root), "heron\n\nwren");
    await back.answer();
    assert.equal(boxText(root), "heron\n\nwren\n\nkestrel");
    assert.equal(warnings(root), 1);
  });
});

for (const [where, during] of [["in front of", true], ["after", false]] as const) {
  test(`a text that comes back ${where} the typed words leaves them where they're read in a field that scrolls`, async (t) => {
    const core = new Core();
    core.sendAnswer = LATER;
    await withPage(t, core, async (root) => {
      const answered = during ? await pressedWith(root, core, "heron") : async () => {};
      if (!during) {
        await open(root, "a");
      }
      await type(root, "grey\nlittle\nwren");
      const el = likeAField(root, 5, 5);
      // Lines of 24 pixels.
      Object.defineProperty(el, "scrollHeight", { configurable: true, get: () => 24 * String(boxText(root)).split("\n").length });
      el.scrollTop = 24;
      if (!during) {
        core.hold("a", message("returned", "kestrel", { reason: "unreadable", sentence: HANDED_BACK }));
        await poll(t);
      }
      await answered();
      assert.equal(boxText(root), during ? "heron\n\ngrey\nlittle\nwren" : "grey\nlittle\nwren\n\nkestrel");
      assert.equal(el.scrollTop, during ? 24 + 2 * 24 : 24);
    });
  });
}

test("a press on the arrow while it's off goes to the field, and its hover text stays", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    await open(root, "a");
    const arrow = root.querySelectorAll("button").find((b) => b.getAttribute("aria-label") === "Send");
    assert.equal(arrow?.hasAttribute("disabled"), true);
    const under = arrow?.parentNode as FakeElement;
    assert.equal(under.getAttribute("title"), "Send");
    const focused: unknown[] = [];
    Reflect.set(box(root) ?? {}, "focus", (how: unknown) => focused.push(how));
    const press = new FakeEvent("mousedown");
    await dispatch(under, press);
    assert.deepEqual([focused, press.defaultPrevented], [[{ preventScroll: true }], true]);
  });
  const css = readFileSync("src/styles.css", "utf8");
  assert.match(css, /\.message-send:disabled \{\s*pointer-events: none;/);
});

test("a composition begun in the empty box after the press isn't touched by a refusal in its middle", async (t) => {
  const core = new Core();
  core.sendAnswer = LATER;
  await withPage(t, core, async (root) => {
    const answered = await pressedWith(root, core, "heron");
    await dispatch(box(root), new FakeEvent("compositionstart"));
    await type(root, "に");
    await answered();
    await moment();
    assert.equal(boxText(root), "に");
    await type(root, "にほ");
    assert.equal(boxText(root), "にほ");
    await dispatch(box(root), new FakeEvent("compositionend"));
    await moment();
    assert.equal(boxText(root), "heron\n\nにほ");
    assert.equal(shows(root, LATER.sentence), 1);
  });
});

test("why a send was refused stays with the text that came back into an empty box, through another session and back", async (t) => {
  const core = new Core();
  core.sendAnswer = LATER;
  await withPage(t, core, async (root) => {
    const answered = await pressedWith(root, core, "heron");
    await answered();
    assert.equal(boxText(root), "heron");
    assert.equal(shows(root, LATER.sentence), 1);
    await open(root, "b");
    assert.equal(shows(root, LATER.sentence), 0);
    await open(root, "a");
    assert.equal(boxText(root), "heron");
    assert.equal(shows(root, LATER.sentence), 1);
  });
});

for (const composing of [false, true]) {
  test(`a text whose send is refused is in the draft all along, in the box or on its way, never in both or neither${composing ? ", also while a composition holds it back" : ""}`, async () => {
    const drafts = new Drafts();
    drafts.change("a", () => ({ text: "heron" }));
    const late = heldUp();
    const fetchFn: Fetch = async () => {
      await late.until;
      return reply(200, { declined: [], ...LATER });
    };
    const container = dom.document.createElement("div");
    const root = createRoot(container as unknown as Element);
    await act(async () => root.render(<MessageBox taskId="a" fetchFn={fetchFn} drafts={drafts} />));
    // Each change of the draft is one the page draws.
    const places: string[] = [];
    drafts.subscribe(() => {
      const d = drafts.get("a");
      places.push([...(d.text.includes("heron") ? ["box"] : []), ...(d.onItsWay?.text === "heron" ? ["on its way"] : [])].join(" and "));
    });
    await dispatch(elements(container).find((e) => e.localName === "textarea"), new FakeEvent("keydown", { key: "Enter" }));
    if (composing) {
      drafts.compose("a");
    }
    await late.answer();
    if (composing) {
      assert.deepEqual([...new Set(places)], ["on its way"]);
      drafts.composed("a");
      await settle();
    }
    assert.deepEqual([...new Set(places)], ["on its way", "box"]);
    assert.equal(drafts.get("a").text, "heron");
    await act(async () => root.unmount());
  });
}

test("a refused text comes back exactly as it was sent, its spaces and line breaks too", async (t) => {
  const core = new Core();
  core.sendAnswer = LATER;
  await withPage(t, core, async (root) => {
    const answered = await pressedWith(root, core, "  heron \n");
    assert.deepEqual(core.sent, ["a:   heron \n"]);
    await answered();
    assert.equal(boxText(root), "  heron \n");
  });
});

test("a held message handed back while another session is open is there once its own is opened again during the send, between the refused text and what was typed since", async (t) => {
  const core = new Core();
  core.sendAnswer = LATER;
  await withPage(t, core, async (root) => {
    const answered = await pressedWith(root, core, "heron");
    await type(root, "wren");
    await open(root, "b");
    core.hold("a", message("returned", "kestrel", { reason: "unreadable", sentence: HANDED_BACK }));
    await poll(t);
    await open(root, "a");
    assert.equal(boxText(root), "kestrel\n\nwren");
    await answered();
    assert.equal(boxText(root), "heron\n\nkestrel\n\nwren");
    assert.equal(warnings(root), 1);
  });
});

test("a held message withdrawn during a send goes between the refused text and what was typed since", async (t) => {
  const core = new Core();
  core.marks = { a: "working" };
  core.hold("a", message("waiting", "kestrel"));
  core.sendAnswer = LATER;
  await withPage(t, core, async (root) => {
    const late = heldUp();
    core.send = late.until;
    await open(root, "a");
    await type(root, "heron");
    await dispatch(box(root), new FakeEvent("keydown", { key: "Enter", ctrlKey: true, metaKey: true }));
    await type(root, "wren");
    await withdraw(root);
    assert.equal(boxText(root), "kestrel\n\nwren");
    await late.answer();
    assert.equal(boxText(root), "heron\n\nkestrel\n\nwren");
  });
});

// The page's clock in the hands of the test, and pass, which moves it on.
const CLOCK: ("setInterval" | "setTimeout")[] = ["setInterval", "setTimeout"];
async function pass(t: TestContext, ms: number): Promise<void> {
  await act(async () => t.mock.timers.tick(ms));
  await settle();
}

// What the page takes the session for says how the message is meant to go. The answer
// can say otherwise, when the session started or stopped working since.
for (const mark of ["working", "waiting", "your_turn"] as const) {
  for (const [answer, after, words] of [[ANSWERS.sent, "is sent", ""], [ANSWERS.held, "is kept", ""], [LATER, "is refused", "heron\n\n"]] as const) {
    test(`a message to a session marked ${mark} that ${after} has its line from half a second after the press until the answer`, async (t) => {
      const core = new Core();
      core.marks = { a: mark };
      core.sendAnswer = answer;
      await withPage(t, core, async (root) => {
        const answered = await pressedWith(root, core, "heron");
        await type(root, "wren");
        await pass(t, 499);
        assert.equal(shows(root, "Sending:"), 0);
        assert.equal(heard(root), "Sending");
        await pass(t, 1);
        assert.equal(shows(root, "Sending: heron"), 1);
        assert.equal(boxText(root), "wren", "in the line and not in the box");
        await answered();
        assert.equal(shows(root, "Sending:"), 0);
        assert.equal(boxText(root), `${words}wren`);
      }, undefined, CLOCK);
    });

    test(`a message to a session marked ${mark} that ${after} within half a second never has a line that says it's being sent`, async (t) => {
      const core = new Core();
      core.marks = { a: mark };
      core.sendAnswer = answer;
      await withPage(t, core, async (root) => {
        const answered = await pressedWith(root, core, "heron");
        await type(root, "wren");
        await pass(t, 499);
        await answered();
        assert.equal(boxText(root), `${words}wren`);
        await pass(t, 1000);
        assert.equal(shows(root, "Sending:"), 0);
      }, undefined, CLOCK);
    });
  }
}

test("the half second of a second send starts at its own press", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    const answered = await pressedWith(root, core, "heron");
    await pass(t, 200);
    await answered();
    const second = await pressedWith(root, core, "wren");
    await pass(t, 499);
    assert.equal(shows(root, "Sending:"), 0);
    await pass(t, 1);
    assert.equal(shows(root, "Sending: wren"), 1);
    await second();
  }, undefined, CLOCK);
});

test("a message whose half second ends while another session is open has its line once its own is opened again", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    const answered = await pressedWith(root, core, "heron");
    await open(root, "b");
    await pass(t, 500);
    assert.equal(shows(root, "Sending:"), 0);
    await open(root, "a");
    assert.equal(shows(root, "Sending: heron"), 1);
    await answered();
  }, undefined, CLOCK);
});

test("a message that interrupts the session has its line from half a second after the press too", async (t) => {
  const core = new Core();
  core.marks = { a: "working" };
  await withPage(t, core, async (root) => {
    const late = heldUp();
    core.send = late.until;
    await open(root, "a");
    await type(root, "heron");
    await dispatch(box(root), new FakeEvent("keydown", { key: "Enter", ctrlKey: true, metaKey: true }));
    await pass(t, 499);
    assert.equal(shows(root, "Sending:"), 0);
    await pass(t, 1);
    assert.equal(shows(root, "Sending: heron"), 1);
    await late.answer();
    assert.equal(shows(root, "Sending:"), 0);
  }, undefined, CLOCK);
});

test("a refused text that waits for a composed letter has its line too, so it's in sight", async (t) => {
  const core = new Core();
  core.sendAnswer = LATER;
  await withPage(t, core, async (root) => {
    const answered = await pressedWith(root, core, "heron");
    await dispatch(box(root), new FakeEvent("compositionstart"));
    await answered();
    await pass(t, 500);
    assert.equal(boxText(root), "");
    assert.equal(shows(root, "Sending: heron"), 1);
    await dispatch(box(root), new FakeEvent("compositionend"));
    await pass(t, 0);
    assert.equal(boxText(root), "heron");
    assert.equal(shows(root, "Sending: heron"), 0);
  }, undefined, CLOCK);
});

test("the line that says what's being sent stands over the field, and so does the one that it was sent", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    // over checks that the notes stand before the field, and returns what they say.
    const over = () => {
      const parts = (form(root).childNodes as FakeElement[]).filter((e) => e.hasClass("message-notes") || e.hasClass("message-field"));
      assert.deepEqual(parts.map((e) => e.hasClass("message-notes")), [true, false]);
      return parts[0]?.textContent;
    };
    const answered = await pressedWith(root, core, "heron");
    assert.equal(over(), "");
    await pass(t, 500);
    assert.equal(over(), "Sending: heron");
    await answered();
    assert.equal(over(), "Sent: heron");
  }, undefined, CLOCK);
});

for (const [how, answer, back] of [["delivered", ANSWERS.sent, ""], ["refused", LATER, "heron"]] as const) {
  for (const [what, typed] of [["words typed meanwhile", "wren"], ["nothing typed", ""]] as const) {
    test(`a session marked gone during a send that's then ${how}, with ${what}, says so and loses no words`, async (t) => {
      const core = new Core();
      core.sendAnswer = answer;
      await withPage(t, core, async (root) => {
        const answered = await pressedWith(root, core, "heron");
        if (typed !== "") {
          await type(root, typed);
        }
        await pass(t, 500);
        core.marks = { a: "gone" };
        await poll(t);
        assert.equal(boxText(root), typed);
        assert.equal(box(root)?.hasAttribute("readonly"), true);
        assert.equal(shows(root, SESSION_GONE), 1);
        assert.equal(shows(root, "Sending: heron"), 1);
        await answered();
        const left = [back, typed].filter((s) => s !== "").join("\n\n");
        if (left === "") {
          assert.equal(box(root), undefined, "nothing is left to copy");
          assert.deepEqual(elements(root).filter((e) => e.hasClass("cannot-message")).map((e) => e.textContent), [SESSION_GONE]);
          return;
        }
        assert.equal(boxText(root), left);
        assert.equal(shows(root, SESSION_GONE), 1);
        assert.equal(shows(root, "Sending:"), 0);
        assert.equal(shows(root, LATER.sentence), back === "" ? 0 : 1);
      }, undefined, CLOCK);
    });
  }
}

test("the warning that a text may have arrived stays in sight while it's sent again, whatever is typed, until it's delivered", async (t) => {
  const core = new Core();
  core.sendAnswer = MAYBE;
  await withPage(t, core, async (root) => {
    await open(root, "a");
    await type(root, "heron");
    await send(root);
    core.sendAnswer = { result: "delivered" };
    const answered = await pressedWith(root, core, "heron");
    assert.equal(shows(root, MAYBE.sentence), 1);
    await type(root, "wren");
    assert.equal(shows(root, MAYBE.sentence), 1);
    await type(root, "");
    assert.equal(shows(root, MAYBE.sentence), 1);
    await answered();
    assert.equal(shows(root, MAYBE.sentence), 0);
  });
});

for (const [how, status, answer, why] of [
  ["nobody could read", 200, { result: "unreadable" }, "bunki couldn't read niwa's answer."],
  ["says it wasn't sent", 404, {}, "bunki didn't send this message."],
] as const) {
  test(`after an answer that ${how} the text is back in front of what was typed since, with why`, async (t) => {
    const core = new Core();
    const answers = core.fetch;
    Object.assign(core, {
      fetch: async (...asked: Parameters<Fetch>) => {
        const given = await answers(...asked);
        return asked[1]?.method === "POST" ? reply(status, answer) : given;
      },
    });
    await withPage(t, core, async (root) => {
      const answered = await pressedWith(root, core, "heron");
      await type(root, "wren");
      assert.equal(shows(root, why), 0);
      await answered();
      assert.equal(boxText(root), "heron\n\nwren");
      assert.equal(shows(root, why), 1);
      await enter(root);
      assert.deepEqual(core.sent, ["a: heron", "a: heron\n\nwren"]);
    });
  });
}

const THREE = ["kestrel", "plover", "dunnock"];

test("three messages handed back while a letter is being composed come in together, in their order, and the caret stays with its words", async (t) => {
  const core = new Core();
  core.sendAnswer = LATER;
  await withPage(t, core, async (root) => {
    const answered = await pressedWith(root, core, "heron");
    await type(root, "wren");
    const el = likeAField(root, 2, 2);
    await dispatch(box(root), new FakeEvent("compositionstart"));
    for (const text of THREE) {
      await handBack(t, core, text);
    }
    await answered();
    await moment();
    assert.equal(boxText(root), "wren");
    await dispatch(box(root), new FakeEvent("compositionend"));
    await moment();
    const before = `heron\n\n${THREE.join("\n\n")}\n\n`;
    assert.equal(boxText(root), `${before}wren`);
    assert.deepEqual([el.selectionStart, el.selectionEnd], [before.length + 2, before.length + 2]);
  });
});

test("three messages that may have arrived, handed back during a send, each keep their warning as they're sent on together", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    const answered = await pressedWith(root, core, "heron");
    for (const text of THREE) {
      core.hold("a", message("returned", text, { reason: "unreadable", sentence: `The ${text} may have arrived.`, may_have_arrived: true }));
      await poll(t);
    }
    const warned = () => THREE.map((text) => shows(root, `The ${text} may have arrived.`));
    assert.deepEqual(warned(), [1, 1, 1]);
    await answered();
    assert.deepEqual(warned(), [1, 1, 1]);
    core.sendAnswer = LATER;
    const second = await pressedWith(root, core, THREE.join("\n\n"));
    assert.deepEqual(warned(), [1, 1, 1], "during the send");
    await second();
    assert.deepEqual(warned(), [1, 1, 1], "after the refusal");
    core.sendAnswer = { result: "delivered" };
    await send(root);
    assert.deepEqual(warned(), [0, 0, 0]);
  });
});

test("three texts that may have arrived and were then held each bring their warning back as they're withdrawn together", async (t) => {
  const core = new Core();
  await withPage(t, core, async (root) => {
    await open(root, "a");
    const warned = () => THREE.map((text) => shows(root, `The ${text} may have arrived.`));
    for (const text of THREE) {
      core.sendAnswer = { ...MAYBE, sentence: `The ${text} may have arrived.` };
      await type(root, text);
      await send(root);
      core.sendAnswer = { result: "held" };
      await send(root);
      assert.deepEqual(warned(), [0, 0, 0]);
    }
    core.hold("a", message("waiting", THREE.join("\n\n")));
    await poll(t);
    await withdraw(root);
    assert.equal(boxText(root), THREE.join("\n\n"));
    assert.deepEqual(warned(), [1, 1, 1]);
  });
});
