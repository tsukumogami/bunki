import type { AgentRow } from "./agents";
import type { Line } from "./linePlace";

// Opened is the agent the pane shows for a session. Each press makes a new one,
// so a second press on the same agent can be told from none. name is the
// agent's, and starter who asked it, as far as the page has known them since.
// line is what the person was reading when the pane went on to something else,
// none at the end, and unfolded the calls whose runs the person unfolded. The view
// writes these four as it goes (useRow in AgentView.tsx, linePlace.ts), and nobody
// is told: they're only for the next time the agent shows.
export interface Opened {
  id: string;
  name?: string;
  starter?: AgentRow["starter"];
  line?: Line | undefined;
  unfolded?: Set<string>;
}

// Last is what the person opened last in a session: one of its own rows in the
// Output tab, or an agent, one of the agent's rows included.
export type Last = "row" | { agent: string };

// AgentsShown is what the page shows of the agents: which one is opened in each
// session, what was opened there last, whether the pane is there, and whether what the
// sessions ran is in view. It's kept outside the components, so a press on an agent's
// row draws that row and the pane, and not the conversation.
export class AgentsShown {
  private readonly opened = new Map<string, Opened>();
  private readonly watchers = new Set<() => void>();
  private pressed: Opened | null = null;
  private readonly last = new Map<string, Last>();
  private pane = false;
  private ran = true;

  readonly watch = (fn: () => void): (() => void) => {
    // Each watch has an entry of its own, so one function can watch twice.
    const watcher = () => fn();
    this.watchers.add(watcher);
    return () => void this.watchers.delete(watcher);
  };

  // get is the agent opened in a session, null for the list of them.
  get(session: string): Opened | null {
    return this.opened.get(session) ?? null;
  }

  // open is a press on an agent, in the list or on its row. What's known of the
  // agent that was open stays with it.
  open(session: string, id: string, name?: string): void {
    const was = this.opened.get(session);
    const opened: Opened = { id, unfolded: new Set() };
    if (was?.id === id) {
      Object.assign(opened, { name: was.name, starter: was.starter, unfolded: was.unfolded });
    }
    if (name !== undefined) {
      opened.name = name;
    }
    this.pressed = opened;
    this.opened.set(session, opened);
    this.setLast(session, { agent: id });
  }

  // close goes back to the list of agents. The agent stays the last one opened.
  close(session: string): void {
    this.opened.delete(session);
    this.tell();
  }

  // takePress says, once for each press, that opened is what the person has just
  // pressed for, so it gets the focus. An agent that shows again with its tab
  // doesn't.
  takePress(opened: Opened): boolean {
    const now = this.pressed === opened;
    if (now) {
      this.pressed = null;
    }
    return now;
  }

  // setLast says what the person has just opened in a session, null for neither a row
  // nor an agent. It decides which row is marked and nothing else: what the pane shows
  // on return is kept apart from it.
  setLast(session: string, last: Last | null): void {
    if (last === null) {
      this.last.delete(session);
    } else {
      this.last.set(session, last);
    }
    this.tell();
  }

  // setPane says whether the pane is there or folded away.
  readonly setPane = (there: boolean): void => {
    if (this.pane !== there) {
      this.pane = there;
      this.tell();
    }
  };

  // isLast says that this was opened last in a session and that the pane is there, so
  // its row is marked (rowMark.ts).
  isLast(session: string, what: Last): boolean {
    const last = this.last.get(session);
    return this.pane && last !== undefined && (what === "row" || last === "row" ? what === last : what.agent === last.agent);
  }

  // ranShown is whether what the session ran is in view, which the conversation's
  // menu and key decide for its agents' conversations too.
  readonly ranShown = (): boolean => this.ran;

  readonly setRanShown = (shown: boolean): void => {
    if (this.ran !== shown) {
      this.ran = shown;
      this.tell();
    }
  };

  private tell(): void {
    this.watchers.forEach((w) => w());
  }
}
