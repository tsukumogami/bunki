import { useCallback, useMemo, useRef, useState } from "react";
import type { Pressed } from "./answerPress";
import type { BandItem, BandTree, NeedsBand } from "./lineage";
import type { Need, ShownText } from "./types";

// AskState is what the person did to one ask: opened it, had its shortened
// texts shown whole, what came of the last Copy in it, and how far answering it
// is. look is whether bunki can hand an answer over; it's there once bunki-core
// was asked. settled says that a press answered the ask or found it closed, until koto's
// list lacks it (offList in lineage.ts).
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
// picked. before is what still stood under it then: the word on an earlier answer that may
// be recorded, for as long as this one didn't settle anything. reread says that the
// question was read again since a press of which nothing is known, and is still open.
export type AnswerStep = { key: string; label: ShownText; asked?: AskedText | undefined; before?: AnswerStep | undefined } & ({ step: "confirm" } | { step: "sending" } | { step: "done"; pressed: Pressed; reread?: true | undefined });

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
// workspace, root: in another one every ask starts closed. Of the workspace the
// window leaves, only the answers stay, and there a late result finds its place too.
export function useAskStates(root?: string | null): AllAsks {
  const [held, setHeld] = useState<{ root: Root; all: ReadonlyMap<Root, States> }>(() => ({ root, all: new Map() }));
  if (held.root !== root) {
    // Done while drawing, so going back to a workspace opens none again.
    setHeld({ root, all: new Map(held.all).set(held.root, answersOnly(held.all.get(held.root) ?? NONE)) });
  }
  const states = held.all.get(root) ?? NONE;
  const inRoot = useCallback((next: (was: States) => States) => setHeld((was) => ({ ...was, all: new Map(was.all).set(root, next(was.all.get(root) ?? NONE)) })), [root]);
  const change = useCallback(
    (identity: string, part: Partial<AskState>) =>
      inRoot((was) => {
        // One question at a time asks whether to send its answer.
        const now = new Map([...was].map(([id, s]) => [id, part.answer?.step === "confirm" && s.answer?.step === "confirm" ? { ...s, answer: s.answer.before } : s]));
        return now.set(identity, { ...(was.get(identity) ?? CLOSED), ...part });
      }),
    [inRoot],
  );
  const leave = useCallback(() => inRoot((was) => new Map([...was].map(([id, s]) => [id, left(s)]))), [inRoot]);
  const ids = [...states].flatMap(([id, s]) => (s.settled === true ? [id] : [])).join("\n");
  const settled = useMemo(() => new Set(ids === "" ? [] : ids.split("\n")), [ids]);
  return { of: (identity) => states.get(identity) ?? CLOSED, change, settled, leave };
}

type Root = string | null | undefined;
type States = ReadonlyMap<string, AskState>;
const NONE: States = new Map();

// left is an ask's state once the person left the screen: without an answer that wasn't
// confirmed, and without the plain word that one was recorded.
function left(s: AskState): AskState {
  const { answer } = s;
  if (answer?.step === "confirm") {
    return { ...s, answer: answer.before };
  }
  const pressed = answer?.step === "done" ? answer.pressed : undefined;
  return pressed?.result === "recorded" && pressed.notUploaded !== true && pressed.uploadUnknown !== true ? { ...s, answer: undefined } : s;
}

// answersOnly is what stays of a workspace's states while the window shows another one:
// each answer on its way or not put away, and which asks are settled. The looks
// are made again.
function answersOnly(states: States): States {
  return new Map(
    [...states].flatMap(([id, s]): [string, AskState][] => {
      const { answer, settled } = left(s);
      return answer === undefined && settled === undefined ? [] : [[id, { ...CLOSED, answer, settled }]];
    }),
  );
}

// answering says that the person is answering the ask, or hasn't put away what came
// of it.
function answering({ answer }: AskState): boolean {
  return answer !== undefined;
}

