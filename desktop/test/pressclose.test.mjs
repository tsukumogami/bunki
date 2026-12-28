// Tests of the installed-app test's own Alt+F4 (pressclose.mjs), on a stand-in
// window: nothing opens here.
import { test } from "node:test";
import assert from "node:assert/strict";
import { CLOSE_MS, pressUntilClosed } from "./pressclose.mjs";

/**
 * A window whose page hears the first `lost` keys, which do nothing; the next
 * one closes it, after ms. activeFor(n) says whether it's the active one once
 * n keys were pressed. Time is counted, not waited for.
 */
function standIn({ lost = 0, after = 0, activeFor = () => true }) {
  let now = 0;
  let closesAt = Infinity;
  const win = {
    presses: 0,
    closed: () => now >= closesAt,
    active: () => !win.closed() && activeFor(win.presses),
    press: () => {
      win.presses += 1;
      if (win.presses === lost + 1) {
        closesAt = now + after;
      }
    },
    heard: async () => Math.min(win.presses, lost),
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
  const win = standIn({ after: 300 });
  assert.equal(await pressUntilClosed(win), 1);
  assert.equal(win.presses, 1);
});

test("an Alt+F4 lost to the page is pressed again", async () => {
  const win = standIn({ lost: 1 });
  assert.equal(await pressUntilClosed(win), 2);
  assert.equal(win.presses, 2);
});

test("a window that ignores an Alt+F4 its page never heard fails after that one", async () => {
  const win = standIn({ after: Infinity });
  await assert.rejects(pressUntilClosed(win), /still open 2000 ms after Alt\+F4 number 1, and its page never heard that key/);
  assert.equal(win.presses, 1);
});

test("a window that closes too late fails", async () => {
  const win = standIn({ after: CLOSE_MS + 500 });
  await assert.rejects(pressUntilClosed(win), /number 1, and its page never heard that key/);
  assert.equal(win.presses, 1);
});

test("a window that ignores the Alt+F4 after a lost one fails", async () => {
  const win = standIn({ lost: 1, after: Infinity });
  await assert.rejects(pressUntilClosed(win), /number 2, and its page never heard that key/);
  assert.equal(win.presses, 2);
});

test("a window whose page can't say what it heard fails after that Alt+F4", async () => {
  for (const [heard, why] of [
    [() => new Promise(() => {}), /number 1, and its page didn't say whether it heard that key: no answer within 20 ms/],
    [async () => { throw new Error("the page is closed"); }, /didn't say whether it heard that key: the page is closed/],
    [async () => undefined, /its page never heard that key/],
  ]) {
    const win = { ...standIn({ after: Infinity }), heard, ms: 20 };
    let presses = 0;
    await assert.rejects(pressUntilClosed({ ...win, press: () => { presses += 1; } }), why);
    assert.equal(presses, 1);
  }
});

test("a window that loses every Alt+F4 fails after a fixed number of them", async () => {
  const win = standIn({ lost: Infinity });
  await assert.rejects(pressUntilClosed(win), /Alt\+F4 didn't close the window, pressed 3 times/);
  assert.equal(win.presses, 3);
});

test("no Alt+F4 is pressed while another window is the active one", async () => {
  const win = standIn({ activeFor: () => false });
  await assert.rejects(pressUntilClosed(win), /isn't the active one, after 0 Alt\+F4/);
  assert.equal(win.presses, 0);
});

test("no second Alt+F4 is pressed once another window is the active one", async () => {
  const win = standIn({ lost: 1, activeFor: (n) => n === 0 });
  await assert.rejects(pressUntilClosed(win), /isn't the active one, after 1 Alt\+F4/);
  assert.equal(win.presses, 1);
});
