import { useEffect, useRef, useState } from "react";
import { getConversation, type Fetch } from "./api";
import type { Conversation as ConversationDoc } from "./types";

// useConversations reads the conversation of each id when the ids change
// and again on each tick, as the open conversation is read, keeping the
// last answer for each and dropping those no longer asked for. A failed
// read keeps what was read.
//
// The reads go one at a time, those with no answer yet first: bunki-core
// takes two conversation reads at once and answers 503 to the rest, and the
// open conversation's poll, or that of the session opened from here, needs the
// other slot. A tick that comes while the reads are going makes one
// more pass once they end rather than starting a second run beside them.
export function useConversations(fetchFn: Fetch | undefined, ids: string[], tick: number, onRefused?: () => void): Map<string, ConversationDoc> {
  const [read, setRead] = useState<Map<string, ConversationDoc>>(() => new Map());
  // wantedNow is the ids asked for at the latest draw; an answer for an id
  // no longer asked for is dropped. answered is those of them read at least
  // once.
  const wantedNow = useRef<string[]>([]);
  const answered = useRef(new Set<string>());
  // fetchNow and refusedNow are the latest draw's, so a run of reads stops
  // when the list read is lost and tells the latest handler of a refusal.
  // Both stay in the effect's dependencies: a new fetchFn or handler is a
  // reason to read again, as before the reads went one at a time.
  const fetchNow = useRef<Fetch | undefined>(undefined);
  const refusedNow = useRef<(() => void) | undefined>(undefined);
  const busy = useRef(false);
  const again = useRef(false);
  // left ends the read when the view goes, so it gives up its place in
  // bunki-core.
  const left = useRef(new AbortController());
  useEffect(() => {
    const leaving = new AbortController();
    left.current = leaving;
    return () => leaving.abort();
  }, []);
  const key = ids.join("\n");
  useEffect(() => {
    const wanted = key === "" ? [] : key.split("\n");
    wantedNow.current = wanted;
    fetchNow.current = fetchFn;
    refusedNow.current = onRefused;
    for (const id of answered.current) {
      if (!wanted.includes(id)) {
        answered.current.delete(id);
      }
    }
    setRead((prev) => {
      const kept = new Map([...prev].filter(([id]) => wanted.includes(id)));
      return kept.size === prev.size ? prev : kept;
    });
    if (fetchFn === undefined) {
      return;
    }
    if (busy.current) {
      again.current = true;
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
    void (async () => {
      try {
        do {
          again.current = false;
          const now = wantedNow.current;
          const order = [...now.filter((id) => !answered.current.has(id)), ...now.filter((id) => answered.current.has(id))];
          for (const id of order) {
            const f = fetchNow.current;
            if (left.current.signal.aborted || f === undefined) {
              break;
            }
            if (!wantedNow.current.includes(id)) {
              continue;
            }
            await readOne(f, id);
          }
        } while (again.current && !left.current.signal.aborted && fetchNow.current !== undefined);
      } finally {
        // A throw would otherwise leave busy set, and no later tick would
        // read again.
        busy.current = false;
      }
    })();
  }, [fetchFn, key, tick, onRefused]);
  return read;
}
