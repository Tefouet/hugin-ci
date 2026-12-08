package services

import (
	"bufio"
	"errors"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi/parser"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/watch"
)

type RunRow struct {
	ID, Project, Branch, Kind, Source string
	Started, Ended                    time.Time
	Code                              *int
	State                             string
}

type HistoryPage struct {
	Runs []RunRow
	Next *record.Cursor
}

type RunDetail struct {
	Row    RunRow
	Checks []watch.CheckView
}

type LogChunk struct {
	Data string
	Next int64
	Gone bool
}

type History struct {
	dataDir string
	alive   func(int) bool
}

func NewHistory(dataDir string, alive func(int) bool) *History {
	return &History{dataDir: dataDir, alive: alive}
}

func runRow(r record.RunInfo, state string) RunRow {
	return RunRow{ID: r.ID, Project: r.Project, Branch: r.Branch, Kind: r.Kind, Source: r.Source,
		Started: r.Started, Ended: r.Ended, Code: r.Code, State: state}
}

func (h *History) Page(result, search string, after *record.Cursor) (HistoryPage, error) {
	s, err := record.OpenReadOnly(h.dataDir)
	if errors.Is(err, record.ErrNoHistory) {
		return HistoryPage{Runs: []RunRow{}}, nil
	}
	if err != nil {
		return HistoryPage{}, historyError(err)
	}
	defer s.Close()
	runs, next, err := s.History(record.HistoryQuery{Result: result, Search: search, Limit: 100, After: after}, h.alive)
	if err != nil {
		return HistoryPage{}, historyError(err)
	}
	rows := make([]RunRow, len(runs))
	for i, r := range runs {
		state := result
		if state == "" {
			state = r.State(h.alive)
		}
		rows[i] = runRow(r, state)
	}
	return HistoryPage{Runs: rows, Next: next}, nil
}

func (h *History) Detail(id string) (RunDetail, error) {
	s, err := record.OpenReadOnly(h.dataDir)
	if err != nil {
		return RunDetail{}, historyError(err)
	}
	defer s.Close()
	r, err := s.Run(id)
	if err != nil {
		return RunDetail{}, historyError(err)
	}
	alive := r.Code == nil && h.alive(r.PID)
	if r.Code == nil && !alive {
		// The CLI may have committed its exit code between the read and the PID probe.
		r, err = s.Run(id)
		if err != nil {
			return RunDetail{}, historyError(err)
		}
	}
	events, err := s.RunEvents(id)
	if err != nil {
		return RunDetail{}, historyError(err)
	}
	snap := watch.Build([]record.RunInfo{r}, events, time.Now(), func(int) bool { return alive })
	views := snap.Running
	if len(views) == 0 {
		views = snap.Recent
	}
	view := views[0]
	return RunDetail{Row: runRow(r, view.State), Checks: view.Checks}, nil
}

func historyError(err error) error {
	if errors.Is(err, record.ErrNoRun) || errors.Is(err, record.ErrNoHistory) {
		return err
	}
	return errors.New(i18n.T("app.err.history", err))
}

func (h *History) Log(id string, offset int64) (LogChunk, error) {
	s, err := record.OpenReadOnly(h.dataDir)
	if err != nil {
		return LogChunk{}, historyError(err)
	}
	defer s.Close()
	path, err := s.LogPath(id)
	if errors.Is(err, record.ErrNoRun) {
		return LogChunk{Next: offset, Gone: true}, nil
	}
	if err != nil {
		return LogChunk{}, historyError(err)
	}
	chunk, err := readLog(path, offset)
	if errors.Is(err, os.ErrNotExist) {
		return LogChunk{Next: offset, Gone: true}, nil
	}
	if err != nil {
		return LogChunk{}, errors.New(i18n.T("app.err.log", err))
	}
	return chunk, nil
}

func readLog(path string, offset int64) (LogChunk, error) {
	f, err := os.Open(path)
	if err != nil {
		return LogChunk{}, err
	}
	defer f.Close()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return LogChunk{}, err
	}
	return readChunk(bufio.NewReader(f), offset)
}

const chunkLimit = 256 << 10

// Next is a raw byte offset at a complete character or terminal sequence.
// A tail read can then resume even if the writer stopped halfway through one.
func readChunk(r *bufio.Reader, offset int64) (LogChunk, error) {
	var out strings.Builder
	state := parser.GroundState
	next, pos := offset, offset
	for pos-offset < chunkLimit || next == offset {
		head, err := r.Peek(1)
		if err == io.EOF {
			break
		}
		if err != nil {
			return LogChunk{}, err
		}
		b := head[0]
		newState, action := parser.Table.Transition(state, b)
		if newState == parser.Utf8State {
			// ReadRune alone would replace a partial UTF-8 tail before the
			// writer has had a chance to finish it.
			p, err := r.Peek(utf8.UTFMax)
			if err != nil && err != io.EOF {
				return LogChunk{}, err
			}
			if !utf8.FullRune(p) {
				break
			}
			ch, size, err := r.ReadRune()
			if err != nil {
				return LogChunk{}, err
			}
			if out.Len()+utf8.RuneLen(ch) > chunkLimit {
				break
			}
			out.WriteRune(ch)
			pos += int64(size)
			newState = parser.GroundState
		} else {
			if action == parser.PrintAction || (state == parser.GroundState && action == parser.ExecuteAction) {
				if out.Len() == chunkLimit {
					break
				}
				out.WriteByte(b)
			}
			r.Discard(1) // Peek above buffered this byte.
			pos++
		}
		state = newState
		if state == parser.GroundState {
			next = pos
		}
	}
	return LogChunk{Data: out.String(), Next: next}, nil
}
