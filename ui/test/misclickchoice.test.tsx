// The keys and clicks on a question's choices and on its own answer.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act } from "react";
import { FakeElement, FakeEvent } from "./dom";
import { ACROSS, asked, AT_ONCE, card, FakeCore, LATER, Page, PERMISSION, task } from "./misclick";

// sent presses Enter on Send answer and gives the choices that were sent.
async function sent(page: Page, core: FakeCore): Promise<number[]> {
  await page.enter(page.button("Send answer"));
  const answer = core.answers.find((a) => a.startsWith("q1 "));
  assert.ok(answer !== undefined, "the answer is sent");
  return (JSON.parse(answer.slice(3)) as { picks: { options: number[] }[] }).picks[0]?.options ?? [];
}

test("a tap just too early on a question's Dismiss, with an arrow key on a choice let go before its click comes, answers nothing", async (t) => {
  await asked(t, async (page, core, radios) => {
    page.now += LATER;
    const choice = await page.move("ArrowDown", radios[0] as FakeElement, radios[1] as FakeElement, 40);
    page.now += 600;
    // An arrow key doesn't wait for the scroll the last one made; a tap does.
    await page.keydown(choice, "ArrowUp");
    page.now += 50;
    const dismiss = page.button("Dismiss");
    await page.send(dismiss, ["pointerdown"], { pointerId: 5 });
    page.now += 90;
    await page.send(dismiss, ["pointerup"], { pointerId: 5 });
    page.now += 5;
    await page.send(choice, ["keyup"], { key: "ArrowUp" });
    page.now += 5;
    await page.send(dismiss, ["click"], { pointerId: 5 });
    assert.deepEqual(core.answers, []);
  });
});

test("Enter pressed too early on a question's choice, where it clicks nothing, doesn't cost the next arrow key its choice", async (t) => {
  await asked(t, async (page, _core, radios) => {
    page.now += 650;
    await page.send(radios[0] as FakeElement, ["keydown", "keyup"], { key: "Enter" });
    page.now += LATER;
    await page.keydown(radios[0] as FakeElement, "ArrowDown");
    const click = new FakeEvent("click", { timeStamp: page.now, key: "ArrowDown" });
    await act(async () => {
      (radios[1] as FakeElement).dispatchEvent(click);
    });
    assert.equal(click.defaultPrevented, false);
  });
});

// A click on a choice's label makes the browser send a second one, to the radio
// in it. Chrome gives that one the number of the pointer that clicked the label;
// another browser may say no pointer made it.
const moves = async (page: Page) => {
  const was = page.layout.rect(page.button("Dismiss")).top;
  await page.shifted(40);
  assert.notEqual(page.layout.rect(page.button("Dismiss")).top, was, "the question moved");
};
for (const [before, does] of [
  ["an arrow key pressed too early", async (page, radio) => {
    page.now += 650;
    await page.send(radio, ["keydown", "keyup"], { key: "ArrowDown" });
  }],
  ["an arrow key held down until it repeated", async (page, radio) => {
    page.now += LATER;
    await page.send(radio, ["keydown"], { key: "ArrowDown", repeat: true });
    await page.send(radio, ["keyup"], { key: "ArrowDown" });
  }],
  ["a space typed too early in the question's own answer", async (page, _radio, field) => {
    page.now += 650;
    await page.send(field, ["keydown", "keyup"], { key: " " });
  }],
  ["a space held down in the question's own answer until it repeated", async (page, _radio, field) => {
    page.now += LATER;
    await page.send(field, ["keydown"], { key: " ", repeat: true });
    await page.send(field, ["keyup"], { key: " " });
  }],
  ["Enter held down in the question's own answer as the question moved", async (page, _radio, field) => {
    page.now += LATER;
    await page.keydown(field, "Enter");
    await moves(page);
    await page.send(field, ["keyup"], { key: "Enter" });
  }],
  ["Enter held down as the question moved, whose release the page never heard", async (page, _radio, field) => {
    page.now += LATER;
    await page.keydown(field, "Enter");
    await moves(page);
  }],
  ["Enter held down on Dismiss as the question moved, whose release the page never heard", async (page) => {
    page.now += LATER;
    await page.keydown(page.button("Dismiss"), "Enter");
    await moves(page);
  }],
  ["a finger down as the question moved, whose release the page never heard", async (page, radio) => {
    page.now += LATER;
    await page.send(radio.parentNode as FakeElement, ["pointerdown"], { pointerId: 5 });
    await moves(page);
  }],
] as [string, (page: Page, radio: FakeElement, field: FakeElement) => Promise<void>][]) {
  for (const [second, pointerId] of [["the pointer's number", 1], ["a number that says no pointer made it", -1]] as const) {
    test(`a click on a choice's label, after ${before}: the click it makes on the choice, with ${second}, chooses it`, async (t) => {
      await asked(t, async (page, _core, radios) => {
        const field = page.all((e) => e.localName === "textarea" && e.getAttribute("id") !== "message-text", "own answer");
        await does(page, radios[0] as FakeElement, field);
        page.now += LATER;
        const radio = radios[1] as FakeElement;
        await page.send(radio.parentNode as FakeElement, ["pointerdown", "pointerup"], { pointerId: 1 });
        for (const [on, id] of [[radio.parentNode as FakeElement, 1], [radio, pointerId]] as const) {
          const click = new FakeEvent("click", { timeStamp: page.now, pointerId: id });
          await act(async () => {
            on.dispatchEvent(click);
          });
          assert.equal(click.defaultPrevented, false, `the click on the ${on.localName}`);
        }
      });
    });
  }
}

