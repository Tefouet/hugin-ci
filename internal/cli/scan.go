package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"

	"github.com/spf13/cobra"

	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/scan"
	"github.com/Tefouet/hugin-ci/internal/security"
	"github.com/Tefouet/hugin-ci/internal/toolget"
)

// summaryHotspots is how many hotspots the terminal summary lists.
const summaryHotspots = 5

// openReport opens a file with the OS opener; tests replace it.
var openReport = openWithOS

func newScanCmd() *cobra.Command {
	var profile, out, idFile, progressFile string
	var open, withSec, noSec, noDownload bool
	c := &cobra.Command{
		Use:   "scan",
		Short: i18n.T("scan.short"),
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			sec := securityFlag{set: withSec || noSec, on: withSec}
			if withSec && noSec {
				fmt.Fprintln(cmd.ErrOrStderr(), i18n.T("scan.err.securityflags"))
				return codeErr(1)
			}
			files := sideFiles{id: idFile, progress: progressFile}
			return codeErr(runScan(cmd, profile, cmd.Flags().Changed("profile"), out, files, open, sec, noDownload))
		},
	}
	c.Flags().StringVar(&profile, "profile", "", i18n.T("scan.flag.profile"))
	c.Flags().StringVar(&out, "out", "", i18n.T("scan.flag.out"))
	c.Flags().BoolVar(&open, "open", false, i18n.T("scan.flag.open"))
	c.Flags().BoolVar(&withSec, "security", false, i18n.T("scan.flag.security"))
	c.Flags().BoolVar(&noSec, "no-security", false, i18n.T("scan.flag.nosecurity"))
	c.Flags().BoolVar(&noDownload, "no-download", false, i18n.T("scan.flag.nodownload"))
	c.Flags().StringVar(&idFile, "id-file", "", "")
	_ = c.Flags().MarkHidden("id-file")
	c.Flags().StringVar(&progressFile, "progress-file", "", "")
	_ = c.Flags().MarkHidden("progress-file")
	return c
}

// scanLookPath finds the scan's tools; tests hide the security tools with it
// so that none runs for real.
var scanLookPath = exec.LookPath

// scanFetch downloads the pinned tools; tests replace it.
var scanFetch = toolget.Fetch

// fetcherFor returns the function that downloads the tools of a scan, nil
// when downloads are off: --no-download, tools.download: false in the user
// config, or security.offline.
func fetcherFor(cfg config.Config, noDownload bool) func(context.Context, string, io.Writer) (string, error) {
	if noDownload || !cfg.Tools.Download || cfg.Security.Offline {
		return nil
	}
	return scanFetch
}

// sideFiles are the hidden outputs for the desktop app: the stored scan ID
// and the progress, one JSON event per line.
type sideFiles struct{ id, progress string }

// progressWriter appends each scan event to f as one JSON line. A write
// error stops the writing, never the scan.
type progressWriter struct {
	f      *os.File
	failed bool
}

func (w *progressWriter) write(e scan.Event) {
	if w.failed {
		return
	}
	b, err := json.Marshal(e)
	if err == nil {
		_, err = w.f.Write(append(b, '\n'))
	}
	if err != nil {
		w.failed = true
	}
}

// securityFlag is --security (on) or --no-security (off) when set.
type securityFlag struct{ set, on bool }

