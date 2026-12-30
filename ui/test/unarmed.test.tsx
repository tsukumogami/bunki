// Covers where the Stuck fault and the owner's turn are drawn in the rail:
// a collapsed tree node counts the Stuck sessions it hides beside its
// toggle, a mode answer never moves a row or changes the count over the list, and
// the page works its wait lines out against a clock that moves on, so a
// "today" time and "Recorded N min" don't go stale.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act, type ReactElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { Fetch } from "../src/api";
import { App, WAIT_CLOCK_MS } from "../src/App";
import type { LineageByRoot } from "../src/lineage";
import { toggleLabel, stuckLabel } from "../src/SessionTree";
import { TaskList } from "../src/TaskList";
import { WaitingCount } from "../src/WaitingScreen";
import type { TaskEntry, TaskList as TaskListDoc, WaitDoc } from "../src/types";
import { OWNER_TURN, RECORDED, sessionWaits, timeWords, type ModeRead, type SessionWaits, type WaitRead } from "../src/waits";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";
import { railFor } from "./railfor";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const WS = "/ws";
const NOW = Date.parse("2026-12-17T10:00:00Z");

function task(id: string, over: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: new Date(NOW - 60_000).toISOString(), agent: "claude", workspace_root: WS, mark: "your_turn", ...over };
}

function unarmed(reason = "none-declared"): WaitRead {
  return {
    state: "read",
    doc: {
      status: "ok",
      armed: false,
      reason,
      session: "anchor-x",
      wait: { recorded_at: "2026-12-17T09:55:00Z", activity_hook: "seen", items: [{ kind: "checks", checks: ["build"], met: false }], ended_at: null },
      needs: [],
    },
  };
}

const INTERACTIVE: ModeRead = { state: "read", doc: { status: "interactive" } };
const NOT_INTERACTIVE: ModeRead = { state: "read", doc: { status: "not_interactive" } };

// The tree: lead dispatched w1, w2 and w3, and w1 dispatched w1a; calm
// dispatched c1. w1, w1a and w2 aren't interactive and stopped with nothing
// armed; w3 and c1 are interactive.
const list: TaskListDoc = {
  schema: "bunki.task-list/v1",
  mode: "listing",
  problems: [],
  tasks: [task("lead", { mark: "working" }), task("w1"), task("w1a"), task("w2"), task("w3"), task("calm", { mark: "working" }), task("c1")],
};
const lineage: LineageByRoot = new Map([
  [
    WS,
    {
      state: "ok",
      links: [
        { id: "w1", parent: "lead" },
        { id: "w1a", parent: "w1" },
        { id: "w2", parent: "lead" },
        { id: "w3", parent: "lead" },
        { id: "c1", parent: "calm" },
      ],
    },
  ],
]);
const reads = new Map<string, WaitRead>(["w1", "w1a", "w2", "w3", "c1"].map((id) => [id, unarmed()]));
const modes = new Map<string, ModeRead>([
  ["w1", NOT_INTERACTIVE],
  ["w1a", NOT_INTERACTIVE],
  ["w2", NOT_INTERACTIVE],
  ["w3", INTERACTIVE],
  ["c1", INTERACTIVE],
]);

function shown(m: ReadonlyMap<string, ModeRead> = modes): SessionWaits {
  return sessionWaits(list.tasks, reads, { now: NOW, timeZone: "UTC" }, m);
}

function rail(waits: SessionWaits): ReactElement {
  const from = railFor(list, { lineage });
  return (
    <>
      <WaitingCount waiting={from.waiting} lost={false} current={false} onOpen={() => {}} />
      <TaskList list={list} rail={from} waits={waits} selected={null} failed={false} onSelect={() => {}} now={NOW} />
    </>
  );
}

async function mounted(ui: ReactElement, body: (root: FakeElement) => Promise<void>): Promise<void> {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(ui);
  });
  try {
    await body(container);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
}

async function click(el: FakeElement): Promise<void> {
  await act(async () => {
    el.dispatchEvent(new FakeEvent("click"));
  });
}

// said is what a row's description says.
function said(row: FakeElement): string {
  return row.getAttribute("aria-description") ?? "";
}

function toggle(root: FakeElement, name: string, open: boolean): FakeElement {
  const found = elements(root).filter((e) => e.localName === "button" && e.getAttribute("aria-label") === toggleLabel(name, open));
  assert.equal(found.length, 1, `one toggle for ${name}`);
  return found[0] as FakeElement;
}

// counts are the collapsed nodes' stuck counts: each one's accessible
// name and the number it shows.
function counts(root: FakeElement): [string | null, string][] {
  return elements(root)
    .filter((e) => e.hasClass("tree-stuck"))
    .map((e) => [e.getAttribute("aria-label"), e.textContent]);
}

