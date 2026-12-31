// Unit tests for the window model (shared/windows.ts), the rule for which
// windows the page may have the main process open (ownWindowAddress) and
// the window controls' colours, run under plain Node with `npm test`.
import { test } from "node:test";
import assert from "node:assert/strict";
import { EventEmitter } from "node:events";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import {
  afterPick,
  CLOSE_GRACE_MS,
  EMPTY_RECORD,
  fitPlace,
  moveTo,
  NormalBox,
  onOpenedAgain,
  openingAt,
  OpenWindows,
  parseRecord,
  PICK_SETTLE_MS,
  PLACE_SETTLE_MS,
  readPlace,
  serializeRecord,
  startPlan,
  systemGivesPlaces,
  watchPlace,
  windowAddress,
  workspaceOf,
  ZOOM_CHANGE_MS,
} from "../src/shared/windows.ts";
import { ownWindowAddress } from "../src/main/navigation.ts";
import { TOP_BAR_COLOURS, TOP_BAR_HEIGHT, titleBarOverlay, TRAFFIC_LIGHTS } from "../src/shared/titlebar.ts";

const core = "http://127.0.0.1:7471";
const here = dirname(fileURLToPath(import.meta.url));

/** A place at x and y, 900 by 700 and not maximized unless more says otherwise. */
function at(x, y, more = {}) {
  return { x, y, width: 900, height: 700, maximized: false, ...more };
}

test("a record round-trips, and anything untrustworthy reads as empty", () => {
  const record = { version: 1, default: "/w/a", open: ["/w/a", "/w/b"], places: [{ root: "/w/a", ...at(10, 20) }] };
  assert.deepEqual(parseRecord(serializeRecord(record)), record);
  assert.deepEqual(parseRecord(serializeRecord(EMPTY_RECORD)), EMPTY_RECORD);
  for (const text of [
    "",
    "not json",
    "[]",
    "null",
    '{"version":2,"default":null,"open":[]}',
    '{"version":1,"default":"relative","open":[]}',
    '{"version":1,"default":null,"open":["/ok","rel"]}',
    '{"version":1,"default":null,"open":"/w/a"}',
    '{"version":1,"default":null,"open":["/w/\\u0007bell"]}',
    '{"version":1,"open":[]}',
  ]) {
    assert.deepEqual(parseRecord(text), EMPTY_RECORD, text);
  }
});

test("a record keeps each open root once and at most 20", () => {
  const open = Array.from({ length: 30 }, (_, i) => `/w/${i}`);
  assert.equal(parseRecord(JSON.stringify({ version: 1, default: null, open })).open.length, 20);
  assert.deepEqual(parseRecord(JSON.stringify({ version: 1, default: null, open: ["/a", "/a", "/b"] })).open, ["/a", "/b"]);
});

test("a record without places reads as before, and one with them is still version 1", () => {
  assert.deepEqual(parseRecord('{"version":1,"default":"/w/a","open":["/w/a"]}'), { version: 1, default: "/w/a", open: ["/w/a"], places: [] });
  assert.equal(JSON.parse(serializeRecord({ ...EMPTY_RECORD, places: [{ root: "/w/a", ...at(0, 0) }] })).version, 1);
});

test("a place that doesn't read is dropped alone, and the open windows stay", () => {
  const good = { root: "/good", ...at(-1200, 40, { maximized: true }) };
  const { x: _x, ...noX } = at(0, 0);
  const { height: _height, ...noHeight } = at(0, 0);
  const { maximized: _maximized, ...noMaximized } = at(0, 0);
  const bad = [
    { root: "/bad", ...noX },
    { root: "/bad", ...noHeight },
    { root: "/bad", ...noMaximized },
    { root: "/bad", ...at(0.5, 0) },
    { root: "/bad", ...at(0, 0, { width: 900.25 }) },
    { root: "/bad", ...at(100_001, 0) },
    { root: "/bad", ...at(0, -100_001) },
    { root: "/bad", ...at(0, 0, { width: 0 }) },
    { root: "/bad", ...at(0, 0, { height: -640 }) },
    { root: "/bad", ...at(0, 0, { height: 100_001 }) },
    { root: "/bad", ...at("0", 0) },
    { root: "/bad", ...at(null, 0) },
    { root: "/bad", ...at(0, 0, { maximized: 1 }) },
    { root: "bad", ...at(0, 0) },
    at(0, 0),
    null,
    "/bad",
    [],
    7,
  ];
  const read = (places) => parseRecord(JSON.stringify({ version: 1, default: "/w/a", open: ["/w/a", "/w/b"], places }));
  for (const entry of bad) {
    assert.deepEqual(read([entry, good, entry]), { version: 1, default: "/w/a", open: ["/w/a", "/w/b"], places: [good] }, JSON.stringify(entry));
  }
  for (const places of [null, {}, "none", 3, true, good]) {
    assert.deepEqual(read(places), { version: 1, default: "/w/a", open: ["/w/a", "/w/b"], places: [] }, JSON.stringify(places));
  }
  // JSON.parse gives Infinity for a number this large.
  const huge = `{"version":1,"default":null,"open":["/w/a"],"places":[{"root":"/bad","x":1e999,"y":0,"width":900,"height":640,"maximized":false}]}`;
  assert.deepEqual(parseRecord(huge), { version: 1, default: null, open: ["/w/a"], places: [] });
});

