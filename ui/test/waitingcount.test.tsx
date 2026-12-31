// The count of the sessions that wait on the person (waitingCount.ts): what it
// counts, what it may lack and says so, and that the rows, the count, the
// Waiting screen and Overview always agree. The last tests run the whole
// page: an answer given on one of the two screens is settled on the other.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act, type ReactElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { Fetch } from "../src/api";
import { App } from "../src/App";
import { useAskStates } from "../src/askStates";
import type { LineageByRoot, NeedsByTop, Rail, TreeRead } from "../src/lineage";
import type { Card, HandOff, LineageLink, Need, TaskEntry, TaskList as TaskListDoc, WaitDoc } from "../src/types";
import { answerTo, COUNT_LOST, countName, howMany, LIST_MAY_LACK, LIST_READING } from "../src/waitingCount";
import { STOPPED_ON_QUESTION, STOPPED_ON_SOMETHING } from "../src/WaitingCards";
import { WaitingCount } from "../src/WaitingScreen";
import { CANT_TELL, sessionWaits, WAITING_ON_YOU, type WaitsBySession } from "../src/waits";
import { dayWords } from "../src/times";
import { answered } from "./answered";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { WaitingScreen } from "./homeview";
import { withNeeds } from "./needsfake";
import { allNeedsRead, railFor } from "./railfor";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
const { createRoot } = await import("react-dom/client");

const WS = "/work/ws";
const NOW = Date.parse("2026-11-30T10:00:00Z");
const noop = () => {};

function task(id: string, over: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: "2026-11-30T09:30:00Z", agent: "claude", workspace_root: WS, mark: "working", ...over };
}

function doc(...tasks: TaskEntry[]): TaskListDoc {
  return { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks };
}

function need(identity: string, by: string): Need {
  return {
    identity,
    need_kind: "ask",
    text: `Question ${identity}?`,
    shortened: false,
    notify_text: `Question ${identity}?`,
    choices: [],
    age_seconds: 60,
    raised_by: { name: `anchor-${by}`, task_id: by },
  };
}

function ok(...needs: Need[]): TreeRead {
  return { state: "ok", needs, unread: false, familyUnread: false };
}

const asks = (over: Partial<TaskEntry> = {}): Partial<TaskEntry> => ({ mark: "waiting", wait: { kind: "permission", card: true }, ...over });

// railOf is the rail of a list whose needs are all read but for those given.
function railOf(list: TaskListDoc, needs: [string, TreeRead][] = [], links: LineageLink[] = [], reads: WaitsBySession = new Map(), lost = false): Rail {
  const read: NeedsByTop = new Map([...allNeedsRead(list.tasks), ...needs]);
  const names = new Map(list.tasks.map((t) => [t.id, t.name]));
  const lineage: LineageByRoot = links.length === 0 ? answered(list) : new Map([[WS, { state: "ok", links }]]);
  const waits = sessionWaits(list.tasks, reads, { needs: read, names, now: NOW, lost });
  return railFor(list, { lineage, needs: read, waits, reads, now: NOW, lost });
}

// rows are the sessions whose row reads Waiting on you.
function rows(rail: Rail): string[] {
  return [...(rail.waits ?? [])].filter(([, w]) => w.mark === "waiting").map(([id]) => id);
}

test("a session with two questions counts once, beside another with one: 2, and those two rows read Waiting on you", () => {
  const list = doc(task("a"), task("b"), task("c"));
  const rail = railOf(list, [
    ["a", ok(need("q1", "a"), need("q2", "a"))],
    ["b", ok(need("q3", "b"))],
  ]);
  assert.equal(rail.waiting.text, "2");
  assert.deepEqual([...rail.waiting.ids].sort(), ["a", "b"]);
  assert.deepEqual(rows(rail).sort(), ["a", "b"], "both work on, and both wait");
});

test("a permission request and a question of one session count once, and one of another adds one", () => {
  const list = doc(task("a", asks()), task("b", asks()));
  const rail = railOf(list, [["a", ok(need("q1", "a"))]]);
  assert.equal(rail.waiting.text, "2");
  assert.deepEqual(rows(rail).sort(), ["a", "b"]);
});

test("a question counts for the session that raised it, and for its tree's top when that one isn't listed or its row can't say so", () => {
  const list = doc(task("top"), task("child"), task("shut", { can_message: false, message_reason: "instance-gone" }));
  const links = ["child", "shut"].map((id): LineageLink => ({ id, parent: "top" }));
  for (const [by, id] of [
    ["child", "child"],
    ["shut", "top"],
    ["elsewhere", "top"],
  ] as const) {
    const rail = railOf(list, [["top", ok(need("q1", by))]], links);
    assert.deepEqual(rail.waiting.ids, [id], `raised by ${by}`);
    assert.deepEqual(rows(rail), [id], `raised by ${by}`);
  }
});

