// The conversation's order: newest first, with the card, the message box and
// the other controls at the top and the latest item under them, and no choice of
// another. refresh.test.tsx covers the page keeping the reading position.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { Conversation } from "../src/Conversation";
import { anchorShift, chooseAnchor } from "../src/conversationOrder";
import type { Conversation as ConversationDoc } from "../src/types";

test("the anchor is the first item reaching below the top, and none at the top of the view", () => {
  const boxes = [
    { id: "a", top: -250, bottom: -150 },
    { id: "b", top: -150, bottom: -40 },
    { id: "c", top: -40, bottom: 60 },
    { id: "d", top: 60, bottom: 160 },
  ];
  assert.equal(chooseAnchor(0, boxes), null, "at the top the person sees new items arrive");
  assert.deepEqual(chooseAnchor(240, boxes), { id: "c", top: -40 });
  assert.equal(chooseAnchor(240, []), null, "nothing measured");
  assert.equal(chooseAnchor(240, boxes.slice(0, 2)), null, "everything above the view");
});

test("the shift is how far the anchor moved, and nothing once it's gone", () => {
  const anchor = { id: "c", top: -40 };
  assert.equal(anchorShift(anchor, [{ id: "c", top: 60, bottom: 160 }]), 100, "something above it grew by 100");
  assert.equal(anchorShift(anchor, [{ id: "c", top: -40, bottom: 60 }]), 0);
  assert.equal(anchorShift(anchor, [{ id: "c", top: -90, bottom: 10 }]), -50, "something above it shrank");
  assert.equal(anchorShift(anchor, [{ id: "d", top: 0, bottom: 10 }]), 0, "the anchor isn't shown any more");
  assert.equal(anchorShift(null, [{ id: "c", top: 60, bottom: 160 }]), 0);
});

const doc: ConversationDoc = {
  schema: "bunki.conversation/v1",
  task: { id: "t", name: "s" },
  status: "ok",
  items: [
    { id: "p1", kind: "prompt", text: "First prompt.", request: true },
    { id: "b1", kind: "burst", calls: 2, tools: ["Read"] },
    { id: "c1", kind: "closing", text: "First closing." },
    { id: "p2", kind: "prompt", text: "Second prompt." },
    { id: "p2:no-closing", kind: "no_closing" },
  ],
};

// at is where each marker first shows in html; every one must show.
function at(html: string, markers: string[]): number[] {
  return markers.map((m) => {
    const i = html.indexOf(m);
    assert.ok(i >= 0, `${m} shows: ${html}`);
    return i;
  });
}

function ascending(positions: number[]): boolean {
  return positions.every((p, i) => i === 0 || (positions[i - 1] as number) < p);
}

const MARKERS = {
  header: "<header",
  box: "the message box",
  card: "the permission card",
  tools: "tools-control",
  first: "First prompt.",
  closing: "First closing.",
  second: "Second prompt.",
  none: "No closing message yet.",
};

function render(): string {
  return renderToStaticMarkup(
    <Conversation
      name="s"
      conversation={doc}
      state="shown"
      card={<p>the permission card</p>}
      footer={<p>the message box</p>}
      toolsAtOpen
    />,
  );
}

test("a conversation puts the card, the message box and the tool-call control at the top, then the latest item and older ones", () => {
  const html = render();
  const m = MARKERS;
  assert.ok(ascending(at(html, [m.header, m.card, m.box, m.tools, m.none, m.second, m.closing, m.first])), html);
  assert.ok(html.includes('class="conversation"'), html);
  // Each item carries its id, which the scroll anchor finds it by.
  for (const id of ["p1", "b1", "c1", "p2", "p2:no-closing"]) {
    assert.ok(html.includes(`data-item="${id}"`), id);
  }
});

test("the header has no order control", () => {
  const html = render();
  assert.ok(!html.includes("order-control"), html);
  for (const words of ["Message order", "Oldest first", "Newest first"]) {
    assert.ok(!html.includes(words), words);
  }
});
