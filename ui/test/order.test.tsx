// The conversation's order: oldest first, as a conversation always read, or
// newest first, with the message box and the other controls at the top and
// the latest item under them. The choice is kept under its own key in the
// storage every window shares; refresh.test.tsx covers the page following it
// and keeping the reading position.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { Conversation, ORDER_LABELS } from "../src/Conversation";
import {
  anchorShift,
  chooseAnchor,
  CONVERSATION_ORDER_KEY,
  storedConversationOrder,
  type ConversationOrder,
} from "../src/conversationOrder";
import type { Conversation as ConversationDoc } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

// MapStorage is storage as localStorage keeps it; broken makes every call
// throw, as a browser that refuses storage does.
class MapStorage {
  values = new Map<string, string>();
  broken = false;
  getItem(key: string): string | null {
    if (this.broken) {
      throw new Error("storage refused");
    }
    return this.values.get(key) ?? null;
  }
  setItem(key: string, value: string): void {
    if (this.broken) {
      throw new Error("storage refused");
    }
    this.values.set(key, value);
  }
}

// Events stands in for a window's storage events.
class Events {
  listeners = new Set<(event: Event) => void>();
  addEventListener(type: string, fn: (event: Event) => void): void {
    assert.equal(type, "storage");
    this.listeners.add(fn);
  }
  removeEventListener(type: string, fn: (event: Event) => void): void {
    assert.equal(type, "storage");
    this.listeners.delete(fn);
  }
  // stored is another window writing key.
  stored(key: string | null, newValue: string | null): void {
    for (const fn of this.listeners) {
      fn({ type: "storage", key, newValue } as unknown as Event);
    }
  }
}

test("only a stored newest reads as newest first; nothing, anything else or refused storage reads oldest first", () => {
  const storage = new MapStorage();
  const store = storedConversationOrder(storage);
  assert.equal(store.get(), "oldest", "nothing stored");
  for (const value of ["Newest", "newest ", "oldest", "true", ""]) {
    storage.values.set(CONVERSATION_ORDER_KEY, value);
    assert.equal(store.get(), "oldest", JSON.stringify(value));
  }
  storage.values.set(CONVERSATION_ORDER_KEY, "newest");
  assert.equal(store.get(), "newest");
  storage.broken = true;
  assert.equal(store.get(), "oldest", "storage that throws");
});

test("the choice is stored under its own key, and a write storage refuses is dropped", () => {
  const storage = new MapStorage();
  const store = storedConversationOrder(storage);
  store.set("newest");
  assert.deepEqual([...storage.values], [[CONVERSATION_ORDER_KEY, "newest"]]);
  store.set("oldest");
  assert.deepEqual([...storage.values], [[CONVERSATION_ORDER_KEY, "oldest"]]);
  storage.broken = true;
  assert.doesNotThrow(() => store.set("newest"));
});

test("a window follows the order another window stores, and stops when it unsubscribes", () => {
  const events = new Events();
  const store = storedConversationOrder(new MapStorage(), events);
  const seen: ConversationOrder[] = [];
  const stop = store.subscribe((order) => seen.push(order));
  events.stored(CONVERSATION_ORDER_KEY, "newest");
  events.stored("bunki.rail.view", "flat");
  events.stored(CONVERSATION_ORDER_KEY, "something else");
  events.stored(CONVERSATION_ORDER_KEY, "newest");
  // Storage cleared everywhere: the key is null.
  events.stored(null, null);
  assert.deepEqual(seen, ["newest", "oldest", "newest", "oldest"]);
  stop();
  assert.equal(events.listeners.size, 0);
  events.stored(CONVERSATION_ORDER_KEY, "newest");
  assert.equal(seen.length, 4);

  // Without a window to listen on there's nothing to follow.
  const alone = storedConversationOrder(new MapStorage());
  assert.doesNotThrow(() => alone.subscribe(() => assert.fail("no events"))());
});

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

