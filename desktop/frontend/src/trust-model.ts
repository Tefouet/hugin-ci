// The approval of repository commands from a push that hooks.trust blocked.

type TrustDetail = { Row: { State: string }; Checks?: { ID: string; Status: string }[] | null };
type TrustDiff = { Added?: string[] | null; Removed?: string[] | null };

// showApprove is true for a failed run whose "trust" step failed.
export function showApprove(detail: TrustDetail): boolean {
  return detail.Row.State === "failed" && (detail.Checks ?? []).some(c => c.ID === "trust" && c.Status === "failed");
}

// diffLines lists the removed commands, then the added ones, as the CLI does.
export function diffLines(view: TrustDiff): string[] {
  return [...(view.Removed ?? []).map(line => "- " + line), ...(view.Added ?? []).map(line => "+ " + line)];
}
