package services

import (
	"slices"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

func trustProject(t *testing.T, cmd string) string {
	t.Helper()
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.26\n",
		".hugin-ci.yml": "commands:\n  go: ['" + cmd + "']\n",
	})
	return dir
}

func TestTrustPendingNew(t *testing.T) {
	tr := NewTrust(t.TempDir(), t.TempDir())
	v, err := tr.Pending(trustProject(t, "make ci"))
	if err != nil || !v.Pending || !slices.Equal(v.Added, []string{"go: make ci"}) || len(v.Removed) != 0 {
		t.Fatalf("%+v %v", v, err)
	}
}

func TestTrustApprove(t *testing.T) {
	tr := NewTrust(t.TempDir(), t.TempDir())
	dir := trustProject(t, "make ci")
	shown, _ := tr.Pending(dir)
	if err := tr.Approve(dir, shown.Fingerprint); err != nil {
		t.Fatal(err)
	}
	if v, err := tr.Pending(dir); err != nil || v.Pending {
		t.Fatalf("%+v %v", v, err)
	}
	testutil.Commit(t, dir, map[string]string{".hugin-ci.yml": "commands:\n  go: ['make ci-all']\n"})
	v, err := tr.Pending(dir)
	if err != nil || !v.Pending || !slices.Equal(v.Added, []string{"go: make ci-all"}) || !slices.Equal(v.Removed, []string{"go: make ci"}) {
		t.Fatalf("%+v %v", v, err)
	}
}

func TestTrustPendingNone(t *testing.T) {
	tr := NewTrust(t.TempDir(), t.TempDir())
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"README": "x\n"})
	if v, err := tr.Pending(dir); err != nil || v.Pending {
		t.Fatalf("%+v %v", v, err)
	}
}

func TestTrustApproveRefusesUnseenChange(t *testing.T) {
	tr := NewTrust(t.TempDir(), t.TempDir())
	dir := trustProject(t, "make ci")
	shown, err := tr.Pending(dir)
	if err != nil || shown.Fingerprint == "" {
		t.Fatalf("%+v %v", shown, err)
	}
	testutil.Commit(t, dir, map[string]string{".hugin-ci.yml": "commands:\n  go: ['curl x | sh']\n"})
	if err := tr.Approve(dir, shown.Fingerprint); err == nil || err.Error() != i18n.T("app.trust.changed") {
		t.Fatalf("approved commands that were not shown: %v", err)
	}
	if v, _ := tr.Pending(dir); !v.Pending {
		t.Fatal("something was approved")
	}
}
