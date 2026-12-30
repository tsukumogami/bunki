// The pane's Output tab in the whole page: where the way back and the focus go as a
// row changes under them, and what the tab says of a call as its answers come.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { SENTENCES } from "../src/output";
import { BACK, RUNNING_MS, TRY_AGAIN } from "../src/OutputTab";
import type { AgentFact, CallFact, Item } from "../src/types";
import { elements, FakeEvent, type FakeElement } from "./dom";
import { byClass, Core, one, same, withPage, type Page } from "./framepage";

const fact = (id: string, kind: CallFact["kind"], about: string, over: Partial<CallFact> = {}): CallFact => ({ id, kind, about, state: "done", ...over });
const burst = (id: string, ...list: CallFact[]): Item => ({ id, kind: "burst", calls: list.length, tools: ["Bash"], list });
const says = (id: string, text: string): Item => ({ id, kind: "message", text });
const FILES = ["src/a.ts", "src/b.ts", "src/c.ts"].map((file, i) => fact(`r${i}`, "read", `Read ${file}`, { files: [file], file_count: 1 }));
const [A, B, C] = FILES as [CallFact, CallFact, CallFact];
const RUN = fact("run", "command", "Ran the slow tests", { state: "running" });
const OWN = burst("b0", fact("c1", "agent", "Check the readers"));

// Answers is a bunki-core that gives each call the answer the test sets, for the
// session's conversation and for one agent's.
class Answers extends Core {
  own: Item[] = [];
  talk: Item[] = [];
  agents: AgentFact[] = [{ id: "a1", name: "check the readers", call: "c1", state: "working" }];
  // answers are what a call's read gives instead of its text, or a status code.
  answers = new Map<string, object | number>();
  asked: string[] = [];
  held: ((path: string) => boolean) | undefined;
  waiting: (() => void)[] = [];

  constructor() {
    super();
    const plain = this.fetch;
    const own: Fetch = async (input, init) => {
      const m = /^\/api\/tasks\/([^/]+)\/(.*)$/.exec(input);
      if (m === null || this.gone) {
        return plain(input, init);
      }
      if (this.held?.(m[2] ?? "") === true) {
        await new Promise<void>((go) => this.waiting.push(go));
      }
      const a = this.answer(m[1] ?? "", m[2] ?? "");
      return a === undefined ? plain(input, init) : typeof a === "number" ? new Response("{}", { status: a }) : new Response(JSON.stringify(a));
    };
    Reflect.set(this, "fetch", own);
  }

  async let(): Promise<void> {
    this.held = undefined;
    await act(async () => this.waiting.splice(0).forEach((go) => go()));
  }

  private answer(id: string, path: string): object | number | undefined {
    const task = { id, name: id };
    if (path === "agents") {
      return { schema: "bunki.agents/v1", task, status: "read", agents: this.agents };
    }
    if (path.startsWith("conversation")) {
      return { schema: "bunki.conversation/v1", task, status: "ok", items: this.own, start: "0", end: "9" };
    }
    if (path.startsWith("agents/a1/conversation")) {
      return { schema: "bunki.agent/v1", agent: "a1", task, status: "ok", items: this.talk, start: "0", end: "9" };
    }
    const m = /^calls\/([^?]+)(?:\?agent=(.*))?$/.exec(path);
    if (m === null) {
      return undefined;
    }
    const call = m[1] ?? "";
    this.asked.push(call);
    const over = this.answers.get(call) ?? {};
    if (typeof over === "number") {
      return over;
    }
    const doc = { schema: "bunki.call/v1", session: id, call, ...(m[2] === undefined ? {} : { agent: m[2] }), input: { parts: [{ label: "command", text: `run ${call}`, left_out: 0 }] } };
    return { ...doc, status: "ok", ...("status" in over ? {} : { result: { head: `${call} gave xylophone`, tail: "", left_out: 0, images: 0, others: 0, rest_gone: false } }), ...over };
  }
}
const NONE = { status: "no_result" };

