// Covers one agent opened: what stands in its head, who asked it for what, its
// conversation, the line at the end, and the person's way there and back.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { AgentsList, AgentsTab } from "../src/AgentsTab";
import { AgentReads, type AgentsRead } from "../src/agents";
import { AgentsHere } from "../src/agentsHere";
import { AgentsShown } from "../src/agentsShown";
import type { Talk } from "../src/agentTalk";
import { AgentView, troubleWords, type OpenCall } from "../src/AgentView";
import type { Fetch } from "../src/api";
import type { AgentFact, AgentState, CallFact, Item } from "../src/types";
import { SidePane } from "../src/SidePane";
import { all, readMarkup, readSheet } from "./cascade";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
const { createRoot } = await import("react-dom/client");

const LONG = "check every reader of the import for a blank line in the middle of a file, and say which of them stop there";
const agent = (id: string, more: Partial<AgentFact> = {}): AgentFact => ({ id, name: id, call: `call-${id}`, state: "finished", ...more });
const list = (...agents: AgentFact[]): AgentsRead => ({ kind: "list", agents, more: 0 });
const running: CallFact = { id: "r", kind: "command", about: "Run the import tests", state: "running" };
const items: Item[] = [
  { id: "i1", kind: "message", text: "Two of them are safe." },
  { id: "i2", kind: "burst", calls: 1, tools: ["Bash"], list: [running] },
];
const talk = (more: Partial<Talk> = {}): Talk => ({ items, first: { kind: "known", text: "Check the readers." }, earlier: false, earlierState: "idle", trouble: null, ...more });
const reads = (t: Talk) => ({ watch: () => () => {}, get: () => t, loadEarlier: () => {}, again: () => Promise.resolve({ ok: false, items: [] }) });
const plain = (markup: string) => markup.replace(/<[^>]*>/g, " ").replaceAll("&#x27;", "'").replace(/\s+/g, " ").trim();
const view = (read: AgentsRead, t: Talk = talk(), more: { lost?: boolean; callsShown?: boolean } = {}) =>
  renderToStaticMarkup(<AgentView opened={{ id: "a" }} session="fix-report" read={read} talk={reads(t)} onBack={() => {}} {...more} />);
const last = (markup: string) => /<p class="agent-last">(.*?)<\/p>/.exec(markup)?.[1]?.replaceAll("&#x27;", "'");
const box = (markup: string) => plain(/<div class="asked">(.*?)<\/div>/.exec(markup)?.[1] ?? "");

test("a long name can be read whole: as its row's name in the list, and as the title of the agent opened", () => {
  const read = list(agent("a", { name: LONG }));
  const row = renderToStaticMarkup(<AgentsList read={read} session="fix-report" onOpen={() => {}} />);
  const button = /<button.*?<\/button>/.exec(row)?.[0] ?? "";
  assert.ok(!button.includes("aria-label"), "the row's text is its name");
  assert.ok(plain(button).startsWith(LONG));
  const title = /<h3[^>]*>.*?<\/h3>/.exec(view(read))?.[0] ?? "";
  assert.ok(title.includes(`title="${LONG}"`));
  assert.equal(plain(title), LONG);
});

test("each state has its word in the head and its line at the end", () => {
  const said = (["working", "finished", "failed", "stopped", "unknown"] as const).map((state: AgentState) => {
    const read = list(agent("a", { state }));
    const drawn = view(read);
    const shape = (m: string) => /<svg class="mark-shape".*?<\/svg>/.exec(m)?.[0] ?? "";
    assert.notEqual(shape(drawn), "");
    assert.equal(shape(drawn), shape(renderToStaticMarkup(<AgentsList read={read} session="fix-report" onOpen={() => {}} />)), "the list's shape");
    return [/<span class="agent-state">(.*?)<\/span>/.exec(drawn)?.[1]?.replace("&#x27;", "'"), last(drawn)];
  });
  assert.deepEqual(said, [
    ["Working", "Still working."],
    ["Finished", "This agent has finished. To follow up, write in the conversation."],
    ["Failed", "This agent failed. To follow up, write in the conversation."],
    ["Stopped", "This agent was stopped. To follow up, write in the conversation."],
    ["Can't tell", "bunki can't tell whether this agent is still at work. To follow up, write in the conversation."],
  ]);
});

