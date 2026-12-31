// The Overview screen on its own (Overview.tsx): what it says above the groups,
// what an entry shows, and that nothing it draws later moves an entry. How it
// behaves inside the page, under the guard for buttons that move and through a
// lost connection, is in overviewpage.test.tsx.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act, type ComponentProps } from "react";
import type { Fetch } from "../src/api";
import { groupHeadings, groupsOf, useGroups } from "../src/groups";
import { NOTIFICATIONS_OFF } from "../src/notify";
import { childrenLine, CLOSING_TICKS, countsLine, LOADING_SESSIONS, NEW_SESSION, NO_SESSIONS, Overview, secondLine } from "../src/Overview";
import type { LineageByRoot } from "../src/lineage";
import { TREE_UNREADABLE } from "../src/SessionTree";
import { HELD_UNREADABLE, LOST, REQUESTS_IN_TERMINAL, TaskList as SessionList } from "../src/TaskList";
import type { Need, TaskEntry, TaskList } from "../src/types";
import { LIST_MAY_LACK } from "../src/waitingCount";
import { sessionWaits, STUCK_SENTENCE, type SessionWait } from "../src/waits";
import { elements, FakeEvent, installDom } from "./dom";
import { allNeedsRead, answeredRail, railFor } from "./railfor";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const WS = "/work/ws";
const NOW = Date.parse("2026-11-30T12:30:00Z");

function task(id: string, minute: number, over: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: `2026-11-30T10:${String(minute).padStart(2, "0")}:00Z`, agent: "claude", workspace_root: WS, mark: "working", ...over };
}

function doc(tasks: TaskEntry[], over: Partial<TaskList> = {}): TaskList {
  return { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks, ...over };
}

type Shown = Partial<ComponentProps<typeof Overview>>;

// draw renders Overview into a page of its own. The answer's draw() renders it
// again with other props.
async function draw(t: TestContext, props: Shown) {
  const at = dom.document.createElement("div");
  dom.document.body.appendChild(at);
  const root = createRoot(at as unknown as Element);
  let last: Shown = props;
  const again = async (next: Shown = {}) => {
    last = { ...last, ...next };
    const list = last.list ?? null;
    const rail = last.rail ?? answeredRail(list);
    await act(async () => root.render(<Overview list={list} rail={rail} groups={groupsOf(rail)} untold={new Set()} onSelect={() => {}} now={NOW} {...last} />));
  };
  await again();
  t.after(async () => {
    await act(async () => root.unmount());
    at.remove();
  });
  const all = (tag: string, className?: string) => elements(at).filter((e) => e.localName === tag && (className === undefined || (e.getAttribute("class") ?? "").split(" ").includes(className)));
  return { at, draw: again, all, lead: () => all("p", "overview-lead")[0]?.textContent, entries: () => all("button", "overview-entry") };
}

test("Overview draws a heading for each group that has a session, then its entries", async (t) => {
  const page = await draw(t, { list: doc([task("one", 1), task("two", 2, { mark: "your_turn" }), task("three", 3, { mark: "not_running" })]) });
  assert.deepEqual(
    elements(page.at).filter((e) => e.localName === "h3" || e.localName === "button").map((e) => (e.localName === "h3" ? e.textContent : (e.getAttribute("data-settles") ?? ""))),
    ["In progress", "overview:one", "Replied", "overview:two", "Not running", "overview:three"],
  );
  assert.equal(page.lead(), "1 working, 0 waiting on you.");
});

test("an entry is its state's shape, its name and its state's word, its age in the title, and pressing it opens the session", async (t) => {
  const opened: string[] = [];
  const page = await draw(t, { list: doc([task("one", 0)]), onSelect: (id) => opened.push(id) });
  const [entry] = page.entries();
  assert.ok(entry !== undefined);
  assert.equal(entry.textContent.replace(/\s+/g, " ").trim(), "one Working.", "a sentence, as the other lines are");
  assert.equal(page.all("span", "overview-name")[0]?.getAttribute("title"), "one, started 2 h ago");
  assert.equal(elements(entry).filter((e) => e.localName === "svg").length, 1);
  await act(async () => {
    entry.dispatchEvent(new FakeEvent("click"));
  });
  assert.deepEqual(opened, ["one"]);
});

