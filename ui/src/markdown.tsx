// Markdown renders the Markdown an agent writes as React elements.
//
// It reads the part of Markdown agents use: paragraphs, headings, fenced
// code blocks, block quotes, lists, thematic breaks and tables (GitHub's
// form), and inside them code spans, strong, emphasis, strikethrough, links,
// autolinks and bare web addresses. Anything it doesn't read stays text.
//
// Nothing here makes HTML. Every string reaches the page as a React text
// child, so a tag in a message shows as the characters of the tag. A link is
// an anchor only when its address is http: or https:; any other address
// (javascript:, data:, a relative path) leaves its words as plain text. An
// anchor opens in a new window, which the desktop app refuses and hands to
// the default browser, so a link can't move the window off bunki-core. No
// element takes an inline style: a table column's alignment is a class.
import { Fragment, isValidElement, type ReactNode } from "react";

// MAX_DEPTH bounds how deep quotes and lists nest, and how deep emphasis
// nests inside emphasis, so a message built to nest without end can't
// exhaust the stack. Past it the rest shows as text.
export const MAX_DEPTH = 8;

export type Align = "left" | "center" | "right" | null;

export type Block =
  | { kind: "paragraph"; text: string }
  | { kind: "heading"; level: number; text: string }
  | { kind: "code"; text: string }
  | { kind: "quote"; blocks: Block[] }
  | { kind: "list"; ordered: boolean; start: number; tight: boolean; items: Block[][] }
  | { kind: "rule" }
  | { kind: "table"; align: Align[]; head: string[]; rows: string[][] };

// ---- Blocks ----

