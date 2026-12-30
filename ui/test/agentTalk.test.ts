// Covers an opened agent's conversation as the page holds it: when it's read,
// how its windows join, what the agent was asked first, and what a read that
// brings nothing says.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { AgentTalk, OneTalk, TALK_POLL_MS, TALK_RETRY_MS } from "../src/agentTalk";
import { agentConversationPath, type AgentWindow, type Fetch } from "../src/api";
import type { Clock } from "../src/poller";
import type { AgentConversation, Item } from "../src/types";

async function flush(): Promise<void> {
  for (let i = 0; i < 8; i++) {
    await new Promise<void>((resolve) => setImmediate(resolve));
  }
}

class FakeClock implements Clock {
  now = 0;
  private timers = new Map<number, { at: number; fn: () => void }>();
  private next = 0;

  get waiting(): number {
    return this.timers.size;
  }

  set(fn: () => void, ms: number): unknown {
    this.timers.set(++this.next, { at: this.now + ms, fn });
    return this.next;
  }

  clear(handle: unknown): void {
    this.timers.delete(handle as number);
  }

  async advance(ms: number): Promise<void> {
    const end = this.now + ms;
    for (;;) {
      const due = [...this.timers.entries()].filter(([, t]) => t.at <= end).sort((a, b) => a[1].at - b[1].at || a[0] - b[0])[0];
      if (due === undefined) {
        break;
      }
      this.timers.delete(due[0]);
      this.now = due[1].at;
      due[1].fn();
      await flush();
    }
    this.now = end;
    await flush();
  }
}

const say = (id: string): Item => ({ id, kind: "message", text: id });
const ask = (id: string): Item => ({ id, kind: "asked", text: `do ${id}` });
const doc = (start: number, end: number, items: Item[], more: Partial<AgentConversation> = {}): AgentConversation => ({
  schema: "bunki.agent/v1",
  task: { id: "one", name: "one" },
  agent: "a",
  status: "ok",
  items,
  start: String(start),
  end: String(end),
  earlier: start > 0,
  ...more,
});
const none = (status: AgentConversation["status"]): AgentConversation => ({ schema: "bunki.agent/v1", task: { id: "one", name: "one" }, agent: "a", status, items: [] });

// Page is the window and the core around an AgentTalk. The test answers each
// request itself, by the window it asks for.
class Page {
  readonly clock = new FakeClock();
  readonly asked: string[] = [];
  refused = 0;
  told = 0;
  private hidden = false;
  private readonly changes = new Set<() => void>();
  private readonly waiting: { path: string; signal: AbortSignal; resolve: (r: Response) => void }[] = [];
  private readonly fetchFn = ((path: string, init: { signal: AbortSignal }) => {
    this.asked.push(path);
    return new Promise<Response>((resolve) => this.waiting.push({ path, signal: init.signal, resolve }));
  }) as unknown as Fetch;

  readonly talk = new AgentTalk(
    this.fetchFn,
    "one",
    "a",
    () => this.refused++,
    {
      hidden: () => this.hidden,
      onChange: (fn) => {
        this.changes.add(fn);
        return () => this.changes.delete(fn);
      },
    },
    this.clock,
  );
  stop = this.talk.watch(() => this.told++);

  // open are the windows asked for and neither answered nor ended.
  open(): string[] {
    return this.waiting.filter((w) => !w.signal.aborted).map((w) => w.path.split("/conversation")[1] ?? "");
  }

  async answer(window: AgentWindow, body: unknown, status = 200): Promise<void> {
    const i = this.waiting.findIndex((w) => w.path === agentConversationPath("one", "a", window) && !w.signal.aborted);
    assert.ok(i >= 0, `a read of ${JSON.stringify(window)} is on its way, of ${JSON.stringify(this.open())}`);
    const [w] = this.waiting.splice(i, 1);
    w?.resolve(new Response(JSON.stringify(body), { status }));
    await flush();
  }

  show(on: boolean): void {
    this.hidden = !on;
    this.changes.forEach((fn) => fn());
  }

