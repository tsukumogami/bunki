// One question, on a hosted macOS runner, in the packaged app named by
// BUNKI_APP: does a quit end the app while the green button's own menu is
// open? And, with the pointer away from it, does a full-screen window come
// back at its size and place after two quits? MACWIN is macwin.swift, built.
// Each step is made with the pointer and the keyboard where the runner lets
// it, and the results say which way worked.
import { execFileSync } from "node:child_process";
import { appendFileSync, copyFileSync, existsSync, mkdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { check, connect, drive, finish, home, near, NotDriven, PORT, readRecord, say, setUp, sleep, waitFor, writeRecord } from "./common.mjs";

const { BUNKI_APP: app, MACWIN: tool, TRIAL_OUT: dir } = process.env;
mkdirSync(dir, { recursive: true });
const mac = (...args) => JSON.parse(execFileSync(tool, args.map(String), { encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] }));
const pgrep = (name) => {
  try {
    return execFileSync("pgrep", ["-x", name], { encoding: "utf8" }).trim().split("\n").map(Number);
  } catch {
    return [];
  }
};
let shots = 0;
const picture = (name) => {
  try {
    execFileSync("screencapture", ["-x", join(dir, `${String(++shots).padStart(2, "0")}-${name}.png`)], { stdio: "ignore", timeout: 10_000 });
  } catch {
    // The runner may not let a process see the screen.
  }
};

const facts = mac("info");
const { display, free } = facts;
const roots = setUp();

const appLog = join(dir, "app-output.txt");
let pid = 0;
let page = null;
/** Opens the app as Finder does, and waits until each root's window is drawn. */
async function start(...want) {
  execFileSync("open", ["-n", "--stdout", appLog, "--stderr", appLog, app, "--args", `--remote-debugging-port=${PORT}`]);
  if (!(await waitFor(() => pgrep("bunki").length === 1, 20_000))) {
    throw new Error("the app didn't start");
  }
  [pid] = pgrep("bunki");
  page = await connect();
  for (const root of want) {
    await page.on(root);
  }
  // Past the opening animation, and the half second before a place is kept.
  await sleep(2_000);
}
const shown = () => mac("windows", pid).filter((w) => w.shown);
const only = () => {
  const all = shown();
  return all.length === 1 ? all[0] : undefined;
};
const gone = () => pgrep("bunki").length === 0 && pgrep("bunki-core").length === 0;
const quit = (steps) =>
  drive(
    steps,
    "quit",
    [
      ["Command-Q", () => mac("command", 12)],
      ["the menu's Quit bunki, through accessibility", () => mac("menu", pid, "bunki", "Quit bunki")],
      ["a quit event", () => execFileSync("osascript", ["-e", `tell application "${app}" to quit`], { timeout: 10_000, stdio: "pipe" })],
      ["SIGTERM, which the app takes as a quit", () => process.kill(pid, "SIGTERM")],
    ],
    gone,
    10_000,
  );
async function clear() {
  picture("end");
  await page?.close();
  page = null;
  for (const signal of ["SIGTERM", "SIGKILL"]) {
    for (const p of [...pgrep("bunki"), ...pgrep("bunki-core")]) {
      try {
        process.kill(p, signal);
      } catch {
        // It ended by itself.
      }
    }
    if (await waitFor(gone, 6_000)) {
      return;
    }
  }
  throw new Error("the app is still running");
}

/** The middle of an element of a page, on the display. The page fills its window. */
async function middle(win, locator) {
  const r = await locator.boundingBox();
  return [Math.round(win.x + r.x + r.width / 2), Math.round(win.y + r.y + r.height / 2)];
}

/** Gives a window another size and place: pulls its corner, then its top bar. */
async function resize(steps, now, on, target) {
  await on.bringToFront();
  await sleep(500);
  const sized = () => Math.abs(now().w - target.w) <= 30 && Math.abs(now().h - target.h) <= 30;
  const pull = () => {
    const w = now();
    mac("drag", w.x + w.w - 3, w.y + w.h - 3, w.x + target.w - 3, w.y + target.h - 3);
  };
  const set = () => mac("place", pid, target.x, target.y, target.w, target.h);
  await drive(steps, "resize", [["pulling the corner", pull], ["pulling the corner again", pull], ["accessibility", set]], sized, 2_000);
  const moved = () => Math.abs(now().x - target.x) <= 30 && Math.abs(now().y - target.y) <= 30;
  const bar = async () => {
    const w = now();
    const [x, y] = await middle(w, on.locator(".topbar .topbar-fill"));
    mac("drag", x, y, x + target.x - w.x, y + target.y - w.y);
  };
  await drive(steps, "move", [["pulling the top bar", bar], ["accessibility", set]], moved, 2_000);
  // Half a second after the last change the app keeps the place, and a zoom or
  // full screen within the next second and a half takes that back.
  await sleep(4_000);
}

