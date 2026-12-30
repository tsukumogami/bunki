// Held messages: the two ways to send while a task works, the held message at the
// conversation's end with its buttons, a returned message coming back to the box, a delivered
// one shown once, and the list's notices.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act, useState, type ReactNode } from "react";
import { flushSync } from "react-dom";
import { renderToStaticMarkup } from "react-dom/server";
import { sendMessage, withdrawHeld, type Fetch } from "../src/api";
import { OwnPlace } from "../src/conversationOrder";
import { Drafts } from "../src/drafts";
import {
  afterSend,
  arrowSays,
  DECLINE_AND_SEND,
  DECLINES_REQUEST,
  HELD_BUSY,
  HELD_WAITS,
  HeldView,
  INTERRUPT_NOW,
  MAY_HAVE_ARRIVED,
  MessageBox,
  NoticeView,
  recorded,
  REQUEST_DECLINED,
  sendMode,
  TURNS_DOWN,
  withText,
  WITHDRAW_FAILED,
} from "../src/MessageBox";
import { HELD_UNREADABLE, TaskList } from "../src/TaskList";
import type { Held, Item, Mark, TaskList as TaskListDoc } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { railFor } from "./railfor";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// React handles typing through input events only when the document has
// oninput; this file types into the message box, so it gives it one.
Reflect.set(dom.document, "oninput", null);
const { createRoot } = await import("react-dom/client");

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

const waiting: Held = { id: "m1", state: "waiting", text: "please continue\n\nand add tests", declined: [], created: "2026-12-01T10:00:00Z" };

const list: TaskListDoc = {
  schema: "bunki.task-list/v1",
  mode: "listing",
  problems: [],
  tasks: [
    { id: "d1", name: "fix-report", created: null, agent: "claude", workspace_root: "/ws", mark: "working", held: waiting },
  ],
  held_elsewhere: [],
  held_unreadable: false,
};

// typed is a box's draft that holds text already.
function typed(text: string): Drafts {
  const drafts = new Drafts();
  drafts.change("d1", () => ({ text }));
  return drafts;
}

test("a message is held while the session works or waits, and only one that works can be interrupted", () => {
  assert.equal(sendMode("working", false), "hold");
  assert.equal(sendMode("working", true), "interrupt");
  assert.equal(sendMode("waiting", false), "hold");
  assert.equal(sendMode("waiting", true), "hold");
  assert.equal(sendMode(null, false), "now");
  assert.equal(sendMode(null, true), "now");
});

// The arrow's hover text follows the mark, and an open card says that the session
// waits before the next list does.
for (const [mark, waits, turn] of [
  ["working", undefined, "working"],
  ["waiting", undefined, "waiting"],
  ["waiting", "question", "waiting"],
  ["waiting", "permission", "waiting"],
  ["working", "question", "waiting"],
  ["your_turn", "permission", "waiting"],
  ["your_turn", undefined, null],
  ["not_running", undefined, null],
] as const) {
  test(`marked ${mark}, with ${waits === undefined ? "no card" : `a ${waits}`}, Send says when a message goes and nothing stands under the field`, async () => {
    const { container, root } = await render(<MessageBox taskId="d1" fetchFn={async () => reply(200, {})} mark={mark} waits={waits} drafts={typed("heron")} />);
    const arrow = arrowOf(container);
    assert.equal(arrow.getAttribute("aria-label"), "Send");
    assert.equal(arrow.getAttribute("title"), arrowSays(turn));
    const parts = elements(container).filter((e) => e.localName === "form")[0]!.childNodes as FakeElement[];
    const under = parts.slice(parts.findIndex((e) => e.hasClass("message-field")) + 1);
    assert.deepEqual(under.map((e) => e.getAttribute("class")), ["only-heard"], "only what a screen reader hears comes after the field");
    await act(() => root.unmount());
  });
}

test("Send says how a message goes at once only while there's work to interrupt, with this system's key", () => {
  const was = Object.getOwnPropertyDescriptor(globalThis, "navigator");
  try {
    for (const [platform, key] of [["MacIntel", "Command"], ["Linux x86_64", "Control"]] as const) {
      Object.defineProperty(globalThis, "navigator", { configurable: true, value: { platform } });
      assert.equal(arrowSays("working"), `Send when this turn ends. ${key}+Enter, or a click here with ${key}, interrupts it and sends now.`);
      assert.equal(arrowSays("waiting"), "Send when this turn ends. It's waiting on you.");
      assert.equal(arrowSays(null), "Send");
    }
  } finally {
    if (was === undefined) {
      Reflect.deleteProperty(globalThis, "navigator");
    } else {
      Object.defineProperty(globalThis, "navigator", was);
    }
  }
});

test("Tab goes from the field to the arrow", async () => {
  const { container, root } = await render(<MessageBox taskId="d1" fetchFn={async () => reply(200, {})} mark="working" drafts={typed("heron")} />);
  const stops = elements(container).filter((e) => ["textarea", "button"].includes(e.localName));
  assert.deepEqual(stops.map((e) => e.getAttribute("aria-label") ?? e.textContent), ["Message", "Send"]);
  assert.ok(stops.every((e) => !e.hasAttribute("tabindex")));
  await act(() => root.unmount());
});

// Which keys and clicks send, and as what. "own" says the browser does with the
// key what it always does in a field: a new line, or the end of a composition.
const MODIFIERS = [{ ctrlKey: true }, { metaKey: true }];
for (const [mark, plain, atOnce] of [
  ["working", "hold", "interrupt"],
  ["waiting", "hold", "hold"],
  ["your_turn", "now", "now"],
] as const) {
  test(`marked ${mark}, Enter and a click send as ${plain}, with Control or Command as ${atOnce}`, async () => {
    const modes: string[] = [];
    const fetchFn: Fetch = async (_input, init) => {
      modes.push((JSON.parse(String(init?.body)) as { mode: string }).mode);
      return reply(200, { result: "held", declined: [] });
    };
    const { container, root } = await render(<MessageBox taskId="d1" fetchFn={fetchFn} mark={mark} />);
    await typeIn(container, "heron");
    assert.equal(await enter(container), true, "the browser would put a line in too");
    await sendFrom(container, "heron");
    assert.deepEqual(modes.splice(0), [plain, plain]);
    for (const held of MODIFIERS) {
      await typeIn(container, "heron");
      assert.equal(await enter(container, held), true);
      await typeIn(container, "heron");
      const click = new FakeEvent("click", held);
      await act(async () => {
        arrowOf(container).dispatchEvent(click);
      });
      await settle();
      assert.equal(click.defaultPrevented, true, "the browser would submit the form too");
      assert.deepEqual(modes.splice(0), [atOnce, atOnce], JSON.stringify(held));
    }
    assert.equal(valueOf(container), "", "a held or delivered message leaves the box");
    await act(() => root.unmount());
  });
}

// On a Mac, Control-click opens the button's menu: the browser sends contextmenu then, and
// no click.
test("Control-click on the arrow on a Mac sends nothing, and the browser shows its menu", async (t) => {
  t.mock.getter(navigator, "platform", () => "MacIntel");
  const posts: unknown[] = [];
  const { container, root } = await render(<MessageBox taskId="d1" fetchFn={async (...all) => (posts.push(all), reply(200, { result: "held", declined: [] }))} mark="working" />);
  await typeIn(container, "heron");
  const events = ["pointerdown", "mousedown", "contextmenu", "pointerup", "mouseup"].map((type) => new FakeEvent(type, { ctrlKey: true }));
  await act(async () => {
    for (const event of events) {
      arrowOf(container).dispatchEvent(event);
    }
  });
  await settle();
  assert.equal(posts.length, 0, "messages sent");
  assert.equal(events.find((e) => e.type === "contextmenu")?.defaultPrevented, false, "the menu opens");
  assert.equal(valueOf(container), "heron", "the text stays");
  await act(() => root.unmount());
});

