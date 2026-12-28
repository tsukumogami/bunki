// The loader of bunki's native part for macOS (src/main/macnotify.ts), and on
// a Mac the part itself (native/mac-notify.m), built here with a stand-in for
// macOS's answers: none of these tests asks macOS for anything a person sees.
import { test } from "node:test";
import assert from "node:assert/strict";
import { execFile, execFileSync } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { loadMacNotify, macNotify } from "../src/main/macnotify.ts";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const skip = process.platform === "darwin" ? false : "the native part is only for macOS";

test("a native part that is missing, or isn't one, loads as none", () => {
  const dir = mkdtempSync(join(tmpdir(), "bunki-native-"));
  try {
    const path = join(dir, "mac-notify.node");
    assert.equal(loadMacNotify(path), null);
    writeFileSync(path, "not a program");
    assert.equal(loadMacNotify(path), null);
  } finally {
    rmSync(dir, { recursive: true });
  }
  assert.equal(macNotify({}), null);
  assert.equal(macNotify({ read: () => {}, ask: "no" }), null);
});

test("what the native part answers is checked, and a call that throws answers with nothing", () => {
  const got = [];
  const answering = (word) => macNotify({ read: (fn) => fn(word), ask: (fn) => fn(word) });
  for (const word of ["not_asked", "allowed", "odd", undefined]) {
    answering(word).read((r) => got.push(r));
    answering(word).ask((a) => got.push(a));
  }
  const throws = () => {
    throw new Error("no");
  };
  const broken = macNotify({ read: throws, ask: throws });
  broken.read((r) => got.push(r));
  broken.ask((a) => got.push(a));
  assert.deepEqual(got, ["not_asked", false, "allowed", true, "unknown", false, "unknown", false, "unknown", false]);
});

// run runs a script in a Node of its own with the part at built, and gives
// what it printed; it fails when the script crashes or is still there after
// 20 seconds.
function run(built, script, env = {}) {
  const path = JSON.stringify(join(root, "build/native", built, "mac-notify.node"));
  const load = `const mod = { exports: {} }; process.dlopen(mod, ${path}); const { read, ask } = mod.exports;`;
  return new Promise((resolve, reject) => {
    execFile(process.execPath, ["-e", load + script], { env: { ...process.env, ...env }, timeout: 20_000 }, (err, stdout) => (err === null ? resolve(stdout) : reject(err)));
  });
}

test("the native part answers once, late or never, and holds up no quit", { skip }, async () => {
  execFileSync(join(root, "scripts/build-native.sh"), ["stand-in"], { stdio: "pipe" });
  const wait = "setTimeout(() => {}, 1000);";
  const late = { STAND_IN_WORD: "allowed", STAND_IN_MS: "200" };
  const worker = `
    const { Worker } = require("node:worker_threads");
    const w = new Worker(${JSON.stringify(`const mod = { exports: {} }; process.dlopen(mod, ${JSON.stringify(join(root, "build/native/stand-in/mac-notify.node"))}); mod.exports.ask(() => {}); require("node:worker_threads").parentPort.postMessage("asked"); setInterval(() => {}, 1000);`)}, { eval: true });
    w.on("message", () => w.terminate().then(() => setTimeout(() => console.log("alive"), 800)));`;
  const [once, never, quit, gone, wrong] = await Promise.all([
    run("stand-in", `ask((w) => console.log("ask", w)); read((w) => console.log("read", w)); console.log("returned"); ${wait}`, late),
    run("stand-in", `ask((w) => console.log(w)); read((w) => console.log(w)); console.log("returned");`),
    // The program ends before the answer comes.
    run("stand-in", `ask((w) => console.log(w)); console.log("returned"); setTimeout(() => process.exit(0), 195);`, late),
    // The JavaScript that asked is gone when the answer comes, and the program isn't.
    run("stand-in", worker, late),
    run("stand-in", `for (const bad of [[], [1]]) { try { read(...bad); } catch (e) { console.log(e.name); } }`),
  ]);
  assert.deepEqual(once.trim().split("\n").sort(), ["ask allowed", "read allowed", "returned"]);
  assert.equal(once.split("\n")[0], "returned", "neither call waits for the answer");
  assert.equal(never, "returned\n");
  assert.match(quit, /^returned\n(allowed\n)?$/);
  assert.equal(gone, "alive\n");
  assert.equal(wrong, "TypeError\nTypeError\n");
});

test("the part as it ships reads unknown in a program that isn't an app, and doesn't crash it", { skip }, async () => {
  const arch = process.arch === "arm64" ? "arm64" : "x64";
  execFileSync(join(root, "scripts/build-native.sh"), [arch], { stdio: "pipe" });
  assert.equal(await run(arch, `read((w) => console.log(w)); setTimeout(() => {}, 1000);`), "unknown\n");
});
