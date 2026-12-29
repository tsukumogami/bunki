// The selected task's workflow step, rendered into a fake DOM (see dom.ts)
// by the whole page, with a fake core answering the page's fetches with the
// documents bunki-core serves for the fixture.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { FETCH_TIMEOUT_MS, type Fetch } from "../src/api";
import { App, POLL_MS } from "../src/App";
import { withNeeds } from "./needsfake";
import { Conversation } from "../src/Conversation";
import { UNREADABLE_HISTORY, UNREADABLE_STEP } from "../src/StepLine";
import type { Conversation as ConversationDoc, Item, StepEntry, Steps, TaskEntry, TaskList as TaskListDoc } from "../src/types";
import { timeWords } from "../src/times";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

// The fixture's task and the row its fake koto lists (core/tools/fixture).
const TASK = "dispatch-fix-report";
// shown is a time as a line of the page has it.
const shown = (at: string) => timeWords(at, Date.now());
const LINE = `scope-report-export hop_prd last activity ${shown("2026-12-13T14:27:37.960Z")}`;

const list: TaskListDoc = {
  schema: "bunki.task-list/v1",
  mode: "listing",
  problems: [],
  tasks: [
    {
      id: TASK,
      name: "fix-report-export",
      created: "2026-11-30T10:00:00Z",
      agent: "claude",
      workspace_root: "/ws",
      mark: "working",
    },
  ],
};

const conversation: ConversationDoc = {
  schema: "bunki.conversation/v1",
  task: { id: TASK, name: "fix-report-export" },
  status: "ok",
  items: [{ id: "u1", kind: "prompt", time: "2026-11-30T10:00:05.12Z", text: "Fix the export.", request: true }],
};

const running: Steps = {
  schema: "bunki.steps/v1",
  task_id: TASK,
  status: "running",
  runs: [{ id: "scope-report-export", state: "hop_prd", last_activity: "2026-12-13T14:27:37.960Z" }],
};

function json(doc: unknown): Response {
  return new Response(JSON.stringify(doc), { status: 200, headers: { "Content-Type": "application/json" } });
}

// runLines are the lines of a step line's runs, the text of each run's line
// alone, apart from its history.
function runLines(line: FakeElement): string[] {
  return runItems(line).map((li) => {
    const span = li.childNodes.find((c): c is FakeElement => c instanceof FakeElement && c.hasClass("step-run"));
    assert.ok(span !== undefined, `a run's line in its own span: ${li.textContent}`);
    return span.textContent;
  });
}

// runItems are the step line's own items, one per run, leaving out the
// items of each run's history list.
function runItems(line: FakeElement): FakeElement[] {
  return line.childNodes.filter((c): c is FakeElement => c instanceof FakeElement && c.localName === "li");
}

// historyLists are the step history lists drawn under root.
function historyLists(root: FakeElement): FakeElement[] {
  return elements(root).filter((e) => e.localName === "ol" && e.hasClass("step-history-list"));
}

