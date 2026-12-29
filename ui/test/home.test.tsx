// The home view, the top bar and the three views of the main area: what the
// page opens on, the ways back to it (the wordmark, Esc, a second click on
// the selected session), and the new-session form shown in the main area and
// kept alive while it's hidden. The whole page is rendered into the fake DOM
// (see dom.ts) against a fake core, with node:test's mocked setInterval
// standing in for the page's 5-second refresh and the form's 1-second read
// of a running make.
//
// The fake DOM lays nothing out and has no focus, so what a browser computes
// (fonts, outlines, sizes, the Tab key itself) is read from the stylesheet
// here and from the window in the installed-app test.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test, type TestContext } from "node:test";
import { act, type ReactElement } from "react";
import { readStylesheet, readTokens, type CssNode } from "../scripts/css.mjs";
import { keepWarnings, keptWarnings, MAKE_POLL_MS, START_WARNINGS_KEY, UNREADABLE, UNREADABLE_MAKE, type Fetch } from "../src/api";
import { App, POLL_MS, WORDMARK, WORDMARK_NAME } from "../src/App";
import { frameOf, USUAL } from "../src/frameShape";
import { withNeeds } from "./needsfake";
import { BAND_EMPTY, BAND_HEADING, BAND_LOST, BAND_READING, LIST_SHORT } from "../src/Band";
import { closingLine, countsLine, Home, NEW_SESSION, NO_SESSIONS, OR_PICK } from "../src/Home";
import { age, type LineageByRoot, type NeedsByTop, type RootLineage } from "../src/lineage";
import { RETRY, STARTING_SENTENCE } from "../src/MakeView";
import { UNREADABLE_END } from "../src/NewTask";
import { TaskList } from "../src/TaskList";
import type { Card, Item, LineageLink, MakeLast, MakeRecord, MakeRepo, MakeRun, Makes, Need, TaskEntry, TaskList as TaskListDoc, Workspaces } from "../src/types";
import { STOP_UNKNOWN } from "../src/NeedItem";
import { raiserKey, type SessionWait, type WaitRead } from "../src/waits";
import { elements, FakeElement, FakeEvent, installDom, selectedValue } from "./dom";
import { railFor } from "./railfor";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// React handles typing through input events only when the document has
// oninput; this file types into the message box and the form.
Reflect.set(dom.document, "oninput", null);
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const WS = "/work/ws";
const OTHER = "/work/other";
const HOUR = 60 * 60 * 1000;
// The words a start niwa answers shows, as the walk procedure expects them.
const STARTED_NOTICE = "Started. The session shows in the list in a moment.";

// ago is the time this long before now, as the list writes times. The half
// hour keeps the age away from the edge between two whole hours.
function ago(hours: number): string {
  return new Date(Date.now() - hours * HOUR - HOUR / 2).toISOString();
}

function task(id: string, over: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: ago(3), agent: "claude", workspace_root: WS, mark: "working", ...over };
}

function doc(tasks: TaskEntry[]): TaskListDoc {
  return { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks };
}

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

const READY: Workspaces = {
  schema: "bunki.workspaces/v1",
  state: "ready",
  workspaces: [
    { name: "tsuku", root: WS, skills: true },
    { name: "koto", root: OTHER, skills: true },
  ],
};

function noMakes(): Makes {
  return { schema: "bunki.makes/v1", current: null, last: null, records: [] };
}

// FakeCore answers every read the page makes and records every request as
// "<method> <path>". makes are the /api/makes documents in turn, the last one
// repeating.
class FakeCore {
  tasks: TaskEntry[] = [];
  // problems are what the session list says it couldn't read.
  problems: TaskListDoc["problems"] = [];
  // While failTasks is set, the list read fails as it does when bunki-core
  // has gone away.
  failTasks = false;
  links = new Map<string, LineageLink[]>();
  workspaces: Workspaces = READY;
  makes: Makes[] = [];
  cards = new Map<string, Card>();
  // items are each conversation's items; none by default.
  items = new Map<string, Item[]>();
  calls: string[] = [];
  bodies: string[] = [];
  // onStart runs when a start is asked for, before it's answered.
  onStart: (() => void) | null = null;
  // startAnswer, when set, holds a start's answer until it resolves.
  startAnswer: Promise<void> | null = null;
  // startId is the id a start's answer names; undefined leaves it out.
  startId: string | undefined = "started-1";
  // startWarned is what a start's answer carries of niwa's warnings.
  startWarned: { warnings?: unknown; warnings_left_out?: unknown; warnings_cut_short?: unknown } = {};
  // startReply and makeReply, when set, answer a start and a make instead.
  startReply: (() => Response) | null = null;
  makeReply: (() => Response) | null = null;
  // slots is how many conversation reads are answered at once; a read that
  // finds them all taken gets 503 at once, as bunki-core's ConversationSlots
  // answers. refused counts those.
  slots = Infinity;
  inFlight = 0;
  refused = 0;

  readonly fetch: Fetch = async (input, init) => {
    const method = init?.method ?? "GET";
    this.calls.push(`${method} ${input}`);
    if (method === "POST" && input === "/api/tasks") {
      this.bodies.push(String(init?.body));
      this.onStart?.();
      await this.startAnswer;
      if (this.startReply !== null) {
        return this.startReply();
      }
      return reply(200, { result: "started", id: this.startId, ...this.startWarned });
    }
    if (method === "POST" && input === "/api/makes") {
      if (this.makeReply !== null) {
        return this.makeReply();
      }
      return reply(200, { result: "started", id: RECORD_ID });
    }
    if (method === "POST" && input.endsWith("/retry")) {
      this.bodies.push(String(init?.body));
      return reply(200, { result: "started", id: RECORD_ID });
    }
    if (method === "POST" && input.includes("/requests/")) {
      return reply(200, { applied: true });
    }
    if (method !== "GET") {
      return reply(404, {});
    }
    if (input === "/api/tasks") {
      if (this.failTasks) {
        throw new TypeError("fetch failed");
      }
      return reply(200, { ...doc(this.tasks), problems: this.problems });
    }
    if (input === "/api/workspaces") {
      return reply(200, this.workspaces);
    }
    if (input === "/api/run-as") {
      return reply(200, { schema: "bunki.run-as/v1", options: [{ id: "shirabe:work-on", label: "work-on" }] });
    }
    if (input === "/api/makes") {
      const next = this.makes.length > 1 ? this.makes.shift() : this.makes[0];
      return reply(200, next ?? noMakes());
    }
    if (input.startsWith("/api/lineage?root=")) {
      const root = decodeURIComponent(input.slice("/api/lineage?root=".length));
      return reply(200, { schema: "bunki.lineage/v1", workspace_root: root, status: "ok", links: this.links.get(root) ?? [] });
    }
    const m = /^\/api\/tasks\/([^/]+)\/conversation(?:\?questions=1)?$/.exec(input);
    if (m !== null && m[1] !== undefined) {
      if (this.inFlight >= this.slots) {
        this.refused++;
        return reply(503, {});
      }
      this.inFlight++;
      // The read holds its slot until the next turn of the event loop, so
      // reads started together are in flight together.
      await new Promise<void>((resolve) => setImmediate(resolve));
      this.inFlight--;
      const id = decodeURIComponent(m[1]);
      const card = this.cards.get(id);
      const name = this.tasks.find((t) => t.id === id)?.name ?? id;
      return reply(200, { schema: "bunki.conversation/v1", task: { id, name }, status: "ok", items: this.items.get(id) ?? [], ...(card === undefined ? {} : { card }) });
    }
    return reply(404, {});
  };

  count(call: string): number {
    return this.calls.filter((c) => c === call).length;
  }

