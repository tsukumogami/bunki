// The sentence under a recorded answer that says what to do when the session that asked
// has stopped. koto has the answer then, but a session that ended its turn may not hear of
// it. Every test but the first is of a place where the sentence would be wrong or of no use.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { App } from "../src/App";
import type { LineageLink, ModeStatus, Need, TaskEntry, WaitDoc } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const WS = "/work/ws";
const SENTENCE = "If the session that asked has stopped, write to it to get it going.";
// STUCK is a session that stopped with nothing set to wake it.
const STUCK: Pick<Core, "wait" | "mode"> = { wait: { status: "ok", armed: false, wait: null }, mode: "not_interactive" };
// OLD_WAIT is the wait for q1 that koto may still have in the first moments after its answer.
const OLD_WAIT: WaitDoc = {
  status: "ok",
  armed: true,
  wait: { recorded_at: "2026-11-30T10:00:00Z", activity_hook: "seen", items: [{ kind: "need", met: false, needs: ["lead/q1"] }], ended_at: null },
  needs: [{ identity: "lead/q1", need_kind: "ask", blocking: true }],
};
const RECORDED = { schema: "bunki.need-answered/v1", result: "recorded" };

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

function session(id: string, more: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: "2026-11-30T10:00:00Z", agent: "claude", workspace_root: WS, mark: "your_turn", ...more };
}

// need is a question of by's, or of someone who isn't a listed session.
function need(id: string, by = "lead", listed = true): Need {
  return {
    identity: `${by}/${id}`,
    need_kind: "ask",
    text: `Question ${id}?`,
    shortened: false,
    notify_text: `Question ${id}?`,
    choices: [{ label: `Approve ${id}`, label_shortened: false, meaning: "confirmed", meaning_shortened: false, key: "approve" }],
    age_seconds: 60,
    raised_by: { name: by, ...(listed ? { task_id: by } : {}) },
  };
}

// Core is what the fake bunki-core says. needs are the open questions of lead's tree, and
// down says that it can't be reached. wait and mode are its answers of what a session stopped
// on and whether somebody sits at it, by default those of a session that's Stuck.
interface Core {
  wait: WaitDoc | undefined;
  mode: ModeStatus | undefined;
  tasks: TaskEntry[];
  needs: Need[];
  links: LineageLink[];
  answered: () => Response;
  down: boolean;
}

