// Draws the contour map behind the hero and the install section: the world
// Huginn flies over, seen from above. Deterministic (seeded), so the committed
// SVG only changes when this script does.
//
//   node scripts/contours.mjs > src/assets/contours.svg
const W = 1600;
const H = 900;
const CELL = 10; // divides W and H
const LEVELS = 14;

// Small seeded PRNG (mulberry32).
function rng(seed) {
  return () => {
    seed |= 0;
    seed = (seed + 0x6d2b79f5) | 0;
    let t = Math.imul(seed ^ (seed >>> 15), 1 | seed);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}
const rand = rng(20261211);

// Terrain: a few soft hills plus low-frequency value noise.
const hills = Array.from({ length: 7 }, () => ({
  x: rand() * W,
  y: rand() * H,
  r: 180 + rand() * 320,
  h: 0.5 + rand() * 0.8,
}));
const G = 9;
const grid = Array.from({ length: G * G }, () => rand());
const smooth = (t) => t * t * (3 - 2 * t);
function noise(x, y) {
  const gx = (x / W) * (G - 2);
  const gy = (y / H) * (G - 2);
  const x0 = Math.min(Math.floor(gx), G - 2);
  const y0 = Math.min(Math.floor(gy), G - 2);
  const tx = smooth(gx - x0);
  const ty = smooth(gy - y0);
  const v = (i, j) => grid[(y0 + j) * G + (x0 + i)];
  return (v(0, 0) * (1 - tx) + v(1, 0) * tx) * (1 - ty) + (v(0, 1) * (1 - tx) + v(1, 1) * tx) * ty;
}
function height(x, y) {
  let z = noise(x, y) * 0.9;
  for (const h of hills) z += h.h * Math.exp(-((x - h.x) ** 2 + (y - h.y) ** 2) / (2 * h.r * h.r));
  return z;
}

const cols = Math.floor(W / CELL) + 1;
const rows = Math.floor(H / CELL) + 1;
const z = new Float64Array(cols * rows);
let min = Infinity;
let max = -Infinity;
for (let j = 0; j < rows; j++) {
  for (let i = 0; i < cols; i++) {
    const v = height(i * CELL, j * CELL);
    z[j * cols + i] = v;
    min = Math.min(min, v);
    max = Math.max(max, v);
  }
}

// Marching squares for one level; returns segments as [[x,y],[x,y]].
function segments(level) {
  const out = [];
  const lerp = (a, b, va, vb) => a + ((level - va) / (vb - va)) * (b - a);
  for (let j = 0; j < rows - 1; j++) {
    for (let i = 0; i < cols - 1; i++) {
      const a = z[j * cols + i];
      const b = z[j * cols + i + 1];
      const c = z[(j + 1) * cols + i + 1];
      const d = z[(j + 1) * cols + i];
      const x = i * CELL;
      const y = j * CELL;
      const top = [lerp(x, x + CELL, a, b), y];
      const right = [x + CELL, lerp(y, y + CELL, b, c)];
      const bottom = [lerp(x, x + CELL, d, c), y + CELL];
      const left = [x, lerp(y, y + CELL, a, d)];
      const k = (a > level ? 8 : 0) | (b > level ? 4 : 0) | (c > level ? 2 : 0) | (d > level ? 1 : 0);
      const table = {
        1: [[left, bottom]], 2: [[bottom, right]], 3: [[left, right]], 4: [[top, right]],
        5: [[left, top], [bottom, right]], 6: [[top, bottom]], 7: [[left, top]], 8: [[left, top]],
        9: [[top, bottom]], 10: [[left, bottom], [top, right]], 11: [[top, right]], 12: [[left, right]],
        13: [[bottom, right]], 14: [[left, bottom]],
      }[k];
      if (table) out.push(...table);
    }
  }
  return out;
}

// Joins segments that share end points into polylines.
function chain(segs) {
  const key = (p) => `${p[0].toFixed(2)},${p[1].toFixed(2)}`;
  const ends = new Map();
  segs.forEach((s, n) => {
    for (const p of s) {
      const k = key(p);
      if (!ends.has(k)) ends.set(k, []);
      ends.get(k).push(n);
    }
  });
  const used = new Uint8Array(segs.length);
  const lines = [];
  for (let n = 0; n < segs.length; n++) {
    if (used[n]) continue;
    used[n] = 1;
    const line = [...segs[n]];
    for (const forward of [true, false]) {
      for (;;) {
        const tip = forward ? line[line.length - 1] : line[0];
        const next = (ends.get(key(tip)) ?? []).find((m) => !used[m]);
        if (next === undefined) break;
        used[next] = 1;
        const [p, q] = segs[next];
        const other = key(p) === key(tip) ? q : p;
        if (forward) line.push(other);
        else line.unshift(other);
      }
    }
    if (line.length > 6) lines.push(line);
  }
  return lines;
}

const fmt = (n) => Math.round(n * 10) / 10;
const paths = [];
for (let l = 1; l <= LEVELS; l++) {
  const level = min + ((max - min) * l) / (LEVELS + 1);
  for (const line of chain(segments(level))) {
    const d = line.map((p, i) => `${i ? 'L' : 'M'}${fmt(p[0])} ${fmt(p[1])}`).join('');
    // Every fifth line is an index contour, drawn a little stronger.
    paths.push(`<path d="${d}"${l % 5 === 0 ? ' class="i"' : ''}/>`);
  }
}

process.stdout.write(
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${W} ${H}" preserveAspectRatio="xMidYMid slice" fill="none" stroke="currentColor" stroke-width="1" vector-effect="non-scaling-stroke">\n` +
    `<style>path{vector-effect:non-scaling-stroke}.i{stroke-width:1.6}</style>\n` +
    paths.join('\n') +
    '\n</svg>\n',
);
