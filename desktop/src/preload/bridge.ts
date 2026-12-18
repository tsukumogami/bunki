// The sandboxed preload of the windows showing bunki-core's page
// (window.ts). It exposes the bridge through contextBridge and nothing
// else: never ipcRenderer. A window that shows the app's own stopped-core
// page keeps its preload, so the bridge is exposed only on a page served
// over http:, as bunki-core's is; the app's own pages load from files.
import { contextBridge, ipcRenderer } from "electron";
import { BRIDGE_NAME } from "../shared/channels.ts";
import { makeBridge } from "./api.ts";

// The preload is built without the DOM's types; location is the page's.
const page = globalThis as { location?: { protocol?: string } };
if (page.location?.protocol === "http:") {
  contextBridge.exposeInMainWorld(BRIDGE_NAME, makeBridge(ipcRenderer));
}
