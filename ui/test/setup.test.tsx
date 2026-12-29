// The setup band and what it withholds. The workspaces document carries a
// setup list, what the desktop app's check found failing or couldn't tell
// about: the page draws it as a band under the top bar, as text, and while
// an item is failing it draws neither the new-task control nor the new-task
// form. The session list, a conversation and its message box go on as
// before. The whole page is rendered into the fake DOM (see dom.ts) against
// a fake core, with node:test's mocked setInterval standing in for the
// page's 5-second refresh.
//
// The fake DOM lays nothing out and selects nothing, so whether a fix line
// can be selected is read from the stylesheet here and from the window in
// the installed-app test.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test, type TestContext } from "node:test";
import { act, type ReactElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { readStylesheet, type CssNode } from "../scripts/css.mjs";
import { getWorkspaces, readSetup, type Fetch } from "../src/api";
import { App } from "../src/App";
import { Chooser, MAKE_WORKSPACE } from "../src/Chooser";
import { NEW_SESSION } from "../src/Home";
import { afterStart, NewTask, SETUP_INCOMPLETE, type Form } from "../src/NewTask";
import type { Bridge } from "../src/notify";
import { CHECK_AGAIN, CHECK_UNFINISHED, checkedSentence, SETUP_LABEL, SetupBand, setupItems, startsWithheld } from "../src/SetupBand";
import type { SetupItem, TaskEntry } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// React handles typing through input events only when the document has
// oninput; this file types into the message box and the form.
Reflect.set(dom.document, "oninput", null);
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const WS = "/work/ws";
const SENTENCE = "bunki can't find niwa. Install it, then press Check again.";
const FIX = "curl -fsSL https://example.invalid/install.sh | sh";
const SIGN_IN_FIX = "claude auth login";
const SIGNED_OUT_SENTENCE = "Claude Code may not be signed in.";
const UNKNOWN_SENTENCE = "bunki couldn't tell whether Claude Code is signed in.";

// The app sends the sign-in only as unknown, so the failing item is a tool.
const NO_NIWA: SetupItem = { id: "niwa", state: "failing", sentence: SENTENCE, fix: [FIX] };
const SIGNED_OUT: SetupItem = { id: "claude-sign-in", state: "unknown", sentence: SIGNED_OUT_SENTENCE, fix: [SIGN_IN_FIX] };
const CANT_TELL: SetupItem = { id: "claude-sign-in", state: "unknown", sentence: UNKNOWN_SENTENCE, fix: [SIGN_IN_FIX] };

// workspaces is the document the core answers: without a setup list when
// setup isn't given, as a core that doesn't send one answers.
function workspaces(setup?: unknown): unknown {
  const doc = { schema: "bunki.workspaces/v1", state: "ready", workspaces: [{ name: "tsuku", root: WS, skills: true }] };
  return setup === undefined ? doc : { ...doc, setup };
}

function task(id: string, over: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: "2026-11-30T10:00:00Z", agent: "claude", workspace_root: WS, mark: "your_turn", ...over };
}

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

// FakeCore answers the page's reads and records every request as
// "<method> <path>". workspaces is the document it answers now; start is
// what it answers a start with.
class FakeCore {
  tasks: TaskEntry[] = [task("t-a")];
  workspaces: unknown = workspaces();
  start: unknown = { result: "started", id: "started-1" };
  // onStart runs when a start is asked for, before it's answered.
  onStart: (() => void) | null = null;
  calls: string[] = [];