  // changes are the requests that aren't reads.
  changes(): string[] {
    return this.calls.filter((c) => !c.startsWith("GET "));
  }
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

const timed = new WeakSet<TestContext>();

async function withPage(t: TestContext, core: FakeCore, body: (root: FakeElement) => Promise<void>): Promise<void> {
  // A test that draws the page twice enables the mocked timer once.
  if (!timed.has(t)) {
    timed.add(t);
    t.mock.timers.enable({ apis: ["setInterval"] });
  }
  await mounted(<App fetchFn={withNeeds(core.fetch)} />, body);
}

// mounted draws ui into the fake DOM and hands its container to body.
async function mounted(ui: ReactElement, body: (root: FakeElement) => Promise<void>): Promise<void> {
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

async function tick(t: TestContext, ms: number): Promise<void> {
  await act(async () => {
    t.mock.timers.tick(ms);
  });
  await settle();
}

async function dispatch(el: FakeElement, event: FakeEvent): Promise<void> {
  await act(async () => {
    el.dispatchEvent(event);
  });
  await settle();
}

async function click(el: FakeElement | undefined): Promise<void> {
  assert.ok(el, "the control is there");
  await dispatch(el, new FakeEvent("click"));
}

// esc presses Esc with focus on el: a keydown that starts there and bubbles
// to the document, as the browser sends it.
async function esc(el: FakeElement): Promise<void> {
  await dispatch(el, new FakeEvent("keydown", { key: "Escape" }));
}

// type puts text in a text box the way a person's typing reaches React.
async function type(el: FakeElement, text: string): Promise<void> {
  Reflect.set(el, "value", text);
  await dispatch(el, new FakeEvent("input"));
}

// choose picks an option of a select the way a person's choice reaches React.
async function choose(select: FakeElement, value: string): Promise<void> {
  Reflect.set(select, "value", value);
  await dispatch(select, new FakeEvent("change"));
  Reflect.deleteProperty(select, "value");
}

function byClass(root: FakeElement, name: string): FakeElement[] {
  return elements(root).filter((e) => e.hasClass(name));
}

function one(found: FakeElement[], what: string): FakeElement {
  assert.equal(found.length, 1, `one ${what}`);
  return found[0] as FakeElement;
}

function byId(root: FakeElement, id: string): FakeElement {
  return one(
    elements(root).filter((e) => e.getAttribute("id") === id),
    `#${id}`,
  );
}

function part(e: FakeElement, name: string): string | null {
  const found = byClass(e, name);
  return found.length === 0 ? null : (found[0] as FakeElement).textContent;
}

// shown says whether e is drawn: no element from it up to the page carries
// the hidden attribute, which takes a subtree out of the tab order and away
// from assistive technology.
function shown(e: FakeElement): boolean {
  for (let n: unknown = e; n instanceof FakeElement; n = n.parentNode) {
    if (n.hasAttribute("hidden")) {
      return false;
    }
  }
  return true;
}

function main(root: FakeElement): FakeElement {
  return one(
    elements(root).filter((e) => e.localName === "main"),
    "main area",
  );
}

function rail(root: FakeElement): FakeElement {
  return one(byClass(root, "tasks"), "rail");
}

// shownStarted is whether the main area shows a start's Started notice
// outside the form, which is hidden once a start opens what follows it.
function shownStarted(root: FakeElement): boolean {
  const inForm = new Set(elements(form(root)));
  return elements(main(root)).some(
    (e) => !inForm.has(e) && e.getAttribute("role") === "status" && e.textContent.includes(STARTED_NOTICE),
  );
}

function wordmark(root: FakeElement): FakeElement {
  return one(byClass(root, "wordmark"), "wordmark");
}

function home(root: FakeElement): FakeElement {
  return one(
    elements(main(root)).filter((e) => e.localName === "section" && e.hasClass("home")),
    "home view",
  );
}

function form(root: FakeElement): FakeElement {
  return one(
    elements(root).filter((e) => e.localName === "section" && e.hasClass("new-task")),
    "new-session form",
  );
}

// view names what the main area shows, and fails unless it's exactly one of
// the three views.
function view(root: FakeElement): "home" | "conversation" | "form" {
  const area = main(root);
  const found: ("home" | "conversation" | "form")[] = [];
  if (elements(area).some((e) => e.localName === "section" && e.hasClass("home"))) {
    found.push("home");
  }
  if (elements(area).some((e) => e.localName === "section" && e.hasClass("conversation"))) {
    found.push("conversation");
  }
  if (elements(area).some((e) => e.localName === "section" && e.hasClass("new-task") && shown(e))) {
    found.push("form");
  }
  assert.equal(found.length, 1, `the main area shows one view, not ${JSON.stringify(found)}`);
  return found[0] as "home" | "conversation" | "form";
}

function homeEntries(root: FakeElement): FakeElement[] {
  return byClass(home(root), "home-entry");
}

// bandButtons are the band's session buttons in the order the band draws
// them: each tree's harness waits, tree by tree, then the Turn ended
// sessions. The trees' headings and need items aren't among them.
function bandButtons(root: FakeElement): FakeElement[] {
  return elements(rail(root)).filter((e) => e.hasClass("band-entry") || e.hasClass("turn-entry"));
}

function rows(root: FakeElement): FakeElement[] {
  return elements(rail(root)).filter((e) => e.localName === "button" && e.hasClass("task"));
}

function row(root: FakeElement, name: string): FakeElement {
  return one(
    rows(root).filter((r) => part(r, "task-name") === name),
    `row for ${name}`,
  );
}

function bandEntry(root: FakeElement, name: string): FakeElement {
  return one(
    bandButtons(root).filter((e) => part(e, "band-name") === name),
    `band entry for ${name}`,
  );
}

// current are the names of the rows and band entries drawn as selected.
function current(root: FakeElement): string[] {
  const marked = elements(root).filter((e) => e.getAttribute("aria-current") === "true" || e.hasClass("selected"));
  return marked.map((e) => `${e.hasClass("band-entry") || e.hasClass("turn-entry") || e.hasClass("band-tree-heading") ? "band" : "row"}:${part(e, "band-name") ?? part(e, "task-name") ?? ""}`);
}

function button(root: FakeElement, text: string): FakeElement | undefined {
  return elements(root).find((e) => e.localName === "button" && e.textContent === text && shown(e));
}

function title(root: FakeElement): string {
  return one(
    elements(main(root)).filter((e) => e.localName === "h2" && shown(e) && !e.hasClass("home-heading")),
    "title in the main area",
  ).textContent;
}

function messageBox(root: FakeElement): FakeElement {
  return byId(root, "message-text");
}

function sendButton(root: FakeElement): FakeElement {
  const box = one(byClass(root, "message-box"), "message box");
  return one(
    elements(box).filter((e) => e.localName === "button" && e.getAttribute("type") === "submit"),
    "send button",
  );
}

test("on opening, the main area shows the home view: the counts, who waits, and the way to start a session", async (t) => {
  const core = new FakeCore();
  core.tasks = [
    task("turn", { mark: "your_turn", created: ago(3) }),
    task("asks", { mark: "waiting", workspace_root: OTHER, created: ago(1) }),
    task("busy"),
  ];
  await withPage(t, core, async (root) => {
    assert.equal(view(root), "home");
    const view0 = home(root);
    assert.equal(view0.getAttribute("aria-label"), "Home");
    // Only the Waiting session is counted: one at its turn is listed, as a
    // turn that ended, but waits on nothing.
    assert.equal(part(view0, "home-counts"), "1 working · 1 waiting on you");
    const heading = one(
      elements(view0).filter((e) => e.localName === "h2"),
      "heading",
    );
    assert.equal(heading.textContent, BAND_HEADING);
    assert.equal(BAND_HEADING, "Waiting on you");

    // One entry per band session, newest first as the band lists them, each
    // with its mark and word, name, workspace name and age.
    const drawn = homeEntries(root).map((e) => [part(e, "mark-word"), part(e, "home-name"), part(e, "home-workspace"), part(e, "home-age")]);
    assert.deepEqual(drawn, [
      ["Waiting on you", "asks", "koto", "1h"],
      ["Replied", "turn", "tsuku", "3h"],
    ]);
    assert.equal(age(ago(3), Date.now()), "3h", "the age is the rail's own");
    assert.deepEqual(
      homeEntries(root).map((e) => part(e, "home-name")),
      bandButtons(root).map((e) => part(e, "band-name")),
      "the band's sessions, in the band's order",
    );
    // The mark is the one the rail draws: a shape hidden from assistive
    // technology, then the word. A session with a permission request open
    // has its own mark, not Replied's.
    const [asks, turn] = homeEntries(root);
    assert.ok(asks !== undefined && turn !== undefined);
    assert.equal(one(byClass(asks, "mark"), "mark").className, "mark mark-asks");
    assert.equal(one(byClass(turn, "mark"), "mark").className, "mark mark-replied");
    assert.equal(one(byClass(turn, "mark-shape"), "shape").getAttribute("aria-hidden"), "true");

    const start = one(
      elements(view0).filter((e) => e.localName === "button" && e.textContent === NEW_SESSION),
      "New session button",
    );
    assert.equal(NEW_SESSION, "New session");
    assert.ok(start.hasClass("primary"));
    assert.equal(part(view0, "home-or"), "or pick a session on the left to read its conversation");
    assert.equal(OR_PICK, part(view0, "home-or"));

    // Not an empty conversation, and not the sentence the page used to show.
    assert.ok(!main(root).textContent.includes("Select a session"), main(root).textContent);
    assert.equal(byClass(root, "message-box").length, 0);
    assert.deepEqual(current(root), []);
    assert.equal(core.changes().length, 0);

    // Clicking an entry shows that session's conversation and marks its row.
    // The home view read it once already, for its closing message's line.
    const readOnHome = core.count("GET /api/tasks/turn/conversation");
    await click(turn);
    assert.equal(view(root), "conversation");
    assert.equal(title(root), "turn");
    assert.deepEqual(current(root), ["band:turn", "row:turn"]);
    assert.equal(core.count("GET /api/tasks/turn/conversation?questions=1"), 1);
    assert.equal(core.count("GET /api/tasks/turn/conversation"), readOnHome);
  });
});

// The step's own case: two working, two parentless at their turn, one at its
// turn under a listed parent, and a parentless one at its turn that niwa
// refused a message to.
function mixed(): TaskEntry[] {
  return [
    task("parent"),
    task("busy"),
    task("child", { mark: "your_turn" }),
    task("mine", { mark: "your_turn", created: ago(2) }),
    task("yours", { mark: "your_turn", workspace_root: OTHER, created: ago(5) }),
    task("refused", { mark: "your_turn", can_message: false, message_reason: "instance-gone", created: ago(1) }),
  ];
}

test("the home view counts and lists exactly what the band does: a session under its parent and a refused one are in neither", async (t) => {
  // The view alone, with the lineage read.
  const lineage: LineageByRoot = new Map<string, RootLineage>([
    [WS, { state: "ok", links: [{ id: "child", parent: "parent" }] }],
    [OTHER, { state: "ok", links: [] }],
  ]);
  const names = new Map([
    [WS, "tsuku"],
    [OTHER, "koto"],
  ]);
  const noop = () => {};
  await mounted(
    <div>
      <aside className="column tasks">
        <TaskList list={doc(mixed())} rail={railFor(doc(mixed()), { lineage, names })} selected={null} failed={false} onSelect={noop} />
      </aside>
      <main>
        <Home list={doc(mixed())} rail={railFor(doc(mixed()), { lineage, names })} onSelect={noop} onNew={noop} />
      </main>
    </div>,
    async (root) => {
      assert.equal(part(home(root), "home-counts"), "2 working · 0 waiting on you");
      assert.equal(countsLine(2, 0), "2 working · 0 waiting on you");
      assert.deepEqual(
        homeEntries(root).map((e) => part(e, "home-name")),
        ["mine", "yours"],
      );
      assert.deepEqual(
        bandButtons(root).map((e) => part(e, "band-name")),
        ["mine", "yours"],
      );
      assert.equal(byClass(rail(root), "band-count").length, 0, "the band, like the home view, counts nothing");
    },
  );

  // The page: the lineage is asked for as soon as the list names its root,
  // and the home view follows the band before and after a timed refresh.
  const core = new FakeCore();
  core.tasks = mixed();
  core.links.set(WS, [{ id: "child", parent: "parent" }]);
  await withPage(t, core, async (root) => {
    const same = () =>
      assert.deepEqual(
        homeEntries(root).map((e) => part(e, "home-name")),
        bandButtons(root).map((e) => part(e, "band-name")),
      );
    same();
    assert.ok(!homeEntries(root).some((e) => part(e, "home-name") === "refused"), "a refused session is never listed");

    await tick(t, POLL_MS);
    assert.ok(core.count(`GET /api/lineage?root=${encodeURIComponent(WS)}`) >= 1);
    same();
    assert.equal(part(home(root), "home-counts"), "2 working · 0 waiting on you");
    assert.deepEqual(
      homeEntries(root).map((e) => part(e, "home-name")),
      ["mine", "yours"],
    );
  });
});

test("a gone session is neither listed nor counted in the home view or the band", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("busy"), task("yours", { mark: "your_turn" }), task("retired", { mark: "gone" })];
  await withPage(t, core, async (root) => {
    assert.equal(part(home(root), "home-counts"), "1 working · 0 waiting on you");
    assert.deepEqual(
      homeEntries(root).map((e) => part(e, "home-name")),
      ["yours"],
    );
    assert.deepEqual(
      bandButtons(root).map((e) => part(e, "band-name")),
      ["yours"],
    );
  });
});

test("with nothing waiting the home view says so, and with no sessions it says that in place of the counts", async (t) => {
  const quiet = new FakeCore();
  quiet.tasks = [task("busy"), task("stopped", { mark: "not_running" })];
  await withPage(t, quiet, async (root) => {
    assert.equal(part(home(root), "home-counts"), "1 working · 0 waiting on you");
    assert.equal(part(home(root), "home-empty"), "Nothing on this computer is waiting on you.");
    assert.equal(BAND_EMPTY, "Nothing on this computer is waiting on you.");
    assert.equal(part(home(root), "home-heading"), BAND_HEADING);
    assert.deepEqual(homeEntries(root), []);
    assert.ok(button(home(root), NEW_SESSION));
  });

  const none = new FakeCore();
  await withPage(t, none, async (root) => {
    assert.equal(part(home(root), "home-counts"), "No sessions yet.");
    assert.equal(NO_SESSIONS, "No sessions yet.");
    assert.ok(!home(root).textContent.includes("waiting on you"), home(root).textContent);
    assert.equal(byClass(home(root), "home-heading").length, 0);
    assert.equal(byClass(home(root), "home-empty").length, 0);
    assert.ok(button(home(root), NEW_SESSION));
    assert.equal(part(home(root), "home-or"), OR_PICK);
  });

  // Before the first list read answers there's nothing to count yet.
  const noop = () => {};
  await mounted(<Home list={null} rail={railFor(null)} onSelect={noop} onNew={noop} />, async (root) => {
    assert.equal(byClass(root, "home-counts").length, 0);
    assert.ok(button(root, NEW_SESSION));
  });

  // While the connection is lost nobody is known to be working or waiting.
  await mounted(<Home list={doc(mixed())} rail={railFor(doc(mixed()), { lost: true })} onSelect={noop} onNew={noop} />, async (root) => {
    assert.equal(byClass(root, "home-counts").length, 0);
    assert.equal(part(root, "home-empty"), BAND_LOST);
    assert.equal(byClass(root, "home-entry").length, 0);
  });

  // Nor before any list was read.
  await mounted(<Home list={null} rail={railFor(null, { lost: true })} onSelect={noop} onNew={noop} />, async (root) => {
    assert.equal(byClass(root, "home-counts").length, 0);
    assert.equal(part(root, "home-empty"), BAND_LOST);
  });
});

