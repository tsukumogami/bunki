import { useState } from "react";
import type { Mark, TaskEntry } from "./types";

// Chat is the conversation that was last open: what the menu's Chat goes back
// to, and how many replies its session has given since the person left it.
export interface Chat {
  id: string;
  replies: number;
  // busy says that the session was in the middle of a turn when its mark was
  // last known: working, or waiting on the person.
  busy: boolean;
}

// followChat is the chat after one more look at the list. open is the session
// the window shows, if any. A reply is a turn that ended: a session that stops
// to ask, and one that has gone, gave none. A mark that says nothing, as while
// the connection is lost, counts as no look at all.
export function followChat(chat: Chat | null, open: string | null, mark: Mark | undefined): Chat | null {
  const id = open ?? chat?.id;
  if (id === undefined) {
    return null;
  }
  const same = chat?.id === id ? chat : { id, replies: 0, busy: false };
  const known = mark !== undefined && mark !== "unknown";
  const busy = known ? mark === "working" || mark === "waiting" : same.busy;
  const replies = open !== null ? 0 : same.replies + (same.busy && mark === "your_turn" ? 1 : 0);
  return same === chat && busy === same.busy && replies === same.replies ? chat : { id, replies, busy };
}

// useChat follows the last open conversation for as long as the window stays
// on one workspace. The count is of replies this page saw, so it starts from
// none when the page loads.
export function useChat(open: string | null, tasks: TaskEntry[] | undefined, root: string | null | undefined): Chat | null {
  const [kept, setKept] = useState<{ root: string | null | undefined; chat: Chat | null }>({ root, chat: null });
  const before = kept.root === root ? kept.chat : null;
  const id = open ?? before?.id;
  const chat = followChat(before, open, tasks?.find((t) => t.id === id)?.mark);
  if (kept.root !== root || chat !== kept.chat) {
    setKept({ root, chat });
  }
  return chat;
}
