// Pure rules of the failure summary, free of the DOM and the generated
// bindings (types only), so node tests can import it.
import type { Summary, Unit } from "../bindings/github.com/Tefouet/hugin-ci/internal/failsum/models";

// Where 1-based `line` starts in the text nodes of a log <pre>, given the text
// of each child node in order. A start at the end of a chunk belongs to the next one.
export function locateLine(chunks: string[], line: number): { chunk: number; offset: number } | undefined {
  if (!(line >= 1)) return undefined;
  let chunk = 0;
  let offset = 0;
  for (let current = 1; current < line; current++) {
    // Find the end of the current line, then step past it.
    for (;;) {
      if (chunk >= chunks.length) return undefined;
      const end = chunks[chunk].indexOf("\n", offset);
      if (end >= 0) {
        offset = end + 1;
        break;
      }
      chunk++;
      offset = 0;
    }
  }
  while (chunk < chunks.length && offset >= chunks[chunk].length) {
    chunk++;
    offset = 0;
  }
  return chunk < chunks.length ? { chunk, offset } : undefined;
}

// A unit's title: a step reads "job · step", the others use their name (a run unit has none).
export function unitTitle(unit: Pick<Unit, "Kind" | "Name" | "Job">): string {
  return unit.Kind === "step" && unit.Job ? `${unit.Job} · ${unit.Name}` : unit.Name;
}

// Whether any unit of the summary has a line to show.
export function hasLines(s: Summary | undefined): boolean {
  return (s?.Units ?? []).some(unit => (unit.Lines?.length ?? 0) > 0);
}

// The root of the project a history row names, by its base name: only when
// exactly one known project has that name, as the summary itself resolves it.
export function projectRoot(projects: { Name: string; Root: string }[], name: string): string | undefined {
  const match = projects.filter(item => item.Name === name);
  return match.length === 1 ? match[0].Root : undefined;
}

// The text "Copy" puts on the clipboard: one `unit — line` per line.
// `translate` turns the key of the "no line" message into text; the bare key by default.
export function summaryText(s: Summary, translate: (key: string) => string = key => key): string {
  const rows: string[] = [];
  for (const unit of s.Units ?? []) {
    const lines = unit.Lines?.length ? unit.Lines.map(line => line.Text) : [translate("app.failure.none")];
    const title = unitTitle(unit);
    for (const text of lines) rows.push(title ? `${title} — ${text}` : text);
  }
  if (s.Hint) rows.push(s.Hint);
  return rows.join("\n");
}