for (const [what, init, own] of [
  ["Shift", { shiftKey: true }, true],
  ["Shift and Control", { shiftKey: true, ctrlKey: true }, true],
  ["Alt", { altKey: true }, true],
  ["an input method's window open", { isComposing: true }, true],
  ["an input method that took the key", { keyCode: 229 }, true],
  ["Control and an input method's window open", { ctrlKey: true, isComposing: true }, true],
  ["the key held down", { repeat: true }, false],
  ["the key held down with Control", { repeat: true, ctrlKey: true }, false],
] as const) {
  test(`Enter with ${what} sends nothing`, async () => {
    const posts: unknown[] = [];
    const { container, root } = await render(<MessageBox taskId="d1" fetchFn={async (...all) => (posts.push(all), reply(200, {}))} mark="working" />);
    await typeIn(container, "heron");
    assert.equal(await enter(container, init), !own, own ? "the field has to get the key" : "a line would be added for each repeat");
    assert.deepEqual(posts, []);
    assert.equal(valueOf(container), "heron");
    await act(() => root.unmount());
  });
}

test("Enter while a dead key waits for its letter sends nothing, and the next one sends", async () => {
  let posts = 0;
  const { container, root } = await render(<MessageBox taskId="d1" fetchFn={async () => (posts++, reply(200, { result: "held", declined: [] }))} mark="working" drafts={typed("caf")} />);
  await press(container, "Dead");
  await press(container, "Shift");
  assert.equal(await enter(container), false, "the field has to get the key");
  assert.equal(posts, 0);
  await press(container, "Dead");
  await press(container, "e");
  assert.equal(await enter(container), true);
  assert.equal(posts, 1, "the letter ended the dead key");
  await act(() => root.unmount());
});

test("sendMessage posts the mode and reads a held answer", async () => {
  let body = "";
  const r = await sendMessage(
    async (_input, init) => {
      body = String(init?.body);
      return reply(200, { result: "held", declined: [] });
    },
    "d1",
    "heron",
    "hold",
  );
  assert.equal(body, '{"text":"heron","mode":"hold"}');
  assert.deepEqual(r, { result: "held" });
});

test("a held answer clears the box; only one that should have gone at once says why it's held", () => {
  assert.deepEqual(afterSend("heron", { result: "held" }, "now"), { text: "", notice: { kind: "held", waits: false } });
  assert.deepEqual(afterSend("heron", { result: "held" }, "interrupt"), { text: "", notice: { kind: "held", waits: false } });
  assert.deepEqual(afterSend("heron", { result: "held", waits: true }, "interrupt"), { text: "", notice: { kind: "held", waits: true } });
  assert.deepEqual(afterSend("heron", { result: "held" }, "hold"), { text: "", notice: null }, "the line said so before it went");
  const busy = renderToStaticMarkup(<NoticeView notice={{ kind: "held", waits: false }} />);
  assert.ok(busy.includes("still working"), busy);
  assert.ok(!busy.includes("refused"), busy);
  assert.ok(HELD_BUSY.includes("holding"));
  assert.ok(renderToStaticMarkup(<NoticeView notice={{ kind: "held", waits: true }} />).includes("waiting on you"));
});

test("withdrawHeld sends DELETE to the task's held path, names the message, and reads the answer", async () => {
  const asked: string[] = [];
  const r = await withdrawHeld(async (input, init) => {
    asked.push(`${init?.method} ${input}`);
    return reply(200, { text: "heron" });
  }, "a/b", "m&1");
  assert.deepEqual(r, { ok: true, text: "heron" });
  assert.deepEqual(asked, ["DELETE /api/tasks/a%2Fb/held?message=m%261"]);
  assert.deepEqual(await withdrawHeld(async () => reply(409, { reason: "sending" }), "d1", "m1"), { ok: false, reason: "sending" });
  assert.deepEqual(await withdrawHeld(async () => reply(404, {}), "d1", "m1"), { ok: false, reason: "gone" });
  assert.deepEqual(await withdrawHeld(async () => reply(403, { reason: "credential-refused" }), "d1", "m1"), {
    ok: false,
    reason: "credential",
  });
});

test("the held message shows with Withdraw while it waits, and without once it's being sent or sent", () => {
  const html = renderToStaticMarkup(<HeldView held={waiting} withdrawing={false} onWithdraw={() => {}} />);
  assert.ok(html.includes("Goes when this turn ends"), html);
  assert.ok(html.includes("please continue"), html);
  assert.ok(html.includes(">Withdraw</button>"), html);
  const sending = renderToStaticMarkup(<HeldView held={{ ...waiting, state: "sending" }} withdrawing={false} onWithdraw={() => {}} />);
  assert.ok(!sending.includes("Withdraw"), sending);
  assert.ok(sending.includes("Sending") && !sending.includes("Goes when"), sending);
  const sent = renderToStaticMarkup(<HeldView held={{ ...waiting, state: "delivered" }} withdrawing={false} onWithdraw={() => {}} />);
  assert.ok(sent.includes("please continue") && sent.includes(">Sent<") && !sent.includes("button"), sent);
  assert.equal(renderToStaticMarkup(<HeldView held={{ ...waiting, state: "returned" }} withdrawing={false} onWithdraw={() => {}} />), "", "its text goes to the box");
});

test("text taken back goes after what the box holds", () => {
  assert.equal(withText("", "heron"), "heron");
  assert.equal(withText("  ", "heron"), "heron");
  assert.equal(withText("kestrel", "heron"), "kestrel\n\nheron");
  assert.equal(withText("kestrel", ""), "kestrel");
});

test("the list says when held messages couldn't be read and shows those of unlisted tasks", () => {
  const html = renderToStaticMarkup(
    <TaskList
      list={{ ...list, held_unreadable: true, held_elsewhere: [{ id: "d9", name: "old task", held: waiting }] }}
      rail={railFor(list)}
      selected={null}
      failed={false}
      onSelect={() => {}}
    />,
  );
  assert.ok(html.includes("bunki couldn&#x27;t read its held messages."), html);
  assert.equal(HELD_UNREADABLE, "bunki couldn't read its held messages.");
  assert.ok(html.includes("old task"), html);
  assert.ok(html.includes("please continue"), html);
});

// InConversation gives a box the place at the conversation's end, where it draws
// the held message.
function InConversation({ children }: { children: ReactNode }) {
  const [own, setOwn] = useState<HTMLElement | null>(null);
  return (
    <>
      <div className="conversation-own" ref={setOwn} />
      <OwnPlace value={own}>{children}</OwnPlace>
    </>
  );
}

// render mounts a message box in a conversation and lets its effects and fetches
// settle.
async function render(node: ReactNode) {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const made = createRoot(container as unknown as Element);
  const root = {
    render: (shown: ReactNode) => made.render(<InConversation>{shown}</InConversation>),
    unmount: () => made.unmount(),
  };
  await act(async () => {
    root.render(node);
  });
  await settle();
  return { container, root };
}

