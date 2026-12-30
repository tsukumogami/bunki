// A row of the conversation and the pane's Output tab in the whole page: what a
// press opens, and how the call's part of the conversation is read again when
// bunki-core no longer knows the call.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { act } from "react";
import { TALK_RETRY_MS } from "../src/agentTalk";
import type { Fetch } from "../src/api";
import { BACK as TO_CONVERSATION } from "../src/SidePane";
import { NOTHING_OPEN, RUNNING_MS, TRY_AGAIN } from "../src/OutputTab";
import { SENTENCES } from "../src/output";
import { countRedraws, REDRAWS_KEY, type Redraws } from "../src/redraws";
import type { CallFact, Item } from "../src/types";
import { byClass, Core, memory, one, same, settle, withPage, type Page } from "./framepage";
import { elements, FakeEvent, type FakeElement } from "./dom";

const fact = (id: string, kind: CallFact["kind"], about: string, over: Partial<CallFact> = {}): CallFact => ({ id, kind, about, state: "done", ...over });
const burst = (id: string, ...list: CallFact[]): Item => ({ id, kind: "burst", calls: list.length, tools: ["Bash"], list });
const says = (id: string, text: string): Item => ({ id, kind: "message", text });

const OLD = fact("old", "command", "Ran the first tests");
const RUNNING = fact("run", "command", "Ran the slow tests", { state: "running" });
const NEW = fact("new", "command", "Ran the import tests");
const FILES = ["src/a.ts", "src/b.ts"].map((file, i) => fact(`r${i}`, "read", `Read ${file}`, { files: [file], file_count: 1 }));

// Records is a bunki-core whose conversations come in parts of two items, and
// which gives a call's text only while it knows the call from a read of its part.
class Records extends Core {
  record: Item[] = [burst("b0", OLD), says("m0", "One."), burst("b1", NEW), burst("b2", ...FILES)];
  known = new Set<string>();
  // asked are the reads of conversations and calls, without the session's path.
  asked: string[] = [];

  constructor() {
    super();
    const plain = this.fetch;
    const own: Fetch = async (input, init) => {
      const m = /^\/api\/tasks\/([^/]+)\/(conversation|calls)(.*)$/.exec(input);
      if (m === null || this.gone) {
        return plain(input, init);
      }
      const [, id = "", what, rest = ""] = m;
      this.asked.push(`${what}${rest}`);
      if (what === "conversation" && this.busy > 0) {
        this.busy--;
        return new Response("{}", { status: 503 });
      }
      return new Response(JSON.stringify(what === "calls" ? this.callText(id, rest.slice(1)) : this.part(id, new URLSearchParams(rest))));
    };
    Reflect.set(this, "fetch", own);
  }

  // busy is how many reads of a conversation are still answered that others are under way.
  busy = 0;
  // long is how much text each result has besides its words.
  long = 0;
  // silent are the calls that ended without output.
  silent = new Set<string>();
  // cut says that the record no longer starts where the page's window does.
  cut = false;

  private part(id: string, query: URLSearchParams) {
    const n = this.record.length;
    const end = this.cut ? n : Number(query.get("before") ?? n);
    const start = this.cut || query.get("from") === null ? Math.max(0, end - 2) : Number(query.get("from"));
    const items = this.record.slice(start, end);
    items.forEach((item) => item.list?.forEach((c) => this.known.add(c.id)));
    return { schema: "bunki.conversation/v1", task: { id, name: id }, status: "ok", items, start: String(start), end: String(end), ...(start > 0 ? { earlier: true } : {}) };
  }

  private callText(session: string, call: string) {
    const doc = { schema: "bunki.call/v1", session, call };
    if (!this.known.has(call)) {
      return { ...doc, status: "not_in_record" };
    }
    const input = { parts: [{ label: "command", text: `run ${call}`, left_out: 0 }] };
    const state = this.record.flatMap((item) => item.list ?? []).find((c) => c.id === call)?.state;
    return state === "running" || this.silent.has(call) ? { ...doc, status: "no_result", input } : { ...doc, status: "ok", input, result: { head: `${call} gave xylophone${"x".repeat(this.long)}`, tail: "", left_out: 0, images: 0, others: 0, rest_gone: false } };
  }
}

const row = (page: Page, words: string) => {
  const found = byClass(page.root, "call-row").find((e) => e.textContent.includes(words));
  assert.ok(found !== undefined, `a row that says ${words}`);
  return found;
};
const marked = (page: Page) => byClass(page.root, "call-row").filter((e) => e.getAttribute("aria-current") === "true").map((e) => e.textContent.trim());
const tab = (page: Page) => byClass(page.root, "pane-tab").find((e) => e.getAttribute("aria-selected") === "true")?.textContent;
const text = (page: Page) => one(page.root, "pane-text").textContent;
// press is a press as a browser gives it, which puts the focus on the button.
const press = async (page: Page, el: FakeElement) => {
  el.focus();
  await page.click(el);
};

async function opened(core: Records, body: (page: Page) => Promise<void>, width = 1600): Promise<void> {
  await withPage({ width, core }, async (page) => {
    await page.click(page.row("two"));
    core.asked = [];
    await body(page);
  });
}

