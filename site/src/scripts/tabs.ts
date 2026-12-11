// Accessible tabs over server-rendered panels. Without JS every panel shows,
// each under its own heading; with JS the tablist appears and one panel shows.
export function initTabs(root: ParentNode = document): void {
  for (const box of root.querySelectorAll<HTMLElement>('[data-tabs]')) {
    if (box.dataset.ready) continue;
    const list = box.querySelector<HTMLElement>('[role="tablist"]');
    const tabs = [...box.querySelectorAll<HTMLButtonElement>('[role="tab"]')];
    const panels = [...box.querySelectorAll<HTMLElement>('[role="tabpanel"]')];
    if (!list || tabs.length !== panels.length) continue;
    box.dataset.ready = '1';
    list.hidden = false;
    const select = (i: number, focus: boolean) => {
      tabs.forEach((tab, j) => {
        const on = i === j;
        tab.setAttribute('aria-selected', String(on));
        tab.tabIndex = on ? 0 : -1;
        panels[j].hidden = !on;
      });
      if (focus) tabs[i].focus();
    };
    tabs.forEach((tab, i) => {
      tab.addEventListener('click', () => select(i, false));
      tab.addEventListener('keydown', (e) => {
        const last = tabs.length - 1;
        const next = { ArrowRight: i === last ? 0 : i + 1, ArrowLeft: i === 0 ? last : i - 1, Home: 0, End: last }[e.key];
        if (next === undefined) return;
        e.preventDefault();
        select(next, true);
      });
    });
    select(0, false);
  }
}
