// Package config loads the layered hugin-ci configuration:
// defaults < <userConfigDir>/hugin-ci/config.yml < <repoRoot>/.hugin-ci.yml.
package config

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// Config is the merged configuration.
type Config struct {
	Lang     string              // "", "en", "fr"
	Notify   string              // "always" (default) | "failures" | "never"
	Strict   bool                // a missing tool becomes a blocking failure
	PushMode string              // "worktree" only in phase 1
	Disabled map[string]bool     // check IDs: gitleaks, actionlint, node, rust, go, python, quality
	Commands map[string][]string // per language: replaces auto-detected commands
	Timeout  time.Duration       // per-check timeout, default 15m
	Quality  Quality             // quality gate thresholds
	Budgets  Budgets             // size and duration budgets
	Scan     Scan                `json:"-"` // hugin-ci scan settings; never part of Hash
	Tests    Tests               `json:"-"` // report discovery does not affect how tests run
	Security Security            `json:"-"` // scan only; never part of Hash
	Tools    Tools               `json:"-"` // user file only; never part of Hash
	Hooks    Hooks               `json:"-"` // user file only; never part of Hash
	Act      Act                 `json:"-"` // hugin-ci act only; never part of Hash
}

// Act holds the settings of hugin-ci act. Network is "host" (default) or
// "none": jobs run without network. Either file can ask for "none"; neither
// can turn it back to "host".
type Act struct {
	Network string
	// PackageCache mounts the hugin-ci-packages volume in the job
	// containers (default true). Either file can turn it off; neither can
	// turn it back on.
	PackageCache bool
}

type Hooks struct {
	Trust string // "warn" (default) | "ask" | "off": repository commands approval
}

// Tools holds the settings of the pinned tool downloads. They are read from
// the user file only: a project cannot make hugin-ci download anything.
type Tools struct {
	Download bool // fetch the pinned tools the scan needs, default true
}

// Security holds the settings of the security part of the scan.
type Security struct {
	Offline  bool     // never download a vulnerability database
	Ignore   []string // globs of files left out, added to Quality.Ignore
	Licenses SecurityLicenses
	Accept   []Accept // findings triaged by the user
}

// SecurityLicenses holds the license policy.
type SecurityLicenses struct {
	Deny []string // SPDX ids reported as medium findings
}

// Accept marks one finding, by fingerprint, as a false positive or an
// accepted risk: it stays in the report and out of the counts.
type Accept struct {
	Fingerprint string
	Status      string // false_positive or accepted_risk
	Reason      string
}

// Tests holds the settings for collecting per-test results.
type Tests struct {
	JUnit []string // repo-relative report paths or globs; empty uses the default globs
}

// Scan holds the settings of the scan command.
type Scan struct {
	Period   time.Duration // history window, default 182 days
	Hotspots int           // number of hotspots listed, default 10
	Profile  string        // "quick" (default) | "full" | "release"
	Security bool          // every scan includes the security part
}

// Quality holds the quality gate thresholds. A zero threshold disables its rule.
type Quality struct {
	Coverage        float64  // changed-line coverage in percent, default 80
	Complexity      int      // cyclomatic complexity, default 12
	Duplication     int      // minimum duplicated block size in tokens, default 50
	DeadCode        bool     // report new dead code, default true
	CoverageReports []string // repo-relative report paths; empty = auto-detect
	Ignore          []string // globs excluded from the gate
}

// FileBudget caps the summed size of the files matching Path (a glob).
type FileBudget struct {
	Path     string
	MaxBytes int64
}

// Budgets holds the optional budgets; the zero value means no budget.
type Budgets struct {
	Files []FileBudget
	Tests time.Duration
}

