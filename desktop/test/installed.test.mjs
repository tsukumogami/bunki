// Runs the installed app, /opt/bunki/bunki (or the one BUNKI_APP names, with
// any arguments in BUNKI_APP_ARGS), as a desktop launcher would: PATH is
// /usr/bin:/bin and the home directory is fresh. The tools are where tsuku
// installs them, ~/.tsuku/tools/current: a fake niwa that lists the
// end-to-end fixture's task, and stand-in koto, shirabe and claude at their
// minimum versions. The home's login-shell startup files export
// SSH_AUTH_SOCK, GH_CONFIG_DIR and GIT_AUTHOR_NAME, and the launcher
// environment carries LD_PRELOAD and NODE_OPTIONS.
//
// The first case checks that the window shows the task list, that
// bunki-core made its data folder ~/.config/bunki/core with mode 0700, that
// bunki-core got the shell's variables and none of the loader ones, and that
// closing the window leaves no bunki or bunki-core process and nothing
// written outside ~/.config/bunki. The second removes niwa and makes koto
// too old, and checks that the tool-check page names both while no
// bunki-core runs, and that closing it quits the app. The third has every
// tool fine but no shirabe plugin for Claude Code, and checks that the
// tool-check page names the plugin and its install commands and that no
// bunki-core runs.
//
// Two more give the stand-in claude an `auth status` that prints a marker on
// both its streams. Exiting 1, a signed-out Claude Code: the window is still
// bunki-core's page with its task list and a conversation that opens, a band
// across it carries the sign-in sentence and `claude auth login` as text
// that can be selected, New session stays, bunki-core's workspaces answer
// holds the item as unknown, a start goes through, and the marker is nowhere
// on the page, in those answers or in the app's error output. Exiting 2, a sign-in
// the app couldn't determine: the band says so and New session stays.
//
// Two press "Check again". On the tool-check page with niwa missing it
// redraws the page and starts nothing; once niwa is in ~/.niwa/bin it opens
// the session list in the page's place with one bunki-core. On the band,
// it says when the answer is the same, and once Claude Code is signed in it
// takes the band away, with the same bunki-core.
//
// One picks a kind of session that opens a pull request, with a stand-in gh
// that exits 1: the form shows the GitHub notice and Start still starts it.
// Once the stand-in exits 0 the next start shows no notice. The stand-in's
// folder leads the launch PATH, since the app searches /usr/bin, where a
// runner has a real gh, before the home's own folders; the stand-in's log
// shows it was the one asked.
//
// The rest check the failure cases: the main process killed with SIGKILL
// while niwa hangs, a niwa run holding none of the window's descriptors
// while the app listens on a fixed debugging port, and the app starting
// again on that port once it quits, SIGTERM while a send's niwa hangs (the
// app quits as a window close does, so niwa gets bunki-core's grace and then
// ends), a bunki-core that ignores the stop and is killed with its hanging
// niwa's process group, a second launch over the task list and over the
// tool-check page, port 7471 already taken, a bunki-core that exits 3 or
// prints nothing, a bunki-core killed while its page shows, and a fixture
// with no tasks. The stand-in bunki-core cases replace the bunki-core in the
// app's resources for the length of the case, with sudo when that file isn't
// writable (as under /opt/bunki), and put the real one back afterwards.
//
// The last ones check the window itself: it loads the exact address
// bunki-core prints and keeps it, outside links go to a stand-in default
// browser while the window stays put, refused navigations leave it where it
// was, every permission is denied but bunki-core's page writing to the
// clipboard, ELECTRON_RUN_AS_NODE doesn't turn the app into Node, and a
// 500-item conversation, loaded back to its start through Earlier messages,
// scrolls from its first item to its last with every item drawn. One of 25
// turns opens on its last message, over a message box that stays put wherever
// the conversation is scrolled and whatever arrives; scrolled up, the line being
// read doesn't move as items, a request and a question arrive.
//
// Then the windows, one per workspace (each case writes its own windows.json
// or none): the first start asks which workspace and the next doesn't; two
// windows on two workspaces each list their own sessions, a SIGTERM quit
// reopens both, and only bunki-core's own address opens a window, with the
// same locks; a workspace niwa no longer lists opens on the chooser with its
// sentence; two windows moved and resized come back where they were after a
// quit, one kept on a display that's gone comes back on the screen, and one
// kept maximized comes back maximized and unmaximizes to its own size; a
// closed one, opened again through New window and a double click in its
// chooser, goes back to its place, opens nothing with the second click, and
// is there again after a quit; and the window has no system title bar, read and driven through
// the X server: the top bar drags, double-click maximizes, the window
// controls work, every edge and a corner resize, and the close control quits.
// Dragged in as far as it goes, the window stops at the app's smallest size.
//
// Then a task's permission requests, raised as the harness raises them (the
// exact command from the plugin's hooks.json, run through sh -c against the
// app's data folder): the window marks the task Waiting on you and shows a
// card naming the tool and the command; Allow once and Deny print the
// harness's allow and deny lines from the hook and leave allowed and denied
// lines in the conversation; Decline and send runs niwa's retask without
// --interrupt, closes the card within 5 seconds, says the request was
// declined and leaves its hook exiting 0 with no output; and a request still
// held when the window closes ends its hook the same way within the quit
// limit. A second click where a long request's Show all was reaches neither
// button, at three window widths. A task waiting on a question shows the hand-off notice, whose Copy
// puts exactly `claude attach <id>` on the clipboard, read back by pasting it
// into the message box. Every check for bunki-core leaves out `bunki-core
// hook` processes, which belong to a task's session (isHook), and a case of
// its own shows that check still catches any other bunki-core.
//
// The packaged app's fuses turn off Node's --inspect arguments, so the test
// can't reach the main process; it starts the app with Chromium's
// --remote-debugging-port and drives the window over the DevTools protocol.
//
// Linux only; CI runs it under xvfb-run, with openbox as the window
// manager, after installing the deb. It needs the go command, to lay out the
// fixture, pgrep, and xdotool, xwininfo and xprop for the cases that place,
// minimize, close or drag a window through the window manager. The app reads
// the login shell from the user's passwd entry, so the shell variables only arrive
// when that shell is bash, zsh or sh, as on CI.
import { test as everyTest } from "node:test";
import assert from "node:assert/strict";
import { execFileSync, spawn, spawnSync } from "node:child_process";
import {
  accessSync,
  appendFileSync,
  chmodSync,
  constants,
  copyFileSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  readlinkSync,
  rmSync,
  statSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { dirname, join, relative, sep } from "node:path";
import { fileURLToPath } from "node:url";
import { chromium } from "playwright-core";
// core.ts uses only erasable TypeScript, so Node runs it as npm test does.
import { START_TIMEOUT_MS } from "../src/main/core.ts";
// So does toolcheck.ts, which has the sentences the app writes on the setup line.
import { INSTALL_COMMANDS, SIGN_IN_FAILING_SENTENCE, SIGN_IN_FIX, SIGN_IN_UNKNOWN_SENTENCE, toSetupLine } from "../src/shared/toolcheck.ts";
import { MIN_SIZE } from "../src/shared/windows.ts";
import { answerWithTree, DEEP_NAMES, deepRows, mustShow } from "./deepnames.mjs";
import { pressUntilClosed } from "./pressclose.mjs";
import { waitOrReport, watchListReads, windowReport } from "./windowreport.mjs";

// TRIAL, not for main: only the test named here runs, five times as it is and
// five times with each fault planted. The faulty runs are meant to fail.
const TRIED = "in the smallest window the setup band gives way to an open conversation and Send shows whole, and a band with room doesn't scroll";
const TRIAL_CASES = [
  { what: "no fault", when: null, how: null },
  { what: "something laid over Send, box empty", when: "box empty", how: "cover" },
  { what: "Send pushed out of the window, box empty", when: "box empty", how: "push" },
  { what: "something laid over Send, text in the box", when: "text in the box", how: "cover" },
];
let trialCase = TRIAL_CASES[0];
const test = (name, body) => {
  if (name !== TRIED) {
    return;
  }
  for (const c of TRIAL_CASES) {
    for (let run = 1; run <= 5; run++) {
      everyTest(`TRIAL ${c.what}, run ${run} of 5`, (t) => {
        trialCase = c;
        return body(t);
      });
    }
  }
};

/** Plants the running case's fault when its moment has come, and says so once it's in place. */
async function plantFault(t, win, when) {
  if (trialCase.when !== when) {
    return;
  }
  const seen = await win.evaluate((how) => {
    const send = document.querySelector(".message-send");
    const at = send.getBoundingClientRect();
    if (how === "push") {
      send.style.transition = "none";
      send.style.transform = `translateY(${window.innerHeight}px)`;
      const top = send.getBoundingClientRect().top;
      return { inPlace: top >= window.innerHeight, top, window: window.innerHeight };
    }
    const cover = document.createElement("div");
    Object.assign(cover.style, { position: "fixed", zIndex: "99", left: `${at.x}px`, top: `${at.y}px`, width: `${at.width}px`, height: `${at.height}px` });
    document.body.append(cover);
    const hit = document.elementFromPoint(at.x + at.width / 2, at.y + at.height / 2);
    return { inPlace: hit === cover, top: at.top, window: window.innerHeight };
  }, trialCase.how);
  if (!seen.inPlace) {
    throw new Error(`TRIAL: the fault isn't in place: ${JSON.stringify(seen)}`);
  }
  t.diagnostic(`TRIAL: planted, ${trialCase.what}: ${JSON.stringify(seen)}`);
}

/** The start limit as the stopped-core page says it. */
const startLimit = `${START_TIMEOUT_MS / 1000} seconds`;

const repo = join(dirname(fileURLToPath(import.meta.url)), "..", "..");
const appPath = process.env.BUNKI_APP || "/opt/bunki/bunki";
const extraArgs = (process.env.BUNKI_APP_ARGS || "").split(" ").filter((a) => a !== "");

/** Every path under dir, relative to it, directories included. */
function walk(dir) {
  const out = [];
  for (const entry of readdirSync(dir, { withFileTypes: true, recursive: true })) {
    out.push(relative(dir, join(entry.parentPath, entry.name)));
  }
  return out.sort();
}

/**
 * A process's state letter from /proc/<pid>/stat (R, S, Z and so on), or ""
 * when the process is already gone.
 */
function procState(pid) {
  try {
    const stat = readFileSync(`/proc/${pid}/stat`, "utf8");
    // The name, in parentheses, may hold spaces; the state follows its end.
    return stat.slice(stat.lastIndexOf(")") + 2).split(" ")[0];
  } catch {
    return "";
  }
}

/**
 * Whether process pid is a `bunki-core hook`: the program the plugin's hook
 * command starts for a task's permission request. The harness starts it,
 * not the app, and it ends on its own (with exit 0 and no output once
 * bunki-core has gone), so the checks for bunki-core leave it out.
 */
function isHook(pid) {
  try {
    const argv = readFileSync(`/proc/${pid}/cmdline`, "utf8").split("\0");
    return argv[1] === "hook" && argv[0].split("/").at(-1) === "bunki-core";
  } catch {
    return false;
  }
}

/**
 * The running processes called exactly name, as pgrep -x -a lists them, one
 * per line. Zombies are left out wherever this is used: a zombie has ended
 * and holds nothing open, and a killed app's Chromium children, also called
 * bunki, can stay defunct until something reaps them. So is every
 * `bunki-core hook` (isHook), which belongs to a task's session, not to the
 * app.
 */
function pgrep(name) {
  const r = spawnSync("pgrep", ["-a", "-x", name], { encoding: "utf8" });
  if (r.status === 1) {
    return "";
  }
  assert.equal(r.status, 0, `pgrep failed: ${r.stderr}`);
  return r.stdout
    .split("\n")
    .filter((l) => l !== "")
    .filter((l) => {
      const pid = Number(l.split(" ")[0]);
      const state = procState(pid);
      return state !== "" && state !== "Z" && !isHook(pid);
    })
    .join("\n");
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

const SHELL_VARS = {
  SSH_AUTH_SOCK: "/tmp/bunki-test-agent.sock",
  GH_CONFIG_DIR: "$HOME/.config/gh",
  GIT_AUTHOR_NAME: "bunki-test",
};

function writeExec(path, body) {
  writeFileSync(path, `#!/bin/sh\n${body}\n`);
  chmodSync(path, 0o755);
}

/**
 * Lays out the fixture and a fresh home with the toolkit in
 * ~/.tsuku/tools/current, and returns the home, the fixture's layout and the
 * launcher environment. With withNiwa false there's no niwa; kotoVersion is
 * the version the stand-in koto prints; items, when given, is how many items
 * the fixture task's conversation holds; windowRecord, when given, is the
 * app's record of its windows (null for none).
 */
function setUp(t, { withNiwa, kotoVersion, items, windowRecord }) {
  const work = mkdtempSync(join(tmpdir(), "bunki-desktop-test-"));
  t.after(() => rmSync(work, { recursive: true, force: true }));
  const itemArgs = items === undefined ? [] : ["-items", String(items)];
  const layout = JSON.parse(
    execFileSync("go", ["run", "./core/tools/fixturedir", ...itemArgs, join(work, "fixture")], {
      cwd: repo,
      encoding: "utf8",
    }),
  );
  const home = join(work, "home");
  const tools = join(home, ".tsuku", "tools", "current");
  mkdirSync(tools, { recursive: true });
  if (withNiwa) {
    // fakeniwa reads stdout.txt and writes calls.log beside the file it
    // resolves to, so the link adds nothing to the home.
    symlinkSync(join(layout.NiwaDir, "niwa"), join(tools, "niwa"));
  }
  // The stand-in koto answers bunki-core's needs read (decisions open) as a
  // koto that reads the tree whole and finds nothing open, so the count
  // loses its plus once that read answers; anything else gets its version.
  writeExec(
    join(tools, "koto"),
    `if [ "$1" = decisions ]; then echo '{"v":1,"items":[],"unread":[],"covered":[]}'; exit 0; fi\necho '{"version":"${kotoVersion}"}'`,
  );
  writeExec(join(tools, "shirabe"), "echo 'shirabe 0.66.0'");
  writeExec(join(tools, "claude"), "echo '2.1.183 (Claude Code)'");
  // The toolkit check also needs the shirabe plugin for Claude Code. A case
  // launched with CLAUDE_CONFIG_DIR reads the fixture's record there; the
  // others read ~/.claude, which gets the same record.
  mkdirSync(join(home, ".claude", "plugins"), { recursive: true });
  copyFileSync(
    join(layout.ClaudeHome, "plugins", "installed_plugins.json"),
    join(home, ".claude", "plugins", "installed_plugins.json"),
  );
  // bash -l reads ~/.profile when there's no ~/.bash_profile; sh reads it
  // too, and zsh reads ~/.zprofile.
  const exports = Object.entries(SHELL_VARS)
    .map(([k, v]) => `export ${k}="${v}"\n`)
    .join("");
  writeFileSync(join(home, ".profile"), exports);
  writeFileSync(join(home, ".zprofile"), exports);
  // The app keeps the workspaces its windows showed in
  // ~/.config/bunki/windows.json. Unless a case says otherwise it opens one
  // window on the fixture's workspace, as after a first start whose chooser
  // picked it; null leaves the record out, as on a first start.
  const record = windowRecord === undefined ? { version: 1, default: layout.Workspace, open: [layout.Workspace] } : windowRecord;
  if (record !== null) {
    mkdirSync(join(home, ".config", "bunki"), { recursive: true, mode: 0o700 });
    writeFileSync(join(home, ".config", "bunki", "windows.json"), JSON.stringify(record), { mode: 0o600 });
  }

  const env = {
    HOME: home,
    PATH: "/usr/bin:/bin",
    LANG: "C.UTF-8",
    // ld.so warns that it can't preload the library and carries on.
    LD_PRELOAD: join(work, "absent-libbunki-test.so"),
    NODE_OPTIONS: "--max-http-header-size=16384",
  };
  for (const name of ["DISPLAY", "XAUTHORITY", "XDG_RUNTIME_DIR"]) {
    if (process.env[name]) {
      env[name] = process.env[name];
    }
  }
  return { work, home, tools, layout, env };
}

/**
 * Starts the app with env and any extra args, and connects to it over the
 * DevTools protocol, on debugPort when it's given and on a port the system
 * picks otherwise. Returns the driver, the app's process, a promise of its
 * exit (the signal's name or the status), and its error output so far.
 */
async function launch(t, env, args = [], { debugPort = 0 } = {}) {
  // A case before this one that was killed can leave its children ending for
  // a moment after its own exit; give them that, then require none.
  await waitFor(() => pgrep("bunki") === "" && pgrep("bunki-core") === "", 5_000);
  assert.equal(pgrep("bunki"), "", "a bunki process is already running");
  assert.equal(pgrep("bunki-core"), "", "a bunki-core process is already running");
  const proc = spawn(appPath, [...extraArgs, ...args, `--remote-debugging-port=${debugPort}`], {
    env,
    stdio: ["ignore", "ignore", "pipe"],
  });
  const exited = new Promise((resolve) => proc.once("exit", (code, signal) => resolve(signal ?? code)));
  // Waits for the exit too, so the next case's pgrep doesn't see this one's
  // unreaped process.
  t.after(async () => {
    if (proc.exitCode === null && proc.signalCode === null) {
      proc.kill("SIGKILL");
    }
    await exited;
  });
  // The error output is read to its end, so the app never blocks on it; only
  // its start is kept, for messages.
  let stderr = "";
  // The last of it too, for a case that reads the app's log as it ends.
  let tail = "";
  proc.stderr.setEncoding("utf8");
  const endpoint = await new Promise((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error(`the app printed no DevTools address within 30 seconds:\n${stderr}`)), 30_000);
    proc.stderr.on("data", (chunk) => {
      if (stderr.length < 64 * 1024) {
        stderr += chunk;
      }
      tail = (tail + chunk).slice(-64 * 1024);
      const m = /DevTools listening on (ws:\/\/\S+)/.exec(stderr);
      if (m) {
        clearTimeout(timer);
        resolve(m[1]);
      }
    });
    void exited.then((how) => {
      clearTimeout(timer);
      reject(new Error(`the app exited (${how}) before it printed a DevTools address:\n${stderr}`));
    });
  });
  const browser = await chromium.connectOverCDP(endpoint, { timeout: 30_000 });
  t.after(() => browser.close().catch(() => {}));
  return { app: driver(browser), proc, exited, stderrTail: () => tail };
}

/** The app's window, reached over the DevTools protocol. */
function driver(browser) {
  const pages = () => browser.contexts().flatMap((c) => c.pages());
  return {
    /** Every window's page Playwright has seen. */
    pages,
    /** The window's page, once it's left about:blank. */
    async firstWindow() {
      const deadline = Date.now() + 30_000;
      for (;;) {
        const page = pages().find((p) => p.url() !== "" && p.url() !== "about:blank");
        if (page !== undefined) {
          return page;
        }
        assert.ok(Date.now() < deadline, "the app opened no window within 30 seconds");
        await sleep(100);
      }
    },
    /** How many windows the app has: its page targets, as Chromium counts them. */
    async windowCount() {
      const session = await browser.newBrowserCDPSession();
      try {
        const { targetInfos } = await session.send("Target.getTargets");
        return targetInfos.filter((info) => info.type === "page").length;
      } finally {
        await session.detach().catch(() => {});
      }
    },
    /**
     * Closes the window from the page's side, which may skip the close event
     * the window's close button gives: a case that needs that event closes the
     * window through the window manager instead. It asks Chromium for the page targets rather than relying
     * on the pages Playwright has seen, and fails if there's none to close or
     * one won't close, so a close that never happened can't pass for a slow
     * quit.
     */
    async closeWindow() {
      const session = await browser.newBrowserCDPSession();
      try {
        const { targetInfos } = await session.send("Target.getTargets");
        const windows = targetInfos.filter((info) => info.type === "page");
        assert.ok(windows.length > 0, "the app has no window to close");
        for (const { targetId, url } of windows) {
          const { success } = await session.send("Target.closeTarget", { targetId });
          assert.ok(success, `the window showing ${url} didn't close`);
        }
      } finally {
        await session.detach().catch(() => {});
      }
    },
  };
}

/** Waits until check() returns true, up to ms; returns whether it did. */
async function waitFor(check, ms) {
  const deadline = Date.now() + ms;
  for (;;) {
    if (await check()) {
      return true;
    }
    if (Date.now() >= deadline) {
      return false;
    }
    await sleep(100);
  }
}

function alive(pid) {
  try {
    process.kill(pid, 0);
    return true;
  } catch {
    return false;
  }
}

/**
 * Kills, with SIGKILL, every bunki and bunki-core process (hooks aside) whose
 * environment has HOME set to home, and each pid in also with its process
 * group. Every case's setUp makes a home of its own, which the app and
 * everything it starts inherit, so this reaches only that case's
 * processes; pids leaves out `bunki-core hook` (isHook). A case that
 * kills the app registers it, so a failure there leaves nothing running that
 * would fail the next case's launch.
 */
function killLeftovers(home, also = []) {
  for (const pid of [...pids("bunki"), ...pids("bunki-core")]) {
    let environ;
    try {
      environ = readFileSync(`/proc/${pid}/environ`, "utf8").split("\0");
    } catch {
      continue;
    }
    if (environ.includes(`HOME=${home}`)) {
      try {
        process.kill(pid, "SIGKILL");
      } catch {
        // Gone already.
      }
    }
  }
  for (const pid of also) {
    for (const target of [-pid, pid]) {
      try {
        process.kill(target, "SIGKILL");
      } catch {
        // Gone already, or not a group leader.
      }
    }
  }
}

/** The pids of running processes called exactly name. */
function pids(name) {
  const out = pgrep(name);
  return out === "" ? [] : out.split("\n").map((l) => Number(l.split(" ")[0]));
}

/**
 * The X window id of the app's one shown window, found by the process id
 * the window carries.
 */
function appWindow(pid) {
  const ids = execFileSync("xdotool", ["search", "--onlyvisible", "--pid", String(pid)], { encoding: "utf8" })
    .split("\n")
    .filter((l) => l !== "");
  assert.equal(ids.length, 1, `expected one shown X window for the app, found ${ids.length}`);
  return ids[0];
}

/**
 * An X window's map state as xwininfo prints it: IsViewable, IsUnMapped or
 * IsUnviewable.
 */
function mapState(id) {
  const out = execFileSync("xwininfo", ["-id", id], { encoding: "utf8" });
  return /Map State: (\S+)/.exec(out)?.[1] ?? "unknown";
}

/**
 * Runs a second copy of the app with env and returns its exit status, or
 * "timeout" if it's still running after ms.
 */
async function secondLaunch(t, env, ms) {
  const second = spawn(appPath, extraArgs, { env, stdio: "ignore" });
  const exited = new Promise((resolve) => second.once("exit", (code, signal) => resolve(signal ?? code)));
  t.after(async () => {
    if (second.exitCode === null && second.signalCode === null) {
      second.kill("SIGKILL");
    }
    await exited;
  });
  return Promise.race([exited, sleep(ms).then(() => "timeout")]);
}

/**
 * Replaces the bunki-core in the app's resources with a /bin/sh stand-in
 * running body, for the length of the test, and puts the real one back after.
 * The real one is kept in a directory of its own, removed only once it's
 * back, since the case's work directory may go first. body may be a function
 * of the real one's path, for a stand-in that runs it.
 */
function swapCore(t, body) {
  const work = mkdtempSync(join(tmpdir(), "bunki-desktop-core-"));
  const resource = join(dirname(appPath), "resources", "bunki-core");
  let writable = true;
  try {
    accessSync(resource, constants.W_OK);
  } catch {
    writable = false;
  }
  const cp = (from, to) => {
    if (writable) {
      copyFileSync(from, to);
    } else {
      execFileSync("sudo", ["-n", "cp", from, to]);
    }
  };
  const saved = join(work, "bunki-core.real");
  copyFileSync(resource, saved);
  const standIn = join(work, "bunki-core.stand-in");
  writeExec(standIn, typeof body === "function" ? body(saved) : body);
  cp(standIn, resource);
  t.after(() => {
    cp(saved, resource);
    rmSync(work, { recursive: true, force: true });
  });
}

/** The window's main text once the stopped-core page shows in it. */
async function stoppedPageText(win) {
  // A silent bunki-core shows the page only once the start limit has passed.
  await win.waitForURL(/^file:\/\/.*\/pages\/core-stopped\.html\?/, { timeout: START_TIMEOUT_MS + 10_000 });
  await win.locator("main h1").waitFor({ state: "attached", timeout: 10_000 });
  return win.locator("main").innerText();
}

/**
 * Closes the window and checks the app quits and leaves
 * nothing running, reporting how long the quit took.
 */
async function closeAndCheckGone(t, app, exited) {
  // The PRD gives a quit 5 seconds to end every bunki process, so the clock
  // starts as the window closes.
  const closedAt = Date.now();
  await app.closeWindow();
  const timeout = sleep(Math.max(0, closedAt + 5_000 - Date.now())).then(() => "timeout");
  const how = await Promise.race([exited, timeout]);
  t.diagnostic(`the app exited (${how}) ${Date.now() - closedAt} ms after its window closed`);
  assert.notEqual(how, "timeout", "the app didn't quit within 5 seconds of its window closing");

  const gone = await waitFor(() => pgrep("bunki") === "" && pgrep("bunki-core") === "", Math.max(0, closedAt + 5_000 - Date.now()));
  if (gone) {
    t.diagnostic(`every bunki process was gone ${Date.now() - closedAt} ms after the window closed`);
  }
  assert.ok(gone, `a bunki or bunki-core process was still running 5 seconds after the window closed: ${pgrep("bunki")} ${pgrep("bunki-core")}`);
}