const FENCE = /^( {0,3})(`{3,}|~{3,})(.*)$/;
const HEADING = /^ {0,3}(#{1,6})(?:[ \t]+(.*?))?[ \t]*$/;
const RULE = /^ {0,3}([-*_])(?:[ \t]*\1){2,}[ \t]*$/;
const QUOTE = /^ {0,3}>/;
const LIST_ITEM = /^( {0,3})([-*+]|\d{1,9}[.)])([ \t]+|$)/;
const SETEXT = /^ {0,3}(=+|-+)[ \t]*$/;
const DELIMITER_ROW = /^ {0,3}\|?[ \t]*:?-+:?[ \t]*(\|[ \t]*:?-+:?[ \t]*)*\|?[ \t]*$/;

function blank(line: string): boolean {
  return line.trim() === "";
}

// indentOf counts a line's leading spaces, a tab counting four.
function indentOf(line: string): number {
  let n = 0;
  for (const c of line) {
    if (c === " ") n += 1;
    else if (c === "\t") n += 4;
    else break;
  }
  return n;
}

// dedent removes up to n columns of leading whitespace.
function dedent(line: string, n: number): string {
  let col = 0;
  let i = 0;
  while (i < line.length && col < n) {
    const c = line[i];
    if (c === " ") col += 1;
    else if (c === "\t") col += 4;
    else break;
    i += 1;
  }
  return line.slice(i);
}

// splitRow cuts a table row into its cells. A pipe written \| is a pipe in
// the cell, as GitHub reads it, even inside a code span.
function splitRow(line: string): string[] {
  let s = line.trim();
  if (s.startsWith("|")) s = s.slice(1);
  if (s.endsWith("|") && !s.endsWith("\\|")) s = s.slice(0, -1);
  const cells: string[] = [];
  let cell = "";
  for (let i = 0; i < s.length; i++) {
    const c = s[i];
    if (c === "\\" && s[i + 1] === "|") {
      cell += "|";
      i += 1;
    } else if (c === "|") {
      cells.push(cell.trim());
      cell = "";
    } else {
      cell += c;
    }
  }
  cells.push(cell.trim());
  return cells;
}

function tableStarts(lines: string[], i: number): boolean {
  const head = lines[i];
  const delimiter = lines[i + 1];
  if (head === undefined || delimiter === undefined || !head.includes("|") || !DELIMITER_ROW.test(delimiter)) {
    return false;
  }
  if (!delimiter.includes("|") && splitRow(head).length !== 1) {
    return false;
  }
  return splitRow(head).length === splitRow(delimiter).length;
}

// listMarker reads a list item's marker: the marker, the column its
// content starts at (where later lines of the item are indented to), and
// the item's first line of content.
function listMarker(line: string): { marker: string; offset: number; content: string } | null {
  const m = LIST_ITEM.exec(line);
  if (m === null) {
    return null;
  }
  const indent = m[1].length;
  const marker = m[2];
  const gap = m[3];
  // A gap of more than four columns puts the content one column past the
  // marker, and the rest of the gap is the content's own indent.
  if (indentOf(gap) > 4) {
    return { marker, offset: indent + marker.length + 1, content: line.slice(indent + marker.length + 1) };
  }
  const width = gap === "" ? 1 : indentOf(gap);
  return { marker, offset: indent + marker.length + width, content: line.slice(m[0].length) };
}

function sameList(a: string, b: string): boolean {
  const ordered = (m: string) => /\d/.test(m[0]);
  if (ordered(a) !== ordered(b)) return false;
  return ordered(a) ? a[a.length - 1] === b[b.length - 1] : a === b;
}

// startsBlock says whether line begins a block that ends a paragraph.
function startsBlock(lines: string[], i: number): boolean {
  const line = lines[i];
  if (FENCE.test(line) || HEADING.test(line) || RULE.test(line) || QUOTE.test(line) || tableStarts(lines, i)) {
    return true;
  }
  const item = listMarker(line);
  // An ordered list breaks into a paragraph only when it starts at 1, and no
  // empty item does, as CommonMark has it.
  if (item !== null && !blank(item.content)) {
    return !/\d/.test(item.marker[0]) || /^0*1[.)]$/.test(item.marker);
  }
  return false;
}

/** Reads text into blocks. */
export function parseBlocks(text: string, depth = 0): Block[] {
  return blocksOf(text.replace(/\r\n?/g, "\n").split("\n"), depth);
}

function blocksOf(lines: string[], depth: number): Block[] {
  if (depth > MAX_DEPTH) {
    const text = lines.join("\n").trim();
    return text === "" ? [] : [{ kind: "paragraph", text }];
  }
  const blocks: Block[] = [];
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    if (blank(line)) {
      i += 1;
      continue;
    }

    const fence = FENCE.exec(line);
    if (fence !== null && !(fence[2][0] === "`" && fence[3].includes("`"))) {
      const indent = fence[1].length;
      const mark = fence[2];
      const body: string[] = [];
      i += 1;
      while (i < lines.length) {
        const close = /^ {0,3}(`{3,}|~{3,})[ \t]*$/.exec(lines[i]);
        if (close !== null && close[1][0] === mark[0] && close[1].length >= mark.length) {
          i += 1;
          break;
        }
        body.push(dedent(lines[i], indent));
        i += 1;
      }
      blocks.push({ kind: "code", text: body.join("\n") });
      continue;
    }

    const heading = HEADING.exec(line);
    if (heading !== null) {
      const words = (heading[2] ?? "").replace(/(^|[ \t]+)#+$/, "").trim();
      blocks.push({ kind: "heading", level: heading[1].length, text: words });
      i += 1;
      continue;
    }

    if (RULE.test(line)) {
      blocks.push({ kind: "rule" });
      i += 1;
      continue;
    }

    if (QUOTE.test(line)) {
      const inner: string[] = [];
      while (i < lines.length && QUOTE.test(lines[i])) {
        inner.push(lines[i].replace(/^ {0,3}> ?/, ""));
        i += 1;
      }
      blocks.push({ kind: "quote", blocks: blocksOf(inner, depth + 1) });
      continue;
    }

    const item = listMarker(line);
    if (item !== null) {
      const list = readList(lines, i, depth);
      blocks.push(list.block);
      i = list.next;
      continue;
    }

    if (tableStarts(lines, i)) {
      const head = splitRow(line);
      const align = splitRow(lines[i + 1]).map((cell): Align => {
        const left = cell.startsWith(":");
        const right = cell.endsWith(":");
        return left && right ? "center" : right ? "right" : left ? "left" : null;
      });
      const rows: string[][] = [];
      i += 2;
      while (i < lines.length && !blank(lines[i]) && !startsBlock(lines, i)) {
        const cells = splitRow(lines[i]);
        rows.push(head.map((_, c) => cells[c] ?? ""));
        i += 1;
      }
      blocks.push({ kind: "table", align, head, rows });
      continue;
    }

    // A paragraph runs to a blank line or a line that starts another block.
    // A line of = or - under it makes it a heading.
    const text: string[] = [line.trim()];
    i += 1;
    let level = 0;
    while (i < lines.length && !blank(lines[i])) {
      const setext = SETEXT.exec(lines[i]);
      if (setext !== null) {
        level = setext[1][0] === "=" ? 1 : 2;
        i += 1;
        break;
      }
      if (startsBlock(lines, i)) {
        break;
      }
      text.push(lines[i].trim());
      i += 1;
    }
    blocks.push(level > 0 ? { kind: "heading", level, text: text.join("\n") } : { kind: "paragraph", text: text.join("\n") });
  }
  return blocks;
}

