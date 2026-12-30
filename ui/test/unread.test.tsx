// A workspace niwa can't read right now: niwa leaves it out of its list of
// workspaces, as it does one that's gone, and lists none of its sessions. The
// window on it says what's wrong and never that nothing waits, that niwa no
// longer lists the workspace, or that it wants another. The page is rendered
// into the fake DOM (see dom.ts) against a fake core whose answers a test can
// hold up.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { App, POLL_MS } from "../src/App";
import { BAND_EMPTY_HERE } from "../src/Band";
import { LIST_MAY_LACK } from "../src/waitingCount";
import { goneSentence, NO_WORKSPACES, READING_WORKSPACES, UNREAD_WORKSPACES } from "../src/Chooser";
import { CANT_START_UNLISTED, CANT_START_UNREAD } from "../src/NewTask";
import { HELD_NO_LONGER_LISTED, HELD_NOT_IN_LIST, NOT_RESPONDING } from "../src/TaskList";
import type { PresenceHost } from "../src/presence";
import type { HeldTask, TaskEntry, TaskList, Workspaces } from "../src/types";
import { hear, NOTHING_HEARD, standing, type Heard } from "../src/unread";
import type { WindowWorkspace } from "../src/windowWorkspace";
import { elements, FakeEvent, installDom, selectedValue, type FakeElement } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
Reflect.set(dom.document, "oninput", null);
const { createRoot } = await import("react-dom/client");

const WS = "/work/ws";
const OTHER = "/work/other";
const THIRD = "/work/third";
const SKILL = "shirabe:work-on";
const SAID = "Tidy the changelog.";

// WORDS are bunki-core's sentences for each state (core/internal/tasks/listing).
const WORDS = {
  "root-unreadable": "niwa can't open this workspace's folder, so its sessions aren't listed. They're still there.",
  "mid-refresh": "niwa's refresh of this workspace stopped partway, so its sessions aren't listed. They're still there.",
  "sessions-unreadable": "this workspace's sessions are unreadable: niwa couldn't read its session records",
} as const;
type Unread = keyof typeof WORDS;
const STATES = Object.keys(WORDS) as Unread[];

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

function task(id: string, root: string, over: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: "2026-12-01T10:00:00Z", agent: "claude", workspace_root: root, mark: "working", ...over };
}

type Read = "/api/tasks" | "/api/workspaces";

// Core has a session in each of two workspaces, a in WS and b in OTHER. state
// says how niwa finds a workspace: read when it isn't there. Each answer is
// what held when it was asked for, and hold keeps the next one of its kind back.
class Core {
  tasks: TaskEntry[] = [task("a", WS), task("b", OTHER)];
  state = new Map<string, Unread | "gone">();
  roots = [WS, OTHER];
  // homes are the workspaces of the sessions listed so far, by session: the
  // core answers for one that's gone by its own workspace.
  private homes = new Map<string, string>();
  // failLists fails every read of the session list.
  failLists = false;
  // plain are the workspaces whose sessions don't load the skills.
  plain = new Set<string>();
  // starts are the workspace and kind of each start sent. All are refused.
  starts: unknown[][] = [];
  heldElsewhere: HeldTask[] | undefined = undefined;
  // broken are the sessions whose conversation can't be read.
  broken = new Set<string>();
  // failWorkspaces fails that many of the next reads of the workspaces.
  failWorkspaces = 0;
  // brokenListings has niwa fail that many of the next listings of its
  // workspaces, which the core still answers.
  brokenListings = 0;
  reads: Record<Read, number> = { "/api/tasks": 0, "/api/workspaces": 0 };
  private gates = new Map<Read, Promise<void>[]>();

  hold(read: Read): () => Promise<void> {
    let release = () => {};
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    this.gates.set(read, [...(this.gates.get(read) ?? []), gate]);
    return async () => {
      release();
      await settle();
    };
  }

  private async answer(read: Read, body: Response): Promise<Response> {
    this.reads[read]++;
    await this.gates.get(read)?.shift();
    return body;
  }

  private unread(): [string, Unread][] {
    return this.roots.flatMap((root) => {
      const s = this.state.get(root);
      return s === undefined || s === "gone" ? [] : [[root, s] as [string, Unread]];
    });
  }

  private list(): TaskList {
    const problems = this.unread().map(([subject, s]) => ({ subject, error: WORDS[s] }));
    const tasks = this.tasks.filter((t) => !this.state.has(t.workspace_root));
    tasks.forEach((t) => this.homes.set(t.id, t.workspace_root));
    return { schema: "bunki.task-list/v1", mode: "listing", problems, tasks, ...(this.heldElsewhere === undefined ? {} : { held_elsewhere: this.heldElsewhere }) };
  }

  private workspaces(): Workspaces {
    const rows = this.roots
      .filter((root) => !this.state.has(root) || this.state.get(root) === "sessions-unreadable")
      .map((root) => ({ name: root.slice("/work/".length), root, skills: !this.plain.has(root) }));
    return rows.length === 0
      ? { schema: "bunki.workspaces/v1", state: "none", sentence: NO_WORKSPACES, workspaces: [] }
      : { schema: "bunki.workspaces/v1", state: "ready", workspaces: rows };
  }

