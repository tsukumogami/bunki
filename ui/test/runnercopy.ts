// A copy of scripts/test.mjs, the script behind npm test, in a folder of its
// own with small test files. The copy builds into that folder's .test-build, so
// it never touches the one this test runs from, and it never starts the page's
// own tests.
import { spawn, spawnSync, type ChildProcess } from "node:child_process";
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, renameSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import type { TestContext } from "node:test";

export const PASSES = `import { test } from "node:test"; test("passes", () => {});`;
export const FAILS = `import { test } from "node:test"; test("fails", () => { throw new Error("on purpose"); });`;

export interface Copy {
  root: string;
  run: (args: string[], nodeArgs?: string[]) => { status: number | null; stdout: string; stderr: string };
  start: (args: string[]) => ChildProcess;
  // file is what a test in the copy wrote into a file, "" while it hasn't.
  file: (name: string) => string;
  // watchWith puts a module of the test's own in the place of testwatch.mjs.
  // The real one is beside it, as real.mjs.
  watchWith: (text: string) => void;
}

export function copyWith(t: TestContext, files: Record<string, string>): Copy {
  // The script finds its own folder by its real path, which on a Mac isn't the
  // one tmpdir() gives.
  const root = realpathSync(mkdtempSync(join(tmpdir(), "bunki-test-script-")));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  mkdirSync(join(root, "scripts"));
  mkdirSync(join(root, "test"));
  for (const name of ["test.mjs", "testsetup.mjs", "testwatch.mjs"]) {
    copyFileSync(join("scripts", name), join(root, "scripts", name));
  }
  symlinkSync(resolve("node_modules"), join(root, "node_modules"), "dir");
  for (const [name, text] of Object.entries(files)) writeFileSync(join(root, "test", name), text);

  // node sets NODE_TEST_CONTEXT for this file, and a runner that inherits it
  // skips its files.
  const env = { ...process.env };
  delete env["NODE_TEST_CONTEXT"];
  const script = join(root, "scripts", "test.mjs");
  return {
    root,
    run: (args, nodeArgs = []) => spawnSync(process.execPath, [...nodeArgs, script, ...args], { cwd: root, env, encoding: "utf8" }),
    start: (args) => spawn(process.execPath, [script, ...args], { cwd: root, env, stdio: "ignore" }),
    file: (name) => (existsSync(join(root, name)) ? readFileSync(join(root, name), "utf8") : ""),
    watchWith: (text) => {
      renameSync(join(root, "scripts", "testwatch.mjs"), join(root, "scripts", "real.mjs"));
      writeFileSync(join(root, "scripts", "testwatch.mjs"), text);
    },
  };
}
