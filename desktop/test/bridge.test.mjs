// The preload's bridge (src/preload/api.ts and bridge.ts): bunki-core's
// page gets exactly seven functions and never the IPC, and the tool-check
// page, through src/preload/setup.ts, gets recheck alone. makeBridge runs here
// against a fake IPC; bridge.ts is read with the TypeScript parser, since
// it imports electron, and must expose makeBridge(ipcRenderer) under the
// bridge's name and nothing else, and only on a page served over http:.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript";
import { makeBridge, makeSetupBridge } from "../src/preload/api.ts";
import { ASK_NOTIFY_LINE, BRIDGE_KEYS, BRIDGE_NAME, GITHUB_SIGN_IN, LISTED, NOTIFY_LINE, OBSERVE, RECHECK, SELECT, SETUP_RECHECK } from "../src/shared/channels.ts";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");

// fakeIpc records what the bridge sends and lets the test play the main
// process.
function fakeIpc(line = "") {
  const sent = [];
  const listeners = new Map();
  return {
    sent,
    listeners,
    send(channel, value) {
      sent.push([channel, value]);
    },
    async invoke(...args) {
      sent.push(args);
      return args[0] === ASK_NOTIFY_LINE ? line : { answer: args[0] };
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

// shape fails unless the bridge is exactly the seven functions.
function shape(bridge) {
  const keys = Object.keys(bridge).sort();
  assert.deepEqual(keys, [...BRIDGE_KEYS]);
  for (const k of keys) {
    assert.equal(typeof bridge[k], "function", k);
  }
}

test("the bridge is exactly seven functions", () => {
  assert.equal(BRIDGE_KEYS.length, 7);
  shape(makeBridge(fakeIpc()));
  assert.throws(() => shape({ ...makeBridge(fakeIpc()), ipc: fakeIpc() }), "a planted extra key fails the shape");
  assert.throws(() => shape({ ...makeBridge(fakeIpc()), send: () => {} }), "a planted send fails the shape");
});

test("the page's batches and listings go on their channels as they are", async () => {
  const ipc = fakeIpc("off");
  const bridge = makeBridge(ipc);
  bridge.observe({ v: 1, needs: [] });
  bridge.listed(["a"]);
  assert.equal(await bridge.notifyLine(), "off");
  assert.deepEqual(ipc.sent, [[OBSERVE, { v: 1, needs: [] }], [LISTED, ["a"]], [ASK_NOTIFY_LINE]]);
});

test("a listener hears only what it expects, never the IPC event, and unsubscribes", () => {
  const ipc = fakeIpc();
  const bridge = makeBridge(ipc);
  const heard = [];
  const stopSelect = bridge.onSelect((...args) => heard.push(["select", ...args]));
  const stopLine = bridge.onNotifyLine((...args) => heard.push(["line", ...args]));
  ipc.emit(SELECT, "r");
  ipc.emit(SELECT, { id: "r" });
  ipc.emit(NOTIFY_LINE, "asking", "extra");
  ipc.emit(NOTIFY_LINE, true);
  assert.deepEqual(heard, [["select", "r"], ["line", "asking"]]);
  stopSelect();
  stopLine();
  ipc.emit(SELECT, "q");
  ipc.emit(NOTIFY_LINE, "off");
  assert.equal(heard.length, 2);
  assert.equal(ipc.listeners.get(SELECT).length + ipc.listeners.get(NOTIFY_LINE).length, 0);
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

test("recheck asks on its channel with no argument, whatever the page passes, and bunki-core's page is told nothing", async () => {
  const ipc = fakeIpc();
  assert.equal(await makeBridge(ipc).recheck({ launchEnv: "x" }, "y"), undefined);
  assert.deepEqual(await makeSetupBridge(ipc).recheck({ launchEnv: "x" }), { answer: SETUP_RECHECK });
  assert.deepEqual(ipc.sent, [[RECHECK], [SETUP_RECHECK]]);
});

test("githubSignIn asks on its channel with no argument, whatever the page passes, and gives back the answer", async () => {
  assert.equal(GITHUB_SIGN_IN, "bunki:github-sign-in");
  const ipc = fakeIpc();
  assert.deepEqual(await makeBridge(ipc).githubSignIn({ host: "example.invalid" }, "y"), { answer: GITHUB_SIGN_IN });
  assert.deepEqual(ipc.sent, [[GITHUB_SIGN_IN]]);
  const refusing = { ...fakeIpc(), invoke: async () => Promise.reject(new Error("refused")) };
  await assert.rejects(makeBridge(refusing).githubSignIn(), /refused/);
});

test("a recheck the main process refuses rejects on both pages", async () => {
  const ipc = { ...fakeIpc(), invoke: async () => Promise.reject(new Error("refused")) };
  await assert.rejects(makeBridge(ipc).recheck(), /refused/);
  await assert.rejects(makeSetupBridge(ipc).recheck(), /refused/);
});

test("the tool-check page's preload exposes recheck and nothing else, and only on that page's file", () => {
  assert.deepEqual(Object.keys(makeSetupBridge(fakeIpc())), ["recheck"]);
  const text = readFileSync(join(root, "src/preload/setup.ts"), "utf8");
  assert.deepEqual(exposures(text), ["BRIDGE_NAME:makeSetupBridge(ipcRenderer)"]);
  assert.match(text, /protocol === "file:" && .*endsWith\("\/pages\/tool-check\.html"\) === true\) \{\n\s+contextBridge\.exposeInMainWorld/);
  const planted = text.replace("makeSetupBridge(ipcRenderer)", "{ ...makeSetupBridge(ipcRenderer), send: ipcRenderer.send }");
  assert.notDeepEqual(exposures(planted), ["BRIDGE_NAME:makeSetupBridge(ipcRenderer)"]);
});
