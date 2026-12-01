import type { Conversation, TaskList } from "./types";

// Fetch is the part of window.fetch the page uses, so tests can pass a fake.
export type Fetch = (input: string, init?: RequestInit) => Promise<Response>;

// A read either returns the document, finds the task gone (404), or fails;
// a failed read leaves the last data on screen.
export type Result<T> = { ok: true; value: T } | { ok: false; reason: "gone" | "failed" };

async function read<T>(fetchFn: Fetch, path: string, schema: string): Promise<Result<T>> {
  try {
    const resp = await fetchFn(path, { headers: { Accept: "application/json" }, cache: "no-store" });
    if (resp.status === 404) {
      return { ok: false, reason: "gone" };
    }
    if (!resp.ok) {
      return { ok: false, reason: "failed" };
    }
    const doc: unknown = await resp.json();
    if (typeof doc !== "object" || doc === null || (doc as { schema?: unknown }).schema !== schema) {
      return { ok: false, reason: "failed" };
    }
    return { ok: true, value: doc as T };
  } catch {
    return { ok: false, reason: "failed" };
  }
}

export function getTasks(fetchFn: Fetch): Promise<Result<TaskList>> {
  return read<TaskList>(fetchFn, "/api/tasks", "bunki.task-list/v1");
}

export function getConversation(fetchFn: Fetch, id: string): Promise<Result<Conversation>> {
  return read<Conversation>(fetchFn, `/api/tasks/${encodeURIComponent(id)}/conversation`, "bunki.conversation/v1");
}
