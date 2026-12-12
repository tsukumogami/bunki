// The app's one window, in a sandboxed renderer that has no Node access and
// no preload script, with no address bar. It shows bunki-core's page, the
// tool-check page the app ships when a tool is missing or too old, or the
// stopped-core page when bunki-core can't start or stops.
import { join } from "node:path";
import { BrowserWindow } from "electron";
import type { CoreStoppedReport } from "../shared/corestopped.ts";
import type { ToolCheckReport } from "../shared/toolcheck.ts";

function newWindow(width: number, height: number): BrowserWindow {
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
  return win;
}

export function openWindow(url: string): BrowserWindow {
  const win = newWindow(1200, 800);
  void win.loadURL(url);
  return win;
}

/**
 * Shows which tools are missing or too old. The report travels as JSON in
 * the query string and the page sets it as text. It holds no environment,
 * which can carry tokens.
 */
export function openToolCheckWindow(report: ToolCheckReport): BrowserWindow {
  const win = newWindow(900, 600);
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
  const win = newWindow(900, 600);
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
