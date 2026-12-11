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
	"github.com/Tefouet/hugin-ci/internal/security"
)

type LaunchKind string

const (
	LaunchVerify LaunchKind = "verify"
	LaunchAct    LaunchKind = "act"
	LaunchScan   LaunchKind = "scan"
)

// SecurityArg is the extra scan argument that includes the security part.
const SecurityArg = "--security"

// OfflineArg, as the 5th act argument, runs the jobs without network.
const OfflineArg = "offline"

type LaunchState struct {
	Kind             LaunchKind
	File             string // The selected workflow for an act launch.
	Job              string // The one job an act launch runs, "" for the whole workflow.
	ScanID           string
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
	// A scan's progress file while it runs, and its last reading.
	progressFile string
	progress     ScanProgressView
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

func (l *Launcher) Start(root string, kind LaunchKind, args ...string) error {
	l.mu.Lock()
	if r := l.runs[root]; r != nil && r.state.Active {
		l.mu.Unlock()
		return errors.New(i18n.T("app.err.active"))
	}
	r := &launch{state: LaunchState{Kind: kind}}
	l.runs[root] = r
	err := l.start(root, r, args)
	if err != nil {
		r.state.Error = err.Error()
	}
	l.mu.Unlock()
	l.onChange()
	return err
}

// Called with the launcher locked, so two callers cannot spawn for the same root.
func (l *Launcher) start(root string, r *launch, args []string) error {
	cli := l.cliPath()
	if cli == "" {
		return errors.New(i18n.T("app.err.nocli"))
	}
	var command []string
	switch r.state.Kind {
	case LaunchAct:
		// file, event and, optionally, the runner ("host" runs without Docker,
		// "" is the default), the one job to run, and OfflineArg to run the
		// jobs without network.
		if len(args) < 2 || len(args) > 5 || (len(args) == 5 && args[4] != OfflineArg && args[4] != "") {
			return errors.New(i18n.T("app.err.launchargs"))
		}
		r.state.File = args[0]
		command = []string{"act", "--event", args[1], "--source", "app"}
		if len(args) >= 3 && args[2] == RunnerHost {
			command = append(command, "--runner", RunnerHost)
		}
		if len(args) >= 4 && args[3] != "" {
			r.state.Job = args[3]
			command = append(command, "--job", args[3])
		}
		if len(args) == 5 && args[4] == OfflineArg {
			command = append(command, "--offline")
		}
	case LaunchScan:
		// Optionally, the profile ("" keeps the project's scan.profile), then
		// "--security" to include the security part.
		if len(args) > 2 || (len(args) == 2 && args[1] != SecurityArg) {
			return errors.New(i18n.T("app.err.launchargs"))
		}
		command = []string{string(r.state.Kind)}
		if len(args) >= 1 && args[0] != "" {
			command = append(command, "--profile", args[0])
		}
		if len(args) == 2 {
			command = append(command, SecurityArg)
		}
	case LaunchVerify:
		if len(args) != 0 {
			return errors.New(i18n.T("app.err.launchargs"))
		}
		command = []string{string(r.state.Kind), "--source", "app"}
	default:
		return errors.New(i18n.T("app.err.launchargs"))
	}
	// Only the child writes the ID. A private directory keeps its name reserved.
	dir, err := os.MkdirTemp("", "hugin-ci-launch-*")
	if err != nil {
		return errors.New(i18n.T("app.err.launch", err))
	}
	idFile := filepath.Join(dir, "run-id")
	command = append(command, "--id-file", idFile)
	if r.state.Kind == LaunchScan {
		r.progressFile = filepath.Join(dir, ProgressFileName)
		command = append(command, "--progress-file", r.progressFile)
	}
	if r.state.Kind == LaunchAct {
		// A workflow filename can begin with a dash.
		command = append(command, "--", r.state.File)
	}
	cmd := exec.Command(cli, command...)
	cmd.Dir = root
	// The CLI writes its messages and the scan report in the window's language,
	// not in the one the app inherited from its launcher (often English).
	cmd.Env = append(slices.Clone(l.env), i18n.EnvVar+"="+i18n.Lang())
	output := new(outputTail)
	cmd.Stdout, cmd.Stderr = output, output
	// A descendant may retain the pipe after the CLI exits.
	cmd.WaitDelay = 200 * time.Millisecond
	started := time.Now()
	if err := cmd.Start(); err != nil {
		os.Remove(dir)
		r.progressFile = ""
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
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	id := l.pollID(r, idFile, exited)
	code := cmd.ProcessState.ExitCode()
	elapsed := time.Since(started)
	var progress ScanProgressView
	if r.progressFile != "" {
		progress = readProgress(r.progressFile).finish(time.Now())
		os.Remove(r.progressFile)
	}
	os.Remove(idFile)
	os.Remove(filepath.Dir(idFile))

	l.mu.Lock()
	if r.killTimer != nil {
		r.killTimer.Stop()
	}
	r.process = nil
	if r.progressFile != "" {
		r.progress, r.progressFile = progress, ""
	}
	r.state.Active, r.state.Stopping = false, false
	r.state.ExitCode, r.state.Output = &code, output.String()
	r.state.setID(id)
	if id == "" {
		if r.state.Kind == LaunchScan {
			r.state.Error = i18n.T("app.err.noscanid")
		} else {
			r.state.Error = i18n.T("app.err.norunid")
		}
	}
	state := r.state
	l.mu.Unlock()
	if id != "" && l.notify != nil {
		_ = l.notify.Notify(i18n.T("app.name"), resultMessage(root, state, code, elapsed))
	}
	l.mu.Lock()
	close(r.done)
	delete(l.pending, r)
	l.mu.Unlock()
	l.onChange()
}

func (s *LaunchState) setID(id string) {
	if s.Kind == LaunchScan {
		s.ScanID = id
	} else {
		s.RunID = id
	}
}

// An ID is published atomically by the CLI. Read once more on exit for
// children that finished between ticks.
func (l *Launcher) pollID(r *launch, path string, exited <-chan struct{}) string {
	read := func() string {
		b, _ := os.ReadFile(path)
		return strings.TrimSpace(string(b))
	}
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-exited:
			return read()
		case <-ticker.C:
			id := read()
			if id == "" {
				continue
			}
			l.mu.Lock()
			r.state.setID(id)
			l.mu.Unlock()
			l.onChange()
			ticker.Stop()
			<-exited
			return id
		}
	}
}

