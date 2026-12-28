// A message stands in its conversation from the press of Send until the page
// shows it some other way. The whole page is rendered into the fake DOM (see
// dom.ts) against a fake core whose answers a test holds up, and every draw is
// recorded.
import { strict as assert } from "node:assert";
import { afterEach, test, type TestContext } from "node:test";
import { act, Profiler, type ReactNode } from "react";
import type { Fetch } from "../src/api";
import { App, POLL_MS } from "../src/App";
import { CardPlace, SETTLE_MS } from "../src/cardPlace";
import { Conversation } from "../src/Conversation";
import { MessageBox } from "../src/MessageBox";
import { Drafts } from "../src/drafts";
import { SentMessages, standing } from "../src/sent";
import type { Conversation as ConversationDoc, Held, Item, Mark, TaskEntry, TaskList as TaskListDoc } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
Reflect.set(dom.document, "oninput", null);
const { createRoot } = await import("react-dom/client");

// The labels are written out, so that none can come to say that the session has
// read the message.
const SENDING = "Sending";
const SENT_WAITING = "Sent, waiting for the session";
const SENT_HELD = "Waiting to be sent when the turn ends";

const DELIVERED = { result: "delivered", declined: [] };
const REFUSED = { result: "refused", reason: "busy", sentence: "niwa turned this down.", detail: "" };
const CREDENTIAL = { reason: "credential-refused" };
const MAYBE = { result: "refused", reason: "wake-unconfirmed", sentence: "It may have arrived.", detail: "", may_have_arrived: true };

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

// Those a failed test left waiting go too: a send's time limit would keep the
// run alive.
const waiting: (() => void)[] = [];
afterEach(() => {
  for (const release of waiting.splice(0)) {
    release();
  }
});

