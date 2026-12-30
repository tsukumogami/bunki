// A row in an opened agent's conversation and the pane's Output tab, in the whole
// page: what a press opens, the way back to the agent, and how the agent's
// conversation is read again when bunki-core no longer knows the call.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { SENTENCES } from "../src/output";
import { BACK, TO_AGENT, TRY_AGAIN } from "../src/OutputTab";
import { countRedraws, REDRAWS_KEY, type Redraws } from "../src/redraws";
import type { AgentFact, CallFact, Item } from "../src/types";
import { elements, FakeElement, FakeEvent } from "./dom";
import { byClass, Core, one, same, settle, withPage, type Page } from "./framepage";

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
// What the session's conversation marks when the first agent, or the session's own
// call, is the one opened last.
const READERS = ["check the readers Working"];
const OWN = ["Ran the session's tests"];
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
      assert.ok(inside(page).textContent.includes(earlier ? SENTENCES.unreadable : SENTENCES.agentNotInRecord), inside(page).textContent);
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
    await page.poll();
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
    assert.ok(inside(page).textContent.includes(SENTENCES.agentNoResult), inside(page).textContent);
  });
});

// goesOn has the opened agent's conversation read again, now with items.
async function goesOn(t: TestContext, page: Page, core: AgentCalls, ...items: Item[]): Promise<void> {
  core.talks["a1"] = items;
  for (let i = 0; i < 6; i++) {
    t.mock.timers.tick(1000);
    await page.poll();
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
    Reflect.set(all, "scrollIntoView", function (this: FakeElement, how: ScrollIntoViewOptions) {
      seen.push(`${this.textContent.trim()} ${how.block}`);
    });
    try {
      await press(page, back(page));
    } finally {
      Reflect.deleteProperty(all, "scrollIntoView");
    }
    assert.deepEqual(seen, ["Ran step 1. nearest"], "the row is brought into view, no further than it needs");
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
    assert.deepEqual(marked(one(page.root, "main")), READERS, "the agent's row, whose call is open");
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
        await page.poll();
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
          await page.poll();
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
      await page.poll();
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

const SLOW = burst("x2", fact("slow", "command", "Ran the slow tests", { state: "running" }));
const toList = (page: Page) => press(page, one(inside(page), "head-button"));

test("back on a session, nothing untrue is said of an agent's running call before the agent has been read", async () => {
  for (const held of ["/agents/a1/conversation", "/agents"]) {
    const core = new AgentCalls();
    core.talks["a1"] = [SLOW];
    core.running.add("slow");
    const plain = core.fetch;
    let hold = false;
    let kept = 0;
    Reflect.set(core, "fetch", async (input: string, init?: RequestInit) => {
      if (hold && (input.split("?")[0] ?? "").endsWith(held)) {
        kept++;
        return new Promise<Response>(() => {});
      }
      return plain(input, init);
    });
    await opened(core, async (page) => {
      await press(page, rowIn(inside(page), "Ran the slow tests"));
      await page.click(page.row("one"));
      hold = true;
      await page.click(page.row("two"));
      assert.ok(kept > 0, `${held} was asked for`);
      for (const words of [SENTENCES.running, SENTENCES.agentNoResult, SENTENCES.reading]) {
        assert.equal(inside(page).textContent.includes(words), words === SENTENCES.reading, `${held}: ${inside(page).textContent}`);
      }
      // One that ended since shows its result, whatever hasn't come.
      core.running.clear();
      await page.click(page.row("one"));
      await page.click(page.row("two"));
      assert.ok(inside(page).textContent.includes("slow gave xylophone"), `${held}: ${inside(page).textContent}`);
    });
  }
});

test("an agent's call isn't said to run once the agent ended or left the list, whatever the others do", async () => {
  for (const state of ["failed", "stopped", "unknown", undefined] as const) {
    const core = new AgentCalls();
    core.talks["a1"] = [SLOW];
    core.running.add("slow");
    await opened(core, async (page) => {
      await press(page, rowIn(inside(page), "Ran the slow tests"));
      core.agents = state === undefined ? core.agents.slice(1) : [{ ...(core.agents[0] as AgentFact), state }];
      await page.click(page.row("one"));
      await page.click(page.row("two"));
      assert.ok(inside(page).textContent.includes(SENTENCES.agentNoResult), `${state}: ${inside(page).textContent}`);
    });
  }
  // The first agent of the list is at work, and the call is the second one's.
  const core = new AgentCalls();
  core.talks["a2"] = [SLOW];
  core.running.add("slow");
  await opened(core, async (page) => {
    await toList(page);
    await press(page, byClass(page.root, "agent-row")[1] as FakeElement);
    await press(page, rowIn(inside(page), "Ran the slow tests"));
    assert.ok(inside(page).textContent.includes(SENTENCES.agentNoResult), inside(page).textContent);
  });
});

test("a lost connection says that an agent's text may have changed, and that nothing of it runs", async () => {
  const core = new AgentCalls();
  await opened(core, async (page) => {
    await press(page, rowIn(inside(page), "Ran the reader's tests"));
    core.gone = true;
    await page.poll();
    assert.ok(inside(page).textContent.includes(SENTENCES.lost), inside(page).textContent);
  });
  const list = new AgentCalls();
  list.talks["a1"] = [burst("x3", ...files.map((f) => ({ ...f, state: "running" as const })))];
  await opened(list, async (page) => {
    await press(page, rowIn(inside(page), "2 files"));
    const notes = () => byClass(page.root, "output-call-note").map((e) => e.textContent);
    assert.deepEqual(notes(), ["Running", "Running"]);
    list.gone = true;
    await page.poll();
    assert.ok(!notes().includes("Running"), notes().join());
  });
});

test("a call that an agent's latest part lists shows, however much is before that part", async () => {
  const core = new AgentCalls();
  core.earlier = true;
  await opened(core, async (page) => {
    core.known.clear();
    await press(page, rowIn(inside(page), "Ran the reader's tests"));
    assert.ok(inside(page).textContent.includes("k1 gave xylophone"), inside(page).textContent);
  });
});

test("an agent's conversation that couldn't be read is asked for once, and Try again keeps the focus in the pane", async () => {
  const core = new AgentCalls();
  const plain = core.fetch;
  let bad = false;
  let reads = 0;
  // After forty the answers are good again, so that a loop here ends.
  Reflect.set(core, "fetch", async (input: string, init?: RequestInit) =>
    bad && input.includes("/agents/a1/conversation") && ++reads <= 40 ? new Response("{}", { status: 500 }) : plain(input, init),
  );
  await opened(core, async (page) => {
    core.known.clear();
    bad = true;
    await press(page, rowIn(inside(page), "Ran the reader's tests"));
    assert.ok(inside(page).textContent.includes(SENTENCES.unreadable), inside(page).textContent);
    assert.ok(reads < 5, `${reads} reads`);
    await press(page, one(page.root, "output-again"));
    same(page.focused, tab(page, "Output"), "the focus is on the tab");
    bad = false;
    await press(page, one(page.root, "output-again"));
    assert.ok(inside(page).textContent.includes("k1 gave xylophone"), inside(page).textContent);
  });
});

test("an agent's call shows also when the window was hidden again before its reading came", async () => {
  const core = new AgentCalls();
  const plain = core.fetch;
  let hold = false;
  Reflect.set(core, "fetch", async (input: string, init?: RequestInit) => (hold && input.includes("/agents/a1/conversation") ? new Promise<Response>(() => {}) : plain(input, init)));
  await opened(core, async (page) => {
    const turn = async (hidden: boolean) => {
      if (hidden) {
        Reflect.set(document, "hidden", true);
      } else {
        Reflect.deleteProperty(document, "hidden");
      }
      await page.send(document as unknown as FakeElement, new FakeEvent("visibilitychange"));
    };
    core.known.clear();
    try {
      await turn(true);
      await press(page, rowIn(inside(page), "Ran the reader's tests"));
      hold = true;
      await turn(false);
      await turn(true);
      hold = false;
    } finally {
      await turn(false);
    }
    assert.ok(inside(page).textContent.includes("k1 gave xylophone"), inside(page).textContent);
  });
});

test("calls of two agents are each read with their own agent, with neither open", async () => {
  const core = new AgentCalls();
  core.talks["a2"] = [burst("y2", fact("k2", "command", "Ran the finder's tests"))];
  await opened(core, async (page) => {
    // reads opens the row that says words, and reads its call again with the list of agents open.
    const reads = async (words: string, gave: string) => {
      await press(page, rowIn(inside(page), words));
      await page.click(tab(page, "Agents"));
      await toList(page);
      await page.click(tab(page, "Output"));
      core.known.clear();
      await page.click(tab(page, "Steps"));
      await page.click(tab(page, "Output"));
      assert.ok(inside(page).textContent.includes(gave), inside(page).textContent);
      await page.click(tab(page, "Agents"));
    };
    await reads("Ran the reader's tests", "k1 gave xylophone");
    await press(page, byClass(page.root, "agent-row")[1] as FakeElement);
    await reads("Ran the finder's tests", "k2 gave xylophone");
  });
});

test("the way back unfolds the last folded row, a row without its first call, and one of an agent opened anew", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const edge = new AgentCalls();
  edge.talks["a1"] = [burst("x2", ...steps(3))];
  await opened(edge, async (page) => {
    await press(page, rowIn(inside(page), "Ran step 2."));
    await goesOn(t, page, edge, burst("x2", ...steps(8)));
    await press(page, back(page));
    assert.deepEqual(marked(inside(page)), ["Ran step 2."]);
    same(page.focused, rowIn(inside(page), "Ran step 2."), "the focus is on the row");
  });
  const three = [...files, fact("f2", "read", "Read src/c.ts", { files: ["src/c.ts"], file_count: 1 })];
  const cut = new AgentCalls();
  cut.talks["a1"] = [burst("x2", ...three)];
  await opened(cut, async (page) => {
    await press(page, rowIn(inside(page), "Read 3 files"));
    await goesOn(t, page, cut, burst("x2", ...three.slice(1), ...steps(12)));
    await press(page, back(page));
    assert.deepEqual(marked(inside(page)), ["Read 2 files"]);
  });
  const anew = new AgentCalls();
  anew.talks["a1"] = [burst("x2", ...steps(3))];
  await opened(anew, async (page) => {
    await press(page, rowIn(inside(page), "Ran step 1."));
    await page.click(tab(page, "Agents"));
    await toList(page);
    await page.click(tab(page, "Output"));
    await goesOn(t, page, anew, burst("x2", ...steps(12)));
    await press(page, back(page));
    assert.deepEqual(marked(inside(page)), ["Ran step 1."]);
  });
});

test("a press on an agent's open row shows the tab again", async () => {
  await opened(new AgentCalls(), async (page) => {
    await press(page, rowIn(inside(page), "Ran the reader's tests"));
    await page.click(tab(page, "Agents"));
    await press(page, rowIn(inside(page), "Ran the reader's tests"));
    assert.equal(current(page), "Output");
    assert.ok(inside(page).textContent.includes("k1 gave xylophone"), inside(page).textContent);
  });
});

const says = (page: Page, words: string) => assert.ok(inside(page).textContent.includes(words), inside(page).textContent);

const SEARCH = "limit=500";

// LongAgent has an agent whose conversation is read in parts of two items, with one call in
// the first of three. A search begins with a read that names a limit alone, which no other
// read does, and hold makes that one wait until let() is called. status is what the reads of
// the parts before the latest one answer instead, busy how often each of them is said to be
// busy first in a search, and unreadable has a search told that the record can't be read.
class LongAgent extends AgentCalls {
  record: Item[];
  reads: string[] = [];
  status: number | undefined;
  hold = false;
  busy = 0;
  unreadable = false;
  // most is how many items an answer has at most, the newest ones.
  most = Infinity;
  // unlisted are calls that a read of the latest part tells of without listing them.
  unlisted: string[] = [];
  waiting: { let: () => void; signal: AbortSignal | null | undefined }[] = [];

  constructor() {
    super();
    const line = (id: string): Item => ({ id, kind: "message", text: `Line ${id}.` });
    this.record = [line("n0"), burst("n1", fact("older", "command", "Ran the older tests")), line("n2"), line("n3"), line("n4"), burst("n5", fact("later", "command", "Ran the later tests"))];
    const plain = this.fetch;
    const own: Fetch = async (input, init) => {
      const [path = "", query = ""] = input.split("?");
      if (!path.endsWith("/agents/a1/conversation") || this.gone) {
        return plain(input, init);
      }
      this.reads.push(query);
      const q = new URLSearchParams(query);
      if (query === SEARCH && this.hold) {
        await new Promise<void>((resolve) => this.waiting.push({ let: resolve, signal: init?.signal }));
      }
      if (q.has("before") && this.status !== undefined) {
        return new Response("{}", { status: this.status });
      }
      const search = this.reads.slice(this.reads.lastIndexOf(SEARCH));
      if (q.has("before") && search[0] === SEARCH && search.filter((r) => r === query).length <= this.busy) {
        return new Response("{}", { status: 503 });
      }
      if ((q.has("before") || query === SEARCH) && this.unreadable) {
        return new Response(JSON.stringify({ schema: "bunki.agent/v1", agent: "a1", task: { id: "two", name: "two" }, status: "unreadable", items: [] }));
      }
      if (!q.has("before")) {
        this.unlisted.forEach((id) => this.known.add(id));
      }
      const end = Number(q.get("before") ?? this.record.length);
      const start = Math.max(end - this.most, Number(q.get("from") ?? Math.max(0, end - 2)));
      const items = this.record.slice(start, end);
      items.forEach((item) => item.list?.forEach((c) => this.known.add(c.id)));
      return new Response(JSON.stringify({ schema: "bunki.agent/v1", agent: "a1", task: { id: "two", name: "two" }, status: "ok", items, start: String(start), end: String(end), earlier: start > 0 }));
    };
    Reflect.set(this, "fetch", own);
  }

  get searches(): number {
    return this.reads.filter((q) => q === SEARCH).length;
  }
}

// openOlder opens the call of the oldest part, and away goes to another session and comes
// back after bunki-core forgot the call.
async function openOlder(page: Page): Promise<void> {
  for (let i = 0; i < 2; i++) {
    await page.click(elements(one(inside(page), "earlier-control")).find((e) => e.localName === "button") as FakeElement);
  }
  await press(page, rowIn(inside(page), "Ran the older tests"));
  says(page, "older gave xylophone");
}
async function away(page: Page, core: LongAgent): Promise<void> {
  await page.click(page.row("one"));
  core.known.clear();
  core.reads = [];
  await page.click(page.row("two"));
}

test("an agent's older call shows again once bunki-core forgot it, however far back it is", async () => {
  const core = new LongAgent();
  await opened(core, async (page) => {
    await openOlder(page);
    await away(page, core);
    says(page, "older gave xylophone");
    // Read back to the start without it, the call has left the record.
    core.record = core.record.map((item) => (item.id === "n1" ? { id: "n1", kind: "message", text: "Line n1." } : item));
    await away(page, core);
    says(page, SENTENCES.agentNotInRecord);
  });
});

test("a search for an agent's older call ends at the part that has it, and reads the most at once", async () => {
  const core = new LongAgent();
  core.record[3] = burst("n3", fact("middle", "command", "Ran the middle tests"));
  core.record.push({ id: "n6", kind: "message", text: "Line n6." }, { id: "n7", kind: "message", text: "Line n7." });
  await opened(core, async (page) => {
    for (let i = 0; i < 2; i++) {
      await page.click(elements(one(inside(page), "earlier-control")).find((e) => e.localName === "button") as FakeElement);
    }
    await press(page, rowIn(inside(page), "Ran the middle tests"));
    await away(page, core);
    says(page, "middle gave xylophone");
    assert.equal(core.searches, 1);
    assert.deepEqual(core.reads.slice(core.reads.indexOf(SEARCH) + 1), ["before=6&limit=500", "before=4&limit=500"]);
  });
});

test("a search for an agent's older call that meets a part it can't read doesn't say the call is gone", async () => {
  const core = new LongAgent();
  await opened(core, async (page) => {
    await openOlder(page);
    core.unreadable = true;
    await away(page, core);
    says(page, SENTENCES.unreadable);
  });
});

test("a search for an agent's older call that fails on the way says so, and only Try again starts it anew", async () => {
  const core = new LongAgent();
  await opened(core, async (page) => {
    await openOlder(page);
    core.status = 500;
    await away(page, core);
    says(page, SENTENCES.unreadable);
    await page.poll();
    assert.equal(core.searches, 1, "nothing is searched by itself");
    // Two presses at once are one search, and it says that it's reading.
    core.status = undefined;
    core.hold = true;
    const button = one(page.root, "output-again");
    await act(async () => {
      button.dispatchEvent(new FakeEvent("click"));
      button.dispatchEvent(new FakeEvent("click"));
    });
    await page.poll();
    assert.equal(core.searches, 2);
    says(page, SENTENCES.reading);
    assert.equal(byClass(page.root, "output-again").length, 0);
    core.waiting[0]?.let();
    await page.poll();
    says(page, "older gave xylophone");
  });
});

test("a search for an agent's older call ends with the call shown, the pane, the session and the connection", async () => {
  const leave: Record<string, (page: Page, core: LongAgent) => Promise<void>> = {
    "another call": async (page) => {
      await page.click(tab(page, "Agents"));
      await press(page, rowIn(inside(page), "Ran the later tests"));
    },
    "another tab": async (page) => {
      await page.click(tab(page, "Steps"));
    },
    "the folded pane": async (page) => {
      await press(page, one(page.root, "pane-button"));
    },
    "another session": async (page) => {
      await page.click(page.row("one"));
    },
    "a lost connection": async (page, core) => {
      core.gone = true;
      await page.poll();
    },
  };
  for (const [how, go] of Object.entries(leave)) {
    const core = new LongAgent();
    await opened(core, async (page) => {
      await openOlder(page);
      core.hold = true;
      await away(page, core);
      says(page, SENTENCES.reading);
      assert.deepEqual(core.waiting.map((w) => w.signal?.aborted), [false], how);
      await go(page, core);
      assert.deepEqual(core.waiting.map((w) => w.signal?.aborted), [true], `${how}: the read has ended`);
      const words = page.root.textContent;
      core.waiting[0]?.let();
      await page.poll();
      assert.equal(core.searches, 1, how);
      assert.equal(page.root.textContent, words, how);
      assert.ok(!words.includes("older gave xylophone"), how);
      if (how === "another call") {
        says(page, "later gave xylophone");
      }
    });
  }
});

test("a search for an agent's older call that the lost connection ended goes on once it's back", async () => {
  const core = new LongAgent();
  await opened(core, async (page) => {
    await openOlder(page);
    core.hold = true;
    await away(page, core);
    core.gone = true;
    await page.poll();
    says(page, SENTENCES.lostEmpty);
    core.gone = false;
    core.hold = false;
    await page.poll();
    says(page, "older gave xylophone");
  });
});

test("a search for an agent's older call asks again after a busy answer", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const core = new LongAgent();
  await opened(core, async (page) => {
    await openOlder(page);
    core.status = 503;
    await away(page, core);
    says(page, SENTENCES.reading);
    core.status = undefined;
    t.mock.timers.tick(400);
    await page.poll();
    says(page, "older gave xylophone");
    // Each part can be busy for a while, however many there are.
    core.busy = 3;
    await away(page, core);
    for (let i = 0; i < 10; i++) {
      t.mock.timers.tick(400);
      await page.poll();
    }
    says(page, "older gave xylophone");
    core.busy = 0;
    // Busy for good isn't asked for without end.
    core.status = 503;
    await away(page, core);
    for (let i = 0; i < 20; i++) {
      t.mock.timers.tick(400);
      await page.poll();
    }
    says(page, SENTENCES.unreadable);
    // Left while it waits to ask again, it asks no more.
    await away(page, core);
    const reads = core.reads.filter((q) => q.includes("before=")).length;
    await page.click(tab(page, "Steps"));
    core.reads = [];
    t.mock.timers.tick(400);
    await page.poll();
    assert.ok(reads > 0);
    assert.deepEqual(core.reads, []);
  });
});

