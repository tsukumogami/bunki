import type { BandItem, BandTree, NeedsBand, Placed, ReadTrouble } from "./lineage";
import type { TaskEntry } from "./types";
import { asksSentence, CANT_TELL, neededBy, needLine, notYours, WAITING_ON_YOU, type SessionWait, type SessionWaits, type WaitContext, type WaitsBySession } from "./waits";

// Which sessions wait on the person, and the count of them. needsBand decides
// what is open and what was read; this only reads its answer. The rows, the
// count over the list, the Waiting screen and Overview's first line all
// take it from here, so none of them can say another number.

// The sentences for what the count may lack, each a whole sentence, since
// they're read out one after the other.
export const LIST_READING = "The session list is still being read.";
export const LIST_MAY_LACK = "Some sessions may be missing.";
export const QUESTIONS_READING = "Some sessions' questions are still being read.";
export const COUNT_LOST = "Can't be read: connection lost.";

// Waiting is what the count says. ids are the sessions that wait on the
// person, each once. text is the number as drawn: "9", "9+" while there may be
// more, "0+" while none was found and there may be one, and "" for none, or
// when no number can be told. why has a sentence for each thing the number may
// lack. askedBy says which session each open question counts for, by koto's
// identity for the question.
export interface Waiting {
  ids: string[];
  text: string;
  why: string[];
  askedBy: ReadonlyMap<string, string>;
}

// NAMED is how many sessions a sentence names before it counts the rest.
const NAMED = 3;

// named lists names as a sentence does: "a", "a and b", "a, b, c and 2 more".
function named(names: readonly string[]): string {
  const shown = names.length > NAMED ? [...names.slice(0, NAMED), `${names.length - NAMED} more`] : [...names];
  const last = shown.pop() ?? "";
  return shown.length === 0 ? last : `${shown.join(", ")} and ${last}`;
}

// troubleSentences say what each kind of trouble keeps from the count.
export const troubleSentences: Record<ReadTrouble, (names: string) => string> = {
  failed: (names) => `Questions of ${names} can't be read.`,
  update_koto: (names) => `Questions of ${names} can't be read. Update koto to read them.`,
  reading: (names) => `Questions of ${names} are still being read.`,
  slow: (names) => `Questions of ${names} may be out of date.`,
  unread: (names) => `Some questions of ${names} can't be read.`,
  family_unread: (names) => `Questions raised after ${names} was continued can't be read. Update koto to read them.`,
};
const TROUBLE_ORDER = Object.keys(troubleSentences) as ReadTrouble[];

// notCounted is said of sessions whose rows can't read Waiting on you, though
// something of theirs is open: the number leaves them out.
function notCounted(names: string): string {
  return `Requests of ${names} aren't counted: no message gets through there.`;
}

// canRead says a session's row can say Waiting on you: one that's gone, or
// that niwa refused a message to, keeps the word for that.
function canRead(task: TaskEntry): boolean {
  return task.mark !== "gone" && task.can_message !== false;
}

// WaitingCard is one session with all it asks of the person: session, the top
// session it's under, and its items, each with the tree it's from. counted says
// it's in the count, as every one is whose row can read Waiting on you.
export interface WaitingCard {
  session: Placed;
  top: Placed;
  counted: boolean;
  items: { item: BandItem; tree: BandTree }[];
}

// cardsOf sorts what's open by the session that waits, each session once, in
// the order of its first item. A harness wait is its own session's. A question
// is the listed session's that raised it, or its tree's top session's when that
// one isn't listed or its row can't say so. A wait merged with a question is the
// one session's both are of.
export function cardsOf(trees: readonly BandTree[]): WaitingCard[] {
  const cards = new Map<string, WaitingCard>();
  for (const tree of trees) {
    for (const item of tree.items) {
      const raiser = item.kind === "wait" ? undefined : item.raiser;
      const session = item.kind === "wait" ? item.entry : raiser !== undefined && canRead(raiser.task) ? raiser : tree.top;
      const { id } = session.task;
      const card = cards.get(id) ?? { session, top: tree.top, counted: canRead(session.task), items: [] };
      card.items.push({ item, tree });
      cards.set(id, card);
    }
  }
  return [...cards.values()];
}

