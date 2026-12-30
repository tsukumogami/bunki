// The conversation's header: the name, the state's word and the step on two
// lines, the words in full by pointer and by key, and what stands under its
// line.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { readStylesheet, type CssNode } from "../scripts/css.mjs";
import { ExpandContext, type Expanding } from "../src/ExpandButton";
import { PRESENCE_FAILED } from "../src/presence";
import { RemoveNotice, REMOVE_UNKNOWN } from "../src/RemoveQuestion";
import { WaitItems } from "../src/ConversationHeader";
import type { Need, TaskEntry } from "../src/types";
import { sessionWait, STALE_TITLE, type SessionWait, type WaitRead } from "../src/waits";
import { FakeElement } from "./dom";
import { withView, type View } from "./headerpage";
import { WholeHeader } from "./wholeheader";

const RUNS = [
  { id: "old", state: "entry", last_activity: "2026-12-16T21:00:00Z" },
  { id: "work-on-125", state: "running_the_tests", last_activity: "2026-12-16T22:00:00Z" },
];

function tips(view: View): string[] {
  return view.all("head-tip").filter((e) => !e.hasAttribute("hidden")).map((e) => e.textContent);
}

// withWidths lets the fake DOM say how wide the name is and how much shows.
async function withWidths(widths: { scroll: number; client: number }, run: (resized: () => void) => Promise<void>): Promise<void> {
  const watchers = new Set<() => void>();
  Object.defineProperty(FakeElement.prototype, "scrollWidth", { configurable: true, get: () => widths.scroll });
  Object.defineProperty(FakeElement.prototype, "clientWidth", { configurable: true, get: () => widths.client });
  Reflect.set(
    globalThis,
    "ResizeObserver",
    class {
      constructor(private readonly call: () => void) {}
      observe() {
        watchers.add(this.call);
      }
      disconnect() {
        watchers.delete(this.call);
      }
    },
  );
  try {
    await run(() => watchers.forEach((call) => call()));
    assert.equal(watchers.size, 0, "the watcher goes with the header");
  } finally {
    Reflect.deleteProperty(FakeElement.prototype, "scrollWidth");
    Reflect.deleteProperty(FakeElement.prototype, "clientWidth");
    Reflect.deleteProperty(globalThis, "ResizeObserver");
  }
}

test("the header has the name, then the state's word, a dot and the last active workflow's step in words", async () => {
  await withView(<WholeHeader name="fix-report-0" mark="working" steps={{ status: "running", runs: RUNS }} />, async (view) => {
    assert.equal(view.all("head-name")[0]?.textContent, "fix-report-0");
    assert.equal(view.all("mark-word")[0]?.textContent, "Working");
    assert.equal(view.all("head-mark")[0]?.textContent, "Working· ", "the dot stays with the word, and shows however long the step is");
    assert.equal(view.all("head-step")[0]?.textContent, "Running the testsrunning_the_tests", "the raw name is there for its tip");
    assert.deepEqual(tips(view), [], "and not shown");
    assert.equal(view.all("head-lines").length, 0, "the workflows and their history stand in the pane alone");
  });
});

test("the raw name of the step shows while the pointer is on it and while it has the focus", async () => {
  await withView(<WholeHeader name="x" mark="working" steps={{ status: "running", runs: RUNS }} />, async (view) => {
    const step = view.all("head-step-words")[0];
    assert.ok(step);
    assert.equal(step.getAttribute("tabindex"), "0", "a key reaches it");
    const tip = view.role("tooltip");
    assert.ok(tip !== undefined && step.getAttribute("aria-describedby") === tip.getAttribute("id"), "a screen reader reads it with the step");
    for (const [on, off] of [
      ["focusin", "focusout"],
      ["pointerover", "pointerout"],
    ] as const) {
      await view.send(step, on);
      assert.deepEqual(tips(view), ["running_the_tests"], on);
      await view.send(step, off);
      assert.deepEqual(tips(view), [], off);
    }
  });
});

test("the button that expands the conversation stands left of the menu, and only where the window gives one", async () => {
  const pressed: unknown[] = [];
  const at = (expand: Expanding["expand"]) => (
    <ExpandContext value={{ expand, onPress: (e) => void pressed.push(e.to), onFocusGone: () => {} }}>
      <WholeHeader name="fix-report-0" mark="working" menu={<button type="button">menu</button>} />
    </ExpandContext>
  );
  const to = { folded: true, paneOpen: false };
  await withView(at({ name: "Expand the conversation", back: false, to }), async (view) => {
    const head = () => (view.all("conversation-head")[0] as FakeElement).childNodes.slice(1) as FakeElement[];
    assert.deepEqual(head().map((e) => e.getAttribute("aria-label") ?? e.textContent), ["Expand the conversation", "menu"]);
    await view.send(head()[0] as FakeElement, "click");
    assert.deepEqual(pressed, [to]);
    await view.draw(at(undefined));
    assert.deepEqual(head().map((e) => e.textContent), ["menu"]);
  });
});

