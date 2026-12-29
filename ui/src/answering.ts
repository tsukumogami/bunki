import { useCallback, useEffect, useRef } from "react";
import { getLook, LOOKS_AT_ONCE, pressAnswer } from "./answerPress";
import { settledBy } from "./answerWords";
import { getNeeds, type Fetch } from "./api";
import type { AskStates } from "./askStates";
import type { BandTree } from "./lineage";
import type { Need, Needs, ShownText } from "./types";

// Answering looks at questions and sends answers to them. What comes of either
// is in the asks' states.
export interface Answering {
  // see is given the questions that are drawn, and looks at the new ones.
  see: (trees: readonly BandTree[]) => void;
  // send sends the answer key to a question that top's tree lists.
  send: (top: string, identity: string, key: string, label: ShownText) => void;
}

interface Options {
  fetchFn?: Fetch | undefined;
  lost: boolean;
  // root is the window's workspace, as the asks' states have it.
  root?: string | null | undefined;
  onRefused?: (() => void) | undefined;
  // onAnswered is told that something came of a press, so the list is read again.
  onAnswered?: (() => void) | undefined;
}

// REREAD_MS is how long after a read that told nothing the question is read again.
export const REREAD_MS = 5000;

// hasKeys says whether a question has an answer that can be sent at all.
export function hasKeys(need: Need): boolean {
  return need.choices.some((c) => c.key !== undefined) || need.content?.options?.some((o) => o.key !== undefined) === true;
}

// standing says how a question stands in a needs document: open, for the person to
// answer; gone, when the document is whole and lacks it, or names it as settled or as
// waiting on somebody else; or unknown. Gone never says that it was answered.
function standing(doc: Needs, identity: string): "open" | "gone" | "unknown" {
  if (doc.status !== "ok" || !Array.isArray(doc.needs)) {
    return "unknown";
  }
  if (doc.settled?.includes(identity) === true || doc.elsewhere?.some((q) => q.identity === identity) === true) {
    return "gone";
  }
  return doc.needs.some((n) => n.identity === identity) ? "open" : doc.unread === true ? "unknown" : "gone";
}

// useAnswering keeps the looks and the presses under way. App calls it, not the
// screen, so an answer that's being sent while the person goes elsewhere still
// has its result in the ask's state when they come back.
//
// Each question is looked at once for as long as the window is open, two at a
// time, so the looks never take up the browser's connections. Only one that got
// no word from bunki-core while the connection was lost is looked at again.
export function useAnswering(states: AskStates, options: Options): Answering {
  const latest = useRef({ states, ...options });
  latest.current = { states, ...options };
  const looks = useRef({ running: 0, queue: [] as { top: string; identity: string }[], asked: new Set<string>(), unanswered: new Set<string>(), root: options.root });
  const sending = useRef(new Set<string>());
  const { lost } = options;

  const pump = useCallback(() => {
    const l = looks.current;
    while (l.running < LOOKS_AT_ONCE) {
      const next = l.queue.shift();
      const { fetchFn, states: now } = latest.current;
      if (next === undefined || fetchFn === undefined) {
        return;
      }
      l.running++;
      void getLook(fetchFn, next.top, next.identity).then((look) => {
        l.running--;
        if (look === "none") {
          l.unanswered.add(next.identity);
        }
        if (look === "credential") {
          latest.current.onRefused?.();
        }
        now.change(next.identity, { look: look === "yes" ? "yes" : "no" });
        pump();
      });
    }
  }, []);

  const see = useCallback(
    (trees: readonly BandTree[]) => {
      const l = looks.current;
      if (latest.current.lost || latest.current.fetchFn === undefined) {
        return;
      }
      if (l.root !== latest.current.root) {
        // The states of another workspace's asks are gone, and their looks with them.
        l.root = latest.current.root;
        l.queue = [];
        l.asked.clear();
        l.unanswered.clear();
      }
      for (const tree of trees) {
        for (const item of tree.items) {
          if (item.kind === "need" && item.gone !== true && !l.asked.has(item.need.identity) && hasKeys(item.need)) {
            l.asked.add(item.need.identity);
            l.queue.push({ top: tree.top.task.id, identity: item.need.identity });
          }
        }
      }
      pump();
    },
    [pump],
  );

  useEffect(() => {
    if (lost) {
      return () => {
        const l = looks.current;
        for (const identity of l.unanswered) {
          l.asked.delete(identity);
        }
        l.unanswered.clear();
      };
    }
    return undefined;
  }, [lost]);

  // reread reads a question again after a press of which nothing is known, until a
  // read says whether it's still open. One that isn't leaves the list by itself. The
  // list's own reads can't tell: one that finds nothing new changes nothing.
  const timers = useRef(new Set<ReturnType<typeof setTimeout>>());
  useEffect(() => {
    const all = timers.current;
    return () => all.forEach((t) => clearTimeout(t));
  }, []);
  const reread = useCallback(async (top: string, identity: string): Promise<void> => {
    const again = () => {
      const timer = setTimeout(() => {
        timers.current.delete(timer);
        void reread(top, identity);
      }, REREAD_MS);
      timers.current.add(timer);
    };
    const { fetchFn, lost: isLost } = latest.current;
    if (fetchFn === undefined) {
      return;
    }
    const r = isLost ? undefined : await getNeeds(fetchFn, top);
    const { answer } = latest.current.states.of(identity);
    if (answer?.step === "sending") {
      // The read was quicker than the draw of what came of the press.
      again();
    } else if (answer?.step === "done" && answer.pressed.result === "not_known") {
      const stands = r?.ok === true ? standing(r.value, identity) : "unknown";
      if (stands === "open") {
        latest.current.states.change(identity, { answer: { ...answer, reread: true } });
      } else if (stands === "unknown") {
        again();
      }
    }
  }, []);

  const send = useCallback((top: string, identity: string, key: string, label: ShownText) => {
    const { fetchFn, states: now, lost: isLost } = latest.current;
    if (fetchFn === undefined || isLost || sending.current.has(identity)) {
      return;
    }
    sending.current.add(identity);
    now.change(identity, { answer: { step: "sending", key, label } });
    void pressAnswer(fetchFn, top, identity, key).then((pressed) => {
      sending.current.delete(identity);
      if (pressed.result === "credential") {
        now.change(identity, { answer: undefined });
        latest.current.onRefused?.();
        return;
      }
      now.change(identity, { answer: { step: "done", key, label, pressed }, copied: undefined, ...(settledBy(pressed) ? { settled: true } : {}) });
      latest.current.onAnswered?.();
      if (pressed.result === "not_known") {
        void reread(top, identity);
      }
    });
  }, [reread]);

  return { see, send };
}
