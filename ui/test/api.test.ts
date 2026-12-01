import { strict as assert } from "node:assert";
import { test } from "node:test";
import { FETCH_TIMEOUT_MS, getConversation, getTasks, type Fetch } from "../src/api";

function respond(status: number, body: unknown): Fetch {
  return async () => new Response(JSON.stringify(body), { status });
}

test("getTasks returns the task list", async () => {
  const r = await getTasks(respond(200, { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: [] }));
  if (!r.ok) {
    throw new Error(`the read failed: ${r.reason}`);
  }
  assert.equal(r.value.mode, "listing");
});

test("a document with another schema is a failed read", async () => {
  const r = await getTasks(respond(200, { schema: "something/v9" }));
  assert.deepEqual(r, { ok: false, reason: "failed" });
});

test("a server error or a network error is a failed read", async () => {
  assert.deepEqual(await getTasks(respond(503, "busy")), { ok: false, reason: "failed" });
  const broken: Fetch = async () => {
    throw new TypeError("network down");
  };
  assert.deepEqual(await getTasks(broken), { ok: false, reason: "failed" });
});

test("a 404 conversation means the task is gone", async () => {
  assert.deepEqual(await getConversation(respond(404, "gone"), "t1"), { ok: false, reason: "gone" });
});

test("getConversation asks for the task's own path, relative to the page", async () => {
  let asked = "";
  const fetchFn: Fetch = async (input) => {
    asked = input;
    return new Response(JSON.stringify({ schema: "bunki.conversation/v1" }), { status: 200 });
  };
  const r = await getConversation(fetchFn, "a/b c");
  assert.equal(r.ok, true);
  assert.equal(asked, "/api/tasks/a%2Fb%20c/conversation");
});

// nextTurn lets every pending promise run; setImmediate isn't mocked.
function nextTurn(): Promise<void> {
  return new Promise<void>((resolve) => setImmediate(resolve));
}

test("a read the core never answers fails once the timeout is up, and its fetch is aborted", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const signals: AbortSignal[] = [];
  // Never settles and ignores the abort, like a core that took the request
  // and went quiet.
  const hung: Fetch = (_input, init) => {
    if (init?.signal) {
      signals.push(init.signal);
    }
    return new Promise<Response>(() => {});
  };
  let result: unknown = null;
  void getTasks(hung).then((r) => {
    result = r;
  });

  t.mock.timers.tick(FETCH_TIMEOUT_MS - 1);
  await nextTurn();
  assert.equal(result, null, "the read is still waiting just before the timeout");
  assert.equal(signals.length, 1);
  assert.equal(signals[0]?.aborted, false);

  t.mock.timers.tick(1);
  await nextTurn();
  assert.deepEqual(result, { ok: false, reason: "failed" });
  assert.equal(signals[0]?.aborted, true);
});

test("a read that gets an answer clears its timer, so its fetch is never aborted later", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const signals: AbortSignal[] = [];
  const fetchFn: Fetch = async (_input, init) => {
    if (init?.signal) {
      signals.push(init.signal);
    }
    return new Response(JSON.stringify({ schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: [] }), {
      status: 200,
    });
  };
  const r = await getTasks(fetchFn);
  assert.equal(r.ok, true);

  t.mock.timers.tick(FETCH_TIMEOUT_MS * 2);
  await nextTurn();
  assert.equal(signals.length, 1);
  assert.equal(signals[0]?.aborted, false);
});
