// bunki's main process: it finds the toolkit (niwa, koto, shirabe and Claude
// Code) and asks Claude Code whether it's signed in (setup.ts), starts
// bunki-core with the environment the finder built and what the check found
// as its first setup line, shows its
// page in one window per workspace (the windows open at the last quit, else
// the default workspace, else a chooser; shared/windows.ts), each at the size
// and place its workspace's window had last, and quits,
// taking bunki-core with it, when the last window closes. When a tool is missing or too old, or
// the shirabe plugin isn't there, it shows the tool-check page instead and
// starts nothing until that page's "Check again" finds everything in order;
// it then starts bunki-core and opens its windows in that page's place. The
// same control on bunki-core's page sends bunki-core a new setup line; a
// check never stops a bunki-core that runs. When bunki-core can't start,
// or stops while its page shows, every window shows the stopped-core page
// and nothing else starts. Only one copy runs: a second launch brings the
// first one's window forward, or opens the one that says a quit waits for
// niwa when none is open, and exits. Every permission a page asks for is denied
// but bunki-core's page writing text to the clipboard (permissionGranted).
//
// The one desktop notification: bunki-core's pages send, through their
// preload, what their bands drew and what they listed; NotifyState
// (shared/notify.ts) decides, and notifier.ts shows it. Every message is
// checked here first (fromPage).
import { readFileSync, renameSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { app, BrowserWindow, dialog, ipcMain, nativeTheme, screen, session, type WebContents, type WebFrameMain } from "electron";
import { startCore, CoreStartError, type RunningCore } from "./core.ts";
import { asksFromPage, checkGithub, checkSetup, type GithubSignIn, Rechecker, type SetupCheck } from "./setup.ts";
import { loadMacNotify } from "./macnotify.ts";
import { originOf, permissionGranted } from "./navigation.ts";
import { desktopNotifier } from "./notifier.ts";
import { holdQuits } from "./quit.ts";
import { ASK_NOTIFY_LINE, GITHUB_SIGN_IN, LISTED, NOTIFY_LINE, OBSERVE, RECHECK, SELECT, SETUP_RECHECK } from "../shared/channels.ts";
import { clickWindow, NotifyState, type NotifyClock, type Shown } from "../shared/notify.ts";
import { MacPermission, type NotifyLine } from "../shared/permission.ts";
import {
  afterPick,
  CLOSE_GRACE_MS,
  EMPTY_RECORD,
  moveTo,
  NormalBox,
  onOpenedAgain,
  openingAt,
  OpenWindows,
  parseRecord,
  readPlace,
  RECORD_FILE,
  serializeRecord,
  startPlan,
  systemGivesPlaces,
  watchPlace,
  windowAddress,
  workspaceOf,
  type WindowRecord,
} from "../shared/windows.ts";
import {
  bringForward,
  followTheme,
  openCoreStoppedWindow,
  openToolCheckWindow,
  openWindow,
  setAppMenu,
  setLaunchEnv,
  showCoreStopped,
  TOOL_CHECK_ADDRESS,
} from "./window.ts";
import { needsToolCheck, toSetupLine, type ToolCheckReport } from "../shared/toolcheck.ts";

// The name decides where Electron keeps its files: ~/.config/bunki (or
// $XDG_CONFIG_HOME/bunki) on Linux, ~/Library/Application Support/bunki on
// macOS. It has to be set before the app is ready, and before the
// single-instance lock, which lives in that folder.
app.setName("bunki");
app.setAppLogsPath();

// The environment the app was started with, copied before the app changes
// its own. The toolkit finder builds bunki-core's environment from it.
const launchEnv: NodeJS.ProcessEnv = { ...process.env };

/** Every setup check goes through this one, the launch's included. */
const setupChecks = new Rechecker(() => checkSetup(launchEnv));

function main(): void {
  // Started now, so reading the login shell, and asking Claude Code whether
  // it's signed in, overlap Electron's start-up.
  const setupPromise: Promise<SetupCheck> = setupChecks.run();
  // start() handles a failure once the app is ready; this keeps a failure
  // before then from counting as an unhandled rejection.
  setupPromise.catch(() => {});

  // On Linux, Chromium's network process creates an NSS certificate store in
  // $XDG_DATA_HOME/pki, and GTK keeps its dconf cache in $XDG_CACHE_HOME.
  // Point the app's own XDG data and cache folders inside its app folder so
  // both land there; bunki-core and anything it starts keep the environment
  // the toolkit finder built from launchEnv, and the default browser an
  // outside link opens gets the user's own values back from launchEnv.
  //
  // The GPU process can't be moved that way: Chromium forks it from a zygote
  // started before this code runs, so it keeps the launch environment, and
  // its Mesa or NVIDIA driver would write a shader cache under the user's
  // ~/.cache. The page needs no GPU, so on Linux the app draws in software
  // and never loads the driver. Moving the GPU into the main process
  // (--in-process-gpu) would also work, but would put the driver outside the
  // sandbox.
  setLaunchEnv(launchEnv);
  if (process.platform === "linux") {
    process.env.XDG_DATA_HOME = join(app.getPath("userData"), "data");
    process.env.XDG_CACHE_HOME = join(app.getPath("userData"), "cache");
    app.disableHardwareAcceleration();
  }

  app.on("window-all-closed", () => app.quit());
  // From here on a window that closes stays in the record: the app is
  // ending, and every window open now reopens at the next start.
  app.on("before-quit", () => {
    quitting = true;
    saveRecord();
  });
  app.on("will-quit", onWillQuit);
  void start(setupPromise);
}

let core: RunningCore | null = null;

/** bunki-core ships in the app's resources; an unpackaged run may name another with BUNKI_CORE_BIN. */
function coreBinary(): string {
  if (!app.isPackaged && process.env.BUNKI_CORE_BIN) {
    return process.env.BUNKI_CORE_BIN;
  }
  return join(process.resourcesPath, "bunki-core");
}

/**
 * The folder bunki-core keeps its own files in (its lock and held messages),
 * a subfolder of the app's own folder, which Electron has made by the time
 * the app is ready. bunki-core creates it owner-only on its first start.
 */
function coreDataDir(): string {
  return join(app.getPath("userData"), "core");
}

// quit holds every quit back until bunki-core has stopped, and opens the
// window that says so when that waits for niwa to clean up.
const quit = holdQuits(openCoreStoppedWindow, () => app.quit());

function onWillQuit(event: Electron.Event): void {
  const stopping = core;
  core = null;
  quit.willQuit(event, stopping);
}

// pageOrigin is bunki-core's origin once its page is in the window, the one
// origin permissionGranted lets write to the clipboard.
let pageOrigin: string | null = null;

/**
 * Denies every permission any page in the app asks for or checks: camera,
 * microphone, notifications, geolocation, clipboard reads, opening an
 * outside program for a custom-scheme link, devices and the rest. The one
 * exception is bunki-core's page writing text to the clipboard, which the
 * hand-off notice's Copy needs (permissionGranted).
 */
function denyPermissions(): void {
  const ses = session.defaultSession;
  ses.setPermissionRequestHandler((_contents, permission, callback, details) =>
    callback(permissionGranted(permission, details.requestingUrl, pageOrigin)),
  );
  ses.setPermissionCheckHandler((_contents, permission, requestingOrigin) =>
    permissionGranted(permission, requestingOrigin, pageOrigin),
  );
  ses.setDevicePermissionHandler(() => false);
}

async function start(setupPromise: Promise<SetupCheck>): Promise<void> {
  await app.whenReady();
  setAppMenu();
  followTheme(nativeTheme.shouldUseDarkColors);
  nativeTheme.on("updated", () => followTheme(nativeTheme.shouldUseDarkColors));
  denyPermissions();
  let setup: SetupCheck;
  try {
    setup = await setupPromise;
  } catch (err) {
    dialog.showErrorBox("bunki couldn't check its tools", String(err));
    app.quit();
    return;
  }
  if (needsToolCheck(setup.report)) {
    // Nothing else starts until the page's "Check again" passes. Closing
    // this window quits the app through window-all-closed, and will-quit has
    // no bunki-core to stop.
    showToolCheck(setup.report);
    return;
  }
  await openCore(setup);
}

/**
 * Shows the tool-check page and answers its "Check again". A check that
 * still finds something wrong only redraws the page. The first that finds
 * nothing starts bunki-core, once: opening holds that start, so a press
 * meanwhile begins no other.
 */
function showToolCheck(report: ToolCheckReport): void {
  const win = openToolCheckWindow(report);
  let opening = false;
  ipcMain.handle(SETUP_RECHECK, async (event): Promise<ToolCheckReport> => {
    if (win.isDestroyed() || event.sender !== win.webContents || !asksFromPage(event.senderFrame, win.webContents.mainFrame, TOOL_CHECK_ADDRESS)) {
      throw new Error("not the tool-check page");
    }
    const setup = await setupChecks.run();
    if (!needsToolCheck(setup.report) && !opening && !quitting) {
      opening = true;
      // The page closes last: the app quits when its last window closes.
      void openCore(setup).finally(() => {
        if (!win.isDestroyed()) {
          win.close();
        }
      });
    }
    return setup.report;
  });
}

/**
 * Starts bunki-core with the environment and result of a check that passed,
 * and opens its windows, or the stopped-core page when it can't start.
 */
async function openCore(setup: SetupCheck): Promise<void> {
  let running: RunningCore;
  try {
    running = await startCore({
      binary: coreBinary(),
      env: setup.toolkit.env,
      dataDir: coreDataDir(),
      setupLine: toSetupLine(setup.report),
    });
  } catch (err) {
    if (quitting) {
      return;
    }
    if (err instanceof CoreStartError) {
      // Nothing is running and nothing else starts; closing this window
      // quits the app.
      openCoreStoppedWindow(err.report);
    } else {
      dialog.showErrorBox("bunki couldn't start bunki-core", String(err));
      app.quit();
    }
    return;
  }
  if (quitting) {
    // The tool-check window closed while bunki-core started.
    void running.stop();
    return;
  }
  core = running;
  toldCore = setup;
  const origin = new URL(running.url).origin;
  pageOrigin = origin;
  const record = readRecord();
  windows = new OpenWindows(record);
  startNotify(origin);
  ipcMain.handle(RECHECK, async (event): Promise<void> => {
    if (fromPage(event) === null || !asksFromPage(event.senderFrame, event.sender.mainFrame, `${origin}/`)) {
      throw new Error("not bunki-core's page");
    }
    const again = await setupChecks.run();
    // Callers that shared one check share one line too.
    if (again !== toldCore) {
      toldCore = again;
      core?.sendSetup(toSetupLine(again.report));
    }
  });
  // Asked when a person picks, or starts, a kind of session that opens a pull
  // request. gh is looked for afresh each time, on the PATH of the latest setup
  // check: one installed since the launch is found when its folder is already
  // on that PATH, and otherwise after the next setup check. bunki-core is told
  // nothing: the answer is one word, for the page alone.
  const githubChecks = new Rechecker(() => checkGithub((toldCore ?? setup).toolkit.env));
  ipcMain.handle(GITHUB_SIGN_IN, async (event): Promise<GithubSignIn> => {
    if (fromPage(event) === null || !asksFromPage(event.senderFrame, event.sender.mainFrame, `${origin}/`)) {
      throw new Error("not bunki-core's page");
    }
    return githubChecks.run();
  });
  // The first window gets the address bunki-core printed, whose fragment
  // carries the start code; the others load bunki-core's page without one
  // and take the credential the first stores.
  startPlan(record).forEach((root, i) => {
    openCoreWindow(windowAddress(i === 0 ? running.url : `${origin}/`, root), origin);
  });
  saveRecord();
  running.onExit((report) => {
    // bunki-core is gone, so there's nothing for will-quit to stop. Every
    // window stays, now saying why, and closing them quits the app. Their
    // places are taken now: one that says why is no workspace's window.
    for (const win of workspaceWindows()) {
      takePlace(win);
    }
    core = null;
    for (const win of BrowserWindow.getAllWindows()) {
      showCoreStopped(win, report);
    }
  });
}

// toldCore is the check whose setup line bunki-core was last sent.
let toldCore: SetupCheck | null = null;

// windows tracks the workspace windows once bunki-core runs; quitting is
// set once the app has begun to quit.
let windows: OpenWindows | null = null;
let quitting = false;

function recordPath(): string {
  return join(app.getPath("userData"), RECORD_FILE);
}

/** The record from the last run; a missing or unreadable one is empty. */
function readRecord(): WindowRecord {
  try {
    return parseRecord(readFileSync(recordPath(), "utf8"));
  } catch {
    return EMPTY_RECORD;
  }
}

/**
 * Writes the record, owner-only, through a temporary file renamed over the
 * old one, so a crash mid-write leaves the old record whole. A write that
 * fails leaves the old record; the windows open now carry on.
 */
function saveRecord(): void {
  if (windows === null) {
    return;
  }
  const path = recordPath();
  const temp = `${path}.${process.pid}.tmp`;
  try {
    writeFileSync(temp, serializeRecord(windows.record()), { mode: 0o600 });
    renameSync(temp, path);
  } catch {
    // Nothing to do: the next change tries again.
  }
}

// On macOS, each workspace window's unmaximized box, which Electron loses there.
const normalBoxes = new WeakMap<BrowserWindow, NormalBox>();

/**
 * Keeps win's place as its workspace's and writes the record; still says that
 * win has stopped changing. Once bunki-core is gone every window shows the
 * stopped-core page, whose place isn't kept.
 */
function takePlace(win: BrowserWindow, still = false): void {
  const box = normalBoxes.get(win)?.read(still);
  if (windows === null || core === null) {
    return;
  }
  windows.placed(win.id, readPlace(win, windows.placeOn(windows.rootOf(win.id) ?? null), givesPlaces(), box));
  saveRecord();
}

/** Whether the system says where a window is and lets the app choose it. */
function givesPlaces(): boolean {
  return systemGivesPlaces(process.platform, launchEnv, app.commandLine.getSwitchValue("ozone-platform"));
}

/** What each display has free of docks and menu bars, the main display's first. */
function displayAreas(): Electron.Rectangle[] {
  const main = screen.getPrimaryDisplay();
  return [main, ...screen.getAllDisplays().filter((d) => d.id !== main.id)].map((d) => d.workArea);
}

/**
 * Opens a window on address, bunki-core's page, where its workspace's window
 * was last, and keeps the record in step with it: which workspace it shows,
 * a pick in its chooser, its size and place, and its closing, which leaves
 * the record CLOSE_GRACE_MS later unless the app is ending by then.
 */
function openCoreWindow(address: string, origin: string): number | undefined {
  if (windows === null) {
    return undefined;
  }
  const tracked = windows;
  const root = workspaceOf(address, origin) ?? null;
  // The navigation callback reads win and id, declared below: it's safe
  // because did-navigate fires only after loadURL starts, once openWindow
  // returns.
  const onAddress = (url: string, inPage: boolean): void => {
    const shown = workspaceOf(url, origin);
    if (shown === undefined) {
      return;
    }
    // The place is kept for the workspace the window leaves and for the one it
    // now shows, unless shows() says the window goes to that one's own place.
    const turns = shown !== tracked.rootOf(id);
    if (turns) {
      takePlace(win);
    }
    const goes = tracked.shows(id, shown, inPage);
    if (turns) {
      takePlace(win);
    }
    saveRecord();
    beginPermission(id);
    if (goes) {
      afterPick(win, () => {
        const place = tracked.arrives(id);
        // Without bunki-core the window shows the stopped-core page by now.
        if (place !== undefined && core !== null) {
          normalBoxes.get(win)?.set(place);
          moveTo(win, openingAt(place, displayAreas(), givesPlaces()));
        }
      });
    }
  };
  const win = openWindow(
    address,
    (own) => openOwn(own, origin),
    onAddress,
    openingAt(tracked.placeOn(root), displayAreas(), givesPlaces()),
  );
  const id = win.id;
  tracked.opened(id, root);
  if (process.platform === "darwin") {
    normalBoxes.set(win, new NormalBox(win, tracked.placeOn(root) ?? win.getNormalBounds()));
  }
  watchPlace(win, (still) => takePlace(win, still));
  win.on("closed", () => {
    tracked.closed(id, Date.now());
    notify?.closed(id);
    pendingSelect.delete(id);
    saveRecord();
    if (quitting) {
      return;
    }
    setTimeout(() => {
      if (!quitting) {
        tracked.settle(Date.now());
        saveRecord();
      }
    }, CLOSE_GRACE_MS + 50);
  });
  saveRecord();
  return id;
}

/**
 * A window the page asked for at bunki-core's own origin (ownWindowAddress
 * in navigation.ts): the window already on that workspace comes forward, or
 * a new one opens, locked as every window is.
 */
function openOwn(address: string, origin: string): void {
  if (windows === null || core === null) {
    return;
  }
  const root = workspaceOf(address, origin);
  if (root !== undefined && root !== null) {
    const existing = windows.windowOn(root);
    const win = existing === undefined ? null : BrowserWindow.fromId(existing);
    if (win !== null) {
      bringForward(win);
      return;
    }
  }
  openCoreWindow(address, origin);
}

// notify decides the notification once bunki-core runs. pendingSelect holds,
// for a window a click opened, the task to select once its page lists it.
let notify: NotifyState | null = null;
// permission is what bunki knows of macOS's permission to show them, on macOS
// only, once bunki-core runs.
let permission: MacPermission | undefined;
const pendingSelect = new Map<number, string>();

/**
 * The tracked workspace window a message came from, or null to drop it: it
 * must come from the main frame of a window showing bunki-core's page, at
 * bunki-core's origin. The workspace it shows is the main process's own
 * record of that window, never anything the page says.
 */
function fromPage(event: { sender: WebContents; senderFrame: WebFrameMain | null }): number | null {
  const frame = event.senderFrame;
  const main = event.sender.mainFrame;
  if (windows === null || pageOrigin === null || frame === null) {
    return null;
  }
  if (frame.processId !== main.processId || frame.routingId !== main.routingId || originOf(frame.url) !== pageOrigin) {
    return null;
  }
  const win = BrowserWindow.fromWebContents(event.sender);
  if (win === null || windows.rootOf(win.id) === undefined) {
    return null;
  }
  return win.id;
}

/** The open workspace windows, as BrowserWindows. */
function workspaceWindows(): BrowserWindow[] {
  return BrowserWindow.getAllWindows().filter((w) => windows?.rootOf(w.id) !== undefined);
}

/** Sends a window the selection a click held for it, once its page lists it. */
function deliverPending(id: number): void {
  const task = pendingSelect.get(id);
  if (task !== undefined && notify?.listing(id)?.has(task) === true) {
    pendingSelect.delete(id);
    BrowserWindow.fromId(id)?.webContents.send(SELECT, task);
  }
}

/**
 * A click on a notification: the window that sent the transition comes
 * forward while it still shows that workspace, else the window on it, else
 * a new one opens there. It's then sent the task to select, which must be in
 * its latest listing; a new window gets it once its page lists it.
 */
function onClick(n: Shown, origin: string): void {
  const tracked = windows;
  if (tracked === null || core === null) {
    return;
  }
  const target = clickWindow(n, (id) => tracked.rootOf(id), (root) => tracked.windowOn(root));
  if (target === "open") {
    const id = openCoreWindow(windowAddress(`${origin}/`, n.root), origin);
    if (id !== undefined) {
      pendingSelect.set(id, n.select);
    }
    return;
  }
  const win = BrowserWindow.fromId(target);
  if (win === null) {
    return;
  }
  bringForward(win);
  if (notify?.listing(target)?.has(n.select) === true) {
    win.webContents.send(SELECT, n.select);
  }
}

/**
 * Has bunki look at macOS's permission once window id is on a workspace and
 * its page has listed its sessions. Either can come last: a page on the
 * chooser lists the sessions too, and doesn't again once one is picked.
 */
function beginPermission(id: number): void {
  if (typeof windows?.rootOf(id) === "string" && notify?.listing(id) !== undefined) {
    permission?.begin();
  }
}

/**
 * Starts the notification rule and the page's channels to it. On macOS bunki
 * reads whether macOS shows its notifications once the first page on a
 * workspace has listed its sessions, asking for the permission then if macOS
 * was never asked, and reads again whenever one of its windows comes to the
 * front, so a switch changed in System Settings shows without a restart.
 */
function startNotify(origin: string): void {
  const clock: NotifyClock = {
    now: () => Date.now(),
    set: (fn, ms) => setTimeout(fn, ms),
    clear: (handle) => clearTimeout(handle as ReturnType<typeof setTimeout>),
  };
  const line = (): NotifyLine => (state.off ? "off" : (permission?.line ?? ""));
  const sendLine = (): void => {
    for (const win of workspaceWindows()) {
      win.webContents.send(NOTIFY_LINE, line());
    }
  };
  permission =
    process.platform === "darwin"
      ? new MacPermission({
          mac: loadMacNotify(join(process.resourcesPath, "mac-notify.node")),
          clock,
          onLine: sendLine,
          onAnswer: (show) => state.answered(show),
        })
      : undefined;
  app.on("browser-window-focus", () => permission?.look());
  const state: NotifyState = new NotifyState({
    notifier: desktopNotifier(
      (n) => onClick(n, origin),
      () => state.refused(),
    ),
    focused: () => BrowserWindow.getFocusedWindow() !== null,
    clock,
    onOff: sendLine,
    gate: permission,
  });
  notify = state;
  ipcMain.on(OBSERVE, (event, raw: unknown) => {
    const id = fromPage(event);
    if (id !== null) {
      state.observe(id, windows?.rootOf(id) ?? null, raw);
    }
  });
  ipcMain.on(LISTED, (event, raw: unknown) => {
    const id = fromPage(event);
    if (id !== null && state.listed(id, raw)) {
      beginPermission(id);
      deliverPending(id);
    }
  });
  ipcMain.handle(ASK_NOTIFY_LINE, (event): NotifyLine => (fromPage(event) === null ? "" : line()));
}

// The single-instance lock is taken before the toolkit check starts, so a
// second launch never reads the login shell or starts a bunki-core. It
// brings the first copy's focused window, else one of them, forward, whichever page that window shows,
// and quits. With none open while a quit waits for niwa, the first copy opens
// the window that says so (onOpenedAgain).
if (!app.requestSingleInstanceLock()) {
  app.quit();
} else {
  onOpenedAgain(app, {
    openWindow: () => BrowserWindow.getFocusedWindow() ?? BrowserWindow.getAllWindows()[0],
    bringForward,
    // Does nothing unless a quit waits for niwa.
    showCleaning: () => quit.showCleaning(),
  });
  main();
}
