// Held messages: the two ways to send while a task works, the held strip with its
// withdraw control, a returned message coming back to the box, a delivered
// one shown once, and the list's notices.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { sendMessage, withdrawHeld, type Fetch } from "../src/api";
import { Drafts } from "../src/drafts";
import {
  afterSend,
  DECLINES,
  DECLINES_REQUEST,
  GOES_THEN,
  HELD_BUSY,
  HELD_WAITS,
  HeldView,
  MessageBox,
  NoticeView,
  REQUEST_DECLINED,
  sendMode,
  TURNS_DOWN,
  WAITS,
  withText,
  WITHDRAW_FAILED,
  WORKS,
} from "../src/MessageBox";
import { HELD_UNREADABLE, TaskList } from "../src/TaskList";
import type { Held, TaskList as TaskListDoc } from "../src/types";
import { elements, FakeEvent, installDom, type FakeElement } from "./dom";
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

test("while the session works the arrow holds a message, and a button that's there once there's text interrupts", () => {
  assert.equal(sendMode("working", false), "hold");
  assert.equal(sendMode("working", true), "interrupt");
  assert.equal(sendMode("waiting", false), "hold");
  assert.equal(sendMode("waiting", true), "decline");
  assert.equal(sendMode(null, false), "now");
  assert.equal(sendMode(null, true), "now");

  const box = (mark: "working" | "your_turn", text: string) =>
    renderToStaticMarkup(<MessageBox taskId="d1" fetchFn={async () => reply(200, {})} mark={mark} drafts={typed(text)} />).replaceAll("&#x27;", "'");
  assert.ok(box("working", "heron").includes(WORKS), box("working", "heron"));
  assert.ok(box("working", "heron").includes("Interrupt and send"));
  for (const nothing of ["", " \n "]) {
    assert.ok(box("working", nothing).includes(WORKS), "the line shows before anything is typed");
    assert.ok(!box("working", nothing).includes("Interrupt and send"), "with nothing to send there's no button");
  }
  assert.ok(!box("your_turn", "heron").includes(GOES_THEN) && !box("your_turn", "heron").includes("and send"), box("your_turn", "heron"));
  assert.ok(!box("working", "heron").includes("radio"), "no choice to make first");
});

// The line and the button's description follow the mark, and an open card says
// what the session waits for before the next list does.
for (const [mark, waits, line, label, does] of [
  ["working", undefined, WORKS, "Interrupt and send", null],
  ["waiting", undefined, WAITS, "Decline and send", DECLINES],
  ["waiting", "question", WAITS, "Decline and send", TURNS_DOWN],
  ["waiting", "permission", WAITS, "Decline and send", DECLINES_REQUEST],
  ["working", "question", WAITS, "Decline and send", TURNS_DOWN],
  ["your_turn", "permission", WAITS, "Decline and send", DECLINES_REQUEST],
] as const) {
  test(`marked ${mark}, with ${waits === undefined ? "no card" : `a ${waits}`}, the line and the button say what sending does`, async () => {
    const { container, root } = await render(<MessageBox taskId="d1" fetchFn={async () => reply(200, {})} mark={mark} waits={waits} drafts={typed("heron")} />);
    const button = elements(container).find((e) => e.localName === "button" && e.textContent === label);
    assert.ok(button, container.textContent);
    assert.equal(button.getAttribute("title"), does);
    const arrow = arrowOf(container);
    const said = elements(container).find((e) => e.getAttribute("id") === arrow.getAttribute("aria-describedby"));
    assert.equal(said?.textContent, line, "the arrow is described by the line");
    await act(() => root.unmount());
  });
}