// heldUp is a promise and the call that lets it go.
function heldUp(): { until: Promise<void>; answer: () => Promise<void> } {
  let release = () => {};
  const until = new Promise<void>((resolve) => {
    release = resolve;
  });
  waiting.push(release);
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

// Core lists two sessions, a and b, with the records, marks and held messages
// a test gives them. answers are what it says to the sends, the last one again
// and again; wait holds up each send's answer until it's let go.
class Core {
  items = new Map<string, Item[]>();
  held = new Map<string, Held>();
  mark: Mark = "your_turn";
  sent: string[] = [];
  reads = 0;
  answers: unknown[] = [DELIVERED];
  wait: (Promise<void> | undefined)[] = [];
  reading: Promise<void> | null = null;
  // readings holds up the next reads of the conversation on show, one each.
  readings: Promise<void>[] = [];
  status: ConversationDoc["status"] = "ok";
  down = false;

  readonly fetch: Fetch = async (input, init) => {
    const method = init?.method ?? "GET";
    const url = new URL(String(input), "http://bunki");
    const id = /^\/api\/tasks\/([ab])\//.exec(url.pathname)?.[1] ?? "";
    if (method === "GET" && url.pathname === "/api/tasks") {
      if (this.down) {
        throw new TypeError("no answer");
      }
      return reply(200, this.list());
    }
    if (method === "GET" && url.pathname.endsWith("/conversation")) {
      this.reads++;
      const doc: ConversationDoc = { schema: "bunki.conversation/v1", task: { id, name: id }, status: this.status, items: this.items.get(id) ?? [] };
      await ((url.searchParams.has("questions") ? this.readings.shift() : undefined) ?? this.reading);
      return reply(200, doc);
    }
    if (method === "DELETE" && url.pathname.endsWith("/held")) {
      const taken = this.held.get(id);
      this.held.delete(id);
      return taken === undefined ? reply(404, {}) : reply(200, { text: taken.text });
    }
    if (method === "POST" && url.pathname.endsWith("/messages")) {
      const { text, mode } = JSON.parse(String(init?.body)) as { text: string; mode: string };
      this.sent.push(`${id}: ${text}${mode === "now" ? "" : ` (${mode})`}`);
      const answer = this.answers.length > 1 ? this.answers.shift() : this.answers[0];
      await this.wait.shift();
      return reply(answer === CREDENTIAL ? 403 : 200, answer);
    }
    return reply(404, {});
  };

  // record adds a prompt to a session's record, from just now.
  record(id: string, item: string, text: string, kind: Item["kind"] = "prompt") {
    this.items.set(id, [...(this.items.get(id) ?? []), { id: item, kind, text, time: new Date(Date.now() + 1000).toISOString() }]);
  }

  private list(): TaskListDoc {
    const tasks = ["a", "b"].map((id): TaskEntry => {
      const held = this.held.get(id);
      return { id, name: id, created: null, agent: "claude", workspace_root: "/work/ws", mark: this.mark, ...(held === undefined ? {} : { held }) };
    });
    return { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks };
  }
}

interface Page {
  root: FakeElement;
  // draws are the texts of the conversation, the box's strip included, in
  // every draw since the last call.
  draws: () => string[];
  // fields are the texts in the box in those draws. A field's text isn't in the
  // text of what holds it.
  fields: () => string[];
}

async function withPage(t: TestContext, core: Core, body: (page: Page) => Promise<void>): Promise<void> {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  const drawn: string[] = [];
  const typed: string[] = [];
  const record = () => {
    const at = elements(container).find((e) => e.hasClass("conversation"));
    if (at !== undefined) {
      drawn.push(at.textContent);
      const field = elements(at).find((e) => e.getAttribute("id") === "message-text");
      typed.push(field === undefined ? "" : String(Reflect.get(field, "value") ?? ""));
    }
  };
  await act(async () =>
    root.render(
      <Profiler id="page" onRender={record}>
        <App fetchFn={withNeeds(core.fetch)} />
      </Profiler>,
    ),
  );
  await settle();
  try {
    await body({ root: container, draws: () => drawn.splice(0), fields: () => typed.splice(0) });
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

function box(root: FakeElement): FakeElement {
  const el = elements(root).find((e) => e.getAttribute("id") === "message-text");
  assert.ok(el, "a session is open");
  return el;
}

function boxText(root: FakeElement): unknown {
  return Reflect.get(box(root), "value") ?? "";
}

function form(root: FakeElement): FakeElement {
  const el = elements(root).find((e) => e.localName === "form" && e.hasClass("message-box"));
  assert.ok(el, "the message box is there");
  return el;
}

async function type(root: FakeElement, text: string): Promise<void> {
  Reflect.set(box(root), "value", text);
  await dispatch(box(root), new FakeEvent("input"));
}

async function send(root: FakeElement, text: string): Promise<void> {
  await type(root, text);
  await dispatch(form(root), new FakeEvent("submit"));
}

async function choose(root: FakeElement, words: string): Promise<void> {
  const radio = elements(root)
    .filter((e) => e.localName === "label" && e.textContent.includes(words))
    .flatMap((e) => elements(e))
    .find((e) => e.localName === "input");
  assert.ok(radio, words);
  Reflect.set(radio, "checked", true);
  await dispatch(radio, new FakeEvent("click"));
}

async function poll(t: TestContext): Promise<void> {
  await act(async () => t.mock.timers.tick(POLL_MS));
  await settle();
}

// own are the messages standing in the conversation.
function own(root: FakeElement): string[] {
  return elements(root)
    .filter((e) => e.hasClass("sent-message"))
    .map((e) => e.textContent);
}

function times(text: string, part: string): number {
  return text.split(part).length - 1;
}

test("a message stands in the conversation at the press, and the box is empty and takes the next, which reaches niwa after it", async (t) => {
  const core = new Core();
  const [first, second] = [heldUp(), heldUp()];
  core.wait = [first.until, second.until];
  await withPage(t, core, async ({ root }) => {
    await open(root, "a");
    await send(root, "heron");
    assert.deepEqual(own(root), [`${SENDING}heron`]);
    assert.equal(boxText(root), "");
    await send(root, "kestrel");
    assert.deepEqual(own(root), [`${SENDING}heron`, `${SENDING}kestrel`]);
    assert.equal(boxText(root), "");
    assert.deepEqual(core.sent, ["a: heron"], "the second went out before niwa answered the first");
    const reads = core.reads;
    await first.answer();
    assert.deepEqual(own(root), [`${SENT_WAITING}heron`, `${SENDING}kestrel`]);
    assert.deepEqual(core.sent, ["a: heron", "a: kestrel"]);
    assert.ok(core.reads > reads, "the conversation is read at once, not at the next timed read");
    await second.answer();
    assert.ok(!form(root).textContent.includes("Sent: "), "the box says what the conversation shows");
  });
});

test("the same text sent twice in a row stands twice in every draw, whatever comes when", async (t) => {
  for (const early of [true, false]) {
    const core = new Core();
    const second = heldUp();
    core.wait = [undefined, second.until];
    await withPage(t, core, async ({ root, draws }) => {
      await open(root, "a");
      await send(root, "go on");
      await send(root, "go on");
      draws();
      const twice = async (what: string) => {
        const drawn = draws();
        assert.ok(drawn.length > 0, what);
        for (const text of drawn) {
          assert.equal(times(text, "go on"), 2, `${what}: ${text}`);
        }
      };
      core.record("a", "p1", "go on");
      await poll(t);
      await twice("the first item");
      assert.equal(own(root).length, 1);
      if (early) {
        core.record("a", "p2", "go on");
        await poll(t);
        await twice("the second item, before niwa's answer");
      }
      await second.answer();
      await twice("niwa's answer");
      if (!early) {
        core.record("a", "p2", "go on");
        await poll(t);
        await twice("the second item, after niwa's answer");
      }
      assert.deepEqual(own(root), []);
    });
    t.mock.timers.reset();
  }
});

test("a message stays with its session while another is open, and so does its answer", async (t) => {
  const core = new Core();
  const [late, failed] = [heldUp(), heldUp()];
  core.wait = [late.until, failed.until];
  core.answers = [DELIVERED, REFUSED];
  await withPage(t, core, async ({ root, draws }) => {
    await open(root, "a");
    await send(root, "heron");
    await send(root, "kestrel");
    await open(root, "b");
    await type(root, "wren");
    draws();
    await late.answer();
    await failed.answer();
    await poll(t);
    for (const text of draws()) {
      assert.ok(!/heron|kestrel|niwa turned/.test(text), text);
    }
    assert.equal(boxText(root), "wren");
    // It stands while a's conversation is still being read.
    const reading = heldUp();
    core.reading = reading.until;
    core.record("a", "p1", "heron");
    await open(root, "a");
    assert.deepEqual(own(root), [`${SENT_WAITING}heron`]);
    assert.equal(boxText(root), "kestrel");
    assert.ok(form(root).textContent.includes(REFUSED.sentence));
    draws();
    await reading.answer();
    for (const text of draws()) {
      assert.equal(times(text, "heron"), 1, text);
    }
    assert.deepEqual(own(root), []);
  });
});

test("a refused message leaves the conversation, and its text is over what was typed since, with why", async (t) => {
  const core = new Core();
  const [one, two] = [heldUp(), heldUp()];
  core.wait = [one.until, two.until];
  core.answers = [REFUSED, REFUSED, DELIVERED];
  await withPage(t, core, async ({ root, draws, fields }) => {
    await open(root, "a");
    await send(root, "heron");
    await send(root, "kestrel");
    await type(root, "wren");
    draws();
    fields();
    await one.answer();
    const typed = fields();
    const drawn = draws().map((text, i) => `${text} | ${typed[i]}`);
    assert.ok(drawn.length > 0);
    for (const text of drawn) {
      assert.equal(times(text, "heron"), 1, `in the conversation or the box, not both or neither: ${text}`);
    }
    assert.deepEqual(own(root), [`${SENDING}kestrel`]);
    assert.equal(boxText(root), "heron\n\nwren");
    await two.answer();
    assert.deepEqual(own(root), []);
    assert.equal(boxText(root), "heron\n\nkestrel\n\nwren", "they're in the order they were sent");
    assert.ok(form(root).textContent.includes(REFUSED.sentence));
    await dispatch(form(root), new FakeEvent("submit"));
    assert.equal(core.sent.at(-1), "a: heron\n\nkestrel\n\nwren");
    assert.ok(!form(root).textContent.includes(REFUSED.sentence), "why goes with the text");
  });
});

test("a message whose credential is refused is back in its session's box, and out of the conversation", async () => {
  const drafts = new Drafts();
  const sent = new SentMessages();
  let refused = 0;
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () =>
    root.render(<MessageBox taskId="a" fetchFn={async () => reply(403, CREDENTIAL)} drafts={drafts} sent={sent} onRefused={() => refused++} />),
  );
  await send(container, "heron");
  assert.equal(drafts.get("a").text, "heron");
  assert.deepEqual(standing(sent.of("a")), []);
  assert.equal(refused, 1);
  await act(async () => root.unmount());
  container.remove();
});

test("a message still waiting for an earlier one is held, and declines nothing, once the session waits on the person or another is open", async (t) => {
  for (const [from, to, choice, went] of [
    ["your_turn", "waiting", undefined, "a: wren (hold)"],
    ["working", "waiting", "Interrupt and send", "a: wren (hold)"],
    ["your_turn", "another", undefined, "a: wren (hold)"],
    ["your_turn", "lost", undefined, "a: wren (hold)"],
    ["unknown", "lost", undefined, "a: wren"],
    ["waiting", "waiting", "Decline and send", "a: wren (decline)"],
    ["working", "your_turn", "Interrupt and send", "a: wren (interrupt)"],
  ] as const) {
    const core = new Core();
    core.mark = from;
    const late = heldUp();
    core.wait = [late.until];
    core.answers = [DELIVERED, { result: "held" }];
    await withPage(t, core, async ({ root }) => {
      await open(root, "a");
      await send(root, "heron");
      if (choice !== undefined) {
        await choose(root, choice);
      }
      await send(root, "wren");
      if (to === "another") {
        await open(root, "b");
      } else if (to === "lost") {
        core.down = true;
        for (let i = 0; i < 4; i++) {
          await poll(t);
        }
        assert.ok(root.textContent.includes("Unknown"), root.textContent);
      } else {
        core.mark = to;
        await poll(t);
      }
      assert.equal(core.sent.length, 1);
      await late.answer();
      assert.equal(core.sent.at(-1), went, `${from} to ${to}`);
    });
    t.mock.timers.reset();
  }
});

test("a message to a session whose record can't be shown is told in the box, not left standing", async (t) => {
  const core = new Core();
  core.status = "other_agent";
  const late = heldUp();
  core.wait = [late.until];
  await withPage(t, core, async ({ root }) => {
    await open(root, "a");
    await send(root, "heron");
    assert.deepEqual(own(root), [`${SENDING}heron`]);
    await late.answer();
    assert.deepEqual(own(root), []);
    assert.ok(form(root).textContent.includes("Sent: heron"), form(root).textContent);
  });
});

test("one that may have arrived is back in the box with the warning, and not in the conversation until the record has it", async (t) => {
  const core = new Core();
  core.answers = [MAYBE, DELIVERED];
  await withPage(t, core, async ({ root, draws }) => {
    await open(root, "a");
    await send(root, "go on");
    assert.deepEqual(own(root), []);
    assert.equal(boxText(root), "go on");
    assert.ok(form(root).textContent.includes(MAYBE.sentence));
    // Sent again, the first item is the second try's, and the next the first's.
    await dispatch(form(root), new FakeEvent("submit"));
    assert.deepEqual(own(root), [`${SENT_WAITING}go on`]);
    assert.ok(!form(root).textContent.includes(MAYBE.sentence), "a delivery ends the warning");
    draws();
    core.record("a", "p1", "go on");
    await poll(t);
    for (const text of draws()) {
      assert.equal(times(text, "go on"), 1, text);
    }
  });
});

test("the item of one that may have arrived isn't taken for the same text sent after it", async (t) => {
  const core = new Core();
  const late = heldUp();
  core.wait = [late.until];
  core.answers = [MAYBE, DELIVERED];
  await withPage(t, core, async ({ root }) => {
    await open(root, "a");
    await send(root, "heron");
    await send(root, "heron");
    core.record("a", "p1", "heron");
    await poll(t);
    assert.deepEqual(own(root), [`${SENDING}heron`]);
    await late.answer();
    assert.deepEqual(core.sent, ["a: heron", "a: heron"]);
    assert.deepEqual(own(root), [`${SENT_WAITING}heron`], "the second one has no item yet");
    core.record("a", "p2", "heron");
    await poll(t);
    assert.deepEqual(own(root), []);
  });
});

test("a held message changes to the strip with no draw that shows both or neither", async (t) => {
  const core = new Core();
  core.mark = "working";
  const late = heldUp();
  core.wait = [late.until];
  core.answers = [{ result: "held" }];
  await withPage(t, core, async ({ root, draws }) => {
    await open(root, "a");
    await send(root, "then deploy");
    assert.deepEqual(core.sent, ["a: then deploy (hold)"]);
    draws();
    core.held.set("a", { id: "m1", state: "waiting", text: "then deploy", declined: [], created: "2026-12-01T10:00:00Z" });
    await late.answer();
    await poll(t);
    const drawn = draws();
    for (const text of drawn) {
      assert.equal(times(text, "then deploy"), 1, text);
    }
    assert.ok(drawn.some((text) => text.includes(`${SENT_HELD}then deploy`)));
    assert.deepEqual(own(root), []);
    // Withdrawn, it's in the box only.
    await dispatch(
      elements(root).find((e) => e.localName === "button" && e.textContent === "Withdraw"),
      new FakeEvent("click"),
    );
    await poll(t);
    assert.equal(boxText(root), "then deploy");
    assert.deepEqual(own(root), []);
  });
});

function waits(text: string, id = "m1", state: Held["state"] = "waiting"): Held {
  return { id, state, text, declined: [], created: "2026-12-01T10:00:00Z" };
}

async function press(root: FakeElement, words: string): Promise<void> {
  await dispatch(
    elements(root).find((e) => e.localName === "button" && e.textContent === words),
    new FakeEvent("click"),
  );
}

test("the same text sent beside a held one takes its own item, and the held one stays in the strip", async (t) => {
  const core = new Core();
  core.mark = "working";
  core.answers = [{ result: "held" }, DELIVERED];
  await withPage(t, core, async ({ root, draws }) => {
    await open(root, "a");
    core.held.set("a", waits("go on"));
    await send(root, "go on");
    await poll(t);
    await choose(root, "Interrupt and send");
    await send(root, "go on");
    assert.deepEqual(own(root), [`${SENT_WAITING}go on`]);
    draws();
    core.record("a", "p1", "go on");
    await poll(t);
    await poll(t);
    for (const text of draws()) {
      assert.equal(times(text, "go on"), 2, text);
    }
    assert.deepEqual(own(root), []);
  });
});

test("a message on its way stays when the held one with the same text is withdrawn", async (t) => {
  const core = new Core();
  core.mark = "working";
  const late = heldUp();
  core.wait = [undefined, late.until];
  core.answers = [{ result: "held" }, DELIVERED];
  await withPage(t, core, async ({ root }) => {
    await open(root, "a");
    core.held.set("a", waits("go on"));
    await send(root, "go on");
    await poll(t);
    await choose(root, "Interrupt and send");
    await send(root, "go on");
    await press(root, "Withdraw");
    await poll(t);
    assert.equal(boxText(root), "go on");
    assert.deepEqual(own(root), [`${SENDING}go on`]);
    await late.answer();
    assert.deepEqual(own(root), [`${SENT_WAITING}go on`]);
  });
});

test("a message withdrawn before niwa's answer that it's held is in the box only, and the box doesn't say it's held", async (t) => {
  const core = new Core();
  core.mark = "working";
  const late = heldUp();
  core.wait = [late.until];
  core.answers = [{ result: "held" }];
  await withPage(t, core, async ({ root }) => {
    await open(root, "a");
    core.held.set("a", waits("heron"));
    await poll(t);
    await send(root, "kestrel");
    core.held.set("a", waits("heron\n\nkestrel"));
    await press(root, "Withdraw");
    assert.equal(boxText(root), "heron\n\nkestrel");
    assert.deepEqual(own(root), []);
    await late.answer();
    assert.deepEqual(own(root), []);
    assert.ok(!form(root).textContent.includes("sends this message when"), form(root).textContent);
  });
});

test("held messages with space at their ends are in the strip or the box only", async (t) => {
  const core = new Core();
  core.mark = "working";
  core.answers = [{ result: "held" }];
  await withPage(t, core, async ({ root }) => {
    await open(root, "a");
    await send(root, "heron ");
    await send(root, "  kestrel");
    core.held.set("a", waits("heron \n\n  kestrel"));
    await poll(t);
    assert.deepEqual(own(root), []);
    await press(root, "Withdraw");
    assert.equal(boxText(root), "heron \n\n  kestrel");
    assert.deepEqual(own(root), []);
  });
});

test("a held message stands in the conversation from the strip's end until its item", async (t) => {
  const core = new Core();
  core.mark = "working";
  core.answers = [{ result: "held" }];
  await withPage(t, core, async ({ root, draws }) => {
    await open(root, "a");
    core.held.set("a", waits("heron"));
    await send(root, "heron");
    await poll(t);
    core.held.set("a", waits("heron\n\nwren", "m1", "sending"));
    await poll(t);
    draws();
    core.held.set("a", waits("wren", "m2"));
    await poll(t);
    assert.deepEqual(own(root), [`${SENT_WAITING}heron`]);
    core.record("a", "p1", "heron");
    await poll(t);
    assert.deepEqual(own(root), []);
    for (const text of draws()) {
      assert.equal(times(text, "heron"), 1, text);
    }
  });
});

test("a held message that came back into the box and is sent again shows once, whichever way it came back", async (t) => {
  for (const way of ["withdrawn", "returned"] as const) {
    const core = new Core();
    core.mark = "working";
    core.answers = [{ result: "held" }, DELIVERED];
    await withPage(t, core, async ({ root, draws }) => {
      await open(root, "a");
      const held: Held = { id: "m1", state: "waiting", text: "then deploy", declined: [], created: "2026-12-01T10:00:00Z" };
      core.held.set("a", held);
      await send(root, "then deploy");
      await poll(t);
      core.mark = "your_turn";
      if (way === "withdrawn") {
        await dispatch(
          elements(root).find((e) => e.localName === "button" && e.textContent === "Withdraw"),
          new FakeEvent("click"),
        );
      } else {
        core.held.set("a", { ...held, state: "returned", reason: "busy", sentence: REFUSED.sentence });
      }
      await poll(t);
      assert.equal(boxText(root), "then deploy", way);
      await dispatch(form(root), new FakeEvent("submit"));
      assert.deepEqual(own(root), [`${SENT_WAITING}then deploy`], way);
      draws();
      core.record("a", "p1", "then deploy");
      await poll(t);
      for (const text of draws()) {
        assert.equal(times(text, "then deploy"), 1, `${way}: ${text}`);
      }
      assert.deepEqual(own(root), [], way);
    });
    t.mock.timers.reset();
  }
});

test("a message that did arrive after all is never taken for another one", async (t) => {
  const core = new Core();
  core.answers = [MAYBE, DELIVERED];
  await withPage(t, core, async ({ root }) => {
    await open(root, "a");
    await send(root, "heron");
    await send(root, "wren");
    core.record("a", "p1", "heron");
    core.record("a", "c1", "Seen.", "closing");
    for (let i = 0; i < 4; i++) {
      await poll(t);
    }
    assert.ok(form(root).textContent.includes("Sent: wren"), "wren went without a word");
  });
});

test("a message the record has in other words is told in the box once the session is done, until the next press", async (t) => {
  const core = new Core();
  await withPage(t, core, async ({ root }) => {
    await open(root, "a");
    await send(root, "heron");
    core.record("a", "p1", "a bird by the water");
    core.record("a", "c1", "Seen.", "closing");
    for (let i = 0; i < 4; i++) {
      await poll(t);
    }
    assert.deepEqual(own(root), []);
    assert.ok(form(root).textContent.includes("Sent: heron"), form(root).textContent);
    assert.ok(root.textContent.includes("a bird by the water"), "the item stays, whoever wrote it");
    await send(root, "kestrel");
    assert.ok(!form(root).textContent.includes("Sent: "));
  });
});

test("a failed send gives its choice back with the text, unless something else was typed", async (t) => {
  const core = new Core();
  core.mark = "working";
  core.answers = [REFUSED];
  await withPage(t, core, async ({ root }) => {
    await open(root, "a");
    await choose(root, "Interrupt and send");
    await send(root, "stop");
    const late = heldUp();
    core.wait = [late.until];
    await dispatch(form(root), new FakeEvent("submit"));
    await type(root, "when you're done");
    await late.answer();
    await dispatch(form(root), new FakeEvent("submit"));
    assert.deepEqual(core.sent, ["a: stop (interrupt)", "a: stop (interrupt)", "a: stop\n\nwhen you're done (hold)"]);
  });
});

test("a choice made while a send is on its way stays when that fails", async (t) => {
  const core = new Core();
  core.mark = "working";
  const late = heldUp();
  core.wait = [late.until];
  core.answers = [REFUSED];
  await withPage(t, core, async ({ root }) => {
    await open(root, "a");
    await send(root, "stop");
    await choose(root, "Interrupt and send");
    await late.answer();
    await dispatch(form(root), new FakeEvent("submit"));
    assert.deepEqual(core.sent, ["a: stop (hold)", "a: stop (interrupt)"]);
  });
});

// lay gives the conversation a size: its column shows 300 pixels, less 40 for
// each notice in the box under it, and every item, sent message and card is 100
// high, but for a label's 20 more on a sent message.
function lay(t: TestContext): void {
  const proto = FakeElement.prototype;
  const column = (e: FakeElement): FakeElement | undefined => {
    for (let at: FakeElement | null = e; at !== null; at = at.parentNode as FakeElement | null) {
      if (at instanceof FakeElement && at.hasClass("conversation-column")) {
        return at;
      }
    }
    return undefined;
  };
  const rows = (e: FakeElement) => elements(e).filter((x) => x.localName === "li" || x.hasClass("card"));
  const height = (e: FakeElement) => (e.hasClass("sent-message") ? 120 : 100);
  const total = (e: FakeElement) => rows(e).reduce((sum, x) => sum + height(x), 0);
  const tops = new WeakMap<FakeElement, number>();
  const high = (e: FakeElement) => {
    let top = e;
    while (top.parentNode instanceof FakeElement) {
      top = top.parentNode;
    }
    return 300 - 40 * elements(top).filter((x) => x.hasClass("notice")).length;
  };
  const end = (e: FakeElement) => Math.max(0, total(e) - high(e));
  Object.defineProperties(proto, {
    clientHeight: {
      configurable: true,
      get(this: FakeElement) {
        return high(this);
      },
    },
    scrollHeight: {
      configurable: true,
      get(this: FakeElement) {
        return Math.max(high(this), total(this));
      },
    },
    scrollTop: {
      configurable: true,
      get(this: FakeElement) {
        return Math.min(tops.get(this) ?? 0, end(this));
      },
      set(this: FakeElement, to: number) {
        tops.set(this, Math.min(Math.max(0, to), end(this)));
      },
    },
    getBoundingClientRect: {
      configurable: true,
      value(this: FakeElement) {
        const at = column(this);
        if (at === undefined || at === this) {
          return { top: 0, bottom: high(this), left: 0, right: 100, width: 100, height: high(this) };
        }
        let top = -at.scrollTop;
        const mine = rows(at).find((r) => r === this || elements(r).includes(this));
        for (const r of rows(at)) {
          if (r === mine) {
            break;
          }
          top += height(r);
        }
        const h = mine === undefined ? 0 : height(mine);
        return { top, bottom: top + h, left: 0, right: 100, width: 100, height: h };
      },
    },
  });
  t.after(() => {
    for (const name of ["clientHeight", "scrollHeight", "scrollTop", "getBoundingClientRect"]) {
      Reflect.deleteProperty(proto, name);
    }
  });
}

const LINES: Item[] = Array.from({ length: 8 }, (_, i) => ({ id: `i${i}`, kind: "message", text: `line ${i}`, time: "2026-12-01T10:00:00Z" }));

// laid is a conversation with a size, its box, and a call that draws it again
// with other items.
async function laid(t: TestContext, answer: Promise<void>, result: unknown, card?: ReactNode) {
  lay(t);
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  const sent = new SentMessages();
  const task: TaskEntry = { id: "a", name: "a", created: null, agent: "claude", workspace_root: "/work/ws", mark: "your_turn" };
  const fetchFn: Fetch = async () => {
    await answer;
    return reply(200, typeof result === "function" ? await (result as () => Promise<unknown>)() : result);
  };
  const show = (items: Item[]) =>
    act(async () =>
      root.render(
        <Conversation
          name="a"
          conversation={{ schema: "bunki.conversation/v1", task: { id: "a", name: "a" }, status: "ok", items }}
          state="shown"
          card={card}
          sent={sent}
          session="a"
          task={task}
          footer={<MessageBox taskId="a" fetchFn={fetchFn} mark="your_turn" sent={sent} />}
        />,
      ),
    );
  t.after(async () => {
    await act(async () => root.unmount());
    container.remove();
  });
  await show(LINES);
  const find = (what: (e: FakeElement) => boolean) => {
    const el = elements(container).find(what);
    assert.ok(el);
    return el;
  };
  const column = find((e) => e.hasClass("conversation-column"));
  const rect = (e: FakeElement) => (e as unknown as { getBoundingClientRect: () => { top: number; bottom: number } }).getBoundingClientRect();
  const top = (what: (e: FakeElement) => boolean) => rect(find(what)).top;
  // over is how far something is over the box, the column's lower edge.
  const over = (what: (e: FakeElement) => boolean) => rect(column).bottom - top(what);
  const scroll = async (to: number) => {
    Reflect.set(column, "scrollTop", to);
    await dispatch(column, new FakeEvent("scroll"));
  };
  return { root: container, show, top, over, scroll, column };
}

const isCard = (e: FakeElement) => e.hasClass("card");
const isSent = (e: FakeElement) => e.hasClass("sent-message");
const isLine = (n: number) => (e: FakeElement) => e.getAttribute("data-item") === `i${n}`;
const CARD = (
  <section className="card">
    <button type="button">Allow once</button>
  </section>
);

test("a sent message stands after the last item and before a card, whose place over the box it leaves", async (t) => {
  const { root, top, over } = await laid(t, heldUp().until, DELIVERED, CARD);
  const before = over(isCard);
  await send(root, "heron");
  assert.deepEqual([top(isLine(7)), top(isSent), top(isCard)], [-20, 80, 200]);
  assert.equal(over(isCard), before);
});

test("a sent message being read stays where it is when an earlier one fails", async (t) => {
  const [late, later] = [heldUp(), heldUp()];
  let first = true;
  const { root, top, scroll } = await laid(t, late.until, async () => {
    if (!first) {
      await later.until;
    }
    first = false;
    return REFUSED;
  });
  for (const text of ["heron", "kestrel", "wren", "owl", "swift", "crane", "robin"]) {
    await send(root, text);
  }
  const wren = (e: FakeElement) => isSent(e) && e.textContent.includes("wren");
  await scroll(1050);
  const before = top(wren);
  assert.equal(before, -10);
  await late.answer();
  assert.equal(own(root).length, 6);
  assert.equal(top(wren), before);
});

test("a failed send takes its message out and leaves a card in view where it is over the box, or the line being read where it is", async (t) => {
  for (const up of [false, true]) {
    await t.test(up ? "the line being read" : "the card", async (t) => {
      const late = heldUp();
      const { root, top, over, scroll } = await laid(t, late.until, REFUSED, up ? undefined : CARD);
      await send(root, "heron");
      assert.equal(own(root).length, 1);
      if (up) {
        await scroll(250);
      }
      // The box grows by the sentence that says why, and the view at the end
      // goes with its edge.
      const place = () => (up ? top(isLine(2)) : over(isCard));
      const before = place();
      assert.equal(before, up ? -50 : 100);
      await late.answer();
      assert.deepEqual(own(root), []);
      assert.equal(boxText(root), "heron");
      assert.ok(form(root).textContent.includes(REFUSED.sentence));
      assert.equal(place(), before);
    });
  }
});

test("a card that a failed send moves up with the box's edge takes no press meant for what was there before", async (t) => {
  let now = 10_000;
  t.mock.method(performance, "now", () => now);
  const late = heldUp();
  let pressed = 0;
  const { root, top, over } = await laid(
    t,
    late.until,
    REFUSED,
    <CardPlace className="card">
      <button type="button" className="permission-allow" onClick={() => pressed++}>
        Allow once
      </button>
    </CardPlace>,
  );
  const press = async () => {
    const button = elements(root).find((e) => e.hasClass("permission-allow"));
    assert.ok(button);
    await dispatch(button, new FakeEvent("click", { timeStamp: now }));
    return pressed;
  };
  await send(root, "heron");
  now += 10 * SETTLE_MS;
  assert.equal(await press(), 1, "a card that has stood still takes a press");
  const [place, edge] = [top(isCard), over(isCard)];
  await late.answer();
  assert.ok(form(root).textContent.includes(REFUSED.sentence));
  assert.deepEqual([top(isCard), over(isCard)], [place - 40, edge], "the box grew by the sentence, and the card went up with its edge");
  assert.equal(await press(), 1, "a press as it moves");
  now += SETTLE_MS - 1;
  assert.equal(await press(), 1, "a press just before it has settled");
  now += 1;
  assert.equal(await press(), 2, "it takes presses again");
});

test("an answer to an older read of the conversation doesn't take away a message a newer one had", async (t) => {
  const core = new Core();
  const late = heldUp();
  core.readings = [late.until];
  await withPage(t, core, async ({ root }) => {
    await open(root, "a");
    await send(root, "heron");
    core.record("a", "p1", "heron");
    await poll(t);
    assert.equal(times(root.textContent, "heron"), 1);
    assert.deepEqual(own(root), []);
    await late.answer();
    assert.equal(times(root.textContent, "heron"), 1, "the older answer took the message away");
    core.record("a", "p2", "wren");
    await poll(t);
    assert.equal(times(root.textContent, "wren"), 1, "later reads still show");
  });
});

test("a message changing to its item leaves a card in view, or the line being read, where it is, and the end stays the end", async (t) => {
  for (const what of ["card", "line", "end"] as const) {
    await t.test(what, async (t) => {
      const { root, show, top, scroll, column } = await laid(t, Promise.resolve(), DELIVERED, what === "card" ? CARD : undefined);
      await send(root, "heron");
      if (what === "line") {
        await scroll(250);
      }
      const at = what === "card" ? isCard : isLine(2);
      const before = top(at);
      await show([...LINES, { id: "p1", kind: "prompt", text: "heron", time: new Date(Date.now() + 1000).toISOString() }]);
      assert.deepEqual(own(root), []);
      if (what === "end") {
        assert.equal(Reflect.get(column, "scrollTop"), 600);
      } else {
        assert.equal(top(at), before);
      }
    });
  }
});

test("the view goes to the end at the press, not at niwa's answer", async (t) => {
  const late = heldUp();
  const { root, scroll, column } = await laid(t, late.until, DELIVERED);
  await scroll(250);
  await send(root, "heron");
  assert.equal(Reflect.get(column, "scrollTop"), 620);
  await scroll(100);
  await late.answer();
  assert.equal(Reflect.get(column, "scrollTop"), 100, "the answer took the reader away");
});
