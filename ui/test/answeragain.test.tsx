// A look at a question that got no word is made again by itself: from a koto that's too
// slow at first to the buttons, at what pace, and when it stops. And what the open question
// says until it's known whether it can be answered here.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act, useEffect, useState, type ReactElement } from "react";
import { LOOK_AGAIN_MOST_MS, LOOK_AGAIN_MS, useAnswering } from "../src/answering";
import type { Fetch } from "../src/api";
import { App } from "../src/App";
import { useAskStates } from "../src/askStates";
import type { BandTree } from "../src/lineage";
import { NOT_HERE_LEAD, PENDING_LEAD } from "../src/OpenAsk";
import type { Need } from "../src/types";
import { elements, FakeEvent, installDom, type FakeElement } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const WS = "/work/ws";
const ASK: Need = {
  identity: "lead/q1",
  need_kind: "ask",
  text: "Ship it?",
  shortened: false,
  notify_text: "Ship it?",
  choices: [
    { label: "Approve", label_shortened: false, meaning: "confirmed", meaning_shortened: false, key: "approve" },
    { label: "Send back", label_shortened: false, meaning: "declined", meaning_shortened: false, key: "send_back" },
  ],
  age_seconds: 60,
  raised_by: { name: "anchor-lead", task_id: "lead" },
};

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}
// slow is bunki-core's word that it couldn't find out, as when koto takes too long.
const slow = () => reply(503, { error: "bunki couldn't find out whether this can be answered here" });
const looked = () => reply(200, { schema: "bunki.need-answer/v1", buttons: true });

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 30; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

interface Held {
  run: () => void;
  ms: number;
}

// holdingTimers keeps every timer of more than three seconds that starts during body, and
// wasn't cleared, for the test to run.
async function holdingTimers(body: (held: Map<unknown, Held>) => Promise<void>): Promise<void> {
  const { setTimeout: set, clearTimeout: clear } = globalThis;
  const held = new Map<unknown, Held>();
  globalThis.setTimeout = ((run: () => void, ms?: number) => {
    const timer = set(ms === undefined || ms <= 3000 ? run : () => {}, ms === undefined || ms <= 3000 ? ms : 0);
    if (ms !== undefined && ms > 3000) {
      held.set(timer, { run, ms });
    }
    return timer;
  }) as typeof setTimeout;
  globalThis.clearTimeout = ((timer: ReturnType<typeof setTimeout>) => {
    held.delete(timer);
    clear(timer);
  }) as typeof clearTimeout;
  try {
    await body(held);
  } finally {
    globalThis.setTimeout = set;
    globalThis.clearTimeout = clear;
  }
}

// round runs what's held so far, and says how long each of them was to wait.
async function round(held: Map<unknown, Held>): Promise<number[]> {
  const now = [...held.values()];
  held.clear();
  await act(async () => now.forEach((h) => h.run()));
  await settle();
  return now.map((h) => h.ms);
}

async function drawn(ui: ReactElement, body: (root: FakeElement) => Promise<void>): Promise<void> {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => root.render(ui));
  await settle();
  try {
    await body(container);
  } finally {
    await act(async () => root.unmount());
    container.remove();
  }
}

async function click(el: FakeElement | undefined): Promise<void> {
  assert.ok(el);
  await act(async () => {
    el.dispatchEvent(new FakeEvent("click"));
  });
  await settle();
}

const byClass = (root: FakeElement, name: string) => elements(root).filter((e) => e.hasClass(name));

// coreWith is bunki-core with one session, whose look at its question is answered by look.
function coreWith(look: () => Response, needs: () => Need[]): Fetch {
  const core: Fetch = async (input) => {
    if (input.endsWith("/answer")) {
      return look();
    }
    switch (input.split("?")[0]) {
      case "/api/tasks":
        return reply(200, { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: [{ id: "lead", name: "lead", created: "2026-11-30T10:00:00Z", agent: "claude", workspace_root: WS, mark: "working" }] });
      case "/api/workspaces":
        return reply(200, { schema: "bunki.workspaces/v1", state: "ready", workspaces: [{ name: "tsuku", root: WS, skills: true }] });
      case "/api/lineage":
        return reply(200, { schema: "bunki.lineage/v1", workspace_root: WS, status: "ok", links: [] });
    }
    return reply(404, {});
  };
  return withNeeds(core, needs);
}

async function openAsk(root: FakeElement): Promise<void> {
  await click(byClass(root, "rail-waiting")[0]);
  await click(elements(root).find((e) => e.localName === "button" && e.textContent === "Ship it?"));
}

test("with koto too slow at first, the buttons come by themselves: no reload, and the person stays on the screen", async () => {
  let look = slow;
  let looks = 0;
  const core = coreWith(() => (looks++, look()), () => [ASK]);
  await holdingTimers((held) =>
    drawn(<App fetchFn={core} />, async (root) => {
      await openAsk(root);
      const waits = () => {
        assert.equal(byClass(root, "ask-where")[0]?.textContent, PENDING_LEAD, "nothing is said about answering here");
        assert.equal(byClass(root, "ask-answer").length, 0);
      };
      waits();
      assert.equal(looks, 1);
      await round(held);
      waits();
      assert.equal(looks, 2, "it's looked at again, and koto is still slow");
      look = looked;
      await round(held);
      assert.equal(looks, 3);
      assert.equal(byClass(root, "ask-answer")[0]?.textContent.startsWith("ApproveSend back"), true);
      await round(held);
      assert.equal(looks, 3, "a look that got its word is the last");
    }),
  );
});

