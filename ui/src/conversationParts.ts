import type { CallFact, Conversation, Item } from "./types";

// A conversation is read in parts: the latest one, which each read asks for
// again from its start, and those Earlier messages loaded before it. Here is
// what the page keeps of them, and the conversation it shows from them.

// Part is one that Earlier messages loaded: its items, oldest first, the
// cursors of its start and its end, and whether the record holds lines before
// it. awaited are the ids of the calls the page saw at work in it and hasn't seen
// end, and unsure how many reads in a row left all of those untold. busy says that
// the last read of it was answered busy. untold says that it couldn't be read again
// as it was, so what it said of a call at work may be over.
export interface Part {
  items: Item[];
  start: string;
  end: string;
  earlier: boolean;
  awaited: readonly string[];
  unsure: number;
  busy: boolean;
  untold: boolean;
}

// isRunning says that a call has no result yet.
const isRunning = (c: CallFact) => c.state === "running";

// hasRunning says that an item is a run with a call at work.
export function hasRunning(item: Item): boolean {
  return item.list?.some(isRunning) === true;
}

// UNSURE_READS is how many reads in a row wait for a call that can't be told, about
// a minute's: some calls never get a result.
export const UNSURE_READS = 12;

// awaitedIn is which of items' calls may still get a result: those at work, and
// those of was that can't be told now, for UNSURE_READS. bunki-core can't tell what
// became of a call once a prompt came after it, and yet its result can still follow.
export function awaitedIn(items: Item[], was: Pick<Part, "awaited" | "unsure"> = { awaited: [], unsure: 0 }): Pick<Part, "awaited" | "unsure"> {
  const unsure = items.some(hasRunning) ? 0 : was.unsure + 1;
  const mayEnd = (c: CallFact) => isRunning(c) || (c.state === "unknown" && unsure < UNSURE_READS && was.awaited.includes(c.id));
  return { awaited: items.flatMap((item) => (item.list ?? []).filter(mayEnd).map((c) => c.id)), unsure };
}

// goesOn says that a part's calls can still change, so it has to be read again:
// a record only grows, and in what's written only a call without its result
// waits for something.
export function goesOn(part: Part): boolean {
  return part.awaited.length > 0;
}

// samePart finds, among parts, the one with the edges of part.
export function samePart(parts: readonly Part[], part: Pick<Part, "start" | "end">): number {
  return parts.findIndex((p) => p.start === part.start && p.end === part.end);
}

// keepItems is what a read gave, with each item that hasn't changed the same
// object as before. The view draws an item again only when it's another one.
export function keepItems(was: Item[], now: Item[]): Item[] {
  const before = new Map(was.map((item) => [item.id, item]));
  const kept = now.map((item) => {
    const old = before.get(item.id);
    return old !== undefined && JSON.stringify(old) === JSON.stringify(item) ? old : item;
  });
  return kept.length === was.length && kept.every((item, i) => item === was[i]) ? was : kept;
}

// isLost says that a read found no record, or none it could read.
export function isLost(conversation: Conversation): boolean {
  return conversation.status === "nothing_recorded" || conversation.status === "unreadable";
}

// nextConversation is what the page keeps of the latest part once now is read.
// When the record of an open conversation goes, its items stay.
export function nextConversation(was: Conversation | null, now: Conversation): Conversation {
  const items = was?.items ?? [];
  return { ...now, items: isLost(now) ? items : keepItems(items, now.items) };
}

const untoldItems = new WeakMap<Item, Item>();

// withoutRunning is the item with "can't tell" for each of its calls at work. It's
// made once for each item, so the view doesn't draw it anew at every read.
function withoutRunning(item: Item): Item {
  if (!hasRunning(item)) {
    return item;
  }
  const made = untoldItems.get(item) ?? { ...item, list: item.list?.map((c): CallFact => (isRunning(c) ? { ...c, state: "unknown" } : c)) ?? [] };
  untoldItems.set(item, made);
  return made;
}

// joined is the conversation the page shows: the items of the parts before the
// latest, oldest first, then the latest's.
export function joined(conversation: Conversation | null, parts: readonly Part[]): Conversation | null {
  const [first] = parts;
  if (conversation === null || first === undefined || conversation.status === "other_agent") {
    return conversation;
  }
  const older = parts.flatMap((p) => (p.untold ? p.items.map(withoutRunning) : p.items));
  return { ...conversation, items: [...older, ...conversation.items], earlier: first.earlier };
}
