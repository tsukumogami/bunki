// Builds the page into dist/: content-hashed script and stylesheet under
// dist/assets/ and an index.html that loads them. bunki-core embeds dist/
// when built with the embedui tag. The page loads nothing from another
// origin and has no inline script or style, so it runs under the core's
// Content-Security-Policy of default-src 'self'. The stylesheet's fonts are
// written beside it as files of their own, never as data: addresses.
//
// The worker that reads the feed for every window is a script of its own. The
// page doesn't load it: index.html carries its address in a meta element, for
// src/feed/client.ts to start it by.
//
// An argument names another folder to build into, in place of dist/; the
// font test builds into a scratch folder that way.
import { rmSync, writeFileSync } from "node:fs";
import { basename, dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import * as esbuild from "esbuild";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const dist = process.argv[2] === undefined ? join(root, "dist") : resolve(process.argv[2]);
rmSync(dist, { recursive: true, force: true });

const result = await esbuild.build({
  absWorkingDir: root,
  entryPoints: ["src/main.tsx", "src/feed/worker.ts"],
  outdir: join(dist, "assets"),
  entryNames: "[name]-[hash]",
  assetNames: "[name]-[hash]",
  loader: { ".woff2": "file" },
  bundle: true,
  minify: true,
  format: "esm",
  target: "es2022",
  jsx: "automatic",
  define: { "process.env.NODE_ENV": '"production"' },
  legalComments: "none",
  metafile: true,
  logLevel: "info",
});

let script;
let style;
let worker;
for (const [file, out] of Object.entries(result.metafile.outputs)) {
  if (out.entryPoint === "src/main.tsx") {
    script = basename(file);
    if (out.cssBundle) {
      style = basename(out.cssBundle);
    }
  }
  if (out.entryPoint === "src/feed/worker.ts") {
    worker = basename(file);
  }
}
if (!script || !style || !worker) {
  throw new Error("the build didn't produce a script, a stylesheet and the feed's worker");
}

const index = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>bunki</title>
<meta name="bunki-feed-worker" content="/assets/${worker}">
<link rel="stylesheet" href="/assets/${style}">
<script type="module" src="/assets/${script}"></script>
</head>
<body>
<div id="root"></div>
</body>
</html>
`;
writeFileSync(join(dist, "index.html"), index);
console.log(`wrote ${join(dist, "index.html")} loading ${script} and ${style}, with ${worker}`);
