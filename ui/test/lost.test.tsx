// A lost connection and a task that can't take messages, on the whole page
// rendered into the fake DOM (see dom.ts) against a fake core, with
// node:test's mocked setInterval standing in for the 5-second refresh.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { TASKS_TIMEOUT_MS, type Fetch } from "../src/api";
import { App, LOST_AFTER_TIMEOUTS, POLL_MS } from "../src/App";
import { withNeeds } from "./needsfake";
import { canStart, NewTaskView } from "../src/NewTask";
import { LOST } from "../src/TaskList";
import type { Held, TaskEntry } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// React handles typing through input events only when the document has
// oninput; this file types into the message box, so it gives it one.
Reflect.set(dom.document, "oninput", null);
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

function json(doc: unknown): Response {
  return new Response(JSON.stringify(doc), { status: 200, headers: { "Content-Type": "application/json" } });
}

// FakeCore answers the page's reads and records every request as
// "<method> <path>". While failTasks is set, the task list read fails the
// way a core that has gone away does.
class FakeCore {
  tasks: TaskEntry[] = [];
  failTasks = false;
  // While hangTasks is set, a task list read never answers, like a core
  // still waiting on a slow niwa listing.
  hangTasks = false;
  calls: string[] = [];

  readonly fetch: Fetch = async (input, init) => {
    const method = init?.method ?? "GET";
    this.calls.push(`${method} ${input}`);
    if (method === "DELETE") {
      return json({ text: "held text" });
    }
    if (method === "POST") {
      return json({ result: "delivered", declined: [] });
    }
    if (input === "/api/tasks") {
      if (this.hangTasks) {
        return new Promise<Response>(() => {});
      }
      if (this.failTasks) {
        throw new TypeError("fetch failed");
      }
      return json({ schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: this.tasks });
    }
    if (input === "/api/workspaces") {
      // The fake DOM has no <select>, so the new-task form isn't drawn
      // here; NewTaskView's own test below covers Start.
      return json({ schema: "bunki.workspaces/v1", state: "none", sentence: "No workspaces.", workspaces: [] });
    }
    if (input === "/api/run-as") {
      return json({ schema: "bunki.run-as/v1", options: [] });
    }
    const m = /^\/api\/tasks\/([^/]+)\/conversation(?:\?questions=1)?$/.exec(input);
    if (m !== null && m[1] !== undefined) {
      const id = decodeURIComponent(m[1]);
      return json({ schema: "bunki.conversation/v1", task: { id, name: id }, status: "ok", items: [] });
    }
    return new Response("not found", { status: 404 });
  };

  // acts are the requests that would start or send something.
  acts(): string[] {
    return this.calls.filter((c) => c.startsWith("POST "));
  }
}

function task(id: string, name: string, extra: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name, created: "2026-11-30T10:00:00Z", agent: "claude", workspace_root: "/ws", mark: "your_turn", ...extra };
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

async function withPage(
  t: TestContext,
  core: FakeCore,
  body: (root: FakeElement) => Promise<void>,
  apis: ("setInterval" | "setTimeout")[] = ["setInterval"],
): Promise<void> {
  t.mock.timers.enable({ apis });
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(<App fetchFn={withNeeds(core.fetch)} />);
  });
  await settle();
  try {
    await body(container);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
}

async function tick(t: TestContext, ms: number): Promise<void> {
  await act(async () => {
    t.mock.timers.tick(ms);
  });
  await settle();
}

async function dispatch(el: FakeElement, type: string): Promise<void> {
  await act(async () => {
    el.dispatchEvent(new FakeEvent(type));
  });
  await settle();
}

function byId(root: FakeElement, id: string): FakeElement {
  const el = elements(root).find((e) => e.getAttribute("id") === id);
  assert.ok(el, `#${id} in ${root.textContent}`);
  return el;
}

// arrow is the button in the message field that sends.
function arrow(root: FakeElement): FakeElement | undefined {
  return elements(root).find((e) => e.localName === "button" && e.getAttribute("aria-label") === "Send");
}

function button(root: FakeElement, text: string): FakeElement | undefined {
  return elements(root).find((e) => e.localName === "button" && e.textContent === text);
}

// type puts text in a text box the way a person's typing reaches React.
async function type(el: FakeElement, text: string): Promise<void> {
  Reflect.set(el, "value", text);
  await dispatch(el, "input");
}

