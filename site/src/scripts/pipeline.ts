// Moves the raven along the pipeline to the step being read. Without JS the
// whole pipeline is lit and the raven stays on the middle segment.
export function initPipeline(section: HTMLElement): void {
  if (section.dataset.ready) return;
  section.dataset.ready = '1';
  section.dataset.active = '0';
  const steps = [...section.querySelectorAll<HTMLElement>('[data-step]')];
  const seen = new IntersectionObserver(
    (entries) => {
      for (const e of entries) if (e.isIntersecting) section.dataset.active = (e.target as HTMLElement).dataset.step ?? '0';
    },
    { rootMargin: '-45% 0px -45% 0px' },
  );
  steps.forEach((s) => seen.observe(s));
}
