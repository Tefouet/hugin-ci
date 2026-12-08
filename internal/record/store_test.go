package record

import (
	"bytes"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func openStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestBeginFinishList(t *testing.T) {
	s := openStore(t)
	r, err := s.Begin(Meta{Project: "proj", Branch: "main", Kind: "pre-push", Source: "git"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.ID) != 32 {
		t.Fatalf("id %q is not 32 hex chars", r.ID)
	}
	fmt.Fprint(r.Output(), "hello")
	r.Event("gitleaks", StatusPassed, "")
	list, err := s.List(10)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %v, %v", list, err)
	}
	if list[0].Code != nil || list[0].PID != os.Getpid() || list[0].Started.IsZero() {
		t.Fatalf("unfinished run info wrong: %+v", list[0])
	}
	if err := r.Finish(3); err != nil {
		t.Fatal(err)
	}
	list, _ = s.List(10)
	got := list[0]
	if got.ID != r.ID || got.Project != "proj" || got.Branch != "main" || got.Kind != "pre-push" || got.Source != "git" {
		t.Fatalf("info = %+v", got)
	}
	if got.Code == nil || *got.Code != 3 || got.Ended.IsZero() || got.Ended.Before(got.Started) {
		t.Fatalf("finished info wrong: %+v", got)
	}
	p, err := s.LogPath(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "hello" {
		t.Fatalf("log = %q", b)
	}
	if _, err := s.LogPath("nope"); err == nil {
		t.Fatal("unknown id must error")
	}
	var n int
	if err := s.db.QueryRow(`SELECT count(*) FROM events WHERE run_id=?`, r.ID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("events = %d, %v", n, err)
	}
	// newest first, limit honoured
	r2, _ := s.Begin(Meta{Project: "two"})
	r2.Finish(0)
	list, _ = s.List(1)
	if len(list) != 1 || list[0].ID != r2.ID {
		t.Fatalf("List(1) = %+v", list)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
			t.Fatalf("log mode %v", fi.Mode())
		}
		if fi, _ := os.Stat(filepath.Join(s.dir, "history.db")); fi.Mode().Perm() != 0o600 {
			t.Fatalf("db mode %v", fi.Mode())
		}
		if fi, _ := os.Stat(filepath.Join(s.dir, "logs")); fi.Mode().Perm() != 0o700 {
			t.Fatalf("logs dir mode %v", fi.Mode())
		}
	}
}

func TestLogCap(t *testing.T) {
	s := openStore(t)
	r, err := s.Begin(Meta{})
	if err != nil {
		t.Fatal(err)
	}
	chunk := bytes.Repeat([]byte("x"), 64<<10)
	w := r.Output()
	for i := 0; i < 48; i++ { // 3 MiB
		n, err := w.Write(chunk)
		if n != len(chunk) || err != nil {
			t.Fatalf("write %d = %d, %v", i, n, err)
		}
	}
	r.Finish(0)
	p, _ := s.LogPath(r.ID)
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	const marker = "\n[log limit reached: 1 MiB]\n"
	if want := int64(1048576 + len(marker)); fi.Size() != want {
		t.Fatalf("size = %d, want %d", fi.Size(), want)
	}
	b, _ := os.ReadFile(p)
	if !bytes.HasSuffix(b, []byte(marker)) {
		t.Fatal("marker missing")
	}
}

func TestLogCapMidChunk(t *testing.T) {
	s := openStore(t)
	r, _ := s.Begin(Meta{})
	w := r.Output()
	big := bytes.Repeat([]byte("y"), 1048576-10)
	w.Write(big)
	n, err := w.Write(bytes.Repeat([]byte("z"), 100))
	if n != 100 || err != nil {
		t.Fatalf("write = %d, %v", n, err)
	}
	r.Finish(0)
	p, _ := s.LogPath(r.ID)
	b, _ := os.ReadFile(p)
	want := string(big) + "zzzzzzzzzz" + "\n[log limit reached: 1 MiB]\n"
	if string(b) != want {
		t.Fatalf("unexpected content, len %d", len(b))
	}
}

func TestBinaryOutput(t *testing.T) {
	s := openStore(t)
	r, _ := s.Begin(Meta{})
	data := []byte{0xff, 0xfe, 0x00, 0xc3, 0x28, 'a', 0x80}
	r.Output().Write(data)
	r.Finish(0)
	p, _ := s.LogPath(r.ID)
	if b, _ := os.ReadFile(p); !bytes.Equal(b, data) {
		t.Fatalf("log = %v", b)
	}
}

func TestPrune(t *testing.T) {
	s := openStore(t)
	now := time.Now()
	sec := func(t time.Time) float64 { return float64(t.UnixNano()) / 1e9 }
	mkLog := func(id string) {
		if err := os.WriteFile(filepath.Join(s.dir, "logs", id+".log"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	insert := func(id string, started time.Time, finished bool) {
		var ended any
		var code any
		if finished {
			ended, code = sec(started.Add(time.Second)), 0
		}
		if _, err := s.db.Exec(`INSERT INTO runs(id,project,branch,kind,source,started,ended,code,pid) VALUES(?,?,?,?,?,?,?,?,?)`,
			id, "p", "b", "verify", "git", sec(started), ended, code, 1); err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.Exec(`INSERT INTO events(run_id,at,check_id,status,reason) VALUES(?,?,?,?,?)`, id, sec(started), "c", "passed", ""); err != nil {
			t.Fatal(err)
		}
		mkLog(id)
	}
	// 311 recent finished + 5 older than 90 days, plus 1 unfinished old run.
	recent := map[string]int{}
	for i := 0; i < 311; i++ {
		id := fmt.Sprintf("recent%03d", i)
		recent[id] = i // i = age rank, 0 newest
		insert(id, now.Add(-time.Duration(i+1)*time.Minute), true)
	}
	for i := 0; i < 5; i++ {
		insert(fmt.Sprintf("old%d", i), now.Add(-100*24*time.Hour-time.Duration(i)*time.Hour), true)
	}
	insert("unfinished-old", now.Add(-200*24*time.Hour), false)

	r, err := s.Begin(Meta{Project: "cur"})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Finish(0); err != nil {
		t.Fatal(err)
	}

	// Finished runs now: 311 recent + current (newest) = 312 -> keep the 300 newest:
	// current + recent000..recent298. Old ones and recent299..310 go.
	var finished, unfinished int
	s.db.QueryRow(`SELECT count(*) FROM runs WHERE ended IS NOT NULL`).Scan(&finished)
	s.db.QueryRow(`SELECT count(*) FROM runs WHERE ended IS NULL`).Scan(&unfinished)
	if finished != 300 || unfinished != 1 {
		t.Fatalf("finished=%d unfinished=%d", finished, unfinished)
	}
	exists := func(id string) bool {
		var n int
		s.db.QueryRow(`SELECT count(*) FROM runs WHERE id=?`, id).Scan(&n)
		return n == 1
	}
	_, logErr := os.Stat(filepath.Join(s.dir, "logs", "unfinished-old.log"))
	if !exists("unfinished-old") || logErr != nil {
		t.Fatal("unfinished run or its log was deleted")
	}
	if !exists(r.ID) {
		t.Fatal("current run was pruned")
	}
	for id, rank := range recent {
		keep := rank < 299
		_, err := os.Stat(filepath.Join(s.dir, "logs", id+".log"))
		if exists(id) != keep || (err == nil) != keep {
			t.Fatalf("%s: keep=%v exists=%v logErr=%v", id, keep, exists(id), err)
		}
	}
	for i := 0; i < 5; i++ {
		id := fmt.Sprintf("old%d", i)
		if _, err := os.Stat(filepath.Join(s.dir, "logs", id+".log")); exists(id) || err == nil {
			t.Fatalf("%s survived", id)
		}
	}
	var orphans int
	s.db.QueryRow(`SELECT count(*) FROM events WHERE run_id NOT IN (SELECT id FROM runs)`).Scan(&orphans)
	if orphans != 0 {
		t.Fatalf("%d orphan events", orphans)
	}
	entries, _ := os.ReadDir(filepath.Join(s.dir, "logs"))
	if len(entries) != 301 {
		t.Fatalf("%d log files, want 301", len(entries))
	}
}

func TestBusyDatabase(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	other, err := sql.Open("sqlite", filepath.Join(dir, "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	conn, err := other.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(t.Context(), "BEGIN IMMEDIATE"); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(3 * time.Second)
		conn.ExecContext(t.Context(), "ROLLBACK")
	}()
	start := time.Now()
	r, err := s.Begin(Meta{Project: "x"})
	el := time.Since(start)
	if err == nil || r != nil {
		t.Fatalf("Begin must fail while the database is locked (r=%v err=%v)", r, err)
	}
	if el > 2500*time.Millisecond {
		t.Fatalf("Begin took %v", el)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "logs"))
	if len(entries) != 0 {
		t.Fatalf("failed Begin left %d log files", len(entries))
	}
}

func TestReadOnlyDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permissions differ on windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root ignores permissions")
	}
	ro := t.TempDir()
	if err := os.Chmod(ro, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(ro, 0o700) })
	if s, err := Open(filepath.Join(ro, "data")); err == nil {
		s.Close()
		t.Fatal("Open must fail in a read-only dir")
	}
}

func TestPassCache(t *testing.T) {
	s := openStore(t)
	if s.Passed("k") {
		t.Fatal("unknown key passed")
	}
	if err := s.MarkPassed("k"); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkPassed("k"); err != nil {
		t.Fatal(err)
	}
	if !s.Passed("k") || s.Passed("other") {
		t.Fatal("cache lookup wrong")
	}
	// old rows are ignored and pruned by Finish
	s.db.Exec(`UPDATE cache SET at=? WHERE key='k'`, float64(time.Now().Add(-31*24*time.Hour).Unix()))
	if s.Passed("k") {
		t.Fatal("expired key passed")
	}
	r, _ := s.Begin(Meta{})
	r.Finish(0)
	var n int
	s.db.QueryRow(`SELECT count(*) FROM cache`).Scan(&n)
	if n != 0 {
		t.Fatalf("cache rows after prune = %d", n)
	}
}

func TestSqliteDSN(t *testing.T) {
	const q = "?_pragma=busy_timeout%282000%29&_pragma=journal_mode%28WAL%29"
	cases := map[string]string{
		"C:/Users/me/AppData/Local/hugin-ci/history.db": "file:///C:/Users/me/AppData/Local/hugin-ci/history.db" + q,
		"/home/me/My Data/hugin-ci/history.db":          "file:///home/me/My%20Data/hugin-ci/history.db" + q,
	}
	for in, want := range cases {
		if got := sqliteDSN(in, false); got != want {
			t.Errorf("sqliteDSN(%q) = %q, want %q", in, got, want)
		}
	}
}
