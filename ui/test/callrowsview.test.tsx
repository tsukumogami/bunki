// The rows for what a session ran (src/Rows.tsx), drawn into the fake DOM from
// made-up calls. Their looks under the pointer and pressed are held by
// answers.test.tsx, which finds them in views.tsx.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test, type TestContext } from "node:test";
import { act, type ReactElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { Rows, type Pressed } from "../src/Rows";
import type { CallFact } from "../src/types";
import { call, change, read } from "./calls";
import { all, readMarkup, readSheet } from "./cascade";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
const { createRoot } = await import("react-dom/client");

async function draw(t: TestContext, view: ReactElement) {
  const container = new FakeElement("div", dom.document);
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  const show = (next: ReactElement) => act(async () => root.render(next));
  await show(view);
  t.after(() => act(async () => root.unmount()));
  const found = (tag: string, name?: string) =>
    elements(container).filter((e) => e.localName === tag && (name === undefined || (e.getAttribute("class") ?? "").split(" ").includes(name)));
  const press = (e: FakeElement | undefined) =>
    act(async () => {
      assert.ok(e !== undefined, "nothing to press");
      e.dispatchEvent(new FakeEvent("click"));
    });
  return { show, found, press, text: () => container.textContent };
}

const npm = (n: number) => Array.from({ length: n }, (_, i) => call("command", `Step ${i + 1}`));

test("without onOpen the rows are plain text: no button, no focus, no role and no chevron", () => {
  const html = renderToStaticMarkup(<Rows list={[call("command", "Ran npm", "failed"), read("a/b"), call("agent", "look")]} live open="x" />);
  assert.doesNotMatch(html, /<button|tabindex|role=|<a |aria-current|call-open|m8 5 5 5-5 5/);
  assert.match(html, /Ran npm/);
});

test("without onOpen, the button for the earlier rows is the only control", async (t) => {
  const page = await draw(t, <Rows list={npm(30)} live />);
  assert.equal(page.found("button").length, 1);
  assert.equal(page.found("button")[0]?.textContent, "Show 25 earlier");
});

test("the button opens the earlier rows in place, keeps the rest, and then hides them", async (t) => {
  const page = await draw(t, <Rows list={npm(7)} live />);
  const button = page.found("button")[0];
  assert.equal(button?.textContent, "Show 2 earlier");
  assert.equal(button.getAttribute("aria-expanded"), "false");
  const before = page.found("li");
  assert.deepEqual(before.map((e) => e.textContent.trim()), ["Step 3", "Step 4", "Step 5", "Step 6", "Step 7"]);
  await page.press(button);
  const after = page.found("li");
  assert.deepEqual(after.map((e) => e.textContent.trim()), ["Step 1", "Step 2", "Step 3", "Step 4", "Step 5", "Step 6", "Step 7"]);
  assert.ok(before.every((e, i) => after[i + 2] === e), "the rows shown before were drawn again");
  assert.ok(page.found("button")[0] === button);
  assert.equal(button.textContent, "Hide 2 earlier");
  assert.equal(button.getAttribute("aria-expanded"), "true");
  await page.press(button);
  assert.equal(page.found("li").length, 5);
});

test("the button's chevron points down to show the earlier rows and up to hide them", async (t) => {
  const page = await draw(t, <Rows list={npm(7)} live />);
  const drawn = () => page.found("button").flatMap((b) => elements(b)).filter((e) => e.localName === "path").map((e) => e.getAttribute("d"));
  assert.deepEqual(drawn(), ["m5 8 5 5 5-5"]);
  await page.press(page.found("button")[0]);
  assert.deepEqual(drawn(), ["m5 12 5-5 5 5"]);
});

test("rows handed the same things again aren't drawn again, and a call's end draws them", async (t) => {
  let drawn = 0;
  const counted: CallFact = {
    ...call("command", ""),
    get about() {
      drawn++;
      return "Ran npm";
    },
  };
  const list = [counted];
  const onOpen = () => {};
  const page = await draw(t, <Rows list={list} live onOpen={onOpen} />);
  const first = drawn;
  assert.ok(first > 0);
  await page.show(<Rows list={list} live onOpen={onOpen} />);
  assert.equal(drawn, first, "nothing changed");
  await page.show(<Rows list={[counted, call("command", "Ran go", "failed")]} live onOpen={onOpen} />);
  assert.ok(drawn > first);
  assert.match(page.text(), /Failed/);
});

test("when a long run's oldest calls are left out, its first row stays the same button, so the focus stays", async (t) => {
  const reads = Array.from({ length: 4 }, (_, i) => read(`src/${i}.go`));
  const rest = npm(196);
  const shown = (list: CallFact[], more: number) => <Rows list={list} more={more} live onOpen={() => {}} />;
  const page = await draw(t, shown([...reads, ...rest], 0));
  await page.press(page.found("button", "call-earlier")[0]);
  const rows = () => page.found("button", "call-row").filter((e) => !e.hasClass("call-earlier"));
  const before = rows();
  assert.match(before[0]?.textContent ?? "", /Read 4 files/);
  // Each new call pushes the oldest one out.
  for (const n of [1, 2, 3]) {
    await page.show(shown([...reads.slice(n), ...rest, ...npm(n)], n));
    const now = rows();
    assert.ok(now[0] === before[0], `after ${n}, the first row is another button`);
  }
  assert.match(before[0]?.textContent ?? "", /Read src\/3\.go/);
  // With its last call left out the row goes, and the next ones stay.
  await page.show(shown([...rest, ...npm(4)], 4));
  assert.ok(rows()[0] === before[1]);
});

test("six rows have no button", async (t) => {
  const page = await draw(t, <Rows list={npm(6)} live />);
  assert.equal(page.found("li").length, 6);
  assert.equal(page.found("button").length, 0);
});

test("a run with calls left out says how many came before", () => {
  const html = (more?: number) => renderToStaticMarkup(<Rows list={npm(1)} more={more} live />);
  assert.match(html(12), /12 earlier calls aren&#x27;t shown/);
  assert.match(html(1), /1 earlier call isn&#x27;t shown/);
  assert.doesNotMatch(html(), /earlier/);
  assert.equal(renderToStaticMarkup(<Rows list={[]} live />), "");
});

test("a press gives the row's kind and the ids of all its calls", async (t) => {
  const list = [read("a/1"), read("a/2"), call("agent", "look")];
  const got: Pressed[] = [];
  const page = await draw(t, <Rows list={list} live onOpen={(row) => got.push(row)} />);
  const [reads, agent] = page.found("button");
  await page.press(reads);
  await page.press(agent);
  assert.deepEqual(got, [
    { kind: "read", ids: [list[0]?.id, list[1]?.id] },
    { kind: "agent", ids: [list[2]?.id] },
  ]);
});

test("the row that holds the open call is open, and stays so when more calls join it", async (t) => {
  const first = read("a/1");
  const second = read("a/2");
  const other = call("command", "Ran npm");
  const view = (list: CallFact[], open: string) => <Rows list={list} live open={open} onOpen={() => {}} />;
  const page = await draw(t, view([other, first], first.id));
  const row = page.found("button")[1];
  const isOpen = () => page.found("button").map((e) => e.getAttribute("aria-current") === "true" && (e.getAttribute("class") ?? "").includes("call-open"));
  assert.deepEqual(isOpen(), [false, true]);
  await page.show(view([other, first, second], first.id));
  assert.ok(page.found("button")[1] === row, "the row was drawn anew");
  assert.deepEqual(isOpen(), [false, true]);
  await page.show(view([other, first, second], second.id));
  assert.deepEqual(isOpen(), [false, true]);
  await page.show(view([other, first, second], other.id));
  assert.deepEqual(isOpen(), [true, false]);
});

test("a row a press can open has a chevron after its state", () => {
  const html = renderToStaticMarkup(<Rows list={[call("command", "Ran npm", "failed")]} live onOpen={() => {}} />);
  assert.match(html, /Failed<svg[^>]*><path d="m8 5 5 5-5 5"/);
});

test("each kind of row has its icon, and an agent's its state's shape", () => {
  const first = (c: CallFact) => /<svg[^>]*>(.*?)<\/svg>/.exec(renderToStaticMarkup(<Rows list={[c]} live />))?.[1] ?? "";
  const run = first(call("command", "Ran npm"));
  assert.match(run, /m4 6 4 4-4 4/);
  assert.equal(first(call("other", "Used Grep")), run);
  const file = first(read("a"));
  assert.match(file, /M5 2\.5h6\.5/);
  assert.equal(first(change("a")), file);
  assert.match(first(call("agent", "look")), /m3\.5 8\.5 3 3 6-7/);
  assert.match(first(call("agent", "look", "running")), /mark-arc/);
  assert.match(first(call("agent", "look", "unknown")), /stroke-dasharray/);
});

test("markup in words and file names shows as typed, and all of it is in the title", () => {
  const typed = '<b>bold</b> & "so"';
  const page = readMarkup(renderToStaticMarkup(<Rows list={[call("command", typed), read(`a/${typed}`)]} live />));
  assert.equal(all(page).filter((e) => e.tag === "b").length, 0);
  const titles = all(page).flatMap((e) => e.attrs.get("title") ?? []);
  const escaped = "&lt;b&gt;bold&lt;/b&gt; &amp; &quot;so&quot;";
  assert.deepEqual(titles, [escaped, `Read a/${escaped}`]);
});

test("words and state have a space between them, so they aren't read as one word", async (t) => {
  const page = await draw(t, <Rows list={[read("a/b", "failed")]} live onOpen={() => {}} />);
  assert.equal(page.found("button")[0]?.textContent, "Read a/b Failed");
});

test("a row is 14 on 20 with 4 above and below, its words are cut and its state stays whole", () => {
  const sheet = readSheet(readFileSync("src/styles.css", "utf8"), "src/styles.css");
  const page = readMarkup(renderToStaticMarkup(<Rows list={[read("a/b", "failed"), call("command", "Ran npm")]} live open="none" onOpen={() => {}} />));
  const one = (name: string) => {
    const e = all(page).find((x) => x.classes.has(name));
    assert.ok(e !== undefined, name);
    return sheet.style(e);
  };
  const has = (style: Map<string, string>, want: Record<string, string>) => {
    for (const [property, value] of Object.entries(want)) {
      assert.equal(style.get(property), value, property);
    }
  };
  has(one("call-row"), { "font-size": "var(--t-row)", "line-height": "var(--lh-row)", padding: "var(--s-1) var(--s-2)" });
  has(one("call-state"), { "font-size": "var(--t-word)", "margin-left": "auto", flex: "none", "max-width": "60%", "text-align": "right" });
  has(one("call-what"), { "min-width": "0" });
  const cut = { "min-width": "0", overflow: "hidden", "text-overflow": "ellipsis", "white-space": "nowrap" };
  has(one("call-text"), cut);
  const code = all(page).find((e) => e.tag === "code");
  assert.ok(code !== undefined);
  has(sheet.style(code), cut);
});

test("an agent's check keeps its grey when the row's words turn to ink", () => {
  const sheet = readSheet(readFileSync("src/styles.css", "utf8"), "src/styles.css");
  const page = readMarkup(renderToStaticMarkup(<Rows list={[call("agent", "look")]} live open="none" onOpen={() => {}} />));
  const check = all(page).find((e) => e.classes.has("mark-shape"));
  assert.ok(check !== undefined);
  assert.equal(sheet.style(check).get("color"), "var(--ink-2)");
});

test("the open row has the accent's tint and a blue edge at its left", () => {
  const sheet = readSheet(readFileSync("src/styles.css", "utf8"), "src/styles.css");
  const one = call("command", "Ran npm");
  const page = readMarkup(renderToStaticMarkup(<Rows list={[one]} live open={one.id} onOpen={() => {}} />));
  const row = all(page).find((e) => e.classes.has("call-open"));
  assert.ok(row !== undefined);
  assert.equal(sheet.style(row).get("background"), "var(--accent-tint)");
  assert.equal(sheet.style(row).get("box-shadow"), "inset 3px 0 0 var(--accent)");
});

test("the whole words of a command's row, in its title, say the same as the row", () => {
  for (const [state, says] of [
    ["done", "Ran the import tests"],
    ["failed", "Ran the import tests"],
    ["denied", "Run the import tests"],
  ] as const) {
    const html = renderToStaticMarkup(<Rows list={[call("command", "Run the import tests", state)]} live />);
    assert.ok(html.includes(`title="${says}"`), html);
    assert.ok(html.includes(`>${says}</span>`), html);
  }
});
