interface GraphJob {
  ID: string;
  Needs: string[];
}

interface Box {
  id: string;
  x: number;
  y: number;
}

export function layoutBoxes(columns: GraphJob[][], unresolved: GraphJob[],
  size: { width: number; height: number; columnGap: number; rowGap: number }, perRow = 0) {
  const groups = unresolved.length ? [...columns, unresolved] : columns;
  const boxes: Box[] = [];
  const byID = new Map<string, Box>();
  const place = (job: GraphJob, column: number, row: number) => {
    const box = { id: job.ID, x: column * (size.width + size.columnGap),
      y: row * (size.height + size.rowGap) };
    boxes.push(box);
    byID.set(job.ID.toLowerCase(), box);
  };
  // Jobs that need nothing form a single column; wrap them so a long list stays readable.
  const independent = groups.length === 1 && groups[0].every(job => !(job.Needs ?? []).length);
  if (independent && perRow > 1) {
    groups[0].forEach((job, index) => place(job, index % perRow, Math.floor(index / perRow)));
  } else {
    groups.forEach((jobs, column) => jobs.forEach((job, row) => place(job, column, row)));
  }

  const edges: { from: string; to: string; path: string }[] = [];
  for (const job of groups.flat()) {
    const target = byID.get(job.ID.toLowerCase())!;
    for (const need of job.Needs ?? []) {
      const source = byID.get(need.toLowerCase());
      if (!source) continue;
      const x = source.x + size.width, y = source.y + size.height / 2;
      const endY = target.y + size.height / 2;
      const start = `M ${x} ${y}`;
      let path: string;
      if (source.x === target.x) {
        // Cyclic and self dependencies return to the right side of the box.
        path = `${start} h 14 V ${endY - size.height / 4} H ${x}`;
      } else if (target.x - source.x > size.width + size.columnGap) {
        // Bypass the boxes in intervening columns above the first row.
        path = `${start} h 10 V -8 H ${target.x - 10} V ${endY} H ${target.x}`;
      } else {
        path = `${start} H ${(x + target.x) / 2} V ${endY} H ${target.x}`;
      }
      edges.push({ from: source.id, to: job.ID, path });
    }
  }
  return { boxes, edges };
}
