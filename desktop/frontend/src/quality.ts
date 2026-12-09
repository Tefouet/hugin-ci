import * as App from "../bindings/github.com/Tefouet/hugin-ci/desktop/app";
import type { ProjectView } from "../bindings/github.com/Tefouet/hugin-ci/desktop/models";
import type { Criterion, Details, Finding, ScanView, Section, Series } from "../bindings/github.com/Tefouet/hugin-ci/desktop/services/models";
import { marks, segments, timeRange } from "./chart";
import { commandRow } from "./copy";
import { exitText, launchLabel, t } from "./i18n";
import { type Message, gapMessage, langName, location, matches, trendKey, wantsFullProfile } from "./quality-model";
import { button, cardHead, el, empty, errorText, iconButton, notice, pageHead, projectOptions, segmented, toast } from "./ui";

const profiles = ["", "quick", "full", "release"];

function say([key, ...values]: Message) {
  return t(key, ...values);
}

function lang() {
  return document.documentElement.lang;
}

function whole(value: number) {
  return value.toLocaleString(lang(), { maximumFractionDigits: 0 });
}

function percent(value: number) {
  return (value / 100).toLocaleString(lang(), { style: "percent", maximumFractionDigits: 0 });
}

function signed(value: number) {
  return value.toLocaleString(lang(), { maximumFractionDigits: 1, signDisplay: "exceptZero" });
}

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
    const format = new Intl.DateTimeFormat(lang(), { dateStyle: "short", timeStyle: "short" });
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

  const detail = new Intl.DateTimeFormat(lang(), { dateStyle: "medium", timeStyle: "short" });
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
      tip.textContent = `${profile} · ${whole(mark.score)} · ${detail.format(mark.at)}`;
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

// The score, how much of it was measured, and how it moved since the last scan.
function summary(scan: ScanView) {
  const section = el("section", "card");
  section.append(cardHead(t("app.quality.latest"), "gauge"));
  const head = el("div", "score-head");
  const big = el("p", "score-big");
  big.append(el("strong", "", scan.Score == null ? "–" : whole(scan.Score)), el("span", "", t("app.quality.outof")));
  head.append(big);

  const notes = el("div", "score-notes");
  const details = scan.Details;
  if (scan.Score == null) notes.append(el("p", "", t("app.quality.unmeasured")));
  if (details) {
    const partial = details.Measured < 100;
    const measured = el("p", partial ? "score-partial" : "", t("app.quality.measured", percent(details.Measured)));
    notes.append(measured, el("p", "meta", t(partial ? "app.quality.partial" : "app.quality.complete")));
    const move = details.Trend;
    const key = trendKey(move);
    const line = el("p", "score-trend", t(key, signed(move.Delta)));
    if (key === "app.quality.trend.delta") line.dataset.tone = move.Delta > 0 ? "good" : "bad";
    notes.append(line);
    if (move.HasPrevious && move.TodoDelta) notes.append(el("p", "meta", t("app.quality.trend.todos", signed(move.TodoDelta))));
    if (move.Changes.length) {
      const list = el("ul", "score-changes");
      for (const change of move.Changes) list.append(el("li", "", change));
      notes.append(list);
    }
  }
  head.append(notes);
  section.append(head);

  const fields = el("dl", "fields");
  for (const [key, value] of [
    ["date", new Date(scan.At).toLocaleString(lang())],
    ["commit", scan.Commit.slice(0, 7) || "–"],
    ["profile", scan.Profile],
    ["todos", String(scan.TodoTotal)],
  ]) {
    fields.append(el("dt", "", t("app.quality." + key)), el("dd", "", value));
  }
  section.append(fields);
  return section;
}

// What a criterion row can ask the screen to do.
type Fixes = { chooseFull: () => void; install: (tool: string, trigger: HTMLButtonElement) => void };

// Every part of the score: its value when measured, otherwise why not and how to fix it.
function criteria(scan: ScanView, details: Details, fixes: Fixes) {
  const section = el("section", "card");
  section.append(cardHead(t("app.quality.criteria"), "bars"));
  const list = el("ul", "criteria");
  let unexplained = false;
  for (const criterion of details.Criteria) {
    list.append(criterionRow(scan, details, criterion, fixes));
    if (!criterion.Measured && !details.GapsKnown) unexplained = true;
  }
  section.append(list);
  if (unexplained) section.append(notice(t("app.quality.gap.unrecorded")));
  if (details.NotRun.length) {
    const log = el("details", "scan-notes");
    log.append(el("summary", "", t("app.quality.notes", details.NotRun.length)));
    const lines = el("ul");
    for (const line of details.NotRun) lines.append(el("li", "", line));
    log.append(lines);
    section.append(log);
  }
  return section;
}

