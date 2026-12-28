import type { Held, Item } from "./types";

// The messages the page has sent and the record doesn't show yet. One stands
// in its conversation from the press until an item of the record, or the held
// strip, shows it instead. settle works out which do, from what is being
// drawn, so the message goes in the draw its item comes in.

// SentState is what the page knows of a message: it's on its way, niwa took
// it, bunki holds it until the turn ends, or nobody can tell. One nobody can
// tell about is back in the box and isn't shown, but an item of the record can
// still be it, and then is no other message's.
export type SentState = "sending" | "taken" | "held" | "unknown";

export interface SentMessage {
  id: number;
  text: string;
  // pressed is when Send was pressed, in milliseconds. The record's times are
  // the same computer's.
  pressed: number;
  state: SentState;
  // strips is how often the held strip must hold the text before it shows this
  // message, since it may hold the same words of an earlier one.
  strips: number;
  // stripped says the strip showed it before niwa answered. If the person has
  // withdrawn it by then, it's in the box and nowhere else.
  stripped?: boolean;
  // item is the record's item that is the message, found before niwa answered.
  // The message comes back if niwa says it didn't take it.
  item?: string;
  // told says the conversation gave the message up without an item for it, so
  // the box says that it was sent, until the next press.
  told?: boolean;
}

// Quiet is how the conversation ends while a message is still open and the
// session isn't working, and how many reads in a row said so.
interface Quiet {
  items: readonly Item[];
  last: string;
  reads: number;
}

// SETTLED is how many such reads show that the session is done. The last text
// of a turn that still runs reads as its closing message, and the mark comes
// from another read, which may be from before the turn. The third read of the
// record began after the list was read again, so its mark is newer than the
// end it shows.
const SETTLED = 3;

// SentOf is what the page keeps for one session, the oldest message first.
export interface SentOf {
  messages: readonly SentMessage[];
  // taken are the ids of the items that are a sent message, so that none is
  // taken for a second one.
  taken: readonly string[];
  quiet?: Quiet;
}

export const NOTHING_SENT: SentOf = { messages: [], taken: [] };

// Shown is what the page shows of a session when it works out which of its
// messages still stand.
export interface Shown {
  items: readonly Item[];
  // earlier says the record holds items before these.
  earlier: boolean;
  // working says the session may still have messages it hasn't taken up.
  working: boolean;
  held: Held | undefined;
}

// cleaned is text as the record's reader gives it: no space at its ends, and
// one space between a command and what follows it.
export function cleaned(text: string): string {
  const trimmed = text.trim();
  return trimmed.startsWith("/") ? trimmed.replace(/^(\S+)\s+/, "$1 ") : trimmed;
}

interface Prompt {
  id: string;
  at: number;
  text: string;
  // command is set for a command the session doesn't know, of which the record
  // has the name alone.
  command: boolean;
}

// promptsOf are the items that may be sent messages. One without a time can't
// be told from an earlier one, so it's left out.
function promptsOf(items: readonly Item[], taken: ReadonlySet<string>): Prompt[] {
  return items.flatMap((item) => {
    if ((item.kind !== "prompt" && item.kind !== "unknown_command") || taken.has(item.id)) {
      return [];
    }
    const at = Date.parse(item.time ?? "");
    return Number.isNaN(at) ? [] : [{ id: item.id, at, text: cleaned(item.text ?? ""), command: item.kind === "unknown_command" }];
  });
}

// NIWA is how the words start that niwa puts ahead of a message. The core takes
// them off, but may not know those of another niwa.
const NIWA = /^(?:This turn resumes your session|Before this stop you were|\[niwa retask notice\]|niwa authority|niwa changed the authority)/;

// isSame says whether p is m, word for word. A prompt with other words may
// have come from somewhere else, however long m has waited: a busy session
// takes a message up minutes after niwa took it.
function isSame(p: Prompt, m: SentMessage): boolean {
  const text = cleaned(m.text);
  if (p.at < m.pressed) {
    return false;
  }
  return p.command ? p.text === text.split(" ", 1)[0] : p.text === text || (NIWA.test(p.text) && p.text.endsWith(`\n\n${text}`));
}