// saysNothingClean checks a view while what waits can't be known: no figure at
// all, and never that nothing waits.
function saysNothingClean(view: FakeElement): void {
  assert.ok(!view.textContent.includes(BAND_EMPTY), view.textContent);
  assert.doesNotMatch(view.textContent, /\d/);
}

for (const { what, tasks, before, counts } of [
  {
    what: "a session waiting",
    tasks: [task("asks", { mark: "waiting", wait: { kind: "question", card: false } }), task("busy")],
    before: "Waiting on you 1",
    counts: "1 working · 1 waiting on you",
  },
  { what: "nothing ever waiting", tasks: [task("busy")], before: "Waiting on you", counts: "1 working · 0 waiting on you" },
  { what: "no session", tasks: [], before: "Waiting on you", counts: NO_SESSIONS },
]) {
  test(`with the connection lost and ${what}, the list and the home view give no number and say what waits can't be read, until it's back`, async (t) => {
    const core = new FakeCore();
    core.tasks = tasks;
    await withPage(t, core, async (root) => {
      const band = () => one(byClass(rail(root), "band"), "band");
      const ordinary = () => {
        assert.equal(part(band(), "band-heading"), before);
        assert.equal(part(home(root), "home-counts"), counts);
        assert.ok(!root.textContent.includes(BAND_LOST), root.textContent);
      };
      ordinary();

      core.failTasks = true;
      await tick(t, POLL_MS);
      assert.equal(BAND_LOST, "Can't be read: connection lost.");
      saysNothingClean(band());
      saysNothingClean(home(root));
      assert.ok(!root.textContent.includes(NO_SESSIONS), root.textContent);
      assert.deepEqual([part(band(), "band-heading"), part(band(), "band-empty")], [BAND_HEADING, BAND_LOST]);
      assert.deepEqual([part(home(root), "home-heading"), part(home(root), "home-empty")], [BAND_HEADING, BAND_LOST]);
      assert.equal(one(byClass(band(), "band-heading"), "heading").getAttribute("aria-label"), `${BAND_HEADING}. ${BAND_LOST}`);
      assert.equal(byClass(home(root), "home-counts").length, 0, "no counts line");

      core.failTasks = false;
      await tick(t, POLL_MS);
      ordinary();
    });
  });
}

for (const { what, tasks, short, whole } of [
  {
    what: "something waiting",
    tasks: [task("asks", { mark: "waiting", wait: { kind: "question", card: false } }), task("busy")],
    short: { heading: "Waiting on you 1 · incomplete", sentence: null, counts: "1 working · 1 waiting on you · incomplete" },
    whole: { heading: "Waiting on you 1", sentence: null, counts: "1 working · 1 waiting on you" },
  },
  {
    what: "nothing waiting",
    tasks: [task("busy")],
    short: { heading: "Waiting on you · incomplete", sentence: LIST_SHORT.why, counts: "1 working · incomplete" },
    whole: { heading: "Waiting on you", sentence: BAND_EMPTY, counts: "1 working · 0 waiting on you" },
  },
  {
    what: "no session listed",
    tasks: [],
    short: { heading: "Waiting on you · incomplete", sentence: LIST_SHORT.why, counts: "0 working · incomplete" },
    whole: { heading: "Waiting on you", sentence: BAND_EMPTY, counts: NO_SESSIONS },
  },
]) {
  test(`a session list with a problem and ${what} says on the list and the home view that it may be short, until the problem goes`, async (t) => {
    const core = new FakeCore();
    core.tasks = tasks;
    core.problems = [{ subject: OTHER, error: "this workspace's sessions are unreadable" }];
    await withPage(t, core, async (root) => {
      const band = () => one(byClass(rail(root), "band"), "band");
      const said = () => ({ heading: part(band(), "band-heading"), sentence: part(band(), "band-empty"), counts: part(home(root), "home-counts") });
      assert.deepEqual(LIST_SHORT, { ending: "incomplete", why: "Some sessions may be missing." });
      assert.deepEqual(said(), short);
      assert.equal(part(home(root), "home-empty"), short.sentence);
      assert.ok(!root.textContent.includes(BAND_EMPTY), root.textContent);
      assert.equal(one(byClass(band(), "band-heading"), "heading").getAttribute("title"), LIST_SHORT.why);
      assert.equal(one(byClass(home(root), "home-counts"), "counts line").getAttribute("title"), LIST_SHORT.why);

      core.problems = [];
      await tick(t, POLL_MS);
      assert.deepEqual(said(), whole);
    });
  });
}

test("while the needs are still being read, a list with a problem already ends the working count", async () => {
  const short = { ...doc([task("busy")]), problems: [{ subject: "niwa", error: "couldn't run niwa" }] };
  await mounted(<Home list={short} rail={railFor(short, { needs: new Map() })} onSelect={() => {}} />, async (root) => {
    assert.equal(part(root, "home-counts"), "1 working · incomplete");
    assert.equal(part(root, "home-empty"), BAND_READING);
  });
});

test("a session renamed after dispatch shows its current name in the tree row, band entry, home entry and conversation header", async (t) => {
  // The entry as bunki-core sends it for a session niwa reports with a
  // current_name: name is the current name, never the dispatch name.
  const renamed = "Report export – take 2";
  const core = new FakeCore();
  core.tasks = [
    task("aaaaaaaa", { name: renamed, current_name: renamed, mark: "your_turn" }),
    task("bbbbbbbb", { name: "flaky-retry", mark: "your_turn", created: ago(4) }),
  ];
  await withPage(t, core, async (root) => {
    assert.ok(!root.textContent.includes("report-export"), "the dispatch name is never shown");
    assert.equal(part(row(root, renamed), "task-name"), renamed);
    assert.equal(part(bandEntry(root, renamed), "band-name"), renamed);
    assert.deepEqual(
      homeEntries(root).map((e) => part(e, "home-name")),
      [renamed, "flaky-retry"],
    );
    await click(row(root, renamed));
    assert.equal(view(root), "conversation");
    assert.equal(title(root), renamed);
    assert.deepEqual(current(root), [`band:${renamed}`, `row:${renamed}`]);
    assert.equal(core.count("GET /api/tasks/aaaaaaaa/conversation?questions=1") >= 1, true, "the conversation is read by id");
  });
});

test("Esc outside a field goes home and clears the selected look; Esc in the message box stays", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("turn", { mark: "your_turn" }), task("busy")];
  await withPage(t, core, async (root) => {
    await click(row(root, "turn"));
    assert.equal(view(root), "conversation");
    assert.deepEqual(current(root), ["band:turn", "row:turn"]);

    // In the message box Esc is the person's, not the view's.
    await esc(messageBox(root));
    assert.equal(view(root), "conversation");
    assert.equal(title(root), "turn");
    assert.deepEqual(current(root), ["band:turn", "row:turn"]);

    // From a row, the page's body or the main area itself, it goes home.
    await esc(row(root, "turn"));
    assert.equal(view(root), "home");
    assert.deepEqual(current(root), [], "no row or band entry is drawn selected");

    await click(row(root, "busy"));
    assert.equal(title(root), "busy");
    await esc(main(root));
    assert.equal(view(root), "home");
    assert.deepEqual(current(root), []);

    // Esc on the home view changes nothing, and another key never goes home.
    await esc(main(root));
    assert.equal(view(root), "home");
    await click(row(root, "busy"));
    await dispatch(row(root, "busy"), new FakeEvent("keydown", { key: "Enter" }));
    assert.equal(view(root), "conversation");
  });
});

test("a second click on the selected session, on its band entry or its row, goes home; another row still selects", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("turn", { mark: "your_turn" }), task("busy")];
  await withPage(t, core, async (root) => {
    await click(row(root, "turn"));
    assert.deepEqual(current(root), ["band:turn", "row:turn"]);
    await click(row(root, "turn"));
    assert.equal(view(root), "home");
    assert.deepEqual(current(root), []);

    await click(bandEntry(root, "turn"));
    assert.equal(title(root), "turn");
    await click(bandEntry(root, "turn"));
    assert.equal(view(root), "home");
    assert.deepEqual(current(root), []);

    // Selected from the row, left from the band entry, and the reverse.
    await click(row(root, "turn"));
    await click(bandEntry(root, "turn"));
    assert.equal(view(root), "home");
    await click(bandEntry(root, "turn"));
    await click(row(root, "turn"));
    assert.equal(view(root), "home");

    // A different row selects that session.
    await click(row(root, "turn"));
    await click(row(root, "busy"));
    assert.equal(view(root), "conversation");
    assert.equal(title(root), "busy");
    assert.deepEqual(current(root), ["row:busy"]);
    assert.equal(core.count("GET /api/tasks/busy/conversation?questions=1"), 1);
  });
});

test("the wordmark is a button named bunki, home that shows the home view from a conversation and from the form", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("turn", { mark: "your_turn" })];
  await withPage(t, core, async (root) => {
    const mark = wordmark(root);
    assert.equal(mark.textContent, "分岐 bunki");
    assert.equal(WORDMARK, mark.textContent);
    assert.equal(mark.getAttribute("aria-label"), "bunki, home");
    assert.equal(WORDMARK_NAME, "bunki, home");
    // A plain button: the browser gives it Tab, Enter and Space.
    assert.equal(mark.localName, "button");
    assert.equal(mark.getAttribute("type"), "button");
    assert.equal(mark.hasAttribute("disabled"), false);
    assert.equal(mark.hasAttribute("tabindex"), false);
    assert.equal(mark.getAttribute("role"), null);
    // It sits in the top bar, in the page's one top heading.
    const bar = one(byClass(root, "topbar"), "top bar");
    assert.equal(bar.localName, "header");
    assert.ok(bar.contains(mark));
    const headings = elements(root).filter((e) => e.localName === "h1");
    assert.equal(headings.length, 1);
    assert.ok(headings[0]?.contains(mark));
    assert.ok(!rail(root).contains(mark), "the rail no longer carries the name");

    await click(row(root, "turn"));
    assert.equal(view(root), "conversation");
    await click(wordmark(root));
    assert.equal(view(root), "home");
    assert.deepEqual(current(root), []);

    await click(button(rail(root), NEW_SESSION));
    assert.equal(view(root), "form");
    await click(wordmark(root));
    assert.equal(view(root), "home");

    // On the home view it stays there.
    await click(wordmark(root));
    assert.equal(view(root), "home");
  });
});

test("text typed and not sent is kept after going home by each of the three ways and selecting the session again", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("turn", { mark: "your_turn" }), task("busy")];
  await withPage(t, core, async (root) => {
    const ways: [string, () => Promise<void>][] = [
      ["Esc", () => esc(row(root, "busy"))],
      ["the wordmark", () => click(wordmark(root))],
      ["a second click on the row", () => click(row(root, "turn"))],
    ];
    for (const [name, leave] of ways) {
      await click(row(root, "turn"));
      const before = messageBox(root);
      await type(before, `half a thought, left by ${name}`);
      assert.equal(sendButton(root).hasAttribute("disabled"), false, `${name}: the text is in the box`);

      await leave();
      assert.equal(view(root), "home", name);
      await click(row(root, "turn"));
      assert.equal(title(root), "turn");
      const after = messageBox(root);
      assert.notEqual(after, before, `${name}: the box is a new one`);
      assert.equal(Reflect.get(after, "value"), `half a thought, left by ${name}`);
      assert.equal(sendButton(root).hasAttribute("disabled"), false, `${name}: the text can be sent`);
      await click(wordmark(root));
    }
    assert.deepEqual(core.changes(), [], "nothing typed was sent");
  });
});

