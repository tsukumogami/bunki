// Closing a window with Alt+F4, for the installed app's test. The first key
// press on an X server now and then goes past openbox to the page, which does
// nothing with it, so the key is pressed again while the window stays open, a
// fixed number of times.

/**
 * How often Alt+F4 is pressed before the window counts as one that stays open.
 * In all 11 failures measured for #506 a second press closed the window; the
 * third is a spare.
 */
export const PRESSES = 3;

/** How long the window gets to close after each press. */
export const CLOSE_MS = 2_000;

/**
 * Presses Alt+F4 until the window has closed and returns how many presses it
 * took; throws when the window is still open after the last one. The key goes
 * to whichever window is active, so each press needs the window under test to
 * be open and active right before it, to keep a press from another window.
 *
 * closed() says whether the window has closed, active() whether it's the
 * active one, press() presses the key once, and waitFor(check, ms) waits until
 * check() is true and returns whether it was.
 */
export async function pressUntilClosed({ closed, active, press, waitFor }) {
  for (let n = 1; n <= PRESSES; n++) {
    if (!active()) {
      // The window may have closed since the last look; if not, the key would
      // go elsewhere.
      if (await waitFor(closed, CLOSE_MS)) {
        return n - 1;
      }
      throw new Error("the window under test is open but not the active one, so Alt+F4 wasn't pressed");
    }
    press();
    if (await waitFor(closed, CLOSE_MS)) {
      return n;
    }
  }
  throw new Error(`Alt+F4 didn't close the window, pressed ${PRESSES} times`);
}
