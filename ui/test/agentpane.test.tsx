// The agents in the whole page: the pane's tab, an agent's row in the
// conversation, the way from the row to the agent and back, and what's asked for
// when (framepage.tsx).
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { AGENTS_POLL_MS } from "../src/agents";
import { POLL_MS } from "../src/App";
import { useAgentsHere, type Here } from "../src/agentsHere";
import type { Fetch } from "../src/api";
import { countRedraws, type Redraws } from "../src/redraws";
import { BACK } from "../src/SidePane";
import type { AgentFact, AgentState, CallFact } from "../src/types";
import { elements, FakeElement, FakeEvent } from "./dom";
import { byClass, Core, one, type Page, same, task, withPage } from "./framepage";

const call = (id: string, state: CallFact["state"] = "running", kind: CallFact["kind"] = "agent"): CallFact => ({ id, kind, about: `call ${id}`, state });

// AgentCore answers for the agents too. asked counts what it was asked for them.
class AgentCore extends Core {
  // ran is what an agent's conversation holds besides its message.
  ran: object[] = [];
  agents = new Map<string, AgentFact[]>();
  asked: string[] = [];
  // slow holds back the answers about a session's agents until it's called.
  slow: Map<string, () => void> | undefined;
  // mute leaves the reads of an agent's conversation without an answer.
  mute = false;
  // unreadable answers every read of a session's agents with an error.
  unreadable = false;
  readonly all: Fetch = async (input, init) => {
    const list = /^\/api\/tasks\/([^/]+)\/agents$/.exec(input)?.[1];
    const talk = /^\/api\/tasks\/([^/]+)\/agents\/([^/?]+)\/conversation/.exec(input);
    // An answer held back stays so, also when the connection goes meanwhile.
    const held = list !== undefined && this.slow !== undefined;
    if ((this.gone && !held) || (list === undefined && talk === null)) {
      return this.fetch(input, init);
    }
    this.asked.push(input.replace(/\?.*/, ""));
    const reply = (body: unknown) => new Response(JSON.stringify(body));
    if (list !== undefined) {
      const { slow } = this;
      if (slow !== undefined) {
        await new Promise<void>((go) => slow.set(list, go));
      }
      if (this.unreadable) {
        return new Response("{}", { status: 500 });
      }
      const agents = this.agents.get(list) ?? [];
      return reply({ schema: "bunki.agents/v1", task: { id: list, name: list }, status: agents.length === 0 ? "none" : "read", agents });
    }
    if (this.mute) {
      return new Promise<Response>(() => {});
    }
    const [, id, agent] = talk as RegExpExecArray;
    return reply({ schema: "bunki.agent/v1", task: { id, name: id }, agent, status: "ok", start: "0", end: "1", earlier: false, items: [{ id: "x1", kind: "message", text: `Said by ${agent}.` }, ...this.ran] });
  };
}