function criterionRow(scan: ScanView, details: Details, criterion: Criterion, fixes: Fixes) {
  const item = el("li", "criterion");
  item.dataset.measured = String(criterion.Measured);
  const head = el("div", "criterion-head");
  head.append(el("strong", "", t("app.quality.part." + criterion.Name)), el("span", "meta", t("app.quality.weight", criterion.Weight)));
  if (criterion.Measured) {
    const meter = el("meter");
    meter.min = 0;
    meter.max = 100;
    meter.low = 50;
    meter.high = 80;
    meter.optimum = 100;
    meter.value = criterion.Value;
    head.append(meter, el("span", "criterion-value", whole(criterion.Value)));
  } else {
    head.append(el("span", "criterion-missing", t("app.quality.unmeasured")));
  }
  item.append(head);
  if (criterion.Measured && criterion.Langs.length) {
    item.append(el("p", "meta", criterion.Langs.map(langName).join(", ")));
  }
  let offerFull = false;
  for (const gap of criterion.Gaps) {
    item.append(el("p", "criterion-gap", say(gapMessage(criterion.Name, gap, scan.Profile))));
    if (gap.Install) {
      const row = commandRow(t("app.quality.install"), gap.Install);
      const install: HTMLButtonElement = button(t("app.quality.installnow"), () => fixes.install(gap.Tool, install), "quiet");
      row.append(install);
      item.append(row);
    }
    if (wantsFullProfile(gap, scan.Profile)) offerFull = true;
  }
  if (!criterion.Measured && details.GapsKnown && !criterion.Gaps.length) {
    item.append(el("p", "criterion-gap", t("app.quality.gap.none")));
  }
  if (offerFull) item.append(button(t("app.quality.usefull"), fixes.chooseFull, "quiet"));
  return item;
}

// What the scan found, one kind at a time, worst first.
function findings(root: string, details: Details, state: { tab: string; query: string }) {
  const section = el("section", "card");
  section.append(cardHead(t("app.quality.findings"), "alert"));
  if (!details.Sections.length) {
    section.append(el("p", "meta", t("app.quality.nofindings")));
    return section;
  }
  if (!details.Sections.some(item => item.Name === state.tab)) state.tab = details.Sections[0].Name;
  const tabs = segmented(t("app.quality.findings"),
    details.Sections.map(item => [item.Name, `${t("app.quality.section." + item.Name)} (${whole(item.Total)})`]),
    state.tab, value => { state.tab = value; render(); });
  const filter = el("input");
  filter.type = "search";
  filter.placeholder = t("app.quality.filter");
  filter.setAttribute("aria-label", t("app.quality.filter"));
  filter.value = state.query;
  filter.addEventListener("input", () => { state.query = filter.value; render(); });
  const bar = el("div", "toolbar findings-bar");
  bar.append(tabs, filter);
  const body = el("div");
  section.append(bar, body);

  function render() {
    const current = details.Sections.find(item => item.Name === state.tab)!;
    const rows = current.Rows.filter(row => matches(row, state.query));
    const table = el("table", "findings");
    const tbody = el("tbody");
    for (const row of rows) {
      const tr = el("tr");
      for (const cell of cells(root, current, row)) {
        const td = el("td");
        td.append(cell);
        tr.append(td);
      }
      tbody.append(tr);
    }
    table.append(tbody);
    body.replaceChildren(rows.length ? table : el("p", "meta", t("app.quality.nomatch")));
    if (current.Total > current.Rows.length) body.append(el("p", "meta", t("app.quality.shown", current.Rows.length, current.Total)));
  }
  render();
  return section;
}

function fileLink(root: string, file: string, line = 0, end = 0) {
  const link = button(location(file, line, end), async () => {
    try { await App.OpenSource(root, file); }
    catch (error) { toast(errorText(error), "bad"); }
  }, "file-link");
  link.title = t("app.quality.openfile");
  return link;
}

function cells(root: string, section: Section, row: Finding): (HTMLElement | string)[] {
  const code = (text: string) => el("code", "", text);
  switch (section.Name) {
    case "duplication": {
      const other = el("span");
      other.append(el("span", "meta", t("app.quality.row.sameas") + " "), fileLink(root, row.Other, row.OtherLine));
      return [fileLink(root, row.File, row.Line, row.EndLine), other, t("app.quality.row.tokens", whole(row.Value))];
    }
    case "complexity":
      return [code(row.Name), fileLink(root, row.File, row.Line, row.EndLine), t("app.quality.row.complexity", whole(row.Value))];
    case "deadcode":
      return [code(row.Name), row.Kind, fileLink(root, row.File, row.Line, row.EndLine)];
    case "coverage":
      return [fileLink(root, row.File), t("app.quality.row.coverage", percent(row.Value), row.A, row.B)];
    case "todo":
      return [fileLink(root, row.File), t("app.quality.row.todos", whole(row.Value))];
    case "hotspots":
      return [fileLink(root, row.File), t("app.quality.row.hotspot", row.A, row.B), whole(row.Value)];
    case "checks": {
      const result = el("div");
      result.append(el("span", "check-status", t("app.quality.status." + row.Kind)));
      if (row.Reason) result.append(el("p", "meta", row.Reason));
      if (row.Kind === "failed" && row.Tail) result.append(el("pre", "log", row.Tail));
      return [code(row.Name), result, row.A ? `${(row.A / 1000).toLocaleString(lang(), { maximumFractionDigits: 1 })} s` : ""];
    }
    case "flaky":
      return [code(row.Name), row.Other, t("app.quality.row.flaky", row.A, row.B)];
    case "outdated":
      return [code(row.Name), row.Kind, `${row.From} → ${row.To}`];
  }
  return [row.File || row.Name];
}

