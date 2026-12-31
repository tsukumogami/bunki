// The end of each scroll area: the rail with its count, Overview and a
// conversation with its tool calls hidden and shown. The window itself never
// scrolls; each region under the top bar scrolls on its own and stops at its
// last item.
//
// A box the stylesheet takes out of the flow (position: absolute) is laid
// out against its nearest positioned ancestor. When none sits between it and
// the scroll region it's drawn in, the region's overflow doesn't hold it: it
// lands on the window, and the window grows by as much as the region's
// content, so a scroll that reaches the region's end runs on until the
// window shows nothing. That is #119, from the rail's hidden mark words.
//
// The fake DOM lays nothing out (see dom.ts), so these tests read the
// stylesheet the way a browser would apply it to the page each case draws,
// and check every out-of-flow box has a positioned ancestor at or inside
// each region that clips it.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { readStylesheet, type CssNode } from "../scripts/css.mjs";
import type { Fetch } from "../src/api";
import { App } from "../src/App";
import { ran } from "./calls";
import { withNeeds } from "./needsfake";
import type { RailView, RailViewStore } from "../src/railView";
import type { Item, TaskEntry } from "../src/types";
import { HIDE_TOOLS } from "../src/MoreMenu";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { chooseIn } from "./menu";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const STYLES = "src/styles.css";
const sheet = readStylesheet(readFileSync(new URL(`../${STYLES}`, import.meta.url), "utf8"), STYLES) as CssNode[];

// A simple selector's parts: a tag and classes. The page's rules that set
// position or overflow use nothing else but :has() of one class, joined by
// descendant, child and later-sibling combinators, with ::before or ::after on
// the last part.
interface Compound {
  tag: string | null;
  classes: string[];
  // has is a class of something the element has to hold, at any depth.
  has: string | null;
}

interface Step {
  compound: Compound;
  // combinator joins this step to the one before it: " " for a descendant,
  // ">" for a child, "~" for a later sibling.
  combinator: " " | ">" | "~";
}

// A Rule is one selector. generated says it draws a ::before or ::after box,
// which is a child of the element the steps match, so the element itself is
// the first box that box can be laid out against.
interface Rule {
  steps: Step[];
  generated: boolean;
}

const COMPOUND = /^([a-z][a-z0-9]*)?((?:\.[a-zA-Z0-9_-]+)*)(?::has\(\.([a-zA-Z0-9_-]+)\))?(::before|::after)?$/;

// parse reads one selector. Anything outside the forms above throws, so a
// rule this test can't read fails it instead of being skipped.
function parse(selector: string): Rule {
  const steps: Step[] = [];
  let combinator: Step["combinator"] = " ";
  let generated = false;
  const tokens = selector.replace(/\s*([>~])\s*/g, " $1 ").trim().split(/\s+/);
  tokens.forEach((token, i) => {
    if (token === ">" || token === "~") {
      combinator = token;
      return;
    }
    const m = COMPOUND.exec(token);
    if (m === null || token === "" || (m[4] !== undefined && i !== tokens.length - 1)) {
      throw new Error(`${STYLES}: the selector "${selector}" is outside what this test reads`);
    }
    generated = m[4] !== undefined;
    steps.push({
      compound: { tag: m[1] ?? null, classes: [...(m[2] ?? "").matchAll(/\.([a-zA-Z0-9_-]+)/g)].map((c) => c[1] as string), has: m[3] ?? null },
      combinator,
    });
    combinator = " ";
  });
  return { steps, generated };
}

function fits(e: FakeElement, c: Compound): boolean {
  const { has } = c;
  return (
    (c.tag === null || e.localName === c.tag) &&
    c.classes.every((name) => e.hasClass(name)) &&
    (has === null || elements(e).some((inside) => inside !== e && inside.hasClass(has)))
  );
}

function parentElement(e: FakeElement): FakeElement | null {
  const p = e.parentNode;
  return p instanceof FakeElement ? p : null;
}