function core(state: AgentState = "working"): AgentCore {
  const made = new AgentCore();
  // The name isn't the id, so neither can stand in for the other unnoticed.
  made.tasks = [task("one", "working", { name: "session one" }), task("two", "working")];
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
// shape is what the row's state is drawn as, beside its word.
const shape = (row: FakeElement) => elements(row).find((e) => e.hasClass("mark"))?.className;
const inPane = (page: Page) => byClass(page.root, "pane")[0];
const tab = (page: Page, name: string) => byClass(page.root, "pane-tab").find((e) => e.textContent === name) as FakeElement;
const back = (page: Page) => elements(page.root).find((e) => e.getAttribute("aria-label") === "All agents") as FakeElement;
const clock = (t: TestContext, ...more: "setInterval"[]) => {
  t.mock.timers.enable({ apis: ["setTimeout", ...more] });
  return (ms: number) => act(async () => t.mock.timers.tick(ms));
};

test("the pane has Agents left of Steps, and shows the session's agents", async () => {
  await withAgents(1600, core(), async (page) => {
    assert.deepEqual(byClass(page.root, "pane-tab").map((e) => e.textContent), ["Agents", "Output", "Steps"]);
    assert.deepEqual(byClass(page.root, "agent-row").map((e) => one(e, "agent-name").textContent), ["check the readers", "look for tests"]);
  });
});

test("the row of a call that started an agent has the agent's name and state, and its press opens it beside the conversation", async () => {
  const made = core();
  // The call has ended while its agent works on, as for one that was given more.
  Reflect.set(made, "items", [{ id: "b", kind: "burst", calls: 2, tools: ["Agent", "Bash"], list: [call("c1", "done"), call("c2", "done", "command")] }]);
  await withAgents(1600, made, async (page) => {
    const row = agentRow(page);
    assert.equal(row.localName, "button");
    assert.equal(row.textContent, "check the readers Working");
    assert.equal(shape(row), "mark compact mark-working");
    assert.equal(rows(page)[1]?.localName, "button", "the other calls open what they gave");
    assert.equal(row.getAttribute("aria-current"), null);
    await page.click(tab(page, "Steps"));
    await page.click(row);
    assert.equal(one(page.root, "agent-view").textContent.includes("Said by a1."), true);
    same(page.focused, back(page), "the focus goes to the agent");
    assert.equal(agentRow(page).getAttribute("aria-current"), "true");
    await page.click(tab(page, "Steps"));
    assert.equal(agentRow(page).getAttribute("aria-current"), "true", "it's still the row opened last");
    tab(page, "Agents").focus();
    await page.click(tab(page, "Agents"));
    same(page.focused, tab(page, "Agents"), "an agent that shows again takes no focus");
    await page.click(back(page));
    assert.equal(agentRow(page).getAttribute("aria-current"), "true", "beside the list of agents too");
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
      assert.deepEqual(rows(page).map((e) => e.getAttribute("aria-current")), ["true", null], "marked under the pane that covers it");
      if (leave === "button") {
        const leaves = elements(page.root).find((e) => e.localName === "button" && e.textContent === BACK) as FakeElement;
        leaves.focus();
        await page.click(leaves);
      } else {
        await page.send(page.focused, new FakeEvent("keydown", { key: "Escape" }));
      }
      assert.ok(inPane(page) === undefined);
      same(page.focused, agentRow(page), `back by ${leave}`);
      assert.deepEqual(rows(page).map((e) => e.getAttribute("aria-current")), [null, null], "no row is marked once the pane has gone");
    });
  }
});

// expander is the button that gives the conversation all the room, and names what
// it brings back once it has done so.
const expander = (page: Page) => elements(one(page.root, "main")).find((e) => /^(Expand|Bring back) /.test(e.getAttribute("aria-label") ?? "")) as FakeElement;
const says = (page: Page) => expander(page).getAttribute("aria-label");

test("from the expanded conversation an agent's row brings the pane beside it, and what goes back from there is the expanded conversation", async () => {
  await withAgents(1280, core(), async (page) => {
    await page.click(expander(page));
    assert.ok(inPane(page) === undefined, "the expanded conversation has the pane beside it");
    agentRow(page).focus();
    await page.click(agentRow(page));
    assert.ok(inPane(page)?.hasClass("beside"));
    assert.ok(one(page.root, "agent-view").textContent.includes("Said by a1."));
    same(page.focused, back(page), "the focus goes to the agent");
    assert.equal(says(page), "Expand the conversation");
    await page.click(expander(page));
    assert.ok(inPane(page) === undefined);
    assert.equal(says(page), "Bring back the pane");
  });
});

test("from the expanded conversation without room for the pane, an agent's row has it cover the conversation, and Escape goes back to the row", async () => {
  await withAgents(712, core(), async (page) => {
    await page.click(expander(page));
    const before = says(page);
    agentRow(page).focus();
    await page.click(agentRow(page));
    assert.ok(inPane(page)?.hasClass("over"));
    assert.ok(one(page.root, "agent-view").textContent.includes("Said by a1."));
    await page.send(back(page), new FakeEvent("keydown", { key: "Escape" }));
    assert.ok(inPane(page) === undefined);
    same(page.focused, agentRow(page), "the focus isn't back on the row");
    assert.equal(says(page), before, "the conversation isn't expanded as before");
  });
});