  ids(): string[] | undefined {
    return this.talk.get().items?.map((i) => i.id);
  }
}

test("an agent's path names its session, itself and the window", () => {
  assert.equal(agentConversationPath("a/b", "c?d"), "/api/tasks/a%2Fb/agents/c%3Fd/conversation");
  assert.equal(agentConversationPath("a", "b", { before: "12", limit: 500 }), "/api/tasks/a/agents/b/conversation?before=12&limit=500");
});

test("what's recorded shows within 2 seconds", async () => {
  // The rest of the 2 seconds is the read's own.
  assert.ok(TALK_POLL_MS <= 1500);
  const page = new Page();
  assert.equal(page.talk.get().items, null);
  await page.answer({}, doc(0, 10, [ask("first"), say("b")]));
  assert.deepEqual(page.ids(), ["b"]);
  assert.deepEqual(page.talk.get().first, { kind: "known", text: "do first" });
  await page.clock.advance(TALK_POLL_MS);
  await page.answer({ from: "0" }, doc(0, 20, [ask("first"), say("b"), say("c")]));
  assert.deepEqual(page.ids(), ["b", "c"]);
  const { told } = page;
  await page.clock.advance(TALK_POLL_MS);
  await page.answer({ from: "0" }, doc(0, 20, [ask("first"), say("b"), say("c")]));
  assert.equal(page.told, told, "the same answer tells nobody");
});

test("polls never overlap, and a slow one is followed at once", async () => {
  const page = new Page();
  await page.clock.advance(3 * TALK_POLL_MS);
  assert.deepEqual(page.open(), [""]);
  await page.answer({}, doc(0, 10, [ask("first")]));
  assert.deepEqual(page.open(), ["?from=0"]);
});

test("nothing is asked once nobody watches or while the window is hidden", async () => {
  const page = new Page();
  await page.answer({}, doc(0, 10, [ask("first"), say("b")]));
  page.show(false);
  await page.clock.advance(5 * TALK_POLL_MS);
  assert.deepEqual([page.asked.length, page.clock.waiting], [1, 0]);
  page.show(true);
  assert.deepEqual(page.open(), ["?from=0"], "at once when it shows, from where it was");
  assert.deepEqual(page.ids(), ["b"]);
  page.stop();
  assert.deepEqual(page.open(), [], "the read on its way is ended");
  await page.clock.advance(5 * TALK_POLL_MS);
  assert.deepEqual([page.asked.length, page.clock.waiting], [2, 0]);
});

test("the first ask is looked for once when the first window starts later", async () => {
  const page = new Page();
  await page.answer({}, doc(50, 90, [say("y")]));
  assert.deepEqual(page.talk.get().first, { kind: "reading" });
  await page.answer({ before: "50", limit: 500 }, doc(0, 50, [ask("first"), say("b")]));
  assert.deepEqual(page.talk.get().first, { kind: "known", text: "do first" });
  assert.deepEqual(page.ids(), ["y"], "what it read on the way isn't shown");
  assert.equal(page.talk.get().earlier, true);
  await page.clock.advance(TALK_POLL_MS);
  assert.deepEqual(page.open(), ["?from=50"]);
  await page.answer({ from: "50" }, doc(50, 90, [say("y")]));
  assert.deepEqual(page.open(), [], "it isn't looked for again");
});

test("a first ask further back is said to be, until Earlier messages reaches it", async () => {
  const page = new Page();
  await page.answer({}, doc(900, 990, [say("y")]));
  await page.answer({ before: "900", limit: 500 }, doc(40, 900, [say("m")]));
  assert.deepEqual(page.talk.get().first, { kind: "further" });
  page.talk.loadEarlier();
  assert.equal(page.talk.get().earlierState, "loading");
  const asked = page.asked.length;
  page.talk.loadEarlier();
  assert.equal(page.asked.length, asked, "a second press while it loads asks nothing");
  await page.answer({ before: "900" }, doc(0, 900, [ask("first"), say("x")]));
  assert.deepEqual(page.open(), [], "a second press while it loads asks nothing");
  assert.deepEqual(page.ids(), ["x", "y"]);
  const { first, earlier, earlierState } = page.talk.get();
  assert.deepEqual({ first, earlier, earlierState }, { first: { kind: "known", text: "do first" }, earlier: false, earlierState: "idle" });
});

