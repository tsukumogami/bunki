import { useCallback, useContext, useLayoutEffect, useMemo, useRef, useState, useSyncExternalStore, type ComponentProps, type ContextType, type RefObject } from "react";
import { agentState, browserView, useAgents } from "./agents";
import { AGENTS_TAB, AgentsHere, type Here } from "./agentsHere";
import { AgentsTab } from "./AgentsTab";
import { AgentTalk, TALK_RETRY_MS, type TalkReads } from "./agentTalk";
import type { OpenCall } from "./AgentView";
import { getAgentConversation, getConversation, type AgentWindow, type ConversationWindow, type Fetch } from "./api";
import { earlierCount, joinCalls, rowState, rowWords, type CallRow } from "./callRows";
import { Conversation } from "./Conversation";
import { getCall } from "./output";
import { OutputTab, type OpenOutput, type ReadCall, type Refresh, type Unsure } from "./OutputTab";
import { OpenPane } from "./paneContext";
import { RowMarks } from "./rowMark";
import type { Pressed } from "./Rows";
import type { CallFact, Conversation as ConversationDoc, Item } from "./types";

// Which row of a session's conversation, or of one of its agents', is open in the
// pane's Output tab, and how its calls are read. OutputTab.tsx draws it.

// OUTPUT_TAB is the pane's tab for what a call gave.
export const OUTPUT_TAB = "output";

// Opened is a session's open row: the call that opened it, the one of its calls
// whose text is shown, the row as it was last seen, and the window of the
// conversation it's in, or the agent whose row it is.
interface Opened {
  call: string;
  picked: string | undefined;
  row: CallRow;
  window: ConversationWindow;
  agent?: string | undefined;
}

// Parts is what the page holds of a conversation: where its latest window starts,
// and the older ones.
interface Parts {
  start: string | undefined;
  parts: readonly { items: readonly Item[]; end: string }[];
}

const holds = (items: readonly Item[], call: string) => items.some((item) => item.list?.some((c) => c.id === call) === true);

// windowOf is how the window that holds a call is asked for again.
function windowOf({ start, parts }: Parts, call: string): ConversationWindow {
  const part = parts.find((p) => holds(p.items, call));
  return part !== undefined ? { before: part.end } : start !== undefined ? { from: start } : {};
}

// wasRead says whether an answer is the window that was asked for. bunki-core gives
// its latest one instead when the record has no such window any more, which tells
// of a call only when it lists it or is the whole record.
function wasRead(asked: ConversationWindow, call: string, { status, items, start, end, earlier }: ConversationDoc): boolean {
  const same = (asked.from !== undefined && asked.from === start) || (asked.before !== undefined && asked.before === end);
  return status === "ok" && (same || earlier !== true || holds(items, call));
}

// SEEK_ITEMS is how much of an agent's conversation is read at once on the way back to a
// call: the largest window the core gives (MaxWindow).
const SEEK_ITEMS = 500;

// MOST_BUSY is how often one read is asked again after a busy answer: the core reads two
// conversations at once, and the page's own reads and other windows' can have both.
const MOST_BUSY = 5;

// pastBusy does one read, and does it again after a busy answer. It waits while the
// window is hidden, and gives nothing once signal has ended.
async function pastBusy<R extends { ok: true } | { ok: false; reason: string }>(read: () => Promise<R>, signal: AbortSignal): Promise<R | undefined> {
  for (let busy = 0; ; busy++) {
    await windowShown(signal);
    if (signal.aborted) {
      return undefined;
    }
    const r = await read();
    if (r.ok || r.reason !== "busy" || busy === MOST_BUSY) {
      return r;
    }
    await new Promise((resolve) => setTimeout(resolve, TALK_RETRY_MS));
  }
}

// seekCall reads an agent's conversation from its end back to the part that holds a call,
// so that the core knows the call again. It says whether it got to that part, or to the
// record's start without finding it. It stops as signal ends or a read fails, and waits
// while the window is hidden. What it reads goes nowhere else: the agent's rows and their
// place are its reader's.
async function seekCall(fetchFn: Fetch, session: string, agent: string, call: string, signal: AbortSignal): Promise<boolean> {
  let window: AgentWindow = { limit: SEEK_ITEMS };
  for (;;) {
    const r = await pastBusy(() => getAgentConversation(fetchFn, session, agent, window, signal), signal);
    if (r === undefined || !r.ok || r.value.status !== "ok") {
      return false;
    }
    const { items, start, end, earlier } = r.value;
    if (holds(items, call)) {
      return true;
    }
    // Another part than the one asked for: the record was replaced on the way.
    if (window.before !== undefined && end !== window.before) {
      return false;
    }
    if (earlier !== true || start === undefined) {
      return true;
    }
    window = { before: start, limit: SEEK_ITEMS };
  }
}

