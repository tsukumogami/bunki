// Readers for the page's stylesheets, shared by scripts/contrast.mjs,
// scripts/lint-css.mjs and the page tests. They read the source files
// themselves, not a build, and they know a small subset of CSS: flat rules,
// @media around flat rules, @keyframes, @font-face and @import. Anything
// else is an error that names the file and line. A reader that skipped what
// it didn't understand could pass a check by reading nothing, so widen the
// subset here on purpose when the page needs more.
//
// This file has no command line and touches no file: the callers read the
// files and pass their text.

export class CssError extends Error {
  constructor(file, line, message) {
    super(`${file}:${line}: ${message}`);
    this.file = file;
    this.line = line;
  }
}

function lineAt(text, index) {
  let line = 1;
  for (let i = 0; i < index && i < text.length; i++) {
    if (text[i] === "\n") {
      line++;
    }
  }
  return line;
}

// Blanks every comment, keeping newlines so later line numbers still hold.
function stripComments(text, file) {
  let out = "";
  let quote = null;
  let i = 0;
  while (i < text.length) {
    const c = text[i];
    if (quote !== null) {
      if (c === "\n") {
        throw new CssError(file, lineAt(text, i), "a string runs past the end of its line");
      }
      out += c;
      if (c === "\\" && i + 1 < text.length) {
        out += text[i + 1];
        i += 2;
        continue;
      }
      if (c === quote) {
        quote = null;
      }
      i++;
      continue;
    }
    if (c === '"' || c === "'") {
      quote = c;
      out += c;
      i++;
      continue;
    }
    if (c === "/" && text[i + 1] === "*") {
      const end = text.indexOf("*/", i + 2);
      if (end < 0) {
        throw new CssError(file, lineAt(text, i), "a comment is never closed");
      }
      out += text.slice(i, end + 2).replace(/[^\n]/g, " ");
      i = end + 2;
      continue;
    }
    out += c;
    i++;
  }
  if (quote !== null) {
    throw new CssError(file, lineAt(text, text.length), "a string is never closed");
  }
  return out;
}

// The index of the first of stops in text[from, to), outside strings and
// parentheses, or -1.
function scan(text, from, to, stops) {
  let depth = 0;
  let quote = null;
  for (let k = from; k < to; k++) {
    const c = text[k];
    if (quote !== null) {
      if (c === "\\") {
        k++;
      } else if (c === quote) {
        quote = null;
      }
      continue;
    }
    if (c === '"' || c === "'") {
      quote = c;
    } else if (c === "(") {
      depth++;
    } else if (c === ")") {
      depth--;
    } else if (depth === 0 && stops.includes(c)) {
      return k;
    }
  }
  return -1;
}

// The index of the brace that closes the one at open.
function matchBrace(text, open, to, file) {
  let depth = 0;
  let from = open;
  for (;;) {
    const k = scan(text, from, to, "{}");
    if (k < 0) {
      throw new CssError(file, lineAt(text, open), "a block is never closed");
    }
    depth += text[k] === "{" ? 1 : -1;
    if (depth === 0) {
      return k;
    }
    from = k + 1;
  }
}

const PROPERTY = /^(--[a-zA-Z0-9-]+|-?[a-zA-Z][a-zA-Z0-9-]*)$/;

// The declarations of text[from, to), which must hold nothing else.
function readDeclarations(text, from, to, file) {
  const found = [];
  let i = from;
  while (i < to) {
    let end = scan(text, i, to, ";{}");
    if (end >= 0 && text[end] !== ";") {
      throw new CssError(file, lineAt(text, end), "a block inside a block of declarations is outside the subset this reader knows");
    }
    if (end < 0) {
      end = to;
    }
    const raw = text.slice(i, end);
    const chunk = raw.trim();
    if (chunk !== "") {
      const line = lineAt(text, i + raw.indexOf(chunk[0]));
      const colon = chunk.indexOf(":");
      if (colon < 0) {
        throw new CssError(file, line, `"${chunk}" is not a declaration`);
      }
      const property = chunk.slice(0, colon).trim();
      const value = chunk
        .slice(colon + 1)
        .trim()
        .replace(/\s+/g, " ");
      if (!PROPERTY.test(property)) {
        throw new CssError(file, line, `"${property}" is not a property name`);
      }
      if (value === "") {
        throw new CssError(file, line, `${property} has no value`);
      }
      if (value.includes("!")) {
        throw new CssError(file, line, `${property}: "!" in a value is outside the subset this reader knows`);
      }
      found.push({ property, value, line });
    }
    i = end + 1;
  }
  return found;
}

const FRAME = /^(from|to|\d+(\.\d+)?%)(\s*,\s*(from|to|\d+(\.\d+)?%))*$/;

