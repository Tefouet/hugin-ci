package tui

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"time"
)

// execLauncher starts hugin-ci itself (or exe, in tests).
type execLauncher struct{ exe string }

// NewLauncher starts the running hugin-ci executable.
func NewLauncher() Launcher { return execLauncher{} }

type execProc struct {
	cmd   *exec.Cmd
	lines chan string
	done  chan int
}

func (l execLauncher) Start(_ context.Context, dir string, args []string) (Proc, error) {
	exe := l.exe
	if exe == "" {
		var err error
		if exe, err = os.Executable(); err != nil {
			return nil, err
		}
	}
	pr, pw := io.Pipe()
	cmd := exec.Command(exe, args...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, pw, pw
	// Children that outlive a killed run must not hold its output open.
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		pw.Close()
		return nil, err
	}
	p := &execProc{cmd: cmd, lines: make(chan string, 256), done: make(chan int, 1)}
	read := make(chan struct{})
	go func() {
		defer close(read)
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			p.lines <- sc.Text()
		}
		_, _ = io.Copy(io.Discard, pr) // a too long line: keep draining
	}()
	go func() {
		err := cmd.Wait()
		pw.Close()
		<-read
		close(p.lines)
		code := 0
		var exit *exec.ExitError
		switch {
		case errors.As(err, &exit):
			code = exit.ExitCode()
		case err != nil:
			code = 1
		}
		p.done <- code
	}()
	return p, nil
}

func (p *execProc) Lines() <-chan string { return p.lines }
func (p *execProc) Done() <-chan int     { return p.done }
func (p *execProc) Kill() error          { return p.cmd.Process.Kill() }

// Interrupt asks the run to stop; Windows has no interrupt signal to send.
func (p *execProc) Interrupt() error {
	if runtime.GOOS == "windows" {
		return p.Kill()
	}
	return p.cmd.Process.Signal(os.Interrupt)
}
