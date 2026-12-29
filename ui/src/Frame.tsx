import { useCallback, useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent, type PointerEvent, type ReactNode, type MouseEvent, type RefObject } from "react";
import { flushSync } from "react-dom";
import { SETTLE_MS } from "./cardPlace";
import { ContextPanel } from "./ContextPanel";
import { Folded } from "./folded";
import { frameOf, listWidth, readFrame, writeFrame, GUTTER, LIST, MAIN_LEAST, NARROW, type FrameChoice } from "./frameShape";
import { inHidden } from "./hidden";
import { Icon } from "./Icon";
import { pressed } from "./keys";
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

// Spot is where the person pressed, and SPOT how wide and high the place around
// it is that takes no second click. on is the title bar or the fold button when
// they pressed it, and top where that was: while it's still there, a second click
// lands on it again. It isn't when the page was scrolled, as when zoomed in on a
// low window, and the bar leaves nothing to scroll.
interface Spot {
  x: number;
  y: number;
  on?: Element | undefined;
  top?: number | undefined;
}
export const SPOT = 48;

function topOf(el: Element | undefined): number | undefined {
  return typeof el?.getBoundingClientRect === "function" ? el.getBoundingClientRect().top : undefined;
}

function windowWidth(): number {
  return typeof window === "undefined" || typeof window.innerWidth !== "number" ? Number.POSITIVE_INFINITY : window.innerWidth;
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
  // focused says that the focus was on the left side or in the main area as the
  // shape began to change. What had it may be gone or hidden once the change is
  // drawn, as Overview's search field is once the list is there, or under a list
  // laid over it.
  const focused = useRef(false);
  const gone = useRef<Gone>("away");
  const noteFocus = useCallback(() => {
    focused.current = [side, main].some((part) => part.current?.contains(document.activeElement));
  }, [main]);
  // A resize that left the shape alone may have noted it long ago. A window that
  // moves to another workspace has another view, and App places the focus there.
  useLayoutEffect(() => {
    focused.current = false;
  }, [root]);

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
      own.current = null;
      setWidth(windowWidth());
    };
    follow();
    window.addEventListener("resize", follow);
    return () => window.removeEventListener("resize", follow);
  }, [noteFocus]);

  // own is set while the page is changed by what the person did, and says where
  // a second click would hit something the first didn't. It's "free" when there's
  // no such place, after a key. A press on the title bar or the fold button
  // leaves none either, as long as they stay where they were.
  const own = useRef<Spot | "free" | null>(null);
  const clear = useRef<ReturnType<typeof setTimeout>>(undefined);
  const mine = (how: Spot | "free") => {
    own.current = how;
    clearTimeout(clear.current);
    clear.current = setTimeout(() => {
      own.current = null;
    }, 0);
  };
  useEffect(() => () => clearTimeout(clear.current), []);
  const topbar = useRef<HTMLElement>(null);
  const notePress = (event: MouseEvent) => {
    const on = [topbar, fold].find((part) => part.current?.contains(event.target as Node))?.current ?? undefined;
    mine(event.detail === 0 ? "free" : { x: event.clientX, y: event.clientY, on, top: topOf(on) });
  };

  // The clear layer lies over the main area as long as the list does. rest is
  // what's left of it for SETTLE_MS once the list has gone: all of it when the
  // list went by itself, and only the spot the person pressed when they put it
  // away, so the second click of a double-click hits nothing.
  const [rest, setRest] = useState<Spot | "all" | null>(null);
  const veiled = over || rest !== null;
  useEffect(() => {
    if (rest === null) {
      return;
    }
    const timer = setTimeout(() => setRest(null), SETTLE_MS);
    return () => clearTimeout(timer);
  }, [rest]);

  // The layer is nothing to press for its own sake, so it's no control: the
  // fold button and Escape do the same by key.
  const veil = useRef<HTMLDivElement>(null);
  const spot = over || rest === "all" ? null : rest;
  useLayoutEffect(() => {
    if (veil.current !== null && spot !== null) {
      veil.current.style.left = `${spot.x - SPOT / 2}px`;
      veil.current.style.top = `${spot.y - SPOT / 2}px`;
      veil.current.style.width = veil.current.style.height = `${SPOT}px`;
    }
  }, [spot]);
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
  }, [veiled, spot]);

  // The page's CSP takes no style attribute, so the widths are set here,
  // before the browser draws. This comes before the effect that looks where the
  // fold button is now: the widths can move it.
  const layout = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    if (layout.current === null || side.current === null) {
      return;
    }
    side.current.style.width = `${listShown ? frame.list : frame.column}px`;
    layout.current.style.gridTemplateColumns = `${frame.column}px minmax(0, 1fr)`;
  }, [frame.column, frame.list, listShown]);

  // After a change of shape that came by itself, as with the window's width, the
  // left side has something else under the pointer and takes no press for
  // SETTLE_MS, the fold button included. After the person's own act it takes one
  // at once, so a second press on the fold button undoes the first.
  const changed = useRef(Number.NEGATIVE_INFINITY);
  const drawn = useRef<Left>(frame.left);
  useLayoutEffect(() => {
    if (drawn.current === frame.left) {
      return;
    }
    const wasOver = drawn.current === "over";
    const how = own.current;
    drawn.current = frame.left;
    changed.current = how === null ? performance.now() : Number.NEGATIVE_INFINITY;
    const free = how === "free" || (how?.on !== undefined && topOf(how.on) === how.top);
    setRest(free ? null : (how ?? (wasOver ? "all" : null)));
    if (!focused.current) {
      return;
    }
    focused.current = false;
    const active = document.activeElement;
    // What the list is laid over is inert, and the browser takes the focus from
    // it a little later.
    const under = frame.left === "over" && main.current?.contains(active);
    if (active === null || active === document.body || inHidden(active) || under) {
      (wasOver && gone.current === "picked" ? main : fold).current?.focus();
    }
  }, [frame.left, main]);
  // A press by key has a detail of 0 and lands on the control with the focus,
  // which hasn't moved.
  const guard = (event: MouseEvent) => {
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
        mine("free");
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
    noteFocus();
    gone.current = "away";
    if (frame.room) {
      change({ folded: !choice.folded });
    } else {
      setAsked(!over);
    }
  };

  // The key for the search field opens the list first, so the field is there to
  // take the focus. The browser's own meaning of a key is stopped only where the
  // page's works: a window with no workspace yet has no field.
  const findRow = useRef<HTMLDivElement>(null);
  const keys = useRef({ toggle, listShown });
  useLayoutEffect(() => {
    keys.current = { toggle, listShown };
  });
  useEffect(() => {
    const onKey = (event: globalThis.KeyboardEvent) => {
      const key = pressed(event);
      const field = findRow.current?.querySelectorAll("input")[0];
      if (key === "B" || key === "K") {
        mine("free");
      }
      if (key === "B") {
        event.preventDefault();
        keys.current.toggle();
      } else if (key === "K" && field !== undefined) {
        event.preventDefault();
        if (!keys.current.listShown) {
          flushSync(keys.current.toggle);
        }
        field.focus();
        field.select();
      }
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, []);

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

  return (
    <div className="layout" ref={layout} onClickCapture={notePress}>
      <header className={over ? "topbar over" : "topbar"} ref={topbar} onClickCapture={() => void putAway("away")}>{top}</header>
      <aside className={`column tasks${frame.left === "list" ? "" : ` ${frame.left}`}${listShown && frame.list < LIST.usual ? " snug" : ""}${listShown && frame.list < NARROW ? " narrow" : ""}`} ref={side} onClickCapture={guard}>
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
          <div className="find-row" hidden={!listShown} ref={findRow}>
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
        <Folded value={!listShown}>{children}</Folded>
      </main>
      {/* This column holds nothing yet and takes no space (styles.css). */}
      <aside className="column context">
        <ContextPanel />
      </aside>
      {veiled && <div className={spot === null ? "veil" : "veil spot"} key={spot === null ? "all" : "spot"} ref={veil} />}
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
