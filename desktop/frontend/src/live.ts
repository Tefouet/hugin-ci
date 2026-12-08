import type { LiveState } from "../bindings/github.com/Tefouet/hugin-ci/desktop/services/models";
import type { CheckView, RunView } from "../bindings/github.com/Tefouet/hugin-ci/internal/watch/models";
import { t } from "./i18n";
import { clock, duration, el, notice } from "./ui";

const marks: Record<string, string> = {
  passed: "✓", cached: "✓", failed: "✗", running: "●", planned: "○",
};

export function status(value: string, compact = false) {
  const state = value === "started" ? "running" : value;
  const node = el("span", "status");
  node.dataset.state = state;
  const mark = el("span", "mark", marks[state] ?? "–");
  mark.setAttribute("aria-hidden", "true");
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

function runCard(run: RunView, running: boolean) {
  const card = el("article", "card");
  const head = el("header", "row");
  head.append(el("strong", "project-name", run.Project), el("span", "branch", run.Branch),
    el("code", "kind", run.Kind), status(run.State));
  if (running) head.append(clock(run.Started));
  else if (run.HasDuration) head.append(el("span", "time", duration(run.Duration / 1e6)));
  card.append(head);
  if (running) card.append(checks(run.Checks, true));
  return card;
}

export function renderLive(panel: HTMLElement, state: LiveState) {
  panel.replaceChildren(el("h1", "", t("app.nav.live")));
  if (state.Error || state.NoHistory) {
    panel.append(notice(state.Error || t("app.nohistory")));
    return;
  }
  panel.append(el("h2", "", t("app.live.running")));
  if (!state.Running?.length) panel.append(notice(t("app.live.idle")));
  for (const run of state.Running ?? []) panel.append(runCard(run, true));
  panel.append(el("h2", "", t("app.live.recent")));
  if (!state.Recent?.length) panel.append(notice(t("app.live.norecent")));
  for (const run of (state.Recent ?? []).slice(0, 5)) panel.append(runCard(run, false));
}
