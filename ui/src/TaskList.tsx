import type { Mark, TaskList as TaskListDoc } from "./types";

// HELD_UNREADABLE is shown when bunki found held-message files it couldn't
// read; it leaves them as they are.
export const HELD_UNREADABLE = "bunki couldn't read its held messages.";

// LOST is shown once while the last task-list read got no answer from the
// core. Every mark then reads Unknown, and the page starts and sends nothing
// until a read answers again.
export const LOST = "Lost connection to bunki.";

// NOT_RESPONDING is shown when only the selected conversation's read got no
// answer.
export const NOT_RESPONDING = "bunki isn't responding.";

// markLabels are the words each mark shows as.
export const markLabels: Record<Mark, string> = {
  working: "Working",
  your_turn: "Your turn",
  not_running: "Not running",
  unknown: "Unknown",
};

// MarkLabel shows a task's mark as text. Only Your turn gets a cue of its
// own, so the tasks waiting on the person stand out; nothing else is raised.
export function MarkLabel({ mark }: { mark: Mark | undefined }) {
  const m: Mark = mark !== undefined && mark in markLabels ? mark : "unknown";
  return <span className={m === "your_turn" ? "mark mark-your-turn" : "mark"}>{markLabels[m]}</span>;
}

// TaskListHeader is where later work puts controls above the list. It
// renders nothing yet.
export function TaskListHeader() {
  return null;
}

interface Props {
  list: TaskListDoc | null;
  selected: string | null;
  // failed says the last conversation read got no answer.
  failed: boolean;
  // lost says the last task-list read got no answer.
  lost?: boolean;
  onSelect: (id: string) => void;
}

export function TaskList({ list, selected, failed, lost = false, onSelect }: Props) {
  return (
    <nav className="task-list" aria-label="Tasks">
      <TaskListHeader />
      {lost && (
        <p className="notice lost" role="alert">
          {LOST}
        </p>
      )}
      {failed && !lost && <p className="notice">{NOT_RESPONDING}</p>}
      {list === null && !failed && !lost && <p className="notice">Loading tasks...</p>}
      {list?.mode === "records" && <p className="notice">Reading niwa's session records directly.</p>}
      {list?.problems.map((p, i) => (
        <p className="problem" key={`${p.subject}-${i}`}>
          {p.subject}: {p.error}
        </p>
      ))}
      {list?.held_unreadable === true && <p className="problem">{HELD_UNREADABLE}</p>}
      {list !== null && list.tasks.length === 0 && list.problems.length === 0 && (
        <p className="notice">No tasks yet.</p>
      )}
      <ul>
        {list?.tasks.map((t) => (
          <li key={t.id}>
            <button
              type="button"
              className={t.id === selected ? "task selected" : "task"}
              aria-current={t.id === selected ? "true" : undefined}
              onClick={() => onSelect(t.id)}
            >
              <span className="task-name">{t.name}</span> <MarkLabel mark={lost ? "unknown" : t.mark} />
            </button>
          </li>
        ))}
      </ul>
      {list?.held_elsewhere !== undefined && list.held_elsewhere.length > 0 && (
        <section className="held-elsewhere" aria-label="Held for tasks no longer listed">
          <h2>Held for tasks no longer listed</h2>
          <ul>
            {list.held_elsewhere.map((h) => (
              <li key={h.id}>
                <span className="task-name">{h.name}</span>: <span className="text">{h.held.text}</span>
              </li>
            ))}
          </ul>
        </section>
      )}
    </nav>
  );
}