test("a record keeps the last of two places with one root, only a place's own fields, and the last 20", () => {
  const read = (places) => parseRecord(JSON.stringify({ version: 1, default: null, open: [], places })).places;
  assert.deepEqual(read([{ root: "/a", ...at(1, 1) }, { root: "/b", ...at(2, 2) }, { root: "/a", ...at(3, 3), title: "x" }]), [
    { root: "/b", ...at(2, 2) },
    { root: "/a", ...at(3, 3) },
  ]);
  const many = read(Array.from({ length: 30 }, (_, i) => ({ root: `/w/${i}`, ...at(i, i) })));
  assert.deepEqual(
    many.map((p) => p.root),
    Array.from({ length: 20 }, (_, i) => `/w/${i + 10}`),
  );
});

// A main display with a 25-pixel menu bar, and a larger one to its left.
const MAIN = { x: 0, y: 25, width: 1440, height: 875 };
const LEFT = { x: -1920, y: 0, width: 1920, height: 1080 };

test("a place on a display comes back as it was, on whichever display it is", () => {
  for (const place of [at(0, 25), at(540, 200), at(200, 100, { maximized: true }), at(-1920, 0), at(-900, 380)]) {
    assert.deepEqual(fitPlace(place, [MAIN, LEFT]), place);
  }
});

test("a place partly off its display moves wholly onto the one that holds most of it", () => {
  assert.deepEqual(fitPlace(at(1300, 800), [MAIN, LEFT]), at(540, 200));
  assert.deepEqual(fitPlace(at(100, -300), [MAIN, LEFT]), at(100, 25));
  assert.deepEqual(fitPlace(at(-500, 100), [MAIN, LEFT]), at(-900, 100), "500 of its 900 pixels are on the left display");
  assert.deepEqual(fitPlace(at(-400, 100), [MAIN, LEFT]), at(0, 100), "500 of its 900 pixels are on the main display");
});

test("a place on a display that's gone is centred on the first", () => {
  assert.deepEqual(fitPlace(at(-1800, 100, { maximized: true }), [MAIN]), at(270, 112, { maximized: true }));
  assert.deepEqual(fitPlace(at(5000, 5000), [LEFT, MAIN]), at(-1410, 190));
  assert.deepEqual(fitPlace(at(-900, 100), [MAIN]), at(270, 112), "one that only touches the display isn't on it");
});

test("a place larger than its display is cut to it, and none is under 720 by 680", () => {
  assert.deepEqual(fitPlace(at(-100, 0, { width: 3000, height: 2000 }), [MAIN]), { ...MAIN, maximized: false });
  assert.deepEqual(fitPlace(at(9000, 0, { width: 3000, height: 2000 }), [MAIN]), { ...MAIN, maximized: false });
  assert.deepEqual(fitPlace(at(1400, 880, { width: 10, height: 10 }), [MAIN]), at(720, 220, { width: 720, height: 680 }));
  const tiny = { x: 100, y: 50, width: 400, height: 300 };
  assert.deepEqual(fitPlace(at(0, 0), [tiny]), at(100, 50, { width: 720, height: 680 }), "from the display's corner when it can't fit");
  assert.deepEqual(fitPlace(at(9000, 0), [tiny]), at(100, 50, { width: 720, height: 680 }));
});

test("a window kept at 480 by 320, the smallest it once got, opens at 720 by 680", () => {
  const small = { width: 480, height: 320 };
  const least = { width: 720, height: 680 };
  assert.deepEqual(openingAt(at(200, 100, small), [MAIN], true), at(200, 100, least), "where it was, when there's room");
  assert.deepEqual(openingAt(at(960, 580, small), [MAIN], true), at(720, 220, least), "wholly on its display");
  assert.deepEqual(openingAt(at(200, 100, small), [MAIN], false), { ...least, maximized: false });
});

test("a window opens at its place, and at today's size when it has none", () => {
  assert.deepEqual(openingAt(at(540, 200, { maximized: true }), [MAIN], true), at(540, 200, { maximized: true }));
  assert.deepEqual(openingAt(at(5000, 0), [MAIN], true), at(270, 112));
  for (const givesPlaces of [true, false]) {
    assert.deepEqual(openingAt(undefined, [MAIN], givesPlaces), { width: 1200, height: 800, maximized: false });
  }
});

test("where the system keeps places to itself, the size alone comes back", () => {
  assert.deepEqual(openingAt(at(0, 0, { maximized: true }), [MAIN], false), { width: 900, height: 700, maximized: true });
  assert.deepEqual(openingAt(at(0, 0, { width: 1800, height: 1000 }), [MAIN, LEFT], false), { width: 1800, height: 1000, maximized: false });
  assert.deepEqual(openingAt(at(0, 0, { width: 3000, height: 100 }), [MAIN, LEFT], false), { width: 1920, height: 680, maximized: false });
});

test("only Linux on Wayland keeps places to itself", () => {
  const wayland = { XDG_SESSION_TYPE: "wayland", WAYLAND_DISPLAY: "wayland-0", DISPLAY: ":0" };
  assert.equal(systemGivesPlaces("darwin", wayland, ""), true);
  assert.equal(systemGivesPlaces("linux", wayland, ""), false);
  assert.equal(systemGivesPlaces("linux", wayland, "auto"), false);
  assert.equal(systemGivesPlaces("linux", wayland, "x11"), true);
  assert.equal(systemGivesPlaces("linux", { XDG_SESSION_TYPE: "x11", DISPLAY: ":0" }, ""), true);
  assert.equal(systemGivesPlaces("linux", { XDG_SESSION_TYPE: "x11", DISPLAY: ":0" }, "wayland"), false);
  assert.equal(systemGivesPlaces("linux", { DISPLAY: ":99" }, ""), true);
  assert.equal(systemGivesPlaces("linux", { WAYLAND_DISPLAY: "wayland-0" }, ""), false);
});

