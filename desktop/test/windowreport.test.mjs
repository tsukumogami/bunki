// What the installed-app test prints about a window whose wait failed
// (windowreport.mjs), read from stand-in pages: no window opens here. The
// functions a page would run are run in a context of their own, as a page
// runs them, so one that leans on this file's scope fails.
import { test } from "node:test";
import assert from "node:assert/strict";
import { EventEmitter } from "node:events";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { createContext, runInContext } from "node:vm";
import { OPEN_THE_LINK, waitOrReport, watchListReads, windowReport } from "./windowreport.mjs";

const repo = join(dirname(fileURLToPath(import.meta.url)), "..", "..");
const ORIGIN = "http://127.0.0.1:7471";
// As long as bunki-core's own: 32 bytes in unpadded base64url.
const CREDENTIAL = "credential_".padEnd(43, "c");
const CODE = "code-".padEnd(43, "s");

/** A page with this text, credential, record of requests and answer. */
class FakePage extends EventEmitter {
  constructor({ url = `${ORIGIN}/?workspace=%2Fws%2Fother`, text = "", credential = null, entries = [], answer = async () => ({ status: 200, body: "{}" }) } = {}) {
    super();
    this.address = url;
    this.asked = [];
    this.context = createContext({
      URL,
      document: { body: { innerText: text } },
      window: { localStorage: { getItem: () => credential } },
      performance: { now: () => 9_000, getEntriesByType: () => entries },
      fetch: async (path, init) => {
        this.asked.push({ path, credential: init.headers["X-Bunki-Credential"] });
        const { status, body } = await answer();
        return { status, text: async () => body };
      },
    });
  }
  url() {
    return this.address;
  }
  async evaluate(fn, arg) {
    return runInContext(`(${fn})`, this.context)(arg);
  }
}

function entry(path, startTime, responseEnd, responseStatus) {
  return { name: ORIGIN + path, startTime, responseEnd, responseStatus };
}

function request(path, method = "GET", errorText = null) {
  return { method: () => method, url: () => ORIGIN + path, failure: () => (errorText === null ? null : { errorText }) };
}

/** The report's line that starts with label, without it. */
function line(lines, label) {
  const found = lines.filter((l) => l.startsWith(`${label}: `));
  assert.equal(found.length, 1, `not one line for "${label}":\n${lines.join("\n")}`);
  return found[0].slice(label.length + 2);
}

test("the report says what the window showed, what it last read and what bunki-core answers both windows", async () => {
  const page = new FakePage({
    text: `bunki\n${OPEN_THE_LINK}`,
    entries: [entry("/api/tasks", 100, 150, 403), entry("/api/tasks?recent=1", 200, 1_000, 0), entry("/api/changes", 8_000, 8_010, 200)],
    answer: async () => ({ status: 403, body: '{"reason":"credential-refused"}' }),
  });
  const other = new FakePage({ credential: CREDENTIAL, answer: async () => ({ status: 200, body: '{"tasks":["other-session"]}' }) });
  const reads = watchListReads(page);
  const failed = request("/api/tasks", "GET", "net::ERR_ABORTED");
  page.emit("request", failed);
  page.emit("requestfailed", failed);
  const ended = request("/api/tasks");
  page.emit("request", ended);
  page.emit("requestfinished", ended);
  page.emit("request", request("/api/tasks"));
  page.emit("request", request("/api/tasks", "POST"));
  page.emit("request", request("/api/changes"));

  const lines = await windowReport(page, { other, reads });
  assert.equal(line(lines, "the window's address"), `${ORIGIN}/?workspace=%2Fws%2Fother`);
  assert.equal(line(lines, "the window's text"), JSON.stringify(`bunki\n${OPEN_THE_LINK}`));
  assert.equal(line(lines, `the window shows "${OPEN_THE_LINK}"`), "yes");
  assert.equal(line(lines, "a credential is stored"), "no");
  assert.equal(line(lines, "the window's last read of /api/tasks"), "ended 8000 ms ago with no status, so it failed or was cut off, after 800 ms");
  assert.match(line(lines, "reads of /api/tasks begun since the window was found and still open"), /^started \d+ ms ago$/);
  assert.match(line(lines, "the last read of /api/tasks begun since the window was found that failed"), /^\d+ ms ago, net::ERR_ABORTED$/);
  assert.equal(line(lines, "/api/tasks answers this window now"), '403 {"reason":"credential-refused"}');
  assert.equal(line(lines, "/api/tasks answers the other window now"), '200 {"tasks":["other-session"]}');
  assert.deepEqual(other.asked, [{ path: "/api/tasks", credential: CREDENTIAL }], "the other window didn't ask with its credential");
});

