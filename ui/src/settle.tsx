import { useEffect } from "react";
import { SETTLE_MS } from "./cardPlace";
import { pressed } from "./keys";

// A row of the session list, or an entry of another list, can move under a
// resting pointer: a session starts or ends, the setup band comes, the page
// scrolls. This guard keeps a press meant for what was there before from
// opening what's there now. The buttons that send, decline, withdraw and copy are under
// it too, and so is a link that comes where a button under a waiting message was.
// The cards have a guard of their own, CardPlace,
// which also makes room for them; rows never move to make room.

// SETTLES is the attribute that puts a button under the guard. Its value says
// what the button is for, such as "row:" and a session's id. A button that
// comes back with the same value in the same place hasn't moved.
const SETTLES = "data-settles";

// settles gives the attribute for a button that does what key says. What stands before
// key's first colon can change how the guard treats the button: see AT_ONCE, COPY,
// ARROW and WAITING.
export function settles(key: string): { "data-settles": string } {
  return { [SETTLES]: key };
}

// SCROLLED_MS is how long after a turn of the wheel, a drag or a key that
// scrolls, a scroll is still the person's doing.
const SCROLLED_MS = 500;

// SCROLL_KEYS scroll the page or bring the next button into view. Typed in a
// text field they move the caret instead, all but Tab.
const SCROLL_KEYS = new Set(["ArrowUp", "ArrowDown", "PageUp", "PageDown", "Home", "End", "Tab", " "]);
const TEXT_FIELDS = new Set(["input", "textarea"]);

// LET_GO_MS is how long after a press is let go of its click may still come.
const LET_GO_MS = 1000;

// Place is where a button is on the screen, and how far everything around it was
// scrolled then. A guarded button's is kept wherever it is, and any other's while
// it's in view, but of the messages' Copy buttons only those in view.
interface Place {
  top: number;
  bottom: number;
  left: number;
  right: number;
  down: number;
  across: number;
  // room is how far everything around it can be scrolled.
  room: number;
  // covered says that nobody could press it, as under the list laid over a
  // narrow window.
  covered: boolean;
}

type Around = Pick<Place, "down" | "across" | "room" | "covered">;

// summing gives a function that adds up what's scrolled around an element, and
// asks each element once.
function summing(): (el: Element | null) => Around {
  const seen = new Map<Element, Around>();
  const around = (el: Element | null): Around => {
    if (el === null) {
      return { down: 0, across: 0, room: 0, covered: false };
    }
    let sum = seen.get(el);
    if (sum === undefined) {
      const outer = around(el.parentElement ?? null);
      sum = {
        down: outer.down + el.scrollTop,
        across: outer.across + el.scrollLeft,
        room: outer.room + el.scrollHeight - el.clientHeight,
        covered: outer.covered || el.hasAttribute("inert"),
      };
      seen.set(el, sum);
    }
    return sum;
  };
  return around;
}

const differ = (a: number, b: number) => Math.abs(a - b) >= 1;

const overlap = (a: Place, b: Place) =>
  Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top) >= 1 && Math.min(a.right, b.right) - Math.max(a.left, b.left) >= 1;

const inside = (place: Place, { x, y }: { x: number; y: number }) => x >= place.left && x < place.right && y >= place.top && y < place.bottom;

// BESIDE is how near a click a button may arrive and still wait: a double-click's
// second click can be a little off, and the arrow can move under it before then.
// It's the arrow's size.
const BESIDE = 32;
const beside = ({ top, bottom, left, right, ...rest }: Place): Place => ({ ...rest, top: top - BESIDE, bottom: bottom + BESIDE, left: left - BESIDE, right: right + BESIDE });

// onEdge says whether something is the list's edge, which the person drags or
// moves with a key.
const onEdge = (target: EventTarget | null) => (target as Partial<Element> | null)?.getAttribute?.("role") === "separator";

// AT_ONCE are the buttons that take a press as soon as they arrive, but for one
// that arrives where another button was at the last look or just before: a
// list's rows, a branch's toggles, Overview's entries, the workspaces' lines, and
// the agents' rows with the way back to them. Any other button waits wherever it
// arrives, unless the person's own click or key brings it away from the pointer,
// or they scroll to it, if it's a message's Copy.
const AT_ONCE = /^(row|toggle|overview|workspace|agent):/;

