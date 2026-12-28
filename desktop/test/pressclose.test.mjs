// Tests of the installed-app test's own Alt+F4 (pressclose.mjs), on a stand-in
// window: nothing opens here.
import { test } from "node:test";
import assert from "node:assert/strict";
import { CLOSE_MS, pressUntilClosed } from "./pressclose.mjs";

/**
 * A window that closes on press number closesOn, after ms; activeFor(n) says
 * whether it's the active one once n keys were pressed. Time is counted, not
 * waited for.
 */
function standIn({ closesOn, after = 0, activeFor = () => true }) {
  let now = 0;
  let closesAt = Infinity;
  const win = {
    presses: 0,
    closed: () => now >= closesAt,
    active: () => !win.closed() && activeFor(win.presses),
    press: () => {
      win.presses += 1;
      if (win.presses === closesOn) {
        closesAt = now + after;
      }
    },
    waitFor: async (check, ms) => {
      const deadline = now + ms;
      while (!check() && now < deadline) {
        now += 100;
      }
      return check();
    },
  };
  return win;
}

test("one Alt+F4 closes the window and no other is pressed", async () => {
  const win = standIn({ closesOn: 1, after: 300 });
  assert.equal(await pressUntilClosed(win), 1);
  assert.equal(win.presses, 1);
});

test("a lost Alt+F4 is pressed again", async () => {
  const win = standIn({ closesOn: 2 });
  assert.equal(await pressUntilClosed(win), 2);
  assert.equal(win.presses, 2);
});

test("a window that stays open fails after a fixed number of Alt+F4s", async () => {
  const win = standIn({ closesOn: Infinity });
  await assert.rejects(pressUntilClosed(win), /Alt\+F4 didn't close the window, pressed 3 times/);
  assert.equal(win.presses, 3);
});

test("no Alt+F4 is pressed while another window is the active one", async () => {
  const win = standIn({ closesOn: 1, activeFor: () => false });
  await assert.rejects(pressUntilClosed(win), /not the active one, after 0 Alt\+F4/);
  assert.equal(win.presses, 0);
});

test("no second Alt+F4 is pressed once another window is the active one", async () => {
  const win = standIn({ closesOn: Infinity, activeFor: (n) => n === 0 });
  await assert.rejects(pressUntilClosed(win), /not the active one, after 1 Alt\+F4/);
  assert.equal(win.presses, 1);
});

test("a window that closes late, once it has lost its place as the active one, gets no second Alt+F4", async () => {
  const win = standIn({ closesOn: 1, after: CLOSE_MS + 500, activeFor: (n) => n === 0 });
  assert.equal(await pressUntilClosed(win), 1);
  assert.equal(win.presses, 1);
});
