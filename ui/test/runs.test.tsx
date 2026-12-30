// What a session ran, in its conversation as the page reads it: the rows and the
// line of what it's doing now across reads, the parts that Earlier messages
// loaded, a record that goes, and how much a call's end draws again.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { Fetch } from "../src/api";
import { App, POLL_MS } from "../src/App";
import { Conversation, RECORD_GONE } from "../src/Conversation";
import { HIDE_TOOLS, SHOW_TOOLS } from "../src/MoreMenu";
import { countRedraws, REDRAWS_KEY, type Redraws } from "../src/redraws";
import type { CallFact, Conversation as ConversationDoc, Item, Mark as MarkValue, TaskEntry, TaskList as TaskListDoc } from "../src/types";
import { columnOf, layOut, type LaidOut } from "./column";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { chooseIn } from "./menu";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
const { createRoot } = await import("react-dom/client");

const PATH = "/api/tasks/t-a/conversation";
const NO_CLOSING = "No closing message yet.";
const CANT_TELL = "Can't tell how it ended";

function command(id: string, about: string, state: CallFact["state"] = "done"): CallFact {
  return { id, kind: "command", about, state };
}

function run(id: string, ...list: CallFact[]): Item {
  return { id, kind: "burst", calls: list.length, tools: ["Bash"], list };
}

const prompt = (id: string, text: string): Item => ({ id, kind: "prompt", time: "2026-12-29T10:00:00Z", text });
const message = (id: string, text: string): Item => ({ id, kind: "message", time: "2026-12-29T10:00:05Z", text });
const noClosing: Item = { id: "open:no-closing", kind: "no_closing" };

// Part is one window of the record: its edges and what it holds.
interface Part {
  start: string;
  end: string;
  items: Item[];
}

// Core answers the list with one session, and its conversation from parts, the
// oldest first: the last for a read without a place or from its start, and the one
// that ends at before for a read of an earlier one.
class Core {
  parts: Part[];
  mark: MarkValue = "working";
  status: ConversationDoc["status"] = "ok";
  // fail is how a read of the latest part goes wrong, and failBefore whether one of
  // an earlier part does.
  fail: "no" | "error" | "busy" | "lost" = "no";
  failBefore: false | "error" | "busy" | "refused" = false;
  // failList is whether a read of the list goes wrong.
  failList = false;
  // hold keeps the answers to the reads of earlier parts back, as they were when
  // asked for. out is how many of those reads are under way, and most the most at once.
  hold: Promise<void> | undefined;
  out = 0;
  most = 0;
  reads: string[] = [];

  constructor(...parts: Part[]) {
    this.parts = parts;
  }

  readonly fetch: Fetch = async (input) => {
    const json = (doc: unknown) => new Response(JSON.stringify(doc), { status: 200 });
    if (input === "/api/tasks" && this.failList) {
      return new Response("broken", { status: 500 });
    }
    if (input === "/api/tasks") {
      const task: TaskEntry = { id: "t-a", name: "alpha", created: "2026-12-29T10:00:00Z", agent: "claude", workspace_root: "/ws", mark: this.mark };
      const doc: TaskListDoc = { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: [task] };
      return json(doc);
    }
    if (!input.startsWith(PATH)) {
      return new Response("not found", { status: 404 });
    }
    this.reads.push(input.slice(PATH.length));
    const before = new URLSearchParams(input.slice(PATH.length)).get("before");
    if (before === null && this.fail === "lost") {
      throw new TypeError("fetch failed");
    }
    const fail = before === null ? this.fail : this.failBefore;
    if (fail === "refused") {
      return new Response('{"reason":"credential-refused"}', { status: 403 });
    }
    if (fail === "error" || fail === "busy") {
      return new Response(fail, { status: fail === "busy" ? 503 : 500 });
    }
    const at = before === null ? this.parts.length - 1 : this.parts.findIndex((p) => p.end === before);
    const part = this.parts[at];
    assert.ok(part !== undefined, `no part for ${input}`);
    const ok = this.status === "ok";
    const doc: ConversationDoc = {
      schema: "bunki.conversation/v1",
      task: { id: "t-a", name: "alpha" },
      status: this.status,
      items: ok ? part.items : [],
      ...(this.status === "unreadable" ? { error: "/x: denied" } : {}),
      ...(ok ? { start: part.start, end: part.end, ...(at > 0 ? { earlier: true } : {}) } : {}),
    };
    const answer = json(doc);
    if (before !== null) {
      this.out++;
      this.most = Math.max(this.most, this.out);
      await this.hold;
      this.out--;
    }
    return answer;
  };

