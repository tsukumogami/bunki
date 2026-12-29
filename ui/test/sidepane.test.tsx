// The pane beside a conversation on its own: its tabs, the button that gives it
// the conversation's place, and the Steps tab.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { SETTLE_MS } from "../src/cardPlace";
import { BACK, ENLARGE, SidePane, type PaneTab } from "../src/SidePane";
import { UNREADABLE_HISTORY, UNREADABLE_STEP, type StepLineState } from "../src/StepLine";
import { NO_STEPS, STEPS_LOST, StepsTab } from "../src/StepsTab";
import type { StepRun } from "../src/types";
import { elements, type FakeElement } from "./dom";
import { focused, withView, type View } from "./headerpage";

const NOW = Date.parse("2026-12-16T22:05:00Z");
const noop = () => {};
const RUN: StepRun = {
  id: "work-on-125",
  state: "running_the_tests",
  last_activity: "2026-12-16T22:00:00Z",
  history: [
    { state: "entry", entered_at: "2026-12-15T21:00:00Z" },
    { state: "implementation", entered_at: "2026-12-16T21:10:00Z" },
    { state: "running_the_tests", entered_at: "2026-12-16T21:50:00Z" },
  ],
};
const BARE: StepRun = { id: "scope-9", state: "review", last_activity: "2026-12-16T20:00:00Z" };

const steps = (state: StepLineState | undefined, lost = false) => <StepsTab steps={state} lost={lost} onGone={noop} now={NOW} timeZone="UTC" />;
const running = (...runs: StepRun[]): StepLineState => ({ status: "running", runs });

function within(el: FakeElement, name: string): FakeElement | undefined {
  return elements(el).find((e) => e.hasClass(name));
}

// rows is each step as it's read: its mark, its words and its time.
function rows(view: View): string[][] {
  return view.all("step-row").map((row) => [within(row, "step-done") !== undefined ? "done" : within(row, "mark-working") !== undefined ? "now" : "none", within(row, "step-words")?.textContent ?? "", within(row, "step-time")?.textContent ?? ""]);
}

function notes(view: View): string[] {
  return view.all("pane-note").map((e) => e.textContent);
}

function shownTips(view: View): string[] {
  return view.all("step-tip").filter((e) => !e.hasAttribute("hidden")).map((e) => e.textContent);
}

test("the steps stand oldest first, ticked but for the current one, with the day of a time that isn't today's", async () => {
  await withView(steps(running(RUN)), async (view) => {
    assert.deepEqual(rows(view), [
      ["done", "Entry", "15 Dec 21:00"],
      ["done", "Implementation", "21:10"],
      ["now", "Running the tests", "21:50"],
    ]);
    assert.deepEqual(view.all("step-row").map((r) => r.getAttribute("aria-current")), [null, null, "step"]);
    assert.equal(view.all("step-run-name").length, 0, "one workflow needs no name over it");
    assert.equal(view.find((e) => e.localName === "ol")?.getAttribute("aria-label"), "Steps of work-on-125");
  });
});

test("several workflows have a list each under their names, in the order they came", async () => {
  await withView(steps(running(RUN, BARE)), async (view) => {
    assert.deepEqual(view.all("step-run-name").map((e) => e.textContent), ["work-on-125", "scope-9"]);
    assert.equal(view.all("step-rows").length, 2);
    assert.deepEqual(rows(view).at(-1), ["now", "Review", ""], "the current step is known without the history, but not its time");
    assert.deepEqual(notes(view), [UNREADABLE_HISTORY]);
  });
});

test("a workflow on its own whose history the core left out says so, over the step it's at", async () => {
  await withView(steps(running(BARE)), async (view) => {
    assert.deepEqual(notes(view), ["The step history can't be read."]);
    assert.deepEqual(rows(view), [["now", "Review", ""]]);
    await view.draw(steps(running({ ...BARE, history: [{ state: "review", entered_at: "2026-12-16T20:00:00Z" }] })));
    assert.deepEqual(notes(view), [], "with a history there's nothing to say");
  });
});

