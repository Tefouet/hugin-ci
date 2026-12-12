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
	"slices"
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
	// Steps receives one StepLine per act line about a step (JSON lines).
	// Nil writes nothing.
	Steps io.Writer
	// Host runs the Linux and macOS jobs on this machine instead of in
	// Docker containers: faster, needs no Docker, but less faithful.
	Host bool
	// Job limits the run to this job and the jobs it needs; "" runs the
	// whole file.
	Job string
	// Redact, when set, removes the secrets of each act line before it is
	// printed or written to Steps.
	Redact func(string) string
	// Network "none" runs the job containers without network (act
	// --network none). Ignored in Host mode: there is no container.
	Network string
	// PackageCache mounts the package volume in the job containers
	// (PackageVolume). Ignored in Host mode.
	PackageCache bool

	files []workflows.File // the repository's workflows, for local calls
}

// SharedPorts lists the host ports that two jobs of the run would publish
// at once: GitHub gives each job its own machine, but act runs them side by
// side on one Docker. A matrix job counts once per variant, and the jobs of
// a locally called workflow count too.
func (w Workflow) SharedPorts() []string {
	owners := map[string]int{}
	for _, job := range w.jobsWithCalls() {
		for _, port := range slices.Compact(slices.Sorted(slices.Values(job.HostPorts))) {
			owners[port]++
			if job.Matrix {
				owners[port]++
			}
		}
	}
	var shared []string
	for port, n := range owners {
		if n > 1 {
			shared = append(shared, port)
		}
	}
	slices.Sort(shared)
	return shared
}

// Selection returns the IDs of the jobs the run covers, in file order: the
// Job plus its transitive needs, or every job when Job is empty. act -j
// plans the same set.
func (w Workflow) Selection() []string {
	return jobIDs(w.selectedJobs())
}

func jobIDs(jobs []workflows.Job) []string {
	var ids []string
	for _, job := range jobs {
		ids = append(ids, job.ID)
	}
	return ids
}

