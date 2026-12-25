import type { Notice } from "./MessageBox";

// Draft is what a session's message box keeps while the person looks at
// something else.
export interface Draft {
  text: string;
  // sending says a send of the box's text hasn't answered yet, so a box
  // opened again meanwhile doesn't offer the text to be sent a second time.
  sending: boolean;
  // warning is the notice that belongs to the text: why bunki handed it back
  // or didn't send it. It comes back with the text, so the person doesn't
  // send again something niwa may already have.
  warning: Notice | null;
}

const EMPTY: Draft = { text: "", sending: false, warning: null };

// Drafts holds each session's draft by the session's id, above the
// conversation, which is drawn anew for each session. An answer that comes
// after the person left still goes to the session it was asked for. It lives
// in the page's memory only, so a reload empties it.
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