/**
 * Checks every file the app wrote is under ~/.config/bunki. The one
 * exception is the font cache Chromium's fontconfig keeps in
 * ~/.cache/fontconfig. Every Chromium-based program on the machine shares
 * it, and the library builds it as the process starts, before any of the
 * app's code runs. On a desktop where a browser has run it's already there.
 * No other exception is needed: the app's own XDG_CACHE_HOME sends GTK's
 * and dconf's caches into ~/.config/bunki, and on Linux the app draws in
 * software, because the GPU process forks from a zygote that keeps the
 * launch environment and its driver would write a shader cache to
 * ~/.cache (see main.ts). Turning hardware acceleration back on makes this
 * check fail wherever the driver keeps a cache.
 */
function checkWrites(home, before) {
  const within = (p, dir) => p === dir || p.startsWith(dir + sep);
  const written = walk(home).filter((p) => !before.includes(p));
  const outside = written.filter(
    (p) =>
      p !== ".config" &&
      p !== ".cache" &&
      !within(p, join(".config", "bunki")) &&
      !within(p, join(".cache", "fontconfig")),
  );
  assert.deepEqual(outside, [], "the app wrote outside ~/.config/bunki");
  assert.ok(written.some((p) => p.startsWith(join(".config", "bunki") + sep)), "the app wrote nothing under ~/.config/bunki");
}

test("the installed app finds the toolkit, shows the task list and leaves nothing behind", async (t) => {
  const { home, tools, layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  const before = walk(home);
  const { app, exited } = await launch(t, env);

  const win = await app.firstWindow();
  assert.match(win.url(), /^http:\/\/127\.0\.0\.1:7471\//, "the window isn't on bunki-core's address");
  const firstTask = win.locator(".task-list li button.task").first();
  await firstTask.waitFor({ state: "visible", timeout: 10_000 });
  assert.equal((await firstTask.locator(".task-name").textContent())?.trim(), layout.TaskName);
  assert.equal(await app.windowCount(), 1, "the app opened more than one window");

  // The launcher environment sets no XDG_CONFIG_HOME, so the app's folder is
  // ~/.config/bunki and bunki-core's data folder, which it makes on its
  // first start, is the core folder inside it.
  const dataDir = statSync(join(home, ".config", "bunki", "core"), { throwIfNoEntry: false });
  assert.ok(dataDir?.isDirectory(), "bunki-core's data folder ~/.config/bunki/core isn't there");
  assert.equal(dataDir.mode & 0o777, 0o700, "bunki-core's data folder isn't mode 0700");

  const cores = pgrep("bunki-core");
  assert.notEqual(cores, "", "no bunki-core is running while the window is open");
  const corePid = cores.split("\n")[0].split(" ")[0];
  const coreEnv = Object.fromEntries(
    readFileSync(`/proc/${corePid}/environ`, "utf8")
      .split("\0")
      .filter((e) => e.includes("="))
      .map((e) => [e.slice(0, e.indexOf("=")), e.slice(e.indexOf("=") + 1)]),
  );
  for (const [name, value] of Object.entries(SHELL_VARS)) {
    assert.equal(coreEnv[name], value.replace("$HOME", home), `bunki-core's ${name} isn't the login shell's`);
  }
  assert.equal(coreEnv.LD_PRELOAD, undefined, "bunki-core got LD_PRELOAD");
  assert.equal(coreEnv.NODE_OPTIONS, undefined, "bunki-core got NODE_OPTIONS");
  const path = coreEnv.PATH.split(":");
  assert.ok(
    path.every((dir) => dir.startsWith("/")),
    `bunki-core's PATH has an empty or relative entry: ${coreEnv.PATH}`,
  );
  assert.ok(path.includes(tools), `bunki-core's PATH lacks ${tools}: ${coreEnv.PATH}`);

  await closeAndCheckGone(t, app, exited);
  checkWrites(home, before);
});

test("with niwa missing and koto too old, the installed app shows the tool check and starts nothing", async (t) => {
  const { home, tools, env } = setUp(t, { withNiwa: false, kotoVersion: "0.55.9" });
  const before = walk(home);
  const { app, exited } = await launch(t, env);

  const win = await app.firstWindow();
  assert.match(win.url(), /^file:\/\/.*\/pages\/tool-check\.html\?/, "the window isn't the tool-check page");
  const table = win.locator("main table");
  await table.waitFor({ state: "visible", timeout: 10_000 });
  const text = await win.locator("main").innerText();
  for (const want of [
    "niwa",
    "none found",
    "0.71.0",
    "https://github.com/tsukumogami/niwa",
    "koto",
    join(tools, "koto"),
    "0.55.9",
    "0.56.0",
    "https://github.com/tsukumogami/koto",
    INSTALL_COMMANDS.niwa,
    INSTALL_COMMANDS.koto,
  ]) {
    assert.ok(text.includes(want), `the tool-check page doesn't show ${JSON.stringify(want)}:\n${text}`);
  }
  assert.ok(!text.includes("shirabe"), `the tool-check page lists shirabe, which is fine:\n${text}`);
  assert.equal(await app.windowCount(), 1, "the app opened more than one window");

  assert.equal(pgrep("bunki-core"), "", "bunki-core is running while the tool-check page shows");
  await sleep(1_000);
  assert.equal(pgrep("bunki-core"), "", "bunki-core is running while the tool-check page shows");

  await closeAndCheckGone(t, app, exited);
  checkWrites(home, before);
});

test("with every tool fine but no shirabe plugin, the installed app names the plugin and starts nothing", async (t) => {
  const { home, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  const record = join(home, ".claude", "plugins", "installed_plugins.json");
  rmSync(record);
  const before = walk(home);
  const { app, exited } = await launch(t, env);

  const win = await app.firstWindow();
  assert.match(win.url(), /^file:\/\/.*\/pages\/tool-check\.html\?/, "the window isn't the tool-check page");
  const commands = win.locator("main pre.commands");
  await commands.waitFor({ state: "visible", timeout: 10_000 });
  const text = await win.locator("main").innerText();
  for (const want of [
    "bunki needs the shirabe plugin for Claude Code before it can start",
    "Claude Code doesn't have the shirabe plugin",
    record,
    'claude plugin marketplace add "tsukumogami/shirabe" --scope user',
    "claude plugin install shirabe@shirabe --scope user",
    "Then press Check again.",
  ]) {
    assert.ok(text.includes(want), `the tool-check page doesn't show ${JSON.stringify(want)}:\n${text}`);
  }
  assert.equal(await win.locator("main table").count(), 0, "the tool-check page shows a tool table though every tool is fine");

  assert.equal(pgrep("bunki-core"), "", "bunki-core is running while the tool-check page shows");
  await sleep(1_000);
  assert.equal(pgrep("bunki-core"), "", "bunki-core is running while the tool-check page shows");

  await closeAndCheckGone(t, app, exited);
  checkWrites(home, before);
});

/** What the stand-in claude prints for `auth status`; it must reach nothing the app shows or logs. */
const AUTH_MARKER = "MARKER-account@example.test";

/**
 * Makes the stand-in claude answer `auth status` with the marker on both
 * streams and the given exit status, and anything else with its version as
 * before.
 */
function setSignIn(tools, status) {
  writeExec(
    join(tools, "claude"),
    `if [ "$*" = "auth status" ]; then echo '${AUTH_MARKER}'; echo '${AUTH_MARKER}' >&2; exit ${status}; fi\necho '2.1.183 (Claude Code)'`,
  );
}

/** Asks bunki-core from its own page, with the credential the page holds. */
function askCore(win, method, path, body) {
  return win.evaluate(
    async ([m, p, b]) => {
      const headers = { "X-Bunki-Credential": window.localStorage.getItem("bunki.credential") ?? "" };
      if (b !== null) {
        headers["Content-Type"] = "application/json";
      }
      const res = await fetch(p, { method: m, headers, body: b });
      return res.text();
    },
    [method, path, body === undefined ? null : JSON.stringify(body)],
  );
}

test("with Claude Code signed out, the window keeps the task list, shows the sign-in band and still starts a session", async (t) => {
  const { tools, layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  setSignIn(tools, 1);
  const { app, exited, stderrTail } = await launch(t, env);

  const win = await app.firstWindow();
  const firstTask = win.locator(".task-list li button.task").first();
  await firstTask.waitFor({ state: "visible", timeout: 10_000 });
  assert.match(win.url(), /^http:\/\/127\.0\.0\.1:7471\//, "the window isn't on bunki-core's page");
  assert.equal((await firstTask.locator(".task-name").textContent())?.trim(), layout.TaskName);

  const item = win.locator('.setup-band .setup-item[data-setup="claude-sign-in"]');
  await item.waitFor({ state: "visible", timeout: 10_000 });
  assert.equal(await win.locator(".setup-band .setup-item").count(), 1, "the band doesn't hold exactly one item");
  assert.equal((await item.locator(".setup-sentence").innerText()).trim(), SIGN_IN_FAILING_SENTENCE);
  const fix = item.locator("code.setup-fix");
  assert.equal((await fix.innerText()).trim(), SIGN_IN_FIX);
  assert.equal(
    await fix.evaluate((el) => getComputedStyle(el).userSelect),
    "text",
    "the fix line can't be selected",
  );
  await win.locator(".tasks button.rail-new").waitFor({ state: "visible", timeout: 5_000 });
  assert.equal(await win.locator(".main .overview button.primary").count(), 0, "Overview offers a new session beside the list's own button");

  const workspaces = await askCore(win, "GET", "/api/workspaces");
  assert.deepEqual(JSON.parse(workspaces).setup, [
    { id: "claude-sign-in", state: "unknown", sentence: SIGN_IN_FAILING_SENTENCE, fix: [SIGN_IN_FIX] },
  ]);
  const dispatches = () => niwaCalls(layout).filter((c) => JSON.stringify(c).includes("dispatch")).length;
  const before = dispatches();
  const start = await askCore(win, "POST", "/api/tasks", { workspace: layout.Workspace, run_as: "plain", text: "hello" });
  assert.equal(JSON.parse(start).result, "started", start);
  assert.equal(dispatches(), before + 1, "niwa wasn't run once for the start");

  // A session that's already there still opens.
  await pressWhenStill(firstTask);
  await win.locator(".conversation").waitFor({ state: "visible", timeout: 10_000 });
  await item.waitFor({ state: "visible", timeout: 5_000 });

  const page = await win.locator("body").innerText();
  for (const [where, text] of [
    ["the page", page],
    ["the workspaces answer", workspaces],
    ["the start's answer", start],
    ["the app's error output", stderrTail()],
  ]) {
    assert.ok(!text.includes("MARKER"), `claude auth status output reached ${where}`);
  }

  await closeAndCheckGone(t, app, exited);
});

test("with a sign-in the app couldn't determine, the band says so and New session stays", async (t) => {
  const { tools, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  setSignIn(tools, 2);
  const { app, exited } = await launch(t, env);

  const win = await app.firstWindow();
  await win.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });
  const item = win.locator('.setup-band .setup-item[data-setup="claude-sign-in"]');
  await item.waitFor({ state: "visible", timeout: 10_000 });
  assert.equal((await item.locator(".setup-sentence").innerText()).trim(), SIGN_IN_UNKNOWN_SENTENCE);
  await win.locator(".tasks button.rail-new").waitFor({ state: "visible", timeout: 5_000 });
  assert.equal(await win.locator(".main .overview button.primary").count(), 0, "Overview offers a new session beside the list's own button");

  await closeAndCheckGone(t, app, exited);
});

test("Check again on the tool-check page finds niwa put in ~/.niwa/bin and opens the session list with one bunki-core", async (t) => {
  const { home, layout, env } = setUp(t, { withNiwa: false, kotoVersion: "0.56.0" });
  const { app, exited } = await launch(t, env);
  const page = await app.firstWindow();
  await page.locator("main table").waitFor({ state: "visible", timeout: 10_000 });
  assert.deepEqual(await page.evaluate(() => Object.keys(window.bunki)), ["recheck"], "the page's bridge isn't recheck alone");
  assert.equal(
    await page.locator("main pre.commands").first().evaluate((el) => getComputedStyle(el).userSelect),
    "text",
    "the install command can't be selected",
  );
  // Still missing: the page stays, drawn again, and nothing starts.
  await page.locator("button.check-again").click();
  await page.locator(".check-said", { hasText: "still needs fixing" }).waitFor({ state: "visible", timeout: 15_000 });
  assert.equal(pgrep("bunki-core"), "", "a bunki-core started with niwa missing");
  assert.equal(await page.evaluate(async () => "env" in (await window.bunki.recheck())), false, "the report carries an environment");

  mkdirSync(join(home, ".niwa", "bin"), { recursive: true });
  symlinkSync(join(layout.NiwaDir, "niwa"), join(home, ".niwa", "bin", "niwa"));
  // Past the two seconds a finished check answers for.
  await sleep(2_500);
  await page.locator("button.check-again").click();
  assert.ok(
    await waitFor(() => corePages(app).length === 1 && app.pages().length === 1, 20_000),
    `the session list didn't take the page's place: ${app.pages().map((p) => p.url())}`,
  );
  assert.equal(await app.windowCount(), 1, "the tool-check window is still open");
  const [win] = corePages(app);
  await win.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });
  assert.equal(pgrep("bunki-core").split("\n").length, 1, "not exactly one bunki-core runs");
  await closeAndCheckGone(t, app, exited);
});

test("Check again on the band says when it found the same answer, and clears the band once Claude Code is signed in, with no restart", async (t) => {
  const { tools, layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  setSignIn(tools, 1);
  const { app, exited } = await launch(t, env);
  const win = await app.firstWindow();
  const band = win.locator(".setup-band");
  await band.waitFor({ state: "visible", timeout: 10_000 });
  const cores = pgrep("bunki-core");
  await band.locator("button.setup-check").click();
  await band.locator(".setup-checked", { hasText: "The answer is the same as before." }).waitFor({ state: "visible", timeout: 15_000 });
  setSignIn(tools, 0);
  await sleep(2_500);
  await band.locator("button.setup-check").click();
  await band.waitFor({ state: "detached", timeout: 15_000 });
  await win.locator(".tasks button.rail-new").waitFor({ state: "visible", timeout: 5_000 });
  assert.deepEqual(JSON.parse(await askCore(win, "GET", "/api/workspaces")).setup, []);
  const answer = JSON.parse(await askCore(win, "POST", "/api/tasks", { workspace: layout.Workspace, run_as: "plain", text: "hello" }));
  assert.equal(answer.result, "started", JSON.stringify(answer));
  assert.equal(pgrep("bunki-core"), cores, "bunki-core was restarted");
  await closeAndCheckGone(t, app, exited);
});

// The page's own tests lay nothing out. The items are the app's own words for each
// set, put into the answer the page reads, since with those tools really gone there
// would be no session to open. In the smallest window only the longest set has to
// scroll: another font could make the other one fit. Send has to be whole under both.
test("in the smallest window the setup band gives way to an open conversation and Send shows whole, and a band with room doesn't scroll", async (t) => {
  const { tools, layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0", items: 4 });
  setSignIn(tools, 1);
  const { app, exited } = await launch(t, { ...env, CLAUDE_CONFIG_DIR: layout.ClaudeHome });
  const win = await app.firstWindow();
  const cdp = await win.context().newCDPSession(win);
  const size = (width, height) => cdp.send("Emulation.setDeviceMetricsOverride", { width, height, deviceScaleFactor: 1, mobile: false });
  await size(MIN_SIZE.width, MIN_SIZE.height);
  const task = win.locator(".task-list li button.task").first();
  await task.waitFor({ state: "visible", timeout: 10_000 });
  await pressWhenStill(task);
  await win.locator(".main .conversation .message-send").waitFor({ state: "visible", timeout: 10_000 });
  const band = win.locator(".setup-band");
  const items = band.locator(".setup-item");
  await band.locator("button.setup-check").waitFor({ state: "visible", timeout: 10_000 });

  const stands = () =>
    win.evaluate(() => {
      const send = document.querySelector(".message-send").getBoundingClientRect();
      const main = document.querySelector(".main").getBoundingClientRect();
      const over = document.querySelector(".setup-band");
      const hit = document.elementFromPoint(send.x + send.width / 2, send.y + send.height / 2);
      return {
        // With the box empty the arrow is off and lets the pointer through to its holder.
        whole: send.bottom <= main.bottom && main.bottom <= window.innerHeight && hit !== null && hit.closest(".message-send-place") !== null,
        arrow: hit !== null && hit.closest(".message-send") !== null,
        hidden: over.scrollHeight - over.clientHeight,
        send: send.bottom,
        main: main.bottom,
        band: over.getBoundingClientRect().height,
      };
    });
  // Without scrolls the band may do either.
  const check = async (what, scrolls) => {
    const at = await stands();
    assert.ok(at.whole, `${what}: Send isn't whole in the window: ${JSON.stringify(at)}`);
    if (scrolls !== undefined) {
      assert.equal(at.hidden > 1, scrolls, `${what}: the band ${scrolls ? "doesn't scroll" : "scrolls"}: ${JSON.stringify(at)}`);
    }
  };
  assert.equal(await items.count(), 1);
  await plantFault(t, win, "box empty");
  await check("one item in the smallest window", false);

  const tools4 = (names, problem) => names.map((name) => ({ name, problem, minimum: "0.99.0" }));
  const sets = [
    ["four missing tools", undefined, { tools: tools4(["niwa", "koto", "shirabe", "claude"], "missing") }],
    ["the four longest items", true, { tools: tools4(["koto", "shirabe"], "too-old"), plugin: { problem: "unreadable" }, signIn: "missing" }],
  ];
  await win.evaluate(() => {
    const real = window.fetch.bind(window);
    window.fetch = async (input, init) => {
      const path = new URL(typeof input === "string" ? input : (input.url ?? String(input)), window.location.href).pathname;
      const answer = await real(input, init);
      if (!answer.ok || path !== "/api/workspaces" || (init?.method ?? "GET") !== "GET") {
        return answer;
      }
      const doc = { ...(await answer.json()), setup: window.setupStandIn };
      return new Response(JSON.stringify(doc), { status: 200, headers: { "Content-Type": "application/json" } });
    };
  });
  for (const [what, scrolls, report] of sets) {
    const setup = JSON.parse(toSetupLine(report)).items;
    assert.equal(setup.length, 4, what);
    await size(MIN_SIZE.width, MIN_SIZE.height);
    await win.evaluate((made) => {
      window.setupStandIn = made;
    }, setup);
    await band.locator("button.setup-check").click();
    await items.filter({ hasText: setup[0].sentence }).waitFor({ state: "visible", timeout: 15_000 });
    await band.locator(".setup-checked").waitFor({ state: "attached", timeout: 15_000 });
    assert.equal(await items.count(), 4, what);
    await check(`${what} in the smallest window`, scrolls);
    await size(1280, 1000);
    await check(`${what} in a window with room`, false);
  }

  // With text in the box the arrow is on, and has to be what lies there itself.
  await size(MIN_SIZE.width, MIN_SIZE.height);
  await win.locator("form.message-box textarea#message-text").fill("Wrap up and push.");
  await win.locator(".main .conversation .message-send:not([disabled])").waitFor({ state: "visible", timeout: 5_000 });
  await plantFault(t, win, "text in the box");
  const on = await stands();
  assert.ok(on.arrow, `text in the box in the smallest window: Send itself isn't what lies at its place: ${JSON.stringify(on)}`);
  assert.ok(on.whole, `text in the box in the smallest window: Send isn't whole in the window: ${JSON.stringify(on)}`);
  await closeAndCheckGone(t, app, exited);
});

test("picking a kind that opens a pull request shows the GitHub notice while gh is signed out, and holds back no start", async (t) => {
  const { work, layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  const ghDir = join(work, "gh-bin");
  mkdirSync(ghDir);
  const ghLog = join(work, "gh.log");
  const setGh = (status) => writeExec(join(ghDir, "gh"), `echo "$*" >> '${ghLog}'\nexit ${status}`);
  const ghRuns = () => (existsSync(ghLog) ? readFileSync(ghLog, "utf8").split("\n").filter((l) => l !== "") : []);
  const dispatches = () => niwaCalls(layout).filter((c) => JSON.stringify(c).includes('"dispatch"')).length;
  setGh(1);
  // The fixture's harness home turns shirabe on, so Run as offers its kinds.
  const { app, exited } = await launch(t, { ...env, PATH: `${ghDir}:${env.PATH}`, CLAUDE_CONFIG_DIR: layout.ClaudeHome });
  const win = await app.firstWindow();
  await win.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });

  const form = win.locator(".main .new-task-form");
  const notice = form.locator(".github-notice");
  const start = form.locator('button[type="submit"]');
  await win.locator(".tasks button.rail-new").click();
  await form.waitFor({ state: "visible", timeout: 10_000 });
  assert.deepEqual(ghRuns(), [], "gh was asked before a kind was picked");
  await form.locator("summary", { hasText: "More options" }).click();
  await form.locator("#new-task-run-as").selectOption("shirabe:work-on");
  await notice.waitFor({ state: "visible", timeout: 10_000 });
  assert.deepEqual(await notice.locator("code").allInnerTexts(), ["gh auth login"]);
  assert.equal(
    await notice.locator("code").evaluate((el) => getComputedStyle(el).userSelect),
    "text",
    "the sign-in command can't be selected",
  );
  assert.ok((await win.locator(".task-list li button.task").count()) > 0, "the notice took the session list away");

  // The notice is showing, so this press starts the session.
  const before = dispatches();
  await form.locator("#new-task-text").fill("fix the login redirect");
  await pressWhenStill(start);
  assert.ok(await waitFor(() => dispatches() === before + 1, 15_000), "the session didn't start with the notice showing");
  await form.waitFor({ state: "hidden", timeout: 10_000 });

  setGh(0);
  // Past the two seconds a finished check answers for.
  await sleep(2_500);
  const asked = ghRuns().length;
  await win.locator(".tasks button.rail-new").click();
  await form.waitFor({ state: "visible", timeout: 10_000 });
  await form.locator("summary", { hasText: "More options" }).click();
  await form.locator("#new-task-run-as").selectOption("shirabe:work-on");
  await form.locator("#new-task-text").fill("tidy the notes");
  await pressWhenStill(start);
  assert.ok(await waitFor(() => dispatches() === before + 2, 15_000), "the session didn't start once gh was signed in");
  assert.equal(await notice.count(), 0, "the notice shows with gh signed in");

  const runs = ghRuns();
  assert.ok(runs.length > asked, "gh wasn't asked again at the second start");
  assert.deepEqual([...new Set(runs)], ["auth status --hostname github.com --no-refresh"], "gh was run some other way");

  await closeAndCheckGone(t, app, exited);
});

test("killing the app's main process takes bunki-core and a hanging niwa with it", async (t) => {
  const { home, layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  const { app, proc, exited } = await launch(t, env);
  // Whatever this case finds, it leaves none of its processes running: a
  // niwa or a Chromium helper still up would fail every later case at its
  // launch, hiding what they check behind this case's failure.
  let niwaPid = 0;
  t.after(() => killLeftovers(home, niwaPid > 0 ? [niwaPid] : []));
  const win = await app.firstWindow();
  await win.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });
  assert.equal(pids("bunki-core").length, 1, "one bunki-core should be running");

  // The page reads the list every 5 seconds; make the next read's niwa hang
  // and wait for it to start. Only the list's runs are counted: the same
  // tick also reads lineage, and that run answers at once and exits.
  const callsLog = join(layout.NiwaDir, "calls.log");
  const calls = () =>
    readFileSync(callsLog, "utf8")
      .trim()
      .split("\n")
      .map((line) => JSON.parse(line))
      .filter((call) => call.args[0] === "sessions");
  const before = calls().length;
  writeFileSync(join(layout.NiwaDir, "sleep.txt"), "60\n");
  assert.ok(await waitFor(() => calls().length > before, 15_000), "niwa wasn't run again");
  niwaPid = calls().at(-1).pid;
  assert.ok(alive(niwaPid), "the hanging niwa isn't running");

  proc.kill("SIGKILL");
  const killed = Date.now();
  await exited;
  // When bunki-core and niwa ended, for the message if either outlives the
  // 5 seconds.
  let coreGone = -1;
  let niwaGone = -1;
  while (Date.now() - killed < 5_000) {
    const now = Date.now() - killed;
    if (coreGone < 0 && pgrep("bunki-core") === "") {
      coreGone = now;
    }
    if (niwaGone < 0 && !alive(niwaPid)) {
      niwaGone = now;
    }
    await sleep(100);
  }
  const timeline = `bunki-core gone ${coreGone < 0 ? "never" : `${coreGone} ms`} after the kill, niwa ${niwaGone < 0 ? `still running (state ${procState(niwaPid) || "gone"})` : `gone ${niwaGone} ms`} after it`;
  assert.equal(pgrep("bunki-core"), "", `bunki-core is still running 5 seconds after the app was killed; ${timeline}`);
  assert.ok(!alive(niwaPid), `niwa is still running 5 seconds after the app was killed; ${timeline}`);
  // Chromium's helper processes notice the main process is gone too.
  assert.ok(await waitFor(() => pgrep("bunki") === "", 10_000), `bunki processes remain: ${pgrep("bunki")}`);
});

/**
 * What each of pid's descriptors refers to, as /proc/<pid>/fd links read:
 * a path, or socket:[inode], pipe:[inode] and the like, by descriptor.
 */
function fdTargets(pid) {
  const dir = `/proc/${pid}/fd`;
  const out = new Map();
  for (const fd of readdirSync(dir)) {
    try {
      out.set(fd, readlinkSync(join(dir, fd)));
    } catch {
      // Closed between the listing and the read.
    }
  }
  return out;
}

/** A loopback port nothing listens on right now, found by binding port 0. */
function freePort() {
  return new Promise((resolve, reject) => {
    const server = createServer();
    server.once("error", reject);
    server.listen(0, "127.0.0.1", () => {
      const { port } = server.address();
      server.close(() => resolve(port));
    });
  });
}

/**
 * The socket:[inode] names of the TCP sockets listening on port, read from
 * /proc/net/tcp and /proc/net/tcp6.
 */
function listeningSockets(port) {
  const hex = port.toString(16).toUpperCase().padStart(4, "0");
  const out = [];
  for (const table of ["/proc/net/tcp", "/proc/net/tcp6"]) {
    let text = "";
    try {
      text = readFileSync(table, "utf8");
    } catch {
      continue;
    }
    for (const line of text.split("\n").slice(1)) {
      const fields = line.trim().split(/\s+/);
      // local_address is fields[1], st fields[3] (0A is LISTEN), inode fields[9].
      if (fields.length > 9 && fields[1].endsWith(`:${hex}`) && fields[3] === "0A") {
        out.push(`socket:[${fields[9]}]`);
      }
    }
  }
  return out;
}

// Electron opens some descriptors without close-on-exec (app.asar, files
// under ~/.config/bunki, the DevTools listening socket), and on Linux Node's
// spawn passes them to bunki-core. bunki-core must not pass them on: a niwa
// that outlives the app, as its observer does, would keep the window's
// files open and its debugging port taken (bunki#73). The case uses a fixed
// debugging port, as a person driving the app over DevTools would, and
// starts the app on that port again once it quits.
test("a niwa run holds none of the window's descriptors, and the app starts again on the same fixed debugging port", async (t) => {
  // A port picked once and given on both command lines, as a fixed port
  // would be.
  const debugPort = await freePort();
  const { home, layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  const { app, proc, exited } = await launch(t, env, [], { debugPort });
  const win = await app.firstWindow();
  await win.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });

  // The page reads the list every 5 seconds; make the next read's niwa hang
  // so its descriptors can be read while it runs.
  const callsLog = join(layout.NiwaDir, "calls.log");
  const calls = () =>
    readFileSync(callsLog, "utf8")
      .trim()
      .split("\n")
      .map((line) => JSON.parse(line))
      .filter((call) => call.args[0] === "sessions");
  const before = calls().length;
  const sleepFile = join(layout.NiwaDir, "sleep.txt");
  writeFileSync(sleepFile, "60\n");
  assert.ok(await waitFor(() => calls().length > before, 15_000), "niwa wasn't run again");
  const niwaPid = calls().at(-1).pid;
  assert.ok(alive(niwaPid), "the hanging niwa isn't running");

  const windowTargets = new Set(fdTargets(proc.pid).values());
  const devtools = listeningSockets(debugPort).filter((socket) => windowTargets.has(socket));
  assert.notDeepEqual(devtools, [], `the app's main process holds no socket listening on port ${debugPort}`);
  const niwaTargets = fdTargets(niwaPid);
  t.diagnostic(`the window holds ${windowTargets.size} descriptors, the hanging niwa ${niwaTargets.size}`);
  // Only targets that name one object count: a socket or a pipe by its
  // inode, or a file under the test's home or the app's own folder.
  // anon_inode:[eventpoll] and the like read the same in every process, and
  // /dev/null is every process's ignored standard stream.
  const appDir = dirname(appPath);
  const names = (target) =>
    /^(socket|pipe):\[\d+\]$/.test(target) ||
    target.startsWith(home + sep) ||
    target.startsWith(appDir + sep);
  const shared = [...niwaTargets].filter(([, target]) => names(target) && windowTargets.has(target));
  assert.deepEqual(
    shared.map(([fd, target]) => `${fd} -> ${target}`),
    [],
    "the niwa bunki-core ran holds descriptors of the app's main process",
  );
  // The next start's listings mustn't hang.
  rmSync(sleepFile);

  await closeAndCheckGone(t, app, exited);
  assert.ok(await waitFor(() => !alive(niwaPid), 5_000), "the hanging niwa is still running after the app quit");

  // Nothing the first run started holds the port, so the app starts on it
  // again and prints its DevTools address.
  const again = await launch(t, env, [], { debugPort });
  await again.app.firstWindow();
  await closeAndCheckGone(t, again.app, again.exited);
});

test("SIGTERM during a send quits as closing the window does: the send's niwa gets its grace, then ends with bunki-core", async (t) => {
  const { home, layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  // An idle record marks the session Replied once it has read idle for 3
  // seconds, and from then the message box sends at once; the retask then
  // hangs, as a send waiting on niwa does. Before that the session reads
  // Working and the box would hold the message, whose delivery bunki-core
  // ends at once when it stops, so the case waits for the mark.
  processRecord(layout, "idle", null);
  writeFileSync(join(layout.NiwaDir, "retask.sleep.txt"), "60\n");
  // Chromium's log on stderr says when Electron's handler took the signal.
  const { app, proc, exited, stderrTail } = await launch(t, { ...env, CLAUDE_CONFIG_DIR: layout.ClaudeHome }, [
    "--enable-logging=stderr",
    "--vmodule=electron_browser_main_parts_posix=1",
  ]);
  const win = await app.firstWindow();
  const task = win.locator(".task-list li button.task").first();
  await task.waitFor({ state: "visible", timeout: 10_000 });
  await win.locator(".task-list .mark-replied").first().waitFor({ state: "attached", timeout: 15_000 });
  await pressWhenStill(task);
  const box = win.locator("form.message-box");
  await box.locator("textarea#message-text").fill("Wrap up and push.");
  await pressWhenStill(box.getByRole("button", { name: "Send", exact: true }));
  const retask = () => niwaCalls(layout).find((c) => c.args[0] === "retask");
  assert.ok(await waitFor(() => retask() !== undefined, 10_000), "the send ran no retask");
  const heldDir = join(coreDataDir(home), "held");
  assert.equal(existsSync(heldDir) ? readdirSync(heldDir).length : 0, 0, "the send was held rather than sent now");
  const niwaPid = retask().pid;
  assert.ok(alive(niwaPid), "the send's niwa isn't running");

  const corePid = Number(pgrep("bunki-core").split(" ")[0]);
  const termAt = Date.now();
  proc.kill("SIGTERM");
  // When each of the three ended, for the messages below.
  const ended = {};
  const watch = (async () => {
    while (Date.now() - termAt < 6_000 && Object.keys(ended).length < 3) {
      const at = Date.now() - termAt;
      if (ended.app === undefined && (proc.exitCode !== null || proc.signalCode !== null)) ended.app = at;
      if (ended.core === undefined && !alive(corePid)) ended.core = at;
      if (ended.niwa === undefined && !alive(niwaPid)) ended.niwa = at;
      await sleep(20);
    }
  })();
  const timeline = () =>
    `ms after SIGTERM: ${JSON.stringify(ended)}; app log: ${stderrTail()
      .split("\n")
      .filter((l) => /shutdown|signal|quit/i.test(l))
      .join(" | ")}`;
  // bunki-core gives a send still waiting on niwa 2 seconds (RunGrace)
  // before it kills that run's group, and the app waits for bunki-core, so
  // a second on, all three are still running. niwa still running says only
  // that bunki-core gives the grace, which it would also do for an app that
  // died on the signal; the app still running, not killed, is what shows
  // the app took the quit path.
  await sleep(1_000);
  const early = { exitCode: proc.exitCode, signalCode: proc.signalCode, niwa: alive(niwaPid) };

  const how = await Promise.race([exited, sleep(Math.max(0, termAt + 5_000 - Date.now())).then(() => "timeout")]);
  await watch;
  t.diagnostic(`the app exited (${how}) ${Date.now() - termAt} ms after SIGTERM; ${timeline()}`);
  assert.equal(early.exitCode, null, `the app ended at once on SIGTERM instead of stopping bunki-core first; ${timeline()}`);
  assert.equal(early.signalCode, null, `the app was killed by SIGTERM instead of quitting; ${timeline()}`);
  assert.ok(early.niwa, `the send's niwa ended inside bunki-core's grace; ${timeline()}`);
  assert.notEqual(how, "timeout", "the app didn't quit within 5 seconds of SIGTERM");
  assert.equal(how, 0, "the app's quit on SIGTERM didn't exit 0");
  assert.ok(!alive(niwaPid), "the send's niwa outlived the app's quit");
  assert.ok(
    await waitFor(() => pgrep("bunki") === "" && pgrep("bunki-core") === "", Math.max(0, termAt + 5_000 - Date.now())),
    `a bunki or bunki-core process was still running 5 seconds after SIGTERM: ${pgrep("bunki")} ${pgrep("bunki-core")}`,
  );
  // A send cut off at the grace is kept as a returned held message, as at a
  // window close.
  const held = readdirSync(join(coreDataDir(home), "held"));
  assert.equal(held.length, 1, `the cut-off send wasn't kept as a held message: ${held}`);
});

test("a bunki-core that ignores the stop is killed with its niwa's process group within the quit limit", async (t) => {
  const { work, layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  // The stand-in runs the real bunki-core in its own place (exec keeps the
  // process the app started) with its standard input on a fifo that a
  // background sleep holds open, so closing the app's pipe never reaches it
  // and only the app's kill ends it.
  const fifo = join(work, "core-stdin");
  const writerPid = join(work, "writer.pid");
  swapCore(t, (real) => `mkfifo '${fifo}'\nsleep 600 > '${fifo}' &\necho $! > '${writerPid}'\nexec '${real}' "$@" < '${fifo}'`);
  t.after(() => {
    try {
      process.kill(Number(readFileSync(writerPid, "utf8").trim()), "SIGKILL");
    } catch {
      // Gone already, or never started.
    }
  });
  const { app, exited } = await launch(t, env);
  const win = await app.firstWindow();
  await win.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });

  // Make the next list read's niwa hang, as in the killed-app case, and
  // wait for it to start. niwarun starts it in a process group of its own.
  const lists = () => niwaCalls(layout).filter((call) => call.args[0] === "sessions");
  const before = lists().length;
  writeFileSync(join(layout.NiwaDir, "sleep.txt"), "60\n");
  assert.ok(await waitFor(() => lists().length > before, 15_000), "niwa wasn't run again");
  const niwaPid = lists().at(-1).pid;
  assert.ok(alive(niwaPid), "the hanging niwa isn't running");

  await closeAndCheckGone(t, app, exited);
  assert.ok(!alive(niwaPid), "the hanging niwa outlived the bunki-core the app killed");
});

test("a quit during niwa's clean-up says what bunki waits for, and closing that window doesn't cut it short", async (t) => {
  const { work, home, layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  const cleaned = join(work, "cleaned");
  // The real bunki-core shows its page; once it has stopped, the stand-in
  // goes on as one with a make in flight does, past the app's usual limit.
  swapCore(t, (real) => `'${real}' "$@"\necho 'bunki-core: waiting for niwa to clean up'\nsleep 5\necho done > '${cleaned}'`);
  const { app, proc, exited } = await launch(t, env);
  const win = await app.firstWindow();
  await win.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });

  // Closed as a person does, through the window manager: closeWindow() may skip
  // the window's close event, when the app reads the place checked below.
  const [xwin] = await shownWindows(proc.pid, 1);
  await win.evaluate(() => {
    window.heardF4 = 0;
    window.addEventListener("keydown", (e) => { window.heardF4 += e.key === "F4" && !e.repeat ? 1 : 0; }, true);
  });
  xdo("windowactivate", "--sync", xwin);
  const presses = await pressUntilClosed({
    closed: () => win.isClosed(),
    active: () => activeWindow() === xwin,
    press: () => xdo("key", "alt+F4"),
    heard: () => win.evaluate(() => window.heardF4),
    waitFor,
  });
  const closedAt = Date.now();
  t.diagnostic(`the window closed after ${presses} Alt+F4`);
  const waiting = () => app.pages().find((p) => p.url().includes("/pages/core-stopped.html?"));
  assert.ok(await waitFor(() => waiting() !== undefined, 4_000), "no window says what bunki is waiting for");
  const text = await stoppedPageText(waiting());
  assert.ok(text.includes("Waiting for niwa to clean up"), `the window doesn't say what bunki waits for:\n${text}`);
  assert.deepEqual(readWindowRecord(home).places.map((p) => p.root), [layout.Workspace], "the closed window's place isn't written while the quit waits");
  assert.ok(!existsSync(cleaned), "the clean-up was over before the record was read");
  await app.closeWindow();
  const how = await Promise.race([exited, sleep(15_000).then(() => "timeout")]);
  t.diagnostic(`the app exited (${how}) ${Date.now() - closedAt} ms after its window closed`);
  assert.equal(how, 0, "the app didn't quit once the clean-up was done");
  assert.ok(existsSync(cleaned), "bunki-core was killed before the clean-up was done");
});

