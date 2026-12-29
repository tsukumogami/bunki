// The pane's Output tab: what it shows of the open row, and when it reads.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { SENTENCES, type CallAnswer, type CallText } from "../src/output";
import { BACK, NOTHING_OPEN, OutputTab, RUNNING_MS, TRY_AGAIN, type OpenOutput, type OutputCall } from "../src/OutputTab";
import type { FakeElement } from "./dom";
import { focused, settle, withView, type View } from "./headerpage";

const noop = () => {};
const call = (id: string, over: Partial<OutputCall> = {}): OutputCall => ({ id, kind: "command", words: { text: `Ran ${id}` }, note: "", state: "done", ...over });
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
const without = (id: string, status: string, over: Partial<CallText> = {}): CallAnswer => {
  const a = gave(id, "", over);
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
  refresh?: (call: string, signal: AbortSignal) => Promise<boolean>;
  onPick?: (id: string | undefined) => void;
  onGone?: () => void;
}
const tab = (core: Core, { open = row(), live = true, connected = true, refresh, onPick = noop, onGone }: Shown = {}) => (
  <OutputTab open={open} live={live} connected={connected} read={core.read} refresh={refresh} onPick={onPick} onGone={onGone} />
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
    assert.deepEqual(boxes(view), [text, "run c1"]);
    assert.equal(status(view), SENTENCES.arrived);
    for (const box of view.all("output-text")) {
      assert.equal(box.getAttribute("tabindex"), "0");
      assert.equal(box.getAttribute("dir"), "ltr");
    }
    assert.ok(view.find((e) => ["a", "b", "img"].includes(e.localName)) === undefined);
  });
});

test("the output stands first and without a name above it, and what the call was given below", async () => {
  const core = new Core();
  await withView(tab(core), async (view) => {
    await core.answer(0, gave("c1", "3 passed"));
    assert.equal(view.root.textContent, `Ran c1${SENTENCES.arrived}3 passedCommandrun c1`);
    assert.deepEqual(view.all("output-text").map((e) => e.getAttribute("aria-label")), ["Output", "Command"]);
  });
});

test("a change shows its lines, and what it answered only when it didn't go well", async () => {
  const parts = [{ label: "file", text: "/made-up/reader/rows", left_out: 0 }, { label: "removed", text: "stop", left_out: 0 }, { label: "added", text: "go on", left_out: 0 }];
  const seen = async (state: OutputCall["state"], file: string) => {
    const core = new Core();
    const words = { text: "Changed", file };
    let text: string | undefined;
    await withView(tab(core, { open: row({ words, calls: [call("c1", { kind: "change", words, state })] }) }), async (view) => {
      await core.answer(0, gave("c1", "It answered.", { input: { parts } }));
      text = view.root.textContent ?? undefined;
      assert.equal(view.find((e) => e.localName === "code" && e.textContent === file), undefined, "the title is in the window's own font");
    });
    return text;
  };
  const lines = "- stop+ go on";
  assert.equal(await seen("done", "reader/rows"), `Changed reader/rows${SENTENCES.arrived}${lines}`);
  assert.equal(await seen("running", "reader/rows"), `Changed reader/rows${SENTENCES.arrived}${lines}`);
  for (const state of ["failed", "denied", "stopped", "unknown"] as const) {
    assert.equal(await seen(state, "reader/rows"), `Changed reader/rows${SENTENCES.arrived}${lines}OutputIt answered.`, state);
  }
  assert.equal(await seen("done", "rows"), `Changed rows${SENTENCES.arrived}${lines}File/made-up/reader/rows`);
});

test("a second row shows only its own text, whatever order the answers come in", async () => {
  const core = new Core();
  const second = row({ words: { text: "Ran c2" }, calls: [call("c2")] });
  await withView(tab(core), async (view) => {
    await view.draw(tab(core, { open: second }));
    assert.ok(core.asked[0]?.signal.aborted);
    await core.answer(1, gave("c2", "second"));
    await core.answer(0, gave("c1", "first"));
    assert.deepEqual(boxes(view), ["second", "run c2"]);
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
    assert.deepEqual(boxes(view), ["done", "run c1"]);
  });
});

// clock moves the timers on, and lets what they started go as far as it can.
function clock(t: TestContext): (ms: number) => Promise<void> {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  return async (ms) => {
    await act(async () => t.mock.timers.tick(ms));
    await settle();
  };
}

