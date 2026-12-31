import type { Placed } from "./lineage";
import { STALE_TITLE, waitedWords, type SessionWait, type Waited } from "./waits";

// STUCK_ADVICE is what the card of a Stuck session says, and what the person
// can do about it. One stopped on a question that isn't known to be the
// person's says whom that waits on in place of the first sentence.
const WRITE_TO_IT = "Write to it to get it going.";
export const STUCK_ADVICE = `It stopped partway, and nothing is set to start it again. ${WRITE_TO_IT}`;

// RowFacts is what the page knows of a session beyond what its row shows.
export interface RowFacts {
  placed: Placed;
  wait?: SessionWait | undefined;
  // cantTell says the row reads Can't tell because the connection is lost or
  // was: nothing said of its wait can be trusted then.
  cantTell: boolean;
  // several says the list holds more than one workspace, so the session's own
  // is worth a word.
  several: boolean;
  // under is how many sessions are below it in the tree, when that's known.
  under?: number | undefined;
  // hidden says that they're folded away, holds that the selected session is
  // among them, and stuck how many of them are Stuck.
  hidden: boolean;
  holds: boolean;
  stuck: number;
  now: number;
}

// ago is how long ago something was, as the end of a sentence. Every time in the
// card comes from here, and the one in the hover text of Overview's names.
export function ago(then: string | null, now: number, form: keyof Waited): string | undefined {
  const words = then === null ? undefined : waitedWords((now - Date.parse(then)) / 1000)?.[form];
  return words === undefined ? undefined : words === "now" ? "just now" : `${words} ago`;
}

const ended = (line: string) => (/[.!?]$/.test(line) ? line : `${line}.`);

// waitSentence says what the session waits for, or how long ago it stopped when
// it only waits to be written to. A wait whose reason is vague has its line.
function waitSentence(wait: SessionWait | undefined, now: number, form: keyof Waited): string | undefined {
  if (wait === undefined) {
    return undefined;
  }
  if (wait.kind === "unarmed") {
    return wait.notForYou === undefined ? STUCK_ADVICE : `${ended(wait.notForYou)} ${WRITE_TO_IT}`;
  }
  if (wait.kind === "next") {
    const replied = ago(wait.since ?? null, now, form);
    if (replied !== undefined) {
      return `Replied ${replied}.`;
    }
  }
  return wait.sentence ?? (wait.line === undefined ? undefined : ended(wait.line));
}

const NUMBERS = ["No", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten"];
const count = (n: number) => NUMBERS[n] ?? `${n}`;
const sessions = (n: number) => `${count(n)} ${n === 1 ? "session" : "sessions"}`;

function startSentence({ task, starter }: Placed, now: number, form: keyof Waited): string | undefined {
  const by = starter === undefined ? "" : starter.kind === "person" ? " by you" : ` by ${starter.name}`;
  const when = ago(task.created, now, form);
  if (when === undefined) {
    return by === "" ? undefined : `Started${by}.`;
  }
  return by === "" ? `Started ${when}.` : `Started${by}, ${when}.`;
}

// underSentence says how many sessions are under a row: those a folded one
// hides, and those of one that works and so has nothing else to say.
function underSentence({ under = 0, hidden, holds, stuck, placed }: RowFacts): string | undefined {
  if (under === 0 || (!hidden && placed.task.mark !== "working")) {
    return undefined;
  }
  if (!hidden) {
    return `${sessions(under)} under it.`;
  }
  const more = [holds && (under === 1 ? "the selected one" : "the selected one among them"), stuck > 0 && `${count(stuck).toLowerCase()} stuck`].filter(Boolean);
  return `${[`${sessions(under)} hidden under it`, ...more].join(", ")}.`;
}

// rowSentences is what a row leaves out: what its session waits for, why it
// can't take messages, who started it and when, its workspace, and what's under
// it. The card beside the row shows it, and a screen reader hears it as the
// row's description, with its times in full: "4 minutes ago" where the card has
// "4 min ago". The name and the state's word aren't in it, since the row's own
// text has both.
export function rowSentences(facts: RowFacts, form: keyof Waited): string {
  const { placed, wait, cantTell, several, now } = facts;
  const { task, workspace } = placed;
  const said = cantTell ? undefined : waitSentence(wait, now, form);
  return [
    said,
    said !== undefined && wait?.stale === true ? ended(STALE_TITLE) : undefined,
    task.can_message === false && task.message_sentence ? ended(task.message_sentence) : undefined,
    startSentence(placed, now, form),
    several && workspace !== "" ? `In ${workspace}.` : undefined,
    underSentence(facts),
  ]
    .filter((s) => s !== undefined)
    .join(" ");
}
