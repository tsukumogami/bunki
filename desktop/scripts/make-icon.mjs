// Draws bunki's icons from the two committed drawings in desktop/icon/:
// bunki.svg, a dispatch tree on the indigo tile, for 64 pixels and up, and
// bunki-small.svg, the same tree cut to one generation, below that. It
// writes the Linux icons, dist/icons/<n>x<n>.png at each size the deb
// installs (electron-builder.yml's linux.icon names the folder, and the
// tarball carries the 512-pixel one as bunki.png), and dist/bunki.icns, the
// macOS app's icon (mac.icon), whose images keep Apple's margin of 100
// pixels in 1024 around the tile.
//
// The drawings are read by a small reader of its own, not a browser or a
// library, so the build fetches and installs nothing and the same script
// always writes the same bytes. It reads only what the drawings use: an
// <svg> with a square viewBox holding <rect>, <circle> and <path> elements,
// colours as #RRGGBB or none, path commands M, L, H, V, Q and Z in absolute
// coordinates, and strokes with round caps and joins. Anything else is an
// error naming it, so an edit outside that subset fails the build rather
// than drawing something else.
//
// Usage: node scripts/make-icon.mjs <dist folder>
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { deflateSync } from "node:zlib";

const here = dirname(fileURLToPath(import.meta.url));
export const FULL_SVG = join(here, "..", "icon", "bunki.svg");
export const SMALL_SVG = join(here, "..", "icon", "bunki-small.svg");

/** The sizes the Linux packages carry, in pixels. */
export const LINUX_SIZES = [16, 24, 32, 48, 64, 128, 256, 512];
/** Below this many pixels the small drawing is used. */
export const SMALL_BELOW = 64;
/** The .icns entries: type and pixel size (the @2x types hold double). */
export const ICNS_ENTRIES = [
  ["icp4", 16],
  ["icp5", 32],
  ["ic11", 32],
  ["ic12", 64],
  ["ic07", 128],
  ["ic08", 256],
  ["ic13", 256],
  ["ic09", 512],
  ["ic14", 512],
  ["ic10", 1024],
];
/** The share of a macOS icon's width left clear on each side. */
export const MAC_INSET = 100 / 1024;

// ---- Reading the drawings ----

const ATTRIBUTES = {
  svg: ["xmlns", "viewBox", "width", "height"],
  rect: ["x", "y", "width", "height", "rx", "fill", "stroke", "stroke-width"],
  circle: ["cx", "cy", "r", "fill", "stroke", "stroke-width"],
  path: ["d", "fill", "stroke", "stroke-width", "stroke-linecap", "stroke-linejoin"],
};

function number(element, attrs, name, fallback) {
  const value = attrs[name];
  if (value === undefined) {
    if (fallback !== undefined) return fallback;
    throw new Error(`<${element}> has no ${name}`);
  }
  if (!/^-?\d+(\.\d+)?$/.test(value)) throw new Error(`<${element}> ${name}="${value}" isn't a plain number`);
  return Number(value);
}

