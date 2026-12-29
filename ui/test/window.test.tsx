// One window per workspace: the page lists only its window's sessions,
// shows the chooser while the window has no workspace and when niwa no
// longer lists it, opens other windows through the window's workspace, and
// waits for the credential another window of the app stores. The page is
// rendered into the fake DOM (see dom.ts) against a fake core.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act, type ReactElement } from "react";
import { storedCredentials, type CredentialStore, type Fetch } from "../src/api";
import { App, POLL_MS } from "../src/App";
import { BAND_EMPTY, BAND_EMPTY_HERE } from "../src/Band";
import { LIST_MAY_LACK } from "../src/waitingCount";
import { withNeeds } from "./needsfake";
import { CAME_FROM, CHOOSE_ANOTHER, CHOOSE_HEADING, goneSentence, listedState, NO_WORKSPACES, OPEN_WORKSPACE } from "../src/Chooser";
import type { PresenceHost } from "../src/presence";
import { CREDENTIAL_WAIT_MS, OPEN_THE_LINK, Start } from "../src/Start";
import type { Need, Problem, TaskEntry, Workspaces } from "../src/types";
import { addressWorkspace, handedTo, handOff, OPENER_FOR_MS, OPENER_KEY, openerIn, rootFrom, STARTED_FOR_MS, STARTED_KEY, windowAddress, type WindowWorkspace } from "../src/windowWorkspace";
import { NEW_WINDOW } from "../src/WorkspaceMenu";
import { elements, FakeElement, FakeEvent, installDom, selectedValue } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
Reflect.set(dom.document, "oninput", null);
const { createRoot } = await import("react-dom/client");

const WS = "/work/ws";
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
  problems: Problem[] = [];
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
      return reply(200, { schema: "bunki.task-list/v1", mode: "listing", problems: this.problems, tasks: this.tasks });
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

// poll is the page's own read every 5 seconds, come round now.
async function poll(t: TestContext): Promise<void> {
  await act(async () => t.mock.timers.tick(POLL_MS));
  await settle();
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
  await mounted(t, <App fetchFn={withNeeds(core.fetch)} workspace={ws} />, async (root) => {
    assert.deepEqual(rowNames(root), ["in-ws"]);
    assert.equal(byClass(root, "topbar-workspace")[0]?.textContent, "tsuku");
    assert.equal(byClass(root, "chooser").length, 0);
  });
});

for (const { what, workspace, subject, short } of [
  { what: "another workspace's folder leaves a window's count whole", workspace: new FakeWorkspace(WS), subject: OTHER, short: false },
  { what: "a folder whose path starts with the window's leaves its count whole", workspace: new FakeWorkspace(WS), subject: `${WS}-old`, short: false },
  { what: "the window's own workspace gives its count a plus", workspace: new FakeWorkspace(WS), subject: WS, short: true },
  { what: "niwa gives a window's count a plus", workspace: new FakeWorkspace(WS), subject: "niwa", short: true },
  { what: "one session gives a window's count a plus", workspace: new FakeWorkspace(WS), subject: "session 1b2c", short: true },
  { what: "any workspace's folder gives the count a plus on a page with no window workspace", workspace: undefined, subject: OTHER, short: true },
]) {
  test(`a problem with ${what}`, async (t) => {
    const core = new FakeCore();
    core.problems = [{ subject, error: "it can't be read" }];
    await mounted(t, <App fetchFn={withNeeds(core.fetch)} workspace={workspace} />, async (root) => {
      const working = workspace === undefined ? 2 : 1;
      const lead = byClass(root, "overview-lead")[0]?.textContent;
      await click(byClass(root, "rail-waiting")[0]);
      const said = [byClass(root, "rail-waiting")[0]?.textContent, lead, byClass(root, "home-empty")[0]?.textContent];
      assert.deepEqual(
        said,
        short
          ? ["Waiting on you0+", `${working} working, 0+ waiting on you. ${LIST_MAY_LACK}`, LIST_MAY_LACK]
          : ["Waiting on you", `${working} working, 0 waiting on you.`, BAND_EMPTY_HERE],
      );
      assert.equal(root.textContent.includes(`${subject}: it can't be read`), short, "the list names the problems its count goes by, and no other");
    });
  });
}

for (const { what, workspace, heading, empty } of [
  { what: "a window on one workspace says nothing waits in it", workspace: new FakeWorkspace(WS), heading: "Waiting on you", empty: "Nothing in this workspace is waiting on you on this computer." },
  { what: "a page with no window workspace counts it", workspace: undefined, heading: "Waiting on you1", empty: "1 session waits on you." },
]) {
  test(`while another workspace's session waits, ${what}`, async (t) => {
    const core = new FakeCore();
    core.tasks = [task("in-ws", WS), { ...task("in-other", OTHER), mark: "waiting", wait: { kind: "question", card: false } }];
    await mounted(t, <App fetchFn={withNeeds(core.fetch)} workspace={workspace} />, async (root) => {
      await click(byClass(root, "rail-waiting")[0]);
      const said = ["rail-waiting", "home-empty"].map((name) => byClass(root, name)[0]?.textContent);
      assert.deepEqual(said, [heading, empty]);
    });
  });
}

