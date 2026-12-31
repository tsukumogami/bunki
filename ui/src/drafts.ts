import type { Notice } from "./MessageBox";

// Draft is what a session's message box keeps while the person looks at
// something else.
export interface Draft {
  text: string;
  // sending says a send hasn't answered yet, so the box sends nothing else meanwhile.
  sending: boolean;
  // onItsWay is what that send handed over, from the press until its answer. It
  // isn't in text: the box is empty after the press, and what it holds from then
  // on was typed since, or came back, whatever its words are.
  onItsWay?: OnItsWay | undefined;
  // putIn is where the page last put a text in because of a send, and the box moves
  // the caret by it. A failed send's text goes to the start of the box. A message
  // handed back during a send goes after those handed back before it in the same
  // send, or to the start when there are none or the person changed them. A text
  // handed back with no send under way sets no putIn. It's a new object each time,
  // by which the box knows a new text, and stays until the next one.
  putIn?: PutIn | undefined;
  // warnings are the notices that belong to the text: why bunki handed it
  // back or didn't send it. They come back with the text, so the person
  // doesn't send again unawares something niwa may already have. Two messages
  // joined in one box each keep their own. Pressing Send drops them, but for
  // those that say the message may have arrived, which go with the text
  // (OnItsWay). A send that fails brings them back, and its own after them.
  // Emptying the box drops them.
  warnings: readonly Notice[];
  // heldWarnings are the ones that say so of texts that left the box to be
  // held, each with its text. A held text can still come back, withdrawn or
  // refused, and brings its own with it (warningsWith).
  heldWarnings: readonly HeldWarning[];
}

// OnItsWay is a text being sent, as it was handed over, with the warnings that it
// may have arrived already.
export interface OnItsWay {
  text: string;
  warnings: readonly Notice[];
  // late says the answer takes so long that a line shows the text meanwhile.
  late: boolean;
  // back is the held messages handed back during this send, in the order they came
  // and as the box got them, so the next one goes after them (handedBack).
  back?: string | undefined;
}

// PutIn is a text the page put into the box: length characters, from the place at
// of the text the box held before.
export interface PutIn {
  at: number;
  length: number;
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

const EMPTY: Draft = { text: "", sending: false, warnings: [], heldWarnings: [] };

// Drafts holds each session's draft by the session's id, above the
// conversation, which is drawn anew for each session. An answer that comes
// after the person left still goes to the session it was asked for. It lives
// in the page's memory only, and goes with App.
export class Drafts {
  private readonly byId = new Map<string, Draft>();
  private readonly listeners = new Set<() => void>();
  // composing are the sessions in whose box a letter is being composed, each with
  // what waits until that's done: a failed send's text goes in last, so it stands
  // in front of the others.
  private readonly composing = new Map<string, { others: (() => void)[]; failed: (() => void)[] }>();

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

  // compose says a letter is being composed in the session's box, by an input
  // method or after a dead key, and composed that it's done or given up.
  compose(id: string): void {
    if (!this.composing.has(id)) {
      this.composing.set(id, { others: [], failed: [] });
    }
  }

  composed(id: string): void {
    const waiting = this.composing.get(id);
    this.composing.delete(id);
    for (const go of [...(waiting?.others ?? []), ...(waiting?.failed ?? [])]) {
      go();
    }
  }

  // whenComposed is done once no letter is being composed in the session's box. A
  // text put into the field before that would break the letter off.
  async whenComposed(id: string, what: "others" | "failed" = "others"): Promise<void> {
    for (let waiting = this.composing.get(id); waiting !== undefined; waiting = this.composing.get(id)) {
      const queue = waiting[what];
      await new Promise<void>((resolve) => queue.push(resolve));
    }
  }

  readonly subscribe = (changed: () => void): (() => void) => {
    this.listeners.add(changed);
    return () => {
      this.listeners.delete(changed);
    };
  };
}
