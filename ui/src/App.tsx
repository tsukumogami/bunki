import { useCallback, useEffect, useState } from "react";
import { getConversation, getTasks, type Fetch } from "./api";
import { ContextPanel } from "./ContextPanel";
import { Conversation, type ConversationState } from "./Conversation";
import { TaskList } from "./TaskList";
import type { Conversation as ConversationDoc, TaskList as TaskListDoc } from "./types";

// The page refreshes the list and the selected conversation this often.
export const POLL_MS = 5000;

interface Props {
  fetchFn: Fetch;
}

export function App({ fetchFn }: Props) {
  const [list, setList] = useState<TaskListDoc | null>(null);
  const [listFailed, setListFailed] = useState(false);
  const [selected, setSelected] = useState<string | null>(null);
  const [conversation, setConversation] = useState<ConversationDoc | null>(null);
  const [conversationState, setConversationState] = useState<ConversationState>("loading");

  const refreshList = useCallback(async () => {
    const r = await getTasks(fetchFn);
    if (r.ok) {
      setList(r.value);
      setListFailed(false);
    } else {
      setListFailed(true);
    }
  }, [fetchFn]);

  useEffect(() => {
    void refreshList();
    const timer = setInterval(() => void refreshList(), POLL_MS);
    return () => clearInterval(timer);
  }, [refreshList]);

  useEffect(() => {
    if (selected === null) {
      return;
    }
    let current = true;
    const refresh = async () => {
      const r = await getConversation(fetchFn, selected);
      if (!current) {
        return;
      }
      if (r.ok) {
        setConversation(r.value);
        setConversationState("shown");
      } else {
        setConversationState(r.reason);
      }
    };
    void refresh();
    const timer = setInterval(() => void refresh(), POLL_MS);
    return () => {
      current = false;
      clearInterval(timer);
    };
  }, [fetchFn, selected]);

  const select = (id: string) => {
    if (id === selected) {
      return;
    }
    setSelected(id);
    setConversation(null);
    setConversationState("loading");
  };

  const selectedName =
    list?.tasks.find((t) => t.id === selected)?.name ?? conversation?.task.name ?? "";

  return (
    <div className="layout">
      <aside className="column tasks">
        <h1>bunki</h1>
        <TaskList list={list} selected={selected} failed={listFailed} onSelect={select} />
      </aside>
      <main className="column main">
        {selected === null ? (
          <p className="notice">Select a task to read its conversation.</p>
        ) : (
          <Conversation name={selectedName} conversation={conversation} state={conversationState} />
        )}
      </main>
      <aside className="column context">
        <ContextPanel />
      </aside>
    </div>
  );
}