test("a press on a row opens its text in the pane and marks the row, and a second press leaves it open", async () => {
  const core = new Records();
  await opened(core, async (page) => {
    await press(page, row(page, "Ran the import tests"));
    assert.equal(tab(page), "Output");
    assert.deepEqual(marked(page), ["Ran the import tests"]);
    assert.ok(text(page).includes("new gave xylophone"), text(page));
    assert.deepEqual(core.asked, ["calls/new"]);
    await press(page, row(page, "Ran the import tests"));
    assert.deepEqual(marked(page), ["Ran the import tests"]);
    assert.ok(text(page).includes("new gave xylophone"));
    assert.deepEqual(core.asked, ["calls/new"], "it isn't read a second time");
  });
});

test("a row of several files lists them, and one of them opens", async () => {
  const core = new Records();
  await opened(core, async (page) => {
    await press(page, row(page, "Read 2 files"));
    assert.deepEqual(core.asked, []);
    const calls = byClass(page.root, "output-call");
    assert.deepEqual(calls.map((e) => e.textContent), ["src/a.ts", "src/b.ts"]);
    await page.click(calls[1] as FakeElement);
    assert.ok(text(page).includes("r1 gave xylophone"));
    assert.deepEqual(marked(page), ["Read 2 files"]);
  });
});

test("a call of the newest part that bunki-core no longer knows shows once that part is read again", async () => {
  const core = new Records();
  await opened(core, async (page) => {
    core.known.clear();
    await press(page, row(page, "Ran the import tests"));
    assert.deepEqual(core.asked, ["calls/new", "conversation?from=2", "calls/new"]);
    assert.ok(text(page).includes("new gave xylophone"));
  });
});

test("a busy answer isn't taken for a read that failed", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  for (const [busy, words] of [[5, "new gave xylophone"], [6, SENTENCES.unreadable]] as const) {
    const core = new Records();
    await opened(core, async (page) => {
      core.known.clear();
      core.busy = busy;
      await press(page, row(page, "Ran the import tests"));
      assert.ok(text(page).includes(SENTENCES.reading), text(page));
      for (let i = 0; i < 5; i++) {
        await act(async () => t.mock.timers.tick(TALK_RETRY_MS));
        await settle();
      }
      assert.ok(text(page).includes(words), text(page));
    });
  }
});

test("a call of an earlier part has that part read again, not the newest", async () => {
  const core = new Records();
  await opened(core, async (page) => {
    const earlier = elements(one(page.root, "earlier-control")).find((e) => e.localName === "button");
    await page.click(earlier as FakeElement);
    core.known.clear();
    core.asked = [];
    await press(page, row(page, "Ran the first tests"));
    assert.deepEqual(core.asked, ["calls/old", "conversation?before=2", "calls/old"]);
    assert.ok(text(page).includes("old gave xylophone"));
  });
});

test("a running call shows its result once it has ended, without a press", async () => {
  const core = new Records();
  core.record = [says("m0", "One."), burst("b1", RUNNING)];
  await opened(core, async (page) => {
    await press(page, row(page, "Ran the slow tests"));
    assert.ok(text(page).includes(SENTENCES.running), text(page));
    assert.ok(text(page).includes("run run"));
    core.record = [says("m0", "One."), burst("b1", { ...RUNNING, state: "done", ended_at: "2026-12-01T10:00:09Z" })];
    await page.poll();
    assert.ok(text(page).includes("run gave xylophone"), text(page));
  });
});

test("a running call's result shows without a new read of the conversation", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const core = new Records();
  core.record = [says("m0", "One."), burst("b1", RUNNING)];
  await opened(core, async (page) => {
    await press(page, row(page, "Ran the slow tests"));
    core.record = [says("m0", "One."), burst("b1", { ...RUNNING, state: "done", ended_at: "2026-12-01T10:00:09Z" })];
    core.asked = [];
    await act(async () => t.mock.timers.tick(RUNNING_MS));
    await page.click(row(page, "Ran the slow tests"));
    assert.ok(text(page).includes("run gave xylophone"), text(page));
    assert.deepEqual(core.asked, ["calls/run"]);
  });
});

test("a running call isn't asked for with another tab open, the pane folded or the window hidden", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const core = new Records();
  core.record = [says("m0", "One."), burst("b1", RUNNING)];
  await opened(core, async (page) => {
    await press(page, row(page, "Ran the slow tests"));
    const asks = async () => {
      core.asked = [];
      for (let i = 0; i < 3; i++) {
        await act(async () => t.mock.timers.tick(RUNNING_MS));
      }
      return core.asked.includes("calls/run");
    };
    const pick = (name: string) => page.click(byClass(page.root, "pane-tab").find((e) => e.textContent === name) as FakeElement);
    const fold = () => page.click(elements(one(page.root, "topbar")).filter((e) => e.localName === "button").at(-1) as FakeElement);
    assert.equal(await asks(), true, "shown");
    await pick("Steps");
    assert.equal(await asks(), false, "another tab");
    await pick("Output");
    assert.equal(await asks(), true, "shown again");
    await fold();
    assert.equal(await asks(), false, "folded");
    await fold();
    assert.equal(await asks(), true, "unfolded");
    Reflect.set(document, "hidden", true);
    try {
      assert.equal(await asks(), false, "hidden");
    } finally {
      Reflect.deleteProperty(document, "hidden");
    }
  });
});

