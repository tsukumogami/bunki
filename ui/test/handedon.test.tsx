// What the page hands its parts. The rail, the form and the conversation have
// tests of their own, which give each what it needs; these draw the whole
// page, so they fail when the page stops handing it over: the way to reach
// bunki-core for a message to a session no longer listed, the word that the
// list is lost for the form, a conversation of its own for each session, and
// the ask for a check as a window opens.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act, type ReactElement } from "react";
import type { CredentialStore, Fetch } from "../src/api";
import { App, POLL_MS } from "../src/App";
import type { Bridge } from "../src/notify";
import { Start } from "../src/Start";
import type { Held, HeldTask, TaskEntry } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// React handles typing through input events only when the document has
// oninput; one test types into the form.
Reflect.set(dom.document, "oninput", null);
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const WS = "/work/ws";

function task(id: string): TaskEntry {
  return { id, name: id, created: "2026-11-30T10:00:00Z", agent: "claude", workspace_root: WS, mark: "your_turn" };
}

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

// FakeCore answers the page's reads, records every request as
// "<method> <path>", query included, and takes a held message off its list
// when a request names that message's id.
class FakeCore {
  heldElsewhere: HeldTask[] = [];
  // lost makes every read of the list fail.
  lost = false;
  calls: string[] = [];

  readonly fetch: Fetch = async (input, init) => {
    const method = init?.method ?? "GET";
    this.calls.push(`${method} ${input}`);
    if (method === "POST" && input === "/api/session") {
      return reply(200, { credential: "cred" });
    }
    const held = /^\/api\/tasks\/([^/]+)\/held\?message=([^&]+)$/.exec(input);
    if (method === "DELETE" && held !== null) {
      const item = this.heldElsewhere.find((h) => h.id === held[1] && h.held.id === held[2]);
      this.heldElsewhere = this.heldElsewhere.filter((h) => h !== item);
      return item === undefined ? reply(404, {}) : reply(200, { text: item.held.text });
    }
    if (method !== "GET") {
      return reply(404, {});
    }
    if (input === "/api/tasks") {
      return this.lost
        ? reply(500, {})
        : reply(200, {
            schema: "bunki.task-list/v1",
            mode: "listing",
            problems: [],
            tasks: [task("t-a"), task("t-b")],
            held_elsewhere: this.heldElsewhere,
          });
    }
    if (input === "/api/workspaces") {
      return reply(200, { schema: "bunki.workspaces/v1", state: "ready", workspaces: [{ name: "tsuku", root: WS, skills: true }] });
    }
    if (input === "/api/run-as") {
      return reply(200, { schema: "bunki.run-as/v1", options: [] });
    }
    if (input === "/api/makes") {
      return reply(200, { schema: "bunki.makes/v1", current: null, last: null, records: [] });
    }
    const m = /^\/api\/tasks\/([^/]+)\/conversation(?:\?.*)?$/.exec(input);
    if (m?.[1] !== undefined) {
      return reply(200, {
        schema: "bunki.conversation/v1",
        task: { id: m[1], name: m[1] },
        status: "ok",
        items: [
          { id: `${m[1]}-p`, kind: "prompt", text: `Look at ${m[1]}.`, request: true },
          { id: `${m[1]}-b`, kind: "burst", calls: 1, tools: ["Read"] },
        ],
      });
    }
    return reply(404, {});
  };

