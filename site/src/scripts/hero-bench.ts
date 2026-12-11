// Drives the hero bench from the pure model: moves the prebuilt parts,
// rebuilds only the slats and the gauge needle, and writes the readout.
// Runs only while the figure is on screen; reduced motion shows one still
// frame of the clean push.
import { poseAt, sceneAt, SCENES, GATE_X, type Pose } from './hero-bench-model.ts';

type Vec = [number, number];
interface Geom {
  o: Vec;
  ex: Vec;
  ey: Vec;
  ez: Vec;
  pressStroke: number;
  panelLift: number;
  slats: { gap: number; from: number; to: number; y0: number; y1: number; z: number };
  gauge: { x: number; y: number; r: number; z: number; from: number; span: number; max: number };
}

const fix = (n: number) => Math.round(n * 10) / 10;

function mount(root: HTMLElement): () => void {
  const geom = JSON.parse(root.dataset.geom ?? '{}') as Geom;
  const text = JSON.parse(root.dataset.steps ?? '{}') as Record<string, Record<string, string>>;
  const svg = root.querySelector('svg');
  const readout = root.querySelector<HTMLElement>('[data-bench-readout]');
  if (!svg || !readout) return () => {};
  const part = (name: string) => svg.querySelector<SVGGElement>(`[data-part="${name}"]`);
  const crates = { a: svg.querySelector<SVGGElement>('[data-slot="a"]'), b: svg.querySelector<SVGGElement>('[data-slot="b"]') };
  const slats = part('slats')?.querySelector('path');
  const needle = part('needle') as SVGPathElement | null;
  const ram = part('ram');
  const panel = part('panel');
  const beam = part('scan-beam');
  const lamps = [...svg.querySelectorAll<SVGGElement>('[data-lamp]')];
  const origin = part('origin-lamp');

  const at = (x: number, y: number, z: number): Vec => [
    geom.o[0] + x * geom.ex[0] + y * geom.ey[0] + z * geom.ez[0],
    geom.o[1] + x * geom.ex[1] + y * geom.ey[1] + z * geom.ez[1],
  ];
  const move = (x: number, y: number, z: number) => {
    const [dx, dy] = [x * geom.ex[0] + y * geom.ey[0] + z * geom.ez[0], x * geom.ex[1] + y * geom.ey[1] + z * geom.ez[1]];
    return `translate(${fix(dx)} ${fix(dy)})`;
  };
  const line = (a: Vec, b: Vec) => `M${fix(a[0])} ${fix(a[1])}L${fix(b[0])} ${fix(b[1])}`;

  function slatPath(offset: number) {
    const { gap, from, to, y0, y1, z } = geom.slats;
    const phase = ((offset % gap) + gap) % gap;
    let d = '';
    for (let x = from + phase; x <= to; x += gap) d += line(at(x, y0, z), at(x, y1, z));
    return d;
  }
  function needlePath(value: number) {
    const { x, y, r, z, from, span, max } = geom.gauge;
    const a = from + (span * Math.min(value, max)) / max;
    return line(at(x - Math.sin(a) * 3, y + Math.cos(a) * 3, z), at(x + Math.sin(a) * (r - 4), y - Math.cos(a) * (r - 4), z));
  }

  let lastText = '';
  function draw(pose: Pose, sceneId: string) {
    const past = pose.x > GATE_X;
    for (const [slot, el] of Object.entries(crates)) {
      if (!el) continue;
      const on = (slot === 'b') === past;
      if (on) el.removeAttribute('display');
      else el.setAttribute('display', 'none');
      if (on) {
        el.setAttribute('transform', move(pose.x, 0, pose.z));
        el.style.opacity = String(fix(pose.opacity * 100) / 100);
        el.toggleAttribute('data-fail', pose.step.endsWith('-fail'));
      }
    }
    root.dataset.verdict = pose.step.endsWith('-fail') ? 'fail' : pose.step === 'pass' ? 'ok' : 'run';
    slats?.setAttribute('d', slatPath(pose.x));
    needle?.setAttribute('d', needlePath(pose.needle));
    ram?.setAttribute('transform', move(0, 0, -geom.pressStroke * pose.ram));
    panel?.setAttribute('transform', move(0, 0, geom.panelLift * pose.panel));
    beam?.setAttribute('opacity', String(fix(pose.beam * 100) / 100));
    for (const lamp of lamps) lamp.dataset.state = pose.lamps[lamp.dataset.lamp as keyof Pose['lamps']];
    if (origin) origin.dataset.state = pose.lamps.origin;
    const line = text[sceneId]?.[pose.step] ?? '';
    if (line !== lastText) {
      readout!.textContent = line;
      lastText = line;
    }
  }

  const still = matchMedia('(prefers-reduced-motion: reduce)');
  const pass = SCENES.find((s) => s.id === 'pass')!;
  let frame = 0;
  let last = 0;
  let clock = 0;
  let visible = false;

  const tick = (now: number) => {
    const dt = last ? Math.min((now - last) / 1000, 1 / 20) : 0;
    last = now;
    clock += dt;
    const { scene, t } = sceneAt(clock);
    draw(poseAt(scene, t), scene.id);
    frame = requestAnimationFrame(tick);
  };
  const stop = () => {
    cancelAnimationFrame(frame);
    frame = 0;
    last = 0;
  };
  const update = () => {
    if (still.matches) {
      stop();
      draw(poseAt(pass, 9.0), pass.id);
      return;
    }
    if (visible && !document.hidden) {
      if (!frame) frame = requestAnimationFrame(tick);
    } else stop();
  };

  const io = new IntersectionObserver((entries) => {
    visible = entries[entries.length - 1].isIntersecting;
    update();
  });
  io.observe(root);
  document.addEventListener('visibilitychange', update);
  still.addEventListener('change', update);
  root.dataset.live = '';
  draw(poseAt(SCENES[0], 0), SCENES[0].id);
  update();

  return () => {
    stop();
    io.disconnect();
    document.removeEventListener('visibilitychange', update);
    still.removeEventListener('change', update);
  };
}

let cleanups: (() => void)[] = [];
document.addEventListener('astro:page-load', () => {
  cleanups = [...document.querySelectorAll<HTMLElement>('[data-bench]')].map(mount);
});
document.addEventListener('astro:before-swap', () => {
  for (const c of cleanups) c();
  cleanups = [];
});
