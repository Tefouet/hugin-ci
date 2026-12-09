import * as App from "../bindings/github.com/Tefouet/hugin-ci/desktop/app";
import type { ScanProgressView } from "../bindings/github.com/Tefouet/hugin-ci/desktop/services/models";
import { t } from "./i18n";
import { status } from "./live";
import {
  type Message, type PhaseLike, formatSpan, hasProgress, headline, orderPhases, percent, phaseKey, phaseNote, phaseSpan,
  phaseState,
} from "./scan-progress-model";
import { button, clock, el } from "./ui";

// How often the card re-reads the progress of a running scan.
const pollMS = 1000;

interface PhaseNode {
  row: HTMLElement;
  mark: HTMLElement;
  note: HTMLElement;
  time: HTMLElement;
  state: string;
  clockFor: number;
}

function say(message: Message | string) {
  return typeof message === "string" ? message : t(...message);
}

function iso(ms: number) {
  return new Date(ms).toISOString();
}

// The live progress of a project's scan, shared by the Quality and Security
// screens: a header with a thin bar, then every phase of the plan with the
// steps view's marks. The card follows a scan seen running from this screen,
// polls about once a second while it runs, patches its rows in place, and
// stays, finished, until the user closes it or leaves the screen.
export function scanProgress() {
  const card = el("section", "card scan-progress");
  card.hidden = true;
  const head = el("header", "scan-progress-head");
  const toggle = button("", () => {
    expanded = !expanded;
    paintToggle();
  }, "scan-progress-toggle");
  const chevron = el("span", "chevron");
  const title = el("span", "scan-progress-title");
  title.setAttribute("aria-live", "polite");
  toggle.append(chevron, title);
  const total = el("span", "time");
  const count = el("span", "scan-progress-count");
  const dismiss = button("×", () => {
    dismissed = true;
    card.hidden = true;
  }, "scan-progress-close");
  dismiss.setAttribute("aria-label", t("app.scan.progress.close"));
  dismiss.title = t("app.scan.progress.close");
  head.append(toggle, total, count, dismiss);
  const bar = el("div", "scan-bar");
  bar.setAttribute("role", "progressbar");
  bar.setAttribute("aria-valuemin", "0");
  bar.setAttribute("aria-valuemax", "100");
  bar.setAttribute("aria-label", t("app.scan.progress.running"));
  const fill = el("span");
  bar.append(fill);
  const list = el("ol", "scan-phases");
  list.id = "scan-phases-" + Math.random().toString(36).slice(2);
  toggle.setAttribute("aria-controls", list.id);
  card.append(head, bar, list);

  let root = "";
  let following = false; // a scan of root was seen running from this screen
  let wasActive = false;
  let dismissed = false;
  let expanded = true;
  let closed = false;
  let timer: number | undefined;
  let reading = false, again = false;
  let nodes = new Map<string, PhaseNode>();
  let clockFor = 0;

  function paintToggle() {
    toggle.setAttribute("aria-expanded", String(expanded));
    toggle.title = t(expanded ? "app.scan.progress.collapse" : "app.scan.progress.expand");
    chevron.textContent = expanded ? "▾" : "▸";
    list.hidden = !expanded;
  }

  function reset() {
    stop();
    following = wasActive = dismissed = false;
    expanded = true;
    nodes = new Map();
    clockFor = 0;
    list.replaceChildren();
    total.replaceChildren();
    card.hidden = true;
  }

  function stop() {
    if (timer !== undefined) window.clearInterval(timer);
    timer = undefined;
  }

  function phaseNode(phase: PhaseLike) {
    let node = nodes.get(phase.Phase);
    if (node) return node;
    const row = el("li", "scan-phase");
    const mark = el("span", "scan-phase-mark");
    const name = el("span", "scan-phase-name", t(phaseKey(phase.Phase)));
    const time = el("span", "time");
    const note = el("span", "scan-phase-note");
    row.append(mark, name, time, note);
    node = { row, mark, note, time, state: "", clockFor: 0 };
    nodes.set(phase.Phase, node);
    return node;
  }

  function paintPhase(node: PhaseNode, phase: PhaseLike, now: number) {
    const state = phaseState(phase.Status);
    if (node.state !== state) {
      node.state = state;
      node.row.dataset.state = state;
      node.mark.replaceChildren(status(state, true));
    }
    const note = phaseNote(phase);
    const text = note == null ? "" : say(note);
    if (node.note.textContent !== text) node.note.textContent = text;
    // A running phase gets the steps view's ticking clock, an ended one its length.
    if (phase.Status === "running" && phase.Started) {
      if (node.clockFor !== phase.Started) {
        node.clockFor = phase.Started;
        node.time.replaceChildren(clock(iso(phase.Started)));
      }
      return;
    }
    node.clockFor = 0;
    const span = formatSpan(phaseSpan(phase, now));
    if (node.time.textContent !== span || node.time.firstElementChild) node.time.textContent = span;
  }

  function render(view: ScanProgressView) {
    const now = Date.now();
    const phases = orderPhases(view.Phases);
    const stopped = !view.Active && headline(view, now)[0] === "app.scan.progress.stopped";
    card.dataset.state = view.Active ? "running" : stopped ? "stopped" : "done";
    const heading = say(headline(view, now));
    if (title.textContent !== heading) title.textContent = heading;
    if (view.Active && view.Started) {
      if (clockFor !== view.Started) {
        clockFor = view.Started;
        total.replaceChildren(clock(iso(view.Started)));
      }
    } else if (clockFor || total.firstChild) {
      clockFor = 0;
      total.replaceChildren();
    }
    count.textContent = view.Total ? t("app.scan.progress.steps", view.Done, view.Total) : "";
    const share = percent(view.Done, view.Total);
    bar.setAttribute("aria-valuenow", String(share));
    bar.setAttribute("aria-valuetext", count.textContent);
    fill.style.width = share + "%";
    dismiss.hidden = view.Active;

    const keep = new Set<string>();
    phases.forEach((phase, index) => {
      keep.add(phase.Phase);
      const node = phaseNode(phase);
      if (list.children[index] !== node.row) list.insertBefore(node.row, list.children[index] ?? null);
      paintPhase(node, phase, now);
    });
    nodes.forEach((node, key) => {
      if (keep.has(key)) return;
      node.row.remove();
      nodes.delete(key);
    });
    card.hidden = dismissed;
  }

  // Serialized: a tick during a read asks for one more.
  async function read() {
    if (reading) {
      again = true;
      return;
    }
    reading = true;
    try {
      do {
        again = false;
        const asked = root;
        const view = await App.ScanProgress(asked);
        if (closed || asked !== root || !following) return;
        if (!hasProgress(view)) {
          // Started but nothing written yet: the header alone says it runs.
          if (view.Active) {
            title.textContent = t("app.scan.progress.running");
            count.textContent = "";
            card.dataset.state = "running";
            dismiss.hidden = true;
            card.hidden = dismissed;
          }
          continue;
        }
        render(view);
        if (!view.Active) stop();
      } while (again && !closed);
    } catch {
      // The next tick, or the screen's refresh, tries again.
    } finally {
      reading = false;
    }
  }

  paintToggle();

  return {
    element: card,
    // Called on every refresh of the screen with the selected project and its
    // launch; cheap when nothing changed.
    track(projectRoot: string, launch: { Kind: string; Active: boolean } | undefined) {
      if (closed) return;
      if (projectRoot !== root) {
        reset();
        root = projectRoot;
      }
      const active = !!launch && launch.Kind === "scan" && launch.Active;
      if (active && !wasActive) {
        // A new scan: show it again even if the last card was closed.
        dismissed = false;
        expanded = true;
        paintToggle();
      }
      wasActive = active;
      if (active) {
        following = true;
        if (timer === undefined) {
          timer = window.setInterval(() => void read(), pollMS);
          void read();
        }
      } else if (following && timer !== undefined) {
        // The scan ended between two ticks: one last reading.
        stop();
        void read();
      }
    },
    // True while a scan of the project runs.
    get busy() { return wasActive; },
    close() {
      closed = true;
      stop();
    },
  };
}
