import { useEffect, useMemo, useRef, useState } from "react";
import { getMode, getRaiserWait, getWait, type Fetch, type ModeResult, type WaitResult } from "./api";
import { KeyedPoller, realClock, type Clock } from "./poller";
import { age, ownedNeeds, type Arranged, type NeedsByTop } from "./lineage";
import { kindWords } from "./NeedItem";
import type { ModeDoc, Need, NeedKind, TaskEntry, WaitDoc, WaitItem } from "./types";

// WAIT_CYCLE_MS is how often each stopped session's wait is read.
export const WAIT_CYCLE_MS = 5000;
// WAIT_IN_FLIGHT is how many wait reads the window has in flight at once,
// the number of wait slots bunki-core has.
export const WAIT_IN_FLIGHT = 4;
// WAIT_RETRY_MS is how long after a busy answer (503) a read is asked again,
// once, within its cycle.
export const WAIT_RETRY_MS = 1000;

// MODE_IN_FLIGHT is how many mode reads the window has in flight at once,
// the number of mode slots bunki-core has. Mode reads share the wait
// reads' cycle and retry.
export const MODE_IN_FLIGHT = 2;

// WaitRead is the page's last wait answer for a session or a raiser: the
// document the core gave, with when it arrived (milliseconds, the page's
// clock), or failed when the read got none. at is what the 10-second rule
// for a raiser answer reads (needStop); an answer built without one, as a
// test's, counts as fresh. A failed read right after an answer carries that
// answer as last (keepLast), which only the session's own wait draws, as
// stale: a raiser's stop and a notification never read it.
export type WaitAnswer = { state: "read"; doc: WaitDoc; at?: number };
export type WaitRead = WaitAnswer | { state: "failed"; last?: WaitAnswer };

// WaitsBySession holds each stopped session's latest wait read, by its id.
// A session it doesn't hold hasn't had an answer yet.
export type WaitsBySession = ReadonlyMap<string, WaitRead>;

// waitRead is what a read's result says of a session's or a raiser's wait,
// stamped with now.
export function waitRead(_key: string, r: WaitResult, now: number = Date.now()): WaitRead {
  return r.ok ? { state: "read", doc: r.value, at: now } : { state: "failed" };
}

// The wait poller's targets are keys, so one poller, with one set of 4
// slots, one cycle and one retry, reads both kinds: wait:<id> is a listed
// stopped session's harness read, raiser:<top id>:<name> a need's raiser read
// by koto's name under the top session whose tree owns the need. koto's
// session names can't hold ":" (its grammar is [a-zA-Z][a-zA-Z0-9._~-]*), so
// a raiser key splits at its last ":" whatever the top's id holds.
const WAIT_PREFIX = "wait:";
const RAISER_PREFIX = "raiser:";

export function waitKey(id: string): string {
  return WAIT_PREFIX + id;
}

export function raiserKey(top: string, name: string): string {
  return `${RAISER_PREFIX}${top}:${name}`;
}

// Target is what a key names: a session's harness read, or a raiser read.
export type Target = { kind: "wait"; id: string } | { kind: "raiser"; top: string; name: string };

// parseTarget reads a key back; undefined for a key of neither kind.
export function parseTarget(key: string): Target | undefined {
  if (key.startsWith(WAIT_PREFIX)) {
    return { kind: "wait", id: key.slice(WAIT_PREFIX.length) };
  }
  if (key.startsWith(RAISER_PREFIX)) {
    const rest = key.slice(RAISER_PREFIX.length);
    const at = rest.lastIndexOf(":");
    return at < 0 ? undefined : { kind: "raiser", top: rest.slice(0, at), name: rest.slice(at + 1) };
  }
  return undefined;
}

// readTarget makes the read a key names. A key of neither kind can't come
// from waitTargets; it reads failed rather than asking the core anything.
export function readTarget(fetchFn: Fetch, key: string): Promise<WaitResult> {
  const t = parseTarget(key);
  if (t === undefined) {
    return Promise.resolve({ ok: false, reason: "failed" });
  }
  return t.kind === "wait" ? getWait(fetchFn, t.id) : getRaiserWait(fetchFn, t.top, t.name);
}