test("a page with no window workspace says nothing waits on the whole computer", async (t) => {
  const core = new FakeCore();
  await mounted(t, <App fetchFn={withNeeds(core.fetch)} />, async (root) => {
    await click(byClass(root, "rail-waiting")[0]);
    assert.equal(byClass(root, "home-empty")[0]?.textContent, BAND_EMPTY);
  });
});

for (const { what, opened, listed, problems } of [
  { what: "a window that has yet to choose a workspace", opened: null, listed: [WS, OTHER], problems: [] },
  { what: "a window that has yet to choose one, with a list that came with a problem,", opened: null, listed: [WS, OTHER], problems: [{ subject: "niwa", error: "it can't be read" }] },
  { what: "a window whose workspace niwa no longer lists", opened: WS, listed: [OTHER], problems: [] },
]) {
  test(`${what} asks for a choice and says nothing of what waits`, async (t) => {
    const core = new FakeCore();
    core.tasks = [task("in-ws", WS), task("in-other", OTHER)].map((s) => ({ ...s, mark: "waiting", wait: { kind: "question", card: false } }));
    core.problems = problems;
    core.workspaces = { ...READY, workspaces: READY.workspaces.filter((w) => listed.includes(w.root)) };
    await mounted(t, <App fetchFn={withNeeds(core.fetch)} workspace={new FakeWorkspace(opened)} />, async (root) => {
      assert.equal(byClass(root, "chooser").length, 1);
      assert.equal(byClass(root, "overview").length, 0);
      assert.equal(byClass(root, "rail-waiting").length, 0, "there's no Waiting screen to open");
      for (const wrong of [BAND_EMPTY, BAND_EMPTY_HERE, "No sessions yet."]) {
        assert.ok(!root.textContent.includes(wrong), root.textContent);
      }
      await click(byClass(root, "chooser-choice").find((b) => b.textContent.includes(OTHER)));
      assert.ok(byClass(root, "rail-waiting")[0]?.textContent.startsWith("Waiting on you1"), root.textContent);
    });
  });
}

test("another workspace's problem before the window's own doesn't hide it: the count still has its plus", async (t) => {
  const core = new FakeCore();
  core.problems = [OTHER, WS].map((subject) => ({ subject, error: "it can't be read" }));
  await mounted(t, <App fetchFn={withNeeds(core.fetch)} workspace={new FakeWorkspace(WS)} />, async (root) => {
    assert.equal(byClass(root, "rail-waiting")[0]?.textContent, "Waiting on you0+");
    assert.equal(byClass(root, "overview-lead")[0]?.textContent, `1 working, 0+ waiting on you. ${LIST_MAY_LACK}`);
  });
});

for (const { opened, subject, heading } of [
  { opened: WS, subject: OTHER, heading: "Waiting on you0+" },
  { opened: null, subject: WS, heading: "Waiting on you" },
]) {
  test(`a window opened on ${opened ?? "no workspace"} that picks ${OTHER} reads "${heading}" with a problem in ${subject}`, async (t) => {
    const core = new FakeCore();
    core.problems = [{ subject, error: "it can't be read" }];
    // niwa no longer lists the first workspace, so a window on it asks again.
    core.workspaces = { ...READY, workspaces: READY.workspaces.filter((w) => w.root !== WS) };
    await mounted(t, <App fetchFn={withNeeds(core.fetch)} workspace={new FakeWorkspace(opened)} />, async (root) => {
      await click(byClass(root, "chooser-choice").find((b) => b.textContent.includes(OTHER)));
      assert.deepEqual(rowNames(root), ["in-other"]);
      assert.equal(byClass(root, "rail-waiting")[0]?.textContent, heading);
    });
  });
}

