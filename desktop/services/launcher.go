package services

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/notify"
	"github.com/Tefouet/hugin-ci/internal/paths"
	"github.com/Tefouet/hugin-ci/internal/record"
)

type LaunchState struct {
	Active, Stopping bool
	RunID            string
	ExitCode         *int
	Output, Error    string
}

type launch struct {
	state     LaunchState
	process   *os.Process
	done      chan struct{}
	killTimer *time.Timer
}

type Launcher struct {
	cliPath  func() string
	env      []string
	notify   notify.Notifier
	onChange func()
	mu       sync.Mutex
	runs     map[string]*launch
	pending  map[*launch]struct{} // Includes exited children still delivering their notification.
}

func NewLauncher(cliPath func() string, env []string, notifier notify.Notifier, onChange func()) *Launcher {
	if onChange == nil {
		onChange = func() {}
	}
	return &Launcher{cliPath: cliPath, env: slices.Clone(env), notify: notifier, onChange: onChange,
		runs: make(map[string]*launch), pending: make(map[*launch]struct{})}
}

func (l *Launcher) State(root string) LaunchState {
	l.mu.Lock()
	defer l.mu.Unlock()
	if r := l.runs[root]; r != nil {
		s := r.state
		if s.ExitCode != nil {
			code := *s.ExitCode
			s.ExitCode = &code
		}
		return s
	}
	return LaunchState{}
}

func (l *Launcher) ActiveCount() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, r := range l.runs {
		if r.state.Active {
			n++
		}
	}
	return n
}

func (l *Launcher) Start(root string) error {
	l.mu.Lock()
	if r := l.runs[root]; r != nil && r.state.Active {
		l.mu.Unlock()
		return errors.New(i18n.T("app.err.active"))
	}
	r := &launch{}
	l.runs[root] = r
	err := l.start(root, r)
	if err != nil {
		r.state = LaunchState{Error: err.Error()}
	}
	l.mu.Unlock()
	l.onChange()
	return err
}

// Called with the launcher locked, so two callers cannot spawn for the same root.
func (l *Launcher) start(root string, r *launch) error {
	cli := l.cliPath()
	if cli == "" {
		return errors.New(i18n.T("app.err.nocli"))
	}
	// Only the child writes the ID. A private directory keeps its name reserved.
	dir, err := os.MkdirTemp("", "hugin-ci-launch-*")
	if err != nil {
		return errors.New(i18n.T("app.err.launch", err))
	}
	idFile := filepath.Join(dir, "run-id")
	cmd := exec.Command(cli, "verify", "--source", "app", "--id-file", idFile)
	cmd.Dir = root
	cmd.Env = l.env
	output := new(outputTail)
	cmd.Stdout, cmd.Stderr = output, output
	// A descendant may retain the pipe after verify exits.
	cmd.WaitDelay = 200 * time.Millisecond
	started := time.Now()
	if err := cmd.Start(); err != nil {
		os.Remove(dir)
		return errors.New(i18n.T("app.err.launch", err))
	}
	r.state.Active = true
	r.process = cmd.Process
	r.done = make(chan struct{})
	l.pending[r] = struct{}{}
	go l.wait(root, r, cmd, started, idFile, output)
	return nil
}

func (l *Launcher) wait(root string, r *launch, cmd *exec.Cmd, started time.Time, idFile string, output *outputTail) {
	_ = cmd.Wait()
	code := cmd.ProcessState.ExitCode()
	elapsed := time.Since(started)
	id, _ := os.ReadFile(idFile)
	os.Remove(idFile)
	os.Remove(filepath.Dir(idFile))
	state := LaunchState{RunID: strings.TrimSpace(string(id)), ExitCode: &code, Output: output.String()}
	if state.RunID == "" {
		state.Error = i18n.T("app.err.norunid")
	}
	l.mu.Lock()
	if r.killTimer != nil {
		r.killTimer.Stop()
	}
	r.state = state
	r.process = nil
	l.mu.Unlock()

	if state.RunID != "" && l.notify != nil {
		_ = l.notify.Notify(i18n.T("app.name"), resultMessage(root, state.RunID, code, elapsed))
	}
	l.mu.Lock()
	close(r.done)
	delete(l.pending, r)
	l.mu.Unlock()
	l.onChange()
}

func resultMessage(root, id string, code int, elapsed time.Duration) string {
	project := filepath.Base(root)
	result := "passed"
	if code != 0 {
		result = "failed"
	}
	if dir, err := paths.DataDir(); err == nil {
		if store, err := record.OpenReadOnly(dir); err == nil {
			defer store.Close()
			if row, err := store.Run(id); err == nil {
				project = row.Project
				result = row.State(record.PIDAlive)
				if !row.Ended.IsZero() {
					elapsed = row.Ended.Sub(row.Started)
				}
			}
		}
	}
	return i18n.T("app.notification.result", project, i18n.T("history.status."+result), elapsed.Round(100*time.Millisecond))
}

func (l *Launcher) Stop(root string) error {
	l.mu.Lock()
	err := stopLaunch(l.runs[root], false)
	l.mu.Unlock()
	if err == nil {
		l.onChange()
	}
	return err
}

func (l *Launcher) StopAll(timeout time.Duration) {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	l.mu.Lock()
	var waiting []chan struct{}
	for r := range l.pending {
		if r.state.Active {
			_ = stopLaunch(r, true)
		}
		waiting = append(waiting, r.done)
	}
	l.mu.Unlock()
	for _, done := range waiting {
		select {
		case <-done:
		case <-deadline.C:
			return
		}
	}
}

// os/exec serializes stdout and stderr writes when both use the same writer.
// The waiter takes the snapshot after cmd.Wait has finished copying both streams.
type outputTail struct {
	data       [64 << 10]byte
	next, size int
}

func (b *outputTail) Write(p []byte) (int, error) {
	n := len(p)
	if n >= len(b.data) {
		p = p[n-len(b.data):]
	}
	first := copy(b.data[b.next:], p)
	copy(b.data[:], p[first:])
	b.next = (b.next + len(p)) % len(b.data)
	b.size = min(b.size+len(p), len(b.data))
	return n, nil
}

func (b *outputTail) String() string {
	if b.size < len(b.data) {
		return string(b.data[:b.size])
	}
	return string(b.data[b.next:]) + string(b.data[:b.next])
}