test("Tab goes from the field to the arrow and then to the button", async () => {
  const { container, root } = await render(<MessageBox taskId="d1" fetchFn={async () => reply(200, {})} mark="working" drafts={typed("heron")} />);
  const stops = elements(container).filter((e) => ["textarea", "button"].includes(e.localName));
  assert.deepEqual(stops.map((e) => e.getAttribute("aria-label") ?? e.textContent), ["Message", "Send", "Interrupt and send"]);
  assert.ok(stops.every((e) => !e.hasAttribute("tabindex")));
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

test("the held strip shows a waiting message with a withdraw control, and a sending one without", () => {
  const html = renderToStaticMarkup(<HeldView held={waiting} withdrawing={false} onWithdraw={() => {}} />);
  assert.ok(html.includes("Goes when this turn ends"), html);
  assert.ok(html.includes("please continue"), html);
  assert.ok(html.includes(">Withdraw</button>"), html);
  const sending = renderToStaticMarkup(<HeldView held={{ ...waiting, state: "sending" }} withdrawing={false} onWithdraw={() => {}} />);
  assert.ok(!sending.includes("Withdraw"), sending);
  assert.ok(sending.includes("Sending") && !sending.includes("Goes when"), sending);
  assert.equal(renderToStaticMarkup(<HeldView held={{ ...waiting, state: "delivered" }} withdrawing={false} onWithdraw={() => {}} />), "");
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

// render mounts a message box and lets its effects and fetches settle.
async function render(node: React.ReactNode) {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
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
  const strip = elements(container).find((e) => e.hasClass("held"));
  assert.ok(strip?.textContent.includes(waiting.text), container.textContent);
  assert.ok(!button.hasAttribute("disabled"), "it can be tried again");
  assert.equal(Reflect.get(textarea(container), "value"), "", "nothing is put in the box");
  await act(() => root.unmount());
});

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

// sendAtOnce types text and presses the button beside the line.
async function sendAtOnce(container: FakeElement, text: string, label: string) {
  await typeIn(container, text);
  await clickButton(container, label);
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
    await sendAtOnce(container, "stop and look at the logs", "Interrupt and send");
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
  await sendAtOnce(container, "stop and look at the logs", "Interrupt and send");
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

test("a message held as the line said shows no notice, and the page is read again so the message shows", async () => {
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
  await sendAtOnce(container, "stop and look at the logs", "Interrupt and send");
  const why = () => elements(container).find((e) => e.hasClass("held-notice"))?.textContent;
  assert.equal(why(), HELD_BUSY);
  await act(async () => root.render(box("waiting")));
  assert.equal(why(), HELD_WAITS);
  await act(() => root.unmount());
});

test("while a message is on its way both buttons are off, and a screen reader hears Sending", async () => {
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
  assert.equal(off(), 2);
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
  await sendAtOnce(container, "stop and look at the logs", "Interrupt and send");
  assert.equal(Reflect.get(textarea(container), "value"), "stop and look at the logs");
  await clickButton(container, "Interrupt and send");
  await clickButton(container, "Interrupt and send");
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

// The button means what the mark says now (bunki#44): interrupting while
// Working and declining while Waiting. As the mark changes the text stays, the
// arrow still doesn't interrupt or decline, and the button is another one to
// the guard over late presses (settle.tsx), which looks at its key.
for (const [from, before, to, after, mode] of [
  ["working", "Interrupt and send", "your_turn", null, "now"],
  ["working", "Interrupt and send", "waiting", "Decline and send", "hold"],
  ["waiting", "Decline and send", "working", "Interrupt and send", "hold"],
] as const) {
  test(`with a text typed, "${before}" ${after === null ? "goes" : `makes way for "${after}"`} once the mark goes from ${from} to ${to}, and the text stays`, async () => {
    const modes: string[] = [];
    const fetchFn: Fetch = async (_input, init) => {
      modes.push((JSON.parse(String(init?.body)) as { mode: string }).mode);
      return reply(200, { result: "held", declined: [] });
    };
    const box = (mark: "working" | "waiting" | "your_turn") => <MessageBox taskId="d1" fetchFn={fetchFn} mark={mark} />;
    const { container, root } = await render(box(from));
    await typeIn(container, "stop and look at the logs");
    const atOnce = () => elements(container).filter((e) => e.localName === "button" && e.hasClass("message-at-once"));
    assert.deepEqual(atOnce().map((e) => e.textContent), [before]);
    const key = atOnce()[0]!.getAttribute("data-settles");
    assert.ok(key !== null && key !== "", "the guard knows the button");
    await act(async () => {
      root.render(box(to));
    });
    assert.deepEqual(atOnce().map((e) => e.textContent), after === null ? [] : [after]);
    assert.ok(atOnce().every((e) => e.getAttribute("data-settles") !== key), "to the guard it's another button");
    assert.equal(Reflect.get(textarea(container), "value"), "stop and look at the logs");
    await sendFrom(container, "stop and look at the logs");
    assert.deepEqual(modes, [mode]);
    await act(() => root.unmount());
  });
}

// A message already sent keeps the meaning it had at the press, whatever the
// mark does before the answer.
for (const [from, label, to, sent] of [
  ["working", "Interrupt and send", "waiting", "interrupt"],
  ["waiting", "Decline and send", "working", "decline"],
] as const) {
  test(`a message sent with "${label}" goes as that when the mark turns ${to} before the answer, and a retry of it by the arrow holds`, async () => {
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
    const { container, root } = await render(box(from));
    await sendAtOnce(container, "stop and look at the logs", label);
    await act(async () => {
      root.render(box(to));
    });
    assert.deepEqual(modes, [sent], "sent once, as pressed");
    await act(async () => answer());
    await settle();
    assert.equal(Reflect.get(textarea(container), "value"), "stop and look at the logs");
    await sendFrom(container, "stop and look at the logs");
    assert.deepEqual(modes, [sent, "hold"]);
    await act(() => root.unmount());
  });
}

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

test("Withdraw takes out the message the strip shows, not one held since", async () => {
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

// "Decline and send" on a Waiting task posts the decline mode, never the
// interrupt, and a delivered answer that declined the task's permission
// request says so in the box's notice and has the page read again at once,
// so the card goes without waiting for the timer. A delivery that declined
// nothing doesn't.
test("Decline and send on a Waiting task sends without interrupting and says the request was declined", async () => {
  const modes: string[] = [];
  let declined = true;
  const fetchFn: Fetch = async (_input, init) => {
    modes.push((JSON.parse(String(init?.body)) as { mode: string }).mode);
    return reply(200, declined ? { result: "delivered", declined: [], request_declined: true } : { result: "delivered", declined: [] });
  };
  let changed = 0;
  const { container, root } = await render(
    <MessageBox taskId="d1" fetchFn={fetchFn} mark="waiting" onChanged={() => changed++} />,
  );
  await sendAtOnce(container, "skip the deploy", "Decline and send");
  assert.deepEqual(modes, ["decline"]);
  assert.ok(container.textContent.includes("Sent: skip the deploy"), container.textContent);
  assert.ok(container.textContent.includes(REQUEST_DECLINED), container.textContent);
  assert.equal(changed, 1, "a declined request didn't have the page read again");
  declined = false;
  await sendAtOnce(container, "and the release", "Decline and send");
  assert.ok(!container.textContent.includes(REQUEST_DECLINED), container.textContent);
  assert.equal(changed, 1, "a delivery that declined nothing had the page read again");
  await act(() => root.unmount());
});

for (const [mark, label] of [["working", "Interrupt and send"], ["waiting", "Decline and send"]] as const) {
  test(`${label} leaves the focus in the message field once the send has answered, unless the person put it elsewhere`, async () => {
    let answer = (_: Response) => {};
    const { container, root } = await render(<MessageBox taskId="d1" fetchFn={() => new Promise<Response>((done) => (answer = done))} mark={mark} />);
    const field = container.querySelectorAll("textarea")[0]!;
    const page = field.ownerDocument!;
    let focused = 0;
    Reflect.set(field, "focus", (how?: FocusOptions) => {
      assert.equal(how?.preventScroll, true, "the focus would scroll the field into view");
      focused++;
    });
    const answered = (body: unknown) => act(async () => answer(reply(200, body)));
    await sendAtOnce(container, "stop here", label);
    assert.equal(focused, 0, "a held-down Enter would type into the text that's being sent");
    await answered({ result: "delivered", declined: [] });
    assert.equal(focused, 1, "the button went, and the focus with it");

    // A refused send keeps the text and so the button, which may still have the focus.
    await sendAtOnce(container, "and here", label);
    page.activeElement = container.querySelectorAll("button").find((b) => b.textContent === label)!;
    await answered({ result: "refused", reason: "busy", sentence: "The session is busy.", detail: "" });
    assert.equal(focused, 2, "the focus stayed on the button");

    page.activeElement = page.createElement("a");
    await clickButton(container, label);
    await answered({ result: "delivered", declined: [] });
    page.activeElement = page.body;
    assert.equal(focused, 2, "the focus was taken from where the person put it");
    await act(() => root.unmount());
  });
}

test("sendMessage reads whether a delivered message declined the request", async () => {
  const declined = await sendMessage(async () => reply(200, { result: "delivered", declined: [], request_declined: true }), "d1", "x", "decline");
  assert.deepEqual(declined, { result: "delivered", declined: [], requestDeclined: true });
  const plain = await sendMessage(async () => reply(200, { result: "delivered", declined: [] }), "d1", "x", "decline");
  assert.deepEqual(plain, { result: "delivered", declined: [] });
  const sent = renderToStaticMarkup(<NoticeView notice={{ kind: "sent", text: "x", declined: [] }} />);
  assert.ok(!sent.includes(REQUEST_DECLINED), sent);
});
