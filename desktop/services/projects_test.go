package services

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

func tempRepo(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(testutil.NewRepo(t))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestAddCanonicalDedup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink permissions vary on Windows")
	}
	root := tempRepo(t)
	sub := filepath.Join(root, "sub")
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(sub, link); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "desktop.json")
	if err := os.WriteFile(path, []byte(`{"projects":[],"cli":"/opt/hugin-ci"}`), 0600); err != nil {
		t.Fatal(err)
	}
	p := NewProjects(dir)
	for _, entry := range []string{root, sub, link} {
		got, err := p.Add(entry)
		if err != nil || got != root {
			t.Fatalf("Add(%q) = %q, %v", entry, got, err)
		}
	}
	p = NewProjects(dir)
	if got, err := p.List(); !reflect.DeepEqual(got, []string{root}) || err != nil {
		t.Fatalf("list = %q, %v", got, err)
	}
	if err := p.Remove(root); err != nil {
		t.Fatal(err)
	}
	if got, err := p.List(); len(got) != 0 || err != nil || p.CLI() != "/opt/hugin-ci" {
		t.Fatalf("after removal: %q, %v, CLI %q", got, err, p.CLI())
	}
}

func TestUnreadableSettingsKept(t *testing.T) {
	root := tempRepo(t)
	for _, contents := range []string{"{", "null", `{"projects":"oops"}`} {
		dir := t.TempDir()
		path := filepath.Join(dir, "desktop.json")
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		p := NewProjects(dir)
		list, listErr := p.List()
		_, addErr := p.Add(root)
		if len(list) != 0 || listErr == nil || addErr == nil || p.Remove(root) == nil {
			t.Fatalf("accepted invalid settings %q", contents)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != contents {
			t.Fatalf("changed settings: %q, %v", got, err)
		}
	}
}

func TestUnreadableSettingsLinkKept(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink permissions vary on Windows")
	}
	root := tempRepo(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "desktop.json")
	if err := os.Symlink("missing", path); err != nil {
		t.Fatal(err)
	}
	p := NewProjects(dir)
	_, err := p.Add(root)
	if err == nil || p.Remove(root) == nil {
		t.Fatal("accepted unreadable settings")
	}
	if got, err := os.Readlink(path); err != nil || got != "missing" {
		t.Fatalf("link changed: %q, %v", got, err)
	}
}

func TestMissingSettingsAndNonRepo(t *testing.T) {
	root := tempRepo(t)
	dir := filepath.Join(t.TempDir(), "data")
	p := NewProjects(dir)
	if list, err := p.List(); len(list) != 0 || err != nil {
		t.Fatalf("missing settings: %v, %v", list, err)
	}
	if _, err := p.Add(t.TempDir()); err == nil || err.Error() != i18n.T("app.err.notrepo") {
		t.Fatalf("non-repo: %v", err)
	}
	if _, err := p.Add(root); err != nil {
		t.Fatal(err)
	}
	if list, err := NewProjects(dir).List(); !reflect.DeepEqual(list, []string{root}) || err != nil {
		t.Fatalf("saved settings: %v, %v", list, err)
	}
}

func TestLastProjectSurvivesReopenAndClearsOnRemoval(t *testing.T) {
	dir, root := t.TempDir(), tempRepo(t)
	path := filepath.Join(dir, "desktop.json")
	if err := os.WriteFile(path, []byte(`{"projects":[],"cli":"/opt/hugin-ci"}`), 0600); err != nil {
		t.Fatal(err)
	}
	p := NewProjects(dir)
	if p.LastProject() != "" {
		t.Fatal("old settings should have no selection")
	}
	if _, err := p.Add(root); err != nil {
		t.Fatal(err)
	}
	if err := p.SetLastProject(root); err != nil {
		t.Fatal(err)
	}
	p = NewProjects(dir)
	if p.LastProject() != root || p.CLI() != "/opt/hugin-ci" {
		t.Fatal("selection or CLI override lost")
	}
	if err := p.Remove(root); err != nil || NewProjects(dir).LastProject() != "" {
		t.Fatalf("selection after removal: %q, %v", p.LastProject(), err)
	}
}
