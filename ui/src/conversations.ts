import { useEffect, useRef, useState } from "react";
import { getConversation, type Fetch } from "./api";
import type { Conversation as ConversationDoc } from "./types";

// useConversations reads the conversation of each id as it's first asked for,
// and all of them again on each tick, as the open conversation is read, keeping
// the last answer for each and dropping those no longer asked for. An id that
// comes or goes has the others read no sooner. A failed read keeps what was
// read, and one that never had an answer is tried again when the ids change.
//
// The reads go one at a time, those never tried yet first: bunki-core takes
// two conversation reads at once and answers 503 to the rest, and the open
// conversation's poll, or that of the session opened from here, needs the other
// slot. After those the longest due goes next, so one that keeps failing doesn't
// hold back the others. A tick that comes while the reads are going has every id
// read once more in the same run rather than starting a second one beside it.
export function useConversations(fetchFn: Fetch | undefined, ids: string[], tick: number, onRefused?: () => void): Map<string, ConversationDoc> {
  const [read, setRead] = useState<Map<string, ConversationDoc>>(() => new Map());
  // wantedNow is the ids asked for at the latest draw; an answer for an id
  // no longer asked for is dropped. answered is those of them read at least
  // once, tried those whose read was started at least once, reading the one
  // whose read is going, and due those still to be read, the longest due first.
  const wantedNow = useRef<string[]>([]);
  const answered = useRef(new Set<string>());
  const tried = useRef(new Set<string>());
  const reading = useRef<string | undefined>(undefined);
  const due = useRef(new Set<string>());
  // askedBy is what the last effect ran for, to tell a change of ids alone.
  const askedBy = useRef<unknown[]>([]);
  // fetchNow and refusedNow are the latest draw's, so a run of reads stops
  // when the list read is lost and tells the latest handler of a refusal.
  // Both stay in the effect's dependencies: a new fetchFn or handler is a
  // reason to read again, as before the reads went one at a time.
  const fetchNow = useRef<Fetch | undefined>(undefined);
  const refusedNow = useRef<(() => void) | undefined>(undefined);
  const busy = useRef(false);
  // left ends the read when the view goes, so it gives up its place in
  // bunki-core.
  const left = useRef(new AbortController());
  useEffect(() => {
    const leaving = new AbortController();
    left.current = leaving;
    return () => {
      leaving.abort();
      // A view that's drawn again at once asks for it anew.
      reading.current = undefined;
    };
  }, []);
  const key = ids.join("\n");
  useEffect(() => {
    const wanted = key === "" ? [] : key.split("\n");
    const before = new Set(wantedNow.current);
    const by = [fetchFn, tick, onRefused];
    const idsAlone = by.every((v, i) => v === askedBy.current[i]);
    askedBy.current = by;
    wantedNow.current = wanted;
    fetchNow.current = fetchFn;
    refusedNow.current = onRefused;
    for (const set of [answered.current, tried.current, due.current]) {
      for (const id of set) {
        if (!wanted.includes(id)) {
          set.delete(id);
        }
      }
    }
    setRead((prev) => {
      const kept = new Map([...prev].filter(([id]) => wanted.includes(id)));
      return kept.size === prev.size ? prev : kept;
    });
    if (fetchFn === undefined) {
      return;
    }
    const unansweredFirst = [...wanted.filter((id) => !answered.current.has(id)), ...wanted.filter((id) => answered.current.has(id))];
    for (const id of unansweredFirst) {
      if (!idsAlone || !before.has(id) || (!answered.current.has(id) && reading.current !== id)) {
        due.current.add(id);
      }
    }
    if (busy.current) {
      return;
    }
    busy.current = true;
    const readOne = async (f: Fetch, id: string) => {
      const r = await getConversation(f, id, {}, left.current.signal);
      if (left.current.signal.aborted || !wantedNow.current.includes(id)) {
        return;
      }
      if (r.ok) {
        answered.current.add(id);
        setRead((prev) => new Map(prev).set(id, r.value));
      } else if (r.reason === "refused") {
        refusedNow.current?.();
      }
    };
    // next takes the id to read now off due: the first never tried, else the
    // longest due.
    const next = (): string | undefined => {
      const ids = [...due.current];
      const id = ids.find((i) => !tried.current.has(i)) ?? ids[0];
      if (id !== undefined) {
        due.current.delete(id);
      }
      return id;
    };
    void (async () => {
      try {
        while (!left.current.signal.aborted && fetchNow.current !== undefined) {
          const id = next();
          if (id === undefined) {
            break;
          }
          tried.current.add(id);
          reading.current = id;
          await readOne(fetchNow.current, id);
          reading.current = undefined;
        }
      } finally {
        // A throw would otherwise leave busy set, and no later tick would
        // read again.
        busy.current = false;
        reading.current = undefined;
      }
    })();
  }, [fetchFn, key, tick, onRefused]);
  return read;
}