// A scan without its JSON report still shows the parts that counted.
function partsOnly(scan: ScanView) {
  const section = el("section", "card");
  section.append(cardHead(t("app.quality.parts"), "quality"), notice(t("app.quality.nodetails")));
  if (scan.PartsOK && scan.Parts.length) {
    const parts = el("dl", "fields");
    for (const part of scan.Parts) {
      parts.append(el("dt", "", part.Label), el("dd", "", [part.Value, ...(part.Langs ?? [])].join(" · ")));
    }
    section.append(parts);
  }
  return section;
}

export function qualityView(panel: HTMLElement) {
  const picker = el("select");
  picker.setAttribute("aria-label", t("app.workflow.project"));
  const heading = pageHead(t("app.nav.quality"), picker);
  const actions = el("div", "toolbar");
  const profile = el("select");
  profile.setAttribute("aria-label", t("app.quality.profile.label"));
  profile.title = t("app.quality.profile.label");
  for (const name of profiles) {
    const option = el("option", "", t("app.quality.profile." + (name || "default")));
    option.value = name;
    profile.append(option);
  }
  const run = iconButton("play", t("app.quality.run"), () => void runScan(), "primary");
  const open = iconButton("external", t("app.quality.open"), () => void openReport());
  actions.append(profile, run, open);
  const message = notice("");
  const launchInfo = el("div");
  const content = el("div");
  panel.replaceChildren(heading, actions, message, launchInfo, content);

  let project: ProjectView | undefined;
  let latest: ScanView | null = null;
  let shown = "";
  let version = 0;
  let launching = false, saving = false, closed = false;
  const findingState = { tab: "", query: "" };

  function controls() {
    picker.disabled = !picker.options.length || saving || launching;
    actions.hidden = !project;
    run.disabled = launching || !project?.CLIFound || project.Launch.Active;
    profile.disabled = launching || saving || !project;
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

  function show(view: Awaited<ReturnType<typeof App.Quality>>, root: string) {
    // A refresh for a launch event keeps the screen, its tab and filter, when the scan is the same.
    const key = view.Latest ? `${root}|${view.Latest.ID}|${view.Series.reduce((n, s) => n + s.Points.length, 0)}` : `${root}|`;
    if (key === shown) return;
    shown = key;
    const scan = view.Latest;
    if (!scan) {
      content.replaceChildren(empty(t("app.quality.empty"), "quality"));
      return;
    }
    const cards: HTMLElement[] = [summary(scan)];
    if (scan.Details) {
      const fixes = {
        chooseFull: () => void chooseProfile("full"),
        install: (tool: string, trigger: HTMLButtonElement) => void installTool(tool, trigger),
      };
      cards.push(criteria(scan, scan.Details, fixes), findings(root, scan.Details, findingState));
    } else {
      cards.push(partsOnly(scan));
    }
    cards.push(trend(view.Series));
    content.replaceChildren(...cards);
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
        shown = "";
        findingState.tab = "";
        findingState.query = "";
        content.replaceChildren();
      }
      project = next;
      controls();
      if (!next) {
        shown = "";
        content.replaceChildren(empty(t("app.project.empty"), "projects"));
        return;
      }
      const [view, chosen] = await Promise.all([App.Quality(next.Root), App.ScanProfile(next.Root)]);
      if (request !== version) return;
      latest = view.Latest;
      if (!saving) profile.value = chosen;
      show(view, next.Root);
      controls();
    } catch (error) {
      if (request === version) message.textContent = errorText(error);
    }
  }

  async function chooseProfile(name: string) {
    if (!project) return;
    const root = project.Root;
    profile.value = name;
    saving = true;
    controls();
    try {
      await App.SetScanProfile(root, name);
      if (name) toast(t("app.quality.profile.chosen", name), "good");
    } catch (error) {
      message.textContent = errorText(error);
      void refresh();
    } finally {
      saving = false;
      controls();
    }
  }

  profile.addEventListener("change", () => void chooseProfile(profile.value));

  picker.addEventListener("change", async () => {
    const root = picker.value;
    project = undefined;
    latest = null;
    shown = "";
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

  // Installs a tool the scan missed; the next scan measures it.
  async function installTool(tool: string, trigger: HTMLButtonElement) {
    if (!project || trigger.disabled) return;
    const root = project.Root;
    trigger.disabled = true;
    trigger.textContent = t("app.quality.installing");
    message.textContent = "";
    try {
      await App.InstallTool(root, tool);
      toast(t("app.quality.installed", tool), "good");
      trigger.replaceWith(button(t("app.quality.rescan"), () => void runScan(), "quiet"));
    } catch (error) {
      if (project?.Root === root) message.textContent = errorText(error);
      trigger.disabled = false;
      trigger.textContent = t("app.quality.installnow");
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
      shown = "";
      void refresh();
    }
  }

  controls();
  void refresh();
  return { refresh, close() { closed = true; ++version; } };
}
