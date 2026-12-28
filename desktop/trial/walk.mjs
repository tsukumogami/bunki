// Trial only, never merged (bunki#531, bunki#486). Walks the packaged app on
// one of GitHub's hosted Macs through macOS's question about notifications and
// the switch in System Settings, and compares what the window says with what
// macOS shows. It prints one row per question with what was expected.
//
// It reads and writes no permission database and switches off no protection.
// The one service it starts is Notification Center, which the runner's image
// leaves off. It ends itself after LIMIT, and everything it prints is also in
// shots/log.txt.
//
// Usage: node trial/walk.mjs <allow|refuse>, from desktop/, app in /Applications.
import { execFileSync } from "node:child_process";
import { appendFileSync, existsSync, mkdirSync, mkdtempSync, rmSync } from "node:fs";
import { createRequire } from "node:module";
import { tmpdir, userInfo } from "node:os";
import { join, resolve } from "node:path";
import { lay, raise } from "./standins.mjs";

if (process.env.GITHUB_ACTIONS !== "true" || process.env.RUNNER_ENVIRONMENT !== "github-hosted" || process.platform !== "darwin") {
  console.error("this runs on one of GitHub's own Macs only");
  process.exit(2);
}
const road = process.argv[2];
if (road !== "allow" && road !== "refuse") {
  console.error("usage: node trial/walk.mjs <allow|refuse>");
  process.exit(2);
}
const { chromium } = createRequire(resolve("package.json"))("playwright-core");

const ID = "dev.tsukumogami.bunki";
const APP = "/Applications/bunki.app";
const NATIVE = `${APP}/Contents/Resources/mac-notify.node`;
const NOTIFIER = "com.apple.notificationcenterui";
const PORT = 9333;
const LIMIT = 18 * 60_000;
/** How long macOS's question is left open on the refuse road; the window says it's asking for 5 minutes. */
const WATCH = 4 * 60_000;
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
const seconds = (from) => Math.round((Date.now() - from) / 1000);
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
function untried(what, why) {
  rows.push({ what, want: null, got: why, verdict: "NOT TRIED" });
  say(`ROW NOT TRIED | ${what} | ${why}`);
}
function end(code, why) {
  say(why);
  say(`The rows of the "${road}" road:`);
  for (const r of rows) say(`  ${r.verdict} | ${r.what} | expected: ${r.want ?? "(open)"} | came: ${r.got}`);
  process.exit(code);
}
setTimeout(() => {
  screen("time-is-up");
  end(1, `NOT DONE: the walk ends itself after ${LIMIT / 60_000} minutes.`);
}, LIMIT).unref();

/** Runs JavaScript for Automation through System Events, which the runner allows. */
const jxa = (body) => run("osascript", ["-l", "JavaScript", "-e", body], 45_000);
const front = (name) => run("osascript", ["-e", `tell application "System Events" to set frontmost of process "${name}" to true`]);
const bunkiInFront = () => {
  const out = run("osascript", ["-e", 'tell application "System Events" to get frontmost of process "bunki"']);
  return out === "true" ? "yes" : out === "false" ? "no" : out;
};
/** Puts Finder in front and says whether bunki left the front: a notification shows only then. */
async function toFinder() {
  front("Finder");
  await sleep(1500);
  const is = bunkiInFront();
  if (is !== "no") say(`  Finder was put in front, but bunki in front: ${is}`);
}
function click(x, y) {
  return jxa(`ObjC.import("CoreGraphics");
const post = (type) => { $.CGEventPost(0, $.CGEventCreateMouseEvent(null, type, { x: ${x}, y: ${y} }, 0)); delay(0.05); };
post(5); post(1); post(2); "done";`);
}

