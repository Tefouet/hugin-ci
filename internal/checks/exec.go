package checks

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// killDelay bounds how long Wait lingers on output pipes held open by
// orphaned grandchildren after the process was killed.
const killDelay = 2 * time.Second

type checkTimeoutKey struct{}

// withCheckTimeout bounds a whole check (all its steps) by d and records d so
// a step can report it. d <= 0 means no deadline.
func withCheckTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if d <= 0 {
		return ctx, func() {}
	}
	ctx = context.WithValue(ctx, checkTimeoutKey{}, d)
	return context.WithTimeout(ctx, d)
}

// runCmd runs name with args in dir, streaming stdout and stderr to out
// after echoing the command line. A binary that is not on PATH gives NotRun,
// a non-zero exit or a timeout gives Failed. timeout <= 0 means no timeout of
// its own (ctx still applies).
func runCmd(ctx context.Context, dir string, out io.Writer, timeout time.Duration, name string, args ...string) Outcome {
	display := strings.Join(append([]string{name}, args...), " ")
	return execute(ctx, dir, out, timeout, display, name, args...)
}

// runShell runs one user-supplied command line through the platform shell:
// sh -c on unix, cmd /S /C on windows (see shellCommand).
func runShell(ctx context.Context, dir string, out io.Writer, timeout time.Duration, entry string) Outcome {
	name, args, prepare := shellCommand(entry)
	o, _ := executeWith(ctx, dir, out, timeout, entry, prepare, nil, name, args...)
	return o
}

// windowsCmdLine is the raw command line given to cmd.exe for entry. cmd.exe
// does not parse CommandLineToArgv escaping, so the entry is passed verbatim:
// with /S, cmd strips the outer quotes and runs the rest as typed.
func windowsCmdLine(entry string) string {
	return `cmd /S /C "` + entry + `"`
}

// repoSelectionVars are the variables Git exports to hooks that pin a git
// process to one repository. A check runs in the repository root already; if
// they leaked, a project test running git in a temp dir would act on the
// user's repository instead (e.g. GIT_DIR=.../.git/worktrees/wt in pre-push).
var repoSelectionVars = []string{
	"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_PREFIX", "GIT_COMMON_DIR",
	"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE",
}

// CleanEnv returns environ without the repository selection variables, for
// every external tool run on behalf of a check.
func CleanEnv(environ []string) []string { return checkEnv(environ) }

// checkEnv returns environ without the repository selection variables.
// Variable names are case-insensitive on windows.
func checkEnv(environ []string) []string {
	out := make([]string, 0, len(environ))
	for _, kv := range environ {
		name, _, _ := strings.Cut(kv, "=")
		if !isRepoSelectionVar(name) {
			out = append(out, kv)
		}
	}
	return out
}

func isRepoSelectionVar(name string) bool {
	for _, v := range repoSelectionVars {
		if name == v || (runtime.GOOS == "windows" && strings.EqualFold(name, v)) {
			return true
		}
	}
	return false
}

// StepResult is the result of one step of a check, reported under
// WithAllSteps. Step is the display command. Tail is at most the last
// tailLines lines of the step's own output, set only when Status is Failed.
type StepResult struct {
	Check    string
	Step     string
	Status   Status
	Reason   string
	Duration time.Duration
	Tail     string
}

const tailLines = 20

type (
	allStepsKey struct{}
	checkIDKey  struct{}
)

// WithAllSteps returns a context under which runSteps runs every step, even
// after a failure, and every step run through executeWith calls report once.
func WithAllSteps(ctx context.Context, report func(StepResult)) context.Context {
	return context.WithValue(ctx, allStepsKey{}, report)
}

func stepReporter(ctx context.Context) func(StepResult) {
	r, _ := ctx.Value(allStepsKey{}).(func(StepResult))
	return r
}

// withCheckID records the id of the check whose steps run under ctx.
func withCheckID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, checkIDKey{}, id)
}

func checkID(ctx context.Context) string {
	id, _ := ctx.Value(checkIDKey{}).(string)
	return id
}

// tailWriter forwards to w and keeps the last n lines written.
type tailWriter struct {
	w     io.Writer
	n     int
	mu    sync.Mutex
	lines []string
	part  string
}

func (t *tailWriter) Write(p []byte) (int, error) {
	t.mu.Lock()
	t.part += string(p)
	for {
		i := strings.IndexByte(t.part, '\n')
		if i < 0 {
			break
		}
		t.lines = append(t.lines, t.part[:i])
		t.part = t.part[i+1:]
		if len(t.lines) > t.n {
			t.lines = t.lines[1:]
		}
	}
	t.mu.Unlock()
	return t.w.Write(p)
}

