import { t } from "./i18n";

export function el<K extends keyof HTMLElementTagNameMap>(tag: K, className = "", text = "") {
  const element = document.createElement(tag);
  if (className) element.className = className;
  if (text) element.textContent = text;
  return element;
}

export function button(label: string, click: () => void, className = "") {
  const element = el("button", className, label);
  element.type = "button";
  element.addEventListener("click", click);
  return element;
}

export function notice(message: string) {
  const node = el("p", "notice", message);
  node.setAttribute("role", "status");
  return node;
}

// One empty state for every screen: a drawn icon and a sentence, in a quiet dashed frame.
export function empty(message: string, name = "live") {
  const node = el("div", "empty");
  node.setAttribute("role", "status");
  node.append(icon(name), el("p", "", message));
  return node;
}

export function pageHead(title: string, ...extra: HTMLElement[]) {
  const head = el("header", "page-head");
  head.append(el("h1", "", title), ...extra);
  return head;
}

export function errorText(error: unknown) {
  return error instanceof Error ? error.message : String(error);
}

export function duration(ms: number) {
  const seconds = Math.max(0, ms) / 1000;
  return t("app.seconds", seconds.toLocaleString(document.documentElement.lang, {
    minimumFractionDigits: 1, maximumFractionDigits: 1,
  }));
}

function elapsed(start: string) {
  const seconds = Math.max(0, Math.floor((Date.now() - Date.parse(start)) / 1000));
  return Math.floor(seconds / 60) + ":" + String(seconds % 60).padStart(2, "0");
}

export function clock(start: string) {
  const node = el("span", "time", elapsed(start));
  node.dataset.start = start;
  return node;
}

const units: [Intl.RelativeTimeFormatUnit, number][] = [
  ["day", 86400], ["hour", 3600], ["minute", 60], ["second", 1],
];

function ago(at: string) {
  const lang = document.documentElement.lang;
  const seconds = Math.round((Date.parse(at) - Date.now()) / 1000);
  const format = new Intl.RelativeTimeFormat(lang, { numeric: "auto", style: "short" });
  if (Math.abs(seconds) < 45) return format.format(0, "second");
  for (const [unit, size] of units) {
    if (Math.abs(seconds) >= size || unit === "second") return format.format(Math.round(seconds / size), unit);
  }
  return "";
}

// A relative date that keeps the exact time in its tooltip and stays current.
export function when(at: string) {
  const node = el("time", "when", ago(at));
  node.dateTime = at;
  node.dataset.at = at;
  node.title = new Date(at).toLocaleString(document.documentElement.lang);
  return node;
}

export function tickClocks() {
  document.querySelectorAll<HTMLElement>("[data-start]").forEach(node => {
    node.textContent = elapsed(node.dataset.start!);
  });
  document.querySelectorAll<HTMLElement>("[data-at]").forEach(node => {
    node.textContent = ago(node.dataset.at!);
  });
}

const svgNS = "http://www.w3.org/2000/svg";