function splitTop(text, separator) {
  const parts = [];
  let from = 0;
  for (;;) {
    const k = scan(text, from, text.length, separator);
    if (k < 0) {
      parts.push(text.slice(from));
      return parts;
    }
    parts.push(text.slice(from, k));
    from = k + 1;
  }
}

/**
 * Reads a stylesheet into a flat list of nodes:
 *
 *   { type: "import", path, line }
 *   { type: "rule", selectors, declarations, media, line }   media is null or the condition
 *   { type: "font-face", declarations, line }
 *   { type: "keyframes", name, frames: [{ selector, declarations, line }], line }
 *
 * Throws CssError on anything outside the subset.
 */
export function readStylesheet(source, file) {
  const text = stripComments(source, file);
  const nodes = [];

  const flatBody = (open, close) => {
    const inner = scan(text, open + 1, close, "{");
    if (inner >= 0) {
      throw new CssError(file, lineAt(text, inner), "a rule inside a rule is outside the subset this reader knows");
    }
    return readDeclarations(text, open + 1, close, file);
  };

  const rules = (from, to, media) => {
    let i = from;
    for (;;) {
      while (i < to && /\s/.test(text[i])) {
        i++;
      }
      if (i >= to) {
        return;
      }
      const line = lineAt(text, i);
      if (text[i] === "}") {
        throw new CssError(file, line, "a closing brace with no block to close");
      }
      if (text[i] === "@") {
        const name = /^@[a-zA-Z-]+/.exec(text.slice(i, to))?.[0] ?? "@";
        if (media !== null) {
          throw new CssError(file, line, `${name} inside @media is outside the subset this reader knows`);
        }
        const after = i + name.length;
        if (name === "@import") {
          const end = scan(text, after, to, ";{}");
          if (end < 0 || text[end] !== ";") {
            throw new CssError(file, line, "@import must end with a semicolon");
          }
          const m = /^(?:url\(\s*)?(["'])([^"']+)\1(?:\s*\))?$/.exec(text.slice(after, end).trim());
          if (m === null) {
            throw new CssError(file, line, "@import must name one file in quotes");
          }
          nodes.push({ type: "import", path: m[2], line });
          i = end + 1;
          continue;
        }
        const open = scan(text, after, to, "{;}");
        if (open < 0 || text[open] !== "{") {
          throw new CssError(file, line, `${name} has no block`);
        }
        const close = matchBrace(text, open, to, file);
        const prelude = text.slice(after, open).trim().replace(/\s+/g, " ");
        if (name === "@media") {
          if (prelude === "") {
            throw new CssError(file, line, "@media has no condition");
          }
          rules(open + 1, close, prelude);
        } else if (name === "@font-face") {
          if (prelude !== "") {
            throw new CssError(file, line, "@font-face takes no name");
          }
          nodes.push({ type: "font-face", declarations: flatBody(open, close), line });
        } else if (name === "@keyframes") {
          if (!/^[a-zA-Z][a-zA-Z0-9-]*$/.test(prelude)) {
            throw new CssError(file, line, "@keyframes needs a name");
          }
          const frames = [];
          let k = open + 1;
          for (;;) {
            while (k < close && /\s/.test(text[k])) {
              k++;
            }
            if (k >= close) {
              break;
            }
            const frameLine = lineAt(text, k);
            const frameOpen = scan(text, k, close, "{;}");
            if (frameOpen < 0 || text[frameOpen] !== "{") {
              throw new CssError(file, frameLine, "a keyframe has no block");
            }
            const selector = text.slice(k, frameOpen).trim().replace(/\s+/g, " ");
            if (!FRAME.test(selector)) {
              throw new CssError(file, frameLine, `"${selector}" is not a keyframe selector`);
            }
            const frameClose = matchBrace(text, frameOpen, close, file);
            frames.push({ selector, declarations: flatBody(frameOpen, frameClose), line: frameLine });
            k = frameClose + 1;
          }
          nodes.push({ type: "keyframes", name: prelude, frames, line });
        } else {
          throw new CssError(file, line, `${name} is outside the subset this reader knows`);
        }
        i = close + 1;
        continue;
      }
      const open = scan(text, i, to, "{;}");
      if (open < 0 || text[open] !== "{") {
        throw new CssError(file, line, "expected a rule: a selector and a block");
      }
      const selectorText = text.slice(i, open).trim().replace(/\s+/g, " ");
      if (selectorText === "" || selectorText.includes("&")) {
        throw new CssError(file, line, `"${selectorText}" is outside the selectors this reader knows`);
      }
      const selectors = splitTop(selectorText, ",").map((s) => s.trim());
      if (selectors.some((s) => s === "")) {
        throw new CssError(file, line, "a selector list has an empty selector");
      }
      const close = matchBrace(text, open, to, file);
      nodes.push({ type: "rule", selectors, declarations: flatBody(open, close), media, line });
      i = close + 1;
    }
  };

  rules(0, text.length, null);
  return nodes;
}

const GENERIC_FAMILIES = new Set(["serif", "sans-serif", "monospace", "system-ui", "cursive", "fantasy"]);

/**
 * What a token's value is: { kind: "colour" | "alias" | "length" | "font",
 * value } with the value in one spelling, and `to` for an alias. Throws on
 * any other value.
 */
export function tokenValue(name, value, file, line) {
  if (/^#[0-9a-fA-F]{6}$/.test(value)) {
    return { kind: "colour", value: value.toUpperCase() };
  }
  const alias = /^var\(\s*(--[a-zA-Z0-9-]+)\s*\)$/.exec(value);
  if (alias !== null) {
    return { kind: "alias", value: `var(${alias[1]})`, to: alias[1] };
  }
  if (/^\d+(\.\d+)?px$/.test(value)) {
    return { kind: "length", value };
  }
  if (name.startsWith("--f-")) {
    const families = splitTop(value, ",").map((f) => f.trim());
    const ok = families.every((f) => /^"[^"\\]+"$/.test(f) || /^'[^'\\]+'$/.test(f) || /^-?[a-zA-Z][a-zA-Z0-9-]*$/.test(f));
    if (ok && GENERIC_FAMILIES.has(families[families.length - 1])) {
      return { kind: "font", value: families.map((f) => f.replace(/^'(.*)'$/, '"$1"')).join(",") };
    }
  }
  throw new CssError(
    file,
    line,
    `${name}: ${value} is not a six-digit hex colour, a var() of another token, a pixel length or a font stack ending in a generic family (--f- names only)`,
  );
}

const DARK = "(prefers-color-scheme: dark)";

/**
 * Reads the token file: { light, dark }, each a Map from token name to
 * { kind, value, to?, line }. The file may hold one :root block and one
 * :root block inside @media (prefers-color-scheme: dark), and nothing else.
 */
export function readTokens(source, file) {
  const blocks = { light: null, dark: null };
  for (const node of readStylesheet(source, file)) {
    if (node.type !== "rule") {
      throw new CssError(file, node.line, `@${node.type} is not allowed in the token file`);
    }
    if (node.selectors.length !== 1 || node.selectors[0] !== ":root") {
      throw new CssError(file, node.line, `the token file holds :root blocks only, not "${node.selectors.join(", ")}"`);
    }
    if (node.media !== null && node.media !== DARK) {
      throw new CssError(file, node.line, `the only @media the token file may hold is ${DARK}`);
    }
    const mode = node.media === null ? "light" : "dark";
    if (blocks[mode] !== null) {
      throw new CssError(file, node.line, `a second ${mode} :root block`);
    }
    const map = new Map();
    for (const d of node.declarations) {
      if (!d.property.startsWith("--")) {
        throw new CssError(file, d.line, `${d.property} is not a token; the token file holds custom properties only`);
      }
      if (map.has(d.property)) {
        throw new CssError(file, d.line, `${d.property} is defined twice`);
      }
      map.set(d.property, { ...tokenValue(d.property, d.value, file, d.line), line: d.line });
    }
    blocks[mode] = map;
  }
  if (blocks.light === null || blocks.dark === null) {
    throw new CssError(file, 1, "the token file needs a :root block and a :root block inside @media (prefers-color-scheme: dark)");
  }
  for (const [name, token] of blocks.dark) {
    if (token.kind !== "colour" && token.kind !== "alias") {
      throw new CssError(file, token.line, `${name}: the dark block holds colours only`);
    }
    if (!blocks.light.has(name)) {
      throw new CssError(file, token.line, `${name} is in the dark block and not in the light one`);
    }
  }
  return { light: blocks.light, dark: blocks.dark };
}

/**
 * The colour tokens of one mode, each resolved to its hex value: a Map from
 * name to "#RRGGBB". The dark mode is the light block with the dark block's
 * values over it, as the browser sees it.
 */
export function resolveColours(tokens, mode, file) {
  const merged = new Map(tokens.light);
  if (mode === "dark") {
    for (const [name, token] of tokens.dark) {
      merged.set(name, token);
    }
  }
  const out = new Map();
  for (const [name, token] of merged) {
    let at = token;
    const seen = new Set([name]);
    while (at.kind === "alias") {
      const next = merged.get(at.to);
      if (next === undefined) {
        throw new CssError(file, token.line, `${name} is a var() of ${at.to}, which is not a token`);
      }
      if (seen.has(at.to)) {
        throw new CssError(file, token.line, `${name} is a var() that leads back to itself`);
      }
      seen.add(at.to);
      at = next;
    }
    if (at.kind === "colour") {
      out.set(name, at.value);
    }
  }
  return out;
}

/**
 * Reads the visual design's tokens from its page: the light colours and the
 * shared tokens as `light`, the dark colours as `dark`, in the shape
 * readTokens gives. The design switches modes with a class, so its blocks
 * are `:root, .light`, `.dark` and a second `:root`; their declarations are
 * read by the same code as the token file's.
 */
export function readDesignTokens(html, file) {
  const style = /<style>([\s\S]*?)<\/style>/.exec(html);
  if (style === null) {
    throw new CssError(file, 1, "the design has no style element");
  }
  const start = style.index + "<style>".length;
  // Everything before the stylesheet is blanked, so line numbers are the page's.
  const text = stripComments(html.slice(0, start).replace(/[^\n]/g, " ") + style[1], file);
  const block = (selector, what) => {
    const m = new RegExp(`(?:^|\\})[ \\t]*${selector}\\s*\\{`, "m").exec(text);
    if (m === null) {
      throw new CssError(file, 1, `the design has no ${what} token block`);
    }
    const open = m.index + m[0].length - 1;
    const close = matchBrace(text, open, text.length, file);
    const map = new Map();
    for (const d of readDeclarations(text, open + 1, close, file)) {
      if (d.property === "color-scheme") {
        continue;
      }
      if (!d.property.startsWith("--")) {
        throw new CssError(file, d.line, `${d.property} in the design's ${what} token block is not a token`);
      }
      map.set(d.property, { ...tokenValue(d.property, d.value, file, d.line), line: d.line });
    }
    return map;
  };
  const light = block(":root\\s*,\\s*\\.light", "light");
  for (const [name, token] of block(":root", "shared")) {
    light.set(name, token);
  }
  return { light, dark: block("\\.dark", "dark") };
}

/**
 * Compares the design's tokens with the token file's and returns one line
 * per difference: a name the design has and the file lacks, a differing
 * value, or a colour the file has and the design doesn't. The file may hold
 * lengths the design doesn't name (its type sizes).
 */
export function compareTokens(design, ours) {
  const problems = [];
  for (const mode of ["light", "dark"]) {
    for (const [name, want] of design[mode]) {
      const got = ours[mode].get(name);
      if (got === undefined) {
        problems.push(`${mode}: ${name} is in the design and missing from the token file`);
      } else if (got.value !== want.value) {
        problems.push(`${mode}: ${name} is ${got.value} in the token file and ${want.value} in the design`);
      }
    }
    for (const [name, got] of ours[mode]) {
      if ((got.kind === "colour" || got.kind === "alias") && !design[mode].has(name)) {
        problems.push(`${mode}: ${name} is a colour in the token file that the design doesn't have`);
      }
    }
  }
  return problems;
}

function luminance(hex) {
  const channel = (i) => {
    const v = parseInt(hex.slice(i, i + 2), 16) / 255;
    return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4);
  };
  return 0.2126 * channel(1) + 0.7152 * channel(3) + 0.0722 * channel(5);
}

/** The WCAG contrast ratio of two "#RRGGBB" colours. */
export function contrastRatio(a, b) {
  const x = luminance(a);
  const y = luminance(b);
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}

export const FLOORS = { text: 4.5, mark: 3 };

/**
 * Checks every pair of config (the parsed contrast.json) against the token
 * file's text, in light and in dark. Returns { lines, failures }: one line
 * per pair and mode, and one failure per pair under its floor, per colour
 * token that is in no pair and not on the decorative list, and per name
 * that isn't a colour token. A token file the reader refuses throws.
 */
export function checkContrast(source, config, file) {
  const tokens = readTokens(source, file);
  const lines = [];
  const failures = [];
  const pairs = Array.isArray(config?.pairs) ? config.pairs : null;
  const decorative = Array.isArray(config?.decorative) ? config.decorative : null;
  if (pairs === null || decorative === null) {
    return { lines, failures: ["contrast.json needs a pairs list and a decorative list"] };
  }
  const light = resolveColours(tokens, "light", file);
  const named = new Set(decorative);
  for (const name of decorative) {
    if (!light.has(name)) {
      failures.push(`decorative: ${name} is not a colour token`);
    }
  }
  for (const pair of pairs) {
    if (typeof pair?.fg !== "string" || typeof pair?.bg !== "string" || !(pair.kind in FLOORS)) {
      failures.push(`a pair needs fg, bg and a kind of text or mark: ${JSON.stringify(pair)}`);
      continue;
    }
    named.add(pair.fg);
    named.add(pair.bg);
  }
  for (const mode of ["light", "dark"]) {
    const colours = resolveColours(tokens, mode, file);
    for (const pair of pairs) {
      if (typeof pair?.fg !== "string" || typeof pair?.bg !== "string" || !(pair.kind in FLOORS)) {
        continue;
      }
      const fg = colours.get(pair.fg);
      const bg = colours.get(pair.bg);
      if (fg === undefined || bg === undefined) {
        if (mode === "light") {
          failures.push(`${fg === undefined ? pair.fg : pair.bg} in the pair ${pair.fg} on ${pair.bg} is not a colour token`);
        }
        continue;
      }
      const floor = FLOORS[pair.kind];
      const ratio = contrastRatio(fg, bg);
      // Rounded down, so a pair just under its floor never prints as the floor.
      const shown = (Math.floor(ratio * 100) / 100).toFixed(2);
      const line = `${mode}: ${pair.fg} on ${pair.bg} is ${shown}:1 (${pair.kind}, needs ${floor}:1)`;
      lines.push(line);
      if (ratio < floor) {
        failures.push(`${line}: too low`);
      }
    }
  }
  for (const name of light.keys()) {
    if (!named.has(name)) {
      failures.push(`${name} is a colour token in no pair of contrast.json and not on its decorative list`);
    }
  }
  return { lines, failures };
}

// CSS's named colours and system colours. transparent and currentColor are
// left out on purpose: neither is a colour value of the page's own.
const NAMED_COLOURS = new Set(
  (
    "aliceblue antiquewhite aqua aquamarine azure beige bisque black blanchedalmond blue blueviolet brown burlywood " +
    "cadetblue chartreuse chocolate coral cornflowerblue cornsilk crimson cyan darkblue darkcyan darkgoldenrod darkgray " +
    "darkgreen darkgrey darkkhaki darkmagenta darkolivegreen darkorange darkorchid darkred darksalmon darkseagreen " +
    "darkslateblue darkslategray darkslategrey darkturquoise darkviolet deeppink deepskyblue dimgray dimgrey dodgerblue " +
    "firebrick floralwhite forestgreen fuchsia gainsboro ghostwhite gold goldenrod gray green greenyellow grey honeydew " +
    "hotpink indianred indigo ivory khaki lavender lavenderblush lawngreen lemonchiffon lightblue lightcoral lightcyan " +
    "lightgoldenrodyellow lightgray lightgreen lightgrey lightpink lightsalmon lightseagreen lightskyblue lightslategray " +
    "lightslategrey lightsteelblue lightyellow lime limegreen linen magenta maroon mediumaquamarine mediumblue " +
    "mediumorchid mediumpurple mediumseagreen mediumslateblue mediumspringgreen mediumturquoise mediumvioletred " +
    "midnightblue mintcream mistyrose moccasin navajowhite navy oldlace olive olivedrab orange orangered orchid " +
    "palegoldenrod palegreen paleturquoise palevioletred papayawhip peachpuff peru pink plum powderblue purple " +
    "rebeccapurple red rosybrown royalblue saddlebrown salmon sandybrown seagreen seashell sienna silver skyblue " +
    "slateblue slategray slategrey snow springgreen steelblue tan teal thistle tomato turquoise violet wheat white " +
    "whitesmoke yellow yellowgreen " +
    "accentcolor accentcolortext activetext buttonborder buttonface buttontext canvas canvastext field fieldtext " +
    "graytext highlight highlighttext linktext mark marktext selecteditem selecteditemtext visitedtext"
  ).split(" "),
);

const COLOUR_FUNCTION = /(?<![\w-])(rgba?|hsla?|hwb|lab|lch|oklab|oklch|color|color-mix|light-dark|device-cmyk)\(/i;

// Properties whose plain words are names of the page's own, not colours.
const FREE_WORDS = new Set(["font-family", "font", "animation", "animation-name", "grid-area", "grid-template-areas"]);

const GOLD = /^--(waiting(-[a-z0-9-]+)?|on-waiting-fill|rail-waiting(-mark|-tint)?)$/;
const DANGER = /^--(danger(-[a-z0-9-]+)?|rail-danger)$/;

// Gold means "waiting on you" and nothing else: the Waiting on you mark, a
// need's two stop marks (whether its session is stopped on it), the count over the
// list, and the top edge of what asks: a permission request, a question and a
// card of the Waiting screen. A selector naming a mark must name one of these marks itself
// (allowed), so a card's class lets no other mark inside it take gold.
const GOLD_CLASSES = [
  /^\.mark-asks$/,
  /^\.mark-holding$/,
  /^\.mark-not-holding$/,
  /^\.rail-count$/,
  /^\.waiting-card$/,
  /^\.question-card$/,
  /^\.permission(-[a-z0-9-]+)?$/,
];
// Danger is for errors and refusals, for the button that removes a session and
// the menu item that asks first, and among the marks only for the Stuck fault.
const DANGER_CLASSES = [
  /^\.mark-stuck$/,
  /^\.remove-danger$/,
  /^\.more-remove$/,
  /^\.problem$/,
  /^\.refused$/,
  /^\.unreadable$/,
  /^\.lost$/,
  /^\.cannot-message$/,
  /^\.error(-[a-z0-9-]+)?$/,
  /^\.[a-z0-9-]+-error$/,
];

const SPACING = /^((margin|padding)(-(top|right|bottom|left|block|inline)(-(start|end))?)?|(row-|column-)?gap)$/;
const RADIUS = /^border-((top|bottom|start|end)-(left|right|start|end)-)?radius$/;
const WIDE_KEYWORDS = new Set(["inherit", "initial", "unset", "revert"]);

function colourIn(property, value) {
  const bare = value.replace(/"[^"]*"|'[^']*'/g, '""').replace(/url\([^)]*\)/gi, "url()");
  const hex = /#[0-9a-fA-F]{3,8}(?![\w-])/.exec(bare);
  if (hex !== null) {
    return hex[0];
  }
  const fn = COLOUR_FUNCTION.exec(bare);
  if (fn !== null) {
    return `${fn[1]}(`;
  }
  if (!FREE_WORDS.has(property)) {
    for (const m of bare.matchAll(/(?<![\w-])[a-zA-Z][a-zA-Z0-9-]*(?![\w-]|\()/g)) {
      if (NAMED_COLOURS.has(m[0].toLowerCase())) {
        return m[0];
      }
    }
  }
  return null;
}

// MARK_PARTS are the classes of a mark's parts, which every mark has: they
// don't say which mark a selector is for.
const MARK_PARTS = new Set([".mark-shape", ".mark-word", ".mark-knock", ".mark-gold", ".mark-sign", ".mark-ring", ".mark-arc"]);

// allowed says a selector may take a gold or danger token: it holds one of
// the classes allowed it. A selector that names a mark must name an allowed
// one, so a gold token on another mark inside a card, say the Will resume mark
// in its heading, isn't let through by the card's class.
function allowed(selector, classes) {
  const found = selector.match(/\.[a-zA-Z_][a-zA-Z0-9_-]*/g) ?? [];
  const ok = (c) => classes.some((re) => re.test(c));
  const marks = found.filter((c) => c.startsWith(".mark-") && !MARK_PARTS.has(c));
  if (marks.length > 0) {
    return marks.some(ok);
  }
  return found.some(ok);
}

/**
 * Lints one stylesheet's text. options.tokens is the set of token names the
 * token file defines; options.exceptions is the committed list of spacing
 * declarations allowed to hold a length ({ file, selector, property, value }).
 * Returns { problems, used }: one line per problem, each starting with the
 * file and line, and the exceptions that matched something.
 */
export function lintCss(file, source, options) {
  const problems = [];
  const used = new Set();
  let nodes;
  try {
    nodes = readStylesheet(source, file);
  } catch (err) {
    if (err instanceof CssError) {
      return { problems: [err.message], used };
    }
    throw err;
  }
  const local = new Set();
  const blocks = [];
  for (const node of nodes) {
    if (node.type === "rule") {
      blocks.push({ selectors: node.selectors, where: node.selectors.join(", "), declarations: node.declarations });
    } else if (node.type === "font-face") {
      blocks.push({ selectors: null, where: "@font-face", declarations: node.declarations });
    } else if (node.type === "keyframes") {
      for (const frame of node.frames) {
        blocks.push({ selectors: null, where: `@keyframes ${node.name} ${frame.selector}`, declarations: frame.declarations });
      }
    }
  }
  for (const block of blocks) {
    for (const d of block.declarations) {
      if (d.property.startsWith("--")) {
        local.add(d.property);
      }
    }
  }
  for (const block of blocks) {
    for (const d of block.declarations) {
      const at = `${file}:${d.line}:`;
      const colour = colourIn(d.property, d.value);
      if (colour !== null) {
        problems.push(`${at} ${d.property}: ${colour} is a colour value; every colour comes from a token in tokens.css`);
      }
      for (const m of d.value.matchAll(/var\(\s*(--[a-zA-Z0-9-]+)/g)) {
        const name = m[1];
        if (!options.tokens.has(name) && !local.has(name)) {
          problems.push(`${at} ${name} is not a token of tokens.css`);
        }
        for (const [re, classes, what, where] of [
          [GOLD, GOLD_CLASSES, "gold", "the Waiting on you mark, a need's stop mark, the count or the edge of a card that asks"],
          [DANGER, DANGER_CLASSES, "danger", "an error, a refusal, the button that removes a session or the menu item before it"],
        ]) {
          if (!re.test(name)) {
            continue;
          }
          const outside = block.selectors === null ? [block.where] : block.selectors.filter((s) => !allowed(s, classes));
          for (const selector of outside) {
            problems.push(`${at} ${name} is a ${what} token, and "${selector}" is not ${where}`);
          }
        }
      }
      const radius = RADIUS.test(d.property);
      if (radius || SPACING.test(d.property)) {
        const token = radius ? /^var\(--r-\d+\)$/ : /^var\(--s-\d+\)$/;
        const ok = d.value
          .split(/[\s/]+/)
          .every((part) => part === "0" || token.test(part) || WIDE_KEYWORDS.has(part) || (part === "auto" && d.property.startsWith("margin")));
        if (!ok) {
          const index = options.exceptions.findIndex(
            (e) => e.file === file && e.selector === block.where && e.property === d.property && e.value === d.value,
          );
          if (index >= 0) {
            used.add(index);
          } else {
            problems.push(
              `${at} ${d.property}: ${d.value} is not ${radius ? "a radius" : "a spacing"} token or zero; use a token, or list it in css-exceptions.json`,
            );
          }
        }
      }
    }
  }
  return { problems, used };
}

/**
 * Lints every sheet ({ file, text }) and adds a problem for each exception
 * that matched nothing, so the list can't keep entries nothing needs.
 */
export function lintSheets(sheets, options) {
  const problems = [];
  const used = new Set();
  for (const sheet of sheets) {
    const result = lintCss(sheet.file, sheet.text, options);
    problems.push(...result.problems);
    for (const index of result.used) {
      used.add(index);
    }
  }
  options.exceptions.forEach((e, index) => {
    if (!used.has(index)) {
      problems.push(`css-exceptions.json: the exception for ${e.file} "${e.selector}" ${e.property}: ${e.value} matches no declaration`);
    }
  });
  return problems;
}

// Text no smaller than this, and text of just this size only on the
// selectors BAR_WORDS lists: the bar's words and badge numbers.
const SMALLEST = 12;
const BAR_WORDS = [".icon-word", ".menu-badge", ".rail-count"];

// The selectors that draw in a bundled typeface: machine values
// (folders, repositories, counts and a command's text) in the
// code face, and the wordmark in the display face. All other text is the
// system's typeface.
export const MACHINE = new Set([
  "code",
  ".make-folder",
  ".make-repo-name",
  ".task-folded",
  ".tree-stuck",
  ".tasks .age",
  ".permission-card .text",
  ".question-card .question-preview",
  ".remove-notice .detail",
]);
const DISPLAY = new Set([".wordmark"]);

// The text whose size is fixed: what it is, its size in pixels, the
// selectors that must set it, and which selectors speak about it at all. An
// entry with whole takes no inherited size from them either: the size around an
// agent's text isn't the text's own.
// A selector that reaches an agent's text from another start, such as .pane .agent-view .text, falls under the conversation's entry and is held to 15, which is strict on purpose.
const FIXED = [
  {
    what: "a session's name in the list",
    size: 14,
    must: [".task"],
    about: /(^|[\s>])[^\s>]*\.(task|task-name)(\.[\w-]+)*$/,
  },
  {
    what: "conversation text",
    size: 15,
    must: [".prompt .text", ".message .text", ".closing .text", ".held .text"],
    whole: true,
    // Anything inside a message, however it's reached, but for code and
    // headings, which have sizes of their own, buttons and the line above
    // the text.
    about: /^(?!\.permission-card |\.agent-view ).*\.(text|markdown|md-list|md-item|prompt|message|closing|held)(?![\w-])(?!.*[\s>](code|pre|h[3-6]|time|button|\.label)(?![\w-]))/,
  },
  {
    // In the conversation's place the pane's selectors begin with .pane.over,
    // so the entry above holds an agent's text there.
    what: "an agent's text beside the conversation",
    size: 14,
    must: [".agent-view .text"],
    about: /^\.agent-view .*\.(text|markdown|md-list|md-item|prompt|message|closing|held)(?![\w-])(?!.*[\s>](code|pre|h[3-6]|time|button|\.label)(?![\w-]))/,
    whole: true,
  },
];

// The interface's typeface, as readTokens spells it: each system's own by its
// name, in this order, then whatever the browser takes for the system's.
const SYSTEM_STACK = '-apple-system,BlinkMacSystemFont,"Segoe UI",Ubuntu,Cantarell,"Noto Sans",system-ui,sans-serif';

/**
 * Checks the type the sheets ({ file, text }) draw with against the token
 * file's text. Every font-size is a --t- token with its own --lh- line
 * height beside it, or inherit; no text is under 12 pixels, and none is 12
 * but the bar's words; a session's name in the list is 14, conversation
 * text 15, and an agent's text beside the conversation 14, which it can't
 * inherit; and a typeface other than the system's is only on machine values
 * and the wordmark. Returns one line per problem.
 */
export function lintType(sheets, tokensSource, tokensFile) {
  const problems = [];
  const tokens = readTokens(tokensSource, tokensFile).light;
  const ui = tokens.get("--f-ui");
  if (ui?.value !== SYSTEM_STACK) {
    problems.push(`${tokensFile}:${ui?.line ?? 1}: --f-ui is ${ui?.value ?? "missing"}, not the systems' typefaces, ${SYSTEM_STACK}`);
  }
  for (const [name, token] of tokens) {
    if (/^--t-/.test(name) && parseFloat(token.value) < SMALLEST) {
      problems.push(`${tokensFile}:${token.line}: ${name} is ${token.value}, under ${SMALLEST}px`);
    }
  }
  const bundled = new Set(["--f-mono", "--f-display"].map((n) => /^"([^"]+)"/.exec(tokens.get(n)?.value ?? "")?.[1]));
  const set = new Set();
  for (const sheet of sheets) {
    for (const node of readStylesheet(sheet.text, sheet.file)) {
      if (node.type === "font-face") {
        const family = node.declarations.find((d) => d.property === "font-family")?.value.replace(/^["']|["']$/g, "");
        if (!bundled.has(family)) {
          problems.push(`${sheet.file}:${node.line}: @font-face brings ${family}, which is neither the code face nor the display face`);
        }
        continue;
      }
      if (node.type !== "rule") {
        continue;
      }
      const value = (property) => node.declarations.findLast((d) => d.property === property)?.value;
      for (const d of node.declarations) {
        const at = `${sheet.file}:${d.line}: "${node.selectors.join(", ")}"`;
        if (d.property === "font" && d.value !== "inherit") {
          problems.push(`${at} sets font: ${d.value}; set the size, line height and typeface by their tokens`);
        }
        if (/^--(t|lh|f)-/.test(d.property)) {
          problems.push(`${at} gives ${d.property} another value; type tokens are set in ${tokensFile} alone`);
        }
        if (d.property === "font-family" && d.value !== "inherit" && d.value !== "var(--f-ui)") {
          const allowed = d.value === "var(--f-mono)" ? MACHINE : d.value === "var(--f-display)" ? DISPLAY : new Set();
          for (const s of node.selectors.filter((s) => !allowed.has(s))) {
            problems.push(`${at} draws ${s} in ${d.value}; only machine values (MACHINE in scripts/css.mjs) and the wordmark have a typeface other than the system's`);
          }
        }
        if ((d.property === "font" || d.property === "font-size") && d.value === "inherit") {
          for (const fixed of FIXED.filter((f) => f.whole)) {
            for (const s of node.selectors.filter((s) => fixed.about.test(s))) {
              problems.push(`${at} has ${s} inherit its size; ${fixed.what} is ${fixed.size}px`);
            }
          }
        }
        if (d.property !== "font-size" || d.value === "inherit") {
          continue;
        }
        const name = /^var\(--t-([a-z]+)\)$/.exec(d.value)?.[1];
        const length = name === undefined ? d.value : tokens.get(`--t-${name}`)?.value;
        const px = /^\d+(\.\d+)?px$/.test(length ?? "") ? parseFloat(length) : null;
        if (px !== null && px < SMALLEST) {
          problems.push(`${at} is ${px}px, under ${SMALLEST}px`);
        } else if (px === SMALLEST && !node.selectors.every((s) => BAR_WORDS.includes(s))) {
          problems.push(`${at} is ${px}px, which only the bar's words and badges are`);
        }
        if (name === undefined || px === null) {
          problems.push(`${at} sets font-size: ${d.value}, which isn't a size token (--t- and one word in letters)`);
        } else if (value("line-height") !== `var(--lh-${name})`) {
          problems.push(`${at} sets --t-${name} without its line height, --lh-${name}`);
        }
        for (const fixed of FIXED) {
          for (const s of node.selectors.filter((s) => fixed.about.test(s))) {
            set.add(s);
            if (px !== fixed.size) {
              problems.push(`${at} makes ${s} ${length}; ${fixed.what} is ${fixed.size}px`);
            }
          }
        }
      }
    }
  }
  for (const fixed of FIXED) {
    for (const s of fixed.must.filter((s) => !set.has(s))) {
      problems.push(`no rule sets the size of ${s}; ${fixed.what} is ${fixed.size}px`);
    }
  }
  return problems;
}
