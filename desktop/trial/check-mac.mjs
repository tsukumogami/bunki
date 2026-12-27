// The checks a person would make on a Mac, on a hosted macOS runner, in the
// packaged app named by BUNKI_APP: a zoomed window, a full-screen one, and a
// closed one opened again through New window. MACWIN is macwin.swift, built.
// Each step is made with the pointer and the keyboard where the runner lets
// it, and the results say which way worked.
import { execFileSync } from "node:child_process";
import { appendFileSync, existsSync, mkdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { check, connect, drive, finish, home, near, PORT, readRecord, say, setUp, sleep, waitFor, writeRecord } from "./common.mjs";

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

let pid = 0;
let page = null;
/** Opens the app as Finder does, and waits until each root's window is drawn. */
async function start(...want) {
  execFileSync("open", ["-n", app, "--args", `--remote-debugging-port=${PORT}`]);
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

for (const [name, order] of [
  ["zoomed with a double-click on the top bar, quit and started twice, unzoom", ["bar", "menu"]],
  ["zoomed with the Window menu, quit and started twice, unzoom", ["menu", "bar"]],
]) {
  await watched(`1. ${name}`, async (steps, mark) => {
    await begin();
    const zoom = async () => {
      const on = await page.on(roots.main);
      const ways = {
        bar: ["a double-click on the top bar", async () => mac("click", ...(await middle(only(), on.locator(".topbar .topbar-fill"))), 2)],
        menu: ["the Window menu's Zoom, through accessibility", () => mac("menu", pid, "Window", "Zoom")],
      };
      return order.map((k) => ways[k]);
    };
    await resize(steps, only, await page.on(roots.main), target);
    const before = only();
    mark("about to zoom");
    await drive(steps, "zoom", await zoom(), () => fills(only()));
    await sleep(1_500);
    picture("zoomed");
    const kept = [];
    const claims = [];
    for (let i = 1; i <= 2; i++) {
      await page.close();
      mark("about to quit");
      await quit(steps);
      kept.push(keptPlace());
      await start(roots.main);
      mark("started again");
      picture("started again");
      claims.push({ claim: `starts zoomed after quit ${i}`, holds: fills(only()), saw: say(only()) });
    }
    const all = `before ${say(before)}, kept ${JSON.stringify(kept)}`;
    claims.push({ claim: "keeps the size and place from before, as zoomed", holds: kept.every((p) => keeps(p, before) && p.maximized), saw: all });
    if (claims.some((c) => !c.holds)) {
      return claims;
    }
    mark("about to unzoom");
    try {
      await drive(steps, "unzoom", await zoom(), () => only() !== undefined && !fills(only()));
    } catch (e) {
      e.message += `; ${all}`;
      throw e;
    }
    await sleep(1_500);
    mark("unzoomed");
    picture("unzoomed");
    const after = only();
    return [...claims, { claim: "unzooms to the size and place from before", holds: near(after, before), saw: `after ${say(after)}` }];
  });
}

// Accessibility says so outright. Without it, a window of the whole display's
// size is one, since a zoomed window leaves the menu bar.
const full = () => mac("buttons", pid).some((b) => b.isFullScreen) || mac("windows", pid).some((w) => sameSize(w, display));
async function goFull(steps, mark) {
  await begin();
  await resize(steps, only, await page.on(roots.main), target);
  const before = only();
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
  return before;
}

await watched("2. full screen, quit and started twice", async (steps, mark) => {
  const before = await goFull(steps, mark);
  const claims = [];
  for (let i = 1; i <= 2; i++) {
    await page.close();
    mark("about to quit");
    await quit(steps);
    const kept = keptPlace();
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

await watched("2b. full screen and back, the place kept", async (steps, mark) => {
  const before = await goFull(steps, mark);
  const during = keptPlace();
  mark("about to leave full screen");
  await drive(steps, "leave full screen", [["accessibility", () => mac("fullscreen", pid, "off")]], () => only() !== undefined && !full(), 8_000);
  await sleep(3_000);
  mark("back");
  picture("back from full screen");
  const back = only();
  const kept = keptPlace();
  return [
    { claim: "keeps the box from before meanwhile", holds: keeps(during, before), saw: `before ${say(before)}, kept ${JSON.stringify(during)}` },
    { claim: "keeps the final box afterwards", holds: keeps(kept, back), saw: `back at ${say(back)}, kept ${JSON.stringify(kept)}` },
  ];
});

await watched(
  "4. a window closed, New window, a double-click on its workspace",
  async (steps, mark) => {
    writeRecord([roots.main, roots.other]);
    await start(roots.main, roots.other);
    // A page knows where its window is, which tells the two apart.
    const boxes = new Map();
    const track = async () => {
      for (const p of page.pages()) {
        boxes.set(p, await p.evaluate(() => ({ x: screenX, y: screenY, w: outerWidth, h: outerHeight })));
      }
    };
    const other = await page.on(roots.other);
    const stays = await page.on(roots.main);
    await track();
    const timer = setInterval(() => void track().catch(() => {}), 100);
    try {
      await resize(steps, () => boxes.get(other), other, { x: free.x + 40, y: free.y + 50, w: 680, h: 500 });
      const was = shown().find((w) => near(w, boxes.get(other)));
      if (was === undefined) {
        throw new Error("the window server lists no window where the page says it is");
      }
      await drive(
        steps,
        "close the window",
        [
          [
            "the red button",
            () => {
              const b = mac("buttons", pid).find((w) => near(w.window, was))?.close;
              mac("click", b ? b.x + b.w / 2 : was.x + 22, b ? b.y + b.h / 2 : was.y + 21, 1);
            },
          ],
          ["the page's own close", () => other.close()],
        ],
        () => shown().length === 1,
      );
      if (!(await waitFor(() => !readRecord().open.includes(roots.other), 5_000))) {
        throw new Error("the closed window stayed in the record, or another one closed");
      }
      const button = stays.locator(".topbar button.new-window");
      const press = async () => mac("click", ...(await middle(only(), button)), 1);
      const there = new Set(shown().map((w) => w.id));
      await drive(steps, "New window", [["the pointer", press], ["the pointer again", press], ["the page", () => button.click()]], () => shown().length === 2);
      const chooser = await page.on(null);
      await sleep(1_000);
      // By its id: both windows can have the same box.
      const id = shown().find((w) => !there.has(w.id))?.id;
      const now = () => shown().find((w) => w.id === id);
      const first = now();
      if (first === undefined) {
        throw new Error("the chooser's window wasn't found");
      }
      mark("the chooser is there");
      picture("the chooser");
      const choice = chooser.locator("button.chooser-choice", { hasText: roots.other });
      await choice.scrollIntoViewIfNeeded();
      const picked = () => new URL(chooser.url()).searchParams.get("workspace") === roots.other;
      await drive(
        steps,
        "double-click on the workspace",
        [
          ["the pointer", async () => mac("click", ...(await middle(now(), choice)), 2)],
          ["the page", () => choice.dblclick({ timeout: 3_000 })],
        ],
        picked,
        3_000,
      );
      const moved = await waitFor(() => near(now(), was), 5_000);
      await sleep(1_000);
      picture("picked");
      const conversations = await chooser.locator(".main .conversation").count();
      const quiet = (await chooser.locator(".main .home").isVisible()) && conversations === 0 && shown().length === 2;
      return [
        { claim: "the window goes to its old place", holds: moved && !near(first, was), saw: `was ${say(was)}, the chooser ${say(first)}, then ${say(now())}` },
        { claim: "nothing else opens", holds: quiet, saw: `${shown().length} windows, ${conversations} conversations` },
      ];
    } finally {
      clearInterval(timer);
    }
  },
);

finish(dir, facts);