/** What Notification Center has on the screen; with a pattern, takes the first offered action whose name matches. */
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
  if (words.some((w) => w) || actions.length > 0) found.push({ words, actions, at: get(() => e.position()), size: get(() => e.size()) });
  for (const c of get(() => e.uiElements()) || []) visit(c, depth + 1);
};
for (const p of se.processes.whose({ bundleIdentifier: "${NOTIFIER}" })()) for (const w of get(() => p.windows()) || []) visit(w, 0);
JSON.stringify({ did, found });`);
  return failed(out) ? { did: null, found: [], failed: out } : JSON.parse(out);
}
const holding = (c, text) => c.found.find((e) => e.words.some((w) => w.includes(text)) && Array.isArray(e.at) && Array.isArray(e.size));
const asks = (c) => c.found.some((e) => e.words.some((w) => /^.bunki. Notifications$/.test(w)));
const told = (c, yes) => c.failed ?? (yes ? "yes" : "no");
function sawCenter(what) {
  const c = center();
  say(`  ${what}, on the screen: ${c.failed ?? `${c.found.length} parts`}`);
  for (const e of c.found.slice(0, 15)) say(`    ${JSON.stringify([...e.words, ...e.actions])}`);
  return c;
}
/** Opens or closes Notification Center's own list with the clock in the menu bar. */
async function clockClick() {
  const width = Number(jxa('ObjC.import("AppKit"); String($.NSScreen.mainScreen.frame.size.width)'));
  if (width > 0) click(width - 60, 15);
  await sleep(2500);
}
/** Answers macOS's question where it is: still on the screen, or in Notification Center's list. Says where, or null. */
async function answer(action) {
  if (center(action).did !== null) return "on the screen";
  await clockClick();
  const c = sawCenter("macOS's question isn't on the screen; Notification Center's list opened");
  screen("list-opened");
  const did = asks(c) ? center(action).did : null;
  await clockClick();
  return did === null ? null : "in Notification Center's list";
}

/** Reads the page of System Settings that is open; press presses bunki's own switch there, open bunki's row in the list. */
function settingsPage(want = "") {
  const out = jxa(`const want = ${JSON.stringify(want)};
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
if (want === "press" && one) { one.e.actions.byName("AXPress").perform(); did = true; }
if (want === "open" && list) {
  const bunki = seen.find((x) => x.role === "AXButton" && says(x, /^bunki\\b/i));
  if (bunki) { bunki.e.actions.byName("AXPress").perform(); did = true; }
}
JSON.stringify({ page: own ? "bunki's own" : list ? "the list of all apps" : "another", allowed: one ? Boolean(Number(one.value)) : null, did });`);
  return failed(out) ? { page: out, allowed: null, did: false } : JSON.parse(out);
}
async function openSettings() {
  run("pkill", ["-x", "System Settings"]);
  await sleep(1000);
  run("open", [`x-apple.systempreferences:com.apple.Notifications-Settings.extension?id=${ID}`]);
  await sleep(5000);
  let now = settingsPage();
  if (now.page === "the list of all apps" && settingsPage("open").did) {
    await sleep(2500);
    now = settingsPage();
  }
  say(`  System Settings: ${JSON.stringify(now)}`);
  return now;
}
/** Turns bunki's switch while bunki runs, trying until System Settings, opened anew, shows it so. */
async function turn(on) {
  let done = false;
  for (let i = 0; i < 5 && !done; i++) {
    const now = await openSettings();
    done = now.allowed === on;
    if (now.allowed === !on) {
      say(`  switch pressed: ${settingsPage("press").did}`);
      await sleep(2000);
    }
  }
  screen(on ? "settings-on" : "settings-off");
  run("pkill", ["-x", "System Settings"]);
  await sleep(1000);
  await toFinder();
  row(`System Settings shows bunki's notifications ${on ? "on" : "off"}`, "yes", done ? "yes" : "no");
  return done;
}

const LINES = {
  "macOS is asking whether bunki may show notifications. bunki uses them to tell you when a session stops on a question.": "asking",
  "macOS isn't showing bunki's notifications. You can change that in System Settings.": "isn't showing",
  "bunki can't tell whether macOS shows its notifications. You can check in System Settings.": "can't tell",
  "Notifications are off": "off",
};
const support = (home) => join(home, "Library", "Application Support", "bunki");
let s;
let app;
let page;
const line = async () => {
  const all = await page.evaluate(() => document.body.innerText.split("\n").filter((l) => /notifications/i.test(l)));
  return all.length === 0 ? "no line" : all.map((l) => LINES[l.trim()] ?? `other words: ${l}`).join(" + ");
};
/** Waits for the line for up to ms, and answers with what it is then. */
async function lineBecomes(want, ms) {
  const from = Date.now();
  await until(async () => (await line()) === want, ms);
  say(`  the line, ${seconds(from)} seconds on: ${await line()}`);
  return line();
}
const drawn = (text) => until(() => page.evaluate((t) => document.body.innerText.includes(t), text), 60_000);