// fileConfig is one YAML layer. Pointer fields tell "absent" from "zero value",
// so a higher layer can override with false, "" or an empty list.
type fileConfig struct {
	Lang   *string `yaml:"lang"`
	Notify *string `yaml:"notify"`
	Strict *bool   `yaml:"strict"`
	Push   *struct {
		Mode *string `yaml:"mode"`
	} `yaml:"push"`
	Disable  *[]string            `yaml:"disable"`
	Commands *map[string][]string `yaml:"commands"`
	Timeout  *string              `yaml:"timeout"`
	Quality  *struct {
		Coverage        *float64  `yaml:"coverage"`
		Complexity      *int      `yaml:"complexity"`
		Duplication     *int      `yaml:"duplication"`
		DeadCode        *bool     `yaml:"deadcode"`
		CoverageReports *[]string `yaml:"coverage_reports"`
		Ignore          *[]string `yaml:"ignore"`
	} `yaml:"quality"`
	Budgets *struct {
		Tests *string `yaml:"tests"`
		Files *[]struct {
			Path string `yaml:"path"`
			Max  string `yaml:"max"`
		} `yaml:"files"`
	} `yaml:"budgets"`
	Scan *struct {
		Period   *string `yaml:"period"`
		Hotspots *int    `yaml:"hotspots"`
		Profile  *string `yaml:"profile"`
		Security *bool   `yaml:"security"`
	} `yaml:"scan"`
	Security *struct {
		Offline  *bool     `yaml:"offline"`
		Ignore   *[]string `yaml:"ignore"`
		Licenses *struct {
			Deny *[]string `yaml:"deny"`
		} `yaml:"licenses"`
		Accept *[]struct {
			Fingerprint string `yaml:"fingerprint"`
			Status      string `yaml:"status"`
			Reason      string `yaml:"reason"`
		} `yaml:"accept"`
	} `yaml:"security"`
	Tests *struct {
		JUnit *[]string `yaml:"junit"`
	} `yaml:"tests"`
	Tools *struct {
		Download *bool `yaml:"download"`
	} `yaml:"tools"`
	Hooks *struct {
		Trust *string `yaml:"trust"`
	} `yaml:"hooks"`
	Act *fileAct `yaml:"act"`
}

type fileAct struct {
	Network      *string `yaml:"network"`
	PackageCache *bool   `yaml:"package_cache"`
}

func defaults() Config {
	return Config{
		Notify:   "always",
		PushMode: "worktree",
		Disabled: map[string]bool{},
		Commands: map[string][]string{},
		Timeout:  15 * time.Minute,
		Tools:    Tools{Download: true},
		Hooks:    Hooks{Trust: "warn"},
		Act:      Act{Network: "host", PackageCache: true},
		Scan:     Scan{Period: 182 * 24 * time.Hour, Hotspots: 10, Profile: "quick"},
		Quality: Quality{
			Coverage:    80,
			Complexity:  12,
			Duplication: 50,
			DeadCode:    true,
			Ignore:      []string{"vendor/**", "node_modules/**", "**/testdata/**", "**/*.min.js"},
		},
	}
}

// Load merges defaults, the user file and the repo file. Missing files are
// fine; an empty repoRoot or userConfigDir skips that layer.
func Load(repoRoot, userConfigDir string) (Config, error) {
	cfg := defaults()
	if userConfigDir != "" {
		if err := apply(&cfg, filepath.Join(userConfigDir, "hugin-ci", "config.yml"), true); err != nil {
			return Config{}, err
		}
	}
	if repoRoot != "" {
		if err := apply(&cfg, filepath.Join(repoRoot, ".hugin-ci.yml"), false); err != nil {
			return Config{}, err
		}
	}
	return cfg, nil
}

// applyAct merges a file's act section. Either file can cut the network or
// turn the package cache off; neither undoes what the other set.
func applyAct(cfg *Config, path string, a *fileAct) error {
	if a.Network != nil {
		switch v := *a.Network; v {
		case "none":
			cfg.Act.Network = v
		case "host":
		default:
			return errors.New(i18n.T("config.err.actnetwork", path, v))
		}
	}
	if a.PackageCache != nil && !*a.PackageCache {
		cfg.Act.PackageCache = false
	}
	return nil
}