// RaiserAnswers holds each raiser read's latest answer, by its raiser key.
export type RaiserAnswers = ReadonlyMap<string, WaitRead>;

// ModeRead is the page's last mode answer for a session: the document the
// core gave, or failed when the read got none, carrying the answer before
// it as last when that one was read (keepLast).
export type ModeAnswer = { state: "read"; doc: ModeDoc };
export type ModeRead = ModeAnswer | { state: "failed"; last?: ModeAnswer };

// ModesBySession holds the latest mode read of each session whose wait
// asked for one, by its id. A session it doesn't hold hasn't had an answer
// yet.
export type ModesBySession = ReadonlyMap<string, ModeRead>;

// modeRead is what a read's result says of a session's mode.
export function modeRead(_id: string, r: ModeResult): ModeRead {
  return r.ok ? { state: "read", doc: r.value } : { state: "failed" };
}

// keepLast is a wait or mode poller's rule for a new answer: one that
// failed right after a read keeps that read as last, so the page draws the
// last good wait, marked stale, through one failed cycle instead of
// collapsing to can't tell and back as the next cycle answers. A second
// failure in a row carries nothing, and reads can't tell.
export function keepLast<D>(prev: { state: "read"; doc: D } | { state: "failed"; last?: unknown } | undefined, next: { state: "read"; doc: D } | { state: "failed" }): typeof next | { state: "failed"; last: { state: "read"; doc: D } } {
  if (next.state === "failed" && prev?.state === "read") {
    return { state: "failed", last: prev };
  }
  return next;
}

// stopped says a session is one whose wait is read: marked your_turn or
// waiting, as bunki-core reads only those.
export function stopped(t: TaskEntry): boolean {
  return t.mark === "your_turn" || t.mark === "waiting";
}

// Stop says whether a need's raiser is stopped on it: holding (it is),
// not_holding (it isn't) or none (no mark; the raiser line says it can't
// tell).
export type Stop = "holding" | "not_holding" | "none";

// RAISER_STALE_MS is how old a raiser answer may be and still tell: older,
// with its next read still pending, it reads can't tell. The poller already
// fails a key whose cycle ends unanswered, which caps an answer's life near
// two cycles; this holds the words honest in between.
export const RAISER_STALE_MS = 10_000;

// gaveUp are the listed raiser marks no wait read is made for: a raiser not
// running, unknown or gone can't tell the person anything trustworthy about
// what it's stopped on.
const gaveUp = new Set(["not_running", "unknown", "gone"]);

// known are the marks the page draws as themselves; any other value reads
// Can't tell (Mark.tsx rowFor), so it counts as unknown here too.
const known = new Set(["working", "your_turn", "waiting", "not_running", "unknown", "gone"]);

// raiserGaveUp says a listed raiser's mark rules out a read: not running,
// unknown, gone, or a value the page doesn't know (drawn Can't tell).
export function raiserGaveUp(raiser: TaskEntry): boolean {
  return gaveUp.has(raiser.mark) || !known.has(raiser.mark);
}

// StopRead is needStop's answer with whether the read could tell. told is
// false only for a read that can't (none, failed, not ok, stale, or no
// answer yet): the band then keeps the need where its last good read put it.
// A none from the raiser's own mark or a lost connection is told: the page
// knows the raiser can't be read, so the need moves to the unmarked group.
export interface StopRead {
  stop: Stop;
  told: boolean;
}

// waitInEffect says a session's wait is on: it recorded one, and that one
// hasn't ended.
export function waitInEffect(doc: WaitDoc): boolean {
  return doc.wait !== null && doc.wait !== undefined && doc.wait.ended_at === null;
}

// waitNames says a session's wait is on and names the need. koto's blocking
// says less: it stays on an open need once a wait has named it, after that
// wait has ended and beside a later one that doesn't name it.
export function waitNames(doc: WaitDoc, identity: string): boolean {
  return waitInEffect(doc) && (doc.wait?.items ?? []).some((i) => i.kind === "need" && (i.needs ?? []).includes(identity));
}

