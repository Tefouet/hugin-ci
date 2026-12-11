import * as App from "../bindings/github.com/Tefouet/hugin-ci/desktop/app";
import type { LiveState, RunDetail, RunRow } from "../bindings/github.com/Tefouet/hugin-ci/desktop/services/models";
import type { Cursor } from "../bindings/github.com/Tefouet/hugin-ci/internal/record/models";
import { t } from "./i18n";
import { partialCount } from "./job-run";
import { provenanceLine } from "./provenance";
import { checks, status } from "./live";
import { SelectedRun } from "./selected-run";
import { historyRowState } from "./history-row";
import { locateLine, projectRoot } from "./failure";
import { failureBlock } from "./failure-block";
import { trustBlock } from "./trust-block";
import { logWriter } from "./log";
import { stepsPanel } from "./run-steps";
import { button, clock, duration, el, empty, errorText, iconButton, notice, pageHead, segmented, toast } from "./ui";

// A finished check or scan can be launched again on the same project.
function rerunButton(row: RunRow, onError: (message: string) => void) {
  const launch = row.Kind === "verify" ? App.RunCheck : row.Kind === "scan" ? App.RunScan : undefined;
  if (!launch || row.State === "running") return undefined;
  const control = iconButton("refresh", t("app.history.rerun"), async () => {
    control.disabled = true;
    try {
      const projects = await App.Projects();
      const project = projects.find(item => item.Name === row.Project);
      if (!project) throw new Error(t("app.history.rerunmissing"));
      await launch(project.Root);
      toast(t(row.Kind === "scan" ? "app.toast.scan" : "app.toast.verify", row.Project));
    } catch (error) {
      onError(errorText(error));
    } finally {
      control.disabled = false;
    }
  }, "rerun");
  return control;
}

// Saves the run's full log where the user chooses, through the native dialog.
function exportButton(row: RunRow, onError: (message: string) => void) {
  const control = iconButton("download", t("app.log.export"), async () => {
    control.disabled = true;
    try {
      const path = await App.ExportLog(row.ID);
      if (path) toast(t("app.log.exported", path), "good");
    } catch (error) {
      onError(errorText(error));
    } finally {
      control.disabled = false;
    }
  }, "export-log");
  return control;
}

function detailHeader({ Row: row, Checks, Provenance }: RunDetail, rerun?: HTMLElement, exporter?: HTMLElement) {
  const header = el("header");
  const top = el("div", "row");
  top.append(el("h2", "project-name", row.Project), status(row.State));
  const actions = el("span", "detail-actions");
  if (exporter) actions.append(exporter);
  if (rerun) actions.append(rerun);
  if (actions.childElementCount) top.append(actions);
  const fields = el("dl", "fields");
  function field(key: string, value: string | HTMLElement) {
    const entry = el("dd");
    entry.append(value);
    fields.append(el("dt", "", t("app.field." + key)), entry);
  }
  field("branch", row.Branch || "–");
  field("kind", row.Kind);
  field("source", ["git", "app", "manual"].includes(row.Source) ? t("app.source." + row.Source) : row.Source);
  field("start", new Date(row.Started).toLocaleString(document.documentElement.lang));
  if (row.State === "running") field("duration", clock(row.Started));
  else if (row.Ended && !row.Ended.startsWith("0001-")) {
    field("duration", duration(Date.parse(row.Ended) - Date.parse(row.Started)));
  } else field("duration", "–");
  header.append(top, fields, el("p", "meta provenance", provenanceLine(Provenance, t)));
  const partial = row.Kind === "workflow" ? partialCount(Checks ?? []) : undefined;
  if (partial) header.append(el("p", "meta", t("app.history.partial", partial.run, partial.total)));
  header.append(checks(Checks, row.State === "running"));
  return header;
}

