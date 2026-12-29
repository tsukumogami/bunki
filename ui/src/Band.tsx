import type { BandItem, BandTree } from "./lineage";
import { markWord } from "./Mark";
import type { TaskEntry } from "./types";
import { holdWords } from "./waits";

// The words for what waits on the person, on the Waiting screen and the home
// view.
export const BAND_HEADING = "Waiting on you";
export const BAND_EMPTY = "Nothing on this computer is waiting on you.";
// BAND_EMPTY_HERE is BAND_EMPTY in a window with a workspace, which knows of
// that workspace's sessions only.
export const BAND_EMPTY_HERE = "Nothing in this workspace is waiting on you on this computer.";
// BAND_CHOOSE is all the band says in a window that has yet to choose a
// workspace, or whose workspace niwa no longer lists: it lists no session, so
// it can't say what waits.
export const BAND_CHOOSE = "Choose a workspace to see what's waiting on you.";
// The lines under a tree whose needs can't be read, or can only partly be.
export const TREE_FAILED = "This session's needs can't be read.";
export const UPDATE_KOTO = "Update koto to read them.";
export const TREE_UNREAD = "Some of this session's needs can't be read.";
// FAMILY_UNREAD is the note under a tree whose koto read only the session's
// own tree. It's a note, not a failure: the count doesn't end for it.
export const FAMILY_UNREAD = "Needs raised after this session was continued can't be read.";
// TURN_ENDED heads the top sessions at their turn with nothing waiting.
export const TURN_ENDED = "Turn ended";

// waitWords name what a harness wait is stopped on.
export const waitWords: Record<string, string> = holdWords;

// waitWord names a harness wait; a Waiting on you session whose kind isn't known
// reads as its mark does.
export function waitWord(task: TaskEntry): string {
  const kind = task.wait?.kind;
  return kind !== undefined && Object.hasOwn(waitWords, kind) ? (waitWords[kind] as string) : markWord(task);
}

// treeLines are the lines a tree shows about its needs read: none when it
// was read whole.
export function treeLines(tree: BandTree): string[] {
  if (tree.updateKoto) {
    return [`${TREE_FAILED} ${UPDATE_KOTO}`];
  }
  if (tree.failed) {
    return [TREE_FAILED];
  }
  const lines = tree.unread ? [TREE_UNREAD] : [];
  if (tree.familyUnread) {
    lines.push(`${FAMILY_UNREAD} ${UPDATE_KOTO}`);
  }
  return lines;
}

// itemKey names an item among its tree's.
export function itemKey(item: BandItem): string {
  return item.kind === "wait" ? `wait:${item.entry.task.id}` : `need:${item.need.identity}`;
}
