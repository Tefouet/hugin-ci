package checks

import (
	"context"
	"io"
	"path/filepath"
)

func detectGo(root string) bool { return fileExists(filepath.Join(root, "go.mod")) }

func goTools(string) []string { return []string{"go"} }

// GoCoverFile is the Go coverage profile written under Workspace.Artifacts.
const GoCoverFile = "go.cover"

func runGo(ctx context.Context, root string, ws Workspace, out io.Writer) Outcome {
	test := []string{"test"}
	if ws.Artifacts != "" {
		test = append(test, "-coverprofile="+filepath.Join(ws.Artifacts, GoCoverFile))
	}
	test = append(test, "./...")
	return runSteps(ctx, []func(context.Context) Outcome{
		func(ctx context.Context) Outcome { return runCmd(ctx, root, out, 0, "go", "vet", "./...") },
		func(ctx context.Context) Outcome { return runCmd(ctx, root, out, 0, "go", test...) },
	})
}
