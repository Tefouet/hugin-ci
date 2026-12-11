// The JSON names of record.Provenance.
type Tool = { check: string; tool: string; version: string; source: string };
type Provenance = { recorded: boolean; info: { commit: string; dirty: boolean }; tools?: Tool[] | null };
type Translate = (key: string, ...values: string[]) => string;

// How many hex digits of an image digest the line keeps.
const digestShown = 12;

// provenanceLine says what a run ran: its commit, a changed tree, the tools
// and act's images, through tr (i18n's t). internal/tui/provenance.go
// writes the same text.
export function provenanceLine(p: Provenance, tr: Translate): string {
  if (!p.recorded) return tr("app.provenance.none");
  let line = tr("app.provenance.ran");
  if (p.info.commit) line = tr("app.provenance.on", p.info.commit.slice(0, 7) + (p.info.dirty ? "+dirty" : ""));
  const tools: string[] = [];
  const images: string[] = [];
  for (const u of p.tools ?? []) {
    if (u.source === "pinned") images.push(`${u.tool}: ${shortImage(u.version)}`);
    else if (u.source === "actrc") images.push("actrc");
    else tools.push(`${u.version ? `${u.tool} ${u.version}` : u.tool} (${u.source})`);
  }
  if (tools.length) line += tr("app.provenance.with", tools.join(", "));
  if (images.length) line += tr("app.provenance.images", images.join(", "));
  return line;
}

function shortImage(image: string): string {
  const at = image.indexOf("@sha256:");
  if (at < 0) return image;
  const digest = image.slice(at + 8);
  return digest.length <= digestShown ? image : `${image.slice(0, at)}@sha256:${digest.slice(0, digestShown)}…`;
}