/**
 * Starts the app the way the Dock does, on a session already stopped on a
 * question, which says nothing: bunki is in front while it finds it. With
 * chooser it opens on the workspace chooser, as anyone's first start does, and
 * the one workspace is picked there.
 */
async function start(n, question, chooser = false) {
  if (s === undefined) {
    // On macOS the system names the app's folder from the account, not from HOME.
    rmSync(support(userInfo().homedir), { recursive: true, force: true });
    s = lay(process.env.RUNNER_TEMP, resolve(".."), (home) => (chooser ? [] : [support(userInfo().homedir), support(home)]));
  }
  raise(s, n, question);
  const out = run("open", [...Object.entries(s.env).flatMap(([k, v]) => ["--env", `${k}=${v}`]), APP, "--args", `--remote-debugging-port=${PORT}`]);
  if (failed(out)) throw new Error(`open: ${out}`);
  app = await until(() => chromium.connectOverCDP(`http://127.0.0.1:${PORT}`, { noDefaults: true }).catch(() => null), 40_000);
  if (app === null) throw new Error("the app opened no window that can be reached");
  const pages = () => app.contexts().flatMap((c) => c.pages()).filter((p) => p.url() !== "" && p.url() !== "about:blank");
  if ((await until(() => pages().length > 0, 30_000)) === null) throw new Error("no window showed anything");
  page = pages()[0];
  if (chooser) {
    const choice = page.locator(".chooser-choice").first();
    await choice.waitFor({ state: "visible", timeout: 60_000 });
    await sleep(5000);
    row("on the workspace chooser: the window's line", "no line", await line());
    const c = center();
    row("on the workspace chooser: macOS asks", "no", told(c, asks(c)));
    screen("chooser");
    await choice.click();
  }
  const listed = await page.locator(".task-list li button.task").first().waitFor({ state: "visible", timeout: 60_000 }).then(() => true, () => false);
  if (!listed) {
    say(`  the window says: ${(await page.evaluate(() => document.body.innerText)).replaceAll("\n", " | ").slice(0, 600)}`);
    throw new Error("the window listed no session within a minute");
  }
  say("  the window lists its session");
}
/** Lets the app find the question it started on, with its window in front. */
async function settle(question) {
  front("bunki");
  if ((await drawn(question)) === null) throw new Error(`the window never drew "${question}"`);
  await sleep(15_000);
  await toFinder();
}
async function quit() {
  for (const p of app.contexts().flatMap((c) => c.pages())) await p.close().catch(() => {});
  const gone = await until(() => failed(run("pgrep", ["-f", `${APP}/`])), 20_000);
  await app.close().catch(() => {});
  if (gone === null) throw new Error("the app didn't quit within 20 seconds of its window closing");
  await sleep(1000);
}
/** Has the session stop on a new question behind Finder. */
async function stopOn(n, question) {
  await toFinder();
  const is = bunkiInFront();
  if (is !== "no") row(`bunki in front as "${question}" comes`, "no", is);
  raise(s, n, question);
  if ((await drawn(question)) === null) throw new Error(`the window never drew "${question}"`);
  say(`  the window draws "${question}"`);
}
/** Looks for a notification with these words for up to ms: the part that has them, null, or why it can't be seen. */
async function notification(question, ms) {
  const from = Date.now();
  let last;
  const found = await until(() => {
    last = center();
    return holding(last, question);
  }, ms);
  say(`  a notification for "${question}": ${found === null ? `none in ${seconds(from)} seconds` : `after ${seconds(from)} seconds ${JSON.stringify(found.words)}`}`);
  screen(`due-${question.toLowerCase().replace(/[^a-z]+/g, "-")}`);
  return { found, says: told(last, found !== null) };
}
/** macOS's own record about bunki's notifications, read only. */
function macLog(since, what) {
  const filter = `(process IN {"usernoted","NotificationCenter","usernotificationsd","bunki"} OR subsystem CONTAINS[c] "usernotif") AND eventMessage CONTAINS "${ID}"`;
  const lines = run("/usr/bin/log", ["show", "--last", `${seconds(since) + 2}s`, "--style", "compact", "--info", "--debug", "--predicate", filter], 60_000).split("\n");
  say(`  macOS's own log, ${what}: ${lines.length} lines with its heading`);
  for (const l of lines.slice(0, 60)) say(`    ${l.slice(0, 300)}`);
}

