// An option that's pressed near the screen's edge opens its confirmation out of view. The screen
// scrolls then, just far enough, and at no other time.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { act, type ReactElement } from "react";
import type { Fetch } from "../src/api";
import { App } from "../src/App";
import { SETTLE_MS } from "../src/cardPlace";
import type { Need } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const WS = "/work/ws";
// The screen shows what's between these two lines of the window.
const TOP = 100;
const BOTTOM = 700;
// OUTLINE is the room for the outline of the button with the focus.
const OUTLINE = 4;
const ROW = 30;

const ask = (id: string): Need => ({
  identity: `lead/${id}`,
  need_kind: "ask",
  text: `Question ${id}?`,
  shortened: false,
  notify_text: `Question ${id}?`,
  choices: [
    { label: `Approve ${id}`, label_shortened: false, meaning: "confirmed", meaning_shortened: false, key: "approve" },
    { label: `Send back ${id}`, label_shortened: false, meaning: "declined", meaning_shortened: false, key: "send_back" },
  ],
  age_seconds: 60,
  raised_by: { name: "anchor-lead", task_id: "lead" },
});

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

const byClass = (root: FakeElement, name: string) => elements(root).filter((e) => e.hasClass(name));
const button = (root: FakeElement, name: string) => elements(root).find((e) => e.localName === "button" && e.textContent === name);

async function click(el: FakeElement | undefined, at?: number): Promise<void> {
  assert.ok(el);
  await act(async () => {
    el.dispatchEvent(new FakeEvent("click", at === undefined ? {} : { timeStamp: at }));
  });
  await settle();
}

interface Page {
  root: FakeElement;
  screen: FakeElement;
  // sent is what was sent, and read has the page read the questions once more.
  sent: string[];
  read: () => Promise<void>;
}

