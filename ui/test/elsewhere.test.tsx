// Covers a session stopped on a question that waits on somebody other than the
// person (waits.ts, needsPoll.ts, waitingCount.ts): the row, the conversation's list
// and Overview name the session it waits on, and never say Waiting on you, with
// the wait armed and with nothing armed. A question nobody can say whom it waits
// on says so, one koto lists as settled waits on nobody, and neither the count,
// the Waiting cards nor the notifications ever hold either. The answers go
// through the page's own reader, so they're what bunki-core sends.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import type { NeedsResult } from "../src/api";
import { Conversation } from "../src/Conversation";
import { groupsOf } from "../src/groups";
import type { NeedsByTop, Rail } from "../src/lineage";
import { NEEDS_CYCLE_MS, NeedsPoller, treeRead } from "../src/needsPoll";
import { notifyBatch } from "../src/notify";
import { Overview } from "../src/Overview";
import { STUCK_ADVICE } from "../src/rowSentences";
import { TaskList } from "../src/TaskList";
import type { Elsewhere, Need, Needs, TaskEntry, TaskList as TaskListDoc, WaitDoc, WaitItem } from "../src/types";
import { cardsOf } from "../src/waitingCount";
import { LINE_MAX, sessionWaits, STALE_TITLE, type ModeRead, type SessionWait, type WaitRead } from "../src/waits";
import { answered } from "./answered";
import { railFor } from "./railfor";

const NOW = Date.parse("2026-12-17T10:00:00Z");
const PORT = "a1b2c3d4-0000-4000-8000-000000000001";
const COLOUR = "a1b2c3d4-0000-4000-8000-000000000002";
const RUN = "koto-name-of-a-run";

function task(id: string, name: string, minute: number, extra: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name, created: new Date(NOW - minute * 60_000).toISOString(), agent: "claude", workspace_root: "/ws", mark: "your_turn", ...extra };
}

// asker is the session whose wait each test sets, and keeper the listed session
// its question goes to. reader only raises a question of its own.
const list: TaskListDoc = {
  schema: "bunki.task-list/v1",
  mode: "listing",
  problems: [],
  tasks: [task("asker", "write-guide", 1), task("keeper", "port-keeper", 2, { mark: "working" }), task("reader", "read-logs", 3, { mark: "working" })],
};

const toKeeper: Elsewhere["waiting_on"] = { kind: "session", name: "anchor-keeper", task_id: "keeper" };

function mine(identity: string, text: string, by = "asker"): Need {
  return { identity, need_kind: "ask", text, shortened: false, notify_text: text, choices: [], age_seconds: 60, raised_by: { name: `anchor-${by}`, task_id: by } };
}

// typed is a question raised with a kind, the only ones that have choices.
function typed(need: Need): Need {
  return { ...need, choices: [{ label: "Green", label_shortened: false, meaning: "", meaning_shortened: false }] };
}

function answer(id: string, over: Partial<Needs> = {}): NeedsResult {
  return { ok: true, value: { schema: "bunki.needs/v1", task_id: id, status: "ok", needs: [], unread: false, ...over } };
}

// needsOf reads what bunki-core answered for asker's tree, and nothing for the others.
function needsOf(over: Partial<Needs>): NeedsByTop {
  return new Map([
    ["asker", treeRead("asker", answer("asker", over))],
    ["keeper", treeRead("keeper", answer("keeper"))],
    ["reader", treeRead("reader", answer("reader"))],
  ]);
}

const elsewhere = (waiting_on: Elsewhere["waiting_on"], identity = PORT): Partial<Needs> => ({ elsewhere: [{ identity, waiting_on }] });

const asks = (...needs: string[]): WaitItem => ({ kind: "need", needs, met: false });

type State = "armed" | "ended" | "no signal" | "all met";
const STATES: readonly State[] = ["armed", "ended", "no signal", "all met"];

