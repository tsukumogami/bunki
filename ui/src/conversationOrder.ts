import { createContext, useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type RefObject } from "react";
import { checkCards, type CardView } from "./cardPlace";
import { NOT_OPEN } from "./QuestionCard";

// A conversation reads as a chat does: the oldest item first, the newest at
// the end of a column that scrolls, then what waits on the person, and the
// message box under the column. This file decides what the column shows as
// things arrive, go or change size.

// ITEM_ATTRIBUTE names each conversation item's element with its item id
// (data-item in Conversation.tsx), so the same item is found after a redraw.
export const ITEM_ATTRIBUTE = "data-item";

// Box is where an item or a card sits on the screen. key
// is an item's id, or a card's element: another request is another card.
export interface Box {
  key: string | Element;
  top: number;
  bottom: number;
}

// inView is every box from the first that reaches below edge, the column's
// upper one, in the order shown. The first is what the person reads; the
// others stand in for it should it go.
export function inView(boxes: readonly Box[], edge: number): Box[] {
  const first = boxes.findIndex((b) => b.bottom > edge);
  return first < 0 ? [] : boxes.slice(first);
}

// shiftOf is how far to scroll so the first of the noted boxes that's still
// shown sits where it sat, or 0 when none is. scrolled is how far the column
// itself moved since they were noted, by a scroll whose event hasn't come yet:
// that move stands, and only what else moved the box is undone.
export function shiftOf(noted: readonly Box[], boxes: readonly Box[], scrolled = 0): number {
  for (const was of noted) {
    const now = boxes.find((b) => b.key === was.key);
    if (now !== undefined) {
      return now.top - (was.top - scrolled);
    }
  }
  return 0;
}

// Anchor is the item the person was reading and where it stood, as kept.ts
// keeps it for each conversation opened.
export interface Anchor {
  id: string;
  top: number;
}

// Steady is what stays in its place when the column's width changes and every text
// breaks its lines anew: the first item or card whose top is in view, by its
// key and where it stands on the screen. When one reply fills the view, it's
// the line at the column's upper edge, by the character that starts it and
// how far from that edge it stands.
type Steady = { key: string | Element; top: number } | { line: Range; top: number };

// placeOf is where what's kept stands now, or undefined once it's gone.
function placeOf(kept: Steady, now: Seen): number | undefined {
  if ("key" in kept) {
    return now.boxes.find((b) => b.key === kept.key)?.top;
  }
  const r = kept.line.getBoundingClientRect();
  return r.height > 0 ? r.top - now.top : undefined;
}

// TEXT is the nodeType of a piece of text.
const TEXT = 3;

// lineAt is the first character in el that reaches below edge, or undefined
// when there's no text there.
function lineAt(el: Element, edge: number): Range | undefined {
  if (typeof document.createRange !== "function") {
    return undefined;
  }
  const range = document.createRange();
  const reaches = (node: Node) => {
    range.selectNodeContents(node);
    const r = range.getBoundingClientRect();
    return r.height > 0 && r.bottom > edge;
  };
  let node: Node | undefined = el;
  while (node !== undefined && node.nodeType !== TEXT) {
    node = Array.from(node.childNodes).find(reaches);
  }
  if (node === undefined) {
    return undefined;
  }
  // The text up to a character reaches below the edge from that character on.
  let [low, high] = [0, (node.nodeValue ?? "").length - 1];
  while (low < high) {
    const middle = Math.floor((low + high) / 2);
    range.setStart(node, 0);
    range.setEnd(node, middle + 1);
    if (range.getBoundingClientRect().bottom > edge) {
      high = middle;
    } else {
      low = middle + 1;
    }
  }
  range.setStart(node, low);
  range.setEnd(node, low + 1);
  return range;
}

// keep is what to keep from now on. What was kept stays so while it stands
// where it stood: a window made narrower and wider again, in many small steps,
// then shows what it showed at first, unless something else moved it in between.
function keep(column: HTMLElement, now: Seen, was: Steady | undefined): Steady | undefined {
  if (was !== undefined) {
    const at = placeOf(was, now);
    if (at !== undefined && Math.abs(at - was.top) < 1 && ("line" in was || (at >= now.top && at < now.bottom))) {
      return was;
    }
  }
  const first = now.boxes.find((b) => b.top >= now.top && b.top < now.bottom);
  if (first !== undefined) {
    return { key: first.key, top: first.top };
  }
  const filling = now.boxes.find((b) => b.bottom > now.top);
  if (filling === undefined) {
    return undefined;
  }
  const el =
    typeof filling.key === "string"
      ? Array.from(column.querySelectorAll("li")).find((li) => li.getAttribute(ITEM_ATTRIBUTE) === filling.key)
      : filling.key;
  const line = el === undefined ? undefined : lineAt(el, now.top);
  return line === undefined ? undefined : { line, top: line.getBoundingClientRect().top - now.top };
}

