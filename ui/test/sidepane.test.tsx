// The pane beside a conversation on its own: its tabs, the button that gives it
// the conversation's place, and the Steps tab.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { Profiler } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { SETTLE_MS } from "../src/cardPlace";
import { BACK, ENLARGE, SidePane, type PaneTab } from "../src/SidePane";
import { UNREADABLE_HISTORY, UNREADABLE_STEP, type StepLineState } from "../src/StepLine";
import { NO_STEPS, STEPS_LOST, StepsTab } from "../src/StepsTab";
import type { StepRun } from "../src/types";
import { all, readMarkup, readSheet } from "./cascade";
import { elements, FakeElement } from "./dom";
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

test("a step's time is 13 pixels on the line of its words, beside the conversation and in its place", () => {
  const sheet = readSheet(readFileSync("src/styles.css", "utf8"), "src/styles.css");
  for (const [over, words] of [[false, "row"], [true, "talk"]] as const) {
    const page = readMarkup(
      renderToStaticMarkup(
        <body>
          <div className="layout">
            <SidePane tabs={[{ name: "steps", label: "Steps", draw: () => steps(running(RUN)) }]} session="one" over={over} onSize={noop} />
          </div>
        </body>,
      ),
    );
    const looks = (name: string) => [...new Set(all(page).filter((e) => e.classes.has(name)).map((e) => [sheet.inherited(e, "font-size"), sheet.inherited(e, "line-height"), sheet.style(e).get("align-self")].join(" ")))];
    assert.deepEqual(looks("step-time"), ["var(--t-word) var(--lh-word) baseline"], `over: ${over}`);
    assert.deepEqual(looks("step-words"), [`var(--t-${words}) var(--lh-${words}) baseline`], `over: ${over}`);
  }
  assert.match(readFileSync("src/tokens.css", "utf8"), /--t-word: 13px;/);
});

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
    // RUN was active last, so one of the two orders isn't that of the activity.
    await view.draw(steps(running(BARE, RUN)));
    assert.deepEqual(view.all("step-run-name").map((e) => e.textContent), ["scope-9", "work-on-125"]);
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

// Placed is the pane's scrolling part, 88 to bottom in the window, with the rows
// one under the other from its top, scrolled by a test. The box is 58 high, as
// two lines are.
class Placed {
  scrolled = 0;
  resized = () => {};
  // tall is how high the words are, and bar says that scrollbars take room: words
  // that stand out below bring one, and every row is a line higher beside it.
  tall = 58;
  bar = false;

  constructor(
    readonly view: View,
    readonly rowHeight: number,
    public bottom: number,
  ) {}

  rect(el: FakeElement): { top: number; bottom: number; height: number } {
    const row = this.rowHeight + (this.bar && this.standsOut() ? 20 : 0);
    const at = 88 + this.view.all("step-row").indexOf(el) * row - this.scrolled;
    const [top, height] = el.hasClass("pane-body") ? [88, this.bottom - 88] : el.hasClass("step-tip") ? [0, this.tall] : [at, row];
    return { top, bottom: top + height, height };
  }

  private standsOut(): boolean {
    const rows = this.view.all("step-row");
    const told = rows.findIndex((r) => r.hasClass("told"));
    const { top } = Reflect.get(within(rows[told]!, "step-tip")!, "style") as { top?: string };
    return 88 + told * this.rowHeight - this.scrolled + Number.parseFloat(top || "0") + this.tall > this.bottom;
  }

  // scroll brings a row's top to a place in the window.
  async scroll(row: number, to: number): Promise<void> {
    this.scrolled = 88 + row * this.rowHeight - to;
    await this.view.send(this.view.all("pane-body")[0]!, "scroll");
  }

  // box is where the shown box stands in the window.
  box(): [number, number] {
    const row = this.view.all("step-row").find((r) => r.hasClass("told"))!;
    const { top } = Reflect.get(within(row, "step-tip")!, "style") as { top: string };
    const at = this.rect(row).top + Number.parseFloat(top);
    return [at, at + this.tall];
  }
}

