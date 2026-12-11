package services

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

type Settings struct {
	Projects []string `json:"projects"`
	CLI      string   `json:"cli,omitempty"`
	Last     string   `json:"last,omitempty"`
	// Prefs holds the window's display choices, such as language and theme.
	Prefs map[string]string `json:"prefs,omitempty"`
	// Runners holds, per project root, where its workflows run: only "host"
	// is stored; no entry means Docker.
	Runners map[string]string `json:"runners,omitempty"`
	// Profiles holds, per project root, the scan profile the window runs;
	// no entry keeps the project's scan.profile.
	Profiles map[string]string `json:"profiles,omitempty"`
	// Security holds, per project root, whether the window's scans include
	// the security part; only true is stored.
	Security map[string]bool `json:"security,omitempty"`
	// Offline holds, per project root, whether the window's workflow runs
	// cut the jobs' network (hugin-ci act --offline); only true is stored.
	Offline map[string]bool `json:"offline,omitempty"`
}

// ScanProfiles are the profiles a scan accepts; "" keeps scan.profile.
var ScanProfiles = []string{"", "quick", "full", "release"}

// RunnerHost runs a project's workflows on this machine, without Docker.
const RunnerHost = "host"

// prefChoices lists the accepted values of each preference; "" restores the default.
var prefChoices = map[string][]string{
	"lang":          {"", "en", "fr"},
	"theme":         {"", "light", "dark"},
	"projects.sort": {"", "name", "recent", "state"},
}

type Projects struct {
	path string
	mu   sync.Mutex
}

func NewProjects(dataDir string) *Projects {
	return &Projects{path: filepath.Join(dataDir, "desktop.json")}
}

func (p *Projects) read() (Settings, error) {
	s := &Settings{Projects: []string{}}
	data, err := os.ReadFile(p.path)
	if errors.Is(err, os.ErrNotExist) {
		// A dangling symlink is an unreadable settings file, too.
		if _, statErr := os.Lstat(p.path); errors.Is(statErr, os.ErrNotExist) {
			return *s, nil
		}
	}
	if err != nil || json.Unmarshal(data, &s) != nil || s == nil || s.Projects == nil {
		return Settings{}, errors.New(i18n.T("app.err.settings"))
	}
	for _, root := range s.Projects {
		if !filepath.IsAbs(root) {
			return Settings{}, errors.New(i18n.T("app.err.settings"))
		}
	}
	return *s, nil
}

func (p *Projects) List() ([]string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, err := p.read()
	if err != nil {
		return []string{}, err
	}
	return s.Projects, nil
}

func (p *Projects) CLI() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, _ := p.read()
	return s.CLI
}

func (p *Projects) LastProject() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, _ := p.read()
	return s.Last
}

func (p *Projects) SetLastProject(root string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, err := p.read()
	if err != nil {
		return err
	}
	if !slices.Contains(s.Projects, root) {
		return errors.New(i18n.T("app.err.unknownproject"))
	}
	if s.Last == root {
		return nil
	}
	s.Last = root
	return p.save(s)
}

// Prefs returns a copy of the saved display preferences.
func (p *Projects) Prefs() map[string]string {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, _ := p.read()
	prefs := make(map[string]string, len(s.Prefs))
	for key, value := range s.Prefs {
		if slices.Contains(prefChoices[key], value) {
			prefs[key] = value
		}
	}
	return prefs
}

