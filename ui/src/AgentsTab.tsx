import { memo, useCallback, useContext, useLayoutEffect, useMemo, useRef, useSyncExternalStore, type FocusEvent, type RefObject } from "react";
import { AgentMark, agentWord } from "./AgentMark";
import { agentState, orderAgents, useAgents, type AgentRow, type AgentsRead } from "./agents";
import { AgentsHere, type Here } from "./agentsHere";
import { AgentView, type OpenCall } from "./AgentView";
import { nearestScroller } from "./scroller";
import { settles } from "./settle";

// The conversation says beside the pane that the connection is lost, so the tab
// says only what it keeps from being read, as the steps do.
export const AGENTS_LOST = "The connection is lost, so the agents can't be read.";

// The sentences that stand in the list's place when the connection stands.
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

// left says whether the focus went on to something else. It didn't when the
// whole window lost it: the element still has it when the window is back.
function left(e: FocusEvent<HTMLElement>): boolean {
  return e.target.ownerDocument.activeElement !== e.target;
}

// Place is where the person is in the list: how far they scrolled, and the row
// that gets the focus once it shows. back says that the person comes back to
// that row from its agent, so it's brought into view too.
interface Place {
  top: number;
  handed: string | null;
  back?: boolean;
}

// useKeptPlace keeps the person's place while the list goes and comes back. A
// row that goes while it has the focus hands it to the list's box, so it never
// falls to the page, and gets it back if it returns. The scroll place comes back
// with the list too. rows are the agents that show, null without a list. place
// outlasts the list, which goes while an agent is opened.
function useKeptPlace(rows: readonly AgentRow[] | null, place: RefObject<Place>) {
  const box = useRef<HTMLDivElement>(null);
  const buttons = useRef(new Map<string, HTMLButtonElement>());
  const focused = useRef<string | null>(null);
  const listed = rows !== null;

  useLayoutEffect(() => {
    const scroller = listed && box.current !== null ? nearestScroller(box.current) : null;
    if (scroller === null) {
      return;
    }
    scroller.scrollTop = place.current.top;
    const note = () => {
      place.current.top = scroller.scrollTop;
    };
    scroller.addEventListener("scroll", note, { passive: true });
    return () => scroller.removeEventListener("scroll", note);
  }, [listed, place]);

  useLayoutEffect(() => {
    if (focused.current !== null && !buttons.current.has(focused.current)) {
      place.current.handed = focused.current;
      focused.current = null;
    }
    const id = place.current.handed;
    if (id === null) {
      return;
    }
    const back = buttons.current.get(id);
    if (back === undefined) {
      box.current?.focus({ preventScroll: true });
    } else {
      place.current.handed = null;
      back.focus({ preventScroll: true });
      // The tests' DOM has no scrollIntoView.
      if (place.current.back === true && typeof back.scrollIntoView === "function") {
        back.scrollIntoView({ block: "nearest" });
      }
      place.current.back = false;
    }
  }, [rows, place]);

  return {
    box,
    // Once the person moves the focus on from the box, nothing brings it back.
    onBlur: (e: FocusEvent<HTMLElement>) => {
      if (left(e)) {
        focused.current = null;
        place.current.handed = null;
        place.current.back = false;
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
  place,
  onOpen,
}: {
  read: AgentsRead;
  session: string;
  lost?: boolean;
  place?: RefObject<Place>;
  onOpen: (id: string, name: string) => void;
}) {
  const own = useRef<Place>({ top: 0, handed: null });
  const list = !lost && read.kind === "list" ? read : null;
  const rows = useMemo(() => list && orderAgents(list.agents), [list]);
  const { box, onBlur, row } = useKeptPlace(rows, place ?? own);
  return (
    <div className="agents" ref={box} tabIndex={-1} onBlur={onBlur}>
      {rows === null ? (
        <p className="agents-note">{lost || read.kind === "list" ? AGENTS_LOST : NO_LIST[read.kind]}</p>
      ) : (
        <ul className="agents-list" aria-label="Agents">
          {rows.map(({ agent, level, starter }) => {
            const state = agentState(agent);
            return (
              <li key={agent.id}>
                <button type="button" className="agent-row" onClick={() => onOpen(agent.id, agent.name)} {...row(agent.id)} {...settles(`agent:${agent.id}`)}>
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

// AgentsTab is the pane's tab with the agents of the session shown, or one of
// them opened. Its key makes another session's a new one, which takes over no
// place in it. onOpen, which has to stay the same function, opens a call of the
// opened agent's, and open is the id of the one that's open. A call that started
// an agent the page can't match to one opens the list instead.
export function AgentsTab(calls: Calls) {
  const here = useContext(AgentsHere);
  return here && <Tab key={here.session.id} {...here} {...calls} />;
}

interface Calls {
  open?: string | undefined;
  onOpen?: OpenCall | undefined;
}

function Tab({ session, reads, talkOf, shown, lost, open: openCall, onOpen }: Here & Calls) {
  const read = useAgents(reads, session.id);
  const now = () => shown.get(session.id);
  const opened = useSyncExternalStore(shown.watch, now, now);
  const ranShown = useSyncExternalStore(shown.watch, shown.ranShown, shown.ranShown);
  const place = useRef<Place>({ top: 0, handed: null });
  const id = opened?.id;
  const talk = useMemo(() => (id === undefined ? null : talkOf(session.id, id)), [talkOf, session.id, id]);
  const open = useCallback((agent: string, name: string) => shown.open(session.id, agent, name), [shown, session.id]);
  const toList = useCallback(() => {
    place.current.handed = shown.get(session.id)?.id ?? null;
    place.current.back = true;
    shown.close(session.id);
  }, [shown, session.id]);
  const onCall = useMemo<OpenCall | undefined>(() => onOpen && ((row, agent, its) => (row.kind === "agent" ? toList() : onOpen(row, agent, its))), [onOpen, toList]);
  // The agent's row in the conversation is marked for as long as this shows it.
  useLayoutEffect(() => (id === undefined ? undefined : shown.show(session.id, id)), [shown, session.id, id]);
  if (opened === null || talk === null) {
    return <AgentsList read={read} session={session.name} lost={lost} place={place} onOpen={open} />;
  }
  return (
    <AgentView
      key={opened.id}
      opened={opened}
      session={session.name}
      read={read}
      talk={talk}
      lost={lost}
      callsShown={ranShown}
      takesFocus={shown}
      open={openCall}
      onOpen={onCall}
      onBack={toList}
    />
  );
}
