// The page's refresh, rendered into a fake DOM (see dom.ts) with node:test's
// mocked setInterval standing in for the 5-second timer and a fake core
// answering the page's fetches.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { CHANGES_PATH, FETCH_TIMEOUT_MS, TASKS_TIMEOUT_MS, type Fetch } from "../src/api";
import { App, LOST_AFTER_TIMEOUTS, POLL_MS } from "../src/App";
import { withNeeds } from "./needsfake";
import { toolsLabel } from "../src/Conversation";
import type { Conversation as ConversationDoc, Item, TaskEntry, TaskList as TaskListDoc } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const NOT_RESPONDING = "bunki isn't responding.";
const LOST = "Lost connection to bunki.";

// failLines counts the lines saying a read got no answer: "Lost connection
// to bunki." for the list, "bunki isn't responding." for the conversation
// alone. The page shows at most one of them.
function failLines(page: { count(text: string): number }): number {
  return page.count(LOST) + page.count(NOT_RESPONDING);
}

// Failure is a way the core can fail to answer: the fetch rejects, a server
// error, the 503 the core sends when its slots are taken, the one it sends when
// it couldn't read the session list, or a body that isn't JSON.
type Failure = "network" | "server-error" | "busy" | "list-unread" | "not-json";
const FAILURES: Failure[] = ["network", "server-error", "busy", "list-unread", "not-json"];

function failed(kind: Failure): Response {
  switch (kind) {
    case "network":
      throw new TypeError("fetch failed");
    case "server-error":
      return new Response("internal error", { status: 500 });
    case "busy":
      return new Response("busy", { status: 503 });
    case "list-unread":
      return new Response('{"reason":"sessions-unreadable"}', { status: 503, headers: { "Content-Type": "application/json" } });
    case "not-json":
      return new Response("<html>not json</html>", { status: 200 });
  }
}

function json(doc: unknown): Response {
  return new Response(JSON.stringify(doc), { status: 200, headers: { "Content-Type": "application/json" } });
}

function conversationPath(id: string): string {
  return `/api/tasks/${encodeURIComponent(id)}/conversation?questions=1`;
}

// LINEAGE is the read a timer tick adds for the one workspace root these
// tests list, /ws. The fake core answers it 404, which the page takes as no
// links; lineage.test.tsx covers what the page does with an answer.
const LINEAGE = "/api/lineage?root=%2Fws";

// FakeCore answers the page's two reads from its fields as they are when the
// answer is made. A held path waits until it's released, which keeps a fetch
// in flight for as long as a test needs. A hung path never answers a fetch
// made while it hangs and ignores the abort, like a core that took the
// request and went quiet.
class FakeCore {
  tasks: TaskEntry[] = [];
  conversations = new Map<string, Item[]>();
  failTasks: Failure | null = null;
  failConversation: Failure | null = null;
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

  // answerAgain ends a hang for fetches made from now on; the ones already
  // made stay unanswered.
  answerAgain(path: string): void {
    this.hanging.delete(path);
  }

  // callsSince lists the list and conversation reads made since call n.
  // The step read runs beside them on its own guard, and the needs reads on
  // their own 5-second cycle; test/steps.test.tsx and test/needs.test.tsx
  // cover them, so they're left out here, and so is the change count read
  // every second, which test/changes.test.tsx covers.
  callsSince(n: number): string[] {
    return this.calls
      .slice(n)
      .filter((c) => !c.endsWith("/steps") && !c.endsWith("/needs") && c !== CHANGES_PATH)
      .sort();
  }

  private answer(path: string): Response {
    if (path === "/api/tasks") {
      if (this.failTasks !== null) {
        return failed(this.failTasks);
      }
      const doc: TaskListDoc = { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: this.tasks };
      return json(doc);
    }
    const m = /^\/api\/tasks\/([^/]+)\/conversation(?:\?questions=1)?$/.exec(path);
    if (m === null || m[1] === undefined) {
      return new Response("not found", { status: 404 });
    }
    if (this.failConversation !== null) {
      return failed(this.failConversation);
    }
    const id = decodeURIComponent(m[1]);
    const items = this.conversations.get(id);
    if (items === undefined) {
      return new Response("not found", { status: 404 });
    }
    const name = this.tasks.find((t) => t.id === id)?.name ?? id;
    const doc: ConversationDoc = { schema: "bunki.conversation/v1", task: { id, name }, status: "ok", items };
    return json(doc);
  }
}

function task(id: string, name: string, created = "2026-11-30T10:00:00Z"): TaskEntry {
  return { id, name, created, agent: "claude", workspace_root: "/ws", mark: "working" };
}

