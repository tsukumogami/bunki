// A row in an opened agent's conversation and the pane's Output tab, in the whole
// page: what a press opens, the way back to the agent, and how the agent's
// conversation is read again when bunki-core no longer knows the call.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import type { Fetch } from "../src/api";
import { SENTENCES } from "../src/output";
import { BACK, TO_AGENT, TRY_AGAIN } from "../src/OutputTab";
import type { AgentFact, CallFact, Item } from "../src/types";
import { FakeEvent, type FakeElement } from "./dom";
import { byClass, Core, one, same, withPage, type Page } from "./framepage";

const fact = (id: string, kind: CallFact["kind"], about: string, over: Partial<CallFact> = {}): CallFact => ({ id, kind, about, state: "done", ...over });
const burst = (id: string, ...list: CallFact[]): Item => ({ id, kind: "burst", calls: list.length, tools: ["Bash"], list });
const files = ["src/a.ts", "src/b.ts"].map((file, i) => fact(`f${i}`, "read", `Read ${file}`, { files: [file], file_count: 1 }));

// AgentCalls is a bunki-core with a session that started two agents, and a call it
// can't tell the agent of. It gives a call's text only while it knows the call
// from a read of its conversation.
class AgentCalls extends Core {
  own: Item[] = [burst("b", fact("c1", "agent", "Check the readers"), fact("lone", "agent", "Look around"), fact("mine", "command", "Ran the session's tests"))];
  agents: AgentFact[] = [
    { id: "a1", name: "check the readers", call: "c1", state: "working" },
    { id: "a2", name: "look for tests", call: "elsewhere", state: "finished" },
  ];
  talks: Record<string, Item[]> = {
    a1: [{ id: "x1", kind: "message", text: "Said by a1." }, burst("x2", fact("k1", "command", "Ran the reader's tests")), burst("x3", ...files), burst("x4", fact("deep", "agent", "Went deeper"))],
    a2: [{ id: "y1", kind: "message", text: "Said by a2." }],
  };
  // earlier says that the agents' conversations begin before what's given of them.
  earlier = false;
  known = new Set<string>();
  // running are the calls that gave nothing yet.
  running = new Set<string>();
  asked: string[] = [];

  constructor() {
    super();
    const plain = this.fetch;
    const own: Fetch = async (input, init) => {
      const m = /^\/api\/tasks\/([^/]+)\/(.*)$/.exec(input);
      const answer = m === null || this.gone ? undefined : this.answer(m[1] ?? "", m[2] ?? "");
      return answer === undefined ? plain(input, init) : new Response(JSON.stringify(answer));
    };
    Reflect.set(this, "fetch", own);
  }

  private answer(id: string, path: string): object | undefined {
    const task = { id, name: id };
    const about = (items: Item[]) => {
      items.forEach((item) => item.list?.forEach((c) => this.known.add(c.id)));
      return { task, status: "ok", items, start: "0", end: "9" };
    };
    if (path === "agents") {
      return { schema: "bunki.agents/v1", task, status: "read", agents: this.agents };
    }
    if (path.startsWith("conversation")) {
      return { schema: "bunki.conversation/v1", ...about(this.own) };
    }
    const agent = /^agents\/([^/?]+)\/conversation/.exec(path)?.[1];
    if (agent !== undefined) {
      this.asked.push(`conversation of ${agent}`);
      return { schema: "bunki.agent/v1", agent, ...about(this.talks[agent] ?? []), earlier: this.earlier };
    }
    const m = /^calls\/([^?]+)(?:\?agent=(.*))?$/.exec(path);
    if (m === null) {
      return undefined;
    }
    const [, call = "", of] = m;
    this.asked.push(`call ${call} of ${of ?? "the session"}`);
    const doc = { schema: "bunki.call/v1", session: id, call, ...(of === undefined ? {} : { agent: of }) };
    if (!this.known.has(call)) {
      return { ...doc, status: "not_in_record" };
    }
    if (this.running.has(call)) {
      return { ...doc, status: "no_result", input: { parts: [{ label: "command", text: `run ${call}`, left_out: 0 }] } };
    }
    return { ...doc, status: "ok", input: { parts: [{ label: "command", text: `run ${call}`, left_out: 0 }] }, result: { head: `${call} gave xylophone`, tail: "", left_out: 0, images: 0, others: 0, rest_gone: false } };
  }
}

const inside = (page: Page) => one(page.root, "pane-text");
const rowIn = (root: FakeElement, words: string) => {
  const found = byClass(root, "call-row").find((e) => e.textContent.includes(words));
  assert.ok(found !== undefined, `a row that says ${words}`);
  return found;
};
const marked = (root: FakeElement) => byClass(root, "call-row").filter((e) => e.getAttribute("aria-current") === "true").map((e) => e.textContent.trim());
const current = (page: Page) => byClass(page.root, "pane-tab").find((e) => e.getAttribute("aria-selected") === "true")?.textContent;
const tab = (page: Page, name: string) => byClass(page.root, "pane-tab").find((e) => e.textContent === name) as FakeElement;
const back = (page: Page) => one(one(page.root, "output-title"), "head-button");
const press = async (page: Page, el: FakeElement) => {
  el.focus();
  await page.click(el);
};

