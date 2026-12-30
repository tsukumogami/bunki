// How calls become rows and what the rows say (src/callRows.ts), from made-up
// calls in the shape bunki-core gives.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { agentMark, earlierCount, joinCalls, nowWords, rowState, rowWords, runningCalls, soFar, untilChange, type CallRow } from "../src/callRows";
import type { CallFact } from "../src/types";
import { call, change, read } from "./calls";

// says is a run's rows as a person reads them: words, file and state.
function says(calls: CallFact[], live = true): string[] {
  return joinCalls(calls).map((row) => {
    const { text, file } = rowWords(row);
    return [file === undefined ? text : `${text} [${file}]`, rowState(row, live)].filter((s) => s !== "").join(" | ");
  });
}

test("a call alone says what it did and how it ended", () => {
  assert.deepEqual(says([call("command", "Run the import tests", "failed")]), ["Ran the import tests | Failed"]);
  assert.deepEqual(says([call("command", "Ran npm")]), ["Ran npm"]);
  assert.deepEqual(says([call("command", "Drop the table", "denied")]), ["Drop the table | Refused"]);
  assert.deepEqual(says([call("command", "Run the import tests", "stopped")]), ["Run the import tests | Didn't finish"]);
  assert.deepEqual(says([call("command", "Start the server", "background")]), ["Start the server | Sent to the background"]);
  assert.deepEqual(says([call("other", "Used Edit", "unknown")]), ["Used Edit | Can't tell how it ended"]);
  assert.deepEqual(says([read("reader/rows.go")]), ["Read [reader/rows.go]"]);
});

test("a call with no result runs while its session does, and can't be told otherwise", () => {
  const calls = [call("command", "Ran npm", "running"), read("a/b.go", "running"), read("a/c.go")];
  assert.deepEqual(says(calls, true), ["Ran npm | Running", "Read 2 files | Running"]);
  assert.deepEqual(says(calls, false), ["Ran npm | Can't tell how it ended", "Read 2 files | Can't tell how 1 ended"]);
});

test("an agent that runs is working, and one that ended has finished", () => {
  const agent = (state: CallFact["state"], live = true) => {
    const row = joinCalls([call("agent", "check the other readers", state)])[0] as CallRow;
    return [rowState(row, live), agentMark(row, live)];
  };
  assert.deepEqual(agent("running"), ["Working", "working"]);
  assert.deepEqual(agent("running", false), ["Can't tell how it ended", "unknown"]);
  assert.deepEqual(agent("done"), ["Finished", "finished"]);
  assert.deepEqual(agent("unknown"), ["Can't tell how it ended", "unknown"]);
  assert.deepEqual(agent("failed"), ["Failed", "failed"]);
  assert.deepEqual(agent("denied"), ["Refused", "stopped"]);
  assert.deepEqual(agent("stopped"), ["Didn't finish", "stopped"]);
  assert.deepEqual(agent("background"), ["Sent to the background", "unknown"]);
});

test("neighbours that read share a row, neighbours that change share one, and nothing else does", () => {
  assert.deepEqual(says([read("a/1"), read("a/2", "failed"), read("b/3"), read("4")]), ["Read 4 files | 1 failed"]);
  assert.deepEqual(says([read("a/1"), change("a/1"), read("a/1")]), ["Read [a/1]", "Changed [a/1]", "Read [a/1]"]);
  assert.deepEqual(says([read("a/1"), call("command", "Ran npm"), read("a/2")]), ["Read [a/1]", "Ran npm", "Read [a/2]"]);
  assert.deepEqual(says([call("command", "Ran npm"), call("command", "Ran npm")]), ["Ran npm", "Ran npm"]);
  assert.deepEqual(says([call("agent", "one"), call("agent", "two")]), ["one | Finished", "two | Finished"]);
  assert.deepEqual(says([call("other", "Used Edit"), call("other", "Used Edit")]), ["Used Edit", "Used Edit"]);
  assert.deepEqual(says([call("other", "Used Grep"), call("other", "Used Grep", "failed")]), ["Searched in files", "Searched in files | Failed"]);
});