test("a call that the record lost says so, and one whose part couldn't be read can be tried again", async () => {
  const core = new Records();
  await opened(core, async (page) => {
    core.known.clear();
    core.record = [...core.record.slice(0, 2), says("m1", "Two."), says("m2", "Three.")];
    await press(page, row(page, "Ran the import tests"));
    assert.ok(text(page).includes(SENTENCES.notInRecord), text(page));
    assert.ok(!text(page).includes(TRY_AGAIN));
  });
  // So does a record that was replaced by a shorter one, read whole.
  const short = new Records();
  await opened(short, async (page) => {
    short.known.clear();
    short.cut = true;
    short.record = [says("m1", "Two.")];
    await press(page, row(page, "Ran the import tests"));
    assert.ok(text(page).includes(SENTENCES.notInRecord), text(page));
  });
  // The latest window instead of the one asked for says nothing of a call before it.
  const other = new Records();
  await opened(other, async (page) => {
    other.known.clear();
    other.cut = true;
    other.record = [...other.record, says("m1", "Two."), says("m2", "Three.")];
    await press(page, row(page, "Ran the import tests"));
    assert.ok(text(page).includes(SENTENCES.unreadable), text(page));
    assert.ok(text(page).includes(TRY_AGAIN));
  });
});

test("Try again keeps the focus in the pane", async () => {
  const core = new Records();
  await opened(core, async (page) => {
    core.known.clear();
    core.cut = true;
    core.record = [...core.record, says("m1", "Two."), says("m2", "Three.")];
    await press(page, row(page, "Ran the import tests"));
    await press(page, one(page.root, "output-again"));
    assert.equal(page.focused.textContent, "Output");
  });
});

test("a row that others join stays open on its call, and one press more doesn't close it", async () => {
  const core = new Records();
  const files = [...FILES, fact("r2", "read", "Read src/c.ts", { files: ["src/c.ts"], file_count: 1 })];
  const shows = (...list: CallFact[]) => (core.record = [says("m0", "One."), burst("b1", ...list)]);
  shows(...files.slice(0, 1));
  await opened(core, async (page) => {
    await press(page, row(page, "src/a.ts"));
    assert.ok(text(page).includes("r0 gave xylophone"), text(page));
    shows(...files.slice(0, 2));
    await page.poll();
    assert.ok(text(page).includes("r0 gave xylophone"), "its text gave way to the list");
    core.asked = [];
    await press(page, row(page, "Read 2 files"));
    assert.ok(text(page).includes("r0 gave xylophone"), "the press opened the row anew");
    assert.deepEqual(core.asked, []);
  });
});

test("a row that lost its first call is still the open one", async () => {
  const core = new Records();
  const files = [...FILES, fact("r2", "read", "Read src/c.ts", { files: ["src/c.ts"], file_count: 1 })];
  const shows = (...list: CallFact[]) => (core.record = [says("m0", "One."), burst("b1", ...list)]);
  shows(...files);
  await opened(core, async (page) => {
    await press(page, row(page, "Read 3 files"));
    await page.click(byClass(page.root, "output-call")[1] as FakeElement);
    assert.ok(text(page).includes("r1 gave xylophone"));
    shows(...files.slice(1));
    await page.poll();
    assert.deepEqual(marked(page), ["Read 2 files"]);
    assert.ok(text(page).includes("r1 gave xylophone"));
    await press(page, row(page, "Read 2 files"));
    assert.ok(text(page).includes("r1 gave xylophone"), "the press opened the row anew");
  });
});

test("a row whose list is open is still the open one without its first call", async () => {
  const core = new Records();
  const c = fact("r2", "read", "Read src/c.ts", { files: ["src/c.ts"], file_count: 1 });
  core.record = [burst("b1", ...FILES, c)];
  await opened(core, async (page) => {
    await press(page, row(page, "Read 3 files"));
    core.record = [burst("b1", ...FILES.slice(1), c)];
    await page.poll();
    assert.deepEqual(marked(page), ["Read 2 files"]);
    assert.equal(byClass(page.root, "output-call").length, 2);
  });
});

test("a row that was parted is open where the call shown is, and the other part opens by a press", async () => {
  const core = new Records();
  const [a, b] = FILES as [CallFact, CallFact];
  const c = fact("r2", "read", "Read src/c.ts", { files: ["src/c.ts"], file_count: 1 });
  core.record = [burst("b1", a, b, c)];
  await opened(core, async (page) => {
    await press(page, row(page, "Read 3 files"));
    await page.click(byClass(page.root, "output-call")[1] as FakeElement);
    core.record = [burst("b1", a), says("m0", "One."), burst("b2", b, c)];
    await page.poll();
    assert.deepEqual(marked(page), ["Read 2 files"]);
    await press(page, row(page, "Read 2 files"));
    assert.ok(text(page).includes("r1 gave xylophone"), "the open row stays as it is");
    await press(page, row(page, "src/a.ts"));
    assert.ok(text(page).includes("r0 gave xylophone"), text(page));
    assert.deepEqual(marked(page), ["Read src/a.ts"]);
  });
});

test("a row of several calls that was parted is open where its first call is", async () => {
  const [a, b] = FILES as [CallFact, CallFact];
  const c = fact("r2", "read", "Read src/c.ts", { files: ["src/c.ts"], file_count: 1 });
  const ways: [CallFact[], CallFact[], string][] = [
    [[a], [b, c], "Read src/a.ts"],
    [[a, b], [c], "Read 2 files"],
  ];
  for (const [first, second, words] of ways) {
    const core = new Records();
    core.record = [burst("b1", a, b, c)];
    await opened(core, async (page) => {
      await press(page, row(page, "Read 3 files"));
      core.record = [burst("b1", ...first), says("m0", "One."), burst("b2", ...second)];
      await page.poll();
      assert.deepEqual(marked(page), [words]);
      assert.ok(one(page.root, "output-title").textContent.includes(words), text(page));
    });
  }
});

