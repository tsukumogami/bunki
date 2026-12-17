import { useEffect, useLayoutEffect, useRef, type RefObject } from "react";

// ConversationOrder is how a session's conversation reads: oldest first, with
// the message box and the other controls at the foot, or newest first, with
// them at the top and the latest item under them.
export type ConversationOrder = "oldest" | "newest";

// ConversationOrderStore keeps the person's choice across loads and windows.
export interface ConversationOrderStore {
  get(): ConversationOrder;
  set(order: ConversationOrder): void;
  // subscribe calls fn with the order another window stored, and answers a
  // function that stops it.
  subscribe(fn: (order: ConversationOrder) => void): () => void;
}

export const CONVERSATION_ORDER_KEY = "bunki.conversation.order";

// orderFrom reads a stored value: only the exact value "newest" reads as
// newest first.
export function orderFrom(value: string | null): ConversationOrder {
  return value === "newest" ? "newest" : "oldest";
}

// StorageEvents is the part of a window the store listens on: the storage
// event a window gets when another window of the same origin writes.
type StorageEvents = Pick<Window, "addEventListener" | "removeEventListener">;

// storedConversationOrder keeps the choice in storage, such as localStorage,
// under a key of its own. Every bunki window has the same origin, so they
// share it, and the app keeps it across restarts. Nothing stored, any other
// value and storage that throws all read as oldest first, the order a
// conversation had before the setting. A write that throws is dropped, so the
// choice still holds for this load. With events, a window follows a choice
// another window stores.
export function storedConversationOrder(
  storage: Pick<Storage, "getItem" | "setItem">,
  events?: StorageEvents,
): ConversationOrderStore {
  return {
    get() {
      try {
        return orderFrom(storage.getItem(CONVERSATION_ORDER_KEY));
      } catch {
        return "oldest";
      }
    },
    set(order) {
      try {
        storage.setItem(CONVERSATION_ORDER_KEY, order);
      } catch {
        // The order still changes in this window; the next load reads oldest first.
      }
    },
    subscribe(fn) {
      if (events === undefined) {
        return () => {};
      }
      const onStorage = (event: Event) => {
        const e = event as StorageEvent;
        // A null key is the whole storage cleared.
        if (e.key === CONVERSATION_ORDER_KEY || e.key === null) {
          fn(orderFrom(e.key === null ? null : e.newValue));
        }
      };
      events.addEventListener("storage", onStorage);
      return () => events.removeEventListener("storage", onStorage);
    },
  };
}

// ITEM_ATTRIBUTE names each conversation item's element with its item id
// (data-item in Conversation.tsx), so the anchor can find the same item after
// a redraw.
export const ITEM_ATTRIBUTE = "data-item";

// ItemKey is how the anchor finds an item again after a redraw: its item id
// (data-item) reading newest first, or the item's element itself reading
// oldest first, whose items carry no data-item. React keeps a keyed item's
// element when items are put before it, so the element is the same item.
export type ItemKey = string | Element;

// ItemBox is where one item sits, as offsets from the scroller's top edge.
export interface ItemBox {
  id: ItemKey;
  top: number;
  bottom: number;
}

// Anchor is the item the reader is looking at and where it sat.
export interface Anchor {
  id: ItemKey;
  top: number;
}

// chooseAnchor picks the first item, in the order shown, that reaches below
// the scroller's top edge. At the top of the view there is none, unless
// atTop: reading newest first, the person there reads the newest items and
// should see new ones arrive. atTop is for an Earlier messages load reading
// oldest first, whose older items go above the first item shown.
export function chooseAnchor(scrollTop: number, boxes: readonly ItemBox[], atTop = false): Anchor | null {
  if (scrollTop <= 0 && !atTop) {
    return null;
  }
  const box = boxes.find((b) => b.bottom > 0);
  return box === undefined ? null : { id: box.id, top: box.top };
}

// anchorShift is how far to scroll so the anchor sits where it sat: the
// distance it moved, or 0 when it's no longer shown.
export function anchorShift(anchor: Anchor | null, boxes: readonly ItemBox[]): number {
  if (anchor === null) {
    return 0;
  }
  const box = boxes.find((b) => b.id === anchor.id);
  return box === undefined ? 0 : box.top - anchor.top;
}

