// What bunki knows about macOS's notification permission
// (src/shared/permission.ts), run by hand against a fake macOS and clock: when
// it reads and asks, what the window says, and what a due notification does.
import { test } from "node:test";
import assert from "node:assert/strict";
import { ASKING_MS, MacPermission, READ_MS } from "../src/shared/permission.ts";

// rig is a MacPermission on a fake macOS. r.reading is what a read answers at
// once; null holds the answer in r.reads. Each request waits in r.asks.
function rig({ reading = "not_asked", missing = false } = {}) {
  let now = 0;
  let next = 1;
  const timers = new Map();
  const r = {
    reading,
    reads: [],
    readCount: 0,
    asks: [],
    lines: [],
    answers: [],
    advance(ms) {
      now += ms;
      for (const [id, t] of [...timers.entries()].sort((a, b) => a[1].at - b[1].at)) {
        if (t.at <= now && timers.delete(id)) {
          t.fn();
        }
      }
    },
    verdict() {
      let got;
      r.p.check((v) => {
        got = v;
      });
      return got;
    },
  };
  const mac = {
    read(fn) {
      r.readCount++;
      if (r.reading === null) {
        r.reads.push(fn);
      } else {
        fn(r.reading);
      }
    },
    ask: (fn) => r.asks.push(fn),
  };
  r.p = new MacPermission({
    mac: missing ? null : mac,
    clock: {
      now: () => now,
      set(fn, ms) {
        const id = next++;
        timers.set(id, { at: now + ms, fn });
        return id;
      },
      clear: (id) => timers.delete(id),
    },
    onLine: () => r.lines.push(r.p.line),
    onAnswer: (show) => r.answers.push(show),
  });
  return r;
}

test("nothing is read, asked or said before the first workspace page is there", () => {
  const r = rig();
  r.p.look();
  assert.deepEqual([r.readCount, r.asks.length, r.p.line], [0, 0, ""]);
});

test("a notification due before then begins it: the window says macOS is asking, or isn't showing them", () => {
  const r = rig();
  assert.equal(r.verdict(), "keep");
  assert.deepEqual([r.asks.length, r.lines, r.p.line], [1, ["asking"], "asking"]);
  const refused = rig({ reading: "refused" });
  assert.equal(refused.verdict(), "drop");
  assert.deepEqual([refused.lines, refused.p.line], [["not_shown"], "not_shown"]);
  const missing = rig({ missing: true });
  assert.equal(missing.verdict(), "show");
  assert.deepEqual([missing.lines, missing.p.line], [["cant_tell"], "cant_tell"]);
});

test("where notifications are allowed nothing is asked or said, and a due one shows", () => {
  const r = rig({ reading: "allowed" });
  r.p.begin();
  assert.equal(r.verdict(), "show");
  assert.deepEqual([r.asks.length, r.lines, r.p.line], [0, [], ""]);
});

test("macOS is asked once, and while its question is open the window says so and a due notification is kept", () => {
  const r = rig();
  r.p.begin();
  r.p.begin();
  r.p.look();
  assert.equal(r.asks.length, 1);
  // A reading says refused while the question is open.
  r.reading = "refused";
  assert.equal(r.verdict(), "keep");
  assert.equal(r.p.line, "asking");
  assert.deepEqual(r.answers, []);
});

test("Allow takes the line away and lets what was kept show", () => {
  const r = rig();
  r.p.begin();
  r.reading = "allowed";
  r.asks[0](true);
  assert.deepEqual([r.lines, r.answers, r.verdict()], [["asking", ""], [true], "show"]);
});

test("Don't Allow changes the line and drops what is due, until System Settings allows it", () => {
  const r = rig();
  r.p.begin();
  r.reading = "refused";
  r.asks[0](false);
  assert.deepEqual([r.lines, r.answers, r.verdict()], [["asking", "not_shown"], [false], "drop"]);
  r.reading = "allowed";
  r.p.look();
  assert.deepEqual([r.p.line, r.verdict()], ["", "show"]);
  r.reading = "refused";
  r.p.look();
  assert.deepEqual([r.p.line, r.asks.length], ["not_shown", 1]);
});

test("a start after a no says so and asks nothing", () => {
  const r = rig({ reading: "refused" });
  r.p.begin();
  assert.deepEqual([r.p.line, r.asks.length, r.verdict()], ["not_shown", 0, "drop"]);
});

test("a reading that says allowed ends the open question, and the request's own answer after it changes nothing", () => {
  const r = rig();
  r.p.begin();
  r.reading = "allowed";
  assert.equal(r.verdict(), "show");
  r.asks[0](true);
  assert.deepEqual([r.p.line, r.answers], ["", [true]]);
});

test("with no answer the window stops saying macOS is asking after five minutes, and a later answer still counts", () => {
  const r = rig();
  r.p.begin();
  r.reading = "refused";
  r.advance(ASKING_MS - 1);
  assert.equal(r.p.line, "asking");
  r.advance(1);
  assert.deepEqual([r.p.line, r.verdict()], ["not_shown", "keep"]);
  r.reading = "allowed";
  r.asks[0](true);
  assert.deepEqual([r.p.line, r.answers, r.verdict()], ["", [true], "show"]);
});

test("a reading that was made before the answer and comes after it changes nothing", () => {
  const r = rig();
  r.p.begin();
  r.reading = null;
  r.p.look();
  r.asks[0](true);
  r.reads[0]("refused");
  assert.equal(r.p.line, "");
  r.reads[1]("allowed");
  assert.equal(r.p.line, "");
});

test("a reading that doesn't come holds a notification up for two seconds at most", () => {
  const r = rig({ reading: null });
  r.p.begin();
  const got = [];
  r.p.check((v) => got.push(v));
  r.advance(READ_MS - 1);
  assert.deepEqual([got, r.p.line], [[], ""]);
  r.advance(1);
  assert.deepEqual([got, r.p.line], [["show"], "cant_tell"]);
  // The late answer still counts, and tells nobody twice.
  r.reads[1]("refused");
  assert.deepEqual([got, r.p.line], [["show"], "not_shown"]);
  // One slow reading doesn't undo what macOS said before.
  r.p.check((v) => got.push(v));
  r.advance(READ_MS);
  assert.deepEqual([got, r.p.line], [["show", "drop"], "not_shown"]);
});

test("without the native part the window says bunki can't tell, and notifications go on as they did", () => {
  const r = rig({ missing: true });
  assert.equal(r.p.line, "");
  r.p.begin();
  assert.deepEqual([r.p.line, r.verdict(), r.p.failed()], ["cant_tell", "show", false]);
});

test("a failed notification makes bunki read again, unless it can't tell anyway", () => {
  const r = rig({ reading: "allowed" });
  r.p.begin();
  r.reading = "refused";
  assert.equal(r.p.failed(), true);
  assert.equal(r.p.line, "not_shown");
  const silent = rig({ reading: "unknown" });
  silent.p.begin();
  assert.deepEqual([silent.p.line, silent.p.failed()], ["cant_tell", false]);
});
