import type { LiveState } from "../bindings/github.com/Tefouet/hugin-ci/desktop/services/models";
import type { CheckView, RunView } from "../bindings/github.com/Tefouet/hugin-ci/internal/watch/models";
import { t } from "./i18n";
import { clock, duration, el, icon, notice, when } from "./ui";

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
  for (const check of items ?? []) {
    const row = el("li");
    row.append(el("span", "check-name", check.ID), status(check.Status));
    if (check.Status === "started" && running) row.append(clock(check.Started));
    else if (check.Final && (check.Elapsed || ["passed", "failed"].includes(check.Status))) {
      row.append(el("span", "time", duration(check.Elapsed / 1e6)));
    }
    list.append(row);
  }
  return list;
}

function runRow(run: RunView, running: boolean) {
  const item = el("li", running ? "run is-running" : "run");
  const head = el("div", "run-head");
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

function runList(runs: RunView[], running: boolean) {
  const list = el("ul", "runs");
  for (const run of runs) list.append(runRow(run, running));
  return list;
}

export function renderLive(panel: HTMLElement, state: LiveState) {
  panel.replaceChildren(el("h1", "", t("app.nav.live")));
  if (state.Error || state.NoHistory) {
    panel.append(notice(state.Error || t("app.nohistory")));
    return;
  }
  panel.append(el("h2", "", t("app.live.running")));
  if (state.Running?.length) panel.append(runList(state.Running, true));
  else panel.append(notice(t("app.live.idle")));
  panel.append(el("h2", "", t("app.live.recent")));
  if (state.Recent?.length) panel.append(runList(state.Recent.slice(0, 5), false));
  else panel.append(notice(t("app.live.norecent")));
}