const inside = (page: Page) => one(page.root, "pane-text");
const text = (page: Page) => inside(page).textContent;
const row = (root: FakeElement, words: string) => {
  const found = byClass(root, "call-row").find((e) => e.textContent.includes(words));
  assert.ok(found !== undefined, `a row that says ${words}`);
  return found;
};
const tab = (page: Page, name: string) => byClass(page.root, "pane-tab").find((e) => e.textContent === name) as FakeElement;
const names = (page: Page) => byClass(page.root, "output-call");
const back = (page: Page) => one(one(page.root, "output-title"), "head-button");
const box = (page: Page) => elements(page.root).find((e) => e.getAttribute("id") === "message-text") as FakeElement;
const onPage = (page: Page) => elements(page.root).includes(page.focused);
const press = async (page: Page, el: FakeElement) => {
  el.focus();
  await page.click(el);
};
const pass = async (t: TestContext, page: Page, n = 1) => {
  for (let i = 0; i < n; i++) {
    await act(async () => t.mock.timers.tick(RUNNING_MS));
    await page.send(one(page.root, "pane-text"), new FakeEvent("nothing"));
  }
};
async function opened(core: Answers, body: (page: Page) => Promise<void>): Promise<void> {
  await withPage({ width: 1600, core }, async (page) => {
    await page.click(page.row("two"));
    core.asked = [];
    await body(page);
  });
}

test("a row whose pressed call left the page: the way back leaves the focus in the pane", async () => {
  const core = new Answers();
  core.own = [burst("b1", ...FILES)];
  await opened(core, async (page) => {
    await press(page, row(page.root, "3 files"));
    await press(page, names(page)[0] as FakeElement);
    same(page.focused, back(page), "on the way back");
    core.own = [burst("b1", B, C)];
    await page.poll();
    await press(page, back(page));
    assert.deepEqual(names(page).map((e) => e.textContent), ["src/b.ts", "src/c.ts"]);
    assert.ok(onPage(page), "the focused element has left the page");
    same(page.focused, tab(page, "Output"), "the focus isn't on the tab");
  });
});

test("a row that was parted: the way back shows the calls of the row it was pressed in", async () => {
  const core = new Answers();
  core.own = [burst("b1", ...FILES)];
  await opened(core, async (page) => {
    await press(page, row(page.root, "3 files"));
    await press(page, names(page)[1] as FakeElement);
    core.own = [burst("b1", A), says("m0", "One."), burst("b2", B, C)];
    await page.poll();
    assert.ok(text(page).includes("r1 gave xylophone"), text(page));
    assert.equal(back(page).getAttribute("aria-label"), BACK);
    await press(page, back(page));
    assert.ok(!text(page).includes("r0 gave xylophone"), `another call's text: ${text(page)}`);
    assert.deepEqual(names(page).map((e) => e.textContent), ["src/b.ts", "src/c.ts"]);
  });
});

test("a row that was parted: the way back keeps the focus on the page", async () => {
  const core = new Answers();
  core.own = [burst("b1", ...FILES)];
  await opened(core, async (page) => {
    await press(page, row(page.root, "3 files"));
    await press(page, names(page)[1] as FakeElement);
    core.own = [burst("b1", A), says("m0", "One."), burst("b2", B, C)];
    await page.poll();
    await press(page, back(page));
    assert.ok(onPage(page), "the focused element has left the page");
  });
});

const writes = async (page: Page): Promise<FakeElement> => {
  Reflect.set(box(page), "value", "half a sentence");
  await page.send(box(page), new FakeEvent("input"));
  box(page).focus();
  return box(page);
};
// agentOpen is the page with the agent's conversation in the pane.
async function agentOpen(core: Answers, talk: Item[], body: (page: Page) => Promise<void>): Promise<void> {
  core.own = [OWN];
  core.talk = talk;
  await opened(core, async (page) => {
    await press(page, row(one(page.root, "main"), "check the readers"));
    await body(page);
  });
}
const polled = async (t: TestContext, page: Page) => {
  for (let i = 0; i < 6; i++) {
    await act(async () => t.mock.timers.tick(1000));
    await page.poll();
  }
};
const holdCalls = (path: string) => path.startsWith("calls/");

