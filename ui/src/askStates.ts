import { useCallback, useMemo, useRef, useState } from "react";
import type { Pressed } from "./answerPress";
import type { BandItem, BandTree, NeedsBand } from "./lineage";
import type { Need, ShownText } from "./types";

// AskState is what the person did to one ask: opened it, had its shortened
// texts shown whole, what came of the last Copy in it, and how far answering it
// is. look is whether bunki can hand an answer over; it's there once bunki-core
// was asked. settled says that a press answered the ask or found it closed.
export interface AskState {
  open: boolean;
  all: boolean;
  copied?: { what: "command" | "pending" | "run"; result: "copied" | "failed" } | undefined;
  look?: "yes" | "no" | undefined;
  answer?: AnswerStep | undefined;
  settled?: true | undefined;
}

// AnswerStep is an answer the person picked, by its key: to be confirmed, being
// sent, or pressed, with what came of it. asked is the question as it was when they
// picked, before is what still stood under it then, and reread says that it was read
// again since a press of which nothing is known, and is still open.
export type AnswerStep = { key: string; label: ShownText } & ({ step: "confirm"; asked?: AskedText | undefined; before?: AnswerStep | undefined } | { step: "sending" } | { step: "done"; pressed: Pressed; reread?: true | undefined });

// AskedText is a question's own words, and those of its details once they're read.
export interface AskedText {
  question: string;
  details?: string | undefined;
}

const CLOSED: AskState = { open: false, all: false };

// AskStates holds each ask's state by koto's identity for it.
export interface AskStates {
  of: (identity: string) => AskState;
  change: (identity: string, change: Partial<AskState>) => void;
}

// AllAsks is the states as App has them. settled are the asks that are, the same
// set until another one is, and leave is called as the person leaves the Waiting
// screen: an answer that wasn't confirmed is dropped, and so is the word that one
// was recorded, unless there's more to know of it. Anything else that came of a
// press stays until the person puts it away.
export interface AllAsks extends AskStates {
  settled: ReadonlySet<string>;
  leave: () => void;
}

// useAskStates keeps the asks' states. App calls it, not a view or a row, so an
// ask is as the person left it when it moves, is drawn afresh under another
// session, or is on a screen they come back to. The states are of one
// workspace, root: in another one every ask starts closed.
export function useAskStates(root?: string | null): AllAsks {
  const [held, setHeld] = useState<{ root: string | null | undefined; states: ReadonlyMap<string, AskState> }>(() => ({ root, states: new Map() }));
  if (held.root !== root) {
    // Dropped while drawing, so going back to a workspace opens none again.
    setHeld({ root, states: new Map() });
  }
  const states: ReadonlyMap<string, AskState> = held.root === root ? held.states : new Map();
  const change = useCallback(
    (identity: string, part: Partial<AskState>) =>
      // What came of a press in the workspace before this one is dropped.
      setHeld((was) => {
        if (was.root !== root) {
          return was;
        }
        // One question at a time asks whether to send its answer.
        const states = new Map([...was.states].map(([id, s]) => [id, part.answer?.step === "confirm" && s.answer?.step === "confirm" ? { ...s, answer: s.answer.before } : s]));
        return { root, states: states.set(identity, { ...(was.states.get(identity) ?? CLOSED), ...part }) };
      }),
    [root],
  );
  const leave = useCallback(() => setHeld((was) => (![...was.states.values()].some(leaves) ? was : { ...was, states: new Map([...was.states].map(([id, s]) => [id, leaves(s) ? { ...s, answer: s.answer?.step === "confirm" ? s.answer.before : undefined } : s])) })), []);
  const ids = [...states].flatMap(([id, s]) => (s.settled === true ? [id] : [])).join("\n");
  const settled = useMemo(() => new Set(ids === "" ? [] : ids.split("\n")), [ids]);
  return { of: (identity) => states.get(identity) ?? CLOSED, change, settled, leave };
}

// leaves says that an ask's answer goes as the person leaves the screen.
function leaves({ answer }: AskState): boolean {
  const pressed = answer?.step === "done" ? answer.pressed : undefined;
  return answer?.step === "confirm" || (pressed?.result === "recorded" && pressed.notUploaded !== true && pressed.uploadUnknown !== true);
}

// answering says that the person is answering the ask, or hasn't put away what came
// of it.
function answering({ answer }: AskState): boolean {
  return answer !== undefined;
}

// withPressed is trees with the asks of before that are no longer in them, but
// have an answer on its way or a result still shown. koto's list drops an ask within
// seconds of its answer, and the card would go before the person had read what
// came of it, with a command they may still have to run.
function withPressed(trees: readonly BandTree[], before: readonly BandTree[], states: AskStates): readonly BandTree[] {
  const here = new Set(trees.flatMap((t) => t.items.flatMap((i) => (i.kind === "need" ? [i.need.identity] : []))));
  const out = [...trees];
  for (const tree of before) {
    const items = tree.items.flatMap((i): BandItem[] => (i.kind === "need" && !here.has(i.need.identity) && answering(states.of(i.need.identity)) ? [{ ...untold(i), gone: true } as BandItem] : []));
    if (items.length === 0) {
      continue;
    }
    const at = out.findIndex((t) => t.top.task.id === tree.top.task.id);
    const now = out[at];
    if (now === undefined) {
      out.push({ ...tree, failed: false, updateKoto: false, unread: false, familyUnread: false, items });
    } else {
      out[at] = { ...now, items: [...now.items, ...items] };
    }
  }
  return out.length === trees.length && out.every((t, i) => t === trees[i]) ? trees : out;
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
// told or answered then. An ask with an answer on its way, or with a result the
// person hasn't put away, stays in both cases (withPressed). App calls it, beside useAskStates, so a screen opened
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
    const trees = withPressed(band.trees, last.current.trees, states);
    last.current = { root, trees };
    kept.current = undefined;
    return trees;
  }
  kept.current ??= new Set(
    last.current.trees.flatMap((tree) => tree.items.flatMap((i) => (i.kind === "need" && states.of(i.need.identity).open ? [i.need.identity] : []))),
  );
  const stay = new Set([...kept.current, ...last.current.trees.flatMap((tree) => tree.items.flatMap((i) => (i.kind === "need" && answering(states.of(i.need.identity)) ? [i.need.identity] : [])))]);
  return only(last.current.trees, stay).map((tree) => ({ ...tree, failed: true, items: tree.items.map(untold) }));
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