test("a search for an agent's older call waits while the window is hidden", async () => {
  const core = new LongAgent();
  await opened(core, async (page) => {
    await openOlder(page);
    core.hold = true;
    await away(page, core);
    const turn = () => page.send(document as unknown as FakeElement, new FakeEvent("visibilitychange"));
    try {
      Reflect.set(document, "hidden", true);
      await turn();
      core.waiting[0]?.let();
      await page.poll();
      core.reads = [];
      await page.poll();
      assert.deepEqual(core.reads, [], "nothing is read");
      says(page, SENTENCES.reading);
    } finally {
      Reflect.deleteProperty(document, "hidden");
    }
    await turn();
    says(page, "older gave xylophone");
  });
});

test("a search for an agent's older call leaves the agent's rows and their place as they were", async () => {
  const core = new LongAgent();
  await opened(core, async (page) => {
    await openOlder(page);
    await away(page, core);
    says(page, "older gave xylophone");
    await page.click(tab(page, "Agents"));
    const text = inside(page).textContent;
    assert.ok(!text.includes("Ran the older tests"), "the latest part alone");
    assert.ok(text.includes("Ran the later tests"), text);
    const pane = one(page.root, "pane-body");
    pane.scrollTop = 40;
    await page.send(pane, new FakeEvent("scroll"));
    core.known.clear();
    core.reads = [];
    await page.click(tab(page, "Output"));
    says(page, "older gave xylophone");
    assert.equal(core.searches, 1, "it was searched for");
    await page.click(tab(page, "Agents"));
    assert.equal(inside(page).textContent, text);
    assert.equal(byClass(inside(page), "earlier-control").length, 1, "the earlier part is still to be loaded");
    assert.equal(pane.scrollTop, 40);
  });
});