// stopRead is needStop with whether it could tell. raiser is the need's
// listed raiser, when koto's raiser is a listed session; answer the raiser's
// wait read from the tree that owns the need (its harness read, or its read
// by name).
export function stopRead(need: Need, raiser: TaskEntry | undefined, answer: WaitRead | undefined, now: number, lost: boolean): StopRead {
  if (lost || (raiser !== undefined && raiserGaveUp(raiser))) {
    return { stop: "none", told: true };
  }
  if (answer?.state !== "read" || answer.doc.status !== "ok") {
    return { stop: "none", told: false };
  }
  if (answer.at !== undefined && now - answer.at > RAISER_STALE_MS) {
    return { stop: "none", told: false };
  }
  const blocking = (answer.doc.needs ?? []).some((n) => n.identity === need.identity && n.blocking === true);
  // A listed raiser goes by its mark, whether or not its wait is in effect: a
  // stopped one (your_turn or waiting) is stopped on its open blocking need, a
  // Working one has moved past it. An unlisted raiser has no mark, so its read
  // alone tells: it's stopped while its wait is in effect. blocking can't say
  // that, since koto may keep it on an open need after the wait has ended and
  // the raiser works again.
  const stoppedNow = raiser === undefined ? waitInEffect(answer.doc) : stopped(raiser);
  return { stop: blocking && stoppedNow ? "holding" : "not_holding", told: true };
}

// needStop says whether a need's raiser is stopped on it: none when the
// answer isn't ok, is older than RAISER_STALE_MS, the listed raiser is not
// running, unknown or gone, or the connection is lost; holding when the
// answer marks the need's identity blocking and the raiser is stopped (a
// listed one by its mark, an unlisted one while its wait is in effect);
// not_holding when it isn't blocking, isn't in the answer's needs, or the
// raiser isn't stopped.
export function needStop(need: Need, raiser: TaskEntry | undefined, answer: WaitRead | undefined, now: number, lost = false): Stop {
  return stopRead(need, raiser, answer, now, lost).stop;
}

// RaiserSource is where a need's stop comes from: no read (skip, the listed
// raiser is not running, unknown or gone), the tree's own harness read of
// the raiser (harness, it names the same koto session), the raiser read by
// name (raiser), or nothing yet (pending: the raiser's harness read hasn't
// answered, and may cover it).
export type RaiserSource = { kind: "skip" } | { kind: "harness"; id: string } | { kind: "raiser"; key: string } | { kind: "pending" };

// raiserSource picks the read a need's stop comes from, under the tree that
// owns it (top, with its members' ids). A listed raiser marked not running,
// unknown or gone is skipped. A listed raiser in the tree whose harness read
// names the same koto session as raised_by is already read: its answer
// stands in and no second read is made. While that stopped raiser's harness
// read hasn't answered yet, the source is pending, so the first cycle
// doesn't spend a slot on a read the harness answer is about to cover; once
// it answers with another session, or fails, the raiser is read by name.
// Everything else, a Working raiser included, is read by name.
export function raiserSource(need: Need, top: string, members: ReadonlySet<string>, tasks: ReadonlyMap<string, TaskEntry>, waits: WaitsBySession): RaiserSource {
  const id = need.raised_by.task_id;
  const raiser = id === undefined ? undefined : tasks.get(id);
  if (raiser !== undefined && raiserGaveUp(raiser)) {
    return { kind: "skip" };
  }
  if (raiser !== undefined && members.has(raiser.id) && stopped(raiser)) {
    const read = waits.get(raiser.id);
    if (read === undefined) {
      return { kind: "pending" };
    }
    if (read.state === "read" && read.doc.session === need.raised_by.name) {
      return { kind: "harness", id: raiser.id };
    }
  }
  return { kind: "raiser", key: raiserKey(top, need.raised_by.name) };
}

