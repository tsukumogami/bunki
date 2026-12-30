// The menu under the workspace's name: what it offers, what choosing does, and
// how it closes. workspacereads.test.tsx has it in the whole page.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import vm from "node:vm";
import { act } from "react";
import { readStylesheet } from "../scripts/css.mjs";
import { READING_WORKSPACES, TRY_AGAIN } from "../src/Chooser";
import { NOT_READ } from "../src/NewTask";
import type { Workspace, Workspaces } from "../src/types";
import { ALL_WORKSPACES, NEW_WINDOW, WorkspaceMenu } from "../src/WorkspaceMenu";
import type { FakeElement } from "./dom";
import { focused, withView, type View } from "./headerpage";

const HERON = "/work/heron";
const WREN = "/work/wren";

const row = (root: string, name = root.slice(root.lastIndexOf("/") + 1)): Workspace => ({ name, root, skills: true });
const listed = (...workspaces: Workspace[]): Workspaces => ({ schema: "bunki.workspaces/v1", state: workspaces.length === 0 ? "none" : "ready", workspaces, setup: [] });

const did: string[] = [];
const said = () => did.splice(0);

interface Given {
  workspaces?: Workspaces | null;
  notRead?: boolean;
  opensWindows?: boolean;
}

function menu({ workspaces = listed(row(HERON), row(WREN)), notRead = false, opensWindows = true }: Given = {}) {
  return (
    <WorkspaceMenu
      name="heron"
      root={HERON}
      workspaces={workspaces}
      notRead={notRead}
      onShown={onShown}
      onChoose={(root) => did.push(root)}
      onNewWindow={opensWindows ? () => did.push(NEW_WINDOW) : undefined}
      onAll={() => did.push(ALL_WORKSPACES)}
    />
  );
}

const onShown = (is: boolean) => void did.push(is ? "shown" : "closed");
const NAME = "heron, Workspaces";
const entries = (view: View): FakeElement[] => view.all("more-item");
const words = (view: View): string[] => entries(view).map((e) => e.textContent);
const entry = (view: View, at: number): FakeElement => {
  const found = entries(view)[at];
  assert.ok(found, `entry ${at}`);
  return found;
};

test("the menu has the workspaces with the window's own marked, a line, New window and All workspaces, in that order", async () => {
  said();
  await withView(menu(), async (view) => {
    assert.equal(view.role("menu"), undefined, "closed at first");
    await view.press(NAME);
    assert.deepEqual(said(), ["shown"]);
    assert.deepEqual(words(view), ["heron", "wren", NEW_WINDOW, ALL_WORKSPACES]);
    assert.deepEqual(
      entries(view).map((e) => [e.getAttribute("role"), e.getAttribute("aria-checked"), e.getAttribute("title")]),
      [
        ["menuitemradio", "true", HERON],
        ["menuitemradio", "false", WREN],
        ["menuitem", null, null],
        ["menuitem", null, null],
      ],
    );
    assert.equal(view.all("icon").length, 2, "the arrow by the name, and one mark");
    const box = view.role("menu");
    const parts = (box?.childNodes ?? []).map((n) => (n as FakeElement).getAttribute("role"));
    assert.deepEqual(parts, ["group", "separator", "menuitem", "menuitem"]);
  });
  await withView(menu({ opensWindows: false }), async (view) => {
    await view.press(NAME);
    assert.deepEqual(words(view), ["heron", "wren", ALL_WORKSPACES], "a page that can't open a window");
  });
});

test("an entry closes the menu, does its one thing and leaves the focus on the name", async () => {
  said();
  // The window shows heron already, so its entry only closes the menu.
  for (const [at, does] of [[], [WREN], [NEW_WINDOW], [ALL_WORKSPACES]].entries()) {
    await withView(menu(), async (view) => {
      await view.press(NAME);
      await view.send(entry(view, at), "click", { detail: 0 });
      assert.deepEqual(said().sort(), ["closed", ...does, "shown"].sort());
      assert.equal(view.role("menu"), undefined);
      assert.ok(focused() === view.button(NAME));
    });
    said();
  }
});

test("two workspaces with one name show their folders, and no other does", async () => {
  const twin = "/elsewhere/heron";
  await withView(menu({ workspaces: listed(row(HERON), row(WREN), row(twin)) }), async (view) => {
    await view.press(NAME);
    assert.deepEqual(words(view).slice(0, 3), [`heron ${HERON}`, "wren", `heron ${twin}`]);
    assert.deepEqual(entries(view).map((e) => e.getAttribute("aria-checked")).slice(0, 3), ["true", "false", "false"], "the own one by its folder");
  });
});