// readList reads the list starting at lines[start]: each item's lines,
// dedented to its content, read again as blocks.
function readList(lines: string[], start: number, depth: number): { block: Block; next: number } {
  const first = listMarker(lines[start]);
  if (first === null) {
    throw new Error("readList called on a line that isn't a list item");
  }
  const ordered = /\d/.test(first.marker[0]);
  const items: string[][] = [];
  let tight = true;
  let i = start;
  while (i < lines.length) {
    const marker = listMarker(lines[i]);
    if (marker === null || !sameList(marker.marker, first.marker) || RULE.test(lines[i])) {
      break;
    }
    const body: string[] = [marker.content];
    i += 1;
    let lastBlank = false;
    while (i < lines.length) {
      const line = lines[i];
      if (blank(line)) {
        body.push("");
        lastBlank = true;
        i += 1;
        continue;
      }
      if (indentOf(line) >= marker.offset) {
        if (lastBlank) tight = false;
        body.push(dedent(line, marker.offset));
        lastBlank = false;
        i += 1;
        continue;
      }
      // A line that isn't indented carries on the item's paragraph when the
      // line before it was text and it starts nothing of its own.
      if (!lastBlank && listMarker(line) === null && !startsBlock(lines, i)) {
        body.push(line.trim());
        i += 1;
        continue;
      }
      break;
    }
    while (body.length > 0 && blank(body[body.length - 1])) {
      body.pop();
    }
    items.push(body);
    if (lastBlank && i < lines.length) {
      const next = listMarker(lines[i]);
      if (next !== null && sameList(next.marker, first.marker)) {
        tight = false;
      }
    }
    if (lastBlank) {
      const next = i < lines.length ? listMarker(lines[i]) : null;
      if (next === null || !sameList(next.marker, first.marker)) {
        break;
      }
    }
  }
  return {
    block: {
      kind: "list",
      ordered,
      start: ordered ? Number.parseInt(first.marker, 10) : 1,
      tight,
      items: items.map((body) => blocksOf(body, depth + 1)),
    },
    next: i,
  };
}

// ---- Inline ----

