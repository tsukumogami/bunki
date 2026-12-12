// Bundles the main process into dist/main.js and the app's own pages into
// dist/pages/, the files the packaged app loads. The main window shows
// bunki-core's page; the app ships two pages of its own, the tool-check page
// shown instead when a tool is missing or too old, and the stopped-core page
// shown when bunki-core can't start or stops.
import { copyFileSync, mkdirSync, rmSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import * as esbuild from "esbuild";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
rmSync(join(root, "dist"), { recursive: true, force: true });

await esbuild.build({
  absWorkingDir: root,
  entryPoints: ["src/main/main.ts"],
  outfile: "dist/main.js",
  bundle: true,
  platform: "node",
  format: "cjs",
  target: "node22",
  external: ["electron"],
  legalComments: "none",
  logLevel: "info",
});

// Each page runs in a sandboxed renderer with no Node, as one classic script
// its page's content security policy allows because it's the page's own
// file. chrome140 is the Chromium in Electron 45.
await esbuild.build({
  absWorkingDir: root,
  entryPoints: ["src/pages/tool-check.ts", "src/pages/core-stopped.ts"],
  outdir: "dist/pages",
  bundle: true,
  platform: "browser",
  format: "iife",
  target: "chrome140",
  legalComments: "none",
  logLevel: "info",
});
mkdirSync(join(root, "dist", "pages"), { recursive: true });
for (const file of ["tool-check.html", "tool-check.css", "core-stopped.html", "core-stopped.css"]) {
  copyFileSync(join(root, "src", "pages", file), join(root, "dist", "pages", file));
}
