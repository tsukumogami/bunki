// How a conversation's messages look and what's said of them: who wrote each is
// heard and not seen, a day's first message has the day over it, each has its
// time and Copy in a row that takes its room always, and a permission request
// says in words what the session wants to do.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test, type TestContext } from "node:test";
import { act, type ReactElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { readStylesheet } from "../scripts/css.mjs";
import { Conversation, REQUEST, SENT, THE_SESSION } from "../src/Conversation";
import { COPIED } from "../src/HandOffNotice";
import { COPIED_MS, MESSAGE_COPY_FAILED } from "../src/MessageTools";
import { PermissionCard } from "../src/PermissionCard";
import { REMOVE_UNKNOWN, RemoveNotice } from "../src/RemoveQuestion";
import { PRESENCE_FAILED } from "../src/presence";
import { DAY_CHECK_MS } from "../src/times";
import { ASKS_PERMISSION, asksPermission, askWords } from "../src/toolWords";
import type { Conversation as ConversationDoc, Item } from "../src/types";
import type { SessionWait } from "../src/waits";
import { all, readMarkup, readSheet, type El } from "./cascade";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { WholeHeader } from "./wholeheader";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
const { createRoot } = await import("react-dom/client");

const STYLES = "src/styles.css";
const css = readFileSync(STYLES, "utf8");

const at = (day: number, hour: number, minute: number) => new Date(2026, 5, day, hour, minute).toISOString();
const docOf = (items: Item[], more: Partial<ConversationDoc> = {}): ConversationDoc => ({ schema: "bunki.conversation/v1", task: { id: "t", name: "s" }, status: "ok", items, ...more });
const show = (items: Item[], more: Partial<ConversationDoc> = {}) => <Conversation name="s" conversation={docOf(items, more)} state="shown" toolsAtOpen />;

const TALK: Item[] = [
  { id: "p1", kind: "prompt", time: at(9, 9, 12), text: "Find the cause.\n  Keep **this** as typed: https://example.com/a", request: true },
  { id: "m1", kind: "message", time: at(9, 9, 13), text: "Reading **first**." },
  { id: "b1", kind: "burst", calls: 2, tools: ["Read"] },
  { id: "c1", kind: "closing", time: at(9, 9, 15), text: "Found it." },
  { id: "l1", kind: "permission", time: at(10, 0, 1), tool: "Bash", text: "make", outcome: "allowed" },
  { id: "p2", kind: "prompt", time: at(10, 8, 5), text: "Go on." },
  { id: "c2", kind: "closing", time: at(10, 8, 6), text: "Done." },
];

async function drawn(t: TestContext, now: Date, node: ReactElement, body: (page: { root: FakeElement; draw: (node: ReactElement) => Promise<void>; tick: (ms: number) => Promise<void> }) => Promise<void>): Promise<void> {
  t.mock.timers.enable({ apis: ["Date", "setInterval", "setTimeout"], now });
  const root = dom.document.createElement("div");
  dom.document.body.appendChild(root);
  const react = createRoot(root as unknown as Element);
  const draw = async (n: ReactElement) => act(async () => react.render(n));
  await draw(node);
  try {
    await body({ root, draw, tick: async (ms) => act(async () => t.mock.timers.tick(ms)) });
  } finally {
    await act(async () => react.unmount());
    root.remove();
  }
}

const byClass = (root: FakeElement, name: string) => elements(root).filter((e) => e.hasClass(name));
const itemOf = (root: FakeElement, id: string): FakeElement => {
  const found = elements(root).find((e) => e.getAttribute("data-item") === id);
  assert.ok(found !== undefined, `item ${id}`);
  return found;
};

test("each message names who wrote it for a screen reader, and shows no name of its kind", () => {
  const root = readMarkup(renderToStaticMarkup(<body>{show(TALK)}</body>));
  const said = all(root).filter((e) => e.classes.has("message-by"));
  assert.equal(said.length, 5);
  const html = renderToStaticMarkup(show(TALK));
  const names = [...html.matchAll(/<li data-item="(\w+)"[^>]*><p class="message-by">([^<]*)</g)].map((m) => [m[1], m[2]]);
  assert.deepEqual(names, [["p1", REQUEST], ["m1", THE_SESSION], ["c1", THE_SESSION], ["p2", SENT], ["c2", THE_SESSION]]);
  for (const word of ["Closing message", ">Prompt", ">Message<"]) {
    assert.ok(!html.includes(word), word);
  }
  // Not drawn, but still there to be read: neither display nor visibility.
  const sheet = readSheet(css, STYLES);
  for (const e of said) {
    const style = sheet.style(e);
    assert.deepEqual([style.get("clip-path"), style.get("position"), style.get("display"), style.get("visibility")], ["inset(50%)", "absolute", undefined, undefined]);
  }
});

test("the messages stand 700 wide in the middle, scroll to the sheet's edge, and lists, tables and heard words keep their form", () => {
  const rules = readStylesheet(css, STYLES).filter((n) => n.type === "rule" && n.media === null);
  // The value a selector's own rules give a property, the last one winning.
  const of = (selector: string, property: string) =>
    rules.flatMap((n) => (n.type === "rule" && n.selectors.includes(selector) ? n.declarations : [])).filter((d) => d.property === property).at(-1)?.value;
  assert.deepEqual(["width", "max-width", "margin"].map((p) => of(".conversation-flow", p)), ["100%", "700px", "0 auto"]);
  assert.deepEqual(["max-width", "margin"].map((p) => of(".waiting-screen", p)), ["700px", "0 auto"], "the Waiting screen is as wide");
  assert.equal(of(".main:has(.conversation)", "padding"), "0", "what scrolls runs to the edge");
  assert.equal(of(".markdown ul.md-list", "list-style-type"), "disc");
  for (const cell of [".markdown th", ".markdown td"]) {
    assert.equal(of(cell, "overflow-wrap"), "break-word", `${cell}: a wide table scrolls and its words stay whole`);
  }
  assert.deepEqual(["clip-path", "position", "display"].map((p) => of(".only-heard", p)), ["inset(50%)", "absolute", undefined], "a card's age in full words is heard and not seen");
});

test("what was sent stands at the right on its own shade as typed, and what the session wrote has no shape", () => {
  const root = readMarkup(renderToStaticMarkup(<body>{show(TALK)}</body>));
  const sheet = readSheet(css, STYLES);
  const li = (id: string) => all(root).find((e) => e.attrs.get("data-item") === id);
  const [sent, wrote] = [li("p1"), li("m1")];
  assert.ok(sent !== undefined && wrote !== undefined);
  const [bubble, text] = [sent, wrote].map((e) => e.children.find((c) => c.classes.has("text")));
  assert.ok(bubble !== undefined && text !== undefined);
  assert.equal(sheet.style(sent).get("align-items"), "flex-end");
  const of = (name: string) => sheet.style(bubble).get(name);
  assert.deepEqual([of("max-width"), of("border-radius"), of("background"), of("white-space")], ["80%", "14px 14px 5px 14px", "var(--sheet-bubble)", "pre-wrap"]);
  for (const e of [wrote, text]) {
    for (const name of ["background", "border", "border-left", "border-radius", "padding"]) {
      assert.equal(sheet.style(e).get(name), undefined, name);
    }
  }
  assert.ok(renderToStaticMarkup(show(TALK)).includes('<p class="text">Find the cause.\n  Keep **this** as typed: https://example.com/a</p>'));
});

test("the day stands over the first message of each day, and only a message begins one", async (t) => {
  await drawn(t, new Date(2026, 5, 10, 12, 0), show(TALK), async ({ root }) => {
    const list = byClass(root, "items")[0];
    assert.ok(list !== undefined);
    const order = list.childNodes.filter((n): n is FakeElement => n instanceof FakeElement).map((e) => e.getAttribute("data-item") ?? e.textContent);
    assert.deepEqual(order, ["Yesterday, 9:12", "p1", "m1", "b1", "c1", "l1", "Today, 8:05", "p2", "c2"]);
    assert.ok(itemOf(root, "l1").textContent.endsWith("0:01"), "the outcome's line has its own time");
  });
});

test("past midnight Today becomes Yesterday, with no new read of the conversation", async (t) => {
  await drawn(t, new Date(2026, 5, 10, 23, 59, 50), show(TALK), async ({ root, tick }) => {
    const days = () => byClass(root, "day-line").map((e) => e.textContent);
    assert.deepEqual(days(), ["Yesterday, 9:12", "Today, 8:05"]);
    assert.ok(itemOf(root, "l1").textContent.endsWith(" 0:01"));
    await tick(DAY_CHECK_MS);
    assert.deepEqual(days(), ["9 June, 9:12", "Yesterday, 8:05"]);
    assert.ok(itemOf(root, "l1").textContent.endsWith("10 Jun 0:01"), "an outcome's time still reads as today's");
  });
});

test("a message right after midnight is today's before the page has looked for the new day", async (t) => {
  await drawn(t, new Date(2026, 5, 10, 23, 59, 50), show(TALK), async ({ root, draw, tick }) => {
    await tick(15_000);
    await draw(show([...TALK, { id: "p3", kind: "prompt", time: at(11, 0, 0), text: "Still there?" }]));
    assert.deepEqual(byClass(root, "day-line").map((e) => e.textContent), ["9 June, 9:12", "Yesterday, 8:05", "Today, 0:00"]);
  });
});

test("a message right after midnight is today's though what comes after it has no time", async (t) => {
  await drawn(t, new Date(2026, 5, 10, 23, 59, 50), show(TALK), async ({ root, draw, tick }) => {
    await tick(15_000);
    await draw(show([...TALK, { id: "p3", kind: "prompt", time: at(11, 0, 0), text: "Still there?" }, { id: "n3", kind: "no_closing" }]));
    assert.deepEqual(byClass(root, "day-line").map((e) => e.textContent), ["9 June, 9:12", "Yesterday, 8:05", "Today, 0:00"]);
  });
});

test("when earlier messages of a day load, the day goes to the first of them and the message keeps its element", async (t) => {
  await drawn(t, new Date(2026, 5, 10, 12, 0), show(TALK.slice(1, 4)), async ({ root, draw }) => {
    const before = itemOf(root, "m1");
    assert.deepEqual(byClass(root, "day-line").map((e) => e.textContent), ["Yesterday, 9:13"]);
    await draw(show(TALK));
    assert.deepEqual(byClass(root, "day-line").map((e) => e.textContent), ["Yesterday, 9:12", "Today, 8:05"]);
    assert.ok(itemOf(root, "m1") === before, "the message was drawn anew");
  });
});

test("a message with no time, or one the page can't read, begins no day and still shows", async (t) => {
  const items: Item[] = [{ id: "a", kind: "prompt", text: "One" }, { id: "b", kind: "closing", time: "soon", text: "Two" }, { id: "c", kind: "prompt", time: at(10, 8, 5), text: "Three" }];
  await drawn(t, new Date(2026, 5, 10, 12, 0), show(items), async ({ root }) => {
    assert.deepEqual(byClass(root, "day-line").map((e) => e.textContent), ["Today, 8:05"]);
    assert.equal(elements(itemOf(root, "a")).filter((e) => e.localName === "time").length, 0);
    assert.equal(elements(itemOf(root, "b")).find((e) => e.localName === "time")?.textContent, "soon");
  });
});

test("the row with the time and Copy takes its room always, and shows on the message under the pointer or with the focus", () => {
  const root = readMarkup(renderToStaticMarkup(<body>{show(TALK)}</body>));
  const sheet = readSheet(css, STYLES);
  for (const id of ["p1", "m1", "c1"]) {
    const li = all(root).find((e) => e.attrs.get("data-item") === id);
    const row = li?.children.find((c) => c.classes.has("message-tools"));
    const text = li?.children.find((c) => c.classes.has("text"));
    assert.ok(row !== undefined && text !== undefined, id);
    const rest = sheet.style(row);
    assert.deepEqual([rest.get("opacity"), rest.get("height"), rest.get("display")], ["0", "24px", "flex"], id);
    const over = sheet.style(row, { on: text, pressed: false });
    assert.equal(over.get("opacity"), "1", id);
    over.set("opacity", "0");
    assert.deepEqual([...over], [...rest], `${id}: more than its opacity changes under the pointer`);
  }
  // The row reaches into the next message, which would take the press on Copy's
  // lower edge, and stays under the button to the newest end.
  const row = all(root).find((e) => e.classes.has("message-tools"));
  const list = all(root).find((e) => e.classes.has("items"));
  assert.ok(row !== undefined && list !== undefined);
  assert.deepEqual([sheet.style(row).get("position"), sheet.style(row).get("z-index"), sheet.style(list).get("isolation")], ["relative", "1", "isolate"]);
  // The reader above gives nothing the focus, so its rule is read as written.
  const shown = readStylesheet(css, STYLES).flatMap((n) => (n.type === "rule" && n.declarations.some((d) => d.property === "opacity" && d.value === "1") ? n.selectors : []));
  for (const kind of [".prompt", ".message", ".closing"]) {
    assert.ok(shown.includes(`${kind}:focus-within > .message-tools`), kind);
  }
});

// sizeRules is the stylesheet at a window size, for the reader above: every rule
// with no condition, and those whose condition on the size holds there. A rem is
// 16 pixels.
function sizeRules(width: number, height: number): string {
  const holds = (media: string) =>
    media.split(",").some((all) =>
      all.split(" and ").every((one) => {
        const [, side, limit, unit] = /^\s*\(max-(width|height): ([\d.]+)(px|rem)\)\s*$/.exec(one) ?? [];
        return side !== undefined && (side === "width" ? width : height) <= Number(limit) * (unit === "rem" ? 16 : 1);
      }),
    );
  return readStylesheet(css, STYLES)
    .flatMap((n) => (n.type === "rule" && (n.media === null || holds(n.media)) ? [`${n.selectors.join(", ")} { ${n.declarations.map((d) => `${d.property}: ${d.value};`).join(" ")} }`] : []))
    .join("\n");
}

const TOKENS = readFileSync("src/tokens.css", "utf8");

// lower is the pixels a style gives an element's lower side as margin or padding.
function lower(style: Map<string, string>, side: "margin" | "padding"): number {
  const all = style.get(side);
  const own = style.get(`${side}-bottom`);
  assert.ok(all === undefined || own === undefined, `${side} is set twice, which this doesn't read`);
  const parts = (all ?? "0").split(/\s+/);
  const value = (own ?? parts[2] ?? parts[0] ?? "").replace(/^var\((--[\w-]+)\)$/, (_, name: string) => new RegExp(`^\\s*${name}: ([^;]+);`, "m").exec(TOKENS)?.[1] ?? "");
  const px = /^(-?[\d.]+)(px)?$/.exec(value);
  assert.ok(px !== null && (px[2] === "px" || Number(px[1]) === 0), `${side}: ${value} isn't in pixels`);
  return Number(px[1]);
}

// This adds the room up from the styles and lays nothing out, so it's no proof
// that the page doesn't scroll: only a browser shows that. The reason for it is
// that what reaches below the padding of the box that scrolls makes it scroll,
// with a bar where bars take room, though everything in it is in view.
for (const [width, height] of [[1200, 800], [480, 800]] as const) {
  test(`the styles leave the column enough room for the row under its last message: ${width}x${height}`, () => {
    const sheet = readSheet(sizeRules(width, height), STYLES);
    for (const id of ["p1", "m1", "c1"]) {
      const last = TALK.slice(0, TALK.findIndex((item) => item.id === id) + 1);
      const root = readMarkup(renderToStaticMarkup(<body>{show(last)}</body>));
      const li = all(root).filter((e) => e.attrs.has("data-item")).at(-1);
      const row = li?.children.at(-1);
      assert.ok(row !== undefined && li?.attrs.get("data-item") === id && row.classes.has("message-tools"), `${id} is last, with its row`);
      let room = lower(sheet.style(row), "margin");
      let box = row.parent;
      while (box !== null && !box.classes.has("conversation-column")) {
        const own = lower(sheet.style(box), "margin") + lower(sheet.style(box), "padding");
        // The flow is as high as the column before any room of its own, which would make it higher.
        assert.ok(own === 0 || !box.classes.has("conversation-flow"), "the flow has room at its lower end");
        room += own;
        box = box.parent;
      }
      assert.ok(box !== null, "the column holds the messages");
      room += lower(sheet.style(box), "padding");
      assert.ok(room >= 0, `${id}: its row reaches ${-room} pixels below the column's room`);
    }
  });
}

// scrollers are the elements of what stands over the messages that the styles, at
// a window size, give a scroll of their own or a height that cuts them off. The
// three lines of a long reason are cut on purpose: its button shows the rest.
function scrollers(rules: string, root: El): string[] {
  const sheet = readSheet(rules, STYLES);
  const top = all(root).filter((e) => e.classes.has("conversation-head") || e.classes.has("conversation-top"));
  assert.equal(top.length, 2, "the header and the lines under it");
  return top.flatMap((e) => [e, ...all(e)]).flatMap((e) => {
    const style = sheet.style(e);
    const name = [...e.classes].join(".") || e.tag;
    const scrolls = ["overflow", "overflow-x", "overflow-y"].filter((p) => /auto|scroll/.test(style.get(p) ?? ""));
    const cuts = ["height", "max-height"].filter((p) => e.classes.has("conversation-top") && (style.get(p) ?? "none") !== "none");
    return [...scrolls, ...cuts].map((p) => `${name} { ${p}: ${style.get(p)} }`);
  });
}

// Every line that can stand over the messages, all at once, each at its longest.
const LONG_NAME = "a name as long as they get ".repeat(5);
const LONG_WAIT = { mark: "waiting", line: "Waiting on checks: ".padEnd(120, "x"), items: Array.from({ length: 9 }, (_, i) => `Waiting on ${i} `.padEnd(120, "x")), recorded: "Recorded 5 min", stale: true } as unknown as SessionWait;
const everyLine = (
  <body>
    <WholeHeader
      name={LONG_NAME}
      mark="your_turn"
      wait={LONG_WAIT}
      steps={{ status: "running", runs: [{ id: "r", state: "running_the_tests_of_every_package", last_activity: at(9, 9, 1) }] }}
      presenceFailed
      unlisted
      loading
      notice={
        <>
          <RemoveNotice state="refused" sentence={"The session wasn't removed. ".repeat(9)} reason={<p className="detail cut-text">{"one line of the reason\n".repeat(170)}</p>} />
          <RemoveNotice state="unknown" />
        </>
      }
    />
  </body>
);

// This adds up the styles and lays nothing out, so it says only that no rule gives
// a part a scroll of its own: a browser has to show how tall the lines get.
for (const [width, height] of [[1280, 800], [480, 800]] as const) {
  test(`adding up the styles, nothing over the messages scrolls by itself or is cut off, with every line there at its longest: ${width}x${height}`, () => {
    const root = readMarkup(renderToStaticMarkup(everyLine));
    const said = renderToStaticMarkup(everyLine);
    for (const words of [LONG_NAME, LONG_WAIT.line ?? "", PRESENCE_FAILED, REMOVE_UNKNOWN, "no longer listed", "Loading..."]) {
      assert.ok(said.includes(renderToStaticMarkup(<>{words}</>)), words);
    }
    const rules = sizeRules(width, height);
    assert.deepEqual(scrollers(rules, root), []);
    for (const part of [".conversation-top", ".head-lines", ".remove-notice", ".conversation-head"]) {
      assert.ok(scrollers(`${rules}\n${part} { overflow-y: auto; }`, root).length > 0, `a planted scroll on ${part} is found`);
    }
    assert.equal(scrollers(`${rules}\n.conversation-top { max-height: 30%; }`, root).length, 1, "and a planted height");
    // The reason stops after three lines, or a long one would stand over the messages whole.
    const reason = all(root).find((e) => e.classes.has("cut-text"));
    assert.ok(reason !== undefined, "the reason is drawn");
    const style = readSheet(rules, STYLES).style(reason);
    assert.deepEqual(
      ["display", "-webkit-box-orient", "-webkit-line-clamp", "overflow"].map((p) => style.get(p)),
      ["-webkit-box", "vertical", "3", "hidden"],
      "the reason isn't cut after three lines",
    );
  });
}

test("an outcome's time keeps its place after the words, however long they are, and shows on the line under the pointer or with the focus", () => {
  const root = readMarkup(renderToStaticMarkup(<body>{show(TALK)}</body>));
  const sheet = readSheet(css, STYLES);
  const line = all(root).find((e) => e.attrs.get("data-item") === "l1");
  const [words, time] = line?.children ?? [];
  assert.ok(line !== undefined && words !== undefined && time !== undefined);
  assert.deepEqual([words.attrs.get("title"), time.tag, line.attrs.get("tabindex")], ["Bash", "time", "0"]);
  // The words are cut after three rows by themselves, so the time isn't.
  assert.deepEqual([sheet.style(line).get("display"), sheet.style(words).get("-webkit-line-clamp"), sheet.style(line).get("overflow")], ["flex", "3", undefined]);
  const rest = sheet.style(time);
  assert.deepEqual([rest.get("opacity"), rest.get("flex")], ["0", "none"]);
  const over = sheet.style(time, { on: words, pressed: false });
  assert.equal(over.get("opacity"), "1");
  over.set("opacity", "0");
  assert.deepEqual([...over], [...rest], "more than its opacity changes under the pointer");
  const shown = readStylesheet(css, STYLES).flatMap((n) => (n.type === "rule" && n.declarations.some((d) => d.property === "opacity" && d.value === "1") ? n.selectors : []));
  assert.ok(shown.includes(".permission-line:focus > time"));
});

test("an ended question's line names no tool", () => {
  const root = readMarkup(renderToStaticMarkup(<body>{show([{ id: "q", kind: "permission", time: at(10, 0, 1), tool: "AskUserQuestion", text: "Which one?", outcome: "answered" }])}</body>));
  assert.equal(all(root).find((e) => e.classes.has("permission-words"))?.attrs.get("title"), undefined);
});

test("Copy gives the message as it was written, says so for a while, and says when it couldn't", async (t) => {
  const texts: string[] = [];
  let refuses = false;
  const own = Object.getOwnPropertyDescriptor(globalThis, "navigator");
  const writeText = async (text: string) => {
    if (refuses) {
      throw new Error("no clipboard");
    }
    texts.push(text);
  };
  Object.defineProperty(globalThis, "navigator", { configurable: true, value: { clipboard: { writeText } } });
  try {
    await drawn(t, new Date(2026, 5, 10, 12, 0), show(TALK), async ({ root, tick }) => {
      const press = async (id: string) => {
        const button = byClass(itemOf(root, id), "message-copy")[0];
        assert.ok(button !== undefined);
        assert.equal(button.textContent, "Copy");
        await act(async () => {
          button.dispatchEvent(new FakeEvent("click"));
        });
      };
      const said = (id: string) => {
        const status = byClass(itemOf(root, id), "message-copied")[0];
        assert.equal(status?.getAttribute("role"), "status");
        return status?.textContent;
      };
      assert.equal(said("m1"), "", "the place for the word stands empty, so a screen reader hears it come");
      await press("m1");
      await press("p1");
      assert.deepEqual(texts, ["Reading **first**.", TALK[0]?.text]);
      assert.deepEqual([said("m1"), said("p1"), said("c1")], [COPIED, COPIED, ""]);
      await tick(COPIED_MS);
      assert.deepEqual([said("m1"), said("p1")], ["", ""]);
      refuses = true;
      await press("m1");
      assert.equal(said("m1"), MESSAGE_COPY_FAILED);
    });
  } finally {
    if (own === undefined) {
      Reflect.deleteProperty(globalThis, "navigator");
    } else {
      Object.defineProperty(globalThis, "navigator", own);
    }
  }
});

test("a permission request says in words what the session wants to do", () => {
  const words = (tool: string) => {
    const { words: said, name } = askWords(tool);
    return name === undefined ? said : `${said} ${name}`;
  };
  assert.equal(words("Bash"), "Asks permission to run a command:");
  assert.equal(words("Read"), "Asks permission to read a file:");
  assert.equal(words("Write"), "Asks permission to write a file:");
  assert.equal(words("Edit"), "Asks permission to change a file:");
  assert.equal(words("mcp__calendar__create_event"), "Asks permission to use create event (calendar)");
  assert.equal(words("mcp__my_notes__findNote"), "Asks permission to use find note (my notes)");
  assert.equal(words("TodoList"), "Asks permission to use todo list");
  assert.equal(words("mcp____"), "Asks permission to use mcp", "a name that isn't whole still shows");
  assert.equal(words("__"), "Asks permission to use __");
  assert.equal(words("constructor"), "Asks permission to use constructor");
});

test("away from the card, a permission request has the card's words for a tool they know, and names no other", () => {
  assert.equal(asksPermission("Bash"), "Asks permission to run a command.");
  for (const tool of ["Bash", "PowerShell", "Read", "Write", "Edit", "MultiEdit", "NotebookEdit", "Grep", "Glob", "WebFetch", "WebSearch"]) {
    assert.equal(asksPermission(tool), askWords(tool).words.replace(/:$/, "."), tool);
  }
  assert.equal(ASKS_PERMISSION, "Asks for permission.");
  for (const tool of [undefined, "", "TodoList", "bash", "constructor", "mcp__calendar__create_event", `mcp__${"harbor_".repeat(60)}_open`]) {
    assert.equal(asksPermission(tool), ASKS_PERMISSION, tool);
  }
});

test("the tool's own name is at hand: on hover for every tool, and for one bunki names itself with the keyboard and in what's heard", () => {
  const cardOf = (tool: string) =>
    renderToStaticMarkup(
      <body>
        <PermissionCard taskId="t" card={{ id: "r1", tool, text: "x", raised_at: at(10, 8, 0), shortened: false, touches_bunki: false }} fetchFn={async () => new Response()} onAnswered={() => {}} />
      </body>,
    );
  assert.match(cardOf("Bash"), /<p class="label" title="Bash">Asks permission to run a command:<\/p>/);
  const html = cardOf("mcp__calendar__create_event");
  assert.match(html, /<span class="tool-name" tabindex="0">create event \(calendar\)<span class="tool-raw">/i);
  const root = readMarkup(html);
  const [name, raw] = ["tool-name", "tool-raw"].map((c) => all(root).find((e) => e.classes.has(c)));
  assert.ok(name !== undefined && raw !== undefined);
  assert.ok(html.includes("</span>mcp__calendar__create_event</span>"));
  const sheet = readSheet(css, STYLES);
  const rest = sheet.style(raw);
  // Out of the flow, so nothing moves; no display or visibility, so it's heard.
  assert.deepEqual([rest.get("opacity"), rest.get("position"), rest.get("display"), rest.get("visibility")], ["0", "absolute", undefined, undefined]);
  assert.equal(sheet.style(raw, { on: name, pressed: false }).get("opacity"), "1");
  // It's placed in the sentence and no wider, so a long one scrolls nothing
  // sideways, hidden or shown.
  const label = all(root).find((e) => e.classes.has("label"));
  assert.ok(label !== undefined);
  assert.deepEqual([sheet.style(label).get("position"), sheet.style(name).get("position")], ["relative", undefined]);
  assert.deepEqual(["left", "max-width", "box-sizing", "width", "overflow-wrap"].map((p) => rest.get(p)), ["0", "100%", "border-box", undefined, "anywhere"]);
  const focus = readStylesheet(css, STYLES).some((n) => n.type === "rule" && n.selectors.includes(".tool-name:focus > .tool-raw") && n.declarations.some((d) => d.property === "opacity" && d.value === "1"));
  assert.ok(focus, "the name doesn't show with the focus");
});
