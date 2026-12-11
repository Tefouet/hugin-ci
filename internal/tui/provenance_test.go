package tui

import (
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/failsum"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
)

func TestProvenanceLine(t *testing.T) {
	i18n.Init("en")
	t.Cleanup(func() { i18n.Init("en") })
	p := record.Provenance{Recorded: true, Info: record.Info{Commit: "abc1234def", Dirty: true},
		Tools: []record.ToolUse{{Check: "node", Tool: "eslint", Version: "9.1.0", Source: "project"}}}
	if got := provenanceLine(p); got != "Ran on abc1234+dirty with eslint 9.1.0 (project)" {
		t.Errorf("tools: %q", got)
	}
	digest := "catthehacker/ubuntu@sha256:" + strings.Repeat("1234567890abcdef", 4)
	p = record.Provenance{Recorded: true, Info: record.Info{Commit: "abc1234def"}, Tools: []record.ToolUse{
		{Check: "act", Tool: "ubuntu-latest", Version: digest, Source: "pinned"}, {Check: "act", Tool: "act", Source: "path"}}}
	if got := provenanceLine(p); got != "Ran on abc1234 with act (path); images ubuntu-latest: catthehacker/ubuntu@sha256:1234567890ab…" {
		t.Errorf("images: %q", got)
	}
	if got := provenanceLine(record.Provenance{}); got != "Not recorded" {
		t.Errorf("none: %q", got)
	}
	i18n.Init("fr")
	if got := provenanceLine(record.Provenance{}); got != "Non enregistré" {
		t.Errorf("none fr: %q", got)
	}
}

func TestHistoryDetailProvenance(t *testing.T) {
	h := &fakeHistory{runs: sampleRuns(), provenance: map[string]record.Provenance{
		"r3": {Recorded: true, Info: record.Info{Commit: "abc1234def"}},
	}}
	m := historyModel(t, h)
	apply(t, m, send(m, press("enter")))
	if !strings.Contains(content(m), "Ran on abc1234") {
		t.Fatalf("provenance missing:\n%s", content(m))
	}
}

func TestSummaryLinesHint(t *testing.T) {
	s := failsum.Summary{Units: []failsum.Unit{{Kind: "run", StepIndex: -1, Lines: []failsum.Line{{Text: "dial tcp"}}}}, Hint: "network was cut"}
	lines := summaryLines(s, failureMax)
	if len(lines) != 2 || lines[1] != "  network was cut" {
		t.Fatalf("%q", lines)
	}
}