// runScan returns 0 on success and 1 when hugin-ci itself fails: an unknown
// profile, not a Git repository, an unreadable config or unwritable reports.
// What the scan finds never changes the exit code.
func runScan(cmd *cobra.Command, profile string, profileSet bool, out string, files sideFiles, open bool, sec securityFlag, noDownload bool) int {
	stdout, stderr := cmd.OutOrStdout(), cmd.ErrOrStderr()
	if profileSet && !scan.ValidProfile(profile) {
		fmt.Fprintln(stderr, i18n.T("scan.err.profile", profile))
		return 1
	}
	var progress func(scan.Event)
	if files.progress != "" {
		f, err := os.OpenFile(files.progress, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		defer f.Close()
		progress = (&progressWriter{f: f}).write
	}
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	ctx, stop := signal.NotifyContext(cmd.Context(), stopSignals...)
	defer stop()
	repo, err := gitx.Open(ctx, dir)
	if errors.Is(err, gitx.ErrNotRepo) {
		fmt.Fprintln(stderr, i18n.T("hook.err.notrepo", dir))
		return 1
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	cfg, err := config.Load(repo.Root, configDirOrEmpty())
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	i18n.Init(cfg.Lang)
	if !profileSet {
		profile = cfg.Scan.Profile
	}
	withSecurity := cfg.Scan.Security
	if sec.set {
		withSecurity = sec.on
	}

	// The history is best effort: without it the scan runs with no trend.
	dataDir, _ := DataDir()
	var store *record.Store
	if dataDir != "" {
		if s, err := record.Open(dataDir); err == nil {
			store = s
			defer s.Close()
		}
	}
	res, htmlPath, err := scan.Run(ctx, repo, cfg, store, dataDir, scan.Options{
		Profile: profile, Out: out, IDFile: files.id, LookPath: scanLookPath,
		Env: checks.CleanEnv(os.Environ()), Log: stdout, Security: withSecurity, Progress: progress,
		Fetch: fetcherFor(cfg, noDownload),
	})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	writeScanSummary(stdout, res, cfg.Quality.Complexity, htmlPath)
	if open {
		if err := openReport(htmlPath); err != nil {
			fmt.Fprintln(stderr, i18n.T("scan.open.failed", err, htmlPath))
		}
	}
	return 0
}

// writeScanSummary prints the score and trend, the top hotspots, one count
// per section, the not-run lines, the stale coverage reports and the report
// path.
func writeScanSummary(w io.Writer, r scan.Result, threshold int, htmlPath string) {
	line := i18n.T("scan.summary.noscore")
	if r.Score != nil {
		line = i18n.T("scan.summary.score", fmt.Sprintf("%.0f", *r.Score))
		switch {
		case r.Trend.Comparable:
			line += " (" + i18n.T("scan.summary.trend.delta", fmt.Sprintf("%+.1f", r.Trend.Delta)) + ")"
		case r.Trend.HasPrevious:
			line += " (" + i18n.T("scan.summary.trend.notcomparable") + ")"
		default:
			line += " (" + i18n.T("scan.summary.trend.none") + ")"
		}
	}
	fmt.Fprintln(w, line)
	for _, c := range r.Trend.Changes {
		fmt.Fprintln(w, "  - "+c)
	}

	if len(r.Hotspots) == 0 {
		fmt.Fprintln(w, i18n.T("scan.summary.nohotspots"))
	} else {
		fmt.Fprintln(w, i18n.T("scan.summary.hotspots"))
		for i, h := range r.Hotspots {
			if i == summaryHotspots {
				break
			}
			fmt.Fprintln(w, "  "+i18n.T("scan.summary.hotspot", h.File, h.Churn, h.Complexity, h.Value))
		}
	}

	fmt.Fprintln(w, i18n.T("scan.summary.flaky", len(r.Flaky)))

	// With quality.complexity: 0 the rule is off; the not-run lines say so.
	if threshold > 0 {
		fmt.Fprintln(w, i18n.T("scan.summary.complexity", len(r.Complex), threshold))
	}
	fmt.Fprintln(w, i18n.T("scan.summary.duplication", len(r.Dups)))
	fmt.Fprintln(w, i18n.T("scan.summary.deadcode", len(r.Unused)))
	if r.CovTotal != nil {
		fmt.Fprintln(w, i18n.T("scan.summary.coverage", fmt.Sprintf("%.1f", *r.CovTotal)))
	} else {
		fmt.Fprintln(w, i18n.T("scan.summary.nocoverage"))
	}
	if r.Trend.HasPrevious {
		fmt.Fprintln(w, i18n.T("scan.summary.todo.delta", r.TodoTotal, r.Trend.TodoDelta))
	} else {
		fmt.Fprintln(w, i18n.T("scan.summary.todo", r.TodoTotal))
	}
	if r.Profile != "quick" {
		passed, failed := 0, 0
		for _, s := range r.Steps {
			switch s.Status {
			case checks.Passed, checks.Cached:
				passed++
			case checks.Failed:
				failed++
			}
		}
		fmt.Fprintln(w, i18n.T("scan.summary.checks", passed, failed))
	}
	if r.Profile == "release" {
		fmt.Fprintln(w, i18n.T("scan.summary.outdated", len(r.Outdated)))
	}
	if r.Security != nil {
		writeSecuritySummary(w, r.Security)
	}

	if len(r.NotRun) > 0 {
		fmt.Fprintln(w, i18n.T("scan.summary.notrun"))
		for _, n := range r.NotRun {
			fmt.Fprintln(w, "  - "+n)
		}
	}
	var stale []scan.ReportRef
	for _, rep := range r.Reports {
		if rep.Stale {
			stale = append(stale, rep)
		}
	}
	if len(stale) > 0 {
		fmt.Fprintln(w, i18n.T("scan.summary.stale"))
		for _, rep := range stale {
			fmt.Fprintf(w, "  - %s (%s)\n", rep.Path, rep.Date.Format("2006-01-02 15:04"))
		}
	}
	fmt.Fprintln(w, i18n.T("scan.summary.report", htmlPath))
}

// writeSecuritySummary prints one line per severity that has findings, or
// one line saying there is none, then the counts of new and fixed findings
// and, when there are some, of those not re-checked.
func writeSecuritySummary(w io.Writer, s *security.Result) {
	found := false
	for _, sev := range security.Severities {
		if n := s.Counts[sev]; n > 0 {
			fmt.Fprintln(w, i18n.T("scan.summary.security.severity", security.SeverityLabel(sev), n))
			found = true
		}
	}
	if !found {
		fmt.Fprintln(w, i18n.T("scan.summary.security.none"))
	}
	fmt.Fprintln(w, i18n.T("scan.summary.security.new", s.New))
	fmt.Fprintln(w, i18n.T("scan.summary.security.fixed", s.Fixed))
	if s.Unchecked > 0 {
		fmt.Fprintln(w, i18n.T("scan.summary.security.unchecked", s.Unchecked))
	}
}
