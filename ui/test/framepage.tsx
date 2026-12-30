// The whole page in a window of a width a test chooses, for fold.test.tsx,
// overlist.test.tsx and pane.test.tsx. The fake DOM lays nothing out, so a test reads which
// parts are drawn and the widths the page sets.
import { strict as assert } from "node:assert";
import { act } from "react";
import type { Fetch } from "../src/api";
import { App, POLL_MS } from "../src/App";
import type { FrameStorage } from "../src/Frame";
import type { Bridge } from "../src/notify";
import type { PresenceHost } from "../src/presence";
import type { Mark, StepRun, TaskEntry } from "../src/types";
import type { WindowWorkspace } from "../src/windowWorkspace";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
Reflect.set(dom.document, "oninput", null);
// The fake DOM ignores focus(); these tests follow it.
FakeElement.prototype.focus = function (this: FakeElement) {
  dom.document.activeElement = this;
};
// polls are the pages' own 5-second timers, for Page.poll. A test that mocks
// setInterval has its own way to them.
const polls = new Map<unknown, () => void>();
const [setReal, clearReal] = [globalThis.setInterval, globalThis.clearInterval];
Reflect.set(globalThis, "setInterval", (fn: () => void, ms?: number) => {
  const id = setReal(fn, ms);
  if (ms === POLL_MS) {
    polls.set(id, fn);
  }
  return id;
});
Reflect.set(globalThis, "clearInterval", (id: ReturnType<typeof setInterval>) => {
  polls.delete(id);
  clearReal(id);
});
const { createRoot } = await import("react-dom/client");

export const WS = "/work/ws";

export function task(id: string, mark: Mark, over: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: "2026-12-01T10:00:00Z", agent: "claude", workspace_root: WS, mark, ...over };
}

export class Core {
  tasks = [task("one", "your_turn"), task("two", "working")];
  problems: { subject: string; error: string }[] = [];
  setup: { id: string; state: string; sentence: string; fix: string[] }[] = [];
  items: { id: string; kind: string; text: string; time: string }[] = [];
  workspaces = [{ name: "ws", root: WS, skills: true }];
  // steps are the workflows running in a session, none for one it doesn't hold.
  steps = new Map<string, StepRun[]>();
  // present are the states the page said the person was in, and in which session.
  present: string[] = [];
  // gone says bunki-core doesn't answer.
  gone = false;
  readonly fetch: Fetch = withNeeds(
    async (input, init) => {
      if (this.gone) {
        throw new TypeError("fetch failed");
      }
      const reply = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status });
      if (input === "/api/tasks") {
        return reply({ schema: "bunki.task-list/v1", mode: "listing", problems: this.problems, tasks: this.tasks });
      }
      if (input === "/api/workspaces") {
        return reply({ schema: "bunki.workspaces/v1", state: "ready", workspaces: this.workspaces, setup: this.setup });
      }
      if (input === "/api/presence") {
        const word = JSON.parse(String(init?.body)) as { task: string; state: string };
        this.present.push(`${word.task} ${word.state}`);
        return reply({ schema: "bunki.presence/v1", lease: "none" });
      }
      const ran = /^\/api\/tasks\/([^/]+)\/steps$/.exec(input)?.[1];
      if (ran !== undefined) {
        const runs = this.steps.get(ran);
        return reply({ schema: "bunki.steps/v1", task_id: ran, ...(runs === undefined ? { status: "none" } : { status: "running", runs }) });
      }
      if (input === "/api/run-as") {
        return reply({ schema: "bunki.run-as/v1", options: [] });
      }
      if (input === "/api/makes") {
        return reply({ schema: "bunki.makes/v1", current: null, last: null, records: [] });
      }
      if (input.startsWith("/api/lineage?")) {
        return reply({ schema: "bunki.lineage/v1", workspace_root: WS, status: "ok", links: [] });
      }
      const m = /^\/api\/tasks\/([^/]+)\/conversation(?:\?.*)?$/.exec(input);
      if (m !== null) {
        return reply({ schema: "bunki.conversation/v1", task: { id: m[1], name: m[1] }, status: "ok", items: this.items });
      }
      return reply({}, 404);
    },
    () => ({}),
  );
}

// memory is a localStorage that outlives a page, as the app's does.
export function memory(): FrameStorage & { kept: Map<string, string>; writes: number } {
  const kept = new Map<string, string>();
  const storage = {
    kept,
    writes: 0,
    getItem: (key: string) => kept.get(key) ?? null,
    setItem(key: string, value: string) {
      storage.writes++;
      kept.set(key, value);
    },
  };
  return storage;
}

export async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 30; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

export function byClass(root: FakeElement, name: string): FakeElement[] {
  return elements(root).filter((e) => e.hasClass(name));
}