  readonly fetch: Fetch = async (input, init) => {
    const url = new URL(String(input), "http://bunki");
    if (init?.method === "POST" && url.pathname === "/api/tasks") {
      const sent = JSON.parse(String(init.body)) as Record<string, unknown>;
      this.starts.push([sent["workspace"], sent["run_as"]]);
      return reply(200, { result: "refused", reason: "busy", sentence: "bunki is already starting a session.", detail: "" });
    }
    const read = /^\/api\/tasks\/([ab])\/conversation$/.exec(url.pathname)?.[1];
    if (read !== undefined) {
      // As bunki-core answers for a session its listing lacks: 503 while the
      // session's own workspace can't be read, or while any can't for one it
      // never listed or whose workspace the listing doesn't name.
      if (!this.tasks.some((t) => t.id === read && !this.state.has(t.workspace_root))) {
        const home = this.homes.get(read);
        const named = home !== undefined && this.roots.includes(home) && this.state.get(home) !== "gone";
        const may = this.unread().some(([root]) => !named || root === home);
        return may ? reply(503, { reason: "sessions-unreadable" }) : reply(404, {});
      }
      if (this.broken.has(read)) {
        return reply(503, { reason: "sessions-unreadable" });
      }
      const items = [{ id: "i1", kind: "prompt", time: "2026-12-01T10:00:00Z", text: SAID }];
      return reply(200, { schema: "bunki.conversation/v1", task: { id: read, name: read }, status: "ok", items });
    }
    switch (url.pathname) {
      case "/api/tasks":
        return this.answer("/api/tasks", this.failLists ? reply(500, {}) : reply(200, this.list()));
      case "/api/workspaces":
        if (this.failWorkspaces > 0) {
          this.failWorkspaces--;
          return this.answer("/api/workspaces", reply(500, {}));
        }
        if (this.brokenListings > 0) {
          this.brokenListings--;
          const sentence = "bunki couldn't read niwa's list of workspaces.";
          return this.answer("/api/workspaces", reply(200, { schema: "bunki.workspaces/v1", state: "unreadable", sentence, workspaces: [] }));
        }
        return this.answer("/api/workspaces", reply(200, this.workspaces()));
      case "/api/run-as":
        return reply(200, { schema: "bunki.run-as/v1", options: [{ id: SKILL, label: "Work on" }] });
      case "/api/makes":
        return reply(200, { schema: "bunki.makes/v1", current: null, last: null, records: [] });
      case "/api/lineage":
        return reply(200, { schema: "bunki.lineage/v1", workspace_root: url.searchParams.get("root"), status: "ok", links: [] });
    }
    return reply(404, {});
  };
}

