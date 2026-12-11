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

export function initFlight(section: HTMLElement): void {
  if (section.dataset.ready) return;
  section.dataset.ready = '1';
  section.dataset.active = '0';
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