test("a row whose call shown left what the page holds isn't marked, and a press opens what it has now", async () => {
  const core = new Records();
  const c = fact("r2", "read", "Read src/c.ts", { files: ["src/c.ts"], file_count: 1 });
  core.record = [burst("b1", ...FILES, c)];
  await opened(core, async (page) => {
    await press(page, row(page, "Read 3 files"));
    await page.click(byClass(page.root, "output-call")[0] as FakeElement);
    core.record = [burst("b1", ...FILES.slice(1), c)];
    await page.poll();
    assert.deepEqual(marked(page), []);
    assert.ok(text(page).includes("r0 gave xylophone"), text(page));
    await press(page, row(page, "Read 2 files"));
    assert.equal(byClass(page.root, "output-call").length, 2);
    assert.deepEqual(marked(page), ["Read 2 files"]);
  });
});

test("a running call that left what the page holds keeps its words, and isn't said to run", async () => {
  const core = new Records();
  core.record = [says("m0", "One."), burst("b1", RUNNING)];
  await opened(core, async (page) => {
    await press(page, row(page, "Ran the slow tests"));
    core.record = [says("m0", "One."), burst("b1", NEW)];
    await page.poll();
    assert.deepEqual(marked(page), []);
    assert.ok(text(page).includes("Ran the slow tests"), text(page));
    assert.ok(!text(page).includes(SENTENCES.running), text(page));
  });
});

test("a row that left what the page holds stands as it was last seen", async () => {
  const core = new Records();
  const shows = (...list: CallFact[]) => (core.record = [says("m0", "One."), burst("b1", ...list)]);
  shows(...FILES);
  await opened(core, async (page) => {
    await press(page, row(page, "Read 2 files"));
    shows(...FILES, fact("r2", "read", "Read src/c.ts", { files: ["src/c.ts"], file_count: 1 }));
    await page.poll();
    shows(NEW);
    await page.poll();
    assert.ok(text(page).includes("Read 3 files"), text(page));
  });
});

test("a folded pane that comes back shows the same row, read again", async () => {
  const core = new Records();
  await opened(core, async (page) => {
    await press(page, row(page, "Ran the import tests"));
    core.asked = [];
    const fold = elements(one(page.root, "topbar")).filter((e) => e.localName === "button").at(-1) as FakeElement;
    await page.click(fold);
    assert.equal(byClass(page.root, "pane").length, 0);
    assert.deepEqual(core.asked, []);
    await page.click(fold);
    assert.equal(tab(page), "Output");
    assert.ok(text(page).includes("new gave xylophone"));
    assert.deepEqual(core.asked, ["calls/new"]);
  });
});

test("a press draws no item again but the row's", async (t) => {
  const counting: { localStorage: Pick<Storage, "getItem">; bunkiRedraws?: () => Redraws } = { localStorage: { getItem: (key) => (key === REDRAWS_KEY ? "1" : null) } };
  countRedraws(counting);
  t.after(() => countRedraws({ localStorage: { getItem: () => null } }));
  const core = new Records();
  await opened(core, async (page) => {
    const items = () => ({ ...counting.bunkiRedraws?.()["item"] });
    const before = items();
    assert.deepEqual(Object.keys(before).sort(), ["b1", "b2"]);
    await press(page, row(page, "Ran the import tests"));
    const now = items();
    assert.deepEqual(Object.keys(now).filter((id) => now[id] !== before[id]), ["b1"]);
  });
});

test("another session shows none of it, and the first one's row is open again on the way back", async () => {
  const core = new Records();
  const storage = memory();
  await withPage({ width: 1600, core, storage }, async (page) => {
    await page.click(page.row("two"));
    await press(page, row(page, "Ran the import tests"));
    await page.click(page.row("one"));
    assert.ok(!page.root.textContent.includes("xylophone"));
    assert.deepEqual(marked(page), []);
    assert.equal(tab(page), "Output");
    assert.equal(text(page), NOTHING_OPEN);
    // It's read again, not kept.
    core.asked = [];
    await page.click(page.row("two"));
    assert.deepEqual(marked(page), ["Ran the import tests"]);
    assert.ok(text(page).includes("new gave xylophone"));
    assert.ok(core.asked.includes("calls/new"));
    assert.ok(![...storage.kept].flat().some((s) => s.includes("xylophone")));
    // The fake document has a title only once the page sets one.
    assert.ok(!String(Reflect.get(document, "title")).includes("xylophone"));
  });
});

test("a lost connection keeps the row open and says that it may have changed", async () => {
  const core = new Records();
  await opened(core, async (page) => {
    await press(page, row(page, "Ran the import tests"));
    core.gone = true;
    await page.poll();
    assert.ok(text(page).includes(SENTENCES.lost), text(page));
    assert.deepEqual(marked(page), ["Ran the import tests"]);
  });
});

test("Escape closes the title bar's menu alone, and a call opened under it stays open", async () => {
  for (const width of [900, 1600]) {
    await opened(
      new Records(),
      async (page) => {
        await press(page, row(page, "Ran the import tests"));
        const look = () => [byClass(page.root, "workspace-menu").length, page.view, text(page).includes("new gave xylophone")];
        const name = one(page.root, "topbar-workspace");
        await page.click(name);
        assert.deepEqual(look(), [1, "conversation", true]);
        await page.send(name, new FakeEvent("keydown", { key: "Escape" }));
        assert.deepEqual(look(), [0, "conversation", true], "the menu alone closes");
      },
      width,
    );
  }
});

