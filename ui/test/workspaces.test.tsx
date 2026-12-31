// The Workspaces screen, the ways to it, and what a window keeps, ends and
// shows once its person changes its workspace. The whole page is rendered into
// the fake DOM (see dom.ts) against a fake core whose answers a test can hold
// up. window.test.tsx has the window with no workspace, or a gone one.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { readStylesheet } from "../scripts/css.mjs";
import { FETCH_TIMEOUT_MS, type Fetch } from "../src/api";
import { App, POLL_MS } from "../src/App";
import { SETTLE_MS } from "../src/cardPlace";
import { CHOOSE_HEADING, MAKE_WORKSPACE, OPEN_HERE, OPEN_WORKSPACE, READING_WORKSPACES, TRY_AGAIN, WORKSPACES_HEADING, WORKSPACES_LEAD } from "../src/Chooser";
import { FIND } from "../src/FindField";
import { FRAME_KEY } from "../src/frameShape";
import { DISMISS, FORGET, GO_ON } from "../src/MakeView";
import { ASK_REMOVE } from "../src/MoreMenu";
import { NOT_READ } from "../src/NewTask";
import { REMOVE_SESSION } from "../src/RemoveQuestion";
import type { MakeRecord, TaskEntry, Workspace, Workspaces } from "../src/types";
import type { WindowWorkspace } from "../src/windowWorkspace";
import { ALL_WORKSPACES } from "../src/WorkspaceMenu";
import { elements, FakeElement, FakeEvent, installDom, selectedValue } from "./dom";
import { chooseIn } from "./menu";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
Reflect.set(dom.document, "oninput", null);
// The fake DOM ignores focus(); these tests follow it.
FakeElement.prototype.focus = function (this: FakeElement) {
  dom.document.activeElement = this;
};
const { createRoot } = await import("react-dom/client");

const HERON = "/work/heron";
const WREN = "/work/wren";
const FINCH = "/work/finch";

function task(id: string, root: string): TaskEntry {
  return { id, name: id, created: "2026-12-01T10:00:00Z", agent: "claude", workspace_root: root, mark: "your_turn" };
}

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status });
}

function workspace(root: string, name = root.split("/").pop() ?? ""): Workspace {
  return { name, root, skills: true };
}

// heldUp is a promise and the call that lets it go.
function heldUp(): { until: Promise<void>; answer: () => Promise<void> } {
  let release = () => {};
  const until = new Promise<void>((resolve) => {
    release = resolve;
  });
  return {
    until,
    answer: async () => {
      release();
      await settle();
    },
  };
}

// Core lists a session in each workspace. A test holds up the answer to a
// request by its method and path in held.
class Core {
  tasks: TaskEntry[] = [task("h-one", HERON), task("w-one", WREN)];
  workspaces: Workspaces = { schema: "bunki.workspaces/v1", state: "ready", workspaces: [workspace(HERON), workspace(WREN), workspace(FINCH)] };
  held = new Map<string, Promise<void>>();
  posts: { path: string; body: string }[] = [];
  startAnswer: unknown = { result: "started", id: "started-1" };
  sendAnswer: unknown = { result: "delivered" };
  runAs: unknown[] = [];
  lastMake: unknown = null;
  // records are the workspaces that aren't finished.
  records: MakeRecord[] = [];
  // gone says bunki-core doesn't answer.
  gone = false;
  readonly fetch: Fetch = async (input, init) => {
    const method = init?.method ?? "GET";
    const path = input.split("?")[0] ?? "";
    if (method === "POST") {
      this.posts.push({ path, body: String(init?.body) });
    }
    // What's asked for is read now, however late the answer is.
    const answer = this.answer(method, path);
    await this.held.get(`${method} ${path}`);
    if (this.gone) {
      throw new TypeError("fetch failed");
    }
    return answer;
  };

  private answer(method: string, path: string): Response {
    if (method === "POST" && path === "/api/tasks") {
      return reply(200, this.startAnswer);
    }
    if (method === "POST" && path === "/api/makes") {
      return reply(200, { result: "started", id: "m-1" });
    }
    if (method === "DELETE" && path.startsWith("/api/makes/")) {
      this.records = this.records.filter((r) => path !== `/api/makes/${r.id}`);
      return reply(200, { result: "dismissed" });
    }
    if (method === "POST" && path.endsWith("/messages")) {
      return reply(200, this.sendAnswer);
    }
    if (method === "POST" && path.endsWith("/remove")) {
      this.tasks = this.tasks.filter((t) => path !== `/api/tasks/${t.id}/remove`);
      return reply(200, { result: "removed", declined: [] });
    }
    switch (path) {
      case "/api/tasks":
        return reply(200, { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: this.tasks });
      case "/api/workspaces":
        return reply(200, this.workspaces);
      case "/api/run-as":
        return reply(200, { schema: "bunki.run-as/v1", options: this.runAs });
      case "/api/makes":
        return reply(200, { schema: "bunki.makes/v1", current: null, last: this.lastMake, records: this.records });
      case "/api/lineage":
        return reply(200, { schema: "bunki.lineage/v1", workspace_root: HERON, status: "ok", links: [] });
    }
    const id = /^\/api\/tasks\/([^/]+)\/conversation$/.exec(path)?.[1];
    if (id !== undefined) {
      return reply(200, { schema: "bunki.conversation/v1", task: { id, name: id }, status: "ok", items: [{ id: "p1", kind: "prompt", text: `said in ${id}` }] });
    }
    return reply(404, {});
  }
}

