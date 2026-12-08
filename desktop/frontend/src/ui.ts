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

export function tickClocks() {
  document.querySelectorAll<HTMLElement>("[data-start]").forEach(node => {
    node.textContent = elapsed(node.dataset.start!);
  });
}
