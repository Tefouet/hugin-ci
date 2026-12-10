let messages: Record<string, string | undefined> = {};

export function initStrings(strings: typeof messages) {
  messages = strings;
  document.documentElement.lang = t("app.lang");
  document.title = t("app.name");
}

export function launchLabel(kind: string, file?: string, job?: string): string {
  return [t(`app.launch.kind.${kind}`), file && job ? t("app.launch.job", file, job) : file].filter(Boolean).join(" ");
}

export function exitText(code: number): string {
  return code === -1 ? t("app.project.stopped") : t("app.project.exit", code);
}

// Each %s or %d takes the next value, in order. An undefined value is no
// value: the message stays as written.
export function t(key: string, ...given: (string | number | undefined)[]): string {
  const message = messages[key] ?? key;
  const values = given.filter(value => value !== undefined);
  let next = 0;
  return values.length ? message.replace(/%[ds]/g, match => next < values.length ? String(values[next++]) : match) : message;
}
