// What the window does with an address page content tries to go to. The
// window stays on bunki-core's origin: a navigation anywhere else is
// refused, and only an http: or https: address is handed to the default
// browser, so a file: or custom-scheme link does nothing. It also builds the
// environment that browser starts with.
//
// This module imports nothing from electron and uses only erasable
// TypeScript syntax, so `npm test` runs it under plain Node.

/** The origin of address, or null when it has none (file:, javascript:, data: and the like) or doesn't parse. */
export function originOf(address: string): string | null {
  let url: URL;
  try {
    url = new URL(address);
  } catch {
    return null;
  }
  if (url.protocol !== "http:" && url.protocol !== "https:") {
    return null;
  }
  return url.origin;
}

/**
 * Whether the window may go to address: only when it's on coreOrigin, with
 * any path, query or fragment. With no coreOrigin (the window shows a
 * bundled page and no bunki-core runs) page content may go nowhere.
 */
export function staysInWindow(address: string, coreOrigin: string | null): boolean {
  return coreOrigin !== null && originOf(address) === coreOrigin;
}

/**
 * The address of a window the page may have the main process open: one at
 * bunki-core's exact origin and root path, with nothing in its query but a
 * workspace (WORKSPACE_PARAM in shared/windows.ts) and no fragment, so a
 * page can't hand a new window a start code or another page. Anything else
 * gives null, and the window is refused as before. The address returned is
 * rebuilt from its parts, not passed through.
 */
export function ownWindowAddress(address: string, coreOrigin: string | null): string | null {
  if (coreOrigin === null || originOf(address) !== coreOrigin) {
    return null;
  }
  const url = new URL(address);
  if (url.pathname !== "/" || url.hash !== "" || url.username !== "" || url.password !== "") {
    return null;
  }
  const keys = [...url.searchParams.keys()];
  if (keys.some((k) => k !== "workspace") || keys.length > 1) {
    return null;
  }
  const own = new URL("/", coreOrigin);
  const root = url.searchParams.get("workspace");
  if (root !== null) {
    own.searchParams.set("workspace", root);
  }
  return own.toString();
}

/**
 * The address to hand to the default browser for a refused navigation or
 * new-window request, or null when nothing should open: an address on
 * bunki-core's own origin, or one that isn't http: or https:.
 */
export function browserAddress(address: string, coreOrigin: string | null): string | null {
  const origin = originOf(address);
  if (origin === null || origin === coreOrigin) {
    return null;
  }
  return new URL(address).href;
}

/**
 * The one permission the window grants: writing plain text to the
 * clipboard, which the hand-off notice's Copy does with the command that
 * attaches a terminal to a task's session.
 */
export const CLIPBOARD_WRITE = "clipboard-sanitized-write";

/**
 * Whether a page at requestingAddress gets permission: only
 * CLIPBOARD_WRITE, and only for bunki-core's own page. Every other
 * permission, clipboard reads among them, and any permission for another
 * origin or a bundled page, is denied.
 */
export function permissionGranted(permission: string, requestingAddress: string, coreOrigin: string | null): boolean {
  return permission === CLIPBOARD_WRITE && coreOrigin !== null && originOf(requestingAddress) === coreOrigin;
}

/**
 * The variables the app points at folders of its own on Linux, so that
 * Chromium's certificate store and the GPU driver's shader cache stay out of
 * the user's.
 */
export const APP_XDG_VARS = ["XDG_DATA_HOME", "XDG_CACHE_HOME"] as const;

/**
 * The environment the default browser is started with: current (the app's
 * environment now) with each of APP_XDG_VARS put back to its value in
 * launch (the environment the app was started with), or removed when launch
 * didn't set it. A browser that starts cold then keeps its files where the
 * user's other programs do, not in bunki's folder.
 */
export function browserEnv(current: NodeJS.ProcessEnv, launch: NodeJS.ProcessEnv): NodeJS.ProcessEnv {
  const env: NodeJS.ProcessEnv = { ...current };
  for (const name of APP_XDG_VARS) {
    const value = launch[name];
    if (value === undefined) {
      delete env[name];
    } else {
      env[name] = value;
    }
  }
  return env;
}