function prompt(id: string, text: string, request = false): Item {
  return { id, kind: "prompt", time: "2026-11-30T10:00:05Z", text, request };
}

function burst(id: string, calls: number, tools: string[]): Item {
  return { id, kind: "burst", calls, tools };
}

function closing(id: string, text: string): Item {
  return { id, kind: "closing", time: "2026-11-30T10:01:00Z", text };
}

function noClosing(promptId: string): Item {
  return { id: `${promptId}:no-closing`, kind: "no_closing" };
}

// settle lets every pending fetch answer and React commit what it set. The
// timers React and the fetches use (setImmediate, microtasks) aren't mocked;
// only setInterval is.
async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

interface Page {
  root: FakeElement;
  text(): string;
  count(text: string): number;
  elements(): FakeElement[];
  byClass(name: string): FakeElement[];
  button(name: string): FakeElement;
  region(): FakeElement;
  rows(): FakeElement[];
  click(el: FakeElement): Promise<void>;
  select(name: string): Promise<void>;
  refresh(): Promise<void>;
  tick(ms: number): Promise<void>;
}

// MockedTimer names a timer API withPage can mock. Only setInterval is mocked
// unless a test asks for setTimeout too, which drives the read timeout; the
// other tests keep it real, so their held fetches never time out mid-test.
type MockedTimer = "setInterval" | "setTimeout";