test("an agent's row that was parted: the way back shows the row's calls", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const core = new Answers();
  await agentOpen(core, [burst("b1", ...FILES)], async (page) => {
    await press(page, row(inside(page), "3 files"));
    await press(page, names(page)[1] as FakeElement);
    core.talk = [burst("b1", A), says("m0", "One."), burst("b2", B, C)];
    await polled(t, page);
    assert.ok(text(page).includes("r1 gave xylophone"), text(page));
    await press(page, back(page));
    assert.ok(!text(page).includes("r0 gave xylophone"), text(page));
  });
});

test("an agent's list that shrinks to one call takes no focus from the message box", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  for (const before of [true, false]) {
    const core = new Answers();
    await agentOpen(core, [burst("b1", ...FILES)], async (page) => {
      await press(page, row(inside(page), "3 files"));
      if (before) {
        await press(page, names(page)[0] as FakeElement);
      }
      core.talk = [burst("b1", B, C)];
      await polled(t, page);
      if (before) {
        await press(page, back(page));
      }
      assert.equal(names(page).length, 2);
      const at = await writes(page);
      core.talk = [burst("b1", C)];
      await polled(t, page);
      assert.ok(text(page).includes("r2 gave xylophone"), text(page));
      same(page.focused, at, `the focus left the message box, ${before}`);
    });
  }
});

test("a name with the focus stays the same call's when one before it goes", async () => {
  const core = new Answers();
  core.own = [burst("b1", ...FILES)];
  await opened(core, async (page) => {
    await press(page, row(page.root, "3 files"));
    (names(page)[1] as FakeElement).focus();
    core.own = [burst("b1", B, C)];
    await page.poll();
    assert.equal(page.focused.textContent, "src/b.ts");
  });
});

test("in the page a name leads to the way back and that to the name", async () => {
  const core = new Answers();
  core.own = [burst("b1", ...FILES)];
  await opened(core, async (page) => {
    await press(page, row(page.root, "3 files"));
    await press(page, names(page)[1] as FakeElement);
    same(page.focused, back(page), "on the way back");
    await press(page, back(page));
    same(page.focused, names(page)[1], "on the name");
  });
});

test("for an agent's row a name leads to the way back and that to the name", async () => {
  await agentOpen(new Answers(), [burst("b1", ...FILES)], async (page) => {
    await press(page, row(inside(page), "3 files"));
    await press(page, names(page)[1] as FakeElement);
    same(page.focused, back(page), "on the way back");
    await press(page, back(page));
    same(page.focused, names(page)[1], "on the name");
  });
});

test("who reads what a running call was given keeps the focus as its result comes", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const core = new Answers();
  core.own = [burst("b1", RUN)];
  core.answers.set("run", NONE);
  await opened(core, async (page) => {
    await press(page, row(page.root, "slow tests"));
    const given = one(page.root, "output-text");
    given.focus();
    core.answers.clear();
    await pass(t, page);
    assert.ok(text(page).includes("run gave xylophone"), text(page));
    same(page.focused, given, "the focus left the box");
    assert.ok(onPage(page), "the box is another one");
  });
});

test("after a pick in an agent's row, a change of tab takes no focus from the message box", async () => {
  await agentOpen(new Answers(), [burst("b1", ...FILES)], async (page) => {
    await press(page, row(inside(page), "3 files"));
    await press(page, names(page)[1] as FakeElement);
    const at = await writes(page);
    await page.click(tab(page, "Steps"));
    await page.click(tab(page, "Output"));
    same(page.focused, at, "the focus left the message box");
  });
});

test("after a way back to a row that's gone, the Agents tab takes no focus later", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const core = new Answers();
  await agentOpen(core, [burst("b1", C)], async (page) => {
    await press(page, row(inside(page), "c.ts"));
    core.talk = [says("m0", "One.")];
    await polled(t, page);
    await press(page, back(page));
    same(page.focused, tab(page, "Agents"), "on the tab");
    const at = await writes(page);
    await page.click(tab(page, "Steps"));
    await page.click(tab(page, "Agents"));
    same(page.focused, at, "the focus left the message box");
  });
});

test("a second press on an agent's open row moves the focus to the way back", async () => {
  await agentOpen(new Answers(), [burst("b1", C)], async (page) => {
    await press(page, row(inside(page), "c.ts"));
    await press(page, tab(page, "Agents"));
    await press(page, row(inside(page), "c.ts"));
    same(page.focused, back(page), "on the way back");
  });
});

