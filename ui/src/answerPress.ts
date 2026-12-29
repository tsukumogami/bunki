import { needsPath, refusalReason, type Fetch } from "./api";
import { shownText } from "./needContent";
import type { ShownText } from "./types";

// Answering a question from the window: the look that says whether it can be, and
// the press that sends the answer. docs/notes/core-koto-reads.md has what
// bunki-core says and when.

// LOOK_TIMEOUT_MS is how long the page waits for a look. bunki-core runs koto
// for two at a time, and the page asks for no more than LOOKS_AT_ONCE.
export const LOOK_TIMEOUT_MS = 100_000;
export const LOOKS_AT_ONCE = 2;

// PRESS_TIMEOUT_MS is how long the page waits for what came of an answer:
// bunki-core's own limits for koto add up to 88 seconds, and niwa's listing before them
// can take 10 more.
export const PRESS_TIMEOUT_MS = 100_000;

// Look is what a look came to: yes and no are bunki-core's, and none is no word
// from it at all.
export type Look = "yes" | "no" | "none" | "credential";

// Pressed is what came of a press. The first four results are bunki-core's own;
// not_known is also a press it never told the page the end of. Its reason is
// kept as it is, a later bunki-core's included. "not_sent" is a press that
// bunki-core turned down before sending anything, and why; pressing is another
// press for the question that was still running. "credential" means it didn't take
// the page's credential.
export type Pressed =
  | {
      result: "recorded" | "not_recorded" | "answered" | "not_known";
      reason?: string;
      tryAgain?: boolean;
      answer?: ShownText;
      machine?: string;
      command?: string;
      notUploaded?: boolean;
      uploadUnknown?: boolean;
    }
  | { result: "not_sent"; why: "gone" | "pressing" | "turned_down" }
  | { result: "credential" };

// answerPath is where a question is looked at and answered. top is the session
// whose tree lists it, and identity koto's name for it: the asking session,
// a slash, and the question's own name.
export function answerPath(top: string, identity: string): string {
  const slash = identity.indexOf("/");
  return `${needsPath(top)}/${encodeURIComponent(identity.slice(0, slash))}/${encodeURIComponent(identity.slice(slash + 1))}/answer`;
}

// timed runs a request that's cut off after ms, its body's read included.
async function timed<T>(ms: number, run: (signal: AbortSignal) => Promise<T>, late: T): Promise<T> {
  const controller = new AbortController();
  let timer: ReturnType<typeof setTimeout> | undefined;
  const cut = new Promise<T>((resolve) => {
    timer = setTimeout(() => {
      resolve(late);
      controller.abort();
    }, ms);
  });
  try {
    return await Promise.race([run(controller.signal).catch(() => late), cut]);
  } finally {
    clearTimeout(timer);
  }
}

// document is a reply's body when it's an object of that schema.
async function documentOf(resp: Response, schema: string): Promise<Record<string, unknown> | undefined> {
  const doc: unknown = resp.ok ? await resp.json() : null;
  return typeof doc === "object" && doc !== null && (doc as { schema?: unknown }).schema === schema ? (doc as Record<string, unknown>) : undefined;
}

// getLook asks whether bunki can hand koto an answer to the question.
export function getLook(fetchFn: Fetch, top: string, identity: string, timeoutMs = LOOK_TIMEOUT_MS): Promise<Look> {
  return timed<Look>(
    timeoutMs,
    async (signal) => {
      const resp = await fetchFn(answerPath(top, identity), { headers: { Accept: "application/json" }, cache: "no-store", signal });
      if (resp.status === 403 && (await refusalReason(resp)) === "credential-refused") {
        return "credential";
      }
      const doc = await documentOf(resp, "bunki.need-answer/v1");
      return doc === undefined ? "none" : doc.buttons === true ? "yes" : "no";
    },
    "none",
  );
}

const RESULTS = ["recorded", "not_recorded", "answered", "not_known"] as const;

// pressAnswer sends the person's answer, an option's key. It's sent once: the
// page never sends one again by itself. Only bunki-core's own word, or a status
// it gives before it sends anything, says that nothing was sent. Any other end,
// a wait of PRESS_TIMEOUT_MS, a lost connection or a reply that can't be read,
// is not_known.
export function pressAnswer(fetchFn: Fetch, top: string, identity: string, choice: string, timeoutMs = PRESS_TIMEOUT_MS): Promise<Pressed> {
  return timed<Pressed>(
    timeoutMs,
    async (signal) => {
      const resp = await fetchFn(answerPath(top, identity), {
        method: "POST",
        headers: { Accept: "application/json", "Content-Type": "application/json" },
        body: JSON.stringify({ choice }),
        cache: "no-store",
        signal,
      });
      switch (resp.status) {
        case 403:
          return (await refusalReason(resp)) === "credential-refused" ? { result: "credential" } : { result: "not_sent", why: "turned_down" };
        case 404:
          return { result: "not_sent", why: "gone" };
        case 409:
          return { result: "not_sent", why: "pressing" };
        case 400:
        case 503:
          return { result: "not_sent", why: "turned_down" };
      }
      const doc = await documentOf(resp, "bunki.need-answered/v1");
      const result = RESULTS.find((r) => r === doc?.result);
      return doc === undefined || result === undefined ? { result: "not_known" } : pressed(result, doc);
    },
    { result: "not_known" },
  );
}

function pressed(result: (typeof RESULTS)[number], doc: Record<string, unknown>): Pressed {
  const out: Pressed = { result };
  const answer = shownText(doc.answer);
  if (answer !== undefined) {
    out.answer = answer;
  }
  for (const key of ["reason", "machine", "command"] as const) {
    const text = doc[key];
    if (typeof text === "string" && text !== "") {
      out[key] = text;
    }
  }
  if (doc.try_again === true) {
    out.tryAgain = true;
  }
  if (doc.not_uploaded === true) {
    out.notUploaded = true;
  }
  if (doc.upload_unknown === true) {
    out.uploadUnknown = true;
  }
  return out;
}
