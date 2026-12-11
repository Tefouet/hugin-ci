import * as App from "../bindings/github.com/Tefouet/hugin-ci/desktop/app";
import type { RunDetail } from "../bindings/github.com/Tefouet/hugin-ci/desktop/services/models";
import { t } from "./i18n";
import { button, el, errorText, toast } from "./ui";
import { diffLines, showApprove } from "./trust-model";

// The block of a push that hooks.trust blocked: the commands waiting for an
// approval and the button that approves them, then offers to run the checks
// again. Undefined when the run was not blocked or nothing is pending now.
export async function trustBlock(detail: RunDetail, root: string): Promise<HTMLElement | undefined> {
  if (!showApprove(detail)) return undefined;
  const view = await App.TrustPending(root).catch(() => undefined);
  if (!view?.Pending) return undefined;
  const block = el("section", "failure-block trust-block");
  const head = el("div", "failure-head");
  head.append(el("h3", "", t("app.trust.title")));
  const list = el("ul", "failure-lines");
  for (const line of diffLines(view)) list.append(el("li", "trust-line", line));
  const approve = button(t("app.trust.approve"), async () => {
    approve.disabled = true;
    try {
      await App.ApproveCommands(root, view.Fingerprint);
      toast(t("app.trust.approved"), "good");
      approve.replaceWith(button(t("app.trust.rerun"), async () => {
        try {
          await App.RunCheck(root);
          toast(t("app.toast.verify", detail.Row.Project));
        } catch (error) {
          toast(errorText(error), "bad");
        }
      }));
    } catch (error) {
      approve.disabled = false;
      toast(errorText(error), "bad");
    }
  });
  block.append(head, list, approve);
  return block;
}