test("with no list the menu says so, and New window and All workspaces still work", async () => {
  const unread: Workspaces = { ...listed(), state: "unreadable", sentence: "niwa can't be run." };
  for (const [given, sentence] of [
    [{ workspaces: null }, READING_WORKSPACES],
    [{ workspaces: null, notRead: true }, `${NOT_READ} ${TRY_AGAIN}`],
    [{ workspaces: unread }, "niwa can't be run."],
  ] as [Given, string][]) {
    await withView(menu(given), async (view) => {
      said();
      await view.press(NAME);
      assert.equal(view.role("status")?.textContent, sentence);
      assert.deepEqual(words(view), [NEW_WINDOW, ALL_WORKSPACES]);
      await view.send(entry(view, 0), "click", { detail: 0 });
      assert.ok(said().includes(NEW_WINDOW), sentence);
      await view.press(NAME);
      await view.draw(menu());
      assert.equal(view.role("status"), undefined);
      assert.deepEqual(words(view), ["heron", "wren", NEW_WINDOW, ALL_WORKSPACES], "the open menu takes the list once it's read");
    });
  }
});

test("an arrow key opens the menu at the end it names, also while the button takes no click", async () => {
  for (const refused of [false, true]) {
    for (const [key, at] of [["ArrowDown", 0], ["ArrowUp", 3]] as const) {
      await withView(menu(), async (view) => {
        const name = view.button(NAME) as FakeElement;
        if (refused) {
          name.click = () => {};
        }
        await view.send(name, "keydown", { key });
        assert.ok(focused() === entry(view, at), `${key}${refused ? ", its click refused" : ""}`);
      });
    }
  }
});

test("the keys move over every entry, and Escape closes the menu alone", async () => {
  await withView(menu(), async (view) => {
    await view.press(NAME);
    for (const [key, at] of [
      ["ArrowDown", 1],
      ["ArrowDown", 2],
      ["ArrowDown", 3],
      ["ArrowDown", 0],
      ["ArrowUp", 3],
      ["Home", 0],
      ["End", 3],
    ] as const) {
      await view.key(key);
      assert.ok(focused() === entry(view, at), `${key} to ${at}`);
    }
    await view.key("Escape");
    assert.equal(view.role("menu"), undefined);
    assert.equal(view.escapes, 0, "the page goes home on none");
    assert.ok(focused() === view.button(NAME));
  });
});

test("the menu closes when the window loses the focus, and follows it only while it's open", async () => {
  const heard = new Set<() => void>();
  const before = [Reflect.get(window, "addEventListener"), Reflect.get(window, "removeEventListener")];
  Reflect.set(window, "addEventListener", (type: string, fn: () => void) => void (type === "blur" && heard.add(fn)));
  Reflect.set(window, "removeEventListener", (_: string, fn: () => void) => void heard.delete(fn));
  try {
    await withView(menu(), async (view) => {
      assert.equal(heard.size, 0);
      await view.press(NAME);
      assert.equal(heard.size, 1);
      await act(async () => heard.forEach((fn) => fn()));
      assert.equal(view.role("menu"), undefined);
      assert.equal(heard.size, 0);
      assert.ok(focused() === view.button(NAME), "where the focus is when the window has it again");
    });
  } finally {
    Reflect.set(window, "addEventListener", before[0]);
    Reflect.set(window, "removeEventListener", before[1]);
  }
});

test("a screen reader hears why the menu has no workspaces as it opens, and nothing more once it has them", async () => {
  await withView(menu({ workspaces: null, notRead: true }), async (view) => {
    await view.press(NAME);
    const id = view.role("status")?.getAttribute("id") ?? "";
    assert.notEqual(id, "");
    assert.equal(view.role("menu")?.getAttribute("aria-describedby"), id);
    await view.draw(menu());
    assert.equal(view.role("menu")?.getAttribute("aria-describedby"), null);
  });
});

// The name starts 120 pixels after the room macOS's window controls take.
test("the menu ends inside the window at every width, with and without room for the window's controls", () => {
  const rule = readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css").find((r) => r.type === "rule" && r.selectors.join() === ".workspace-menu" && r.media === null);
  const value = (property: string) => (rule?.type === "rule" ? rule.declarations.find((d) => d.property === property)?.value : undefined) ?? "";
  // pixels works a length out: sums, min(), max() and calc() of what it's given.
  const pixels = (text: string, width: number, inset: number): number => {
    const plain = text.replaceAll("var(--menu-room)", `(${value("--menu-room")})`).replaceAll("env(titlebar-area-x, 0px)", `${inset}`).replaceAll("100vw", `${width}`).replaceAll("calc(", "(").replaceAll("px", "");
    assert.match(plain, /^(?:min|max|[\d\s(),+-])+$/, text);
    return vm.runInNewContext(plain, { min: Math.min, max: Math.max }) as number;
  };
  for (const width of [240, 320, 480, 528, 600, 1200]) {
    for (const inset of [0, 68, 90]) {
      const start = 120 + inset + pixels(value("left"), width, inset);
      const widest = pixels(value("max-width"), width, inset);
      assert.ok(start >= 0 && start + widest <= width, `${width} wide, ${inset} for the controls: from ${start}, ${widest} wide`);
      assert.ok(widest >= 200, "it keeps its least width");
    }
  }
  assert.deepEqual([pixels(value("left"), 1200, 90), pixels(value("max-width"), 1200, 90)], [0, 340], "with room it hangs from the name's start");
});
