import { createContext, useContext, useLayoutEffect, useRef, useState, type RefObject } from "react";
import { ITEM_ATTRIBUTE } from "./conversationOrder";
import type { CallFact, Item } from "./types";

// Unfolded holds the calls whose runs a person unfolded, for a conversation that
// goes from the page and shows again. Nothing gives it to one that stays.
export const Unfolded = createContext<Set<string> | null>(null);

// useUnfolded says whether all rows of a run show, and turns that. Every call of
// the run is noted, also those that come while it's unfolded, so the run is known
// again once it has more calls and the first ones are no longer told of.
export function useUnfolded(list: readonly CallFact[]): [all: boolean, turn: () => void] {
  const unfolded = useContext(Unfolded);
  const [all, setAll] = useState(() => unfolded !== null && list.some((c) => unfolded.has(c.id)));
  useLayoutEffect(() => {
    if (all && unfolded !== null) {
      list.forEach((c) => unfolded.add(c.id));
    }
  }, [all, unfolded, list]);
  return [
    all,
    () => {
      if (all) {
        list.forEach((c) => unfolded?.delete(c.id));
      }
      setAll(!all);
    },
  ];
}

// AT_END is how far from the end still counts as the end, in pixels.
const AT_END = 4;

// Line is the line a person reads at the upper edge of a conversation: the item
// that holds it, how far down that item it is, in pixels, and the item's width
// and height then.
export interface Line {
  item: string;
  down: number;
  width: number;
  height: number;
}

const itemsOf = (box: HTMLElement) =>
  Array.from(box.querySelectorAll("li")).flatMap((el) => {
    const item = el.getAttribute(ITEM_ATTRIBUTE);
    return item === null ? [] : [{ item, el }];
  });

// lineOf is the line being read in box, which scroller scrolls, or undefined at
// its end, where it goes on following what arrives.
function lineOf(box: HTMLElement, scroller: HTMLElement): Line | undefined {
  if (scroller.scrollHeight - scroller.clientHeight - scroller.scrollTop <= AT_END) {
    return undefined;
  }
  const edge = scroller.getBoundingClientRect().top;
  for (const { item, el } of itemsOf(box)) {
    const r = el.getBoundingClientRect();
    if (r.bottom > edge) {
      return { item, down: edge - r.top, width: r.width, height: r.height };
    }
  }
  return undefined;
}

// comeBack scrolls to line and says whether it did: when its item is gone it
// leaves the view alone. In an item of another width every text breaks its lines
// anew, so there it's the same share of the item.
function comeBack(box: HTMLElement, scroller: HTMLElement, line: Line): boolean {
  const el = itemsOf(box).find(({ item }) => item === line.item)?.el;
  if (el === undefined) {
    return false;
  }
  const r = el.getBoundingClientRect();
  const down = line.down > 0 && line.height > 0 && Math.abs(r.width - line.width) >= 1 ? (line.down * r.height) / line.height : line.down;
  scroller.scrollTop += r.top + down - scroller.getBoundingClientRect().top;
  return true;
}

// useKeptLine puts a conversation that shows again, in place of something else
// in the same part of the page, where the person left it. kept holds the line
// meanwhile. items are null until there are some. It stands after useReadingPlace,
// which first goes to the end, and stays there when there's no line to go to. The
// items that show first can be those from before, so when the next ones no longer
// have the line's, it goes to the end then, unless the person has gone on to
// another item meanwhile, or hidden the line's.
export function useKeptLine(box: RefObject<HTMLElement | null>, scroller: RefObject<HTMLElement | null>, kept: { line?: Line | undefined }, items: readonly Item[] | null): void {
  const now = useRef(kept);
  const drawn = useRef<readonly Item[] | null>(null);
  // placed is the item the view came back to, and at the one at the upper edge
  // then, until the next items come or the person goes on.
  const placed = useRef<{ item: string; at: string | undefined } | null>(null);
  useLayoutEffect(() => {
    now.current = kept;
  }, [kept]);
  useLayoutEffect(() => {
    const was = drawn.current;
    const [part, el] = [box.current, scroller.current];
    if (items === null || part === null || el === null) {
      return;
    }
    const gone = placed.current !== null && !itemsOf(part).some(({ item }) => item === placed.current?.item);
    if (items === was) {
      if (gone) {
        placed.current = null;
      }
      return;
    }
    drawn.current = items;
    const { line } = now.current;
    if (was === null) {
      placed.current = line !== undefined && comeBack(part, el, line) ? { item: line.item, at: lineOf(part, el)?.item } : null;
    } else {
      if (gone) {
        el.scrollTop = el.scrollHeight - el.clientHeight;
      }
      placed.current = null;
    }
  });
  useLayoutEffect(() => {
    const [part, el] = [box.current, scroller.current];
    const onScroll = () => {
      if (placed.current !== null && part !== null && el !== null && lineOf(part, el)?.item !== placed.current.at) {
        placed.current = null;
      }
    };
    el?.addEventListener("scroll", onScroll);
    return () => {
      el?.removeEventListener("scroll", onScroll);
      // The tests' DOM lays nothing out unless they say how. A view that never
      // showed its items leaves what's kept as it was.
      if (drawn.current !== null && part !== null && el !== null && typeof el.getBoundingClientRect === "function") {
        now.current.line = lineOf(part, el);
      }
    };
  }, [box, scroller]);
}
