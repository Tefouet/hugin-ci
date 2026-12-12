package hook

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/failsum"
	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// argsAct makes the harness's fake act write its arguments to a file and
// returns that file.
func argsAct(t *testing.T) string {
	t.Helper()
	bin, err := exec.LookPath("act")
	if err != nil {
		t.Fatal(err)
	}
	args := filepath.Join(t.TempDir(), "args")
	fakeTool(t, filepath.Dir(bin), "act", `[ "$1" = --version ] && exit 0
echo "$@" > '`+args+`'
exit 0
`)
	return args
}

func TestActOfflineHostRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX scripts")
	}
	h := actJobHarness(t, jobsWorkflow)
	args := argsAct(t)
	h.env.ActHost, h.env.ActOffline = true, true
	if code := Act(context.Background(), h.env, "ci.yml", "push", ""); code != 2 {
		t.Fatalf("code %d\n%s%s", code, h.stdout, h.stderr)
	}
	want := i18n.T("act.reason.nonetworkhost")
	got := eventReasons(t, h.env.DataDir)
	for _, id := range []string{"build", "test", "deploy", "lint"} {
		if !slices.Contains(got, id+":not_run:"+want) {
			t.Errorf("%s not refused: %v", id, got)
		}
	}
	if _, err := os.Stat(args); err == nil {
		t.Error("act was started")
	}
}

func TestActOfflineFlag(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX scripts")
	}
	h := actJobHarness(t, jobsWorkflow)
	args := argsAct(t)
	t.Setenv("HOME", t.TempDir())
	h.env.ActOffline = true
	Act(context.Background(), h.env, "ci.yml", "push", "")
	data, _ := os.ReadFile(args)
	if !strings.Contains(string(data), "--network none") {
		t.Fatalf("act args %q", data)
	}
	first, _, _ := strings.Cut(runLog(t, h.env.DataDir), "\n")
	if first != i18n.T("act.network.none") {
		t.Fatalf("first log line %q", first)
	}
	if p := provenanceOf(t, h.env.DataDir); p.Info.Network != "none" {
		t.Fatalf("network %+v", p.Info)
	}
}

func TestActNetworkFromConfig(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX scripts")
	}
	h := actJobHarness(t, jobsWorkflow)
	args := argsAct(t)
	t.Setenv("HOME", t.TempDir())
	if err := os.WriteFile(filepath.Join(h.env.Dir, ".hugin-ci.yml"), []byte("lang: fr\nact:\n  network: none\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	Act(context.Background(), h.env, "ci.yml", "push", "")
	if data, _ := os.ReadFile(args); !strings.Contains(string(data), "--network none") {
		t.Fatalf("act args %q", data)
	}
}

func TestWriteFailureHint(t *testing.T) {
	var b strings.Builder
	writeFailure(&b, failsum.Summary{
		Units: []failsum.Unit{{Kind: "job", Name: "build", Job: "build", StepIndex: -1, Lines: []failsum.Line{{Text: "getaddrinfo ENOTFOUND"}}}},
		Hint:  "network was cut",
	})
	if !strings.HasSuffix(b.String(), "network was cut\n") {
		t.Fatalf("%q", b.String())
	}
}

func TestActOfflineRefusesJobsWithTheirOwnNetwork(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX scripts")
	}
	for name, extra := range map[string]string{
		"services": "    services:\n      db:\n        image: postgres\n",
		"options":  "    container:\n      image: node:20\n      options: --network host\n",
	} {
		t.Run(name, func(t *testing.T) {
			wf := strings.Replace(jobsWorkflow, "  build:\n    runs-on: linux\n", "  build:\n    runs-on: linux\n"+extra, 1)
			h := actJobHarness(t, wf)
			args := argsAct(t)
			h.env.ActOffline = true
			if code := Act(context.Background(), h.env, "ci.yml", "push", "deploy"); code != 2 {
				t.Fatalf("code %d\n%s%s", code, h.stdout, h.stderr)
			}
			if _, err := os.Stat(args); err == nil {
				t.Fatal("act was started")
			}
			want := i18n.T("act.reason.ownnetwork", "build")
			if got := eventReasons(t, h.env.DataDir); !slices.Contains(got, "deploy:not_run:"+want) {
				t.Fatalf("events %v", got)
			}
		})
	}
	// lint keeps its network but is not selected: the run goes on.
	wf := strings.Replace(jobsWorkflow, "  lint:\n    runs-on: linux\n", "  lint:\n    runs-on: linux\n    services:\n      db:\n        image: postgres\n", 1)
	h := actJobHarness(t, wf)
	args := argsAct(t)
	t.Setenv("HOME", t.TempDir())
	h.env.ActOffline = true
	Act(context.Background(), h.env, "ci.yml", "push", "deploy")
	if _, err := os.Stat(args); err != nil {
		t.Fatal("act was not started for a selection without such a job")
	}
}

func TestActPackageCache(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX scripts")
	}
	for _, c := range []struct {
		name   string
		host   bool
		config string
		want   bool
	}{
		{"docker", false, "", true},
		{"host", true, "", false},
		{"config off", false, "act:\n  package_cache: false\n", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := actJobHarness(t, jobsWorkflow)
			args := argsAct(t)
			t.Setenv("HOME", t.TempDir())
			if err := os.WriteFile(filepath.Join(h.env.Dir, ".hugin-ci.yml"), []byte("lang: fr\n"+c.config), 0o644); err != nil {
				t.Fatal(err)
			}
			h.env.ActHost = c.host
			Act(context.Background(), h.env, "ci.yml", "push", "")
			data, _ := os.ReadFile(args)
			if got := strings.Contains(string(data), "hugin-ci-packages"); got != c.want {
				t.Fatalf("package volume in act args = %v, want %v: %q", got, c.want, data)
			}
		})
	}
}