test("an Earlier messages load oldest first takes an anchor at the top of the view too", () => {
  const boxes = [
    { id: "a", top: 200, bottom: 300 },
    { id: "b", top: 300, bottom: 400 },
  ];
  assert.deepEqual(chooseAnchor(0, boxes, true), { id: "a", top: 200 });
  assert.deepEqual(chooseAnchor(150, [{ id: "a", top: 50, bottom: 150 }], true), { id: "a", top: 50 });
  assert.equal(chooseAnchor(0, [], true), null, "nothing measured");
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
  header: "<header>",
  box: "the message box",
  card: "the permission card",
  tools: "tools-control",
  first: "First prompt.",
  closing: "First closing.",
  second: "Second prompt.",
  none: "No closing message yet.",
};

function render(order?: ConversationOrder): string {
  return renderToStaticMarkup(
    <Conversation
      name="s"
      conversation={doc}
      state="shown"
      card={<p>the permission card</p>}
      footer={<p>the message box</p>}
      toolsAtOpen
      onOrder={() => {}}
      {...(order === undefined ? {} : { order })}
    />,
  );
}

test("oldest first reads as it always did: the items oldest first, then the card, then the message box", () => {
  for (const html of [render(), render("oldest")]) {
    const m = MARKERS;
    assert.ok(ascending(at(html, [m.header, m.tools, m.first, m.closing, m.second, m.none, m.card, m.box])), html);
    assert.ok(!html.includes("data-item"), "oldest first adds nothing to the items");
    assert.ok(!html.includes("newest-first"), html);
  }
});

test("newest first puts the message box, the card and the tool-call control at the top, then the latest item and older ones", () => {
  const html = render("newest");
  const m = MARKERS;
  assert.ok(ascending(at(html, [m.header, m.box, m.card, m.tools, m.none, m.second, m.closing, m.first])), html);
  assert.ok(html.includes('class="conversation newest-first"'), html);
  // Each item carries its id, which the scroll anchor finds it by.
  for (const id of ["p1", "b1", "c1", "p2", "p2:no-closing"]) {
    assert.ok(html.includes(`data-item="${id}"`), id);
  }
});

test("the header's control says which order is chosen and asks for the other", async () => {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  const asked: ConversationOrder[] = [];
  const draw = async (order: ConversationOrder) => {
    await act(async () => {
      root.render(<Conversation name="s" conversation={doc} state="shown" order={order} onOrder={(o) => asked.push(o)} />);
    });
  };
  const part = (label: string) => {
    const found = elements(container).filter((e) => e.localName === "button" && e.textContent === label);
    assert.equal(found.length, 1, label);
    return found[0] as FakeElement;
  };
  try {
    await draw("oldest");
    const group = elements(container).filter((e) => e.hasClass("order-control"));
    assert.equal(group.length, 1);
    assert.equal(group[0]?.getAttribute("role"), "group");
    assert.equal(group[0]?.getAttribute("aria-label"), "Message order");
    assert.equal(part(ORDER_LABELS.oldest).getAttribute("aria-pressed"), "true");
    assert.equal(part(ORDER_LABELS.newest).getAttribute("aria-pressed"), "false");
    await act(async () => {
      part(ORDER_LABELS.newest).dispatchEvent(new FakeEvent("click"));
    });
    assert.deepEqual(asked, ["newest"]);

    await draw("newest");
    assert.equal(part(ORDER_LABELS.newest).getAttribute("aria-pressed"), "true");
    assert.equal(part(ORDER_LABELS.oldest).getAttribute("aria-pressed"), "false");
    await act(async () => {
      part(ORDER_LABELS.oldest).dispatchEvent(new FakeEvent("click"));
    });
    assert.deepEqual(asked, ["newest", "oldest"]);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
});

test("without a way to change the order the header has no control", () => {
  const html = renderToStaticMarkup(<Conversation name="s" conversation={doc} state="shown" />);
  assert.ok(!html.includes("order-control"), html);
});