async function settle() {
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

function textarea(container: FakeElement): FakeElement {
  const el = elements(container).find((e) => e.tagName.toLowerCase() === "textarea");
  assert.ok(el);
  return el;
}

test("a returned message comes back to the box with its sentence, and is taken back", async () => {
  const asked: string[] = [];
  const fetchFn: Fetch = async (input, init) => {
    asked.push(`${init?.method} ${input}`);
    return reply(200, { text: "heron" });
  };
  const returned: Held = { ...waiting, state: "returned", text: "heron", reason: "unknown-target", sentence: "niwa no longer knows this session.", detail: "gone" };
  const { container, root } = await render(<MessageBox taskId="d1" fetchFn={fetchFn} mark="your_turn" held={returned} />);
  assert.deepEqual(asked, ["DELETE /api/tasks/d1/held?message=m1"]);
  assert.equal(Reflect.get(textarea(container), "value"), "heron");
  assert.ok(container.textContent.includes("niwa no longer knows this session."), container.textContent);
  assert.ok(container.textContent.includes("gone"), container.textContent);
  await act(() => root.unmount());
});

test("a delivered message is shown once with its declined calls and its notice cleared", async () => {
  const asked: string[] = [];
  const fetchFn: Fetch = async (input, init) => {
    asked.push(`${init?.method} ${input}`);
    return reply(200, { text: "" });
  };
  const delivered: Held = { ...waiting, state: "delivered", declined: [{ tool: "Bash", label: "run tests" }] };
  const { container, root } = await render(<MessageBox taskId="d1" fetchFn={fetchFn} held={delivered} />);
  assert.deepEqual(asked, ["DELETE /api/tasks/d1/held?message=m1"]);
  assert.ok(container.textContent.includes("Sent: please continue"), container.textContent);
  assert.ok(container.textContent.includes("niwa declined a call to Bash"), container.textContent);
  await act(() => root.render(<MessageBox taskId="d1" fetchFn={fetchFn} held={delivered} />));
  await settle();
  assert.equal(asked.length, 1);
  await act(() => root.unmount());
});

test("withdrawing puts the held text back in the box", async () => {
  const asked: string[] = [];
  const fetchFn: Fetch = async (input, init) => {
    asked.push(`${init?.method} ${input}`);
    return reply(200, { text: waiting.text });
  };
  const { container, root } = await render(<MessageBox taskId="d1" fetchFn={fetchFn} mark="working" held={waiting} />);
  assert.deepEqual(asked, []);
  const button = elements(container).find((e) => e.tagName.toLowerCase() === "button" && e.textContent === "Withdraw");
  assert.ok(button);
  await act(async () => {
    button.dispatchEvent(new FakeEvent("click"));
  });
  await settle();
  assert.deepEqual(asked, ["DELETE /api/tasks/d1/held?message=m1"]);
  assert.equal(Reflect.get(textarea(container), "value"), waiting.text);
  await act(() => root.unmount());
});

test("a withdrawal that fails says so and leaves the held message where it is", async () => {
  const fetchFn: Fetch = async () => reply(500, {});
  const { container, root } = await render(<MessageBox taskId="d1" fetchFn={fetchFn} mark="working" held={waiting} />);
  const button = elements(container).find((e) => e.localName === "button" && e.textContent === "Withdraw");
  assert.ok(button);
  await act(async () => {
    button.dispatchEvent(new FakeEvent("click"));
  });
  await settle();
  const alert = elements(container).find((e) => e.getAttribute("role") === "alert");
  assert.equal(alert?.textContent, WITHDRAW_FAILED);
  assert.ok(bubbleOf(container)?.textContent.includes(waiting.text), container.textContent);
  assert.ok(!button.hasAttribute("disabled"), "it can be tried again");
  assert.equal(Reflect.get(textarea(container), "value"), "", "nothing is put in the box");
  await act(() => root.unmount());
});

// bubbleOf is the held message at the conversation's end.
function bubbleOf(container: FakeElement): FakeElement | undefined {
  return elements(container).find((e) => e.hasClass("held") && (e.parentNode as FakeElement).hasClass("conversation-own"));
}

// buttonsOf are the bubble's buttons, each with what it says it does.
function buttonsOf(container: FakeElement): (string | null)[][] {
  const bubble = bubbleOf(container);
  return bubble === undefined ? [] : elements(bubble).filter((e) => e.localName === "button").map((e) => [e.textContent, e.getAttribute("title")]);
}

// arrowOf is the arrow in the field.
function arrowOf(container: FakeElement): FakeElement {
  const el = elements(container).find((e) => e.localName === "button" && e.getAttribute("type") === "submit");
  assert.ok(el, "the arrow");
  return el;
}

// typeIn puts text into the box, the way typing does.
async function typeIn(container: FakeElement, text: string) {
  const box = textarea(container);
  Reflect.set(box, "value", text);
  await act(async () => {
    box.dispatchEvent(new FakeEvent("input"));
  });
}

// sendFrom types text into the box and submits its form, as a press on the
// arrow does.
async function sendFrom(container: FakeElement, text: string) {
  await typeIn(container, text);
  const form = elements(container).find((e) => e.tagName.toLowerCase() === "form");
  assert.ok(form);
  await act(async () => {
    form.dispatchEvent(new FakeEvent("submit"));
  });
  await settle();
}

// valueOf is the box's text.
function valueOf(container: FakeElement): unknown {
  return Reflect.get(textarea(container), "value");
}

// press puts a key down in the field and says whether the page took it from the
// browser.
async function press(container: FakeElement, key: string, init: ConstructorParameters<typeof FakeEvent>[1] = {}): Promise<boolean> {
  const event = new FakeEvent("keydown", { key, ...init });
  await act(async () => {
    textarea(container).dispatchEvent(event);
  });
  await settle();
  return event.defaultPrevented;
}

const enter = (container: FakeElement, init?: ConstructorParameters<typeof FakeEvent>[1]) => press(container, "Enter", init);

// sendAtOnce types text and presses Control and Enter.
async function sendAtOnce(container: FakeElement, text: string) {
  await typeIn(container, text);
  await enter(container, { ctrlKey: true });
}

for (const answer of [
  { result: "delivered", declined: [] },
  { result: "held", declined: [] },
]) {
  test(`once an interrupting send is ${answer.result}, the next one goes back to waiting for the turn's end`, async () => {
    const modes: string[] = [];
    const fetchFn: Fetch = async (_input, init) => {
      modes.push((JSON.parse(String(init?.body)) as { mode: string }).mode);
      return reply(200, answer);
    };
    const { container, root } = await render(<MessageBox taskId="d1" fetchFn={fetchFn} mark="working" />);
    await sendAtOnce(container, "stop and look at the logs");
    await sendFrom(container, "then carry on");
    assert.deepEqual(modes, ["interrupt", "hold"], "interrupting is for that one message");
    await act(() => root.unmount());
  });
}

test("a message sent at once to a session that turns out to be busy leaves the box, and the window says it's held", async () => {
  const modes: string[] = [];
  const fetchFn: Fetch = async (_input, init) => {
    modes.push((JSON.parse(String(init?.body)) as { mode: string }).mode);
    return reply(200, { result: "held", declined: [] });
  };
  const { container, root } = await render(<MessageBox taskId="d1" fetchFn={fetchFn} mark="your_turn" />);
  await sendFrom(container, "please continue");
  assert.deepEqual(modes, ["now"]);
  const notice = elements(container).find((e) => e.hasClass("held-notice"));
  assert.equal(notice?.textContent, HELD_BUSY);
  assert.equal(Reflect.get(textarea(container), "value"), "");
  await act(() => root.unmount());
});

test("an interrupt that finds the session waiting on the person is held, and the window says that's why", async () => {
  const modes: string[] = [];
  const fetchFn: Fetch = async (_input, init) => {
    modes.push((JSON.parse(String(init?.body)) as { mode: string }).mode);
    return reply(200, { result: "held", reason: "waiting", declined: [] });
  };
  const { container, root } = await render(<MessageBox taskId="d1" fetchFn={fetchFn} mark="working" />);
  await sendAtOnce(container, "stop and look at the logs");
  assert.deepEqual(modes, ["interrupt"]);
  const notice = elements(container).find((e) => e.hasClass("held-notice"));
  assert.equal(notice?.textContent, HELD_WAITS);
  assert.equal(Reflect.get(textarea(container), "value"), "");
  await act(() => root.unmount());
});

test("a plain send that finds the session waiting on the person is held, and the window says that's why", async () => {
  const modes: string[] = [];
  const fetchFn: Fetch = async (_input, init) => {
    modes.push((JSON.parse(String(init?.body)) as { mode: string }).mode);
    return reply(200, { result: "held", reason: "waiting", declined: [] });
  };
  const { container, root } = await render(<MessageBox taskId="d1" fetchFn={fetchFn} mark="your_turn" />);
  await sendFrom(container, "please continue");
  assert.deepEqual(modes, ["now"]);
  const notice = elements(container).find((e) => e.hasClass("held-notice"));
  assert.equal(notice?.textContent, HELD_WAITS);
  assert.equal(Reflect.get(textarea(container), "value"), "");
  await act(() => root.unmount());
});

test("a message held as Send said shows no notice, and the page is read again so the message shows", async () => {
  let changed = 0;
  const { container, root } = await render(
    <MessageBox taskId="d1" fetchFn={async () => reply(200, { result: "held", declined: [] })} mark="working" onChanged={() => changed++} />,
  );
  await sendFrom(container, "please continue");
  assert.equal(Reflect.get(textarea(container), "value"), "");
  assert.ok(!elements(container).some((e) => e.hasClass("notice")), container.textContent);
  assert.equal(changed, 1);
  await act(() => root.unmount());
});

test("why a message is held follows the session: one that worked and now waits says it waits", async () => {
  const fetchFn: Fetch = async () => reply(200, { result: "held", declined: [] });
  const box = (mark: "working" | "waiting") => <MessageBox taskId="d1" fetchFn={fetchFn} mark={mark} />;
  const { container, root } = await render(box("working"));
  await sendAtOnce(container, "stop and look at the logs");
  const why = () => elements(container).find((e) => e.hasClass("held-notice"))?.textContent;
  assert.equal(why(), HELD_BUSY);
  await act(async () => root.render(box("waiting")));
  assert.equal(why(), HELD_WAITS);
  await act(() => root.unmount());
});

test("while a message is on its way Send is off, and a screen reader hears Sending", async () => {
  let answer = () => {};
  const answered = new Promise<void>((resolve) => {
    answer = resolve;
  });
  const fetchFn: Fetch = async () => {
    await answered;
    return reply(502, {});
  };
  const { container, root } = await render(<MessageBox taskId="d1" fetchFn={fetchFn} mark="working" />);
  const heard = () => elements(container).find((e) => e.hasClass("only-heard") && e.getAttribute("role") === "status")?.textContent;
  const off = () => elements(container).filter((e) => e.localName === "button" && e.hasAttribute("disabled")).length;
  assert.equal(heard(), "");
  await sendFrom(container, "please continue");
  assert.equal(heard(), "Sending");
  assert.equal(off(), 1);
  await act(async () => answer());
  await settle();
  assert.equal(heard(), "");
  assert.equal(off(), 0);
  await act(() => root.unmount());
});

test("a send that didn't go keeps the text and both ways to send it, for a retry", async () => {
  const modes: string[] = [];
  const fetchFn: Fetch = async (_input, init) => {
    modes.push((JSON.parse(String(init?.body)) as { mode: string }).mode);
    return reply(502, {});
  };
  const { container, root } = await render(<MessageBox taskId="d1" fetchFn={fetchFn} mark="working" />);
  await sendAtOnce(container, "stop and look at the logs");
  assert.equal(Reflect.get(textarea(container), "value"), "stop and look at the logs");
  await enter(container, { ctrlKey: true });
  await enter(container, { metaKey: true });
  await sendFrom(container, "stop and look at the logs");
  assert.deepEqual(modes, ["interrupt", "interrupt", "interrupt", "hold"]);
  await act(() => root.unmount());
});

test("a send bunki turned away because it couldn't read the session list says it wasn't sent and keeps the text", async () => {
  const { container, root } = await render(
    <MessageBox taskId="d1" fetchFn={async () => reply(503, { reason: "sessions-unreadable" })} mark="your_turn" />,
  );
  await sendFrom(container, "stop and look at the logs");
  assert.ok(container.textContent.includes("bunki didn't send this message."), container.textContent);
  assert.ok(!container.textContent.includes("no longer"), container.textContent);
  assert.equal(Reflect.get(textarea(container), "value"), "stop and look at the logs");
  await act(() => root.unmount());
});

// The keys mean what the mark says now (bunki#44): a press that would have
// interrupted declines nothing once the session waits. As the mark changes the
// text stays.
for (const [from, to, mode] of [
  ["working", "your_turn", "now"],
  ["working", "waiting", "hold"],
  ["waiting", "working", "interrupt"],
] as const) {
  test(`Control and Enter send as ${mode} once the mark goes from ${from} to ${to}, and the text stays until then`, async () => {
    const modes: string[] = [];
    const fetchFn: Fetch = async (_input, init) => {
      modes.push((JSON.parse(String(init?.body)) as { mode: string }).mode);
      return reply(200, { result: "held", declined: [] });
    };
    const box = (mark: "working" | "waiting" | "your_turn") => <MessageBox taskId="d1" fetchFn={fetchFn} mark={mark} />;
    const { container, root } = await render(box(from));
    await typeIn(container, "stop and look at the logs");
    await act(async () => {
      root.render(box(to));
    });
    assert.equal(valueOf(container), "stop and look at the logs");
    await enter(container, { ctrlKey: true });
    assert.deepEqual(modes, [mode]);
    await act(() => root.unmount());
  });
}

// A message already sent keeps the meaning it had at the press, whatever the
// mark does before the answer.
test("a message sent to interrupt goes as that when the mark turns waiting before the answer, and a retry holds", async () => {
  const modes: string[] = [];
  let answer = () => {};
  const answered = new Promise<void>((resolve) => {
    answer = resolve;
  });
  const fetchFn: Fetch = async (_input, init) => {
    modes.push((JSON.parse(String(init?.body)) as { mode: string }).mode);
    await answered;
    return reply(502, {});
  };
  const box = (mark: "working" | "waiting") => <MessageBox taskId="d1" fetchFn={fetchFn} mark={mark} />;
  const { container, root } = await render(box("working"));
  await sendAtOnce(container, "stop and look at the logs");
  await act(async () => {
    root.render(box("waiting"));
  });
  assert.deepEqual(modes, ["interrupt"], "sent once, as pressed");
  await act(async () => answer());
  await settle();
  assert.equal(valueOf(container), "stop and look at the logs");
  await enter(container, { ctrlKey: true });
  assert.deepEqual(modes, ["interrupt", "hold"]);
  await act(() => root.unmount());
});

// clickButton clicks the button in container whose text is label.
async function clickButton(container: FakeElement, label: string) {
  const button = elements(container).find((e) => e.tagName.toLowerCase() === "button" && e.textContent === label);
  assert.ok(button, `no ${label} button in ${container.textContent}`);
  await act(async () => {
    button.dispatchEvent(new FakeEvent("click"));
  });
  await settle();
}

test("an unlisted task's returned message shows its sentence and text, and is cleared", async () => {
  const asked: string[] = [];
  let changed = 0;
  const fetchFn: Fetch = async (input, init) => {
    asked.push(`${init?.method} ${input}`);
    return reply(200, { text: "heron" });
  };
  const returned: Held = { ...waiting, state: "returned", text: "heron", reason: "unknown-target", sentence: "niwa no longer knows this session.", detail: "gone" };
  const { container, root } = await render(
    <TaskList
      list={{ ...list, held_elsewhere: [{ id: "d9", name: "old task", held: returned }] }}
      rail={railFor(list)}
      selected={null}
      failed={false}
      onSelect={() => {}}
      fetchFn={fetchFn}
      onChanged={() => changed++}
    />,
  );
  assert.deepEqual(asked, []);
  assert.ok(container.textContent.includes("old task"), container.textContent);
  assert.ok(container.textContent.includes("niwa no longer knows this session."), container.textContent);
  assert.ok(container.textContent.includes("gone"), container.textContent);
  assert.ok(container.textContent.includes("heron"), container.textContent);
  assert.ok(!container.textContent.includes("Waiting to be sent"), container.textContent);
  await clickButton(container, "Withdraw");
  assert.deepEqual(asked, ["DELETE /api/tasks/d9/held?message=m1"]);
  assert.equal(changed, 1);
  await act(() => root.unmount());
});

test("an unlisted task's delivered message shows as sent with its declined calls, and its notice is cleared", async () => {
  const asked: string[] = [];
  let changed = 0;
  const fetchFn: Fetch = async (input, init) => {
    asked.push(`${init?.method} ${input}`);
    return reply(200, { text: "" });
  };
  const delivered: Held = { ...waiting, state: "delivered", declined: [{ tool: "Bash", label: "run tests" }] };
  const { container, root } = await render(
    <TaskList
      list={{ ...list, held_elsewhere: [{ id: "d9", name: "old task", held: delivered }] }}
      rail={railFor(list)}
      selected={null}
      failed={false}
      onSelect={() => {}}
      fetchFn={fetchFn}
      onChanged={() => changed++}
    />,
  );
  assert.deepEqual(asked, []);
  assert.ok(container.textContent.includes("Sent: please continue"), container.textContent);
  assert.ok(container.textContent.includes("niwa declined a call to Bash"), container.textContent);
  assert.ok(!container.textContent.includes("Waiting to be sent"), container.textContent);
  await clickButton(container, "Clear");
  assert.deepEqual(asked, ["DELETE /api/tasks/d9/held?message=m1"]);
  assert.equal(changed, 1);
  await act(() => root.unmount());
});

// boxText is what the box holds; the tests' textarea has no value until one is
// set.
function boxText(container: FakeElement): unknown {
  return Reflect.get(textarea(container), "value") ?? "";
}

// HeldCore keeps d1's held messages the way bunki-core does: one held for the
// turn's end and one handed back, each with an id. A request that names a
// message takes out that one or finds nothing; one that names none takes the
// handed-back one, or the held one when there's no other.
class HeldCore {
  returned: Held | undefined;
  held: Held | undefined;
  asked: string[] = [];

  // shown is the message the task list gives the page.
  shown(): Held {
    const h = this.returned ?? this.held;
    assert.ok(h, "nothing is held");
    return h;
  }

  // joinReturned hands more text back: it joins what's there under a new id
  // and keeps the time.
  joinReturned(id: string, text: string) {
    assert.ok(this.returned);
    this.returned = { ...this.returned, id, text: `${this.returned.text}\n\n${text}` };
  }

  readonly fetchFn: Fetch = async (input, init) => {
    this.asked.push(`${init?.method} ${input}`);
    const url = new URL(String(input), "http://bunki");
    assert.equal(url.pathname, "/api/tasks/d1/held");
    const named = url.searchParams.get("message");
    const taken = [this.returned, this.held].find((h) => h !== undefined && (named === null || h.id === named));
    if (taken === undefined) {
      return reply(404, {});
    }
    if (taken.state === "sending") {
      return reply(409, { reason: "sending" });
    }
    if (taken === this.returned) {
      this.returned = undefined;
    } else {
      this.held = undefined;
    }
    return reply(200, { text: taken.state === "delivered" ? "" : taken.text });
  };
}

const handedBack: Held = { ...waiting, id: "r1", state: "returned", text: "heron", reason: "unreadable", sentence: "bunki gave it back." };
const next: Held = { ...waiting, id: "h1", text: "kestrel", created: "2026-12-01T10:05:00Z" };

test("two windows both ask for the handed-back message, and the waiting one is still there afterwards", async () => {
  const core = new HeldCore();
  core.returned = handedBack;
  core.held = next;
  const shown = core.shown();
  const first = await render(<MessageBox taskId="d1" fetchFn={core.fetchFn} held={shown} />);
  const second = await render(<MessageBox taskId="d1" fetchFn={core.fetchFn} held={shown} />);
  assert.equal(core.asked.length, 2);
  assert.equal(core.returned, undefined);
  assert.deepEqual(core.held, next, "the second window took the waiting message, which is then never sent");
  assert.equal(boxText(first.container), "heron");
  assert.equal(boxText(second.container), "");
  await act(() => first.root.unmount());
  await act(() => second.root.unmount());
});

test("an older list that still shows a handed-back message already taken takes nothing else out", async () => {
  const core = new HeldCore();
  core.returned = handedBack;
  core.held = next;
  const older = core.shown();
  const before = await render(<MessageBox taskId="d1" fetchFn={core.fetchFn} held={older} />);
  assert.equal(boxText(before.container), "heron");
  await act(() => before.root.unmount());
  // The person comes back to the session, so the box is a new one, and a list
  // read before the message was taken arrives.
  const again = await render(<MessageBox taskId="d1" fetchFn={core.fetchFn} held={older} />);
  assert.equal(core.asked.length, 2);
  assert.deepEqual(core.held, next, "the older list took the waiting message");
  assert.equal(boxText(again.container), "");
  await act(() => again.root.unmount());
});

test("a delivered notice cleared after the message changed leaves the new message where it is", async () => {
  const core = new HeldCore();
  core.held = { ...waiting, id: "h0", state: "delivered", text: "heron" };
  const older = core.shown();
  // Another window holds a new message, which takes the delivered one's place.
  core.held = next;
  const { container, root } = await render(<MessageBox taskId="d1" fetchFn={core.fetchFn} held={older} />);
  assert.equal(core.asked.length, 1);
  assert.deepEqual(core.held, next, "clearing the notice took the new message, and its text is lost");
  assert.ok(container.textContent.includes("Sent: heron"), container.textContent);
  assert.equal(boxText(container), "");
  await act(() => root.unmount());
});

test("a handed-back message that other text joined is shown as new", async () => {
  const core = new HeldCore();
  core.returned = handedBack;
  const older = core.shown();
  core.joinReturned("r2", "kestrel");
  const { container, root } = await render(<MessageBox taskId="d1" fetchFn={core.fetchFn} held={older} />);
  assert.equal(boxText(container), "", "the older list's message is gone");
  await act(async () => root.render(<MessageBox taskId="d1" fetchFn={core.fetchFn} held={core.shown()} />));
  await settle();
  assert.deepEqual(core.asked, ["DELETE /api/tasks/d1/held?message=r1", "DELETE /api/tasks/d1/held?message=r2"]);
  assert.equal(boxText(container), "heron\n\nkestrel");
  assert.equal(core.returned, undefined);
  await act(() => root.unmount());
});

test("Withdraw takes out the message the conversation shows, not one held since", async () => {
  const core = new HeldCore();
  core.held = { ...waiting, id: "h0" };
  const { container, root } = await render(<MessageBox taskId="d1" fetchFn={core.fetchFn} mark="working" held={core.shown()} />);
  // Another window withdraws it and holds a new one before this one's press.
  core.held = next;
  await clickButton(container, "Withdraw");
  assert.deepEqual(core.held, next, "Withdraw took a message this window doesn't show");
  assert.equal(boxText(container), "");
  await act(() => root.unmount());
});

test("the rail's row takes out the message it shows and leaves the waiting one", async () => {
  const core = new HeldCore();
  core.returned = handedBack;
  core.held = next;
  let changed = 0;
  const rail = () => (
    <TaskList
      list={{ ...list, held_elsewhere: [{ id: "d1", name: "old task", held: handedBack }] }}
      rail={railFor(list)}
      selected={null}
      failed={false}
      onSelect={() => {}}
      fetchFn={core.fetchFn}
      onChanged={() => changed++}
    />
  );
  const first = await render(rail());
  const second = await render(rail());
  await clickButton(first.container, "Withdraw");
  await clickButton(second.container, "Withdraw");
  assert.equal(core.returned, undefined);
  assert.deepEqual(core.held, next, "the second window's row took the waiting message");
  assert.equal(changed, 2, "both windows read the list again");
  await act(() => first.root.unmount());
  await act(() => second.root.unmount());
});

test("sendMessage reads whether a delivered message declined the request", async () => {
  const declined = await sendMessage(async () => reply(200, { result: "delivered", declined: [], request_declined: true }), "d1", "x");
  assert.deepEqual(declined, { result: "delivered", declined: [], requestDeclined: true });
  const plain = await sendMessage(async () => reply(200, { result: "delivered", declined: [] }), "d1", "x");
  assert.deepEqual(plain, { result: "delivered", declined: [] });
  const sent = renderToStaticMarkup(<NoticeView notice={{ kind: "sent", text: "x", declined: [] }} />);
  assert.ok(!sent.includes(REQUEST_DECLINED), sent);
});

// The card counts before the list's next read says that the session waits. A question
// that's only answered in the terminal has an id and no card to answer in, and a wait
// bunki has only a notice of has neither: nothing here may decline that one.
for (const [mark, waits, waitsId, says, does] of [
  ["working", undefined, undefined, INTERRUPT_NOW, null],
  ["waiting", undefined, undefined, null, null],
  ["waiting", undefined, "w1", DECLINE_AND_SEND, TURNS_DOWN],
  ["waiting", "question", "w1", DECLINE_AND_SEND, TURNS_DOWN],
  ["waiting", "permission", "w1", DECLINE_AND_SEND, DECLINES_REQUEST],
  ["working", "question", "w1", DECLINE_AND_SEND, TURNS_DOWN],
  ["your_turn", "permission", "w1", DECLINE_AND_SEND, DECLINES_REQUEST],
  ["your_turn", undefined, undefined, null, null],
] as const) {
  const offers = [...(says === null ? [] : [says]), "Withdraw"].join(" and ");
  const open = waits ?? (waitsId === undefined ? "nothing" : "a question for the terminal");
  test(`marked ${mark}, with ${open} open, the waiting message offers ${offers}`, async () => {
    const box = (blocked: string | null) => <MessageBox taskId="d1" fetchFn={async () => reply(200, {})} mark={mark} waits={waits} waitsId={waitsId} held={waiting} blocked={blocked} />;
    const { container, root } = await render(box(null));
    assert.deepEqual(buttonsOf(container), [...(says === null ? [] : [[says, does]]), ["Withdraw", null]]);
    await act(async () => root.render(box("It can't take messages.")));
    assert.deepEqual(buttonsOf(container), [["Withdraw", null]], "nothing goes to a session that can't take messages");
    await act(() => root.unmount());
  });
}

test("a warning that a message may have arrived is said in one short line where other notices stand with it, and in full where it's alone", async () => {
  const refusal = (sentence: string, mayHaveArrived: boolean) => ({ kind: "refused", sentence, detail: "", ...(mayHaveArrived ? { mayHaveArrived } : {}) }) as const;
  const first = refusal("The first try may have arrived.", true);
  const second = refusal("The second try may have arrived.", true);
  const newer = refusal("The session is busy.", false);
  const cannot = "It can't take messages.";
  for (const [blocked, warnings, says] of [
    [null, [first], first.sentence],
    [null, [first, newer], `${MAY_HAVE_ARRIVED}\n${newer.sentence}\n\n${first.sentence}`],
    [null, [first, second], `${MAY_HAVE_ARRIVED}\n\n${second.sentence}\n\n${first.sentence}`],
    [null, [first, second, newer], `${MAY_HAVE_ARRIVED}\n${newer.sentence}\n\n${second.sentence}\n\n${first.sentence}`],
    [cannot, [first], `${cannot}\n${MAY_HAVE_ARRIVED}\n\n${first.sentence}`],
    [cannot, [first, newer], `${cannot}\n${MAY_HAVE_ARRIVED}\n${newer.sentence}\n\n${first.sentence}`],
    [cannot, [newer], `${cannot}\n\n${newer.sentence}`],
  ] as const) {
    const drafts = typed("heron");
    drafts.change("d1", () => ({ warnings }));
    const { container, root } = await render(<MessageBox taskId="d1" fetchFn={async () => reply(200, {})} mark="your_turn" blocked={blocked} drafts={drafts} />);
    const notes = elements(container).find((e) => e.hasClass("message-notes"));
    const text = notes === undefined ? undefined : (elements(notes).find((e) => e.hasClass("cut-text")) ?? notes).textContent;
    assert.equal(text, says);
    await act(() => root.unmount());
  }
});

// NowCore is bunki-core for one held message that's sent at once: it notes what
// the page asks, and answers a send once it's let go.
class NowCore {
  asked: string[] = [];
  changed = 0;
  go = () => {};
  private readonly gone = new Promise<void>((resolve) => {
    this.go = resolve;
  });

  constructor(
    private readonly status: number,
    private readonly answer: unknown,
  ) {}

  readonly fetchFn: Fetch = async (input, init) => {
    this.asked.push([init?.method, input, init?.body].filter((part) => part !== undefined).join(" "));
    if (init?.method === "DELETE") {
      return reply(200, { text: "heron" });
    }
    await this.gone;
    return reply(this.status, this.answer);
  };

  box(held: Held | undefined, mark: Mark = "working", drafts?: Drafts, items?: Item[], waitsId?: string): ReactNode {
    return <MessageBox taskId="d1" fetchFn={this.fetchFn} mark={mark} held={held} drafts={drafts} items={items} waits={waitsId === undefined ? undefined : "permission"} waitsId={waitsId} onChanged={() => this.changed++} />;
  }
}

for (const [label, mark, waitsId, body] of [
  [INTERRUPT_NOW, "working", undefined, '{"mode":"interrupt","request":""}'],
  [DECLINE_AND_SEND, "waiting", "r7", '{"mode":"decline","request":"r7"}'],
] as const) {
  test(`${label}${waitsId === undefined ? "" : " on a request"} sends the message once by its id, and it says Sending until the list has what came of it`, async () => {
    const core = new NowCore(200, { result: "delivered", declined: [] });
    const { container, root } = await render(core.box(waiting, mark, undefined, undefined, waitsId));
    const button = elements(container).find((e) => e.textContent === label && e.localName === "button")!;
    await act(async () => {
      button.dispatchEvent(new FakeEvent("click"));
    });
    assert.deepEqual(core.asked, [`POST /api/tasks/d1/held/m1/send ${body}`]);
    assert.ok(bubbleOf(container)?.textContent.endsWith("Sending"), container.textContent);
    assert.deepEqual(buttonsOf(container), [], "nothing to press twice");
    assert.equal(core.changed, 0);
    core.go();
    await settle();
    assert.equal(core.changed, 1, "the list is read again");
    assert.ok(bubbleOf(container)?.textContent.endsWith("Sending"), "the list the page has is older than the answer");
    await act(async () => root.render(core.box({ ...waiting, state: "delivered" }, "working")));
    await settle();
    assert.ok(bubbleOf(container)?.textContent.endsWith("Sent"), container.textContent);
    assert.equal(core.asked.filter((one) => one.startsWith("POST")).length, 1);
    await act(() => root.unmount());
  });
}

for (const [label, mark, waitsId] of [
  [INTERRUPT_NOW, "working", undefined],
  [DECLINE_AND_SEND, "waiting", "r7"],
] as const) {
  test(`${label} pressed twice before the first answer sends once`, async () => {
    const core = new NowCore(200, { result: "delivered", declined: [] });
    const { container, root } = await render(core.box(waiting, mark, undefined, undefined, waitsId));
    const button = () => elements(container).find((e) => e.textContent === label && e.localName === "button");
    assert.ok(button(), label);
    for (let press = 0; press < 2; press++) {
      await act(async () => void button()?.dispatchEvent(new FakeEvent("click")));
    }
    core.go();
    await settle();
    const sends = core.asked.filter((one) => one.startsWith("POST"));
    assert.equal(sends.length, 1, `${sends.length} sends where one was expected: ${sends.join(", ")}`);
    await act(() => root.unmount());
  });
}

// The other request is drawn right after the press, before anything the send could wait for.
test(`${DECLINE_AND_SEND} names the request it was pressed for, though another takes its place before the message goes out`, async () => {
  const core = new NowCore(200, { result: "delivered", declined: [] });
  const { container, root } = await render(core.box(waiting, "waiting", undefined, undefined, "r7"));
  const button = elements(container).find((e) => e.textContent === DECLINE_AND_SEND && e.localName === "button")!;
  await act(async () => {
    button.dispatchEvent(new FakeEvent("click"));
    flushSync(() => root.render(core.box(waiting, "waiting", undefined, undefined, "r8")));
    for (let look = 0; look < 100 && core.asked.length === 0; look++) {
      await new Promise((resolve) => setTimeout(resolve, 1));
    }
  });
  core.go();
  await settle();
  assert.deepEqual(core.asked, ['POST /api/tasks/d1/held/m1/send {"mode":"decline","request":"r7"}'], "r8 came after the press");
  await act(() => root.unmount());
});

// The answer to the press alone has the page read again, so a declined request's
// card goes without waiting for the timer.
for (const declined of [true, false]) {
  test(`"Decline and send" ${declined ? "says that the request was declined" : "that declined no request says nothing of one"}, and has the page read again`, async () => {
    const core = new NowCore(200, { result: "delivered", declined: [], ...(declined ? { request_declined: true } : {}) });
    core.go();
    const { container, root } = await render(core.box(waiting, "waiting", undefined, undefined, "r7"));
    await clickButton(container, DECLINE_AND_SEND);
    assert.deepEqual(core.asked, ['POST /api/tasks/d1/held/m1/send {"mode":"decline","request":"r7"}']);
    assert.equal(core.changed, 1, "the page is read again");
    await act(async () => root.render(core.box({ ...waiting, state: "delivered" }, "working")));
    await settle();
    assert.ok(container.textContent.includes("Sent: please continue"), container.textContent);
    assert.equal(container.textContent.includes(REQUEST_DECLINED), declined, container.textContent);
    await act(() => root.unmount());
  });
}

// Three lines of the notice show, and a text of three lines fills them alone.
test("that the request was declined stands before the sent text, so a text of three lines doesn't push it behind Show all", async (t) => {
  const lines = (el: FakeElement) => (el.hasClass("cut-text") ? el.textContent.split("\n").length : 0);
  for (const [name, height] of [["scrollHeight", (el: FakeElement) => 20 * lines(el)], ["clientHeight", (el: FakeElement) => 20 * Math.min(3, lines(el))]] as const) {
    const laid = Object.getOwnPropertyDescriptor(FakeElement.prototype, name);
    t.after(() => (laid === undefined ? Reflect.deleteProperty(FakeElement.prototype, name) : Object.defineProperty(FakeElement.prototype, name, laid)));
    Object.defineProperty(FakeElement.prototype, name, {
      configurable: true,
      get(this: FakeElement) {
        return height(this);
      },
    });
  }
  const core = new NowCore(200, { result: "delivered", declined: [], request_declined: true });
  core.go();
  const long = { ...waiting, text: "first\nsecond\nthird" };
  const { container, root } = await render(core.box(long, "waiting", undefined, undefined, "r7"));
  await clickButton(container, DECLINE_AND_SEND);
  await act(async () => root.render(core.box({ ...long, state: "delivered" }, "working")));
  await settle();
  const notice = elements(container).find((e) => e.hasClass("cut-text"))!;
  assert.deepEqual(notice.textContent.split("\n"), [REQUEST_DECLINED, "Sent: first", "second", "third"]);
  assert.ok(elements(container).some((e) => e.localName === "button" && e.textContent === "Show all"), "the text is cut, and the sentence is in its first line");
  await act(() => root.unmount());
});

test("a message bunki-core left waiting shows as waiting again, with why, and its button can be pressed again", async () => {
  const core = new NowCore(200, { result: "held", reason: "waiting", declined: [] });
  core.go();
  const { container, root } = await render(core.box(waiting));
  await clickButton(container, INTERRUPT_NOW);
  assert.equal(elements(container).find((e) => e.hasClass("held-notice"))?.textContent, HELD_WAITS);
  await act(async () => root.render(core.box({ ...waiting }, "waiting", undefined, undefined, "r7")));
  assert.deepEqual(buttonsOf(container), [[DECLINE_AND_SEND, DECLINES_REQUEST], ["Withdraw", null]]);
  await act(() => root.unmount());
});

test("as the session comes to wait in its terminal, the button that sends at once goes, its focus to the field, and Withdraw keeps its own", async () => {
  for (const [label, field] of [[INTERRUPT_NOW, true], ["Withdraw", false]] as const) {
    const core = new NowCore(200, {});
    const { container, root } = await render(core.box(waiting));
    const button = elements(container).find((e) => e.localName === "button" && e.textContent === label)!;
    const box = textarea(container);
    // The tests' DOM moves no focus of its own.
    Reflect.set(box, "focus", () => (dom.document.activeElement = box));
    dom.document.activeElement = button;
    await act(async () => root.render(core.box(waiting, "waiting")));
    assert.deepEqual(buttonsOf(container), [["Withdraw", null]]);
    assert.ok(dom.document.activeElement === (field ? box : button), label);
    assert.deepEqual(core.asked, []);
    await act(() => root.unmount());
  }
});

test("a message that couldn't be sent at once goes back to the box with the reason, after what's there", async () => {
  const sentence = "Claude Code no longer has this session's transcript.";
  const core = new NowCore(200, { result: "refused", reason: "transcript-gone", sentence, detail: "" });
  core.go();
  const drafts = typed("kestrel");
  const { container, root } = await render(core.box(waiting, "working", drafts));
  await clickButton(container, INTERRUPT_NOW);
  assert.equal(boxText(container), "kestrel", "only the list's message brings its text");
  await act(async () => root.render(core.box({ ...waiting, state: "returned", text: "heron", sentence }, "your_turn", drafts)));
  await settle();
  assert.equal(boxText(container), "kestrel\n\nheron");
  assert.equal(container.textContent.split(sentence).length - 1, 1, "the reason shows once");
  assert.equal(bubbleOf(container), undefined);
  assert.deepEqual(core.asked.slice(1), ["DELETE /api/tasks/d1/held?message=m1"], "it's sent once, and taken back once");
  await act(() => root.unmount());
});

for (const [status, answer, what, says] of [
  [404, {}, "gone or taken back meanwhile", false],
  [409, { reason: "sending" }, "already on its way", false],
  [500, { reason: "held-not-kept" }, "one bunki-core couldn't note as being sent", true],
  [502, {}, "one that got no answer", true],
] as const) {
  test(`a press on a message that's ${what} sends nothing else and leaves the box as it is`, async () => {
    const core = new NowCore(status, answer);
    core.go();
    const { container, root } = await render(core.box(waiting, "working", typed("kestrel")));
    await clickButton(container, INTERRUPT_NOW);
    assert.equal(core.asked.length, 1);
    assert.equal(boxText(container), "kestrel");
    assert.equal(container.textContent.includes("bunki didn't send this message."), says, container.textContent);
    assert.equal(buttonsOf(container).length, says ? 2 : 0, "only one that still waits for certain has its buttons at once");
    assert.equal(core.changed, says ? 0 : 1);
    await act(() => root.unmount());
  });
}

test("the message at the conversation's end goes as the conversation shows it as an ordinary one, not for the same words sent before", async () => {
  const held: Held = { ...waiting, state: "delivered", last_attempt: "2026-12-01T10:20:00Z" };
  const prompt = (time: string, over: Partial<Item> = {}): Item => ({ id: "p", kind: "prompt", time, text: `${waiting.text}\n`, ...over });
  assert.equal(recorded([prompt("2026-12-01T10:20:01Z")], held), true);
  assert.equal(recorded([prompt("2026-12-01T10:19:59Z")], held), false, "said before");
  assert.equal(recorded([prompt("2026-12-01T10:20:01Z", { kind: "message" })], held), false, "the session's own words");
  assert.equal(recorded([prompt("2026-12-01T10:20:01Z", { text: "please" })], held), false);
  assert.equal(recorded(undefined, held), false);
  const core = new NowCore(200, {});
  const { container, root } = await render(core.box(held, "working", undefined, [prompt("2026-12-01T10:19:59Z")]));
  assert.ok(bubbleOf(container)?.textContent.endsWith("Sent"));
  await act(async () => root.render(core.box(held, "working", undefined, [prompt("2026-12-01T10:20:01Z")])));
  assert.equal(bubbleOf(container), undefined, "it would show twice");
  // One that waits shows even beside the same words.
  await act(async () => root.render(core.box(waiting, "working", undefined, [prompt("2026-12-01T10:20:01Z")])));
  assert.equal(buttonsOf(container).length, 2);
  await act(() => root.unmount());
});

for (const label of [INTERRUPT_NOW, "Withdraw"]) {
  test(`${label} pressed from the keyboard leaves the focus in the message field as the buttons go`, async () => {
    const core = new NowCore(200, { result: "delivered", declined: [] });
    core.go();
    const { container, root } = await render(core.box(waiting));
    const button = elements(container).find((e) => e.textContent === label && e.localName === "button")!;
    const field = textarea(container);
    // The tests' DOM moves no focus of its own.
    Reflect.set(field, "focus", () => (dom.document.activeElement = field));
    dom.document.activeElement = button;
    await clickButton(container, label);
    await act(async () => root.render(core.box(undefined)));
    assert.ok(dom.document.activeElement === field, "the focus is on nothing");
    await act(() => root.unmount());
  });
}

test("Withdraw pressed twice asks once, and can hold the focus meanwhile", async () => {
  let asked = 0;
  let answer = () => {};
  const answered = new Promise<void>((resolve) => {
    answer = resolve;
  });
  const fetchFn: Fetch = async () => {
    asked++;
    await answered;
    return reply(200, { text: "heron" });
  };
  const { container, root } = await render(<MessageBox taskId="d1" fetchFn={fetchFn} mark="working" held={waiting} />);
  await clickButton(container, "Withdraw");
  const button = elements(container).find((e) => e.textContent === "Withdraw" && e.localName === "button")!;
  assert.equal(button.hasAttribute("disabled"), false, "a browser takes the focus off a disabled button");
  assert.equal(button.getAttribute("aria-disabled"), "true");
  await clickButton(container, "Withdraw");
  assert.equal(asked, 1);
  await act(async () => answer());
  await settle();
  assert.equal(boxText(container), "heron");
  await act(() => root.unmount());
});

test("a message that comes, waits and goes leaves the focus where it was", async () => {
  const core = new NowCore(200, {});
  const { container, root } = await render(core.box(waiting));
  let focused = 0;
  Reflect.set(textarea(container), "focus", () => focused++);
  dom.document.activeElement = dom.document.body;
  await act(async () => root.render(core.box({ ...waiting, state: "sending" })));
  await act(async () => root.render(core.box(undefined)));
  assert.equal(focused, 0);
  await act(() => root.unmount());
});

test("two messages held one after the other stand as one, with a blank line between them and the buttons once", async () => {
  const core = new NowCore(200, {});
  const joined = { ...waiting, text: `${waiting.text}\n\nand the tests` };
  const { container, root } = await render(core.box(joined));
  assert.equal(elements(container).filter((e) => e.hasClass("held")).length, 1);
  assert.equal(elements(bubbleOf(container)!).find((e) => e.hasClass("text"))?.textContent, joined.text);
  assert.deepEqual(buttonsOf(container).map(([name]) => name), [INTERRUPT_NOW, "Withdraw"]);
  await act(() => root.unmount());
});
