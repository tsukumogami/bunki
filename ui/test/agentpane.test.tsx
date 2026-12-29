// The agents in the whole page: the pane's tab, an agent's row in the
// conversation, the way from the row to the agent and back, and what's asked for
// when (framepage.tsx).
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { AGENTS_POLL_MS } from "../src/agents";
import type { Fetch } from "../src/api";
import { BACK } from "../src/SidePane";
import type { AgentFact, AgentState, CallFact } from "../src/types";
import { elements, type FakeElement, FakeEvent } from "./dom";
import { byClass, Core, one, type Page, same, withPage } from "./framepage";

const call = (id: string, state: CallFact["state"] = "running", kind: CallFact["kind"] = "agent"): CallFact => ({ id, kind, about: `call ${id}`, state });

// AgentCore answers for the agents too. asked counts what it was asked for them.
class AgentCore extends Core {
  agents = new Map<string, AgentFact[]>();
  asked: string[] = [];
  // slow holds back the answers about a session's agents until it's called.
  slow: Map<string, () => void> | undefined;
  readonly all: Fetch = async (input, init) => {
    const list = /^\/api\/tasks\/([^/]+)\/agents$/.exec(input)?.[1];
    const talk = /^\/api\/tasks\/([^/]+)\/agents\/([^/?]+)\/conversation/.exec(input);
    if (this.gone || (list === undefined && talk === null)) {
      return this.fetch(input, init);
    }
    this.asked.push(input.replace(/\?.*/, ""));
    const reply = (body: unknown) => new Response(JSON.stringify(body));
    if (list !== undefined) {
      const { slow } = this;
      if (slow !== undefined) {
        await new Promise<void>((go) => slow.set(list, go));
      }
      const agents = this.agents.get(list) ?? [];
      return reply({ schema: "bunki.agents/v1", task: { id: list, name: list }, status: agents.length === 0 ? "none" : "read", agents });
    }
    const [, id, agent] = talk as RegExpExecArray;
    return reply({ schema: "bunki.agent/v1", task: { id, name: id }, agent, status: "ok", start: "0", end: "1", earlier: false, items: [{ id: "x1", kind: "message", text: `Said by ${agent}.` }] });
  };
}

function core(state: AgentState = "working"): AgentCore {
  const made = new AgentCore();
  Reflect.set(made, "items", [
    { id: "p", kind: "prompt", text: "Look into it." },
    { id: "b", kind: "burst", calls: 2, tools: ["Agent", "Bash"], list: [call("c1"), call("c2", "done", "command")] },
  ]);
  made.agents.set("one", [
    { id: "a1", name: "check the readers", call: "c1", state },
    { id: "a2", name: "look for tests", call: "elsewhere", state: "finished" },
  ]);
  return made;
}

async function withAgents(width: number, made: AgentCore, body: (page: Page) => Promise<void>): Promise<void> {
  const page = { fetch: made.all };
  Object.setPrototypeOf(page, made);
  await withPage({ width, core: page as unknown as Core }, async (p) => {
    if (p.left === "bar") {
      await p.click(p.fold);
    }
    await p.click(p.row("one"));
    await body(p);
  });
}

const rows = (page: Page) => byClass(one(page.root, "main"), "call-row");
const agentRow = (page: Page) => rows(page)[0] as FakeElement;
const inPane = (page: Page) => byClass(page.root, "pane")[0];
const tab = (page: Page, name: string) => byClass(page.root, "pane-tab").find((e) => e.textContent === name) as FakeElement;
const back = (page: Page) => elements(page.root).find((e) => e.getAttribute("aria-label") === "All agents") as FakeElement;
const clock = (t: TestContext) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  return (ms: number) => act(async () => t.mock.timers.tick(ms));
};

test("the pane has Agents left of Steps, and shows the session's agents", async () => {
  await withAgents(1600, core(), async (page) => {
    assert.deepEqual(byClass(page.root, "pane-tab").map((e) => e.textContent), ["Agents", "Steps"]);
    assert.deepEqual(byClass(page.root, "agent-row").map((e) => one(e, "agent-name").textContent), ["check the readers", "look for tests"]);
  });
});