test("a second launch during niwa's clean-up opens the closed waiting window again, starts no second bunki-core and doesn't hold up the quit", async (t) => {
  const { work, home, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  // A failure during the clean-up would otherwise leave the stand-in running.
  t.after(() => killLeftovers(home));
  const cleaned = join(work, "cleaned");
  // As in the case above, with time for a second launch, and still well
  // inside the app's 12.5 seconds.
  swapCore(t, (real) => `'${real}' "$@"\necho 'bunki-core: waiting for niwa to clean up'\nsleep 8\necho done > '${cleaned}'`);
  const { app, exited } = await launch(t, env);
  const win = await app.firstWindow();
  await win.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });
  const cores = pids("bunki-core");
  assert.equal(cores.length, 1, "one bunki-core should be running");

  await app.closeWindow();
  const waiting = () => app.pages().find((p) => p.url().includes("/pages/core-stopped.html?"));
  assert.ok(await waitFor(() => waiting() !== undefined, 4_000), "no window says what bunki is waiting for");
  await app.closeWindow();
  assert.ok(await waitFor(() => waiting() === undefined, 2_000), "the waiting window didn't close");

  const status = await secondLaunch(t, env, 5_000);
  assert.notEqual(status, "timeout", "the second launch didn't exit within 5 seconds");
  assert.ok(await waitFor(() => waiting() !== undefined, 4_000), "the second launch didn't open the waiting window again");
  const text = await stoppedPageText(waiting());
  assert.ok(text.includes("Waiting for niwa to clean up"), `the window doesn't say what bunki waits for:\n${text}`);
  assert.deepEqual(pids("bunki-core"), cores, "the second launch changed which bunki-core runs");
  assert.ok(!existsSync(cleaned), "the clean-up was over before the window was checked");

  // This time the window stays open, and the app quits all the same.
  const how = await Promise.race([exited, sleep(15_000).then(() => "timeout")]);
  assert.equal(how, 0, "the app didn't quit once the clean-up was done");
  assert.ok(existsSync(cleaned), "bunki-core was killed before the clean-up was done");
});

test("a second launch over the task list brings the first window forward and starts no second bunki-core", async (t) => {
  const { env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  const { app, proc, exited } = await launch(t, env);
  const win = await app.firstWindow();
  await win.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });
  const cores = pids("bunki-core");
  assert.equal(cores.length, 1, "one bunki-core should be running");

  // The test can't reach the main process, and Electron's DevTools protocol
  // has no window-state commands, so the window is minimized through the X
  // server and its window manager, as a person would, and read back the
  // same way: a minimized window is unmapped, a restored one viewable.
  const xwin = appWindow(proc.pid);
  execFileSync("xdotool", ["windowminimize", "--sync", xwin]);
  assert.equal(mapState(xwin), "IsUnMapped", "the window manager didn't minimize the window");

  const status = await secondLaunch(t, env, 5_000);
  assert.notEqual(status, "timeout", "the second launch didn't exit within 5 seconds");
  assert.deepEqual(pids("bunki-core"), cores, "the second launch changed which bunki-core runs");
  assert.equal(await app.windowCount(), 1, "the second launch opened another window");
  assert.ok(
    await waitFor(() => mapState(xwin) === "IsViewable", 5_000),
    `the first window didn't come forward: its map state is ${mapState(xwin)}`,
  );
  assert.match(win.url(), /^http:\/\/127\.0\.0\.1:7471\//, "the first window left the task list");

  await closeAndCheckGone(t, app, exited);
});

test("a second launch over the tool-check page exits and starts nothing", async (t) => {
  const { env } = setUp(t, { withNiwa: false, kotoVersion: "0.56.0" });
  const { app, exited } = await launch(t, env);
  const win = await app.firstWindow();
  await win.locator("main table").waitFor({ state: "visible", timeout: 10_000 });

  const status = await secondLaunch(t, env, 5_000);
  assert.notEqual(status, "timeout", "the second launch didn't exit within 5 seconds");
  assert.equal(pgrep("bunki-core"), "", "a bunki-core started");
  assert.match(win.url(), /\/pages\/tool-check\.html\?/, "the first window left the tool-check page");
  assert.equal(await app.windowCount(), 1, "the app opened another window");

  await closeAndCheckGone(t, app, exited);
});

