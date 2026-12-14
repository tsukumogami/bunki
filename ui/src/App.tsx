import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { getConversation, getTasks, type Fetch } from "./api";
import { ContextPanel } from "./ContextPanel";
import { Conversation, type ConversationState } from "./Conversation";
import { HandOffNotice } from "./HandOffNotice";
import { lineageRoots, useLineage, workspaceNames, type WorkspaceNames } from "./lineage";
import { PermissionCard } from "./PermissionCard";
import { MessageBox } from "./MessageBox";
import { NewTask } from "./NewTask";
import type { RailViewStore } from "./railView";
import { goneReason, TaskList } from "./TaskList";
import type { Conversation as ConversationDoc, TaskList as TaskListDoc, Workspaces } from "./types";

// The page refreshes the list and the selected conversation this often.
export const POLL_MS = 5000;

interface Props {
  // fetchFn sends the page's credential with every request.
  fetchFn: Fetch;
  // onRefused is called when the core no longer takes the credential.
  onRefused?: () => void;
  // viewStore keeps the rail's Tree or Flat choice across loads.
  viewStore?: RailViewStore | undefined;
}

// Selection is the selected task as the fetches see it. generation goes up on
// every switch; a conversation answer is shown only while the generation it
// was asked under is current, so a late answer for the task selected before
// is dropped instead of shown under the new one.
interface Selection {
  id: string | null;
  generation: number;
}

export function App({ fetchFn, onRefused, viewStore }: Props) {
  const [list, setList] = useState<TaskListDoc | null>(null);
  const [selected, setSelected] = useState<string | null>(null);
  const [conversation, setConversation] = useState<ConversationDoc | null>(null);
  const [conversationState, setConversationState] = useState<ConversationState>("loading");
  // Each flag says the last read of its resource got no answer from the core.
  // A failed list read means the connection is lost: every mark shows as
  // Unknown and nothing is started or sent until a list read answers. A
  // failed conversation read alone says "bunki isn't responding.".
  const [listFailed, setListFailed] = useState(false);
  const [conversationFailed, setConversationFailed] = useState(false);

  // tick counts the timer's refreshes. Lineage is read once per tick and
  // apart from refresh(), so a lineage read that's slow or never answers
  // holds back neither the list nor the conversation; the Refresh control
  // and a first load ask for none.
  const [tick, setTick] = useState(0);
  const lineage = useLineage(fetchFn, lineageRoots(list), tick);

  // The workspaces' names, from the document the new-session form reads. The
  // rail asks for none itself; until the form has read one, and for a root it
  // doesn't name, the rail shows the last element of the root's path.
  const [names, setNames] = useState<WorkspaceNames>(new Map());
  const gotWorkspaces = useCallback((doc: Workspaces) => setNames(workspaceNames(doc)), []);

  const selection = useRef<Selection>({ id: null, generation: 0 });
  // The refresh in flight, if any. The timer and the Refresh control both go
  // through refresh(), and one asked for while another runs joins it rather
  // than starting a second pair of fetches.
  const inFlight = useRef<Promise<void> | null>(null);
  const region = useRef<HTMLElement>(null);

  const loadList = useCallback(async () => {
    const r = await getTasks(fetchFn);
    if (r.ok) {
      setList(r.value);
      setListFailed(false);
    } else if (r.reason === "refused") {
      onRefused?.();
    } else {
      setListFailed(true);
    }
  }, [fetchFn, onRefused]);

  const loadConversation = useCallback(
    async (id: string, generation: number) => {
      const r = await getConversation(fetchFn, id);
      if (selection.current.generation !== generation) {
        return;
      }
      if (r.ok) {
        setConversation(r.value);
        setConversationState("shown");
        setConversationFailed(false);
      } else if (r.reason === "refused") {
        onRefused?.();
      } else if (r.reason === "gone") {
        // The core answered: the task left the list. What's shown stays.
        setConversationState("gone");
        setConversationFailed(false);
      } else {
        setConversationFailed(true);
      }
    },
    [fetchFn, onRefused],
  );

  const refresh = useCallback((): Promise<void> => {
    const running = inFlight.current;
    if (running !== null) {
      return running;
    }
    const { id, generation } = selection.current;
    const done = () => {
      inFlight.current = null;
    };
    const started = Promise.all([loadList(), id === null ? null : loadConversation(id, generation)]).then(done, done);
    inFlight.current = started;
    return started;
  }, [loadList, loadConversation]);

  // started reads the list again once a task has started, so it shows
  // without waiting for the timer. A refresh already in flight began before
  // the start, so a fresh one follows it.
  const started = useCallback(() => {
    const running = inFlight.current ?? Promise.resolve();
    void running.then(() => refresh());
  }, [refresh]);

  useEffect(() => {
    void refresh();
    const timer = setInterval(() => {
      void refresh();
      setTick((n) => n + 1);
    }, POLL_MS);
    return () => clearInterval(timer);
  }, [refresh]);

  // A newly selected task's conversation is read from the top. Only a switch
  // moves the reading position; a refresh never does.
  useLayoutEffect(() => {
    if (region.current !== null) {
      region.current.scrollTop = 0;
    }
  }, [selected]);

  const select = (id: string) => {
    if (id === selection.current.id) {
      return;
    }
    const generation = selection.current.generation + 1;
    selection.current = { id, generation };
    setSelected(id);
    setConversation(null);
    setConversationState("loading");
    void loadConversation(id, generation);
  };

  const selectedTask = list?.tasks.find((t) => t.id === selected);
  const lost = listFailed;
  const selectedMark = lost ? "unknown" : selectedTask?.mark;
  const selectedGone = lost ? undefined : goneReason(selectedTask);
  const selectedName = selectedTask?.name ?? conversation?.task.name ?? "";

  return (
    <div className="layout">
      <aside className="column tasks">
        <header className="tasks-header">
          <h1>bunki</h1>
          <button type="button" className="refresh" onClick={() => void refresh()}>
            Refresh
          </button>
        </header>
        <NewTask fetchFn={fetchFn} onRefused={onRefused} onStarted={started} lost={lost} onWorkspaces={gotWorkspaces} />
        <TaskList
          list={list}
          selected={selected}
          failed={conversationFailed}
          lost={lost}
          onSelect={select}
          fetchFn={fetchFn}
          onRefused={onRefused}
          onChanged={started}
          lineage={lineage}
          names={names}
          viewStore={viewStore}
        />
      </aside>
      <main className="column main" ref={region}>
        {selected === null ? (
          <p className="notice">Select a session to read its conversation.</p>
        ) : (
          <Conversation
            key={selected}
            name={selectedName}
            mark={selectedMark}
            gone={selectedGone}
            conversation={conversation}
            state={conversationState}
            card={
              conversation?.card !== undefined ? (
                <PermissionCard
                  key={conversation.card.id}
                  taskId={selected}
                  card={conversation.card}
                  fetchFn={fetchFn}
                  onRefused={onRefused}
                  onAnswered={started}
                />
              ) : (
                conversation?.notice !== undefined && !lost && <HandOffNotice notice={conversation.notice} />
              )
            }
            footer={
              <MessageBox
                taskId={selected}
                fetchFn={fetchFn}
                onRefused={onRefused}
                mark={selectedMark}
                held={selectedTask?.held}
                lost={lost}
                blocked={selectedTask?.can_message === false ? (selectedTask.message_sentence ?? "") : null}
                onChanged={started}
              />
            }
          />
        )}
      </main>
      <aside className="column context">
        <ContextPanel />
      </aside>
    </div>
  );
}