test("a session that waits on the person shows no question, card or answer", async (t) => {
  const asked: string[] = [];
  const fetchFn: Fetch = async (input) => {
    asked.push(input);
    return new Response("{}", { status: 404 });
  };
  const list = doc([task("asks", 1, { mark: "waiting", wait: { kind: "permission", card: true } })]);
  const page = await draw(t, { list, fetchFn });
  assert.equal(page.all("h3")[0]?.textContent, "Waiting on you");
  assert.equal(page.all("button").length, 1, "the entry is the only button");
  assert.deepEqual(asked, [], "its conversation isn't read");
  assert.equal(page.lead(), "0 working, 1 waiting on you.");
});

test("a session that works and asked something is in the second number alone, as its entry reads", async (t) => {
  const need: Need = { identity: "q-asks", need_kind: "ask", text: "Which?", shortened: false, notify_text: "Which?", choices: [], age_seconds: 60, raised_by: { name: "anchor-asks", task_id: "asks" } };
  const list = doc([task("asks", 1), task("works", 2)]);
  const needs = new Map([...allNeedsRead(list.tasks), ["asks", { state: "ok" as const, needs: [need], unread: false, familyUnread: false }]]);
  const waits = sessionWaits(list.tasks, new Map(), { needs, names: new Map(), now: NOW });
  const page = await draw(t, { list, rail: answeredRail(list, { needs, waits }) });
  assert.deepEqual(page.all("span", "overview-line").map((w) => w.textContent), ["Asks you a question.", "Working."]);
  assert.equal(page.lead(), "1 working, 1 waiting on you.");
});

test("what's wrong with the list stands above the groups, with the line that notifications are off", async (t) => {
  const list = doc([task("one", 1)], { problems: [{ subject: "niwa", error: "timed out" }], held_unreadable: true, requests_in_terminal: true });
  const rail = railFor(list, { lineage: new Map([[WS, { state: "unreadable" }]]) });
  const page = await draw(t, { list, rail, notificationsOff: true });
  assert.deepEqual(page.all("p", "problem").map((p) => p.textContent), ["niwa: timed out", TREE_UNREADABLE, HELD_UNREADABLE, REQUESTS_IN_TERMINAL, NOTIFICATIONS_OFF]);
  const order = elements(page.at);
  const last = page.all("p", "problem").at(-1);
  const first = page.all("h3")[0];
  assert.ok(last !== undefined && first !== undefined);
  assert.ok(order.indexOf(last) < order.indexOf(first));
  assert.equal(page.lead(), `1 working, 0+ waiting on you. ${LIST_MAY_LACK}`);
});

test("a workspace with no sessions says so and offers a new one, and a short list never says it", async (t) => {
  let opened = 0;
  const page = await draw(t, { list: doc([]), onNew: () => opened++ });
  assert.equal(page.lead(), NO_SESSIONS);
  const [button] = page.all("button");
  assert.equal(button?.textContent, NEW_SESSION);
  await act(async () => {
    button?.dispatchEvent(new FakeEvent("click"));
  });
  assert.equal(opened, 1);
  const short = doc([], { problems: [{ subject: "niwa", error: "timed out" }] });
  await page.draw({ list: short });
  assert.equal(page.lead(), countsLine(0, "0+", [LIST_MAY_LACK]));
  assert.equal(page.all("button").length, 0, "nor offers a new session as if there were none");
  await page.draw({ list: doc([task("one", 1)]) });
  assert.equal(page.all("button").some((b) => b.textContent === NEW_SESSION), false);
});

test("before the first list it says the sessions are being read", async (t) => {
  const page = await draw(t, { list: null });
  assert.equal(page.lead(), LOADING_SESSIONS);
  assert.equal(page.all("button").length, 0);
  await page.draw({ rail: answeredRail(null, { lost: true }) });
  assert.equal(page.lead(), LOST, "with the connection lost before the first list, that");
});

