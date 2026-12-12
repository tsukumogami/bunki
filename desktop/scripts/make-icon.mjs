// Draws bunki's icon, a plain geometric mark, as a 512x512 PNG: a rounded
// square in deep teal holding a white stem that forks into two branches, with
// a round node at each of the three ends. bunki means "branch" or "fork",
// which is what the mark shows. Nothing is taken from another logo or image
// file; every pixel comes from the shapes below, so the same script always
// writes the same bytes.
//
// build.mjs runs it into dist/icons/512x512.png, where electron-builder.yml's
// linux.icon finds it, and the Linux tarball ships it as bunki.png.
//
// Usage: node scripts/make-icon.mjs <out.png>
import { mkdirSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { deflateSync } from "node:zlib";

export const SIZE = 512;

const BACKGROUND = [0x1f, 0x4e, 0x5f];
const MARK = [0xff, 0xff, 0xff];

// Shapes in pixel coordinates.
const CORNER = 104;
const STROKE = 22; // half the line width
const NODE = 40; // node radius
const fork = [256, 286];
const ends = [
  [256, 418],
  [150, 150],
  [362, 150],
];

function roundedSquareDistance(x, y) {
  // Signed distance to a square filling the canvas with rounded corners.
  const half = SIZE / 2;
  const qx = Math.abs(x - half) - (half - CORNER);
  const qy = Math.abs(y - half) - (half - CORNER);
  const outside = Math.hypot(Math.max(qx, 0), Math.max(qy, 0));
  return outside + Math.min(Math.max(qx, qy), 0) - CORNER;
}

function segmentDistance(x, y, [ax, ay], [bx, by]) {
  const dx = bx - ax;
  const dy = by - ay;
  const t = Math.max(0, Math.min(1, ((x - ax) * dx + (y - ay) * dy) / (dx * dx + dy * dy)));
  return Math.hypot(x - (ax + t * dx), y - (ay + t * dy));
}

function inMark(x, y) {
  for (const end of ends) {
    if (segmentDistance(x, y, fork, end) <= STROKE) return true;
    if (Math.hypot(x - end[0], y - end[1]) <= NODE) return true;
  }
  return false;
}

/** The icon's pixels, RGBA, row by row. */
export function drawIcon() {
  const pixels = Buffer.alloc(SIZE * SIZE * 4);
  const samples = 4; // per axis, for smooth edges
  for (let py = 0; py < SIZE; py++) {
    for (let px = 0; px < SIZE; px++) {
      let inside = 0;
      let mark = 0;
      for (let sy = 0; sy < samples; sy++) {
        for (let sx = 0; sx < samples; sx++) {
          const x = px + (sx + 0.5) / samples;
          const y = py + (sy + 0.5) / samples;
          if (roundedSquareDistance(x, y) <= 0) {
            inside++;
            if (inMark(x, y)) mark++;
          }
        }
      }
      const o = (py * SIZE + px) * 4;
      if (inside === 0) continue;
      const m = mark / inside;
      for (let c = 0; c < 3; c++) {
        pixels[o + c] = Math.round(BACKGROUND[c] * (1 - m) + MARK[c] * m);
      }
      pixels[o + 3] = Math.round((255 * inside) / (samples * samples));
    }
  }
  return pixels;
}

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

/** A PNG file holding the icon: 8-bit RGBA, no interlacing. */
export function encodePng(pixels) {
  const header = Buffer.alloc(13);
  header.writeUInt32BE(SIZE, 0);
  header.writeUInt32BE(SIZE, 4);
  header[8] = 8; // bit depth
  header[9] = 6; // RGBA
  const rows = Buffer.alloc(SIZE * (SIZE * 4 + 1));
  for (let y = 0; y < SIZE; y++) {
    // Each row starts with filter type 0, none.
    pixels.copy(rows, y * (SIZE * 4 + 1) + 1, y * SIZE * 4, (y + 1) * SIZE * 4);
  }
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk("IHDR", header),
    chunk("IDAT", deflateSync(rows, { level: 9 })),
    chunk("IEND", Buffer.alloc(0)),
  ]);
}

/** Writes the icon to out, making its folder. */
export function writeIcon(out) {
  mkdirSync(dirname(out), { recursive: true });
  writeFileSync(out, encodePng(drawIcon()));
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  if (process.argv.length !== 3) {
    console.error("usage: node scripts/make-icon.mjs <out.png>");
    process.exit(2);
  }
  writeIcon(process.argv[2]);
}
