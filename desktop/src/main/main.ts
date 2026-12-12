// bunki's main process: it starts bunki-core, shows its page in a window of
// its own, and quits, taking bunki-core with it, when that window closes.
import { join } from "node:path";
import { app, dialog } from "electron";
import { startCore, CoreStartError, type RunningCore } from "./core.ts";
import { openWindow } from "./window.ts";

// The name decides where Electron keeps its files: ~/.config/bunki (or
// $XDG_CONFIG_HOME/bunki) on Linux, ~/Library/Application Support/bunki on
// macOS. It has to be set before the app is ready.
app.setName("bunki");
app.setAppLogsPath();

// bunki-core gets the environment the app was started with.
const launchEnv: NodeJS.ProcessEnv = { ...process.env };

// On Linux, Chromium's network process creates an NSS certificate store in
// $XDG_DATA_HOME/pki. Point the app's own XDG data folder inside its app
// folder so that store lands there; bunki-core and anything it starts keep
// launchEnv's.
if (process.platform === "linux") {
  process.env.XDG_DATA_HOME = join(app.getPath("userData"), "data");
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

app.on("window-all-closed", () => app.quit());

app.on("will-quit", (event) => {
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
});

async function start(): Promise<void> {
  await app.whenReady();
  try {
    core = await startCore({ binary: coreBinary(), env: launchEnv });
  } catch (err) {
    const detail =
      err instanceof CoreStartError && err.lastErrorLine !== "" ? `${err.message}\n\n${err.lastErrorLine}` : String(err);
    dialog.showErrorBox("bunki couldn't start bunki-core", detail);
    app.quit();
    return;
  }
  openWindow(core.url);
}

void start();
