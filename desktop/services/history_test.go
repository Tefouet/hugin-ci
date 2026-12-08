package services

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/record"
)

func TestHistoryPageAndDetail(t *testing.T) {
	dir := t.TempDir()
	h := NewHistory(dir, record.PIDAlive)
	store := openWriter(t, dir)
	meta := record.Meta{Project: "my-api", Branch: "main", Kind: "verify", Source: "app"}
	first := begin(t, store, meta)
	first.Event("go", record.StatusStarted, "")
	first.Event("go", record.StatusFailed, "")
	finish(t, first, 7)
	for range 100 {
		finish(t, begin(t, store, meta), 1)
	}
	finish(t, begin(t, store, meta), 0)
	finish(t, begin(t, store, record.Meta{Project: "web"}), 1)

	p, err := h.Page("failed", "API", nil)
	if err != nil || len(p.Runs) != 100 || p.Next == nil {
		t.Fatalf("first page: %d rows, next=%v, err=%v", len(p.Runs), p.Next, err)
	}
	p, err = h.Page("failed", "API", p.Next)
	if err != nil || len(p.Runs) != 1 || p.Next != nil {
		t.Fatalf("last page: %+v, %v", p, err)
	}
	row := p.Runs[0]
	if row.ID != first.ID || row.Project != meta.Project || row.Branch != meta.Branch || row.Kind != meta.Kind ||
		row.Source != meta.Source || row.Started.IsZero() || row.Ended.IsZero() ||
		row.Code == nil || *row.Code != 7 || row.State != "failed" {
		t.Fatalf("row: %+v", row)
	}
	d, err := h.Detail(first.ID)
	if err != nil || !reflect.DeepEqual(d.Row, row) || len(d.Checks) != 1 ||
		d.Checks[0].ID != "go" || d.Checks[0].Status != record.StatusFailed || !d.Checks[0].Final {
		t.Fatalf("detail: %+v, %v", d, err)
	}
	if _, err := h.Detail(first.ID[:8]); !errors.Is(err, record.ErrNoRun) {
		t.Fatalf("partial ID: %v", err)
	}
}

