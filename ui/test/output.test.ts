// What the Output tab reads and says of one call.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { CALL_STATUSES, callPath, getCall, heldWords, inputBlocks, leftOutWords, resultPieces, SENTENCES, sizeWords, statusSentence, type CallText, type OutputWords } from "../src/output";

const doc: CallText = { schema: "bunki.call/v1", session: "s 1", call: "c1", status: "no_result", input: { parts: [] } };

function answering(body: unknown, status = 200) {
  const asked: string[] = [];
  const fetchFn = (path: string) => {
    asked.push(path);
    return Promise.resolve(new Response(typeof body === "string" ? body : JSON.stringify(body), { status }));
  };
  return { asked, fetchFn };
}

test("a call is asked for by its session, and an agent's by the agent too", async () => {
  assert.equal(callPath("s 1", "c1"), "/api/tasks/s%201/calls/c1");
  assert.equal(callPath("s1", "c1", "a&b"), "/api/tasks/s1/calls/c1?agent=a%26b");
  const core = answering(doc);
  assert.deepEqual(await getCall(core.fetchFn, "s 1", "c1"), { ok: true, doc });
  assert.deepEqual(core.asked, ["/api/tasks/s%201/calls/c1"]);
});

test("an answer for another call, session or agent is no answer", async () => {
  for (const other of [{ call: "c2" }, { session: "s2" }, { agent: "a1" }, { schema: "bunki.steps/v1" }, { status: undefined }]) {
    assert.deepEqual(await getCall(answering({ ...doc, ...other }).fetchFn, "s 1", "c1"), { ok: false, reason: "lost" }, JSON.stringify(other));
  }
  assert.deepEqual(await getCall(answering(doc).fetchFn, "s 1", "c1", "a1"), { ok: false, reason: "lost" });
  assert.deepEqual(await getCall(answering("nothing", 500).fetchFn, "s 1", "c1"), { ok: false, reason: "lost" });
  assert.deepEqual(await getCall(answering("no such agent", 404).fetchFn, "s 1", "c1", "a1"), { ok: false, reason: "gone" });
});

test("each reason has its sentence, and one the page doesn't know a plain one", () => {
  const said = CALL_STATUSES.map((s) => statusSentence(s, "done", true));
  assert.deepEqual(said, [undefined, SENTENCES.noResult, SENTENCES.recordGone, SENTENCES.notInRecord, SENTENCES.unreadable]);
  assert.equal(statusSentence("a_later_word", "done", true), SENTENCES.unknown);
  assert.equal(statusSentence("no_result", "running", true), SENTENCES.running);
  assert.equal(statusSentence("no_result", "running", false), SENTENCES.noResult, "a session that isn't at work runs nothing");
  assert.equal(statusSentence("no_result", "background", true), SENTENCES.background);
});

test("a count of bytes is never said larger than it is", () => {
  const cases: [number, string][] = [[1, "1 byte"], [1023, "1023 bytes"], [1024, "1 KB"], [10_239, "9.9 KB"], [1_048_575, "1023 KB"], [1_992_294, "1.8 MB"]];
  for (const [bytes, words] of cases) {
    assert.equal(sizeWords(bytes), words);
  }
  assert.equal(leftOutWords(2048), "2 KB left out here");
});

test("a change's lines have their signs, and each edit a box of its own", () => {
  const blocks = inputBlocks(
    [
      { label: "file", text: "reader/rows", left_out: 0 },
      { label: "removed", text: "stop\nhere\n", left_out: 0 },
      { label: "added", text: "count it\n\ngo on", left_out: 0 },
      { label: "removed", text: "", left_out: 0 },
      { label: "added", text: "one more", left_out: 0 },
    ],
    { text: "Changed" },
  );
  assert.deepEqual(blocks, [
    { label: "File", pieces: [{ text: "reader/rows" }] },
    { pieces: [{ text: "- stop\n- here" }, { text: "+ count it\n+ \n+ go on" }] },
    { pieces: [{ text: "+ one more" }] },
  ]);
});

test("what follows a gap isn't paired with the lines before it", () => {
  const blocks = inputBlocks(
    [
      { label: "removed", text: "a", tail: "z", left_out: 5000 },
      { label: "added", text: "b", left_out: 0 },
    ],
    { text: "" },
  );
  assert.deepEqual(blocks, [{ pieces: [{ text: "- a" }, { leftOut: 5000 }, { text: "- z" }] }, { pieces: [{ text: "+ b" }] }]);
});

test("what the title says in full isn't said again", () => {
  const kept = (label: string, text: string, words: OutputWords, left_out = 0) => inputBlocks([{ label, text, left_out }], words).length === 1;
  const ran = { text: "Ran the import tests" };
  assert.equal(kept("description", "Ran the import tests", ran), false);
  assert.equal(kept("description", "Run the import tests", ran), false, "the title has its first word in the past");
  assert.ok(kept("command", "Run the import tests", ran), "only a description is written so");
  assert.ok(kept("description", "Run the import tests", { text: "Run the import tests again" }));
  assert.ok(kept("description", "Ran the import tests", ran, 9));
  assert.ok(kept("description", "Ran the import tests again", ran));
  const inside = { text: "Changed", file: "reader/rows" };
  assert.equal(kept("file", "/made-up/reader/rows", inside), false);
  assert.equal(kept("file", "reader/rows", inside), false);
  assert.ok(kept("file", "/made-up/my-reader/rows", inside), "another file whose path only ends alike");
  assert.ok(kept("file", "/elsewhere/rows", { text: "Changed", file: "rows" }), "a file outside the session's folder is named by its last part alone");
  assert.ok(kept("file", "/made-up/reader/rows", { text: "Changed" }));
  assert.deepEqual(inputBlocks([{ label: "some_field", text: "x", left_out: 0 }], { text: "" }), [{ label: "some_field", pieces: [{ text: "x" }] }]);
});

test("a long result has its beginning, what is left out, and its end", () => {
  const result = { head: "first", tail: "last", left_out: 9, images: 0, others: 0, rest_gone: false };
  assert.deepEqual(resultPieces(result), [{ text: "first" }, { leftOut: 9 }, { text: "last" }]);
  assert.deepEqual(resultPieces({ ...result, head: "", tail: "", left_out: 0 }), []);
});

test("an image is named, and so is what bunki can't show", () => {
  assert.deepEqual(heldWords({ images: 0, others: 0 }), []);
  assert.equal(heldWords({ images: 1, others: 1 }).length, 2);
  assert.match(heldWords({ images: 3, others: 0 })[0] ?? "", /3 images/);
});
