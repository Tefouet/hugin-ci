import type { LiveState } from "../bindings/github.com/Tefouet/hugin-ci/desktop/services/models";
import type { CheckView, RunView } from "../bindings/github.com/Tefouet/hugin-ci/internal/watch/models";
import { t } from "./i18n";
import { button, clock, duration, el, empty, icon, notice, pageHead, when } from "./ui";

const marks: Record<string, string> = {
  passed: "passed", cached: "passed", failed: "failed", running: "running", planned: "planned",
};

export function status(value: string, compact = false) {
  const state = value === "started" ? "running" : value;
  const node = el("span", "status");
  node.dataset.state = state;
  const mark = icon(marks[state] ?? "stopped", 16);
  const label = t("app.state." + state);
  const text = el("span", compact ? "visually-hidden" : "", label);
  node.append(mark, text);
  if (compact) node.title = label;
  return node;
}

export function checks(items: CheckView[], running: boolean) {
  const list = el("ul", "checks");
  // A thin bar under each finished check compares it with the slowest one.
  const timed = (items ?? []).filter(check => check.Final && check.Elapsed > 0);
  const slowest = Math.max(0, ...timed.map(check => check.Elapsed));
  for (const check of items ?? []) {
    const row = el("li");
    if (timed.length > 1 && check.Final && check.Elapsed > 0) {
      row.classList.add("timed");
      row.style.setProperty("--share", String(Math.max(.02, check.Elapsed / slowest)));
      row.dataset.state = check.Status;
    }
    row.append(el("span", "check-name", check.ID), status(check.Status));
    if (check.Status === "started" && running) row.append(clock(check.Started));
    else if (check.Final && (check.Elapsed || ["passed", "failed"].includes(check.Status))) {
      row.append(el("span", "time", duration(check.Elapsed / 1e6)));
    }
    list.append(row);
  }
  return list;
}

export type OpenRun = (id: string) => void;

function runRow(run: RunView, running: boolean, openRun?: OpenRun) {
  const item = el("li", running ? "run is-running" : "run");
  const head = openRun ? button("", () => openRun(run.ID), "run-head") : el("div", "run-head");
  const where = el("span", "run-where");
  where.append(el("span", "branch", run.Branch), el("code", "kind", run.Kind));
  const length = running ? clock(run.Started)
    : el("span", "time", run.HasDuration ? duration(run.Duration / 1e6) : "");
  head.append(status(run.State), el("strong", "project-name", run.Project), where, length,
    running ? el("span", "when") : when(run.Started));
  item.append(head);
  if (running) item.append(checks(run.Checks, true));
  return item;
}

export function runList(runs: RunView[], running: boolean, openRun?: OpenRun) {
  const list = el("ul", "runs");
  for (const run of runs) list.append(runRow(run, running, openRun));
  return list;
}

export function renderLive(panel: HTMLElement, state: LiveState, openRun?: OpenRun) {
  panel.replaceChildren(pageHead(t("app.nav.live")));
  if (state.Error || state.NoHistory) {
    panel.append(notice(state.Error || t("app.nohistory")));
    return;
  }
  panel.append(el("h2", "", t("app.live.running")));
  if (state.Running?.length) panel.append(runList(state.Running, true, openRun));
  else panel.append(empty(t("app.live.idle"), "live"));
  panel.append(el("h2", "", t("app.live.recent")));
  if (state.Recent?.length) panel.append(runList(state.Recent.slice(0, 5), false, openRun));
  else panel.append(empty(t("app.live.norecent"), "history"));
}
