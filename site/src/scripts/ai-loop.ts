// The loop between an AI assistant and hugin-ci, shown as four steps that
// advance on their own until someone picks one. The timing is a pure function
// of the clock so the page and the tests agree.

/** How long each step stays on screen: push, blocked, fix, passed. */
export const LOOP_MS = [3200, 5200, 4600, 3600];

/** The step shown at elapsed ms into the loop, and how far into it we are. */
export function stepAt(elapsed: number, durations: number[]): { index: number; progress: number } {
  const total = durations.reduce((a, b) => a + b, 0);
  let t = Math.max(0, elapsed) % total;
  for (let index = 0; index < durations.length; index++) {
    if (t < durations[index]) return { index, progress: t / durations[index] };
    t -= durations[index];
  }
  return { index: 0, progress: 0 };
}

/** Drives one [data-ai-loop] section; returns a cleanup. */
export function initAiLoop(root: HTMLElement): () => void {
  const tabs = [...root.querySelectorAll<HTMLButtonElement>('[role="tab"]')];
  const panels = [...root.querySelectorAll<HTMLElement>('[role="tabpanel"]')];
  const bar = root.querySelector<HTMLElement>('[data-progress]');
  const still = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  let shown = -1;
  let frame = 0;
  let start = performance.now();
  let auto = !still;
  let visible = false;

  const show = (i: number, focus = false) => {
    if (i !== shown) {
      tabs.forEach((tab, j) => {
        tab.setAttribute('aria-selected', String(i === j));
        tab.tabIndex = i === j ? 0 : -1;
      });
      panels.forEach((panel, j) => (panel.hidden = i !== j));
      shown = i;
    }
    if (focus) tabs[i]?.focus();
  };

  const tick = (now: number) => {
    const { index, progress } = stepAt(now - start, LOOP_MS);
    show(index);
    bar?.style.setProperty('--p', String(progress));
    frame = requestAnimationFrame(tick);
  };
  const run = () => {
    cancelAnimationFrame(frame);
    if (auto && visible) frame = requestAnimationFrame(tick);
  };
  const stop = () => {
    auto = false;
    root.dataset.manual = '';
    cancelAnimationFrame(frame);
  };

  tabs.forEach((tab, i) => {
    tab.addEventListener('click', () => {
      stop();
      show(i);
    });
    tab.addEventListener('keydown', (e) => {
      const move = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[e.key];
      const jump = e.key === 'Home' ? 0 : e.key === 'End' ? tabs.length - 1 : undefined;
      if (move === undefined && jump === undefined) return;
      e.preventDefault();
      stop();
      show(jump ?? (i + (move ?? 0) + tabs.length) % tabs.length, true);
    });
  });

  const seen = new IntersectionObserver(([entry]) => {
    visible = entry.isIntersecting;
    if (visible && shown === -1) start = performance.now();
    run();
  });
  seen.observe(root);
  const onVisibility = () => (document.hidden ? cancelAnimationFrame(frame) : run());
  document.addEventListener('visibilitychange', onVisibility);
  root.dataset.ready = '';
  show(0);

  return () => {
    cancelAnimationFrame(frame);
    seen.disconnect();
    document.removeEventListener('visibilitychange', onVisibility);
  };
}
