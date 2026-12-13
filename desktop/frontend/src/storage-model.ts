// Byte counts for people: one decimal at most, in the language's units.
const units: Record<string, string[]> = {
  en: ["B", "KB", "MB", "GB", "TB"],
  fr: ["o", "Ko", "Mo", "Go", "To"],
};

export function formatBytes(bytes: number, lang: string): string {
  const names = units[lang] ?? units.en;
  let value = bytes, unit = 0;
  while (value >= 1024 && unit < names.length - 1) {
    value /= 1024;
    unit++;
  }
  const digits = unit === 0 ? 0 : 1;
  const text = new Intl.NumberFormat(lang, { maximumFractionDigits: digits, useGrouping: false }).format(value);
  return `${text} ${names[unit]}`;
}