test("a window with no workspace shows the chooser, and a pick shows that workspace", async (t) => {
  const core = new FakeCore();
  const ws = new FakeWorkspace(null);
  await mounted(t, <App fetchFn={withNeeds(core.fetch)} workspace={ws} />, async (root) => {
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
  await mounted(t, <App fetchFn={withNeeds(core.fetch)} workspace={ws} />, async (root) => {
    const chooser = byClass(root, "chooser")[0];
    assert.ok(chooser, "the chooser shows");
    assert.ok(chooser.textContent.includes(goneSentence(WS)));
    assert.deepEqual(ws.chosen, [], "nothing changes until the person picks");
  });
});

test("a window whose workspace has gone says to choose another only while niwa lists one", async (t) => {
  for (const [state, others, says] of [
    ["ready", READY.workspaces.filter((w) => w.root !== WS), `${goneSentence(WS)} ${CHOOSE_ANOTHER}`],
    ["none", [], goneSentence(WS)],
  ] as const) {
    const core = new FakeCore();
    core.workspaces = { ...READY, state, workspaces: [...others] };
    await mounted(t, <App fetchFn={withNeeds(core.fetch)} workspace={new FakeWorkspace(WS)} />, async (root) => {
      assert.equal(byClass(root, "chooser-gone")[0]?.textContent, says, state);
      assert.equal(byClass(root, "chooser-choice").length, others.length, state);
      assert.equal(byClass(root, "chooser")[0]?.textContent.includes(NO_WORKSPACES), others.length === 0, state);
    });
    t.mock.timers.reset();
  }
});

test("a workspaces read that can't say keeps the window on its workspace", async (t) => {
  for (const state of ["unreadable", "missing", "too-old"] as const) {
    const core = new FakeCore();
    core.workspaces = { schema: "bunki.workspaces/v1", state, workspaces: [], sentence: "niwa can't be read." };
    const ws = new FakeWorkspace(WS);
    await mounted(t, <App fetchFn={withNeeds(core.fetch)} workspace={ws} />, async (root) => {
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
  await mounted(t, <App fetchFn={withNeeds(core.fetch)} workspace={new FakeWorkspace(null)} />, async (root) => {
    assert.ok(byClass(root, "chooser")[0]?.textContent.includes(NO_WORKSPACES));
  });
});

test("New window asks for another window on the chooser", async (t) => {
  const core = new FakeCore();
  const ws = new FakeWorkspace(WS);
  await mounted(t, <App fetchFn={withNeeds(core.fetch)} workspace={ws} />, async (root) => {
    assert.equal(button(root, NEW_WINDOW), undefined, "it's in the menu alone");
    await click(byClass(root, "topbar-workspace")[0]);
    await click(button(root, NEW_WINDOW));
    assert.deepEqual(ws.opened, [null]);
    assert.equal(byClass(root, "workspace-menu").length, 0);
  });
});

test("the new-session form starts in the window's workspace; a start elsewhere opens that window", async (t) => {
  const core = new FakeCore();
  const ws = new FakeWorkspace(OTHER);
  await mounted(t, <App fetchFn={withNeeds(core.fetch)} workspace={ws} />, async (root) => {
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
    assert.deepEqual(ws.opened, [WS], "the session shows in its own workspace's window");
  });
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

test("a credential another window stores before the old one is refused is taken", async (t) => {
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

// SharedStorage is the localStorage the app's windows share. afterRead runs
// once a read has its answer and before the reader can act on it, which is
// where another window's write can land. It has the removal too, though the
// page has no use for one, so a page that removes something is seen to.
class SharedStorage {
  afterRead: (() => void) | null = null;
  constructor(public value: string | null) {}
  getItem(): string | null {
    const seen = this.value;
    this.afterRead?.();
    return seen;
  }
  setItem(_key: string, value: string): void {
    this.value = value;
  }
  removeItem(): void {
    this.value = null;
  }
}

// waitLooks lets the page look for another window's credential n times.
async function waitLooks(t: TestContext, n: number): Promise<void> {
  for (let i = 0; i < n; i++) {
    await act(async () => {
      t.mock.timers.tick(CREDENTIAL_WAIT_MS);
    });
    await settle();
  }
}

test("a credential another window stores just as the old one is refused isn't lost", async (t) => {
  const core = new FakeCore();
  core.credential = "fresh";
  const storage = new SharedStorage("stale");
  // From the first refusal on, the other window's write lands right after
  // this page's next read of the storage, which still saw the old one.
  const racing: Fetch = async (input, init) => {
    const resp = await core.fetch(input, init);
    if (resp.status === 403 && storage.value === "stale") {
      storage.afterRead = () => {
        storage.afterRead = null;
        storage.value = "fresh";
      };
    }
    return resp;
  };
  await mounted(t, <Start fetchFn={racing} store={storedCredentials(storage)} code={null} workspace={new FakeWorkspace(WS)} />, async (root) => {
    await waitLooks(t, 2);
    assert.equal(storage.value, "fresh", "the other window's credential is gone from the storage");
    assert.deepEqual(rowNames(root), ["in-ws"], root.textContent);
  });
});

// MANY is more requests than a page needs that asks once for each credential.
// A page that asks again and again gets no answer past it, so its test fails
// instead of never ending.
const MANY = 200;

test("a reload with only an old credential stored asks for the link, and asks bunki-core no more", async (t) => {
  const core = new FakeCore();
  core.credential = "fresh";
  let asked = 0;
  const counting: Fetch = async (input, init) => {
    asked++;
    return asked > MANY ? new Promise<Response>(() => {}) : core.fetch(input, init);
  };
  const storage = new SharedStorage("stale");
  await mounted(t, <Start fetchFn={counting} store={storedCredentials(storage)} code={null} workspace={new FakeWorkspace(WS)} />, async (root) => {
    assert.ok(root.textContent.includes(OPEN_THE_LINK), root.textContent);
    const before = asked;
    assert.ok(before > 0, "the stored credential wasn't tried");
    await waitLooks(t, 10);
    assert.ok(root.textContent.includes(OPEN_THE_LINK), root.textContent);
    assert.equal(asked, before, "the page asked again with a credential already refused");
  });
});

test("two refused credentials the storage shows in turn aren't tried again, and a new one still is", async (t) => {
  const core = new FakeCore();
  core.credential = "fresh";
  let asked = 0;
  const counting: Fetch = async (input, init) => {
    asked++;
    return asked > MANY ? new Promise<Response>(() => {}) : core.fetch(input, init);
  };
  const storage = new SharedStorage("old");
  await mounted(t, <Start fetchFn={counting} store={storedCredentials(storage)} code={null} workspace={new FakeWorkspace(WS)} />, async (root) => {
    storage.value = "newer";
    const once = asked;
    await waitLooks(t, 1);
    assert.ok(asked > once, "the newer credential wasn't tried");
    const both = asked;
    for (const shown of ["old", "newer", "old", "newer"]) {
      storage.value = shown;
      await waitLooks(t, 1);
    }
    assert.equal(asked, both, "a credential already refused was tried again");
    assert.ok(root.textContent.includes(OPEN_THE_LINK), root.textContent);
    storage.value = "fresh";
    await waitLooks(t, 1);
    assert.deepEqual(rowNames(root), ["in-ws"]);
  });
});

// STILL_HERE is a person at a window that never changes: it has focus, no
// input comes and no timer runs out.
const STILL_HERE: PresenceHost = {
  addEventListener() {},
  removeEventListener() {},
  hasFocus: () => true,
  hidden: () => false,
  now: () => 0,
  setTimeout: () => null,
  clearTimeout() {},
};

// The list read calls the onRefused it was asked with. The presence word looks
// up the latest one when its answer comes, and the page says one last word,
// with the old credential, as it goes.
for (const { what, path } of [
  { what: "list read", path: "/api/tasks" },
  { what: "presence word", path: "/api/presence" },
]) {
  test(`a ${what} refused with the old credential after the page took the new one changes nothing`, async (t) => {
    const core = new FakeCore();
    core.credential = "old";
    const storage = new SharedStorage("old");
    // Once bunki-core has restarted, its refusals of path wait to be let go.
    let held = 0;
    let letGo = () => {};
    const late = new Promise<void>((resolve) => {
      letGo = resolve;
    });
    let asked = 0;
    const slow: Fetch = async (input, init) => {
      asked++;
      if (asked > MANY) {
        return new Promise<Response>(() => {});
      }
      const resp = await core.fetch(input, init);
      const sent = new Headers(init?.headers).get("X-Bunki-Credential");
      if (resp.status === 403 && sent === "old" && input === path) {
        held++;
        await late;
      }
      return resp;
    };
    await mounted(
      t,
      <Start fetchFn={slow} store={storedCredentials(storage)} code={null} workspace={new FakeWorkspace(WS)} presence={STILL_HERE} />,
      async (root) => {
        await click(byClass(root, "task").find((e) => e.textContent.includes("in-ws")));
        assert.ok(openedSession(root), "no session is open");
        core.credential = "fresh";
        storage.value = "fresh";
        await poll(t);
        assert.ok(!openedSession(root), "the page kept the old credential");
        assert.deepEqual(rowNames(root), ["in-ws"], root.textContent);

        await click(button(root, "New session"));
        const text = elements(root).find((e) => e.getAttribute("id") === "new-task-text");
        assert.ok(text);
        await act(async () => {
          Reflect.set(text, "value", "do the thing");
          text.dispatchEvent(new FakeEvent("input"));
        });

        assert.ok(held > 0, `no refusal of ${path} was held`);
        letGo();
        await settle();
        assert.ok(elements(root).includes(text), "what the window showed in it is lost");
        assert.equal(Reflect.get(text, "value"), "do the thing");

        // A refusal of the credential the page does hold still counts.
        core.credential = "next";
        await poll(t);
        assert.ok(root.textContent.includes(OPEN_THE_LINK), root.textContent);
      },
    );
  });
}

test("a session opened with the new credential stays open when a read with the old one is refused late", async (t) => {
  const core = new FakeCore();
  core.credential = "old";
  const storage = new SharedStorage("old");
  let held = 0;
  let letGo = () => {};
  const late = new Promise<void>((resolve) => {
    letGo = resolve;
  });
  const slow: Fetch = async (input, init) => {
    const resp = await core.fetch(input, init);
    if (resp.status === 403 && new Headers(init?.headers).get("X-Bunki-Credential") === "old" && input === "/api/tasks") {
      held++;
      await late;
    }
    return resp;
  };
  await mounted(
    t,
    <Start fetchFn={slow} store={storedCredentials(storage)} code={null} workspace={new FakeWorkspace(WS)} presence={STILL_HERE} />,
    async (root) => {
      await click(byClass(root, "task").find((e) => e.textContent.includes("in-ws")));
      core.credential = "fresh";
      storage.value = "fresh";
      await poll(t);
      assert.ok(!openedSession(root), "the page kept the old credential");
      await click(byClass(root, "task").find((e) => e.textContent.includes("in-ws")));
      const conversation = elements(root).find((e) => e.localName === "section" && e.hasClass("conversation"));
      assert.ok(conversation, "no session is open");

      assert.ok(held > 0, "no refusal was held");
      letGo();
      await settle();
      assert.ok(elements(root).includes(conversation), `the open session was closed: ${root.textContent}`);
      assert.deepEqual(rowNames(root), ["in-ws"]);
    },
  );
});

// The page's look for another window's credential can run once more before React
// stops it, so a newer one can take the place of the one it just gave the page.
test("a look that runs late swaps the credential, and a refusal of the one before it doesn't count against the new one", async (t) => {
  const core = new FakeCore();
  core.credential = "first";
  const storage = new SharedStorage(null);
  let held = 0;
  let letGo = () => {};
  const late = new Promise<void>((resolve) => {
    letGo = resolve;
  });
  let asked = 0;
  const slow: Fetch = async (input, init) => {
    asked++;
    if (asked > MANY) {
      return new Promise<Response>(() => {});
    }
    const resp = await core.fetch(input, init);
    if (resp.status === 403 && new Headers(init?.headers).get("X-Bunki-Credential") === "first") {
      held++;
      await late;
    }
    return resp;
  };
  await mounted(
    t,
    <Start fetchFn={slow} store={storedCredentials(storage)} code={null} workspace={new FakeWorkspace(WS)} presence={STILL_HERE} />,
    async (root) => {
      // A credential the core refuses has the page start its look again, which
      // this keeps.
      let look: (() => void) | undefined;
      const every = globalThis.setInterval;
      Reflect.set(globalThis, "setInterval", (fn: () => void, ms: number) => {
        if (ms === CREDENTIAL_WAIT_MS) {
          look = fn;
        }
        return every(fn, ms);
      });
      storage.value = "stale";
      await waitLooks(t, 1);
      Reflect.set(globalThis, "setInterval", every);
      assert.ok(look, "the page doesn't look again");
      storage.value = "first";
      await waitLooks(t, 1);
      assert.deepEqual(rowNames(root), ["in-ws"], root.textContent);

      core.credential = "second";
      await click(byClass(root, "task").find((e) => e.textContent.includes("in-ws")));
      assert.ok(held > 0, "no refusal was held");
      storage.value = "second";
      await act(async () => look?.());
      await settle();
      letGo();
      await settle();
      assert.deepEqual(rowNames(root), ["in-ws"], `what the window showed in it is lost: ${root.textContent}`);
    },
  );
});

// FakeBrowser stands for the app's windows: they share one origin's
// storage, a write in one window fires the storage event in every other
// window, as a browser does, and window.open is recorded.
class FakeBrowser {
  readonly origin = "http://127.0.0.1:7471";
  readonly items = new Map<string, string>();
  readonly opened: string[] = [];
  private readonly windows: FakeWin[] = [];

  window(root: string | null): Window {
    const win = new FakeWin(this, root);
    this.windows.push(win);
    return win as unknown as Window;
  }

  wrote(from: FakeWin, key: string, oldValue: string | null, newValue: string | null): void {
    for (const w of this.windows) {
      if (w !== from) {
        w.fire({ type: "storage", key, oldValue, newValue });
      }
    }
  }
}

type Listener = (event: Event) => void;

class FakeWin {
  readonly location: { search: string; href: string; origin: string };
  readonly history = { replaceState() {} };
  readonly localStorage: Pick<Storage, "getItem" | "setItem" | "removeItem">;
  private readonly listeners = new Map<string, Set<Listener>>();

  constructor(
    private readonly browser: FakeBrowser,
    root: string | null,
  ) {
    const address = windowAddress(browser.origin, root);
    this.location = { search: new URL(address).search, href: address, origin: browser.origin };
    const items = browser.items;
    this.localStorage = {
      getItem: (key) => items.get(key) ?? null,
      setItem: (key, value) => {
        const was = items.get(key) ?? null;
        items.set(key, String(value));
        browser.wrote(this, key, was, String(value));
      },
      removeItem: (key) => {
        const was = items.get(key) ?? null;
        items.delete(key);
        browser.wrote(this, key, was, null);
      },
    };
  }

  open(url: string): null {
    this.browser.opened.push(url);
    return null;
  }

  addEventListener(type: string, fn: Listener): void {
    let set = this.listeners.get(type);
    if (set === undefined) {
      set = new Set();
      this.listeners.set(type, set);
    }
    set.add(fn);
  }

  removeEventListener(type: string, fn: Listener): void {
    this.listeners.get(type)?.delete(fn);
  }

  fire(event: { type: string; key: string; oldValue: string | null; newValue: string | null }): void {
    for (const fn of [...(this.listeners.get(event.type) ?? [])]) {
      fn(event as unknown as Event);
    }
  }
}

const STARTED_NOTICE = "Started. The session shows in the list in a moment.";

// StartingCore answers a start with started-1 in WS, listed and with its
// prompt in its conversation from then on.
class StartingCore extends FakeCore {
  constructor() {
    super();
    const base = this.fetch;
    Reflect.set(this, "fetch", (async (input, init) => {
      const method = init?.method ?? "GET";
      if (method === "POST" && input === "/api/tasks") {
        this.tasks = [...this.tasks, { ...task("started-1", WS), name: "fresh" }];
      }
      if (method === "GET" && input === "/api/tasks/started-1/conversation?questions=1") {
        return reply(200, {
          schema: "bunki.conversation/v1",
          task: { id: "started-1", name: "fresh" },
          status: "ok",
          items: [{ id: "p1", kind: "prompt", text: "do the thing" }],
        });
      }
      return base(input, init);
    }) satisfies Fetch);
  }
}

// mountedMany renders each page into its own container, as each window
// shows its own page, and unmounts them all at the end.
async function mountedMany(t: TestContext, body: (mount: (ui: ReactElement) => Promise<FakeElement>) => Promise<void>): Promise<void> {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const shown: { root: ReturnType<typeof createRoot>; container: FakeElement }[] = [];
  const mount = async (ui: ReactElement) => {
    const container = dom.document.createElement("div");
    dom.document.body.appendChild(container);
    const root = createRoot(container as unknown as Element);
    shown.push({ root, container });
    await act(async () => {
      root.render(ui);
    });
    await settle();
    return container;
  };
  try {
    await body(mount);
  } finally {
    for (const { root, container } of shown) {
      await act(async () => {
        root.unmount();
      });
      container.remove();
    }
  }
}

// startIn starts a session from the window's new-session form in root's
// workspace.
async function startIn(page: FakeElement, root: string): Promise<void> {
  await click(button(page, "New session"));
  const select = elements(page).find((e) => e.getAttribute("id") === "new-task-workspace");
  assert.ok(select);
  await act(async () => {
    Reflect.set(select, "value", root);
    select.dispatchEvent(new FakeEvent("change"));
  });
  Reflect.deleteProperty(select, "value");
  const text = elements(page).find((e) => e.getAttribute("id") === "new-task-text");
  assert.ok(text);
  await act(async () => {
    Reflect.set(text, "value", "do the thing");
    text.dispatchEvent(new FakeEvent("input"));
  });
  const form = byClass(page, "new-task-form")[0];
  assert.ok(form);
  await act(async () => {
    form.dispatchEvent(new FakeEvent("submit"));
  });
  await settle();
}

// shownStarted is whether the page shows the Started notice outside its
// new-session form, which a start hides.
function shownStarted(page: FakeElement): boolean {
  const inForm = new Set(byClass(page, "new-task-form").flatMap((f) => elements(f)));
  return elements(page).some((e) => !inForm.has(e) && e.getAttribute("role") === "status" && e.textContent.includes(STARTED_NOTICE));
}

function openedSession(page: FakeElement): boolean {
  return elements(page).some((e) => e.localName === "section" && e.hasClass("conversation"));
}

// A start from the window a workspace was made in goes to that workspace's
// window (bunki#134). Until it carried the session there, that window came
// forward on Overview and neither window said the start had worked.
test("a start into another workspace opens the session in that workspace's window, with the Started notice", async (t) => {
  const core = new StartingCore();
  const browser = new FakeBrowser();
  await mountedMany(t, async (mount) => {
    const there = await mount(<App fetchFn={withNeeds(core.fetch)} workspace={addressWorkspace(browser.window(WS))} />);
    const here = await mount(<App fetchFn={withNeeds(core.fetch)} workspace={addressWorkspace(browser.window(OTHER))} />);
    await startIn(here, WS);
    assert.equal(core.starts.length, 1);
    assert.deepEqual(browser.opened, [windowAddress(browser.origin, WS)], "the workspace's window is asked for");
    assert.ok(shownStarted(there), `expected "${STARTED_NOTICE}" in the window on the session's workspace; saw: ${there.textContent}`);
    assert.ok(openedSession(there), "that window opens the session");
    assert.ok(!shownStarted(here), "the starting window doesn't say it as well");
  });
});

// What the person picked in the starting window after Start stays there too
// (bunki#112); the start still goes to its own workspace's window.
test("a start into another workspace leaves the session picked in the starting window open", async (t) => {
  const core = new StartingCore();
  core.tasks = [...core.tasks, { ...task("reading", OTHER), name: "reading" }];
  const browser = new FakeBrowser();
  let answer = () => {};
  const answered = new Promise<void>((resolve) => {
    answer = resolve;
  });
  const held: Fetch = async (input, init) => {
    const r = await core.fetch(input, init);
    if (init?.method === "POST" && input === "/api/tasks") {
      await answered;
    }
    return r;
  };
  await mountedMany(t, async (mount) => {
    const there = await mount(<App fetchFn={withNeeds(core.fetch)} workspace={addressWorkspace(browser.window(WS))} />);
    const here = await mount(<App fetchFn={withNeeds(held)} workspace={addressWorkspace(browser.window(OTHER))} />);
    await startIn(here, WS);
    await click(byClass(here, "task").find((e) => e.textContent.includes("reading")));
    assert.ok(openedSession(here), "the person opened a session of this window");
    answer();
    await settle();
    assert.ok(openedSession(here), "it stays open once the start is answered");
    assert.ok(openedSession(there), "the other window opens the new session");
    assert.ok(shownStarted(there), there.textContent);
  });
});

test("a window that opens for a start in its workspace opens the session, with the Started notice", async (t) => {
  const core = new StartingCore();
  const browser = new FakeBrowser();
  await mountedMany(t, async (mount) => {
    const here = await mount(<App fetchFn={withNeeds(core.fetch)} workspace={addressWorkspace(browser.window(OTHER))} />);
    await startIn(here, WS);
    assert.deepEqual(browser.opened, [windowAddress(browser.origin, WS)]);
    // The window the start asked for loads after it.
    const there = await mount(<App fetchFn={withNeeds(core.fetch)} workspace={addressWorkspace(browser.window(WS))} />);
    assert.ok(shownStarted(there), `expected "${STARTED_NOTICE}" in the window that opened; saw: ${there.textContent}`);
    assert.ok(openedSession(there), "that window opens the session");
    assert.ok(!shownStarted(here), "the starting window doesn't say it as well");
  });
});

// niwa's warnings go with the start, through the storage both windows share.
test("a start into another workspace shows niwa's warnings in that workspace's window", async (t) => {
  const core = new StartingCore();
  const browser = new FakeBrowser();
  Reflect.set(globalThis.window, "localStorage", browser.window(null).localStorage);
  t.after(() => Reflect.deleteProperty(globalThis.window, "localStorage"));
  const warned: Fetch = async (input, init) =>
    init?.method === "POST" && input === "/api/tasks"
      ? (await core.fetch(input, init), reply(200, { result: "started", id: "started-1", warnings: ["niwa: warning: made up"] }))
      : core.fetch(input, init);
  await mountedMany(t, async (mount) => {
    const there = await mount(<App fetchFn={withNeeds(warned)} workspace={addressWorkspace(browser.window(WS))} />);
    const here = await mount(<App fetchFn={withNeeds(warned)} workspace={addressWorkspace(browser.window(OTHER))} />);
    await startIn(here, WS);
    assert.ok(openedSession(there), "that window opens the session");
    assert.match(there.textContent, /niwa: warning: made up/);
    assert.doesNotMatch(here.textContent, /niwa: warning: made up/);
  });
});

test("a stored start opens only in its own workspace's window, once, and not when it's old or malformed", () => {
  const now = 1_000_000;
  const stored = handOff(WS, "started-1", now);
  assert.equal(handedTo(stored, WS, now), "started-1");
  assert.equal(handedTo(stored, WS, now + STARTED_FOR_MS), "started-1", "a window that took a minute to open");
  assert.equal(handedTo(stored, WS, now + STARTED_FOR_MS + 1), null, "older than that");
  assert.equal(handedTo(stored, WS, now - 1), null, "a time ahead of this window's clock");
  assert.equal(handedTo(stored, OTHER, now), null, "another workspace's window");
  assert.equal(handedTo(handOff(WS, "", now), WS, now), "", "niwa named no session");
  assert.equal(handedTo(handOff(WS, "x".repeat(257), now), WS, now), null, "a session id too long to be one");
  for (const bad of [null, "", "{", "[]", "null", '"s"', JSON.stringify({ root: WS, session: 7, at: now }), JSON.stringify({ root: WS, session: "s" })]) {
    assert.equal(handedTo(bad, WS, now), null, String(bad));
  }

  // Taking the start removes it: a second subscription in the same window
  // gets nothing.
  const browser = new FakeBrowser();
  const there = addressWorkspace(browser.window(WS), () => now);
  addressWorkspace(browser.window(OTHER), () => now).open(WS, "started-1");
  const got: string[] = [];
  there.started?.(WS, (s) => got.push(s))();
  there.started?.(WS, (s) => got.push(s))();
  assert.deepEqual(got, ["started-1"]);
  assert.equal(browser.items.get(STARTED_KEY), undefined);
});

test("the window New window opens marks the workspace of the window it came from, and doesn't say that it shows it", async (t) => {
  const core = new FakeCore();
  const browser = new FakeBrowser();
  await mountedMany(t, async (mount) => {
    const here = await mount(<App fetchFn={withNeeds(core.fetch)} workspace={addressWorkspace(browser.window(OTHER))} />);
    await click(byClass(here, "topbar-workspace")[0]);
    await click(button(here, NEW_WINDOW));
    assert.deepEqual(browser.opened, [windowAddress(browser.origin, null)]);
    const there = await mount(<App fetchFn={withNeeds(core.fetch)} workspace={addressWorkspace(browser.window(null))} />);
    const lines = () => byClass(there, "chooser-choice").map((e) => [e.getAttribute("title"), byClass(e, "chooser-state")[0]?.textContent, byClass(e, "icon").length, e.getAttribute("aria-current")]);
    assert.deepEqual(lines(), [
      [WS, OPEN_WORKSPACE, 1, null],
      [OTHER, CAME_FROM, 2, null],
    ]);
    assert.ok(there.textContent.includes(CHOOSE_HEADING));
    assert.equal(browser.items.get(OPENER_KEY), undefined, "it's taken out once it's read");
    const third = await mount(<App fetchFn={withNeeds(core.fetch)} workspace={addressWorkspace(browser.window(null))} />);
    assert.ok(!third.textContent.includes(CAME_FROM), "it marks nothing in a window opened later");
  });
});

test("an opener left in the storage counts for a short time, once, and only on the chooser", () => {
  const now = 1_000_000;
  const stored = JSON.stringify({ root: WS, at: now });
  assert.equal(openerIn(stored, now + OPENER_FOR_MS), WS);
  assert.equal(openerIn(stored, now + OPENER_FOR_MS + 1), null, "older than that");
  assert.equal(openerIn(stored, now - 1), null, "a time ahead of this window's clock");
  for (const bad of [null, "", "{", "[]", "null", '"s"', "7", JSON.stringify({ root: "relative", at: now }), JSON.stringify({ root: 7, at: now }), JSON.stringify({ root: WS })]) {
    assert.equal(openerIn(bad, now), null, String(bad));
  }

  const browser = new FakeBrowser();
  const opened = (root: string | null, at = now) => addressWorkspace(browser.window(root), () => at);
  opened(WS).open(null);
  assert.equal(opened(OTHER).from, null, "a window with a workspace takes nothing");
  assert.ok(browser.items.has(OPENER_KEY), "nor removes it");
  assert.equal(opened(null, now + OPENER_FOR_MS + 1).from, null);
  assert.ok(!browser.items.has(OPENER_KEY), "an old one is taken out too");
  opened(WS).open(OTHER);
  opened(null).open(null);
  assert.ok(!browser.items.has(OPENER_KEY), "only a window with a workspace that opens the chooser leaves one");
  assert.equal(opened(null).from, null);
});

test("a start that named no session opens that workspace's window on Overview, with the Started notice", async (t) => {
  const core = new StartingCore();
  const browser = new FakeBrowser();
  await mountedMany(t, async (mount) => {
    const there = await mount(<App fetchFn={withNeeds(core.fetch)} workspace={addressWorkspace(browser.window(WS))} />);
    addressWorkspace(browser.window(OTHER)).open(WS, "");
    await settle();
    assert.ok(shownStarted(there), there.textContent);
    assert.ok(!openedSession(there), "nothing to open");
  });
});

test("a start in another workspace is still asked a window for when storage refuses it", () => {
  const browser = new FakeBrowser();
  const win = browser.window(OTHER);
  Reflect.set(win, "localStorage", {
    getItem() {
      throw new Error("denied");
    },
    setItem() {
      throw new Error("denied");
    },
    removeItem() {
      throw new Error("denied");
    },
  });
  const ws = addressWorkspace(win);
  ws.open(WS, "started-1");
  assert.deepEqual(browser.opened, [windowAddress(browser.origin, WS)]);
  const got: string[] = [];
  ws.started?.(OTHER, (s) => got.push(s))();
  assert.deepEqual(got, []);
});

test("a question opened in one workspace is closed in the next one the window shows", async (t) => {
  const core = new FakeCore();
  const asked: Need = { identity: "q1", need_kind: "ask", text: "Which one?", shortened: false, notify_text: "Which one?", choices: [], age_seconds: 60, raised_by: { name: "anchor-a" } };
  // Check again has the page read the workspaces once more.
  const bridge = {
    observe: () => {},
    listed: () => {},
    onSelect: () => () => {},
    notificationsOff: async () => false,
    onNotificationsOff: () => () => {},
    recheck: async () => {},
    githubSignIn: async () => "signed-in" as const,
  };
  core.workspaces = { ...READY, setup: [{ id: "claude-sign-in", state: "unknown", sentence: "Claude Code may not be signed in.", fix: [] }] };
  await mounted(t, <App fetchFn={withNeeds(core.fetch, () => [asked])} workspace={new FakeWorkspace(WS)} bridge={bridge} />, async (root) => {
    const toggles = () => byClass(root, "ask-toggle").map((e) => e.getAttribute("aria-expanded"));
    await click(byClass(root, "rail-waiting")[0]);
    await click(byClass(root, "ask-toggle")[0]);
    assert.deepEqual(toggles(), ["true"]);
    // niwa no longer lists the workspace.
    core.workspaces = { ...READY, workspaces: READY.workspaces.filter((w) => w.root !== WS) };
    await click(byClass(root, "setup-check")[0]);
    await click(byClass(root, "chooser-choice").find((b) => b.textContent.includes(OTHER)));
    assert.deepEqual(rowNames(root), ["in-other"]);
    await click(byClass(root, "rail-waiting")[0]);
    assert.deepEqual(toggles(), ["false"]);
  });
});
