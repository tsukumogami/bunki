// The two documents bunki-core serves, as the page reads them.

export interface Problem {
  subject: string;
  error: string;
}

// Mark is what a task is doing, as bunki-core worked it out.
export type Mark = "working" | "your_turn" | "not_running" | "unknown";

// HeldState is where a message held for a turn's end stands.
export type HeldState = "waiting" | "sending" | "delivered" | "returned";

// Held is a task's held message. A delivered one carries the calls niwa
// declined; a returned one niwa's reason, bunki's sentence and niwa's detail.
export interface Held {
  state: HeldState;
  text: string;
  reason?: string;
  sentence?: string;
  detail?: string;
  declined: { tool: string; label: string }[];
  created: string;
  last_attempt?: string;
}

export interface TaskEntry {
  id: string;
  name: string;
  created: string | null;
  agent: string;
  workspace_root: string;
  mark: Mark;
  held?: Held;
  // can_message is false once niwa refused a message to the task with a
  // reason saying it can't take messages any more; message_sentence is
  // bunki's sentence for that reason. The page reads only an explicit
  // false as "can't take messages".
  can_message?: boolean;
  message_reason?: string;
  message_sentence?: string;
}

// HeldTask is a held message whose task the list no longer shows.
export interface HeldTask {
  id: string;
  name: string;
  held: Held;
}

export interface TaskList {
  schema: "bunki.task-list/v1";
  mode: "listing" | "records";
  problems: Problem[];
  tasks: TaskEntry[];
  held_elsewhere?: HeldTask[];
  held_unreadable?: boolean;
}

export type ConversationStatus = "ok" | "nothing_recorded" | "other_agent" | "unreadable";

export interface Item {
  id: string;
  kind: "prompt" | "burst" | "closing" | "no_closing";
  time?: string;
  text?: string;
  request?: boolean;
  calls?: number;
  tools?: string[];
}

export interface Conversation {
  schema: "bunki.conversation/v1";
  task: { id: string; name: string };
  status: ConversationStatus;
  error?: string;
  items: Item[];
}

// The documents behind the new-task box.

export type WorkspacesState = "ready" | "none" | "missing" | "too-old" | "unreadable";

export interface Workspace {
  name: string;
  root: string;
}

export interface Workspaces {
  schema: "bunki.workspaces/v1";
  state: WorkspacesState;
  sentence?: string;
  workspaces: Workspace[];
}

export interface RunAs {
  id: string;
  label: string;
}

export interface RunAsList {
  schema: "bunki.run-as/v1";
  options: RunAs[];
}