test("a call that a long burst doesn't list is found without a search", async () => {
  const core = new LongAgent();
  await opened(core, async (page) => {
    await press(page, rowIn(inside(page), "Ran the later tests"));
    says(page, "later gave xylophone");
    // The burst goes on past what it lists, and bunki-core knows its first call all the same.
    core.record = [...core.record.slice(0, 5), { ...burst("n5", fact("next", "command", "Ran the next tests")), calls: 2 }];
    core.unlisted = ["later"];
    core.asked = [];
    await away(page, core);
    says(page, "later gave xylophone");
    const calls = core.asked.filter((a) => a.startsWith("call later"));
    assert.ok(calls.length > 1 && calls.every((a) => a === "call later of a1"), core.asked.join());
    assert.equal(core.searches, 0);
  });
});

test("an agent's running call that newer items pushed off the page shows its result, or can be searched for", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  for (const forgotten of [false, true]) {
    const core = new LongAgent();
    core.record = [...core.record.slice(0, 5), SLOW];
    core.running.add("slow");
    await opened(core, async (page) => {
      const pass = async () => {
        for (let i = 0; i < 8; i++) {
          t.mock.timers.tick(1000);
          await page.click(tab(page, "Output"));
        }
      };
      await press(page, rowIn(inside(page), "Ran the slow tests"));
      core.most = 2;
      core.record = [...core.record, ...["m1", "m2", "m3"].map((id): Item => ({ id, kind: "message", text: `Line ${id}.` }))];
      await pass();
      says(page, SENTENCES.agentNoResult);
      core.running.delete("slow");
      if (forgotten) {
        core.known.clear();
        await pass();
        assert.equal(core.searches, 0, "nothing is searched by itself");
        says(page, SENTENCES.unreadable);
        await press(page, one(page.root, "output-again"));
        assert.equal(core.searches, 1);
      } else {
        await pass();
      }
      says(page, "slow gave xylophone");
    });
  }
});

