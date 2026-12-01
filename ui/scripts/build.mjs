// Builds the page into dist/: content-hashed script and stylesheet under
// dist/assets/ and an index.html that loads them. bunki-core embeds dist/
// when built with the embedui tag. The page loads nothing from another
// origin and has no inline script or style, so it runs under the core's
// Content-Security-Policy of default-src 'self'.
import { rmSync, writeFileSync } from "node:fs";
import { basename, dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import * as esbuild from "esbuild";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const dist = join(root, "dist");
rmSync(dist, { recursive: true, force: true });

const result = await esbuild.build({
  absWorkingDir: root,
  entryPoints: ["src/main.tsx"],
  outdir: "dist/assets",
  entryNames: "[name]-[hash]",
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
for (const [file, out] of Object.entries(result.metafile.outputs)) {
  if (out.entryPoint === "src/main.tsx") {
    script = basename(file);
    if (out.cssBundle) {
      style = basename(out.cssBundle);
    }
  }
}
if (!script || !style) {
  throw new Error("the build didn't produce both a script and a stylesheet");
}

const index = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>bunki</title>
<link rel="stylesheet" href="/assets/${style}">
<script type="module" src="/assets/${script}"></script>
</head>
<body>
<div id="root"></div>
</body>
</html>
`;
writeFileSync(join(dist, "index.html"), index);
console.log(`wrote dist/index.html loading ${script} and ${style}`);