function colour(element, attrs, name) {
  const value = attrs[name];
  if (value === undefined || value === "none") return null;
  if (!/^#[0-9A-Fa-f]{6}$/.test(value)) throw new Error(`<${element}> ${name}="${value}" isn't #RRGGBB or none`);
  return [1, 3, 5].map((i) => parseInt(value.slice(i, i + 2), 16));
}

function box(x0, y0, x1, y1) {
  return { x0, y0, x1, y1 };
}

// A path's d as subpaths of points: lines as given, each quadratic curve
// split into 16 straight pieces.
function pathPoints(d) {
  const tokens = d.match(/[A-Za-z]|-?\d+(\.\d+)?/g) ?? [];
  if (tokens.join("").length !== d.replace(/[\s,]/g, "").length) throw new Error(`path d="${d}" holds something other than commands and numbers`);
  const subpaths = [];
  let current = null;
  let x = 0;
  let y = 0;
  let i = 0;
  const next = () => {
    const t = tokens[i++];
    if (t === undefined || !/^-?\d/.test(t)) throw new Error(`path d="${d}" is missing a number`);
    return Number(t);
  };
  while (i < tokens.length) {
    const command = tokens[i++];
    if (!/^[MLHVQZ]$/.test(command)) throw new Error(`path command ${command} isn't one of M, L, H, V, Q and Z`);
    if (command !== "M" && !current) throw new Error(`path d="${d}" doesn't start with M`);
    if (command === "M") {
      x = next();
      y = next();
      current = { points: [[x, y]], closed: false };
      subpaths.push(current);
    } else if (command === "L") {
      x = next();
      y = next();
      current.points.push([x, y]);
    } else if (command === "H") {
      x = next();
      current.points.push([x, y]);
    } else if (command === "V") {
      y = next();
      current.points.push([x, y]);
    } else if (command === "Q") {
      const cx = next();
      const cy = next();
      const ex = next();
      const ey = next();
      for (let k = 1; k <= 16; k++) {
        const t = k / 16;
        const u = 1 - t;
        current.points.push([u * u * x + 2 * u * t * cx + t * t * ex, u * u * y + 2 * u * t * cy + t * t * ey]);
      }
      x = ex;
      y = ey;
    } else {
      current.closed = true;
      [x, y] = current.points[0];
    }
  }
  return subpaths;
}

function segmentsOf(subpaths, close) {
  const segments = [];
  for (const { points, closed } of subpaths) {
    for (let k = 1; k < points.length; k++) segments.push([...points[k - 1], ...points[k]]);
    if ((closed || close) && points.length > 1) segments.push([...points[points.length - 1], ...points[0]]);
  }
  return segments;
}

function segmentDistance(x, y, [ax, ay, bx, by]) {
  const dx = bx - ax;
  const dy = by - ay;
  const length = dx * dx + dy * dy;
  const t = length === 0 ? 0 : Math.max(0, Math.min(1, ((x - ax) * dx + (y - ay) * dy) / length));
  return Math.hypot(x - (ax + t * dx), y - (ay + t * dy));
}

// Nonzero winding, as SVG fills.
function winding(x, y, segments) {
  let w = 0;
  for (const [ax, ay, bx, by] of segments) {
    if (ay <= y) {
      if (by > y && (bx - ax) * (y - ay) - (x - ax) * (by - ay) > 0) w++;
    } else if (by <= y && (bx - ax) * (y - ay) - (x - ax) * (by - ay) < 0) w--;
  }
  return w;
}

function roundedRectDistance(x, y, { x: rx0, y: ry0, w, h, r }) {
  const qx = Math.abs(x - (rx0 + w / 2)) - (w / 2 - r);
  const qy = Math.abs(y - (ry0 + h / 2)) - (h / 2 - r);
  return Math.hypot(Math.max(qx, 0), Math.max(qy, 0)) + Math.min(Math.max(qx, qy), 0) - r;
}

/**
 * Reads a drawing into its viewBox size and the paints that draw it, back
 * to front: each an inside test, a colour and a bounding box.
 */
export function parseSvg(text) {
  const source = text.replace(/<!--[\s\S]*?-->/g, "");
  const tag = /<(\/?)([A-Za-z]+)((?:\s+[A-Za-z:-]+="[^"]*")*)\s*(\/?)>/g;
  let at = 0;
  let depth = 0;
  let size = null;
  let seenRoot = false;
  const paints = [];
  for (let m = tag.exec(source); m; m = tag.exec(source)) {
    if (source.slice(at, m.index).trim() !== "") throw new Error(`text outside the elements: ${source.slice(at, m.index).trim().slice(0, 40)}`);
    at = tag.lastIndex;
    const [, closing, element, attrText, selfClosing] = m;
    if (!(element in ATTRIBUTES)) throw new Error(`<${element}> isn't an element the icon reader draws`);
    if (closing) {
      if (element !== "svg" || depth !== 1) throw new Error(`</${element}> closes nothing`);
      depth = 0;
      continue;
    }
    const attrs = {};
    for (const [, name, value] of attrText.matchAll(/([A-Za-z:-]+)="([^"]*)"/g)) {
      if (!ATTRIBUTES[element].includes(name)) throw new Error(`<${element}> ${name} isn't an attribute the icon reader draws`);
      attrs[name] = value;
    }
    if (element === "svg") {
      if (seenRoot || depth !== 0 || selfClosing) throw new Error("the drawing must be one <svg> holding the shapes");
      seenRoot = true;
      depth = 1;
      const view = (attrs.viewBox ?? "").split(/\s+/);
      if (view.length !== 4 || view[0] !== "0" || view[1] !== "0" || view[2] !== view[3] || !/^\d+$/.test(view[2])) {
        throw new Error(`viewBox="${attrs.viewBox}" must be 0 0 <n> <n>`);
      }
      size = Number(view[2]);
      continue;
    }
    if (depth !== 1 || !selfClosing) throw new Error(`<${element}> must be a self-closed child of <svg>`);
    const fill = colour(element, attrs, "fill");
    const stroke = colour(element, attrs, "stroke");
    const width = number(element, attrs, "stroke-width", 1);
    if (attrs.fill === undefined) throw new Error(`<${element}> has no fill; give one, or none`);
    const half = width / 2;
    if (element === "rect") {
      const shape = {
        x: number(element, attrs, "x", 0),
        y: number(element, attrs, "y", 0),
        w: number(element, attrs, "width"),
        h: number(element, attrs, "height"),
        r: number(element, attrs, "rx", 0),
      };
      const bounds = box(shape.x, shape.y, shape.x + shape.w, shape.y + shape.h);
      if (fill) paints.push({ colour: fill, bounds, inside: (x, y) => roundedRectDistance(x, y, shape) <= 0 });
      if (stroke) {
        paints.push({
          colour: stroke,
          bounds: box(bounds.x0 - half, bounds.y0 - half, bounds.x1 + half, bounds.y1 + half),
          inside: (x, y) => Math.abs(roundedRectDistance(x, y, shape)) <= half,
        });
      }
    } else if (element === "circle") {
      const cx = number(element, attrs, "cx", 0);
      const cy = number(element, attrs, "cy", 0);
      const r = number(element, attrs, "r");
      if (fill) paints.push({ colour: fill, bounds: box(cx - r, cy - r, cx + r, cy + r), inside: (x, y) => Math.hypot(x - cx, y - cy) <= r });
      if (stroke) {
        const o = r + half;
        paints.push({
          colour: stroke,
          bounds: box(cx - o, cy - o, cx + o, cy + o),
          inside: (x, y) => Math.abs(Math.hypot(x - cx, y - cy) - r) <= half,
        });
      }
    } else {
      const subpaths = pathPoints(attrs.d ?? "");
      const points = subpaths.flatMap((s) => s.points);
      const xs = points.map((p) => p[0]);
      const ys = points.map((p) => p[1]);
      const bounds = box(Math.min(...xs), Math.min(...ys), Math.max(...xs), Math.max(...ys));
      if (fill) {
        const segments = segmentsOf(subpaths, true);
        paints.push({ colour: fill, bounds, inside: (x, y) => winding(x, y, segments) !== 0 });
      }
      if (stroke) {
        if (attrs["stroke-linecap"] !== "round" || attrs["stroke-linejoin"] !== "round") {
          throw new Error("a stroked <path> must set stroke-linecap and stroke-linejoin to round");
        }
        const segments = segmentsOf(subpaths, false).map((s) => ({
          s,
          b: box(Math.min(s[0], s[2]) - half, Math.min(s[1], s[3]) - half, Math.max(s[0], s[2]) + half, Math.max(s[1], s[3]) + half),
        }));
        paints.push({
          colour: stroke,
          bounds: box(bounds.x0 - half, bounds.y0 - half, bounds.x1 + half, bounds.y1 + half),
          inside: (x, y) => segments.some(({ s, b }) => x >= b.x0 && x <= b.x1 && y >= b.y0 && y <= b.y1 && segmentDistance(x, y, s) <= half),
        });
      }
    }
  }
  if (source.slice(at).trim() !== "") throw new Error("text after the drawing");
  if (!seenRoot || depth !== 0) throw new Error("the drawing must be one closed <svg>");
  return { size, paints };
}

// ---- Drawing ----

/**
 * Draws a parsed drawing on a size x size canvas, leaving inset (a share of
 * the width) clear on each side. Returns RGBA pixels, row by row.
 */
export function render(drawing, size, inset = 0) {
  const pixels = Buffer.alloc(size * size * 4);
  const offset = inset * size;
  const scale = (size - 2 * offset) / drawing.size;
  const n = size <= 64 ? 8 : size <= 256 ? 6 : 4; // samples per axis
  const total = n * n;
  for (let py = 0; py < size; py++) {
    const vy0 = (py - offset) / scale;
    const vy1 = (py + 1 - offset) / scale;
    for (let px = 0; px < size; px++) {
      const vx0 = (px - offset) / scale;
      const vx1 = (px + 1 - offset) / scale;
      const near = drawing.paints.filter((p) => p.bounds.x1 >= vx0 && p.bounds.x0 <= vx1 && p.bounds.y1 >= vy0 && p.bounds.y0 <= vy1);
      if (near.length === 0) continue;
      let covered = 0;
      const sum = [0, 0, 0];
      for (let sy = 0; sy < n; sy++) {
        const y = (py + (sy + 0.5) / n - offset) / scale;
        for (let sx = 0; sx < n; sx++) {
          const x = (px + (sx + 0.5) / n - offset) / scale;
          for (let k = near.length - 1; k >= 0; k--) {
            if (near[k].inside(x, y)) {
              covered++;
              for (let c = 0; c < 3; c++) sum[c] += near[k].colour[c];
              break;
            }
          }
        }
      }
      if (covered === 0) continue;
      const o = (py * size + px) * 4;
      for (let c = 0; c < 3; c++) pixels[o + c] = Math.round(sum[c] / covered);
      pixels[o + 3] = Math.round((255 * covered) / total);
    }
  }
  return pixels;
}

// ---- Files ----

const CRC_TABLE = (() => {
  const table = new Uint32Array(256);
  for (let n = 0; n < 256; n++) {
    let c = n;
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    table[n] = c >>> 0;
  }
  return table;
})();

function crc32(buf) {
  let c = 0xffffffff;
  for (const byte of buf) c = CRC_TABLE[(c ^ byte) & 0xff] ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
}

function chunk(type, data) {
  const length = Buffer.alloc(4);
  length.writeUInt32BE(data.length);
  const body = Buffer.concat([Buffer.from(type, "ascii"), data]);
  const crc = Buffer.alloc(4);
  crc.writeUInt32BE(crc32(body));
  return Buffer.concat([length, body, crc]);
}

/** A PNG file of size x size RGBA pixels: 8-bit, no interlacing. */
export function encodePng(pixels, size) {
  const header = Buffer.alloc(13);
  header.writeUInt32BE(size, 0);
  header.writeUInt32BE(size, 4);
  header[8] = 8; // bit depth
  header[9] = 6; // RGBA
  const rows = Buffer.alloc(size * (size * 4 + 1));
  for (let y = 0; y < size; y++) {
    // Each row starts with filter type 0, none.
    pixels.copy(rows, y * (size * 4 + 1) + 1, y * size * 4, (y + 1) * size * 4);
  }
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk("IHDR", header),
    chunk("IDAT", deflateSync(rows, { level: 9 })),
    chunk("IEND", Buffer.alloc(0)),
  ]);
}

