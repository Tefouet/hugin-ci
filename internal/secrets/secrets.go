// Package secrets scans the staged content of a repository for secrets with
// the Gitleaks library.
package secrets

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/rs/zerolog"
	"github.com/spf13/viper"
	"github.com/zricethezav/gitleaks/v8/config"
	"github.com/zricethezav/gitleaks/v8/detect"
	"github.com/zricethezav/gitleaks/v8/logging"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
)

const (
	configFile = ".gitleaks.toml"
	ignoreFile = ".gitleaksignore"
	maxRedact  = 200
)

// Finding is a secret found on a line added by the staged change.
type Finding struct {
	File     string
	Line     int // 1-based
	RuleID   string
	Redacted string // the line with the secret replaced by REDACTED
}

// loadMu serialises detector construction: Gitleaks loads configurations
// through the global viper instance.
var loadMu sync.Mutex

func init() {
	// Gitleaks logs through a package-level logger; hooks must stay quiet.
	logging.Logger = zerolog.Nop()
}

// ScanStaged scans the staged files of r and returns the findings located on
// added or changed lines only.
func ScanStaged(ctx context.Context, r gitx.Repo) ([]Finding, error) {
	files, err := r.Staged(ctx)
	if err != nil {
		return nil, err
	}
	detector, err := newDetector(r.Root)
	if err != nil {
		return nil, err
	}
	type kept struct {
		finding Finding
		line    string
	}
	var keep []kept
	// Every secret seen on a given file line, so one finding never shows
	// another secret of the same line in clear text.
	targets := map[lineKey][]string{}
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// StartLine 1 makes the reported lines 1-based, like git diff and the
		// fingerprints of .gitleaksignore.
		found := detector.DetectContext(ctx, detect.Fragment{Raw: string(f.Content), FilePath: f.Path, StartLine: 1})
		for _, g := range found {
			if !addedIn(f.AddedLines, g.StartLine, g.EndLine) {
				continue
			}
			// AddFinding applies .gitleaksignore; an ignored finding is not kept.
			before := len(detector.Findings())
			detector.AddFinding(g)
			if len(detector.Findings()) == before {
				continue
			}
			key := lineKey{f.Path, g.StartLine}
			t := g.Secret
			if t == "" {
				t = g.Match
			}
			targets[key] = append(targets[key], t)
			keep = append(keep, kept{Finding{File: f.Path, Line: g.StartLine, RuleID: g.RuleID}, g.Line})
		}
	}
	out := make([]Finding, 0, len(keep))
	for _, k := range keep {
		k.finding.Redacted = redact(k.line, targets[lineKey{k.finding.File, k.finding.Line}])
		out = append(out, k.finding)
	}
	return out, nil
}

type lineKey struct {
	file string
	line int
}

func addedIn(added []int, start, end int) bool {
	for l := start; l <= end; l++ {
		if slices.Contains(added, l) {
			return true
		}
	}
	return false
}

// NewDetector returns a Gitleaks detector for the repository at root, with
// its .gitleaks.toml (or the default rules) and its .gitleaksignore, as the
// pre-commit check uses them.
func NewDetector(root string) (*detect.Detector, error) { return newDetector(root) }

// Redact replaces every target in line with REDACTED, as the pre-commit check
// does, and truncates the result to 200 runes.
func Redact(line string, targets []string) string { return redact(line, targets) }

func newDetector(root string) (*detect.Detector, error) {
	loadMu.Lock()
	defer loadMu.Unlock()

	var d *detect.Detector
	cfgPath := filepath.Join(root, configFile)
	if _, err := os.Stat(cfgPath); err == nil {
		cfg, err := loadConfig(cfgPath)
		if err != nil {
			return nil, fmt.Errorf("%s", i18n.T("secrets.err.config", cfgPath, err))
		}
		d = detect.NewDetector(cfg)
	} else if errors.Is(err, os.ErrNotExist) {
		d, err = detect.NewDetectorDefaultConfig()
		if err != nil {
			return nil, fmt.Errorf("%s", i18n.T("secrets.err.default", err))
		}
	} else {
		return nil, fmt.Errorf("%s", i18n.T("secrets.err.config", cfgPath, err))
	}

	ignorePath := filepath.Join(root, ignoreFile)
	if _, err := os.Stat(ignorePath); err == nil {
		if err := d.AddGitleaksIgnore(ignorePath); err != nil {
			return nil, fmt.Errorf("%s", i18n.T("secrets.err.ignore", ignorePath, err))
		}
	}
	return d, nil
}

// loadConfig reads a Gitleaks TOML file the way the gitleaks command does.
func loadConfig(path string) (config.Config, error) {
	viper.Reset()
	defer viper.Reset()
	viper.SetConfigType("toml")
	viper.SetConfigFile(path)
	if err := viper.ReadInConfig(); err != nil {
		return config.Config{}, err
	}
	var vc config.ViperConfig
	if err := viper.Unmarshal(&vc); err != nil {
		return config.Config{}, err
	}
	return vc.Translate()
}

// redact replaces every occurrence of each target in line with REDACTED,
// longest first, and truncates the result to 200 runes.
func redact(line string, targets []string) string {
	line = strings.TrimRight(line, "\r")
	sorted := slices.Clone(targets)
	slices.SortFunc(sorted, func(a, b string) int { return len(b) - len(a) })
	for _, t := range sorted {
		if t != "" {
			line = strings.ReplaceAll(line, t, "REDACTED")
		}
	}
	if r := []rune(line); len(r) > maxRedact {
		line = string(r[:maxRedact])
	}
	return line
}
