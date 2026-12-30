// A row of the conversation that opens a tab of the pane: which items a press
// draws again, and what the frame does with the press. The tabs here are made up:
// what each really shows has tests of its own.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act, useCallback, useContext, useRef, useState, type ReactElement } from "react";
import { Conversation } from "../src/Conversation";
import { Frame } from "../src/Frame";
import { Covered } from "../src/covered";
import { OpenPane } from "../src/paneContext";
import { readPane } from "../src/paneShape";
import { countRedraws, REDRAWS_KEY, type Redraws } from "../src/redraws";
import type { Pressed } from "../src/Rows";
import type { Conversation as ConversationDoc, Item } from "../src/types";
import { elements, FakeElement, FakeEvent } from "./dom";
import { byClass, memory, one, Page, same, settle, WS } from "./framepage";

const { createRoot } = await import("react-dom/client");

const burst = (id: string, ...calls: string[]): Item => ({ id, kind: "burst", calls: calls.length, tools: ["Bash"], list: calls.map((c) => ({ id: c, kind: "other", about: `Step ${c}`, state: "done" })) });
const ITEMS: Item[] = [{ id: "p", kind: "prompt", text: "Look into it." }, burst("b1", "c1", "c2"), { id: "m", kind: "message", text: "And then." }, burst("b2", "c3"), { id: "b3", kind: "burst", calls: 2, tools: ["Read"], list: ["c4", "c5"].map((id) => ({ id, kind: "read", about: "Used Read", state: "done", files: [`${id}.go`] })) }];
const DOC = { schema: "bunki.conversation/v1", task: { id: "one", name: "one" }, status: "ok", items: ITEMS } as unknown as ConversationDoc;

async function draw(t: TestContext, view: ReactElement): Promise<Page> {
  const container = document.createElement("div") as unknown as FakeElement;
  (document.body as unknown as FakeElement).appendChild(container);
  const root = createRoot(container as unknown as Element);
  t.after(async () => {
    await act(async () => root.unmount());
    container.remove();
  });
  await act(async () => root.render(view));
  await settle();
  return new Page(container, new Set());
}

// Talk is a conversation whose rows can be opened, for whoever keeps which is.
function Talk({ onPress }: { onPress?: (row: Pressed) => void }) {
  const [open, setOpen] = useState<string>();
  const press = useCallback(
    (row: Pressed) => {
      setOpen(row.ids[0]);
      onPress?.(row);
    },
    [onPress],
  );
  return <Conversation name="one" conversation={DOC} state="shown" open={open} onOpen={press} />;
}

const row = (page: Page, says: string) => byClass(page.root, "call-row").find((e) => e.textContent.includes(says)) as FakeElement;
const marked = (page: Page) => byClass(page.root, "call-row").filter((e) => e.getAttribute("aria-current") === "true").map((e) => e.textContent.trim());

test("a press on a row says which calls it holds, and draws again only the item it opens and the one it closes", async (t) => {
  const counting: { localStorage: Pick<Storage, "getItem">; bunkiRedraws?: () => Redraws } = { localStorage: { getItem: (key) => (key === REDRAWS_KEY ? "1" : null) } };
  countRedraws(counting);
  t.after(() => countRedraws({ localStorage: { getItem: () => null } }));
  const items = () => ({ ...counting.bunkiRedraws?.()["item"] });
  const pressed: Pressed[] = [];
  const onPress = (r: Pressed) => void pressed.push(r);
  const page = await draw(t, <Talk onPress={onPress} />);
  const first = items();
  assert.deepEqual(Object.keys(first).sort(), ["b1", "b2", "b3", "m", "p"]);
  assert.deepEqual(marked(page), []);
  // drawn is which items were drawn since the last look.
  let before = first;
  const drawn = () => {
    const now = items();
    const more = Object.keys(now).filter((id) => now[id] !== before[id]);
    before = now;
    return more.sort();
  };
  await page.click(row(page, "Step c3"));
  assert.deepEqual(drawn(), ["b2"]);
  assert.deepEqual(marked(page), ["Step c3"]);
  await page.click(row(page, "Read 2 files"));
  assert.deepEqual(drawn(), ["b2", "b3"]);
  assert.deepEqual(marked(page), ["Read 2 files"]);
  await page.click(row(page, "Read 2 files"));
  assert.deepEqual(drawn(), [], "a second press on the open row changes nothing");
  assert.deepEqual(pressed, [{ kind: "other", ids: ["c3"] }, { kind: "read", ids: ["c4", "c5"] }, { kind: "read", ids: ["c4", "c5"] }]);
});

