export type ProjectState = "failed" | "passed" | "running" | "never" | "other";
export type ProjectFilter = "" | "failed" | "passed" | "running" | "never";
export type ProjectSort = "" | "name" | "recent" | "state";

export interface LatestRun {
  State: string;
  Started: string;
}

export interface ProjectItem {
  Root: string;
  Name: string;
  index: number;
  latest?: LatestRun;
  active: boolean;
}

export function projectState(item: ProjectItem): ProjectState {
  if (item.active || item.latest?.State === "running") return "running";
  if (!item.latest) return "never";
  if (item.latest.State === "failed") return "failed";
  if (item.latest.State === "passed" || item.latest.State === "cached") return "passed";
  return "other";
}

export function matches(item: ProjectItem, query: string, filter: ProjectFilter) {
  const needle = query.trim().toLocaleLowerCase();
  if (needle && !item.Name.toLocaleLowerCase().includes(needle) && !item.Root.toLocaleLowerCase().includes(needle)) {
    return false;
  }
  return !filter || projectState(item) === filter;
}

// Failures need attention first, then work in progress, then the rest.
const urgency: Record<ProjectState, number> = { failed: 0, running: 1, other: 2, passed: 3, never: 4 };

export function sortProjects(items: ProjectItem[], sort: ProjectSort): ProjectItem[] {
  const started = (item: ProjectItem) => item.latest ? Date.parse(item.latest.Started) : -Infinity;
  const byName = (a: ProjectItem, b: ProjectItem) => a.Name.localeCompare(b.Name, undefined, { sensitivity: "base" });
  const compare: Record<ProjectSort, (a: ProjectItem, b: ProjectItem) => number> = {
    "": (a, b) => a.index - b.index,
    name: (a, b) => byName(a, b) || a.index - b.index,
    recent: (a, b) => started(b) - started(a) || byName(a, b),
    state: (a, b) => urgency[projectState(a)] - urgency[projectState(b)] || started(b) - started(a) || byName(a, b),
  };
  return [...items].sort(compare[sort]);
}

export function counts(items: ProjectItem[], query: string) {
  const result: Record<ProjectFilter, number> = { "": 0, failed: 0, passed: 0, running: 0, never: 0 };
  for (const item of items) {
    if (!matches(item, query, "")) continue;
    result[""]++;
    const state = projectState(item);
    if (state !== "other") result[state]++;
  }
  return result;
}