// waitingOf works out the count from the band: the sessions cardsOf finds, so
// the Waiting screen's cards and the number can't disagree. listed is false
// until a session list has been read.
export function waitingOf(band: NeedsBand, listed = true): Waiting {
  const cards = cardsOf(band.trees);
  const ids = cards.filter((c) => c.counted).map((c) => c.session.task.id);
  const askedBy = new Map(cards.flatMap((c) => c.items.flatMap(({ item }): [string, string][] => (item.kind === "need" ? [[item.need.identity, c.session.task.id]] : []))));
  if (band.choosing === true) {
    return { ids: [], text: "", why: [], askedBy: new Map() };
  }
  if (band.state === "lost") {
    return { ids: [], text: "", why: [COUNT_LOST], askedBy: new Map() };
  }
  const why = !listed ? [LIST_READING] : band.listShort ? [LIST_MAY_LACK] : [];
  for (const kind of TROUBLE_ORDER) {
    const names = band.troubles.filter((t) => t.trouble === kind).map((t) => t.top.task.name);
    if (names.length > 0) {
      why.push(troubleSentences[kind](named(names)));
    }
  }
  const out = cards.filter((c) => !c.counted).map((c) => c.session.task.name);
  if (out.length > 0) {
    why.push(notCounted(named(out)));
  }
  // The band also reads while it's unknown which sessions belong together.
  if (why.length === 0 && band.state === "reading") {
    why.push(QUESTIONS_READING);
  }
  const text = why.length > 0 ? `${ids.length}+` : ids.length === 0 ? "" : `${ids.length}`;
  return { ids, text, why, askedBy };
}

// howMany is the count in words, for a screen reader and the Waiting screen's
// first line.
export function howMany({ ids, text }: Waiting): string {
  const sessions = `${ids.length} ${ids.length === 1 ? "session" : "sessions"}`;
  if (!text.endsWith("+")) {
    return ids.length === 0 ? "No sessions" : sessions;
  }
  return ids.length === 0 ? "None found so far" : `At least ${sessions}`;
}

// countName is the count's accessible name: what it is, how many, and what the
// number may lack. With the connection lost it gives no number.
export function countName(waiting: Waiting, lost: boolean): string {
  return [`${WAITING_ON_YOU}${lost ? "" : `: ${howMany(waiting)}`}.`, ...waiting.why].join(" ");
}

// answerTo is the line of a session whose wait is on a question another
// session put to the person.
export function answerTo(name: string): string {
  return `Waiting on your answer to ${name}`;
}

// answerSentence is that line as one sentence, for a place with room for no more.
export function answerSentence(name: string): string {
  return `Goes on by itself when ${name} has your answer.`;
}

// rowWaits is what each session's wait draws once it's known who waits on the
// person: Waiting on you for exactly the sessions counted, whatever else they
// do. A wait on a question that counts for another session goes on by itself
// once that one is answered, so it reads Will resume, and one on a question that
// no answer of koto's holds can't be told. A question that waits on somebody else,
// or on nobody, has no say in either. Neither lists a question as the person's: the line
// says another thing, and the session that waits lists it.
export function rowWaits(waits: SessionWaits, waiting: Waiting, reads: WaitsBySession, ctx: WaitContext): SessionWaits {
  const counted = new Set(waiting.ids);
  const out = new Map(waits);
  for (const [id, wait] of waits) {
    if (counted.has(id)) {
      if (wait.mark !== "waiting") {
        const asked = [...waiting.askedBy].find(([, session]) => session === id);
        const line = asked === undefined ? WAITING_ON_YOU : needLine(asked[0], ctx);
        out.set(id, { ...wait, kind: "need", mark: "waiting", line, sentence: asked === undefined ? undefined : asksSentence(asked[0], ctx) });
      }
      continue;
    }
    if (wait.kind !== "need") {
      continue;
    }
    const asked = neededBy(reads.get(id)).filter((identity) => !notYours(identity, ctx.needs));
    const sessions = asked.map((identity) => waiting.askedBy.get(identity));
    const other = sessions.includes(undefined) || sessions[0] === id ? undefined : sessions[0];
    const name = other === undefined ? undefined : (ctx.names?.get(other) ?? other);
    const told: SessionWait = name === undefined ? { kind: "cant_tell", mark: "unknown", line: CANT_TELL } : { kind: "other", mark: "wait", line: answerTo(name), sentence: answerSentence(name) };
    if (wait.stale !== undefined) {
      told.stale = wait.stale;
    }
    out.set(id, told);
  }
  return out;
}