// opened is the page with the first agent open beside the conversation.
async function opened(core: AgentCalls, body: (page: Page) => Promise<void>, width = 1600): Promise<void> {
  await withPage({ width, core }, async (page) => {
    await page.click(page.row("two"));
    await press(page, rowIn(one(page.root, "main"), "check the readers"));
    core.asked = [];
    await body(page);
  });
}

test("the pane has Agents, Output and Steps, in that order", async () => {
  await opened(new AgentCalls(), async (page) => {
    assert.deepEqual(byClass(page.root, "pane-tab").map((e) => e.textContent), ["Agents", "Output", "Steps"]);
  });
});

test("a row of an opened agent opens the agent's call, and the way back leads to that row", async () => {
  for (const width of [1600, 900]) {
    const core = new AgentCalls();
    await opened(
      core,
      async (page) => {
        await press(page, rowIn(inside(page), "Ran the reader's tests"));
        assert.equal(current(page), "Output");
        assert.ok(inside(page).textContent.includes("k1 gave xylophone"), inside(page).textContent);
        assert.ok(core.asked.includes("call k1 of a1"), core.asked.join());
        same(page.focused, back(page), "the focus is on the way back");
        assert.equal(back(page).getAttribute("aria-label"), TO_AGENT);
        await press(page, back(page));
        assert.equal(current(page), "Agents");
        assert.ok(inside(page).textContent.includes("Said by a1."));
        assert.deepEqual(marked(inside(page)), ["Ran the reader's tests"]);
        same(page.focused, rowIn(inside(page), "Ran the reader's tests"), "the focus is on the row");
      },
      width,
    );
  }
});

test("an agent's row of several files leads to one, to the list and to the agent", async () => {
  await opened(new AgentCalls(), async (page) => {
    await press(page, rowIn(inside(page), "Read 2 files"));
    assert.equal(back(page).getAttribute("aria-label"), TO_AGENT);
    await press(page, byClass(page.root, "output-call")[1] as FakeElement);
    assert.ok(inside(page).textContent.includes("f1 gave xylophone"));
    assert.equal(back(page).getAttribute("aria-label"), BACK);
    await press(page, back(page));
    assert.equal(byClass(page.root, "output-call").length, 2);
    await press(page, back(page));
    assert.equal(current(page), "Agents");
    assert.deepEqual(marked(inside(page)), ["Read 2 files"]);
  });
});

test("a call that bunki-core no longer knows shows once the agent's conversation is read again", async () => {
  const core = new AgentCalls();
  await opened(core, async (page) => {
    core.known.clear();
    await press(page, rowIn(inside(page), "Ran the reader's tests"));
    assert.ok(inside(page).textContent.includes("k1 gave xylophone"), inside(page).textContent);
    assert.ok(core.asked.every((a) => a.endsWith(" of a1")), core.asked.join());
  });
});

test("an agent's call whose reading fell in a hidden window shows once the window does", async () => {
  const core = new AgentCalls();
  await opened(core, async (page) => {
    core.known.clear();
    Reflect.set(document, "hidden", true);
    try {
      await press(page, rowIn(inside(page), "Ran the reader's tests"));
      assert.ok(inside(page).textContent.includes(SENTENCES.reading), inside(page).textContent);
      assert.ok(!core.asked.includes("conversation of a1"), "nothing is read while it's hidden");
    } finally {
      Reflect.deleteProperty(document, "hidden");
    }
    await page.send(document as unknown as FakeElement, new FakeEvent("visibilitychange"));
    assert.ok(inside(page).textContent.includes("k1 gave xylophone"), inside(page).textContent);
  });
});

test("an agent's call that left its record says so, and one that may be further back can be tried again", async () => {
  for (const earlier of [false, true]) {
    const core = new AgentCalls();
    await opened(core, async (page) => {
      core.known.clear();
      core.earlier = earlier;
      core.talks["a1"] = [{ id: "x9", kind: "message", text: "Something else." }];
      await press(page, rowIn(inside(page), "Ran the reader's tests"));
      assert.ok(inside(page).textContent.includes(earlier ? SENTENCES.unreadable : SENTENCES.notInRecord), inside(page).textContent);
      assert.equal(inside(page).textContent.includes(TRY_AGAIN), earlier);
      assert.ok(inside(page).textContent.includes("Ran the reader's tests"), "it keeps its words");
    });
  }
});

