// A recorded terminal session: the "$ " lines at the top are what was typed,
// everything after is output (which can hold "$ " lines of its own, such as
// the commands a check runs).

export type Line = { kind: 'cmd' | 'out'; text: string };
export type Status = 'pass' | 'fail' | 'neutral';

export function parseTranscript(text: string): Line[] {
  const raw = text.endsWith('\n') ? text.slice(0, -1) : text;
  let typing = true;
  return raw.split('\n').map((line) => {
    if (typing && line.startsWith('$ ')) return { kind: 'cmd', text: line.slice(2) };
    typing = false;
    return { kind: 'out', text: line };
  });
}

const FAIL = /^(✗|--- FAIL|FAIL\b|error:)/;
const PASS = /^(✓|ok\s)/;

export function statusOf(line: string): Status {
  if (FAIL.test(line)) return 'fail';
  if (PASS.test(line)) return 'pass';
  return 'neutral';
}

/**
 * The quality gate's own lines in a push recording: after the last "── "
 * check header, up to and including its verdict line (✓ or ✗).
 */
export function gateExcerpt(text: string): string[] {
  const lines = text.split('\n');
  const start = lines.findLastIndex((l) => l.startsWith('── '));
  if (start < 0) return [];
  const end = lines.findIndex((l, i) => i > start && /^[✓✗–]/.test(l));
  return lines.slice(start + 1, end < 0 ? undefined : end + 1);
}
