// Finding the three dots in the conversation's header and what their menu offers.
import { strict as assert } from "node:assert";
import { MORE } from "../src/MoreMenu";
import { elements, type FakeElement } from "./dom";

export function dots(root: FakeElement): FakeElement | undefined {
  return elements(root).find((e) => e.localName === "button" && e.getAttribute("aria-label") === MORE);
}

export function menuItem(root: FakeElement, label: string): FakeElement | undefined {
  return elements(root).find((e) => e.getAttribute("role") === "menuitem" && e.textContent === label);
}

// chooseIn opens the menu with click, presses one of its items with it and
// gives back the dots.
export async function chooseIn(root: FakeElement, label: string, click: (el: FakeElement) => Promise<void>): Promise<FakeElement> {
  const opener = dots(root);
  assert.ok(opener, "the header has its three dots");
  await click(opener);
  const item = menuItem(root, label);
  assert.ok(item, `the menu has ${label}`);
  await click(item);
  return opener;
}
