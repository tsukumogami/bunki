// Starts an installed bunki and says what its own check made of the machine.
//
// The app runs that check before anything else. When it accepts niwa, koto,
// shirabe, Claude Code and the shirabe plugin, it starts bunki-core and its
// window loads bunki-core's page from 127.0.0.1:7471. When it refuses any of
// them, the window shows the bundled tool-check page, which names them, and
// no bunki-core runs. A bunki-core that can't start or stops gives a third
// page, core-stopped. So the page the window opens is the app's answer. This
// reads it over the DevTools protocol, prints the page's text and exits 0 for
// bunki-core's page and 1 for any other or none.
//
// The app gets this program's environment, so the caller sets HOME and PATH.
// It needs no package: Node's own fetch and WebSocket are enough.
//
// Usage: node ask-installed-app.mjs <the app's program>
import { spawn } from "node:child_process";
import { setTimeout as sleep } from "node:timers/promises";

const CORE_ORIGIN = "http://127.0.0.1:7471";
// The app gives bunki-core 25 seconds to start, and its own checks a few more.
const OPEN_LIMIT_MS = 60_000;
const QUIT_LIMIT_MS = 10_000;
// All bunki-core's page says until bunki-core answers it (ui/src/Start.tsx).
const NOT_YET = "Starting...";

const program = process.argv[2];
if (program === undefined) {
  console.error("usage: ask-installed-app.mjs <the app's program>");
  process.exit(2);
}

const app = spawn(program, ["--remote-debugging-port=0"], { stdio: ["ignore", "ignore", "pipe"] });
let log = "";
let ended = null;
app.stderr.setEncoding("utf8");
app.stderr.on("data", (chunk) => {
  log = (log + chunk).slice(-64 * 1024);
});
app.once("error", (err) => {
  ended = err.message;
});
app.once("exit", (code, signal) => {
  ended = `it exited (${signal ?? code})`;
});

/** Runs read until it gives a value, the app ends or the time is up. */
async function until(what, deadline, read) {
  for (;;) {
    // A read that never answers ends with the time too.
    const value = await Promise.race([read(), sleep(Math.max(0, deadline - Date.now()))]);
    if (value !== undefined) {
      return value;
    }
    if (ended !== null) {
      throw new Error(`no ${what}: ${ended}`);
    }
    if (Date.now() >= deadline) {
      throw new Error(`no ${what} within ${OPEN_LIMIT_MS / 1000} seconds`);
    }
    await sleep(200);
  }
}

/** The text a page shows, read once it has more than its first word. */
async function textOf(target, deadline) {
  const socket = new WebSocket(target.webSocketDebuggerUrl);
  try {
    let failed = false;
    socket.addEventListener("error", () => {
      failed = true;
    });
    await until("DevTools connection to the window", deadline, () => {
      if (failed) {
        throw new Error("the window's DevTools connection failed");
      }
      return socket.readyState === WebSocket.OPEN ? true : undefined;
    });
    let last;
    socket.addEventListener("message", (event) => {
      last = JSON.parse(event.data).result?.result?.value;
    });
    let id = 0;
    return await until(`text in the window but "${NOT_YET}"`, deadline, () => {
      if (typeof last === "string" && !["", NOT_YET].includes(last.trim())) {
        return last;
      }
      id += 1;
      socket.send(JSON.stringify({ id, method: "Runtime.evaluate", params: { expression: "document.body?.innerText ?? ''", returnByValue: true } }));
      return undefined;
    });
  } finally {
    socket.close();
  }
}

let accepted = false;
try {
  const deadline = Date.now() + OPEN_LIMIT_MS;
  const port = await until("DevTools address from the app", deadline, () => /DevTools listening on ws:\/\/127\.0\.0\.1:(\d+)\//.exec(log)?.[1]);
  const target = await until("window", deadline, async () => {
    const targets = await fetch(`http://127.0.0.1:${port}/json/list`)
      .then((res) => res.json())
      .catch(() => []);
    return targets.find((t) => t.type === "page" && t.url !== "" && t.url !== "about:blank");
  });
  // Only the origin and the path: the first page's fragment holds its start code.
  const url = new URL(target.url);
  const page = url.protocol === "file:" ? url.pathname.split("/").slice(-2).join("/") : url.origin + url.pathname;
  const text = await textOf(target, deadline);
  console.log(`The app opened ${page}, which reads:`);
  console.log(text.replace(/^/gm, "  | "));
  accepted = url.origin === CORE_ORIGIN;
  console.log(accepted ? "The app's own check accepted every tool and the plugin." : "That isn't bunki-core's page: the app refused what is installed, or bunki-core didn't run.");
} catch (err) {
  console.log(`The app gave no answer: ${err.message}`);
  console.log(log.replace(/^/gm, "  | "));
}

// SIGTERM quits the app as closing its last window does.
app.kill("SIGTERM");
for (const deadline = Date.now() + QUIT_LIMIT_MS; ended === null && Date.now() < deadline; ) {
  await sleep(100);
}
if (ended === null) {
  app.kill("SIGKILL");
}
process.exit(accepted ? 0 : 1);