test("a call at work in earlier messages is read again with the rest", async () => {
  const run = (state: "running" | "done"): Item => ({ id: "r", kind: "burst", calls: 1, list: [{ id: "c", kind: "command", about: "Run the tests", state }] });
  const page = new Page();
  await page.answer({}, doc(50, 90, [say("y")]));
  await page.clock.advance(TALK_POLL_MS);
  page.talk.loadEarlier();
  await page.answer({ before: "50" }, doc(0, 50, [ask("first"), run("running")]));
  await page.answer({ from: "50" }, doc(50, 90, [say("y")]));
  assert.deepEqual(page.ids(), ["r", "y"], "an answer asked for before they came takes nothing away");
  const kept = page.talk.get().items?.[1];
  await page.clock.advance(TALK_POLL_MS);
  await page.answer({ from: "0" }, doc(0, 95, [ask("first"), run("done"), say("y")]));
  assert.equal(page.talk.get().items?.[0]?.list?.[0]?.state, "done");
  assert.ok(page.talk.get().items?.[1] === kept, "an item that didn't change is the same one");
});

test("Earlier messages takes the place of the look for the first ask, and the core never gets more than two reads", async () => {
  const page = new Page();
  await page.answer({}, doc(50, 90, [say("y")]));
  await page.clock.advance(TALK_POLL_MS);
  assert.deepEqual(page.open(), ["?before=50&limit=500", "?from=50"]);
  page.talk.loadEarlier();
  assert.deepEqual(page.open(), ["?from=50", "?before=50"]);
  await page.answer({ before: "50" }, doc(20, 50, [say("x")]));
  assert.deepEqual(page.open(), ["?from=50", "?before=20&limit=500"], "then it looks on from there");
  page.talk.loadEarlier();
  await page.answer({ from: "50" }, doc(50, 90, [say("y")]));
  assert.deepEqual(page.open(), ["?before=20"], "a poll's answer doesn't end it");
});

test("Earlier messages that can't be read say so and can be asked again", async () => {
  const page = new Page();
  await page.answer({}, doc(50, 90, [say("y")]));
  page.talk.loadEarlier();
  await page.answer({ before: "50" }, {}, 500);
  assert.equal(page.talk.get().earlierState, "failed");
  page.talk.loadEarlier();
  await page.answer({ before: "50" }, "busy", 503);
  assert.equal(page.talk.get().earlierState, "loading", "busy is asked again first");
  await page.clock.advance(TALK_RETRY_MS);
  await page.answer({ before: "50" }, doc(0, 50, [ask("first")]));
  assert.equal(page.talk.get().earlierState, "idle");
});

test("Earlier messages ended by a hidden window can be pressed again", async () => {
  const page = new Page();
  await page.answer({}, doc(50, 90, [say("y")]));
  page.talk.loadEarlier();
  page.show(false);
  await flush();
  assert.equal(page.talk.get().earlierState, "idle");
  page.show(true);
  page.talk.loadEarlier();
  assert.deepEqual(page.open(), ["?from=50", "?before=50"]);
});

test("a record that was replaced takes the place of everything held", async () => {
  const page = new Page();
  await page.answer({}, doc(50, 90, [say("y")]));
  page.talk.loadEarlier();
  await page.answer({ before: "50" }, doc(0, 50, [ask("first"), say("x")]));
  await page.clock.advance(TALK_POLL_MS);
  await page.answer({ from: "0" }, doc(3, 8, [ask("other"), say("new")]));
  assert.deepEqual(page.ids(), ["other", "new"]);
  assert.deepEqual(page.talk.get().first, { kind: "reading" }, "it's looked for again");

  const pressed = new Page();
  await pressed.answer({}, doc(50, 90, [say("y")]));
  await pressed.clock.advance(TALK_POLL_MS);
  pressed.talk.loadEarlier();
  await pressed.answer({ from: "50" }, doc(3, 8, [say("new")]));
  assert.equal(pressed.talk.get().earlierState, "idle");
  assert.deepEqual(pressed.open(), ["?before=3&limit=500"], "what was read of the former record is ended");
});