  readonly fetch: Fetch = async (input, init) => {
    const method = init?.method ?? "GET";
    this.calls.push(`${method} ${input}`);
    if (method === "POST" && input === "/api/tasks") {
      this.onStart?.();
      return reply(200, this.start);
    }
    if (method === "POST" && input.endsWith("/messages")) {
      return reply(200, { result: "delivered", declined: [] });
    }
    if (method !== "GET") {
      return reply(404, {});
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
    const m = /^\/api\/tasks\/([^/]+)\/conversation(?:\?questions=1)?$/.exec(input);
    if (m !== null && m[1] !== undefined) {
      const id = decodeURIComponent(m[1]);
      return reply(200, { schema: "bunki.conversation/v1", task: { id, name: id }, status: "ok", items: [] });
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

// mounted draws ui into the fake DOM and hands its container to body.
async function mounted(ui: ReactElement, body: (root: FakeElement) => Promise<void>): Promise<void> {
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

async function withPage(t: TestContext, core: FakeCore, body: (root: FakeElement) => Promise<void>): Promise<void> {
  t.mock.timers.enable({ apis: ["setInterval"] });
  await mounted(<App fetchFn={withNeeds(core.fetch)} />, body);
}

async function dispatch(el: FakeElement | undefined, type: string): Promise<void> {
  assert.ok(el, "the control is there");
  await act(async () => {
    el.dispatchEvent(new FakeEvent(type));
  });
  await settle();
}

async function type(el: FakeElement | undefined, text: string): Promise<void> {
  assert.ok(el, "the field is there");
  Reflect.set(el, "value", text);
  await dispatch(el, "input");
}

function byClass(root: FakeElement, name: string): FakeElement[] {
  return elements(root).filter((e) => e.hasClass(name));
}

function byId(root: FakeElement, id: string): FakeElement | undefined {
  return elements(root).find((e) => e.getAttribute("id") === id);
}

// shown says no element from e up to the page carries the hidden attribute.
function shown(e: FakeElement): boolean {
  for (let n: unknown = e; n instanceof FakeElement; n = n.parentNode) {
    if (n.hasAttribute("hidden")) {
      return false;
    }
  }
  return true;
}

function band(root: FakeElement): FakeElement | undefined {
  return byClass(root, "setup-band")[0];
}

// newControls are the page's ways to the new-session form: the rail's
// button and the home view's, both reading "New session".
function newControls(root: FakeElement): FakeElement[] {
  return elements(root).filter((e) => e.localName === "button" && e.textContent === NEW_SESSION);
}

// forms are the new-session form's sections, hidden or not. The tests
// compare how many of these and of newControls there are, never the
// elements themselves: a failed comparison of fake elements would write out
// the whole page for each.
function forms(root: FakeElement): FakeElement[] {
  return elements(root).filter((e) => e.localName === "section" && e.hasClass("new-task"));
}

function rows(root: FakeElement): FakeElement[] {
  return elements(root).filter((e) => e.localName === "button" && e.hasClass("task"));
}

// submitForm sends the form holding field, as pressing its button does.
async function submitForm(root: FakeElement, field: FakeElement | undefined): Promise<void> {
  assert.ok(field, "the field is there");
  await dispatch(
    elements(root).find((e) => e.localName === "form" && elements(e).includes(field)),
    "submit",
  );
}

test("with a failing item, the setup band shows its sentence and its fix as selectable text, under the top bar", async (t) => {
  const core = new FakeCore();
  core.workspaces = workspaces([NO_NIWA]);
  await withPage(t, core, async (root) => {
    const found = band(root);
    assert.ok(found, root.textContent);
    assert.equal(found.getAttribute("role"), "status", "a standing notice, not an alert");
    assert.equal(found.getAttribute("aria-label"), SETUP_LABEL);
    assert.equal(byClass(found, "setup-sentence")[0]?.textContent, SENTENCE);
    const fixes = byClass(found, "setup-fix");
    assert.deepEqual(fixes.map((e) => `${e.localName}:${e.textContent}`), [`code:${FIX}`]);
    assert.equal(elements(found).filter((e) => e.localName === "button").length, 0, "without the app's bridge the band has no button");

    // The band is a child of the page's grid, over the main area and outside
    // what scrolls in it, so it's there whichever view shows.
    const layout = byClass(root, "layout")[0];
    assert.ok(layout);
    const order = (layout.childNodes as unknown[]).filter((n): n is FakeElement => n instanceof FakeElement).map((e) => e.localName);
    assert.deepEqual(order.slice(0, 4), ["header", "aside", "section", "main"]);
    assert.equal(found.parentNode, layout);
  });
});

test("the stylesheet lets a setup band fix line be selected, puts the band on a row of its own over the main area, and gives it no gold or danger", () => {
  const STYLES = "src/styles.css";
  type Rule = Extract<CssNode, { type: "rule" }>;
  const rules = readStylesheet(readFileSync(STYLES, "utf8"), STYLES).filter((n): n is Rule => n.type === "rule");
  const value = (selector: string, property: string): string | undefined => {
    let found: string | undefined;
    for (const r of rules) {
      if (r.selectors.includes(selector)) {
        for (const d of r.declarations) {
          if (d.property === property) {
            found = d.value;
          }
        }
      }
    }
    return found;
  };
  assert.equal(value(".setup-fix", "user-select"), "text");
  // Selection is turned off only on the top bar and on the list's edge, which
  // holds no text. The band is in neither.
  for (const r of rules) {
    for (const d of r.declarations) {
      if (d.property === "user-select" && d.value !== "text") {
        assert.ok([".topbar", ".list-edge"].includes(r.selectors.join(", ")), `${r.selectors.join(", ")} turns selection off`);
      }
    }
  }
  // The band's row is between the top bar's and the regions', which name
  // theirs so they don't move into it while there's no band.
  assert.equal(value(".layout", "grid-template-rows"), "44px auto minmax(0, 1fr)");
  assert.equal(value(".setup-band", "grid-row"), "2");
  assert.equal(value(".setup-band", "grid-column"), "2");
  assert.equal(value(".tasks", "grid-row"), "2 / -1", "the list starts under the top bar, beside the band");
  assert.equal(value(".column", "grid-row"), "3");
  for (const r of rules) {
    if (r.selectors.some((s) => s.includes(".setup-"))) {
      for (const d of r.declarations) {
        assert.ok(!/--(?:rail-)?(?:waiting|danger)|--on-waiting-fill/.test(d.value), `${r.selectors.join(", ")} sets ${d.property} to ${d.value}`);
      }
    }
  }
});

test("with a failing item, the new-task control and the new-task form aren't in the document, in the rail, the home view or the chooser", async (t) => {
  const core = new FakeCore();
  core.workspaces = workspaces([NO_NIWA]);
  await withPage(t, core, async (root) => {
    assert.ok(band(root));
    assert.equal(newControls(root).length, 0, "no New session button, shown or hidden");
    assert.equal(byClass(root, "rail-new").length, 0);
    assert.equal(byClass(root, "home-new").length, 0);
    assert.equal(forms(root).length, 0, "no new-session form, shown or hidden");
    assert.equal(byId(root, "new-task-text"), undefined);
    assert.equal(elements(root).filter((e) => e.localName === "form").length, 0);
    assert.ok(!root.textContent.includes(MAKE_WORKSPACE));
    assert.equal(core.count("POST /api/tasks"), 0);
  });

  // A window with no workspace shows the chooser, whose Make a workspace
  // opens the same form: it isn't offered either.
  const chooserCore = new FakeCore();
  chooserCore.workspaces = workspaces([NO_NIWA]);
  const none = { root: null, choose: () => {}, open: () => {} };
  await mounted(<App fetchFn={withNeeds(chooserCore.fetch)} workspace={none} />, async (root) => {
    assert.ok(band(root), "the band shows over the chooser too");
    assert.equal(byClass(root, "chooser").length, 1);
    assert.equal(byClass(root, "chooser-choice").length, 1, "a workspace can still be chosen");
    assert.equal(byClass(root, "chooser-make").length, 0);
    assert.equal(newControls(root).length, 0);
    assert.equal(forms(root).length, 0);
  });
  const html = renderToStaticMarkup(<Chooser workspaces={null} onChoose={() => {}} />);
  assert.ok(!html.includes(MAKE_WORKSPACE), html);
});

test("with a failing item, the session list still shows, a session's conversation opens and a message can be sent, the setup band staying", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("t-a"), task("t-b", { mark: "working" })];
  core.workspaces = workspaces([NO_NIWA]);
  await withPage(t, core, async (root) => {
    assert.deepEqual(
      rows(root).map((r) => byClass(r, "task-name")[0]?.textContent),
      ["t-a", "t-b"],
    );
    await dispatch(rows(root)[0], "click");
    const conversation = elements(root).find((e) => e.localName === "section" && e.hasClass("conversation"));
    assert.ok(conversation, root.textContent);
    assert.equal(core.count("GET /api/tasks/t-a/conversation?questions=1") > 0, true);
    assert.ok(band(root), "the band shows over a conversation too");

    const box = byId(root, "message-text");
    assert.ok(box && shown(box), "the message box is there");
    await type(box, "carry on");
    await submitForm(root, box);
    assert.equal(core.count("POST /api/tasks/t-a/messages"), 1, core.calls.join("\n"));
    assert.ok(band(root));
    assert.equal(newControls(root).length, 0);
  });
});

test("a setup band sentence or fix line holding <b>bold</b> shows those characters as text and makes no b element", async (t) => {
  const sentence = "Run <b>bold</b> & <script>alert(1)</script> now.";
  const fix = "echo <b>bold</b> && <img src=x onerror=alert(1)>";
  const core = new FakeCore();
  core.workspaces = workspaces([{ id: "claude-sign-in", state: "failing", sentence, fix: [fix] }]);
  await withPage(t, core, async (root) => {
    const found = band(root);
    assert.ok(found);
    assert.equal(byClass(found, "setup-sentence")[0]?.textContent, sentence);
    assert.equal(byClass(found, "setup-fix")[0]?.textContent, fix);
    const made = elements(root).filter((e) => ["b", "script", "img"].includes(e.localName));
    assert.equal(made.length, 0, "no element was made from the text");
  });
  const html = renderToStaticMarkup(<SetupBand items={[{ id: "x", state: "unknown", sentence, fix: [fix] }]} />);
  assert.ok(html.includes("&lt;b&gt;bold&lt;/b&gt;") && !html.includes("<b>") && !html.includes("<img") && !html.includes("<script"), html);
});

test("the setup band draws whatever items arrive the same way, each fix line a block of its own", () => {
  const items: SetupItem[] = [
    { id: "niwa", state: "failing", sentence: "bunki can't find niwa.", fix: ["curl -fsSL https://example.invalid/install.sh | sh", "niwa --version"] },
    { id: "plugin", state: "unknown", sentence: "bunki couldn't tell whether the plugin is installed.", fix: [] },
    { id: "niwa", state: "unknown", sentence: "A second item with the same id.", fix: [] },
  ];
  const html = renderToStaticMarkup(<SetupBand items={items} />);
  assert.equal(html.split('class="setup-sentence"').length - 1, 3, html);
  assert.equal(html.split('class="setup-fix"').length - 1, 2, html);
  assert.ok(html.includes('data-setup="niwa"') && html.includes('data-setup="plugin"'), html);
  assert.ok(html.includes("setup-failing") && html.includes("setup-unknown"), html);
  assert.ok(!html.includes("<button"), html);
  assert.equal(renderToStaticMarkup(<SetupBand items={[]} />), "", "no items, no band");
});

test("with an unknown item, the setup band shows its sentence and the new-task control is there and opens the form", async (t) => {
  const core = new FakeCore();
  core.workspaces = workspaces([CANT_TELL]);
  await withPage(t, core, async (root) => {
    const found = band(root);
    assert.ok(found, root.textContent);
    assert.equal(byClass(found, "setup-sentence")[0]?.textContent, UNKNOWN_SENTENCE);
    assert.equal(byClass(found, "setup-fix")[0]?.textContent, SIGN_IN_FIX);
    assert.equal(newControls(root).length, 2, "the rail's button and the home view's");
    assert.equal(forms(root).length, 1);
    await dispatch(byClass(root, "rail-new")[0], "click");
    const text = byId(root, "new-task-text");
    assert.ok(text && shown(text), "the form opened");
    assert.ok(band(root), "the band shows over the form too");
  });
});

test("signed out, the window still offers New session and Make a workspace, and a start that fails shows its own error", async (t) => {
  const core = new FakeCore();
  core.workspaces = workspaces([SIGNED_OUT]);
  core.start = { result: "refused", reason: "launch-failed", sentence: "Claude Code couldn't start the session." };
  await withPage(t, core, async (root) => {
    assert.equal(byClass(root, "setup-sentence")[0]?.textContent, SIGNED_OUT_SENTENCE);
    assert.equal(newControls(root).length, 2, "the rail's button and the home view's");
    await dispatch(byClass(root, "rail-new")[0], "click");
    const text = byId(root, "new-task-text");
    assert.ok(text && shown(text), "the form opened");
    await type(text, "fix the login redirect");
    await submitForm(root, text);
    assert.equal(core.count("POST /api/tasks"), 1, "the start wasn't sent");
    assert.ok(forms(root)[0]?.textContent.includes("Claude Code couldn't start the session."), root.textContent);
    assert.ok(band(root));
  });

  const chooserCore = new FakeCore();
  chooserCore.workspaces = workspaces([SIGNED_OUT]);
  const none = { root: null, choose: () => {}, open: () => {} };
  await mounted(<App fetchFn={withNeeds(chooserCore.fetch)} workspace={none} />, async (root) => {
    assert.ok(band(root));
    assert.equal(byClass(root, "chooser-make").length, 1, "Make a workspace is there");
  });
});

for (const [what, setup] of [
  ["empty", []],
  ["absent", undefined],
] as const) {
  test(`with setup ${what}, there is no setup band and the new-task control is there`, async (t) => {
    const core = new FakeCore();
    core.workspaces = workspaces(setup);
    await withPage(t, core, async (root) => {
      assert.equal(band(root), undefined);
      assert.equal(byClass(root, "setup-band").length + byClass(root, "setup-fix").length, 0);
      assert.equal(newControls(root).length, 2, "the rail's button and the home view's");
      assert.equal(forms(root).length, 1, "the form is mounted, hidden");
      await dispatch(byClass(root, "primary")[0], "click");
      const text = byId(root, "new-task-text");
      assert.ok(text && shown(text), "the form opened");
    });
  });
}

test("a malformed setup is read as far as it is well formed and never throws", async () => {
  for (const raw of [undefined, null, "failing", 7, true, {}, { id: "niwa", state: "failing", sentence: "S" }]) {
    assert.deepEqual(readSetup(raw), [], JSON.stringify(raw));
  }
  const mixed = [
    null,
    "claude-sign-in",
    7,
    ["claude-sign-in", "failing", "S"],
    {},
    { id: 3, state: "failing", sentence: "a number for an id" },
    { id: "niwa", state: "failing" },
    { id: "niwa", state: "failing", sentence: ["a list for a sentence"] },
    { id: "koto", state: "passing", sentence: "a state the page doesn't know" },
    { id: "koto", state: 1, sentence: "a number for a state" },
    { state: "failing", sentence: "no id" },
    { id: "shirabe", state: "unknown", sentence: "kept, with no fix" },
    { id: "claude", state: "failing", sentence: "kept, its fix not a list", fix: "claude auth login" },
    { id: "plugin", state: "failing", sentence: "kept, with the strings of its fix", fix: ["one", 2, null, { line: "x" }, "two"], extra: true },
  ];
  const want: SetupItem[] = [
    { id: "shirabe", state: "unknown", sentence: "kept, with no fix", fix: [] },
    { id: "claude", state: "failing", sentence: "kept, its fix not a list", fix: [] },
    { id: "plugin", state: "failing", sentence: "kept, with the strings of its fix", fix: ["one", "two"] },
  ];
  assert.deepEqual(readSetup(mixed), want);

  // getWorkspaces reads the list the same way, and leaves a document
  // without one as it came.
  const read = async (setup?: unknown) => getWorkspaces(async () => reply(200, workspaces(setup)));
  const got = await read(mixed);
  assert.ok(got.ok);
  assert.deepEqual(got.value.setup, want);
  assert.equal(startsWithheld(got.value), true);
  for (const raw of [null, "failing", { id: "niwa" }, 7]) {
    const r = await read(raw);
    assert.ok(r.ok, JSON.stringify(raw));
    assert.deepEqual(r.value.setup, []);
    assert.equal(startsWithheld(r.value), false);
  }
  const old = await read();
  assert.ok(old.ok);
  assert.equal("setup" in old.value, false);
  assert.deepEqual(setupItems(old.value), []);
  assert.deepEqual(setupItems(null), []);
  assert.deepEqual(setupItems("failed"), []);
  assert.equal(startsWithheld(null), false);
  assert.equal(startsWithheld("failed"), false);
  assert.equal(startsWithheld({ schema: "bunki.workspaces/v1", state: "ready", workspaces: [], setup: [CANT_TELL] }), false);
});

test("page: a malformed setup draws the setup band for its well-formed items and the page still shows the session list", async (t) => {
  const core = new FakeCore();
  core.workspaces = workspaces([{ id: "niwa" }, 4, { id: "claude-sign-in", state: "unknown", sentence: UNKNOWN_SENTENCE, fix: [FIX, 9] }]);
  await withPage(t, core, async (root) => {
    assert.deepEqual(byClass(root, "setup-sentence").map((e) => e.textContent), [UNKNOWN_SENTENCE]);
    assert.deepEqual(byClass(root, "setup-fix").map((e) => e.textContent), [FIX]);
    assert.equal(rows(root).length, 1);
    assert.equal(newControls(root).length, 2);
  });
  const odd = new FakeCore();
  odd.workspaces = workspaces("failing");
  await mounted(<App fetchFn={withNeeds(odd.fetch)} />, async (root) => {
    assert.equal(band(root), undefined, "a setup that isn't a list reads as empty: no band");
    assert.equal(rows(root).length, 1);
    assert.equal(newControls(root).length, 2);
  });
});

const FORM: Form = { workspace: WS, runAs: "plain", name: "", text: "fix the login redirect" };

test("a start refused with setup-incomplete shows its sentence as other refusals do, and keeps the request", async () => {
  assert.deepEqual(afterStart(FORM, { result: "refused", reason: SETUP_INCOMPLETE, sentence: SENTENCE, detail: "" }), {
    form: FORM,
    notice: { kind: "refused", sentence: SENTENCE, detail: "" },
  });

  // The form on its own, against a core whose setup still can't be told
  // when it's read again: the refusal stays in the form, as an alert.
  const core = new FakeCore();
  core.workspaces = workspaces([CANT_TELL]);
  core.start = { result: "refused", reason: SETUP_INCOMPLETE, sentence: SENTENCE };
  await mounted(<NewTask fetchFn={core.fetch} />, async (root) => {
    const text = byId(root, "new-task-text");
    await type(text, "fix the login redirect");
    assert.equal(core.count("GET /api/workspaces"), 1);
    await submitForm(root, text);
    assert.equal(core.count("POST /api/tasks"), 1);
    const alert = elements(root).find((e) => e.getAttribute("role") === "alert" && e.hasClass("refused"));
    assert.ok(alert, root.textContent);
    assert.equal(alert.textContent, SENTENCE);
    assert.equal(core.count("GET /api/workspaces"), 2, "the workspaces are read again after the refusal");
    assert.ok(byId(root, "new-task-text"), "the form is still there: nothing is failing");
  });

  // Another refusal reads nothing again.
  const disk = new FakeCore();
  disk.start = { result: "refused", reason: "disk-floor", sentence: "There isn't enough free disk space to start a session." };
  await mounted(<NewTask fetchFn={disk.fetch} />, async (root) => {
    const text = byId(root, "new-task-text");
    await type(text, "fix the login redirect");
    await submitForm(root, text);
    assert.equal(disk.count("POST /api/tasks"), 1);
    assert.equal(disk.count("GET /api/workspaces"), 1);
  });
});

test("page: after a start refused with setup-incomplete the page reads the workspaces again, and the setup band shows the sentence in place of the new-task control and form", async (t) => {
  const core = new FakeCore();
  core.workspaces = workspaces([]);
  core.start = { result: "refused", reason: SETUP_INCOMPLETE, sentence: SENTENCE };
  // niwa went between the page's read and the press.
  core.onStart = () => {
    core.workspaces = workspaces([NO_NIWA]);
  };
  await withPage(t, core, async (root) => {
    assert.equal(band(root), undefined);
    await dispatch(byClass(root, "rail-new")[0], "click");
    const text = byId(root, "new-task-text");
    await type(text, "fix the login redirect");
    assert.equal(core.count("GET /api/workspaces"), 1);
    await submitForm(root, text);
    assert.equal(core.count("POST /api/tasks"), 1);
    assert.equal(core.count("GET /api/workspaces"), 2, "read again after the refusal");

    const found = band(root);
    assert.ok(found, root.textContent);
    assert.equal(byClass(found, "setup-sentence")[0]?.textContent, SENTENCE);
    assert.equal(byClass(found, "setup-fix")[0]?.textContent, FIX);
    assert.equal(newControls(root).length, 0);
    assert.equal(forms(root).length, 0);
    // The form gave way to the home view, and the list is still there.
    const main = elements(root).find((e) => e.localName === "main");
    assert.ok(main);
    assert.equal(elements(main).filter((e) => e.localName === "section" && e.hasClass("home")).length, 1);
    assert.equal(rows(root).length, 1);
  });
});

// appBridge is the desktop app's bridge with recheck given; it counts the
// arguments each call passes.
function appBridge(recheck: () => Promise<void>): { bridge: Bridge; asked: number[] } {
  const asked: number[] = [];
  const bridge: Bridge = {
    observe: () => {},
    listed: () => {},
    onSelect: () => () => {},
    notificationsOff: async () => false,
    onNotificationsOff: () => () => {},
    recheck: (...args: unknown[]) => {
      asked.push(args.length);
      return recheck();
    },
    githubSignIn: async () => "signed-in",
  };
  return { bridge, asked };
}

function checkButton(root: FakeElement): FakeElement | undefined {
  return byClass(root, "setup-check")[0];
}

test("Check again on the band reads the workspaces again: the band goes, and the form comes back with what was typed", async (t) => {
  const core = new FakeCore();
  core.workspaces = workspaces([]);
  core.start = { result: "refused", reason: SETUP_INCOMPLETE, sentence: SENTENCE };
  core.onStart = () => {
    core.workspaces = workspaces([NO_NIWA]);
  };
  let finish: (() => void) | undefined;
  const { bridge, asked } = appBridge(() => new Promise<void>((resolve) => (finish = resolve)));
  t.mock.timers.enable({ apis: ["setInterval"] });
  await mounted(<App fetchFn={withNeeds(core.fetch)} bridge={bridge} />, async (root) => {
    assert.equal(asked.length, 0, "a window that opened with the app asks for no check of its own");
    await dispatch(byClass(root, "rail-new")[0], "click");
    await type(byId(root, "new-task-text"), "fix the login redirect");
    await submitForm(root, byId(root, "new-task-text"));
    assert.ok(band(root), "the setup changed under the form");
    assert.equal(forms(root).length, 0);

    const button = checkButton(root);
    assert.equal(button?.textContent, CHECK_AGAIN);
    const reads = core.count("GET /api/workspaces");
    await dispatch(button, "click");
    assert.deepEqual(asked, [0], "asked once, with no argument");
    assert.ok(checkButton(root)?.hasAttribute("disabled"), "a second press can't start another while it runs");
    assert.equal(core.count("GET /api/workspaces"), reads, "nothing is read before the check is over");

    core.workspaces = workspaces([]);
    await act(async () => finish?.());
    await settle();
    assert.equal(core.count("GET /api/workspaces"), reads + 1);
    assert.equal(band(root), undefined);
    assert.equal(newControls(root).length, 2);
    await dispatch(byClass(root, "rail-new")[0], "click");
    const text = byId(root, "new-task-text");
    assert.ok(text && shown(text));
    assert.equal(Reflect.get(text, "value"), "fix the login redirect");
  });
});

test("a check that still fails keeps the band with its new item, and one the app refuses leaves the button to press", async (t) => {
  const core = new FakeCore();
  core.workspaces = workspaces([NO_NIWA]);
  let refuse = false;
  const { bridge, asked } = appBridge(async () => {
    if (refuse) {
      throw new Error("refused");
    }
    core.workspaces = workspaces([{ id: "koto", state: "failing", sentence: "bunki can't find koto.", fix: ["install koto"] }]);
  });
  t.mock.timers.enable({ apis: ["setInterval"] });
  await mounted(<App fetchFn={withNeeds(core.fetch)} bridge={bridge} />, async (root) => {
    await dispatch(checkButton(root), "click");
    assert.deepEqual(byClass(root, "setup-item").map((e) => e.getAttribute("data-setup")), ["koto"]);
    assert.match(byClass(root, "setup-checked")[0]?.textContent ?? "", /^Checked at .+\. The answer has changed\.$/);
    assert.equal(newControls(root).length, 0);
    refuse = true;
    await dispatch(checkButton(root), "click");
    assert.equal(asked.length, 2);
    assert.equal(checkButton(root)?.hasAttribute("disabled"), false);
    assert.equal(checkButton(root)?.textContent, CHECK_AGAIN);
    assert.equal(byClass(root, "setup-checked")[0]?.textContent, CHECK_UNFINISHED);
  });
});

test("Check again that finds the same answer says so with the time, and a second press shows a new time", async (t) => {
  const core = new FakeCore();
  core.workspaces = workspaces([SIGNED_OUT]);
  let finish: (() => void) | undefined;
  const { bridge } = appBridge(() => new Promise<void>((resolve) => (finish = resolve)));
  t.mock.timers.enable({ apis: ["setInterval", "Date"], now: new Date(2026, 10, 30, 10, 0, 0) });
  await mounted(<App fetchFn={withNeeds(core.fetch)} bridge={bridge} />, async (root) => {
    const said = (): string | undefined => byClass(root, "setup-checked")[0]?.textContent;
    const press = async (): Promise<string> => {
      await dispatch(checkButton(root), "click");
      assert.equal(checkButton(root)?.textContent, "Checking...");
      assert.equal(said(), undefined, "an old answer shows while the check runs");
      await act(async () => finish?.());
      await settle();
      assert.equal(checkButton(root)?.textContent, CHECK_AGAIN);
      return said() ?? "";
    };
    assert.equal(said(), undefined, "nothing is said before a press");
    const first = await press();
    assert.equal(first, checkedSentence(new Date().toLocaleTimeString(), true));
    t.mock.timers.setTime(new Date(2026, 10, 30, 10, 0, 7).getTime());
    const second = await press();
    assert.equal(second, checkedSentence(new Date().toLocaleTimeString(), true));
    assert.notEqual(second, first);
  });
});

test("what Check again found stays as said when a later read changes the band", async (t) => {
  t.mock.timers.enable({ apis: ["Date"], now: new Date(2026, 10, 30, 10, 0, 0) });
  const check = async (): Promise<SetupItem[]> => [SIGNED_OUT];
  const container = dom.document.createElement("div");
  const root = createRoot(container as unknown as Element);
  await act(async () => root.render(<SetupBand items={[SIGNED_OUT]} onCheckAgain={check} />));
  await dispatch(checkButton(container), "click");
  const same = checkedSentence(new Date().toLocaleTimeString(), true);
  assert.equal(byClass(container, "setup-checked")[0]?.textContent, same);
  await act(async () => root.render(<SetupBand items={[NO_NIWA]} onCheckAgain={check} />));
  assert.equal(byClass(container, "setup-sentence")[0]?.textContent, SENTENCE);
  assert.equal(byClass(container, "setup-checked")[0]?.textContent, same);
  await act(async () => root.unmount());
});

test("a check whose read gets no document says there's no new answer, and the band stays", async (t) => {
  const core = new FakeCore();
  core.workspaces = workspaces([SIGNED_OUT]);
  const { bridge } = appBridge(async () => {
    core.workspaces = { schema: "not the workspaces document" };
  });
  t.mock.timers.enable({ apis: ["setInterval"] });
  await mounted(<App fetchFn={withNeeds(core.fetch)} bridge={bridge} />, async (root) => {
    await dispatch(checkButton(root), "click");
    assert.equal(checkButton(root)?.textContent, CHECK_AGAIN);
    assert.equal(byClass(root, "setup-checked")[0]?.textContent, CHECK_UNFINISHED);
    assert.equal(byClass(root, "setup-sentence")[0]?.textContent, SIGNED_OUT_SENTENCE);
  });
});

test("a workspaces read that was under way before the check doesn't end it", async (t) => {
  const core = new FakeCore();
  core.workspaces = workspaces([SIGNED_OUT]);
  core.start = { result: "refused", reason: SETUP_INCOMPLETE, sentence: SENTENCE };
  // Once holding, a workspaces read waits to be let go, and answers what the
  // core said when it was asked.
  let holding = false;
  const held: (() => void)[] = [];
  const fetchFn: Fetch = async (input, init) => {
    const answer = await core.fetch(input, init);
    if (holding && input === "/api/workspaces") {
      await new Promise<void>((resolve) => held.push(resolve));
    }
    return answer;
  };
  const { bridge } = appBridge(async () => {
    core.workspaces = workspaces([CANT_TELL]);
  });
  t.mock.timers.enable({ apis: ["setInterval"] });
  await mounted(<App fetchFn={withNeeds(fetchFn)} bridge={bridge} />, async (root) => {
    holding = true;
    // A refused start reads the workspaces again: that read is the early one.
    await dispatch(byClass(root, "rail-new")[0], "click");
    await type(byId(root, "new-task-text"), "fix the login redirect");
    await submitForm(root, byId(root, "new-task-text"));
    await dispatch(checkButton(root), "click");
    assert.equal(held.length, 2, "the start's read and the check's");
    await act(async () => held[0]?.());
    await settle();
    assert.equal(checkButton(root)?.textContent, "Checking...");
    assert.equal(byClass(root, "setup-checked").length, 0);
    await act(async () => held[1]?.());
    await settle();
    assert.equal(byClass(root, "setup-sentence")[0]?.textContent, UNKNOWN_SENTENCE);
    assert.match(byClass(root, "setup-checked")[0]?.textContent ?? "", /The answer has changed\.$/);
  });
});

test("a window opened later asks for one check as it opens and draws what it found", async (t) => {
  const core = new FakeCore();
  core.workspaces = workspaces([]);
  const { bridge, asked } = appBridge(async () => {
    core.workspaces = workspaces([NO_NIWA]);
  });
  t.mock.timers.enable({ apis: ["setInterval"] });
  await mounted(<App fetchFn={withNeeds(core.fetch)} bridge={bridge} checkOnOpen />, async (root) => {
    assert.deepEqual(asked, [0]);
    assert.equal(byClass(root, "setup-sentence")[0]?.textContent, SENTENCE);
  });
});

// heldStart is core's fetch with a start's answer kept back until answer is
// called.
function heldStart(core: FakeCore): { fetch: Fetch; answer: () => Promise<void> } {
  let release = () => {};
  const released = new Promise<void>((resolve) => {
    release = resolve;
  });
  const fetch: Fetch = async (input, init) => {
    const response = await core.fetch(input, init);
    if (init?.method === "POST" && input === "/api/tasks") {
      await released;
    }
    return response;
  };
  const answer = async () => {
    release();
    await settle();
  };
  return { fetch, answer };
}

// picked is the ids of the rows the list draws as the open session.
function picked(root: FakeElement): string[] {
  return rows(root)
    .filter((row) => row.getAttribute("aria-current") === "true")
    .map((row) => /started-1|t-a/.exec(row.textContent)?.[0] ?? row.textContent);
}

test("a start answered after a failing item closed the form still opens its session, since nothing else was picked", async (t) => {
  const core = new FakeCore();
  core.workspaces = workspaces([CANT_TELL]);
  const { fetch, answer } = heldStart(core);
  const { bridge } = appBridge(async () => {
    core.workspaces = workspaces([NO_NIWA]);
  });
  t.mock.timers.enable({ apis: ["setInterval"] });
  await mounted(<App fetchFn={withNeeds(fetch)} bridge={bridge} />, async (root) => {
    await dispatch(byClass(root, "rail-new")[0], "click");
    await type(byId(root, "new-task-text"), "fix the login redirect");
    await submitForm(root, byId(root, "new-task-text"));
    await dispatch(checkButton(root), "click");
    assert.equal(forms(root).length, 0, "the failing item closed the form");

    core.tasks = [task("started-1"), ...core.tasks];
    await answer();
    assert.deepEqual(picked(root), ["started-1"], "the new session is open");
  });
});

// Every way the person leaves the form counts as a pick (bunki#112), these two
// included.
test("Esc pressed while a start waits for its answer goes home, and the answer leaves the home view there", async (t) => {
  const core = new FakeCore();
  const { fetch, answer } = heldStart(core);
  t.mock.timers.enable({ apis: ["setInterval"] });
  await mounted(<App fetchFn={withNeeds(fetch)} />, async (root) => {
    await dispatch(byClass(root, "rail-new")[0], "click");
    await type(byId(root, "new-task-text"), "fix the login redirect");
    await submitForm(root, byId(root, "new-task-text"));
    await act(async () => {
      byClass(root, "main")[0]?.dispatchEvent(new FakeEvent("keydown", { key: "Escape" }));
    });
    await settle();

    core.tasks = [task("started-1"), ...core.tasks];
    await answer();
    assert.equal(byClass(root, "home").length, 1, "the home view is still there");
    assert.deepEqual(picked(root), []);
    assert.equal(rows(root).length, 2, "the new session is listed");
  });
});

test("a session opened from a notification while a start waits for its answer stays open", async (t) => {
  const core = new FakeCore();
  const { fetch, answer } = heldStart(core);
  let notificationClick: ((id: string) => void) | undefined;
  const bridge: Bridge = {
    ...appBridge(async () => {}).bridge,
    onSelect: (select) => {
      notificationClick = select;
      return () => {};
    },
  };
  t.mock.timers.enable({ apis: ["setInterval"] });
  await mounted(<App fetchFn={withNeeds(fetch)} bridge={bridge} />, async (root) => {
    await dispatch(byClass(root, "rail-new")[0], "click");
    await type(byId(root, "new-task-text"), "fix the login redirect");
    await submitForm(root, byId(root, "new-task-text"));
    await act(async () => notificationClick?.("t-a"));
    await settle();
    assert.deepEqual(picked(root), ["t-a"]);

    core.tasks = [task("started-1"), ...core.tasks];
    await answer();
    assert.deepEqual(picked(root), ["t-a"]);
    assert.equal(rows(root).length, 2, "the new session is listed");
  });
});

test("the Started notice of a start that names no session leaves the item being read where it was", async (t) => {
  const core = new FakeCore();
  core.start = { result: "started" };
  const items = Array.from({ length: 10 }, (_, i) => ({ kind: "message", id: `m${i}`, time: "2026-11-30T10:00:00Z", text: `Item ${i}` }));
  const held = heldStart(core);
  const fetch: Fetch = async (input, init) =>
    /^\/api\/tasks\/t-a\/conversation/.test(input)
      ? reply(200, { schema: "bunki.conversation/v1", task: { id: "t-a", name: "t-a" }, status: "ok", items })
      : held.fetch(input, init);
  // Items are 100 pixels tall from 200 into the region, and a notice over the
  // conversation pushes them all down by 60, as a browser's layout would.
  const proto = FakeElement.prototype as unknown as { getBoundingClientRect?: () => { top: number; bottom: number } };
  t.after(() => {
    delete proto.getBoundingClientRect;
  });
  t.mock.timers.enable({ apis: ["setInterval"] });
  await mounted(<App fetchFn={withNeeds(fetch)} />, async (root) => {
    const main = byClass(root, "main")[0];
    assert.ok(main);
    const notices = () => main.childNodes.filter((n) => n instanceof FakeElement && n.hasClass("notice")).length;
    proto.getBoundingClientRect = function (this: FakeElement) {
      if (this === main) {
        return { top: 0, bottom: 900 };
      }
      const index = (this.parentNode?.childNodes ?? []).filter((n) => n instanceof FakeElement).indexOf(this);
      const top = 200 + 60 * notices() + 100 * index - main.scrollTop;
      return { top, bottom: top + 100 };
    };
    await dispatch(byClass(root, "rail-new")[0], "click");
    await type(byId(root, "new-task-text"), "fix the login redirect");
    await submitForm(root, byId(root, "new-task-text"));
    await dispatch(rows(root)[0], "click");
    main.scrollTop = 500;
    await dispatch(main, "scroll");
    assert.equal(notices(), 0);

    await held.answer();
    assert.equal(notices(), 1, "the notice shows over the conversation");
    assert.equal(main.scrollTop, 560, "scrolled by the notice's height, so the item stays put");
  });
});