// AT_END is how far from the end still counts as the end, in pixels: a zoomed
// page's scroll offsets are rounded.
const AT_END = 4;

// LOW is the height, in pixels, under which a column has no room for the button
// beside a card in view: three lines of the card and the button.
const LOW = 128;

// NewestButton is what the button over the column's lower edge says: nothing,
// that newer messages are below, or that what waits on the person is.
export type NewestButton = "newest" | "waiting" | null;

// Seen is what the column showed when last looked at. card is the first card
// in view, less the line an answered question left, and reached how far down
// its buttons go. kept is only noted while the view doesn't follow the end.
interface Seen {
  width: number;
  scrollTop: number;
  scrollHeight: number;
  top: number;
  bottom: number;
  boxes: Box[];
  card: Box | undefined;
  reached: number;
  cards: Element[];
  kept?: Steady | undefined;
}

// leftOver says a card is only the line an answered question left. It has nothing to
// press, so the view doesn't keep it in its place: what comes under it shows.
function leftOver(card: Element): boolean {
  return card.className.includes("question-done");
}

// waits says a card waits for the person, rather than say what came of one or
// keep words that never went out.
function waits(card: Element): boolean {
  return !leftOver(card) && !card.textContent.startsWith(NOT_OPEN);
}

// reach is how far down a card has to show for the person to answer it: its
// last button, or all of a card without one.
function reach(card: Element): number {
  return (Array.from(card.querySelectorAll("button")).at(-1) ?? card).getBoundingClientRect().bottom;
}

// look measures the column; null under a DOM that lays nothing out.
function look(column: HTMLElement | null, cards: HTMLElement | null): Seen | null {
  if (column === null || typeof column.getBoundingClientRect !== "function" || !(column.scrollHeight >= 0)) {
    return null;
  }
  const box = (key: string | Element, el: Element): Box => {
    const r = el.getBoundingClientRect();
    return { key, top: r.top, bottom: r.bottom };
  };
  const { top, bottom } = box("", column);
  const items = Array.from(column.querySelectorAll("li")).flatMap((el) => {
    const id = el.getAttribute(ITEM_ATTRIBUTE);
    return id === null ? [] : [box(id, el)];
  });
  const shown = Array.from(cards?.querySelectorAll("section") ?? [])
    .map((el) => box(el, el))
    .filter((b) => b.bottom > b.top);
  const card = shown.find((b) => b.bottom > top && b.top < bottom && !leftOver(b.key as Element));
  return {
    width: column.clientWidth,
    scrollTop: column.scrollTop,
    scrollHeight: column.scrollHeight,
    top,
    bottom,
    boxes: [...items, ...shown],
    card,
    reached: card === undefined ? 0 : reach(card.key as Element),
    cards: shown.map((b) => b.key as Element),
  };
}

const endOf = (el: HTMLElement) => Math.max(0, el.scrollHeight - el.clientHeight);

// startOf is where to scroll so a card's start is at the column's upper edge.
const startOf = (el: HTMLElement, card: Element) => el.scrollTop + card.getBoundingClientRect().top - el.getBoundingClientRect().top;

function sameCards(a: readonly Element[], b: readonly Element[]): boolean {
  return a.length === b.length && a.every((el, i) => el === b[i]);
}

// Left is told when a message leaves the box, delivered or held, so the view
// goes to the end, where it shows.
export const Left = createContext<() => void>(() => {});

export interface ReadingPlace {
  button: NewestButton;
  // lid is for that button's element.
  lid: RefObject<HTMLButtonElement | null>;
  toNewest: () => void;
  // left is what Left is told.
  left: () => void;
  // view is what a card in the column needs to know of it (cardPlace.tsx).
  view: CardView;
}

