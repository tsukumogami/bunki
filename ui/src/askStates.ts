import { useCallback, useRef, useState } from "react";
import type { BandItem, BandTree, NeedsBand } from "./lineage";
import type { Need } from "./types";

// AskState is what the person did to one ask: opened it, had its shortened
// texts shown whole, and what came of the last Copy in it.
export interface AskState {
  open: boolean;
  all: boolean;
  copied?: { what: "command" | "pending"; result: "copied" | "failed" } | undefined;
}

const CLOSED: AskState = { open: false, all: false };

// AskStates holds each ask's state by koto's identity for it.
export interface AskStates {
  of: (identity: string) => AskState;
  change: (identity: string, change: Partial<AskState>) => void;
}

// useAskStates keeps the asks' states for a view that lists them. The view
// calls it, not a row, so an ask that moves in the list, or is drawn afresh
// under another session, is as the person left it.
export function useAskStates(): AskStates {
  const [states, setStates] = useState<ReadonlyMap<string, AskState>>(() => new Map());
  const change = useCallback(
    (identity: string, part: Partial<AskState>) => setStates((was) => new Map(was).set(identity, { ...(was.get(identity) ?? CLOSED), ...part })),
    [],
  );
  return { of: (identity) => states.get(identity) ?? CLOSED, change };
}

// only leaves the asks of trees that ids holds, and the trees that have one.
function only(trees: readonly BandTree[], ids: ReadonlySet<string>): BandTree[] {
  return trees.flatMap((tree) => {
    const items = tree.items.filter((i) => i.kind === "need" && ids.has(i.need.identity));
    return items.length === 0 ? [] : [{ ...tree, items }];
  });
}

// useShownTrees is the trees a view draws. That's the band's, but for two
// times the band shows none: while it's still reading, as when a session has
// just started, and while the connection to bunki-core is lost. The asks the
// person had open when it began stay then, alone, and one they close stays
// too, so it can be opened again. While the connection is lost they're the
// ones last drawn, in trees marked failed, since they can't be checked again,
// with no stop mark and without the notice of the question the ask was merged
// with: neither can be told or answered then.
// The refs are written while drawing, not in an effect: one draw late, the
// open asks would already be gone, with their focus and scroll place.
export function useShownTrees(band: NeedsBand, states: AskStates): BandTree[] {
  const lost = band.state === "lost";
  const last = useRef<readonly BandTree[]>([]);
  const kept = useRef<ReadonlySet<string> | undefined>(undefined);
  if (!lost) {
    last.current = band.trees;
    if (band.state !== "reading") {
      kept.current = undefined;
      return band.trees;
    }
  }
  kept.current ??= new Set(
    last.current.flatMap((tree) => tree.items.flatMap((i) => (i.kind === "need" && states.of(i.need.identity).open ? [i.need.identity] : []))),
  );
  const trees = only(last.current, kept.current);
  return lost ? trees.map((tree) => ({ ...tree, failed: true, items: tree.items.map(untold) })) : trees;
}

// untold is a band item as it stands while the connection is lost: a need
// whose raiser's stop and question can't be told.
function untold(item: BandItem): BandItem {
  if (item.kind === "wait") {
    return item;
  }
  const { wait: _, ...need } = item;
  return { ...need, stop: "none" };
}

// notChecked says the last read of a need's tree didn't check the need: it
// failed or couldn't be made, or it was slow or partial and the poller marked
// the need itself.
export function notChecked(tree: BandTree, need: Need): boolean {
  return tree.failed || need.unchecked === true;
}
