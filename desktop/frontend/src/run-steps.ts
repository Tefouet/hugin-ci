import * as App from "../bindings/github.com/Tefouet/hugin-ci/desktop/app";
import type { Step, StepJob, StepVariant } from "../bindings/github.com/Tefouet/hugin-ci/internal/act/models";
import { t } from "./i18n";
import { status } from "./live";
import { lineKind } from "./log";
import { button, clock, el } from "./ui";
import {
  Folding, defaultOpen, formatSpan, jobRows, pickVariant, stepKey, stepStates, tailLines, variantKey, variantState,
  variantTitle,
} from "./steps-tree";

const ansi = /\x1b\[[0-?]*[ -/]*[@-~]/g;

export interface FocusTarget { Job: string; Caller: string; Variant: string; StepIndex: number }

interface StepNode {
  row: HTMLElement;
  head: HTMLButtonElement;
  meta: HTMLElement;
  log: HTMLElement;
  rendered: number;
  hidden: number;
}

function lineNode(text: string, raw: boolean) {
  const clean = text.replace(ansi, "");
  const span = document.createElement("span");
  const kind = raw ? lineKind(clean) : "act";
  if (kind) span.className = "log-" + kind;
  span.textContent = clean + "\n";
  return span;
}

// The step-by-step view of a workflow run, like GitHub's run page: jobs and
// matrix variants on the left, the selected variant's steps on the right,
// each unfolding into its log. update() re-reads the steps file; the DOM is
// patched in place so scroll positions and folding survive each poll.
export function stepsPanel(runID: string, onSteps: (present: boolean) => void) {
  const root = el("section", "run-steps");
  root.hidden = true;
  const jobsNav = el("nav", "run-jobs");
  jobsNav.setAttribute("aria-label", t("app.steps.jobs"));
  const stepsBox = el("div", "run-step-list");
  const title = el("h3", "run-step-title");
  const list = el("ol", "run-step-items");
  const note = el("p", "meta");
  stepsBox.append(title, list, note);
  root.append(jobsNav, stepsBox);

  const folding = new Folding();
  let selected = "";
  let nodes = new Map<string, StepNode>();
  let nodesFor = "";
  let jobs: StepJob[] = [];
  let checks: { ID: string; Status: string }[] = [];
  let truncated = false;
  let active = false;
  let closed = false;
  let reading: Promise<void> | undefined;
  let again = false;
  let present: boolean | undefined;
  let wanted: FocusTarget | undefined;

  function current(): { job: StepJob; variant: StepVariant } | undefined {
    for (const job of jobs) {
      for (const variant of job.Variants ?? []) {
        if (variantKey(job, variant) === selected) return { job, variant };
      }
    }
    return undefined;
  }

  function variantButton(job: StepJob, variant: StepVariant, state: string, label: string, nested: boolean) {
    const key = variantKey(job, variant);
    const item = button("", () => {
      if (selected === key) return;
      selected = key;
      render();
    }, nested ? "run-job nested" : "run-job");
    item.setAttribute("aria-pressed", String(key === selected));
    const total = (variant.Steps ?? []).reduce((sum, step) => sum + (step.DurationMS || 0), 0);
    item.append(status(state, true), el("span", "run-job-name", label), el("span", "time", formatSpan(total)));
    return item;
  }

  // The jobs follow the run's history (every planned job, in source order,
  // with the state History shows). Matrix variants, and the jobs of a called
  // workflow, sit under their job.
  function renderJobs() {
    jobsNav.replaceChildren();
    for (const row of jobRows(jobs, checks, active)) {
      if (row.kind === "variant") {
        jobsNav.append(variantButton(row.job, row.variant, row.state ?? variantState(row.variant, active), row.label, row.nested));
        continue;
      }
      const line = el("div", row.kind === "group" ? "run-job-group" : "run-job is-empty");
      line.append(status(row.state, true), el("span", "run-job-name", row.id));
      jobsNav.append(line);
    }
  }

  function stepMeta(step: Step, state: string) {
    if (state === "running" && step.Start) return clock(step.Start);
    return el("span", "time", formatSpan(step.DurationMS));
  }

  function fillLog(node: StepNode, step: Step) {
    const lines = step.Lines ?? [];
    const { shown, hidden } = tailLines(lines);
    const atBottom = node.log.scrollHeight - node.log.clientHeight - node.log.scrollTop <= 2;
    if (hidden !== node.hidden || node.rendered > lines.length) {
      // Past the cap the window slides: redraw it whole.
      node.log.replaceChildren();
      if (hidden) node.log.append(lineNode(t("app.steps.hidden", hidden), false));
      for (const line of shown) node.log.append(lineNode(line.Text, line.Raw));
    } else {
      for (const line of lines.slice(node.rendered)) node.log.append(lineNode(line.Text, line.Raw));
    }
    node.hidden = hidden;
    node.rendered = lines.length;
    if (!lines.length) {
      // Past the output budget, a step keeps its result but not its output.
      node.log.replaceChildren(lineNode(t(truncated ? "app.steps.cutlines" : "app.steps.nolines"), false));
    }
    if (atBottom) node.log.scrollTop = node.log.scrollHeight;
  }

  function renderSteps() {
    const pick = current();
    if (nodesFor !== selected) {
      nodes = new Map();
      nodesFor = selected;
      list.replaceChildren();
    }
    if (!pick) {
      title.textContent = "";
      return;
    }
    title.textContent = variantTitle(pick.job, pick.variant);
    const steps = pick.variant.Steps ?? [];
    const defaults = defaultOpen(steps, active);
    const states = stepStates(steps, active);
    steps.forEach((step, index) => {
      const key = stepKey(step, index);
      let node = nodes.get(key);
      if (!node) {
        const row = el("li", "run-step");
        const head = button("", () => {
          folding.toggle(selected, key, defaultOpen(current()?.variant.Steps ?? [], active));
          render();
        }, "run-step-head");
        const meta = el("span", "run-step-meta");
        const log = el("pre", "log step-log");
        log.tabIndex = 0;
        log.setAttribute("aria-label", t("app.steps.log", step.Name));
        row.append(head, log);
        list.append(row);
        node = { row, head, meta, log, rendered: 0, hidden: 0 };
        nodes.set(key, node);
      }
      const open = folding.isOpen(selected, key, defaults);
      const state = states[index];
      node.row.dataset.state = state;
      node.head.setAttribute("aria-expanded", String(open));
      const name = el("span", "run-step-name", step.Name);
      const parts: HTMLElement[] = [el("span", "chevron", open ? "▾" : "▸"), status(state, true), name];
      if (step.Stage && step.Stage !== "Main") parts.push(el("code", "kind", step.Stage));
      node.meta.replaceChildren(stepMeta(step, state));
      parts.push(node.meta);
      node.head.replaceChildren(...parts);
      node.log.hidden = !open;
      if (open) fillLog(node, step);
    });
  }

  function render() {
    selected = pickVariant(jobs, active, selected);
    renderJobs();
    renderSteps();
  }

  // Selects the wanted variant and unfolds the wanted step. Without recorded
  // steps yet, the target waits for the next read.
  function applyFocus() {
    const target = wanted;
    if (!target || !jobs.length) return;
    wanted = undefined;
    for (const job of jobs) {
      if (job.ID !== target.Job || (job.Caller ?? "") !== target.Caller) continue;
      const variant = (job.Variants ?? []).find(item => item.Name === target.Variant);
      if (!variant) continue;
      selected = variantKey(job, variant);
      const step = (variant.Steps ?? [])[target.StepIndex];
      render();
      if (!step) return;
      const key = stepKey(step, target.StepIndex);
      if (!folding.isOpen(selected, key, defaultOpen(variant.Steps ?? [], active))) {
        folding.toggle(selected, key, defaultOpen(variant.Steps ?? [], active));
        render();
      }
      nodes.get(key)?.row.scrollIntoView({ block: "nearest" });
      return;
    }
  }

  async function read() {
    do {
      again = false;
      const view = await App.Steps(runID);
      if (closed) return;
      const has = !view.Missing && (view.Steps.Jobs ?? []).length > 0;
      root.hidden = !has;
      if (has !== present) {
        present = has;
        onSteps(has);
      }
      if (!has) continue;
      jobs = view.Steps.Jobs ?? [];
      truncated = view.Steps.Truncated;
      note.textContent = truncated ? t("app.steps.truncated") : "";
      render();
      applyFocus();
    } while (again && !closed);
  }

  return {
    element: root,
    // Serialized like the log reads: a tick during a read asks for one more.
    // jobStates, when given, are the run's checks from its history detail.
    update(isActive: boolean, jobStates?: { ID: string; Status: string }[]): Promise<void> {
      if (closed) return Promise.resolve();
      active = isActive;
      if (jobStates) checks = jobStates;
      if (reading) {
        again = true;
        return reading;
      }
      reading = read().finally(() => { reading = undefined; });
      return reading;
    },
    // False when the run has no recorded steps to focus on.
    focus(target: FocusTarget): boolean {
      if (present === false) return false;
      wanted = target;
      applyFocus();
      return true;
    },
    close() { closed = true; },
  };
}
