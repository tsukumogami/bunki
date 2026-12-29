// The question before a session is removed: its words, its keys, the one
// request a confirm sends, and what each answer leaves.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { act } from "react";
import { readStylesheet, type CssNode } from "../scripts/css.mjs";
import { ASK_REMOVE, MORE } from "../src/MoreMenu";
import { KEEP, REMOVE_SESSION, REMOVE_TEXT, REMOVE_TITLE, REMOVE_UNKNOWN, REMOVING } from "../src/RemoveQuestion";
import type { SessionWait } from "../src/waits";
import { FakeElement, FakeEvent } from "./dom";
import { Asked, focusCalls, focused, json, Whole, withView, type View } from "./headerpage";

const REFUSAL = {
  result: "refused",
  reason: "unpushed-work",
  sentence: "The session wasn't removed: it has work that isn't pushed.",
  detail: "repo bunki: 2 commits not pushed",
  declined: [],
};
const REMOVED = { result: "removed", declined: [] };

async function asked(core: Asked, body: (view: View) => Promise<void>): Promise<void> {
  await withView(<Whole removal={core.removal()} />, async (view) => {
    await view.press(MORE);
    await view.press(ASK_REMOVE);
    await body(view);
  });
}

function card(view: View): FakeElement | undefined {
  return view.role("alertdialog");
}

function onDots(view: View, why: string): void {
  assert.ok(focused() === view.button(MORE), why);
}

test("the question says what a removal does, names the session on a line of its own and puts Keep it first", async () => {
  assert.equal(
    REMOVE_TEXT,
    "It leaves the list and its folder is deleted. Its conversation can usually be brought back from a terminal until about 30 days after it was last used. Sessions it started stay, and nothing is removed if it has work that isn't pushed.",
  );
  const core = new Asked();
  await asked(core, async (view) => {
    const at = card(view);
    assert.ok(at);
    assert.equal(at.textContent, REMOVE_TITLE + "fix-report-0" + REMOVE_TEXT + KEEP + REMOVE_SESSION);
    assert.equal(view.all("remove-name")[0]?.textContent, "fix-report-0");
    assert.equal(at.getAttribute("aria-modal"), "true");
    assert.equal(view.find((e) => e.getAttribute("id") === at.getAttribute("aria-labelledby"))?.textContent, REMOVE_TITLE);
    assert.ok(focused() === view.button(KEEP), "Keep it has the focus");
    assert.ok(view.role("menu") === undefined, "the menu has closed");
    assert.equal(core.requests.length, 0, "asking sends nothing");
  });
});

test("Keep it and Escape send nothing and give the focus back to the dots", async () => {
  const core = new Asked();
  for (const way of ["press", "Escape"]) {
    await asked(core, async (view) => {
      if (way === "press") {
        await view.press(KEEP);
      } else {
        assert.ok((await view.key("Escape")).defaultPrevented, "the page's own Escape doesn't get it");
        assert.ok((await view.key("Escape", { repeat: true })).defaultPrevented, "nor while the key stays down");
        assert.equal(view.escapes, 0, "the page goes home on neither");
      }
      assert.ok(card(view) === undefined, way);
      onDots(view, way);
      assert.deepEqual(core.requests, []);
      assert.deepEqual(core.events, []);
    });
  }
});

test("Tab and Shift+Tab stay between the two buttons, from the card itself too", async () => {
  await asked(new Asked(), async (view) => {
    for (const shiftKey of [false, true]) {
      for (const label of [REMOVE_SESSION, KEEP]) {
        assert.ok((await view.key("Tab", { shiftKey })).defaultPrevented);
        assert.ok(focused() === view.button(label), label);
      }
    }
    await view.send(card(view) as FakeElement, "keydown", { key: "Tab" });
    assert.ok(focused() === view.button(KEEP));
    await view.send(card(view) as FakeElement, "keydown", { key: "Tab", shiftKey: true });
    assert.ok(focused() === view.button(REMOVE_SESSION));
  });
});

test("a key held down on the menu's item doesn't answer the card it opened", async () => {
  await asked(new Asked(), async (view) => {
    for (const key of ["Enter", " "]) {
      assert.ok((await view.key(key, { repeat: true })).defaultPrevented, key);
      assert.ok(!(await view.key(key)).defaultPrevented, `${key}: a press of its own`);
    }
  });
});

