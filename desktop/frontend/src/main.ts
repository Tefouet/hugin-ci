import { Events } from "@wailsio/runtime";
import * as App from "../bindings/github.com/Tefouet/hugin-ci/desktop/app";
import type { LiveState } from "../bindings/github.com/Tefouet/hugin-ci/desktop/services/models";
import * as event from "../bindings/events";
import { historyView } from "./history";
import { initStrings, t } from "./i18n";
import { overviewView } from "./overview";
import { projectsView } from "./projects";
import { qualityView } from "./quality";
import { securityView } from "./security";
import { storageView } from "./storage";
import { workflowsView } from "./workflows";
import { button, el, errorText, icon, notice, segmented, tickClocks, toast } from "./ui";

const main = document.querySelector("main")!;
const pages = ["live", "history", "projects", "workflows", "quality", "security", "storage"] as const;
type Page = typeof pages[number];

// The saved theme overrides the system appearance; no value follows the system.
function applyTheme(theme: string) {
  if (theme) document.documentElement.dataset.theme = theme;
  else delete document.documentElement.dataset.theme;
}

const navOrder: Page[] = ["live", "history", "workflows", "quality", "security", "projects", "storage"];

async function start() {
  const [strings, canStop, prefs] = await Promise.all([App.Strings(), App.CanStop(), App.Preferences()]);
  applyTheme(prefs.theme ?? "");
  initStrings(strings);
  const nav = document.querySelector("nav")!;
  const count = el("span", "count");
  let page: Page = "live";
  let snapshot: LiveState | undefined;
  let overview: ReturnType<typeof overviewView> | undefined;
  let history: ReturnType<typeof historyView> | undefined;
  let projects: ReturnType<typeof projectsView> | undefined;
  let workflows: ReturnType<typeof workflowsView> | undefined;
  let quality: ReturnType<typeof qualityView> | undefined;
  let security: ReturnType<typeof securityView> | undefined;
  let storage: ReturnType<typeof storageView> | undefined;
  let wasRunning = false;

  const openRun = (id: string) => open("history", id);

  function open(next: Page, runID?: string) {
    overview?.close();
    overview = undefined;
    history?.close();
    workflows?.close();
    quality?.close();
    quality = undefined;
    security?.close();
    security = undefined;
    storage?.close();
    storage = undefined;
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
    else if (page === "workflows") workflows = workflowsView(main, canStop, snapshot, openRun);
    else if (page === "quality") quality = qualityView(main);
    else if (page === "security") security = securityView(main);
    else if (page === "storage") storage = storageView(main);
    else overview = overviewView(main, snapshot, openRun);
    // A short settle when the screen changes; live refreshes of the same screen stay still.
    if (!matchMedia("(prefers-reduced-motion: reduce)").matches) {
      main.animate([{ opacity: .4, transform: "translateY(6px)" }, { opacity: 1, transform: "none" }],
        { duration: 220, easing: "cubic-bezier(.16, 1, .3, 1)" });
    }
  }

  const groups: [string, Page[]][] = [["runs", ["live", "history"]], ["analysis", ["workflows", "quality", "security"]],
    ["setup", ["projects", "storage"]]];
  const foot = document.querySelector<HTMLElement>(".sidebar-foot")!;
  const cliState = el("span", "cli-state");
  let theme = prefs.theme ?? "";

  // Builds the labelled chrome; a language change rebuilds it in place.
  function chrome() {
    document.querySelector("#name")!.textContent = t("app.name");
    nav.replaceChildren();
    for (const [group, names] of groups) {
      nav.append(el("p", "nav-group", t("app.nav.group." + group)));
      for (const name of names) {
        const item = button("", () => { if (page !== name) open(name); });
        item.append(icon(name), el("span", "nav-label", t("app.nav." + name)));
        item.dataset.page = name;
        item.title = `${t("app.nav." + name)} (⌘${navOrder.indexOf(name) + 1})`;
        if (name === "live") item.append(count);
        nav.append(item);
      }
    }

    const themes = segmented(t("app.prefs.theme"), [
      ["", t("app.prefs.theme.system"), "auto"],
      ["light", t("app.prefs.theme.light"), "sun"],
      ["dark", t("app.prefs.theme.dark"), "moon"],
    ], theme, value => {
      theme = value;
      applyTheme(value);
      void App.SetPreference("theme", value).catch(error => toast(errorText(error), "bad"));
    });
    themes.classList.add("compact");
    const languages = segmented(t("app.prefs.lang"), [["fr", "FR"], ["en", "EN"]], t("app.lang"),
      value => void switchLanguage(value));
    languages.classList.add("compact");
    const settings = el("div", "prefs");
    settings.append(themes, languages);

    // The sidebar foot tells whether the app found the CLI it launches.
    const cliText = el("span", "cli-text");
    cliText.append(el("strong", "", t("app.cli.name")), cliState);
    const cli = el("div", "cli");
    cli.append(icon("terminal"), cliText);
    foot.replaceChildren(settings, cli);
  }

  async function switchLanguage(lang: string) {
    try {
      initStrings(await App.SetPreference("lang", lang));
      chrome();
      void refreshCLI();
      open(page);
    } catch (error) {
      toast(errorText(error), "bad");
    }
  }

  async function refreshCLI() {
    try {
      const list = await App.Projects();
      const found = list.length ? list[0].CLIFound : null;
      cliState.textContent = found === null ? "" : t(found ? "app.cli.ready" : "app.cli.missing");
      cliState.dataset.tone = found === null ? "" : found ? "good" : "bad";
    } catch {
      cliState.textContent = "";
    }
  }
  chrome();
  void refreshCLI();
  open("live");

  // ⌘1 to ⌘6 follow the sidebar; ⌘F reaches the screen's search field.
  document.addEventListener("keydown", event => {
    if (!(event.metaKey || event.ctrlKey) || event.altKey || event.shiftKey) return;
    const index = Number(event.key) - 1;
    if (index >= 0 && index < navOrder.length) {
      event.preventDefault();
      if (page !== navOrder[index]) open(navOrder[index]);
      nav.querySelector<HTMLElement>(`[data-page="${navOrder[index]}"]`)?.focus();
    } else if (event.key.toLowerCase() === "f") {
      const field = main.querySelector<HTMLInputElement>('input[type="search"]');
      if (field) {
        event.preventDefault();
        field.focus();
        field.select();
      }
    }
  });

  function update(state: LiveState) {
    snapshot = state;
    const running = state.Running?.length ?? 0;
    count.hidden = running === 0;
    count.textContent = running ? String(running) : "";
    overview?.live(state);
    history?.live(state);
    projects?.live(state);
    workflows?.live(state);
    // Purges wait for runs to end: the screen follows when one starts or ends.
    if ((running > 0) !== wasRunning) void storage?.refresh();
    wasRunning = running > 0;
  }

  Events.On(event.Live, e => update(e.data));
  Events.On(event.LogTick, () => history?.logTick());
  Events.On(event.Projects, () => {
    void refreshCLI();
    void projects?.refresh();
    void workflows?.refresh();
    void quality?.refresh();
    void security?.refresh();
  });
  // Subscribe first. A newer event can arrive while the initial call is pending.
  const initial = await App.Live();
  if (!snapshot) update(initial);
  window.setInterval(tickClocks, 1000);
}

void start().catch(error => main.replaceChildren(notice(errorText(error))));
