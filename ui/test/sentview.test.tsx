// A sent message and what takes its place are never on the page together, and
// never both missing: every draw is recorded, also those React makes by
// itself after an effect.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act, Profiler } from "react";
import { SentMessages, type Shown } from "../src/sent";
import { SENDING, SENT_HELD, SENT_WAITING, SentView, useStanding } from "../src/SentView";
import type { Held, Item } from "../src/types";
import { installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
const { createRoot } = await import("react-dom/client");

const PRESSED = Date.parse("2026-12-01T10:00:00Z");
const NOTHING: Shown = { items: [], earlier: false, task: { mark: "working" } };

function item(id: string, text: string): Item {
  return { id, kind: "prompt", text, time: "2026-12-01T10:00:02Z" };
}

function SentList({ sent, session, shown }: { sent: SentMessages; session: string; shown: Shown }) {
  return useStanding(sent, session, shown).map((m) => <SentView key={m.id} message={m} />);
}

// page draws a session's items, its sent messages and its held strip, and
// gives the calls that show something else and that read the draws since.
async function page(t: TestContext, sent: SentMessages) {
  const container = dom.document.createElement("div");
  const root = createRoot(container as unknown as Element);
  let drawn: string[] = [];
  const show = (shown: Shown, session = "a") =>
    act(async () =>
      root.render(
        <Profiler id="page" onRender={() => drawn.push(container.textContent)}>
          <ol>
            {shown.items.map((i) => (
              <li key={i.id}>[{i.text}]</li>
            ))}
            <SentList sent={sent} session={session} shown={shown} />
          </ol>
          {shown.task?.held !== undefined && <p>strip: {shown.task.held.text}</p>}
        </Profiler>,
      ),
    );
  t.after(() => act(async () => root.unmount()));
  await show(NOTHING);
  drawn = [];
  return { show, draws: () => drawn.splice(0) };
}

async function press(sent: SentMessages, text: string): Promise<number> {
  let id = 0;
  await act(async () => {
    id = sent.press("a", text, PRESSED, undefined);
  });
  return id;
}

test("the item takes the message's place in one draw, before niwa's answer and after it", async (t) => {
  for (const answered of [true, false]) {
    const sent = new SentMessages();
    const { show, draws } = await page(t, sent);
    const id = await press(sent, "fix it");
    assert.deepEqual(draws(), [`${SENDING}fix it`]);
    if (answered) {
      await act(async () => sent.answered("a", id, "taken"));
      assert.deepEqual(draws(), [`${SENT_WAITING}fix it`]);
    }
    await show({ ...NOTHING, items: [item("i1", "fix it")] });
    if (!answered) {
      await act(async () => sent.answered("a", id, "taken"));
    }
    const after = draws();
    assert.ok(after.length > 0);
    assert.deepEqual([...new Set(after)], ["[fix it]"]);
    assert.deepEqual(sent.of("a").messages, []);
  }
});

test("of two messages with the same text, one item takes the place of one", async (t) => {
  const sent = new SentMessages();
  const { show, draws } = await page(t, sent);
  for (let i = 0; i < 2; i++) {
    const id = await press(sent, "go on");
    await act(async () => sent.answered("a", id, "taken"));
  }
  draws();
  await show({ ...NOTHING, items: [item("i1", "go on")] });
  assert.deepEqual([...new Set(draws())], [`[go on]${SENT_WAITING}go on`]);
  await show({ ...NOTHING, items: [item("i1", "go on"), item("i2", "go on")] });
  assert.deepEqual([...new Set(draws())], ["[go on][go on]"]);
});

test("the held strip takes the message's place in one draw", async (t) => {
  const sent = new SentMessages();
  const { show, draws } = await page(t, sent);
  const id = await press(sent, "then deploy");
  await act(async () => sent.answered("a", id, "held"));
  assert.deepEqual(draws(), [`${SENDING}then deploy`, `${SENT_HELD}then deploy`]);
  const held: Held = { id: "m1", state: "waiting", text: "then deploy", declined: [], created: "2026-12-01T10:00:01Z" };
  await show({ ...NOTHING, task: { mark: "working", held } });
  assert.deepEqual([...new Set(draws())], ["strip: then deploy"]);
});

test("another session's view shows none of it, and it stands again on coming back", async (t) => {
  const sent = new SentMessages();
  const { show, draws } = await page(t, sent);
  const id = await press(sent, "for a");
  await show(NOTHING, "b");
  await act(async () => sent.answered("a", id, "taken"));
  draws();
  await show({ ...NOTHING, items: [item("i1", "for a")] }, "b");
  assert.deepEqual([...new Set(draws())], ["[for a]"]);
  await show(NOTHING);
  assert.deepEqual([...new Set(draws())], [`${SENT_WAITING}for a`]);
});