test("a stale window before the start does so too", async () => {
  const page = new Page();
  await page.answer({}, doc(50, 90, [say("y")]));
  page.talk.loadEarlier();
  await page.answer({ before: "50" }, doc(3, 8, [say("new")]));
  assert.deepEqual(page.ids(), ["new"]);

  const looking = new Page();
  await looking.answer({}, doc(50, 90, [say("y")]));
  await looking.answer({ before: "50", limit: 500 }, doc(0, 8, [ask("other")]));
  assert.deepEqual(looking.talk.get().first, { kind: "reading" }, "the look takes no other record's first ask");
});

test("each read that brings nothing says why, and keeps what was read", async () => {
  const page = new Page();
  await page.answer({}, doc(0, 10, [ask("first"), say("b")]));
  const said: [string, unknown, number, string | null][] = [
    ["no such agent", {}, 404, "gone"],
    ["no record", none("nothing_recorded"), 200, "nothing"],
    ["can't tell", none("unreadable"), 200, "unreadable"],
    ["another agent's", none("other_agent"), 200, "unreadable"],
    ["failed", {}, 500, "unreadable"],
    ["back", doc(0, 10, [ask("first"), say("b")]), 200, null],
  ];
  for (const [what, body, status, trouble] of said) {
    await page.clock.advance(TALK_POLL_MS);
    await page.answer({ from: "0" }, body, status);
    assert.equal(page.talk.get().trouble, trouble, what);
    assert.deepEqual(page.ids(), ["b"], what);
  }
});

test("busy answers are asked again soon, and count as a failed read only after three", async () => {
  const page = new Page();
  for (let i = 0; i < 3; i++) {
    await page.answer({}, "busy", 503);
    assert.equal(page.talk.get().trouble, null);
    await page.clock.advance(TALK_RETRY_MS);
  }
  await page.answer({}, "busy", 503);
  assert.equal(page.talk.get().trouble, "unreadable");
  await page.clock.advance(TALK_POLL_MS);
  await page.answer({}, doc(0, 10, [ask("first")]));
  await page.clock.advance(TALK_POLL_MS);
  await page.answer({ from: "0" }, "busy", 503);
  assert.equal(page.talk.get().trouble, null, "they're counted anew after an answer");
});

test("a refused read tells the page and asks no more", async () => {
  const page = new Page();
  await page.answer({}, { error: "credential-refused", reason: "credential-refused" }, 403);
  assert.equal(page.refused, 1);
  await page.clock.advance(5 * TALK_POLL_MS);
  assert.equal(page.asked.length, 1);

  const pressed = new Page();
  await pressed.answer({}, doc(50, 90, [say("y")]));
  pressed.talk.loadEarlier();
  await pressed.answer({ before: "50" }, { error: "credential-refused", reason: "credential-refused" }, 403);
  assert.equal(pressed.refused, 1, "Earlier messages too");
});

test("the held window can be read again at once, one read at a time, and the answer says what came", async () => {
  const page = new Page();
  const first = doc(0, 10, [ask("first"), say("b")]);
  await page.answer({}, first);
  assert.deepEqual(page.open(), []);
  const told: unknown[] = [];
  const again = () => void page.talk.again().then((r) => told.push(r));
  again();
  again();
  await flush();
  assert.deepEqual(page.open(), ["?from=0"], "at once, and once");
  assert.deepEqual(told, []);
  await page.answer({ from: "0" }, first);
  const came = { ok: true, items: first.items };
  assert.deepEqual(told, [came, came]);
  assert.deepEqual(page.open(), [], "no read is made again because of its answer");
  await page.clock.advance(TALK_POLL_MS - 1);
  assert.deepEqual(page.open(), []);
  await page.clock.advance(1);
  assert.deepEqual(page.open(), ["?from=0"], "the polls go on");
  again();
  assert.deepEqual(page.open(), ["?from=0"], "it joins the poll under way");
  await page.answer({ from: "0" }, none("unreadable"));
  assert.deepEqual(told.at(-1), { ok: false, items: [] });
});

