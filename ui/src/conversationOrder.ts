import { useEffect, useLayoutEffect, useRef, type RefObject } from "react";

// A conversation reads newest first: the card, the message box and the other
// controls at the top, the latest item under them, and Earlier messages under
// the items at their old end. This file keeps the reading position as things
// arrive above the item the person reads, and the message box in its place
// as cards come and go above it.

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

// MESSAGE_FIELD is the id of the message box's text field.
export const MESSAGE_FIELD = "message-text";

// messageField is the message box's text field under scroller, or null.
function messageField(scroller: Element): HTMLTextAreaElement | null {
  return Array.from(scroller.querySelectorAll("textarea")).find((el) => el.getAttribute("id") === MESSAGE_FIELD) ?? null;
}

// formOf is the message box itself, the form its field sits in.
function formOf(field: HTMLTextAreaElement): HTMLElement | null {
  return field.parentNode as HTMLElement | null;
}

// hovered says the pointer is on el.
function hovered(el: Element | null): boolean {
  return el?.matches?.(":hover") === true;
}

// sendButton is the message box's Send, or null while it can't send.
function sendButton(field: HTMLTextAreaElement): Element | null {
  return Array.from(formOf(field)?.querySelectorAll('button[type="submit"]') ?? [])[0] ?? null;
}

// inUse says the person is at the message box: the focus or the pointer is on
// it, or it holds text. The pointer counts because a click on its way to the
// box would otherwise land on the card, on Allow once at worst.
function inUse(field: HTMLTextAreaElement): boolean {
  const form = formOf(field);
  return field.value !== "" || form?.contains(field.ownerDocument.activeElement) === true || hovered(form);
}

// focusedCard is the card that has the focus, a section of its own inside
// the conversation's, or null.
function focusedCard(scroller: Element): Element | null {
  const active = scroller.ownerDocument.activeElement;
  return Array.from(scroller.querySelectorAll("section")).find((el) => (el.parentNode as Element | null)?.localName === "section" && el.contains(active)) ?? null;
}

// Held is where the message box sat, from the scroller's top edge, noted
// while it was in sight, where its Send sat, and the card the person was in
// then.
interface Held {
  field: HTMLTextAreaElement;
  top: number;
  send: { el: Element; top: number } | null;
  card: { el: Element; height: number } | null;
}

function noteBox(scroller: HTMLElement): Held | null {
  const field = messageField(scroller);
  if (field === null || typeof field.getBoundingClientRect !== "function") {
    return null;
  }
  const edge = scroller.getBoundingClientRect().top;
  const box = field.getBoundingClientRect();
  // In sight by any part of the box, its Send included.
  const end = formOf(field)?.getBoundingClientRect().bottom ?? box.bottom;
  if (end <= edge || box.top - edge >= scroller.clientHeight) {
    return null;
  }
  const card = focusedCard(scroller);
  const send = sendButton(field);
  return { field, top: box.top - edge, send: send === null ? null : { el: send, top: send.getBoundingClientRect().top - edge }, card: card === null ? null : { el: card, height: heightOf(card) } };
}

function heightOf(el: Element): number {
  const r = el.getBoundingClientRect();
  return r.bottom - r.top;
}

// Room is the empty space kept so the message box can stay where scrolling
// alone can't hold it: above it when a card goes and there's nothing left to
// scroll back, and under the conversation when one comes and there's too
// little to scroll.
interface Room {
  above: number;
  below: number;
}

// giveRoom is the one place the room is set: padding on the message box's own
// form and on the conversation around it, which go with the conversation.
function giveRoom(field: HTMLTextAreaElement, room: Room): void {
  const form = formOf(field);
  const conversation = form?.parentNode as HTMLElement | null | undefined;
  if (form && conversation) {
    form.style.paddingTop = room.above === 0 ? "" : `${room.above}px`;
    conversation.style.paddingBottom = room.below === 0 ? "" : `${room.below}px`;
  }
}

// holdBox puts the message box back where it sat, scrolled being how far the
// scroller moved by itself since. A card that grew while the person was in
// it, as Show all makes one, moves the box down by that much instead, so the
// text they asked for stays in sight. With the pointer on Send, Send is what's
// put back: the send choices above it come, go and wrap with the session's
// mark, and one of them turns the question down.
function holdBox(scroller: HTMLElement, held: Held, scrolled: number): void {
  const { field, send, card } = held;
  const at = send !== null && scroller.contains(send.el) && hovered(send.el) ? send : { el: field, top: held.top };
  const grown = card !== null && scroller.contains(card.el) ? Math.max(0, heightOf(card.el) - card.height) : 0;
  giveRoom(field, { above: 0, below: 0 });
  const place = at.el.getBoundingClientRect().top - scroller.getBoundingClientRect().top + scroller.scrollTop;
  const wanted = place - (at.top - scrolled + grown);
  // A whole view of room makes scrollHeight tell the content's height, which
  // it doesn't for content shorter than the view.
  const view = scroller.clientHeight;
  giveRoom(field, { above: 0, below: view });
  const content = scroller.scrollHeight - view;
  giveRoom(field, { above: Math.max(0, -wanted), below: wanted > 0 ? Math.max(0, wanted + view - content) : 0 });
  scroller.scrollTop = Math.max(0, wanted);
}