// rowOf finds the row that holds a call, as the conversation draws it.
function rowOf(items: readonly Item[], call: string): CallRow | undefined {
  const list = items.find((item) => item.list?.some((c) => c.id === call) === true)?.list;
  return list && joinCalls(list).find((row) => row.calls.some((c) => c.id === call));
}

// rowNow is the open row in what the page holds, and at the call it was found by. With
// a call's text shown it's the row that holds that call, whatever became of the
// others: a line can come between two calls and part their row. Without one any call
// the row had will do, since a long run of calls loses its first ones (types.ts).
function rowNow(items: readonly Item[], { call, picked, row }: Opened): { at: string; row: CallRow } | undefined {
  for (const at of picked !== undefined ? [picked] : [call, ...row.calls.map((c) => c.id)]) {
    const now = rowOf(items, at);
    if (now !== undefined) {
      return { at, row: now };
    }
  }
  return undefined;
}

// isFolded says whether the row that holds a call is one of its run's earlier ones,
// which show only once the run is unfolded.
function isFolded(items: readonly Item[], call: string): boolean {
  const rows = joinCalls(items.find((item) => item.list?.some((c) => c.id === call) === true)?.list ?? []);
  return rows.findIndex((row) => row.calls.some((c) => c.id === call)) < earlierCount(rows);
}

// outputOf is what the tab is told of a row. A call that isn't in what the page
// holds any more keeps its last words, but it can't be said to run. Nothing is said of
// a call without an end while that's unread.
function outputOf(session: string, { picked, agent }: Opened, row: CallRow, live: boolean, unread: boolean): OpenOutput {
  const alone = (c: CallFact): CallRow => ({ id: c.id, kind: c.kind, calls: [c] });
  const noteOf = (c: CallFact) => (unread && c.state === "running" ? "" : rowState(alone(c), live));
  return {
    session,
    agent,
    words: rowWords(row),
    calls: row.calls.map((c) => ({ id: c.id, kind: c.kind, words: rowWords(alone(c)), note: noteOf(c), state: c.state, endedAt: c.ended_at, size: c.size })),
    picked,
  };
}

interface OpenRow {
  open: OpenOutput | undefined;
  live: boolean;
  unsure: Unsure | undefined;
  at: string | undefined;
}

// useOpenRow is what the tab is told of the open row, as it stands in items: what's
// held of the conversation it's in. working says that its session or agent is at work, so
// that a call there can be told to run, and unread that it isn't known yet how its calls
// stand. at is the call to mark it by, none when no row there is the open one.
function useOpenRow(session: string | null, opened: Opened | undefined, items: readonly Item[] | undefined, working: boolean, unread: boolean): OpenRow {
  const found = useMemo(() => (opened === undefined || items === undefined ? undefined : rowNow(items, opened)), [items, opened]);
  const row = found?.row ?? opened?.row;
  const unsure = !working ? undefined : unread ? "unread" : found === undefined ? "left" : undefined;
  const live = working && unsure === undefined;
  const open = useMemo(() => (session === null || opened === undefined || row === undefined ? undefined : outputOf(session, opened, row, live, unsure === "unread")), [session, opened, row, live, unsure]);
  useLayoutEffect(() => {
    // The row as last seen is for when the conversation no longer holds it.
    if (opened !== undefined && found !== undefined) {
      opened.row = found.row;
    }
  });
  return { open, live, unsure, at: found?.at };
}

