import { useEffect, useRef, useState } from "react";
import { getWait, type Fetch, type WaitResult } from "./api";
import { KeyedPoller, realClock, type Clock } from "./poller";
import { age, type NeedsByTop } from "./lineage";
import { kindWords } from "./NeedItem";
import type { Need, NeedKind, TaskEntry, WaitDoc, WaitItem } from "./types";

// WAIT_CYCLE_MS is how often each stopped session's wait is read.
export const WAIT_CYCLE_MS = 5000;
// WAIT_IN_FLIGHT is how many wait reads the window has in flight at once,
// the number of wait slots bunki-core has.
export const WAIT_IN_FLIGHT = 4;
// WAIT_RETRY_MS is how long after a busy answer (503) a read is asked again,
// once, within its cycle.
export const WAIT_RETRY_MS = 1000;

// WaitRead is the page's last wait answer for a session: the document the
// core gave, or failed when the read got none.
export type WaitRead = { state: "read"; doc: WaitDoc } | { state: "failed" };

// WaitsBySession holds each stopped session's latest wait read, by its id.
// A session it doesn't hold hasn't had an answer yet.
export type WaitsBySession = ReadonlyMap<string, WaitRead>;

// waitRead is what a read's result says of a session's wait.
export function waitRead(_id: string, r: WaitResult): WaitRead {
  return r.ok ? { state: "read", doc: r.value } : { state: "failed" };
}

// stopped says a session is one whose wait is read: marked Your turn or
// Waiting, as bunki-core reads only those.
export function stopped(t: TaskEntry): boolean {
  return t.mark === "your_turn" || t.mark === "waiting";
}

// The words a wait line is made of. The words test reads them: "background
// task" is the one place the word "task" may show.
export const WAIT_NEXT = "Waiting for your next instruction";
export const WAIT_TASK = "Waiting on a background task";
export const WAITING_ON = "Waiting on";
export const WAITING_ON_YOU = "Waiting on you";
export const WAITING_UNTIL = "Waiting until";
export const MORE = "more";
export const DONE = "(done)";
export const RECORDED = "Recorded";
// The lines of a stopped session whose wait can't be told.
export const CANT_TELL = "Can't tell what it waits for";
export const CANT_TELL_UPDATE = "Can't tell what it waits for. Update koto to read it.";
export const CANT_TELL_UNCONFIRMED = "Can't tell what it waits for (its record can't be confirmed)";

// holdWords name what a harness hold is stopped on.
export const holdWords: Record<string, string> = {
  permission: "Permission prompt",
  question: "Question",
  dialog: "Dialog",
};

// LINE_MAX is the most code points a wait line has; a longer one is cut.
export const LINE_MAX = 120;

// LEAD_ORDER is the order a wait's items lead in; a kind not named here
// comes after every one that is.
export const LEAD_ORDER = ["need", "next-instruction", "session", "checks", "task", "time", "event"];

// WaitMark is the mark a wait draws in place of the harness mark: the gold
// Waiting on you for a need or a hold, the gold Your turn for a next
// instruction, and the new Waiting for anything else armed.
export type WaitMark = "waiting" | "your_turn" | "wait";

// SessionWait is what the page draws for a stopped session's wait. kind
// says which rule gave it:
//   - none: not stopped, lost, gone or refused, or the core no longer reads
//     it as stopped. The harness mark and no line.
//   - hold: the harness holds it on a permission, question or dialog.
//   - cant_tell: the read can't tell. The harness mark.
//   - need, next, other: an armed wait in effect, by its lead item.
//   - pending: no answer yet, or an answer that isn't armed, whose wait is
//     null or ended. The harness mark and no line, until the mode read
//     decides it.
// items and recorded are the whole wait, for the selected session's header.
export interface SessionWait {
  kind: "none" | "hold" | "cant_tell" | "need" | "next" | "other" | "pending";
  mark?: WaitMark;
  line?: string;
  items?: string[];
  recorded?: string;
}

