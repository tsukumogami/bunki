import { useEffect, useRef, useState } from "react";
import { getNeeds, type Fetch, type NeedsResult } from "./api";
import type { NeedsByTop, TreeRead } from "./lineage";
import { KeyedPoller, realClock, type Clock } from "./poller";
import type { Need, NeedChoice, NeedKind } from "./types";

// NEEDS_CYCLE_MS is how often each top session's needs are read.
export const NEEDS_CYCLE_MS = 5000;
// NEEDS_IN_FLIGHT is how many needs reads the window has in flight at once,
// the number of needs slots bunki-core has.
export const NEEDS_IN_FLIGHT = 2;
// NEEDS_RETRY_MS is how long after a busy answer (503) a read is asked again,
// once, within its cycle.
export const NEEDS_RETRY_MS = 1000;

export type { Clock } from "./poller";

// NeedsPoller reads each top session's needs once a cycle, at most
// NEEDS_IN_FLIGHT at a time, as a KeyedPoller keyed by top session id. A
// busy answer is asked again once after NEEDS_RETRY_MS within the cycle. A
// top session keeps its last answer while its next read is in flight; one
// whose cycle ends unanswered loses it and reads failed, so an earlier
// answer never stands in for a read that didn't come. onChange gets every
// answer held, by top session id, each time one changes.
export class NeedsPoller extends KeyedPoller<NeedsResult, TreeRead> {
  constructor(
    read: (id: string) => Promise<NeedsResult>,
    onChange: (answers: NeedsByTop) => void,
    onRefused: () => void = () => {},
    clock: Clock = realClock,
  ) {
    super(
      {
        cycleMs: NEEDS_CYCLE_MS,
        inFlight: NEEDS_IN_FLIGHT,
        retryMs: NEEDS_RETRY_MS,
        read,
        thrown: { ok: false, reason: "failed" },
        busy: (r) => !r.ok && r.reason === "busy",
        refused: (r) => !r.ok && r.reason === "refused",
        answer: treeRead,
        failed: { state: "failed" },
      },
      onChange,
      onRefused,
      clock,
    );
  }

  // setTops names the top sessions to read. One no longer named loses its
  // answer; a new one is asked at once, within the current cycle.
  setTops(ids: readonly string[]): void {
    this.setKeys(ids);
  }
}

// treeRead is what a read's result says of a tree: ok with its needs, a
// koto too old to read it whole, or failed for anything else, a needs
// document for another session included.
export function treeRead(id: string, r: NeedsResult): TreeRead {
  if (!r.ok || r.value.task_id !== id) {
    return { state: "failed" };
  }
  switch (r.value.status) {
    case "ok":
      return Array.isArray(r.value.needs)
        ? { state: "ok", needs: r.value.needs.flatMap(need), unread: r.value.unread === true, familyUnread: r.value.family_unread === true }
        : { state: "failed" };
    case "update_koto":
      return { state: "update_koto" };
    default:
      return { state: "failed" };
  }
}

const KINDS: readonly NeedKind[] = ["ask", "action", "check", "review"];

// need keeps an entry of a needs document that is a need, so a document with
// anything else in its list can't break a draw. A kind the page doesn't know
// reads ask, as bunki-core reads a missing one.
function need(v: unknown): Need[] {
  if (typeof v !== "object" || v === null) {
    return [];
  }
  const n = v as Record<string, unknown>;
  const raiser = n.raised_by as Record<string, unknown> | null | undefined;
  if (
    typeof n.identity !== "string" ||
    typeof n.text !== "string" ||
    typeof n.age_seconds !== "number" ||
    !Number.isFinite(n.age_seconds) ||
    typeof raiser !== "object" ||
    raiser === null ||
    typeof raiser.name !== "string"
  ) {
    return [];
  }
  const out: Need = {
    identity: n.identity,
    need_kind: KINDS.includes(n.need_kind as NeedKind) ? (n.need_kind as NeedKind) : "ask",
    text: n.text,
    shortened: n.shortened === true,
    // A core older than notify_text gives none; the notification then
    // carries the kind word alone.
    notify_text: typeof n.notify_text === "string" ? n.notify_text : "",
    choices: Array.isArray(n.choices) ? n.choices.flatMap(choice) : [],
    age_seconds: n.age_seconds,
    raised_by: typeof raiser.task_id === "string" ? { name: raiser.name, task_id: raiser.task_id } : { name: raiser.name },
  };
  if (typeof n.full_text === "string") {
    out.full_text = n.full_text;
  }
  return [out];
}

function choice(v: unknown): NeedChoice[] {
  if (typeof v !== "object" || v === null) {
    return [];
  }
  const c = v as Record<string, unknown>;
  if (typeof c.label !== "string" || typeof c.meaning !== "string") {
    return [];
  }
  const out: NeedChoice = { label: c.label, label_shortened: c.label_shortened === true, meaning: c.meaning, meaning_shortened: c.meaning_shortened === true };
  if (typeof c.label_full_text === "string") {
    out.label_full_text = c.label_full_text;
  }
  if (typeof c.meaning_full_text === "string") {
    out.meaning_full_text = c.meaning_full_text;
  }
  return [out];
}

// useNeeds keeps a NeedsPoller running while the view is mounted, reading
// the needs of tops, and gives the answers it holds. It reads with the
// fetchFn of the latest draw.
export function useNeeds(fetchFn: Fetch, tops: string[], onRefused?: () => void): NeedsByTop {
  const [answers, setAnswers] = useState<NeedsByTop>(() => new Map());
  const latest = useRef({ fetchFn, onRefused });
  latest.current = { fetchFn, onRefused };
  const poller = useRef<NeedsPoller | null>(null);
  const key = tops.join("\n");

  useEffect(() => {
    const p = new NeedsPoller(
      (id) => getNeeds(latest.current.fetchFn, id),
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
    poller.current?.setTops(key === "" ? [] : key.split("\n"));
  }, [key]);

  return answers;
}
