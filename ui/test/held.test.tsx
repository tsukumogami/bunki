// Held messages: the send choice while a task works, the held strip with its
// withdraw control, a returned message coming back to the box, a delivered
// one shown once, and the list's notices.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { sendMessage, withdrawHeld, type Fetch } from "../src/api";
import { afterSend, HELD_BUSY, HELD_CHOSEN, HeldView, MessageBox, NoticeView, REQUEST_DECLINED, sendMode, withText } from "../src/MessageBox";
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

const waiting: Held = { state: "waiting", text: "please continue\n\nand add tests", declined: [], created: "2026-12-01T10:00:00Z" };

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

test("while the task works the box offers holding, the default, and interrupting", () => {
  assert.equal(sendMode("working", "hold"), "hold");
  assert.equal(sendMode("working", "interrupt"), "interrupt");
  assert.equal(sendMode("your_turn", "hold"), "now");
  assert.equal(sendMode(undefined, "interrupt"), "now");

  const html = renderToStaticMarkup(<MessageBox taskId="d1" fetchFn={async () => reply(200, {})} mark="working" />);
  assert.ok(html.includes("Send when the turn ends"), html);
  assert.ok(html.includes("Interrupt and send"), html);
  assert.match(html, /checked="" value="hold"/);
  const idle = renderToStaticMarkup(<MessageBox taskId="d1" fetchFn={async () => reply(200, {})} mark="your_turn" />);
  assert.ok(!idle.includes("Send when the turn ends"), idle);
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

test("a held answer clears the box; a busy send says the task is still working", () => {
  assert.deepEqual(afterSend("heron", { result: "held" }, "now"), { text: "", notice: { kind: "held", busy: true } });
  assert.deepEqual(afterSend("heron", { result: "held" }, "hold"), { text: "", notice: { kind: "held", busy: false } });
  const busy = renderToStaticMarkup(<NoticeView notice={{ kind: "held", busy: true }} />);
  assert.ok(busy.includes("still working"), busy);
  assert.ok(!busy.includes("refused"), busy);
  assert.ok(HELD_BUSY.includes("holding"));
  assert.ok(renderToStaticMarkup(<NoticeView notice={{ kind: "held", busy: false }} />).includes("turn ends"));
  assert.ok(HELD_CHOSEN.length > 0);
});

test("withdrawHeld sends DELETE to the task's held path and reads the answer", async () => {
  const asked: string[] = [];
  const r = await withdrawHeld(async (input, init) => {
    asked.push(`${init?.method} ${input}`);
    return reply(200, { text: "heron" });
  }, "a/b");
  assert.deepEqual(r, { ok: true, text: "heron" });
  assert.deepEqual(asked, ["DELETE /api/tasks/a%2Fb/held"]);
  assert.deepEqual(await withdrawHeld(async () => reply(409, { reason: "sending" }), "d1"), { ok: false, reason: "sending" });
  assert.deepEqual(await withdrawHeld(async () => reply(404, {}), "d1"), { ok: false, reason: "gone" });
  assert.deepEqual(await withdrawHeld(async () => reply(403, { reason: "credential-refused" }), "d1"), {
    ok: false,
    reason: "credential",
  });
});

test("the held strip shows a waiting message with a withdraw control, and a sending one without", () => {
  const html = renderToStaticMarkup(<HeldView held={waiting} withdrawing={false} onWithdraw={() => {}} />);
  assert.ok(html.includes("Waiting to be sent when the turn ends"), html);
  assert.ok(html.includes("please continue"), html);
  assert.ok(html.includes(">Withdraw</button>"), html);
  const sending = renderToStaticMarkup(<HeldView held={{ ...waiting, state: "sending" }} withdrawing={false} onWithdraw={() => {}} />);
  assert.ok(!sending.includes("Withdraw"), sending);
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
  assert.deepEqual(asked, ["DELETE /api/tasks/d1/held"]);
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
  assert.deepEqual(asked, ["DELETE /api/tasks/d1/held"]);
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
  assert.deepEqual(asked, ["DELETE /api/tasks/d1/held"]);
  assert.equal(Reflect.get(textarea(container), "value"), waiting.text);
  await act(() => root.unmount());
});

// sendFrom types text into the box and submits its form, the way a person
// sending a message does.
async function sendFrom(container: FakeElement, text: string) {
  const box = textarea(container);
  Reflect.set(box, "value", text);
  await act(async () => {
    box.dispatchEvent(new FakeEvent("input"));
  });
  const form = elements(container).find((e) => e.tagName.toLowerCase() === "form");
  assert.ok(form);
  await act(async () => {
    form.dispatchEvent(new FakeEvent("submit"));
  });
  await settle();
}

// pickMode clicks the send-mode radio whose label is label.
async function pickMode(container: FakeElement, label: string) {
  const radio = elements(container)
    .filter((e) => e.tagName.toLowerCase() === "label" && e.textContent.includes(label))
    .flatMap((e) => elements(e))
    .find((e) => e.tagName.toLowerCase() === "input");
  assert.ok(radio, `no ${label} choice in ${container.textContent}`);
  Reflect.set(radio, "checked", true);
  await act(async () => {
    radio.dispatchEvent(new FakeEvent("click"));
  });
  await settle();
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
    await pickMode(container, "Interrupt and send");
    await sendFrom(container, "stop and look at the logs");
    await sendFrom(container, "then carry on");
    assert.deepEqual(
      modes,
      ["interrupt", "hold"],
      "the send-mode radio stays on Interrupt for the next message",
    );
    await act(() => root.unmount());
  });
}