function matches(e: FakeElement, steps: Step[], at = steps.length - 1): boolean {
  const step = steps[at] as Step;
  if (!fits(e, step.compound)) {
    return false;
  }
  if (at === 0) {
    return true;
  }
  if (step.combinator === ">") {
    const p = parentElement(e);
    return p !== null && matches(p, steps, at - 1);
  }
  if (step.combinator === "~") {
    const siblings = parentElement(e)?.childNodes ?? [];
    return siblings.slice(0, siblings.indexOf(e)).some((s) => s instanceof FakeElement && matches(s, steps, at - 1));
  }
  for (let p = parentElement(e); p !== null; p = parentElement(p)) {
    if (matches(p, steps, at - 1)) {
      return true;
    }
  }
  return false;
}

// rulesSetting lists every selector of every rule that sets one of the
// properties to one of the values.
function rulesSetting(properties: string[], values: string[]): Rule[] {
  const found: Rule[] = [];
  for (const node of sheet) {
    if (node.type !== "rule") {
      continue;
    }
    const hit = node.declarations.some((d) => properties.includes(d.property) && values.some((v) => d.value.split(" ").includes(v)));
    if (hit) {
      found.push(...node.selectors.map(parse));
    }
  }
  return found;
}

// The value lists name every value that has the effect, not only the ones
// the stylesheet uses today, so a rule added with another one is still read.
// Clipping boxes hold what's drawn inside them: a scroll region, or a box
// that hides what overflows it.
const CLIPPING = rulesSetting(["overflow", "overflow-x", "overflow-y"], ["auto", "scroll", "hidden", "clip"]);
// Positioned boxes are the ones an out-of-flow box is laid out against.
const POSITIONED = rulesSetting(["position"], ["relative", "absolute", "sticky", "fixed"]);
// Out-of-flow boxes are laid out against their nearest positioned ancestor.
// (A fixed box is laid out against the window by design and never adds to
// what the window scrolls.)
const OUT_OF_FLOW = rulesSetting(["position"], ["absolute"]);

const anyOf = (e: FakeElement, rules: Rule[]) => rules.some((r) => !r.generated && matches(e, r.steps));

function describe(e: FakeElement, generated: boolean): string {
  const cls = e.className.trim();
  const tag = cls === "" ? `<${e.localName}>` : `<${e.localName} class="${cls}">`;
  return generated ? `a box drawn before or after ${tag}` : tag;
}

// escapes lists every out-of-flow box under region that a clipping box at or
// inside region doesn't hold, naming where it lands instead.
function escapes(region: FakeElement): string[] {
  const found: string[] = [];
  for (const e of elements(region)) {
    for (const rule of OUT_OF_FLOW) {
      if (!matches(e, rule.steps)) {
        continue;
      }
      // A ::before or ::after box sits inside e, so the walk starts at e.
      for (let p = rule.generated ? e : parentElement(e); ; p = parentElement(p)) {
        if (p === null) {
          found.push(`${describe(e, rule.generated)} is laid out against the window`);
          break;
        }
        if (anyOf(p, POSITIONED)) {
          break;
        }
        if (anyOf(p, CLIPPING)) {
          found.push(`${describe(e, rule.generated)} is laid out past ${describe(p, false)}, which doesn't hold it`);
          break;
        }
      }
    }
  }
  return found;
}

// checkEnd checks that region scrolls on its own and that everything drawn in
// it stays inside it, so its scroll stops at its last item.
function checkEnd(region: FakeElement, what: string): void {
  assert.ok(anyOf(region, CLIPPING), `${what} is a region of its own that scrolls`);
  assert.ok(elements(region).length > 1, `${what} draws something`);
  const found = escapes(region);
  assert.deepEqual(
    found,
    [],
    `${what}: a box drawn in it isn't held by it, so the window grows by the area's content and scrolls on until it shows nothing; a scroll area stops at its last item`,
  );
}

const WS = "/work/ws";
const HOUR = 60 * 60 * 1000;
// SESSIONS is more rows than any window shows, so the rail scrolls; every
// fifth session waits on the person, so the count has a number and Overview a
// group for them.
const SESSIONS = 60;

function sessions(): TaskEntry[] {
  return Array.from({ length: SESSIONS }, (_, i) => ({
    id: `s${i + 1}`,
    name: `session ${i + 1}`,
    created: new Date(Date.now() - (i + 1) * HOUR).toISOString(),
    agent: "claude",
    workspace_root: WS,
    mark: i % 5 === 0 ? "your_turn" : i % 5 === 1 ? "waiting" : "working",
  }));
}

