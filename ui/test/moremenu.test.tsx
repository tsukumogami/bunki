// The three dots and the menu they open: what it offers, and that it opens,
// moves and closes by key and by pointer.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { useRef, type ReactElement } from "react";
import { ASK_REMOVE, HIDE_TOOLS, MORE, MoreMenu, SHOW_TOOLS } from "../src/MoreMenu";
import type { SessionWait } from "../src/waits";
import { all, readMarkup, readSheet } from "./cascade";
import { elements, FakeElement } from "./dom";
import { Asked, focused, Whole, withView, type View } from "./headerpage";

function Menu(props: { tools?: boolean; shown?: boolean; onTools?: () => void; onRemove?: (() => void) | undefined; removing?: boolean }): ReactElement {
  const dots = useRef<HTMLButtonElement | null>(null);
  return (
    <div>
      <MoreMenu button={dots} hasTools={props.tools ?? true} toolsShown={props.shown ?? true} onTools={props.onTools ?? (() => {})} onRemove={props.onRemove} removing={props.removing} />
      <textarea />
    </div>
  );
}

const noop = () => {};

function onItem(label: string): void {
  assert.equal(focused()?.textContent, label);
}

function closed(view: View, why: string): void {
  assert.ok(view.role("menu") === undefined, why);
  assert.equal(view.button(MORE).getAttribute("aria-expanded"), "false");
}

test("the dots open the menu, which offers what there is and nothing else", async () => {
  await withView(<Menu onRemove={noop} />, async (view) => {
    closed(view, "at first");
    await view.press(MORE);
    assert.equal(view.button(MORE).getAttribute("aria-expanded"), "true");
    assert.equal(view.button(MORE).getAttribute("aria-controls"), view.role("menu")?.getAttribute("id"));
    assert.equal(view.role("menu")?.textContent, HIDE_TOOLS + ASK_REMOVE);
    assert.equal(view.button(HIDE_TOOLS).getAttribute("aria-keyshortcuts"), "Control+O");
    await view.draw(<Menu shown={false} />);
    assert.equal(view.role("menu")?.textContent, SHOW_TOOLS);
    await view.press(MORE);
    closed(view, "the dots close it too");
  });
  await withView(<Menu tools={false} onRemove={noop} />, async (view) => {
    await view.press(MORE);
    assert.equal(view.role("menu")?.textContent, ASK_REMOVE);
  });
  await withView(<Menu tools={false} />, async (view) => {
    assert.equal(view.has(MORE), false, "nothing to offer, no dots");
  });
});

test("the arrows, Home and End move in the menu and round its ends", async () => {
  await withView(<Menu onRemove={noop} />, async (view) => {
    await view.press(MORE);
    onItem(HIDE_TOOLS);
    for (const [key, item] of [
      ["ArrowDown", ASK_REMOVE],
      ["ArrowDown", HIDE_TOOLS],
      ["ArrowUp", ASK_REMOVE],
      ["Home", HIDE_TOOLS],
      ["End", ASK_REMOVE],
    ] as const) {
      const event = await view.key(key);
      assert.ok(event.defaultPrevented, key);
      onItem(item);
    }
  });
});

test("an arrow on the dots opens the menu at that end", async () => {
  for (const [key, item] of [
    ["ArrowDown", HIDE_TOOLS],
    ["ArrowUp", ASK_REMOVE],
  ] as const) {
    await withView(<Menu onRemove={noop} />, async (view) => {
      await view.send(view.button(MORE), "keydown", { key });
      onItem(item);
    });
  }
});

test("opened with the mouse the menu itself has the focus, and the first arrow goes to the first item", async () => {
  for (const key of ["ArrowDown", "ArrowUp"]) {
    await withView(<Menu onRemove={noop} />, async (view) => {
      await view.send(view.button(MORE), "click", { detail: 1 });
      assert.ok(focused() !== undefined && focused() === view.role("menu"), "no item has the focus");
      assert.equal(view.role("menu")?.getAttribute("tabindex"), "-1", "a browser gives the focus only to what can take it");
      await view.draw(<Menu />);
      assert.ok(focused() === view.role("menu"), "nor once an item has gone");
      await view.draw(<Menu onRemove={noop} />);
      await view.key(key);
      onItem(HIDE_TOOLS);
    });
  }
  await withView(<Menu onRemove={noop} />, async (view) => {
    await view.send(view.button(MORE), "click", { detail: 1 });
    assert.equal((await view.key("Escape")).defaultPrevented, true);
    closed(view, "Escape");
    assert.ok(focused() === view.button(MORE));
  });
});

