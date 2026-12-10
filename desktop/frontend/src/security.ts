import * as App from "../bindings/github.com/Tefouet/hugin-ci/desktop/app";
import type { ProjectView } from "../bindings/github.com/Tefouet/hugin-ci/desktop/models";
import type { SecurityFinding, SecuritySection, SecurityView } from "../bindings/github.com/Tefouet/hugin-ci/desktop/services/models";
import { commandRow } from "./copy";
import { exitText, launchLabel, t } from "./i18n";
import { installRow, installTool } from "./install";
import { scanProgress } from "./scan-progress";
import { location } from "./quality-model";
import {
  type Message, categoryKey, gapMessage, matches, packageText, severityCounts, severityKey,
  shortFingerprint, sortFindings, sortLicenses, statusKey, total,
} from "./security-model";
import { button, cardHead, el, empty, errorText, iconButton, notice, pageHead, projectOptions, segmented, toast } from "./ui";

function say([key, ...values]: Message) {
  return t(key, ...values);
}

function lang() {
  return document.documentElement.lang;
}

function whole(value: number) {
  return value.toLocaleString(lang(), { maximumFractionDigits: 0 });
}

function severityChip(severity: string, count?: number) {
  const chip = el("span", "severity", count == null ? t(severityKey(severity)) : `${whole(count)} ${t(severityKey(severity))}`);
  chip.dataset.severity = severity;
  if (count === 0) chip.dataset.zero = "true";
  return chip;
}

// Counts by severity, then what changed since the previous security scan.
function summary(view: SecurityView) {
  const scan = view.Scan!;
  const section = el("section", "card");
  section.append(cardHead(t("app.security.summary"), "shield"));
  if (view.Older) section.append(notice(t("app.security.older")));
  const chips = el("div", "severity-chips");
  for (const [severity, count] of severityCounts(view.Counts)) chips.append(severityChip(severity, count));
  section.append(chips);

  const changes = el("div", "security-changes");
  changes.append(el("p", "meta", t("app.security.counted", total(view.Counts))));
  const line = (key: string, count: number, tone: string) => {
    const node = el("p", "", t(key, count));
    if (count) node.dataset.tone = tone;
    return node;
  };
  changes.append(line("app.security.new", view.New, "bad"), line("app.security.fixed", view.Fixed, "good"));
  if (view.Unchecked) changes.append(el("p", "meta", t("app.security.unchecked", view.Unchecked)));
  section.append(changes);

  const fields = el("dl", "fields");
  for (const [key, value] of [
    ["date", new Date(scan.At).toLocaleString(lang())],
    ["commit", scan.Commit.slice(0, 7) || "–"],
    ["profile", scan.Profile],
  ]) {
    fields.append(el("dt", "", t("app.quality." + key)), el("dd", "", value));
  }
  section.append(fields);
  return section;
}

function fileLink(root: string, file: string, line = 0) {
  const link = button(location(file, line), async () => {
    try { await App.OpenSource(root, file); }
    catch (error) { toast(errorText(error), "bad"); }
  }, "file-link");
  link.title = t("app.quality.openfile");
  return link;
}

function fingerprint(value: string) {
  const node = el("span", "fingerprint");
  const code = el("code", "", shortFingerprint(value));
  code.title = t("app.security.fingerprint");
  const copy = button(t("app.workflow.copy"), async () => {
    const copied = await App.CopyText(value).catch(() => false);
    toast(t(copied ? "app.security.copied" : "app.workflow.copyfailed"), copied ? "good" : "bad");
  }, "quiet");
  copy.setAttribute("aria-label", `${t("app.workflow.copy")} ${value}`);
  node.append(code, copy);
  return node;
}

function findingRow(root: string, row: SecurityFinding) {
  const tr = el("tr");
  if (row.Status) tr.className = "accepted";
  const what = el("td");
  const title = el("div", "finding-title");
  title.append(el("strong", "", row.Title || row.Rule));
  if (row.New && !row.Status) title.append(el("span", "badge-new", t("app.security.badge.new")));
  what.append(title);
  const details = el("p", "meta");
  details.append(el("code", "", row.Rule), ` · ${row.Tool}`);
  what.append(details);
  if (row.Redacted) what.append(el("code", "redacted", row.Redacted));
  if (row.Status) {
    const status = el("p", "finding-status", t(statusKey(row.Status)));
    if (row.Reason) status.append(el("span", "meta", ` · ${row.Reason}`));
    what.append(status);
  }
  const where = el("td");
  if (row.File) where.append(fileLink(root, row.File, row.Line));
  const pkg = packageText(row);
  if (pkg) where.append(el("p", "meta", pkg));
  const print = el("td");
  if (row.Fingerprint) print.append(fingerprint(row.Fingerprint));
  const severity = el("td");
  severity.append(severityChip(row.Severity));
  tr.append(severity, what, where, print);
  return tr;
}

