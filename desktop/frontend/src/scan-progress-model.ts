// What the scan progress card decides, apart from the DOM: the phase labels
// and their order, the state each phase shows, durations and the bar.
// Structural types keep it free of the generated bindings, so node tests can
// import it.

export interface PhaseLike { Phase: string; Status: string; Detail: string; Count: number; Started: number; Ended: number }
export interface ProgressLike { Active: boolean; Phases: PhaseLike[] | null; Done: number; Total: number; Started: number; Ended: number }

// A message is a catalog key and its arguments, translated by the caller.
export type Message = [string, ...(string | number)[]];

// The phases of a scan in the order the CLI runs them.
export const phaseOrder = [
  "checks", "history", "complexity", "duplication", "deadcode", "coverage", "todos", "outdated",
  "security.secrets", "security.deps", "security.sast", "security.iac", "security.workflows", "security.licenses",
  "report",
];

// The catalog key of a phase name; a security phase is named after its category.
export function phaseKey(phase: string): string {
  return phase.startsWith("security.") ? "app.security.category." + phase.slice(9) : "app.scan.phase." + phase;
}

// The phases in run order; an unknown phase keeps its place after the known ones.
export function orderPhases<T extends PhaseLike>(phases: T[] | null): T[] {
  const rank = (phase: string) => {
    const index = phaseOrder.indexOf(phase);
    return index < 0 ? phaseOrder.length : index;
  };
  return [...(phases ?? [])].sort((a, b) => rank(a.Phase) - rank(b.Phase));
}

// The state of the shared status mark (live.ts status()) for a phase.
const states: Record<string, string> = {
  pending: "planned", running: "running", done: "passed", failed: "failed", skipped: "skipped", interrupted: "interrupted",
};

export function phaseState(status: string): string {
  return states[status] ?? "planned";
}

// How long a phase ran: until now while it runs, 0 when it never started.
export function phaseSpan(phase: PhaseLike, now: number): number {
  if (!phase.Started) return 0;
  if (phase.Status === "running") return Math.max(0, now - phase.Started);
  return phase.Ended ? Math.max(0, phase.Ended - phase.Started) : 0;
}

// The share of the plan that ended, 0 to 100.
export function percent(done: number, total: number): number {
  if (!(total > 0)) return 0;
  return Math.round(100 * Math.min(Math.max(done, 0), total) / total);
}

// A compact duration, like the workflow steps view: <1s, 42s, 3m 07s, 1h 05m.
export function formatSpan(ms: number): string {
  if (!(ms > 0)) return "";
  if (ms < 1000) return "<1s";
  const seconds = Math.round(ms / 1000);
  if (seconds < 60) return `${seconds}s`;
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes}m ${String(seconds % 60).padStart(2, "0")}s`;
  return `${Math.floor(minutes / 60)}h ${String(minutes % 60).padStart(2, "0")}m`;
}

// What a phase says beside its name: the check under way while it runs,
// what it found once done, a skipped phase's reason (or that it did not
// apply), a failure's error. A string is shown as is; null says nothing.
export function phaseNote(phase: PhaseLike): Message | string | null {
  if (phase.Status === "running") return phase.Detail || null;
  if (phase.Status === "skipped") return phase.Detail || ["app.state.not_applicable"];
  if (phase.Status === "failed" && phase.Phase !== "checks") return phase.Detail || null;
  if (phase.Status !== "done" && phase.Status !== "failed") return null;
  if (phase.Phase === "report") return null;
  const base = phase.Phase.startsWith("security.") ? "security" : phase.Phase;
  return ["app.scan.count." + base, phase.Count];
}

// The card's title: running, finished in a time, or stopped after one.
export function headline(view: ProgressLike, now: number): Message {
  if (view.Active) return ["app.scan.progress.running"];
  const span = formatSpan((view.Ended || now) - view.Started) || "<1s";
  const stopped = (view.Phases ?? []).some(phase => phase.Status === "interrupted" || phase.Status === "failed" && phase.Phase !== "checks");
  return stopped ? ["app.scan.progress.stopped", span] : ["app.scan.progress.done", span];
}

// Whether a view has anything to show.
export function hasProgress(view: ProgressLike | null | undefined): boolean {
  return !!view && (view.Phases ?? []).length > 0;
}
