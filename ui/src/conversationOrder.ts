import { useCallback, useEffect, useLayoutEffect, useRef, type RefObject } from "react";

// A conversation reads newest first: the message box and the other controls
// at the top, the latest item under them, and Earlier messages under the
// items at their old end. This file keeps the reading position as things
// arrive above the item the person reads.

// ITEM_ATTRIBUTE names each conversation item's element with its item id
// (data-item in Conversation.tsx), so the anchor can find the same item after
// a redraw.
export const ITEM_ATTRIBUTE = "data-item";

// ItemBox is where one item sits, as offsets from the scroller's top edge.
export interface ItemBox {
  id: string;
  top: number;
  bottom: number;
}

// Anchor is the item the reader is looking at and where it sat.
export interface Anchor {
  id: string;
  top: number;
}

// chooseAnchor picks the first item, in the order shown, that reaches below
// the scroller's top edge. At the top of the view there is none: the person
// there reads the newest items and should see new ones arrive.
export function chooseAnchor(scrollTop: number, boxes: readonly ItemBox[]): Anchor | null {
  if (scrollTop <= 0) {
    return null;
  }
  const box = boxes.find((b) => b.bottom > 0);
  return box === undefined ? null : { id: box.id, top: box.top };
}

// anchorShift is how far to scroll so the anchor sits where it sat: the
// distance it moved, or 0 when it's no longer shown. scrolled is how far
// the scroller itself moved since the anchor was noted, by a scroll whose
// event hasn't come yet: that move stands, so the anchor is expected that
// much higher, and only what the commit moved it by is undone.
export function anchorShift(anchor: Anchor | null, boxes: readonly ItemBox[], scrolled = 0): number {
  if (anchor === null) {
    return 0;
  }
  const box = boxes.find((b) => b.id === anchor.id);
  return box === undefined ? 0 : box.top - (anchor.top - scrolled);
}

// itemBoxes measures every item under the scroller named with data-item. An
// element that can't be measured, as under a DOM that lays nothing out, gives
// no boxes, and with none nothing moves.
export function itemBoxes(scroller: Element): ItemBox[] {
  if (typeof scroller.getBoundingClientRect !== "function") {
    return [];
  }
  const edge = scroller.getBoundingClientRect().top;
  const boxes: ItemBox[] = [];
  for (const el of Array.from(scroller.querySelectorAll("li"))) {
    const id = el.getAttribute(ITEM_ATTRIBUTE);
    if (id === null || typeof el.getBoundingClientRect !== "function") {
      continue;
    }
    const r = el.getBoundingClientRect();
    boxes.push({ id, top: r.top - edge, bottom: r.bottom - edge });
  }
  return boxes;
}

// boxTop is where the message box sits, from the scroller's top edge, while
// any of it reaches below that edge; null when it's out of view, isn't there
// or can't be measured.
function boxTop(scroller: Element): number | null {
  if (typeof scroller.getBoundingClientRect !== "function") {
    return null;
  }
  const form = Array.from(scroller.querySelectorAll("form")).find((f) => f.className === "message-box");
  if (form === undefined) {
    return null;
  }
  const edge = scroller.getBoundingClientRect().top;
  const r = form.getBoundingClientRect();
  return r.bottom > edge ? r.top - edge : null;
}

// useScrollAnchor keeps the reading position put while the person reads
// older items: whatever arrives or grows above them (new items, a card, the
// message box's notice) moves the scroller by the same distance. It notes the
// anchor after every commit and on every scroll, and after the next commit
// scrolls by how far the anchor moved. At the top it notes none, so new items
// show under the controls. Earlier messages adds its older items under the
// ones shown, below the anchor, so a load moves nothing.
//
// The page keeps the position itself rather than leaving it to the browser's
// own scroll anchoring (switched off with overflow-anchor: none on the
// conversation), so the rule is written here and the page tests hold it: the
// browser picks its anchor by layout rules the tests can't run without a
// layout engine, and would move the view a second time after this does.
//
// carded says a permission card, a question or a hand-off notice shows. It sits between
// the message box and the items, so as one arrives, changes or leaves only
// one of the two can stay put. That's the message box while it's in view:
// the person may be typing there, or about to press something in it, and a
// box that jumps leaves the card's buttons where it was.
//
// A change no commit makes, such as the window resized, is taken as it is:
// the anchor is noted again then too, so the next refresh doesn't move the
// view back to where it was before. The function it gives notes it again for
// a change the page makes outside a commit (cardPlace.tsx).
export function useScrollAnchor(scroller: RefObject<HTMLElement | null> | undefined, carded = false): () => void {
  const anchor = useRef<Anchor | null>(null);
  const box = useRef<number | null>(null);
  const wasCarded = useRef(carded);
  // notedAt is the scroller's offset when the anchor was noted.
  const notedAt = useRef(0);
  const note = useCallback(() => {
    const el = scroller?.current ?? null;
    anchor.current = el !== null ? chooseAnchor(el.scrollTop, itemBoxes(el)) : null;
    box.current = el !== null ? boxTop(el) : null;
    notedAt.current = el?.scrollTop ?? 0;
  }, [scroller]);
  // Runs after every commit: no dependency list. A scroller moved since the
  // anchor was noted, before that scroll's event came (a scrollIntoView, or
  // the page starting a view from the top), keeps that move: the anchor is
  // corrected only by what the commit moved it on top of the scroll, and
  // not at all once the scroller is at the top, where no anchor is kept.
  useLayoutEffect(() => {
    const el = scroller?.current ?? null;
    if (el !== null && el.scrollTop > 0) {
      const scrolled = el.scrollTop - notedAt.current;
      const now = (carded || wasCarded.current) && box.current !== null ? boxTop(el) : null;
      const shift = now !== null && box.current !== null ? now - (box.current - scrolled) : anchorShift(anchor.current, itemBoxes(el), scrolled);
      if (shift !== 0) {
        el.scrollTop += shift;
      }
    }
    wasCarded.current = carded;
    note();
  });
  useEffect(() => {
    const el = scroller?.current ?? null;
    if (el === null) {
      return;
    }
    const view = el.ownerDocument.defaultView;
    el.addEventListener("scroll", note);
    view?.addEventListener("resize", note);
    return () => {
      el.removeEventListener("scroll", note);
      view?.removeEventListener("resize", note);
    };
  }, [scroller, note]);
  return note;
}
