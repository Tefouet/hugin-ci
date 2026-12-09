import * as App from "../bindings/github.com/Tefouet/hugin-ci/desktop/app";
import { commandRow } from "./copy";
import { t } from "./i18n";
import { button, errorText, toast } from "./ui";

// What an Install button reports to its screen: an error message ("" clears
// it) and how to scan again once the tool is there.
export interface InstallHooks {
  report: (message: string) => void;
  rescan: () => void;
}

// Installs a tool a scan missed; the next scan measures it.
export async function installTool(root: string, tool: string, trigger: HTMLButtonElement, hooks: InstallHooks) {
  if (trigger.disabled) return;
  trigger.disabled = true;
  trigger.textContent = t("app.quality.installing");
  hooks.report("");
  try {
    await App.InstallTool(root, tool);
    toast(t("app.quality.installed", tool), "good");
    trigger.replaceWith(button(t("app.quality.rescan"), hooks.rescan, "quiet"));
  } catch (error) {
    hooks.report(errorText(error));
    trigger.disabled = false;
    trigger.textContent = t("app.quality.installnow");
  }
}

// The install command of a missing tool, with Copy and Install buttons.
export function installRow(command: string, install: (trigger: HTMLButtonElement) => void) {
  const row = commandRow(t("app.quality.install"), command);
  const trigger: HTMLButtonElement = button(t("app.quality.installnow"), () => install(trigger), "quiet");
  row.append(trigger);
  return row;
}