test("a running call is asked for until it has a result, one read at a time", async (t) => {
  assert.ok(RUNNING_MS < 2000, "a result shows within 2 seconds of its end");
  const pass = clock(t);
  const core = new Core();
  const running = row({ calls: [call("c1", { state: "running" })] });
  await withView(tab(core, { open: running }), async (view) => {
    await core.answer(0, without("c1", "no_result"));
    await pass(RUNNING_MS);
    assert.equal(core.asked.length, 2);
    await pass(10 * RUNNING_MS);
    assert.equal(core.asked.length, 2, "not while one is under way");
    await core.answer(1, { ok: false, reason: "lost" });
    assert.equal(status(view), SENTENCES.running, "a read that failed changes nothing");
    assert.deepEqual(boxes(view), ["run c1"]);
    await pass(RUNNING_MS);
    await core.answer(2, gave("c1", "done"));
    assert.deepEqual(boxes(view), ["done", "run c1"], "before the conversation tells of the end");
    assert.equal(status(view), SENTENCES.arrived);
    await pass(10 * RUNNING_MS);
    assert.equal(core.asked.length, 3, "and no more once it's there");
  });
});

test("a running call whose record goes says so at once", async (t) => {
  const pass = clock(t);
  const core = new Core();
  await withView(tab(core, { open: row({ calls: [call("c1", { state: "running" })] }) }), async (view) => {
    await core.answer(0, without("c1", "no_result"));
    await pass(RUNNING_MS);
    await core.answer(1, without("c1", "record_gone"));
    assert.equal(status(view), SENTENCES.recordGone);
    await pass(3 * RUNNING_MS);
    assert.equal(core.asked.length, 2);
  });
});

test("a running call that bunki-core no longer knows has its conversation read again", async (t) => {
  const pass = clock(t);
  const core = new Core();
  const read: string[] = [];
  const refresh = async (id: string) => read.push(id) > 0;
  await withView(tab(core, { open: row({ calls: [call("c1", { state: "running" })] }), refresh }), async (view) => {
    await core.answer(0, without("c1", "no_result"));
    await pass(RUNNING_MS);
    await core.answer(1, without("c1", "not_in_record"));
    assert.equal(status(view), SENTENCES.running);
    assert.deepEqual(read, []);
    await core.answer(2, without("c1", "not_in_record"));
    assert.deepEqual(read, ["c1"]);
    await core.answer(3, without("c1", "not_in_record"));
    assert.equal(status(view), SENTENCES.notInRecord);
  });
});

test("a slow read of the conversation isn't started over by the next ask for a running call", async (t) => {
  const pass = clock(t);
  const core = new Core();
  const signals: AbortSignal[] = [];
  const refresh = (_: string, signal: AbortSignal) => {
    signals.push(signal);
    return new Promise<boolean>(() => {});
  };
  await withView(tab(core, { open: row({ calls: [call("c1", { state: "running" })] }), refresh }), async (view) => {
    await core.answer(0, without("c1", "no_result"));
    await pass(RUNNING_MS);
    await core.answer(1, without("c1", "not_in_record"));
    await core.answer(2, without("c1", "not_in_record"));
    await pass(5 * RUNNING_MS);
    assert.equal(core.asked.length, 3);
    assert.deepEqual(signals.map((s) => s.aborted), [false]);
    assert.equal(status(view), SENTENCES.running);
  });
});

test("a change's answer waits until it's known how the change went", async (t) => {
  const pass = clock(t);
  const core = new Core();
  const open = (state: "running" | "failed") => tab(core, { open: row({ calls: [call("c1", { kind: "change", state })] }) });
  await withView(open("running"), async (view) => {
    await core.answer(0, without("c1", "no_result"));
    await pass(RUNNING_MS);
    await core.answer(1, gave("c1", "the change's answer"));
    assert.ok(!boxes(view).includes("the change's answer"));
    await view.draw(open("failed"));
    await core.answer(2, gave("c1", "the change's answer"));
    assert.ok(boxes(view).includes("the change's answer"));
  });
});

test("a running call isn't asked for with no connection, in a window nobody sees, once it can't be said to run, or after it's closed", async (t) => {
  const pass = clock(t);
  const core = new Core();
  const running = row({ calls: [call("c1", { state: "running" })] });
  await withView(tab(core, { open: running }), async (view) => {
    await core.answer(0, without("c1", "no_result"));
    Reflect.set(document, "hidden", true);
    try {
      await pass(3 * RUNNING_MS);
    } finally {
      Reflect.deleteProperty(document, "hidden");
    }
    assert.equal(core.asked.length, 1, "hidden");
    await view.draw(tab(core, { open: running, live: false }));
    await pass(3 * RUNNING_MS);
    assert.equal(core.asked.length, 1, "not at work");
    await view.draw(tab(core, { open: running }));
    await pass(RUNNING_MS);
    assert.equal(core.asked.length, 2, "at work again");
    await view.draw(tab(core, { open: running, connected: false }));
    assert.ok(core.asked[1]?.signal.aborted);
    await pass(3 * RUNNING_MS);
    assert.equal(core.asked.length, 2, "no connection");
    await view.draw(tab(core, { open: running }));
    await core.answer(2, without("c1", "no_result"));
    await view.draw(<></>);
    await pass(3 * RUNNING_MS);
    assert.equal(core.asked.length, 3, "closed");
  });
});

