// The bridge the preload exposes to bunki-core's page, built from the
// renderer's IPC without importing electron, so `npm test` checks its shape
// under plain Node. It exposes five functions and never the IPC itself: the
// page sends its batches and listings, hears a selection and whether
// notifications are off, and asks the latter once as it mounts. A listener
// is handed only what it expects (a string for a selection, nothing for
// off), never the IPC event.
import { ASK_OFF, LISTED, OBSERVE, OFF, SELECT } from "../shared/channels.ts";

/** The part of ipcRenderer the bridge uses. */
export interface BridgeIpc {
  send(channel: string, value: unknown): void;
  invoke(channel: string): Promise<unknown>;
  on(channel: string, listener: (event: unknown, ...args: unknown[]) => void): unknown;
  removeListener(channel: string, listener: (event: unknown, ...args: unknown[]) => void): unknown;
}

export interface Bridge {
  observe(batch: unknown): void;
  listed(ids: unknown): void;
  onSelect(fn: (id: string) => void): () => void;
  notificationsOff(): Promise<boolean>;
  onNotificationsOff(fn: () => void): () => void;
}

export function makeBridge(ipc: BridgeIpc): Bridge {
  return {
    observe: (batch) => ipc.send(OBSERVE, batch),
    listed: (ids) => ipc.send(LISTED, ids),
    onSelect: (fn) => {
      const listener = (_event: unknown, id: unknown) => {
        if (typeof id === "string") {
          fn(id);
        }
      };
      ipc.on(SELECT, listener);
      return () => {
        ipc.removeListener(SELECT, listener);
      };
    },
    notificationsOff: async () => (await ipc.invoke(ASK_OFF)) === true,
    onNotificationsOff: (fn) => {
      const listener = () => fn();
      ipc.on(OFF, listener);
      return () => {
        ipc.removeListener(OFF, listener);
      };
    },
  };
}