// Win records what the page asks of its window.
class Win implements WindowWorkspace {
  chosen: string[] = [];
  opened: (string | null)[] = [];
  constructor(public root: string | null) {}
  choose(root: string): void {
    this.chosen.push(root);
  }
  open(root: string | null, started?: string): void {
    this.opened.push(started === undefined ? root : `${root} ${started}`);
  }
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 30; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

function byClass(root: FakeElement, name: string): FakeElement[] {
  return elements(root).filter((e) => e.hasClass(name));
}

function one(root: FakeElement, name: string): FakeElement {
  const found = byClass(root, name);
  assert.equal(found.length, 1, `one .${name}`);
  return found[0] as FakeElement;
}

class Page {
  readonly ws: Win;
  readonly storage = new Map<string, string>();
  select: (id: string) => void = () => {};
  readonly bridge = {
    observe: () => {},
    listed: () => {},
    onSelect: (fn: (id: string) => void) => {
      this.select = fn;
      return () => {};
    },
    notificationsOff: async () => false,
    onNotificationsOff: () => () => {},
    recheck: async () => {},
    githubSignIn: async () => "signed-in" as const,
  };

  constructor(
    private readonly t: TestContext,
    readonly root: FakeElement,
    readonly core: Core,
    at: string | null,
  ) {
    this.ws = new Win(at);
  }

  get main(): FakeElement {
    return one(this.root, "main");
  }

  // open is the session whose conversation shows, by what was said in it.
  get open(): string | undefined {
    const shown = byClass(this.main, "conversation")[0];
    return shown === undefined ? undefined : (/said in ([a-z-]+one)/.exec(shown.textContent)?.[1] ?? "one with nothing read");
  }

  get rows(): string[] {
    return byClass(one(this.root, "task-list"), "task-name").map((e) => e.textContent);
  }

  get title(): string | undefined {
    return byClass(this.root, "topbar-workspace")[0]?.textContent;
  }

  get lines(): FakeElement[] {
    return byClass(this.root, "chooser-choice");
  }

  line(root: string): FakeElement {
    const found = this.lines.find((e) => e.getAttribute("title") === root);
    assert.ok(found, `a line for ${root}`);
    return found;
  }

  field(id: string): FakeElement {
    const found = elements(this.root).find((e) => e.getAttribute("id") === id);
    assert.ok(found, `the page has ${id}`);
    return found;
  }

  text(id: string): unknown {
    return Reflect.get(this.field(id), "value") ?? "";
  }

  async type(field: FakeElement, value: string, event = "input"): Promise<void> {
    Reflect.set(field, "value", value);
    await this.send(field, new FakeEvent(event));
  }

  async send(el: FakeElement | undefined, event: FakeEvent): Promise<void> {
    assert.ok(el, "the control is there");
    await act(async () => {
      el.dispatchEvent(event);
    });
    await settle();
  }

  click(el: FakeElement | undefined): Promise<void> {
    return this.send(el, new FakeEvent("click"));
  }

  submit(name: string): Promise<void> {
    return this.send(one(this.root, name), new FakeEvent("submit"));
  }

  session(id: string): Promise<void> {
    return this.click(byClass(this.root, "task").find((e) => byClass(e, "task-name")[0]?.textContent === id));
  }

  // entry is an entry of the menu under the workspace's name, by its words.
  entry(words: string): FakeElement {
    const found = byClass(one(this.root, "workspace-menu"), "more-item").find((e) => e.textContent === words);
    assert.ok(found, `an entry ${words}`);
    return found;
  }

  // again is Workspaces in the list's menu, which reads them again while the
  // screen shows.
  get again(): FakeElement {
    const found = byClass(this.root, "menu-item").filter((e) => e.getAttribute("title") === WORKSPACES_HEADING);
    assert.equal(found.length, 1, "one Workspaces in the list's menu");
    return found[0] as FakeElement;
  }

  // all opens the Workspaces screen from the title bar.
  async all(): Promise<void> {
    await this.click(one(this.root, "topbar-workspace"));
    await this.click(this.entry(ALL_WORKSPACES));
  }

  // change goes to another workspace by that screen and its line.
  async change(root: string): Promise<void> {
    await this.all();
    await this.click(this.line(root));
  }

  async poll(): Promise<void> {
    await act(async () => this.t.mock.timers.tick(POLL_MS));
    await settle();
  }

