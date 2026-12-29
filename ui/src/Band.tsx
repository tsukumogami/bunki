import type { BandItem } from "./lineage";
import { markWord } from "./Mark";
import type { TaskEntry } from "./types";
import { holdSentences } from "./waits";

// The words for what waits on the person, on the Waiting screen.
export const BAND_HEADING = "Waiting on you";
export const BAND_EMPTY = "Nothing on this computer is waiting on you.";
// BAND_EMPTY_HERE is BAND_EMPTY in a window with a workspace, which knows of
// that workspace's sessions only.
export const BAND_EMPTY_HERE = "Nothing in this workspace is waiting on you on this computer.";
// BAND_CHOOSE is all the band says in a window that has yet to choose a
// workspace, or whose workspace niwa no longer lists: it lists no session, so
// it can't say what waits.
export const BAND_CHOOSE = "Choose a workspace to see what's waiting on you.";

// waitSentence says what a harness wait asks, as the session's row and Overview
// do; a Waiting on you session whose kind isn't known reads as its mark does.
export function waitSentence(task: TaskEntry): string {
  const kind = task.wait?.kind;
  return kind !== undefined && Object.hasOwn(holdSentences, kind) ? (holdSentences[kind] as string) : markWord(task);
}

// itemKey names an item among its tree's.
export function itemKey(item: BandItem): string {
  return item.kind === "wait" ? `wait:${item.entry.task.id}` : `need:${item.need.identity}`;
}