test("a read with no file known joins nothing, before it or after it", () => {
  const blank = () => call("read", "Used Read");
  assert.deepEqual(says([read("a/1"), blank(), read("a/2")]), ["Read [a/1]", "Used Read", "Read [a/2]"]);
  assert.deepEqual(says([blank(), blank()]), ["Used Read", "Used Read"]);
});

test("each file counts once", () => {
  assert.deepEqual(says([read("a/1"), read("a/1", "failed"), read("a/1")]), ["Read [a/1] | 1 failed"]);
  assert.deepEqual(says([change("reader/rows/a"), change("reader/rows/b"), change("reader/rows/a")]), ["Changed [reader/rows] | 2 files"]);
});

test("changed files name the deepest folder they share, and never the session's own", () => {
  assert.deepEqual(says([change("reader/rows/a"), change("reader/cells/b")]), ["Changed [reader] | 2 files"]);
  assert.deepEqual(says([change("reader/a"), change("readers/b")]), ["Changed 2 files"]);
  assert.deepEqual(says([change("a.go"), change("b.go")]), ["Changed 2 files"]);
  // One outside the session's folder comes as its name alone.
  assert.deepEqual(says([change("reader/a"), change("notes.md")]), ["Changed 2 files"]);
  // A file and a folder of the same name aren't the same place.
  assert.deepEqual(says([change("reader/rows"), change("reader/rows/a")]), ["Changed [reader] | 2 files"]);
});

test("a shared row counts how its calls ended, and says Running while one runs", () => {
  const ended = [read("1", "unknown"), read("2", "stopped"), read("3", "denied"), read("4", "failed"), read("5", "failed"), read("6", "background"), read("7")];
  assert.deepEqual(says(ended), ["Read 7 files | 2 failed, 1 refused, 1 didn't finish, 1 sent to the background, can't tell how 1 ended"]);
  assert.deepEqual(says([...ended, read("8", "running")]), ["Read 8 files | Running"]);
  assert.deepEqual(says([read("1", "failed"), read("2", "denied")]), ["Read 2 files | 1 failed, 1 refused"]);
  assert.deepEqual(says([change("a/1"), change("a/2", "failed")]), ["Changed [a] | 2 files, 1 failed"]);
  assert.deepEqual(says([change("a/1"), change("a/2", "running")]), ["Changed [a] | 2 files, running"]);
  assert.deepEqual(says([change("1"), change("2", "failed")]), ["Changed 2 files | 1 failed"]);
});

test("a row keeps its id when more calls join it", () => {
  const first = read("a/1");
  assert.equal(joinCalls([first])[0]?.id, first.id);
  assert.equal(joinCalls([first, read("a/2")])[0]?.id, first.id);
});

test("six rows show whole, and a longer run shows its last five", () => {
  const rows = (n: number) => joinCalls(Array.from({ length: n }, () => call("command", "Ran npm")));
  assert.deepEqual([0, 5, 6, 7, 30].map((n) => earlierCount(rows(n))), [0, 0, 0, 2, 25]);
});

test("the calls at work leave out the background", () => {
  const at = call("command", "Ran npm", "running");
  const found = runningCalls([call("command", "Ran go"), call("command", "Ran make", "background"), at]);
  assert.equal(found.length, 1);
  assert.ok(found[0] === at);
});

