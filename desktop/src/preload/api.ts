// The bridge the preload exposes to bunki-core's page, built from the
// renderer's IPC without importing electron, so `npm test` checks its shape
// under plain Node. It exposes seven functions and never the IPC itself: the
// page sends its batches and listings, hears a selection and whether
// notifications are off, asks the latter once as it mounts, asks for a
// new setup check, and asks whether gh is signed in to GitHub. The tool-check
// page's bridge, recheck alone, is here too. A listener is handed only what it
// expects (a string for a selection, nothing for off), never the IPC event.
import { ASK_OFF, GITHUB_SIGN_IN, LISTED, OBSERVE, OFF, RECHECK, SELECT, SETUP_RECHECK } from "../shared/channels.ts";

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
    recheck: async () => {
      await ipc.invoke(RECHECK);
    },
    githubSignIn: () => ipc.invoke(GITHUB_SIGN_IN),
  };
}