test("a press beside the card takes no focus from it, and one on it is left alone", async () => {
  await asked(new Asked(), async (view) => {
    assert.ok((await view.send(view.all("remove-room")[0] as FakeElement, "mousedown")).defaultPrevented);
    assert.ok(!(await view.send(view.all("remove-text")[0] as FakeElement, "mousedown")).defaultPrevented);
    assert.ok(card(view), "it stays open");
  });
});

test("one confirm sends one request, and while niwa removes the card says so and holds the focus", async () => {
  const core = new Asked();
  await asked(core, async (view) => {
    const remove = view.button(REMOVE_SESSION);
    assert.ok(remove.hasClass("remove-danger"));
    await act(async () => {
      remove.dispatchEvent(new FakeEvent("click"));
      remove.dispatchEvent(new FakeEvent("click"));
    });
    assert.deepEqual(core.requests, [{ path: "/api/tasks/a%2Fb/remove", body: "{}" }]);
    const at = card(view);
    assert.ok(at);
    assert.equal(at.textContent, REMOVING + "fix-report-0");
    assert.equal(at.getAttribute("aria-busy"), "true");
    assert.ok(focused() === at, "the focus is on the card");
    assert.equal(at.getAttribute("tabindex"), "-1", "which a browser gives it only with this");
    assert.ok((await view.key("Tab")).defaultPrevented);
    assert.ok(focused() === at, "and Tab leaves it there");
    assert.ok((await view.key("Escape")).defaultPrevented, "the page's own Escape doesn't get it");
    assert.ok((await view.key("Escape", { repeat: true })).defaultPrevented, "nor while the key stays down");
    assert.equal(view.escapes, 0, "the page goes home on neither");
    assert.ok(card(view) === at, "and the card stays");
    await view.press(MORE);
    assert.ok(view.button(ASK_REMOVE).hasAttribute("disabled"));
    await core.answer(json(REFUSAL));
  });
});

test("a refusal shows bunki's sentence and niwa's detail, and the removal is offered again", async () => {
  const core = new Asked();
  await asked(core, async (view) => {
    await view.press(REMOVE_SESSION);
    await core.answer(json(REFUSAL));
    assert.ok(card(view) === undefined);
    const notice = view.all("remove-notice")[0];
    assert.ok(notice?.hasClass("refused") && notice.getAttribute("role") === "alert");
    assert.equal(notice.textContent, REFUSAL.sentence + REFUSAL.detail);
    assert.deepEqual(core.events, []);
    onDots(view, "after the answer");
    await view.press(MORE);
    await view.press(ASK_REMOVE);
    assert.ok(card(view));
    assert.equal(view.all("remove-notice").length, 0, "the old answer goes with the new question");
    await view.press(REMOVE_SESSION);
    assert.equal(core.requests.length, 2);
    await core.answer(json(REFUSAL));
  });
});

test("an answer that can't be read says so and reads the list", async () => {
  for (const answer of [json({ result: "unreadable" }), json({}, 500), new Response("<html>"), new Error("network"), json({ reason: "origin-refused" }, 403)]) {
    const core = new Asked();
    await asked(core, async (view) => {
      await view.press(REMOVE_SESSION);
      await core.answer(answer);
      assert.equal(view.all("remove-notice")[0]?.textContent, REMOVE_UNKNOWN);
      assert.deepEqual(core.events, ["read"]);
      assert.ok(card(view) === undefined);
    });
  }
});

test("a removed session and a refused credential go to the latest props", async () => {
  for (const [answer, event] of [
    [json(REMOVED), "removed-later"],
    [json({ reason: "credential-refused" }, 403), "credential-later"],
  ] as const) {
    const core = new Asked();
    await asked(core, async (view) => {
      await view.press(REMOVE_SESSION);
      await view.draw(<Whole removal={core.removal("-later")} />);
      await core.answer(answer);
      assert.deepEqual(core.events, [event]);
    });
  }
});

test("a removal that answers after the conversation has gone only reads the list", async () => {
  const core = new Asked();
  await asked(core, async (view) => {
    await view.press(REMOVE_SESSION);
    await view.draw(<p>another session</p>);
    await core.answer(json(REMOVED));
    assert.deepEqual(core.events, ["read"]);
  });
});

test("the question goes when the removal is no longer offered and doesn't come back by itself", async () => {
  const core = new Asked();
  await asked(core, async (view) => {
    await view.draw(<Whole />);
    assert.ok(card(view) === undefined);
    onDots(view, "the menu still has its other item");
    await view.draw(<Whole removal={core.removal()} />);
    assert.ok(card(view) === undefined);
  });
});