test("the last line turns bunki-core's own words and a command's first verb, and leaves the rest as written", () => {
  const now = (c: CallFact) => {
    const { text, file } = nowWords(c);
    return file === undefined ? text : `${text} [${file}]`;
  };
  assert.equal(now(call("command", "Ran npm")), "Running npm");
  assert.equal(now(call("command", "Ran g++")), "Running g++");
  assert.equal(now(call("command", "Ran a command")), "Running a command");
  assert.equal(now(call("other", "Used Edit")), "Using Edit");
  assert.equal(now(call("read", "Used Read")), "Using Read");
  assert.equal(now(call("agent", "Used Agent")), "Using Agent");
  assert.equal(now(read("reader/rows.go")), "Reading [reader/rows.go]");
  assert.equal(now(change("reader/rows.go")), "Changing [reader/rows.go]");
  assert.equal(now(call("command", "Run the import tests")), "Running the import tests");
  assert.equal(now(call("command", "Ran the import tests again")), "Ran the import tests again");
  assert.equal(now(call("command", "Used Grep to find it")), "Used Grep to find it");
  assert.equal(now(call("agent", "Used readers")), "Used readers");
});

test("four tools without a description say what they do, and every other tool keeps its name", () => {
  const now = (c: CallFact) => nowWords(c).text;
  const words = [
    ["Used Grep", "Searched in files", "Searching in files"],
    ["Used Glob", "Looked for files", "Looking for files"],
    ["Used WebSearch", "Searched the web", "Searching the web"],
    ["Used WebFetch", "Asked for a web page", "Asking for a web page"],
    ["Used Edit", "Used Edit", "Using Edit"],
    ["Used GrepX", "Used GrepX", "Using GrepX"],
    ["Used Grep twice", "Used Grep twice", "Using Grep twice"],
  ] as const;
  for (const [about, row, running] of words) {
    assert.deepEqual(says([call("other", about)]), [row]);
    for (const [state, how] of [["failed", "Failed"], ["denied", "Refused"], ["stopped", "Didn't finish"], ["background", "Sent to the background"], ["unknown", "Can't tell how it ended"]] as const) {
      assert.deepEqual(says([call("other", about, state)]), [`${row} | ${how}`]);
    }
    assert.equal(now(call("other", about, "running")), running);
  }
  // A command's own description, and an agent's, may read the same.
  for (const kind of ["command", "agent"] as const) {
    assert.deepEqual(says([call(kind, "Used Grep", "denied")]), ["Used Grep | Refused"]);
    assert.equal(now(call(kind, "Used Grep", "running")), "Used Grep");
  }
});

const START = "2026-12-29T10:00:00Z";
const after = (seconds: number) => Date.parse(START) + seconds * 1000;

test("the time so far is in seconds, then in whole minutes", () => {
  const said: [number, string][] = [
    [0, ""],
    [0.9, ""],
    [1, "1 second so far"],
    [40.9, "40 seconds so far"],
    [59.9, "59 seconds so far"],
    [60, "1 minute so far"],
    [239, "3 minutes so far"],
    [3600, "1 hour so far"],
    [3900, "1 hour 5 minutes so far"],
    [7260, "2 hours 1 minute so far"],
  ];
  for (const [seconds, words] of said) {
    assert.equal(soFar(START, after(seconds)), words, `${seconds}`);
  }
  assert.equal(soFar(undefined, after(40)), "");
  assert.equal(soFar("not a time", after(40)), "");
  assert.equal(soFar(START, after(-40)), "");
});

test("the line wakes when its words change, and not before", () => {
  for (const seconds of [0, 0.4, 1, 40.25, 59.5, 60, 61, 3599.5, 3700]) {
    const now = after(seconds);
    const wait = untilChange(START, now) ?? 0;
    assert.ok(wait > 0, `${seconds}`);
    assert.equal(soFar(START, now + wait - 1), soFar(START, now), `${seconds}`);
    assert.notEqual(soFar(START, now + wait), soFar(START, now), `${seconds}`);
  }
  assert.equal(untilChange(undefined, after(1)), undefined);
  assert.equal(untilChange("not a time", after(1)), undefined);
  // A start still to come has its first word a second after it.
  assert.equal(untilChange(START, after(-3)), 4000);
  // A timer can't be set for longer than some 24 days.
  assert.equal(untilChange(START, after(-1e8)), 60_000);
});