func (t *tailWriter) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	lines := t.lines
	if t.part != "" {
		lines = append(append([]string(nil), lines...), t.part)
		if len(lines) > t.n {
			lines = lines[len(lines)-t.n:]
		}
	}
	return strings.Join(lines, "\n")
}

func execute(ctx context.Context, dir string, out io.Writer, timeout time.Duration, display, name string, args ...string) Outcome {
	o, _ := executeWith(ctx, dir, out, timeout, display, nil, nil, name, args...)
	return o
}

// executeWith runs the command; prepare, if not nil, adjusts it before start.
// refine, if not nil, may reinterpret the outcome from the exit code; the
// step is reported with the refined outcome.
// It also returns the exit code of a process that exited on its own with a
// non-zero code, and -1 otherwise.
func executeWith(ctx context.Context, dir string, out io.Writer, timeout time.Duration, display string, prepare func(*exec.Cmd), refine func(Outcome, int) Outcome, name string, args ...string) (Outcome, int) {
	report := stepReporter(ctx)
	if report == nil {
		o, code := executeStep(ctx, dir, out, out, timeout, display, prepare, name, args...)
		if refine != nil {
			o = refine(o, code)
		}
		return o, code
	}
	tail := &tailWriter{w: out, n: tailLines}
	start := time.Now()
	o, code := executeStep(ctx, dir, out, tail, timeout, display, prepare, name, args...)
	if refine != nil {
		o = refine(o, code)
	}
	r := StepResult{Check: checkID(ctx), Step: display, Status: o.Status, Reason: o.Reason, Duration: max(time.Since(start), time.Nanosecond)}
	if o.Status == Failed {
		r.Tail = tail.String()
	}
	report(r)
	return o, code
}

func executeStep(ctx context.Context, dir string, echo, out io.Writer, timeout time.Duration, display string, prepare func(*exec.Cmd), name string, args ...string) (Outcome, int) {
	path, err := exec.LookPath(name)
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return Outcome{NotRun, i18n.T("checks.err.notfound", name)}, -1
		}
		return Outcome{Failed, i18n.T("checks.err.start", name, err)}, -1
	}
	parent := ctx
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	fmt.Fprintf(echo, "$ %s\n", display)
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = dir
	cmd.Env = checkEnv(os.Environ())
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.WaitDelay = killDelay
	killTree(cmd)
	if prepare != nil {
		prepare(cmd)
	}
	err = cmd.Run()
	switch {
	case err == nil:
		return Outcome{Status: Passed}, -1
	case errors.Is(parent.Err(), context.DeadlineExceeded):
		// The check-level deadline expired.
		d, _ := parent.Value(checkTimeoutKey{}).(time.Duration)
		return Outcome{Failed, i18n.T("checks.err.timeout", d)}, -1
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return Outcome{Failed, i18n.T("checks.err.timeout", timeout)}, -1
	case ctx.Err() != nil:
		return Outcome{Failed, i18n.T("checks.err.canceled")}, -1
	default:
		code := -1
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		}
		return Outcome{Failed, i18n.T("checks.err.failed", display, err)}, code
	}
}

// IsInterrupted reports whether a failed command was timed out or canceled.
func IsInterrupted(o Outcome) bool {
	if o.Status != Failed {
		return false
	}
	if o.Reason == i18n.T("checks.err.canceled") {
		return true
	}
	duration, ok := strings.CutPrefix(o.Reason, i18n.T("checks.err.timeout", ""))
	if !ok {
		return false
	}
	_, err := time.ParseDuration(duration)
	return err == nil
}

// runSteps runs steps in order. It stops at the first Failed step. A NotRun
// step does not stop the sequence (a later step may still fail), but unless
// something failed the whole check is NotRun with the first such reason.
// A pass keeps the first reason given by a passing step.
func runSteps(ctx context.Context, steps []func(context.Context) Outcome) Outcome {
	var notRun, firstFail *Outcome
	passed := Outcome{Status: Passed}
	for _, step := range steps {
		o := step(ctx)
		switch o.Status {
		case Failed:
			if stepReporter(ctx) == nil {
				return o
			}
			if firstFail == nil {
				firstFail = &o
			}
		case NotRun:
			if notRun == nil {
				notRun = &o
			}
		case Passed:
			if passed.Reason == "" {
				passed.Reason = o.Reason
			}
		}
	}
	if firstFail != nil {
		return *firstFail
	}
	if notRun != nil {
		return *notRun
	}
	return passed
}
