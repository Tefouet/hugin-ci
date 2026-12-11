package cli

import (
	"encoding/json"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/record"
)

func TestHistoryJSON(t *testing.T) {
	isolate(t)
	if r := runCLI(t, "", "history", "--json"); r.code != 0 || r.stdout != "[]\n" {
		t.Fatalf("empty history: exit %d %q %s", r.code, r.stdout, r.stderr)
	}
	dataDir, err := DataDir()
	if err != nil {
		t.Fatal(err)
	}
	s, err := record.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	run, _ := s.Begin(record.Meta{Project: "shop", Kind: "verify", Source: "manual"})
	run.SetInfo(record.Info{Commit: "abc1234", Version: "1.0.0"})
	run.AddTools([]record.ToolUse{{Check: "go", Tool: "go", Version: "go1.26", Source: "path"}})
	run.Finish(1)
	s.Close()

	r := runCLI(t, "", "history", "--json")
	var got []map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &got); err != nil || r.code != 0 || len(got) != 1 {
		t.Fatalf("exit %d %v\n%s", r.code, err, r.stdout)
	}
	item := got[0]
	if item["id"] != run.ID || item["project"] != "shop" || item["code"] != 1.0 || item["state"] != "failed" {
		t.Fatalf("%v", item)
	}
	prov, _ := item["provenance"].(map[string]any)
	info, _ := prov["info"].(map[string]any)
	tools, _ := prov["tools"].([]any)
	if prov["recorded"] != true || info["commit"] != "abc1234" || len(tools) != 1 {
		t.Fatalf("provenance %v", prov)
	}
}
