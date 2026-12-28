// Loads bunki's native part for macOS (native/mac-notify.m), which reads
// whether macOS shows bunki's notifications and asks for the permission. It
// has to run inside bunki's own process: macOS doesn't answer another program
// for bunki. When it can't be loaded bunki works without it, and the window
// says it can't tell.
import type { MacNotify, Reading } from "../shared/permission.ts";

const READINGS: readonly unknown[] = ["not_asked", "refused", "allowed", "unknown"] satisfies Reading[];

type Call = (fn: (word: unknown) => void) => void;

/** The native part at path, or null when it isn't there, doesn't load or isn't the two functions. */
export function loadMacNotify(path: string): MacNotify | null {
  const mod: { exports: Record<string, unknown> } = { exports: {} };
  try {
    process.dlopen(mod, path);
  } catch {
    return null;
  }
  return macNotify(mod.exports);
}

/** The part's two functions with what they answer checked, or null when they aren't there. */
export function macNotify(native: Record<string, unknown>): MacNotify | null {
  const { read, ask } = native;
  if (typeof read !== "function" || typeof ask !== "function") {
    return null;
  }
  return {
    read: (fn) => call(read as Call, (word) => fn(READINGS.includes(word) ? (word as Reading) : "unknown")),
    ask: (fn) => call(ask as Call, (word) => fn(word === "allowed")),
  };
}

// call makes one native call. One that throws answers at once, with nothing.
function call(native: Call, fn: (word: unknown) => void): void {
  try {
    native(fn);
  } catch {
    fn(undefined);
  }
}
