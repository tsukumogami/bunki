// What a session ran: in view when its conversation opens, hidden and shown
// again by one item of the header's menu and by Ctrl+O, the same key on Linux and macOS. What waits
// on the person, the permission card, the question or the hand-off notice, and the
// lines a permission request leaves stay in view either way.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act, type ReactElement } from "react";
import { Conversation, isToolsShortcut } from "../src/Conversation";
import { HandOffNotice } from "../src/HandOffNotice";
import { HIDE_TOOLS, SHOW_TOOLS } from "../src/MoreMenu";
import { PermissionCard } from "../src/PermissionCard";
import { QuestionSlot } from "../src/QuestionCard";
import type { Card, Conversation as ConversationDoc, Question } from "../src/types";
import { ran } from "./calls";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { chooseIn, dots } from "./menu";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const doc: ConversationDoc = {
  schema: "bunki.conversation/v1",
  task: { id: "t", name: "s" },
  status: "ok",
  items: [
    { id: "p1", kind: "prompt", text: "Fix the export.", request: true },
    ran("b1", "Read", "Grep"),
    { id: "r1", kind: "permission", tool: "Bash", text: "go test ./...", outcome: "allowed", time: "2026-12-01T10:00:00Z" },
    ran("b2", "Edit"),
    { id: "c1", kind: "closing", text: "The export is fixed." },
  ],
};

const card: Card = { id: "req-1", tool: "Bash", text: "rm -rf build", raised_at: "2026-12-01T10:00:00Z", shortened: false, touches_bunki: false };

const neverFetch = (() => new Promise(() => {})) as unknown as Parameters<typeof PermissionCard>[0]["fetchFn"];

async function mounted(ui: ReactElement, body: (root: FakeElement, redraw: (next: ReactElement) => Promise<void>) => Promise<void>) {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(ui);
  });
  try {
    await body(container, async (next) => {
      await act(async () => {
        root.render(next);
      });
    });
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
}

function byClass(root: FakeElement, name: string): FakeElement[] {
  return elements(root).filter((e) => e.hasClass(name));
}

async function click(el: FakeElement): Promise<void> {
  await act(async () => {
    el.dispatchEvent(new FakeEvent("click"));
  });
}

// offers opens the header's menu, checks that its one item says label, and closes it.
async function offers(root: FakeElement, label: string): Promise<void> {
  const opener = dots(root);
  assert.ok(opener);
  await click(opener);
  const items = elements(root).filter((e) => e.getAttribute("role") === "menuitem");
  assert.deepEqual(items.map((e) => [e.textContent, e.getAttribute("aria-keyshortcuts")]), [[label, "Control+O"]], "one tool-call control");
  await click(opener);
}

// press sends a keydown to the document, as a key pressed anywhere in the
// window reaches it, and answers whether the page took it.
async function press(init: ConstructorParameters<typeof FakeEvent>[1]): Promise<boolean> {
  const event = new FakeEvent("keydown", init);
  await act(async () => {
    dom.document.body.dispatchEvent(event);
  });
  return event.defaultPrevented;
}

const RAN = ["Used Read, Searched in files", "Used Edit"];

const ctrlO = { key: "o", ctrlKey: true };

function bursts(root: FakeElement): string[] {
  return byClass(root, "burst").map((run) =>
    byClass(run, "call-what")
      .map((e) => e.textContent)
      .join(", "),
  );
}

const question: Question = {
  id: "q1",
  raised_at: "2026-12-01T10:00:00Z",
  questions: [{ header: "Branch", text: "Which branch?", multiple: false, options: [] }],
};