// COPY are the messages' Copy buttons, one under each message.
const COPY = /^message:/;
const isCopy = (name: Name) => typeof name === "string" && COPY.test(name);

// ARROW is the message box's arrow, which sends.
const ARROW = /^arrow:/;

// WAITING are the buttons under a message that waits (HeldView). What comes in their
// place can be a link in a message, which a double-click's second click would open.
const WAITING = /^(held|withdraw):/;

// Name tells a button from the others: what it's for when it's guarded, and
// the button itself when it isn't.
type Name = string | Element;

// useSettle guards every button that `settles` marks, wherever on the page it
// is. App calls it once.
//
// After each change to the page, before it's drawn, and after each scroll and
// resize, it looks at where the buttons are. A guarded one that moved on the
// screen, or that arrived, takes no press for SETTLE_MS: no click, Enter or
// Space. A press is judged by when it began, so one already on its way as the
// button moved, or held since before, is dropped too.
//
// A row, a toggle or an entry that arrives waits only where another button,
// guarded or not, stood until less than SETTLE_MS ago, or stood already and
// stays, as a row does under a toggle that comes to it. A press there may be
// meant for that one. So the first list takes a press at once, but not the
// second click of a double-click on a button that stood in its place. Only
// buttons count, no link or text field, and none under the list laid over a
// narrow window, where nobody could press it. A message's Copy doesn't count
// either, so a row that comes where a Copy just was takes a press at once.
//
// A message's Copy is guarded, but there is one for each message, and measuring
// them all would make every scroll dearer as a conversation grows. Those in the
// conversation stand one under the other in the page's order, and so do those in
// the pane beside it, as with an agent open there. So in each of these two columns
// the first in view is found by halving, and only those in view are measured.
// Halving would go wrong with one in a closed or hidden part of its column, or
// with two of them side by side in one.
//
// A Copy the person scrolled into view takes a press at once.
//
// The message box's arrow waits only when it arrives, as with a session just
// opened, whose draft a double-click would send. When it moves, as with a window
// that gets another size, a send that did nothing would be worse, so a move never
// holds it. Nor is a key or a screen reader held back from it, and a
// press that is held back leaves the focus where it was.
//
// A guarded button is measured at every look, in view or out of it. Any other
// only while it's in view, which the browser tells through an
// IntersectionObserver. Once rows open something, a long conversation has
// hundreds of buttons, and measuring 1,000 of them made every scroll dear. The
// browser tells it once a frame is drawn, so a button counts as out of view until
// the frame after it came in.
//
// A guarded button that stays where it is can still take over another's place:
// it gets wider or taller over it, or what lay over it goes, as a branch's arrow
// does with the last session under it. Then only that place on it takes no press
// by pointer, until SETTLE_MS after the other one went. The rest of it does, and
// so do a key and a screen reader.
//
// A link takes no click by pointer where a button under a waiting message stood until
// less than SETTLE_MS before, unless the person scrolled that button away. No other
// button holds a link back, and a key and a screen reader open it as always.
//
// Two moves don't count. One is the person's own scrolling, which they watch,
// but not what the browser scrolls back when a list got shorter. The other is
// what they did at once themselves: with a press, as in folding a branch, but for
// a button that a click brought under the pointer, or one not in AT_ONCE that
// it brought just beside it, which a double-click could hit; with Esc or one of
// the keys in keys.ts; by emptying the search; or by moving the list's edge. All
// of these but a press by pointer also end the wait of a button they move, since
// it was for the place the button has now left. One they don't move goes on
// waiting.
export function useSettle(): void {
  useEffect(() => {
    let last = new Map<Name, Place>();
    // left is where buttons were until they moved or went, when that was, and
    // whether the person scrolled them away.
    let left: { name: Name; place: Place; at: number; scrolled: boolean }[] = [];
    // parts are the places of others that a button took over where it stands, and
    // when each of those went.
    let parts: { key: string; place: Place; at: number }[] = [];
    // since is when each button last moved or arrived.
    const since = new Map<string, number>();
    let scrolledAt = -Infinity;
    // began is the press under way or just let go of: when it began and ended,
    // and whether a key made it.
    let began: { at: number; ended?: number; byKey: boolean } | null = null;
    // own is set while the page is changed by a press it let through, and says
    // where that was; a key's press has no place.
    let own: { x: number; y: number } | "key" | null = null;
    let clear: ReturnType<typeof setTimeout> | undefined;
    // copied are the messages' Copy buttons there were at the last look, in view
    // or not.
    let copied = new Set<string>();
    // held is what the pointer is pressed on.
    let held: EventTarget | null = null;

    // away are the buttons without the guard that are out of view, and known those
    // the browser was asked about. A new one is measured until it has answered.
    const away = new Set<Element>();
    const known = new Set<Element>();
    // One that comes into view is noted where the browser saw it, since it may go
    // again, with a guarded one in its place, before the next look. One that goes
    // out of view is dropped from the last look without counting as gone: scrolled
    // out of its column it can lie behind another button, and nobody could press it
    // there. The places that a look saw it leave are in left already. A browser
    // without the observer, as the tests' DOM is, has them all measured.
    const views =
      typeof IntersectionObserver === "undefined"
        ? undefined
        : new IntersectionObserver((entries) => {
            const around = summing();
            for (const { target, isIntersecting, boundingClientRect } of entries) {
              if (!known.has(target)) {
                continue;
              }
              if (!isIntersecting) {
                away.add(target);
                last.delete(target);
              } else if (away.delete(target) && !last.has(target)) {
                const { top, bottom, left, right } = boundingClientRect;
                last.set(target, { top, bottom, left, right, ...around(target.parentElement ?? null) });
              }
            }
          });

    // changed looks again after a change to the page, and stops watching the
    // buttons that left it, so none is kept alive.
    const changed = () => {
      for (const button of known) {
        if (!document.body.contains(button)) {
          known.delete(button);
          away.delete(button);
          views?.unobserve(button);
        }
      }
      look();
    };

    // places finds the buttons that are laid out. The tests' DOM lays
    // nothing out, unless a test gives it a layout.
    const places = () => {
      const found = new Map<Name, Place>();
      const around = summing();
      const add = (name: Name, button: Element, { top, bottom, left, right }: DOMRect) => {
        if (bottom > top) {
          found.set(name, { top, bottom, left, right, ...around(button.parentElement ?? null) });
        }
      };
      const copies = new Set<string>();
      // columns are the Copy buttons by the pane's body they're in, null being the
      // conversation's.
      const columns = new Map<Element | null, [string, Element][]>();
      for (const button of Array.from(document.querySelectorAll("button"))) {
        if (typeof button.getBoundingClientRect !== "function") {
          continue;
        }
        const name = button.getAttribute(SETTLES);
        if (name !== null && isCopy(name)) {
          copies.add(name);
          const column = button.closest(".pane-body");
          const above = columns.get(column);
          if (above === undefined) {
            columns.set(column, [[name, button]]);
          } else {
            above.push([name, button]);
          }
        } else {
          if (views !== undefined && name === null) {
            if (!known.has(button)) {
              known.add(button);
              views.observe(button);
            }
            if (away.has(button)) {
              continue;
            }
          }
          add(name ?? button, button, button.getBoundingClientRect());
        }
      }
      for (const all of columns.values()) {
        let first = 0;
        for (let end = all.length; first < end; ) {
          const middle = (first + end) >> 1;
          if ((all[middle] as [string, Element])[1].getBoundingClientRect().bottom <= 0) {
            first = middle + 1;
          } else {
            end = middle;
          }
        }
        for (const [name, button] of all.slice(first)) {
          const rect = button.getBoundingClientRect();
          if (rect.top >= window.innerHeight) {
            break;
          }
          add(name, button, rect);
        }
      }
      return { found, copies };
    };

    const look = () => {
      const now = performance.now();
      const { found: at, copies } = places();
      const byPerson = now - scrolledAt < SCROLLED_MS;
      // scrolled says that a button moved with the person's own scrolling, and not
      // as the browser scrolled back what got shorter.
      const scrolled = (was: Place, is: Place) =>
        byPerson && is.room > was.room - 1 && !differ(is.top - was.top, was.down - is.down) && !differ(is.left - was.left, was.across - is.across);
      left = left.filter((gone) => now - gone.at < SETTLE_MS);
      parts = parts.filter((part) => now - part.at < SETTLE_MS);
      for (const [name, place] of last) {
        if (isCopy(name)) {
          continue;
        }
        const is = at.get(name);
        if (is === undefined || differ(is.top, place.top) || differ(is.bottom, place.bottom) || differ(is.left, place.left) || differ(is.right, place.right)) {
          left.push({ name, place, at: now, scrolled: is !== undefined && scrolled(place, is) });
        }
      }
      // The last look's buttons count too, those that stay among them, but not
      // this look's: a toggle that comes with its row lies over it from the start.
      const stood = [...left, ...Array.from(last, ([name, place]) => ({ name, place })).filter(({ name }) => !isCopy(name))];
      const taken = (key: string, place: Place) => stood.some((other) => other.name !== key && !other.place.covered && overlap(other.place, place));
      for (const [key, place] of at) {
        if (typeof key !== "string") {
          continue;
        }
        const was = last.get(key);
        // What goes sideways while the person drags the list's edge is theirs.
        const by = own ?? (was !== undefined && !differ(place.top, was.top) && onEdge(held) ? "key" : null);
        if (was !== undefined) {
          const down = place.top - was.top;
          const across = place.left - was.left;
          if (!differ(down, 0) && !differ(across, 0)) {
            const reached = left.filter(
              (gone) => gone.name !== key && !gone.place.covered && overlap(gone.place, place) && (!overlap(gone.place, was) || (gone.at === now && !at.has(gone.name))),
            );
            for (const gone of reached) {
              if (by === null || (by !== "key" && inside(gone.place, by))) {
                parts.push({ key, place: gone.place, at: gone.at });
              }
            }
            continue;
          }
          if (ARROW.test(key)) {
            continue;
          }
          if (scrolled(was, place)) {
            continue;
          }
        } else if (AT_ONCE.test(key) ? !taken(key, place) : byPerson && copied.has(key)) {
          continue;
        } else if (!AT_ONCE.test(key) && by !== null && by !== "key" && inside(beside(place), by)) {
          since.set(key, now);
          continue;
        }
        if (by !== null && (by === "key" || !inside(place, by))) {
          if (by === "key") {
            since.delete(key);
          }
          continue;
        }
        since.set(key, now);
      }
      for (const key of since.keys()) {
        if (!at.has(key)) {
          since.delete(key);
        }
      }
      last = at;
      copied = copies;
    };

    const wheel = (e: Event) => {
      scrolledAt = e.timeStamp;
    };
    // The page hears of a scroll after it happened, and what drags it may be
    // held for longer than SCROLLED_MS. A finger that scrolls sends touchmove
    // alone: the browser has ended its pointer events.
    const drag = (e: PointerEvent) => {
      if (e.buttons > 0) {
        scrolledAt = e.timeStamp;
      }
    };
    // A scrollbar's thumb sends nothing while it's dragged but the scrolls of
    // what it was pressed on.
    const scroll = (e: Event) => {
      if (held !== null && e.target === held) {
        scrolledAt = e.timeStamp;
      }
      look();
    };
    // mine takes what happens to the page now for the person's own doing.
    const mine = (how: { x: number; y: number } | "key") => {
      own = how;
      clearTimeout(clear);
      clear = setTimeout(() => {
        own = null;
      }, 0);
    };
    // Emptying a field, however it's done, brings back what the search left out.
    const emptied = (e: Event) => {
      if ((e.target as Partial<HTMLInputElement> | null)?.value?.trim() === "") {
        mine("key");
      }
    };
    const press = (e: Event) => {
      if (e.type === "pointerdown") {
        held = e.target;
      }
      const key = e.type === "keydown" ? (e as KeyboardEvent).key : undefined;
      const typed = TEXT_FIELDS.has((e.target as Element | null)?.localName ?? "") && key !== "Tab";
      if (key !== undefined && SCROLL_KEYS.has(key) && !typed) {
        scrolledAt = e.timeStamp;
      }
      // So do the keys that open the list or move its edge.
      if (key === "Escape" || (key !== undefined && (onEdge(e.target) || /^[BK]$/.test(pressed(e as KeyboardEvent) ?? "")))) {
        mine("key");
      }
      if (key === undefined || key === "Enter" || key === " ") {
        // A key that repeats has been held since its first press.
        if ((e as KeyboardEvent).repeat !== true || began === null) {
          began = { at: e.timeStamp, byKey: key !== undefined };
        }
      }
    };
    const ended = (e: Event) => {
      if (e.type !== "keyup") {
        if (onEdge(held)) {
          mine("key");
        }
        held = null;
      }
      if (began !== null && began.byKey === (e.type === "keyup")) {
        began.ended = e.timeStamp;
      }
    };
    // judge says whether a click, or the pointer going down for one, is dropped,
    // and what made it: null for a script's, such as a screen reader's.
    const judge = (e: MouseEvent) => {
      const made = began !== null && (began.ended === undefined || e.timeStamp - began.ended < LET_GO_MS) ? began : null;
      const at = made === null ? e.timeStamp : Math.min(made.at, e.timeStamp);
      let el = e.target as Element | null;
      while (el !== null && el.localName !== "button" && el.localName !== "a") {
        el = el.parentNode as Element | null;
      }
      const key = el === null ? null : el.getAttribute(SETTLES);
      // A key and a screen reader press the button, not a place on it.
      const byPointer = made !== null && !made.byKey;
      const point = { x: e.clientX, y: e.clientY };
      if (el?.localName === "a") {
        const meant = left.some(({ name, place, at: went, scrolled }) => typeof name === "string" && WAITING.test(name) && !scrolled && at < went + SETTLE_MS && inside(place, point));
        return { made, key: null, dropped: byPointer && meant };
      }
      const onPart = byPointer && parts.some((part) => part.key === key && at < part.at + SETTLE_MS && inside(part.place, point));
      const waits = key !== null && (byPointer || !ARROW.test(key)) && at < (since.get(key) ?? -Infinity) + SETTLE_MS;
      return { made, key, dropped: key !== null && (onPart || waits) };
    };
    // A press on the arrow would take the focus from where the person types.
    const down = (e: MouseEvent) => {
      const { key, dropped } = judge(e);
      if (dropped && key !== null && ARROW.test(key)) {
        e.preventDefault();
      }
    };
    const click = (e: MouseEvent) => {
      const { made, dropped } = judge(e);
      if (dropped) {
        e.preventDefault();
        e.stopPropagation();
        return;
      }
      mine(made === null || made.byKey ? "key" : { x: e.clientX, y: e.clientY });
    };

    look();
    const watcher = new MutationObserver(changed);
    watcher.observe(document.body, { subtree: true, childList: true, characterData: true, attributes: true });
    // A document may have no document.fonts, as in most of the page's tests.
    const fonts = document.fonts as FontFaceSet | undefined;
    fonts?.addEventListener("loadingdone", look);
    window.addEventListener("resize", look);
    document.addEventListener("scroll", scroll, true);
    document.addEventListener("wheel", wheel, { capture: true, passive: true });
    document.addEventListener("touchmove", wheel, { capture: true, passive: true });
    document.addEventListener("pointermove", drag, true);
    document.addEventListener("pointerdown", press, true);
    document.addEventListener("keydown", press, true);
    document.addEventListener("input", emptied, true);
    document.addEventListener("pointerup", ended, true);
    document.addEventListener("pointercancel", ended, true);
    document.addEventListener("keyup", ended, true);
    document.addEventListener("mousedown", down, true);
    document.addEventListener("click", click, true);
    return () => {
      clearTimeout(clear);
      watcher.disconnect();
      views?.disconnect();
      fonts?.removeEventListener("loadingdone", look);
      window.removeEventListener("resize", look);
      document.removeEventListener("scroll", scroll, true);
      document.removeEventListener("wheel", wheel, true);
      document.removeEventListener("touchmove", wheel, true);
      document.removeEventListener("pointermove", drag, true);
      document.removeEventListener("pointerdown", press, true);
      document.removeEventListener("keydown", press, true);
      document.removeEventListener("input", emptied, true);
      document.removeEventListener("pointerup", ended, true);
      document.removeEventListener("pointercancel", ended, true);
      document.removeEventListener("keyup", ended, true);
      document.removeEventListener("mousedown", down, true);
      document.removeEventListener("click", click, true);
    };
  }, []);
}
