// The app's windows, each in a sandboxed renderer that has no Node access,
// with no address bar and no system title bar. Each shows bunki-core's page
// on one workspace, the tool-check page the app ships when a tool is missing
// or too old, or the stopped-core page when bunki-core can't start or stops,
// or a quit waits for niwa.
// A window opened on bunki-core's page has a preload script, the sandboxed
// bridge in preload/bridge.ts, and it keeps its pace without the focus
// (backgroundThrottling off), so its wait reads still come every 5 seconds
// while another app is in front. The tool-check window has a preload of its
// own, preload/setup.ts, whose one function asks for a new check. A window
// opened on the stopped-core page has none.
//
// Page content can't take a window anywhere but bunki-core's origin:
// navigations elsewhere are cancelled and an outside http: or https: link
// goes to the default browser instead. Every window the page asks for is
// refused; one asked for at bunki-core's exact origin and root path is
// handed to the main process, which opens a window of its own, built and
// locked as this one is (openOwn). The bundled pages are loaded only by the
// main process, whose loadFile doesn't pass through the navigation events.
//
// The app has no developer tools or reload in its menus: on Linux it has no
// menu at all, and on macOS only the app, Edit and Window menus.
import { spawn } from "node:child_process";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { BrowserWindow, Menu, shell, type WebContents } from "electron";
import type { CoreStoppedReport } from "../shared/corestopped.ts";
import type { ToolCheckReport } from "../shared/toolcheck.ts";
import { titleBarOverlay, TRAFFIC_LIGHTS } from "../shared/titlebar.ts";
import { MIN_SIZE, type Opening } from "../shared/windows.ts";
import { browserAddress, browserEnv, ownWindowAddress, staysInWindow } from "./navigation.ts";

/** The environment the app was started with, before it changed its own; see setLaunchEnv. */
let launchEnv: NodeJS.ProcessEnv = process.env;

/**
 * Records the environment the app was started with. On Linux the default
 * browser gets the user's own XDG_DATA_HOME and XDG_CACHE_HOME from it, not
 * the folders the app set for itself.
 */
export function setLaunchEnv(env: NodeJS.ProcessEnv): void {
  launchEnv = env;
}

/**
 * Hands address to the default browser when it's an outside http: or https:
 * address. On Linux the app runs xdg-open itself, detached, since
 * shell.openExternal would pass on the app's own XDG folders and a browser
 * it started would keep its files there. macOS opens it through the system.
 */
function openOutside(address: string, coreOrigin: string | null): void {
  const target = browserAddress(address, coreOrigin);
  if (target === null) {
    return;
  }
  if (process.platform !== "linux") {
    void shell.openExternal(target);
    return;
  }
  const child = spawn("xdg-open", [target], {
    env: browserEnv(process.env, launchEnv),
    detached: true,
    stdio: "ignore",
  });
  // A missing xdg-open opens nothing; it mustn't take the app down.
  child.on("error", () => {});
  child.unref();
}

/**
 * Replaces Electron's default menu, which has Reload, Force Reload and
 * Toggle Developer Tools. Linux gets no menu; macOS gets the app menu, Edit
 * (so copy and paste keep their shortcuts) and Window. Call it once the app
 * is ready, before any window opens.
 */
export function setAppMenu(): void {
  if (process.platform !== "darwin") {
    Menu.setApplicationMenu(null);
    return;
  }
  Menu.setApplicationMenu(Menu.buildFromTemplate([{ role: "appMenu" }, { role: "editMenu" }, { role: "windowMenu" }]));
}

/**
 * Keeps contents on coreOrigin (or, with none, where the main process put
 * it). A main-frame link elsewhere is cancelled and, when it's http: or
 * https:, opened in the default browser; a sub-frame navigation or a
 * redirect elsewhere is only cancelled. Every new-window request is denied,
 * its address handed to the browser by the same rule.
 */
function lockNavigation(contents: WebContents, coreOrigin: string | null, openOwn: OpenOwn | null): void {
  contents.on("will-navigate", (event) => {
    if (!staysInWindow(event.url, coreOrigin)) {
      event.preventDefault();
      openOutside(event.url, coreOrigin);
    }
  });
  // will-frame-navigate comes first for the main frame too; that case is
  // left to will-navigate, which also hands the address to the browser.
  contents.on("will-frame-navigate", (event) => {
    if (!event.isMainFrame && !staysInWindow(event.url, coreOrigin)) {
      event.preventDefault();
    }
  });
  contents.on("will-redirect", (event) => {
    if (!staysInWindow(event.url, coreOrigin)) {
      event.preventDefault();
    }
  });
  contents.setWindowOpenHandler(({ url }) => {
    const own = ownWindowAddress(url, coreOrigin);
    if (own !== null) {
      openOwn?.(own);
    } else {
      openOutside(url, coreOrigin);
    }
    return { action: "deny" };
  });
}

/**
 * Called with an address at bunki-core's own origin and root path that the
 * page asked a window for. The main process opens its own window there, or
 * brings forward the one already on that workspace.
 */
export type OpenOwn = (address: string) => void;