test("the row of a call that started an agent has the agent's name and state, and its press opens it beside the conversation", async () => {
  await withAgents(1600, core(), async (page) => {
    const row = agentRow(page);
    assert.equal(row.localName, "button");
    assert.equal(row.textContent, "check the readers Working");
    assert.equal(rows(page)[1]?.localName, "div", "the other calls open nothing");
    assert.equal(row.getAttribute("aria-current"), null);
    await page.click(tab(page, "Steps"));
    await page.click(row);
    assert.equal(one(page.root, "agent-view").textContent.includes("Said by a1."), true);
    same(page.focused, back(page), "the focus goes to the agent");
    assert.equal(agentRow(page).getAttribute("aria-current"), "true");
    await page.click(tab(page, "Steps"));
    assert.equal(agentRow(page).getAttribute("aria-current"), null, "marked only while the pane shows the agent");
    tab(page, "Agents").focus();
    await page.click(tab(page, "Agents"));
    same(page.focused, tab(page, "Agents"), "an agent that shows again takes no focus");
    await page.click(back(page));
    assert.equal(agentRow(page).getAttribute("aria-current"), null);
  });
});

test("without room the agent covers the conversation, and going back gives the focus to its row", async () => {
  for (const leave of ["button", "Escape"]) {
    await withAgents(900, core(), async (page) => {
      assert.ok(inPane(page) === undefined, "the pane has no room at first");
      agentRow(page).focus();
      await page.click(agentRow(page));
      assert.ok(inPane(page)?.hasClass("over"));
      assert.ok(one(page.root, "main").hasClass("covered"));
      same(page.focused, back(page), "the focus goes to the agent");
      if (leave === "button") {
        const leaves = elements(page.root).find((e) => e.localName === "button" && e.textContent === BACK) as FakeElement;
        leaves.focus();
        await page.click(leaves);
      } else {
        await page.send(page.focused, new FakeEvent("keydown", { key: "Escape" }));
      }
      assert.ok(inPane(page) === undefined);
      same(page.focused, agentRow(page), `back by ${leave}`);
    });
  }
});

test("another session shows nothing of the former's agents, also when an answer comes late, and each keeps what was opened", async () => {
  const made = core();
  made.agents.set("two", [{ id: "b1", name: "of the other", call: "c9", state: "finished" }]);
  await withAgents(1600, made, async (page) => {
    await page.click(agentRow(page));
    made.slow = new Map();
    await page.click(page.row("two"));
    assert.ok(!page.root.textContent.includes("check the readers"));
    assert.equal(byClass(page.root, "agent-view").length, 0);
    const slow = made.slow;
    made.slow = undefined;
    await page.click(page.row("one"));
    assert.equal(one(one(page.root, "agent-view"), "agent-name").textContent, "check the readers");
    await act(async () => slow.get("two")?.());
    assert.ok(!page.root.textContent.includes("of the other"));
  });
});

test("an end shows on the row at the next read, and after the connection is lost no agent is left Working", async (t) => {
  const tick = clock(t);
  const made = core();
  await withAgents(1600, made, async (page) => {
    made.agents.set("one", [{ id: "a1", name: "check the readers", call: "c1", state: "failed" }]);
    await tick(AGENTS_POLL_MS);
    await page.send(page.root, new FakeEvent("noop"));
    assert.equal(agentRow(page).textContent, "check the readers Failed");
    made.agents.set("one", [{ id: "a1", name: "check the readers", call: "c1", state: "working" }]);
    await tick(AGENTS_POLL_MS);
    await page.send(page.root, new FakeEvent("noop"));
    assert.equal(agentRow(page).textContent, "check the readers Working");
    made.gone = true;
    await page.click(one(page.root, "refresh"));
    assert.ok(!agentRow(page).textContent.includes("Working"), agentRow(page).textContent);
    assert.equal(byClass(page.root, "agents-note")[0]?.textContent, "The connection is lost, so the agents can't be read.");
  });
});

test("nothing is asked about agents while nothing of one is on the screen", async (t) => {
  const tick = clock(t);
  const made = core();
  Reflect.set(made, "items", [{ id: "p", kind: "prompt", text: "Look into it." }]);
  await withAgents(1600, made, async (page) => {
    await page.click(tab(page, "Steps"));
    made.asked = [];
    for (let i = 0; i < 4; i++) {
      await tick(AGENTS_POLL_MS);
    }
    assert.deepEqual(made.asked, []);
    await page.click(tab(page, "Agents"));
    assert.deepEqual(made.asked, ["/api/tasks/one/agents"]);
  });
});

test("a row that can't be matched to an agent opens nothing and claims no more than its call", async () => {
  const made = core();
  made.agents.set("one", [
    { id: "a1", name: "first", call: "c1", state: "finished" },
    { id: "a2", name: "second", call: "c1", state: "working" },
  ]);
  for (const agents of [made.agents.get("one") as AgentFact[], []]) {
    made.agents.set("one", agents);
    await withAgents(1600, made, async (page) => {
      assert.equal(agentRow(page).localName, "div");
      assert.ok(agentRow(page).textContent.startsWith("call c1"));
      assert.ok(!agentRow(page).textContent.includes("Finished"));
    });
  }
});
