import { createContext, useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type RefObject } from "react";
import { checkCards, type CardView } from "./cardPlace";
import { NOT_OPEN, SESSION_REGION } from "./QuestionCard";

// A conversation reads as a chat does: the oldest item first, the newest at
// the end of a column that scrolls, then what waits on the person, and the
// message box under the column. This file decides what the column shows as
// things arrive, go or change size.

// ITEM_ATTRIBUTE names each conversation item's element with its item id
// (data-item in Conversation.tsx), so the same item is found after a redraw.
export const ITEM_ATTRIBUTE = "data-item";

// Box is where an item, the message that waits or a card sits on the screen. key
// is an item's id, or the element: another request is another card.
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
// It also stays while only the scroll's own end, or its start, keeps the view from
// putting it back: with the next width there can be room again.
function keep(column: HTMLElement, now: Seen, was: Steady | undefined): Steady | undefined {
  if (was !== undefined) {
    const at = placeOf(was, now);
    if (at !== undefined && Math.abs(at - was.top) < 1 && ("line" in was || (at >= now.top && at < now.bottom))) {
      return was;
    }
    if (at !== undefined && (at > was.top ? now.scrollTop >= now.most - 1 : now.scrollTop < 1)) {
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
export const AT_END = 4;

// LOW_COLUMN is the height, in pixels, under which a column has no room for the button
// beside a card in view: three lines of the card and the button.
const LOW_COLUMN = 128;

// scrollerOf is what scrolls a part of the conversation: the part itself, or on a
// low window the whole conversation. The stylesheet alone says which windows are
// low: there the parts don't scroll by themselves.
export function scrollerOf(part: HTMLElement): HTMLElement {
  if (typeof getComputedStyle !== "function" || getComputedStyle(part).overflowY !== "visible") {
    return part;
  }
  return part.closest<HTMLElement>(".conversation") ?? part;
}

// stripOf is how high the strip with the button to the newest end is, which on a
// low window lies over the conversation's whole lower edge. What's under it
// counts as out of view whether the button shows or not: it would come and go
// otherwise. The stylesheet keeps what has the focus clear of it by the same
// height.
function stripOf(scroller: HTMLElement): number {
  return Number.parseFloat(getComputedStyle(scroller).scrollPaddingBottom) || 0;
}

// NewestButton is what the button over the column's lower edge says: nothing,
// that newer messages are below, or that what waits on the person is.
export type NewestButton = "newest" | "waiting" | null;

// Seen is what the column showed when last looked at. card is the first card
// in view, less the line an answered question left, and reached how far down
// its buttons go. kept is only noted while the view doesn't follow the end.
//
// low says the whole conversation scrolls. top and bottom are the edges of what
// can be seen of the column, end is how far to scroll for its end to meet the
// lower one, and most how far it scrolls at all: on a low window the message box
// comes after the end. foot is where that box starts, field what has the focus in
// it and where that stands, and inBox says the person scrolled on to the box.
interface Seen {
  low: boolean;
  end: number;
  most: number;
  foot: number;
  field: Box | undefined;
  inBox: boolean;
  width: number;
  scrollTop: number;
  scrollHeight: number;
  top: number;
  bottom: number;
  // boxes are the items, then the message that waits, the notices' whole texts and the
  // list of what the session waits for, then the cards. under is how high the texts and the list
  // are, 0 without them, and texts are the whole texts' elements.
  boxes: Box[];
  under: number;
  texts: Element[];
  card: Box | undefined;
  reached: number;
  cards: Element[];
  kept?: Steady | undefined;
}

// typing says the person is in the message box of a low window, with what has the
// focus there in view.
function typing(seen: Seen): boolean {
  return seen.field !== undefined && seen.field.bottom > seen.top && seen.field.top < seen.bottom;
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

// lastLine is where the last line of el's text is, or undefined without any.
function lastLine(el: Element): DOMRect | undefined {
  for (const node of Array.from(el.childNodes).reverse()) {
    if (node.nodeType !== TEXT) {
      const found = lastLine(node as Element);
      if (found !== undefined) {
        return found;
      }
    } else if ((node.nodeValue ?? "").trim() !== "") {
      // The tests' DOM has no ranges.
      if (typeof document.createRange !== "function") {
        return el.getBoundingClientRect();
      }
      const range = document.createRange();
      range.selectNodeContents(node);
      return Array.from(range.getClientRects()).at(-1);
    }
  }
  return undefined;
}

// unread says no whole line of what a request or a question asks shows under top. Its
// buttons come after those words, so the last line is the one to look at.
function unread(card: Element, top: number): boolean {
  const words = Array.from(card.querySelectorAll(`div[aria-label="${SESSION_REGION}"]`)).at(-1) ?? card.querySelectorAll("pre")[0];
  const line = words && lastLine(words);
  return line !== undefined && line.top < top;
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
  const el = scrollerOf(column);
  const low = el !== column;
  const { top, bottom: edge } = box("", el);
  const bottom = low ? edge - stripOf(el) : edge;
  const foot = box("", column).bottom;
  const focused = low ? document.activeElement : null;
  // The message field is measured with the edge of its box.
  const lower = focused?.id === "message-text" ? (focused.closest(".message-box") ?? focused) : focused;
  const most = endOf(el);
  const end = low ? Math.max(0, Math.min(most, el.scrollTop + foot - bottom)) : most;
  const items = Array.from(column.querySelectorAll("li")).flatMap((el) => {
    const id = el.getAttribute(ITEM_ATTRIBUTE);
    return id === null ? [] : [box(id, el)];
  });
  // The person's message that waits stands between the two (HeldView).
  const waiting = Array.from(column.querySelectorAll("aside")).map((el) => box(el, el));
  const shown = Array.from(cards?.querySelectorAll("section") ?? [])
    .map((el) => box(el, el))
    .filter((b) => b.bottom > b.top);
  // A whole text stands beside the cards, or with the message box's (TextPlace).
  const beside = (Array.from(cards?.parentNode?.childNodes ?? []) as Element[]).flatMap((el) =>
    el.className === "conversation-texts" ? (Array.from(el.childNodes) as Element[]) : [el],
  );
  const texts = beside.filter((el) => el.className === "whole-text");
  const list = beside.find((el) => el.className.includes("conversation-wait-items"));
  const between = [...texts, ...(list === undefined ? [] : [list])].map((el) => box(el, el));
  const card = shown.find((b) => b.bottom > top && b.top < bottom && !leftOver(b.key as Element));
  return {
    low,
    end,
    most,
    foot,
    field: focused === null || !el.contains(focused) || focused.closest(".conversation-foot") === null ? undefined : { ...box(focused, focused), bottom: box("", lower ?? focused).bottom },
    inBox: low && el.scrollTop > end + AT_END,
    width: column.clientWidth,
    scrollTop: el.scrollTop,
    scrollHeight: el.scrollHeight,
    top,
    bottom,
    boxes: [...items, ...waiting, ...between, ...shown],
    under: between.reduce((sum, b) => sum + b.bottom - b.top, 0),
    texts,
    card,
    reached: card === undefined ? 0 : reach(card.key as Element),
    cards: shown.map((b) => b.key as Element),
  };
}

const endOf = (el: HTMLElement) => Math.max(0, el.scrollHeight - el.clientHeight);

// startOf is where to scroll so a card's start is at the column's upper edge.
const startOf = (el: HTMLElement, card: Element) => el.scrollTop + card.getBoundingClientRect().top - el.getBoundingClientRect().top;

// roomOver keeps the room over a conversation that's shorter than its column, or
// gives it up, and says whether it did either. The room is what the first thing in
// it stands under, and what's measured after counts the space that thing asks for
// itself.
function roomOver(column: HTMLElement | null, keep: boolean): boolean {
  const flow = column?.firstElementChild as HTMLElement | null | undefined;
  const first = flow?.firstElementChild;
  if (!column || !flow || !first || typeof first.getBoundingClientRect !== "function" || (!keep && !flow.style.paddingTop)) {
    return false;
  }
  const top = () => first.getBoundingClientRect().top;
  const before = top();
  if (keep) {
    const room = before - (column.getBoundingClientRect().top - column.scrollTop);
    if (room < 1) {
      return false;
    }
    flow.style.paddingTop = `${room}px`;
    flow.style.paddingTop = `${room - (top() - before)}px`;
  } else {
    flow.style.paddingTop = "";
    scrollerOf(column).scrollTop += top() - before;
  }
  return true;
}

function sameCards(a: readonly Element[], b: readonly Element[]): boolean {
  return a.length === b.length && a.every((el, i) => el === b[i]);
}

// OwnPlace is the element under the conversation's last item and the line that says the
// session works, where the message box draws the person's message that waits. It's null until the column is there.
export const OwnPlace = createContext<HTMLElement | null>(null);

// TextPlace is where all of a notice's text goes that the message box, or the notice
// over the header, shows three lines of: at is the element in the column, null until
// that's there, and show scrolls to what stands in it.
export const TextPlace = createContext<{ at: HTMLElement | null; show: (el: HTMLElement) => void }>({ at: null, show: () => {} });

// Left is told when a message leaves the box, delivered or held, so the view
// goes to the end, where it shows.
export const Left = createContext<() => void>(() => {});

export interface ReadingPlace {
  button: NewestButton;
  // low says the whole conversation scrolls, so the button stands over its lower
  // edge rather than the column's.
  low: boolean;
  // lid is for that button's element.
  lid: RefObject<HTMLButtonElement | null>;
  toNewest: () => void;
  // left is what Left is told.
  left: () => void;
  // folding is told as something in the column is about to open or close at the
  // person's press.
  folding: () => void;
  // show scrolls to something in the conversation that the person has to see.
  show: (el: HTMLElement) => void;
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
// A press that opens or closes something in the column, a long run's earlier
// rows, leaves what was pressed where it is, at the end too: what opens goes on
// below it, and the view no longer follows the end unless it's still there. In a
// conversation shorter than the column the room over it stays as well, until the
// view is at the end again: what opened would take that room and move up into it.
//
// A box that grows or shrinks changes the column's height. At the end the view
// goes with its lower edge; scrolled up, the line being read stays.
//
// On a low window the lines under the header, the column and the box scroll as
// one (scrollerOf), and the header stays.
// The end is where the column's end meets the lower edge, and the box comes
// after it. The field a person types in stays where it is as long as it's in view,
// however it got there, and what arrives goes up from there. Without the focus in
// one, the box stays once they've scrolled on to it. A request or a question that
// comes then shows from its start if no whole line of what it asks would show: the
// field may leave the view, and the next key brings it back. As a
// window gets low or stops being low, a view at the end stays there, and else
// what's being read keeps its distance from the upper edge.
//
// The list of what a session waits for stands between the last item and the
// cards, and is what the person scrolls up to: a card in view stays where it is
// as the list comes, changes or goes, though the view doesn't follow the end.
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
  const [drawn, setDrawn] = useState<{ button: NewestButton; low: boolean; byItself: boolean }>({ button: null, low: false, byItself: true });
  const lid = useRef<HTMLButtonElement | null>(null);
  const shown = useRef(drawn);
  shown.current = drawn;
  const following = useRef(true);
  const seen = useRef<Seen | null>(null);
  const told = useRef<HTMLElement | null>(null);
  // folded says a press opened or closed something since the last look.
  const folded = useRef(false);

  // allShows says there's nothing to scroll, so the view is at the end. It isn't
  // while something the person was shown (show) is still there: what arrives would
  // take them away from it.
  const allShows = useCallback(
    (now: Seen) => now.end === 0 && !(told.current !== null && column.current !== null && scrollerOf(column.current).contains(told.current)),
    [column],
  );

  // byItself is false when the person scrolled or pressed the button.
  const note = useCallback((byItself = true) => {
    const el = column.current;
    let now = look(el, cards.current);
    if (now !== null && following.current && now.end - now.scrollTop <= AT_END && roomOver(el, false)) {
      now = look(el, cards.current);
    }
    const was = seen.current;
    seen.current = now;
    if (el === null || now === null) {
      return;
    }
    const { low } = now;
    const setButton = (button: NewestButton) => setDrawn((was) => (was.button === button && was.low === low ? was : { button, low, byItself }));
    now.kept = following.current ? undefined : keep(el, now, was?.kept);
    const edge = now.bottom + 1;
    const all = Array.from(cards.current?.querySelectorAll("section") ?? []);
    const last = all.at(-1);
    // In a low column the button would lie over the words of the card it leads
    // to. One whose start only shows at the lower edge still gets the button.
    // A waiting card can also stand wholly over the view: one that came above a
    // card whose buttons kept their place. On a low window it's over the view once
    // its buttons are: the end of its words may still show above the box.
    const over = now.boxes.some((b) => {
      const card = b.key as Element;
      return now.cards.includes(card) && (low ? reach(card) : b.bottom) <= now.top + 1 && waits(card);
    });
    const covers =
      !low &&
      now.bottom - now.top < LOW_COLUMN &&
      now.card !== undefined &&
      now.card.top < (now.top + now.bottom) / 2 &&
      waits(now.card.key as Element);
    if (covers || (!over && (last === undefined ? now.end - now.scrollTop <= AT_END : reach(last) <= edge))) {
      setButton(null);
    } else {
      setButton(over || all.some((card) => waits(card) && reach(card) > edge) ? "waiting" : "newest");
    }
  }, [column, cards]);

  // goToEnd shows the end, or the first card's start when the cards don't fit.
  const goToEnd = useCallback(() => {
    const now = look(column.current, cards.current);
    if (column.current === null || now === null) {
      return;
    }
    const el = scrollerOf(column.current);
    const { end } = now;
    const first = Array.from(cards.current?.querySelectorAll("section") ?? []).find((card) => {
      const r = card.getBoundingClientRect();
      return r.bottom > r.top && !leftOver(card);
    });
    el.scrollTop = first === undefined ? end : Math.min(end, startOf(el, first));
  }, [column, cards]);

  // cross has the view stand in what scrolls now, as the window got low or
  // stopped being low, where it stood in what scrolled before.
  const cross = useCallback((el: HTMLElement, was: Seen, now: Seen) => {
    following.current ||= allShows(now);
    if (!following.current) {
      const first = was.kept;
      const at = first === undefined ? undefined : placeOf(first, now);
      if (first === undefined || at === undefined) {
        el.scrollTop += shiftOf(inView(was.boxes, was.top), now.boxes) - (now.top - was.top);
        return;
      }
      // A line's place is counted from the upper edge already. What's kept is
      // changed here, so that the note after this finds it in its place.
      const edge = "key" in first ? now.top - was.top : 0;
      first.top += edge;
      el.scrollTop += at - first.top;
      return;
    }
    goToEnd();
    // The field the person types in stays in view.
    const field = look(column.current, cards.current)?.field;
    if (field !== undefined) {
      el.scrollTop += Math.max(0, Math.min(field.bottom - now.bottom, field.top - now.top));
    }
  }, [column, cards, goToEnd, allShows]);

  // hold puts the view back where it belongs after something changed. With
  // nothing changed it does nothing, so it can't cut a smooth scroll short.
  const hold = useCallback(() => {
    const now = look(column.current, cards.current);
    if (column.current === null || now === null) {
      return;
    }
    const el = scrollerOf(column.current);
    const was = seen.current;
    if (was !== null && was.low !== now.low) {
      cross(el, was, now);
      note();
      return;
    }
    // The browser itself scrolls back a column that got too short. That isn't
    // the person's doing: it neither takes them to the end nor away from it, and
    // from is where it left them.
    let from = was === null ? 0 : Math.min(was.scrollTop, now.most);
    // It also does so when the column gets higher, as when the message box gets lower.
    // What came in the same frame is in now.most already, so back is where the end was
    // without it. The two heights was.most comes from are each up to 0.5 off, and scrollTop,
    // it's assumed, up to half a pixel of the screen: 0.63 at 80 percent zoom, so 1.63 in
    // all. The most measured in Chrome is 1.56, so less than 2 counts. Nothing under 80
    // percent is measured or covered: at 50 the sum reaches 2. A view that stood over back
    // wasn't scrolled by the browser. A low window stays as it was: the box scrolls there too.
    if (was !== null && !now.low) {
      const grown = now.bottom - now.top - (was.bottom - was.top);
      const back = Math.max(0, was.most - grown);
      if (grown >= 1 && was.scrollTop > back && Math.abs(now.scrollTop - back) < 2) {
        from = now.scrollTop;
      }
    }
    const cut = was !== null && from < was.scrollTop - 1;
    // However little the person scrolls up, it stands. What's under a pixel can
    // be the browser's rounding where the column's size changed, or at the end:
    // the heights are whole pixels, and scrollTop isn't.
    const sized = was !== null && (now.scrollHeight !== was.scrollHeight || now.bottom - now.top !== was.bottom - was.top);
    const leftAt = was !== null && !sized ? was.scrollTop : from;
    const up = was === null ? 0 : leftAt - now.scrollTop;
    const beyond = now.low && now.scrollTop >= now.end;
    if (!beyond && (sized ? up > 1 : up > 0.4 && (up > 0.99 || now.end - now.scrollTop >= 1))) {
      following.current = false;
    } else if (allShows(now) || (!cut && now.scrollTop > from && now.end - now.scrollTop <= AT_END)) {
      following.current = true;
    }
    const sameField = was?.field !== undefined && was.field.key === now.field?.key;
    if (was === null) {
      goToEnd();
    } else if ((sameField && typing(was)) || (following.current && (was.inBox || (now.inBox && now.scrollTop > from)))) {
      // The field keeps its place too when a line comes over it in the box, and
      // it grows upwards: the arrow stays. As the
      // window gets lower or higher both go with its lower edge, but not over the upper.
      const [then, here] = sameField && was.field !== undefined && now.field !== undefined ? [was.field.bottom, now.field.bottom] : [was.foot, now.foot];
      const edge = now.bottom - was.bottom;
      const by = here - then + (now.scrollTop - from) - edge;
      const shift = edge < 0 ? Math.min(by, Math.max(0, here - now.top)) : by;
      if (Math.abs(shift) >= 1) {
        el.scrollTop += shift;
      }
    } else if (!following.current) {
      const scrolled = now.scrollTop - from;
      const kept = now.width === was.width ? undefined : was.kept;
      const at = kept === undefined ? undefined : placeOf(kept, now);
      const seenFirst = inView(was.boxes, was.top);
      // When the list of what the session waits for, or a notice's whole text,
      // comes, changes or goes, a card in view under it stays, and what's read
      // over it moves.
      const read = was.card !== undefined && now.under !== was.under ? [was.card, ...seenFirst] : seenFirst;
      // When the whole text goes from under the reader, what came after it moves up
      // into its place rather than keeping its own, which would show what stood
      // far above.
      const [first, next] = read;
      const away = first !== undefined && was.texts.some((el) => el === first.key) && !now.texts.some((el) => el === first.key);
      if (away && next !== undefined) {
        next.top = Math.max(first.top, was.top);
      }
      const shift = kept === undefined || at === undefined ? shiftOf(read, now.boxes, scrolled) : at - kept.top + scrolled;
      if (Math.abs(shift) >= 1) {
        el.scrollTop += shift;
      }
      // At the end again, the view follows it again.
      following.current = away && now.end - el.scrollTop <= AT_END;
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
    // The person at the box of a low window keeps their place as a card comes, unless
    // no line of what it asks is in view there.
    const came = now.low && following.current && was !== null ? now.cards.find((card) => !was.cards.includes(card) && waits(card)) : undefined;
    if (came !== undefined && unread(came, now.top)) {
      el.scrollTop = Math.min(now.most, startOf(el, came));
    }
    if (folded.current) {
      folded.current = false;
      const after = look(column.current, cards.current);
      following.current = after !== null && after.end - after.scrollTop <= AT_END;
    }
    note(was === null || Math.abs(now.scrollTop - leftAt) < (sized ? 1 : 0.01));
  }, [column, cards, note, goToEnd, cross, allShows]);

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
    // On a low window the conversation scrolls, and its other parts move the column.
    const whole = el.closest(".conversation");
    for (const each of sizes === null ? [] : [el, ...Array.from(el.children), ...(whole === null ? [] : [whole, ...Array.from(whole.children)])]) {
      sizes?.observe(each);
    }
    el.addEventListener("scroll", hold);
    whole?.addEventListener("scroll", hold);
    return () => {
      sizes?.disconnect();
      el.removeEventListener("scroll", hold);
      whole?.removeEventListener("scroll", hold);
    };
  }, [column, hold]);

  const left = useCallback(() => {
    following.current = true;
    // A person at the box on a low window stays there: the message shows over it.
    if (look(column.current, cards.current)?.inBox !== true) {
      goToEnd();
    }
    note();
    checkCards();
  }, [column, cards, goToEnd, note]);

  const folding = useCallback(() => {
    following.current = false;
    folded.current = true;
    roomOver(column.current, true);
  }, [column]);

  const toNewest = useCallback(() => {
    const now = look(column.current, cards.current);
    if (column.current === null || now === null) {
      return;
    }
    const el = scrollerOf(column.current);
    // A card the person hasn't seen shows from its start, so they read what they
    // answer before they reach its buttons. On a low window that's also one whose
    // last words show over the box.
    const unseen = Array.from(cards.current?.querySelectorAll("section") ?? []).find((card) => {
      const r = card.getBoundingClientRect();
      return waits(card) && r.bottom > r.top && (r.top >= now.bottom - 1 || (now.low ? reach(card) : r.bottom) <= now.top + 1);
    });
    following.current = true;
    el.scrollTop = unseen === undefined ? now.end : Math.min(now.end, startOf(el, unseen));
    note(false);
    checkCards();
    // The button goes, and the focus with it.
    column.current.focus({ preventScroll: true });
  }, [column, cards, note]);

  // show scrolls to all of el, or to its start when it's taller than what can be
  // seen. Only the column scrolls, or on a low window the conversation, which
  // scrollIntoView wouldn't promise; what stands over the column is in view
  // already. A whole text goes on to the end if its start still shows there, so the
  // button to the newest end doesn't lie over it. In a commit that brings el it has
  // to come after hold, which would take el for something new above what's being read
  // and move the view on by its height. The view is then held where this leaves it,
  // so an el taller than the view stays as more arrives. One that fits is pushed
  // down by messages that arrive later.
  const show = useCallback((el: HTMLElement) => {
    const part = column.current;
    // Most of the tests' pages lay nothing out.
    if (part === null || typeof el.getBoundingClientRect !== "function") {
      return;
    }
    const scroller = scrollerOf(part);
    const low = scroller !== part;
    if (!scroller.contains(el)) {
      return;
    }
    const [its, { top, bottom: edge }] = [el.getBoundingClientRect(), scroller.getBoundingClientRect()];
    const bottom = low ? edge - stripOf(scroller) : edge;
    if (its.top < top) {
      scroller.scrollTop += its.top - top;
    } else if (its.bottom > bottom) {
      scroller.scrollTop += Math.min(its.top - top, its.bottom - bottom);
    }
    const now = look(part, cards.current);
    const rest = now === null || !now.texts.includes(el) ? 0 : now.end - now.scrollTop;
    if (rest > 0 && el.getBoundingClientRect().top - rest >= top) {
      scroller.scrollTop += rest;
    }
    following.current = false;
    told.current = el;
    note();
    checkCards();
  }, [column, cards, note]);

  const view = useMemo((): CardView => {
    const scroller = () => (column.current === null ? null : scrollerOf(column.current));
    const strip = () => {
      const el = scroller();
      return el === null || el === column.current ? 0 : stripOf(el);
    };
    return { scroller, strip, lid, drawn: () => shown.current, following: () => following.current, atBox: () => seen.current !== null && (seen.current.inBox || typing(seen.current)), hold, note };
  }, [column, hold, note]);
  return { button: drawn.button, low: drawn.low, lid, toNewest, left, folding, show, view };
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
