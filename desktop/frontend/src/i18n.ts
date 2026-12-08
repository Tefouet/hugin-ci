let messages: Record<string, string | undefined> = {};

export function initStrings(strings: typeof messages) {
  messages = strings;
  document.documentElement.lang = t("app.lang");
  document.title = t("app.name");
}

export function t(key: string, value?: string | number): string {
  const message = messages[key] ?? key;
  return value === undefined ? message : message.replace(/%[ds]/, () => String(value));
}
