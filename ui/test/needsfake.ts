// withNeeds answers the page's needs reads for a fake core that doesn't, so
// a test about something else isn't held by the band's wait for every
// tree's first needs answer, and no tree reads as one whose needs can't be
// read. needs gives a session's open needs, none when it isn't given; every
// other request goes to fetchFn.
import type { Fetch } from "../src/api";
import type { Need, Needs } from "../src/types";

const NEEDS_PATH = /^\/api\/tasks\/([^/]+)\/needs$/;

export function withNeeds(fetchFn: Fetch, needs?: (id: string) => Need[] | Partial<Needs> | undefined): Fetch {
  return async (asked, init) => {
    // The Refresh control's own read of the list (changes.test.tsx tests its
    // address) is any other to these fakes.
    const input = asked === "/api/tasks?fresh=1" ? "/api/tasks" : asked;
    const m = NEEDS_PATH.exec(input);
    if (m === null || m[1] === undefined) {
      return fetchFn(input, init);
    }
    const id = decodeURIComponent(m[1]);
    const got = needs?.(id);
    const extra: Partial<Needs> = Array.isArray(got) ? { needs: got } : (got ?? {});
    const doc: Needs = { schema: "bunki.needs/v1", task_id: id, status: "ok", needs: [], unread: false, ...extra };
    return new Response(JSON.stringify(doc), { status: 200 });
  };
}