// The form's fields, in the order they're drawn.
function fieldOrder(root: FakeElement): string[] {
  return elements(form(root))
    .filter((e) => e.localName === "label")
    .map((e) => e.textContent);
}

test("each New session button shows the form in the main area, never beside a conversation and never in the rail", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("turn", { mark: "your_turn" })];
  await withPage(t, core, async (root) => {
    // Hidden on opening, and kept out of the tab order and away from
    // assistive technology by the hidden attribute.
    assert.equal(view(root), "home");
    const wrapper = one(byClass(root, "form-view"), "form's place");
    assert.ok(wrapper.hasAttribute("hidden"));
    assert.ok(wrapper.contains(form(root)), "the form is mounted while hidden");
    assert.ok(main(root).contains(wrapper));
    assert.ok(!rail(root).contains(form(root)), "the form isn't in the rail");
    assert.equal(byClass(rail(root), "new-task").length, 0);
    assert.equal(
      elements(rail(root)).filter((e) => ["input", "select", "textarea"].includes(e.localName)).length,
      0,
      "the rail holds no field",
    );

    // The rail's button sits at the top of the rail's list.
    const railButton = one(
      elements(rail(root)).filter((e) => e.localName === "button" && e.textContent === NEW_SESSION),
      "rail's New session button",
    );
    assert.ok(one(byClass(root, "fold-row"), "the row over the list").contains(railButton));
    await click(railButton);
    assert.equal(view(root), "form");
    assert.equal(wrapper.hasAttribute("hidden"), false);
    assert.deepEqual(fieldOrder(root), ["Workspace", "Name (optional)", "Run as", "Request"]);
    assert.deepEqual(
      elements(form(root))
        .filter((e) => ["input", "select", "textarea"].includes(e.localName))
        .map((e) => e.getAttribute("id")),
      ["new-task-workspace", "new-task-name", "new-task-run-as", "new-task-text"],
    );
    assert.equal(title(root), "New session");

    // Selecting a session closes the form; opening the form leaves the
    // session. view() fails if the two ever show together.
    await click(row(root, "turn"));
    assert.equal(view(root), "conversation");
    assert.ok(wrapper.hasAttribute("hidden"));
    assert.deepEqual(current(root), ["band:turn", "row:turn"]);
    await click(railButton);
    assert.equal(view(root), "form");
    assert.deepEqual(current(root), [], "no session stays selected under the form");
    assert.equal(byClass(root, "message-box").length, 0);

    await click(wordmark(root));
    await click(button(home(root), NEW_SESSION));
    assert.equal(view(root), "form");
    assert.deepEqual(fieldOrder(root), ["Workspace", "Name (optional)", "Run as", "Request"]);

    // A home entry is gone with the home view, so the form shows alone.
    assert.equal(byClass(main(root), "home-entry").length, 0);
    assert.equal(core.changes().length, 0);
  });
});

test("Esc outside a field or the wordmark closes the form; Esc in a field or a select leaves it open", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("busy")];
  await withPage(t, core, async (root) => {
    await click(button(rail(root), NEW_SESSION));
    for (const id of ["new-task-workspace", "new-task-name", "new-task-run-as", "new-task-text"]) {
      await esc(byId(root, id));
      assert.equal(view(root), "form", `Esc in #${id} leaves the form open`);
    }
    // The make form's fields are fields too.
    await click(button(form(root), "Make a workspace"));
    for (const id of ["make-name", "make-repos", "make-folder"]) {
      await esc(byId(root, id));
      assert.equal(view(root), "form", `Esc in #${id} leaves the form open`);
    }
    await click(button(form(root), "Back"));

    await esc(one(
      elements(form(root)).filter((e) => e.localName === "button" && e.getAttribute("type") === "submit"),
      "Start",
    ));
    assert.equal(view(root), "home", "Esc on a button isn't Esc in a field");

    await click(button(rail(root), NEW_SESSION));
    await esc(main(root));
    assert.equal(view(root), "home");

    await click(button(rail(root), NEW_SESSION));
    await click(wordmark(root));
    assert.equal(view(root), "home");
  });
});

// A start opens the new session at once, which hides the form and with it
// the form's own notice, so the page carries the notice into the session it
// opened (bunki#122): until then the person never saw that it started.
test("a start's Started notice shows in the session it opens until the session's first update arrives", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("busy")];
  // niwa answers a start once the session runs, so its prompt is already
  // in the first read of its conversation.
  core.onStart = () => {
    core.tasks = [...core.tasks, task("started-1", { name: "fresh", created: new Date().toISOString() })];
    core.items.set("started-1", [{ id: "p1", kind: "prompt", text: "Tidy the notes." }]);
  };
  await withPage(t, core, async (root) => {
    await click(button(home(root), NEW_SESSION));
    await choose(byId(root, "new-task-run-as"), "shirabe:work-on");
    await type(byId(root, "new-task-text"), "Tidy the notes.");
    const formEl = one(
      elements(form(root)).filter((e) => e.localName === "form"),
      "form",
    );
    await dispatch(formEl, new FakeEvent("submit"));

    assert.equal(view(root), "conversation");
    assert.equal(title(root), "fresh");
    assert.ok(shownStarted(root), `expected "${STARTED_NOTICE}" over the opened session; saw: ${main(root).textContent}`);

    assert.ok(core.count("GET /api/tasks/started-1/conversation?questions=1") >= 1, "the first read, holding the prompt, is in");

    // A read with nothing new keeps the notice.
    await tick(t, POLL_MS);
    assert.ok(shownStarted(root), "the prompt the first read held keeps the notice");

    // The session's first update is what replaces it.
    core.items.set("started-1", [
      { id: "p1", kind: "prompt", text: "Tidy the notes." },
      { id: "b1", kind: "burst", calls: 2, tools: ["Read"] },
    ]);
    await tick(t, POLL_MS);
    assert.ok(!shownStarted(root), main(root).textContent);
    assert.deepEqual(core.changes(), ["POST /api/tasks"], "one start");
  });
});

// The person's next move ends the notice too, wherever it takes them.
test("going elsewhere after a start ends its Started notice", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("busy")];
  core.onStart = () => {
    core.tasks = [...core.tasks, task("started-1", { name: "fresh", created: new Date().toISOString() })];
  };
  await withPage(t, core, async (root) => {
    await click(button(home(root), NEW_SESSION));
    await type(byId(root, "new-task-text"), "Tidy the notes.");
    const formEl = one(
      elements(form(root)).filter((e) => e.localName === "form"),
      "form",
    );
    await dispatch(formEl, new FakeEvent("submit"));
    assert.ok(shownStarted(root), main(root).textContent);

    await click(wordmark(root));
    assert.equal(view(root), "home");
    assert.ok(!shownStarted(root), main(root).textContent);
  });
});

test("starting a session closes the form and shows the new session's conversation with its row selected", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("busy")];
  core.onStart = () => {
    core.tasks = [...core.tasks, task("started-1", { name: "fresh", created: new Date().toISOString() })];
  };
  await withPage(t, core, async (root) => {
    await click(button(home(root), NEW_SESSION));
    await choose(byId(root, "new-task-workspace"), OTHER);
    await type(byId(root, "new-task-name"), "fresh");
    await choose(byId(root, "new-task-run-as"), "shirabe:work-on");
    await type(byId(root, "new-task-text"), "Tidy the notes.");
    const formEl = one(
      elements(form(root)).filter((e) => e.localName === "form"),
      "form",
    );
    await dispatch(formEl, new FakeEvent("submit"));

    assert.deepEqual(core.changes(), ["POST /api/tasks"]);
    assert.deepEqual(core.bodies, ['{"workspace":"/work/other","run_as":"shirabe:work-on","text":"Tidy the notes.","name":"fresh"}']);
    assert.equal(view(root), "conversation");
    assert.equal(title(root), "fresh");
    assert.deepEqual(current(root), ["row:fresh"]);
    assert.ok(core.count("GET /api/tasks/started-1/conversation?questions=1") >= 1);
    assert.ok(one(byClass(root, "form-view"), "form's place").hasAttribute("hidden"));

    // Opened again, the form is ready for the next session: the request and
    // the name were sent, the choices stay, and the line about the start
    // just made isn't left over.
    await click(button(rail(root), NEW_SESSION));
    assert.equal(view(root), "form");
    assert.equal(Reflect.get(byId(root, "new-task-text"), "value"), "");
    assert.equal(Reflect.get(byId(root, "new-task-name"), "value"), "");
    assert.equal(selectedValue(byId(root, "new-task-workspace")), OTHER);
    assert.ok(!form(root).textContent.includes("Started."), form(root).textContent);
    assert.deepEqual(core.changes(), ["POST /api/tasks"], "one start");
  });
});

test("a start whose answer names no session still closes the form, and shows the home view", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("busy")];
  core.startId = undefined;
  await withPage(t, core, async (root) => {
    await click(button(rail(root), NEW_SESSION));
    await type(byId(root, "new-task-text"), "Tidy the notes.");
    const formEl = one(
      elements(form(root)).filter((e) => e.localName === "form"),
      "form",
    );
    await dispatch(formEl, new FakeEvent("submit"));
    assert.deepEqual(core.changes(), ["POST /api/tasks"]);
    assert.equal(view(root), "home");
    assert.ok(shownStarted(root), `expected "${STARTED_NOTICE}" over the home view; saw: ${main(root).textContent}`);
    // With no id there's no session to lead to.
    const inForm = new Set(elements(form(root)));
    const notice = one(
      elements(main(root)).filter(
        (e) => !inForm.has(e) && e.getAttribute("role") === "status" && e.textContent.includes(STARTED_NOTICE),
      ),
      "Started notice",
    );
    assert.deepEqual(
      elements(notice).filter((e) => e.localName === "a" || e.localName === "button"),
      [],
      "the notice leads to a session it can't name",
    );
    assert.deepEqual(current(root), []);
    assert.ok(one(byClass(root, "form-view"), "form's place").hasAttribute("hidden"));
  });
});

// startOne starts a plain session from the form.
async function startOne(root: FakeElement): Promise<void> {
  await click(button(rail(root), NEW_SESSION));
  await type(byId(root, "new-task-text"), "Tidy the notes.");
  const formEl = one(
    elements(form(root)).filter((e) => e.localName === "form"),
    "form",
  );
  await dispatch(formEl, new FakeEvent("submit"));
}

// OTHER_ANSWERS are two answers to a start or a make, neither of them niwa's: one
// the page can't read, and one that says bunki turned the request away.
const OTHER_ANSWERS: [string, () => Response, "unreadable" | "not-sent"][] = [
  ["whose answer couldn't be read", () => new Response("<html>", { status: 502 }), "unreadable"],
  ["bunki turned away before asking niwa", () => reply(400, { reason: "bad-request" }), "not-sent"],
];

