import { useEffect, useRef, useState } from "react";
import { getConversation, type Fetch } from "./api";
import type { Conversation as ConversationDoc } from "./types";

// AT_ONCE is how many conversation reads bunki-core takes at once, and SLOW_MS
// how long one goes on alone before the next starts beside it.
const AT_ONCE = 2;
const SLOW_MS = 250;

// orSlow waits for a read, or for SLOW_MS when that's sooner.
async function orSlow(reading: Promise<void>): Promise<void> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  await Promise.race([reading, new Promise<void>((done) => (timer = setTimeout(done, SLOW_MS)))]);
  clearTimeout(timer);
}

// useConversations reads the conversation of each id as it's first asked for,
// and all of them again on each tick, as the open conversation is read, keeping
// the last answer for each and dropping those no longer asked for. An id that
// comes or goes has the others read no sooner. A failed read keeps what was
// read, and one that never had an answer is tried again when the ids change.
//
// The reads go one at a time, those with no answer yet first: bunki-core
// takes two conversation reads at once and answers 503 to the rest, and the
// open conversation's poll may hold the other slot. Only beside one that takes
// longer than SLOW_MS does the next one start, so one that hangs doesn't hold
// back all the others. A tick that comes while the reads are going has every
// id read once more in the same run rather than starting a second one beside it.
export function useConversations(fetchFn: Fetch | undefined, ids: string[], tick: number, onRefused?: () => void): Map<string, ConversationDoc> {
  const [read, setRead] = useState<Map<string, ConversationDoc>>(() => new Map());
  // wantedNow is the ids asked for at the latest draw; an answer for an id
  // no longer asked for is dropped. answered is those of them read at least
  // once, reading those whose read is going, and due those still to be read,
  // the longest due first.
  const wantedNow = useRef<string[]>([]);
  const answered = useRef(new Set<string>());
  const reading = useRef(new Set<string>());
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
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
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
    for (const set of [answered.current, due.current]) {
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
    for (const id of wanted) {
      if (!idsAlone || !before.has(id) || (!answered.current.has(id) && !reading.current.has(id))) {
        due.current.add(id);
      }
    }
    if (busy.current) {
      return;
    }
    busy.current = true;
    const readOne = async (f: Fetch, id: string) => {
      const r = await getConversation(f, id);
      if (!mounted.current || !wantedNow.current.includes(id)) {
        return;
      }
      if (r.ok) {
        answered.current.add(id);
        setRead((prev) => new Map(prev).set(id, r.value));
      } else if (r.reason === "refused") {
        refusedNow.current?.();
      }
    };
    // next takes the id to read now off due: the first with no answer yet, else
    // the first.
    const next = (): string | undefined => {
      const ids = [...due.current];
      const id = ids.find((i) => !answered.current.has(i)) ?? ids[0];
      if (id !== undefined) {
        due.current.delete(id);
      }
      return id;
    };
    void (async () => {
      try {
        while (mounted.current && fetchNow.current !== undefined && due.current.size > 0) {
          const going = new Set<Promise<void>>();
          while (mounted.current && fetchNow.current !== undefined) {
            const id = next();
            if (id === undefined) {
              break;
            }
            reading.current.add(id);
            const one = readOne(fetchNow.current, id).finally(() => {
              reading.current.delete(id);
              going.delete(one);
            });
            going.add(one);
            await (going.size < AT_ONCE ? orSlow(one) : Promise.race(going));
          }
          await Promise.all(going);
        }
      } finally {
        // A throw would otherwise leave busy set, and no later tick would
        // read again.
        busy.current = false;
      }
    })();
  }, [fetchFn, key, tick, onRefused]);
  return read;
}
