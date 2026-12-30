import { useCallback, useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent, type PointerEvent, type ReactNode, type MouseEvent, type RefObject } from "react";
import { flushSync } from "react-dom";
import { SETTLE_MS } from "./cardPlace";
import { Covered, MenuOpen } from "./covered";
import { ExpandContext } from "./ExpandButton";
import { Folded } from "./folded";
import { frameOf, readFrame, writeFrame, GUTTER, LIST, MAIN_LEAST, NARROW, USUAL, type FrameChoice } from "./frameShape";
import { inHidden } from "./hidden";
import { Icon } from "./Icon";
import { pressed } from "./keys";
import { FoldButton, IconBar, ListMenu, type MenuItem } from "./Menu";
import { OpenPane } from "./paneContext";
import { PANE, USUAL_PANE, arrangement, expandOf, paneOf, pressPane, readPane, writePane, type Arrangement, type Covering, type Expand, type PaneChoice } from "./paneShape";
import { PaneButton, SidePane, type PaneTab } from "./SidePane";

export type FrameStorage = Pick<Storage, "getItem" | "setItem">;

// The names of the list's edge and the pane's, which the arrow keys move.
export const EDGE = "Width of the list";
export const PANE_EDGE = "Width of the pane";

// EDGE_STEP is how far one press of an arrow key moves an edge.
const EDGE_STEP = 8;

interface Props {
  // root is the window's workspace, whose folds and widths are remembered.
  root: string | null;
  // storage keeps them across loads. Without one they last for this load.
  storage?: FrameStorage | undefined;
  // top is what the title bar holds, and band what runs over the main area
  // without scrolling with it. covered says that a list lies over the band.
  top: ReactNode;
  // menuOpen says a menu of the title bar is open. It lies over all the rest,
  // so Escape closes it first, and the frame leaves that one to it.
  menuOpen?: boolean | undefined;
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
  // one: it puts away a list or a pane laid over the main area.
  list: (picked: () => void) => ReactNode;
  main: RefObject<HTMLElement | null>;
  // pane is what the pane beside a conversation holds. Without one there's no
  // pane and no button for it. onShown is told whether the pane is there or folded
  // away. It has to stay the same function.
  pane?: { tabs: readonly [PaneTab, ...PaneTab[]]; session: string; onShown?: ((shown: boolean) => void) | undefined } | undefined;
  children: ReactNode;
}

type Choice = FrameChoice & PaneChoice;

function read(storage: FrameStorage, root: string | null): Choice {
  return { ...readFrame(storage, root), ...readPane(storage, root) };
}

// The left side's parts, and where a press that put the list away came from.
type Left = "list" | "bar" | "over";
type Gone = "picked" | "away";

// Spot is where the person pressed, and SPOT how wide and high the place around
// it is that takes no second click. on is the title bar or the fold button when
// they pressed it, and top where that was: while it's still there, a second click
// lands on it again. It isn't when the page was scrolled, as when zoomed in on a
// low window, and the bar leaves nothing to scroll. pane says it was in the pane.
interface Spot {
  x: number;
  y: number;
  on?: Element | undefined;
  top?: number | undefined;
  pane?: boolean;
}
export const SPOT = 48;

function topOf(el: Element | undefined): number | undefined {
  return typeof el?.getBoundingClientRect === "function" ? el.getBoundingClientRect().top : undefined;
}

function inPane(el: Element | null): boolean {
  return el !== null && el.closest(".pane") !== null;
}

function windowWidth(): number {
  return typeof window === "undefined" || typeof window.innerWidth !== "number" ? Number.POSITIVE_INFINITY : window.innerWidth;
}

