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

// AgentsShown is what the page shows of the agents: which one is opened in each
// session, whether the pane shows it now, and whether what the sessions ran is
// in view. It's kept outside the components, so a press on an agent's row draws
// that row and the pane, and not the conversation.
export class AgentsShown {
  private readonly opened = new Map<string, Opened>();
  private readonly watchers = new Set<() => void>();
  private pressed: Opened | null = null;
  private inPane: { session: string; id: string } | null = null;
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
    this.tell();
  }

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

  // show says that the pane shows an agent, until the function it returns is
  // called.
  show(session: string, id: string): () => void {
    const mine = { session, id };
    this.inPane = mine;
    this.tell();
    return () => {
      if (this.inPane === mine) {
        this.inPane = null;
        this.tell();
      }
    };
  }

  shows(session: string, id: string): boolean {
    return this.inPane?.session === session && this.inPane.id === id;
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
