import * as App from "../bindings/github.com/Tefouet/hugin-ci/desktop/app";
import { t } from "./i18n";
import { button, el, toast } from "./ui";

// A shell command to run by hand: a label, the command and a Copy button.
export function commandRow(label: string, command: string) {
  const row = el("div", "port-command");
  const copy = button(t("app.workflow.copy"), async () => {
    const copied = await App.CopyText(command).catch(() => false);
    toast(t(copied ? "app.workflow.copied" : "app.workflow.copyfailed"), copied ? "good" : "bad");
  }, "quiet");
  row.append(el("span", "meta", label), el("code", "", command), copy);
  return row;
}