test("a session whose row can't read Waiting on you isn't counted: the screens still show what it asked, and a sentence says so", async () => {
  for (const reason of ["instance-gone", "unreadable"]) {
    const shut = { can_message: false, message_reason: reason };
    const rail = railOf(doc(task("shut", shut)), [["shut", ok(need("q1", "shut"))]]);
    assert.deepEqual(rail.waiting.ids, []);
    assert.equal(rail.waiting.text, "0+");
    assert.deepEqual(rail.waiting.why, ["Requests of shut aren't counted: no message gets through there."]);
    assert.ok(!rows(rail).includes("shut"), reason);
    await mounted(<WaitingScreen rail={rail} onSelect={noop} />, async (root) => {
      assert.deepEqual(text(root, "home-empty"), rail.waiting.why);
      assert.deepEqual(byClass(root, "waiting-card").map((c) => text(c, "home-name")[0]), ["shut"], "its card is there");
      assert.notEqual(text(root, "waiting-word")[0], WAITING_ON_YOU, "and says its own state");
    });
  }
});

test("Overview's working number leaves out a session that works and asked something: its row reads Waiting on you", async () => {
  const core = waitingPage();
  await mounted(<App fetchFn={core.fetch} />, async (root) => {
    await openOverview(root);
    assert.equal(text(root, "overview-lead")[0], "1 working, 2 waiting on you.");
  });
});

test("one session's questions share a card, and it says how long it has waited and how old each is", async () => {
  const old = { ...need("q2", "a"), age_seconds: 7200 };
  const rail = railOf(doc(task("a"), task("b")), [
    ["a", ok(need("q1", "a"), old)],
    ["b", ok(need("q3", "b"))],
  ]);
  await mounted(<WaitingScreen rail={rail} onSelect={noop} now={NOW} />, async (root) => {
    const cards = byClass(root, "waiting-card");
    assert.deepEqual(cards.map((c) => [text(c, "home-name")[0], byClass(c, "home-need").length, text(c, "home-age")[0]]), [["a", 2, "2 h"], ["b", 1, "1 min"]]);
    const age = byClass(cards[0] as FakeElement, "home-age")[0] as FakeElement;
    assert.equal(age.getAttribute("title"), dayWords(NOW - 7_200_000, NOW), "since when, under the pointer");
    assert.equal(age.getAttribute("aria-hidden"), "true");
    assert.equal(text(cards[0] as FakeElement, "only-heard").includes("2 hours"), true, "a screen reader hears it in full");
    assert.deepEqual(text(root, "home-empty"), ["2 sessions wait on you."]);
    assert.deepEqual(text(cards[0] as FakeElement, "need-age").sort(), ["1 min", "2 h"], "with two, each has its own age");
    const since = byClass(cards[0] as FakeElement, "need-age").map((e) => e.getAttribute("title")).sort();
    assert.deepEqual(since, [dayWords(NOW - 7_200_000, NOW), dayWords(NOW - 60_000, NOW)].sort(), "and since when, under the pointer");
    assert.equal(byClass(cards[1] as FakeElement, "need-last").length, 0, "with one, the card's is the only age");
    assert.equal(byClass(root, "waiting-under").length, 0);
  });
});

test("with sessions of several workspaces each card names its own", async () => {
  const rail = railOf(doc(task("a", asks()), task("b", asks({ workspace_root: "/work/other" }))));
  await mounted(<WaitingScreen rail={rail} onSelect={noop} now={NOW} />, async (root) => {
    assert.deepEqual(text(root, "waiting-under").length, 2);
    assert.equal(new Set(text(root, "waiting-under")).size, 2);
  });
});

