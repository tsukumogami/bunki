// The Overview screen on its own (Overview.tsx): what it says above the groups,
// what an entry shows, and that nothing it draws later moves an entry. How it
// behaves inside the page, under the guard for buttons that move and through a
// lost connection, is in overviewpage.test.tsx.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act, type ComponentProps } from "react";
import type { Fetch } from "../src/api";
import { groupsOf, useGroups } from "../src/groups";
import { NEW_SESSION, NO_SESSIONS } from "../src/Home";
import { NOTIFICATIONS_OFF } from "../src/notify";
import { CLOSING_TICKS, countsLine, LOADING_SESSIONS, Overview } from "../src/Overview";
import { TREE_UNREADABLE } from "../src/SessionTree";
import { HELD_UNREADABLE, LOST, REQUESTS_IN_TERMINAL } from "../src/TaskList";
import type { Need, TaskEntry, TaskList } from "../src/types";
import { LIST_MAY_LACK } from "../src/waitingCount";
import { sessionWaits } from "../src/waits";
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
    await act(async () => root.render(<Overview list={list} rail={rail} groups={groupsOf(rail)} onSelect={() => {}} now={NOW} {...last} />));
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
    ["Replied", "overview:two", "In progress", "overview:one", "Not running", "overview:three"],
  );
  assert.equal(page.lead(), "1 working, 0 waiting on you.");
});

test("an entry is its state's shape, its name, its age and its state's word, and pressing it opens the session", async (t) => {
  const opened: string[] = [];
  const page = await draw(t, { list: doc([task("one", 0)]), onSelect: (id) => opened.push(id) });
  const [entry] = page.entries();
  assert.ok(entry !== undefined);
  assert.equal(entry.textContent.replace(/\s+/g, " ").trim(), "one 2h Working");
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
  assert.deepEqual(page.all("span", "state-word").map((w) => w.textContent), ["Waiting on you", "Working"]);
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
  await page.draw({ list: doc([task("one", 1)]) });
  assert.equal(page.all("button").some((b) => b.textContent === NEW_SESSION), false);
});

test("before the first list it says the sessions are being read", async (t) => {
  const page = await draw(t, { list: null });
  assert.equal(page.lead(), LOADING_SESSIONS);
  assert.equal(page.all("button").length, 0);
});

test("with the connection lost each entry reads Can't tell under the heading it had, and the counts give way to the lost line", async (t) => {
  const list = doc([task("one", 1), task("two", 2, { mark: "your_turn" })]);
  const before = groupsOf(answeredRail(list));
  const rail = answeredRail(list, { lost: true });
  const page = await draw(t, { list, rail, groups: groupsOf(rail, before) });
  assert.deepEqual(page.all("h3").map((h) => h.textContent), ["Replied", "In progress"]);
  assert.deepEqual(page.all("span", "state-word").map((w) => w.textContent), ["Can't tell", "Can't tell"]);
  assert.equal(page.lead(), LOST);
});

test("a reply's closing message comes after its word, in the same entry, and is read again only every few refreshes", async (t) => {
  let reads = 0;
  let says = "First line.\n\nShall I go on?";
  const fetchFn: Fetch = async () => {
    reads++;
    return new Response(JSON.stringify({ schema: "bunki.conversation/v1", task: { id: "two", name: "two" }, status: "ok", items: [{ kind: "closing", text: says }] }), { status: 200, headers: { "Content-Type": "application/json" } });
  };
  const list = doc([task("one", 1), task("two", 2, { mark: "your_turn" })]);
  const settle = () => act(async () => new Promise<void>((resolve) => setTimeout(resolve, 20)));
  const page = await draw(t, { list });
  const [entry] = page.entries();
  const line = page.all("span", "overview-line")[0];
  assert.equal(line?.textContent, "Replied", "the line is there before the message is");
  await page.draw({ fetchFn });
  await settle();
  assert.ok(page.entries()[0] === entry, "the entry is the same element");
  assert.ok(page.all("span", "overview-line")[0] === line, "and so is its second line");
  assert.equal(line?.textContent, "Replied Shall I go on?");
  assert.equal(reads, 1);
  says = "Done.";
  for (let tick = 1; tick < CLOSING_TICKS; tick++) {
    await page.draw({ tick });
    await settle();
  }
  assert.equal(reads, 1);
  await page.draw({ tick: CLOSING_TICKS });
  await settle();
  assert.equal(line?.textContent, "Replied Done.");
  assert.equal(reads, 2);
});

test("an entry that goes to another group is the same element there", async (t) => {
  const page = await draw(t, { list: doc([task("one", 1), task("two", 2)]) });
  const one = page.entries()[1];
  await page.draw({ list: doc([task("one", 1, { mark: "your_turn" }), task("two", 2)]) });
  assert.deepEqual(page.all("h3").map((h) => h.textContent), ["Replied", "In progress"]);
  assert.ok(page.entries()[0] === one);
});

test("useGroups keeps the groups through a lost connection, and drops them with the workspace", async (t) => {
  const seen: string[][] = [];
  function Probe({ list, lost, root }: { list: TaskList; lost: boolean; root: string }) {
    const rail = answeredRail(list, { lost });
    seen.push(useGroups(rail, root).map((g) => `${g.name}: ${g.ids.join(" ")}`));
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
  assert.deepEqual(seen.at(-1), ["replied: two", "progress: one"]);
  await show(doc([task("three", 3)]), true, "/work/other");
  assert.deepEqual(seen.at(-1), ["unknown: three"], "nothing of the workspace before it");
  await show(here, true, WS);
  assert.deepEqual(seen.at(-1), ["unknown: two one"], "and what was known of that one is gone too");
});