test("a window's place is its unmaximized box, and one minimized or full screen keeps what it was", () => {
  const win = (more = {}) => ({
    getNormalBounds: () => ({ x: 1, y: 2, width: 900, height: 700 }),
    isMaximized: () => more.maximized === true,
    isMinimized: () => more.minimized === true,
    isFullScreen: () => more.fullScreen === true,
  });
  const was = at(0, 0, { maximized: true });
  assert.deepEqual(readPlace(win(), undefined, true), at(1, 2));
  assert.deepEqual(readPlace(win({ maximized: true }), undefined, true), at(1, 2, { maximized: true }));
  assert.deepEqual(readPlace(win(), was, true), at(1, 2), "unmaximized since");
  assert.deepEqual(readPlace(win({ minimized: true }), was, true), at(1, 2, { maximized: true }));
  assert.deepEqual(readPlace(win({ fullScreen: true }), was, true), at(1, 2, { maximized: true }));
  assert.deepEqual(readPlace(win({ minimized: true }), undefined, true), at(1, 2));
});

test("where the system keeps places to itself, a window's size is kept and the position kept before stays", () => {
  const win = new FakeWindow(at(0, 0, { width: 700, height: 500 }));
  assert.deepEqual(readPlace(win, at(300, 200), false), at(300, 200, { width: 700, height: 500 }));
  assert.deepEqual(readPlace(win, undefined, false), at(0, 0, { width: 700, height: 500 }));
  assert.deepEqual(readPlace(win, at(300, 200), true), at(0, 0, { width: 700, height: 500 }));
});

test("a place is kept in whole numbers, which the next start can read", () => {
  const win = new FakeWindow({ x: 10.4, y: 20.6, width: 700.5, height: 500.2, maximized: false });
  const place = readPlace(win, undefined, true);
  assert.deepEqual(place, at(10, 21, { width: 701, height: 500 }));
  const w = new OpenWindows(EMPTY_RECORD);
  w.opened(1, "/a");
  w.placed(1, place);
  assert.deepEqual(parseRecord(serializeRecord(w.record())).places, [{ root: "/a", ...place }]);
});

test("a place is taken half a second after the last change, and at once on close", (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  assert.equal(PLACE_SETTLE_MS, 500);
  const win = new EventEmitter();
  let taken = 0;
  watchPlace(win, () => taken++);
  for (const event of ["move", "resize", "maximize", "unmaximize", "enter-full-screen", "leave-full-screen"]) {
    taken = 0;
    win.emit(event);
    t.mock.timers.tick(499);
    win.emit(event);
    t.mock.timers.tick(499);
    assert.equal(taken, 0, `${event}: taken while the window still changed`);
    t.mock.timers.tick(1);
    assert.equal(taken, 1, event);
    t.mock.timers.tick(5_000);
    assert.equal(taken, 1, `${event}: taken twice`);
  }
  taken = 0;
  win.emit("move");
  t.mock.timers.tick(100);
  win.emit("close");
  assert.equal(taken, 1, "a close within the half second lost the move");
  win.emit("move");
  win.emit("closed");
  t.mock.timers.tick(5_000);
  assert.equal(taken, 1, "a closed window's bounds were asked for");
});

test("a workspace's place outlives its window, and a chooser's becomes that of the workspace picked in it", () => {
  const w = new OpenWindows(EMPTY_RECORD);
  w.opened(1, null);
  w.placed(1, at(5, 5));
  assert.deepEqual(w.record().places, [], "a chooser's place is kept");
  assert.equal(w.placeOn(null), undefined);
  w.shows(1, "/a", true);
  w.placed(1, at(6, 6));
  assert.deepEqual(w.placeOn("/a"), at(6, 6));
  w.opened(2, "/b");
  w.placed(2, at(7, 7));
  w.closed(2, 1000);
  w.settle(1000 + CLOSE_GRACE_MS);
  w.placed(2, at(8, 8));
  assert.deepEqual(w.record().open, ["/a"]);
  const next = new OpenWindows(parseRecord(serializeRecord(w.record())));
  assert.deepEqual(next.placeOn("/a"), at(6, 6));
  assert.deepEqual(next.placeOn("/b"), at(7, 7));
  next.opened(1, "/a");
  next.placed(1, at(0.5, 0));
  assert.deepEqual(next.placeOn("/a"), at(6, 6), "a place the next start couldn't read was kept");
});

/** The windows of a run whose record holds places, a list of [root, place]. */
function runWith(...places) {
  return new OpenWindows({ ...EMPTY_RECORD, places: places.map(([root, place]) => ({ root, ...place })) });
}

test("a chooser goes to the place kept for the workspace picked, and its own place isn't kept meanwhile", () => {
  const w = runWith(["/a", at(1, 1, { maximized: true })]);
  w.opened(1, null);
  assert.equal(w.shows(1, "/a", true), true);
  w.placed(1, at(9, 9));
  assert.deepEqual(w.placeOn("/a"), at(1, 1, { maximized: true }), "the chooser's place replaced the kept one");
  assert.deepEqual(w.arrives(1), at(1, 1, { maximized: true }));
  assert.equal(w.arrives(1), undefined, "it goes there once");
  w.placed(1, at(2, 2));
  assert.deepEqual(w.placeOn("/a"), at(2, 2), "a move after it arrived isn't kept");
});