test("where the pane has no room it covers the conversation, and the way back leads to the row", async () => {
  const core = new Records();
  await opened(
    core,
    async (page) => {
      assert.equal(byClass(page.root, "pane").length, 0);
      const pressed = row(page, "Ran the import tests");
      await press(page, pressed);
      assert.ok(one(page.root, "pane").hasClass("over"));
      assert.ok(text(page).includes("new gave xylophone"));
      const back = one(page.root, "pane-back");
      assert.equal(back.textContent, TO_CONVERSATION);
      back.focus();
      await page.click(back);
      assert.equal(byClass(page.root, "pane").length, 0);
      same(page.focused, row(page, "Ran the import tests"), "the focus is on the row");
    },
    900,
  );
});

test("a call that started an agent isn't opened as an output", async () => {
  const core = new Records();
  core.record = [says("m0", "One."), burst("b1", fact("agent", "agent", "Look through the docs"), NEW)];
  await opened(core, async (page) => {
    await press(page, row(page, "Look through the docs"));
    assert.deepEqual(core.asked, []);
    assert.deepEqual(marked(page), []);
    assert.ok(tab(page) !== "Output");
  });
});

// marks gives the session the mark that the list of sessions says of it.
const marks = (core: Records, mark: "working" | "waiting" | "your_turn" | "gone") => (core.tasks = core.tasks.map((t) => (t.id === "two" ? { ...t, mark } : t)));
const loadEarlier = (page: Page) => page.click(elements(one(page.root, "earlier-control")).find((e) => e.localName === "button") as FakeElement);

test("back on a session, nothing untrue is said of a call before the conversation has come", async () => {
  const ended = { ...RUNNING, state: "done" as const, ended_at: "2026-12-01T10:00:09Z" };
  const gave = "run gave xylophone";
  // What the call is as the row is opened and once the person is back, and what
  // the tab says before the conversation has come and after.
  const ways = [
    { name: "still running", mark: "working", then: RUNNING, now: RUNNING, silent: false, before: SENTENCES.reading, after: SENTENCES.running },
    { name: "ended since", mark: "working", then: RUNNING, now: ended, silent: false, before: gave, after: gave },
    { name: "without output", mark: "working", then: ended, now: ended, silent: true, before: SENTENCES.noResult, after: SENTENCES.noResult },
    { name: "the person's turn", mark: "your_turn", then: RUNNING, now: RUNNING, silent: false, before: SENTENCES.noResult, after: SENTENCES.noResult },
  ] as const;
  for (const { name, mark, then, now, silent, before, after } of ways) {
    const core = new Records();
    core.record = [says("m0", "One."), burst("b1", then)];
    if (silent) {
      core.silent.add("run");
    }
    marks(core, mark);
    const plain = core.fetch;
    let hold = false;
    const held: (() => void)[] = [];
    Reflect.set(core, "fetch", async (input: string, init?: RequestInit) => {
      if (hold && input.includes("/two/conversation")) {
        await new Promise<void>((go) => held.push(go));
      }
      return plain(input, init);
    });
    await opened(core, async (page) => {
      const says = (words: string, when: string) => {
        assert.ok(text(page).includes(words), `${name}, ${when}: ${text(page)}`);
        for (const other of [SENTENCES.running, SENTENCES.noResult, SENTENCES.reading]) {
          assert.equal(text(page).includes(other), words === other, `${name}, ${when}: ${text(page)}`);
        }
      };
      await press(page, row(page, "Ran the slow tests"));
      await page.click(page.row("one"));
      core.record = [core.record[0] as Item, burst("b1", now)];
      hold = true;
      await page.click(page.row("two"));
      assert.equal(byClass(page.root, "call-row").length, 0, "the conversation hasn't come");
      says(before, "not read");
      hold = false;
      held.forEach((go) => go());
      await page.poll();
      says(after, "read");
    });
  }
});

test("a connection lost before the conversation has come is said, and no call is said to run", async () => {
  const core = new Records();
  core.record = [says("m0", "One."), burst("b1", RUNNING)];
  marks(core, "working");
  const plain = core.fetch;
  let hold = false;
  Reflect.set(core, "fetch", async (input: string, init?: RequestInit) => (hold && input.includes("/two/conversation") ? new Promise<Response>(() => {}) : plain(input, init)));
  await opened(core, async (page) => {
    await press(page, row(page, "Ran the slow tests"));
    await page.click(page.row("one"));
    hold = true;
    await page.click(page.row("two"));
    assert.ok(text(page).includes(SENTENCES.reading), text(page));
    core.gone = true;
    await page.poll();
    assert.ok(text(page).includes(SENTENCES.lost), text(page));
    assert.ok(!text(page).includes(SENTENCES.running), text(page));
  });
});

test("the list says nothing of a call with no end before the conversation has come", async () => {
  const core = new Records();
  marks(core, "working");
  core.record = [burst("b1", ...FILES.map((f) => ({ ...f, state: "running" as const })))];
  const plain = core.fetch;
  let hold = false;
  Reflect.set(core, "fetch", async (input: string, init?: RequestInit) => (hold && input.includes("/two/conversation") ? new Promise<Response>(() => {}) : plain(input, init)));
  await opened(core, async (page) => {
    await press(page, row(page, "2 files"));
    const names = () => byClass(page.root, "output-call").map((e) => e.textContent);
    assert.deepEqual(names(), ["src/a.ts Running", "src/b.ts Running"]);
    await page.click(page.row("one"));
    hold = true;
    await page.click(page.row("two"));
    assert.deepEqual(names(), ["src/a.ts", "src/b.ts"]);
  });
});

