// bunki's main process: it finds the toolkit (niwa, koto, shirabe and Claude
// Code), starts bunki-core with the environment the finder built, shows its
// page in a window of its own, and quits, taking bunki-core with it, when
// that window closes. When a tool is missing or too old it shows the
// tool-check page instead and starts nothing. When bunki-core can't start,
// or stops while its page shows, the window shows the stopped-core page and
// nothing else starts. Only one copy runs: a second launch brings the first
// one's window forward and exits. Every permission a page asks for is denied
// but bunki-core's page writing text to the clipboard (permissionGranted).
import { join } from "node:path";
import { app, BrowserWindow, dialog, session } from "electron";
import { startCore, CoreStartError, type RunningCore } from "./core.ts";
import { findToolkit, type Toolkit } from "./toolkit.ts";
import { permissionGranted } from "./navigation.ts";
import {
  bringForward,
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
  denyPermissions();
  let toolkit: Toolkit;
  try {
    toolkit = await toolkitPromise;
  } catch (err) {
    dialog.showErrorBox("bunki couldn't check its tools", String(err));
    app.quit();
    return;
  }
  if (!toolkit.tools.every((t) => t.problem === "ok")) {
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
  pageOrigin = new URL(running.url).origin;
  const win = openWindow(running.url);
  running.onExit((report) => {
    // bunki-core is gone, so there's nothing for will-quit to stop. The
    // window stays, now saying why, and closing it quits the app.
    core = null;
    if (!win.isDestroyed()) {
      showCoreStopped(win, report);
    }
  });
}

// The single-instance lock is taken before the toolkit check starts, so a
// second launch never reads the login shell or starts a bunki-core. It
// brings the first copy's window forward, whichever page that window shows,
// and quits.
if (!app.requestSingleInstanceLock()) {
  app.quit();
} else {
  app.on("second-instance", () => {
    const win = BrowserWindow.getAllWindows()[0];
    if (win !== undefined) {
      bringForward(win);
    }
  });
  main();
}
