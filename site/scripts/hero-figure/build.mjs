// The hero figure: an inspection bench for commits. A crate (the commit)
// drops from a hopper onto a belt, passes a scanner (Gitleaks, at commit),
// a test press (your project's checks, at push) and a sliding gate with a
// complexity gauge (the quality gate), and only then goes into the origin
// box. The raven sits on the gate.
//
//   node scripts/hero-figure/build.mjs
//
// writes src/data/hero-figure.json: the static SVG (built with the anatomy
// kit, MIT, kit/LICENSE) and the numbers the live code needs.
import { writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import * as k from './kit/iso-kit.mjs';
import { STOP, GATE_X, LIMIT } from '../../src/scripts/hero-bench-model.ts';

const HERE = dirname(fileURLToPath(import.meta.url));
const OUT = join(HERE, '../../src/data/hero-figure.json');

const WIDTH = 640;
const HEIGHT = 400;

// ---- World plan (units ≈ px of the real thing; z up) ----
const PLATE = { x: -196, y: -66, w: 392, d: 132, r: 9 };
const PLATE_H = 10;
const FOOT_H = 5;

const RAIL_X = [-160, 160];
const RAIL_Z = [12, 24];
const BELT = { x: -156, y: -22, w: 312, d: 44, r: 3 };
const BELT_TOP = 20;
const SLAT_GAP = 10;

const CRATE = { x: -15, y: -13, w: 30, d: 26, r: 2.5 };
const CRATE_TOP = 40;
const LID = { x: -16.2, y: -14.2, w: 32.4, d: 28.4, r: 3 };
const LID_TOP = 43;


const SCAN_X = -70;
const PRESS_X = 0;
const PRESS_STROKE = 14;
const PANEL_LIFT = 38;
const GAUGE = [108, 46];
const GAUGE_R = 15;
const GAUGE_Z = 40;
const GAUGE_TOP = GAUGE_Z + 8;
// The gauge reads complexity per function, 0 to 20; the limit is 12.
const GAUGE_MAX = 20;
const GAUGE_FROM = -Math.PI * 0.75;
const GAUGE_SPAN = Math.PI * 1.5;

const ORIGIN = { x: 162, y: -32, w: 30, d: 64, r: 3 };
const ORIGIN_H = 62;
const HOPPER_X = STOP.start;

const P = k.fitProjection(
  [...k.boxCorners(PLATE, -PLATE_H - FOOT_H, 0), [GATE_X, 0, 132], [HOPPER_X, 0, 112], [ORIGIN.x + ORIGIN.w, 0, 92]],
  WIDTH,
  HEIGHT,
  { pad: 18, azimuth: 58 },
);

const at = (p) => k.iso(p, P);
const S = (paths, style) => k.solidSvg(paths, style);
const L = (d, style) => k.lineSvg(d, style);
const D = (points, style) => k.dotsSvg(points, style);
const halo = (plan, z, h, blur = 9) => `<path class="iso-halo" d="${k.haloOf(plan, z, h, P)}" style="filter:blur(${blur}px)"/>`;
const box = (x, y, w, d, r = 1) => ({ x, y, w, d, r });
const g = (part, body, extra = '') => `<g data-part="${part}"${extra}>${body}</g>`;

// ---- Base plate ----
function plate() {
  const out = [halo(PLATE, -PLATE_H - FOOT_H, PLATE_H)];
  const feet = k.corners(PLATE, 22).sort((a, b) => k.depthOf([...a, 0], P) - k.depthOf([...b, 0], P));
  for (const [x, y] of feet) {
    out.push(S(k.cylinder(x, y, 7.5, -PLATE_H - FOOT_H, 1.6, P, 28), { tone: 'lo' }));
    out.push(S(k.cylinder(x, y, 5.6, -PLATE_H - FOOT_H + 1.6, FOOT_H - 1.6, P, 28), { tone: 'mid' }));
  }
  out.push(S(k.slabOf(PLATE, -PLATE_H, PLATE_H, P, 8, 1.6), { tone: 'mid', inner: L(k.sideSeam(PLATE, -4, P, 8), { tone: 'faint' }) }));
  out.push(L(k.planOutline(k.insetPlan(PLATE, 5), 0, P), { tone: 'lo' }));
  const screws = k.corners(PLATE, 10);
  out.push(L(screws.map(([x, y]) => k.ring(x, y, 2.2, 0, P, 16)).join(''), { tone: 'lo' }));
  out.push(D(screws.map(([x, y]) => at([x, y, 0])), { size: 0.5 }));
  // Ruler strip along the front edge, ticks hanging from its back edge.
  const strip = box(-120, PLATE.y + PLATE.d - 14, 250, 7, 1);
  out.push(S(k.slabOf(strip, 0, 0.6, P, 3), { tone: 'lo', crease: 'none' }));
  const t = k.topTicks(strip.x + 4, strip.x + strip.w - 4, 5, 5, strip.y, 0.6, [2, 3.6], P);
  out.push(L(t.minor, { tone: 'lo' }), L(t.major, { tone: 'mid' }));
  out.push(D([at([strip.x + 2, strip.y + 3.5, 0.6]), at([strip.x + strip.w - 2, strip.y + 3.5, 0.6])], { size: 0.45 }));
  // Label plate, front left, with three rule lines.
  const label = box(-184, 30, 44, 22, 2);
  out.push(S(k.slabOf(label, 0, 0.8, P, 4), { tone: 'lo' }));
  out.push(L(k.planOutline(k.insetPlan(label, 1.6), 0.8, P), { tone: 'faint' }));
  [[0.3, 0.75], [0.5, 0.55], [0.7, 0.65]].forEach(([f, len]) => {
    const y = label.y + label.d * f;
    out.push(L(k.lineOnTop([label.x + 5, y], [label.x + 5 + (label.w - 10) * len, y], 0.8, P), { tone: 'lo', free: true }));
  });
  out.push(D([at([label.x + label.w - 3.5, label.y + 3.5, 0.8]), at([label.x + label.w - 3.5, label.y + label.d - 3.5, 0.8])], { size: 0.4 }));
  return out.join('');
}

// ---- Conveyor ----
const legPlans = (y) => [-150, -60, 60, 150].map((x) => box(x - 3, y, 6, 6, 1));
function conveyorBack() {
  const out = [];
  for (const p of legPlans(-29)) out.push(S(k.slabOf(p, 0, RAIL_Z[0], P, 2), { tone: 'mid' }));
  const rail = box(RAIL_X[0], -30, RAIL_X[1] - RAIL_X[0], 6, 1);
  out.push(S(k.slabOf(rail, RAIL_Z[0], RAIL_Z[1] - RAIL_Z[0], P, 3, 0.4), { tone: 'mid' }));
  out.push(S(k.slabOf(BELT, RAIL_Z[0], BELT_TOP - RAIL_Z[0], P, 3, 0.4), { tone: 'lo', crease: 'faint' }));
  return out.join('');
}
// The slats: lines across the belt top, edge to edge, shifted as it runs.
function slatsAt(offset) {
  const out = [];
  const from = BELT.x + 4;
  const to = BELT.x + BELT.w - 4;
  const phase = ((offset % SLAT_GAP) + SLAT_GAP) % SLAT_GAP;
  for (let x = from + phase; x <= to; x += SLAT_GAP) out.push(k.lineOnTop([x, BELT.y], [x, BELT.y + BELT.d], BELT_TOP, P));
  return out.join('');
}
function conveyorFront() {
  const out = [];
  const rail = box(RAIL_X[0], 24, RAIL_X[1] - RAIL_X[0], 6, 1);
  for (const p of legPlans(23)) out.push(S(k.slabOf(p, 0, RAIL_Z[0], P, 2), { tone: 'mid' }));
  // Roller axles: bores on the rail's outer face, with their bolt.
  const axles = [-150, -110, -70, -30, 10, 50, 90, 130, 150].map((x) => k.sideRing([x, 30, 18], 2.2, 'y', P, 16)).join('');
  out.push(S(k.slabOf(rail, RAIL_Z[0], RAIL_Z[1] - RAIL_Z[0], P, 3, 0.4), { tone: 'mid', inner: L(axles, { tone: 'lo' }) }));
  out.push(D([-150, -110, -70, -30, 10, 50, 90, 130, 150].map((x) => at([x, 30, 18])), { size: 0.45 }));
  // End caps over the drums at both ends.
  for (const x of RAIL_X) {
    const cap = box(x - (x < 0 ? 4 : 0), -30, 4, 60, 1.5);
    out.push(S(k.slabOf(cap, RAIL_Z[0] - 2, RAIL_Z[1] - RAIL_Z[0] + 4, P, 3, 0.4), { tone: 'mid' }));
    out.push(D([at([cap.x + 2, -24, RAIL_Z[1] + 2]), at([cap.x + 2, 24, RAIL_Z[1] + 2])], { size: 0.45 }));
  }
  return out.join('');
}

// ---- The crate: the commit ----
function crate() {
  const out = [halo(k.insetPlan(CRATE, 2), BELT_TOP, 0.1, 4)];
  const bands = [26, 34].map((z) => k.sideSeam(CRATE, z, P, 3)).join('');
  out.push(S(k.slabOf(CRATE, BELT_TOP, CRATE_TOP - BELT_TOP, P, 3, 0.5), { tone: 'hi', lit: true, inner: L(bands, { tone: 'lo' }) }));
  out.push(S(k.slabOf(LID, CRATE_TOP, LID_TOP - CRATE_TOP, P, 3, 0.5), { tone: 'hi', lit: true }));
  // Shipping label on the lid: a plate and three rule lines.
  const label = box(-9, -7, 18, 14, 1);
  out.push(L(k.planOutline(label, LID_TOP, P, 3), { tone: 'mid' }));
  [[0.3, 0.8], [0.5, 0.55], [0.7, 0.7]].forEach(([f, len]) => {
    const y = label.y + label.d * f;
    out.push(L(k.lineOnTop([label.x + 3, y], [label.x + 3 + (label.w - 6) * len, y], LID_TOP, P), { tone: 'mid', free: true }));
  });
  out.push(D(k.corners(LID, 2.4).map(([x, y]) => at([x, y, LID_TOP])), { size: 0.45, tone: 'hi' }));
  return out.join('');
}

// ---- Hopper over the start: where new commits come from ----
function hopperBack() {
  const out = [];
  const post = box(HOPPER_X - 4, -52, 8, 8, 1.5);
  out.push(S(k.slabOf(box(HOPPER_X - 8, -56, 16, 16, 2), 0, 4, P, 3, 0.4), { tone: 'mid' }));
  out.push(S(k.slabOf(post, 4, 104, P, 3, 0.4), { tone: 'mid', inner: L([40, 76].map((z) => k.sideSeam(post, z, P, 3)).join(''), { tone: 'faint' }) }));
  out.push(D([at([HOPPER_X - 5, -50, 4]), at([HOPPER_X + 5, -42, 4])], { size: 0.45 }));
  return out.join('');
}
function hopperFront() {
  const out = [];
  const arm = box(HOPPER_X - 3, -52, 6, 36, 1);
  out.push(S(k.slabOf(arm, 100, 6, P, 3, 0.4), { tone: 'mid' }));
  const shell = box(HOPPER_X - 19, -19, 38, 38, 3);
  const mouth = box(HOPPER_X - 17, -17, 34, 34, 2);
  const neck = box(HOPPER_X - 17, -17, 34, 34, 2);
  out.push(S(k.slabOf(neck, 76, 8, P, 4, 0.4), { tone: 'mid' }));
  out.push(S(k.slabOf(shell, 84, 24, P, 4, 0.6), { tone: 'mid', inner: L(k.sideSeam(shell, 96, P, 4), { tone: 'faint' }) }));
  out.push(L(k.planOutline(mouth, 108, P, 3), { tone: 'lo' }));
  out.push(D(k.corners(shell, 2.6).map(([x, y]) => at([x, y, 108])), { size: 0.45 }));
  return out.join('');
}

// ---- Station 1: the secrets scanner (git commit) ----
function scannerBack() {
  const post = box(SCAN_X - 4, -44, 8, 8, 1.5);
  return S(k.slabOf(post, 0, 76, P, 3, 0.4), { tone: 'mid', inner: L(k.sideSeam(post, 30, P, 3), { tone: 'faint' }) });
}
function scannerFront() {
  const out = [];
  const post = box(SCAN_X - 4, 36, 8, 8, 1.5);
  out.push(S(k.slabOf(post, 0, 76, P, 3, 0.4), { tone: 'mid', inner: L(k.sideSeam(post, 30, P, 3), { tone: 'faint' }) }));
  const bar = box(SCAN_X - 5, -44, 10, 88, 2);
  out.push(S(k.slabOf(bar, 76, 8, P, 3, 0.5), { tone: 'mid' }));
  out.push(D([-38, -20, 20, 38].map((y) => at([SCAN_X, y, 84])), { size: 0.45 }));
  // Head: housing, collar, lens.
  out.push(S(k.cylinder(SCAN_X, 0, 9, 62, 14, P, 40, 0.5), { tone: 'mid', inner: L(k.sideArc(SCAN_X, 0, 9, 69, P, 24), { tone: 'faint' }) }));
  out.push(L(k.knurl(SCAN_X, 0, 9, 70, 75, 30, P), { tone: 'lo' }));
  out.push(S(k.cylinder(SCAN_X, 0, 6.5, 58, 4, P, 32), { tone: 'mid' }));
  out.push(g('scan-lens', S(k.cylinder(SCAN_X, 0, 4.5, 55, 3, P, 28), { tone: 'hi' })));
  return out.join('');
}
// The light curtain from the lens to the belt, shown while scanning.
function scanCurtain() {
  const lines = [-3, -1.5, 0, 1.5, 3].map((dy) => k.segment([SCAN_X, dy, 55], [SCAN_X, dy * 5, BELT_TOP], P)).join('');
  return g('scan-beam', L(lines, { tone: 'lit' }), ' opacity="0"');
}

// ---- Station 2: the test press (git push) ----
function pressBack() {
  const out = [];
  out.push(S(k.slabOf(box(PRESS_X - 13, -60, 26, 18, 2), 0, 8, P, 3, 0.5), { tone: 'mid' }));
  out.push(D([at([PRESS_X - 9, -56, 8]), at([PRESS_X + 9, -56, 8])], { size: 0.45 }));
  const column = box(PRESS_X - 8, -57, 16, 12, 2);
  out.push(S(k.slabOf(column, 8, 92, P, 3, 0.5), { tone: 'mid', inner: L([36, 64].map((z) => k.sideSeam(column, z, P, 3)).join(''), { tone: 'faint' }) }));
  return out.join('');
}
function pressRam() {
  // Built at rest; moved down along z by the live code.
  const out = [];
  out.push(S(k.cylinder(PRESS_X, 0, 2.6, 62, 26, P, 20), { tone: 'hi', crease: 'none' }));
  out.push(S(k.cylinder(PRESS_X, 0, 8, 58, 4, P, 36, 0.4), { tone: 'mid' }));
  out.push(L(k.knurl(PRESS_X, 0, 8, 58, 62, 28, P, 0.3), { tone: 'lo' }));
  return out.join('');
}
function pressFront() {
  const out = [];
  const housing = [PRESS_X, 0];
  out.push(S(k.cylinder(housing[0], housing[1], 10, 72, 18, P, 40, 0.5), { tone: 'mid', inner: L(k.sideArc(PRESS_X, 0, 10, 80, P, 24), { tone: 'faint' }) }));
  out.push(L(k.ring(PRESS_X, 0, 3.2, 72, P, 16), { tone: 'lo' }));
  const arm = box(PRESS_X - 9, -57, 18, 67, 2);
  out.push(S(k.slabOf(arm, 90, 10, P, 3, 0.5), { tone: 'mid' }));
  out.push(D([-50, -36, 2].map((y) => at([PRESS_X, y, 100])), { size: 0.45 }));
  // A small pressure gauge on the arm's front.
  const gx = PRESS_X;
  out.push(S(k.cylinder(gx + 5, -10, 3.6, 100, 2, P, 24), { tone: 'hi', crease: 'lo' }));
  out.push(L(k.lineOnTop([gx + 5, -10], [gx + 7.4, -11.6], 102, P), { tone: 'mid', free: 'end' }));
  return out.join('');
}

// ---- Station 3: the quality gate ----
function gateBack() {
  const out = [];
  const post = box(GATE_X - 4, -44, 8, 8, 1.5);
  out.push(S(k.slabOf(post, 0, 100, P, 3, 0.4), { tone: 'mid', inner: L(k.sideSeam(post, 40, P, 3), { tone: 'faint' }) }));
  out.push(S(k.slabOf(box(GATE_X - 2, -36, 4, 3, 0.6), 24, 76, P, 2), { tone: 'lo', crease: 'none' }));
  return out.join('');
}
// The panel, built closed; the live code lifts it.
function gatePanel() {
  const panel = box(GATE_X - 2, -33, 4, 66, 1);
  const ribs = [32, 40, 48, 56].map((z) => k.segment([GATE_X + 2, -33, z], [GATE_X + 2, 33, z], P)).join('');
  return S(k.slabOf(panel, 26, 36, P, 2, 0.4), { tone: 'hi', crease: 'lo', inner: L(ribs, { tone: 'lo' }) });
}
function gateFront() {
  const out = [];
  out.push(S(k.slabOf(box(GATE_X - 2, 33, 4, 3, 0.6), 24, 76, P, 2), { tone: 'lo', crease: 'none' }));
  const post = box(GATE_X - 4, 36, 8, 8, 1.5);
  out.push(S(k.slabOf(post, 0, 100, P, 3, 0.4), { tone: 'mid', inner: L(k.sideSeam(post, 40, P, 3), { tone: 'faint' }) }));
  const beam = box(GATE_X - 5, -44, 10, 88, 2);
  out.push(S(k.slabOf(beam, 100, 8, P, 3, 0.5), { tone: 'mid' }));
  out.push(D([-38, 38].map((y) => at([GATE_X, y, 108])), { size: 0.45 }));
  return out.join('');
}
// The raven, cut from plate, perched on the beam. The brand symbol's path,
// laid in the vertical plane y = 0, with a back copy for its thickness.
const RAVEN =
  'M 238 76 Q 214 52 178 46 C 166 40 148 40 140 52 Q 132 62 130 74 L 80 128 L 26 178 L 20 192 L 34 192 L 88 162 C 114 176 152 176 172 154 Q 191 134 194 114 Q 196 103 201 97 L 237 78 Z M 160 60 H 172 V 72 H 160 Z';
const RAVEN_LEGS = 'M 124 166 H 133 V 204 H 124 Z M 146 160 H 155 V 204 H 146 Z';
function raven() {
  const s = 0.17;
  const placed = (y, cls) =>
    `<g transform="${k.sideMatrix([GATE_X, y], 108, P, 'left')} scale(${s}) translate(-140 -204)" class="${cls}"><path fill-rule="evenodd" d="${RAVEN}"/><path d="${RAVEN_LEGS}"/></g>`;
  return g('raven', placed(-1.4, 'raven-back') + placed(1.4, 'raven-front'));
}

// ---- Complexity gauge beside the gate ----
function gauge() {
  const out = [];
  const [x, y] = GAUGE;
  out.push(S(k.cylinder(x, y, 6, 0, 3, P, 28), { tone: 'lo' }));
  out.push(S(k.cylinder(x, y, 2.6, 3, GAUGE_Z - 3, P, 20), { tone: 'mid', crease: 'none', inner: L(k.sideArc(x, y, 2.6, 20, P, 12), { tone: 'faint' }) }));
  out.push(S(k.cylinder(x, y, GAUGE_R, GAUGE_Z, GAUGE_TOP - GAUGE_Z, P, 64, 0.8), { tone: 'hi', crease: 'lo' }));
  out.push(L(k.knurl(x, y, GAUGE_R, GAUGE_TOP - 3, GAUGE_TOP, 72, P, 0.3), { tone: 'lo' }));
  out.push(L(k.ring(x, y, GAUGE_R - 2, GAUGE_TOP, P, 64), { tone: 'lo' }));
  const t = k.radialTicks(x, y, GAUGE_R - 2, GAUGE_MAX, 5, GAUGE_TOP, [1.2, 2.6], P, GAUGE_FROM, GAUGE_SPAN);
  out.push(L(t.minor, { tone: 'lo' }), L(t.major, { tone: 'mid' }));
  // The limit, 12, marked in the failure colour, from the bezel inward.
  const a = GAUGE_FROM + (GAUGE_SPAN * LIMIT) / GAUGE_MAX;
  const r0 = GAUGE_R - 2;
  const r1 = GAUGE_R - 6.5;
  out.push(`<path class="iso-line hb-limit" d="${k.lineOnTop([x + Math.sin(a) * r0, y - Math.cos(a) * r0], [x + Math.sin(a) * r1, y - Math.cos(a) * r1], GAUGE_TOP, P)}" style="stroke-width:1.2" data-free="end"/>`);
  out.push(L(k.ring(x, y, 1.6, GAUGE_TOP, P, 16), { tone: 'mid' }));
  return out.join('');
}
const needleAt = (value) => {
  const a = GAUGE_FROM + (GAUGE_SPAN * Math.min(value, GAUGE_MAX)) / GAUGE_MAX;
  const [x, y] = GAUGE;
  return k.lineOnTop([x - Math.sin(a) * 3, y + Math.cos(a) * 3], [x + Math.sin(a) * (GAUGE_R - 4), y - Math.cos(a) * (GAUGE_R - 4)], GAUGE_TOP + 0.2, P);
};

// ---- The origin box: the remote ----
function origin() {
  const out = [halo(ORIGIN, 0, ORIGIN_H, 7)];
  const seam = k.sideSeam(ORIGIN, 50, P, 4);
  out.push(S(k.slabOf(ORIGIN, 0, ORIGIN_H, P, 4, 0.6), { tone: 'mid', inner: L(seam, { tone: 'faint' }) }));
  // Door on the front face (y = ORIGIN.y + d): a closed outline, a handle.
  const fy = ORIGIN.y + ORIGIN.d;
  const door = [[ORIGIN.x + 6, fy, 8], [ORIGIN.x + ORIGIN.w - 6, fy, 8], [ORIGIN.x + ORIGIN.w - 6, fy, 42], [ORIGIN.x + 6, fy, 42]];
  out.push(`<path class="iso-line" data-tone="lo" d="${k.pathOf(door.map((p) => at(p)), true)}"/>`);
  out.push(D([at([ORIGIN.x + ORIGIN.w - 10, fy, 25])], { size: 0.6, tone: 'hi' }));
  out.push(k.faceTextSvg(k.sideMatrix([ORIGIN.x + ORIGIN.w / 2, fy], 47.5, P, 'left'), 'origin', { size: 3.4, tone: 'mid', anchor: 'middle' }));
  out.push(D(k.corners(ORIGIN, 3).map(([x, y]) => at([x, y, ORIGIN_H])), { size: 0.45 }));
  // Antenna: a mast on a collar with a ball.
  const [ax, ay] = [ORIGIN.x + 22, ORIGIN.y + 14];
  out.push(S(k.cylinder(ax, ay, 3.4, ORIGIN_H, 3, P, 24), { tone: 'mid' }));
  out.push(S(k.cylinder(ax, ay, 1.1, ORIGIN_H + 3, 24, P, 12), { tone: 'mid', crease: 'none' }));
  out.push(g('origin-lamp', S(k.cylinder(ax, ay, 2.8, ORIGIN_H + 27, 3.2, P, 24), { tone: 'hi' })));
  return out.join('');
}

// Status lamps: one per station, on its top beam.
const LAMPS = {
  scan: [SCAN_X, 30, 84],
  press: [PRESS_X, -26, 100],
  gate: [GATE_X, 28, 108],
};
const lamp = (id) => {
  const [x, y, z] = LAMPS[id];
  return g(`lamp-${id}`, S(k.cylinder(x, y, 3.2, z, 1.4, P, 24), { tone: 'lo' }) + `<g class="hb-lamp">${S(k.cylinder(x, y, 2.4, z + 1.4, 2.6, P, 24), { tone: 'hi' })}</g>`, ` data-lamp="${id}"`);
};

const crateGroup = (slot) => `<g data-part="crate" data-slot="${slot}"${slot === 'b' ? ' display="none"' : ''}>${crate()}</g>`;

const svg = k.figureSvg({
  width: WIDTH,
  height: HEIGHT,
  className: 'hb-svg',
  label:
    'An inspection bench for commits. A crate drops from a hopper onto a belt and passes a scanner, a test press and a sliding gate with a complexity gauge before it can go into the box marked origin. A raven sits on the gate.',
  body: [
    plate(),
    hopperBack(),
    scannerBack(),
    pressBack(),
    gateBack(),
    conveyorBack(),
    `<g data-part="slats">${L(slatsAt(0), { tone: 'faint' })}</g>`,
    crateGroup('a'),
    `<g data-part="panel">${gatePanel()}</g>`,
    crateGroup('b'),
    conveyorFront(),
    scanCurtain(),
    scannerFront(),
    lamp('scan'),
    `<g data-part="ram">${pressRam()}</g>`,
    pressFront(),
    lamp('press'),
    gateFront(),
    lamp('gate'),
    raven(),
    hopperFront(),
    gauge(),
    `<path data-part="needle" class="iso-line" data-tone="lit" data-free="start" d="${needleAt(0)}" style="stroke-width:1.2"/>`,
    origin(),
  ],
});

// What the live code needs: the screen vector of one world unit on each
// axis, and the world numbers it moves things by.
const geom = {
  o: k.iso([0, 0, 0], P),
  ex: k.axisVector(P, [1, 0, 0]),
  ey: k.axisVector(P, [0, 1, 0]),
  ez: k.axisVector(P, [0, 0, 1]),
  pressStroke: PRESS_STROKE,
  panelLift: PANEL_LIFT,
  slats: { gap: SLAT_GAP, from: BELT.x + 4, to: BELT.x + BELT.w - 4, y0: BELT.y, y1: BELT.y + BELT.d, z: BELT_TOP },
  gauge: { x: GAUGE[0], y: GAUGE[1], r: GAUGE_R, z: GAUGE_TOP + 0.2, from: GAUGE_FROM, span: GAUGE_SPAN, max: GAUGE_MAX },
};

writeFileSync(OUT, JSON.stringify({ svg, geom }) + '\n');
console.log('wrote', OUT, Math.round(svg.length / 1024) + ' KB');