func resultMessage(root string, state LaunchState, code int, elapsed time.Duration) string {
	project := filepath.Base(root)
	var store *record.Store
	if dir, err := paths.DataDir(); err == nil {
		store, _ = record.OpenReadOnly(dir)
	}
	if store != nil {
		defer store.Close()
	}
	if state.Kind == LaunchScan {
		message := i18n.T("app.notification.scandone", project)
		if store != nil {
			if row, err := store.Scan(state.ScanID); err == nil {
				if row.Score != nil {
					message = i18n.T("app.notification.score", project, *row.Score)
				}
				if n := newSevere(readSecurity(row.JSONPath)); n > 0 {
					message += " · " + i18n.T("app.notification.newsecurity", n)
				}
			}
		}
		return message
	}

	result := "passed"
	if code != 0 {
		result = "failed"
	}
	if store != nil {
		if row, err := store.Run(state.RunID); err == nil {
			project = row.Project
			result = row.State(record.PIDAlive)
			if !row.Ended.IsZero() {
				elapsed = row.Ended.Sub(row.Started)
			}
		}
	}
	var first string
	if store != nil && result == "failed" {
		if row, err := store.Run(state.RunID); err == nil {
			first = runFailure(store, row, root).First()
		}
	}
	status := i18n.T("history.status." + result)
	duration := elapsed.Round(100 * time.Millisecond)
	message := i18n.T("app.notification.result", project, status, duration)
	if state.Kind == LaunchAct {
		file := state.File
		if state.Job != "" {
			file = i18n.T("app.launch.job", file, state.Job)
		}
		message = i18n.T("app.notification.act", project, file, status, duration)
	}
	if first == "" {
		return message
	}
	message += i18n.T("notify.failure.suffix", first)
	if r := []rune(message); len(r) > notificationMax {
		message = string(r[:notificationMax])
	}
	return message
}

// notificationMax is the longest notification body, in characters.
const notificationMax = 120

// newSevere counts the new high and critical findings that are not accepted.
func newSevere(r *security.Result) int {
	if r == nil {
		return 0
	}
	n := 0
	for _, f := range r.Findings {
		if f.New && f.Status == "" && f.Severity.Rank() >= security.High.Rank() {
			n++
		}
	}
	return n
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