// core answers the list, the conversation and the step read; steps is what
// the step read answers, a document or a status code.
function core(steps: Steps | number): { fetch: Fetch; calls: string[] } {
  const calls: string[] = [];
  const fetch: Fetch = async (input) => {
    calls.push(input);
    switch (input) {
      case "/api/tasks":
        return json(list);
      case `/api/tasks/${TASK}/conversation?questions=1`:
        return json(conversation);
      case `/api/tasks/${TASK}/steps`:
        return typeof steps === "number" ? new Response("{}", { status: steps }) : json(steps);
    }
    return new Response("not found", { status: 404 });
  };
  return { fetch, calls };
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

// selected renders the page against fake, selects the fixture's task and
// returns the header, the parts of the lines under it, in order, and then the
// other parts of the section.
async function selected(fake: { fetch: Fetch }, body: (section: FakeElement[], text: string) => void): Promise<void> {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  try {
    await act(async () => {
      root.render(<App fetchFn={withNeeds(fake.fetch)} />);
    });
    await settle();
    const button = elements(container).find((e) => e.localName === "button" && e.hasClass("task") && e.textContent.includes("fix-report-export"));
    assert.ok(button !== undefined, container.textContent);
    await act(async () => {
      button.dispatchEvent(new FakeEvent("click"));
    });
    await settle();
    const section = elements(container).find((e) => e.hasClass("conversation"));
    assert.ok(section !== undefined, container.textContent);
    const kids = (el: FakeElement) => el.childNodes.filter((n): n is FakeElement => n instanceof FakeElement);
    const header = elements(container).filter((e) => e.hasClass("conversation-head"));
    const children = [...header, ...kids(section).flatMap((el) => (el.hasClass("conversation-top") ? kids(el).flatMap((lines) => (lines.hasClass("head-lines") ? kids(lines) : [lines])) : [el]))];
    body(children, container.textContent);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
}

test("selecting a task shows its running workflow's line between the header and the items", async () => {
  const fake = core(running);
  await selected(fake, (children, text) => {
    const kinds = children.map((c) => (c.localName === "div" ? c.className : c.localName + (c.hasClass("step-line") ? ".step-line" : "")));
    const header = kinds.indexOf("header");
    assert.ok(header >= 0, `a header: ${kinds.join(",")}`);
    assert.equal(kinds[header + 1], "ul.step-line", `the step line comes right after the header: ${kinds.join(",")}`);
    assert.deepEqual(
      kinds.slice(header, header + 4),
      ["header", "ul.step-line", "conversation-view", "conversation-foot"],
      `the items' column comes after the step line, then the message box, and nothing else does: ${kinds.join(",")}`,
    );
    const line = children[header + 1] as FakeElement;
    assert.deepEqual(runLines(line), [LINE]);
    assert.equal(text.split(LINE).length - 1, 1, "the line shows once");
    assert.ok(!/\d+\s*(of|\/)\s*\d+|%/.test(line.textContent), "no count of steps");
  });
  assert.ok(fake.calls.includes(`/api/tasks/${TASK}/steps`), fake.calls.join(","));
});

test("a step read that fails says the step can't be read, with no id, state or time", async () => {
  await selected(core(500), (children, text) => {
    const line = children.find((c) => c.hasClass("step-line"));
    assert.equal(line?.textContent, UNREADABLE_STEP);
    assert.ok(!text.includes("last activity"), text);
  });
});

test("an unreadable answer says the step can't be read", async () => {
  await selected(core({ schema: "bunki.steps/v1", task_id: TASK, status: "unreadable" }), (children) => {
    assert.equal(children.find((c) => c.hasClass("step-line"))?.textContent, UNREADABLE_STEP);
  });
});

test("an unreadable answer shows only the sentence, never a run it carries", async () => {
  const doc: Steps = { ...running, status: "unreadable" };
  await selected(core(doc), (children, text) => {
    const lines = children.filter((c) => c.hasClass("step-line"));
    assert.equal(lines.length, 1);
    assert.equal(lines[0]?.textContent, UNREADABLE_STEP);
    for (const shown of ["scope-report-export", "hop_prd", "last activity", "2026-12-13", "13 Dec"]) {
      assert.ok(!text.includes(shown), `${shown} in ${text}`);
    }
  });
});

test("running workflows show one line each, in the order the route gives", async () => {
  const doc: Steps = {
    schema: "bunki.steps/v1",
    task_id: TASK,
    status: "running",
    runs: [
      { id: "later", state: "hop_plan", last_activity: "2026-12-13T11:00:00.5Z" },
      { id: "a-run", state: "s1", last_activity: "2026-12-13T10:00:00Z" },
      { id: "b-run", state: "s2", last_activity: "2026-12-13T10:00:00Z" },
    ],
  };
  await selected(core(doc), (children) => {
    const lines = children.filter((c) => c.hasClass("step-line"));
    assert.equal(lines.length, 1);
    assert.deepEqual(
      runLines(lines[0] as FakeElement),
      [
        `later hop_plan last activity ${shown("2026-12-13T11:00:00.5Z")}`,
        `a-run s1 last activity ${shown("2026-12-13T10:00:00Z")}`,
        `b-run s2 last activity ${shown("2026-12-13T10:00:00Z")}`,
      ],
    );
  });
});

test("a task with no running workflow shows no step line", async () => {
  await selected(core({ schema: "bunki.steps/v1", task_id: TASK, status: "none" }), (children, text) => {
    assert.equal(children.filter((c) => c.hasClass("step-line")).length, 0);
    assert.ok(!text.includes("workflow"), text);
  });
});

test("the conversation renders without a step line when it's given none", () => {
  const html = renderToStaticMarkup(<Conversation name="fix-report-export" conversation={conversation} state="shown" />);
  assert.ok(!html.includes("step-line"), html);
  const shown = renderToStaticMarkup(
    <Conversation
      name="fix-report-export"
      conversation={conversation}
      state="shown"
      steps={{ status: "running", runs: running.runs ?? [] }}
    />,
  );
  assert.match(shown, /<div class="conversation-top"[^>]*><div class="head-lines"><ul class="step-line"[^>]*><li><span class="step-run">scope-report-export hop_prd last activity <time/);
});

// The rest of the file checks that the line stays true to the selected task
// as answers arrive late, out of order or not at all. StepCore is a fake core
// for two tasks whose answers are made from its fields when they're sent. A
// held path waits until it's released, so answers can be let go in any order;
// a hung path never answers, which the read's timeout ends.

const LOST = "Lost connection to bunki.";
const ALPHA = "t-a";
const BETA = "t-b";

// StepAnswer is what a step read answers: a document, a status code, a body
// that isn't JSON or a fetch that rejects.
type StepAnswer = Steps | number | "not-json" | "network";

function stepsPath(id: string): string {
  return `/api/tasks/${id}/steps`;
}

function convPath(id: string): string {
  return `/api/tasks/${id}/conversation?questions=1`;
}

function runsOf(id: string, ...runs: [string, string][]): Steps {
  return {
    schema: "bunki.steps/v1",
    task_id: id,
    status: "running",
    runs: runs.map(([run, state]) => ({ id: run, state, last_activity: "2026-12-13T14:27:37.960Z" })),
  };
}

function statusOf(id: string, status: "none" | "unreadable"): Steps {
  return { schema: "bunki.steps/v1", task_id: id, status };
}

function entry(id: string, name: string): TaskEntry {
  return { id, name, created: "2026-11-30T10:00:00Z", agent: "claude", workspace_root: "/ws", mark: "working" };
}

function said(id: string, text: string): Item {
  return { id, kind: "prompt", time: "2026-11-30T10:00:05Z", text, request: true };
}

class StepCore {
  tasks: TaskEntry[] = [entry(ALPHA, "alpha"), entry(BETA, "beta")];
  conversations = new Map<string, Item[]>([
    [ALPHA, [said("a1", "Alpha's prompt.")]],
    [BETA, [said("b1", "Beta's prompt.")]],
  ]);
  steps = new Map<string, StepAnswer>([
    [ALPHA, runsOf(ALPHA, ["alpha-run", "alpha_state"])],
    [BETA, runsOf(BETA, ["beta-run", "beta_state"])],
  ]);
  // listDown makes every list read fail, as when the core has stopped.
  listDown = false;
  calls: string[] = [];
  private holding = new Set<string>();
  private waiting = new Map<string, (() => void)[]>();
  private hanging = new Set<string>();

  readonly fetch: Fetch = async (input) => {
    this.calls.push(input);
    if (this.hanging.has(input)) {
      return new Promise<Response>(() => {});
    }
    if (this.holding.has(input)) {
      await new Promise<void>((resolve) => {
        this.waiting.set(input, [...(this.waiting.get(input) ?? []), resolve]);
      });
    }
    return this.answer(input);
  };

  hold(path: string): void {
    this.holding.add(path);
  }

  release(path: string): void {
    this.holding.delete(path);
    const waiting = this.waiting.get(path) ?? [];
    this.waiting.delete(path);
    for (const go of waiting) {
      go();
    }
  }

  hang(path: string): void {
    this.hanging.add(path);
  }

  stepCalls(id: string): number {
    return this.calls.filter((c) => c === stepsPath(id)).length;
  }

  private answer(path: string): Response {
    if (path === "/api/tasks") {
      if (this.listDown) {
        return new Response("internal error", { status: 500 });
      }
      return json({ schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: this.tasks } satisfies TaskListDoc);
    }
    for (const t of this.tasks) {
      if (path === convPath(t.id)) {
        const doc: ConversationDoc = {
          schema: "bunki.conversation/v1",
          task: { id: t.id, name: t.name },
          status: "ok",
          items: this.conversations.get(t.id) ?? [],
        };
        return json(doc);
      }
      if (path === stepsPath(t.id)) {
        const a = this.steps.get(t.id) ?? statusOf(t.id, "none");
        if (a === "network") {
          throw new TypeError("fetch failed");
        }
        if (a === "not-json") {
          return new Response("<html>not json</html>", { status: 200 });
        }
        return typeof a === "number" ? new Response("{}", { status: a }) : json(a);
      }
    }
    return new Response("not found", { status: 404 });
  }
}

interface StepPage {
  text(): string;
  // line is the step line's text, or null when there's no step line: the
  // sentence, or each run's line without its history, one per line.
  line(): string | null;
  // lists are the step history lists on the page, each with its items' text.
  lists(): string[][];
  // details are the step history disclosures on the page.
  details(): FakeElement[];
  header(): string;
  step(): string | undefined;
  tasksText(): string;
  itemsText(): string;
  select(name: string): Promise<void>;
  tick(ms: number): Promise<void>;
}

async function withSteps(
  t: TestContext,
  fake: StepCore,
  body: (page: StepPage) => Promise<void>,
  timers: ("setInterval" | "setTimeout")[] = ["setInterval"],
): Promise<void> {
  t.mock.timers.enable({ apis: timers });
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(<App fetchFn={withNeeds(fake.fetch)} />);
  });
  await settle();
  const byClass = (name: string) => elements(container).filter((e) => e.hasClass(name));
  const one = (name: string): FakeElement => {
    const found = byClass(name);
    assert.equal(found.length, 1, `one .${name}: ${container.textContent}`);
    return found[0] as FakeElement;
  };
  const page: StepPage = {
    text: () => container.textContent,
    line() {
      const lines = byClass("step-line");
      assert.ok(lines.length <= 1, `at most one step line: ${container.textContent}`);
      const line = lines[0];
      if (line === undefined) {
        return null;
      }
      return line.localName === "ul" ? runLines(line).join("\n") : line.textContent;
    },
    lists: () => historyLists(container).map((ol) => elements(ol).filter((e) => e.localName === "li").map((li) => li.textContent)),
    details: () => elements(container).filter((e) => e.localName === "details"),
    // The header names the step too, which a step read changes: this is the rest.
    header() {
      const h = one("conversation-head");
      assert.equal(h.localName, "header");
      return elements(h)
        .filter((e) => e.hasClass("head-name") || e.hasClass("mark"))
        .map((e) => e.textContent)
        .join(" ");
    },
    step() {
      return byClass("head-step")[0]?.textContent;
    },
    tasksText: () => one("tasks").textContent,
    itemsText: () => one("items").textContent,
    async select(name) {
      const button = elements(container).find(
        (e) =>
          e.localName === "button" &&
          e.childNodes.some((c) => c instanceof FakeElement && c.hasClass("task-name") && c.textContent === name),
      );
      assert.ok(button !== undefined, `a button for ${name}: ${container.textContent}`);
      await act(async () => {
        button.dispatchEvent(new FakeEvent("click"));
      });
      await settle();
    },
    async tick(ms) {
      await act(async () => {
        t.mock.timers.tick(ms);
      });
      await settle();
    },
  };
  try {
    await body(page);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
}

const ALPHA_LINE = `alpha-run alpha_state last activity ${shown("2026-12-13T14:27:37.960Z")}`;
const BETA_LINE = `beta-run beta_state last activity ${shown("2026-12-13T14:27:37.960Z")}`;

for (const order of ["earlier first", "later first"] as const) {
  test(`an answer for the task selected before is dropped (${order})`, async (t) => {
    const fake = new StepCore();
    fake.hold(stepsPath(ALPHA));
    fake.hold(stepsPath(BETA));
    await withSteps(t, fake, async (page) => {
      await page.select("alpha");
      await page.select("beta");
      assert.ok(page.header().includes("beta"), page.header());
      assert.equal(page.line(), null, "no line while beta's read is pending");
      const first = order === "earlier first" ? ALPHA : BETA;
      const second = order === "earlier first" ? BETA : ALPHA;
      fake.release(stepsPath(first));
      await settle();
      assert.ok(!page.text().includes("alpha-run"), page.text());
      fake.release(stepsPath(second));
      await settle();
      assert.equal(page.line(), BETA_LINE);
      assert.ok(!page.text().includes("alpha-run"), page.text());
    });
  });
}

test("switching tasks removes the line before the new task's read answers", async (t) => {
  const fake = new StepCore();
  await withSteps(t, fake, async (page) => {
    await page.select("alpha");
    assert.equal(page.line(), ALPHA_LINE);
    fake.hold(stepsPath(BETA));
    await page.select("beta");
    assert.equal(page.line(), null, page.text());
    assert.ok(!page.text().includes("alpha-run"), page.text());
    fake.release(stepsPath(BETA));
    await settle();
    assert.equal(page.line(), BETA_LINE);
  });
});

// Each lost-connection case: what the step read answered before, and what the
// line shows once the list read fails and the step read fails with it.
const lostCases: { name: string; before: StepAnswer; shown: string | null; lost: string | null }[] = [
  { name: "a line that showed runs shows the sentence", before: runsOf(ALPHA, ["alpha-run", "alpha_state"]), shown: ALPHA_LINE, lost: UNREADABLE_STEP },
  { name: "a line that showed the sentence keeps it", before: statusOf(ALPHA, "unreadable"), shown: UNREADABLE_STEP, lost: UNREADABLE_STEP },
  { name: "a line that showed the sentence after a failed read keeps it", before: 500, shown: UNREADABLE_STEP, lost: UNREADABLE_STEP },
  { name: "a task that showed no line still shows none", before: statusOf(ALPHA, "none"), shown: null, lost: null },
];

for (const c of lostCases) {
  test(`with the connection lost, ${c.name}`, async (t) => {
    const fake = new StepCore();
    fake.steps.set(ALPHA, c.before);
    await withSteps(t, fake, async (page) => {
      await page.select("alpha");
      assert.equal(page.line(), c.shown);

      // The core stops: the list read and the step read both fail.
      fake.listDown = true;
      fake.steps.set(ALPHA, "network");
      await page.tick(POLL_MS);
      assert.ok(page.text().includes(LOST), page.text());
      assert.equal(page.line(), c.lost);
      await page.tick(POLL_MS);
      assert.equal(page.line(), c.lost, "and stays so on the next poll");

      // The next successful step read replaces it.
      fake.listDown = false;
      fake.steps.set(ALPHA, runsOf(ALPHA, ["back", "after_lost"]));
      await page.tick(POLL_MS);
      assert.ok(!page.text().includes(LOST), page.text());
      assert.equal(page.line(), `back after_lost last activity ${shown("2026-12-13T14:27:37.960Z")}`);
    });
  });
}

test("a step read that fails before the list read does shows no sentence on an empty line", async (t) => {
  const fake = new StepCore();
  fake.steps.set(ALPHA, statusOf(ALPHA, "none"));
  await withSteps(t, fake, async (page) => {
    await page.select("alpha");
    assert.equal(page.line(), null);
    fake.listDown = true;
    fake.steps.set(ALPHA, "network");
    fake.hold("/api/tasks");
    await page.tick(POLL_MS);
    assert.equal(page.line(), null, "the failed step read waits for the list read");
    fake.release("/api/tasks");
    await settle();
    assert.ok(page.text().includes(LOST), page.text());
    assert.equal(page.line(), null, page.text());
  });
});

test("runs give way to the sentence when the list read fails, even before the step read answers", async (t) => {
  const fake = new StepCore();
  await withSteps(t, fake, async (page) => {
    await page.select("alpha");
    assert.equal(page.line(), ALPHA_LINE);
    fake.listDown = true;
    fake.hold(stepsPath(ALPHA));
    await page.tick(POLL_MS);
    assert.ok(page.text().includes(LOST), page.text());
    assert.equal(page.line(), UNREADABLE_STEP);
    fake.release(stepsPath(ALPHA));
    await settle();
  });
});

test("a successful step read while the connection is lost shows what it read", async (t) => {
  const fake = new StepCore();
  await withSteps(t, fake, async (page) => {
    await page.select("alpha");
    fake.listDown = true;
    fake.steps.set(ALPHA, "network");
    await page.tick(POLL_MS);
    assert.equal(page.line(), UNREADABLE_STEP);
    fake.steps.set(ALPHA, runsOf(ALPHA, ["alpha-run", "alpha_state"]));
    await page.tick(POLL_MS);
    assert.ok(page.text().includes(LOST), page.text());
    assert.equal(page.line(), ALPHA_LINE);
  });
});

test("a step read answering 404 removes the line", async (t) => {
  const fake = new StepCore();
  await withSteps(t, fake, async (page) => {
    await page.select("alpha");
    assert.equal(page.line(), ALPHA_LINE);
    fake.steps.set(ALPHA, 404);
    await page.tick(POLL_MS);
    assert.equal(page.line(), null, page.text());
    fake.steps.set(ALPHA, 500);
    await page.tick(POLL_MS);
    assert.equal(page.line(), UNREADABLE_STEP);
    fake.steps.set(ALPHA, 404);
    await page.tick(POLL_MS);
    assert.equal(page.line(), null, "a 404 removes the sentence too");
  });
});

const failures: { name: string; answer: StepAnswer }[] = [
  { name: "a 500", answer: 500 },
  { name: "the 503 of a busy core", answer: 503 },
  { name: "a 400", answer: 400 },
  { name: "a body that isn't JSON", answer: "not-json" },
  { name: "another schema", answer: { ...runsOf(ALPHA, ["alpha-run", "alpha_state"]), schema: "bunki.steps/v2" } as unknown as Steps },
  { name: "a fetch that rejects", answer: "network" },
];

for (const f of failures) {
  test(`${f.name} for the step read shows the sentence in place of the runs`, async (t) => {
    const fake = new StepCore();
    await withSteps(t, fake, async (page) => {
      await page.select("alpha");
      assert.equal(page.line(), ALPHA_LINE);
      fake.steps.set(ALPHA, f.answer);
      await page.tick(POLL_MS);
      assert.equal(page.line(), UNREADABLE_STEP);
      assert.ok(!page.text().includes(LOST), page.text());
      assert.ok(page.text().includes("Alpha's prompt."), page.text());
    });
  });
}

test("a step read the core never answers shows the sentence once it times out", async (t) => {
  const fake = new StepCore();
  fake.hang(stepsPath(ALPHA));
  await withSteps(
    t,
    fake,
    async (page) => {
      await page.select("alpha");
      assert.equal(page.line(), null, "nothing while the read is pending");
      await page.tick(FETCH_TIMEOUT_MS - 1);
      assert.equal(page.line(), null);
      await page.tick(1);
      assert.equal(page.line(), UNREADABLE_STEP);
      assert.ok(!page.text().includes(LOST), page.text());
    },
    ["setInterval", "setTimeout"],
  );
});

test("each poll reads the step once, none while a read is in flight, and shows a change by the next poll", async (t) => {
  const fake = new StepCore();
  await withSteps(t, fake, async (page) => {
    await page.select("alpha");
    assert.equal(fake.stepCalls(ALPHA), 1);
    await page.tick(POLL_MS);
    assert.equal(fake.stepCalls(ALPHA), 2);

    fake.steps.set(ALPHA, runsOf(ALPHA, ["alpha-run", "next_state"]));
    await page.tick(POLL_MS - 1);
    assert.equal(page.line(), ALPHA_LINE, "unchanged before the poll");
    await page.tick(1);
    assert.equal(fake.stepCalls(ALPHA), 3);
    assert.equal(page.line(), `alpha-run next_state last activity ${shown("2026-12-13T14:27:37.960Z")}`);

    fake.hold(stepsPath(ALPHA));
    await page.tick(POLL_MS);
    assert.equal(fake.stepCalls(ALPHA), 4);
    await page.tick(POLL_MS);
    await page.tick(POLL_MS);
    assert.equal(fake.stepCalls(ALPHA), 4, "no second read while one is in flight");
    fake.steps.set(ALPHA, runsOf(ALPHA, ["alpha-run", "held_state"]));
    fake.release(stepsPath(ALPHA));
    await settle();
    assert.equal(page.line(), `alpha-run held_state last activity ${shown("2026-12-13T14:27:37.960Z")}`);
    await page.tick(POLL_MS);
    assert.equal(fake.stepCalls(ALPHA), 5, "the next poll reads again");
    assert.equal(fake.stepCalls(BETA), 0, "only the selected task is read");
  });
});

test("a poll whose list read is still in flight still reads the step", async (t) => {
  const fake = new StepCore();
  await withSteps(t, fake, async (page) => {
    await page.select("alpha");
    fake.hold("/api/tasks");
    await page.tick(POLL_MS);
    const calls = fake.stepCalls(ALPHA);
    fake.steps.set(ALPHA, runsOf(ALPHA, ["alpha-run", "while_held"]));
    await page.tick(POLL_MS);
    assert.equal(fake.stepCalls(ALPHA), calls + 1);
    assert.equal(page.line(), `alpha-run while_held last activity ${shown("2026-12-13T14:27:37.960Z")}`);
    fake.release("/api/tasks");
    await settle();
  });
});

test("a held step read doesn't delay or change the task list or the conversation", async (t) => {
  const fake = new StepCore();
  await withSteps(t, fake, async (page) => {
    await page.select("alpha");
    fake.hold(stepsPath(ALPHA));
    fake.tasks = [...fake.tasks, entry("t-c", "gamma")];
    fake.conversations.set(ALPHA, [said("a1", "Alpha's prompt."), said("a2", "Alpha's second prompt.")]);
    await page.tick(POLL_MS);
    assert.ok(page.tasksText().includes("gamma"), page.tasksText());
    assert.ok(page.itemsText().includes("Alpha's second prompt."), page.itemsText());
    assert.ok(page.tasksText().includes("Working"), "marks still show");

    // Held over two more polls, the list and conversation keep updating.
    fake.conversations.set(ALPHA, [said("a1", "Alpha's prompt."), said("a2", "Alpha's second prompt."), said("a3", "Third.")]);
    await page.tick(POLL_MS);
    await page.tick(POLL_MS);
    assert.ok(page.itemsText().includes("Third."), page.itemsText());
    assert.ok(!page.text().includes(LOST), page.text());

    const tasks = page.tasksText();
    const items = page.itemsText();
    const header = page.header();
    const answers: StepAnswer[] = [runsOf(ALPHA, ["other", "x"]), statusOf(ALPHA, "unreadable"), 500];
    for (const answer of answers) {
      fake.steps.set(ALPHA, answer);
      fake.release(stepsPath(ALPHA));
      await settle();
      assert.equal(page.tasksText(), tasks);
      assert.equal(page.itemsText(), items);
      assert.equal(page.header(), header);
      assert.equal(page.step(), answer === answers[0] ? "Xx" : undefined);
      fake.hold(stepsPath(ALPHA));
      await page.tick(POLL_MS);
    }
    fake.release(stepsPath(ALPHA));
    await settle();
  });
});

// The rest of the file checks each run's step history: koto's entries, oldest
// first, under the run's line, or the sentence when the core left them out.

// HISTORY is koto's history for alpha's run, a state entered twice among it.
const HISTORY: StepEntry[] = [
  { state: "entry", entered_at: "2026-12-16T22:46:48.956Z" },
  { state: "alpha_state", entered_at: "2026-12-16T22:46:58.968Z" },
  { state: "review", entered_at: "2026-12-16T22:51:18.253Z" },
  { state: "alpha_state", entered_at: "2026-12-16T22:52:03.1Z" },
];
const HISTORY_ITEMS = [
  `entry entered ${shown("2026-12-16T22:46:48.956Z")}`,
  `alpha_state entered ${shown("2026-12-16T22:46:58.968Z")}`,
  `review entered ${shown("2026-12-16T22:51:18.253Z")}`,
  `alpha_state entered ${shown("2026-12-16T22:52:03.1Z")}`,
];

// withHistory is steps with history put on the run named run, or taken off
// it when history is undefined.
function withHistory(steps: Steps, run: string, history: StepEntry[] | undefined): Steps {
  return {
    ...steps,
    runs: (steps.runs ?? []).map((r) => {
      if (r.id !== run) {
        return r;
      }
      const { history: _, ...rest } = r;
      return history === undefined ? rest : { ...rest, history };
    }),
  };
}

const ALPHA_HISTORY = () => withHistory(runsOf(ALPHA, ["alpha-run", "alpha_state"]), "alpha-run", HISTORY);

test("a run's step history lists every state it entered with its time, oldest first, repeats kept", async (t) => {
  const fake = new StepCore();
  fake.steps.set(ALPHA, ALPHA_HISTORY());
  await withSteps(t, fake, async (page) => {
    await page.select("alpha");
    assert.equal(page.line(), ALPHA_LINE, "the run's line is unchanged");
    assert.deepEqual(page.lists(), [HISTORY_ITEMS]);
    const [details] = page.details();
    assert.ok(details !== undefined && page.details().length === 1, page.text());
    assert.ok(details.hasAttribute("open"), "the history starts open");
    const summary = details.childNodes.find((c): c is FakeElement => c instanceof FakeElement && c.localName === "summary");
    assert.equal(summary?.textContent, "Step history");
    const [ol] = historyLists(details);
    assert.ok(ol !== undefined);
    assert.equal(ol.getAttribute("aria-label"), "Step history of alpha-run");
    assert.equal(ol.getAttribute("tabindex"), "0", "a keyboard can reach the list to scroll it");
    assert.deepEqual(
      elements(ol)
        .filter((e) => e.localName === "time")
        .map((e) => [e.getAttribute("datetime"), e.textContent]),
      HISTORY.map((h) => [h.entered_at, shown(h.entered_at)]),
      "each time element carries koto's own string",
    );
    assert.ok(!page.text().includes(UNREADABLE_HISTORY), page.text());
  });
});

test("a run without a history says it can't be read and lists nothing", async (t) => {
  const fake = new StepCore();
  await withSteps(t, fake, async (page) => {
    await page.select("alpha");
    assert.equal(page.line(), ALPHA_LINE);
    assert.deepEqual(page.lists(), []);
    const [details] = page.details();
    assert.ok(details !== undefined && page.details().length === 1, page.text());
    assert.ok(details.hasAttribute("open"));
    assert.equal(details.textContent, `Step history${UNREADABLE_HISTORY}`);
  });
});

test("each run shows its own history or the sentence, beside the others", async (t) => {
  const fake = new StepCore();
  const two = runsOf(ALPHA, ["alpha-run", "alpha_state"], ["other-run", "first"]);
  fake.steps.set(ALPHA, withHistory(withHistory(two, "alpha-run", HISTORY), "other-run", undefined));
  await withSteps(t, fake, async (page) => {
    await page.select("alpha");
    assert.equal(page.line(), `${ALPHA_LINE}\nother-run first last activity ${shown("2026-12-13T14:27:37.960Z")}`);
    assert.deepEqual(page.lists(), [HISTORY_ITEMS]);
    assert.deepEqual(
      page.details().map((d) => d.textContent.endsWith(UNREADABLE_HISTORY)),
      [false, true],
    );
  });
});

test("an answer that loses a run's history swaps its list for the sentence, and one that brings it back swaps again", async (t) => {
  const fake = new StepCore();
  fake.steps.set(ALPHA, ALPHA_HISTORY());
  await withSteps(t, fake, async (page) => {
    await page.select("alpha");
    assert.deepEqual(page.lists(), [HISTORY_ITEMS]);
    fake.steps.set(ALPHA, runsOf(ALPHA, ["alpha-run", "alpha_state"]));
    await page.tick(POLL_MS);
    assert.equal(page.line(), ALPHA_LINE, "the line stays");
    assert.deepEqual(page.lists(), []);
    assert.ok(page.text().includes(UNREADABLE_HISTORY), page.text());
    fake.steps.set(ALPHA, ALPHA_HISTORY());
    await page.tick(POLL_MS);
    assert.deepEqual(page.lists(), [HISTORY_ITEMS]);
    assert.ok(!page.text().includes(UNREADABLE_HISTORY), page.text());
  });
});

test("a failed read, a 404, a switch and a lost connection each leave no history on the page", async (t) => {
  const fake = new StepCore();
  fake.steps.set(ALPHA, ALPHA_HISTORY());
  fake.steps.set(BETA, withHistory(runsOf(BETA, ["beta-run", "beta_state"]), "beta-run", [{ state: "beta_state", entered_at: "2026-12-16T01:00:00Z" }]));
  const none = (page: StepPage, when: string) => {
    assert.deepEqual(page.lists(), [], when);
    assert.deepEqual(page.details(), [], when);
    for (const shown of ["Step history", "entered", "2026-12-16"]) {
      assert.ok(!page.text().includes(shown), `${when}: ${shown} in ${page.text()}`);
    }
  };
  await withSteps(t, fake, async (page) => {
    await page.select("alpha");
    assert.deepEqual(page.lists(), [HISTORY_ITEMS]);

    fake.steps.set(ALPHA, 500);
    await page.tick(POLL_MS);
    assert.equal(page.line(), UNREADABLE_STEP);
    none(page, "after a failed read");

    fake.steps.set(ALPHA, ALPHA_HISTORY());
    await page.tick(POLL_MS);
    assert.deepEqual(page.lists(), [HISTORY_ITEMS]);
    fake.steps.set(ALPHA, 404);
    await page.tick(POLL_MS);
    assert.equal(page.line(), null);
    none(page, "after a 404");

    fake.steps.set(ALPHA, ALPHA_HISTORY());
    await page.tick(POLL_MS);
    assert.deepEqual(page.lists(), [HISTORY_ITEMS]);
    fake.hold(stepsPath(BETA));
    await page.select("beta");
    none(page, "after a switch, before the new read answers");
    fake.release(stepsPath(BETA));
    await settle();
    assert.deepEqual(page.lists(), [[`beta_state entered ${shown("2026-12-16T01:00:00Z")}`]]);

    await page.select("alpha");
    assert.deepEqual(page.lists(), [HISTORY_ITEMS]);
    fake.listDown = true;
    fake.steps.set(ALPHA, "network");
    await page.tick(POLL_MS);
    assert.ok(page.text().includes(LOST), page.text());
    assert.equal(page.line(), UNREADABLE_STEP);
    none(page, "with the connection lost");
  });
});

test("the history shows no count of steps", async (t) => {
  const fake = new StepCore();
  fake.steps.set(ALPHA, ALPHA_HISTORY());
  await withSteps(t, fake, async (page) => {
    await page.select("alpha");
    const line = elements(page.details()[0] as FakeElement);
    const text = (page.details()[0] as FakeElement).textContent;
    assert.ok(!/\d+\s*(of|\/)\s*\d+|%|\bmore\b/i.test(text.replace(/\d{4}-\d{2}-\d{2}T[\d:.]+Z/g, "")), text);
    assert.ok(!line.some((e) => e.localName === "progress" || e.localName === "meter"), "no progress or meter");
    assert.ok(!line.some((e) => e.localName === "a" || e.localName === "button"), "no more link");
  });
});

test("a folded history stays folded across polls, and a switch to another session and back opens it again", async (t) => {
  const fake = new StepCore();
  fake.steps.set(ALPHA, ALPHA_HISTORY());
  // Beta's run has the same id, so only the switch tells the two apart.
  fake.steps.set(BETA, withHistory(runsOf(BETA, ["alpha-run", "beta_state"]), "alpha-run", [{ state: "beta_state", entered_at: "2026-12-16T01:00:00Z" }]));
  await withSteps(t, fake, async (page) => {
    await page.select("alpha");
    const [details] = page.details();
    assert.ok(details !== undefined && details.hasAttribute("open"));
    // The person folds it, as a click on its summary does.
    details.removeAttribute("open");

    await page.tick(POLL_MS);
    fake.steps.set(ALPHA, withHistory(runsOf(ALPHA, ["alpha-run", "next_state"]), "alpha-run", [...HISTORY, { state: "next_state", entered_at: "2026-12-16T23:00:00Z" }]));
    await page.tick(POLL_MS);
    assert.equal(page.line(), `alpha-run next_state last activity ${shown("2026-12-13T14:27:37.960Z")}`, "the new answer shows");
    assert.equal(page.lists()[0]?.length, HISTORY.length + 1, "with its new entry");
    assert.ok(page.details()[0] === details, "it's in another disclosure");
    assert.ok(!details.hasAttribute("open"), "which stays folded across polls");

    await page.select("beta");
    const [beta] = page.details();
    assert.ok(beta !== undefined && beta !== details, page.text());
    assert.ok(beta.hasAttribute("open"), "another session's history starts open");

    await page.select("alpha");
    const [again] = page.details();
    assert.ok(again !== undefined && again.hasAttribute("open"), "and coming back opens it again");
  });
});

test("a read that removes the runs opens the history again when they come back", async (t) => {
  const fake = new StepCore();
  fake.steps.set(ALPHA, ALPHA_HISTORY());
  await withSteps(t, fake, async (page) => {
    await page.select("alpha");
    page.details()[0]?.removeAttribute("open");
    fake.steps.set(ALPHA, statusOf(ALPHA, "none"));
    await page.tick(POLL_MS);
    assert.deepEqual(page.details(), []);
    fake.steps.set(ALPHA, ALPHA_HISTORY());
    await page.tick(POLL_MS);
    assert.ok(page.details()[0]?.hasAttribute("open"), page.text());
  });
});
