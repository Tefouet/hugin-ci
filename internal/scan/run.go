package scan

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/flaky"
	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/security"
	"github.com/Tefouet/hugin-ci/internal/toolget"
)

// Profiles lists the scan profiles, from the lightest.
var Profiles = []string{"quick", "full", "release"}

// ValidProfile reports whether p names a scan profile.
func ValidProfile(p string) bool {
	for _, x := range Profiles {
		if p == x {
			return true
		}
	}
	return false
}

// Options are the inputs of one scan besides the repository and config.
type Options struct {
	IDFile   string                                                              // when set, publish the stored scan ID here before pruning
	Profile  string                                                              // quick, full or release
	Out      string                                                              // when set, write report.html/json here instead of the data dir
	Now      time.Time                                                           // scan time; zero means time.Now()
	LookPath func(string) (string, error)                                        // nil means exec.LookPath
	Env      []string                                                            // environment of the analysis tools (offline outside release)
	Log      io.Writer                                                           // network notice and the project checks' output; nil discards
	Security bool                                                                // include the security part (always in release)
	Progress func(Event)                                                         // told the plan, then each phase as it starts and ends; nil is silent
	Fetch    func(ctx context.Context, tool string, w io.Writer) (string, error) // downloads a pinned tool; nil means no download
}