// OutputHere is the open row of the session shown, for the parts of the page that
// open and show it. The functions stay the same ones, so nothing is drawn again for
// them.
export interface OutputHere {
  opened: Opened | undefined;
  open: OpenOutput | undefined;
  // live says that the open row's calls can be told to run, and unsure why not.
  live: boolean;
  unsure: Unsure | undefined;
  // call is the open row's, for the conversation to mark unless an agent was opened
  // since (rowMark.ts).
  call: string | undefined;
  read: ReadCall;
  refresh: Refresh;
  // talkWith is a reader of an agent's conversation that nothing else has.
  talkWith: (session: string, agent: string) => TalkReads;
  // seek reads back to the part of an agent's conversation that holds a call.
  seek: (session: string, agent: string, call: string, signal: AbortSignal) => Promise<boolean>;
  onPick: (call: string | undefined) => void;
  // onPress opens a row of the conversation, and onAgentPress one of an agent's.
  onPress: (row: Pressed) => void;
  onAgentPress: OpenCall;
  // way says which way the person has just gone between an agent and its call. The
  // press took its own button away, so what shows next takes the focus.
  way: RefObject<"call" | "agent" | null>;
  // opens shows a tab of the pane, for what the pane draws: OpenPane is only there
  // for the conversation, which gives it here (OpensRows).
  opens: RefObject<ContextType<typeof OpenPane>>;
}

// useOutput keeps which row of each session is open for as long as the page is,
// and none of what its calls gave. held is what the page holds of the session's
// conversation, conversation the one it shows, null until it's read, and working says that
// the session is at work.
export function useOutput(fetchFn: Fetch, session: string | null, conversation: ConversationDoc | null, working: boolean, held: RefObject<Parts>): OutputHere {
  const [all, setAll] = useState<ReadonlyMap<string, Opened>>(new Map());
  const way = useRef<"call" | "agent" | null>(null);
  const opens = useRef<ContextType<typeof OpenPane>>(() => {});
  const opened = session === null ? undefined : all.get(session);
  const items = conversation?.items;
  const own = useOpenRow(session, opened?.agent === undefined ? opened : undefined, items, working, conversation === null);

  const latest = useRef({ session, items, opened });
  useLayoutEffect(() => {
    latest.current = { session, items, opened };
  });

  const press = useCallback(({ ids: [call] }: Pressed, now: readonly Item[] | undefined, agent?: string) => {
    const { session: id, opened: was } = latest.current;
    if (id === null || call === undefined || now === undefined) {
      return;
    }
    const pressed = rowOf(now, call);
    if (pressed === undefined) {
      return;
    }
    if (was !== undefined && was.agent === agent && rowNow(now, was)?.row.calls.some((c) => c.id === call) === true) {
      return;
    }
    // A row of one call names it, so that its text stays when more join the row.
    const picked = pressed.calls.length === 1 ? call : undefined;
    setAll((old) => new Map(old).set(id, { call, picked, row: pressed, window: agent === undefined ? windowOf(held.current, call) : {}, agent }));
  }, [held]);
  const onPress = useCallback((row: Pressed) => press(row, latest.current.items), [press]);
  const onAgentPress = useCallback<OpenCall>((row, agent, talk) => press(row, talk.get().items ?? undefined, agent), [press]);
  const onPick = useCallback((call: string | undefined) => {
    const { session: id, opened: was } = latest.current;
    if (id !== null && was !== undefined) {
      // Back in the list it's the row of the call that was shown: its first call can be
      // in another row by now.
      setAll((old) => new Map(old).set(id, { ...was, call: call ?? was.picked ?? was.call, picked: call }));
    }
  }, []);
  const read = useCallback<ReadCall>((id, call, agent, signal) => getCall(fetchFn, id, call, agent, signal), [fetchFn]);
  const refresh = useCallback<Refresh>(
    async (call, signal) => {
      const { session: id, opened: was } = latest.current;
      if (id === null || was === undefined) {
        return false;
      }
      const r = await pastBusy(() => getConversation(fetchFn, id, was.window, signal), signal);
      return r !== undefined && r.ok && wasRead(was.window, call, r.value);
    },
    [fetchFn],
  );
  const talkWith = useCallback((id: string, agent: string) => new AgentTalk(fetchFn, id, agent), [fetchFn]);
  const seek = useCallback<OutputHere["seek"]>((id, agent, call, signal) => seekCall(fetchFn, id, agent, call, signal), [fetchFn]);
  return { opened, open: own.open, live: own.live, unsure: own.unsure, call: own.at, read, refresh, talkWith, seek, onPick, onPress, onAgentPress, way, opens };
}

interface PaneProps {
  output: OutputHere;
  // onGone gives the focus to the tab's own button (SidePane.tsx).
  onGone: () => void;
}

