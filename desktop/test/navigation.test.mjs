// Unit tests for the window's navigation rule, run under plain Node with
// `npm test`; Node strips the types from the .ts module it imports.
import { test } from "node:test";
import assert from "node:assert/strict";
import { browserAddress, browserEnv, CLIPBOARD_WRITE, permissionGranted, staysInWindow } from "../src/main/navigation.ts";

const core = "http://127.0.0.1:7471";

test("bunki-core's own addresses stay in the window, with any path, query or fragment", () => {
  for (const address of [
    "http://127.0.0.1:7471/",
    "http://127.0.0.1:7471/#task=7f3c2a10",
    "http://127.0.0.1:7471/?view=list#top",
    "http://127.0.0.1:7471/api/tasks",
  ]) {
    assert.ok(staysInWindow(address, core), address);
    assert.equal(browserAddress(address, core), null, address);
  }
});

test("an outside https: or http: address leaves the window for the default browser", () => {
  for (const address of ["https://github.com/tsukumogami/bunki", "http://example.com/a?b=c#d"]) {
    assert.ok(!staysInWindow(address, core), address);
    assert.equal(browserAddress(address, core), address);
  }
});

test("another port, host or scheme on the loopback address is not bunki-core's", () => {
  for (const address of ["http://127.0.0.1:7472/", "http://localhost:7471/", "https://127.0.0.1:7471/"]) {
    assert.ok(!staysInWindow(address, core), address);
  }
});

test("file:, javascript:, data: and custom-scheme addresses are refused and never handed to the browser", () => {
  for (const address of [
    "file:///etc/passwd",
    "javascript:alert(1)",
    "data:text/html,<b>x</b>",
    "mailto:someone@example.com",
    "bunki-test:open",
    "not an address",
  ]) {
    assert.ok(!staysInWindow(address, core), address);
    assert.equal(browserAddress(address, core), null, address);
  }
});

test("with no bunki-core running, page content may go nowhere", () => {
  assert.ok(!staysInWindow("http://127.0.0.1:7471/", null));
  assert.ok(!staysInWindow("file:///opt/bunki/resources/app.asar/dist/pages/tool-check.html", null));
  assert.equal(browserAddress("https://github.com/tsukumogami/koto", null), "https://github.com/tsukumogami/koto");
});

const appXdg = {
  PATH: "/usr/bin:/bin",
  DISPLAY: ":0",
  XDG_DATA_HOME: "/home/p/.config/bunki/data",
  XDG_CACHE_HOME: "/home/p/.config/bunki/cache",
  XDG_CONFIG_HOME: "/home/p/.config",
};

test("the default browser gets the user's own XDG data and cache folders back", () => {
  const env = browserEnv(appXdg, { XDG_DATA_HOME: "/home/p/data", XDG_CACHE_HOME: "/home/p/cache" });
  assert.deepEqual(env, {
    PATH: "/usr/bin:/bin",
    DISPLAY: ":0",
    XDG_DATA_HOME: "/home/p/data",
    XDG_CACHE_HOME: "/home/p/cache",
    XDG_CONFIG_HOME: "/home/p/.config",
  });
});

test("the default browser gets no XDG data or cache folder when the app was started without one", () => {
  const env = browserEnv(appXdg, { XDG_CONFIG_HOME: "/home/p/.config" });
  assert.ok(!("XDG_DATA_HOME" in env), "XDG_DATA_HOME is set");
  assert.ok(!("XDG_CACHE_HOME" in env), "XDG_CACHE_HOME is set");
  assert.equal(env.PATH, "/usr/bin:/bin");
  assert.equal(env.XDG_CONFIG_HOME, "/home/p/.config");
  assert.equal(appXdg.XDG_CACHE_HOME, "/home/p/.config/bunki/cache", "the app's own environment changed");
});

test("only bunki-core's page may write to the clipboard, and nothing else is granted", () => {
  const core = "http://127.0.0.1:7471";
  assert.equal(permissionGranted(CLIPBOARD_WRITE, `${core}/?view=all#x`, core), true);
  assert.equal(permissionGranted(CLIPBOARD_WRITE, core, core), true);
  for (const other of ["clipboard-read", "notifications", "media", "geolocation", "openExternal", "fullscreen", ""]) {
    assert.equal(permissionGranted(other, core, core), false, other);
  }
  for (const from of ["http://127.0.0.1:7472", "https://127.0.0.1:7471", "http://localhost:7471", "file:///opt/bunki/pages/tool-check.html", ""]) {
    assert.equal(permissionGranted(CLIPBOARD_WRITE, from, core), false, from);
  }
  assert.equal(permissionGranted(CLIPBOARD_WRITE, core, null), false, "with no bunki-core page");
});