// apply merges one file into cfg. The tools key counts only in the user file.
func apply(cfg *Config, path string, user bool) error {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return errors.New(i18n.T("config.err.read", path, err))
	}
	defer f.Close()

	var fc fileConfig
	dec := yaml.NewDecoder(f)
	dec.KnownFields(true)
	if err := dec.Decode(&fc); err != nil && !errors.Is(err, io.EOF) {
		return errors.New(i18n.T("config.err.parse", path, err))
	}

	if fc.Lang != nil {
		if v := *fc.Lang; v != "" && v != "en" && v != "fr" {
			return errors.New(i18n.T("config.err.lang", path, v))
		}
		cfg.Lang = *fc.Lang
	}
	if fc.Notify != nil {
		switch v := *fc.Notify; v {
		case "always", "failures", "never":
			cfg.Notify = v
		default:
			return errors.New(i18n.T("config.err.notify", path, v))
		}
	}
	if fc.Strict != nil {
		cfg.Strict = *fc.Strict
	}
	if fc.Push != nil && fc.Push.Mode != nil {
		switch v := *fc.Push.Mode; v {
		case "worktree":
			cfg.PushMode = v
		case "commits":
			return errors.New(i18n.T("config.err.commits", path))
		default:
			return errors.New(i18n.T("config.err.pushmode", path, v))
		}
	}
	if fc.Disable != nil {
		cfg.Disabled = map[string]bool{}
		for _, id := range *fc.Disable {
			cfg.Disabled[id] = true
		}
	}
	if fc.Commands != nil {
		cfg.Commands = *fc.Commands
		if cfg.Commands == nil {
			cfg.Commands = map[string][]string{}
		}
	}
	if fc.Timeout != nil {
		d, err := time.ParseDuration(*fc.Timeout)
		if err != nil || d <= 0 {
			return errors.New(i18n.T("config.err.timeout", path, *fc.Timeout))
		}
		cfg.Timeout = d
	}
	if fc.Quality != nil {
		if err := applyQuality(cfg, path, fc.Quality.Coverage, fc.Quality.Complexity, fc.Quality.Duplication); err != nil {
			return err
		}
		q := fc.Quality
		if q.DeadCode != nil {
			cfg.Quality.DeadCode = *q.DeadCode
		}
		if q.CoverageReports != nil {
			cfg.Quality.CoverageReports = *q.CoverageReports
		}
		if q.Ignore != nil {
			cfg.Quality.Ignore = *q.Ignore
		}
	}
	if fc.Budgets != nil {
		if fc.Budgets.Tests != nil {
			d, err := time.ParseDuration(*fc.Budgets.Tests)
			if err != nil || d <= 0 {
				return errors.New(i18n.T("config.err.quality", path, "budgets.tests", *fc.Budgets.Tests))
			}
			cfg.Budgets.Tests = d
		}
		if fc.Budgets.Files != nil {
			files := make([]FileBudget, 0, len(*fc.Budgets.Files))
			for _, f := range *fc.Budgets.Files {
				n, err := parseSize(f.Max)
				if err != nil {
					return errors.New(i18n.T("config.err.size", path, f.Max))
				}
				files = append(files, FileBudget{Path: f.Path, MaxBytes: n})
			}
			cfg.Budgets.Files = files
		}
	}
	if fc.Tests != nil && fc.Tests.JUnit != nil {
		cfg.Tests.JUnit = *fc.Tests.JUnit
	}
	if fc.Scan != nil {
		sc := fc.Scan
		if sc.Period != nil {
			d, err := ParsePeriod(*sc.Period)
			if err != nil {
				return errors.New(i18n.T("config.err.quality", path, "scan.period", *sc.Period))
			}
			cfg.Scan.Period = d
		}
		if sc.Hotspots != nil {
			if *sc.Hotspots < 1 {
				return errors.New(i18n.T("config.err.quality", path, "scan.hotspots", strconv.Itoa(*sc.Hotspots)))
			}
			cfg.Scan.Hotspots = *sc.Hotspots
		}
		if sc.Profile != nil {
			switch v := *sc.Profile; v {
			case "quick", "full", "release":
				cfg.Scan.Profile = v
			default:
				return errors.New(i18n.T("config.err.quality", path, "scan.profile", v))
			}
		}
		if sc.Security != nil {
			cfg.Scan.Security = *sc.Security
		}
	}
	if user && fc.Tools != nil && fc.Tools.Download != nil {
		cfg.Tools.Download = *fc.Tools.Download
	}
	if user && fc.Hooks != nil && fc.Hooks.Trust != nil {
		switch v := *fc.Hooks.Trust; v {
		case "warn", "ask", "off":
			cfg.Hooks.Trust = v
		default:
			return errors.New(i18n.T("config.err.hookstrust", path, v))
		}
	}
	if fc.Act != nil {
		if err := applyAct(cfg, path, fc.Act); err != nil {
			return err
		}
	}
	if fc.Security != nil {
		if fc.Security.Offline != nil {
			cfg.Security.Offline = *fc.Security.Offline
		}
		if fc.Security.Ignore != nil {
			cfg.Security.Ignore = *fc.Security.Ignore
		}
		if l := fc.Security.Licenses; l != nil && l.Deny != nil {
			cfg.Security.Licenses.Deny = *l.Deny
		}
		if a := fc.Security.Accept; a != nil {
			accept := make([]Accept, 0, len(*a))
			for _, x := range *a {
				if x.Fingerprint == "" {
					return errors.New(i18n.T("config.err.quality", path, "security.accept.fingerprint", x.Fingerprint))
				}
				if x.Status != "false_positive" && x.Status != "accepted_risk" {
					return errors.New(i18n.T("config.err.quality", path, "security.accept.status", x.Status))
				}
				accept = append(accept, Accept{Fingerprint: x.Fingerprint, Status: x.Status, Reason: x.Reason})
			}
			cfg.Security.Accept = accept
		}
	}
	return nil
}

