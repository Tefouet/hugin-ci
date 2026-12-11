package secrets

import (
	"bytes"
	"io"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/zricethezav/gitleaks/v8/detect"
)

// pieceLimit bounds the text the redactor holds: a longer line is passed on
// cut into pieces of this size, each redacted on its own. A secret that spans
// two pieces may be missed; that is the accepted limit.
const pieceLimit = 64 * 1024

// minEnvValue is the shortest environment value treated as a secret: shorter
// values ("1", "true") would replace ordinary words of the output.
const minEnvValue = 8

var secretEnvName = regexp.MustCompile(`(?i)(TOKEN|SECRET|PASSWORD|PASSWD|API_?KEY|PRIVATE_?KEY|CREDENTIALS?|AUTH)`)

var (
	keyBegin = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY( BLOCK)?-----`)
	keyEnd   = regexp.MustCompile(`-----END [A-Z0-9 ]*PRIVATE KEY( BLOCK)?-----`)
)

// EnvTarget is an environment variable whose value must not be shown.
type EnvTarget struct{ Name, Value string }

// EnvTargets returns, in order, the variables of environ whose name looks
// like a secret and whose value is at least 8 characters long.
func EnvTargets(environ []string) []EnvTarget {
	var out []EnvTarget
	for _, kv := range environ {
		name, value, ok := strings.Cut(kv, "=")
		if !ok || len(value) < minEnvValue || !secretEnvName.MatchString(name) {
			continue
		}
		if !strings.ContainsAny(value, "\r\n") {
			out = append(out, EnvTarget{name, value})
			continue
		}
		// Output is redacted line by line: a multi-line value (a JSON key
		// file, a certificate) is matched one line at a time.
		for _, line := range strings.Split(value, "\n") {
			if line = strings.TrimRight(line, "\r"); len(line) >= minEnvValue {
				out = append(out, EnvTarget{name, line})
			}
		}
	}
	return out
}

// Redactor is an io.Writer that cuts the stream into lines and replaces the
// secrets of each line before passing it on: the values of the given
// environment variables become REDACTED(<NAME>), Gitleaks matches become
// REDACTED, and the body of a private key block is replaced line by line.
// Write never fails, so a broken redactor never disturbs the process whose
// output it carries. Close writes the last partial line.
type Redactor struct {
	mu       sync.Mutex
	w        io.Writer
	env      []EnvTarget // longest value first
	detector *detect.Detector
	pending  []byte
	inKey    bool
}

// NewRedactor wraps w. root selects the repository's .gitleaks.toml and
// .gitleaksignore; when they cannot be loaded, only the environment values
// and private key blocks are redacted.
func NewRedactor(w io.Writer, root string, env []EnvTarget) *Redactor {
	sorted := slices.Clone(env)
	slices.SortStableFunc(sorted, func(a, b EnvTarget) int { return len(b.Value) - len(a.Value) })
	d, err := newDetector(root)
	if err != nil {
		d = nil
	}
	return &Redactor{w: w, env: sorted, detector: d}
}

func (r *Redactor) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := len(p)
	for len(p) > 0 {
		i := bytes.IndexByte(p, '\n')
		if i < 0 {
			r.pending = append(r.pending, p...)
			for len(r.pending) >= pieceLimit {
				r.emit(r.pending[:pieceLimit], "")
				r.pending = slices.Clone(r.pending[pieceLimit:])
			}
			break
		}
		r.pending = append(r.pending, p[:i]...)
		p = p[i+1:]
		// A line longer than pieceLimit is still cut into pieces.
		for len(r.pending) > pieceLimit {
			r.emit(r.pending[:pieceLimit], "")
			r.pending = r.pending[pieceLimit:]
		}
		line, eol := r.pending, "\n"
		if l := len(line); l > 0 && line[l-1] == '\r' {
			line, eol = line[:l-1], "\r\n"
		}
		r.emit(line, eol)
		r.pending = r.pending[:0]
	}
	return n, nil
}

// emit redacts one line or piece and writes it with its end of line.
func (r *Redactor) emit(b []byte, eol string) {
	_, _ = io.WriteString(r.w, r.redactLine(string(b))+eol)
}

// Line redacts one line, for callers that already cut the stream into lines.
func (r *Redactor) Line(s string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.redactLine(s)
}

func (r *Redactor) redactLine(s string) string {
	switch {
	case r.inKey && keyEnd.MatchString(s):
		r.inKey = false
	case r.inKey:
		return keyBodyRedacted(s)
	case keyBegin.MatchString(s) && !keyEnd.MatchString(s):
		r.inKey = true
	}
	for _, t := range r.env {
		s = strings.ReplaceAll(s, t.Value, "REDACTED("+t.Name+")")
	}
	if r.detector != nil && strings.TrimSpace(s) != "" {
		var targets []string
		for _, f := range r.detector.DetectString(s) {
			t := f.Secret
			if t == "" {
				t = f.Match
			}
			if t != "" {
				targets = append(targets, t)
			}
		}
		slices.SortFunc(targets, func(a, b string) int { return len(b) - len(a) })
		for _, t := range targets {
			s = strings.ReplaceAll(s, t, "REDACTED")
		}
	}
	return s
}

// keyBodyRedacted keeps the prefix of a key body line (an act job's
// "[build]   | ") and replaces the rest.
func keyBodyRedacted(s string) string {
	if i := strings.LastIndex(s, "| "); i >= 0 {
		return s[:i+2] + "REDACTED"
	}
	return "REDACTED"
}

// Close writes the pending partial line, redacted.
func (r *Redactor) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.pending) > 0 {
		r.emit(r.pending, "")
		r.pending = nil
	}
	return nil
}

// pendingLen is the number of bytes waiting for an end of line (tests).
func (r *Redactor) pendingLen() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.pending)
}
