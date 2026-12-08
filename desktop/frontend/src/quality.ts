import * as App from "../bindings/github.com/Tefouet/hugin-ci/desktop/app";
import type { ProjectView } from "../bindings/github.com/Tefouet/hugin-ci/desktop/models";
import type { ScanView, Series } from "../bindings/github.com/Tefouet/hugin-ci/desktop/services/models";
import { marks, segments, timeRange } from "./chart";
import { exitText, launchLabel, t } from "./i18n";
import { cardHead, el, empty, errorText, iconButton, notice, pageHead, projectOptions, toast } from "./ui";

function svg<K extends keyof SVGElementTagNameMap>(tag: K, attributes: Record<string, string | number>) {
  const node = document.createElementNS("http://www.w3.org/2000/svg", tag);
  for (const [key, value] of Object.entries(attributes)) node.setAttribute(key, String(value));
  return node;
}

function trend(series: Series[]) {
  const width = 600, height = 150;
  const section = el("section", "card");
  const title = cardHead(t("app.quality.trend"), "quality");
  const chart = svg("svg", { viewBox: `-36 -12 ${width + 50} ${height + 50}`,
    class: "quality-chart", role: "img", "aria-label": t("app.quality.trend") });
  const legend = el("ul", "quality-legend");

  for (const score of [100, 75, 50, 25, 0]) {
    const y = height * (100 - score) / 100;
    const label = svg("text", { x: -8, y, "text-anchor": "end", dy: ".35em" });
    label.textContent = String(score);
    chart.append(svg("line", { x1: 0, x2: width, y1: y, y2: y }), label);
  }

  const range = timeRange(series);
  if (range) {
    const format = new Intl.DateTimeFormat(document.documentElement.lang, { dateStyle: "short", timeStyle: "short" });
    const tick = (at: number, x: number, anchor: string) => {
      const label = svg("text", { x, y: height + 24, "text-anchor": anchor });
      label.textContent = format.format(at);
      chart.append(label);
    };
    if (range.first === range.last) tick(range.first, width / 2, "middle");
    else {
      tick(range.first, 0, "start");
      tick(range.last, width, "end");
    }
  }

  const lang = document.documentElement.lang;
  const detail = new Intl.DateTimeFormat(lang, { dateStyle: "medium", timeStyle: "short" });
  const scored = marks(series, width, height);
  for (const { profile, paths } of segments(series, width, height)) {
    const group = svg("g", { "data-profile": profile });
    for (const points of paths) {
      if (points.includes(" ")) group.append(svg("polyline", { points }));
    }
    // Every scan gets a marker whose tooltip names its profile, score and date.
    for (const mark of scored.filter(item => item.profile === profile)) {
      const dot = svg("circle", { cx: mark.x, cy: mark.y, r: 3.5, class: "score-mark" });
      const tip = svg("title", {});
      tip.textContent = `${profile} · ${mark.score.toLocaleString(lang, { maximumFractionDigits: 0 })} · ${detail.format(mark.at)}`;
      dot.append(tip);
      group.append(dot);
    }
    chart.append(group);
    const item = el("li", "", profile);
    item.dataset.profile = profile;
    legend.append(item);
  }
  section.append(title, chart, legend);
  return section;
}

function latestScan(scan: ScanView) {
  const section = el("section", "card");
  const fields = el("dl", "fields");
  const lang = document.documentElement.lang;
  for (const [key, value] of [
    ["date", new Date(scan.At).toLocaleString(lang)],
    ["commit", scan.Commit.slice(0, 7) || "–"],
    ["profile", scan.Profile],
    ["score", scan.Score?.toLocaleString(lang, { maximumFractionDigits: 0 }) ?? t("app.quality.unmeasured")],
    ["todos", String(scan.TodoTotal)],
  ]) {
    fields.append(el("dt", "", t("app.quality." + key)), el("dd", "", value));
  }
  section.append(cardHead(t("app.quality.latest"), "gauge"), fields);
  if (scan.PartsOK && scan.Parts.length) {
    const parts = el("dl", "fields");
    for (const part of scan.Parts) {
      const value = [part.Value, ...(part.Langs ?? [])].join(" · ");
      parts.append(el("dt", "", part.Label), el("dd", "", value));
    }
    section.append(el("h3", "", t("app.quality.parts")), parts);
  }
  return section;
}

