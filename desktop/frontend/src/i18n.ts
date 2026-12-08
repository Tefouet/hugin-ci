let messages: Record<string, string | undefined> = {};

export function initStrings(strings: typeof messages) {
  messages = strings;
  document.documentElement.lang = t("app.lang");
  document.title = t("app.name");
}

export function launchLabel(kind: string, file?: string): string {
  return [t(`app.launch.kind.${kind}`), file].filter(Boolean).join(" ");
}

export function exitText(code: number): string {
  return code === -1 ? t("app.project.stopped") : t("app.project.exit", code);
}

export function t(key: string, value?: string | number): string {
  const message = messages[key] ?? key;
  return value === undefined ? message : message.replace(/%[ds]/, () => String(value));
}
