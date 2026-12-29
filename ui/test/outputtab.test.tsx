// The pane's Output tab: what it shows of the open row, and when it reads.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { SENTENCES, type CallAnswer, type CallText } from "../src/output";
import { BACK, NOTHING_OPEN, OutputTab, TRY_AGAIN, type OpenOutput, type OutputCall } from "../src/OutputTab";
import { focused, settle, withView, type View } from "./headerpage";

const noop = () => {};
const call = (id: string, over: Partial<OutputCall> = {}): OutputCall => ({ id, words: { text: `Ran ${id}` }, note: "", state: "done", ...over });
const row = (over: Partial<OpenOutput> = {}): OpenOutput => ({ session: "s1", words: { text: "Ran c1" }, calls: [call("c1")], ...over });

function gave(id: string, head: string, over: Partial<CallText> = {}): CallAnswer {
  return {
    ok: true,
    doc: {
      schema: "bunki.call/v1",
      session: "s1",
      call: id,
      status: "ok",
      input: { parts: [{ label: "command", text: `run ${id}`, left_out: 0 }] },
      result: { head, tail: "", left_out: 0, images: 0, others: 0, rest_gone: false },
      ...over,
    },
  };
}
const without = (id: string, status: string): CallAnswer => {
  const a = gave(id, "");
  assert.ok(a.ok);
  const { result: _, ...doc } = a.doc;
  return { ok: true, doc: { ...doc, status } };
};

// Core is a stand-in for bunki-core whose answers come when the test says.
class Core {
  asked: { call: string; agent: string | undefined; signal: AbortSignal; answer: (a: CallAnswer) => Promise<void> }[] = [];
  read = (_: string, id: string, agent: string | undefined, signal: AbortSignal): Promise<CallAnswer> =>
    new Promise((resolve) => {
      this.asked.push({
        call: id,
        agent,
        signal,
        answer: async (a) => {
          resolve(a);
          await settle();
        },
      });
    });

  async answer(n: number, a: CallAnswer): Promise<void> {
    const it = this.asked[n];
    assert.ok(it, `read ${n}`);
    await it.answer(a);
  }
}

interface Shown {
  open?: OpenOutput | undefined;
  live?: boolean;
  connected?: boolean;
  refresh?: () => Promise<void>;
  onPick?: (id: string | undefined) => void;
}
const tab = (core: Core, { open = row(), live = true, connected = true, refresh, onPick = noop }: Shown = {}) => (
  <OutputTab open={open} live={live} connected={connected} read={core.read} refresh={refresh} onPick={onPick} />
);
const status = (view: View) => view.role("status")?.textContent;
const boxes = (view: View) => view.all("output-text").map((e) => e.textContent);

test("with nothing open it says so and reads nothing", async () => {
  const core = new Core();
  await withView(<OutputTab open={undefined} live connected read={core.read} onPick={noop} />, async (view) => {
    assert.equal(view.root.textContent, NOTHING_OPEN);
    assert.equal(core.asked.length, 0);
  });
});

test("a call's text shows as it was recorded, in boxes a key can reach", async () => {
  const text = "<b>bold</b> [a](https://a.example) \u001b[31mred \u202eback";
  const core = new Core();
  await withView(tab(core), async (view) => {
    assert.equal(status(view), SENTENCES.reading);
    await core.answer(0, gave("c1", text));
    assert.deepEqual(boxes(view), ["run c1", text]);
    assert.equal(status(view), SENTENCES.arrived);
    for (const box of view.all("output-text")) {
      assert.equal(box.getAttribute("tabindex"), "0");
      assert.equal(box.getAttribute("dir"), "ltr");
    }
    assert.ok(view.find((e) => ["a", "b", "img"].includes(e.localName)) === undefined);
  });
});

test("a second row shows only its own text, whatever order the answers come in", async () => {
  const core = new Core();
  const second = row({ words: { text: "Ran c2" }, calls: [call("c2")] });
  await withView(tab(core), async (view) => {
    await view.draw(tab(core, { open: second }));
    assert.ok(core.asked[0]?.signal.aborted);
    await core.answer(1, gave("c2", "second"));
    await core.answer(0, gave("c1", "first"));
    assert.deepEqual(boxes(view), ["run c2", "second"]);
  });
  const other = new Core();
  await withView(tab(other), async (view) => {
    await other.answer(0, gave("c1", "first"));
    await view.draw(tab(other, { open: second }));
    assert.deepEqual(boxes(view), [], "the first one's text is gone at once");
    await view.draw(tab(other));
    assert.deepEqual(boxes(view), [], "and it's read again, not kept");
    assert.equal(other.asked.length, 3);
  });
});

