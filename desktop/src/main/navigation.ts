// What the window does with an address page content tries to go to. The
// window stays on bunki-core's origin: a navigation anywhere else is
// refused, and only an http: or https: address is handed to the default
// browser, so a file: or custom-scheme link does nothing.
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
