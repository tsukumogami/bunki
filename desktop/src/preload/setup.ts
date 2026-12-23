// The sandboxed preload of the tool-check window (window.ts). It exposes one
// function, recheck, which asks the main process for a new setup check and
// resolves with its report. It's a preload of its own so that this page never
// carries the functions bunki-core's page has, and it exposes nothing on any
// page but the app's own tool-check file.
import { contextBridge, ipcRenderer } from "electron";
import { BRIDGE_NAME } from "../shared/channels.ts";
import { makeSetupBridge } from "./api.ts";

// The preload is built without the DOM's types; location is the page's.
const page = globalThis as { location?: { protocol?: string; pathname?: string } };
if (page.location?.protocol === "file:" && page.location.pathname?.endsWith("/pages/tool-check.html") === true) {
  contextBridge.exposeInMainWorld(BRIDGE_NAME, makeSetupBridge(ipcRenderer));
}