  // before gives the reads of earlier parts since read n.
  before(n: number): string[] {
    return this.reads.slice(n).filter((r) => r.includes("before="));
  }
}

const settle = () =>
  act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });

interface Page {
  root: FakeElement;
  text(): string;
  found(name: string): FakeElement[];
  item(id: string): FakeElement;
  ids(): (string | null)[];
  press(words: string): Promise<void>;
  // choose presses an item of the header's menu.
  choose(words: string): Promise<void>;
  // read is one more read of the page's own, five seconds on.
  read(): Promise<void>;
}

async function opened(t: TestContext, core: Core): Promise<Page> {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const react = createRoot(container as unknown as Element);
  await act(async () => react.render(<App fetchFn={withNeeds(core.fetch)} />));
  await settle();
  t.after(async () => {
    await act(async () => react.unmount());
    container.remove();
  });
  const found = (name: string) => elements(container).filter((e) => e.hasClass(name));
  const page: Page = {
    root: container,
    text: () => container.textContent,
    found,
    item(id) {
      const item = elements(container).find((e) => e.getAttribute("data-item") === id);
      assert.ok(item !== undefined, `item ${id}: ${container.textContent}`);
      return item;
    },
    ids: () =>
      elements(container)
        .filter((e) => e.hasAttribute("data-item"))
        .map((e) => e.getAttribute("data-item")),
    async press(words) {
      const button = elements(container).find((e) => e.localName === "button" && e.textContent.includes(words));
      assert.ok(button !== undefined, `a button with ${words}: ${container.textContent}`);
      await act(async () => {
        button.dispatchEvent(new FakeEvent("click"));
      });
      await settle();
    },
    async choose(words) {
      await chooseIn(container, words, (el) => act(async () => void el.dispatchEvent(new FakeEvent("click"))));
      await settle();
    },
    async read() {
      await act(async () => t.mock.timers.tick(POLL_MS));
      await settle();
    },
  };
  await page.press("alpha");
  return page;
}

// twoParts is a turn cut in two: the earlier part holds a call without its result.
const twoParts = (state: CallFact["state"] = "running") =>
  new Core(
    { start: "0", end: "50", items: [prompt("p1", "Fix the import."), run("b1", command("c1", "Run the import tests", state)), message("m1", "Meanwhile I read the rest.")] },
    { start: "50", end: "90", items: [message("m2", "The parser looks fine."), run("b2", command("c2", "Look at the parser"))] },
  );

const withCall = (core: Core, state: CallFact["state"]) => {
  const part = core.parts[0] as Part;
  part.items = part.items.map((i) => (i.id === "b1" ? run("b1", command("c1", "Run the import tests", state)) : i));
};

test("a call's end in an earlier part shows with no press, and moves nothing", async (t) => {
  const layout: LaidOut = layOut(undefined, { view: 400 });
  t.after(layout.remove);
  for (const [state, words] of [
    ["done", ""],
    ["failed", "Failed"],
    ["denied", "Refused"],
  ] as const) {
    await t.test(`${state}`, async (t) => {
      const core = twoParts();
      const page = await opened(t, core);
      await page.press("Earlier messages");
      assert.match(page.item("b1").textContent, /Running/);
      const region = columnOf(page.root);
      region.scrollTop = 60;
      await act(async () => {
        region.dispatchEvent(new FakeEvent("scroll"));
      });
      const [ids, nodes, place] = [page.ids(), page.ids().map((id) => page.item(id ?? "")), layout.rect(page.item("m1")).top];

      withCall(core, state);
      await page.read();
      assert.doesNotMatch(page.item("b1").textContent, /Running/);
      assert.ok(page.item("b1").textContent.trim().endsWith(words === "" ? "Ran the import tests" : words), page.item("b1").textContent);
      assert.deepEqual(page.ids(), ids);
      nodes.forEach((node, i) => assert.ok(page.item(ids[i] ?? "") === node, `item ${ids[i]} is another node`));
      assert.equal(layout.rect(page.item("m1")).top, place, "the line being read stays put");
      assert.equal(region.scrollTop, 60);

      // With its last call over, the part isn't read again.
      const n = core.reads.length;
      await page.read();
      assert.deepEqual(core.before(n), []);
    });
  }
});

