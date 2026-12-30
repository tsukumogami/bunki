// Answering a question from the window: the look and the press as requests, the
// sentence for everything a press can come to, and on the Waiting screen, against
// a fake core, the whole way from the options to what came of the answer.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act, useEffect, useState, type ReactElement } from "react";
import { LOOK_AGAIN_MS, useAnswering } from "../src/answering";
import { answerPath, getLook, LOOKS_AT_ONCE, PRESS_TIMEOUT_MS, pressAnswer, type Pressed } from "../src/answerPress";
import { noMore, saidOf, SENDING, settledBy, USUAL } from "../src/answerWords";
import type { Fetch } from "../src/api";
import { App, POLL_MS } from "../src/App";
import { SETTLE_MS } from "../src/cardPlace";
import { useAskStates, type AskState } from "../src/askStates";
import { arrange, offList, type BandTree, type TreeRead } from "../src/lineage";
import { askedOf, COPY_COMMAND, COPY_PENDING, OpenAsk } from "../src/OpenAsk";
import type { Need, Needs, TaskEntry } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// The fake DOM ignores focus(); these tests follow it. As in a browser, an element that's
// taken out of the page leaves the focus on the body.
let focusAt: FakeElement = dom.document.body;
Object.defineProperty(dom.document, "activeElement", { get: () => (dom.document.contains(focusAt) ? focusAt : dom.document.body), set: (el: FakeElement) => (focusAt = el) });
FakeElement.prototype.focus = function (this: FakeElement) {
  focusAt = this;
};
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const WS = "/work/ws";
const OTHER_WS = "/work/other";
const LOOKED = { schema: "bunki.need-answer/v1", buttons: true };
const RECORDED = { schema: "bunki.need-answered/v1", result: "recorded" };
const YES = { text: "Approve", shortened: false };
// AGAIN is what stands under an answer that may be recorded, once the question was read again.
const AGAIN = "The question still shows as open, so you can answer it again. Your first answer may still count.ApproveSend backDismiss";

// What the card says before an answer is sent, written out here and not taken from the page.
const PENDING_LEAD = "To answer in the session that asked, type this there:";
const NOT_HERE_LEAD = "You can't answer this in bunki. To answer, type this in the session that asked:";
const NO_UNDO = "The first answer closes the question, and it can't be taken back here.";

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

function task(id: string, over: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: "2026-11-30T10:00:00Z", agent: "claude", workspace_root: WS, mark: "working", ...over };
}

function need(identity: string, over: Partial<Need> = {}): Need {
  return {
    identity,
    need_kind: "ask",
    text: `Question ${identity}?`,
    shortened: false,
    notify_text: `Question ${identity}?`,
    choices: [
      { label: "Approve", label_shortened: false, meaning: "confirmed", meaning_shortened: false, key: "approve" },
      { label: "Send back", label_shortened: false, meaning: "declined", meaning_shortened: false, key: "send_back" },
    ],
    age_seconds: 60,
    raised_by: { name: "anchor-lead", task_id: "lead" },
    ...over,
  };
}

// FakeCore answers the page's reads, and the looks and presses as a test says.
class FakeCore {
  tasks: TaskEntry[] = [task("lead")];
  needs: Need[] = [need("lead/q1")];
  // second is what the session "second" asks, where a test has one.
  second: Need[] = [];
  // links says which session runs under which.
  links: { id: string; parent: string }[] = [];
  // beside is what else the needs document says.
  beside: Partial<Needs> = {};
  calls: string[] = [];
  bodies: string[] = [];
  // lists counts the reads of the session list, which fail while lost is set.
  lists = 0;
  lost = false;
  look: () => Promise<Response> | Response = () => reply(200, LOOKED);
  press: () => Promise<Response> | Response = () => reply(200, RECORDED);

  readonly fetch: Fetch = withNeeds(
    async (input, init) => {
      const method = init?.method ?? "GET";
      if (input.endsWith("/answer")) {
        this.calls.push(`${method} ${input}`);
        if (method === "GET") {
          return this.look();
        }
        this.bodies.push(String(init?.body));
        return this.press();
      }
      switch (input.split("?")[0]) {
        case "/api/tasks":
          this.lists++;
          if (this.lost) {
            throw new TypeError("down");
          }
          return reply(200, { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: this.tasks });
        case "/api/workspaces":
          return reply(200, { schema: "bunki.workspaces/v1", state: "ready", workspaces: [{ name: "tsuku", root: WS, skills: true }, { name: "other", root: OTHER_WS, skills: true }] });
        case "/api/run-as":
          return reply(200, { schema: "bunki.run-as/v1", options: [] });
        case "/api/makes":
          return reply(200, { schema: "bunki.makes/v1", current: null, last: null, records: [] });
        case "/api/lineage":
          return reply(200, { schema: "bunki.lineage/v1", workspace_root: WS, status: "ok", links: this.links });
      }
      return reply(404, {});
    },
    (id) => (id === "lead" ? { ...this.beside, needs: this.needs } : id === "second" ? this.second : []),
  );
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

function button(root: FakeElement, name: string): FakeElement | undefined {
  return elements(root).find((e) => e.localName === "button" && (e.getAttribute("aria-label") ?? e.textContent) === name);
}

// click presses el; at is long after anything moved unless a test gives it.
async function click(el: FakeElement | undefined, what: string, at?: number): Promise<void> {
  assert.ok(el, `${what} is there`);
  await act(async () => {
    el.dispatchEvent(new FakeEvent("click", at === undefined ? {} : { timeStamp: at }));
  });
  await settle();
}

const press = (root: FakeElement, name: string, at?: number) => click(button(root, name), `the button ${name}`, at);
const openWaiting = (root: FakeElement) => click(byClass(root, "rail-waiting")[0], "the count");

// place is what the ask's answer place says and offers. The card's "Open the session", which
// may stand last in it, has a test of its own.
function place(root: FakeElement): string {
  return byClass(root, "ask-answer")
    .map((e) => e.textContent.replace(/Open the session$/, ""))
    .join("|");
}

// holdingTimers keeps every timer of more than three seconds that starts during body
// from running by itself, so a test runs the next round of reads when it wants to.
async function holdingTimers(body: (held: (() => void)[]) => Promise<void>): Promise<void> {
  const { setTimeout: real, clearTimeout: clear } = globalThis;
  const held: (() => void)[] = [];
  const runs = new Map<unknown, () => void>();
  globalThis.setTimeout = ((run: () => void, ms?: number) => {
    if (ms === undefined || ms <= 3000) {
      return real(run, ms);
    }
    const timer = real(() => {}, 0);
    held.push(run);
    runs.set(timer, run);
    pauses.set(run, ms);
    return timer;
  }) as typeof setTimeout;
  // One that the page calls off while it's held doesn't run. round takes all of them out at once, so
  // one called off by another of the same round still runs.
  globalThis.clearTimeout = ((timer: ReturnType<typeof setTimeout> | undefined) => {
    const at = held.indexOf(runs.get(timer) as () => void);
    if (at >= 0) {
      held.splice(at, 1);
    }
    clear(timer);
  }) as typeof clearTimeout;
  try {
    await body(held);
  } finally {
    Object.assign(globalThis, { setTimeout: real, clearTimeout: clear });
  }
}

// pauses has how long each timer that holdingTimers held was to wait.
const pauses = new WeakMap<() => void, number>();

// round runs what holdingTimers held so far.
async function round(held: (() => void)[]): Promise<void> {
  await act(async () => held.splice(0).forEach((run) => run()));
  await settle();
}

// drawn draws ui, and onWaiting the page against core, with the Waiting screen open.
async function drawn(ui: ReactElement, body: (root: FakeElement) => Promise<void>): Promise<void> {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(ui);
  });
  await settle();
  try {
    await body(container);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
}

function onWaiting(core: FakeCore, body: (root: FakeElement) => Promise<void>): Promise<void> {
  return drawn(<App fetchFn={core.fetch} />, async (root) => {
    await openWaiting(root);
    await body(root);
  });
}

// inWorkspace draws the page in a window that shows WS, and change takes the window to another workspace.
function inWorkspace(core: FakeCore, body: (root: FakeElement) => Promise<void>): Promise<void> {
  return drawn(<App fetchFn={core.fetch} workspace={{ root: WS, choose: () => {}, open: () => {} }} />, body);
}

async function change(root: FakeElement, to: string): Promise<void> {
  await click(byClass(root, "topbar-workspace")[0], "the workspace in the title bar");
  await click(elements(byClass(root, "workspace-menu")[0] as FakeElement).find((e) => e.getAttribute("title") === to), to);
}

test("a look and a press go to the question's own path, and the press carries the option's key alone", async () => {
  const seen: [string, string, string][] = [];
  const fetchFn: Fetch = async (input, init) => {
    seen.push([init?.method ?? "GET", input, String(init?.body ?? "")]);
    return reply(200, init?.method === "POST" ? RECORDED : LOOKED);
  };
  assert.equal(answerPath("a b", "s one/q/2"), "/api/tasks/a%20b/needs/s%20one/q%2F2/answer");
  assert.equal(await getLook(fetchFn, "lead", "lead/q1"), "yes");
  assert.deepEqual(await pressAnswer(fetchFn, "lead", "lead/q1", "approve"), { result: "recorded" });
  assert.deepEqual(seen, [
    ["GET", "/api/tasks/lead/needs/lead/q1/answer", ""],
    ["POST", "/api/tasks/lead/needs/lead/q1/answer", '{"choice":"approve"}'],
  ]);
});

test("a look is a yes only when bunki-core says so, and none when it says nothing", async () => {
  const look = (r: () => Promise<Response>) => getLook(r, "lead", "lead/q1", 20);
  assert.equal(await look(async () => reply(200, { ...LOOKED, buttons: false })), "no");
  assert.equal(await look(async () => reply(200, { ...LOOKED, buttons: "true" })), "no");
  assert.equal(await look(async () => reply(200, { schema: "other", buttons: true })), "none");
  assert.equal(await look(async () => reply(404, {})), "none");
  assert.equal(await look(async () => reply(403, { reason: "credential-refused" })), "credential");
  assert.equal(await look(() => Promise.reject(new TypeError("down"))), "none");
  assert.equal(await look(() => new Promise(() => {})), "none", "it stops waiting");
});

