import * as App from "../bindings/github.com/Tefouet/hugin-ci/desktop/app";
import type { ProjectView } from "../bindings/github.com/Tefouet/hugin-ci/desktop/models";
import { t } from "./i18n";
import { button, el, errorText, notice } from "./ui";

export function projectsView(panel: HTMLElement, canStop: boolean) {
  const heading = el("header", "page-head");
  const message = notice("");
  const list = el("div", "project-list");
  const add = button(t("app.project.add"), () => void act(add, App.AddProject), "primary");
  heading.append(el("h1", "", t("app.nav.projects")), add);
  panel.replaceChildren(heading, message, list);
  let version = 0;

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
    if (Launch.Active) node.append(notice(t("app.project.active", [Launch.Kind, Launch.File].filter(Boolean).join(" "))));
    const actions = el("div", "actions");
    const run = button(t("app.tray.run"), () => void act(run, () => App.RunCheck(Root)), "primary");
    run.disabled = !CLIFound || Launch.Active;
    actions.append(run);
    if (canStop && Launch.Active) {
      const stop = button(t(Launch.Stopping ? "app.project.stopping" : "app.project.stop"),
        () => void act(stop, () => App.StopCheck(Root)));
      stop.disabled = Launch.Stopping;
      actions.append(stop);
    }
    const remove = button(t("app.project.remove"), () => void act(remove, () => App.RemoveProject(Root)));
    remove.disabled = Launch.Active;
    actions.append(remove);
    node.append(actions);
    if (!CLIFound) node.append(notice(t("app.err.nocli")));
    if (Launch.ExitCode != null) node.append(el("p", "meta", t("app.project.exit", Launch.ExitCode)));
    if (Launch.Error) node.append(notice(Launch.Error));
    if (!Launch.RunID && Launch.Output) node.append(el("pre", "log", Launch.Output));
    return node;
  }

  async function refresh() {
    const requested = ++version;
    try {
      const projects = await App.Projects();
      if (requested !== version) return;
      list.replaceChildren(...projects.map(card));
      if (!projects.length) list.append(notice(t("app.project.empty")));
    } catch (error) {
      if (requested === version) list.replaceChildren(notice(errorText(error)));
    }
  }
  void refresh();
  return { refresh };
}
