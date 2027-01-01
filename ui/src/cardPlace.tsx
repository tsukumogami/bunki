import { createContext, useContext, useEffect, useLayoutEffect, useRef, type ReactNode, type RefObject } from "react";

// A permission card or a question arrives on a timer, where the person may be
// about to press something: on the Waiting screen above the other cards, in a
// conversation over the message box. It moves when something above it comes or
// goes.
// This file keeps its buttons from taking a click or a key press meant for what
// was there before.

// SETTLE_MS is how long a card takes no press after it appears or moves: long
// enough for the person to see it, and longer than a double-click, 500 ms on
// the Mac it was measured on. The page adds next to nothing: in Chrome a card
// was drawn at most 17 ms after the change that brought it, tall or short.
export const SETTLE_MS = 700;

// WHEEL_MS is how long after a turn of the wheel, or an arrow key on a choice,
// a scroll is still its doing, and how long after a key press a scroll may be
// the key's instead of the wheel's.
const WHEEL_MS = 500;

// CLEAR is the room kept between a resting pointer and the buttons, in
// pixels.
const CLEAR = 8;

// TOUCH_CLEAR is the room kept from where a finger was. Chrome gives a tap that
// lands on no button to one less than 16 pixels away.
const TOUCH_CLEAR = 24;

// ENDS are the events that end a press, wherever on the page they come.
const ENDS = ["pointerup", "pointercancel", "keyup"] as const;

// madeWith names what made an event. The space bar is a space whatever it types:
// with Option down on a Mac, that's a space that doesn't break.
const madeWith = (e: Event) => {
  if (!e.type.startsWith("key")) {
    return `pointer ${(e as PointerEvent).pointerId}`;
  }
  const { key, code } = e as KeyboardEvent;
  return code === "Space" ? " " : key;
};

const isPointer = (by: string) => by.startsWith("pointer ");

interface Point {
  x: number;
  y: number;
}

// pointer is where the person's pointer was last seen; null before the first
// move and once it leaves the page. A finger's is kept. clear is the room the
// buttons keep from it.
let pointer: (Point & { clear: number }) | null = null;

// usePointer follows the pointer, so a card that has just arrived knows where
// it rests. App calls it, since a card's own listeners would start too late.
export function usePointer(): void {
  useEffect(() => {
    const seen = (e: PointerEvent) => {
      pointer = { x: e.clientX, y: e.clientY, clear: e.pointerType === "touch" ? TOUCH_CLEAR : CLEAR };
    };
    // A finger leaves the page as it lifts, though its tap may be about to be
    // followed by another in the same place.
    const left = (e: PointerEvent) => {
      if (e.pointerType !== "touch") {
        pointer = null;
      }
    };
    document.addEventListener("pointermove", seen, true);
    document.addEventListener("pointerdown", seen, true);
    document.documentElement.addEventListener("pointerleave", left);
    return () => {
      document.removeEventListener("pointermove", seen, true);
      document.removeEventListener("pointerdown", seen, true);
      document.documentElement.removeEventListener("pointerleave", left);
      pointer = null;
    };
  }, []);
}

// CardView is what a card stands in and is scrolled by, a conversation's column or
// on a low window all of the conversation (conversationOrder.ts). hold has it put
// the view back where it belongs after
// a change, which a card does before it looks where its buttons are. following
// says it keeps to the end; if not, only the person scrolls it. note has
// it take the view as it is, once the card has moved its own buttons, or its
// next refresh would undo that and bring them back under the pointer.
//
// lid is the button that lies over the column's lower edge, and over a card's
// buttons in a narrow window. drawn is what that button shows, a new object each
// time it comes, goes or says something else, and byItself is false when a press
// on it or the person's own scroll did that. On a low window the lid is a strip as
// wide as the view, strip pixels high, and 0 says there's none. atBox says the person
// is at the message box there, which then stays where it is.
export interface CardView {
  scroller: () => HTMLElement | null;
  strip: () => number;
  atBox: () => boolean;
  lid: RefObject<HTMLElement | null>;
  drawn: () => { byItself: boolean };
  following: () => boolean;
  hold: () => void;
  note: () => void;
}

// InColumn gives a card its column; none on the Waiting screen, which scrolls whole.
export const InColumn = createContext<CardView | null>(null);

