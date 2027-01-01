// Runs the packaged app with two windows on two workspaces and has both read
// bunki-core's feed through the shared worker the page's build ships. The app,
// its bunki-core and the worker are the packaged ones. niwa, koto, shirabe and
// claude are stand-ins, and the sessions are made up.
//
// It checks three things:
//
// 1. The two windows share one worker, which makes one feed request.
// 2. A window that's too busy to take its lines, with a long one waiting for
//    it, keeps neither the feed nor the other window from going on.
// 3. When bunki-core dies both windows say so and the worker ends. After a new
//    start of the app both get lines again.
//
// It then shows that these checks can fail: with a worker for each window, and
// with the busy window reading the feed itself, which loses it.
//
// What it doesn't cover: the page starting the live updates itself. Nothing in
// the page does so yet, so the test puts src/feed/client.ts into each window,
// built with the page's own settings from the files of the commit. The page's
// store isn't covered either, nor a new bunki-core under open windows, which
// the app doesn't start, nor a window that's frozen for more than 30 seconds.
//
// It runs the app BUNKI_APP names, /opt/bunki/bunki when it names none. A name
// ending in .zip is a macOS zip, which it unpacks first. It needs a display,
// the go command, for the fixture, and port 7471 free. The app always takes
// that port, so on a Mac the test refuses to run outside GitHub Actions, where
// a person's own bunki may be using it.
//
// CI's logs are public: nothing here may print the credential, or an address
// with its fragment, which can hold the start code.
import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync, spawn } from "node:child_process";
import { appendFileSync, chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { connect } from "node:net";
import { tmpdir } from "node:os";
import { basename, dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import * as esbuild from "esbuild";
import { chromium } from "playwright-core";
import { root as ui, settings, WORKER_ENTRY } from "../../ui/scripts/settings.mjs";

const repo = join(dirname(fileURLToPath(import.meta.url)), "..", "..");
const mac = process.platform === "darwin";
const CORE = "http://127.0.0.1:7471";
const CLIENT = "src/feed/client.ts";

// The whole run's limit. Every wait has a limit of its own too; this one ends
// the run when one of those can't, so it never hangs a job.
const RUN_LIMIT_MS = 8 * 60_000;

// What bunki-core promises, as its own tests hold it (core/cmd/bunki-core): a
// reply is on the feed within 2 seconds, a started session within 5.
const REPLY_LIMIT_MS = 2_000;
const SESSION_LIMIT_MS = 5_000;

// The busy window's main thread runs for 19 of every 20 seconds, three times.
// In the second it's free it answers the worker, which drops a window after 30
// seconds without a word.
const BUSY_MS = 19_000;
const FREE_MS = 1_000;
const ROUNDS = 3;

// The long conversation, of 40 items, and what is added to it while the window
// is busy, one item in each later round.
const LONG_ITEMS = 40;
const LONG_ITEM_CHARS = 400_000;
const ADDED_CHARS = 4_000_000;

// The sessions, by the id Claude Code has for each: its records go by that one.
const QUIET_SESSION = "7f3c2a10-4b5d-4e6f-8a9b-0c1d2e3f4a5b"; // the fixture's
const BUSY_SESSION = "d1e2f3a4-0b1c-4d2e-8f3a-5b6c7d8e9f0a";
const NEW_SESSION = "e2f3a4b5-1c2d-4e3f-9a4b-6c7d8e9f0a1b";

// The same by niwa's dispatch id, which is how the page and the feed name them.
const QUIET = "dispatch-fix-report"; // the fixture's
const BUSY = "dispatch-long-session";
const NEW = "dispatch-new-session";

const sleep = (ms) => new Promise((done) => setTimeout(done, ms));
const say = (line) => console.log(`feed worker: ${line}`);
const mib = (bytes) => `${(bytes / 1024 / 1024).toFixed(1)} MiB`;

/** Runs check until it gives something truthy, and fails after ms. */
async function until(what, ms, check) {
  const deadline = Date.now() + ms;
  for (;;) {
    let timer;
    const late = new Promise((done) => (timer = setTimeout(done, Math.max(0, deadline - Date.now()))));
    const got = await Promise.race([check(), late]).finally(() => clearTimeout(timer));
    if (got) {
      return got;
    }
    assert.ok(Date.now() < deadline, `not within ${ms / 1000} seconds: ${what}`);
    await sleep(50);
  }
}

// ---- What goes into the page

/**
 * Builds the client the test puts into the pages, and the worker, to compare
 * with the packaged one. It fails unless each source file that went into them
 * is the one git has at the commit under test.
 */
async function build() {
  const common = { ...settings, outdir: join(ui, "dist", "assets"), write: false, metafile: true, logLevel: "warning" };
  const client = await esbuild.build({
    ...common,
    stdin: {
      contents: `import { Client, NAMES, openLink, workerAddress } from "./${CLIENT}"; globalThis.feedTest = { Client, NAMES, openLink, workerAddress };`,
      resolveDir: ui,
      sourcefile: "feedworker.test.ts",
      loader: "ts",
    },
  });
  const worker = await esbuild.build({ ...common, entryPoints: [WORKER_ENTRY] });

  const files = new Set([client, worker].flatMap((b) => Object.keys(b.metafile.inputs)).filter((f) => f.startsWith("src/")));
  assert.ok(files.has(CLIENT) && files.has(WORKER_ENTRY), `the build read neither the client nor the worker: ${[...files]}`);
  for (const file of files) {
    const git = (...args) => execFileSync("git", args, { cwd: repo, encoding: "utf8" }).trim();
    const committed = git("rev-parse", `HEAD:ui/${file}`);
    assert.equal(git("hash-object", `ui/${file}`), committed, `ui/${file} isn't the one of the commit under test`);
    say(`ui/${file} is the commit's, ${committed}`);
  }
  // In a function of its own, so that its short names stay out of the page's.
  return { client: `(() => {${client.outputFiles[0].text}})()`, worker: worker.outputFiles[0].text };
}

// ---- The made-up home and its sessions

function writeExec(path, body) {
  writeFileSync(path, `#!/bin/sh\n${body}\n`);
  chmodSync(path, 0o755);
}

/** A row of niwa's listing. */
function row(dispatch, id, name, workspace, instance) {
  return {
    session: {
      dispatch_id: dispatch,
      session_id: id,
      short_id: id.slice(0, 8),
      session_name: name,
      instance_name: basename(instance),
      instance_path: instance,
      workspace_root: workspace,
      agent: "claude",
    },
    exists: "yes",
    has_instance: true,
    created: "2026-11-30T10:05:00Z",
  };
}

function changeJSON(path, change) {
  const doc = JSON.parse(readFileSync(path, "utf8"));
  change(doc);
  writeFileSync(path, JSON.stringify(doc));
}

/**
 * Lays out a home with the tools, and two workspaces with a session each: the
 * fixture's, for the window that stays quiet, and one for the busy window. The
 * app opens a window on each.
 */
function setUp(work) {
  const layout = JSON.parse(execFileSync("go", ["run", "./core/tools/fixturedir", join(work, "fixture")], { cwd: repo, encoding: "utf8" }));
  assert.equal(layout.SessionID, QUIET_SESSION, "the fixture's session has another id");
  const home = join(work, "home");
  const tools = join(home, ".tsuku", "tools", "current");
  mkdirSync(tools, { recursive: true });
  symlinkSync(join(layout.NiwaDir, "niwa"), join(tools, "niwa"));
  writeExec(
    join(tools, "koto"),
    `if [ "$1" = decisions ]; then echo '{"v":1,"items":[],"unread":[],"covered":[]}'; exit 0; fi\necho '{"version":"0.56.0"}'`,
  );
  writeExec(join(tools, "shirabe"), "echo 'shirabe 0.66.0'");
  writeExec(join(tools, "claude"), "echo '2.1.183 (Claude Code)'");

  const quiet = { workspace: layout.Workspace, instance: layout.Instance, session: QUIET_SESSION };
  const busy = { workspace: join(work, "other"), instance: join(work, "other", "inst-1"), session: BUSY_SESSION };
  mkdirSync(busy.instance, { recursive: true });
  const listing = join(layout.NiwaDir, "stdout.txt");
  changeJSON(listing, (doc) => {
    assert.equal(doc.sessions.find((s) => s.session.session_id === QUIET_SESSION)?.session.dispatch_id, QUIET, "the fixture's session has another dispatch id");
    doc.workspaces.push({ root: busy.workspace, names: ["other"], state: "ok" });
    doc.sessions.push(row(BUSY, BUSY_SESSION, "long-session", busy.workspace, busy.instance));
  });
  changeJSON(join(layout.NiwaDir, "workspace.stdout.txt"), (doc) => {
    doc.workspaces.push({ name: "other", root: busy.workspace, state: "ok", instances: 1, repos: 1 });
  });

  const data = mac ? join(home, "Library", "Application Support", "bunki") : join(home, ".config", "bunki");
  mkdirSync(data, { recursive: true, mode: 0o700 });
  const open = [quiet.workspace, busy.workspace];
  writeFileSync(join(data, "windows.json"), JSON.stringify({ version: 1, default: quiet.workspace, open }), { mode: 0o600 });

  // macOS asks CFFIXED_USER_HOME, and not HOME, where the app's data goes.
  const env = { HOME: home, PATH: "/usr/bin:/bin", LANG: "C.UTF-8", CLAUDE_CONFIG_DIR: layout.ClaudeHome, ...(mac && { CFFIXED_USER_HOME: home }) };
  for (const name of ["DISPLAY", "XAUTHORITY", "XDG_RUNTIME_DIR", "USER", "TMPDIR"]) {
    if (process.env[name]) {
      env[name] = process.env[name];
    }
  }

  const written = { [QUIET_SESSION]: 0, [BUSY_SESSION]: 0 };
  /** Adds an item to a session's conversation: a prompt and an answer in turn. */
  const write = ({ instance, session }, text) => {
    const folder = join(layout.ClaudeHome, "projects", instance.replace(/[^A-Za-z0-9]/g, "-"));
    mkdirSync(folder, { recursive: true });
    written[session] += 1;
    const prompt = written[session] % 2 === 1;
    const line = {
      type: prompt ? "user" : "assistant",
      uuid: `b1000000-0000-4000-8000-${String(written[session]).padStart(12, "0")}`,
      parentUuid: null,
      sessionId: session,
      timestamp: new Date().toISOString(),
      isSidechain: false,
      ...(prompt && { origin: { kind: "human" } }),
      message: prompt ? { role: "user", content: text } : { role: "assistant", content: [{ type: "text", text }] },
    };
    appendFileSync(join(folder, `${session}.jsonl`), `${JSON.stringify(line)}\n`);
  };
  /** Has niwa list one more session in the quiet window's workspace, and leaves the sign niwa leaves. */
  const addSession = () => {
    changeJSON(listing, (doc) => doc.sessions.push(row(NEW, NEW_SESSION, "new-session", quiet.workspace, quiet.instance)));
    const signs = join(quiet.workspace, ".niwa", "sessions");
    mkdirSync(signs, { recursive: true });
    writeFileSync(join(signs, `${NEW_SESSION}.json`), JSON.stringify({ session_id: NEW_SESSION, instance_path: quiet.instance, label: "new-session" }));
  };
  return { env, data, quiet, busy, write, addSession };
}

/** A text of just so many characters, its start telling it from the others. */
function longText(start, chars) {
  return `${start} `.padEnd(chars, "made up words that say nothing, ").slice(0, chars - 1) + ".";
}

// ---- The app

const running = new Set();
// report prints the state of the app started last; start sets it.
let report = async () => {};

/** The process ids of the bunki-core the app started. */
function cores(app) {
  // comm is the program alone, without its arguments.
  return execFileSync("ps", ["-axo", "pid=,ppid=,comm="], { encoding: "utf8" })
    .split("\n")
    .map((l) => /^\s*(\d+)\s+(\d+)\s+(.*)$/.exec(l))
    .filter((m) => m !== null && Number(m[2]) === app && basename(m[3].trim()) === "bunki-core")
    .map((m) => Number(m[1]));
}

function kill(pid) {
  try {
    process.kill(pid, "SIGKILL");
  } catch {
    // Gone already.
  }
}

/** Kills every app this run started, and its bunki-core. */
function killAll() {
  for (const { pid } of running) {
    for (const core of cores(pid)) {
      kill(core);
    }
    kill(pid);
  }
}

function portTaken() {
  return new Promise((done) => {
    const socket = connect(7471, "127.0.0.1");
    socket.once("connect", () => {
      socket.destroy();
      done(true);
    });
    socket.once("error", () => done(false));
  });
}

/** Starts the app and waits for its two windows to list their sessions. */
async function start(program, home) {
  await until("port 7471 is free", 10_000, async () => !(await portTaken()));
  const proc = spawn(program, ["--remote-debugging-port=0"], { env: home.env, stdio: ["ignore", "ignore", "pipe"] });
  running.add(proc);
  let ended = null;
  proc.once("error", (err) => (ended = err.message));
  proc.once("exit", (code, signal) => {
    ended = `it exited (${signal ?? code})`;
    running.delete(proc);
  });
  let log = "";
  proc.stderr.setEncoding("utf8");
  // Read to its end, so that the app never waits to write; its start is kept.
  proc.stderr.on("data", (chunk) => (log = (log + chunk).slice(0, 64 * 1024)));
  const endpoint = await until("the app prints its DevTools address", 60_000, () => {
    assert.equal(ended, null, `the app ended before it printed its DevTools address:\n${log}`);
    return /DevTools listening on (ws:\/\/127\.0\.0\.1:(\d+)\/\S+)/.exec(log);
  });
  const browser = await chromium.connectOverCDP(endpoint[1], { timeout: 30_000 });
  const pages = () => browser.contexts().flatMap((c) => c.pages());

  // asked are the feed requests a window made itself.
  let asked = 0;
  const windowOn = async (workspace) => {
    const page = await until("the app opens a window on each workspace", 60_000, () =>
      pages().find((p) => p.url().startsWith(`${CORE}/`) && new URL(p.url()).searchParams.get("workspace") === workspace),
    );
    page.on("request", (r) => {
      if (isFeed(r.url(), r.method())) {
        asked += 1;
      }
    });
    // The kind of error alone, as the hub passes it on.
    page.on("console", (m) => m.text().startsWith("bunki's feed: ") && say(`a window's console: ${m.text()}`));
    await page.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 30_000 });
    return page;
  };
  const quiet = await windowOn(home.quiet.workspace);
  const busy = await windowOn(home.busy.workspace);
  assert.ok(existsSync(join(home.data, "core")), "the app keeps its data outside the made-up home");
  const [core, ...more] = cores(proc.pid);
  assert.ok(core !== undefined && more.length === 0, "the app runs no bunki-core, or more than one");

  const workers = watchWorkers(Number(endpoint[2]));
  /** Prints what a failure can't be understood without: what the workers and the windows had come to. */
  report = async () => {
    say(`the app ${ended ?? "runs"}, ${await workers.alive().catch(() => "unknown")} shared workers`);
    say(`feed requests by workers: ${workers.feeds().map((f) => (f.ended ? "ended" : "open")).join(", ") || "none"}; by windows: ${asked}`);
    say(`the last answers to workers: ${workers.answers().slice(-12).join(", ") || "none"}; ${mib(workers.received(0, Date.now()))} of the feed came`);
    for (const [name, page] of Object.entries({ quiet, busy })) {
      const seen = await Promise.race([page.evaluate(readClient).catch((err) => ({ failed: err.name })), sleep(5_000)]);
      // The texts are the test's own; their number is enough.
      say(`the ${name} window: ${JSON.stringify(seen && { ...seen, texts: Object.keys(seen.texts ?? {}).length, lengths: seen.lengths?.length }) ?? "doesn't answer"}`);
    }
  };
  return {
    proc,
    core,
    quiet,
    busy,
    workers,
    asked: () => asked,
    /** What speaks against one worker with one feed request for both windows. */
    async faults() {
      const faults = [];
      const alive = await workers.alive();
      if (alive !== 1) {
        faults.push(`${alive} shared workers`);
      }
      const feeds = workers.feeds();
      if (feeds.length !== 1) {
        faults.push(`${feeds.length} feed requests by workers`);
      }
      if (feeds.some((f) => f.ended)) {
        faults.push("a feed ended");
      }
      if (asked !== 0) {
        faults.push(`${asked} feed requests by the windows themselves`);
      }
      return faults;
    },
    async quit() {
      workers.close();
      // As closing the last window does.
      proc.kill("SIGTERM");
      await until("the app quits", 10_000, () => ended !== null);
      await browser.close().catch(() => {});
    },
  };
}