async function withPage(
  t: TestContext,
  core: FakeCore,
  body: (page: Page) => Promise<void>,
  timers: MockedTimer[] = ["setInterval"],
): Promise<void> {
  t.mock.timers.enable({ apis: timers });
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(<App fetchFn={withNeeds(core.fetch)} />);
  });
  await settle();

  const page: Page = {
    root: container,
    text: () => container.textContent,
    count: (text) => container.textContent.split(text).length - 1,
    elements: () => elements(container),
    byClass: (name) => elements(container).filter((e) => e.hasClass(name)),
    button(name) {
      // A task's button holds its name and its mark; it's named by the name.
      const named = (e: FakeElement) =>
        e.textContent === name ||
        e.childNodes.some((c) => c instanceof FakeElement && c.hasClass("task-name") && c.textContent === name);
      const found = elements(container).filter((e) => e.localName === "button" && named(e));
      assert.equal(found.length, 1, `one button named ${name}: ${container.textContent}`);
      return found[0] as FakeElement;
    },
    region() {
      const found = page.byClass("main");
      assert.equal(found.length, 1, "one conversation region");
      return found[0] as FakeElement;
    },
    rows() {
      const list = page.byClass("items")[0];
      return list === undefined ? [] : list.childNodes.filter((n): n is FakeElement => n instanceof FakeElement);
    },
    async click(el) {
      await act(async () => {
        el.dispatchEvent(new FakeEvent("click"));
      });
      await settle();
    },
    async select(name) {
      await page.click(page.button(name));
    },
    async refresh() {
      await page.click(page.button("Refresh"));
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

// seeded is a core listing one task, alpha, with a short conversation.
function seeded(): FakeCore {
  const core = new FakeCore();
  core.tasks = [task("t-a", "alpha")];
  core.conversations.set("t-a", [prompt("a1", "Alpha's first prompt.", true)]);
  return core;
}

test("every 5 seconds, with no action, new tasks and new conversation items appear", async (t) => {
  const core = seeded();
  await withPage(t, core, async (page) => {
    await page.select("alpha");
    assert.ok(page.text().includes("Alpha's first prompt."), page.text());

    core.tasks = [...core.tasks, task("t-b", "beta")];
    core.conversations.set("t-a", [prompt("a1", "Alpha's first prompt.", true), burst("a2", 2, ["Read", "Edit"])]);
    await page.tick(POLL_MS - 1);
    assert.ok(!page.text().includes("beta"), "nothing new before the 5 seconds are up");
    assert.ok(!page.text().includes(toolsLabel(false)), "nothing new before the 5 seconds are up");

    await page.tick(1);
    assert.ok(page.text().includes("beta"), page.text());
    // Tool calls are hidden at open; the new one is there to show.
    await page.click(page.button(toolsLabel(false)));
    assert.ok(page.text().includes("2 tool calls: Read, Edit"), page.text());
  });
});

test("the Refresh control fetches the list and the selected conversation at once", async (t) => {
  const core = seeded();
  await withPage(t, core, async (page) => {
    const controls = page.elements().filter((e) => e.textContent === "Refresh");
    assert.equal(controls.length, 1, "one refresh control");
    assert.equal(controls[0]?.localName, "button");

    let before = core.calls.length;
    await page.refresh();
    assert.deepEqual(core.callsSince(before), ["/api/tasks"], "with no task selected only the list is fetched");

    await page.select("alpha");
    core.tasks = [...core.tasks, task("t-b", "beta")];
    core.conversations.set("t-a", [prompt("a1", "Alpha's first prompt.", true), prompt("a2", "Alpha's second prompt.")]);
    before = core.calls.length;
    await page.refresh();
    assert.deepEqual(core.callsSince(before), ["/api/tasks", conversationPath("t-a")]);
    assert.ok(page.text().includes("beta"), page.text());
    assert.ok(page.text().includes("Alpha's second prompt."), page.text());
  });
});

test("a refresh asked for while one is in flight joins it instead of fetching again", async (t) => {
  const core = seeded();
  await withPage(t, core, async (page) => {
    await page.select("alpha");
    core.hold("/api/tasks");
    core.hold(conversationPath("t-a"));
    const before = core.calls.length;
    await page.refresh();
    await page.refresh();
    await page.tick(POLL_MS);
    assert.deepEqual(core.callsSince(before), [LINEAGE, "/api/tasks", conversationPath("t-a")], "one pair of fetches, and the tick's lineage read");

    core.release("/api/tasks");
    core.release(conversationPath("t-a"));
    await settle();
    const after = core.calls.length;
    await page.refresh();
    assert.deepEqual(core.callsSince(after), ["/api/tasks", conversationPath("t-a")], "the next refresh fetches again");
  });
});

test("a refresh shows the list and the conversation when the core answers both while both are in flight", async (t) => {
  const core = seeded();
  await withPage(t, core, async (page) => {
    await page.select("alpha");
    core.tasks = [...core.tasks, task("t-b", "beta")];
    core.conversations.set("t-a", [prompt("a1", "Alpha's first prompt.", true), prompt("a2", "Alpha's second prompt.")]);
    core.hold("/api/tasks");
    core.hold(conversationPath("t-a"));
    const before = core.calls.length;
    await page.tick(POLL_MS);
    assert.deepEqual(core.callsSince(before), [LINEAGE, "/api/tasks", conversationPath("t-a")], "both reads are in flight at once");
    assert.ok(!page.text().includes("beta"), "the list hasn't answered yet");
    assert.ok(!page.text().includes("Alpha's second prompt."), "the conversation hasn't answered yet");

    core.release("/api/tasks");
    core.release(conversationPath("t-a"));
    await settle();
    assert.ok(page.text().includes("beta"), page.text());
    assert.ok(page.text().includes("Alpha's second prompt."), page.text());
    assert.equal(failLines(page), 0, page.text());
  });
});

test("a failed refresh keeps what the page shows and says bunki isn't responding once, until both answer", async (t) => {
  for (const kind of FAILURES) {
    for (const target of ["list", "conversation", "both"] as const) {
      await t.test(`${kind} on ${target}`, async (st) => {
        const core = seeded();
        await withPage(st, core, async (page) => {
          await page.select("alpha");
          assert.equal(failLines(page), 0);

          if (target !== "conversation") {
            core.failTasks = kind;
          }
          if (target !== "list") {
            core.failConversation = kind;
          }
          await page.tick(POLL_MS);
          assert.equal(failLines(page), 1, page.text());
          assert.equal(page.count(target === "conversation" ? NOT_RESPONDING : LOST), 1, page.text());
          page.button("alpha");
          assert.ok(page.text().includes("Alpha's first prompt."), "the conversation stays shown");

          await page.refresh();
          assert.equal(failLines(page), 1, "still once after another failed refresh");

          core.failTasks = null;
          core.failConversation = null;
          await page.tick(POLL_MS);
          assert.equal(failLines(page), 0, page.text());
          assert.ok(page.text().includes("Alpha's first prompt."), page.text());
        });
      });
    }
  }
});

test("a conversation whose first read fails with the session list says bunki isn't responding, and the next read shows it", async (t) => {
  const core = seeded();
  await withPage(t, core, async (page) => {
    core.failConversation = "list-unread";
    await page.select("alpha");
    assert.equal(page.count(NOT_RESPONDING), 1, page.text());
    assert.ok(!page.text().includes("no longer listed"), page.text());

    core.failConversation = null;
    await page.tick(POLL_MS);
    assert.equal(failLines(page), 0, page.text());
    assert.ok(page.text().includes("Alpha's first prompt."), page.text());
  });
});

test("the line stays until a refresh gets an answer for both the list and the conversation", async (t) => {
  for (const first of ["list", "conversation"] as const) {
    await t.test(`${first} answers first`, async (st) => {
      const core = seeded();
      await withPage(st, core, async (page) => {
        await page.select("alpha");
        core.failTasks = "busy";
        core.failConversation = "busy";
        await page.tick(POLL_MS);
        assert.equal(failLines(page), 1, page.text());

        if (first === "list") {
          core.failTasks = null;
        } else {
          core.failConversation = null;
        }
        await page.tick(POLL_MS);
        assert.equal(failLines(page), 1, "one answer isn't enough");

        core.failTasks = null;
        core.failConversation = null;
        await page.tick(POLL_MS);
        assert.equal(failLines(page), 0, page.text());
      });
    });
  }
});

test("a conversation read the core never answers times out, says bunki isn't responding once, and the next refresh fetches again", async (t) => {
  for (const target of ["conversation"] as const) {
    await t.test(`hung ${target}`, async (st) => {
      const core = seeded();
      const hungPath = conversationPath("t-a");
      const both = [LINEAGE, "/api/tasks", conversationPath("t-a")];
      await withPage(
        st,
        core,
        async (page) => {
          await page.select("alpha");
          core.hang(hungPath);

          let before = core.calls.length;
          await page.tick(POLL_MS);
          assert.deepEqual(core.callsSince(before), both, "the refresh is asked");
          await page.tick(FETCH_TIMEOUT_MS - 1);
          assert.equal(failLines(page), 0, "the read is still waiting");

          await page.tick(1);
          assert.equal(failLines(page), 1, page.text());
          page.button("alpha");
          assert.ok(page.text().includes("Alpha's first prompt."), "the conversation stays shown");

          // The timed-out refresh is over, so the next one fetches again
          // rather than joining it.
          before = core.calls.length;
          await page.tick(POLL_MS - FETCH_TIMEOUT_MS);
          assert.deepEqual(core.callsSince(before), both, "the next refresh fetches again");
          await page.tick(FETCH_TIMEOUT_MS);
          assert.equal(failLines(page), 1, "still once after the next read times out too");

          core.answerAgain(hungPath);
          before = core.calls.length;
          await page.tick(POLL_MS - FETCH_TIMEOUT_MS);
          assert.deepEqual(core.callsSince(before), both);
          assert.equal(failLines(page), 0, page.text());
          assert.ok(page.text().includes("Alpha's first prompt."), page.text());
        },
        ["setInterval", "setTimeout"],
      );
    });
  }
});

// listReads counts the task-list reads made since call n.
function listReads(core: FakeCore, n = 0): number {
  return core.calls.slice(n).filter((c) => c === "/api/tasks").length;
}

test("a list read the core is slow to answer keeps the last list, starts no second read, and shows lost only after several in a row", async (t) => {
  const core = seeded();
  await withPage(
    t,
    core,
    async (page) => {
      await page.select("alpha");
      core.hang("/api/tasks");
      const start = core.calls.length;

      // Walk the clock a second at a time, as the page's timers would run,
      // through LOST_AFTER_TIMEOUTS whole read timeouts.
      const seconds = (TASKS_TIMEOUT_MS / 1000 + POLL_MS / 1000) * LOST_AFTER_TIMEOUTS;
      let lostAt: number | null = null;
      let readsAtLost = 0;
      let lastReads = 0;
      let lastReadAt = 0;
      for (let s = 1; s <= seconds && lostAt === null; s++) {
        await page.tick(1000);
        const reads = listReads(core, start);
        if (reads > lastReads) {
          if (lastReads > 0) {
            assert.ok(s - lastReadAt >= TASKS_TIMEOUT_MS / 1000, `a list read started at ${s}s while the one from ${lastReadAt}s was in flight`);
          }
          lastReads = reads;
          lastReadAt = s;
        }
        if (page.count(LOST) > 0) {
          lostAt = s;
          readsAtLost = reads;
        } else {
          assert.ok(page.text().includes("Alpha's first prompt."), `the conversation stays shown at ${s}s`);
          assert.equal(page.count(NOT_RESPONDING), 0, `a slow list read says nothing at ${s}s`);
          page.button("alpha");
        }
      }
      assert.notEqual(lostAt, null, "lost shows once the reads keep timing out");
      assert.equal(readsAtLost, LOST_AFTER_TIMEOUTS, "lost shows after the third timed-out read, not before");
      assert.equal(failLines(page), 1, page.text());

      // The core answers again: the next refresh reads the list and lost goes.
      core.answerAgain("/api/tasks");
      await page.tick(POLL_MS);
      assert.equal(failLines(page), 0, page.text());
      page.button("alpha");
    },
    ["setInterval", "setTimeout"],
  );
});

test("a list read the core refuses shows lost at once", async (t) => {
  const core = seeded();
  await withPage(t, core, async (page) => {
    await page.select("alpha");
    core.failTasks = "network";
    await page.tick(POLL_MS);
    assert.equal(page.count(LOST), 1, page.text());
  });
});

test("a refresh keeps the selected task by its identity when the list reorders and the task is resumed", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("d-1", "alpha", "2026-11-30T11:00:00Z"), task("d-2", "beta", "2026-11-30T10:00:00Z")];
  core.conversations.set("d-1", [prompt("a1", "Alpha's first prompt.", true)]);
  core.conversations.set("d-2", [prompt("b1", "Beta's first prompt.", true)]);
  await withPage(t, core, async (page) => {
    await page.select("beta");
    assert.ok(page.text().includes("Beta's first prompt."), page.text());

    // The core keys a task by its dispatch id, so beta resumed under a new
    // session id reaches the page as the same task id, here with a new name
    // and a newer creation time that moves it to the top of the list.
    core.tasks = [task("d-2", "beta resumed", "2026-11-30T12:00:00Z"), task("d-1", "alpha", "2026-11-30T11:00:00Z")];
    core.conversations.set("d-2", [prompt("b1", "Beta's first prompt.", true), prompt("b2", "Beta's second prompt.")]);
    await page.tick(POLL_MS);

    // A row also shows the session's age, which depends on the day the test
    // runs, so a row is read here as its name and its mark.
    const nameAndMark = (b: FakeElement | undefined) =>
      (b?.childNodes ?? [])
        .filter((c): c is FakeElement => c instanceof FakeElement && (c.hasClass("task-name") || c.hasClass("mark")))
        .map((c) => c.textContent)
        .join(" ");
    const buttons = page.byClass("task");
    assert.deepEqual(buttons.map(nameAndMark), ["Working beta resumed", "Working alpha"]);
    const current = page.elements().filter((e) => e.getAttribute("aria-current") === "true");
    assert.equal(current.length, 1);
    assert.equal(nameAndMark(current[0]), "Working beta resumed");
    assert.ok(page.text().includes("Beta's second prompt."), page.text());
    assert.ok(!page.text().includes("Alpha's first prompt."), page.text());
  });
});

