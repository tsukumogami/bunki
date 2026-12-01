import type { TaskList as TaskListDoc } from "./types";

// TaskListHeader is where later work puts controls above the list. It
// renders nothing yet.
export function TaskListHeader() {
  return null;
}

interface Props {
  list: TaskListDoc | null;
  selected: string | null;
  failed: boolean;
  onSelect: (id: string) => void;
}

export function TaskList({ list, selected, failed, onSelect }: Props) {
  return (
    <nav className="task-list" aria-label="Tasks">
      <TaskListHeader />
      {failed && <p className="notice">bunki isn't responding.</p>}
      {list === null && !failed && <p className="notice">Loading tasks...</p>}
      {list?.mode === "records" && <p className="notice">Reading niwa's session records directly.</p>}
      {list?.problems.map((p, i) => (
        <p className="problem" key={`${p.subject}-${i}`}>
          {p.subject}: {p.error}
        </p>
      ))}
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
              {t.name}
            </button>
          </li>
        ))}
      </ul>
    </nav>
  );
}
