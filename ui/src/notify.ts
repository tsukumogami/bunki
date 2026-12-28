// What the page tells the desktop app so it can raise the one desktop
// notification bunki has: at the end of each wait cycle, a snapshot of the
// needs the band drew with a stop mark that can tell (notifyBatch), and after
// each task list whose ids changed, the ids. The app's main process decides
// from those alone (desktop/src/shared/notify.ts); the page keeps no
// notification state and never names a notification itself.
//
// The page reaches the main process only through the bridge the desktop
// app's preload exposes. A page with none, as in a plain browser tab, works
// as before and nothing notifies.
import { itemTarget, type NeedsBand } from "./lineage";
import { kindWord } from "./NeedItem";
import type { NeedKind } from "./types";

// NOTIFY_MAX is the longest body a batch carries, in characters.
export const NOTIFY_MAX = 100;

// MAX_BATCH is the most needs one batch carries; the main process drops a
// batch with more.
export const MAX_BATCH = 200;

// BRIDGE_NAME is the name the desktop app's preload gives the bridge on the
// page's window.
export const BRIDGE_NAME = "bunki";

// NOTIFICATIONS_OFF is the band's last line once the system has refused a
// notification: none shows again until bunki restarts.
export const NOTIFICATIONS_OFF = "Notifications are off";

// notifyLines are the sentences the band can end with, by the word the app's
// main process sends (NotifyLine in desktop/src/shared/permission.ts). All
// but the last are for macOS, which doesn't tell bunki why it isn't showing
// notifications, so none says who turned them off.
const notifyLines: ReadonlyMap<unknown, string> = new Map([
  ["asking", "macOS is asking whether bunki may show notifications. bunki uses them to tell you when a session stops on a question."],
  ["not_shown", "macOS isn't showing bunki's notifications. You can change that in System Settings."],
  ["cant_tell", "bunki can't tell whether macOS shows its notifications. You can check in System Settings."],
  ["off", NOTIFICATIONS_OFF],
]);

// notifySentence is what the band says for the main process's word, or
// undefined when there's nothing to say or the page doesn't know the word.
export function notifySentence(word: unknown): string | undefined {
  return notifyLines.get(word);
}

// Observation is one need the band drew with a stop mark that could tell:
// koto's identity for it, stopped_on (holding) or moved_past
// (not_holding), when the raiser answer the mark came from arrived, the
// raiser's koto name and listed task id ("" when it isn't listed), the
// need's age in seconds, the title and body a notification would carry, and
// the task a click selects.
export interface Observation {
  identity: string;
  stop: "stopped_on" | "moved_past";
  readAt: number;
  raiser: string;
  task: string;
  age: number;
  title: string;
  body: string;
  select: string;
}

// Batch is the snapshot a page sends at the end of a wait cycle: whole,
// never a change from the last.
export interface Batch {
  v: 1;
  needs: Observation[];
}

// Bridge is what the desktop app's preload exposes: observe and listed
// send, onSelect hears a task to select after a click on a notification,
// notifyLine asks for the word for the window's line about notifications and
// onNotifyLine hears each new one (notifySentence). Each on function answers
// one that stops it. recheck has the app check the machine's setup again, and settles
// once bunki-core has been sent the result. githubSignIn answers with one word
// about gh's sign-in, which askGithub in GithubNotice.tsx reads.
export interface Bridge {
  observe(batch: Batch): void;
  listed(ids: string[]): void;
  onSelect(fn: (id: string) => void): () => void;
  notifyLine(): Promise<unknown>;
  onNotifyLine(fn: (word: string) => void): () => void;
  recheck(): Promise<void>;
  githubSignIn(): Promise<unknown>;
}

// KOTO_NAME is koto's grammar for a session name; the main process drops a
// batch holding a raiser that isn't one.
const KOTO_NAME = /^[A-Za-z][A-Za-z0-9._~-]{0,255}$/;

// cutText is s at most max characters: as it is, or its first max - 3 and
// "...".
export function cutText(s: string, max: number): string {
  const chars = [...s];
  return chars.length <= max ? s : chars.slice(0, Math.max(0, max - 3)).join("") + "...";
}

// notifyBody is a need as a notification's body: its kind word, a space and
// its notify text, at most NOTIFY_MAX characters.
export function notifyBody(kind: NeedKind, text: string): string {
  return cutText(`${kindWord(kind)} ${text}`, NOTIFY_MAX);
}

// notifyBatch is the snapshot of what the band drew: each need under the
// tree that owns it whose stop mark can tell, with the arrival time of the
// read the band told it from. A need with no mark (a read that can't tell,
// or a raiser that can't be read) is left out, so it reaches the main
// process as silence. It reads the band only: the stopped-on rule stays in
// stopRead. The title is the raiser's listed name, else koto's name; select
// is the raiser's task when it's listed, else the tree's top session.
export function notifyBatch(band: NeedsBand): Batch {
  const needs: Observation[] = [];
  for (const tree of band.trees) {
    for (const item of tree.items) {
      if (item.kind !== "need" || item.stop === "none" || item.read === undefined || !KOTO_NAME.test(item.need.raised_by.name)) {
        continue;
      }
      needs.push({
        identity: item.need.identity,
        stop: item.stop === "holding" ? "stopped_on" : "moved_past",
        readAt: item.read.at,
        raiser: item.need.raised_by.name,
        task: item.need.raised_by.task_id ?? "",
        age: item.need.age_seconds,
        title: item.raiser?.task.name ?? item.need.raised_by.name,
        body: notifyBody(item.need.need_kind, item.need.notify_text),
        select: itemTarget(tree, item).task.id,
      });
    }
  }
  return { v: 1, needs: needs.slice(0, MAX_BATCH) };
}

// sameIds says two listings hold the same ids in the same order.
export function sameIds(a: readonly string[] | null, b: readonly string[]): boolean {
  return a !== null && a.length === b.length && a.every((id, i) => id === b[i]);
}

// windowBridge is the bridge the desktop app's preload put on win, or
// undefined when there's none or it isn't the seven functions.
export function windowBridge(win: Window): Bridge | undefined {
  const b = (win as unknown as Record<string, unknown>)[BRIDGE_NAME];
  if (typeof b !== "object" || b === null) {
    return undefined;
  }
  const fns = b as Record<string, unknown>;
  const names = ["observe", "listed", "onSelect", "notifyLine", "onNotifyLine", "recheck", "githubSignIn"];
  return names.every((n) => typeof fns[n] === "function") ? (b as Bridge) : undefined;
}
