package services

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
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

func TestRunnerPerProject(t *testing.T) {
	i18n.Init("en")
	p := NewProjects(t.TempDir())
	root, err := p.Add(tempRepo(t))
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Runner(root); got != "docker" {
		t.Fatalf("default runner %q", got)
	}
	if err := p.SetRunner(root, RunnerHost); err != nil || p.Runner(root) != RunnerHost {
		t.Fatalf("host: %v, %q", err, p.Runner(root))
	}
	if p.SetRunner(root, "vm") == nil || p.SetRunner("/not/added", RunnerHost) == nil {
		t.Fatal("accepted an unknown runner or project")
	}
	if err := p.SetRunner(root, "docker"); err != nil || p.Runner(root) != "docker" {
		t.Fatalf("back to docker: %v", err)
	}
	if err := p.SetRunner(root, RunnerHost); err != nil {
		t.Fatal(err)
	}
	if err := p.Remove(root); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Add(root); err != nil || p.Runner(root) != "docker" {
		t.Fatalf("a removed project kept its runner: %v", err)
	}
}

func TestScanProfilePerProject(t *testing.T) {
	i18n.Init("en")
	p := NewProjects(t.TempDir())
	root, err := p.Add(tempRepo(t))
	if err != nil {
		t.Fatal(err)
	}
	if got := p.ScanProfile(root); got != "" {
		t.Fatalf("default profile %q", got)
	}
	if err := p.SetScanProfile(root, "full"); err != nil || p.ScanProfile(root) != "full" {
		t.Fatalf("full: %v, %q", err, p.ScanProfile(root))
	}
	if p.SetScanProfile(root, "deep") == nil || p.SetScanProfile("/not/added", "full") == nil {
		t.Fatal("accepted an unknown profile or project")
	}
	if err := p.SetScanProfile(root, ""); err != nil || p.ScanProfile(root) != "" {
		t.Fatalf("back to the default: %v", err)
	}
	if err := p.SetScanProfile(root, "release"); err != nil {
		t.Fatal(err)
	}
	if err := p.Remove(root); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Add(root); err != nil || p.ScanProfile(root) != "" {
		t.Fatalf("a removed project kept its profile: %v", err)
	}
}

func TestScanSecurityPerProject(t *testing.T) {
	i18n.Init("en")
	dir := t.TempDir()
	p := NewProjects(dir)
	root, err := p.Add(tempRepo(t))
	if err != nil {
		t.Fatal(err)
	}
	if p.ScanSecurity(root) {
		t.Fatal("security on by default")
	}
	if err := p.SetScanSecurity(root, true); err != nil || !p.ScanSecurity(root) {
		t.Fatalf("on: %v", err)
	}
	if !NewProjects(dir).ScanSecurity(root) {
		t.Fatal("the switch was not saved")
	}
	if p.SetScanSecurity("/not/added", true) == nil {
		t.Fatal("accepted an unknown project")
	}
	if err := p.SetScanSecurity(root, false); err != nil || p.ScanSecurity(root) {
		t.Fatalf("off: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "desktop.json")); err != nil || strings.Contains(string(b), `"security"`) {
		t.Fatalf("off is not stored: %s, %v", b, err)
	}
	if err := p.SetScanSecurity(root, true); err != nil {
		t.Fatal(err)
	}
	if err := p.Remove(root); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Add(root); err != nil || p.ScanSecurity(root) {
		t.Fatalf("a removed project kept its switch: %v", err)
	}
}

func TestPrefsRoundTripAndValidation(t *testing.T) {
	i18n.Init("en")
	dir := t.TempDir()
	p := NewProjects(dir)
	if err := p.SetPref("theme", "dark"); err != nil {
		t.Fatal(err)
	}
	if err := p.SetPref("lang", "fr"); err != nil {
		t.Fatal(err)
	}
	if got := p.Prefs(); !reflect.DeepEqual(got, map[string]string{"theme": "dark", "lang": "fr"}) {
		t.Fatalf("prefs = %v", got)
	}
	if err := p.SetPref("theme", ""); err != nil {
		t.Fatal(err)
	}
	if got := p.Prefs(); !reflect.DeepEqual(got, map[string]string{"lang": "fr"}) {
		t.Fatalf("after reset = %v", got)
	}
	for _, bad := range [][2]string{{"theme", "sepia"}, {"unknown", "x"}, {"lang", "de"}} {
		if err := p.SetPref(bad[0], bad[1]); err == nil {
			t.Errorf("SetPref(%q, %q) accepted", bad[0], bad[1])
		}
	}
	// Other settings survive a preference change.
	if _, err := p.Add(tempRepo(t)); err != nil {
		t.Fatal(err)
	}
	if err := p.SetPref("projects.sort", "recent"); err != nil {
		t.Fatal(err)
	}
	if list, _ := p.List(); len(list) != 1 {
		t.Fatalf("projects lost: %v", list)
	}
}

func TestPrefsDropUnknownSavedValues(t *testing.T) {
	dir := t.TempDir()
	data := `{"projects":[],"prefs":{"theme":"sepia","lang":"fr","other":"x"}}`
	if err := os.WriteFile(filepath.Join(dir, "desktop.json"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	if got := NewProjects(dir).Prefs(); !reflect.DeepEqual(got, map[string]string{"lang": "fr"}) {
		t.Fatalf("prefs = %v", got)
	}
}

func TestActOfflinePerProject(t *testing.T) {
	i18n.Init("en")
	dir := t.TempDir()
	p := NewProjects(dir)
	root, err := p.Add(tempRepo(t))
	if err != nil {
		t.Fatal(err)
	}
	if p.ActOffline(root) {
		t.Fatal("offline by default")
	}
	if err := p.SetActOffline(root, true); err != nil || !NewProjects(dir).ActOffline(root) {
		t.Fatalf("on: %v", err)
	}
	if p.SetActOffline("/not/added", true) == nil {
		t.Fatal("accepted an unknown project")
	}
	if err := p.Remove(root); err != nil {
		t.Fatal(err)
	}
	if root2, _ := p.Add(root); p.ActOffline(root2) {
		t.Fatal("the switch outlived the project")
	}
}
