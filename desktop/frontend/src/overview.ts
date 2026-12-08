import * as App from "../bindings/github.com/Tefouet/hugin-ci/desktop/app";
import type { LiveState, RunRow } from "../bindings/github.com/Tefouet/hugin-ci/desktop/services/models";
import { t } from "./i18n";
import { type OpenRun, runList, status } from "./live";
import { bars, summarize } from "./stats";
import { button, cardHead, duration, el, empty, errorText, icon, notice, pageHead, when } from "./ui";

const barCount = 30;

function metric(name: string, label: string) {
  const node = el("section", "metric");
  const head = el("header", "metric-label");
  head.append(icon(name), el("span", "", label));
  const value = el("strong", "metric-value", "–");
  const sub = el("span", "metric-sub");
  node.append(head, value, sub);
  return { node, value, sub };
}

export function overviewView(panel: HTMLElement, snapshot: LiveState | undefined, openRun: OpenRun) {
  const lang = document.documentElement.lang;
  const rate = metric("gauge", t("app.overview.passrate"));
  const meter = el("span", "meter");
  meter.append(el("span"));
  rate.node.append(meter);
  const median = metric("timer", t("app.overview.median"));
  const today = metric("calendar", t("app.overview.today"));
  const failing = metric("alert", t("app.overview.failing"));
  const metrics = el("div", "metrics");
  metrics.append(rate.node, median.node, today.node, failing.node);

  const activitySub = el("span", "card-sub");
  const activity = el("section", "card activity");
  const chart = el("div", "activity-body");
  activity.append(cardHead(t("app.overview.activity"), "bars", activitySub), chart);

  const running = el("section", "card list-card");
  const recent = el("section", "card list-card");
  const message = notice("");
  panel.replaceChildren(pageHead(t("app.nav.live")), message, metrics, activity, running, recent);

  let version = 0;
  let timer: number | undefined;
  let closed = false;

  function showLive(state: LiveState) {
    const runs = state.Running ?? [];
    running.replaceChildren(cardHead(t("app.live.running"), "live"),
      runs.length ? runList(runs, true, openRun) : empty(t("app.live.idle"), "live"));
    const latest = (state.Recent ?? []).slice(0, 5);
    recent.replaceChildren(cardHead(t("app.live.recent"), "history"),
      state.Error || state.NoHistory ? empty(state.Error || t("app.nohistory"), "history")
        : latest.length ? runList(latest, false, openRun) : empty(t("app.live.norecent"), "history"));
  }

  function showStats(rows: RunRow[]) {
    const stats = summarize(rows, new Date());
    const tone = (node: HTMLElement, value: string) => { node.dataset.tone = value; };
    rate.value.textContent = stats.rate === null ? "–"
      : stats.rate.toLocaleString(lang, { style: "percent", maximumFractionDigits: 0 });
    tone(rate.value, stats.rate === null ? "" : stats.rate >= .8 ? "good" : stats.rate < .5 ? "bad" : "");
    rate.sub.textContent = t("app.overview.window", stats.finished);
    meter.style.setProperty("--share", String(stats.rate ?? 0));
    meter.dataset.tone = rate.value.dataset.tone;
    median.value.textContent = stats.median === null ? "–" : duration(stats.median);
    median.sub.textContent = t("app.overview.window", stats.finished);
    today.value.textContent = String(stats.today);
    today.sub.textContent = stats.todayFailed ? t("app.overview.todayfailed", stats.todayFailed) : t("app.overview.todayclean");
    tone(today.sub, stats.todayFailed ? "bad" : "");
    failing.value.textContent = String(stats.failing);
    tone(failing.value, stats.projects ? (stats.failing ? "bad" : "good") : "");
    failing.sub.textContent = t("app.overview.of", stats.projects);

    const picked = bars(rows, barCount);
    activitySub.textContent = picked.length ? t("app.overview.activitysub", picked.length) : "";
    if (!picked.length) {
      chart.replaceChildren(empty(t("app.live.norecent"), "bars"));
      return;
    }
    const plot = el("div", "activity-plot");
    for (const { row, ms, share } of picked) {
      const label = [row.Project, t("app.state." + (row.State === "started" ? "running" : row.State)),
        ms === null ? "" : duration(ms), new Date(row.Started).toLocaleString(lang)].filter(Boolean).join(" · ");
      const bar = button("", () => openRun(row.ID), "bar");
      bar.dataset.state = row.State;
      bar.style.setProperty("--share", String(Math.max(.04, share)));
      bar.title = label;
      bar.setAttribute("aria-label", label);
      plot.append(bar);
    }
    const axis = el("div", "activity-axis");
    axis.append(when(picked[0].row.Started), status("passed"), status("failed"), when(picked[picked.length - 1].row.Started));
    chart.replaceChildren(plot, axis);
  }

  async function load() {
    const request = ++version;
    try {
      const page = await App.HistoryPage("", "", null);
      if (closed || request !== version) return;
      message.textContent = "";
      showStats(page.Runs ?? []);
    } catch (error) {
      if (!closed && request === version) message.textContent = errorText(error);
    }
  }

  if (snapshot) showLive(snapshot);
  void load();
  return {
    live(state: LiveState) {
      showLive(state);
      // Live events can come in bursts; reload the statistics once they settle.
      window.clearTimeout(timer);
      timer = window.setTimeout(() => { timer = undefined; void load(); }, 400);
    },
    close() { closed = true; window.clearTimeout(timer); },
  };
}
