package checks

import (
	"context"
	"io"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Tefouet/hugin-ci/internal/tests"
)

func detectGo(root string) bool { return fileExists(filepath.Join(root, "go.mod")) }

func goTools(string) []string { return []string{"go"} }

// GoCoverFile is the Go coverage profile written under Workspace.Artifacts.
const GoCoverFile = "go.cover"

func runGo(ctx context.Context, root string, ws Workspace, out io.Writer) Outcome {
	test := []string{"test"}
	collect := testSink(ctx) != nil
	if collect {
		test = append(test, "-json")
	}
	if ws.Artifacts != "" {
		test = append(test, "-coverprofile="+filepath.Join(ws.Artifacts, GoCoverFile))
	}
	test = append(test, "./...")
	var renderer *tests.GoRenderer
	o := runSteps(ctx, []func(context.Context) Outcome{
		func(ctx context.Context) Outcome { return runCmd(ctx, root, out, 0, "go", "vet", "./...") },
		func(ctx context.Context) Outcome {
			if !collect {
				return runCmd(ctx, root, out, 0, "go", test...)
			}
			// Render at the process boundary so step tails also contain plain text.
			o, _ := executeWith(ctx, root, out, 0, "go "+strings.Join(test, " "), func(cmd *exec.Cmd) {
				renderer = tests.NewGoRenderer(cmd.Stdout)
				cmd.Stdout, cmd.Stderr = renderer, renderer
			}, func(o Outcome, _ int) Outcome {
				// Flush unterminated diagnostics before executeWith snapshots the tail.
				if renderer != nil {
					renderer.Close()
				}
				return o
			}, "go", test...)
			return o
		},
	})
	if renderer != nil && o.Status != NotRun {
		r := TestReport{Check: "go", Reason: ReasonGoJSON}
		r.setResults(renderer.Results())
		reportTests(ctx, r)
	}
	return o
}
