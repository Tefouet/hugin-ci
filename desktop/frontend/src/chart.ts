import type { Series } from "../bindings/github.com/Tefouet/hugin-ci/desktop/services/models";

export function timeRange(series: Series[]) {
  const times = series.flatMap(group => group.Points.map(point => Date.parse(point.At)));
  return times.length ? { first: Math.min(...times), last: Math.max(...times) } : null;
}

// Each path is an SVG polyline's points attribute, on a time scale shared by all profiles.
export function segments(series: Series[], width: number, height: number) {
  const range = timeRange(series);
  return series.map(({ Profile, Points }) => {
    const paths: string[] = [];
    let points: string[] = [];
    for (const point of Points) {
      if (point.Break || point.Score === null) {
        if (points.length) paths.push(points.join(" "));
        points = [];
      }
      if (point.Score === null || !range) continue;
      const x = range.last === range.first ? width / 2
        : width * (Date.parse(point.At) - range.first) / (range.last - range.first);
      const score = Math.max(0, Math.min(100, point.Score));
      const y = height * (100 - score) / 100;
      points.push(`${x},${y}`);
    }
    if (points.length) paths.push(points.join(" "));
    return { profile: Profile, paths };
  });
}
