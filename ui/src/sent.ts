import type { Held, Item, TaskEntry } from "./types";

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
  // mayHold says bunki can hold it, as it does any message but one that
  // interrupts the turn: a session can be busy that the list has as done.
  mayHold: boolean;
  // before is the held message that was there at the press, and how often it
  // held this text without any message of this page. A held message keeps its
  // id while text joins it, and gets another one once its text has gone.
  before: { held: string; times: number } | undefined;
  // strip is the held message whose strip has shown this one, which doesn't
  // stand in the conversation any more. It still has an item to come.
  strip?: string;
  // went says that bunki is sending that held message. out says that it reached
  // the session: the strip said so, or shows only what was added meanwhile.
  // Until its item comes the message stands again.
  went?: boolean;
  out?: "delivered" | "replaced";
  // item is the record's item that is the message, found before niwa answered.
  // The message comes back if niwa says it didn't take it.
  item?: string;
  // told is set once the session was done and no item was found: whether the
  // box says that the message was sent. It says so until the next press.
  told?: boolean;
}

// Quiet is how the conversation ends while a message is still open and the
// session isn't working, and how many reads in a row said so.
interface Quiet {
  items: readonly Item[];
  task: Task;
  end: string;
  reads: number;
}

// SETTLED is how many such reads, of the conversation and of the list, show
// that the session is done. The last text of a turn that still runs reads as
// its closing message, and the mark comes from another read, which may be from
// before that turn.
const SETTLED = 3;

// SentOf is what the page keeps for one session, the oldest message first.
export interface SentOf {
  messages: readonly SentMessage[];
  // taken are the ids of the items that are a sent message, so that none is
  // taken for a second one.
  taken: readonly string[];
  // withdrawn are the held messages whose text came back into the box. The list
  // still has one until it's read again.
  withdrawn: readonly string[];
  quiet?: Quiet;
}

export const NOTHING_SENT: SentOf = { messages: [], taken: [], withdrawn: [] };

type Task = Pick<TaskEntry, "mark" | "held">;

