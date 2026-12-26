// A click whose answer bunki-core has but can't tell the end of yet. The card
// says so and goes by itself, and the conversation then says how the request
// ended, all without a reload. Rendered into the fake DOM (see dom.ts), with
// node:test's mocked setInterval standing in for the page's timers.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { App } from "../src/App";
import { NOT_KNOWN } from "../src/PermissionCard";
import type { Card, Item, TaskEntry } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const WS = "/ws";

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 30; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

async function tick(t: TestContext, ms: number): Promise<void> {
  await act(async () => {
    t.mock.timers.tick(ms);
  });
  await settle();
}

function buttons(root: FakeElement, label: string): FakeElement[] {
  return elements(root).filter((e) => e.localName === "button" && e.textContent === label);
}

async function click(target: FakeElement | undefined): Promise<void> {
  assert.ok(target);
  await act(async () => {
    target.dispatchEvent(new FakeEvent("click"));
  });
  await settle();
}

// The usual order: the page's read takes the card away while the click still
// waits, and the 202 that comes after puts nothing back.
for (const [when, late] of [
  ["at once", false],
  ["once the card has gone", true],
] as const) {
  for (const [end, line] of [
    [{ outcome: "allowed" }, "Allowed Bash: ls"],
    [{ outcome: "refused", reason: "exited" }, "Bash request answered or ended in the session: ls"],
  ] as const) {
    test(`an answer not known yet, said ${when}, leaves no card behind, and ${end.outcome} then shows as a line`, async (t) => {
      t.mock.timers.enable({ apis: ["setInterval"] });
      // What bunki-core has. A claimed request has no card, for any window.
      let card: Card | undefined = { id: "r1", tool: "Bash", text: "ls", shortened: false, touches_bunki: false, raised_at: "2026-12-20T10:01:00Z" };
      const items: Item[] = [];
      let seq = 7;
      let say = () => {};
      const session: TaskEntry = { id: "d1", name: "d1", created: "2026-12-20T10:00:00Z", agent: "claude", workspace_root: WS, mark: "working" };
      const fetchFn: Fetch = withNeeds(async (input, init) => {
        if (init?.method === "POST" && input === "/api/tasks/d1/requests/r1") {
          card = undefined;
          if (late) {
            await new Promise<void>((resolve) => (say = resolve));
          }
          return reply(202, { reason: "not_known" });
        }
        if (input === "/api/changes") {
          return reply(200, { schema: "bunki.changes/v1", seq });
        }
        if (input.startsWith("/api/tasks/d1/conversation")) {
          return reply(200, { schema: "bunki.conversation/v1", task: { id: "d1", name: "d1" }, status: "ok", items, ...(card === undefined ? {} : { card }) });
        }
        if (input.startsWith("/api/lineage?root=")) {
          return reply(200, { schema: "bunki.lineage/v1", workspace_root: WS, status: "ok", links: [] });
        }
        if (input === "/api/tasks" || input === "/api/tasks?recent=1") {
          return reply(200, { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: [session] });
        }
        return reply(404, {});
      });
      const open = async () => {
        const container = dom.document.createElement("div");
        dom.document.body.appendChild(container);
        const root = createRoot(container as unknown as Element);
        // Left mounted by a failure, the page's timers would keep node running.
        t.after(() => act(async () => root.unmount()));
        await act(async () => {
          root.render(<App fetchFn={fetchFn} />);
        });
        await settle();
        await click(elements(container).find((e) => e.localName === "button" && e.childNodes.some((c) => c instanceof FakeElement && c.hasClass("task-name"))));
        return container;
      };
      const first = await open();
      await tick(t, 1000); // the page has read where the change count stands
      await click(buttons(first, "Allow once")[0]);
      assert.equal(first.textContent.includes(NOT_KNOWN), !late, first.textContent);

      // A second window opened meanwhile shows nothing of the request.
      const second = await open();
      assert.equal(buttons(second, "Allow once").length + buttons(second, "Deny").length, 0, second.textContent);
      assert.ok(!second.textContent.includes("Bash"), second.textContent);

      await tick(t, 5000);
      assert.equal(buttons(first, "Allow once").length, 0, "the card is still there");
      say();
      await settle();
      assert.equal(buttons(first, "Allow once").length + buttons(first, "Deny").length, 0, "the late answer brought the card back");
      assert.ok(!first.textContent.includes(NOT_KNOWN), first.textContent);

      // The page's types don't name refused yet; it draws such a line as any other end.
      items.push({ id: "request-r1", kind: "permission", time: "2026-12-20T10:01:09Z", tool: "Bash", text: "ls", ...end } as unknown as Item);
      seq++;
      await tick(t, 1000);
      for (const page of [first, second]) {
        assert.ok(page.textContent.includes(line), page.textContent);
      }
    });
  }
}
