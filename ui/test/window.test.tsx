// One window per workspace: the page lists only its window's sessions,
// shows the chooser while the window has no workspace and when niwa no
// longer lists it, opens other windows through the window's workspace, and
// waits for the credential another window of the app stores. The page is
// rendered into the fake DOM (see dom.ts) against a fake core.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act, type ReactElement } from "react";
import type { CredentialStore, Fetch } from "../src/api";
import { App, NEW_WINDOW } from "../src/App";
import { CHOOSE_HEADING, goneSentence, listedState, NO_WORKSPACES } from "../src/Chooser";
import { CREDENTIAL_WAIT_MS, OPEN_THE_LINK, Start } from "../src/Start";
import type { TaskEntry, Workspaces } from "../src/types";
import { rootFrom, windowAddress, type WindowWorkspace } from "../src/windowWorkspace";
import { elements, FakeElement, FakeEvent, installDom, selectedValue } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
Reflect.set(dom.document, "oninput", null);
const { createRoot } = await import("react-dom/client");

const WS = "/work/ws";
// How long the new-session form holds its Started notice before the hand-off,
// as NewTask.tsx holds it.
const STARTED_HOLD_MS = 1500;
const OTHER = "/work/other";

function task(id: string, root: string): TaskEntry {
  return { id, name: id, created: new Date().toISOString(), agent: "claude", workspace_root: root, mark: "working" };
}

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

const READY: Workspaces = {
  schema: "bunki.workspaces/v1",
  state: "ready",
  workspaces: [
    { name: "tsuku", root: WS, skills: true },
    { name: "koto", root: OTHER, skills: true },
  ],
};

class FakeCore {
  tasks: TaskEntry[] = [task("in-ws", WS), task("in-other", OTHER)];
  workspaces: Workspaces = READY;
  starts: string[] = [];
  // credential is the one credential the core takes; null takes any.
  credential: string | null = null;
  readonly fetch: Fetch = async (input, init) => {
    const method = init?.method ?? "GET";
    const sent = new Headers(init?.headers).get("X-Bunki-Credential");
    if (this.credential !== null && input !== "/api/session" && sent !== this.credential) {
      return reply(403, { reason: "credential-refused" });
    }
    if (method === "POST" && input === "/api/tasks") {
      this.starts.push(String(init?.body));
      return reply(200, { result: "started", id: "started-1" });
    }
    if (input === "/api/tasks") {
      return reply(200, { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: this.tasks });
    }
    if (input === "/api/workspaces") {
      return reply(200, this.workspaces);
    }
    if (input === "/api/run-as") {
      return reply(200, { schema: "bunki.run-as/v1", options: [] });
    }
    if (input === "/api/makes") {
      return reply(200, { schema: "bunki.makes/v1", current: null, last: null, records: [] });
    }
    if (input.startsWith("/api/lineage?root=")) {
      const root = decodeURIComponent(input.slice("/api/lineage?root=".length));
      return reply(200, { schema: "bunki.lineage/v1", workspace_root: root, status: "ok", links: [] });
    }
    return reply(404, {});
  };
}

