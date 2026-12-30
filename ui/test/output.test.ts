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
  assert.equal(statusSentence("record_gone", "done", true, true), SENTENCES.agentRecordGone, "an agent's record isn't the session's");
  assert.equal(statusSentence("no_result", "done", true, true), SENTENCES.agentNoResult);
  assert.equal(statusSentence("no_result", "background", true, true), SENTENCES.agentBackground);
  assert.equal(statusSentence("not_in_record", "done", true, true), SENTENCES.agentNotInRecord);
  assert.equal(statusSentence("no_result", "running", true, true), SENTENCES.running);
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

// blocksOf is inputBlocks for a change, whose two sides have signs.
const blocksOf = (parts: Parameters<typeof inputBlocks>[0], words: OutputWords) => inputBlocks(parts, words, "change");

test("a change's lines have their signs, and each edit a box of its own", () => {
  const blocks = blocksOf(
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
  const blocks = blocksOf(
    [
      { label: "removed", text: "a", tail: "z", left_out: 5000 },
      { label: "added", text: "b", left_out: 0 },
    ],
    { text: "" },
  );
  assert.deepEqual(blocks, [{ pieces: [{ text: "- a" }, { leftOut: 5000 }, { text: "- z" }] }, { pieces: [{ text: "+ b" }] }]);
});

test("what the title says in full isn't said again", () => {
  const kept = (label: string, text: string, words: OutputWords, left_out = 0) => blocksOf([{ label, text, left_out }], words).length === 1;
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
  assert.deepEqual(blocksOf([{ label: "some_field", text: "x", left_out: 0 }], { text: "" }), [{ label: "some_field", pieces: [{ text: "x" }] }]);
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

test("the sentences say what they should", () => {
  assert.deepEqual(SENTENCES, {
    reading: "Reading the output.",
    arrived: "The output is shown.",
    running: "Still running. The output shows here when it ends.",
    background: "It went on in the background, and its output isn't in the session's record.",
    agentBackground: "It went on in the background, and its output isn't in the agent's record.",
    noResult: "No output is in the session's record.",
    agentNoResult: "No output is in the agent's record.",
    empty: "It gave no output.",
    recordGone: "This session's record is no longer on this computer, so the output can't be shown.",
    agentRecordGone: "This agent's record is no longer on this computer, so the output can't be shown.",
    notListed: "This session is no longer listed, so the output can't be shown.",
    agentNotListed: "This agent or its session is no longer listed, so the output can't be shown.",
    notInRecord: "This output is no longer in the session's record.",
    agentNotInRecord: "This output is no longer in the agent's record.",
    restGone: "The rest of this output is no longer on this computer.",
    unreadable: "bunki couldn't read this output.",
    unknown: "bunki can't show this output.",
    lost: "The connection to bunki is lost, so this may have changed.",
    lostEmpty: "The connection to bunki is lost, so the output can't be read now.",
  });
  assert.equal(heldWords({ images: 0, others: 1 })[0], "It gave something else that bunki can't show.");
  assert.equal(heldWords({ images: 1, others: 2 })[1], "It gave 2 other things that bunki can't show.");
  assert.equal(sizeWords(1024 * 1024), "1 MB");
  assert.equal(leftOutWords(1), "1 byte left out here");
});

test("a given text that's cut has its gap and its end, and only two neighbours share a box", () => {
  const words = { text: "" };
  const part = (label: string, text: string) => ({ label, text, left_out: 0 });
  assert.deepEqual(blocksOf([{ label: "content", text: "a", tail: "z", left_out: 1 }], words), [{ label: "Content", pieces: [{ text: "a" }, { leftOut: 1 }, { text: "z" }] }]);
  assert.deepEqual(blocksOf([part("removed", "a"), { label: "added", text: "b", tail: "c", left_out: 7 }], words), [{ pieces: [{ text: "- a" }, { text: "+ b" }, { leftOut: 7 }, { text: "+ c" }] }]);
  const count = (...labels: string[]) => blocksOf(labels.map((l, i) => part(l, `${i}`)), words).length;
  assert.equal(count("removed", "other", "added"), 3);
  assert.equal(count("removed", "added", "added"), 2);
  assert.deepEqual(blocksOf([part("added", "\n")], words), [{ pieces: [{ text: "+ " }] }]);
  assert.deepEqual(blocksOf([part("pattern", "a"), part("description", "b")], words).map((b) => b.label), ["Pattern", "Description"]);
});

test("a read ends with its signal, and waits for as long as bunki-core may take", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  let inner: AbortSignal | undefined;
  const fetchFn = (_: string, init?: RequestInit) => {
    inner = init?.signal ?? undefined;
    return new Promise<Response>(() => {});
  };
  const end = new AbortController();
  void getCall(fetchFn, "s1", "c1", undefined, end.signal);
  t.mock.timers.tick(10_500);
  assert.equal(inner?.aborted, false, "past bunki-core's own 10 seconds");
  end.abort();
  assert.equal(inner?.aborted, true);
});

test("a refused read doesn't say that the record is gone", async () => {
  const refused = { error: "credential-refused", reason: "credential-refused", code: "credential-refused" };
  const r = await getCall(answering(refused, 403).fetchFn, "s1", "c1");
  assert.ok(!r.ok && r.reason !== "gone");
});

test("another tool's field shows under its own name, whatever that is", () => {
  for (const label of ["added", "removed", "constructor", "toString", "valueOf", "__proto__"]) {
    for (const kind of ["other", "command", "read", "agent"] as const) {
      assert.deepEqual(inputBlocks([{ label, text: "a\nb", left_out: 0 }], { text: "" }, kind), [{ label, pieces: [{ text: "a\nb" }] }], `${kind} ${label}`);
    }
  }
  assert.deepEqual(blocksOf([{ label: "constructor", text: "a", left_out: 0 }], { text: "" }), [{ label: "constructor", pieces: [{ text: "a" }] }]);
});

test("blank lines and spaces at a text's ends are kept", () => {
  const part = (label: string, text: string) => ({ label, text, left_out: 0 });
  assert.deepEqual(blocksOf([part("removed", "\n  a\n\n\n"), part("added", "  b  \n\n")], { text: "" }), [{ pieces: [{ text: "- \n-   a\n- \n- " }, { text: "+   b  \n+ " }] }]);
  assert.deepEqual(blocksOf([part("pattern", "  foo "), part("content", "\n  a\n\n")], { text: "" }).map((b) => b.pieces), [[{ text: "  foo " }], [{ text: "\n  a\n\n" }]]);
  const result = { head: "\n\n", tail: "", left_out: 0, images: 0, others: 0, rest_gone: false };
  assert.deepEqual(resultPieces(result), [{ text: "\n\n" }], "a call that gave blank lines gave something");
  assert.deepEqual(resultPieces({ ...result, head: "  a\n\n", tail: "\n  z \n", left_out: 3 }), [{ text: "  a\n\n" }, { leftOut: 3 }, { text: "\n  z \n" }]);
});