test("a selected task that drops out of the list keeps its conversation until another is selected", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("t-a", "alpha"), task("t-b", "beta")];
  core.conversations.set("t-a", [prompt("a1", "Alpha's first prompt.", true)]);
  core.conversations.set("t-b", [prompt("b1", "Beta's first prompt.", true)]);
  await withPage(t, core, async (page) => {
    await page.select("beta");
    core.tasks = [task("t-a", "alpha")];
    core.conversations.delete("t-b");
    await page.tick(POLL_MS);

    assert.ok(page.text().includes("Beta's first prompt."), "the conversation stays shown");
    assert.ok(page.text().includes("This session is no longer listed."), page.text());
    // The conversation's heading comes first in the main area; the hidden
    // new-session form's follows it, and the rail's list has its own.
    const heading = elements(page.region()).filter((e) => e.localName === "h2");
    assert.equal(heading[0]?.textContent, "beta");
    assert.equal(page.elements().filter((e) => e.getAttribute("aria-current") === "true").length, 0);
    assert.equal(failLines(page), 0, "a task that's gone isn't a core that doesn't answer");

    await page.tick(POLL_MS);
    assert.ok(page.text().includes("Beta's first prompt."), "it stays across later refreshes");

    await page.select("alpha");
    assert.ok(page.text().includes("Alpha's first prompt."), page.text());
    assert.ok(!page.text().includes("Beta's first prompt."), page.text());
    assert.ok(!page.text().includes("no longer listed"), page.text());
  });
});

