// Covers src/screen.ts: which screen is drawn for the one that was asked for.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { openedSession, sameScreen, shownScreen, type Screen } from "../src/screen";

const SCREENS: Screen[] = [
  { name: "conversation", id: "a" },
  { name: "new-session" },
  { name: "waiting" },
  { name: "overview" },
  { name: "workspaces" },
];

test("with a workspace and a working setup, the screen asked for is the one shown", () => {
  for (const asked of SCREENS) {
    assert.deepEqual(shownScreen(asked, { choosing: false, withheld: false }), asked);
  }
});

test("while no session can start, the form gives way to Overview and nothing else changes", () => {
  for (const asked of SCREENS) {
    const want = asked.name === "new-session" ? { name: "overview" } : asked;
    assert.deepEqual(shownScreen(asked, { choosing: false, withheld: true }), want);
  }
});

test("with no workspace to show, every screen but the form gives way to the workspaces", () => {
  for (const asked of SCREENS) {
    const want = asked.name === "new-session" ? asked : { name: "workspaces" };
    assert.deepEqual(shownScreen(asked, { choosing: true, withheld: false }), want);
    assert.deepEqual(shownScreen(asked, { choosing: true, withheld: true }), { name: "workspaces" });
  }
});

test("two conversations are the same screen only for the same session, and only a conversation has one open", () => {
  for (const a of SCREENS) {
    for (const b of SCREENS) {
      assert.equal(sameScreen(a, b), a === b, `${a.name} and ${b.name}`);
    }
    assert.equal(openedSession(a), a.name === "conversation" ? "a" : null);
  }
  assert.ok(sameScreen({ name: "conversation", id: "a" }, { name: "conversation", id: "a" }));
  assert.ok(!sameScreen({ name: "conversation", id: "a" }, { name: "conversation", id: "b" }));
});