// inItems says the element is one of the conversation's items: a child of its
// list, the ol with the class items (Conversation.tsx).
function inItems(el: Element): boolean {
  const list = el.parentNode as Element | null;
  return list !== null && typeof list.className === "string" && list.className.split(/\s+/).includes("items");
}

// itemBoxes measures every item under the scroller: each item named with
// data-item, or with byElement each item of the conversation's list, keyed by
// its element. An element that can't be measured, as under a DOM that lays
// nothing out, gives no boxes, and with none nothing moves.
export function itemBoxes(scroller: Element, byElement = false): ItemBox[] {
  if (typeof scroller.getBoundingClientRect !== "function") {
    return [];
  }
  const edge = scroller.getBoundingClientRect().top;
  const boxes: ItemBox[] = [];
  for (const el of Array.from(scroller.querySelectorAll("li"))) {
    const id = !byElement ? el.getAttribute(ITEM_ATTRIBUTE) : inItems(el) ? el : null;
    if (id === null || typeof el.getBoundingClientRect !== "function") {
      continue;
    }
    const r = el.getBoundingClientRect();
    boxes.push({ id, top: r.top - edge, bottom: r.bottom - edge });
  }
  return boxes;
}

// useScrollAnchor keeps the reading position put while the person reads
// older items of a newest-first conversation: whatever arrives or grows above
// them (new items, a card, the message box's notice) moves the scroller by
// the same distance. It notes the anchor after every commit and on every
// scroll, and after the next commit scrolls by how far the anchor moved. At
// the top it notes none, so new items show under the controls. Off, it does
// nothing.
//
// The page keeps the position itself rather than leaving it to the browser's
// own scroll anchoring (switched off with overflow-anchor: none on the
// conversation), so the rule is written here and the page tests hold it: the
// browser picks its anchor by layout rules the tests can't run without a
// layout engine, and would move the view a second time after this does.
//
// A change no commit makes, such as the window resized, is taken as it is:
// the anchor is noted again then too, so the next refresh doesn't move the
// view back to where it was before.
//
// Reading oldest first, on is off and holding says an Earlier messages load
// is running. Its older items go above the items shown, where the person
// stands, often at the very top since the control is there. While it runs,
// and on the commit that ends it, the first item reaching below the
// scroller's top stays where it was, at the top too; the item is found by its
// element, as oldest-first items carry no data-item. Nothing else moves the
// view oldest first: items a poll appends go below the anchor.
export function useScrollAnchor(
  scroller: RefObject<HTMLElement | null> | undefined,
  on: boolean,
  holding = false,
): void {
  const anchor = useRef<Anchor | null>(null);
  // notedAt is the scroller's offset when the anchor was noted.
  const notedAt = useRef(0);
  // held says the anchor was noted for an oldest-first hold, so the next
  // commit, which may end the hold, keeps that anchor put.
  const held = useRef(false);
  // hold is the hold as of this render, for note, which a scroll event can
  // call between commits.
  const hold = useRef(holding);
  hold.current = holding;
  const note = () => {
    const el = scroller?.current ?? null;
    held.current = !on && hold.current;
    anchor.current =
      (on || held.current) && el !== null ? chooseAnchor(el.scrollTop, itemBoxes(el, held.current), held.current) : null;
    notedAt.current = el?.scrollTop ?? 0;
  };
  // Runs after every commit: no dependency list. An anchor noted at another
  // offset than the scroller's now was moved by something else before its
  // scroll event came, such as the page starting a view from the top: that
  // move stands, and the anchor is noted again.
  useLayoutEffect(() => {
    const el = scroller?.current ?? null;
    if ((on || held.current) && el !== null && el.scrollTop === notedAt.current) {
      const shift = anchorShift(anchor.current, itemBoxes(el, held.current));
      if (shift !== 0) {
        el.scrollTop += shift;
      }
    }
    note();
  });
  const listening = on || holding;
  useEffect(() => {
    const el = scroller?.current ?? null;
    if (!listening || el === null) {
      return;
    }
    const view = el.ownerDocument.defaultView;
    el.addEventListener("scroll", note);
    view?.addEventListener("resize", note);
    return () => {
      el.removeEventListener("scroll", note);
      view?.removeEventListener("resize", note);
    };
    // note reads only refs and on, which this effect depends on.
  }, [scroller, on, listening]);
}