// Run scans the project at repo.Root, writes the HTML and JSON reports and
// records the scan in store (nil when the history is unavailable). It
// returns the result and the path of the HTML report. The reports go to
// <dataDir>/scans/<project id>/<UTC time>-<profile>.{html,json} plus
// latest.{html,json}, or to o.Out as report.{html,json}. A history error
// never fails the scan: it becomes a NotRun line. An error is returned for
// an unknown profile, a git failure or reports that cannot be written.
func Run(ctx context.Context, repo gitx.Repo, cfg config.Config, store *record.Store, dataDir string, o Options) (Result, string, error) {
	if !ValidProfile(o.Profile) {
		return Result{}, "", errors.New(i18n.T("scan.err.profile", o.Profile))
	}
	log := o.Log
	if log == nil {
		log = io.Discard
	}
	now := o.Now
	if now.IsZero() {
		now = time.Now()
	}
	base := o.LookPath
	if base == nil {
		base = exec.LookPath
	}
	lookPath := toolget.LookPath(base)
	release := o.Profile == "release"
	ranChecks := o.Profile == "full" || release
	if release {
		fmt.Fprintln(log, i18n.T("scan.network"))
	}
	withSecurity := o.Security || release
	p := newProgress(o.Progress)
	p.plan(Plan(o.Profile, withSecurity))
	var secOpts security.Options
	if withSecurity {
		secOpts = security.Options{
			Offline:      cfg.Security.Offline,
			Ignore:       append(append([]string{}, cfg.Quality.Ignore...), cfg.Security.Ignore...),
			DenyLicenses: cfg.Security.Licenses.Deny,
			LookPath:     lookPath, Env: o.Env, Log: log,
			Progress: p.security(),
		}
		for _, a := range cfg.Security.Accept {
			secOpts.Accept = append(secOpts.Accept, security.Accept{Fingerprint: a.Fingerprint, Status: a.Status, Reason: a.Reason})
		}
		if tools := security.NetworkTools(secOpts); len(tools) > 0 {
			fmt.Fprintln(log, i18n.T("scan.security.network", strings.Join(tools, ", ")))
		}
	}

	res := Result{Schema: 2, Project: record.ProjectID(repo.Root), Profile: o.Profile, At: now}
	// An empty repository has no HEAD: no commit, and no report is stale.
	var headTime time.Time
	if sha, err := repo.HeadSHA(ctx); err == nil {
		res.Commit = sha
		headTime = commitTime(ctx, repo)
	}

	var extra []string
	if ranChecks {
		var col *flaky.Collector
		var key string
		if store != nil {
			if k, err := flaky.Key(ctx, repo, cfg); err == nil {
				key = k
				col = &flaky.Collector{}
			}
		}
		p.start(PhaseChecks)
		steps, notRun, reports, cleanup := runChecks(ctx, repo, cfg, log, col, func(title string) { p.step(PhaseChecks, title) })
		defer cleanup()
		res.Steps, extra = steps, reports
		failed := 0
		for _, s := range steps {
			if s.Status == checks.Failed {
				failed++
			}
		}
		if failed > 0 {
			p.send(PhaseChecks, StatusFailed, "", failed)
		} else {
			p.done(PhaseChecks, 0)
		}
		res.NotRun = append(res.NotRun, notRun...)
		if col != nil {
			if err := flaky.Record(store, res.Project, key, col, now); err != nil {
				res.NotRun = append(res.NotRun, i18n.T("scan.notrun.history.err", err))
			}
		}
	}
	// Only release may use the network: elsewhere the analysis tools run
	// offline, so deadcode (go list) cannot fetch modules or a toolchain.
	measureEnv := o.Env
	if !release {
		measureEnv = offlineEnv(o.Env)
	}
	m, err := measureWith(ctx, repo, cfg, extra, now, lookPath, measureEnv, p)
	if err != nil {
		p.fail(err)
		return Result{}, "", err
	}
	if len(m.Files) == 0 {
		res.NotRun = append(res.NotRun, i18n.T("scan.notrun.nosource"))
	}
	res.NotRun = append(res.NotRun, m.NotRun...)
	res.Gaps = append(res.Gaps, m.Gaps...)
	if cfg.Quality.Complexity <= 0 {
		res.NotRun = append(res.NotRun, i18n.T("scan.notrun.complexity.off"))
		res.Gaps = append(res.Gaps, Gap{Part: "complexity", Kind: "off"})
	}
	if !ranChecks {
		res.Gaps = append(res.Gaps, Gap{Part: "checks", Kind: "profile"})
	}
	if release {
		p.start(PhaseOutdated)
		deps, notRun := FindOutdated(ctx, repo.Root, lookPath, o.Env)
		res.Outdated = deps
		res.NotRun = append(res.NotRun, notRun...)
		p.send(PhaseOutdated, StatusDone, strings.Join(notRun, "; "), len(deps))
	}

	if withSecurity {
		secOpts.ReportDir = reportDir(res.Project, dataDir, o.Out)
		tampered := tamperedTools(log)
		if o.Fetch != nil {
			secOpts.FetchErrors = fetchNeeded(ctx, repo, secOpts, o.Fetch, log)
		}
		sec := security.Run(ctx, repo, secOpts)
		sec.NotRun = append(sec.NotRun, tampered...)
		sec.New, sec.Fixed, sec.Unchecked = security.Compare(previousSecurity(store, res.Project), &sec)
		res.Security = &sec
	}

	p.start(PhaseReport)
	res.Score, res.Parts = Score(m, res.Steps, cfg.Quality.Complexity, ranChecks, cfg.Quality.Duplication > 0)
	res.Hotspots = Hotspots(m, cfg.Scan.Hotspots)
	fillSections(&res, m, cfg.Quality.Complexity, headTime)

	if store == nil {
		res.NotRun = append(res.NotRun, i18n.T("scan.notrun.history"))
	} else {
		prev, ok, err := store.LastScan(res.Project, res.Profile)
		if err == nil {
			res.Trend = CompareTrend(res.Parts, res.Score, res.TodoTotal, prev, ok)
		}
		flakyErr := readFlakyHistory(&res, store, now.Add(-flaky.Window))
		if err == nil {
			err = flakyErr
		}
		if err != nil {
			res.NotRun = append(res.NotRun, i18n.T("scan.notrun.history.err", err))
		}
	}

	htmlPath, jsonPath, err := writeReports(res, dataDir, o.Out, now)
	if err != nil {
		p.fail(err)
		return Result{}, "", err
	}
	if store != nil {
		row := record.ScanRow{
			ID: newScanID(now), Project: res.Project, Profile: res.Profile, Commit: res.Commit,
			At: now, Score: res.Score, Parts: encodeParts(res.Parts), TodoTotal: res.TodoTotal,
		}
		if o.Out == "" {
			row.HTMLPath, row.JSONPath = htmlPath, jsonPath
		}
		err := store.AddScanAndNotify(row, func() {
			if o.IDFile != "" {
				if err := record.WriteIDFile(o.IDFile, row.ID); err != nil {
					res.NotRun = append(res.NotRun, i18n.T("scan.notrun.idfile", err))
				}
			}
		})
		if err != nil {
			// The reports are written: only the summary can still say it.
			res.NotRun = append(res.NotRun, i18n.T("scan.notrun.history.save", err))
		}
	}
	p.done(PhaseReport, 0)
	return res, htmlPath, nil
}

