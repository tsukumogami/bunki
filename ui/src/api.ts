import type { Conversation, TaskList } from "./types";

// Fetch is the part of window.fetch the page uses, so tests can pass a fake.
export type Fetch = (input: string, init?: RequestInit) => Promise<Response>;

// A read either returns the document, finds the task gone (404), or fails;
// a failed read leaves the last data on screen.
export type Result<T> = { ok: true; value: T } | { ok: false; reason: "gone" | "failed" };

// FETCH_TIMEOUT_MS is how long a read waits for the core before giving up.
// It's shorter than the page's 5-second refresh, so a read the core accepted
// and never answered ends, as a failed read, before the next refresh is due;
// without it the refresh would stay in flight and every later one would join it.
export const FETCH_TIMEOUT_MS = 4000;

async function read<T>(fetchFn: Fetch, path: string, schema: string): Promise<Result<T>> {
  const controller = new AbortController();
  // The read races the fetch, and then the body, against this promise rather
  // than waiting for the fetch to notice the abort, so it ends on time even if
  // a fetch never settles. Promise.race attaches a handler at once, so the
  // rejection is never unhandled.
  const timedOut = new Promise<never>((_, reject) => {
    controller.signal.addEventListener("abort", () => reject(new Error("the core didn't answer in time")), { once: true });
  });
  const timer = setTimeout(() => controller.abort(), FETCH_TIMEOUT_MS);
  try {
    const resp = await Promise.race([
      fetchFn(path, { headers: { Accept: "application/json" }, cache: "no-store", signal: controller.signal }),
      timedOut,
    ]);
    if (resp.status === 404) {
      return { ok: false, reason: "gone" };
    }
    if (!resp.ok) {
      return { ok: false, reason: "failed" };
    }
    const doc: unknown = await Promise.race([resp.json(), timedOut]);
    if (typeof doc !== "object" || doc === null || (doc as { schema?: unknown }).schema !== schema) {
      return { ok: false, reason: "failed" };
    }
    return { ok: true, value: doc as T };
  } catch {
    return { ok: false, reason: "failed" };
  } finally {
    clearTimeout(timer);
  }
}

export function getTasks(fetchFn: Fetch): Promise<Result<TaskList>> {
  return read<TaskList>(fetchFn, "/api/tasks", "bunki.task-list/v1");
}

export function getConversation(fetchFn: Fetch, id: string): Promise<Result<Conversation>> {
  return read<Conversation>(fetchFn, `/api/tasks/${encodeURIComponent(id)}/conversation`, "bunki.conversation/v1");
}