test("a window that closes on its way to a place doesn't go there, and one picked in again goes to the newer place", () => {
  const w = runWith(["/a", at(1, 1)], ["/b", at(2, 2)]);
  w.opened(1, null);
  assert.equal(w.shows(1, "/a", true), true);
  w.placed(1, at(9, 9));
  w.closed(1, 1000);
  assert.equal(w.arrives(1), undefined);
  assert.deepEqual(w.placeOn("/a"), at(1, 1));
  w.opened(2, null);
  assert.equal(w.shows(2, "/a", true), true);
  assert.equal(w.shows(2, "/b", true), false, "it's on its way already");
  w.placed(2, at(9, 9));
  assert.deepEqual(w.arrives(2), at(2, 2), "it goes to the workspace picked last");
  assert.deepEqual(w.placeOn("/a"), at(1, 1));
  w.opened(3, null);
  assert.equal(w.shows(3, "/a", true), true);
  assert.equal(w.shows(3, "/c", true), false);
  assert.equal(w.arrives(3), undefined, "nothing is kept for the workspace picked last");
});

test("a chooser stays, and its place becomes the workspace's, when none is kept", () => {
  const w = runWith(["/b", at(2, 2)]);
  w.opened(1, null);
  assert.equal(w.shows(1, "/a", true), false);
  w.placed(1, at(9, 9));
  assert.deepEqual(w.placeOn("/a"), at(9, 9));
});

test("a window that shows a workspace stays where it is when its page loads another", () => {
  const w = runWith(["/a", at(1, 1)], ["/b", at(2, 2)]);
  w.opened(1, "/a");
  assert.equal(w.shows(1, "/b", false), false);
  w.placed(1, at(1, 1));
  assert.deepEqual(w.placeOn("/b"), at(1, 1));
  assert.equal(w.shows(1, "/b", true), false, "the same workspace again");
});

test("a window that had a workspace, listed or not, stays where it is when another is picked in it, and that one's kept place stands until the window is moved", () => {
  // The app can't tell a workspace niwa no longer lists from any other.
  const w = runWith(["/b", at(2, 2)], ["/c", at(3, 3)]);
  w.opened(1, "/gone");
  w.placed(1, at(1, 1));
  assert.equal(w.shows(1, "/b", true), false, "it moved under the person's hands");
  assert.equal(w.arrives(1), undefined);
  // The app tells the place at once after the pick, and again as it closes.
  w.placed(1, at(1, 1));
  w.placed(1, at(1, 1));
  assert.deepEqual(w.placeOn("/b"), at(2, 2), "the window's place replaced the kept one");
  assert.deepEqual(w.placeOn("/gone"), at(1, 1), "the place of the workspace it left is lost");
  // On to a third, still where it was.
  assert.equal(w.shows(1, "/c", true), false);
  w.placed(1, at(1, 1));
  assert.deepEqual([w.placeOn("/b"), w.placeOn("/c")], [at(2, 2), at(3, 3)]);
  // Moved, its place is /c's, and stays that when it's moved back.
  w.placed(1, at(5, 5));
  assert.deepEqual(w.placeOn("/c"), at(5, 5));
  w.placed(1, at(1, 1));
  assert.deepEqual(w.placeOn("/c"), at(1, 1));
  assert.deepEqual(w.placeOn("/b"), at(2, 2));
});

test("a window that had a workspace gives its place to a picked one that has none", () => {
  const w = runWith();
  w.opened(1, "/a");
  w.placed(1, at(1, 1));
  assert.equal(w.shows(1, "/b", true), false);
  w.placed(1, at(1, 1));
  assert.deepEqual(w.placeOn("/b"), at(1, 1));
});

test("a window that has gone to its workspace's place stays there at the next pick", () => {
  const w = runWith(["/a", at(1, 1)], ["/b", at(2, 2)]);
  w.opened(1, null);
  assert.equal(w.shows(1, "/b", true), true);
  assert.deepEqual(w.arrives(1), at(2, 2));
  assert.equal(w.shows(1, "/a", true), false);
  assert.equal(w.arrives(1), undefined);
});

test("a second window on a workspace stays put and never writes its place while the first is open", () => {
  const w = runWith(["/a", at(1, 1)]);
  // The second window is the older one: a chooser from before the first opened.
  w.opened(2, null);
  w.opened(1, "/a");
  assert.equal(w.shows(2, "/a", true), false, "it moved over the first window");
  w.placed(2, at(9, 9));
  assert.deepEqual(w.placeOn("/a"), at(1, 1), "the pick wrote its place");
  w.placed(1, at(3, 3));
  w.placed(2, at(8, 8));
  assert.deepEqual(w.placeOn("/a"), at(3, 3), "a later move wrote its place");
  w.placed(2, at(7, 7));
  w.closed(2, 1000);
  w.settle(1000 + CLOSE_GRACE_MS);
  assert.deepEqual(w.placeOn("/a"), at(3, 3), "its close wrote its place");
  w.placed(1, at(4, 4));
  assert.deepEqual(w.placeOn("/a"), at(4, 4), "the first window's place isn't kept any more");
});

test("the second window's place is kept once the first has closed for good, and not when a quit closes both", () => {
  const both = () => {
    const w = runWith(["/a", at(1, 1)]);
    w.opened(1, "/a");
    w.opened(2, null);
    w.shows(2, "/a", true);
    w.closed(1, 1000);
    return w;
  };
  const quit = both();
  quit.placed(2, at(9, 9));
  assert.deepEqual(quit.placeOn("/a"), at(1, 1), "the last window of a quit replaced the first one's place");
  const alone = both();
  alone.settle(1000 + CLOSE_GRACE_MS);
  alone.placed(2, at(9, 9));
  assert.deepEqual(alone.placeOn("/a"), at(9, 9));
});

