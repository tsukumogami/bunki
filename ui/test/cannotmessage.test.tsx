// A session read as gone can't be messaged: its conversation shows the
// cannot-message paragraph where the message box would be, with no
// textarea, send buttons or held message. A stopped or working session
// still shows the box, and a stopped one, or one whose state bunki can't tell,
// takes a message at once. The page is rendered into the fake DOM (see dom.ts)
// against a fake core.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { App, SESSION_GONE } from "../src/App";
import { withNeeds } from "./needsfake";
import type { TaskEntry } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// React handles typing through input events only when the document has
// oninput; the tests here that send a message type into the message box.
Reflect.set(dom.document, "oninput", null);
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

function json(doc: unknown): Response {
  return new Response(JSON.stringify(doc), { status: 200, headers: { "Content-Type": "application/json" } });
}

function fakeCore(tasks: TaskEntry[]): Fetch {
  return async (input) => {
    if (input === "/api/tasks") {
      return json({ schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks });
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

function task(id: string, mark: TaskEntry["mark"], extra: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: "2026-11-30T10:00:00Z", agent: "claude", workspace_root: "/ws", mark, ...extra };
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

// opened renders the page listing t, selects it and returns the container.
async function opened(t: TaskEntry, run: (container: FakeElement) => void | Promise<void>, fetchFn: Fetch = fakeCore([t])): Promise<void> {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(<App fetchFn={withNeeds(fetchFn)} />);
  });
  await settle();
  try {
    const row = elements(container).find((e) => e.localName === "button" && e.hasClass("task"));
    assert.ok(row, container.textContent);
    await act(async () => {
      row.dispatchEvent(new FakeEvent("click"));
    });
    await settle();
    await run(container);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
}

test("a gone session shows the cannot-message paragraph and no message box", async () => {
  const held = { id: "m1", state: "waiting" as const, text: "heron", declined: [], created: "2026-11-30T10:00:00Z" };
  await opened(task("t-gone", "gone", { held }), (container) => {
    const paragraph = elements(container).find((e) => e.localName === "p" && e.hasClass("cannot-message"));
    assert.ok(paragraph, container.textContent);
    assert.equal(paragraph.textContent, SESSION_GONE);
    assert.equal(paragraph.getAttribute("role"), null, "a standing state, not an alert");
    assert.equal(elements(container).filter((e) => e.localName === "textarea").length, 0, "no textarea");
    assert.ok(!elements(container).some((e) => e.hasClass("message-box")), "no message box");
    assert.ok(!elements(container).some((e) => e.hasClass("held")), "no held message");
    assert.ok(!container.textContent.includes("heron"), "the held text isn't shown");
  });
});

for (const mark of ["not_running", "working"] as const) {
  test(`a ${mark} session still shows the message box`, async () => {
    await opened(task("t-" + mark, mark), (container) => {
      assert.equal(elements(container).filter((e) => e.localName === "textarea").length, 1, container.textContent);
      assert.ok(!elements(container).some((e) => e.hasClass("cannot-message")));
    });
  });
}

for (const mark of ["not_running", "unknown"] as const) {
  test(`a message to a session marked ${mark} goes out at once, with no choice to make, and shows as sent`, async () => {
    const t = task("t-" + mark, mark);
    const core = fakeCore([t]);
    const posts: string[] = [];
    const fetchFn: Fetch = async (input, init) => {
      if (init?.method === "POST" && input === `/api/tasks/${t.id}/messages`) {
        posts.push(String(init.body));
        return json({ result: "delivered", declined: [] });
      }
      return core(input, init);
    };
    await opened(
      t,
      async (container) => {
        const box = elements(container).find((e) => e.localName === "textarea");
        assert.ok(box, container.textContent);
        Reflect.set(box, "value", "heron");
        await act(async () => {
          box.dispatchEvent(new FakeEvent("input"));
        });
        assert.ok(!elements(container).some((e) => e.hasClass("message-line") || e.hasClass("message-at-once")), "nothing to wait for, and one way to send");
        const form = elements(container).find((e) => e.hasClass("message-box"));
        assert.ok(form);
        await act(async () => {
          form.dispatchEvent(new FakeEvent("submit"));
        });
        await settle();
        assert.deepEqual(posts, ['{"text":"heron","mode":"now"}']);
        const sent = elements(container).find((e) => e.hasClass("sent"));
        assert.equal(sent?.textContent, "Sent: heron");
      },
      fetchFn,
    );
  });
}
