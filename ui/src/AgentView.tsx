import { useEffect, useLayoutEffect, useMemo, useRef, useSyncExternalStore } from "react";
import { AgentMark, agentWord } from "./AgentMark";
import { agentState, orderAgents, type AgentRow, type AgentsRead } from "./agents";
import type { AgentsShown, Opened } from "./agentsShown";
import type { Talk, TalkReads } from "./agentTalk";
import { AskedBox } from "./Asked";
import { EarlierControl, Items } from "./Conversation";
import { useReadingPlace } from "./conversationOrder";
import { Icon } from "./Icon";
import { Unfolded, useKeptLine } from "./linePlace";
import type { Pressed } from "./Rows";
import { nearestScroller } from "./scroller";
import { settles } from "./settle";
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
const READING_LIST = "Reading this session's agents.";
const NO_CONNECTION = "The connection is lost, so this agent can't be read.";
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

// OpenCall opens a call of an opened agent: the row that was pressed, the agent's
// id, and what reads its conversation, which goes on for as long as it's watched.
export type OpenCall = (row: Pressed, agent: string, talk: TalkReads) => void;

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

// useRow is what the list last said of the opened agent. Its name and its
// starter stay when it leaves the list or the list can't be read, also while the
// pane shows another tab, but its state doesn't. The state is undefined while the
// list is being read: that isn't yet to say it can't be told. left says that the list
// was read and doesn't have the agent, since the core cuts a long one. What stays
// is written into opened while this draws: nobody watches those two fields.
function useRow(read: AgentsRead, opened: Opened): { name: string; state: AgentState | undefined; starter: AgentRow["starter"]; left: boolean } {
  const { id } = opened;
  const row = useMemo(() => (read.kind === "list" ? orderAgents(read.agents).find((r) => r.agent.id === id) : undefined), [read, id]);
  if (row !== undefined) {
    opened.name = row.agent.name;
    opened.starter = row.starter;
  }
  return {
    name: opened.name ?? id,
    state: row !== undefined ? agentState(row.agent) : read.kind === "reading" ? undefined : "unknown",
    starter: opened.starter ?? { kind: "unknown" },
    left: row === undefined && (read.kind === "list" || read.kind === "none"),
  };
}

// AgentView is one agent opened: its name and state with the way back to all
// agents, which stay in view, then who asked it for what, its conversation, and
// where to write to it. It reads through talk, and what it knows of the agent
// comes from read. onOpen opens a call of the agent's, and open is the id of the
// one that's open; nothing passes them yet, they're for the Output tab (#599).
// Without onOpen only the row of an agent the page knows can be pressed. callsShown
// shows what the agent ran, as in the session's own conversation. When takesFocus
// says that the person has just pressed for this agent, the focus goes to its All
// agents button.
export function AgentView({
  opened,
  session,
  read,
  talk,
  lost = false,
  callsShown = true,
  takesFocus,
  open,
  onOpen,
  onBack,
}: {
  opened: Opened;
  session: string;
  read: AgentsRead;
  talk: TalkReads;
  lost?: boolean;
  callsShown?: boolean;
  takesFocus?: Pick<AgentsShown, "takePress">;
  open?: string | undefined;
  onOpen?: OpenCall | undefined;
  onBack: () => void;
}) {
  const { id } = opened;
  const { items, first, earlier, earlierState, trouble } = useSyncExternalStore(talk.watch, talk.get, talk.get);
  const { name, state, starter, left } = useRow(read, opened);
  const box = useRef<HTMLDivElement>(null);
  const back = useRef<HTMLButtonElement>(null);
  const column = useRef<HTMLElement | null>(null);
  const cards = useRef<HTMLElement | null>(null);
  // What the view is put in scrolls it. This stands before useReadingPlace, which
  // looks at the column as it's drawn.
  useLayoutEffect(() => {
    column.current = box.current === null ? null : nearestScroller(box.current);
  }, []);
  const { folding } = useReadingPlace(column, cards);
  useKeptLine(box, column, opened, items);
  const press = useMemo(() => onOpen && ((row: Pressed) => onOpen(row, id, talk)), [onOpen, id, talk]);
  useEffect(() => {
    if (takesFocus?.takePress(opened) === true) {
      back.current?.focus({ preventScroll: true });
    }
  }, [takesFocus, opened]);

  const working = !lost && state === "working";
  // While the list is read, a call with no end is still at work as far as is known.
  const live = working || (!lost && state === undefined);
  const by = askedBy(starter, session);
  const text = first.kind === "known" ? first.text : undefined;
  const note = first.kind === "further" ? FURTHER_BACK : undefined;
  let last = state === undefined ? READING_LIST : LAST[state];
  if (lost) {
    last = NO_CONNECTION;
  } else if (trouble !== null) {
    last = troubleWords(trouble, items !== null, read, id);
  } else if (items === null) {
    last = READING;
  } else if (left) {
    last = NOT_LISTED;
  }
  return (
    <div className="agent-view" ref={box}>
      <div className="agent-head">
        <button type="button" className="head-button" aria-label={ALL_AGENTS} title={ALL_AGENTS} ref={back} onClick={onBack} {...settles("agent:back")}>
          <Icon name="back" />
        </button>
        {!lost && state !== undefined && <AgentMark state={state} />}
        <h3 className="agent-name" title={name}>
          {name}
        </h3>
        {!lost && state !== undefined && <span className="agent-state">{agentWord(state)}</span>}
      </div>
      {(by !== undefined || text !== undefined || note !== undefined) && <AskedBox by={by} text={text} note={note} />}
      {items !== null && (
        <>
          {earlier && <EarlierControl earlier={{ state: earlierState, onLoad: talk.loadEarlier }} />}
          <Unfolded value={opened.unfolded ?? null}>
            <Items items={items} toolsShown={callsShown} live={live} working={working} ofAgent open={open} onOpen={press} onFold={folding} />
          </Unfolded>
        </>
      )}
      <p className="agent-last">{last}</p>
    </div>
  );
}