for (const [what, cls, waiting] of [
  ["a permission card", "permission-card", <PermissionCard key="c" taskId="t" card={card} fetchFn={neverFetch} onAnswered={() => {}} />],
  ["a hand-off notice", "hand-off", <HandOffNotice key="n" notice={{ kind: "question", attach: "claude attach abc" }} />],
  ["a question", "question-card", <QuestionSlot key="q" question={question} onAnswer={() => new Promise(() => {})} />],
] as const) {
  test(`what a session ran shows at first and Ctrl+O hides and shows it, with ${what} in view throughout`, async () => {
    const view = (id: string) => <Conversation key={id} name="s" mark="waiting" conversation={doc} state="shown" card={waiting} />;
    await mounted(view("a"), async (root, redraw) => {
      const waitShown = () => byClass(root, cls).length === 1;
      assert.deepEqual(bursts(root), RAN, "in view at open");
      assert.ok(waitShown(), `${what} shows beside what the session ran`);
      await offers(root, HIDE_TOOLS);

      assert.equal(await press(ctrlO), true, "the page takes Ctrl+O");
      assert.deepEqual(bursts(root), [], "hidden");
      assert.ok(root.textContent.includes("Fix the export.") && root.textContent.includes("The export is fixed."), "the rest of the conversation shows");
      assert.equal(byClass(root, "permission-line").length, 1, "a permission request's line isn't something it ran");
      assert.ok(waitShown(), `${what} shows with the rows hidden`);
      await offers(root, SHOW_TOOLS);

      // A capital O, from Caps Lock, is the same key.
      await press({ key: "O", ctrlKey: true });
      assert.deepEqual(bursts(root), RAN, "shown again");
      assert.ok(waitShown());
      // In order, oldest first: each run is back where it was.
      const order = elements(root)
        .filter((e) => e.parentNode instanceof FakeElement && e.parentNode.hasClass("items"))
        .map((e) => e.getAttribute("class"));
      assert.deepEqual(order, ["prompt request", "burst", "permission-line", "burst", "closing"]);

      // The control does the same.
      await chooseIn(root, HIDE_TOOLS, click);
      assert.deepEqual(bursts(root), [], "the control hides them");
      await chooseIn(root, SHOW_TOOLS, click);
      assert.deepEqual(bursts(root), RAN, "and shows them");
      await press(ctrlO);

      // Another session's conversation opens with its own in view.
      await redraw(view("b"));
      assert.deepEqual(bursts(root), RAN, "a newly opened conversation shows them");
    });
  });
}

test("only Ctrl+O with no other modifier toggles tool calls, and a key someone else took is left alone", async () => {
  await mounted(<Conversation name="s" conversation={doc} state="shown" />, async (root) => {
    for (const init of [
      { key: "o", metaKey: true },
      { key: "o", ctrlKey: true, metaKey: true },
      { key: "o", ctrlKey: true, shiftKey: true },
      { key: "o", ctrlKey: true, altKey: true },
      { key: "p", ctrlKey: true },
      { key: "o" },
      { key: "o", ctrlKey: true, repeat: true },
    ]) {
      assert.equal(await press(init), false, `${JSON.stringify(init)} isn't taken`);
      assert.deepEqual(bursts(root), RAN, JSON.stringify(init));
    }
    const taken = new FakeEvent("keydown", ctrlO);
    taken.preventDefault();
    await act(async () => {
      dom.document.body.dispatchEvent(taken);
    });
    assert.deepEqual(bursts(root), RAN, "a Ctrl+O already handled is left alone");
  });
  assert.equal(isToolsShortcut({ key: "o", ctrlKey: true, metaKey: false, altKey: false, shiftKey: false }), true);
});

test("a conversation with no tool calls shows no control, and the key is still harmless", async () => {
  const quiet: ConversationDoc = { ...doc, items: doc.items.filter((i) => i.kind !== "burst") };
  await mounted(<Conversation name="s" conversation={quiet} state="shown" />, async (root) => {
    assert.ok(dots(root) === undefined, "nor the dots, with nothing else to offer");
    await press(ctrlO);
    assert.equal(byClass(root, "items").length, 1);
    assert.equal(bursts(root).length, 0);
  });
});
