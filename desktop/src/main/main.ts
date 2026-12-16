// bunki's main process: it finds the toolkit (niwa, koto, shirabe and Claude
// Code), starts bunki-core with the environment the finder built, shows its
// page in one window per workspace (the windows open at the last quit, else
// the default workspace, else a chooser; shared/windows.ts), and quits,
// taking bunki-core with it, when the last window closes. When a tool is missing or too old it shows the
// tool-check page instead and starts nothing. When bunki-core can't start,
// or stops while its page shows, every window shows the stopped-core page
// and nothing else starts. Only one copy runs: a second launch brings the
// first one's window forward and exits. Every permission a page asks for is denied
// but bunki-core's page writing text to the clipboard (permissionGranted).
import { readFileSync, renameSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { app, BrowserWindow, dialog, nativeTheme, session } from "electron";
import { startCore, CoreStartError, type RunningCore } from "./core.ts";
import { findToolkit, type Toolkit } from "./toolkit.ts";
import { permissionGranted } from "./navigation.ts";
import {
  CLOSE_GRACE_MS,
  EMPTY_RECORD,
  OpenWindows,
  parseRecord,
  RECORD_FILE,
  serializeRecord,
  startPlan,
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
} from "./window.ts";
import type { ToolCheckReport } from "../shared/toolcheck.ts";

// The name decides where Electron keeps its files: ~/.config/bunki (or
// $XDG_CONFIG_HOME/bunki) on Linux, ~/Library/Application Support/bunki on
// macOS. It has to be set before the app is ready, and before the
// single-instance lock, which lives in that folder.
app.setName("bunki");
app.setAppLogsPath();

// The environment the app was started with, copied before the app changes
// its own. The toolkit finder builds bunki-core's environment from it.
const launchEnv: NodeJS.ProcessEnv = { ...process.env };

function main(): void {
  // Started now, so reading the login shell overlaps Electron's start-up.
  const toolkitPromise: Promise<Toolkit> = findToolkit(launchEnv);
  // start() handles a failure once the app is ready; this keeps a failure
  // before then from counting as an unhandled rejection.
  toolkitPromise.catch(() => {});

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
  void start(toolkitPromise);
}

let core: RunningCore | null = null;
let coreStopped = false;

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

function onWillQuit(event: Electron.Event): void {
  if (core === null || coreStopped) {
    return;
  }
  event.preventDefault();
  const stopping = core;
  core = null;
  void stopping.stop().finally(() => {
    coreStopped = true;
    app.quit();
  });
}

/** What the tool-check page gets: the results without the environment, which can hold tokens. */
function toReport(toolkit: Toolkit): ToolCheckReport {
  return {
    shellRead: toolkit.shellRead,
    shell: toolkit.shell,
    shellTimeoutMs: toolkit.shellTimeoutMs,
    tools: toolkit.tools,
    plugin: toolkit.plugin,
  };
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

async function start(toolkitPromise: Promise<Toolkit>): Promise<void> {
  await app.whenReady();
  setAppMenu();
  followTheme(nativeTheme.shouldUseDarkColors);
  nativeTheme.on("updated", () => followTheme(nativeTheme.shouldUseDarkColors));
  denyPermissions();
  let toolkit: Toolkit;
  try {
    toolkit = await toolkitPromise;
  } catch (err) {
    dialog.showErrorBox("bunki couldn't check its tools", String(err));
    app.quit();
    return;
  }
  if (!toolkit.tools.every((t) => t.problem === "ok") || toolkit.plugin.problem !== "ok") {
    // Nothing else starts. Closing this window quits the app through
    // window-all-closed, and will-quit has no bunki-core to stop.
    openToolCheckWindow(toReport(toolkit));
    return;
  }
  let running: RunningCore;
  try {
    running = await startCore({ binary: coreBinary(), env: toolkit.env, dataDir: coreDataDir() });
  } catch (err) {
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
  core = running;
  const origin = new URL(running.url).origin;
  pageOrigin = origin;
  const record = readRecord();
  windows = new OpenWindows(record);
  // The first window gets the address bunki-core printed, whose fragment
  // carries the start code; the others load bunki-core's page without one
  // and take the credential the first stores.
  startPlan(record).forEach((root, i) => {
    openCoreWindow(windowAddress(i === 0 ? running.url : `${origin}/`, root), origin);
  });
  saveRecord();
  running.onExit((report) => {
    // bunki-core is gone, so there's nothing for will-quit to stop. Every
    // window stays, now saying why, and closing them quits the app.
    core = null;
    for (const win of BrowserWindow.getAllWindows()) {
      showCoreStopped(win, report);
    }
  });
}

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

/**
 * Opens a window on address, bunki-core's page, and keeps the record in
 * step with it: which workspace it shows, a pick in its chooser, and its
 * closing, which leaves the record CLOSE_GRACE_MS later unless the app is
 * ending by then.
 */
function openCoreWindow(address: string, origin: string): void {
  if (windows === null) {
    return;
  }
  const tracked = windows;
  // The navigation callback reads id, declared below: it's safe because
  // did-navigate fires only after loadURL starts, once openWindow returns.
  const win = openWindow(address, (own) => openOwn(own, origin), (url, inPage) => {
    const root = workspaceOf(url, origin);
    if (root !== undefined) {
      tracked.shows(id, root, inPage);
      saveRecord();
    }
  });
  const id = win.id;
  tracked.opened(id, workspaceOf(address, origin) ?? null);
  win.on("closed", () => {
    tracked.closed(id, Date.now());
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

// The single-instance lock is taken before the toolkit check starts, so a
// second launch never reads the login shell or starts a bunki-core. It
// brings the first copy's focused window, else one of them, forward, whichever page that window shows,
// and quits.
if (!app.requestSingleInstanceLock()) {
  app.quit();
} else {
  app.on("second-instance", () => {
    const win = BrowserWindow.getFocusedWindow() ?? BrowserWindow.getAllWindows()[0];
    if (win !== undefined) {
      bringForward(win);
    }
  });
  main();
}
