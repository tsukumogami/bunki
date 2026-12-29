// What the window shows of a conversation's pane at each width, and what a press
// on its button in the title bar changes.
import assert from "node:assert/strict";
import { test } from "node:test";
import { LIST, MAIN_LEAST, frameOf, type FrameChoice } from "../src/frameShape";
import { PANE, USUAL_PANE, paneOf, pressPane, type Covering, type PaneChoice } from "../src/paneShape";

type Choice = FrameChoice & PaneChoice;
const usual: Choice = { folded: false, width: LIST.usual, ...USUAL_PANE };
const barred: Choice = { ...usual, folded: true };
const COVERINGS: Covering[] = ["none", "opened", "enlarged"];

const pane = (width: number, choice: Choice = usual, covering: Covering = "none") => {
  const { shown, width: wide } = paneOf(width, Object.freeze({ ...choice }), covering);
  return shown === "beside" ? wide : shown;
};

test("at first the pane is open and 352 wide", () => {
  assert.deepEqual(USUAL_PANE, { paneOpen: true, paneWidth: 352 });
  assert.equal(pane(1280), 352);
});

test("the pane narrows to 320, then folds, and only then the list does", () => {
  assert.equal(pane(1056), 352);
  assert.equal(pane(1055), 351);
  assert.equal(pane(1024), 320);
  assert.equal(pane(1023), "folded");
  assert.equal(frameOf(1023, usual, false).left, "list");
  assert.equal(frameOf(712, usual, false).left, "list");
  assert.equal(frameOf(711, usual, false).left, "bar");
});

test("beside a list the person folded the pane has the bar's room more", () => {
  assert.equal(pane(832, barred), 352);
  assert.equal(pane(831, barred), 351);
  assert.equal(pane(800, barred), 320);
  assert.equal(pane(799, barred), "folded");
});

test("a list that folds for lack of room leaves the pane folded", () => {
  for (let width = 480; width < 712; width++) {
    assert.equal(pane(width), "folded", String(width));
  }
});

test("at every width the conversation keeps 400, the choice stays as it was, and the same width shows the same again", () => {
  for (let width = 480; width <= 1700; width++) {
    for (const folded of [false, true]) {
      for (const list of [LIST.min, LIST.usual, LIST.max]) {
        for (const wide of [320, 352, 700]) {
          const mine = Object.freeze({ folded, width: list, paneOpen: true, paneWidth: wide });
          const frame = frameOf(width, mine, false);
          const p = paneOf(width, mine, "none");
          if (p.shown === "beside") {
            assert.ok(p.width >= PANE.least && p.width <= wide, `${width} ${list} ${wide}`);
            assert.ok(width - frame.column - p.width >= MAIN_LEAST, `${width} ${list} ${wide}`);
            assert.equal(frame.left, folded ? "bar" : "list", "the list hasn't given way before the pane");
          } else {
            assert.equal(p.shown, "folded");
          }
        }
      }
    }
  }
});

test("a pane the person folded stays folded at every width", () => {
  for (const width of [480, 900, 1280, 2000]) {
    assert.equal(pane(width, { ...usual, paneOpen: false }), "folded");
    assert.equal(pane(width, { ...usual, paneOpen: false }, "opened"), "folded");
  }
});

test("a width out of bounds is brought to the nearest that's allowed, and one that's no number to the usual", () => {
  assert.equal(pane(1600, { ...usual, paneWidth: 12 }), 320);
  assert.equal(pane(1600, { ...usual, paneWidth: 4000 }), 1600 - LIST.usual - MAIN_LEAST);
  assert.equal(pane(1600, { ...usual, paneWidth: Number.NaN }), 352);
  assert.equal(pane(1600, { ...usual, paneWidth: 360.4 }), 360);
});

test("opened without room the pane covers the conversation, and is beside it once there's room", () => {
  assert.equal(pane(900, usual, "opened"), "over");
  assert.equal(pane(480, usual, "opened"), "over");
  assert.equal(pane(1280, usual, "opened"), 352);
});

test("an enlarged pane covers the conversation at every width", () => {
  for (const width of [480, 900, 1280, 2000]) {
    assert.equal(pane(width, usual, "enlarged"), "over");
  }
});

test("the title bar's button opens and folds the pane, and going back from one that had no room keeps it open", () => {
  const shut = { ...usual, paneOpen: false };
  assert.deepEqual(pressPane(1280, usual, "none"), { paneOpen: false, covering: "none" });
  assert.deepEqual(pressPane(1280, shut, "none"), { paneOpen: true, covering: "none" });
  assert.deepEqual(pressPane(900, usual, "none"), { paneOpen: true, covering: "opened" }, "open, but with no room till now");
  assert.deepEqual(pressPane(900, shut, "none"), { paneOpen: true, covering: "opened" });
  assert.deepEqual(pressPane(900, usual, "opened"), { paneOpen: true, covering: "none" });
  assert.deepEqual(pressPane(1280, usual, "enlarged"), { paneOpen: false, covering: "none" });
  assert.deepEqual(pressPane(900, usual, "enlarged"), { paneOpen: false, covering: "none" });
});

test("a press on the title bar's button always changes what's shown", () => {
  for (const width of [480, 720, 900, 1280]) {
    for (const folded of [false, true]) {
      for (const paneOpen of [false, true]) {
        for (const covering of COVERINGS) {
          const mine = { ...usual, folded, paneOpen };
          const next = pressPane(width, mine, covering);
          const was = paneOf(width, mine, covering).shown === "folded";
          assert.equal(paneOf(width, { ...mine, paneOpen: next.paneOpen }, next.covering).shown === "folded", !was, `${width} ${folded} ${paneOpen} ${covering}`);
        }
      }
    }
  }
});