function windowOn(root: string | null): WindowWorkspace {
  return { root, choose() {}, open() {} };
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

// Host is the window as the page's own reads of the workspaces see it: in sight,
// with the focus, its clock moved by poll.
class Host implements PresenceHost {
  private at = 1_000_000;
  private timers: { due: number; fn: () => void }[] = [];

  addEventListener(): void {}
  removeEventListener(): void {}
  hasFocus(): boolean {
    return true;
  }
  hidden(): boolean {
    return false;
  }
  now(): number {
    return this.at;
  }
  setTimeout(fn: () => void, ms: number): unknown {
    const timer = { due: this.at + ms, fn };
    this.timers.push(timer);
    return timer;
  }
  clearTimeout(handle: unknown): void {
    this.timers = this.timers.filter((t) => t !== handle);
  }
  tick(ms: number): void {
    this.at += ms;
    const due = this.timers.filter((t) => t.due <= this.at);
    this.timers = this.timers.filter((t) => !due.includes(t));
    due.forEach((t) => t.fn());
  }
}

let host = new Host();

// withPage opens a window on root, or the page with no window workspace when
// root is undefined.
async function withPage(t: TestContext, core: Core, root: string | null | undefined, body: (page: FakeElement) => Promise<void>): Promise<void> {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const drawn = createRoot(container as unknown as Element);
  host = new Host();
  await act(async () => drawn.render(<App fetchFn={withNeeds(core.fetch)} workspace={root === undefined ? undefined : windowOn(root)} presence={host} />));
  await settle();
  try {
    await body(container);
  } finally {
    await act(async () => drawn.unmount());
    container.remove();
    t.mock.timers.reset();
  }
}

// poll lets the page's next timed read of the list happen, then the one of the
// workspaces if it's due.
async function poll(t: TestContext): Promise<void> {
  await act(async () => t.mock.timers.tick(POLL_MS));
  await settle();
  await act(async () => host.tick(POLL_MS));
  await settle();
}

async function dispatch(el: FakeElement | undefined, event: FakeEvent): Promise<void> {
  assert.ok(el, "the control is there");
  await act(async () => {
    el.dispatchEvent(event);
  });
  await settle();
}

function byClass(root: FakeElement, name: string): FakeElement[] {
  return elements(root).filter((e) => e.hasClass(name));
}

function said(root: FakeElement, name: string): string | undefined {
  return byClass(root, name)[0]?.textContent;
}

function rowNames(root: FakeElement): string[] {
  return byClass(root, "task-list")
    .flatMap((nav) => byClass(nav, "task-name"))
    .map((e) => e.textContent);
}

async function open(root: FakeElement, id: string): Promise<void> {
  await dispatch(
    byClass(root, "task").find((e) => e.localName === "button" && byClass(e, "task-name").some((n) => n.textContent === id)),
    new FakeEvent("click"),
  );
}

function box(root: FakeElement): FakeElement {
  const el = elements(root).find((e) => e.getAttribute("id") === "message-text");
  assert.ok(el, "the message box is there");
  return el;
}

function button(root: FakeElement, text: string): FakeElement | undefined {
  return elements(root).find((e) => e.localName === "button" && e.textContent === text);
}

function workspaceSelect(root: FakeElement): FakeElement {
  const el = elements(root).find((e) => e.getAttribute("id") === "new-task-workspace");
  assert.ok(el, "the form's list of workspaces is there");
  return el;
}

async function choose(select: FakeElement, value: string): Promise<void> {
  Reflect.set(select, "value", value);
  await dispatch(select, new FakeEvent("change"));
  Reflect.deleteProperty(select, "value");
}

async function pick(root: FakeElement, workspace: string): Promise<void> {
  await choose(workspaceSelect(root), workspace);
}

function byId(root: FakeElement, id: string): FakeElement {
  const el = elements(root).find((e) => e.getAttribute("id") === id);
  assert.ok(el, `${id} is there`);
  return el;
}

function runAs(root: FakeElement): FakeElement {
  return byId(root, "new-task-run-as");
}

async function write(root: FakeElement, text: string): Promise<void> {
  Reflect.set(byId(root, "new-task-text"), "value", text);
  await dispatch(byId(root, "new-task-text"), new FakeEvent("input"));
}

// pressStart submits the form as Enter in a field would, which a disabled
// Start doesn't stop in the fake DOM.
async function pressStart(root: FakeElement): Promise<void> {
  await dispatch(byClass(root, "new-task-form")[0], new FakeEvent("submit"));
}

function startDisabled(root: FakeElement): boolean {
  const start = button(root, "Start");
  assert.ok(start);
  return start.hasAttribute("disabled");
}

function notCalledGone(root: FakeElement, when: string): void {
  assert.equal(byClass(root, "chooser").length, 0, `${when}: the window asks for another workspace`);
  assert.ok(!root.textContent.includes(goneSentence(WS)), `${when}: the window says niwa no longer lists its workspace`);
}

for (const state of STATES) {
  for (const first of [true, false]) {
    test(`a window on a workspace in ${state} says so, ${first ? "from the first list" : "after a good list"}, and is right again without a restart`, async (t) => {
      const core = new Core();
      if (first) {
        core.state.set(WS, state);
      }
      await withPage(t, core, WS, async (root) => {
        if (!first) {
          assert.deepEqual(rowNames(root), ["a"]);
          core.state.set(WS, state);
          await poll(t);
        }
        notCalledGone(root, state);
        assert.ok(root.textContent.includes(`${WS}: ${WORDS[state]}`), root.textContent);
        assert.equal(said(root, "rail-count"), "0+");
        assert.ok(said(root, "overview-lead")?.endsWith(`0+ waiting on you. ${LIST_MAY_LACK}`), said(root, "overview-lead"));
        assert.ok(!root.textContent.includes(BAND_EMPTY_HERE), "the window says nothing waits");

        core.state.delete(WS);
        const read = core.reads["/api/workspaces"];
        await poll(t);
        notCalledGone(root, "once niwa reads it again");
        assert.deepEqual(rowNames(root), ["a"]);
        assert.equal(byClass(root, "rail-count").length, 0);
        assert.equal(said(root, "overview-lead"), "1 working, 0 waiting on you.");
        assert.ok(!root.textContent.includes(WORDS[state]), "the line stays though niwa reads the workspace");
        // The workspaces the page has lack the window's only when they were
        // read while niwa left it out; then they're read once more.
        const again = first && state !== "sessions-unreadable" ? 1 : 0;
        await poll(t);
        assert.equal(core.reads["/api/workspaces"] - read, again, "reads of the workspaces");
      });
    });
  }

  test(`a window on another workspace says nothing of one in ${state}`, async (t) => {
    const core = new Core();
    core.state.set(WS, state);
    await withPage(t, core, OTHER, async (root) => {
      assert.deepEqual(rowNames(root), ["b"]);
      assert.ok(!byClass(root, "tasks")[0]?.textContent.includes(WS), root.textContent);
      assert.equal(said(root, "rail-waiting"), "Waiting on you");
      assert.equal(said(root, "overview-lead"), "1 working, 0 waiting on you.");
    });
  });

  test(`an open session keeps its conversation and unsent text while its workspace is in ${state}`, async (t) => {
    const core = new Core();
    await withPage(t, core, WS, async (root) => {
      await open(root, "a");
      Reflect.set(box(root), "value", "and the date");
      await dispatch(box(root), new FakeEvent("input"));
      core.state.set(WS, state);
      for (let i = 0; i < 2; i++) {
        await poll(t);
        const page = root.textContent;
        assert.ok(said(root, "conversation")?.includes(SAID), page);
        assert.equal(Reflect.get(box(root), "value"), "and the date");
        assert.ok(!page.includes("no longer listed"), page);
        assert.ok(!page.includes(NOT_RESPONDING), page);
        notCalledGone(root, state);
      }
      core.state.delete(WS);
      await poll(t);
      assert.deepEqual(rowNames(root), ["a"]);
      assert.ok(said(root, "conversation")?.includes(SAID));
      assert.equal(Reflect.get(box(root), "value"), "and the date");
    });
  });
}

test("a workspace unread elsewhere doesn't hide that a conversation read failed", async (t) => {
  for (const root of [WS, undefined]) {
    const core = new Core();
    core.state.set(OTHER, "mid-refresh");
    await withPage(t, core, root, async (page) => {
      await open(page, "a");
      assert.ok(!page.textContent.includes(NOT_RESPONDING), page.textContent);
      core.broken.add("a");
      await poll(t);
      assert.ok(page.textContent.includes(NOT_RESPONDING), `window on ${root}: ${page.textContent}`);
    });
  }
});

test("a removed session's conversation stays no longer listed while another workspace can't be read", async (t) => {
  const core = new Core();
  await withPage(t, core, WS, async (root) => {
    await open(root, "a");
    core.tasks = core.tasks.filter((s) => s.id !== "a");
    core.state.set(OTHER, "mid-refresh");
    for (let i = 0; i < 2; i++) {
      await poll(t);
      assert.ok(said(root, "conversation")?.includes("no longer listed"), root.textContent);
      assert.ok(!root.textContent.includes(NOT_RESPONDING), root.textContent);
    }
  });
});

test("a workspace picked in the open form stays when a read brings the window's own back", async (t) => {
  const core = new Core();
  core.roots = [WS, OTHER, THIRD];
  core.state.set(WS, "mid-refresh");
  await withPage(t, core, WS, async (root) => {
    await dispatch(button(root, "New session"), new FakeEvent("click"));
    assert.equal(selectedValue(workspaceSelect(root)), OTHER, "the first one listed");
    await pick(root, THIRD);
    core.state.delete(WS);
    for (let i = 0; i < 2; i++) {
      await poll(t);
      assert.equal(selectedValue(workspaceSelect(root)), THIRD);
    }
    assert.equal(workspaceSelect(root).options.length, 3, "the workspaces were read again");
    // Nor does closing the form and opening it again undo the pick.
    await dispatch(byClass(root, "wordmark")[0], new FakeEvent("click"));
    await poll(t);
    await dispatch(button(root, "New session"), new FakeEvent("click"));
    assert.equal(selectedValue(workspaceSelect(root)), THIRD);
  });
});

test("a picked workspace that a new read of the workspaces lacks is still the one the form shows", async (t) => {
  const core = new Core();
  core.roots = [WS, OTHER, THIRD];
  core.state.set(WS, "mid-refresh");
  await withPage(t, core, WS, async (root) => {
    await dispatch(button(root, "New session"), new FakeEvent("click"));
    await pick(root, THIRD);
    core.state.delete(WS);
    core.state.set(THIRD, "root-unreadable");
    const reads = core.reads["/api/workspaces"];
    await poll(t);
    await poll(t);
    assert.ok(core.reads["/api/workspaces"] > reads, "the workspaces were read again");
    const select = workspaceSelect(root);
    assert.equal(selectedValue(select), THIRD);
    assert.deepEqual(
      elements(select).filter((e) => e.localName === "option").map((e) => e.textContent),
      [`third (${THIRD}) - not in niwa's list now`, `ws (${WS})`, `other (${OTHER})`],
    );
    assert.equal(byClass(root, "no-skills").length, 0, "the form says nothing of what an unlisted workspace enables");
    core.state.delete(THIRD);
    await poll(t);
    await poll(t);
    assert.equal(selectedValue(workspaceSelect(root)), THIRD);
  });
});

for (const state of ["root-unreadable", "mid-refresh", "gone"] as const) {
  test(`with the picked workspace in ${state}, Start waits and says why, and the skill is there again with it`, async (t) => {
    const core = new Core();
    core.roots = [WS, OTHER, THIRD];
    core.state.set(WS, "mid-refresh");
    await withPage(t, core, WS, async (root) => {
      await dispatch(button(root, "New session"), new FakeEvent("click"));
      await pick(root, THIRD);
      await choose(runAs(root), SKILL);
      await write(root, "Tidy up.");
      assert.equal(startDisabled(root), false);
      if (state === "gone") {
        // The window's workspace reads again, so the page reads them all again.
        core.state.delete(WS);
      }
      core.state.set(THIRD, state);
      for (let i = 0; i < 2; i++) {
        await poll(t);
        assert.equal(said(root, "cannot-start"), state === "gone" ? CANT_START_UNLISTED : `${WORDS[state]} ${CANT_START_UNREAD}`);
        assert.equal(startDisabled(root), true);
        assert.equal(selectedValue(runAs(root)), SKILL);
      }
      // Opening the form again reads the workspaces again, and changes nothing.
      const reads = core.reads["/api/workspaces"];
      await dispatch(byClass(root, "wordmark")[0], new FakeEvent("click"));
      await dispatch(button(root, "New session"), new FakeEvent("click"));
      assert.equal(core.reads["/api/workspaces"], reads + 1, "reads as the form opens again");
      assert.equal(selectedValue(workspaceSelect(root)), THIRD);
      assert.equal(selectedValue(runAs(root)), SKILL);
      // niwa has it again, and the page hasn't heard so yet.
      core.state.delete(THIRD);
      await pressStart(root);
      assert.deepEqual(core.starts, [], "a start went out");

      if (state === "gone") {
        // No list ever had a problem with it, so opening the form reads again.
        await dispatch(byClass(root, "wordmark")[0], new FakeEvent("click"));
        await dispatch(button(root, "New session"), new FakeEvent("click"));
      } else {
        await poll(t);
        await poll(t);
      }
      assert.equal(said(root, "cannot-start"), undefined);
      assert.equal(startDisabled(root), false);
      assert.equal(selectedValue(workspaceSelect(root)), THIRD);
      await pressStart(root);
      assert.deepEqual(core.starts, [[THIRD, SKILL]]);
    });
  });
}

// withPick opens the form in a window on WS, which can't be read, and picks
// THIRD, the skill and a request there.
async function withPick(t: TestContext, body: (core: Core, page: FakeElement) => Promise<void>): Promise<void> {
  const core = new Core();
  core.roots = [WS, OTHER, THIRD];
  core.state.set(WS, "mid-refresh");
  await withPage(t, core, WS, async (root) => {
    await dispatch(button(root, "New session"), new FakeEvent("click"));
    await pick(root, THIRD);
    await choose(runAs(root), SKILL);
    await write(root, "Tidy up.");
    await body(core, root);
  });
}

// wantPick says the form is as the person left it, and why Start is off, if it is.
function wantPick(root: FakeElement, when: string, why: string | undefined): void {
  assert.equal(said(root, "cannot-start"), why, when);
  assert.equal(startDisabled(root), why !== undefined, when);
  assert.equal(button(root, "Start")?.getAttribute("aria-describedby") ?? undefined, why === undefined ? undefined : "cannot-start", when);
  assert.equal(selectedValue(workspaceSelect(root)), THIRD, when);
  assert.equal(selectedValue(runAs(root)), SKILL, when);
  assert.equal(Reflect.get(byId(root, "new-task-text"), "value"), "Tidy up.", when);
}

test("a read of the workspaces that fails is made again at the next list", async (t) => {
  await withPick(t, async (core, root) => {
    core.state.set(THIRD, "root-unreadable");
    core.failWorkspaces = 1;
    await poll(t);
    wantPick(root, "after the read that failed", undefined);
    await poll(t);
    wantPick(root, "after the next", `${WORDS["root-unreadable"]} ${CANT_START_UNREAD}`);
  });
});

test("the open form stays when niwa can't list its workspaces, and the next list has them read again", async (t) => {
  await withPick(t, async (core, root) => {
    const why = `${WORDS["root-unreadable"]} ${CANT_START_UNREAD}`;
    core.state.set(THIRD, "root-unreadable");
    core.brokenListings = 1;
    await poll(t);
    wantPick(root, "after the listing that failed", undefined);
    await poll(t);
    wantPick(root, "after a good one", why);
    core.state.delete(THIRD);
    await poll(t);
    wantPick(root, "with it listed again", undefined);
  });
});

test("Start comes back in the open form after a dropout no session list saw", async (t) => {
  await withPick(t, async (core, root) => {
    // The window's workspace reads again, so the page reads the workspaces, and
    // that read alone finds the picked one missing.
    core.state.delete(WS);
    core.state.set(THIRD, "gone");
    await poll(t);
    wantPick(root, "with it missing", CANT_START_UNLISTED);
    core.state.delete(THIRD);
    await poll(t);
    wantPick(root, "with it listed again", undefined);
  });
});

test("an older answer that lands last doesn't turn Start off again, and no second read goes out beside one", async (t) => {
  await withPick(t, async (core, root) => {
    core.state.set(THIRD, "mid-refresh");
    const release = core.hold("/api/workspaces");
    const reads = core.reads["/api/workspaces"];
    await poll(t);
    await poll(t);
    assert.equal(core.reads["/api/workspaces"], reads + 1, "reads with one out");
    core.state.clear();
    await poll(t);
    assert.equal(workspaceSelect(root).options.length, 3, "the window's workspace had its own read");
    wantPick(root, "after the newer answer", undefined);
    await release();
    wantPick(root, "after the older one", undefined);
    assert.equal(workspaceSelect(root).options.length, 3);
  });
});

test("with the window's own workspace picked and unread, each turn of the timer reads the workspaces once", async (t) => {
  const core = new Core();
  await withPage(t, core, WS, async (root) => {
    await dispatch(button(root, "New session"), new FakeEvent("click"));
    core.state.set(WS, "mid-refresh");
    for (let i = 0; i < 3; i++) {
      const reads = core.reads["/api/workspaces"];
      await poll(t);
      assert.equal(core.reads["/api/workspaces"], reads + 1);
      assert.equal(startDisabled(root), true);
    }
  });
});

test("a session list that takes long doesn't have the workspaces read more often than every few seconds", async (t) => {
  const core = new Core();
  await withPage(t, core, WS, async (root) => {
    await dispatch(button(root, "New session"), new FakeEvent("click"));
    for (let i = 0; i < 2; i++) {
      // Each round starts with the workspace listed: only a document that newly
      // lacks it has a list asked for.
      core.state.delete(WS);
      await poll(t);
      await poll(t);
      core.state.set(WS, "mid-refresh");
      const reads = core.reads["/api/workspaces"];
      const lists = core.reads["/api/tasks"];
      const first = core.hold("/api/tasks");
      const second = core.hold("/api/tasks");
      await poll(t);
      await first();
      assert.equal(core.reads["/api/workspaces"], reads + 1, "after the turn's list");
      assert.equal(core.reads["/api/tasks"], lists + 2, "the document had a list asked for");
      await poll(t);
      await second();
      assert.equal(core.reads["/api/workspaces"], reads + 2, "after the list asked for over the document");
      assert.equal(core.reads["/api/tasks"], lists + 2, "and no list follows it");
    }
  });
});

test("an open form whose workspace is in order reads the workspaces again after 5 seconds, and none once it's closed", async (t) => {
  await withPick(t, async (core, root) => {
    // With the window's own in order too, only the open form has them read.
    core.state.delete(WS);
    await poll(t);
    wantPick(root, "with every workspace in order", undefined);
    const reads = core.reads["/api/workspaces"];
    await act(async () => host.tick(4900));
    await settle();
    assert.equal(core.reads["/api/workspaces"], reads, "before the 5 seconds are over");
    await act(async () => host.tick(100));
    await settle();
    assert.equal(core.reads["/api/workspaces"], reads + 1, "at the 5 seconds");
    await poll(t);
    assert.equal(core.reads["/api/workspaces"], reads + 2, "and again");
    wantPick(root, "after both", undefined);
    await dispatch(byClass(root, "wordmark")[0], new FakeEvent("click"));
    await poll(t);
    await poll(t);
    assert.equal(core.reads["/api/workspaces"], reads + 2, "with the form closed");
  });
});

test("the workspaces aren't read again while the form is closed, though the picked one can't be read", async (t) => {
  await withPick(t, async (core, root) => {
    // With the window's own in order, only the form has them read.
    core.state.delete(WS);
    await poll(t);
    await dispatch(byClass(root, "wordmark")[0], new FakeEvent("click"));
    const reads = core.reads["/api/workspaces"];
    core.state.set(THIRD, "root-unreadable");
    await poll(t);
    await poll(t);
    assert.equal(core.reads["/api/workspaces"], reads, "with the form closed");
    await dispatch(button(root, "New session"), new FakeEvent("click"));
    assert.equal(core.reads["/api/workspaces"], reads + 1, "as the form opens");
    await settle();
    wantPick(root, "as the form opens", `${WORDS["root-unreadable"]} ${CANT_START_UNREAD}`);
  });
});

test("a session can start in a workspace whose session records niwa can't read", async (t) => {
  const core = new Core();
  await withPage(t, core, WS, async (root) => {
    await dispatch(button(root, "New session"), new FakeEvent("click"));
    await choose(runAs(root), SKILL);
    await write(root, "Tidy up.");
    core.state.set(WS, "sessions-unreadable");
    const reads = core.reads["/api/workspaces"];
    for (let i = 1; i <= 3; i++) {
      await poll(t);
      assert.equal(said(root, "cannot-start"), undefined);
      assert.equal(startDisabled(root), false);
      assert.equal(core.reads["/api/workspaces"], reads + i, "each list has the page ask whether niwa still lists it");
    }
    await pressStart(root);
    assert.deepEqual(core.starts, [[WS, SKILL]]);
  });
});

test("a refused start doesn't save the plain request a read put in a skill's place", async (t) => {
  const core = new Core();
  core.roots = [WS, OTHER, THIRD];
  core.state.set(WS, "mid-refresh");
  await withPage(t, core, WS, async (root) => {
    await dispatch(button(root, "New session"), new FakeEvent("click"));
    await pick(root, THIRD);
    await choose(runAs(root), SKILL);
    await write(root, "Tidy up.");
    // Each time a workspace reads again the page reads all of them again.
    core.plain.add(THIRD);
    core.state.delete(WS);
    core.state.set(OTHER, "mid-refresh");
    await poll(t);
    await poll(t);
    assert.equal(selectedValue(runAs(root)), "plain");
    await pressStart(root);
    assert.deepEqual(core.starts, [[THIRD, "plain"]], "what the form shows is what's sent");
    core.plain.delete(THIRD);
    core.state.delete(OTHER);
    await poll(t);
    await poll(t);
    assert.equal(selectedValue(runAs(root)), SKILL);
  });
});

test("the form opening on the window's workspace doesn't undo a skill chosen before", async (t) => {
  const core = new Core();
  core.plain.add(WS);
  core.state.set(WS, "mid-refresh");
  await withPage(t, core, WS, async (root) => {
    await dispatch(button(root, "New session"), new FakeEvent("click"));
    await choose(runAs(root), SKILL);
    core.state.delete(WS);
    await poll(t);
    await poll(t);
    await dispatch(byClass(root, "wordmark")[0], new FakeEvent("click"));
    await dispatch(button(root, "New session"), new FakeEvent("click"));
    assert.equal(selectedValue(workspaceSelect(root)), WS);
    assert.equal(selectedValue(runAs(root)), "plain", "no skill runs there");
    await pick(root, OTHER);
    assert.equal(selectedValue(runAs(root)), SKILL);
  });
});

test("a form nobody picked in keeps its workspace while it's open, and opens on the window's the next time", async (t) => {
  const core = new Core();
  core.state.set(WS, "mid-refresh");
  await withPage(t, core, WS, async (root) => {
    await dispatch(button(root, "New session"), new FakeEvent("click"));
    core.state.delete(WS);
    await poll(t);
    await poll(t);
    assert.equal(selectedValue(workspaceSelect(root)), OTHER);
    await dispatch(byClass(root, "wordmark")[0], new FakeEvent("click"));
    await dispatch(button(root, "New session"), new FakeEvent("click"));
    assert.equal(selectedValue(workspaceSelect(root)), WS);
  });
});

test("a form opened before the workspaces came still starts in the window's", async (t) => {
  const core = new Core();
  const release = core.hold("/api/workspaces");
  await withPage(t, core, OTHER, async (root) => {
    await dispatch(button(root, "New session"), new FakeEvent("click"));
    await release();
    assert.equal(selectedValue(workspaceSelect(root)), OTHER);
  });
});

test("with no workspace listed and a session list that keeps failing, the chooser doesn't say it's reading for good", async (t) => {
  const core = new Core();
  core.state.set(WS, "gone");
  core.state.set(OTHER, "gone");
  core.failLists = true;
  await withPage(t, core, null, async (root) => {
    for (let i = 0; i < 2; i++) {
      assert.ok(said(root, "chooser")?.includes(UNREAD_WORKSPACES), said(root, "chooser"));
      await poll(t);
    }
    core.failLists = false;
    await poll(t);
    assert.ok(said(root, "chooser")?.includes(NO_WORKSPACES), said(root, "chooser"));
  });
});

test("focus goes to the main area when the chooser takes the view's place, and when a pick ends it", async (t) => {
  const core = new Core();
  core.state.set(WS, "mid-refresh");
  await withPage(t, core, WS, async (root) => {
    let focused = 0;
    Reflect.set(byClass(root, "main")[0] ?? {}, "focus", () => focused++);
    core.state.set(WS, "gone");
    await poll(t);
    await poll(t);
    assert.equal(byClass(root, "chooser").length, 1, root.textContent);
    assert.equal(focused, 1, "after the chooser came");
    await dispatch(byClass(root, "chooser-choice")[0], new FakeEvent("click"));
    assert.equal(byClass(root, "chooser").length, 0);
    assert.equal(focused, 2, "after the pick");
  });
});

test("a workspace's line stays the same element when a line above it goes", async (t) => {
  const core = new Core();
  core.state.set(WS, "mid-refresh");
  core.state.set(OTHER, "mid-refresh");
  await withPage(t, core, undefined, async (root) => {
    // The list has the line, and so has Overview.
    const lines = () => ["tasks", "overview"].map((place) => byClass(byClass(root, place)[0] as FakeElement, "problem"));
    const line = () => lines().map((all) => all.find((e) => e.textContent.includes(OTHER)));
    const before = line();
    assert.ok(before.every((e) => e !== undefined));
    core.state.delete(WS);
    await poll(t);
    assert.deepEqual(lines().map((all) => all.length), [1, 1]);
    assert.ok(line().every((e, i) => e === before[i]), "a line was drawn anew");
  });
});

test("the line for a workspace that dropped out is said to a screen reader", async (t) => {
  const core = new Core();
  await withPage(t, core, WS, async (root) => {
    core.state.set(WS, "mid-refresh");
    await poll(t);
    const line = byClass(root, "problem").find((e) => e.textContent.includes(WS));
    assert.equal(line?.getAttribute("role"), "status");
  });
});

for (const late of ["/api/tasks", "/api/workspaces"] as const) {
  test(`nothing wrong shows while ${late} answers last for a workspace niwa can't read`, async (t) => {
    const core = new Core();
    core.state.set(WS, "root-unreadable");
    const release = core.hold(late);
    await withPage(t, core, WS, async (root) => {
      notCalledGone(root, "before both answered");
      await release();
      notCalledGone(root, "once both answered");
      assert.ok(root.textContent.includes(WORDS["root-unreadable"]), root.textContent);
    });
  });
}

test("a workspace that's gone is called gone once a list asked for after the workspaces says nothing of it, without waiting for the timer", async (t) => {
  const core = new Core();
  core.state.set(WS, "gone");
  const releaseFirst = core.hold("/api/tasks");
  const releaseSecond = core.hold("/api/tasks");
  await withPage(t, core, WS, async (root) => {
    notCalledGone(root, "with only the workspaces read");
    await releaseFirst();
    notCalledGone(root, "after a list asked for before them");
    await releaseSecond();
    assert.ok(said(root, "chooser")?.includes(goneSentence(WS)), root.textContent);
  });
});

test("with no workspace niwa can read, the chooser and the form say that, not that there are none", async (t) => {
  const core = new Core();
  core.state.set(WS, "root-unreadable");
  core.state.set(OTHER, "gone");
  const release = core.hold("/api/tasks");
  await withPage(t, core, null, async (root) => {
    for (const place of ["chooser", "form-view"]) {
      assert.ok(said(root, place)?.includes(READING_WORKSPACES), `${place}, before a list answered: ${said(root, place)}`);
    }
    await release();
    for (const place of ["chooser", "form-view"]) {
      assert.ok(said(root, place)?.includes(UNREAD_WORKSPACES), `${place}: ${said(root, place)}`);
      assert.ok(!said(root, place)?.includes(NO_WORKSPACES), `${place}: ${said(root, place)}`);
    }

    // niwa reads it again. The first read of the workspaces fails, so the
    // next list has the page ask once more.
    core.state.delete(WS);
    core.failWorkspaces = 1;
    await poll(t);
    assert.ok(!said(root, "chooser")?.includes(NO_WORKSPACES), root.textContent);
    await poll(t);
    assert.deepEqual(
      byClass(root, "chooser-root").map((e) => e.textContent),
      [WS],
    );
  });
});

test("a held message's heading says its session is no longer listed only when the whole list was read", async (t) => {
  const core = new Core();
  core.heldElsewhere = [{ id: "c", name: "c", held: { id: "m1", state: "waiting", text: "Later.", declined: [], created: "2026-12-01T10:00:00Z" } }];
  core.state.set(WS, "mid-refresh");
  await withPage(t, core, OTHER, async (root) => {
    assert.ok(root.textContent.includes(HELD_NOT_IN_LIST), root.textContent);
    assert.ok(!root.textContent.includes(HELD_NO_LONGER_LISTED), root.textContent);
    core.state.delete(WS);
    await poll(t);
    assert.ok(root.textContent.includes(HELD_NO_LONGER_LISTED), root.textContent);
    assert.ok(!root.textContent.includes(HELD_NOT_IN_LIST), root.textContent);
  });
});

const READY: Workspaces = { schema: "bunki.workspaces/v1", state: "ready", workspaces: [{ name: "other", root: OTHER, skills: true }] };

function listWith(...subjects: string[]): TaskList {
  return { schema: "bunki.task-list/v1", mode: "listing", problems: subjects.map((subject) => ({ subject, error: "can't be read" })), tasks: [] };
}

function heard(...answers: Parameters<typeof hear>[1][]): Heard {
  return answers.reduce(hear, NOTHING_HEARD);
}

test("only a list niwa gave, asked for after the workspaces came, says a workspace is gone", () => {
  const workspaces = { workspaces: READY, at: 2 };
  for (const { what, list, gone } of [
    { what: "asked for since", list: { list: listWith(), at: 3 }, gone: true },
    { what: "asked for before", list: { list: listWith(), at: 1 }, gone: false },
    { what: "that may be from before it was asked for", list: { list: listWith(), at: 0 }, gone: false },
    { what: "niwa didn't give", list: { list: listWith("niwa"), at: 3 }, gone: false },
    { what: "with the workspace unread", list: { list: listWith(WS), at: 3 }, gone: false },
    { what: "with another workspace unread", list: { list: listWith("/work/third"), at: 3 }, gone: true },
  ]) {
    const s = standing(heard(workspaces, list), WS);
    assert.equal(s.gone, gone, `a list ${what}`);
  }
});

test("workspaces read again ask for a new session list only when one of them has gone", () => {
  const settled = heard({ workspaces: READY, at: 1 }, { list: listWith(), at: 2 });
  assert.equal(standing(settled, WS).gone, true);
  // An answer of its own, equal to the last: nothing to draw.
  assert.ok(hear(settled, { workspaces: structuredClone(READY), at: 3 }) === settled, "an equal answer changes something");
  const third = { name: "third", root: "/work/third", skills: true };
  const more = hear(settled, { workspaces: { ...READY, workspaces: [...READY.workspaces, third] }, at: 4 });
  assert.equal(more.workspaces?.workspaces.length, 2, "the new one is known");
  assert.deepEqual(standing(more, WS), { gone: true, none: undefined, askList: false, askWorkspaces: false });
  const fewer = hear(more, { workspaces: READY, at: 5 });
  assert.equal(standing(fewer, third.root).gone, false, "until a list says so");
  assert.equal(standing(fewer, third.root).askList, true);
});

test("the workspaces are asked for again once a list niwa gave no longer has the problem", () => {
  const unread = heard({ workspaces: READY, at: 1 }, { list: listWith(WS), at: 2 });
  assert.equal(standing(unread, WS).askWorkspaces, false, "while it's unread");
  const failed = hear(unread, { list: listWith("niwa"), at: 3 });
  assert.equal(standing(failed, WS).askWorkspaces, false, "a list niwa didn't give ends nothing");
  const read = hear(failed, { list: listWith(), at: 4 });
  assert.equal(standing(read, WS).askWorkspaces, true);
  assert.equal(standing(read, WS).gone, false, "until they're read again");
  // They still lack it: the next list settles that it's gone.
  const again = hear(read, { workspaces: READY, at: 5 });
  assert.deepEqual(standing(again, WS), { gone: false, none: undefined, askList: true, askWorkspaces: false });
  assert.equal(standing(hear(again, { list: listWith(), at: 6 }), WS).gone, true);
});
