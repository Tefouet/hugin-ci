// Replays the server-rendered terminal scenes: commands are typed, output
// lines appear one by one. A terminal holds one scene, or several behind tabs.
// Without JS, or with reduced motion, every scene is shown in full and nothing
// moves.

const TYPE_MS = 32;
const LINE_MS = 55;
const SCENE_PAUSE_MS = 2600;

type Scene = { tab: HTMLButtonElement | null; panel: HTMLElement; lines: HTMLElement[] };

function sleep(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    const onAbort = () => {
      clearTimeout(id);
      reject(signal.reason);
    };
    const id = setTimeout(() => {
      signal.removeEventListener('abort', onAbort);
      resolve();
    }, ms);
    signal.addEventListener('abort', onAbort, { once: true });
  });
}

function showAll(scene: Scene): void {
  for (const line of scene.lines) {
    line.hidden = false;
    const typed = line.querySelector<HTMLElement>('[data-typed]');
    if (typed) typed.textContent = typed.dataset.typed ?? '';
  }
}

async function play(scene: Scene, signal: AbortSignal): Promise<void> {
  for (const line of scene.lines) line.hidden = true;
  for (const line of scene.lines) {
    line.hidden = false;
    const typed = line.querySelector<HTMLElement>('[data-typed]');
    if (typed) {
      const text = typed.dataset.typed ?? '';
      typed.textContent = '';
      for (let i = 1; i <= text.length; i++) {
        typed.textContent = text.slice(0, i);
        await sleep(TYPE_MS, signal);
      }
      await sleep(380, signal);
    } else {
      await sleep(line.textContent?.trim() ? LINE_MS : LINE_MS / 2, signal);
    }
  }
}

export function initTerminal(box: HTMLElement): void {
  if (box.dataset.ready) return;
  box.dataset.ready = '1';
  const scenes: Scene[] = [...box.querySelectorAll<HTMLElement>('[data-scene]')].map((panel) => ({
    panel,
    tab: box.querySelector<HTMLButtonElement>(`[aria-controls="${panel.id}"]`),
    lines: [...panel.querySelectorAll<HTMLElement>('[data-line]')],
  }));
  if (scenes.length === 0) return;
  const list = box.querySelector<HTMLElement>('[role="tablist"]');
  if (scenes.length > 1 && (!list || scenes.some((s) => !s.tab))) return;
  if (list) list.hidden = false;
  box.querySelector<HTMLElement>('[data-controls]')?.removeAttribute('hidden');
  const replay = box.querySelector<HTMLButtonElement>('[data-replay]');
  const skip = box.querySelector<HTMLButtonElement>('[data-skip]');

  const still = matchMedia('(prefers-reduced-motion: reduce)').matches;
  let current = 0;
  let run: AbortController | undefined;
  let seen: IntersectionObserver | undefined; // first autoplay, until the reader acts

  const select = (i: number) => {
    current = i;
    scenes.forEach((s, j) => {
      s.tab?.setAttribute('aria-selected', String(i === j));
      if (s.tab) s.tab.tabIndex = i === j ? 0 : -1;
      s.panel.hidden = i !== j;
    });
  };

  const stop = () => {
    seen?.disconnect();
    seen = undefined;
    run?.abort();
    run = undefined;
    box.dataset.playing = '';
  };
  // Leaving the page (view transitions keep the old DOM alive) ends the run.
  document.addEventListener('astro:before-swap', stop, { once: true });

  // Plays scene `from`, then the next ones, once.
  const start = async (from: number) => {
    stop();
    select(from);
    if (still) return showAll(scenes[from]);
    const ctrl = new AbortController();
    run = ctrl;
    box.dataset.playing = '1';
    try {
      for (let i = from; i < scenes.length; i++) {
        select(i);
        await play(scenes[i], ctrl.signal);
        if (i < scenes.length - 1) await sleep(SCENE_PAUSE_MS, ctrl.signal);
      }
    } catch {
      return; // aborted by a click or by leaving the page
    }
    box.dataset.playing = '';
  };

  scenes.forEach((s, i) => {
    if (!s.tab) return;
    s.tab.addEventListener('click', () => start(i));
    s.tab.addEventListener('keydown', (e) => {
      const n = scenes.length;
      const next = { ArrowRight: (i + 1) % n, ArrowLeft: (i - 1 + n) % n, Home: 0, End: n - 1 }[e.key];
      if (next === undefined) return;
      e.preventDefault();
      scenes[next].tab?.focus();
      start(next);
    });
  });
  replay?.addEventListener('click', () => start(0));
  skip?.addEventListener('click', () => {
    stop();
    showAll(scenes[current]);
  });

  select(0);
  if (still) return showAll(scenes[0]);
  // Hide the first scene until it is seen, so it can be typed in front of the reader.
  for (const line of scenes[0].lines) line.hidden = true;
  seen = new IntersectionObserver((entries) => {
    if (entries.some((e) => e.isIntersecting)) start(0);
  }, { threshold: 0.4 });
  seen.observe(box);
}
