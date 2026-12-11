// Pure helpers for running one job of a workflow. No DOM, no bindings.

// The jobs `id` needs, directly or not, in file order, without `id` itself.
// Needs match job IDs case-insensitively, like the CLI's --job selection.
export function needsChain(jobs: { ID: string; Needs?: string[] | null }[], id: string): string[] {
  const byID = new Map(jobs.map(job => [job.ID.toLowerCase(), job]));
  const wanted = new Set<string>();
  const seen = new Set<string>([id.toLowerCase()]);
  const queue = [id.toLowerCase()];
  while (queue.length) {
    const job = byID.get(queue.shift()!);
    for (const need of job?.Needs ?? []) {
      const key = need.toLowerCase();
      if (seen.has(key)) continue;
      seen.add(key);
      wanted.add(key);
      queue.push(key);
    }
  }
  return jobs.filter(job => wanted.has(job.ID.toLowerCase())).map(job => job.ID);
}

// How many jobs of a run actually ran, when --job left some out ("skipped").
export function partialCount(checks: { Status: string }[]): { run: number; total: number } | undefined {
  const skipped = checks.filter(check => check.Status === "skipped").length;
  return skipped ? { run: checks.length - skipped, total: checks.length } : undefined;
}

// offlineAvailable: the network cut-off needs a container, so the host
// runner cannot have it.
export function offlineAvailable(runner: string): boolean {
  return runner !== "host";
}