test("a call with no end is at work only while the agent is Working, and no line above the last names it again", () => {
  const working = view(list(agent("a", { state: "working" })));
  assert.match(plain(working), /Run the import tests Running/);
  for (const drawn of [view(list(agent("a"))), view(list(agent("a", { state: "working" })), talk(), { lost: true })]) {
    assert.doesNotMatch(plain(drawn), /Running/);
  }
  assert.doesNotMatch(working, /working-line/);
  assert.match(plain(working), /Running Still working\.$/);
});

test("Asked by names the session or the agent that started it, and only what's known", () => {
  assert.equal(box(view(list(agent("a")))), "Asked by fix-report Check the readers.");
  assert.equal(box(view(list(agent("lead", { name: "Read the notes" }), agent("a", { parent: "lead" })))), "Asked by Read the notes Check the readers.");
  assert.equal(box(view(list(agent("a", { parent: "elsewhere" })))), "Check the readers.");
  assert.equal(box(view(list({ id: "a", name: "a" }))), "Check the readers.");
  assert.equal(box(view(list(agent("a")), talk({ first: { kind: "further" }, earlier: true }))), "Asked by fix-report This is further back than bunki has read.");
  assert.equal(box(view(list(agent("a")), talk({ first: { kind: "none" } }))), "Asked by fix-report");
});

