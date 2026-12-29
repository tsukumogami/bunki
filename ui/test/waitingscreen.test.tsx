// The Waiting screen and the home view drawing needsBand: each tree's heading,
// its items (harness waits, the permission card, needs as NeedItem), the lines
// saying a tree's needs can't be read, the home view's Turn ended, the reading
// and empty lines, and the count over the list. Rendered into the fake DOM (see
// dom.ts); needs.test.ts covers needsBand's own rules, and
// waitingcount.test.ts the count's.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act, type ReactElement } from "react";
import type { Fetch } from "../src/api";
import { App } from "../src/App";
import { BAND_EMPTY, FAMILY_UNREAD, TREE_FAILED, TREE_UNREAD, TURN_ENDED, UPDATE_KOTO } from "../src/Band";
import { placementOf, type BandInputs, type LineageByRoot, type NeedsByTop, type Rail, type RootLineage, type TreeRead } from "../src/lineage";
import { STOP_UNKNOWN } from "../src/NeedItem";
import { SHORTENED, SHOW_ALL } from "../src/OpenAsk";
import { TaskList } from "../src/TaskList";
import type { Card, LineageLink, Need, TaskEntry, TaskList as TaskListDoc, WaitDoc, Workspaces } from "../src/types";
import { LIST_MAY_LACK } from "../src/waitingCount";
import { WaitingCount } from "../src/WaitingScreen";
import { raiserKey, type SessionWait, type WaitRead } from "../src/waits";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";
import { Home, WaitingScreen } from "./homeview";
import { railFor } from "./railfor";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const WS = "/work/ws";
const MINUTE = 60_000;

function ago(minutes: number): string {
  return new Date(Date.now() - minutes * MINUTE).toISOString();
}

function task(id: string, over: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: ago(30), agent: "claude", workspace_root: WS, mark: "working", ...over };
}

function doc(tasks: TaskEntry[]): TaskListDoc {
  return { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks };
}

function need(identity: string, over: Partial<Need> = {}): Need {
  return {
    identity,
    need_kind: "ask",
    text: `Question ${identity}?`,
    shortened: false,
    notify_text: `Question ${identity}?`,
    choices: [
      { label: "Yes", label_shortened: false, meaning: "confirmed", meaning_shortened: false },
      { label: "No", label_shortened: false, meaning: "declined", meaning_shortened: false },
    ],
    age_seconds: 60,
    raised_by: { name: "anchor-someone" },
    ...over,
  };
}

function raisedBy(id: string): Need["raised_by"] {
  return { name: `anchor-${id}`, task_id: id };
}

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

const READY: Workspaces = { schema: "bunki.workspaces/v1", state: "ready", workspaces: [{ name: "tsuku", root: WS, skills: true }] };

// FakeCore answers the page's reads and records every request.
class FakeCore {
  tasks: TaskEntry[] = [];
  links: LineageLink[] = [];
  cards = new Map<string, Card>();
  needs = new Map<string, Need[]>();
  calls: string[] = [];