test("an earlier part without a call at work isn't read again", async (t) => {
  for (const state of ["done", "background"] as const) {
    await t.test(state, async (t) => {
      const core = twoParts(state);
      const page = await opened(t, core);
      await page.press("Earlier messages");
      const n = core.reads.length;
      await page.read();
      await page.read();
      assert.ok(core.reads.length > n, "the latest part is read");
      assert.deepEqual(core.before(n), []);
    });
  }
});

test("an earlier part that can't be read again says nothing runs, until a read says more", async (t) => {
  for (const how of ["fails", "another part"] as const) {
    await t.test(how, async (t) => {
      const core = twoParts();
      const page = await opened(t, core);
      await page.press("Earlier messages");
      const first = core.parts[0] as Part;
      if (how === "fails") {
        core.failBefore = "error";
      } else {
        first.start = "7";
      }
      await page.read();
      assert.ok(page.item("b1").textContent.includes(CANT_TELL), page.item("b1").textContent);
      assert.equal(page.found("working-line")[0]?.textContent, "Working", "the line names no call that may be over");
      assert.deepEqual(page.ids(), ["p1", "b1", "m1", "m2", "b2"], "nothing that was shown goes");

      core.failBefore = false;
      first.start = "0";
      withCall(core, "failed");
      await page.read();
      assert.match(page.item("b1").textContent, /Failed/);
    });
  }
});

test("a call the page saw at work is read on while bunki-core can't tell what became of it", async (t) => {
  const core = twoParts();
  const page = await opened(t, core);
  await page.press("Earlier messages");
  withCall(core, "unknown");
  await page.read();
  assert.ok(page.item("b1").textContent.includes(CANT_TELL), page.item("b1").textContent);
  withCall(core, "failed");
  await page.read();
  assert.match(page.item("b1").textContent, /Failed/);
  const n = core.reads.length;
  await page.read();
  assert.deepEqual(core.before(n), [], "it has ended");

  await t.test("but not for good, when no result comes", async (t) => {
    const core = twoParts();
    const page = await opened(t, core);
    await page.press("Earlier messages");
    withCall(core, "unknown");
    const n = core.reads.length;
    for (let i = 0; i < 12; i++) {
      await page.read();
    }
    assert.equal(core.before(n).length, 12);
    await page.read();
    await page.read();
    assert.equal(core.before(n).length, 12, "it isn't read any more");
  });

  await t.test("one that couldn't be told from the start isn't", async (t) => {
    const core = twoParts("unknown");
    const page = await opened(t, core);
    await page.press("Earlier messages");
    const n = core.reads.length;
    await page.read();
    assert.deepEqual(core.before(n), []);
  });
});

test("while bunki-core is busy, a call goes on as it was", async (t) => {
  for (const which of ["the latest part", "an earlier part"] as const) {
    await t.test(which, async (t) => {
      const core = twoParts();
      const page = await opened(t, core);
      await page.press("Earlier messages");
      const shown = () => [page.item("b1").textContent, page.found("working-line")[0]?.textContent];
      const before = shown();
      assert.match(before[0] ?? "", /Running/);
      if (which === "the latest part") {
        core.fail = "busy";
      } else {
        core.failBefore = "busy";
      }
      await page.read();
      assert.deepEqual(shown(), before);
      await page.read();
      assert.ok(page.item("b1").textContent.includes(CANT_TELL), "a second busy answer in a row");
      core.fail = "no";
      core.failBefore = false;
      withCall(core, "failed");
      await page.read();
      assert.match(page.item("b1").textContent, /Failed/);
    });
  }
});

test("a busy answer after a read that failed doesn't say that a call runs", async (t) => {
  for (const which of ["the latest part", "an earlier part"] as const) {
    await t.test(which, async (t) => {
      const core = twoParts();
      const page = await opened(t, core);
      await page.press("Earlier messages");
      for (const answer of ["error", "busy"] as const) {
        if (which === "the latest part") {
          core.fail = answer;
        } else {
          core.failBefore = answer;
        }
        await page.read();
        assert.ok(page.item("b1").textContent.includes(CANT_TELL), answer);
      }
    });
  }
});