interface Page {
  root: FakeElement;
  core: Core;
  // answer picks a question's one option and sends it.
  answer: (id?: string) => Promise<void>;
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

const byClass = (root: FakeElement, name: string) => elements(root).filter((e) => e.hasClass(name));

// onWaiting draws the page with the Waiting screen open. The timers and the intervals of
// more than three seconds, the page's own reads among them, run only in read, and those of
// more than a minute not at all.
async function onWaiting(start: Partial<Core>, body: (page: Page) => Promise<void>): Promise<void> {
  const core: Core = { ...STUCK, tasks: [session("lead")], needs: [need("q1")], links: [], answered: () => reply(200, RECORDED), down: false, ...start };
  const answers: Fetch = withNeeds(
    async (input, init) => {
      if (input.endsWith("/answer")) {
        return init?.method === "POST" ? core.answered() : reply(200, { schema: "bunki.need-answer/v1", buttons: true });
      }
      if (input.endsWith("/wait") && core.wait !== undefined) {
        return reply(200, { schema: "bunki.wait/v1", ...core.wait });
      }
      if (input.endsWith("/mode") && core.mode !== undefined) {
        return reply(200, { schema: "bunki.mode/v1", status: core.mode });
      }
      switch (input.split("?")[0]) {
        case "/api/tasks":
          return reply(200, { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: core.tasks });
        case "/api/workspaces":
          return reply(200, { schema: "bunki.workspaces/v1", state: "ready", workspaces: [{ name: "tsuku", root: WS, skills: true }] });
        case "/api/run-as":
          return reply(200, { schema: "bunki.run-as/v1", options: [] });
        case "/api/makes":
          return reply(200, { schema: "bunki.makes/v1", current: null, last: null, records: [] });
        case "/api/lineage":
          return reply(200, { schema: "bunki.lineage/v1", workspace_root: WS, status: "ok", links: core.links });
      }
      return reply(404, {});
    },
    (id) => (id === "lead" ? core.needs : []),
  );
  const fetchFn: Fetch = (input, init) => (core.down ? Promise.reject(new TypeError("no connection")) : answers(input, init));

  const { setTimeout: timeout, setInterval: interval } = globalThis;
  const once: (() => void)[] = [];
  const again: (() => void)[] = [];
  globalThis.setTimeout = ((run: () => void, ms?: number) => (ms === undefined || ms <= 3000 ? timeout(run, ms) : (ms <= 60_000 && once.push(run), timeout(() => {}, 0)))) as typeof setTimeout;
  globalThis.setInterval = ((run: () => void, ms?: number) => (ms === undefined || ms <= 3000 ? interval(run, ms) : (again.push(run), interval(() => {}, 1_000_000)))) as typeof setInterval;
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  const press = async (el: FakeElement | undefined, what: string) => {
    assert.ok(el, `${what} is there`);
    await act(async () => {
      el.dispatchEvent(new FakeEvent("click", {}));
    });
    await settle();
  };
  const button = (name: string) => elements(container).find((e) => e.localName === "button" && e.textContent === name);
  try {
    await act(async () => root.render(<App fetchFn={fetchFn} />));
    await settle();
    await press(byClass(container, "rail-waiting")[0], "the count");
    await body({
      root: container,
      core,
      answer: async (id = "q1") => {
        await press(button(`Approve ${id}`), `the option of ${id}`);
        await press(button("Send the answer"), "Send the answer");
      },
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

// said is every line under the answers of all cards, and times how often the sentence is there.
const said = (root: FakeElement) => byClass(root, "ask-said").flatMap((box) => elements(box).filter((e) => e.localName === "p").map((p) => p.textContent));
const times = (root: FakeElement) => root.textContent.split(SENTENCE).length - 1;
// gone takes the answered question off koto's list.
async function gone(page: Page): Promise<void> {
  page.core.needs = [];
  await page.read();
}

test("a recorded answer is followed by what to do if the session that asked has stopped, uploaded or not, before and after the list lets the question go", async () => {
  const change = "If you change your mind, say so in the session that asked.";
  const ends: [object, string[]][] = [
    [{}, []],
    [{ not_uploaded: true }, ["It's recorded on this computer, but not uploaded."]],
    [{ upload_unknown: true }, ["bunki can't tell whether the answer was uploaded."]],
  ];
  for (const [more, after] of ends) {
    // Stuck, its old wait for this very answer, stopped on what can't be told, and in no
    // state that can be told.
    for (const [state, mark, core] of [["Stuck", "your_turn", STUCK], ["the old wait", "your_turn", { wait: OLD_WAIT }], ["no wait", "your_turn", { wait: undefined }], ["no mode", "your_turn", { mode: undefined }], ["no mode yet", "your_turn", { mode: "not_asked" }], ["unknown", "unknown", {}]] as const) {
      await onWaiting({ ...core, tasks: [session("lead", { mark })], answered: () => reply(200, { ...RECORDED, ...more }) }, async (page) => {
        await page.answer();
        const lines = ['You answered "Approve q1".', SENTENCE, change, ...after];
        assert.deepEqual(said(page.root), lines, state);
        await gone(page);
        assert.deepEqual(said(page.root), lines, `${state}, off the list`);
        assert.ok(byClass(page.root, "waiting-open").length === 1, "and the button that opens the session is there");
      });
    }
  }
});

test("the sentence about a stopped session isn't under an answer that wasn't recorded, or of which bunki can't tell", async () => {
  const ends: [string, () => Response][] = [
    // Every reply that has words of its own (saidOf in ui/src/answerWords.ts).
    ...["not_checked", "update_koto", "passed_on", "settings", "elsewhere", "store_mismatch", "upload_owed", "unreachable", "timeout", "throttled", "denied", "unreadable", "copied_home", "closed", "not_taken", "a reason the page doesn't know"].map(
      (reason): [string, () => Response] => [`not recorded: ${reason}`, () => reply(200, { ...RECORDED, result: "not_recorded", reason })],
    ),
    ["not recorded, with a second try", () => reply(200, { ...RECORDED, result: "not_recorded", reason: "unreachable", try_again: true })],
    ["another answer stands", () => reply(200, { ...RECORDED, result: "not_recorded", reason: "other_answer", answer: "Send back" })],
    ["already answered", () => reply(200, { ...RECORDED, result: "answered", answer: "Send back" })],
    ["can't tell", () => reply(500, {})],
    ["already answered, with no word how", () => reply(200, { ...RECORDED, result: "answered" })],
    ["closed before", () => reply(200, { ...RECORDED, result: "answered", reason: "closed" })],
    ["another answer stands, with no word which", () => reply(200, { ...RECORDED, result: "not_recorded", reason: "other_answer" })],
    ["not sent: turned down", () => reply(503, {})],
    ["not sent: it isn't there any more", () => reply(404, {})],
    ["not sent: another press is on its way", () => reply(409, {})],
  ];
  for (const [name, answered] of ends) {
    await onWaiting({ answered }, async (page) => {
      await page.answer();
      assert.ok(said(page.root).length > 0, name);
      assert.equal(times(page.root), 0, name);
      await gone(page);
      assert.ok(said(page.root).length > 0, `${name}, off the list`);
      assert.equal(times(page.root), 0, `${name}, off the list`);
    });
  }
});

test("the sentence about a stopped session goes once the list shows the session working, and comes back when it stops again", async () => {
  // The card of a question that left the list keeps the session as it was then, so from
  // "unknown" it would still say so.
  for (const mark of ["your_turn", "unknown"] as const) {
    await onWaiting({ tasks: [session("lead", { mark })] }, async (page) => {
      await page.answer();
      await gone(page);
      assert.equal(times(page.root), 1);
      page.core.tasks = [session("lead", { mark: "working" })];
      await page.read();
      assert.match(said(page.root)[0] ?? "", /^You answered/);
      assert.equal(times(page.root), 0, "it works");
      page.core.tasks = [session("lead")];
      await page.read();
      assert.equal(times(page.root), 1, "it stopped");
    });
  }
});

test("the sentence about a stopped session isn't there once the session says that it's done for now, will resume by itself, isn't running or hasn't stopped", async () => {
  const armed = (kind: string): WaitDoc => ({ status: "ok", armed: true, wait: { recorded_at: "2026-11-30T10:00:00Z", activity_hook: "seen", items: [{ kind, met: false }], ended_at: null } });
  const states: [string, Partial<Core>][] = [
    ["its turn ended, and somebody sits at it", { mode: "interactive" }],
    ["it waits for its next instruction", { wait: armed("next-instruction") }],
    ["it will resume", { wait: armed("checks") }],
    ["its wait says it hasn't stopped, before the list shows it working", { wait: { status: "not_stopped" } }],
    ["not running", { tasks: [session("lead", { mark: "not_running" })] }],
  ];
  for (const [name, state] of states) {
    await onWaiting({}, async (page) => {
      await page.answer();
      await gone(page);
      assert.equal(times(page.root), 1);
      Object.assign(page.core, state);
      await page.read();
      assert.match(said(page.root)[0] ?? "", /^You answered/, name);
      assert.equal(times(page.root), 0, name);
    });
  }
});

test("the sentence about a stopped session isn't there while the session can't be written to: it's gone, off the list, or takes no message", async () => {
  const left: [string, TaskEntry[]][] = [
    ["gone", [session("lead", { mark: "gone" }), session("other")]],
    ["off the list", [session("other")]],
    ["takes no message", [session("lead", { can_message: false }), session("other")]],
    ["takes no message, in a state nobody can tell", [session("lead", { can_message: false, mark: "unknown" }), session("other")]],
  ];
  // The card keeps the session as it was, so from "unknown" that copy would still say so.
  for (const mark of ["your_turn", "unknown"] as const) {
    for (const [name, tasks] of left) {
      await onWaiting({ tasks: [session("lead", { mark }), session("other")] }, async (page) => {
        await page.answer();
        await gone(page);
        assert.equal(times(page.root), 1);
        page.core.tasks = tasks;
        await page.read();
        assert.match(said(page.root)[0] ?? "", /^You answered/, `${mark}, then ${name}`);
        assert.equal(times(page.root), 0, `${mark}, then ${name}`);
      });
    }
  }
});

test("the sentence about a stopped session isn't there while the session is stopped on something in its conversation", async () => {
  const stops: [string, Partial<TaskEntry>][] = [
    ["a permission", { wait: { kind: "permission", card: false } }],
    ["a question", { wait: { kind: "question", card: false } }],
    ["a question that koto has too", { wait: { kind: "question", card: false }, dialog_needs: ["lead/q9"] }],
    ["another dialog", { wait: { kind: "dialog", card: false } }],
    ["something with no kind", {}],
  ];
  for (const [name, stop] of stops) {
    await onWaiting({}, async (page) => {
      await page.answer();
      await gone(page);
      assert.equal(times(page.root), 1);
      page.core.tasks = [session("lead", { mark: "waiting", ...stop })];
      await page.read();
      assert.match(said(page.root)[0] ?? "", /^You answered/, name);
      assert.equal(times(page.root), 0, name);
    });
  }
});

test("the sentence about a stopped session waits until nothing else is open on the card, and is there once for two answers", async () => {
  for (const mark of ["your_turn", "unknown"] as const) {
    await onWaiting({ tasks: [session("lead", { mark })], needs: [need("q1"), need("q2")] }, async (page) => {
      await page.answer("q1");
      assert.equal(said(page.root)[0], 'You answered "Approve q1".');
      assert.equal(times(page.root), 0, `${mark}: the second question is open`);
      await page.answer("q2");
      assert.equal(said(page.root).filter((line) => line.startsWith("You answered")).length, 2);
      assert.equal(times(page.root), 1, `${mark}: both are answered`);
    });
  }
  // It's under the recorded one when the last wasn't.
  const replies = [RECORDED, { ...RECORDED, result: "answered", answer: "Send back" }];
  await onWaiting({ needs: [need("q1"), need("q2")], answered: () => reply(200, replies.shift()) }, async (page) => {
    await page.answer("q1");
    await page.answer("q2");
    assert.deepEqual(said(page.root).slice(0, 2), ['You answered "Approve q1".', SENTENCE]);
    assert.equal(times(page.root), 1);
  });
});

test("the sentence about a stopped session is on a child session's own card, and not under its parent's", async () => {
  const links = [{ id: "worker", parent: "lead" }];
  await onWaiting({ tasks: [session("lead"), session("worker")], links, needs: [need("q1", "worker")] }, async (page) => {
    await page.answer();
    assert.equal(byClass(page.root, "home-name")[0]?.textContent, "worker");
    assert.equal(times(page.root), 1);
  });
  const under: [string, TaskEntry[], Need][] = [
    ["a child that's gone", [session("lead"), session("worker", { mark: "gone" })], need("q1", "worker")],
    ["a child that takes no message", [session("lead"), session("worker", { can_message: false })], need("q1", "worker")],
    ["one who isn't a listed session", [session("lead"), session("worker")], need("q1", "someone", false)],
  ];
  for (const [name, tasks, asked] of under) {
    await onWaiting({ tasks, links, needs: [asked] }, async (page) => {
      await page.answer();
      assert.equal(byClass(page.root, "home-name")[0]?.textContent, "lead", name);
      assert.match(said(page.root)[0] ?? "", /^You answered/, name);
      assert.equal(times(page.root), 0, name);
    });
  }
});

test("the sentence about a stopped session goes while the connection is lost, when no message gets through, and is back after that", async () => {
  for (const mark of ["your_turn", "unknown"] as const) {
    await onWaiting({ tasks: [session("lead", { mark })] }, async (page) => {
      await page.answer();
      await gone(page);
      assert.equal(times(page.root), 1);
      page.core.down = true;
      await page.read();
      assert.match(said(page.root)[0] ?? "", /^You answered/);
      assert.equal(times(page.root), 0);
      page.core.down = false;
      await page.read();
      assert.equal(times(page.root), 1);
    });
  }
});