// OutputPane is what the pane draws for the Output tab.
export function OutputPane({ output, lost, onGone }: PaneProps & { lost: boolean }) {
  const here = useContext(AgentsHere);
  const { opened, open, live, unsure, read, refresh, onPick: pick } = output;
  const shown = here?.shown;
  const session = here?.session.id;
  const agent = opened?.agent;
  // A file picked from a row's list is what was opened last, as a press on the row is.
  // The way back to that list opens nothing.
  const onPick = useCallback(
    (call: string | undefined) => {
      pick(call);
      if (call !== undefined && session !== undefined) {
        shown?.setLast(session, agent === undefined ? "row" : { agent });
      }
    },
    [pick, shown, session, agent],
  );
  if (here !== null && opened?.agent !== undefined) {
    return <AgentsOutput key={JSON.stringify([here.session.id, opened.agent])} here={here} opened={opened} agent={opened.agent} output={output} onPick={onPick} onGone={onGone} />;
  }
  return <OutputTab open={open} live={live} unsure={unsure} connected={!lost} read={read} refresh={refresh} onPick={onPick} onGone={onGone} />;
}

// AgentsOutput is the open row of an agent's conversation, which it has read for as
// long as it shows.
function AgentsOutput({ here, opened, agent, output, onPick, onGone }: PaneProps & { here: Here; opened: Opened; agent: string; onPick: OutputHere["onPick"] }) {
  const { session, reads, talkOf, lost } = here;
  const { read, talkWith, seek, way, opens } = output;
  // The reader that the Agents tab uses ends unless its agent is the opened one
  // (OneTalk). A row stays open here when the person goes on to another agent or to
  // the list, so then it's read by one of this tab's own.
  const shared = here.shown.get(session.id)?.id === agent;
  const talk = useMemo<TalkReads>(() => (shared ? talkOf : talkWith)(session.id, agent), [shared, talkOf, talkWith, session.id, agent]);
  const { items, trouble } = useSyncExternalStore(talk.watch, talk.get, talk.get);
  const list = useAgents(reads, session.id);
  const fact = list.kind === "list" ? list.agents.find((a) => a.id === agent) : undefined;
  // Until both have been read, nothing tells how a call with no end stands.
  const unread = list.kind === "reading" || (items === null && trouble === null);
  const working = !lost && (list.kind === "reading" || (fact !== undefined && agentState(fact) === "working"));
  const { open, live, unsure, at } = useOpenRow(session.id, opened, items ?? undefined, working, unread);
  const refresh = useCallback<Refresh>(
    async (call, signal, search) => {
      let r = await talk.again();
      // Nothing is read while the window is hidden, so it's asked for again once it shows.
      while (!r.ok && browserView.hidden() && !signal.aborted) {
        await windowShown(signal);
        r = await talk.again();
      }
      if (!r.ok || holds(r.items, call) || !talk.get().earlier) {
        return r.ok;
      }
      if (signal.aborted) {
        return false;
      }
      // A long burst doesn't list its first calls, but the core knows them once it's read.
      const now = await read(session.id, call, agent, signal);
      if (!now.ok || now.doc.status === "unreadable") {
        // That tells nothing of the call, unless its whole record has gone.
        return !now.ok && now.reason === "gone";
      }
      if (now.doc.status !== "not_in_record") {
        return true;
      }
      // The window that's held begins after the call: the person had opened it from an
      // earlier part, which this reader hasn't read.
      return search && seek(session.id, agent, call, signal);
    },
    [talk, read, seek, session.id, agent],
  );
  const takesFocus = useCallback(() => {
    const now = way.current === "call";
    way.current = null;
    return now;
  }, [way]);
  const onBack = () => {
    way.current = "agent";
    // Opened anew it would start at its end, and not at the line that was being read.
    if (here.shown.get(session.id)?.id !== agent) {
      here.shown.open(session.id, agent);
    }
    // An agent at work soon has newer calls that fold the row away.
    if (items !== null && at !== undefined && isFolded(items, at)) {
      here.shown.get(session.id)?.unfolded?.add(at);
    }
    opens.current(AGENTS_TAB, null);
  };
  return <OutputTab open={open} live={live} unsure={unsure} connected={!lost} read={read} refresh={refresh} onPick={onPick} onGone={onGone} onBack={onBack} takesFocus={takesFocus} />;
}