test("a workspace's window opened again right after it closed goes to its place and keeps it from then on", () => {
  const w = runWith(["/a", at(1, 1)]);
  w.opened(1, "/a");
  w.closed(1, 1000);
  w.opened(2, null);
  assert.equal(w.shows(2, "/a", true), true);
  w.arrives(2);
  w.placed(2, at(5, 5));
  assert.deepEqual(w.placeOn("/a"), at(5, 5));
});

/**
 * A stand-in for a window: it keeps its unmaximized box and fires the events a
 * real one does, but only when something changed.
 */
class FakeWindow extends EventEmitter {
  webContents = new EventEmitter();
  fullScreen = false;
  constructor({ maximized, ...box }) {
    super();
    this.box = box;
    this.max = maximized;
  }
  getNormalBounds() {
    return this.box;
  }
  isMaximized() {
    return this.max;
  }
  isMinimized() {
    return false;
  }
  isFullScreen() {
    return this.fullScreen;
  }
  maximize() {
    this.max = true;
    this.emit("resize");
    this.emit("maximize");
  }
  unmaximize() {
    this.max = false;
    this.emit("resize");
    this.emit("unmaximize");
  }
  setBounds(bounds) {
    // A maximized window's box isn't its own to set.
    if (!this.max) {
      this.box = { ...this.box, ...bounds };
      this.emit("move");
      this.emit("resize");
    }
  }
  /** Sends the page a mouse event and says whether it got there. */
  mouse(type) {
    let through = true;
    this.webContents.emit("before-mouse-event", { preventDefault: () => (through = false) }, { type });
    return through;
  }
}

test("moving a window to its place leaves the kept place as it was, maximized or not, from a maximized chooser too", (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  for (const kept of [at(100, 60), at(100, 60, { maximized: true })]) {
    for (const maximized of [false, true]) {
      const w = runWith(["/a", kept]);
      const win = new FakeWindow({ x: 120, y: 50, width: 1200, height: 800, maximized });
      w.opened(1, null);
      watchPlace(win, () => w.placed(1, readPlace(win, w.placeOn(w.rootOf(1)), true)));
      assert.equal(w.shows(1, "/a", true), true);
      afterPick(win, () => moveTo(win, openingAt(w.arrives(1), [MAIN], true)));
      t.mock.timers.tick(PICK_SETTLE_MS);
      assert.deepEqual(readPlace(win, undefined, true), kept);
      t.mock.timers.tick(PLACE_SETTLE_MS);
      assert.deepEqual(w.placeOn("/a"), kept, "half a second after the move");
      win.emit("close");
      assert.deepEqual(w.placeOn("/a"), kept, "after the close");
    }
  }
});

/**
 * A stand-in for a window on macOS: zooming and full screen go through boxes
 * in between, during which the window says it's neither, and getNormalBounds
 * gives the box it opened with from then on.
 */
class MacWindow extends EventEmitter {
  zoomed = false;
  fullScreen = false;
  minimized = false;
  constructor(box) {
    super();
    this.opened = this.box = box;
  }
  getNormalBounds() {
    return this.zoomed || this.fullScreen || this.minimized ? this.opened : this.box;
  }
  isMaximized() {
    return this.zoomed;
  }
  isMinimized() {
    return this.minimized;
  }
  isFullScreen() {
    return this.fullScreen;
  }
  to(box) {
    this.box = box;
    this.emit("resize");
  }
}

const OPENED = { x: 0, y: -33, width: 1200, height: 800 };
const RESIZED = { x: 110, y: 101, width: 820, height: 560 };
const BETWEEN = { x: 60, y: 70, width: 930, height: 620 };
const FULL = { x: 0, y: 0, width: 1024, height: 768 };

/** A macOS window as the app keeps it. kept is every place written, in order. */
function macRun(t, start = OPENED, opened = start) {
  t.mock.timers.enable({ apis: ["setTimeout", "Date"], now: 1_000_000 });
  const win = new MacWindow(opened);
  const box = new NormalBox(win, start);
  const kept = [];
  watchPlace(win, (still) => {
    const { maximized, ...rest } = readPlace(win, kept.at(-1), true, box.read(still));
    kept.push({ ...rest, maximized });
  });
  const wait = (ms) => {
    // In small steps: within one tick, every timer reads the time at its end.
    for (let left = ms; left > 0; left -= 50) {
      t.mock.timers.tick(Math.min(50, left));
    }
  };
  return { win, box, kept, wait };
}

/** The changes a person makes, each with the state it ends in and its event. pause is how long the window stands still halfway. */
const CHANGES = {
  zoom: { state: "zoomed", starts: "maximize", ends: "unmaximize" },
  "full screen": { state: "fullScreen", starts: "enter-full-screen", ends: "leave-full-screen" },
};
function grow({ win, wait }, { state, starts }, pause) {
  win.to(BETWEEN);
  wait(pause);
  win.to(FULL);
  wait(pause);
  win[state] = true;
  win.emit(starts);
}