test("the focus is handed on when Try again goes, by a press or with the connection", async () => {
  for (const how of ["press", "lost"]) {
    const core = new Core();
    let gone = 0;
    const onGone = () => void gone++;
    await withView(tab(core, { onGone }), async (view) => {
      await core.answer(0, without("c1", "unreadable"));
      view.find((e) => e.textContent === TRY_AGAIN && e.localName === "button")?.focus();
      if (how === "press") {
        await view.press(TRY_AGAIN);
      } else {
        await view.draw(tab(core, { onGone, connected: false }));
      }
      assert.equal(view.has(TRY_AGAIN), false);
      assert.equal(gone, 1, how);
    });
  }
});

test("the focus is handed on when the box, the way back or the name it's on goes", async () => {
  const calls = [call("c1"), call("c2")];
  const left = { calls: [call("c1")] };
  const goes: Record<string, { from: OpenOutput; on: (view: View) => FakeElement | undefined; to: OpenOutput; reread?: CallAnswer }> = {
    "a box": { from: row(left), on: (v) => v.all("output-text")[0], to: row(left), reread: { ok: false, reason: "lost" } },
    "a box whose record goes": { from: row(left), on: (v) => v.all("output-text")[0], to: row(left), reread: without("c1", "record_gone", { input: { parts: [] } }) },
    "the way back": { from: row({ calls, picked: "c1" }), on: (v) => v.all("head-button")[0], to: row({ ...left, picked: "c1" }) },
    "a name": { from: row({ calls }), on: (v) => v.all("output-call")[1], to: row(left) },
  };
  for (const [what, { from, on, to, reread }] of Object.entries(goes)) {
    const core = new Core();
    let gone = 0;
    const onGone = () => void gone++;
    await withView(tab(core, { open: from, onGone }), async (view) => {
      if (from.picked !== undefined || from.calls.length === 1) {
        await core.answer(0, gave("c1", "text"));
      }
      const el = on(view);
      assert.ok(el, what);
      el.focus();
      if (reread !== undefined) {
        await view.draw(tab(core, { open: from, onGone, connected: false }));
        await view.draw(tab(core, { open: from, onGone }));
        assert.equal(gone, 0, `${what} is still there`);
        await core.answer(1, reread);
      } else {
        await view.draw(tab(core, { open: to, onGone }));
      }
      assert.equal(gone, 1, what);
    });
  }
});

test("a session or an agent that bunki-core no longer has is said to have no record", async (t) => {
  const core = new Core();
  await withView(tab(core), async (view) => {
    await core.answer(0, { ok: false, reason: "gone" });
    assert.equal(status(view), SENTENCES.recordGone);
    assert.equal(view.has(TRY_AGAIN), false);
  });
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const open = row({ calls: [call("c1", { state: "running" })] });
  await withView(tab(core, { open }), async (view) => {
    await core.answer(1, without("c1", "no_result"));
    await act(async () => t.mock.timers.tick(RUNNING_MS));
    await core.answer(2, { ok: false, reason: "gone" });
    await core.answer(3, { ok: false, reason: "gone" });
    assert.equal(status(view), SENTENCES.recordGone, "a running call's too");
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
      assert.deepEqual(boxes(view), ["there", "run c1"]);
    });
  }
  const said: [string, string][] = [["record_gone", SENTENCES.recordGone], ["a_later_word", SENTENCES.unknown]];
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
  const refreshed: string[] = [];
  const refresh = (call: string) => {
    refreshed.push(call);
    return Promise.resolve(true);
  };
  await withView(tab(core, { open: row({ agent: "a1" }), refresh }), async (view) => {
    await core.answer(0, without("c1", "not_in_record"));
    assert.deepEqual(refreshed, ["c1"]);
    assert.deepEqual(core.asked.map((a) => a.agent), ["a1", "a1"]);
    assert.equal(status(view), SENTENCES.reading);
    await core.answer(1, without("c1", "not_in_record"));
    assert.equal(status(view), SENTENCES.notInRecord, "the record lost it since its part was read");
    assert.equal(view.has(TRY_AGAIN), false);
    assert.deepEqual(refreshed, ["c1"], "once, not over and over");
  });
});