test("reading again says that it didn't work when nothing is read, when it's cut off, and once the core refuses", async () => {
  const no = { ok: false, items: [] };
  const page = new Page();
  await page.answer({}, doc(0, 10, [say("b")]));
  page.show(false);
  const unseen = page.talk.again();
  assert.deepEqual(page.open(), [], "nothing is asked while the window is hidden");
  assert.deepEqual(await unseen, no);
  page.show(true);
  const cut = page.talk.again();
  page.stop();
  assert.deepEqual(await cut, no);
  assert.deepEqual(await page.talk.again(), no);
  page.stop = page.talk.watch(() => {});
  const refused = page.talk.again();
  await page.answer({ from: "0" }, { error: "credential-refused", reason: "credential-refused" }, 403);
  assert.deepEqual(await refused, no);
  assert.equal(page.refused, 1);
  const after = page.talk.again();
  assert.deepEqual(page.open(), [], "nothing is asked once refused");
  assert.deepEqual(await after, no);
  assert.deepEqual(page.open(), []);
});

test("a busy core is asked again a few times, and then reading again didn't work", async () => {
  const page = new Page();
  await page.answer({}, doc(0, 10, [say("b")]));
  let told: unknown;
  void page.talk.again().then((r) => (told = r));
  for (let i = 0; i < 4; i++) {
    assert.equal(told, undefined, `${i}`);
    await page.answer({ from: "0" }, {}, 503);
    await page.clock.advance(TALK_RETRY_MS);
  }
  assert.deepEqual(told, { ok: false, items: [] });
});

test("one agent's conversation is held at most, and another agent or session ends it, also for who still watches", () => {
  const reading = new Set<string>();
  const made: string[] = [];
  const talks = new OneTalk((session, agent) => {
    made.push(agent);
    const fetchFn = ((_path: string, init: { signal: AbortSignal }) => {
      reading.add(agent);
      init.signal.addEventListener("abort", () => reading.delete(agent));
      return new Promise<Response>(() => {});
    }) as unknown as Fetch;
    return new AgentTalk(fetchFn, session, agent, () => {}, { hidden: () => false, onChange: () => () => {} }, new FakeClock());
  });
  const a = talks.of("one", "a");
  const stops = [a.watch(() => {}), a.watch(() => {})];
  assert.ok(talks.of("one", "a") === a);
  assert.deepEqual([...reading], ["a"]);
  stops[0]?.();
  assert.deepEqual([...reading], ["a"], "one watcher is enough");
  stops[1]?.();
  assert.deepEqual([...reading], [], "nobody needs it");
  a.watch(() => {});
  const b = talks.of("one", "b");
  assert.deepEqual([...reading], ["a"], "asking for one ends none");
  talks.keepTo("one", "b");
  b.watch(() => {});
  assert.ok(talks.of("one", "b") === b);
  assert.deepEqual([...reading], ["b"], "a is still watched, and has ended");
  a.watch(() => {});
  assert.deepEqual([...reading], ["b"]);
  talks.keepTo("one", "b");
  assert.deepEqual([...reading], ["b"]);
  talks.keepTo("two", "b");
  assert.deepEqual([...reading], []);
  assert.deepEqual(made, ["a", "b"]);
  const again = talks.of("one", "a");
  assert.ok(again !== a, "one that has ended is made anew");
  again.watch(() => {});
  talks.keepTo("one", undefined);
  assert.deepEqual([...reading], [], "none is opened");
});
