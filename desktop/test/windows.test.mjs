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
  CLOSE_GRACE_MS,
  EMPTY_RECORD,
  onOpenedAgain,
  OpenWindows,
  parseRecord,
  serializeRecord,
  startPlan,
  windowAddress,
  workspaceOf,
} from "../src/shared/windows.ts";
import { ownWindowAddress } from "../src/main/navigation.ts";
import { TOP_BAR_COLOURS, TOP_BAR_HEIGHT, titleBarOverlay } from "../src/shared/titlebar.ts";

const core = "http://127.0.0.1:7471";
const here = dirname(fileURLToPath(import.meta.url));

test("a record round-trips, and anything untrustworthy reads as empty", () => {
  const record = { version: 1, default: "/w/a", open: ["/w/a", "/w/b"] };
  assert.deepEqual(parseRecord(serializeRecord(record)), record);
  assert.deepEqual(parseRecord(serializeRecord({ version: 1, default: null, open: [] })), EMPTY_RECORD);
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

test("a start opens the open windows, else the default, else a chooser", () => {
  assert.deepEqual(startPlan({ version: 1, default: "/d", open: ["/a", "/b"] }), ["/a", "/b"]);
  assert.deepEqual(startPlan({ version: 1, default: "/d", open: [] }), ["/d"]);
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
  const w = new OpenWindows({ version: 1, default: "/a", open: [] });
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
  assert.deepEqual(w.record(), { version: 1, default: null, open: [] }, "a chooser isn't recorded");
  w.shows(1, "/a", false);
  assert.equal(w.record().default, null);
  w.shows(1, "/b", true);
  assert.deepEqual(w.record(), { version: 1, default: "/b", open: ["/b"] });
  assert.equal(w.windowOn("/b"), 1);
  assert.equal(w.windowOn("/a"), undefined);
  w.shows(9, "/c", true);
  assert.equal(w.record().default, "/b", "an untracked window changes nothing");
});

test("an in-page change that keeps the root, as the start code's strip, isn't a pick", () => {
  const w = new OpenWindows({ version: 1, default: "/a", open: ["/b"] });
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
