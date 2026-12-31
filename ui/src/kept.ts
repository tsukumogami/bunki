import type { Anchor } from "./conversationOrder";
import { warningsWith, type Draft } from "./drafts";
import { besides, handedBack, refused } from "./MessageBox";
import { share, type Sent, type Talk } from "./store";
import type { Held } from "./types";

// What the page keeps for its sessions itself, in memory and apart from the
// feed's entries (store.ts), so a whole line after a reconnect changes none of
// it: each session's draft, the conversations opened last, and the messages
// sent that the feed hasn't brought yet.

// OPENED_KEPT is how many conversations stay when others are opened, the open
// one among them.
export const OPENED_KEPT = 10;

// Opened is a conversation as the person left it.
export interface Opened {
  // talk is null until the feed has brought it.
  talk: Talk | null;
  // anchor is the item the person was reading and where it stood; null at the
  // end, where a conversation opens.
  anchor: Anchor | null;
  // tools says the lines of tool calls show.
  tools: boolean;
}

const EMPTY: Draft = { text: "", sending: false, warnings: [], heldWarnings: [] };
const NEW: Opened = { talk: null, anchor: null, tools: false };
const NONE: readonly Sent[] = [];

// Kept gives the same object for a session until that part of it changes, so
// a part of the page can read it with useSyncExternalStore.
export class Kept {
  private readonly drafts = new Map<string, Draft>();
  // conversations are in the order they were opened, the latest last.
  private readonly conversations = new Map<string, Opened>();
  private readonly own = new Map<string, readonly Sent[]>();
  // takenBack are the ids of the handed-back messages whose text went into a
  // draft.
  private readonly takenBack = new Set<string>();
  private readonly listeners = new Map<string, Set<() => void>>();

  // subscribe has told called when something kept for the session changes.
  // Each call is a subscription of its own.
  subscribe(id: string, told: () => void): () => void {
    const listener = () => told();
    const listeners = this.listeners.get(id) ?? new Set();
    this.listeners.set(id, listeners.add(listener));
    return () => {
      if (listeners.delete(listener) && listeners.size === 0) {
        this.listeners.delete(id);
      }
    };
  }

  // draft is the session's unsent text, with what belongs to it (drafts.ts).
  draft(id: string): Draft {
    return this.drafts.get(id) ?? EMPTY;
  }

  changeDraft(id: string, next: (current: Draft) => Partial<Draft>): void {
    const current = this.draft(id);
    this.put(this.drafts, id, current, { ...current, ...next(current) });
  }

  // takeBack puts a message bunki handed back into the session's draft, with
  // why and with the draft's own warnings about it, and only then calls ask,
  // which asks bunki-core to forget it. A page that goes away before that
  // leaves the message there for the next one. A message that's in the draft
  // already is left alone, since the feed goes on showing it until bunki-core
  // has forgotten it; it's false then.
  // Still to do before the page uses it: it doesn't wait until a letter being
  // composed in the box is done, as MessageBox does through Drafts.whenComposed. And
  // share keeps the last putIn when the next one is equal, while the box knows a
  // new text by a new object.
  takeBack(id: string, message: Pick<Held, "id" | "text" | "sentence" | "detail" | "may_have_arrived">, ask: () => void): boolean {
    if (this.takenBack.has(message.id)) {
      return false;
    }
    this.takenBack.add(message.id);
    const why = refused(message.sentence ?? "", message.detail ?? "", message.may_have_arrived);
    this.changeDraft(id, (d) => {
      const { its, rest } = warningsWith(d.heldWarnings, message.text);
      return { ...handedBack(d, message.text), warnings: [...d.warnings, ...besides(its, why), why], heldWarnings: rest };
    });
    ask();
    return true;
  }

  // open says the person opened the session's conversation, and lets the one
  // opened longest ago go once there are too many. conversation then gives
  // what's kept of it.
  open(id: string): void {
    const kept = this.conversations.get(id);
    this.conversations.delete(id);
    this.conversations.set(id, kept ?? NEW);
    const [oldest] = this.conversations.keys();
    if (this.conversations.size > OPENED_KEPT && oldest !== undefined) {
      this.conversations.delete(oldest);
      this.tell(oldest);
    }
    if (kept === undefined) {
      this.tell(id);
    }
  }

  conversation(id: string): Opened | undefined {
    return this.conversations.get(id);
  }

  // changeConversation keeps what changed in a conversation that was opened,
  // whether or not it's the open one now. Items that are the same as before
  // stay the same objects, also when the feed sent them all again. One that
  // was let go stays gone.
  changeConversation(id: string, change: Partial<Opened>): void {
    const current = this.conversations.get(id);
    if (current !== undefined) {
      this.put(this.conversations, id, current, { ...current, ...change });
    }
  }

  // press shows a message as it's sent, under the id that's sent with it.
  press(id: string, message: Sent): void {
    const current = this.pressed(id);
    this.put(this.own, id, current, [...current.filter((m) => m.id !== message.id), message]);
  }

  // pressed are the session's messages the feed hasn't brought, oldest first.
  pressed(id: string): readonly Sent[] {
    return this.own.get(id) ?? NONE;
  }

  // brought forgets the messages a commit brought, by id. From then on what
  // the feed says of them is all there is, and one it no longer has is gone.
  // It's called for every commit of the conversation, before or after the
  // commit is drawn: sentShown draws a message once either way.
  brought(id: string, ids: readonly string[]): void {
    const current = this.pressed(id);
    this.put(
      this.own,
      id,
      current,
      current.filter((m) => !ids.includes(m.id)),
    );
  }

  // put keeps next for the session, and tells unless it's equal to current.
  private put<T>(kept: Map<string, T>, id: string, current: T, next: T): void {
    const shared = share(current, next);
    if (shared !== current) {
      kept.set(id, shared);
      this.tell(id);
    }
  }

  private tell(id: string): void {
    const listeners = this.listeners.get(id) ?? new Set();
    for (const listener of [...listeners]) {
      // One told before it may have unsubscribed it.
      if (listeners.has(listener)) {
        listener();
      }
    }
  }
}

// sentShown are the sent messages a conversation shows beside its items: the
// feed's, then the page's own that the feed doesn't have. landed are the ids of
// the messages the conversation's items stand for, which show as those items.
export function sentShown(feed: readonly Sent[], pressed: readonly Sent[], landed: readonly string[]): readonly Sent[] {
  const there = new Set([...feed.map((m) => m.id), ...landed]);
  return [...feed, ...pressed.filter((m) => !there.has(m.id))];
}
