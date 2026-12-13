import * as App from "../bindings/github.com/Tefouet/hugin-ci/desktop/app";
import type { ProjectView } from "../bindings/github.com/Tefouet/hugin-ci/desktop/models";
import type { FileView, LiveState } from "../bindings/github.com/Tefouet/hugin-ci/desktop/services/models";
import type { Summary } from "../bindings/github.com/Tefouet/hugin-ci/internal/failsum/models";
import type { Issue, Job } from "../bindings/github.com/Tefouet/hugin-ci/internal/workflows/models";
import { commandRow } from "./copy";
import { runnableEvents } from "./events";
import { layoutBoxes } from "./graph";
import { hasLines } from "./failure";
import { failureBlock } from "./failure-block";
import { exitText, launchLabel, t } from "./i18n";
import { status } from "./live";
import { needsChain, offlineAvailable } from "./job-run";
import { purgeConfirm } from "./purge-confirm";
import { logWriter } from "./log";
import { button, cardHead, el, empty, errorText, iconButton, notice, pageHead, projectOptions, toast, when } from "./ui";

function issues(items: Issue[]) {
  const section = el("section");
  if (items?.length) {
    section.append(el("h3", "", t("app.workflow.problems")));
    const list = el("ul", "workflow-issues");
    for (const issue of items) {
      list.append(el("li", "", `${issue.Line}:${issue.Col} · ${issue.Message}`));
    }
    section.append(list);
  }
  return section;
}

function badge(count: number) {
  const node = el("span", "count problems", String(count));
  node.setAttribute("aria-label", t("app.workflow.problemcount", count));
  node.title = t("app.workflow.problemcount", count);
  return node;
}

function jobDetail(job: Job, problems: Issue[], jobs: Job[], runJob: (id: string) => void) {
  const detail = el("section", "detail");
  detail.append(el("h2", "", job.Name || job.ID));
  const fields = el("dl", "fields");
  const matrix = job.MatrixKeys?.join(", ") || t(job.Matrix ? "app.workflow.yes" : "app.workflow.no");
  for (const [key, value] of [
    ["id", job.ID], ["runner", job.RunsOn?.join(", ")], ["needs", job.Needs?.join(", ")],
    ["matrix", matrix], ["uses", job.Uses],
  ]) {
    fields.append(el("dt", "", t("app.workflow." + key)), el("dd", "", value || "–"));
  }
  detail.append(fields);
  const run = button(t("app.workflow.runjob"), () => runJob(job.ID), "run-job");
  detail.append(run);
  const chain = needsChain(jobs, job.ID);
  if (chain.length) detail.append(el("p", "meta", t("app.workflow.alsoruns", chain.join(", "))));
  if (job.Steps?.length) {
    detail.append(el("h3", "", t("app.workflow.steps")));
    const list = el("ol", "workflow-steps");
    job.Steps.forEach((step, index) => {
      list.append(el("li", "", step.Name || step.Uses || t("app.workflow.step", index + 1)));
    });
    detail.append(list);
  }
  detail.append(issues(problems));
  return { detail, run };
}

const size = { width: 156, height: 48, columnGap: 36, rowGap: 16 };
const svgNS = "http://www.w3.org/2000/svg";