test("Escape closes the title bar's menu alone, and an agent opened under it stays open", async () => {
  for (const width of [900, 1600]) {
    await withAgents(width, core(), async (page) => {
      await page.click(agentRow(page));
      const look = () => [byClass(page.root, "workspace-menu").length, inPane(page)?.hasClass("over"), byClass(page.root, "agent-view").length, page.view];
      const over = width === 900;
      const name = one(page.root, "topbar-workspace");
      await page.click(name);
      assert.deepEqual(look(), [1, over, 1, "conversation"]);
      await page.send(name, new FakeEvent("keydown", { key: "Escape" }));
      assert.deepEqual(look(), [0, over, 1, "conversation"], "the menu alone closes");
      await page.send(name, new FakeEvent("keydown", { key: "Escape", repeat: true }));
      assert.deepEqual(look(), [0, over, 1, "conversation"], "held down it does nothing more");
      if (over) {
        await page.send(name, new FakeEvent("keyup", { key: "Escape" }));
        await page.send(name, new FakeEvent("keydown", { key: "Escape" }));
        assert.ok(inPane(page) === undefined, "the next press goes back from the pane");
      }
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
    const { slow } = made;
    assert.ok(slow.has("two"), "no read of the other session is held back");
    made.slow = undefined;
    await page.click(page.row("one"));
    assert.equal(one(one(page.root, "agent-view"), "agent-name").textContent, "check the readers");
    await act(async () => slow.get("two")?.());
    await page.send(page.root, new FakeEvent("noop"));
    assert.ok(!page.root.textContent.includes("of the other"));
    await page.click(back(page));
    assert.deepEqual(byClass(page.root, "agent-row").map((e) => one(e, "agent-name").textContent), ["check the readers", "look for tests"]);
  });
});

test("an end shows on the row at the next read, and after the connection is lost no agent is left Working", async (t) => {
  const tick = clock(t, "setInterval");
  const made = core();
  await withAgents(1600, made, async (page) => {
    made.agents.set("one", [{ id: "a1", name: "check the readers", call: "c1", state: "failed" }]);
    await tick(AGENTS_POLL_MS);
    await page.send(page.root, new FakeEvent("noop"));
    assert.equal(agentRow(page).textContent, "check the readers Failed");
    assert.equal(shape(agentRow(page)), "mark compact agent-failed", "the call still runs, and the shape is the agent's");
    made.agents.set("one", [{ id: "a1", name: "check the readers", call: "c1", state: "working" }]);
    await tick(AGENTS_POLL_MS);
    await page.send(page.root, new FakeEvent("noop"));
    assert.equal(agentRow(page).textContent, "check the readers Working");
    made.gone = true;
    await tick(POLL_MS);
    await page.send(page.root, new FakeEvent("noop"));
    assert.equal(agentRow(page).textContent, "check the readers Can't tell");
    assert.equal(shape(agentRow(page)), "mark compact mark-unknown");
    assert.equal(byClass(page.root, "agents-note")[0]?.textContent, "The connection is lost, so the agents can't be read.");
  });
});

test("once the connection is lost no agent is left Working while its list is still being read", async (t) => {
  const tick = clock(t, "setInterval");
  const made = core();
  await withAgents(1600, made, async (page) => {
    await page.click(agentRow(page));
    const view = () => one(page.root, "agent-view");
    made.slow = new Map();
    await tick(AGENTS_POLL_MS - 1000);
    assert.equal(agentRow(page).textContent, "check the readers Working");
    assert.equal(one(view(), "agent-state").textContent, "Working");
    made.gone = true;
    await tick(1000);
    await page.send(page.root, new FakeEvent("noop"));
    assert.ok(made.slow.size > 0, "a read is on its way");
    assert.equal(agentRow(page).textContent, "check the readers Can't tell");
    assert.equal(shape(agentRow(page)), "mark compact mark-unknown");
    assert.equal(byClass(view(), "agent-state").length, 0);
    assert.equal(one(view(), "agent-last").textContent, "The connection is lost, so this agent can't be read.");
    await page.click(back(page));
    assert.equal(one(page.root, "agents-note").textContent, "The connection is lost, so the agents can't be read.");
  });
});

// endedCall has a session whose first call ended so, with its agent's state apart from it.
function endedCall(state: CallFact["state"], agent: AgentState): AgentCore {
  const made = core(agent);
  Reflect.set(made, "items", [{ id: "b", kind: "burst", calls: 1, tools: ["Agent"], list: [call("c1", state)] }]);
  return made;
}

// loses are the ways a page can come to know an agent's state no longer.
const loses: [string, (made: AgentCore) => void][] = [
  ["the connection", (made) => (made.gone = true)],
  ["the list", (made) => (made.unreadable = true)],
  ["its place in the list", (made) => made.agents.set("one", [{ id: "a2", name: "look for tests", call: "elsewhere", state: "finished" }])],
];

// losesIt gives the row's words and shape after each way to lose the agent's state.
async function losesIt(t: TestContext, ended: CallFact["state"], agent: AgentState, before: string, after: string, drawn: string): Promise<void> {
  const tick = clock(t, "setInterval");
  for (const [what, lose] of loses) {
    const made = endedCall(ended, agent);
    await withAgents(1600, made, async (page) => {
      assert.equal(agentRow(page).textContent, `check the readers ${before}`);
      lose(made);
      await tick(Math.max(POLL_MS, AGENTS_POLL_MS));
      await page.send(page.root, new FakeEvent("noop"));
      assert.equal(agentRow(page).textContent, `check the readers ${after}`, `a ${ended} call, without ${what}`);
      assert.equal(shape(agentRow(page)), `mark compact ${drawn}`, `a ${ended} call, without ${what}`);
    });
  }
  t.mock.timers.reset();
}

test("an agent that works again after its call ended is Can't tell when the connection or the list goes", async (t) => {
  for (const ended of ["done", "failed", "stopped"] as const) {
    await losesIt(t, ended, "working", "Working", "Can't tell", "mark-unknown");
  }
});

test("an end that was read stays on the row when the connection or the list goes, whatever its call says", async (t) => {
  await losesIt(t, "done", "finished", "Finished", "Finished", "agent-finished");
  await losesIt(t, "done", "failed", "Failed", "Failed", "agent-failed");
  await losesIt(t, "background", "stopped", "Stopped", "Stopped", "mark-not-running");
});

test("a done call whose agent was never read says Can't tell while the list can't be read, and other ends keep their word", async () => {
  for (const [ended, word, drawn] of [["done", "Can't tell", "mark-unknown"], ["failed", "Failed", "agent-failed"], ["running", "Working", "mark-working"], ["denied", "Refused", "mark-not-running"], ["stopped", "Didn't finish", "mark-not-running"]] as const) {
    const made = endedCall(ended, "working");
    made.unreadable = true;
    await withAgents(1600, made, async (page) => {
      assert.equal(agentRow(page).textContent, `call c1 ${word}`);
      assert.equal(shape(agentRow(page)), `mark compact ${drawn}`);
    });
  }
});

test("a done call says nothing while the first list is on its way, and Can't tell if the connection goes meanwhile", async (t) => {
  const tick = clock(t, "setInterval");
  for (const lost of [false, true]) {
    const made = endedCall("done", "finished");
    made.slow = new Map();
    await withAgents(1600, made, async (page) => {
      assert.ok((made.slow?.size ?? 0) > 0, "a read is on its way");
      assert.equal(agentRow(page).textContent.trim(), "call c1", "no word");
      assert.equal(shape(agentRow(page)), "mark compact", "no tick");
      if (lost) {
        made.gone = true;
        await tick(POLL_MS);
        await page.send(page.root, new FakeEvent("noop"));
        assert.equal(agentRow(page).textContent, "call c1 Can't tell");
        return;
      }
      await act(async () => made.slow?.get("one")?.());
      await page.send(page.root, new FakeEvent("noop"));
      assert.equal(agentRow(page).textContent, "check the readers Finished");
      assert.equal(shape(agentRow(page)), "mark compact agent-finished");
    });
  }
});

test("a call still running whose agent was never read says Can't tell once the connection is lost", async (t) => {
  const tick = clock(t, "setInterval");
  const made = endedCall("running", "working");
  made.unreadable = true;
  await withAgents(1600, made, async (page) => {
    assert.equal(agentRow(page).textContent, "call c1 Working");
    made.gone = true;
    await tick(POLL_MS);
    await page.send(page.root, new FakeEvent("noop"));
    assert.equal(agentRow(page).textContent, "call c1 Can't tell");
    assert.equal(shape(agentRow(page)), "mark compact mark-unknown");
  });
});

test("a done call keeps its own word when the list was read and has no single agent for it", async () => {
  const made = endedCall("done", "working");
  for (const agents of [[], [{ id: "a1", name: "first", state: "working" }]] as AgentFact[][]) {
    made.agents.set("one", agents);
    await withAgents(1600, made, async (page) => {
      assert.equal(agentRow(page).textContent, "call c1 Finished");
      assert.equal(shape(agentRow(page)), "mark compact agent-finished");
    });
  }
});

test("an agent that ends goes below the ones at work at the next read", async (t) => {
  const tick = clock(t, "setInterval");
  const made = core();
  const two = (late: AgentState): AgentFact[] => [
    { id: "a1", name: "early", call: "c1", state: "working", at: "2026-12-01T10:00:00Z" },
    { id: "a2", name: "late", call: "c9", state: late, at: "2026-12-01T10:05:00Z" },
  ];
  made.agents.set("one", two("working"));
  await withAgents(1600, made, async (page) => {
    const listed = () => byClass(page.root, "agent-row").map((e) => one(e, "agent-name").textContent);
    assert.deepEqual(listed(), ["late", "early"], "the one started last comes first");
    made.agents.set("one", two("finished"));
    await tick(AGENTS_POLL_MS);
    await page.send(page.root, new FakeEvent("noop"));
    assert.deepEqual(listed(), ["early", "late"]);
  });
});

test("hiding what the session ran hides what the opened agent ran too, and its last line stays", async () => {
  const made = core();
  made.ran = [{ id: "b1", kind: "burst", calls: 1, tools: ["Bash"], list: [call("c9", "done", "command")] }];
  await withAgents(1600, made, async (page) => {
    await page.click(agentRow(page));
    const view = () => one(page.root, "agent-view");
    assert.equal(byClass(view(), "call-rows").length, 1);
    const key = () => page.send(page.root, Object.assign(new FakeEvent("keydown"), { key: "o", ctrlKey: true, metaKey: false, altKey: false, shiftKey: false }));
    await key();
    assert.equal(byClass(view(), "call-rows").length, 0);
    assert.equal(one(view(), "agent-last").textContent, "Still working.");
    await key();
    assert.equal(byClass(view(), "call-rows").length, 1);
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

test("a row that can't be matched to an agent opens none and claims no more than its call", async () => {
  const made = core();
  made.agents.set("one", [
    { id: "a1", name: "first", call: "c1", state: "finished" },
    { id: "a2", name: "second", call: "c1", state: "working" },
  ]);
  for (const agents of [made.agents.get("one") as AgentFact[], []]) {
    made.agents.set("one", agents);
    await withAgents(1600, made, async (page) => {
      await page.click(agentRow(page));
      assert.equal(byClass(page.root, "agent-view").length, 0);
      assert.equal(agentRow(page).textContent, "call c1 Working");
      assert.equal(shape(agentRow(page)), "mark compact mark-working");
    });
  }
});

test("a row that can't be matched to an agent opens the list of agents, and then no row is marked", async () => {
  const made = core();
  made.agents.set("one", [
    { id: "a1", name: "first", call: "c1", state: "finished" },
    { id: "a2", name: "second", call: "c1", state: "working" },
  ]);
  await withAgents(1600, made, async (page) => {
    const marks = () => rows(page).map((e) => e.getAttribute("aria-current"));
    await page.click(rows(page)[1] as FakeElement);
    assert.deepEqual(marks(), [null, "true"], "an output was opened");
    await page.click(agentRow(page));
    assert.equal(tab(page, "Agents").getAttribute("aria-selected"), "true");
    assert.equal(byClass(page.root, "agent-row").length, 2, "the list shows both");
    assert.deepEqual(marks(), [null, null], "the output isn't the one opened last any more");
  });
});

// opensHeld presses the agent's row with the next answer about the agents held
// back, and gives what the opened agent says until it comes.
async function opensHeld(page: Page, made: AgentCore): Promise<string> {
  made.slow = new Map();
  await page.click(agentRow(page));
  assert.ok(made.slow.size > 0, "a read is on its way");
  return one(page.root, "agent-view").textContent;
}

test("an agent opened over the conversation keeps its name, state and starter while the list is read again", async () => {
  const made = core();
  await withAgents(900, made, async (page) => {
    const text = await opensHeld(page, made);
    assert.ok(one(page.root, "main").hasClass("covered"));
    for (const says of ["check the readers", "Working", "Asked by session one", "Still working."]) {
      assert.ok(text.includes(says), `${says}: ${text}`);
    }
    assert.ok(!text.includes("tell"), text);
  });
});

test("an agent that shows again after its list grew too old has its name and starter, and no state until the list is read", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout", "Date"], now: Date.parse("2026-12-01T10:00:00Z") });
  const made = core();
  // No row of an agent keeps the list read.
  Reflect.set(made, "items", [{ id: "p", kind: "prompt", text: "Look into it." }]);
  await withAgents(1600, made, async (page) => {
    await page.click(byClass(page.root, "agent-row")[0] as FakeElement);
    await page.click(tab(page, "Steps"));
    await act(async () => t.mock.timers.tick(3 * AGENTS_POLL_MS));
    made.slow = new Map();
    await page.click(tab(page, "Agents"));
    const view = () => one(page.root, "agent-view");
    assert.equal(one(view(), "agent-name").textContent, "check the readers");
    assert.ok(view().textContent.includes("Asked by session one"));
    assert.equal(byClass(view(), "agent-state").length, 0);
    assert.ok(!view().textContent.includes("tell"), view().textContent);
    const { slow } = made;
    made.slow = undefined;
    await act(async () => slow.get("one")?.());
    await page.send(page.root, new FakeEvent("noop"));
    assert.equal(one(view(), "agent-state").textContent, "Working");
  });
});

// watchView has the page ask an IntersectionObserver what's in view, and gives
// how a test says that a row is, or isn't.
function watchView(t: TestContext): (el: FakeElement, seen: boolean) => Promise<void> {
  const watching = new Map<FakeElement, (entries: { isIntersecting: boolean }[]) => void>();
  Reflect.set(
    globalThis,
    "IntersectionObserver",
    class {
      private el: FakeElement | undefined;
      constructor(private readonly told: (entries: { isIntersecting: boolean }[]) => void) {}
      observe(el: FakeElement) {
        this.el = el;
        watching.set(el, this.told);
      }
      disconnect() {
        if (this.el !== undefined) {
          watching.delete(this.el);
        }
      }
    },
  );
  t.after(() => Reflect.deleteProperty(globalThis, "IntersectionObserver"));
  return async (el, seen) => {
    const told = watching.get(el);
    assert.ok(told !== undefined, "the row is watched");
    await act(async () => told([{ isIntersecting: seen }]));
  };
}

test("an agent's row has the list read only while it's scrolled into view", async (t) => {
  const look = watchView(t);
  const tick = clock(t);
  const made = core();
  await withAgents(1600, made, async (page) => {
    await page.click(tab(page, "Steps"));
    const asked = async () => {
      made.asked = [];
      for (let i = 0; i < 3; i++) {
        await tick(AGENTS_POLL_MS);
        await page.send(page.root, new FakeEvent("noop"));
      }
      return made.asked.length;
    };
    assert.equal(await asked(), 0, "not yet seen");
    await look(agentRow(page), true);
    assert.ok((await asked()) >= 2, "in view");
    await look(agentRow(page), false);
    assert.equal(await asked(), 0, "scrolled away");
  });
});

test("a done call's row that comes back into view says nothing of an agent last seen at work until the list is read again, and keeps an end", async (t) => {
  const look = watchView(t);
  t.mock.timers.enable({ apis: ["setTimeout", "Date"], now: Date.parse("2026-12-01T10:00:00Z") });
  for (const [agent, before, meanwhile, drawn] of [["working", "Working", "", ""], ["finished", "Finished", "Finished", "agent-finished"]] as const) {
    const made = endedCall("done", agent);
    await withAgents(1600, made, async (page) => {
      await page.click(tab(page, "Steps"));
      await look(agentRow(page), true);
      await page.send(page.root, new FakeEvent("noop"));
      assert.equal(agentRow(page).textContent, `check the readers ${before}`);
      await look(agentRow(page), false);
      await act(async () => t.mock.timers.tick(3 * AGENTS_POLL_MS));
      made.slow = new Map();
      await look(agentRow(page), true);
      assert.ok(made.slow.size > 0, "a read is on its way");
      assert.equal(agentRow(page).textContent.trim(), `check the readers ${meanwhile}`.trim());
      assert.equal(shape(agentRow(page)), `mark compact ${drawn}`.trim());
      const { slow } = made;
      made.slow = undefined;
      await act(async () => slow.get("one")?.());
      await page.send(page.root, new FakeEvent("noop"));
      assert.equal(agentRow(page).textContent, `check the readers ${before}`);
    });
  }
});

test("rows under the pane that covers the conversation have nothing read", async (t) => {
  const look = watchView(t);
  const tick = clock(t);
  const made = core();
  await withAgents(900, made, async (page) => {
    await look(agentRow(page), true);
    await page.send(page.root, new FakeEvent("noop"));
    await page.click(agentRow(page));
    assert.ok(one(page.root, "main").hasClass("covered"));
    await page.click(tab(page, "Steps"));
    made.asked = [];
    for (let i = 0; i < 3; i++) {
      await tick(AGENTS_POLL_MS);
    }
    assert.deepEqual(made.asked, []);
  });
});

test("only the opened agent's conversation is read, and nobody's once another tab or session shows", async (t) => {
  const tick = clock(t);
  const made = core();
  made.agents.set("two", [{ id: "b1", name: "read the log", call: "elsewhere", state: "working" }]);
  await withAgents(1600, made, async (page) => {
    // read is whose conversations were read in the next few seconds.
    const read = async () => {
      made.asked = [];
      for (let i = 0; i < 3; i++) {
        await tick(AGENTS_POLL_MS);
        await page.send(page.root, new FakeEvent("noop"));
      }
      return [...new Set(made.asked.flatMap((path) => /agents\/([^/]+)\/conversation$/.exec(path)?.[1] ?? []))];
    };
    assert.deepEqual(await read(), []);
    await page.click(agentRow(page));
    assert.deepEqual(await read(), ["a1"]);
    await page.click(back(page));
    assert.deepEqual(await read(), []);
    await page.click(byClass(page.root, "agent-row").find((r) => r.textContent.startsWith("look for tests")) as FakeElement);
    assert.deepEqual(await read(), ["a2"]);
    await page.click(agentRow(page));
    assert.deepEqual(await read(), ["a1"], "another agent opened over it");
    await page.click(tab(page, "Steps"));
    assert.deepEqual(await read(), []);
    await page.click(tab(page, "Agents"));
    assert.deepEqual(await read(), ["a1"]);
    await page.click(page.row("two"));
    assert.deepEqual(await read(), []);
    await page.click(byClass(page.root, "agent-row").find((r) => r.textContent.startsWith("read the log")) as FakeElement);
    assert.deepEqual(await read(), ["b1"]);
  });
});

test("an agent opened in each of two sessions is read again on the way from one session to the other", async (t) => {
  const tick = clock(t);
  const made = core();
  made.agents.set("two", [{ id: "b1", name: "read the log", call: "elsewhere", state: "working" }]);
  await withAgents(1600, made, async (page) => {
    // shows is whose conversation the pane shows and has read again a while later.
    const shows = async () => {
      const said = /Said by (\w+)\./.exec(one(page.root, "agent-view").textContent)?.[1];
      made.asked = [];
      await tick(AGENTS_POLL_MS * 3);
      return [said, ...new Set(made.asked.flatMap((path) => /agents\/([^/]+)\/conversation$/.exec(path)?.[1] ?? []))];
    };
    await page.click(agentRow(page));
    await page.click(page.row("two"));
    await page.click(byClass(page.root, "agent-row").find((r) => r.textContent.startsWith("read the log")) as FakeElement);
    assert.deepEqual(await shows(), ["b1", "b1"]);
    await page.click(page.row("one"));
    assert.deepEqual(await shows(), ["a1", "a1"]);
    await page.click(page.row("two"));
    assert.deepEqual(await shows(), ["b1", "b1"]);
  });
});

test("an agent that shows again has what was read of it at once", async () => {
  const made = core();
  await withAgents(1600, made, async (page) => {
    await page.click(agentRow(page));
    await page.click(tab(page, "Steps"));
    made.mute = true;
    await page.click(tab(page, "Agents"));
    assert.ok(one(page.root, "agent-view").textContent.includes("Said by a1."));
  });
});

test("what reads an agent's conversation ends as another agent, the list or another session is opened, also for who still watches", async (t) => {
  const reading = new Set<string>();
  const fetchFn = ((path: string, init: { signal: AbortSignal }) => {
    const agent = /agents\/([^/]+)\/conversation/.exec(path)?.[1];
    if (agent !== undefined) {
      reading.add(agent);
      init.signal.addEventListener("abort", () => reading.delete(agent));
    }
    return new Promise<Response>(() => {});
  }) as unknown as Fetch;
  let here = null as Here | null;
  function Holds({ id }: { id: string }) {
    here = useAgentsHere(id, id, false, fetchFn, undefined);
    return null;
  }
  const { createRoot } = await import("react-dom/client");
  const root = createRoot(document.createElement("div"));
  const ends: (() => void)[] = [];
  t.after(() => {
    act(() => root.unmount());
    ends.forEach((end) => end());
  });
  const draw = (id: string) => act(() => root.render(<Holds id={id} />));
  // opened opens an agent and watches it for good, as a call of it would.
  const opened = (id: string) => {
    here!.shown.open("one", id);
    ends.push(here!.talkOf("one", id).watch(() => {}));
  };
  draw("one");
  opened("a");
  assert.deepEqual([...reading], ["a"]);
  opened("b");
  assert.deepEqual([...reading], ["b"]);
  here!.shown.close("one");
  assert.deepEqual([...reading], []);
  opened("a");
  draw("two");
  assert.deepEqual([...reading], []);
});

test("with 200 agents, a change to one draws no item of the conversation again", async (t) => {
  const window: Parameters<typeof countRedraws>[0] & { bunkiRedraws?: () => Redraws } = { localStorage: { getItem: () => "1" } };
  countRedraws(window);
  t.after(() => countRedraws({ localStorage: { getItem: () => null } }));
  const tick = clock(t);
  const made = core();
  const many = (state: AgentState): AgentFact[] =>
    Array.from({ length: 200 }, (_, i) => ({ id: `n${i}`, name: `agent ${i}`, call: i === 0 ? "c1" : `other${i}`, state: i < 2 ? state : "finished" }));
  made.agents.set("one", many("working"));
  await withAgents(1600, made, async (page) => {
    assert.equal(byClass(page.root, "agent-row").length, 200);
    const items = () => JSON.stringify(window.bunkiRedraws?.().item);
    const before = items();
    assert.ok(before !== undefined, "the items are counted");
    made.agents.set("one", many("failed"));
    await tick(AGENTS_POLL_MS);
    await page.send(page.root, new FakeEvent("noop"));
    assert.equal(agentRow(page).textContent, "agent 0 Failed");
    assert.equal(items(), before);
  });
});

test("the second click of a double-click neither closes the agent the first one opened nor opens another", async (t) => {
  // The first row of the list and the way back lie at one place.
  const proto = FakeElement.prototype as unknown as { getBoundingClientRect?: (this: FakeElement) => unknown };
  const top = (e: FakeElement) => (e.hasClass("agent-row") ? 100 + 30 * byClass(e.parentNode?.parentNode as FakeElement, "agent-row").findIndex((r) => r === e) : 100);
  proto.getBoundingClientRect = function () {
    const laid = this.hasClass("agent-row") || this.getAttribute("aria-label") === "All agents";
    return laid ? { top: top(this), bottom: top(this) + 30, left: 0, right: this.hasClass("agent-row") ? 300 : 30 } : { top: 0, bottom: 0, left: 0, right: 0 };
  };
  Object.defineProperty(FakeElement.prototype, "parentElement", {
    configurable: true,
    get(this: FakeElement) {
      return this.parentNode instanceof FakeElement ? this.parentNode : null;
    },
  });
  let now = 10_000;
  t.mock.method(performance, "now", () => now);
  t.after(() => {
    delete proto.getBoundingClientRect;
    Reflect.deleteProperty(FakeElement.prototype, "parentElement");
  });
  await withAgents(1600, core(), async (page) => {
    now += 5000;
    const at = { clientX: 10, clientY: 110 };
    const press = async (el: FakeElement) => {
      for (const type of ["pointerdown", "pointerup", "click"]) {
        await page.send(el, new FakeEvent(type, { ...at, timeStamp: now }));
      }
    };
    const opened = () => byClass(page.root, "agent-view").length;
    await press(byClass(page.root, "agent-row")[0] as FakeElement);
    assert.equal(opened(), 1);
    now += 200;
    await press(back(page));
    assert.equal(opened(), 1, "it stays open");
    now += 1000;
    await press(back(page));
    assert.equal(opened(), 0, "a later press goes back");
    now += 200;
    await press(byClass(page.root, "agent-row")[0] as FakeElement);
    assert.equal(opened(), 0, "the list stays");
    now += 1000;
    await press(byClass(page.root, "agent-row")[0] as FakeElement);
    assert.equal(opened(), 1);
  });
});

test("the row has the same word for each state as the list, also for a state the page doesn't know", async () => {
  for (const [state, word] of [["finished", "Finished"], ["stopped", "Stopped"], ["unknown", "Can't tell"], ["resting", "Can't tell"]] as const) {
    await withAgents(1600, core(state as AgentState), async (page) => {
      assert.equal(agentRow(page).textContent, `check the readers ${word}`);
      const listed = byClass(page.root, "agent-row").find((r) => r.textContent.startsWith("check")) as FakeElement;
      assert.equal(one(listed, "agent-state").textContent, word);
      assert.equal(shape(agentRow(page)), shape(listed), `the shape of ${word}`);
    });
  }
});