test("with the connection lost each entry reads Can't tell under the heading it had, and the counts give way to the lost line", async (t) => {
  const list = doc([task("one", 1), task("two", 2, { mark: "your_turn" })]);
  const before = groupsOf(answeredRail(list));
  const rail = answeredRail(list, { lost: true });
  const page = await draw(t, { list, rail, groups: groupsOf(rail, before) });
  assert.deepEqual(page.all("h3").map((h) => h.textContent), ["In progress", "Replied"]);
  assert.deepEqual(page.all("span", "overview-line").map((w) => w.textContent), ["Can't tell", "Can't tell"]);
  assert.equal(page.lead(), LOST);
});

test("a reply's closing message takes its word's place, in the same entry, and is read again only every few refreshes", async (t) => {
  let reads = 0;
  let says = "First line.\n\nShall I go on?";
  const fetchFn: Fetch = async () => {
    reads++;
    return new Response(JSON.stringify({ schema: "bunki.conversation/v1", task: { id: "two", name: "two" }, status: "ok", items: [{ kind: "closing", text: says }] }), { status: 200, headers: { "Content-Type": "application/json" } });
  };
  const list = doc([task("one", 1), task("two", 2, { mark: "your_turn" })]);
  const settle = () => act(async () => new Promise<void>((resolve) => setTimeout(resolve, 20)));
  const page = await draw(t, { list });
  const entry = page.entries()[1];
  const line = page.all("span", "overview-line")[1];
  assert.equal(line?.textContent, "", "the line is there before the message is");
  assert.equal(entry?.textContent.replace(/\s+/g, " ").trim(), "Replied two");
  await page.draw({ fetchFn });
  await settle();
  assert.ok(page.entries()[1] === entry, "the entry is the same element");
  assert.ok(page.all("span", "overview-line")[1] === line, "and so is its second line");
  assert.equal(line?.textContent, "Shall I go on?");
  assert.equal(line?.getAttribute("title"), "Shall I go on?", "a cut line has all of it there");
  assert.equal(entry?.textContent.replace(/\s+/g, " ").trim(), "Replied two Shall I go on?", "a screen reader still hears the state");
  assert.equal(reads, 1);
  says = "Done.";
  for (let tick = 1; tick < CLOSING_TICKS; tick++) {
    await page.draw({ tick });
    await settle();
  }
  assert.equal(reads, 1);
  await page.draw({ tick: CLOSING_TICKS });
  await settle();
  assert.equal(line?.textContent, "Done.");
  assert.equal(reads, 2);
  const rail = answeredRail(list, { lost: true });
  await page.draw({ rail, groups: groupsOf(rail, groupsOf(answeredRail(list))), tick: 2 * CLOSING_TICKS });
  await settle();
  assert.equal(reads, 2, "nothing is read while the connection is lost");
});

test("a session that comes into Replied has its message read at once, and the others' aren't read again for it", async (t) => {
  const asked: string[] = [];
  const failing = new Set(["fails"]);
  const fetchFn: Fetch = async (input) => {
    const id = /tasks\/([^/]+)\/conversation/.exec(input)?.[1] ?? "";
    asked.push(id);
    if (failing.has(id)) {
      return new Response("{}", { status: 503 });
    }
    return new Response(JSON.stringify({ schema: "bunki.conversation/v1", task: { id, name: id }, status: "ok", items: [{ kind: "closing", text: `${id} is done.` }] }), { status: 200, headers: { "Content-Type": "application/json" } });
  };
  const settle = () => act(async () => new Promise<void>((resolve) => setTimeout(resolve, 30)));
  const tasks = (...working: string[]) => doc(["one", "two", "fails", "late"].map((id, i) => task(id, i, { mark: working.includes(id) ? "working" : "your_turn" })));
  const page = await draw(t, { list: tasks("late"), fetchFn });
  await settle();
  assert.deepEqual([...asked].sort(), ["fails", "one", "two"]);
  asked.length = 0;
  await page.draw({ list: tasks(), tick: 1 });
  await settle();
  assert.deepEqual([...asked].sort(), ["fails", "late"], "the new one, and the one that never had an answer");
  assert.ok(page.all("span", "overview-line").some((l) => l.textContent === "late is done."));
  asked.length = 0;
  await page.draw({ list: tasks("two"), tick: 2 });
  await settle();
  assert.ok(!asked.includes("one") && !asked.includes("late"), "one that leaves has none of the others read again");
  failing.clear();
  asked.length = 0;
  await page.draw({ tick: CLOSING_TICKS });
  await settle();
  assert.deepEqual([...asked].sort(), ["fails", "late", "one"], "all of them on the pace");
});

