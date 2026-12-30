// The line that says what a session is doing now (src/WorkingLine.tsx), with a
// made-up clock: no test waits for real time.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test, type TestContext } from "node:test";
import { act, Profiler, type ReactElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { WorkingLine, type LineClock } from "../src/WorkingLine";
import type { CallFact } from "../src/types";
import { call, read } from "./calls";
import { all, readMarkup, readSheet } from "./cascade";
import { elements, FakeElement, installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
const { createRoot } = await import("react-dom/client");

const START = Date.parse("2026-12-29T10:00:00Z");
const at = (seconds: number) => new Date(START + seconds * 1000).toISOString();

// MadeClock goes on only when a test says so, and rings what's due on the way.
class MadeClock implements LineClock {
  time = START;
  woken = 0;
  waiting = new Set<{ due: number; then: () => void }>();

  now(): number {
    return this.time;
  }

  after(ms: number, then: () => void): () => void {
    const one = { due: this.time + ms, then };
    this.waiting.add(one);
    return () => this.waiting.delete(one);
  }

  async go(seconds: number): Promise<void> {
    const end = this.time + seconds * 1000;
    for (;;) {
      const next = [...this.waiting].filter((w) => w.due <= end).sort((a, b) => a.due - b.due)[0];
      if (next === undefined) {
        break;
      }
      this.time = next.due;
      this.waiting.delete(next);
      this.woken++;
      await act(async () => next.then());
    }
    this.time = end;
  }
}

async function draw(t: TestContext, view: ReactElement) {
  const container = new FakeElement("div", dom.document);
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  const show = (next: ReactElement) => act(async () => root.render(next));
  await show(view);
  t.after(() => act(async () => root.unmount()));
  return { show, text: () => container.textContent, nodes: () => elements(container).filter((e) => e !== container) };
}

const running = (about: string, seconds = 0) => call("command", about, "running", at(seconds));

test("one call at work for 40 seconds, counting on with nothing else drawn again", async (t) => {
  const clock = new MadeClock();
  let beside = 0;
  const Beside = () => {
    beside++;
    return <i>beside</i>;
  };
  let commits = 0;
  const calls = [running("Run the import tests")];
  const page = await draw(
    t,
    <>
      <Beside />
      <Profiler id="line" onRender={() => commits++}>
        <WorkingLine calls={calls} working clock={clock} />
      </Profiler>
    </>,
  );
  assert.equal(page.text(), "besideRunning the import tests");
  await clock.go(40);
  assert.equal(page.text(), "besideRunning the import tests, 40 seconds so far");
  await clock.go(1);
  assert.equal(page.text(), "besideRunning the import tests, 41 seconds so far");
  assert.equal(beside, 1);
  assert.equal(commits, 42);
});

test("after a minute it wakes once a minute", async (t) => {
  const clock = new MadeClock();
  const page = await draw(t, <WorkingLine calls={[running("Ran npm")]} working clock={clock} />);
  await clock.go(60);
  assert.equal(page.text(), "Running npm, 1 minute so far");
  const before = clock.woken;
  await clock.go(120);
  assert.equal(page.text(), "Running npm, 3 minutes so far");
  assert.equal(clock.woken - before, 2);
});

test("a second that turns while the line is drawn shows at once, not a step later", async (t) => {
  // SlowClock goes on by two milliseconds with each reading.
  class SlowClock extends MadeClock {
    override now(): number {
      const now = this.time;
      this.time += 2;
      return now;
    }
  }
  const clock = new SlowClock();
  clock.time = START + 4_999;
  const page = await draw(t, <WorkingLine calls={[running("Ran npm")]} working clock={clock} />);
  assert.equal(page.text(), "Running npm, 4 seconds so far");
  await clock.go(0.01);
  assert.equal(page.text(), "Running npm, 5 seconds so far");
});

test("of three calls it says the last started and how many more, and with none it says Working", async (t) => {
  const clock = new MadeClock();
  const three = [running("Ran npm"), running("Ran go", 5), read("reader/rows.go", "running", at(10)), call("command", "Ran make", "background", at(12))];
  const page = await draw(t, <WorkingLine calls={three} working clock={clock} />);
  await clock.go(50);
  assert.equal(page.text(), "Reading reader/rows.go, 40 seconds so far, and 2 more");
  await page.show(<WorkingLine calls={three.slice(3)} working clock={clock} />);
  assert.equal(page.text(), "Working");
  assert.equal(clock.waiting.size, 0);
});

test("a call that starts after a quiet while counts from its own start", async (t) => {
  const clock = new MadeClock();
  const page = await draw(t, <WorkingLine calls={[]} working clock={clock} />);
  await clock.go(300);
  await page.show(<WorkingLine calls={[running("Ran npm", 298)]} working clock={clock} />);
  assert.equal(page.text(), "Running npm, 2 seconds so far");
  await clock.go(3);
  assert.equal(page.text(), "Running npm, 5 seconds so far");
});

test("a call with no start known, or one still to come, has its words alone", async (t) => {
  const clock = new MadeClock();
  const none: CallFact = call("command", "Ran npm", "running");
  const page = await draw(t, <WorkingLine calls={[none]} working clock={clock} />);
  assert.equal(page.text(), "Running npm");
  assert.equal(clock.waiting.size, 0);
  await page.show(<WorkingLine calls={[none, running("Ran go", 30)]} working clock={clock} />);
  assert.equal(page.text(), "Running go, and 1 more");
  await clock.go(31);
  assert.equal(page.text(), "Running go, 1 second so far, and 1 more");
});

test("a session that isn't working has no line, and the line leaves no timer", async (t) => {
  const clock = new MadeClock();
  const calls = [running("Ran npm")];
  const page = await draw(t, <WorkingLine calls={calls} working clock={clock} />);
  assert.equal(clock.waiting.size, 1);
  await page.show(<WorkingLine calls={calls} working={false} clock={clock} />);
  assert.equal(page.nodes().length, 0);
  assert.equal(clock.waiting.size, 0);
});

test("a screen reader never hears the seconds count", async (t) => {
  const clock = new MadeClock();
  const page = await draw(t, <WorkingLine calls={[running("Ran npm")]} working clock={clock} />);
  await clock.go(40);
  const line = page.nodes()[0];
  assert.equal(line?.getAttribute("aria-live"), "off");
  assert.ok(page.nodes().every((e) => e === line || (e.getAttribute("aria-live") === null && e.getAttribute("role") === null)));
});

test("the line's words are cut where there's no room, and its time stays whole", () => {
  const sheet = readSheet(readFileSync("src/styles.css", "utf8"), "src/styles.css");
  const clock = new MadeClock();
  clock.time += 40_000;
  const page = readMarkup(renderToStaticMarkup(<WorkingLine calls={[running("Run the import tests")]} working clock={clock} />));
  const style = (name: string) => {
    const e = all(page).find((x) => x.classes.has(name));
    assert.ok(e !== undefined, name);
    return sheet.style(e);
  };
  assert.equal(style("call-text").get("text-overflow"), '"\\2026,"');
  assert.equal(style("working-says").get("min-width"), "0");
  assert.equal(style("working-time").get("flex"), "none");
  assert.equal(style("working-line").get("font-size"), "var(--t-row)");
  // With nothing after the words, dots that cut them have no comma.
  const bare = readMarkup(renderToStaticMarkup(<WorkingLine calls={[call("command", "Run the import tests", "running")]} working clock={clock} />));
  const words = all(bare).find((x) => x.classes.has("call-text"));
  assert.ok(words !== undefined);
  assert.equal(sheet.style(words).get("text-overflow"), "ellipsis");
  assert.match(renderToStaticMarkup(<WorkingLine calls={[running("Run the import tests")]} working clock={clock} />), /title="Running the import tests"/);
});

test("the comma after a file's name is in the text's font, also when the name is cut", () => {
  const sheet = readSheet(readFileSync("src/styles.css", "utf8"), "src/styles.css");
  const clock = new MadeClock();
  const at = new Date(clock.time).toISOString();
  clock.time += 40_000;
  const markup = renderToStaticMarkup(<WorkingLine calls={[read("reader/rows.go", "running", at)]} working clock={clock} />);
  assert.match(markup, /<span class="call-file"><code>reader\/rows\.go<\/code>,<\/span>/);
  const page = readMarkup(markup);
  const name = all(page).find((e) => e.classes.has("call-file"));
  const code = all(page).find((e) => e.tag === "code");
  assert.ok(name !== undefined && code !== undefined);
  // The dots and the comma are drawn in the font of what cuts the name.
  assert.equal(sheet.style(name).get("text-overflow"), '"\\2026,"');
  assert.equal(sheet.style(name).get("overflow"), "hidden");
  assert.equal(sheet.style(code).get("overflow"), undefined);
});