test("only bunki-core's own word says that nothing was sent: every other end of a press is not known", async () => {
  const pressed = (r: () => Promise<Response>) => pressAnswer(r, "lead", "lead/q1", "approve", 20);
  assert.deepEqual(await pressed(async () => reply(404, {})), { result: "not_sent", why: "gone" });
  assert.deepEqual(await pressed(async () => reply(409, {})), { result: "not_sent", why: "pressing" });
  for (const status of [400, 503]) {
    assert.deepEqual(await pressed(async () => reply(status, {})), { result: "not_sent", why: "turned_down" });
  }
  assert.deepEqual(await pressed(async () => reply(403, { reason: "credential-refused" })), { result: "credential" });
  assert.deepEqual(await pressed(async () => reply(403, { reason: "other" })), { result: "not_sent", why: "turned_down" });
  const unknown: (() => Promise<Response>)[] = [
    async () => reply(500, {}),
    async () => reply(502, {}),
    async () => reply(200, {}),
    async () => reply(200, { ...RECORDED, result: "a_new_word" }),
    async () => reply(200, { ...RECORDED, schema: "other" }),
    async () => new Response("{", { status: 200 }),
    () => Promise.reject(new TypeError("down")),
    () => new Promise(() => {}),
  ];
  for (const r of unknown) {
    assert.deepEqual(await pressed(r), { result: "not_known" });
  }
  assert.deepEqual(
    await pressed(async () => reply(200, { ...RECORDED, result: "not_recorded", reason: "upload_owed", command: "koto x", machine: "", try_again: false, answer: 3 })),
    { result: "not_recorded", reason: "upload_owed", command: "koto x" },
    "only what's there, in the shape it should have",
  );
});

test("a recorded answer is read with all that bunki-core says of it", async () => {
  const all = { ...RECORDED, not_uploaded: true, upload_unknown: true, try_again: true, answer: YES, machine: "studio" };
  assert.deepEqual(await pressAnswer(async () => reply(200, all), "lead", "lead/q1", "approve", 20), {
    result: "recorded",
    notUploaded: true,
    uploadUnknown: true,
    tryAgain: true,
    answer: YES,
    machine: "studio",
  });
});

