// The app's one window, in a sandboxed renderer that has no Node access and
// no preload script, with no address bar. It shows bunki-core's page, or the
// tool-check page the app ships when a tool is missing or too old.
import { join } from "node:path";
import { BrowserWindow } from "electron";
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