function drawGraph(view: FileView, problems: Map<string, Issue[] | undefined>, selected: string, select: (id: string) => void) {
  const jobs = new Map(view.File.Jobs.map(job => [job.ID, job]));
  const columnJobs = (ids: string[]) => ids.map(id => jobs.get(id)!);
  const columns = (view.Columns ?? []).map(columnJobs);
  const unresolved = columnJobs(view.Unresolved ?? []);
  const { boxes, edges } = layoutBoxes(columns, unresolved, size, 3);
  const graph = el("div", "job-graph");
  const stateSlots = new Map<string, HTMLElement>();
  const buttons = new Map<string, HTMLButtonElement>();
  const top = 30;
  // Leave room for the unresolved heading and the return path of a cyclic edge.
  const width = Math.max(0, ...boxes.map(b => b.x + size.width)) + 20;
  graph.style.width = width + "px";
  graph.style.height = (Math.max(0, ...boxes.map(b => b.y + size.height)) + top + 4) + "px";
  const svg = document.createElementNS(svgNS, "svg");
  svg.setAttribute("aria-hidden", "true");
  const marker = document.createElementNS(svgNS, "marker");
  marker.id = "workflow-arrow";
  for (const [key, value] of Object.entries({
    viewBox: "0 0 6 6", refX: "6", refY: "3", markerWidth: "6", markerHeight: "6", orient: "auto",
  })) marker.setAttribute(key, value);
  const tip = document.createElementNS(svgNS, "path");
  tip.setAttribute("d", "M0 0 L6 3 L0 6 Z");
  marker.append(tip);
  const defs = document.createElementNS(svgNS, "defs");
  defs.append(marker);
  svg.append(defs);
  for (const edge of edges) {
    const path = document.createElementNS(svgNS, "path");
    path.setAttribute("class", "dependency");
    path.setAttribute("transform", `translate(0 ${top})`);
    path.setAttribute("d", edge.path);
    path.setAttribute("marker-end", "url(#workflow-arrow)");
    svg.append(path);
  }
  graph.append(svg);
  if (unresolved.length) {
    const label = el("span", "unresolved", t("app.workflow.unresolved"));
    label.style.left = columns.length * (size.width + size.columnGap) + "px";
    graph.append(label);
  }
  for (const box of boxes) {
    const job = jobs.get(box.id)!;
    const node = button("", () => {
      buttons.forEach((control, id) => control.setAttribute("aria-pressed", String(id === job.ID)));
      select(job.ID);
    }, "job-box");
    buttons.set(job.ID, node);
    node.title = job.Name || job.ID;
    node.setAttribute("aria-pressed", String(selected === job.ID));
    Object.assign(node.style, { left: box.x + "px", top: (box.y + top) + "px",
      width: size.width + "px", height: size.height + "px" });
    const state = el("span", "job-state");
    stateSlots.set(job.ID, state);
    node.append(state, el("span", "job-name", node.title));
    const count = problems.get(job.ID)?.length;
    if (count) node.append(badge(count));
    graph.append(node);
  }
  return { graph, stateSlots };
}