/** The first start: macOS asks, and a question that comes meanwhile is held. */
async function firstStart() {
  // Taken before the app is there, so no count of the five minutes runs short.
  const askedAt = Date.now();
  await start(1, "Ship the report?", road === "allow");
  row("first start, once the sessions are listed: the window's line", "asking", await lineBecomes("asking", 20_000));
  const c = sawCenter("just after the first start");
  screen("macos-asks");
  row("macOS's question is on the screen", "yes", told(c, asks(c)));
  await settle("Ship the report?");
  await stopOn(2, "Send the invoice?");
  row("due while macOS is asking: a notification shows", "no", (await notification("Send the invoice?", 8000)).says);
  row("the window's line meanwhile", "asking", await line());
  return askedAt;
}

/** The same app with a small change, sealed again: its code hash differs, as after an update. */
function sealAgain(change, what) {
  const hash = () => /^CDHash=(.*)$/m.exec(run("/bin/sh", ["-c", `codesign -dvvv ${APP} 2>&1`]))?.[1] ?? "unknown";
  const old = hash();
  const next = join(mkdtempSync(join(tmpdir(), "next-")), "bunki.app");
  const wrong = [
    () => run("ditto", [APP, next], 60_000),
    () => change(next),
    () => run("codesign", ["--force", "--sign", "-", "--preserve-metadata=identifier,entitlements", next], 60_000),
    () => run("codesign", ["--verify", "--deep", "--strict", next], 60_000),
    () => run("mv", [APP, join(mkdtempSync(join(tmpdir(), "old-")), "bunki.app")]),
    () => run("ditto", [next, APP], 60_000),
  ].map((step) => step()).find(failed);
  if (wrong !== undefined) throw new Error(`${what} couldn't be put in place: ${wrong}`);
  row(`${what} has another code hash`, "yes", hash() !== old && hash() !== "unknown" ? "yes" : "no");
}

async function allowRoad() {
  await firstStart();
  const pressed = Date.now();
  const where = await answer("^Name:Allow\\b");
  row("Allow was found and pressed", "on the screen", where ?? "not found");
  if (where === null) throw new Error("macOS's question couldn't be answered, so the rest would show nothing");
  const kept = await notification("Send the invoice?", 20_000);
  row("after Allow, the notification that was due shows", "yes", kept.says);
  row("the window's line after Allow", "no line", await lineBecomes("no line", 5000));
  if (kept.found !== null) {
    // It leaves the screen by itself, so it's looked for once more just before the click.
    const now = holding(center(), "Send the invoice?") ?? kept.found;
    click(Math.round(now.at[0] + now.size[0] / 2), Math.round(now.at[1] + now.size[1] / 2));
    await sleep(3000);
    row("clicking it brings bunki to the front", "yes", bunkiInFront());
    row("and opens the session", "yes", (await page.locator(".conversation").count()) > 0 ? "yes" : "no");
    screen("clicked");
  } else untried("clicking the notification", "none showed");
  macLog(pressed, "from Allow on");

  if (await turn(false)) {
    await stopOn(3, "Book the room?");
    row("switched off, then a question comes: the window's line", "isn't showing", await lineBecomes("isn't showing", 45_000));
    row("switched off: a notification shows", "no", (await notification("Book the room?", 8000)).says);
  } else untried("switched off, bunki running", "System Settings didn't take it");

  const on = await turn(true);
  if (on) {
    front("bunki");
    row("switched on again, bunki brought to the front: the window's line", "no line", await lineBecomes("no line", 10_000));
    await stopOn(4, "Order the cake?");
    row("switched on again, no restart: a notification shows", "yes", (await notification("Order the cake?", 45_000)).says);
  } else untried("switched on again, bunki running", "System Settings didn't take it");
  await quit();

  if (!on) {
    untried("another build over an allowed one", "it wasn't allowed at the end");
    return;
  }
  sealAgain((next) => run("/usr/libexec/PlistBuddy", ["-c", "Set :CFBundleShortVersionString 9.9.9", `${next}/Contents/Info.plist`]), "the second build");
  const from = Date.now();
  await start(5, "Water the plants?");
  await sleep(8000);
  const c = sawCenter("after the second build's start");
  screen("second-build");
  row("another build over an allowed one: the window's line", null, await line());
  row("another build over an allowed one: macOS asks again", null, told(c, asks(c)));
  await settle("Water the plants?");
  await stopOn(6, "Feed the cat?");
  row("another build over an allowed one: a notification shows", null, (await notification("Feed the cat?", 15_000)).says);
  macLog(from, "since the second build's start");
  await quit();
}