test("a call is said to run only while its session is at work", async () => {
  for (const [mark, runs] of [["working", true], ["waiting", true], ["your_turn", false], ["gone", false]] as const) {
    const core = new Records();
    core.record = [says("m0", "One."), burst("b1", RUNNING)];
    marks(core, mark);
    await opened(core, async (page) => {
      await press(page, row(page, "Ran the slow tests"));
      assert.equal(text(page).includes(SENTENCES.running), runs, `${mark}: ${text(page)}`);
    });
  }
});

test("the list says how each call stands", async () => {
  const [a, b] = FILES as [CallFact, CallFact];
  for (const [mark, note] of [["working", "Running"], ["your_turn", "Can't tell how it ended"]] as const) {
    const core = new Records();
    marks(core, mark);
    core.record = [burst("b1", { ...a, state: "failed" }, { ...b, state: "running" })];
    await opened(core, async (page) => {
      await press(page, row(page, "2 files"));
      assert.deepEqual(byClass(page.root, "output-call").map((e) => e.textContent), ["src/a.ts Failed", `src/b.ts ${note}`]);
    });
  }
});

test("a call whose size or end changed is asked for again", async () => {
  for (const [was, now] of [[{ size: 1 }, { size: 2 }], [{}, { ended_at: "2026-12-01T10:00:09Z" }]]) {
    const core = new Records();
    core.record = [burst("b1", { ...NEW, ...was })];
    await opened(core, async (page) => {
      await press(page, row(page, "Ran the import tests"));
      core.asked = [];
      await page.poll();
      assert.ok(!core.asked.includes("calls/new"), "nothing changed yet");
      core.record = [burst("b1", { ...NEW, ...now })];
      await page.poll();
      assert.ok(core.asked.includes("calls/new"), `${JSON.stringify(now)}: ${core.asked.join()}`);
    });
  }
});

test("a change that failed shows what came back", async () => {
  const core = new Records();
  core.record = [burst("b1", fact("ch", "change", "Changed src/a.ts", { files: ["src/a.ts"], file_count: 1, state: "failed" }))];
  await opened(core, async (page) => {
    await press(page, row(page, "src/a.ts"));
    assert.ok(text(page).includes("ch gave xylophone"), text(page));
  });
});

test("with earlier messages on the page a call of the newest part still has its own part read again", async () => {
  const core = new Records();
  await opened(core, async (page) => {
    await loadEarlier(page);
    core.known.clear();
    await press(page, row(page, "Ran the import tests"));
    assert.ok(text(page).includes("new gave xylophone"), text(page));
  });
});

test("a call that left an earlier part is no longer in the record", async () => {
  const core = new Records();
  // Two more before it, so that the part isn't the record's first.
  core.record = [says("a0", "Zero."), says("a1", "Half."), ...core.record];
  await opened(core, async (page) => {
    await loadEarlier(page);
    core.known.clear();
    core.record = core.record.map((item) => (item.id === "b0" ? says("s0", "Something else.") : item));
    await press(page, row(page, "Ran the first tests"));
    assert.ok(text(page).includes(SENTENCES.notInRecord), text(page));
  });
});

test("another part than the one asked for will do when it lists the call", async () => {
  const core = new Records();
  await opened(core, async (page) => {
    core.known.clear();
    core.cut = true;
    core.record = [says("q0", "One."), says("q1", "Two."), says("q2", "Three."), burst("b1", NEW), says("q3", "Four.")];
    await press(page, row(page, "Ran the import tests"));
    assert.ok(text(page).includes("new gave xylophone"), text(page));
  });
});

test("a conversation that couldn't be read says nothing of the call", async () => {
  const core = new Records();
  const plain = core.fetch;
  let bad = false;
  Reflect.set(core, "fetch", async (input: string, init?: RequestInit) =>
    bad && input.includes("/two/conversation")
      ? new Response(JSON.stringify({ schema: "bunki.conversation/v1", task: { id: "two", name: "two" }, status: "unreadable", items: [] }))
      : plain(input, init),
  );
  await opened(core, async (page) => {
    core.known.clear();
    bad = true;
    await press(page, row(page, "Ran the import tests"));
    assert.ok(text(page).includes(SENTENCES.unreadable), text(page));
    assert.ok(text(page).includes(TRY_AGAIN));
  });
});

test("each session keeps its own open row, and the call picked in it", async () => {
  const core = new Records();
  await opened(core, async (page) => {
    // By a press alone in both, and then with a file picked in both.
    await press(page, row(page, "Ran the import tests"));
    await page.click(page.row("one"));
    await press(page, row(page, "Ran the import tests"));
    await page.click(page.row("two"));
    assert.ok(text(page).includes("new gave xylophone"), text(page));
    await press(page, row(page, "Read 2 files"));
    await page.click(byClass(page.root, "output-call")[1] as FakeElement);
    await page.click(page.row("one"));
    assert.ok(text(page).includes("new gave xylophone"), text(page));
    await press(page, row(page, "Read 2 files"));
    await page.click(byClass(page.root, "output-call")[0] as FakeElement);
    await page.click(page.row("two"));
    assert.ok(text(page).includes("r1 gave xylophone"), text(page));
  });
});

