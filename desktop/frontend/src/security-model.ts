// What the security screen decides, apart from the DOM: severity order and
// labels, the order of findings and licenses, the filter and the messages of
// the missing tools.

export interface SecurityFindingLike {
  Tool: string; Rule: string; Severity: string; File: string; Line: number; Title: string;
  Package: string; Version: string; Fixed: string; Redacted: string; Fingerprint: string;
  Status: string; Reason: string; New: boolean;
}
export interface SecurityGapLike { Tool: string; Install: string; Site: string }
export interface LicenseLike { Package: string; Name: string; Denied: boolean }

// A message is a catalog key and its arguments, translated by the caller.
export type Message = [string, ...(string | number)[]];

// The severities from the worst.
export const severities = ["critical", "high", "medium", "low", "info"] as const;

// critical is 4, info 0, an unknown severity -1.
export function severityRank(severity: string) {
  const index = (severities as readonly string[]).indexOf(severity);
  return index < 0 ? -1 : severities.length - 1 - index;
}

export function severityKey(severity: string) {
  return "app.security.severity." + (severityRank(severity) < 0 ? "info" : severity);
}

export function categoryKey(category: string) {
  return "app.security.category." + category;
}

export function statusKey(status: string) {
  return "app.security.status." + status;
}

// The severities with findings, worst first, for the summary chips.
export function severityCounts(counts: Record<string, number | undefined>) {
  return severities.map(severity => [severity, counts[severity] ?? 0] as const);
}

export function total(counts: Record<string, number | undefined>) {
  return severities.reduce((sum, severity) => sum + (counts[severity] ?? 0), 0);
}

// Counted findings first, worst first; accepted ones last. Stable otherwise.
export function sortFindings<T extends SecurityFindingLike>(rows: T[]): T[] {
  return [...rows].sort((a, b) =>
    Number(a.Status !== "") - Number(b.Status !== "") || severityRank(b.Severity) - severityRank(a.Severity));
}

// Denied licenses first, then by package.
export function sortLicenses<T extends LicenseLike>(rows: T[]): T[] {
  return [...rows].sort((a, b) => Number(b.Denied) - Number(a.Denied) || a.Package.localeCompare(b.Package));
}

// The start of a fingerprint, enough to recognise it; security.accept takes the whole.
export function shortFingerprint(fingerprint: string) {
  return fingerprint.slice(0, 12);
}

// "package@version", with "→ fixed" when a fixed version is known.
export function packageText(row: SecurityFindingLike) {
  if (!row.Package) return "";
  const name = row.Version ? `${row.Package}@${row.Version}` : row.Package;
  return row.Fixed ? `${name} → ${row.Fixed}` : name;
}

export function matches(row: SecurityFindingLike, query: string) {
  const needle = query.trim().toLocaleLowerCase();
  if (!needle) return true;
  return [row.File, row.Title, row.Rule, row.Package, row.Tool, row.Fingerprint]
    .some(text => text.toLocaleLowerCase().includes(needle));
}

// Why a tool is missing and how to get it: its install command, else its site.
export function gapMessage(gap: SecurityGapLike): Message {
  if (gap.Install) return ["app.security.gap.install", gap.Tool];
  if (gap.Site) return ["app.security.gap.site", gap.Tool];
  return ["app.security.gap.manual", gap.Tool];
}