test("a read that fails each time, with a refresh during every read, doesn't hold back the others", async (t) => {
  const asked: string[] = [];
  let finish: (() => void) | undefined;
  let most = 0;
  let going = 0;
  const fetchFn: Fetch = async (input) => {
    const id = /tasks\/([^/]+)\/conversation/.exec(input)?.[1] ?? "";
    asked.push(id);
    most = Math.max(most, ++going);
    await new Promise<void>((resolve) => (finish = resolve));
    going--;
    return id === "fails" ? new Response("{}", { status: 503 }) : new Response(JSON.stringify({ schema: "bunki.conversation/v1", task: { id, name: id }, status: "ok", items: [] }), { status: 200, headers: { "Content-Type": "application/json" } });
  };
  const page = await draw(t, { list: doc(["fails", "one", "two"].map((id, i) => task(id, i, { mark: "your_turn" }))), fetchFn });
  for (let read = 1; read <= 9; read++) {
    await page.draw({ tick: read * CLOSING_TICKS });
    await act(async () => {
      finish?.();
      await new Promise<void>((resolve) => setTimeout(resolve, 5));
    });
  }
  assert.equal(most, 1, "one read at a time");
  const times = (id: string) => asked.slice(0, 9).filter((a) => a === id).length;
  assert.deepEqual([times("fails"), times("one"), times("two")], [3, 3, 3], asked.join(" "));
});

test("an entry that goes to another group is the same element there", async (t) => {
  const page = await draw(t, { list: doc([task("one", 1), task("two", 2)]) });
  const one = page.entries()[1];
  assert.ok(one !== undefined);
  await page.draw({ list: doc([task("one", 1, { mark: "your_turn" }), task("two", 2)]) });
  assert.deepEqual(page.all("h3").map((h) => h.textContent), ["In progress", "Replied"]);
  assert.ok(page.entries()[1] === one);
  await page.draw({ list: doc([task("one", 1, { mark: "waiting", wait: { kind: "question", card: false } }), task("two", 2)]) });
  assert.deepEqual(page.all("h3").map((h) => h.textContent), ["Waiting on you", "In progress"]);
  assert.ok(page.entries()[0] === one);
});

test("useGroups keeps the groups through a lost connection, and drops them with the workspace", async (t) => {
  const seen: string[][] = [];
  function Probe({ list, lost, root }: { list: TaskList; lost: boolean; root: string }) {
    const rail = answeredRail(list, { lost });
    seen.push(useGroups(rail, root).groups.map((g) => `${g.name}: ${g.ids.join(" ")}`));
    return null;
  }
  const at = dom.document.createElement("div");
  dom.document.body.appendChild(at);
  const root = createRoot(at as unknown as Element);
  t.after(async () => act(async () => root.unmount()));
  const here = doc([task("one", 1), task("two", 2, { mark: "your_turn" })]);
  const show = (list: TaskList, lost: boolean, of: string) => act(async () => root.render(<Probe list={list} lost={lost} root={of} />));
  await show(here, false, WS);
  await show(here, true, WS);
  await show(here, true, WS);
  assert.deepEqual(seen.at(-1), ["progress: one", "replied: two"]);
  await show(doc([task("three", 3)]), true, "/work/other");
  assert.deepEqual(seen.at(-1), ["unknown: three"], "nothing of the workspace before it");
  await show(here, true, WS);
  assert.deepEqual(seen.at(-1), ["unknown: two one"], "and what was known of that one is gone too");
});

