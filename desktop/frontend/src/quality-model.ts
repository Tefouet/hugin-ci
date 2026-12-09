// What the quality screen decides, apart from the DOM: the messages that say
// why a part of the score is missing, the trend line and the finding filter.

export interface GapLike { Lang: string; Kind: string; Tool: string; Install: string }
export interface TrendLike { HasPrevious: boolean; Comparable: boolean; Delta: number; TodoDelta: number }
export interface FindingLike {
  File: string; Line: number; EndLine: number; Name: string; Kind: string; Value: number;
  A: number; B: number; Other: string; OtherLine: number; From: string; To: string; Reason: string; Tail: string;
}

// A message is a catalog key and its arguments, translated by the caller.
export type Message = [string, ...(string | number)[]];

const langNames: Record<string, string> = { js: "JavaScript/TypeScript", python: "Python", go: "Go", rust: "Rust" };

export function langName(lang: string) {
  return langNames[lang] ?? lang;
}

// The config setting that turned a part off.
const offSettings: Record<string, string> = {
  complexity: "quality.complexity: 0",
  duplication: "quality.duplication: 0",
  deadcode: "quality.deadcode: false",
};

export function gapMessage(part: string, gap: GapLike, profile: string): Message {
  const lang = langName(gap.Lang);
  switch (gap.Kind) {
    case "tool":
      return gap.Tool === "knip" ? ["app.quality.gap.knip", lang] : ["app.quality.gap.tool", lang, gap.Tool];
    case "na":
      return ["app.quality.gap.na", lang, gap.Tool];
    case "noreport":
      return ["app.quality.gap.noreport", lang];
    case "off":
      return ["app.quality.gap.off", offSettings[part] ?? part];
    case "profile":
      return ["app.quality.gap.profile", profile];
  }
  return ["app.quality.gap.none"];
}

// Only the full and release profiles run the tests: a missing coverage
// report or unrun checks are solved by choosing one of them.
export function wantsFullProfile(gap: GapLike, profile: string) {
  return (gap.Kind === "profile" || gap.Kind === "noreport") && profile !== "full" && profile !== "release";
}

export function trendKey(trend: TrendLike) {
  if (!trend.HasPrevious) return "app.quality.trend.first";
  if (!trend.Comparable) return "app.quality.trend.incomparable";
  return trend.Delta === 0 ? "app.quality.trend.same" : "app.quality.trend.delta";
}

// "file:line" or "file:line-end"; a file alone when no line is known.
export function location(file: string, line = 0, end = 0) {
  if (!line) return file;
  return end && end !== line ? `${file}:${line}-${end}` : `${file}:${line}`;
}

export function matches(row: FindingLike, query: string) {
  const needle = query.trim().toLocaleLowerCase();
  if (!needle) return true;
  return [row.File, row.Name, row.Other, row.Kind].some(text => text.toLocaleLowerCase().includes(needle));
}