export function workflowsView(panel: HTMLElement, canStop: boolean, snapshot?: LiveState,
  openRun?: (id: string) => void) {
  const picker = el("select");
  picker.setAttribute("aria-label", t("app.workflow.project"));
  const heading = pageHead(t("app.nav.workflows"), picker);
  const toolbar = el("div", "toolbar");
  const check = iconButton("refresh", t("app.workflow.check"), () => void load());
  const event = el("select");
  event.setAttribute("aria-label", t("app.workflow.event"));
  // Where the project's workflows run, saved per project by the app.
  const runner = el("select");
  runner.setAttribute("aria-label", t("app.workflow.runnerchoice"));
  for (const [value, label] of [["docker", t("app.workflow.runner.docker")], ["host", t("app.workflow.runner.host")]]) {
    const option = el("option", "", label);
    option.value = value;
    runner.append(option);
  }
  // Whether the jobs run without network, saved per project by the app.
  const offlineSwitch = el("label", "switch");
  const offline = el("input");
  offline.type = "checkbox";
  offline.setAttribute("role", "switch");
  offlineSwitch.title = t("app.workflow.offline.hint");
  const offlineLabel = el("span");
  offlineLabel.append(el("span", "", t("app.workflow.offline")), el("span", "meta", t("app.workflow.offline.sub")));
  offlineSwitch.append(offline, offlineLabel);
  const run = iconButton("play", t("app.workflow.run"), () => void launch(false), "primary");
  const stop = button(t("app.project.stop"), () => void launch(true));
  // The dependencies kept between Docker runs: a second click confirms.
  const purge = button(t("app.workflow.cache.purge"), () => {
    if (confirmPurge.click() === "armed") purgeLabel();
  }, "quiet");
  purge.title = t("app.workflow.cache.hint");
  const purgeLabel = () => {
    purge.textContent = t(confirmPurge.armed() ? "app.workflow.cache.confirm" : "app.workflow.cache.purge");
    purge.dataset.armed = String(confirmPurge.armed());
  };
  const confirmPurge = purgeConfirm(() => void purgeCache(), 4000, undefined, undefined, purgeLabel);
  toolbar.append(check, event, runner, offlineSwitch, run, stop, purge);
  const message = notice("");
  const launchInfo = el("div");
  const portsInfo = el("div");
  const content = el("div", "workflow-split");
  panel.replaceChildren(heading, toolbar, message, launchInfo, portsInfo, content);
  let portsVersion = 0;

  // A port the workflow publishes that something on this Mac already holds
  // makes its jobs fail: say who holds it and how to free it, before the run.
  // During a launch our own containers hold the ports: no check then.
  async function checkPorts() {
    const version = ++portsVersion;
    if (!project || !file || project.Launch?.Active) {
      portsInfo.replaceChildren();
      return;
    }
    const { Root: root } = project, name = file.File.Name;
    try {
      const uses = await App.BusyPorts(root, name);
      if (version !== portsVersion) return;
      portsInfo.replaceChildren(...(uses.length ? [portAlert(uses)] : []));
    } catch {
      if (version === portsVersion) portsInfo.replaceChildren();
    }
  }

  function portAlert(uses: Awaited<ReturnType<typeof App.BusyPorts>>) {
    const box = el("section", "card port-alert");
    box.setAttribute("role", "alert");
    for (const use of uses) {
      const owner = use.Docker ? `Docker (${use.Command})`
        : use.Command && use.PID ? `${use.Command} (PID ${use.PID})`
        : use.PID ? `PID ${use.PID}` : t("app.workflow.portunknown");
      box.append(el("p", "port-busy", t("app.workflow.portbusy", use.Port, owner)));
      if (use.Stop) box.append(commandRow(t("app.workflow.portstop"), use.Stop));
      box.append(commandRow(t("app.workflow.portinspect"), use.Inspect));
      if (use.Stop && !use.Docker) box.append(el("p", "meta", t("app.workflow.portservice")));
    }
    box.append(button(t("app.workflow.recheck"), () => void checkPorts(), "quiet"));
    return box;
  }

  let projects: ProjectView[] = [];
  let project: ProjectView | undefined;
  let files: FileView[] = [];
  let file: FileView | undefined;
  let selectedJob = "";
  // The "run this job" buttons on screen: the selected job's and the last run's failed jobs.
  let jobRun: HTMLButtonElement | undefined;
  let rerunJobs: HTMLButtonElement[] = [];
  let slots = new Map<string, HTMLElement>();
  const runSlot = el("div");
  let projectVersion = 0, loadVersion = 0, matchVersion = 0;
  let busy = false, saving = false, loading = false, purging = false;

  // A run holds the volume: no purge then, and no armed button left behind.
  function purgeState(running: boolean) {
    purge.disabled = purging || running;
    if (purge.disabled) confirmPurge.reset();
    purgeLabel();
  }

  async function purgeCache() {
    purging = true;
    controls();
    try {
      await App.PurgePackageCache();
      message.textContent = "";
      toast(t("app.workflow.cache.done"), "good");
    } catch (error) {
      message.textContent = errorText(error);
    } finally {
      purging = false;
      controls();
    }
  }

  function controls() {
    const active = project?.Launch;
    toolbar.hidden = !project;
    picker.disabled = saving || !projects.length;
    check.disabled = loading;
    event.disabled = !file || !event.options.length;
    runner.disabled = !project || !!active?.Active;
    offline.disabled = !project || !!active?.Active || !offlineAvailable(runner.value);
    purgeState(!!active?.Active);
    run.disabled = busy || !project?.CLIFound || !!active?.Active || !file || !!file.File.ParseError
      || !event.value;
    for (const control of [jobRun, ...rerunJobs]) if (control) control.disabled = run.disabled;
    stop.hidden = !(canStop && active?.Active && active.Kind === "act");
    stop.disabled = busy || !!active?.Stopping;
    stop.textContent = t(active?.Stopping ? "app.project.stopping" : "app.project.stop");
    launchInfo.replaceChildren();
    if (project && !project.CLIFound) launchInfo.append(notice(t("app.err.nocli")));
    if (project && runner.value === "host") launchInfo.append(el("p", "meta runner-note", t("app.workflow.runner.note")));
    if (file && !file.File.ParseError && !event.options.length) {
      launchInfo.append(notice(t("app.workflow.noevent", (file.File.Events ?? []).join(", "))));
    }
    if (active?.Active) {
      launchInfo.append(notice(t("app.project.active", launchLabel(active.Kind, active.File, active.Job))));
    } else if (active?.Kind === "act" && active.File === file?.File.Name) {
      if (active.ExitCode != null) launchInfo.append(el("p", "meta", exitText(active.ExitCode)));
      if (active.Error) launchInfo.append(notice(active.Error));
      if (!active.RunID && active.Output) launchInfo.append(el("pre", "log", active.Output));
    }
  }

  async function match() {
    const version = ++matchVersion;
    if (!project || !file || !slots.size) return;
    try {
      const id = await App.WorkflowRun(project.Root, file.File.Name);
      if (version !== matchVersion) return;
      const runs = [...(snapshot?.Running ?? []), ...(snapshot?.Recent ?? [])];
      const matched = runs.find(run => run.ID === id);
      const detail = !matched && id ? await App.Detail(id) : undefined;
      const checks = matched?.Checks ?? detail?.Checks ?? [];
      const state = matched?.State ?? detail?.Row.State ?? "";
      const started = matched?.Started ?? detail?.Row.Started ?? "";
      const tail = id && state !== "running" ? await App.LogTail(id) : [];
      if (version !== matchVersion) return;
      const failure = id && state === "failed" ? await App.Failure(id).catch(() => undefined) : undefined;
      if (version !== matchVersion) return;
      showRun(id, state, started, checks, tail, failure);
      const states = new Map(checks.map(check => [check.ID, check.Status]));
      slots.forEach((slot, key) => {
        const state = states.get(key);
        slot.replaceChildren(...(state ? [status(state, true)] : []));
      });
    } catch (error) {
      if (version === matchVersion) message.textContent = errorText(error);
    }
  }

  // The last run of this file: its result, which jobs went wrong and the end of its log.
  function showRun(id: string, state: string, started: string, checks: { ID: string; Status: string }[], tail: string[],
    failure?: Summary) {
    runSlot.replaceChildren();
    rerunJobs = [];
    if (!id) return;
    const card = el("section", "card workflow-run");
    const full = iconButton("history", t("app.workflow.details"), () => openRun?.(id), "quiet");
    const head = cardHead(t("app.workflow.lastrun"), "history", full);
    const summary = el("p", "row workflow-run-state");
    summary.append(status(state), when(started));
    card.append(head, summary);
    const wrong = checks.filter(check => check.Status === "failed" || check.Status === "not_run");
    if (state !== "running" && wrong.length) {
      const list = el("ul", "workflow-run-jobs");
      list.setAttribute("aria-label", t("app.workflow.failedjobs"));
      for (const check of wrong) {
        const item = el("li");
        item.append(el("span", "check-name", check.ID), status(check.Status));
        if (check.Status === "failed") {
          const again = button(t("app.workflow.rerunjob"), () => void launch(false, check.ID), "quiet");
          again.disabled = run.disabled;
          rerunJobs.push(again);
          item.append(again);
        }
        list.append(item);
      }
      card.append(el("h3", "", t("app.workflow.failedjobs")), list);
    }
    const why = failure && failureBlock(failure, { root: project?.Root, onLine: () => openRun?.(id) });
    if (why) card.append(why);
    // The tail stays when the summary found no line: it is what is left to read.
    if ((!why || !hasLines(failure)) && state !== "running" && state !== "passed" && tail.length) {
      const log = el("pre", "log log-tail");
      log.tabIndex = 0;
      log.setAttribute("aria-label", t("app.workflow.logtail"));
      logWriter(log)(tail.join("\n") + "\n");
      card.append(el("h3", "", t("app.workflow.logtail")), log);
    }
    runSlot.append(card);
  }

  function showFile(view: FileView) {
    file = view;
    // Keep the chosen event when the new file declares it too.
    const previous = event.value;
    const events = runnableEvents(view.File.Events);
    event.replaceChildren(...events.map(name => new Option(name, name)));
    if (events.includes(previous)) event.value = previous;
    const info = el("section", "workflow-file");
    info.append(el("h2", "", view.File.Title || view.File.Name),
      el("p", "meta", (view.File.Events ?? []).join(", ")));
    if (view.File.ParseError && !view.FileIssues?.length) info.append(el("pre", "workflow-error", view.File.ParseError));
    runSlot.replaceChildren();
    info.append(runSlot);
    const detail = el("div");
    const jobs = view.File.Jobs ?? [];
    if (jobs.length) {
      const problems = new Map(Object.entries(view.JobIssues ?? {}));
      const select = (id: string) => {
        selectedJob = id;
        const shown = jobDetail(jobs.find(job => job.ID === id)!, problems.get(id) ?? [], jobs,
          job => void launch(false, job));
        jobRun = shown.run;
        jobRun.disabled = run.disabled;
        detail.replaceChildren(shown.detail);
      };
      select(jobs.some(job => job.ID === selectedJob) ? selectedJob : jobs[0].ID);
      const { graph, stateSlots } = drawGraph(view, problems, selectedJob, select);
      const scroll = el("div", "graph-scroll");
      scroll.append(graph);
      info.append(scroll, detail);
      slots = stateSlots;
    } else {
      slots = new Map();
    }
    info.append(issues(view.FileIssues));
    const list = el("div", "workflow-files");
    for (const item of files) {
      const control = button(item.File.Name, () => {
        if (file !== item) { selectedJob = ""; showFile(item); }
      });
      control.setAttribute("aria-pressed", String(item === view));
      const count = Object.values(item.JobIssues ?? {}).reduce((n, group) => n + (group?.length ?? 0), 0)
        + (item.FileIssues?.length ?? 0);
      const total = count || (item.File.ParseError ? 1 : 0);
      if (total) control.append(badge(total));
      list.append(control);
    }
    content.replaceChildren(list, info);
    controls();
    void match();
    void checkPorts();
  }

  async function load() {
    if (!project) return;
    const version = ++loadVersion;
    loading = true;
    message.textContent = "";
    controls();
    try {
      const result = await App.Workflows(project.Root);
      if (version !== loadVersion) return;
      files = result.Files ?? [];
      const next = files.find(item => item.File.Name === file?.File.Name) ?? files[0];
      if (next) showFile(next);
      else {
        file = undefined;
        slots.clear();
        content.replaceChildren(empty(t("app.workflow.empty"), "workflows"));
      }
    } catch (error) {
      if (version === loadVersion) message.textContent = errorText(error);
    } finally {
      if (version === loadVersion) { loading = false; controls(); }
    }
  }

  function choose(next?: ProjectView) {
    const changed = project?.Root !== next?.Root;
    project = next;
    picker.value = next?.Root ?? "";
    if (changed || !next) {
      ++loadVersion;
      ++matchVersion;
      files = [];
      file = undefined;
      selectedJob = "";
      slots.clear();
      message.textContent = "";
      content.replaceChildren();
      runner.value = "docker";
      offline.checked = false;
      if (next) {
        void load();
        const root = next.Root;
        void App.ActOffline(root).then(on => {
          if (project?.Root === root) offline.checked = on;
        }).catch(error => { message.textContent = errorText(error); });
        void App.ActRunner(root).then(value => {
          if (project?.Root === root) { runner.value = value; controls(); void checkPorts(); }
        }).catch(error => { message.textContent = errorText(error); });
      } else content.append(empty(t("app.project.empty"), "projects"));
      portsInfo.replaceChildren();
    } else {
      // The same project: its launch state may have changed (a run ended).
      void match();
      void checkPorts();
    }
    controls();
  }

  offline.addEventListener("change", async () => {
    if (!project) return;
    const root = project.Root, on = offline.checked;
    try {
      await App.SetActOffline(root, on);
    } catch (error) {
      message.textContent = errorText(error);
      if (project?.Root === root) offline.checked = await App.ActOffline(root).catch(() => false);
    }
  });

  runner.addEventListener("change", async () => {
    if (!project) return;
    const root = project.Root, value = runner.value;
    controls();
    try {
      await App.SetActRunner(root, value);
      void checkPorts();
    } catch (error) {
      message.textContent = errorText(error);
      if (project?.Root === root) runner.value = await App.ActRunner(root).catch(() => "docker");
      controls();
    }
  });

  picker.addEventListener("change", async () => {
    const root = picker.value;
    choose(projects.find(item => item.Root === root));
    saving = true;
    controls();
    try { await App.SetLastProject(root); }
    catch (error) { message.textContent = errorText(error); }
    finally { saving = false; controls(); }
  });

  async function refresh() {
    const version = ++projectVersion;
    try {
      const [items, last] = await Promise.all([App.Projects(), App.LastProject()]);
      if (version !== projectVersion) return;
      projects = items;
      picker.replaceChildren(...projectOptions(items));
      choose(items.find(item => item.Root === project?.Root) ?? items.find(item => item.Root === last) ?? items[0]);
    } catch (error) {
      if (version === projectVersion) message.textContent = errorText(error);
    }
  }

  async function launch(stopping: boolean, job = "") {
    if (!project || busy) return;
    const { Root: root, Name: name } = project;
    busy = true;
    message.textContent = "";
    controls();
    try {
      if (stopping) {
        await App.StopCheck(root);
        toast(t("app.toast.stopping", name));
      } else if (file) {
        if (job) await App.RunWorkflowJob(root, file.File.Name, event.value, job);
        else await App.RunWorkflow(root, file.File.Name, event.value);
        toast(t("app.toast.act", name));
      }
      await refresh();
    } catch (error) {
      if (project?.Root === root) message.textContent = errorText(error);
    } finally {
      busy = false;
      controls();
    }
  }

  controls();
  void refresh();
  return { refresh, live(state: LiveState) { snapshot = state; void match(); },
    close() { ++projectVersion; ++loadVersion; ++matchVersion; ++portsVersion; } };
}