// What the scan found, one category at a time, worst first.
function findings(root: string, sections: SecuritySection[], state: { tab: string; query: string }) {
  const section = el("section", "card");
  section.append(cardHead(t("app.security.findings"), "alert"));
  if (!sections.length) {
    section.append(el("p", "meta", t("app.security.nofindings")));
    return section;
  }
  if (!sections.some(item => item.Name === state.tab)) state.tab = sections[0].Name;
  const tabs = segmented(t("app.security.findings"),
    sections.map(item => [item.Name, `${t(categoryKey(item.Name))} (${whole(item.Total)})`]),
    state.tab, value => { state.tab = value; render(); });
  const filter = el("input");
  filter.type = "search";
  filter.placeholder = t("app.security.filter");
  filter.setAttribute("aria-label", t("app.security.filter"));
  filter.value = state.query;
  filter.addEventListener("input", () => { state.query = filter.value; render(); });
  const bar = el("div", "toolbar findings-bar");
  bar.append(tabs, filter);
  const body = el("div");
  section.append(bar, body);

  function render() {
    const current = sections.find(item => item.Name === state.tab)!;
    const rows = sortFindings(current.Rows.filter(row => matches(row, state.query)));
    const table = el("table", "findings security-findings");
    const tbody = el("tbody");
    for (const row of rows) tbody.append(findingRow(root, row));
    table.append(tbody);
    body.replaceChildren(rows.length ? table : el("p", "meta", t("app.quality.nomatch")));
    if (current.Total > current.Rows.length) body.append(el("p", "meta", t("app.quality.shown", current.Rows.length, current.Total)));
  }
  render();
  return section;
}

// The tools the scan missed, with how to install them, and the scan log.
function gaps(view: SecurityView, install: (tool: string, trigger: HTMLButtonElement) => void) {
  const section = el("section", "card");
  section.append(cardHead(t("app.security.gaps"), "download"));
  const list = el("ul", "criteria");
  for (const gap of view.Gaps) {
    const item = el("li", "criterion");
    item.append(el("p", "criterion-gap", say(gapMessage(gap))));
    if (gap.Install) item.append(installRow(gap.Install, trigger => install(gap.Tool, trigger)));
    else if (gap.Site) item.append(commandRow(t("app.security.site"), gap.Site));
    list.append(item);
  }
  section.append(list);
  if (view.NotRun.length) {
    const log = el("details", "scan-notes");
    log.append(el("summary", "", t("app.quality.notes", view.NotRun.length)));
    const lines = el("ul");
    for (const line of view.NotRun) lines.append(el("li", "", line));
    log.append(lines);
    section.append(log);
  }
  return section;
}

function table(headers: string[], rows: (HTMLElement | string)[][], className = "") {
  const node = el("table", "findings data-table " + className);
  const head = el("thead");
  const headRow = el("tr");
  for (const header of headers) headRow.append(el("th", "", header));
  head.append(headRow);
  const body = el("tbody");
  for (const cells of rows) {
    const tr = el("tr");
    for (const cell of cells) {
      const td = el("td");
      td.append(cell);
      tr.append(td);
    }
    body.append(tr);
  }
  node.append(head, body);
  return node;
}

function tools(view: SecurityView) {
  const section = el("section", "card");
  section.append(cardHead(t("app.security.tools"), "terminal"));
  if (!view.Tools.length) {
    section.append(el("p", "meta", t("app.security.notools")));
    return section;
  }
  const rows = view.Tools.map(tool => {
    const state = el("span", "tool-state", t(tool.Ran ? "app.security.tool.ran" : "app.security.tool.failed"));
    state.dataset.tone = tool.Ran ? "good" : "bad";
    return [el("code", "", tool.Name), tool.Version || "–", t(categoryKey(tool.Category)), state, tool.DBDate || "–"];
  });
  section.append(table(["name", "version", "category", "state", "db"].map(key => t("app.security.tool." + key)), rows));
  return section;
}

function licenses(view: SecurityView) {
  const section = el("section", "card");
  section.append(cardHead(t("app.security.licenses"), "bars"));
  if (!view.Licenses.length) {
    section.append(el("p", "meta", t("app.security.nolicenses")));
  } else {
    const rows = sortLicenses(view.Licenses).map(item => {
      const name = el("span", item.Denied ? "license-denied" : "", item.Name);
      if (item.Denied) name.append(el("span", "badge-denied", t("app.security.license.denied")));
      return [el("code", "", item.Package), item.Version, name];
    });
    section.append(table([t("app.security.license.package"), t("app.security.tool.version"), t("app.security.license.name")], rows, "licenses"));
    if (view.LicenseTotal > view.Licenses.length) section.append(el("p", "meta", t("app.quality.shown", view.Licenses.length, view.LicenseTotal)));
  }
  return section;
}

function sbom(root: string, view: SecurityView) {
  const section = el("section", "card");
  section.append(cardHead(t("app.security.sbom"), "folder"));
  if (!view.SBOM) {
    section.append(el("p", "meta", t("app.security.nosbom")));
    return section;
  }
  const row = el("div", "port-command");
  row.append(el("code", "", view.SBOM));
  if (view.SBOMExists) {
    row.append(iconButton("folder", t("app.security.sbom.reveal"), async () => {
      try { await App.RevealFile(root, view.SBOM); }
      catch (error) { toast(errorText(error), "bad"); }
    }, "quiet"));
  } else {
    row.append(el("span", "meta", t("app.security.sbom.missing")));
  }
  section.append(row);
  return section;
}

