import { useCallback, useContext, useRef, useState, useSyncExternalStore } from "react";
import { agentState, type AgentsRead } from "./agents";
import { AGENTS_TAB, AgentsHere } from "./agentsHere";
import { Covered } from "./covered";
import { useInView } from "./inView";
import { OpenPane } from "./paneContext";
import type { AgentFact, AgentState } from "./types";

// agentOfCall is the agent that a call started, by the call's id. Two agents
// with one call can't be told apart, so that's none.
export function agentOfCall(read: AgentsRead, call: string): AgentFact | undefined {
  const found = read.kind === "list" ? read.agents.filter((a) => a.call === call) : [];
  return found.length === 1 ? found[0] : undefined;
}

// CallsAgent is what a row in a conversation shows of the agent its call started.
export interface CallsAgent {
  // row is the ref of the row's element.
  row: (el: HTMLElement | null) => void;
  // agent is undefined until one was matched. It stays when the list can't be
  // read, so the row still opens it.
  agent: AgentFact | undefined;
  // state is the agent's own. Where it can't be read now, an end that was read
  // stays, and anything else is unknown. It's undefined without an agent, and while
  // the list is read again and no end is known.
  state: AgentState | undefined;
  // list says how the read of the session's agents stands. It's unreadable too
  // when the connection is lost.
  list: "reading" | "read" | "unreadable";
  // lost says the page doesn't hear from bunki-core, so nothing is known to be
  // at work, by the agent or by its call.
  lost: boolean;
  // shown says that the pane shows the agent now.
  shown: boolean;
  open: () => void;
}

const nothing = () => {};

// ENDS are the states of an agent that isn't at work any more. One that was given
// more is at work again, though the call that started it has ended.
const ENDS: ReadonlySet<AgentState> = new Set(["finished", "failed", "stopped"]);

// lastState is what can still be said of an agent whose state isn't there now.
function lastState(agent: AgentFact, reading: boolean): AgentState | undefined {
  const state = agentState(agent);
  return ENDS.has(state) ? state : reading ? undefined : "unknown";
}

// useAgentOfCall has the session's agents read while the row can be seen, and
// for no longer. It draws the row anew only when something of its own agent
// changes. A row nobody sees keeps what it showed.
export function useAgentOfCall(call: string): CallsAgent {
  const here = useContext(AgentsHere);
  const openPane = useContext(OpenPane);
  const covered = useContext(Covered);
  const [el, setEl] = useState<HTMLElement | null>(null);
  const seen = useInView(el) && !covered;
  const reads = seen ? here?.reads : undefined;
  const session = here?.session.id ?? "";

  const last = useRef<AgentFact | undefined>(undefined);
  const get = () => {
    const read = reads?.get(session);
    // A row that comes back into view keeps an end it knew until the list is
    // read again. It keeps a Working only for as long as the list itself is kept.
    if (read !== undefined && (read.kind !== "reading" || last.current?.state === "working")) {
      const next = agentOfCall(read, call);
      if (next?.id !== last.current?.id || next?.name !== last.current?.name || next?.state !== last.current?.state) {
        last.current = next;
      }
    }
    return last.current;
  };
  const subscribe = useCallback((fn: () => void) => reads?.watch(session, fn) ?? nothing, [reads, session]);
  const now = useSyncExternalStore(subscribe, get, get);
  const matched = useRef(now);
  if (now !== undefined) {
    matched.current = now;
  }
  const agent = matched.current;

  const getReading = () => reads?.get(session).kind === "reading";
  const reading = useSyncExternalStore(subscribe, getReading, getReading);
  // A list that's read again counts as it did before, for a row with no agent.
  const stands = useRef<CallsAgent["list"]>("reading");
  const getStand = () => {
    const kind = reads?.get(session).kind;
    if (kind !== undefined && kind !== "reading") {
      stands.current = kind === "unreadable" ? kind : "read";
    }
    return stands.current;
  };
  const stand = useSyncExternalStore(subscribe, getStand, getStand);

  const shows = () => agent !== undefined && here?.shown.shows(session, agent.id) === true;
  const shown = useSyncExternalStore(here?.shown.watch ?? (() => nothing), shows, shows);
  const lost = here?.lost === true;
  return {
    row: setEl,
    agent,
    state: agent && (lost || now === undefined ? lastState(agent, reading && !lost) : agentState(now)),
    list: here === null ? "read" : lost ? "unreadable" : reading && agent ? "reading" : stand,
    lost,
    shown,
    open: () => {
      if (agent !== undefined) {
        here?.shown.open(session, agent.id, agent.name);
        openPane(AGENTS_TAB, el);
      }
    },
  };
}