// The page's own click() says no pointer made it. It comes after a key that was
// pressed too early and made no click, and another press once the card had
// settled, if there was one.
for (const [before, does] of [
  ["a space in the question's own answer", async (page, _radio, field) => {
    await page.send(field, ["keydown", "keyup"], { key: " " });
  }],
  ["Enter in the question's own answer, let go of once a letter was typed", async (page, _radio, field) => {
    await page.keydown(field, "Enter");
    page.now += LATER;
    await page.send(field, ["keydown", "keyup"], { key: "b" });
    await page.send(field, ["keyup"], { key: "Enter" });
  }],
  ["a space in the question's own answer, let go of once a letter was typed", async (page, _radio, field) => {
    await page.keydown(field, " ");
    page.now += LATER;
    await page.keydown(field, "b");
    await page.send(field, ["keyup"], { key: " " });
    await page.send(field, ["keyup"], { key: "b" });
  }],
  ["an arrow key on a choice, and Tab", async (page, radio) => {
    await page.send(radio, ["keydown", "keyup"], { key: "ArrowDown" });
    page.now += LATER;
    await page.send(radio, ["keydown", "keyup"], { key: "Tab" });
  }],
  ["a space on Dismiss, let go of elsewhere, and a letter", async (page, radio) => {
    await page.keydown(page.button("Dismiss"), " ");
    page.now += LATER;
    await page.send(radio, ["keyup"], { key: " " });
    await page.send(radio, ["keydown", "keyup"], { key: "b" });
  }],
  ["a space on Dismiss, still down, and a letter", async (page, radio) => {
    await page.keydown(page.button("Dismiss"), " ");
    page.now += LATER;
    await page.keydown(radio, "b");
  }],
] as [string, (page: Page, radio: FakeElement, field: FakeElement) => Promise<void>][]) {
  test(`a click made by the page's script on a question's Dismiss, after ${before}, answers`, async (t) => {
    await asked(t, async (page, core, radios) => {
      const field = page.all((e) => e.localName === "textarea" && e.getAttribute("id") !== "message-text", "own answer");
      page.now += 650;
      await does(page, radios[0] as FakeElement, field);
      page.now += LATER;
      await page.send(page.button("Dismiss"), ["click"], { pointerId: -1 });
      assert.equal(core.answers.length, 1);
    });
  });
}

test("a click that doesn't say what made it, by a mouse after an arrow key pressed too early on a question's choice, answers", async (t) => {
  await asked(t, async (page, core, radios) => {
    page.now += 650;
    await page.send(radios[0] as FakeElement, ["keydown", "keyup"], { key: "ArrowDown" });
    page.now += LATER;
    await page.clickAt(page.middle(page.button("Dismiss"), ACROSS.Deny));
    assert.equal(core.answers.length, 1);
  });
});

test("an arrow key on a question's choice, with Enter pressed too early on Dismiss and still down, chooses the next one", async (t) => {
  await asked(t, async (page, _core, radios) => {
    page.now += 650;
    await page.keydown(page.button("Dismiss"), "Enter");
    page.now += LATER;
    await page.keydown(radios[0] as FakeElement, "ArrowDown");
    const click = new FakeEvent("click", { timeStamp: page.now, pointerId: -1 });
    await act(async () => {
      (radios[1] as FakeElement).dispatchEvent(click);
    });
    assert.equal(click.defaultPrevented, false);
  });
});

