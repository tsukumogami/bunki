// The two keys that work from anywhere in the window: K for the search field
// and B for the list, with Control, or with Command on a Mac.

const onMac = () => typeof navigator !== "undefined" && /^Mac/.test(navigator.platform ?? "");

// modifier is the key held down with another one, as a hover text says it, which
// a screen reader reads too.
export const modifier = () => (onMac() ? "Command" : "Control");

// keyName is a letter's key, said the same way.
export const keyName = (letter: string) => `${modifier()}+${letter}`;

const TEXT_FIELDS = new Set(["input", "textarea"]);

// letterOf is the letter a key stands for. On a keyboard that types no Latin
// letters it goes by the key's place.
function letterOf({ key, code }: KeyboardEvent): string {
  return /^[a-z]$/i.test(key) ? key.toUpperCase() : /^[ -~]*$/.test(key) ? "" : code.replace(/^Key/, "");
}

// inPrompt says whether an element is in a prompt that has to be answered first.
function inPrompt(target: EventTarget | null): boolean {
  for (let n = target as Node | null; n !== null && n !== undefined; n = n.parentNode) {
    if ((n as Partial<Element>).getAttribute?.("aria-modal") === "true") {
      return true;
    }
  }
  return false;
}

// pressed is the letter of a key press that's one of these keys, and undefined
// for any other. A key held down counts once. In a prompt they do nothing, since
// they'd take the focus away from it. On a Mac, Control with K or B in a text
// field is the system's own: it deletes to the end of the line, or moves the
// caret back.
export function pressed(event: KeyboardEvent): string | undefined {
  const { ctrlKey, metaKey, shiftKey, altKey } = event;
  if (event.defaultPrevented || event.isComposing || event.repeat || shiftKey || altKey || ctrlKey === metaKey || inPrompt(event.target)) {
    return undefined;
  }
  const mac = onMac();
  const inText = TEXT_FIELDS.has((event.target as { localName?: string } | null)?.localName ?? "");
  if (metaKey ? !mac : mac && inText) {
    return undefined;
  }
  return letterOf(event);
}
