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
const stopOf = (failsAt: Station) => STOP[failsAt];

export function poseAt(scene: Scene, t: number): Pose {
  const fails = scene.failsAt;
  const lamps: Pose['lamps'] = { scan: 'off', press: 'off', gate: 'off', origin: 'off' };

  // Falls out of the hopper under gravity, then lands.
  const fall = span(t, 0, T.land);
  const z = DROP * (1 - fall * fall);

  const legs: [number, number, number][] = [[T.land, T.atScan, STOP.scan]];
  if (fails !== 'scan') legs.push([T.leaveScan, T.atPress, STOP.press]);
  if (fails !== 'scan' && fails !== 'press') legs.push([T.leavePress, T.atGate, STOP.gate]);
  if (!fails) legs.push([T.open, T.atOrigin, STOP.origin]);

  let opacity = 1;
  if (fails) {
    const v = verdictOf(fails);
    legs.push([v + HOLD, v + HOLD + BACK, STOP.start]);
    opacity = 1 - span(t, v + HOLD + BACK * 0.4, v + HOLD + BACK);
  }
  const x = travel(t, legs, STOP.start);

  const beam = t >= T.atScan && t < T.scanned ? Math.sin(span(t, T.atScan, T.scanned) * Math.PI) : 0;
  const reachesPress = fails !== 'scan';
  const ram = reachesPress && t >= T.atPress && t < T.pressed ? Math.sin(span(t, T.atPress, T.pressed) * Math.PI) : 0;

  const reachesGate = reachesPress && fails !== 'press';
  let needle = 0;
  if (reachesGate && t >= T.atGate) {
    needle = scene.complexity * out(span(t, T.atGate, T.read));
    if (fails) needle *= 1 - span(t, T.read + HOLD, T.read + HOLD + BACK);
  }

  let panel = 0;
  if (!fails) panel = out(span(t, T.read + 0.1, T.open)) * (1 - ease(span(t, T.atOrigin + 0.2, scene.duration - 0.2)));

  // Lamps: a station runs while the crate is in it, then shows its verdict
  // until the run ends.
  const station = (name: Station, from: number, to: number, reached: boolean) => {
    if (!reached || t < from) return;
    lamps[name] = t < to ? 'run' : fails === name ? 'fail' : 'ok';
  };
  station('scan', T.atScan, T.scanned, true);
  station('press', T.atPress, T.pressed, reachesPress);
  station('gate', T.atGate, T.read, reachesGate);
  if (!fails && t >= T.atOrigin) lamps.origin = 'ok';

  let step: Step = 'scan';
  if (fails === 'scan' && t >= T.scanned) step = 'scan-fail';
  else if (reachesPress && t >= T.scanned) step = 'press';
  if (fails === 'press' && t >= T.pressed) step = 'press-fail';
  else if (reachesGate && t >= T.pressed) step = 'gate';
  if (fails === 'gate' && t >= T.read) step = 'gate-fail';
  else if (!fails && t >= T.read) step = 'pass';

  return { x, z, opacity, beam, ram, panel, needle, lamps, step };
}

export function sceneAt(clock: number): { scene: Scene; t: number } {
  let t = ((clock % CYCLE) + CYCLE) % CYCLE;
  for (const scene of SCENES) {
    if (t < scene.duration) return { scene, t };
    t -= scene.duration;
  }
  return { scene: SCENES[SCENES.length - 1], t: 0 };
}
