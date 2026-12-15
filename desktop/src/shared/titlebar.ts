// The window has no system title bar: the page's top bar takes its place,
// and on Linux the window controls (minimize, maximize, close, as the
// desktop lays them out) are drawn over the top bar's right end by
// Chromium's window controls overlay, in the top bar's colours. macOS puts
// its traffic lights over the top bar's left end. Written without electron
// so `npm test` checks the colours against the page's tokens.

/** The top bar's height in CSS pixels: `.layout`'s first row in ui/src/styles.css. */
export const TOP_BAR_HEIGHT = 44;

/** The top bar's background (`--rail`) and ink (`--rail-ink`) in each mode, from ui/src/tokens.css. */
export const TOP_BAR_COLOURS = {
  light: { color: "#17274D", symbolColor: "#EEF1F8" },
  dark: { color: "#101831", symbolColor: "#EEF1F8" },
} as const;

/** The overlay for the system's light or dark mode. */
export function titleBarOverlay(dark: boolean): { color: string; symbolColor: string; height: number } {
  return { ...(dark ? TOP_BAR_COLOURS.dark : TOP_BAR_COLOURS.light), height: TOP_BAR_HEIGHT };
}

/** Where macOS puts the traffic lights: inset in the top bar, centred on its height. */
export const TRAFFIC_LIGHTS = { x: 16, y: 15 } as const;