// ParsePeriod reads a scan period: N followed by d (days), w (weeks), mo
// (30-day months) or y (365-day years), with N >= 1.
func ParsePeriod(s string) (time.Duration, error) {
	day := 24 * time.Hour
	units := []struct {
		suffix string
		d      time.Duration
	}{{"mo", 30 * day}, {"d", day}, {"w", 7 * day}, {"y", 365 * day}}
	for _, u := range units {
		num, ok := strings.CutSuffix(s, u.suffix)
		if !ok {
			continue
		}
		n, err := strconv.Atoi(num)
		if err != nil || n < 1 || num != strconv.Itoa(n) {
			break
		}
		return time.Duration(n) * u.d, nil
	}
	return 0, errors.New("invalid period")
}

// applyQuality validates and applies the numeric thresholds.
func applyQuality(cfg *Config, path string, coverage *float64, complexity, duplication *int) error {
	if coverage != nil {
		if !(*coverage >= 0 && *coverage <= 100) { // also rejects NaN and ±Inf
			return errors.New(i18n.T("config.err.quality", path, "quality.coverage", strconv.FormatFloat(*coverage, 'g', -1, 64)))
		}
		cfg.Quality.Coverage = *coverage
	}
	if complexity != nil {
		if *complexity < 0 {
			return errors.New(i18n.T("config.err.quality", path, "quality.complexity", strconv.Itoa(*complexity)))
		}
		cfg.Quality.Complexity = *complexity
	}
	if duplication != nil {
		if *duplication < 0 {
			return errors.New(i18n.T("config.err.quality", path, "quality.duplication", strconv.Itoa(*duplication)))
		}
		cfg.Quality.Duplication = *duplication
	}
	return nil
}

// parseSize reads a size: a bare integer or an integer followed by B, KB or MB
// (powers of 1024).
func parseSize(s string) (int64, error) {
	s = strings.TrimSpace(s)
	mult := int64(1)
	switch {
	case strings.HasSuffix(s, "KB"):
		mult, s = 1<<10, strings.TrimSuffix(s, "KB")
	case strings.HasSuffix(s, "MB"):
		mult, s = 1<<20, strings.TrimSuffix(s, "MB")
	case strings.HasSuffix(s, "B"):
		s = strings.TrimSuffix(s, "B")
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0, errors.New("invalid size")
	}
	return n * mult, nil
}

// Hash returns the sha256 hex of the canonical JSON of c. Map keys are sorted
// by encoding/json and Timeout is serialised as nanoseconds, so the result is
// deterministic. Marshal cannot fail: the only float, Quality.Coverage, is
// validated to be finite in apply.
func (c Config) Hash() string {
	b, _ := json.Marshal(c) // no NaN/Inf possible, see above
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