// checks look at every card on the page again.
const checks = new Set<() => void>();

// checkCards has every card look where its buttons are. The conversation calls
// it when it scrolls outside a commit, which no watcher here sees in time.
export function checkCards(): void {
  for (const check of [...checks]) {
    check();
  }
}

// Spot is where one of the card's buttons is.
interface Spot {
  top: number;
  bottom: number;
  left: number;
  right: number;
}

// permissionButtons are a permission card's answer buttons, Allow once and Deny.
function permissionButtons(place: HTMLElement): HTMLElement[] {
  return allButtons(place).filter((b) => b.className.startsWith("permission-"));
}

function allButtons(place: HTMLElement): HTMLElement[] {
  return Array.from(place.querySelectorAll("button"));
}

// spots measures the card's controls; none under a DOM that lays nothing out.
function spots(controls: readonly HTMLElement[]): Spot[] {
  return controls
    .filter((b) => typeof b.getBoundingClientRect === "function")
    .map((b) => {
      const { top, bottom, left, right } = b.getBoundingClientRect();
      return { top, bottom, left, right };
    });
}

// Edges are the column's upper and lower edge on the screen. What's beyond them
// can't be pressed: the message box or the header is drawn there.
interface Edges {
  top: number;
  bottom: number;
}

const NO_EDGES: Edges = { top: -Infinity, bottom: Infinity };

// under is which of the buttons the pointer is within near pixels of, the room
// they keep from it unless given, up being how far above their places they're
// looked for. Only the part of a button between the edges counts. The buttons
// stand closer together than a finger's room, so it can be near both.
function under(at: readonly Spot[], edges: Edges, up = 0, near = pointer?.clear ?? 0): number[] {
  const p = pointer;
  if (p === null) {
    return [];
  }
  return at.flatMap((s, i) => {
    const top = Math.max(s.top - up, edges.top);
    const bottom = Math.min(s.bottom - up, edges.bottom);
    return top < bottom && p.x >= s.left - near && p.x <= s.right + near && p.y >= top - near && p.y <= bottom + near ? [i] : [];
  });
}

// strays says a click or a tap where the pointer rests could answer a button it
// wasn't on before. On a button it answers that one; beside them, a tap could
// answer any that's near. On the lid it answers none of them.
function strays(now: readonly Spot[], edges: Edges, lid: Spot | null, last: readonly Spot[], lastEdges: Edges, lastLid: Spot | null): boolean {
  if (onLid(lid)) {
    return false;
  }
  const on = under(now, edges, 0, 0);
  const was = onLid(lastLid) ? [] : under(last, lastEdges, 0, 0);
  return (on.length > 0 ? on : under(now, edges)).some((i) => !was.includes(i));
}

function onLid(lid: Spot | null, near = 0): boolean {
  return lid !== null && under([lid], NO_EDGES, 0, near).length > 0;
}

// widened is a button and what's beside it as far as a finger's room.
function widened(s: Spot): Spot {
  return { top: s.top - TOUCH_CLEAR, bottom: s.bottom + TOUCH_CLEAR, left: s.left - TOUCH_CLEAR, right: s.right + TOUCH_CLEAR };
}

// opens says the lid lay over a part of one of the buttons, or beside it, that
// it leaves free now: a tap meant for the lid would go to a button that near.
// Both are asked, since a lid that only got narrower is still beside what it
// uncovered.
function opens(at: readonly Spot[], edges: Edges, was: Spot | null, lid: Spot | null): boolean {
  return uncovers(at, edges, was, lid) || uncovers(at, edges, was && widened(was), lid && widened(lid));
}

function uncovers(at: readonly Spot[], edges: Edges, was: Spot | null, lid: Spot | null): boolean {
  return (
    was !== null &&
    at.some((s) => {
      const part = { top: Math.max(s.top, edges.top, was.top), bottom: Math.min(s.bottom, edges.bottom, was.bottom), left: Math.max(s.left, was.left), right: Math.min(s.right, was.right) };
      const none = part.top >= part.bottom || part.left >= part.right;
      return !none && (lid === null || part.top < lid.top || part.bottom > lid.bottom || part.left < lid.left || part.right > lid.right);
    })
  );
}