test("a mouse pressed in a question's own answer, with Enter pressed too early on Dismiss and still down, may put the focus there", async (t) => {
  await asked(t, async (page) => {
    const field = page.all((e) => e.localName === "textarea" && e.getAttribute("id") !== "message-text", "own answer");
    page.now += 650;
    await page.keydown(page.button("Dismiss"), "Enter");
    page.now += LATER;
    await page.send(field, ["pointerdown"], { pointerId: 1 });
    const down = new FakeEvent("mousedown", { timeStamp: page.now });
    await act(async () => {
      field.dispatchEvent(down);
    });
    assert.equal(down.defaultPrevented, false);
  });
});

test("a space pressed too early on a question's Dismiss, let go after a mouse pressed elsewhere on the question, answers nothing", async (t) => {
  await asked(t, async (page, core, radios) => {
    page.now += 650;
    const dismiss = page.button("Dismiss");
    await page.keydown(dismiss, " ");
    page.now += LATER;
    await page.send(radios[0] as FakeElement, ["pointerdown", "pointerup"], {});
    await page.send(dismiss, ["keyup", "click"], { key: " " });
    assert.deepEqual(core.answers, []);
  });
});

test("a space pressed too early on a question's choice doesn't choose it as it's let go of", async (t) => {
  await asked(t, async (page, core, radios) => {
    page.now += 650;
    const choice = radios[2] as FakeElement;
    await page.keydown(choice, " ");
    page.now += LATER;
    await page.send(choice, ["keyup"], { key: " " });
    const click = new FakeEvent("click", { timeStamp: page.now, key: " " });
    await act(async () => {
      choice.dispatchEvent(click);
    });
    assert.ok(click.defaultPrevented);
    assert.deepEqual(core.answers, []);
  });
});

// With Option down on a Mac, the space bar types a space that doesn't break.
for (const { how, down, up } of [
  { how: "with Option down", down: "\u00a0", up: "\u00a0" },
  { how: "with Option pressed after it", down: " ", up: "\u00a0" },
  { how: "with Option let go of before it", down: "\u00a0", up: " " },
]) {
  test(`a space pressed too early on a question's Dismiss, ${how}, answers nothing, and the next one does`, async (t) => {
    await asked(t, async (page, core) => {
      page.now += 650;
      const dismiss = page.button("Dismiss");
      await page.send(dismiss, ["keydown"], { key: down, code: "Space" });
      page.now += LATER;
      await page.send(dismiss, ["keyup", "click"], { key: up, code: "Space" });
      assert.deepEqual(core.answers, []);
      await page.send(dismiss, ["keydown", "keyup", "click"], { key: "\u00a0", code: "Space" });
      assert.equal(core.answers.length, 1);
    });
  });
}

test("arrow keys that scroll the page keep choosing what they move to, however soon the next one comes", async (t) => {
  await asked(t, async (page, core, radios) => {
    page.now += LATER;
    let at = radios[0] as FakeElement;
    for (const next of radios.slice(1)) {
      at = await page.move("ArrowDown", at, next, 40);
      page.now += 300;
    }
    assert.ok(at === radios[3], "three presses move the focus three times");
    page.now += LATER;
    assert.deepEqual(await sent(page, core), [3], "what's sent is the choice that has the focus");
  });
});

for (const [what, happens] of [
  ["the question has just come", async () => {}],
  [
    "a card above has just moved the question",
    async (page: Page, core: FakeCore) => {
      core.tasks = [task("asks", 9, PERMISSION), task("other", 1, PERMISSION)];
      core.cards.set("other", card("r1", 3));
      await page.refresh();
    },
  ],
  ["a scroll that no key in the question made has just moved it", (page: Page) => page.shifted(40)],
  [
    "a card above has just moved the question, while the last arrow key's scroll was still fresh",
    async (page: Page, core: FakeCore, radios: FakeElement[]) => {
      await page.move("ArrowDown", radios[0] as FakeElement, radios[1] as FakeElement, 40);
      core.tasks = [task("asks", 9, PERMISSION), task("other", 1, PERMISSION)];
      core.cards.set("other", card("r1", 3));
      await page.refresh(100);
    },
  ],
] as [string, (page: Page, core: FakeCore, radios: FakeElement[]) => Promise<void>][]) {
  test(`an arrow key pressed as ${what} moves neither the focus nor the choice`, async (t) => {
    await asked(t, async (page, core, radios) => {
      const [, second, third] = radios as [FakeElement, FakeElement, FakeElement, FakeElement];
      const arrives = what === "the question has just come";
      if (!arrives) {
        page.now += LATER;
        await page.move("ArrowDown", radios[0] as FakeElement, second, 0);
        page.now += LATER;
      }
      await happens(page, core, radios);
      for (const later of [AT_ONCE, 600]) {
        page.now += later;
        assert.ok((await page.move("ArrowDown", second, third, 40)) === second, `the focus stays, ${later} milliseconds on`);
      }
      if (!arrives) {
        page.now += LATER;
        assert.deepEqual(await sent(page, core), [1], "the choice stays");
        return;
      }
      page.now += LATER;
      assert.ok((await page.move("ArrowDown", second, third, 40)) === third, "a later press moves it");
      page.now += LATER;
      assert.deepEqual(await sent(page, core), [2]);
    });
  });
}