// items is a conversation longer than any window: prompts, tool calls, a
// permission line and closing messages, so hiding or showing the tool calls
// changes what's drawn.
function items(): Item[] {
  const out: Item[] = [];
  for (let i = 1; i <= 40; i++) {
    out.push({ id: `p${i}`, kind: "prompt", text: `Prompt ${i}.`, request: true });
    out.push(ran(`b${i}`, "Read", "Edit"));
    out.push({ id: `r${i}`, kind: "permission", tool: "Bash", text: "go test ./...", outcome: "allowed", time: "2026-12-01T10:00:00Z" });
    out.push({ id: `c${i}`, kind: "closing", text: `Done with ${i}.` });
  }
  return out;
}

// HISTORY_SESSION's running workflow has a step history longer than the pane
// shows, so the pane's content scrolls beside the conversation.
const HISTORY_SESSION = "s5";
const HISTORY_LENGTH = 300;

function steps(id: string): unknown {
  if (id !== HISTORY_SESSION) {
    return { schema: "bunki.steps/v1", task_id: id, status: "none" };
  }
  const history = Array.from({ length: HISTORY_LENGTH }, (_, i) => ({
    state: i === HISTORY_LENGTH - 1 ? "implement" : `step_${i % 7}`,
    entered_at: new Date(Date.UTC(2026, 11, 16, 10, 0, i)).toISOString(),
  }));
  const last = history[history.length - 1]?.entered_at ?? "";
  return { schema: "bunki.steps/v1", task_id: id, status: "running", runs: [{ id: "work-on-125", state: "implement", last_activity: last, history }] };
}

function reply(body: unknown): Response {
  return new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });
}

const fetchFn: Fetch = async (input) => {
  if (input === "/api/tasks") {
    return reply({ schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: sessions() });
  }
  if (input === "/api/workspaces") {
    return reply({ schema: "bunki.workspaces/v1", state: "ready", workspaces: [{ name: "ws", root: WS, skills: true }] });
  }
  if (input === "/api/run-as") {
    return reply({ schema: "bunki.run-as/v1", options: [] });
  }
  if (input === "/api/makes") {
    return reply({ schema: "bunki.makes/v1", current: null, last: null, records: [] });
  }
  if (input.startsWith("/api/lineage?root=")) {
    // Sessions 2 to 4 are session 1's children, so the tree draws its
    // branch lines, the ::before and ::after boxes of .task-children rows.
    const links = ["s2", "s3", "s4"].map((id) => ({ id, parent: "s1" }));
    return reply({ schema: "bunki.lineage/v1", workspace_root: WS, status: "ok", links });
  }
  const s = /^\/api\/tasks\/([^/]+)\/steps$/.exec(input);
  if (s !== null && s[1] !== undefined) {
    return reply(steps(decodeURIComponent(s[1])));
  }
  if (input.endsWith("/agents")) {
    const agents = [{ id: "a1", name: "one", state: "working" }, { id: "a2", name: "two", parent: "a1", state: "finished" }];
    return reply({ schema: "bunki.agents/v1", task: { id: "s", name: "s" }, status: "read", agents });
  }
  const m = /^\/api\/tasks\/([^/]+)\/conversation(?:\?questions=1)?$/.exec(input);
  if (m !== null && m[1] !== undefined) {
    const id = decodeURIComponent(m[1]);
    return reply({ schema: "bunki.conversation/v1", task: { id, name: id }, status: "ok", items: items() });
  }
  return new Response("{}", { status: 404 });
};

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

async function click(el: FakeElement | undefined, what: string): Promise<void> {
  assert.ok(el, `${what} is there`);
  await act(async () => {
    el.dispatchEvent(new FakeEvent("click"));
  });
  await settle();
}

function one(root: FakeElement, pick: (e: FakeElement) => boolean, what: string): FakeElement {
  const found = elements(root).filter(pick);
  assert.equal(found.length, 1, `one ${what}`);
  return found[0] as FakeElement;
}

const rail = (root: FakeElement) => one(root, (e) => e.localName === "aside" && e.hasClass("tasks"), "rail");
const main = (root: FakeElement) => one(root, (e) => e.localName === "main", "main area");

