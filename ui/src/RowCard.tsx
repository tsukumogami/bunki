import { useCallback, useEffect, useLayoutEffect, useRef, useState, type FocusEvent, type PointerEvent, type ReactNode, type RefObject } from "react";
import { createPortal } from "react-dom";
import { SETTLE_MS } from "./cardPlace";
import { Mark, markWord, type WaitMarkValue } from "./Mark";
import type { TaskEntry } from "./types";

// The card beside a session's row says what the row has no room for. It opens
// under a resting pointer and with the keyboard's focus, and lies over whatever
// is there without moving it.

// REST_MS is how long the pointer rests on a row before its card opens.
export const REST_MS = 500;

// The card's width, as in styles.css, and the room it keeps: from its row, over
// the row's top, from the window's sides and from its lower edge.
const WIDTH = 260;
const BESIDE = 10;
const RISE = 6;
const EDGE = 8;
const FOOT = 12;
const NEXT = 4;

interface Box {
  left: number;
  top: number;
  right: number;
  bottom: number;
}

// cardPlace is where a card height pixels high goes for a row: beside it, its top
// a little over the row's. Where the window has no room there, as with the list
// laid over the main area, it goes under the row, or over it, at the window's
// right side: never on the row itself, which the pointer is on.
export function cardPlace(row: Box, height: number, window: { width: number; height: number }): { left: number; top: number } {
  const lowest = Math.max(EDGE, window.height - height - FOOT);
  const beside = row.right + BESIDE;
  if (beside + WIDTH + EDGE <= window.width) {
    return { left: beside, top: Math.max(EDGE, Math.min(row.top - RISE, lowest)) };
  }
  const left = Math.max(EDGE, window.width - WIDTH - EDGE);
  const under = row.bottom + NEXT;
  return { left, top: under <= lowest ? under : Math.max(EDGE, row.top - NEXT - height) };
}

// The events of a press by pointer. A click that a key made is none.
const PRESSES = ["pointerdown", "mousedown", "click", "dblclick", "auxclick", "contextmenu"] as const;
// The events that say where the pointer is.
const POINTER = ["pointerover", "pointermove", "pointerdown", "pointerup", "pointercancel"] as const;
// Keys that press nothing by themselves. Tab takes the focus along, and with it
// a card that the focus opened.
const NO_PRESS = new Set(["Shift", "Control", "Alt", "Meta", "Tab", "Escape"]);

const holds = (box: Box, x: number, y: number) => x >= box.left && x < box.right && y >= box.top && y < box.bottom;

// Open is the row whose card is there, and what opened it: it goes when that one
// leaves the row.
interface Open {
  id: string;
  by: "pointer" | "focus";
}

export interface RowCards {
  // open is the session whose card is there.
  open: string | null;
  // on gives a row's button what opens and closes its card.
  on: (id: string) => {
    onPointerEnter: (event: PointerEvent) => void;
    onPointerLeave: () => void;
    onFocus: (event: FocusEvent) => void;
    onBlur: () => void;
  };
  // gone is called when the open row is no longer drawn, or out of sight.
  gone: (id: string) => void;
  // left is called with the place a card just left, whole or in part.
  left: (box: Box) => void;
  // row goes on the open row's button, and card on the card's element.
  row: RefObject<HTMLButtonElement | null>;
  card: RefObject<HTMLDivElement | null>;
}