test("the wait's lines changing leaves the question open and its focus alone", async () => {
  const removal = new Asked().removal();
  await withView(<Whole removal={removal} />, async (view) => {
    await view.press(MORE);
    await view.press(ASK_REMOVE);
    await view.key("Tab");
    const at = focused();
    await view.draw(<Whole removal={removal} wait={{ line: "It waits.", items: ["one"] } as unknown as SessionWait} />);
    assert.ok(view.root.textContent.includes("It waits."));
    assert.ok(card(view));
    assert.ok(at !== undefined && focused() === at);
  });
});

test("an answer takes no focus from where the person has gone meanwhile", async () => {
  const core = new Asked();
  await asked(core, async (view) => {
    await view.press(REMOVE_SESSION);
    const box = view.find((e) => e.localName === "textarea") as FakeElement;
    box.focus();
    await core.answer(json(REFUSAL));
    assert.ok(focused() === box);
  });
});

test("the focus moves without the browser's own scroll", async () => {
  focusCalls.length = 0;
  await asked(new Asked(), async (view) => {
    await view.press(KEEP);
    const moves = focusCalls.filter(([text]) => text === KEEP);
    assert.deepEqual(moves, [[KEEP, { preventScroll: true }]]);
    assert.deepEqual(focusCalls.at(-1)?.[1], { preventScroll: true });
  });
});

test("where the card stood nothing takes a click for a moment, and what takes the conversation away waits for that", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  Reflect.set(FakeElement.prototype, "getBoundingClientRect", () => ({ top: 10, left: 20, width: 420, height: 200 }));
  try {
    await asked(new Asked(), async (view) => {
      await act(async () => t.mock.timers.tick(700));
      await view.press(KEEP);
      assert.equal(view.covers().length, 1, "Keep it");
      await act(async () => t.mock.timers.tick(700));
      assert.equal(view.covers().length, 0);
    });
    for (const [answer, event] of [
      [json(REMOVED), "removed"],
      [json({ reason: "credential-refused" }, 403), "credential"],
    ] as const) {
      const core = new Asked();
      await asked(core, async (view) => {
        await act(async () => t.mock.timers.tick(700));
        await view.press(REMOVE_SESSION);
        assert.equal(view.covers().length, 1, "Remove session");
        await core.answer(answer);
        assert.deepEqual(core.events, [], "not while the second click may come");
        await act(async () => t.mock.timers.tick(700));
        assert.deepEqual(core.events, [event]);
      });
    }
  } finally {
    Reflect.deleteProperty(FakeElement.prototype, "getBoundingClientRect");
  }
});

test("the dimming follows the main area's corners, a tall card scrolls, and the button's words are the danger fill's", () => {
  type StyleRule = Extract<CssNode, { type: "rule" }>;
  const rules = readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css").filter((n): n is StyleRule => n.type === "rule");
  const of = (selector: string, property: string) =>
    rules.filter((r) => r.media === null && r.selectors.includes(selector)).flatMap((r) => r.declarations).filter((d) => d.property === property).at(-1)?.value;
  for (const selector of [".remove-over", ".remove-dim", ".remove-room"]) {
    assert.deepEqual([of(selector, "position"), of(selector, "inset"), of(selector, "border-radius")], ["absolute", "0", "inherit"], selector);
  }
  assert.equal(of(".remove-room", "overflow-y"), "auto");
  assert.equal(of(".remove-card", "margin"), "auto", "centred by its margin, so nothing of a tall card is out of reach");
  assert.equal(of(".remove-card", "max-width"), "420px");
  assert.equal(of(".remove-name", "overflow-wrap"), "anywhere");
  assert.equal(of(".remove-acts .remove-danger", "color"), "var(--on-danger)");
  assert.equal(of(".remove-acts .remove-danger", "border-color"), "transparent", "its edge turns with the fill");
  assert.equal(of(".remove-acts button:focus", "outline"), of(":focus-visible", "outline"));
  assert.equal(of(".press-cover", "position"), "fixed");
  assert.ok(Number(of(".press-cover", "z-index")) > Number(of(".remove-over", "z-index")), "over the card");
  assert.equal(of(".remove-card", "box-sizing"), "border-box", "its padding is within the 420px");
  assert.ok(Number(of(".remove-dim", "opacity")) > 0.3, "the dimming is seen");
  assert.equal(of(".press-place", "position"), "absolute", "the header's row leaves no gap for it");
});
