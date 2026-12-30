// Covers a session's agents as the page holds them: getAgents, what a read says,
// the order of the list, and AgentReads, which reads them only while they're
// watched and the window can be seen.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { AGENTS_KEPT_MS, AGENTS_POLL_MS, AgentReads, agentState, orderAgents, readOf, type PageView } from "../src/agents";
import { agentsPath, FETCH_TIMEOUT_MS, getAgents, type Fetch } from "../src/api";
import type { Clock } from "../src/poller";
import type { AgentFact, Agents } from "../src/types";

const doc = (d: Partial<Agents>): Agents => ({ schema: "bunki.agents/v1", task: { id: "one", name: "one" }, status: "read", ...d });
const agent = (id: string, more: Partial<AgentFact> = {}): AgentFact => ({ id, name: id, call: `call-${id}`, state: "finished", ...more });
const at = (minute: number) => `2026-12-17T20:${String(minute).padStart(2, "0")}:00Z`;

async function flush(): Promise<void> {
  for (let i = 0; i < 5; i++) {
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
    const id = ++this.next;
    this.timers.set(id, { at: this.now + ms, fn });
    return id;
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

// Page is the window and the core around an AgentReads: the test answers each
// request itself, and hides and shows the window.
class Page {
  readonly clock = new FakeClock();
  readonly asked: string[] = [];
  listeners = 0;
  private hidden = false;
  private readonly changes = new Set<() => void>();
  private readonly waiting: { path: string; resolve: (r: Response) => void }[] = [];

  private readonly fetchFn = ((path: string) => {
    this.asked.push(path);
    return new Promise<Response>((resolve) => this.waiting.push({ path, resolve }));
  }) as unknown as Fetch;

  private readonly view: PageView = {
    hidden: () => this.hidden,
    onChange: (fn) => {
      this.listeners++;
      this.changes.add(fn);
      return () => {
        this.listeners--;
        this.changes.delete(fn);
      };
    },
  };

  readonly reads = new AgentReads(this.fetchFn, () => {}, this.view, this.clock, () => this.clock.now);

  // answer answers the oldest request still open for session id.
  async answer(id: string, body: unknown, status = 200): Promise<void> {
    const i = this.waiting.findIndex((w) => w.path === agentsPath(id));
    assert.ok(i >= 0, `a read of ${id} is on its way`);
    const [w] = this.waiting.splice(i, 1);
    w?.resolve(new Response(JSON.stringify(body), { status }));
    await flush();
  }

  show(on: boolean): void {
    this.hidden = !on;
    this.changes.forEach((fn) => fn());
  }

  // names are the agents held for session id, or why there are none.
  names(id: string): string[] | string {
    const read = this.reads.get(id);
    return read.kind === "list" ? read.agents.map((a) => a.id) : read.kind;
  }
}

test("getAgents asks for the session's own path and reads a 503 as busy", async () => {
  const paths: string[] = [];
  const answering = (body: unknown, status = 200) =>
    ((path: string) => {
      paths.push(path);
      return Promise.resolve(new Response(JSON.stringify(body), { status }));
    }) as unknown as Fetch;
  const read = doc({ agents: [agent("a")] });
  assert.deepEqual(await getAgents(answering(read), "a/b"), { ok: true, value: read });
  assert.deepEqual(paths, ["/api/tasks/a%2Fb/agents"]);
  assert.deepEqual(await getAgents(answering("busy", 503), "a"), { ok: false, reason: "busy" });
  assert.deepEqual(await getAgents(answering({}, 404), "a"), { ok: false, reason: "gone" });
  assert.deepEqual(await getAgents(answering({ schema: "bunki.needs/v1" }), "a"), { ok: false, reason: "failed" });
});

test("only the core's word or a list with nothing in it says there are no agents", () => {
  const said = (d: Partial<Agents>) => readOf({ ok: true, value: doc(d) });
  assert.deepEqual(said({ status: "none" }), { kind: "none" });
  assert.deepEqual(said({ agents: [] }), { kind: "none" });
  assert.deepEqual(said({ agents: [agent("a")] }), { kind: "list", agents: [agent("a")], more: 0 });
  assert.deepEqual(said({ agents: [], more: 2 }), { kind: "list", agents: [], more: 2 });
  // While the core reads, the agents it names have no state yet.
  assert.deepEqual(said({ status: "reading", agents: [{ id: "a", name: "a" }] }), { kind: "reading" });
  assert.deepEqual(said({ status: "reading" }), { kind: "reading" });
  assert.deepEqual(said({ status: "unreadable" }), { kind: "unreadable" });
  assert.deepEqual(said({ status: "later" as Agents["status"] }), { kind: "unreadable" });
  assert.deepEqual(readOf({ ok: false, reason: "failed" }), { kind: "unreadable" });
  assert.deepEqual(readOf({ ok: false, reason: "busy" }), { kind: "unreadable" });
  assert.deepEqual(readOf({ ok: false, reason: "gone" }), { kind: "unreadable" });
});

test("an agent with no state, or one the page doesn't know, can't be told", () => {
  assert.equal(agentState(agent("a", { state: "working" })), "working");
  assert.equal(agentState({ id: "a", name: "a" }), "unknown");
  assert.equal(agentState(agent("a", { state: "paused" as "working" })), "unknown");
});

const placed = (agents: AgentFact[]) => orderAgents(agents).map((r) => `${"  ".repeat(r.level)}${r.agent.id}`);

test("agents at work come first, then the one started last, and one with no start at the end", () => {
  const agents = [agent("old", { at: at(1) }), agent("undated"), agent("new", { at: at(9) }), agent("busy", { at: at(2), state: "working" }), agent("busier", { at: at(3), state: "working" })];
  const want = ["busier", "busy", "new", "old", "undated"];
  assert.deepEqual(placed(agents), want);
  assert.deepEqual(placed([...agents].reverse()), want, "whatever order the core names them in");
  assert.deepEqual(placed([agent("b", { at: at(1) }), agent("a", { at: at(1) })]), ["a", "b"], "two started at once keep one order");
});

test("an agent stands under the one that started it, which counts as at work while one below it is", () => {
  assert.deepEqual(
    placed([
      agent("last", { at: at(9) }),
      agent("lead", { at: at(1) }),
      agent("second", { parent: "lead", at: at(2) }),
      agent("deep", { parent: "second", at: at(3), state: "working" }),
      agent("third", { parent: "lead", at: at(4) }),
    ]),
    ["lead", "  second", "    deep", "  third", "last"],
  );
});

test("an agent whose starter isn't listed stands at the top, and agents that start each other don't hang or go missing", () => {
  assert.deepEqual(placed([agent("a", { parent: "gone" })]), ["a"]);
  assert.deepEqual(placed([agent("a", { parent: "a" })]), ["a"]);
  assert.deepEqual(placed([agent("a", { parent: "b" }), agent("b", { parent: "a" }), agent("under", { parent: "a" })]), ["a", "  under", "b"]);
});

test("who started an agent is said only as far as it's known", () => {
  const starters = (agents: AgentFact[]) => Object.fromEntries(orderAgents(agents).map((r) => [r.agent.id, r.starter]));
  assert.deepEqual(
    starters([agent("lead", { name: "Read the notes" }), agent("under", { parent: "lead" }), agent("orphan", { parent: "gone" }), { id: "bare", name: "bare" }]),
    {
      lead: { kind: "session" },
      under: { kind: "agent", name: "Read the notes" },
      orphan: { kind: "unlisted" },
      bare: { kind: "unknown" },
    },
  );
});

test("nothing is asked while nothing is watched or the window is hidden", async () => {
  const page = new Page();
  await page.clock.advance(3 * AGENTS_POLL_MS);
  assert.deepEqual(page.asked, []);

  page.show(false);
  const stop = page.reads.watch("one", () => {});
  await page.clock.advance(3 * AGENTS_POLL_MS);
  assert.deepEqual(page.asked, [], "hidden");

  page.show(true);
  assert.deepEqual(page.asked, [agentsPath("one")], "asked at once when it shows");
  await page.answer("one", doc({ agents: [agent("a")] }));
  await page.clock.advance(AGENTS_POLL_MS);
  assert.equal(page.asked.length, 2);
  await page.answer("one", doc({ agents: [agent("a")] }));

  page.show(false);
  await page.clock.advance(3 * AGENTS_POLL_MS);
  assert.equal(page.asked.length, 2, "hidden again");
  assert.deepEqual(page.names("one"), ["a"], "the last list stays until the next answer");

  page.show(true);
  assert.equal(page.asked.length, 3);
  stop();
  await page.clock.advance(3 * AGENTS_POLL_MS);
  assert.equal(page.asked.length, 3, "nothing watched");
  assert.equal(page.clock.waiting, 0, "no timer is left");
  assert.equal(page.listeners, 0, "nor a listener");
});

test("a new agent and an agent's end show within 10 seconds", async () => {
  // The longest wait is a change just after a read, whose next one is slow.
  assert.ok(AGENTS_POLL_MS + FETCH_TIMEOUT_MS < 10_000);
  const page = new Page();
  let told = 0;
  page.reads.watch("one", () => told++);
  assert.equal(page.names("one"), "reading", "before the first answer");
  await page.answer("one", doc({ status: "none" }));
  assert.equal(page.names("one"), "none");
  await page.clock.advance(AGENTS_POLL_MS);
  await page.answer("one", doc({ agents: [agent("a", { state: "working" })] }));
  assert.deepEqual(page.names("one"), ["a"]);
  assert.equal(told, 2);
  await page.clock.advance(AGENTS_POLL_MS);
  await page.answer("one", doc({ agents: [agent("a", { state: "working" })] }));
  assert.equal(told, 2, "the same answer tells nobody");
  await page.clock.advance(AGENTS_POLL_MS);
  await page.answer("one", doc({ agents: [agent("a")] }));
  assert.equal(told, 3, "its end does");
});

test("an answer for a session left meanwhile is dropped, also when it's chosen again", async () => {
  const page = new Page();
  page.reads.watch("one", () => {})();
  const stopTwo = page.reads.watch("two", () => {});
  assert.deepEqual(page.asked, [agentsPath("one"), agentsPath("two")], "the read on its way doesn't hold up the next");
  await page.answer("one", doc({ agents: [agent("old")] }));
  assert.equal(page.names("one"), "reading");
  assert.equal(page.names("two"), "reading");

  // There and back, with the first read of two still on its way.
  stopTwo();
  page.reads.watch("two", () => {});
  await page.answer("two", doc({ agents: [agent("old")] }));
  assert.equal(page.names("two"), "reading");
  await page.answer("two", doc({ agents: [agent("new")] }));
  assert.deepEqual(page.names("two"), ["new"]);
});

test("two that watch one session share its reads, and one going doesn't stop them", async () => {
  const page = new Page();
  const stop = page.reads.watch("one", () => {});
  page.reads.watch("one", () => {});
  assert.equal(page.asked.length, 1);
  stop();
  stop();
  await page.answer("one", doc({ agents: [agent("a")] }));
  await page.clock.advance(AGENTS_POLL_MS);
  assert.equal(page.asked.length, 2);
});

test("a failed read takes the list away at once, and a busy one only when the next is busy too", async () => {
  const page = new Page();
  page.reads.watch("one", () => {});
  await page.answer("one", doc({ agents: [agent("a", { state: "working" })] }));
  await page.clock.advance(AGENTS_POLL_MS);
  await page.answer("one", "busy", 503);
  assert.deepEqual(page.names("one"), ["a"], "it's asked again first");
  await page.clock.advance(1000);
  await page.answer("one", "busy", 503);
  assert.equal(page.names("one"), "unreadable");
  await page.clock.advance(AGENTS_POLL_MS);
  await page.answer("one", doc({ agents: [agent("a")] }));
  assert.deepEqual(page.names("one"), ["a"]);
  await page.clock.advance(AGENTS_POLL_MS);
  await page.answer("one", {}, 500);
  assert.equal(page.names("one"), "unreadable");
});

test("a list stays while the core reads again, but not once it's too old", async () => {
  const page = new Page();
  page.reads.watch("one", () => {});
  await page.answer("one", doc({ agents: [agent("a", { state: "working" })] }));
  const seen: [number, string[] | string][] = [];
  for (let i = 0; i < 3; i++) {
    await page.clock.advance(AGENTS_POLL_MS);
    await page.answer("one", doc({ status: "reading" }));
    seen.push([page.clock.now, page.names("one")]);
  }
  assert.deepEqual(seen, [
    [AGENTS_POLL_MS, ["a"]],
    [AGENTS_KEPT_MS, "reading"],
    [3 * AGENTS_POLL_MS, "reading"],
  ]);
});

test("a part that takes over from the last one that watched starts from its list, for as long as that can stand", async () => {
  const page = new Page();
  const watchOnce = () => page.reads.watch("one", () => {})();
  const stop = page.reads.watch("one", () => {});
  await page.answer("one", doc({ agents: [agent("a", { state: "working" })] }));
  stop();
  const next = page.reads.watch("one", () => {});
  assert.deepEqual(page.names("one"), ["a"], "while the new read is on its way");
  next();
  assert.equal(page.names("two"), "reading", "another session has none of it");
  await page.clock.advance(AGENTS_KEPT_MS - 1);
  assert.deepEqual(page.names("one"), ["a"]);
  watchOnce();
  await page.clock.advance(1);
  assert.equal(page.names("one"), "reading", "too old");
  watchOnce();
  assert.equal(page.names("one"), "reading", "watching it again doesn't make it younger");
});

test("a list that couldn't be read is handed on to nobody", async () => {
  const page = new Page();
  const stop = page.reads.watch("one", () => {});
  await page.answer("one", {}, 500);
  assert.equal(page.names("one"), "unreadable");
  stop();
  page.reads.watch("one", () => {});
  assert.equal(page.names("one"), "reading");
});