// useScrollAnchor keeps the reading position put while the person reads
// older items: whatever arrives or grows above them (new items, a card, the
// message box's notice) moves the scroller by the same distance. It notes the
// anchor after every commit and on every scroll, and after the next commit
// scrolls by how far the anchor moved. At the top it notes none, so new items
// show under the controls. Earlier messages adds its older items under the
// ones shown, below the anchor, so a load moves nothing.
//
// While the message box is in use and in sight, it's what stays put instead,
// at the top too: a card that comes or goes above it would otherwise take it
// from under the person typing, and put an answer where Send was. Where
// scrolling can't do it, room is kept (Room), worked out again after every
// commit and let go once the box is empty and unfocused (at the next commit
// after that, when only the pointer still held it).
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
export function useScrollAnchor(scroller: RefObject<HTMLElement | null> | undefined): void {
  const anchor = useRef<Anchor | null>(null);
  const held = useRef<Held | null>(null);
  // notedAt is the scroller's offset when the anchor was noted.
  const notedAt = useRef(0);
  // pressed says a pointer button is down.
  const pressed = useRef(false);
  const note = () => {
    const el = scroller?.current ?? null;
    anchor.current = el !== null ? chooseAnchor(el.scrollTop, itemBoxes(el)) : null;
    held.current = el !== null ? noteBox(el) : null;
    notedAt.current = el?.scrollTop ?? 0;
  };
  // A scroller moved since the anchor was noted, before that scroll's event
  // came (a scrollIntoView, or the page starting a view from the top), keeps
  // that move: the anchor is corrected only by what the commit moved it on
  // top of the scroll. An item isn't held at all once the scroller is at the
  // top.
  const keep = () => {
    const el = scroller?.current ?? null;
    if (el === null) {
      return;
    }
    const box = held.current;
    // A page that got shorter is scrolled back to its new end by the browser.
    // That isn't the person's scroll, so it doesn't count as one.
    const cut = el.scrollTop < notedAt.current && el.scrollTop >= el.scrollHeight - el.clientHeight - 1;
    const scrolled = cut ? 0 : el.scrollTop - notedAt.current;
    if (box !== null && el.contains(box.field) && (inUse(box.field) || pressed.current)) {
      holdBox(el, box, scrolled);
    } else {
      const field = messageField(el);
      if (field !== null && !pressed.current) {
        giveRoom(field, { above: 0, below: 0 });
      }
      if (el.scrollTop > 0) {
        const shift = anchorShift(anchor.current, itemBoxes(el), scrolled);
        if (shift !== 0) {
          el.scrollTop += shift;
        }
      }
    }
    note();
  };
  // Runs after every commit: no dependency list.
  useLayoutEffect(keep);
  useEffect(() => {
    const el = scroller?.current ?? null;
    if (el === null) {
      return;
    }
    const page = el.ownerDocument;
    const view = page.defaultView;
    // Leaving the box lets its room go, which moves what's around it. A press
    // that takes the focus away has to land first, so that waits for its
    // click; a press with no click leaves it to the next commit.
    const press = () => {
      pressed.current = true;
    };
    const lift = () => {
      pressed.current = false;
    };
    // Focus leaving anything else says nothing about the box: a card's pressed
    // button loses it as the button goes, before the commit that grows the card
    // is over.
    const left = (e: FocusEvent) => {
      const field = messageField(el);
      const form = field === null ? null : formOf(field);
      const within = (at: EventTarget | null) => at != null && form?.contains(at as Node) === true;
      if (!pressed.current && within(e.target) && !within(e.relatedTarget)) {
        keep();
      }
    };
    el.addEventListener("scroll", note);
    el.addEventListener("focusin", note);
    el.addEventListener("focusout", left);
    // The step history opens with no commit; toggle doesn't bubble.
    el.addEventListener("toggle", note, true);
    page.addEventListener("pointerdown", press, true);
    page.addEventListener("pointerup", lift, true);
    page.addEventListener("pointercancel", lift, true);
    page.addEventListener("click", keep);
    view?.addEventListener("resize", note);
    return () => {
      el.removeEventListener("scroll", note);
      el.removeEventListener("focusin", note);
      el.removeEventListener("focusout", left);
      el.removeEventListener("toggle", note, true);
      page.removeEventListener("pointerdown", press, true);
      page.removeEventListener("pointerup", lift, true);
      page.removeEventListener("pointercancel", lift, true);
      page.removeEventListener("click", keep);
      view?.removeEventListener("resize", note);
    };
    // They read only refs and scroller, which this effect depends on.
  }, [scroller]);
}
