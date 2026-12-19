// render.mjs rasterizes the civ icon SVG sources into the committed PNG
// frames under assets/icon/png. scripts/rsrc packs those frames into the
// .ico and the .syso linked into civ.exe, so a build never needs this script:
// run it only after changing an SVG (`make icon`).
//
// Usage (from the repo root):
//   npm --prefix scripts/icon ci && node scripts/icon/render.mjs
import { Resvg } from '@resvg/resvg-js';
import { readFileSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

/** Maps each SVG source to the frame sizes (px) rendered from it. */
const SOURCES = [
  // The master's thin chevron smears below 24px, so small frames use the
  // bold variant (see assets/icon/civ-small.svg).
  { svg: 'civ-small.svg', sizes: [16, 20, 24] },
  { svg: 'civ.svg', sizes: [32, 48, 64, 256] },
];

const iconDir = join(dirname(fileURLToPath(import.meta.url)), '..', '..', 'assets', 'icon');
const pngDir = join(iconDir, 'png');

/**
 * Renders one SVG source at an exact pixel size.
 * @param {string} svg raw SVG markup
 * @param {number} size frame edge length in pixels
 * @returns {Buffer} PNG bytes
 */
function renderFrame(svg, size) {
  return new Resvg(svg, { fitTo: { mode: 'width', value: size } }).render().asPng();
}

let count = 0;
for (const { svg, sizes } of SOURCES) {
  const markup = readFileSync(join(iconDir, svg), 'utf8');
  for (const size of sizes) {
    writeFileSync(join(pngDir, `civ-${size}.png`), renderFrame(markup, size));
    count += 1;
  }
}
console.log(`rendered ${count} frames -> ${pngDir}`);
