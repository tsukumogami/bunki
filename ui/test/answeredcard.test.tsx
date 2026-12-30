// A card on the Waiting screen after an answer. Its heading is the session's name alone
// once nothing in the card waits, with the session's state only where the question is still
// open and the card says that it waits on the person. And the second try of an answer that
// bunki-core couldn't check.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { App } from "../src/App";
import { SETTLE_MS } from "../src/cardPlace";
import type { Need, TaskEntry } from "../src/types";
import { WAITING_ON_YOU } from "../src/waits";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const WS = "/work/ws";
const ANSWERED = { schema: "bunki.need-answered/v1", result: "recorded" };

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

// ENDS is every kind of end a press can have, with how the card says it.
const ENDS: { name: string; end: () => Response; says: RegExp }[] = [
  { name: "recorded", end: () => reply(200, ANSWERED), says: /^You answered "Approve"\./ },
  { name: "not recorded", end: () => reply(200, { ...ANSWERED, result: "not_recorded", reason: "unreachable", try_again: true }), says: /^Your answer "Approve" wasn't recorded\./ },
  { name: "can't tell", end: () => reply(500, {}), says: /^bunki can't tell whether your answer "Approve" was recorded/ },
  { name: "not sent", end: () => reply(503, {}), says: /Nothing was sent\./ },
];
const STILL_OPEN = ENDS.filter((e) => e.name !== "recorded");

function need(id: string): Need {
  const identity = `lead/${id}`;
  return {
    identity,
    need_kind: "ask",
    text: `Question ${id}?`,
    shortened: false,
    notify_text: `Question ${id}?`,
    choices: [{ label: "Approve", label_shortened: false, meaning: "confirmed", meaning_shortened: false, key: "approve" }],
    age_seconds: 60,
    raised_by: { name: "lead", task_id: "lead" },
  };
}

// Page is the page against a fake core, with the Waiting screen open.
interface Page {
  root: FakeElement;
  // needs is what koto's list holds, and down says that bunki-core can't be reached.
  core: { needs: Need[]; down: boolean; press: () => Response };
  // click presses a button at a time, now unless it's given, and more than once in a row.
  click: (name: string, at?: number, times?: number) => Promise<void>;
  // read runs the page's next reads, which it otherwise makes some seconds later.
  read: () => Promise<void>;
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 30; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

function byClass(root: FakeElement, name: string): FakeElement[] {
  return elements(root).filter((e) => e.hasClass(name));
}

// onWaiting draws the page for one session, lead, that asks needs. The timers and the
// intervals of more than three seconds, the page's own reads among them, run only in read.
async function onWaiting(lead: Partial<TaskEntry>, needs: Need[], body: (page: Page) => Promise<void>): Promise<void> {
  const session: TaskEntry = { id: "lead", name: "lead", created: "2026-11-30T10:00:00Z", agent: "claude", workspace_root: WS, mark: "working", ...lead };
  const core: Page["core"] = { needs, down: false, press: () => reply(200, ANSWERED) };
  const answers: Fetch = withNeeds(
    async (input, init) => {
      if (input.endsWith("/answer")) {
        return init?.method === "POST" ? core.press() : reply(200, { schema: "bunki.need-answer/v1", buttons: true });
      }
      switch (input.split("?")[0]) {
        case "/api/tasks":
          return reply(200, { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: [session] });
        case "/api/workspaces":
          return reply(200, { schema: "bunki.workspaces/v1", state: "ready", workspaces: [{ name: "tsuku", root: WS, skills: true }] });
        case "/api/run-as":
          return reply(200, { schema: "bunki.run-as/v1", options: [] });
        case "/api/makes":
          return reply(200, { schema: "bunki.makes/v1", current: null, last: null, records: [] });
        case "/api/lineage":
          return reply(200, { schema: "bunki.lineage/v1", workspace_root: WS, status: "ok", links: [] });
      }
      return reply(404, {});
    },
    () => core.needs,
  );
  const fetchFn: Fetch = (input, init) => (core.down ? Promise.reject(new TypeError("no connection")) : answers(input, init));

  const { setTimeout: timeout, setInterval: interval } = globalThis;
  const once: (() => void)[] = [];
  const again: (() => void)[] = [];
  globalThis.setTimeout = ((run: () => void, ms?: number) => (ms === undefined || ms <= 3000 ? timeout(run, ms) : (once.push(run), timeout(() => {}, 0)))) as typeof setTimeout;
  globalThis.setInterval = ((run: () => void, ms?: number) => (ms === undefined || ms <= 3000 ? interval(run, ms) : (again.push(run), interval(() => {}, 1_000_000)))) as typeof setInterval;
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  const send = async (el: FakeElement | undefined, what: string, at?: number, times = 1) => {
    assert.ok(el, `${what} is there`);
    await act(async () => {
      for (let i = 0; i < times; i++) {
        el.dispatchEvent(new FakeEvent("click", at === undefined ? {} : { timeStamp: at }));
      }
    });
    await settle();
  };
  try {
    await act(async () => root.render(<App fetchFn={fetchFn} />));
    await settle();
    await send(byClass(container, "rail-waiting")[0], "the count");
    await body({
      root: container,
      core,
      click: (name, at, times) => send(elements(container).find((e) => e.localName === "button" && (e.getAttribute("aria-label") ?? e.textContent) === name), name, at, times),
      read: async () => {
        // A round starts the list's read, then what follows from it.
        for (let i = 0; i < 3; i++) {
          await act(async () => again.forEach((run) => run()));
          await act(async () => once.splice(0).forEach((run) => run()));
          await settle();
        }
      },
    });
  } finally {
    await act(async () => root.unmount());
    container.remove();
    globalThis.setTimeout = timeout;
    globalThis.setInterval = interval;
  }
}

async function answer(page: Page, end: () => Response): Promise<void> {
  page.core.press = end;
  await page.click("Approve");
  await page.click("Send the answer");
}

// headed is the one card's class, the text of its heading, which a screen reader hears too,
// and how many marks the heading draws.
function headed(root: FakeElement): [string, string, number] {
  const cards = [...byClass(root, "waiting-card"), ...byClass(root, "answered-card")];
  assert.equal(cards.length, 1, "one card");
  const heading = byClass(root, "waiting-card-heading")[0] as FakeElement;
  assert.equal(heading.getAttribute("aria-label"), null, "its text is its name");
  return [cards[0]?.hasClass("answered-card") === true ? "answered" : "waiting", heading.textContent, byClass(heading, "mark").length];
}

const said = (root: FakeElement) => byClass(root, "ask-answer")[0]?.textContent ?? "";
const NAME_ALONE = ["answered", "lead", 0];

test("once a question is answered its card is headed by the session's name alone, before and after the list lets it go", async () => {
  await onWaiting({}, [need("q1")], async (page) => {
    await answer(page, () => reply(200, ANSWERED));
    assert.match(said(page.root), /^You answered "Approve"\./);
    assert.deepEqual(headed(page.root), NAME_ALONE);
    page.core.needs = [];
    await page.read();
    assert.match(said(page.root), /^You answered "Approve"\./);
    assert.deepEqual(headed(page.root), NAME_ALONE);
  });
});

test("a card whose question left the list is headed by the session's name alone, whatever came of the answer and whatever the session's state", async () => {
  for (const { name, end, says } of ENDS) {
    // The states a session can be left in, "Can't tell" among them.
    for (const lead of [{}, { mark: "unknown" }, { mark: "your_turn" }, { mark: "not_running" }] as Partial<TaskEntry>[]) {
      await onWaiting(lead, [need("q1")], async (page) => {
        await answer(page, end);
        page.core.needs = [];
        await page.read();
        assert.match(said(page.root), says);
        assert.deepEqual(headed(page.root), NAME_ALONE, `${name}, ${lead.mark ?? "working"}`);
      });
    }
  }
});

test("a card whose question is still open after an answer keeps the gold mark and the word Waiting on you", async () => {
  for (const { name, end, says } of STILL_OPEN) {
    await onWaiting({}, [need("q1")], async (page) => {
      const before = headed(page.root);
      assert.ok(before[1].includes(WAITING_ON_YOU), before[1]);
      assert.equal(before[2], 1);
      await answer(page, end);
      await page.read();
      assert.match(said(page.root), says);
      const [card, heading, marks] = headed(page.root);
      assert.equal(card, "waiting", name);
      assert.ok(heading.includes(WAITING_ON_YOU), `${name}: ${heading}`);
      assert.equal(marks, 1);
      assert.ok(byClass(page.root, "mark-gold").length > 0, "with the gold mark");
    });
  }
});

test("while the connection is lost a card that says what came of an answer isn't headed Can't tell", async () => {
  for (const { name, end, says } of STILL_OPEN) {
    await onWaiting({}, [need("q1")], async (page) => {
      await answer(page, end);
      page.core.down = true;
      await page.read();
      assert.match(said(page.root), says);
      const [card, heading, marks] = headed(page.root);
      assert.equal(card, "waiting", name);
      assert.match(heading, /^lead/, "the name comes first, and how long it has waited may follow");
      assert.doesNotMatch(heading, /Can't tell/);
      assert.equal(marks, 0);
      page.core.down = false;
      await page.read();
      assert.ok(headed(page.root)[1].includes(WAITING_ON_YOU), "its state is back with the connection");
    });
  }
});

// OPEN_ENDS is every end that leaves the question open, and what it lets the card say of
// the answer: that it wasn't recorded, that it wasn't sent, or that bunki can't tell.
const NOT_RECORDED = /^Your answer "Approve" wasn't recorded\. \S/;
const NOT_SENT = /^(Nothing was sent\. \S|Your answer "Approve" wasn't sent\. \S|Another answer to this question was already being sent, so this one wasn't\.)/;
const NOT_KNOWN = /^bunki can't tell whether your answer "Approve" was recorded\./;
const refusal = (reason: string) => () => reply(200, { ...ANSWERED, result: "not_recorded", reason });
const OPEN_ENDS: [string, () => Response, RegExp][] = [
  ...["elsewhere", "store_mismatch", "upload_owed", "unreachable", "timeout", "throttled", "denied", "unreadable", "copied_home", "not_taken", "refused", "a_made_up_reason"].map((r): [string, () => Response, RegExp] => [r, refusal(r), NOT_RECORDED]),
  ...["not_checked", "update_koto", "passed_on", "settings"].map((r): [string, () => Response, RegExp] => [r, refusal(r), NOT_SENT]),
  ...[404, 409, 503].map((status): [string, () => Response, RegExp] => [`${status}`, () => reply(status, {}), NOT_SENT]),
  ["500", () => reply(500, {}), NOT_KNOWN],
  ["a reply that says nothing", () => reply(200, {}), NOT_KNOWN],
];

test("a card that still waits says in words what became of the answer, whatever the end, and while the connection is lost too", async () => {
  for (const [name, end, says] of OPEN_ENDS) {
    await onWaiting({}, [need("q1")], async (page) => {
      await answer(page, end);
      for (const down of [false, true]) {
        page.core.down = down;
        await page.read();
        const now = `${name}${down ? ", connection lost" : ""}`;
        assert.equal(headed(page.root)[0], "waiting", now);
        assert.match(said(page.root), says, now);
        if (says === NOT_KNOWN) {
          // Nobody knows that it didn't arrive.
          assert.doesNotMatch(said(page.root), /wasn't|not recorded|not sent|Nothing was sent/, now);
        }
      }
    });
  }
});

test("while the connection is lost a card without an answer still says that the session's state can't be told", async () => {
  await onWaiting({}, [need("q1")], async (page) => {
    await page.click("Question q1?");
    page.core.down = true;
    await page.read();
    const [card, heading, marks] = headed(page.root);
    assert.equal(card, "waiting");
    assert.match(heading, /Can't tell/);
    assert.equal(marks, 1);
  });
});

test("a card with two questions keeps its mark and word while one of them waits, and has the name alone once both are answered", async () => {
  await onWaiting({}, [need("q1"), need("q2")], async (page) => {
    await answer(page, () => reply(200, ANSWERED));
    assert.ok(headed(page.root)[1].includes(WAITING_ON_YOU));
    assert.equal(headed(page.root)[2], 1);
    await answer(page, () => reply(200, ANSWERED));
    assert.deepEqual(headed(page.root), NAME_ALONE);
  });
});

test("Try again after a press that bunki-core couldn't check sends the answer once, and so does a double click on it", async () => {
  // Both clicks before the page draws, and a second click that lands on the button that the
  // reply to the first one brings back.
  for (const both of [true, false]) {
    await onWaiting({}, [need("q1")], async (page) => {
      let sent = 0;
      const notChecked = () => (sent++, reply(200, { ...ANSWERED, result: "not_recorded", reason: "not_checked", try_again: true }));
      await answer(page, notChecked);
      const words = 'Your answer "Approve" wasn\'t sent. bunki can\'t send it just now.';
      const shown = () => (byClass(page.root, "ask-answer")[0]?.textContent ?? "").replace(/Open the session$/, "");
      assert.equal(shown(), `${words}Try againChoose another answer`);
      assert.equal(sent, 1, "the page sends nothing again by itself");
      if (both) {
        page.core.press = () => (sent++, reply(200, ANSWERED));
        await page.click("Try again", undefined, 2);
        assert.equal(sent, 2, "a double click sends once");
        assert.match(shown(), /^You answered "Approve"\./);
        return;
      }
      await page.click("Try again");
      assert.equal(sent, 2);
      await page.click("Try again", performance.now() + 10);
      assert.equal(sent, 2, "the second click sends nothing");
      page.core.press = () => (sent++, reply(200, ANSWERED));
      await page.click("Try again", performance.now() + SETTLE_MS + 10);
      assert.equal(sent, 3, "a new press does");
      assert.match(shown(), /^You answered "Approve"\./);
    });
  }
});

test("an answer withdrawn before it was sent counts as one: its card isn't headed Can't tell while the connection is lost", async () => {
  // The question reads otherwise now, or bunki-core offers no key for its answers.
  for (const now of [{ ...need("q1"), text: "Another question?" }, { ...need("q1"), choices: need("q1").choices.map(({ key: _, ...c }) => c) }]) {
    await onWaiting({}, [need("q1")], async (page) => {
      await page.click("Approve");
      page.core.down = true;
      await page.read();
      assert.match(headed(page.root)[1], /Can't tell/, "nothing came of the answer yet");
      page.core.down = false;
      page.core.needs = [now];
      await page.read();
      assert.match(said(page.root), /^Your answer "Approve" wasn't sent\. /);
      const [card, heading, marks] = headed(page.root);
      assert.deepEqual([card, marks], ["waiting", 1]);
      assert.match(heading, /^ Waiting on you lead/);
      page.core.down = true;
      await page.read();
      assert.match(said(page.root), /^Your answer "Approve" wasn't sent\. /);
      const [, lost, none] = headed(page.root);
      assert.equal(none, 0);
      assert.match(lost, /^lead/);
      assert.doesNotMatch(lost, /Can't tell/);
    });
  }
  await onWaiting({ mark: "unknown" }, [need("q1")], async (page) => {
    await page.click("Approve");
    page.core.needs = [];
    await page.read();
    assert.match(said(page.root), /^Your answer "Approve" wasn't sent\. /);
    assert.deepEqual(headed(page.root), NAME_ALONE);
  });
});