// FakeWorkspace records what the page asks of its window.
class FakeWorkspace implements WindowWorkspace {
  chosen: string[] = [];
  opened: (string | null)[] = [];
  constructor(public root: string | null) {}
  choose(root: string): void {
    this.chosen.push(root);
  }
  open(root: string | null): void {
    this.opened.push(root);
  }
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

async function mounted(
  t: TestContext,
  ui: ReactElement,
  body: (root: FakeElement) => Promise<void>,
  timers: ("setInterval" | "setTimeout")[] = ["setInterval"],
): Promise<void> {
  t.mock.timers.enable({ apis: timers });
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

async function click(el: FakeElement | undefined): Promise<void> {
  assert.ok(el, "the control is there");
  await act(async () => {
    el.dispatchEvent(new FakeEvent("click"));
  });
  await settle();
}

function byClass(root: FakeElement, name: string): FakeElement[] {
  return elements(root).filter((e) => e.hasClass(name));
}

function rowNames(root: FakeElement): string[] {
  return byClass(root, "task-list")
    .flatMap((nav) => byClass(nav, "task-name"))
    .map((e) => e.textContent);
}

function button(root: FakeElement, text: string): FakeElement | undefined {
  return elements(root).find((e) => e.localName === "button" && e.textContent === text);
}

test("a window lists only its own workspace's sessions and names the workspace", async (t) => {
  const core = new FakeCore();
  const ws = new FakeWorkspace(WS);
  await mounted(t, <App fetchFn={core.fetch} workspace={ws} />, async (root) => {
    assert.deepEqual(rowNames(root), ["in-ws"]);
    assert.equal(byClass(root, "topbar-workspace")[0]?.textContent, "tsuku");
    assert.equal(byClass(root, "chooser").length, 0);
  });
});

test("a window with no workspace shows the chooser, and a pick shows that workspace", async (t) => {
  const core = new FakeCore();
  const ws = new FakeWorkspace(null);
  await mounted(t, <App fetchFn={core.fetch} workspace={ws} />, async (root) => {
    const chooser = byClass(root, "chooser")[0];
    assert.ok(chooser);
    assert.ok(chooser.textContent.includes(CHOOSE_HEADING));
    assert.deepEqual(rowNames(root), [], "no workspace, no sessions");
    const koto = byClass(chooser, "chooser-choice").find((b) => b.textContent.includes(OTHER));
    await click(koto);
    assert.deepEqual(ws.chosen, [OTHER]);
    assert.equal(byClass(root, "chooser").length, 0);
    assert.deepEqual(rowNames(root), ["in-other"]);
    assert.equal(byClass(root, "topbar-workspace")[0]?.textContent, "koto");
  });
});

test("a window whose workspace niwa no longer lists asks again, saying so", async (t) => {
  const core = new FakeCore();
  core.workspaces = { ...READY, workspaces: READY.workspaces.filter((w) => w.root !== WS) };
  const ws = new FakeWorkspace(WS);
  await mounted(t, <App fetchFn={core.fetch} workspace={ws} />, async (root) => {
    const chooser = byClass(root, "chooser")[0];
    assert.ok(chooser, "the chooser shows");
    assert.ok(chooser.textContent.includes(goneSentence(WS)));
    assert.deepEqual(ws.chosen, [], "nothing changes until the person picks");
  });
});

test("a workspaces read that can't say keeps the window on its workspace", async (t) => {
  for (const state of ["unreadable", "missing", "too-old"] as const) {
    const core = new FakeCore();
    core.workspaces = { schema: "bunki.workspaces/v1", state, workspaces: [], sentence: "niwa can't be read." };
    const ws = new FakeWorkspace(WS);
    await mounted(t, <App fetchFn={core.fetch} workspace={ws} />, async (root) => {
      assert.equal(byClass(root, "chooser").length, 0, state);
      assert.deepEqual(rowNames(root), ["in-ws"], state);
    });
    t.mock.timers.reset();
  }
});

test("listedState says gone only when niwa answered without the root", () => {
  assert.equal(listedState(null, WS), "unknown");
  assert.equal(listedState(READY, WS), "listed");
  assert.equal(listedState({ ...READY, workspaces: [] }, WS), "gone");
  assert.equal(listedState({ schema: "bunki.workspaces/v1", state: "none", workspaces: [] }, WS), "gone");
  assert.equal(listedState({ schema: "bunki.workspaces/v1", state: "unreadable", workspaces: [] }, WS), "unknown");
});

test("a chooser with no workspaces says so", async (t) => {
  const core = new FakeCore();
  core.workspaces = { schema: "bunki.workspaces/v1", state: "none", workspaces: [] };
  await mounted(t, <App fetchFn={core.fetch} workspace={new FakeWorkspace(null)} />, async (root) => {
    assert.ok(byClass(root, "chooser")[0]?.textContent.includes(NO_WORKSPACES));
  });
});

test("New window asks for another window on the chooser", async (t) => {
  const core = new FakeCore();
  const ws = new FakeWorkspace(WS);
  await mounted(t, <App fetchFn={core.fetch} workspace={ws} />, async (root) => {
    await click(button(root, NEW_WINDOW));
    assert.deepEqual(ws.opened, [null]);
  });
});

test("the new-session form starts in the window's workspace; a start elsewhere opens that window", async (t) => {
  const core = new FakeCore();
  const ws = new FakeWorkspace(OTHER);
  await mounted(t, <App fetchFn={core.fetch} workspace={ws} />, async (root) => {
    await click(button(root, "New session"));
    const select = elements(root).find((e) => e.getAttribute("id") === "new-task-workspace");
    assert.ok(select);
    assert.equal(selectedValue(select), OTHER, "the window's workspace is chosen");
    // Choose the other workspace and start there.
    await act(async () => {
      Reflect.set(select, "value", WS);
      select.dispatchEvent(new FakeEvent("change"));
    });
    Reflect.deleteProperty(select, "value");
    const text = elements(root).find((e) => e.getAttribute("id") === "new-task-text");
    assert.ok(text);
    await act(async () => {
      Reflect.set(text, "value", "do the thing");
      text.dispatchEvent(new FakeEvent("input"));
    });
    const form = byClass(root, "new-task-form")[0];
    assert.ok(form);
    await act(async () => {
      form.dispatchEvent(new FakeEvent("submit"));
    });
    await settle();
    assert.equal(core.starts.length, 1);
    // The form holds its Started notice for a moment before the hand-off.
    assert.deepEqual(ws.opened, []);
    await act(async () => {
      t.mock.timers.tick(STARTED_HOLD_MS);
    });
    await settle();
    assert.deepEqual(ws.opened, [WS], "the session shows in its own workspace's window");
  }, ["setInterval", "setTimeout"]);
});

test("the workspace travels in the address's query", () => {
  assert.equal(rootFrom("?workspace=%2Fwork%2Fws"), WS);
  assert.equal(rootFrom(""), null);
  assert.equal(rootFrom("?workspace=relative"), null);
  assert.equal(windowAddress("http://127.0.0.1:7471", null), "http://127.0.0.1:7471/");
  assert.equal(windowAddress("http://127.0.0.1:7471", WS), "http://127.0.0.1:7471/?workspace=%2Fwork%2Fws");
});

// memoryStore is a CredentialStore another window can write to.
function memoryStore(initial: string | null): CredentialStore & { value: string | null } {
  return {
    value: initial,
    get() {
      return this.value;
    },
    set(c) {
      this.value = c;
    },
    clear() {
      this.value = null;
    },
  };
}

test("a window with no link takes the credential another window stores", async (t) => {
  const core = new FakeCore();
  core.credential = "fresh";
  const store = memoryStore(null);
  await mounted(t, <Start fetchFn={core.fetch} store={store} code={null} workspace={new FakeWorkspace(WS)} />, async (root) => {
    assert.ok(root.textContent.includes(OPEN_THE_LINK));
    store.value = "fresh";
    await act(async () => {
      t.mock.timers.tick(CREDENTIAL_WAIT_MS);
    });
    await settle();
    assert.deepEqual(rowNames(root), ["in-ws"]);
  });
});

test("a refused credential is cleared only while it's still the stored one", async (t) => {
  const core = new FakeCore();
  core.credential = "fresh";
  // The page starts on the last run's credential; another window stores
  // this run's before the refusal comes back.
  const store = memoryStore("stale");
  const original = core.fetch;
  const racing: Fetch = async (input, init) => {
    if (store.value === "stale") {
      store.value = "fresh";
    }
    return original(input, init);
  };
  await mounted(t, <Start fetchFn={racing} store={store} code={null} workspace={new FakeWorkspace(WS)} />, async (root) => {
    await act(async () => {
      t.mock.timers.tick(CREDENTIAL_WAIT_MS);
    });
    await settle();
    assert.equal(store.value, "fresh", "the newer credential stays");
    assert.deepEqual(rowNames(root), ["in-ws"]);
  });
});