test("a press on the open row shows the tab again", async () => {
  await opened(new Records(), async (page) => {
    await press(page, row(page, "Ran the import tests"));
    await page.click(byClass(page.root, "pane-tab").find((e) => e.textContent === "Steps") as FakeElement);
    assert.equal(tab(page), "Steps");
    await press(page, row(page, "Ran the import tests"));
    assert.equal(tab(page), "Output");
    assert.ok(text(page).includes("new gave xylophone"), text(page));
  });
});

test("a running call whose row left the page shows its result once it's there", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const core = new Records();
  core.record = [says("m0", "One."), burst("b1", RUNNING)];
  marks(core, "working");
  await opened(core, async (page) => {
    await press(page, row(page, "Ran the slow tests"));
    // The page holds only the latest calls of a long run, and this one was its first.
    core.record = [says("m0", "One."), burst("b1", NEW)];
    core.silent.add("run");
    await page.poll();
    assert.ok(text(page).includes(SENTENCES.noResult), text(page));
    core.silent.clear();
    t.mock.timers.tick(RUNNING_MS);
    await page.poll();
    assert.ok(text(page).includes("run gave xylophone"), text(page));
  });
});

// writes puts the person in the message box, in the middle of a sentence.
const writes = async (page: Page): Promise<FakeElement> => {
  const box = elements(page.root).find((e) => e.getAttribute("id") === "message-text");
  assert.ok(box !== undefined, "the message box is there");
  Reflect.set(box, "value", "half a sentence");
  await page.send(box, new FakeEvent("input"));
  box.focus();
  return box;
};
const TWO_RUN = FILES.map((f) => ({ ...f, state: "running" as const }));

test("whatever comes back or goes in the tab, a person who writes in the message box stays there", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const cases: [string, (core: Records) => void, string, (core: Records, page: Page) => Promise<void>, string][] = [
    ["the call ends", (core) => (core.record = [burst("b1", RUNNING)]), "Ran the slow tests", async (core, page) => {
      core.record = [burst("b1", { ...RUNNING, state: "done" })];
      await page.poll();
      await act(async () => t.mock.timers.tick(RUNNING_MS));
    }, "run gave xylophone"],
    ["the connection goes", () => {}, "Ran the import tests", async (core, page) => {
      core.gone = true;
      await page.poll();
    }, SENTENCES.lost],
    ["the row's list becomes other rows", (core) => (core.record = [burst("b1", ...TWO_RUN)]), "2 files", async (core, page) => {
      core.record = [burst("b1", ...FILES)];
      await page.poll();
    }, "src/b.ts"],
  ];
  for (const [what, before, words, change, after] of cases) {
    const core = new Records();
    marks(core, "working");
    before(core);
    await opened(core, async (page) => {
      await press(page, row(page, words));
      const box = await writes(page);
      await change(core, page);
      assert.ok(text(page).includes(after), `${what}: ${text(page)}`);
      same(page.focused, box, `${what}: the focus left the message box`);
      assert.equal(Reflect.get(box, "value"), "half a sentence", what);
    });
  }
});

test("a long output isn't drawn again while a person writes, nor does it lay the page out", async (t) => {
  const counting: { localStorage: Pick<Storage, "getItem">; bunkiRedraws?: () => Redraws } = { localStorage: { getItem: (key) => (key === REDRAWS_KEY ? "1" : null) } };
  countRedraws(counting);
  t.after(() => countRedraws({ localStorage: { getItem: () => null } }));
  const core = new Records();
  core.long = 256 * 1024;
  await opened(core, async (page) => {
    await press(page, row(page, "Ran the import tests"));
    assert.ok(text(page).length > core.long, "all of it is there");
    const drawn = () => counting.bunkiRedraws?.()["output"];
    const before = drawn();
    assert.deepEqual(before, { new: 1 });
    const box = await writes(page);
    for (const words of ["half a sentence, a", "half a sentence, an", "half a sentence, and"]) {
      Reflect.set(box, "value", words);
      await page.send(box, new FakeEvent("input"));
    }
    assert.deepEqual(drawn(), before);
  });
  // A key press in the page doesn't lay out what's inside the box, however long it is.
  const box = /\n\.output-text \{([^}]*)\}/.exec(readFileSync("src/styles.css", "utf8"))?.[1] ?? "";
  assert.match(box, /^\s*contain: content;$/m);
});

test("a call's answer that comes while a person writes takes no focus, nor does the button it takes away", async () => {
  const core = new Records();
  const plain = core.fetch;
  let answer: (() => void) | undefined;
  let fails = true;
  Reflect.set(core, "fetch", async (input: string, init?: RequestInit) => {
    if (!input.includes("/calls/")) {
      return plain(input, init);
    }
    if (fails) {
      return new Response("{}", { status: 500 });
    }
    await new Promise<void>((resolve) => (answer = resolve));
    return plain(input, init);
  });
  await opened(core, async (page) => {
    await press(page, row(page, "Ran the import tests"));
    const again = elements(page.root).find((e) => e.textContent === TRY_AGAIN && e.localName === "button");
    assert.ok(again !== undefined, text(page));
    fails = false;
    // Pressed without the focus, as a browser that gives buttons none has it.
    const box = await writes(page);
    await page.click(again);
    same(page.focused, box, "the button that went took the focus along");
    await act(async () => answer?.());
    assert.ok(text(page).includes("new gave xylophone"), text(page));
    same(page.focused, box, "the answer took the focus");
  });
});