  readonly fetch: Fetch = withNeeds(
    async (input, init) => {
      const method = init?.method ?? "GET";
      this.calls.push(`${method} ${input}`);
      if (method === "POST" && input.includes("/requests/")) {
        return reply(200, { applied: true });
      }
      if (input === "/api/tasks") {
        return reply(200, doc(this.tasks));
      }
      if (input === "/api/workspaces") {
        return reply(200, READY);
      }
      if (input === "/api/run-as") {
        return reply(200, { schema: "bunki.run-as/v1", options: [] });
      }
      if (input === "/api/makes") {
        return reply(200, { schema: "bunki.makes/v1", current: null, last: null, records: [] });
      }
      if (input.startsWith("/api/lineage?root=")) {
        const root = decodeURIComponent(input.slice("/api/lineage?root=".length));
        return reply(200, { schema: "bunki.lineage/v1", workspace_root: root, status: "ok", links: this.links });
      }
      const m = /^\/api\/tasks\/([^/]+)\/conversation(?:\?questions=1)?$/.exec(input);
      if (m !== null && m[1] !== undefined) {
        const id = decodeURIComponent(m[1]);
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

async function click(el: FakeElement | undefined): Promise<void> {
  assert.ok(el, "the control is there");
  await act(async () => {
    el.dispatchEvent(new FakeEvent("click"));
  });
  await settle();
}

function byClass(root: FakeElement, name: string): FakeElement[] {
  return elements(root).filter((e) => e.hasClass(name));
}

function one(found: FakeElement[], what: string): FakeElement {
  assert.equal(found.length, 1, `one ${what}`);
  return found[0] as FakeElement;
}

function part(e: FakeElement, name: string): string | null {
  const found = byClass(e, name);
  return found.length === 0 ? null : (found[0] as FakeElement).textContent;
}

function screen(root: FakeElement): FakeElement {
  return one(
    elements(root).filter((e) => e.localName === "section" && e.hasClass("waiting-screen")),
    "Waiting screen",
  );
}

// countButton is the count over the list, and countText the number it draws.
function countButton(root: FakeElement): FakeElement {
  return one(byClass(root, "rail-waiting"), "count");
}

function countText(root: FakeElement): string | null {
  return part(countButton(root), "rail-count");
}

// lines are the Waiting screen's or the home view's sentences under its
// heading.
function lines(view: FakeElement): string {
  return one(byClass(view, "home-empty"), "line under the heading").textContent;
}

function home(root: FakeElement): FakeElement {
  return one(
    elements(root).filter((e) => e.localName === "section" && e.hasClass("home") && !e.hasClass("waiting-screen")),
    "home view",
  );
}

function headings(root: FakeElement): string[] {
  return byClass(root, "home-tree-heading").map((e) => `${part(e, "home-name") ?? ""} ${part(e, "home-figure") ?? ""}`);
}

// cards are the names on the Waiting screen's cards, each with its number of
// items.
function cards(root: FakeElement): string[] {
  return byClass(root, "waiting-card").map((c) => `${part(c, "home-name") ?? ""} ${itemsOf(c).length}`);
}

function itemsOf(card: FakeElement): FakeElement[] {
  return one(byClass(card, "home-items"), "list of items").childNodes.filter((c): c is FakeElement => c instanceof FakeElement);
}

// raiserLine is a need item's last line, as it reads.
function raiserLine(item: FakeElement): string {
  return one(byClass(item, "need-raiser"), "raiser line").textContent;
}

function okRead(...needs: Need[]): TreeRead {
  return { state: "ok", needs, unread: false, familyUnread: false };
}

function answered(roots: string[], links: LineageLink[] = []): LineageByRoot {
  return new Map(roots.map((r): [string, RootLineage] => [r, { state: "ok", links }]));
}

function railView(list: TaskListDoc, rail: Rail, onSelect: (id: string) => void = () => {}): ReactElement {
  return (
    <div>
      <aside className="column tasks">
        <TaskList
          list={list}
          rail={rail}
          waits={rail.waits}
          selected={null}
          failed={false}
          onSelect={onSelect}
          top={<WaitingCount waiting={rail.waiting} lost={rail.arranged.lost} current={false} onOpen={() => {}} />}
        />
      </aside>
      <main>
        <WaitingScreen rail={rail} onSelect={onSelect} />
        <Home list={list} rail={rail} onSelect={onSelect} onNew={() => {}} />
      </main>
    </div>
  );
}

// views draws the list with the count over it, the Waiting screen and the home
// view side by side from one list, lineage and needs. The page shows one of the
// two at a time.
function views(list: TaskListDoc, lineage: LineageByRoot, needs: NeedsByTop, onSelect: (id: string) => void = () => {}): ReactElement {
  return railView(list, railFor(list, { lineage, needs }), onSelect);
}

test("three sessions that wait show three cards and the count 3, each named, and the home view three trees; needs show kind, text, choices and raiser; the card answers", async () => {
  const core = new FakeCore();
  core.tasks = [
    task("lead", { created: ago(10) }),
    task("mid"),
    task("deep"),
    task("second", { created: ago(20) }),
    task("ender", { mark: "your_turn" }),
    task("perm", { created: ago(40), mark: "waiting", wait: { kind: "permission", card: true } }),
  ];
  core.links = [
    { id: "mid", parent: "lead" },
    { id: "deep", parent: "mid" },
    { id: "ender", parent: "second" },
  ];
  const content = {
    status: "read" as const,
    needed: { text: "Set the key", shortened: false },
    context: { text: "The test reads it.", shortened: false },
  };
  core.needs.set("lead", [need("lead/1", { raised_by: raisedBy("deep"), content, age_seconds: 120 })]);
  core.needs.set("second", [need("second/1", { raised_by: raisedBy("ender"), age_seconds: 90 })]);
  core.cards.set("perm", { id: "r1", tool: "Bash", text: "make test", raised_at: new Date().toISOString(), shortened: false, touches_bunki: false });

  await mounted(<App fetchFn={core.fetch} />, async (root) => {
    // The page opens on the home view, and the count opens the Waiting screen.
    assert.deepEqual(headings(home(root)), ["lead 1", "second 1", "perm 1"]);
    assert.equal(part(home(root), "home-counts"), "3 working · 3 waiting on you");
    assert.equal(countText(root), "3");
    assert.equal(countButton(root).getAttribute("aria-label"), "Waiting on you: 3 sessions.");
    assert.equal(countButton(root).getAttribute("aria-current"), null);
    await click(countButton(root));
    assert.equal(countButton(root).getAttribute("aria-current"), "page");
    const b = screen(root);
    assert.equal(lines(b), "3 sessions wait on you.");
    assert.deepEqual(cards(b), ["perm 1", "deep 1", "ender 1"], "the one that's answered here first, then the longest wait");
    assert.deepEqual(byClass(b, "waiting-under").map((e) => e.textContent), ["under lead", "under second"], "each says whose it is, unless it's a top session");
    assert.deepEqual(byClass(b, "waiting-card").map((c) => part(c, "home-age")), ["now", "2m", "1m"], "how long each has waited");
    // The rows say it of the same three.
    const saying = byClass(root, "task").filter((row) => part(row, "state-word") === "Waiting on you");
    assert.deepEqual(saying.map((row) => part(row, "task-name")).sort(), ["deep", "ender", "perm"]);

    const items = byClass(b, "home-need");
    assert.equal(items.length, 2);
    const [first, second] = items as [FakeElement, FakeElement];
    assert.equal(part(first, "need-kind"), "Ask");
    assert.equal(part(first, "need-text"), "Question lead/1?");
    assert.equal(part(first, "ask-needed"), "Set the key");
    assert.equal(byClass(first, "need-choices").length, 0, "the choices wait for a press");
    await click(byClass(first, "ask-toggle")[0]);
    assert.match(one(byClass(first, "ask-details"), "details").textContent, /The test reads it\./);
    const choices = one(byClass(first, "need-choices"), "choice list");
    assert.equal(choices.localName, "ul");
    const lis = choices.childNodes.filter((c): c is FakeElement => c instanceof FakeElement);
    assert.deepEqual(
      lis.map((li) => [li.localName, part(li, "need-label"), part(li, "need-meaning")]),
      [
        ["li", "Yes", "confirms"],
        ["li", "No", "declines"],
      ],
    );
    // The fake core reads no raiser (404), so neither need can tell whether
    // its raiser is stopped on it, and each says so. The card names the raiser.
    for (const item of [first, second]) {
      assert.equal(byClass(item, "need-raiser").length, 0);
      assert.equal(part(item, "need-last"), STOP_UNKNOWN.replace(" · ", ""));
    }

    // The permission card is in place.
    const card = one(byClass(b, "permission-card"), "permission card");
    assert.deepEqual(byClass(b, "waiting-open").map((e) => e.getAttribute("aria-label")), ["Open the session deep", "Open the session ender"], "a permission request is answered in its card");
    const allow = one(byClass(card, "permission-allow"), "Allow once");
    await click(allow);
    assert.ok(core.calls.includes("POST /api/tasks/perm/requests/r1"), core.calls.join("\n"));
  });
});

test("a long text shows its first part with (shortened) and Show all; escapes, Markdown and HTML show as text; no control inside the choices", async () => {
  const head = "x".repeat(1990);
  const text = `\\u202e **bold** <b>x</b> ${head}`.slice(0, 2000);
  const full = `${text}${"y".repeat(1000)}`;
  const tasks = [task("top")];
  const needs = new Map([
    [
      "top",
      okRead(
        need("top/1", {
          text,
          shortened: true,
          full_text: full,
          choices: [{ label: "Yes\\u200b", label_shortened: false, meaning: "overturned", meaning_shortened: false }],
        }),
        need("top/2", { text: "z".repeat(2000), age_seconds: 30, choices: [] }),
      ),
    ],
  ]);
  await mounted(views(doc(tasks), answered([WS]), needs), async (root) => {
    for (const where of [screen(root), home(root)]) {
      const [long, whole] = byClass(where, "need-item") as [FakeElement, FakeElement];
      await click(byClass(long, "ask-toggle")[0]);
      await click(byClass(whole, "ask-toggle")[0]);
      const shown = one(byClass(long, "need-text"), "text");
      assert.ok(shown.textContent.startsWith("\\u202e **bold** <b>x</b> "), shown.textContent);
      assert.equal(elements(shown).filter((e) => e.localName === "b" || e.localName === "strong").length, 0, "no markup is drawn");
      assert.equal(part(long, "need-shortened"), SHORTENED);
      assert.equal(shown.textContent, `${text} ${SHORTENED}`);
      const choices = one(byClass(long, "need-choices"), "choices");
      assert.equal(elements(choices).filter((e) => e.localName === "button" || e.localName === "a").length, 0, "no control inside the choices");
      assert.equal(part(choices, "need-label"), "Yes\\u200b");
      assert.equal(part(choices, "need-meaning"), "overturns");

      // A 2,000-character text shows whole, with nothing to show and no list
      // for a need with no choices.
      assert.equal(part(whole, "need-text"), "z".repeat(2000));
      assert.equal(byClass(whole, "need-shortened").length, 0);
      assert.equal(byClass(whole, "need-choices").length, 0);
      assert.equal(elements(whole).filter((e) => e.localName === "button" && e.textContent === SHOW_ALL).length, 0);

      const more = one(
        elements(long).filter((e) => e.localName === "button" && e.textContent === SHOW_ALL),
        "Show all",
      );
      await click(more);
      const after = byClass(where, "need-item")[0] as FakeElement;
      assert.equal(part(after, "need-text"), full);
      assert.equal(byClass(after, "need-shortened").length, 0);
      assert.equal(elements(after).filter((e) => e.textContent === SHOW_ALL).length, 0);
    }
  });
});

test("a tree whose needs can't be read says so under its items, and the count takes a plus and says whose", async () => {
  const tasks = [task("broken", { created: ago(1) }), task("old", { created: ago(2) }), task("partial", { created: ago(3) }), task("asks", { created: ago(4), mark: "waiting", wait: { kind: "dialog", card: false } })];
  const needs = new Map<string, TreeRead>([
    ["broken", { state: "failed" }],
    ["old", { state: "ok", needs: [need("old/1")], unread: false, familyUnread: false, held: "update_koto" }],
    ["partial", { state: "ok", needs: [need("partial/1")], unread: true, familyUnread: false }],
    ["asks", { state: "failed" }],
  ]);
  await mounted(views(doc(tasks), answered([WS]), needs), async (root) => {
    const why = "Questions of broken and asks can't be read. Questions of old can't be read. Update koto to read them. Some questions of partial can't be read.";
    assert.deepEqual(cards(screen(root)).sort(), ["asks 1", "old 1", "partial 1"], "every item has its card");
    for (const view of [screen(root), home(root)]) {
      assert.equal(lines(view), `At least 3 sessions wait on you. ${why}`);
    }
    for (const view of [home(root)]) {
      const notes = byClass(view, "home-tree").map((t) => [part(t, "home-name"), byClass(t, "home-note").map((n) => n.textContent)]);
      // A failed read with nothing to show has no heading here (bunki#178); a
      // held read keeps its last good needs, with the note.
      assert.deepEqual(notes, [
        ["old", [`${TREE_FAILED} ${UPDATE_KOTO}`]],
        ["partial", [TREE_UNREAD]],
        ["asks", [TREE_FAILED]],
      ]);
      // A failed tree keeps its harness wait.
      assert.deepEqual(
        byClass(view, "home-entry").map((e) => part(e, "home-name")),
        ["asks"],
      );
    }
    assert.equal(TREE_FAILED, "This session's needs can't be read.");
    assert.equal(UPDATE_KOTO, "Update koto to read them.");
    assert.equal(TREE_UNREAD, "Some of this session's needs can't be read.");
    assert.equal(countText(root), "3+");
    assert.deepEqual([countButton(root).getAttribute("aria-label"), countButton(root).getAttribute("title")], [`Waiting on you: At least 3 sessions. ${why}`, why]);
    assert.equal(part(home(root), "home-counts"), "3 working · 3+ waiting on you");
  });

  // With nothing found and a tree that isn't read, the count is 0+, never
  // nothing: a sentence says why, and the number isn't gold.
  const old: TreeRead = { ...okRead(), held: "slow" } as TreeRead;
  for (const [read, why] of [
    [{ state: "failed" }, "Questions of lone can't be read."],
    [{ state: "reading" }, "Questions of lone are still being read."],
    [old, "Questions of lone may be out of date."],
  ] as [TreeRead, string][]) {
    await mounted(views(doc([task("lone")]), answered([WS]), new Map([["lone", read]])), async (root) => {
      assert.equal(countText(root), "0+");
      assert.equal(byClass(root, "someone").length, 0, "gold is for a session that waits");
      assert.equal(countButton(root).getAttribute("aria-label"), `Waiting on you: None found so far. ${why}`);
      assert.deepEqual([lines(screen(root)), lines(home(root))], [why, why]);
      assert.equal(part(home(root), "home-counts"), "1 working · 0+ waiting on you");
    });
  }
});

test("what the count can't tell changes its number, its name and the sentences alone: every row and entry is the same, in the same order", async () => {
  const tasks = [task("asks", { created: ago(1) }), task("more", { created: ago(2) }), task("quiet", { created: ago(3) })];
  const drawn = async (quiet: TreeRead) => {
    let out = { count: null as string | null, rows: [] as string[] };
    const needs = new Map([["asks", okRead(need("asks/1"), need("asks/2"))], ["more", okRead(need("more/1"))], ["quiet", quiet]]);
    await mounted(views(doc(tasks), answered([WS]), needs), async (root) => {
      const said = (e: FakeElement) => `${e.localName} ${e.className} ${e.textContent}`;
      out = { count: countText(root), rows: [...byClass(root, "task"), ...byClass(root, "home-trees").flatMap(elements), ...byClass(root, "waiting-cards").flatMap(elements)].map(said) };
    });
    return out;
  };
  const plain = await drawn(okRead());
  assert.equal(plain.count, "2", "a session with two questions counts once");
  for (const quiet of [{ state: "failed" }, { ...okRead(), held: "slow" }] as TreeRead[]) {
    const got = await drawn(quiet);
    assert.equal(got.count, "2+");
    assert.deepEqual(got.rows, plain.rows, `${JSON.stringify(quiet)}: no row changes or moves`);
  }
});

test("a list that may be short takes a plus and is said before any tree's trouble, with a count and without", async () => {
  const short = { ...doc([task("asks", { created: ago(1) }), task("quiet", { created: ago(2) })]), problems: [{ subject: "niwa", error: "couldn't run niwa" }] };
  const slow = { ...okRead(), held: "slow" } as TreeRead;
  for (const [quiet, more] of [
    [{ state: "failed" }, " Questions of quiet can't be read."],
    [{ state: "reading" }, " Questions of quiet are still being read."],
    [slow, " Questions of quiet may be out of date."],
    [okRead(), ""],
  ] as [TreeRead, string][]) {
    for (const [asks, text, lead] of [
      [okRead(need("asks/1")), "1+", "At least 1 session waits on you. "],
      [okRead(), "0+", ""],
    ] as [TreeRead, string, string][]) {
      const what = `${JSON.stringify(quiet)}, ${text}`;
      await mounted(views(short, answered([WS]), new Map([["asks", asks], ["quiet", quiet]])), async (root) => {
        assert.equal(countText(root), text, what);
        assert.equal(countButton(root).getAttribute("title"), `${LIST_MAY_LACK}${more}`, what);
        assert.equal(lines(screen(root)), `${lead}${LIST_MAY_LACK}${more}`, what);
        assert.equal(part(home(root), "home-counts"), `2 working · ${text} waiting on you`, what);
        assert.equal(one(byClass(home(root), "home-counts"), "counts line").getAttribute("title"), `${LIST_MAY_LACK}${more}`, what);
      });
    }
  }
});

test("a tree koto read only as the session's own draws and counts its items, with a quiet note, and the count takes a plus", async () => {
  const tasks = [task("own", { created: ago(1) }), task("idle", { created: ago(2), mark: "your_turn" })];
  const needs = new Map<string, TreeRead>([
    ["own", { state: "ok", needs: [need("own/1")], unread: false, familyUnread: true }],
    ["idle", { state: "ok", needs: [], unread: false, familyUnread: true }],
  ]);
  await mounted(views(doc(tasks), answered([WS]), needs), async (root) => {
    const b = screen(root);
    const notes = byClass(home(root), "home-tree").map((t) => [part(t, "home-name"), byClass(t, "home-note").map((n) => n.textContent)]);
    assert.deepEqual(notes, [["own", [`${FAMILY_UNREAD} ${UPDATE_KOTO}`]]], "only the tree with an item is drawn");
    assert.equal(FAMILY_UNREAD, "Needs raised after this session was continued can't be read.");
    assert.equal(byClass(b, "need-item").length, 1);
    assert.equal(countText(root), "1+");
    assert.equal(lines(b), "At least 1 session waits on you. Questions raised after own and idle was continued can't be read. Update koto to read them.");
    // The note is the plain note, never a failure's style.
    for (const n of byClass(home(root), "home-note")) {
      assert.equal(n.className, "home-note");
    }
    // The idle session sits under Turn ended, as with any read tree.
    assert.deepEqual(
      byClass(home(root), "home-turn-entries").map((e) => part(e, "home-name")),
      ["idle"],
    );
    assert.equal(part(home(root), "home-counts"), "1 working · 1+ waiting on you");
    assert.deepEqual(
      byClass(home(root), "home-note").map((n) => n.textContent),
      [`${FAMILY_UNREAD} ${UPDATE_KOTO}`],
    );
    assert.equal(byClass(home(root), "home-tree").length, 1);
  });

  // Beside a partial read the tree shows both notes, and both screens say both.
  const both = new Map<string, TreeRead>([["own", { state: "ok", needs: [need("own/1")], unread: true, familyUnread: true }]]);
  await mounted(views(doc([task("own")]), answered([WS]), both), async (root) => {
    const b = screen(root);
    assert.deepEqual(
      byClass(home(root), "home-note").map((n) => n.textContent),
      [TREE_UNREAD, `${FAMILY_UNREAD} ${UPDATE_KOTO}`],
    );
    assert.equal(lines(b), "At least 1 session waits on you. Some questions of own can't be read. Questions raised after own was continued can't be read. Update koto to read them.");
  });
});

test("before the first answers the count has a plus and the screens say whose questions are to come; with every tree read and no item nothing waits", async () => {
  const tasks = [task("a"), task("b")];
  await mounted(views(doc(tasks), answered([WS]), new Map([["a", okRead()]])), async (root) => {
    const why = "Questions of b are still being read.";
    assert.equal(countText(root), "0+");
    assert.deepEqual([lines(screen(root)), lines(home(root))], [why, why]);
    assert.equal(part(home(root), "home-counts"), "2 working · 0+ waiting on you");
  });
  // What's been read by then is there already, without a number on its heading.
  await mounted(views(doc(tasks), answered([WS]), new Map([["a", okRead(need("a/1"))]])), async (root) => {
    assert.equal(countText(root), "1+");
    assert.deepEqual(cards(screen(root)), ["a 1"]);
    assert.equal(byClass(screen(root), "need-item").length, 1);
    assert.equal(lines(screen(root)), "At least 1 session waits on you. Questions of b are still being read.");
  });
  await mounted(views(doc(tasks), answered([WS]), new Map([["a", okRead()], ["b", okRead()]])), async (root) => {
    assert.equal(countText(root), null);
    assert.equal(countButton(root).getAttribute("aria-label"), "Waiting on you: No sessions.");
    assert.equal(countButton(root).getAttribute("title"), null);
    assert.deepEqual([lines(screen(root)), lines(home(root))], [BAND_EMPTY, BAND_EMPTY]);
    assert.equal(byClass(root, "home-tree").length, 0);
    assert.equal(part(home(root), "home-counts"), "2 working · 0 waiting on you");
  });
});

test("Turn ended lists top sessions at their turn, uncounted and selectable; a heading selects its top and an item its raiser, or the top when the raiser isn't listed", async () => {
  const tasks = [
    task("top", { created: ago(5) }),
    task("child"),
    task("idle", { mark: "your_turn", created: ago(1) }),
    task("idle-old", { mark: "your_turn", created: ago(9) }),
    task("under", { mark: "your_turn" }),
  ];
  const links = [
    { id: "child", parent: "top" },
    { id: "under", parent: "top" },
  ];
  const needs = new Map([
    ["top", okRead(need("top/listed", { raised_by: raisedBy("child"), age_seconds: 120 }), need("top/elsewhere", { raised_by: { name: "anchor-far" }, age_seconds: 60 }))],
    ["idle", okRead()],
    ["idle-old", okRead()],
  ]);
  const picked: string[] = [];
  await mounted(views(doc(tasks), answered([WS], links), needs, (id) => picked.push(id)), async (root) => {
    assert.equal(countText(root), "2", "the child and the top; Turn ended adds nothing");
    assert.equal(byClass(screen(root), "home-turn-entries").length, 0, "the Waiting screen has only what waits");
    const h = home(root);
    assert.equal(part(h, "home-turn-heading"), TURN_ENDED);
    assert.equal(TURN_ENDED, "Turn ended");
    const turn = byClass(one(byClass(h, "home-turn-entries"), "Turn ended list"), "home-entry");
    assert.deepEqual(
      turn.map((e) => part(e, "home-name")),
      ["idle", "idle-old"],
      "newest first; one at its turn under a listed session is in neither",
    );
    await click(turn[0]);
    assert.deepEqual(picked, ["idle"]);
    // On the Waiting screen each session has its card, which opens it by its
    // name and by its button. A question no listed session raised is the top's,
    // and says who raised it.
    const s = screen(root);
    assert.deepEqual(cards(s), ["child 1", "top 1"]);
    picked.length = 0;
    for (const b of [...byClass(s, "waiting-card-heading"), ...byClass(s, "waiting-open")]) {
      await click(b);
    }
    assert.deepEqual(picked, ["child", "top", "child", "top"]);
    assert.equal(raiserLine(s), `anchor-far · 1m${STOP_UNKNOWN}`);
    await click(one(byClass(s, "need-raiser"), "raiser"));
    assert.equal(picked.at(-1), "top");
    for (const view of [h]) {
      picked.length = 0;
      assert.equal(byClass(view, "home-need").length, 2);
      const [listed, elsewhere] = byClass(view, "home-need") as [FakeElement, FakeElement];
      assert.equal(raiserLine(listed), `child · Working · 2m${STOP_UNKNOWN}`, "oldest first");
      assert.equal(raiserLine(elsewhere), `anchor-far · 1m${STOP_UNKNOWN}`, "koto's name and no mark word for a raiser that isn't listed");
      await click(one(byClass(view, "home-tree-heading"), "heading"));
      await click(one(byClass(listed, "need-raiser"), "raiser"));
      await click(one(byClass(elsewhere, "need-raiser"), "raiser"));
      assert.deepEqual(picked, ["top", "child", "top"]);
    }
  });
});

test("each tree's heading on the home view opens its own top session", async () => {
  const needs = new Map([
    ["one", okRead(need("one/q", { raised_by: raisedBy("one") }))],
    ["two", okRead(need("two/q", { raised_by: raisedBy("two") }))],
  ]);
  const picked: string[] = [];
  await mounted(views(doc([task("one"), task("two")]), answered([WS]), needs, (id) => picked.push(id)), async (root) => {
    const headings = byClass(home(root), "home-tree-heading");
    for (const h of headings) {
      await click(h);
    }
    assert.deepEqual(picked, headings.map((h) => part(h, "home-name")));
    assert.deepEqual([...picked].sort(), ["one", "two"]);
  });
});

test("every heading, item and Turn ended entry is a plain button, in reading order", async () => {
  const tasks = [
    task("top", { created: ago(5) }),
    task("asks", { mark: "waiting", wait: { kind: "question", card: false } }),
    task("idle", { mark: "your_turn", created: ago(1) }),
  ];
  const needs = new Map([
    ["top", okRead(need("top/1", { raised_by: raisedBy("asks") }))],
    ["idle", okRead()],
  ]);
  await mounted(views(doc(tasks), answered([WS], [{ id: "asks", parent: "top" }]), needs), async (root) => {
    const buttons = (view: FakeElement) => elements(view).filter((e) => e.localName === "button");
    const waiting = ["home-tree-heading", "home-entry", "ask-toggle", "need-raiser"];
    const card = ["waiting-card-heading", "ask-toggle", "waiting-open"];
    assert.deepEqual(buttons(screen(root)).map((e) => e.className), card, "the wait and the need of one session are in one card");
    assert.deepEqual(buttons(home(root)).map((e) => e.className), [...waiting, "home-entry", "primary"], "then the Turn ended entry and New session");
    const stops = [countButton(root), ...buttons(screen(root)), ...buttons(home(root))];
    for (const s of stops) {
      assert.equal(s.getAttribute("type"), "button");
      assert.equal(s.hasAttribute("tabindex"), false);
      assert.equal(s.getAttribute("role"), null);
    }
  });
});

// raiserAnswer is an ok raiser read listing ids, each blocking or not.
function raiserAnswer(needs: [string, boolean][], over: Partial<WaitDoc> = {}): WaitRead {
  return { state: "read", doc: { status: "ok", armed: true, wait: null, needs: needs.map(([identity, blocking]) => ({ identity, need_kind: "ask", blocking })), ...over }, at: Date.now() };
}

// accessibleName is what aria-labelledby names e: the text of each element
// it points at, in order.
function accessibleName(root: FakeElement, e: FakeElement): string {
  const ids = (e.getAttribute("aria-labelledby") ?? "").split(" ").filter((id) => id !== "");
  return ids.map((id) => one(elements(root).filter((x) => x.getAttribute("id") === id), `the element ${id}`).textContent).join(" ");
}

// needWords are each need item's text and its stop word, in the order drawn.
function needWords(root: FakeElement, cls: string): string[] {
  return byClass(root, cls).map((item) => `${part(item, "need-text") ?? ""} [${part(item, "mark-word") ?? ""}]`);
}

const STOP_TASKS = [task("top", { created: ago(5) }), task("asks", { mark: "waiting", wait: { kind: "permission", card: true } }), task("r", { mark: "your_turn" })];
const STOP_LINKS = [
  { id: "asks", parent: "top" },
  { id: "r", parent: "top" },
];
// STOP_NEEDS are four needs of one tree: one raised by a listed session at
// its turn, read through its own harness read, and three by sessions that
// aren't listed, each read by name.
const STOP_NEEDS: NeedsByTop = new Map([
  [
    "top",
    okRead(
      need("young-free", { raised_by: { name: "anchor-a" }, age_seconds: 30 }),
      need("old-held", { raised_by: raisedBy("r"), age_seconds: 600 }),
      need("old-free", { raised_by: { name: "anchor-b" }, age_seconds: 600 }),
      need("young-held", { raised_by: { name: "anchor-c" }, age_seconds: 30 }),
    ),
  ],
]);
const STOP_READS = new Map<string, WaitRead>([["r", raiserAnswer([["old-held", true]], { session: "anchor-r" })]]);
const STOP_RAISERS = new Map<string, WaitRead>([
  [raiserKey("top", "anchor-a"), raiserAnswer([["young-free", false]])],
  [raiserKey("top", "anchor-b"), raiserAnswer([])],
  [raiserKey("top", "anchor-c"), raiserAnswer([["young-held", true]])],
]);

test("a tree's needs come after its harness waits, holding up first, then not holding up, each oldest first, with their marks", async () => {
  const list = doc(STOP_TASKS);
  const rail = railFor(list, { lineage: answered([WS], STOP_LINKS), needs: STOP_NEEDS, reads: STOP_READS, raisers: STOP_RAISERS });
  await mounted(railView(list, rail), async (root) => {
    const b = screen(root);
    const want = ["Question old-held? [Session is stopped on this]", "Question young-held? [Session is stopped on this]", "Question old-free? [Session isn't stopped on this]", "Question young-free? [Session isn't stopped on this]"];
    assert.deepEqual(cards(b), ["asks 1", "r 1", "top 3"], "each session has its own, the top the three that aren't listed");
    assert.deepEqual(needWords(b, "home-need").sort(), [...want].sort());
    assert.deepEqual(needWords(home(root), "home-need"), want, "the home view draws them in the same order");
    assert.equal(byClass(home(root), "home-entry").length, 1, "the harness wait leads");
    assert.deepEqual(headings(home(root)), ["top 5"], "the heading has the number of items");
    assert.equal(countText(root), "3", "the count has the sessions: the two that ask, and the top for the three that aren't listed");
    assert.equal(part(home(root), "home-counts"), "1 working · 3 waiting on you");
    for (const item of byClass(root, "home-need")) {
      assert.ok(!item.textContent.includes(STOP_UNKNOWN), "a need with a mark says nothing of not telling");
    }
  });
});

test("a need item is a labelled group Tab reaches, named by its kind word, its stop word and its text, on the Waiting screen and the home view", async () => {
  const list = doc(STOP_TASKS);
  const rail = railFor(list, { lineage: answered([WS], STOP_LINKS), needs: STOP_NEEDS, reads: STOP_READS, raisers: new Map() });
  await mounted(railView(list, rail), async (root) => {
    for (const [cls, view] of [["Waiting", screen(root)], ["home", home(root)]] as [string, FakeElement][]) {
      const items = byClass(view, "home-need");
      assert.equal(items.length, 4, cls);
      const held = items.find((i) => part(i, "need-text") === "Question old-held?") as FakeElement;
      assert.equal(held.getAttribute("role"), "group", cls);
      assert.equal(held.getAttribute("tabindex"), "0", `${cls}: Tab stops on it`);
      assert.equal(accessibleName(root, held), "Ask Session is stopped on this Question old-held?", cls);
      // The others' raisers weren't read: no stop word, and the line says so.
      const free = items.find((i) => part(i, "need-text") === "Question old-free?") as FakeElement;
      assert.equal(accessibleName(root, free), "Ask Question old-free?", cls);
      assert.equal(byClass(free, "mark").length, 0, `${cls}: no stop mark`);
      assert.ok(raiserLine(free).endsWith(STOP_UNKNOWN), cls);
    }
  });
});

test("placement is sticky: the same answers draw the same screen, and a raiser read turned unreadable changes only that need's words", async () => {
  assert.equal(STOP_UNKNOWN, " · can't tell if it's stopped on this");
  const list = doc(STOP_TASKS);
  const lineage = answered([WS], STOP_LINKS);
  const draw = (inputs: BandInputs) => railFor(list, { lineage, needs: STOP_NEEDS, reads: STOP_READS, ...inputs });
  const seen: { order: string[]; count: string | null; words: Map<string, string> }[] = [];
  const look = async (rail: Rail) => {
    await mounted(railView(list, rail), async (root) => {
      const b = home(root);
      seen.push({
        order: byClass(b, "home-need").map((i) => part(i, "need-text") ?? ""),
        count: countText(root),
        words: new Map(byClass(b, "home-need").map((i) => [part(i, "need-text") ?? "", `${part(i, "mark-word") ?? ""}|${raiserLine(i)}`])),
      });
    });
  };
  const first = draw({ raisers: STOP_RAISERS });
  await look(first);
  const second = draw({ raisers: STOP_RAISERS, prior: placementOf(first.band) });
  await look(second);
  const unreadable = new Map(STOP_RAISERS).set(raiserKey("top", "anchor-c"), { state: "read", doc: { status: "unreadable" }, at: Date.now() });
  await look(draw({ raisers: unreadable, prior: placementOf(second.band) }));

  const [a, b, c] = seen as [(typeof seen)[0], (typeof seen)[0], (typeof seen)[0]];
  assert.deepEqual(b, a, "the same answers move nothing and change no word");
  assert.deepEqual(c.order, a.order, "the need keeps its place");
  assert.equal(c.count, a.count, "can't tell never changes the count");
  assert.equal(a.words.get("Question young-held?"), "Session is stopped on this|anchor-c · now");
  assert.equal(c.words.get("Question young-held?"), `|anchor-c · now${STOP_UNKNOWN}`, "its mark goes and its line says it can't tell");
  for (const [text, words] of a.words) {
    if (text !== "Question young-held?") {
      assert.equal(c.words.get(text), words, `${text} is unchanged`);
    }
  }
});

// Turn ended draws each session's mark as its row does (bunki#213), so a stop
// with nothing declared doesn't read as a finished turn.
test("under Turn ended an unarmed stop reads Stuck and a finished session Replied, as in the session list", async () => {
  const tasks = [task("finished", { mark: "your_turn", created: ago(1) }), task("silent", { mark: "your_turn", created: ago(2) }), task("unread", { mark: "your_turn", created: ago(3) })];
  const list = doc(tasks);
  const waits = new Map<string, SessionWait>([
    ["finished", { kind: "next", mark: "your_turn" }],
    ["silent", { kind: "unarmed", mark: "unarmed" }],
  ]);
  const rail = railFor(list, { lineage: answered([WS]), waits });
  await mounted(railView(list, rail), async (root) => {
    const words = (where: FakeElement[]) => where.map((e) => part(e, "mark-word"));
    const want = ["Replied", "Stuck", "Replied"];
    assert.deepEqual(byClass(root, "task").map((e) => part(e, "state-word")), want, "the session list");
    const entries = byClass(one(byClass(home(root), "home-turn-entries"), "Turn ended list"), "home-entry");
    assert.deepEqual(entries.map((e) => part(e, "home-name")), ["finished", "silent", "unread"], "the entries and their order");
    assert.deepEqual(entries.map((e) => byClass(e, "mark-stuck").length), [0, 1, 0], "the shapes");
    assert.deepEqual(words(entries), want, "the words");
  });
});

test("a tree's heading carries its top session's wait mark, and Waiting on you when the top is the one counted", async () => {
  const list = doc([task("silent", { mark: "your_turn", created: ago(1) }), task("asks", { mark: "your_turn", created: ago(2) }), task("child")]);
  const waits = new Map<string, SessionWait>([["silent", { kind: "unarmed", mark: "unarmed" }], ["asks", { kind: "unarmed", mark: "unarmed" }], ["child", { kind: "none" }]]);
  const needs: NeedsByTop = new Map([
    ["silent", okRead(need("n1", { raised_by: raisedBy("child") }))],
    ["asks", okRead(need("n2", { raised_by: raisedBy("asks") }))],
  ]);
  const rail = railFor(list, { lineage: answered([WS], [{ id: "child", parent: "silent" }]), needs, waits });
  await mounted(railView(list, rail), async (root) => {
    assert.deepEqual(byClass(home(root), "home-tree-heading").map((e) => part(e, "mark-word")), ["Stuck", "Waiting on you"]);
    assert.deepEqual(byClass(screen(root), "waiting-card").map((c) => [part(c, "home-name"), part(c, "waiting-word")]), [["child", "Waiting on you"], ["asks", "Waiting on you"]], "a card says it of its own session");
  });
});

test("Turn ended lists a top with no item only when its wait is the person's turn or can't be told yet; other and need show in the rail only", async () => {
  const kinds: SessionWait["kind"][] = ["next", "owner_turn", "unarmed", "cant_tell", "pending", "other", "need"];
  const tasks = kinds.map((k, i) => task(`top-${k}`, { mark: "your_turn", created: ago(i + 1) }));
  const list = doc(tasks);
  const waits = new Map(kinds.map((k): [string, SessionWait] => [`top-${k}`, { kind: k }]));
  const needs: NeedsByTop = new Map(tasks.map((t) => [t.id, okRead()]));
  // The pending top has no wait at all: no answer yet reads pending.
  waits.delete("top-pending");
  const rail = railFor(list, { lineage: answered([WS]), needs, waits });
  await mounted(railView(list, rail), async (root) => {
    const listed = ["top-next", "top-owner_turn", "top-unarmed", "top-cant_tell", "top-pending"];
    assert.deepEqual(
      byClass(home(root), "home-turn-entries").flatMap((ul) => byClass(ul, "home-name").map((e) => e.textContent)),
      listed,
    );
    // Each top still has its row in the rail.
    assert.equal(byClass(root, "task").length, kinds.length);
    assert.equal(countText(root), null, "Turn ended counts nothing");
  });
});
