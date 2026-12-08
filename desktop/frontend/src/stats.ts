interface Row {
  ID: string;
  Project: string;
  State: string;
  Started: string;
  Ended: string;
}

const finished = new Set(["passed", "failed"]);

export function runMillis(row: Row): number | null {
  if (!row.Ended || row.Ended.startsWith("0001-")) return null;
  const ms = Date.parse(row.Ended) - Date.parse(row.Started);
  return Number.isFinite(ms) && ms >= 0 ? ms : null;
}

function sameDay(a: Date, b: Date) {
  return a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate();
}

// Rows arrive newest first, as the history page returns them.
export function summarize(rows: Row[], now: Date) {
  const done = rows.filter(row => finished.has(row.State));
  const passed = done.filter(row => row.State === "passed").length;
  const times = done.map(runMillis).filter((ms): ms is number => ms !== null).sort((a, b) => a - b);
  const middle = times.length >> 1;
  const median = times.length ? (times.length % 2 ? times[middle] : (times[middle - 1] + times[middle]) / 2) : null;
  const today = rows.filter(row => sameDay(new Date(row.Started), now));
  const latest = new Map<string, string>();
  for (const row of done) if (!latest.has(row.Project)) latest.set(row.Project, row.State);
  return {
    finished: done.length,
    rate: done.length ? passed / done.length : null,
    median,
    today: today.length,
    todayFailed: today.filter(row => row.State === "failed").length,
    failing: Array.from(latest.values()).filter(state => state === "failed").length,
    projects: latest.size,
  };
}

// The last runs, oldest first, each with its height share of the slowest one.
export function bars(rows: Row[], count: number) {
  const picked = rows.slice(0, count).reverse();
  const slowest = Math.max(0, ...picked.map(row => runMillis(row) ?? 0));
  return picked.map(row => {
    const ms = runMillis(row);
    return { row, ms, share: ms && slowest ? ms / slowest : 0 };
  });
}
