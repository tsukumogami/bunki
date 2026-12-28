// Runs the page's unit tests: bundles each test/*.test.ts and .test.tsx with
// esbuild into .test-build/ and runs the bundles with node's built-in test
// runner. Its one argument, --test-concurrency=<n>, is how many test files run
// at once; without it node picks the number. Any other argument is refused
// before a test runs, so a mistyped one can't run at node's own number
// unnoticed.
import { spawnSync } from "node:child_process";
import { readdirSync, rmSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import * as esbuild from "esbuild";

const args = process.argv.slice(2);
if (args.length > 1 || (args.length === 1 && !/^--test-concurrency=0*[1-9][0-9]*$/.test(args[0]))) {
  console.error(
    "npm test takes only --test-concurrency=<n>, where <n> is a whole number above zero, " +
      `as in npm test -- --test-concurrency=4; it was given ${args.map((a) => JSON.stringify(a)).join(" ")}.`,
  );
  process.exit(2);
}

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
const run = spawnSync(process.execPath, ["--test", ...args, ...bundles], { stdio: "inherit", cwd: root });
process.exit(run.status ?? 1);