// SetPref saves one display preference. An empty value removes it.
func (p *Projects) SetPref(key, value string) error {
	choices, known := prefChoices[key]
	if !known || !slices.Contains(choices, value) {
		return errors.New(i18n.T("app.err.pref"))
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	s, err := p.read()
	if err != nil {
		return err
	}
	if s.Prefs[key] == value {
		return nil
	}
	if s.Prefs == nil {
		s.Prefs = map[string]string{}
	}
	if value == "" {
		delete(s.Prefs, key)
	} else {
		s.Prefs[key] = value
	}
	return p.save(s)
}

func (p *Projects) Add(dir string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, err := p.read()
	if err != nil {
		return "", err
	}
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel").Output()
	if err != nil || dir == "" {
		return "", errors.New(i18n.T("app.err.notrepo"))
	}
	path := strings.TrimSuffix(strings.TrimSuffix(string(out), "\n"), "\r")
	root, err := filepath.EvalSymlinks(filepath.FromSlash(path))
	if err != nil {
		return "", errors.New(i18n.T("app.err.notrepo"))
	}
	if !slices.Contains(s.Projects, root) {
		s.Projects = append(s.Projects, root)
		if err := p.save(s); err != nil {
			return "", err
		}
	}
	return root, nil
}

func (p *Projects) Remove(root string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, err := p.read()
	if err != nil {
		return err
	}
	i := slices.Index(s.Projects, root)
	if i < 0 {
		return nil
	}
	s.Projects = slices.Delete(s.Projects, i, i+1)
	if s.Last == root {
		s.Last = ""
	}
	delete(s.Runners, root)
	delete(s.Profiles, root)
	delete(s.Security, root)
	delete(s.Offline, root)
	return p.save(s)
}

// ScanProfile returns the scan profile chosen for a project, "" for none.
func (p *Projects) ScanProfile(root string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, _ := p.read()
	return s.Profiles[root]
}

// SetScanProfile chooses the scan profile of a known project; "" forgets it.
func (p *Projects) SetScanProfile(root, profile string) error {
	if !slices.Contains(ScanProfiles, profile) {
		return errors.New(i18n.T("app.err.profile"))
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	s, err := p.read()
	if err != nil {
		return err
	}
	if !slices.Contains(s.Projects, root) {
		return errors.New(i18n.T("app.err.unknownproject"))
	}
	if s.Profiles[root] == profile {
		return nil
	}
	if profile == "" {
		delete(s.Profiles, root)
	} else {
		if s.Profiles == nil {
			s.Profiles = map[string]string{}
		}
		s.Profiles[root] = profile
	}
	return p.save(s)
}

// ScanSecurity tells whether the window's scans of a project include the
// security part.
func (p *Projects) ScanSecurity(root string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, _ := p.read()
	return s.Security[root]
}

// SetScanSecurity turns the security part of a known project's scans on or off.
func (p *Projects) SetScanSecurity(root string, on bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, err := p.read()
	if err != nil {
		return err
	}
	if !slices.Contains(s.Projects, root) {
		return errors.New(i18n.T("app.err.unknownproject"))
	}
	if s.Security[root] == on {
		return nil
	}
	if on {
		if s.Security == nil {
			s.Security = map[string]bool{}
		}
		s.Security[root] = true
	} else {
		delete(s.Security, root)
	}
	return p.save(s)
}

// ActOffline tells whether the window's workflow runs of a project cut the
// jobs' network.
func (p *Projects) ActOffline(root string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, _ := p.read()
	return s.Offline[root]
}

// SetActOffline turns the network cut-off of a known project's workflow runs
// on or off.
func (p *Projects) SetActOffline(root string, on bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, err := p.read()
	if err != nil {
		return err
	}
	if !slices.Contains(s.Projects, root) {
		return errors.New(i18n.T("app.err.unknownproject"))
	}
	if s.Offline[root] == on {
		return nil
	}
	if on {
		if s.Offline == nil {
			s.Offline = map[string]bool{}
		}
		s.Offline[root] = true
	} else {
		delete(s.Offline, root)
	}
	return p.save(s)
}

// Runner returns where a project's workflows run: "docker" or "host".
func (p *Projects) Runner(root string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, _ := p.read()
	if s.Runners[root] == RunnerHost {
		return RunnerHost
	}
	return "docker"
}

// SetRunner chooses where a known project's workflows run.
func (p *Projects) SetRunner(root, runner string) error {
	if runner != "docker" && runner != RunnerHost {
		return errors.New(i18n.T("app.err.runner"))
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	s, err := p.read()
	if err != nil {
		return err
	}
	if !slices.Contains(s.Projects, root) {
		return errors.New(i18n.T("app.err.unknownproject"))
	}
	if (s.Runners[root] == RunnerHost) == (runner == RunnerHost) {
		return nil
	}
	if runner == RunnerHost {
		if s.Runners == nil {
			s.Runners = map[string]string{}
		}
		s.Runners[root] = RunnerHost
	} else {
		delete(s.Runners, root)
	}
	return p.save(s)
}

func (p *Projects) save(s Settings) error {
	dir := filepath.Dir(p.path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return errors.New(i18n.T("app.err.savesettings", err))
	}
	f, err := os.CreateTemp(dir, ".desktop-*.json")
	if err != nil {
		return errors.New(i18n.T("app.err.savesettings", err))
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(s)
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(f.Name(), p.path)
	}
	if err != nil {
		return errors.New(i18n.T("app.err.savesettings", err))
	}
	return nil
}
