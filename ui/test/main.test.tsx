// The page started the way the window starts it: this loads src/main.tsx
// itself, with a window of the test's own standing in for the browser, and
// looks at what the page asks of bunki-core. Every other presence test hands
// the page a stand-in to watch, so only this one fails when main.tsx or
// Start.tsx stops handing it the browser.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act } from "react";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();

const WS = "/work/ws";

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 40; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

test("a page started as the window starts it watches the browser it's in, and says when the person is in a session and when they leave", async (t) => {
  // main.tsx gives nothing to take the page down with. Its timers are the
  // test's, and once over nothing it asks is answered, so it does no more.
  t.mock.timers.enable({ apis: ["setInterval", "setTimeout"] });
  let over = false;
  const said: string[] = [];
  const fetchFn = async (input: string, init?: RequestInit): Promise<Response> => {
    if (over) {
      return new Promise(() => {});
    }
    if (input === "/api/presence") {
      const word = JSON.parse(String(init?.body)) as { workspace: string; task: string; state: string };
      said.push(`${word.workspace} ${word.task} ${word.state}`);
      return reply(200, { lease: "held" });
    }
    if (input === "/api/tasks") {
      const task = { id: "t-a", name: "t-a", created: "2026-11-30T10:00:00Z", agent: "claude", workspace_root: WS, mark: "your_turn" };
      return reply(200, { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: [task] });
    }
    if (input === "/api/workspaces") {
      return reply(200, { schema: "bunki.workspaces/v1", state: "ready", workspaces: [{ name: "tsuku", root: WS, skills: true }] });
    }
    if (/^\/api\/tasks\/t-a\/conversation/.test(input)) {
      return reply(200, { schema: "bunki.conversation/v1", task: { id: "t-a", name: "t-a" }, status: "ok", items: [] });
    }
    return reply(404, {});
  };

  // The window's own events, which dom.ts's window drops.
  const listeners = new Map<string, Set<(event: unknown) => void>>();
  const stored = new Map([["bunki.credential", "cred"]]);
  let focused = true;
  Object.assign(dom.window, {
    addEventListener: (type: string, fn: (event: unknown) => void) => {
      listeners.set(type, (listeners.get(type) ?? new Set()).add(fn));
    },
    removeEventListener: (type: string, fn: (event: unknown) => void) => listeners.get(type)?.delete(fn),
    location: { protocol: "http:", href: `http://127.0.0.1/?workspace=${encodeURIComponent(WS)}`, origin: "http://127.0.0.1", pathname: "/", search: `?workspace=${encodeURIComponent(WS)}`, hash: "" },
    history: { replaceState: () => {} },
    localStorage: {
      getItem: (k: string) => stored.get(k) ?? null,
      setItem: (k: string, v: string) => stored.set(k, v),
      removeItem: (k: string) => stored.delete(k),
    },
    fetch: fetchFn,
    setTimeout: (fn: () => void, ms: number) => setTimeout(fn, ms),
    clearTimeout: (timer: ReturnType<typeof setTimeout>) => clearTimeout(timer),
  });
  const root = dom.document.createElement("div");
  dom.document.body.appendChild(root);
  Object.assign(dom.document, {
    getElementById: (id: string) => (id === "root" ? root : null),
    hasFocus: () => focused,
    hidden: false,
  });

  try {
    await act(async () => {
      await import("../src/main");
    });
    await settle();
    assert.deepEqual(said, [], "no session is open yet");
    const row = elements(root).find((e) => e.localName === "button" && e.hasClass("task"));
    assert.ok(row instanceof FakeElement, root.textContent);
    await act(async () => {
      row.dispatchEvent(new FakeEvent("click"));
    });
    await settle();
    assert.equal(said[said.length - 1], `${WS} t-a present`, said.join(", "));

    const fold = elements(root).find((e) => e.hasClass("rail-fold"));
    assert.ok(fold instanceof FakeElement);
    await act(async () => {
      fold.dispatchEvent(new FakeEvent("click"));
    });
    assert.match(stored.get("bunki.frame") ?? "", /"folded":true/, "the window's own storage keeps the fold");

    focused = false;
    await act(async () => {
      for (const fn of listeners.get("blur") ?? []) {
        fn({ type: "blur", isTrusted: true });
      }
    });
    await settle();
    assert.notEqual(said[said.length - 1], `${WS} t-a present`, "the window losing focus is seen");
  } finally {
    over = true;
    await settle();
  }
});