  // startNew writes a request in the new-session form and starts it.
  async startNew(text: string, where?: string): Promise<void> {
    await this.click(one(this.root, "rail-new"));
    if (where !== undefined) {
      const select = this.field("new-task-workspace");
      await this.type(select, where, "change");
      Reflect.deleteProperty(select, "value");
    }
    await this.type(this.field("new-task-text"), text);
    await this.submit("new-task-form");
  }
}

interface Options {
  core?: Core;
  root?: string | null;
  width?: number;
  before?: (page: Page) => void;
}

async function withPage(t: TestContext, { core = new Core(), root: at = HERON, width = 1280, before }: Options, body: (page: Page) => Promise<void>): Promise<void> {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const page = new Page(t, container, core, at);
  before?.(page);
  Reflect.set(window, "innerWidth", width);
  const storage = { getItem: (key: string) => page.storage.get(key) ?? null, setItem: (key: string, value: string) => void page.storage.set(key, value) };
  const root = createRoot(container as unknown as Element);
  try {
    await act(async () => root.render(<App fetchFn={withNeeds(core.fetch)} workspace={page.ws} bridge={page.bridge} frameStorage={storage} />));
    await settle();
    await body(page);
  } finally {
    await act(async () => root.unmount());
    container.remove();
    dom.document.activeElement = dom.document.body;
    Reflect.deleteProperty(window, "innerWidth");
    t.mock.timers.reset();
  }
}

// ---- The screen

test("the Workspaces screen has a line for each workspace, and says which one the window shows", async (t) => {
  await withPage(t, {}, async (page) => {
    await page.all();
    const screen = one(page.main, "chooser");
    assert.equal(elements(screen).find((e) => e.localName === "h2")?.textContent, WORKSPACES_HEADING);
    assert.equal(one(screen, "chooser-lead").textContent, WORKSPACES_LEAD);
    assert.ok(!screen.textContent.includes(CHOOSE_HEADING), "only a window without a workspace is told to choose one");
    assert.deepEqual(
      page.lines.map((e) => [byClass(e, "chooser-name")[0]?.textContent, byClass(e, "chooser-state")[0]?.textContent, e.getAttribute("aria-current"), byClass(e, "icon").length]),
      [
        ["heron", OPEN_HERE, "true", 1],
        ["wren", OPEN_WORKSPACE, null, 1],
        ["finch", OPEN_WORKSPACE, null, 1],
      ],
    );
  });
});

test("a line's tooltip and its name for a screen reader hold the folder, which shows only where two workspaces have one name", async (t) => {
  const core = new Core();
  core.workspaces = { ...core.workspaces, workspaces: [workspace(HERON), workspace(WREN, "twin"), workspace(FINCH, "twin")] };
  await withPage(t, { core }, async (page) => {
    await page.all();
    assert.deepEqual(
      page.lines.map((e) => [e.getAttribute("title"), e.textContent, one(e, "chooser-root").hasClass("only-heard"), e.getAttribute("aria-label")]),
      [
        [HERON, `heron ${HERON} ${OPEN_HERE}`, true, null],
        [WREN, `twin ${WREN} ${OPEN_WORKSPACE}`, false, null],
        [FINCH, `twin ${FINCH} ${OPEN_WORKSPACE}`, false, null],
      ],
    );
  });
  const rules = readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css");
  const hidden = rules.flatMap((r) => (r.type === "rule" && r.selectors.includes(".chooser-root.only-heard") ? r.declarations : [])).map((d) => `${d.property}: ${d.value}`);
  assert.ok(hidden.includes("position: absolute") && hidden.includes("clip-path: inset(50%)"), "it takes no room, and is still read out");
  assert.ok(!hidden.some((d) => /^(display|visibility):/.test(d)));
});

test("a press on another workspace's line shows that workspace, and one on the window's own leads to Overview", async (t) => {
  await withPage(t, {}, async (page) => {
    await page.session("h-one");
    await page.all();
    await page.click(page.line(HERON));
    assert.deepEqual(page.ws.chosen, [], "the workspace is the same");
    assert.equal(byClass(page.main, "overview").length, 1);
    assert.deepEqual(page.rows, ["h-one"]);

    await page.change(WREN);
    assert.deepEqual(page.ws.chosen, [WREN]);
    assert.deepEqual([page.title, page.rows, byClass(page.main, "overview").length], ["wren", ["w-one"], 1]);
    await page.all();
    assert.equal(page.line(WREN).getAttribute("aria-current"), "true");
    assert.equal(page.line(HERON).getAttribute("aria-current"), null);
    assert.deepEqual(page.ws.opened, [], "no other window opens");
  });
});

test("Make a workspace leads from the screen to its form, and isn't there while a setup item is failing", async (t) => {
  const core = new Core();
  await withPage(t, { core }, async (page) => {
    await page.all();
    assert.equal(one(page.main, "chooser-make").textContent, MAKE_WORKSPACE);
    core.workspaces = { ...core.workspaces, setup: [{ id: "claude-sign-in", state: "failing", sentence: "Claude Code isn't signed in.", fix: [] }] };
    await page.all();
    assert.equal(byClass(page.main, "chooser-make").length, 0);
    core.workspaces = { ...core.workspaces, setup: [] };
    await page.all();
    await page.click(one(page.main, "chooser-make"));
    assert.equal(byClass(page.main, "chooser").length, 0);
    assert.equal(byClass(page.main, "new-task-form").length, 1);
    // The form's own button for it is under More options, which is open then.
    const more = one(page.main, "new-task-more");
    assert.equal(byClass(more, "make-open").length, 1);
    assert.equal(more.hasAttribute("open"), true, "the button it leads to is in sight");
  });
});

// toMake follows the Workspaces screen's Make a workspace.
async function toMake(page: Page): Promise<void> {
  await page.all();
  await page.click(one(page.main, "chooser-make"));
}
const moreOpen = (page: Page) => one(page.main, "new-task-more").hasAttribute("open");

test("each visit by the screen's Make a workspace opens More options, also after the person closed it, and keeps what was written", async (t) => {
  await withPage(t, {}, async (page) => {
    await page.click(one(page.root, "rail-new"));
    await page.type(page.field("new-task-text"), "a long job");
    await toMake(page);
    assert.equal(moreOpen(page), true);
    assert.equal(page.text("new-task-text"), "a long job");
    const more = one(page.main, "new-task-more");
    Reflect.set(more, "open", false);
    await page.send(more, new FakeEvent("toggle"));
    assert.equal(moreOpen(page), false, "the person closed it");
    await toMake(page);
    assert.equal(moreOpen(page), true);
    assert.equal(page.text("new-task-text"), "a long job");
    await page.click(one(page.main, "make-open"));
    assert.equal(byClass(page.main, "make-form").length, 1);
  });
});

test("every New session leaves More options closed where a workspace is chosen, also after a visit that made none, and keeps what was written", async (t) => {
  const ways: [string, number, (page: Page) => FakeElement | undefined][] = [
    ["the list", 1280, (page) => one(page.root, "rail-new")],
    ["the icon bar", 480, (page) => byClass(page.root, "icon-item").find((e) => e.getAttribute("aria-label") === "New session")],
    ["Overview", 1280, (page) => elements(one(page.main, "overview")).find((e) => e.localName === "button" && e.textContent === "New session")],
  ];
  for (const [way, width, button] of ways) {
    const core = new Core();
    if (way === "Overview") {
      core.tasks = [];
    }
    await withPage(t, { core, width }, async (page) => {
      const press = async () => {
        await page.click(one(page.root, "wordmark"));
        await page.click(button(page));
      };
      await press();
      assert.equal(moreOpen(page), false, way);
      await page.type(page.field("new-task-text"), "a long job");
      await toMake(page);
      assert.equal(moreOpen(page), true, way);
      await press();
      assert.equal(moreOpen(page), false, `${way}, after a visit`);
      assert.equal(page.text("new-task-text"), "a long job", way);
    });
  }
});

test("the screen's Make a workspace brings the form's into view, and a second click right after it presses nothing there", async (t) => {
  await withPage(t, {}, async (page) => {
    const brought: string[] = [];
    Reflect.set(FakeElement.prototype, "scrollIntoView", function (this: FakeElement) {
      brought.push(`${this.className}, ${one(page.main, "new-task-more").hasAttribute("open") ? "in the open part" : "out of sight"}`);
    });
    try {
      await toMake(page);
    } finally {
      Reflect.deleteProperty(FakeElement.prototype, "scrollIntoView");
    }
    assert.deepEqual(brought, ["make-open, in the open part"]);
    const second = new FakeEvent("click", { detail: 2, timeStamp: performance.now() });
    await page.send(one(page.main, "make-open"), second);
    assert.equal(byClass(page.main, "make-form").length, 0, "the second click is dropped");
    assert.equal(second.defaultPrevented, true, "so More options doesn't close under it either");
    // A key's click counts none, and is meant for what has the focus.
    await page.send(one(page.main, "make-open"), new FakeEvent("click", { detail: 0, timeStamp: performance.now() }));
    assert.equal(byClass(page.main, "make-form").length, 1);
  });
});

test("Make a workspace isn't on the screen while the first list is being read, and is once it's read or the read has failed", async (t) => {
  for (const gone of [false, true]) {
    const core = new Core();
    core.gone = gone;
    const first = heldUp();
    core.held.set("GET /api/workspaces", first.until);
    await withPage(t, { core, root: null }, async (page) => {
      const makes = () => byClass(page.main, "chooser-make").length;
      assert.ok(one(page.main, "chooser").textContent.includes(READING_WORKSPACES));
      assert.equal(makes(), 0, "while it's read");
      await first.answer();
      assert.equal(page.lines.length, gone ? 0 : 3);
      assert.equal(makes(), 1, gone ? "once the read has failed" : "once it's read");
    });
  }
});

test("Make a workspace comes once a core that never answers has had its time", async (t) => {
  const core = new Core();
  core.held.set("GET /api/workspaces", new Promise(() => {}));
  // The reads' time limits end when the test says so.
  const limits: (() => void)[] = [];
  const real = globalThis.setTimeout;
  t.mock.method(globalThis, "setTimeout", ((fn: () => void, ms?: number) => (ms === FETCH_TIMEOUT_MS ? (limits.push(fn), real(() => {}, 0)) : real(fn, ms))) as typeof setTimeout);
  await withPage(t, { core, root: null }, async (page) => {
    assert.equal(byClass(page.main, "chooser-make").length, 0, "while it's read");
    await act(async () => limits.splice(0).forEach((end) => end()));
    await settle();
    assert.ok(one(page.main, "chooser").textContent.includes(`${NOT_READ} ${TRY_AGAIN}`));
    assert.equal(byClass(page.main, "chooser-make").length, 1);
  });
});

test("Workspaces pressed after a failed read takes Make a workspace away until that read ends, and keeps the focus", async (t) => {
  const core = new Core();
  core.gone = true;
  await withPage(t, { core, root: null }, async (page) => {
    one(page.main, "chooser-make").focus();
    const second = heldUp();
    core.held.set("GET /api/workspaces", second.until);
    // The browser gives a button that's pressed the focus.
    const again = page.again;
    again.focus();
    await page.click(again);
    assert.equal(byClass(page.main, "chooser-make").length, 0);
    // A browser takes the focus from a button that goes or is turned off.
    const kept = () => dom.document.activeElement === again && page.again === again && !again.hasAttribute("disabled");
    assert.ok(kept(), "while it's read");
    await second.answer();
    assert.equal(byClass(page.main, "chooser-make").length, 1);
    assert.ok(kept(), "once the read has failed");
  });
});

test("the screen reads the workspaces again as it's opened, and says while it has read none yet", async (t) => {
  const core = new Core();
  const first = heldUp();
  core.held.set("GET /api/workspaces", first.until);
  await withPage(t, { core }, async (page) => {
    await page.all();
    assert.ok(one(page.main, "chooser").textContent.includes(READING_WORKSPACES));
    await first.answer();
    assert.equal(page.lines.length, 3);
    // One made since, in a terminal say.
    core.workspaces = { ...core.workspaces, workspaces: [...core.workspaces.workspaces, workspace("/work/new")] };
    await page.click(one(page.root, "wordmark"));
    await page.all();
    assert.equal(page.lines.length, 4);
  });
});

for (const { root, kind } of [
  { root: HERON, kind: "a window with a workspace" },
  { root: null, kind: "a window without one" },
]) {
  test(`${kind} says that the workspaces couldn't be read, and Workspaces reads them again at once`, async (t) => {
    const core = new Core();
    core.gone = true;
    await withPage(t, { core, root }, async (page) => {
      const says = () => byClass(one(page.main, "chooser"), "notice").map((e) => e.textContent);
      const asks = root === null ? [CHOOSE_HEADING] : [];
      if (root !== null) {
        await page.all();
      }
      assert.deepEqual(says(), [...asks, `${NOT_READ} ${TRY_AGAIN}`]);
      assert.equal(page.lines.length, 0);
      // Still nothing: it says it's reading while it is, then the same again.
      const second = heldUp();
      core.held.set("GET /api/workspaces", second.until);
      await page.click(page.again);
      assert.deepEqual(says(), [...asks, READING_WORKSPACES]);
      await second.answer();
      assert.deepEqual(says(), [...asks, `${NOT_READ} ${TRY_AGAIN}`]);
      core.gone = false;
      await page.click(page.again);
      assert.deepEqual(says(), asks);
      assert.equal(page.lines.length, 3);
    });
  });
}

// ---- The ways to it

test("the title bar's workspace is a button with an arrow that opens a menu, its name whole in its tooltip, and the menu leads to the screen", async (t) => {
  const long = "a-workspace-with-a-name-much-longer-than-the-title-bar-has-room-for-in-a-narrow-window";
  const core = new Core();
  core.workspaces = { ...core.workspaces, workspaces: [workspace(HERON, long), workspace(WREN)] };
  await withPage(t, { core }, async (page) => {
    const button = one(one(page.root, "topbar"), "topbar-workspace");
    assert.equal(button.localName, "button");
    assert.equal(button.textContent, long);
    assert.equal(button.getAttribute("title"), `${long}, ${HERON}`);
    assert.equal(button.getAttribute("aria-label"), `${long}, ${WORKSPACES_HEADING}`);
    assert.equal(byClass(button, "icon").length, 1);
    assert.equal(button.getAttribute("aria-haspopup"), "menu");
    await page.click(button);
    assert.equal(byClass(page.main, "chooser").length, 0, "the menu alone opens");
    await page.click(page.entry(ALL_WORKSPACES));
    assert.equal(byClass(page.main, "chooser").length, 1);
    assert.equal(byClass(page.root, "workspace-menu").length, 0);
  });
  await withPage(t, { root: null }, async (page) => {
    assert.equal(byClass(page.root, "topbar-workspace").length, 0, "a window with no workspace has no such button");
  });
});

test("the list's menu and the icon bar have Workspaces right after Overview, marked while the screen shows", async (t) => {
  for (const [width, item] of [
    [1280, "menu-item"],
    [480, "icon-item"],
  ] as const) {
    await withPage(t, { width }, async (page) => {
      const items = () => byClass(page.root, item);
      const word = (e: FakeElement) => (byClass(e, "menu-label")[0] ?? byClass(e, "icon-word")[0])?.textContent;
      const at = items().findIndex((e) => word(e) === "Overview");
      const button = items()[at + 1];
      assert.ok(button);
      assert.deepEqual([word(button), button.getAttribute("title"), button.getAttribute("aria-label"), button.getAttribute("aria-current")], [WORKSPACES_HEADING, WORKSPACES_HEADING, WORKSPACES_HEADING, null]);
      await page.click(button);
      assert.equal(byClass(page.main, "chooser").length, 1, item);
      assert.deepEqual(items().filter((e) => e.getAttribute("aria-current") === "page").map(word), [WORKSPACES_HEADING]);
    });
  }
});

test("the title bar has the wordmark and the workspace's name, and no other button", async (t) => {
  await withPage(t, {}, async (page) => {
    const buttons = elements(one(page.root, "topbar")).filter((e) => e.localName === "button");
    assert.deepEqual(buttons.map((e) => e.getAttribute("class")), ["wordmark", "topbar-workspace"]);
  });
});

test("the stylesheet: in the title bar a long name is cut before its arrow, and the menu's current item and the icon bar lie as drawn", () => {
  const rules = readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css");
  const value = (selector: string, property: string) =>
    rules
      .flatMap((r) => (r.type === "rule" && r.media === null && r.selectors.includes(selector) ? r.declarations : []))
      .filter((d) => d.property === property)
      .at(-1)?.value;
  assert.deepEqual(["overflow", "text-overflow", "white-space"].map((p) => value(".topbar-name", p)), ["hidden", "ellipsis", "nowrap"]);
  assert.equal(value(".topbar-workspace", "min-width"), "0");
  assert.equal(value(".topbar .icon", "flex"), "none");
  assert.equal(value(".wordmark-heading", "flex"), "none", "the wordmark gives none of its width");
  assert.equal(value(".wordmark", "white-space"), "nowrap", "the wordmark stays on one line");
  // 30 pixels high with its line of 24, and rounded like the workspace's button beside it.
  assert.equal(value(".wordmark", "line-height"), "var(--lh-wordmark)");
  assert.equal(value(".wordmark", "padding"), "3px var(--s-2)");
  assert.equal(value(".wordmark", "border-radius"), "var(--r-2)");
  assert.equal(value(".topbar-workspace", "border-radius"), "var(--r-2)");
  assert.equal(value(".icon-bar", "grid-template-columns"), "minmax(0, 1fr)", "the icon bar's longest word, Workspaces in bold, would widen its item");
  assert.equal(value(".menu-item.current", "position"), "relative", "the item below would cover the line round the current one under the pointer");
  assert.deepEqual([value(".menu", "display"), value(".menu :focus-visible", "z-index")], ["grid", "1"], "the current item would cover the focus ring of the one beside it");
  assert.equal(value(".tasks.bar .fold-row", "padding-bottom"), "var(--s-1)", "the icon bar would start 4 pixels too low");
});

// ---- What outlives a change of workspace, and what ends with it

test("a message being written stays in its session through a change of workspace, and is neither sent nor moved", async (t) => {
  const core = new Core();
  await withPage(t, { core }, async (page) => {
    await page.session("h-one");
    await page.type(page.field("message-text"), "half a thought");
    await page.change(WREN);
    await page.session("w-one");
    assert.equal(page.text("message-text"), "", "it moved to another workspace's session");
    await page.type(page.field("message-text"), "another");
    await page.change(HERON);
    await page.session("h-one");
    assert.equal(page.text("message-text"), "half a thought");
    await page.change(WREN);
    await page.session("w-one");
    assert.equal(page.text("message-text"), "another");
    assert.deepEqual(core.posts, []);
  });
});

test("a send refused after the workspace changed keeps its text, and says why once its session is opened again", async (t) => {
  const core = new Core();
  const late = heldUp();
  core.held.set("POST /api/tasks/h-one/messages", late.until);
  core.sendAnswer = { result: "refused", reason: "busy", sentence: "niwa turned this down.", detail: "" };
  await withPage(t, { core }, async (page) => {
    await page.session("h-one");
    await page.type(page.field("message-text"), "half a thought");
    await page.submit("message-box");
    assert.equal(core.posts.length, 1);
    await page.change(WREN);
    await page.session("w-one");
    await late.answer();
    assert.equal(page.text("message-text"), "");
    assert.ok(!page.root.textContent.includes("niwa turned this down."));
    await page.change(HERON);
    await page.session("h-one");
    assert.equal(page.text("message-text"), "half a thought");
    assert.ok(page.root.textContent.includes("niwa turned this down."));
    assert.equal(core.posts.length, 1, "it was sent again");
  });
});

test("the new-session form keeps what's written in it for each workspace apart", async (t) => {
  await withPage(t, {}, async (page) => {
    await page.click(one(page.root, "rail-new"));
    await page.type(page.field("new-task-text"), "for heron");
    await page.change(WREN);
    await page.click(one(page.root, "rail-new"));
    assert.equal(page.text("new-task-text"), "");
    assert.equal(selectedValue(page.field("new-task-workspace")), WREN, "a start goes to the workspace the window shows");
    await page.type(page.field("new-task-text"), "for wren");
    await page.change(HERON);
    await page.click(one(page.root, "rail-new"));
    assert.equal(page.text("new-task-text"), "for heron");
    assert.equal(selectedValue(page.field("new-task-workspace")), HERON);
  });
});

test("what's written before the window has a workspace goes with it to the first one", async (t) => {
  await withPage(t, { root: null }, async (page) => {
    await page.click(one(page.main, "chooser-make"));
    const text = elements(page.root).find((e) => e.getAttribute("id") === "new-task-text");
    if (text === undefined) {
      assert.fail("the form shows its request");
    }
    await page.type(text, "the first thing");
    await page.click(one(page.root, "wordmark"));
    await page.click(page.line(WREN));
    await page.click(one(page.root, "rail-new"));
    assert.equal(page.text("new-task-text"), "the first thing");
    assert.equal(selectedValue(page.field("new-task-workspace")), WREN);
  });
});

test("a start answered after the workspace changed opens nothing in the next one, and clears the form it came from", async (t) => {
  const core = new Core();
  const late = heldUp();
  core.held.set("POST /api/tasks", late.until);
  await withPage(t, { core }, async (page) => {
    await page.startNew("a long job");
    await page.change(WREN);
    core.tasks = [...core.tasks, task("started-1", HERON)];
    await late.answer();
    assert.equal(byClass(page.main, "overview").length, 1, "the next workspace's Overview stays");
    assert.deepEqual([page.title, page.rows, page.open], ["wren", ["w-one"], undefined]);
    assert.ok(!page.root.textContent.includes("Started."));
    assert.deepEqual(page.ws.opened, []);
    await page.change(HERON);
    assert.ok(page.rows.includes("started-1"), "its session is in its own workspace's list");
    await page.click(one(page.root, "rail-new"));
    assert.equal(page.text("new-task-text"), "");
  });
});

test("a start refused after the workspace changed says so in the form it came from, and in no other", async (t) => {
  const core = new Core();
  const late = heldUp();
  core.held.set("POST /api/tasks", late.until);
  core.startAnswer = { result: "refused", reason: "busy", sentence: "niwa turned this start down.", detail: "" };
  await withPage(t, { core }, async (page) => {
    await page.startNew("a long job");
    await page.change(WREN);
    await page.click(one(page.root, "rail-new"));
    await page.type(page.field("new-task-text"), "for wren");
    await late.answer();
    assert.ok(!page.root.textContent.includes("niwa turned this start down."));
    assert.equal(page.text("new-task-text"), "for wren");
    await page.change(HERON);
    await page.click(one(page.root, "rail-new"));
    assert.ok(page.root.textContent.includes("niwa turned this start down."));
    assert.equal(page.text("new-task-text"), "a long job");
  });
});

test("a start sent to a third workspace goes to that one's window, though this window has changed its own meanwhile", async (t) => {
  const core = new Core();
  const late = heldUp();
  core.held.set("POST /api/tasks", late.until);
  await withPage(t, { core }, async (page) => {
    await page.startNew("a long job", FINCH);
    await page.change(WREN);
    await page.session("w-one");
    await late.answer();
    assert.deepEqual(page.ws.opened, [`${FINCH} started-1`]);
    assert.equal(page.open, "w-one", "what the person opened since stays");
  });
});

test("warnings of a start that named no session show over its own workspace's Overview alone", async (t) => {
  const core = new Core();
  const late = heldUp();
  core.held.set("POST /api/tasks", late.until);
  core.startAnswer = { result: "started", id: "", warnings: ["niwa: warning: made up"] };
  await withPage(t, { core }, async (page) => {
    await page.startNew("a long job");
    await page.change(WREN);
    await late.answer();
    assert.ok(!page.root.textContent.includes("made up"), "another workspace's warning shows here");
    await page.change(HERON);
    assert.ok(page.root.textContent.includes("made up"));
  });
});

for (const [when, early] of [
  ["before", true],
  ["after", false],
] as const) {
  test(`warnings of a start sent before the window had a workspace show in its first, answered ${when} it was chosen`, async (t) => {
    const core = new Core();
    const late = heldUp();
    core.held.set("POST /api/tasks", late.until);
    core.startAnswer = { result: "started", id: "", warnings: ["niwa: warning: made up"] };
    await withPage(t, { core, root: null }, async (page) => {
      await page.startNew("a long job", HERON);
      if (early) {
        await late.answer();
      }
      await page.click(one(page.root, "wordmark"));
      await page.click(page.line(HERON));
      await late.answer();
      assert.ok(page.root.textContent.includes("made up"));
      await page.change(WREN);
      assert.ok(!page.root.textContent.includes("made up"));
    });
  });
}

test("a Start pressed just before going to another workspace and back is sent, though gh answers only then", async (t) => {
  const core = new Core();
  core.runAs = [
    { id: "", label: "Plain request", opensPullRequest: false },
    { id: "opens-one", label: "opens-one", opensPullRequest: true },
  ];
  await withPage(t, { core }, async (page) => {
    await page.click(one(page.root, "rail-new"));
    const kind = page.field("new-task-run-as");
    await page.type(kind, "opens-one", "change");
    Reflect.deleteProperty(kind, "value");
    assert.equal(selectedValue(kind), "opens-one");
    const gh = heldUp();
    page.bridge.githubSignIn = async () => {
      await gh.until;
      return "signed-in" as const;
    };
    await page.type(page.field("new-task-text"), "a long job");
    await page.submit("new-task-form");
    await page.change(WREN);
    await page.change(HERON);
    assert.equal(core.posts.length, 0);
    await gh.answer();
    assert.deepEqual(core.posts.map((p) => p.path), ["/api/tasks"]);
    assert.ok(core.posts[0]?.body.includes("a long job"));
  });
});

test("a workspace made for one workspace's form isn't chosen in another's, though the make starts only after the change", async (t) => {
  const core = new Core();
  const late = heldUp();
  core.held.set("POST /api/makes", late.until);
  await withPage(t, { core }, async (page) => {
    await page.all();
    await page.click(one(page.main, "chooser-make"));
    await page.click(one(page.main, "make-open"));
    await page.type(page.field("make-name"), "robin");
    await page.type(page.field("make-folder"), "/work/robin");
    await page.type(page.field("make-repos"), "made-up/robin");
    await page.submit("make-form");
    assert.deepEqual(core.posts.map((p) => p.path), ["/api/makes"]);
    await page.change(WREN);
    core.workspaces = { ...core.workspaces, workspaces: [...core.workspaces.workspaces, workspace("/work/robin")] };
    core.lastMake = { id: "m-1", result: "finished", reason: "", sentence: "", detail: "", name: "robin", folder: "/work/robin", repos: [] };
    await late.answer();
    await page.poll();
    await page.click(one(page.root, "rail-new"));
    assert.equal(selectedValue(page.field("new-task-workspace")), WREN);
    await page.change(HERON);
    await page.click(one(page.root, "rail-new"));
    assert.equal(selectedValue(page.field("new-task-workspace")), "/work/robin");
  });
});

// ROBIN is a workspace that isn't finished, with bunki's record of it. The record
// names another folder, NEST, and is matched by it once robin's line no longer has
// the record's id. So a choice made by the record shows.
const ROBIN = "/work/robin";
const NEST = "/work/nest";
function withRobin(): Core {
  const core = new Core();
  const missing = { ...workspace(ROBIN), not_finished: true, missing: ["web"], make_id: "m-1" };
  core.workspaces = { ...core.workspaces, workspaces: [...core.workspaces.workspaces, missing, workspace(NEST)] };
  core.records = [
    { id: "m-1", name: "nest", folder: NEST, listed: true, repos: [{ name: "web", state: "failed", reason: "", detail: "" }], running: "", retry_repo: "", no_retry: "", no_retry_sentence: "", last: null },
  ];
  return core;
}

test("while a choice in More options is needed New session opens it again, though the person left the form", async (t) => {
  await withPage(t, { core: withRobin() }, async (page) => {
    await chooseRobin(page);
    assert.equal(moreOpen(page), true);
    await page.click(one(page.root, "wordmark"));
    await page.click(one(page.root, "rail-new"));
    assert.equal(moreOpen(page), true);
  });
});

// chooseRobin picks it in heron's form.
async function chooseRobin(page: Page): Promise<void> {
  await page.click(one(page.root, "rail-new"));
  const select = page.field("new-task-workspace");
  await page.type(select, ROBIN, "change");
  Reflect.deleteProperty(select, "value");
}

const button = (page: Page, word: string) => elements(page.main).find((e) => e.localName === "button" && e.textContent === word);

for (const { what, holds, act: press } of [
  { what: GO_ON, holds: "GET /api/workspaces", act: (page: Page) => page.click(button(page, GO_ON)) },
  {
    what: DISMISS,
    holds: "DELETE /api/makes/m-1",
    act: async (page: Page) => {
      await page.click(button(page, DISMISS));
      await page.click(button(page, FORGET));
    },
  },
]) {
  test(`"${what}" answered after the workspace changed chooses the record's workspace in the form it was pressed in, and in no other`, async (t) => {
    const core = withRobin();
    await withPage(t, { core }, async (page) => {
      await chooseRobin(page);
      await page.click(one(page.main, "make-retry"));
      assert.equal(byClass(page.main, "record-view").length, 1);
      core.workspaces = { ...core.workspaces, workspaces: core.workspaces.workspaces.map((w) => (w.root === ROBIN ? workspace(ROBIN) : w)) };
      const late = heldUp();
      core.held.set(holds, late.until);
      await press(page);
      assert.equal(byClass(page.main, "record-view").length, 1, "it isn't answered yet");
      await page.change(WREN);
      await late.answer();
      await page.click(one(page.root, "rail-new"));
      assert.equal(selectedValue(page.field("new-task-workspace")), WREN);
      await page.change(HERON);
      await page.click(one(page.root, "rail-new"));
      assert.equal(selectedValue(page.field("new-task-workspace")), NEST);
    });
  });
}

test("a Retry answered after the workspace changed, its record gone, takes nothing from the next form", async (t) => {
  const core = withRobin();
  core.startAnswer = { result: "refused", reason: "busy", sentence: "niwa turned this start down.", detail: "" };
  await withPage(t, { core }, async (page) => {
    await page.change(WREN);
    await page.startNew("for wren");
    await page.change(HERON);
    await chooseRobin(page);
    core.records = [];
    const late = heldUp();
    core.held.set("GET /api/makes", late.until);
    await page.click(one(page.main, "make-retry"));
    await page.change(WREN);
    await late.answer();
    await page.click(one(page.root, "rail-new"));
    assert.deepEqual([page.text("new-task-text"), selectedValue(page.field("new-task-workspace"))], ["for wren", WREN]);
    assert.ok(page.root.textContent.includes("niwa turned this start down."), "what the start said stays");
  });
});

test("a removal that ends after the workspace changed leaves the session opened since where it is", async (t) => {
  const core = new Core();
  const late = heldUp();
  core.held.set("POST /api/tasks/h-one/remove", late.until);
  await withPage(t, { core }, async (page) => {
    await page.session("h-one");
    await chooseIn(page.root, ASK_REMOVE, (el) => page.click(el));
    const asks = elements(page.root).find((e) => e.getAttribute("role") === "alertdialog");
    assert.ok(asks);
    await page.click(elements(asks).find((e) => e.localName === "button" && e.textContent === REMOVE_SESSION));
    assert.equal(core.posts.length, 1);
    await page.change(WREN);
    await page.session("w-one");
    await late.answer();
    assert.deepEqual([page.open, page.title, page.rows], ["w-one", "wren", ["w-one"]]);
    await page.change(HERON);
    assert.deepEqual(page.rows, []);
  });
});

test("a notification of the workspace the window left opens that workspace's window, and shows its session under no other name", async (t) => {
  await withPage(t, {}, async (page) => {
    await page.change(WREN);
    await act(async () => page.select("h-one"));
    await settle();
    assert.deepEqual(page.ws.opened, [HERON]);
    assert.equal(page.open, undefined);
    await act(async () => page.select("w-one"));
    await settle();
    assert.equal(page.open, "w-one", "one of its own still opens here");
    assert.deepEqual(page.ws.opened, [HERON]);
  });
});

test("a conversation that answers after the change isn't shown", async (t) => {
  const core = new Core();
  await withPage(t, { core }, async (page) => {
    const late = heldUp();
    core.held.set("GET /api/tasks/h-one/conversation", late.until);
    await page.session("h-one");
    await page.change(WREN);
    await late.answer();
    assert.equal(page.open, undefined);
    assert.ok(!page.root.textContent.includes("said in h-one"));
  });
});

test("neither a list asked for before the change nor a lost connection shows one workspace's sessions under another's name", async (t) => {
  const core = new Core();
  await withPage(t, { core }, async (page) => {
    const late = heldUp();
    core.held.set("GET /api/tasks", late.until);
    await page.poll();
    await page.change(WREN);
    assert.deepEqual([page.title, page.rows], ["wren", ["w-one"]]);
    await late.answer();
    assert.deepEqual([page.title, page.rows], ["wren", ["w-one"]]);
    assert.ok(!page.main.textContent.includes("h-one"));
    core.gone = true;
    await page.poll();
    await page.change(HERON);
    assert.deepEqual([page.title, page.rows], ["heron", ["h-one"]]);
    assert.ok(!page.main.textContent.includes("w-one"));
  });
});

test("the text a session is looked for by ends with the change", async (t) => {
  await withPage(t, {}, async (page) => {
    const field = () => elements(page.root).find((e) => e.getAttribute("aria-label") === FIND);
    await page.type(field() as FakeElement, "h-o");
    assert.deepEqual(page.rows, ["h-one"]);
    await page.change(WREN);
    assert.deepEqual(page.rows, ["w-one"], "the search hides what the next workspace holds");
  });
});

test("the list's fold is each workspace's own", async (t) => {
  await withPage(t, {}, async (page) => {
    const bar = () => byClass(page.root, "icon-bar").length;
    await page.click(one(page.root, "rail-fold"));
    assert.equal(bar(), 1);
    await page.change(WREN);
    assert.equal(bar(), 0, "wren's list wasn't folded");
    assert.deepEqual(Object.keys((JSON.parse(page.storage.get(FRAME_KEY) ?? "{}") as { roots: object }).roots), [HERON]);
    await page.change(HERON);
    assert.equal(bar(), 1);
  });
});

// ---- The keyboard, and a line that moves

test("by keyboard the change leaves the focus in the main area, and a way that stays keeps it", async (t) => {
  await withPage(t, {}, async (page) => {
    const way = one(page.root, "topbar-workspace");
    way.focus();
    // A key's press on a button is a click with a detail of 0.
    await page.send(way, new FakeEvent("click", { detail: 0 }));
    await page.send(page.entry(ALL_WORKSPACES), new FakeEvent("click", { detail: 0 }));
    assert.ok(dom.document.activeElement === way, "the button is still there");
    for (const line of page.lines) {
      assert.deepEqual([line.localName, line.getAttribute("tabindex"), line.hasAttribute("disabled")], ["button", null, false]);
    }
    const line = page.line(WREN);
    line.focus();
    await page.send(line, new FakeEvent("click", { detail: 0 }));
    assert.equal(page.title, "wren");
    assert.ok(dom.document.activeElement === page.main, "the next Tab lands on the new workspace's Overview");
  });
});

test("a line that has just moved takes no press for a moment, by click, Enter or Space, and one a list first shows does", async (t) => {
  const strikes = [["pointerdown", "pointerup", "click"], ["keydown", "click", "keyup"], ["keydown", "keyup", "click"]];
  for (const [i, strike] of strikes.entries()) {
    let now = 10_000;
    const core = new Core();
    const proto = FakeElement.prototype as unknown as { getBoundingClientRect?: (this: FakeElement) => unknown };
    t.mock.method(performance, "now", () => now);
    try {
      await withPage(t, { core }, async (page) => {
        // The lines lie 50 apart; nothing else has a place.
        proto.getBoundingClientRect = function () {
          const at = page.lines.findIndex((e) => (e as unknown) === this);
          return at < 0 ? { top: 0, bottom: 0, left: 0, right: 0 } : { top: 100 + at * 50, bottom: 150 + at * 50, left: 400, right: 800 };
        };
        const press = async (el: FakeElement) => {
          const at = (page.lines as unknown[]).indexOf(el);
          await act(async () => {
            for (const type of strike) {
              el.dispatchEvent(new FakeEvent(type, { timeStamp: now, clientX: 500, clientY: 125 + at * 50, key: i === 1 ? "Enter" : " " }));
            }
          });
          await settle();
        };
        await page.all();
        now += 5000;
        // One made elsewhere comes first, and moves every line down by one.
        core.workspaces = { ...core.workspaces, workspaces: [workspace("/work/new"), ...core.workspaces.workspaces] };
        await page.all();
        assert.equal(page.lines.length, 4);
        now += SETTLE_MS - 100;
        await press(page.line("/work/new"));
        await press(page.line(HERON));
        await press(page.line(WREN));
        assert.deepEqual([page.ws.chosen, page.title, page.lines.length], [[], "heron", 4], "a press meant for another line counted");
        now += 200;
        await press(page.line(WREN));
        assert.deepEqual(page.ws.chosen, [WREN]);
        // A list that wasn't there before takes one at once.
        await page.all();
        await press(page.line(HERON));
        assert.deepEqual(page.ws.chosen, [WREN, HERON]);
      });
    } finally {
      delete proto.getBoundingClientRect;
      t.mock.restoreAll();
    }
  }
});