export function qualityView(panel: HTMLElement) {
  const picker = el("select");
  picker.setAttribute("aria-label", t("app.workflow.project"));
  const heading = pageHead(t("app.nav.quality"), picker);
  const actions = el("div", "toolbar");
  const run = iconButton("play", t("app.quality.run"), () => void runScan(), "primary");
  const open = iconButton("external", t("app.quality.open"), () => void openReport());
  actions.append(run, open);
  const message = notice("");
  const launchInfo = el("div");
  const content = el("div");
  panel.replaceChildren(heading, actions, message, launchInfo, content);

  let project: ProjectView | undefined;
  let latest: ScanView | null = null;
  let version = 0;
  let launching = false, saving = false, closed = false;

  function controls() {
    picker.disabled = !picker.options.length || saving || launching;
    actions.hidden = !project;
    run.disabled = launching || !project?.CLIFound || project.Launch.Active;
    open.disabled = !latest?.HTMLExists;
    launchInfo.replaceChildren();
    if (!project) return;
    const launch = project.Launch;
    if (!project.CLIFound) launchInfo.append(notice(t("app.err.nocli")));
    if (launch.Active) {
      launchInfo.append(notice(t("app.project.active", launchLabel(launch.Kind, launch.File))));
    } else if (launch.Kind === "scan" && !launch.ScanID) {
      if (launch.ExitCode != null) launchInfo.append(el("p", "meta", exitText(launch.ExitCode)));
      if (launch.Error) launchInfo.append(notice(launch.Error));
      if (launch.Output) launchInfo.append(el("pre", "log", launch.Output));
    }
  }

  async function refresh() {
    if (closed) return;
    const request = ++version;
    try {
      const [items, last] = await Promise.all([App.Projects(), App.LastProject()]);
      if (request !== version) return;
      const next = items.find(item => item.Root === picker.value)
        ?? items.find(item => item.Root === last) ?? items[0];
      picker.replaceChildren(...projectOptions(items));
      picker.value = next?.Root ?? "";
      if (next?.Root !== project?.Root) {
        latest = null;
        content.replaceChildren();
      }
      project = next;
      controls();
      if (!next) {
        content.replaceChildren(empty(t("app.project.empty"), "projects"));
        return;
      }
      const view = await App.Quality(next.Root);
      if (request !== version) return;
      latest = view.Latest;
      content.replaceChildren(...(latest ? [trend(view.Series), latestScan(latest)] : [empty(t("app.quality.empty"), "quality")]));
      controls();
    } catch (error) {
      if (request === version) message.textContent = errorText(error);
    }
  }

  picker.addEventListener("change", async () => {
    const root = picker.value;
    project = undefined;
    latest = null;
    content.replaceChildren();
    message.textContent = "";
    saving = true;
    controls();
    void refresh();
    try { await App.SetLastProject(root); }
    catch (error) { message.textContent = errorText(error); }
    finally { saving = false; controls(); }
  });

  async function runScan() {
    if (!project || run.disabled) return;
    const name = project.Name;
    launching = true;
    message.textContent = "";
    controls();
    try {
      await App.RunScan(project.Root);
      toast(t("app.toast.scan", name));
      await refresh();
    } catch (error) {
      message.textContent = errorText(error);
    } finally {
      launching = false;
      controls();
    }
  }

  async function openReport() {
    if (!latest?.HTMLExists) return;
    const id = latest.ID;
    message.textContent = "";
    try { await App.OpenReport(id); }
    catch (error) {
      if (latest?.ID !== id) return;
      message.textContent = errorText(error);
      void refresh();
    }
  }

  controls();
  void refresh();
  return { refresh, close() { closed = true; ++version; } };
}