test("a session's open row is let go once an agent's is opened", async () => {
  await opened(new AgentCalls(), async (page) => {
    await press(page, rowIn(one(page.root, "main"), "Ran the session's tests"));
    assert.deepEqual(marked(one(page.root, "main")), ["Ran the session's tests"]);
    await page.click(tab(page, "Agents"));
    await press(page, rowIn(inside(page), "Ran the reader's tests"));
    assert.deepEqual(marked(one(page.root, "main")), READERS, "the agent's row alone");
  });
});

const foldPane = (page: Page) => elements(one(page.root, "topbar")).filter((e) => e.localName === "button").at(-1) as FakeElement;
const fromList = (page: Page, name: string) => byClass(inside(page), "agent-row").find((e) => e.textContent.includes(name)) as FakeElement;

test("one row at most is marked, the one opened last, on every tab", async () => {
  await opened(new AgentCalls(), async (page) => {
    const main = one(page.root, "main");
    assert.deepEqual(marked(main), READERS);
    await press(page, rowIn(main, "Ran the session's tests"));
    assert.deepEqual(marked(main), OWN, "an output after an agent");
    for (const name of ["Agents", "Steps", "Output"]) {
      await page.click(tab(page, name));
      assert.deepEqual(marked(main), OWN, `the output's row, on ${name}`);
    }
    await press(page, rowIn(main, "check the readers"));
    assert.deepEqual(marked(main), READERS, "an agent after an output");
    for (const name of ["Output", "Steps", "Agents"]) {
      await page.click(tab(page, name));
      assert.deepEqual(marked(main), READERS, `the agent's row, on ${name}`);
    }
    // What the pane shows on return stays as it was: the output is still there.
    await page.click(tab(page, "Output"));
    assert.ok(inside(page).textContent.includes("mine gave xylophone"), inside(page).textContent);
    await page.click(tab(page, "Agents"));
    assert.ok(inside(page).textContent.includes("Said by a1."));

    // Back on the list of agents the agent's row stays marked, and no older one is.
    const toList = elements(inside(page)).find((e) => e.getAttribute("aria-label") === "All agents") as FakeElement;
    await press(page, toList);
    assert.deepEqual(marked(main), READERS, "beside the list of agents");

    // An agent opened from that list counts as opened last, with a row here or without.
    await press(page, rowIn(main, "Ran the session's tests"));
    await page.click(tab(page, "Agents"));
    await press(page, fromList(page, "look for tests"));
    assert.deepEqual(marked(main), [], "its call has no row in this conversation");
    await press(page, elements(inside(page)).find((e) => e.getAttribute("aria-label") === "All agents") as FakeElement);
    await press(page, fromList(page, "check the readers"));
    assert.deepEqual(marked(main), READERS, "opened from the list");
  });
});

test("a file picked in the Output tab counts as opened last, the session's or an agent's, and the way back to the files doesn't", async () => {
  const core = new AgentCalls();
  const own = ["src/c.ts", "src/d.ts"].map((file, i) => fact(`g${i}`, "read", `Read ${file}`, { files: [file], file_count: 1 }));
  core.own.push(burst("b2", ...own));
  await opened(core, async (page) => {
    const main = one(page.root, "main");
    const pick = async () => press(page, byClass(page.root, "output-call")[1] as FakeElement);
    const files = ["Read 2 files"];

    await press(page, rowIn(main, "Read 2 files"));
    await press(page, rowIn(main, "check the readers"));
    await page.click(tab(page, "Output"));
    assert.deepEqual(marked(main), READERS, "the tab alone opens nothing");
    await pick();
    assert.ok(inside(page).textContent.includes("g1 gave xylophone"), inside(page).textContent);
    assert.deepEqual(marked(main), files, "the session's file");
    await press(page, rowIn(main, "check the readers"));
    await page.click(tab(page, "Output"));
    await press(page, back(page));
    assert.equal(byClass(page.root, "output-call").length, 2, "back at the files");
    assert.deepEqual(marked(main), READERS, "the way back opens nothing");

    // The files of an agent's row, once another agent was opened.
    await page.click(tab(page, "Agents"));
    await press(page, rowIn(inside(page), "Read 2 files"));
    assert.deepEqual(marked(main), READERS);
    await pick();
    assert.ok(inside(page).textContent.includes("f1 gave xylophone"), inside(page).textContent);
    assert.deepEqual(marked(main), READERS, "the row of the agent whose file it is");
    await press(page, back(page));
    await page.click(tab(page, "Agents"));
    await press(page, elements(inside(page)).find((e) => e.getAttribute("aria-label") === "All agents") as FakeElement);
    await press(page, fromList(page, "look for tests"));
    await page.click(tab(page, "Output"));
    assert.deepEqual(marked(main), [], "the other agent has no row here");
    await pick();
    assert.deepEqual(marked(main), READERS, "its agent was opened last again");
  });
});

