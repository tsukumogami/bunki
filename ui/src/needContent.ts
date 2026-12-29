import { CONTENT_STATUSES, type ContentOption, type ContentStatus, type NeedContent, type ShownText } from "./types";

// needContent keeps what's in shape of a need's content, so a document with
// anything else in it can't break a draw. A content that isn't one, or whose
// status the page doesn't know, reads unreadable.
export function needContent(v: unknown): NeedContent {
  if (typeof v !== "object" || v === null) {
    return { status: "unreadable" };
  }
  const c = v as Record<string, unknown>;
  if (!CONTENT_STATUSES.includes(c.status as ContentStatus)) {
    return { status: "unreadable" };
  }
  const out: NeedContent = { status: c.status as ContentStatus };
  for (const key of ["needed", "ask", "context", "problem", "label"] as const) {
    const text = shownText(c[key]);
    if (text !== undefined) {
      out[key] = text;
    }
  }
  if (typeof c.command === "string" && c.command !== "") {
    out.command = c.command;
  }
  if (c.command_withheld === true) {
    out.command_withheld = true;
  }
  if (Array.isArray(c.options)) {
    out.options = c.options.flatMap(option);
  }
  if (c.standing === true) {
    out.standing = true;
  }
  if (Array.isArray(c.waiting)) {
    out.waiting = c.waiting.flatMap((w) => shownText(w) ?? []);
  }
  return out;
}

// shownText is v when it's a text to show; an empty one is none.
export function shownText(v: unknown): ShownText | undefined {
  if (typeof v !== "object" || v === null) {
    return undefined;
  }
  const t = v as Record<string, unknown>;
  if (typeof t.text !== "string" || t.text === "") {
    return undefined;
  }
  const out: ShownText = { text: t.text, shortened: t.shortened === true };
  if (typeof t.full_text === "string") {
    out.full_text = t.full_text;
  }
  return out;
}

// whole is all there is of a shown text.
export const whole = (t: ShownText) => t.full_text ?? t.text;

// sending is what bunki-core says of sending an option: the key it knows it by,
// or that it needs the person's own words.
export function sending(o: Record<string, unknown>): { key?: string; own_words?: true } {
  return { ...(typeof o.key === "string" && o.key !== "" ? { key: o.key } : {}), ...(o.own_words === true ? { own_words: true } : {}) };
}

function option(v: unknown): ContentOption[] {
  if (typeof v !== "object" || v === null) {
    return [];
  }
  const o = v as Record<string, unknown>;
  const label = shownText(o.label);
  if (label === undefined) {
    return [];
  }
  const out: ContentOption = { label };
  for (const key of ["reason", "description", "rule"] as const) {
    const text = shownText(o[key]);
    if (text !== undefined) {
      out[key] = text;
    }
  }
  if (o.standing === true) {
    out.standing = true;
  }
  return [{ ...out, ...sending(o) }];
}
