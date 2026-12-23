// Follows the README's "Start your first task" in the page itself: a window
// with no workspace, on a niwa that lists none, and then each printed step in
// order, pressing, typing and choosing only what the step names. A control
// that isn't there yet when its step comes fails, so a missing step does too.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test, type TestContext } from "node:test";
import { act, createElement } from "react";
import { MAKE_POLL_MS, type Fetch } from "../src/api";
import { App } from "../src/App";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// React handles typing through input events only when the document has
// oninput; the steps type into two forms.
Reflect.set(dom.document, "oninput", null);
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const README = readFileSync("../README.md", "utf8");
const HOME = "/home/newcomer";

// steps are the numbered steps after "Then, on both:", each on one line.
function steps(readme: string): string[] {
  const list = readme.split("\n## Start your first task\n")[1]?.split("\n## ")[0]?.split("\nThen, on both:\n")[1];
  assert.ok(list !== undefined, 'the README has no steps after "Then, on both:"');
  const found = [...list.matchAll(/^\d+\. (.*(?:\n {3}.*)*)/gm)].map((m) => (m[1] ?? "").replace(/\s+/g, " "));
  assert.ok(found.length > 0, "the README's list of steps is empty");
  return found;
}

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

// NewcomerCore is a bunki-core whose niwa lists no workspace until one is
// made, which then finishes at the page's next read. bodies are what the
// page posted, by path.
class NewcomerCore {
  made: { name: string; folder: string } | null = null;
  bodies = new Map<string, Record<string, unknown>>();

  readonly fetch: Fetch = async (input, init) => {
    if (init?.method === "POST") {
      const body = JSON.parse(String(init.body)) as Record<string, unknown>;
      this.bodies.set(input, body);
      if (input === "/api/makes") {
        this.made = { name: String(body["name"]), folder: String(body["folder"]) };
        return reply(200, { result: "started", id: "m1" });
      }
      return input === "/api/tasks" ? reply(200, { result: "started", id: "s1" }) : reply(404, {});
    }
    switch (input) {
      case "/api/tasks":
        return reply(200, { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: [] });
      case "/api/workspaces":
        return reply(
          200,
          this.made === null
            ? { schema: "bunki.workspaces/v1", state: "none", sentence: "niwa lists no workspaces yet.", workspaces: [] }
            : { schema: "bunki.workspaces/v1", state: "ready", workspaces: [{ name: this.made.name, root: this.made.folder, skills: true }] },
        );
      case "/api/run-as":
        return reply(200, { schema: "bunki.run-as/v1", options: [] });
      case "/api/makes": {
        const last =
          this.made === null
            ? null
            : { id: "m1", kind: "make", result: "finished", reason: "", sentence: "", detail: "", repos: [], ...this.made };
        return reply(200, { schema: "bunki.makes/v1", default_parent: HOME, current: null, last, records: [] });
      }
      default:
        return reply(404, {});
    }
  };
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

// shown says no element from e up carries the hidden attribute.
function shown(e: FakeElement): boolean {
  for (let n: unknown = e; n instanceof FakeElement; n = n.parentNode) {
    if (n.hasAttribute("hidden")) {
      return false;
    }
  }
  return true;
}

// press clicks the one shown button with those words; a submit button sends
// its form, which the fake DOM doesn't do on a click.
async function press(root: FakeElement, words: string): Promise<void> {
  const found = elements(root).filter((e) => e.localName === "button" && e.textContent === words && shown(e));
  const [button] = found;
  assert.ok(button !== undefined && found.length === 1, `${found.length} buttons say "${words}" in: ${root.textContent}`);
  assert.equal(button.hasAttribute("disabled"), false, `"${words}" can't be pressed`);
  if (button.getAttribute("type") !== "submit") {
    return dispatch(button, "click");
  }
  let form: unknown = button;
  while (form instanceof FakeElement && form.localName !== "form") {
    form = form.parentNode;
  }
  assert.ok(form instanceof FakeElement, `"${words}" is in no form`);
  await dispatch(form, "submit");
}

// field is the shown control under the label with those words.
function field(root: FakeElement, words: string): FakeElement {
  const label = elements(root).find((e) => e.localName === "label" && e.textContent === words && shown(e));
  assert.ok(label, `no field is labelled "${words}" in: ${root.textContent}`);
  const control = elements(root).find((e) => e.getAttribute("id") === label.getAttribute("for"));
  assert.ok(control, `the label "${words}" names no control`);
  return control;
}

// follow does what one step says, and fails on a step it can't read.
async function follow(t: TestContext, root: FakeElement, step: string): Promise<void> {
  const typed = /In \*\*([^*]+)\*\*, type `([^`]*)`/.exec(step);
  const chosen = /In \*\*([^*]+)\*\*, choose \*\*([^*]+)\*\*/.exec(step);
  const pressed = /[Pp]ress (?:its )?\*\*([^*]+)\*\*/.exec(step);
  if (typed?.[1] !== undefined && typed[2] !== undefined) {
    const el = field(root, typed[1]);
    Reflect.set(el, "value", typed[2]);
    await dispatch(el, "input");
  } else if (chosen?.[1] !== undefined) {
    const select = field(root, chosen[1]);
    const option = select.options.find((o) => o.textContent === chosen[2]);
    assert.ok(option, `"${chosen[1]}" doesn't offer "${chosen[2]}"`);
    Reflect.set(select, "value", option.value);
    await dispatch(select, "change");
  } else if (pressed?.[1] !== undefined) {
    await press(root, pressed[1]);
    // A make is read every second until it ends.
    await act(async () => {
      t.mock.timers.tick(MAKE_POLL_MS);
    });
    await settle();
  } else {
    assert.fail(`this step names nothing to press, type or choose: ${step}`);
  }
}

// firstTask follows the steps in a new window and answers what the page
// posted and which workspace's window it opened.
async function firstTask(t: TestContext, list: string[]): Promise<{ core: NewcomerCore; opened: (string | null)[] }> {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const core = new NewcomerCore();
  const opened: (string | null)[] = [];
  const workspace = { root: null, choose: () => {}, open: (root: string | null) => void opened.push(root) };
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(createElement(App, { fetchFn: withNeeds(core.fetch), workspace }));
  });
  await settle();
  try {
    for (const step of list) {
      await follow(t, container, step);
    }
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
    t.mock.timers.reset();
  }
  return { core, opened };
}

test("the README's steps, followed in order, make the workspace and start the request", async (t) => {
  const { core, opened } = await firstTask(t, steps(README));
  const make = core.bodies.get("/api/makes");
  assert.deepEqual([make?.["name"], make?.["folder"], make?.["repos"]], ["first-task", `${HOME}/first-task`, ["https://github.com/tsukumogami/bunki"]]);
  const start = core.bodies.get("/api/tasks");
  assert.deepEqual(
    [start?.["workspace"], start?.["run_as"], start?.["text"]],
    [`${HOME}/first-task`, "plain", "Read README.md and tell me in three sentences what this project does. Don't change any files."],
  );
  assert.deepEqual(opened, [`${HOME}/first-task`], "the start opens the workspace's own window");
});

test("the steps fail with any one that acts on the page left out", async (t) => {
  const all = steps(README);
  for (const [i, step] of all.entries()) {
    // Plain request is what the form starts on, so only that step can go.
    if (step.includes("choose **Plain request**")) {
      continue;
    }
    await assert.rejects(async () => {
      const { core } = await firstTask(t, all.filter((_, j) => j !== i));
      assert.ok(core.bodies.has("/api/tasks"), "nothing was started");
    }, `the steps pass without: ${step}`);
  }
});
