// Makes the app in the checkout named first write down what Electron says of
// each window, for the trial checks beside this file: looked at every 50 ms and
// written when it differs from the line before, and at each size event and each
// event of a zoom or full screen. Run on a checkout that is packaged for the
// trial and thrown away. It only reads the windows, so the app behaves as it did.
import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const file = join(process.argv[2], "desktop", "src", "main", "window.ts");
const source = readFileSync(file, "utf8");
const before = '  win.on("page-title-updated"';
if (source.split(before).length !== 2) {
  throw new Error(`${file} has no single place for the log`);
}
const log = `  {
    let last = "";
    const note = (event: string): void => {
      if (win.isDestroyed()) {
        return;
      }
      const now = { window: win.id, normal: win.getNormalBounds(), bounds: win.getBounds(), zoomed: win.isMaximized(), minimized: win.isMinimized(), full: win.isFullScreen() };
      const text = JSON.stringify(now);
      if (event !== "" || text !== last) {
        last = text;
        trialAppend(trialJoin(trialHome(), "bunki-trial-bounds.jsonl"), JSON.stringify({ at: Date.now(), event, ...now }) + "\\n");
      }
    };
    const timer = setInterval(() => note(""), 50);
    win.on("closed", () => clearInterval(timer));
    win.on("resize", () => note("resize"));
    win.on("maximize", () => note("maximize"));
    win.on("unmaximize", () => note("unmaximize"));
    win.on("enter-full-screen", () => note("enter-full-screen"));
    win.on("leave-full-screen", () => note("leave-full-screen"));
    win.on("close", () => note("close"));
  }
`;
const imports = `import { appendFileSync as trialAppend } from "node:fs";
import { homedir as trialHome } from "node:os";
import { join as trialJoin } from "node:path";
`;
writeFileSync(file, imports + source.replace(before, () => log + before));

// And how far a quit gets: each of the app's own events on the way, and every
// two seconds after the first that its code still runs.
const main = join(process.argv[2], "desktop", "src", "main", "main.ts");
const text = readFileSync(main, "utf8");
const first = '  app.on("window-all-closed", () => app.quit());';
if (text.split(first).length !== 2) {
  throw new Error(`${main} has no single place for the log`);
}
const quits = `  {
    const note = (event: string): void =>
      trialAppend(trialJoin(trialHome(), "bunki-trial-bounds.jsonl"), JSON.stringify({ at: Date.now(), event: "app: " + event }) + "\\n");
    let beat: ReturnType<typeof setInterval> | undefined;
    app.on("before-quit", () => {
      note("before-quit");
      beat ??= setInterval(() => note("still running"), 2000);
    });
    app.on("window-all-closed", () => note("window-all-closed"));
    app.on("will-quit", () => note("will-quit"));
    app.on("quit", () => note("quit"));
  }
`;
writeFileSync(main, imports + text.replace(first, () => quits + first));