// Shown is what the page shows of a session when it works out which of its
// messages still stand.
export interface Shown {
  // items are the conversation's, a new array for each read of it.
  items: readonly Item[];
  // earlier says the record holds items before these.
  earlier: boolean;
  // unrecorded says bunki can't read the record of this kind of session, so no
  // item will ever show a message.
  unrecorded?: boolean;
  // task is the session in the list, a new object for each read of that.
  task: Task | undefined;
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
// each after a blank line. Each keeps the space at its own ends there, which
// the record drops at the ends of the whole.
export function timesIn(joined: string, text: string): number {
  const one = text.trim();
  if (one === "") {
    return 0;
  }
  const isSpace = (at: number) => /\s/.test(joined.charAt(at));
  let count = 0;
  let at = joined.indexOf(one);
  while (at >= 0) {
    let [start, end] = [at, at + one.length];
    while (isSpace(start - 1)) {
      start--;
    }
    while (isSpace(end)) {
      end++;
    }
    const begins = start === 0 || joined.slice(start, at).includes("\n\n");
    const ends = end === joined.length || joined.slice(at + one.length, end).includes("\n\n");
    const is = begins && ends;
    count += is ? 1 : 0;
    // Two in a row share the blank line between them.
    at = joined.indexOf(one, is ? at + one.length : at + 1);
  }
  return count;
}

// stripOf is the held message the strip shows; the box tells of a delivered or
// returned one.
function stripOf(held: Held | undefined, withdrawn: readonly string[]): Held | undefined {
  return (held?.state === "waiting" || held?.state === "sending") && !withdrawn.includes(held.id) ? held : undefined;
}

// mayBeHeld says m is in a strip, or may yet be.
function mayBeHeld(m: SentMessage): boolean {
  return m.state === "held" || (m.state === "sending" && m.mayHold);
}

// inStrip says whether strip holds m: it has the text once more than it had
// before the press and than the older messages of this page in it account for.
function inStrip(m: SentMessage, strip: Held, messages: readonly SentMessage[]): boolean {
  if (!mayBeHeld(m)) {
    return false;
  }
  let others = m.before?.held === strip.id ? m.before.times : 0;
  for (const o of messages) {
    if (o.id < m.id && o.strip === strip.id) {
      others += timesIn(o.text, m.text);
    }
  }
  return timesIn(strip.text, m.text) > others;
}

// isJoined says whether bunki sent m, which it held, in one message with
// others: that can happen before the page has seen the strip.
function isJoined(p: Prompt, m: SentMessage): boolean {
  return m.state === "held" && p.at >= m.pressed && p.text !== cleaned(m.text) && timesIn(p.text, m.text) > 0;
}

// wasAdded says whether next, which took the place of the strip that had m, is
// what was added while bunki sent that, m included: the last ones were.
function wasAdded(m: SentMessage, next: Held, messages: readonly SentMessage[]): boolean {
  const later = messages.reduce((sum, o) => sum + (o.id > m.id && (o.state === "held" || o.strip === m.strip) && o.out === undefined ? timesIn(o.text, m.text) : 0), 0);
  return timesIn(next.text, m.text) > later;
}

// inStripNow is m as the held message in the list has it. The older of messages
// are taken in already.
function inStripNow(m: SentMessage, held: Held | undefined, strip: Held | undefined, messages: readonly SentMessage[]): SentMessage {
  if (m.strip === undefined) {
    return strip !== undefined && inStrip(m, strip, messages) ? { ...m, strip: strip.id, went: strip.state === "sending" } : m;
  }
  if (m.out !== undefined || held === undefined) {
    return m;
  }
  if (held.id !== m.strip) {
    if (strip === undefined || m.went !== true) {
      return m;
    }
    return wasAdded(m, strip, messages) ? { ...m, strip: strip.id, went: strip.state === "sending" } : { ...m, out: "replaced" };
  }
  if (held.state === "delivered") {
    return { ...m, out: "delivered" };
  }
  const went = held.state === "sending";
  return strip === undefined || went === m.went ? m : { ...m, went };
}

// turnOf is who comes first when an item can be more than one message: one that
// went to the session, then one the strip shows, or that bunki still holds, or
// that was withdrawn in another window, and last one nobody can tell about,
// which may never have arrived. Among equals the oldest comes first.
function turnOf(m: SentMessage, strip: Held | undefined): number {
  if (m.state === "unknown") {
    return 2;
  }
  const isHeld = (m.state === "held" || m.strip !== undefined) && m.out === undefined;
  return isHeld && (m.went !== true || m.strip === strip?.id) ? 1 : 0;
}

// settle is kept once what's shown is taken in: each item is one
// message only, the first it can be (turnOf). It gives kept itself when nothing
// changed, and asked again with its own answer it soon does, so it can run while
// drawing.
export function settle(kept: SentOf, shown: Shown): SentOf {
  if (kept.messages.length === 0) {
    return kept;
  }
  const held = shown.task?.held;
  const strip = stripOf(held, kept.withdrawn);
  const all = [...kept.messages];
  for (const [i, m] of all.entries()) {
    all[i] = inStripNow(m, held, strip, all);
  }
  const turns = [...all].sort((a, b) => turnOf(a, strip) - turnOf(b, strip));
  const taken = new Set(kept.taken);
  const found = new Map<number, string>();
  const tie = (p: Prompt, m: SentMessage) => {
    taken.add(p.id);
    found.set(m.id, p.id);
  };
  const open = (m: SentMessage) => m.item === undefined && !found.has(m.id);
  const prompts = promptsOf(shown.items, taken);
  for (const p of prompts) {
    const m = turns.find((m) => open(m) && isSame(p, m));
    if (m !== undefined) {
      tie(p, m);
    }
  }
  const whole = new Set(found.values());
  for (const m of all) {
    // What the strip still shows, or what is another message whole, isn't it.
    const elsewhere = m.strip !== undefined && m.strip === strip?.id;
    for (const p of open(m) && !elsewhere ? prompts.filter((p) => !whole.has(p.id) && isJoined(p, m)) : []) {
      tie(p, m);
    }
  }
  let changed = false;
  const messages = all.flatMap((m, i) => {
    const item = m.item ?? found.get(m.id);
    if (item !== undefined && m.state !== "sending") {
      changed = true;
      return [];
    }
    changed ||= item !== m.item || m !== kept.messages[i];
    return [item === undefined || item === m.item ? m : { ...m, item }];
  });
  return finish(changed ? { ...kept, messages, taken: [...taken] } : kept, shown);
}

// finish settles what's still open once the session is done with a turn that
// began after the press: nothing waits in it any more, so the record has the
// message in other words, or won't have it. A new prompt with other words may
// have come from somewhere else, so nobody can tell, and the box says that the
// message was sent. It's the same when all that the page has of the record is
// from after the press. With no record to read, a message niwa took is
// told at once.
function finish(kept: SentOf, shown: Shown): SentOf {
  const { quiet: was, ...rest } = kept;
  const { items, task } = shown;
  if (shown.unrecorded === true) {
    const gone = (m: SentMessage) => m.state === "taken" || (m.state === "held" && m.out !== undefined);
    return kept.messages.some(gone) ? { ...rest, messages: kept.messages.map((m) => (gone(m) ? over(m) : m)) } : kept;
  }
  const strip = stripOf(task?.held, kept.withdrawn)?.id;
  const open = kept.messages.filter((m) => m.told === undefined && (m.strip === undefined || m.strip !== strip));
  const first = Date.parse(items.find((item) => item.time !== undefined)?.time ?? "");
  const missed = (m: SentMessage) => shown.earlier && m.pressed < first;
  const prompts = promptsOf(items, new Set());
  const past = (m: SentMessage) => missed(m) || prompts.some((p) => p.at >= m.pressed);
  const done = task?.mark === "your_turn" || task?.mark === "not_running";
  // One on its way may be the prompt's too, so its answer comes first.
  if (!done || items.length === 0 || !open.some(past) || kept.messages.some((m) => m.state === "sending")) {
    return was === undefined ? kept : rest;
  }
  // A turn that ends in calls keeps its last item while they go on, and the
  // one before that counts them.
  const end = JSON.stringify([items.length, items.slice(-2)]);
  if (was !== undefined && was.end === end && (was.items === items || was.task === task)) {
    return kept;
  }
  const quiet = { items, task, end, reads: was?.end === end ? was.reads + 1 : 1 };
  if (quiet.reads < SETTLED) {
    return { ...rest, quiet };
  }
  return { ...rest, messages: kept.messages.map((m) => (open.includes(m) && past(m) ? over(m) : m)) };
}

// over is m once it stands no longer. The box tells of a delivered held message
// itself.
function over(m: SentMessage): SentMessage {
  return { ...m, state: "unknown", told: stands(m) && m.out !== "delivered" };
}

function stands(m: SentMessage): boolean {
  return m.item === undefined && (m.strip === undefined || m.out !== undefined) && m.state !== "unknown";
}

// standing are the messages a conversation shows after its items.
export function standing(settled: SentOf): readonly SentMessage[] {
  return settled.messages.filter(stands);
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
  // held is the session's held message in the list the page shows, and mayHold
  // whether bunki can hold this one.
  press(session: string, text: string, now: number, held: Held | undefined, mayHold = true): number {
    const kept = this.of(session);
    const id = ++this.made;
    const strip = stripOf(held, kept.withdrawn);
    const mine = kept.messages.reduce((sum, m) => sum + (m.strip !== undefined && m.strip === strip?.id ? timesIn(m.text, text) : 0), 0);
    const before = strip === undefined ? undefined : { held: strip.id, times: Math.max(0, timesIn(strip.text, text) - mine) };
    const messages = kept.messages.map((m) => (m.told === true ? { ...m, told: false } : m));
    this.put(session, {
      messages: [...messages, { id, text, pressed: now, state: "sending", mayHold, before }],
      taken: kept.taken,
      withdrawn: kept.withdrawn,
    });
    return id;
  }

  // holding says that a message sent to interrupt goes to be held after all.
  holding(session: string, id: number): void {
    const kept = this.of(session);
    this.put(session, { ...kept, messages: kept.messages.map((m) => (m.id === id ? { ...m, mayHold: true } : m)) });
  }

  // answered says what became of a message; "failed" takes it out, since its
  // text goes back into the box. It gives whether the message was still kept: a
  // withdrawal can take a held one out before niwa's answer to it.
  answered(session: string, id: number, state: Exclude<SentState, "sending"> | "failed"): boolean {
    const kept = this.of(session);
    const m = kept.messages.find((m) => m.id === id);
    if (m === undefined) {
      return false;
    }
    const { item, strip, went, out, ...rest } = m;
    // niwa doesn't have a failed or held one yet, so the item that looked like
    // it is another's; and bunki doesn't hold one that went another way.
    const itsItem = state === "failed" || state === "held" ? undefined : item;
    const next: SentMessage = {
      ...rest,
      state: state === "failed" ? "unknown" : state,
      ...(state === "held" && strip !== undefined ? { strip } : {}),
      ...(state === "held" && went !== undefined ? { went } : {}),
      ...(state === "held" && out !== undefined ? { out } : {}),
    };
    this.put(session, {
      ...kept,
      messages: kept.messages.flatMap((o) => (o !== m ? [o] : state === "failed" || itsItem !== undefined ? [] : [next])),
      taken: item !== undefined && itsItem === undefined ? kept.taken.filter((t) => t !== item) : kept.taken,
    });
    return true;
  }

  // back takes out the messages that were in the held message id, whose text
  // came back into the box, the newest first: an older one with the same words
  // has gone to the session. One whose answer isn't in yet comes last, and only
  // for text that nothing else put there.
  back(session: string, id: string, text: string): void {
    const kept = this.of(session);
    const newest = [...kept.messages].reverse();
    const isHeld = (m: SentMessage) => m.out === undefined && (m.state === "held" || m.strip !== undefined);
    const out: SentMessage[] = [];
    for (const m of [...newest.filter(isHeld), ...newest.filter((m) => m.state === "sending" && m.mayHold && m.strip === undefined)]) {
      const same = out.filter((o) => o.text.trim() === m.text.trim()).length;
      const others = !isHeld(m) && m.before?.held === id ? m.before.times : 0;
      if (timesIn(text, m.text) > same + others) {
        out.push(m);
      }
    }
    this.put(session, { ...kept, messages: kept.messages.filter((m) => !out.includes(m)), withdrawn: [...kept.withdrawn, id] });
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
