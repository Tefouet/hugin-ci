import { Events } from "@wailsio/runtime";
import * as App from "../bindings/github.com/Tefouet/hugin-ci/desktop/app";
import type { LiveState } from "../bindings/github.com/Tefouet/hugin-ci/desktop/services/models";
import * as event from "../bindings/events";
import { historyView } from "./history";
import { initStrings, t } from "./i18n";
import { renderLive } from "./live";
import { projectsView } from "./projects";
import { qualityView } from "./quality";
import { workflowsView } from "./workflows";
import { button, el, errorText, icon, notice, tickClocks } from "./ui";

const main = document.querySelector("main")!;
const pages = ["live", "history", "projects", "workflows", "quality"] as const;
type Page = typeof pages[number];

async function start() {
  const [strings, canStop] = await Promise.all([App.Strings(), App.CanStop()]);
  initStrings(strings);
  document.querySelector("#name")!.textContent = t("app.name");
  const nav = document.querySelector("nav")!;
  const count = el("span", "count");
  let page: Page = "live";
  let snapshot: LiveState | undefined;
  let history: ReturnType<typeof historyView> | undefined;
  let projects: ReturnType<typeof projectsView> | undefined;
  let workflows: ReturnType<typeof workflowsView> | undefined;
  let quality: ReturnType<typeof qualityView> | undefined;

  const openRun = (id: string) => open("history", id);

  function open(next: Page, runID?: string) {
    history?.close();
    workflows?.close();
    quality?.close();
    quality = undefined;
    workflows = undefined;
    history = undefined;
    projects = undefined;
    page = next;
    main.scrollTop = 0;
    nav.querySelectorAll("button").forEach(item => {
      item.setAttribute("aria-current", item.dataset.page === page ? "page" : "false");
    });
    if (page === "history") history = historyView(main, snapshot, runID);
    else if (page === "projects") projects = projectsView(main, canStop, snapshot, openRun);
    else if (page === "workflows") workflows = workflowsView(main, canStop, snapshot);
    else if (page === "quality") quality = qualityView(main);
    else if (snapshot) renderLive(main, snapshot, openRun);
    // A short settle when the screen changes; live refreshes of the same screen stay still.
    if (!matchMedia("(prefers-reduced-motion: reduce)").matches) {
      main.animate([{ opacity: .4, transform: "translateY(6px)" }, { opacity: 1, transform: "none" }],
        { duration: 220, easing: "cubic-bezier(.16, 1, .3, 1)" });
    }
  }

  for (const name of pages) {
    const item = button("", () => { if (page !== name) open(name); });
    item.append(icon(name), el("span", "nav-label", t("app.nav." + name)));
    item.dataset.page = name;
    if (name === "live") item.append(count);
    nav.append(item);
  }
  open("live");

  function update(state: LiveState) {
    snapshot = state;
    const running = state.Running?.length ?? 0;
    count.hidden = running === 0;
    count.textContent = running ? String(running) : "";
    if (page === "live") renderLive(main, state, openRun);
    history?.live(state);
    projects?.live(state);
    workflows?.live(state);
  }

  Events.On(event.Live, e => update(e.data));
  Events.On(event.LogTick, () => history?.logTick());
  Events.On(event.Projects, () => {
    void projects?.refresh();
    void workflows?.refresh();
    void quality?.refresh();
  });
  // Subscribe first. A newer event can arrive while the initial call is pending.
  const initial = await App.Live();
  if (!snapshot) update(initial);
  window.setInterval(tickClocks, 1000);
}

void start().catch(error => main.replaceChildren(notice(errorText(error))));
