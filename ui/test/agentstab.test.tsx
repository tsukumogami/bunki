// Covers the list of a session's agents as it's drawn and heard, the sentence
// that takes its place, and the person's place in it when it goes and comes back.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { AgentsList, AgentsTab } from "../src/AgentsTab";
import { AgentReads, type AgentsRead } from "../src/agents";
import { agentsPath, type Fetch } from "../src/api";
import { AgentsHere } from "../src/agentsHere";
import { AgentsShown } from "../src/agentsShown";
import type { AgentFact, AgentState } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
const { createRoot } = await import("react-dom/client");

const agent = (id: string, more: Partial<AgentFact> = {}): AgentFact => ({ id, name: id, call: `call-${id}`, state: "finished", ...more });
const list = (agents: AgentFact[], more = 0): AgentsRead => ({ kind: "list", agents, more });
const noTalk = () => {
  throw new Error("no agent is opened here");
};
const html = (read: AgentsRead, lost = false) => renderToStaticMarkup(<AgentsList read={read} session="fix-report" lost={lost} onOpen={() => {}} />);
const heard = (markup: string) => [...markup.matchAll(/<li>(.*?)<\/li>/g)].map((m) => (m[1] ?? "").replace(/<[^>]*>/g, "").replaceAll("&#x27;", "'"));
const sentence = (markup: string) => [...markup.matchAll(/<p class="agents-note">(.*?)<\/p>/g)].map((m) => (m[1] ?? "").replaceAll("&#x27;", "'"));

test("each row says its agent's name, its state's word and who started it", () => {
  const drawn = html(
    list([
      agent("Read the notes", { state: "working" }),
      agent("Check the links", { parent: "Read the notes", state: "failed" }),
      agent("L9", { name: "Look for tests", parent: "elsewhere", state: "stopped" }),
      { id: "agent-7", name: "agent-7", state: "unknown" },
      // A state this page doesn't know yet is no end.
      { id: "agent-8", name: "agent-8", state: "paused" as AgentState },
    ]),
  );
  assert.deepEqual(heard(drawn), [
    "Read the notes Working, started by fix-report",
    "Check the links Failed, started by Read the notes",
    "Look for tests Stopped, started by an agent that isn't in this list",
    "agent-7 Can't tell",
    "agent-8 Can't tell",
  ]);
  assert.deepEqual(sentence(drawn), []);
});

test("the five states have five shapes", () => {
  const shapes = (["working", "finished", "failed", "stopped", "unknown"] as const).map((state) => /<svg.*?<\/svg>/.exec(html(list([agent("a", { state })])))?.[0]);
  assert.ok(shapes.every((s) => s?.includes('aria-hidden="true"')));
  assert.equal(new Set(shapes).size, 5);
});

test("a row steps in once for each agent above it, up to three", () => {
  const chain = ["a", "b", "c", "d", "e"].map((id, i, all) => agent(id, i === 0 ? {} : { parent: all[i - 1] as string }));
  const steps = [...html(list(chain)).matchAll(/<li>(.*?)<\/li>/g)].map((m) => (m[1] ?? "").split('class="agent-step"').length - 1);
  assert.deepEqual(steps, [0, 1, 2, 3, 3]);
});

test("the list says how many it leaves out", () => {
  assert.deepEqual(sentence(html(list([agent("a")], 1))), ["1 more agent isn't shown."]);
  assert.deepEqual(sentence(html(list([agent("a")], 5))), ["5 more agents aren't shown."]);
});

test("a sentence says why there's no list, and a lost connection shows no state", () => {
  assert.deepEqual(sentence(html({ kind: "none" })), ["This session hasn't started any agents."]);
  assert.deepEqual(sentence(html({ kind: "reading" })), ["Reading this session's agents."]);
  assert.deepEqual(sentence(html({ kind: "unreadable" })), ["bunki couldn't read this session's agents."]);
  for (const read of [list([agent("a", { state: "working" })], 3), { kind: "none" } as const]) {
    const drawn = html(read, true);
    assert.deepEqual(sentence(drawn), ["The connection is lost, so the agents can't be read."]);
    assert.deepEqual(heard(drawn), []);
  }
});

// withFocus gives the fake page a focus that moves as a browser's does. The two
// events of a move come as it leaves and as it arrives.
function withFocus(t: TestContext): void {
  const doc = dom.document;
  const own = Object.getOwnPropertyDescriptor(FakeElement.prototype, "focus") as PropertyDescriptor;
  Object.defineProperty(FakeElement.prototype, "focus", {
    configurable: true,
    value(this: FakeElement) {
      const from = doc.activeElement;
      if (from === this) {
        return;
      }
      doc.activeElement = doc.body;
      if (from !== doc.body && doc.contains(from)) {
        from.dispatchEvent(new FakeEvent("focusout"));
      }
      doc.activeElement = this;
      this.dispatchEvent(new FakeEvent("focusin"));
    },
  });
  t.after(() => {
    doc.activeElement = doc.body;
    Object.defineProperty(FakeElement.prototype, "focus", own);
  });
}

// draw puts a list on the page, in a part that scrolls.
function draw(t: TestContext) {
  const pane = dom.document.createElement("div");
  dom.document.body.appendChild(pane);
  const root = createRoot(pane as unknown as HTMLElement);
  t.after(() => {
    act(() => root.unmount());
    pane.remove();
  });
  const opened: string[] = [];
  const show = (read: AgentsRead, lost = false) => act(() => root.render(<AgentsList read={read} session="fix-report" lost={lost} onOpen={(id, name) => opened.push(`${id} ${name}`)} />));
  const row = (name: string) => elements(pane).find((e) => e.localName === "button" && e.textContent.startsWith(name)) as FakeElement;
  const box = () => elements(pane).find((e) => e.hasClass("agents")) as FakeElement;
  return { pane, show, row, box, opened };
}