test("no row is marked while the pane is folded, by hand or for want of room, and the mark is back with the pane", async () => {
  await opened(new AgentCalls(), async (page) => {
    const main = one(page.root, "main");
    for (const [words, marks] of [["check the readers", READERS], ["Ran the session's tests", OWN]] as const) {
      await press(page, rowIn(main, words));
      assert.deepEqual(marked(main), marks);
      const shows = inside(page).textContent;
      await page.click(foldPane(page));
      assert.equal(byClass(page.root, "pane").length, 0);
      assert.deepEqual(marked(main), [], `${words}, folded by hand`);
      await page.click(foldPane(page));
      assert.deepEqual(marked(main), marks, `${words}, opened again`);
      assert.equal(inside(page).textContent, shows, "the pane shows what it did");

      await page.resize(900);
      assert.equal(byClass(page.root, "pane").length, 0);
      assert.deepEqual(marked(main), [], `${words}, no room`);
      await page.resize(1600);
      assert.deepEqual(marked(main), marks, `${words}, room again`);
    }
  });
});

test("each session has its own row opened last, marked on the way back to it", async () => {
  await opened(new AgentCalls(), async (page) => {
    const main = () => one(page.root, "main");
    await page.click(page.row("one"));
    assert.deepEqual(marked(main()), [], "nothing was opened here");
    await press(page, rowIn(main(), "Ran the session's tests"));
    assert.deepEqual(marked(main()), OWN);
    await page.click(page.row("two"));
    assert.deepEqual(marked(main()), READERS);
    await page.click(page.row("one"));
    assert.deepEqual(marked(main()), OWN);
    await page.click(foldPane(page));
    await page.click(page.row("two"));
    assert.deepEqual(marked(main()), [], "the pane is folded");
  });
});

test("folding the pane and opening it draws no item of the conversation again", async (t) => {
  const counting: { localStorage: Pick<Storage, "getItem">; bunkiRedraws?: () => Redraws } = { localStorage: { getItem: (key) => (key === REDRAWS_KEY ? "1" : null) } };
  countRedraws(counting);
  t.after(() => countRedraws({ localStorage: { getItem: () => null } }));
  await opened(new AgentCalls(), async (page) => {
    for (const words of ["check the readers", "Ran the session's tests"]) {
      await press(page, rowIn(one(page.root, "main"), words));
      const items = () => ({ ...counting.bunkiRedraws?.()["item"] });
      const before = items();
      assert.ok("b" in before, "the session's item is counted");
      await page.click(foldPane(page));
      assert.equal(byClass(page.root, "pane").length, 0);
      assert.equal(items()["b"], before["b"], `${words}: drawn again by the fold`);
      await page.click(foldPane(page));
      assert.equal(items()["b"], before["b"], `${words}: drawn again by the opening`);
    }
  });
});

test("an agent's running call is asked for as the agent's", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const core = new AgentCalls();
  core.talks["a1"] = [SLOW];
  core.running.add("slow");
  await opened(core, async (page) => {
    await press(page, rowIn(inside(page), "Ran the slow tests"));
    core.asked = [];
    t.mock.timers.tick(1000);
    await page.click(tab(page, "Output"));
    const calls = core.asked.filter((a) => a.startsWith("call "));
    assert.ok(calls.length > 0 && calls.every((a) => a === "call slow of a1"), core.asked.join());
  });
});

test("where the pane has no room the way back from the agents leads to the call that opened them", async () => {
  await withPage({ width: 900, core: new AgentCalls() }, async (page) => {
    await page.click(page.row("two"));
    await press(page, rowIn(one(page.root, "main"), "Look around"));
    await press(page, one(page.root, "pane-back"));
    same(page.focused, rowIn(one(page.root, "main"), "Look around"), "the focus is on the row");
  });
});

// writes puts the person in the message box, in the middle of a sentence.
const writes = async (page: Page): Promise<FakeElement> => {
  const box = elements(page.root).find((e) => e.getAttribute("id") === "message-text");
  assert.ok(box !== undefined, "the message box is there");
  Reflect.set(box, "value", "half a sentence");
  await page.send(box, new FakeEvent("input"));
  box.focus();
  return box;
};

test("a person who writes in the message box stays there while an agent's call ends and as the tab changes", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const core = new AgentCalls();
  core.talks["a1"] = [SLOW];
  core.running.add("slow");
  await opened(core, async (page) => {
    await press(page, rowIn(inside(page), "Ran the slow tests"));
    same(page.focused, back(page), "the press itself moves the focus");
    const box = await writes(page);
    core.talks["a1"] = [burst("x2", fact("slow", "command", "Ran the slow tests"))];
    core.running.clear();
    for (let i = 0; i < 6; i++) {
      await act(async () => t.mock.timers.tick(1000));
      await page.poll();
    }
    assert.ok(inside(page).textContent.includes("slow gave xylophone"), inside(page).textContent);
    same(page.focused, box, "the call's end took the focus");
    // Pressed without the focus, as a browser that gives buttons none has it.
    for (const name of ["Agents", "Output", "Steps", "Output"]) {
      await page.click(tab(page, name));
      assert.equal(current(page), name);
      same(page.focused, box, `${name} took the focus`);
    }
  });
});

test("a session come back to with an agent's call open takes no focus, whatever was pressed before", async () => {
  await opened(new AgentCalls(), async (page) => {
    await press(page, rowIn(inside(page), "Ran the reader's tests"));
    await page.click(page.row("one"));
    await press(page, rowIn(one(page.root, "main"), "Ran the session's tests"));
    await press(page, page.row("two"));
    assert.ok(inside(page).textContent.includes("k1 gave xylophone"), inside(page).textContent);
    assert.ok(page.focused !== back(page), "the way back took the focus");
  });
});

test("reading isn't said for good of a running call whose agent can't be read any more", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const core = new AgentCalls();
  core.talks["a1"] = [SLOW];
  core.running.add("slow");
  const plain = core.fetch;
  let fails = false;
  Reflect.set(core, "fetch", async (input: string, init?: RequestInit) => (fails && input.includes("/agents/a1/conversation") ? new Response("{}", { status: 500 }) : plain(input, init)));
  await opened(core, async (page) => {
    await press(page, rowIn(inside(page), "Ran the slow tests"));
    await page.click(page.row("one"));
    fails = true;
    await page.click(page.row("two"));
    await act(async () => t.mock.timers.tick(1000));
    assert.ok(!inside(page).textContent.includes(SENTENCES.reading), inside(page).textContent);
    assert.ok(!inside(page).textContent.includes(SENTENCES.running), inside(page).textContent);
  });
});