test("with port 7471 taken, the app says the port is busy and leaves nothing running", async (t) => {
  const { env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  const server = createServer();
  await new Promise((resolve, reject) => {
    server.once("error", reject);
    server.listen(7471, "127.0.0.1", resolve);
  });
  t.after(() => server.close());

  const { app, exited } = await launch(t, env);
  const win = await app.firstWindow();
  const text = await stoppedPageText(win);
  assert.ok(text.includes("Port 7471 is busy"), `the page doesn't name port 7471 as busy:\n${text}`);
  assert.equal(pgrep("bunki-core"), "", "a bunki-core is running");
  await sleep(1_000);
  assert.equal(pgrep("bunki-core"), "", "a bunki-core started after the busy-port page showed");

  await closeAndCheckGone(t, app, exited);
});

test("a bunki-core that exits 3 shows the stopped-core page with the status and its last error line as text", async (t) => {
  const { env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  const line = "bunki-core: stand-in failure <b>not bold</b>";
  swapCore(t, `echo 'an earlier line' >&2\necho '${line}' >&2\nexit 3`);

  const { app, exited } = await launch(t, env);
  const win = await app.firstWindow();
  const text = await stoppedPageText(win);
  assert.ok(text.includes("exited with status 3"), `the page doesn't give status 3:\n${text}`);
  assert.ok(text.includes(line), `the page doesn't show the last error line as text:\n${text}`);
  assert.equal(await win.locator("main b").count(), 0, "the error line became markup");
  assert.equal(pgrep("bunki-core"), "", "a bunki-core is running");

  await closeAndCheckGone(t, app, exited);
});

test(`a bunki-core that prints nothing is killed after ${startLimit} and the stopped-core page shows`, async (t) => {
  const { work, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  const pidFile = join(work, "stand-in.pid");
  // exec keeps the shell's pid, so the pid written is the one that sleeps.
  swapCore(t, `echo $$ > '${pidFile}'\nexec sleep 60`);

  const { app, exited } = await launch(t, env);
  const win = await app.firstWindow();
  const text = await stoppedPageText(win);
  assert.ok(text.includes(`within ${startLimit}`), `the page doesn't say bunki-core printed nothing in time:\n${text}`);
  assert.ok(existsSync(pidFile), "the stand-in bunki-core never ran");
  assert.ok(!alive(Number(readFileSync(pidFile, "utf8").trim())), "the silent bunki-core is still running");

  await closeAndCheckGone(t, app, exited);
});

test("a bunki-core killed while the task list shows is replaced by the stopped-core page", async (t) => {
  const { env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  const { app, exited } = await launch(t, env);
  const win = await app.firstWindow();
  await win.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });
  const cores = pids("bunki-core");
  assert.equal(cores.length, 1, "one bunki-core should be running");

  process.kill(cores[0], "SIGKILL");
  await win.waitForURL(/\/pages\/core-stopped\.html\?/, { timeout: 5_000 });
  const text = await stoppedPageText(win);
  assert.ok(text.includes("bunki-core stopped"), `the page doesn't say bunki-core stopped:\n${text}`);
  assert.ok(text.includes("SIGKILL"), `the page doesn't say how bunki-core ended:\n${text}`);
  await sleep(1_000);
  assert.equal(pgrep("bunki-core"), "", "a bunki-core started after the stopped-core page showed");

  await closeAndCheckGone(t, app, exited);
});

test("a healthy install whose niwa lists no tasks shows bunki-core's empty list", async (t) => {
  const { layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  const listing = join(layout.NiwaDir, "stdout.txt");
  const doc = JSON.parse(readFileSync(listing, "utf8"));
  doc.sessions = [];
  writeFileSync(listing, JSON.stringify(doc));

  const { app, exited } = await launch(t, env);
  const win = await app.firstWindow();
  await win.locator(".task-list .notice", { hasText: "No sessions yet." }).waitFor({ state: "visible", timeout: 10_000 });
  assert.match(win.url(), /^http:\/\/127\.0\.0\.1:7471\//, "the window isn't on bunki-core's page");
  // Overview says the same in place of its counts, and offers a way to start a
  // session.
  assert.equal((await win.locator(".main .overview .overview-lead").innerText()).trim(), "No sessions yet.");
  assert.equal(await win.locator(".main .overview h3").count(), 0, "Overview has a heading with no sessions");
  await win.locator(".main .overview button.primary", { hasText: "New session" }).waitFor({ state: "visible", timeout: 5_000 });

  await closeAndCheckGone(t, app, exited);
});

test("the window loads the exact address bunki-core prints, its start code and query included", async (t) => {
  const { work, layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  // bunki-core prints its address with a single-use start code as the
  // fragment. The stand-in runs the real bunki-core, puts a query before that
  // fragment, and records the line it prints; the rest of the output passes
  // through.
  const printedFile = join(work, "printed");
  swapCore(
    t,
    (real) =>
      `'${real}' "$@" | { IFS= read -r line; out="\${line%%#*}?view=all#\${line#*#}"; ` +
      `printf '%s\\n' "$out" > '${printedFile}'; printf '%s\\n' "$out"; exec cat; }`,
  );

  const { app, exited } = await launch(t, env);
  const win = await app.firstWindow();
  // The home is fresh, so the window holds no credential from an earlier
  // start: the list shows only if the start code reached the page.
  await win.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });
  const printed = readFileSync(printedFile, "utf8").trim();
  assert.match(printed, /^http:\/\/127\.0\.0\.1:7471\/\?view=all#[A-Za-z0-9_-]{43}$/, "bunki-core didn't print its link");
  // The page drops the spent code from the address bar and keeps the rest,
  // with the window's workspace added to the query.
  const kept = new URL(printed.slice(0, printed.indexOf("#")));
  kept.searchParams.set("workspace", layout.Workspace);
  assert.equal(win.url(), kept.href, "the window isn't on the address bunki-core printed");
  // One refresh of the list later the page hasn't changed it, so neither has
  // the window.
  await sleep(6_000);
  assert.equal(win.url(), kept.href, "the window's address changed");

  // An address on bunki-core's origin with its own query and fragment is
  // bunki-core's too: the window goes there, and the page, finding the code
  // in it spent, carries on with the credential it already holds.
  const workspace = encodeURIComponent(layout.Workspace);
  const again = `http://127.0.0.1:7471/?view=again&workspace=${workspace}#top`;
  await win.evaluate((href) => {
    window.location.href = href;
  }, again);
  await win.waitForURL(`http://127.0.0.1:7471/?view=again&workspace=${workspace}`, { timeout: 10_000 });
  await win.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });

  await closeAndCheckGone(t, app, exited);
});

test("outside links open in the default browser and the window stays on bunki-core", async (t) => {
  const { work, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  // A stand-in xdg-open, the program Electron runs to open the default
  // browser on Linux, records each address it's given and the XDG data and
  // cache folders it was started with. The app points its own at
  // ~/.config/bunki; the browser has to get the launcher's back.
  const browserDir = join(work, "browser");
  mkdirSync(browserDir);
  const opened = join(browserDir, "opened.log");
  const openedEnv = join(browserDir, "env.log");
  writeExec(
    join(browserDir, "xdg-open"),
    `printf '%s\\n' "$*" >> '${opened}'\nprintf '%s|%s\\n' "\${XDG_DATA_HOME-unset}" "\${XDG_CACHE_HOME-unset}" >> '${openedEnv}'`,
  );
  const userXdg = { XDG_DATA_HOME: join(work, "user-data"), XDG_CACHE_HOME: join(work, "user-cache") };
  const launchEnv = { ...env, ...userXdg, PATH: `${browserDir}:${env.PATH}` };
  const openedLines = () => (existsSync(opened) ? readFileSync(opened, "utf8").trim().split("\n") : []);

  const { app, exited } = await launch(t, launchEnv);
  const win = await app.firstWindow();
  await win.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });
  const home = win.url();
  assert.match(home, /^http:\/\/127\.0\.0\.1:7471\//);

  // Links as a conversation could hold them, put on bunki-core's page in a
  // box of their own above the rest, so each one is there to click.
  const links = {
    outside: { href: "https://example.com/bunki-test/outside" },
    blank: { href: "https://example.com/bunki-test/blank", target: "_blank" },
    port: { href: "http://127.0.0.1:7472/bunki-test" },
    file: { href: "file:///etc/hostname" },
    script: { href: "javascript:document.body.dataset.ran='yes'" },
    scheme: { href: "bunki-test-scheme:open" },
    mail: { href: "mailto:someone@example.com" },
  };
  const boxes = await win.evaluate((all) => {
    const box = document.createElement("div");
    box.style.cssText = "position:fixed;top:0;left:0;z-index:2147483647;background:#fff;padding:4px";
    for (const [id, { href, target }] of Object.entries(all)) {
      const a = document.createElement("a");
      a.id = `bunki-test-${id}`;
      a.href = href;
      a.textContent = id;
      a.style.display = "block";
      if (target) {
        a.target = target;
      }
      box.append(a);
    }
    document.body.append(box);
    return Object.fromEntries(
      Object.keys(all).map((id) => {
        const r = document.getElementById(`bunki-test-${id}`).getBoundingClientRect();
        return [id, { x: r.left + r.width / 2, y: r.top + r.height / 2 }];
      }),
    );
  }, links);
  // Clicks by mouse position, at places read before the first click, and
  // page reads by evaluate: once a navigation is cancelled, Playwright's
  // locators wait for it to finish, which it never does.
  const click = async (id) => {
    await win.mouse.click(boxes[id].x, boxes[id].y);
    await sleep(1_000);
    assert.equal(win.url(), home, `the window left bunki-core's page after the ${id} link`);
    assert.equal(await app.windowCount(), 1, `the ${id} link opened a second window`);
  };

  await click("outside");
  assert.ok(
    await waitFor(() => openedLines().includes(links.outside.href), 5_000),
    `the default browser didn't get the outside link: ${openedLines()}`,
  );
  await click("blank");
  assert.ok(
    await waitFor(() => openedLines().includes(links.blank.href), 5_000),
    `the default browser didn't get the target=_blank link: ${openedLines()}`,
  );
  const popup = "https://example.com/bunki-test/window-open";
  await win.evaluate((href) => {
    window.open(href);
  }, popup);
  assert.ok(await waitFor(() => openedLines().includes(popup), 5_000), `the default browser didn't get window.open's address`);
  assert.equal(await app.windowCount(), 1, "window.open opened a second window");
  assert.equal(win.url(), home, "window.open moved the window");
  const seenEnv = readFileSync(openedEnv, "utf8").trim().split("\n");
  assert.deepEqual(
    seenEnv,
    seenEnv.map(() => `${userXdg.XDG_DATA_HOME}|${userXdg.XDG_CACHE_HOME}`),
    "the default browser didn't get the launcher's XDG_DATA_HOME and XDG_CACHE_HOME",
  );

  // Refused: another port, a file outside the app, a script address, a
  // custom scheme and mail. The window stays; only http: and https:
  // addresses ever reach the browser.
  for (const id of ["port", "file", "script", "scheme", "mail"]) {
    await click(id);
  }
  for (const href of ["http://127.0.0.1:7472/", "file:///etc/hostname"]) {
    await win.evaluate((to) => {
      window.location.href = to;
    }, href);
    await sleep(1_000);
    assert.equal(win.url(), home, `the window went to ${href}`);
  }
  assert.equal(await win.evaluate(() => document.body.dataset.ran ?? "no"), "no", "the javascript: link ran");
  assert.equal(
    await win.evaluate(() => document.querySelectorAll(".task-list li button.task").length),
    1,
    "bunki-core's page is gone",
  );
  const notWeb = openedLines().filter((line) => !/^https?:\/\//.test(line));
  assert.deepEqual(notWeb, [], "a non-web address reached the default browser");

  await closeAndCheckGone(t, app, exited);
});

test("every permission the window asks for or checks is denied, writing to the clipboard aside", async (t) => {
  const { env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  // Chromium's stand-in camera and microphone, so a request for them gets as
  // far as asking for the permission on a machine with neither.
  const { app, exited } = await launch(t, env, ["--use-fake-device-for-media-stream"]);
  const win = await app.firstWindow();
  await win.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });

  const results = await win.evaluate(async () => {
    const out = {};
    for (const name of ["notifications", "geolocation", "camera", "microphone", "clipboard-read", "midi"]) {
      try {
        out[`check ${name}`] = (await navigator.permissions.query({ name })).state;
      } catch (err) {
        out[`check ${name}`] = `refused: ${err.name}`;
      }
    }
    out["request notifications"] = await Notification.requestPermission();
    out["request geolocation"] = await new Promise((resolve) =>
      navigator.geolocation.getCurrentPosition(
        () => resolve("granted"),
        (err) => resolve(err.code === err.PERMISSION_DENIED ? "denied" : `error ${err.code}`),
        { timeout: 5_000 },
      ),
    );
    for (const [name, constraints] of [
      ["camera", { video: true }],
      ["microphone", { audio: true }],
    ]) {
      try {
        const stream = await navigator.mediaDevices.getUserMedia(constraints);
        stream.getTracks().forEach((track) => track.stop());
        out[`request ${name}`] = "granted";
      } catch (err) {
        out[`request ${name}`] = err.name;
      }
    }
    try {
      await navigator.clipboard.readText();
      out["request clipboard-read"] = "granted";
    } catch (err) {
      out["request clipboard-read"] = err.name;
    }
    return out;
  });
  const want = {
    "check notifications": "denied",
    "check geolocation": "denied",
    "check camera": "denied",
    "check microphone": "denied",
    "check clipboard-read": "denied",
    "check midi": "denied",
    "request notifications": "denied",
    "request geolocation": "denied",
    "request camera": "NotAllowedError",
    "request microphone": "NotAllowedError",
    "request clipboard-read": "NotAllowedError",
  };
  assert.deepEqual(results, want, "a permission wasn't denied");

  await closeAndCheckGone(t, app, exited);
});

test("with ELECTRON_RUN_AS_NODE set, the installed app still runs as bunki, not as Node", async (t) => {
  const { work, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  const marker = join(work, "ran-as-node");
  const script = `require("fs").writeFileSync(${JSON.stringify(marker)}, "node"); process.exit(7)`;
  let started;
  try {
    started = await launch(t, { ...env, ELECTRON_RUN_AS_NODE: "1" }, ["-e", script]);
  } catch (err) {
    assert.ok(!existsSync(marker), "the app ran its arguments as a Node script");
    throw err;
  }
  const { app, exited } = started;
  const win = await app.firstWindow();
  await win.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });
  assert.ok(!existsSync(marker), "the app ran its arguments as a Node script");

  await closeAndCheckGone(t, app, exited);
});

test("a 500-item conversation scrolls from its first item to its last with every item drawn", async (t) => {
  const items = 500;
  const { layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0", items });
  // bunki-core reads the harness's records from CLAUDE_CONFIG_DIR, which the
  // launcher environment passes on to it.
  const { app, exited } = await launch(t, { ...env, CLAUDE_CONFIG_DIR: layout.ClaudeHome });
  const win = await app.firstWindow();
  const task = win.locator(".task-list li button.task").first();
  await task.waitFor({ state: "visible", timeout: 10_000 });
  assert.equal((await task.locator(".task-name").textContent())?.trim(), layout.TaskName);
  await pressWhenStill(task);
  const shown = win.locator(".conversation ol.items > li[data-item]");
  // The conversation reads oldest first: it opens on its latest window, the
  // record's last items with the latest at the bottom, and Earlier messages
  // over them. Each press loads the window before the earliest one shown,
  // above it, until the record's start, where the control goes.
  await shown.last().filter({ hasText: `Item ${String(items).padStart(4, "0")} of ${String(items).padStart(4, "0")}` }).waitFor({ state: "attached", timeout: 15_000 });
  const opened = await shown.count();
  assert.ok(opened < items, `the page opened on all ${opened} items, not a recent window`);
  const earlier = win.locator(".conversation .earlier-control button");
  for (let reads = 0; (await earlier.count()) > 0; reads++) {
    assert.ok(reads < items, "Earlier messages never reached the record's start");
    const before = await shown.count();
    await earlier.click();
    await shown.nth(before).waitFor({ state: "attached", timeout: 15_000 });
  }
  assert.equal(await shown.count(), items, "the page doesn't hold every item");

  // Each item in order is brought into view, given a frame to draw, and
  // checked: it's the item that belongs there, its box isn't empty and lies
  // inside the window, and the page at its middle is the item.
  const problems = await win.evaluate(async (n) => {
    const pad = (i) => String(i).padStart(4, "0");
    const nextFrame = () =>
      new Promise((resolve) => {
        const timer = setTimeout(resolve, 200);
        requestAnimationFrame(() => {
          clearTimeout(timer);
          resolve();
        });
      });
    const lis = [...document.querySelectorAll(".conversation ol.items > li[data-item]")];
    const found = [];
    for (let i = 0; i < lis.length; i++) {
      const li = lis[i];
      const want = `Item ${pad(i + 1)} of ${pad(n)}`;
      li.scrollIntoView({ block: "nearest" });
      await nextFrame();
      const box = li.getBoundingClientRect();
      if (!li.innerText.includes(want)) {
        found.push(`item ${i + 1} reads ${JSON.stringify(li.innerText)}, not ${want}`);
      }
      if (box.width <= 0 || box.height <= 0) {
        found.push(`item ${i + 1} has an empty box`);
        continue;
      }
      if (box.top < 0 || box.bottom > window.innerHeight + 1 || box.left < 0 || box.right > window.innerWidth + 1) {
        found.push(`item ${i + 1} isn't inside the window after scrolling to it`);
      }
      const hit = document.elementFromPoint(box.left + box.width / 2, box.top + box.height / 2);
      if (hit === null || !li.contains(hit)) {
        found.push(`item ${i + 1} isn't what the window shows at its place`);
      }
    }
    return found;
  }, items);
  assert.deepEqual(problems, [], "the conversation didn't scroll through every item");

  await closeAndCheckGone(t, app, exited);
});

/** bunki-core's data folder in a home whose launcher sets no XDG_CONFIG_HOME. */
const coreDataDir = (home) => join(home, ".config", "bunki", "core");

/**
 * The command the plugin's hooks.json under dataDir gives the harness for a
 * permission request, checked for the shape bunki-core writes: one
 * PermissionRequest command hook, for every tool, with a 2,760-second
 * timeout.
 */
function hookCommand(dataDir) {
  const doc = JSON.parse(readFileSync(join(dataDir, "plugin", "hooks", "hooks.json"), "utf8"));
  const entries = doc.hooks?.PermissionRequest;
  assert.equal(entries?.length, 1, `hooks.json holds no single PermissionRequest entry: ${JSON.stringify(doc)}`);
  assert.equal(entries[0].matcher, "*", "the hook isn't for every tool");
  assert.equal(entries[0].hooks?.length, 1, "the PermissionRequest entry doesn't hold one hook");
  const [hook] = entries[0].hooks;
  assert.equal(hook.type, "command");
  assert.equal(hook.timeout, 2760);
  return hook.command;
}

/** Raises a permission request for a Bash call in session (raiseCall). */
function raiseRequest(t, dataDir, dir, session, command) {
  return raiseCall(t, dataDir, dir, session, "Bash", { command });
}

/**
 * Raises a permission request for a call of tool in session, as the harness
 * does: the exact command from hooks.json, run through sh -c from dir with
 * the request on its standard input. Returns what it has printed so far and
 * a promise of how it ended.
 */
function raiseCall(t, dataDir, dir, session, tool, toolInput) {
  const input = JSON.stringify({
    session_id: session,
    transcript_path: "/somewhere/transcript.jsonl",
    cwd: "/somewhere",
    hook_event_name: "PermissionRequest",
    tool_name: tool,
    tool_input: toolInput,
  });
  const child = spawn("sh", ["-c", hookCommand(dataDir)], { cwd: dir, stdio: ["pipe", "pipe", "ignore"] });
  let out = "";
  child.stdout.setEncoding("utf8");
  child.stdout.on("data", (chunk) => {
    out += chunk;
  });
  const done = new Promise((resolve) => child.once("close", (code, signal) => resolve({ code, signal, out })));
  child.stdin.end(input);
  t.after(async () => {
    if (child.exitCode === null && child.signalCode === null) {
      child.kill("SIGKILL");
    }
    await done;
  });
  return { done, output: () => out };
}

// STILL_MS is how long a permission card, a row or an entry has to have stayed
// in place before it's clicked: SETTLE_MS in ui/src/cardPlace.tsx, for which a
// card drops clicks after it appears or moves, and a row or an entry after it
// moves or appears where another button just was, and a Copy after either, and the
// message box's arrow after it appears, and a margin. Raise it with that.
const STILL_MS = 700 + 200;

/**
 * Presses a button as a person would, once it has been in place long enough to
 * take a click. It's for one that may have come or moved by itself. A row that has
 * just appeared takes a click at once, unless another button stood there less
 * than 700 ms before, and a test can't tell whether one did. What the person's
 * own press or key brings takes a click at once, so the tests click there without this. Fails if the
 * button keeps moving for 10 seconds.
 */
async function pressWhenStill(button) {
  // Here rather than at the click, since a scroll starts a card's wait again.
  await button.scrollIntoViewIfNeeded({ timeout: 10_000 });
  const end = Date.now() + 10_000;
  let at = "";
  let since = Date.now();
  while (Date.now() - since < STILL_MS) {
    assert.ok(Date.now() < end, `the button didn't stay in place for ${STILL_MS} ms, so it wasn't pressed`);
    const now = JSON.stringify(await button.boundingBox());
    if (now !== at) {
      at = now;
      since = Date.now();
    }
    await sleep(50);
  }
  await button.click();
}

/** Presses a button on a permission card once the card has been in place long enough. */
async function pressOnCard(card, name) {
  await pressWhenStill(card.getByRole("button", { name }));
}

/** Waits up to ms for a raised request's hook to end; fails if it doesn't. */
async function hookEnded(hook, ms) {
  const how = await Promise.race([hook.done, sleep(ms).then(() => "timeout")]);
  assert.notEqual(how, "timeout", `the hook was still running ${ms} ms on, having printed ${JSON.stringify(hook.output())}`);
  return how;
}

/**
 * Writes the fixture session's status record in the harness's home, as the
 * harness does: status, and what it waits for (null for none).
 */
function processRecord(layout, status, waitingFor) {
  const dir = join(layout.ClaudeHome, "sessions");
  mkdirSync(dir, { recursive: true });
  writeFileSync(
    join(dir, `${layout.FixturePID}.json`),
    JSON.stringify({
      pid: layout.FixturePID,
      sessionId: layout.SessionID,
      status,
      waitingFor,
      cwd: "/somewhere",
      kind: "interactive",
      startedAt: 1_800_000_000_000,
      version: "2.1.0",
    }),
  );
}

/** The fake niwa's runs so far, each as calls.log records it. */
function niwaCalls(layout) {
  const log = join(layout.NiwaDir, "calls.log");
  return existsSync(log)
    ? readFileSync(log, "utf8")
        .split("\n")
        .filter((l) => l !== "")
        .map((l) => JSON.parse(l))
    : [];
}

test("a permission request shows as a card in the window and Allow once, Deny and Decline and send reach its hook", async (t) => {
  const { work, home, layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  // bunki-core reads the harness's records from CLAUDE_CONFIG_DIR, which the
  // launcher environment passes on to it.
  const { app, exited } = await launch(t, { ...env, CLAUDE_CONFIG_DIR: layout.ClaudeHome });
  const win = await app.firstWindow();
  const task = win.locator(".task-list li button.task").first();
  await task.waitFor({ state: "visible", timeout: 10_000 });
  await pressWhenStill(task);

  // The data folder holds the plugin, hook-path and, while bunki-core runs,
  // hook.sock, beside lock and held/; makes/ comes with the first make.
  const dataDir = coreDataDir(home);
  assert.ok(await waitFor(() => existsSync(join(dataDir, "hook.sock")), 10_000), "bunki-core made no hook.sock");
  const entries = readdirSync(dataDir).sort();
  for (const want of ["held", "hook-path", "hook.sock", "lock", "plugin"]) {
    assert.ok(entries.includes(want), `the data folder lacks ${want}: ${entries}`);
  }
  const allowed = ["held", "hook-path", "hook.sock", "lock", "makes", "plugin"];
  assert.deepEqual(
    entries.filter((e) => !allowed.includes(e)),
    [],
    "the data folder holds something besides lock, held/, makes/, plugin/, hook-path and hook.sock",
  );
  assert.ok(statSync(join(dataDir, "hook.sock")).isSocket(), "hook.sock isn't a socket");
  assert.equal(
    readFileSync(join(dataDir, "hook-path"), "utf8").trim(),
    join(dirname(appPath), "resources", "bunki-core"),
    "hook-path doesn't name the app's bunki-core",
  );

  const card = win.locator(".permission-card");
  const lines = win.locator(".conversation .permission-line");
  const waitingMark = win.locator(".task-list li button.task .mark.mark-asks");
  const waitingWord = win.locator(".task-list li button.task .state-word.mark-asks");

  // Allow once: the hook prints the allow line and exits 0, the card goes
  // and the conversation gains an allowed line.
  processRecord(layout, "waiting", "permission prompt");
  let hook = raiseRequest(t, dataDir, work, layout.SessionID, "make lint");
  const raisedAt = Date.now();
  await card.waitFor({ state: "visible", timeout: 10_000 });
  await waitingMark.waitFor({ state: "visible", timeout: 5_000 });
  t.diagnostic(`the card and the Waiting mark showed ${Date.now() - raisedAt} ms after the request was raised`);
  assert.equal((await waitingWord.innerText()).trim(), "Waiting on you");
  // The count over the list says one session waits, as many as the rows that
  // read so, and no heading in the list counts them again.
  await win.locator(".rail-waiting .rail-count").waitFor({ state: "visible", timeout: 5_000 });
  const counted = await win.evaluate(() => ({
    rows: document.querySelectorAll(".task-list li button.task .state-word.mark-asks").length,
    count: document.querySelector(".rail-waiting .rail-count")?.textContent ?? "",
    headings: [...document.querySelectorAll(".task-list h2")].filter((h) => /\d+ waiting on you/i.test(h.textContent ?? "")).length,
  }));
  assert.equal(counted.rows, 1, "the Waiting session isn't the one row that says so");
  assert.equal(counted.count, "1", "the count isn't the number of sessions that wait");
  assert.equal(counted.headings, 0, "a heading in the list counts what waits again");
  assert.equal((await card.locator(".label").textContent()).trim(), "Asks permission to run a command:");
  assert.equal((await card.locator("pre.text").innerText()).trim(), "make lint");
  await pressOnCard(card, "Allow once");
  let how = await hookEnded(hook, 5_000);
  assert.deepEqual(how, { code: 0, signal: null, out: `${layout.AllowLine}\n` }, "Allow once didn't reach the hook");
  await card.waitFor({ state: "detached", timeout: 10_000 });
  await lines.filter({ hasText: "Allowed a command: make lint" }).waitFor({ state: "visible", timeout: 10_000 });
  processRecord(layout, "idle", null);

  // Deny: the deny line, and a denied line.
  processRecord(layout, "waiting", "permission prompt");
  hook = raiseRequest(t, dataDir, work, layout.SessionID, "make deploy");
  await card.waitFor({ state: "visible", timeout: 10_000 });
  assert.equal((await card.locator("pre.text").innerText()).trim(), "make deploy");
  await pressOnCard(card, "Deny");
  how = await hookEnded(hook, 5_000);
  assert.deepEqual(how, { code: 0, signal: null, out: `${layout.DenyLine}\n` }, "Deny didn't reach the hook");
  await card.waitFor({ state: "detached", timeout: 10_000 });
  await lines.filter({ hasText: "Denied a command: make deploy" }).waitFor({ state: "visible", timeout: 10_000 });
  processRecord(layout, "idle", null);

  // Decline and send: the arrow holds the message, which stands at the
  // conversation's end with the button. niwa retasks without --interrupt, the card goes
  // within 5 seconds, the box says the request was declined, the
  // conversation gains a declined line and the hook exits 0 with no output.
  processRecord(layout, "waiting", "permission prompt");
  hook = raiseRequest(t, dataDir, work, layout.SessionID, "make release");
  await card.waitFor({ state: "visible", timeout: 10_000 });
  const box = win.locator("form.message-box");
  const message = "Skip the release; tag it tomorrow.";
  await box.locator("textarea#message-text").fill(message);
  await box.getByRole("button", { name: "Send", exact: true }).click();
  const held = win.locator(".conversation-own .held");
  await held.locator(".text", { hasText: message }).waitFor({ state: "visible", timeout: 10_000 });
  assert.equal(niwaCalls(layout).filter((c) => c.args[0] === "retask").length, 0, "the message went before anything was declined");
  await pressWhenStill(held.getByRole("button", { name: "Decline and send" }));
  const sentAt = Date.now();
  await card.waitFor({ state: "detached", timeout: 5_000 }).catch(async (err) => {
    throw new Error(
      `${err.message}\nthe message box read: ${await box.innerText()}\nniwa ran: ${JSON.stringify(niwaCalls(layout).map((c) => c.args))}`,
    );
  });
  t.diagnostic(`the card went ${Date.now() - sentAt} ms after Decline and send`);
  assert.ok(Date.now() - sentAt <= 5_000, "the card stayed more than 5 seconds after Decline and send");
  const declined = box.locator(".sent .cut-text", { hasText: "The permission request was declined by this message." });
  await declined.waitFor({ state: "visible", timeout: 5_000 });
  assert.ok(await declined.evaluate((el) => el.scrollHeight <= el.clientHeight), "the notice is cut, so the sentence may not show");
  how = await hookEnded(hook, 5_000);
  assert.deepEqual(how, { code: 0, signal: null, out: "" }, "the declined request's hook didn't exit 0 with no output");
  await lines.filter({ hasText: "Request to run a command declined by your message: make release" }).waitFor({ state: "visible", timeout: 10_000 });
  const retasks = niwaCalls(layout).filter((c) => c.args[0] === "retask");
  assert.deepEqual(
    retasks.map((c) => c.args),
    [["retask", "--json", "--", layout.SessionID, message]],
    "Decline and send didn't run one retask without --interrupt",
  );
  processRecord(layout, "idle", null);

  // A request still held when the window closes: the hook ends with exit 0
  // and no output within the quit limit, so the request stands in the
  // session, and the process checks don't count it.
  processRecord(layout, "waiting", "permission prompt");
  hook = raiseRequest(t, dataDir, work, layout.SessionID, "make clean");
  await card.waitFor({ state: "visible", timeout: 10_000 });
  const closedAt = Date.now();
  await closeAndCheckGone(t, app, exited);
  how = await hookEnded(hook, Math.max(0, closedAt + 5_000 - Date.now()));
  t.diagnostic(`the held request's hook ended ${Date.now() - closedAt} ms after the window closed`);
  assert.deepEqual(how, { code: 0, signal: null, out: "" }, "the held request's hook didn't exit 0 with no output on quit");
  assert.ok(!existsSync(join(dataDir, "hook.sock")), "hook.sock outlived bunki-core");
});

/**
 * Adds count items to the record that setUp's items wrote, from item from on,
 * each reading "Item 0051, just written": a prompt and a closing message in
 * turn, as the first ones. after is what stands behind the number instead.
 */
function appendItems(layout, from, count, after = ", just written") {
  const projects = join(layout.ClaudeHome, "projects");
  const name = readdirSync(projects, { recursive: true }).find((f) => String(f).endsWith(`${layout.SessionID}.jsonl`));
  assert.ok(name !== undefined, "the fixture session has no record");
  const uuid = (i) => `b0000000-0000-4000-8000-${String(i).padStart(12, "0")}`;
  let lines = "";
  for (let i = from; i < from + count; i++) {
    const text = `Item ${String(i).padStart(4, "0")}${after}`;
    const prompt = i % 2 === 1;
    lines += `${JSON.stringify({
      type: prompt ? "user" : "assistant",
      uuid: uuid(i),
      parentUuid: uuid(i - 1),
      sessionId: layout.SessionID,
      timestamp: new Date(Date.UTC(2026, 10, 30, 10, 0, i)).toISOString(),
      isSidechain: false,
      ...(prompt ? { origin: { kind: "human" } } : {}),
      message: prompt ? { role: "user", content: text } : { role: "assistant", content: [{ type: "text", text }] },
    })}\n`;
  }
  appendFileSync(join(projects, String(name)), lines);
}

test("a conversation opens on its last message over the box, which stays put, and scrolled up nothing that arrives moves the line being read", async (t) => {
  const items = 50;
  const { work, home, layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0", items });
  const { app, exited } = await launch(t, { ...env, CLAUDE_CONFIG_DIR: layout.ClaudeHome });
  const win = await app.firstWindow();
  const cdp = await win.context().newCDPSession(win);
  // High enough for a request and a question to show whole, one over the other.
  await cdp.send("Emulation.setDeviceMetricsOverride", { width: 1200, height: 1000, deviceScaleFactor: 1, mobile: false });
  const task = win.locator(".task-list li button.task").first();
  await task.waitFor({ state: "visible", timeout: 10_000 });
  await pressWhenStill(task);
  const dataDir = coreDataDir(home);
  assert.ok(await waitFor(() => existsSync(join(dataDir, "hook.sock")), 10_000), "bunki-core made no hook.sock");
  const shown = win.locator(".conversation ol.items > li[data-item]");
  const item = (text) => shown.filter({ hasText: text });
  await item("Item 0050 of 0050").waitFor({ state: "visible", timeout: 15_000 });

  // Where the column, its first and last item and the box's field and Send
  // stand, and how far the column is from its end.
  const places = () =>
    win.evaluate(() => {
      const at = (el) => {
        const { top, bottom } = el.getBoundingClientRect();
        return { top, bottom };
      };
      const column = document.querySelector(".conversation-column");
      const lis = document.querySelectorAll(".conversation ol.items > li[data-item]");
      const form = document.querySelector("form.message-box");
      return {
        column: at(column),
        first: at(lis[0]),
        last: at(lis[lis.length - 1]),
        box: at(form),
        field: at(form.querySelector("textarea")),
        send: at(form.querySelector("button[type=submit]")),
        toEnd: column.scrollHeight - column.clientHeight - column.scrollTop,
      };
    });
  const opened = await places();
  // Directly over it: less than an item's height lies between the two.
  const gap = opened.box.top - opened.last.bottom;
  assert.ok(gap >= 0 && gap < opened.last.bottom - opened.last.top, `the last message ends ${gap} pixels over the box: ${JSON.stringify(opened)}`);
  const boxStays = async (when) => {
    const now = await places();
    for (const part of ["field", "send"]) {
      assert.ok(
        Math.abs(now[part].top - opened[part].top) < 1 && Math.abs(now[part].bottom - opened[part].bottom) < 1,
        `the box's ${part} moved ${when}: ${JSON.stringify(opened[part])}, then ${JSON.stringify(now[part])}`,
      );
    }
    return now;
  };

  const earlier = win.locator(".conversation .earlier-control button");
  for (let reads = 0; (await earlier.count()) > 0; reads++) {
    assert.ok(reads < items, "Earlier messages never reached the record's start");
    const before = await shown.count();
    await earlier.click();
    await shown.nth(before).waitFor({ state: "attached", timeout: 15_000 });
  }
  assert.equal(await shown.count(), items, "the page doesn't hold every item");
  const scrollTo = (part) =>
    win.evaluate(async (share) => {
      const column = document.querySelector(".conversation-column");
      column.scrollTop = (column.scrollHeight - column.clientHeight) * share;
      // Two frames: the scroll's event, then what the page draws for it.
      await new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)));
    }, part);
  for (const part of [0.75, 0.5, 0.25, 0, 1]) {
    await scrollTo(part);
    const now = await boxStays(`with the conversation scrolled to ${part * 100}%`);
    if (part === 0) {
      const over = now.first.top - now.column.top;
      assert.ok(over >= 0 && over < now.first.bottom - now.first.top, `the first message isn't at the top once scrolled there: ${JSON.stringify(now)}`);
    }
  }

  // At the end the view follows what arrives.
  const card = win.locator(".permission-card");
  const question = win.locator(".question-card:not(.question-done)");
  const asked = { questions: [{ question: "Which one?", header: "Pick", options: [{ label: "The first" }, { label: "The second" }], multiSelect: false }] };
  const inView = async (what, when) => {
    const at = await what.boundingBox();
    const now = await boxStays(when);
    assert.ok(at !== null && at.y >= now.column.top - 1 && at.y + at.height <= now.column.bottom + 1, `it isn't in view ${when}: ${JSON.stringify(at)} in ${JSON.stringify(now.column)}`);
  };
  appendItems(layout, 51, 2);
  await item("Item 0052, just written").waitFor({ state: "visible", timeout: 15_000 });
  await inView(item("Item 0052, just written"), "as items arrived");
  processRecord(layout, "waiting", "permission prompt");
  let request = raiseRequest(t, dataDir, work, layout.SessionID, "make lint");
  await card.waitFor({ state: "visible", timeout: 10_000 });
  await inView(card, "as a permission request arrived");
  await pressOnCard(card, "Deny");
  assert.deepEqual(await hookEnded(request, 5_000), { code: 0, signal: null, out: `${layout.DenyLine}\n` }, "Deny didn't reach the hook");
  await card.waitFor({ state: "detached", timeout: 10_000 });
  processRecord(layout, "waiting", "input needed");
  let asks = raiseCall(t, dataDir, work, layout.SessionID, "AskUserQuestion", asked);
  await question.waitFor({ state: "visible", timeout: 10_000 });
  await inView(question, "as a question arrived");
  await pressOnCard(question, "Dismiss");
  assert.deepEqual(await hookEnded(asks, 5_000), { code: 0, signal: null, out: "" }, "Dismiss didn't end the question's hook with no output");
  await question.waitFor({ state: "detached", timeout: 10_000 });
  // The question then stands in the session, which the hand-off notice says.
  const notice = win.locator("section.hand-off");
  await notice.waitFor({ state: "visible", timeout: 10_000 });
  await inView(notice, "as a notice arrived");
  processRecord(layout, "idle", null);
  await notice.waitFor({ state: "detached", timeout: 10_000 });

  // Scrolled up, the first item wholly in view is the line being read. Its
  // place is read on every frame while ten items, a request and a question
  // arrive.
  await scrollTo(0.5);
  const newest = win.locator(".to-newest button");
  await newest.filter({ hasText: "Newest messages" }).waitFor({ state: "visible", timeout: 5_000 });
  await win.evaluate(() => {
    const top = document.querySelector(".conversation-column").getBoundingClientRect().top;
    const line = [...document.querySelectorAll(".conversation ol.items > li[data-item]")].find((li) => li.getBoundingClientRect().top >= top);
    const from = line.getBoundingClientRect().top;
    const id = line.getAttribute("data-item");
    window.readSeen = { moved: 0, frames: 0 };
    const look = () => {
      const now = document.querySelector(`.conversation li[data-item="${id}"]`);
      const moved = now === null ? Infinity : Math.abs(now.getBoundingClientRect().top - from);
      window.readSeen.moved = Math.max(window.readSeen.moved, moved);
      window.readSeen.frames += 1;
      requestAnimationFrame(look);
    };
    look();
  });
  const lineStays = async (when) => {
    const before = await win.evaluate(() => window.readSeen.frames);
    assert.ok(await waitFor(async () => (await win.evaluate(() => window.readSeen.frames)) > before + 1, 5_000), "the window drew no frames");
    const { moved } = await win.evaluate(() => window.readSeen);
    assert.ok(moved < 1, `the line being read moved ${moved} pixels ${when}`);
    await boxStays(`${when}, scrolled up`);
  };
  for (let i = 53; i < 63; i++) {
    appendItems(layout, i, 1);
    await item(`Item ${String(i).padStart(4, "0")}, just written`).waitFor({ state: "attached", timeout: 15_000 });
  }
  await lineStays("as ten items arrived");
  assert.equal((await newest.innerText()).trim(), "Newest messages");
  processRecord(layout, "waiting", "permission prompt");
  request = raiseRequest(t, dataDir, work, layout.SessionID, "make deploy");
  await card.waitFor({ state: "attached", timeout: 10_000 });
  await newest.filter({ hasText: "Waiting on you" }).waitFor({ state: "visible", timeout: 5_000 });
  await lineStays("as a request arrived");
  asks = raiseCall(t, dataDir, work, layout.SessionID, "AskUserQuestion", asked);
  await question.waitFor({ state: "attached", timeout: 10_000 });
  await lineStays("as a question arrived");
  assert.equal((await newest.innerText()).trim(), "Waiting on you");

  // The button drops presses until it has been there as long as a card has to.
  await sleep(STILL_MS);
  await newest.click();
  const requestShows = () => win.evaluate(() => {
    const { top, bottom } = document.querySelector(".conversation-column").getBoundingClientRect();
    const start = document.querySelector(".permission-card").getBoundingClientRect().top;
    return start >= top - 1 && start < bottom;
  });
  assert.ok(await waitFor(requestShows, 5_000), "the button didn't bring the request into view");
  await boxStays("as the button was pressed");
  // Neither card has been seen. When everything from the request's start on
  // fits, the end shows. Otherwise the request shows from its start, so that
  // it's read before its buttons are reached.
  const went = await win.evaluate(() => {
    const column = document.querySelector(".conversation-column");
    const { top, bottom } = column.getBoundingClientRect();
    const last = (name) => {
      const buttons = document.querySelectorAll(`${name} button`);
      const at = buttons[buttons.length - 1].getBoundingClientRect();
      return { top: at.top - top, under: bottom - at.bottom };
    };
    const start = document.querySelector(".permission-card").getBoundingClientRect().top - top;
    return {
      height: column.clientHeight,
      needs: column.scrollHeight - column.scrollTop - start,
      start,
      toEnd: column.scrollHeight - column.clientHeight - column.scrollTop,
      request: last(".permission-card"),
      question: last(".question-card:not(.question-done)"),
      button: document.querySelector(".to-newest button")?.textContent.trim() ?? null,
    };
  });
  const saw = JSON.stringify(went);
  if (went.needs <= went.height) {
    assert.ok(went.toEnd <= 1, `both cards fit, and the button left the conversation short of its end: ${saw}`);
  } else {
    assert.ok(Math.abs(went.start) <= 1, `the cards don't fit, and the button didn't show the request from its start: ${saw}`);
  }
  // The button stays while a card's last button is still under the column's
  // edge, and goes with the last of them. How tall the cards are, and so which
  // of the two it is, depends on the fonts here.
  assert.ok(went.request.top >= -1 && went.request.under >= -1, `the request's last button isn't in view after the button was pressed: ${saw}`);
  assert.ok(went.question.top >= -1, `the question's last button is over the view after the button was pressed: ${saw}`);
  assert.equal(went.button, went.question.under >= -1 ? null : "Waiting on you", `the button doesn't say whether a card's last button is out of view: ${saw}`);
  assert.equal(request.output() + asks.output(), "", "going to the end answered something");

  await closeAndCheckGone(t, app, exited);
});

/** The characters a card shows of a request's text before Show all. */
const CARD_SHOWS = 2_000;

/**
 * Presses the pointer twice on the card's Show all, without moving it, in a
 * window width pixels wide. Says which of the card's buttons stand under any
 * point of Show all's old place, which moved up from where they stood, and how
 * many presses the page got.
 */
async function showAllTwice(win, card, width) {
  const cdp = await win.context().newCDPSession(win);
  await cdp.send("Emulation.setDeviceMetricsOverride", { width, height: 900, deviceScaleFactor: 1, mobile: false });
  assert.equal(await win.evaluate(() => window.innerWidth), width, "the window didn't take the width");
  // Where the buttons stood is read at the first press, since pressOnCard scrolls.
  await card.getByRole("button", { name: "Show all" }).evaluate((button) => {
    const seen = { presses: 0 };
    window.showAllSeen = seen;
    window.addEventListener("pointerdown", () => {
      seen.presses += 1;
      if (seen.presses === 1) {
        const { x, y, width, height } = button.getBoundingClientRect();
        seen.at = { x, y, width, height };
        seen.tops = [...document.querySelectorAll(".permission-card .actions button")].map((b) => b.getBoundingClientRect().top);
      }
    }, true);
  });
  await pressOnCard(card, "Show all");
  const at = await win.evaluate(() => window.showAllSeen.at);
  const x = at.x + at.width / 2;
  const y = at.y + at.height / 2;
  await win.locator(".permission-allow:not([disabled])").waitFor({ state: "visible", timeout: 5_000 });
  const under = await win.evaluate((box) => {
    const found = new Set();
    for (let px = box.x + 1; px < box.x + box.width; px += 2) {
      for (let py = box.y + 1; py < box.y + box.height; py += 2) {
        const hit = document.elementFromPoint(px, py)?.closest("button:not([disabled])");
        if (hit !== null && hit !== undefined) {
          found.add(hit.textContent);
        }
      }
    }
    return [...found].sort();
  }, at);
  const rose = await win.evaluate(() => {
    const buttons = [...document.querySelectorAll(".permission-card .actions button")];
    return buttons.filter((b, i) => b.getBoundingClientRect().top < window.showAllSeen.tops[i] - 1).map((b) => b.textContent);
  });
  await win.mouse.click(x, y);
  const presses = await win.evaluate(() => window.showAllSeen.presses);
  await cdp.detach();
  return { under, rose, presses };
}

test("a second click where Show all was reaches neither Allow once nor Deny, however wide the window", async (t) => {
  const { work, home, layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  const { app, exited } = await launch(t, { ...env, CLAUDE_CONFIG_DIR: layout.ClaudeHome });
  const win = await app.firstWindow();
  const task = win.locator(".task-list li button.task").first();
  await task.waitFor({ state: "visible", timeout: 10_000 });
  await pressWhenStill(task);
  const dataDir = coreDataDir(home);
  assert.ok(await waitFor(() => existsSync(join(dataDir, "hook.sock")), 10_000), "bunki-core made no hook.sock");

  // One character past what the card shows, on a line short enough that it
  // adds no row: the buttons then have only the "(shortened)" line's room to
  // move up into. Without that room kept, both would move up to where Show all
  // was. The card's own guard then only pushes them just clear of the pointer,
  // so the second click alone wouldn't show it: where they stand does.
  const command = `${"echo line\n".repeat(199)}echo ok\npwd`;
  assert.equal(command.length, CARD_SHOWS + 1);
  const card = win.locator(".permission-card");
  for (const width of [1280, 960, 720, 640, 480]) {
    processRecord(layout, "waiting", "permission prompt");
    const hook = raiseRequest(t, dataDir, work, layout.SessionID, command);
    await card.waitFor({ state: "visible", timeout: 10_000 });
    const nothingMoved = { under: [], rose: [], presses: 2 };
    assert.deepEqual(await showAllTwice(win, card, width), nothingMoved, `the card after two presses, at ${width} pixels`);
    await sleep(500);
    assert.equal(hook.output(), "", `the second click answered the request at ${width} pixels`);
    // The request still stands, and Deny itself still answers it.
    await pressOnCard(card, "Deny");
    const how = await hookEnded(hook, 5_000);
    assert.deepEqual(how, { code: 0, signal: null, out: `${layout.DenyLine}\n` }, `Deny didn't reach the hook at ${width} pixels`);
    await card.waitFor({ state: "detached", timeout: 10_000 });
    processRecord(layout, "idle", null);
  }
  await closeAndCheckGone(t, app, exited);
});

test("a task waiting on a question shows the hand-off notice, and Copy puts exactly its attach command on the clipboard", async (t) => {
  const { layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  processRecord(layout, "waiting", "input needed");
  const { app, exited } = await launch(t, { ...env, CLAUDE_CONFIG_DIR: layout.ClaudeHome });
  const win = await app.firstWindow();
  const task = win.locator(".task-list li button.task").first();
  await task.waitFor({ state: "visible", timeout: 10_000 });
  await win.locator(".task-list li button.task .mark.mark-asks").waitFor({ state: "visible", timeout: 10_000 });
  await pressWhenStill(task);

  const notice = win.locator("section.hand-off");
  await notice.waitFor({ state: "visible", timeout: 10_000 });
  assert.equal(await win.locator(".permission-card").count(), 0, "a question shows a card");
  const want = `claude attach ${layout.SessionID.slice(0, 8)}`;
  assert.equal((await notice.locator("code").innerText()).trim(), want);
  await pressWhenStill(notice.getByRole("button", { name: "Copy" }));
  await notice.locator(".notice", { hasText: "Copied." }).waitFor({ state: "visible", timeout: 5_000 });

  // The window may not read the clipboard (every permission is denied), so
  // the copy is read back as a person would: pasted into the message box.
  const text = win.locator("form.message-box textarea#message-text");
  await text.fill("");
  await text.focus();
  await win.keyboard.press("Control+V");
  assert.equal(await text.inputValue(), want, "the clipboard doesn't hold exactly the attach command");

  await closeAndCheckGone(t, app, exited);
});

test("the process checks leave out a bunki-core hook and still see any other bunki-core", async (t) => {
  const work = mkdtempSync(join(tmpdir(), "bunki-desktop-hook-"));
  t.after(() => rmSync(work, { recursive: true, force: true }));
  // A real `bunki-core hook`, from the app's resources, waiting on the
  // request it hasn't been given yet.
  const hook = spawn(join(dirname(appPath), "resources", "bunki-core"), ["hook"], { cwd: work, stdio: ["pipe", "ignore", "ignore"] });
  const hookDone = new Promise((resolve) => hook.once("exit", resolve));
  t.after(async () => {
    hook.kill("SIGKILL");
    await hookDone;
  });
  assert.ok(await waitFor(() => isHook(hook.pid), 5_000), "the stand-in hook didn't start");
  assert.equal(pgrep("bunki-core"), "", "the process check counted a bunki-core hook");

  // Anything else called bunki-core is still counted.
  const leftover = join(work, "bunki-core");
  copyFileSync("/bin/sleep", leftover);
  chmodSync(leftover, 0o755);
  const other = spawn(leftover, ["60"], { stdio: "ignore" });
  const otherDone = new Promise((resolve) => other.once("exit", resolve));
  t.after(async () => {
    other.kill("SIGKILL");
    await otherDone;
  });
  assert.ok(
    await waitFor(() => pids("bunki-core").includes(other.pid), 5_000),
    `the process check missed a leftover bunki-core: ${pgrep("bunki-core")}`,
  );
  assert.ok(!pids("bunki-core").includes(hook.pid), "the process check counted the hook beside the leftover");
});

// The page's look, in the window itself: the design's colours in light and
// in dark, following the system's setting with no control of its own; the
// system's own typeface for the interface and the two the page brings, loaded
// from bunki-core and drawn, the wordmark's two characters included; the
// type scale's sizes; a button's fill under the pointer and pressed; and no
// request to any other origin while Overview, the new-session form and a
// conversation show.
// The app runs with every host name mapped to nothing, so a fetch of a font
// from anywhere else would fail and be recorded.
test("the page draws in the design's colours and typefaces, light and dark, and asks no other origin for anything", async (t) => {
  const { layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0", items: 4 });
  // A piece of code in a message is what the page's code font is read from.
  appendItems(layout, 5, 2, " in `reader/rows`");
  // The rule covers address literals too, so bunki-core's own is left out.
  const { app, exited } = await launch(t, { ...env, CLAUDE_CONFIG_DIR: layout.ClaudeHome }, [
    "--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1",
  ]);
  const win = await app.firstWindow();
  const origin = new URL(win.url()).origin;
  const asked = [];
  win.on("request", (request) => asked.push(request.url()));

  const task = win.locator(".task-list li button.task").first();
  await task.waitFor({ state: "visible", timeout: 10_000 });

  // Colours: the canvas and the panel the title bar and the rail lie on, in
  // each mode. A value set on the page before the first switch is still there
  // after the last, so nothing reloaded in between.
  const rgb = (hex) => `rgb(${[1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16)).join(", ")})`;
  const colours = () =>
    win.evaluate(() => ({
      canvas: getComputedStyle(document.body).backgroundColor,
      rail: getComputedStyle(document.querySelector(".layout")).backgroundColor,
      kept: window.bunkiLookTest === "kept",
    }));
  await win.evaluate(() => {
    window.bunkiLookTest = "kept";
  });
  for (const [colorScheme, canvas, rail] of [
    ["light", "#F1F3F7", "#E8ECF5"],
    ["dark", "#0C1222", "#0A1022"],
    ["light", "#F1F3F7", "#E8ECF5"],
  ]) {
    await win.emulateMedia({ colorScheme });
    assert.deepEqual(await colours(), { canvas: rgb(canvas), rail: rgb(rail), kept: true }, `the ${colorScheme} colours`);
  }
  // The mode is the system's: the page offers nothing to set it with.
  const controls = await win.evaluate(() =>
    [...document.querySelectorAll("button, select, input, a, [role=switch], [role=radio]")]
      .map((el) => `${el.textContent ?? ""} ${el.getAttribute("aria-label") ?? ""} ${el.getAttribute("name") ?? ""} ${el.getAttribute("title") ?? ""}`)
      .filter((words) => /\b(theme|dark|light|appearance|colou?r scheme)\b/i.test(words)),
  );
  assert.deepEqual(controls, [], "the page has a control for the colour scheme");

  // The window opened on Overview. Using the new-session form and
  // opening a session, as a person would: the form shows in the main area,
  // and selecting a session puts its conversation there instead.
  await win.locator(".main .overview").waitFor({ state: "visible", timeout: 5_000 });
  await win.locator(".tasks button.rail-new").click();
  const field = win.locator(".main .new-task textarea, .main .new-task input, .main .new-task select").first();
  await field.waitFor({ state: "visible", timeout: 10_000 });
  await field.focus();
  await pressWhenStill(task);
  await win.locator(".conversation ol.items > li[data-item]").first().waitFor({ state: "attached", timeout: 15_000 });
  const machine = win.locator(".conversation .markdown code").first();
  await machine.waitFor({ state: "attached", timeout: 5_000 });

  // Typefaces: each of the four faces loads and is ready, the page declares
  // none from a data: address, an interface word is in the system's face and a
  // machine value in the page's own.
  const faces = [
    ["M PLUS 1 Code", 400],
    ["M PLUS 1 Code", 500],
    ["Shippori Mincho B1", 600],
    ["Shippori Mincho B1", 700],
  ];
  const fonts = await win.evaluate(async (wanted) => {
    const specs = wanted.map(([family, weight]) => `${weight} 16px "${family}"`);
    await Promise.all(specs.map((spec) => document.fonts.load(spec)));
    await document.fonts.ready;
    const declared = [];
    for (const sheet of document.styleSheets) {
      for (const rule of sheet.cssRules) {
        if (rule instanceof CSSFontFaceRule) {
          declared.push({
            family: rule.style.getPropertyValue("font-family").replace(/["']/g, ""),
            weight: rule.style.getPropertyValue("font-weight"),
            src: rule.style.getPropertyValue("src"),
          });
        }
      }
    }
    return {
      checked: specs.filter((spec) => document.fonts.check(spec)),
      specs,
      loaded: [...document.fonts].filter((f) => f.status === "loaded").map((f) => `${f.family.replace(/["']/g, "")} ${f.weight}`),
      declared,
      ui: getComputedStyle(document.querySelector(".task-list .task-name")).fontFamily,
      machine: getComputedStyle(document.querySelector(".conversation .markdown code")).fontFamily,
    };
  }, faces);
  assert.deepEqual(fonts.checked, fonts.specs, "document.fonts.check isn't true for every face");
  assert.deepEqual(fonts.loaded.sort(), faces.map(([family, weight]) => `${family} ${weight}`).sort(), "the faces the page has loaded");
  assert.equal(fonts.declared.length, 4, "the page doesn't declare four faces");
  for (const { src } of fonts.declared) {
    assert.match(src, /^url\("[^"]*\.woff2"\) format\("woff2"\)$/, "a face's source isn't one .woff2 file");
    assert.ok(!src.includes("data:"), "a face is declared from a data: address");
  }
  assert.equal(fonts.ui, '-apple-system, BlinkMacSystemFont, "Segoe UI", Ubuntu, Cantarell, "Noto Sans", system-ui, sans-serif', "interface text isn't set in the system's typeface");
  assert.match(fonts.machine, /^"?M PLUS 1 Code"?,/, "a machine value isn't set in M PLUS 1 Code");

  // The type scale: body text, a rail row's name, a mark's word, the
  // Waiting on you button, conversation text and the selected session's name, as the window
  // computes them. The word is the conversation header's: a rail row's
  // stands away from its shape, in a size of its own.
  const sizes = await win.evaluate(() =>
    Object.fromEntries(
      [
        ["body", "body"],
        ["row", ".task-list button.task .task-name"],
        ["word", ".conversation-head .mark:not(.compact) .mark-word"],
        ["waiting", ".rail-waiting .rail-waiting-label"],
        ["talk", ".conversation ol.items .text"],
        ["name", ".conversation-head .head-name"],
      ].map(([name, selector]) => {
        const el = document.querySelector(selector);
        const style = el === null ? null : getComputedStyle(el);
        return [name, style === null ? "not drawn" : `${style.fontSize} on ${style.lineHeight}`];
      }),
    ),
  );
  assert.deepEqual(
    sizes,
    { body: "14px on 20px", row: "14px on 20px", word: "13px on 18px", waiting: "14px on 20px", talk: "15px on 24px", name: "17px on 24px" },
    "the type sizes and line heights",
  );

  // The wordmark is the rail's ink, never a gold token, in each mode.
  for (const colorScheme of ["light", "dark"]) {
    await win.emulateMedia({ colorScheme });
    const mark = await win.evaluate(() => {
      const root = getComputedStyle(document.documentElement);
      const probe = document.createElement("span");
      document.body.appendChild(probe);
      const computed = (name) => {
        probe.style.color = root.getPropertyValue(name).trim();
        return getComputedStyle(probe).color;
      };
      const gold = ["--waiting", "--waiting-mark", "--waiting-fill", "--on-waiting-fill", "--waiting-tint", "--rail-waiting", "--rail-waiting-mark", "--rail-waiting-tint"].map(computed);
      const ink = computed("--rail-ink");
      probe.remove();
      const el = document.querySelector(".topbar button.wordmark");
      return { text: el.textContent, colour: getComputedStyle(el).color, family: getComputedStyle(el).fontFamily, ink, gold };
    });
    assert.equal(mark.text, "分岐 bunki", "the wordmark's text");
    assert.equal(mark.colour, mark.ink, `${colorScheme}: the wordmark isn't the rail's ink`);
    assert.ok(!mark.gold.includes(mark.colour), `${colorScheme}: the wordmark is a gold token`);
    assert.match(mark.family, /^"?Shippori Mincho B1"?,/, "the wordmark isn't set in Shippori Mincho B1");
  }
  await win.emulateMedia({ colorScheme: "light" });

  // A button answers the pointer and a press with its fill, and keeps its
  // place and size. The pointer leaves before it's let go, so nothing opens.
  const start = win.locator(".tasks button.rail-new");
  const look = () =>
    start.evaluate((el) => {
      const { x, y, width, height } = el.getBoundingClientRect();
      const { backgroundColor: fill, borderTopColor: edge } = getComputedStyle(el);
      return { fill, edge, box: [x, y, width, height] };
    });
  await win.mouse.move(0, 0);
  const atRest = await look();
  await start.hover();
  const under = await look();
  await win.mouse.down();
  const pressed = await look();
  await win.mouse.move(0, 0);
  await win.mouse.up();
  // The pointer leaves its fill and turns its edge to the accent. A press changes the fill.
  assert.notEqual(atRest.edge, rgb("#2B4EAD"), "New session has the pointer's edge with no pointer on it");
  assert.deepEqual([atRest.fill, under.fill, pressed.fill], [rgb("#E3EAFB"), rgb("#E3EAFB"), rgb("#CCD5E7")], "New session's fill at rest, under the pointer, then pressed");
  assert.deepEqual([under.edge, pressed.edge], [rgb("#2B4EAD"), rgb("#2B4EAD")], "New session's edge under the pointer, then pressed");
  assert.deepEqual([under.box, pressed.box], [atRest.box, atRest.box], "New session moved or resized under the pointer");
  assert.deepEqual(await look(), atRest, "New session doesn't go back once the pointer leaves");

  // What the window really drew each with, from Chromium itself. The
  // wordmark's two characters and its letters are all the display face.
  const cdp = await win.context().newCDPSession(win);
  await cdp.send("DOM.enable");
  await cdp.send("CSS.enable");
  const { root } = await cdp.send("DOM.getDocument");
  for (const [selector, family] of [
    [".conversation .markdown code", "M PLUS 1 Code"],
    [".topbar button.wordmark", "Shippori Mincho B1"],
  ]) {
    const { nodeId } = await cdp.send("DOM.querySelector", { nodeId: root.nodeId, selector });
    const drawn = await cdp.send("CSS.getPlatformFontsForNode", { nodeId });
    assert.deepEqual(
      drawn.fonts.map((f) => `${f.familyName}${f.isCustomFont ? "" : " (the system's)"}`),
      [family],
      `${selector} isn't drawn in the page's ${family} alone`,
    );
  }
  // An interface word is drawn by a face of the machine's, whichever it has.
  const { nodeId: word } = await cdp.send("DOM.querySelector", { nodeId: root.nodeId, selector: ".task-list .task-name" });
  const wordFonts = (await cdp.send("CSS.getPlatformFontsForNode", { nodeId: word })).fonts;
  assert.ok(wordFonts.length > 0 && wordFonts.every((f) => !f.isCustomFont), "a session's name is drawn in a face the page brings");
  await cdp.detach();

  // Requests: every one the window has made since it loaded, and every one
  // it makes while the page sits for a moment, went to bunki-core.
  await sleep(1_500);
  const loadedFrom = await win.evaluate(() => [location.href, ...performance.getEntriesByType("resource").map((e) => e.name)]);
  const fontFiles = loadedFrom.filter((url) => new URL(url).pathname.endsWith(".woff2"));
  assert.equal(fontFiles.length, 4, `the window loaded ${fontFiles.length} font files, not 4`);
  for (const url of [...loadedFrom, ...asked]) {
    assert.equal(new URL(url).origin, origin, `the window asked ${url.slice(0, 80)} for something, which isn't bunki-core`);
  }
  for (const url of fontFiles) {
    assert.match(new URL(url).pathname, /^\/assets\/[a-z0-9-]+-[A-Z0-9]{8}\.woff2$/, "a font didn't come from the page's assets");
  }

  await closeAndCheckGone(t, app, exited);
});

// A session's mark, in the window itself: the Working shape's arc turns and
// its ring doesn't; under reduced motion the arc is still drawn and stops;
// the shape takes the rail's colour on the rail and the main area's in the
// conversation's header; and it's drawn with no style attribute, so the
// page's content policy has nothing to refuse.
test("the Working mark's arc turns, stops but stays drawn under reduced motion, and takes each surface's colour", async (t) => {
  const { layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0", items: 4 });
  const { app, exited } = await launch(t, { ...env, CLAUDE_CONFIG_DIR: layout.ClaudeHome });
  const win = await app.firstWindow();
  const task = win.locator(".task-list li button.task").first();
  await task.waitFor({ state: "visible", timeout: 10_000 });
  await win.evaluate(() => {
    window.bunkiPolicyRefusals = [];
    document.addEventListener("securitypolicyviolation", (e) => {
      window.bunkiPolicyRefusals.push(`${e.violatedDirective} ${e.blockedURI}`);
    });
  });

  // The fixture's session is idle. Its process record saying busy is what
  // the harness writes while a turn runs, and the page's next refresh then
  // draws the session as Working.
  const record = join(layout.ClaudeHome, "sessions", "4100.json");
  writeFileSync(record, JSON.stringify({ ...JSON.parse(readFileSync(record, "utf8")), status: "busy" }));
  await pressWhenStill(task);
  const rail = ".tasks button.task .mark.mark-working";
  const header = ".conversation-head .mark-working";
  await win.locator(`${rail} .mark-arc`).waitFor({ state: "attached", timeout: 15_000 });
  await win.locator(`${header} .mark-arc`).waitFor({ state: "attached", timeout: 15_000 });

  const read = () =>
    win.evaluate(
      ([railMark, headerMark]) => {
        const token = (name) => getComputedStyle(document.documentElement).getPropertyValue(name).trim();
        const one = (mark) => {
          const el = document.querySelector(mark);
          const shape = el.querySelector(".mark-shape");
          const arc = el.querySelector(".mark-arc");
          const stroke = arc.querySelector("path");
          const ring = el.querySelector(".mark-ring");
          const box = stroke.getBoundingClientRect();
          const size = shape.getBoundingClientRect();
          // A row's mark has no word of its own: the row says it at its end.
          const said = el.closest("button.task")?.querySelector(".state-word") ?? el;
          return {
            word: said.textContent,
            size: `${size.width}x${size.height}`,
            colour: getComputedStyle(shape).color,
            stroke: getComputedStyle(stroke).stroke,
            arcAnimation: getComputedStyle(arc).animationName,
            arcRunning: arc.getAnimations().filter((a) => a.playState === "running").length,
            ringAnimation: getComputedStyle(ring).animationName,
            ringRunning: ring.getAnimations().length,
            arcDrawn:
              box.width > 0 &&
              box.height > 0 &&
              [arc, stroke, shape, el].every((part) => {
                const style = getComputedStyle(part);
                return style.display !== "none" && style.visibility === "visible" && style.opacity === "1";
              }),
          };
        };
        return {
          rail: one(railMark),
          header: one(headerMark),
          tokens: { rail: token("--rail-working"), header: token("--working") },
          styled: [...document.querySelectorAll(".mark, .mark *")].filter((el) => el.hasAttribute("style")).length,
          marks: document.querySelectorAll(".mark").length,
          refused: window.bunkiPolicyRefusals,
        };
      },
      [rail, header],
    );
  const rgb = (hex) => {
    assert.match(hex, /^#[0-9A-Fa-f]{6}$/, "a mark token isn't a six-digit colour");
    return `rgb(${[1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16)).join(", ")})`;
  };

  for (const colorScheme of ["light", "dark"]) {
    await win.emulateMedia({ colorScheme, reducedMotion: "no-preference" });
    const moving = await read();
    for (const place of ["rail", "header"]) {
      const mark = moving[place];
      const where = `the ${place}'s mark, ${colorScheme}`;
      assert.equal(mark.word, "Working", where);
      assert.equal(mark.size, "14x14", `${where}: the shape's size`);
      assert.equal(mark.colour, rgb(moving.tokens[place]), `${where}: the shape's colour isn't its surface's token`);
      assert.equal(mark.stroke, mark.colour, `${where}: the arc isn't drawn in the shape's colour`);
      assert.notEqual(mark.arcAnimation, "none", `${where}: the arc has no animation`);
      assert.equal(mark.arcRunning, 1, `${where}: the arc isn't turning`);
      assert.equal(mark.ringAnimation, "none", `${where}: the ring has an animation`);
      assert.equal(mark.ringRunning, 0, `${where}: the ring is turning`);
      assert.ok(mark.arcDrawn, `${where}: the arc isn't drawn`);
    }

    await win.emulateMedia({ colorScheme, reducedMotion: "reduce" });
    const still = await read();
    for (const place of ["rail", "header"]) {
      const mark = still[place];
      const where = `the ${place}'s mark under reduced motion, ${colorScheme}`;
      assert.equal(mark.arcAnimation, "none", `${where}: the arc still has an animation`);
      assert.equal(mark.arcRunning, 0, `${where}: the arc is still turning`);
      assert.ok(mark.arcDrawn, `${where}: the arc isn't drawn any more`);
      assert.equal(mark.colour, rgb(still.tokens[place]), `${where}: the shape's colour`);
    }
  }

  const last = await read();
  assert.ok(last.marks >= 2, "the window shows no mark on the rail and in the header");
  assert.equal(last.styled, 0, "a mark carries a style attribute");
  assert.deepEqual(last.refused, [], "the page's content policy refused something while the marks were drawn");

  await closeAndCheckGone(t, app, exited);
});

// The rail's layout choice, in the window itself: Tree at first, Flat kept
// across a reload once chosen, and Tree again for any stored value that
// isn't exactly "flat".
test("the rail opens as a tree, keeps Flat across a reload, and reads any other stored value as Tree", async (t) => {
  const { layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0", items: 4 });
  const { app, exited } = await launch(t, { ...env, CLAUDE_CONFIG_DIR: layout.ClaudeHome });
  const win = await app.firstWindow();
  const row = win.locator(".task-list li button.task").first();
  await row.waitFor({ state: "visible", timeout: 10_000 });

  const shown = () =>
    win.evaluate(() => ({
      groups: document.querySelectorAll(".task-list section.tree-group").length,
      flat: document.querySelectorAll(".task-list ul.flat").length,
      pressed: [...document.querySelectorAll(".rail-view button")].map((b) => `${b.textContent}=${b.getAttribute("aria-pressed")}`),
      stored: window.localStorage.getItem("bunki.rail.view"),
    }));
  const tree = (stored) => ({ groups: 1, flat: 0, pressed: ["Tree=true", "Flat=false"], stored });
  const flat = { groups: 0, flat: 1, pressed: ["Tree=false", "Flat=true"], stored: "flat" };

  assert.deepEqual(await shown(), tree(null), "a first launch");

  await win.locator(".rail-view button", { hasText: "Flat" }).click();
  await win.locator(".task-list ul.flat").waitFor({ state: "attached", timeout: 5_000 });
  assert.deepEqual(await shown(), flat, "after choosing Flat");

  await win.reload();
  await row.waitFor({ state: "visible", timeout: 10_000 });
  assert.deepEqual(await shown(), flat, "after choosing Flat and reloading");

  for (const value of ["FLAT", ""]) {
    await win.evaluate((v) => window.localStorage.setItem("bunki.rail.view", v), value);
    await win.reload();
    await row.waitFor({ state: "visible", timeout: 10_000 });
    assert.deepEqual(await shown(), tree(value), `with ${JSON.stringify(value)} stored`);
  }

  await closeAndCheckGone(t, app, exited);
});

// Sessions often have long names that begin alike, and the ones that wait are
// often deep in the tree. The page's reads of the list and of who started whom
// get a made-up tree for an answer; the row drawn is the page's own.
test("three levels deep, a Waiting on you row shows at least 12 characters of a long name, and the card beside it all of it", async (t) => {
  const { layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0", items: 4 });
  const { app, exited } = await launch(t, { ...env, CLAUDE_CONFIG_DIR: layout.ClaudeHome });
  const win = await app.firstWindow();
  await win.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });
  await win.evaluate(answerWithTree, DEEP_NAMES);
  await win.locator('.task-list li[aria-level="3"] button.task').first().waitFor({ state: "visible", timeout: 20_000 });
  if (process.platform !== "darwin") {
    // A runner's own font can be far wider than any a person reads bunki in,
    // so there the rows are measured in the font bunki ships.
    await win.evaluate(async () => {
      document.documentElement.style.setProperty("--f-ui", '"M PLUS 1 Code"');
      await document.fonts.load('14px "M PLUS 1 Code"');
    });
  }
  const rows = await win.evaluate(deepRows);
  assert.deepEqual(rows.map((r) => r.name).sort(), DEEP_NAMES.map((n) => n.name).sort(), "the third level's rows");
  for (const { name, shown, wordWhole, word, height, list } of rows) {
    assert.ok(shown >= mustShow(name), `${name}: ${shown} characters show, not ${mustShow(name)}, in a list ${list} pixels wide inside`);
    assert.ok(wordWhole, `${name}: its state's word is cut`);
    assert.equal(height, 30, `${name}: the row's height`);
    // The card comes once the pointer has rested on the row, and holds the name
    // and the state in full.
    const row = win.locator('.task-list li[aria-level="3"] button.task').filter({ has: win.getByText(name, { exact: true }) });
    await row.hover();
    const card = win.locator(".row-card").filter({ has: win.getByText(name, { exact: true }) });
    await card.waitFor({ state: "visible", timeout: 5_000 });
    const [whole, state] = await card.evaluate((el) => {
      const said = el.querySelector(".row-card-name");
      return [said.scrollWidth <= said.clientWidth && said.scrollHeight <= said.clientHeight, el.querySelector(".row-card-state").textContent];
    });
    assert.ok(whole, `${name}: the card cuts the name`);
    if (DEEP_NAMES.find((n) => n.name === name).mark === "waiting") {
      assert.equal(word, "Waiting on you", `${name}: the word in the row's text`);
      assert.equal(state, "Waiting on you", `${name}: the state in the card`);
    }
  }
  await closeAndCheckGone(t, app, exited);
});

// The arrow of a branch lies over the row's end, before the list's scrollbar and
// edge. What's drawn of it must fold the branch, so both its outer pixels are
// pressed, as it's drawn with the pointer on the row. macOS can draw a scrollbar
// over a list that was just scrolled, so they're pressed again right after a turn
// of the wheel, in a list that's too long. A press just before the arrow's button
// is the row's: it opens the session and folds nothing.
test("a press on either edge of a branch's arrow folds it and brings it back, also just after a scroll, and one beside it opens the session", async (t) => {
  const { layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0", items: 4 });
  const { app, exited } = await launch(t, { ...env, CLAUDE_CONFIG_DIR: layout.ClaudeHome });
  const win = await app.firstWindow();
  await win.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });
  // They're under the branch in the list, so it scrolls with the branch closed too.
  const more = Array.from({ length: 40 }, (_, i) => ({ name: `harbor_page_${i}`, mark: "working", top: true, minutes: 100 + i }));
  await win.evaluate(answerWithTree, [...DEEP_NAMES, ...more]);
  await win.locator('.task-list li[aria-level="3"] button.task').first().waitFor({ state: "visible", timeout: 20_000 });
  const toggle = win.locator('.task-list li[aria-level="2"] .tree-toggle').first();
  // arrow is the sides of the arrow as drawn, its line's own width included.
  const arrow = () =>
    toggle.evaluate((button) => {
      const path = button.querySelector("path");
      const { left, right, top, bottom } = path.getBoundingClientRect();
      const half = (Number.parseFloat(getComputedStyle(path).strokeWidth) * button.querySelector("svg").getBoundingClientRect().width) / button.querySelector("svg").viewBox.baseVal.width / 2;
      return { left: left - half, right: right + half, y: (top + bottom) / 2 };
    });
  const open = () => toggle.getAttribute("aria-expanded");
  // The arrow's button is the row's last 24 pixels, as tall as the row.
  const sizes = await toggle.evaluate((button) => {
    const row = button.parentElement.querySelector("button.task").getBoundingClientRect();
    const { left, right, top, bottom, width } = button.getBoundingClientRect();
    return { left, width, off: Math.max(Math.abs(right - row.right), Math.abs(top - row.top), Math.abs(bottom - row.bottom)) };
  });
  assert.ok(Math.abs(sizes.width - 24) < 0.1 && sizes.off < 0.1, `the arrow's button isn't the row's end: ${JSON.stringify(sizes)}`);
  // A branch that moved takes no press for 700 ms, and the arrow turns for 120.
  const settled = () => win.waitForTimeout(900);
  const scrollTop = () => toggle.evaluate((button) => button.closest(".rail-scroll").scrollTop);
  // atRest waits until the list has scrolled away from a height and then stood
  // still for four frames, so that the press comes while the scroll is fresh.
  const atRest = (from) =>
    toggle.evaluate(
      (button, from) =>
        new Promise((resolve, reject) => {
          const list = button.closest(".rail-scroll");
          const end = performance.now() + 10_000;
          let at = list.scrollTop;
          let still = 0;
          const frame = () => {
            still = list.scrollTop === at ? still + 1 : 0;
            at = list.scrollTop;
            if (at !== from && still >= 4) {
              resolve();
            } else if (performance.now() > end) {
              reject(new Error(`the wheel didn't scroll the list, or it didn't come to rest: from ${from}, now ${at}`));
            } else {
              requestAnimationFrame(frame);
            }
          };
          requestAnimationFrame(frame);
        }),
      from,
    );
  let down = 1;
  for (const scrolled of [false, true]) {
    for (const side of ["left", "right"]) {
      for (const from of ["true", "false"]) {
        const when = `the ${side} pixel, ${from === "true" ? "open" : "closed"}${scrolled ? ", just after a scroll" : ""}`;
        await settled();
        assert.equal(await open(), from, when);
        let at = await arrow();
        await win.mouse.move(at.left - 100, at.y);
        if (scrolled) {
          const before = await scrollTop();
          await win.mouse.wheel(0, 10 * down);
          down = -down;
          await atRest(before);
        }
        // With the pointer on the row a closed branch's arrow is larger.
        at = await arrow();
        await win.mouse.click(side === "left" ? at.left + 0.5 : at.right - 0.5, at.y);
        await win.waitForTimeout(50);
        assert.equal(await open(), from === "true" ? "false" : "true", when);
      }
    }
  }
  await settled();
  const beside = await toggle.evaluate((button) => {
    const { left, top, bottom } = button.getBoundingClientRect();
    return { x: left - 1.5, y: (top + bottom) / 2 };
  });
  const stood = await open();
  await win.mouse.click(beside.x, beside.y);
  await win.locator('.task-list li[aria-level="2"] button.task[aria-current="true"]').first().waitFor({ state: "visible", timeout: 5_000 });
  assert.equal(await open(), stood, "a press beside the arrow folds nothing");
  await closeAndCheckGone(t, app, exited);
});

// Gold means "waiting on you" and nothing else. In the window, with a
// session at its turn, nothing is gold: it reads Replied and sits under
// Overview's Replied, uncounted, and there's no number over the list. With
// a permission request open, the only elements that compute to a gold token
// are the Waiting on you marks and the row's word for it, the number over the
// list, the permission card's edge and, on the Waiting screen, the top edge of
// the session's card; the headings and the wordmark are never gold. Once
// nothing waits, nothing is gold.
test("gold is drawn only on Waiting on you marks and their row's word, the number of sessions that wait, their cards on the Waiting screen and the permission card's edge", async (t) => {
  const { work, home, layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0", items: 4 });
  const { app, exited } = await launch(t, { ...env, CLAUDE_CONFIG_DIR: layout.ClaudeHome });
  const win = await app.firstWindow();
  const row = win.locator(".task-list li button.task").first();
  await row.waitFor({ state: "visible", timeout: 10_000 });

  // gold lists every element with a colour, background or border that
  // computes to one of the gold tokens, as "where it is" strings: "mark"
  // for anything in a Waiting on you mark or a row's word for it,
  // "count" for the number over the list, "tree" for a session's card on the
  // Waiting screen, "card" for the permission card itself, "question" for the
  // question card itself, and otherwise the element's own tag and class. One on the Waiting screen or Overview
  // says so first.
  const gold = () =>
    win.evaluate(() => {
      const root = getComputedStyle(document.documentElement);
      const probe = document.createElement("span");
      document.body.appendChild(probe);
      const tokens = ["--waiting", "--waiting-mark", "--waiting-fill", "--on-waiting-fill", "--waiting-tint", "--rail-waiting", "--rail-waiting-mark", "--rail-waiting-tint"];
      const values = new Set(
        tokens.map((name) => {
          probe.style.color = root.getPropertyValue(name).trim();
          return getComputedStyle(probe).color;
        }),
      );
      probe.remove();
      const props = [
        "color",
        "backgroundColor",
        "borderTopColor",
        "borderRightColor",
        "borderBottomColor",
        "borderLeftColor",
        "outlineColor",
        "fill",
        "stroke",
      ];
      const found = [];
      for (const el of document.querySelectorAll("body *")) {
        const style = getComputedStyle(el);
        if (!props.some((p) => values.has(style[p]))) {
          continue;
        }
        const place = el.closest(".waiting-screen") !== null ? "waiting " : el.closest(".overview") !== null ? "overview " : "";
        let where = `${el.localName}.${el.getAttribute("class") ?? ""}`;
        if (el.closest(".mark-asks") !== null) {
          where = "mark";
        } else if (el.matches(".rail-waiting > .rail-count")) {
          where = "count";
        } else if (el.matches(".waiting-card")) {
          where = "session";
        } else if (el.matches(".permission-card")) {
          where = "card";
        } else if (el.matches(".question-card")) {
          where = "question";
        }
        found.push(`${place}${where}`);
      }
      return {
        found,
        values: values.size,
        count: document.querySelector(".rail-waiting .rail-count")?.textContent ?? "",
        headings: [...document.querySelectorAll(".overview h3")].map((h) => h.textContent),
        lead: document.querySelector(".overview .overview-lead")?.textContent ?? "",
        nobody: document.querySelector(".waiting-screen .home-empty")?.textContent ?? "",
      };
    });
  const allowed = (where) => ["mark", "overview mark", "waiting mark", "count", "waiting session", "card", "question"].includes(where);
  // Checks one view in light and in dark: the number over the list is count,
  // nothing is gold but what's allowed, and nothing at all with no number, and
  // each place in must is.
  const onlyAllowed = async (what, count, must) => {
    for (const colorScheme of ["light", "dark"]) {
      await win.emulateMedia({ colorScheme });
      const full = await gold();
      assert.ok(full.values >= 1, "no gold token computes to a colour");
      assert.equal(full.count, count, `${what}, ${colorScheme}: the number over the list`);
      assert.deepEqual(
        full.found.filter((where) => count === "" || !allowed(where)),
        [],
        `${what}, ${colorScheme}: something is gold that isn't a mark, the number, a session's card or the permission card`,
      );
      for (const where of must) {
        assert.ok(full.found.includes(where), `${what}, ${colorScheme}: the ${where} isn't gold`);
      }
    }
  };
  const NOBODY = "Nothing in this workspace is waiting on you on this computer.";

  // The fixture's session is idle, so it's at its turn: once its needs read
  // has answered it's under Replied on Overview, the screen the window opens
  // on, uncounted. It waits on nothing, so nothing is gold, on the
  // Waiting screen either.
  await win.locator(".overview .overview-entry .mark-replied").waitFor({ state: "visible", timeout: 10_000 });
  await win.locator(".overview .overview-lead", { hasText: /^0 working, 0 waiting on you\.$/ }).waitFor({ state: "visible", timeout: 10_000 });
  await onlyAllowed("Overview at a session's turn", "", []);
  assert.deepEqual((await gold()).headings, ["Replied"], "Overview's headings at a session's turn");
  assert.equal((await gold()).lead, "0 working, 0 waiting on you.", "Overview's line at a session's turn");
  await win.locator("button.rail-waiting").click();
  await win.locator(".waiting-screen").waitFor({ state: "visible", timeout: 5_000 });
  await onlyAllowed("the Waiting screen at a session's turn", "", []);
  assert.equal((await gold()).nobody, NOBODY, "the Waiting screen's line at a session's turn");

  // At 1440 pixels wide, in light and dark, each rail row is one line 30
  // pixels high, a stopped session's included: the shape, the name and the
  // state's word share a line, in that order, and the word is shown whole.
  const metrics = await win.context().newCDPSession(win);
  await metrics.send("Emulation.setDeviceMetricsOverride", { width: 1440, height: 900, deviceScaleFactor: 1, mobile: false });
  for (const colorScheme of ["light", "dark"]) {
    await win.emulateMedia({ colorScheme });
    const rows = await win.evaluate(() =>
      [...document.querySelectorAll(".task-list button.task")].map((row) => {
        const box = (el) => (el === null ? null : el.getBoundingClientRect());
        const shape = box(row.querySelector(".mark-shape"));
        const name = box(row.querySelector(".task-name"));
        const state = row.querySelector(".state-word");
        const word = box(state);
        const whole = row.getBoundingClientRect();
        const middle = (b) => (b === null ? null : b.top + b.height / 2);
        return {
          width: window.innerWidth,
          markFirst: shape !== null && name !== null && shape.right <= name.left,
          wordLast: name !== null && word !== null && name.right <= word.left && word.right <= whole.right,
          wordWhole: state !== null && state.textContent !== "" && state.scrollWidth <= state.clientWidth,
          height: whole.height,
          level: shape !== null && [middle(name), middle(word)].every((m) => m !== null && Math.abs(m - middle(shape)) <= 2),
        };
      }),
    );
    assert.ok(rows.length >= 1, `${colorScheme}: no rail row drawn`);
    for (const row of rows) {
      assert.deepEqual(row, { width: 1440, markFirst: true, wordLast: true, wordWhole: true, height: 30, level: true }, `${colorScheme}: a rail row at 1440 pixels`);
    }
  }
  await metrics.send("Emulation.clearDeviceMetricsOverride");
  await metrics.detach();
  await win.emulateMedia({ colorScheme: "light" });

  // Its conversation: the header's mark isn't gold either.
  await row.click();
  await win.locator(".conversation-head .mark-replied").waitFor({ state: "attached", timeout: 15_000 });
  await onlyAllowed("the conversation at a session's turn", "", []);

  // A permission request: the session is Waiting on you, with its card in
  // the conversation, and it's the one session counted, so the number over
  // the list is gold. So is its mark, in the row and the header.
  const dataDir = coreDataDir(home);
  assert.ok(await waitFor(() => existsSync(join(dataDir, "hook.sock")), 10_000), "bunki-core made no hook.sock");
  processRecord(layout, "waiting", "permission prompt");
  const hook = raiseRequest(t, dataDir, work, layout.SessionID, "make lint");
  const card = win.locator(".permission-card");
  await card.waitFor({ state: "visible", timeout: 10_000 });
  await win.locator(".rail-waiting .rail-count").waitFor({ state: "visible", timeout: 10_000 });
  await win.locator(".conversation-head .mark-asks").waitFor({ state: "attached", timeout: 10_000 });
  await onlyAllowed("the conversation with a permission request", "1", ["count", "mark", "card"]);

  // Overview with that session waiting: its entry's mark is the gold, and it
  // shows no card.
  await win.locator(".topbar button.wordmark").click();
  await win.locator(".overview .overview-entry .mark-asks").waitFor({ state: "visible", timeout: 10_000 });
  assert.equal(await card.count(), 0, "Overview shows a permission card");
  assert.deepEqual((await gold()).headings, ["Waiting on you"], "Overview's headings with a permission request");
  await onlyAllowed("Overview with a permission request", "1", ["count", "mark", "overview mark"]);

  // The Waiting screen shows the same card in its session's card, whose gold
  // edge is the one there is.
  await win.locator("button.rail-waiting").click();
  await win.locator(".waiting-screen .permission-card").waitFor({ state: "visible", timeout: 10_000 });
  assert.equal(await card.count(), 1, "the Waiting screen shows the permission card in place");
  await onlyAllowed("the Waiting screen with a permission request", "1", ["count", "mark", "waiting mark", "waiting session"]);

  // The request is answered from its card, so nothing of it stands.
  await win.locator(".waiting-card-heading").first().click();
  await pressOnCard(card, "Allow once");
  await card.waitFor({ state: "detached", timeout: 10_000 });
  await hookEnded(hook, 5_000);

  // The session starts a turn: nothing waits, the number goes and Overview
  // says so.
  processRecord(layout, "busy", null);
  await win.locator(".rail-waiting .rail-count").waitFor({ state: "detached", timeout: 15_000 });
  await win.locator(".topbar button.wordmark").click();
  await win.locator(".overview .overview-lead", { hasText: "1 working, 0 waiting on you." }).waitFor({ state: "visible", timeout: 10_000 });
  for (const colorScheme of ["light", "dark"]) {
    await win.emulateMedia({ colorScheme });
    const none = await gold();
    assert.equal(none.count, "", `${colorScheme}: a number over the list with nothing waiting`);
    assert.deepEqual(none.headings, ["In progress"], `${colorScheme}: Overview's headings with a session at work`);
    assert.deepEqual(none.found, [], `${colorScheme}: something is gold with nothing waiting`);
  }

  await closeAndCheckGone(t, app, exited);
});

// Overview, in the window itself: what it shows on opening, the main
// area ending 8 pixels from the window's right edge, the keyboard's way through the
// page with the design's outline on every stop, the two ways home, and
// the new-session form in the main area. Nothing here asks another origin
// for anything.
test("the window opens on Overview, the keyboard reaches every control with its outline, and the wordmark and Esc go home, where a second click on a row doesn't", async (t) => {
  const { layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0", items: 4 });
  const { app, exited } = await launch(t, { ...env, CLAUDE_CONFIG_DIR: layout.ClaudeHome });
  const win = await app.firstWindow();
  const origin = new URL(win.url()).origin;
  const asked = [];
  win.on("request", (request) => asked.push(request.url()));
  const row = win.locator(".task-list li button.task").first();
  await row.waitFor({ state: "visible", timeout: 10_000 });

  const overview = win.locator(".main .overview");
  const conversation = win.locator(".main .conversation");
  const form = win.locator(".main .form-view");
  const wordmark = win.locator(".topbar button.wordmark");
  const entry = overview.locator("button.overview-entry");
  // Which of the three views the main area shows; exactly one at a time.
  const view = async () => {
    const shown = [];
    for (const [name, locator] of [
      ["overview", overview],
      ["conversation", conversation],
      ["form", form],
    ]) {
      if ((await locator.count()) > 0 && (await locator.first().isVisible())) {
        shown.push(name);
      }
    }
    assert.equal(shown.length, 1, `the main area shows ${shown.join(" and ") || "nothing"}`);
    return shown[0];
  };
  const selectedRows = () => win.locator(".tasks .selected").count();

  // On opening: the counts and every session. The fixture's session is idle, so
  // it's at its turn: once its needs read has answered, nothing waits and it's
  // the one entry, under Replied. New session is in the list alone.
  await entry.first().waitFor({ state: "visible", timeout: 10_000 });
  assert.equal(await view(), "overview", "the window didn't open on Overview");
  await overview.locator("h3", { hasText: "Replied" }).waitFor({ state: "visible", timeout: 10_000 });
  await overview.locator(".overview-lead", { hasText: /^0 working, 0 waiting on you\.$/ }).waitFor({ state: "visible", timeout: 10_000 });
  assert.equal(await overview.locator("h3").count(), 1, "Overview's headings");
  assert.equal(await entry.count(), 1, "Overview's entries");
  assert.equal((await entry.locator(".overview-name").innerText()).trim(), layout.TaskName);
  assert.equal(await entry.locator(".mark-replied").count(), 1, "the entry's mark isn't Replied");
  assert.equal(await overview.locator("button.primary").count(), 0, "Overview offers a new session beside the list's own button");
  assert.equal((await wordmark.innerText()).trim(), "分岐 bunki");
  assert.equal(await wordmark.getAttribute("aria-label"), "bunki, home");
  assert.equal(await selectedRows(), 0, "a row is marked selected on Overview");

  // The main area takes the width the rail leaves: it starts where the rail
  // ends, and 8 pixels of the panel show between it and the window's right edge.
  const edges = await win.evaluate(() => {
    const main = document.querySelector("main.main").getBoundingClientRect();
    const rail = document.querySelector("aside.tasks").getBoundingClientRect();
    const third = document.querySelector(".pane");
    return {
      left: main.left,
      right: main.right,
      railRight: rail.right,
      window: window.innerWidth,
      third: third === null ? 0 : third.getBoundingClientRect().width,
      sideways: document.documentElement.scrollWidth - document.documentElement.clientWidth,
    };
  });
  assert.ok(Math.abs(edges.right + 8 - edges.window) < 1, `the main area ends at ${edges.right}, not 8 pixels short of the window's ${edges.window}`);
  assert.ok(Math.abs(edges.left - edges.railRight) < 1, "the main area doesn't start where the rail ends");
  assert.equal(edges.third, 0, "Overview has a pane beside it");
  assert.equal(edges.sideways, 0, "the page scrolls sideways");

  // The keyboard: Tab from the top of the page. The window is told it has
  // the keyboard, as it does for a person, whatever the test's display says.
  const cdp = await win.context().newCDPSession(win);
  await cdp.send("Emulation.setFocusEmulationEnabled", { enabled: true });
  const stop = () =>
    win.evaluate(() => {
      const el = document.activeElement;
      if (el === null || el === document.body) {
        return null;
      }
      const root = getComputedStyle(document.documentElement);
      const probe = document.createElement("span");
      document.body.appendChild(probe);
      const computed = (name) => {
        probe.style.color = root.getPropertyValue(name).trim();
        return getComputedStyle(probe).color;
      };
      const tokens = { accent: computed("--accent"), railInk: computed("--rail-ink") };
      probe.remove();
      const style = getComputedStyle(el);
      const classes = el.classList;
      let what = `${el.localName}.${el.getAttribute("class") ?? ""}`;
      if (classes.contains("wordmark")) {
        what = "wordmark";
      } else if (classes.contains("rail-new")) {
        what = "new";
      } else if (classes.contains("rail-view-part")) {
        what = (el.textContent ?? "").trim().toLowerCase();
      } else if (classes.contains("rail-waiting")) {
        what = "waiting";
      } else if (classes.contains("task")) {
        what = "row";
      } else if (classes.contains("overview-entry")) {
        what = "entry";
      }
      return {
        what,
        onRail: el.closest(".topbar, .tasks") !== null,
        inMain: el.closest("main.main") !== null,
        hidden: el.closest("[hidden]") !== null,
        byKeyboard: el.matches(":focus-visible"),
        width: parseFloat(style.outlineWidth),
        style: style.outlineStyle,
        colour: style.outlineColor,
        tokens,
      };
    });
  // Nothing has been focused yet, so the first pass starts at the top of
  // the page. The second goes on from Overview's entry, the last
  // control: Tab leaves the page there and comes back in at the top, and a
  // press that lands on no control is passed over. The form is mounted and
  // hidden all the while, so no stop may be inside it.
  for (const colorScheme of ["light", "dark"]) {
    await win.emulateMedia({ colorScheme });
    const stops = [];
    for (let i = 0; i < 40; i++) {
      await win.keyboard.press("Tab");
      const at = await stop();
      if (at === null) {
        continue;
      }
      stops.push(at);
      if (at.what === "entry") {
        break;
      }
    }
    const named = ["wordmark", "new", "waiting", "tree", "flat", "row", "entry"];
    assert.deepEqual(
      stops.map((s) => s.what).filter((what) => named.includes(what)),
      named,
      `${colorScheme}: Tab's way through the page was ${stops.map((s) => s.what).join(", ")}`,
    );
    if (colorScheme === "light") {
      assert.equal(stops[0]?.what, "wordmark", "Tab from the top of the page doesn't reach the wordmark first");
    }
    for (const at of stops) {
      const where = `${colorScheme}: ${at.what}, focused by keyboard`;
      assert.ok(at.onRail !== at.inMain, `${where}, is in neither the rail nor the main area`);
      assert.ok(!at.hidden, `${where}, is inside the hidden form`);
      assert.ok(at.byKeyboard, `${where}, doesn't match :focus-visible`);
      assert.equal(at.style, "solid", `${where}, has no solid outline`);
      assert.ok(at.width >= 2, `${where}, has an outline ${at.width} pixels wide`);
      assert.equal(at.colour, at.tokens.accent, `${where}, has an outline of the wrong token`);
    }
    // So an outline in the rail's ink fails above.
    assert.notEqual(stops[0].tokens.accent, stops[0].tokens.railInk, `${colorScheme}: the two outline tokens are one colour`);
  }
  await win.emulateMedia({ colorScheme: "light" });
  assert.equal(await view(), "overview", "Tab alone changed the view");

  // Enter and Space on a row each select it; Esc outside a field goes home
  // and clears the selected look in the list.
  for (const key of ["Enter", "Space"]) {
    await row.focus();
    await win.keyboard.press(key);
    await conversation.waitFor({ state: "visible", timeout: 10_000 });
    assert.equal(await view(), "conversation", `${key} on a row`);
    assert.equal(await selectedRows(), 1, `${key} on a row: the row alone isn't marked selected`);
    await row.focus();
    await win.keyboard.press("Escape");
    await overview.waitFor({ state: "visible", timeout: 5_000 });
    assert.equal(await view(), "overview", "Esc outside a field");
    assert.equal(await selectedRows(), 0, "Esc left a row marked selected");
  }

  // Esc in the message box stays; the wordmark, by Enter and by Space, goes
  // home, and what was typed and not sent is still there on coming back: the
  // box is empty the first time the session is selected and holds the text
  // from then on, until this test's window closes.
  const box = win.locator("form.message-box textarea#message-text");
  // Overview came by the person's own key each time, Esc or the wordmark,
  // so its entry takes a click at once.
  for (const [key, before] of [
    ["Enter", ""],
    ["Space", "typed and not sent"],
  ]) {
    await entry.first().click();
    await box.waitFor({ state: "visible", timeout: 10_000 });
    assert.equal(await box.inputValue(), before, `the message box on selecting the session, before ${key} on the wordmark`);
    await box.fill("typed and not sent");
    await box.focus();
    await win.keyboard.press("Escape");
    await sleep(300);
    assert.equal(await view(), "conversation", "Esc in the message box left the conversation");
    assert.equal(await box.inputValue(), "typed and not sent");
    await wordmark.focus();
    await win.keyboard.press(key);
    await overview.waitFor({ state: "visible", timeout: 5_000 });
    assert.equal(await view(), "overview", `${key} on the wordmark`);
    assert.equal(await selectedRows(), 0, `${key} on the wordmark left a row marked selected`);
  }

  // After a second click on the selected session's row its conversation still shows, and
  // so it does after a double-click and Enter.
  await row.click();
  await conversation.waitFor({ state: "visible", timeout: 10_000 });
  assert.equal(await box.inputValue(), "typed and not sent", "the message box didn't keep its unsent text");
  for (const [what, press] of [
    ["a second click", () => row.click()],
    ["a double-click", () => row.dblclick()],
    ["Enter", () => row.press("Enter")],
  ]) {
    await press();
    await sleep(300);
    assert.equal(await view(), "conversation", `${what} on the selected row`);
    assert.equal(await selectedRows(), 1, `${what} on the selected row left it unselected`);
    assert.equal(await box.inputValue(), "typed and not sent", `${what} on the selected row lost the unsent text`);
  }
  await wordmark.click();
  await overview.waitFor({ state: "visible", timeout: 5_000 });
  assert.equal(await selectedRows(), 0, "a click on the wordmark left a row marked selected");

  // The form: the list's New session button shows it in the main area, never
  // beside a conversation and never in the rail, with its fields in order.
  await win.locator(".tasks button.rail-new").click();
  const request = win.locator(".main .new-task textarea#new-task-text");
  await request.waitFor({ state: "visible", timeout: 10_000 });
  assert.equal(await view(), "form", "the list's New session button, from Overview");
  assert.equal(await win.locator(".tasks .new-task").count(), 0, "the form is drawn in the rail");
  const labels = await win.evaluate(() => [...document.querySelectorAll(".main .new-task-form label.label")].map((l) => l.getAttribute("for")));
  assert.deepEqual(labels, ["new-task-text", "new-task-name", "new-task-workspace", "new-task-run-as"], "the form's fields aren't the request, its name, Workspace, Run as");
  // Esc in a field leaves the form open, and Esc on the wordmark closes it.
  await request.fill("a request kept while hidden");
  await request.focus();
  await win.keyboard.press("Escape");
  await sleep(300);
  assert.equal(await view(), "form", "Esc in the form's Request field closed the form");
  await wordmark.focus();
  await win.keyboard.press("Escape");
  await overview.waitFor({ state: "visible", timeout: 5_000 });
  assert.equal(await view(), "overview", "Esc outside a field, with the form open");
  // Hidden, the form is out of the tab order and what was typed is kept.
  assert.equal(await win.locator(".main .form-view").getAttribute("hidden"), "", "the hidden form has no hidden attribute");
  await row.click();
  await conversation.waitFor({ state: "visible", timeout: 10_000 });
  await win.locator(".tasks button.rail-new").click();
  await request.waitFor({ state: "visible", timeout: 10_000 });
  assert.equal(await view(), "form", "the rail's New session button, from a conversation");
  assert.equal(await selectedRows(), 0, "a row is marked selected beside the form");
  assert.equal(await request.inputValue(), "a request kept while hidden");

  // Every request the window made went to bunki-core.
  const loadedFrom = await win.evaluate(() => [location.href, ...performance.getEntriesByType("resource").map((e) => e.name)]);
  for (const url of [...loadedFrom, ...asked]) {
    assert.equal(new URL(url).origin, origin, `the window asked ${url.slice(0, 80)} for something, which isn't bunki-core`);
  }
  await cdp.detach();

  await closeAndCheckGone(t, app, exited);
});

// One window per workspace. A second workspace, "other", is added to the
// fixture: niwa lists it beside the fixture's own, with one session of its
// own, so a window on either workspace can show it lists only its own.
const OTHER_SESSION = "other-session";

/** Adds the other workspace and its session to the fake niwa's answers; returns its root. */
function addOtherWorkspace(work, layout) {
  const root = join(work, "other");
  const instance = join(root, "inst-1");
  mkdirSync(instance, { recursive: true });
  const listing = join(layout.NiwaDir, "stdout.txt");
  const doc = JSON.parse(readFileSync(listing, "utf8"));
  doc.workspaces.push({ root, names: ["other"], state: "ok" });
  doc.sessions.push({
    session: {
      dispatch_id: "f0e1d2c3-b4a5-4968-8776-655443322110",
      session_id: "d1e2f3a4-0b1c-4d2e-8f3a-5b6c7d8e9f0a",
      short_id: "d1e2f3a4",
      session_name: OTHER_SESSION,
      instance_name: "inst-1",
      instance_path: instance,
      workspace_root: root,
      agent: "claude",
    },
    exists: "yes",
    has_instance: true,
    created: "2026-11-30T10:05:00Z",
  });
  writeFileSync(listing, JSON.stringify(doc));
  const workspaces = join(layout.NiwaDir, "workspace.stdout.txt");
  const list = JSON.parse(readFileSync(workspaces, "utf8"));
  list.workspaces.push({ name: "other", root, state: "ok", instances: 1, repos: 1 });
  writeFileSync(workspaces, JSON.stringify(list));
  return root;
}

/** The app's windows on bunki-core's page, as the DevTools protocol sees them. */
function corePages(app) {
  return app.pages().filter((p) => p.url().startsWith("http://127.0.0.1:7471/"));
}

/** The workspace a window's address names, or null for a chooser. */
function workspaceOfPage(page) {
  return new URL(page.url()).searchParams.get("workspace");
}

/** The names of the sessions a window's rail lists. */
function railNames(page) {
  return page.evaluate(() => [...document.querySelectorAll(".task-list li button.task .task-name")].map((e) => e.textContent.trim()));
}

/** Presses New window in the menu under the workspace's name. */
async function openNewWindow(page) {
  await page.locator(".topbar .topbar-workspace").click();
  await page.locator(".workspace-menu").getByText("New window", { exact: true }).click();
}

/** Waits until the app has a window on bunki-core's page whose workspace is root. */
async function pageOn(app, root, ms = 10_000) {
  let found;
  assert.ok(
    await waitFor(() => {
      found = corePages(app).find((p) => workspaceOfPage(p) === root);
      return found !== undefined;
    }, ms),
    `no window on ${root}: ${corePages(app).map((p) => p.url())}`,
  );
  return found;
}

function readWindowRecord(home) {
  return JSON.parse(readFileSync(join(home, ".config", "bunki", "windows.json"), "utf8"));
}

/**
 * Makes niwa list the workspace by a link it was registered through, and its
 * session by the folder the link leads to, and saves a window under the link,
 * at place when there is one.
 */
function saveWindowUnderLink(work, home, layout, place) {
  const link = join(work, "link");
  symlinkSync(layout.Workspace, link);
  const workspaces = join(layout.NiwaDir, "workspace.stdout.txt");
  const list = JSON.parse(readFileSync(workspaces, "utf8"));
  assert.deepEqual(list.workspaces.map((w) => w.root), [layout.Workspace], "the fixture's workspaces changed");
  list.workspaces[0].root = link;
  writeFileSync(workspaces, JSON.stringify(list));
  const places = place === undefined ? {} : { places: [{ root: link, ...place }] };
  mkdirSync(join(home, ".config", "bunki"), { recursive: true, mode: 0o700 });
  writeFileSync(join(home, ".config", "bunki", "windows.json"), JSON.stringify({ version: 1, default: link, open: [link], ...places }), { mode: 0o600 });
}

test("a window saved under a link to its workspace signs in, and opens on the folder with its sessions", async (t) => {
  const { work, home, layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0", windowRecord: null });
  saveWindowUnderLink(work, home, layout);

  // The home is fresh, so the window lists sessions only if the start code
  // came through the redirect.
  const { app, exited } = await launch(t, env);
  const win = await pageOn(app, layout.Workspace);
  await win.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });
  assert.equal(await win.locator(".main .chooser").count(), 0, "the window asks for a workspace");
  assert.equal(new URL(win.url()).hash, "", "the start code is still in the address");
  await closeAndCheckGone(t, app, exited);
  assert.deepEqual(readWindowRecord(home).open, [layout.Workspace], "the record keeps the window under the link");
});

test("the first start asks which workspace the window shows, and the next start opens on it without asking", async (t) => {
  const { work, home, layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0", windowRecord: null });
  const other = addOtherWorkspace(work, layout);

  const first = await launch(t, env);
  const win = await first.app.firstWindow();
  const chooser = win.locator(".main .chooser");
  await chooser.waitFor({ state: "visible", timeout: 10_000 });
  assert.equal(workspaceOfPage(win), null, "the first window's address names a workspace");
  // The chooser is there before niwa's list is, and reading the choices doesn't wait.
  await chooser.locator("button.chooser-choice").first().waitFor({ state: "visible", timeout: 10_000 });
  const choices = await chooser.locator("button.chooser-choice .chooser-root").allInnerTexts();
  assert.deepEqual(choices.map((c) => c.trim()).sort(), [layout.Workspace, other].sort(), "the chooser doesn't offer niwa's workspaces");
  assert.deepEqual(await railNames(win), [], "a window with no workspace lists sessions");

  await chooser.locator("button.chooser-choice", { hasText: other }).click();
  await win.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });
  assert.equal(workspaceOfPage(win), other, "the pick isn't in the window's address");
  assert.deepEqual(await railNames(win), [OTHER_SESSION], "the window lists another workspace's sessions");
  assert.equal(await win.locator(".topbar .topbar-workspace").innerText(), "other", "the top bar doesn't name the workspace");
  assert.ok(await waitFor(() => readWindowRecord(home).default === other, 5_000), "the pick isn't the record's default");
  const mode = statSync(join(home, ".config", "bunki", "windows.json")).mode & 0o777;
  assert.equal(mode, 0o600, "the window record isn't owner-only");
  await closeAndCheckGone(t, first.app, first.exited);
  const { places, ...rest } = readWindowRecord(home);
  assert.deepEqual(rest, { version: 1, default: other, open: [other] }, "the record after the quit");
  assert.deepEqual(places.map((p) => p.root), [other], "the window's place isn't its workspace's");

  const second = await launch(t, env);
  const again = await second.app.firstWindow();
  await again.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });
  assert.equal(workspaceOfPage(again), other, "the next start isn't on the picked workspace");
  assert.equal(await again.locator(".main .chooser").count(), 0, "the next start asks again");
  assert.deepEqual(await railNames(again), [OTHER_SESSION]);
  await closeAndCheckGone(t, second.app, second.exited);
});

test("two windows on two workspaces each list their own sessions, a quit reopens both, and only bunki-core's page opens a window", async (t) => {
  const { work, home, layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  const other = addOtherWorkspace(work, layout);
  // A stand-in default browser, so a refused window.open can be seen to go
  // nowhere else.
  const browserDir = join(work, "browser");
  mkdirSync(browserDir);
  const opened = join(browserDir, "opened.log");
  writeExec(join(browserDir, "xdg-open"), `printf '%s\\n' "$*" >> '${opened}'`);
  const launchEnv = { ...env, PATH: `${browserDir}:${env.PATH}` };
  const openedLines = () => (existsSync(opened) ? readFileSync(opened, "utf8").trim().split("\n") : []);

  const first = await launch(t, launchEnv);
  const win = await first.app.firstWindow();
  await win.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });
  assert.equal(workspaceOfPage(win), layout.Workspace);

  // New window opens a window of the app's own on the chooser; picking the
  // other workspace there leaves each window listing only its own sessions.
  await openNewWindow(win);
  assert.ok(await waitFor(() => corePages(first.app).length === 2, 10_000), "New window opened no window");
  assert.equal(await first.app.windowCount(), 2);
  const added = corePages(first.app).find((p) => p !== win);
  await added.locator(".main .chooser").waitFor({ state: "visible", timeout: 10_000 });
  await added.locator("button.chooser-choice", { hasText: other }).click();
  await added.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });
  assert.deepEqual(await railNames(win), [layout.TaskName], "the first window lists another workspace's session");
  assert.deepEqual(await railNames(added), [OTHER_SESSION], "the second window lists another workspace's session");

  // The window main opened is locked as the first is: an outside address
  // doesn't load in it, and its own window.open to an outside address opens
  // no window.
  const addedAt = added.url();
  await added.evaluate(() => {
    window.location.href = "http://127.0.0.1:7472/";
  });
  await sleep(1_000);
  assert.equal(added.url(), addedAt, "the second window went to another port");
  await added.evaluate(() => {
    window.open("https://example.com/bunki-test/from-second");
  });
  assert.ok(await waitFor(() => openedLines().includes("https://example.com/bunki-test/from-second"), 5_000), "the outside address didn't reach the default browser");
  assert.equal(await first.app.windowCount(), 2, "the second window's window.open opened a window");

  // window.open at bunki-core's root on a workspace that has a window
  // brings that window forward and opens none. Anything else at bunki-core's
  // origin opens nothing anywhere: another path, another query key, a
  // fragment, credentials in the address.
  await win.evaluate((root) => {
    window.open(`/?workspace=${encodeURIComponent(root)}`);
  }, other);
  await sleep(1_000);
  assert.equal(await first.app.windowCount(), 2, "window.open on an open workspace opened another window");
  const refused = [
    "/api/tasks",
    "/index.html",
    `/?workspace=${encodeURIComponent(other)}&view=all`,
    "/?view=all",
    "/#top",
    "http://user:pass@127.0.0.1:7471/",
    "http://localhost:7471/",
  ];
  for (const href of refused) {
    await win.evaluate((to) => {
      window.open(to);
    }, href);
  }
  await sleep(1_500);
  assert.equal(await first.app.windowCount(), 2, "a window.open the app should refuse opened a window");
  const fromCore = openedLines().filter((line) => line.includes("127.0.0.1:7471"));
  assert.deepEqual(fromCore, [], "an address at bunki-core's origin reached the default browser");

  assert.ok(
    await waitFor(() => {
      const r = readWindowRecord(home);
      return r.open.length === 2 && r.open.includes(layout.Workspace) && r.open.includes(other);
    }, 5_000),
    `the record doesn't hold both windows: ${JSON.stringify(readWindowRecord(home))}`,
  );

  // A quit as a session's end brings it, SIGTERM, keeps both.
  first.proc.kill("SIGTERM");
  const how = await Promise.race([first.exited, sleep(5_000).then(() => "timeout")]);
  assert.notEqual(how, "timeout", "the app didn't quit within 5 seconds of SIGTERM");
  assert.ok(await waitFor(() => pgrep("bunki") === "" && pgrep("bunki-core") === "", 5_000), "a bunki process outlived SIGTERM");
  const kept = readWindowRecord(home);
  assert.deepEqual([...kept.open].sort(), [layout.Workspace, other].sort(), "the record after SIGTERM");

  const second = await launch(t, launchEnv);
  await second.app.firstWindow();
  const one = await pageOn(second.app, layout.Workspace);
  const oneReads = watchListReads(one);
  const two = await pageOn(second.app, other);
  const twoReads = watchListReads(two);
  // A reopened window once listed nothing for the whole wait (bunki#404), so a
  // wait that fails says what its window showed. A longer wait could hide it.
  const lists = (page, about) =>
    waitOrReport(
      () => page.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 }),
      () => windowReport(page, about),
      (line) => t.diagnostic(line),
    );
  await lists(one, { other: two, reads: oneReads });
  await lists(two, { other: one, reads: twoReads });
  assert.equal(await second.app.windowCount(), 2, "the next start didn't open exactly the two windows");
  assert.deepEqual(await railNames(one), [layout.TaskName]);
  assert.deepEqual(await railNames(two), [OTHER_SESSION]);
  await closeAndCheckGone(t, second.app, second.exited);
  assert.deepEqual([...readWindowRecord(home).open].sort(), [layout.Workspace, other].sort(), "closing the windows to quit dropped one from the record");
});

test("a window whose workspace niwa no longer lists opens on the chooser, saying so, and the record waits for a pick", async (t) => {
  const { work, home, layout, env } = setUp(t, {
    withNiwa: true,
    kotoVersion: "0.56.0",
    windowRecord: { version: 1, default: "/gone/workspace", open: ["/gone/workspace"] },
  });
  addOtherWorkspace(work, layout);
  const { app, exited } = await launch(t, env);
  const win = await app.firstWindow();
  const chooser = win.locator(".main .chooser");
  await chooser.waitFor({ state: "visible", timeout: 10_000 });
  assert.match(await chooser.locator(".chooser-gone").innerText(), /\/gone\/workspace/, "the chooser doesn't name the folder niwa no longer lists");
  assert.equal(workspaceOfPage(win), "/gone/workspace");
  await sleep(1_000);
  assert.equal(readWindowRecord(home).default, "/gone/workspace", "the record changed before a pick");
  await chooser.locator("button.chooser-choice", { hasText: layout.Workspace }).click();
  await win.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });
  assert.ok(await waitFor(() => readWindowRecord(home).default === layout.Workspace, 5_000), "the pick isn't the record's default");
  await closeAndCheckGone(t, app, exited);
});