function moved(a: readonly Spot[], b: readonly Spot[]): boolean {
  return a.length !== b.length || a.some((s, i) => Math.abs(s.top - (b[i]?.top ?? 0)) >= 1 || Math.abs(s.left - (b[i]?.left ?? 0)) >= 1);
}

// CardPlace holds one card; give it the request's id as its key. controls finds
// the buttons it keeps clear of the pointer, the topmost first: a permission
// card's unless another card says which are its own. The rest below calls them
// the buttons.
//
// When the card appears, or anything but a scroll moves it, and a button would
// then sit under the resting pointer or beside it, it leaves room above the
// card so the buttons start below the pointer, before the page is drawn. So a
// click made without moving the pointer, however late, lands on no button. No
// room is left when the card moves only a little and the pointer is on the same
// button before and after, or was on a button and is now beside that one alone.
// The room stays once the pointer has gone, since closing it would move the
// buttons again.
//
// In a conversation the card stands at the end of a column that shows its end,
// where room above it lowers nothing: the column's edge holds the buttons. When
// they have no place left below the pointer, the room goes under the card
// instead and the column is scrolled by as much, which raises them over the
// pointer. They stay below it when they fit on neither side, so a question
// taller than the column still shows from its start.
//
// A column that grows, as the message box under it shrinks, can uncover a button
// that didn't move. That counts as a move too. So does the button over the
// column's lower edge, as it goes, moves or gets narrower and leaves free a part
// of a button it lay over or stood close beside. When it went by itself from under
// the pointer, room is left as above. After
// a press on it, or the person's own scroll, none is: the card stays where that
// put it, and only takes no press for a while.
//
// For SETTLE_MS after that, or after a scroll that isn't the wheel's moves it,
// the card also takes no press: one already on its
// way, a pointer still moving, or a key that reached a button through Tab. A
// press is judged by when it was made, by the event's own time, so one that
// waited for a slow draw counts as made before it.
//
// arrows is for a card with choices that the arrow keys move between; a
// permission card has none and leaves it off. With it, a scroll that an arrow
// key on a choice made, to bring the next one into view, holds up no further
// arrow key on a choice. It holds up all else: a click, Enter and Space. And an
// arrow key that comes too early is dropped whole, so the choice with the focus
// stays the one that's chosen.
//
// Moves are found by watching the page for changes. The watcher runs after
// the change and the conversation's own scroll that goes with it, and before
// they're drawn. A font that arrives or a window that's resized can move the
// card with no such change, a long text that wraps differently for one, so
// the sizes of the card and of what's around it are watched too, also before
// they're drawn. It looks again once all the fonts are there, for sizes that
// changed and made up for each other, and as each press on the card begins,
// for a move the page hasn't drawn yet.
//
// The cover left where something was pressed (pressCover.tsx) relies on this
// too, with no buttons inside: all it
// gets is that presses are dropped for SETTLE_MS after it appears. It must hold
// no button whose class starts with "permission-", or that button would be
// measured and given room like a card's.
//
// With everyButton, as an ask has it, every button inside is measured in place of
// controls and a press soon after one moved is dropped, but no room is left: an
// ask is one of a list, and a gap in it would move all the others.
interface PlaceProps {
  className?: string;
  controls?: (place: HTMLElement) => HTMLElement[];
  arrows?: boolean;
  everyButton?: boolean;
  children: ReactNode;
}