// Frame lays out the window: the title bar, the list or the bar of icons it
// folds into, the main area, and the pane beside a conversation. It holds the
// window's width and what the person chose, and is the only component that asks
// frameOf and paneOf for the shapes. paneOf builds on frameOf.
//
// The list stays mounted while it's folded, hidden from everyone, so its open
// branches, what's typed in it and where it was scrolled to are still there.
// The fold button is one element in every shape, which keeps its place on the
// screen and the keyboard's focus. The main area stays mounted under a pane in its
// place, so a conversation keeps where it was scrolled to and what's typed in it.
export function Frame({ root, storage, top, menuOpen = false, band, place, items, find, list, main, pane: paneHolds, children }: Props) {
  const [width, setWidth] = useState(windowWidth);
  const [kept, setKept] = useState(() => ({ root, choice: storage === undefined ? undefined : read(storage, root) }));
  // A window that moves to another workspace takes that one's folds and widths.
  if (kept.root !== root) {
    setKept({ root, choice: storage === undefined ? kept.choice : read(storage, root) });
  }
  const choice: Choice = kept.choice ?? { ...USUAL, ...USUAL_PANE };
  // asked is the person's wish to see the list where it has no room.
  const [asked, setAsked] = useState(false);
  // drag is the list's width while its edge is being dragged, and the width the
  // pane beside the conversation was shown at as that began.
  const [drag, setDrag] = useState<{ list: number; pane: number | undefined } | null>(null);
  const [paneDrag, setPaneDrag] = useState<number | null>(null);
  const now: Choice = { ...choice, width: drag?.list ?? choice.width, paneWidth: paneDrag ?? drag?.pane ?? choice.paneWidth };
  const frame = frameOf(width, now, asked);
  if (asked && frame.room) {
    setAsked(false);
  }
  const over = frame.left === "over";
  const listShown = frame.left !== "bar";

  // covering is why the pane has the conversation's place, while it does.
  const [covering, setCovering] = useState<Covering>("none");
  const pane = paneOf(width, now, covering);
  if (covering === "opened" && pane.fits) {
    setCovering("none");
  }
  const paneShown = paneHolds === undefined ? "none" : pane.shown;
  const covered = paneShown === "over";
  const beside = paneShown === "beside";
  const onPaneShown = paneHolds?.onShown;
  useLayoutEffect(() => onPaneShown?.(covered || beside), [onPaneShown, covered, beside]);

  // before is what the button that expands the conversation comes back to: the
  // last arrangement in this workspace that left the conversation less room.
  const [before, setBefore] = useState<{ root: string | null; at: Arrangement } | null>(null);
  const last = before !== null && before.root === root ? before.at : undefined;
  const at = kept.root === root && paneHolds !== undefined ? arrangement(width, choice, covering) : undefined;
  if (at !== undefined && (at.folded !== last?.folded || at.paneOpen !== last.paneOpen)) {
    setBefore({ root, at });
  }

  const change = useCallback(
    (next: Partial<Choice>) => {
      // One press can change two things, one after the other.
      setKept((held) => ({ root, choice: { ...(held.root === root ? (held.choice ?? choice) : choice), ...next } }));
      // Only what changed is written: another window on the workspace may have
      // written the rest since this one read it.
      if (storage === undefined) {
        return;
      }
      if (next.folded !== undefined || next.width !== undefined) {
        writeFrame(storage, root, { ...readFrame(storage, root), ...next });
      }
      if (next.paneOpen !== undefined || next.paneWidth !== undefined || next.paneTab !== undefined) {
        writePane(storage, root, { ...readPane(storage, root), ...next });
      }
    },
    [choice, root, storage],
  );

  const side = useRef<HTMLElement>(null);
  const fold = useRef<HTMLButtonElement>(null);
  // focused says that the focus was on the left side, in the main area or in the
  // pane as the left side's shape began to change. What had it may be gone or
  // hidden once the change is drawn, as Overview's search field is once the list
  // is there, or under a list laid over it.
  const focused = useRef(false);
  const gone = useRef<Gone>("away");
  const noteFocus = useCallback(() => {
    const active = document.activeElement;
    focused.current = [side, main].some((part) => part.current?.contains(active)) || inPane(active);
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
  // uncover gives the conversation its place back, and says whether the pane
  // had it. A pane that's gone with its conversation doesn't come back enlarged.
  const uncover = useCallback(() => {
    setCovering("none");
    return covered;
  }, [covered]);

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
  const paneButton = useRef<HTMLButtonElement>(null);
  const notePress = (event: MouseEvent) => {
    const on = [topbar, fold].find((part) => part.current?.contains(event.target as Node))?.current ?? undefined;
    mine(event.detail === 0 ? "free" : { x: event.clientX, y: event.clientY, on, top: topOf(on), pane: inPane(event.target as Element) });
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
    layout.current.style.gridTemplateColumns = `${frame.column}px minmax(0, 1fr)${beside ? ` ${pane.width}px` : ""}`;
  }, [frame.column, frame.list, listShown, beside, pane.width]);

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
    const under = frame.left === "over" && (main.current?.contains(active) === true || inPane(active));
    if (active === null || active === document.body || inHidden(active) || under) {
      (wasOver && gone.current === "picked" ? main : fold).current?.focus();
    }
  }, [frame.left, main]);

  // The conversation that comes back from under the pane has something else under
  // the pointer too, so it's covered as after a list that lay over it. The focus
  // that was in a pane that folded, or in a conversation the pane now covers,
  // goes to the title bar's button. Where that's gone too, App has moved on to
  // another view and sees to it.
  const drawnPane = useRef(paneShown);
  const paneFocused = useRef(false);
  // opener is what the person pressed to open a pane that then covered the
  // conversation. The focus goes back there from the pane, and after Escape from
  // anywhere, if it's still there. escaped says that Escape was pressed.
  const opener = useRef<HTMLElement | null>(null);
  const escaped = useRef(false);
  useLayoutEffect(() => {
    if (drawnPane.current === paneShown) {
      return;
    }
    const how = own.current;
    if (drawnPane.current === "over" && (how === null || (how !== "free" && how.pane === true))) {
      setRest(how ?? "all");
    }
    drawnPane.current = paneShown;
    const from = paneShown === "over" ? null : opener.current;
    const lost = paneFocused.current || (paneShown === "over" && main.current?.contains(document.activeElement) === true);
    if ((lost || escaped.current) && from !== null && document.contains(from) && !inHidden(from)) {
      from.focus({ preventScroll: true });
    } else if (lost) {
      paneButton.current?.focus();
    }
    paneFocused.current = false;
    escaped.current = false;
    if (paneShown !== "over") {
      opener.current = null;
    }
  }, [paneShown, main]);

  // The button that expands the conversation goes when the window has no room for
  // the list. The main area it stood in takes the focus then.
  const expandFocused = useRef(false);
  useLayoutEffect(() => {
    if (expandFocused.current) {
      expandFocused.current = false;
      main.current?.focus();
    }
  });

  // A press by key has a detail of 0 and lands on the control with the focus,
  // which hasn't moved.
  const guard = (event: MouseEvent) => {
    if (event.detail > 0 && event.timeStamp - changed.current < SETTLE_MS) {
      event.preventDefault();
      event.stopPropagation();
    }
  };

  // Escape puts the list away before it does anything else on the page, and then
  // goes back from the pane to the conversation. In a search field that holds
  // something it empties that first (FindField.tsx). The
  // listener is there from the start, so it's asked before that of a prompt
  // which opened later. The key held down goes on repeating, and that does
  // nothing more. An Escape that ends the composing of a letter in the search
  // field is the keyboard's.
  const escape = useRef<(event: globalThis.KeyboardEvent) => boolean>(() => false);
  useLayoutEffect(() => {
    escape.current = (event) => {
      if (menuOpen) {
        return false;
      }
      const text = (event.target as { value?: unknown } | null)?.value;
      if (putAway("away")) {
        return true;
      }
      escaped.current = covered && (typeof text !== "string" || text === "");
      return escaped.current && uncover();
    };
  });
  useEffect(() => {
    let held = false;
    const onKey = (event: globalThis.KeyboardEvent) => {
      if (event.key !== "Escape") {
        return;
      }
      if (!event.repeat) {
        mine("free");
        held = !event.defaultPrevented && !event.isComposing && escape.current(event);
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
      uncover();
    }
  }, [place, putAway, uncover]);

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

  const picked = useCallback(() => {
    putAway("picked");
    uncover();
  }, [putAway, uncover]);
  // An item puts away what lies over the place it leads to.
  const places = items.map((item) => ({
    ...item,
    onSelect: () => {
      picked();
      item.onSelect();
    },
  }));
  const start = places.find((item) => item.name === "new");

  // onPaneButton is a press on the title bar's button, which folds an open pane
  // too. from is what the person pressed, for the focus to go back to.
  const onPaneButton = (from: HTMLElement | null) => {
    const next = pressPane(width, choice, covering);
    opener.current = next.covering === "opened" ? from : null;
    setCovering(next.covering);
    if (next.paneOpen !== choice.paneOpen) {
      change({ paneOpen: next.paneOpen });
    }
  };
  // openPane is for the conversation to show a tab of the pane (paneContext.ts).
  // It stays one function, so nothing is drawn again for it.
  const openTab = useRef<(name: string, from: HTMLElement | null) => void>(() => {});
  useLayoutEffect(() => {
    openTab.current = (name, from) => {
      change({ paneTab: name });
      if (paneShown === "folded") {
        onPaneButton(from);
      }
    };
  });
  const openPane = useCallback((name: string, from: HTMLElement | null) => openTab.current(name, from), []);
  const expanding = {
    expand: expandOf(width, choice, covering, last),
    onPress: (expand: Expand) => {
      setCovering("none");
      change(expand.to);
    },
    onFocusGone: () => {
      expandFocused.current = true;
    },
  };
  // The pane beside the conversation keeps the width it's shown at while the
  // person moves the list's edge, which stops where the conversation has its
  // least. A window that narrowed the pane would otherwise give it what a
  // narrower list leaves, and the list couldn't have that back.
  const mostList = Math.min(LIST.max, width - (beside ? pane.width : GUTTER) - MAIN_LEAST);
  const shownPane = drag !== null ? drag.pane : beside ? pane.width : undefined;
  const paneNow = useRef(shownPane);
  useLayoutEffect(() => {
    paneNow.current = shownPane;
  });
  const dragList = useCallback((list: number | null) => setDrag(list === null ? null : { list, pane: paneNow.current }), []);
  const moveList = (to: number) => change({ width: to, ...(shownPane !== undefined && shownPane < choice.paneWidth ? { paneWidth: shownPane } : {}) });

  return (
    <div className="layout" ref={layout} onClickCapture={notePress}>
      <header className={over ? "topbar over" : "topbar"} ref={topbar} onClickCapture={() => void putAway("away")}>
        {top}
        {paneHolds !== undefined && <PaneButton open={paneShown !== "folded"} onPress={() => onPaneButton(paneButton.current)} button={paneButton} />}
      </header>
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
        {frame.left === "list" && <Edge name={EDGE} look="list-edge" width={frame.list} least={LIST.min} most={mostList} grows={1} onDrag={dragList} onSet={moveList} />}
      </aside>
      {band(over)}
      {/* What the list or the pane covers can't be reached by the keyboard either. */}
      <main className={`column main sheet${covered ? " covered" : beside ? " paned" : ""}`} ref={main} tabIndex={-1} inert={over || covered}>
        <OpenPane value={openPane}>
          <Covered value={over || covered}>
            <MenuOpen value={menuOpen}>
              <Folded value={!listShown}>
                <ExpandContext value={expanding}>{children}</ExpandContext>
              </Folded>
            </MenuOpen>
          </Covered>
        </OpenPane>
      </main>
      {paneHolds !== undefined && paneShown !== "folded" && (
        <SidePane
          tabs={paneHolds.tabs}
          picked={choice.paneTab}
          onPick={(name) => change({ paneTab: name })}
          session={paneHolds.session}
          over={covered}
          covered={over}
          onSize={() => setCovering(covered ? "none" : "enlarged")}
          onFocusGone={() => {
            paneFocused.current = true;
          }}
          edge={<Edge name={PANE_EDGE} look="pane-edge" width={pane.width} least={PANE.least} most={pane.most} grows={-1} onDrag={setPaneDrag} onSet={(to) => change({ paneWidth: to })} />}
        />
      )}
      {veiled && <div className={spot === null ? "veil" : "veil spot"} key={spot === null ? "all" : "spot"} ref={veil} />}
    </div>
  );
}

