// The Waiting mark: its word and diamond in the list, the heading's count, the
// hand-off notice a wait the page can't answer shows, and the message box's
// warning for a Waiting task.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { Conversation } from "../src/Conversation";
import { ATTACH_LEAD, CANT_ANSWER, COPIED, COPY_FAILED, HandOffNotice, NO_COMMAND, reasonSentences, waitSentences } from "../src/HandOffNotice";
import { MessageBox, sendMode, WAITING_WARNING } from "../src/MessageBox";
import { TaskList, waitingCount } from "../src/TaskList";
import type { HandOff, Mark, TaskEntry, TaskList as TaskListDoc } from "../src/types";
import { elements, FakeEvent, installDom, type FakeElement } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
const { createRoot } = await import("react-dom/client");

function entry(id: string, mark: Mark, extra: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: null, agent: "claude", workspace_root: "/ws", mark, ...extra };
}

function listOf(...tasks: TaskEntry[]): TaskListDoc {
  return { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks };
}

const noop = () => {};

// buttons splits the list's markup into each task's button.
function buttons(html: string): Map<string, string> {
  const out = new Map<string, string>();
  for (const m of html.matchAll(/<button[^>]*>.*?<\/button>/g)) {
    const name = /class="task-name">([^<]*)</.exec(m[0])?.[1];
    if (name !== undefined) {
      out.set(name, m[0]);
    }
  }
  return out;
}

const mixed = listOf(
  entry("asks", "waiting", { wait: { kind: "permission", card: true } }),
  entry("questions", "waiting", { wait: { kind: "question", card: false } }),
  entry("busy", "working"),
  entry("done", "your_turn"),
  entry("gone", "not_running"),
  entry("odd", "unknown"),
);

test("a Waiting task shows Waiting on you with the knocked-out diamond no other mark carries", () => {
  const b = buttons(renderToStaticMarkup(<TaskList list={mixed} selected={null} failed={false} onSelect={noop} />));
  for (const name of ["asks", "questions"]) {
    const html = b.get(name) ?? "";
    assert.match(html, /Waiting on you<\/span>/, html);
    assert.ok(html.includes("mark-asks"), html);
    assert.ok(html.includes("mark-knock"), html);
    assert.ok(html.includes('aria-hidden="true"'), html);
  }
  for (const name of ["busy", "done", "gone", "odd"]) {
    const html = b.get(name) ?? "";
    assert.ok(!html.includes("mark-asks"), `${name} has the Waiting class`);
    assert.ok(!html.includes("mark-knock"), `${name} shows the Waiting diamond`);
    assert.ok(!html.includes("Waiting on you"), `${name} says Waiting on you`);
  }
});

test("the list's heading says how many tasks wait on the person, and nothing when none do", () => {
  const html = renderToStaticMarkup(<TaskList list={mixed} selected={null} failed={false} onSelect={noop} />);
  assert.ok(html.includes(">2 waiting on you</h2>"), html);

  const one = listOf(entry("asks", "waiting", { wait: { kind: "dialog", card: false } }), entry("busy", "working"));
  assert.ok(renderToStaticMarkup(<TaskList list={one} selected={null} failed={false} onSelect={noop} />).includes(">1 waiting on you</h2>"));

  const none = listOf(entry("busy", "working"), entry("done", "your_turn"));
  assert.ok(!renderToStaticMarkup(<TaskList list={none} selected={null} failed={false} onSelect={noop} />).includes("waiting on you"));

  assert.equal(waitingCount(mixed), 2);
  assert.equal(waitingCount(mixed, true), 0, "a lost connection counts nothing");
  assert.equal(waitingCount(null), 0);
  const gone = listOf(entry("asks", "waiting", { can_message: false, message_reason: "instance-gone" }));
  assert.equal(waitingCount(gone), 0, "a task that can't take messages shows its reason, not Waiting");
});

test("the conversation header shows Waiting on you with its diamond", () => {
  const html = renderToStaticMarkup(<Conversation name="t" mark="waiting" conversation={null} state="loading" />);
  const header = /<header>.*<\/header>/.exec(html)?.[0] ?? "";
  assert.ok(header.includes("Waiting on you</span>"), header);
  assert.ok(header.includes("mark-asks"), header);
  assert.ok(header.includes("mark-knock"), header);
});

