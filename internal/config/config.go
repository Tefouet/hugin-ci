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
	Disabled map[string]bool     // check IDs: gitleaks, actionlint, node, rust, go, python
	Commands map[string][]string // per language: replaces auto-detected commands
	Timeout  time.Duration       // per-check timeout, default 15m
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
}

func defaults() Config {
	return Config{
		Notify:   "always",
		PushMode: "worktree",
		Disabled: map[string]bool{},
		Commands: map[string][]string{},
		Timeout:  15 * time.Minute,
	}
}

// Load merges defaults, the user file and the repo file. Missing files are
// fine; an empty repoRoot or userConfigDir skips that layer.
func Load(repoRoot, userConfigDir string) (Config, error) {
	cfg := defaults()
	var paths []string
	if userConfigDir != "" {
		paths = append(paths, filepath.Join(userConfigDir, "hugin-ci", "config.yml"))
	}
	if repoRoot != "" {
		paths = append(paths, filepath.Join(repoRoot, ".hugin-ci.yml"))
	}
	for _, p := range paths {
		if err := apply(&cfg, p); err != nil {
			return Config{}, err
		}
	}
	return cfg, nil
}

func apply(cfg *Config, path string) error {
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
	return nil
}

// Hash returns the sha256 hex of the canonical JSON of c. Map keys are sorted
// by encoding/json and Timeout is serialised as nanoseconds, so the result is
// deterministic.
func (c Config) Hash() string {
	b, _ := json.Marshal(c) // plain strings, bools, maps and ints: cannot fail
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