test("a refresh keeps the reading position and the rows already shown", async (t) => {
  const core = seeded();
  const p1 = prompt("a1", "Alpha's first prompt.", true);
  const b1 = burst("a2", 1, ["Read"]);
  core.conversations.set("t-a", [p1, b1, noClosing("a1")]);
  await withPage(t, core, async (page) => {
    await page.select("alpha");
    // The tool-call line is one of the rows kept, so it's shown.
    await page.click(page.button(toolsLabel(false)));
    const region = page.region();
    region.scrollTop = 240;
    const first = page.rows();
    assert.equal(first.length, 3);

    // Without new items.
    await page.tick(POLL_MS);
    assert.strictEqual(page.region(), region);
    assert.equal(region.scrollTop, 240);
    const same = page.rows();
    assert.equal(same.length, 3);
    first.forEach((row, i) => assert.strictEqual(same[i], row, `row ${i} is the same node`));

    // A closing message arrives where "No closing message yet." stood, at
    // the top as the latest item: that one row is replaced in place.
    const c1 = closing("a3", "Alpha is done.");
    core.conversations.set("t-a", [p1, b1, c1]);
    await page.tick(POLL_MS);
    assert.equal(region.scrollTop, 240);
    const closed = page.rows();
    assert.equal(closed.length, 3);
    assert.notStrictEqual(closed[0], first[0]);
    assert.strictEqual(closed[1], first[1]);
    assert.strictEqual(closed[2], first[2]);
    assert.ok(closed[0]?.hasClass("closing"), closed[0]?.className);
    assert.ok(closed[0]?.textContent.includes("Alpha is done."));

    // New items come above the old ones, on the timer and on the control.
    core.conversations.set("t-a", [p1, b1, c1, prompt("a4", "Alpha's second prompt."), burst("a5", 2, ["Grep"])]);
    await page.tick(POLL_MS);
    core.conversations.set("t-a", [
      p1,
      b1,
      c1,
      prompt("a4", "Alpha's second prompt."),
      burst("a5", 2, ["Grep"]),
      noClosing("a4"),
    ]);
    await page.refresh();
    assert.equal(region.scrollTop, 240);
    const grown = page.rows();
    assert.equal(grown.length, 6);
    closed.forEach((row, i) => assert.strictEqual(grown[3 + i], row, `row ${3 + i} is the same node`));
    const added = ["No closing message yet.", "2 tool calls: Grep", "Alpha's second prompt."];
    added.forEach((text, i) => {
      const row = grown[i];
      assert.ok(row?.textContent.includes(text), `row ${i} holds ${text}: ${row?.textContent}`);
    });
  });
});