test("after a lost connection a session stays in its group, unread, until its wait is read again", async (t) => {
  // "asked" waited on the person before the loss: that group is the count's, so
  // it isn't kept there. "top" works, over the one that resumes.
  const list = doc([
    task("resumes", 1, { mark: "your_turn" }),
    task("stuck", 2, { mark: "your_turn" }),
    task("replies", 3, { mark: "your_turn" }),
    task("asked", 4, { mark: "waiting", wait: { kind: "question", card: false } }),
    task("top", 5),
  ]);
  const back = doc(list.tasks.map((s) => (s.id === "asked" ? task("asked", 4, { mark: "your_turn" }) : s)));
  const lineage: LineageByRoot = new Map([[WS, { state: "ok", links: [{ id: "resumes", parent: "top" }] }]]);
  const known = new Map<string, SessionWait>([
    ["resumes", { kind: "other", mark: "wait", line: "Waiting until 14:30" }],
    ["stuck", { kind: "unarmed", mark: "unarmed", line: "Stopped" }],
    ["replies", { kind: "owner_turn", mark: "your_turn", line: "Turn ended" }],
  ]);
  const pending = new Map<string, SessionWait>(["resumes", "stuck", "replies", "asked"].map((id) => [id, { kind: "pending" }]));
  function Probe({ waits, lost, tasks }: { waits: Map<string, SessionWait>; lost: boolean; tasks: TaskList }) {
    const rail = railFor(tasks, { lost, waits, lineage });
    const states = useGroups(rail, WS);
    return (
      <>
        <Overview list={tasks} rail={rail} {...states} onSelect={() => {}} now={NOW} />
        <SessionList list={tasks} selected={null} failed={false} lost={lost} onSelect={() => {}} rail={rail} waits={rail.waits} untold={states.untold} now={NOW} />
      </>
    );
  }
  const at = dom.document.createElement("div");
  dom.document.body.appendChild(at);
  const root = createRoot(at as unknown as Element);
  t.after(async () => act(async () => root.unmount()));
  // The list has a heading of its own, the workspace's name.
  const groupTitles = new Set(Object.values(groupHeadings));
  const show = async (waits: Map<string, SessionWait>, lost: boolean, tasks = list) => {
    await act(async () => root.render(<Probe waits={waits} lost={lost} tasks={tasks} />));
    return elements(at)
      .filter((e) => (e.localName === "h3" && groupTitles.has(e.textContent)) || e.hasClass("overview-entry"))
      .map((e) => (e.localName === "h3" ? `# ${e.textContent}` : e.textContent.replace(/\s+/g, " ").trim()));
  };
  // rows are the list's rows that read Can't tell.
  const rows = () => elements(at).filter((e) => e.hasClass("task") && e.textContent.includes("Can't tell")).map((e) => (e.getAttribute("data-settles") ?? "").replace("row:", ""));
  const settled = ["# In progress", "top Working. 1 will resume.", "resumes Will resume. Waiting until 14:30.", "# Replied", "Replied replies", "# Needs a look", "stuck Stuck"];
  assert.deepEqual(await show(known, false), ["# Waiting on you", "asked Waiting on you", ...settled]);
  assert.deepEqual(rows(), []);
  assert.deepEqual(await show(pending, true), ["# Waiting on you", "asked Can't tell", "# In progress", "top Can't tell", "resumes Can't tell", "# Replied", "replies Can't tell", "# Needs a look", "stuck Can't tell"]);
  assert.equal(rows().length, 5);
  assert.deepEqual(
    await show(pending, false, back),
    ["# In progress", "top Working. 1 can't tell.", "resumes Can't tell", "# Replied", "Replied asked", "Replied replies", "# Needs a look", "stuck Can't tell"],
    "back, with no wait read yet",
  );
  assert.deepEqual(rows().sort(), ["resumes", "stuck"], "the list says what Overview says");
  assert.deepEqual(await show(known, false, back), ["# In progress", settled[1], settled[2], "# Replied", "Replied asked", "Replied replies", "# Needs a look", "stuck Stuck"]);
  assert.deepEqual(rows(), []);
  // Held only for that: read once, it goes by its word again.
  assert.deepEqual(await show(new Map([...known, ["stuck", { kind: "pending" }]]), false, back), ["# In progress", settled[1], settled[2], "# Replied", "Replied asked", "Replied replies", "Replied stuck"]);
});