// The window has no system title bar: the top bar is the title bar. These
// are read and driven through the X server, as a person's mouse would:
// _MOTIF_WM_HINTS asks for no decorations, the window manager draws no frame
// (_NET_FRAME_EXTENTS), a top-bar control takes its click without moving the
// window, a drag on the top bar moves it, a double-click maximizes and
// restores it, the window controls drawn over the top bar's right end
// maximize, restore, minimize and close it, and every edge and a corner
// resize it.
function xprop(id, name) {
  return execFileSync("xprop", ["-id", id, name], { encoding: "utf8" });
}

/** An X window's outer box on the screen. */
function geometry(id) {
  const out = execFileSync("xwininfo", ["-id", id], { encoding: "utf8" });
  const n = (label) => Number(new RegExp(`${label}:\\s+(-?\\d+)`).exec(out)?.[1]);
  return { x: n("Absolute upper-left X"), y: n("Absolute upper-left Y"), w: n("Width"), h: n("Height") };
}

/**
 * The box the page draws in, inside the shadow a client-drawn window may
 * keep around it (_GTK_FRAME_EXTENTS: left, right, top, bottom).
 */
function contentBox(id) {
  const g = geometry(id);
  const m = /= (\d+), (\d+), (\d+), (\d+)/.exec(xprop(id, "_GTK_FRAME_EXTENTS"));
  const [l, r, top, b] = m === null ? [0, 0, 0, 0] : m.slice(1).map(Number);
  return { x: g.x + l, y: g.y + top, w: g.w - l - r, h: g.h - top - b };
}

