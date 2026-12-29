import { useEffect, useLayoutEffect, useMemo, useRef, useSyncExternalStore } from "react";
import { AgentMark, agentWord } from "./AgentMark";
import { agentState, orderAgents, type AgentRow, type AgentsRead } from "./agents";
import type { Talk, TalkReads } from "./agentTalk";
import { AskedBox } from "./Asked";
import { EarlierControl, Items } from "./Conversation";
import { useReadingPlace } from "./conversationOrder";
import { hasRunning } from "./conversationParts";
import { Icon } from "./Icon";
import { scrollerOf } from "./scroller";
import { LOST } from "./TaskList";
import { WorkingLine } from "./WorkingLine";
import type { AgentState } from "./types";

export const ALL_AGENTS = "All agents";

// The line at the conversation's end. The agent takes no messages, so it says
// where to write.
const LAST: Record<AgentState, string> = {
  working: "Still working.",
  finished: "This agent has finished. To follow up, write in the conversation.",
  failed: "This agent failed. To follow up, write in the conversation.",
  stopped: "This agent was stopped. To follow up, write in the conversation.",
  unknown: "bunki can't tell whether this agent is still at work. To follow up, write in the conversation.",
};

const READING = "Reading this agent's conversation.";
const NOTHING = "Nothing recorded yet.";
const RECORD_GONE = "This agent's record is no longer on this computer.";
const NOT_LISTED = "This agent is no longer in this session's list.";
const NOT_KNOWN = "bunki doesn't know this agent.";
const UNREADABLE = "bunki couldn't read this agent's conversation.";
const FURTHER_BACK = "This is further back than bunki has read.";

// troubleWords says why there's no conversation, or why the one that shows goes
// no further. That a record is gone is said only when the core said so of an agent
// it had a record of. It answers the same for an agent it doesn't know and for a
// session that left its list, so the session's agents have to be readable too.
export function troubleWords(trouble: NonNullable<Talk["trouble"]>, had: boolean, read: AgentsRead, id: string): string {
  switch (trouble) {
    case "unreadable":
      return UNREADABLE;
    case "nothing":
      return had ? RECORD_GONE : NOTHING;
    case "gone": {
      if (read.kind !== "list" && read.kind !== "none") {
        return NOT_KNOWN;
      }
      if (had) {
        return RECORD_GONE;
      }
      return read.kind === "list" && read.agents.some((a) => a.id === id) ? NOT_KNOWN : NOT_LISTED;
    }
  }
}

// askedBy names who started the agent, when that has a name.
function askedBy(starter: AgentRow["starter"], session: string): string | undefined {
  switch (starter.kind) {
    case "agent":
      return `Asked by ${starter.name}`;
    case "session":
      return `Asked by ${session}`;
    default:
      return undefined;
  }
}

// useRow is what the list last said of agent id. Its name and its starter stay
// when it leaves the list or the list can't be read, but its state doesn't.
function useRow(read: AgentsRead, id: string): { name: string; state: AgentState; starter: AgentRow["starter"] } {
  const row = useMemo(() => (read.kind === "list" ? orderAgents(read.agents).find((r) => r.agent.id === id) : undefined), [read, id]);
  const last = useRef(row);
  if (row !== undefined) {
    last.current = row;
  }
  return {
    name: last.current?.agent.name ?? id,
    state: row === undefined ? "unknown" : agentState(row.agent),
    starter: last.current?.starter ?? { kind: "unknown" },
  };
}

// AgentView is one agent opened: its name and state with the way back to all
// agents, which stay in view, then who asked it for what, its conversation, and
// where to write to it. It reads through talk, and what it knows of the agent
// comes from read. callsShown shows what the agent ran, as in the session's own
// conversation. takeFocus is for an agent the person opened from the list, whose
// row had the focus.
export function AgentView({
  id,
  session,
  read,
  talk,
  lost = false,
  callsShown = true,
  takeFocus = false,
  onBack,
}: {
  id: string;
  session: string;
  read: AgentsRead;
  talk: TalkReads;
  lost?: boolean;
  callsShown?: boolean;
  takeFocus?: boolean;
  onBack: () => void;
}) {
  const { items, first, earlier, earlierState, trouble } = useSyncExternalStore(talk.watch, talk.get, talk.get);
  const { name, state, starter } = useRow(read, id);
  const box = useRef<HTMLDivElement>(null);
  const back = useRef<HTMLButtonElement>(null);
  const column = useRef<HTMLElement | null>(null);
  const cards = useRef<HTMLElement | null>(null);
  // What the view is put in scrolls it. This stands before useReadingPlace, which
  // looks at the column as it's drawn.
  useLayoutEffect(() => {
    column.current = box.current === null ? null : scrollerOf(box.current);
  }, []);
  const { folding } = useReadingPlace(column, cards);
  useEffect(() => {
    if (takeFocus) {
      back.current?.focus({ preventScroll: true });
    }
  }, [takeFocus]);

  const working = !lost && state === "working";
  const calls = useMemo(() => items?.flatMap((item) => (hasRunning(item) ? (item.list ?? []) : [])) ?? [], [items]);
  const by = askedBy(starter, session);
  const text = first.kind === "known" ? first.text : undefined;
  const note = first.kind === "further" ? FURTHER_BACK : undefined;
  let last = LAST[state];
  if (lost) {
    last = LOST;
  } else if (trouble !== null) {
    last = troubleWords(trouble, items !== null, read, id);
  } else if (items === null) {
    last = READING;
  }
  return (
    <div className="agent-view" ref={box}>
      <div className="agent-head">
        <button type="button" className="head-button" aria-label={ALL_AGENTS} title={ALL_AGENTS} ref={back} onClick={onBack}>
          <Icon name="back" />
        </button>
        {!lost && <AgentMark state={state} />}
        <h3 className="agent-name" title={name}>
          {name}
        </h3>
        {!lost && <span className="agent-state">{agentWord(state)}</span>}
      </div>
      {(by !== undefined || text !== undefined || note !== undefined) && <AskedBox by={by} text={text} note={note} />}
      {items !== null && (
        <>
          {earlier && <EarlierControl earlier={{ state: earlierState, onLoad: talk.loadEarlier }} />}
          <Items items={items} toolsShown={callsShown} live={working} working={working} ofAgent onFold={folding} />
          <WorkingLine calls={calls} working={working} />
        </>
      )}
      <p className="agent-last">{last}</p>
    </div>
  );
}