test("a window that shows no such sentence, has read nothing and holds a credential says so", async () => {
  const page = new FakePage({ text: "Sessions", credential: CREDENTIAL });
  const lines = await windowReport(page, { reads: watchListReads(page) });
  assert.equal(line(lines, `the window shows "${OPEN_THE_LINK}"`), "no");
  assert.equal(line(lines, "a credential is stored"), "yes");
  assert.equal(line(lines, "the window's last read of /api/tasks"), "none has ended");
  assert.equal(line(lines, "reads of /api/tasks begun since the window was found and still open"), "none seen");
  assert.equal(line(lines, "the last read of /api/tasks begun since the window was found that failed"), "none");
});

test("neither the credential nor the start code is ever printed, whole or cut", async () => {
  const secrets = `${CREDENTIAL} ${ORIGIN}/#${CODE}`;
  const page = new FakePage({
    url: `${ORIGIN}/?workspace=%2Fws#${CODE}`,
    // The second pair lies across the place where a long text is cut.
    text: `${secrets} ${"x ".repeat(1_430)}${secrets}`,
    credential: CREDENTIAL,
    answer: async () => ({ status: 200, body: secrets }),
  });
  const other = new FakePage({
    answer: async () => {
      throw new Error(`refused at ${secrets}`);
    },
  });
  const reads = watchListReads(page);
  const failed = request("/api/tasks", "GET", `net::ERR_FAILED at ${secrets}`);
  page.emit("request", failed);
  page.emit("requestfailed", failed);
  const lines = await windowReport(page, { other, reads });
  assert.match(line(lines, "the last read of /api/tasks begun since the window was found that failed"), /net::ERR_FAILED at \[removed\]/);
  const all = lines.join("\n");
  assert.ok(!all.includes(CREDENTIAL.slice(0, 12)), "part of the credential is printed");
  assert.ok(!all.includes(CODE.slice(0, 7)), "part of the start code is printed");
});

test("a read that throws or hangs costs only its own line, and the report still ends", async () => {
  const page = new FakePage({ text: "Sessions", answer: () => new Promise(() => {}) });
  page.url = () => {
    throw new Error("the window has gone");
  };
  const lines = await windowReport(page, { ms: 50 });
  assert.equal(line(lines, "the window's address"), "not known (the window has gone)");
  assert.equal(line(lines, "the window's text"), '"Sessions"');
  assert.equal(line(lines, "/api/tasks answers this window now"), "not known (no answer within 50 ms)");
});

test("a window that answers nothing at all still gives a report", async () => {
  const page = new FakePage();
  page.evaluate = () => new Promise(() => {});
  const lines = await windowReport(page, { ms: 50 });
  assert.equal(line(lines, `the window shows "${OPEN_THE_LINK}"`), "not known (no answer within 50 ms)");
});

test("a wait that fails prints the report and throws its own error, whatever becomes of the report", async () => {
  const own = new Error("Timeout 10000ms exceeded.");
  const wait = async () => {
    throw own;
  };
  const printed = [];
  await assert.rejects(waitOrReport(wait, async () => ["one", "two"], (l) => printed.push(l)), (err) => err === own);
  assert.deepEqual(printed, ["one", "two"]);
  const broken = async () => {
    throw new Error("the report failed");
  };
  await assert.rejects(waitOrReport(wait, broken, () => {}), (err) => err === own);
  const print = () => {
    throw new Error("the print failed");
  };
  await assert.rejects(waitOrReport(wait, async () => ["one"], print), (err) => err === own);
});

test("a wait that passes prints nothing", async () => {
  const report = async () => assert.fail("a report was made");
  assert.equal(await waitOrReport(async () => "seen", report, () => assert.fail("something was printed")), "seen");
});

test("the sentence looked for is the one the page shows", () => {
  const source = readFileSync(join(repo, "ui", "src", "Start.tsx"), "utf8");
  assert.ok(source.includes(`OPEN_THE_LINK = ${JSON.stringify(OPEN_THE_LINK)};`), "ui/src/Start.tsx has other words");
});