test("an arrow key held down moves the focus and the choice once, together", async (t) => {
  await asked(t, async (page, core, radios) => {
    page.now += LATER;
    let at = await page.move("ArrowDown", radios[0] as FakeElement, radios[1] as FakeElement, 0);
    for (const next of radios.slice(2)) {
      page.now += 40;
      at = await page.move("ArrowDown", at, next, 0, true);
    }
    assert.ok(at === radios[1], "the focus");
    page.now += LATER;
    assert.deepEqual(await sent(page, core), [1], "the choice");
  });
});

test("a click on a choice of a question that has just come is cancelled, so the browser doesn't choose it either", async (t) => {
  await asked(t, async (page, _core, radios) => {
    const event = new FakeEvent("click", { timeStamp: page.now });
    await act(async () => {
      (radios[1]?.parentNode as FakeElement).dispatchEvent(event);
    });
    assert.ok(event.defaultPrevented);
  });
});

test("an arrow key in the question's own answer still moves the caret as the question has just come", async (t) => {
  await asked(t, async (page) => {
    const field = page.all((e) => e.localName === "textarea" && e.getAttribute("id") !== "message-text", "own answer");
    const event = new FakeEvent("keydown", { timeStamp: page.now, key: "ArrowLeft" });
    await act(async () => {
      field.dispatchEvent(event);
    });
    assert.equal(event.defaultPrevented, false);
  });
});

test("a click with no press of its own, soon after an arrow key's scroll, waits for the question to settle", async (t) => {
  await asked(t, async (page, core, radios) => {
    page.now += LATER;
    await page.move("ArrowDown", radios[0] as FakeElement, radios[1] as FakeElement, 40);
    page.now += 300;
    await page.press(page.button("Dismiss"));
    assert.deepEqual(core.answers, [], "300 milliseconds after the scroll");
    page.now += LATER;
    await page.press(page.button("Dismiss"));
    assert.equal(core.answers.length, 1);
  });
});

test("a click after an arrow key's scroll still waits for the question to settle", async (t) => {
  await asked(t, async (page, core, radios) => {
    page.now += LATER;
    await page.move("ArrowDown", radios[0] as FakeElement, radios[1] as FakeElement, 40);
    page.now += 300;
    const at = page.middle(page.button("Dismiss"), ACROSS.Deny);
    await page.clickAt(at);
    assert.deepEqual(core.answers, [], "300 milliseconds after the scroll");
    page.now += LATER;
    await page.clickAt(at);
    assert.equal(core.answers.length, 1);
  });
});

for (const key of ["Enter", " "] as const) {
  test(`${key === " " ? "Space" : key} on Send answer soon after an arrow key's scroll does nothing, and a later Enter sends`, async (t) => {
    await asked(t, async (page, core, radios) => {
      page.now += LATER;
      await page.move("ArrowDown", radios[0] as FakeElement, radios[1] as FakeElement, 40);
      page.now += 300;
      await page.strike(key, page.button("Send answer"));
      assert.deepEqual(core.answers, [], "300 milliseconds after the scroll");
      page.now += LATER;
      assert.deepEqual(await sent(page, core), [1]);
    });
  });
}

for (const [when, wait] of [
  ["a settled question", LATER],
  ["a question that has just come", 400],
] as const) {
  test(`a click or a key press soon after Tab scrolled ${when} does nothing, though the wheel turned just before the Tab`, async (t) => {
    for (const press of ["click", "Enter", " "] as const) {
      await asked(t, async (page, core) => {
        page.now += wait;
        await page.scrollTo(20);
        page.now += 100;
        const to = page.button("Dismiss");
        await page.move("Tab", page.button("Send answer"), to, 40);
        const answer = () => (press === "click" ? page.clickAt(page.middle(to, ACROSS.Deny)) : page.strike(press, to));
        page.now += 300;
        await answer();
        assert.deepEqual(core.answers, [], `${press}, 300 milliseconds after the scroll`);
        page.now += LATER;
        await answer();
        assert.equal(core.answers.length, 1, `${press}, later`);
      });
    }
  });
}