// One drawn set, 1.75 stroke on a 24 grid for navigation and 1.5 on a 16 grid for states.
const shapes: Record<string, string> = {
  live: '<path d="M3 12h4l3-7 4 14 3-7h4"/>',
  history: '<path d="M3.5 12a8.5 8.5 0 1 0 2.6-6.1L3.5 8.5"/><path d="M3.5 4v4.5H8"/><path d="M12 7.5V12l3 2"/>',
  storage: '<ellipse cx="12" cy="6.5" rx="7" ry="2.5"/><path d="M5 6.5v11c0 1.4 3.1 2.5 7 2.5s7-1.1 7-2.5v-11M5 12c0 1.4 3.1 2.5 7 2.5s7-1.1 7-2.5"/>',
  projects: '<path d="M3.5 7.5A2 2 0 0 1 5.5 5.5h3.6l2 2h7.4a2 2 0 0 1 2 2v7.5a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2z"/>',
  workflows: '<rect x="3.5" y="4" width="6" height="5" rx="1.5"/><rect x="14.5" y="4" width="6" height="5" rx="1.5"/><rect x="14.5" y="15" width="6" height="5" rx="1.5"/><path d="M9.5 6.5h5M12 6.5v11h2.5"/>',
  quality: '<path d="M4 4v16h16"/><path d="m7.5 14.5 3.5-4 3 2.5 4.5-6"/>',
  security: '<path d="M12 3.5 5.5 6v5.5c0 4 2.8 7.3 6.5 8.9 3.7-1.6 6.5-4.9 6.5-8.9V6z"/><path d="m9.2 12 2 2 3.8-4"/>',
  shield: '<path d="M12 3.5 5.5 6v5.5c0 4 2.8 7.3 6.5 8.9 3.7-1.6 6.5-4.9 6.5-8.9V6z"/>',
  play: '<path d="M8.5 5.8v12.4L18.5 12z"/>',
  plus: '<path d="M12 5.5v13M5.5 12h13"/>',
  refresh: '<path d="M19.5 12a7.5 7.5 0 1 1-2.2-5.3"/><path d="M19.5 4.5v4h-4"/>',
  external: '<path d="M14 4.5h5.5V10M19.5 4.5 11 13"/><path d="M18 14v4.5a1.5 1.5 0 0 1-1.5 1.5h-11A1.5 1.5 0 0 1 4 18.5v-11A1.5 1.5 0 0 1 5.5 6H10"/>',
  terminal: '<rect x="3.5" y="5" width="17" height="14" rx="2.5"/><path d="m7.5 10 2.5 2-2.5 2M12.5 14.5h4"/>',
  gauge: '<path d="M4.5 16.5a7.5 7.5 0 1 1 15 0"/><path d="m12 16.5 3.5-4.5"/>',
  timer: '<circle cx="12" cy="13.5" r="7"/><path d="M12 10v3.5l2.2 1.6M10 3.5h4"/>',
  calendar: '<rect x="4" y="5.5" width="16" height="14" rx="2.5"/><path d="M4 10.5h16M8.5 3.5v4M15.5 3.5v4"/>',
  alert: '<path d="M10.3 5.2a2 2 0 0 1 3.4 0l6.6 11.3a2 2 0 0 1-1.7 3H5.4a2 2 0 0 1-1.7-3z"/><path d="M12 10v3.5M12 16.6v.1"/>',
  bars: '<path d="M5 19.5v-6M10 19.5v-11M15 19.5v-8M20 19.5V5"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6 7 7M17 17l1.4 1.4M5.6 18.4 7 17M17 7l1.4-1.4"/>',
  moon: '<path d="M19.5 14.5A7.5 7.5 0 0 1 9.5 4.5a7.5 7.5 0 1 0 10 10z"/>',
  auto: '<circle cx="12" cy="12" r="8"/><path d="M12 4a8 8 0 0 1 0 16z" fill="currentColor" stroke="none"/>',
  folder: '<path d="M3.5 7.5A2 2 0 0 1 5.5 5.5h3.6l2 2h7.4a2 2 0 0 1 2 2V11"/><path d="M3.5 7.5v10a2 2 0 0 0 2 2h12.3a2 2 0 0 0 1.9-1.4l1.6-5a1.5 1.5 0 0 0-1.4-2H8.2a2 2 0 0 0-1.9 1.4L4 19"/>',
  stop: '<rect x="6.5" y="6.5" width="11" height="11" rx="2"/>',
  download: '<path d="M12 4.5v10M7.5 10.5 12 15l4.5-4.5"/><path d="M4.5 15.5v2.5a1.5 1.5 0 0 0 1.5 1.5h12a1.5 1.5 0 0 0 1.5-1.5v-2.5"/>',
  search: '<circle cx="10.5" cy="10.5" r="6"/><path d="m15 15 4.5 4.5"/>',
  passed: '<circle cx="8" cy="8" r="6.25"/><path d="m5.4 8.3 1.8 1.8 3.4-3.7"/>',
  failed: '<circle cx="8" cy="8" r="6.25"/><path d="m5.9 5.9 4.2 4.2m0-4.2-4.2 4.2"/>',
  running: '<circle cx="8" cy="8" r="6.25" opacity=".25"/><path d="M8 1.75A6.25 6.25 0 0 1 14.25 8"/>',
  planned: '<circle cx="8" cy="8" r="6.25" stroke-dasharray="2.2 2.1"/>',
  stopped: '<circle cx="8" cy="8" r="6.25"/><path d="M5.5 8h5"/>',
};