// windowShown resolves once the window can be seen, or as signal ends.
function windowShown(signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    const look = () => {
      if (!browserView.hidden() || signal.aborted) {
        unfollow();
        signal.removeEventListener("abort", look);
        resolve();
      }
    };
    const unfollow = browserView.onChange(look);
    signal.addEventListener("abort", look);
    look();
  });
}

const watchNothing = () => () => {};

// useAgentRow is the call to mark the open row by in its agent's conversation, while
// that agent is the opened one.
function useAgentRow(opened: Opened | undefined): string | undefined {
  const here = useContext(AgentsHere);
  const agent = opened?.agent;
  const shows = () => here !== null && agent !== undefined && here.shown.get(here.session.id)?.id === agent;
  const shown = useSyncExternalStore(here?.shown.watch ?? watchNothing, shows, shows);
  const talk = useMemo(() => (shown && here !== null && agent !== undefined ? here.talkOf(here.session.id, agent) : null), [shown, here, agent]);
  const items = useSyncExternalStore(talk?.watch ?? watchNothing, () => talk?.get().items ?? null);
  return useMemo(() => (opened === undefined || items === null ? undefined : rowNow(items, opened)?.at), [opened, items]);
}

// AgentsPane is what the pane draws for the Agents tab: the agents, whose rows open
// the Output tab.
export function AgentsPane({ output, onGone }: PaneProps) {
  const { opened, onAgentPress, way, opens } = output;
  const at = useAgentRow(opened);
  const box = useRef<HTMLDivElement>(null);
  const here = useContext(AgentsHere);
  const shown = here?.shown;
  const session = here?.session.id;
  const onOpen = useCallback<OpenCall>(
    (row, agent, talk) => {
      way.current = "call";
      onAgentPress(row, agent, talk);
      // In the conversation it's the agent's row that leads here.
      if (session !== undefined) {
        shown?.setLast(session, { agent });
      }
      opens.current(OUTPUT_TAB, null);
    },
    [onAgentPress, opens, way, shown, session],
  );
  // The way back from a call leads to its row, or to the tab where that's gone.
  const gone = useRef(onGone);
  useLayoutEffect(() => {
    gone.current = onGone;
  });
  useLayoutEffect(() => {
    if (way.current === "agent") {
      const row = Array.from(box.current?.querySelectorAll("button") ?? []).find((b) => b.getAttribute("aria-current") === "true");
      if (row === undefined) {
        gone.current();
      } else {
        row.focus({ preventScroll: true });
        // Newer calls may have moved it out of sight. The tests' DOM has no scrollIntoView.
        if (typeof row.scrollIntoView === "function") {
          row.scrollIntoView({ block: "nearest" });
        }
      }
    }
    way.current = null;
  }, [way]);
  return (
    <div ref={box}>
      <AgentsTab open={at} onOpen={onOpen} />
    </div>
  );
}

// OpensRows is a session's conversation whose rows open the pane on the tab for
// what they gave. output is what useOutput gives.
export function OpensRows({ output, ...conversation }: { output: OutputHere } & Omit<ComponentProps<typeof Conversation>, "onOpen">) {
  const { onPress, opens } = output;
  const openPane = useContext(OpenPane);
  useLayoutEffect(() => {
    opens.current = openPane;
  }, [opens, openPane]);
  const here = useContext(AgentsHere);
  const shown = here?.shown;
  const session = here?.session.id;
  const onOpen = useCallback(
    (row: Pressed) => {
      // The row's button has the focus once it's pressed, where the browser gives
      // a button any.
      const from = document.activeElement === document.body ? null : (document.activeElement as HTMLElement | null);
      // An agent's own row opens it (Rows.tsx). A call that started one the page
      // can't tell leads to all of them.
      if (row.kind === "agent") {
        if (session !== undefined) {
          shown?.close(session);
          shown?.setLast(session, null);
        }
        openPane(AGENTS_TAB, from);
        return;
      }
      onPress(row);
      if (session !== undefined) {
        shown?.setLast(session, "row");
      }
      openPane(OUTPUT_TAB, from);
    },
    [onPress, openPane, shown, session],
  );
  const marks = useMemo(() => (shown === undefined || session === undefined ? null : { shown, session }), [shown, session]);
  return (
    <RowMarks value={marks}>
      <Conversation {...conversation} onOpen={onOpen} />
    </RowMarks>
  );
}
