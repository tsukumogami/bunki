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
  // left is called as the person leaves the Waiting screen: a look that got no word
  // isn't made again while they're away, but at once when they come back.
  left: () => void;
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

// LOOK_AGAIN_MS is how long after a look that got no word the question is looked at
// again. A look gets none mostly because koto is slow, so each further pause is twice as
// long as the one before, up to LOOK_AGAIN_MOST_MS.
export const LOOK_AGAIN_MS = 10_000;
export const LOOK_AGAIN_MOST_MS = 120_000;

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
// Each question is looked at once for as long as the window shows its workspace, two
// at a time, so the looks never take up the browser's connections. Only one that got
// no word from bunki-core is looked at again: after a pause while the person stays on the
// screen, or once they or the connection come back. Until then nothing says that it can't
// be answered here.
export function useAnswering(states: AskStates, options: Options): Answering {
  const latest = useRef({ states, ...options });
  latest.current = { states, ...options };
  const looks = useRef({ running: 0, queue: [] as { top: string; identity: string }[], underway: new Set<string>(), asked: new Set<string>(), unanswered: new Map<string, ReturnType<typeof setTimeout> | undefined>(), tries: new Map<string, number>(), root: options.root });
  const sending = useRef(new Set<string>());
  const { lost } = options;
  // listed has each question on the screen and the top session that lists it now, which may
  // not be the one a look or a press went through. over says that the page has gone, so
  // nothing is looked at or read again.
  const listed = useRef(new Map<string, string>());
  const over = useRef(false);

  // pump starts the looks that wait, but none for a question that has one under way: a
  // workspace that was left and shown again may ask for a second. unanswered has each question
  // whose look got no word, with the timer to its next look when there's one to come.
  const pump = useCallback(() => {
    const l = looks.current;
    // again looks at a question once more after its pause, unless it left the list or the
    // connection is lost by then. Back in the list it's new to see, and left covers a
    // connection that comes back.
    const again = (identity: string) => {
      const tries = l.tries.get(identity) ?? 0;
      l.tries.set(identity, tries + 1);
      return setTimeout(() => {
        if (latest.current.lost) {
          return;
        }
        l.unanswered.delete(identity);
        const top = listed.current.get(identity);
        if (top === undefined) {
          l.asked.delete(identity);
          l.tries.delete(identity);
          return;
        }
        l.queue.push({ top, identity });
        pump();
      }, Math.min(LOOK_AGAIN_MS * 2 ** tries, LOOK_AGAIN_MOST_MS));
    };
    while (l.running < LOOKS_AT_ONCE) {
      const at = l.queue.findIndex((q) => !l.underway.has(q.identity));
      const next = at < 0 ? undefined : l.queue[at];
      const { fetchFn, states: now } = latest.current;
      if (next === undefined || fetchFn === undefined) {
        return;
      }
      l.queue.splice(at, 1);
      l.running++;
      l.underway.add(next.identity);
      void getLook(fetchFn, next.top, next.identity).then((look) => {
        l.running--;
        l.underway.delete(next.identity);
        // One that the window no longer asks for, or asks for once more, has no next look
        // of its own.
        const current = !over.current && l.asked.has(next.identity) && !l.queue.some((q) => q.identity === next.identity);
        if (look === "yes" || look === "no") {
          now.change(next.identity, { look });
        } else if (current && listed.current.has(next.identity)) {
          l.unanswered.set(next.identity, look === "none" ? again(next.identity) : undefined);
        } else if (current) {
          // The person left the screen meanwhile, or the question left the list.
          l.asked.delete(next.identity);
        }
        if (look === "credential") {
          latest.current.onRefused?.();
        }
        pump();
      });
    }
  }, []);

  // reread reads a question again after a press of which nothing is known, until a
  // read says whether it's still open. One that isn't leaves the list by itself, and is
  // read again if it comes back (see). Until the list lacks it too the reading goes on,
  // since it may be back before the list notices. The list's own reads can't tell: one that
  // finds nothing new changes nothing. reading are those with a read under way or to come.
  const reading = useRef(new Set<string>());
  const timers = useRef(new Set<ReturnType<typeof setTimeout>>());
  useEffect(() => {
    const all = timers.current;
    const { unanswered } = looks.current;
    over.current = false;
    return () => {
      over.current = true;
      [...all, ...unanswered.values()].forEach((t) => clearTimeout(t));
    };
  }, []);
  const reread = useCallback(async (through: string, identity: string): Promise<void> => {
    const top = listed.current.get(identity) ?? through;
    reading.current.add(identity);
    const again = () => {
      if (over.current) {
        return;
      }
      reading.current.add(identity);
      const timer = setTimeout(() => {
        timers.current.delete(timer);
        void reread(top, identity);
      }, REREAD_MS);
      timers.current.add(timer);
    };
    const { fetchFn, lost: isLost } = latest.current;
    if (fetchFn === undefined) {
      reading.current.delete(identity);
      return;
    }
    const r = isLost ? undefined : await getNeeds(fetchFn, top);
    reading.current.delete(identity);
    const { answer } = latest.current.states.of(identity);
    if (answer?.step === "sending") {
      // The read was quicker than the draw of what came of the press.
      again();
    } else if (answer?.step === "done" && answer.pressed.result === "not_known") {
      const stands = r?.ok === true ? standing(r.value, identity) : r?.reason === "gone" ? "gone" : "unknown";
      if (stands === "open") {
        latest.current.states.change(identity, { answer: { ...answer, reread: true } });
      } else if (stands === "unknown" || listed.current.has(identity)) {
        again();
      }
    }
  }, []);

  // The looks of a workspace go as the window leaves it, as the asks' states do but for
  // the answers, whether or not the Waiting screen is open.
  const anew = useCallback((now: string | null | undefined) => {
    const l = looks.current;
    if (l.root !== now) {
      l.root = now;
      l.queue = [];
      l.asked.clear();
      l.unanswered.forEach((t) => clearTimeout(t));
      l.unanswered.clear();
      l.tries.clear();
    }
  }, []);
  const { root } = options;
  useEffect(() => anew(root), [anew, root]);

  const see = useCallback(
    (trees: readonly BandTree[]) => {
      const l = looks.current;
      if (latest.current.lost || latest.current.fetchFn === undefined) {
        return;
      }
      // The screen's effects run before App's, so the workspace may be new here first.
      anew(latest.current.root);
      listed.current = new Map(trees.flatMap((tree) => tree.items.flatMap((i): [string, string][] => (i.kind === "need" && i.gone !== true ? [[i.need.identity, tree.top.task.id]] : []))));
      for (const tree of trees) {
        for (const item of tree.items) {
          if (item.kind !== "need" || item.gone === true) {
            continue;
          }
          const { identity } = item.need;
          const { answer } = latest.current.states.of(identity);
          if (answer?.step === "done" && answer.pressed.result === "not_known" && answer.reread !== true && !reading.current.has(identity)) {
            void reread(tree.top.task.id, identity);
          }
          if (!l.asked.has(identity) && hasKeys(item.need)) {
            l.asked.add(identity);
            l.queue.push({ top: tree.top.task.id, identity });
          }
        }
      }
      pump();
    },
    [anew, pump, reread],
  );

  const left = useCallback(() => {
    const l = looks.current;
    listed.current = new Map();
    for (const [identity, timer] of l.unanswered) {
      clearTimeout(timer);
      l.asked.delete(identity);
    }
    l.unanswered.clear();
    l.tries.clear();
  }, []);
  useEffect(() => (lost ? left : undefined), [lost, left]);

  const send = useCallback((top: string, identity: string, key: string, label: ShownText) => {
    const { fetchFn, states: now, lost: isLost } = latest.current;
    if (fetchFn === undefined || isLost || sending.current.has(identity)) {
      return;
    }
    sending.current.add(identity);
    // now stays with the workspace the answer was sent in, and so does what comes of it.
    const { asked, before } = now.of(identity).answer ?? {};
    now.change(identity, { answer: { step: "sending", key, label } });
    void pressAnswer(fetchFn, top, identity, key).then((pressed) => {
      sending.current.delete(identity);
      if (pressed.result === "credential") {
        now.change(identity, { answer: before });
        latest.current.onRefused?.();
        return;
      }
      // An earlier answer that may be recorded still may be, unless this one settled it.
      const stands = settledBy(pressed) ? undefined : before;
      now.change(identity, { answer: { step: "done", key, label, asked, before: stands, pressed }, copied: undefined, ...(settledBy(pressed) ? { settled: true } : {}) });
      latest.current.onAnswered?.();
      if (pressed.result === "not_known") {
        void reread(top, identity);
      }
    });
  }, [reread]);

  return { see, left, send };
}
