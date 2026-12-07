package checks

import (
	"context"
	"io"
	"path/filepath"
)

func detectGo(root string) bool { return fileExists(filepath.Join(root, "go.mod")) }

func goTools(string) []string { return []string{"go"} }

func runGo(ctx context.Context, root string, out io.Writer) Outcome {
	return runSteps(ctx, []func(context.Context) Outcome{
		func(ctx context.Context) Outcome { return runCmd(ctx, root, out, 0, "go", "vet", "./...") },
		func(ctx context.Context) Outcome { return runCmd(ctx, root, out, 0, "go", "test", "./...") },
	})
}