// previousSecurity returns the security part of the newest stored scan of
// the project that has one, nil when there is none. Scans without a JSON
// report, unreadable ones and those without a security part are skipped.
func previousSecurity(store *record.Store, project string) *security.Result {
	if store == nil {
		return nil
	}
	rows, err := store.Scans(project, keepScans)
	if err != nil {
		return nil
	}
	for _, row := range rows {
		if row.JSONPath == "" {
			continue
		}
		b, err := os.ReadFile(row.JSONPath)
		if err != nil {
			continue
		}
		var doc struct {
			Security *security.Result `json:"security"`
		}
		if json.Unmarshal(b, &doc) != nil || doc.Security == nil {
			continue
		}
		return doc.Security
	}
	return nil
}

// keepScans bounds how far back previousSecurity looks: the store keeps the
// last 100 scans of a project.
const keepScans = 100

func readFlakyHistory(res *Result, store *record.Store, since time.Time) error {
	var err error
	res.Flaky, err = store.FlakyTests(res.Project, since)
	if err != nil {
		return err
	}
	res.FlakyChecks, err = store.FlakyChecks(res.Project, since)
	if err != nil {
		return err
	}
	sources, err := store.MissingTestSources(res.Project, since)
	if err != nil {
		return err
	}
	for _, src := range sources {
		reason := i18n.T("tests.source." + src.Reason)
		fix := i18n.T("tests.fix." + src.Reason)
		res.NotRun = append(res.NotRun, i18n.T("scan.notrun.flaky", reason, src.Check, fix))
	}
	return nil
}

// offlineEnv returns env with the Go toolchain kept off the network:
// GOPROXY=off, GOTOOLCHAIN=local and GOSUMDB=off replace any value env has.
func offlineEnv(env []string) []string {
	set := []string{"GOPROXY=off", "GOTOOLCHAIN=local", "GOSUMDB=off"}
	out := make([]string, 0, len(env)+len(set))
	for _, kv := range env {
		keep := true
		for _, s := range set {
			if name, _, _ := strings.Cut(s, "="); strings.HasPrefix(kv, name+"=") {
				keep = false
			}
		}
		if keep {
			out = append(out, kv)
		}
	}
	return append(out, set...)
}

// commitTime returns the committer time of HEAD, zero when unknown.
func commitTime(ctx context.Context, repo gitx.Repo) time.Time {
	out, err := repo.Git(ctx, "log", "-1", "--format=%ct", "HEAD")
	if err != nil {
		return time.Time{}
	}
	sec, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(sec, 0)
}

