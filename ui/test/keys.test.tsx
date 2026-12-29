// The keys that work from anywhere: K for the search field, B for the list, and
// Escape, which closes one thing a press (keys.ts, Frame.tsx, FindField.tsx).
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { pressed } from "../src/keys";
import { ASK_REMOVE } from "../src/MoreMenu";
import { elements, type FakeElement, FakeEvent } from "./dom";
import { byClass, one, type Page, same, shown, withPage } from "./framepage";
import { chooseIn, dots, menuItem } from "./menu";

type Input = FakeElement & { value: string };
const field = (page: Page) => elements(one(page.root, "find")).find((e) => e.localName === "input") as Input;

// on says which system the page runs on.
function on(t: TestContext, platform: string): void {
  const before = Object.getOwnPropertyDescriptor(globalThis, "navigator");
  Object.defineProperty(globalThis, "navigator", { configurable: true, value: { platform } });
  t.after(() => {
    if (before === undefined) {
      Reflect.deleteProperty(globalThis, "navigator");
    } else {
      Object.defineProperty(globalThis, "navigator", before);
    }
  });
}

function keydown(key: string, init: Record<string, unknown> = {}): FakeEvent {
  const event = new FakeEvent("keydown", { key });
  for (const [name, value] of Object.entries({ code: `Key${key.toUpperCase()}`, ctrlKey: false, metaKey: false, shiftKey: false, altKey: false, repeat: false, isComposing: false, ...init })) {
    Reflect.set(event, name, value);
  }
  return event;
}

async function send(page: Page, event: FakeEvent, el = page.focused): Promise<FakeEvent> {
  await page.send(el, event);
  return event;
}

async function type(page: Page, text: string): Promise<void> {
  field(page).focus();
  field(page).value = text;
  await page.send(field(page), new FakeEvent("input"));
}

test("Control with K puts the focus in the search field, and Control with B folds and opens the list", async (t) => {
  on(t, "Linux x86_64");
  await withPage({ width: 1200 }, async (page) => {
    let selected = 0;
    Reflect.set(field(page), "select", () => selected++);
    const k = await send(page, keydown("k", { ctrlKey: true }));
    assert.ok(k.defaultPrevented, "the browser's own meaning is off");
    same(page.focused, field(page), "the field has the focus");
    assert.equal(selected, 1, "what's typed is selected, so typing replaces it");
    const b = await send(page, keydown("b", { ctrlKey: true }));
    assert.ok(b.defaultPrevented);
    assert.equal(page.left, "bar");
    await send(page, keydown("b", { ctrlKey: true }));
    assert.equal(page.left, "list");
  });
});

test("K opens a folded list first, and one laid over the main area too", async (t) => {
  on(t, "Linux x86_64");
  for (const [width, left] of [
    [1200, "list"],
    [480, "over"],
  ] as const) {
    await withPage({ width }, async (page) => {
      Reflect.set(field(page), "select", () => {});
      if (width === 1200) {
        await page.click(page.fold);
      }
      assert.equal(page.left, "bar");
      await send(page, keydown("k", { ctrlKey: true }));
      assert.equal(page.left, left, `${width} wide`);
      assert.ok(shown(field(page)));
      same(page.focused, field(page), "the field has the focus");
    });
  }
});

test("a key works from a text field too, but on a Mac Control there is the system's own", (t) => {
  const at = (localName: string, init: Record<string, unknown>) => {
    const event = keydown("k", init);
    Reflect.set(event, "target", { localName });
    return pressed(event as unknown as KeyboardEvent);
  };
  on(t, "Linux x86_64");
  assert.equal(at("textarea", { ctrlKey: true }), "K");
  assert.equal(at("body", { metaKey: true }), undefined, "the key with the system's sign");
  on(t, "MacIntel");
  assert.equal(at("body", { metaKey: true }), "K");
  assert.equal(at("textarea", { metaKey: true }), "K");
  assert.equal(at("body", { ctrlKey: true }), "K");
  assert.equal(at("textarea", { ctrlKey: true }), undefined, "deletes to the end of the line");
  assert.equal(at("input", { ctrlKey: true }), undefined);
});

test("only the key itself counts: once while it's held, with nothing else held, and not while composing", (t) => {
  on(t, "Linux x86_64");
  const said = (key: string, init: Record<string, unknown> = {}) => pressed(keydown(key, { ctrlKey: true, ...init }) as unknown as KeyboardEvent);
  assert.equal(said("k"), "K");
  assert.equal(said("K"), "K", "with the capitals locked");
  for (const init of [{ ctrlKey: false }, { repeat: true }, { shiftKey: true }, { altKey: true }, { metaKey: true }, { isComposing: true }]) {
    assert.equal(said("k", init), undefined, JSON.stringify(init));
  }
  const done = keydown("k", { ctrlKey: true });
  done.preventDefault();
  assert.equal(pressed(done as unknown as KeyboardEvent), undefined, "a key that something else took");
  // A keyboard with other letters goes by the key's place, one with Latin letters
  // in another order by the letter.
  assert.equal(said("л", { code: "KeyK" }), "K");
  assert.equal(said("t", { code: "KeyK" }), "T");
  assert.equal(said(";", { code: "KeyK" }), "");
});

test("with no workspace yet there's no search field, and K is left to the browser", async (t) => {
  on(t, "Linux x86_64");
  await withPage({ width: 1200, root: null }, async (page) => {
    assert.equal(byClass(page.root, "find").length, 0);
    assert.ok(!(await send(page, keydown("k", { ctrlKey: true }))).defaultPrevented);
  });
});

