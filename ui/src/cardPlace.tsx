import { createContext, useContext, useEffect, useLayoutEffect, useRef, type ReactNode } from "react";

// A permission card arrives on a timer, above things the person may be about
// to press, and it moves when something above it comes or goes. This file
// keeps its buttons from taking a click or a key press meant for what was
// there before.

// SETTLE_MS is how long a card takes no press after it appears or moves: long
// enough for the person to see it, and longer than a double-click, 500 ms on
// the Mac it was measured on. The page adds next to nothing: in Chrome a card
// was drawn at most 17 ms after the change that brought it, tall or short.
export const SETTLE_MS = 700;

// WHEEL_MS is how long after a turn of the wheel a scroll is still its doing,
// and how long after a key press a scroll may be the key's instead.
const WHEEL_MS = 500;

// CLEAR is the room kept between a resting pointer and the buttons, in
// pixels.
const CLEAR = 8;

// TOUCH_CLEAR is the room kept from where a finger was. Chrome gives a tap that
// lands on no button to one less than 16 pixels away.
const TOUCH_CLEAR = 24;

// ENDS are the events that end a press, wherever on the page they come.
const ENDS = ["pointerup", "pointercancel", "keyup"] as const;

const madeWith = (e: Event) => (e.type.startsWith("key") ? (e as KeyboardEvent).key : "pointer");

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

// CardMoved is told when the card moved or its text opened, some of which
// happens outside the conversation's own commits. The conversation notes its
// reading position again then, or its next refresh would undo the move and
// bring the buttons back under the pointer.
export const CardMoved = createContext<() => void>(() => {});

// Spot is where one of the card's buttons is.
interface Spot {
  top: number;
  bottom: number;
  left: number;
  right: number;
}

// spots measures the answer buttons, Allow once and Deny, or every button;
// none under a DOM that lays nothing out.
function spots(place: HTMLElement, every: boolean): Spot[] {
  return Array.from(place.querySelectorAll("button"))
    .filter((b) => (every || b.className.startsWith("permission-")) && typeof b.getBoundingClientRect === "function")
    .map((b) => {
      const { top, bottom, left, right } = b.getBoundingClientRect();
      return { top, bottom, left, right };
    });
}

// under is which of the buttons the pointer is within near pixels of, the room
// they keep from it unless given, up being how far above their places they're
// looked for. The buttons stand closer together than a finger's room, so it can
// be near both.
function under(at: readonly Spot[], up = 0, near = pointer?.clear ?? 0): number[] {
  const p = pointer;
  if (p === null) {
    return [];
  }
  return at.flatMap((s, i) => (p.x >= s.left - near && p.x <= s.right + near && p.y >= s.top - up - near && p.y <= s.bottom - up + near ? [i] : []));
}

// strays says a click or a tap where the pointer rests could answer a button it
// wasn't on before. On a button it answers that one; beside them, a tap could
// answer any that's near.
function strays(now: readonly Spot[], last: readonly Spot[]): boolean {
  const on = under(now, 0, 0);
  const was = under(last, 0, 0);
  return (on.length > 0 ? on : under(now)).some((i) => !was.includes(i));
}

function moved(a: readonly Spot[], b: readonly Spot[]): boolean {
  return a.length !== b.length || a.some((s, i) => Math.abs(s.top - (b[i]?.top ?? 0)) >= 1 || Math.abs(s.left - (b[i]?.left ?? 0)) >= 1);
}