test("without a step there's no dot and no empty place", async () => {
  for (const steps of [undefined, { status: "none" } as const, { status: "unreadable" } as const, { status: "running", runs: [{ id: "a", state: "__", last_activity: "" }] } as const]) {
    await withView(<WholeHeader name="x" mark="working" steps={steps === undefined ? undefined : { ...steps, ...("runs" in steps ? { runs: [...steps.runs] } : {}) } as never} />, async (view) => {
      assert.equal(view.all("head-step").length, 0);
      assert.ok(!view.all("conversation-head")[0]?.textContent.includes("·"));
    });
  }
  await withView(<WholeHeader name="x" />, async (view) => {
    assert.equal(view.all("head-state").length, 0, "nor a second line before the list is read");
    assert.equal(view.all("head-lines").length, 0);
  });
});

test("a name cut off can be read in full by pointer and key, and one that fits takes no Tab", async () => {
  const widths = { scroll: 100, client: 100 };
  const long = "a-long-name ".repeat(20).trim();
  await withWidths(widths, async (resized) => {
    await withView(<WholeHeader name={long} mark="working" />, async (view) => {
      const name = () => view.all("head-name")[0] as FakeElement;
      await view.send(name(), "pointerover");
      assert.deepEqual(tips(view), [], "nothing to add to a name that fits");
      assert.equal(name().getAttribute("tabindex"), null);
      await view.send(name(), "pointerout");
      widths.scroll = 300;
      const { act } = await import("react");
      await act(async () => resized());
      assert.equal(name().getAttribute("tabindex"), "0");
      for (const [on, off] of [
        ["focusin", "focusout"],
        ["pointerover", "pointerout"],
      ] as const) {
        await view.send(name(), on);
        assert.deepEqual(tips(view), [long], on);
        await view.send(name(), off);
        assert.deepEqual(tips(view), [], off);
      }
      widths.client = 300;
      await view.draw(<WholeHeader name="short" mark="working" />);
      assert.equal(name().getAttribute("tabindex"), null, "measured again for another name");
    });
  });
});

test("the wait's line, a removal's notice and what else goes wrong stand under the header, in that order, without the wait's items or the step", async () => {
  const wait: SessionWait = { mark: "waiting", line: "It waits for you.", items: ["one", "two"], recorded: "Recorded at 10:00", stale: true } as unknown as SessionWait;
  await withView(
    <WholeHeader name="x" nameId="the-name" mark="your_turn" wait={wait} steps={{ status: "unreadable" }} presenceFailed unlisted loading notice={<RemoveNotice state="unknown" />} />,
    async (view) => {
      const lines = view.all("head-lines")[0];
      assert.ok(lines);
      let at = -1;
      for (const said of ["It waits for you.", REMOVE_UNKNOWN, PRESENCE_FAILED, "This session is no longer listed.", "Loading..."]) {
        const next = lines.textContent.indexOf(said, at + 1);
        assert.ok(next > at, `${said} is there, in its order`);
        at = next;
      }
      for (const elsewhere of ["one", "two", "Recorded at 10:00", "The workflow step can't be read."]) {
        assert.ok(!lines.textContent.includes(elsewhere), `${elsewhere} stands somewhere else`);
      }
      assert.equal(view.all("conversation-wait")[0]?.getAttribute("title"), STALE_TITLE);
      const names = view.role("group")?.getAttribute("aria-labelledby")?.split(" ") ?? [];
      assert.equal(names[0], "the-name");
      assert.deepEqual(names.map((id) => view.find((e) => e.getAttribute("id") === id)?.textContent), ["x", view.all("mark-word")[0]?.textContent, "It waits for you."]);
    },
  );
});

test("where the wait's line says all of it, the time it was recorded follows in a second paragraph, and without a known time there's no second paragraph", async () => {
  const wait = { mark: "waiting", line: "It waits for you.", items: ["It waits for you."] } as unknown as SessionWait;
  for (const recorded of ["Recorded 5 min", undefined]) {
    await withView(<WholeHeader name="x" mark="your_turn" wait={recorded === undefined ? wait : { ...wait, recorded }} />, async (view) => {
      const said = (view.all("conversation-wait-line")[0] as FakeElement).childNodes.map((e) => e.textContent);
      assert.deepEqual(said, recorded === undefined ? ["It waits for you."] : ["It waits for you.", recorded]);
    });
  }
});

