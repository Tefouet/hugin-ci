package hook

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/testutil"
	"github.com/Tefouet/hugin-ci/internal/trust"
)

const pushSHA = "1111111111111111111111111111111111111111"

// trustRepo is a repository whose only check is the go command cmd (with
// marker as its log), the quality gate off.
func trustRepo(t *testing.T, marker, suffix string) string {
	t.Helper()
	dir := testutil.NewRepo(t)
	setTrustCommand(t, dir, marker, suffix)
	return dir
}

func setTrustCommand(t *testing.T, dir, marker, suffix string) {
	t.Helper()
	testutil.Commit(t, dir, map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.26\n",
		".hugin-ci.yml": "disable: [quality]\ncommands:\n  go: ['echo run>> \"" + marker + "\"" + suffix + "']\n",
	})
}

func trustHarness(t *testing.T, dir, mode string) *harness {
	t.Helper()
	h := newHarness(t, dir)
	if mode != "" {
		testutil.Write(t, h.env.ConfigDir, map[string]string{"hugin-ci/config.yml": "hooks:\n  trust: " + mode + "\n"})
	}
	h.env.Stdin = strings.NewReader(pushLine("main", pushSHA, zeros))
	return h
}

func approved(t *testing.T, dataDir, root string) (trust.Entry, bool) {
	t.Helper()
	e, ok, err := trust.Open(dataDir).Get(root)
	if err != nil {
		t.Fatal(err)
	}
	return e, ok
}

func TestTrustWarnFirstRun(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "marker")
	dir := trustRepo(t, marker, "")
	h := trustHarness(t, dir, "")
	if code := PrePush(context.Background(), h.env); code != 0 {
		t.Fatalf("code %d\n%s", code, h.stdout)
	}
	out := h.stdout.String()
	if !strings.Contains(out, i18n.T("trust.new")) || !strings.Contains(out, "+ go: echo run>>") {
		t.Errorf("output:\n%s", out)
	}
	if _, ok := approved(t, h.env.DataDir, dir); !ok {
		t.Error("fingerprint not stored")
	}
	if markerCount(t, marker) != 1 {
		t.Error("checks did not run")
	}
}

func TestTrustWarnChanged(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "marker")
	dir := trustRepo(t, marker, "")
	h := trustHarness(t, dir, "warn")
	PrePush(context.Background(), h.env)
	setTrustCommand(t, dir, marker, " # v2")
	h2 := trustHarness(t, dir, "warn")
	h2.env.DataDir = h.env.DataDir
	if code := PrePush(context.Background(), h2.env); code != 0 {
		t.Fatalf("code %d\n%s", code, h2.stdout)
	}
	out := h2.stdout.String()
	if !strings.Contains(out, i18n.T("trust.changed")) || !strings.Contains(out, "- go: echo run>>") || !strings.Contains(out, "+ go: echo run>>") || !strings.Contains(out, "# v2") {
		t.Errorf("output:\n%s", out)
	}
	if e, _ := approved(t, h.env.DataDir, dir); !strings.Contains(e.Items[0].Command, "# v2") {
		t.Errorf("new fingerprint not stored: %+v", e)
	}
}

func TestTrustAskBlocks(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "marker")
	dir := trustRepo(t, marker, "")
	h := trustHarness(t, dir, "ask")
	if code := PrePush(context.Background(), h.env); code != 1 {
		t.Fatalf("code %d\n%s", code, h.stdout)
	}
	if markerCount(t, marker) != 0 {
		t.Error("a check ran")
	}
	out := strings.TrimSpace(h.stdout.String())
	if !strings.HasSuffix(out, i18n.T("trust.ask.fix")) || !strings.Contains(out, "hugin-ci trust") {
		t.Errorf("output:\n%s", out)
	}
	run := wantOneRun(t, h.env.DataDir, 1)
	if ev := eventStatuses(t, h.env.DataDir, run.ID); !slices.Contains(ev, "trust:failed") || slices.Contains(ev, "go:started") {
		t.Errorf("events %v", ev)
	}
	if _, ok := approved(t, h.env.DataDir, dir); ok {
		t.Error("ask mode approved by itself")
	}
}

func TestTrustAskApproved(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "marker")
	dir := trustRepo(t, marker, "")
	h := trustHarness(t, dir, "ask")
	if err := approveRepo(h.env, dir); err != nil {
		t.Fatal(err)
	}
	if code := PrePush(context.Background(), h.env); code != 0 {
		t.Fatalf("code %d\n%s", code, h.stdout)
	}
	if strings.Contains(h.stdout.String(), "hooks.trust") || markerCount(t, marker) != 1 {
		t.Errorf("output:\n%s", h.stdout)
	}
}

func TestTrustVerifyNeverBlocks(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "marker")
	dir := trustRepo(t, marker, "")
	h := trustHarness(t, dir, "ask")
	if code := Verify(context.Background(), h.env); code != 0 {
		t.Fatalf("code %d\n%s", code, h.stdout)
	}
	if !strings.Contains(h.stdout.String(), i18n.T("trust.new")) || markerCount(t, marker) != 1 {
		t.Errorf("output:\n%s", h.stdout)
	}
	if _, ok := approved(t, h.env.DataDir, dir); !ok {
		t.Error("verify did not approve")
	}
}

func TestTrustOff(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "marker")
	dir := trustRepo(t, marker, "")
	h := trustHarness(t, dir, "off")
	PrePush(context.Background(), h.env)
	if strings.Contains(h.stdout.String(), i18n.T("trust.new")) {
		t.Errorf("output:\n%s", h.stdout)
	}
	if _, err := os.Stat(filepath.Join(h.env.DataDir, "trust.json")); err == nil {
		t.Error("trust.json written")
	}
}

func TestTrustSkipApprovesNothing(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "marker")
	dir := trustRepo(t, marker, "")
	h := trustHarness(t, dir, "")
	h.skip = "1"
	PrePush(context.Background(), h.env)
	if _, err := os.Stat(filepath.Join(h.env.DataDir, "trust.json")); err == nil {
		t.Error("trust.json written")
	}
}

func TestPrePushNoPlanNoTrust(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"README": "x\n", ".hugin-ci.yml": "disable: [quality]\n"})
	h := trustHarness(t, dir, "ask")
	if code := PrePush(context.Background(), h.env); code != 0 || !strings.Contains(h.stdout.String(), i18n.T("hook.noplan")) {
		t.Fatalf("code %d\n%s", code, h.stdout)
	}
	if _, err := os.Stat(filepath.Join(h.env.DataDir, "trust.json")); err == nil {
		t.Error("trust.json written")
	}
}

func TestAskBlocksWithBrokenPackageJSON(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "marker")
	dir := trustRepo(t, marker, "")
	testutil.Commit(t, dir, map[string]string{"package.json": "{ not json"})
	h := trustHarness(t, dir, "ask")
	if code := PrePush(context.Background(), h.env); code != 1 {
		t.Fatalf("code %d\n%s%s", code, h.stdout, h.stderr)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("an unapproved command ran")
	}
}

func TestTrustListShortFingerprint(t *testing.T) {
	data := t.TempDir()
	if err := os.WriteFile(filepath.Join(data, "trust.json"), []byte(`{"version":1,"projects":[{"root":"/repo","fingerprint":"ab","items":[]}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, t.TempDir())
	h.env.DataDir = data
	if code := Trust(context.Background(), h.env, true, ""); code != 0 || !strings.Contains(h.stdout.String(), "ab  /repo") {
		t.Fatalf("code %d\n%s%s", code, h.stdout, h.stderr)
	}
}
