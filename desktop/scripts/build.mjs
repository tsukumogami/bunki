// Bundles the main process into dist/main.js and the app's own pages into
// dist/pages/, the files the packaged app loads. The main window shows
// bunki-core's page; the app ships two pages of its own, the tool-check page
// shown instead when a tool is missing or too old, and the stopped-core page
// shown when bunki-core can't start or stops. It also writes the icon and the
// toolkit minimums the packages carry beside the app.
import { copyFileSync, mkdirSync, rmSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import * as esbuild from "esbuild";
import { INSTALL_URLS, MINIMUMS, TOOL_NAMES } from "../src/main/toolkit.ts";
import { writeIcons } from "./make-icon.mjs";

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

// The preload of the windows on bunki-core's page, and the tool-check page's
// own, run sandboxed, where require reaches only electron's renderer modules,
// so each is one file.
await esbuild.build({
  absWorkingDir: root,
  entryPoints: { preload: "src/preload/bridge.ts", "setup-preload": "src/preload/setup.ts" },
  outdir: "dist",
  bundle: true,
  platform: "node",
  format: "cjs",
  target: "chrome140",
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

// The icons, drawn from icon/bunki.svg and icon/bunki-small.svg: the Linux
// sizes in dist/icons, which electron-builder.yml's linux.icon names (the
// Linux tarball also carries the 512-pixel one as bunki.png for install.sh),
// and dist/bunki.icns, which mac.icon names.
writeIcons(join(root, "dist"));

// The toolkit minimums, one "<tool> <minimum> <install page>" line each, taken
// from toolkit.ts so they're written down once. Every package ships the file
// in the app's resources folder as toolkit-minimums, and install.sh reads
// niwa's line from the app it just installed.
writeFileSync(
  join(root, "dist", "toolkit-minimums"),
  TOOL_NAMES.map((name) => `${name} ${MINIMUMS[name]} ${INSTALL_URLS[name]}\n`).join(""),
);