  count(call: string): number {
    return this.calls.filter((c) => c === call).length;
  }
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

async function mounted(t: TestContext, ui: ReactElement, body: (root: FakeElement) => Promise<void>): Promise<void> {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(ui);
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

async function send(el: FakeElement | undefined, event: FakeEvent): Promise<void> {
  assert.ok(el, "the control is there");
  await act(async () => {
    el.dispatchEvent(event);
  });
  await settle();
}

const click = (el: FakeElement | undefined) => send(el, new FakeEvent("click"));

function byClass(root: FakeElement, name: string): FakeElement[] {
  return elements(root).filter((e) => e.hasClass(name));
}

function button(root: FakeElement | undefined, label: string): FakeElement | undefined {
  return root && elements(root).find((e) => e.localName === "button" && e.textContent === label);
}

const held = (over: Partial<Held>): Held => ({ id: "m1", state: "waiting", text: "heron", declined: [], created: "2026-12-01T10:00:00Z", ...over });

for (const [label, message] of [
  ["Withdraw", held({})],
  ["Withdraw", held({ state: "returned", reason: "unknown-target", sentence: "niwa no longer knows this session." })],
  ["Clear", held({ state: "delivered" })],
] as const) {
  test(`${label} on the ${message.state} message of a session no longer listed reaches bunki-core, and the list is read again without it`, async (t) => {
    const core = new FakeCore();
    core.heldElsewhere = [{ id: "d9", name: "old task", held: message }];
    await mounted(t, <App fetchFn={withNeeds(core.fetch)} />, async (root) => {
      const section = byClass(root, "held-elsewhere")[0];
      assert.ok(section?.textContent.includes("old task"), root.textContent);
      const reads = core.count("GET /api/tasks");
      await click(button(section, label));
      assert.equal(core.count("DELETE /api/tasks/d9/held?message=m1"), 1, core.calls.join("\n"));
      assert.ok(core.count("GET /api/tasks") > reads, "the list is read again at once");
      assert.equal(byClass(root, "held-elsewhere").length, 0, "the message is gone");
    });
  });
}

test("Start goes off in an open form once the list is lost, and comes back with it", async (t) => {
  const core = new FakeCore();
  await mounted(t, <App fetchFn={withNeeds(core.fetch)} />, async (root) => {
    await click(byClass(root, "rail-new")[0]);
    const text = elements(root).find((e) => e.getAttribute("id") === "new-task-text");
    assert.ok(text, root.textContent);
    Reflect.set(text, "value", "fix the login redirect");
    await send(text, new FakeEvent("input"));
    const off = () => {
      const start = elements(root).find((e) => e.localName === "button" && e.getAttribute("type") === "submit" && e.textContent === "Start");
      assert.ok(start, root.textContent);
      return start.hasAttribute("disabled");
    };
    const poll = async () => {
      await act(async () => {
        t.mock.timers.tick(POLL_MS);
      });
      await settle();
    };
    assert.equal(off(), false, "with a workspace and a request, Start is on");
    core.lost = true;
    await poll();
    assert.equal(off(), true, "with the list lost, it's off");
    core.lost = false;
    await poll();
    assert.equal(off(), false);
  });
});

test("tool calls shown in one session's conversation are hidden in the next one opened", async (t) => {
  const core = new FakeCore();
  await mounted(t, <App fetchFn={withNeeds(core.fetch)} />, async (root) => {
    const open = (id: string) => click(elements(root).find((e) => e.localName === "button" && e.hasClass("task") && e.textContent.includes(id)));
    const bursts = () => byClass(root, "burst").length;
    await open("t-a");
    assert.ok(root.textContent.includes("Look at t-a."), root.textContent);
    assert.equal(bursts(), 0, "hidden at open");
    await send(dom.document.body, new FakeEvent("keydown", { key: "o", ctrlKey: true }));
    assert.equal(bursts(), 1, "Ctrl+O shows them");
    await open("t-b");
    assert.ok(root.textContent.includes("Look at t-b."), root.textContent);
    assert.equal(bursts(), 0, "the next conversation opens with them hidden");
  });
});

test("a page opened with no start code asks the app for one check as it opens, and one opened with the code asks for none", async (t) => {
  for (const [code, checks] of [
    [null, 1],
    ["the-code", 0],
  ] as const) {
    let asked = 0;
    const bridge: Bridge = {
      observe: () => {},
      listed: () => {},
      onSelect: () => () => {},
      notificationsOff: async () => false,
      onNotificationsOff: () => () => {},
      recheck: async () => {
        asked++;
      },
      githubSignIn: async () => "signed-in",
    };
    let stored: string | null = code === null ? "cred" : null;
    const store: CredentialStore = { get: () => stored, set: (c) => (stored = c), clear: () => (stored = null) };
    const core = new FakeCore();
    t.mock.timers.reset();
    await mounted(t, <Start fetchFn={withNeeds(core.fetch)} store={store} code={code} bridge={bridge} />, async (root) => {
      assert.equal(byClass(root, "rail-new").length, 1, root.textContent);
      assert.equal(asked, checks, `with ${code === null ? "no code" : "a code"}`);
    });
  }
});