// fillSections copies the per-section measures into res: the functions
// above the threshold (highest first; none when the threshold is 0, the rule
// being off), duplication, dead code, coverage
// (lowest first), the coverage reports with their staleness, and the TODO
// counts (highest first).
func fillSections(res *Result, m Measures, threshold int, headTime time.Time) {
	for _, f := range m.Funcs {
		if threshold > 0 && m.Measured[Lang(f.File)] && f.Complexity > threshold {
			res.Complex = append(res.Complex, f)
		}
	}
	sort.SliceStable(res.Complex, func(i, j int) bool {
		a, b := res.Complex[i], res.Complex[j]
		if a.Complexity != b.Complexity {
			return a.Complexity > b.Complexity
		}
		if a.File != b.File {
			return a.File < b.File
		}
		return a.Line < b.Line
	})
	res.Dups = m.Duplicates
	res.Unused = m.Unused

	cov, tot := 0, 0
	for _, f := range sortedKeys(m.Coverage) {
		c := m.Coverage[f]
		if c.Total <= 0 {
			continue
		}
		cov += c.Covered
		tot += c.Total
		res.Coverage = append(res.Coverage, FileCov{File: f, Covered: c.Covered, Total: c.Total, Percent: 100 * float64(c.Covered) / float64(c.Total)})
	}
	sort.SliceStable(res.Coverage, func(i, j int) bool { return res.Coverage[i].Percent < res.Coverage[j].Percent })
	if tot > 0 {
		v := 100 * float64(cov) / float64(tot)
		res.CovTotal = &v
	}
	for _, r := range m.Reports {
		res.Reports = append(res.Reports, ReportRef{
			Path: r.Path, Date: r.ModTime,
			Stale: !headTime.IsZero() && r.ModTime.Before(headTime),
		})
	}

	for _, f := range sortedKeys(m.Todos) {
		res.Todos = append(res.Todos, FileCount{File: f, Count: m.Todos[f]})
		res.TodoTotal += m.Todos[f]
	}
	sort.SliceStable(res.Todos, func(i, j int) bool { return res.Todos[i].Count > res.Todos[j].Count })
}

// reportDir is the directory the reports go to, empty when there is none.
func reportDir(project, dataDir, out string) string {
	if out != "" {
		return out
	}
	if dataDir == "" {
		return ""
	}
	return filepath.Join(dataDir, "scans", project)
}

// writeReports renders both reports and writes them, private to the user.
// Without out they go to <dataDir>/scans/<project>/ with latest.* copies.
func writeReports(res Result, dataDir, out string, now time.Time) (htmlPath, jsonPath string, err error) {
	var h, j bytes.Buffer
	if err := WriteHTML(&h, res); err != nil {
		return "", "", err
	}
	if err := WriteJSON(&j, res); err != nil {
		return "", "", err
	}
	type file struct {
		path string
		data []byte
	}
	dir := reportDir(res.Project, dataDir, out)
	var files []file
	if out != "" {
		htmlPath, jsonPath = filepath.Join(dir, "report.html"), filepath.Join(dir, "report.json")
		files = []file{{htmlPath, h.Bytes()}, {jsonPath, j.Bytes()}}
	} else {
		if dir == "" {
			return "", "", errors.New(i18n.T("scan.err.nodatadir"))
		}
		base := now.UTC().Format("20060102T150405Z") + "-" + res.Profile
		htmlPath, jsonPath = filepath.Join(dir, base+".html"), filepath.Join(dir, base+".json")
		files = []file{
			{htmlPath, h.Bytes()}, {jsonPath, j.Bytes()},
			{filepath.Join(dir, "latest.html"), h.Bytes()}, {filepath.Join(dir, "latest.json"), j.Bytes()},
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", errors.New(i18n.T("scan.err.write", dir, err))
	}
	for _, f := range files {
		if err := writePrivate(f.path, f.data); err != nil {
			return "", "", errors.New(i18n.T("scan.err.write", f.path, err))
		}
	}
	return htmlPath, jsonPath, nil
}

// writePrivate writes data to p with mode 0600, also when p already exists.
func writePrivate(p string, data []byte) error {
	if err := os.WriteFile(p, data, 0o600); err != nil {
		return err
	}
	return os.Chmod(p, 0o600)
}

func encodeParts(parts []Part) string {
	if parts == nil {
		parts = []Part{}
	}
	b, err := json.Marshal(parts)
	if err != nil {
		return "[]"
	}
	return string(b)
}

// newScanID returns a unique, time-ordered scan id.
func newScanID(now time.Time) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return now.UTC().Format("20060102T150405.000000000Z") + "-" + hex.EncodeToString(b)
}