test("a collapsed node shows a small Stuck mark and the number of Stuck sessions it hides; one hiding none shows nothing", async () => {
  await mounted(rail(shown()), async (root) => {
    assert.deepEqual(counts(root), [], "nothing while every node is open");
    await click(toggle(root, "lead", true));
    assert.deepEqual(counts(root), [["3 stuck sessions hidden below", "3"]], "w1, its child w1a and w2; w3 is the owner's turn");
    const count = elements(root).find((e) => e.hasClass("tree-stuck")) as FakeElement;
    assert.equal(count.getAttribute("role"), "img");
    assert.ok(count.hasClass("mark-stuck"), "drawn in the Stuck mark's colour");
    assert.ok(elements(count).some((e) => e.localName === "svg" && e.getAttribute("aria-hidden") === "true"), "the triangle is hidden from assistive technology");
    await click(toggle(root, "calm", true));
    assert.equal(counts(root).length, 1, "calm hides only an interactive session, so it shows nothing");
    await click(toggle(root, "lead", false));
    assert.deepEqual(counts(root), [], "expanding the node removes the count");
  });
  assert.equal(stuckLabel(1), "1 stuck session hidden below");
  assert.equal(stuckLabel(2), "2 stuck sessions hidden below");
});

test("a Stuck or owner's-turn stop never moves a row or changes the count over the list", () => {
  const order = (html: string) => [...html.matchAll(/<span class="task-name">([^<]*)<\/span>/g)].map((m) => m[1]);
  const count = (html: string) => /<span class="rail-count[^"]*">([^<]*)<\/span>/.exec(html)?.[1];
  const pending = renderToStaticMarkup(rail(shown(new Map())));
  const first = renderToStaticMarkup(rail(shown()));
  assert.ok(first.includes("mark-stuck"), "the Stuck mark is drawn");
  assert.ok(first.includes(OWNER_TURN), "the owner's turn line is drawn");
  // Identical answers draw the same rail.
  assert.equal(renderToStaticMarkup(rail(shown(new Map(modes)))), first);
  // A mode read failed after a good one, or not answered yet, keeps the
  // order and the count; only the mark and line change.
  const failed = renderToStaticMarkup(rail(shown(new Map([...modes, ["w1", { state: "failed" } as ModeRead], ["w3", { state: "failed" } as ModeRead]]))));
  for (const html of [failed, pending]) {
    assert.deepEqual(order(html), order(first));
    assert.equal(count(html), count(first));
  }
  assert.ok(failed.includes("Can't tell what it waits for") || failed.includes("Can&#x27;t tell what it waits for"), "the failed read reads can't tell");
});

test("the wait lines are worked out against a clock that moves on: a today time and Recorded N min change past midnight and past a minute", async (t) => {
  assert.ok(WAIT_CLOCK_MS <= 30_000, "the clock ticks at least every 30 seconds");
  // 23:59:00 local, with the wait recorded 30 seconds before and waiting
  // until 23:59:50 the same day.
  const start = new Date(2026, 11, 17, 23, 59, 0).getTime();
  t.mock.timers.enable({ apis: ["setInterval", "Date"], now: start });
  const at = new Date(2026, 11, 17, 23, 59, 50).toISOString();
  const doc: WaitDoc = {
    status: "ok",
    armed: true,
    reason: "koto",
    session: "anchor-timed",
    wait: { recorded_at: new Date(start - 30_000).toISOString(), activity_hook: "seen", items: [{ kind: "time", at, met: false }], ended_at: null },
    needs: [],
  };
  const fetchFn: Fetch = async (input) => {
    const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });
    if (input === "/api/tasks") {
      return json({ schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: [{ ...task("timed"), created: null }] });
    }
    if (input === "/api/tasks/timed/wait") {
      return json(doc);
    }
    if (input.startsWith("/api/tasks/timed/conversation")) {
      return json({ schema: "bunki.conversation/v1", task_id: "timed", items: [], start: 0 });
    }
    return new Response("not found", { status: 404 });
  };
  const settle = async () => {
    await act(async () => {
      for (let i = 0; i < 30; i++) {
        await new Promise<void>((resolve) => setImmediate(resolve));
      }
    });
  };
  await mounted(<App fetchFn={withNeeds(fetchFn)} />, async (root) => {
    await settle();
    const rowOf = () =>
      elements(root).find(
        (e) => e.localName === "button" && e.childNodes.some((c) => c instanceof FakeElement && c.hasClass("task-name") && c.textContent === "timed"),
      ) as FakeElement;
    await click(rowOf());
    await settle();
    const today = timeWords(at, start);
    assert.ok(said(rowOf()).includes(today), `before midnight the row says ${today}: ${said(rowOf())}`);
    assert.ok(root.textContent.includes(`${RECORDED} now`), `recorded now: ${root.textContent}`);

    await act(async () => {
      t.mock.timers.tick(WAIT_CLOCK_MS);
    });
    await settle();
    await act(async () => {
      t.mock.timers.tick(WAIT_CLOCK_MS);
    });
    await settle();
    const later = timeWords(at, start + 2 * WAIT_CLOCK_MS);
    assert.notEqual(later, today, "past midnight the time names its day");
    const [day, hour] = [later.slice(0, later.lastIndexOf(" ")), later.slice(later.lastIndexOf(" ") + 1)];
    assert.ok(said(rowOf()).includes(`on ${day} at ${hour}`), `past midnight the row says ${later}: ${said(rowOf())}`);
    assert.ok(root.textContent.includes(`${RECORDED} 1 min`), `recorded a minute ago: ${root.textContent}`);
  });
});