function maximized(id) {
  const state = xprop(id, "_NET_WM_STATE");
  return state.includes("_NET_WM_STATE_MAXIMIZED_VERT") && state.includes("_NET_WM_STATE_MAXIMIZED_HORZ");
}

function xdo(...args) {
  execFileSync("xdotool", args.map(String));
}

/** The X id of the window the window manager says is active, or "" when there's none. */
function activeWindow() {
  return spawnSync("xdotool", ["getactivewindow"], { encoding: "utf8" }).stdout.trim();
}

/** Presses at from, moves to to in steps, and lets go, as a hand would. */
async function xdrag(from, to) {
  xdo("mousemove", from.x, from.y);
  await sleep(150);
  xdo("mousedown", 1);
  await sleep(200);
  for (let i = 1; i <= 4; i++) {
    xdo("mousemove", Math.round(from.x + ((to.x - from.x) * i) / 4), Math.round(from.y + ((to.y - from.y) * i) / 4));
    await sleep(120);
  }
  xdo("mouseup", 1);
  await sleep(700);
}

async function xclick(at, repeat = 1) {
  xdo("mousemove", at.x, at.y);
  await sleep(150);
  xdo("click", "--repeat", repeat, "--delay", 80, 1);
  await sleep(900);
}

/** The X ids of the app's shown windows, once there are count. */
async function shownWindows(pid, count) {
  let ids = [];
  const read = () => {
    // xdotool exits 1 when it finds none.
    const out = spawnSync("xdotool", ["search", "--onlyvisible", "--pid", String(pid)], { encoding: "utf8" }).stdout;
    ids = out.split("\n").filter((l) => l !== "");
    return ids.length === count;
  };
  assert.ok(await waitFor(read, 10_000), `expected ${count} shown X windows for the app, found ${ids.length}`);
  return ids;
}

