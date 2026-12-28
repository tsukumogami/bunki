// Closing a window with Alt+F4, for the installed app's test. The first key
// press on an X server now and then goes past openbox to the page, which does
// nothing with it. Only such a lost key is pressed again: a window that stays
// open after a key its page never heard fails at once.
import { READ_MS, limited } from "./windowreport.mjs";

/**
 * How often Alt+F4 is pressed at most, when the page hears every one. In all 11
 * failures measured for #506 a second press closed the window; the third is a
 * spare.
 */
const PRESSES = 3;

/** How long the window gets to close after each press. */
export const CLOSE_MS = 2_000;

/**
 * Presses Alt+F4 until the window has closed and returns how many presses it
 * took; throws when the window stays open. The key goes to whichever window is
 * active, so each press needs the window under test to be the active one right
 * before it, to keep a press from another window.
 *
 * closed() says whether the window has closed, active() whether it's the
 * active one, press() presses the key once, heard() resolves to how many of
 * the presses the page has heard, and waitFor(check, ms) waits until check()
 * is true and returns whether it was. The page gets ms to answer heard().
 */
export async function pressUntilClosed({ closed, active, press, heard, waitFor, ms = READ_MS }) {
  for (let n = 1; n <= PRESSES; n++) {
    if (!active()) {
      throw new Error(`the window under test isn't the active one, after ${n - 1} Alt+F4`);
    }
    press();
    if (await waitFor(closed, CLOSE_MS)) {
      return n;
    }
    // Asked only now, so that a slow event isn't taken for a key the page
    // never heard.
    const open = `the window was still open ${CLOSE_MS} ms after Alt+F4 number ${n}`;
    let count;
    try {
      count = await limited(heard, ms);
    } catch (err) {
      throw new Error(`${open}, and its page didn't say whether it heard that key: ${err.message}`);
    }
    // No count, as from a page that has loaded again, isn't a lost key either.
    if (!(count >= n)) {
      throw new Error(`${open}, and its page never heard that key, so the key wasn't lost to the page`);
    }
  }
  throw new Error(`Alt+F4 didn't close the window, pressed ${PRESSES} times, and its page heard every one`);
}