for (const [name, change] of Object.entries(CHANGES)) {
  for (const pause of [50, PLACE_SETTLE_MS + 100]) {
    test(`on macOS the box from before ${name} is kept, with ${pause} ms between the boxes on the way`, (t) => {
      const run = macRun(t);
      const { win, kept, wait } = run;
      win.to(RESIZED);
      wait(5_000);
      assert.deepEqual(kept.at(-1), { ...RESIZED, maximized: false });
      const maximized = name === "zoom";
      grow(run, change, pause);
      wait(PLACE_SETTLE_MS);
      assert.deepEqual(kept.at(-1), { ...RESIZED, maximized }, "once it's there");
      wait(60_000);
      win.emit("close");
      assert.deepEqual(kept.at(-1), { ...RESIZED, maximized }, "at a quit");
    });

    test(`on macOS no box on the way back from ${name} is kept, with ${pause} ms between them`, (t) => {
      const run = macRun(t);
      const { win, kept, wait } = run;
      win.to(RESIZED);
      wait(5_000);
      grow(run, change, 50);
      wait(5_000);
      kept.length = 0;
      win[change.state] = false;
      win.to(BETWEEN);
      if (name === "full screen") {
        // leave-full-screen comes once the window is back.
        wait(pause);
      } else {
        wait(50);
      }
      const back = { ...RESIZED, x: 111 };
      win.to(back);
      win.emit(change.ends);
      wait(PLACE_SETTLE_MS);
      assert.deepEqual(kept.at(-1), { ...back, maximized: false });
      assert.ok(kept.every(({ width }) => width === RESIZED.width), `kept on the way: ${JSON.stringify(kept)}`);
      win.to(BETWEEN);
      wait(PLACE_SETTLE_MS);
      assert.deepEqual(kept.at(-1), { ...BETWEEN, maximized: false }, "a resize afterwards isn't kept");
    });

    test(`on macOS a quit on the way back from ${name} keeps the box it goes back to, after ${pause} ms`, (t) => {
      const run = macRun(t);
      const { win, kept, wait } = run;
      win.to(RESIZED);
      wait(5_000);
      grow(run, change, 50);
      wait(5_000);
      win[change.state] = false;
      win.to(BETWEEN);
      wait(name === "zoom" ? 50 : pause);
      win.emit("close");
      assert.deepEqual(kept.at(-1), { ...RESIZED, maximized: false });
    });
  }

  test(`on macOS a quit on the way back from ${name}, left as soon as it was reached, keeps the box from before`, (t) => {
    const run = macRun(t);
    const { win, kept, wait } = run;
    win.to(RESIZED);
    wait(5_000);
    grow(run, change, 50);
    wait(50);
    win[change.state] = false;
    if (name === "full screen") {
      win.emit(change.ends);
    }
    win.to(BETWEEN);
    win.emit("close");
    assert.deepEqual(kept.at(-1), { ...RESIZED, maximized: false });
  });

  test(`on macOS a window that opens in ${name} keeps the saved box at every quit until it leaves`, (t) => {
    // The box it opened with is the one cut to the display.
    const { win, kept, wait } = macRun(t, RESIZED, OPENED);
    win[change.state] = true;
    win.emit(change.starts);
    wait(5_000);
    win.emit("close");
    assert.equal(kept.length, 2);
    for (const { x, y, width, height } of kept) {
      assert.deepEqual({ x, y, width, height }, RESIZED);
    }
    t.mock.timers.reset();
    const again = macRun(t, kept.at(-1), OPENED);
    again.win[change.state] = true;
    again.win.emit("close");
    assert.equal(again.kept.at(-1).width, RESIZED.width);
  });
}

test("on macOS a minimized window keeps the box it had, also one it got just before", (t) => {
  const { win, kept, wait } = macRun(t);
  win.to(RESIZED);
  wait(PLACE_SETTLE_MS);
  win.minimized = true;
  win.emit("close");
  assert.deepEqual(kept.at(-1), { ...RESIZED, maximized: false });
});

test("on macOS a window resized and minimized at once has its new box again once it's back from the Dock", (t) => {
  const { win, kept, wait } = macRun(t);
  win.to(RESIZED);
  wait(100);
  win.minimized = true;
  wait(5_000);
  assert.deepEqual(kept.at(-1), { ...OPENED, maximized: false });
  win.minimized = false;
  win.emit("close");
  assert.deepEqual(kept.at(-1), { ...RESIZED, maximized: false });
});

test("on macOS a window minimized on its way back from a zoom keeps the box it goes back to", (t) => {
  const run = macRun(t);
  const { win, kept, wait } = run;
  win.to(RESIZED);
  wait(5_000);
  grow(run, CHANGES.zoom, 50);
  wait(5_000);
  win.zoomed = false;
  win.to(BETWEEN);
  win.minimized = true;
  wait(5_000);
  win.minimized = false;
  win.emit("close");
  assert.deepEqual(kept.at(-1), { ...RESIZED, maximized: false });
});

test("on macOS a window zoomed before it's watched keeps the saved box at a quit during its first way back", (t) => {
  t.mock.timers.enable({ apis: ["setTimeout", "Date"], now: 1_000_000 });
  const win = new MacWindow(OPENED);
  win.zoomed = true;
  const box = new NormalBox(win, RESIZED);
  win.zoomed = false;
  win.to(BETWEEN);
  assert.deepEqual(box.read(false), RESIZED);
});

test("on macOS a window the app puts at a zoomed place keeps that place's box", (t) => {
  const { win, box, kept, wait } = macRun(t);
  wait(5_000);
  box.set(RESIZED);
  win.to(FULL);
  win.zoomed = true;
  win.emit("maximize");
  wait(PLACE_SETTLE_MS);
  assert.deepEqual(kept.at(-1), { ...RESIZED, maximized: true });
});

test("on macOS a box read long before a zoom stands, however many were read since the window opened", (t) => {
  const { win, kept, wait } = macRun(t);
  assert.equal(ZOOM_CHANGE_MS, 1500);
  for (let i = 0; i < 5; i++) {
    win.to({ ...RESIZED, x: i });
    wait(PLACE_SETTLE_MS);
  }
  wait(ZOOM_CHANGE_MS + 1);
  win.zoomed = true;
  win.emit("maximize");
  win.emit("close");
  assert.deepEqual(kept.at(-1), { ...RESIZED, x: 4, maximized: true });
});

