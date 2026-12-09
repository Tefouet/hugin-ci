// Pure rules of the step-by-step run view: states, default selection, folding
// and durations. Structural types keep it free of the generated bindings, so
// node tests can import it.

export interface StepLike {
  Name: string;
  Stage: string;
  Result: string;
  Start: string;
  DurationMS: number;
  Lines: { Text: string; Raw: boolean }[] | null;
}
export interface VariantLike { Name: string; Label: string; Steps: StepLike[] | null }
export interface JobLike { ID: string; Caller?: string; Variants: VariantLike[] | null }
export interface CheckLike { ID: string; Status: string }

// One line of the job column: a job with nothing recorded, a group header (a
// matrix job or a job that calls a workflow), or a variant to select.
export type JobRow<J extends JobLike> =
  | { kind: "empty"; id: string; state: string }
  | { kind: "group"; id: string; state: string }
  | { kind: "variant"; job: J; variant: VariantOf<J>; label: string; nested: boolean; state?: string };

type VariantOf<J extends JobLike> = NonNullable<J["Variants"]>[number];

// Lays out the job column. The run's checks give the order and the job
// states (History's own); jobs of a called workflow sit under the calling
// job, and matrix variants under their job.
export function jobRows<J extends JobLike>(jobs: J[], checks: CheckLike[], active: boolean): JobRow<J>[] {
  const states = new Map(checks.map(check => [check.ID, check.Status]));
  const own = new Map(jobs.filter(job => !job.Caller).map(job => [job.ID, job]));
  const called = new Map<string, J[]>();
  for (const job of jobs) {
    if (job.Caller) called.set(job.Caller, [...(called.get(job.Caller) ?? []), job]);
  }
  const order = checks.map(check => check.ID);
  for (const id of Array.from(own.keys()).concat(Array.from(called.keys()))) if (!order.includes(id)) order.push(id);

  const rows: JobRow<J>[] = [];
  const variantsOf = (job: J, nested: boolean, prefix: boolean) => {
    for (const variant of (job.Variants ?? []) as VariantOf<J>[]) {
      const label = prefix ? (variant.Label ? `${job.ID} (${variant.Label})` : job.ID) : (variant.Label || variant.Name.trim());
      rows.push({ kind: "variant", job, variant, label, nested });
    }
  };
  for (const id of order) {
    const job = own.get(id);
    const inner = called.get(id) ?? [];
    const state = states.get(id);
    const variants = job?.Variants ?? [];
    if (inner.length) {
      rows.push({ kind: "group", id, state: state ?? (active ? "running" : "not_run") });
      for (const child of inner) variantsOf(child, true, true);
    } else if (!job || !variants.length) {
      rows.push({ kind: "empty", id, state: state ?? "planned" });
    } else if (variants.length === 1 && !variants[0].Label) {
      rows.push({ kind: "variant", job, variant: variants[0] as VariantOf<J>, label: id, nested: false, state });
    } else {
      rows.push({ kind: "group", id, state: state ?? (active ? "running" : "not_run") });
      variantsOf(job, true, false);
    }
  }
  return rows;
}

export type StepState = "passed" | "failed" | "not_applicable" | "running" | "not_run";

// A step without a result runs while the run is active; once it ended, act
// stopped before reporting it.
export function stepState(step: StepLike, active: boolean): StepState {
  if (step.Result === "success") return "passed";
  if (step.Result === "failure") return "failed";
  if (step.Result === "skipped") return "not_applicable";
  return active ? "running" : "not_run";
}

// The states of a job's steps, in order. Steps run one after the other, so a
// step without a result that a later step follows has ended: act reports no
// result for some (a "Pre" step that only downloads its action), and a
// failure would have been reported.
export function stepStates(steps: StepLike[] | null, active: boolean): StepState[] {
  const all = steps ?? [];
  return all.map((step, index) => !step.Result && index < all.length - 1 ? "passed" : stepState(step, active));
}

export function variantState(variant: VariantLike, active: boolean): StepState {
  const states = stepStates(variant.Steps, active);
  if (states.includes("failed")) return "failed";
  if (states.includes("running")) return "running";
  if (states.includes("not_run")) return "not_run";
  if (states.length && states.every(state => state === "not_applicable")) return "not_applicable";
  return states.length ? "passed" : active ? "running" : "not_run";
}

export function variantKey(job: JobLike, variant: VariantLike): string {
  return (job.Caller ?? "") + "\u0000" + job.ID + "\u0000" + variant.Name;
}

// The index keeps two steps of the same name apart (a repeated `run:` line).
export function stepKey(step: StepLike, index: number): string {
  return index + "\u0000" + step.Stage + "\u0000" + step.Name;
}

export function variantTitle(job: JobLike, variant: VariantLike): string {
  const title = variant.Label ? `${job.ID} (${variant.Label})` : job.ID;
  return job.Caller ? `${job.Caller} / ${title}` : title;
}

// Keeps the current selection while it exists; otherwise the first failed
// variant, else the first running one, else the first.
export function pickVariant(jobs: JobLike[], active: boolean, current = ""): string {
  const all = jobs.flatMap(job => (job.Variants ?? []).map(variant => ({ job, variant })));
  if (all.some(({ job, variant }) => variantKey(job, variant) === current)) return current;
  const by = (state: StepState) => all.find(({ variant }) => variantState(variant, active) === state);
  const pick = by("failed") ?? by("running") ?? all[0];
  return pick ? variantKey(pick.job, pick.variant) : "";
}

// Failed steps unfold; with none, the running step does.
export function defaultOpen(steps: StepLike[], active: boolean): Set<string> {
  const states = stepStates(steps, active);
  const keys = (state: StepState) => steps.flatMap((step, index) =>
    states[index] === state ? [stepKey(step, index)] : []);
  const failed = keys("failed");
  return new Set(failed.length ? failed : keys("running"));
}

// Remembers what the user folded or unfolded, per variant. Until the user
// touches a variant, it follows the default (the running step moves on).
export class Folding {
  private chosen = new Map<string, Set<string>>();

  isOpen(variant: string, step: string, defaults: Set<string>): boolean {
    return (this.chosen.get(variant) ?? defaults).has(step);
  }

  toggle(variant: string, step: string, defaults: Set<string>) {
    const open = new Set(this.chosen.get(variant) ?? defaults);
    if (open.has(step)) open.delete(step);
    else open.add(step);
    this.chosen.set(variant, open);
  }
}

export function formatSpan(ms: number): string {
  if (!(ms > 0)) return "";
  if (ms < 1000) return "<1s";
  const seconds = Math.round(ms / 1000);
  if (seconds < 60) return `${seconds}s`;
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes}m ${String(seconds % 60).padStart(2, "0")}s`;
  return `${Math.floor(minutes / 60)}h ${String(minutes % 60).padStart(2, "0")}m`;
}

export const maxStepLines = 5000;

// The last lines of a long step, with how many earlier ones are hidden.
export function tailLines<T>(lines: T[] | null, max = maxStepLines): { shown: T[]; hidden: number } {
  const all = lines ?? [];
  const hidden = Math.max(0, all.length - max);
  return { shown: hidden ? all.slice(hidden) : all, hidden };
}
