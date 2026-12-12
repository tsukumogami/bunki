// The app's one window: bunki-core's page, with no address bar, in a
// sandboxed renderer that has no Node access and no preload script.
import { BrowserWindow } from "electron";

export function openWindow(url: string): BrowserWindow {
  const win = new BrowserWindow({
    title: "bunki",
    width: 1200,
    height: 800,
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
  void win.loadURL(url);
  return win;
}