const fills = (w) => w !== undefined && w.w >= free.w - 24 && w.h >= free.h - 24;
const target = { x: free.x + 110, y: free.y + 70, w: 820, h: 560 };
const sameSize = (a, b) => a !== undefined && Math.abs(a.w - b.w) <= 2 && Math.abs(a.h - b.h) <= 2;

// Opens smaller than the display, so that a zoom has somewhere to go. main
// knows no places and opens at 1200 by 800.
const opens = { x: free.x + 40, y: free.y + 50, width: 700, height: 480, maximized: false };
const begin = async () => {
  writeRecord([roots.main], [{ root: roots.main, ...opens }]);
  await start(roots.main);
};
const keptPlace = () => readRecord().places?.find((p) => p.root === roots.main);
const keeps = (p, b) => p !== undefined && near({ x: p.x, y: p.y, w: p.width, h: p.height }, b);

const boundsLog = join(home, "bunki-trial-bounds.jsonl");
const readLog = () =>
  existsSync(boundsLog)
    ? readFileSync(boundsLog, "utf8")
        .split("\n")
        .filter((l) => l.endsWith("}"))
        .map((l) => JSON.parse(l))
    : [];
const CHANGE_EVENTS = ["maximize", "unmaximize", "enter-full-screen", "leave-full-screen"];
/** How long each change a mark announces took, from its first size event to the event at its end. */
function took(log) {
  return log.flatMap((mark, i) => {
    const change = /^-- about to (zoom|unzoom|go full screen|leave full screen)/.exec(mark.event)?.[1];
    if (change === undefined) {
      return [];
    }
    const after = log.slice(i + 1);
    const end = after.findIndex((l) => CHANGE_EVENTS.includes(l.event));
    if (end < 0) {
      return [`TOOK ${change}: no event at its end`];
    }
    const sizes = after.slice(0, end + 1).filter((l) => l.event === "resize");
    if (sizes.length === 0) {
      return [`TOOK ${change}: no size event before ${after[end].event}`];
    }
    const later = after.slice(end + 1).findIndex((l) => l.event?.startsWith("-- "));
    const trailing = after.slice(end + 1, later < 0 ? undefined : end + 1 + later).filter((l) => l.event === "resize").length;
    const gaps = [...sizes, after[end]].map((l, k, all) => (k === 0 ? 0 : l.at - all[k - 1].at));
    return [`TOOK ${change}: ${after[end].at - sizes[0].at} ms from the first of ${sizes.length} size events to ${after[end].event}, the longest pause ${Math.max(...gaps)} ms, ${trailing} size events after it`];
  });
}
/** A check whose marks, and the app's own readings of its windows, are printed and saved beside the results. */
async function watched(name, body) {
  const from = Date.now();
  const marks = [];
  // Each mark says where the window server has the windows, so a check that
  // breaks off has printed what it measured until then.
  const mark = (event) => {
    let boxes = "no windows read";
    try {
      boxes = shown().map(say).join(" and ") || "no window shown";
    } catch {
      // The app is gone, or the helper failed.
    }
    marks.push({ at: Date.now(), event: `-- ${event}: ${boxes}` });
    console.log(`${name}: ${event}: ${boxes}`);
  };
  await check(name, (steps) => body(steps, mark), async () => {
    mark("at the end");
    await clear();
  });
  const box = (b) => `${b.width} by ${b.height} at ${b.x},${b.y}`;
  const log = [...readLog().filter((l) => l.at >= from), ...marks].sort((a, b) => a.at - b.at);
  const lines = log.map(({ at, event, window, normal, bounds, zoomed, minimized, full: whole }) => {
      const time = String(at - from).padStart(7);
      return normal === undefined
        ? `${time} ${event}`
        : `${time} window ${window} normal ${box(normal)} | is ${box(bounds)}${zoomed ? " zoomed" : ""}${minimized ? " minimized" : ""}${whole ? " full" : ""} ${event}`;
    });
  const text = [`getNormalBounds during "${name}"`, ...lines, ...took(log), ""].join("\n");
  console.log(text);
  appendFileSync(join(dir, "bounds.txt"), text + "\n");
}