// open are the questions koto's wait lists as open.
function waitOf(items: WaitItem[], state: State, open: readonly string[]): Exclude<WaitRead, { state: "failed" }> {
  const doc: WaitDoc = {
    status: "ok",
    armed: state === "armed",
    reason: { armed: "koto", ended: "none-declared", "no signal": "no-signal", "all met": "all-met" }[state],
    session: "anchor-asker",
    wait: { recorded_at: "2026-12-17T09:55:00Z", activity_hook: "seen", items, ended_at: state === "ended" ? "2026-12-17T09:58:00Z" : null },
    needs: open.map((identity) => ({ identity, need_kind: "ask", blocking: true })),
  };
  return { state: "read", doc, at: NOW };
}

interface Drawn {
  wait: SessionWait;
  rail: Rail;
  // row is the row's description, which its card shows with shorter times, header the list at the conversation's end, or, for a
  // wait whose one thing is said under the header alone, that line, overview the session's entry on Overview.
  row: string;
  header: string[];
  overview: string;
  all: string;
}

function plain(html: string): string {
  return html.replace(/<[^>]*>/g, " ").replace(/&#x27;/g, "'").replace(/&quot;/g, '"').replace(/&amp;/g, "&").replace(/\s+/g, " ");
}

// drawn is the page's three places for asker, its wait being of items.
function drawn(items: WaitItem[], over: Partial<Needs>, state: State = "armed", interactive = false, keeper = "port-keeper", stale = false, open: readonly string[] = []): Drawn {
  const needs = needsOf(over);
  const read = waitOf(items, state, open);
  const reads = new Map<string, WaitRead>([["asker", stale ? { state: "failed", last: read } : read]]);
  const modes = new Map<string, ModeRead>([["asker", { state: "read", doc: { status: interactive ? "interactive" : "not_interactive" } }]]);
  const names = new Map(list.tasks.map((t) => [t.id, t.id === "keeper" ? keeper : t.name]));
  const waits = sessionWaits(list.tasks, reads, { needs, names, now: NOW, timeZone: "UTC" }, modes);
  const rail = railFor(list, { lineage: answered(list), needs, waits, reads, now: NOW });
  const wait = rail.waits?.get("asker");
  assert.ok(wait !== undefined);
  const rows = renderToStaticMarkup(<TaskList list={list} rail={rail} waits={rail.waits} selected={null} failed={false} onSelect={() => {}} now={NOW} />);
  const head = renderToStaticMarkup(<Conversation name="write-guide" mark="your_turn" wait={wait} conversation={null} state="loading" />);
  const home = renderToStaticMarkup(<Overview list={list} rail={rail} groups={groupsOf(rail)} untold={new Set()} onSelect={() => {}} now={NOW} />);
  const button = [...rows.matchAll(/<button[^>]*class="task[ "].*?<\/button>/g)].map((m) => m[0]).find((b) => b.includes("write-guide"));
  const said = / aria-description="([^"]*)"/.exec(button ?? "")?.[1];
  assert.ok(said !== undefined, "the row has a description");
  const listed = /<ul class="conversation-wait-items[^"]*"[^>]*>.*?<\/ul>/.exec(head)?.[0];
  // When it was recorded follows the line only where the line says all of the wait.
  const alone = /<p class="conversation-wait(?: stale)?"[^>]*>([^<]*)<\/p><p class="conversation-wait-recorded/.exec(head)?.[1];
  assert.ok(listed === undefined || alone === undefined, "the wait is said in one place");
  const entry = [...home.matchAll(/<button[^>]*class="[^"]*overview-entry[^"]*"[^>]*>.*?<\/button>/g)].map((m) => plain(m[0])).find((t) => t.includes("write-guide"));
  assert.ok(entry !== undefined, "Overview has an entry");
  return {
    wait,
    rail,
    row: plain(said),
    header: alone !== undefined ? [plain(alone)] : [...(listed ?? "").matchAll(/<li[^>]*>([^<]*)<\/li>/g)].map((m) => plain(m[1] ?? "")).slice(0, -1),
    overview: entry,
    all: [rows, head, home].map((h) => plain(h.replace(/ (?:title|aria-label|aria-description)="([^"]*)"/g, ">$1<i "))).join(" "),
  };
}

