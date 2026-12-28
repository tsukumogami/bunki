// What a window on bunki-core's page showed when a wait on it failed, for the
// test's own output. CI's logs are public and the window's text goes into them
// as it is, so use this only in tests whose sessions come from the fixture.
//
// The start code and the credential are never printed: an address loses its
// fragment, the credential is only said to be stored or not, and anything as
// long as either is taken out of every line.

/** The page's sentence when it has no working credential (ui/src/Start.tsx); the test holds the two together. */
export const OPEN_THE_LINK = "Open the link bunki printed when it started.";

const LIST = "/api/tasks";
const MAX_TEXT = 3000;

/** How long each read of a window may take. A report makes two rounds of them. */
export const READ_MS = 2_000;

/** Runs read and gives up on it after ms. */
export function limited(read, ms) {
  let timer;
  const late = new Promise((_, reject) => {
    timer = setTimeout(() => reject(new Error(`no answer within ${ms} ms`)), ms);
  });
  return Promise.race([Promise.resolve().then(read), late]).finally(() => clearTimeout(timer));
}

/**
 * text without a fragment that could be the start code, or anything as long as
 * it or the credential (43 characters), and only then cut short, so no part of
 * either is left at the cut.
 */
function scrub(text) {
  return text.replace(/#[A-Za-z0-9_-]{16,}/g, "#[removed]").replace(/[A-Za-z0-9_-]{43,}/g, "[removed]").slice(0, MAX_TEXT);
}

/**
 * Follows page's reads of the session list from now on. The page's own record
 * of its requests holds only the ones that ended; this also knows which are
 * still open, and how one failed.
 */
export function watchListReads(page) {
  const open = new Map();
  let failure = null;
  const isList = (r) => r.method() === "GET" && new URL(r.url()).pathname === LIST;
  page.on("request", (r) => {
    if (isList(r)) {
      open.set(r, Date.now());
    }
  });
  page.on("requestfinished", (r) => open.delete(r));
  page.on("requestfailed", (r) => {
    if (open.delete(r)) {
      failure = { at: Date.now(), why: r.failure()?.errorText ?? "no reason given" };
    }
  });
  return { open: () => [...open.values()], failure: () => failure };
}

/** The page's own record of its last read of the list that ended. Runs in the page. */
function lastRead(list) {
  const now = performance.now();
  const ended = performance
    .getEntriesByType("resource")
    .filter((e) => new URL(e.name).pathname === list)
    .sort((a, b) => a.responseEnd - b.responseEnd)
    .at(-1);
  if (ended === undefined) {
    return "none has ended";
  }
  const how = ended.responseStatus === 0 ? "with no status, so it failed or was cut off" : `with status ${ended.responseStatus}`;
  return `ended ${Math.round(now - ended.responseEnd)} ms ago ${how}, after ${Math.round(ended.responseEnd - ended.startTime)} ms`;
}

/** What bunki-core answers the page now. Runs in the page, so the credential stays there. */
async function askList(list) {
  const credential = window.localStorage.getItem("bunki.credential") ?? "";
  const res = await fetch(list, { headers: { "X-Bunki-Credential": credential }, cache: "no-store" });
  return `${res.status} ${await res.text()}`;
}

/**
 * The lines that say what page shows, what it last heard of the session list
 * and what bunki-core answers it now. other is a second window to ask from as
 * well, since page may hold no working credential; reads is what
 * watchListReads gave for page. A read that fails or hangs says so in its own
 * line, and the rest are still there.
 */
export async function windowReport(page, { other, reads, ms = READ_MS } = {}) {
  const say = async (label, read) => {
    try {
      return `${label}: ${scrub(await limited(read, ms))}`;
    } catch (err) {
      return `${label}: not known (${scrub(err instanceof Error ? err.message : String(err))})`;
    }
  };
  const textRead = limited(() => page.evaluate(() => document.body.innerText), ms);
  const shown = await Promise.all([
    say("the window's address", () => {
      const url = new URL(page.url());
      url.hash = "";
      return url.href;
    }),
    say("the window's text", async () => JSON.stringify(await textRead)),
    say(`the window shows "${OPEN_THE_LINK}"`, async () => ((await textRead).includes(OPEN_THE_LINK) ? "yes" : "no")),
    say("a credential is stored", () => page.evaluate(() => (window.localStorage.getItem("bunki.credential") === null ? "no" : "yes"))),
    say(`the window's last read of ${LIST}`, () => page.evaluate(lastRead, LIST)),
  ]);
  if (reads !== undefined) {
    const now = Date.now();
    const open = reads.open().map((at) => `${now - at} ms`);
    // Neither line knows a read begun before the watch, so both say so.
    shown.push(`reads of ${LIST} begun since the window was found and still open: ${open.length === 0 ? "none seen" : `started ${open.join(", ")} ago`}`);
    const failure = reads.failure();
    shown.push(`the last read of ${LIST} begun since the window was found that failed: ${failure === null ? "none" : `${now - failure.at} ms ago, ${scrub(failure.why)}`}`);
  }
  // Asked last, since the page's record then holds this read too.
  const asked = [say(`${LIST} answers this window now`, () => page.evaluate(askList, LIST))];
  if (other !== undefined) {
    asked.push(say(`${LIST} answers the other window now`, () => other.evaluate(askList, LIST)));
  }
  return [...shown, ...(await Promise.all(asked))];
}

/**
 * Awaits wait() and, when it fails, prints report()'s lines and throws the
 * wait's own error, whatever becomes of the report.
 */
export async function waitOrReport(wait, report, print) {
  try {
    return await wait();
  } catch (err) {
    try {
      for (const line of await report()) {
        print(line);
      }
    } catch {
      // The wait's error is the one to see.
    }
    throw err;
  }
}
