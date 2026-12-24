// Opening the new-session form after niwa was missing, too old or gave no
// answer: the form asks for the workspaces again, once per opening, so a
// niwa put right while the page was open is seen without a reload. The
// answer drawn before stays until a new one is there, and what was typed
// stays throughout, and a line under the old answer says bunki is checking
// for as long as that read runs. Rendered into the fake DOM (see dom.ts) against a fake
// core that can hold an answer back.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act, type ReactElement } from "react";
import type { Fetch } from "../src/api";
import { App } from "../src/App";
import { CHECKING_AGAIN, NewTask, NOT_READ } from "../src/NewTask";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
Reflect.set(dom.document, "oninput", null);
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const MISSING = "bunki can't find niwa.";
const READY = { schema: "bunki.workspaces/v1", state: "ready", workspaces: [{ name: "tsuku", root: "/work/ws", skills: true }] };

function notReady(state: string, sentence: string): unknown {
  return { schema: "bunki.workspaces/v1", state, sentence, workspaces: [] };
}

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

// FakeCore answers the reads the page makes on opening. workspaces is the
// document it answers now, or null for a read that fails; while held is set,
// a workspaces read waits for release.
class FakeCore {
  workspaces: unknown = READY;
  reads = 0;
  held = false;
  private waiting: (() => void)[] = [];

  readonly fetch: Fetch = async (input) => {
    if (input === "/api/workspaces") {
      this.reads++;
      if (this.held) {
        await new Promise<void>((resolve) => this.waiting.push(resolve));
      }
      return this.workspaces === null ? reply(500, {}) : reply(200, this.workspaces);
    }
    if (input === "/api/tasks") {
      return reply(200, { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: [] });
    }
    if (input === "/api/run-as") {
      return reply(200, { schema: "bunki.run-as/v1", options: [] });
    }
    if (input === "/api/makes") {
      return reply(200, { schema: "bunki.makes/v1", current: null, last: null, records: [] });
    }
    return reply(404, {});
  };

