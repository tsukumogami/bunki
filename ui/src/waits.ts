import { useEffect, useRef, useState } from "react";
import { getWait, type Fetch, type WaitResult } from "./api";
import { KeyedPoller, realClock, type Clock } from "./poller";
import type { TaskEntry, WaitDoc, WaitItem } from "./types";

// WAIT_CYCLE_MS is how often each stopped session's wait is read.
export const WAIT_CYCLE_MS = 5000;
// WAIT_IN_FLIGHT is how many wait reads the window has in flight at once,
// the number of wait slots bunki-core has.
export const WAIT_IN_FLIGHT = 4;
// WAIT_RETRY_MS is how long after a busy answer (503) a read is asked again,
// once, within its cycle.
export const WAIT_RETRY_MS = 1000;

// WaitRead is the page's last wait answer for a session: the document the
// core gave, or failed when the read got none.
export type WaitRead = { state: "read"; doc: WaitDoc } | { state: "failed" };

// WaitsBySession holds each stopped session's latest wait read, by its id.
// A session it doesn't hold hasn't had an answer yet.
export type WaitsBySession = ReadonlyMap<string, WaitRead>;

// waitRead is what a read's result says of a session's wait.
export function waitRead(_id: string, r: WaitResult): WaitRead {
  return r.ok ? { state: "read", doc: r.value } : { state: "failed" };
}

// stopped says a session is one whose wait is read: marked Your turn or
// Waiting, as bunki-core reads only those.
export function stopped(t: TaskEntry): boolean {
  return t.mark === "your_turn" || t.mark === "waiting";
}

// SessionWait is what the rail draws for a session's wait: its kind, and the
// line under its name, when it has one.
export type SessionWait = { kind: "none" } | { kind: "other"; line: string };

const NONE: SessionWait = { kind: "none" };

// lead is the first item of a wait that isn't met.
function lead(items: readonly WaitItem[]): WaitItem | undefined {
  return items.find((i) => i.met !== true);
}

// sessionWait is what a session's wait read says for the rail. A session
// that isn't stopped has none, whatever answer the page still holds. A
// stopped one whose answer is ok, armed, with a wait in effect led by a
// checks item, waits on those checks.
export function sessionWait(t: TaskEntry, read: WaitRead | undefined): SessionWait {
  if (!stopped(t) || read === undefined || read.state !== "read") {
    return NONE;
  }
  const doc = read.doc;
  if (doc.status !== "ok" || doc.armed !== true || doc.wait === null || doc.wait === undefined || doc.wait.ended_at !== null) {
    return NONE;
  }
  const first = lead(doc.wait.items);
  if (first?.kind === "checks" && first.checks !== undefined && first.checks.length > 0) {
    return { kind: "other", line: `Waiting on checks: ${first.checks.join(", ")}` };
  }
  return NONE;
}

// waitLines gives the line of each listed session that has one, by id.
export function waitLines(tasks: readonly TaskEntry[], waits: WaitsBySession): ReadonlyMap<string, string> {
  const lines = new Map<string, string>();
  for (const t of tasks) {
    const w = sessionWait(t, waits.get(t.id));
    if (w.kind !== "none") {
      lines.set(t.id, w.line);
    }
  }
  return lines;
}

// WaitPoller reads each stopped session's wait once a cycle, at most
// WAIT_IN_FLIGHT at a time, and asks a busy answer again once after
// WAIT_RETRY_MS within the cycle.
export class WaitPoller extends KeyedPoller<WaitResult, WaitRead> {
  constructor(read: (id: string) => Promise<WaitResult>, onChange: (answers: WaitsBySession) => void, onRefused: () => void = () => {}, clock: Clock = realClock) {
    super(
      {
        cycleMs: WAIT_CYCLE_MS,
        inFlight: WAIT_IN_FLIGHT,
        retryMs: WAIT_RETRY_MS,
        read,
        thrown: { ok: false, reason: "failed" },
        busy: (r) => !r.ok && r.reason === "busy",
        refused: (r) => !r.ok && r.reason === "refused",
        answer: waitRead,
        failed: { state: "failed" },
      },
      onChange,
      onRefused,
      clock,
    );
  }
}

// useWaits keeps a WaitPoller running while the view is mounted, reading
// the waits of the sessions named, and gives the answers it holds. It reads
// with the fetchFn of the latest draw.
export function useWaits(fetchFn: Fetch, ids: string[], onRefused?: () => void): WaitsBySession {
  const [answers, setAnswers] = useState<WaitsBySession>(() => new Map());
  const latest = useRef({ fetchFn, onRefused });
  latest.current = { fetchFn, onRefused };
  const poller = useRef<WaitPoller | null>(null);
  const key = ids.join("\n");

  useEffect(() => {
    const p = new WaitPoller(
      (id) => getWait(latest.current.fetchFn, id),
      setAnswers,
      () => latest.current.onRefused?.(),
    );
    poller.current = p;
    p.start();
    return () => {
      p.stop();
      poller.current = null;
    };
  }, []);

  useEffect(() => {
    poller.current?.setKeys(key === "" ? [] : key.split("\n"));
  }, [key]);

  return answers;
}