func TestDetailOldInterruptedRun(t *testing.T) {
	dir := t.TempDir()
	r := begin(t, openWriter(t, dir), record.Meta{})
	defer finish(t, r, 0)
	r.Event("go", record.StatusStarted, "")
	db, err := sql.Open("sqlite", filepath.Join(dir, "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("UPDATE runs SET started=? WHERE id=?", time.Now().Add(-48*time.Hour).Unix(), r.ID); err != nil {
		t.Fatal(err)
	}
	d, err := NewHistory(dir, func(int) bool { return false }).Detail(r.ID)
	if err != nil || d.Row.State != "interrupted" || len(d.Checks) != 1 || d.Checks[0].ID != "go" {
		t.Fatalf("old run detail: %+v, %v", d, err)
	}
}

func TestLogChunks(t *testing.T) {
	dir := t.TempDir()
	store := openWriter(t, dir)
	r := begin(t, store, record.Meta{})
	h := NewHistory(dir, record.PIDAlive)
	prefix := strings.Repeat("a", (256<<10)-2)
	suffix := strings.Repeat("b", 44<<10)
	raw := prefix + "\x1b[31mé\x1b[0m\n" + suffix
	io.WriteString(r.Output(), raw)
	finish(t, r, 0)
	first, err := h.Log(r.ID, 0)
	if err != nil || first.Gone || len(first.Data) > 256<<10 || first.Next <= 0 {
		t.Fatalf("first chunk: len=%d next=%d err=%v", len(first.Data), first.Next, err)
	}
	second, err := h.Log(r.ID, first.Next)
	if err != nil || second.Gone || second.Next != int64(len(raw)) || first.Data+second.Data != prefix+"é\n"+suffix {
		t.Fatalf("second chunk: len=%d next=%d err=%v", len(second.Data), second.Next, err)
	}
	path, err := store.LogPath(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if gone, err := h.Log(r.ID, second.Next); err != nil || !gone.Gone {
		t.Fatalf("removed: %+v, %v", gone, err)
	}
}

func TestLogTailsPartialCharacterAndEscape(t *testing.T) {
	dir := t.TempDir()
	r := begin(t, openWriter(t, dir), record.Meta{})
	defer finish(t, r, 0)
	h := NewHistory(dir, record.PIDAlive)
	var offset int64
	for _, part := range []struct{ raw, want string }{
		{"hi\xc3", "hi"},
		{"\xa9\x1b[3", "é"},
		{"1mred\x1b[0m\x1b]8;;url\x07link\x1b]8;;\x1b\\\n", "redlink\n"},
	} {
		io.WriteString(r.Output(), part.raw)
		c, err := h.Log(r.ID, offset)
		if err != nil || c.Data != part.want {
			t.Fatalf("tail from %d: %+v, %v", offset, c, err)
		}
		offset = c.Next
	}
}

func TestPrunedRunLogIsGone(t *testing.T) {
	dir := t.TempDir()
	store := openWriter(t, dir)
	r := begin(t, store, record.Meta{})
	finish(t, r, 0)
	// Pruning drops the history row as well as the log.
	path, err := store.LogPath(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("DELETE FROM runs WHERE id=?", r.ID); err != nil {
		t.Fatal(err)
	}
	c, err := NewHistory(dir, record.PIDAlive).Log(r.ID, 42)
	if err != nil || !c.Gone || c.Next != 42 {
		t.Fatalf("pruned log: %+v, %v", c, err)
	}
}

func TestHistoryPageKeepsMatchedState(t *testing.T) {
	dir := t.TempDir()
	r := begin(t, openWriter(t, dir), record.Meta{})
	defer finish(t, r, 0)
	// A PID can be reused between filtering the row and returning it.
	probes := 0
	h := NewHistory(dir, func(int) bool {
		probes++
		return probes > 1
	})
	p, err := h.Page("interrupted", "", nil)
	if err != nil || len(p.Runs) != 1 || p.Runs[0].State != "interrupted" {
		t.Fatalf("interrupted page: %+v, %v", p, err)
	}
}

func TestDetailCompletionDuringPIDProbe(t *testing.T) {
	dir := t.TempDir()
	run := begin(t, openWriter(t, dir), record.Meta{})
	h := NewHistory(dir, func(int) bool {
		run.Event("go", record.StatusPassed, "")
		finish(t, run, 0)
		return false
	})
	d, err := h.Detail(run.ID)
	if err != nil || d.Row.Code == nil || *d.Row.Code != 0 || d.Row.State != "passed" ||
		len(d.Checks) != 1 || d.Checks[0].Status != record.StatusPassed {
		t.Fatalf("completion during probe: %+v, %v", d, err)
	}
}

func TestLogTailKeepsTheLastReadableLines(t *testing.T) {
	dir := t.TempDir()
	store := openWriter(t, dir)
	r := begin(t, store, record.Meta{})
	h := NewHistory(dir, record.PIDAlive)
	var raw strings.Builder
	for i := range 4000 {
		fmt.Fprintf(&raw, "line %d\n", i)
	}
	raw.WriteString("\x1b7\x1b[?25l? Please choose\r\x1b[2Kfinal answer\n\n")
	raw.WriteString("\x1b[31mact stopped: EOF\x1b[0m\n")
	io.WriteString(r.Output(), raw.String())
	finish(t, r, 1)
	lines, err := h.LogTail(r.ID, 3)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"line 3999", "final answer", "act stopped: EOF"}; !slices.Equal(lines, want) {
		t.Fatalf("tail = %q", lines)
	}
	if lines, err := h.LogTail("missing", 3); err != nil || len(lines) != 0 {
		t.Fatalf("missing run: %q, %v", lines, err)
	}
}