async function withPage(t: TestContext, view: RailView, body: (root: FakeElement) => Promise<void>): Promise<void> {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const viewStore: RailViewStore = { get: () => view, set: () => {} };
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(<App fetchFn={withNeeds(fetchFn)} viewStore={viewStore} />);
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

for (const view of ["tree", "flat"] as const) {
  test(`the rail, drawn as ${view === "tree" ? "a tree" : "one flat run"} with the count over it, stops at its last row`, async (t) => {
    await withPage(t, view, async (root) => {
      const r = rail(root);
      assert.equal(elements(r).filter((e) => e.localName === "button" && e.hasClass("task")).length, SESSIONS, "every session has its row");
      assert.ok(
        elements(r).some((e) => e.hasClass("rail-waiting")),
        "the count is drawn above the rows",
      );
      if (view === "tree") {
        assert.ok(
          elements(r).some((e) => e.localName === "li" && parentElement(e)?.hasClass("task-children") === true),
          "the tree draws a session's children under it",
        );
      }
      checkEnd(r, "the rail");
    });
  });
}

test("Overview stops at its last entry", async (t) => {
  await withPage(t, "tree", async (root) => {
    const m = main(root);
    assert.ok(
      elements(m).some((e) => e.hasClass("overview")),
      "the main area shows Overview",
    );
    checkEnd(m, "Overview");
  });
});

for (const tools of ["hidden", "shown"] as const) {
  test(`a conversation with its tool calls ${tools} stops at its last item`, async (t) => {
    await withPage(t, "tree", async (root) => {
      const rowFor = elements(rail(root)).find((e) => e.localName === "button" && e.hasClass("task") && e.textContent.includes("session 3"));
      await click(rowFor, "session 3's row");
      const m = main(root);
      one(m, (e) => e.hasClass("conversation"), "conversation");
      if (tools === "hidden") {
        await chooseIn(m, HIDE_TOOLS, (el) => click(el, "the menu's tool calls"));
      }
      const bursts = elements(m).filter((e) => e.hasClass("burst"));
      assert.equal(bursts.length > 0, tools === "shown", `the tool calls are ${tools}`);
      checkEnd(m, `the conversation with tool calls ${tools}`);
      checkEnd(rail(root), "the rail beside the conversation");
    });
  });
}

test("a pane with a long step history stops at its last step, and the conversation beside it at its last item", async (t) => {
  await withPage(t, "tree", async (root) => {
    const rowFor = elements(rail(root)).find((e) => e.localName === "button" && e.hasClass("task") && e.textContent.includes("session 5"));
    await click(rowFor, "session 5's row");
    const agents = one(root, (e) => e.hasClass("pane-body"), "pane's content");
    assert.equal(elements(agents).filter((e) => e.hasClass("agent-row")).length, 2, "every agent is drawn");
    checkEnd(agents, "the agents");
    assert.ok(anyOf(one(agents, (e) => e.hasClass("agent-step"), "agent's step"), POSITIONED), "an agent's line stands at its own step");
    await click(elements(agents).find((e) => e.hasClass("agent-row")), "an agent");
    one(root, (e) => e.hasClass("agent-head"), "agent's head");
    checkEnd(one(root, (e) => e.hasClass("pane-body"), "pane's content"), "the opened agent");
    await click(elements(root).find((e) => e.hasClass("pane-tab") && e.textContent === "Steps"), "the Steps tab");
    const m = main(root);
    const list = one(root, (e) => e.hasClass("pane-body"), "pane's content");
    assert.equal(
      elements(list).filter((e) => e.hasClass("step-row")).length,
      HISTORY_LENGTH,
      "every entry is drawn",
    );
    checkEnd(list, "the step history");
    checkEnd(m, "the conversation beside a long step history");
    checkEnd(rail(root), "the rail beside the conversation");
  });
});

test("a hidden mark word with no positioned box above it is caught", () => {
  // A compact mark in a plain div: nothing above the word is positioned or
  // clips, so it's laid out against the window.
  const plain = dom.document.createElement("div");
  const mark = dom.document.createElement("span");
  mark.setAttribute("class", "mark compact");
  const word = dom.document.createElement("span");
  word.setAttribute("class", "mark-word");
  mark.appendChild(word);
  plain.appendChild(mark);
  assert.deepEqual(escapes(plain), ['<span class="mark-word"> is laid out against the window']);
});