for (const [what, answer, kind] of OTHER_ANSWERS) {
  test(`a start ${what} says so in the form and keeps what was typed`, async (t) => {
    const core = new FakeCore();
    core.startReply = answer;
    await withPage(t, core, async (root) => {
      await startOne(root);
      assert.deepEqual(core.changes(), ["POST /api/tasks"]);
      assert.equal(view(root), "form");
      const alert = one(
        elements(form(root)).filter((e) => e.getAttribute("role") === "alert"),
        "alert",
      );
      assert.equal(alert.textContent, kind === "unreadable" ? UNREADABLE : "bunki didn't start this session.");
      assert.equal(Reflect.get(byId(root, "new-task-text"), "value"), "Tidy the notes.");
      assert.ok(!shownStarted(root), "nothing says it started");
    });
  });

  test(`a make ${what} says so in its form and keeps what was typed`, async (t) => {
    const core = new FakeCore();
    core.makeReply = answer;
    await withPage(t, core, async (root) => {
      await click(button(rail(root), NEW_SESSION));
      await click(button(form(root), "Make a workspace"));
      await type(byId(root, "make-name"), "acme");
      await type(byId(root, "make-repos"), "host/acme/api.git");
      await type(byId(root, "make-folder"), "/ws/acme");
      const formEl = one(
        elements(form(root)).filter((e) => e.localName === "form"),
        "form",
      );
      await dispatch(formEl, new FakeEvent("submit"));
      assert.deepEqual(core.changes(), ["POST /api/makes"]);
      const alert = one(
        elements(form(root)).filter((e) => e.getAttribute("role") === "alert"),
        "alert",
      );
      assert.equal(alert.textContent, kind === "unreadable" ? UNREADABLE_MAKE : "bunki didn't make this workspace.");
      for (const [id, value] of [["make-name", "acme"], ["make-repos", "host/acme/api.git"], ["make-folder", "/ws/acme"]] as const) {
        assert.equal(Reflect.get(byId(root, id), "value"), value);
      }
      assert.ok(!root.textContent.includes(STARTING_SENTENCE), "nothing says it's being made");
    });
  });
}

// startWarnings are the notices of niwa's warnings the main area shows.
function startWarnings(root: FakeElement): FakeElement[] {
  return elements(main(root)).filter((e) => e.getAttribute("aria-label") === "Warnings from the start");
}

// withStorage gives the page's window a localStorage for one test.
function withStorage(t: TestContext, items: Map<string, string>): void {
  Reflect.set(globalThis.window, "localStorage", {
    getItem: (key: string) => items.get(key) ?? null,
    setItem: (key: string, value: string) => void items.set(key, value),
  });
  t.after(() => Reflect.deleteProperty(globalThis.window, "localStorage"));
}

function warnedCore(): FakeCore {
  const core = new FakeCore();
  core.tasks = [task("busy", { name: "busy" })];
  core.onStart = () => {
    core.tasks = [...core.tasks, task("started-1", { name: "fresh", created: new Date().toISOString() })];
  };
  return core;
}

test("niwa's warnings about a start show as text over its session, across a reload, until dismissed", async (t) => {
  const line = "niwa dispatch: warning: <a href='x'>the dispatch</a> holds no authority";
  const items = new Map<string, string>();
  withStorage(t, items);
  const core = warnedCore();
  core.startWarned = { warnings: [line, "niwa: warning: a second one"], warnings_left_out: 2 };
  await withPage(t, core, async (root) => {
    await startOne(root);
    assert.equal(title(root), "fresh");
    const notice = one(startWarnings(root), "warnings notice");
    assert.deepEqual(
      byClass(notice, "detail").map((e) => e.textContent),
      [line, "niwa: warning: a second one"],
    );
    assert.deepEqual([...new Set(elements(notice).map((e) => e.localName))].sort(), ["button", "p", "section"], "nothing in a line is markup");
    assert.match(notice.textContent, /niwa printed 2 more warnings, or parts of them\. bunki doesn't show them, because/);
    // Another session doesn't show them.
    await click(row(root, "busy"));
    assert.equal(title(root), "busy");
    assert.equal(startWarnings(root).length, 0);
  });

  // The page loaded again.
  await withPage(t, core, async (root) => {
    assert.equal(startWarnings(root).length, 0, "the home view shows none");
    await click(row(root, "fresh"));
    const notice = one(startWarnings(root), "warnings notice after a reload");
    await click(button(notice, "Dismiss"));
    assert.equal(startWarnings(root).length, 0);
  });

  await withPage(t, core, async (root) => {
    await click(row(root, "fresh"));
    assert.equal(startWarnings(root).length, 0, "dismissed for good");
  });
});

test("a start with no warnings shows and keeps nothing, and one with only a count says so", async (t) => {
  const items = new Map<string, string>();
  withStorage(t, items);
  await withPage(t, warnedCore(), async (root) => {
    await startOne(root);
    assert.equal(title(root), "fresh");
    assert.equal(startWarnings(root).length, 0);
    assert.equal(items.size, 0);
  });
  const core = warnedCore();
  core.startWarned = { warnings_left_out: 1 };
  await withPage(t, core, async (root) => {
    await startOne(root);
    assert.match(one(startWarnings(root), "warnings notice").textContent, /niwa printed 1 more warning, or part of one\. bunki doesn't show it, because/);
  });
});

// What a start says when bunki stopped waiting for the rest of niwa's output.
const MAY_BE_MISSING = "This session started. bunki stopped waiting for the rest of niwa's output, so some of its warnings may be missing.";

// said are the notice's own paragraphs, niwa's lines among them.
function said(root: FakeElement): string[] {
  return elements(one(startWarnings(root), "warnings notice"))
    .filter((e) => e.localName === "p")
    .map((e) => e.textContent);
}

test("a start whose warnings were cut short says so with none read, across a reload, until dismissed, and starts once", async (t) => {
  const items = new Map<string, string>();
  withStorage(t, items);
  const core = warnedCore();
  core.startWarned = { warnings_cut_short: true };
  await withPage(t, core, async (root) => {
    await startOne(root);
    assert.equal(title(root), "fresh");
    assert.deepEqual(said(root), [MAY_BE_MISSING], "nothing says that niwa printed warnings");
    await tick(t, 2 * POLL_MS);
    assert.deepEqual(core.changes(), ["POST /api/tasks"], "the page doesn't start it again");
  });
  await withPage(t, core, async (root) => {
    await click(row(root, "fresh"));
    assert.deepEqual(said(root), [MAY_BE_MISSING], "after a reload");
    await click(button(one(startWarnings(root), "warnings notice"), "Dismiss"));
    assert.equal(startWarnings(root).length, 0);
  });
  await withPage(t, core, async (root) => {
    await click(row(root, "fresh"));
    assert.equal(startWarnings(root).length, 0, "dismissed for good");
  });
});

test("a start whose warnings were cut short shows the ones it has, and only a true mark counts", async (t) => {
  const core = warnedCore();
  core.startWarned = { warnings: ["niwa: warning: x"], warnings_cut_short: true };
  await withPage(t, core, async (root) => {
    await startOne(root);
    assert.deepEqual(said(root), ["niwa printed warnings as it started this session.", "niwa: warning: x", MAY_BE_MISSING]);
  });
  for (const mark of [false, "true", 1, null]) {
    const other = warnedCore();
    other.startWarned = { warnings_cut_short: mark };
    await withPage(t, other, async (root) => {
      await startOne(root);
      assert.equal(title(root), "fresh");
      assert.equal(startWarnings(root).length, 0, String(mark));
    });
  }
});

// holdStart keeps core's next start waiting for its answer until the
// function it returns is called.
function holdStart(core: FakeCore): () => Promise<void> {
  let answer = () => {};
  core.startAnswer = new Promise<void>((resolve) => {
    answer = resolve;
  });
  return async () => {
    answer();
    await settle();
  };
}

// What the person picks after Start stays (bunki#112): a session, or the home
// view, isn't taken away when the start is answered.
test("a session picked while a start waits for its answer stays open, and the start's warnings show once the new session is opened", async (t) => {
  const core = warnedCore();
  core.startWarned = { warnings: ["niwa: warning: x"] };
  const answer = holdStart(core);
  await withPage(t, core, async (root) => {
    await startOne(root);
    assert.equal(view(root), "form", "the start isn't answered yet");
    await click(row(root, "busy"));
    await answer();

    assert.equal(view(root), "conversation");
    assert.equal(title(root), "busy", "the page keeps that choice");
    assert.deepEqual(current(root).filter((c) => c.startsWith("row:")), ["row:busy"]);
    assert.ok(!shownStarted(root), "nothing about the start over the picked session");
    assert.equal(startWarnings(root).length, 0, "nor its warnings");

    await click(row(root, "fresh"));
    assert.equal(title(root), "fresh");
    assert.match(one(startWarnings(root), "the start's warnings").textContent, /niwa: warning: x/);
  });
});

test("the home view, gone to while a start waits for its answer, stays", async (t) => {
  const core = warnedCore();
  const answer = holdStart(core);
  await withPage(t, core, async (root) => {
    await startOne(root);
    await click(wordmark(root));
    await answer();
    assert.equal(view(root), "home");
    assert.ok(row(root, "fresh"), "the new session is listed");
  });
});

test("a person on the form when a start is answered goes to the new session, having left and come back too", async (t) => {
  for (const wander of [false, true]) {
    const core = warnedCore();
    const answer = holdStart(core);
    await withPage(t, core, async (root) => {
      await startOne(root);
      if (wander) {
        await click(row(root, "busy"));
        await click(button(rail(root), NEW_SESSION));
      }
      assert.equal(view(root), "form");
      await answer();
      assert.equal(view(root), "conversation");
      assert.equal(title(root), "fresh");
      assert.ok(shownStarted(root), main(root).textContent);
    });
  }
});

test("a start that names no session leaves a picked session open, with the Started notice", async (t) => {
  const core = warnedCore();
  core.startId = undefined;
  const answer = holdStart(core);
  await withPage(t, core, async (root) => {
    await startOne(root);
    await click(row(root, "busy"));
    await answer();
    assert.equal(view(root), "conversation");
    assert.equal(title(root), "busy");
    assert.ok(shownStarted(root), main(root).textContent);
  });
});

test("with no storage, or no session named, a start's warnings still show in this load", async (t) => {
  const core = warnedCore();
  core.startWarned = { warnings: ["niwa: warning: x"] };
  await withPage(t, core, async (root) => {
    await startOne(root);
    assert.equal(title(root), "fresh");
    one(startWarnings(root), "warnings notice with no storage");
  });
  const unnamed = new FakeCore();
  unnamed.startId = undefined;
  unnamed.startWarned = core.startWarned;
  await withPage(t, unnamed, async (root) => {
    await startOne(root);
    assert.equal(view(root), "home");
    await click(button(one(startWarnings(root), "warnings notice over the home view"), "Dismiss"));
    assert.equal(startWarnings(root).length, 0);
  });
});

test("a start that names no session clears the notice of the one before it, though it has no warnings", async (t) => {
  const core = new FakeCore();
  core.startId = undefined;
  core.startWarned = { warnings: ["niwa: warning: x"] };
  await withPage(t, core, async (root) => {
    await startOne(root);
    one(startWarnings(root), "warnings notice over the home view");
    core.startWarned = {};
    await startOne(root);
    assert.equal(startWarnings(root).length, 0);
  });
});

test("the browser keeps the last 20 starts' warnings, and reads anything malformed as none", (t) => {
  const items = new Map<string, string>();
  withStorage(t, items);
  for (let i = 0; i <= 20; i++) {
    keepWarnings(`s${i}`, { lines: [`niwa: warning: ${i}`], leftOut: 0 });
  }
  const kept = keptWarnings().map((k) => k.id);
  assert.equal(kept.length, 20);
  assert.equal(kept[0], "s20");
  assert.ok(!kept.includes("s0"));
  for (const bad of ["{", "{}", "null", '[null, 1, {"id":""}, {"id":"a"}, {"id":"a","lines":[1],"leftOut":-1}]']) {
    items.set(START_WARNINGS_KEY, bad);
    assert.deepEqual(keptWarnings(), [], bad);
  }
});

// The bundled files hold Latin and the wordmark's two characters. A name
// with any other character is still the row's name, drawn by the next face
// of the stack, which ends in a generic family; the rest of the row is as
// for any session. What face a host draws it in isn't checked here.
test("a session named with a character outside the bundled typefaces shows that name, the rest of its row unchanged", async (t) => {
  const core = new FakeCore();
  const created = ago(3);
  core.tasks = [task("cat", { name: "猫", mark: "your_turn", created }), task("plain", { name: "plain", mark: "your_turn", created })];
  await withPage(t, core, async (root) => {
    const name = "猫";
    const shape = (e: FakeElement) => elements(e).map((c) => `${c.localName}.${c.className}`);
    const rest = (e: FakeElement) => e.textContent.replace(name, "").replace("plain", "");
    for (const [what, cat, plain] of [
      ["row", row(root, name), row(root, "plain")],
      ["band entry", bandEntry(root, name), bandEntry(root, "plain")],
    ] as const) {
      assert.ok(cat.textContent.includes(name), `${what}: ${cat.textContent}`);
      assert.deepEqual(shape(cat), shape(plain), `${what}: the same parts as any session's`);
      assert.equal(rest(cat), rest(plain), `${what}: the mark's word, the workspace and the age are unchanged`);
    }
    assert.ok(homeEntries(root).some((e) => e.textContent.includes(name)));
    await click(row(root, name));
    assert.equal(title(root), name);
  });
  const tokens = readTokens(readFileSync("src/tokens.css", "utf8"), "src/tokens.css");
  assert.match(tokens.light.get("--f-ui")?.value ?? "", /,\s*sans-serif$/, "the interface stack ends in a generic family");
  assert.match(tokens.light.get("--f-display")?.value ?? "", /,\s*serif$/);
  assert.match(tokens.light.get("--f-mono")?.value ?? "", /,\s*monospace$/);
});

test("what was typed and chosen in the form is still there after going home or selecting a session", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("turn", { mark: "your_turn" })];
  await withPage(t, core, async (root) => {
    await click(button(rail(root), NEW_SESSION));
    await choose(byId(root, "new-task-workspace"), OTHER);
    await type(byId(root, "new-task-name"), "notes");
    await choose(byId(root, "new-task-run-as"), "shirabe:work-on");
    await type(byId(root, "new-task-text"), "Tidy the notes.");

    const kept = () => {
      assert.equal(selectedValue(byId(root, "new-task-workspace")), OTHER);
      assert.equal(Reflect.get(byId(root, "new-task-name"), "value"), "notes");
      assert.equal(selectedValue(byId(root, "new-task-run-as")), "shirabe:work-on");
      assert.equal(Reflect.get(byId(root, "new-task-text"), "value"), "Tidy the notes.");
    };
    kept();
    const name = byId(root, "new-task-name");

    await esc(main(root));
    assert.equal(view(root), "home");
    assert.equal(shown(name), false, "hidden, the field is out of the tab order");
    await click(button(home(root), NEW_SESSION));
    kept();
    assert.equal(byId(root, "new-task-name"), name, "the same field, never remounted");

    await click(row(root, "turn"));
    assert.equal(view(root), "conversation");
    assert.equal(shown(name), false);
    await click(button(rail(root), NEW_SESSION));
    kept();

    await click(wordmark(root));
    await click(button(rail(root), NEW_SESSION));
    kept();
    assert.deepEqual(core.changes(), []);
  });
});

