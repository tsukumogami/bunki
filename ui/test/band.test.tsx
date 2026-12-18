// The band and the home view drawing needsBand: each tree's heading, its
// items (harness waits, the permission card, needs as NeedItem), the lines
// saying a tree's needs can't be read, Turn ended, the reading and empty
// lines and the one count with its ending. Rendered into the fake DOM (see
// dom.ts); needs.test.ts covers needsBand's own rules.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act, type ReactElement } from "react";
import type { Fetch } from "../src/api";
import { App } from "../src/App";
import { BAND_EMPTY, BAND_READING, FAMILY_UNREAD, SOME_UNREADABLE, TREE_FAILED, TREE_UNREAD, TURN_ENDED, UPDATE_KOTO } from "../src/Band";
import { Home } from "../src/Home";
import type { LineageByRoot, NeedsByTop, RootLineage, TreeRead } from "../src/lineage";
import { SHORTENED, SHOW_ALL } from "../src/NeedItem";
import { TaskList } from "../src/TaskList";
import type { Card, LineageLink, Need, TaskEntry, TaskList as TaskListDoc, Workspaces } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";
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
      const m = /^\/api\/tasks\/([^/]+)\/conversation$/.exec(input);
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

function band(root: FakeElement): FakeElement {
  return one(
    elements(root).filter((e) => e.localName === "section" && e.hasClass("band")),
    "band",
  );
}

function home(root: FakeElement): FakeElement {
  return one(
    elements(root).filter((e) => e.localName === "section" && e.hasClass("home")),
    "home view",
  );
}

