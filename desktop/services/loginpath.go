package services

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

func CLIPath(settings string, lookPath func(string) (string, error)) string {
	if filepath.IsAbs(settings) {
		return settings
	}
	path, err := lookPath("hugin-ci")
	if err != nil {
		return ""
	}
	return path
}

func LoginPATH(shell string, timeout time.Duration) (string, bool) {
	if shell == "" || runtime.GOOS == "windows" {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, shell, "-l", "-c", `printf %s "$PATH"`)
	// A background process from a login script may inherit the output pipe.
	cmd.WaitDelay = 100 * time.Millisecond
	out, err := cmd.Output()
	path := string(out)
	if err != nil || path == "" || strings.ContainsAny(path, "\x00\r\n") {
		return "", false
	}
	return path, true
}

func ChildEnv(base []string, loginPath string, ok bool, home string) []string {
	if runtime.GOOS == "windows" {
		return slices.Clone(base)
	}
	env := make([]string, 0, len(base)+1)
	var path string
	for _, entry := range base {
		if value, found := strings.CutPrefix(entry, "PATH="); found {
			path = value
		} else {
			env = append(env, entry)
		}
	}
	if ok {
		path = loginPath
	}
	// The usual install directories come last, even after a login PATH: a
	// login shell reads ~/.zprofile but not ~/.zshrc, where many users add
	// ~/go/bin, the default target of `go install`, or ~/.local/bin, where
	// pipx and uv put lizard and vulture.
	paths := filepath.SplitList(path)
	extras := []string{"/opt/homebrew/bin", "/usr/local/bin"}
	if home != "" {
		extras = append(extras, filepath.Join(home, "go", "bin"), filepath.Join(home, ".cargo", "bin"), filepath.Join(home, ".local", "bin"))
	}
	for _, dir := range extras {
		if !slices.Contains(paths, dir) {
			paths = append(paths, dir)
		}
	}
	return append(env, "PATH="+strings.Join(paths, string(os.PathListSeparator)))
}