test("a make whose end bunki couldn't read brings the form back, saying the workspace may be partly made", async (t) => {
  const core = new FakeCore();
  const ended: MakeLast = {
    id: RECORD_ID,
    kind: "make",
    result: "unreadable",
    reason: "",
    sentence: "",
    detail: "",
    name: "acme",
    folder: "/ws/acme",
    repos: [],
  };
  core.makes = [running(run()), { schema: "bunki.makes/v1", current: null, last: ended, records: [] }];
  await withPage(t, core, async (root) => {
    await click(button(rail(root), NEW_SESSION));
    await tick(t, MAKE_POLL_MS);
    assert.ok(form(root).textContent.includes(UNREADABLE_END), form(root).textContent);
    assert.ok(shown(byId(root, "new-task-text")));
  });
});

test("while a workspace is being made the new-session view shows its progress and no form, and a session still opens", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("turn", { mark: "your_turn" })];
  core.makes = [running(run())];
  await withPage(t, core, async (root) => {
    await click(button(rail(root), NEW_SESSION));
    assert.equal(view(root), "form");
    assert.ok(form(root).textContent.includes(STARTING_SENTENCE), form(root).textContent);
    assert.deepEqual(
      elements(form(root))
        .filter((e) => ["form", "textarea", "input", "select", "button"].includes(e.localName))
        .map((e) => e.textContent),
      [],
      "nothing to fill in or press",
    );
    await click(row(root, "turn"));
    assert.equal(view(root), "conversation");
  });
});

const RECORD_ID = "0123456789abcdef";
const api: MakeRepo = { name: "api", state: "cloned", reason: "", detail: "" };
const webFailed: MakeRepo = { name: "web", state: "failed", reason: "unreachable", detail: "fatal: repository not found", sentence: "niwa couldn't reach this repository." };

function run(extra: Partial<MakeRun> = {}): MakeRun {
  return { id: RECORD_ID, kind: "make", name: "acme", folder: "/ws/acme", listed: false, steps: [], repos: [], ...extra };
}

function running(r: MakeRun): Makes {
  return { schema: "bunki.makes/v1", current: r, last: null, records: [] };
}

test("a make goes on reporting while the form is hidden, and a repository that failed can still be retried", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("turn", { mark: "your_turn" })];
  core.makes = [noMakes()];
  await withPage(t, core, async (root) => {
    await click(button(rail(root), NEW_SESSION));
    await click(button(form(root), "Make a workspace"));
    await type(byId(root, "make-name"), "acme");
    await type(byId(root, "make-repos"), "host/acme/api.git\nhost/acme/web.git");
    await type(byId(root, "make-folder"), "/ws/acme");

    const record: MakeRecord = {
      id: RECORD_ID,
      name: "acme",
      folder: "/ws/acme",
      listed: true,
      repos: [api, webFailed],
      running: "",
      retry_repo: "",
      no_retry: "",
      no_retry_sentence: "",
      last: null,
    };
    const ended: MakeLast = {
      id: RECORD_ID,
      kind: "make",
      result: "not-finished",
      reason: "not-cloned",
      sentence: "",
      detail: "",
      name: "acme",
      folder: "/ws/acme",
      repos: [api, webFailed],
    };
    core.makes = [
      running(run({ steps: [{ name: "config", state: "running" }] })),
      running(
        run({
          listed: true,
          steps: [
            { name: "config", state: "done" },
            { name: "clone", state: "running" },
          ],
          repos: [api, { name: "web", state: "cloning", reason: "", detail: "" }],
        }),
      ),
      { schema: "bunki.makes/v1", current: null, last: ended, records: [record] },
    ];
    await dispatch(
      one(
        elements(form(root)).filter((e) => e.localName === "form"),
        "make form",
      ),
      new FakeEvent("submit"),
    );
    assert.deepEqual(core.changes(), ["POST /api/makes"]);
    assert.ok(form(root).textContent.includes(STARTING_SENTENCE), form(root).textContent);

    // Home, with the make running: the form goes on reading it every second.
    await click(wordmark(root));
    assert.equal(view(root), "home");
    const readsBefore = core.count("GET /api/makes");
    await tick(t, MAKE_POLL_MS);
    assert.equal(core.count("GET /api/makes"), readsBefore + 1, "read while hidden");

    // Back: the make's state now, not the one the form was left in.
    await click(button(rail(root), NEW_SESSION));
    assert.equal(view(root), "form");
    assert.ok(!form(root).textContent.includes(STARTING_SENTENCE), form(root).textContent);
    assert.ok(form(root).textContent.includes("Writing the configuration running"), form(root).textContent);

    // A session's conversation hides it as going home does.
    await click(row(root, "turn"));
    assert.equal(view(root), "conversation");
    await tick(t, MAKE_POLL_MS);
    await tick(t, MAKE_POLL_MS);
    assert.equal(core.count("GET /api/makes"), readsBefore + 3);

    // The make ended, one repository not cloned, while nobody looked.
    await click(button(rail(root), NEW_SESSION));
    assert.equal(title(root), "Workspace not finished");
    assert.ok(form(root).textContent.includes("web failed"), form(root).textContent);
    assert.ok(form(root).textContent.includes("niwa couldn't reach this repository."), form(root).textContent);
    assert.ok(!form(root).textContent.includes("Writing the configuration"), form(root).textContent);

    core.makes = [running(run({ kind: "retry", repo: "web", listed: true, steps: [{ name: "clone", state: "running" }], repos: [api, { name: "web", state: "cloning", reason: "", detail: "" }] }))];
    await click(button(form(root), RETRY));
    assert.deepEqual(core.changes(), ["POST /api/makes", `POST /api/makes/${RECORD_ID}/retry`]);
    assert.equal(core.bodies[core.bodies.length - 1], '{"repo":"web"}');
    assert.ok(form(root).textContent.includes("Retrying web in acme"), form(root).textContent);

    // The retry is followed while hidden too.
    await esc(main(root));
    assert.equal(view(root), "home");
    await tick(t, MAKE_POLL_MS);
    await click(button(home(root), NEW_SESSION));
    assert.ok(form(root).textContent.includes("web cloning"), form(root).textContent);
  });
});

test("the rail has its workspace names on a first load, the form never opened", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("a"), task("x", { workspace_root: OTHER })];
  await withPage(t, core, async (root) => {
    assert.equal(view(root), "home");
    assert.ok(one(byClass(root, "form-view"), "form's place").hasAttribute("hidden"));
    const groups = elements(rail(root))
      .filter((e) => e.localName === "section" && e.hasClass("tree-group"))
      .map((g) => g.getAttribute("aria-label"));
    assert.deepEqual(groups, ["tsuku", "koto"], "niwa's names, not the last element of each path");
    assert.equal(core.count("GET /api/workspaces"), 1, "the hidden form's one read");
  });
});

// focusable are the controls Tab stops at, in the order the page draws them,
// which is the order Tab takes: only the list's edge, a separator, has a tab
// index above -1, and it's 0.
function focusable(root: FakeElement): FakeElement[] {
  return elements(root).filter(
    (e) => (["button", "input", "select", "textarea", "a"].includes(e.localName) || e.getAttribute("tabindex") === "0") && !e.hasAttribute("disabled") && shown(e),
  );
}

test("Tab goes from the wordmark through the rail's button, the control, the band and the rows, then into the main area", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("turn", { mark: "your_turn" }), task("asks", { mark: "waiting" }), task("busy")];
  await withPage(t, core, async (root) => {
    const check = (what: string) => {
      const order = focusable(root);
      const named = (text: string) =>
        one(
          order.filter((e) => e.textContent === text && !main(root).contains(e)),
          text,
        );
      const edge = one(
        elements(root).filter((e) => e.getAttribute("role") === "separator"),
        "the list's edge",
      );
      assert.equal(edge.getAttribute("tabindex"), "0");
      const buttons = [wordmark(root), one(byClass(root, "rail-fold"), "fold button"), named(NEW_SESSION), named("Tree"), named("Flat"), ...bandButtons(root), ...rows(root)];
      const expected = [...buttons, edge];
      assert.equal(bandButtons(root).length, 2);
      assert.equal(rows(root).length, 3);
      const at = expected.map((e) => order.indexOf(e));
      assert.ok(!at.includes(-1), `${what}: every one is a Tab stop`);
      assert.deepEqual(
        at,
        [...at].sort((a, b) => a - b),
        `${what}: in order`,
      );
      assert.equal(at[0], 0, `${what}: the wordmark is the first stop`);
      const inMain = order.filter((e) => main(root).contains(e));
      assert.ok(inMain.length > 0, `${what}: the main area has controls`);
      for (const e of inMain) {
        assert.ok(order.indexOf(e) > Math.max(...at), `${what}: ${e.textContent} comes after the rail`);
      }
      // Each is a plain button: Tab reaches it and Enter and Space press it.
      for (const b of [...buttons, ...byClass(main(root), "home-entry"), ...byClass(main(root), "primary")]) {
        assert.equal(b.localName, "button", b.textContent);
        assert.equal(b.getAttribute("type"), "button", b.textContent);
        assert.equal(b.hasAttribute("tabindex"), false, b.textContent);
        assert.equal(b.getAttribute("role"), null, b.textContent);
      }
      for (const e of elements(root)) {
        const index = e.getAttribute("tabindex");
        assert.ok(
          index === null || (index === "-1" && e === main(root)) || e === edge,
          `${what}: only the main area, which is no Tab stop, and the list's edge carry a tab index`,
        );
      }
    };
    check("home");
    assert.equal(byClass(main(root), "home-entry").length, 2);
    await click(row(root, "turn"));
    check("a conversation");
    await click(button(rail(root), NEW_SESSION));
    check("the form");
    // Hidden, the form's fields are no Tab stop.
    await click(wordmark(root));
    assert.equal(focusable(root).filter((e) => ["input", "select", "textarea"].includes(e.localName)).length, 0);
  });
});