// The words are placed in the real pane, whose scrolling part StepsTab finds by its class.
const drawnIn = (draw: PaneTab["draw"]) => <SidePane tabs={[{ name: "steps", label: "Steps", draw }]} session="x" over={false} onSize={noop} />;
const inPane = (...runs: StepRun[]) => drawnIn(() => steps(running(...runs)));

async function placed(bottom: number, rowHeight: number, body: (at: Placed) => Promise<void>): Promise<void> {
  let at: Placed | undefined;
  let watching = 0;
  Reflect.set(FakeElement.prototype, "getBoundingClientRect", function (this: FakeElement) {
    return at!.rect(this);
  });
  Reflect.set(
    globalThis,
    "ResizeObserver",
    class {
      constructor(private readonly call: () => void) {}
      observe(el: FakeElement) {
        assert.ok(el.hasClass("pane-body"));
        watching++;
        at!.resized = this.call;
      }
      disconnect() {
        watching--;
      }
    },
  );
  try {
    await withView(inPane(RUN, BARE), async (view) => {
      at = new Placed(view, rowHeight, bottom);
      await body(at);
    });
    assert.equal(watching, 0, "nothing watches the pane once the tab has gone");
  } finally {
    Reflect.deleteProperty(FakeElement.prototype, "getBoundingClientRect");
    Reflect.deleteProperty(globalThis, "ResizeObserver");
  }
}

for (const [size, bottom, height] of [["a window 500 high", 500, 34], ["480x320", 320, 38]] as const) {
  test(`in ${size} a step's words stand under a row at the top of the scrolled list, and over every row with room there`, async () => {
    await placed(bottom, height, async (at) => {
      const row = at.view.all("step-row")[2]!;
      for (const [come, go] of [["pointerover", "pointerout"], ["focusin", "focusout"]] as const) {
        for (const [top, box] of [[88, 88 + height], [78, 78 + height], [145, 145 + height], [146, 88], [bottom - height, bottom - height - 58]] as const) {
          await at.scroll(2, top);
          await at.view.send(row, come);
          assert.deepEqual(at.box(), [box, box + 58], `${come} at ${top}`);
          await at.view.send(row, go);
        }
      }
      // By key the row has the focus first and is scrolled to after.
      await at.view.send(row, "focusin");
      await at.scroll(2, 88);
      assert.equal(at.box()[0], 88 + height, "scrolled to the top");
      await at.scroll(2, bottom - height);
      assert.equal(at.box()[1], bottom - height, "and back down");
    });
  });
}

test("where neither side of a row has room, a step's words lie over the row, inside what the list shows", async () => {
  await placed(188, 34, async (at) => {
    const row = at.view.all("step-row")[2]!;
    for (const [top, box] of [[128, 88], [108, 130]] as const) {
      await at.scroll(2, top);
      await at.view.send(row, "pointerover");
      assert.deepEqual(at.box(), [box, box + 58], `at ${top}`);
      await at.view.send(row, "pointerout");
    }
  });
  const css = readFileSync("src/styles.css", "utf8");
  assert.match(/\n\.head-tip \{([^}]*)\}/.exec(css)?.[1] ?? "", /pointer-events: none;/, "the pointer goes through it to the row, so it doesn't come and go");
  assert.doesNotMatch(/\n\.step-tip \{([^}]*)\}/.exec(css)?.[1] ?? "pointer-events", /pointer-events/);
});