test("a later ask stands where it came and never as the person's own message", () => {
  const drawn = view(list(agent("a")), talk({ items: [...items, { id: "i3", kind: "asked", text: "And <b>the</b> others." }, { id: "i4", kind: "closing", text: "Done." }] }));
  assert.match(plain(drawn), /Run the import tests .*Asked And &lt;b&gt;the&lt;\/b&gt; others\. The agent Done\./);
  assert.doesNotMatch(drawn, /class="prompt/);
  assert.doesNotMatch(drawn, /The session/);
});

test("what it ran can be hidden, and the last line stays", () => {
  const drawn = view(list(agent("a", { state: "working" })), talk(), { callsShown: false });
  assert.doesNotMatch(drawn, /class="call-rows"/);
  assert.equal(last(drawn), "Still working.");
});

test("Earlier messages shows only when the record holds more", () => {
  assert.doesNotMatch(view(list(agent("a"))), /Earlier messages/);
  assert.match(view(list(agent("a")), talk({ earlier: true })), /Earlier messages/);
  assert.match(plain(view(list(agent("a")), talk({ earlier: true, earlierState: "failed" }))), /Earlier messages can't be read\./);
});

test("a record is said to be gone only when the core says so, and a failed read says it couldn't be read", () => {
  const GONE = "This agent's record is no longer on this computer.";
  const UNREADABLE = "bunki couldn't read this agent's conversation.";
  const NOT_KNOWN = "bunki doesn't know this agent.";
  const has = list(agent("a"));
  assert.equal(troubleWords("unreadable", true, has, "a"), UNREADABLE);
  assert.equal(troubleWords("unreadable", false, has, "a"), UNREADABLE);
  assert.equal(troubleWords("nothing", true, has, "a"), GONE);
  assert.equal(troubleWords("nothing", false, has, "a"), "Nothing recorded yet.");
  assert.equal(troubleWords("gone", true, has, "a"), GONE);
  assert.equal(troubleWords("gone", true, { kind: "none" }, "a"), GONE);
  // The core answers the same for a session that left its list.
  assert.equal(troubleWords("gone", true, { kind: "unreadable" }, "a"), NOT_KNOWN);
  assert.equal(troubleWords("gone", true, { kind: "reading" }, "a"), NOT_KNOWN);
  assert.equal(troubleWords("gone", false, has, "a"), NOT_KNOWN);
  assert.equal(troubleWords("gone", false, has, "b"), "This agent is no longer in this session's list.");
  // What was read stays over the sentence.
  const drawn = view(has, talk({ trouble: "nothing" }));
  assert.match(plain(drawn), /Two of them are safe\./);
  assert.equal(last(drawn), GONE);
});

test("an agent that left the list says so, also while its conversation can still be read", () => {
  const LEFT = "This agent is no longer in this session's list.";
  for (const read of [list(agent("b")), { kind: "none" } as const]) {
    const drawn = view(read);
    assert.match(plain(drawn), /Two of them are safe\./);
    assert.equal(last(drawn), LEFT);
  }
  // A list that couldn't be read, or isn't yet, says nothing about who is in it.
  for (const read of [{ kind: "unreadable" }, { kind: "reading" }] as const) {
    assert.notEqual(last(view(read)), LEFT);
  }
  // What's wrong with its own record comes first.
  assert.equal(last(view(list(agent("b")), talk({ trouble: "unreadable" }))), "bunki couldn't read this agent's conversation.");
  // So does a lost connection: the list is then an old one.
  assert.equal(last(view(list(agent("b")), talk(), { lost: true })), last(view(list(agent("a")), talk(), { lost: true })));
});

test("a lost connection shows no state, and says so", () => {
  const drawn = view(list(agent("a", { state: "working" })), talk(), { lost: true });
  assert.doesNotMatch(drawn, /agent-state|mark-shape/);
  assert.equal(last(drawn), "The connection is lost, so this agent can't be read.");
});

// onThePage draws the tab in a part that scrolls, with a focus that moves.
async function onThePage(t: TestContext, agents: AgentFact[], held: Talk = talk(), calls: { open?: string; onOpen?: OpenCall } = {}) {
  const doc = dom.document;
  const own = Object.getOwnPropertyDescriptor(FakeElement.prototype, "focus") as PropertyDescriptor;
  Object.defineProperty(FakeElement.prototype, "focus", {
    configurable: true,
    value(this: FakeElement) {
      doc.activeElement = this;
      this.dispatchEvent(new FakeEvent("focusin"));
    },
  });
  Object.defineProperty(FakeElement.prototype, "parentElement", {
    configurable: true,
    get(this: FakeElement) {
      return this.parentNode instanceof FakeElement ? this.parentNode : null;
    },
  });
  const pane = doc.createElement("div");
  doc.body.appendChild(pane);
  Reflect.set(globalThis, "getComputedStyle", (e: FakeElement) => ({ overflowY: e === pane ? "auto" : "visible" }));
  const root = createRoot(pane as unknown as HTMLElement);
  t.after(() => {
    act(() => root.unmount());
    pane.remove();
    doc.activeElement = doc.body;
    Object.defineProperty(FakeElement.prototype, "focus", own);
    Reflect.deleteProperty(FakeElement.prototype, "parentElement");
    Reflect.deleteProperty(globalThis, "getComputedStyle");
  });
  let answer = agents;
  const fetchFn = (() =>
    Promise.resolve(new Response(JSON.stringify({ schema: "bunki.agents/v1", task: { id: "one", name: "one" }, status: "read", agents: answer })))) as unknown as Fetch;
  let changed = () => {};
  let hidden = false;
  const listReads = new AgentReads(fetchFn, () => {}, {
    hidden: () => hidden,
    onChange: (fn) => {
      changed = fn;
      return () => {};
    },
  });
  const shown = new AgentsShown();
  // An agent's conversation can change while it shows.
  const changing = (at: Talk) => {
    let told = () => {};
    return { ...reads(at), get: () => at, watch: (fn: () => void) => ((told = fn), () => {}), change: (to: Talk) => ((at = to), told()) };
  };
  let its = changing(held);
  const talkOf = () => its;
  const show = () =>
    act(async () => {
      root.render(
        <AgentsHere value={{ session: { id: "one", name: "one" }, reads: listReads, talkOf, shown, lost: false }}>
          <AgentsTab {...calls} />
        </AgentsHere>,
      );
      for (let i = 0; i < 5; i++) {
        await new Promise<void>((resolve) => setImmediate(resolve));
      }
    });
  const button = (says: string) =>
    elements(pane).find((e) => e.localName === "button" && (e.getAttribute("aria-label") ?? e.textContent).startsWith(says)) as FakeElement;
  const press = (e: FakeElement) => act(() => void e.dispatchEvent(new FakeEvent("click")));
  // reread has the list read again, as when the window is seen again.
  const reread = (now: AgentFact[]) =>
    act(async () => {
      answer = now;
      for (hidden of [true, false]) {
        changed();
      }
      for (let i = 0; i < 5; i++) {
        await new Promise<void>((resolve) => setImmediate(resolve));
      }
    });
  return { pane, reread, show, hide: () => act(() => root.render(null)), wrote: (now: Talk) => (its = changing(now)), arrives: (now: Talk) => act(() => its.change(now)), its: () => its, shown, button, press, focus: () => doc.activeElement };
}

test("opening an agent takes the focus to All agents, and going back brings it to the row, at the place the list was", async (t) => {
  const { pane, show, shown, button, press, focus } = await onThePage(t, [agent("a"), agent("b")]);
  await show();
  pane.scrollTop = 120;
  pane.dispatchEvent(new FakeEvent("scroll"));
  act(() => button("b").focus());
  press(button("b"));
  assert.equal(shown.get("one")?.id, "b");
  assert.ok(shown.shows("one", "b"));
  assert.ok(focus() === button("All agents"));
  assert.ok(button("a Finished") === undefined, "the list gives its place");
  pane.scrollTop = 900;
  pane.dispatchEvent(new FakeEvent("scroll"));
  press(button("All agents"));
  assert.equal(shown.get("one"), null);
  assert.ok(!shown.shows("one", "b"));
  assert.ok(focus() === button("b"));
  assert.equal(pane.scrollTop, 120);
});

test("an agent that shows again takes no focus, and one pressed for elsewhere does", async (t) => {
  const { show, shown, button, focus } = await onThePage(t, [agent("a"), agent("b")]);
  shown.open("one", "a");
  shown.takePress(shown.get("one")!);
  await show();
  assert.ok(focus() === dom.document.body);
  act(() => shown.open("one", "b"));
  assert.ok(focus() === button("All agents"));
  act(() => dom.document.body.focus());
  act(() => shown.open("one", "b"));
  assert.ok(focus() === button("All agents"), "a second press on the same agent");
});

test("going back brings the agent's row into view", async (t) => {
  const { reread, show, shown, button, press } = await onThePage(t, [agent("a"), agent("b")]);
  const brought: string[] = [];
  Reflect.set(FakeElement.prototype, "scrollIntoView", function (this: FakeElement, how: { block: string }) {
    brought.push(`${this.textContent.split(" ")[0]} ${how.block}`);
  });
  t.after(() => Reflect.deleteProperty(FakeElement.prototype, "scrollIntoView"));
  shown.open("one", "b");
  await show();
  assert.deepEqual(brought, []);
  press(button("All agents"));
  assert.deepEqual(brought, ["b nearest"]);
  // The row goes and is back later: that's not the person going back.
  await reread([agent("a")]);
  await reread([agent("a"), agent("b")]);
  assert.deepEqual(brought, ["b nearest"]);
});

test("a row that wasn't there on going back isn't scrolled to later, once the person has moved on", async (t) => {
  const { pane, reread, show, shown, button, press, focus } = await onThePage(t, [agent("a"), agent("b")]);
  const brought: string[] = [];
  Reflect.set(FakeElement.prototype, "scrollIntoView", function (this: FakeElement) {
    brought.push(this.textContent.split(" ")[0] ?? "");
  });
  t.after(() => Reflect.deleteProperty(FakeElement.prototype, "scrollIntoView"));
  shown.open("one", "b");
  await show();
  await reread([agent("a")]);
  press(button("All agents"));
  const box = elements(pane).find((e) => e.hasClass("agents")) as FakeElement;
  assert.ok(focus() === box, "the list's box has the focus while the row isn't there");
  dom.document.activeElement = dom.document.body;
  act(() => void box.dispatchEvent(new FakeEvent("focusout")));
  act(() => button("a").focus());
  await reread([agent("a"), agent("b")]);
  assert.ok(focus() === button("a"), "the row that's back doesn't take it");
  await reread([]);
  await reread([agent("a"), agent("b")]);
  assert.ok(focus() === button("a"));
  assert.deepEqual(brought, []);
  // They leave the list, and then the row they were on goes and comes back.
  const other = dom.document.createElement("button");
  dom.document.body.appendChild(other);
  t.after(() => other.remove());
  dom.document.activeElement = dom.document.body;
  act(() => void button("a").dispatchEvent(new FakeEvent("focusout")));
  act(() => other.focus());
  await reread([agent("b")]);
  assert.ok(focus() === other);
  await reread([agent("a"), agent("b")]);
  assert.ok(focus() === other);
});

test("a second press on the opened agent keeps who asked it, also while the list can't be read", () => {
  const shown = new AgentsShown();
  shown.open("one", "a", "read the notes");
  shown.get("one")!.starter = { kind: "session" };
  shown.open("one", "a");
  assert.deepEqual(shown.get("one"), { id: "a", name: "read the notes", starter: { kind: "session" }, unfolded: new Set() });
  shown.open("one", "b");
  assert.deepEqual(shown.get("one"), { id: "b", unfolded: new Set() });
});

test("while the list is being read an opened agent has its name and starter, and no state", () => {
  const opened = { id: "a" };
  const draw = (read: AgentsRead) =>
    renderToStaticMarkup(<AgentView opened={opened} session="fix-report" read={read} talk={reads(talk())} onBack={() => {}} />);
  draw({ kind: "list", more: 0, agents: [agent("a", { name: "read the notes", state: "working" })] });
  const reading = draw({ kind: "reading" });
  assert.match(reading, />read the notes</);
  assert.match(reading, /Asked by fix-report/);
  assert.doesNotMatch(plain(reading), /can't tell/i);
  assert.doesNotMatch(reading, /agent-state/);
  assert.match(plain(reading), /Run the import tests Running/, "a call at work isn't said to have ended");
  assert.match(reading, /Reading this session&#x27;s agents\./);
  assert.match(draw({ kind: "unreadable" }), /Can&#x27;t tell/);
});

test("what an agent was asked is 14 pixels beside the conversation and 15 in its place, and another size is found in both", () => {
  const css = readFileSync("src/styles.css", "utf8");
  const later = talk({ items: [...items, { id: "i3", kind: "asked", text: "And the others." }] });
  const opened = <AgentView opened={{ id: "a" }} session="fix-report" read={list(agent("a"))} talk={reads(later)} onBack={() => {}} />;
  // sizes are those of the first ask and of a later one, and of every part of them.
  const sizes = (over: boolean, planted = "") => {
    const sheet = readSheet(css + planted, "src/styles.css");
    const page = readMarkup(
      renderToStaticMarkup(
        <body>
          <div className="layout">
            <SidePane tabs={[{ name: "agents", label: "Agents", draw: () => opened }]} session="one" over={over} onSize={() => {}} />
          </div>
        </body>,
      ),
    );
    const asked = all(page).filter((e) => {
      let p: typeof e | null = e;
      while (p !== null && !p.classes.has("asked-text")) {
        p = p.parent;
      }
      return p !== null;
    });
    assert.ok(asked.filter((e) => e.classes.has("asked-text")).length === 2);
    return [...new Set(asked.map((e) => `${sheet.inherited(e, "font-size")} ${sheet.inherited(e, "line-height")}`))];
  };
  const size = (name: string) => `var(--t-${name}) var(--lh-${name})`;
  assert.deepEqual(sizes(false), [size("row")]);
  assert.deepEqual(sizes(true), [size("talk")]);
  const plant = (selector: string, name: string) => `\n${selector} {\n  font-size: var(--t-${name});\n  line-height: var(--lh-${name});\n}`;
  assert.notDeepEqual(sizes(false, plant(".asked-text", "talk")), [size("row")]);
  assert.notDeepEqual(sizes(true, plant(".pane.over .asked-text", "row")), [size("talk")]);
});

test("a call of an opened agent opens with its row, the agent and what reads its conversation, and shows as open", async (t) => {
  const pressed: Parameters<OpenCall>[] = [];
  const page = await onThePage(t, [agent("a", { state: "working" })], talk(), { open: "r", onOpen: (...p) => void pressed.push(p) });
  page.shown.open("one", "a");
  await page.show();
  const row = page.button("Run the import tests");
  assert.equal(row.getAttribute("aria-current"), "true");
  page.press(row);
  assert.equal(pressed.length, 1);
  assert.deepEqual(pressed[0]?.slice(0, 2), [{ kind: "command", ids: ["r"] }, "a"]);
  assert.ok(pressed[0]?.[2] === page.its());
  assert.equal(page.shown.get("one")?.id, "a", "the agent stays opened");
});

test("without onOpen a call of an opened agent can't be pressed", async (t) => {
  const page = await onThePage(t, [agent("a")]);
  page.shown.open("one", "a");
  await page.show();
  assert.ok(page.button("Run the import tests") === undefined);
});

test("a call that started an agent the page can't match opens the list of agents", async (t) => {
  const pressed: unknown[] = [];
  const started: CallFact = { id: "s", kind: "agent", about: "look further", state: "running" };
  const held = talk({ items: [{ id: "i1", kind: "burst", calls: 1, tools: ["Agent"], list: [started] }] });
  const page = await onThePage(t, [agent("a"), agent("b")], held, { onOpen: (...p) => void pressed.push(p) });
  page.shown.open("one", "a");
  await page.show();
  page.press(page.button("look further"));
  assert.equal(page.shown.get("one"), null);
  assert.ok(page.focus() === page.button("a "), "the focus is on the agent it was pressed in");
  assert.deepEqual(pressed, []);
});

test("a run of calls that was unfolded is so again when the agent shows again, also once it has more calls", async (t) => {
  // Only the calls from the from-th on are told of.
  const run = (n: number, from = 0) =>
    talk({ items: [{ id: "i1", kind: "burst", calls: n, more: from, tools: ["Bash"], list: upTo(n).slice(from).map((i) => ({ id: `c${i}`, kind: "command", about: `Step ${i}`, state: "done" })) }] });
  const page = await onThePage(t, [agent("a"), agent("b")], run(9));
  const rows = () => elements(page.pane).filter((e) => e.hasClass("call-row") && e.textContent.startsWith("Step")).length;
  page.shown.open("one", "a");
  await page.show();
  const folded = rows();
  assert.ok(folded < 9);
  page.press(page.button("Show"));
  assert.equal(rows(), 9);
  page.hide();
  page.wrote(run(10));
  await page.show();
  assert.equal(rows(), 10);
  page.arrives(run(22, 8));
  page.hide();
  page.wrote(run(32, 18));
  await page.show();
  assert.equal(rows(), 14);
  page.press(page.button("Hide"));
  page.hide();
  await page.show();
  assert.equal(rows(), folded);
  page.press(page.button("Show"));
  act(() => page.shown.open("one", "b"));
  assert.equal(rows(), folded, "another agent's are folded");
});

test("an agent whose line was hidden after it came back stays where it is as more arrives", async (t) => {
  const held = (...ids: number[]) => talk({ items: [{ id: "i1", kind: "burst", calls: 1, tools: ["Bash"], list: [{ id: "c1", kind: "command", about: "Look", state: "done" }] }, ...said(...ids).items!] });
  const page = await onThePage(t, [agent("a")], held(...upTo(8)));
  const { pane } = page;
  laidOut(t, pane);
  page.shown.open("one", "a");
  await page.show();
  pane.scrollTop = 30;
  act(() => void pane.dispatchEvent(new FakeEvent("scroll")));
  page.hide();
  pane.scrollTop = 0;
  await page.show();
  assert.equal(pane.scrollTop, 30);
  act(() => page.shown.setRanShown(false));
  const at = pane.scrollTop;
  assert.ok(at < 300);
  page.arrives(held(...upTo(9)));
  assert.equal(pane.scrollTop, at);
});

// laidOut has every item 100 pixels high at its place in pane, which shows 300 of
// them and scrolls. width is the items' width, and high how high they are then.
function laidOut(t: TestContext, pane: FakeElement) {
  const size = { width: 400, high: 100 };
  const items = () => elements(pane).filter((e) => e.getAttribute("data-item") !== null);
  const own = ["scrollHeight", "clientHeight", "clientWidth"] as const;
  Object.defineProperties(pane, {
    scrollHeight: { configurable: true, get: () => items().length * size.high },
    clientHeight: { configurable: true, value: 300 },
    clientWidth: { configurable: true, get: () => size.width },
  });
  Reflect.set(FakeElement.prototype, "getBoundingClientRect", function (this: FakeElement) {
    const at = items().findIndex((e) => e === this);
    const top = at < 0 ? 0 : at * size.high - pane.scrollTop;
    const height = at < 0 ? 300 : size.high;
    return { top, bottom: top + height, left: 0, right: size.width, width: size.width, height };
  });
  t.after(() => {
    Reflect.deleteProperty(FakeElement.prototype, "getBoundingClientRect");
    own.forEach((name) => Reflect.deleteProperty(pane, name));
  });
  return size;
}

const said = (...ids: number[]): Talk => talk({ items: ids.map((i) => ({ id: `n${i}`, kind: "message", text: `Note ${i}.` })) });
const upTo = (n: number) => Array.from({ length: n }, (_, i) => i);

test("an agent that shows again stands at the line that was being read, also once it has written more", async (t) => {
  const page = await onThePage(t, [agent("a")], said(...upTo(10)));
  const { pane } = page;
  const size = laidOut(t, pane);
  const scroll = (to: number) => {
    pane.scrollTop = to;
    act(() => void pane.dispatchEvent(new FakeEvent("scroll")));
  };
  const away = () => {
    page.hide();
    pane.scrollTop = 0;
  };
  page.shown.open("one", "a");
  await page.show();
  assert.equal(pane.scrollTop, 700, "it opens at the end");
  scroll(430);
  away();
  page.wrote(said(...upTo(14)));
  await page.show();
  assert.equal(pane.scrollTop, 430);
  // Earlier messages came in front.
  away();
  page.wrote(said(20, 21, ...upTo(14)));
  await page.show();
  assert.equal(pane.scrollTop, 630);
  // The pane is narrower now, so every item is twice as high.
  away();
  Object.assign(size, { width: 200, high: 200 });
  await page.show();
  assert.equal(pane.scrollTop, 1260);
  // The item is gone.
  away();
  page.wrote(said(5, 6, 7, 8));
  await page.show();
  assert.equal(pane.scrollTop, 500);
  // It's gone only at the first read after: what was held showed first.
  scroll(30);
  away();
  await page.show();
  assert.equal(pane.scrollTop, 30);
  page.arrives(said(7, 8, 9));
  assert.equal(pane.scrollTop, 300);
  // The person has gone on to another item before that read, so that one stays.
  page.arrives(said(5, 6, 7, 8, 9));
  scroll(30);
  away();
  await page.show();
  assert.equal(pane.scrollTop, 30);
  scroll(430);
  page.arrives(said(6, 7, 8, 9));
  assert.equal(pane.scrollTop, 230);
  page.arrives(said(5, 6, 7, 8));
  scroll(500);
  // At the end it follows what arrives meanwhile.
  away();
  page.wrote(said(5, 6, 7, 8, 9));
  await page.show();
  assert.equal(pane.scrollTop, 700);
});