test("a call of an agent opens beside the session's call of the same id", async () => {
  // An agent that starts with the session's conversation has its calls too.
  const core = new AgentCalls();
  core.own = [...core.own, burst("b2", fact("k1", "command", "Ran it for the session"))];
  await opened(core, async (page) => {
    const main = one(page.root, "main");
    await press(page, rowIn(main, "Ran it for the session"));
    assert.deepEqual(marked(main), ["Ran it for the session"]);
    await page.click(tab(page, "Agents"));
    core.asked = [];
    await press(page, rowIn(inside(page), "Ran the reader's tests"));
    assert.ok(core.asked.includes("call k1 of a1"), core.asked.join());
    assert.ok(one(page.root, "output-title").textContent.includes("Ran the reader's tests"), inside(page).textContent);
    assert.equal(back(page).getAttribute("aria-label"), TO_AGENT);
    assert.deepEqual(marked(main), READERS, "the session's row isn't the open one");
  });
});

test("a call of an agent left while the window is hidden is waited for no more", async () => {
  const core = new AgentCalls();
  await opened(core, async (page) => {
    core.known.clear();
    // A wait that went on would never end: the window shows after so many looks.
    let looks = 0;
    Object.defineProperty(document, "hidden", { configurable: true, get: () => ++looks < 2000 });
    try {
      await press(page, rowIn(inside(page), "Ran the reader's tests"));
      await page.click(tab(page, "Steps"));
      assert.ok(looks > 0 && looks < 1000, `${looks} looks at the window`);
    } finally {
      Reflect.deleteProperty(document, "hidden");
    }
  });
});

const three = [...files, fact("f2", "read", "Read src/c.ts", { files: ["src/c.ts"], file_count: 1 })];
const inMain = (page: Page) => one(page.root, "main");
const pass = async (t: TestContext, page: Page, n = 6) => {
  for (let i = 0; i < n; i++) {
    await act(async () => t.mock.timers.tick(1000));
    await page.poll();
  }
};
const names = (page: Page) => byClass(page.root, "output-call").map((e) => e.textContent);
const saysNot = (page: Page, words: string) => assert.ok(!inside(page).textContent.includes(words), inside(page).textContent);
// over answers some reads otherwise, as long as how gives something.
const over = (core: AgentCalls, how: (input: string) => Response | Promise<Response> | undefined) => {
  const plain = core.fetch;
  Reflect.set(core, "fetch", async (input: string, init?: RequestInit) => how(input) ?? plain(input, init));
};
const bad = () => new Response("{}", { status: 500 });

const twoRun = burst("x3", ...files.map((f) => ({ ...f, state: "running" as const })));
const CANT = "Can't tell how it ended";

test("with its conversation's reading failed, a session's row and the tab's list say the same of a call", async () => {
  const core = new AgentCalls();
  core.own = [burst("b", ...files.map((f) => ({ ...f, state: "running" as const })))];
  let fails = false;
  over(core, (input) => (fails && input.includes("/two/conversation") ? bad() : undefined));
  await withPage({ width: 1600, core }, async (page) => {
    await page.click(page.row("two"));
    await press(page, rowIn(inMain(page), "2 files"));
    fails = true;
    await page.poll();
    await page.poll();
    const row = rowIn(inMain(page), "2 files").textContent;
    assert.ok(!/running/i.test(row), row);
    assert.ok(!names(page).join().includes("Running"), `row says ${row}; the tab ${names(page).join()}`);
  });
});

test("reading isn't said for good of a running call whose conversation can't be read", async () => {
  const core = new AgentCalls();
  core.own = [SLOW];
  core.running.add("slow");
  let fails = false;
  over(core, (input) => (fails && input.includes("/two/conversation") ? bad() : undefined));
  await withPage({ width: 1600, core }, async (page) => {
    await page.click(page.row("two"));
    await press(page, rowIn(inMain(page), "Ran the slow tests"));
    await page.click(page.row("one"));
    fails = true;
    await page.click(page.row("two"));
    for (let i = 0; i < 5; i++) await page.poll();
    saysNot(page, SENTENCES.reading);
  });
});

test("a call that alone left its row keeps its text, and no row is marked", async () => {
  const core = new AgentCalls();
  core.own = [burst("b", ...three)];
  await withPage({ width: 1600, core }, async (page) => {
    await page.click(page.row("two"));
    await press(page, rowIn(inMain(page), "Read 3 files"));
    await press(page, byClass(page.root, "output-call")[1] as FakeElement);
    core.own = [burst("b", three[0] as CallFact, three[2] as CallFact)];
    await page.poll();
    says(page, "f1 gave xylophone");
    assert.deepEqual(marked(inMain(page)), []);
  });
});

test("the way back to a row that isn't folded leaves its run folded", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const steps = Array.from({ length: 8 }, (_, i) => fact(`s${i}`, "command", `Ran step ${i}.`));
  const core = new AgentCalls();
  core.talks["a1"] = [burst("x2", ...steps)];
  await opened(core, async (page) => {
    await press(page, rowIn(inside(page), "Ran step 3."));
    await press(page, back(page));
    assert.deepEqual(marked(inside(page)), ["Ran step 3."]);
    says(page, "Show 3 earlier");
  });
});

test("with the list of agents unreadable or empty an agent's call isn't said to run", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  for (const how of ["unreadable", "empty"]) {
    const core = new AgentCalls();
    core.talks["a1"] = [twoRun];
    let fails = false;
    over(core, (input) => (fails && input.endsWith("/agents") ? bad() : undefined));
    await opened(core, async (page) => {
      await press(page, rowIn(inside(page), "2 files"));
      assert.deepEqual(names(page), ["src/a.ts Running", "src/b.ts Running"]);
      if (how === "empty") {
        core.agents = [];
      } else {
        fails = true;
      }
      await pass(t, page, 12);
      assert.deepEqual(names(page), [`src/a.ts ${CANT}`, `src/b.ts ${CANT}`], how);
    });
  }
});

test("a session whose record is gone, or that can't take messages, has no call said to run in the tab", async () => {
  for (const how of ["nothing", "gone"]) {
    const core = new AgentCalls();
    core.own = [burst("b", ...files.map((f) => ({ ...f, state: "running" as const })))];
    let off = false;
    over(core, (input) =>
      off && how === "nothing" && input.includes("/two/conversation") ? new Response(JSON.stringify({ schema: "bunki.conversation/v1", task: { id: "two", name: "two" }, status: "nothing_recorded", items: [] })) : undefined,
    );
    await withPage({ width: 1600, core }, async (page) => {
      await page.click(page.row("two"));
      await press(page, rowIn(inMain(page), "2 files"));
      assert.deepEqual(names(page), ["src/a.ts Running", "src/b.ts Running"]);
      off = true;
      if (how === "gone") {
        core.tasks = core.tasks.map((x) => (x.id === "two" ? { ...x, can_message: false, message_reason: "transcript-gone" } : x));
      }
      await page.poll();
      assert.ok(!/running/i.test(rowIn(inMain(page), "2 files").textContent), how);
      assert.deepEqual(names(page), [`src/a.ts ${CANT}`, `src/b.ts ${CANT}`], how);
    });
  }
});