// WaitContext is what a wait's words are made from beyond the read: the
// needs answers that hold each need's text, the listed sessions' names by
// id, the clock, the time zone a time is shown in (the viewer's when not
// given) and whether the connection is lost.
export interface WaitContext {
  needs?: NeedsByTop | undefined;
  names?: ReadonlyMap<string, string> | undefined;
  now: number;
  timeZone?: string | undefined;
  lost?: boolean | undefined;
}

const NONE: SessionWait = { kind: "none" };
const PENDING: SessionWait = { kind: "pending" };

// rank is an item's place in LEAD_ORDER.
function rank(kind: string): number {
  const i = LEAD_ORDER.indexOf(kind);
  return i < 0 ? LEAD_ORDER.length : i;
}

// inLeadOrder is items in LEAD_ORDER, ties in koto's order.
function inLeadOrder(items: readonly WaitItem[]): WaitItem[] {
  return items
    .map((item, i) => ({ item, i }))
    .sort((a, b) => rank(a.item.kind) - rank(b.item.kind) || a.i - b.i)
    .map(({ item }) => item);
}

// unmet says an item still holds the wait: met false or "unknown".
function unmet(item: WaitItem): boolean {
  return item.met !== true;
}

// needText finds an identity in any tree's ok needs answer: its kind and
// text. The text is the needs read's; the stop mark is the tree's own.
export function needText(identity: string, needs: NeedsByTop | undefined): Need | undefined {
  for (const read of needs?.values() ?? []) {
    if (read.state === "ok") {
      const found = read.needs.find((n) => n.identity === identity);
      if (found !== undefined) {
        return found;
      }
    }
  }
  return undefined;
}

// needLine is the line of one need: "Waiting on you: " and its kind word,
// then its text when an ok needs answer holds it. The kind comes from that
// answer, else from the wait read's own needs, else it reads as an ask.
export function needLine(identity: string, doc: WaitDoc | undefined, ctx: WaitContext): string {
  const found = needText(identity, ctx.needs);
  const kind: NeedKind = found?.need_kind ?? doc?.needs?.find((n) => n.identity === identity)?.need_kind ?? "ask";
  const word = Object.hasOwn(kindWords, kind) ? kindWords[kind] : kindWords.ask;
  return found === undefined ? `${WAITING_ON_YOU}: ${word}` : `${WAITING_ON_YOU}: ${word} ${found.text}`;
}

// openNeed is the need a need item reads: the first it names that is open,
// in the wait read's needs or a needs answer, else the first it names.
function openNeed(item: WaitItem, doc: WaitDoc, ctx: WaitContext): string | undefined {
  const named = item.needs ?? [];
  const open = (id: string) => doc.needs?.some((n) => n.identity === id) === true || needText(id, ctx.needs) !== undefined;
  return named.find(open) ?? named[0];
}

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

// dayAndTime splits ms into its day and its HH:MM in the time zone.
function dayAndTime(ms: number, timeZone: string | undefined): { day: string; date: string; time: string } {
  const parts = new Intl.DateTimeFormat("en-US", {
    timeZone,
    year: "numeric",
    month: "numeric",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  }).formatToParts(ms);
  const part = (type: string) => parts.find((p) => p.type === type)?.value ?? "";
  const month = Number(part("month"));
  return {
    day: `${part("year")}-${part("month")}-${part("day")}`,
    date: `${Number(part("day"))} ${MONTHS[month - 1] ?? ""}`,
    time: `${part("hour").padStart(2, "0")}:${part("minute")}`,
  };
}

// timeWords is when a time item's wait ends: "14:30" today, "18 Dec 14:30"
// on another day, in the viewer's time zone. A time the page can't read
// shows as koto gave it.
export function timeWords(at: string, now: number, timeZone?: string): string {
  const ms = Date.parse(at);
  if (Number.isNaN(ms)) {
    return at;
  }
  const then = dayAndTime(ms, timeZone);
  return then.day === dayAndTime(now, timeZone).day ? then.time : `${then.date} ${then.time}`;
}