test("the search field and the fold button name their key in their hover text", async (t) => {
  for (const [platform, sign] of [
    ["Linux x86_64", "Control"],
    ["MacIntel", "Command"],
  ] as const) {
    on(t, platform);
    await withPage({ width: 1200 }, async (page) => {
      assert.equal(field(page).getAttribute("title"), `Find a session (${sign}+K)`);
      assert.ok(page.fold.getAttribute("title")?.endsWith(` (${sign}+B)`), page.fold.getAttribute("title") ?? "no title");
      assert.ok(!page.fold.getAttribute("aria-label")?.includes("+"), "its name stays as it was");
    });
  }
});

test("in a prompt that has to be answered first, neither key does anything", async (t) => {
  on(t, "Linux x86_64");
  await withPage({ width: 1200 }, async (page) => {
    await page.click(page.row("one"));
    const main = one(page.root, "main");
    await chooseIn(main, ASK_REMOVE, (el) => page.click(el));
    const keep = one(main, "remove-keep");
    for (const letter of ["k", "b"]) {
      const event = await send(page, keydown(letter, { ctrlKey: true }), keep);
      assert.ok(!event.defaultPrevented, letter);
    }
    assert.ok(page.focused !== field(page), "the focus stays in the prompt");
    assert.equal(page.left, "list");
  });
});

test("with the header's menu open, K closes it on the way to the search, and Escape closes it before it empties the search", async (t) => {
  on(t, "Linux x86_64");
  await withPage({ width: 1200 }, async (page) => {
    await page.click(page.row("one"));
    await type(page, "one");
    Reflect.set(field(page), "select", () => undefined);
    const main = one(page.root, "main");
    const opener = dots(main) as FakeElement;
    const isOpen = () => menuItem(main, ASK_REMOVE) !== undefined;
    await page.click(opener);
    assert.ok(isOpen());
    const from = page.focused;
    await send(page, keydown("k", { ctrlKey: true }));
    same(page.focused, field(page), "K goes to the search");
    // The page here moves the focus without the event a browser sends with it.
    const left = new FakeEvent("focusout");
    Reflect.set(left, "relatedTarget", field(page));
    await send(page, left, from);
    assert.ok(!isOpen(), "and leaves no menu open");
    await page.click(opener);
    assert.ok(isOpen());
    const escape = async () => {
      await send(page, new FakeEvent("keydown", { key: "Escape" }));
      await send(page, new FakeEvent("keyup", { key: "Escape" }));
      return [isOpen(), field(page).value, page.view];
    };
    assert.deepEqual(await escape(), [false, "one", "conversation"], "the menu first");
    assert.deepEqual(await escape(), [false, "", "conversation"], "then the search");
    assert.deepEqual(await escape(), [false, "", "overview"], "then the view");
  });
});

// emptiesThenHome presses Escape in the list with a search typed.
async function emptiesThenHome(page: Page): Promise<void> {
  await page.click(page.row("one"));
  assert.equal(page.view, "conversation");
  await type(page, "one");
  const row = page.row("one");
  row.focus();
  const first = await send(page, new FakeEvent("keydown", { key: "Escape" }));
  assert.ok(first.defaultPrevented);
  assert.equal(field(page).value, "", "the search's text");
  assert.equal(page.view, "conversation", "and not the view");
  same(page.focused, field(page), "the focus goes to the field");
  const held = await send(page, new FakeEvent("keydown", { key: "Escape", repeat: true }));
  assert.ok(held.defaultPrevented, "held down");
  assert.equal(page.view, "conversation");
  (page.root as FakeElement).focus();
  await send(page, new FakeEvent("keydown", { key: "Escape" }));
  assert.equal(page.view, "overview", "the next press");
}

test("Escape empties the search from anywhere on the page, then goes home; held down it does one of them", async () => {
  await withPage({ width: 1200 }, emptiesThenHome);
});

// There the search field comes later than everything else that listens for the
// key.
test("Escape does one thing at a time too in a window that began with no workspace", async () => {
  await withPage({ width: 1200, root: null }, async (page) => {
    await page.click(byClass(page.root, "chooser-choice")[0] as FakeElement);
    await emptiesThenHome(page);
  });
});

test("Escape leaves the search's text alone while the list is folded, and goes home", async () => {
  await withPage({ width: 1200 }, async (page) => {
    await page.click(page.row("one"));
    await type(page, "one");
    await page.click(page.fold);
    assert.equal(page.left, "bar");
    await send(page, new FakeEvent("keydown", { key: "Escape" }), page.root);
    assert.equal(page.view, "overview");
    assert.equal(field(page).value, "one", "a text nobody sees isn't emptied unseen");
  });
});

test("Escape held down doesn't go home, and in another field it leaves the search alone", async () => {
  await withPage({ width: 1200 }, async (page) => {
    await page.click(page.row("one"));
    await send(page, new FakeEvent("keydown", { key: "Escape", repeat: true }), page.root);
    assert.equal(page.view, "conversation");
    await type(page, "one");
    const box = elements(one(page.root, "conversation")).find((e) => e.localName === "textarea");
    assert.ok(box !== undefined, "the message box");
    await send(page, new FakeEvent("keydown", { key: "Escape" }), box);
    assert.equal(field(page).value, "one");
  });
});