test("an agent that left the list while another works has no call said to run", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const core = new AgentCalls();
  core.talks["a1"] = [SLOW];
  core.running.add("slow");
  await opened(core, async (page) => {
    await press(page, rowIn(inside(page), "Ran the slow tests"));
    core.agents = [{ id: "a2", name: "look for tests", call: "elsewhere", state: "working" }];
    await pass(t, page, 12);
    says(page, SENTENCES.agentNoResult);
    saysNot(page, SENTENCES.running);
  });
});

test("an agent's call goes by its own agent while another is the opened one", async () => {
  for (const [mine, other] of [["working", "finished"], ["finished", "working"]] as const) {
    const core = new AgentCalls();
    core.agents = [{ id: "a1", name: "check the readers", call: "c1", state: mine }, { id: "a2", name: "look for tests", call: "elsewhere", state: other }];
    core.talks["a1"] = [SLOW];
    core.running.add("slow");
    await opened(core, async (page) => {
      await press(page, rowIn(inside(page), "Ran the slow tests"));
      await page.click(tab(page, "Agents"));
      await press(page, one(inside(page), "head-button"));
      await press(page, rowIn(page.root, "check the readers"));
      await press(page, one(inside(page), "head-button"));
      await press(page, byClass(page.root, "agent-row").find((e) => e.textContent.includes("look for tests")) as FakeElement);
      await page.click(tab(page, "Output"));
      says(page, "Ran the slow tests");
      says(page, mine === "working" ? SENTENCES.running : SENTENCES.agentNoResult);
    });
  }
});

test("another session's output begins at its top", async () => {
  const core = new AgentCalls();
  await withPage({ width: 1600, core }, async (page) => {
    for (const id of ["one", "two"]) {
      await page.click(page.row(id));
      await press(page, rowIn(inMain(page), "Ran the session's tests"));
    }
    one(page.root, "pane-body").scrollTop = 40;
    await page.click(page.row("one"));
    says(page, "mine gave xylophone");
    assert.equal(one(page.root, "pane-body").scrollTop || 0, 0);
  });
});

// passes lets n seconds go by, and nothing else has the page read.
const passes = async (t: TestContext, n: number) => {
  for (let i = 0; i < n; i++) {
    await act(async () => t.mock.timers.tick(1000));
    await settle();
  }
};
const hide = async (page: Page, hidden: boolean) => {
  if (hidden) {
    Reflect.set(document, "hidden", true);
  } else {
    Reflect.deleteProperty(document, "hidden");
  }
  await page.send(document as unknown as FakeElement, new FakeEvent("visibilitychange"));
};

for (const how of ["fails", "can't tell"]) {
  test(`one read of the call that ${how} before the search isn't taken to say that the record lost it`, async () => {
    const core = new LongAgent();
    let reads: number | undefined;
    over(core, (input) => {
      if (reads === undefined || !input.includes("/calls/older") || ++reads !== 2) {
        return undefined;
      }
      return how === "fails" ? bad() : new Response(JSON.stringify({ schema: "bunki.call/v1", session: "two", agent: "a1", call: "older", status: "unreadable" }));
    });
    await opened(core, async (page) => {
      await openOlder(page);
      reads = 0;
      await away(page, core);
      says(page, SENTENCES.unreadable);
      await press(page, one(page.root, "output-again"));
      says(page, "older gave xylophone");
    });
  });
}

test("a running call that couldn't be read is said to be read while Try again searches", async () => {
  const core = new LongAgent();
  core.record[1] = burst("n1", fact("older", "command", "Ran the older tests", { state: "running" }));
  let bad = false;
  over(core, (path) => (bad && path.includes("/calls/older") ? (new Response(JSON.stringify({ schema: "bunki.call/v1", session: "two", agent: "a1", call: "older", status: "unreadable" }))) : undefined));
  await opened(core, async (page) => {
    await openOlder(page);
    bad = true;
    await away(page, core);
    says(page, SENTENCES.unreadable);
    bad = false;
    core.hold = true;
    core.known.clear();
    await press(page, one(page.root, "output-again"));
    assert.equal(core.searches, 1, "it searches");
    says(page, SENTENCES.reading);
  });
});

test("a running call off the page shows its result also when its agent ends with it", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const core = new LongAgent();
  core.record = [...core.record.slice(0, 5), SLOW];
  core.running.add("slow");
  let armed = false;
  let ended = false;
  // An ask for the call is answered that it has no result yet. Then the call ends, its agent
  // ends, and the answer about the agents comes, all before the next ask, a second later.
  const plain = core.fetch;
  Reflect.set(core, "fetch", async (input: string, init?: RequestInit) => {
    if (armed && !ended && input.endsWith("two/agents")) {
      for (let i = 0; i < 10; i++) await new Promise<void>((r) => setImmediate(r));
      ended = true;
      core.running.delete("slow");
      core.agents = core.agents.map((a) => ({ ...a, state: "finished" }));
    }
    return plain(input, init);
  });
  await opened(core, async (page) => {
    await press(page, rowIn(inside(page), "Ran the slow tests"));
    core.most = 2;
    core.record = [...core.record, ...["m1", "m2", "m3"].map((id): Item => ({ id, kind: "message", text: `Line ${id}.` }))];
    await passes(t, 4);
    says(page, SENTENCES.agentNoResult);
    armed = true;
    await passes(t, 20);
    assert.ok(ended, "the agent has ended");
    says(page, "slow gave xylophone");
  });
});

test("a call left while the window is hidden doesn't keep the page busy", async () => {
  const core = new AgentCalls();
  await opened(core, async (page) => {
    core.known.clear();
    let looks = 0;
    let counts = false;
    Object.defineProperty(document, "hidden", { configurable: true, get: () => !counts || ++looks < 20000 });
    try {
      await press(page, rowIn(inside(page), "Ran the reader's tests"));
      says(page, SENTENCES.reading);
      counts = true;
      await page.click(tab(page, "Steps"));
      assert.ok(looks < 1000, `the page looked ${looks} times whether it's hidden, without a pause`);
    } finally {
      Reflect.deleteProperty(document, "hidden");
    }
  });
});

test("a search goes on, once, when the list of agents comes in the middle of it", async () => {
  const core = new LongAgent();
  let holds = false;
  let let_: (() => void) | undefined;
  const plain = core.fetch;
  Reflect.set(core, "fetch", async (input: string, init?: RequestInit) => {
    if (holds && input.endsWith("two/agents")) await new Promise<void>((r) => (let_ = r));
    return plain(input, init);
  });
  await opened(core, async (page) => {
    await openOlder(page);
    core.hold = true;
    holds = true;
    await away(page, core);
    assert.equal(core.searches, 1);
    assert.ok(let_ !== undefined, "the agents are still being read");
    await act(async () => let_?.());
    assert.equal(core.searches, 1, "started over");
    assert.deepEqual(core.waiting.map((w) => w.signal?.aborted), [false]);
  });
});