// Accessibility says so outright. Without it, a window of the whole display's
// size is one, since a zoomed window leaves the menu bar.
const full = () => mac("buttons", pid).some((b) => b.isFullScreen) || mac("windows", pid).some((w) => sameSize(w, display));
/** The middle of the first window's green button, and whether at lies on it. */
const green = () => {
  const b = mac("buttons", pid)[0];
  const at = b?.fullscreen ?? b?.zoom;
  return at && { x: Math.round(at.x + at.w / 2), y: Math.round(at.y + at.h / 2) };
};
const onGreen = (at) => {
  const g = green();
  return g !== undefined && Math.abs(g.x - at.x) <= 5 && Math.abs(g.y - at.y) <= 5;
};
async function goFull(steps, mark) {
  await begin();
  const opened = green();
  await resize(steps, only, await page.on(roots.main), target);
  const before = only();
  const placed = green();
  mark("about to go full screen");
  await drive(
    steps,
    "full screen",
    [
      [
        "the green button",
        () => {
          const [b] = mac("buttons", pid);
          const at = b?.fullscreen ?? b?.zoom;
          const w = only();
          mac("click", at ? at.x + at.w / 2 : w.x + 62, at ? at.y + at.h / 2 : w.y + 21, 1);
        },
      ],
      ["accessibility", () => mac("fullscreen", pid, "on")],
    ],
    full,
    8_000,
  );
  // Past the change of space.
  await sleep(3_000);
  picture("full screen");
  return { before, opened, placed };
}

const point = (p) => (p === undefined ? "nowhere" : `${p.x},${p.y}`);
/** The desktop right of every window these checks place, above the Dock. */
const AWAY = { x: free.x + free.w - 40, y: free.y + 370 };
const pointTo = (p) => mac("move", p.x, p.y);

/** The app's processes. Only names, states and the start of each command line. */
const left = () =>
  execFileSync("ps", ["-axo", "pid=,ppid=,stat=,etime=,command="], { encoding: "utf8" })
    .split("\n")
    .filter((l) => l.includes("bunki.app/"))
    .map((l) => l.trim().slice(0, 220));

let hangs = 0;
/** What is there when no way of quitting ended the app; then whether moving the pointer away ends it; then its end. */
async function hang(mark) {
  const n = ++hangs;
  mark("the app is still there");
  picture("still there");
  const seen = { processes: left(), app: pgrep("bunki"), core: pgrep("bunki-core") };
  for (const [what, p] of [["app", seen.app[0]], ["core", seen.core[0]]]) {
    if (p === undefined) {
      continue;
    }
    const file = join(dir, `hang-${n}-${what}.txt`);
    try {
      execFileSync("sudo", ["-n", "sample", String(p), "2", "-file", file], { stdio: "ignore", timeout: 40_000 });
      execFileSync("sudo", ["-n", "chmod", "a+r", file], { stdio: "ignore", timeout: 5_000 });
    } catch (e) {
      seen[`${what}Sample`] = String(e.message).split("\n")[0];
    }
  }
  try {
    copyFileSync(appLog, join(dir, `hang-${n}-output.txt`));
  } catch {
    // It wrote none.
  }
  seen.log = readLog().slice(-8);
  mark("the pointer goes away");
  pointTo(AWAY);
  const from = Date.now();
  seen.endsWithPointerAway = await waitFor(gone, 15_000);
  seen.after = `${Date.now() - from} ms`;
  mark("after the pointer went away");
  picture("pointer away");
  for (const p of [...pgrep("bunki"), ...pgrep("bunki-core")]) {
    try {
      process.kill(p, "SIGKILL");
    } catch {
      // It ended by itself.
    }
  }
  await waitFor(gone, 6_000);
  return seen;
}