  async release(): Promise<void> {
    this.held = false;
    for (const go of this.waiting.splice(0)) {
      go();
    }
    await settle();
  }
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

// mounted draws ui into the fake DOM and hands body its container and a way
// to draw it again with other props.
async function mounted(ui: ReactElement, body: (root: FakeElement, draw: (ui: ReactElement) => Promise<void>) => Promise<void>): Promise<void> {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  const draw = async (next: ReactElement): Promise<void> => {
    await act(async () => {
      root.render(next);
    });
    await settle();
  };
  await draw(ui);
  try {
    await body(container, draw);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
}

function field(root: FakeElement): FakeElement | undefined {
  return elements(root).find((e) => e.getAttribute("id") === "new-task-text");
}

async function dispatch(el: FakeElement | undefined, type: string): Promise<void> {
  assert.ok(el, "the control is there");
  await act(async () => {
    el.dispatchEvent(new FakeEvent(type));
  });
  await settle();
}

for (const [state, sentence] of [
  ["missing", MISSING],
  ["too-old", "bunki needs niwa v0.49.0 or later."],
  ["unreadable", "niwa didn't answer in time. Try again in a moment."],
] as const) {
  test(`page: opening New session after niwa read ${state} asks again and offers the form once niwa is ready`, async (t: TestContext) => {
    const core = new FakeCore();
    core.workspaces = notReady(state, sentence);
    t.mock.timers.enable({ apis: ["setInterval"] });
    await mounted(<App fetchFn={withNeeds(core.fetch)} />, async (root) => {
      const open = (): Promise<void> => dispatch(elements(root).find((e) => e.hasClass("rail-new")), "click");
      const home = (): Promise<void> => dispatch(elements(root).find((e) => e.getAttribute("aria-label") === "bunki, home"), "click");
      assert.equal(core.reads, 1, "the page's own read as it opens");
      await open();
      assert.ok(root.textContent.includes(sentence));
      assert.equal(field(root) === undefined, true);

      core.workspaces = READY;
      const reads = core.reads;
      for (let i = 0; i < 5; i++) {
        t.mock.timers.tick(5_000);
        await settle();
      }
      assert.equal(core.reads, reads, "no timer asks");
      await home();
      await open();
      assert.equal(field(root) !== undefined, true, "an open page offers the form without a reload");

      const ready = core.reads;
      await home();
      await open();
      assert.equal(core.reads, ready, "with niwa ready, opening the form asks nothing");
    });
  });
}

test("while the form asks again the old answer stays, opening it twice asks once, and what was typed is kept", async () => {
  const core = new FakeCore();
  const ui = (hidden: boolean, setupReads: number): ReactElement => <NewTask fetchFn={core.fetch} hidden={hidden} setupReads={setupReads} />;
  await mounted(ui(false, 0), async (root, draw) => {
    const text = field(root);
    assert.ok(text, "the form is there");
    Reflect.set(text, "value", "fix the login redirect");
    await dispatch(text, "input");
    core.workspaces = notReady("missing", MISSING);
    await draw(ui(false, 1));
    assert.ok(root.textContent.includes(MISSING), "niwa went away");
    assert.equal(root.textContent.includes(CHECKING_AGAIN), false, "nothing is being checked yet");

    core.held = true;
    core.workspaces = READY;
    const reads = core.reads;
    await draw(ui(true, 1));
    await draw(ui(false, 1));
    await draw(ui(true, 1));
    await draw(ui(false, 1));
    assert.equal(core.reads, reads + 1, "one read for two quick openings");
    assert.ok(root.textContent.includes(MISSING), "the old answer stays while the new one is on its way");
    assert.equal(root.textContent.split(CHECKING_AGAIN).length - 1, 1, "one line says bunki is checking");

    await core.release();
    assert.equal(root.textContent.includes(MISSING), false);
    assert.equal(root.textContent.includes(CHECKING_AGAIN), false, "the check is over");
    const again = field(root);
    assert.ok(again, "the form is back");
    // React hands a textarea it has just made its text as defaultValue.
    assert.equal(Reflect.get(again, "defaultValue"), "fix the login redirect");
  });
});

test("a read that fails as the form is opened again leaves the old answer, and the next opening asks again", async () => {
  const core = new FakeCore();
  core.workspaces = notReady("missing", MISSING);
  const ui = (hidden: boolean): ReactElement => <NewTask fetchFn={core.fetch} hidden={hidden} />;
  await mounted(ui(true), async (root, draw) => {
    core.workspaces = null;
    core.held = true;
    await draw(ui(false));
    assert.ok(root.textContent.includes(CHECKING_AGAIN));
    await core.release();
    assert.equal(root.textContent.includes(CHECKING_AGAIN), false, "a check that failed is over too");
    assert.equal(core.reads, 2);
    assert.ok(root.textContent.includes(MISSING), "the old answer stays");
    assert.equal(root.textContent.includes(NOT_READ), false);

    core.workspaces = READY;
    await draw(ui(true));
    await draw(ui(false));
    assert.equal(field(root) !== undefined, true);
  });
});

test("a page whose first read failed asks again when the form is opened", async () => {
  const core = new FakeCore();
  core.workspaces = null;
  const ui = (hidden: boolean): ReactElement => <NewTask fetchFn={core.fetch} hidden={hidden} />;
  await mounted(ui(true), async (root, draw) => {
    assert.ok(root.textContent.includes(NOT_READ));
    core.workspaces = READY;
    await draw(ui(false));
    assert.equal(field(root) !== undefined, true);
  });
});

test("opening the form asks nothing when niwa answered that it lists no workspaces", async () => {
  const core = new FakeCore();
  core.workspaces = notReady("none", "niwa lists no workspaces yet.");
  const ui = (hidden: boolean): ReactElement => <NewTask fetchFn={core.fetch} hidden={hidden} />;
  await mounted(ui(true), async (_root, draw) => {
    await draw(ui(false));
    assert.equal(core.reads, 1);
  });
});