/** Whether two boxes are the same but for a pixel or two of the window manager's rounding. */
function sameBox(a, b) {
  return ["x", "y", "w", "h"].every((k) => Math.abs(a[k] - b[k]) <= 2);
}

test("windows come back at their own size and place, on the screen, and maximized when they were", async (t) => {
  const { work, home, layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  const other = addOtherWorkspace(work, layout);
  const roots = [layout.Workspace, other];
  const writeRecord = (record) => writeFileSync(join(home, ".config", "bunki", "windows.json"), JSON.stringify(record), { mode: 0o600 });
  const quit = async (run) => {
    run.proc.kill("SIGTERM");
    const how = await Promise.race([run.exited, sleep(5_000).then(() => "timeout")]);
    assert.notEqual(how, "timeout", "the app didn't quit within 5 seconds of SIGTERM");
  };
  // A list may be folded in the narrower window, its rows there and not seen.
  const ready = async (run) => {
    for (const root of roots) {
      await (await pageOn(run.app, root)).locator(".task-list li button.task").first().waitFor({ state: "attached", timeout: 10_000 });
    }
  };
  // The width of each workspace's page, which tells whose window is whose.
  const widths = async (run) => {
    const all = [];
    for (const root of roots) {
      all.push(await (await pageOn(run.app, root)).evaluate(() => window.innerWidth));
    }
    return all;
  };
  const byWidth = (ids) => ids.map(contentBox).sort((a, b) => a.w - b.w);

  writeRecord({ version: 1, default: layout.Workspace, open: roots });
  const first = await launch(t, env);
  await ready(first);
  const [a, b] = await shownWindows(first.proc.pid, 2);
  xdo("windowsize", a, 740, 690);
  xdo("windowmove", a, 100, 80);
  xdo("windowsize", b, 980, 720);
  xdo("windowmove", b, 400, 200);
  await sleep(1_500);
  const wide = await widths(first);
  assert.ok(Math.abs(wide[0] - wide[1]) > 100, `the two windows aren't different sizes: ${wide}`);
  // The last move comes less than half a second before the quit.
  xdo("windowmove", b, 460, 260);
  await sleep(200);
  const boxes = byWidth([a, b]);
  await quit(first);
  assert.deepEqual(readWindowRecord(home).places.map((p) => p.root).sort(), [...roots].sort(), "the record doesn't hold both places");

  const second = await launch(t, env);
  await ready(second);
  const ids = await shownWindows(second.proc.pid, 2);
  assert.ok(
    await waitFor(() => byWidth(ids).every((box, i) => sameBox(box, boxes[i])), 5_000),
    `the windows were at ${JSON.stringify(boxes)} and came back at ${JSON.stringify(byWidth(ids))}`,
  );
  const again = await widths(second);
  assert.ok(again.every((w, i) => Math.abs(w - wide[i]) <= 2), `the workspaces' windows were ${wide} wide and came back ${again} wide`);
  await quit(second);

  // One kept beyond any display.
  const screen = { w: 1600, h: 1000 };
  const place = { x: 5000, y: 4000, width: 900, height: 700, maximized: false };
  writeRecord({ version: 1, default: null, open: [other], places: [{ root: other, ...place }] });
  const third = await launch(t, env);
  await pageOn(third.app, other);
  const [far] = await shownWindows(third.proc.pid, 1);
  const inside = () => {
    const box = contentBox(far);
    return box.x >= 0 && box.y >= 0 && box.x + box.w <= screen.w && box.y + box.h <= screen.h;
  };
  assert.ok(await waitFor(inside, 5_000), `the window isn't wholly on the screen: ${JSON.stringify(contentBox(far))}`);
  await quit(third);

  // One kept maximized, unmaximized with a double-click on its top bar.
  writeRecord({ version: 1, default: null, open: [other], places: [{ root: other, ...place, x: 300, y: 200, maximized: true }] });
  const fourth = await launch(t, env);
  const page = await pageOn(fourth.app, other);
  await page.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });
  const [big] = await shownWindows(fourth.proc.pid, 1);
  assert.ok(await waitFor(() => maximized(big), 5_000), "the window didn't come back maximized");
  await sleep(500);
  const fill = await page.evaluate(() => {
    const rect = document.querySelector(".topbar .topbar-fill").getBoundingClientRect();
    return { x: rect.left + rect.width / 2, y: rect.top + rect.height / 2 };
  });
  const box = contentBox(big);
  await xclick({ x: Math.round(box.x + fill.x), y: Math.round(box.y + fill.y) }, 2);
  assert.ok(await waitFor(() => !maximized(big), 3_000), "a double-click on the top bar didn't restore the window");
  assert.ok(
    await waitFor(() => sameBox(contentBox(big), { x: 300, y: 200, w: 900, h: 700 }), 5_000),
    `the window unmaximized to ${JSON.stringify(contentBox(big))}`,
  );
  await quit(fourth);
  const [kept] = readWindowRecord(home).places;
  assert.equal(kept.maximized, false, "the record still says maximized");
  assert.ok(sameBox({ x: kept.x, y: kept.y, w: kept.width, h: kept.height }, { x: 300, y: 200, w: 900, h: 700 }), `the record after unmaximizing: ${JSON.stringify(kept)}`);
});