// timesIn is how often joined has text among the texts bunki joined in it,
// each after a blank line.
export function timesIn(joined: string, text: string): number {
  const [all, one] = [`\n\n${joined.trim()}\n\n`, `\n\n${text.trim()}\n\n`];
  let count = 0;
  // Two in a row share the blank line between them.
  for (let at = all.indexOf(one); at >= 0; at = all.indexOf(one, at + one.length - 2)) {
    count++;
  }
  return count;
}

// inStrip says whether the held strip shows m, or has shown it: a held message
// that was delivered or handed back since is told by the box.
function inStrip(m: SentMessage, held: Held | undefined): boolean {
  return (m.state === "held" || m.state === "sending") && timesIn(held?.text ?? "", m.text) >= m.strips;
}

// isJoined says whether bunki sent m, which it held, in one message with
// others: that can happen before the page has seen the strip.
function isJoined(p: Prompt, m: SentMessage): boolean {
  return m.state === "held" && p.at >= m.pressed && p.text !== cleaned(m.text) && timesIn(p.text, m.text) > 0;
}

// settle is kept once what's shown is taken in: each item is the oldest
// message it can be, and no other's. It gives kept itself when nothing
// changed, and the same answer when asked again, so it can run while drawing.
export function settle(kept: SentOf, shown: Shown): SentOf {
  if (kept.messages.length === 0) {
    return kept;
  }
  const taken = new Set(kept.taken);
  const found = new Map<number, string>();
  const tie = (p: Prompt, m: SentMessage) => {
    taken.add(p.id);
    found.set(m.id, p.id);
  };
  const open = (m: SentMessage) => m.item === undefined && !found.has(m.id);
  const prompts = promptsOf(shown.items, taken);
  for (const p of prompts) {
    // One nobody can tell about may never have arrived, so the others come
    // before it.
    const m =
      kept.messages.find((m) => open(m) && m.state !== "unknown" && isSame(p, m)) ?? kept.messages.find((m) => open(m) && isSame(p, m));
    if (m !== undefined) {
      tie(p, m);
    }
  }
  for (const m of kept.messages) {
    for (const p of open(m) ? prompts.filter((p) => isJoined(p, m)) : []) {
      tie(p, m);
    }
  }
  // Someone who comes back to a session that has long moved on finds a part of
  // the record that starts after the message. A session still at work may have
  // it waiting even so.
  const first = Date.parse(shown.items.find((item) => item.time !== undefined)?.time ?? "");
  const passed = (m: SentMessage) => shown.earlier && !shown.working && m.pressed < first;
  let changed = found.size > 0;
  const messages = kept.messages.flatMap((m) => {
    const item = m.item ?? found.get(m.id);
    if (m.state === "sending") {
      const stripped = m.stripped === true || inStrip(m, shown.held);
      if (item === m.item && stripped === (m.stripped === true)) {
        return [m];
      }
      changed = true;
      return [{ ...m, stripped, ...(item === undefined ? {} : { item }) }];
    }
    if (item !== undefined || (m.state === "held" && inStrip(m, shown.held)) || passed(m)) {
      changed = true;
      return [];
    }
    return [m];
  });
  const next = changed ? { ...kept, messages, taken: [...taken] } : kept;
  return finish(next, shown);
}