/** Quits, and says so as a claim. An app that stays is looked at and ended; returns whether it quit. */
async function quits(steps, mark, claims, which) {
  await page.close();
  mark("about to quit");
  try {
    await quit(steps);
    const { by, missed } = steps.at(-1);
    claims.push({ claim: `${which} ends the app`, holds: true, saw: `by ${by}${missed ? `, after ${missed.join("; ")}` : ""}` });
    return true;
  } catch (e) {
    if (!(e instanceof NotDriven)) {
      throw e;
    }
    claims.push({ claim: `${which} ends the app`, holds: false, saw: JSON.stringify({ why: e.message, ...(await hang(mark)) }) });
    return false;
  }
}

if (process.env.TRIAL_APP === "branch") {
  await watched("A. full screen, quit and started twice, the pointer away", async (steps, mark) => {
    const { before } = await goFull(steps, mark);
    const claims = [];
    for (let i = 1; i <= 2; i++) {
      if (!(await quits(steps, mark, claims, `quit ${i}`))) {
        return claims;
      }
      const kept = keptPlace();
      pointTo(AWAY);
      await start(roots.main);
      mark("started again");
      picture("started again");
      const back = only();
      claims.push(
        { claim: `starts out of full screen after quit ${i}`, holds: back !== undefined && !full(), saw: say(back) },
        { claim: `has the size and place from before after quit ${i}`, holds: near(back, before), saw: `before ${say(before)}, after ${say(back)}, kept ${JSON.stringify(kept)}` },
      );
    }
    return claims;
  });
}

const overlays = () => mac("all");
/** Waits for the green button's menu below at, which no window in known is. */
async function menuAt(steps, at, known) {
  const find = () =>
    overlays().find((w) => !known.has(w.id) && w.w >= 150 && w.w <= 420 && w.h >= 100 && w.h <= 420 && w.x <= at.x && w.x + w.w >= at.x && Math.abs(w.y - at.y) <= 50);
  const nudge = (by) => async () => {
    mac("move", at.x + by, at.y);
    await sleep(200);
    pointTo(at);
  };
  const ways = [["the pointer resting there", () => {}], ["a nudge", nudge(1)], ["another nudge", nudge(-2)], ["a way off and back", nudge(-60)]];
  try {
    await drive(steps, "the green button's menu", ways, () => find() !== undefined, 5_000);
  } catch (e) {
    if (!(e instanceof NotDriven)) {
      throw e;
    }
  }
  const menu = find();
  const saw = `the pointer at ${point(at)}, the green button at ${point(green())}, ${menu ? `a window of ${menu.owner} on layer ${menu.layer}, ${say(menu)}` : "no menu"}`;
  return { claim: "the green button's menu is open before the quit", holds: menu !== undefined && onGreen(at), saw };
}

await watched("B. the window opens with its green button under the pointer, its menu shows, quit", async (steps, mark) => {
  const { opened, placed } = await goFull(steps, mark);
  const claims = [];
  if (!(await quits(steps, mark, claims, "the first quit"))) {
    return claims;
  }
  // main opens every window where it opened the first one.
  const at = process.env.TRIAL_APP === "main" ? opened : placed;
  pointTo(at);
  await sleep(500);
  const known = new Set(overlays().map((w) => w.id));
  await start(roots.main);
  claims.push(await menuAt(steps, at, known));
  mark("the menu");
  picture("the menu");
  await quits(steps, mark, claims, "the quit with the menu open");
  return claims;
});

await watched("C. the window is moved so that its green button lies under the pointer, its menu shows, quit", async (steps, mark) => {
  const { placed: at } = await goFull(steps, mark);
  const claims = [];
  if (!(await quits(steps, mark, claims, "the first quit"))) {
    return claims;
  }
  pointTo(AWAY);
  await start(roots.main);
  mac("place", pid, target.x + 40, target.y + 40, target.w, target.h);
  await sleep(1_000);
  pointTo(at);
  await sleep(1_500);
  const known = new Set(overlays().map((w) => w.id));
  mac("place", pid, target.x, target.y, target.w, target.h);
  await sleep(1_000);
  claims.push(await menuAt(steps, at, known));
  mark("the menu");
  picture("the menu");
  await quits(steps, mark, claims, "the quit with the menu open");
  return claims;
});

finish(dir, facts);
