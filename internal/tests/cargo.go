package tests

import (
	"bytes"
	"io"
	"path"
	"regexp"
	"strings"
	"sync"
)

var (
	cargoTestCount = regexp.MustCompile(`^running [0-9]+ tests?$`)
	cargoHash      = regexp.MustCompile(`-[[:xdigit:]]+$`)
)

// CargoCollector forwards cargo output and collects completed libtest outcomes.
type CargoCollector struct {
	mu      sync.Mutex
	out     io.Writer
	partial []byte
	binary  string
	results []Result
	sawRun  bool
}

func NewCargoCollector(w io.Writer) *CargoCollector {
	return &CargoCollector{out: w}
}

func (c *CargoCollector) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	n, err := c.out.Write(p)
	if n < len(p) && err == nil {
		err = io.ErrShortWrite
	}
	p = p[:n]
	for len(p) > 0 {
		line, rest, complete := bytes.Cut(p, []byte{'\n'})
		if !complete {
			c.partial = append(c.partial, line...)
			break
		}
		if len(c.partial) > 0 {
			line = append(c.partial, line...)
			c.partial = nil
		}
		c.parseLine(strings.TrimSuffix(string(line), "\r"))
		p = rest
	}
	return n, err
}

func (c *CargoCollector) parseLine(line string) {
	// Cargo indents its binary headers. Libtest prints its records at column zero.
	header := strings.TrimLeft(line, " \t")
	if strings.HasPrefix(header, "Running ") && strings.HasSuffix(header, ")") {
		if _, exe, ok := strings.Cut(strings.TrimSuffix(header, ")"), " ("); ok {
			base := path.Base(strings.ReplaceAll(exe, "\\", "/"))
			c.binary = cargoHash.ReplaceAllString(strings.TrimSuffix(base, path.Ext(base)), "")
		}
		return
	}
	if name, ok := strings.CutPrefix(header, "Doc-tests "); ok {
		c.binary = strings.TrimSpace(name)
		return
	}
	if cargoTestCount.MatchString(line) {
		c.sawRun = true
		return
	}
	if record, ok := strings.CutPrefix(line, "test "); ok {
		name, status, ok := strings.Cut(record, " ... ")
		if ok && name != "" && (status == "ok" || status == "FAILED") {
			if c.binary != "" {
				name = c.binary + "::" + name
			}
			c.results = append(c.results, Result{ID: name, Failed: status == "FAILED"})
		}
	}
}

// Results reports a snapshot and whether libtest announced a test count.
func (c *CargoCollector) Results() ([]Result, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// Separate workspace crates can have the same binary and test names.
	count := make(map[string]int, len(c.results))
	for _, r := range c.results {
		count[r.ID]++
	}
	var results []Result
	for _, r := range c.results {
		if count[r.ID] == 1 {
			results = append(results, r)
		}
	}
	return results, c.sawRun
}
