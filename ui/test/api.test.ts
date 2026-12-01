import { strict as assert } from "node:assert";
import { test } from "node:test";
import { getConversation, getTasks, type Fetch } from "../src/api";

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
