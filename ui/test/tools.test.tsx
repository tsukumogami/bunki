// A conversation's tool calls: hidden when a session's conversation opens,
// shown and hidden again by one control and by Ctrl+O, the same key on Linux
// and macOS. What waits on the person, the permission card or the hand-off
// notice, and the lines a permission request leaves stay in view either way.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act, type ReactElement } from "react";
import { Conversation, isToolsShortcut, TOOLS_SHORTCUT, toolsLabel } from "../src/Conversation";
import { HandOffNotice } from "../src/HandOffNotice";
import { PermissionCard } from "../src/PermissionCard";
import type { Card, Conversation as ConversationDoc } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";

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
    { id: "b1", kind: "burst", calls: 2, tools: ["Read", "Grep"] },
    { id: "r1", kind: "permission", tool: "Bash", text: "go test ./...", outcome: "allowed", time: "2026-12-01T10:00:00Z" },
    { id: "b2", kind: "burst", calls: 1, tools: ["Edit"] },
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

function control(root: FakeElement): FakeElement {
  const found = byClass(root, "tools-control").flatMap((p) => elements(p).filter((e) => e.localName === "button"));
  assert.equal(found.length, 1, "one tool-call control");
  return found[0] as FakeElement;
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

const ctrlO = { key: "o", ctrlKey: true };

function bursts(root: FakeElement): string[] {
  return byClass(root, "burst").map((e) => e.textContent);
}

for (const [what, waiting] of [
  ["a permission card", <PermissionCard key="c" taskId="t" card={card} fetchFn={neverFetch} onAnswered={() => {}} />],
  ["a hand-off notice", <HandOffNotice key="n" notice={{ kind: "question", attach: "claude attach abc" }} />],
] as const) {
  test(`tool calls open hidden and Ctrl+O shows and hides them, with ${what} in view throughout`, async () => {
    const view = (id: string) => <Conversation key={id} name="s" mark="waiting" conversation={doc} state="shown" card={waiting} />;
    await mounted(view("a"), async (root, redraw) => {
      const waitShown = () => byClass(root, what === "a permission card" ? "permission-card" : "hand-off").length === 1;
      assert.deepEqual(bursts(root), [], "no tool call at open");
      assert.ok(root.textContent.includes("Fix the export.") && root.textContent.includes("The export is fixed."), "the rest of the conversation shows");
      assert.equal(byClass(root, "permission-line").length, 1, "a permission request's line isn't a tool call");
      assert.ok(waitShown(), `${what} shows with tool calls hidden`);
      assert.equal(control(root).textContent, toolsLabel(false));
      assert.equal(control(root).getAttribute("aria-pressed"), "false");
      assert.equal(control(root).getAttribute("aria-keyshortcuts"), "Control+O");

      assert.equal(await press(ctrlO), true, "the page takes Ctrl+O");
      assert.deepEqual(bursts(root), ["1 tool call: Edit", "2 tool calls: Read, Grep"]);
      assert.equal(control(root).textContent, toolsLabel(true));
      assert.equal(control(root).getAttribute("aria-pressed"), "true");
      assert.ok(waitShown(), `${what} shows with tool calls shown`);
      // In order, newest first: each tool call is back where it was.
      const order = elements(root)
        .filter((e) => e.parentNode instanceof FakeElement && e.parentNode.hasClass("items"))
        .map((e) => e.getAttribute("class"));
      assert.deepEqual(order, ["closing", "burst", "permission-line", "burst", "prompt request"]);

      // A capital O, from Caps Lock, is the same key.
      await press({ key: "O", ctrlKey: true });
      assert.deepEqual(bursts(root), [], "hidden again");
      assert.ok(waitShown());

      // The control does the same.
      await act(async () => {
        control(root).dispatchEvent(new FakeEvent("click"));
      });
      assert.equal(bursts(root).length, 2, "the control shows them");

      // Another session's conversation opens with its tool calls hidden.
      await redraw(view("b"));
      assert.deepEqual(bursts(root), [], "a newly opened conversation hides them");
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
      assert.deepEqual(bursts(root), [], JSON.stringify(init));
    }
    const taken = new FakeEvent("keydown", ctrlO);
    taken.preventDefault();
    await act(async () => {
      dom.document.body.dispatchEvent(taken);
    });
    assert.deepEqual(bursts(root), [], "a Ctrl+O already handled is left alone");
  });
  assert.equal(TOOLS_SHORTCUT, "Ctrl+O");
  assert.equal(isToolsShortcut({ key: "o", ctrlKey: true, metaKey: false, altKey: false, shiftKey: false }), true);
});

test("a conversation with no tool calls shows no control, and the key is still harmless", async () => {
  const quiet: ConversationDoc = { ...doc, items: doc.items.filter((i) => i.kind !== "burst") };
  await mounted(<Conversation name="s" conversation={quiet} state="shown" />, async (root) => {
    assert.equal(byClass(root, "tools-control").length, 0);
    await press(ctrlO);
    assert.equal(byClass(root, "items").length, 1);
    assert.equal(bursts(root).length, 0);
  });
});
