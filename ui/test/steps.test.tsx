// The steps of the selected task's workflows, in the pane's Steps tab, rendered
// into a fake DOM (see dom.ts) by the whole page, with a fake core answering the page's fetches with the
// documents bunki-core serves for the fixture.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { FETCH_TIMEOUT_MS, type Fetch } from "../src/api";
import { App, POLL_MS } from "../src/App";
import { withNeeds } from "./needsfake";
import { UNREADABLE_HISTORY, UNREADABLE_STEP } from "../src/StepLine";
import { NO_STEPS, STEPS_LOST } from "../src/StepsTab";
import type { Conversation as ConversationDoc, Item, StepEntry, Steps, TaskEntry, TaskList as TaskListDoc } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

// The fixture's task and the row its fake koto lists (core/tools/fixture).
const TASK = "dispatch-fix-report";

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
  runs: [
    {
      id: "scope-report-export",
      state: "hop_prd",
      last_activity: "2026-12-13T14:27:37.960Z",
      history: [
        { state: "first_look", entered_at: "2026-12-13T14:00:00Z" },
        { state: "hop_prd", entered_at: "2026-12-13T14:27:37.960Z" },
      ],
    },
  ],
};

function json(doc: unknown): Response {
  return new Response(JSON.stringify(doc), { status: 200, headers: { "Content-Type": "application/json" } });
}

const byClass = (root: FakeElement, name: string) => elements(root).filter((e) => e.hasClass(name));

// rawName is a step's name as koto has it, which the row's tip begins with.
const rawName = (row: FakeElement) => byClass(row, "step-tip")[0]?.childNodes[0]?.textContent ?? "";

// stepLists are the lists of steps under root, one per run: each step's name as
// koto has it, with koto's time when it has one.
function stepLists(root: FakeElement): string[][] {
  return byClass(root, "step-rows").map((ol) =>
    byClass(ol, "step-row").map((row) => {
      const at = elements(row).find((e) => e.localName === "time")?.getAttribute("datetime");
      return at ? `${rawName(row)} ${at}` : rawName(row);
    }),
  );
}

