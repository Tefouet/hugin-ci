import * as App from "../bindings/github.com/Tefouet/hugin-ci/desktop/app";
import type { StorageView } from "../bindings/github.com/Tefouet/hugin-ci/desktop/services/models";
import { t } from "./i18n";
import { formatBytes } from "./storage-model";
import { cardHead, confirmButton, el, errorText, notice, pageHead, toast } from "./ui";

// One item of the screen: what it is, what it keeps, and its purge.
type Item = { id: string; title: string; icon: string; hint: string; size: (v: StorageView) => string };

export function storageView(panel: HTMLElement) {
  const lang = t("app.lang");
  const bytes = (n: number) => formatBytes(n, lang);
  const items: Item[] = [
    { id: "workflows", title: "app.storage.workflows", icon: "workflows", hint: "app.storage.workflows.hint",
      size: v => t("app.storage.workflows.size", bytes(v.WorkflowBytes)) },
    { id: "history", title: "app.storage.history", icon: "history", hint: "app.storage.history.hint",
      size: v => t("app.storage.history.size", v.Runs, bytes(v.LogBytes)) },
    { id: "results", title: "app.storage.results", icon: "refresh", hint: "app.storage.results.hint",
      size: v => t("app.storage.results.size", v.Passed) },
    { id: "images", title: "app.storage.images", icon: "download", hint: "app.storage.images.hint",
      size: v => t("app.storage.images.size", (v.Images ?? []).length) },
  ];
  const message = notice("");
  const running = el("p", "meta");
  const list = el("div", "storage-list");
  panel.replaceChildren(pageHead(t("app.nav.storage")), el("p", "meta", t("app.storage.intro")), message,
    running, list);
  let closed = false, busy = "";
  let view: StorageView | undefined;

  async function load() {
    try {
      const next = await App.StorageView();
      if (closed) return;
      view = next;
      render();
    } catch (error) {
      if (!closed) message.textContent = errorText(error);
    }
  }

  function render() {
    if (!view) return;
    const v = view;
    running.textContent = v.Running ? t("app.storage.running") : "";
    list.replaceChildren(...items.map(item => {
      const card = el("section", "card");
      const label = busy === item.id ? t("app.storage.purging") : t("app.storage.purge");
      const purge = confirmButton(label, t("app.storage.confirm"), () => void purgeItem(item), "danger");
      purge.disabled = !!busy || v.Running;
      card.append(cardHead(t(item.title), item.icon, purge), el("p", "", t(item.hint)),
        el("p", "meta", item.size(v)));
      return card;
    }));
  }

  async function purgeItem(item: Item) {
    busy = item.id;
    render();
    try {
      await App.PurgeStorage(item.id);
      message.textContent = "";
      toast(t("app.storage.done", t(item.title)), "good");
    } catch (error) {
      message.textContent = errorText(error);
    } finally {
      busy = "";
      await load();
    }
  }

  void load();
  return { close() { closed = true; }, refresh: load };
}