test("a press on a row opens its agent", (t) => {
  const { show, row, opened } = draw(t);
  show(list([agent("a"), agent("b", { name: "Look" })]));
  assert.equal(row("Look").getAttribute("tabindex"), null, "Tab reaches it");
  act(() => {
    row("Look").dispatchEvent(new FakeEvent("click"));
  });
  assert.deepEqual(opened, ["b Look"]);
});

test("the focus never stays on a row that's gone, and comes back to it with the list", (t) => {
  withFocus(t);
  const { show, row, box } = draw(t);
  const on = (e: FakeElement) => dom.document.activeElement === e;
  const both = list([agent("a"), agent("b")]);
  show(both);
  act(() => row("b").focus());
  show({ kind: "unreadable" });
  assert.ok(on(box()), "the sentence's box has it");
  show(list([agent("a"), agent("b")]));
  assert.ok(on(row("b")), "the row has it back");

  show(list([agent("a")]));
  assert.ok(on(box()), "one row gone from a list that stays");
  // A browser gives the focus only to what can take it; the tests' DOM to anything.
  assert.equal(box().getAttribute("tabindex"), "-1", "the box can take it beside a list too");
  show({ kind: "unreadable" }, true);
  show(both);
  assert.ok(on(row("b")), "and back after that");

  // The person goes elsewhere while the sentence shows: nothing pulls them back.
  show({ kind: "unreadable" });
  const other = dom.document.createElement("button");
  dom.document.body.appendChild(other);
  t.after(() => other.remove());
  act(() => other.focus());
  show(both);
  assert.ok(on(other));
  act(() => row("b").focus());
  act(() => other.focus());
  show(list([agent("a")]));
  assert.ok(on(other), "a row they had left goes");
  show(both);
  assert.ok(on(other), "and is back");
});

test("a row that goes while the whole window has lost the focus still hands it on", (t) => {
  withFocus(t);
  const { show, row, box } = draw(t);
  show(list([agent("a"), agent("b")]));
  act(() => row("b").focus());
  // The window loses the focus, and the element keeps it for when it's back.
  act(() => {
    row("b").dispatchEvent(new FakeEvent("focusout"));
  });
  show(list([agent("a")]));
  assert.ok(dom.document.activeElement === box());

  // Back in the window, the person goes on before the next row goes.
  const other = dom.document.createElement("button");
  dom.document.body.appendChild(other);
  t.after(() => other.remove());
  act(() => row("a").focus());
  act(() => {
    row("a").dispatchEvent(new FakeEvent("focusout"));
  });
  act(() => other.focus());
  show(list([agent("b")]));
  assert.ok(dom.document.activeElement === other);
});

test("the scroll place comes back with the list", (t) => {
  Object.defineProperty(FakeElement.prototype, "parentElement", {
    configurable: true,
    get(this: FakeElement) {
      return this.parentNode instanceof FakeElement ? this.parentNode : null;
    },
  });
  const { pane, show } = draw(t);
  Reflect.set(globalThis, "getComputedStyle", (e: FakeElement) => ({ overflowY: e === pane ? "auto" : "visible" }));
  t.after(() => {
    Reflect.deleteProperty(FakeElement.prototype, "parentElement");
    Reflect.deleteProperty(globalThis, "getComputedStyle");
  });
  const agents = Array.from({ length: 40 }, (_, i) => agent(`agent-${i}`));
  show(list(agents));
  pane.scrollTop = 300;
  pane.dispatchEvent(new FakeEvent("scroll"));
  show({ kind: "unreadable" });
  // A browser has nothing left to scroll then.
  pane.scrollTop = 0;
  pane.dispatchEvent(new FakeEvent("scroll"));
  show(list(agents));
  assert.equal(pane.scrollTop, 300);
});

test("the tab draws the session shown, and never another one's answer", async (t) => {
  const waiting = new Map<string, (r: Response) => void>();
  const fetchFn = ((path: string) => new Promise<Response>((resolve) => waiting.set(path, resolve))) as unknown as Fetch;
  const reads = new AgentReads(fetchFn, () => {}, { hidden: () => false, onChange: () => () => {} });
  const answer = async (id: string, name: string) => {
    const body = { schema: "bunki.agents/v1", task: { id, name: id }, status: "read", agents: [agent(name)] };
    await act(async () => {
      waiting.get(agentsPath(id))?.(new Response(JSON.stringify(body)));
      for (let i = 0; i < 5; i++) {
        await new Promise<void>((resolve) => setImmediate(resolve));
      }
    });
  };
  const pane = dom.document.createElement("div");
  const root = createRoot(pane as unknown as HTMLElement);
  t.after(() => act(() => root.unmount()));
  const shown = new AgentsShown();
  const show = (id: string) =>
    act(() =>
      root.render(
        <AgentsHere value={{ session: { id, name: id }, reads, talkOf: noTalk, shown, lost: false }}>
          <AgentsTab />
        </AgentsHere>,
      ),
    );
  show("three");
  show("one");
  assert.equal(pane.textContent, "Reading this session's agents.");
  await answer("one", "a");
  assert.equal(pane.textContent, "a Finished, started by one");
  show("two");
  assert.equal(pane.textContent, "Reading this session's agents.");
  await answer("three", "late");
  assert.equal(pane.textContent, "Reading this session's agents.");
  await answer("two", "b");
  assert.equal(pane.textContent, "b Finished, started by two");
});