const PUNCTUATION = /[!-/:-@[-`{-~]/;
const AUTOLINK = /^<([a-zA-Z][a-zA-Z0-9+.-]{1,31}:[^\s<>]*)>/;
const BARE = /^https?:\/\/[^\s<]+/i;

/**
 * linkAddress is the address an anchor may take: an absolute http: or
 * https: address with no space or control character in it, as the URL
 * parser writes it back. Anything else is null and gets no anchor.
 */
export function linkAddress(raw: string): string | null {
  const s = raw.trim();
  if (s === "" || /[\u0000-\u0020\u007f]/.test(s)) {
    return null;
  }
  let url: URL;
  try {
    url = new URL(s);
  } catch {
    return null;
  }
  if (url.protocol !== "http:" && url.protocol !== "https:") {
    return null;
  }
  return url.href;
}

function isSpace(c: string | undefined): boolean {
  return c === undefined || /\s/.test(c);
}

function isWord(c: string | undefined): boolean {
  return c !== undefined && /[\p{L}\p{N}]/u.test(c);
}

function runLength(text: string, at: number, ch: string): number {
  let n = 0;
  while (text[at + n] === ch) n += 1;
  return n;
}

// codeSpans pairs a text's backtick runs into code spans in one pass, as
// CommonMark does: a run opens a span closed by the next run of exactly its
// length, and a run with none after it is literal. It maps each opening
// run's start to the end of its closing run.
function codeSpans(text: string): Map<number, number> {
  const runs: { at: number; n: number }[] = [];
  for (let j = 0; j < text.length; ) {
    if (text[j] === "\\") {
      j += 2;
      continue;
    }
    if (text[j] === "`") {
      const n = runLength(text, j, "`");
      runs.push({ at: j, n });
      j += n;
      continue;
    }
    j += 1;
  }
  // nextSame[k] is the next run after run k with the same length.
  const nextSame = new Array<number>(runs.length).fill(-1);
  const seen = new Map<number, number>();
  for (let k = runs.length - 1; k >= 0; k--) {
    nextSame[k] = seen.get(runs[k].n) ?? -1;
    seen.set(runs[k].n, k);
  }
  const spans = new Map<number, number>();
  for (let k = 0; k < runs.length; ) {
    const close = nextSame[k];
    if (close < 0) {
      k += 1;
      continue;
    }
    spans.set(runs[k].at, runs[close].at + runs[close].n);
    k = close + 1;
  }
  return spans;
}

// Scan holds what one text's inline reading has already worked out, so no
// opener makes it read the rest of the text again: the code spans, and for
// each delimiter the earliest place a search for its closer found none.
interface Scan {
  spans: Map<number, number>;
  noCloser: Map<string, number>;
}

// skipCode is where scanning goes on after the backtick run at j: past its
// code span, or past the run when it opens none.
function skipCode(text: string, scan: Scan, j: number): number {
  return scan.spans.get(j) ?? j + runLength(text, j, "`");
}

// findCloser finds the closing delimiter of `size` characters `ch` for an
// opener ending at `from`, skipping escapes and code spans. It returns where
// the closer starts, or -1. A search that finds none is remembered: one
// from further on finds none either.
function findCloser(text: string, scan: Scan, from: number, ch: string, size: number): number {
  const key = ch + size;
  const failed = scan.noCloser.get(key);
  if (failed !== undefined && from >= failed) {
    return -1;
  }
  let j = from;
  while (j < text.length) {
    const c = text[j];
    if (c === "\\") {
      j += 2;
      continue;
    }
    if (c === "`") {
      j = skipCode(text, scan, j);
      continue;
    }
    if (c === ch) {
      const r = runLength(text, j, ch);
      const at = j + r - size;
      const fits = size === 1 ? r === 1 || r === 3 : r >= size;
      if (fits && at > from && !isSpace(text[at - 1]) && !(ch === "_" && isWord(text[j + r]))) {
        return at;
      }
      j += r;
      continue;
    }
    j += 1;
  }
  scan.noCloser.set(key, Math.min(from, failed ?? from));
  return -1;
}

// LINK_WINDOW is how far past a [ the ] closing it is looked for. A link's
// words are short; the bound keeps a message full of unclosed brackets from
// being read once per bracket to its end.
const LINK_WINDOW = 2000;

