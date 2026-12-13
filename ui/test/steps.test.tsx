// The selected task's workflow step, rendered into a fake DOM (see dom.ts)
// by the whole page, with a fake core answering the page's fetches with the
// documents bunki-core serves for the fixture.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { Fetch } from "../src/api";
import { App } from "../src/App";
import { Conversation } from "../src/Conversation";
import { UNREADABLE_STEP } from "../src/StepLine";
import type { Conversation as ConversationDoc, Steps, TaskList as TaskListDoc } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

// The fixture's task and the row its fake koto lists (core/tools/fixture).
const TASK = "dispatch-fix-report";
const LINE = "scope-report-export hop_prd last activity 2026-12-13T14:27:37.960Z";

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

// core answers the list, the conversation and the step read; steps is what
// the step read answers, a document or a status code.
function core(steps: Steps | number): { fetch: Fetch; calls: string[] } {
  const calls: string[] = [];
  const fetch: Fetch = async (input) => {
    calls.push(input);
    switch (input) {
      case "/api/tasks":
        return json(list);
      case `/api/tasks/${TASK}/conversation`:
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
// returns the conversation section's child elements, in order.
async function selected(fake: { fetch: Fetch }, body: (section: FakeElement[], text: string) => void): Promise<void> {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  try {
    await act(async () => {
      root.render(<App fetchFn={fake.fetch} />);
    });
    await settle();
    const button = elements(container).find((e) => e.localName === "button" && e.textContent.startsWith("fix-report-export"));
    assert.ok(button !== undefined, container.textContent);
    await act(async () => {
      button.dispatchEvent(new FakeEvent("click"));
    });
    await settle();
    const section = elements(container).find((e) => e.hasClass("conversation"));
    assert.ok(section !== undefined, container.textContent);
    const children = section.childNodes.filter((n): n is FakeElement => n instanceof FakeElement);
    body(children, container.textContent);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
}

test("selecting a task shows its running workflow's line between the header and the first item", async () => {
  const fake = core(running);
  await selected(fake, (children, text) => {
    const kinds = children.map((c) => c.localName + (c.hasClass("step-line") ? ".step-line" : c.hasClass("items") ? ".items" : ""));
    const header = kinds.indexOf("header");
    assert.ok(header >= 0, `a header: ${kinds.join(",")}`);
    assert.equal(kinds[header + 1], "ul.step-line", `the step line comes right after the header: ${kinds.join(",")}`);
    assert.equal(kinds[header + 2], "ol.items", `and right before the first item: ${kinds.join(",")}`);
    const line = children[header + 1] as FakeElement;
    assert.equal(line.textContent, LINE);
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
    for (const shown of ["scope-report-export", "hop_prd", "last activity", "2026-12-13"]) {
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
    const items = elements(lines[0] as FakeElement).filter((e) => e.localName === "li");
    assert.deepEqual(
      items.map((li) => li.textContent),
      [
        "later hop_plan last activity 2026-12-13T11:00:00.5Z",
        "a-run s1 last activity 2026-12-13T10:00:00Z",
        "b-run s2 last activity 2026-12-13T10:00:00Z",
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
  assert.match(shown, /<\/header><ul class="step-line"[^>]*><li>scope-report-export hop_prd last activity <time/);
});