test("a hand-off notice names the wait, says the page can't answer it and shows the command", () => {
  for (const [notice, sentence, reason] of [
    [{ kind: "permission", reason: "not_held", attach: "claude attach 1a2b3c4d" }, waitSentences.permission, reasonSentences.not_held],
    [{ kind: "permission", reason: "stood_too_long", attach: "claude attach 1a2b3c4d" }, waitSentences.permission, reasonSentences.stood_too_long],
    [{ kind: "permission", reason: "not_delivered", attach: "claude attach 1a2b3c4d" }, waitSentences.permission, reasonSentences.not_delivered],
    [{ kind: "question", attach: "claude attach 1a2b3c4d" }, waitSentences.question, CANT_ANSWER],
    [{ kind: "dialog", attach: "claude attach 1a2b3c4d" }, waitSentences.dialog, CANT_ANSWER],
  ] as [HandOff, string, string][]) {
    const html = renderToStaticMarkup(<HandOffNotice notice={notice} />);
    assert.ok(html.includes(sentence), html);
    assert.ok(html.includes(reason.replace(/'/g, "&#x27;")), html);
    assert.ok(html.includes(ATTACH_LEAD), html);
    assert.ok(html.includes("<code>claude attach 1a2b3c4d</code>"), html);
    assert.ok(html.includes(">Copy</button>"), html);
    assert.ok(!html.includes(NO_COMMAND.replace(/'/g, "&#x27;")), html);
  }
});

test("a notice with no command says to use the task's own terminal and offers nothing to copy", () => {
  const html = renderToStaticMarkup(<HandOffNotice notice={{ kind: "question" }} />);
  assert.ok(html.includes(waitSentences.question), html);
  assert.ok(html.includes(NO_COMMAND.replace(/'/g, "&#x27;")), html);
  assert.ok(!html.includes("<code>"), html);
  assert.ok(!html.includes("<button"), html);
  assert.ok(!html.includes("claude attach"), html);
});

test("the command is shown as text, never as markup", () => {
  const html = renderToStaticMarkup(<HandOffNotice notice={{ kind: "dialog", attach: "claude attach <b>x</b>" }} />);
  assert.ok(html.includes("<code>claude attach &lt;b&gt;x&lt;/b&gt;</code>"), html);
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

test("Copy puts exactly the command on the clipboard and says so", async () => {
  const copied: string[] = [];
  const clipboard = {
    writeText: async (text: string) => {
      copied.push(text);
    },
  };
  const { container, root } = await render(
    <HandOffNotice notice={{ kind: "permission", reason: "not_held", attach: "claude attach 1a2b3c4d" }} clipboard={clipboard} />,
  );
  await clickButton(container, "Copy");
  assert.deepEqual(copied, ["claude attach 1a2b3c4d"]);
  assert.ok(container.textContent.includes(COPIED), container.textContent);
  await act(() => root.unmount());
});

test("a clipboard that refuses leaves the command to select by hand", async () => {
  const clipboard = {
    writeText: async () => {
      throw new Error("denied");
    },
  };
  const { container, root } = await render(<HandOffNotice notice={{ kind: "dialog", attach: "claude attach 1a2b3c4d" }} clipboard={clipboard} />);
  await clickButton(container, "Copy");
  assert.ok(container.textContent.includes(COPY_FAILED), container.textContent);
  assert.ok(container.textContent.includes("claude attach 1a2b3c4d"), container.textContent);
  await act(() => root.unmount());
});

test("for a Waiting task the box warns that sending now declines the wait, holding by default", () => {
  const html = renderToStaticMarkup(<MessageBox taskId="d1" fetchFn={async () => new Response("{}")} mark="waiting" />);
  assert.ok(html.includes(WAITING_WARNING.replace(/'/g, "&#x27;")), html);
  assert.ok(html.includes("Send when the turn ends"), html);
  assert.ok(html.includes("Decline and send"), html);
  assert.match(html, /checked="" value="hold"|value="hold" checked=""/);
  assert.ok(!html.includes("The task is working"), html);

  for (const mark of ["working", "your_turn", "not_running", "unknown"] as const) {
    const other = renderToStaticMarkup(<MessageBox taskId="d1" fetchFn={async () => new Response("{}")} mark={mark} />);
    assert.ok(!other.includes(WAITING_WARNING.replace(/'/g, "&#x27;")), `${mark} shows the Waiting warning`);
  }

  assert.equal(sendMode("waiting", "hold"), "hold");
  // "Decline and send" declines the wait with a plain retask, never an
  // interrupt.
  assert.equal(sendMode("waiting", "interrupt"), "decline");
  assert.equal(sendMode("working", "interrupt"), "interrupt");
  assert.equal(sendMode("your_turn", "interrupt"), "now");
});