test("earlier parts with a call at work are read one after another, and no second round joins one under way", async (t) => {
  const core = new Core(
    { start: "0", end: "50", items: [prompt("p1", "Fix the import."), run("b1", command("c1", "Run the import tests", "running"))] },
    { start: "50", end: "90", items: [message("m2", "The parser looks fine."), run("b2", command("c2", "Look at the parser", "running"))] },
    { start: "90", end: "99", items: [message("m3", "Both are under way.")] },
  );
  const page = await opened(t, core);
  await page.press("Earlier messages");
  await page.press("Earlier messages");
  assert.deepEqual(page.ids(), ["p1", "b1", "m2", "b2", "m3"]);

  let answer = () => {};
  core.hold = new Promise((resolve) => (answer = resolve));
  core.most = 0;
  let n = core.reads.length;
  await page.read();
  await page.press("Refresh");
  assert.equal(core.before(n).length, 1, "one read is out");
  assert.equal(core.out, 1);
  core.hold = undefined;
  answer();
  await settle();
  assert.equal(core.before(n).length, 2, "the other part is read after it");
  assert.equal(core.most, 1);

  // The round is over, so the next read of the latest part begins another.
  n = core.reads.length;
  await page.read();
  assert.equal(core.before(n).length, 2);
  assert.match(page.item("b1").textContent, /Running/);
  assert.match(page.item("b2").textContent, /Running/);

  // A refused read ends the round.
  core.failBefore = "refused";
  n = core.reads.length;
  await page.read();
  assert.equal(core.before(n).length, 1);
});

test("while a session works, only the open turn's missing closing message gives way to the line", async (t) => {
  const earlier: Item = { id: "p1:no-closing", kind: "no_closing" };
  const core = new Core({ start: "0", end: "90", items: [prompt("p1", "Fix the import."), earlier, prompt("p2", "Look at the parser first."), run("b1", command("c1", "Look at the parser", "running")), noClosing] });
  const page = await opened(t, core);
  assert.deepEqual(page.ids(), ["p1", "p1:no-closing", "p2", "b1"]);
  core.mark = "waiting";
  await page.read();
  assert.deepEqual(page.ids(), ["p1", "p1:no-closing", "p2", "b1", noClosing.id]);
});

test("the line of what a session does now follows the state in the header, and hides with nothing", async (t) => {
  const core = new Core({ start: "0", end: "90", items: [prompt("p1", "Fix the import."), run("b1", command("c1", "Run the import tests", "running")), noClosing] });
  const page = await opened(t, core);
  const line = () => page.found("working-line").map((e) => e.textContent);
  assert.deepEqual(line(), ["Running the import tests"]);
  assert.ok(!page.text().includes(NO_CLOSING), "the line says it already");
  const kids = elements(page.found("conversation-column")[0] as FakeElement);
  const at = (name: string) => kids.findIndex((e) => e.hasClass(name));
  assert.ok(at("items") < at("working-line"), "the line stands under the last message");

  await page.choose(HIDE_TOOLS);
  assert.equal(page.found("burst").length, 0);
  assert.deepEqual(line(), ["Running the import tests"], "the line stays");
  assert.ok(!page.text().includes(NO_CLOSING));
  await page.choose(SHOW_TOOLS);

  // The session waits on the person: its call may go on, the line doesn't.
  core.mark = "waiting";
  await page.read();
  assert.deepEqual(line(), []);
  assert.ok(page.text().includes(NO_CLOSING), page.text());
  assert.match(page.item("b1").textContent, /Running/);

  // At its own turn nothing is known to run.
  core.mark = "your_turn";
  await page.read();
  assert.deepEqual(line(), []);
  assert.ok(page.text().includes(NO_CLOSING), page.text());
  assert.ok(page.item("b1").textContent.includes(CANT_TELL), page.item("b1").textContent);

  core.mark = "working";
  await page.read();
  assert.deepEqual(line(), ["Running the import tests"]);
  assert.ok(!page.text().includes(NO_CLOSING));
});