export function one(root: FakeElement, name: string): FakeElement {
  const found = byClass(root, name);
  assert.equal(found.length, 1, `one .${name}`);
  return found[0] as FakeElement;
}

// same says that two elements are one. A failed assert.equal on elements would
// print both, and with them the whole document, which takes gigabytes.
export function same(a: FakeElement | undefined, b: FakeElement | undefined, what: string): void {
  assert.ok(a === b, what);
}

export function shown(e: FakeElement): boolean {
  for (let n: unknown = e; n instanceof FakeElement; n = n.parentNode) {
    if (n.hasAttribute("hidden")) {
      return false;
    }
  }
  return true;
}

export class Page {
  constructor(
    readonly root: FakeElement,
    private readonly listeners: Set<() => void>,
  ) {}

  get side(): FakeElement {
    return one(this.root, "tasks");
  }

  get fold(): FakeElement {
    return one(this.root, "rail-fold");
  }

  // left says what the left side draws, and fails unless it's one thing.
  get left(): "list" | "bar" | "over" {
    const list = byClass(this.root, "task-list").filter(shown).length;
    const bar = byClass(this.root, "icon-bar").filter(shown).length;
    assert.equal(list + bar, 1, `the list is drawn ${list} times and the bar ${bar}`);
    return bar === 1 ? "bar" : this.side.hasClass("over") ? "over" : "list";
  }

  // view names what the main area shows.
  get view(): string {
    const main = one(this.root, "main");
    const has = (name: string) => byClass(main, name).some(shown);
    const found = ["overview", "waiting-screen", "conversation", "new-task"].filter(has);
    assert.equal(found.length, 1, `the main area shows ${found.join(" and ") || "nothing known"}`);
    return found[0] as string;
  }

  get focused(): FakeElement {
    return dom.document.activeElement;
  }

  icon(word: string): FakeElement {
    const found = byClass(this.root, "icon-item").filter((e) => one(e, "icon-word").textContent === word);
    assert.equal(found.length, 1, `one ${word} icon`);
    return found[0] as FakeElement;
  }

  row(id: string): FakeElement {
    const found = byClass(this.side, "task").filter((e) => e.textContent.includes(id));
    assert.ok(found.length > 0, `a row for ${id}`);
    return found[0] as FakeElement;
  }

  async send(el: FakeElement, event: FakeEvent): Promise<void> {
    await act(async () => {
      el.dispatchEvent(event);
    });
    await settle();
  }

  click(el: FakeElement, timeStamp?: number): Promise<void> {
    return this.send(el, new FakeEvent("click", timeStamp === undefined ? {} : { timeStamp }));
  }

  // poll is the page's own read every 5 seconds, come round now.
  async poll(): Promise<void> {
    assert.equal(polls.size, 1, "one page with one such timer");
    await act(async () => polls.forEach((read) => read()));
    await settle();
  }

  async resize(width: number): Promise<void> {
    Reflect.set(window, "innerWidth", width);
    await act(async () => this.listeners.forEach((fn) => fn()));
    await settle();
  }
}

interface Options {
  width: number;
  core?: Core;
  storage?: FrameStorage;
  root?: string | null;
  bridge?: Bridge;
  // started hands the page the starts of other windows.
  started?: WindowWorkspace["started"];
  presence?: PresenceHost;
  // asked hears each change of the window's workspace and each window opened,
  // null being one on the chooser.
  asked?: (what: "choose" | "open", root: string | null) => void;
}

export async function withPage({ width, core = new Core(), storage = memory(), root = WS, bridge, started, presence, asked = () => {} }: Options, body: (page: Page) => Promise<void>): Promise<void> {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const drawn = createRoot(container as unknown as Element);
  const listeners = new Set<() => void>();
  const before = { add: Reflect.get(window, "addEventListener"), remove: Reflect.get(window, "removeEventListener") };
  Reflect.set(window, "innerWidth", width);
  Reflect.set(window, "addEventListener", (type: string, fn: () => void) => void (type === "resize" && listeners.add(fn)));
  Reflect.set(window, "removeEventListener", (_: string, fn: () => void) => void listeners.delete(fn));
  const workspace: WindowWorkspace = { root, choose: (to) => asked("choose", to), open: (on) => asked("open", on), ...(started === undefined ? {} : { started }) };
  try {
    await act(async () => drawn.render(<App fetchFn={core.fetch} frameStorage={storage} workspace={workspace} bridge={bridge} presence={presence} />));
    await settle();
    await body(new Page(container, listeners));
  } finally {
    await act(async () => drawn.unmount());
    assert.equal(listeners.size, 0, "a page that's gone still follows the window's width");
    container.remove();
    dom.document.activeElement = dom.document.body;
    Reflect.deleteProperty(window, "innerWidth");
    Reflect.set(window, "addEventListener", before.add);
    Reflect.set(window, "removeEventListener", before.remove);
  }
}
