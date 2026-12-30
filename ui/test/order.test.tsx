// The conversation's order: oldest first, then the newest item, what waits on
// the person and the message box, and no choice of another. refresh.test.tsx
// covers the page keeping the reading position.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { Conversation } from "../src/Conversation";
import { inView, shiftOf } from "../src/conversationOrder";
import type { Conversation as ConversationDoc } from "../src/types";

test("the item held in place is the first reaching below the column's upper edge", () => {
  const boxes = [
    { key: "a", top: -250, bottom: -150 },
    { key: "b", top: -150, bottom: -40 },
    { key: "c", top: -40, bottom: 60 },
    { key: "d", top: 60, bottom: 160 },
  ];
  assert.deepEqual(inView(boxes, 0), boxes.slice(2), "the others stand in for it should it go");
  assert.deepEqual(inView(boxes, 60), boxes.slice(3));
  assert.deepEqual(inView([], 0), [], "nothing measured");
  assert.deepEqual(inView(boxes.slice(0, 2), 0), [], "everything above the view");
});

test("the shift is how far the item held moved, or the next one once it's gone, and nothing with none left", () => {
  const noted = [
    { key: "c", top: -40, bottom: 60 },
    { key: "d", top: 60, bottom: 160 },
  ];
  assert.equal(shiftOf(noted, [{ key: "c", top: 60, bottom: 160 }]), 100, "something above it grew by 100");
  assert.equal(shiftOf(noted, noted), 0);
  assert.equal(shiftOf(noted, [{ key: "c", top: -90, bottom: 10 }]), -50, "something above it shrank");
  assert.equal(shiftOf(noted, [{ key: "d", top: 0, bottom: 10 }]), -60, "the item isn't shown any more, the next one is");
  assert.equal(shiftOf(noted, [{ key: "e", top: 0, bottom: 10 }]), 0, "none of them is shown any more");
  assert.equal(shiftOf([], noted), 0);
  assert.equal(shiftOf(noted, [{ key: "c", top: -60, bottom: 40 }], 30), 10, "a scroll of 30 stands; what else moved it doesn't");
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
  tools: 'aria-label="More"',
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

test("a conversation puts the header with its menu at the top, then the oldest item to the latest, the card and the message box", () => {
  const html = render();
  const m = MARKERS;
  assert.ok(ascending(at(html, [m.header, m.tools, m.first, m.closing, m.second, m.none, m.card, m.box])), html);
  assert.ok(html.includes('class="conversation"'), html);
  // Each item carries its id, which its place is kept by.
  for (const id of ["p1", "b1", "c1", "p2", "p2:no-closing"]) {
    assert.ok(html.includes(`data-item="${id}"`), id);
  }
});

test("an empty place for the page's own messages stands after the last item and before the card", () => {
  const html = render();
  const place = '<div class="conversation-own"></div>';
  assert.ok(ascending(at(html, [MARKERS.none, place, MARKERS.card])), html);
});

test("the header has no order control", () => {
  const html = render();
  assert.ok(!html.includes("order-control"), html);
  for (const words of ["Message order", "Oldest first", "Newest first"]) {
    assert.ok(!html.includes(words), words);
  }
});