test("with the connection lost nothing is said to run, until a read is answered", async (t) => {
  for (const how of ["the list", "the conversation"] as const) {
    await t.test(how, async (t) => {
      const core = new Core({ start: "0", end: "90", items: [prompt("p1", "Fix the import."), run("b1", command("c1", "Run the import tests", "running"))] });
      const page = await opened(t, core);
      const lines = () => page.found("working-line").length;
      assert.equal(lines(), 1);
      const lose = (lost: boolean) => {
        if (how === "the list") {
          core.failList = lost;
        } else {
          core.fail = lost ? "lost" : "no";
        }
      };
      lose(true);
      // The list rests between two reads, so the second one asks for it for sure.
      await page.press("Refresh");
      assert.equal(lines(), 0, "the line goes on counting");
      assert.ok(page.item("b1").textContent.includes(CANT_TELL), page.item("b1").textContent);
      lose(false);
      await page.press("Refresh");
      assert.equal(lines(), 1);
      assert.match(page.item("b1").textContent, /Running/);
    });
  }
});

test("while the header can't tell what the session does, nothing under it says that something runs", () => {
  const doc: ConversationDoc = { schema: "bunki.conversation/v1", task: { id: "t-a", name: "alpha" }, status: "ok", items: [prompt("p1", "Fix the import."), run("b1", command("c1", "Run the import tests", "running")), noClosing] };
  const drawn = (cantTell: boolean) => renderToStaticMarkup(<Conversation name="alpha" mark="working" cantTell={cantTell} conversation={doc} state="shown" />);
  assert.ok(drawn(false).includes("working-line"));
  assert.ok(!drawn(false).includes(NO_CLOSING));
  assert.ok(!drawn(true).includes("working-line"), "the line goes on under a header that can't tell");
  assert.ok(drawn(true).includes("how it ended"), drawn(true));
  assert.ok(drawn(true).includes(NO_CLOSING), drawn(true));
});

test("of two calls at work in two parts, the line names the one that started last", async (t) => {
  const core = twoParts();
  const last = core.parts[1] as Part;
  last.items = [...last.items, run("b3", command("c3", "Build the parser", "running"))];
  const page = await opened(t, core);
  await page.press("Earlier messages");
  assert.equal(page.found("working-line")[0]?.textContent, "Building the parser, and 1 more");
});

test("a message between two reads of files parts them", async (t) => {
  const file = (id: string, name: string): CallFact => ({ id, kind: "read", about: `Read ${name}`, files: [name], file_count: 1, state: "done" });
  const [a, b] = [file("c1", "a.go"), file("c2", "b.go")];
  const rows = (page: Page) => page.found("call-row").map((e) => e.textContent.trim());
  await t.test("without one they share a row", async (t) => {
    const page = await opened(t, new Core({ start: "0", end: "90", items: [run("b1", a, b)] }));
    assert.deepEqual(rows(page), ["Read 2 files"]);
  });
  await t.test("with one each has its own", async (t) => {
    const page = await opened(t, new Core({ start: "0", end: "90", items: [run("b1", a), message("m1", "Now the other."), run("b2", b)] }));
    assert.deepEqual(rows(page), ["Read a.go", "Read b.go"]);
  });
});

test("an open conversation whose record goes keeps its messages and rows, with the sentence for that under them", async (t) => {
  const core = twoParts();
  const page = await opened(t, core);
  await page.press("Earlier messages");
  const ids = page.ids();
  const nodes = ids.map((id) => page.item(id ?? ""));

  core.status = "nothing_recorded";
  await page.read();
  assert.deepEqual(page.ids(), ids);
  nodes.forEach((node, i) => assert.ok(page.item(ids[i] ?? "") === node, `item ${ids[i]} is another node`));
  const all = elements(page.root);
  const notice = all.findIndex((e) => e.hasClass("notice") && e.textContent === RECORD_GONE);
  assert.ok(notice > all.findIndex((e) => e.getAttribute("data-item") === "b2"), page.text());
  assert.ok(!page.text().includes("Nothing recorded yet."));
  assert.ok(page.item("b1").textContent.includes(CANT_TELL), page.item("b1").textContent);
  assert.equal(page.found("working-line")[0]?.textContent, "Working", "the line follows the header and names no call");

  // It's back: the sentence goes and the call runs again.
  core.status = "ok";
  await page.read();
  assert.ok(!page.text().includes(RECORD_GONE));
  assert.deepEqual(page.ids(), ids);
  assert.match(page.item("b1").textContent, /Running/);
});

