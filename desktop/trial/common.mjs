// What the two trial checks share: made-up sessions with stand-in tools, the
// app's page over the DevTools protocol, and the record of what each step
// showed and how it was driven.
//
// These write to the home folder and start an app, so they run on a hosted
// runner and nowhere else.
import { execFileSync } from "node:child_process";
import { appendFileSync, chmodSync, copyFileSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, writeFileSync } from "node:fs";
import { homedir, tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { chromium } from "playwright-core";

if (process.env.GITHUB_ACTIONS !== "true") {
  console.error("these checks run on a hosted runner only");
  process.exit(2);
}

export const repo = fileURLToPath(new URL("../..", import.meta.url));
export const home = homedir();
export const PORT = 9333;
export const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

/** Waits until check() is true, up to ms; returns whether it was. */
export async function waitFor(check, ms) {
  const deadline = Date.now() + ms;
  for (;;) {
    try {
      if (await check()) {
        return true;
      }
    } catch {
      // Not there yet.
    }
    if (Date.now() >= deadline) {
      return false;
    }
    await sleep(100);
  }
}

function writeExec(path, body) {
  writeFileSync(path, `#!/bin/sh\n${body}\n`);
  chmodSync(path, 0o755);
}

/**
 * Lays out the end-to-end fixture with a second workspace, and the stand-in
 * tools in ~/.tsuku/tools/current, as desktop/test/installed.test.mjs does in
 * a home of its own. Returns the two workspaces' folders.
 */
export function setUp() {
  // macOS names its temporary folder through a link.
  const work = mkdtempSync(join(realpathSync(tmpdir()), "bunki-trial-"));
  const layout = JSON.parse(execFileSync("go", ["run", "./core/tools/fixturedir", join(work, "fixture")], { cwd: repo, encoding: "utf8" }));
  const tools = join(home, ".tsuku", "tools", "current");
  mkdirSync(tools, { recursive: true });
  // The stand-in reads its answers beside its own path, which macOS gives it
  // as it was called: through a link it would look in this folder instead.
  writeExec(join(tools, "niwa"), `exec "${join(layout.NiwaDir, "niwa")}" "$@"`);
  writeExec(
    join(tools, "koto"),
    `if [ "$1" = decisions ]; then echo '{"v":1,"items":[],"unread":[],"covered":[]}'; exit 0; fi\necho '{"version":"0.56.0"}'`,
  );
  writeExec(join(tools, "shirabe"), "echo 'shirabe 0.66.0'");
  writeExec(join(tools, "claude"), "echo '2.1.183 (Claude Code)'");
  mkdirSync(join(home, ".claude", "plugins"), { recursive: true });
  copyFileSync(join(layout.ClaudeHome, "plugins", "installed_plugins.json"), join(home, ".claude", "plugins", "installed_plugins.json"));

  const other = join(work, "other");
  const instance = join(other, "inst-1");
  mkdirSync(instance, { recursive: true });
  const listing = join(layout.NiwaDir, "stdout.txt");
  const doc = JSON.parse(readFileSync(listing, "utf8"));
  doc.workspaces.push({ root: other, names: ["other"], state: "ok" });
  doc.sessions.push({
    session: {
      dispatch_id: "f0e1d2c3-b4a5-4968-8776-655443322110",
      session_id: "d1e2f3a4-0b1c-4d2e-8f3a-5b6c7d8e9f0a",
      short_id: "d1e2f3a4",
      session_name: "other-session",
      instance_name: "inst-1",
      instance_path: instance,
      workspace_root: other,
      agent: "claude",
    },
    exists: "yes",
    has_instance: true,
    created: "2026-11-30T10:05:00Z",
  });
  writeFileSync(listing, JSON.stringify(doc));
  const workspaces = join(layout.NiwaDir, "workspace.stdout.txt");
  const list = JSON.parse(readFileSync(workspaces, "utf8"));
  list.workspaces.push({ name: "other", root: other, state: "ok", instances: 1, repos: 1 });
  writeFileSync(workspaces, JSON.stringify(list));
  return { main: layout.Workspace, other };
}

/** The app's record of its windows, in its own folder. */
export const recordFile = join(process.platform === "darwin" ? join(home, "Library", "Application Support") : join(home, ".config"), "bunki", "windows.json");

/** Has the next start open one window on each root, with places as the ones kept. */
export function writeRecord(roots, places = []) {
  mkdirSync(join(recordFile, ".."), { recursive: true, mode: 0o700 });
  writeFileSync(recordFile, JSON.stringify({ version: 1, default: roots[0], open: roots, places }), { mode: 0o600 });
}

export function readRecord() {
  return JSON.parse(readFileSync(recordFile, "utf8"));
}

/** Connects to the app's page once it answers on PORT. */
export async function connect() {
  let browser;
  let last;
  const up = await waitFor(async () => {
    try {
      browser = await chromium.connectOverCDP(`http://127.0.0.1:${PORT}`, { timeout: 5_000 });
      return true;
    } catch (e) {
      last = e;
      return false;
    }
  }, 60_000);
  if (!up) {
    throw new Error(`the app answered on no DevTools port within a minute: ${last}`);
  }
  const pages = () =>
    browser
      .contexts()
      .flatMap((c) => c.pages())
      .filter((p) => p.url().startsWith("http://127.0.0.1:7471/"));
  return {
    pages,
    close: () => browser.close().catch(() => {}),
    /** The window's page on root (null for the chooser), once its list or its choices are drawn. */
    async on(root) {
      let page;
      const there = await waitFor(() => {
        page = pages().find((p) => new URL(p.url()).searchParams.get("workspace") === root);
        return page !== undefined;
      }, 20_000);
      if (!there) {
        throw new Error(`no window on ${root === null ? "the chooser" : "that workspace"}: ${pages().length} pages`);
      }
      const drawn = root === null ? "button.chooser-choice" : ".task-list li button.task";
      await page.locator(drawn).first().waitFor({ state: "visible", timeout: 20_000 });
      return page;
    },
  };
}

/** A step no way of driving it brought about: the runner lacked something, or the app didn't answer. */
export class NotDriven extends Error {}

/**
 * Tries each way of doing one thing, most like a person's first, until
 * happened() is true, and notes which it was. The ways that did nothing are
 * noted too.
 */
export async function drive(notes, what, ways, happened, ms = 6_000) {
  const missed = [];
  for (const [how, act] of ways) {
    try {
      await act();
    } catch (e) {
      missed.push(`${how}: ${String(e.stderr ?? e.message).trim().split("\n")[0]}`);
      if (await waitFor(happened, 500)) {
        break;
      }
      continue;
    }
    if (await waitFor(happened, ms)) {
      notes.push({ step: what, by: how, ...(missed.length > 0 ? { missed } : {}) });
      return how;
    }
    missed.push(`${how}: nothing happened`);
  }
  if (await waitFor(happened, 0)) {
    notes.push({ step: what, by: "one of the ways below, late", missed });
    return "late";
  }
  notes.push({ step: what, by: "nothing", missed });
  throw new NotDriven(`${what}: ${missed.join("; ")}`);
}

export const near = (a, b, by = 2) => a !== undefined && b !== undefined && ["x", "y", "w", "h"].every((k) => Math.abs(a[k] - b[k]) <= by);
export const say = (b) => (b === undefined ? "nothing" : `${b.w} by ${b.h} at ${b.x},${b.y}`);

const results = [];

/**
 * Runs one check. body gets a list for its steps and returns what it saw as
 * [{ claim, holds, saw }].
 */
export async function check(name, body, after) {
  const steps = [];
  const result = { name, app: process.env.TRIAL_APP, steps };
  try {
    result.claims = await body(steps);
    result.verdict = result.claims.every((c) => c.holds) ? "holds" : "does not hold";
  } catch (e) {
    result.verdict = e instanceof NotDriven ? "not shown" : "broke";
    result.why = String(e.message);
  } finally {
    await after().catch((e) => {
      result.after = String(e.message);
    });
  }
  results.push(result);
  writeFileSync(join(process.env.TRIAL_OUT, "results.json"), JSON.stringify({ results }, null, 2));
  console.log(JSON.stringify(result, null, 2));
}

/**
 * Writes the results and ends the process. On the branch's app every check
 * has to hold. On the control, which has main's window code, none may.
 */
export function finish(dir, facts) {
  const control = process.env.TRIAL_APP === "main";
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, "results.json"), JSON.stringify({ facts, results }, null, 2));
  const lines = [`### ${control ? "Control: main's window code" : "The branch"}`, "", "| Check | Result | What was seen | Driven by |", "|---|---|---|---|"];
  for (const r of results) {
    const saw = r.claims?.map((c) => `${c.claim}: ${c.holds ? "yes" : "no"} (${c.saw})`).join("<br>") ?? r.why;
    lines.push(`| ${r.name} | ${r.verdict} | ${saw} | ${r.steps.map((s) => `${s.step}: ${s.by}`).join("<br>")} |`);
  }
  lines.push("", `\`${JSON.stringify(facts)}\``, "");
  if (process.env.GITHUB_STEP_SUMMARY) {
    appendFileSync(process.env.GITHUB_STEP_SUMMARY, lines.join("\n") + "\n");
  }
  console.log(lines.join("\n"));
  const wanted = control ? "does not hold" : "holds";
  process.exit(results.length > 0 && results.every((r) => r.verdict === wanted) ? 0 : 1);
}