// onScreen draws the Waiting screen with two questions, one under the other. The first
// one's sentence is start pixels down the page. Its options stand under it, or the
// confirmation, tall pixels high, with its buttons at its end.
async function onScreen(start: number, tall: number, body: (page: Page) => Promise<void>): Promise<void> {
  const sent: string[] = [];
  const core: Fetch = async (input, init) => {
    if (input.endsWith("/answer")) {
      if (init?.method === "POST") {
        sent.push(String(init.body));
        return reply(200, { schema: "bunki.need-answered/v1", result: "recorded" });
      }
      return reply(200, { schema: "bunki.need-answer/v1", buttons: true });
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
  let needs = [ask("q1"), ask("q2")];
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const screenOf = () => byClass(container, "main")[0] as FakeElement;
  const confirming = () => byClass(container, "ask-confirm").length > 0;
  // place is how far down the page an element stands, and how high it is.
  const place = (el: FakeElement): [number, number] => {
    const first = start + ROW;
    const second = first + (confirming() ? tall : ROW);
    if (el.hasClass("ask-confirm")) {
      return [first, tall];
    }
    const its = byClass(container, "ask").findIndex((a) => elements(a).includes(el));
    if (el.localName !== "button" || its < 0) {
      return [0, 0];
    }
    if (el.hasClass("ask-toggle")) {
      return [its === 0 ? start : second, ROW];
    }
    return [its === 1 ? second + ROW : confirming() ? first + tall - ROW : first, ROW];
  };
  const proto = FakeElement.prototype as unknown as { getBoundingClientRect?: (this: FakeElement) => unknown };
  proto.getBoundingClientRect = function () {
    if (this.hasClass("main")) {
      return { top: TOP, bottom: BOTTOM, left: 0, right: 100 };
    }
    const [down, high] = place(this);
    const top = TOP + down - screenOf().scrollTop;
    return { top, bottom: top + high, left: 0, right: 100 };
  };
  const real = globalThis.setTimeout;
  const held: (() => void)[] = [];
  globalThis.setTimeout = ((run: () => void, ms?: number) => {
    if (ms === undefined || ms <= 3000) {
      return real(run, ms);
    }
    held.push(run);
    return real(() => {}, 0);
  }) as typeof setTimeout;
  const root = createRoot(container as unknown as Element);
  try {
    await act(async () => root.render((<App fetchFn={withNeeds(core, () => needs)} />) as ReactElement));
    await settle();
    await click(byClass(container, "rail-waiting")[0]);
    const read = async () => {
      needs = needs.map((n) => ({ ...n, age_seconds: n.age_seconds + 5 }));
      await act(async () => held.splice(0).forEach((run) => run()));
      await settle();
    };
    await body({ root: container, screen: screenOf(), sent, read });
  } finally {
    await act(async () => root.unmount());
    container.remove();
    globalThis.setTimeout = real;
    delete proto.getBoundingClientRect;
  }
}

test("a confirmation that would open below the screen's edge is scrolled into view, just far enough to show it whole", async () => {
  const height = BOTTOM - TOP;
  for (const tall of [120, height - OUTLINE]) {
    // The option is the last thing in view, so all of the confirmation but a row is below the edge.
    await onScreen(height - 2 * ROW, tall, async ({ root, screen }) => {
      await click(button(root, "Approve q1"));
      const its = (byClass(root, "ask-confirm")[0] as unknown as Element).getBoundingClientRect();
      assert.equal(its.bottom, BOTTOM - OUTLINE);
      assert.ok(its.top >= TOP);
      assert.equal(screen.scrollTop, tall - ROW + OUTLINE);
    });
  }
});

test("a confirmation that's in view when it opens scrolls nothing", async () => {
  // The last one ends, with the outline, just at the edge.
  for (const [start, scrolled] of [[100, 0], [500, 300], [BOTTOM - TOP - ROW - 120 - OUTLINE, 0]] as const) {
    await onScreen(start, 120, async ({ root, screen }) => {
      screen.scrollTop = scrolled;
      await click(button(root, "Approve q1"));
      assert.equal(byClass(root, "ask-confirm").length, 1);
      assert.equal(screen.scrollTop, scrolled);
    });
  }
});

test("a confirmation taller than the screen shows its start, from below the edge and from above it", async () => {
  // In the second one the option's upper part is out of view as it's pressed.
  for (const scrolled of [0, 420]) {
    await onScreen(380, 900, async ({ root, screen }) => {
      screen.scrollTop = scrolled;
      await click(button(root, "Approve q1"));
      assert.equal((byClass(root, "ask-confirm")[0] as unknown as Element).getBoundingClientRect().top, TOP);
      assert.equal(screen.scrollTop, 380 + ROW);
    });
  }
});

test("after that scroll no button takes a press for 700 ms, not the confirmation's nor another question's", async () => {
  for (const [name, then] of [["Send the answer", 1], ["Approve q2", 0]] as const) {
    await onScreen(BOTTOM - TOP - 2 * ROW, 120, async ({ root, screen, sent }) => {
      const from = performance.now();
      await click(button(root, "Approve q1"), from + SETTLE_MS + 1);
      const to = performance.now();
      assert.ok(screen.scrollTop > 0);
      await click(button(root, name), from + SETTLE_MS - 1);
      assert.equal(sent.length, 0, `${name}, just moved`);
      assert.equal(button(root, "Approve q2") !== undefined, true, `${name}, just moved`);
      assert.equal(button(root, "Cancel") !== undefined, true);
      await click(button(root, name), to + SETTLE_MS + 1);
      assert.equal(sent.length, then, `${name}, at rest`);
      assert.equal(button(root, "Approve q2") !== undefined, then === 1, `${name}, at rest`);
    });
  }
});

test("only the opening scrolls: not a later read, nor Cancel", async () => {
  await onScreen(BOTTOM - TOP - 2 * ROW, 120, async ({ root, screen, read }) => {
    await click(button(root, "Approve q1"));
    assert.ok(screen.scrollTop > 0);
    // The person scrolls back up, which leaves the confirmation out of view.
    screen.scrollTop = 0;
    await read();
    await read();
    assert.equal(byClass(root, "ask-confirm").length, 1);
    assert.equal(screen.scrollTop, 0);
    await click(button(root, "Cancel"));
    assert.equal(byClass(root, "ask-confirm").length, 0);
    assert.equal(screen.scrollTop, 0);
  });
});

test("the screen jumps and doesn't glide, whatever the person set about motion", () => {
  assert.doesNotMatch(readFileSync(new URL("../src/styles.css", import.meta.url), "utf8"), /scroll-behavior/);
});
