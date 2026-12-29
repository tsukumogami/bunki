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

// useAskStates keeps the asks' states. App calls it, not a view or a row, so an
// ask is as the person left it when it moves, is drawn afresh under another
// session, or is on a screen they come back to. The states are of one
// workspace, root: in another one every ask starts closed.
export function useAskStates(root?: string | null): AskStates {
  const [held, setHeld] = useState<{ root: string | null | undefined; states: ReadonlyMap<string, AskState> }>(() => ({ root, states: new Map() }));
  if (held.root !== root) {
    // Dropped while drawing, so going back to a workspace opens none again.
    setHeld({ root, states: new Map() });
  }
  const states: ReadonlyMap<string, AskState> = held.root === root ? held.states : new Map();
  const change = useCallback(
    (identity: string, part: Partial<AskState>) =>
      setHeld((was) => {
        const own: ReadonlyMap<string, AskState> = was.root === root ? was.states : new Map();
        return { root, states: new Map(own).set(identity, { ...(own.get(identity) ?? CLOSED), ...part }) };
      }),
    [root],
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

// useShownTrees is the trees a view draws. That's the band's, as far as it's
// been read, but while the connection to bunki-core is lost the band has none.
// The asks the person had open when that began stay then, alone, and one they
// close stays too, so it can be opened again. They're the ones last drawn, in
// trees marked failed, since they can't be checked again, with no stop mark and
// without the notice of the question the ask was merged with: neither can be
// told or answered then. App calls it, beside useAskStates, so a screen opened
// during the loss has them too. None is kept from another workspace than root.
// The refs are written while drawing, not in an effect: one draw late, the
// open asks would already be gone, with their focus and scroll place.
export function useShownTrees(band: NeedsBand, states: AskStates, root?: string | null): readonly BandTree[] {
  const last = useRef<{ root: string | null | undefined; trees: readonly BandTree[] }>({ root, trees: [] });
  const kept = useRef<ReadonlySet<string> | undefined>(undefined);
  if (last.current.root !== root) {
    last.current = { root, trees: [] };
    kept.current = undefined;
  }
  if (band.state !== "lost") {
    last.current = { root, trees: band.trees };
    kept.current = undefined;
    return band.trees;
  }
  kept.current ??= new Set(
    last.current.trees.flatMap((tree) => tree.items.flatMap((i) => (i.kind === "need" && states.of(i.need.identity).open ? [i.need.identity] : []))),
  );
  return only(last.current.trees, kept.current).map((tree) => ({ ...tree, failed: true, items: tree.items.map(untold) }));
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