export function securityView(panel: HTMLElement) {
  const picker = el("select");
  picker.setAttribute("aria-label", t("app.workflow.project"));
  const heading = pageHead(t("app.nav.security"), picker);
  const actions = el("div", "toolbar");
  const toggle = el("label", "switch");
  const input = el("input");
  input.type = "checkbox";
  input.setAttribute("role", "switch");
  toggle.title = t("app.security.switch.hint");
  const label = el("span");
  label.append(el("span", "", t("app.security.switch")), el("span", "meta", t("app.security.switch.sub")));
  toggle.append(input, label);
  const run = iconButton("play", t("app.quality.run"), () => void runScan(), "primary");
  const open = iconButton("external", t("app.quality.open"), () => void openReport());
  // Actions first, the per-project setting apart on the right.
  actions.append(run, open, toggle);
  const message = notice("");
  const launchInfo = el("div");
  const progress = scanProgress();
  const content = el("div");
  panel.replaceChildren(heading, actions, message, launchInfo, progress.element, content);

  let project: ProjectView | undefined;
  let view: SecurityView | null = null;
  let shown = "";
  let version = 0;
  let launching = false, saving = false, closed = false;
  const findingState = { tab: "", query: "" };

  function controls() {
    picker.disabled = !picker.options.length || saving || launching;
    actions.hidden = !project;
    run.disabled = launching || !project?.CLIFound || project.Launch.Active;
    input.disabled = launching || saving || !project;
    open.disabled = !view?.Scan?.HTMLExists;
    launchInfo.replaceChildren();
    progress.track(project?.Root ?? "", project?.Launch);
    if (!project) return;
    const launch = project.Launch;
    if (!project.CLIFound) launchInfo.append(notice(t("app.err.nocli")));
    // A running scan shows its progress card instead.
    if (launch.Active && launch.Kind !== "scan") {
      launchInfo.append(notice(t("app.project.active", launchLabel(launch.Kind, launch.File, launch.Job))));
    } else if (launch.Kind === "scan" && !launch.ScanID) {
      if (launch.ExitCode != null) launchInfo.append(el("p", "meta", exitText(launch.ExitCode)));
      if (launch.Error) launchInfo.append(notice(launch.Error));
      if (launch.Output) launchInfo.append(el("pre", "log", launch.Output));
    }
  }

  function show(next: SecurityView, root: string) {
    // A refresh for a launch event keeps the screen, its tab and filter, when the scan is the same.
    // While a scan runs, its progress card stands in for the empty state.
    const scanning = progress.busy;
    const key = `${root}|${next.Scan?.ID ?? ""}|${next.Older}|${next.Gaps.map(gap => gap.Tool).join(",")}|${!next.Scan && scanning}`;
    if (key === shown) return;
    shown = key;
    if (!next.Scan) {
      if (scanning) content.replaceChildren();
      else content.replaceChildren(empty(t("app.security.empty"), "shield"));
      return;
    }
    const cards: HTMLElement[] = [summary(next), findings(root, next.Sections, findingState)];
    if (next.Gaps.length || next.NotRun.length) cards.push(gaps(next, install));
    cards.push(tools(next), licenses(next), sbom(root, next));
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
        view = null;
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
      const [loaded, on] = await Promise.all([App.Security(next.Root), App.ScanSecurity(next.Root)]);
      if (request !== version) return;
      view = loaded;
      if (!saving) input.checked = on;
      show(loaded, next.Root);
      controls();
    } catch (error) {
      if (request === version) message.textContent = errorText(error);
    }
  }

  input.addEventListener("change", async () => {
    if (!project) return;
    const { Root: root, Name: name } = project;
    const on = input.checked;
    saving = true;
    controls();
    try {
      await App.SetScanSecurity(root, on);
      toast(t(on ? "app.security.switch.on" : "app.security.switch.off", name), "good");
    } catch (error) {
      message.textContent = errorText(error);
      void refresh();
    } finally {
      saving = false;
      controls();
    }
  });

  picker.addEventListener("change", async () => {
    const root = picker.value;
    project = undefined;
    view = null;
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

  function install(tool: string, trigger: HTMLButtonElement) {
    if (!project) return;
    const root = project.Root;
    void installTool(root, tool, trigger, {
      report: text => { if (project?.Root === root) message.textContent = text; },
      rescan: () => void runScan(),
    });
  }

  async function openReport() {
    const scan = view?.Scan;
    if (!scan?.HTMLExists) return;
    message.textContent = "";
    try { await App.OpenReport(scan.ID); }
    catch (error) {
      if (view?.Scan?.ID !== scan.ID) return;
      message.textContent = errorText(error);
      shown = "";
      void refresh();
    }
  }

  controls();
  void refresh();
  return { refresh, close() { closed = true; ++version; progress.close(); } };
}