test("Tab never reaches the menu itself, and with the menu open it closes it and goes on from the dots", async () => {
  await withView(<Menu onRemove={noop} />, async (view) => {
    // The fake DOM moves no focus by Tab, so what Tab stops on is worked out.
    const stops = () => {
      const reached = elements(view.root).filter((e) => !e.hasAttribute("disabled") && (e.getAttribute("tabindex") ?? (["button", "textarea"].includes(e.localName) ? "0" : "-1")) !== "-1");
      return reached.map((e) => e.getAttribute("aria-label") ?? e.localName);
    };
    const before = stops();
    assert.ok(before.includes(MORE));
    await view.send(view.button(MORE), "click", { detail: 1 });
    assert.ok(focused() !== undefined && focused() === view.role("menu"), "the page puts the focus there");
    assert.equal(view.role("menu")?.getAttribute("tabindex"), "-1");
    assert.deepEqual(stops(), before, "neither the menu nor an item is a stop");
    const event = await view.key("Tab");
    closed(view, "Tab");
    assert.ok(focused() === view.button(MORE));
    assert.equal(event.defaultPrevented, false, "the browser goes on from the dots");
  });
});

// ring is the outline of what has the focus, in the main area, worked out from
// the styles as if the keyboard was used last: the reader of the styles knows no
// focus, so an attribute of the same weight stands for it.
const styles = readFileSync("src/styles.css", "utf8");
const FOCUS = /:focus(-visible)?(?![\w-])/g;
function ring(css = styles): string | undefined {
  let at: FakeElement | null = focused() ?? null;
  let markup = "";
  for (let first = true; at !== null && at.localName !== "body"; first = false) {
    markup = `<${at.localName} class="${at.className}"${first ? ' data-focus=""' : ""}>${markup}</${at.localName}>`;
    at = at.parentNode as FakeElement | null;
  }
  const el = all(readMarkup(`<main class="main">${markup}</main>`)).find((e) => e.attrs.has("data-focus"));
  assert.ok(el !== undefined, "something has the focus");
  return readSheet(css.replace(FOCUS, "[data-focus]"), "src/styles.css").style(el).get("outline");
}

test("opened with the mouse after a key was used the menu has no ring, and an item with the focus by key has one", async () => {
  const RING = "2px solid var(--accent)";
  await withView(<Whole removal={undefined} />, async (view) => {
    await view.key("Tab");
    await view.send(view.button(MORE), "click", { detail: 1 });
    assert.ok(focused() !== undefined && focused() === view.role("menu"));
    assert.equal(ring(), "none", "the menu itself");
    const without = styles.replace(/\.more-menu:focus \{[^}]*\}/, "");
    assert.notEqual(without, styles);
    assert.equal(ring(without), RING, "without its rule it would have one");
    await view.key("ArrowDown");
    onItem(HIDE_TOOLS);
    assert.equal(ring(), RING, "an item reached from there");
    await view.key("Escape");
    assert.equal(ring(), RING, "the dots");
    await view.press(MORE);
    onItem(HIDE_TOOLS);
    assert.equal(ring(), RING, "an item of a menu opened by key");
  });
});

test("Escape held down closes the menu and does nothing more until it's pressed again", async () => {
  await withView(<Menu onRemove={noop} />, async (view) => {
    for (const letGo of [true, false]) {
      await view.press(MORE);
      assert.equal((await view.key("Escape")).defaultPrevented, true);
      closed(view, "Escape");
      for (let i = 0; i < 2; i++) {
        assert.equal((await view.key("Escape", { repeat: true })).defaultPrevented, true, "the key is still down");
      }
      assert.equal(view.escapes, 0, "the page goes home on none of them");
      if (letGo) {
        await view.send(view.button(MORE), "keyup", { key: "Escape" });
        assert.equal((await view.key("Escape", { repeat: true })).defaultPrevented, false, "nothing waits once it's let go of");
      }
      assert.equal((await view.key("Escape")).defaultPrevented, false, "the next press is the page's");
      assert.equal((await view.key("Escape", { repeat: true })).defaultPrevented, false);
      assert.equal(view.escapes, letGo ? 3 : 2);
      view.escapes = 0;
    }
  });
});

test("an Escape that ends the composing of a letter closes nothing", async () => {
  await withView(<Menu onRemove={noop} />, async (view) => {
    await view.press(MORE);
    assert.equal((await view.key("Escape", { isComposing: true })).defaultPrevented, false, "it's the keyboard's");
    assert.ok(view.role("menu") !== undefined, "the menu stays");
    assert.equal((await view.key("Escape")).defaultPrevented, true, "the next Escape is the menu's");
    closed(view, "Escape");
  });
});

test("Escape closes only the menu, and it and Tab give the focus back to the dots", async () => {
  await withView(<Menu onRemove={noop} />, async (view) => {
    for (const [key, init, taken] of [
      ["Escape", {}, true],
      ["Tab", {}, false],
      ["Tab", { shiftKey: true }, true],
    ] as const) {
      await view.press(MORE);
      const event = await view.key(key, init);
      closed(view, key);
      assert.ok(focused() === view.button(MORE), key);
      assert.equal(event.defaultPrevented, taken, `${key}: the page's own Escape and the browser's Tab`);
    }
    assert.equal(view.escapes, 0, "the page's own Escape came too late");
    assert.equal((await view.key("Escape")).defaultPrevented, false, "a closed menu takes no Escape");
  });
});