test("a running call shows what it was given, and its result once it ends", async () => {
  const core = new Core();
  await withView(tab(core, { open: row({ calls: [call("c1", { state: "running" })] }) }), async (view) => {
    await core.answer(0, without("c1", "no_result"));
    assert.equal(status(view), SENTENCES.running);
    assert.deepEqual(boxes(view), ["run c1"]);
    await view.draw(tab(core, { open: row({ calls: [call("c1", { state: "running" })] }) }));
    assert.equal(core.asked.length, 1, "the same facts ask for nothing");
    await view.draw(tab(core, { open: row({ calls: [call("c1", { endedAt: "2026-11-30T10:00:05Z", size: 4 })] }) }));
    assert.equal(core.asked.length, 2);
    assert.deepEqual(boxes(view), ["run c1"], "what it was given stays meanwhile");
    await core.answer(1, gave("c1", "done"));
    assert.deepEqual(boxes(view), ["run c1", "done"]);
  });
});

test("a read that failed can be tried again, and other reasons can't", async () => {
  for (const failed of [without("c1", "unreadable"), { ok: false, reason: "lost" } as CallAnswer]) {
    const core = new Core();
    await withView(tab(core), async (view) => {
      await core.answer(0, failed);
      assert.equal(status(view), SENTENCES.unreadable);
      await view.press(TRY_AGAIN);
      assert.equal(view.has(TRY_AGAIN), false, "not while it's read");
      await core.answer(1, gave("c1", "there"));
      assert.deepEqual(boxes(view), ["run c1", "there"]);
    });
  }
  const said: [string, string][] = [["record_gone", SENTENCES.recordGone], ["not_in_record", SENTENCES.notInRecord], ["a_later_word", SENTENCES.unknown]];
  for (const [word, sentence] of said) {
    const core = new Core();
    await withView(tab(core), async (view) => {
      await core.answer(0, without("c1", word));
      assert.equal(status(view), sentence);
      assert.equal(view.has(TRY_AGAIN), false, word);
    });
  }
});

test("a call bunki-core doesn't know yet is asked for again once its conversation is read", async () => {
  const core = new Core();
  let refreshed = 0;
  const refresh = () => {
    refreshed++;
    return Promise.resolve();
  };
  await withView(tab(core, { open: row({ agent: "a1" }), refresh }), async (view) => {
    await core.answer(0, without("c1", "not_in_record"));
    assert.equal(refreshed, 1);
    assert.deepEqual(core.asked.map((a) => a.agent), ["a1", "a1"]);
    assert.equal(status(view), SENTENCES.reading);
    await core.answer(1, without("c1", "not_in_record"));
    assert.equal(status(view), SENTENCES.notInRecord);
    assert.equal(refreshed, 1, "once, not over and over");
  });
});

test("a lost connection says so, and the text is read again when it's back", async () => {
  const core = new Core();
  await withView(tab(core), async (view) => {
    await core.answer(0, gave("c1", "old"));
    await view.draw(tab(core, { connected: false }));
    assert.equal(status(view), SENTENCES.lost);
    assert.deepEqual(boxes(view), ["run c1", "old"]);
    await view.draw(tab(core));
    assert.equal(core.asked.length, 2);
    await core.answer(1, gave("c1", "new"));
    assert.deepEqual(boxes(view), ["run c1", "new"]);
  });
  await withView(tab(core, { connected: false }), async (view) => {
    assert.equal(status(view), SENTENCES.lostEmpty);
    assert.equal(core.asked.length, 2, "nothing is asked without a connection");
  });
});

test("a row of several calls lists them, and leads to one and back", async () => {
  const core = new Core();
  const calls = [call("c1", { words: { text: "Read", file: "reader/rows" } }), call("c2", { words: { text: "Read", file: "reader/text" }, note: "Failed" })];
  let picked: string | undefined;
  await withView(<></>, async (view) => {
    const draw = () => view.draw(tab(core, { open: row({ words: { text: "Read 2 files" }, calls, picked }), onPick: (id) => (picked = id) }));
    await draw();
    assert.equal(view.root.textContent, "Read 2 filesRead reader/rowsRead reader/textFailed");
    assert.equal(core.asked.length, 0);
    await view.press("Read reader/textFailed");
    assert.equal(picked, "c2");
    await draw();
    assert.equal(focused()?.getAttribute("aria-label"), BACK);
    await core.answer(0, gave("c2", "text"));
    assert.deepEqual(boxes(view), ["run c2", "text"]);
    await view.press(BACK);
    await draw();
    assert.deepEqual(boxes(view), []);
    assert.equal(focused()?.textContent, "Read reader/textFailed");
  });
});

test("images, a missing rest and an empty output each have their words", async () => {
  const said = async (result: object) => {
    const core = new Core();
    let text = "";
    await withView(tab(core), async (view) => {
      await core.answer(0, gave("c1", "", { result: { head: "", tail: "", left_out: 0, images: 0, others: 0, rest_gone: false, ...result } }));
      text = view.all("output-note").map((e) => e.textContent).join("|");
    });
    return text;
  };
  assert.equal(await said({}), SENTENCES.empty);
  assert.equal(await said({ rest_gone: true }), SENTENCES.restGone);
  assert.match(await said({ images: 1 }), /^It gave an image/);
});
