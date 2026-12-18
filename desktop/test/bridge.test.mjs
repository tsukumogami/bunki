// The preload's bridge (src/preload/api.ts and bridge.ts): bunki-core's
// page gets exactly five functions and never the IPC. makeBridge runs here
// against a fake IPC; bridge.ts is read with the TypeScript parser, since
// it imports electron, and must expose makeBridge(ipcRenderer) under the
// bridge's name and nothing else, and only on a page served over http:.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript";
import { makeBridge } from "../src/preload/api.ts";
import { ASK_OFF, BRIDGE_KEYS, BRIDGE_NAME, LISTED, OBSERVE, OFF, SELECT } from "../src/shared/channels.ts";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");

// fakeIpc records what the bridge sends and lets the test play the main
// process.
function fakeIpc(off = false) {
  const sent = [];
  const listeners = new Map();
  return {
    sent,
    listeners,
    send(channel, value) {
      sent.push([channel, value]);
    },
    async invoke(channel) {
      sent.push([channel]);
      return channel === ASK_OFF ? off : undefined;
    },
    on(channel, fn) {
      listeners.set(channel, [...(listeners.get(channel) ?? []), fn]);
    },
    removeListener(channel, fn) {
      listeners.set(
        channel,
        (listeners.get(channel) ?? []).filter((l) => l !== fn),
      );
    },
    emit(channel, ...args) {
      for (const fn of listeners.get(channel) ?? []) {
        fn({ sender: "the ipc event" }, ...args);
      }
    },
  };
}

// shape fails unless the bridge is exactly the five functions.
function shape(bridge) {
  const keys = Object.keys(bridge).sort();
  assert.deepEqual(keys, [...BRIDGE_KEYS]);
  for (const k of keys) {
    assert.equal(typeof bridge[k], "function", k);
  }
}

test("the bridge is exactly five functions", () => {
  shape(makeBridge(fakeIpc()));
  assert.throws(() => shape({ ...makeBridge(fakeIpc()), ipc: fakeIpc() }), "a planted extra key fails the shape");
  assert.throws(() => shape({ ...makeBridge(fakeIpc()), send: () => {} }), "a planted send fails the shape");
});

test("the page's batches and listings go on their channels as they are", async () => {
  const ipc = fakeIpc(true);
  const bridge = makeBridge(ipc);
  bridge.observe({ v: 1, needs: [] });
  bridge.listed(["a"]);
  assert.equal(await bridge.notificationsOff(), true);
  assert.equal(await makeBridge(fakeIpc("yes")).notificationsOff(), false, "only true is off");
  assert.deepEqual(ipc.sent, [[OBSERVE, { v: 1, needs: [] }], [LISTED, ["a"]], [ASK_OFF]]);
});

test("a listener hears only what it expects, never the IPC event, and unsubscribes", () => {
  const ipc = fakeIpc();
  const bridge = makeBridge(ipc);
  const heard = [];
  const stopSelect = bridge.onSelect((...args) => heard.push(["select", ...args]));
  const stopOff = bridge.onNotificationsOff((...args) => heard.push(["off", ...args]));
  ipc.emit(SELECT, "r");
  ipc.emit(SELECT, { id: "r" });
  ipc.emit(OFF, "extra");
  assert.deepEqual(heard, [["select", "r"], ["off"]]);
  stopSelect();
  stopOff();
  ipc.emit(SELECT, "q");
  ipc.emit(OFF);
  assert.equal(heard.length, 2);
  assert.equal(ipc.listeners.get(SELECT).length + ipc.listeners.get(OFF).length, 0);
});

// exposures lists each exposeInMainWorld call in a preload source as
// "<name>:<value>", and each other use of ipcRenderer.
function exposures(text) {
  const sf = ts.createSourceFile("bridge.ts", text, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const found = [];
  const visit = (node) => {
    if (ts.isCallExpression(node) && node.expression.getText(sf) === "contextBridge.exposeInMainWorld") {
      found.push(node.arguments.map((a) => a.getText(sf)).join(":"));
      return;
    }
    if (ts.isIdentifier(node) && node.text === "ipcRenderer" && !ts.isImportSpecifier(node.parent)) {
      found.push(`ipcRenderer:${node.parent.getText(sf)}`);
    }
    ts.forEachChild(node, visit);
  };
  visit(sf);
  return found;
}

test("the preload exposes makeBridge(ipcRenderer) under the bridge's name, once, and only on an http: page", () => {
  const text = readFileSync(join(root, "src/preload/bridge.ts"), "utf8");
  assert.deepEqual(exposures(text), ["BRIDGE_NAME:makeBridge(ipcRenderer)"]);
  assert.equal(BRIDGE_NAME, "bunki");
  assert.match(text, /if \(page\.location\?\.protocol === "http:"\) \{\n\s+contextBridge\.exposeInMainWorld/);
  const plants = [
    text.replace("makeBridge(ipcRenderer)", "ipcRenderer"),
    text.replace("makeBridge(ipcRenderer));", "makeBridge(ipcRenderer));\n  contextBridge.exposeInMainWorld(\"ipc\", ipcRenderer);"),
    text.replace("makeBridge(ipcRenderer)", "{ ...makeBridge(ipcRenderer), send: ipcRenderer.send }"),
  ];
  for (const p of plants) {
    assert.notDeepEqual(exposures(p), ["BRIDGE_NAME:makeBridge(ipcRenderer)"], p);
  }
});
