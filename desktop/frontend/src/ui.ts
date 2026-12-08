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
  projects: '<path d="M3.5 7.5A2 2 0 0 1 5.5 5.5h3.6l2 2h7.4a2 2 0 0 1 2 2v7.5a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2z"/>',
  workflows: '<rect x="3.5" y="4" width="6" height="5" rx="1.5"/><rect x="14.5" y="4" width="6" height="5" rx="1.5"/><rect x="14.5" y="15" width="6" height="5" rx="1.5"/><path d="M9.5 6.5h5M12 6.5v11h2.5"/>',
  quality: '<path d="M4 4v16h16"/><path d="m7.5 14.5 3.5-4 3 2.5 4.5-6"/>',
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
