// The app's one window, in a sandboxed renderer that has no Node access and
// no preload script, with no address bar. It shows bunki-core's page, the
// tool-check page the app ships when a tool is missing or too old, or the
// stopped-core page when bunki-core can't start or stops.
//
// Page content can't take the window anywhere but bunki-core's origin:
// navigations elsewhere are cancelled, no second window opens, and an
// outside http: or https: link goes to the default browser instead. The
// bundled pages are loaded only by the main process, whose loadFile doesn't
// pass through the navigation events.
import { join } from "node:path";
import { BrowserWindow, shell, type WebContents } from "electron";
import type { CoreStoppedReport } from "../shared/corestopped.ts";
import type { ToolCheckReport } from "../shared/toolcheck.ts";
import { browserAddress, staysInWindow } from "./navigation.ts";

/** Hands address to the default browser when it's an outside http: or https: address. */
function openOutside(address: string, coreOrigin: string | null): void {
  const target = browserAddress(address, coreOrigin);
  if (target !== null) {
    void shell.openExternal(target);
  }
}

/**
 * Keeps contents on coreOrigin (or, with none, where the main process put
 * it). A main-frame link elsewhere is cancelled and, when it's http: or
 * https:, opened in the default browser; a sub-frame navigation or a
 * redirect elsewhere is only cancelled. Every new-window request is denied,
 * its address handed to the browser by the same rule.
 */
function lockNavigation(contents: WebContents, coreOrigin: string | null): void {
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
    openOutside(url, coreOrigin);
    return { action: "deny" };
  });
}

function newWindow(width: number, height: number, coreOrigin: string | null): BrowserWindow {
  const win = new BrowserWindow({
    title: "bunki",
    width,
    height,
    autoHideMenuBar: true,
    webPreferences: {
      sandbox: true,
      contextIsolation: true,
      nodeIntegration: false,
      webviewTag: false,
    },
  });
  // The page sets its own title; keep the window named after the app.
  win.on("page-title-updated", (event) => event.preventDefault());
  lockNavigation(win.webContents, coreOrigin);
  return win;
}

/** Opens the window on url, the address bunki-core printed, exactly as printed. */
export function openWindow(url: string): BrowserWindow {
  const win = newWindow(1200, 800, new URL(url).origin);
  void win.loadURL(url);
  return win;
}

/**
 * Shows which tools are missing or too old. The report travels as JSON in
 * the query string and the page sets it as text. It holds no environment,
 * which can carry tokens.
 */
export function openToolCheckWindow(report: ToolCheckReport): BrowserWindow {
  const win = newWindow(900, 600, null);
  // main.js is bundled into dist/, and the page is built into dist/pages/
  // beside it, inside the app's asar archive when packaged.
  void win.loadFile(join(__dirname, "pages", "tool-check.html"), { query: { report: JSON.stringify(report) } });
  return win;
}

/**
 * Loads the stopped-core page into win: why bunki-core isn't running, its
 * exit status and the last line of its error output. Like the tool-check
 * page, the report travels as JSON in the query string and is set as text.
 */
export function showCoreStopped(win: BrowserWindow, report: CoreStoppedReport): void {
  void win.loadFile(join(__dirname, "pages", "core-stopped.html"), { query: { report: JSON.stringify(report) } });
}

/** Opens a window on the stopped-core page, for a bunki-core that never started. */
export function openCoreStoppedWindow(report: CoreStoppedReport): BrowserWindow {
  const win = newWindow(900, 600, null);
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