test("while a question's details are still read, nothing says that it can't be answered here", async () => {
  // As bunki-core gives it: no option has a key until the details are there.
  const keyless = ASK.choices.map(({ key: _, ...c }) => c);
  let ask: Need = { ...ASK, choices: keyless, content: { status: "reading" } };
  const core = coreWith(looked, () => [ask]);
  await holdingTimers((held) =>
    drawn(<App fetchFn={core} />, async (root) => {
      await openAsk(root);
      const where = () => byClass(root, "ask-where")[0]?.textContent;
      assert.equal(byClass(root, "ask-missing")[0]?.textContent, "Reading the details");
      assert.equal(where(), PENDING_LEAD);
      ask = { ...ask, content: { status: "none" } };
      await round(held);
      assert.equal(where(), NOT_HERE_LEAD, "with the details read, no key is a no");
      ask = { ...ASK, content: { status: "none" } };
      await round(held);
      assert.equal(where(), PENDING_LEAD);
      assert.equal(byClass(root, "ask-answer")[0]?.textContent.startsWith("ApproveSend back"), true);
    }),
  );
});

// probe draws useAnswering alone, seeing one question while it's listed, and gives the test
// what it can change.
async function probe(fetchFn: Fetch, body: (set: (to: { lost?: boolean; listed?: boolean; root?: string }) => Promise<void>, root: FakeElement) => Promise<void>): Promise<void> {
  let change: (to: object) => void = () => {};
  function Probe() {
    const [now, setNow] = useState({ lost: false, listed: true, root: WS });
    change = (to) => setNow((was) => ({ ...was, ...to }));
    const { lost, listed, root } = now;
    const states = useAskStates(root);
    const { see } = useAnswering(states, { fetchFn, lost, root });
    useEffect(() => see(listed ? ([{ top: { task: { id: "lead" } }, items: [{ kind: "need", need: ASK }] }] as unknown as BandTree[]) : []), [see, lost, listed, root]);
    return <p>{states.of(ASK.identity).look ?? "none"}</p>;
  }
  await drawn(<Probe />, (root) =>
    body(async (to) => {
      await act(async () => change(to));
      await settle();
    }, root),
  );
}

// pauses are the held timers that look again; a look's own time limit is cleared as it ends.
const pauses = (held: Map<unknown, Held>) => [...held.values()].map((h) => h.ms);

test("each pause before the next look is twice as long as the last, up to a limit, and starts anew when the connection comes back", async () => {
  let looks = 0;
  const fetchFn: Fetch = async () => (looks++, slow());
  await holdingTimers((held) =>
    probe(fetchFn, async (set) => {
      const waited: number[] = [];
      for (let i = 0; i < 6; i++) {
        waited.push(...(await round(held)));
      }
      assert.deepEqual(waited, [1, 2, 4, 8].map((n) => n * LOOK_AGAIN_MS).concat(LOOK_AGAIN_MOST_MS, LOOK_AGAIN_MOST_MS));
      assert.equal(looks, 7);
      await set({ lost: true });
      await round(held);
      assert.equal(looks, 7, "nothing is looked at while the connection is lost");
      await set({ lost: false });
      assert.equal(looks, 8);
      assert.deepEqual(pauses(held), [LOOK_AGAIN_MS]);
    }),
  );
});

test("a question that left the list isn't looked at again, and one that comes back is, once", async () => {
  let looks = 0;
  const fetchFn: Fetch = async () => (looks++, slow());
  await holdingTimers((held) =>
    probe(fetchFn, async (set) => {
      await set({ listed: false });
      await round(held);
      assert.equal(looks, 1);
      assert.deepEqual(pauses(held), []);
      await set({ listed: true });
      assert.equal(looks, 2);
      assert.deepEqual(pauses(held), [LOOK_AGAIN_MS]);
    }),
  );
});

test("no look is made or planned once the page has gone, whether it goes during a pause or a look", async () => {
  for (const during of ["pause", "look"]) {
    let looks = 0;
    let end: (r: Response) => void = () => {};
    const fetchFn: Fetch = () => (looks++, during === "pause" ? Promise.resolve(slow()) : new Promise((resolve) => (end = resolve)));
    await holdingTimers(async (held) => {
      await probe(fetchFn, async () => assert.equal(looks, 1));
      end(slow());
      await settle();
      await round(held);
      assert.equal(looks, 1, during);
      assert.deepEqual(pauses(held), [], during);
    });
  }
});

test("a question never has two looks at once, though its workspace is left and shown again during the first", async () => {
  const ends: ((r: Response) => void)[] = [];
  const fetchFn: Fetch = () => new Promise((resolve) => ends.push(resolve));
  await holdingTimers((held) =>
    probe(fetchFn, async (set, root) => {
      await set({ root: "/work/other", listed: false });
      await set({ root: WS, listed: true });
      assert.equal(ends.length, 1, "the second waits for the first");
      ends[0]?.(slow());
      await settle();
      assert.equal(ends.length, 2);
      ends[1]?.(looked());
      await settle();
      assert.equal(root.textContent, "yes");
      assert.deepEqual(pauses(held), [], "the first plans none of its own");
    }),
  );
});