// useReadingPlace keeps the column where the person wants it.
//
// It follows the end from the start, and shows what arrives there. A scroll up
// stops that, and a scroll back to the end, or the button, starts it again.
// While it follows, a card in view keeps its place over the box, whatever
// arrives above it or in it: its buttons don't move as the person reaches for
// them. One whose buttons aren't in view yet keeps its start where it was.
// Without one the view goes to the end, or, when what waits there is taller
// than the column, to its first card's start. While it doesn't follow, the
// first item in view stays where it is on the screen. When the column's width
// changes, though, the part of that item over the column's edge breaks its lines
// anew too, and would move all the rest: then it's what Steady names that stays.
//
// A box that grows or shrinks changes the column's height. At the end the view
// goes with its lower edge; scrolled up, the line being read stays.
//
// It looks after every commit, and when the column or what's in it changes
// size with no commit, both before they're drawn. The page does this itself
// rather than leave it to the browser's own scroll anchoring (switched off
// with overflow-anchor: none), so the rule is written here and the page's tests
// hold it, and nothing moves the view a second time.
export function useReadingPlace(
  column: RefObject<HTMLElement | null>,
  cards: RefObject<HTMLElement | null>,
): ReadingPlace {
  const [drawn, setDrawn] = useState<{ button: NewestButton; byItself: boolean }>({ button: null, byItself: true });
  const lid = useRef<HTMLButtonElement | null>(null);
  const shown = useRef(drawn);
  shown.current = drawn;
  const following = useRef(true);
  const seen = useRef<Seen | null>(null);

  // byItself is false when the person scrolled or pressed the button.
  const note = useCallback((byItself = true) => {
    const setButton = (button: NewestButton) => setDrawn((was) => (was.button === button ? was : { button, byItself }));
    const el = column.current;
    const now = look(el, cards.current);
    const was = seen.current?.kept;
    seen.current = now;
    if (el === null || now === null) {
      return;
    }
    now.kept = following.current ? undefined : keep(el, now, was);
    const edge = el.getBoundingClientRect().bottom + 1;
    const all = Array.from(cards.current?.querySelectorAll("section") ?? []);
    const last = all.at(-1);
    // In a low column the button would lie over the words of the card it leads
    // to. One whose start only shows at the lower edge still gets the button.
    // A waiting card can also stand wholly over the view: one that came above a
    // card whose buttons kept their place.
    const over = now.boxes.some((b) => b.bottom <= now.top + 1 && now.cards.includes(b.key as Element) && waits(b.key as Element));
    const covers =
      now.bottom - now.top < LOW &&
      now.card !== undefined &&
      now.card.top < (now.top + now.bottom) / 2 &&
      waits(now.card.key as Element);
    if (covers || (!over && (last === undefined ? endOf(el) - now.scrollTop <= AT_END : reach(last) <= edge))) {
      setButton(null);
    } else {
      setButton(over || all.some((card) => waits(card) && reach(card) > edge) ? "waiting" : "newest");
    }
  }, [column, cards]);

  // goToEnd shows the end, or the first card's start when the cards don't fit.
  const goToEnd = useCallback(() => {
    const el = column.current;
    if (el === null) {
      return;
    }
    const end = endOf(el);
    const first = Array.from(cards.current?.querySelectorAll("section") ?? []).find((card) => {
      const r = card.getBoundingClientRect();
      return r.bottom > r.top && !leftOver(card);
    });
    el.scrollTop = first === undefined ? end : Math.min(end, startOf(el, first));
  }, [column, cards]);

  // hold puts the view back where it belongs after something changed. With
  // nothing changed it does nothing, so it can't cut a smooth scroll short.
  const hold = useCallback(() => {
    const el = column.current;
    const now = look(el, cards.current);
    if (el === null || now === null) {
      return;
    }
    const was = seen.current;
    // The browser itself scrolls back a column that got too short. That isn't
    // the person's doing: it neither takes them to the end nor away from it, and
    // from is where it left them.
    const from = was === null ? 0 : Math.min(was.scrollTop, endOf(el));
    const cut = was !== null && from < was.scrollTop - 1;
    // However little the person scrolls up, it stands. What's under a pixel can
    // be the browser's rounding where the column's size changed, or at the end:
    // the heights are whole pixels, and scrollTop isn't.
    const sized = was !== null && (now.scrollHeight !== was.scrollHeight || now.bottom - now.top !== was.bottom - was.top);
    const left = was !== null && !sized ? was.scrollTop : from;
    const up = was === null ? 0 : left - now.scrollTop;
    if (sized ? up > 1 : up > 0.4 && (up > 0.99 || endOf(el) - now.scrollTop >= 1)) {
      following.current = false;
    } else if (endOf(el) === 0 || (!cut && now.scrollTop > from && endOf(el) - now.scrollTop <= AT_END)) {
      following.current = true;
    }
    if (was === null) {
      goToEnd();
    } else if (!following.current) {
      const scrolled = now.scrollTop - from;
      const kept = now.width === was.width ? undefined : was.kept;
      const at = kept === undefined ? undefined : placeOf(kept, now);
      const shift = kept === undefined || at === undefined ? shiftOf(inView(was.boxes, was.top), now.boxes, scrolled) : at - kept.top + scrolled;
      if (Math.abs(shift) >= 1) {
        el.scrollTop += shift;
      }
    } else if (
      now.scrollHeight !== was.scrollHeight ||
      now.top !== was.top ||
      now.bottom !== was.bottom ||
      !sameCards(now.cards, was.cards) ||
      now.card?.top !== was.card?.top ||
      now.reached !== was.reached
    ) {
      const card = was.card !== undefined && leftOver(was.card.key as Element) ? undefined : was.card;
      const at = now.boxes.find((b) => b.key === card?.key);
      if (card === undefined || at === undefined) {
        goToEnd();
      } else {
        const scrolled = Math.max(0, now.scrollTop - was.scrollTop);
        const answerable = was.reached <= was.bottom + 1;
        const reached = reach(card.key as Element);
        const shift = (answerable ? reached - was.reached : at.top - card.top) - (now.bottom - was.bottom) + scrolled;
        // A card that showed from its start goes on doing so, until the person
        // scrolls down it.
        const by = !answerable && scrolled === 0 && card.top >= was.top - 1 ? Math.min(shift, at.top - now.top) : shift;
        if (Math.abs(by) >= 1) {
          el.scrollTop += by;
        }
      }
    }
    note(was === null || Math.abs(now.scrollTop - left) < (sized ? 1 : 0.01));
  }, [column, cards, note, goToEnd]);

  // Runs after every commit: no dependency list.
  useLayoutEffect(hold);

  useEffect(() => {
    const el = column.current;
    if (el === null) {
      return;
    }
    const changed = () => {
      hold();
      // What the page scrolls outside a commit no watcher of the card's sees.
      checkCards();
    };
    // The tests' DOM has no ResizeObserver of its own.
    const sizes = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(changed);
    sizes?.observe(el);
    for (const child of sizes === null ? [] : Array.from(el.children)) {
      sizes?.observe(child);
    }
    el.addEventListener("scroll", hold);
    return () => {
      sizes?.disconnect();
      el.removeEventListener("scroll", hold);
    };
  }, [column, hold]);

  const left = useCallback(() => {
    following.current = true;
    goToEnd();
    note();
    checkCards();
  }, [goToEnd, note]);

  const toNewest = useCallback(() => {
    const el = column.current;
    if (el === null) {
      return;
    }
    // A card the person hasn't seen shows from its start, so they read what they
    // answer before they reach its buttons.
    const edges = el.getBoundingClientRect();
    const unseen = Array.from(cards.current?.querySelectorAll("section") ?? []).find((card) => {
      const r = card.getBoundingClientRect();
      return waits(card) && r.bottom > r.top && (r.top >= edges.bottom - 1 || r.bottom <= edges.top + 1);
    });
    following.current = true;
    el.scrollTop = unseen === undefined ? endOf(el) : Math.min(endOf(el), startOf(el, unseen));
    note(false);
    checkCards();
    // The button goes, and the focus with it.
    el.focus({ preventScroll: true });
  }, [column, cards, note]);

  const view = useMemo(() => ({ column, lid, drawn: () => shown.current, following: () => following.current, hold, note }), [column, hold, note]);
  return { button: drawn.button, lid, toNewest, left, view };
}

// SCROLLING are the keys that scroll.
const SCROLLING = new Set(["PageUp", "PageDown", "Home", "End", "ArrowUp", "ArrowDown", " "]);

// useScrollingKeys lets the keys that scroll reach the column from the main
// area, which has the focus after a change of view and once a card is
// answered. The focus goes to the column as the key goes down, and the browser
// then scrolls that. It doesn't go there sooner, so the next Tab from the main
// area still starts at the conversation's top.
export function useScrollingKeys(region: RefObject<HTMLElement | null> | undefined, column: RefObject<HTMLElement | null>): void {
  useEffect(() => {
    const main = region?.current ?? null;
    if (main === null) {
      return;
    }
    const down = (e: KeyboardEvent) => {
      if (e.target === main && !e.defaultPrevented && !e.ctrlKey && !e.altKey && SCROLLING.has(e.key)) {
        column.current?.focus({ preventScroll: true });
      }
    };
    main.addEventListener("keydown", down);
    return () => main.removeEventListener("keydown", down);
  }, [region, column]);
}
