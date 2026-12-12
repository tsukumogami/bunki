// Runs the installed app, /opt/bunki/bunki (or the one BUNKI_APP names), with
// a fake niwa first on PATH that lists the end-to-end fixture's task, and a
// fresh home directory. It checks that the window shows the task list, that
// closing the window leaves no bunki or bunki-core process, and that every
// file the app wrote is under ~/.config/bunki.
//
// Linux only; CI runs it under xvfb-run after installing the deb. It needs
// the go command, to lay out the fixture, and pgrep.
import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import { mkdtempSync, readdirSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, relative, sep } from "node:path";
import { fileURLToPath } from "node:url";
import { _electron as electron } from "playwright-core";

const repo = join(dirname(fileURLToPath(import.meta.url)), "..", "..");
const appPath = process.env.BUNKI_APP || "/opt/bunki/bunki";
const extraArgs = (process.env.BUNKI_APP_ARGS || "").split(" ").filter((a) => a !== "");

/** Every path under dir, relative to it, directories included. */
function walk(dir) {
  const out = [];
  for (const entry of readdirSync(dir, { withFileTypes: true, recursive: true })) {
    out.push(relative(dir, join(entry.parentPath, entry.name)));
  }
  return out.sort();
}

/** The names of running processes called exactly name, as pgrep -x sees them. */
function pgrep(name) {
  const r = spawnSync("pgrep", ["-a", "-x", name], { encoding: "utf8" });
  if (r.status === 1) {
    return "";
  }
  assert.equal(r.status, 0, `pgrep failed: ${r.stderr}`);
  return r.stdout.trim();
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

test("the installed app shows the task list and leaves nothing behind", async (t) => {
  assert.equal(pgrep("bunki"), "", "a bunki process is already running");
  assert.equal(pgrep("bunki-core"), "", "a bunki-core process is already running");

  const work = mkdtempSync(join(tmpdir(), "bunki-desktop-test-"));
  t.after(() => rmSync(work, { recursive: true, force: true }));
  const layout = JSON.parse(
    execFileSync("go", ["run", "./core/tools/fixturedir", join(work, "fixture")], { cwd: repo, encoding: "utf8" }),
  );
  const home = join(work, "home");
  execFileSync("mkdir", ["-p", home]);
  const before = walk(home);

  const env = {
    HOME: home,
    PATH: `${layout.NiwaDir}${process.env.PATH ? `:${process.env.PATH}` : ""}`,
    LANG: "C.UTF-8",
  };
  for (const name of ["DISPLAY", "XAUTHORITY", "XDG_RUNTIME_DIR"]) {
    if (process.env[name]) {
      env[name] = process.env[name];
    }
  }

  const app = await electron.launch({ executablePath: appPath, args: extraArgs, env, timeout: 30_000 });
  const proc = app.process();
  const exited = new Promise((resolve) => proc.once("exit", resolve));
  t.after(() => {
    if (proc.exitCode === null && proc.signalCode === null) {
      proc.kill("SIGKILL");
    }
  });

  const win = await app.firstWindow();
  assert.match(win.url(), /^http:\/\/127\.0\.0\.1:7471\//, "the window isn't on bunki-core's address");
  const firstTask = win.locator(".task-list li button.task").first();
  await firstTask.waitFor({ state: "visible", timeout: 10_000 });
  assert.equal((await firstTask.textContent())?.trim(), layout.TaskName);
  const windows = await app.evaluate(({ BrowserWindow }) => BrowserWindow.getAllWindows().length);
  assert.equal(windows, 1, "the app opened more than one window");
  assert.notEqual(pgrep("bunki-core"), "", "no bunki-core is running while the window is open");

  // Close the window as a person would; the app quits on its own.
  await app.evaluate(({ BrowserWindow }) => BrowserWindow.getAllWindows()[0].close()).catch(() => {});
  const timeout = sleep(10_000).then(() => "timeout");
  assert.notEqual(await Promise.race([exited, timeout]), "timeout", "the app didn't quit when its window closed");

  await sleep(5_000);
  assert.equal(pgrep("bunki"), "", "a bunki process is still running 5 seconds after the window closed");
  assert.equal(pgrep("bunki-core"), "", "a bunki-core process is still running 5 seconds after the window closed");

  // The one exception is the font cache Chromium's fontconfig keeps in
  // ~/.cache/fontconfig. Every Chromium-based program on the machine shares
  // it, and the library builds it as the process starts, before any of the
  // app's code runs. On a desktop where a browser has run it's already there.
  const within = (p, dir) => p === dir || p.startsWith(dir + sep);
  const written = walk(home).filter((p) => !before.includes(p));
  const outside = written.filter(
    (p) =>
      p !== ".config" &&
      p !== ".cache" &&
      !within(p, join(".config", "bunki")) &&
      !within(p, join(".cache", "fontconfig")),
  );
  assert.deepEqual(outside, [], "the app wrote outside ~/.config/bunki");
  assert.ok(written.some((p) => p.startsWith(join(".config", "bunki") + sep)), "the app wrote nothing under ~/.config/bunki");
});