test("a send that didn't go keeps the Interrupt choice with the text, for a retry", async () => {
  const modes: string[] = [];
  const fetchFn: Fetch = async (_input, init) => {
    modes.push((JSON.parse(String(init?.body)) as { mode: string }).mode);
    return reply(502, {});
  };
  const { container, root } = await render(<MessageBox taskId="d1" fetchFn={fetchFn} mark="working" />);
  await pickMode(container, "Interrupt and send");
  await sendFrom(container, "stop and look at the logs");
  assert.equal(Reflect.get(textarea(container), "value"), "stop and look at the logs");
  await sendFrom(container, "stop and look at the logs");
  assert.deepEqual(modes, ["interrupt", "interrupt"]);
  await act(() => root.unmount());
});

// A choice belongs to the mark it was made under (bunki#44): the same radio
// means interrupting while Working and declining while Waiting. Each case ends
// on a mark that offers the choice, since only there does a send show that it
// was put back and not just hidden.
for (const [from, label, to, back] of [
  ["working", "Interrupt and send", "your_turn", "working"],
  ["working", "Interrupt and send", "waiting", "waiting"],
  ["waiting", "Decline and send", "working", "working"],
] as const) {
  test(`"${label}" picked and not sent goes back to holding once the mark goes from ${from} to ${to}, and the text stays`, async () => {
    const modes: string[] = [];
    const fetchFn: Fetch = async (_input, init) => {
      modes.push((JSON.parse(String(init?.body)) as { mode: string }).mode);
      return reply(200, { result: "held", declined: [] });
    };
    const box = (mark: "working" | "waiting" | "your_turn") => <MessageBox taskId="d1" fetchFn={fetchFn} mark={mark} />;
    const { container, root } = await render(box(from));
    await pickMode(container, label);
    const typed = textarea(container);
    Reflect.set(typed, "value", "stop and look at the logs");
    await act(async () => {
      typed.dispatchEvent(new FakeEvent("input"));
    });
    for (const mark of [to, back]) {
      await act(async () => {
        root.render(box(mark));
      });
      assert.equal(Reflect.get(textarea(container), "value"), "stop and look at the logs", `the text at ${mark}`);
    }
    await sendFrom(container, "stop and look at the logs");
    assert.deepEqual(modes, ["hold"]);
    await act(() => root.unmount());
  });
}

// A message already sent keeps the meaning it had at the press, whatever the
// mark does before the answer; only the choice for the next one is put back.
for (const [from, label, to, sent] of [
  ["working", "Interrupt and send", "waiting", "interrupt"],
  ["waiting", "Decline and send", "working", "decline"],
] as const) {
  test(`a message sent with "${label}" goes as that when the mark turns ${to} before the answer, and a retry of it holds`, async () => {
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
    await pickMode(container, label);
    await sendFrom(container, "stop and look at the logs");
    await act(async () => {
      root.render(box(to));
    });
    assert.deepEqual(modes, [sent], "sent once, as picked");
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
  assert.deepEqual(asked, ["DELETE /api/tasks/d9/held"]);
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
  assert.deepEqual(asked, ["DELETE /api/tasks/d9/held"]);
  assert.equal(changed, 1);
  await act(() => root.unmount());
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
  await pickMode(container, "Decline and send");
  await sendFrom(container, "skip the deploy");
  assert.deepEqual(modes, ["decline"]);
  assert.ok(container.textContent.includes("Sent: skip the deploy"), container.textContent);
  assert.ok(container.textContent.includes(REQUEST_DECLINED), container.textContent);
  assert.equal(changed, 1, "a declined request didn't have the page read again");
  declined = false;
  await pickMode(container, "Decline and send");
  await sendFrom(container, "and the release");
  assert.ok(!container.textContent.includes(REQUEST_DECLINED), container.textContent);
  assert.equal(changed, 1, "a delivery that declined nothing had the page read again");
  await act(() => root.unmount());
});

test("sendMessage reads whether a delivered message declined the request", async () => {
  const declined = await sendMessage(async () => reply(200, { result: "delivered", declined: [], request_declined: true }), "d1", "x", "decline");
  assert.deepEqual(declined, { result: "delivered", declined: [], requestDeclined: true });
  const plain = await sendMessage(async () => reply(200, { result: "delivered", declined: [] }), "d1", "x", "decline");
  assert.deepEqual(plain, { result: "delivered", declined: [] });
  const sent = renderToStaticMarkup(<NoticeView notice={{ kind: "sent", text: "x", declined: [] }} />);
  assert.ok(!sent.includes(REQUEST_DECLINED), sent);
});
