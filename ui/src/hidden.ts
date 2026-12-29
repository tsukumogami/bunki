// inHidden says whether an element is inside a subtree the hidden attribute
// takes off the page, as the new-session form is while it's closed. A
// browser keeps such an element as the focused one until it next draws, and
// then drops focus to the body.
export function inHidden(element: Element): boolean {
  for (let n: Node | null = element; n !== null; n = n.parentNode) {
    if ((n as Partial<Element>).hasAttribute?.("hidden") === true) {
      return true;
    }
  }
  return false;
}