test("once a question is answered neither its line nor when it was recorded is left under the header", async () => {
  const id = "a1b2c3d4-0000-4000-8000-000000000001";
  const now = Date.parse("2026-12-17T10:00:00Z");
  const asker: TaskEntry = { id: "a", name: "a", created: null, agent: "claude", workspace_root: "/ws", mark: "your_turn" };
  const need: Need = { identity: id, need_kind: "ask", text: "Pick a port", shortened: false, notify_text: "Pick a port", choices: [], age_seconds: 60, raised_by: { name: "anchor-a", task_id: "a" } };
  const read: WaitRead = {
    state: "read",
    doc: {
      status: "ok",
      armed: true,
      reason: "koto",
      session: "anchor-a",
      wait: { recorded_at: "2026-12-17T09:31:00Z", activity_hook: "seen", items: [{ kind: "need", needs: [id], met: false }], ended_at: null },
      needs: [{ identity: id, need_kind: "ask", blocking: true }],
    },
  };
  const waitOf = (task: TaskEntry, needs: Need[], settled: string[]) =>
    sessionWait(task, read, { needs: new Map([["a", { state: "ok", needs, settled, unread: false, familyUnread: false }]]), names: new Map(), now, timeZone: "UTC" });
  const drawn = (task: TaskEntry, wait: SessionWait) => (
    <>
      <WholeHeader name="a" mark={task.mark} wait={wait} />
      <WaitItems lineId="line-id" wait={wait} />
    </>
  );
  const under = (view: View) => view.all("head-lines")[0]?.textContent ?? "";
  // The session goes to work with the answer, or the needs answer has it as
  // settled while the session still stands stopped on it.
  for (const [why, task, settled] of [
    ["the session works again", { ...asker, mark: "working" }, []],
    ["the question is settled, and the session still stopped", asker, [id]],
  ] as const) {
    await withView(drawn(asker, waitOf(asker, [need], [])), async (view) => {
      assert.equal(under(view), "Waiting on you: Ask Pick a portRecorded 29 min", why);
      assert.equal(view.all("conversation-wait-items").length, 0, why);
      await view.draw(drawn(task, waitOf(task, [], [...settled])));
      assert.doesNotMatch(under(view), /Pick a port|Recorded/, why);
      assert.ok(!view.root.textContent.includes("Pick a port"), why);
      if (task.mark === "working") {
        assert.ok(!view.root.textContent.includes("Recorded"), why);
      }
    });
  }
});

test("the lines under the header are no stop for Tab: their box never scrolls", async () => {
  await withView(<WholeHeader name="x" mark="working" presenceFailed />, async (view) => {
    const box = view.all("conversation-top")[0];
    assert.deepEqual(["tabindex", "role", "aria-labelledby"].map((name) => box?.getAttribute(name) ?? null), [null, null, null]);
  });
});

test("the state reads Can't tell when nothing says what the session does, whatever else is known", async () => {
  for (const known of [{}, { wait: { kind: "agent", mark: "will_resume" } as unknown as SessionWait }]) {
    await withView(<WholeHeader name="x" mark="your_turn" cantTell {...known} />, async (view) => {
      assert.equal(view.all("mark-word")[0]?.textContent, "Can't tell");
    });
  }
});

test("a session that can't take messages says why as its state", async () => {
  await withView(<WholeHeader name="x" mark="your_turn" gone="instance-gone" />, async (view) => {
    assert.equal(view.all("mark-word")[0]?.textContent, "Session gone");
  });
});

test("the name is one line that ends in an ellipsis, and the header closes with a line", () => {
  type StyleRule = Extract<CssNode, { type: "rule" }>;
  const rules = readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css").filter((n): n is StyleRule => n.type === "rule");
  const of = (selector: string) =>
    new Map(rules.filter((r) => r.media === null && r.selectors.includes(selector)).flatMap((r) => r.declarations).map((d) => [d.property, d.value]));
  const name = of(".conversation-head .head-name");
  assert.deepEqual([name.get("white-space"), name.get("text-overflow"), name.get("overflow")], ["nowrap", "ellipsis", "hidden"]);
  assert.equal(of(".conversation-head").get("border-bottom"), "1px solid var(--line)");
  assert.equal(of(".head-step-words:focus-visible").get("outline-offset"), "0", "the step's ring stays off the dot before it");
  assert.equal(of(".head-mark").get("white-space"), "nowrap", "the dot never leaves the word's line");
  assert.equal(of(".head-dot").get("white-space"), "pre", "and keeps the space after it");
  assert.equal(of(".conversation-head").get("align-items"), "center");
  assert.equal(of(".head-button").get("height"), "32px", "the menu's place counts on it");
  assert.equal(of(".more-menu").get("top"), "calc(50% + 19px)", "under the dots, which stand in the middle with or without the second line");
  const lines = of(".head-lines");
  assert.equal(lines.get("overflow-wrap"), "anywhere", "a long step name widens none of the lines");
  for (const property of ["height", "max-height", "overflow", "overflow-y"]) {
    assert.equal(lines.get(property), undefined, `the lines get no ${property} of their own`);
  }
});
