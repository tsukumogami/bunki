// The two documents bunki-core serves, as the page reads them.

export interface Problem {
  subject: string;
  error: string;
}

export interface TaskEntry {
  id: string;
  name: string;
  created: string | null;
  agent: string;
  workspace_root: string;
}

export interface TaskList {
  schema: "bunki.task-list/v1";
  mode: "listing" | "records";
  problems: Problem[];
  tasks: TaskEntry[];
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
