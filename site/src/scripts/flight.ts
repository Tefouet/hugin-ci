// The raven's flight: while the reader goes through the three chapters, the
// pipeline bar fills segment by segment and the raven perches on the segment
// of the chapter being read. Without JS the whole bar is lit and the raven
// stays on the middle segment.

export function progressOf(top: number, height: number, viewport: number): number {
  // 0 when the chapter's top reaches the middle of the screen, 1 when its
  // bottom does.
  const p = (viewport / 2 - top) / Math.max(height, 1);
  return Math.min(1, Math.max(0, p));
}

/** The raven's x on each segment, in the rail's SVG units. */
export const PERCH = [-19.5, 240.5, 500.5];

/** Keyframes for a hop between two perches: up in an arc, a lean into the
 *  flight, a small squash on landing. Farther flights go higher. */
export function hopFrames(from: number, to: number): Keyframe[] {
  const a = PERCH[from];
  const b = PERCH[to];
  const lift = -(24 + Math.abs(b - a) * 0.05);
  const lean = b > a ? 8 : -8;
  const at = (x: number, y: number, extra = '') => `translate(${x}px, ${y}px)${extra}`;
  return [
    { offset: 0, transform: at(a, 0) },
    { offset: 0.12, transform: at(a, 0, ' scale(1.04, 0.92)') },
    { offset: 0.5, transform: at(a + (b - a) * 0.5, lift, ` rotate(${lean}deg)`) },
    { offset: 0.86, transform: at(b, 0, ' scale(1.05, 0.9)') },
    { offset: 1, transform: at(b, 0) },
  ];
}

export function initFlight(section: HTMLElement): void {
  if (section.dataset.ready) return;
  section.dataset.ready = '1';
  section.dataset.active = '0';
  const raven = section.querySelector<SVGGElement>('.flight__raven');
  const still = matchMedia('(prefers-reduced-motion: reduce)');
  const chapters = [...section.querySelectorAll<HTMLElement>('[data-chapter]')];

  let frame = 0;
  const update = () => {
    frame = 0;
    const vh = window.innerHeight;
    let active = 0;
    chapters.forEach((c, i) => {
      const r = c.getBoundingClientRect();
      const p = progressOf(r.top, r.height, vh);
      section.style.setProperty(`--p${i}`, p.toFixed(3));
      if (r.top < vh / 2) active = i;
    });
    const was = Number(section.dataset.active);
    if (active !== was && raven && !still.matches) {
      raven.animate(hopFrames(was, active), { duration: 700, easing: 'cubic-bezier(0.33, 0.7, 0.35, 1)' });
    }
    section.dataset.active = String(active);
  };
  const onScroll = () => {
    if (!frame) frame = requestAnimationFrame(update);
  };
  update();
  window.addEventListener('scroll', onScroll, { passive: true });
  window.addEventListener('resize', onScroll);
  document.addEventListener(
    'astro:before-swap',
    () => {
      window.removeEventListener('scroll', onScroll);
      window.removeEventListener('resize', onScroll);
      cancelAnimationFrame(frame);
    },
    { once: true },
  );
}