test("none, unreadable and a lost connection are each said in a sentence, and nothing is said before the first read", async () => {
  const cases: [StepLineState | undefined, boolean, string][] = [
    [undefined, false, "Loading..."],
    [{ status: "none" }, false, NO_STEPS],
    [{ status: "unreadable" }, false, UNREADABLE_STEP],
    [running(RUN), true, STEPS_LOST],
    [undefined, true, STEPS_LOST],
  ];
  for (const [state, lost, said] of cases) {
    await withView(steps(state, lost), async (view) => {
      assert.deepEqual(notes(view), [said]);
      assert.equal(view.all("step-row").length, 0);
    });
  }
});

test("a step's name as koto has it and its full time show by pointer and by key", async () => {
  await withView(steps(running(RUN)), async (view) => {
    const row = view.all("step-row")[2]!;
    const words = "running_the_tests16 December 2026, 21:50:00";
    assert.deepEqual(shownTips(view), []);
    assert.equal(row.getAttribute("tabindex"), "0");
    await view.send(row, "pointerover");
    assert.deepEqual(shownTips(view), [words]);
    assert.ok(row.hasClass("told"));
    await view.send(row, "pointerout");
    assert.deepEqual(shownTips(view), []);
    await view.send(row, "focusin");
    assert.deepEqual(shownTips(view), [words]);
    await view.send(row, "focusout");
    assert.deepEqual(shownTips(view), []);
    const tip = within(row, "step-tip");
    assert.equal(row.getAttribute("aria-describedby"), tip?.getAttribute("id"));
  });
});

test("a step's short time and its full one are the same moment, in the reader's zone", async () => {
  const late: StepRun = { ...BARE, history: [{ state: "review", entered_at: "2026-12-16T02:30:07Z" }] };
  await withView(<StepsTab steps={running(late)} lost={false} onGone={noop} now={NOW} timeZone="America/New_York" />, async (view) => {
    assert.deepEqual(rows(view), [["now", "Review", "15 Dec 21:30"]]);
    await view.send(view.all("step-row")[0]!, "focusin");
    assert.deepEqual(shownTips(view), ["review15 December 2026, 21:30:07"]);
  });
});

test("one row at a time shows its words, the pointer's before the focus's", async () => {
  await withView(steps(running(RUN)), async (view) => {
    const [first, second] = view.all("step-row");
    await view.send(first!, "focusin");
    await view.send(second!, "pointerover");
    assert.deepEqual(shownTips(view), ["implementation16 December 2026, 21:10:00"]);
    await view.send(second!, "pointerout");
    assert.deepEqual(shownTips(view), ["entry15 December 2026, 21:00:00"]);
  });
});

test("a step that goes from under the pointer leaves the words to the focus", async () => {
  await withView(steps(running(RUN, BARE)), async (view) => {
    await view.send(view.all("step-row")[3]!, "pointerover");
    await view.draw(steps(running(RUN)));
    assert.deepEqual(shownTips(view), []);
    await view.send(view.all("step-row")[0]!, "focusin");
    assert.deepEqual(shownTips(view), ["entry15 December 2026, 21:00:00"]);
  });
});

test("only the two rows at the top have their words under them, so the last never makes the pane scroll", async () => {
  await withView(steps(running(RUN, BARE)), async (view) => {
    assert.deepEqual(view.all("step-tip").map((e) => e.hasClass("up")), [false, false, true, true]);
  });
});

test("a step whose name has no words is shown by its name", async () => {
  await withView(steps(running({ ...BARE, state: "__" })), async (view) => {
    assert.deepEqual(rows(view), [["now", "__", ""]]);
  });
});

const word = (name: string, label: string): PaneTab => ({ name, label, draw: () => <p className="shown">{label} of it</p> });
const TWO: [PaneTab, PaneTab] = [word("a", "First"), word("b", "Second")];

function tabs(view: View): (string | null)[][] {
  return view.all("pane-tab").map((e) => [e.textContent, e.getAttribute("aria-selected"), e.getAttribute("tabindex")]);
}