test("a permission card shows in place on the home view and in its session's conversation, and Esc on one of its buttons goes home", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("asks", { mark: "waiting" }), task("busy")];
  core.cards.set("asks", { id: "r1", tool: "Bash", text: "rm -rf build", raised_at: new Date().toISOString(), shortened: false, touches_bunki: false });
  await withPage(t, core, async (root) => {
    assert.equal(byClass(main(root), "permission-card").length, 1, "in place on the home view");
    assert.deepEqual(
      homeEntries(root).map((e) => [part(e, "home-name"), part(e, "mark-word")]),
      [["asks", "Waiting on you"]],
    );

    await click(one(homeEntries(root), "entry"));
    const card = one(byClass(main(root), "permission-card"), "card");
    const deny = one(
      elements(card).filter((e) => e.localName === "button" && e.textContent === "Deny"),
      "Deny",
    );
    await esc(deny);
    assert.equal(view(root), "home");
    assert.equal(byClass(main(root), "permission-card").length, 1, "home shows it in place again");
    assert.deepEqual(core.changes(), [], "Esc answers nothing");

    // Not beside the form either.
    await click(button(rail(root), NEW_SESSION));
    assert.equal(view(root), "form");
    assert.equal(byClass(root, "permission-card").length, 0);

    // The card's own controls still work.
    await click(row(root, "asks"));
    const again = one(byClass(main(root), "permission-card"), "card");
    await click(elements(again).find((e) => e.localName === "button" && e.textContent === "Allow once"));
    assert.deepEqual(core.changes(), ["POST /api/tasks/asks/requests/r1"]);
  });
});

test("when a change of view takes the focused control with it, focus goes to the main area", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("turn", { mark: "your_turn" })];
  await withPage(t, core, async (root) => {
    let focused = 0;
    Reflect.set(main(root), "focus", () => {
      focused++;
    });
    // The fake document's focused element is always its body, as a browser's
    // is once the focused control has been removed.
    await click(one(homeEntries(root), "entry"));
    assert.equal(focused, 1, "the entry went with the home view");
    await esc(main(root));
    assert.equal(focused, 2);
    await click(button(home(root), NEW_SESSION));
    assert.equal(focused, 3);

    // A control that's still on the page keeps focus.
    const kept = row(root, "turn");
    dom.document.activeElement = kept;
    try {
      await click(kept);
      assert.equal(view(root), "conversation");
      assert.equal(focused, 3);
    } finally {
      dom.document.activeElement = dom.document.body;
    }
    // A control of the form is still the focused one just after the form is
    // hidden, until the browser next draws; focus is taken from it too.
    await esc(main(root));
    assert.equal(focused, 4);
    await click(button(home(root), NEW_SESSION));
    assert.equal(focused, 5);
    dom.document.activeElement = form(root);
    try {
      await esc(main(root));
      assert.equal(view(root), "home");
      assert.equal(focused, 6, "focus stayed on a control of the hidden form");
    } finally {
      dom.document.activeElement = dom.document.body;
    }
    // A refresh is no change of view.
    await tick(t, POLL_MS);
    assert.equal(focused, 6);
  });
});

// In a window 480 pixels wide the list is folded into the bar, which leaves an
// entry of the home view 360 pixels. The name asks for no more than that, and
// what doesn't fit beside it goes to the next line rather than narrow it. The
// 360 below is what the page has today, not a rule.
test("in a window 480 pixels wide a session's name has the width it asks for and is never broken inside a word", async (t) => {
  const WINDOW = 480;
  const REM = 16;
  const rules = readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css").filter(
    (n): n is Extract<CssNode, { type: "rule" }> => n.type === "rule" && n.media === null,
  );
  const value = (selector: string, property: string) =>
    rules
      .filter((r) => r.selectors.includes(selector))
      .flatMap((r) => r.declarations)
      .filter((d) => d.property === property)
      .at(-1)?.value;
  const left = frameOf(WINDOW, USUAL, false).column;
  // The main area's padding is --s-4 and an entry's --s-1, on both sides.
  const room = WINDOW - left - 2 * 16 - 2 * 4;
  assert.equal(room, 360);
  const basis = /^1 1 (\d+)rem$/.exec(value(".home-name", "flex") ?? "");
  assert.ok(basis !== null, `the name asks for a width: ${value(".home-name", "flex")}`);
  assert.ok(Number(basis[1]) * REM <= room, "the width it asks for is there");
  assert.ok(Number(basis[1]) * REM >= 136, "it asks for enough that its neighbours go to the next line rather than narrow it");
  for (const line of [".home-entry", ".home-tree-heading"]) {
    assert.equal(value(line, "flex-wrap"), "wrap", line);
  }
  assert.equal(value(".home-name", "overflow-wrap"), undefined, "a name wraps between words only");
  assert.equal(value(".home-name", "word-break"), undefined);
  assert.equal(value(".home-name", "overflow"), "hidden");
  assert.equal(value(".home-name", "text-overflow"), "ellipsis");

  const name = "averylongsessionnamewithnoplacetobreakit";
  const core = new FakeCore();
  core.tasks = [task(name, { mark: "your_turn" }), task("asks", { mark: "waiting", wait: { kind: "permission", card: true } })];
  await withPage(t, core, async (root) => {
    const names = byClass(home(root), "home-name");
    assert.ok(names.length >= 3, "an entry's name, a tree heading's and its item's");
    for (const n of names) {
      assert.equal(n.getAttribute("title"), n.textContent, "a name that's cut is whole in its title");
    }
  });
});

// What the browser computes is checked in the installed-app test. Here the
// stylesheet's own rules are read, so a rule that drops the outline, gives
// the third column its width back or puts gold on the home view fails
// without a window.
test("the stylesheet: outlines, the two columns, the title's size, and no gold on the wordmark or the home view", () => {
  const STYLES = "src/styles.css";
  type Rule = Extract<CssNode, { type: "rule" }>;
  const rules = readStylesheet(readFileSync(STYLES, "utf8"), STYLES).filter((n): n is Rule => n.type === "rule");
  // value is what the last rule with exactly this selector, outside any
  // media condition, gives the property.
  const value = (selector: string, property: string): string | undefined => {
    let found: string | undefined;
    for (const r of rules) {
      if (r.media === null && r.selectors.includes(selector)) {
        for (const d of r.declarations) {
          if (d.property === property) {
            found = d.value;
          }
        }
      }
    }
    return found;
  };

  // The keyboard's outline: 2 pixels of the accent everywhere, and the
  // rail's ink on the rail and the top bar, where the accent wouldn't show.
  const outline = /^(\d+(?:\.\d+)?)px solid var\(--accent\)$/.exec(value(":focus-visible", "outline") ?? "");
  assert.ok(outline !== null, "the page-wide outline is a solid accent line");
  assert.ok(Number(outline[1]) >= 2, "at least 2 pixels wide");
  assert.equal(value(".tasks :focus-visible", "outline-color"), "var(--rail-ink)");
  assert.equal(value(".topbar :focus-visible", "outline-color"), "var(--rail-ink)");
  for (const r of rules) {
    for (const d of r.declarations) {
      if (d.property === "outline" || d.property === "outline-width" || d.property === "outline-style") {
        // The main area takes focus only from the page, to hand it on.
        assert.ok(
          !/^(none|0)\b/.test(d.value) || r.selectors.every((s) => s === ".main:focus"),
          `${r.selectors.join(", ")} takes the outline away`,
        );
      }
    }
  }
  assert.equal(value(".main:focus", "outline"), "none");
  assert.equal(value(".main:focus-visible", "outline"), undefined);

  // Two columns: the third takes no space.
  const columns = value(".layout", "grid-template-columns") ?? "";
  assert.match(columns, /^\d+rem minmax\(0, 1fr\)$/, "the rail, then the main area taking the rest");
  assert.equal(value(".context", "display"), "none");
  // The form's place is hidden by the attribute alone; a display rule on it
  // would show the form beside a conversation.
  for (const r of rules) {
    if (r.selectors.some((s) => /\.form-view(?![-\w])/.test(s))) {
      assert.ok(!r.declarations.some((d) => d.property === "display"), "no rule sets the form's place's display");
    }
  }

  // The selected session's title.
  assert.equal(value(".conversation h2", "font-size"), "var(--t-name)");
  assert.equal(value(".conversation h2", "line-height"), "var(--lh-name)");
  const tokens = readTokens(readFileSync("src/tokens.css", "utf8"), "src/tokens.css");
  const token = (name: string) => tokens.light.get(name)?.value;
  assert.equal(token("--t-name"), "17px");
  assert.equal(token("--lh-name"), "24px");

  // No gold on the wordmark or on anything of the home view's own. An
  // entry's mark is gold through the mark's own classes, not these.
  // The gold tokens are the ones the lint holds to its list of classes.
  const gold = /var\(--(?:waiting(?:-[a-z0-9-]+)?|on-waiting-fill|rail-waiting(?:-[a-z0-9-]+)?)\)/;
  const own = /\.(?:wordmark|topbar|home|rail-new|primary)(?![\w])|\.home-/;
  let seen = 0;
  let goldElsewhere = 0;
  for (const r of rules) {
    const mine = r.selectors.some((s) => own.test(s));
    if (mine) {
      seen++;
    }
    for (const d of r.declarations) {
      if (gold.test(d.value)) {
        assert.ok(!mine, `${r.selectors.join(", ")} sets ${d.property} to a gold token`);
        goldElsewhere++;
      }
    }
  }
  assert.ok(seen >= 8, "the rules were found");
  // The pattern does find gold where the sheet has it, on the marks and the
  // band, so the check above can fail.
  assert.ok(goldElsewhere >= 2, "the pattern found none of the stylesheet's gold");
  for (const name of ["--waiting", "--rail-waiting", "--on-waiting-fill"]) {
    assert.ok(token(name) !== undefined, `${name} is no longer a token`);
    assert.match(`var(${name})`, gold);
  }
  assert.equal(value(".wordmark", "font-family"), "var(--f-display)");
  assert.equal(value(".wordmark", "color"), "var(--rail-ink)");
});