func (w Workflow) selectedJobs() []workflows.Job {
	if w.Job == "" {
		return w.Jobs
	}
	byID := map[string]workflows.Job{}
	for _, job := range w.Jobs {
		byID[job.ID] = job
	}
	want := map[string]bool{}
	var visit func(id string)
	visit = func(id string) {
		job, ok := byID[id]
		if !ok || want[id] {
			return
		}
		want[id] = true
		for _, need := range job.Needs {
			// workflows.Layout lowercases needs; match the same way.
			for _, other := range w.Jobs {
				if strings.EqualFold(other.ID, need) {
					visit(other.ID)
				}
			}
		}
	}
	visit(w.Job)
	var jobs []workflows.Job
	for _, job := range w.Jobs {
		if want[job.ID] {
			jobs = append(jobs, job)
		}
	}
	return jobs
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
			return Workflow{File: f, root: root, files: files}, nil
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
	selected := w.selectedJobs()
	tracker := NewTracker(jobIDs(selected))
	tracker.callers = callersOf(selected)
	started, lastError := false, ""
	for _, job := range selected {
		tracker.jobs[job.ID].matrix = job.Matrix
	}
	steps := newStepSink(w.Steps, selected)
	stream := &lineStream{emit: func(b []byte) {
		l := ParseLine(b)
		if w.Redact != nil {
			// Only the shown text: a JSON line shows its message, a text
			// line itself.
			if l.JSON {
				l.Msg = w.Redact(l.Msg)
			} else {
				l.Raw = w.Redact(l.Raw)
			}
		}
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
		if s, ok := l.stepLine(); ok {
			steps.write(s)
		}
		for _, c := range tracker.Feed(l) {
			onChange(c)
		}
	}}
	// An action already downloaded is reused instead of cloned again on each
	// run: fewer network failures, a faster start. A new ref still downloads.
	args := []string{event, "-W", ".github/workflows/" + w.Name, "--json", "--action-offline-mode"}
	home, _ := os.UserHomeDir()
	configDir, _ := os.UserConfigDir()
	if w.Host {
		args = append(args, hostArgs(selected)...)
	} else {
		args = append(args, platformArgs(w.root, home, configDir, os.Getenv("XDG_CONFIG_HOME"), fileExists)...)
		args = append(args, pullArgs(w.root, home, configDir, os.Getenv("XDG_CONFIG_HOME"), os.ReadFile)...)
		if w.Network == "none" {
			args = append(args, "--network", "none")
		}
		if w.PackageCache {
			args = append(args, packageCacheArgs(selected, w.root, home, configDir, os.Getenv("XDG_CONFIG_HOME"), os.ReadFile)...)
		}
		// Jobs that publish the same host port cannot run side by side.
		if ports := w.SharedPorts(); len(ports) > 0 {
			fmt.Fprintln(out, i18n.T("act.serial", strings.Join(ports, ", ")))
			args = append(args, "--concurrent-jobs", "1")
		}
	}
	if w.Job != "" {
		args = append(args, "-j", w.Job)
	}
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
// defaultPlatforms maps the GitHub runner labels to images pinned by digest,
// as "label=image@sha256:…".
var defaultPlatforms = func() []string {
	var ps []string
	for _, p := range ImagePins() {
		ps = append(ps, p.Label+"="+p.Image+"@"+p.Digest)
	}
	return ps
}()

// platformArgs maps the GitHub runners to images when act has no configuration.
// Without one act asks interactively and, with no terminal to answer, exits
// before running any job. An existing actrc keeps the user's own choice.
func platformArgs(root, home, configDir, xdg string, exists func(string) bool) []string {
	ps, _ := Platforms(root, home, configDir, xdg, exists)
	var args []string
	for _, p := range ps {
		args = append(args, "-P", p.Label+"="+p.Image)
	}
	return args
}

// hostArgs maps the runner labels to this machine ("-self-hosted" in act).
// Command-line platforms come after the actrc ones, so they win. Windows
// labels stay unmapped, as in Docker mode: a Windows job cannot run here.
// A label from an expression (a matrix "os") cannot be known in advance;
// the usual GitHub labels cover it.
func hostArgs(jobs []workflows.Job) []string {
	labels := []string{"ubuntu-latest", "ubuntu-24.04", "ubuntu-22.04", "ubuntu-20.04", "macos-latest"}
	for _, job := range jobs {
		for _, label := range job.RunsOn {
			if label != "" && !strings.Contains(label, "${{") && !slices.Contains(labels, label) {
				labels = append(labels, label)
			}
		}
	}
	var args []string
	for _, label := range labels {
		if !strings.HasPrefix(strings.ToLower(label), "windows") {
			args = append(args, "-P", label+"=-self-hosted")
		}
	}
	return args
}

// actrcPaths lists where act reads its configuration, project first.
func actrcPaths(root, home, configDir, xdg string) []string {
	paths := []string{filepath.Join(root, ".actrc")}
	for _, dir := range []string{xdg, configDir} {
		if dir != "" {
			paths = append(paths, filepath.Join(dir, "act", "actrc"))
		}
	}
	if home != "" {
		paths = append(paths, filepath.Join(home, ".actrc"), filepath.Join(home, ".config", "act", "actrc"))
	}
	return paths
}

// pullArgs keeps act on the local images. By default act pulls every image
// again on each run, which costs minutes with a large runner image; with
// --pull=false it still pulls an image that is missing. An actrc that sets
// the pull flag keeps the user's choice.
func pullArgs(root, home, configDir, xdg string, read func(string) ([]byte, error)) []string {
	if actrcSets(root, home, configDir, xdg, read, "--pull", "-p") {
		return nil
	}
	return []string{"--pull=false"}
}

// PackageVolume is the Docker volume that keeps the package managers' caches
// between workflow runs. It lives in Docker, built for Linux: nothing is
// written in the project or on the host disk.
const PackageVolume = "hugin-ci-packages"

const packageMount = "/var/cache/hugin-ci"

// packageEnv points each package manager at its folder of the volume.
var packageEnv = []string{
	"npm_config_cache=" + packageMount + "/npm",
	"npm_config_store_dir=" + packageMount + "/pnpm",
	"YARN_CACHE_FOLDER=" + packageMount + "/yarn",
	"GOMODCACHE=" + packageMount + "/go/mod",
	"GOCACHE=" + packageMount + "/go/build",
	"PIP_CACHE_DIR=" + packageMount + "/pip",
}

// packageCacheArgs mounts the package volume in the job containers and points
// the package managers at it, so a second run installs from it instead of
// the network. act passes --env to every job but ignores --container-options
// for a job with a container of its own: such a run gets nothing, rather than
// variables naming a folder its user may not create. A variable the workflow
// sets keeps its value. An actrc with its own images (which may run as
// another user than root) or container options keeps the user's setup.
func packageCacheArgs(jobs []workflows.Job, root, home, configDir, xdg string, read func(string) ([]byte, error)) []string {
	if actrcSets(root, home, configDir, xdg, read, "--container-options") {
		return nil
	}
	for _, image := range actrcValues(root, home, configDir, xdg, read, "-P", "--platform") {
		if strings.Contains(image, ":runner") {
			return nil
		}
	}
	set := map[string]bool{}
	for _, job := range jobs {
		if job.Container {
			return nil
		}
		for _, name := range job.Env {
			set[name] = true
		}
	}
	args := []string{"--container-options", "-v " + PackageVolume + ":" + packageMount}
	for _, env := range packageEnv {
		if name, _, _ := strings.Cut(env, "="); !set[name] {
			args = append(args, "--env", env)
		}
	}
	return args
}

// actrcSets tells whether an actrc act reads sets one of the flags.
func actrcSets(root, home, configDir, xdg string, read func(string) ([]byte, error), flags ...string) bool {
	for _, path := range actrcPaths(root, home, configDir, xdg) {
		b, err := read(path)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(b), "\n") {
			fields := strings.Fields(line)
			if len(fields) == 0 {
				continue
			}
			if name, _, _ := strings.Cut(fields[0], "="); slices.Contains(flags, name) {
				return true
			}
		}
	}
	return false
}

// actrcValues lists the values an actrc gives the flags, as "-P x=y",
// "-P=x=y" or "--platform x=y".
func actrcValues(root, home, configDir, xdg string, read func(string) ([]byte, error), flags ...string) []string {
	var values []string
	for _, path := range actrcPaths(root, home, configDir, xdg) {
		b, err := read(path)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(b), "\n") {
			fields := strings.Fields(line)
			if len(fields) == 0 {
				continue
			}
			name, value, inline := strings.Cut(fields[0], "=")
			if !slices.Contains(flags, name) {
				continue
			}
			if !inline && len(fields) > 1 {
				value = fields[1]
			}
			values = append(values, value)
		}
	}
	return values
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
