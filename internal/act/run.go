package act

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/workflows"
)

// Workflow holds the same job declarations for planning and progress reporting.
type Workflow struct {
	workflows.File
	root string
}

func LoadWorkflow(root, file string) (Workflow, error) {
	if file == "" || strings.ContainsAny(file, `/\`) {
		return Workflow{}, errors.New(i18n.T("act.err.file", file))
	}
	files, err := workflows.Describe(root)
	if err != nil {
		return Workflow{}, errors.New(i18n.T("act.err.read", err))
	}
	for _, f := range files {
		if f.Name == file {
			return Workflow{File: f, root: root}, nil
		}
	}
	return Workflow{}, errors.New(i18n.T("act.err.file", file))
}

// Preflight returns the translation key for the first missing prerequisite.
func Preflight(ctx context.Context, lookPath func(string) (string, error), docker func(context.Context) error) (string, bool) {
	if _, err := lookPath("act"); err != nil {
		return "act.reason.missing", false
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := docker(ctx); err != nil || ctx.Err() != nil {
		return "act.reason.docker", false
	}
	return "", true
}

func Run(ctx context.Context, root, file, event string, out io.Writer, onChange func(Change)) (int, error) {
	w, err := LoadWorkflow(root, file)
	if err != nil {
		return 1, err
	}
	return w.Run(ctx, event, out, onChange)
}

func (w Workflow) Run(ctx context.Context, event string, out io.Writer, onChange func(Change)) (int, error) {
	var ids []string
	for _, job := range w.Jobs {
		ids = append(ids, job.ID)
	}
	tracker := NewTracker(ids)
	started, lastError := false, ""
	for _, job := range w.Jobs {
		tracker.jobs[job.ID].matrix = job.Matrix
	}
	stream := &lineStream{emit: func(b []byte) {
		l := ParseLine(b)
		if l.JobID != "" {
			started = true
		}
		if msg := errorMessage(l); msg != "" {
			lastError = msg
		}
		switch {
		case !l.JSON:
			fmt.Fprintln(out, l.Raw)
		case l.Msg == "":
		case l.JobID == "":
			fmt.Fprintln(out, l.Msg)
		default:
			fmt.Fprintf(out, "[%s] %s\n", l.JobID, l.Msg)
		}
		for _, c := range tracker.Feed(l) {
			onChange(c)
		}
	}}
	args := []string{event, "-W", ".github/workflows/" + w.Name, "--json"}
	home, _ := os.UserHomeDir()
	configDir, _ := os.UserConfigDir()
	args = append(args, platformArgs(w.root, home, configDir, os.Getenv("XDG_CONFIG_HOME"), fileExists)...)
	cmd := exec.Command("act", args...)
	cmd.Dir = w.root
	cmd.Env = checks.CleanEnv(os.Environ())
	cmd.Stdout, cmd.Stderr = stream, stream // one pipe preserves interleaved log order
	prepareProcess(cmd)
	// A descendant outside the group may keep the pipe open after act exits.
	cmd.WaitDelay = 2 * time.Second
	code, err := runProcess(ctx, cmd)
	stream.flush()
	why := ""
	switch {
	case ctx.Err() != nil:
		why = "act.reason.canceled"
	case code != 0 && !started:
		// Say why in the log: otherwise every job only reads "not run".
		why = "act.reason.stopped"
		if lastError != "" {
			fmt.Fprintln(out, "✗ "+i18n.T("act.stopped", lastError))
		} else {
			fmt.Fprintln(out, "✗ "+i18n.T(why))
		}
	}
	for _, c := range tracker.Finish(code, why) {
		onChange(c)
	}
	return code, err
}

// errorMessage returns the message of an act error or fatal log entry.
func errorMessage(l Line) string {
	if l.JSON {
		if l.Level == "error" || l.Level == "fatal" {
			return l.Msg
		}
		return ""
	}
	for _, level := range []string{"level=fatal", "level=error"} {
		if i := strings.Index(l.Raw, level); i >= 0 {
			rest := l.Raw[i+len(level):]
			if _, msg, found := strings.Cut(rest, "msg="); found {
				return strings.Trim(strings.TrimSpace(msg), `"`)
			}
			return strings.TrimSpace(rest)
		}
	}
	return ""
}

// defaultPlatforms are the images of act's "Medium" first-run choice.
var defaultPlatforms = []string{
	"ubuntu-latest=catthehacker/ubuntu:act-latest",
	"ubuntu-24.04=catthehacker/ubuntu:act-24.04",
	"ubuntu-22.04=catthehacker/ubuntu:act-22.04",
	"ubuntu-20.04=catthehacker/ubuntu:act-20.04",
}

// platformArgs maps the GitHub runners to images when act has no configuration.
// Without one act asks interactively and, with no terminal to answer, exits
// before running any job. An existing actrc keeps the user's own choice.
func platformArgs(root, home, configDir, xdg string, exists func(string) bool) []string {
	candidates := []string{filepath.Join(root, ".actrc")}
	for _, dir := range []string{xdg, configDir} {
		if dir != "" {
			candidates = append(candidates, filepath.Join(dir, "act", "actrc"))
		}
	}
	if home != "" {
		candidates = append(candidates, filepath.Join(home, ".actrc"), filepath.Join(home, ".config", "act", "actrc"))
	}
	for _, path := range candidates {
		if exists(path) {
			return nil
		}
	}
	var args []string
	for _, platform := range defaultPlatforms {
		args = append(args, "-P", platform)
	}
	return args
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func runProcess(ctx context.Context, cmd *exec.Cmd) (int, error) {
	if err := ctx.Err(); err != nil {
		return 1, err
	}
	if err := cmd.Start(); err != nil {
		return 1, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-ctx.Done():
		stopProcess(cmd)
		<-done
		return 1, ctx.Err()
	case err := <-done:
		if ctx.Err() != nil {
			stopProcess(cmd)
			return 1, ctx.Err()
		}
		var exit *exec.ExitError
		switch {
		case err == nil:
			return 0, nil
		case errors.As(err, &exit):
			return exit.ExitCode(), nil
		default:
			return 1, err
		}
	}
}

// lineStream retains only a bounded prefix while draining the entire line.
// os/exec serializes writes when stdout and stderr share this writer.
type lineStream struct {
	buf  []byte
	emit func([]byte)
}

func (s *lineStream) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		part, rest, newline := bytes.Cut(p, []byte{'\n'})
		s.buf = append(s.buf, part[:min(len(part), lineLimit-len(s.buf))]...)
		if newline {
			s.emit(bytes.TrimSuffix(s.buf, []byte{'\r'}))
			s.buf = s.buf[:0]
		}
		p = rest
	}
	return n, nil
}

func (s *lineStream) flush() {
	if len(s.buf) > 0 {
		s.emit(s.buf)
	}
}
