package services

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
)

// ansiSequence matches terminal control sequences: CSI (colours, cursor) and
// OSC (titles, links). An exported log is read in a text editor.
var ansiSequence = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)

// unsafeName matches what a file name should not carry on any system.
var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// LogExportName proposes a file name for a run's exported log:
// project-kind-YYYYMMDD-HHMMSS.log, in local time.
func LogExportName(row RunRow) string {
	part := func(s, fallback string) string {
		s = strings.Trim(unsafeName.ReplaceAllString(s, "-"), "-.")
		if s == "" {
			return fallback
		}
		return s
	}
	return fmt.Sprintf("%s-%s-%s.log", part(row.Project, "hugin-ci"), part(row.Kind, "run"),
		row.Started.Local().Format("20060102-150405"))
}

// ExportLog writes a run's full log to dest: a short header, then the log
// without terminal sequences. The file appears whole or not at all.
func (h *History) ExportLog(id, dest string) error {
	detail, err := h.Detail(id)
	if err != nil {
		return err
	}
	s, err := record.OpenReadOnly(h.dataDir)
	if err != nil {
		return historyError(err)
	}
	path, err := s.LogPath(id)
	s.Close()
	if err != nil {
		return historyError(err)
	}
	src, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return errors.New(i18n.T("app.log.gone"))
	}
	if err != nil {
		return errors.New(i18n.T("app.err.log", err))
	}
	defer src.Close()

	tmp, err := os.CreateTemp(filepath.Dir(dest), ".hugin-ci-export-*")
	if err != nil {
		return errors.New(i18n.T("app.err.export", err))
	}
	defer os.Remove(tmp.Name()) // a no-op once renamed
	w := bufio.NewWriter(tmp)
	writeExportHeader(w, detail.Row)
	err = copyWithoutSequences(w, src)
	if err == nil {
		err = w.Flush()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), 0o644)
	}
	if err == nil {
		err = os.Rename(tmp.Name(), dest)
	}
	if err != nil {
		return errors.New(i18n.T("app.err.export", err))
	}
	return nil
}

func writeExportHeader(w io.Writer, row RunRow) {
	fmt.Fprintf(w, "# hugin-ci · %s · %s · %s\n", row.Project, row.Branch, row.Kind)
	fmt.Fprintf(w, "# run %s · %s · %s\n", row.ID, row.Source, row.State)
	started := row.Started.Local().Format(time.RFC3339)
	if row.Ended.IsZero() {
		fmt.Fprintf(w, "# started %s\n\n", started)
		return
	}
	fmt.Fprintf(w, "# started %s · ended %s · %s\n\n", started, row.Ended.Local().Format(time.RFC3339),
		row.Ended.Sub(row.Started).Round(time.Second))
}

// copyWithoutSequences copies line by line; a sequence never spans lines.
func copyWithoutSequences(w io.Writer, r io.Reader) error {
	br := bufio.NewReader(r)
	for {
		line, err := br.ReadString('\n')
		if line != "" {
			if _, werr := io.WriteString(w, ansiSequence.ReplaceAllString(line, "")); werr != nil {
				return werr
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