/** Whether the system draws in dark mode, which the top bar's colours follow. */
let darkMode = false;

/**
 * Sets the window controls' colours for the system's light or dark mode, on
 * every window. macOS draws its own traffic lights and takes no colours.
 */
export function followTheme(dark: boolean): void {
  darkMode = dark;
  if (process.platform === "darwin") {
    return;
  }
  for (const win of BrowserWindow.getAllWindows()) {
    win.setTitleBarOverlay(titleBarOverlay(dark));
  }
}

/** Which preload a window gets: bunki-core's page's, the tool-check page's, or none. */
type Preload = "core" | "tool-check" | "none";

/** A window's size, and where it opens; without x and y the system places it. */
type Bounds = Pick<Opening, "width" | "height" | "x" | "y">;

function newWindow({ width, height, x, y }: Bounds, coreOrigin: string | null, openOwn: OpenOwn | null, preload: Preload): BrowserWindow {
  const win = new BrowserWindow({
    title: "bunki",
    width,
    height,
    ...(x === undefined || y === undefined ? {} : { x, y }),
    minWidth: MIN_SIZE.width,
    minHeight: MIN_SIZE.height,
    autoHideMenuBar: true,
    // No system title bar: the page's top bar drags the window and
    // maximizes it on a double-click. Linux draws the desktop's window
    // controls over the top bar's right end, in its colours; macOS insets
    // the traffic lights at its left end.
    titleBarStyle: "hidden",
    ...(process.platform === "darwin"
      ? { titleBarOverlay: true, trafficLightPosition: TRAFFIC_LIGHTS }
      : { titleBarOverlay: titleBarOverlay(darkMode) }),
    webPreferences: {
      sandbox: true,
      contextIsolation: true,
      nodeIntegration: false,
      webviewTag: false,
      // Both preloads are bundled into dist/ beside main.js.
      ...(preload === "core" ? { preload: join(__dirname, "preload.js"), backgroundThrottling: false } : {}),
      ...(preload === "tool-check" ? { preload: join(__dirname, "setup-preload.js") } : {}),
    },
  });
  // The page sets its own title; keep the window named after the app.
  win.on("page-title-updated", (event) => event.preventDefault());
  lockNavigation(win.webContents, coreOrigin, openOwn);
  return win;
}

/**
 * Opens a window on address, bunki-core's page: the address bunki-core
 * printed, exactly as printed but for the workspace in its query, or an
 * address the page asked for at its own origin. onWorkspace hears each
 * main-frame address the window shows at bunki-core's origin, with whether
 * the page changed it in place (as its chooser does) rather than loading it.
 * The window opens at opening's size and place and is then maximized when it
 * says so, so unmaximizing it gives that size back.
 */
export function openWindow(
  address: string,
  openOwn: OpenOwn,
  onAddress: (address: string, inPage: boolean) => void,
  opening: Opening,
): BrowserWindow {
  const win = newWindow(opening, new URL(address).origin, openOwn, "core");
  win.webContents.on("did-navigate", (_event, url) => onAddress(url, false));
  win.webContents.on("did-navigate-in-page", (_event, url, isMainFrame) => {
    if (isMainFrame) {
      onAddress(url, true);
    }
  });
  if (opening.maximized) {
    win.maximize();
  }
  void win.loadURL(address);
  return win;
}

// main.js is bundled into dist/, and the page is built into dist/pages/
// beside it, inside the app's asar archive when packaged.
const TOOL_CHECK_FILE = join(__dirname, "pages", "tool-check.html");

/** The tool-check page's address, without its query: the one address its "Check again" is answered at. */
export const TOOL_CHECK_ADDRESS = pathToFileURL(TOOL_CHECK_FILE).href;

/**
 * Shows which tools are missing or too old. The report travels as JSON in
 * the query string and the page sets it as text; a later one is the answer
 * to the page's "Check again". It holds no environment, which can carry
 * tokens.
 */
export function openToolCheckWindow(report: ToolCheckReport): BrowserWindow {
  const win = newWindow({ width: 900, height: 600 }, null, null, "tool-check");
  void win.loadFile(TOOL_CHECK_FILE, { query: { report: JSON.stringify(report) } });
  return win;
}

/**
 * Loads the stopped-core page into win: why bunki-core isn't running, or what
 * a quit is waiting for, its exit status and the last line of its error
 * output. Like the tool-check page, the report travels as JSON in the query
 * string and is set as text.
 */
export function showCoreStopped(win: BrowserWindow, report: CoreStoppedReport): void {
  void win.loadFile(join(__dirname, "pages", "core-stopped.html"), { query: { report: JSON.stringify(report) } });
}

/** Opens a window on the stopped-core page, for a bunki-core that never started or one a quit is waiting for. */
export function openCoreStoppedWindow(report: CoreStoppedReport): BrowserWindow {
  const win = newWindow({ width: 900, height: 600 }, null, null, "none");
  showCoreStopped(win, report);
  return win;
}

/** Brings win forward: shown, restored if minimized, and focused. */
export function bringForward(win: BrowserWindow): void {
  if (win.isMinimized()) {
    win.restore();
  }
  win.show();
  win.focus();
}