// withPressed is trees with the asks of before that are no longer in them, but
// have an answer on its way or a result still shown. koto's list drops an ask within
// seconds of its answer, and the card would go before the person had read what
// came of it, with a command they may still have to run. Such an ask is gone once
// told, asked of its tree, says that the list can tell: just back in a workspace
// it can't until the tree is read. A settled one is gone either way.
function withPressed(trees: readonly BandTree[], told: (tree: BandTree, identity: string) => boolean, before: readonly BandTree[], states: AskStates): readonly BandTree[] {
  const here = new Set(trees.flatMap((t) => t.items.flatMap((i) => (i.kind === "need" ? [i.need.identity] : []))));
  const out = [...trees];
  // stays is i as it's drawn on: gone, or not, as long as nobody can say. One that was gone still is.
  const stays = (i: NeedOf, tree: BandTree): BandItem => ({ ...untoldNeed(i), ...(states.of(i.need.identity).settled === true || told(tree, i.need.identity) ? { gone: true as const } : {}) });
  for (const tree of before) {
    const items = tree.items.flatMap((i): BandItem[] => (i.kind === "need" && !here.has(i.need.identity) && answering(states.of(i.need.identity)) ? [stays(i, tree)] : []));
    if (items.length === 0) {
      continue;
    }
    const at = out.findIndex((t) => t.top.task.id === tree.top.task.id);
    const now = out[at];
    if (now === undefined) {
      out.push({ ...tree, failed: items.some((i) => i.kind === "need" && i.gone !== true), updateKoto: false, unread: false, familyUnread: false, items });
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
// during the loss has them too. Each workspace, root, has its own: back in one, what
// came of an answer there is drawn again.
// The refs are written while drawing, not in an effect: one draw late, the
// open asks would already be gone, with their focus and scroll place.
export function useShownTrees(band: NeedsBand, states: AskStates, root?: string | null): readonly BandTree[] {
  const drawn = useRef(new Map<Root, readonly BandTree[]>());
  const kept = useRef<ReadonlySet<string> | undefined>(undefined);
  const shown = useRef(root);
  if (shown.current !== root) {
    shown.current = root;
    kept.current = undefined;
  }
  const last = drawn.current.get(root) ?? [];
  if (band.state !== "lost") {
    const trees = withPressed(band.trees, (tree, identity) => listTells(band, tree, identity), last, states);
    drawn.current.set(root, trees);
    kept.current = undefined;
    return trees;
  }
  kept.current ??= new Set(
    last.flatMap((tree) => tree.items.flatMap((i) => (i.kind === "need" && states.of(i.need.identity).open ? [i.need.identity] : []))),
  );
  const stay = new Set([...kept.current, ...last.flatMap((tree) => tree.items.flatMap((i) => (i.kind === "need" && answering(states.of(i.need.identity)) ? [i.need.identity] : [])))]);
  return only(last, stay).map((tree) => ({ ...tree, failed: true, items: tree.items.map(untold) }));
}

// listTells says whether an ask that band lacks has left its tree's list: not while
// the tree has had no answer that could be read, or one that koto couldn't read whole and
// that doesn't name the ask as settled or somebody else's.
function listTells(band: NeedsBand, tree: BandTree, identity: string): boolean {
  const unread = band.troubles.some(({ top, trouble, named }) => top.task.id === tree.top.task.id && (trouble === "reading" || trouble === "failed" || trouble === "update_koto" || (trouble === "unread" && named?.includes(identity) !== true)));
  return band.state !== "reading" && band.choosing !== true && !unread;
}

// untold is a band item as it stands while the connection is lost: a need
// whose raiser's stop and question can't be told.
function untold(item: BandItem): BandItem {
  return item.kind === "wait" ? item : untoldNeed(item);
}

function untoldNeed(item: NeedOf): NeedOf {
  const { wait: _, ...need } = item;
  return { ...need, stop: "none" };
}

type NeedOf = BandItem & { kind: "need" };

// notChecked says the last read of a need's tree didn't check the need: it
// failed or couldn't be made, or it was slow or partial and the poller marked
// the need itself.
export function notChecked(tree: BandTree, need: Need): boolean {
  return tree.failed || need.unchecked === true;
}