test("switching tasks starts the new conversation from the top and drops the old task's late answers", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("t-a", "alpha"), task("t-b", "beta")];
  core.conversations.set("t-a", [prompt("a1", "Alpha's first prompt.", true)]);
  core.conversations.set("t-b", [prompt("b1", "Beta's first prompt.", true)]);
  await withPage(t, core, async (page) => {
    await page.select("alpha");
    const region = page.region();
    region.scrollTop = 300;

    // A refresh's answer for alpha is still in flight when beta is selected.
    core.hold(conversationPath("t-a"));
    await page.tick(POLL_MS);
    core.conversations.set("t-a", [prompt("a1", "Alpha's first prompt.", true), prompt("a2", "Alpha's late answer.")]);
    await page.select("beta");
    assert.equal(region.scrollTop, 0, "the new conversation starts from the top");
    assert.ok(page.text().includes("Beta's first prompt."), page.text());
    assert.ok(!page.text().includes("Alpha's"), page.text());

    core.release(conversationPath("t-a"));
    await settle();
    assert.ok(page.text().includes("Beta's first prompt."), page.text());
    assert.ok(!page.text().includes("Alpha's"), "the late answer for alpha isn't shown under beta");
    assert.deepEqual(
      page.rows().map((r) => r.textContent.includes("Beta's first prompt.")),
      [true],
    );

    // The answer to selecting alpha arrives after beta is selected again.
    core.hold(conversationPath("t-a"));
    await page.select("alpha");
    assert.ok(page.text().includes("Loading..."), page.text());
    await page.select("beta");
    core.release(conversationPath("t-a"));
    await settle();
    assert.ok(page.text().includes("Beta's first prompt."), page.text());
    assert.ok(!page.text().includes("Alpha's"), page.text());
  });
});

test("the right-hand region stays empty through refreshes", async (t) => {
  const core = seeded();
  await withPage(t, core, async (page) => {
    const context = page.byClass("context");
    assert.equal(context.length, 1);
    await page.select("alpha");
    await page.tick(POLL_MS);
    await page.refresh();
    assert.equal(context[0]?.childNodes.length, 0);
    assert.equal(context[0]?.textContent, "");
  });
});

