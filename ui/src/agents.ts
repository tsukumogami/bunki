import { useCallback, useSyncExternalStore } from "react";
import { getAgents, type AgentsResult, type Fetch } from "./api";
import { KeyedPoller, realClock, type Clock } from "./poller";
import type { AgentFact, Agents, AgentState } from "./types";

// AGENTS_POLL_MS is how often the list of a session's agents is read while
// something of it is on the screen. With a read's own limit (FETCH_TIMEOUT_MS)
// a new agent, or an agent's end, shows within 10 seconds.
export const AGENTS_POLL_MS = 5000;

// AGENTS_KEPT_MS is how long a list stays once the core answers that it's
// reading the records again: after that its states are too old to stand.
export const AGENTS_KEPT_MS = 10_000;

// AGENTS_IN_FLIGHT leaves two of the core's four places for this read to
// others. With one, a session chosen now would wait for the last one's read.
const AGENTS_IN_FLIGHT = 2;
const AGENTS_RETRY_MS = 1000;

// AgentsRead is what the page knows of a session's agents: the list, or why
// there's none.
export type AgentsRead = { kind: "list"; agents: readonly AgentFact[]; more: number } | { kind: "none" | "reading" | "unreadable" };

const READING: AgentsRead = { kind: "reading" };
const NONE: AgentsRead = { kind: "none" };
const UNREADABLE: AgentsRead = { kind: "unreadable" };

// readOf is what one read says. Only the core's own word for it, or a list with
// nothing in it, says that a session has no agents.
export function readOf(r: AgentsResult): AgentsRead {
  if (!r.ok) {
    return UNREADABLE;
  }
  const { status, agents = [], more = 0 }: Agents = r.value;
  switch (status) {
    case "read":
      return agents.length === 0 && more === 0 ? NONE : { kind: "list", agents, more };
    case "none":
      return NONE;
    case "reading":
      return READING;
    default:
      return UNREADABLE;
  }
}

const STATES: ReadonlySet<string> = new Set<AgentState>(["working", "finished", "failed", "stopped", "unknown"]);

// agentState is an agent's state. One the page doesn't know, or none, is unknown.
export function agentState(a: AgentFact): AgentState {
  return a.state !== undefined && STATES.has(a.state) ? a.state : "unknown";
}

// AgentRow is one agent as the list shows it. level is how many listed agents
// stand above it. starter is who started it, as far as that's known: a listed
// agent by its name, "agent" for one that isn't listed, or the session itself.
export interface AgentRow {
  agent: AgentFact;
  level: number;
  starter: { kind: "agent"; name: string } | { kind: "unlisted" } | { kind: "session" } | { kind: "unknown" };
}

// starterOf goes by the call for an agent with no parent: the core names no
// parent both for one the session started and for one it knows nothing of.
function starterOf(a: AgentFact, listed: ReadonlyMap<string, AgentFact>): AgentRow["starter"] {
  if (a.parent === undefined) {
    return { kind: a.call === undefined ? "unknown" : "session" };
  }
  const parent = listed.get(a.parent);
  return parent === undefined ? { kind: "unlisted" } : { kind: "agent", name: parent.name };
}

// orderAgents puts each agent under the one that started it. Among those with
// the same starter the ones at work come first, then the one started last, and
// one whose start isn't known at the end. An agent counts as at work while one
// below it is. An agent whose starter isn't listed stands at the top, and so do
// agents that name each other as starters.
export function orderAgents(agents: readonly AgentFact[]): AgentRow[] {
  const listed = new Map(agents.map((a) => [a.id, a]));
  const above = (a: AgentFact) => (a.parent === undefined ? undefined : listed.get(a.parent));
  const inCircle = (a: AgentFact): boolean => {
    const seen = new Set<string>();
    for (let p = above(a); p !== undefined && !seen.has(p.id); p = above(p)) {
      if (p.id === a.id) {
        return true;
      }
      seen.add(p.id);
    }
    return false;
  };

  const top: AgentFact[] = [];
  const below = new Map<string, AgentFact[]>();
  for (const a of listed.values()) {
    const parent = above(a);
    if (parent === undefined || inCircle(a)) {
      top.push(a);
    } else {
      below.set(parent.id, [...(below.get(parent.id) ?? []), a]);
    }
  }

  const atWork = new Set<string>();
  const mark = (a: AgentFact): boolean => {
    const under = (below.get(a.id) ?? []).map(mark).includes(true);
    if (under || agentState(a) === "working") {
      atWork.add(a.id);
    }
    return atWork.has(a.id);
  };
  top.forEach(mark);

  const started = (a: AgentFact) => {
    const at = Date.parse(a.at ?? "");
    return Number.isNaN(at) ? -Infinity : at;
  };
  const before = (a: AgentFact, b: AgentFact): number => {
    const work = Number(atWork.has(b.id)) - Number(atWork.has(a.id));
    if (work !== 0) {
      return work;
    }
    const [x, y] = [started(a), started(b)];
    return x === y ? (a.id < b.id ? -1 : 1) : y > x ? 1 : -1;
  };

  const rows: AgentRow[] = [];
  const add = (list: AgentFact[], level: number) => {
    for (const agent of [...list].sort(before)) {
      rows.push({ agent, level, starter: starterOf(agent, listed) });
      add(below.get(agent.id) ?? [], level + 1);
    }
  };
  add(top, 0);
  return rows;
}

