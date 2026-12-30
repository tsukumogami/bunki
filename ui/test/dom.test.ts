// What the fake DOM does with the focus as an element leaves its place, held to
// what Chrome 159 does with the same steps.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { type FakeElement, type FakeEvent, installDom } from "./dom";

const { document } = installDom();

// Each way takes el, the second child of its parent, out of its place.
const ways: Record<string, (el: FakeElement) => void> = {
  "removed from its parent": (el) => void el.parentNode?.removeChild(el),
  "removed by itself": (el) => el.remove(),
  "its parent emptied": (el) => {
    if (el.parentNode !== null) {
      el.parentNode.textContent = "";
    }
  },
  "its parent given words instead": (el) => {
    if (el.parentNode !== null) {
      el.parentNode.textContent = "words";
    }
  },
  "moved within its parent": (el) => void el.parentNode?.insertBefore(el, el.parentNode.firstChild),
  "moved to another parent": (el) => void document.body.appendChild(el),
};

// place puts an element with a sibling before it on the page, or in a tree of its
// own, and gives the focus to it or to a button inside it.
function place(inside: boolean, onPage = true) {
  document.body.textContent = "";
  const box = document.createElement("div");
  const first = box.appendChild(document.createElement("i"));
  const el = box.appendChild(document.createElement(inside ? "section" : "button"));
  const button = inside ? el.appendChild(document.createElement("button")) : el;
  if (onPage) {
    document.body.appendChild(box);
  }
  document.activeElement = button;
  return { box, first, el, button };
}

for (const inside of [false, true]) {
  for (const [name, leave] of Object.entries(ways)) {
    test(`the body gets the focus from an element that ${inside ? "holds" : "has"} it: ${name}`, () => {
      const { box, el, button } = place(inside);
      const heard: string[] = [];
      const listen = (where: string) => (event: FakeEvent) => {
        assert.ok(event.target === button, "it's about the element that had the focus");
        assert.ok(document.activeElement === document.body, "the body has the focus already");
        assert.ok(box.contains(button), "the element is still in its place");
        heard.push(`${event.type} ${where}`);
      };
      for (const type of ["blur", "focusout"]) {
        box.addEventListener(type, listen("down"), true);
        button.addEventListener(type, listen("at it"));
        box.addEventListener(type, listen("up"));
      }
      leave(el);
      assert.ok(document.activeElement === document.body, "the focus stayed on it");
      assert.deepEqual(heard, ["blur down", "blur at it", "focusout down", "focusout at it", "focusout up"]);
    });
  }
}

test("the focus stays where it is when something else goes, and nothing hears of it", () => {
  const { box, first, button } = place(true);
  let heard = 0;
  box.addEventListener("focusout", () => heard++);
  first.remove();
  assert.ok(document.activeElement === button, "the focus moved");
  assert.equal(heard, 0);
});

test("a page that a test keeps outside the document loses the focus the same way", () => {
  const { el } = place(false, false);
  el.remove();
  assert.ok(document.activeElement === document.body, "the focus stayed on it");
});