test("the text of an older call stays when its agent ends", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const core = new LongAgent();
  await opened(core, async (page) => {
    await openOlder(page);
    await away(page, core);
    says(page, "older gave xylophone");
    core.known.clear();
    core.agents = core.agents.map((a) => ({ ...a, state: "finished" }));
    await passes(t, 12);
    says(page, "older gave xylophone");
  });
});

test("a record found empty by the search has lost the call", async () => {
  const core = new LongAgent();
  over(core, (path) => (path.endsWith(SEARCH) ? (new Response(JSON.stringify({ schema: "bunki.agent/v1", agent: "a1", task: { id: "two", name: "two" }, status: "ok", items: [] }))) : undefined));
  await opened(core, async (page) => {
    await openOlder(page);
    await away(page, core);
    says(page, SENTENCES.agentNotInRecord);
  });
});

test("a running call that a long burst doesn't list goes on being asked for after bunki-core forgot it", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const core = new LongAgent();
  core.record = [...core.record.slice(0, 5), SLOW];
  core.running.add("slow");
  await opened(core, async (page) => {
    await press(page, rowIn(inside(page), "Ran the slow tests"));
    core.record = [...core.record.slice(0, 5), { ...burst("x2", fact("next", "command", "Ran the next tests")), calls: 2 }];
    await passes(t, 4);
    core.unlisted = ["slow"];
    core.known.clear();
    await passes(t, 4);
    core.running.delete("slow");
    await passes(t, 4);
    says(page, "slow gave xylophone");
    assert.equal(core.searches, 0);
  });
});

test("a list whose first change went and whose second failed says so once its row has left", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const core = new AgentCalls();
  const edit = (i: number, state: CallFact["state"]) => fact(`e${i}`, "change", `Edited src/e${i}.ts`, { files: [`src/e${i}.ts`], file_count: 1, state });
  core.talks["a1"] = [burst("x3", edit(0, "running"), edit(1, "running"))];
  await opened(core, async (page) => {
    await press(page, byClass(inside(page), "call-row")[0] as FakeElement);
    assert.equal(byClass(page.root, "output-call").length, 2);
    await goesOn(t, page, core, burst("x3", edit(1, "failed")));
    const before = inside(page).textContent;
    await goesOn(t, page, core, { id: "x9", kind: "message", text: "Something else." });
    assert.equal(inside(page).textContent, before);
  });
});

test("a search left while it waits after a busy answer starts anew when it's come back to", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const core = new LongAgent();
  await opened(core, async (page) => {
    await openOlder(page);
    core.status = 503;
    await away(page, core);
    says(page, SENTENCES.reading);
    await page.click(tab(page, "Steps"));
    core.status = undefined;
    await page.click(tab(page, "Output"));
    await act(async () => t.mock.timers.tick(400));
    says(page, "older gave xylophone");
  });
});

test("a hidden window shown again doesn't say the agent couldn't be read", async () => {
  const core = new AgentCalls();
  let hold = false;
  over(core, (path) => (hold && path.includes("/agents/a1/conversation") ? new Promise<Response>(() => {}) : undefined));
  await opened(core, async (page) => {
    try {
      const before = inside(page).textContent;
      await hide(page, true);
      hold = true;
      await hide(page, false);
      await hide(page, true);
      await hide(page, false);
      assert.equal(inside(page).textContent, before);
    } finally {
      Reflect.deleteProperty(document, "hidden");
    }
  });
});

test("an agent that goes between two reads of an older call is said to be no longer listed", async () => {
  const core = new LongAgent();
  let reads: number | undefined;
  over(core, (input) => (reads !== undefined && input.includes("/calls/older") && ++reads > 1 ? new Response("{}", { status: 404 }) : undefined));
  await opened(core, async (page) => {
    await openOlder(page);
    reads = 0;
    await away(page, core);
    says(page, SENTENCES.agentNotListed);
    assert.equal(core.searches, 0);
  });
});

test("a double-click on the way back leads to the row's list and not on to the agent", async (t) => {
  // Both ways back lie at one place, one after the other. Nothing else has a place.
  const proto = FakeElement.prototype as unknown as { getBoundingClientRect?: (this: FakeElement) => unknown };
  proto.getBoundingClientRect = function () {
    const laid = [BACK, TO_AGENT].includes(this.getAttribute("aria-label") ?? "");
    return laid ? { top: 100, bottom: 130, left: 0, right: 30 } : { top: 0, bottom: 0, left: 0, right: 0 };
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
  await opened(new AgentCalls(), async (page) => {
    await press(page, rowIn(inside(page), "Read 2 files"));
    await press(page, byClass(page.root, "output-call")[1] as FakeElement);
    now += 5000;
    const strike = async () => {
      for (const type of ["pointerdown", "pointerup", "click"]) {
        await page.send(back(page), new FakeEvent(type, { clientX: 10, clientY: 110, timeStamp: now }));
      }
    };
    assert.equal(back(page).getAttribute("aria-label"), BACK);
    await strike();
    assert.equal(back(page).getAttribute("aria-label"), TO_AGENT);
    now += 200;
    await strike();
    assert.equal(current(page), "Output", "the second click leads nowhere");
    assert.equal(byClass(page.root, "output-call").length, 2);
    now += 1000;
    await strike();
    assert.equal(current(page), "Agents", "a later press goes back to the agent");
  });
});

test("an agent's output isn't drawn again while a person writes", async (t) => {
  const counting: { localStorage: Pick<Storage, "getItem">; bunkiRedraws?: () => Redraws } = { localStorage: { getItem: (key) => (key === REDRAWS_KEY ? "1" : null) } };
  countRedraws(counting);
  t.after(() => countRedraws({ localStorage: { getItem: () => null } }));
  await opened(new AgentCalls(), async (page) => {
    await press(page, rowIn(inside(page), "Ran the reader's tests"));
    assert.ok(inside(page).textContent.includes("k1 gave xylophone"), inside(page).textContent);
    const drawn = () => counting.bunkiRedraws?.()["output"];
    const before = drawn();
    assert.deepEqual(before, { k1: 1 });
    const box = await writes(page);
    for (const words of ["half a sentence, a", "half a sentence, an", "half a sentence, and"]) {
      Reflect.set(box, "value", words);
      await page.send(box, new FakeEvent("input"));
    }
    assert.deepEqual(drawn(), before);
  });
});

test("a search that meets a replaced record shows the call when that lists it", async () => {
  const core = new LongAgent();
  // Once the search has begun, what's before a place is answered with the end of a shorter record.
  over(core, (path) => {
    if (core.searches === 0 || !path.includes("/agents/a1/conversation?before=")) {
      return undefined;
    }
    core.known.add("older");
    return new Response(JSON.stringify({ schema: "bunki.agent/v1", agent: "a1", task: { id: "two", name: "two" }, status: "ok", items: [core.record[1]], start: "0", end: "1", earlier: false }));
  });
  await opened(core, async (page) => {
    await openOlder(page);
    await away(page, core);
    says(page, "older gave xylophone");
    assert.equal(core.searches, 1);
  });
});