interface EdgeProps {
  name: string;
  // look is its class.
  look: string;
  width: number;
  least: number;
  most: number;
  // grows is 1 for a part that gets wider to the right, and -1 to the left.
  grows: 1 | -1;
  onDrag: (width: number | null) => void;
  onSet: (width: number) => void;
}

// Edge is the list's right edge or the pane's left one, which a drag or the
// arrow keys move. It stops where the main area would get too narrow, so moving
// it never folds what it belongs to. onDrag follows a drag, and onSet has the
// width it ended at, when that's another one.
function Edge({ name, look, width, least, most, grows, onDrag, onSet }: EdgeProps) {
  // from is where a drag began: the pointer's place, the width, and the most it
  // could be then. A narrower list can make room for the pane, and the same drag
  // has to lead back.
  const from = useRef<{ x: number; width: number; most: number } | null>(null);
  // A window that got too narrow takes the edge away in the middle of a drag.
  useEffect(() => () => onDrag(null), [onDrag]);
  const within = (to: number, limit = most) => Math.min(limit, Math.max(least, Math.round(to)));
  const at = (event: PointerEvent) => (from.current === null ? width : within(from.current.width + grows * (event.clientX - from.current.x), from.current.most));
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
    const to = event.key === "ArrowLeft" ? width - grows * EDGE_STEP : event.key === "ArrowRight" ? width + grows * EDGE_STEP : event.key === "Home" ? least : event.key === "End" ? most : undefined;
    if (to !== undefined) {
      event.preventDefault();
      if (within(to) !== width) {
        onSet(within(to));
      }
    }
  };
  return (
    <div
      className={look}
      role="separator"
      aria-orientation="vertical"
      aria-label={name}
      aria-valuemin={least}
      aria-valuemax={most}
      aria-valuenow={width}
      tabIndex={0}
      onKeyDown={onKeyDown}
      onPointerDown={(event) => {
        if (event.button === 0) {
          from.current = { x: event.clientX, width, most };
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