// tabWords is what the Steps tab under root says: each run with the step it's
// at, one per line, or the tab's sentence when it lists none.
function tabWords(root: FakeElement): string {
  const [body, ...more] = byClass(root, "pane-body");
  assert.ok(body !== undefined && more.length === 0, `one pane: ${root.textContent}`);
  const lists = byClass(body, "step-rows");
  if (lists.length === 0) {
    return body.textContent;
  }
  return lists
    .map((ol) => {
      const [now, ...others] = byClass(ol, "step-row").filter((row) => row.getAttribute("aria-current") === "step");
      assert.ok(now !== undefined && others.length === 0, `one step is the current one: ${ol.textContent}`);
      return `${ol.getAttribute("aria-label")?.replace("Steps of ", "")} ${rawName(now)}`;
    })
    .join("\n");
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

// toSteps picks the pane's Steps tab, which isn't the first one.
async function toSteps(root: FakeElement): Promise<void> {
  const [tab, ...more] = byClass(root, "pane-tab").filter((e) => e.textContent === "Steps");
  assert.ok(tab !== undefined && more.length === 0, `one Steps tab: ${root.textContent}`);
  await act(async () => {
    tab.dispatchEvent(new FakeEvent("click"));
  });
}

// selected renders the page against fake, selects the fixture's task, picks the
// Steps tab and hands over the main area, which has the conversation and its header, and the
// whole page.
async function selected(fake: { fetch: Fetch }, body: (conversation: FakeElement, page: FakeElement) => void): Promise<void> {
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
    assert.ok(!byClass(container, "pane-body")[0]?.textContent.includes(NO_STEPS), "the Agents tab says it too");
    await toSteps(container);
    const main = elements(container).find((e) => e.localName === "main");
    assert.ok(main !== undefined, container.textContent);
    body(main, container);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
}

test("a running workflow and its history show in the Steps tab, and neither in the conversation", async () => {
  const fake = core(running);
  await selected(fake, (conversation, page) => {
    assert.deepEqual(stepLists(page), [["first_look 2026-12-13T14:00:00Z", "hop_prd 2026-12-13T14:27:37.960Z"]]);
    assert.equal(tabWords(page), "scope-report-export hop_prd");
    const kids = (el: FakeElement) => el.childNodes.filter((n): n is FakeElement => n instanceof FakeElement);
    assert.deepEqual(
      kids(conversation)
        .filter((el) => !el.hasAttribute("hidden"))
        .flatMap((el) => (el.hasClass("conversation") ? kids(el) : [el]))
        .flatMap((el) => (el.hasClass("conversation-top") ? kids(el) : [el]))
        .map((el) => (el.localName === "div" ? el.className : el.localName)),
      ["header", "conversation-view", "conversation-foot"],
      "nothing stands between the header and the messages",
    );
    for (const old of ["scope-report-export", "last activity", "Step history", "first_look", "First look"]) {
      assert.ok(!conversation.textContent.includes(old), `${old} in ${conversation.textContent}`);
    }
  });
  assert.ok(fake.calls.includes(`/api/tasks/${TASK}/steps`), fake.calls.join(","));
});

test("a step read that fails says so in the Steps tab, and the conversation says nothing of it", async () => {
  await selected(core(500), (conversation, page) => {
    assert.equal(tabWords(page), UNREADABLE_STEP);
    assert.ok(!conversation.textContent.includes(UNREADABLE_STEP), conversation.textContent);
  });
});

test("an unreadable answer says the step can't be read", async () => {
  await selected(core({ schema: "bunki.steps/v1", task_id: TASK, status: "unreadable" }), (conversation, page) => {
    assert.equal(tabWords(page), UNREADABLE_STEP);
    assert.ok(!conversation.textContent.includes(UNREADABLE_STEP), conversation.textContent);
  });
});

test("an unreadable answer shows only the sentence, never a run it carries", async () => {
  await selected(core({ ...running, status: "unreadable" }), (_, page) => {
    assert.equal(tabWords(page), UNREADABLE_STEP);
    for (const shown of ["scope-report-export", "hop_prd", "Hop", "first_look", "13 Dec"]) {
      assert.ok(!page.textContent.includes(shown), `${shown} in ${page.textContent}`);
    }
  });
});

test("a task with no running workflow says so in the Steps tab alone", async () => {
  await selected(core({ schema: "bunki.steps/v1", task_id: TASK, status: "none" }), (_, page) => {
    assert.equal(tabWords(page), NO_STEPS);
    assert.ok(!page.textContent.replace(NO_STEPS, "").includes("workflow"), page.textContent);
  });
});

// The rest of the file checks that the tab stays true to the selected task
// as answers arrive late, out of order or not at all. StepCore is a fake core
// for two tasks whose answers are made from its fields when they're sent. A
// held path waits until it's released, so answers can be let go in any order;
// a hung path never answers, which the read's timeout ends.

const LOST = "Lost connection to bunki.";
// LOADING is what the tab says until the selected task's read has answered.
const LOADING = "Loading...";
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
    runs: runs.map(([run, state]) => ({ id: run, state, last_activity: "2026-12-13T14:27:37.960Z", history: [{ state, entered_at: "2026-12-13T14:27:37.960Z" }] })),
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
  // tab is what the Steps tab says (tabWords).
  tab(): string;
  // lists are the lists of steps on the page (stepLists).
  lists(): string[][];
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
  const one = (name: string): FakeElement => {
    const found = byClass(container, name);
    assert.equal(found.length, 1, `one .${name}: ${container.textContent}`);
    return found[0] as FakeElement;
  };
  const page: StepPage = {
    text: () => container.textContent,
    tab: () => tabWords(container),
    lists: () => stepLists(container),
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
      return byClass(container, "head-step")[0]?.textContent;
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
      await toSteps(container);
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

const ALPHA_AT = "alpha-run alpha_state";
const BETA_AT = "beta-run beta_state";

for (const order of ["earlier first", "later first"] as const) {
  test(`an answer for the task selected before is dropped (${order})`, async (t) => {
    const fake = new StepCore();
    fake.hold(stepsPath(ALPHA));
    fake.hold(stepsPath(BETA));
    await withSteps(t, fake, async (page) => {
      await page.select("alpha");
      await page.select("beta");
      assert.ok(page.header().includes("beta"), page.header());
      assert.equal(page.tab(), LOADING, "while beta's read is pending");
      const first = order === "earlier first" ? ALPHA : BETA;
      const second = order === "earlier first" ? BETA : ALPHA;
      fake.release(stepsPath(first));
      await settle();
      assert.ok(!page.text().includes("alpha_state"), page.text());
      fake.release(stepsPath(second));
      await settle();
      assert.equal(page.tab(), BETA_AT);
      assert.ok(!page.text().includes("alpha_state"), page.text());
    });
  });
}

test("switching tasks takes the steps away before the new task's read answers", async (t) => {
  const fake = new StepCore();
  await withSteps(t, fake, async (page) => {
    await page.select("alpha");
    assert.equal(page.tab(), ALPHA_AT);
    fake.hold(stepsPath(BETA));
    await page.select("beta");
    assert.equal(page.tab(), LOADING, page.text());
    assert.ok(!page.text().includes("alpha_state"), page.text());
    fake.release(stepsPath(BETA));
    await settle();
    assert.equal(page.tab(), BETA_AT);
  });
});

// Each lost-connection case: what the step read answered before, what the tab
// says then, and what it says once the list answers again but the step read
// hasn't yet. Runs from before may no longer be true, so they don't come back.
const lostCases: { name: string; before: StepAnswer; shown: string; back: string }[] = [
  { name: "runs", before: runsOf(ALPHA, ["alpha-run", "alpha_state"]), shown: ALPHA_AT, back: UNREADABLE_STEP },
  { name: "the sentence", before: statusOf(ALPHA, "unreadable"), shown: UNREADABLE_STEP, back: UNREADABLE_STEP },
  { name: "the sentence after a failed read", before: 500, shown: UNREADABLE_STEP, back: UNREADABLE_STEP },
  { name: "no workflow", before: statusOf(ALPHA, "none"), shown: NO_STEPS, back: NO_STEPS },
];

for (const c of lostCases) {
  test(`a lost connection takes the place of ${c.name} in the tab, until the step is read again`, async (t) => {
    const fake = new StepCore();
    fake.steps.set(ALPHA, c.before);
    await withSteps(t, fake, async (page) => {
      await page.select("alpha");
      assert.equal(page.tab(), c.shown);

      // The core stops: the list read and the step read both fail.
      fake.listDown = true;
      fake.steps.set(ALPHA, "network");
      await page.tick(POLL_MS);
      assert.ok(page.text().includes(LOST), page.text());
      assert.equal(page.tab(), STEPS_LOST);
      await page.tick(POLL_MS);
      assert.equal(page.tab(), STEPS_LOST, "and stays so on the next poll");

      // The list answers first, then the step read.
      fake.listDown = false;
      fake.steps.set(ALPHA, runsOf(ALPHA, ["back", "after_lost"]));
      fake.hold(stepsPath(ALPHA));
      await page.tick(POLL_MS);
      assert.ok(!page.text().includes(LOST), page.text());
      assert.equal(page.tab(), c.back);
      fake.release(stepsPath(ALPHA));
      await settle();
      assert.equal(page.tab(), "back after_lost");
    });
  });
}

test("a step read that fails before the list read does leaves the tab as it was", async (t) => {
  const fake = new StepCore();
  fake.steps.set(ALPHA, statusOf(ALPHA, "none"));
  await withSteps(t, fake, async (page) => {
    await page.select("alpha");
    assert.equal(page.tab(), NO_STEPS);
    fake.listDown = true;
    fake.steps.set(ALPHA, "network");
    fake.hold("/api/tasks");
    await page.tick(POLL_MS);
    assert.equal(page.tab(), NO_STEPS, "the failed step read waits for the list read");
    fake.release("/api/tasks");
    await settle();
    assert.ok(page.text().includes(LOST), page.text());
    assert.equal(page.tab(), STEPS_LOST);
  });
});

test("runs go when the list read fails, even before the step read answers", async (t) => {
  const fake = new StepCore();
  await withSteps(t, fake, async (page) => {
    await page.select("alpha");
    assert.equal(page.tab(), ALPHA_AT);
    fake.listDown = true;
    fake.hold(stepsPath(ALPHA));
    await page.tick(POLL_MS);
    assert.ok(page.text().includes(LOST), page.text());
    assert.equal(page.tab(), STEPS_LOST);
    fake.release(stepsPath(ALPHA));
    await settle();
  });
});

test("what a step read answers while the connection is lost shows once it's back", async (t) => {
  const fake = new StepCore();
  await withSteps(t, fake, async (page) => {
    await page.select("alpha");
    fake.listDown = true;
    fake.steps.set(ALPHA, "network");
    await page.tick(POLL_MS);
    fake.steps.set(ALPHA, runsOf(ALPHA, ["alpha-run", "while_lost"]));
    await page.tick(POLL_MS);
    assert.ok(page.text().includes(LOST), page.text());
    assert.equal(page.tab(), STEPS_LOST);
    fake.listDown = false;
    fake.hold(stepsPath(ALPHA));
    await page.tick(POLL_MS);
    assert.equal(page.tab(), "alpha-run while_lost");
    fake.release(stepsPath(ALPHA));
    await settle();
  });
});

test("a step read answering 404 leaves no workflow in the tab", async (t) => {
  const fake = new StepCore();
  await withSteps(t, fake, async (page) => {
    await page.select("alpha");
    assert.equal(page.tab(), ALPHA_AT);
    fake.steps.set(ALPHA, 404);
    await page.tick(POLL_MS);
    assert.equal(page.tab(), NO_STEPS, page.text());
    fake.steps.set(ALPHA, 500);
    await page.tick(POLL_MS);
    assert.equal(page.tab(), UNREADABLE_STEP);
    fake.steps.set(ALPHA, 404);
    await page.tick(POLL_MS);
    assert.equal(page.tab(), NO_STEPS, "a 404 takes the sentence away too");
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
      assert.equal(page.tab(), ALPHA_AT);
      fake.steps.set(ALPHA, f.answer);
      await page.tick(POLL_MS);
      assert.equal(page.tab(), UNREADABLE_STEP);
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
      assert.equal(page.tab(), LOADING);
      await page.tick(FETCH_TIMEOUT_MS - 1);
      assert.equal(page.tab(), LOADING);
      await page.tick(1);
      assert.equal(page.tab(), UNREADABLE_STEP);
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
    assert.equal(page.tab(), ALPHA_AT, "unchanged before the poll");
    await page.tick(1);
    assert.equal(fake.stepCalls(ALPHA), 3);
    assert.equal(page.tab(), "alpha-run next_state");

    fake.hold(stepsPath(ALPHA));
    await page.tick(POLL_MS);
    assert.equal(fake.stepCalls(ALPHA), 4);
    await page.tick(POLL_MS);
    await page.tick(POLL_MS);
    assert.equal(fake.stepCalls(ALPHA), 4, "no second read while one is in flight");
    fake.steps.set(ALPHA, runsOf(ALPHA, ["alpha-run", "held_state"]));
    fake.release(stepsPath(ALPHA));
    await settle();
    assert.equal(page.tab(), "alpha-run held_state");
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
    assert.equal(page.tab(), "alpha-run while_held");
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
// first, or the sentence when the core left them out.

// HISTORY is koto's history for alpha's run, a state entered twice among it.
const HISTORY: StepEntry[] = [
  { state: "entry", entered_at: "2026-12-16T22:46:48.956Z" },
  { state: "alpha_state", entered_at: "2026-12-16T22:46:58.968Z" },
  { state: "review", entered_at: "2026-12-16T22:51:18.253Z" },
  { state: "alpha_state", entered_at: "2026-12-16T22:52:03.1Z" },
];
const HISTORY_ITEMS = HISTORY.map((h) => `${h.state} ${h.entered_at}`);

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
    assert.equal(page.tab(), ALPHA_AT);
    assert.deepEqual(page.lists(), [HISTORY_ITEMS]);
    assert.ok(!page.text().includes(UNREADABLE_HISTORY), page.text());
  });
});

test("an answer that loses a run's history leaves the sentence over the step it's at, and one that brings it back lists it again", async (t) => {
  const fake = new StepCore();
  fake.steps.set(ALPHA, ALPHA_HISTORY());
  await withSteps(t, fake, async (page) => {
    await page.select("alpha");
    assert.deepEqual(page.lists(), [HISTORY_ITEMS]);
    fake.steps.set(ALPHA, withHistory(ALPHA_HISTORY(), "alpha-run", undefined));
    await page.tick(POLL_MS);
    assert.equal(page.tab(), ALPHA_AT, "the step it's at stays");
    assert.deepEqual(page.lists(), [["alpha_state"]], "without a time");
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
  const none = (page: StepPage, when: string) => assert.deepEqual(page.lists(), [], when);
  await withSteps(t, fake, async (page) => {
    await page.select("alpha");
    assert.deepEqual(page.lists(), [HISTORY_ITEMS]);

    fake.steps.set(ALPHA, 500);
    await page.tick(POLL_MS);
    assert.equal(page.tab(), UNREADABLE_STEP);
    none(page, "after a failed read");

    fake.steps.set(ALPHA, ALPHA_HISTORY());
    await page.tick(POLL_MS);
    assert.deepEqual(page.lists(), [HISTORY_ITEMS]);
    fake.steps.set(ALPHA, 404);
    await page.tick(POLL_MS);
    assert.equal(page.tab(), NO_STEPS);
    none(page, "after a 404");

    fake.steps.set(ALPHA, ALPHA_HISTORY());
    await page.tick(POLL_MS);
    assert.deepEqual(page.lists(), [HISTORY_ITEMS]);
    fake.hold(stepsPath(BETA));
    await page.select("beta");
    none(page, "after a switch, before the new read answers");
    fake.release(stepsPath(BETA));
    await settle();
    assert.deepEqual(page.lists(), [["beta_state 2026-12-16T01:00:00Z"]]);

    await page.select("alpha");
    assert.deepEqual(page.lists(), [HISTORY_ITEMS]);
    fake.listDown = true;
    fake.steps.set(ALPHA, "network");
    await page.tick(POLL_MS);
    assert.ok(page.text().includes(LOST), page.text());
    assert.equal(page.tab(), STEPS_LOST);
    none(page, "with the connection lost");
  });
});

test("the tab shows no count of steps, no progress and no link to more", async () => {
  await selected(core(running), (_, page) => {
    const body = byClass(page, "pane-body")[0] as FakeElement;
    assert.ok(!/\d+\s*(of|\/)\s*\d+|%|\bmore\b/i.test(body.textContent), body.textContent);
    assert.deepEqual(elements(body).filter((e) => ["progress", "meter", "a", "button"].includes(e.localName)).map((e) => e.localName), []);
  });
});