test("the arrow keys, Home and End go round the tabs, which take one Tab together", async () => {
  await withView(<SidePane tabs={TWO} session="x" over={false} onSize={noop} />, async (view) => {
    assert.deepEqual(tabs(view), [["First", "true", "0"], ["Second", "false", "-1"]]);
    view.button("First").focus();
    for (const [key, at] of [["ArrowRight", "Second"], ["ArrowRight", "First"], ["ArrowLeft", "Second"], ["Home", "First"], ["End", "Second"]] as const) {
      const event = await view.key(key);
      assert.ok(event.defaultPrevented, key);
      assert.equal(focused()?.textContent, at, key);
      assert.equal(view.all("shown")[0]?.textContent, `${at} of it`, key);
    }
    const panel = view.role("tabpanel");
    assert.equal(panel?.getAttribute("aria-labelledby"), view.button("Second").getAttribute("id"));
    assert.equal(view.button("Second").getAttribute("aria-controls"), panel?.getAttribute("id"));
    assert.ok(!(await view.key("x")).defaultPrevented);
  });
});

test("the button enlarges the pane and then goes back, and keeps the focus", async () => {
  let presses = 0;
  const pane = (over: boolean) => <SidePane tabs={TWO} session="x" over={over} onSize={() => presses++} edge={<div className="the-edge" />} />;
  await withView(pane(false), async (view) => {
    const button = view.button(ENLARGE);
    button.focus();
    assert.equal(view.all("the-edge").length, 1);
    await view.press(ENLARGE);
    await view.draw(pane(true));
    assert.ok(!view.has(ENLARGE));
    assert.ok(view.button(BACK) === button, "it's the same button");
    assert.ok(focused() === button);
    assert.equal(view.all("the-edge").length, 0, "nothing to drag in the conversation's place");
    await view.press(BACK);
    assert.equal(presses, 2);
  });
});

test("a second click of a double click does nothing once the pane has changed its place, and a key does", async () => {
  let presses = 0;
  const pane = (over: boolean) => <SidePane tabs={TWO} session="x" over={over} onSize={() => presses++} />;
  await withView(pane(false), async (view) => {
    await view.draw(pane(true));
    const at = performance.now();
    await view.send(view.button(BACK), "click", { detail: 2, timeStamp: at });
    assert.equal(presses, 0);
    await view.send(view.button(BACK), "click", { detail: 0, timeStamp: at });
    assert.equal(presses, 1);
    await view.send(view.button(BACK), "click", { detail: 1, timeStamp: at + SETTLE_MS + 1 });
    assert.equal(presses, 2);
  });
});

test("another session keeps the tab, not the content, and the focus goes from a step to the tab", async () => {
  const pane = (session: string, state: StepLineState) => (
    <SidePane tabs={[{ name: "steps", label: "Steps", draw: (onGone) => <StepsTab steps={state} lost={false} onGone={onGone} now={NOW} timeZone="UTC" /> }, TWO[1]]} session={session} over={false} onSize={noop} />
  );
  await withView(pane("x", running(RUN)), async (view) => {
    const old = view.all("step-row")[0]!;
    old.focus();
    await view.draw(pane("y", running(BARE)));
    assert.deepEqual(rows(view), [["now", "Review", ""]]);
    assert.equal(focused()?.textContent, "Steps");
    // A session with no steps takes the row away without a change of session.
    view.all("step-row")[0]!.focus();
    await view.draw(pane("y", { status: "none" }));
    assert.equal(focused()?.textContent, "Steps");
    // The focus that's elsewhere is left where it is.
    await view.draw(pane("y", running(BARE)));
    view.button(ENLARGE).focus();
    await view.draw(pane("y", { status: "none" }));
    assert.equal(focused()?.getAttribute("aria-label"), ENLARGE);
  });
});

test("a new step leaves the focus on the row that had it", async () => {
  const grown: StepRun = { ...RUN, state: "review", history: [...RUN.history!, { state: "review", entered_at: "2026-12-16T22:04:00Z" }] };
  await withView(steps(running(RUN)), async (view) => {
    const row = view.all("step-row")[1]!;
    row.focus();
    await view.draw(steps(running(grown)));
    assert.equal(rows(view).length, 4);
    assert.deepEqual(rows(view)[2]?.[0], "done");
    assert.ok(focused() === row);
  });
});
