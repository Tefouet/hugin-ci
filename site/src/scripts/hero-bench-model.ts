// The hero bench as a pure model: where the crate (one commit) is at time t
// of each run, and what every station shows. The runs are the recorded
// demos: a leaked token stopped at commit, a failing test and a complexity
// of 15 > 12 stopped at push, then a clean push that reaches origin.

export type Station = 'scan' | 'press' | 'gate';
export type Lamp = 'off' | 'run' | 'ok' | 'fail';
export type Step = 'scan' | 'scan-fail' | 'press' | 'press-fail' | 'gate' | 'gate-fail' | 'pass';

export interface Scene {
  id: 'secret' | 'test' | 'complexity' | 'pass';
  failsAt: Station | null;
  /** What the gauge reads: the highest complexity among changed functions. */
  complexity: number;
  duration: number;
}

export interface Pose {
  x: number;
  z: number;
  opacity: number;
  beam: number;
  ram: number;
  panel: number;
  needle: number;
  lamps: Record<Station | 'origin', Lamp>;
  step: Step;
}

/** Crate centre x at each stop, in the figure's world units. */
export const STOP = { start: -128, scan: -70, press: 0, gate: 40, origin: 186 } as const;
export const GATE_X = 70;
/** hugin-ci's default complexity limit per function. */
export const LIMIT = 12;
const DROP = 70;

// Seconds. Every run shares the same clock until it fails.
const T = {
  land: 0.8,
  atScan: 2.0,
  scanned: 3.0,
  leaveScan: 3.2,
  atPress: 4.2,
  pressed: 5.4,
  leavePress: 5.6,
  atGate: 6.4,
  read: 7.4,
  open: 8.0,
  atOrigin: 9.6,
};
const HOLD = 0.6;
const BACK = 1.6;
const REST = 0.4;

const failEnd = (verdict: number) => verdict + HOLD + BACK + REST;

export const SCENES: Scene[] = [
  { id: 'secret', failsAt: 'scan', complexity: 0, duration: failEnd(T.scanned) },
  { id: 'test', failsAt: 'press', complexity: 0, duration: failEnd(T.pressed) },
  { id: 'complexity', failsAt: 'gate', complexity: 15, duration: failEnd(T.read) },
  { id: 'pass', failsAt: null, complexity: 9, duration: 11 },
];

export const CYCLE = SCENES.reduce((sum, s) => sum + s.duration, 0);

const clamp = (v: number, lo = 0, hi = 1) => Math.min(hi, Math.max(lo, v));
const span = (t: number, a: number, b: number) => clamp((t - a) / (b - a));
const ease = (p: number) => (p < 0.5 ? 4 * p * p * p : 1 - (-2 * p + 2) ** 3 / 2);
const out = (p: number) => 1 - (1 - p) ** 3;
const lerp = (a: number, b: number, p: number) => a + (b - a) * p;

function travel(t: number, legs: [number, number, number][], from: number) {
  let x = from;
  for (const [a, b, to] of legs) {
    if (t >= a) x = lerp(x, to, ease(span(t, a, b)));
  }
  return x;
}

const verdictOf = (failsAt: Station | null): number =>
  failsAt === 'scan' ? T.scanned : failsAt === 'press' ? T.pressed : T.read;

const reaches = (scene: Scene, station: Station): boolean => {
  const order: Station[] = ['scan', 'press', 'gate'];
  return !scene.failsAt || order.indexOf(station) <= order.indexOf(scene.failsAt);
};

/** Where the crate is: falls out of the hopper under gravity, rides the belt
 *  from stop to stop, and on a failure goes back and fades. */
function crateAt(scene: Scene, t: number) {
  const fall = span(t, 0, T.land);
  const legs: [number, number, number][] = [[T.land, T.atScan, STOP.scan]];
  if (reaches(scene, 'press')) legs.push([T.leaveScan, T.atPress, STOP.press]);
  if (reaches(scene, 'gate')) legs.push([T.leavePress, T.atGate, STOP.gate]);
  let opacity = 1;
  if (scene.failsAt) {
    const v = verdictOf(scene.failsAt) + HOLD;
    legs.push([v, v + BACK, STOP.start]);
    opacity = 1 - span(t, v + BACK * 0.4, v + BACK);
  } else legs.push([T.open, T.atOrigin, STOP.origin]);
  return { x: travel(t, legs, STOP.start), z: DROP * (1 - fall * fall), opacity };
}

/** A station's motion: 0 → 1 → 0 while the crate is in it. */
const stroke = (t: number, from: number, to: number, on: boolean) =>
  on && t >= from && t < to ? Math.sin(span(t, from, to) * Math.PI) : 0;

function needleAt(scene: Scene, t: number) {
  if (!reaches(scene, 'gate') || t < T.atGate) return 0;
  const read = scene.complexity * out(span(t, T.atGate, T.read));
  return scene.failsAt ? read * (1 - span(t, T.read + HOLD, T.read + HOLD + BACK)) : read;
}

function panelAt(scene: Scene, t: number) {
  if (scene.failsAt) return 0;
  return out(span(t, T.read + 0.1, T.open)) * (1 - ease(span(t, T.atOrigin + 0.2, scene.duration - 0.2)));
}

/** A station runs while the crate is in it, then shows its verdict until
 *  the run ends. */
function lampsAt(scene: Scene, t: number): Pose['lamps'] {
  const lamps: Pose['lamps'] = { scan: 'off', press: 'off', gate: 'off', origin: 'off' };
  const windows: [Station, number, number][] = [
    ['scan', T.atScan, T.scanned],
    ['press', T.atPress, T.pressed],
    ['gate', T.atGate, T.read],
  ];
  for (const [name, from, to] of windows) {
    if (!reaches(scene, name) || t < from) continue;
    lamps[name] = t < to ? 'run' : scene.failsAt === name ? 'fail' : 'ok';
  }
  if (!scene.failsAt && t >= T.atOrigin) lamps.origin = 'ok';
  return lamps;
}

/** The readout's step: the last station whose verdict time has passed. */
function stepAt(scene: Scene, t: number): Step {
  const marks: [number, Station][] = [
    [T.scanned, 'scan'],
    [T.pressed, 'press'],
    [T.read, 'gate'],
  ];
  let step: Step = 'scan';
  for (const [time, station] of marks) {
    if (t < time || !reaches(scene, station)) break;
    if (scene.failsAt === station) return `${station}-fail` as Step;
    step = station === 'scan' ? 'press' : station === 'press' ? 'gate' : 'pass';
  }
  return step;
}

export function poseAt(scene: Scene, t: number): Pose {
  return {
    ...crateAt(scene, t),
    beam: stroke(t, T.atScan, T.scanned, true),
    ram: stroke(t, T.atPress, T.pressed, reaches(scene, 'press')),
    panel: panelAt(scene, t),
    needle: needleAt(scene, t),
    lamps: lampsAt(scene, t),
    step: stepAt(scene, t),
  };
}

export function sceneAt(clock: number): { scene: Scene; t: number } {
  let t = ((clock % CYCLE) + CYCLE) % CYCLE;
  for (const scene of SCENES) {
    if (t < scene.duration) return { scene, t };
    t -= scene.duration;
  }
  return { scene: SCENES[SCENES.length - 1], t: 0 };
}