test("without onOpen no row of the conversation can be pressed", async (t) => {
  const page = await draw(t, <Conversation name="one" conversation={DOC} state="shown" />);
  assert.equal(byClass(page.root, "call-row").length, 4);
  assert.deepEqual(byClass(page.root, "call-row").filter((e) => e.localName === "button"), []);
});

// Opens is a button of the conversation that shows the second tab.
function Opens() {
  const openPane = useContext(OpenPane);
  const covered = useContext(Covered);
  return (
    <button type="button" className="opens" onClick={(e) => openPane("second", e.currentTarget)}>
      {covered ? "covered" : "in view"}
    </button>
  );
}

function Framed({ storage }: { storage?: ReturnType<typeof memory> }) {
  const main = useRef<HTMLElement | null>(null);
  return (
    <Frame
      root={WS}
      storage={useState(() => storage ?? memory())[0]}
      top={null}
      band={() => null}
      place="one"
      items={[]}
      list={() => <div className="task-list" />}
      main={main}
      pane={{ session: "one", tabs: [{ name: "first", label: "First", draw: () => <p>The first.</p> }, { name: "second", label: "Second", draw: () => <p>The second.</p> }] }}
    >
      <Opens />
    </Frame>
  );
}

function windowOf(t: TestContext, width: number): void {
  Reflect.set(window, "innerWidth", width);
  t.after(() => void Reflect.deleteProperty(window, "innerWidth"));
}

const pane = (page: Page) => byClass(page.root, "pane")[0];

test("the conversation opens the pane on the tab it names, also when the pane was folded away", async (t) => {
  windowOf(t, 1600);
  const page = await draw(t, <Framed />);
  assert.ok(pane(page)?.textContent.includes("The first."));
  await page.click(one(page.root, "opens"));
  assert.ok(pane(page)?.textContent.includes("The second."));
  await page.click(one(page.root, "pane-button"));
  assert.ok(pane(page) === undefined);
  await page.click(one(page.root, "opens"));
  assert.ok(pane(page)?.hasClass("beside"));
  assert.ok(pane(page)?.textContent.includes("The second."));
  const first = byClass(page.root, "pane-tab").find((e) => e.textContent === "First") as FakeElement;
  await page.click(first);
  assert.ok(pane(page)?.textContent.includes("The first."), "the person's own pick counts after it");
  await page.click(one(page.root, "opens"));
  assert.ok(pane(page)?.textContent.includes("The second."), "the next press counts after the person's pick");
});

test("one press opens the folded pane and picks its tab, and both are remembered", async (t) => {
  windowOf(t, 1600);
  const storage = memory();
  const page = await draw(t, <Framed storage={storage} />);
  await page.click(one(page.root, "pane-button"));
  assert.equal(readPane(storage, WS).paneOpen, false);
  await page.click(one(page.root, "opens"));
  assert.ok(pane(page)?.textContent.includes("The second."));
  const { paneOpen, paneTab } = readPane(storage, WS);
  assert.deepEqual([paneOpen, paneTab], [true, "second"]);
});

test("where there's no room the pane covers the conversation, which knows it, and the focus comes back to what was pressed", async (t) => {
  windowOf(t, 900);
  const page = await draw(t, <Framed />);
  assert.ok(pane(page) === undefined);
  const opens = one(page.root, "opens");
  assert.equal(opens.textContent, "in view");
  opens.focus();
  await page.click(opens);
  assert.ok(pane(page)?.hasClass("over"));
  assert.ok(pane(page)?.textContent.includes("The second."));
  assert.equal(opens.textContent, "covered");
  const tab = elements(page.root).find((e) => e.hasClass("pane-tab")) as FakeElement;
  tab.focus();
  await page.send(tab, new FakeEvent("keydown", { key: "Escape" }));
  assert.ok(pane(page) === undefined);
  same(page.focused, opens, "the focus isn't back where it came from");
  assert.equal(opens.textContent, "in view");
});

test("Escape gives the focus back to what was pressed, from the title bar's button and from further on", async (t) => {
  windowOf(t, 480);
  const page = await draw(t, <Framed />);
  const opens = one(page.root, "opens");
  const button = one(page.root, "pane-button");
  for (const at of [button, page.fold]) {
    opens.focus();
    await page.click(opens);
    assert.ok(pane(page)?.hasClass("over"));
    same(page.focused, button, "the focus is in the conversation under the pane");
    at.focus();
    await page.send(at, new FakeEvent("keydown", { key: "Escape" }));
    assert.ok(pane(page) === undefined);
    same(page.focused, opens, "the focus isn't back where it came from");
  }
});
