import type { Notice } from "./MessageBox";

// Draft is what a session's message box keeps while the person looks at
// something else.
export interface Draft {
  text: string;
  // sending says a send of the box's text hasn't answered yet, so a box
  // opened again meanwhile doesn't offer the text to be sent a second time.
  sending: boolean;
  // warnings are the notices that belong to the text: why bunki handed it
  // back or didn't send it. They come back with the text, so the person
  // doesn't send again unawares something niwa may already have. Two messages
  // joined in one box each keep their own. Pressing Send drops them, but for
  // those that say the message may have arrived, which stay until the text
  // leaves the box or the box is emptied. A send that fails puts its own
  // here, after those.
  warnings: readonly Notice[];
  // heldWarnings are the ones that say so of a text that left the box to be
  // held. A held text can still come back, withdrawn or refused, and brings
  // them with it. They go once it's delivered.
  heldWarnings: readonly Notice[];
}

const EMPTY: Draft = { text: "", sending: false, warnings: [], heldWarnings: [] };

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
