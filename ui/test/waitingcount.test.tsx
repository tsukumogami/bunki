// The count of the sessions that wait on the person (waitingCount.ts): what it
// counts, what it may lack and says so, and that the rows, the count, the
// Waiting screen and the home view always agree. The last tests run the whole
// page: an answer given on one of the two screens is settled on the other.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act, type ReactElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { Fetch } from "../src/api";
import { App } from "../src/App";
import { useAskStates } from "../src/askStates";
import type { LineageByRoot, NeedsByTop, Rail, TreeRead } from "../src/lineage";
import type { Card, LineageLink, Need, TaskEntry, TaskList as TaskListDoc, WaitDoc } from "../src/types";
import { answerTo, COUNT_LOST, countName, howMany, LIST_MAY_LACK, LIST_READING } from "../src/waitingCount";
import { WaitingCount } from "../src/WaitingScreen";
import { CANT_TELL, sessionWaits, WAITING_ON_YOU, type WaitsBySession } from "../src/waits";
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
  needs = new Map<string, Need[]>();
  posts: string[] = [];
  fail = false;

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
        return reply(200, { schema: "bunki.conversation/v1", task: { id, name: id }, status: "ok", items: [], ...(card === undefined ? {} : { card }) });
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
const openHome = (root: FakeElement) => click(byClass(root, "wordmark")[0]);
const button = (root: FakeElement, name: string) => elements(root).find((e) => e.localName === "button" && e.textContent === name);

// told is what each of the four places says of who waits: the count, the rows
// reading Waiting on you, the sentence of the screen that shows, the sessions
// its cards and questions belong to, and the state its questions say they're in.
function told(root: FakeElement) {
  return {
    count: text(root, "rail-count")[0] ?? "",
    rows: byClass(root, "task").filter((r) => r.textContent.includes(WAITING_ON_YOU)).map((r) => text(r, "task-name")[0]).sort(),
    sentence: text(root, "home-empty")[0],
    trees: text(root, "home-tree-heading").length,
    cards: byClass(root, "permission-card").length,
    questions: byClass(root, "home-need").length,
    askers: text(root, "need-raiser-mark"),
  };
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

test("the count, the rows, the Waiting screen and the home view say the same, and an answer given on either screen is settled on the other", async (t) => {
  t.mock.timers.enable({ apis: ["setInterval"] });
  for (const [from, there, back] of [
    ["the Waiting screen", openWaiting, openHome],
    ["the home view", openHome, openWaiting],
  ] as const) {
    const core = waitingPage();
    await mounted(<App fetchFn={core.fetch} />, async (root) => {
      const before = { count: "2", rows: ["asks", "wonders"], sentence: "2 sessions wait on you.", trees: 2, cards: 1, questions: 2, askers: [WAITING_ON_YOU, WAITING_ON_YOU] };
      await back(root);
      assert.deepEqual(told(root), before, `before, away from ${from}`);
      await there(root);
      assert.deepEqual(told(root), before, `before, on ${from}`);

      await click(button(root, "Allow once"));
      assert.deepEqual(core.posts, ["/api/tasks/asks/requests/r1"]);
      await tick(t);
      const after = { count: "1", rows: ["wonders"], sentence: "1 session waits on you.", trees: 1, cards: 0, questions: 2, askers: [WAITING_ON_YOU, WAITING_ON_YOU] };
      assert.deepEqual(told(root), after, `answered on ${from}`);
      await back(root);
      assert.deepEqual(told(root), after, `answered on ${from}, seen on the other`);
    });
  }
});

test("every button that opens a session, on the Waiting screen and the home view, is under the guard for what moves, by a name of its own", async () => {
  const core = waitingPage();
  core.tasks = [...core.tasks, task("done", { mark: "your_turn" })];
  await mounted(<App fetchFn={core.fetch} />, async (root) => {
    for (const [open, classes] of [
      [openWaiting, ["home-tree-heading", "home-entry", "need-raiser"]],
      [openHome, ["home-tree-heading", "home-entry", "need-raiser"]],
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

test("a question opened on one screen is open on the other, also with the connection lost in between", async (t) => {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const core = waitingPage();
  await mounted(<App fetchFn={core.fetch} />, async (root) => {
    const toggles = () => byClass(root, "ask-toggle").map((e) => e.getAttribute("aria-expanded"));
    await openWaiting(root);
    assert.deepEqual(toggles(), ["false", "false"]);
    await click(byClass(root, "ask-toggle")[0]);
    assert.deepEqual(toggles(), ["true", "false"]);
    await openHome(root);
    assert.deepEqual(toggles(), ["true", "false"], "open on the home view too");

    core.fail = true;
    await tick(t);
    assert.deepEqual(toggles(), ["true"], "with the connection lost the open one stays, alone");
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
    await click(elements(root).find((e) => e.localName === "button"));
    await draw(<Asks root={WS} />);
    assert.equal(root.textContent, "closed");
  });
});

test("on the open Waiting screen entries keep their order, one that's settled goes, and a new one comes last", async () => {
  const at = (id: string, minutes: number) => task(id, asks({ created: new Date(NOW - minutes * 60_000).toISOString() }));
  const railWith = (...tasks: TaskEntry[]) => railOf(doc(...tasks));
  const view = (rail: Rail) => <WaitingScreen rail={rail} onSelect={noop} now={NOW} />;
  const names = (root: FakeElement) => byClass(root, "home-tree-heading").map((e) => text(e, "home-name")[0]);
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
