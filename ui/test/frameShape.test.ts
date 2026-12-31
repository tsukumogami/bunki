import assert from "node:assert/strict";
import { test } from "node:test";
import { BAR, FRAME_KEY, GUTTER, MAIN_LEAST, ROOTS_KEPT, USUAL, frameOf, readFrame, writeFrame, type FrameChoice } from "../src/frameShape";

const open = (width: number): FrameChoice => ({ folded: false, width });
const folded = (width: number): FrameChoice => ({ folded: true, width });

// The width from which the list fits, for the narrowest, the usual and the
// widest list.
const FITS: [number, number][] = [
  [288, 696],
  [304, 712],
  [400, 808],
];

for (const [list, fits] of FITS) {
  test(`a list ${list} wide folds when the main area would be 399 wide, is open at 400, and is back when there's room`, () => {
    assert.deepEqual(frameOf(fits - 1, open(list), false), { left: "bar", column: BAR, list, room: false });
    assert.deepEqual(frameOf(fits, open(list), false), { left: "list", column: list, list, room: true });
    assert.equal(fits - GUTTER - list, MAIN_LEAST);
  });
}

test("at every width the main area keeps its room, a folded list stays folded, and no width changes the choice", () => {
  for (let width = 480; width <= 1600; width++) {
    for (const [list, fits] of FITS) {
      for (const over of [false, true]) {
        const mine = Object.freeze(open(list));
        const frame = frameOf(width, mine, over);
        assert.equal(frame.left, width >= fits ? "list" : over ? "over" : "bar", `${width} ${list} ${over}`);
        if (frame.left === "list") {
          assert.ok(width - GUTTER - frame.column >= MAIN_LEAST, `${width} ${list}`);
        } else {
          assert.equal(frame.column, BAR);
        }
        const shut = frameOf(width, Object.freeze(folded(list)), over);
        assert.equal(shut.left, width < fits && over ? "over" : "bar", `folded ${width} ${list} ${over}`);
      }
    }
  }
});

test("a width out of bounds is brought to the nearest that's allowed, and one that's no number to the usual", () => {
  assert.equal(frameOf(1600, open(12), false).column, 240);
  assert.equal(frameOf(1600, open(4000), false).column, 400);
  assert.equal(frameOf(1600, open(303.6), false).column, 304);
  assert.equal(frameOf(1600, open(Number.NaN), false).column, 304);
});

// store is a storage that holds one item.
function store(first?: string) {
  let item = first ?? null;
  return {
    getItem: (key: string) => (key === FRAME_KEY ? item : null),
    setItem: (_key: string, value: string) => {
      item = value;
    },
    doc: () => JSON.parse(item ?? "null") as { v: number; roots: Record<string, Record<string, unknown>> },
  };
}

test("each workspace gets its own fold and width back, and one never seen the usual", () => {
  const storage = store();
  writeFrame(storage, "/a", { folded: true, width: 290 });
  writeFrame(storage, "/b", { folded: false, width: 390 });
  assert.deepEqual(readFrame(storage, "/a"), { folded: true, width: 290 });
  assert.deepEqual(readFrame(storage, "/b"), { folded: false, width: 390 });
  assert.deepEqual(readFrame(storage, "/c"), USUAL);
});

test("a stored value that doesn't read gives the usual choice, and the next write puts it right", () => {
  for (const item of ["", "{", "null", "7", "[]", '{"v":2,"roots":{"/a":{"folded":true,"width":290}}}', '{"v":1}', '{"v":1,"roots":[]}', '{"v":1,"roots":{"/a":null}}', '{"v":1,"roots":{"/a":{"folded":"yes","width":"290"}}}']) {
    const storage = store(item);
    assert.deepEqual(readFrame(storage, "/a"), USUAL, item);
    writeFrame(storage, "/a", { folded: true, width: 290 });
    assert.deepEqual(readFrame(storage, "/a"), { folded: true, width: 290 }, item);
  }
  assert.deepEqual(readFrame(store('{"v":1,"roots":{"/a":{"folded":true,"width":9000}}}'), "/a"), { folded: true, width: 400 });
});

test("fields this version doesn't know are skipped when read and still there after a write", () => {
  const storage = store('{"v":1,"later":[1],"roots":{"/a":{"folded":true,"width":290,"pane":"open"},"/b":{"pane":"shut"}}}');
  assert.deepEqual(readFrame(storage, "/a"), { folded: true, width: 290 });
  writeFrame(storage, "/a", { folded: false, width: 300 });
  assert.deepEqual(storage.doc(), { v: 1, later: [1], roots: { "/b": { pane: "shut" }, "/a": { folded: false, width: 300, pane: "open" } } });
});

test("the twenty workspaces used last are kept, and one used again counts as used last", () => {
  const storage = store();
  for (let i = 0; i < ROOTS_KEPT; i++) {
    writeFrame(storage, `/${i}`, { folded: true, width: 288 + i });
  }
  writeFrame(storage, "/0", { folded: true, width: 288 });
  writeFrame(storage, "/new", { folded: true, width: 399 });
  assert.equal(Object.keys(storage.doc().roots).length, 20);
  assert.deepEqual(readFrame(storage, "/1"), USUAL);
  assert.deepEqual(readFrame(storage, "/0"), { folded: true, width: 288 });
  assert.deepEqual(readFrame(storage, "/new"), { folded: true, width: 399 });
});

test("a window with no workspace stores nothing, and storage that throws loses nothing but the memory", () => {
  const storage = store();
  writeFrame(storage, null, { folded: true, width: 290 });
  assert.equal(storage.getItem(FRAME_KEY), null);
  assert.deepEqual(readFrame(storage, null), USUAL);
  const refusing = {
    getItem: (): string | null => {
      throw new Error("denied");
    },
    setItem: () => {
      throw new Error("denied");
    },
  };
  assert.deepEqual(readFrame(refusing, "/a"), USUAL);
  writeFrame(refusing, "/a", { folded: true, width: 290 });
});
