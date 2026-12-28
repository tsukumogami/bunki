// A send niwa refuses because the session is gone: the message box shows
// the refusal, and the next list read marks the session as one that can't
// take messages, whose sentence is the same one. The page is rendered into
// the fake DOM (see dom.ts) against a fake core, with node:test's mocked
// setInterval standing in for the 5-second refresh.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { App, POLL_MS } from "../src/App";
import { withNeeds } from "./needsfake";
import type { TaskEntry } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// React handles typing through input events only when the document has
// oninput; this file types into the message box.
Reflect.set(dom.document, "oninput", null);
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const SENTENCE = "niwa no longer knows this session, so it can't take messages.";
const DETAIL = "unknown target t-a";

function json(doc: unknown): Response {
  return new Response(JSON.stringify(doc), { status: 200, headers: { "Content-Type": "application/json" } });
}

// FakeCore lists tasks and refuses every send with unknown-target, as niwa
// does for a session it no longer knows.
class FakeCore {
  tasks: TaskEntry[] = [];

  readonly fetch: Fetch = async (input, init) => {
    const method = init?.method ?? "GET";
    if (method === "POST") {
      return json({ result: "refused", reason: "unknown-target", sentence: SENTENCE, detail: DETAIL });
    }
    if (input === "/api/tasks") {
      return json({ schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: this.tasks });
    }
    if (input === "/api/workspaces") {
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

async function dispatch(el: FakeElement, type: string): Promise<void> {
  await act(async () => {
    el.dispatchEvent(new FakeEvent(type));
  });
  await settle();
}

function count(root: FakeElement, text: string): number {
  return root.textContent.split(text).length - 1;
}

test("after a refused send, the refusal sentence shows once, with niwa's detail, when the list then marks the session gone", async (t: TestContext) => {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const core = new FakeCore();
  core.tasks = [task("t-a", "alpha")];
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(<App fetchFn={withNeeds(core.fetch)} />);
  });
  await settle();
  try {
    const row = elements(container).find((e) => e.localName === "button" && e.hasClass("task"));
    assert.ok(row, container.textContent);
    await dispatch(row, "click");

    const box = elements(container).find((e) => e.getAttribute("id") === "message-text");
    assert.ok(box);
    Reflect.set(box, "value", "are you there?");
    await dispatch(box, "input");
    const form = elements(container).find((e) => e.localName === "form" && elements(e).includes(box));
    assert.ok(form);
    await dispatch(form, "submit");
    assert.equal(count(container, SENTENCE), 1, "the refusal sentence shows once after the send");

    // The next list read marks the session as one that can't take messages,
    // with the sentence of the same refusal.
    core.tasks = [task("t-a", "alpha", { can_message: false, message_reason: "unknown-target", message_sentence: SENTENCE })];
    await act(async () => {
      t.mock.timers.tick(POLL_MS);
    });
    await settle();
    assert.equal(count(container, SENTENCE), 1, `the refusal sentence shows once, not twice: ${container.textContent}`);
    assert.equal(count(container, DETAIL), 1, "niwa's detail still shows");
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
});