export function icon(name: string, grid: 16 | 24 = 24) {
  const node = document.createElementNS(svgNS, "svg");
  node.setAttribute("viewBox", `0 0 ${grid} ${grid}`);
  node.setAttribute("class", "icon icon-" + name);
  node.setAttribute("aria-hidden", "true");
  node.innerHTML = shapes[name] ?? "";
  return node;
}

// Projects are named by folder; a shared name falls back to the full path.
export function projectOptions(items: { Root: string; Name: string }[]) {
  return items.map(item => {
    const shared = items.some(other => other !== item && other.Name === item.Name);
    const option = new Option(shared ? item.Root : item.Name, item.Root);
    option.title = item.Root;
    return option;
  });
}

export function iconButton(name: string, label: string, click: () => void, className = "") {
  const node = button("", click, className);
  node.append(icon(name), el("span", "", label));
  return node;
}

// A card header: an icon and title on the left, optional controls on the right.
export function cardHead(title: string, name: string, ...extra: HTMLElement[]) {
  const head = el("header", "card-head");
  const heading = el("h2");
  heading.append(icon(name), el("span", "", title));
  head.append(heading, ...extra);
  return head;
}

// A segmented control; the chosen segment is pressed and the change callback gets its value.
// An option may carry an icon; the segment then shows the icon and names itself with the label.
export function segmented(label: string, options: [string, string, string?][], value: string, change: (value: string) => void) {
  const group = el("div", "segmented");
  group.setAttribute("role", "group");
  group.setAttribute("aria-label", label);
  const select = (next: string) => {
    group.querySelectorAll("button").forEach(item => item.setAttribute("aria-pressed", String(item.dataset.value === next)));
  };
  for (const [key, text, iconName] of options) {
    const caption = text.charAt(0).toLocaleUpperCase() + text.slice(1);
    const item = button(iconName ? "" : caption, () => { select(key); change(key); });
    if (iconName) {
      item.append(icon(iconName));
      item.setAttribute("aria-label", caption);
      item.title = caption;
    }
    item.dataset.value = key;
    group.append(item);
  }
  select(value);
  return group;
}

// A short confirmation that an action went through, announced to assistive technology.
export function toast(message: string, tone: "good" | "bad" | "" = "") {
  let region = document.querySelector<HTMLElement>(".toasts");
  if (!region) {
    region = el("div", "toasts");
    region.setAttribute("role", "status");
    region.setAttribute("aria-live", "polite");
    document.body.append(region);
  }
  const item = el("p", "toast", message);
  if (tone) item.dataset.tone = tone;
  region.append(item);
  while (region.childElementCount > 3) region.firstElementChild!.remove();
  window.setTimeout(() => {
    item.classList.add("leaving");
    window.setTimeout(() => item.remove(), 200);
  }, 3600);
}

// A destructive button asks for a second click within a few seconds before it acts.
export function confirmButton(label: string, confirmLabel: string, act: () => void, className = "") {
  let timer: number | undefined;
  const node = button(label, () => {
    if (node.dataset.armed) {
      window.clearTimeout(timer);
      disarm();
      act();
      return;
    }
    node.dataset.armed = "true";
    node.textContent = confirmLabel;
    timer = window.setTimeout(disarm, 3000);
  }, className);
  function disarm() {
    delete node.dataset.armed;
    node.textContent = label;
  }
  node.addEventListener("blur", () => { window.clearTimeout(timer); disarm(); });
  return node;
}
