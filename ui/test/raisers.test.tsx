// Covers, rendered, which raisers the page reads by name and how those reads
// share the wait poller with the harness reads: a raiser under the tree that
// owns its need, but not one marked Not running, and not one whose own
// harness read already names the same koto session; a Working raiser is
// read. Both kinds together never have more than 4 reads in flight.
// needstop.test.ts covers the rules on their own.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { App } from "../src/App";
import { STOP_UNKNOWN } from "../src/NeedItem";
import type { Need, TaskEntry, WaitDoc } from "../src/types";
import { WAIT_IN_FLIGHT } from "../src/waits";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const WS = "/ws";

function task(id: string, mark: TaskEntry["mark"], created: string): TaskEntry {
  return { id, name: id, created, agent: "claude", workspace_root: WS, mark };
}

function need(identity: string, name: string, taskId?: string): Need {
  return {
    identity,
    need_kind: "ask",
    text: `Text ${identity}`,
    shortened: false,
    notify_text: `Text ${identity}`,
    choices: [],
    age_seconds: 60,
    raised_by: taskId === undefined ? { name } : { name, task_id: taskId },
  };
}

// waitOf is an ok wait answer for a session, armed on the need it names,
// which it marks blocking.
function waitOf(session: string, identity: string): WaitDoc {
  return {
    status: "ok",
    armed: true,
    reason: "koto",
    session,
    wait: { recorded_at: "2026-12-18T09:55:00Z", activity_hook: "seen", items: [{ kind: "need", needs: [identity], met: false }], ended_at: null },
    needs: [{ identity, need_kind: "ask", blocking: true }],
  };
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 30; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

test("the page reads each need's raiser by name under its tree, skipping a Not running one and one its harness read covers, 4 wait reads in flight at most", async () => {
  const tasks = [
    task("top", "working", "2026-12-18T09:00:00Z"),
    task("r-turn", "your_turn", "2026-12-18T09:10:00Z"),
    task("r-off", "not_running", "2026-12-18T09:20:00Z"),
    task("r-work", "working", "2026-12-18T09:30:00Z"),
  ];
  const links = ["r-turn", "r-off", "r-work"].map((id) => ({ id, parent: "top" }));
  const unlisted = ["u1", "u2", "u3", "u4", "u5"];
  const needs = [
    need("n-turn", "anchor-r-turn", "r-turn"),
    need("n-off", "anchor-r-off", "r-off"),
    need("n-work", "anchor-r-work", "r-work"),
    ...unlisted.map((u) => need(`n-${u}`, `anchor-${u}`)),
  ];

  // Every wait read, harness or raiser, is held until the test lets it go,
  // so the reads in flight can be counted.
  const held: { path: string; answer: () => void }[] = [];
  const asked: string[] = [];
  let inFlight = 0;
  let most = 0;
  const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });
  const fetchFn: Fetch = async (input) => {
    if (input === "/api/tasks") {
      return json({ schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks });
    }
    if (input.startsWith("/api/lineage?root=")) {
      return json({ schema: "bunki.lineage/v1", workspace_root: WS, status: "ok", links });
    }
    const harness = /^\/api\/tasks\/([^/]+)\/wait$/.exec(input);
    const raiser = /^\/api\/tasks\/top\/raisers\/([^/]+)\/wait$/.exec(input);
    if (harness !== null || raiser !== null) {
      asked.push(input);
      inFlight++;
      most = Math.max(most, inFlight);
      const doc = harness !== null ? waitOf(`anchor-${harness[1] ?? ""}`, "n-turn") : waitOf(decodeURIComponent(raiser?.[1] ?? ""), "n-work");
      return new Promise<Response>((resolve) => {
        held.push({
          path: input,
          answer: () => {
            inFlight--;
            resolve(json(doc));
          },
        });
      });
    }
    return new Response("not found", { status: 404 });
  };

  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(<App fetchFn={withNeeds(fetchFn, (id) => (id === "top" ? needs : undefined))} />);
  });
  try {
    await settle();
    // Let the reads go a few at a time until none is left, counting those
    // in flight all along.
    for (let round = 0; round < 20 && held.length > 0; round++) {
      assert.ok(inFlight <= WAIT_IN_FLIGHT, `${inFlight} wait reads in flight`);
      for (const h of held.splice(0, 2)) {
        h.answer();
      }
      await settle();
    }
    assert.equal(held.length, 0, "every read answered");
    assert.equal(most, WAIT_IN_FLIGHT, "harness and raiser reads share the 4 slots, and fill them");

    const raiserReads = asked.filter((p) => p.includes("/raisers/"));
    assert.deepEqual(
      [...new Set(raiserReads)].sort(),
      ["anchor-r-work", ...unlisted.map((u) => `anchor-${u}`)].map((n) => `/api/tasks/top/raisers/${n}/wait`).sort(),
      "the Working raiser and each unlisted one, once each this cycle; never the Not running one or the one its harness read covers",
    );
    assert.equal(raiserReads.length, 6, "each raiser read once in the cycle");
    assert.deepEqual(
      asked.filter((p) => !p.includes("/raisers/")),
      ["/api/tasks/r-turn/wait"],
      "the one stopped session's harness read",
    );

    // The answers reach the Waiting screen: the raiser at its turn is stopped on its
    // need (its harness read), the Working one has moved past its.
    await act(async () => {
      elements(container).find((e) => e.hasClass("rail-waiting"))?.dispatchEvent(new FakeEvent("click"));
    });
    const items = elements(container).filter((e) => e.hasClass("home-need"));
    const mark = (text: string) => {
      const item = items.find((i) => elements(i).some((e) => e.hasClass("need-text") && e.textContent === text)) as FakeElement;
      return elements(item).find((e) => e.hasClass("ask-toggle"))?.getAttribute("title")?.split("\n").at(-1);
    };
    assert.equal(mark("Text n-turn"), "Session is stopped on this");
    assert.equal(mark("Text n-work"), "Session isn't stopped on this");
    assert.equal(mark("Text n-off"), STOP_UNKNOWN, "nobody can tell of a Not running raiser's need");
  } finally {
    for (const h of held.splice(0)) {
      h.answer();
    }
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
});