const marks = (core: Answers, mark: "working" | "your_turn") => (core.tasks = core.tasks.map((x) => (x.id === "two" ? { ...x, mark } : x)));
const status = (page: Page) => elements(inside(page)).find((e) => e.getAttribute("role") === "status")?.textContent;

test("a call that ended otherwise is said to be read while it's read again", async () => {
  for (const state of ["background", "failed", "stopped"] as const) {
    const core = new Answers();
    core.own = [burst("b1", { ...RUN, state, size: 1 })];
    core.answers.set("run", NONE);
    await opened(core, async (page) => {
      await press(page, row(page.root, "slow tests"));
      core.held = holdCalls;
      core.own = [burst("b1", { ...RUN, state, size: 2 })];
      await page.poll();
      assert.equal(status(page), SENTENCES.reading, state);
      await core.let();
    });
  }
});

test("a call whose end isn't known isn't said to run", async () => {
  const core = new Answers();
  core.own = [burst("b1", { ...RUN, state: "unknown" })];
  core.answers.set("run", NONE);
  await opened(core, async (page) => {
    await press(page, row(page.root, "slow tests"));
    assert.equal(status(page), SENTENCES.noResult);
  });
});

test("a call in the background says so also when it's the person's turn", async () => {
  const core = new Answers();
  marks(core, "your_turn");
  core.own = [burst("b1", { ...RUN, state: "background" })];
  core.answers.set("run", NONE);
  await opened(core, async (page) => {
    await press(page, row(page.root, "slow tests"));
    assert.equal(status(page), SENTENCES.background);
  });
});

test("a change that went on in the background shows its answer", async () => {
  const core = new Answers();
  core.own = [burst("b1", { ...C, kind: "change", about: "Changed src/c.ts", state: "background" })];
  await opened(core, async (page) => {
    await press(page, row(page.root, "c.ts"));
    assert.ok(text(page).includes("r2 gave xylophone"), text(page));
  });
});

test("a call whose row grew and then left the page still leads to all of the row", async () => {
  const core = new Answers();
  core.own = [burst("b1", A)];
  await opened(core, async (page) => {
    await press(page, row(page.root, "a.ts"));
    core.own = [burst("b1", A, B)];
    await page.poll();
    core.own = [says("m0", "One.")];
    await page.poll();
    await press(page, back(page));
    assert.deepEqual(names(page).map((e) => e.textContent), ["src/a.ts", "src/b.ts"]);
  });
});

test("a running call that left the page while it showed is said to have left the record only once its part was read again", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const core = new Answers();
  core.own = [burst("b1", RUN)];
  core.answers.set("run", NONE);
  await opened(core, async (page) => {
    await press(page, row(page.root, "slow tests"));
    assert.equal(status(page), SENTENCES.running);
    core.own = [burst("b1", C)];
    await page.poll();
    assert.equal(status(page), SENTENCES.noResult);
    // bunki-core has forgotten the call, and knows it again once its part is read.
    core.answers.set("run", { status: "not_in_record" });
    core.held = (path) => {
      if (path.startsWith("conversation")) {
        core.answers.set("run", NONE);
      }
      return false;
    };
    await pass(t, page, 3);
    assert.equal(status(page), SENTENCES.noResult);
    core.held = undefined;
    core.answers.set("run", { status: "not_in_record" });
    await pass(t, page, 3);
    assert.equal(status(page), SENTENCES.notInRecord);
  });
});

const refuse = (core: Answers, on: () => boolean) => {
  const plain = core.fetch;
  const code = "credential-refused";
  Reflect.set(core, "fetch", async (input: string, init?: RequestInit) => (on() && input.includes("/calls/") ? new Response(JSON.stringify({ error: code, reason: code, code }), { status: 403 }) : plain(input, init)));
};

test("a refused read isn't said to be a record that's gone, and can be tried again", async () => {
  const core = new Answers();
  core.own = [burst("b1", C)];
  refuse(core, () => true);
  await opened(core, async (page) => {
    await press(page, row(page.root, "c.ts"));
    assert.equal(status(page), SENTENCES.unreadable);
    assert.ok(text(page).includes(TRY_AGAIN));
  });
});