// itemWords are one item's words, as its line reads when it leads.
export function itemWords(item: WaitItem, doc: WaitDoc, ctx: WaitContext): string {
  switch (item.kind) {
    case "need": {
      const id = openNeed(item, doc, ctx);
      return id === undefined ? `${WAITING_ON_YOU}: ${kindWords.ask}` : needLine(id, doc, ctx);
    }
    case "next-instruction":
      return WAIT_NEXT;
    case "session": {
      const sessions = item.sessions ?? [];
      const only = sessions.length === 1 ? sessions[0] : undefined;
      if (only !== undefined) {
        const listed = only.task === undefined ? undefined : ctx.names?.get(only.task);
        return `${WAITING_ON} ${listed ?? only.name}`;
      }
      return sessions.length > 1 ? `${WAITING_ON} ${sessions.length} sessions` : `${WAITING_ON}: ${item.kind}`;
    }
    case "checks":
      return item.checks !== undefined && item.checks.length > 0 ? `${WAITING_ON} checks: ${item.checks.join(", ")}` : `${WAITING_ON} checks`;
    case "task":
      return WAIT_TASK;
    case "time":
      return item.at === undefined ? `${WAITING_ON}: ${item.kind}` : `${WAITING_UNTIL} ${timeWords(item.at, ctx.now, ctx.timeZone)}`;
    case "event":
      return `${WAITING_ON}: ${item.event ?? item.kind}`;
    default:
      return `${WAITING_ON}: ${item.kind}`;
  }
}

// UNITS splits a line into what a cut can't go inside: an escape the core
// wrote for a hidden or reordering character, or one code point.
const UNITS = /\\u[0-9a-fA-F]{4}|\\U[0-9a-fA-F]{8}|[\s\S]/gu;

// cutLine cuts a line longer than max code points to at most max, ending
// "...". An escape that would straddle the cut is dropped whole, so a cut
// line never ends inside one.
export function cutLine(line: string, max: number = LINE_MAX): string {
  if ([...line].length <= max) {
    return line;
  }
  const room = max - 3;
  let kept = "";
  let length = 0;
  for (const [unit] of line.matchAll(UNITS)) {
    const n = [...unit].length;
    if (length + n > room) {
      break;
    }
    kept += unit;
    length += n;
  }
  return `${kept}...`;
}

// harnessHold is a stopped session's hold line: the tagged need's line when
// its dialog names a need an ok needs answer holds, else the hold's words.
function harnessHold(t: TaskEntry, ctx: WaitContext): SessionWait {
  const tagged = (t.dialog_needs ?? []).find((id) => needText(id, ctx.needs) !== undefined);
  const kind = t.wait?.kind;
  const words = kind !== undefined && Object.hasOwn(holdWords, kind) ? (holdWords[kind] as string) : WAITING_ON_YOU;
  return { kind: "hold", mark: "waiting", line: cutLine(tagged === undefined ? words : needLine(tagged, undefined, ctx)) };
}