test("a window saved under a link opens at its size and place, and the record keeps them for the folder from then on", async (t) => {
  const { work, home, layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0", windowRecord: null });
  saveWindowUnderLink(work, home, layout, { x: 300, y: 200, width: 900, height: 700, maximized: false });
  const kept = () => {
    const place = readWindowRecord(home).places.find((p) => p.root === layout.Workspace);
    return place && { x: place.x, y: place.y, w: place.width, h: place.height };
  };
  const keeps = (box) => waitFor(() => kept() !== undefined && sameBox(kept(), box), 5_000);
  const opensAt = async (run, box) => {
    await (await pageOn(run.app, layout.Workspace)).locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });
    const [id] = await shownWindows(run.proc.pid, 1);
    assert.ok(await waitFor(() => sameBox(contentBox(id), box), 5_000), `the window opened at ${JSON.stringify(contentBox(id))}, not ${JSON.stringify(box)}`);
    return id;
  };

  const saved = { x: 300, y: 200, w: 900, h: 700 };
  const first = await launch(t, env);
  const id = await opensAt(first, saved);
  assert.ok(await keeps(saved), `the record has ${JSON.stringify(kept())} for the folder`);

  xdo("windowsize", id, 1000, 700);
  xdo("windowmove", id, 120, 90);
  await sleep(1_000);
  const moved = contentBox(id);
  assert.ok(!sameBox(moved, saved), "the window didn't move");
  assert.ok(await keeps(moved), `the window is at ${JSON.stringify(moved)} and the record has ${JSON.stringify(kept())} for the folder`);
  await closeAndCheckGone(t, first.app, first.exited);
  assert.deepEqual(readWindowRecord(home).open, [layout.Workspace], "the record keeps the window under the link");

  const second = await launch(t, env);
  await opensAt(second, moved);
  await closeAndCheckGone(t, second.app, second.exited);
});

test("a closed window opened again with New window goes back to its place when its workspace is picked, and a double click opens nothing", async (t) => {
  const { work, home, layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  const other = addOtherWorkspace(work, layout);
  const place = { x: 420, y: 260, width: 760, height: 700, maximized: false };
  writeFileSync(
    join(home, ".config", "bunki", "windows.json"),
    JSON.stringify({ version: 1, default: layout.Workspace, open: [layout.Workspace, other], places: [{ root: other, ...place }] }),
    { mode: 0o600 },
  );
  const keptPlace = () => readWindowRecord(home).places.find((p) => p.root === other);
  const isKept = () => {
    const { x, y, width: w, height: h, maximized: max } = keptPlace();
    return !max && sameBox({ x, y, w, h }, { x: place.x, y: place.y, w: place.width, h: place.height });
  };

  const first = await launch(t, env);
  const win = await pageOn(first.app, layout.Workspace);
  await win.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });
  const closing = await pageOn(first.app, other);
  await closing.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });
  const both = await shownWindows(first.proc.pid, 2);
  const boxes = both.map(contentBox);
  await closing.close();
  const [stays] = await shownWindows(first.proc.pid, 1);
  const was = boxes[both.findIndex((id) => id !== stays)];
  // Past the grace in which a closed window still counts as open.
  assert.ok(await waitFor(() => !readWindowRecord(home).open.includes(other), 5_000), "the closed window stayed in the record");
  assert.ok(isKept(), `the closed window's place is ${JSON.stringify(keptPlace())}`);

  await openNewWindow(win);
  const added = await pageOn(first.app, null);
  const choice = added.locator("button.chooser-choice", { hasText: other });
  await choice.waitFor({ state: "visible", timeout: 10_000 });
  const id = (await shownWindows(first.proc.pid, 2)).find((w) => w !== stays);
  await sleep(1_000);
  assert.ok(!sameBox(contentBox(id), was), "the chooser opened at the closed window's place already");
  // A real double click, whose second click comes after the pick.
  const from = contentBox(id);
  const rect = await choice.boundingBox();
  xdo("mousemove", Math.round(from.x + rect.x + rect.width / 2), Math.round(from.y + rect.y + rect.height / 2));
  await sleep(150);
  xdo("click", "--repeat", 2, "--delay", 120, 1);
  await pageOn(first.app, other);
  assert.ok(
    await waitFor(() => sameBox(contentBox(id), was), 5_000),
    `the window was at ${JSON.stringify(was)} and came back at ${JSON.stringify(contentBox(id))}`,
  );
  await sleep(1_000);
  assert.ok(await added.locator(".main .overview").isVisible(), "the second click opened something");
  assert.equal(await added.locator(".main .conversation").count(), 0, "the second click opened a session");
  assert.ok(isKept(), `the place became ${JSON.stringify(keptPlace())}`);

  // A click made after the move is the page's.
  await added.locator(".task-list li button.task").first().click();
  await added.locator(".main .conversation").waitFor({ state: "visible", timeout: 10_000 });

  first.proc.kill("SIGTERM");
  const how = await Promise.race([first.exited, sleep(5_000).then(() => "timeout")]);
  assert.notEqual(how, "timeout", "the app didn't quit within 5 seconds of SIGTERM");
  assert.ok(isKept(), `the place after the quit is ${JSON.stringify(keptPlace())}`);

  const second = await launch(t, env);
  await pageOn(second.app, other);
  const ids = await shownWindows(second.proc.pid, 2);
  assert.ok(
    await waitFor(() => ids.some((w) => sameBox(contentBox(w), was)), 5_000),
    `no window came back at ${JSON.stringify(was)}: ${JSON.stringify(ids.map(contentBox))}`,
  );
  await closeAndCheckGone(t, second.app, second.exited);
});

test("the window has no system title bar: the top bar drags and maximizes it, its controls and the window controls work, and every edge resizes it", async (t) => {
  const { layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0", items: 4 });
  // The window controls follow the desktop's button layout, which a GNOME
  // session without its settings daemon leaves at close alone. Name the
  // three this case clicks, as Ubuntu's default does.
  mkdirSync(join(env.HOME, ".config", "gtk-3.0"), { recursive: true });
  writeFileSync(join(env.HOME, ".config", "gtk-3.0", "settings.ini"), "[Settings]\ngtk-decoration-layout=menu:minimize,maximize,close\n");
  const { app, proc, exited } = await launch(t, { ...env, CLAUDE_CONFIG_DIR: layout.ClaudeHome });
  const win = await app.firstWindow();
  const row = win.locator(".task-list li button.task").first();
  await row.waitFor({ state: "visible", timeout: 10_000 });
  const id = appWindow(proc.pid);

  // No decorations asked for, none drawn.
  const hints = /= (.*)$/m.exec(xprop(id, "_MOTIF_WM_HINTS"))?.[1].split(",").map((v) => Number(v.trim()));
  assert.ok(hints !== undefined && (hints[0] & 2) === 2 && hints[2] === 0, `the window asks for decorations: ${hints}`);
  const extents = /= (.*)$/m.exec(xprop(id, "_NET_FRAME_EXTENTS"))?.[1];
  if (extents !== undefined) {
    assert.deepEqual(extents.split(",").map((v) => Number(v.trim())), [0, 0, 0, 0], "the window manager draws a frame");
  }

  // Somewhere with room on every side, at a size smaller than the screen.
  xdo("windowsize", id, 900, 700);
  xdo("windowmove", id, 300, 150);
  await sleep(800);

  // A page point on the screen: the content box's corner plus the page's
  // own coordinates.
  const onScreen = async (selector) => {
    const box = contentBox(id);
    const r = await win.evaluate((sel) => {
      const rect = document.querySelector(sel).getBoundingClientRect();
      return { x: rect.left + rect.width / 2, y: rect.top + rect.height / 2 };
    }, selector);
    return { x: Math.round(box.x + r.x), y: Math.round(box.y + r.y) };
  };

  // A top-bar control takes its click and the window doesn't move: the
  // wordmark, clicked with a session open, goes home.
  await row.click();
  await win.locator(".main .conversation").waitFor({ state: "visible", timeout: 10_000 });
  const before = geometry(id);
  await xclick(await onScreen(".topbar button.wordmark"));
  await win.locator(".main .overview").waitFor({ state: "visible", timeout: 5_000 });
  assert.deepEqual(geometry(id), before, "clicking the wordmark moved the window");

  // A drag on the top bar's empty part moves the window.
  const grip = await onScreen(".topbar .topbar-fill");
  await xdrag(grip, { x: grip.x + 80, y: grip.y + 50 });
  const moved = geometry(id);
  t.diagnostic(`a drag of 80,50 on the top bar moved the window ${moved.x - before.x},${moved.y - before.y}`);
  // The window manager takes the start of a drag as its threshold, so the
  // window follows for most of the way, never further.
  const [dx, dy] = [moved.x - before.x, moved.y - before.y];
  assert.ok(dx >= 40 && dx <= 90 && dy >= 25 && dy <= 60, `the drag moved the window ${dx},${dy}`);

  // With the list laid over the page, a press on the bar's empty part puts the
  // list away. After it the bar drags the window again. The smallest window has room
  // for the list at its usual width, and none for the widest.
  await win.locator(".list-edge").focus();
  await win.keyboard.press("End");
  xdo("windowsize", id, 720, 700);
  await win.locator(".tasks.bar").waitFor({ timeout: 5_000 });
  // The left side takes no press for 700 ms after its shape changed.
  await sleep(1_000);
  await xclick(await onScreen("button.rail-fold"));
  await win.locator(".tasks.over").waitFor({ timeout: 5_000 });
  await sleep(500);
  const still = geometry(id);
  await xclick(await onScreen(".topbar .topbar-fill"));
  await win.locator(".tasks.bar").waitFor({ timeout: 5_000 });
  assert.deepEqual(geometry(id), still, "putting the list away moved the window");
  await sleep(500);
  const hold = await onScreen(".topbar .topbar-fill");
  await xdrag(hold, { x: hold.x - 80, y: hold.y - 50 });
  const back = geometry(id);
  assert.ok(back.x - still.x <= -40 && back.y - still.y <= -25, `once the list was away, a drag on the top bar moved the window ${back.x - still.x},${back.y - still.y}`);
  xdo("windowsize", id, 900, 700);
  xdo("windowmove", id, moved.x, moved.y);
  await sleep(800);

  // A double-click maximizes and a second restores.
  await xclick(await onScreen(".topbar .topbar-fill"), 2);
  assert.ok(await waitFor(() => maximized(id), 3_000), "a double-click on the top bar didn't maximize the window");
  await xclick(await onScreen(".topbar .topbar-fill"), 2);
  assert.ok(await waitFor(() => !maximized(id), 3_000), "a second double-click didn't restore the window");
  await sleep(500);

  // The window controls sit right of the area the page may draw in, over
  // the top bar: minimize, maximize, close, each a third of it.
  const controls = async () => {
    const box = contentBox(id);
    const area = await win.evaluate(() => {
      const r = navigator.windowControlsOverlay.getTitlebarAreaRect();
      return { right: r.right, height: r.height, width: window.innerWidth, visible: navigator.windowControlsOverlay.visible };
    });
    assert.ok(area.visible, "the window controls overlay isn't on");
    const third = (area.width - area.right) / 3;
    const at = (i) => ({ x: Math.round(box.x + area.right + third * (i + 0.5)), y: Math.round(box.y + area.height / 2) });
    return { minimize: at(0), maximize: at(1), close: at(2) };
  };
  await xclick((await controls()).maximize);
  assert.ok(await waitFor(() => maximized(id), 3_000), "the maximize control didn't maximize the window");
  await xclick((await controls()).maximize);
  assert.ok(await waitFor(() => !maximized(id), 3_000), "the maximize control didn't restore the window");
  await xclick((await controls()).minimize);
  assert.ok(
    await waitFor(() => xprop(id, "_NET_WM_STATE").includes("_NET_WM_STATE_HIDDEN") || mapState(id) !== "IsViewable", 3_000),
    "the minimize control didn't minimize the window",
  );
  xdo("windowactivate", id);
  assert.ok(await waitFor(() => mapState(id) === "IsViewable", 3_000), "the window didn't come back");
  xdo("windowsize", id, 900, 700);
  xdo("windowmove", id, 300, 150);
  await sleep(800);

  // Every edge and a corner. The grip is just inside the page's edge, or,
  // when the window keeps a shadow round it, just outside, where the
  // resize border is then drawn.
  const resize = async (name, grip, by, grew) => {
    for (const inset of [2, -4]) {
      const b = contentBox(id);
      const from = grip(b, inset);
      const was = geometry(id);
      await xdrag(from, { x: from.x + by.x, y: from.y + by.y });
      const now = geometry(id);
      if (grew(was, now)) {
        t.diagnostic(`${name}: ${was.w}x${was.h} at ${was.x},${was.y} became ${now.w}x${now.h} at ${now.x},${now.y} (grip ${inset} inside)`);
        return;
      }
    }
    assert.fail(`dragging the ${name} didn't resize the window`);
  };
  const midY = (b) => b.y + Math.round(b.h / 2);
  const midX = (b) => b.x + Math.round(b.w / 2);
  await resize("right edge", (b, i) => ({ x: b.x + b.w - 1 - i, y: midY(b) }), { x: 60, y: 0 }, (a, z) => z.w >= a.w + 40);
  await resize("bottom edge", (b, i) => ({ x: midX(b), y: b.y + b.h - 1 - i }), { x: 0, y: 50 }, (a, z) => z.h >= a.h + 30);
  await resize("left edge", (b, i) => ({ x: b.x + i, y: midY(b) }), { x: -60, y: 0 }, (a, z) => z.w >= a.w + 40);
  await resize("top edge", (b, i) => ({ x: midX(b) + 100, y: b.y + i }), { x: 0, y: -50 }, (a, z) => z.h >= a.h + 30);
  await resize(
    "bottom-right corner",
    (b, i) => ({ x: b.x + b.w - 1 - i, y: b.y + b.h - 1 - i }),
    { x: 50, y: 40 },
    (a, z) => z.w >= a.w + 30 && z.h >= a.h + 20,
  );

  // The close control closes the window, which quits the app.
  const closedAt = Date.now();
  await xclick((await controls()).close);
  const how = await Promise.race([exited, sleep(5_000).then(() => "timeout")]);
  assert.notEqual(how, "timeout", "the close control didn't quit the app within 5 seconds");
  assert.ok(await waitFor(() => pgrep("bunki") === "" && pgrep("bunki-core") === "", Math.max(0, closedAt + 5_000 - Date.now())), "a bunki process outlived the close control");
});

// Under MIN_SIZE Send can leave the window (docs/notes/ui-views.md). This drags the
// real window, as a person would: the setup band's case in the smallest window sets
// only the page's size, so it passes with no limit on the window. The size is changed
// in MIN_SIZE, which this case follows.
test("the window can't be dragged narrower or lower than the app's smallest size", async (t) => {
  const { env } = setUp(t, { withNiwa: true, kotoVersion: "0.56.0" });
  const { app, proc, exited } = await launch(t, env);
  const win = await app.firstWindow();
  await win.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 10_000 });
  const id = appWindow(proc.pid);
  const start = { x: 200, y: 50, w: MIN_SIZE.width + 300, h: MIN_SIZE.height + 160 };
  xdo("windowsize", id, start.w, start.h);
  xdo("windowmove", id, start.x, start.y);
  assert.ok(await waitFor(() => sameBox(contentBox(id), start), 5_000), `the window has no room to shrink: ${JSON.stringify(contentBox(id))}`);

  // The bottom-right corner, held just inside the page's edge or just outside it, as in
  // the case above, and dragged to 250 pixels short of the smallest size each way.
  for (const inset of [2, -4]) {
    const was = contentBox(id);
    const corner = { x: was.x + was.w - 1 - inset, y: was.y + was.h - 1 - inset };
    await xdrag(corner, { x: was.x + MIN_SIZE.width - 250, y: was.y + MIN_SIZE.height - 250 });
    if (!sameBox(contentBox(id), was)) {
      break;
    }
  }
  const size = () => ({ width: contentBox(id).w, height: contentBox(id).h });
  // A slow window manager may still be on its way there.
  await waitFor(() => size().width === MIN_SIZE.width && size().height === MIN_SIZE.height, 3_000);
  const now = size();
  assert.ok(now.width < start.w && now.height < start.h, `dragging the corner in didn't make the window smaller: ${now.width}x${now.height}`);
  assert.deepEqual(now, MIN_SIZE, `the window stopped at ${now.width}x${now.height}, not at MIN_SIZE: look at both minWidth and minHeight in desktop/src/main/window.ts, since on Linux losing one lets both go`);
  await closeAndCheckGone(t, app, exited);
});
