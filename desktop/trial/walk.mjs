// Trial only, never merged (bunki#531, bunki#486). Can bunki's own add-on read
// what macOS answers about bunki's notifications? It drives the packaged app
// on one of GitHub's hosted Macs through src/main/trial.ts, does what a person
// would do in Notification Center and System Settings, and prints one row per
// question with what was expected.
//
// It reads and writes no permission database and switches off no protection.
// The one service it starts is Notification Center, which the runner's image
// leaves off. It ends itself after LIMIT, and everything it prints is also in
// shots/log.txt.
//
// Usage: node trial/walk.mjs <allow|refuse>, from desktop/, app in /Applications.
import { execFileSync } from "node:child_process";
import { appendFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, renameSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

if (process.env.GITHUB_ACTIONS !== "true" || process.env.RUNNER_ENVIRONMENT !== "github-hosted" || process.platform !== "darwin") {
  console.error("this runs on one of GitHub's own Macs only");
  process.exit(2);
}
const road = process.argv[2];
if (road !== "allow" && road !== "refuse") {
  console.error("usage: node trial/walk.mjs <allow|refuse>");
  process.exit(2);
}

const ID = "dev.tsukumogami.bunki";
const APP = "/Applications/bunki.app";
const HELPER = `${APP}/Contents/MacOS/notify-status-helper`;
const NOTIFIER = "com.apple.notificationcenterui";
const LIMIT = 13 * 60_000;
const began = Date.now();
const shots = resolve("shots");
mkdirSync(shots, { recursive: true });

const say = (line) => {
  const text = `${new Date().toISOString().slice(11, 23)} ${line}`;
  console.log(text);
  appendFileSync(join(shots, "log.txt"), `${text}\n`);
};
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const run = (cmd, args, timeout = 20_000) => {
  try {
    return execFileSync(cmd, args, { encoding: "utf8", stdio: ["ignore", "pipe", "pipe"], timeout, maxBuffer: 1 << 26 }).trim();
  } catch (e) {
    return `failed: ${String(e.stderr || e.message).trim().split("\n")[0]}`;
  }
};
const failed = (out) => out.startsWith("failed: ");
const until = async (check, ms) => {
  const end = Date.now() + ms;
  for (;;) {
    const v = await check();
    if (v || Date.now() >= end) return v || null;
    await sleep(200);
  }
};
let shot = 0;
function screen(name) {
  const file = `${String(++shot).padStart(2, "0")}-${name}.png`;
  const out = run("screencapture", ["-x", join(shots, file)]);
  say(`  picture: ${failed(out) ? out : file}`);
}

// One row per question: what was expected (null: nothing was) and what came.
const rows = [];
function row(what, want, got) {
  const verdict = want === null ? "SEEN" : got === want ? "AS EXPECTED" : "NOT AS EXPECTED";
  rows.push({ what, want, got, verdict });
  say(`ROW ${verdict} | ${what} | expected: ${want ?? "(open)"} | came: ${got}`);
}
function table() {
  say("");
  say(`The rows of the "${road}" road:`);
  for (const r of rows) say(`  ${r.verdict} | ${r.what} | expected: ${r.want ?? "(open)"} | came: ${r.got}`);
}
function end(code, why) {
  say(why);
  table();
  process.exit(code);
}
setTimeout(() => end(1, `The walk ends itself after ${LIMIT / 60_000} minutes.`), LIMIT).unref();

let dir = "";
let asked = 0;
async function start() {
  dir = mkdtempSync(join(tmpdir(), "trial-"));
  const out = run("open", ["--env", `BUNKI_TRIAL_DIR=${dir}`, APP]);
  if (failed(out)) throw new Error(`open: ${out}`);
  if ((await until(() => existsSync(join(dir, "ready")), 60_000)) === null) throw new Error("the app didn't get ready within a minute");
  say(`  the app is ready: ${readFileSync(join(dir, "ready"), "utf8")}`);
}
async function tell(ask, title) {
  const n = String(++asked);
  writeFileSync(join(dir, `${n}.part`), JSON.stringify({ ask, title }));
  renameSync(join(dir, `${n}.part`), join(dir, `${n}.ask`));
  const file = join(dir, `${n}.answer`);
  if ((await until(() => existsSync(file), 15_000)) === null) throw new Error(`the app didn't answer "${ask}" within 15 seconds`);
  const text = readFileSync(file, "utf8");
  say(`  ${ask}${title ? ` "${title}"` : ""}: ${text}`);
  return JSON.parse(text);
}
const status = async () => {
  const a = await tell("status");
  return a.status ?? `error: ${a.error}`;
};
/** Reads until the status is the one wanted, for up to ms, and says how long it took. */
async function statusBecomes(want, ms) {
  const from = Date.now();
  let got = await status();
  while (got !== want && Date.now() - from < ms) {
    await sleep(1000);
    got = await status();
  }
  say(`  ${((Date.now() - from) / 1000).toFixed(1)} seconds after`);
  return got;
}
function helper() {
  const out = run(HELPER, []);
  say(`  the program in Contents/MacOS: ${out}`);
  try {
    return JSON.parse(out).status;
  } catch {
    return out;
  }
}
async function quit() {
  run("pkill", ["-x", "bunki"]);
  if ((await until(() => failed(run("pgrep", ["-x", "bunki"])), 15_000)) === null) throw new Error("the app didn't quit");
  await sleep(1000);
}

/** Runs JavaScript for Automation through System Events, which the runner allows. */
const jxa = (body) => run("osascript", ["-l", "JavaScript", "-e", body], 45_000);
/** What Notification Center shows; with a pattern, takes the first offered action whose name matches. */
function center(action = null) {
  const out = jxa(`const action = ${JSON.stringify(action)};
const se = Application("System Events");
const found = [];
let did = null;
const get = (f) => { try { const v = f(); return v === undefined || v === null ? "" : v; } catch { return ""; } };
const visit = (e, depth) => {
  if (depth > 16 || did !== null) return;
  const words = [get(() => e.name()), get(() => e.description()), String(get(() => e.value())).slice(0, 200)];
  const actions = [];
  for (const a of get(() => e.actions()) || []) {
    const n = get(() => a.name()) + " / " + get(() => a.description());
    actions.push(n);
    if (did === null && action !== null && new RegExp(action).test(n)) { a.perform(); did = n; }
  }
  if (words.some((w) => w) || actions.length > 0) found.push([get(() => e.subrole()), ...words, ...actions]);
  for (const c of get(() => e.uiElements()) || []) visit(c, depth + 1);
};
for (const p of se.processes.whose({ bundleIdentifier: "${NOTIFIER}" })()) for (const w of get(() => p.windows()) || []) visit(w, 0);
JSON.stringify({ did, found });`);
  return failed(out) ? { did: null, found: [], failed: out } : JSON.parse(out);
}
const asks = (c) => c.found.some((e) => e.some((w) => /^.bunki. Notifications$/.test(w)));
const shows = (c, title) => c.found.some((e) => e.some((w) => w.includes(title)));
function sawCenter(what) {
  const c = center();
  say(`  ${what}, Notification Center holds ${c.failed ?? `${c.found.length} parts`}`);
  for (const e of c.found.filter((x) => x.some((w) => /bunki|trial|Allow/i.test(w))).slice(0, 12)) say(`    ${JSON.stringify(e)}`);
  return c;
}
/** "yes" or "no", or why it couldn't be seen. */
const told = (c, yes) => c.failed ?? (yes ? "yes" : "no");

/** Reads the page of System Settings that is open; with press, presses bunki's own switch there. */
function settingsPage(press = false) {
  const out = jxa(`const press = ${press};
const p = Application("System Events").processes.byName("System Settings");
const seen = [];
const get = (f) => { try { return f(); } catch { return null; } };
const visit = (e, d) => {
  if (d > 14) return;
  seen.push({ e, role: get(() => e.role()), words: [get(() => e.name()), get(() => e.description()), get(() => e.value())].map((v) => (typeof v === "string" ? v.trim() : "")), value: get(() => e.value()) });
  for (const c of get(() => e.uiElements()) || []) visit(c, d + 1);
};
for (const w of get(() => p.windows()) || []) visit(w, 0);
const says = (x, r) => x.words.some((v) => r.test(v));
const ALLOW = /^allow notifications$/i;
const switches = seen.filter((x) => x.role === "AXCheckBox" || x.role === "AXSwitch");
const list = seen.some((x) => says(x, /^allow notifications (when|from)/i));
const own = !list && seen.some((x) => says(x, /^bunki$/i)) && seen.some((x) => says(x, ALLOW));
const one = own ? switches.find((x) => says(x, ALLOW)) || switches[0] : undefined;
let did = false;
if (press && one) { one.e.actions.byName("AXPress").perform(); did = true; }
JSON.stringify({ page: own ? "bunki's own" : list ? "the list of all apps" : "another", allowed: one ? Boolean(Number(one.value)) : null, did });`);
  return failed(out) ? { page: out, allowed: null, did: false } : JSON.parse(out);
}
async function openSettings() {
  for (let i = 0; ; i++) {
    run("pkill", ["-x", "System Settings"]);
    await sleep(1000);
    run("open", [`x-apple.systempreferences:com.apple.Notifications-Settings.extension?id=${ID}`]);
    await sleep(6000);
    const now = settingsPage();
    say(`  System Settings: ${JSON.stringify(now)}`);
    if (now.allowed !== null || i === 1) return now;
  }
}
/** Presses the switch while bunki runs. The status is read right after, then the page is opened anew. */
async function turn(on) {
  const before = await openSettings();
  if (before.allowed === !on) say(`  switch pressed: ${settingsPage(true).did}`);
  const word = on ? "allowed" : "refused";
  row(`bunki running, its notifications switched ${on ? "on" : "off"} in System Settings`, word, await statusBecomes(word, 15_000));
  const after = await openSettings();
  screen(on ? "settings-on" : "settings-off");
  row(`System Settings opened anew shows the switch ${on ? "on" : "off"}`, "yes", after.allowed === on ? "yes" : `no: ${JSON.stringify(after)}`);
  run("pkill", ["-x", "System Settings"]);
  await sleep(1000);
}
async function showOne(title, wantShown) {
  await tell("show", title);
  await sleep(2500);
  const c = sawCenter(`after showing "${title}"`);
  screen(`show-${title.toLowerCase().replaceAll(" ", "-")}`);
  row(`a notification shows: ${title}`, wantShown, told(c, shows(c, title)));
  await tell("events");
  const history = await tell("history");
  row(`getHistory() lists it: ${title}`, null, Array.isArray(history) ? (history.includes(title) ? "yes" : "no") : JSON.stringify(history));
}
/** macOS's own record about bunki's notifications since a time, read only. */
function macLog(since, what) {
  const seconds = Math.ceil((Date.now() - since) / 1000) + 2;
  const filter = `(process IN {"usernoted","NotificationCenter","usernotificationsd","bunki","notify-status-helper"} OR subsystem CONTAINS[c] "usernotif") AND eventMessage CONTAINS "${ID}"`;
  const lines = run("/usr/bin/log", ["show", "--last", `${seconds}s`, "--style", "compact", "--info", "--debug", "--predicate", filter], 60_000).split("\n");
  say(`  macOS's own log, ${what}: ${lines.length} lines with its heading`);
  for (const l of lines.slice(0, 40)) say(`    ${l.slice(0, 300)}`);
}

/** Before anything asked, then the question itself, up to its answer. */
async function question() {
  const from = Date.now();
  await start();
  row("nothing asked yet", "not asked yet", await status());
  row("the program in Contents/MacOS, nothing asked yet", null, helper());
  await sleep(3000);
  const before = sawCenter("after reading twice");
  row("reading brings up macOS's question", "no", told(before, asks(before)));
  macLog(from, "from the start to the reads");

  await tell("ask");
  await sleep(4000);
  const after = sawCenter("after isSupported() alone");
  screen("macos-asks");
  row("isSupported() alone brings up macOS's question", "yes", told(after, asks(after)));
  row("macOS's question is open", "not asked yet", await status());

  const did = center(road === "allow" ? "^Name:Allow\\b" : "^Name:Don.t Allow\\b").did;
  say(`  pressed: ${did === null ? "nothing, no such button" : did.replaceAll("\n", " | ")}`);
  const word = road === "allow" ? "allowed" : "refused";
  row(`macOS's question answered with "${road === "allow" ? "Allow" : "Don't Allow"}"`, word, did === null ? "the button wasn't found" : await statusBecomes(word, 15_000));
  screen("macos-answered");
  row(`the program in Contents/MacOS, ${word}`, null, helper());
  if (did === null) throw new Error("macOS's question couldn't be answered, so the rest would show nothing");
}

/** The same app with another version, sealed again: its code hash differs, as after an update. */
async function update() {
  await quit();
  const hash = () => /^CDHash=(.*)$/m.exec(run("/bin/sh", ["-c", `codesign -dvvv ${APP} 2>&1`]))?.[1] ?? "unknown";
  const old = hash();
  const next = join(mkdtempSync(join(tmpdir(), "next-")), "bunki.app");
  const steps = [
    run("ditto", [APP, next], 60_000),
    run("/usr/libexec/PlistBuddy", ["-c", "Set :CFBundleShortVersionString 9.9.9", `${next}/Contents/Info.plist`]),
    run("codesign", ["--force", "--sign", "-", "--preserve-metadata=identifier,entitlements", next], 60_000),
    run("codesign", ["--verify", "--deep", "--strict", next], 60_000),
    run("mv", [APP, join(mkdtempSync(join(tmpdir(), "old-")), "bunki.app")]),
    run("ditto", [next, APP], 60_000),
  ];
  const wrong = steps.find(failed);
  if (wrong !== undefined) throw new Error(`the second build couldn't be put in place: ${wrong}`);
  row("the second build has another code hash", "yes", hash() !== old && hash() !== "unknown" ? "yes" : "no");
  await start();
  row("another build over the first, allowed before", null, await status());
  await tell("ask");
  await sleep(4000);
  const c = sawCenter("after isSupported() in the second build");
  screen("second-build");
  row("the second build brings up macOS's question again", null, told(c, asks(c)));
  row("the second build, after asking", null, await status());
}

try {
  say(`road: ${road}; macOS ${run("sw_vers", ["-productVersion"])}, ${run("uname", ["-m"])}`);
  row("the app's signature holds", "yes", run("codesign", ["--verify", "--deep", "--strict", APP], 60_000) === "" ? "yes" : "no");
  if (failed(run("pgrep", ["-x", "NotificationCenter"]))) {
    say(`  Notification Center started: ${run("launchctl", ["load", "-w", `/System/Library/LaunchAgents/${NOTIFIER}.plist`]) || "done"}`);
    await until(() => !failed(run("pgrep", ["-x", "NotificationCenter"])), 10_000);
    await sleep(3000);
  }
  // macOS's own notifications would cover the switch in System Settings.
  for (let i = 0; i < 3; i++) {
    if (center("^Name:Close\\b").did === null) break;
    await sleep(1500);
  }
  await question();
  if (road === "allow") {
    await showOne("While allowed", "yes");
    const from = Date.now();
    await turn(false);
    await showOne("While off", "no");
    macLog(from, "while switched off");
    await turn(true);
    await showOne("On again", "yes");
    await update();
  } else {
    await showOne("After the refusal", "no");
    await quit();
    await start();
    row("started again after \"Don't Allow\"", "refused", await status());
    await turn(true);
    await showOne("Allowed later", "yes");
  }
  await quit();
} catch (e) {
  screen("stopped");
  end(1, `NOT DONE: ${String(e.message).split("\n")[0]}`);
}
const off = rows.filter((r) => r.verdict === "NOT AS EXPECTED").length;
end(off === 0 ? 0 : 1, `Done in ${Math.round((Date.now() - began) / 1000)} seconds; ${off} rows not as expected.`);