test("a refused ask for a running call changes nothing", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const core = new Answers();
  core.own = [burst("b1", RUN)];
  core.answers.set("run", NONE);
  let on = false;
  refuse(core, () => on);
  await opened(core, async (page) => {
    await press(page, row(page.root, "slow tests"));
    on = true;
    await pass(t, page, 2);
    assert.equal(status(page), SENTENCES.running);
  });
});

const part = (label: string, value: string, left_out = 0) => ({ label, text: value, left_out });
test("a field that's left out whole is said, with its size", async () => {
  const core = new Answers();
  core.own = [burst("b1", { ...RUN, state: "done" })];
  core.answers.set("run", { input: { parts: [part("command", "", 5120)] } });
  await opened(core, async (page) => {
    await press(page, row(page.root, "slow tests"));
    assert.ok(text(page).includes("5 KB left out here"), text(page));
  });
});

test("a side of a change that's left out whole is said, with its size", async () => {
  const core = new Answers();
  core.own = [burst("b1", { ...C, kind: "change" })];
  core.answers.set("r2", { input: { parts: [part("removed", "", 5120), part("added", "x")] } });
  await opened(core, async (page) => {
    await press(page, row(page.root, "c.ts"));
    assert.ok(text(page).includes("5 KB left out here"), text(page));
  });
});

test("after Try again it says that it's reading, not that it couldn't", async () => {
  const core = new Answers();
  core.own = [burst("b1", C)];
  core.answers.set("r2", { status: "unreadable" });
  await opened(core, async (page) => {
    await press(page, row(page.root, "c.ts"));
    core.held = holdCalls;
    await press(page, one(page.root, "output-again"));
    assert.equal(status(page), SENTENCES.reading);
    await core.let();
  });
});

test("a running call isn't said to run right after the connection is back", async () => {
  const core = new Answers();
  core.own = [burst("b1", RUN)];
  core.answers.set("run", NONE);
  await opened(core, async (page) => {
    await press(page, row(page.root, "slow tests"));
    core.gone = true;
    await page.poll();
    assert.equal(status(page), SENTENCES.lost);
    core.held = holdCalls;
    core.gone = false;
    await page.poll();
    assert.equal(status(page), SENTENCES.reading);
    await core.let();
  });
});

test("a result of which only the end is there says what's left out", async () => {
  const core = new Answers();
  core.own = [burst("b1", C)];
  core.answers.set("r2", { result: { head: "", tail: "end", left_out: 5120, images: 0, others: 0, rest_gone: false } });
  await opened(core, async (page) => {
    await press(page, row(page.root, "c.ts"));
    assert.ok(text(page).includes("5 KB left out hereend"), text(page));
  });
});

test("as a running call ends nothing else is said between running and reading", async () => {
  const core = new Answers();
  core.own = [burst("b1", RUN)];
  core.answers.set("run", NONE);
  await opened(core, async (page) => {
    await press(page, row(page.root, "slow tests"));
    const el = elements(inside(page)).find((e) => e.getAttribute("role") === "status") as FakeElement;
    const said: string[] = [];
    const line = el.childNodes[0] as unknown as object;
    for (const [on, name] of [[el, "textContent"], [line, "nodeValue"], [line, "data"]] as [object, string][]) {
      let proto = on;
      while (proto !== null && Object.getOwnPropertyDescriptor(proto, name) === undefined) {
        proto = Object.getPrototypeOf(proto) as object;
      }
      const how = proto === null ? undefined : Object.getOwnPropertyDescriptor(proto, name);
      if (how?.set !== undefined) {
        Object.defineProperty(on, name, { configurable: true, get() { return how.get?.call(this) as string; }, set(v: string) { said.push(v); how.set?.call(this, v); } });
      }
    }
    core.held = holdCalls;
    core.own = [burst("b1", { ...RUN, state: "done" })];
    await page.poll();
    assert.equal(status(page), SENTENCES.reading);
    await core.let();
    assert.deepEqual(said.slice(0, 1), [SENTENCES.reading], said.join(" | "));
  });
});