test("a call that's still not known isn't said to have left the record, and its part can be read again", async () => {
  const unread: [string, (() => Promise<boolean>) | undefined][] = [
    ["the part wasn't read", () => Promise.resolve(false)],
    ["the read broke off", () => Promise.reject(new Error("broke off"))],
    ["there's no way to read it", undefined],
  ];
  for (const [why, first] of unread) {
    const core = new Core();
    let read = first;
    let times = 0;
    const refresh = () => {
      times++;
      return read?.() ?? Promise.resolve(false);
    };
    await withView(tab(core, first === undefined ? {} : { refresh }), async (view) => {
      await core.answer(0, without("c1", "not_in_record"));
      await settle();
      assert.equal(status(view), SENTENCES.unreadable, why);
      assert.equal(core.asked.length, 1, "nothing new to ask for");
      assert.equal(view.has(TRY_AGAIN), true, why);
      if (first === undefined) {
        return;
      }
      read = () => Promise.resolve(true);
      await view.press(TRY_AGAIN);
      await core.answer(1, without("c1", "not_in_record"));
      assert.equal(times, 2, "the part is read again");
      await core.answer(2, gave("c1", "there"));
      assert.deepEqual(boxes(view), ["there", "run c1"]);
    });
  }
});

test("a call opened long after its conversation was read shows its text once that's read again", async () => {
  const core = new Core();
  let read = noop;
  const refresh = () => new Promise<boolean>((resolve) => (read = () => resolve(true)));
  await withView(tab(core, { refresh }), async (view) => {
    await core.answer(0, without("c1", "not_in_record"));
    assert.equal(core.asked.length, 1, "the call waits for the conversation");
    assert.equal(status(view), SENTENCES.reading, "and the tab isn't empty meanwhile");
    read();
    await settle();
    assert.equal(core.asked.length, 2);
    await core.answer(1, gave("c1", "3 passed"));
    assert.deepEqual(boxes(view), ["3 passed", "run c1"]);
    assert.equal(status(view), SENTENCES.arrived);
  });
});

test("a lost connection says so, and the text is read again when it's back", async () => {
  const core = new Core();
  await withView(tab(core), async (view) => {
    await core.answer(0, gave("c1", "old"));
    await view.draw(tab(core, { connected: false }));
    assert.equal(status(view), SENTENCES.lost);
    assert.deepEqual(boxes(view), ["old", "run c1"]);
    await view.draw(tab(core));
    assert.equal(core.asked.length, 2);
    assert.equal(status(view), SENTENCES.reading, "the old text isn't told to be how it stands");
    await core.answer(1, gave("c1", "new"));
    assert.deepEqual(boxes(view), ["new", "run c1"]);
    assert.equal(status(view), SENTENCES.arrived);
  });
  await withView(tab(core, { connected: false }), async (view) => {
    assert.equal(status(view), SENTENCES.lostEmpty);
    assert.equal(core.asked.length, 2, "nothing is asked without a connection");
  });
});

test("reading a call's part ends with the call's view", async () => {
  const core = new Core();
  let signal: AbortSignal | undefined;
  const refresh = (_: string, s: AbortSignal) => {
    signal = s;
    return new Promise<boolean>(() => {});
  };
  await withView(tab(core, { refresh }), async (view) => {
    await core.answer(0, without("c1", "not_in_record"));
    assert.equal(signal?.aborted, false);
    await view.draw(<></>);
    assert.equal(signal?.aborted, true);
  });
});

test("a row of several calls lists them, and leads to one and back", async () => {
  const core = new Core();
  const calls = [call("c1", { words: { text: "Read", file: "reader/rows" } }), call("c2", { words: { text: "Read", file: "reader/text" }, note: "Failed" })];
  let picked: string | undefined;
  await withView(<></>, async (view) => {
    const draw = () => view.draw(tab(core, { open: row({ words: { text: "Read 2 files" }, calls, picked }), onPick: (id) => (picked = id) }));
    await draw();
    assert.equal(view.root.textContent, "Read 2 filesreader/rowsreader/textFailed");
    assert.equal(core.asked.length, 0);
    await view.press("reader/textFailed");
    assert.equal(picked, "c2");
    await draw();
    assert.equal(focused()?.getAttribute("aria-label"), BACK);
    await core.answer(0, gave("c2", "text"));
    assert.deepEqual(boxes(view), ["text", "run c2"]);
    await view.press(BACK);
    await draw();
    assert.deepEqual(boxes(view), []);
    assert.equal(focused()?.textContent, "reader/textFailed");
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