test("a chooser takes the size alone where the system keeps places to itself, and a place on a gone display comes back on one", () => {
  const win = new FakeWindow(at(120, 50));
  moveTo(win, openingAt(at(700, 300, { width: 740, height: 720 }), [MAIN], false));
  assert.deepEqual(readPlace(win, undefined, true), at(120, 50, { width: 740, height: 720 }));
  moveTo(win, openingAt(at(5000, 0), [MAIN], true));
  assert.deepEqual(readPlace(win, undefined, true), at(270, 112));
});

test("a double click's second click reaches nothing, and a click after the window moved does", (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  assert.equal(PICK_SETTLE_MS, 700);
  const picked = () => {
    const win = new FakeWindow(at(0, 0));
    win.moved = 0;
    afterPick(win, () => win.moved++);
    return win;
  };
  const win = picked();
  t.mock.timers.tick(100);
  assert.equal(win.mouse("mouseMove"), true, "only presses are stopped");
  assert.equal(win.mouse("mouseDown"), false);
  assert.equal(win.mouse("mouseUp"), false);
  t.mock.timers.tick(599);
  assert.equal(win.moved, 0, "the window moved while a second click could still come");
  assert.equal(win.mouse("mouseDown"), false);
  t.mock.timers.tick(1);
  assert.equal(win.moved, 1);
  assert.equal(win.mouse("mouseUp"), false, "the release of a stopped press got through");
  assert.equal(win.mouse("mouseDown"), true, "a meant click was stopped");
  assert.equal(win.mouse("mouseUp"), true);
  assert.equal(win.webContents.listenerCount("before-mouse-event"), 0);

  // A press whose release never came stops nothing after it.
  const lost = picked();
  lost.mouse("mouseDown");
  t.mock.timers.tick(700);
  assert.equal(lost.mouse("mouseDown"), true);
  assert.equal(lost.mouse("mouseUp"), true);

  const quiet = picked();
  t.mock.timers.tick(700);
  assert.equal(quiet.mouse("mouseDown"), true, "a first click after the move was stopped");
});

test("a picked window that's full screen moves once it leaves it, and a closed one never", (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  let moved = 0;
  const full = new FakeWindow(at(0, 0));
  full.fullScreen = true;
  afterPick(full, () => moved++);
  t.mock.timers.tick(5_000);
  assert.equal(moved, 0);
  full.fullScreen = false;
  full.emit("leave-full-screen");
  assert.equal(moved, 1);
  const closed = new FakeWindow(at(0, 0));
  afterPick(closed, () => moved++);
  closed.emit("closed");
  t.mock.timers.tick(5_000);
  assert.equal(moved, 1);
});

test("the 20 workspaces used last keep their places, and opening one again uses it", () => {
  const places = Array.from({ length: 20 }, (_, i) => ({ root: `/w/${i}`, ...at(i, i) }));
  const w = new OpenWindows({ ...EMPTY_RECORD, places });
  w.opened(1, "/w/0");
  w.opened(2, "/new");
  w.placed(2, at(50, 50));
  const roots = w.record().places.map((p) => p.root);
  assert.equal(roots.length, 20);
  assert.deepEqual(roots.slice(-2), ["/w/0", "/new"]);
  assert.ok(!roots.includes("/w/1"), "the one used longest ago stayed");
});

test("a start opens the open windows, else the default, else a chooser", () => {
  assert.deepEqual(startPlan({ ...EMPTY_RECORD, default: "/d", open: ["/a", "/b"] }), ["/a", "/b"]);
  assert.deepEqual(startPlan({ ...EMPTY_RECORD, default: "/d" }), ["/d"]);
  assert.deepEqual(startPlan(EMPTY_RECORD), [null]);
});

test("a window's address keeps the printed link's fragment and adds the workspace", () => {
  const printed = `${core}/#code=abc123`;
  assert.equal(windowAddress(printed, null), printed);
  const address = windowAddress(printed, "/home/me/work space");
  const u = new URL(address);
  assert.equal(u.origin, core);
  assert.equal(u.hash, "#code=abc123");
  assert.equal(u.searchParams.get("workspace"), "/home/me/work space");
  assert.equal(workspaceOf(address, core), "/home/me/work space");
});

test("only an address on bunki-core's origin names a window's workspace", () => {
  assert.equal(workspaceOf(`${core}/`, core), null);
  assert.equal(workspaceOf(`${core}/?workspace=`, core), null);
  assert.equal(workspaceOf(`${core}/?workspace=%2Fw%2Fa`, core), "/w/a");
  assert.equal(workspaceOf(`${core}/?workspace=relative`, core), undefined);
  assert.equal(workspaceOf("http://127.0.0.1:7472/?workspace=%2Fw%2Fa", core), undefined);
  assert.equal(workspaceOf("file:///opt/bunki/pages/core-stopped.html", core), undefined);
  assert.equal(workspaceOf("not an address", core), undefined);
});

test("the page may have main open a window only at bunki-core's exact origin and root path", () => {
  assert.equal(ownWindowAddress(`${core}/`, core), `${core}/`);
  assert.equal(ownWindowAddress(`${core}/?workspace=%2Fw%2Fa`, core), `${core}/?workspace=%2Fw%2Fa`);
  for (const address of [
    `${core}/api/tasks`,
    `${core}/?workspace=%2Fw&other=1`,
    `${core}/?other=1`,
    `${core}/#code=stolen`,
    `${core}/?workspace=%2Fw#code=x`,
    "http://user:pw@127.0.0.1:7471/",
    "http://127.0.0.1:7472/",
    "http://localhost:7471/",
    "https://example.com/",
    "file:///etc/passwd",
    "javascript:alert(1)",
    "about:blank",
    "",
  ]) {
    assert.equal(ownWindowAddress(address, core), null, address);
  }
  assert.equal(ownWindowAddress(`${core}/`, null), null);
});

