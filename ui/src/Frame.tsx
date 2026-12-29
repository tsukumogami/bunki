import { useCallback, useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent, type PointerEvent, type ReactNode, type MouseEvent, type RefObject } from "react";
import { SETTLE_MS } from "./cardPlace";
import { ContextPanel } from "./ContextPanel";
import { itemBoxes } from "./conversationOrder";
import { frameOf, listWidth, readFrame, writeFrame, GUTTER, LIST, MAIN_LEAST, NARROW, type FrameChoice } from "./frameShape";
import { inHidden } from "./hidden";
import { Icon } from "./Icon";
import { FoldButton, IconBar, ListMenu, type MenuItem } from "./Menu";

export type FrameStorage = Pick<Storage, "getItem" | "setItem">;

// The name of the list's edge, which the arrow keys move.
export const EDGE = "Width of the list";

// EDGE_STEP is how far one press of an arrow key moves the edge.
const EDGE_STEP = 8;

interface Props {
  // root is the window's workspace, whose fold and width are remembered.
  root: string | null;
  // storage keeps them across loads. Without one they last for this load.
  storage?: FrameStorage | undefined;
  // top is what the title bar holds, and band what runs over the main area
  // without scrolling with it. covered says that a list lies over the band.
  top: ReactNode;
  band: (covered: boolean) => ReactNode;
  // place names what the main area shows. A list laid over it goes when that
  // changes, whoever changed it: a notification, say.
  place: string;
  // items are the places the list's menu and the bar's icons lead to. The one
  // named "new" is the button beside the fold button while the list is there.
  items: MenuItem[];
  // find is the search field, between the menu and the sessions. It's hidden
  // with the list and keeps what's typed.
  find?: ReactNode;
  // list draws the sessions. picked is for it to call as the person picks
  // one: it puts away a list laid over the main area, and says whether there
  // was one.
  list: (picked: () => boolean) => ReactNode;
  main: RefObject<HTMLElement | null>;
  children: ReactNode;
}

// The left side's parts, and where a press that put the list away came from.
type Left = "list" | "bar" | "over";
type Gone = "picked" | "away";

function windowWidth(): number {
  return typeof window === "undefined" || typeof window.innerWidth !== "number" ? Number.POSITIVE_INFINITY : window.innerWidth;
}

// Reading is what a main area of another width keeps in place. where measures
// how far it stands under the area's top edge, null once it's gone. top is
// where it belongs, and left where the last change left it: the end of the
// scroll can keep it from its place.
interface Reading {
  where: () => number | null;
  top: number;
  left: number;
}

// readingIn picks what to keep: the first item whose top is in view, or the
// line at the upper edge when one item fills the view. At the very top there's
// nothing to keep, so new items go on showing there.
function readingIn(main: HTMLElement): Reading | null {
  if (main.scrollTop <= 0) {
    return null;
  }
  const boxes = itemBoxes(main);
  const height = main.getBoundingClientRect?.().height;
  const cut = boxes.find((b) => b.bottom > 0);
  const whole = boxes.find((b) => b.top > -1 && b.top < height);
  const item = whole ?? cut;
  if (item === undefined) {
    return null;
  }
  const where = (whole === undefined ? lineIn(main, item.id) : null) ?? (() => itemBoxes(main).find((b) => b.id === item.id)?.top ?? null);
  const top = where();
  return top === null ? null : { where, top, left: top };
}

// lineIn finds the line of an item's text that the upper edge cuts or that
// comes right under it, by its first character, and gives what measures it.
function lineIn(main: HTMLElement, id: string): (() => number | null) | null {
  const item = Array.from(main.querySelectorAll("li")).find((li) => li.getAttribute("data-item") === id);
  if (item === undefined || typeof document.createRange !== "function") {
    return null;
  }
  const edge = () => main.getBoundingClientRect().top;
  const range = document.createRange();
  // below says whether the first characters of a text reach under the edge.
  const below = (text: Node, end: number) => {
    range.setStart(text, 0);
    range.setEnd(text, end);
    return range.getBoundingClientRect().bottom - edge() >= 1;
  };
  const texts = (node: Node): Node[] => (node.nodeName === "#text" ? [node] : Array.from(node.childNodes).flatMap(texts));
  const text = texts(item).find((t) => below(t, t.nodeValue?.length ?? 0));
  if (text === undefined) {
    return null;
  }
  // The more characters, the further down they reach, so the first one under
  // the edge is found by halves.
  let [over, under] = [0, text.nodeValue?.length ?? 0];
  while (under - over > 1) {
    const middle = (over + under) >> 1;
    if (below(text, middle)) {
      under = middle;
    } else {
      over = middle;
    }
  }
  range.setStart(text, under - 1);
  range.setEnd(text, under);
  return () => {
    const { top, height } = range.getBoundingClientRect();
    return height === 0 ? null : top - edge();
  };
}

