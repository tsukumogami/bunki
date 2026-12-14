import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { getConversation, getTasks, type Fetch } from "./api";
import { ContextPanel } from "./ContextPanel";
import { Conversation, type ConversationState } from "./Conversation";
import { HandOffNotice } from "./HandOffNotice";
import { Home, NEW_SESSION } from "./Home";
import { lineageRoots, useLineage, workspaceNames, type WorkspaceNames } from "./lineage";
import { PermissionCard } from "./PermissionCard";
import { MessageBox } from "./MessageBox";
import { NewTask } from "./NewTask";
import type { RailViewStore } from "./railView";
import { goneReason, TaskList } from "./TaskList";
import type { Conversation as ConversationDoc, TaskList as TaskListDoc, Workspaces } from "./types";

// The page refreshes the list and the selected conversation this often.
export const POLL_MS = 5000;

// The wordmark's text, and the name assistive technology reads for it: the
// button goes home, which the two characters and the name alone don't say.
export const WORDMARK = "分岐 bunki";
export const WORDMARK_NAME = "bunki, home";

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

// inHidden says whether an element is inside a subtree the hidden attribute
// takes off the page, as the new-session form is while it's closed. A
// browser keeps such an element as the focused one until it next draws, and
// then drops focus to the body.
function inHidden(element: Element): boolean {
  for (let n: Node | null = element; n !== null; n = n.parentNode) {
    if ((n as Partial<Element>).hasAttribute?.("hidden") === true) {
      return true;
    }
  }
  return false;
}

export function App({ fetchFn, onRefused, viewStore }: Props) {
  const [list, setList] = useState<TaskListDoc | null>(null);
  // The main area shows one of three views: the home view (no session
  // selected, the form closed), the selected session's conversation, or the
  // new-session form. A session is never selected while the form is open.
  const [selected, setSelected] = useState<string | null>(null);
  const [formOpen, setFormOpen] = useState(false);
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

  // A newly shown view is read from the top. Only a switch moves the reading
  // position; a refresh never does.
  useLayoutEffect(() => {
    if (region.current !== null) {
      region.current.scrollTop = 0;
    }
  }, [selected, formOpen]);

  // leave drops the selected session, if any. Its conversation is unmounted,
  // and with it whatever was typed and not sent in its message box; a late
  // answer for it is dropped by the generation.
  const leave = useCallback(() => {
    if (selection.current.id === null) {
      return;
    }
    selection.current = { id: null, generation: selection.current.generation + 1 };
    setSelected(null);
    setConversation(null);
    setConversationFailed(false);
  }, []);

  // goHome shows the home view: no session selected and the form closed.
  const goHome = useCallback(() => {
    leave();
    setFormOpen(false);
  }, [leave]);

  // openForm shows the new-session form in the main area. The conversation
  // and the form never show together, so the selected session is left.
  const openForm = useCallback(() => {
    leave();
    setFormOpen(true);
  }, [leave]);

  // show selects a session and closes the form.
  const show = useCallback(
    (id: string) => {
      setFormOpen(false);
      if (id === selection.current.id) {
        return;
      }
      const generation = selection.current.generation + 1;
      selection.current = { id, generation };
      setSelected(id);
      setConversation(null);
      setConversationState("loading");
      setConversationFailed(false);
      void loadConversation(id, generation);
    },
    [loadConversation],
  );

  // select is a click on a row or a band entry: on the selected session it
  // goes home, on any other it shows that session.
  const select = (id: string) => {
    if (id === selection.current.id) {
      goHome();
    } else {
      show(id);
    }
  };

  // A start closes the form and shows the new session, whose row is selected
  // as soon as the list read that follows names it. An answer that names no
  // session still closes the form: the list read shows what was started.
  const startedSession = useCallback(
    (id: string) => {
      started();
      if (id !== "") {
        show(id);
      } else {
        goHome();
      }
    },
    [started, show, goHome],
  );

  // Esc goes home from anywhere but a field: in a text box or a select it's
  // the person's way out of typing or of an open list, not of the view.
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || event.defaultPrevented) {
        return;
      }
      const tag = (event.target as { localName?: unknown } | null)?.localName;
      if (tag === "input" || tag === "textarea" || tag === "select") {
        return;
      }
      goHome();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [goHome]);

  // A change of view can take the focused control with it (a home entry, a
  // card's button, the form's Start). Focus then goes to the main area, so
  // the next Tab lands on the new view's first control and not back at the
  // top of the page. A control that's still there, a row or the wordmark,
  // keeps focus.
  const viewed = useRef({ selected, formOpen });
  useEffect(() => {
    if (viewed.current.selected === selected && viewed.current.formOpen === formOpen) {
      return;
    }
    viewed.current = { selected, formOpen };
    const active = document.activeElement;
    if (active === null || active === document.body || !document.body.contains(active) || inHidden(active)) {
      region.current?.focus();
    }
  }, [selected, formOpen]);

  const selectedTask = list?.tasks.find((t) => t.id === selected);
  const lost = listFailed;
  const selectedMark = lost ? "unknown" : selectedTask?.mark;
  const selectedGone = lost ? undefined : goneReason(selectedTask);
  const selectedName = selectedTask?.name ?? conversation?.task.name ?? "";

  return (
    <div className="layout">
      <header className="topbar">
        <h1 className="wordmark-heading">
          <button type="button" className="wordmark" aria-label={WORDMARK_NAME} onClick={goHome}>
            {WORDMARK}
          </button>
        </h1>
        <button type="button" className="refresh" onClick={() => void refresh()}>
          Refresh
        </button>
      </header>
      <aside className="column tasks">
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
          top={
            <button type="button" className="rail-new" onClick={openForm}>
              {NEW_SESSION}
            </button>
          }
        />
      </aside>
      <main className="column main" ref={region} tabIndex={-1}>
        {/* The home view shows only while nothing is selected, so an entry
            always shows its session: there's no second click to send home. */}
        {selected === null && !formOpen && (
          <Home list={list} lineage={lineage} names={names} lost={lost} onSelect={show} onNew={openForm} />
        )}
        {selected !== null && (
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
        {/*
          The form stays mounted while another view shows: its fields, a
          make's progress and the workspaces document the rail names its
          workspaces from all live in it. hidden takes it out of the tab
          order and away from assistive technology.
        */}
        <div className="form-view" hidden={!formOpen}>
          <NewTask
            fetchFn={fetchFn}
            onRefused={onRefused}
            onStarted={startedSession}
            lost={lost}
            onWorkspaces={gotWorkspaces}
            hidden={!formOpen}
          />
        </div>
      </main>
      {/* The third column holds nothing yet and takes no space (styles.css). */}
      <aside className="column context">
        <ContextPanel />
      </aside>
    </div>
  );
}