test("only a record known to be gone is said to be: any other failed read keeps the sentence it has", async (t) => {
  for (const [how, words] of [
    ["unreadable", "Couldn't read this session's record: /x: denied"],
    ["error", undefined],
    ["lost", undefined],
  ] as const) {
    await t.test(how, async (t) => {
      const core = twoParts();
      const page = await opened(t, core);
      const ids = page.ids();
      if (how === "unreadable") {
        core.status = "unreadable";
      } else {
        core.fail = how;
      }
      await page.read();
      assert.deepEqual(page.ids(), ids, "its messages stay");
      assert.ok(!page.text().includes(RECORD_GONE), page.text());
      if (words !== undefined) {
        assert.ok(page.text().includes(words), page.text());
      }
    });
  }
});

test("a session with no message kept says today's sentence when nothing is recorded", async (t) => {
  const core = twoParts();
  core.status = "nothing_recorded";
  const page = await opened(t, core);
  assert.ok(page.text().includes("Nothing recorded yet."), page.text());
  assert.ok(!page.text().includes(RECORD_GONE));
});

// Heights for a run: 20 pixels for each row and for the button, so opening the
// earlier rows makes the item taller. Every other item is 100.
const rowHeights = (el: FakeElement): number | undefined => {
  if (el.hasClass("call-row") || el.hasClass("call-earlier")) {
    return 20;
  }
  if (el.hasClass("burst") || el.hasClass("call-rows") || el.hasClass("call-list")) {
    return undefined;
  }
  return el.hasAttribute("data-item") || el.hasClass("conversation-top") || el.localName === "form" ? 100 : undefined;
};

for (const where of ["at the end", "scrolled up"] as const) {
  test(`opening a long run's earlier rows leaves the button where it is, ${where}`, async (t) => {
    const layout = layOut(rowHeights, { view: 500 });
    t.after(layout.remove);
    const long = run("b1", ...Array.from({ length: 30 }, (_, i) => command(`c${i}`, `Step ${i + 1}`)));
    const after = where === "at the end" ? [] : [1, 2, 3, 4, 5, 6].map((i) => message(`m${i}`, `Message ${i}`));
    const core = new Core({ start: "0", end: "90", items: [prompt("p1", "One."), prompt("p2", "Two."), prompt("p3", "Three."), long, ...after] });
    core.mark = "your_turn";
    const page = await opened(t, core);
    const region = columnOf(page.root);
    if (where === "scrolled up") {
      region.scrollTop = 200;
      await act(async () => {
        region.dispatchEvent(new FakeEvent("scroll"));
      });
    }
    const button = page.found("call-earlier")[0] as FakeElement;
    const place = () => layout.rect(button).top;
    const before = place();
    assert.ok(before >= layout.rect(region).top && before < layout.rect(region).bottom, "the button is in view");

    await page.press("Show 25 earlier");
    assert.equal(page.found("call-list")[0]?.childNodes.length, 30);
    assert.equal(place(), before, "opened");

    // A read with nothing new doesn't take the person to the end.
    await page.read();
    assert.equal(place(), before, "after a read");

    await page.press("Hide 25 earlier");
    assert.equal(page.found("call-list")[0]?.childNodes.length, 5);
    assert.equal(place(), before, "closed again");

    // Back at the end, the view goes with what's new again.
    if (where === "at the end") {
      (core.parts[0] as Part).items.push(message("new", "Something new."));
      await page.read();
      assert.equal(layout.rect(page.item("new")).bottom, layout.rect(region).bottom, "the view follows the end again");
    }
  });
}

// All 30 rows have room in the higher window, and only the first few in the other.
for (const { fits, view, low } of [
  { fits: "with room for them all", view: 1400, low: false },
  { fits: "with room for a few", view: 700, low: false },
  { fits: "on a low window", view: 700, low: true },
]) {
  test(`in a conversation shorter than its column, opening a run's earlier rows leaves the button where it is, ${fits}`, async (t) => {
    const layout = layOut(rowHeights, { view, low });
    t.after(layout.remove);
    const long = run("b1", ...Array.from({ length: 30 }, (_, i) => command(`c${i}`, `Step ${i + 1}`)));
    const core = new Core({ start: "0", end: "90", items: [prompt("p1", "One."), long, message("m1", "Done.")] });
    core.mark = "your_turn";
    const page = await opened(t, core);
    const button = page.found("call-earlier")[0] as FakeElement;
    const places = () => [button, page.item("p1")].map((el) => layout.rect(el).top);
    const before = places();
    const end = layout.rect(page.item("m1")).bottom;
    assert.ok((before[1] ?? 0) > 150, "there's room over the first message");

    await page.press("Show 25 earlier");
    assert.deepEqual(places(), before, "opened");
    await page.read();
    assert.deepEqual(places(), before, "after a read");
    await page.press("Hide 25 earlier");
    assert.deepEqual(places(), before, "closed again");
    await page.read();
    assert.deepEqual(places(), before, "and after a read");
    assert.equal(layout.rect(page.item("m1")).bottom, end);

    // What comes next takes the room over the conversation again.
    (core.parts[0] as Part).items.push(message("new", "Something new."));
    await page.read();
    assert.equal(layout.rect(page.item("new")).bottom, end, "the view follows the end again");
  });
}