test("every end of a press has its own sentence, true with a machine or a command and without one", () => {
  const not = (reason: string, over: object = {}): Pressed => ({ result: "not_recorded", reason, ...over });
  const text = (p: Pressed, open = true) => {
    const { lines, lead, command } = saidOf(p, YES, { identity: "anchor-lead/000000000007", open, offered: open });
    return [...lines, ...(lead === undefined ? [] : [lead]), ...(command === undefined ? [] : [command])].join(" ");
  };
  const back = { text: "Send back", shortened: false };
  // Each is all that the card says, written out: a changed word of it fails here.
  const wasnt = `Your answer "Approve" wasn't recorded.`;
  const usual = "bunki has no command from koto that it can show. This is the usual one. If it doesn't work, what it prints says what to do:";
  const changeMind = `You answered "Approve". If you change your mind, say so in the session that asked.`;
  const onlyHere = "It's recorded on this computer, but not uploaded.";
  const owed = `${wasnt} koto has something from earlier to upload first. Once that's done, answer again.`;
  const copied = `${wasnt} This machine's koto folder is a copy of another machine's. Answer where the session that asked runs.`;
  const thatMachine = "Answer it on that machine: type /shirabe:pending in the session that asked.";
  const notTaken = `${wasnt} koto didn't take it. The question stays open. You can choose an answer again, or answer in the session that asked if it's still running.`;
  const rows: [Pressed, string][] = [
    [{ result: "recorded" }, changeMind],
    [{ result: "recorded", notUploaded: true, command: "koto up" }, `${changeMind} ${onlyHere} To upload it, run this: koto up`],
    [{ result: "recorded", notUploaded: true }, `${changeMind} ${onlyHere} ${usual} koto session flush anchor-lead`],
    [{ result: "recorded", uploadUnknown: true }, `${changeMind} bunki can't tell whether the answer was uploaded.`],
    [{ result: "answered", answer: back }, `This question was already answered: "Send back". Nothing was sent.`],
    [{ result: "answered" }, "This question was already answered. Nothing was sent."],
    [{ result: "answered", reason: "closed" }, "This question was closed without an answer. Nothing was sent."],
    [{ result: "not_known" }, `bunki can't tell whether your answer "Approve" was recorded. bunki is reading the question again.`],
    [{ result: "not_sent", why: "gone" }, "Nothing was sent. This question, or this answer to it, isn't there any more."],
    [{ result: "not_sent", why: "turned_down" }, "Nothing was sent. bunki couldn't take the answer just then."],
    [{ result: "not_sent", why: "pressing" }, "Another answer to this question was already being sent, so this one wasn't."],
    [not("not_checked", { tryAgain: true }), `Your answer "Approve" wasn't sent. bunki couldn't check that the question is still open.`],
    [not("update_koto"), "Nothing was sent. Answering here needs a newer koto. Answer in the session that asked."],
    [not("passed_on"), "Nothing was sent. The question waits on someone else now."],
    [not("settings"), "Nothing was sent. bunki can't use the settings of the session that asked. Answer in the session that asked."],
    [not("elsewhere", { machine: "studio" }), `${wasnt} The session that asked runs on studio. ${thatMachine}`],
    [not("elsewhere"), `${wasnt} The session that asked runs on another machine. ${thatMachine}`],
    [not("store_mismatch"), `${wasnt} The session that asked is kept in a different store from the one its settings name. Answer in the session that asked.`],
    [not("upload_owed", { command: "koto up" }), `${owed} Run this first: koto up`],
    [not("upload_owed"), `${owed} ${usual} koto session flush anchor-lead`],
    [not("unreachable", { tryAgain: true }), `${wasnt} koto couldn't reach the store that keeps the session.`],
    [not("timeout", { tryAgain: true }), `${wasnt} The store that keeps the session didn't answer in time.`],
    [not("throttled", { tryAgain: true }), `${wasnt} The store that keeps the session is taking too many requests.`],
    [not("denied"), `${wasnt} The store that keeps the session refused this machine. Check this machine's access to the store. The question stays open.`],
    [not("unreadable"), `${wasnt} koto couldn't tell where the session that asked is kept. The question stays open. Answer in the session that asked if it's still running.`],
    [not("copied_home", { command: "koto mend" }), `${copied} To mend this machine, run this: koto mend`],
    [not("copied_home"), `${copied} ${usual} koto session new-home-id`],
    [not("other_answer", { answer: back }), `${wasnt} Another answer stands: "Send back".`],
    [not("other_answer"), `${wasnt} Another answer stands.`],
    [not("closed"), `${wasnt} The question was closed without an answer.`],
    [not("not_taken"), `${wasnt} koto takes no answer to this question any more, and doesn't say why.`],
    [not("refused"), notTaken],
    [not("a_new_word"), notTaken],
  ];
  for (const [p, said] of rows) {
    assert.equal(text(p), said, JSON.stringify(p));
    assert.doesNotMatch(text(p, false), /stays open|choose an answer again|still running/, `${JSON.stringify(p)}: once the question is gone`);
    if (p.result !== "recorded") {
      assert.doesNotMatch(text(p), /^You answered/, "only a recorded answer reads as one");
    }
    if (p.result === "not_recorded" && p.tryAgain === true) {
      assert.match(text(p), /"Approve"/, "the card with Try again names the answer it sends");
    }
  }
  const cut = saidOf({ result: "recorded" }, { text: "Approve the dar", shortened: true }, { identity: "lead/1", open: true });
  assert.equal(cut.lines.join(" "), `You answered "Approve the dar" (shortened). If you change your mind, say so in the session that asked.`);
  // Without its options under it, a card doesn't say to choose one.
  assert.match(saidOf(not("refused"), YES, { identity: "lead/1", open: true }).lines.join(" "), /The question stays open\. Answer in the session that asked if it's still running\.$/);
  assert.equal(saidOf({ result: "recorded", notUploaded: true }, YES, { identity: "a.b~c/1", open: true }).command, "koto session flush a.b~c");
  assert.doesNotMatch(text({ result: "not_known" }), /wasn't|Nothing/, "what isn't known isn't a no");
  // Only a plain name goes into a line that's there to be pasted into a terminal.
  for (const identity of ["a b/1", "$(x)/1", "-x/1", "~x/1", "none"]) {
    const { lead, command } = saidOf({ result: "recorded", notUploaded: true }, YES, { identity, open: true });
    assert.deepEqual([lead, command], [undefined, undefined], identity);
  }
  const settled = rows.filter(([p]) => settledBy(p));
  assert.equal(settled.length, 10, "recorded, answered, another answer and closed settle it, and nothing else does");
  assert.equal(settled.some(([p]) => noMore(p)), false);
});

test("the options stand under the closed question; one press picks, a second sends it once, and the card says it's answered", async () => {
  const core = new FakeCore();
  let answer: (r: Response) => void = () => {};
  core.press = () => new Promise((resolve) => (answer = resolve));
  await onWaiting(core, async (root) => {
    assert.equal(place(root), "ApproveSend back");
    assert.equal(button(root, "Open the session lead"), undefined, "the card answers it all");
    await press(root, "Approve");
    assert.equal(core.bodies.length, 0, "nothing is sent by the first press");
    assert.equal(place(root), `Answer with "Approve"? ${NO_UNDO}Send the answerCancel`);
    await press(root, "Cancel");
    assert.equal(place(root), "ApproveSend back");
    await press(root, "Send back");
    await press(root, "Send the answer");
    assert.equal(place(root), "Sending the answer. This can take a minute and a half.", "no button while it's being sent");
    assert.deepEqual(core.bodies, ['{"choice":"send_back"}']);
    assert.equal(byClass(root, "rail-count")[0]?.textContent, "1", "it waits until it's known to be answered");

    await act(async () => answer(reply(200, RECORDED)));
    await settle();
    assert.equal(place(root), 'You answered "Send back".If you change your mind, say so in the session that asked.Dismiss');
    // koto's list still holds the question, and it waits no more.
    assert.equal(byClass(root, "rail-count")[0]?.textContent === "1", false);
    assert.equal(byClass(root, "waiting-card").length, 0);
    assert.equal(byClass(root, "answered-card").length, 1);
    await press(root, "Dismiss");
    assert.equal(byClass(root, "answered-card").length, 0);
    assert.equal(core.bodies.length, 1);
  });
});

test("the question of a session that runs under another is looked at and answered through the one whose list has it", async () => {
  const core = new FakeCore();
  core.tasks = [task("lead"), task("second")];
  core.links = [{ id: "second", parent: "lead" }];
  core.needs = [need("second/q1", { raised_by: { name: "anchor-second", task_id: "second" } })];
  await onWaiting(core, async (root) => {
    // No other card has its name, so its card doesn't say what it runs under.
    assert.deepEqual([byClass(root, "home-name")[0]?.textContent, byClass(root, "waiting-under").length], ["second", 0]);
    await press(root, "Approve");
    await press(root, "Send the answer");
    assert.deepEqual(core.calls, ["GET /api/tasks/lead/needs/second/q1/answer", "POST /api/tasks/lead/needs/second/q1/answer"]);
  });
});

test("the second click of a double-click sends nothing", async () => {
  const core = new FakeCore();
  await onWaiting(core, async (root) => {
    await press(root, "Approve");
    await press(root, "Send the answer", performance.now() + 10);
    assert.equal(core.bodies.length, 0);
    await press(root, "Send the answer", performance.now() + SETTLE_MS + 10);
    assert.equal(core.bodies.length, 1);
  });
});

test("an answer that couldn't be recorded can be tried again, by a new press", async () => {
  const core = new FakeCore();
  core.press = () => reply(200, { ...RECORDED, result: "not_recorded", reason: "unreachable", try_again: true });
  await onWaiting(core, async (root) => {
    await press(root, "Approve");
    await press(root, "Send the answer");
    assert.match(place(root), /^Your answer "Approve" wasn't recorded\..*Try againChoose another answer$/);
    assert.equal(core.bodies.length, 1, "the page sends nothing again by itself");
    assert.equal(byClass(root, "waiting-card").length, 1, "it still waits");
    await press(root, "Try again");
    assert.deepEqual(core.bodies, ['{"choice":"approve"}', '{"choice":"approve"}']);
    await press(root, "Choose another answer");
    assert.equal(place(root), "ApproveSend back");
  });
});

test("a session on another machine gets the machine's name, no second try, and nothing that looks answered", async () => {
  const core = new FakeCore();
  core.press = () => reply(200, { ...RECORDED, result: "not_recorded", reason: "elsewhere", machine: "studio" });
  await onWaiting(core, async (root) => {
    await press(root, "Approve");
    await press(root, "Send the answer");
    assert.match(place(root), /runs on studio\.Answer it on that machine: type .* in the session that asked\.Dismiss$/);
    assert.equal(byClass(root, "waiting-card").length, 1);
    assert.equal(byClass(root, "answered-card").length, 0);
    assert.equal(byClass(root, "rail-count")[0]?.textContent, "1");
    await press(root, "Dismiss");
    assert.equal(place(root), "", "the options don't come back");
    assert.ok(button(root, "Open the session lead"));
  });
});

test("a command to run is shown whole with a Copy button, and stays while the person is elsewhere", async () => {
  const core = new FakeCore();
  core.press = () => reply(200, { ...RECORDED, not_uploaded: true, command: "koto session upload lead" });
  await onWaiting(core, async (root) => {
    await press(root, "Approve");
    await press(root, "Send the answer");
    const run = byClass(root, "ask-run")[0];
    assert.ok(run);
    assert.equal(elements(run).find((e) => e.localName === "code")?.textContent, "koto session upload lead");
    assert.ok(button(run, "Copy the command"));
    await press(root, "Overview");
    assert.equal(byClass(root, "ask-run").length, 0);
    await openWaiting(root);
    assert.equal(byClass(root, "ask-run").length, 1);
  });
});

test("no buttons without a yes from the look, or without a key; the open question says where to answer", async () => {
  const no = new FakeCore();
  no.look = () => reply(200, { ...LOOKED, buttons: false });
  const keyless = new FakeCore();
  keyless.needs = [need("lead/q1", { choices: [{ label: "Yes", label_shortened: false, meaning: "confirmed", meaning_shortened: false }] })];
  for (const core of [no, keyless]) {
    await onWaiting(core, async (root) => {
      assert.equal(byClass(root, "ask-answer").length, 0);
      assert.ok(button(root, "Open the session lead"));
      await press(root, "Question lead/q1?");
      assert.equal(byClass(root, "ask-where")[0]?.textContent, NOT_HERE_LEAD);
    });
  }
  assert.equal(keyless.calls.length, 0, "a question with nothing to send isn't looked at");
});

test("an option that needs the person's own words says where to give it, beside the ones with a button", async () => {
  const core = new FakeCore();
  const q = need("lead/q1");
  const more = { label_shortened: false, meaning: "done", meaning_shortened: false };
  core.needs = [{ ...q, choices: [...q.choices, { ...more, label: "Do it another way", own_words: true }, { ...more, label: "Wait" }] }];
  await onWaiting(core, async (root) => {
    assert.equal(place(root), 'ApproveSend back"Do it another way" needs your own words. Give that answer in the session that asked."Wait" can\'t be sent from here. Give that answer in the session that asked.');
    assert.ok(button(root, "Open the session lead"));
    await press(root, "Question lead/q1?");
    assert.equal(byClass(root, "ask-where")[0]?.textContent, PENDING_LEAD);
  });
});

test("a rule that goes with an option is said before it's sent", async () => {
  const core = new FakeCore();
  const option = { label: YES, rule: { text: "Always approve these.", shortened: false }, standing: true, key: "approve" };
  core.needs = [need("lead/q1", { content: { status: "read", options: [option] } })];
  await onWaiting(core, async (root) => {
    await press(root, "Approve");
    assert.match(place(root), /Always approve these\./);
  });
});

test("each question is looked at once, no more than two at a time", async () => {
  const core = new FakeCore();
  core.needs = ["q1", "q2", "q3", "q4", "q5"].map((q) => need(`lead/${q}`));
  let running = 0;
  let most = 0;
  core.look = async () => {
    most = Math.max(most, ++running);
    await new Promise<void>((resolve) => setImmediate(resolve));
    running--;
    return reply(200, LOOKED);
  };
  await onWaiting(core, async (root) => {
    await settle();
    assert.equal(byClass(root, "ask-answer").length, 5);
    assert.equal(most, LOOKS_AT_ONCE);
    await press(root, "Overview");
    await openWaiting(root);
    assert.equal(byClass(root, "ask-answer").length, 5);
    assert.equal(core.calls.length, 5);
  });
});

test("once the question is no longer in the list, its card offers no answer: not the options, not Send, not Try again", async () => {
  const unreachable: Pressed = { result: "not_recorded", reason: "unreachable", tryAgain: true };
  const picked = { key: "approve", label: YES };
  const couldnt = 'Your answer "Approve" wasn\'t recorded. koto couldn\'t reach the store that keeps the session.';
  const cant = 'bunki can\'t tell whether your answer "Approve" was recorded.';
  const left = `${cant}The question is no longer in the list. The session that asked can say what stands.Dismiss`;
  const states: [AskState["answer"], string, string][] = [
    [undefined, "ApproveSend back", ""],
    [{ ...picked, step: "confirm" }, `Answer with "Approve"? ${NO_UNDO}Send the answerCancel`, `Your answer "Approve" wasn't sent. The question is no longer in the list.Dismiss`],
    [{ ...picked, step: "done", pressed: unreachable }, `${couldnt}Try againChoose another answer`, `${couldnt}Dismiss`],
    [{ ...picked, step: "done", pressed: { result: "not_known" } }, `${cant}bunki is reading the question again.`, left],
    [{ ...picked, step: "done", pressed: { result: "not_known" }, reread: true }, `${cant}${AGAIN}`, left],
  ];
  for (const [answer, listed, whenGone] of states) {
    for (const gone of [false, true]) {
      const ask = <OpenAsk identity="lead/q1" need={need("lead/q1")} unchecked={false} state={{ open: true, all: false, look: "yes", answer }} onState={() => {}} onAnswer={() => assert.fail("nothing is pressed")} gone={gone} />;
      await drawn(ask, async (root) => {
        assert.equal(place(root), gone ? whenGone : listed);
        assert.equal(byClass(root, "ask-where").length, gone ? 0 : 1, "nor does it say where to answer");
      });
    }
  }
});

test("the confirmation has the option's own reason, whole, between the question and the buttons, and nothing for an option without one", async () => {
  const core = new FakeCore();
  const reason = { text: "It reads well", shortened: true, full_text: "It reads well\nin the dark too." };
  core.needs = [need("lead/q1", { content: { status: "read", options: [{ label: YES, reason, key: "approve" }] } })];
  await onWaiting(core, async (root) => {
    await press(root, "Approve");
    assert.equal(place(root), `Answer with "Approve"? ${NO_UNDO}It reads well\nin the dark too.Send the answerCancel`);
    await press(root, "Cancel");
    await press(root, "Send back");
    assert.equal(place(root), `Answer with "Send back"? ${NO_UNDO}Send the answerCancel`);
  });
});

test("Escape takes the confirmation back and sends nothing, and the Waiting screen stays", async () => {
  const core = new FakeCore();
  await onWaiting(core, async (root) => {
    await press(root, "Approve");
    await act(async () => {
      dom.document.dispatchEvent(new FakeEvent("keydown", { key: "Escape" }));
      dom.document.dispatchEvent(new FakeEvent("keyup", { key: "Escape" }));
    });
    await settle();
    assert.equal(place(root), "ApproveSend back");
    assert.equal(core.bodies.length, 0);
  });
});

// escape presses Escape once, held long enough to repeat, and lets it go.
async function escape(): Promise<void> {
  for (const event of [{ key: "Escape" }, { key: "Escape", repeat: true }]) {
    await act(async () => {
      dom.document.dispatchEvent(new FakeEvent("keydown", event));
    });
    await settle();
  }
  await act(async () => {
    dom.document.dispatchEvent(new FakeEvent("keyup", { key: "Escape" }));
  });
}

// timersDone waits for the timers without a pause that are set by now, so that a focus moved by
// one, after the press itself, is noticed too. Node gives those a pause
// of 1 ms, and timers of one length run in the order they were set.
async function timersDone(): Promise<void> {
  await act(async () => new Promise<void>((resolve) => setTimeout(resolve, 1)));
  await settle();
}

test("with the workspace's menu open over a confirmation, one Escape closes the menu and the next takes the answer back", async () => {
  const core = new FakeCore();
  await inWorkspace(core, async (root) => {
    await openWaiting(root);
    await press(root, "Approve");
    const asking = place(root);
    const opener = byClass(root, "topbar-workspace")[0] as FakeElement;
    opener.focus();
    await click(opener, "the workspace in the title bar");
    assert.equal(byClass(root, "workspace-menu").length, 1);
    await escape();
    assert.equal(byClass(root, "workspace-menu").length, 0);
    assert.equal(place(root), asking, "the confirmation stays");
    await timersDone();
    assert.ok(dom.document.activeElement === opener, "the focus is back on the menu's button");
    await escape();
    assert.equal(place(root), "ApproveSend back");
    assert.equal(core.bodies.length, 0);
  });
});

test("with the list laid over a confirmation, one Escape puts the list away and the next takes the answer back", async () => {
  const core = new FakeCore();
  Reflect.set(window, "innerWidth", 600);
  try {
    await drawn(<App fetchFn={core.fetch} />, async (root) => {
      await click(byClass(root, "icon-item").find((e) => byClass(e, "icon-word")[0]?.textContent === "Waiting"), "the icon bar's Waiting");
      await press(root, "Approve");
      const asking = place(root);
      const fold = byClass(root, "rail-fold")[0] as FakeElement;
      fold.focus();
      await click(fold, "the fold button");
      assert.ok(byClass(root, "tasks")[0]?.hasClass("over"));
      await escape();
      assert.ok(!byClass(root, "tasks")[0]?.hasClass("over"));
      assert.equal(place(root), asking, "the confirmation stays");
      await timersDone();
      assert.ok(dom.document.activeElement === byClass(root, "rail-fold")[0], "the focus is on the fold button");
      await escape();
      assert.equal(place(root), "ApproveSend back");
      assert.equal(core.bodies.length, 0);
    });
  } finally {
    Reflect.deleteProperty(window, "innerWidth");
  }
});

test("one confirmation is open at a time: choosing on another question closes the first and sends nothing", async () => {
  const core = new FakeCore();
  core.needs = [need("lead/q1"), need("lead/q2")];
  await onWaiting(core, async (root) => {
    await click(elements(byClass(root, "ask-answer")[0] as FakeElement).find((e) => e.textContent === "Approve" && e.localName === "button"), "the first");
    assert.equal(byClass(root, "ask-confirm").length, 1);
    await click(elements(byClass(root, "ask-answer")[1] as FakeElement).find((e) => e.textContent === "Approve" && e.localName === "button"), "the second");
    assert.equal(place(root), `ApproveSend back|Answer with "Approve"? ${NO_UNDO}Send the answerCancel`);
    assert.equal(core.bodies.length, 0);
  });
});

test("a question that changed while its answer waited to be confirmed takes none, and the card says why", async () => {
  const asked = { question: askedOf(need("lead/q1", { text: "Another question?" })).question };
  const state: AskState = { open: false, all: false, look: "yes", answer: { step: "confirm", key: "approve", label: YES, asked } };
  let change: Partial<AskState> | undefined;
  const ask = <OpenAsk identity="lead/q1" need={need("lead/q1")} unchecked={false} state={state} onState={(_, c) => (change = c)} onAnswer={() => assert.fail("nothing is sent")} />;
  await drawn(ask, async (root) => {
    assert.equal(place(root), 'Your answer "Approve" wasn\'t sent. The question changed before you sent it.Choose an answer');
    await press(root, "Choose an answer");
    assert.deepEqual(change, { answer: undefined });
  });
  // The same question, whose details arrive meanwhile, is no other one.
  const same = askedOf(need("lead/q1"));
  const read = need("lead/q1", { content: { status: "read", context: { text: "Some background", shortened: false } } });
  await drawn(<OpenAsk identity="lead/q1" need={read} unchecked={false} state={{ ...state, answer: { step: "confirm", key: "approve", label: YES, asked: same } }} onState={() => {}} onAnswer={() => {}} />, async (root) => {
    assert.match(place(root), /Send the answerCancel$/);
  });
  // Nor is one that bunki-core offers no keys for just now.
  const keyless = need("lead/q1", { choices: need("lead/q1").choices.map(({ key: _, ...c }) => c) });
  await drawn(<OpenAsk identity="lead/q1" need={keyless} unchecked={false} state={{ ...state, answer: { step: "confirm", key: "approve", label: YES, asked: same } }} onState={() => {}} onAnswer={() => {}} />, async (root) => {
    assert.equal(place(root), 'Your answer "Approve" wasn\'t sent. bunki can\'t send it just now.Dismiss');
  });
});

test("after an answer of which nothing is known the options come back only once the question was read again and is still open", async () => {
  const core = new FakeCore();
  core.press = () => reply(500, {});
  const reads: ((r: Response) => void)[] = [];
  const real = core.fetch;
  let holding = false;
  const fetchFn: Fetch = (input, init) => (holding && input.endsWith("/needs") ? new Promise((resolve) => reads.push(resolve)) : real(input, init));
  await drawn(<App fetchFn={fetchFn} />, async (root) => {
    await openWaiting(root);
    await press(root, "Approve");
    holding = true;
    await press(root, "Send the answer");
    await act(async () => new Promise<void>((resolve) => setTimeout(resolve, 20)));
    await settle();
    assert.equal(place(root), 'bunki can\'t tell whether your answer "Approve" was recorded.bunki is reading the question again.');
    assert.ok(reads.length > 0, "it's read again at once");
    holding = false;
    const answer = await real("/api/tasks/lead/needs");
    const body = await answer.text();
    await act(async () => reads.forEach((r) => r(new Response(body, { status: 200, headers: { "Content-Type": "application/json" } }))));
    await settle();
    assert.match(place(root), /still shows as open, so you can answer it again\. Your first answer may still count\.ApproveSend backDismiss$/);
    assert.equal(core.bodies.length, 1, "the page sends nothing again by itself");
    core.press = () => reply(200, RECORDED);
    await press(root, "Send back");
    await press(root, "Send the answer");
    assert.match(place(root), /^You answered "Send back"\./);
  });
});

test("only a question that waits on the person takes an answer: one the list names as settled or for another session has no buttons, nor keeps those it had", async () => {
  const other = { identity: "lead/q1", waiting_on: { kind: "session" as const, name: "anchor-other" } };
  for (const named of [{ settled: ["lead/q1"] }, { elsewhere: [other] }]) {
    const core = new FakeCore();
    core.beside = { settled: ["lead/q3"], elsewhere: [{ ...other, identity: "lead/q4" }] };
    await holdingTimers((held) =>
      onWaiting(core, async (root) => {
        assert.equal(byClass(root, "ask-answer").length, 1);
        assert.equal(core.calls.length, 1, "nor is another one looked at");
        await press(root, "Approve");
        assert.match(place(root), /Send the answerCancel$/);
        // The rest of the tree can't be read this time, so only the list's own word takes it out.
        core.needs = [];
        core.beside = { ...named, unread: true };
        await act(async () => held.splice(0).forEach((run) => run()));
        await settle();
        assert.equal(place(root), `Your answer "Approve" wasn't sent. The question is no longer in the list.Dismiss`);
        assert.equal(core.bodies.length, 0);
        await press(root, "Dismiss");
        assert.equal(byClass(root, "ask").length, 0);
      }),
    );
  }
});

test("after an answer of which nothing is known a list that names the question as settled, or for another session, ends the reading, and the card doesn't say it's answered", async () => {
  const other = { identity: "lead/q1", waiting_on: { kind: "session" as const, name: "anchor-other" } };
  const lists: [Partial<Needs>, number][] = [
    [{}, 1],
    [{ settled: ["lead/q1"] }, 0],
    [{ elsewhere: [other] }, 0],
  ];
  const said = 'bunki can\'t tell whether your answer "Approve" was recorded.';
  for (const [named, again] of lists) {
    const core = new FakeCore();
    core.press = () => {
      core.needs = [];
      core.beside = { ...named, unread: true };
      return reply(500, {});
    };
    await holdingTimers((held) =>
      onWaiting(core, async (root) => {
        await press(root, "Approve");
        await press(root, "Send the answer");
        // A first read quicker than the draw is made once more, whatever it said, and
        // one quicker than the list too.
        await round(held);
        await round(held);
        assert.equal(held.filter((run) => String(run).includes("reread(")).length, again, JSON.stringify(named));
        assert.equal(place(root), again === 1 ? `${said}bunki is reading the question again.` : `${said}The question is no longer in the list. The session that asked can say what stands.Dismiss`);
      }),
    );
  }
});

test("no button under a question takes a press within 700 ms of appearing or moving, and each takes one after that", async () => {
  const picked = { key: "approve", label: YES };
  const steps: [AskState["answer"], string[], open?: boolean][] = [
    [undefined, ["Approve", "Send back"]],
    [{ ...picked, step: "confirm" }, ["Send the answer", "Cancel"]],
    [{ ...picked, step: "done", pressed: { result: "not_recorded", reason: "unreachable", tryAgain: true } }, ["Try again", "Choose another answer"]],
    [{ ...picked, step: "done", pressed: { result: "recorded", notUploaded: true, command: "koto session upload lead" } }, ["Copy the command", "Dismiss"]],
    [undefined, [COPY_PENDING, COPY_COMMAND], true],
  ];
  const asks = need("lead/q1", { content: { status: "read", command: "make check" } });
  let top = 0;
  const proto = FakeElement.prototype as unknown as { getBoundingClientRect?: () => unknown };
  proto.getBoundingClientRect = () => ({ top, bottom: top + 20, left: 0, right: 100 });
  try {
    for (const [answer, names, open = false] of steps) {
      for (const name of names) {
        const done: string[] = [];
        let arrive = () => {};
        const Ask = () => {
          const [above, setAbove] = useState(false);
          arrive = () => setAbove(true);
          const clipboard = { writeText: async () => void done.push("copied") };
          return (
            <ul>
              {above && <li>Another question</li>}
              <li key="ask">
                <OpenAsk identity="lead/q1" need={asks} unchecked={false} state={{ open, all: false, look: "yes", answer }} onState={() => done.push("state")} onAnswer={() => done.push("sent")} clipboard={clipboard} />
              </li>
            </ul>
          );
        };
        const appeared = performance.now();
        await drawn(<Ask />, async (root) => {
          await press(root, name, appeared + SETTLE_MS - 1);
          assert.deepEqual(done, [], `${name}, just there`);
          await new Promise<void>((resolve) => setTimeout(resolve, 5));
          const from = performance.now();
          top += 100;
          await act(async () => arrive());
          const to = performance.now();
          await press(root, name, from + SETTLE_MS - 1);
          assert.deepEqual(done, [], `${name}, just moved`);
          await press(root, name, to + SETTLE_MS + 1);
          assert.ok(done.length > 0, `${name}, at rest`);
        });
      }
    }
  } finally {
    delete proto.getBoundingClientRect;
  }
});

test("after an upload that's owed the person chooses an answer afresh, with the usual command there when koto's isn't", async () => {
  const core = new FakeCore();
  core.press = () => reply(200, { ...RECORDED, result: "not_recorded", reason: "upload_owed" });
  await onWaiting(core, async (root) => {
    await press(root, "Approve");
    await press(root, "Send the answer");
    const run = byClass(root, "ask-run")[0] as FakeElement;
    assert.ok(run.textContent.startsWith(USUAL));
    assert.equal(elements(run).find((e) => e.localName === "code")?.textContent, "koto session flush lead");
    await press(root, "Choose an answer");
    assert.equal(place(root), "ApproveSend back");
  });
});

test("while bunki-core can't be reached nothing can be sent, and what came of an answer can still be put away", async () => {
  const picked = { key: "approve", label: YES };
  const unreachable: Pressed = { result: "not_recorded", reason: "unreachable", tryAgain: true };
  const states: [AskState["answer"], string[], string[]][] = [
    [undefined, ["Approve", "Send back"], []],
    [{ ...picked, step: "confirm" }, ["Send the answer"], ["Cancel"]],
    [{ ...picked, step: "done", pressed: unreachable }, ["Try again"], ["Choose another answer"]],
  ];
  for (const [answer, off, on] of states) {
    const ask = <OpenAsk identity="lead/q1" need={need("lead/q1")} unchecked={false} state={{ open: false, all: false, look: "yes", answer }} onState={() => {}} onAnswer={() => {}} off />;
    await drawn(ask, async (root) => {
      const buttons = elements(byClass(root, "ask-answer")[0] as FakeElement).filter((e) => e.localName === "button");
      assert.deepEqual(buttons.filter((b) => b.hasAttribute("disabled")).map((b) => b.textContent), off);
      assert.deepEqual(buttons.filter((b) => !b.hasAttribute("disabled")).map((b) => b.textContent), on);
    });
  }
});

test("picking an answer puts the focus on Cancel, and Cancel or Escape puts it back on that answer; sending keeps it in the place", async () => {
  const core = new FakeCore();
  const at = () => dom.document.activeElement;
  await onWaiting(core, async (root) => {
    await press(root, "Send back");
    assert.ok(at() === button(root, "Cancel"), "on Cancel, so an Enter that's still down sends nothing");
    await press(root, "Cancel");
    assert.ok(at() === button(root, "Send back"), "back on the option, by Cancel");
    await press(root, "Send back");
    await act(async () => {
      dom.document.dispatchEvent(new FakeEvent("keydown", { key: "Escape" }));
      dom.document.dispatchEvent(new FakeEvent("keyup", { key: "Escape" }));
    });
    await settle();
    assert.ok(at() === button(root, "Send back"), "back on the option, by Escape");
    await press(root, "Send back");
    await press(root, "Send the answer");
    assert.ok(at() === byClass(root, "ask-answer")[0], "on the place itself, where Enter presses nothing");
    await press(root, "Dismiss");
    assert.ok(at() === byClass(root, "main")[0], "the card has gone, so on the main area");
  });
});

test("leaving the Waiting screen drops an answer that wasn't sent and the plain word that one was recorded, and keeps everything else", async () => {
  const answered = 'You answered "Approve".';
  const ends: [Record<string, unknown> | undefined, RegExp, string | undefined][] = [
    [undefined, /Send the answerCancel$/, "ApproveSend back"],
    [{}, new RegExp(`^${answered}`), undefined],
    [{ not_uploaded: true }, /not uploaded/, "kept"],
    [{ upload_unknown: true }, /can't tell whether the answer was uploaded/, "kept"],
    [{ result: "not_recorded", reason: "unreachable", try_again: true }, /wasn't recorded/, "kept"],
    [{ result: "not_known" }, /still shows as open/, "kept"],
  ];
  for (const [end, there, back] of ends) {
    const core = new FakeCore();
    core.needs = [need("lead/q1")];
    core.press = () => reply(200, { ...RECORDED, ...end });
    core.tasks = [task("lead"), task("second")];
    core.second = [need("second/q2", { choices: [] })];
    const body = (held: (() => void)[]) => onWaiting(core, async (root) => {
      await press(root, "Approve");
      if (end !== undefined) {
        await press(root, "Send the answer");
        // The question is read again, where nothing is known of the answer.
        await round(held);
      }
      const said = place(root);
      assert.match(said, there);
      await press(root, "Overview");
      assert.equal(byClass(root, "ask-answer").length, 0);
      await openWaiting(root);
      assert.equal(place(root), back === "kept" ? said : (back ?? ""), JSON.stringify(end));
      assert.equal(byClass(root, "ask").length, back === undefined ? 1 : 2);
      if (back === "kept") {
        const last = elements(byClass(root, "ask-answer")[0] as FakeElement).filter((e) => e.localName === "button").at(-1);
        await click(last, "Dismiss or Choose another answer");
        assert.notEqual(place(root), said, "it's put away");
      }
    });
    await holdingTimers(body);
  }
});

test("a second answer that isn't sent after all leaves what was said of the first", async () => {
  const cant = 'bunki can\'t tell whether your answer "Approve" was recorded.';
  const core = new FakeCore();
  core.needs = [need("lead/q1"), need("lead/q2")];
  core.press = () => reply(500, {});
  const body = (held: (() => void)[]) => onWaiting(core, async (root) => {
    const inFirst = (name: string) => click(button(byClass(root, "ask-answer")[0] as FakeElement, name), name);
    await inFirst("Approve");
    await inFirst("Send the answer");
    await round(held);
    const said = `${cant}${AGAIN}|ApproveSend back`;
    assert.equal(place(root), said);
    await inFirst("Send back");
    assert.match(place(root), /^Answer with "Send back"\?/);
    await inFirst("Cancel");
    assert.equal(place(root), said, "after Cancel");
    await inFirst("Send back");
    await click(button(byClass(root, "ask-answer")[1] as FakeElement, "Approve"), "the other question's answer");
    assert.ok(place(root).startsWith(`${cant}${AGAIN}|Answer with`), "after choosing on another question");
    await inFirst("Send back");
    await press(root, "Overview");
    await openWaiting(root);
    assert.equal(place(root), said, "after leaving the screen");
    await inFirst("Dismiss");
    assert.equal(place(root), "ApproveSend back|ApproveSend back");
    assert.equal(core.bodies.length, 1);
  });
  await holdingTimers(body);
});

test("a question that left the list after an answer of which nothing is known is read again when it comes back", async () => {
  const core = new FakeCore();
  const q = core.needs;
  core.press = () => {
    core.needs = [];
    return reply(500, {});
  };
  await holdingTimers((held) =>
    onWaiting(core, async (root) => {
      await press(root, "Approve");
      await press(root, "Send the answer");
      await round(held);
      assert.match(place(root), /no longer in the list/);
      core.beside = { unread: true };
      await round(held);
      await round(held);
      assert.match(place(root), /no longer in the list/, "a partial read later doesn't take that back");
      core.beside = {};
      core.needs = q;
      await round(held);
      await round(held);
      assert.ok(place(root).endsWith(AGAIN), place(root));
    }),
  );
});

test("a look that got no word isn't a no: nothing says the question can't be answered here, and it's looked at again when the person comes back", async () => {
  const core = new FakeCore();
  core.look = () => reply(500, {});
  await onWaiting(core, async (root) => {
    assert.equal(byClass(root, "ask-answer").length, 0);
    await press(root, "Question lead/q1?");
    assert.equal(byClass(root, "ask-where")[0]?.textContent, PENDING_LEAD);
    assert.equal(core.calls.length, 1, "it isn't asked over and over");
    core.look = () => reply(200, LOOKED);
    await press(root, "Overview");
    await openWaiting(root);
    assert.equal(core.calls.length, 2);
    assert.equal(place(root), "ApproveSend back");
  });
});

test("a look that got no word is made again once the connection is back, and one that got its word isn't", async () => {
  const seen: string[] = [];
  let down = true;
  const fetchFn: Fetch = async (input) => {
    seen.push(input);
    return down && input.includes("/q1/") ? reply(500, {}) : reply(200, LOOKED);
  };
  const trees = [{ top: { task: task("lead") }, items: ["q1", "q2"].map((q) => ({ kind: "need", need: need(`lead/${q}`) })) }] as unknown as BandTree[];
  let lose: (lost: boolean) => void = () => {};
  function Probe() {
    const [lost, setLost] = useState(false);
    lose = setLost;
    const states = useAskStates(WS);
    const { see } = useAnswering(states, { fetchFn, lost, root: WS });
    useEffect(() => see(trees), [see, lost]);
    return <p>{["q1", "q2"].map((q) => states.of(`lead/${q}`).look ?? "none").join(" ")}</p>;
  }
  await drawn(<Probe />, async (root) => {
    assert.equal(root.textContent, "none yes");
    assert.equal(seen.length, 2);
    await act(async () => lose(true));
    await settle();
    assert.equal(seen.length, 2, "nothing is asked while it's lost");
    down = false;
    await act(async () => lose(false));
    await settle();
    assert.equal(root.textContent, "yes yes");
    assert.equal(seen.length, 3);
  });
});

test("a look that ends once the person has left the screen isn't the question's last", async () => {
  const core = new FakeCore();
  let end: (r: Response) => void = () => {};
  core.look = () => new Promise((resolve) => (end = resolve));
  await onWaiting(core, async (root) => {
    await press(root, "Overview");
    await act(async () => end(reply(500, {})));
    await settle();
    core.look = () => reply(200, LOOKED);
    await openWaiting(root);
    assert.equal(place(root), "ApproveSend back");
    assert.equal(core.calls.length, 2);
  });
});

test("a look to come is called off as the person leaves the screen, so back there the question is looked at once", async () => {
  const core = new FakeCore();
  core.look = () => reply(500, {});
  await holdingTimers((held) =>
    onWaiting(core, async (root) => {
      await press(root, "Overview");
      await openWaiting(root);
      assert.equal(core.calls.length, 2);
      await round(held);
      assert.equal(core.calls.length, 3);
    }),
  );
});

test("a look to come is called off with the workspace, and the pauses start over", async () => {
  let looks = 0;
  const { at, ui } = probing(async () => {
    looks++;
    return reply(500, {});
  });
  await holdingTimers((held) =>
    drawn(ui, async () => {
      await round(held);
      const pause = () => pauses.get(held.at(-1) as () => void);
      assert.deepEqual([looks, pause()], [2, 2 * LOOK_AGAIN_MS]);
      await act(async () => at.move(OTHER_WS));
      await settle();
      assert.deepEqual([looks, pause()], [3, LOOK_AGAIN_MS]);
      await round(held);
      assert.equal(looks, 4, "one look, and none from the workspace before");
    }),
  );
});

// holdingPolls runs body with the regular read of the list held back: next lets it come once,
// as an interval does, and moves the page's clock on by its pause, since the page puts the read
// off while that clock says a slow one was too short ago. One that the page has called off
// doesn't come.
async function holdingPolls(body: (next: () => Promise<void>) => Promise<void>): Promise<void> {
  let on = 0;
  const { now } = performance;
  const { setInterval: every, clearInterval: clear } = globalThis;
  const polls = new Map<unknown, () => void>();
  performance.now = () => now.call(performance) + on;
  globalThis.setInterval = ((run: () => void, ms?: number) => {
    if (ms !== POLL_MS) {
      return every(run, ms);
    }
    const timer = every(() => {}, ms);
    polls.set(timer, run);
    return timer;
  }) as typeof setInterval;
  globalThis.clearInterval = ((timer: ReturnType<typeof setInterval> | undefined) => {
    polls.delete(timer);
    clear(timer);
  }) as typeof clearInterval;
  try {
    await body(async () => {
      on += POLL_MS;
      await act(async () => [...polls.values()].forEach((run) => run()));
      await settle();
    });
  } finally {
    performance.now = now;
    Object.assign(globalThis, { setInterval: every, clearInterval: clear });
  }
}

for (const over of [false, true]) {
  test(`once a lost connection is back, a question whose look got no word is looked at at once, ${over ? "and not while it was lost, though its pause ran out" : "before its pause is over"}`, async () => {
    const core = new FakeCore();
    core.look = () => reply(500, {});
    await holdingPolls((next) => holdingTimers((held) =>
      onWaiting(core, async (root) => {
        const poll = async () => {
          const before = core.lists;
          await next();
          assert.equal(core.lists, before + 1);
        };
        assert.equal(core.calls.length, 1);
        core.lost = true;
        await poll();
        assert.match(root.textContent, /Can't be read: connection lost\./);
        if (over) {
          await round(held);
        }
        assert.equal(core.calls.length, 1, "no look while it's lost");
        core.lost = false;
        core.look = () => reply(200, LOOKED);
        await poll();
        assert.equal(core.calls.length, 2);
        assert.equal(place(root), "ApproveSend back");
      }),
    ));
  });
}

test("the session list is read at once after an answer", async () => {
  const core = new FakeCore();
  await holdingPolls(() =>
    holdingTimers(() =>
      onWaiting(core, async (root) => {
        await press(root, "Approve");
        const { lists } = core;
        await press(root, "Send the answer");
        assert.equal(core.lists, lists + 1);
      }),
    ),
  );
});

test("back in a workspace its questions are looked at again, though the Waiting screen wasn't opened in the other one", async () => {
  const core = new FakeCore();
  await inWorkspace(core, async (root) => {
    await openWaiting(root);
    assert.equal(place(root), "ApproveSend back");
    await change(root, OTHER_WS);
    await change(root, WS);
    await openWaiting(root);
    assert.equal(place(root), "ApproveSend back");
    assert.equal(core.calls.length, 2);
  });
});

test("what comes of an answer is there when the person comes back to the screen, or to the workspace, whether it came before they left or meanwhile", async () => {
  const command = "koto session flush lead";
  const ends: [Record<string, unknown>, RegExp][] = [
    [{}, /^You answered "Approve"\./],
    [{ not_uploaded: true, command }, /recorded on this computer, but not uploaded\..*koto session flush lead/],
    [{ result: "not_recorded", reason: "unreachable", try_again: true }, /wasn't recorded.*Try againChoose another answer$/],
    [{ result: "not_known" }, /can't tell whether your answer "Approve" was recorded.*ApproveSend backDismiss$/],
  ];
  for (const [over, says] of ends) {
    const settles = over.result === undefined;
    for (const [elsewhere, before] of [[false, false], [true, false], [true, true]] as const) {
      const core = new FakeCore();
      let end: (r: Response) => void = () => {};
      core.press = () => new Promise((resolve) => (end = resolve));
      const body = (held: (() => void)[]) => drawn(<App fetchFn={core.fetch} workspace={{ root: WS, choose: () => {}, open: () => {} }} />, async (root) => {
        const answer = async () => {
          if (settles) {
            core.needs = [];
          }
          await act(async () => end(reply(200, { ...RECORDED, ...over })));
          await settle();
          await round(held);
        };
        await openWaiting(root);
        await press(root, "Question lead/q1?");
        await press(root, "Approve");
        await press(root, "Send the answer");
        assert.equal(place(root), SENDING);
        if (before) {
          await answer();
          assert.match(place(root), says);
        }
        await (elsewhere ? change(root, OTHER_WS) : press(root, "Overview"));
        if (elsewhere) {
          await openWaiting(root);
          assert.equal(byClass(root, "ask").length, 0, "nothing of it shows in the other workspace");
        }
        if (!before) {
          await answer();
        }
        if (elsewhere) {
          await change(root, WS);
        }
        await openWaiting(root);
        await round(held);
        if (settles && over.not_uploaded === undefined && before) {
          assert.equal(byClass(root, "ask").length, 0, "the plain word that it's recorded was read");
          return;
        }
        assert.match(place(root), says, JSON.stringify([over, elsewhere, before]));
        assert.equal(button(root, "Question lead/q1?")?.getAttribute("aria-expanded"), elsewhere ? "false" : "true", "only the answer stays");
        assert.equal(core.bodies.length, 1);
      });
      await holdingTimers(body);
    }
  }
});

test("back in a workspace while its answer is on its way, the card says so and takes no other", async () => {
  const core = new FakeCore();
  let end: (r: Response) => void = () => {};
  core.press = () => new Promise((resolve) => (end = resolve));
  await inWorkspace(core, async (root) => {
    await openWaiting(root);
    await press(root, "Approve");
    await press(root, "Send the answer");
    await change(root, OTHER_WS);
    await change(root, WS);
    await openWaiting(root);
    assert.equal(place(root), SENDING);
    assert.equal(byClass(root, "waiting-card").length, 1);
    await act(async () => end(reply(503, {})));
    await settle();
    assert.match(place(root), /^Nothing was sent\./);
  });
});

test("back in a workspace whose questions aren't read yet, nothing says that the question is no longer in the list", async () => {
  for (const partial of [false, true]) {
    const core = new FakeCore();
    core.press = () => reply(200, { ...RECORDED, result: "not_known" });
    const real = core.fetch;
    let failing = false;
    const fetchFn: Fetch = (input, init) => (failing && !partial && input.endsWith("/needs") ? Promise.resolve(reply(500, {})) : real(input, init));
    const body = (held: (() => void)[]) => drawn(<App fetchFn={fetchFn} workspace={{ root: WS, choose: () => {}, open: () => {} }} />, async (root) => {
      await openWaiting(root);
      await press(root, "Approve");
      await press(root, "Send the answer");
      await round(held);
      failing = true;
      if (partial) {
        core.needs = [];
        core.beside = { unread: true };
      }
      await change(root, OTHER_WS);
      await round(held);
      await change(root, WS);
      await openWaiting(root);
      assert.match(place(root), /^bunki can't tell whether your answer "Approve" was recorded\./);
      assert.doesNotMatch(place(root), /no longer in the list/);
      failing = false;
      core.needs = [];
      core.beside = {};
      await round(held);
      await round(held);
      assert.match(place(root), /The question is no longer in the list\./);
    });
    await holdingTimers(body);
  }
});

test("the page waits for a press longer than bunki-core may take over it", () => {
  // bunki-core's limits: 88 seconds for koto, and 10 for niwa's listing before that.
  assert.ok(PRESS_TIMEOUT_MS > 98_000);
});

test("the confirmation is described by what a person should know before they send it", async () => {
  const core = new FakeCore();
  const option = { label: YES, reason: { text: "It's what the tests show.", shortened: false }, rule: { text: "Always approve these.", shortened: false }, key: "approve" };
  core.needs = [need("lead/q1", { content: { status: "read", options: [option] } })];
  await onWaiting(core, async (root) => {
    await press(root, "Approve");
    const group = byClass(root, "ask-confirm")[0] as FakeElement;
    const says = String(group.getAttribute("aria-describedby")).split(" ").map((id) => elements(group).find((e) => e.getAttribute("id") === id)?.textContent);
    assert.equal(group.getAttribute("aria-label"), 'Answer with "Approve"?');
    assert.equal(says[0], NO_UNDO);
    assert.match(String(says[1]), /It's what the tests show\./);
    assert.match(String(says[2]), /Always approve these\./);
    assert.equal(says.length, 3);
  });
});

test("an option whose label is cut short says so on its button, and what names it afterwards has the whole label, or says so too", async () => {
  const cut = { label: "Approve the dar", label_shortened: true, meaning: "confirmed", meaning_shortened: false, key: "approve" };
  for (const [choice, named] of [
    [{ ...cut, label_full_text: "Approve the dark theme" }, '"Approve the dark theme"'],
    [cut, '"Approve the dar" (shortened)'],
  ] as const) {
    const core = new FakeCore();
    core.needs = [need("lead/q1", { choices: [choice] })];
    core.press = () => reply(200, RECORDED);
    await onWaiting(core, async (root) => {
      assert.equal(place(root), "Approve the dar (shortened)");
      await press(root, "Approve the dar (shortened)");
      assert.equal(place(root), `Answer with ${named}? ${NO_UNDO}Send the answerCancel`);
      assert.equal(byClass(root, "ask-confirm")[0]?.getAttribute("aria-label"), `Answer with ${named}?`);
      await press(root, "Send the answer");
      assert.equal(place(root), `You answered ${named}.If you change your mind, say so in the session that asked.Dismiss`);
    });
  }
});

test("Try again goes once the question reads otherwise, its details or the option's own rule included", async () => {
  const option = { label: YES, key: "approve" };
  const first = need("lead/q1", { content: { status: "read", options: [option] } });
  const others: Need[] = [
    { ...first, text: "Another question?" },
    { ...first, content: { status: "read", options: [{ ...option, reason: { text: "Another reason.", shortened: false } }] } },
    { ...first, content: { status: "read", options: [{ ...option, rule: { text: "Another rule.", shortened: false } }] } },
  ];
  for (const other of others) {
    const core = new FakeCore();
    core.needs = [first];
    core.press = () => reply(200, { ...RECORDED, result: "not_recorded", reason: "unreachable", try_again: true });
    const body = (held: (() => void)[]) => onWaiting(core, async (root) => {
      await press(root, "Approve");
      await press(root, "Send the answer");
      await round(held);
      assert.match(place(root), /Try againChoose another answer$/, "the same question keeps it");
      await press(root, "Try again");
      core.needs = [other];
      await round(held);
      assert.match(place(root), /wasn't recorded\..*store that keeps the session\.Choose another answer$/);
      assert.equal(core.bodies.length, 2);
    });
    await holdingTimers(body);
  }
});

test("a screen reader hears what comes of an answer: the same status line is there, empty, before the press", async () => {
  const core = new FakeCore();
  let end: (r: Response) => void = () => {};
  core.press = () => new Promise((resolve) => (end = resolve));
  await onWaiting(core, async (root) => {
    const line = () => elements(byClass(root, "ask-answer")[0] as FakeElement).filter((e) => e.getAttribute("role") === "status");
    const first = line();
    assert.equal(first.length, 1);
    assert.equal(first[0]?.textContent, "");
    await press(root, "Approve");
    assert.ok(line()[0] === first[0]);
    await press(root, "Send the answer");
    assert.ok(line()[0] === first[0]);
    assert.equal(first[0]?.textContent, SENDING);
    await act(async () => end(reply(200, RECORDED)));
    await settle();
    assert.ok(line()[0] === first[0]);
    assert.match(String(first[0]?.textContent), /^You answered "Approve"\./);
  });
});

test("a card with two questions keeps its gold edge and their order while one is answered and the other waits", async () => {
  const core = new FakeCore();
  core.needs = [need("lead/q1"), need("lead/q2")];
  core.press = () => {
    core.needs = [need("lead/q2")];
    return reply(200, RECORDED);
  };
  await onWaiting(core, async (root) => {
    const inFirst = (name: string) => click(button(byClass(root, "ask-answer")[0] as FakeElement, name), name);
    await inFirst("Approve");
    await inFirst("Send the answer");
    assert.match(place(root), /^You answered "Approve"\..*Dismiss\|ApproveSend back$/);
    assert.equal(byClass(root, "waiting-card").length, 1);
    assert.equal(byClass(root, "answered-card").length, 0);
    core.press = () => reply(200, RECORDED);
    await click(button(byClass(root, "ask-answer")[1] as FakeElement, "Approve"), "Approve");
    await press(root, "Send the answer");
    assert.equal(byClass(root, "waiting-card").length, 0);
    assert.equal(byClass(root, "answered-card").length, 1);
  });
});

test("a card whose question stands for the session's own stop keeps Open the session", async () => {
  for (const stopped of [false, true]) {
    const core = new FakeCore();
    core.tasks = [task("lead", stopped ? { mark: "waiting", wait: { kind: "question", card: false }, dialog_needs: ["lead/q1"] } : {})];
    await onWaiting(core, async (root) => {
      assert.match(place(root), /^ApproveSend back$/);
      assert.equal(byClass(root, "waiting-card").length, 1);
      assert.equal(button(root, "Open the session lead") !== undefined, stopped);
      // The answer settles the question, not the stop: the session still waits on the person.
      await press(root, "Approve");
      await press(root, "Send the answer");
      assert.equal(byClass(root, "waiting-card").length, stopped ? 1 : 0);
      assert.equal(byClass(root, "answered-card").length, stopped ? 0 : 1);
      assert.equal(byClass(root, "rail-count")[0]?.textContent, stopped ? "1" : undefined);
    });
  }
});

test("Dismiss puts the focus on the question when it takes the place away and the question stays", async () => {
  const core = new FakeCore();
  core.press = () => reply(200, { ...RECORDED, result: "not_recorded", reason: "elsewhere", machine: "studio" });
  await onWaiting(core, async (root) => {
    await press(root, "Approve");
    await press(root, "Send the answer");
    await press(root, "Dismiss");
    assert.equal(byClass(root, "ask-answer").length, 0);
    assert.ok(dom.document.activeElement === button(root, "Question lead/q1?"));
  });
});

test("a second answer that's turned down leaves what was said of the first, and one that settles the question doesn't", async () => {
  const cant = 'bunki can\'t tell whether your answer "Approve" was recorded.';
  const ends: [() => Response, string | undefined][] = [
    [() => reply(409, {}), "Choose another answer"],
    [() => reply(503, {}), "Choose another answer"],
    [() => reply(200, { ...RECORDED, result: "not_recorded", reason: "not_checked", try_again: true }), "Choose another answer"],
    [() => reply(200, { ...RECORDED, result: "not_recorded", reason: "settings" }), "Dismiss"],
    [() => reply(500, {}), "Dismiss"],
    [() => reply(200, RECORDED), undefined],
  ];
  for (const [second, back] of ends) {
    const core = new FakeCore();
    core.press = () => reply(500, {});
    const body = (held: (() => void)[]) => onWaiting(core, async (root) => {
      await press(root, "Approve");
      await press(root, "Send the answer");
      await round(held);
      assert.equal(place(root), `${cant}${AGAIN}`);
      core.press = second;
      await press(root, "Send back");
      await press(root, "Send the answer");
      assert.equal(core.bodies.length, 2);
      await round(held);
      assert.ok(!place(root).startsWith(cant), place(root));
      const both = second().status === 500;
      if (both) {
        assert.equal(place(root), `bunki can't tell whether your answer "Send back" was recorded, nor your earlier answer "Approve".${AGAIN.replace("Your first", "Either")}`);
      }
      await press(root, back ?? "Dismiss");
      if (back === undefined) {
        assert.equal(place(root), "");
      } else if (back === "Dismiss" && !both) {
        assert.equal(place(root), `${cant}The question still shows as open. Your first answer may still count: the session that asked can say what stands.Dismiss`);
      } else {
        assert.equal(place(root), `${cant}${AGAIN}`);
      }
    });
    await holdingTimers(body);
  }
});

test("a refusal whose reason the page doesn't know reads as not recorded, with what to do next, and never as answered", async () => {
  const core = new FakeCore();
  core.press = () => reply(200, { ...RECORDED, result: "not_recorded", reason: "a_made_up_reason" });
  await onWaiting(core, async (root) => {
    await press(root, "Approve");
    await press(root, "Send the answer");
    assert.equal(place(root), "Your answer \"Approve\" wasn't recorded. koto didn't take it.The question stays open.You can choose an answer again, or answer in the session that asked if it's still running.Choose an answer");
    assert.doesNotMatch(root.textContent, /a_made_up_reason/);
    assert.equal(byClass(root, "waiting-card").length, 1);
    assert.equal(byClass(root, "answered-card").length, 0);
    assert.equal(byClass(root, "rail-count")[0]?.textContent, "1");
    await press(root, "Choose an answer");
    assert.equal(place(root), "ApproveSend back");
  });
});

test("the button under a refusal: another answer beside a second try, any answer when nothing says what would help, and else Dismiss", async () => {
  const ends: [string, string, string][] = [
    ["unreachable", "Try againChoose another answer", "ApproveSend back"],
    ["upload_owed", "Choose an answer", "ApproveSend back"],
    ["refused", "Choose an answer", "ApproveSend back"],
    ["denied", "Dismiss", "ApproveSend back"],
    ["unreadable", "Dismiss", "ApproveSend back"],
    ...["update_koto", "passed_on", "settings", "elsewhere", "store_mismatch", "copied_home", "not_taken"].map((r): [string, string, string] => [r, "Dismiss", ""]),
  ];
  for (const [reason, buttons, after] of ends) {
    const core = new FakeCore();
    core.press = () => reply(200, { ...RECORDED, result: "not_recorded", reason, ...(reason === "unreachable" ? { try_again: true } : {}) });
    await onWaiting(core, async (root) => {
      await press(root, "Approve");
      await press(root, "Send the answer");
      const under = elements(byClass(root, "ask-answer")[0] as FakeElement).filter((e) => e.localName === "button" && !["Copy the command", "Open the session lead"].includes(e.getAttribute("aria-label") ?? ""));
      assert.equal(under.map((e) => e.textContent).join(""), buttons, reason);
      await click(under.at(-1), reason);
      assert.equal(place(root), after, reason);
    });
  }
});

test("Try again goes when details arrive that the person hadn't seen", async () => {
  const core = new FakeCore();
  core.press = () => reply(200, { ...RECORDED, result: "not_recorded", reason: "unreachable", try_again: true });
  await holdingTimers((held) =>
    onWaiting(core, async (root) => {
      await press(root, "Approve");
      await press(root, "Send the answer");
      assert.match(place(root), /Try againChoose another answer$/);
      core.needs = [need("lead/q1", { content: { status: "read", options: [{ label: YES, key: "approve", rule: { text: "A rule.", shortened: false } }] } })];
      await round(held);
      assert.match(place(root), /store that keeps the session\.Choose another answer$/);
    }),
  );
});

test("a card keeps its gold edge while an answer to a question that left the list is on its way, and after it neither the edge nor the waiting word", async () => {
  const core = new FakeCore();
  let end: (r: Response) => void = () => {};
  core.press = () => new Promise((resolve) => (end = resolve));
  await holdingTimers((held) =>
    onWaiting(core, async (root) => {
      await press(root, "Approve");
      // The page's reads alone, not its limit on the press.
      const reads = held.splice(0);
      await press(root, "Send the answer");
      core.needs = [];
      await round(reads);
      assert.equal(place(root), SENDING);
      assert.equal(byClass(root, "waiting-card").length, 1);
      await act(async () => end(reply(200, RECORDED)));
      await settle();
      assert.equal(byClass(root, "waiting-card").length, 0);
      assert.equal(byClass(root, "answered-card").length, 1);
      assert.notEqual(byClass(root, "waiting-word")[0]?.textContent, "Waiting on you");
    }),
  );
});

test("Open the session stands in the row under a result when its card holds one question, and at the end of a card with two", async () => {
  const refused = () => reply(200, { ...RECORDED, result: "not_recorded", reason: "unreachable", try_again: true });
  const rowOf = (root: FakeElement) => byClass(root, "ask-options").map((row) => row.textContent);
  const opener = (root: FakeElement) => button(root, "Open the session lead") as FakeElement;
  for (const [press_, row] of [
    [() => reply(200, RECORDED), ["DismissOpen the session"]],
    [refused, ["Try againChoose another answerOpen the session"]],
  ] as const) {
    const core = new FakeCore();
    core.press = press_;
    await onWaiting(core, async (root) => {
      await press(root, "Approve");
      await press(root, "Send the answer");
      assert.deepEqual(rowOf(root), row);
      assert.equal(byClass(root, "waiting-open").length, 1, "and nowhere else");
      await click(opener(root), "Open the session");
      assert.equal(byClass(root, "waiting-screen").length, 0, "it opens the session");
    });
  }
  const core = new FakeCore();
  core.needs = [need("lead/q1"), need("lead/q2")];
  core.press = refused;
  await onWaiting(core, async (root) => {
    await press(root, "Approve");
    await press(root, "Send the answer");
    assert.deepEqual(rowOf(root), ["Try againChoose another answer", "ApproveSend back"]);
    assert.ok(opener(root).parentNode === byClass(root, "waiting-card")[0], "the card's own last button");
  });
  const unknown = new FakeCore();
  unknown.press = () => reply(500, {});
  await onWaiting(unknown, async (root) => {
    await press(root, "Approve");
    await press(root, "Send the answer");
    assert.equal(byClass(root, "waiting-open").length, 1, "there with no row to stand in");
    assert.ok(opener(root).parentNode === byClass(root, "waiting-card")[0]);
  });
});

test("a question that turned out to take no answer in bunki stands after those that do once the screen is opened again, and not before", async () => {
  const elsewhere = () => reply(200, { ...RECORDED, result: "not_recorded", reason: "elsewhere" });
  const ways: [string, (core: FakeCore) => void, boolean][] = [
    ["the look says no", (core) => void (core.look = () => reply(200, { ...LOOKED, buttons: core.calls.at(-1)?.includes("/tasks/lead/") !== true })), false],
    ["a press says no", (core) => void (core.press = elsewhere), true],
    [
      "it left the list",
      (core) => {
        core.press = () => {
          core.needs = [];
          return reply(200, { ...RECORDED, not_uploaded: true });
        };
      },
      true,
    ],
  ];
  for (const [what, set, presses] of ways) {
    const core = new FakeCore();
    core.tasks = [task("lead"), task("second")];
    core.needs = [need("lead/q1", { age_seconds: 600 })];
    core.second = [need("second/q2", { raised_by: { name: "anchor-second", task_id: "second" } })];
    set(core);
    const names = (root: FakeElement) => byClass(root, "waiting-screen").flatMap((s) => byClass(s, "home-name").map((e) => e.textContent));
    await onWaiting(core, async (root) => {
      if (presses) {
        await press(root, "Approve");
        await press(root, "Send the answer");
      }
      assert.deepEqual(names(root), ["lead", "second"], `${what}: in its place`);
      await click(byClass(root, "wordmark")[0], "Overview");
      await openWaiting(root);
      assert.deepEqual(names(root), ["second", "lead"], `${what}: opened again`);
    });
  }
});

test("a confirmation that's withdrawn while it holds the focus leaves the focus on the place, and takes it from nowhere else", async () => {
  for (const elsewhere of [false, true]) {
    for (const now of [[], [need("lead/q1", { text: "Another question?" })], [need("lead/q1", { choices: [] })]]) {
      const core = new FakeCore();
      await holdingTimers((held) =>
        onWaiting(core, async (root) => {
          await press(root, "Approve");
          assert.ok(dom.document.activeElement === button(root, "Cancel"));
          const other = byClass(root, "rail-waiting")[0] as FakeElement;
          if (elsewhere) {
            other.focus();
          }
          core.needs = now;
          await round(held);
          assert.match(place(root), /wasn't sent/);
          assert.ok(dom.document.activeElement === (elsewhere ? other : byClass(root, "ask-answer")[0]));
        }),
      );
    }
  }
});

// Probe draws nothing but how lead/q1 stands, with the answering hook over trees a test sets.
function probing(fetchFn: Fetch, onRefused?: () => void, looked?: (look: string | undefined) => void) {
  const listing = (top: string): BandTree[] => [{ top: { task: task(top) }, items: [{ kind: "need", need: need("lead/q1") }] }] as unknown as BandTree[];
  const at: { list: (top: string | undefined) => void; send: (key: string, text: string) => void; move: (to: string) => void; lose: (lost: boolean) => void } = { list: () => {}, send: () => {}, move: () => {}, lose: () => {} };
  function Probe() {
    const [trees, setTrees] = useState(() => listing("lead"));
    at.list = (top) => setTrees(top === undefined ? [] : listing(top));
    const [root, setRoot] = useState(WS);
    at.move = setRoot;
    const [lost, setLost] = useState(false);
    at.lose = setLost;
    const states = useAskStates(root);
    const { see, send } = useAnswering(states, { fetchFn, lost, root, onRefused });
    at.send = (key, text) => send("lead", "lead/q1", key, { text, shortened: false });
    useEffect(() => see(trees), [see, trees, root]);
    const { answer, look } = states.of("lead/q1");
    looked?.(look);
    return <p>{answer === undefined ? "none" : [answer.step, answer.label.text, answer.step === "done" && answer.reread === true ? "reread" : ""].join(" ").trim()}</p>;
  }
  return { at, ui: <Probe /> };
}

test("an answer goes out neither while another to the same question is on its way nor while the connection is lost, whatever the buttons let through", async () => {
  const sent: string[] = [];
  let end: () => void = () => {};
  const fetchFn: Fetch = async (_, init) => {
    if (init?.method !== "POST") {
      return reply(200, LOOKED);
    }
    sent.push(JSON.parse(String(init.body)).choice);
    await new Promise<void>((resolve) => (end = resolve));
    return reply(200, { schema: "bunki.need-answered/v1", result: "not_recorded", reason: "unreachable", try_again: true });
  };
  const { at, ui } = probing(fetchFn);
  await drawn(ui, async (root) => {
    await act(async () => {
      at.send("approve", "Approve");
      at.send("approve", "Approve");
      at.send("send_back", "Send back");
    });
    assert.deepEqual(sent, ["approve"]);
    assert.equal(root.textContent, "sending Approve");
    end();
    await settle();
    assert.equal(root.textContent, "done Approve");
    await act(async () => at.lose(true));
    await act(async () => at.send("send_back", "Send back"));
    assert.deepEqual(sent, ["approve"], "nothing goes out while the connection is lost");
    assert.equal(root.textContent, "done Approve");
    await act(async () => at.lose(false));
    await act(async () => at.send("send_back", "Send back"));
    assert.deepEqual(sent, ["approve", "send_back"]);
    end();
    await settle();
  });
});

test("after an answer of which nothing is known the question is read until the list lacks it too, and through the session that lists it by then", async () => {
  const reads: string[] = [];
  let open: string | undefined;
  const fetchFn: Fetch = async (input, init) => {
    if (init?.method === "POST") {
      return reply(500, {});
    }
    if (input.endsWith("/answer")) {
      return reply(200, LOOKED);
    }
    const top = input.split("/")[3] as string;
    reads.push(top);
    // The session lead has left the list, and only second is there.
    return top === "lead" ? reply(404, {}) : reply(200, { schema: "bunki.needs/v1", task_id: top, status: "ok", needs: open === top ? [need("lead/q1")] : [], unread: false });
  };
  const { at, ui } = probing(fetchFn);
  await holdingTimers((held) =>
    drawn(ui, async (root) => {
      await act(async () => at.send("approve", "Approve"));
      await settle();
      await round(held);
      reads.length = 0;
      await round(held);
      assert.deepEqual(reads, ["lead"], "the list still has it there, so it's read on");
      await act(async () => at.list("second"));
      await settle();
      await round(held);
      assert.deepEqual(reads, ["lead", "second"], "read where the list has it now");
      assert.equal(root.textContent, "done Approve", "missing for a moment");
      open = "second";
      await round(held);
      assert.equal(root.textContent, "done Approve reread");
      await round(held);
      assert.equal(reads.length, 3, "and not again after that");
    }),
  );
  reads.length = 0;
  const gone = probing(fetchFn);
  await holdingTimers((held) =>
    drawn(gone.ui, async (root) => {
      await act(async () => gone.at.send("approve", "Approve"));
      await settle();
      await round(held);
      await act(async () => gone.at.list(undefined));
      await settle();
      await round(held);
      const { length } = reads;
      await round(held);
      await round(held);
      assert.equal(reads.length, length, "a session that's gone isn't asked for ever");
      assert.equal(root.textContent, "done Approve");
    }),
  );
});

test("after an answer of which nothing is known a read that fails isn't the last, though the question isn't on the screen", async () => {
  let down = true;
  const { at, ui } = probing(async (input, init) =>
    init?.method === "POST" || (down && !input.endsWith("/answer"))
      ? reply(500, {})
      : reply(200, input.endsWith("/answer") ? LOOKED : { schema: "bunki.needs/v1", task_id: "lead", status: "ok", needs: [need("lead/q1")], unread: false }),
  );
  await holdingTimers((held) =>
    drawn(ui, async (root) => {
      await act(async () => at.send("approve", "Approve"));
      await settle();
      await act(async () => at.list(undefined));
      await settle();
      await round(held);
      await round(held);
      assert.equal(root.textContent, "done Approve");
      down = false;
      await round(held);
      assert.equal(root.textContent, "done Approve reread");
    }),
  );
});

test("a look that's turned down for the page's credential says so to the page, and is never a yes", async () => {
  let refused = 0;
  const seen: (string | undefined)[] = [];
  const { ui } = probing(async () => reply(403, { reason: "credential-refused" }), () => refused++, (look) => seen.push(look));
  await drawn(ui, async () => {
    assert.equal(refused, 1);
    assert.ok(seen.every((look) => look !== "yes"));
  });
});

test("a question whose look was turned down for the page's credential isn't looked at again by itself, and it gets no buttons", async () => {
  const core = new FakeCore();
  core.look = () => reply(403, { reason: "credential-refused" });
  await holdingTimers((held) =>
    onWaiting(core, async (root) => {
      assert.equal(core.calls.length, 1);
      await round(held);
      await round(held);
      assert.equal(core.calls.length, 1);
      assert.ok(button(root, "Question lead/q1?"));
      assert.equal(button(root, "Approve"), undefined);
    }),
  );
});

test("a press that's turned down for the page's credential leaves the card as it was before, and says so to the page", async () => {
  let status = 403;
  let refused = 0;
  const fetchFn: Fetch = async (input, init) =>
    init?.method === "POST"
      ? reply(status, { reason: "credential-refused" })
      : input.endsWith("/answer")
        ? reply(200, LOOKED)
        : reply(200, { schema: "bunki.needs/v1", task_id: "lead", status: "ok", needs: [need("lead/q1")], unread: false });
  const { at, ui } = probing(fetchFn, () => refused++);
  await holdingTimers((held) =>
    drawn(ui, async (root) => {
      await act(async () => at.send("approve", "Approve"));
      await settle();
      assert.equal(root.textContent, "none");
      assert.equal(refused, 1);
      status = 500;
      await act(async () => at.send("approve", "Approve"));
      await settle();
      await round(held);
      assert.equal(root.textContent, "done Approve reread");
      assert.equal(refused, 1);
    }),
  );
  const core = new FakeCore();
  core.press = () => reply(500, {});
  await holdingTimers((held) =>
    onWaiting(core, async (root) => {
      await press(root, "Approve");
      await press(root, "Send the answer");
      await round(held);
      const said = place(root);
      assert.ok(said.endsWith(AGAIN), said);
      core.press = () => reply(403, { reason: "credential-refused" });
      await press(root, "Send back");
      await press(root, "Send the answer");
      assert.equal(place(root), said, "what was said of the first answer is back");
    }),
  );
});

test("an answered question that koto opens again waits on the person again, and until the list has lacked it once it stays answered", async () => {
  for (const [result, dismissed] of [[RECORDED, false], [RECORDED, true], [{ ...RECORDED, result: "answered", answer: "Approve" }, false]] as const) {
    const core = new FakeCore();
    core.press = () => reply(200, result);
    const q = core.needs;
    const count = (root: FakeElement) => byClass(root, "rail-count")[0]?.textContent;
    await holdingTimers((held) =>
      onWaiting(core, async (root) => {
        await press(root, "Approve");
        await press(root, "Send the answer");
        const said = place(root);
        if (dismissed) {
          await press(root, "Dismiss");
        }
        const answered = (why: string, counted?: string) => {
          assert.equal(count(root), counted, why);
          assert.equal(byClass(root, "waiting-card").length, 0, why);
          assert.equal(place(root), dismissed ? "" : said, why);
        };
        // Something else in the answers changes each time, so that each is drawn.
        core.needs = [need("lead/q1", { age_seconds: 61 })];
        await round(held);
        answered("the list still holds it from before");
        core.needs = [];
        core.beside = { unread: true };
        await round(held);
        answered("a partial read that lacks it doesn't tell", "0+");
        core.beside = {};
        core.needs = [need("lead/q1", { age_seconds: 62 })];
        await round(held);
        answered("nor has it left the list by then");
        core.needs = [];
        await round(held);
        answered("it's off the list");
        core.needs = q;
        await round(held);
        assert.equal(count(root), "1", "it's open again");
        assert.equal(byClass(root, "waiting-card").length, 1);
        if (!dismissed) {
          assert.equal(place(root), said);
          await press(root, "Dismiss");
        }
        assert.match(place(root), /^ApproveSend back$/);
      }),
    );
  }
});

test("an answered question isn't off the list while another session's questions haven't been read", async () => {
  const lead = task("lead");
  const second = task("second");
  const at = arrange([lead, second], new Map([[WS, { state: "ok", links: [] }]]), undefined);
  const ok = (needs: Need[]): TreeRead => ({ state: "ok", needs, unread: false, familyUnread: false });
  const settled = new Set(["lead/q1"]);
  assert.deepEqual(offList(at, new Map([["lead", ok([])]]), settled), []);
  assert.deepEqual(offList(at, new Map<string, TreeRead>([["lead", ok([])], ["second", { state: "reading" }]]), settled), []);
  assert.deepEqual(offList(at, new Map([["lead", ok([])], ["second", ok([need("lead/q1")])]]), settled), []);
  assert.deepEqual(offList(at, new Map([["lead", ok([])], ["second", ok([])]]), settled), ["lead/q1"]);
  assert.deepEqual(offList(at, new Map<string, TreeRead>([["lead", ok([])], ["second", { state: "failed" }]]), settled), ["lead/q1"], "one that only fails isn't waited for");
});