test("a press elsewhere closes the menu, and so does the focus going elsewhere", async () => {
  await withView(<Menu onRemove={noop} />, async (view) => {
    const box = view.find((e) => e.localName === "textarea") as FakeElement;
    await view.press(MORE);
    await view.send(view.button(HIDE_TOOLS), "pointerdown");
    assert.ok(view.role("menu"), "a press in it leaves it open");
    await view.send(box, "pointerdown");
    closed(view, "a press on the box");
    await view.press(MORE);
    await view.send(view.button(HIDE_TOOLS), "focusout", { relatedTarget: view.button(ASK_REMOVE) });
    await view.send(view.button(HIDE_TOOLS), "focusout", { relatedTarget: null });
    assert.ok(view.role("menu"), "nor does the window losing the focus close it");
    await view.send(view.button(HIDE_TOOLS), "focusout", { relatedTarget: box });
    closed(view, "the focus in the box");
  });
});

test("choosing an item closes the menu, gives the focus back and does it once", async () => {
  let done = 0;
  await withView(<Menu onTools={() => done++} onRemove={noop} />, async (view) => {
    await view.press(MORE);
    await view.press(HIDE_TOOLS);
    closed(view, "chosen");
    assert.equal(done, 1);
    assert.ok(focused() === view.button(MORE));
  });
});

test("a key held down presses once", async () => {
  await withView(<Menu onRemove={noop} />, async (view) => {
    for (const key of ["Enter", " "]) {
      assert.equal((await view.send(view.button(MORE), "keydown", { key })).defaultPrevented, false);
      assert.equal((await view.send(view.button(MORE), "keydown", { key, repeat: true })).defaultPrevented, true, "on the dots");
    }
    await view.press(MORE);
    assert.equal((await view.key("Enter", { repeat: true })).defaultPrevented, true, "on an item");
  });
});

test("while a removal is under way it can't be asked for again, and the keys pass it by", async () => {
  await withView(<Menu onRemove={noop} removing />, async (view) => {
    await view.press(MORE);
    assert.ok(view.button(ASK_REMOVE).hasAttribute("disabled"));
    for (const key of ["ArrowDown", "End", "ArrowUp"]) {
      await view.key(key);
      onItem(HIDE_TOOLS);
    }
    await view.key("Escape");
    await view.key("ArrowUp");
    onItem(HIDE_TOOLS);
  });
});

test("an item that comes takes no focus from the one that has it", async () => {
  await withView(<Menu tools={false} onRemove={noop} />, async (view) => {
    await view.press(MORE);
    onItem(ASK_REMOVE);
    await view.draw(<Menu onRemove={noop} />);
    onItem(ASK_REMOVE);
  });
});

test("an item that goes while it has the focus hands it to one that stays, and a menu left empty stays closed", async () => {
  await withView(<Menu onRemove={noop} />, async (view) => {
    await view.press(MORE);
    await view.key("End");
    await view.draw(<Menu />);
    onItem(HIDE_TOOLS);
    await view.draw(<Menu tools={false} />);
    assert.equal(view.has(MORE), false);
    await view.draw(<Menu />);
    closed(view, "it doesn't open by itself");
  });
});

test("the wait's lines changing leaves an open menu open and the focus in it", async () => {
  const removal = new Asked().removal();
  const wait = (line: string) => ({ line, items: [line] }) as unknown as SessionWait;
  await withView(<Whole removal={removal} wait={wait("one")} />, async (view) => {
    await view.press(MORE);
    await view.key("End");
    const at = focused();
    await view.draw(<Whole removal={removal} wait={wait("two")} />);
    assert.ok(view.root.textContent.includes("two"));
    assert.ok(view.role("menu"));
    assert.ok(at !== undefined && focused() === at);
  });
});

test("where the menu stood, a double click's second click reaches nothing for a moment", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  Reflect.set(FakeElement.prototype, "getBoundingClientRect", () => ({ top: 50, left: 300, width: 200, height: 74 }));
  try {
    await withView(<Whole removal={new Asked().removal()} />, async (view) => {
      await view.press(MORE);
      await view.press(ASK_REMOVE);
      const cover = view.covers()[0];
      assert.ok(cover);
      const under = view.all("under")[0];
      assert.ok(under?.hasAttribute("inert"), "the header is under the question");
      assert.ok(!view.root.contains(cover), "no part of the page that turns inert has the cover");
      const style = Reflect.get(cover, "style") as Record<string, string>;
      assert.deepEqual([style.top, style.left, style.width, style.height], ["50px", "300px", "200px", "74px"]);
      const { act } = await import("react");
      await act(async () => t.mock.timers.tick(699));
      assert.equal(view.covers().length, 1);
      await act(async () => t.mock.timers.tick(1));
      assert.equal(view.covers().length, 0);
    });
  } finally {
    Reflect.deleteProperty(FakeElement.prototype, "getBoundingClientRect");
  }
});