// Frame lays out the window: the title bar, the list or the bar of icons it
// folds into, and the main area. It holds the window's width and what the
// person chose, and is the only caller of frameOf.
//
// The list stays mounted while it's folded, hidden from everyone, so its open
// branches, what's typed in it and where it was scrolled to are still there.
// The fold button is one element in every shape, which keeps its place on the
// screen and the keyboard's focus.
export function Frame({ root, storage, top, band, place, items, find, list, main, children }: Props) {
  const [width, setWidth] = useState(windowWidth);
  const [kept, setKept] = useState(() => ({ root, choice: storage === undefined ? undefined : readFrame(storage, root) }));
  // A window that moves to another workspace takes that one's fold and width.
  if (kept.root !== root) {
    setKept({ root, choice: storage === undefined ? kept.choice : readFrame(storage, root) });
  }
  const choice: FrameChoice = kept.choice ?? { folded: false, width: LIST.usual };
  // asked is the person's wish to see the list where it has no room.
  const [asked, setAsked] = useState(false);
  // drag is the list's width while its edge is being dragged.
  const [drag, setDrag] = useState<number | null>(null);
  const frame = frameOf(width, drag === null ? choice : { ...choice, width: drag }, asked);
  if (asked && frame.room) {
    setAsked(false);
  }
  const over = frame.left === "over";
  const listShown = frame.left !== "bar";

  const change = useCallback(
    (next: Partial<FrameChoice>) => {
      setKept({ root, choice: { ...choice, ...next } });
      // Only what changed is written: another window on the workspace may have
      // written the rest since this one read it.
      if (storage !== undefined) {
        writeFrame(storage, root, { ...readFrame(storage, root), ...next });
      }
    },
    [choice, root, storage],
  );

  const side = useRef<HTMLElement>(null);
  const fold = useRef<HTMLButtonElement>(null);
  // focused says that the focus was on the left side as its shape began to
  // change. What had it may be gone or hidden once the change is drawn.
  const focused = useRef(false);
  const gone = useRef<Gone>("away");
  const noteFocus = useCallback(() => {
    focused.current = side.current?.contains(document.activeElement) ?? false;
  }, []);

  const putAway = useCallback(
    (how: Gone) => {
      if (over) {
        noteFocus();
        gone.current = how;
        setAsked(false);
      }
      return over;
    },
    [noteFocus, over],
  );

  useEffect(() => {
    if (typeof window.addEventListener !== "function") {
      return;
    }
    const follow = () => {
      noteFocus();
      gone.current = "away";
      setWidth(windowWidth());
    };
    follow();
    window.addEventListener("resize", follow);
    return () => window.removeEventListener("resize", follow);
  }, [noteFocus]);

  // veiled says that the clear layer over the main area is there: as long as
  // the list lies over it, and for SETTLE_MS after the list has gone, however
  // it went. The press that puts the list away lands on the layer, and so does
  // the second press of a double-click, not on what the list had covered.
  const [veiled, setVeiled] = useState(over);
  if (over && !veiled) {
    setVeiled(true);
  }
  useEffect(() => {
    if (over || !veiled) {
      return;
    }
    const timer = setTimeout(() => setVeiled(false), SETTLE_MS);
    return () => clearTimeout(timer);
  }, [over, veiled]);

  // The layer is nothing to press for its own sake, so it's no control: the
  // fold button and Escape do the same by key.
  const veil = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const layer = veil.current;
    if (!over || layer === null) {
      return;
    }
    const away = () => void putAway("away");
    layer.addEventListener("click", away);
    return () => layer.removeEventListener("click", away);
  }, [over, veiled, putAway]);
  // A press on the layer takes the focus from nothing, or the next Tab would
  // start at the top of the page.
  useEffect(() => {
    const layer = veil.current;
    if (layer === null) {
      return;
    }
    const stay = (event: Event) => event.preventDefault();
    layer.addEventListener("mousedown", stay);
    return () => layer.removeEventListener("mousedown", stay);
  }, [veiled]);

  // After a change of shape the left side has something else under the
  // pointer, so it takes no press for SETTLE_MS. The fold button is still where
  // it was: a press on it that comes right after another one undoes that one.
  // When the shape changed for any other reason, the button waits too.
  const changed = useRef(Number.NEGATIVE_INFINITY);
  const folding = useRef(false);
  const folded = useRef(false);
  const drawn = useRef<Left>(frame.left);
  useLayoutEffect(() => {
    if (drawn.current === frame.left) {
      return;
    }
    const wasOver = drawn.current === "over";
    drawn.current = frame.left;
    changed.current = performance.now();
    folded.current = folding.current;
    folding.current = false;
    if (!focused.current) {
      return;
    }
    focused.current = false;
    const active = document.activeElement;
    if (active === null || active === document.body || inHidden(active)) {
      (wasOver && gone.current === "picked" ? main : fold).current?.focus();
    }
  }, [frame.left, main]);
  // A press by key has a detail of 0 and lands on the control with the focus,
  // which hasn't moved.
  const guard = (event: MouseEvent) => {
    if (folded.current && fold.current?.contains(event.target as Node)) {
      return;
    }
    if (event.detail > 0 && event.timeStamp - changed.current < SETTLE_MS) {
      event.preventDefault();
      event.stopPropagation();
    }
  };

  // Escape puts the list away before it does anything else on the page. The
  // listener is there from the start, so it's asked before that of a prompt
  // which opened later. The key held down goes on repeating, and that does
  // nothing more. An Escape that ends the composing of a letter in the search
  // field is the keyboard's.
  const escape = useRef(putAway);
  useLayoutEffect(() => {
    escape.current = putAway;
  });
  useEffect(() => {
    let held = false;
    const onKey = (event: globalThis.KeyboardEvent) => {
      if (event.key !== "Escape") {
        return;
      }
      if (!event.repeat) {
        held = !event.defaultPrevented && !event.isComposing && escape.current("away");
      }
      if (held) {
        event.preventDefault();
      }
    };
    document.addEventListener("keydown", onKey, true);
    return () => document.removeEventListener("keydown", onKey, true);
  }, []);

  const shownPlace = useRef(place);
  useLayoutEffect(() => {
    if (shownPlace.current !== place) {
      shownPlace.current = place;
      putAway("picked");
    }
  }, [place, putAway]);

  const toggle = () => {
    folding.current = true;
    noteFocus();
    gone.current = "away";
    if (frame.room) {
      change({ folded: !choice.folded });
    } else {
      setAsked(!over);
    }
  };

  const picked = useCallback(() => putAway("picked"), [putAway]);
  // An item puts away a list that lies over what it leads to.
  const places = items.map((item) => ({
    ...item,
    onSelect: () => {
      putAway("picked");
      item.onSelect();
    },
  }));
  const start = places.find((item) => item.name === "new");

  // The page's CSP takes no style attribute, so the widths are set here,
  // before the browser draws.
  const layout = useRef<HTMLDivElement>(null);
  // column is the width beside the main area as last set.
  const column = useRef<number | null>(null);
  const reading = useRef<Reading | null>(null);
  useLayoutEffect(() => {
    if (layout.current === null || side.current === null) {
      return;
    }
    side.current.style.width = `${listShown ? frame.list : frame.column}px`;
    if (column.current === frame.column) {
      return;
    }
    column.current = frame.column;
    // A main area of another width wraps its text anew, so what's being read
    // is put back where it was. What the change before kept is kept again
    // while it's where that left it: picked anew at each step of a drag, the
    // view would creep away line by line.
    const read = main.current;
    const last = reading.current;
    const now = last?.where() ?? null;
    const same = last !== null && now !== null && Math.abs(now - last.left) < 1;
    const keep = same ? last : read === null ? null : readingIn(read);
    layout.current.style.gridTemplateColumns = `${frame.column}px minmax(0, 1fr)`;
    const moved = keep?.where() ?? null;
    if (read !== null && keep !== null && moved !== null) {
      read.scrollTop += moved - keep.top;
      reading.current = { ...keep, left: keep.where() ?? keep.top };
    } else {
      reading.current = null;
    }
  }, [frame.column, frame.list, listShown, main]);

  return (
    <div className="layout" ref={layout}>
      <header className={over ? "topbar over" : "topbar"} onClickCapture={() => void putAway("away")}>{top}</header>
      <aside className={`column tasks${frame.left === "list" ? "" : ` ${frame.left}`}${listShown && frame.list < NARROW ? " narrow" : ""}`} ref={side} onClickCapture={guard}>
        <div className="fold-row">
          <FoldButton folded={!listShown} onToggle={toggle} button={fold} />
          {listShown && start !== undefined && start.disabled !== true && (
            <button type="button" className="rail-new" onClick={start.onSelect}>
              <Icon name="new" />
              {start.label}
            </button>
          )}
        </div>
        {listShown && <ListMenu items={places} />}
        {find !== undefined && (
          <div className="find-row" hidden={!listShown}>
            {find}
          </div>
        )}
        <div className="rail-list" hidden={!listShown}>
          {list(picked)}
        </div>
        {!listShown && (
          <div className="rail-scroll">
            <IconBar items={places} />
          </div>
        )}
        {frame.left === "list" && <Edge width={frame.list} most={Math.min(LIST.max, width - GUTTER - MAIN_LEAST)} onDrag={setDrag} onSet={(to) => change({ width: to })} />}
      </aside>
      {band(over)}
      {/* What the list covers can't be reached by the keyboard either. */}
      <main className="column main sheet" ref={main} tabIndex={-1} inert={over}>
        {children}
      </main>
      {/* This column holds nothing yet and takes no space (styles.css). */}
      <aside className="column context">
        <ContextPanel />
      </aside>
      {veiled && <div className="veil" ref={veil} />}
    </div>
  );
}

