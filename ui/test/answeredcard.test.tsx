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
import { UNCHECKED } from "../src/OpenAsk";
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
  // posts counts the answers the page sent, those that met a lost connection too.
  core: { needs: Need[]; down: boolean; press: () => Response | Promise<Response>; posts: number };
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
// intervals of more than three seconds, the page's own reads among them, run only in read,
// and those of more than a minute, such as the longest a press may take, not at all.
async function onWaiting(lead: Partial<TaskEntry>, needs: Need[], body: (page: Page) => Promise<void>): Promise<void> {
  const session: TaskEntry = { id: "lead", name: "lead", created: "2026-11-30T10:00:00Z", agent: "claude", workspace_root: WS, mark: "working", ...lead };
  const core: Page["core"] = { needs, down: false, press: () => reply(200, ANSWERED), posts: 0 };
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
  const fetchFn: Fetch = (input, init) => {
    if (input.endsWith("/answer") && init?.method === "POST") {
      core.posts++;
    }
    return core.down ? Promise.reject(new TypeError("no connection")) : answers(input, init);
  };

  const { setTimeout: timeout, setInterval: interval } = globalThis;
  const once: (() => void)[] = [];
  const again: (() => void)[] = [];
  globalThis.setTimeout = ((run: () => void, ms?: number) => (ms === undefined || ms <= 3000 ? timeout(run, ms) : (ms <= 60_000 && once.push(run), timeout(() => {}, 0)))) as typeof setTimeout;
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

// sendAgain presses what sends the answer again after the end called name: Try again, or an
// option and then the button that sends it, when picking it brings that one.
async function sendAgain(page: Page, name: string): Promise<void> {
  await page.click(name === "not recorded" ? "Try again" : "Approve");
  if (elements(page.root).some((e) => e.localName === "button" && e.textContent === "Send the answer")) {
    await page.click("Send the answer");
  }
}

async function answer(page: Page, end: Page["core"]["press"]): Promise<void> {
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

// goldMarks is how many marks of the card's heading are the gold one.
const goldMarks = (root: FakeElement) => byClass(byClass(root, "waiting-card-heading")[0] as FakeElement, "mark-gold").length;
// cardButtons is every button of the one card but its heading, and buttonsOf what they say.
const cardButtons = (root: FakeElement) => elements(byClass(root, "waiting-card")[0] as FakeElement).filter((e) => e.localName === "button" && !e.hasClass("waiting-card-heading"));
const buttonsOf = (root: FakeElement) => cardButtons(root).map((e) => e.textContent);
// offButtons is the ones among them that take no press.
const offButtons = (root: FakeElement) => cardButtons(root).filter((e) => e.hasAttribute("disabled")).map((e) => e.textContent);
// BUTTONS is what a card offers after each end that leaves its question open.
const BUTTONS: Record<string, string[]> = {
  "not recorded": ["Question q1?", "Try again", "Choose another answer", "Open the session"],
  "can't tell": ["Question q1?", "Approve", "Dismiss"],
  "not sent": ["Question q1?", "Choose another answer", "Open the session"],
};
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

test("while the connection is lost a question that left the list doesn't say it couldn't be checked, and one still open does", async () => {
  const notChecked = (root: FakeElement) => byClass(root, "ask-unchecked").filter((e) => e.textContent.includes(UNCHECKED)).length;
  for (const gone of [true, false]) {
    for (const { name, end, says } of STILL_OPEN) {
      await onWaiting({}, [need("q1")], async (page) => {
        await answer(page, end);
        // The notice stands among the question's details.
        await page.click("Question q1?");
        if (gone) {
          page.core.needs = [];
        }
        await page.read();
        assert.equal(headed(page.root)[0], gone ? "answered" : "waiting", name);
        assert.equal(byClass(page.root, "ask-details").length, 1, `${name}: its details are open`);
        assert.equal(notChecked(page.root), 0, name);
        page.core.down = true;
        await page.read();
        assert.match(said(page.root), says);
        assert.equal(notChecked(page.root), gone ? 0 : 1, `${name}, ${gone ? "gone" : "still open"}`);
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
      assert.equal(goldMarks(page.root), 1, "with the gold mark");
    });
  }
});

test("while the connection is lost a card that says what came of an answer isn't headed Can't tell", async () => {
  for (const { name, end, says } of STILL_OPEN) {
    await onWaiting({}, [need("q1")], async (page) => {
      await answer(page, end);
      // After "can't tell" the options come back once the question was read again.
      await page.read();
      assert.deepEqual(buttonsOf(page.root), BUTTONS[name], name);
      page.core.down = true;
      await page.read();
      assert.match(said(page.root), says);
      assert.deepEqual(buttonsOf(page.root), BUTTONS[name], `${name}: its buttons stay`);
      if (name !== "not sent") {
        const before = page.core.posts;
        await sendAgain(page, name);
        assert.equal(page.core.posts, before, `${name}: a press sends nothing while the connection is lost`);
      }
      assert.deepEqual(offButtons(page.root), buttonsOf(page.root).filter((b) => b === "Try again" || b === "Approve"), `${name}: none that sends or picks an answer takes a press`);
      const [card, heading, marks] = headed(page.root);
      assert.equal(card, "waiting", name);
      assert.match(heading, /^lead/, "the name comes first, and how long it has waited may follow");
      assert.doesNotMatch(heading, /Can't tell/);
      assert.equal(marks, 0);
      page.core.down = false;
      await page.read();
      const [back, state, mark] = headed(page.root);
      assert.deepEqual([back, mark, goldMarks(page.root)], ["waiting", 1, 1], `${name}: the gold mark is back with the connection`);
      assert.ok(state.includes(WAITING_ON_YOU), `${name}: ${state}`);
      assert.deepEqual(offButtons(page.root), [], `${name}: every button takes a press again`);
      if (name !== "not recorded") {
        await page.click(name === "not sent" ? "Choose another answer" : "Dismiss");
        assert.doesNotMatch(said(page.root), says, `${name}: and a press puts the result away`);
        assert.ok(buttonsOf(page.root).includes("Approve"), `${name}: with the question's answers there again`);
      }
      page.core.press = () => reply(200, ANSWERED);
      const before = page.core.posts;
      await sendAgain(page, name);
      assert.equal(page.core.posts, before + 1, `${name}: and a press sends the answer once`);
      assert.match(said(page.root), /^You answered "Approve"\./, name);
    });
  }
});

test("a session that takes no messages has its name alone over an answer that didn't get through, with what became of it and the buttons", async () => {
  // Before an answer such a card is headed by the session's state, which isn't Waiting on you.
  const leads: [Partial<TaskEntry>, RegExp][] = [
    [{ can_message: false }, /^ Can't tell lead/],
    [{ can_message: false, message_reason: "instance-gone" }, /^ Session gone lead/],
  ];
  for (const [lead, state] of leads) {
    for (const { name, end, says } of STILL_OPEN) {
      await onWaiting(lead, [need("q1")], async (page) => {
        assert.match(headed(page.root)[1], state);
        await answer(page, end);
        await page.read();
        const [card, heading, marks] = headed(page.root);
        assert.deepEqual([card, marks], ["waiting", 0], name);
        assert.match(heading, /^lead/, "the name comes first, and how long it has waited may follow");
        assert.match(said(page.root), says, `${name}: the card says what became of the answer`);
        assert.deepEqual(buttonsOf(page.root), BUTTONS[name], `${name}: and has its buttons`);
        assert.deepEqual(offButtons(page.root), [], `${name}: each takes a press`);
        page.core.press = () => reply(200, ANSWERED);
        const before = page.core.posts;
        if (name === "not sent") {
          await page.click("Choose another answer");
        }
        await sendAgain(page, name);
        assert.equal(page.core.posts, before + 1, `${name}: a press sends the answer once`);
        assert.match(said(page.root), /^You answered "Approve"\./, name);
        assert.deepEqual(headed(page.root), NAME_ALONE, `${name}: and the name still stands alone`);
      });
    }
  }
});

test("an answer that's still being sent as the connection is lost says so under Can't tell, and once the connection is back its result stands there instead", async () => {
  for (const { name, end, says } of ENDS) {
    await onWaiting({}, [need("q1")], async (page) => {
      let arrives = (_: Response): void => assert.fail("nothing was sent");
      await answer(page, () => new Promise<Response>((resolve) => (arrives = resolve)));
      page.core.down = true;
      await page.read();
      assert.match(said(page.root), /^Sending the answer\./);
      const [card, heading, marks] = headed(page.root);
      assert.deepEqual([card, marks, goldMarks(page.root)], ["waiting", 1, 0], name);
      assert.match(heading, /^ Can't tell lead/);

      page.core.down = false;
      if (name === "recorded") {
        page.core.needs = [];
      }
      await act(async () => arrives(end()));
      await page.read();
      assert.match(said(page.root), says);
      assert.doesNotMatch(said(page.root), /Sending the answer/);
      if (name === "recorded") {
        assert.deepEqual(headed(page.root), NAME_ALONE);
        return;
      }
      const [still, state, mark] = headed(page.root);
      assert.deepEqual([still, mark, goldMarks(page.root)], ["waiting", 1, 1], name);
      assert.match(state, /^ Waiting on you lead/, name);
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
    // The other one stays on the card without the connection only while it's open.
    await page.click("Question q2?");
    page.core.down = true;
    await page.read();
    assert.match(said(page.root), /^You answered "Approve"\./);
    assert.ok(buttonsOf(page.root).includes("Question q2?"), "the other question is still there");
    assert.match(headed(page.root)[1], /^lead/, "and Can't tell doesn't stand over the answer");
    assert.equal(headed(page.root)[2], 0);
    page.core.down = false;
    await page.read();
    assert.ok(headed(page.root)[1].includes(WAITING_ON_YOU));
    await page.click("Question q2?");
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
  const words = (root: FakeElement) => byClass(root, "ask-said")[0]?.textContent;
  // The question reads otherwise now, or bunki-core offers no key for its answers.
  const withdrawals: [Need, string][] = [
    [{ ...need("q1"), text: "Another question?" }, "The question changed before you sent it."],
    [{ ...need("q1"), choices: need("q1").choices.map(({ key: _, ...c }) => c) }, "bunki can't send it just now."],
  ];
  for (const [now, why] of withdrawals) {
    await onWaiting({}, [need("q1")], async (page) => {
      await page.click("Approve");
      page.core.down = true;
      await page.read();
      assert.match(headed(page.root)[1], /Can't tell/, "nothing came of the answer yet");
      page.core.down = false;
      page.core.needs = [now];
      await page.read();
      assert.equal(words(page.root), `Your answer "Approve" wasn't sent. ${why}`);
      const [card, heading, marks] = headed(page.root);
      assert.deepEqual([card, marks], ["waiting", 1]);
      assert.match(heading, /^ Waiting on you lead/);
      page.core.down = true;
      await page.read();
      assert.equal(words(page.root), `Your answer "Approve" wasn't sent. ${why}`);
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
    assert.equal(words(page.root), 'Your answer "Approve" wasn\'t sent. The question is no longer in the list.');
    assert.deepEqual(headed(page.root), NAME_ALONE);
  });
});
