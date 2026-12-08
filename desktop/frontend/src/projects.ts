import * as App from "../bindings/github.com/Tefouet/hugin-ci/desktop/app";
import type { ProjectView } from "../bindings/github.com/Tefouet/hugin-ci/desktop/models";
import type { LiveState } from "../bindings/github.com/Tefouet/hugin-ci/desktop/services/models";
import { exitText, launchLabel, t } from "./i18n";
import { status } from "./live";
import { button, el, empty, errorText, iconButton, notice, pageHead, when } from "./ui";

export function projectsView(panel: HTMLElement, canStop: boolean, snapshot?: LiveState,
  openRun?: (id: string) => void) {
  const message = notice("");
  const list = el("div", "project-list");
  const add = iconButton("plus", t("app.project.add"), () => void act(add, App.AddProject), "primary");
  panel.replaceChildren(pageHead(t("app.nav.projects"), add), message, list);
  let version = 0;
  const lastSlots = new Map<string, HTMLElement>();

  // Runs carry the project's folder name, the same name the card shows.
  function showLast(slot: HTMLElement, name: string) {
    const run = [...(snapshot?.Running ?? []), ...(snapshot?.Recent ?? [])].find(item => item.Project === name);
    slot.replaceChildren();
    if (!run) return;
    const link = button("", () => openRun?.(run.ID), "last-run-link");
    link.append(status(run.State), when(run.Started));
    slot.append(el("span", "", t("app.project.last")), link);
  }

  async function act(control: HTMLButtonElement, action: () => PromiseLike<unknown>) {
    control.disabled = true;
    message.textContent = "";
    try {
      await action();
      await refresh();
    } catch (error) {
      message.textContent = errorText(error);
    } finally {
      control.disabled = false;
    }
  }

  function card(project: ProjectView) {
    const { Root, Name, CLIFound, Launch } = project;
    const node = el("article", "card");
    node.append(el("h2", "", Name), el("code", "root-path", Root));
    const last = el("p", "last-run");
    lastSlots.set(Name, last);
    showLast(last, Name);
    node.append(last);
    if (Launch.Active) node.append(notice(t("app.project.active", launchLabel(Launch.Kind, Launch.File))));
    const actions = el("div", "actions");
    const run = iconButton("play", t("app.tray.run"), () => void act(run, () => App.RunCheck(Root)));
    run.disabled = !CLIFound || Launch.Active;
    actions.append(run);
    if (canStop && Launch.Active) {
      const stop = button(t(Launch.Stopping ? "app.project.stopping" : "app.project.stop"),
        () => void act(stop, () => App.StopCheck(Root)));
      stop.disabled = Launch.Stopping;
      actions.append(stop);
    }
    const remove = button(t("app.project.remove"), () => void act(remove, () => App.RemoveProject(Root)), "quiet");
    remove.disabled = Launch.Active;
    actions.append(remove);
    node.append(actions);
    if (!CLIFound) node.append(notice(t("app.err.nocli")));
    if (Launch.ExitCode != null) node.append(el("p", "meta", exitText(Launch.ExitCode)));
    if (Launch.Error) node.append(notice(Launch.Error));
    if (!Launch.RunID && Launch.Output) node.append(el("pre", "log", Launch.Output));
    return node;
  }

  async function refresh() {
    const requested = ++version;
    try {
      const projects = await App.Projects();
      if (requested !== version) return;
      lastSlots.clear();
      list.replaceChildren(...projects.map(card));
      if (!projects.length) list.append(empty(t("app.project.empty"), "projects"));
    } catch (error) {
      if (requested === version) list.replaceChildren(notice(errorText(error)));
    }
  }
  void refresh();
  return {
    refresh,
    live(state: LiveState) {
      snapshot = state;
      lastSlots.forEach((slot, name) => showLast(slot, name));
    },
  };
}
