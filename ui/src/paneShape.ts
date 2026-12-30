import { BAR, MAIN_LEAST, frameOf, keep, kept, type FrameChoice } from "./frameShape";

// The widths of the pane beside a conversation, in pixels.
export const PANE = { least: 320, usual: 352 };

// PaneChoice is what the person chose: the pane open or not, how wide it is, and
// the name of the tab they last had it show, once they chose one.
export interface PaneChoice {
  paneOpen: boolean;
  paneWidth: number;
  paneTab?: string;
}

export const USUAL_PANE: PaneChoice = { paneOpen: true, paneWidth: PANE.usual };

// readPane gives a workspace's choice of the pane, kept beside the list's
// (frameShape.ts). Whatever doesn't read gives the usual one.
export function readPane(storage: Pick<Storage, "getItem">, root: string | null): PaneChoice {
  const mine = kept(storage, root);
  const width = mine?.["paneWidth"];
  const tab = mine?.["paneTab"];
  return {
    paneOpen: typeof mine?.["paneOpen"] === "boolean" ? mine["paneOpen"] : USUAL_PANE.paneOpen,
    paneWidth: typeof width === "number" ? wideEnough(width) : USUAL_PANE.paneWidth,
    ...(typeof tab === "string" ? { paneTab: tab } : {}),
  };
}

export function writePane(storage: Pick<Storage, "getItem" | "setItem">, root: string | null, choice: PaneChoice): void {
  keep(storage, root, { paneOpen: choice.paneOpen, paneWidth: wideEnough(choice.paneWidth), ...(choice.paneTab === undefined ? {} : { paneTab: choice.paneTab }) });
}

// Covering is why the pane takes the conversation's place, if it does: the
// person enlarged it, or opened it where it has no room beside the
// conversation. The second ends once there's room, the first with the person.
export type Covering = "none" | "opened" | "enlarged";

// Pane is what the window shows of it. "beside" is at the conversation's
// right, and "over" in the conversation's place.
export interface Pane {
  shown: "folded" | "beside" | "over";
  // width is how wide it is beside the conversation, or would be, and most is
  // how wide it can get there. fits says whether it can be there at all.
  width: number;
  most: number;
  fits: boolean;
}

type Choice = FrameChoice & PaneChoice;

// wideEnough keeps a width to the least the pane can have. How wide it can get
// depends on the window, so paneOf sees to that.
function wideEnough(width: number): number {
  return Number.isFinite(width) ? Math.max(PANE.least, Math.round(width)) : PANE.usual;
}

// paneOf says what a window this wide shows of a conversation's pane. The pane
// gives way before the list does: it narrows, then folds, while the
// conversation keeps the least a main area has. So its room is counted beside
// the list the person chose, and a list that folded for lack of room leaves
// the pane none. No width changes the choice.
export function paneOf(width: number, choice: Choice, covering: Covering): Pane {
  const left = choice.folded ? BAR : frameOf(width, choice, false).list;
  const most = width - left - MAIN_LEAST;
  const fits = most >= PANE.least;
  const shown = covering === "enlarged" ? "over" : !choice.paneOpen ? "folded" : fits ? "beside" : covering === "opened" ? "over" : "folded";
  return { shown, width: Math.max(PANE.least, Math.min(wideEnough(choice.paneWidth), most)), most, fits };
}

// Next is what a press changes: the choice that's kept, and what covers.
export interface Next {
  paneOpen: boolean;
  covering: Covering;
}

// pressPane is a press on the title bar's button. Opening is a choice, also
// where the pane has no room and covers the conversation. Going back from there
// is none, so the pane is beside the conversation once there's room.
export function pressPane(width: number, choice: Choice, covering: Covering): Next {
  const pane = paneOf(width, choice, covering);
  if (pane.shown === "folded") {
    return { paneOpen: true, covering: pane.fits ? "none" : "opened" };
  }
  return { paneOpen: pane.shown === "over" && covering === "opened", covering: "none" };
}

// Arrangement is the list and the pane as the person last chose them.
export interface Arrangement {
  folded: boolean;
  paneOpen: boolean;
}

// widest says that the conversation has all the room it can get, however that
// came about: the list and the pane are both folded.
function widest(width: number, choice: Choice, covering: Covering): boolean {
  return frameOf(width, choice, false).left === "bar" && paneOf(width, choice, covering).shown === "folded";
}

// arrangement is what the button that expands the conversation comes back to
// later, none while the conversation is as wide as it gets.
export function arrangement(width: number, choice: Choice, covering: Covering): Arrangement | undefined {
  return widest(width, choice, covering) ? undefined : { folded: choice.folded, paneOpen: choice.paneOpen };
}

// Expand is the button that gives the conversation all the room, or brings
// back what it had beside it: its name, which way it goes, and the arrangement
// a press makes.
export interface Expand {
  name: string;
  back: boolean;
  to: Arrangement;
}

// expandOf is the button in a window this wide, none where the list has no
// room. before is the last arrangement that wasn't the widest. Without one, or
// when it would change nothing here, the list comes back. A pane that's chosen
// open now, and folded for lack of room, stays chosen open either way: another
// window on the workspace may have opened it since before.
export function expandOf(width: number, choice: Choice, covering: Covering, before: Arrangement | undefined): Expand | undefined {
  if (!frameOf(width, choice, false).room) {
    return undefined;
  }
  if (!widest(width, choice, covering)) {
    return { name: "Expand the conversation", back: false, to: { folded: true, paneOpen: false } };
  }
  const last = { folded: before?.folded ?? false, paneOpen: choice.paneOpen || before?.paneOpen === true };
  const to = widest(width, { ...choice, ...last }, "none") ? { folded: false, paneOpen: last.paneOpen } : last;
  const pane = paneOf(width, { ...choice, ...to }, "none").shown === "beside";
  return { name: `Bring back ${[to.folded ? "" : "the list", pane ? "the pane" : ""].filter((part) => part !== "").join(" and ")}`, back: true, to };
}
