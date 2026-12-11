package cli

import (
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/testutil"
)

func trustCLIRepo(t *testing.T, cmd string) string {
	t.Helper()
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.26\n",
		".hugin-ci.yml": "commands:\n  go: ['" + cmd + "']\n",
	})
	return dir
}

func TestTrustCmdApprove(t *testing.T) {
	isolate(t)
	dir := trustCLIRepo(t, "go test ./...")
	chdir(t, dir)
	r := runCLI(t, "", "trust")
	if r.code != 0 || !strings.Contains(r.stdout, "+ go: go test ./...") || !strings.Contains(r.stdout, "Commands approved") {
		t.Fatalf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	if r := runCLI(t, "", "trust"); !strings.Contains(r.stdout, "already approved") {
		t.Fatalf("second run:\n%s", r.stdout)
	}
	testutil.Commit(t, dir, map[string]string{".hugin-ci.yml": "commands:\n  go: ['go test -race ./...']\n"})
	r = runCLI(t, "", "trust")
	if !strings.Contains(r.stdout, "- go: go test ./...") || !strings.Contains(r.stdout, "+ go: go test -race ./...") {
		t.Fatalf("diff:\n%s", r.stdout)
	}
}

func TestTrustCmdList(t *testing.T) {
	isolate(t)
	dir := trustCLIRepo(t, "make ci")
	chdir(t, dir)
	if r := runCLI(t, "", "trust", "--list"); r.code != 0 || !strings.Contains(r.stdout, "No approved project") {
		t.Fatalf("empty list:\n%s", r.stdout)
	}
	runCLI(t, "", "trust")
	r := runCLI(t, "", "trust", "--list")
	if r.code != 0 || !strings.Contains(r.stdout, "hugin") && !strings.Contains(r.stdout, "/") {
		t.Fatalf("list:\n%s", r.stdout)
	}
}

func TestTrustCmdForget(t *testing.T) {
	isolate(t)
	dir := trustCLIRepo(t, "make ci")
	chdir(t, dir)
	runCLI(t, "", "trust")
	if r := runCLI(t, "", "trust", "--forget", dir); r.code != 0 {
		t.Fatalf("forget exit %d: %s", r.code, r.stderr)
	}
	if r := runCLI(t, "", "trust", "--list"); !strings.Contains(r.stdout, "No approved project") {
		t.Fatalf("list after forget:\n%s", r.stdout)
	}
}

func TestTrustCmdNotARepo(t *testing.T) {
	isolate(t)
	chdir(t, t.TempDir())
	if r := runCLI(t, "", "trust"); r.code != 2 {
		t.Fatalf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}