function count(root: FakeElement, text: string): number {
  return root.textContent.split(text).length - 1;
}

// marks reads each session's state where it shows: a row's word, the header's
// mark. A band entry's mark is the shape alone, its word on the entry's second
// line, so it reads as its state's class.
function marks(root: FakeElement): string[] {
  const inRows = new Set(elements(root).filter((e) => e.hasClass("task")).flatMap((r) => elements(r)));
  return elements(root)
    .filter((e) => (inRows.has(e) ? e.hasClass("state-word") : e.hasClass("mark")))
    .map((e) => e.textContent || (e.getAttribute("class") ?? "").replace(/^mark compact /, ""));
}

test("a failed poll says the connection is lost once, marks every task Can't tell and stops sends until a poll answers", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("t-a", "alpha"), task("t-b", "beta", { mark: "working" })];
  await withPage(t, core, async (root) => {
    const alpha = elements(root).find((e) => e.localName === "button" && e.hasClass("task") && e.textContent.includes("alpha"));
    assert.ok(alpha);
    await dispatch(alpha, "click");
    await type(byId(root, "message-text"), "heron");
    const send = () => arrow(root);
    assert.equal(send()?.hasAttribute("disabled"), false, "Send is enabled with text typed");
    // The last mark is the conversation header's.
    assert.deepEqual(marks(root), ["Replied", "Working", "Replied"]);
    assert.equal(count(root, LOST), 0);

    core.failTasks = true;
    await tick(t, POLL_MS);
    assert.equal(count(root, LOST), 1, root.textContent);
    assert.deepEqual(marks(root), ["Can't tell", "Can't tell", "Can't tell"], "the list and the header read Can't tell");
    assert.equal(send()?.hasAttribute("disabled"), true, "Send is disabled while the connection is lost");

    // A submit that gets past the disabled button still sends nothing.
    const forms = elements(root).filter((e) => e.localName === "form");
    assert.equal(forms.length, 1);
    for (const f of forms) {
      await dispatch(f, "submit");
    }
    assert.deepEqual(core.acts(), [], "no start or message request leaves the page");

    await tick(t, POLL_MS);
    assert.equal(count(root, LOST), 1, "still once after another failed poll");

    core.failTasks = false;
    await tick(t, POLL_MS);
    assert.equal(count(root, LOST), 0, root.textContent);
    assert.deepEqual(marks(root), ["Replied", "Working", "Replied"], "alpha is Replied again");
    assert.equal(send()?.hasAttribute("disabled"), false, "Send is enabled again");
    assert.equal(Reflect.get(byId(root, "message-text"), "value"), "heron", "the typed message is kept");

    const box = byId(root, "message-text");
    const form = elements(root).find((e) => e.localName === "form" && elements(e).includes(box));
    assert.ok(form);
    await dispatch(form, "submit");
    assert.deepEqual(core.acts(), ["POST /api/tasks/t-a/messages"], "a send goes once the connection is back");
  });
});

test("a list read that runs past its timeout keeps the marks and Send, and only reads in a row past it say the connection is lost", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("t-a", "alpha"), task("t-b", "beta", { mark: "working" })];
  await withPage(
    t,
    core,
    async (root) => {
      const alpha = elements(root).find((e) => e.localName === "button" && e.hasClass("task") && e.textContent.includes("alpha"));
      assert.ok(alpha);
      await dispatch(alpha, "click");
      await type(byId(root, "message-text"), "heron");
      const shown = marks(root);
      core.hangTasks = true;

      // One read's whole wait, a second at a time: the read times out once.
      for (let s = 0; s < (POLL_MS + TASKS_TIMEOUT_MS) / 1000 + 1; s++) {
        await tick(t, 1000);
        assert.equal(count(root, LOST), 0, `not lost after ${s + 1}s`);
      }
      assert.deepEqual(marks(root), shown, "the marks stay as the last list drew them");
      assert.equal(arrow(root)?.hasAttribute("disabled"), false, "Send stays enabled");

      // Reads keep timing out: the page says so once enough have in a row.
      for (let s = 0; s < (POLL_MS + TASKS_TIMEOUT_MS) * LOST_AFTER_TIMEOUTS / 1000 && count(root, LOST) === 0; s++) {
        await tick(t, 1000);
      }
      assert.equal(count(root, LOST), 1, root.textContent);
    },
    ["setInterval", "setTimeout"],
  );
});