test("whatever can't be read puts a plus beside the number and a sentence with the session's name beside its words", () => {
  const whole = { state: "ok" as const, needs: [], unread: false, familyUnread: false };
  const cases: [string, TreeRead, string][] = [
    ["failed", { state: "failed" }, "Questions of odd can't be read."],
    ["an old koto", { state: "update_koto" }, "Questions of odd can't be read. Update koto to read them."],
    ["reading", { state: "reading" }, "Questions of odd are still being read."],
    ["slow", { ...whole, held: "slow" }, "Questions of odd may be out of date."],
    ["failed after a good read", { ...whole, held: "failed" }, "Questions of odd can't be read."],
    ["some unread", { ...whole, unread: true }, "Some questions of odd can't be read."],
    ["raised after it was continued", { ...whole, familyUnread: true }, "Questions raised after odd was continued can't be read. Update koto to read them."],
  ];
  for (const [what, read, sentence] of cases) {
    for (const others of [0, 2]) {
      const list = doc(task("odd"), ...Array.from({ length: others }, (_, i) => task(`w${i}`, asks())));
      const rail = railOf(list, [["odd", read]]);
      assert.equal(rail.waiting.text, `${others}+`, what);
      assert.deepEqual(rail.waiting.why, [sentence], what);
      const name = countName(rail.waiting, false);
      assert.ok(name.endsWith(sentence), name);
      assert.ok(name.includes(others === 0 ? "None found so far" : "At least 2 sessions"), name);
      const html = renderToStaticMarkup(<WaitingScreen rail={rail} onSelect={noop} />).replace(/&#x27;/g, "'");
      assert.ok(html.includes(sentence), `${what}: ${html}`);
      assert.ok(!/[Nn]othing|[Nn]obody|No sessions/.test(html), `${what} says nobody waits: ${html}`);
    }
  }
  const read = railOf(doc(task("w", asks())));
  assert.equal(read.waiting.text, "1", "with everything read there's no plus");
  assert.equal(railOf(doc(task("w"))).waiting.text, "", "and with nobody waiting no number");
});

test("a list that may be short, or that hasn't been read, puts a plus there too, and a lost connection gives no number", () => {
  const short = { ...doc(task("w", asks()), task("v", asks())), problems: [{ subject: WS, error: "can't be read" }] };
  assert.equal(railOf(short).waiting.text, "2+");
  assert.deepEqual(railOf(short).waiting.why, [LIST_MAY_LACK]);
  const unread = railFor(null).waiting;
  assert.equal(unread.text, "0+");
  assert.deepEqual(unread.why, [LIST_READING]);

  const lost = railOf(doc(task("w", asks())), [], [], new Map(), true);
  assert.equal(lost.waiting.text, "");
  assert.deepEqual(rows(lost), []);
  assert.equal(countName(lost.waiting, true), `${WAITING_ON_YOU}. ${COUNT_LOST}`);
});

// The words are written out here: compared with the constants alone, a sentence could
// come to say the opposite and nobody would notice.
test("while the list or some sessions' questions are still being read, the Waiting screen and the count say so in these words", async () => {
  const listReading = railFor(null);
  const questionsReading = railFor(doc(task("a")), { lineage: new Map() });
  for (const [rail, sentence] of [
    [listReading, "The session list is still being read."],
    [questionsReading, "Some sessions' questions are still being read."],
  ] as const) {
    assert.deepEqual(rail.waiting.why, [sentence]);
    assert.ok(countName(rail.waiting, false).endsWith(sentence), countName(rail.waiting, false));
    await mounted(<WaitingScreen rail={rail} onSelect={noop} now={NOW} />, async (root) => {
      assert.ok(text(root, "home-empty").join(" ").includes(sentence), root.textContent);
    });
  }
});

test("a sentence names three sessions and counts the rest", () => {
  const names = ["a", "b", "c", "d", "e"];
  const why = (n: number) => railOf(doc(...names.slice(0, n).map((id) => task(id))), names.slice(0, n).map((id): [string, TreeRead] => [id, { state: "failed" }])).waiting.why;
  assert.deepEqual(why(1), ["Questions of a can't be read."]);
  assert.deepEqual(why(2), ["Questions of a and b can't be read."]);
  assert.deepEqual(why(5), ["Questions of a, b, c and 2 more can't be read."]);
});

test("the count's words: none, one, several, and at least as many", () => {
  const words = (n: number, plus: boolean) => howMany({ ids: Array.from({ length: n }, (_, i) => `${i}`), text: `${n === 0 && !plus ? "" : n}${plus ? "+" : ""}`, why: [], askedBy: new Map() });
  assert.deepEqual([words(0, false), words(1, false), words(3, false)], ["No sessions", "1 session", "3 sessions"]);
  assert.deepEqual([words(0, true), words(1, true), words(3, true)], ["None found so far", "At least 1 session", "At least 3 sessions"]);
});

test("a wait on a question that counts for another session reads Will resume and names it, and one no answer holds reads Can't tell", () => {
  const list = doc(task("boss"), task("a", { mark: "your_turn" }), task("b", { mark: "your_turn" }));
  const links = ["a", "b"].map((id): LineageLink => ({ id, parent: "boss" }));
  const on = (identity: string): WaitDoc => ({
    status: "ok",
    armed: true,
    wait: { recorded_at: "2026-11-30T09:59:00Z", activity_hook: "seen", items: [{ kind: "need", needs: [identity], met: false }], ended_at: null },
    needs: [],
  });
  const reads: WaitsBySession = new Map([
    ["a", { state: "read", doc: on("q1"), at: NOW }],
    ["b", { state: "read", doc: on("nowhere"), at: NOW }],
  ]);
  const rail = railOf(list, [["boss", ok(need("q1", "boss"))]], links, reads);
  assert.deepEqual(rail.waiting.ids, ["boss"]);
  assert.equal(rail.waits?.get("a")?.mark, "wait");
  assert.equal(rail.waits?.get("a")?.line, answerTo("boss"));
  assert.equal(rail.waits?.get("b")?.mark, "unknown");
  assert.equal(rail.waits?.get("b")?.line, CANT_TELL);
  assert.deepEqual(["a", "b"].map((id) => rail.waits?.get(id)?.items), [undefined, ["Can't tell whom it waits on"]], "neither lists a question as the person's to answer there");
});

test("the count's button is there in every state, in the same three parts, with the number last", () => {
  const draw = (rail: Rail, lost = false) => renderToStaticMarkup(<WaitingCount waiting={rail.waiting} lost={lost} current={false} onOpen={noop} />);
  const list = doc(task("w", asks()));
  for (const html of [draw(railFor(null)), draw(railOf(list)), draw(railOf(doc(task("w")))), draw(railOf(list, [], [], new Map(), true), true)]) {
    assert.match(html, /^<button type="button" class="rail-waiting"/, html);
    assert.equal(html.match(/rail-waiting-label/g)?.length, 1, html);
  }
  assert.match(draw(railOf(list)), /<span class="rail-count someone">1<\/span><\/button>$/);
  assert.match(draw(railFor(null)), /<span class="rail-count">0\+<\/span><\/button>$/, "a plus alone isn't gold");
});

// The whole page.

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

class FakeCore {
  tasks: TaskEntry[] = [];
  cards = new Map<string, Card>();
  notices = new Map<string, HandOff>();
  needs = new Map<string, Need[]>();
  posts: string[] = [];
  fail = false;
  // slow is the session whose questions koto never gets round to listing.
  slow: string | undefined = undefined;

  // page is the fetch of a page whose first read lasts as long as slow's.
  readonly page: Fetch = (input, init) => (input === `/api/tasks/${this.slow}/needs` ? new Promise<Response>(() => {}) : this.fetch(input, init));

  readonly fetch: Fetch = withNeeds(
    async (input, init) => {
      if (init?.method === "POST") {
        this.posts.push(input);
        // An answered request ends, and its session goes back to work.
        const id = /^\/api\/tasks\/([^/]+)\/requests\//.exec(input)?.[1];
        if (id !== undefined) {
          this.cards.delete(id);
          this.tasks = this.tasks.map((t) => (t.id === id ? task(id) : t));
        }
        return reply(200, { applied: true });
      }
      if (input === "/api/tasks") {
        if (this.fail) {
          throw new TypeError("fetch failed");
        }
        return reply(200, doc(...this.tasks));
      }
      if (input === "/api/workspaces") {
        return reply(200, { schema: "bunki.workspaces/v1", state: "ready", workspaces: [{ name: "tools", root: WS, skills: true }] });
      }
      if (input === "/api/run-as") {
        return reply(200, { schema: "bunki.run-as/v1", options: [] });
      }
      if (input === "/api/makes") {
        return reply(200, { schema: "bunki.makes/v1", current: null, last: null, records: [] });
      }
      if (input.startsWith("/api/lineage?root=")) {
        return reply(200, { schema: "bunki.lineage/v1", workspace_root: WS, status: "ok", links: [] });
      }
      const id = /^\/api\/tasks\/([^/]+)\/conversation/.exec(input)?.[1];
      if (id !== undefined) {
        const card = this.cards.get(id);
        const notice = this.notices.get(id);
        return reply(200, { schema: "bunki.conversation/v1", task: { id, name: id }, status: "ok", items: [], ...(card === undefined ? {} : { card }), ...(notice === undefined ? {} : { notice }) });
      }
      return reply(404, {});
    },
    (id) => this.needs.get(id),
  );
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 30; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

async function mounted(ui: ReactElement, body: (root: FakeElement, draw: (ui: ReactElement) => Promise<void>) => Promise<void>): Promise<void> {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  const draw = async (next: ReactElement) => {
    await act(async () => {
      root.render(next);
    });
    await settle();
  };
  await draw(ui);
  try {
    await body(container, draw);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
}

async function click(el: FakeElement | undefined): Promise<void> {
  assert.ok(el !== undefined, "the control is there");
  await act(async () => {
    el.dispatchEvent(new FakeEvent("click"));
  });
  await settle();
}

function byClass(root: FakeElement, name: string): FakeElement[] {
  return elements(root).filter((e) => e.hasClass(name));
}

const text = (root: FakeElement, name: string) => byClass(root, name).map((e) => e.textContent);
const openWaiting = (root: FakeElement) => click(byClass(root, "rail-waiting")[0]);
const openOverview = (root: FakeElement) => click(byClass(root, "wordmark")[0]);
const button = (root: FakeElement, name: string) => elements(root).find((e) => e.localName === "button" && e.textContent === name);

// told is what the count, the rows and the Waiting screen say of who waits: the
// number, the rows reading Waiting on you, the screen's sentence, and how many
// sessions its cards and questions belong to.
function told(root: FakeElement) {
  return {
    count: text(root, "rail-count")[0] ?? "",
    rows: byClass(root, "task").filter((r) => r.textContent.includes(WAITING_ON_YOU)).map((r) => text(r, "task-name")[0]).sort(),
    sentence: text(root, "home-empty")[0],
    sessions: byClass(root, "waiting-card").length,
    cards: byClass(root, "permission-card").length,
    questions: byClass(root, "home-need").length,
  };
}

// toldOnOverview is the same of Overview, whose sentence is its opening line and
// whose sessions are the entries under Waiting on you.
function toldOnOverview(root: FakeElement) {
  let under = "";
  const sessions: string[] = [];
  for (const e of elements(byClass(root, "overview-groups")[0] as FakeElement)) {
    if (e.localName === "h3") {
      under = e.textContent;
    } else if (e.hasClass("overview-name") && under === WAITING_ON_YOU) {
      sessions.push(e.textContent);
    }
  }
  const { count, rows } = told(root);
  return { count, rows, sentence: text(root, "overview-lead")[0], sessions: sessions.sort() };
}

function waitingPage(): FakeCore {
  const core = new FakeCore();
  core.tasks = [task("asks", asks()), task("busy"), task("wonders")];
  core.cards.set("asks", { id: "r1", tool: "Bash", text: "make test", raised_at: "2026-11-30T09:59:00Z", shortened: false, touches_bunki: false });
  core.needs.set("wonders", [need("q1", "wonders"), need("q2", "wonders")]);
  return core;
}

async function tick(t: TestContext, ms = 5000): Promise<void> {
  await act(async () => {
    t.mock.timers.tick(ms);
  });
  await settle();
}

test("the count, the rows, the Waiting screen and Overview say the same, before an answer and after it", async (t) => {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const core = waitingPage();
  await mounted(<App fetchFn={core.fetch} />, async (root) => {
    await openOverview(root);
    assert.deepEqual(toldOnOverview(root), { count: "2", rows: ["asks", "wonders"], sentence: "1 working, 2 waiting on you.", sessions: ["asks", "wonders"] });
    assert.deepEqual([byClass(root, "permission-card").length, byClass(root, "home-need").length], [0, 0], "Overview shows no question and no card");
    await openWaiting(root);
    assert.deepEqual(told(root), { count: "2", rows: ["asks", "wonders"], sentence: "2 sessions wait on you.", sessions: 2, cards: 1, questions: 2 });

    await click(button(root, "Allow once"));
    assert.deepEqual(core.posts, ["/api/tasks/asks/requests/r1"]);
    await tick(t);
    assert.deepEqual(told(root), { count: "1", rows: ["wonders"], sentence: "1 session waits on you.", sessions: 1, cards: 0, questions: 2 });
    await openOverview(root);
    assert.deepEqual(toldOnOverview(root), { count: "1", rows: ["wonders"], sentence: "2 working, 1 waiting on you.", sessions: ["wonders"] });
  });
});

test("during the first read and with the connection lost the four places say the same too, and a permission request read by then can be answered", async (t) => {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const core = waitingPage();
  core.slow = "busy";
  await mounted(<App fetchFn={core.page} />, async (root) => {
    const why = "Questions of busy are still being read.";
    await openOverview(root);
    assert.deepEqual(toldOnOverview(root), { count: "2+", rows: ["asks", "wonders"], sentence: `1 working, 2+ waiting on you. ${why}`, sessions: ["asks", "wonders"] });
    await openWaiting(root);
    assert.deepEqual(told(root), { count: "2+", rows: ["asks", "wonders"], sentence: `At least 2 sessions wait on you. ${why}`, sessions: 2, cards: 1, questions: 2 });
    await click(button(root, "Allow once"));
    assert.deepEqual(core.posts, ["/api/tasks/asks/requests/r1"]);

    await openOverview(root);
    const before = toldOnOverview(root).sessions;
    assert.deepEqual(before, ["wonders"], "asks has its answer");
    core.fail = true;
    await tick(t);
    // Overview keeps each session in its group, and gives no number.
    const lost = toldOnOverview(root);
    assert.deepEqual([lost.count, lost.rows, lost.sessions], ["", [], before]);
    assert.ok(!/\d/.test(lost.sentence ?? ""), lost.sentence);
    await openWaiting(root);
    assert.deepEqual(told(root), { count: "", rows: [], sentence: COUNT_LOST, sessions: 0, cards: 0, questions: 0 });
  });
});

test("the count opens the Waiting screen from a conversation, Overview and the new-session form, and a card there opens its session", async () => {
  const core = waitingPage();
  await mounted(<App fetchFn={core.fetch} />, async (root) => {
    const shows = () => ["overview", "waiting-screen", "conversation"].filter((name) => byClass(root, name).length > 0);
    const row = () => click(byClass(root, "task").find((r) => text(r, "task-name")[0] === "busy"));
    const form = () => elements(root).find((e) => e.localName === "section" && e.hasClass("new-task"));
    for (const [from, open, there] of [
      ["Overview", openOverview, ["overview"]],
      ["a conversation", row, ["conversation"]],
      ["the new-session form", (r: FakeElement) => click(byClass(r, "rail-new")[0]), []],
    ] as const) {
      await open(root);
      assert.deepEqual(shows(), there, from);
      await openWaiting(root);
      assert.deepEqual(shows(), ["waiting-screen"], `from ${from}`);
      assert.equal(byClass(root, "rail-waiting")[0]?.getAttribute("aria-current"), "page");
      assert.ok(form() === undefined || byClass(root, "form-view")[0]?.hasAttribute("hidden"), "the form isn't there with it");
    }
    for (const name of ["waiting-card-heading", "waiting-open"]) {
      await openWaiting(root);
      await click(byClass(byClass(root, "waiting-card").find((c) => text(c, "home-name")[0] === "wonders") as FakeElement, name)[0]);
      assert.deepEqual(shows(), ["conversation"], name);
      assert.equal(text(byClass(root, "task").find((r) => r.getAttribute("aria-current") === "true") as FakeElement, "task-name")[0], "wonders", name);
    }
  });
});

test("a question that opens or closes adds nothing to the list and takes nothing away: no row moves", async (t) => {
  // The needs reads go by setTimeout.
  t.mock.timers.enable({ apis: ["setInterval", "setTimeout"] });
  const core = waitingPage();
  const none = () => core.needs.delete("wonders");
  const two = core.needs.get("wonders") as Need[];
  none();
  await mounted(<App fetchFn={core.fetch} />, async (root) => {
    // What stands in the column: everything but what's inside a row or the
    // count, which have a fixed height each.
    const column = () => {
      const fixed = [...byClass(root, "task"), ...byClass(root, "rail-waiting")];
      const inside = new Set<unknown>(fixed.flatMap((b) => elements(b).filter((e) => (e as unknown) !== b)));
      return elements(byClass(root, "tasks")[0] as FakeElement)
        .filter((e) => !inside.has(e))
        .map((e) => `${e.localName}.${e.className}`);
    };
    const quiet = column();
    assert.ok(quiet.length > 5, quiet.join(" "));
    assert.equal(text(root, "rail-count")[0], "1");
    core.needs.set("wonders", two);
    await tick(t, 10_000);
    assert.equal(text(root, "rail-count")[0], "2", "the questions are there");
    assert.deepEqual(column(), quiet);
    none();
    await tick(t, 10_000);
    assert.equal(text(root, "rail-count")[0], "1");
    assert.deepEqual(column(), quiet);
  });
});

test("a question asked in a dialog shows once, with the dialog's notice under it", async () => {
  const core = waitingPage();
  core.tasks = [task("wonders", { mark: "waiting", wait: { kind: "question", card: false }, dialog_needs: ["q1"] })];
  core.cards.clear();
  core.notices.set("wonders", { kind: "question", attach: "claude attach abc" });
  await mounted(<App fetchFn={core.fetch} />, async (root) => {
    await openWaiting(root);
    assert.deepEqual([text(root, "rail-count")[0], byClass(root, "home-need").length, byClass(root, "home-wait").length], ["1", 2, 0]);
    const under = byClass(root, "home-need").map((n) => byClass(n.parentNode as FakeElement, "hand-off").length);
    assert.deepEqual(under.sort(), [0, 1]);
  });
});

test("the row's card, Overview and the Waiting screen say what a permission is for, and follow the next request", async (t) => {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const core = new FakeCore();
  const long = `mcp__harbor__${"moor_".repeat(60)}boat`;
  const holds = (tool?: string) => [task("asks", { mark: "waiting", wait: { kind: "permission", card: tool !== undefined, ...(tool === undefined ? {} : { tool }) } })];
  const cases: [string, string | undefined, string][] = [
    ["a command", "Bash", "Asks permission to run a command."],
    ["another tool's request in its place", "Edit", "Asks permission to change a file."],
    ["a tool without words", "mcp__calendar__create_event", "Asks for permission."],
    ["one with a long name", long, "Asks for permission."],
    ["a prompt in the session's terminal alone", undefined, "Asks for permission."],
  ];
  core.tasks = holds("Bash");
  await mounted(<App fetchFn={core.fetch} />, async (root) => {
    await openOverview(root);
    for (const [why, tool, sentence] of cases) {
      core.tasks = holds(tool);
      await tick(t);
      const row = byClass(root, "task").find((r) => text(r, "task-name")[0] === "asks");
      assert.ok(row?.getAttribute("aria-description")?.startsWith(`${sentence} `), `${why}: ${row?.getAttribute("aria-description")}`);
      assert.deepEqual(text(root, "overview-line"), [sentence], why);
      if (tool !== undefined && sentence === "Asks for permission.") {
        for (const e of elements(root)) {
          for (const said of [e.textContent, e.getAttribute("title"), e.getAttribute("aria-label"), e.getAttribute("aria-description")]) {
            assert.doesNotMatch(said ?? "", /create.event|moor/, `${why}: its name isn't shown`);
          }
        }
      }
    }
  });
  for (const [why, tool, sentence] of cases) {
    await mounted(<WaitingScreen rail={railOf(doc(...holds(tool)))} onSelect={noop} now={NOW} />, async (root) => {
      assert.deepEqual(text(root, "home-wait"), [sentence], why);
    });
  }
});

test("what a harness wait asks stands on its card only while nothing else there says it", async () => {
  const wait = (kind: "permission" | "question") => ({ mark: "waiting", wait: { kind, card: false } }) as const;
  const cardOf = async (over: Partial<TaskEntry>, needs: Need[]) => {
    let said: string[] = [];
    const rail = railOf(doc(task("a", over), task("b")), [["a", ok(...needs)]]);
    await mounted(<WaitingScreen rail={rail} onSelect={noop} now={NOW} />, async (root) => {
      const items = byClass(root, "waiting-item");
      said = items.map((i) => `${i.hasClass("after") ? "after " : ""}${i.textContent}`);
    });
    return said;
  };
  assert.deepEqual(await cardOf(wait("question"), []), ["Asks you a question."], "all there is to say");
  assert.deepEqual(await cardOf({ mark: "waiting" }, []), [WAITING_ON_YOU], "its kind isn't known");
  assert.deepEqual(await cardOf(wait("question"), [need("q1", "a")]), ["Question q1?", `after ${STOPPED_ON_QUESTION}`], "it may be stopped on another question than its own: said under it, with no line over it and one age");
  assert.equal(STOPPED_ON_QUESTION, "The session is stopped on a question in its conversation. It may be another one.");
  assert.deepEqual(await cardOf({ mark: "waiting" }, [need("q1", "a")]), ["Question q1?", `after ${STOPPED_ON_SOMETHING}`], "the same when its kind isn't known, without calling it a question");
  assert.equal(STOPPED_ON_SOMETHING, "The session is stopped on something in its conversation.");
  assert.deepEqual(await cardOf(wait("question"), [need("q1", "elsewhere")]), ["Asks you a question.", "after Question q1?anchor-elsewhere · 1 min1 minute"], "somebody else's question doesn't");
  assert.deepEqual(await cardOf(wait("permission"), [need("q1", "a")]), ["Asks for permission.", "after Question q1?1 min1 minute"], "a permission prompt is another thing than the question");

  // A notice says it in its own words, and stays beside a recorded question.
  const core = waitingPage();
  core.tasks = [task("wonders", wait("question"))];
  core.cards.clear();
  core.notices.set("wonders", { kind: "question", attach: "claude attach abc" });
  for (const asked of [[], [need("q1", "wonders")]]) {
    core.needs.set("wonders", asked);
    await mounted(<App fetchFn={core.fetch} />, async (root) => {
      await openWaiting(root);
      assert.deepEqual([byClass(root, "home-wait").length, byClass(root, "hand-off").length, byClass(root, "home-need").length], [0, 1, asked.length]);
    });
  }
});

test("every button that opens a session, on the Waiting screen and Overview, is under the guard for what moves, by a name of its own", async () => {
  const core = waitingPage();
  core.tasks = [...core.tasks, task("done", { mark: "your_turn" })];
  core.needs.set("busy", [need("q3", "elsewhere")]);
  await mounted(<App fetchFn={core.fetch} />, async (root) => {
    for (const [open, classes] of [
      [openWaiting, ["waiting-card-heading", "waiting-open", "need-raiser"]],
      [openOverview, ["overview-entry"]],
    ] as const) {
      await open(root);
      const buttons = classes.flatMap((name) => {
        const found = byClass(root, name);
        assert.ok(found.length > 0, `a ${name} shows`);
        return found;
      });
      const names = buttons.map((b) => b.getAttribute("data-settles"));
      assert.ok(!names.includes(null), names.join(", "));
      assert.equal(new Set(names).size, names.length, names.join(", "));
    }
  });
});

test("a question opened on the Waiting screen is still open on coming back to it, also with the connection lost in between", async (t) => {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const core = waitingPage();
  await mounted(<App fetchFn={core.fetch} />, async (root) => {
    const toggles = () => byClass(root, "ask-toggle").map((e) => e.getAttribute("aria-expanded"));
    await openWaiting(root);
    assert.deepEqual(toggles(), ["false", "false"]);
    await click(byClass(root, "ask-toggle")[0]);
    assert.deepEqual(toggles(), ["true", "false"]);
    await openOverview(root);
    assert.deepEqual(toggles(), [], "Overview has no question");
    await openWaiting(root);
    assert.deepEqual(toggles(), ["true", "false"]);

    core.fail = true;
    await tick(t);
    assert.deepEqual(toggles(), ["true"], "with the connection lost the open one stays, alone");
    await openOverview(root);
    await openWaiting(root);
    assert.deepEqual(toggles(), ["true"], "also on a screen opened during the loss");
    core.fail = false;
    await tick(t);
    assert.deepEqual(toggles(), ["true", "false"]);
  });
});

test("in another workspace every question starts closed, and going back opens none again", async () => {
  function Asks({ root }: { root: string }) {
    const states = useAskStates(root);
    return (
      <button type="button" onClick={() => states.change("q1", { open: true })}>
        {states.of("q1").open ? "open" : "closed"}
      </button>
    );
  }
  await mounted(<Asks root={WS} />, async (root, draw) => {
    await click(elements(root).find((e) => e.localName === "button"));
    assert.equal(root.textContent, "open");
    await draw(<Asks root="/work/other" />);
    assert.equal(root.textContent, "closed");
    await draw(<Asks root={WS} />);
    assert.equal(root.textContent, "closed", "with nothing opened in the other");
    await click(elements(root).find((e) => e.localName === "button"));
    await draw(<Asks root="/work/other" />);
    await click(elements(root).find((e) => e.localName === "button"));
    await draw(<Asks root={WS} />);
    assert.equal(root.textContent, "closed");
  });
});

test("on the open Waiting screen entries keep their order, one that's settled goes, and a new one comes last", async () => {
  const at = (id: string, minutes: number) => task(id, asks({ created: new Date(NOW - minutes * 60_000).toISOString() }));
  const railWith = (...tasks: TaskEntry[]) => railOf(doc(...tasks));
  const view = (rail: Rail) => <WaitingScreen rail={rail} onSelect={noop} now={NOW} />;
  const names = (root: FakeElement) => byClass(root, "waiting-card").map((e) => text(e, "home-name")[0]);
  const first = railWith(at("one", 30), at("two", 20));
  await mounted(view(first), async (root, draw) => {
    const opened = names(root);
    assert.deepEqual([...opened].sort(), ["one", "two"]);
    // The newest and the oldest arrive: one of them would come first in the
    // order the band has them.
    await draw(view(railWith(at("newest", 1), at("one", 30), at("two", 20), at("oldest", 90))));
    const after = names(root);
    assert.deepEqual(after.slice(0, 2), opened, "those that were there are where they were");
    assert.deepEqual(after.slice(2).sort(), ["newest", "oldest"]);
    await draw(view(railWith(at("newest", 1), at("two", 20), at("oldest", 90))));
    assert.deepEqual(names(root), after.filter((n) => n !== "one"));
  });
});

test("on the open Waiting screen a new question comes last in its card, and every place is kept through a lost connection", async () => {
  const aged = (identity: string, minutes: number): Need => ({ ...need(identity, "asker"), age_seconds: minutes * 60 });
  const at = (id: string, minutes: number, over: Partial<TaskEntry> = {}) => task(id, { created: new Date(NOW - minutes * 60_000).toISOString(), ...over });
  const railWith = (more: TaskEntry[], needs: Need[], lost = false) => railOf(doc(...more, at("asker", 30), at("other", 20, asks())), [["asker", ok(...needs)]], [], new Map(), lost);
  const view = (rail: Rail) => <WaitingScreen rail={rail} onSelect={noop} now={NOW} />;
  const seen = (root: FakeElement) => byClass(root, "waiting-card").map((c) => [text(c, "home-name")[0], ...text(c, "ask-toggle")].join(" "));
  const two = [aged("q1", 20), aged("q2", 10)];
  await mounted(view(railWith([], two)), async (root, draw) => {
    const opened = seen(root);
    assert.equal(opened.length, 2);
    const mine = opened.findIndex((c) => c.startsWith("asker"));
    assert.match(opened[mine] ?? "", /q1.*q2/);
    // The band has the oldest question first, and the newest session.
    const more = railWith([at("newest", 1, asks())], [aged("q0", 90), ...two]);
    const later = [...opened.map((c, i) => (i === mine ? `${c} Question q0?` : c)), "newest"];
    await draw(view(railWith([], two, true)));
    assert.deepEqual(seen(root), [], "nothing can be told while it's lost");
    await draw(view(more));
    assert.deepEqual(seen(root), later, "back where they were, and what's new last");
    await draw(view(railWith([at("newest", 1, asks())], [aged("q0", 90), ...two], true)));
    await draw(view(more));
    assert.deepEqual(seen(root), later);
  });
});
