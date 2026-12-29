import { createContext, useLayoutEffect, useMemo, useRef, useState } from "react";
import { AgentReads } from "./agents";
import { AgentsShown } from "./agentsShown";
import { AgentTalk, OneTalk, type TalkReads } from "./agentTalk";
import type { Fetch } from "./api";

// AGENTS_TAB is the pane's tab for the agents.
export const AGENTS_TAB = "agents";

// Here is the open session and what reads its agents. The rows in the
// conversation and the pane's tab take it from the context, so nothing between
// them has to pass it on or is drawn again with it.
export interface Here {
  session: { id: string; name: string };
  reads: AgentReads;
  // talkOf gives what reads one agent's conversation, the same one for as long as
  // no other agent or session is opened.
  talkOf: (session: string, agent: string) => TalkReads;
  shown: AgentsShown;
  // lost says the page doesn't hear from bunki-core, so no state it knows holds.
  lost: boolean;
}

export const AgentsHere = createContext<Here | null>(null);

// useAgentsHere makes what the page has one of, and says which session it's
// about, null while no conversation is open. It asks for nothing itself.
export function useAgentsHere(id: string | null, name: string, lost: boolean, fetchFn: Fetch, onRefused: (() => void) | undefined): Here | null {
  const refused = useRef(onRefused);
  useLayoutEffect(() => {
    refused.current = onRefused;
  });
  const reads = useMemo(() => new AgentReads(fetchFn, () => refused.current?.()), [fetchFn]);
  const talks = useMemo(() => new OneTalk((session, agent) => new AgentTalk(fetchFn, session, agent, () => refused.current?.())), [fetchFn]);
  const [shown] = useState(() => new AgentsShown());
  // What reads an agent's conversation ends as another agent or session is opened,
  // or the list, also while something still watches it. Only that ends one: shown
  // tells of more, also in the moment one session's view goes and the next one's
  // reader is made, when this still knows the session before.
  useLayoutEffect(() => {
    const opened = () => (id === null ? undefined : shown.get(id)?.id);
    let kept = opened();
    talks.keepTo(id, kept);
    const keep = () => {
      const now = opened();
      if (now !== kept) {
        kept = now;
        talks.keepTo(id, now);
      }
    };
    return shown.watch(keep);
  }, [talks, shown, id]);
  return useMemo(() => (id === null ? null : { session: { id, name }, reads, talkOf: talks.of, shown, lost }), [id, name, reads, talks, shown, lost]);
}
