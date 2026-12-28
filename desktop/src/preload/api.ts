// The bridge the preload exposes to bunki-core's page, built from the
// renderer's IPC without importing electron, so `npm test` checks its shape
// under plain Node. It exposes seven functions and never the IPC itself: the
// page sends its batches and listings, hears a selection and the line
// about notifications, asks for the latter once as it mounts, asks for a
// new setup check, and asks whether gh is signed in to GitHub. The tool-check
// page's bridge, recheck alone, is here too. A listener is handed only what it
// expects (a string for each), never the IPC event.
import { ASK_NOTIFY_LINE, GITHUB_SIGN_IN, LISTED, NOTIFY_LINE, OBSERVE, RECHECK, SELECT, SETUP_RECHECK } from "../shared/channels.ts";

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
  /** What to say about notifications: one word of NotifyLine (shared/permission.ts). */
  notifyLine(): Promise<unknown>;
  onNotifyLine(fn: (line: string) => void): () => void;
  /**
   * Checks the setup again. Resolves once bunki-core has been sent the
   * result; the page then reads it from bunki-core. It rejects when the main
   * process refuses the asker.
   */
  recheck(): Promise<void>;
  /**
   * Whether gh is signed in to GitHub: one word of GithubSignIn
   * (main/setup.ts). It rejects when the main process refuses the asker.
   */
  githubSignIn(): Promise<unknown>;
}

/** What the tool-check page gets, and nothing else. */
export interface SetupBridge {
  /** Checks the setup again and resolves with the new ToolCheckReport. */
  recheck(): Promise<unknown>;
}

/** The invoke calls pass the channel alone, so an argument from the page goes nowhere. */
export function makeSetupBridge(ipc: Pick<BridgeIpc, "invoke">): SetupBridge {
  return { recheck: () => ipc.invoke(SETUP_RECHECK) };
}

// hears hands fn each string that comes on a channel, until it's stopped.
function hears(ipc: BridgeIpc, channel: string, fn: (value: string) => void): () => void {
  const listener = (_event: unknown, value: unknown) => {
    if (typeof value === "string") {
      fn(value);
    }
  };
  ipc.on(channel, listener);
  return () => {
    ipc.removeListener(channel, listener);
  };
}

export function makeBridge(ipc: BridgeIpc): Bridge {
  return {
    observe: (batch) => ipc.send(OBSERVE, batch),
    listed: (ids) => ipc.send(LISTED, ids),
    onSelect: (fn) => hears(ipc, SELECT, fn),
    notifyLine: () => ipc.invoke(ASK_NOTIFY_LINE),
    onNotifyLine: (fn) => hears(ipc, NOTIFY_LINE, fn),
    recheck: async () => {
      await ipc.invoke(RECHECK);
    },
    githubSignIn: () => ipc.invoke(GITHUB_SIGN_IN),
  };
}
