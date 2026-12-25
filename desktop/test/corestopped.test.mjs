// Unit tests for the stopped-core page's words, run under plain Node with
// `npm test`; Node strips the types from the .ts module it imports.
import { test } from "node:test";
import assert from "node:assert/strict";
import { describeCoreStopped } from "../src/shared/corestopped.ts";

const base = { port: 7471, startTimeoutMs: 5000, exitCode: null, signal: null, lastErrorLine: "" };

test("a bunki-core that exited before starting shows its exit status and last error line", () => {
  const text = describeCoreStopped({
    ...base,
    kind: "start-failed",
    exitCode: 3,
    lastErrorLine: "bunki-core: something broke",
  });
  assert.equal(text.heading, "bunki-core didn't start");
  assert.ok(text.lines.includes("bunki-core exited with status 3."), text.lines.join("\n"));
  assert.equal(text.errorLine, "bunki-core: something broke");
});

test("an error line holding HTML is kept as literal text", () => {
  const line = `bunki-core: <img src=x onerror="alert(1)"> &amp; <b>bold</b>`;
  const text = describeCoreStopped({ ...base, kind: "start-failed", exitCode: 3, lastErrorLine: line });
  assert.equal(text.errorLine, line);
});

test("no error output is said plainly", () => {
  const text = describeCoreStopped({ ...base, kind: "start-failed", exitCode: 2 });
  assert.equal(text.errorLine, null);
  assert.ok(text.lines.includes("It wrote nothing to its error output."), text.lines.join("\n"));
});

test("a bunki-core that printed nothing in time says it was stopped after the start limit", () => {
  const text = describeCoreStopped({ ...base, kind: "start-timeout", signal: "SIGKILL" });
  assert.equal(text.heading, "bunki-core didn't start");
  assert.ok(text.lines.some((l) => l.includes("within 5 seconds")), text.lines.join("\n"));
  assert.ok(text.lines.includes("bunki-core was ended by SIGKILL."), text.lines.join("\n"));
  const longer = describeCoreStopped({ ...base, kind: "start-timeout", startTimeoutMs: 8000, signal: "SIGKILL" });
  assert.ok(longer.lines.some((l) => l.includes("within 8 seconds")), longer.lines.join("\n"));
  const one = describeCoreStopped({ ...base, kind: "start-timeout", startTimeoutMs: 1000, signal: "SIGKILL" });
  assert.ok(one.lines.some((l) => l.includes("within 1 second,")), one.lines.join("\n"));
});

test("a bunki-core that stopped while its page showed says so, with the signal", () => {
  const text = describeCoreStopped({ ...base, kind: "exited", signal: "SIGKILL" });
  assert.equal(text.heading, "bunki-core stopped");
  assert.ok(text.lines.includes("bunki-core was ended by SIGKILL."), text.lines.join("\n"));
});

test("a quit that waits for niwa says so, and that bunki closes by itself", () => {
  const text = describeCoreStopped({ ...base, kind: "cleaning", lastErrorLine: "bunki-core: something else" });
  assert.equal(text.heading, "Waiting for niwa to clean up");
  assert.ok(text.lines.join("\n").includes("when you quit"), text.lines.join("\n"));
  assert.equal(text.errorLine, null, "an unrelated error line shows");
  assert.equal(text.footer, "bunki closes by itself when niwa is done.");
});

test("a busy port names the port as busy", () => {
  const text = describeCoreStopped({
    ...base,
    kind: "busy-port",
    exitCode: 1,
    lastErrorLine: "bunki-core: can't listen on 127.0.0.1 port 7471: listen tcp4 127.0.0.1:7471: bind: address already in use",
  });
  assert.equal(text.heading, "Port 7471 is busy");
  assert.ok(text.lines.some((l) => l.includes("127.0.0.1 port 7471")), text.lines.join("\n"));
});
