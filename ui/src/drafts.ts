import type { Notice } from "./MessageBox";

// Draft is what a session's message box keeps while the person looks at
// something else.
export interface Draft {
  text: string;
  // back is the start of text that failed sends put there, in the order they
  // were sent (withBack).
  back: string;
  // warnings are the notices that belong to the text: why bunki handed it
  // back or didn't send it. They come back with the text, so the person
  // doesn't send again unawares something niwa may already have. Two messages
  // joined in one box each keep their own. They leave the box with the text.
  // One that says the message may have arrived comes back with it when the
  // send fails, and that send's own comes after it.
  warnings: readonly Notice[];
  // heldWarnings are the ones that say so of texts that left the box to be
  // held, each with its text. A held text can still come back, withdrawn or
  // refused, and brings its own with it (warningsWith).
  heldWarnings: readonly HeldWarning[];
}

// HeldWarning is a warning and the held text it's about, as it was sent.
export interface HeldWarning {
  text: string;
  warning: Notice;
}

// warningsWith parts held into the warnings about text, a held message, and
// the rest. bunki-core can keep two messages of a session at once, and joins
// texts after a blank line (held.separator), returned ones under a new id, so
// a message's words tell which warnings are its own and its id doesn't. Two
// messages with the same words can't be told apart. A warning whose text was
// delivered unseen stays among the rest, where only the same text meets it
// again.
export function warningsWith(held: readonly HeldWarning[], text: string): { its: Notice[]; rest: HeldWarning[] } {
  const whole = `\n\n${text}\n\n`;
  const about = (h: HeldWarning) => whole.includes(`\n\n${h.text}\n\n`);
  return { its: held.filter(about).map((h) => h.warning), rest: held.filter((h) => !about(h)) };
}

// withText puts text taken back from a held message into the box, after
// what the box already holds.
export function withText(current: string, text: string): string {
  if (text === "") {
    return current;
  }
  return current.trim() === "" ? text : `${current}\n\n${text}`;
}

// withBack puts sent, which niwa didn't take, back into the box: over what was
// typed since, whose end the person may be typing at, and under what an
// earlier send put there.
export function withBack(d: Draft, sent: string): Pick<Draft, "text" | "back"> {
  const led = d.back !== "" && `${d.text}\n\n`.startsWith(`${d.back}\n\n`);
  const typed = led ? d.text.slice(d.back.length).replace(/^\n\n/, "") : d.text;
  const back = led ? withText(d.back, sent) : sent;
  return { back, text: typed.trim() === "" ? back : withText(back, typed) };
}

const EMPTY: Draft = { text: "", back: "", warnings: [], heldWarnings: [] };

// Drafts holds each session's draft by the session's id, above the
// conversation, which is drawn anew for each session. An answer that comes
// after the person left still goes to the session it was asked for. It lives
// in the page's memory only, and goes with App.
export class Drafts {
  private readonly byId = new Map<string, Draft>();
  private readonly listeners = new Set<() => void>();

  get(id: string): Draft {
    return this.byId.get(id) ?? EMPTY;
  }

  change(id: string, next: (current: Draft) => Partial<Draft>): void {
    const current = this.get(id);
    this.byId.set(id, { ...current, ...next(current) });
    for (const changed of this.listeners) {
      changed();
    }
  }

  readonly subscribe = (changed: () => void): (() => void) => {
    this.listeners.add(changed);
    return () => {
      this.listeners.delete(changed);
    };
  };
}