test("markup in a refreshed response is shown as text", async (t) => {
  const core = seeded();
  await withPage(t, core, async (page) => {
    await page.select("alpha");
    // The same strings as the conversation escaping test, now arriving on a
    // refresh, with markup in the task's name too.
    core.tasks = [task("t-a", "<em>alpha</em>")];
    core.conversations.set("t-a", [
      prompt("a1", "Fix <b>empty</b> reports.", true),
      burst("a2", 1, ["<img src=x>"]),
      { id: "a3", kind: "closing", time: "<i>t</i>", text: "Done <script>alert(1)</script>" },
    ]);
    await page.tick(POLL_MS);
    await page.click(page.button(toolsLabel(false)));

    const text = page.text();
    for (const shown of ["<em>alpha</em>", "Fix <b>empty</b> reports.", "1 tool call: <img src=x>", "<i>t</i>", "Done <script>alert(1)</script>"]) {
      assert.ok(text.includes(shown), `${shown} is shown as text: ${text}`);
    }
    const tags = new Set(page.elements().map((e) => e.localName));
    for (const tag of ["em", "b", "img", "i", "script"]) {
      assert.ok(!tags.has(tag), `no <${tag}> element was made`);
    }
    for (const e of page.elements()) {
      assert.ok(!Object.hasOwn(e, "innerHTML"), `<${e.localName}> was given HTML`);
    }
  });
});

// above says whether the element with class a comes before the one with
// class b in the conversation.
function above(page: Page, a: string, b: string): boolean {
  const all = page.elements();
  const i = all.findIndex((e) => e.hasClass(a));
  const j = all.findIndex((e) => e.hasClass(b));
  assert.ok(i >= 0 && j >= 0, `${a} and ${b} both show`);
  return i < j;
}

test("a conversation reads newest first: the message box on top, the latest item next, and new items arrive at the top", async (t) => {
  const core = seeded();
  const p1 = prompt("a1", "Alpha's first prompt.", true);
  const c1 = closing("a2", "Alpha is done.");
  core.conversations.set("t-a", [p1, c1]);
  await withPage(
    t,
    core,
    async (page) => {
      await page.select("alpha");
      assert.ok(above(page, "message-box", "items"), "the message box is above the items");
      const first = page.rows();
      assert.deepEqual(
        first.map((r) => r.getAttribute("data-item")),
        ["a2", "a1"],
      );

      // At the top of the view the person reads the newest items: a new one
      // shows at the top and the view stays there.
      const region = page.region();
      assert.equal(region.scrollTop, 0);
      core.conversations.set("t-a", [p1, c1, prompt("a3", "Alpha's second prompt.")]);
      await page.tick(POLL_MS);
      const grown = page.rows();
      assert.deepEqual(
        grown.map((r) => r.getAttribute("data-item")),
        ["a3", "a2", "a1"],
      );
      assert.strictEqual(grown[1], first[0], "the rows already shown are kept");
      assert.strictEqual(grown[2], first[1]);
      assert.equal(region.scrollTop, 0);
    },
  );
});

// laidOut gives every element a box, as a browser lays the page out: the
// main region's top is the view's top edge, and each conversation item is
// 100 pixels tall, its list starting 200 pixels into the region, scrolled
// by the region's scrollTop. It answers a function that takes the boxes
// away again.
function laidOut(): () => void {
  const proto = FakeElement.prototype as unknown as { getBoundingClientRect?: () => { top: number; bottom: number } };
  proto.getBoundingClientRect = function (this: FakeElement) {
    if (this.hasClass("main")) {
      return { top: 0, bottom: 900 };
    }
    let region: FakeElement | null = null;
    for (let n = this.parentNode; n !== null; n = n.parentNode) {
      if (n instanceof FakeElement && n.hasClass("main")) {
        region = n;
        break;
      }
    }
    const index = (this.parentNode?.childNodes ?? []).filter((c) => c instanceof FakeElement).indexOf(this);
    const top = 200 + 100 * index - (region?.scrollTop ?? 0);
    return { top, bottom: top + 100 };
  };
  return () => {
    delete proto.getBoundingClientRect;
  };
}