test("a window that closes alone leaves the record after the grace", () => {
  const w = new OpenWindows({ version: 1, default: "/a", open: [], places: [] });
  w.opened(1, "/a");
  w.opened(2, "/b");
  assert.deepEqual(w.record().open, ["/a", "/b"]);
  w.closed(1, 1000);
  assert.deepEqual(w.record().open, ["/a", "/b"], "within the grace it still counts");
  w.settle(1000 + CLOSE_GRACE_MS - 1);
  assert.deepEqual(w.record().open, ["/a", "/b"]);
  w.settle(1000 + CLOSE_GRACE_MS);
  assert.deepEqual(w.record().open, ["/b"]);
});

test("windows closed together as the app ends all reopen", () => {
  const w = new OpenWindows(EMPTY_RECORD);
  w.opened(1, "/a");
  w.opened(2, "/b");
  w.closed(1, 5000);
  w.closed(2, 5050);
  assert.deepEqual(w.record().open, ["/a", "/b"]);
});

test("a pick in a chooser sets the default; a load doesn't", () => {
  const w = new OpenWindows(EMPTY_RECORD);
  w.opened(1, null);
  assert.deepEqual(w.record(), EMPTY_RECORD, "a chooser isn't recorded");
  w.shows(1, "/a", false);
  assert.equal(w.record().default, null);
  w.shows(1, "/b", true);
  assert.deepEqual(w.record(), { version: 1, default: "/b", open: ["/b"], places: [] });
  assert.equal(w.windowOn("/b"), 1);
  assert.equal(w.windowOn("/a"), undefined);
  w.shows(9, "/c", true);
  assert.equal(w.record().default, "/b", "an untracked window changes nothing");
});

test("an in-page change that keeps the root, as the start code's strip, isn't a pick", () => {
  const w = new OpenWindows({ version: 1, default: "/a", open: ["/b"], places: [] });
  w.opened(1, "/b");
  w.shows(1, "/b", true);
  assert.equal(w.record().default, "/a");
});

test("the window controls take the top bar's colours from the page's tokens", () => {
  const tokens = readFileSync(join(here, "..", "..", "ui", "src", "tokens.css"), "utf8");
  const [light, dark] = tokens.split("@media (prefers-color-scheme: dark)");
  const value = (block, name) => {
    const m = new RegExp(`${name}:\\s*(#[0-9A-Fa-f]{6});`).exec(block);
    assert.ok(m, name);
    return m[1].toUpperCase();
  };
  assert.equal(TOP_BAR_COLOURS.light.color, value(light, "--rail"));
  assert.equal(TOP_BAR_COLOURS.light.symbolColor, value(light, "--rail-ink"));
  assert.equal(TOP_BAR_COLOURS.dark.color, value(dark, "--rail"));
  assert.equal(TOP_BAR_COLOURS.dark.symbolColor, value(dark, "--rail-ink"));
  assert.deepEqual(titleBarOverlay(true), { ...TOP_BAR_COLOURS.dark, height: TOP_BAR_HEIGHT });
  const styles = readFileSync(join(here, "..", "..", "ui", "src", "styles.css"), "utf8");
  assert.match(styles, new RegExp(`grid-template-rows: ${TOP_BAR_HEIGHT}px `), "the top bar's row is the overlay's height");
});

// With its three window controls here, macOS keeps 92 pixels at the top bar's left end,
// measured in the app. The page's tests set that room as LIGHTS in
// ui/test/workspacemenu.test.tsx, so another place for the controls needs a new
// measurement and a change of LIGHTS.
test("macOS's window controls stand where the room the page's tests set for them was measured", () => {
  assert.deepEqual(TRAFFIC_LIGHTS, { x: 16, y: 15 });
});

test("the bundled pages draw a drag strip in the top bar's colours", () => {
  for (const page of ["tool-check", "core-stopped"]) {
    const html = readFileSync(join(here, "..", "src", "pages", `${page}.html`), "utf8");
    const css = readFileSync(join(here, "..", "src", "pages", `${page}.css`), "utf8");
    assert.match(html, /<header class="titlebar"><\/header>/, page);
    assert.match(css, new RegExp(`\\.titlebar \\{[^}]*height: ${TOP_BAR_HEIGHT}px;[^}]*background: ${TOP_BAR_COLOURS.light.color};[^}]*-webkit-app-region: drag;`), page);
    assert.ok(css.includes(`background: ${TOP_BAR_COLOURS.dark.color};`), page);
  }
});

test("opening bunki again with no window open shows what a quit waits for, on macOS too", () => {
  for (const event of ["second-instance", "activate"]) {
    const app = new EventEmitter();
    const did = [];
    onOpenedAgain(app, {
      openWindow: () => undefined,
      bringForward: () => did.push("forward"),
      showCleaning: () => did.push("cleaning"),
    });
    app.emit(event);
    assert.deepEqual(did, ["cleaning"], event);
  }
});

test("opening bunki again with a window open opens no other window", () => {
  // macOS brings the windows forward by itself on activate.
  for (const [event, expected] of [["second-instance", ["forward a"]], ["activate", []]]) {
    const app = new EventEmitter();
    const did = [];
    onOpenedAgain(app, {
      openWindow: () => "a",
      bringForward: (win) => did.push(`forward ${win}`),
      showCleaning: () => did.push("cleaning"),
    });
    app.emit(event);
    assert.deepEqual(did, expected, event);
  }
});