/** An .icns file holding the given [type, PNG] entries in order. */
export function encodeIcns(entries) {
  const parts = entries.map(([type, png]) => {
    const head = Buffer.alloc(8);
    head.write(type, 0, "ascii");
    head.writeUInt32BE(png.length + 8, 4);
    return Buffer.concat([head, png]);
  });
  const head = Buffer.alloc(8);
  head.write("icns", 0, "ascii");
  head.writeUInt32BE(8 + parts.reduce((n, p) => n + p.length, 0), 4);
  return Buffer.concat([head, ...parts]);
}

/** Reads both committed drawings. */
export function readDrawings() {
  return { full: parseSvg(readFileSync(FULL_SVG, "utf8")), small: parseSvg(readFileSync(SMALL_SVG, "utf8")) };
}

/** The drawing used at a size. */
export function drawingFor(drawings, size) {
  return size < SMALL_BELOW ? drawings.small : drawings.full;
}

/** Writes dist/icons/<n>x<n>.png and dist/bunki.icns under dist. */
export function writeIcons(dist) {
  const drawings = readDrawings();
  mkdirSync(join(dist, "icons"), { recursive: true });
  for (const size of LINUX_SIZES) {
    writeFileSync(join(dist, "icons", `${size}x${size}.png`), encodePng(render(drawingFor(drawings, size), size), size));
  }
  const mac = new Map();
  const entries = ICNS_ENTRIES.map(([type, size]) => {
    if (!mac.has(size)) mac.set(size, encodePng(render(drawingFor(drawings, size), size, MAC_INSET), size));
    return [type, mac.get(size)];
  });
  writeFileSync(join(dist, "bunki.icns"), encodeIcns(entries));
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  if (process.argv.length !== 3) {
    console.error("usage: node scripts/make-icon.mjs <dist folder>");
    process.exit(2);
  }
  writeIcons(process.argv[2]);
}
