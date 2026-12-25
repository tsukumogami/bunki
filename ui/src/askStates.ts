import { useCallback, useRef, useState } from "react";
import type { BandTree, NeedsBand } from "./lineage";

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

// onlyOpen leaves the open asks of trees, and the trees that have one.
function onlyOpen(trees: readonly BandTree[], states: AskStates): BandTree[] {
  return trees.flatMap((tree) => {
    const items = tree.items.filter((i) => i.kind === "need" && states.of(i.need.identity).open);
    return items.length === 0 ? [] : [{ ...tree, items }];
  });
}

// useShownTrees is the trees a view draws. That's the band's, but for two
// times the band shows none: while it's still reading, as when a session has
// just started, and while the connection to bunki-core is lost. An ask the
// person has open stays then, alone. When the connection is lost it's the one
// last drawn, in a tree marked failed, since it can't be checked again, and it
// stays when the person closes it, so it can be opened again.
export function useShownTrees(band: NeedsBand, lost: boolean, states: AskStates): BandTree[] {
  const last = useRef<readonly BandTree[]>([]);
  const kept = useRef<BandTree[] | undefined>(undefined);
  if (!lost) {
    last.current = band.trees;
    kept.current = undefined;
    return band.state === "reading" ? onlyOpen(band.trees, states) : band.trees;
  }
  kept.current ??= onlyOpen(last.current, states).map((tree) => ({ ...tree, failed: true }));
  return kept.current;
}