test("the list still says how a call ended before the conversation has come", async () => {
  const core = new Records();
  marks(core, "working");
  core.record = [burst("b1", { ...(FILES[0] as CallFact), state: "failed" }, { ...(FILES[1] as CallFact), state: "running" })];
  const plain = core.fetch;
  let hold = false;
  Reflect.set(core, "fetch", async (input: string, init?: RequestInit) => (hold && input.includes("/two/conversation") ? new Promise<Response>(() => {}) : plain(input, init)));
  await opened(core, async (page) => {
    await press(page, row(page, "2 files"));
    await page.click(page.row("one"));
    hold = true;
    await page.click(page.row("two"));
    assert.deepEqual(byClass(page.root, "output-call").map((e) => e.textContent), ["src/a.ts Failed", "src/b.ts"]);
  });
});

test("with the connection lost, the list leaves no call as running", async () => {
  const core = new Records();
  marks(core, "working");
  core.record = [burst("b1", ...TWO_RUN)];
  await opened(core, async (page) => {
    await press(page, row(page, "2 files"));
    const names = () => byClass(page.root, "output-call").map((e) => e.textContent);
    assert.deepEqual(names(), ["src/a.ts Running", "src/b.ts Running"]);
    core.gone = true;
    await page.poll();
    assert.ok(names().every((n) => !n.includes("Running")), names().join());
    assert.equal(names().length, 2);
  });
});

test("a call picked from a row that left the page leads back to all of the row's calls", async () => {
  const core = new Records();
  const three = [...FILES, fact("r2", "read", "Read src/c.ts", { files: ["src/c.ts"], file_count: 1 })];
  core.record = [says("m0", "One."), burst("b1", ...three)];
  await opened(core, async (page) => {
    await press(page, row(page, "Read 3 files"));
    core.record = [says("m0", "One."), burst("b9", NEW)];
    await page.poll();
    const names = () => byClass(page.root, "output-call").map((e) => e.textContent);
    await press(page, byClass(page.root, "output-call")[2] as FakeElement);
    assert.ok(text(page).includes("r2 gave xylophone"), text(page));
    await press(page, byClass(one(page.root, "output-title"), "head-button")[0] as FakeElement);
    assert.deepEqual(names(), ["src/a.ts", "src/b.ts", "src/c.ts"]);
  });
});

// A browser needn't give a pressed button the focus.
test("a row pressed without getting the focus leads back to where the focus was, in the conversation or the message box", async () => {
  await opened(new Records(), async (page) => {
    await page.click(row(page, "Ran the import tests"));
    await press(page, one(page.root, "pane-back"));
    assert.equal(byClass(page.root, "pane").length, 0);
    same(page.focused, one(page.root, "main"), "the focus isn't in the conversation");
    const box = await writes(page);
    await page.click(row(page, "Ran the import tests"));
    await press(page, one(page.root, "pane-back"));
    same(page.focused, box, "the focus is back in the message box");
  }, 900);
});

test("a session listed as at work whose conversation is gone or can't be read has no call told to run or to be read", async () => {
  for (const what of ["gone", "unreadable"]) {
    const core = new Records();
    core.record = [burst("b1", ...TWO_RUN)];
    marks(core, "working");
    const plain = core.fetch;
    let gone = false;
    Reflect.set(core, "fetch", async (input: string, init?: RequestInit) => {
      if (!gone || !input.includes("/two/conversation")) {
        return plain(input, init);
      }
      const task = { id: "two", name: "two" };
      return what === "gone" ? new Response("{}", { status: 404 }) : new Response(JSON.stringify({ schema: "bunki.conversation/v1", task, status: "unreadable", items: [], start: "0", end: "0" }));
    });
    await opened(core, async (page) => {
      await press(page, row(page, "2 files"));
      await page.click(page.row("one"));
      gone = true;
      await page.click(page.row("two"));
      await page.poll();
      const names = () => byClass(page.root, "output-call").map((e) => e.textContent);
      assert.deepEqual(names(), ["src/a.ts Can't tell how it ended", "src/b.ts Can't tell how it ended"], what);
      await press(page, byClass(page.root, "output-call")[0] as FakeElement);
      assert.ok(text(page).includes(SENTENCES.noResult), `${what}: ${text(page)}`);
    });
  }
});

test("the change that failed in a row of several shows what came back, and the one that went well only its lines", async () => {
  const core = new Records();
  const edit = (i: number, state: CallFact["state"]) => fact(`e${i}`, "change", `Changed src/e${i}.ts`, { files: [`src/e${i}.ts`], file_count: 1, state });
  core.record = [burst("b1", edit(0, "done"), edit(1, "failed"))];
  await opened(core, async (page) => {
    await press(page, row(page, "2 files"));
    await page.click(byClass(page.root, "output-call")[1] as FakeElement);
    assert.ok(text(page).includes("e1 gave xylophone"), text(page));
    await page.click(one(one(page.root, "output-title"), "head-button"));
    await page.click(byClass(page.root, "output-call")[0] as FakeElement);
    assert.ok(text(page).includes("run e0") && !text(page).includes("xylophone"), text(page));
  });
});

test("a row of an earlier part opened after one of the newest has its own part read again", async () => {
  const core = new Records();
  await opened(core, async (page) => {
    await loadEarlier(page);
    await press(page, row(page, "Ran the import tests"));
    core.known.clear();
    await press(page, row(page, "Ran the first tests"));
    assert.ok(text(page).includes("old gave xylophone"), text(page));
  });
});