export function historyView(panel: HTMLElement, snapshot?: LiveState, openID?: string) {
  const search = el("input");
  search.type = "search";
  search.placeholder = t("app.history.search");
  search.setAttribute("aria-label", search.placeholder);
  let outcome = "";
  const filter = segmented(t("app.field.result"),
    ["", "passed", "failed", "interrupted", "skipped"].map(state => [state, state ? t("app.state." + state) : t("app.history.all")]),
    outcome, value => { outcome = value; invalidate(); void page(null); });
  const toolbar = el("div", "toolbar");
  toolbar.append(search, filter);
  const split = el("div", "history-split");
  const left = el("div", "history-list");
  const list = el("div", "rows");
  const message = notice("");
  const more = button(t("app.history.more"), () => void page(cursor));
  more.hidden = true;
  left.append(list, message, more);
  const pane = el("section", "detail");
  pane.append(empty(t("app.history.select"), "history"));
  split.append(left, pane);
  panel.replaceChildren(pageHead(t("app.nav.history")), toolbar, split);

  let cursor: Cursor | null = null;
  let generation = 0;
  let debounce: number | undefined;
  let selected: SelectedRun | undefined;
  let selectedID = "";
  let steps: ReturnType<typeof stepsPanel> | undefined;
  let stepsActive = false;
  let paged = false;

  function runButton(row: RunRow) {
    const b = button("", () => select(row.ID), "history-row");
    b.dataset.id = row.ID;
    b.setAttribute("aria-pressed", String(row.ID === selectedID));
    const head = el("span", "row");
    head.append(el("strong", "project-name", row.Project), status(row.State));
    const meta = el("span", "row meta");
    meta.append(el("span", "branch", row.Branch), el("code", "kind", row.Kind),
      el("span", "date", new Date(row.Started).toLocaleString(document.documentElement.lang,
        { dateStyle: "short", timeStyle: "short" })));
    b.append(head, meta);
    return b;
  }

  function updateVisibleStates(state: LiveState) {
    const runs = [...(state.Running ?? []), ...(state.Recent ?? [])];
    const states = new Map(runs.map(run => [run.ID, run.State]));
    list.querySelectorAll("button").forEach(row => {
      const label = row.querySelector<HTMLElement>(".status");
      if (!label) return;
      const shown = label.dataset.state!;
      void historyRowState(row.dataset.id!, shown, states, App.Detail).then(value => {
        if (snapshot === state && list.contains(label) && value !== shown) label.replaceWith(status(value));
      }).catch(error => {
        if (snapshot === state && list.contains(label)) message.textContent = errorText(error);
      });
    });
  }

  async function page(after: Cursor | null) {
    const version = ++generation;
    const initial = snapshot;
    if (after) paged = true;
    more.disabled = true;
    try {
      const result = await App.HistoryPage(outcome, search.value, after);
      if (version !== generation) return;
      const scroll = left.scrollTop;
      if (!after) list.replaceChildren();
      for (const row of result.Runs) list.append(runButton(row));
      if (snapshot && (after || snapshot !== initial)) updateVisibleStates(snapshot);
      cursor = result.Next;
      more.hidden = !cursor;
      message.textContent = list.childElementCount ? "" : t(snapshot?.NoHistory ? "app.nohistory" : "app.history.empty");
      left.scrollTop = scroll;
      if (!after) list.querySelector<HTMLElement>('[aria-pressed="true"]')?.scrollIntoView({ block: "nearest" });
    } catch (error) {
      if (version === generation) message.textContent = errorText(error);
    } finally {
      if (version === generation) more.disabled = false;
    }
  }

  let detailError = notice("");
  function refresh(detail: boolean) {
    const current = selected;
    void current?.refresh(detail).catch(error => {
      if (selected === current) detailError.textContent = errorText(error);
    });
  }

  function select(id: string) {
    selected?.close();
    steps?.close();
    steps = undefined;
    selectedID = id;
    list.querySelectorAll("button").forEach(b => b.setAttribute("aria-pressed", String(b.dataset.id === id)));
    const header = el("div");
    const log = el("pre", "log");
    log.tabIndex = 0;
    log.setAttribute("aria-label", t("app.field.log"));
    const write = logWriter(log);
    const missing = notice("");
    detailError = notice("");
    // A workflow run with recorded steps shows them first; its flat log then
    // folds behind a toggle, one click away.
    const logBlock = el("div", "log-block");
    logBlock.append(el("h3", "", t("app.field.log")), log, missing);
    const logToggle = button(t("app.steps.showlog"), () => {
      logBlock.hidden = !logBlock.hidden;
      logToggle.textContent = t(logBlock.hidden ? "app.steps.showlog" : "app.steps.hidelog");
    }, "quiet log-toggle");
    logToggle.hidden = true;
    const stepsSlot = el("div");
    const failureSlot = el("div");
    let failureAsked = false;
    // Unfolds the log and selects the line the summary points at.
    const showLogLine = (number: number) => {
      logBlock.hidden = false;
      logToggle.textContent = t("app.steps.hidelog");
      const chunks = Array.from(log.childNodes, node => node.textContent ?? "");
      const at = number > 0 ? locateLine(chunks, number) : undefined;
      const node = at && log.childNodes[at.chunk];
      const text = node && (node.nodeType === Node.TEXT_NODE ? node : node.firstChild);
      if (!at || !text) return;
      const end = chunks[at.chunk].indexOf("\n", at.offset);
      const range = document.createRange();
      range.setStart(text, at.offset);
      range.setEnd(text, end < 0 ? chunks[at.chunk].length : end);
      const rect = range.getBoundingClientRect();
      log.scrollTop += rect.top - log.getBoundingClientRect().top - log.clientHeight / 3;
      log.focus({ preventScroll: true });
      const selection = window.getSelection();
      selection?.removeAllRanges();
      selection?.addRange(range);
    };
    const showFailure = async (detail: RunDetail) => {
      const row = detail.Row;
      const [summary, projects] = await Promise.all([App.Failure(id), App.Projects().catch(() => [])]);
      if (selectedID !== id) return;
      const root = projectRoot(projects, row.Project);
      const approval = root ? await trustBlock(detail, root) : undefined;
      if (selectedID !== id) return;
      const block = failureBlock(summary, {
        root,
        onLine: (unit, line) => {
          if (unit.Kind === "step" && steps?.focus(unit)) return;
          showLogLine(line.LogLine);
        },
      });
      failureSlot.replaceChildren(...[approval, block].filter(node => node !== undefined));
    };
    pane.replaceChildren(header, failureSlot, stepsSlot, logToggle, logBlock, detailError);
    selected = new SelectedRun({
      detail: () => App.Detail(id),
      log: offset => App.Log(id, offset),
      show: detail => {
        const fail = (text: string) => {
          detailError.textContent = text;
          toast(text, "bad");
        };
        header.replaceChildren(detailHeader(detail, rerunButton(detail.Row, fail), exportButton(detail.Row, fail)));
        detailError.textContent = "";
        // Once per selection, as soon as the run is known to have failed.
        if (detail.Row.State === "failed" && !failureAsked) {
          failureAsked = true;
          void showFailure(detail).catch(error => {
            if (selectedID === id) detailError.textContent = errorText(error);
          });
        }
        if (detail.Row.Kind !== "workflow" || selectedID !== id) return;
        stepsActive = detail.Row.State === "running";
        if (!steps) {
          steps = stepsPanel(id, present => {
            logToggle.hidden = !present;
            logBlock.hidden = present;
            logToggle.textContent = t(present ? "app.steps.showlog" : "app.steps.hidelog");
          });
          stepsSlot.replaceChildren(steps.element);
        }
        void steps.update(stepsActive, detail.Checks ?? []).catch(error => {
          if (selectedID === id) detailError.textContent = errorText(error);
        });
      },
      append: text => {
        const atBottom = log.scrollHeight - log.clientHeight - log.scrollTop <= 2;
        missing.textContent = "";
        log.hidden = false;
        write(text);
        if (atBottom) log.scrollTop = log.scrollHeight;
      },
      gone: () => {
        log.hidden = true;
        missing.textContent = t("app.log.gone");
      },
    });
    refresh(true);
  }

  function invalidate() {
    generation++;
    cursor = null;
    paged = false;
    more.hidden = true;
    list.replaceChildren();
    message.textContent = "";
    selected?.close();
    selected = undefined;
    steps?.close();
    steps = undefined;
    selectedID = "";
    pane.replaceChildren(empty(t("app.history.select"), "history"));
    window.clearTimeout(debounce);
    debounce = undefined;
  }

  // Up and down move the selection like a native source list.
  list.addEventListener("keydown", event => {
    if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
    const rows = Array.from(list.querySelectorAll<HTMLButtonElement>("button.history-row"));
    const next = rows[rows.indexOf(document.activeElement as HTMLButtonElement) + (event.key === "ArrowDown" ? 1 : -1)];
    if (!next || !rows.includes(document.activeElement as HTMLButtonElement)) return;
    event.preventDefault();
    next.focus();
    next.click();
  });

  search.oninput = () => {
    invalidate();
    debounce = window.setTimeout(() => { debounce = undefined; void page(null); }, 250);
  };
  if (openID) select(openID);
  void page(null);
  return {
    live(state: LiveState) {
      snapshot = state;
      refresh(true);
      updateVisibleStates(state);
      if (!paged && debounce === undefined) void page(null);
    },
    logTick() {
      refresh(false);
      // While a workflow runs, its steps follow the log's pace.
      if (stepsActive) void steps?.update(true).catch(() => undefined);
    },
    close() { invalidate(); },
  };
}
