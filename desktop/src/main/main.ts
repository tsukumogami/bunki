// bunki's main process: it finds the toolkit (niwa, koto, shirabe and Claude
// Code), starts bunki-core with the environment the finder built, shows its
// page in a window of its own, and quits, taking bunki-core with it, when
// that window closes. When a tool is missing or too old it shows the
// tool-check page instead and starts nothing.
import { join } from "node:path";
import { app, dialog } from "electron";
import { startCore, CoreStartError, type RunningCore } from "./core.ts";
import { findToolkit, type Toolkit } from "./toolkit.ts";
import { openToolCheckWindow, openWindow } from "./window.ts";
import type { ToolCheckReport } from "../shared/toolcheck.ts";

// The name decides where Electron keeps its files: ~/.config/bunki (or
// $XDG_CONFIG_HOME/bunki) on Linux, ~/Library/Application Support/bunki on
// macOS. It has to be set before the app is ready.
app.setName("bunki");
app.setAppLogsPath();

// The environment the app was started with, copied before the app changes
// its own. The toolkit finder builds bunki-core's environment from it.
const launchEnv: NodeJS.ProcessEnv = { ...process.env };

// Started now, so reading the login shell overlaps Electron's start-up.
const toolkitPromise: Promise<Toolkit> = findToolkit(launchEnv);
// start() handles a failure once the app is ready; this keeps a failure
// before then from counting as an unhandled rejection.
toolkitPromise.catch(() => {});

// On Linux, Chromium's network process creates an NSS certificate store in
// $XDG_DATA_HOME/pki. Point the app's own XDG data folder inside its app
// folder so that store lands there; bunki-core and anything it starts keep
// the one the toolkit finder built from launchEnv.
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

/** What the tool-check page gets: the results without the environment, which can hold tokens. */
function toReport(toolkit: Toolkit): ToolCheckReport {
  return { shellRead: toolkit.shellRead, shell: toolkit.shell, tools: toolkit.tools };
}

async function start(): Promise<void> {
  await app.whenReady();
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
  try {
    core = await startCore({ binary: coreBinary(), env: toolkit.env });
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
