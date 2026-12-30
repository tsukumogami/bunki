// An ask closed and open in its place (OpenAsk): what each shows, that it
// stays as the person left it while the list around it changes, that a read
// that can't check it leaves it there and says so, that Copy copies what's
// shown, and that a press meant for what was there before does nothing. Most
// of it renders the component on its own, in a plain list that isn't the
// page's; the last tests cover the parts the page keeps for it: the states by
// identity, the poller and the content's reader.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { act, type ReactElement } from "react";
import { readStylesheet, type CssNode } from "../scripts/css.mjs";
import type { NeedsResult } from "../src/api";
import { useAskStates, useShownTrees } from "../src/askStates";
import { SETTLE_MS, usePointer } from "../src/cardPlace";
import type { Clipboard } from "../src/HandOffNotice";
import type { NeedsBand, NeedsByTop, RootLineage, TreeRead } from "../src/lineage";
import { needContent } from "../src/needContent";
import { NEEDS_CYCLE_MS, NEEDS_OLD_MS, NeedsPoller, type Clock } from "../src/needsPoll";
import { OpenAsk } from "../src/OpenAsk";
import type { Need, NeedContent, TaskEntry, TaskList } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { STOP_UNKNOWN } from "../src/NeedItem";
import { COUNT_LOST } from "../src/waitingCount";
import { raiserKey, type RaiserAnswers } from "../src/waits";
import { WaitingScreen } from "./homeview";
import { railFor } from "./railfor";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

const COMMAND = "make window-test ARGS='--one <two>'";

function said(text: string): { text: string; shortened: boolean } {
  return { text, shortened: false };
}

function content(over: Partial<NeedContent> = {}): NeedContent {
  return {
    status: "read",
    needed: said("Add the settings for the window test"),
    ask: said("Have you run the command?"),
    context: said("The window test reads two settings."),
    problem: said("Neither is set."),
    label: said("window settings"),
    command: COMMAND,
    options: [
      { label: said("Yes"), reason: said("The test can run."), description: said("Both are set.") },
      { label: said("No"), reason: said("The test waits."), rule: said("Ask again tomorrow."), standing: true },
      { label: said("Never"), standing: true },
    ],
    waiting: [said("The window test"), said("The release")],
    ...over,
  };
}

function need(identity: string, over: Partial<Need> = {}): Need {
  return {
    identity,
    need_kind: "ask",
    text: "Have you run the command?",
    shortened: false,
    notify_text: "Have you run the command?",
    choices: [
      { label: "Yes", label_shortened: false, meaning: "confirmed", meaning_shortened: false },
      { label: "No", label_shortened: false, meaning: "declined", meaning_shortened: false },
    ],
    age_seconds: 60,
    raised_by: { name: "anchor-someone" },
    content: content(),
    ...over,
  };
}

// FakeClipboard keeps what was copied, or refuses it.
class FakeClipboard implements Clipboard {
  readonly texts: string[] = [];
  refuses = false;

  writeText = async (text: string): Promise<void> => {
    if (this.refuses) {
      throw new Error("no clipboard");
    }
    this.texts.push(text);
  };
}

interface Entry {
  need: Need;
  unchecked?: boolean;
}