test("what comes under rows opened in a short conversation is reached at the end, with the room over it given up", async (t) => {
  const layout = layOut(rowHeights, { view: 700 });
  t.after(layout.remove);
  const long = run("b1", ...Array.from({ length: 10 }, (_, i) => command(`c${i}`, `Step ${i + 1}`)));
  const core = new Core({ start: "0", end: "90", items: [long, message("m1", "Done.")] });
  core.mark = "your_turn";
  const page = await opened(t, core);
  const region = columnOf(page.root);
  await page.press("Show 5 earlier");
  region.scrollTop = 10_000;
  await act(async () => {
    region.dispatchEvent(new FakeEvent("scroll"));
  });
  assert.equal(layout.rect(page.item("m1")).bottom, layout.rect(region).bottom, "at the end");
  assert.ok(!page.found("conversation-flow")[0]?.style.paddingTop, "no room is kept");
});

const TURNS = 200;
const CALLS = 10;

// longTalk is turns of ten calls each, the last call of the last turn as given.
function longTalk(last: CallFact["state"]): Item[] {
  return Array.from({ length: TURNS }, (_, turn): Item[] => [
    prompt(`p${turn}`, `Turn ${turn}`),
    run(`b${turn}`, ...Array.from({ length: CALLS }, (_, i) => command(`c${turn}-${i}`, `Step ${i}`, turn === TURNS - 1 && i === CALLS - 1 ? last : "done"))),
  ]).flat();
}

test("a call's end in 200 turns of ten calls draws its own run and the line again, and nothing else", async (t) => {
  const window: { localStorage: Pick<Storage, "getItem">; bunkiRedraws?: () => Redraws } = {
    localStorage: { getItem: (key) => (key === REDRAWS_KEY ? "1" : null) },
  };
  countRedraws(window);
  t.after(() => countRedraws({ localStorage: { getItem: () => null } }));
  const core = new Core({ start: "0", end: "90", items: longTalk("running") });
  const page = await opened(t, core);
  const counts = () => {
    const all = window.bunkiRedraws?.();
    assert.ok(all !== undefined, "the count is on");
    return structuredClone(all);
  };
  const drawnSince = (was: Redraws) => {
    const now = counts();
    return Object.entries(now["item"] ?? {})
      .filter(([id, n]) => n !== was["item"]?.[id])
      .map(([id]) => id);
  };
  assert.equal(Object.keys(counts()["item"] ?? {}).length, 2 * TURNS, "every item counts its draws");

  // A read that finds nothing new draws no item.
  let was = counts();
  await page.read();
  assert.deepEqual(drawnSince(was), []);

  // Whether the session is at work reaches only the run with a call at work.
  const last = `b${TURNS - 1}`;
  for (const mark of ["your_turn", "working"] as const) {
    was = counts();
    core.mark = mark;
    await page.read();
    assert.deepEqual(drawnSince(was), [last], mark);
  }

  was = counts();
  const untouched = elements(page.root).filter((e) => e.hasAttribute("data-item") && e.getAttribute("data-item") !== last);
  const words = untouched.map((e) => e.textContent);
  core.parts = [{ start: "0", end: "90", items: longTalk("failed") }];
  await page.read();
  assert.match(page.item(last).textContent, /Failed/);
  assert.deepEqual(drawnSince(was), [last]);
  assert.ok((counts()["working-line"]?.[""] ?? 0) > (was["working-line"]?.[""] ?? 0), "the line is drawn again");
  const now = elements(page.root).filter((e) => e.hasAttribute("data-item") && e.getAttribute("data-item") !== last);
  assert.ok(now.length === untouched.length && now.every((e, i) => e === untouched[i]), "another item is another node");
  assert.deepEqual(now.map((e) => e.textContent), words);
});