test("scrolled down into older items, the view stays put as new items arrive above", async (t) => {
  const core = seeded();
  const items = [prompt("a1", "Alpha's first prompt.", true), closing("a2", "Alpha is done."), prompt("a3", "Alpha's second prompt.")];
  core.conversations.set("t-a", items);
  t.after(laidOut());
  await withPage(
    t,
    core,
    async (page) => {
      await page.select("alpha");
      const region = page.region();
      // The person scrolls 240 pixels down: the second row shown, "Alpha is
      // done.", is the first that reaches below the top, 40 pixels under it.
      region.scrollTop = 240;
      await act(async () => {
        region.dispatchEvent(new FakeEvent("scroll"));
      });

      // Without new items nothing moves.
      await page.tick(POLL_MS);
      assert.equal(region.scrollTop, 240);

      // Two new items arrive above: the region scrolls by their 200 pixels,
      // so "Alpha is done." stays where the person was reading it.
      core.conversations.set("t-a", [...items, closing("a4", "Second done."), prompt("a5", "Third prompt.")]);
      await page.tick(POLL_MS);
      assert.deepEqual(
        page.rows().map((r) => r.getAttribute("data-item")),
        ["a5", "a4", "a3", "a2", "a1"],
      );
      assert.equal(region.scrollTop, 440);

      // Showing the tool calls adds a line above it too.
      core.conversations.set("t-a", [...items, closing("a4", "Second done."), prompt("a5", "Third prompt."), burst("a6", 1, ["Read"])]);
      await page.tick(POLL_MS);
      assert.equal(region.scrollTop, 440, "a hidden tool-call line takes no room");
      await page.click(page.button(toolsLabel(false)));
      assert.equal(region.scrollTop, 540);

      // A scroll whose event hasn't come yet, as a scrollIntoView's before
      // the next frame, stands: a commit landing in between still undoes
      // only what it moved the anchor by. The person is now 100 pixels
      // further down, and hiding the tool calls takes their line away
      // above: the view moves up by that line and no more.
      region.scrollTop = 640;
      await page.click(page.button(toolsLabel(true)));
      assert.equal(region.scrollTop, 540, "a commit between a scroll and its event keeps the reading position");

      // Back at the top, new items show there and the view stays at the top.
      region.scrollTop = 0;
      await act(async () => {
        region.dispatchEvent(new FakeEvent("scroll"));
      });
      core.conversations.set("t-a", [
        ...items,
        closing("a4", "Second done."),
        prompt("a5", "Third prompt."),
        burst("a6", 1, ["Read"]),
        closing("a7", "Third done."),
      ]);
      await page.tick(POLL_MS);
      assert.equal(page.rows()[0]?.getAttribute("data-item"), "a7");
      assert.equal(region.scrollTop, 0);
    },
  );
});

test("a burst split at a permission line keeps the reading position, and shows nothing twice", async (t) => {
  const core = seeded();
  const before = [prompt("a1", "Alpha's first prompt.", true), burst("a2", 3, ["Bash"]), prompt("a3", "Alpha's second prompt.")];
  const line: Item = { id: "request-1", kind: "permission", time: "2026-11-30T10:00:02.5Z", tool: "Bash", text: "make two", outcome: "allowed" };
  core.conversations.set("t-a", before);
  t.after(laidOut());
  await withPage(t, core, async (page) => {
    await page.select("alpha");
    await page.click(page.button(toolsLabel(false)));
    const region = page.region();
    // The burst is the first row that reaches below the top.
    region.scrollTop = 340;
    await act(async () => {
      region.dispatchEvent(new FakeEvent("scroll"));
    });

    // bunki-core now gives the burst as two, with the line between.
    core.conversations.set("t-a", [before[0] as Item, burst("a2", 2, ["Bash"]), line, burst("a2-3", 1, ["Bash"]), before[2] as Item]);
    await page.tick(POLL_MS);
    assert.deepEqual(
      page.rows().map((r) => r.getAttribute("data-item")),
      ["a3", "a2-3", "request-1", "a2", "a1"],
    );
    assert.equal(region.scrollTop, 540, "the first part stays where the burst was");
  });
});

test("switching sessions starts the conversation from the top, and the next refresh leaves it there", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("t-a", "alpha"), task("t-b", "beta")];
  const items = [prompt("a1", "Alpha's first prompt.", true), closing("a2", "Alpha is done."), prompt("a3", "Alpha's second prompt.")];
  core.conversations.set("t-a", items);
  const beta = [prompt("b1", "Beta's first prompt.", true), closing("b2", "Beta is done."), prompt("b3", "Beta's second prompt.")];
  core.conversations.set("t-b", beta);
  t.after(laidOut());
  await withPage(t, core, async (page) => {
    await page.select("alpha");
    const region = page.region();
    region.scrollTop = 240;
    await act(async () => {
      region.dispatchEvent(new FakeEvent("scroll"));
    });
    // The browser's scroll event for the page's own reset comes later, if
    // at all before the next refresh; the fake DOM sends none.
    await page.select("beta");
    assert.equal(region.scrollTop, 0, "the newest items show");
    core.conversations.set("t-b", [...beta, closing("b4", "Second done.")]);
    await page.tick(POLL_MS);
    assert.equal(page.rows()[0]?.getAttribute("data-item"), "b4");
    assert.equal(region.scrollTop, 0, "the refresh doesn't move it back to where alpha was read");
  });
});
