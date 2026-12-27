import { withCredential, type Fetch } from "../api";
import type { Line } from "../store";

// What the feed asks of bunki-core and how its answers are read. Everything
// about the two routes is here, so a change to them changes this file alone.
//
// bunki-core doesn't serve them yet. The paths, the 404 and the limit on
// windows are the window store's design's (bunki#300), "the design" below;
// the names in the body and how each refusal is told apart are what this page
// expects, to be settled with the routes.

// Shown is what one window shows, as core/internal/store's Window says it.
// start is the place in the record from which the window holds the open
// conversation, and record the record that place is in; both are left out when
// it holds none.
export interface Shown {
  workspace: string;
  open?: string;
  start?: number;
  record?: string;
}

// ShownWindow is what the interest says of a window: what it shows and, for
// one that doesn't answer, for how many seconds it hasn't.
export interface ShownWindow extends Shown {
  // bunki-core counts on from it: the silence going on is no reason to send it
  // again, and an interest sent for another reason has it as it is then.
  silent?: number;
}

// MAX_WINDOWS is how many windows one interest may name, by the design.
export const MAX_WINDOWS = 20;

const FEED_PATH = "/api/feed";

// INTEREST_TIMEOUT_MS is how long an interest waits for its answer.
const INTEREST_TIMEOUT_MS = 4000;

// Opened is what came of asking for a feed: its lines as they come, a refused
// credential, or anything else that isn't a feed.
export type Opened = { kind: "feed"; lines: AsyncIterable<Line> } | { kind: "refused" } | { kind: "failed" };

// openFeed asks for a feed of what the windows show. Aborting the signal ends
// the feed. arrived is called for whatever arrives on it, a part of a line
// too. The lines end when bunki-core ends the answer, and throw when the
// connection breaks or a line can't be read.
export async function openFeed(
  fetchFn: Fetch,
  credential: string,
  windows: readonly ShownWindow[],
  signal: AbortSignal,
  arrived: () => void,
): Promise<Opened> {
  try {
    const resp = await ask(fetchFn, credential, "POST", FEED_PATH, windows, signal);
    if (await credentialRefused(resp)) {
      return { kind: "refused" };
    }
    if (!resp.ok || resp.body === null) {
      return { kind: "failed" };
    }
    return { kind: "feed", lines: readLines(resp.body, arrived) };
  } catch {
    return { kind: "failed" };
  }
}

// Told is what came of an interest. ended: the feed is no longer there.
// unusable: bunki-core won't take this interest, so sending it again is no
// use. failed: it may take it another time.
export type Told = "taken" | "ended" | "refused" | "unusable" | "failed";

// tellInterest replaces what a feed's windows show.
export async function tellInterest(
  fetchFn: Fetch,
  credential: string,
  feed: string,
  windows: readonly ShownWindow[],
  signal: AbortSignal,
): Promise<Told> {
  try {
    const path = `${FEED_PATH}/${encodeURIComponent(feed)}/interest`;
    const within = AbortSignal.any([signal, AbortSignal.timeout(INTEREST_TIMEOUT_MS)]);
    const resp = await ask(fetchFn, credential, "PUT", path, windows, within);
    if (await credentialRefused(resp)) {
      return "refused";
    }
    if (resp.status === 404) {
      return "ended";
    }
    if (resp.ok) {
      return "taken";
    }
    return resp.status < 500 ? "unusable" : "failed";
  } catch {
    return "failed";
  }
}

function ask(
  fetchFn: Fetch,
  credential: string,
  method: string,
  path: string,
  windows: readonly ShownWindow[],
  signal: AbortSignal,
): Promise<Response> {
  return withCredential(fetchFn, credential)(path, {
    method,
    headers: { Accept: "application/json", "Content-Type": "application/json" },
    body: JSON.stringify({ windows }),
    cache: "no-store",
    signal,
  });
}

async function credentialRefused(resp: Response): Promise<boolean> {
  if (resp.status !== 403) {
    return false;
  }
  const doc = (await resp.json()) as { reason?: unknown } | null;
  return doc?.reason === "credential-refused";
}

// readLines gives each line of a feed's answer as it ends.
async function* readLines(body: ReadableStream<Uint8Array>, arrived: () => void): AsyncGenerator<Line> {
  const reader = body.getReader();
  const decoder = new TextDecoder();
  // parts are the pieces of a line that hasn't ended yet.
  let parts: string[] = [];
  for (;;) {
    const { done, value } = await reader.read();
    if (done) {
      return;
    }
    arrived();
    const [end = "", ...lines] = decoder.decode(value, { stream: true }).split("\n");
    parts.push(end);
    for (const next of lines) {
      const line = parts.join("");
      parts = [next];
      if (line !== "") {
        yield JSON.parse(line) as Line;
      }
    }
  }
}
