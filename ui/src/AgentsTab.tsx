import { memo, useLayoutEffect, useMemo, useRef, type FocusEvent } from "react";
import { AgentMark, agentWord } from "./AgentMark";
import { agentState, orderAgents, useAgents, type AgentReads, type AgentRow, type AgentsRead } from "./agents";
import { LOST } from "./TaskList";

// The sentences that stand in the list's place. A lost connection has the
// page's own (LOST).
const NO_LIST: Record<Exclude<AgentsRead["kind"], "list">, string> = {
  none: "This session hasn't started any agents.",
  reading: "Reading this session's agents.",
  unreadable: "bunki couldn't read this session's agents.",
};

// A row steps in once for each agent above it, and from the third step on no
// further, so its name keeps room.
const MOST_STEPS = 3;

// startedBy is what a screen reader hears of who started an agent, where a person
// sees it by the row above, or "" when it isn't known.
function startedBy(starter: AgentRow["starter"], session: string): string {
  switch (starter.kind) {
    case "agent":
      return `, started by ${starter.name}`;
    case "unlisted":
      return ", started by an agent that isn't in this list";
    case "session":
      return `, started by ${session}`;
    case "unknown":
      return "";
  }
}

// scrollerOf is what scrolls the part, if anything does. Where the list stands
// decides that, not the list.
function scrollerOf(part: HTMLElement): HTMLElement | null {
  if (typeof getComputedStyle !== "function") {
    return null;
  }
  for (let e: HTMLElement | null = part; e !== null; e = e.parentElement) {
    if (/^(auto|scroll)$/.test(getComputedStyle(e).overflowY)) {
      return e;
    }
  }
  return null;
}

// left says whether the focus went on to something else. It didn't when the
// whole window lost it: the element still has it when the window is back.
function left(e: FocusEvent<HTMLElement>): boolean {
  return e.target.ownerDocument.activeElement !== e.target;
}

// useKeptPlace keeps the person's place while the list goes and comes back. A
// row that goes while it has the focus hands it to the list's box, so it never
// falls to the page, and gets it back if it returns. The scroll place comes back
// with the list too. rows are the agents that show, null without a list.
function useKeptPlace(rows: readonly AgentRow[] | null) {
  const box = useRef<HTMLDivElement>(null);
  const buttons = useRef(new Map<string, HTMLButtonElement>());
  const focused = useRef<string | null>(null);
  const handed = useRef<string | null>(null);
  const top = useRef(0);
  const listed = rows !== null;

  useLayoutEffect(() => {
    const scroller = listed && box.current !== null ? scrollerOf(box.current) : null;
    if (scroller === null) {
      return;
    }
    if (top.current > 0) {
      scroller.scrollTop = top.current;
    }
    const note = () => {
      top.current = scroller.scrollTop;
    };
    scroller.addEventListener("scroll", note, { passive: true });
    return () => scroller.removeEventListener("scroll", note);
  }, [listed]);

  useLayoutEffect(() => {
    if (focused.current !== null && !buttons.current.has(focused.current)) {
      handed.current = focused.current;
      focused.current = null;
      box.current?.focus({ preventScroll: true });
    } else if (handed.current !== null) {
      const back = buttons.current.get(handed.current);
      if (back !== undefined) {
        handed.current = null;
        back.focus({ preventScroll: true });
      }
    }
  }, [rows]);

  return {
    box,
    // Once the person moves the focus on from the box, nothing brings it back.
    onBlur: (e: FocusEvent<HTMLElement>) => {
      if (left(e)) {
        focused.current = null;
        handed.current = null;
      }
    },
    row: (id: string) => ({
      ref: (b: HTMLButtonElement | null) => {
        if (b === null) {
          buttons.current.delete(id);
        } else {
          buttons.current.set(id, b);
        }
      },
      onFocus: () => {
        focused.current = id;
      },
    }),
  };
}

// AgentsList draws what's known of a session's agents: the list, each under the
// one that started it, or the sentence that says why there's none. While the
// connection is lost nothing known can be trusted, so no state shows.
export const AgentsList = memo(function AgentsList({
  read,
  session,
  lost = false,
  onOpen,
}: {
  read: AgentsRead;
  session: string;
  lost?: boolean;
  onOpen: (id: string) => void;
}) {
  const list = !lost && read.kind === "list" ? read : null;
  const rows = useMemo(() => list && orderAgents(list.agents), [list]);
  const { box, onBlur, row } = useKeptPlace(rows);
  return (
    <div className="agents" ref={box} tabIndex={-1} onBlur={onBlur}>
      {rows === null ? (
        <p className="agents-note">{lost || read.kind === "list" ? LOST : NO_LIST[read.kind]}</p>
      ) : (
        <ul className="agents-list" aria-label="Agents">
          {rows.map(({ agent, level, starter }) => {
            const state = agentState(agent);
            return (
              <li key={agent.id}>
                <button type="button" className="agent-row" onClick={() => onOpen(agent.id)} {...row(agent.id)}>
                  {Array.from({ length: Math.min(level, MOST_STEPS) }, (_, i) => (
                    <span key={i} className="agent-step" />
                  ))}
                  <AgentMark state={state} />
                  <span className="agent-name">{agent.name}</span> <span className="agent-state">{agentWord(state)}</span>
                  <span className="agent-starter">{startedBy(starter, session)}</span>
                </button>
              </li>
            );
          })}
        </ul>
      )}
      {list !== null && list.more > 0 && (
        <p className="agents-note">{list.more === 1 ? "1 more agent isn't shown." : `${list.more} more agents aren't shown.`}</p>
      )}
    </div>
  );
});

// AgentsTab is the list for the session shown. Its key makes another session's
// list a new one, which takes over no place in it.
export function AgentsTab({
  session,
  reads,
  lost = false,
  onOpen,
}: {
  session: { id: string; name: string };
  reads: AgentReads;
  lost?: boolean;
  onOpen: (id: string) => void;
}) {
  const read = useAgents(reads, session.id);
  return <AgentsList key={session.id} read={read} session={session.name} lost={lost} onOpen={onOpen} />;
}
