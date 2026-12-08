package watch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
)

// Source supplies the read-only store operations used while following a run.
type Source interface {
	Active(project string, finished int, now time.Time) ([]record.RunInfo, error)
	LogPath(id string) (string, error)
}

// PickRun selects a unique ID prefix, or the first run the live view would show.
// After waiting for a match, a bare --log follows the earliest start after since.
func PickRun(runs []record.RunInfo, prefix string, since time.Time, alive func(int) bool) (id string, wait bool, err error) {
	if prefix == "" {
		if !since.IsZero() {
			var first record.RunInfo
			for _, run := range runs {
				if run.Started.After(since) && (first.ID == "" || run.Started.Before(first.Started)) {
					first = run
				}
			}
			return first.ID, first.ID == "", nil
		}
		view := Build(runs, nil, time.Now(), alive)
		if len(view.Running) != 0 {
			return view.Running[0].ID, false, nil
		}
		if len(view.Recent) != 0 {
			return view.Recent[0].ID, false, nil
		}
		return "", true, nil
	}
	p := strings.ToLower(strings.TrimSpace(prefix))
	var ids []string
	for _, ri := range runs {
		if strings.HasPrefix(ri.ID, p) {
			ids = append(ids, ri.ID)
		}
	}
	switch len(ids) {
	case 0:
		return "", false, errors.New(i18n.T("logs.err.unknown", prefix))
	case 1:
		return ids[0], false, nil
	default:
		return "", false, errors.New(i18n.T("logs.err.ambiguous", prefix, strings.Join(ids, "\n  ")))
	}
}

// Follow copies the selected log as it grows and returns the run's exit code.
func Follow(ctx context.Context, src Source, runID string, out io.Writer, poll time.Duration, alive func(int) bool) int {
	timer := time.NewTimer(0)
	defer timer.Stop()
	var path string
	var offset int64
	var partialLine bool
	var confirming bool
	var lastReadError string
	printLine := func(message string) {
		if partialLine {
			fmt.Fprintln(out)
			partialLine = false
		}
		fmt.Fprintln(out, message)
	}
	reportReadError := func(err error) {
		message := i18n.T("logs.err.read", runID, err)
		if message != lastReadError {
			printLine(message)
			lastReadError = message
		}
	}
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return 0
		case <-timer.C:
			timer.Reset(poll)
		}

		// Read the state before draining the log. Finish closes its writer
		// before recording the exit code, so this includes the final bytes.
		runs, err := src.Active("", -1, time.Now())
		if ctx.Err() != nil {
			return 0
		}
		if err != nil {
			reportReadError(err)
			continue
		}
		idx := slices.IndexFunc(runs, func(run record.RunInfo) bool { return run.ID == runID })
		if idx < 0 {
			printLine(i18n.T("watch.log.gone"))
			return 1
		}
		if path == "" {
			path, err = src.LogPath(runID)
			if err != nil {
				reportReadError(err)
				continue
			}
		}
		data, err := readLogFrom(path, offset)
		if errors.Is(err, os.ErrNotExist) {
			printLine(i18n.T("watch.log.gone"))
			return 1
		}
		if err != nil {
			reportReadError(err)
			return 1
		}
		lastReadError = ""
		if len(data) > 0 {
			n, err := out.Write(data)
			if err != nil || n != len(data) {
				return 1
			}
			offset += int64(n)
			partialLine = data[n-1] != '\n'
		}
		run := runs[idx]
		state := run.State(alive)
		if state == "running" {
			confirming = false
			continue
		}
		if state == "interrupted" && !confirming {
			// The PID may have exited during the drain. Read the row and
			// drain from the saved offset again before reporting the result.
			confirming = true
			timer.Reset(0)
			continue
		}
		d := "-"
		if !run.Ended.IsZero() {
			d = duration(run.Ended.Sub(run.Started))
		}
		printLine(i18n.T("watch.log.end", i18n.T("watch.log.status."+state), d))
		if run.Code != nil {
			return *run.Code
		}
		return 0
	}
	return 0
}

// Reopen at the previous offset on each poll so pruning can remove the
// file on Windows and an unlinked file is detected on Unix.
func readLogFrom(path string, offset int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return nil, err
	}
	return io.ReadAll(f)
}