// Edge is the list's right edge, which a drag or the arrow keys move. It
// stops where the main area would get too narrow, so moving it never folds
// the list. onDrag follows a drag, and onSet has the width it ended at.
function Edge({ width, most, onDrag, onSet }: { width: number; most: number; onDrag: (width: number | null) => void; onSet: (width: number) => void }) {
  // from is where a drag began: the pointer's place and the list's width.
  const from = useRef<{ x: number; width: number } | null>(null);
  // A window that got too narrow takes the edge away in the middle of a drag.
  useEffect(() => () => onDrag(null), [onDrag]);
  const within = (to: number) => Math.min(most, listWidth(to));
  const at = (event: PointerEvent) => (from.current === null ? width : within(from.current.width + event.clientX - from.current.x));
  // The width is written once, as the drag ends. A drag that's called off
  // leaves the width it began with.
  const end = (event: PointerEvent) => {
    if (from.current === null) {
      return;
    }
    const to = event.type === "pointerup" ? at(event) : from.current.width;
    const moved = to !== from.current.width;
    from.current = null;
    onDrag(null);
    if (moved) {
      onSet(to);
    }
  };
  const onKeyDown = (event: KeyboardEvent) => {
    const to = event.key === "ArrowLeft" ? width - EDGE_STEP : event.key === "ArrowRight" ? width + EDGE_STEP : event.key === "Home" ? LIST.min : event.key === "End" ? LIST.max : undefined;
    if (to !== undefined) {
      event.preventDefault();
      onSet(within(to));
    }
  };
  return (
    <div
      className="list-edge"
      role="separator"
      aria-orientation="vertical"
      aria-label={EDGE}
      aria-valuemin={LIST.min}
      aria-valuemax={most}
      aria-valuenow={width}
      tabIndex={0}
      onKeyDown={onKeyDown}
      onPointerDown={(event) => {
        if (event.button === 0) {
          from.current = { x: event.clientX, width };
          event.currentTarget.setPointerCapture(event.pointerId);
        }
      }}
      onPointerMove={(event) => {
        if (from.current !== null) {
          onDrag(at(event));
        }
      }}
      onPointerUp={end}
      onPointerCancel={end}
      onLostPointerCapture={end}
    />
  );
}
