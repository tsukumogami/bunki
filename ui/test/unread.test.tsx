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
import { BAND_EMPTY_HERE, LIST_SHORT } from "../src/Band";
import { goneSentence, NO_WORKSPACES, READING_WORKSPACES, UNREAD_WORKSPACES } from "../src/Chooser";
import { HELD_NO_LONGER_LISTED, HELD_NOT_IN_LIST, NOT_RESPONDING } from "../src/TaskList";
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
  heldElsewhere: HeldTask[] | undefined = undefined;
  // broken are the sessions whose conversation can't be read.
  broken = new Set<string>();
  // failWorkspaces fails that many of the next reads of the workspaces.
  failWorkspaces = 0;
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
      .map((root) => ({ name: root.slice("/work/".length), root, skills: true }));
    return rows.length === 0
      ? { schema: "bunki.workspaces/v1", state: "none", sentence: NO_WORKSPACES, workspaces: [] }
      : { schema: "bunki.workspaces/v1", state: "ready", workspaces: rows };
  }

  readonly fetch: Fetch = async (input) => {
    const url = new URL(String(input), "http://bunki");
    const read = /^\/api\/tasks\/([ab])\/conversation$/.exec(url.pathname)?.[1];
    if (read !== undefined) {
      // As bunki-core answers for a session its listing lacks: 503 while the
      // session's own workspace can't be read, or, for one it never listed,
      // while any can't.
      if (!this.tasks.some((t) => t.id === read && !this.state.has(t.workspace_root))) {
        const home = this.homes.get(read);
        const may = this.unread().some(([root]) => home === undefined || root === home);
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
        return this.answer("/api/workspaces", reply(200, this.workspaces()));
      case "/api/run-as":
        return reply(200, { schema: "bunki.run-as/v1", options: [] });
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

// withPage opens a window on root, or the page with no window workspace when
// root is undefined.
async function withPage(t: TestContext, core: Core, root: string | null | undefined, body: (page: FakeElement) => Promise<void>): Promise<void> {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const drawn = createRoot(container as unknown as Element);
  await act(async () => drawn.render(<App fetchFn={withNeeds(core.fetch)} workspace={root === undefined ? undefined : windowOn(root)} />));
  await settle();
  try {
    await body(container);
  } finally {
    await act(async () => drawn.unmount());
    container.remove();
    t.mock.timers.reset();
  }
}

// poll lets the page's next timed read of the list happen.
async function poll(t: TestContext): Promise<void> {
  await act(async () => t.mock.timers.tick(POLL_MS));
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

async function pick(root: FakeElement, workspace: string): Promise<void> {
  const select = workspaceSelect(root);
  Reflect.set(select, "value", workspace);
  await dispatch(select, new FakeEvent("change"));
  Reflect.deleteProperty(select, "value");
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
        assert.equal(said(root, "band-empty"), LIST_SHORT.why);
        assert.equal(said(root, "home-empty"), LIST_SHORT.why);
        assert.ok(!root.textContent.includes(BAND_EMPTY_HERE), "the window says nothing waits");

        core.state.delete(WS);
        const read = core.reads["/api/workspaces"];
        await poll(t);
        notCalledGone(root, "once niwa reads it again");
        assert.deepEqual(rowNames(root), ["a"]);
        assert.equal(said(root, "band-empty"), BAND_EMPTY_HERE);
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
      assert.equal(said(root, "band-heading"), "Waiting on you");
      assert.equal(said(root, "band-empty"), BAND_EMPTY_HERE);
      assert.equal(said(root, "home-counts"), "1 working · 0 waiting on you");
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
