// Runs the installed app, /opt/bunki/bunki (or the one BUNKI_APP names, with
// any arguments in BUNKI_APP_ARGS), as a desktop launcher would: PATH is
// /usr/bin:/bin and the home directory is fresh. The tools are where tsuku
// installs them, ~/.tsuku/tools/current: a fake niwa that lists the
// end-to-end fixture's task, and stand-in koto, shirabe and claude at their
// minimum versions. The home's login-shell startup files export
// SSH_AUTH_SOCK, GH_CONFIG_DIR and GIT_AUTHOR_NAME, and the launcher
// environment carries LD_PRELOAD and NODE_OPTIONS.
//
// The first case checks that the window shows the task list, that
// bunki-core got the shell's variables and none of the loader ones, and that
// closing the window leaves no bunki or bunki-core process and nothing
// written outside ~/.config/bunki. The second removes niwa and makes koto
// too old, and checks that the tool-check page names both while no
// bunki-core runs, and that closing it quits the app.
//
// Linux only; CI runs it under xvfb-run after installing the deb. It needs
// the go command, to lay out the fixture, and pgrep. The app reads the login
// shell from the user's passwd entry, so the shell variables only arrive
// when that shell is bash, zsh or sh, as on CI.
import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import { chmodSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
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

const SHELL_VARS = {
  SSH_AUTH_SOCK: "/tmp/bunki-test-agent.sock",
  GH_CONFIG_DIR: "$HOME/.config/gh",
  GIT_AUTHOR_NAME: "bunki-test",
};

function writeExec(path, body) {
  writeFileSync(path, `#!/bin/sh\n${body}\n`);
  chmodSync(path, 0o755);
}

/**
 * Lays out the fixture and a fresh home with the toolkit in
 * ~/.tsuku/tools/current, and returns the home, the fixture's layout and the
 * launcher environment. With withNiwa false there's no niwa; kotoVersion is
 * the version the stand-in koto prints.
 */
function setUp(t, { withNiwa, kotoVersion }) {
  const work = mkdtempSync(join(tmpdir(), "bunki-desktop-test-"));
  t.after(() => rmSync(work, { recursive: true, force: true }));
  const layout = JSON.parse(
    execFileSync("go", ["run", "./core/tools/fixturedir", join(work, "fixture")], { cwd: repo, encoding: "utf8" }),
  );
  const home = join(work, "home");
  const tools = join(home, ".tsuku", "tools", "current");
  mkdirSync(tools, { recursive: true });
  if (withNiwa) {
    // fakeniwa reads stdout.txt and writes calls.log beside the file it
    // resolves to, so the link adds nothing to the home.
    symlinkSync(join(layout.NiwaDir, "niwa"), join(tools, "niwa"));
  }
  writeExec(join(tools, "koto"), `echo '{"version":"${kotoVersion}"}'`);
  writeExec(join(tools, "shirabe"), "echo 'shirabe 0.66.0'");
  writeExec(join(tools, "claude"), "echo '2.1.183 (Claude Code)'");
  // bash -l reads ~/.profile when there's no ~/.bash_profile; sh reads it
  // too, and zsh reads ~/.zprofile.
  const exports = Object.entries(SHELL_VARS)
    .map(([k, v]) => `export ${k}="${v}"\n`)
    .join("");
  writeFileSync(join(home, ".profile"), exports);
  writeFileSync(join(home, ".zprofile"), exports);

  const env = {
    HOME: home,
    PATH: "/usr/bin:/bin",
    LANG: "C.UTF-8",
    // ld.so warns that it can't preload the library and carries on.
    LD_PRELOAD: join(work, "absent-libbunki-test.so"),
    NODE_OPTIONS: "--max-http-header-size=16384",
  };
  for (const name of ["DISPLAY", "XAUTHORITY", "XDG_RUNTIME_DIR"]) {
    if (process.env[name]) {
      env[name] = process.env[name];
    }
  }
  return { home, tools, layout, env };
}

async function launch(t, env) {
  assert.equal(pgrep("bunki"), "", "a bunki process is already running");
  assert.equal(pgrep("bunki-core"), "", "a bunki-core process is already running");
  const app = await electron.launch({ executablePath: appPath, args: extraArgs, env, timeout: 30_000 });
  const proc = app.process();
  const exited = new Promise((resolve) => proc.once("exit", resolve));
  t.after(() => {
    if (proc.exitCode === null && proc.signalCode === null) {
      proc.kill("SIGKILL");
    }
  });
  return { app, exited };
}

/** Closes the window as a person would and checks the app quits and leaves nothing running. */
async function closeAndCheckGone(app, exited) {
  await app.evaluate(({ BrowserWindow }) => BrowserWindow.getAllWindows()[0].close()).catch(() => {});
  const timeout = sleep(10_000).then(() => "timeout");
  assert.notEqual(await Promise.race([exited, timeout]), "timeout", "the app didn't quit when its window closed");

  await sleep(5_000);
  assert.equal(pgrep("bunki"), "", "a bunki process is still running 5 seconds after the window closed");
  assert.equal(pgrep("bunki-core"), "", "a bunki-core process is still running 5 seconds after the window closed");
}

/**
 * Checks every file the app wrote is under ~/.config/bunki. The one
 * exception is the font cache Chromium's fontconfig keeps in
 * ~/.cache/fontconfig. Every Chromium-based program on the machine shares
 * it, and the library builds it as the process starts, before any of the
 * app's code runs. On a desktop where a browser has run it's already there.
 */
function checkWrites(home, before) {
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
}

test("the installed app finds the toolkit, shows the task list and leaves nothing behind", async (t) => {
  const { home, tools, layout, env } = setUp(t, { withNiwa: true, kotoVersion: "0.48.0" });
  const before = walk(home);
  const { app, exited } = await launch(t, env);

  const win = await app.firstWindow();
  assert.match(win.url(), /^http:\/\/127\.0\.0\.1:7471\//, "the window isn't on bunki-core's address");
  const firstTask = win.locator(".task-list li button.task").first();
  await firstTask.waitFor({ state: "visible", timeout: 10_000 });
  assert.equal((await firstTask.textContent())?.trim(), layout.TaskName);
  const windows = await app.evaluate(({ BrowserWindow }) => BrowserWindow.getAllWindows().length);
  assert.equal(windows, 1, "the app opened more than one window");

  const cores = pgrep("bunki-core");
  assert.notEqual(cores, "", "no bunki-core is running while the window is open");
  const corePid = cores.split("\n")[0].split(" ")[0];
  const coreEnv = Object.fromEntries(
    readFileSync(`/proc/${corePid}/environ`, "utf8")
      .split("\0")
      .filter((e) => e.includes("="))
      .map((e) => [e.slice(0, e.indexOf("=")), e.slice(e.indexOf("=") + 1)]),
  );
  for (const [name, value] of Object.entries(SHELL_VARS)) {
    assert.equal(coreEnv[name], value.replace("$HOME", home), `bunki-core's ${name} isn't the login shell's`);
  }
  assert.equal(coreEnv.LD_PRELOAD, undefined, "bunki-core got LD_PRELOAD");
  assert.equal(coreEnv.NODE_OPTIONS, undefined, "bunki-core got NODE_OPTIONS");
  const path = coreEnv.PATH.split(":");
  assert.ok(
    path.every((dir) => dir.startsWith("/")),
    `bunki-core's PATH has an empty or relative entry: ${coreEnv.PATH}`,
  );
  assert.ok(path.includes(tools), `bunki-core's PATH lacks ${tools}: ${coreEnv.PATH}`);

  await closeAndCheckGone(app, exited);
  checkWrites(home, before);
});

test("with niwa missing and koto too old, the installed app shows the tool check and starts nothing", async (t) => {
  const { home, tools, env } = setUp(t, { withNiwa: false, kotoVersion: "0.47.9" });
  const before = walk(home);
  const { app, exited } = await launch(t, env);

  const win = await app.firstWindow();
  assert.match(win.url(), /^file:\/\/.*\/pages\/tool-check\.html\?/, "the window isn't the tool-check page");
  const table = win.locator("main table");
  await table.waitFor({ state: "visible", timeout: 10_000 });
  const text = await win.locator("main").innerText();
  for (const want of [
    "niwa",
    "none found",
    "0.49.0",
    "https://github.com/tsukumogami/niwa",
    "koto",
    join(tools, "koto"),
    "0.47.9",
    "0.48.0",
    "https://github.com/tsukumogami/koto",
  ]) {
    assert.ok(text.includes(want), `the tool-check page doesn't show ${JSON.stringify(want)}:\n${text}`);
  }
  assert.ok(!text.includes("shirabe"), `the tool-check page lists shirabe, which is fine:\n${text}`);
  const windows = await app.evaluate(({ BrowserWindow }) => BrowserWindow.getAllWindows().length);
  assert.equal(windows, 1, "the app opened more than one window");

  assert.equal(pgrep("bunki-core"), "", "bunki-core is running while the tool-check page shows");
  await sleep(1_000);
  assert.equal(pgrep("bunki-core"), "", "bunki-core is running while the tool-check page shows");

  await closeAndCheckGone(app, exited);
  checkWrites(home, before);
});
