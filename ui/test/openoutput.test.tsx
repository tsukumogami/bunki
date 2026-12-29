// A row of the conversation and the pane's Output tab in the whole page: what a
// press opens, and how the call's part of the conversation is read again when
// bunki-core no longer knows the call.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import type { Fetch } from "../src/api";
import { BACK as TO_CONVERSATION } from "../src/SidePane";
import { NOTHING_OPEN } from "../src/OutputTab";
import { SENTENCES } from "../src/output";
import type { CallFact, Item } from "../src/types";
import { byClass, Core, memory, one, same, withPage, type Page } from "./framepage";
import { elements, type FakeElement } from "./dom";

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

  private part(id: string, query: URLSearchParams) {
    const n = this.record.length;
    const end = Number(query.get("before") ?? n);
    const start = Number(query.get("from") ?? Math.max(0, end - 2));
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
    await page.click(one(page.root, "refresh"));
    assert.ok(text(page).includes("run gave xylophone"), text(page));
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
    await page.click(one(page.root, "refresh"));
    assert.ok(text(page).includes(SENTENCES.lost), text(page));
    assert.deepEqual(marked(page), ["Ran the import tests"]);
  });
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
