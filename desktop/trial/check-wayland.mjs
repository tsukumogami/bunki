// The check a person would make under Wayland, on a hosted Linux runner: the
// packaged app under sway with a display that exists in memory alone, no X
// server, and the session type a Wayland desktop sets. The compositor knows
// which protocol each window speaks, and sway tells, which weston doesn't.
// It also resizes a window by its border, as any desktop does.
import { execFileSync, spawn } from "node:child_process";
import { mkdirSync, mkdtempSync, readdirSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { check, connect, drive, finish, home, PORT, readRecord, setUp, sleep, waitFor, writeRecord } from "./common.mjs";

const { BUNKI_APP: app, TRIAL_OUT: dir } = process.env;
mkdirSync(dir, { recursive: true });
const runtime = mkdtempSync(join(tmpdir(), "trial-run-"));
const config = join(runtime, "config");
writeFileSync(config, ["xwayland disable", "output * mode --custom 1600x1000", 'for_window [app_id=".*"] floating enable, border pixel 6', ""].join("\n"));
const base = { HOME: home, PATH: "/usr/local/bin:/usr/bin:/bin", LANG: "C.UTF-8", XDG_RUNTIME_DIR: runtime };
const sway = spawn("sway", ["-c", config], {
  env: { ...base, WLR_BACKENDS: "headless", WLR_LIBINPUT_NO_DEVICES: "1", WLR_RENDERER: "pixman" },
  stdio: ["ignore", "inherit", "inherit"],
});
const named = (re) => readdirSync(runtime).find((f) => re.test(f));
if (!(await waitFor(() => named(/^sway-ipc.*\.sock$/) && named(/^wayland-\d+$/), 15_000))) {
  throw new Error("sway didn't start");
}
const env = { ...base, SWAYSOCK: join(runtime, named(/^sway-ipc.*\.sock$/)), WAYLAND_DISPLAY: named(/^wayland-\d+$/), XDG_SESSION_TYPE: "wayland" };
const msg = (...args) => JSON.parse(execFileSync("swaymsg", ["-r", ...args], { env, encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] }));
const picture = (name) => {
  try {
    execFileSync("grim", [join(dir, `${name}.png`)], { env, stdio: "ignore", timeout: 10_000 });
  } catch {
    // A picture is for the reader; no claim rests on one.
  }
};
const facts = { sway: msg("-t", "get_version").human_readable, outputs: msg("-t", "get_outputs").map((o) => o.rect) };
const roots = setUp();

let proc = null;
let page = null;
async function start() {
  // As a desktop's launcher does, with nothing that picks a display protocol.
  proc = spawn(app, [`--remote-debugging-port=${PORT}`], { env, stdio: ["ignore", "ignore", "inherit"] });
  page = await connect();
  await page.on(roots.main);
  await sleep(2_000);
}
const ended = () => proc === null || proc.exitCode !== null || proc.signalCode !== null;
const flat = (n) => [n, ...(n.nodes ?? []).flatMap(flat), ...(n.floating_nodes ?? []).flatMap(flat)];
/** The app's one window as sway has it, or undefined. */
const win = () => {
  const all = flat(msg("-t", "get_tree")).filter((n) => n.pid === proc.pid);
  return all.length === 1 ? all[0] : undefined;
};
// The window without the border sway draws round it.
const size = () => {
  const w = win();
  return w === undefined ? undefined : { w: w.window_rect.width, h: w.window_rect.height };
};
const same = (a, b) => a !== undefined && b !== undefined && Math.abs(a.w - b.w) <= 2 && Math.abs(a.h - b.h) <= 2;
const say = (s) => (s === undefined ? "no window" : `${s.w} by ${s.h}`);
async function clear() {
  await page?.close();
  page = null;
  for (const signal of ["SIGTERM", "SIGKILL"]) {
    if (!ended()) {
      proc.kill(signal);
    }
    if (await waitFor(ended, 6_000)) {
      return;
    }
  }
  throw new Error("the app is still running");
}
const cursor = (...args) => msg("seat", "seat0", "cursor", ...args.map(String));

await check(
  "5. under Wayland, resize, quit, start",
  async (steps) => {
    writeRecord([roots.main]);
    await start();
    const speaks = win()?.shell;
    const opened = size();
    const target = { w: 900, h: 620 };
    await drive(
      steps,
      "resize",
      [
        [
          "the pointer on the window's corner",
          async () => {
            const { rect } = win();
            const [x, y] = [rect.x + rect.width - 2, rect.y + rect.height - 2];
            cursor("set", x, y);
            cursor("press", "button1");
            await sleep(100);
            for (let i = 1; i <= 10; i++) {
              cursor("set", Math.round(x + ((target.w - opened.w) * i) / 10), Math.round(y + ((target.h - opened.h) * i) / 10));
              await sleep(30);
            }
            cursor("release", "button1");
          },
        ],
        ["the compositor", () => msg(`[pid=${proc.pid}] resize set width ${target.w} px height ${target.h} px`)],
      ],
      () => Math.abs(size().w - target.w) <= 30 && Math.abs(size().h - target.h) <= 30,
      3_000,
    );
    await sleep(1_500);
    const before = size();
    const inner = await (await page.on(roots.main)).evaluate(() => ({ w: innerWidth, h: innerHeight }));
    picture("resized");
    await page.close();
    await drive(
      steps,
      "quit",
      [
        ["closing the app's last window, through the compositor", () => msg(`[pid=${proc.pid}] kill`)],
        ["SIGTERM, which the app takes as a quit", () => proc.kill("SIGTERM")],
      ],
      ended,
      10_000,
    );
    const kept = readRecord().places;
    await start();
    picture("started again");
    const back = size();
    const again = await (await page.on(roots.main)).evaluate(() => ({ w: innerWidth, h: innerHeight }));
    return [
      { claim: "draws on Wayland, not through X", holds: speaks === "xdg_shell" && win()?.shell === "xdg_shell", saw: `${speaks} then ${win()?.shell}, no X server` },
      { claim: "comes back at its size", holds: same(back, before) && same(again, inner), saw: `opened ${say(opened)}, left ${say(before)}, came back ${say(back)}, kept ${JSON.stringify(kept)}` },
    ];
  },
  clear,
);

sway.kill("SIGTERM");
finish(dir, facts);
