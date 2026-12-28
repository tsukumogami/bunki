// Temporary (#506). Writes the case as it is on main, with a probe that acts
// only once its own 2 seconds have run out: old-case.mjs <from> <to>.
import { readFileSync, writeFileSync } from "node:fs";

let source = readFileSync(process.argv[2], "utf8");
const swap = (from, to) => {
  if (source.split(from).length !== 2) {
    throw new Error(`not there exactly once: ${from}`);
  }
  source = source.replace(from, () => to);
};
// Before the window is made active, so nothing comes between that and the key.
swap(
  '  xdo("windowactivate", "--sync", xwin);\n  const closedAt = Date.now();\n',
  `  await win.evaluate(() => {
    window.heardKeys = [];
    window.addEventListener("keydown", (e) => window.heardKeys.push(e.key), true);
  });
  xdo("windowactivate", "--sync", xwin);
  const closedAt = Date.now();
`,
);
swap(
  '  assert.ok(await waitFor(() => win.isClosed(), 2_000), "Alt+F4 didn\'t close the window");\n',
  `  const closedInTime = await waitFor(() => win.isClosed(), 2_000);
  t.diagnostic(\`PROBE in time: \${closedInTime}, \${Date.now() - closedAt} ms after the key\`);
  if (!closedInTime) {
    const ask = (...args) => spawnSync("xdotool", args, { encoding: "utf8" }).stdout.trim();
    t.diagnostic(\`PROBE window \${xwin}, active \${ask("getactivewindow")}, focus \${ask("getwindowfocus")}, page heard \${JSON.stringify(await win.evaluate(() => window.heardKeys).catch(String))}\`);
    const late = await waitFor(() => win.isClosed(), 8_000);
    t.diagnostic(\`PROBE closed by itself later: \${late}, \${Date.now() - closedAt} ms after the key\`);
    if (!late) {
      const again = Date.now();
      xdo("key", "alt+F4");
      const second = await waitFor(() => win.isClosed(), 2_000);
      t.diagnostic(\`PROBE closed by a second key: \${second}, \${Date.now() - again} ms after it\`);
    }
  }
  assert.ok(closedInTime, "Alt+F4 didn't close the window");
`,
);
writeFileSync(process.argv[3], source);