async function refuseRoad() {
  const askedAt = await firstStart();
  // Where macOS's question goes when nobody answers it.
  let was = "";
  while (Date.now() - askedAt < WATCH) {
    const c = center();
    const now = `question on the screen: ${told(c, asks(c))}; the line: ${await line()}`;
    if (now !== was) {
      say(`  ${seconds(askedAt)} seconds after it came, ${now}`);
      screen("question-left-open");
      was = now;
    }
    await sleep(10_000);
  }
  row(`macOS's question ${WATCH / 60_000} minutes on, unanswered`, null, was);
  row("the window's line, still unanswered", "asking", await line());
  const where = await answer("^Name:Don.t Allow\\b");
  row("Don't Allow was found and pressed", null, where ?? "not found");
  const pressedAt = seconds(askedAt);
  if (where === null) throw new Error("macOS's question couldn't be answered, so the rest would show nothing");
  row("the window's line after Don't Allow", "isn't showing", await lineBecomes("isn't showing", 10_000));
  // Later than that and the five minutes may have changed the line, not the answer.
  row("Don't Allow was pressed within five minutes of the start", "yes", pressedAt < 295 ? "yes" : `no, after ${pressedAt} seconds`);
  row("after Don't Allow, the notification that was due shows", "no", (await notification("Send the invoice?", 8000)).says);
  await quit();

  await start(3, "Book the room?");
  row("started again after Don't Allow: the window's line", "isn't showing", await lineBecomes("isn't showing", 20_000));
  const c = sawCenter("after the second start");
  row("started again after Don't Allow: macOS asks again", "no", told(c, asks(c)));
  await settle("Book the room?");
  const on = await turn(true);
  if (on) {
    front("bunki");
    row("switched on, bunki brought to the front: the window's line", "no line", await lineBecomes("no line", 10_000));
    await stopOn(4, "Order the cake?");
    row("switched on, no restart: a notification shows", "yes", (await notification("Order the cake?", 20_000)).says);
  } else untried("switched on, bunki running", "System Settings didn't take it");
  await quit();

  sealAgain((next) => run("rm", [`${next}/Contents/Resources/mac-notify.node`]), "the build without the native part");
  row("the native part is gone", "yes", existsSync(NATIVE) ? "no" : "yes");
  const from = Date.now();
  await start(5, "Water the plants?");
  row("without the native part: the window's line", "can't tell", await lineBecomes("can't tell", 20_000));
  await settle("Water the plants?");
  await stopOn(6, "Feed the cat?");
  row("without the native part: a notification shows", null, (await notification("Feed the cat?", 15_000)).says);
  row("without the native part: the window's line at the end", null, await line());
  macLog(from, "since the start without the native part");
  await quit();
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
  await (road === "allow" ? allowRoad() : refuseRoad());
} catch (e) {
  screen("stopped");
  end(1, `NOT DONE: ${String(e.message).split("\n")[0]}`);
}
const off = rows.filter((r) => r.verdict === "NOT AS EXPECTED").length;
const not = rows.filter((r) => r.verdict === "NOT TRIED").length;
end(off + not === 0 ? 0 : 1, `Done in ${seconds(began)} seconds; ${off} rows not as expected, ${not} not tried.`);
