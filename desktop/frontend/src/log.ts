// Classify a log line so the journal reads like a terminal: results and section rules stand out.
export function lineKind(line: string): "bad" | "good" | "head" | "" {
  const text = line.trimStart();
  if (/^(✗|✘|FAIL\b|--- FAIL|panic:|error\b|Error\b)/.test(text)) return "bad";
  // Logrus-style entries from tools such as act, in text or JSON form.
  if (/\blevel=(fatal|error)\b|"level":\s*"(fatal|error)"/.test(text)) return "bad";
  if (/^(✓|✔|ok\s|PASS\b|--- PASS)/.test(text)) return "good";
  if (/^(▶|──|==>)/.test(text)) return "head";
  return "";
}

// Append streamed text line by line; an unfinished line waits as plain text until its end arrives.
export function logWriter(pre: HTMLElement) {
  let partial = "";
  let tail: Text | null = null;
  return (text: string) => {
    const lines = (partial + text).split("\n");
    partial = lines.pop() ?? "";
    tail?.remove();
    tail = null;
    for (const line of lines) {
      const kind = lineKind(line);
      if (!kind) {
        pre.append(line + "\n");
        continue;
      }
      const span = document.createElement("span");
      span.className = "log-" + kind;
      span.textContent = line + "\n";
      pre.append(span);
    }
    if (partial) {
      tail = document.createTextNode(partial);
      pre.append(tail);
    }
  };
}