test("words higher than all the pane shows stand in their row, so the list scrolls past them, until they go", async () => {
  await placed(188, 34, async (at) => {
    const row = at.view.all("step-row")[2]!;
    const tip = within(row, "step-tip")!;
    const top = () => (Reflect.get(tip, "style") as { top?: string }).top ?? "";
    at.tall = 101;
    await at.view.send(row, "focusin");
    assert.deepEqual([tip.hasClass("in-row"), top()], [true, ""]);
    // In the row they're wider, so less high. They stay while the list scrolls.
    at.tall = 80;
    await at.scroll(2, 40);
    await at.view.draw(inPane(RUN, BARE));
    assert.deepEqual([tip.hasClass("in-row"), top()], [true, ""], "they jumped out of the row");
    await at.view.send(row, "focusout");
    assert.ok(!tip.hasClass("in-row"));
    at.tall = 100;
    await at.view.send(row, "focusin");
    assert.ok(!tip.hasClass("in-row"), "words as high as the pane fit in it");
  });
  const css = readFileSync("src/styles.css", "utf8");
  assert.match(/\n\.step-tip\.in-row \{([^}]*)\}/.exec(css)?.[1] ?? "", /position: relative;[^}]*flex: 0 0 100%;/);
  assert.match(/\n\.step-row \{([^}]*)\}/.exec(css)?.[1] ?? "", /flex-wrap: wrap;/, "they'd stand beside the step");
});

test("where scrollbars take room, a step's words stand at the row as it is once the scrollbar they brought has gone", async () => {
  await placed(260, 34, async (at) => {
    at.bar = true;
    at.tall = 150;
    await at.scroll(2, 130);
    // At the row's own top the words end at 280, so the scrollbar comes and the row
    // is at 170. There's more room over it then, and under it once the bar has gone.
    await at.view.send(at.view.all("step-row")[2]!, "pointerover");
    assert.deepEqual(at.box(), [110, 260], "they stand where the row was beside the scrollbar");
  });
});

test("a step's words move with the list when another workflow comes on top, and with the pane's size", async () => {
  await placed(500, 34, async (at) => {
    // The other workflow's one row is the fourth, with room over it.
    const row = at.view.all("step-row")[3]!;
    await at.view.send(row, "focusin");
    assert.deepEqual(at.box(), [132, 190]);
    await at.view.draw(inPane(BARE, RUN));
    assert.ok(at.view.all("step-row")[0] === row, "it's the first row now");
    assert.deepEqual(at.box(), [122, 180]);
    await at.view.draw(inPane(RUN, BARE));
    assert.deepEqual(at.box(), [132, 190]);

    await at.scroll(3, 100);
    assert.deepEqual(at.box(), [134, 192]);
    at.bottom = 160;
    at.resized();
    assert.deepEqual(at.box(), [102, 160], "in a pane made low there's no room under it either");
  });
});

test("measuring where a step's words stand comes to rest: with nothing changed it sets nothing and draws nothing", async () => {
  await placed(500, 34, async (at) => {
    let drawn = 0;
    const counted = () =>
      drawnIn(() => (
        <Profiler id="steps" onRender={() => void drawn++}>
          {steps(running(RUN))}
        </Profiler>
      ));
    await at.view.draw(counted());
    const row = at.view.all("step-row")[2]!;
    const style = Reflect.get(within(row, "step-tip")!, "style") as { top?: string };
    let top = style.top;
    let sets = 0;
    Object.defineProperty(style, "top", {
      get: () => top,
      set: (to: string) => {
        sets++;
        top = to;
      },
    });
    drawn = 0;
    await at.view.send(row, "focusin");
    assert.deepEqual([drawn, sets], [1, 1], "drawn once with the words, which are placed once");
    await at.scroll(2, at.rect(row).top);
    at.resized();
    await at.view.draw(counted());
    assert.deepEqual([drawn, sets], [2, 1], "one drawing, which the test asked for");
    await at.scroll(2, 88);
    assert.deepEqual([drawn, sets], [2, 2], "another place is set without a drawing");
    await at.view.send(row, "focusout");
    await at.scroll(2, 300);
    assert.equal(sets, 2, "a row whose words are hidden again isn't measured any more");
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
