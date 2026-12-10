package act

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Tefouet/hugin-ci/internal/workflows"
)

// PortUse describes a host port a workflow publishes that something on this
// machine already holds: the job that publishes it would fail in "Set up job".
type PortUse struct {
	Port    string
	PID     int    // 0 when the owner is not visible (another user, Windows)
	Command string // the owner's process name, when visible
	Docker  bool   // the owner is Docker: a leftover container publishes it
	Stop    string // a command that frees the port, "" when the owner is unknown
	Inspect string // a command that shows who holds the port
}

// jobsWithCalls returns the selected jobs and, after each job that calls a
// local workflow, that workflow's jobs.
func (w Workflow) jobsWithCalls() []workflows.Job {
	var all []workflows.Job
	seen := map[string]bool{w.Name: true}
	var walk func(jobs []workflows.Job)
	walk = func(jobs []workflows.Job) {
		for _, job := range jobs {
			all = append(all, job)
			if name, ok := strings.CutPrefix(job.Uses, "./.github/workflows/"); ok && !seen[name] {
				seen[name] = true
				for _, f := range w.files {
					if f.Name == name {
						walk(f.Jobs)
					}
				}
			}
		}
	}
	walk(w.selectedJobs())
	return all
}

// HostPorts lists, sorted, the host ports the run's jobs publish.
func (w Workflow) HostPorts() []string {
	var ports []string
	for _, job := range w.jobsWithCalls() {
		ports = append(ports, job.HostPorts...)
	}
	slices.Sort(ports)
	return slices.Compact(ports)
}

// BusyPorts returns the ports that something on this machine already holds.
func BusyPorts(ctx context.Context, ports []string) []PortUse {
	return busyPorts(ctx, ports, portBusy, portOwner)
}

func busyPorts(ctx context.Context, ports []string, busy func(string) bool,
	owner func(context.Context, string) (int, string)) []PortUse {
	var uses []PortUse
	for _, port := range ports {
		if !busy(port) {
			continue
		}
		pid, command := owner(ctx, port)
		uses = append(uses, describeUse(port, pid, command, runtime.GOOS))
	}
	return uses
}

func describeUse(port string, pid int, command, goos string) PortUse {
	u := PortUse{Port: port, PID: pid, Command: command}
	lower := strings.ToLower(command)
	for _, name := range []string{"docker", "vpnkit", "orbstack", "colima", "lima"} {
		if strings.Contains(lower, name) {
			u.Docker = true
		}
	}
	if goos == "windows" {
		u.Inspect = "netstat -ano | findstr :" + port
	} else {
		u.Inspect = "lsof -nP -iTCP:" + port + " -sTCP:LISTEN"
	}
	switch {
	case u.Docker:
		u.Stop = "docker stop $(docker ps -q --filter publish=" + port + ")"
	case pid > 0 && goos == "windows":
		u.Stop = "taskkill /PID " + strconv.Itoa(pid)
	case pid > 0:
		u.Stop = "kill " + strconv.Itoa(pid)
	case goos != "windows":
		// Another user's process (a system service): only sudo shows it.
		u.Inspect = "sudo " + u.Inspect
	}
	return u
}

// portBusy reports whether something listens on the port: a connection
// succeeds, or binding it fails because the address is in use.
func portBusy(port string) bool {
	for _, host := range []string{"127.0.0.1", "::1"} {
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), 300*time.Millisecond)
		if err == nil {
			conn.Close()
			return true
		}
	}
	l, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return errors.Is(err, syscall.EADDRINUSE)
	}
	l.Close()
	return false
}

// portOwner asks lsof which process listens on the port.
func portOwner(ctx context.Context, port string) (int, string) {
	if runtime.GOOS == "windows" {
		return 0, ""
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, "lsof", "-nP", "-iTCP:"+port, "-sTCP:LISTEN", "-Fpc").Output()
	return parseLsof(out)
}

// parseLsof reads the first process of lsof's -Fpc output: "p<pid>" then
// "c<command>" lines.
func parseLsof(out []byte) (int, string) {
	pid, command := 0, ""
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "p") && pid == 0:
			pid, _ = strconv.Atoi(line[1:])
		case strings.HasPrefix(line, "c") && command == "":
			command = line[1:]
		}
		if pid != 0 && command != "" {
			break
		}
	}
	return pid, command
}

// Owner describes who holds the port, for a message: "postgres (PID 812)".
func (u PortUse) Owner() string {
	switch {
	case u.Docker:
		return fmt.Sprintf("Docker (%s)", u.Command)
	case u.Command != "" && u.PID > 0:
		return fmt.Sprintf("%s (PID %d)", u.Command, u.PID)
	case u.PID > 0:
		return fmt.Sprintf("PID %d", u.PID)
	}
	return "?"
}