// PageView says whether the window can be seen, and tells when that changes.
export interface PageView {
  hidden(): boolean;
  onChange(fn: () => void): () => void;
}

export const browserView: PageView = {
  hidden: () => document.hidden,
  onChange: (fn) => {
    document.addEventListener("visibilitychange", fn);
    return () => document.removeEventListener("visibilitychange", fn);
  },
};

// Held is what's held for a session: who watches it, what they see, and when a
// read last brought that.
interface Held {
  watchers: Set<() => void>;
  read: AgentsRead;
  at: number;
}

// AgentReads reads the agents of each session that something on the screen
// watches, and of no other. While the window is hidden, or nothing is watched,
// it asks for nothing. An answer counts only for the read the page still waits
// for, so one that comes late for a session left meanwhile is dropped, also when
// that session is chosen again.
//
// What was last held outlives its last watcher by as long as it can stand, so a
// part that takes over from one that goes, as the pane does from the row it
// covers, starts from what that one showed.
export class AgentReads {
  private readonly held = new Map<string, Held>();
  private left: { id: string; held: Held } | undefined;
  // taken is the last answer looked at for each session: the poller hands over
  // all of them each time one changes.
  private readonly taken = new Map<string, AgentsRead>();
  private readonly poller: KeyedPoller<AgentsResult, AgentsRead>;
  private unlisten: (() => void) | undefined;

  constructor(
    fetchFn: Fetch,
    onRefused: () => void = () => {},
    private readonly view: PageView = browserView,
    clock: Clock = realClock,
    private readonly now: () => number = Date.now,
  ) {
    this.poller = new KeyedPoller(
      {
        cycleMs: AGENTS_POLL_MS,
        inFlight: AGENTS_IN_FLIGHT,
        retryMs: AGENTS_RETRY_MS,
        read: (id) => getAgents(fetchFn, id),
        thrown: { ok: false, reason: "failed" },
        busy: (r) => !r.ok && r.reason === "busy",
        refused: (r) => !r.ok && r.reason === "refused",
        // Each answer is an object of its own, so take can tell a new one.
        answer: (_, r) => ({ ...readOf(r) }),
        failed: UNREADABLE,
      },
      (answers) => this.take(answers),
      onRefused,
      clock,
    );
  }

  // watch has the agents of session id read until the function it returns is
  // called, and calls fn when what's held for it changes.
  watch(id: string, fn: () => void): () => void {
    const held = this.held.get(id) ?? this.kept(id) ?? { watchers: new Set(), read: READING, at: -Infinity };
    // Each watch has an entry of its own, so one function can watch twice.
    const watcher = () => fn();
    held.watchers.add(watcher);
    this.held.set(id, held);
    this.unlisten ??= this.view.onChange(this.run);
    this.run();
    return () => {
      held.watchers.delete(watcher);
      if (held.watchers.size === 0 && this.held.get(id) === held) {
        this.held.delete(id);
        this.taken.delete(id);
        this.left = { id, held };
      }
      if (this.held.size === 0) {
        this.unlisten?.();
        this.unlisten = undefined;
      }
      this.run();
    };
  }

  // get is what's held for session id. Before the first answer that's reading.
  get(id: string): AgentsRead {
    return (this.held.get(id) ?? this.kept(id))?.read ?? READING;
  }

  // kept is what was held for session id until its last watcher went, if it's a
  // list, or the word that there's none, that can still stand.
  private kept(id: string): Held | undefined {
    const held = this.left?.id === id ? this.left.held : undefined;
    return held !== undefined && this.stands(held) ? held : undefined;
  }

  private stands({ read, at }: Held): boolean {
    return (read.kind === "list" || read.kind === "none") && this.now() - at < AGENTS_KEPT_MS;
  }

  // run asks for what's watched, or for nothing. After a stop the last list
  // stays until the first answer, which is a failed one if none comes in time.
  private readonly run = () => {
    if (this.held.size === 0 || this.view.hidden()) {
      this.poller.stop();
      this.taken.clear();
      return;
    }
    this.poller.setKeys([...this.held.keys()]);
    this.poller.start();
  };

  private take(answers: ReadonlyMap<string, AgentsRead>): void {
    for (const [id, next] of answers) {
      const held = this.held.get(id);
      if (held === undefined || this.taken.get(id) === next) {
        continue;
      }
      this.taken.set(id, next);
      if (next.kind === "reading" && this.stands(held)) {
        continue;
      }
      held.at = this.now();
      if (JSON.stringify(held.read) !== JSON.stringify(next)) {
        held.read = next;
        held.watchers.forEach((w) => w());
      }
    }
  }
}

// useAgents watches the agents of session id for as long as the part that calls
// it is on the screen, and draws that part alone when they change.
export function useAgents(reads: AgentReads, id: string): AgentsRead {
  const subscribe = useCallback((fn: () => void) => reads.watch(id, fn), [reads, id]);
  const read = () => reads.get(id);
  return useSyncExternalStore(subscribe, read, read);
}