// waitTargets are the wait poller's keys: each stopped listed session's
// harness read, then each owned need's raiser read when raiserSource picks
// one, each once (two needs of one raiser in one tree cost one read). None
// while the connection is lost.
export function waitTargets(arranged: Arranged, needs: NeedsByTop, waits: WaitsBySession): string[] {
  if (arranged.lost) {
    return [];
  }
  const tasks = new Map([...arranged.placed.values()].map((p) => [p.task.id, p.task]));
  const keys = new Set([...tasks.values()].filter(stopped).map((t) => waitKey(t.id)));
  for (const tree of ownedNeeds(arranged, needs)) {
    for (const need of tree.needs) {
      const source = raiserSource(need, tree.top.id, tree.ids, tasks, waits);
      if (source.kind === "raiser") {
        keys.add(source.key);
      }
    }
  }
  return [...keys];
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
// STALE_TITLE says a wait is drawn from the read before one that failed.
export const STALE_TITLE = "From the last read; the latest read failed";
export const CANT_TELL_UPDATE = "Can't tell what it waits for. Update koto to read it.";
export const CANT_TELL_UNCONFIRMED = "Can't tell what it waits for (its record can't be confirmed)";
// The line of an interactive session stopped with nothing armed: the
// person's turn.
export const OWNER_TURN = "Turn ended";
// The lines of a session that isn't interactive and stopped with nothing
// armed, by koto's reason: nothing declared (or a wait that's null or
// ended), a lead item no signal will settle, and a wait whose items are all
// met.
export const UNARMED_NONE = "Stopped with nothing declared";
export const UNARMED_NO_SIGNAL = ", but nothing will wake it";
export const UNARMED_ALL_MET = "Its wait is over, but nothing woke it";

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
// Waiting on you for a need or a hold, Replied for a next
// instruction or an interactive session's own turn, Will resume for
// anything else armed, and the Stuck fault for a session that isn't
// interactive and stopped with nothing that will wake it. unknown, Can't tell,
// is only ever set by rowWaits (waitingCount.ts), for a wait on a question that
// couldn't be read.
export type WaitMark = "waiting" | "your_turn" | "wait" | "unarmed" | "unknown";

// SessionWait is what the page draws for a stopped session's wait. kind
// says which rule gave it:
//   - none: not stopped, lost, gone or refused, or the core no longer reads
//     it as stopped. The harness mark and no line.
//   - hold: the harness holds it on a permission, question or dialog.
//   - cant_tell: the read can't tell. The harness mark.
//   - need, next, other: an armed wait in effect, by its lead item.
//   - owner_turn: nothing armed, and the mode read says the session is
//     interactive. Replied, "Turn ended".
//   - unarmed: nothing armed, and the mode read says the session isn't
//     interactive. The Stuck fault and its reason's line.
//   - pending: no wait answer yet, or one with nothing armed (not armed, or
//     a wait that is null or ended) and no mode answer yet. The harness
//     mark and no line.
// items and recorded are the whole wait, for the selected session's header.
// sentence is the state in one sentence, for a place with room for no more, as
// Overview's entries: what the session asks (asksSentence), what it goes on
// after (goesOnSentence), or that nothing will wake it (STUCK_SENTENCE). A wait
// whose reason is vague or can't be told has none, and its line is what there is.
// stale says it was drawn from the answer before a read that failed
// (keepLast): the page shows it as that last answer, marked, rather than
// collapsing the line for one cycle.
export interface SessionWait {
  kind: "none" | "hold" | "cant_tell" | "need" | "next" | "other" | "owner_turn" | "unarmed" | "pending";
  mark?: WaitMark;
  line?: string;
  sentence?: string | undefined;
  items?: string[];
  recorded?: string;
  // since is when a session that waits for the person's next message recorded
  // that, which is when it replied.
  since?: string;
  stale?: boolean;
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

export const STUCK_SENTENCE = "Stopped, and nothing is set to wake it.";

// needSentences say what a need asks, and holdSentences what a harness hold
// does. The question itself is on the Waiting screen.
const needSentences: Record<NeedKind, string> = {
  ask: "Asks you a question.",
  action: "Asks you to do something.",
  check: "Asks you to check something.",
  review: "Asks you for a review.",
};
export const holdSentences: Record<string, string> = {
  permission: "Asks for permission.",
  question: "Asks you a question.",
  dialog: "Shows a dialog that waits for your answer.",
};

// asksSentence is what a session asks with the need of this identity, when an ok
// needs answer or the wait read says its kind; undefined when neither does.
export function asksSentence(identity: string, doc: WaitDoc | undefined, ctx: WaitContext): string | undefined {
  const kind = needText(identity, ctx.needs)?.need_kind ?? doc?.needs?.find((n) => n.identity === identity)?.need_kind;
  return kind !== undefined && Object.hasOwn(needSentences, kind) ? needSentences[kind] : undefined;
}

// goesOnAfter is what a session goes on after, as the end of a sentence.
// Undefined for an item that names nothing a person would know: an event, or a
// kind the page doesn't.
function goesOnAfter(item: WaitItem, ctx: WaitContext): string | undefined {
  switch (item.kind) {
    case "session": {
      const [first, ...others] = item.sessions ?? [];
      if (first === undefined) {
        return undefined;
      }
      const name = (first.task === undefined ? undefined : ctx.names?.get(first.task)) ?? first.name;
      return others.length === 0 ? `when ${name} finishes` : `when ${others.length + 1} sessions finish`;
    }
    case "checks":
      return "when the checks finish";
    case "task":
      return "when background work finishes";
    case "time": {
      const ms = item.at === undefined ? NaN : Date.parse(item.at);
      if (Number.isNaN(ms)) {
        return undefined;
      }
      const then = dayAndTime(ms, ctx.timeZone);
      return then.day === dayAndTime(ctx.now, ctx.timeZone).day ? `at ${then.time}` : `on ${then.date} at ${then.time}`;
    }
  }
  return undefined;
}

// goesOnSentence says what a session that will resume goes on after, from its
// wait's unmet items, as in "Goes on by itself at 22:45." Undefined when there are
// several, since koto wakes a session for each of them and doesn't say which it
// goes on after, and when the one there is names nothing a person would know.
export function goesOnSentence(open: readonly WaitItem[], ctx: WaitContext): string | undefined {
  const [only, ...others] = open;
  const after = only === undefined || others.length > 0 ? undefined : goesOnAfter(only, ctx);
  return after === undefined ? undefined : cutLine(`Goes on by itself ${after}.`);
}

// neededBy is koto's identity for each question a wait is still on. An item may
// name several, some of them answered: when the wait read lists any of them as
// open, those are the ones it's on, and else all it names.
export function neededBy(given: WaitRead | undefined): string[] {
  const read = given?.state === "failed" ? given.last : given;
  if (read?.state !== "read") {
    return [];
  }
  const { wait, needs } = read.doc;
  return (wait?.items ?? []).filter((i) => i.kind === "need" && unmet(i)).flatMap((i) => {
    const named = i.needs ?? [];
    const open = named.filter((id) => needs?.some((n) => n.identity === id));
    return open.length > 0 ? open : named;
  });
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
  const asks = tagged !== undefined ? asksSentence(tagged, undefined, ctx) : kind !== undefined && Object.hasOwn(holdSentences, kind) ? holdSentences[kind] : undefined;
  return { kind: "hold", mark: "waiting", line: cutLine(tagged === undefined ? words : needLine(tagged, undefined, ctx)), sentence: asks };
}

// needsMode says a wait answer leaves the stop to the mode read: an ok
// answer with nothing armed, whether koto says it isn't armed or its wait
// is null or ended.
export function needsMode(given: WaitRead | undefined): boolean {
  const read = given?.state === "failed" ? given.last : given;
  if (read?.state !== "read" || read.doc.status !== "ok") {
    return false;
  }
  const wait = read.doc.wait;
  return read.doc.armed !== true || wait === null || wait === undefined || wait.ended_at !== null;
}

// leadLine is a wait's line from its first unmet item in lead order, with
// " +N more" for the other unmet ones, cut to max; undefined when no item
// is unmet.
function leadLine(open: readonly WaitItem[], doc: WaitDoc, ctx: WaitContext, max: number = LINE_MAX): string | undefined {
  const lead = open[0];
  if (lead === undefined) {
    return undefined;
  }
  const more = open.length - 1;
  return cutLine(more > 0 ? `${itemWords(lead, doc, ctx)} +${more} ${MORE}` : itemWords(lead, doc, ctx), max);
}

// HEADER_ITEMS is how many of a wait's items the header lists; the rest
// are counted on one "+N more" line, so a wait koto records with many items
// can't push the conversation down the window.
export const HEADER_ITEMS = 8;

// whole is the header's list of a wait's items, unmet first, then met with
// " (done)", each group in lead order, at most HEADER_ITEMS of them and a
// "+N more" line for the rest, and when it was recorded.
function whole(ordered: readonly WaitItem[], recordedAt: string, doc: WaitDoc, ctx: WaitContext): Pick<SessionWait, "items" | "recorded"> {
  const all = [...ordered.filter(unmet), ...ordered.filter((i) => !unmet(i))];
  const items = all.slice(0, HEADER_ITEMS).map((i) => cutLine(unmet(i) ? itemWords(i, doc, ctx) : `${itemWords(i, doc, ctx)} ${DONE}`));
  if (all.length > HEADER_ITEMS) {
    items.push(`+${all.length - HEADER_ITEMS} ${MORE}`);
  }
  const ago = age(recordedAt, ctx.now);
  return ago === "" ? { items } : { items, recorded: `${RECORDED} ${ago}` };
}

// unarmedLine is the line of a session that isn't interactive and stopped
// with nothing armed, from koto's reason. A wait that's null or ended has
// nothing declared whatever the reason says. A no-signal wait names its
// lead, cut so the ending still fits.
function unarmedLine(doc: WaitDoc, ctx: WaitContext): string {
  const wait = doc.wait;
  if (wait === null || wait === undefined || wait.ended_at !== null) {
    return UNARMED_NONE;
  }
  if (doc.reason === "all-met") {
    return UNARMED_ALL_MET;
  }
  if (doc.reason === "no-signal") {
    const lead = leadLine(inLeadOrder(wait.items).filter(unmet), doc, ctx, LINE_MAX - [...UNARMED_NO_SIGNAL].length);
    if (lead !== undefined) {
      return `${lead}${UNARMED_NO_SIGNAL}`;
    }
  }
  return UNARMED_NONE;
}

// modeWait is rule 5: an ok wait answer with nothing armed, decided by the
// mode read. Interactive is the person's turn, not interactive the Stuck
// fault, a mode read that can't tell or failed is can't tell, and no mode
// answer yet (or one the core didn't ask koto for, as the session's mark
// moved on) is pending.
function modeWait(doc: WaitDoc, mode: ModeRead | undefined, ctx: WaitContext): SessionWait {
  if (mode === undefined) {
    return PENDING;
  }
  if (mode.state === "failed" && mode.last !== undefined) {
    return { ...modeWait(doc, mode.last, ctx), stale: true };
  }
  if (mode.state !== "read" || mode.doc.status === "unreadable") {
    return { kind: "cant_tell", line: CANT_TELL };
  }
  const wait = doc.wait;
  const header = wait === null || wait === undefined ? {} : whole(inLeadOrder(wait.items), wait.recorded_at, doc, ctx);
  switch (mode.doc.status) {
    case "interactive":
      return { kind: "owner_turn", mark: "your_turn", line: OWNER_TURN, ...header };
    case "not_interactive":
      return { kind: "unarmed", mark: "unarmed", line: unarmedLine(doc, ctx), sentence: STUCK_SENTENCE, ...header };
  }
  return PENDING;
}

// sessionWait is what one session's wait read says, by the design's rules
// in order: a session that isn't stopped, or is lost, gone or refused, has
// none; a harness hold keeps Waiting on you and its words; a read that
// can't tell keeps the harness mark with its can't-tell line; an armed wait
// in effect leads with its first unmet item; anything else is decided by
// the mode read, and shows the harness mark with no line until it answers.
export function sessionWait(t: TaskEntry, read: WaitRead | undefined, ctx: WaitContext, mode?: ModeRead): SessionWait {
  if (!stopped(t) || ctx.lost === true || t.can_message === false) {
    return NONE;
  }
  if (t.mark === "waiting") {
    return harnessHold(t, ctx);
  }
  if (read === undefined) {
    return PENDING;
  }
  if (read.state === "failed" && read.last !== undefined) {
    return { ...sessionWait(t, read.last, ctx, mode), stale: true };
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
  if (needsMode(read) || wait === null || wait === undefined) {
    return modeWait(doc, mode, ctx);
  }
  const ordered = inLeadOrder(wait.items);
  const open = ordered.filter(unmet);
  const lead = open[0];
  const line = leadLine(open, doc, ctx);
  if (lead === undefined || line === undefined) {
    return { kind: "cant_tell", line: CANT_TELL };
  }
  const header = whole(ordered, wait.recorded_at, doc, ctx);
  if (lead.kind === "need") {
    const id = openNeed(lead, doc, ctx);
    return { kind: "need", mark: "waiting", line, sentence: id === undefined ? undefined : asksSentence(id, doc, ctx), ...header };
  }
  if (lead.kind === "next-instruction") {
    return { kind: "next", mark: "your_turn", line, since: wait.recorded_at, ...header };
  }
  return { kind: "other", mark: "wait", line, sentence: goesOnSentence(open, ctx), ...header };
}

// SessionWaits holds what each listed session's wait says, by its id.
export type SessionWaits = ReadonlyMap<string, SessionWait>;

// sessionWaits works out every listed session's wait once per draw.
export function sessionWaits(tasks: readonly TaskEntry[], waits: WaitsBySession, ctx: WaitContext, modes: ModesBySession = new Map()): SessionWaits {
  const out = new Map<string, SessionWait>();
  for (const t of tasks) {
    out.set(t.id, sessionWait(t, waits.get(t.id), ctx, modes.get(t.id)));
  }
  return out;
}

// modeIds are the sessions whose mode is read, in the order given: each
// stopped at its turn with no harness hold, still able to take a message,
// whose current wait answer leaves the stop to the mode read. A session
// whose wait answer is anything else, or that has none yet, gets no mode
// read.
export function modeIds(tasks: readonly TaskEntry[], waits: WaitsBySession): string[] {
  return tasks.filter((t) => t.mark === "your_turn" && t.can_message !== false && needsMode(waits.get(t.id))).map((t) => t.id);
}

// unarmedHidden counts the sessions a collapsed node hides whose wait reads
// as the Stuck fault.
export function unarmedHidden(hidden: readonly string[], waits: SessionWaits): number {
  return hidden.filter((id) => waits.get(id)?.kind === "unarmed").length;
}

// WaitPoller reads each target's wait once a cycle, at most WAIT_IN_FLIGHT
// at a time, and asks a busy answer again once after WAIT_RETRY_MS within
// the cycle. Its keys are opaque to it: App names harness and raiser
// targets (waitKey, raiserKey) and readTarget dispatches them, so both kinds
// share the 4 slots, the cycle and the retry. A key newly named is asked
// before any already queued, so a raiser that just appeared, or a session
// that just stopped, isn't left behind a full queue. now stamps each answer
// for the 10-second rule. cycleEnd hears the end of each cycle.
export class WaitPoller extends KeyedPoller<WaitResult, WaitRead> {
  constructor(
    read: (key: string) => Promise<WaitResult>,
    onChange: (answers: ReadonlyMap<string, WaitRead>) => void,
    onRefused: () => void = () => {},
    clock: Clock = realClock,
    now: () => number = Date.now,
    cycleEnd?: () => void,
  ) {
    super(
      {
        cycleMs: WAIT_CYCLE_MS,
        inFlight: WAIT_IN_FLIGHT,
        retryMs: WAIT_RETRY_MS,
        newcomersFirst: true,
        read,
        thrown: { ok: false, reason: "failed" },
        busy: (r) => !r.ok && r.reason === "busy",
        refused: (r) => !r.ok && r.reason === "refused",
        answer: (key, r) => waitRead(key, r, now()),
        failed: { state: "failed" },
        keep: keepLast,
        ...(cycleEnd === undefined ? {} : { cycleEnd }),
      },
      onChange,
      onRefused,
      clock,
    );
  }
}

// ModePoller reads the mode of each session named once a cycle, on the
// wait reads' cycle, at most MODE_IN_FLIGHT at a time, asks a busy answer
// again once after WAIT_RETRY_MS within the cycle, and asks a session newly
// named before any already queued, so a stop that just lost its wait is
// decided first.
export class ModePoller extends KeyedPoller<ModeResult, ModeRead> {
  constructor(read: (id: string) => Promise<ModeResult>, onChange: (answers: ModesBySession) => void, onRefused: () => void = () => {}, clock: Clock = realClock) {
    super(
      {
        cycleMs: WAIT_CYCLE_MS,
        inFlight: MODE_IN_FLIGHT,
        retryMs: WAIT_RETRY_MS,
        newcomersFirst: true,
        read,
        thrown: { ok: false, reason: "failed" },
        busy: (r) => !r.ok && r.reason === "busy",
        refused: (r) => !r.ok && r.reason === "refused",
        answer: modeRead,
        failed: { state: "failed" },
        keep: keepLast,
      },
      onChange,
      onRefused,
      clock,
    );
  }
}

// useModes keeps a ModePoller running while the view is mounted, reading
// the modes of the sessions named, and gives the answers it holds.
export function useModes(fetchFn: Fetch, ids: string[], onRefused?: () => void): ModesBySession {
  const [answers, setAnswers] = useState<ModesBySession>(() => new Map());
  const latest = useRef({ fetchFn, onRefused });
  latest.current = { fetchFn, onRefused };
  const poller = useRef<ModePoller | null>(null);
  const key = ids.join("\n");

  useEffect(() => {
    const p = new ModePoller(
      (id) => getMode(latest.current.fetchFn, id),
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

// WaitAnswers are the wait poller's answers split by target kind: each
// stopped session's harness read by its id, and each raiser read by its
// raiser key.
export interface WaitAnswers {
  waits: WaitsBySession;
  raisers: RaiserAnswers;
}

// splitAnswers splits the poller's answers by key kind.
export function splitAnswers(answers: ReadonlyMap<string, WaitRead>): WaitAnswers {
  const waits = new Map<string, WaitRead>();
  const raisers = new Map<string, WaitRead>();
  for (const [key, read] of answers) {
    const t = parseTarget(key);
    if (t?.kind === "wait") {
      waits.set(t.id, read);
    } else if (t?.kind === "raiser") {
      raisers.set(key, read);
    }
  }
  return { waits, raisers };
}

// useWaits keeps a WaitPoller running while the view is mounted and gives
// the answers it holds split by kind. targetsFor names the targets to read
// (waitTargets) from the harness answers held, so a raiser whose harness
// answer just came in is dropped or added in the same draw, not one draw
// late. It reads with the fetchFn of the latest draw. onCycle, when given,
// hears the end of each 5-second cycle.
export function useWaits(fetchFn: Fetch, targetsFor: (waits: WaitsBySession) => string[], onRefused?: () => void, onCycle?: () => void): WaitAnswers {
  const [answers, setAnswers] = useState<ReadonlyMap<string, WaitRead>>(() => new Map());
  const latest = useRef({ fetchFn, onRefused, onCycle });
  latest.current = { fetchFn, onRefused, onCycle };
  const poller = useRef<WaitPoller | null>(null);
  const split = useMemo(() => splitAnswers(answers), [answers]);
  const key = useMemo(() => targetsFor(split.waits).join("\n"), [targetsFor, split.waits]);

  useEffect(() => {
    const p = new WaitPoller(
      (target) => readTarget(latest.current.fetchFn, target),
      setAnswers,
      () => latest.current.onRefused?.(),
      realClock,
      Date.now,
      () => latest.current.onCycle?.(),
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

  return split;
}
