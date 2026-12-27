// Held messages: the send choice while a task works, the held strip with its
// withdraw control, a returned message coming back to the box, a delivered
// one shown once, and the list's notices.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { sendMessage, withdrawHeld, type Fetch } from "../src/api";
import { Drafts } from "../src/drafts";
import { afterSend, HELD_BUSY, HELD_BUSY_UNKNOWN, HELD_CHOSEN, HELD_CHOSEN_UNKNOWN, HELD_ELSEWHERE, HELD_UNKNOWN, HeldView, MessageBox, NoticeView, REQUEST_DECLINED, sendMode, withText } from "../src/MessageBox";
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
  // bunki may know what an unlisted session is doing and send the message, or not.
  // The row promises neither, and speaks of no sending where only Withdraw is.
  assert.ok(html.includes(HELD_ELSEWHERE), html);
  assert.ok(!/can&#x27;t tell|turn ends|[Ss]ending/.test(html), html);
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

// While bunki can't tell what the session is doing it sends no held message
// itself. The strip says so, and Send anyway takes the message out and sends it,
// and leaves what's typed in the box.
test("a message held because the session's status can't be read says so and can be sent anyway", async () => {
  for (const [name, answer, left] of [
    ["delivered", reply(200, { result: "delivered", declined: [] }), "kestrel"],
    ["not sent", reply(502, {}), `${waiting.text}\n\nkestrel`],
  ] as const) {
    const asked: string[] = [];
    const fetchFn: Fetch = async (input, init) => {
      asked.push(`${init?.method} ${input} ${init?.body ?? ""}`.trim());
      return init?.method === "DELETE" ? reply(200, { text: waiting.text }) : answer;
    };
    const drafts = new Drafts();
    drafts.change("d1", () => ({ text: "kestrel" }));
    const { container, root } = await render(<MessageBox taskId="d1" fetchFn={fetchFn} mark="unknown" held={waiting} drafts={drafts} />);
    assert.ok(container.textContent.includes(HELD_UNKNOWN), container.textContent);
    assert.ok(!container.textContent.includes("Waiting to be sent when the turn ends"), container.textContent);
    const button = elements(container).find((e) => e.tagName.toLowerCase() === "button" && e.textContent === "Send anyway");
    assert.ok(button);
    await act(async () => {
      button.dispatchEvent(new FakeEvent("click"));
    });
    await settle();
    assert.deepEqual(asked, ["DELETE /api/tasks/d1/held?message=m1", `POST /api/tasks/d1/messages ${JSON.stringify({ text: waiting.text, mode: "now" })}`], name);
    assert.equal(Reflect.get(textarea(container), "value"), left, name);
    await act(() => root.unmount());
  }
  for (const props of [{ mark: "working" }, { mark: "unknown", lost: true }, { mark: "unknown", blocked: "No." }] as const) {
    const html = renderToStaticMarkup(<MessageBox taskId="d1" fetchFn={async () => reply(200, {})} held={waiting} {...props} />);
    assert.ok(!html.includes("Send anyway") && !html.includes("can&#x27;t tell"), html);
    assert.equal(html.includes("Waiting to be sent when the turn ends"), props.mark === "working", html);
  }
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

// NoStatusCore holds d1's message as bunki-core does for a session whose status never
// comes: a send is held while busy is set, and the list then shows it as waiting.
class NoStatusCore {
  held: Held | undefined;
  busy = true;
  sent: string[] = [];
  private count = 0;

  readonly fetchFn: Fetch = async (_input, init) => {
    if (init?.method === "DELETE") {
      const taken = this.held;
      this.held = undefined;
      return taken === undefined ? reply(404, {}) : reply(200, { text: taken.text });
    }
    const { text, mode } = JSON.parse(String(init?.body)) as { text: string; mode: string };
    if (this.busy || mode === "hold") {
      this.held = { ...waiting, id: `n${++this.count}`, text };
      return reply(200, { result: "held", declined: [] });
    }
    this.sent.push(text);
    return reply(200, { result: "delivered", declined: [] });
  };
}

function button(container: FakeElement, label: string): FakeElement | undefined {
  return elements(container).find((e) => e.tagName.toLowerCase() === "button" && e.textContent === label);
}

// noPromise checks that nothing on show says the message goes by itself.
function noPromise(container: FakeElement, when: string) {
  for (const promise of ["turn ends", "sends", HELD_BUSY, HELD_CHOSEN]) {
    assert.ok(!container.textContent.includes(promise), `${when}: ${container.textContent}`);
  }
}

test("for a session with no status, Send anyway is there as soon as a message is held, and nothing promises to send it", async () => {
  const core = new NoStatusCore();
  const box = () => <MessageBox taskId="d1" fetchFn={core.fetchFn} mark="unknown" held={core.held} />;
  const { container, root } = await render(box());
  const listRead = async () => {
    await act(async () => {
      root.render(box());
    });
    await settle();
  };
  await sendFrom(container, "heron");
  assert.ok(container.textContent.includes(HELD_BUSY_UNKNOWN), container.textContent);
  noPromise(container, "before the list is read");
  await listRead();
  assert.ok(container.textContent.includes(HELD_UNKNOWN), container.textContent);
  assert.ok(button(container, "Send anyway"), "no Send anyway in the first list that has the message");
  noPromise(container, "in the first list");

  await clickButton(container, "Send anyway");
  await listRead();
  assert.deepEqual(core.sent, []);
  assert.ok(container.textContent.includes(HELD_BUSY_UNKNOWN), container.textContent);
  assert.ok(button(container, "Send anyway"), "no Send anyway once niwa was busy again");
  noPromise(container, "once niwa was busy again");

  core.busy = false;
  await clickButton(container, "Send anyway");
  await listRead();
  assert.deepEqual(core.sent, ["heron"]);
  assert.ok(!container.textContent.includes(HELD_UNKNOWN), container.textContent);
  await act(() => root.unmount());
});

// The notice goes by what the session's mark is now, whichever way the message came
// to be held.
for (const [name, choice, known, unknown] of [
  ["niwa was busy", "Interrupt and send", HELD_BUSY, HELD_BUSY_UNKNOWN],
  ["the person chose to wait", "Send when the turn ends", HELD_CHOSEN, HELD_CHOSEN_UNKNOWN],
] as const) {
  test(`the notice of a message held since ${name} stays true as the mark changes`, async () => {
    const core = new NoStatusCore();
    const box = (mark: "working" | "unknown" | "your_turn") => <MessageBox taskId="d1" fetchFn={core.fetchFn} mark={mark} />;
    const { container, root } = await render(box("working"));
    await pickMode(container, choice);
    await sendFrom(container, "heron");
    for (const [mark, want] of [
      ["working", known],
      ["unknown", unknown],
      ["working", known],
    ] as const) {
      await act(async () => {
        root.render(box(mark));
      });
      assert.ok(container.textContent.includes(want), `${mark}: ${container.textContent}`);
      if (mark === "unknown") {
        noPromise(container, mark);
      }
    }
    await act(() => root.unmount());
  });
}

test("Send does nothing while Send anyway takes the message out, also in a box opened again, and each text goes once", async () => {
  const sent: string[] = [];
  let taken = () => {};
  const taking = new Promise<void>((resolve) => {
    taken = resolve;
  });
  const fetchFn: Fetch = async (_input, init) => {
    if (init?.method === "DELETE") {
      await taking;
      return reply(200, { text: "heron" });
    }
    sent.push((JSON.parse(String(init?.body)) as { text: string }).text);
    return reply(200, { result: "delivered", declined: [] });
  };
  const drafts = new Drafts();
  drafts.change("d1", () => ({ text: "kestrel" }));
  const box = <MessageBox taskId="d1" fetchFn={fetchFn} mark="unknown" held={{ ...waiting, text: "heron" }} drafts={drafts} />;
  const first = await render(box);
  await clickButton(first.container, "Send anyway");
  const again = await render(box);
  for (const { container } of [first, again]) {
    assert.equal(button(container, "Sending...")?.hasAttribute("disabled"), true, container.textContent);
    await sendFrom(container, "kestrel");
    await clickButton(container, "Send anyway");
  }
  assert.deepEqual(sent, []);
  taken();
  await settle();
  assert.deepEqual(sent, ["heron"]);
  assert.equal(drafts.get("d1").text, "kestrel");
  assert.equal(drafts.get("d1").sending, false);
  await sendFrom(again.container, "kestrel");
  assert.deepEqual(sent, ["heron", "kestrel"]);
  await act(() => first.root.unmount());
  await act(() => again.root.unmount());
});

test("when Send anyway can't take the message out, Send is there again", async () => {
  for (const status of [404, 500]) {
    const { container, root } = await render(<MessageBox taskId="d1" fetchFn={async () => reply(status, {})} mark="unknown" held={waiting} />);
    await clickButton(container, "Send anyway");
    assert.ok(button(container, "Send"), container.textContent);
    await act(() => root.unmount());
  }
});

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