// Asks is a list of asks that isn't the page's: it holds their states, as a
// view does, and keys each by its identity.
function Asks({ entries, clipboard }: { entries: Entry[]; clipboard: Clipboard }): ReactElement {
  const states = useAskStates();
  return (
    <ul>
      {entries.map(({ need: n, unchecked = false }) => (
        <li key={n.identity}>
          <OpenAsk
            identity={n.identity}
            need={n}
            unchecked={unchecked}
            state={states.of(n.identity)}
            onState={states.change}
            onAnswer={() => assert.fail("no option here has a key")}
            clipboard={clipboard}
          />
        </li>
      ))}
    </ul>
  );
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 10; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

interface Drawn {
  root: FakeElement;
  draw: (ui: ReactElement) => Promise<void>;
}

async function drawn(ui: ReactElement, body: (d: Drawn) => Promise<void>): Promise<void> {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  const draw = async (next: ReactElement) => {
    await act(async () => {
      root.render(next);
    });
    await settle();
  };
  await draw(ui);
  try {
    await body({ root: container, draw });
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
}

// click presses el; at is when, on performance.now()'s clock, long after
// anything moved when it isn't given.
async function click(el: FakeElement | undefined, at?: number): Promise<void> {
  assert.ok(el, "the control is there");
  await act(async () => {
    el.dispatchEvent(new FakeEvent("click", at === undefined ? {} : { timeStamp: at }));
  });
  await settle();
}

function byClass(root: FakeElement, name: string): FakeElement[] {
  return elements(root).filter((e) => e.hasClass(name));
}

function askOf(root: FakeElement, at: number): FakeElement {
  const found = byClass(root, "ask")[at];
  assert.ok(found, `ask ${at}`);
  return found;
}

function buttons(root: FakeElement): FakeElement[] {
  return elements(root).filter((e) => e.localName === "button");
}

function toggle(entry: FakeElement): FakeElement {
  return buttons(entry)[0] as FakeElement;
}

function named(entry: FakeElement, name: string): FakeElement | undefined {
  return buttons(entry).find((b) => (b.getAttribute("aria-label") ?? b.textContent) === name);
}

// parts are an open ask's headed parts, as they read.
function parts(entry: FakeElement): [string, string][] {
  return byClass(entry, "ask-part").map((p) => {
    const [heading, ...rest] = p.childNodes;
    return [heading?.textContent ?? "", rest.map((c) => c.textContent).join("|")];
  });
}

test("a closed ask is its question alone, on the button that opens it", async () => {
  await drawn(<Asks entries={[{ need: need("a") }]} clipboard={new FakeClipboard()} />, async ({ root }) => {
    const entry = askOf(root, 0);
    assert.equal(entry.textContent, "Have you run the command?");
    assert.equal(buttons(entry).length, 1);
    assert.equal(toggle(entry).textContent, "Have you run the command?");
    assert.equal(toggle(entry).getAttribute("aria-expanded"), "false");
  });
});

test("a closed ask is the same whatever the read of the details came to, and the open one says why it has none", async () => {
  // Each content, the line in place of the details, and what's needed.
  const lines: [NeedContent | undefined, string | undefined, string | undefined][] = [
    [{ status: "reading" }, "Reading the details", undefined],
    [{ status: "none" }, "No details came with this ask", undefined],
    [{ status: "unreadable" }, "The details couldn't be read", undefined],
    [undefined, "The details couldn't be read", undefined],
    [{ status: "not_shown" }, "bunki can't show the details of this ask", undefined],
    [content(), undefined, "Add the settings for the window test"],
    [{ status: "read", label: said("window settings") }, undefined, "window settings"],
    [{ status: "read" }, undefined, undefined],
  ];
  const clipboard = new FakeClipboard();
  const withContent = (c: NeedContent | undefined): Need => {
    const { content: _, ...rest } = need("a");
    return c === undefined ? rest : { ...rest, content: c };
  };
  const shape = (root: FakeElement) => elements(root).map((e) => `${e.localName}.${e.getAttribute("class") ?? ""}`);
  await drawn(<Asks entries={[{ need: withContent({ status: "reading" }) }]} clipboard={clipboard} />, async ({ root, draw }) => {
    const first = shape(root);
    for (const [c, line, needed] of lines) {
      const what = line ?? needed ?? "nothing of what's needed";
      await draw(<Asks entries={[{ need: withContent(c) }]} clipboard={clipboard} />);
      assert.equal(askOf(root, 0).textContent, "Have you run the command?", what);
      assert.deepEqual(shape(root), first, `${what}: the same elements, so nothing below moves`);
      await click(toggle(askOf(root, 0)));
      assert.equal(byClass(root, "ask-missing")[0]?.textContent, line, what);
      assert.deepEqual(parts(askOf(root, 0)).filter(([heading]) => heading === "What's needed"), needed === undefined ? [] : [["What's needed", needed]], what);
      await click(toggle(askOf(root, 0)));
    }
    // One that has nothing to say of itself still opens, on where to answer.
    await draw(<Asks entries={[{ need: withContent({ status: "none" }) }]} clipboard={clipboard} />);
    await click(toggle(askOf(root, 0)));
    assert.deepEqual(parts(askOf(root, 0)), [["Possible answers", "Yes confirmsNo declines"]]);
    assert.ok(named(askOf(root, 0), "Copy /shirabe:pending"));
  });
});

// declared is what the sheet's plain rule for selector declares.
function declared(nodes: CssNode[], selector: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const n of nodes) {
    if (n.type === "rule" && n.selectors.includes(selector)) {
      for (const d of n.declarations) {
        out[d.property] = d.value;
      }
    }
  }
  return out;
}

test("an open ask shows the whole of it, and where to answer, with no control that answers when no option has a key", async () => {
  await drawn(<Asks entries={[{ need: need("a") }]} clipboard={new FakeClipboard()} />, async ({ root }) => {
    const entry = askOf(root, 0);
    await click(toggle(entry));
    assert.equal(toggle(entry).getAttribute("aria-expanded"), "true");
    assert.deepEqual(parts(entry), [
      ["What's needed", "Add the settings for the window test"],
      ["Background", "The window test reads two settings."],
      ["Problem", "Neither is set."],
      ["Command", `${COMMAND}Copy`],
      ["Possible answers", "Yes confirmsThe test can run.Both are set.No declinesThe test waits.Sets a rule for later: Ask again tomorrow.NeverSets a rule for later."],
      ["Waiting on the answer", "The window testThe release"],
    ]);
    assert.equal(byClass(entry, "ask-where")[0]?.textContent, "You can't answer this in bunki. To answer, type this in the session that asked:");
    assert.deepEqual(
      elements(entry)
        .filter((e) => e.localName === "code")
        .map((e) => e.textContent),
      [COMMAND, "/shirabe:pending"],
    );
    assert.deepEqual(
      buttons(entry).map((b) => b.getAttribute("aria-label") ?? b.textContent),
      ["Have you run the command?", "Copy the command", "Copy /shirabe:pending"],
      "it opens, and it copies two lines",
    );
    assert.equal(elements(entry).filter((e) => ["a", "input", "select", "form"].includes(e.localName)).length, 0);
    await click(toggle(entry));
    assert.equal(byClass(entry, "ask-details").length, 0, "a second press closes it");
  });
});

test("the content's own question shows in the open ask only when it says something koto's text doesn't", async () => {
  const other = need("b", { content: content({ ask: said("Have you run the command on both machines?") }) });
  await drawn(<Asks entries={[{ need: need("a") }, { need: other }]} clipboard={new FakeClipboard()} />, async ({ root }) => {
    for (const at of [0, 1]) {
      await click(toggle(askOf(root, at)));
      assert.equal(toggle(askOf(root, at)).textContent, "Have you run the command?");
    }
    const question = (at: number) => parts(askOf(root, at)).filter(([heading]) => heading === "Question in full");
    assert.deepEqual(question(0), []);
    assert.deepEqual(question(1), [["Question in full", "Have you run the command on both machines?"]]);
  });
});

test("text shows as its characters, and a shortened one shows whole after Show all", async () => {
  const text = "**bold** <b>x</b> [a](https://example.com) \\u202e";
  const long = { text: "The first part", shortened: true, full_text: "The first part and the rest of it" };
  const n = need("a", { content: content({ needed: said(text), context: long }) });
  await drawn(<Asks entries={[{ need: n }]} clipboard={new FakeClipboard()} />, async ({ root }) => {
    const entry = askOf(root, 0);
    await click(toggle(entry));
    assert.equal(parts(entry)[0]?.[1], text);
    assert.equal(elements(entry).filter((e) => ["b", "strong", "a"].includes(e.localName)).length, 0, "no markup is drawn");
    assert.equal(parts(entry)[1]?.[1], "The first part (shortened)");
    await click(named(entry, "Show all"));
    assert.equal(parts(entry)[1]?.[1], "The first part and the rest of it");
    assert.equal(named(entry, "Show all"), undefined);
  });
});

test("each possible answer says what it does, in koto's own word when the page has none", async () => {
  const meanings = [["confirmed", "confirms"], ["declined", "declines"], ["overturned", "overturns"], ["done", "marks done"], ["a_new_word", "a_new_word"]] as const;
  const choices = meanings.map(([meaning], i) => ({ label: `L${i}`, label_shortened: false, meaning, meaning_shortened: false }));
  await drawn(<Asks entries={[{ need: need("a", { choices, content: { status: "none" } }) }]} clipboard={new FakeClipboard()} />, async ({ root }) => {
    await click(toggle(askOf(root, 0)));
    assert.deepEqual(byClass(root, "need-meaning").map((e) => e.textContent), meanings.map(([, word]) => word));
  });
});

test("an ask's unchecked line is there for a screen reader before its words are", async () => {
  await drawn(<Asks entries={[{ need: need("a") }]} clipboard={new FakeClipboard()} />, async ({ root }) => {
    await click(toggle(askOf(root, 0)));
    assert.equal(byClass(root, "ask-unchecked")[0]?.getAttribute("role"), "status");
  });
  const css = readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css");
  assert.deepEqual(declared(css, ".ask-unchecked:empty"), { margin: "0" }, "never taken out with display");
});

test("a content that says its answer sets a rule says so, unless an answer does", async () => {
  const standing = need("a", { content: content({ standing: true, options: [{ label: said("Yes") }] }) });
  const each = need("b", { content: content({ standing: true }) });
  await drawn(<Asks entries={[{ need: standing }, { need: each }]} clipboard={new FakeClipboard()} />, async ({ root }) => {
    await click(toggle(askOf(root, 0)));
    await click(toggle(askOf(root, 1)));
    assert.ok(askOf(root, 0).textContent.includes("The answer sets a rule for later."));
    assert.ok(!askOf(root, 1).textContent.includes("The answer sets a rule for later."));
  });
});

test("a command bunki-core can't give isn't shown or copied, and the ask says so", async () => {
  const { command: _, ...rest } = content();
  const n = need("a", { content: { ...rest, command_withheld: true } });
  await drawn(<Asks entries={[{ need: n }]} clipboard={new FakeClipboard()} />, async ({ root }) => {
    const entry = askOf(root, 0);
    await click(toggle(entry));
    assert.deepEqual(parts(entry)[3], ["Command", "A command came with this ask, but bunki can't show it."]);
    assert.equal(named(entry, "Copy the command"), undefined);
  });
});

test("an open ask stays as it was, in the same elements, through three refreshes with asks arriving above it", async () => {
  const clipboard = new FakeClipboard();
  const kept = { need: need("kept") };
  await drawn(<Asks entries={[kept]} clipboard={clipboard} />, async ({ root, draw }) => {
    await click(toggle(askOf(root, 0)));
    const entry = askOf(root, 0);
    const before = elements(entry);
    const text = entry.textContent;
    const above: Entry[] = [];
    for (const id of ["new-1", "new-2", "new-3"]) {
      above.unshift({ need: need(id, { content: content({ needed: said(id) }) }) });
      // A refresh brings every ask as a new object.
      await draw(<Asks entries={[...above, { need: structuredClone(kept.need) }]} clipboard={clipboard} />);
      const now = askOf(root, above.length);
      assert.equal(now, entry, "the ask moved down as it is, so its focus and scroll place go with it");
      assert.deepEqual(elements(now), before);
      assert.equal(now.textContent, text);
      assert.deepEqual(
        byClass(root, "ask").map((e) => e.hasClass("ask-open")),
        [...above.map(() => false), true],
        "only the one that was opened is open",
      );
    }
  });
});

test("an open ask a read couldn't check stays with its text and says so, until a read has it again", async () => {
  const clipboard = new FakeClipboard();
  await drawn(<Asks entries={[{ need: need("a") }]} clipboard={clipboard} />, async ({ root, draw }) => {
    await click(toggle(askOf(root, 0)));
    const entry = askOf(root, 0);
    const whole = parts(entry);
    await draw(<Asks entries={[{ need: need("a"), unchecked: true }]} clipboard={clipboard} />);
    assert.ok(askOf(root, 0) === entry);
    assert.deepEqual(parts(entry), whole);
    assert.equal(byClass(entry, "ask-unchecked")[0]?.textContent, "bunki couldn't check this ask again. This is what it said last.");
    await draw(<Asks entries={[{ need: need("a") }]} clipboard={clipboard} />);
    assert.equal(byClass(entry, "ask-unchecked")[0]?.textContent, "");
    assert.ok(entry.hasClass("ask-open"));
  });
});

test("an open ask settled elsewhere goes, and the one that takes its place isn't open", async () => {
  const clipboard = new FakeClipboard();
  await drawn(<Asks entries={[{ need: need("a") }, { need: need("b") }]} clipboard={clipboard} />, async ({ root, draw }) => {
    await click(toggle(askOf(root, 0)));
    const next = askOf(root, 1);
    await draw(<Asks entries={[{ need: need("b") }]} clipboard={clipboard} />);
    assert.equal(byClass(root, "ask").length, 1);
    assert.ok(askOf(root, 0) === next);
    assert.ok(!next.hasClass("ask-open"));
    assert.equal(byClass(root, "ask-details").length, 0);
  });
});

test("a double-click on Copy copies the command as it's shown, and does nothing else", async () => {
  const clipboard = new FakeClipboard();
  await drawn(<Asks entries={[{ need: need("a") }]} clipboard={clipboard} />, async ({ root }) => {
    const entry = askOf(root, 0);
    await click(toggle(entry));
    const before = elements(entry);
    const copy = named(entry, "Copy the command");
    await click(copy);
    await click(copy);
    const shown = elements(entry).find((e) => e.localName === "code")?.textContent;
    assert.deepEqual(clipboard.texts, [COMMAND, COMMAND]);
    assert.equal(shown, COMMAND, "what's copied is what's there to read");
    assert.deepEqual(elements(entry), before, "its answer has its place already, so no button moves");
    assert.deepEqual(byClass(entry, "ask-copied").map((e) => e.textContent), ["Copied.", ""]);

    await click(named(entry, "Copy /shirabe:pending"));
    assert.equal(clipboard.texts[2], "/shirabe:pending");
    assert.deepEqual(byClass(entry, "ask-copied").map((e) => e.textContent), ["", "Copied."]);
    clipboard.refuses = true;
    await click(copy);
    assert.deepEqual(byClass(entry, "ask-copied").map((e) => e.textContent), ["Couldn't copy. Select the command and copy it.", ""]);
  });
});

test("a press within 700 ms of an ask's buttons moving does nothing, and one after that works", async () => {
  assert.equal(SETTLE_MS, 700);
  // Each ask's buttons sit 100 pixels under the last ask's.
  const proto = FakeElement.prototype as unknown as { getBoundingClientRect?: (this: FakeElement) => unknown };
  proto.getBoundingClientRect = function () {
    let top = 0;
    for (let el: unknown = this; el instanceof FakeElement; el = el.parentNode) {
      if (el.localName === "li" && el.parentNode instanceof FakeElement) {
        top += 100 * el.parentNode.childNodes.indexOf(el);
      }
    }
    return { top, bottom: top + 20, left: 0, right: 100 };
  };
  const clipboard = new FakeClipboard();
  try {
    await drawn(<Asks entries={[{ need: need("a") }]} clipboard={clipboard} />, async ({ root, draw }) => {
      await click(toggle(askOf(root, 0)));
      const entry = askOf(root, 0);
      const copy = named(entry, "Copy the command");
      const from = performance.now();
      await draw(<Asks entries={[{ need: need("new") }, { need: need("a") }]} clipboard={clipboard} />);
      const to = performance.now();
      await click(copy, from + 30);
      await click(toggle(entry), from + SETTLE_MS - 1);
      await click(toggle(askOf(root, 0)), from + SETTLE_MS - 1);
      assert.deepEqual(clipboard.texts, []);
      assert.ok(entry.hasClass("ask-open"), "the press meant for something else didn't close it");
      assert.ok(!askOf(root, 0).hasClass("ask-open"), "nor open the one that arrived");
      await click(copy, to + SETTLE_MS + 1);
      assert.deepEqual(clipboard.texts, [COMMAND]);
    });
  } finally {
    delete proto.getBoundingClientRect;
  }
});

test("a button that comes back to where it was as an ask opens again waits like one that moved, and so does the button that closed it", async () => {
  // Nothing moves here: buttons only go and come back.
  const proto = FakeElement.prototype as unknown as { getBoundingClientRect?: (this: FakeElement) => unknown };
  proto.getBoundingClientRect = () => ({ top: 10, bottom: 30, left: 0, right: 100 });
  const clipboard = new FakeClipboard();
  try {
    await drawn(<Asks entries={[{ need: need("a") }]} clipboard={clipboard} />, async ({ root }) => {
      const entry = askOf(root, 0);
      await click(toggle(entry));
      const closed = performance.now();
      await click(toggle(entry));
      assert.ok(!entry.hasClass("ask-open"));
      await click(toggle(entry), closed + SETTLE_MS - 1);
      assert.ok(!entry.hasClass("ask-open"), "a second click so soon doesn't open it again");
      const opened = performance.now();
      await click(toggle(entry));
      assert.ok(entry.hasClass("ask-open"));
      await click(named(entry, "Copy the command"), opened + SETTLE_MS - 1);
      assert.deepEqual(clipboard.texts, []);
      await click(named(entry, "Copy the command"));
      assert.deepEqual(clipboard.texts, [COMMAND]);
    });
  } finally {
    delete proto.getBoundingClientRect;
  }
});

test("an ask that comes under a resting pointer gets no room above it, which would move the others", async () => {
  const proto = FakeElement.prototype as unknown as { getBoundingClientRect?: (this: FakeElement) => unknown };
  proto.getBoundingClientRect = () => ({ top: 0, bottom: 20, left: 0, right: 100 });
  const Page = ({ asks }: { asks: Need[] }) => {
    usePointer();
    return <Asks entries={asks.map((n) => ({ need: n }))} clipboard={new FakeClipboard()} />;
  };
  try {
    await drawn(<Page asks={[]} />, async ({ root, draw }) => {
      await act(async () => {
        dom.document.body.dispatchEvent(new FakeEvent("pointermove", { clientX: 50, clientY: 10 }));
      });
      await draw(<Page asks={[need("a")]} />);
      const [room, ...more] = byClass(root, "card-room");
      assert.ok(room !== undefined && more.length === 0, "one ask");
      assert.equal(Number.parseFloat(room.style.height ?? "") || 0, 0);
    });
  } finally {
    delete proto.getBoundingClientRect;
  }
});

test("an ask takes its width from what holds it: no rule of its own sets one, and its lines wrap", () => {
  const css = readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css");
  const own = css.flatMap((n) => (n.type === "rule" ? n.selectors.filter((s) => /\.ask\b/.test(s)) : []));
  assert.ok(own.length > 5, own.join(", "));
  // The question's button alone is wider, by its padding: its margins take that
  // back, so its text has the width of what holds it.
  const toggle = declared(css, ".ask-toggle");
  assert.equal(toggle.width, "calc(100% + 2 * var(--s-1))");
  assert.equal(toggle.padding, "0 var(--s-1)");
  assert.equal(toggle["margin-left"], "calc(-1 * var(--s-1))");
  assert.equal(toggle["margin-right"], "calc(-1 * var(--s-1))");
  for (const selector of own.filter((s) => s !== ".ask-toggle")) {
    const rule = declared(css, selector);
    assert.ok(["", "0", "100%"].includes(rule["min-width"] ?? rule.width ?? ""), `${selector} sets a width`);
  }
  assert.equal(declared(css, ".ask-copy")["flex-wrap"], "wrap");
  assert.equal(declared(css, ".ask-copy code")["overflow-wrap"], "anywhere");
  assert.equal(declared(css, ".ask-toggle")["overflow-wrap"], "anywhere");
  assert.equal(declared(css, ".need-text")["white-space"], "pre-wrap");
  assert.equal(declared(css, ".need-item")["overflow-wrap"], "anywhere");
});

// From here on, what the page keeps for the component.

const WS = "/work/ws";

function task(id: string): TaskEntry {
  return { id, name: id, created: "2026-11-30T10:00:00Z", agent: "claude", workspace_root: WS, mark: "working" };
}

function list(...ids: string[]): TaskList {
  return { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: ids.map(task) };
}

// NEW is a second top session, with nothing waiting.
const NEW: [string, TreeRead] = ["new", { state: "ok", needs: [], unread: false, familyUnread: false }];

const LINEAGE = new Map<string, RootLineage>([[WS, { state: "ok", links: [] }]]);

// raisers answers for the listed, working session that raised every ask here:
// it isn't stopped on any of them. The page goes by an answer for ten seconds,
// so each one is as old as the draw it's for, however long the tests before it took.
const RAISED_BY = { name: "anchor-top", task_id: "top" };
const raisers = (): RaiserAnswers => new Map([[raiserKey("top", RAISED_BY.name), { state: "read", doc: { status: "ok", armed: true, wait: null, needs: [] }, at: Date.now() }]]);

function waitingScreen(needs: NeedsByTop, lost = false): ReactElement {
  return <WaitingScreen rail={railFor(list("top", "new"), { lineage: LINEAGE, needs, raisers: raisers(), lost })} onSelect={() => {}} />;
}

test("on the Waiting screen an open ask alone stays while the connection is lost, and goes when a whole read no longer has it", async () => {
  const read = (...needs: Need[]): NeedsByTop => new Map([["top", { state: "ok", needs, unread: false, familyUnread: false }], NEW]);
  const listed = (id: string) => need(id, { raised_by: RAISED_BY });
  const both = read(listed("a"), listed("b"));
  // said is the raiser's state and whether every ask says it isn't stopped on
  // it: in sight where it's open, else on being hovered.
  const said = (root: FakeElement) => [
    [...byClass(root, "need-raiser-mark"), ...byClass(root, "waiting-word")][0]?.textContent,
    byClass(root, "ask").every((a) => {
      const about = toggle(a).getAttribute("title") ?? byClass(a, "need-kind")[0]?.textContent ?? "";
      return about.includes("Session isn't stopped on this") && !about.includes(STOP_UNKNOWN);
    }),
  ];
  await drawn(waitingScreen(both), async ({ root, draw }) => {
    assert.deepEqual(said(root), ["Working", true]);
    await click(toggle(askOf(root, 0)));
    const entry = askOf(root, 0);
    const whole = parts(entry);
    await draw(waitingScreen(both, true));
    assert.equal(byClass(root, "ask").length, 1);
    assert.ok(askOf(root, 0) === entry);
    assert.deepEqual(parts(entry), whole);
    assert.equal(unchecked(root), 1);
    assert.ok(root.textContent.includes(COUNT_LOST));
    // Nothing tells then what its session does.
    assert.deepEqual(said(root), ["Can't tell", false]);
    assert.ok(root.textContent.includes(STOP_UNKNOWN));
    // Closed while the connection is lost, it's still there to open again.
    await click(toggle(entry));
    assert.ok(askOf(root, 0) === entry);
    assert.ok(!entry.hasClass("ask-open"));
    await click(toggle(entry));
    assert.deepEqual(parts(entry), whole);
    await draw(waitingScreen(both));
    assert.equal(byClass(root, "ask").length, 2);
    assert.equal(unchecked(root), 0);
    assert.ok(!root.textContent.includes(COUNT_LOST));
    assert.deepEqual(said(root), ["Working", true]);

    // While a session that has just started has no answer yet, both stay.
    const starting = new Map([...both].filter(([id]) => id !== "new"));
    await draw(waitingScreen(starting));
    assert.equal(byClass(root, "ask").length, 2);
    assert.deepEqual(parts(askOf(root, 0)), whole);
    assert.deepEqual(said(root), ["Working", true]);
    // When the connection goes then, the open one alone stays, and both are
    // back with it.
    await draw(waitingScreen(both, true));
    assert.equal(byClass(root, "ask").length, 1);
    await draw(waitingScreen(starting));
    assert.equal(byClass(root, "ask").length, 2);
    assert.deepEqual(parts(askOf(root, 0)), whole);
    await draw(waitingScreen(both));

    // A failed read keeps both, and the open one says it wasn't checked.
    await draw(waitingScreen(new Map([["top", { state: "ok", needs: [listed("a"), listed("b")], unread: false, familyUnread: false, held: "failed" }], NEW])));
    assert.equal(byClass(root, "ask").length, 2);
    assert.equal(unchecked(root), 1);

    await draw(waitingScreen(read(listed("b"))));
    assert.equal(byClass(root, "ask").length, 1);
    assert.equal(byClass(root, "ask-details").length, 0);
  });
});

test("an ask kept while the connection is lost has no notice of the question it was merged with", async () => {
  const shown: boolean[] = [];
  function Trees({ band }: { band: NeedsBand }): ReactElement {
    const asks = useAskStates();
    const items = useShownTrees(band, asks).flatMap((t) => t.items);
    shown.push(...items.map((i) => i.kind === "need" && i.wait !== undefined));
    return <button type="button" onClick={() => asks.change("a", { open: true })} />;
  }
  const stopped: TaskList = { ...list("top"), tasks: [{ ...task("top"), mark: "waiting", wait: { kind: "question", card: false }, dialog_needs: ["a"] }] };
  const needs: NeedsByTop = new Map([["top", { state: "ok", needs: [need("a", { raised_by: RAISED_BY })], unread: false, familyUnread: false }]]);
  const bandOf = (lost: boolean) => railFor(stopped, { lineage: LINEAGE, needs, lost }).band;
  await drawn(<Trees band={bandOf(false)} />, async ({ root, draw }) => {
    assert.deepEqual(shown.splice(0), [true]);
    await click(buttons(root)[0]);
    shown.length = 0;
    await draw(<Trees band={bandOf(true)} />);
    assert.deepEqual(shown, [false]);
  });
});

// unchecked is how many asks say they couldn't be checked.
function unchecked(root: FakeElement): number {
  return byClass(root, "ask-unchecked").filter((e) => e.textContent !== "").length;
}

// FakeClock runs the poller's timers as time is moved on.
class FakeClock implements Clock {
  private at = 0;
  private timers = new Map<number, { due: number; fn: () => void }>();
  private next = 1;

  time = (): number => this.at;
  set = (fn: () => void, ms: number): number => {
    this.timers.set(this.next, { due: this.at + ms, fn });
    return this.next++;
  };
  clear = (id: number | undefined): void => {
    if (id !== undefined) {
      this.timers.delete(id);
    }
  };

  async advance(ms: number): Promise<void> {
    this.at += ms;
    for (const [id, t] of [...this.timers]) {
      if (t.due <= this.at && this.timers.delete(id)) {
        t.fn();
      }
    }
    await new Promise<void>((resolve) => setImmediate(resolve));
  }
}

test("a partial read that leaves an ask out keeps it, unchecked; a content once read stays while a later one is being read or can't be", async () => {
  const clock = new FakeClock();
  let answer: NeedsResult = { ok: false, reason: "failed" };
  let last: NeedsByTop = new Map();
  let reads = 0;
  const poller = new NeedsPoller(
    async () => {
      reads++;
      return answer;
    },
    (needs) => {
      last = needs;
    },
    () => {},
    clock,
  );
  const next = async (needs: Need[], unread: boolean, family_unread = false) => {
    answer = { ok: true, value: { schema: "bunki.needs/v1", task_id: "top", status: "ok", needs, unread, family_unread } };
    await clock.advance(NEEDS_CYCLE_MS);
    const read = last.get("top");
    assert.ok(read?.state === "ok");
    return read.needs.map((n) => [n.identity, n.unchecked === true, n.content?.status]);
  };
  poller.start();
  poller.setTops(["top"]);
  await clock.advance(0);

  // No read has been whole yet, so an ask is kept from the partial ones.
  assert.deepEqual(await next([need("a")], true), [["a", false, "read"]]);
  assert.deepEqual(await next([need("b")], true), [["a", true, "read"], ["b", false, "read"]]);
  assert.deepEqual(await next([need("a"), need("b")], false), [["a", false, "read"], ["b", false, "read"]]);
  assert.deepEqual(await next([need("b")], true), [["a", true, "read"], ["b", false, "read"]]);
  for (const status of ["reading", "unreadable"] as const) {
    assert.deepEqual(await next([need("a", { content: { status } })], false), [["a", false, "read"]], status);
  }
  assert.deepEqual(await next([need("a", { content: { status: "none" } })], false), [["a", false, "none"]]);

  // The content came with a partial read, after the last whole one, and the
  // next partial read leaves the ask out: it keeps what it had.
  assert.deepEqual(await next([need("c", { content: { status: "reading" } })], false), [["c", false, "reading"]]);
  assert.deepEqual(await next([need("c")], true), [["c", false, "read"]]);
  assert.deepEqual(await next([need("d")], true), [["c", true, "read"], ["d", false, "read"]], "and one raised since is shown");
  assert.deepEqual(await next([need("a", { content: { status: "none" } })], false), [["a", false, "none"]]);

  // A koto that can't list the whole family never does better, so its answer
  // takes an ask away as a whole one does.
  assert.deepEqual(await next([need("e")], false, true), [["e", false, "read"]]);
  assert.deepEqual(await next([need("a", { content: { status: "none" } })], false, true), [["a", false, "none"]]);

  // An answer too long in coming says the ones there weren't checked.
  answer = { ok: false, reason: "reading" };
  await clock.advance(NEEDS_OLD_MS);
  const slow = last.get("top");
  assert.ok(slow?.state === "ok");
  assert.equal(slow.held, "slow");
  assert.deepEqual(slow.needs.map((n) => n.unchecked), [true]);
  assert.deepEqual(await next([], false), [], "only a whole read takes an ask away");
  assert.ok(reads > 0);
  poller.stop();
});

test("a content out of shape reads unreadable, and one in shape keeps only what the page knows", () => {
  for (const bad of [null, "read", 3, {}, { status: "new_word" }, []]) {
    assert.deepEqual(needContent(bad), { status: "unreadable" });
  }
  assert.deepEqual(needContent(content()), content());
  assert.deepEqual(
    needContent({
      status: "read",
      needed: "a bare string",
      context: { text: "" },
      problem: { text: "p", shortened: "yes", full_text: 4 },
      command: 7,
      command_withheld: "true",
      options: [{ reason: said("no label") }, null, { label: said("Yes"), standing: "true", extra: 1 }],
      waiting: [said("w"), 3],
      other: true,
    }),
    { status: "read", problem: said("p"), options: [{ label: said("Yes") }], waiting: [said("w")] },
  );
});