test("a task that can't take messages shows the sentence over the field and no Send, and its held message can still be withdrawn", async (t) => {
  const core = new FakeCore();
  const held: Held = { id: "m1", state: "waiting", text: "held text", declined: [], created: "2026-11-30T10:00:00Z" };
  const sentence = "niwa no longer knows this session, so it can't take messages.";
  core.tasks = [
    task("t-a", "alpha", { can_message: false, message_reason: "unknown-target", message_sentence: sentence, mark: "working", held }),
  ];
  await withPage(t, core, async (root) => {
    const alpha = elements(root).find((e) => e.localName === "button" && e.hasClass("task") && e.textContent.includes("alpha"));
    assert.ok(alpha);
    await dispatch(alpha, "click");
    assert.equal(count(root, sentence), 1, root.textContent);
    assert.equal(arrow(root), undefined, "no Send control");
    assert.ok(!root.textContent.includes("and send") && !root.textContent.includes("this turn ends."), "no other way to send, and no line");
    const box = byId(root, "message-text");
    assert.ok(box.hasAttribute("readonly"), "the box is read-only");
    assert.equal(box.getAttribute("placeholder"), null, "it doesn't ask for a message");
    const order = elements(root);
    const said = order.find((e) => e.hasClass("notice") && e.textContent === sentence);
    assert.ok(said !== undefined && order.indexOf(said) < order.indexOf(box), "the sentence stands over the box");

    const form = elements(root).find((e) => e.localName === "form" && elements(e).includes(box));
    assert.ok(form);
    await dispatch(form, "submit");
    assert.deepEqual(core.acts(), [], "nothing is sent");

    const withdraw = button(root, "Withdraw");
    assert.ok(withdraw, root.textContent);
    await dispatch(withdraw, "click");
    assert.ok(core.calls.includes("DELETE /api/tasks/t-a/held?message=m1"), core.calls.join(", "));
  });
});

test("a task whose instance is gone reads Session gone in the list and the header, never Replied", async (t) => {
  const core = new FakeCore();
  const sentence = "This session's niwa instance is gone, so it can't take messages.";
  // The harness process is still idle, so the core's mark stays your_turn;
  // niwa's refusal is what says the task is gone.
  core.tasks = [
    task("t-a", "alpha", { can_message: false, message_reason: "instance-gone", message_sentence: sentence }),
  ];
  await withPage(t, core, async (root) => {
    const alpha = elements(root).find((e) => e.localName === "button" && e.hasClass("task") && e.textContent.includes("alpha"));
    assert.ok(alpha);
    assert.ok(!alpha.textContent.includes("Replied"), `the list entry reads: ${alpha.textContent}`);
    assert.ok(alpha.textContent.includes("Session gone"), `the list entry reads: ${alpha.textContent}`);
    await dispatch(alpha, "click");
    assert.ok(!root.textContent.includes("Replied"), `the page reads: ${root.textContent}`);
    assert.equal(count(root, "Session gone"), 2, root.textContent);
    assert.ok(!elements(root).some((e) => e.getAttribute("class")?.includes("mark-replied") === true), "no Replied cue");
  });
});

test("while the connection is lost Start is disabled and a start is refused before it's asked for", () => {
  const form = { workspace: "/ws", runAs: "plain", name: "", text: "fix the export" };
  assert.equal(canStart(form, false), true);
  assert.equal(canStart(form, false, true), false);
  const view = (lost: boolean) =>
    renderToStaticMarkup(
      <NewTaskView
        workspaces={{ schema: "bunki.workspaces/v1", state: "ready", workspaces: [{ name: "ws", root: "/ws" }] }}
        runAs={[{ id: "plain", label: "Plain request" }]}
        form={form}
        starting={false}
        lost={lost}
        notice={null}
        onChange={() => {}}
        onSubmit={() => {}}
      />,
    );
  assert.match(view(false), /<button type="submit"(?![^>]* disabled)[^>]*>Start<\/button>/);
  assert.match(view(true), /<button type="submit"[^>]* disabled=""[^>]*>Start<\/button>/);
});