export function CardPlace({ className, controls = permissionButtons, arrows = false, everyButton = false, children }: PlaceProps) {
  const ref = useRef<HTMLDivElement | null>(null);
  const roomRef = useRef<HTMLDivElement | null>(null);
  const belowRef = useRef<HTMLDivElement | null>(null);
  const inColumn = useContext(InColumn);
  const view = useRef(inColumn);
  view.current = inColumn;
  const find = useRef(controls);
  find.current = everyButton ? allButtons : controls;

  useLayoutEffect(() => {
    const place = ref.current;
    const above = roomRef.current;
    const below = belowRef.current;
    if (place === null || above === null) {
      return;
    }
    // last is where the buttons were when last looked at, and scrolledTo how far
    // the page was scrolled then.
    let last: Spot[] = [];
    let lastEdges = NO_EDGES;
    let lastLid: Spot | null = null;
    let lastDrawn: { byItself: boolean } | undefined;
    let scrolledTo = 0;
    // since is when the card last moved, and arrowsSince the same for arrow
    // keys on a choice, which don't count a scroll that one of them made.
    let since = performance.now();
    let arrowsSince = since;
    let room = 0;
    let roomBelow = 0;
    // marks is what's known of each press on the card that can click, by what
    // made it, a key's name or a pointer's number: whether it's still held, and
    // whether it's early. An early press began before the card had settled, or
    // was under way as it moved, or came from a key that repeats, which was
    // held since before focus got here. The click it makes is dropped, however
    // long it was held and whatever was pressed since. A key that's still held
    // stops being early when a click that may have been its own is dropped, as a
    // script's may be. That matters for a space alone, which clicks as it's let
    // go of and can then answer: Enter and an arrow key have clicked already,
    // and are early again as they repeat. A pointer or a space that was let go
    // of stays known, since its click comes after that, and a click on a
    // choice's label makes a second one, on the choice. It goes as the card next
    // moves, and a space also at the next press on the card. Enter and an arrow
    // key click as they go down, so they go as they're let go of. on is what a
    // pointer last pressed.
    const marks = new Map<string, { held: boolean; early: boolean; on?: Node }>();
    // typed is the key that a click with a number below zero is taken to come
    // from, a script's click too: whichever came last of a space let go of and
    // of Enter or an arrow key gone down. pointed is the pointer that last
    // pressed, and its press empties typed.
    let typed = "";
    let pointed = "";
    // byArrow says the last press was an arrow key on a choice, and arrowed when
    // the last one came that wasn't early. Neither is set without arrows.
    let byArrow = false;
    let arrowed = -Infinity;
    // from is what had the focus before a pointer's press, which moves it. Most
    // keys leave the focus alone, Shift too, and don't change it. It's null once
    // Tab moves the focus, or an arrow key moves it to another choice, and once a
    // key is pressed in the answer field, where the person types. An arrow key
    // that's too early moves nothing, so it doesn't count.
    let from: HTMLElement | null = null;
    // pressed says a pointer still held went down on el or on something in it,
    // so the focus on el is that press's doing. A finger that tapped elsewhere
    // on the card meanwhile has put the focus where the person wants it.
    const pressed = (el: Node) => Array.from(marks.values()).some(({ held, on }) => held && on !== undefined && el.contains(on));
    // remember keeps where the focus is as a press comes that may move it. With
    // another pointer still held on the card, such as a mouse as a finger comes
    // down, the focus may be where that one brought it.
    const remember = () => {
      const at = document.activeElement as HTMLElement | null;
      if (from === null || at === null || !pressed(at)) {
        from = at;
      }
    };
    // settle starts the wait again: the card moved. A press that's under way
    // began on what was there before the move, so the click that ends it is
    // dropped. The focus it brought to the card goes back to the text field or
    // the choice it was in, or else to nothing, so the next key pressed answers
    // nothing.
    // arrowsToo is false for a scroll that an arrow key on a choice made.
    const settle = (arrowsToo = true) => {
      since = performance.now();
      if (arrowsToo) {
        arrowsSince = since;
      }
      for (const [by, mark] of marks) {
        if (mark.held) {
          mark.early = true;
        } else {
          marks.delete(by);
        }
      }
      const on = document.activeElement as HTMLElement | null;
      if (from === null || on === null || on === from || !place.contains(on) || !pressed(on)) {
        return;
      }
      // Moving the focus would end a selection the person is making in the
      // card's words. The focus is then on what holds the words, which takes it
      // from a press but not from Tab, and where no key answers.
      const chosen = on.getAttribute("tabindex") === "-1" ? document.getSelection() : null;
      if (chosen?.type === "Range" && chosen.containsNode(place, true)) {
        return;
      }
      if (from.localName === "textarea" || from.localName === "input") {
        from.focus({ preventScroll: true });
      }
      if (document.activeElement === on) {
        on.blur();
      }
    };

    // The card, what holds it and what stands beside those can move the buttons
    // by changing size. Each is watched from when it's first seen. The tests'
    // DOM has no ResizeObserver of its own.
    const sizes = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(() => check());
    const watched = new WeakSet<Element>();
    const around = () => {
      for (let el = place.parentElement; sizes !== null && el; el = el.parentElement) {
        for (const child of Array.from(el.children)) {
          if (!watched.has(child)) {
            watched.add(child);
            sizes.observe(child);
          }
        }
      }
    };
    const scrolled = () => {
      let sum = 0;
      for (let el = place.parentElement; el; el = el.parentElement) {
        sum += el.scrollTop;
      }
      return sum;
    };

    const edgesNow = (): Edges => {
      const scroller = view.current?.scroller();
      if (scroller === null || scroller === undefined || typeof scroller.getBoundingClientRect !== "function") {
        return NO_EDGES;
      }
      const { top, bottom } = scroller.getBoundingClientRect();
      return { top, bottom };
    };

    const lidNow = (): Spot | null => {
      const lid = view.current?.lid.current;
      if (lid === null || lid === undefined) {
        return null;
      }
      const strip = view.current?.strip() ?? 0;
      const scroller = view.current?.scroller();
      const [whole] = strip === 0 || scroller === null || scroller === undefined ? [] : spots([scroller]);
      return whole === undefined ? (spots([lid])[0] ?? null) : { ...whole, top: whole.bottom - strip };
    };

    // lower leaves room above the card, so the buttons start below the pointer,
    // and takes away what isn't needed.
    const lower = (now: readonly Spot[], edges: Edges) => {
      const p = pointer;
      const top = (now[0]?.top ?? 0) - room;
      // Without any room the buttons may be clear of it.
      const next = p === null || under(now, edges, room).length === 0 ? 0 : p.y + p.clear + 1 - top;
      if (next !== room) {
        room = next;
        above.style.height = `${room}px`;
        // With less room a page near its end gets shorter and is scrolled
        // back, which can leave the buttons where they were. The room to add
        // then moves them by as much, since the page is no longer too short.
        const after = spots(find.current(place));
        if (p !== null && under(after, edges).length > 0) {
          room += p.y + p.clear + 1 - (after[0]?.top ?? 0);
          above.style.height = `${room}px`;
        }
      }
    };

    // clear moves the buttons off the pointer.
    const clear = (edges: Edges) => {
      const p = pointer;
      const scroller = view.current?.scroller();
      const atBox = view.current?.atBox() === true;
      if (below !== null && roomBelow > 0) {
        roomBelow = 0;
        below.style.height = "0px";
      }
      let now = spots(find.current(place));
      if (p === null || below === null || scroller === null || scroller === undefined || edges === NO_EDGES) {
        lower(now, edges);
        return;
      }
      const lowestOf = (at: readonly Spot[]) => Math.max(...at.map((s) => s.bottom));
      const tall = lowestOf(now) - (now[0]?.top ?? 0);
      const fitsBelow = p.y + p.clear + 1 + tall <= edges.bottom;
      const fitsAbove = p.y - p.clear - 1 - tall >= edges.top;
      // Scrolled up, the column stays where it is, and so does the line being read.
      const follows = view.current?.following() === true;
      // At the message box the buttons go up, over the upper edge if need be: room
      // above the card would push the field down as the person types.
      if (!atBox && (fitsBelow || !fitsAbove || !follows || under(now, edges, room).length === 0)) {
        lower(now, edges);
        now = spots(find.current(place));
        if (!follows || under(now, edges).length === 0) {
          return;
        }
      }
      // over is how far the lowest button still has to go up.
      const over = (at: readonly Spot[]) => Math.ceil(lowestOf(at) - (p.y - p.clear - 1));
      roomBelow = over(now);
      below.style.height = `${roomBelow}px`;
      const left = over(spots(find.current(place)));
      if (left > 0) {
        scroller.scrollTop += left;
      }
    };

    const check = () => {
      view.current?.hold();
      around();
      const now = spots(find.current(place));
      const edges = edgesNow();
      scrolledTo = scrolled();
      const resized = edges.top !== lastEdges.top || edges.bottom !== lastEdges.bottom;
      const lid = lidNow();
      const drawn = view.current?.drawn();
      const stray = strays(now, edges, lid, last, lastEdges, lastLid);
      const shifted = moved(now, last) || (resized && stray);
      const opened = opens(now, edges, lastLid, lid);
      // The same thing shown elsewhere is a window that's resized.
      const byItself = drawn === lastDrawn || drawn?.byItself === true;
      // A mouse that rested beside the lid would have pressed nothing there.
      const wasOnLid = onLid(lastLid, pointer?.clear === TOUCH_CLEAR ? TOUCH_CLEAR : 0);
      lastLid = lid;
      lastDrawn = drawn;
      if (!shifted && !opened) {
        lastEdges = edges;
        return;
      }
      settle();
      if (!everyButton && stray && (shifted || (byItself && wasOnLid))) {
        clear(edges);
        lastLid = lidNow();
      }
      last = spots(find.current(place));
      lastEdges = edges;
      scrolledTo = scrolled();
      view.current?.note();
    };
    checks.add(check);
    let wheeled = -Infinity;
    const wheel = (e: Event) => {
      wheeled = e.timeStamp;
    };
    // Tab scrolls the next button into view and PageDown scrolls by a page,
    // wherever the focus is. A trackpad goes on sending wheel events once the
    // fingers are off it, so one that comes after the key doesn't make the
    // scroll the wheel's. A busy page hears of a key late and scrolls later
    // still, so the time counts from when it heard.
    let keyed = -Infinity;
    // Tab moves the focus itself, so where it is from then on isn't a mouse
    // press's doing, even one the card thinks is still under way. With Ctrl, Alt
    // or Meta held it may move nothing.
    const key = (e: KeyboardEvent) => {
      keyed = performance.now();
      if (e.key === "Tab" && !e.ctrlKey && !e.altKey && !e.metaKey) {
        from = null;
      }
    };
    // look is for a time when the page may have been scrolled. The person sees
    // the card move as they turn the wheel. Any other scroll may be theirs too,
    // by the keyboard, or the browser's, making up for something that came or
    // went above: the card then settles again. No scroll changes the room, which
    // would hold the card at the pointer while the person scrolls past it. But
    // it accounts only for as far as it went: what moved the card besides, a font
    // that came as the wheel turned, counts as any other move. A card still in
    // its place hasn't moved, however far the page was scrolled to keep it there.
    const look = () => {
      const by = scrolled() - scrolledTo;
      if (by !== 0) {
        const at = spots(find.current(place));
        const now = performance.now();
        const byWheel = now - wheeled < WHEEL_MS && now - keyed >= WHEEL_MS;
        if (!byWheel && moved(at, last)) {
          settle(now - arrowed >= WHEEL_MS);
        }
        const expected = last.map((s) => ({ ...s, top: s.top - by, bottom: s.bottom - by }));
        last = moved(at, last) && moved(at, expected) ? expected : at;
      }
      check();
    };
    const settling = (e: Event) => e.timeStamp < (byArrow ? arrowsSince : since) + SETTLE_MS;
    const press = (e: Event) => {
      look();
      byArrow = arrows && e.type === "keydown" && (e as KeyboardEvent).key.startsWith("Arrow") && (e.target as HTMLInputElement).type === "radio";
      const early = settling(e) || (e as KeyboardEvent).repeat === true;
      if (byArrow && !early) {
        arrowed = e.timeStamp;
        from = null;
      } else if (byArrow) {
        // An arrow key moves the focus to the next choice and then clicks it.
        // With the click alone dropped, the focus would be on one choice and
        // another one chosen.
        e.preventDefault();
      }
      const by = madeWith(e);
      if (marks.get(" ")?.held === false) {
        marks.delete(" ");
      }
      if (e.type === "pointerdown") {
        pointed = by;
        typed = "";
        remember();
        marks.set(by, { held: true, early, on: e.target as Node });
        return;
      }
      // Typed in a text box, Enter and a space click nothing.
      const typing = (e.target as HTMLElement).localName === "textarea";
      if (typing) {
        from = null;
      }
      if (!byArrow && (typing || (by !== "Enter" && by !== " "))) {
        return;
      }
      if (by !== " ") {
        typed = by;
      }
      marks.set(by, { held: true, early });
    };
    const ended = (e: Event) => {
      const by = madeWith(e);
      const mark = marks.get(by);
      if (mark === undefined) {
        return;
      }
      mark.held = false;
      if (by === " ") {
        typed = by;
      } else if (e.type === "keyup") {
        marks.delete(by);
      }
    };
    // Should the page not hear of a release, the same pointer moving with no
    // button down has been let go of.
    const lifted = (e: PointerEvent) => {
      if (e.buttons === 0) {
        ended(e);
      }
    };
    // A mouse press moves the focus before its click comes, and a tap does so
    // as it ends. One made too early leaves the focus where it was, or the
    // next space the person types would press the button.
    const hold = (e: Event) => {
      if (marks.get(pointed)?.early === true || settling(e)) {
        e.preventDefault();
        return;
      }
      // A mouse's other button pressed while the first is held, maybe slid
      // elsewhere since, moves the focus too, with no pointerdown of its own. So
      // whatever is held now counts as having pressed here.
      const { buttons } = e as MouseEvent;
      if ((buttons & (buttons - 1)) !== 0) {
        remember();
        for (const mark of marks.values()) {
          if (mark.held && mark.on !== undefined) {
            mark.on = e.target as Node;
          }
        }
      }
    };
    // A click says which pointer made it, and one that a key or a script made
    // has a number below zero and is taken to be typed's, or no press's when
    // there's none. One that says nothing, as in Firefox before 129
    // and Safari before 18.2, or names a pointer that didn't press here, may be
    // any press's.
    const click = (e: Event) => {
      const byKey = (e as PointerEvent).pointerId < 0;
      const own = byKey ? typed : madeWith(e);
      const maybe = Array.from(marks).filter(([by]) => by === own || (!byKey && !marks.has(own)));
      if (maybe.some(([, mark]) => mark.early) || settling(e)) {
        e.preventDefault();
        e.stopPropagation();
      } else if (byArrow) {
        // The page hears of a scroll later than of the click, and a change the
        // click makes would be taken for what moved the card.
        look();
      }
      for (const [by, mark] of maybe) {
        // The next click from the same press, as with a second mouse button
        // still down, is a new one. Any other pointer still held stays as early
        // as it was. A key still held doesn't, or one whose release the page
        // never heard would go on dropping clicks that aren't its own.
        if (!mark.held || by === own || !isPointer(by)) {
          mark.early = false;
        }
      }
      byArrow = false;
    };

    const watcher = new MutationObserver(check);
    watcher.observe(document.body, { subtree: true, childList: true, characterData: true, attributes: true });
    // The card's own arrival came before the watcher. Its first check waits
    // as long as the watcher would, for the conversation's scroll.
    let gone = false;
    queueMicrotask(() => {
      if (!gone) {
        check();
      }
    });
    // A document may have no document.fonts, as in most of the page's tests.
    const fonts = document.fonts as FontFaceSet | undefined;
    fonts?.addEventListener("loadingdone", check);
    document.addEventListener("wheel", wheel, { capture: true, passive: true });
    document.addEventListener("keydown", key, true);
    document.addEventListener("scroll", look, true);
    window.addEventListener("resize", check);
    for (const end of ENDS) {
      document.addEventListener(end, ended, true);
    }
    document.addEventListener("pointermove", lifted, true);
    place.addEventListener("pointerdown", press, true);
    place.addEventListener("keydown", press, true);
    place.addEventListener("mousedown", hold, true);
    place.addEventListener("click", click, true);
    return () => {
      gone = true;
      checks.delete(check);
      watcher.disconnect();
      sizes?.disconnect();
      fonts?.removeEventListener("loadingdone", check);
      document.removeEventListener("wheel", wheel, true);
      document.removeEventListener("keydown", key, true);
      document.removeEventListener("scroll", look, true);
      window.removeEventListener("resize", check);
      for (const end of ENDS) {
        document.removeEventListener(end, ended, true);
      }
      document.removeEventListener("pointermove", lifted, true);
      place.removeEventListener("pointerdown", press, true);
      place.removeEventListener("keydown", press, true);
      place.removeEventListener("mousedown", hold, true);
      place.removeEventListener("click", click, true);
    };
  }, [arrows, everyButton]);

  return (
    <div className={className} ref={ref}>
      <div className="card-room" ref={roomRef} />
      {children}
      {inColumn !== null && <div className="card-room-below" ref={belowRef} />}
    </div>
  );
}