// uncounted says nothing of asker's reached the count, the Waiting cards or the
// notifications.
function uncounted({ rail }: Drawn, why: string): void {
  assert.deepEqual(rail.waiting.ids, [], `${why}: nobody is counted`);
  assert.equal(rail.waiting.text, "", `${why}: no number`);
  assert.deepEqual(cardsOf(rail.band.trees), [], `${why}: no card`);
  assert.deepEqual(notifyBatch(rail.band).needs, [], `${why}: no notification`);
}

test("the row of a session armed on a question to another session names that session", () => {
  const page = drawn([asks(PORT)], elsewhere(toKeeper));
  assert.match(page.row, /^Goes on by itself when port-keeper answers\./);
  assert.equal(page.wait.line, "Waiting on port-keeper");
  assert.equal(page.wait.mark, "wait", "Will resume: the answer wakes it");
  assert.doesNotMatch(page.row, /Can't tell/);
});

test("the conversation's list names the session a question waits on", () => {
  assert.deepEqual(drawn([asks(PORT)], elsewhere(toKeeper)).header, ["Waiting on port-keeper"]);
  const checks: WaitItem = { kind: "checks", checks: ["build"], met: false };
  assert.deepEqual([...drawn([asks(PORT), checks], elsewhere(toKeeper)).header].sort(), ["Waiting on checks: build", "Waiting on port-keeper"], "beside something else too");
});

test("the row of a session that stopped with nothing armed names the session its question waits on", () => {
  const page = drawn([asks(PORT)], elsewhere(toKeeper), "no signal");
  assert.match(page.row, /^Waiting on port-keeper, but nothing will wake it\. Write to it to get it going\. /);
  assert.equal(page.wait.mark, "unarmed");
});

test("the row of a session that stopped with nothing armed says so of an addressee that isn't listed", () => {
  const page = drawn([asks(PORT)], elsewhere({ kind: "session", name: RUN }), "no signal");
  assert.match(page.row, /^Waiting on another session, but nothing will wake it\. Write to it to get it going\. /);
});

test("the row's sentence of a Stuck session counts what else it waits for, and stays when the latest read failed", () => {
  const more = drawn([asks(PORT), { kind: "checks", checks: ["build"], met: false }], elsewhere(toKeeper), "no signal");
  assert.match(more.row, /^Waiting on port-keeper \+1 more, but nothing will wake it\. Write to it to get it going\. /);
  const stale = drawn([asks(PORT)], elsewhere(toKeeper), "no signal", false, "port-keeper", true);
  assert.ok(stale.row.startsWith(`Waiting on port-keeper, but nothing will wake it. Write to it to get it going. ${STALE_TITLE}. `), stale.row);
});

test("the row of a session that stopped with nothing armed says when nobody can say whom its question waits on", () => {
  assert.match(drawn([asks(PORT)], {}, "no signal").row, /^Can't tell whom it waits on, but nothing will wake it\. Write to it to get it going\. /);
});

test("every other session that stopped with nothing armed keeps the one sentence", () => {
  const checks: WaitItem = { kind: "checks", checks: ["build"], met: false };
  // A session that asked the person itself reads Waiting on you, never Stuck, so
  // the person's question that leads here is one keeper asked.
  const keepers = { needs: [mine(COLOUR, "Pick a colour", "keeper")] };
  const cases: [string, WaitItem[], Partial<Needs>, State][] = [
    ["the person's question leads", [asks(COLOUR)], keepers, "no signal"],
    ["it leads one for another session", [asks(PORT), asks(COLOUR)], { ...elsewhere(toKeeper), ...keepers }, "no signal"],
    ["checks lead", [checks], elsewhere(toKeeper), "no signal"],
    ["its question is settled", [asks(PORT)], { settled: [PORT] }, "no signal"],
    ["its wait ended", [asks(PORT)], elsewhere(toKeeper), "ended"],
    ["all it waited for is there", [asks(PORT)], elsewhere(toKeeper), "all met"],
  ];
  for (const [why, items, over, state] of cases) {
    const page = drawn(items, over, state);
    assert.equal(page.wait.mark, "unarmed", why);
    assert.ok(page.row.startsWith(`${STUCK_ADVICE} `), `${why}: ${page.row}`);
  }
});

test("a long session name stands whole in the row's sentence, though the header's line is cut", () => {
  const long = `port keeper for ${"every harbor and ".repeat(12)}the last one`;
  const { wait, row } = drawn([asks(PORT)], elsewhere(toKeeper), "no signal", false, long);
  assert.ok(row.startsWith(`Waiting on ${long}, but nothing will wake it. `), row);
  assert.equal([...(wait.line ?? "")].length, LINE_MAX);
});

test("Overview says what a session with a question to another session goes on after", () => {
  assert.match(drawn([asks(PORT)], elsewhere(toKeeper)).overview, /Goes on by itself when port-keeper answers\./);
});

test("a question to another session never reads Waiting on you, in any state, and is never counted", () => {
  for (const state of STATES) {
    for (const interactive of [true, false]) {
      const why = `${state}, ${interactive ? "interactive" : "not interactive"}`;
      const page = drawn([asks(PORT)], elsewhere(toKeeper), state, interactive);
      assert.doesNotMatch(page.all, /Waiting on you/, why);
      assert.deepEqual(page.header, ["Waiting on port-keeper"], why);
      uncounted(page, why);
    }
  }
});

test("an addressee that isn't listed is another session, another person is named as such, and koto's name shows for neither", () => {
  const cases: [Elsewhere["waiting_on"], string, string][] = [
    [{ kind: "session", name: RUN }, "Waiting on another session", "when another session answers"],
    [{ kind: "session", name: RUN, task_id: "gone" }, "Waiting on another session", "when another session answers"],
    [{ kind: "person", name: RUN }, "Waiting on another person", "when another person answers"],
  ];
  for (const [to, words, after] of cases) {
    const page = drawn([asks(PORT)], elsewhere(to));
    assert.deepEqual(page.header, [words]);
    assert.ok(page.row.includes(after), page.row);
    assert.ok(page.overview.includes(after), page.overview);
    assert.doesNotMatch(page.all, new RegExp(`${RUN}|Waiting on you`));
    uncounted(page, words);
  }
});

test("one item with questions to several others counts them, each once", () => {
  const to = (...all: Elsewhere["waiting_on"][]) => ({ elsewhere: all.map((waiting_on, i) => ({ identity: [PORT, COLOUR][i] ?? "", waiting_on })) });
  const words = (over: Partial<Needs>) => drawn([asks(PORT, COLOUR)], over).header;
  assert.deepEqual(words(to(toKeeper, toKeeper)), ["Waiting on port-keeper"]);
  assert.deepEqual(words(to(toKeeper, { kind: "session", name: RUN })), ["Waiting on 2 sessions"]);
  assert.deepEqual(words(to(toKeeper, { kind: "person", name: RUN })), ["Waiting on 2 others"]);
  const after = (over: Partial<Needs>) => drawn([asks(PORT, COLOUR)], over).wait.sentence;
  assert.equal(after(to(toKeeper, { kind: "session", name: RUN })), "Goes on by itself when 2 sessions answer.");
  assert.equal(after(to(toKeeper, { kind: "person", name: RUN })), "Goes on by itself when 2 others answer.");
});

test("one item with a question to the person and one to another session is the person's", () => {
  for (const item of [asks(PORT, COLOUR), asks(COLOUR, PORT)]) {
    const page = drawn([item], { ...elsewhere(toKeeper), needs: [mine(COLOUR, "Pick a colour")] });
    assert.deepEqual(page.header, ["Waiting on you: Ask Pick a colour"]);
    assert.deepEqual(page.rail.waiting.ids, ["asker"]);
  }
});

test("once the person's question in an item is settled, the other session it names is all the page says", () => {
  const both = { ...elsewhere(toKeeper), needs: [typed(mine(COLOUR, "Pick a colour", "reader"))] };
  const settled = { ...elsewhere(toKeeper), settled: [COLOUR] };
  // What koto's wait lists as open. It has the question for port-keeper only when
  // that one was the person's first and was handed on.
  for (const open of [[COLOUR], [COLOUR, PORT], [], [PORT]]) {
    for (const state of ["armed", "no signal"] as const) {
      const why = `${state}, ${open.length} listed as open`;
      const before = drawn([asks(COLOUR, PORT)], both, state, false, "port-keeper", false, open);
      assert.deepEqual(before.rail.waiting.ids, ["reader"], `${why}: the one that asked is counted`);
      if (open.includes(COLOUR)) {
        assert.deepEqual(before.header, state === "armed" ? [] : ["Waiting on you: Ask Pick a colour"], `${why}: an armed one has its line alone`);
        assert.equal(before.wait.line, state === "armed" ? "Waiting on your answer to read-logs" : "Waiting on you: Ask Pick a colour, but nothing will wake it", why);
      } else {
        // The needs answer still has the person's question, and koto's wait no longer does.
        assert.deepEqual(before.header, ["Waiting on port-keeper"], why);
        assert.equal(before.wait.line, state === "armed" ? "Waiting on port-keeper" : "Waiting on port-keeper, but nothing will wake it", why);
        assert.ok(before.row.startsWith(state === "armed" ? "Goes on by itself when port-keeper answers. " : "Waiting on port-keeper, but nothing will wake it. "), before.row);
      }

      // The needs answer is the newer one: the wait may still list the person's as open.
      const after = drawn([asks(COLOUR, PORT)], settled, state, false, "port-keeper", false, open);
      assert.equal(after.wait.line, state === "armed" ? "Waiting on port-keeper" : "Waiting on port-keeper, but nothing will wake it", why);
      assert.ok(after.row.startsWith(state === "armed" ? "Goes on by itself when port-keeper answers. " : "Waiting on port-keeper, but nothing will wake it. "), after.row);
      assert.deepEqual(after.header, ["Waiting on port-keeper"], why);
      assert.doesNotMatch(after.all, /Waiting on you/, why);
      uncounted(after, why);
    }
  }
});

test("a person's question koto's wait doesn't list is still counted at the session that raised it", () => {
  // koto lists only questions raised with a kind, so one without choices can still be
  // open. One with choices is answered, and counts until the needs answer says so.
  const colour = mine(COLOUR, "Pick a colour");
  for (const [asked, items] of [[colour, ["Waiting on you: Ask Pick a colour"]], [typed(colour), ["Waiting on port-keeper"]]] as const) {
    for (const state of ["armed", "no signal"] as const) {
      for (const open of [[], [PORT]]) {
        const why = `${state}, ${asked.choices.length} choices, ${open.length} listed as open`;
        const page = drawn([asks(COLOUR, PORT)], { ...elsewhere(toKeeper), needs: [asked] }, state, false, "port-keeper", false, open);
        assert.deepEqual(page.rail.waiting.ids, ["asker"], why);
        assert.equal(page.wait.mark, "waiting", why);
        assert.equal(page.wait.line, "Waiting on you: Ask Pick a colour", why);
        assert.match(page.row, /^Asks you a question\./, why);
        assert.deepEqual(page.header, items, why);
      }
    }
  }
});

test("the person's answered question alone in an item keeps its words until the needs answer drops it", () => {
  const page = drawn([asks(COLOUR)], { needs: [typed(mine(COLOUR, "Pick a colour"))] });
  assert.deepEqual(page.header, ["Waiting on you: Ask Pick a colour"]);
  assert.deepEqual(page.rail.waiting.ids, ["asker"]);
});

test("a question to another session leads one nobody can say the addressee of", () => {
  for (const items of [[asks(PORT), asks(COLOUR)], [asks(COLOUR), asks(PORT)]]) {
    const page = drawn(items, elsewhere(toKeeper));
    assert.match(page.row, /Waiting on port-keeper \+1 more/);
    assert.deepEqual(page.header, ["Waiting on port-keeper", "Can't tell whom it waits on"]);
    uncounted(page, "neither is the person's");
  }
});

test("a question no answer says the addressee of can't be told, and never reads Waiting on you", () => {
  const cases: [string, Partial<Needs>][] = [
    ["the last answer doesn't have it yet", {}],
    ["bunki-core can't tell its addressee", elsewhere({ kind: "unknown" })],
    ["a kind the page doesn't know", elsewhere({ kind: "team" } as unknown as Elsewhere["waiting_on"])],
    ["an addressee that's missing", { elsewhere: [{ identity: PORT }] } as unknown as Partial<Needs>],
    ["members that aren't lists", { elsewhere: "x", settled: {} } as unknown as Partial<Needs>],
    ["a koto whose answer can't be read", { status: "unreadable" } as unknown as Partial<Needs>],
    ["a koto to update", { status: "update_koto" }],
  ];
  for (const [why, over] of cases) {
    const armed = drawn([asks(PORT)], over);
    assert.match(armed.row, /Can't tell what it waits for/, why);
    assert.deepEqual(armed.header, ["Can't tell whom it waits on"], why);
    assert.doesNotMatch(armed.all, /Waiting on you/, why);
    const stopped = drawn([asks(PORT)], over, "no signal");
    assert.match(stopped.row, /Can't tell whom it waits on, but nothing will wake it/, why);
    assert.doesNotMatch(stopped.all, /Waiting on you/, why);
    for (const { rail } of [armed, stopped]) {
      assert.deepEqual(rail.waiting.ids, [], why);
      assert.deepEqual(cardsOf(rail.band.trees), [], why);
      assert.deepEqual(notifyBatch(rail.band).needs, [], why);
    }
  }
});

test("a question koto calls answered is done, whether or not an answer still names it", () => {
  const done: WaitItem = { kind: "need", needs: [PORT], met: true };
  assert.deepEqual(drawn([done], {}, "all met").header, ["Question (done)"]);
  assert.deepEqual(drawn([done], elsewhere(toKeeper), "all met").header, ["Waiting on port-keeper (done)"]);
});

test("a settled question waits on nobody: it's done in the conversation's list, and leads no line", () => {
  const settled = { settled: [PORT] };
  for (const state of STATES) {
    const page = drawn([asks(PORT)], settled, state);
    assert.deepEqual(page.header, ["Question (done)"], state);
    assert.doesNotMatch(page.all, /Waiting on you|whom it waits on/, state);
    uncounted(page, state);
  }
  assert.match(drawn([asks(PORT)], settled).row, /Can't tell what it waits for/);
  assert.equal(drawn([asks(PORT)], settled, "no signal").wait.line, "Its wait is over, but nothing woke it");
  const more = drawn([asks(PORT), { kind: "checks", checks: ["build"], met: false }], settled);
  assert.equal(more.wait.line, "Waiting on checks: build", "nor does it count as more");
  assert.match(more.row, /^Goes on by itself when the checks finish\./);
  assert.deepEqual(more.header, ["Waiting on checks: build", "Question (done)"], "it's listed after what still holds the wait");
});

test("with one question to the person and one to another session, only the first reads Waiting on you", () => {
  for (const items of [[asks(PORT), asks(COLOUR)], [asks(COLOUR), asks(PORT)]]) {
    const page = drawn(items, { ...elsewhere(toKeeper), needs: [mine(COLOUR, "Pick a colour")] });
    assert.equal(page.wait.line, "Waiting on you: Ask Pick a colour +1 more", "the person's leads, whatever koto's order");
    assert.match(page.row, /^Asks you a question\./);
    assert.deepEqual(page.header, ["Waiting on you: Ask Pick a colour", "Waiting on port-keeper"], "and in the conversation's list");
    assert.deepEqual(page.rail.waiting.ids, ["asker"]);
    assert.equal(cardsOf(page.rail.band.trees).flatMap((c) => c.items).length, 1, "one card, for the person's");
    assert.deepEqual(notifyBatch(page.rail.band).needs.map((n) => n.identity), [COLOUR], "one notification, for the person's");
  }
});

test("a session that waits on the person's answer to another's question still says so beside one for somebody else", () => {
  const page = drawn([asks(PORT), asks(COLOUR)], { ...elsewhere(toKeeper), needs: [mine(COLOUR, "Pick a colour", "keeper")] });
  assert.equal(page.wait.line, "Waiting on your answer to port-keeper");
  assert.match(page.row, /^Goes on by itself when port-keeper has your answer\./);
  assert.deepEqual(page.rail.waiting.ids, ["keeper"]);
});

test("a question passed up to the person, and one that comes back, changes its words and the count at the next read", async () => {
  const timers = new Map<number, () => void>();
  let next = 0;
  let now = NOW;
  const clock = {
    set: (fn: () => void) => (timers.set(++next, fn), next),
    clear: (handle: unknown) => void timers.delete(handle as number),
    time: () => now,
  };
  const flush = async () => {
    for (let i = 0; i < 5; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  };
  let core: Partial<Needs> = {};
  let last: NeedsByTop = new Map();
  const poller = new NeedsPoller(async (id) => answer(id, core), (a) => (last = a), undefined, clock);
  const read = async (over: Partial<Needs>) => {
    core = over;
    now += NEEDS_CYCLE_MS;
    const due = [...timers.values()];
    timers.clear();
    due.forEach((fn) => fn());
    await flush();
    const got = last.get("asker");
    assert.ok(got?.state === "ok");
    return got;
  };
  poller.start();
  poller.setTops(["asker"]);
  await flush();
  const words = () => {
    const got = last.get("asker");
    assert.ok(got?.state === "ok");
    const { needs, elsewhere: others, settled } = got;
    const page = drawn([asks(PORT)], { needs, elsewhere: others ?? [], settled: settled ?? [] });
    return [page.header[0], page.rail.waiting.ids.length];
  };
  const forKeeper = elsewhere(toKeeper);
  const forMe = { needs: [mine(PORT, "Pick a port")] };
  await read(forKeeper);
  assert.deepEqual(words(), ["Waiting on port-keeper", 0]);
  await read(forMe);
  assert.deepEqual(words(), ["Waiting on you: Ask Pick a port", 1]);
  await read(forKeeper);
  assert.deepEqual(words(), ["Waiting on port-keeper", 0]);

  // A partial answer keeps what it leaves out, and moves what it names.
  await read(forMe);
  assert.equal((await read({ unread: true })).needs[0]?.unchecked, true, "one that's merely missing stays, unchecked");
  assert.deepEqual(words(), ["Waiting on you: Ask Pick a port", 1]);
  await read({ ...forKeeper, unread: true });
  assert.deepEqual(words(), ["Waiting on port-keeper", 0], "one it names for another session is taken out");
  await read({ unread: true });
  assert.deepEqual(words(), ["Waiting on port-keeper", 0], "and stays that session's while it's missing");
  const moved = await read({ ...forMe, unread: true });
  assert.deepEqual([moved.needs.length, moved.elsewhere], [1, undefined], "back to the person, it's nobody else's");
  await read({ settled: [PORT], unread: true });
  assert.deepEqual(words(), ["Question (done)", 0], "one it lists as settled is taken out");
  await read({ unread: true });
  assert.deepEqual(words(), ["Question (done)", 0]);
  await read({});
  assert.deepEqual(words(), ["Can't tell whom it waits on", 0], "a whole answer keeps nothing");
  poller.stop();
});