test("an agent's running call says so and shows its result once it has ended", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const core = new AgentCalls();
  core.talks["a1"] = [burst("x2", fact("slow", "command", "Ran the slow tests", { state: "running" }))];
  core.running.add("slow");
  await opened(core, async (page) => {
    await press(page, rowIn(inside(page), "Ran the slow tests"));
    assert.ok(inside(page).textContent.includes(SENTENCES.running), inside(page).textContent);
    core.running.clear();
    t.mock.timers.tick(1000);
    await page.click(one(page.root, "refresh"));
    assert.ok(inside(page).textContent.includes("slow gave xylophone"), inside(page).textContent);
  });
});

test("a call of an agent that isn't at work isn't said to run", async () => {
  const core = new AgentCalls();
  core.agents = [{ id: "a1", name: "check the readers", call: "c1", state: "finished" }];
  core.talks["a1"] = [burst("x2", fact("slow", "command", "Ran the slow tests", { state: "running" }))];
  core.running.add("slow");
  await opened(core, async (page) => {
    await press(page, rowIn(inside(page), "Ran the slow tests"));
    assert.ok(inside(page).textContent.includes(SENTENCES.noResult), inside(page).textContent);
  });
});

// goesOn has the opened agent's conversation read again, now with items.
async function goesOn(t: TestContext, page: Page, core: AgentCalls, ...items: Item[]): Promise<void> {
  core.talks["a1"] = items;
  for (let i = 0; i < 6; i++) {
    t.mock.timers.tick(1000);
    await page.click(one(page.root, "refresh"));
  }
}
const steps = (n: number) => Array.from({ length: n }, (_, i) => fact(`s${i}`, "command", `Ran step ${i}.`));

test("the way back leads to the row also when the agent has gone on and newer calls folded it away", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const core = new AgentCalls();
  core.talks["a1"] = [burst("x2", ...steps(3))];
  await opened(core, async (page) => {
    await press(page, rowIn(inside(page), "Ran step 1."));
    await goesOn(t, page, core, burst("x2", ...steps(12)));
    // The tests' page scrolls nothing, so what is brought into view is noted here.
    const all = Object.getPrototypeOf(inside(page)) as object;
    const seen: string[] = [];
    Reflect.set(all, "scrollIntoView", function (this: FakeElement) {
      seen.push(this.textContent.trim());
    });
    try {
      await press(page, back(page));
    } finally {
      Reflect.deleteProperty(all, "scrollIntoView");
    }
    assert.deepEqual(seen, ["Ran step 1."], "the row is brought into view");
    assert.deepEqual(marked(inside(page)), ["Ran step 1."]);
    same(page.focused, rowIn(inside(page), "Ran step 1."), "the focus is on the row");
  });
});

test("with the row gone the way back leads to the tab's button", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const core = new AgentCalls();
  await opened(core, async (page) => {
    await press(page, rowIn(inside(page), "Ran the reader's tests"));
    await goesOn(t, page, core, { id: "x9", kind: "message", text: "Something else." });
    await press(page, back(page));
    assert.deepEqual(marked(inside(page)), []);
    same(page.focused, tab(page, "Agents"), "the focus is on the tab");
  });
});

test("an agent's row that lost its first call is marked by the call shown", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const core = new AgentCalls();
  const three = [...files, fact("f2", "read", "Read src/c.ts", { files: ["src/c.ts"], file_count: 1 })];
  core.talks["a1"] = [burst("x3", ...three)];
  await opened(core, async (page) => {
    await press(page, rowIn(inside(page), "Read 3 files"));
    await press(page, byClass(page.root, "output-call")[1] as FakeElement);
    await goesOn(t, page, core, burst("x3", ...three.slice(1)));
    await press(page, back(page));
    await press(page, back(page));
    assert.deepEqual(marked(inside(page)), ["Read 2 files"]);
    same(page.focused, rowIn(inside(page), "Read 2 files"), "the focus is on the row");
  });
});

test("a tab picked by hand moves no focus", async () => {
  await opened(new AgentCalls(), async (page) => {
    const pick = async (name: string) => {
      await press(page, tab(page, name));
      same(page.focused, tab(page, name), `the focus stays on ${name}`);
    };
    await press(page, rowIn(inside(page), "Ran the reader's tests"));
    await pick("Steps");
    await pick("Output");
    await pick("Agents");
    await pick("Output");
    await press(page, back(page));
    await pick("Steps");
    await pick("Agents");
    await pick("Output");
  });
});

test("only one row is open, the session's or an agent's", async () => {
  const core = new AgentCalls();
  await opened(core, async (page) => {
    await press(page, rowIn(inside(page), "Ran the reader's tests"));
    assert.deepEqual(marked(one(page.root, "main")), []);
    await press(page, rowIn(one(page.root, "main"), "Ran the session's tests"));
    assert.ok(inside(page).textContent.includes("mine gave xylophone"));
    assert.ok(core.asked.includes("call mine of the session"));
    assert.deepEqual(marked(one(page.root, "main")), ["Ran the session's tests"]);
    assert.equal(byClass(one(page.root, "output-title"), "head-button").length, 0, "no way back to an agent");
    await page.click(tab(page, "Agents"));
    assert.deepEqual(marked(inside(page)), []);
  });
});