// bracketEnd finds the ] that closes the [ at `at`, or -1.
function bracketEnd(text: string, scan: Scan, at: number): number {
  let depth = 0;
  let j = at;
  const stop = Math.min(text.length, at + LINK_WINDOW);
  while (j < stop) {
    const c = text[j];
    if (c === "\\") {
      j += 2;
      continue;
    }
    if (c === "`") {
      j = skipCode(text, scan, j);
      continue;
    }
    if (c === "[") depth += 1;
    if (c === "]") {
      depth -= 1;
      if (depth === 0) return j;
    }
    j += 1;
  }
  return -1;
}

// linkTail reads "(address "title")" at `at`: the address and where it ends.
function linkTail(text: string, at: number): { address: string; title: string | undefined; end: number } | null {
  if (text[at] !== "(") {
    return null;
  }
  let j = at + 1;
  while (text[j] === " " || text[j] === "\t" || text[j] === "\n") j += 1;
  let address = "";
  if (text[j] === "<") {
    const close = text.indexOf(">", j);
    if (close < 0 || text.slice(j + 1, close).includes("\n")) return null;
    address = text.slice(j + 1, close);
    j = close + 1;
  } else {
    let parens = 0;
    const startAt = j;
    while (j < text.length) {
      const c = text[j];
      if (c === "\\" && j + 1 < text.length) {
        j += 2;
        continue;
      }
      if (/\s/.test(c)) break;
      if (c === "(") parens += 1;
      if (c === ")") {
        if (parens === 0) break;
        parens -= 1;
      }
      j += 1;
    }
    address = text.slice(startAt, j).replace(/\\([!-/:-@[-`{-~])/g, "$1");
  }
  while (text[j] === " " || text[j] === "\t" || text[j] === "\n") j += 1;
  let title: string | undefined;
  const q = text[j];
  if (q === '"' || q === "'" || q === "(") {
    const closeChar = q === "(" ? ")" : q;
    const close = text.indexOf(closeChar, j + 1);
    if (close < 0) return null;
    title = text.slice(j + 1, close);
    j = close + 1;
    while (text[j] === " " || text[j] === "\t" || text[j] === "\n") j += 1;
  }
  if (text[j] !== ")") {
    return null;
  }
  return { address, title, end: j + 1 };
}

// bareAddress trims what a bare address picked up from the sentence around it:
// trailing punctuation, and a ) with no ( to match it.
function bareAddress(found: string): string {
  let s = found;
  for (;;) {
    const last = s[s.length - 1];
    if (/[?!.,:;*_~'"]/.test(last)) {
      s = s.slice(0, -1);
      continue;
    }
    if (last === ")" && (s.match(/\(/g) ?? []).length < (s.match(/\)/g) ?? []).length) {
      s = s.slice(0, -1);
      continue;
    }
    return s;
  }
}

interface InlineOptions {
  depth: number;
  // links is false inside a link's words, where no link may open.
  links: boolean;
}

/** Reads one block's text into inline elements. */
export function renderInline(text: string, options: InlineOptions = { depth: 0, links: true }): ReactNode[] {
  const out: ReactNode[] = [];
  let plain = "";
  let key = 0;
  const flush = () => {
    if (plain !== "") {
      out.push(plain);
      plain = "";
    }
  };
  const push = (node: ReactNode) => {
    flush();
    out.push(<Fragment key={key++}>{node}</Fragment>);
  };
  const inner = (s: string, links = options.links) => renderInline(s, { depth: options.depth + 1, links });
  const nesting = options.depth < MAX_DEPTH;
  const scan: Scan = { spans: codeSpans(text), noCloser: new Map() };

  let i = 0;
  while (i < text.length) {
    const c = text[i];

    if (c === "\\" && i + 1 < text.length) {
      const next = text[i + 1];
      if (next === "\n") {
        push(<br />);
        i += 2;
        continue;
      }
      if (PUNCTUATION.test(next)) {
        plain += next;
        i += 2;
        continue;
      }
    }

    if (c === "\n") {
      push(<br />);
      i += 1;
      continue;
    }

    if (c === "`") {
      const n = runLength(text, i, "`");
      const end = scan.spans.get(i) ?? -1;
      if (end < 0) {
        plain += "`".repeat(n);
        i += n;
        continue;
      }
      let code = text.slice(i + n, end - n).replace(/\n/g, " ");
      if (code.length > 1 && code.startsWith(" ") && code.endsWith(" ") && code.trim() !== "") {
        code = code.slice(1, -1);
      }
      push(<code>{code}</code>);
      i = end;
      continue;
    }

    if ((c === "*" || c === "_" || c === "~") && nesting) {
      const n = runLength(text, i, c);
      const opens = !isSpace(text[i + n]) && !(c === "_" && isWord(text[i - 1]));
      if (opens && c === "~" && n === 2) {
        const close = findCloser(text, scan, i + 2, "~", 2);
        if (close > i + 2 && runLength(text, close, "~") === 2) {
          push(<del>{inner(text.slice(i + 2, close))}</del>);
          i = close + 2;
          continue;
        }
      }
      if (opens && c !== "~") {
        if (n >= 2) {
          const close = findCloser(text, scan, i + 2, c, 2);
          if (close > i + 2) {
            push(<strong>{inner(text.slice(i + 2, close))}</strong>);
            i = close + 2;
            continue;
          }
        }
        const close = findCloser(text, scan, i + 1, c, 1);
        if (close > i + 1) {
          push(<em>{inner(text.slice(i + 1, close))}</em>);
          i = close + 1;
          continue;
        }
      }
      plain += c.repeat(n);
      i += n;
      continue;
    }

    const image = c === "!" && text[i + 1] === "[";
    if ((c === "[" || image) && nesting) {
      const open = image ? i + 1 : i;
      const close = bracketEnd(text, scan, open);
      const tail = close < 0 ? null : linkTail(text, close + 1);
      if (tail !== null) {
        const words = text.slice(open + 1, close);
        const href = options.links ? linkAddress(tail.address) : null;
        // An image is never loaded: it shows as a link to its address,
        // named by its alt text.
        const label = words.trim() === "" ? [tail.address] : inner(words, false);
        if (href !== null) {
          push(
            <a href={href} title={tail.title} target="_blank" rel="noopener noreferrer">
              {label}
            </a>,
          );
        } else {
          push(<>{label}</>);
        }
        i = tail.end;
        continue;
      }
    }

    if (c === "<") {
      const auto = AUTOLINK.exec(text.slice(i));
      if (auto !== null) {
        const href = options.links ? linkAddress(auto[1]) : null;
        if (href !== null) {
          push(
            <a href={href} target="_blank" rel="noopener noreferrer">
              {auto[1]}
            </a>,
          );
          i += auto[0].length;
          continue;
        }
      }
    }

    if ((c === "h" || c === "H") && options.links && !isWord(text[i - 1])) {
      const bare = BARE.exec(text.slice(i));
      if (bare !== null) {
        const address = bareAddress(bare[0]);
        const href = linkAddress(address);
        if (href !== null) {
          push(
            <a href={href} target="_blank" rel="noopener noreferrer">
              {address}
            </a>,
          );
          i += address.length;
          continue;
        }
      }
    }

    plain += c;
    i += 1;
  }
  flush();
  return out;
}

// ---- Plain text ----

// plainText is the text inline elements show, with no marks: the strings
// renderInline produced, read out of the elements it wrapped them in, and a
// line break for each <br>.
function plainText(node: ReactNode): string {
  if (typeof node === "string" || typeof node === "number") {
    return String(node);
  }
  if (Array.isArray(node)) {
    return node.map(plainText).join("");
  }
  if (isValidElement<{ children?: ReactNode }>(node)) {
    return node.type === "br" ? "\n" : plainText(node.props.children);
  }
  return "";
}

// lastLine is the last line with words in a text, trimmed, or "".
function lastLine(text: string): string {
  return (
    text
      .split("\n")
      .map((l) => l.trim())
      .filter((l) => l !== "")
      .at(-1) ?? ""
  );
}

// TABLE_CELLS joins a table row's cells when the row shows as one line.
const TABLE_CELLS = " · ";

// blockLastLine is the last line with words a block shows, as text.
function blockLastLine(block: Block): string {
  switch (block.kind) {
    case "paragraph":
    case "heading":
      return lastLine(plainText(renderInline(block.text)));
    case "code":
      return lastLine(block.text);
    case "quote":
      return blocksLastLine(block.blocks);
    case "list":
      return blocksLastLine(block.items.at(-1) ?? []);
    case "rule":
      return "";
    case "table":
      return (block.rows.at(-1) ?? block.head)
        .map((cell) => lastLine(plainText(renderInline(cell))))
        .filter((cell) => cell !== "")
        .join(TABLE_CELLS);
  }
}

function blocksLastLine(blocks: Block[]): string {
  for (let i = blocks.length - 1; i >= 0; i--) {
    const line = blockLastLine(blocks[i]);
    if (line !== "") {
      return line;
    }
  }
  return "";
}

/**
 * lastLineText is the last line with words of a Markdown text as the
 * conversation shows it, without Markdown's marks: the same reading Markdown
 * renders, with the text of its last block that has words. A table's row
 * shows its cells joined by a middle dot; a code block, its last line of code.
 */
export function lastLineText(text: string): string {
  return blocksLastLine(parseBlocks(text));
}

// ---- Rendering ----

const HEADING_TAGS = ["h3", "h4", "h5", "h6", "h6", "h6"] as const;

function alignClass(align: Align | undefined): string | undefined {
  return align ? `align-${align}` : undefined;
}

function BlockView({ block }: { block: Block }): ReactNode {
  switch (block.kind) {
    case "paragraph":
      return <p>{renderInline(block.text)}</p>;
    case "heading": {
      const Tag = HEADING_TAGS[block.level - 1] ?? "h6";
      return <Tag>{renderInline(block.text)}</Tag>;
    }
    case "code":
      return (
        <pre>
          <code>{block.text}</code>
        </pre>
      );
    case "quote":
      return (
        <blockquote>
          <Blocks blocks={block.blocks} />
        </blockquote>
      );
    case "rule":
      return <hr />;
    case "list": {
      const items = block.items.map((blocks, n) => (
        <li key={n} className="md-item">
          <Blocks blocks={blocks} tight={block.tight} />
        </li>
      ));
      // The lists take a class, so the page's rules for its own lists (the
      // rail's tree) never reach them, nor theirs the rail.
      return block.ordered ? (
        <ol className="md-list" start={block.start === 1 ? undefined : block.start}>
          {items}
        </ol>
      ) : (
        <ul className="md-list">{items}</ul>
      );
    }
    case "table":
      return (
        <div className="table-scroll">
          <table>
            <thead>
              <tr>
                {block.head.map((cell, n) => (
                  <th key={n} className={alignClass(block.align[n])}>
                    {renderInline(cell)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {block.rows.map((row, r) => (
                <tr key={r}>
                  {row.map((cell, n) => (
                    <td key={n} className={alignClass(block.align[n])}>
                      {renderInline(cell)}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      );
  }
}

// Blocks renders blocks in order. In a tight list item a paragraph shows as
// its words alone, with no paragraph around them.
function Blocks({ blocks, tight = false }: { blocks: Block[]; tight?: boolean }) {
  return (
    <>
      {blocks.map((block, n) =>
        tight && block.kind === "paragraph" ? (
          <Fragment key={n}>{renderInline(block.text)}</Fragment>
        ) : (
          <BlockView key={n} block={block} />
        ),
      )}
    </>
  );
}

/** Markdown renders text as Markdown, as React elements only. */
export function Markdown({ text }: { text: string }) {
  return <Blocks blocks={parseBlocks(text)} />;
}

/**
 * AgentText is how the conversation shows text the agent wrote: rendered as
 * Markdown, in the item's text element. A person's own text doesn't come
 * here; it stays plain.
 */
export function AgentText({ text }: { text: string }) {
  return (
    <div className="text markdown">
      <Markdown text={text} />
    </div>
  );
}