test("the second line is a reply's closing line, the wait's sentence, or the state's word with the wait's line, then the children", () => {
  const wait = (kind: SessionWait["kind"], line: string, sentence?: string): SessionWait => ({ kind, line, sentence });
  const cases: [Parameters<typeof secondLine>, boolean, string][] = [
    [["Working", undefined, "", ""], true, ""],
    [["Working", undefined, "", "1 working, 1 will resume"], true, "1 working, 1 will resume."],
    [["Replied", wait("next", "Turn ended"), "", "1 working"], false, ""],
    [["Replied", wait("next", "Turn ended"), "Shall I go on?", "1 working"], false, "Shall I go on?"],
    [["Will resume", wait("other", "Waiting until 14:30", "Goes on by itself at 14:30."), "", "1 working"], false, "Goes on by itself at 14:30. 1 working."],
    [["Will resume", wait("other", "Waiting on: a push"), "", "1 working"], true, "Waiting on: a push. 1 working."],
    [["Will resume", undefined, "", ""], true, ""],
    [["Stuck", wait("unarmed", "Stopped with nothing declared", STUCK_SENTENCE), "", ""], false, "Stopped, and nothing is set to wake it."],
    // What it asks is on the Waiting screen, and a kind the page can't tell has the word alone.
    [["Waiting on you", wait("need", "Waiting on you: Review the guide", "Asks you for a review."), "", ""], false, "Asks you for a review."],
    [["Waiting on you", wait("need", "Waiting on you: Review the guide"), "", ""], true, ""],
    [["Session gone", wait("other", "Waiting until 14:30", "Goes on by itself at 14:30."), "", ""], true, ""],
  ];
  for (const [given, shown, rest] of cases) {
    assert.deepEqual(secondLine(...given), { shown, rest });
  }
});

test("a parent's entry counts the sessions right under it by the word each reads", async (t) => {
  const list = doc([
    task("top", 1),
    task("works", 2),
    task("asks", 3, { mark: "waiting", wait: { kind: "permission", card: true } }),
    task("ended", 4, { mark: "not_running" }),
    task("below", 5),
  ]);
  const links = ["works", "asks", "ended"].map((id) => ({ id, parent: "top" })).concat({ id: "below", parent: "works" });
  const rail = railFor(list, { lineage: new Map([[WS, { state: "ok", links }]]) });
  const page = await draw(t, { list, rail });
  const line = (id: string) => elements(page.entries().find((e) => e.getAttribute("data-settles") === `overview:${id}`) ?? page.at).find((e) => e.hasClass("overview-line"))?.textContent;
  assert.equal(line("top"), "Working. 1 working, 1 waiting on you, 1 not running.");
  assert.equal(line("works"), "Working. 1 working.");
  assert.equal(line("below"), "Working.");
  const every = ["working", "waiting", "your_turn", "not_running", "unknown", "gone"].map((mark, i) => task(`t${i}`, i, { mark: mark as TaskEntry["mark"] }));
  const waits = new Map([
    ["stuck", { kind: "unarmed" as const, mark: "unarmed" as const }],
    ["resumes", { kind: "other" as const, mark: "wait" as const }],
  ]);
  assert.equal(
    childrenLine([...every, task("stuck", 7, { mark: "your_turn" }), task("resumes", 8, { mark: "your_turn" })], waits),
    "1 working, 1 waiting on you, 1 stuck, 1 replied, 1 will resume, 1 not running, 1 can't tell, 1 gone",
    "every word a session can read is counted",
  );
});