test("the way back leads to the call's agent also when another was opened since", async () => {
  await opened(new AgentCalls(), async (page) => {
    await press(page, rowIn(inside(page), "Ran the reader's tests"));
    await page.click(tab(page, "Agents"));
    await press(page, one(inside(page), "head-button"));
    await press(page, byClass(page.root, "agent-row")[1] as FakeElement);
    assert.ok(inside(page).textContent.includes("Said by a2."));
    await page.click(tab(page, "Output"));
    assert.ok(inside(page).textContent.includes("k1 gave xylophone"), inside(page).textContent);
    await press(page, back(page));
    assert.ok(inside(page).textContent.includes("Said by a1."), inside(page).textContent);
  });
});

test("an agent's call is read again, and its row followed, also with another agent or the list open", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  for (const another of [true, false]) {
    const core = new AgentCalls();
    await opened(core, async (page) => {
      await press(page, rowIn(inside(page), "Ran the reader's tests"));
      await page.click(tab(page, "Agents"));
      await press(page, one(inside(page), "head-button"));
      if (another) {
        await press(page, byClass(page.root, "agent-row")[1] as FakeElement);
      }
      await page.click(tab(page, "Output"));
      // To another session and back, when nothing of the agent's is held any more.
      await page.click(page.row("one"));
      core.known.clear();
      core.asked = [];
      await page.click(page.row("two"));
      assert.ok(inside(page).textContent.includes("k1 gave xylophone"), inside(page).textContent);
      core.asked = [];
      for (let i = 0; i < 6; i++) {
        t.mock.timers.tick(1000);
        await page.click(one(page.root, "refresh"));
      }
      assert.ok(core.asked.includes("conversation of a1"), core.asked.join());
      assert.ok(!core.asked.includes("conversation of a2"), core.asked.join());
    });
  }
});

test("the tab's own reader ends with the call, with another tab and with the pane folded", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const ways: Record<string, (page: Page) => Promise<void>> = {
    "another call": (page) => press(page, rowIn(one(page.root, "main"), "Ran the session's tests")),
    "another tab": (page) => page.click(tab(page, "Steps")),
    "the agents": (page) => page.click(tab(page, "Agents")),
    "a folded pane": (page) => page.click(one(page.root, "pane-button")),
  };
  for (const [name, end] of Object.entries(ways)) {
    const core = new AgentCalls();
    await opened(core, async (page) => {
      const read = async () => {
        core.asked = [];
        for (let i = 0; i < 4; i++) {
          t.mock.timers.tick(1000);
          await page.click(one(page.root, "refresh"));
        }
        return new Set(core.asked.filter((a) => a.startsWith("conversation of")));
      };
      await press(page, rowIn(inside(page), "Ran the reader's tests"));
      await page.click(tab(page, "Agents"));
      await press(page, one(inside(page), "head-button"));
      await press(page, byClass(page.root, "agent-row")[1] as FakeElement);
      await page.click(tab(page, "Output"));
      assert.deepEqual(await read(), new Set(["conversation of a1"]), name);
      await end(page);
      assert.ok(!(await read()).has("conversation of a1"), name);
    });
  }
});

test("a call that started an agent the page can't match opens the list of agents", async () => {
  const core = new AgentCalls();
  await opened(core, async (page) => {
    await press(page, rowIn(one(page.root, "main"), "Look around"));
    assert.equal(current(page), "Agents");
    assert.equal(byClass(page.root, "agent-row").length, 2, "the list, not the agent that was open");
    await press(page, rowIn(one(page.root, "main"), "check the readers"));
    await press(page, rowIn(inside(page), "Went deeper"));
    assert.equal(current(page), "Agents");
    assert.equal(byClass(page.root, "agent-row").length, 2);
    assert.ok(!core.asked.some((a) => a.startsWith("call")), core.asked.join());
  });
});

test("an agent's conversation is read while a call of it shows, and not with the pane folded", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const core = new AgentCalls();
  const wait = async (page: Page) => {
    core.asked = [];
    for (let i = 0; i < 4; i++) {
      t.mock.timers.tick(1000);
      await page.click(one(page.root, "refresh"));
    }
    return core.asked.includes("conversation of a1");
  };
  await opened(core, async (page) => {
    await press(page, rowIn(inside(page), "Ran the reader's tests"));
    assert.equal(await wait(page), true);
    await page.click(one(page.root, "pane-button"));
    assert.equal(await wait(page), false);
  });
});
