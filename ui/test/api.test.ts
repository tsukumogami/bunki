import { strict as assert } from "node:assert";
import { test } from "node:test";
import {
  dismissMake,
  FETCH_TIMEOUT_MS,
  getConversation,
  getNeeds,
  getTasks,
  retryRepo,
  TASKS_TIMEOUT_MS,
  UNREADABLE_DISMISS,
  UNREADABLE_RETRY,
  type Fetch,
} from "../src/api";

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

// A conversation read waits FETCH_TIMEOUT_MS and then fails; a task-list
// read waits TASKS_TIMEOUT_MS, longer than the core's own niwa listing, and
// then answers timeout, which the page tells apart from a failure. A needs
// read out of time is still being read: bunki-core can wait for niwa's listing
// before its own 3 seconds begin (bunki#358).
const hungReads = [
  { name: "conversation", read: (f: Fetch) => getConversation(f, "t-a"), waits: FETCH_TIMEOUT_MS, reason: "failed" },
  { name: "needs", read: (f: Fetch) => getNeeds(f, "t-a"), waits: FETCH_TIMEOUT_MS, reason: "reading" },
  { name: "task list", read: getTasks, waits: TASKS_TIMEOUT_MS, reason: "timeout" },
] as const;

for (const h of hungReads) test(`a ${h.name} read the core never answers ends once its timeout is up, and its fetch is aborted`, async (t) => {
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
  void h.read(hung).then((r) => {
    result = r;
  });

  t.mock.timers.tick(h.waits - 1);
  await nextTurn();
  assert.equal(result, null, "the read is still waiting just before the timeout");
  assert.equal(signals.length, 1);
  assert.equal(signals[0]?.aborted, false);

  t.mock.timers.tick(1);
  await nextTurn();
  assert.deepEqual(result, { ok: false, reason: h.reason });
  assert.equal(signals[0]?.aborted, true);
});

test("the task-list read waits longer than the core's niwa listing and outlasts a refresh", () => {
  assert.ok(TASKS_TIMEOUT_MS > 10_000, "longer than the core's 10-second SessionsTimeout");
  assert.ok(FETCH_TIMEOUT_MS < TASKS_TIMEOUT_MS);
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

test("retryRepo posts the repository to the record's path and reads every answer", async () => {
  const asked: { path: string; method: string; body: string }[] = [];
  const answer = (status: number, body: unknown): Fetch =>
    async (input, init) => {
      asked.push({ path: input, method: init?.method ?? "", body: String(init?.body) });
      return new Response(JSON.stringify(body), { status });
    };
  assert.deepEqual(await retryRepo(answer(200, { result: "started", id: "0123456789abcdef" }), "0123456789abcdef", "web"), {
    result: "started",
    id: "0123456789abcdef",
  });
  assert.deepEqual(asked, [{ path: "/api/makes/0123456789abcdef/retry", method: "POST", body: '{"repo":"web"}' }]);
  assert.deepEqual(
    await retryRepo(answer(200, { result: "refused", reason: "already-making", sentence: "S", detail: "D" }), "m1", "web"),
    { result: "refused", reason: "already-making", sentence: "S", detail: "D" },
  );
  assert.deepEqual(await retryRepo(answer(200, { result: "refused", reason: "x" }), "m1", "web"), {
    result: "refused",
    reason: "x",
    sentence: "",
    detail: "",
  });
  assert.deepEqual(await retryRepo(answer(403, { reason: "credential-refused" }), "m1", "web"), { result: "credential" });
  assert.deepEqual(await retryRepo(answer(403, { reason: "origin-refused" }), "m1", "web"), { result: "not-sent" });
  assert.deepEqual(await retryRepo(answer(400, { reason: "bad-request", field: "repo" }), "m1", "web"), { result: "not-sent" });
  assert.deepEqual(await retryRepo(answer(404, { reason: "unknown-make" }), "m1", "web"), { result: "not-sent" });
  assert.deepEqual(await retryRepo(answer(200, { result: "odd" }), "m1", "web"), { result: "unreadable", sentence: UNREADABLE_RETRY });
  assert.deepEqual(await retryRepo(answer(500, "boom"), "m1", "web"), { result: "unreadable", sentence: UNREADABLE_RETRY });
  const broken: Fetch = async () => {
    throw new TypeError("network down");
  };
  assert.deepEqual(await retryRepo(broken, "m1", "web"), { result: "unreadable", sentence: UNREADABLE_RETRY });
});

test("dismissMake sends DELETE to the record's path with no body and reads every answer", async () => {
  const asked: { path: string; method: string; body: unknown }[] = [];
  const answer = (status: number, body: unknown): Fetch =>
    async (input, init) => {
      asked.push({ path: input, method: init?.method ?? "", body: init?.body });
      return new Response(JSON.stringify(body), { status });
    };
  assert.deepEqual(await dismissMake(answer(200, { result: "dismissed" }), "0123456789abcdef"), { result: "dismissed" });
  assert.deepEqual(asked, [{ path: "/api/makes/0123456789abcdef", method: "DELETE", body: undefined }]);
  assert.deepEqual(
    await dismissMake(answer(200, { result: "refused", reason: "already-making", sentence: "S", detail: "" }), "m1"),
    { result: "refused", reason: "already-making", sentence: "S", detail: "" },
  );
  assert.deepEqual(await dismissMake(answer(403, { reason: "credential-refused" }), "m1"), { result: "credential" });
  assert.deepEqual(await dismissMake(answer(404, { reason: "unknown-make" }), "m1"), { result: "not-sent" });
  assert.deepEqual(await dismissMake(answer(200, {}), "m1"), { result: "unreadable", sentence: UNREADABLE_DISMISS });
});