// useRowCards holds which row's card is there, one at most, and guards the place
// it covered. The clear layer of Frame.tsx can't do that here: it takes the
// wheel too, and a card comes and goes all the time as the pointer moves over the
// list. So for SETTLE_MS after a card went, moved or got smaller under the
// pointer, or was pressed, a press by pointer in that place is stopped before
// anything on the page has it. A card that went because the pointer left its row
// guards nothing, wherever the pointer lands: nobody was aiming at the card.
export function useRowCards(): RowCards {
  const [open, setOpen] = useState<Open | null>(null);
  const shown = useRef<Open | null>(null);
  const rest = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const row = useRef<HTMLButtonElement>(null);
  const card = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    // A row that went while the pointer rested on it has no card to open.
    const drawn = card.current === null ? null : open;
    shown.current = drawn;
    leaving.current = false;
    setOpen(drawn);
  }, [open]);
  const covered = useRef<{ box: Box; until: number }[]>([]);
  // pointer is where the pointer is, and leaving says that it left the row whose
  // card is still drawn.
  const pointer = useRef<{ x: number; y: number } | null>(null);
  const leaving = useRef(false);

  const close = useCallback(() => {
    clearTimeout(rest.current);
    setOpen(null);
  }, []);

  useEffect(() => {
    // dropped says that the press under way began where it counts for nothing,
    // so its click does too, however late it comes.
    let dropped = false;
    const inCovered = (event: MouseEvent) => covered.current.some((c) => event.timeStamp < c.until && holds(c.box, event.clientX, event.clientY));
    const onPress = (event: MouseEvent) => {
      if (event.type === "click" && event.detail === 0) {
        return;
      }
      if (event.type === "pointerdown") {
        const onCard = card.current?.contains(event.target as Node) === true;
        dropped = onCard || inCovered(event);
        close();
      }
      if (dropped || inCovered(event)) {
        event.preventDefault();
        event.stopPropagation();
      }
      if (event.type === "click") {
        dropped = false;
      }
    };
    // Escape closes the card and nothing else, and goes on doing nothing while
    // it's held down. The list is inside the frame, so this listener is there
    // first and is asked before the frame's own.
    let held = false;
    const onKey = (event: KeyboardEvent) => {
      if (!NO_PRESS.has(event.key)) {
        close();
      }
      if (event.key !== "Escape") {
        return;
      }
      if (!event.repeat) {
        held = !event.defaultPrevented && !event.isComposing && shown.current !== null;
        if (held) {
          close();
        }
      }
      if (held) {
        event.preventDefault();
      }
    };
    // A press moves it too, before onPress closes the card. A finger let go of is
    // nowhere.
    const onPointer = (event: globalThis.PointerEvent) => {
      const lifted = event.pointerType === "touch" && (event.type === "pointerup" || event.type === "pointercancel");
      pointer.current = lifted ? null : { x: event.clientX, y: event.clientY };
    };
    for (const type of POINTER) {
      document.addEventListener(type, onPointer, true);
    }
    for (const type of PRESSES) {
      document.addEventListener(type, onPress as EventListener, true);
    }
    document.addEventListener("keydown", onKey, true);
    return () => {
      clearTimeout(rest.current);
      for (const type of POINTER) {
        document.removeEventListener(type, onPointer, true);
      }
      for (const type of PRESSES) {
        document.removeEventListener(type, onPress as EventListener, true);
      }
      document.removeEventListener("keydown", onKey, true);
    };
  }, [close]);

  // leave takes away what how opened on the row, and leaves a card the other
  // one opened.
  const leave = (id: string, how: Open["by"]) => setOpen((was) => (was?.id === id && was.by === how ? null : was));
  return {
    open: open?.id ?? null,
    on: (id) => ({
      // A finger rests on nothing.
      onPointerEnter: (event) => {
        clearTimeout(rest.current);
        if (event.pointerType !== "touch") {
          rest.current = setTimeout(() => setOpen({ id, by: "pointer" }), REST_MS);
        }
      },
      onPointerLeave: () => {
        clearTimeout(rest.current);
        if (shown.current?.id === id && shown.current.by === "pointer") {
          leaving.current = true;
        }
        leave(id, "pointer");
      },
      onFocus: (event) => {
        if (event.currentTarget.matches(":focus-visible")) {
          clearTimeout(rest.current);
          setOpen({ id, by: "focus" });
        }
      },
      onBlur: () => leave(id, "focus"),
    }),
    gone: useCallback((id: string) => setOpen((was) => (was?.id === id ? null : was)), []),
    left: useCallback((box: Box) => {
      if (leaving.current || pointer.current === null || !holds(box, pointer.current.x, pointer.current.y)) {
        return;
      }
      const now = performance.now();
      covered.current = [...covered.current.filter((c) => now < c.until), { box, until: now + SETTLE_MS }];
    }, []),
    row,
    card,
  };
}

// RowCard is the card of one row, drawn outside the list, which would cut it
// off. The row's button has the same sentences as its description, with the
// times in full, so a screen reader hears them once and the card is hidden from
// it.
export function RowCard({ id, cards, children }: { id: string; cards: RowCards; children: ReactNode }) {
  const { row, card, gone, left } = cards;
  // at is the place the card has on the screen.
  const at = useRef<Box | null>(null);
  const put = useCallback(() => {
    const el = card.current;
    if (el === null || row.current === null) {
      return;
    }
    const { width, height } = el.getBoundingClientRect();
    const to = cardPlace(row.current.getBoundingClientRect(), height, { width: window.innerWidth, height: window.innerHeight });
    // The page's CSP takes no style attribute, so the place is set here, before
    // the browser draws.
    el.style.left = `${to.left}px`;
    el.style.top = `${to.top}px`;
    const now = { ...to, right: to.left + width, bottom: to.top + height };
    const was = at.current;
    at.current = now;
    if (was !== null && (was.left < now.left || was.top < now.top || was.right > now.right || was.bottom > now.bottom)) {
      left(was);
    }
  }, [card, left, row]);
  // Any draw may have moved the row or changed what the card says.
  useLayoutEffect(put);
  useLayoutEffect(
    () => () => {
      if (at.current !== null) {
        left(at.current);
      }
      gone(id);
    },
    [gone, left, id],
  );
  // A row scrolled out of the list's sight takes its card along.
  useEffect(() => {
    const onScroll = () => {
      const button = row.current;
      const list = button?.closest(".rail-scroll");
      if (button !== null && list !== null && list !== undefined) {
        const [a, b] = [button.getBoundingClientRect(), list.getBoundingClientRect()];
        if (a.bottom <= b.top || a.top >= b.bottom) {
          gone(id);
          return;
        }
      }
      put();
    };
    document.addEventListener("scroll", onScroll, true);
    window.addEventListener("resize", put);
    return () => {
      document.removeEventListener("scroll", onScroll, true);
      window.removeEventListener("resize", put);
    };
  }, [gone, id, put, row]);
  return createPortal(
    <div className="row-card" ref={card} aria-hidden="true">
      {children}
    </div>,
    document.body,
  );
}

// RowCardText is what stands in the card: the whole name, the state's shape and
// word, and the sentences.
export function RowCardText({ task, lost, wait, sentences }: { task: TaskEntry; lost: boolean; wait: WaitMarkValue | undefined; sentences: string }) {
  return (
    <>
      <p className="row-card-name">{task.name}</p>
      <p className="row-card-state">
        <Mark task={task} lost={lost} compact wordless wait={wait} />
        {markWord(task, lost, wait)}
      </p>
      {sentences !== "" && <p>{sentences}</p>}
    </>
  );
}