// CardPlace holds one permission card; give it the request's id as its key.
//
// When the card appears, or a change to the page moves it,
// and a button would then sit under the resting pointer, it leaves room above
// the card so the buttons start below the pointer, before the page is drawn.
// So a click made without moving the pointer, however late, lands on no
// button. No room is left when the card moves only a little and the pointer is
// on the same button before and after. The room stays once the pointer has
// gone, since closing it would move the buttons again.
//
// For SETTLE_MS after that, or after a scroll that isn't the wheel's moves it,
// the card also takes no press: one already on its
// way, a pointer still moving, or a key that reached a button through Tab. A
// press is judged by when it was made, by the event's own time, so one that
// waited for a slow draw counts as made before it.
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
// The Remove prompt's cover relies on this too, with no buttons inside: all it
// gets is that presses are dropped for SETTLE_MS after it appears. It must hold
// no button whose class starts with "permission-", or that button would be
// measured and given room like a card's.
//
// With everyButton, as an ask has it, every button inside is measured and a
// press soon after one moved is dropped, but no room is left: an ask is one of
// a list, and a gap in it would move all the others.
export function CardPlace({ className, everyButton = false, children }: { className?: string; everyButton?: boolean; children: ReactNode }) {
  const ref = useRef<HTMLDivElement | null>(null);
  const roomRef = useRef<HTMLDivElement | null>(null);
  const cardMoved = useContext(CardMoved);
  const told = useRef(cardMoved);
  told.current = cardMoved;

  useLayoutEffect(() => {
    const place = ref.current;
    const above = roomRef.current;
    if (place === null || above === null) {
      return;
    }
    // last is where the buttons were when last looked at, and scrolledTo how far
    // the page was scrolled then.
    let last: Spot[] = [];
    let scrolledTo = 0;
    let since = performance.now();
    let room = 0;
    // early says the last press on the card began before it had settled, so
    // the click that ends it is dropped however long it was held. So is one
    // from a key that repeats: it was held since before focus got here.
    let early = false;
    // pressing is what a press on the card was made with, a key's name or
    // "pointer", until that's let go; another key let go of doesn't end it. from
    // is what had the focus before a pointer's press, which moves it; a key's
    // doesn't.
    let pressing: string | null = null;
    let from: HTMLElement | null = null;
    // settle starts the wait again: the card moved. A press that's under way
    // began on what was there before the move, so the click that ends it is
    // dropped. The focus it brought to the card goes back to the text field it
    // was in, or else to nothing, so the next key pressed answers nothing.
    const settle = () => {
      since = performance.now();
      if (pressing === null) {
        return;
      }
      early = true;
      const on = document.activeElement as HTMLElement | null;
      if (from === null || on === null || on === from || !place.contains(on)) {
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

    const check = () => {
      around();
      const now = spots(place, everyButton);
      scrolledTo = scrolled();
      if (!moved(now, last)) {
        return;
      }
      settle();
      if (!everyButton && strays(now, last)) {
        const p = pointer;
        const top = (now[0]?.top ?? 0) - room;
        // Without any room the buttons may be clear of it.
        const next = p === null || under(now, room).length === 0 ? 0 : p.y + p.clear + 1 - top;
        if (next !== room) {
          room = next;
          above.style.height = `${room}px`;
          // With less room a page near its end gets shorter and is scrolled
          // back, which can leave the buttons where they were. The room to add
          // then moves them by as much, since the page is no longer too short.
          const after = spots(place, everyButton);
          if (p !== null && under(after).length > 0) {
            room += p.y + p.clear + 1 - (after[0]?.top ?? 0);
            above.style.height = `${room}px`;
          }
        }
      }
      last = spots(place, everyButton);
      scrolledTo = scrolled();
      told.current();
    };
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
    const key = () => {
      keyed = performance.now();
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
        const at = spots(place, everyButton);
        const now = performance.now();
        const byWheel = now - wheeled < WHEEL_MS && now - keyed >= WHEEL_MS;
        if (!byWheel && moved(at, last)) {
          settle();
        }
        const expected = last.map((s) => ({ ...s, top: s.top - by, bottom: s.bottom - by }));
        last = moved(at, last) && moved(at, expected) ? expected : at;
      }
      check();
    };
    const settling = (e: Event) => e.timeStamp < since + SETTLE_MS;
    const press = (e: Event) => {
      look();
      early = settling(e) || (e as KeyboardEvent).repeat === true;
      pressing = madeWith(e);
      from = e.type === "pointerdown" ? (document.activeElement as HTMLElement | null) : null;
    };
    const ended = (e: Event) => {
      if (pressing === madeWith(e)) {
        pressing = null;
      }
    };
    // A mouse press moves the focus before its click comes, and a tap does so
    // as it ends. One made too early leaves the focus where it was, or the
    // next space the person types would press the button.
    const hold = (e: Event) => {
      if (early || settling(e)) {
        e.preventDefault();
      }
    };
    const click = (e: Event) => {
      if (early || settling(e)) {
        e.preventDefault();
        e.stopPropagation();
      }
      early = false;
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
    place.addEventListener("pointerdown", press, true);
    place.addEventListener("keydown", press, true);
    place.addEventListener("mousedown", hold, true);
    place.addEventListener("click", click, true);
    return () => {
      gone = true;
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
      place.removeEventListener("pointerdown", press, true);
      place.removeEventListener("keydown", press, true);
      place.removeEventListener("mousedown", hold, true);
      place.removeEventListener("click", click, true);
    };
  }, [everyButton]);

  return (
    <div className={className} ref={ref}>
      <div className="card-room" ref={roomRef} />
      {children}
    </div>
  );
}
