// A row of the conversation and the pane's Output tab in the whole page: what a
// press opens, and how the call's part of the conversation is read again when
// bunki-core no longer knows the call.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { BACK as TO_CONVERSATION } from "../src/SidePane";
import { NOTHING_OPEN, RUNNING_MS, TRY_AGAIN } from "../src/OutputTab";
import { SENTENCES } from "../src/output";
import { countRedraws, REDRAWS_KEY, type Redraws } from "../src/redraws";
import type { CallFact, Item } from "../src/types";
import { byClass, Core, memory, one, same, withPage, type Page } from "./framepage";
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
      return new Response(JSON.stringify(what === "calls" ? this.callText(id, rest.slice(1)) : this.part(id, new URLSearchParams(rest))));
    };
    Reflect.set(this, "fetch", own);
  }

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
    return state === "running" ? { ...doc, status: "no_result", input } : { ...doc, status: "ok", input, result: { head: `${call} gave xylophone`, tail: "", left_out: 0, images: 0, others: 0, rest_gone: false } };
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
