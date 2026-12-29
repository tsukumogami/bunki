import { useCallback, useContext, useLayoutEffect, useMemo, useRef, useState, type ComponentProps, type RefObject } from "react";
import { getConversation, type ConversationWindow, type Fetch } from "./api";
import { joinCalls, rowState, rowWords, type CallRow } from "./callRows";
import { Conversation } from "./Conversation";
import { getCall } from "./output";
import type { OpenOutput, ReadCall, Refresh } from "./OutputTab";
import { OpenPane } from "./paneContext";
import type { Pressed } from "./Rows";
import type { CallFact, Conversation as ConversationDoc, Item } from "./types";

// Which row of a session's conversation is open in the pane's Output tab, and how
// its calls are read. OutputTab.tsx draws it.

// OUTPUT_TAB is the pane's tab for what a call gave.
export const OUTPUT_TAB = "output";

// AGENTS_TAB is the pane's tab for the session's agents.
const AGENTS_TAB = "agents";

// Opened is a session's open row: the call that opened it, the one of its calls
// whose text is shown, the row as it was last seen, and the window of the
// conversation it's in.
interface Opened {
  call: string;
  picked: string | undefined;
  row: CallRow;
  window: ConversationWindow;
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

// rowOf finds the row that holds a call, as the conversation draws it.
function rowOf(items: readonly Item[], call: string): CallRow | undefined {
  const list = items.find((item) => item.list?.some((c) => c.id === call) === true)?.list;
  return list && joinCalls(list).find((row) => row.calls.some((c) => c.id === call));
}

// rowNow is the open row in what the page holds, and at the call it was found by. A
// long run of calls loses its first ones (types.ts), so any call the row had will
// do, but a row without the call whose text is shown is no use.
function rowNow(items: readonly Item[], { call, picked, row }: Opened): { at: string; row: CallRow } | undefined {
  for (const at of [call, ...row.calls.map((c) => c.id)]) {
    const now = rowOf(items, at);
    if (now !== undefined) {
      return picked === undefined || now.calls.some((c) => c.id === picked) ? { at, row: now } : undefined;
    }
  }
  return undefined;
}

// outputOf is what the tab is told of a row. A call that isn't in what the page
// holds any more keeps its last words, but it can't be said to run.
function outputOf(session: string, { picked }: Opened, row: CallRow, live: boolean): OpenOutput {
  const alone = (c: CallFact): CallRow => ({ id: c.id, kind: c.kind, calls: [c] });
  return {
    session,
    words: rowWords(row),
    calls: row.calls.map((c) => ({ id: c.id, kind: c.kind, words: rowWords(alone(c)), note: rowState(alone(c), live), state: c.state, endedAt: c.ended_at, size: c.size })),
    picked,
  };
}

export interface OutputHere {
  open: OpenOutput | undefined;
  // live says that the open row's calls can be told to run.
  live: boolean;
  // call is the open row's, for the conversation to mark.
  call: string | undefined;
  read: ReadCall;
  refresh: Refresh;
  onPick: (call: string | undefined) => void;
  // onPress opens a row. It stays one function, so no item is drawn again for it.
  onPress: (row: Pressed) => void;
}

// useOutput keeps which row of each session is open for as long as the page is,
// and none of what its calls gave. held is what the page holds of the session's
// conversation, and conversation the one it shows.
export function useOutput(fetchFn: Fetch, session: string | null, conversation: ConversationDoc | null, live: boolean, held: RefObject<Parts>): OutputHere {
  const [all, setAll] = useState<ReadonlyMap<string, Opened>>(new Map());
  const opened = session === null ? undefined : all.get(session);
  const items = conversation?.items;
  const found = useMemo(() => (opened === undefined || items === undefined ? undefined : rowNow(items, opened)), [items, opened]);
  const row = found?.row ?? opened?.row;
  const running = live && found !== undefined;
  const open = useMemo(() => (session === null || opened === undefined || row === undefined ? undefined : outputOf(session, opened, row, running)), [session, opened, row, running]);

  const latest = useRef({ session, items, opened });
  useLayoutEffect(() => {
    latest.current = { session, items, opened };
    // The row as last seen is for when the conversation no longer holds it.
    if (opened !== undefined && found !== undefined) {
      opened.row = found.row;
    }
  });

  const onPress = useCallback(
    ({ ids: [call] }: Pressed) => {
      const { session: id, items: now, opened: was } = latest.current;
      const pressed = call === undefined || now === undefined ? undefined : rowOf(now, call);
      if (id === null || call === undefined || pressed === undefined || (was !== undefined && pressed.calls.some((c) => was.row.calls.some((had) => had.id === c.id)))) {
        return;
      }
      // A row of one call names it, so that its text stays when more join the row.
      const picked = pressed.calls.length === 1 ? call : undefined;
      setAll((old) => new Map(old).set(id, { call, picked, row: pressed, window: windowOf(held.current, call) }));
    },
    [held],
  );
  const onPick = useCallback((call: string | undefined) => {
    const { session: id, opened: was } = latest.current;
    if (id !== null && was !== undefined) {
      setAll((old) => new Map(old).set(id, { ...was, picked: call }));
    }
  }, []);
  const read = useCallback<ReadCall>((id, call, agent, signal) => getCall(fetchFn, id, call, agent, signal), [fetchFn]);
  const refresh = useCallback<Refresh>(
    async (call, signal) => {
      const { session: id, opened: was } = latest.current;
      if (id === null || was === undefined) {
        return false;
      }
      const r = await getConversation(fetchFn, id, was.window, signal);
      return r.ok && wasRead(was.window, call, r.value);
    },
    [fetchFn],
  );
  return { open, live: running, call: found?.at ?? opened?.call, read, refresh, onPick, onPress };
}

// OpensRows is a session's conversation whose rows open the pane on the tab for
// what they gave. onPress stays one function, as what Conversation gets then does.
export function OpensRows({ onPress, ...conversation }: { onPress: (row: Pressed) => void } & Omit<ComponentProps<typeof Conversation>, "onOpen">) {
  const openPane = useContext(OpenPane);
  const onOpen = useCallback(
    (row: Pressed) => {
      // The row's button has the focus once it's pressed, where the browser gives
      // a button any.
      const from = document.activeElement === document.body ? null : (document.activeElement as HTMLElement | null);
      // An agent's own row opens it (Rows.tsx). A call that started one the page
      // can't tell leads to all of them.
      if (row.kind === "agent") {
        openPane(AGENTS_TAB, from);
        return;
      }
      onPress(row);
      openPane(OUTPUT_TAB, from);
    },
    [onPress, openPane],
  );
  return <Conversation {...conversation} onOpen={onOpen} />;
}
