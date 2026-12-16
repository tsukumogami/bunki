// The end of each scroll area: the rail with its band, the home view and a
// conversation, read oldest first and newest first with its tool calls
// hidden and shown. The window itself never scrolls; each region under the
// top bar scrolls on its own and stops at its last item.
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
import type { ConversationOrder, ConversationOrderStore } from "../src/conversationOrder";
import type { RailView, RailViewStore } from "../src/railView";
import type { Item, TaskEntry } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const STYLES = "src/styles.css";
const sheet = readStylesheet(readFileSync(new URL(`../${STYLES}`, import.meta.url), "utf8"), STYLES) as CssNode[];

// A simple selector's parts: a tag, classes, attributes, and pseudo-classes
// or pseudo-elements, which the page's rules use only for states and for
// ::before and ::after, drawn as part of the element they belong to.
interface Compound {
  tag: string | null;
  classes: string[];
  attrs: string[];
}

interface Step {
  compound: Compound;
  // combinator joins this step to the one before it: " " for a descendant,
  // ">" for a child.
  combinator: " " | ">";
}

const COMPOUND = /^([a-z][a-z0-9]*)?((?:\.[a-zA-Z0-9_-]+|\[[a-z-]+\]|::?[a-z-]+(?:\([^)]*\))?)*)$/;

// parse reads one selector into steps, last step last. Anything outside the
// forms above throws, so a rule this test can't read fails it instead of
// being skipped.
function parse(selector: string): Step[] {
  const steps: Step[] = [];
  let combinator: " " | ">" = " ";
  for (const token of selector.replace(/\s*>\s*/g, " > ").trim().split(/\s+/)) {
    if (token === ">") {
      combinator = ">";
      continue;
    }
    const m = COMPOUND.exec(token);
    if (m === null || token === "") {
      throw new Error(`${STYLES}: the selector "${selector}" is outside what this test reads`);
    }
    const rest = m[2] ?? "";
    steps.push({
      compound: {
        tag: m[1] ?? null,
        classes: [...rest.matchAll(/\.([a-zA-Z0-9_-]+)/g)].map((c) => c[1] as string),
        attrs: [...rest.matchAll(/\[([a-z-]+)\]/g)].map((a) => a[1] as string),
      },
      combinator,
    });
    combinator = " ";
  }
  return steps;
}

function fits(e: FakeElement, c: Compound): boolean {
  return (c.tag === null || e.localName === c.tag) && c.classes.every((name) => e.hasClass(name)) && c.attrs.every((a) => e.hasAttribute(a));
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
  for (let p = parentElement(e); p !== null; p = parentElement(p)) {
    if (matches(p, steps, at - 1)) {
      return true;
    }
  }
  return false;
}

// rulesSetting lists the selectors of every rule that sets one of the
// properties to one of the values.
function rulesSetting(properties: string[], values: string[]): Step[][] {
  const found: Step[][] = [];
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

// Clipping boxes hold what's drawn inside them: a scroll region, or a box
// that hides what overflows it.
const CLIPPING = rulesSetting(["overflow", "overflow-x", "overflow-y"], ["auto", "scroll", "hidden", "clip"]);
// Positioned boxes are the ones an out-of-flow box is laid out against.
const POSITIONED = rulesSetting(["position"], ["relative", "absolute", "sticky", "fixed"]);
// Out-of-flow boxes are laid out against their nearest positioned ancestor.
// (A fixed box is laid out against the window by design and never adds to
// what the window scrolls.)
const OUT_OF_FLOW = rulesSetting(["position"], ["absolute"]);

const anyOf = (e: FakeElement, rules: Step[][]) => rules.some((steps) => matches(e, steps));

function describe(e: FakeElement): string {
  const cls = e.className.trim();
  return cls === "" ? `<${e.localName}>` : `<${e.localName} class="${cls}">`;
}

// escapes lists every out-of-flow box under region that a clipping box at or
// inside region doesn't hold, naming where it lands instead.
function escapes(region: FakeElement): string[] {
  const found: string[] = [];
  for (const e of elements(region)) {
    if (!anyOf(e, OUT_OF_FLOW)) {
      continue;
    }
    for (let p = parentElement(e); ; p = parentElement(p)) {
      if (p === null) {
        found.push(`${describe(e)} is laid out against the window`);
        break;
      }
      if (anyOf(p, POSITIONED)) {
        break;
      }
      if (anyOf(p, CLIPPING)) {
        found.push(`${describe(e)} is laid out past ${describe(p)}, which doesn't hold it`);
        break;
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
// fifth session waits on the person, so the band and the home view list
// entries too.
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
    out.push({ id: `b${i}`, kind: "burst", calls: 2, tools: ["Read", "Edit"] });
    out.push({ id: `r${i}`, kind: "permission", tool: "Bash", text: "go test ./...", outcome: "allowed", time: "2026-12-01T10:00:00Z" });
    out.push({ id: `c${i}`, kind: "closing", text: `Done with ${i}.` });
  }
  return out;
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
    return reply({ schema: "bunki.lineage/v1", workspace_root: WS, status: "ok", links: [] });
  }
  const m = /^\/api\/tasks\/([^/]+)\/conversation$/.exec(input);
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

async function withPage(t: TestContext, view: RailView, order: ConversationOrder, body: (root: FakeElement) => Promise<void>): Promise<void> {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const viewStore: RailViewStore = { get: () => view, set: () => {} };
  const orderStore: ConversationOrderStore = { get: () => order, set: () => {}, subscribe: () => () => {} };
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(<App fetchFn={fetchFn} viewStore={viewStore} orderStore={orderStore} />);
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
  test(`the rail, drawn as ${view === "tree" ? "a tree" : "one flat run"} with its band, stops at its last row`, async (t) => {
    await withPage(t, view, "oldest", async (root) => {
      const r = rail(root);
      assert.equal(elements(r).filter((e) => e.localName === "button" && e.hasClass("task")).length, SESSIONS, "every session has its row");
      assert.ok(
        elements(r).some((e) => e.hasClass("band")),
        "the band is drawn above the rows",
      );
      checkEnd(r, "the rail");
    });
  });
}

test("the home view stops at its last entry", async (t) => {
  await withPage(t, "tree", "oldest", async (root) => {
    const m = main(root);
    assert.ok(
      elements(m).some((e) => e.hasClass("home")),
      "the main area shows the home view",
    );
    checkEnd(m, "the home view");
  });
});

for (const order of ["oldest", "newest"] as const) {
  for (const tools of ["hidden", "shown"] as const) {
    test(`a conversation read ${order} first with its tool calls ${tools} stops at its last item`, async (t) => {
      await withPage(t, "tree", order, async (root) => {
        const rowFor = elements(rail(root)).find((e) => e.localName === "button" && e.hasClass("task") && e.textContent.includes("session 3"));
        await click(rowFor, "session 3's row");
        const m = main(root);
        const conversation = one(m, (e) => e.hasClass("conversation"), "conversation");
        assert.equal(conversation.hasClass("newest-first"), order === "newest", `the conversation reads ${order} first`);
        if (tools === "shown") {
          const control = elements(m).find((e) => e.localName === "button" && e.getAttribute("aria-pressed") === "false" && e.textContent.includes("Ctrl+O"));
          await click(control, "the tool-call control");
        }
        const bursts = elements(m).filter((e) => e.hasClass("burst"));
        assert.equal(bursts.length > 0, tools === "shown", `the tool calls are ${tools}`);
        checkEnd(m, `the conversation, ${order} first with tool calls ${tools}`);
        checkEnd(rail(root), "the rail beside the conversation");
      });
    });
  }
}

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
