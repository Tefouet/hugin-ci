import * as App from "../bindings/github.com/Tefouet/hugin-ci/desktop/app";
import type { ProjectView } from "../bindings/github.com/Tefouet/hugin-ci/desktop/models";
import type { LiveState } from "../bindings/github.com/Tefouet/hugin-ci/desktop/services/models";
import { exitText, launchLabel, t } from "./i18n";
import { status } from "./live";
import { counts, matches, sortProjects, type LatestRun, type ProjectFilter, type ProjectItem,
  type ProjectSort } from "./project-filter";
import { button, confirmButton, el, empty, errorText, iconButton, notice, pageHead, segmented, toast,
  when } from "./ui";

type Latest = LatestRun & { ID: string };

export function projectsView(panel: HTMLElement, canStop: boolean, snapshot?: LiveState,
  openRun?: (id: string) => void) {
  const message = notice("");
  const list = el("div", "project-list");
  const add = iconButton("plus", t("app.project.add"), () => void act(add, async () => {
    const root = await App.AddProject();
    if (root) toast(t("app.toast.added", root.split(/[\\/]/).pop()), "good");
  }), "primary");

  const search = el("input");
  search.type = "search";
  search.placeholder = t("app.project.search");
  search.setAttribute("aria-label", search.placeholder);
  let filter: ProjectFilter = "";
  let sort: ProjectSort = "";
  const filters: ProjectFilter[] = ["", "failed", "running", "passed", "never"];
  const filterControl = segmented(t("app.project.filter"),
    filters.map(key => [key, t(key ? "app.project.filter." + key : "app.project.filter.all")]),
    filter, value => { filter = value as ProjectFilter; render(); });
  const countSlots = new Map<string, HTMLElement>();
  filterControl.querySelectorAll<HTMLButtonElement>("button").forEach(item => {
    const slot = el("span", "seg-count");
    countSlots.set(item.dataset.value!, slot);
    item.append(slot);
  });
  const sortControl = el("select");
  sortControl.setAttribute("aria-label", t("app.project.sort"));
  for (const key of ["", "name", "recent", "state"] as ProjectSort[]) {
    sortControl.append(new Option(t("app.project.sort." + (key || "added")), key));
  }
  sortControl.onchange = () => {
    sort = sortControl.value as ProjectSort;
    render();
    void App.SetPreference("projects.sort", sort).catch(error => { message.textContent = errorText(error); });
  };
  const sortLabel = el("label", "sort-label");
  sortLabel.append(el("span", "", t("app.project.sort")), sortControl);
  const toolbar = el("div", "toolbar project-toolbar");
  toolbar.append(search, filterControl, sortLabel);
  panel.replaceChildren(pageHead(t("app.nav.projects"), add), toolbar, message, list);

  let version = 0;
  let projects: ProjectView[] = [];
  let history = new Map<string, Latest>();
  let shownOrder = "";
  const lastSlots = new Map<string, HTMLElement>();

  // Runs carry the project's folder name, the same name the card shows.
  function latest(name: string): Latest | undefined {
    const live = [...(snapshot?.Running ?? []), ...(snapshot?.Recent ?? [])]
      .filter(run => run.Project === name)
      .sort((a, b) => Date.parse(b.Started) - Date.parse(a.Started))[0];
    const past = history.get(name);
    if (!live) return past;
    if (past && Date.parse(past.Started) > Date.parse(live.Started)) return past;
    return { ID: live.ID, State: live.State, Started: live.Started };
  }

  function items(): ProjectItem[] {
    return projects.map((project, index) => ({ Root: project.Root, Name: project.Name, index,
      latest: latest(project.Name), active: project.Launch.Active }));
  }

  function showLast(slot: HTMLElement, name: string) {
    const run = latest(name);
    slot.replaceChildren(el("span", "", t("app.project.last")));
    if (!run) {
      slot.append(el("span", "meta", t("app.project.never")));
      return;
    }
    const link = button("", () => openRun?.(run.ID), "last-run-link");
    link.append(status(run.State), when(run.Started));
    slot.append(link);
  }

  async function act(control: HTMLButtonElement, action: () => PromiseLike<unknown>, done?: string) {
    control.disabled = true;
    message.textContent = "";
    try {
      await action();
      if (done) toast(done);
      await refresh();
    } catch (error) {
      message.textContent = errorText(error);
      toast(errorText(error), "bad");
    } finally {
      control.disabled = false;
    }
  }

  function card(project: ProjectView) {
    const { Root, Name, CLIFound, Launch } = project;
    const node = el("article", "card project-card");
    const head = el("div", "project-head");
    const titles = el("div", "project-titles");
    titles.append(el("h2", "", Name), el("code", "root-path", Root));
    const reveal = iconButton("folder", t("app.project.reveal"),
      () => void act(reveal, () => App.RevealProject(Root)), "quiet");
    head.append(titles, reveal);
    node.append(head);
    const last = el("p", "last-run");
    lastSlots.set(Name, last);
    showLast(last, Name);
    node.append(last);
    if (Launch.Active) node.append(notice(t("app.project.active", launchLabel(Launch.Kind, Launch.File, Launch.Job))));
    const actions = el("div", "actions");
    const run = iconButton("play", t("app.tray.run"),
      () => void act(run, () => App.RunCheck(Root), t("app.toast.verify", Name)));
    run.disabled = !CLIFound || Launch.Active;
    actions.append(run);
    if (canStop && Launch.Active) {
      const stop = iconButton("stop", t(Launch.Stopping ? "app.project.stopping" : "app.project.stop"),
        () => void act(stop, () => App.StopCheck(Root), t("app.toast.stopping", Name)));
      stop.disabled = Launch.Stopping;
      actions.append(stop);
    }
    const remove = confirmButton(t("app.project.remove"), t("app.project.removeconfirm"),
      () => void act(remove, () => App.RemoveProject(Root), t("app.toast.removed", Name)), "quiet danger");
    remove.disabled = Launch.Active;
    actions.append(remove);
    node.append(actions);
    if (!CLIFound) node.append(notice(t("app.err.nocli")));
    if (Launch.ExitCode != null) node.append(el("p", "meta", exitText(Launch.ExitCode)));
    if (Launch.Error) node.append(notice(Launch.Error));
    if (!Launch.RunID && Launch.Output) node.append(el("pre", "log", Launch.Output));
    return node;
  }

  function visible() {
    return sortProjects(items().filter(item => matches(item, search.value, filter)), sort);
  }

  function render() {
    const all = items();
    const tally = counts(all, search.value);
    countSlots.forEach((slot, key) => { slot.textContent = String(tally[key as ProjectFilter]); });
    toolbar.hidden = projects.length === 0;
    const shown = visible();
    shownOrder = shown.map(item => item.Root).join("\n");
    lastSlots.clear();
    const byRoot = new Map(projects.map(project => [project.Root, project]));
    list.replaceChildren(...shown.map(item => card(byRoot.get(item.Root)!)));
    if (!projects.length) list.append(empty(t("app.project.empty"), "projects"));
    else if (!shown.length) {
      const none = empty(t("app.project.nomatch"), "search");
      none.append(button(t("app.project.clearfilters"), () => {
        search.value = "";
        filter = "";
        filterControl.querySelector<HTMLButtonElement>('button[data-value=""]')?.click();
      }));
      list.append(none);
    }
  }

  async function loadHistory() {
    try {
      const page = await App.HistoryPage("", "", null);
      const next = new Map<string, Latest>();
      for (const row of page.Runs) {
        if (!next.has(row.Project)) next.set(row.Project, { ID: row.ID, State: row.State, Started: row.Started });
      }
      history = next;
    } catch {
      // The card then shows only what the live state knows.
    }
  }

  async function refresh() {
    const requested = ++version;
    try {
      const [loaded, prefs] = await Promise.all([App.Projects(), App.Preferences(), loadHistory()]);
      if (requested !== version) return;
      projects = loaded;
      if (requested === 1) {
        sort = (prefs["projects.sort"] ?? "") as ProjectSort;
        sortControl.value = sort;
      }
      render();
    } catch (error) {
      if (requested === version) list.replaceChildren(notice(errorText(error)));
    }
  }

  search.oninput = () => render();
  void refresh();
  return {
    refresh,
    live(state: LiveState) {
      snapshot = state;
      // Reorder only when the visible set changes, so buttons in flight keep their state.
      if (visible().map(item => item.Root).join("\n") !== shownOrder) render();
      else lastSlots.forEach((slot, name) => showLast(slot, name));
      const tally = counts(items(), search.value);
      countSlots.forEach((slot, key) => { slot.textContent = String(tally[key as ProjectFilter]); });
    },
  };
}