// finish settles what's still open once the session is done with a turn that
// began after the press: nothing waits in it any more, so the record has the
// message in other words, or won't have it. A single new prompt that is no
// other message's is then the single message. Otherwise nobody can tell, and
// the box says it was sent.
function finish(kept: SentOf, shown: Shown): SentOf {
  const began = promptsOf(shown.items, new Set());
  const open = standing(kept);
  const over = (m: SentMessage) => m.state !== "sending" && began.some((p) => p.at >= m.pressed);
  const last = shown.items.at(-1)?.id;
  if (shown.working || last === undefined || !open.some(over)) {
    if (kept.quiet === undefined) {
      return kept;
    }
    const { quiet: _, ...rest } = kept;
    return rest;
  }
  const was = kept.quiet;
  const quiet = was?.items === shown.items ? was : { items: shown.items, last, reads: was?.last === last ? was.reads + 1 : 1 };
  // One on its way may be the prompt's too, so its answer comes first.
  if (quiet.reads < SETTLED || open.some((m) => m.state === "sending")) {
    return quiet === was ? kept : { ...kept, quiet };
  }
  const { quiet: _, ...rest } = kept;
  const [only, second] = open;
  const [prompt, another] = promptsOf(shown.items, new Set(kept.taken)).filter((p) => only !== undefined && p.at >= only.pressed);
  if (second === undefined && prompt !== undefined && another === undefined) {
    return { messages: kept.messages.filter((m) => m !== only), taken: [...kept.taken, prompt.id] };
  }
  return { ...rest, messages: kept.messages.map((m) => (open.includes(m) && over(m) ? { ...m, state: "unknown", told: true } : m)) };
}

// standing are the messages a conversation shows after its items.
export function standing(settled: SentOf): readonly SentMessage[] {
  return settled.messages.filter((m) => m.item === undefined && m.state !== "unknown" && m.stripped !== true);
}

// told are the messages the box says were sent.
export function told(settled: SentOf): readonly SentMessage[] {
  return settled.messages.filter((m) => m.told === true);
}

// SentMessages keeps the sent messages of every session, above the
// conversation, which is drawn anew for each. It lives in the page's memory
// only.
export class SentMessages {
  private readonly bySession = new Map<string, SentOf>();
  private readonly last = new Map<string, Promise<unknown>>();
  private readonly listeners = new Set<() => void>();
  private made = 0;

  of(session: string): SentOf {
    return this.bySession.get(session) ?? NOTHING_SENT;
  }

  // press keeps a message as sent at now, and gives the id it's answered by.
  press(session: string, text: string, now: number, held: Held | undefined): number {
    const kept = this.of(session);
    const id = ++this.made;
    const alike = kept.messages.filter((m) => (m.state === "sending" || m.state === "held") && !inStrip(m, held) && m.text.trim() === text.trim());
    const strips = timesIn(held?.text ?? "", text) + alike.length + 1;
    const before = kept.messages.map(({ told: _, ...m }) => m);
    this.put(session, { ...kept, messages: [...before, { id, text, pressed: now, state: "sending", strips }] });
    return id;
  }

  // answered says what became of a message; "failed" takes it out, since its
  // text goes back into the box.
  answered(session: string, id: number, state: Exclude<SentState, "sending"> | "failed"): void {
    const kept = this.of(session);
    const m = kept.messages.find((m) => m.id === id);
    if (m === undefined) {
      return;
    }
    const shows = state === "held" ? m.stripped === true : m.item !== undefined;
    if (shows && state !== "failed") {
      this.put(session, { ...kept, messages: kept.messages.filter((o) => o !== m) });
      return;
    }
    // niwa doesn't have it, so the item that looked like it is another's.
    const { item, stripped: _, ...rest } = m;
    this.put(session, {
      ...kept,
      messages: kept.messages.flatMap((o) => (o !== m ? [o] : state === "failed" ? [] : [{ ...rest, state }])),
      taken: item === undefined ? kept.taken : kept.taken.filter((t) => t !== item),
    });
  }

  // take keeps what was drawn (settle).
  take(session: string, shown: Shown): void {
    const kept = this.of(session);
    const settled = settle(kept, shown);
    if (settled !== kept) {
      this.put(session, settled);
    }
  }

  // inTurn runs send once the session's earlier sends have answered, so that
  // two messages reach niwa in the order they were pressed.
  inTurn<T>(session: string, send: () => Promise<T>): Promise<T> {
    const mine = (this.last.get(session) ?? Promise.resolve()).then(send, send);
    this.last.set(session, mine);
    return mine;
  }

  readonly subscribe = (changed: () => void): (() => void) => {
    this.listeners.add(changed);
    return () => {
      this.listeners.delete(changed);
    };
  };

  private put(session: string, next: SentOf): void {
    this.bySession.set(session, next);
    for (const changed of this.listeners) {
      changed();
    }
  }
}