function headings(root: FakeElement, cls: string, figure: string, name: string): string[] {
  return byClass(root, cls).map((e) => `${part(e, name) ?? ""} ${part(e, figure) ?? ""}`);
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

// views draws the rail's list and the home view side by side from one list,
// lineage and needs, as the page does.
function views(list: TaskListDoc, lineage: LineageByRoot, needs: NeedsByTop, onSelect: (id: string) => void = () => {}): ReactElement {
  return (
    <div>
      <aside className="column tasks">
        <TaskList list={list} rail={railFor(list, { lineage, needs })} selected={null} failed={false} onSelect={onSelect} />
      </aside>
      <main>
        <Home list={list} rail={railFor(list, { lineage, needs })} onSelect={onSelect} onNew={() => {}} />
      </main>
    </div>
  );
}

test("three trees, each with one item, show three headings with 1 and the count 3; needs show kind, text, choices and raiser; the card answers", async () => {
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
  core.needs.set("lead", [need("lead/1", { raised_by: raisedBy("deep") })]);
  core.needs.set("second", [need("second/1", { raised_by: raisedBy("ender"), age_seconds: 90 })]);
  core.cards.set("perm", { id: "r1", tool: "Bash", text: "make test", raised_at: new Date().toISOString(), shortened: false, touches_bunki: false });

  await mounted(<App fetchFn={core.fetch} />, async (root) => {
    const b = band(root);
    assert.deepEqual(headings(b, "band-tree-heading", "band-figure", "band-name"), ["lead 1", "second 1", "perm 1"]);
    assert.equal(part(b, "band-count"), "3");
    assert.ok(b.hasClass("band-waiting"));

    const items = byClass(b, "band-need");
    assert.equal(items.length, 2);
    const [first, second] = items as [FakeElement, FakeElement];
    assert.equal(part(first, "need-kind"), "Ask");
    assert.equal(part(first, "need-text"), "Question lead/1?");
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
    assert.equal(raiserLine(first), "deep · Working · 1m");
    assert.equal(raiserLine(second), "ender · Your turn · 1m");

    // The home view draws the same trees, the permission card in place.
    const h = home(root);
    assert.deepEqual(headings(h, "home-tree-heading", "home-figure", "home-name"), ["lead 1", "second 1", "perm 1"]);
    assert.equal(part(h, "home-counts"), "4 working · 3 waiting on you");
    const card = one(byClass(h, "permission-card"), "permission card");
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
    for (const where of [band(root), home(root)]) {
      const [long, whole] = byClass(where, "need-item") as [FakeElement, FakeElement];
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

test("a tree whose needs can't be read says so under its items, and the count and the home view's line end with some can't be read", async () => {
  const tasks = [task("broken", { created: ago(1) }), task("old", { created: ago(2) }), task("partial", { created: ago(3) }), task("asks", { created: ago(4), mark: "waiting", wait: { kind: "dialog", card: false } })];
  const needs = new Map<string, TreeRead>([
    ["broken", { state: "failed" }],
    ["old", { state: "ok", needs: [need("old/1")], unread: false, familyUnread: false, held: "update_koto" }],
    ["partial", { state: "ok", needs: [need("partial/1")], unread: true, familyUnread: false }],
    ["asks", { state: "failed" }],
  ]);
  await mounted(views(doc(tasks), answered([WS]), needs), async (root) => {
    const b = band(root);
    const notes = byClass(b, "band-tree").map((t) => [part(t, "band-name"), byClass(t, "band-note").map((n) => n.textContent)]);
    // A failed read with nothing to show isn't in the band (bunki#178); a
    // held read keeps its last good needs, with the note.
    assert.deepEqual(notes, [
      ["old", [`${TREE_FAILED} ${UPDATE_KOTO}`]],
      ["partial", [TREE_UNREAD]],
      ["asks", [TREE_FAILED]],
    ]);
    assert.equal(TREE_FAILED, "This session's needs can't be read.");
    assert.equal(UPDATE_KOTO, "Update koto to read them.");
    assert.equal(TREE_UNREAD, "Some of this session's needs can't be read.");
    // A failed tree keeps its harness wait.
    assert.deepEqual(
      byClass(b, "band-entry").map((e) => part(e, "band-name")),
      ["asks"],
    );
    assert.equal(one(byClass(b, "band-heading"), "heading").textContent, `Waiting on you 3 · ${SOME_UNREADABLE}`);
    assert.equal(byClass(b, "band-empty").length, 0, "never Nothing is waiting on you");
    assert.equal(part(home(root), "home-counts"), `3 working · 3 waiting on you · ${SOME_UNREADABLE}`);
    assert.deepEqual(
      byClass(home(root), "home-note").map((n) => n.textContent),
      [`${TREE_FAILED} ${UPDATE_KOTO}`, TREE_UNREAD, TREE_FAILED],
    );
  });

  // With nothing to count and a tree that can't be read, the count still
  // shows, as 0 with its ending, and isn't gold.
  const lone = [task("broken")];
  await mounted(views(doc(lone), answered([WS]), new Map<string, TreeRead>([["broken", { state: "failed" }]])), async (root) => {
    const b = band(root);
    assert.equal(one(byClass(b, "band-heading"), "heading").textContent, `Waiting on you 0 · ${SOME_UNREADABLE}`);
    assert.equal(b.hasClass("band-waiting"), false);
    assert.equal(part(home(root), "home-counts"), `1 working · 0 waiting on you · ${SOME_UNREADABLE}`);
    assert.equal(byClass(home(root), "home-empty").length, 0);
  });
});

test("a tree koto read only as the session's own draws and counts its items, with a quiet note and no ending", async () => {
  const tasks = [task("own", { created: ago(1) }), task("idle", { created: ago(2), mark: "your_turn" })];
  const needs = new Map<string, TreeRead>([
    ["own", { state: "ok", needs: [need("own/1")], unread: false, familyUnread: true }],
    ["idle", { state: "ok", needs: [], unread: false, familyUnread: true }],
  ]);
  await mounted(views(doc(tasks), answered([WS]), needs), async (root) => {
    const b = band(root);
    const notes = byClass(b, "band-tree").map((t) => [part(t, "band-name"), byClass(t, "band-note").map((n) => n.textContent)]);
    assert.deepEqual(notes, [["own", [`${FAMILY_UNREAD} ${UPDATE_KOTO}`]]], "only the tree with an item is drawn");
    assert.equal(FAMILY_UNREAD, "Needs raised after this session was continued can't be read.");
    assert.equal(byClass(b, "need-item").length, 1);
    assert.equal(one(byClass(b, "band-heading"), "heading").textContent, "Waiting on you 1", "no some can't be read");
    assert.equal(b.hasClass("band-waiting"), true);
    // The note is the plain note, never a failure's style.
    for (const n of byClass(b, "band-note")) {
      assert.equal(n.className, "band-note");
    }
    // The idle session sits under Turn ended, as with any read tree.
    assert.deepEqual(
      byClass(b, "turn-entry").map((e) => part(e, "band-name")),
      ["idle"],
    );
    assert.equal(part(home(root), "home-counts"), "1 working · 1 waiting on you");
    assert.deepEqual(
      byClass(home(root), "home-note").map((n) => n.textContent),
      [`${FAMILY_UNREAD} ${UPDATE_KOTO}`],
    );
    assert.equal(byClass(home(root), "home-tree").length, 1);
  });

  // Beside a partial read the tree shows both notes, and only the partial
  // read ends the count.
  const both = new Map<string, TreeRead>([["own", { state: "ok", needs: [need("own/1")], unread: true, familyUnread: true }]]);
  await mounted(views(doc([task("own")]), answered([WS]), both), async (root) => {
    const b = band(root);
    assert.deepEqual(
      byClass(b, "band-note").map((n) => n.textContent),
      [TREE_UNREAD, `${FAMILY_UNREAD} ${UPDATE_KOTO}`],
    );
    assert.equal(one(byClass(b, "band-heading"), "heading").textContent, `Waiting on you 1 · ${SOME_UNREADABLE}`);
  });
});

test("before the first answers the band reads needs with no count; with every tree read and no item it says nothing waits", async () => {
  const tasks = [task("a"), task("b")];
  await mounted(views(doc(tasks), answered([WS]), new Map([["a", okRead()]])), async (root) => {
    const b = band(root);
    assert.equal(part(b, "band-empty"), BAND_READING);
    assert.equal(BAND_READING, "Reading needs...");
    assert.equal(byClass(b, "band-count").length, 0);
    assert.equal(part(home(root), "home-counts"), "2 working");
    assert.equal(part(home(root), "home-empty"), BAND_READING);
  });
  await mounted(
    views(
      doc(tasks),
      answered([WS]),
      new Map([
        ["a", okRead()],
        ["b", okRead()],
      ]),
    ),
    async (root) => {
      const b = band(root);
      assert.equal(part(b, "band-empty"), BAND_EMPTY);
      assert.equal(byClass(b, "band-count").length, 0);
      assert.equal(byClass(b, "band-tree").length, 0);
      assert.equal(part(home(root), "home-counts"), "2 working · 0 waiting on you");
    },
  );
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
    const b = band(root);
    assert.equal(part(b, "band-count"), "2", "Turn ended adds nothing");
    assert.equal(part(b, "turn-heading"), TURN_ENDED);
    assert.equal(TURN_ENDED, "Turn ended");
    const turn = byClass(b, "turn-entry");
    assert.deepEqual(
      turn.map((e) => part(e, "band-name")),
      ["idle", "idle-old"],
      "newest first; one at its turn under a listed session is in neither",
    );
    assert.equal(byClass(b, "band-need").length, 2);
    const [listed, elsewhere] = byClass(b, "band-need") as [FakeElement, FakeElement];
    assert.equal(raiserLine(listed), "child · Working · 2m", "oldest first");
    assert.equal(raiserLine(elsewhere), "anchor-far · 1m", "koto's name and no mark word for a raiser that isn't listed");

    await click(one(byClass(b, "band-tree-heading"), "heading"));
    await click(one(byClass(listed, "need-raiser"), "raiser"));
    await click(one(byClass(elsewhere, "need-raiser"), "raiser"));
    await click(turn[0]);
    assert.deepEqual(picked, ["top", "child", "top", "idle"]);

    // The home view, the same.
    picked.length = 0;
    const h = home(root);
    assert.equal(part(h, "home-turn-heading"), TURN_ENDED);
    await click(one(byClass(h, "home-tree-heading"), "heading"));
    const [hListed, hElsewhere] = byClass(h, "home-need") as [FakeElement, FakeElement];
    await click(one(byClass(hListed, "need-raiser"), "raiser"));
    await click(one(byClass(hElsewhere, "need-raiser"), "raiser"));
    await click(byClass(h, "home-entry")[0]);
    assert.deepEqual(picked, ["top", "child", "top", "idle"]);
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
    const b = band(root);
    const stops = elements(b).filter((e) => e.localName === "button");
    assert.deepEqual(
      stops.map((e) => e.className),
      ["band-tree-heading", "band-entry", "need-raiser", "turn-entry"],
      "the heading, the wait, the need and the Turn ended entry, in order",
    );
    for (const s of stops) {
      assert.equal(s.getAttribute("type"), "button");
      assert.equal(s.hasAttribute("tabindex"), false);
      assert.equal(s.getAttribute("role"), null);
    }
  });
});