test("until the first lineage read answers, the home view holds what waits as the band does, and counts only what works", async () => {
  const tasks = [task("manager"), task("worker", { mark: "your_turn" })];
  const noop = () => {};
  const pending: LineageByRoot = new Map();
  await mounted(
    <main>
      <Home list={doc(tasks)} rail={railFor(doc(tasks), { lineage: pending })} onSelect={noop} onNew={noop} />
    </main>, async (root) => {
    assert.equal(part(home(root), "home-counts"), "1 working");
    assert.equal(part(home(root), "home-empty"), BAND_READING);
    assert.deepEqual(homeEntries(root), []);
  });
  const read: LineageByRoot = new Map<string, RootLineage>([[WS, { state: "ok", links: [{ id: "worker", parent: "manager" }] }]]);
  await mounted(
    <main>
      <Home list={doc(tasks)} rail={railFor(doc(tasks), { lineage: read })} onSelect={noop} onNew={noop} />
    </main>, async (root) => {
    assert.equal(part(home(root), "home-counts"), "1 working · 0 waiting on you");
    assert.equal(part(home(root), "home-empty"), BAND_EMPTY);
  });
  assert.equal(countsLine(1, null), "1 working");
});

test("the home view shows a Waiting session's permission card in place, and it goes once answered", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("asks", { mark: "waiting", wait: { kind: "permission", card: true } }), task("asked", { mark: "waiting", wait: { kind: "question", card: false } }), task("busy")];
  core.cards.set("asks", { id: "r1", tool: "Bash", text: "rm -rf build", raised_at: new Date().toISOString(), shortened: false, touches_bunki: false });
  await withPage(t, core, async (root) => {
    assert.equal(view(root), "home");
    const cards = byClass(home(root), "permission-card");
    assert.equal(cards.length, 1, "one card, for the session that has one");
    const card = cards[0] as FakeElement;
    assert.ok(card.textContent.includes("rm -rf build"), card.textContent);
    // It sits in the entry of the session it belongs to.
    const item = card.parentNode?.parentNode as FakeElement;
    assert.equal(part(item, "home-name"), "asks");
    assert.equal(core.count("GET /api/tasks/busy/conversation"), 0, "a working session's conversation isn't read");

    await click(elements(card).find((e) => e.localName === "button" && e.textContent === "Allow once"));
    assert.deepEqual(core.changes(), ["POST /api/tasks/asks/requests/r1"], "answered from the home view");
    core.cards.delete("asks");
    await tick(t, POLL_MS);
    assert.equal(byClass(home(root), "permission-card").length, 0, "the card goes once the request has ended");
    assert.equal(view(root), "home", "answering it doesn't leave home");
  });
});

test("the home view shows each session at its turn with its closing message's last line, read again on each tick", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("turn", { mark: "your_turn" }), task("quiet", { mark: "your_turn", created: ago(1) })];
  core.items.set("turn", [
    { id: "p1", kind: "prompt", text: "Write the guide.", request: true },
    { id: "c1", kind: "closing", text: "An old answer." },
    { id: "p2", kind: "prompt", text: "Go on." },
    { id: "b1", kind: "burst", calls: 2, tools: ["Read"] },
    { id: "c2", kind: "closing", text: "The first draft is pushed.\n\nTell me which of the three install paths to lead with.\n\n" },
  ]);
  await withPage(t, core, async (root) => {
    const line = (name: string) => part(one(homeEntries(root).filter((e) => part(e, "home-name") === name), name), "home-line");
    assert.equal(line("turn"), "Tell me which of the three install paths to lead with.");
    assert.equal(line("quiet"), null, "no closing message, no line");

    core.items.set("quiet", [{ id: "c1", kind: "closing", text: "Done. Merge it?" }]);
    await tick(t, POLL_MS);
    assert.equal(line("quiet"), "Done. Merge it?", "a new closing message shows on the next tick");
  });
});

test("with the core taking two conversation reads at a time, every session at its turn shows its closing line", async (t) => {
  const core = new FakeCore();
  core.slots = 2;
  const names = ["one", "two", "three", "four", "five", "six"];
  core.tasks = names.map((name) => task(name, { mark: "your_turn" }));
  for (const name of names) {
    core.items.set(name, [{ id: "c1", kind: "closing", text: `Ready, ${name}?` }]);
  }
  await withPage(t, core, async (root) => {
    const lines = () => names.map((name) => part(one(homeEntries(root).filter((e) => part(e, "home-name") === name), name), "home-line"));
    await tick(t, POLL_MS);
    assert.deepEqual(
      lines(),
      names.map((name) => `Ready, ${name}?`),
      `every closing line shows, the core answering 503 at once to ${core.refused} reads`,
    );
    assert.equal(core.refused, 0, "no conversation read answered 503");
  });
});

test("closingLine is the last line with words of the last closing message", () => {
  const conv = (items: Item[], status: "ok" | "unreadable" = "ok") => ({ schema: "bunki.conversation/v1" as const, task: { id: "t", name: "t" }, status, items });
  assert.equal(closingLine(undefined), "");
  assert.equal(closingLine(conv([])), "");
  assert.equal(closingLine(conv([{ id: "c", kind: "closing", text: "  one\n two  \n\n" }])), "two");
  assert.equal(closingLine(conv([{ id: "c", kind: "closing", text: "first" }, { id: "n", kind: "no_closing" }])), "first", "the last closing message there is");
  assert.equal(closingLine(conv([{ id: "c", kind: "closing", text: "first" }, { id: "d", kind: "closing", text: "  \n" }])), "first", "one with no words is passed over");
  assert.equal(closingLine(conv([{ id: "c", kind: "closing", text: "x" }], "unreadable")), "");
  assert.equal(closingLine(conv([{ id: "c", kind: "closing", text: "first" }, { id: "line@9", kind: "omitted" }])), "", "a part left out after it may hold a later one");
  assert.equal(closingLine(conv([{ id: "line@9", kind: "omitted" }, { id: "c", kind: "closing", text: "first" }])), "first", "one before it changes nothing");
});

// The line reads as the conversation shows the message, not as the agent
// typed it: whatever Markdown ends the message, its marks don't show. Each
// ending is its own test, so each shows failing or passing on its own.
const MARKED_ENDINGS: { what: string; text: string; line: string }[] = [
  {
    what: "a table row shows its cells, not its pipes",
    text: "The sweep is done.\n\n| Range | Result |\n|---|---|\n| 40–50 | all succeeded |\n| 51–62 | 0 of 12 succeeded |\n",
    line: "51–62 · 0 of 12 succeeded",
  },
  { what: "a table with no rows shows its head", text: "| Only | Head |\n|:--|--:|", line: "Only · Head" },
  { what: "a list item shows without its marker", text: "Two ways on:\n\n- Merge the first one\n- Tell me which path to lead with", line: "Tell me which path to lead with" },
  { what: "an ordered item shows without its number", text: "Next:\n\n1. Rebase\n2. Merge it?", line: "Merge it?" },
  { what: "emphasis shows without its marks", text: "Done.\n**Merge it?** Or _wait_ for ~~CI~~ review.", line: "Merge it? Or wait for CI review." },
  { what: "a code span shows without its backticks", text: "Run `make test` and tell me what it says.", line: "Run make test and tell me what it says." },
  { what: "a code block shows its last line, not the closing fence", text: "Here it is:\n\n```sh\nmake test\ngo vet ./...\n```\n", line: "go vet ./..." },
  { what: "a link shows its words", text: "Read [the guide](https://example.com/guide) first.", line: "Read the guide first." },
  { what: "a quote shows without its mark", text: "> Ship it?", line: "Ship it?" },
  { what: "a heading shows without its hashes", text: "## Merge it?", line: "Merge it?" },
  { what: "a rule has no words and is passed over", text: "Merge it?\n\n---\n", line: "Merge it?" },
];

for (const { what, text, line } of MARKED_ENDINGS) {
  test(`closingLine reads as text: ${what}`, () => {
    assert.equal(closingLine({ schema: "bunki.conversation/v1", task: { id: "t", name: "t" }, status: "ok", items: [{ id: "c", kind: "closing", text }] }), line);
  });
}

test("the home view shows a closing message's last table row as text", async (t) => {
  const core = new FakeCore();
  core.tasks = [task("turn", { mark: "your_turn" })];
  core.items.set("turn", [{ id: "c1", kind: "closing", text: "| Range | Result |\n| --- | --- |\n| 51–62 | 0 of 12 succeeded |" }]);
  await withPage(t, core, async (root) => {
    assert.equal(part(one(homeEntries(root), "turn"), "home-line"), "51–62 · 0 of 12 succeeded");
  });
});

test("the home view lists under Turn ended only a top whose wait is the person's turn or can't be told yet", async () => {
  const kinds: SessionWait["kind"][] = ["next", "owner_turn", "unarmed", "cant_tell", "pending", "other", "need"];
  const tasks = kinds.map((k, i) => task(`top-${k}`, { mark: "your_turn", created: ago(i + 1) }));
  const waits = new Map(kinds.filter((k) => k !== "pending").map((k): [string, SessionWait] => [`top-${k}`, { kind: k }]));
  const lineage: LineageByRoot = new Map<string, RootLineage>([[WS, { state: "ok", links: [] }]]);
  const noop = () => {};
  await mounted(
    <main>
      <Home list={doc(tasks)} rail={railFor(doc(tasks), { lineage, waits })} onSelect={noop} onNew={noop} />
    </main>,
    async (root) => {
      const turn = one(byClass(home(root), "home-turn-entries"), "Turn ended list");
      assert.deepEqual(
        byClass(turn, "home-name").map((e) => e.textContent),
        ["top-next", "top-owner_turn", "top-unarmed", "top-cant_tell", "top-pending"],
        "a top armed on something else, or on a need, isn't listed",
      );
      assert.equal(part(home(root), "home-counts"), "0 working · 0 waiting on you");
    },
  );
});

test("the home view draws each need as a labelled group Tab reaches, with its stop mark, or saying it can't tell", async () => {
  const need = (identity: string, name: string): Need => ({
    identity,
    need_kind: "review",
    text: `Text ${identity}`,
    shortened: false,
    notify_text: `Text ${identity}`,
    choices: [],
    age_seconds: 120,
    raised_by: { name },
  });
  const tasks = [task("top")];
  const needs: NeedsByTop = new Map([["top", { state: "ok", needs: [need("free", "anchor-f"), need("held", "anchor-h"), need("blind", "anchor-b")], unread: false, familyUnread: false }]]);
  const read = (blocking: boolean, identity: string): WaitRead => ({
    state: "read",
    doc: { status: "ok", armed: true, needs: [{ identity, need_kind: "review", blocking }] },
    at: Date.now(),
  });
  const raisers = new Map<string, WaitRead>([
    [raiserKey("top", "anchor-f"), read(false, "free")],
    [raiserKey("top", "anchor-h"), read(true, "held")],
    [raiserKey("top", "anchor-b"), { state: "failed" }],
  ]);
  const lineage: LineageByRoot = new Map<string, RootLineage>([[WS, { state: "ok", links: [] }]]);
  const noop = () => {};
  await mounted(
    <main>
      <Home list={doc(tasks)} rail={railFor(doc(tasks), { lineage, needs, raisers })} onSelect={noop} onNew={noop} />
    </main>,
    async (root) => {
      const items = byClass(home(root), "home-need");
      const name = (e: FakeElement) =>
        (e.getAttribute("aria-labelledby") ?? "")
          .split(" ")
          .map((id) => one(elements(root).filter((x) => x.getAttribute("id") === id), id).textContent)
          .join(" ");
      assert.deepEqual(items.map(name), ["Review Session is stopped on this Text held", "Review Session isn't stopped on this Text free", "Review Text blind"]);
      for (const item of items) {
        assert.equal(item.getAttribute("role"), "group");
        assert.equal(item.getAttribute("tabindex"), "0");
      }
      const line = (e: FakeElement) => one(byClass(e, "need-raiser"), "raiser line").textContent;
      assert.equal(line(items[2] as FakeElement), `anchor-b · 2m${STOP_UNKNOWN}`);
      assert.equal(line(items[0] as FakeElement), "anchor-h · 2m");
    },
  );
});
