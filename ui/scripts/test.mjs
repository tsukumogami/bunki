// Runs the page's unit tests: bundles each test/*.test.tsx with esbuild into
// .test-build/ and runs the bundles with node's built-in test runner.
import { spawnSync } from "node:child_process";
import { readdirSync, rmSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import * as esbuild from "esbuild";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const out = join(root, ".test-build");
rmSync(out, { recursive: true, force: true });

const tests = readdirSync(join(root, "test"))
  .filter((f) => f.endsWith(".test.tsx") || f.endsWith(".test.ts"))
  .map((f) => join("test", f));
if (tests.length === 0) {
  throw new Error("no tests found under test/");
}

await esbuild.build({
  absWorkingDir: root,
  entryPoints: tests,
  outdir: ".test-build",
  outExtension: { ".js": ".mjs" },
  bundle: true,
  platform: "node",
  format: "esm",
  target: "node22",
  jsx: "automatic",
  // Some tests load src/main.tsx, which imports the stylesheet; no test draws it.
  loader: { ".css": "empty" },
  packages: "external",
  logLevel: "warning",
});

const bundles = readdirSync(out)
  .filter((f) => f.endsWith(".mjs"))
  .map((f) => join(out, f));
const run = spawnSync(process.execPath, ["--test", ...bundles], { stdio: "inherit", cwd: root });
process.exit(run.status ?? 1);
