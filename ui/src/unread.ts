// What the page may say of a workspace that isn't in niwa's list of
// workspaces. That list leaves out a workspace niwa can't read, exactly as it
// leaves out one that's gone. The session list tells them apart: it has a
// problem naming each workspace niwa couldn't read. The two answers come apart,
// in either order, so nothing is called gone until a session list asked for
// after the workspaces were read has answered without such a problem.
import { listedState, READING_WORKSPACES, UNREAD_WORKSPACES } from "./Chooser";
import type { TaskList, Workspaces } from "./types";

// Heard is the last answer of each kind. readAt and askedAt say, on one
// counter, when the workspaces arrived and when the newest session list that
// niwa gave was asked for. triedAt says when the newest one that ended was, given
// or not. missed are the workspaces any session list has said
// couldn't be read since the workspaces arrived.
export interface Heard {
  workspaces: Workspaces | null;
  readAt: number;
  list: TaskList | null;
  askedAt: number;
  triedAt: number;
  missed: ReadonlySet<string>;
}

export const NOTHING_HEARD: Heard = { workspaces: null, readAt: 0, list: null, askedAt: 0, triedAt: 0, missed: new Set() };

// Answer is an answer as it arrives, or a read of the session list that got none. A session list that may be one from
// before it was asked for has at 0, so it's never newer than the workspaces.
export type Answer = { workspaces: Workspaces; at: number } | { list: TaskList; at: number } | { failed: true; at: number };

// unreadIn are the workspaces the list says couldn't be read: a problem's
// subject is a path only when it's a workspace's folder.
function unreadIn(list: TaskList | null): string[] {
  return (list?.problems ?? []).map((p) => p.subject).filter((s) => s.startsWith("/"));
}

// given says niwa gave the list. One it didn't give has a problem about niwa,
// or bunki-core, as a whole.
function given(list: TaskList): boolean {
  return !list.problems.some((p) => p.subject === "niwa" || p.subject === "bunki-core");
}

const lists = (doc: Workspaces | null): doc is Workspaces => doc !== null && (doc.state === "ready" || doc.state === "none");

// hear is what's known once answer has come too. A list niwa didn't give
// says nothing of any workspace, so it doesn't move askedAt.
//
// The workspaces are read every few seconds while the page shows them. A read
// that misses no workspace the last one had asks nothing new of the session
// list: what's known of the missing ones stands, or a window would take back
// that its workspace is gone, and say it again, with each read. A workspace that
// reads again is the exception, since the read made for it settles the matter.
export function hear(heard: Heard, answer: Answer): Heard {
  if ("workspaces" in answer) {
    const [was, is] = [heard.workspaces, answer.workspaces];
    if (lists(was) && lists(is) && was.workspaces.every((w) => listedState(is, w.root) === "listed") && !standing(heard, null).askWorkspaces) {
      return JSON.stringify(was) === JSON.stringify(is) ? heard : { ...heard, workspaces: is };
    }
    return { ...heard, workspaces: answer.workspaces, readAt: answer.at, missed: new Set(unreadIn(heard.list)) };
  }
  const triedAt = Math.max(heard.triedAt, answer.at);
  if ("failed" in answer) {
    return { ...heard, triedAt };
  }
  return {
    ...heard,
    triedAt,
    list: answer.list,
    askedAt: given(answer.list) ? Math.max(heard.askedAt, answer.at) : heard.askedAt,
    missed: new Set([...heard.missed, ...unreadIn(answer.list)]),
  };
}

// Standing is what the page does about workspaces niwa's list doesn't hold.
export interface Standing {
  // gone says niwa no longer lists the window's workspace.
  gone: boolean;
  // none stands in for "no workspaces" where niwa's list is empty and that
  // isn't known to be so.
  none: string | undefined;
  // askList says a new session list has to answer before the page can tell.
  askList: boolean;
  // askWorkspaces says a workspace left out for being unread reads again, so
  // the list of workspaces is out of date.
  askWorkspaces: boolean;
}

// standing works that out for a window on root. A workspace can be listed and
// have session records niwa can't read: that one isn't missing.
export function standing({ workspaces, readAt, list, askedAt, triedAt, missed }: Heard, root: string | null | undefined): Standing {
  if (workspaces === null || (workspaces.state !== "ready" && workspaces.state !== "none")) {
    return { gone: false, none: undefined, askList: false, askWorkspaces: false };
  }
  const missing = (r: string) => listedState(workspaces, r) === "gone";
  const lacks = typeof root === "string" && missing(root);
  const empty = workspaces.workspaces.length === 0;
  const unread = unreadIn(list).filter(missing);
  // A failed list names no workspace, so only one niwa gave ends a problem.
  const ended = list !== null && given(list) && [...missed].some((r) => missing(r) && !unread.includes(r));
  const newer = askedAt > readAt;
  // A list asked for since that niwa didn't give leaves it unknown, but nothing
  // is being read any more.
  const untold = !newer && triedAt > readAt;
  return {
    gone: lacks && newer && !missed.has(root),
    none: !empty ? undefined : unread.length > 0 || untold ? UNREAD_WORKSPACES : !newer || missed.size > 0 ? READING_WORKSPACES : undefined,
    askList: (lacks || empty) && !newer,
    askWorkspaces: ended,
  };
}
