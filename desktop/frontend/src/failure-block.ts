import * as App from "../bindings/github.com/Tefouet/hugin-ci/desktop/app";
import type { Line, Summary, Unit } from "../bindings/github.com/Tefouet/hugin-ci/internal/failsum/models";
import { summaryText, unitTitle } from "./failure";
import { t } from "./i18n";
import { button, el, errorText, toast } from "./ui";

// The failure block: each failed unit with its lines. A line click goes to
// onLine; "Open" shows next to lines that name a file when the project root is known.
export function failureBlock(s: Summary, opts: { root?: string; onLine: (unit: Unit, line: Line) => void }): HTMLElement | undefined {
  const units = s.Units ?? [];
  if (!units.length && !s.Hint) return undefined;
  const block = el("section", "failure-block");
  const copy = button(t("app.failure.copy"), async () => {
    const copied = await App.CopyText(summaryText(s, t)).catch(() => false);
    toast(t(copied ? "app.workflow.copied" : "app.workflow.copyfailed"), copied ? "good" : "bad");
  }, "quiet");
  const head = el("div", "failure-head");
  head.append(el("h3", "", t("app.failure.title")), copy);
  block.append(head);
  for (const unit of units) {
    const group = el("div", "failure-unit");
    const title = unitTitle(unit);
    if (title) group.append(el("strong", "failure-name", title));
    const lines = unit.Lines ?? [];
    if (!lines.length) group.append(el("p", "meta", t("app.failure.none")));
    const list = el("ul", "failure-lines");
    for (const line of lines) {
      const item = el("li");
      item.append(button(line.Text, () => opts.onLine(unit, line), "failure-line"));
      if (line.Path && opts.root) {
        const root = opts.root;
        item.append(button(t("app.failure.open"), async () => {
          try {
            await App.OpenSource(root, line.Path);
          } catch (error) {
            toast(errorText(error), "bad");
          }
        }, "quiet failure-open"));
      }
      list.append(item);
    }
    if (lines.length) group.append(list);
    block.append(group);
  }
  if (s.Hint) block.append(el("p", "failure-hint", s.Hint));
  return block;
}