function isFeed(url, method) {
  return method === "POST" && new URL(url).pathname === "/api/feed";
}

/**
 * Watches the network of the app's shared workers, each over a DevTools
 * connection of its own: Playwright gives none to a shared worker.
 */
function watchWorkers(port) {
  const watched = new Map();
  const feeds = [];
  const pieces = [];
  // answers are what became of the workers' requests, for a failure's report.
  // A path has no fragment, and bunki-core's hold no credential.
  const answers = [];
  const list = async () => (await (await fetch(`http://127.0.0.1:${port}/json/list`)).json()).filter((t) => t.type === "shared_worker");

  const attach = async (target) => {
    const socket = new WebSocket(target.webSocketDebuggerUrl);
    watched.set(target.id, socket);
    let enabled = false;
    const mine = new Map();
    const paths = new Map();
    socket.addEventListener("message", (event) => {
      const { id, method, params } = JSON.parse(event.data);
      if (id === 1) {
        enabled = true;
      } else if (method === "Network.requestWillBeSent" && isFeed(params.request.url, params.request.method)) {
        const feed = { ended: false };
        mine.set(params.requestId, feed);
        feeds.push(feed);
      } else if (method === "Network.dataReceived" && mine.has(params.requestId)) {
        pieces.push({ at: Date.now(), bytes: params.dataLength });
      } else if ((method === "Network.loadingFinished" || method === "Network.loadingFailed") && mine.has(params.requestId)) {
        mine.get(params.requestId).ended = true;
      }
      if (method === "Network.requestWillBeSent") {
        paths.set(params.requestId, new URL(params.request.url).pathname.replace(/\/feed\/.*\//, "/feed/.../"));
      } else if (method === "Network.responseReceived") {
        answers.push(`${paths.get(params.requestId)} ${params.response.status}`);
      } else if (method === "Network.loadingFailed") {
        answers.push(`${paths.get(params.requestId)} ${params.errorText}${params.canceled ? " (canceled)" : ""}`);
      }
    });
    await until("a DevTools connection to the worker", 10_000, () => socket.readyState === WebSocket.OPEN);
    socket.send(JSON.stringify({ id: 1, method: "Network.enable" }));
    await until("the worker's network is watched", 10_000, () => enabled);
  };

  return {
    alive: async () => (await list()).length,
    feeds: () => feeds,
    answers: () => answers,
    /** How much of the feed came to the workers between two times. */
    received: (from, to) => pieces.filter((p) => p.at >= from && p.at <= to).reduce((sum, p) => sum + p.bytes, 0),
    /** Watches the worker that was just started. It has to be before a window says hello to it, or its request goes unseen. */
    async watchNew() {
      const target = await until("Chromium lists the new worker", 10_000, async () => (await list()).find((t) => !watched.has(t.id)));
      await attach(target);
    },
    close: () => watched.forEach((socket) => socket.close()),
  };
}

// ---- What runs in a page. Each is sent there as text, so it uses only its
// argument and what the client's script left on the page.

/** Starts the shared worker the client will go to, and says nothing to it. */
function startWorker(ownName) {
  const { NAMES, workerAddress } = globalThis.feedTest;
  globalThis.feedHeld = new SharedWorker(workerAddress(document), { type: "module", name: ownName ?? NAMES[0] });
}

/**
 * Starts a client and keeps when each session and each item of the open
 * conversation came. ownName gives this window a worker of its own name, and
 * alone none, so that it reads the feed itself.
 */
function startClient({ shown, ownName, alone }) {
  const { Client, openLink, workerAddress } = globalThis.feedTest;
  const Shared = globalThis.SharedWorker;
  const feed = { states: [], sessions: {}, texts: {}, talk: undefined, asked: 0 };
  if (alone) {
    globalThis.SharedWorker = undefined;
  } else if (ownName !== undefined) {
    globalThis.SharedWorker = class extends Shared {
      constructor(address, options) {
        super(address, { ...options, name: ownName });
      }
    };
  }
  try {
    feed.client = new Client({
      link: openLink((input, init) => {
        feed.asked += String(input) === "/api/feed" ? 1 : 0;
        return fetch(input, init);
      }, workerAddress(document)),
      credential: localStorage.getItem("bunki.credential"),
      shown,
      onLine: (line) => {
        const at = Date.now();
        for (const [key, entry] of Object.entries(line.put ?? {})) {
          if (key.startsWith("session/")) {
            feed.sessions[key.slice("session/".length)] ??= at;
          } else if (key.startsWith("talk/")) {
            feed.talk = entry;
            for (const { text } of entry.items) {
              if (text !== undefined) {
                feed.texts[text.slice(0, 40).trim()] ??= at;
              }
            }
          }
        }
      },
      onState: (state) => feed.states.push(state),
      page: window,
    });
  } finally {
    globalThis.SharedWorker = Shared;
  }
  globalThis.feedSeen = feed;
}

/** What the window was given, without the items' texts, which are long. */
function readClient() {
  const { states, sessions, texts, talk, asked } = globalThis.feedSeen;
  return { states, sessions, texts, asked, status: talk?.status, lengths: talk?.items.map((i) => [(i.text ?? "").slice(0, 40).trim(), (i.text ?? "").length]) };
}

/** Opens a conversation and is busy as soon as it's asked for, for all but free of every busy + free milliseconds. */
async function stayBusy({ shown, rounds, busy, free }) {
  globalThis.feedSeen.client.show(shown);
  // A client that reads the feed itself asks for it a moment later.
  await new Promise((done) => setTimeout(done));
  const times = [];
  for (let i = 0; i < rounds; i++) {
    const from = Date.now();
    while (Date.now() - from < busy);
    times.push({ from, to: Date.now() });
    await new Promise((done) => setTimeout(done, free));
  }
  return times;
}

/** Puts the client's script into the page, once its worker is known to be the commit's. */
async function putClient(page, built) {
  const packaged = await page.evaluate(async () => (await fetch(document.querySelector('meta[name="bunki-feed-worker"]').content)).text());
  assert.ok(packaged === built.worker, "the packaged worker isn't the one the commit's files give");
  // Run over DevTools directly: the page's content policy stands, and this
  // doesn't come under it.
  const session = await page.context().newCDPSession(page);
  const { exceptionDetails } = await session.send("Runtime.evaluate", { expression: built.client });
  assert.equal(exceptionDetails, undefined, "the client's script failed in the page");
  await session.detach();
}

/** Has both windows join one worker, watched from before the first hello, and waits for their first lines. */
async function bothJoin(app, home, built) {
  for (const page of [app.quiet, app.busy]) {
    await putClient(page, built);
  }
  await app.quiet.evaluate(startWorker);
  await app.workers.watchNew();
  await app.quiet.evaluate(startClient, { shown: { workspace: home.quiet.workspace, open: QUIET } });
  await app.busy.evaluate(startClient, { shown: { workspace: home.busy.workspace } });
  for (const [name, page, own, other] of [
    ["quiet", app.quiet, QUIET, BUSY],
    ["busy", app.busy, BUSY, QUIET],
  ]) {
    const seen = await until(`the ${name} window's session comes over the feed`, 15_000, async () => {
      const got = await page.evaluate(readClient);
      return got.sessions[own] !== undefined && got;
    });
    assert.equal(seen.sessions[other], undefined, "a window was given the other workspace's session");
  }
  await stayedConnected(app);
}

/** Checks that no window was told anything but that the feed is there. One that comes to a feed already there isn't told connecting. */
async function stayedConnected(app) {
  for (const page of [app.quiet, app.busy]) {
    const { states } = await page.evaluate(readClient);
    assert.match(states.join(" "), /^(connecting )?connected$/, "how a window was told the feed is");
  }
}

/** Adds an item to the quiet window's conversation and gives how long it took to come, or Infinity. */
async function timeChange(app, home, text) {
  const at = Date.now();
  home.write(home.quiet, text);
  try {
    return await until(text, 15_000, async () => (await app.quiet.evaluate((t) => globalThis.feedSeen.texts[t], text)) ?? 0).then((came) => came - at);
  } catch {
    return Infinity;
  }
}

test("two windows of the packaged app share one worker and one feed, a busy one doesn't hold up the other, and both come back after bunki-core died and the app was started anew; the page's own start of the live updates isn't covered", async () => {
  assert.ok(!mac || process.env.GITHUB_ACTIONS === "true", "on a Mac this runs only in GitHub Actions: the app takes port 7471, which a person's own bunki uses");
  const watchdog = setTimeout(() => {
    say(`not done after ${RUN_LIMIT_MS / 60_000} minutes; killing the app`);
    killAll();
    process.exit(1);
  }, RUN_LIMIT_MS);
  // The real path, since the workspaces' folders are compared by it.
  const work = mkdtempSync(join(realpathSync(tmpdir()), "bunki-feed-test-"));
  try {
    const built = await build();
    let program = process.env.BUNKI_APP || "/opt/bunki/bunki";
    if (program.endsWith(".zip")) {
      execFileSync("ditto", ["-x", "-k", resolve(program), join(work, "app")]);
      program = join(work, "app", "bunki.app", "Contents", "MacOS", "bunki");
    }
    const home = setUp(work);
    await check(program, home, built);
  } catch (err) {
    await report().catch(() => say("the app's state can't be read"));
    throw err;
  } finally {
    clearTimeout(watchdog);
    killAll();
    await until("the app's processes end", 10_000, () => running.size === 0).catch(() => say("an app is still running"));
    rmSync(work, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 });
  }
});

async function check(program, home, built) {
  // How long each text of the long conversation is, by its start as the page keeps it.
  const long = new Map();
  const addLong = (chars) => {
    const text = longText(`Long item ${String(long.size + 1).padStart(2, "0")}`, chars);
    long.set(text.slice(0, 40).trim(), chars);
    home.write(home.busy, text);
  };
  for (let i = 0; i < LONG_ITEMS; i++) {
    addLong(LONG_ITEM_CHARS);
  }

  const app = await start(program, home);
  await bothJoin(app, home, built);
  assert.deepEqual(await app.faults(), [], "the two windows don't share one worker with one feed request");
  say("two windows, one shared worker, one feed request");

  // A new session reaches the window whose workspace it's in, and only that.
  const addedAt = Date.now();
  home.addSession();
  const came = await until("the new session comes to its window", 15_000, async () => (await app.quiet.evaluate(readClient)).sessions[NEW]);
  say(`a new session came after ${came - addedAt} ms`);
  assert.ok(came - addedAt <= SESSION_LIMIT_MS, `a new session took ${came - addedAt} ms`);
  assert.equal((await app.busy.evaluate(readClient)).sessions[NEW], undefined, "the new session came to the other workspace's window");
  const before = await timeChange(app, home, "Before the busy minute");
  say(`with both windows at rest a change came after ${before} ms`);

  // The busy minute.
  const started = Date.now();
  const done = app.busy.evaluate(stayBusy, { shown: { workspace: home.busy.workspace, open: BUSY }, rounds: ROUNDS, busy: BUSY_MS, free: FREE_MS });
  // Awaited below; a failure of it meanwhile isn't an unhandled one.
  done.catch(() => {});
  const round = BUSY_MS + FREE_MS;
  const took = [];
  for (let next = started + 1_000; next < started + ROUNDS * round - 2_000; next += 4_000) {
    await sleep(Math.max(0, next - Date.now()));
    // One more long item a few seconds into the second round and the third.
    const due = LONG_ITEMS + Math.floor((Date.now() - started - 3_000) / round);
    if (long.size < due) {
      addLong(ADDED_CHARS);
    }
    const ms = await timeChange(app, home, `Change ${took.length + 1} of the busy minute`);
    took.push(ms);
    say(`${((Date.now() - started) / 1000).toFixed(0)} s into the busy minute a change came to the other window after ${ms} ms`);
  }
  const rounds = await done;
  const waited = rounds.map(({ from, to }) => app.workers.received(from, to));
  say(`the feed brought the worker ${waited.map(mib).join(", ")} in the busy window's ${ROUNDS} rounds of ${BUSY_MS / 1000} s`);

  const busy = await until("the busy window holds the whole conversation", 15_000, async () => {
    const got = await app.busy.evaluate(readClient);
    return got.lengths?.length === long.size && got;
  });
  const first = busy.texts[[...long.keys()][0]];
  assert.ok(first !== undefined, "the busy window wasn't given the long conversation's first item");
  say(`the long conversation came to the busy window ${first - rounds[0].from} ms after it was opened`);
  assert.equal(long.size, LONG_ITEMS + ROUNDS - 1, "the test added too few long items");
  assert.deepEqual(busy.lengths, [...long], "the busy window doesn't hold the conversation as it was written");
  // The window was busy with the line waiting for it, or this showed nothing.
  assert.ok(first >= rounds[0].to, "the busy window took the long conversation while it was to be busy");
  assert.ok(waited[0] >= LONG_ITEMS * LONG_ITEM_CHARS, `only ${mib(waited[0])} of the conversation waited for the busy window`);
  assert.ok(waited.slice(1).every((bytes) => bytes >= ADDED_CHARS), "nothing long waited for the busy window in a later round");
  assert.ok(took.length >= 12, `only ${took.length} changes were timed`);
  assert.ok(Math.max(...took) <= REPLY_LIMIT_MS, `a change took longer than ${REPLY_LIMIT_MS} ms to come to the other window: ${took.join(", ")}`);
  await stayedConnected(app);
  assert.deepEqual(await app.faults(), [], "the busy minute cost the windows their one feed");
  say("the one feed request is still the first one");

  // The checks can fail. A worker of its own for the busy window:
  await app.busy.evaluate(() => globalThis.feedSeen.client.close());
  const ownName = "a worker of its own";
  await app.busy.evaluate(startWorker, ownName);
  await app.workers.watchNew();
  await app.busy.evaluate(startClient, { shown: { workspace: home.busy.workspace }, ownName });
  await until("the window's own worker brings its session", 15_000, async () => (await app.busy.evaluate(readClient)).sessions[BUSY]);
  const two = await app.faults();
  assert.deepEqual(two, ["2 shared workers", "2 feed requests by workers"], "a worker for each window wasn't noticed");
  say(`with a worker for each window the check says: ${two.join(", ")}`);

  // And the busy window reading the feed itself, which loses it.
  await app.busy.evaluate(() => globalThis.feedSeen.client.close());
  await app.busy.evaluate(startClient, { shown: { workspace: home.busy.workspace }, alone: true });
  await until("the window's own reading brings its session", 15_000, async () => (await app.busy.evaluate(readClient)).sessions[BUSY]);
  assert.equal((await app.busy.evaluate(readClient)).asked, 1, "the window lost its feed before it was busy");
  await app.busy.evaluate(stayBusy, { shown: { workspace: home.busy.workspace, open: BUSY }, rounds: 1, busy: BUSY_MS, free: FREE_MS });
  await until("a busy window that reads the feed itself loses it and asks again", 20_000, async () => (await app.busy.evaluate(readClient)).asked >= 2);
  const alone = await app.faults();
  assert.ok(alone.some((f) => f.endsWith("by the windows themselves")), `a window that reads the feed itself wasn't noticed: ${alone}`);
  say(`with the busy window reading the feed itself it lost the feed, and the check says: ${alone.join(", ")}`);
  await app.busy.evaluate(() => globalThis.feedSeen.client.close());

  // bunki-core dies.
  kill(app.core);
  for (const page of [app.quiet, app.busy]) {
    await page.waitForURL(/^file:.*\/pages\/core-stopped\.html\?/, { timeout: 10_000 });
    await page.locator("main h1").waitFor({ state: "attached", timeout: 10_000 });
    assert.match(await page.locator("main").innerText(), /bunki-core stopped/, "a window doesn't say that bunki-core stopped");
  }
  await until("the workers end with the windows' pages", 15_000, async () => (await app.workers.alive()) === 0);
  say("bunki-core killed: both windows say so, and no worker is left");
  await app.quit();

  // The app doesn't start another under open windows, so it's started anew.
  const again = await start(program, home);
  assert.notEqual(again.core, app.core, "the same bunki-core still runs");
  await bothJoin(again, home, built);
  const back = await timeChange(again, home, "After the new start");
  say(`after the new start a change came after ${back} ms`);
  assert.ok(back <= REPLY_LIMIT_MS, `after the new start a change took ${back} ms`);
  assert.deepEqual(await again.faults(), [], "after the new start the windows don't share one worker with one feed request");
  await again.quit();
}
