// The Waiting mark: its word and diamond in the list, the count over it, the
// hand-off notice a wait the page can't answer shows, and the message box's
// warning for a Waiting task.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { Conversation } from "../src/Conversation";
import { ATTACH_LEAD, CANT_ANSWER, COPIED, COPY_FAILED, HandOffNotice, LOOK_LEAD, NO_COMMAND, reasonSentences, waitSentences } from "../src/HandOffNotice";
import { MessageBox, sendMode, WAITING_WARNING } from "../src/MessageBox";
import { TaskList } from "../src/TaskList";
import { WaitingCount } from "../src/WaitingScreen";
import type { HandOff, Mark, TaskEntry, TaskList as TaskListDoc } from "../src/types";
import { elements, FakeEvent, installDom, type FakeElement } from "./dom";
import { answeredRail } from "./railfor";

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

test("a Waiting task shows Waiting on you with the gold diamond no other mark carries", () => {
  const b = buttons(renderToStaticMarkup(<TaskList list={mixed} rail={answeredRail(mixed)} selected={null} failed={false} onSelect={noop} />));
  for (const name of ["asks", "questions"]) {
    const html = b.get(name) ?? "";
    assert.match(html, /Waiting<span class="word-rest"> on you<\/span><\/span>/, html);
    assert.ok(html.includes("mark-asks"), html);
    assert.ok(html.includes("mark-gold"), html);
    assert.ok(html.includes('aria-hidden="true"'), html);
  }
  for (const name of ["busy", "done", "gone", "odd"]) {
    const html = b.get(name) ?? "";
    assert.ok(!html.includes("mark-asks"), `${name} has the Waiting class`);
    assert.ok(!html.includes("mark-gold"), `${name} shows the Waiting diamond`);
    assert.ok(!html.includes("Waiting on you"), `${name} says Waiting on you`);
  }
});

// drawn is the list with the count over it, and countIn the number that count
// draws, or null when it draws none.
function drawn(list: TaskListDoc | null, options: { lost?: boolean } = {}): string {
  const rail = answeredRail(list, options);
  return renderToStaticMarkup(
    <>
      <WaitingCount waiting={rail.waiting} lost={options.lost === true} current={false} onOpen={noop} />
      <TaskList list={list} rail={rail} selected={null} failed={false} lost={options.lost === true} onSelect={noop} />
    </>,
  );
}

function countIn(html: string): string | null {
  return /class="rail-count(?: someone)?">([^<]*)</.exec(html)?.[1] ?? null;
}

test("the count over the list is of the tasks that wait on the person, each once, and nothing else in the list counts them", () => {
  // Two Waiting and one at its turn: the count is the two Waiting.
  const html = drawn(mixed);
  assert.equal(countIn(html), "2", html);
  assert.equal(html.match(/rail-count/g)?.length, 1, html);
  assert.ok(html.includes('class="rail-count someone"'), "gold while someone waits");
  assert.ok(html.includes('aria-label="Waiting on you: 2 sessions."'), html);

  const one = listOf(entry("asks", "waiting", { wait: { kind: "dialog", card: false } }), entry("busy", "working"));
  assert.equal(countIn(drawn(one)), "1");

  const none = listOf(entry("busy", "working"), entry("gone", "not_running"));
  const empty = drawn(none);
  assert.equal(countIn(empty), null, empty);
  assert.ok(empty.includes('aria-label="Waiting on you: No sessions."'), empty);

  const waiting = (list: TaskListDoc, lost = false) => answeredRail(list, { lost }).waiting.ids;
  assert.deepEqual([...waiting(mixed)].sort(), ["asks", "questions"]);
  assert.deepEqual(waiting(mixed, true), [], "a lost connection counts nothing");
  assert.equal(countIn(drawn(mixed, { lost: true })), null);
  assert.equal(countIn(drawn(null)), "0+", "before the first list there may be one");
  const gone = listOf(entry("asks", "waiting", { can_message: false, message_reason: "instance-gone" }));
  assert.deepEqual(waiting(gone), [], "a task that can't take messages shows its reason, not Waiting");
  assert.equal(countIn(drawn(gone)), null);
});

test("the conversation header shows Waiting on you with its diamond", () => {
  const html = renderToStaticMarkup(<Conversation name="t" mark="waiting" conversation={null} state="loading" />);
  const header = /<header[^>]*>.*<\/header>/.exec(html)?.[0] ?? "";
  assert.ok(header.includes("Waiting on you</span>"), header);
  assert.ok(header.includes("mark-asks"), header);
  assert.ok(header.includes("mark-gold"), header);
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
    assert.ok(html.includes(notice.reason === "not_delivered" ? LOOK_LEAD : ATTACH_LEAD), html);
    assert.ok(html.includes("<code>claude attach 1a2b3c4d</code>"), html);
    assert.ok(html.includes(">Copy</button>"), html);
    assert.ok(!html.includes(NO_COMMAND.replace(/'/g, "&#x27;")), html);
  }
});

test("the notice after an answer that didn't get through doesn't say a request is still open", () => {
  // The request may have been answered in the terminal already, which
  // bunki-core can't tell, so the terminal is where to look, not to answer.
  const lines = (notice: HandOff) =>
    [...renderToStaticMarkup(<HandOffNotice notice={notice} />).matchAll(/<p[^>]*>(.*?)<\/p>/g)].map((m) => (m[1] ?? "").replace(/&#x27;/g, "'"));
  const said = ["This session is waiting on a permission request.", "Your answer didn't reach the session, and you can't answer from this page now."];
  assert.deepEqual(lines({ kind: "permission", reason: "not_delivered", attach: "claude attach 1a2b3c4d" }), [
    ...said,
    "A terminal attached to the session shows whether a request is still open:",
  ]);
  assert.deepEqual(lines({ kind: "permission", reason: "not_delivered" }), [
    ...said,
    "The session's own terminal shows whether a request is still open.",
  ]);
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