// sessionWait is what one session's wait read says, by the design's rules
// in order: a session that isn't stopped, or is lost, gone or refused, has
// none; a harness hold keeps Waiting on you and its words; a read that
// can't tell keeps the harness mark with its can't-tell line; an armed wait
// in effect leads with its first unmet item; anything else waits on the
// mode read and shows the harness mark with no line.
export function sessionWait(t: TaskEntry, read: WaitRead | undefined, ctx: WaitContext): SessionWait {
  if (!stopped(t) || ctx.lost === true || t.can_message === false) {
    return NONE;
  }
  if (t.mark === "waiting") {
    return harnessHold(t, ctx);
  }
  if (read === undefined) {
    return PENDING;
  }
  if (read.state !== "read") {
    return { kind: "cant_tell", line: CANT_TELL };
  }
  const doc = read.doc;
  switch (doc.status) {
    case "update_koto":
      return { kind: "cant_tell", line: CANT_TELL_UPDATE };
    case "unreadable":
      return { kind: "cant_tell", line: CANT_TELL };
    case "unconfirmed":
      return { kind: "cant_tell", line: CANT_TELL_UNCONFIRMED };
    case "not_stopped":
      return NONE;
  }
  const wait = doc.wait;
  if (doc.armed !== true || wait === null || wait === undefined || wait.ended_at !== null) {
    return PENDING;
  }
  const ordered = inLeadOrder(wait.items);
  const open = ordered.filter(unmet);
  const lead = open[0];
  if (lead === undefined) {
    return { kind: "cant_tell", line: CANT_TELL };
  }
  const more = open.length - 1;
  const line = cutLine(more > 0 ? `${itemWords(lead, doc, ctx)} +${more} ${MORE}` : itemWords(lead, doc, ctx));
  const items = [
    ...open.map((i) => cutLine(itemWords(i, doc, ctx))),
    ...ordered.filter((i) => !unmet(i)).map((i) => cutLine(`${itemWords(i, doc, ctx)} ${DONE}`)),
  ];
  const ago = age(wait.recorded_at, ctx.now);
  const whole: Pick<SessionWait, "items" | "recorded"> = ago === "" ? { items } : { items, recorded: `${RECORDED} ${ago}` };
  if (lead.kind === "need") {
    return { kind: "need", mark: "waiting", line, ...whole };
  }
  if (lead.kind === "next-instruction") {
    return { kind: "next", mark: "your_turn", line, ...whole };
  }
  return { kind: "other", mark: "wait", line, ...whole };
}

// SessionWaits holds what each listed session's wait says, by its id.
export type SessionWaits = ReadonlyMap<string, SessionWait>;

// sessionWaits works out every listed session's wait once per draw.
export function sessionWaits(tasks: readonly TaskEntry[], waits: WaitsBySession, ctx: WaitContext): SessionWaits {
  const out = new Map<string, SessionWait>();
  for (const t of tasks) {
    out.set(t.id, sessionWait(t, waits.get(t.id), ctx));
  }
  return out;
}

// WaitPoller reads each stopped session's wait once a cycle, at most
// WAIT_IN_FLIGHT at a time, and asks a busy answer again once after
// WAIT_RETRY_MS within the cycle.
export class WaitPoller extends KeyedPoller<WaitResult, WaitRead> {
  constructor(read: (id: string) => Promise<WaitResult>, onChange: (answers: WaitsBySession) => void, onRefused: () => void = () => {}, clock: Clock = realClock) {
    super(
      {
        cycleMs: WAIT_CYCLE_MS,
        inFlight: WAIT_IN_FLIGHT,
        retryMs: WAIT_RETRY_MS,
        read,
        thrown: { ok: false, reason: "failed" },
        busy: (r) => !r.ok && r.reason === "busy",
        refused: (r) => !r.ok && r.reason === "refused",
        answer: waitRead,
        failed: { state: "failed" },
      },
      onChange,
      onRefused,
      clock,
    );
  }
}

// useWaits keeps a WaitPoller running while the view is mounted, reading
// the waits of the sessions named, and gives the answers it holds. It reads
// with the fetchFn of the latest draw.
export function useWaits(fetchFn: Fetch, ids: string[], onRefused?: () => void): WaitsBySession {
  const [answers, setAnswers] = useState<WaitsBySession>(() => new Map());
  const latest = useRef({ fetchFn, onRefused });
  latest.current = { fetchFn, onRefused };
  const poller = useRef<WaitPoller | null>(null);
  const key = ids.join("\n");

  useEffect(() => {
    const p = new WaitPoller(
      (id) => getWait(latest.current.fetchFn, id),
      setAnswers,
      () => latest.current.onRefused?.(),
    );
    poller.current = p;
    p.start();
    return () => {
      p.stop();
      poller.current = null;
    };
  }, []);

  useEffect(() => {
    poller.current?.setKeys(key === "" ? [] : key.split("\n"));
  }, [key]);

  return answers;
}
