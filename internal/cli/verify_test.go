package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

func TestVerifyRejectsOtherSource(t *testing.T) {
	isolate(t)
	for _, lang := range []string{"en", "fr"} {
		t.Setenv("LC_ALL", lang)
		for _, source := range []string{"manual", ""} {
			r := runCLI(t, "", "verify", "--source="+source)
			if r.code != 2 || !strings.Contains(r.stderr, "--source") || !strings.Contains(r.stderr, "app") {
				t.Fatalf("%s, %q: exit %d, stderr %q", lang, source, r.code, r.stderr)
			}
		}
	}
}

func TestVerifyHiddenFlags(t *testing.T) {
	dir := testutil.NewRepo(t)
	dataDir, _ := isolate(t)
	chdir(t, dir)
	t.Setenv("HUGIN_CI_SKIP", "1")
	help := runCLI(t, "", "verify", "--help")
	if help.code != 0 || strings.Contains(help.stdout, "--source") || strings.Contains(help.stdout, "--id-file") {
		t.Fatalf("help: %+v", help)
	}
	path := filepath.Join(t.TempDir(), "id")
	if r := runCLI(t, "", "verify", "--source", "app", "--id-file", path); r.code != 0 {
		t.Fatalf("verify: %+v", r)
	}
	id, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s, err := record.OpenReadOnly(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	rows, err := s.List(1)
	if err != nil || len(rows) != 1 || rows[0].Source != "app" || string(id) != rows[0].ID+"\n" {
		t.Fatalf("id %q, rows %+v, err %v", id, rows, err)
	}
}
