import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { getConversation, getSteps, getTasks, type Fetch } from "./api";
import { ContextPanel } from "./ContextPanel";
import { Conversation, type ConversationState } from "./Conversation";
import { MessageBox } from "./MessageBox";
import { NewTask } from "./NewTask";
import { lostLine, stepLineState, type StepLineState } from "./StepLine";
import { goneReason, TaskList } from "./TaskList";
import type { Conversation as ConversationDoc, TaskList as TaskListDoc } from "./types";

// The page refreshes the list and the selected conversation this often.
export const POLL_MS = 5000;

interface Props {
  // fetchFn sends the page's credential with every request.
  fetchFn: Fetch;
  // onRefused is called when the core no longer takes the credential.
  onRefused?: () => void;
}

// Selection is the selected task as the fetches see it. generation goes up on
// every switch; a conversation answer is shown only while the generation it
// was asked under is current, so a late answer for the task selected before
// is dropped instead of shown under the new one.
interface Selection {
  id: string | null;
  generation: number;
}

export function App({ fetchFn, onRefused }: Props) {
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
  // steps is the selected task's workflow step; none until a read answers.
  const [steps, setSteps] = useState<StepLineState>({ status: "none" });
  // listFailedNow is listFailed as the step read sees it when its answer
  // arrives, which may be before React has rendered the list's answer.
  const listFailedNow = useRef(false);

  const selection = useRef<Selection>({ id: null, generation: 0 });
  // The refresh in flight, if any. The timer and the Refresh control both go
  // through refresh(), and one asked for while another runs joins it rather
  // than starting a second pair of fetches.
  const inFlight = useRef<Promise<void> | null>(null);
  // The selection generation of the step read in flight, if any. It runs
  // beside the list and conversation reads, not inside their refresh, so a
  // slow koto never holds up their next poll; a step read asked for while
  // one for the same selection runs is skipped.
  const stepsInFlight = useRef<number | null>(null);
  const region = useRef<HTMLElement>(null);

  const loadList = useCallback(async () => {
    const r = await getTasks(fetchFn);
    if (r.ok) {
      listFailedNow.current = false;
      setList(r.value);
      setListFailed(false);
    } else if (r.reason === "refused") {
      onRefused?.();
    } else {
      listFailedNow.current = true;
      setListFailed(true);
      setSteps(lostLine);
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

  // loadSteps reads the selected task's step. listRead, when given, ends
  // once the same poll's list read has: the list read itself, or the whole
  // refresh in flight when the poll joined one. A step read that fails waits
  // for it before it's shown, so a failure that comes first can't show the sentence on a
  // line that was empty when the page is about to show it lost its
  // connection. Only the step line waits; the list and the conversation
  // never wait on the step read.
  const loadSteps = useCallback(
    async (id: string, generation: number, listRead?: Promise<unknown>) => {
      if (stepsInFlight.current === generation) {
        return;
      }
      stepsInFlight.current = generation;
      try {
        const r = await getSteps(fetchFn, id);
        if (!r.ok && r.reason === "failed" && listRead !== undefined) {
          await listRead;
        }
        if (selection.current.generation !== generation) {
          return;
        }
        if (r.ok) {
          // An answer is newer than any list failure: the core answered for
          // this task, so the line follows it even while the list read
          // fails, until a later list failure turns runs into the sentence.
          setSteps(stepLineState(r.value.status, r.value.runs));
        } else if (r.reason === "refused") {
          onRefused?.();
        } else if (r.reason === "gone") {
          setSteps({ status: "none" });
        } else if (listFailedNow.current) {
          // With the connection lost, a failed read says no more than the
          // list's does: runs give way to the sentence, nothing stays nothing.
          setSteps(lostLine);
        } else {
          setSteps({ status: "unreadable" });
        }
      } finally {
        if (stepsInFlight.current === generation) {
          stepsInFlight.current = null;
        }
      }
    },
    [fetchFn, onRefused],
  );

  // refresh starts a step read for the selected task on every call, beside
  // the list and conversation reads rather than inside them, so a refresh
  // that joins one in flight still reads the step, unless a step read for
  // this selection is still running.
  const refresh = useCallback((): Promise<void> => {
    const { id, generation } = selection.current;
    const running = inFlight.current;
    if (running !== null) {
      if (id !== null) {
        void loadSteps(id, generation, running);
      }
      return running;
    }
    const listRead = loadList();
    if (id !== null) {
      void loadSteps(id, generation, listRead);
    }
    const done = () => {
      inFlight.current = null;
    };
    const started = Promise.all([listRead, id === null ? null : loadConversation(id, generation)]).then(done, done);
    inFlight.current = started;
    return started;
  }, [loadList, loadConversation, loadSteps]);

  // started reads the list again once a task has started, so it shows
  // without waiting for the timer. A refresh already in flight began before
  // the start, so a fresh one follows it.
  const started = useCallback(() => {
    const running = inFlight.current ?? Promise.resolve();
    void running.then(() => refresh());
  }, [refresh]);

  useEffect(() => {
    void refresh();
    const timer = setInterval(() => void refresh(), POLL_MS);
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
    setSteps({ status: "none" });
    void loadConversation(id, generation);
    void loadSteps(id, generation);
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
        <NewTask fetchFn={fetchFn} onRefused={onRefused} onStarted={started} lost={lost} />
        <TaskList
          list={list}
          selected={selected}
          failed={conversationFailed}
          lost={lost}
          onSelect={select}
          fetchFn={fetchFn}
          onRefused={onRefused}
          onChanged={started}
        />
      </aside>
      <main className="column main" ref={region}>
        {selected === null ? (
          <p className="notice">Select a task to read its conversation.</p>
        ) : (
          <Conversation
            key={selected}
            name={selectedName}
            mark={selectedMark}
            gone={selectedGone}
            conversation={conversation}
            state={conversationState}
            steps={steps}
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
